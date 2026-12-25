package main

import (
	"fmt"
	"math"
	"slices"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	tanyaCharID    = "char_4225_tanya"
	tanyaSourceKey = "tanya_4225_source"
	tanyaModuleXID = "uniequip_002_tanya"
)

func init() {
	core.RegisterImplementedOperator(tanyaCharID, "裂响")
	registerOperatorHandler(tanyaHandler{})
}

var tanyaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		tanyaModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{
		"ep_damage_resistance[other]": true,
		"ep_damage_resistance[water]": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"ep_heal": true,
			"max_hp":  true,
		},
		2: {
			"cnt":             true,
			"def":             true,
			"ep_damage_ratio": true,
			"max_stack_cnt":   true,
		},
	},
}

type TanyaConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	ModEpDamageScale float64
	HasTalent1       bool
	T1EpResOther     float64
	T1EpResWater     float64

	S1MaxHPPct   float64
	S1EpHealPerS float64

	S2GainStacks    int
	S2MaxStacks     int
	S2DefPerStack   float64
	S2EpDamageRatio float64
	S2RangeCells    [][2]int
}

type TanyaRuntime struct {
	Config   TanyaConfig
	S2Stacks int
}

func parseTanyaConfig(src *PluginSourceSpec) (TanyaConfig, error) {
	if src == nil {
		return TanyaConfig{}, fmt.Errorf("tanya: nil PluginSourceSpec")
	}
	cfg := TanyaConfig{
		Elite:            src.Elite,
		Potential:        src.Potential,
		Slot:             src.Slot,
		SkillLevel:       src.SkillLevel,
		ModEpDamageScale: 1.0,
	}
	traitRaw := src.TraitCandidate
	if len(src.ModuleTraitOverride) > 0 {
		traitRaw = src.ModuleTraitOverride
	}
	if len(traitRaw) > 0 {
		nums, _, _ := extractRawBlackboardMap(traitRaw)
		if v, ok := nums["ep_damage_scale"]; ok && v > 0 {
			cfg.ModEpDamageScale = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if len(nums) == 0 {
			return
		}
		cfg.HasTalent1 = true
		if v, ok := nums["ep_damage_resistance[other]"]; ok {
			cfg.T1EpResOther = v
		}
		if v, ok := nums["ep_damage_resistance[water]"]; ok {
			cfg.T1EpResWater = v
		}
	}
	for _, tal := range src.Talents {
		applyTal(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyTal(mTal)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch src.Slot {
		case 1:
			cfg.S1MaxHPPct = nums["max_hp"]
			cfg.S1EpHealPerS = nums["ep_heal"]
		case 2:
			cfg.S2GainStacks = int(math.Round(nums["cnt"]))
			cfg.S2MaxStacks = int(math.Round(nums["max_stack_cnt"]))
			cfg.S2DefPerStack = nums["def"]
			cfg.S2EpDamageRatio = nums["ep_damage_ratio"]
			if len(src.SkillRangeAbsCells) > 0 {
				cfg.S2RangeCells = append([][2]int(nil), src.SkillRangeAbsCells...)
			}
		}
	}
	return cfg, nil
}

type tanyaHandler struct{}

func (tanyaHandler) CharID() string { return tanyaCharID }

func (tanyaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseTanyaConfig(src); err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, tanyaSourceKey, src)
}

func (tanyaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if act != nil {
		act.DamageType = "PHYSICAL"
	}
	if row.Skill == 2 {
		if sk != nil {
			// S2「溃决」在 gamedata 中 duration=-1.0，实际为瞬发叠层技能；
			// 层数与防御增益由运行态独立维护，持续至受击消耗或离场。
			sk.Infinite = false
			sk.Duration = 0
		}
		if act != nil {
			act.DEF = out.DEF
		}
	}
	return nil
}

func (tanyaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, tanyaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, tanyaClaimSpec), true
}

