package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	demetrCharID         = "char_4037_demetr"
	demetrSourceKey      = "demetr_4037_source"
	demetrBadge          = "uniequip_001_demetr"
	demetrModule         = "uniequip_002_demetr"
	demetrS3SearchRadius = 3.0
)

type demetrHandler struct{}

func init() {
	core.RegisterImplementedOperator(demetrCharID, "贝洛内")
	registerOperatorHandler(demetrHandler{})
}

func (demetrHandler) CharID() string { return demetrCharID }

var demetrClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{
		demetrBadge:  true,
		demetrModule: true,
	},
	TraitKeys: map[string]bool{
		"attack_speed": true,
		"hp_ratio":     true,
	},
	TalentKeys: map[string]bool{
		"attack@def":                  true,
		"attack@def_dec_duration":     true,
		"attack@limited_stack_cnt":    true,
		"attack@s2_limited_stack_cnt": true,
		"dec_prob":                    true,
		"init_prob":                   true,
		"max_add_on_scale":            true,
		"max_hp_ratio":                true,
		"min_add_on_scale":            true,
		"min_hp_ratio":                true,
		"trig_cnt":                    true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale": true,
		},
		2: {
			"attack@atk_scale":  true,
			"attack@max_target": true,
			"attack_speed":      true,
		},
		3: {
			"attack@demetr_s3[bonus].atk":               true,
			"attack@demetr_s3[bonus].attack_speed":      true,
			"attack@demetr_s3[bonus].prob":              true,
			"attack@demetr_s3[bonus].prob_atk_scale":    true,
			"attack@demetr_s3[target_timer].interval":   true,
			"attack@demetr_s3[target_timer].time_stack": true,
			"attack@finish_listener_duration":           true,
		},
	},
}

var demetrModTraitKeys = map[string]bool{
	"attack_speed": true,
	"hp_ratio":     true,
}

var demetrModTalentKeys = map[string]bool{
	"attack@def":                  true,
	"attack@def_dec_duration":     true,
	"attack@limited_stack_cnt":    true,
	"attack@s2_limited_stack_cnt": true,
	"max_add_on_scale":            true,
	"max_hp_ratio":                true,
	"min_add_on_scale":            true,
	"min_hp_ratio":                true,
}

type demetrDefDebuff struct {
	stacks   int
	expireAt float64
}

type demetrRuntime struct {
	slot int

	// Talent 1: 家族手段 (E1+, upgraded at E2 / Pot5 / Mod Lv2-3)
	t1Enabled     bool
	t1DefPerStack float64 // negative, e.g. -0.05, -0.07, -0.08
	t1MaxStacks   int     // 5
	t1S2MaxStacks int     // 8
	t1DefDuration float64 // 10.0s
	t1MinHPRatio  float64 // 1.0
	t1MaxHPRatio  float64 // 0.2
	t1MinAddOn    float64 // 0.0
	t1MaxAddOn    float64 // 0.20 / 0.28 / 0.36 / 0.42 / 0.50

	// Talent 2: 街头直觉 (E2)
	t2Enabled  bool
	t2InitProb float64 // 0.8
	t2DecProb  float64 // 0.02 per step
	t2TrigCnt  int     // 20 steps (1s each -> 0.4 floor)

	// Skill 1: 家主的余裕
	s1AtkScale float64

	// Skill 2: 军师的手段
	s2AtkScale  float64
	s2MaxTarget int
	s2Aspd      float64

	// Skill 3: 清算
	s3Atk               float64
	s3Aspd              float64
	s3CritProb          float64
	s3CritScale         float64
	s3IdleThreshold     float64 // interval * time_stack = 1.0s
	s3FinishListenerDur float64 // 3.0s

	// Map deployable melee cells for S3 dash validation
	deployableMelee [][2]int

	// Mutable combat state
	deployTime        float64
	defDebuffs        map[int]*demetrDefDebuff
	s3OriginActive    bool
	s3Origin          [2]int
	s3NeedRetarget    bool
	s3IdleElapsed     float64
	s3FinishListeners map[int]float64 // enemyIndex -> expireAt (Elite/Boss targets attacked during S3)
}

