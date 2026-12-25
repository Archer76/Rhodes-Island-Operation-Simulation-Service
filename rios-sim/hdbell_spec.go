package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	hdbellID  = "char_4170_hdbell"
	hdbellKey = "hdbell_4170_source"
)

type hdbellHandler struct{}

func init() {
	core.RegisterImplementedOperator(hdbellID, "行铃")
	registerOperatorHandler(hdbellHandler{})
}

func (hdbellHandler) CharID() string { return hdbellID }

var hdbellClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"atk": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true, "force": true, "projectile_range": true},
		2: {"atk": true, "attack@delta_atk_scale": true, "attack@max_atk_scale": true, "attack@projectile_range": true, "base_attack_time": true},
	},
}

type hdbellRuntime struct {
	slot             int
	dir              [2]int
	talentAtk        float64
	projRange        float64
	s1AtkScale       float64
	s1Force          float64
	s2Atk            float64
	s2DeltaScale     float64
	s2MaxScale       float64
	s2BaseAttackTime float64
}

var hdbellSources sync.Map

func hdbellSelection(s *PluginSourceSpec) ([]byte, error) {
	return json.Marshal([]any{
		s.SkillID,
		s.OperatorSkill,
		s.Talents,
		s.TraitCandidate,
		s.Module,
		s.ModuleTraitOverride,
		s.ModuleTalentOverrides,
		s.SkillRangeID,
	})
}

func hdbellDecode(s *PluginSourceSpec) (*hdbellRuntime, error) {
	bad := fmt.Errorf("invalid Hdbell skill, talent or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != hdbellID || s.OperatorSkill == nil ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Level > 70 ||
		s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 ||
		s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.ModuleID != "" || s.ModuleLevel != 0 || s.Module != nil ||
		len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 ||
		s.SkillRangeID != "5-1" {
		return nil, bad
	}
	key := [5]int{s.Elite, s.Level, s.Potential, s.Slot, s.SkillLevel}
	expected, ok := hdbellSources.Load(key)
	if !ok {
		ref, err := buildPluginSourceSpec(&OperatorStats{
			CharID:    hdbellID,
			Elite:     s.Elite,
			Level:     s.Level,
			Potential: s.Potential,
		}, DeployRow{Skill: s.Slot}, s.SkillLevel)
		if err != nil {
			return nil, err
		}
		raw, err := hdbellSelection(ref)
		if err != nil {
			return nil, err
		}
		expected, _ = hdbellSources.LoadOrStore(key, raw)
	}
	raw, err := hdbellSelection(s)
	if err != nil || !bytes.Equal(raw, expected.([]byte)) {
		return nil, bad
	}

	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	if len(b) != len(hdbellClaim.SkillKeys[s.Slot]) {
		return nil, bad
	}

	r := &hdbellRuntime{
		slot: s.Slot,
		dir:  facingVector(s.Direction),
	}
	if s.Elite == 0 {
		if len(s.Talents) != 0 {
			return nil, bad
		}
	} else {
		if len(s.Talents) != 1 {
			return nil, bad
		}
		tm, _, _ := extractRawBlackboardMap(s.Talents[0].Raw)
		if len(tm) != 1 || tm["atk"] <= 0 {
			return nil, bad
		}
		r.talentAtk = tm["atk"]
	}

	switch s.Slot {
	case 1:
		r.s1AtkScale = b["atk_scale"]
		r.s1Force = b["force"]
		r.projRange = b["projectile_range"]
		if r.s1AtkScale <= 0 || r.s1Force <= 0 || r.projRange <= 0 {
			return nil, bad
		}
	case 2:
		r.s2Atk = b["atk"]
		r.s2DeltaScale = b["attack@delta_atk_scale"]
		r.s2MaxScale = b["attack@max_atk_scale"]
		r.projRange = b["attack@projectile_range"]
		r.s2BaseAttackTime = b["base_attack_time"]
		if r.s2Atk <= 0 || r.s2DeltaScale <= 0 || r.s2MaxScale < 1.0 || r.projRange <= 0 || r.s2BaseAttackTime >= 0 {
			return nil, bad
		}
	default:
		return nil, bad
	}
	return r, nil
}

func (hdbellHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err := hdbellDecode(s); err != nil {
		return err
	}
	// 天赋「驮兽边界感」仅在未阻挡敌人时生效，需从基础面板扣除静态折叠的天赋 ATK 加成，
	// 改为在运行期 ModifyATK 按实时阻挡数动态计算。
	out.ATK = 0
	for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
		a, _ := toFloat(part["atk"])
		out.ATK += a
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, hdbellKey, s)
}