func (tanyaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, tanyaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, tanyaClaimSpec)
}

func (h tanyaHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (tanyaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, tanyaSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("tanya: missing %s", tanyaSourceKey)
	}
	cfg, err := parseTanyaConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &TanyaRuntime{Config: cfg})
	return nil
}

func (tanyaHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	setOperatorState(op, nil)
}

func (tanyaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[TanyaRuntime](op)
	if !ok || rt.Config.Slot != 2 || rt.Config.S2GainStacks <= 0 {
		return
	}
	maxStacks := rt.Config.S2MaxStacks
	if maxStacks <= 0 {
		maxStacks = rt.Config.S2GainStacks
	}
	rt.S2Stacks += rt.Config.S2GainStacks
	if rt.S2Stacks > maxStacks {
		rt.S2Stacks = maxStacks
	}
}

func (tanyaHandler) OnSkillDeactivate(op *operator) {}

func (tanyaHandler) ModifyIncomingElementDamage(op *operator, kind elementKind, amount float64) float64 {
	rt, ok := getOperatorState[TanyaRuntime](op)
	if !ok || !rt.Config.HasTalent1 || amount <= 0 {
		return amount
	}
	reduction := rt.Config.T1EpResOther
	if kind == elemWater {
		reduction += rt.Config.T1EpResWater
	}
	return amount * math.Max(0.0, 1.0-reduction)
}

func (tanyaHandler) ModifyDEF(o *operator, cur float64) float64 {
	rt, ok := getOperatorState[TanyaRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.S2Stacks <= 0 || rt.Config.S2DefPerStack == 0 {
		return cur
	}
	return cur + o.spec.DEF*float64(rt.S2Stacks)*rt.Config.S2DefPerStack
}

func tanyaS2InRange(op *operator, rt *TanyaRuntime, e *enemy) bool {
	if e.blockedBy == op {
		return true
	}
	ec := [2]int{int(math.Round(e.position[0])), int(math.Round(e.position[1]))}
	if len(rt.Config.S2RangeCells) > 0 {
		return slices.Contains(rt.Config.S2RangeCells, ec)
	}
	ox, oy := int(math.Round(op.cell[0])), int(math.Round(op.cell[1]))
	dx := ec[0] - ox
	if dx < 0 {
		dx = -dx
	}
	dy := ec[1] - oy
	if dy < 0 {
		dy = -dy
	}
	return dx <= 1 && dy <= 1
}

func (tanyaHandler) OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (float64, bool) {
	if op == nil || !op.alive() {
		return rawDmg, false
	}
	rt, ok := getOperatorState[TanyaRuntime](op)
	if !ok || rt.Config.Slot != 2 || rt.S2Stacks <= 0 {
		return rawDmg, false
	}
	rt.S2Stacks--
	if rt.Config.S2EpDamageRatio <= 0 {
		return rawDmg, false
	}
	epAmt := op.atk() * rt.Config.S2EpDamageRatio
	if len(op.blocking) > 0 && rt.Config.ModEpDamageScale > 1.0 {
		epAmt *= rt.Config.ModEpDamageScale
	}
	if epAmt <= 0 {
		return rawDmg, false
	}
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.pendingReborn() || e.spec.IsFlying || e.isNeutralAlly() {
			continue
		}
		if !tanyaS2InRange(op, rt, e) {
			continue
		}
		e.applyElementDamage(elemWater, epAmt, op, t)
	}
	return rawDmg, false
}

func (tanyaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	if dt <= 0 {
		return
	}
	for _, op := range ops {
		if op == nil || op.spec.CharID != tanyaCharID || !op.alive() || !op.skillActive {
			continue
		}
		rt, ok := getOperatorState[TanyaRuntime](op)
		if !ok || rt.Config.Slot != 1 || rt.Config.S1EpHealPerS <= 0 {
			continue
		}
		recoverOperatorEP(op, rt.Config.S1EpHealPerS*dt)
	}
}