func demetrDecode(s *PluginSourceSpec) (*demetrRuntime, error) {
	bad := fmt.Errorf("invalid Demetr trait, talents, skill or module")
	if s == nil || !s.ConsumerImplemented || s.CharID != demetrCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 ||
		s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > s.Elite+1 ||
		s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.OperatorSkill == nil ||
		s.SkillID != fmt.Sprintf("skchr_demetr_%d", s.Slot) ||
		s.OperatorSkill.Level != s.SkillLevel ||
		s.OperatorSkill.ID != s.SkillID {
		return nil, bad
	}

	if tb, _, _ := extractRawBlackboardMap(s.TraitCandidate); len(tb) > 0 {
		return nil, bad
	}

	r := &demetrRuntime{
		slot:              s.Slot,
		deployableMelee:   s.DeployableMeleeCells,
		defDebuffs:        make(map[int]*demetrDefDebuff),
		s3FinishListeners: make(map[int]float64),
	}

	applyT1 := func(m map[string]float64) bool {
		r.t1Enabled = true
		r.t1DefPerStack = m["attack@def"]
		r.t1MaxStacks = int(m["attack@limited_stack_cnt"])
		r.t1S2MaxStacks = int(m["attack@s2_limited_stack_cnt"])
		r.t1DefDuration = m["attack@def_dec_duration"]
		r.t1MinHPRatio = m["min_hp_ratio"]
		r.t1MaxHPRatio = m["max_hp_ratio"]
		r.t1MinAddOn = m["min_add_on_scale"]
		r.t1MaxAddOn = m["max_add_on_scale"]
		return r.t1DefPerStack < 0 && r.t1MaxStacks > 0 && r.t1S2MaxStacks >= r.t1MaxStacks &&
			r.t1DefDuration > 0 && r.t1MinHPRatio > r.t1MaxHPRatio && r.t1MaxHPRatio >= 0 &&
			r.t1MaxAddOn > r.t1MinAddOn
	}

	hasT1, hasT2 := false, false
	for _, tal := range s.Talents {
		m, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			hasT1 = true
			if !applyT1(m) {
				return nil, bad
			}
		case 1:
			hasT2 = true
			r.t2Enabled = true
			r.t2InitProb = m["init_prob"]
			r.t2DecProb = m["dec_prob"]
			r.t2TrigCnt = int(m["trig_cnt"])
			if r.t2InitProb <= 0 || r.t2InitProb > 1 || r.t2DecProb < 0 || r.t2TrigCnt <= 0 ||
				r.t2InitProb-float64(r.t2TrigCnt)*r.t2DecProb < 0 {
				return nil, bad
			}
		case 2:
			// Hidden empty placeholder talent group (prefabKey "-1")
			if len(m) > 0 {
				return nil, bad
			}
		default:
			return nil, bad
		}
	}
	if s.Elite == 0 && (hasT1 || hasT2) {
		return nil, bad
	}
	if s.Elite >= 1 && !hasT1 {
		return nil, bad
	}
	if s.Elite == 1 && hasT2 {
		return nil, bad
	}
	if s.Elite == 2 && !hasT2 {
		return nil, bad
	}

	switch s.ModuleID {
	case "", demetrBadge:
		if s.ModuleLevel != 0 || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || s.Module != nil {
			return nil, bad
		}
	case demetrModule:
		if s.Elite != 2 || s.Level < 60 || s.ModuleLevel < 1 || s.ModuleLevel > 3 ||
			s.Module == nil || s.Module.ID != demetrModule || s.Module.Level != s.ModuleLevel {
			return nil, bad
		}
		tm, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		if len(tm) != len(demetrModTraitKeys) {
			return nil, bad
		}
		for k := range tm {
			if !demetrModTraitKeys[k] {
				return nil, bad
			}
		}
		if tm["attack_speed"] <= 0 || tm["hp_ratio"] <= 0 || tm["hp_ratio"] >= 1 {
			return nil, bad
		}
		wantTalOverrides := 0
		if s.ModuleLevel >= 2 {
			wantTalOverrides = 1
		}
		if len(s.ModuleTalentOverrides) != wantTalOverrides {
			return nil, bad
		}
		for _, mt := range s.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)
			if len(m) != len(demetrModTalentKeys) {
				return nil, bad
			}
			for k := range m {
				if !demetrModTalentKeys[k] {
					return nil, bad
				}
			}
			if !applyT1(m) {
				return nil, bad
			}
		}
	default:
		return nil, bad
	}

	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch r.slot {
	case 1:
		r.s1AtkScale = b["atk_scale"]
		if r.s1AtkScale <= 0 {
			return nil, bad
		}
	case 2:
		r.s2AtkScale = b["attack@atk_scale"]
		r.s2MaxTarget = int(b["attack@max_target"])
		r.s2Aspd = b["attack_speed"]
		if r.s2AtkScale <= 0 || r.s2MaxTarget < 1 || r.s2Aspd <= 0 {
			return nil, bad
		}
	case 3:
		r.s3Atk = b["attack@demetr_s3[bonus].atk"]
		r.s3Aspd = b["attack@demetr_s3[bonus].attack_speed"]
		r.s3CritProb = b["attack@demetr_s3[bonus].prob"]
		r.s3CritScale = b["attack@demetr_s3[bonus].prob_atk_scale"]
		interval := b["attack@demetr_s3[target_timer].interval"]
		stack := b["attack@demetr_s3[target_timer].time_stack"]
		r.s3IdleThreshold = interval * stack
		r.s3FinishListenerDur = b["attack@finish_listener_duration"]
		if r.s3Atk <= 0 || r.s3Aspd <= 0 || r.s3CritProb <= 0 || r.s3CritProb > 1 ||
			r.s3CritScale <= 1.0 || interval <= 0 || stack <= 0 || r.s3FinishListenerDur <= 0 {
			return nil, bad
		}
	}
	return r, nil
}