func (hdbellHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, hdbellKey)
	if err != nil {
		return err
	}
	r, err := hdbellDecode(s)
	if err != nil {
		return err
	}
	a.DamageType = "PHYSICAL"
	a.MaxTarget = 1
	a.HitCount = 1
	a.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
	sk.Displacement = nil

	switch r.slot {
	case 1:
		// S1 为自动触发强力击（duration=-1.0），在充能就绪后保持激活状态以启用 5-1 范围，
		// 直到下次出手驱使驮兽后于 PerformAttack 中关闭。
		sk.Infinite = true
		a.ATK = out.ATK
		a.AtkScale = r.s1AtkScale
	case 2:
		sk.Infinite = false
		a.ATK = out.ATK * (1 + r.s2Atk)
		a.AtkScale = 1.0
		if out.AttackTiming != nil {
			timing := *out.AttackTiming
			timing.BaseAttackTime += r.s2BaseAttackTime
			if timing.BaseAttackTime < opsMinInterval {
				timing.BaseAttackTime = opsMinInterval
			}
			a.AttackTiming = &timing
			a.Interval = timingInterval(&timing, 0)
		}
	}
	return nil
}

func hdbellGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, i, true, hdbellClaim)
	}
	if _, err := hdbellDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "hdbell.invalid_source",
			CharID:   hdbellID,
			Operator: name,
			Instance: i,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (hdbellHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, hdbellKey)
	return hdbellGaps(s, out.Name, row.PlanIdx), true
}

func (hdbellHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, hdbellKey)
	return hdbellGaps(s, op.Name, i)
}

func (h hdbellHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

func (hdbellHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, hdbellKey)
	if err != nil {
		return err
	}
	r, err := hdbellDecode(s)
	if err != nil {
		return err
	}
	setOperatorState(o, r)
	return nil
}

func (hdbellHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	setOperatorState(o, nil)
}

func (hdbellHandler) ModifyATK(o *operator, cur float64) float64 {
	r, ok := getOperatorState[hdbellRuntime](o)
	if !ok || r.talentAtk == 0 {
		return cur
	}
	for _, e := range o.blocking {
		if e != nil && e.alive() && !e.leaked {
			return cur
		}
	}
	return cur + o.spec.ATK*r.talentAtk
}

type hdbellHit struct {
	enemy *enemy
	fwd   float64
}

func (r *hdbellRuntime) lineTargets(o *operator, enemies []*enemy) []hdbellHit {
	fv := [2]float64{float64(r.dir[0]), float64(r.dir[1])}
	if fv[0] == 0 && fv[1] == 0 {
		fv = [2]float64{1, 0}
	}
	const maxForward = 5.0
	halfW := r.projRange
	hits := make([]hdbellHit, 0, 8)
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.spec.IsFlying {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) || e.isSleeping() {
			continue
		}
		rx := e.position[0] - o.cell[0]
		ry := e.position[1] - o.cell[1]
		fwd := rx*fv[0] + ry*fv[1]
		perp := math.Abs(rx*(-fv[1]) + ry*fv[0])
		if e.blockedBy == o || (perp <= halfW+1e-9 && fwd >= -halfW-1e-9 && fwd <= maxForward+halfW+1e-9) {
			hits = append(hits, hdbellHit{enemy: e, fwd: fwd})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if math.Abs(hits[i].fwd-hits[j].fwd) > 1e-9 {
			return hits[i].fwd < hits[j].fwd
		}
		return hits[i].enemy.index < hits[j].enemy.index
	})
	return hits
}

func (hdbellHandler) PerformAttack(o *operator, _ []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if !o.skillActive {
		return false
	}
	r, ok := getOperatorState[hdbellRuntime](o)
	if !ok {
		return false
	}
	hits := r.lineTargets(o, enemies)
	if len(hits) == 0 {
		return false
	}
	fv := [2]float64{float64(r.dir[0]), float64(r.dir[1])}
	if fv[0] == 0 && fv[1] == 0 {
		fv = [2]float64{1, 0}
	}
	for _, h := range hits {
		e := h.enemy
		if !e.alive() {
			continue
		}
		scale := 1.0
		switch r.slot {
		case 1:
			scale = r.s1AtkScale
		case 2:
			distTiles := math.Max(0, h.fwd)
			scale = math.Min(1.0+distTiles*r.s2DeltaScale, r.s2MaxScale)
		}
		if dodge := e.dodgeVs("PHYSICAL"); dodge > 0 && o.ensureProbRNG().chance(dodge) {
			if r.slot == 1 {
				applyPush(e, o.cell, fv, r.s1Force, o)
			}
			continue
		}
		dmg := resolveDamage(power, "PHYSICAL", scale, e.def(), e.res(), 0)
		dealt := e.takeTyped(dmg, "PHYSICAL", o, false)
		if dealt > 0 {
			if verdict != nil {
				verdict.DamageDealt += dealt
			}
			if !e.alive() && !e.pendingReborn() {
				e.deathTime = t
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
				}
			}
		}
		if r.slot == 1 && e.alive() {
			applyPush(e, o.cell, fv, r.s1Force, o)
		}
	}
	if r.slot == 1 {
		deactivate(o)
	}
	return true
}
