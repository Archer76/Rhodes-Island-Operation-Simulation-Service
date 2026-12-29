package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	turdusCharID         = "char_4224_turdus"
	turdusSourceKey      = "turdus_4224_source"
	turdusBadge          = "uniequip_001_turdus"
	turdusModuleX        = "uniequip_002_turdus"
	turdusS2CamoSourceID = "turdus_s2_camo"
)

type turdusHandler struct{}

func init() {
	core.RegisterImplementedOperator(turdusCharID, "乌啾")
	registerOperatorHandler(turdusHandler{})
}

func (turdusHandler) CharID() string { return turdusCharID }

var turdusClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{
		turdusBadge:   true,
		turdusModuleX: true,
	},
	TraitKeys: map[string]bool{
		"attack@chain.atk_scale":  true,
		"attack@chain.max_target": true,
		"chain.atk_scale":         true,
		"chain.max_target":        true,
	},
	TalentKeys: map[string]bool{
		"attack@chain.atk_scale_2": true,
		"chain.atk_scale_2":        true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack@chain.extra_value": true,
			"attack_speed":             true,
		},
		2: {
			"bonus_duration":                       true,
			"turdus_s2[continues_heal].heal_scale": true,
			"turdus_s2[self_damage].hp_ratio":      true,
		},
	},
}

var turdusModuleTraitKeys = map[string]bool{
	"attack@chain.atk_scale":  true,
	"attack@chain.max_target": true,
	"chain.atk_scale":         true,
	"chain.max_target":        true,
}

var turdusModuleTalentKeys = map[string]bool{
	"attack@chain.atk_scale_2": true,
	"chain.atk_scale_2":        true,
}

type turdusHoT struct {
	Remaining  float64
	HealPerSec float64
}

type turdusRuntime struct {
	Elite           int
	Slot            int
	ChainMaxTarget  int
	ChainDecay      float64
	T1SelfHealScale float64

	S1ASPD         float64
	S1ExtraBounces int

	S2SelfDamageRatio float64
	S2HoTScale        float64
	S2BonusDuration   float64

	HoTs map[*operator]*turdusHoT
}