func (demetrHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err := demetrDecode(s); err != nil {
		return err
	}
	// T2 dodge is evaluated dynamically with 20s linear decay via EnemyHitOperatorHook.
	out.TalentDodgePhys = nil
	out.TalentDodgeArts = nil
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, demetrSourceKey, s)
}

func (demetrHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, act *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, demetrSourceKey)
	if err != nil {
		return err
	}
	r, err := demetrDecode(s)
	if err != nil {
		return err
	}
	switch r.slot {
	case 1:
		// Power-strike: hold active charge until the next attack executes 2 hits.
		if sk != nil {
			sk.Infinite = true
			sk.Ammo = 1
			sk.AutoTrigger = true
		}
		if act != nil {
			act.ATK = out.ATK
			act.AtkScale = r.s1AtkScale
			act.HitCount = 2
		}
	case 2:
		if act != nil {
			act.ATK = out.ATK
			act.AtkScale = r.s2AtkScale
			act.MaxTarget = r.s2MaxTarget
			if len(s.SkillRangeAbsCells) > 0 {
				act.TargetRange = &TargetRangeSpec{Cells: append([][2]int(nil), s.SkillRangeAbsCells...)}
			}
		}
	case 3:
		if act != nil {
			act.ATK = out.ATK * (1.0 + r.s3Atk)
			if out.AttackTiming != nil {
				t := *out.AttackTiming
				t.ASPD += r.s3Aspd
				act.AttackTiming = &t
				act.Interval = timingInterval(&t, 0)
			} else if out.AttackInterval > 0 {
				act.Interval = math.Max(opsMinInterval, out.AttackInterval*100.0/clampASPD(100.0+r.s3Aspd))
			}
		}
	}
	return nil
}

func demetrGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, demetrClaim)
	if _, err := demetrDecode(s); err != nil {
		g = append(g, mechanisms.Gap{
			ID:       "demetr.invalid_source",
			CharID:   demetrCharID,
			Operator: name,
			Instance: i,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return g
}

func (demetrHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, demetrSourceKey)
	return demetrGaps(s, out.Name, row.PlanIdx), true
}

func (demetrHandler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, demetrSourceKey)
	return demetrGaps(s, o.Name, i)
}

func (h demetrHandler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (demetrHandler) OnDeploy(o *operator, spec *Spec, t float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, demetrSourceKey)
	if err != nil {
		return err
	}
	r, err := demetrDecode(s)
	if err != nil {
		return err
	}
	r.deployTime = t
	if len(r.deployableMelee) == 0 && spec != nil && spec.Stage != "" {
		if stage, err := LoadStage(spec.Stage); err == nil && len(stage.Map.Tiles) > 0 {
			r.deployableMelee = stage.Map.MeleeSpots()
		}
	}
	setOperatorState(o, r)
	return nil
}

func (demetrHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	setOperatorState(o, nil)
}

func (demetrHandler) OnSkillActivate(o *operator, _ float64, _ bool, _ *Verdict) {
	r, ok := getOperatorState[demetrRuntime](o)
	if !ok {
		return
	}
	if r.slot == 3 {
		saveRelocateOrigin(o)
		r.s3Origin = cellOf(o.cell)
		r.s3OriginActive = true
		r.s3NeedRetarget = true
		r.s3IdleElapsed = 0
		clear(r.s3FinishListeners)
	}
}

func (demetrHandler) OnSkillDeactivate(o *operator) {
	r, ok := getOperatorState[demetrRuntime](o)
	if !ok {
		return
	}
	if r.slot == 3 {
		var t float64
		var v *Verdict
		if o.sim != nil {
			v = o.sim.verdict
			if o.sim.time != nil {
				t = *o.sim.time
			}
		}
		if r.s3OriginActive {
			returnOperatorToOrigin(o, t, v)
		}
		r.s3OriginActive = false
		r.s3NeedRetarget = false
		r.s3IdleElapsed = 0
		clear(r.s3FinishListeners)
	}
}

// demetrOriginOccupied reports whether Bellone's active S3 bond ("牵绊") blocks
// another operator from deploying onto her initial deployment tile.
func demetrOriginOccupied(o *operator, cell [2]int) bool {
	if o == nil || !o.alive() {
		return false
	}
	r, ok := getOperatorState[demetrRuntime](o)
	return ok && r.s3OriginActive && r.s3Origin == cell
}

// t1LowHPMultiplier returns Talent 1's damage multiplier based on the target's
// current remaining HP ratio (1.0 at >= min_hp_ratio, up to 1+max_add_on_scale at <= max_hp_ratio).
func (r *demetrRuntime) t1LowHPMultiplier(target *enemy) float64 {
	if !r.t1Enabled || target == nil || target.spec.HP <= 0 {
		return 1.0
	}
	ratio := target.hp / target.spec.HP
	if ratio >= r.t1MinHPRatio {
		return 1.0 + r.t1MinAddOn
	}
	if ratio <= r.t1MaxHPRatio {
		return 1.0 + r.t1MaxAddOn
	}
	frac := (r.t1MinHPRatio - ratio) / (r.t1MinHPRatio - r.t1MaxHPRatio)
	return 1.0 + r.t1MinAddOn + frac*(r.t1MaxAddOn-r.t1MinAddOn)
}

func (r *demetrRuntime) applyT1Debuff(o *operator, target *enemy, t float64) {
	if !r.t1Enabled || target == nil || !target.alive() {
		return
	}
	capStacks := r.t1MaxStacks
	if o.skillActive && r.slot == 2 {
		capStacks = r.t1S2MaxStacks
	}
	d := r.defDebuffs[target.index]
	if d == nil {
		d = &demetrDefDebuff{}
		r.defDebuffs[target.index] = d
	}
	if d.stacks < capStacks {
		d.stacks++
	}
	d.expireAt = t + r.t1DefDuration
	if o.skillActive && r.slot == 2 && d.stacks >= r.t1S2MaxStacks {
		target.sluggishTimer = math.Max(target.sluggishTimer, 0.1)
	}
}

func (demetrHandler) EnemyDefModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64) {
	r, ok := getOperatorState[demetrRuntime](op)
	if !ok || !r.t1Enabled || len(r.defDebuffs) == 0 {
		return 0, 0
	}
	d := r.defDebuffs[enemyIndex]
	if d == nil || d.stacks <= 0 {
		return 0, 0
	}
	if op.sim != nil && op.sim.time != nil && *op.sim.time >= d.expireAt {
		return 0, 0
	}
	return float64(d.stacks) * r.t1DefPerStack, 0
}