func turdusDecode(src *PluginSourceSpec) (*turdusRuntime, error) {
	bad := fmt.Errorf("invalid Turdus trait, talent, skill or module")
	if src == nil || !src.ConsumerImplemented || src.CharID != turdusCharID ||
		src.Elite < 0 || src.Elite > 2 || src.Level < 1 ||
		src.Potential < 1 || src.Potential > 6 ||
		src.Slot < 1 || src.Slot > 2 || (src.Slot == 2 && src.Elite < 1) ||
		src.SkillLevel < 1 || src.SkillLevel > 10 ||
		src.OperatorSkill == nil || src.SkillID != fmt.Sprintf("skchr_turdus_%d", src.Slot) ||
		src.OperatorSkill.ID != src.SkillID || src.OperatorSkill.Level != src.SkillLevel {
		return nil, bad
	}

	rt := &turdusRuntime{
		Elite: src.Elite,
		Slot:  src.Slot,
		HoTs:  make(map[*operator]*turdusHoT),
	}

	applyTrait := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@chain.max_target"]; ok && v > 0 {
			rt.ChainMaxTarget = int(math.Round(v))
		} else if v, ok := nums["chain.max_target"]; ok && v > 0 {
			rt.ChainMaxTarget = int(math.Round(v))
		}
		if v, ok := nums["attack@chain.atk_scale"]; ok && v > 0 {
			rt.ChainDecay = v
		} else if v, ok := nums["chain.atk_scale"]; ok && v > 0 {
			rt.ChainDecay = v
		}
	}
	applyTrait(src.TraitCandidate)
	if rt.ChainMaxTarget <= 0 || rt.ChainDecay <= 0 || rt.ChainDecay > 1.0 {
		return nil, bad
	}

	applyTalent := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@chain.atk_scale_2"]; ok && v > 0 {
			rt.T1SelfHealScale = v
		} else if v, ok := nums["chain.atk_scale_2"]; ok && v > 0 {
			rt.T1SelfHealScale = v
		}
	}
	for _, tal := range src.Talents {
		if tal.Group != 0 {
			return nil, bad
		}
		applyTalent(tal.Raw)
	}
	if src.Elite == 0 && rt.T1SelfHealScale != 0 {
		return nil, bad
	}
	if src.Elite >= 1 && rt.T1SelfHealScale <= 1.0 {
		return nil, bad
	}

	switch src.ModuleID {
	case "", turdusBadge:
		if src.ModuleLevel != 0 || src.Module != nil ||
			len(src.ModuleTraitOverride) > 0 || len(src.ModuleTalentOverrides) > 0 {
			return nil, bad
		}
	case turdusModuleX:
		if src.Elite != 2 || src.Level < 50 || src.ModuleLevel < 1 || src.ModuleLevel > 3 ||
			src.Module == nil || src.Module.ID != turdusModuleX || src.Module.Level != src.ModuleLevel {
			return nil, bad
		}
		if len(src.ModuleTraitOverride) == 0 {
			return nil, bad
		}
		tm, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		for k := range tm {
			if !turdusModuleTraitKeys[k] {
				return nil, bad
			}
		}
		applyTrait(src.ModuleTraitOverride)
		if rt.ChainDecay < 0.80 || rt.ChainDecay > 1.0 {
			return nil, bad
		}
		wantTalentOverrides := 0
		if src.ModuleLevel >= 2 {
			wantTalentOverrides = 1
		}
		if len(src.ModuleTalentOverrides) != wantTalentOverrides {
			return nil, bad
		}
		for _, mt := range src.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)
			for k := range m {
				if !turdusModuleTalentKeys[k] {
					return nil, bad
				}
			}
			applyTalent(mt)
		}
		if src.ModuleLevel >= 2 && rt.T1SelfHealScale < 1.25 {
			return nil, bad
		}
	default:
		return nil, bad
	}

	skNums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
	switch rt.Slot {
	case 1:
		rt.S1ASPD = skNums["attack_speed"]
		rt.S1ExtraBounces = int(math.Round(skNums["attack@chain.extra_value"]))
		if rt.S1ASPD <= 0 || rt.S1ExtraBounces <= 0 {
			return nil, bad
		}
	case 2:
		rt.S2SelfDamageRatio = skNums["turdus_s2[self_damage].hp_ratio"]
		rt.S2HoTScale = skNums["turdus_s2[continues_heal].heal_scale"]
		rt.S2BonusDuration = skNums["bonus_duration"]
		if rt.S2SelfDamageRatio <= 0 || rt.S2SelfDamageRatio >= 1.0 ||
			rt.S2HoTScale <= 0 || rt.S2BonusDuration <= 0 {
			return nil, bad
		}
	}
	return rt, nil
}

func (turdusHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := turdusDecode(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, turdusSourceKey, src)
}

func (turdusHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, turdusSourceKey)
	if err != nil {
		return err
	}
	rt, err := turdusDecode(src)
	if err != nil {
		return err
	}
	// S1 ASPD is applied dynamically via ModifyInterval to prevent double-counting.
	if act != nil {
		act.ATK = out.ATK
		act.Interval = out.AttackInterval
		act.AttackTiming = out.AttackTiming
	}
	if sk != nil && rt.Slot == 2 {
		sk.Duration = 0
		sk.Infinite = false
	}
	return nil
}