// t2DodgeProb returns Bellone's Talent 2 physical/arts dodge probability at time t.
// Starts at init_prob (0.8) on deployment and decays by dec_prob (0.02) per second
// for trig_cnt (20) steps down to 0.4.
func (r *demetrRuntime) t2DodgeProb(t float64) float64 {
	if !r.t2Enabled {
		return 0
	}
	elapsed := t - r.deployTime
	if elapsed < 0 {
		elapsed = 0
	}
	steps := int(math.Floor(elapsed + 1e-9))
	if steps > r.t2TrigCnt {
		steps = r.t2TrigCnt
	}
	p := r.t2InitProb - float64(steps)*r.t2DecProb
	if p < 0 {
		return 0
	}
	return p
}

func (demetrHandler) OnEnemyAttackSegment(op *operator, _ *enemy, dmgType string, rawDmg float64, _ []*operator, _ []*enemy, t float64, verdict *Verdict) (float64, bool) {
	r, ok := getOperatorState[demetrRuntime](op)
	if !ok || !r.t2Enabled {
		return rawDmg, false
	}
	if dmgType != "PHYSICAL" && dmgType != "MAGIC" && dmgType != "ARTS" {
		return rawDmg, false
	}
	p := r.t2DodgeProb(t)
	if p <= 0 {
		return rawDmg, false
	}
	if op.probChance(p, "talent_dodge", t, verdict) {
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "talent_dodge", Who: op.spec.Name})
		}
		return 0, true
	}
	return rawDmg, false
}

func (demetrHandler) OnPreFatalDamage(o *operator, _ float64, _ string, _ *operator, _ int) bool {
	r, ok := getOperatorState[demetrRuntime](o)
	if !ok || !o.skillActive || r.slot != 3 {
		return false
	}
	// S3 fatal damage prevention: do not retreat; keep alive at 1 HP, end S3, and return to origin.
	if o.hp > 1 {
		o.hp = 1
	} else if o.hp <= 0 {
		o.hp = 1
	}
	var t float64
	var v *Verdict
	if o.sim != nil {
		v = o.sim.verdict
		if o.sim.time != nil {
			t = *o.sim.time
		}
	}
	if v != nil {
		v.Events = append(v.Events, Event{T: t, Kind: "demetr_s3_fatal_end", Who: o.spec.Name})
	}
	deactivate(o)
	return true
}

func (demetrHandler) OnEnemyKilled(listener *operator, _ *operator, victim *enemy, _ *float64, t float64, _ *Verdict) {
	if listener == nil || victim == nil || !listener.alive() || !listener.skillActive {
		return
	}
	r, ok := getOperatorState[demetrRuntime](listener)
	if !ok || r.slot != 3 {
		return
	}
	if exp, tracked := r.s3FinishListeners[victim.index]; tracked {
		delete(r.s3FinishListeners, victim.index)
		if t <= exp+1e-9 {
			r.s3NeedRetarget = true
		}
	}
}

func (r *demetrRuntime) canDashTo(o *operator, cell [2]int) bool {
	if isCellOccupiedByOtherOp(o, cell) {
		return false
	}
	if len(r.deployableMelee) > 0 {
		return inCells(r.deployableMelee, cell)
	}
	return true
}

func (r *demetrRuntime) s3Retarget(o *operator, enemies []*enemy, t float64, verdict *Verdict) {
	r.s3NeedRetarget = false
	r.s3IdleElapsed = 0
	var best *enemy
	bestPriority := -1
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying || e.isNeutralAlly() || !enemySelectableByOperator(e, selAbility) {
			continue
		}
		dist := math.Hypot(e.position[0]-o.cell[0], e.position[1]-o.cell[1])
		if dist > demetrS3SearchRadius+1e-9 {
			continue
		}
		prio := 0
		if e.spec.LevelType == "BOSS" {
			prio = 2
		} else if e.spec.LevelType == "ELITE" {
			prio = 1
		}
		if best == nil || prio > bestPriority || (prio == bestPriority && e.progress > best.progress) {
			best = e
			bestPriority = prio
		}
	}
	if best == nil {
		return
	}
	targetCell := cellOf(best.position)
	if r.canDashTo(o, targetCell) {
		relocateOperator(o, targetCell, t, verdict)
	}
}