func turdusGaps(src *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	gaps := pluginAuditGaps(src, name, instance, skillActivates, turdusClaim)
	if _, err := turdusDecode(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "turdus.invalid_source",
			CharID:   turdusCharID,
			Operator: name,
			Instance: instance,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (turdusHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, turdusSourceKey)
	return turdusGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (turdusHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, turdusSourceKey)
	return turdusGaps(src, op.Name, instance, op.Skill != nil)
}

func (h turdusHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (turdusHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, turdusSourceKey)
	rt, err := turdusDecode(src)
	if err != nil {
		return err
	}
	setOperatorState(op, rt)
	return nil
}

func (turdusHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	setOperatorState(op, nil)
}

func (turdusHandler) ModifyInterval(o *operator, cur float64) float64 {
	rt, ok := getOperatorState[turdusRuntime](o)
	if !ok || !o.skillActive || rt.Slot != 1 || rt.S1ASPD == 0 {
		return cur
	}
	base := o.spec.AttackInterval
	if timing := o.spec.AttackTiming; timing != nil && timing.BaseAttackTime > 0 {
		base = timing.BaseAttackTime
	}
	return math.Max(opsMinInterval, base*100.0/clampASPD(base*100.0/cur+rt.S1ASPD))
}

func turdusPerformChainHeal(op *operator, rt *turdusRuntime, ops []*operator) []*operator {
	if op == nil || !op.alive() || rt == nil {
		return nil
	}
	rng := op.targetRange()
	cands := make([]*operator, 0, len(ops))
	for _, ally := range ops {
		if ally == nil || !ally.alive() || ally.unhealable {
			continue
		}
		if fh, hasFH := operatorHandlerFor(ally.spec.CharID).(FriendlyHealFilter); hasFH && !fh.AcceptsFriendlyHealing(ally) {
			continue
		}
		ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
		if !inCells(rng, ac) {
			continue
		}
		if ally.hp < ally.maxHP()-1e-9 {
			cands = append(cands, ally)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		ri := cands[i].hp / math.Max(1.0, cands[i].maxHP())
		rj := cands[j].hp / math.Max(1.0, cands[j].maxHP())
		return ri < rj
	})

	limit := rt.ChainMaxTarget
	if op.skillActive && rt.Slot == 1 {
		limit += rt.S1ExtraBounces
	}
	curHeal := op.atk()
	skipNextDecay := false
	t1Triggered := false
	healed := make([]*operator, 0, limit+1)
	for i := 0; i < len(cands) && len(healed) < limit; i++ {
		ally := cands[i]
		if i > 0 {
			if skipNextDecay {
				skipNextDecay = false
			} else {
				curHeal *= rt.ChainDecay
			}
		}
		amount := curHeal
		// T1「久病良医」: when Turdus receives her own chain heal, boost this heal to
		// T1SelfHealScale and grant +1 extra non-decaying bounce.
		if ally == op && rt.T1SelfHealScale > 0 && !t1Triggered {
			t1Triggered = true
			amount = curHeal * rt.T1SelfHealScale
			limit++
			skipNextDecay = true
		}
		ally.heal(amount)
		healed = append(healed, ally)
	}
	return healed
}

func (turdusHandler) OnSkillActivate(op *operator, _ float64, _ bool, _ *Verdict) {
	rt, ok := getOperatorState[turdusRuntime](op)
	if !ok || rt.Slot != 2 {
		return
	}
	// S2「“捉迷藏！”」: lose 15% current HP, immediately perform a chain heal,
	// and grant HoT + Camouflage to all healed targets for bonus_duration.
	if rt.S2SelfDamageRatio > 0 && op.hp > 1.0 {
		op.hp = math.Max(1.0, op.hp-op.hp*rt.S2SelfDamageRatio)
	}
	var ops []*operator
	if op.sim != nil && op.sim.ops != nil {
		ops = *op.sim.ops
	} else {
		ops = []*operator{op}
	}
	healed := turdusPerformChainHeal(op, rt, ops)
	hotRate := op.atk() * rt.S2HoTScale
	for _, ally := range healed {
		rt.HoTs[ally] = &turdusHoT{
			Remaining:  rt.S2BonusDuration,
			HealPerSec: hotRate,
		}
		if ally.blockCamo == nil {
			ally.blockCamo = NewMechBlockCamoState(nil)
		}
		ally.blockCamo.GrantTimedCamouflage(turdusS2CamoSourceID, rt.S2BonusDuration)
	}
}

func (turdusHandler) PerformAttack(op *operator, ops []*operator, _ []*enemy, _ float64, _ float64, _ *Verdict) bool {
	rt, ok := getOperatorState[turdusRuntime](op)
	if !ok {
		return false
	}
	healed := turdusPerformChainHeal(op, rt, ops)
	if len(healed) == 0 {
		return false
	}
	spOnAttack(op)
	return true
}

func (turdusHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != turdusCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[turdusRuntime](op)
		if !ok || len(rt.HoTs) == 0 {
			continue
		}
		for ally, h := range rt.HoTs {
			if ally == nil || !ally.alive() || h == nil || h.Remaining <= 0 {
				delete(rt.HoTs, ally)
				continue
			}
			step := math.Min(dt, h.Remaining)
			if step > 0 && h.HealPerSec > 0 {
				ally.heal(h.HealPerSec * step)
			}
			h.Remaining -= dt
			if h.Remaining <= 1e-9 {
				delete(rt.HoTs, ally)
			}
		}
	}
}