func (demetrHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, verdict *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != demetrCharID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[demetrRuntime](o)
		if !ok {
			continue
		}
		// Expire T1 DEF debuffs and maintain S2 continuous sluggish on max-stacked targets.
		if len(r.defDebuffs) > 0 {
			s2Active := o.skillActive && r.slot == 2
			for idx, d := range r.defDebuffs {
				if t >= d.expireAt {
					delete(r.defDebuffs, idx)
					continue
				}
				if s2Active && d.stacks >= r.t1S2MaxStacks {
					for _, e := range enemies {
						if e != nil && e.index == idx && e.alive() && !e.leaked && !e.offMap {
							e.sluggishTimer = math.Max(e.sluggishTimer, dt+0.05)
							break
						}
					}
				}
			}
		}
		// S3 retargeting & finish-listener maintenance.
		if o.skillActive && r.slot == 3 {
			for idx, exp := range r.s3FinishListeners {
				if t > exp+1e-9 {
					delete(r.s3FinishListeners, idx)
				}
			}
			if !r.s3NeedRetarget {
				r.s3IdleElapsed += dt
				if r.s3IdleElapsed >= r.s3IdleThreshold-1e-9 {
					r.s3NeedRetarget = true
				}
			}
			if r.s3NeedRetarget {
				r.s3Retarget(o, enemies, t, verdict)
			}
		}
	}
}

func (demetrHandler) PerformAttack(o *operator, _ []*operator, enemies []*enemy, power, t float64, verdict *Verdict) bool {
	r, ok := getOperatorState[demetrRuntime](o)
	if !ok {
		return false
	}

	maxT := 1
	if o.skillActive && r.slot == 2 && r.s2MaxTarget > 1 {
		maxT = r.s2MaxTarget
	}
	targets := pickTargets(o, enemies, maxT, t)
	if len(targets) == 0 {
		return false
	}

	s1Trigger := o.skillActive && r.slot == 1
	hits := 1
	atkScale := 1.0
	if s1Trigger {
		hits = 2
		atkScale = r.s1AtkScale
	} else if o.skillActive && r.slot == 2 {
		atkScale = r.s2AtkScale
	} else if o.skillActive && r.slot == 3 {
		r.s3IdleElapsed = 0
		if r.s3CritProb > 0 && o.probChance(r.s3CritProb, "demetr_s3_crit", t, verdict) {
			atkScale = r.s3CritScale
		}
	}

	for _, target := range targets {
		if target == nil || !target.alive() || target.leaked || target.offMap || target.isNeutralAlly() {
			continue
		}
		for hitIdx := 0; hitIdx < hits; hitIdx++ {
			if !target.alive() {
				break
			}
			if p := target.dodgeVs("PHYSICAL"); p > 0 && o.ensureProbRNG().chance(p) {
				continue
			}
			dmg := resolveDamage(power, "PHYSICAL", atkScale, target.def(), target.res(), 0)
			dmg *= r.t1LowHPMultiplier(target)
			dealt := target.takeTyped(dmg, "PHYSICAL", o, false)
			if dealt > 0 {
				if verdict != nil {
					verdict.DamageDealt += dealt
				}
				// Apply T1 DEF debuff on hit (subsequent hits in S1 2-hit benefit immediately).
				r.applyT1Debuff(o, target, t)
				// Track Elite/Boss targets attacked during S3 for finish_listener retarget.
				if o.skillActive && r.slot == 3 && (target.spec.LevelType == "ELITE" || target.spec.LevelType == "BOSS") {
					r.s3FinishListeners[target.index] = t + r.s3FinishListenerDur
				}
				if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
					target.deathTime = t
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
					}
				}
			}
		}
	}

	if s1Trigger {
		o.ammoLeft = 0
		deactivate(o)
	} else {
		spOnAttack(o)
	}
	return true
}
