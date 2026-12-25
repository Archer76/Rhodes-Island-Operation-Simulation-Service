package main

import (
	"encoding/json"
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	catap2CharID    = "char_1049_catap2"
	catap2SourceKey = "catap2_1049_source"
	catap2BadgeID   = "uniequip_001_catap2"
	catap2ModuleID  = "uniequip_002_catap2"
)

type catap2Handler struct{}

func init() {
	core.RegisterImplementedOperator(catap2CharID, "雷狼龙S空爆")
	registerOperatorHandler(catap2Handler{})
}

func (catap2Handler) CharID() string { return catap2CharID }

var catap2Claim = PluginClaimSpec{
	AllowedModules: map[string]bool{catap2BadgeID: true, catap2ModuleID: true},
	TalentKeys: map[string]bool{
		"extend_duration_ratio_each": true, "catap2_s[atk_equip].atk": true, "s2_damage_resistance": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"cost": true, "base_attack_time": true, "atk_magic": true, "attack@atk_magic": true},
		2: {"cost": true, "retrigger_cost": true, "atk": true, "def": true, "attack@atk": true,
			"attack@def": true, "attack@extra_magic_atk_scale": true, "attack@extra_physic_atk_scale": true},
	},
}

var catap2ModuleKeys = map[string]bool{"max_stack_cnt": true, "atk": true}

type catap2Config struct {
	slot                                             int
	cost, retriggerCost                              float64
	s1IntervalPct, s1ArtsScale                       float64
	s2Atk, s2Def, s2PhysicalScale, s2ArtsScale       float64
	durationPerCharge, atkPerCharge, guardResistance float64
	atkPerDP, maxDPStacks                            float64
}

func decodeCatap2(src *PluginSourceSpec) (catap2Config, error) {
	var cfg catap2Config
	invalid := fmt.Errorf("invalid Catapult skill, talent, or module source")
	if src == nil || !src.ConsumerImplemented || src.CharID != catap2CharID ||
		src.Slot < 1 || src.Slot > 2 || src.Slot > src.Elite+1 ||
		src.OperatorSkill == nil || len(src.Talents) != 1 {
		return cfg, invalid
	}
	cfg.slot = src.Slot
	if src.SkillID != fmt.Sprintf("skchr_catap2_%d", cfg.slot) || src.OperatorSkill.ID != src.SkillID ||
		src.SkillRangeID == "" || len(src.SkillRangeAbsCells) == 0 {
		return cfg, invalid
	}
	readTalent := func(bb map[string]float64) {
		cfg.durationPerCharge = bb["extend_duration_ratio_each"]
		cfg.atkPerCharge = bb["catap2_s[atk_equip].atk"]
		cfg.guardResistance = bb["s2_damage_resistance"]
	}
	bb, _, _ := extractRawBlackboardMap(src.Talents[0].Raw)
	readTalent(bb)
	switch src.ModuleID {
	case "", catap2BadgeID:
		if src.Module != nil || len(src.ModuleTalentOverrides) != 0 || len(src.ModuleTraitOverride) != 0 {
			return cfg, invalid
		}
	case catap2ModuleID:
		wantOverrides := 1
		if src.ModuleLevel > 1 {
			wantOverrides++
		}
		if src.Module == nil || src.ModuleLevel < 1 || src.ModuleLevel > 3 ||
			len(src.ModuleTalentOverrides) != wantOverrides {
			return cfg, invalid
		}
		for _, raw := range src.ModuleTalentOverrides {
			bb, _, _ := extractRawBlackboardMap(raw)
			if catap2ModuleTraitTalent(raw) {
				cfg.atkPerDP, cfg.maxDPStacks = bb["atk"], bb["max_stack_cnt"]
			} else {
				readTalent(bb)
			}
		}
		if cfg.atkPerDP <= 0 || cfg.maxDPStacks <= 0 || (src.ModuleLevel > 1 && cfg.atkPerCharge <= 0) {
			return cfg, invalid
		}
	default:
		return cfg, invalid
	}
	bb, _, _ = extractRawBlackboardMap(src.OperatorSkill.Raw)
	cfg.cost = bb["cost"]
	if cfg.slot == 1 {
		cfg.s1IntervalPct = bb["base_attack_time"]
		cfg.s1ArtsScale = bb["attack@atk_magic"]
		if cfg.s1IntervalPct <= 0 || cfg.s1ArtsScale <= 0 || cfg.s1ArtsScale != bb["atk_magic"] {
			return cfg, invalid
		}
	} else {
		cfg.retriggerCost = bb["retrigger_cost"]
		cfg.s2Atk, cfg.s2Def = bb["attack@atk"], bb["attack@def"]
		cfg.s2PhysicalScale = bb["attack@extra_physic_atk_scale"]
		cfg.s2ArtsScale = bb["attack@extra_magic_atk_scale"]
		if cfg.retriggerCost <= 0 || cfg.s2PhysicalScale <= 0 || cfg.s2ArtsScale <= 0 ||
			cfg.s2Atk <= 0 || cfg.s2Def <= 0 || cfg.s2Atk != bb["atk"] || cfg.s2Def != bb["def"] {
			return cfg, invalid
		}
	}
	if cfg.cost <= 0 || cfg.durationPerCharge <= 0 || cfg.guardResistance <= 0 || cfg.guardResistance > 1 {
		return cfg, invalid
	}
	return cfg, nil
}

func catap2ModuleTraitTalent(raw json.RawMessage) bool {
	var talent struct {
		PrefabKey string `json:"prefabKey"`
	}
	return json.Unmarshal(raw, &talent) == nil && talent.PrefabKey == "10_root"
}

func (catap2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	src, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, catap2SourceKey, src)
}

func catap2Gaps(src *PluginSourceSpec, name string, instance int) []mechanisms.Gap {
	if src == nil {
		return pluginAuditGaps(nil, name, instance, true, catap2Claim)
	}
	base := *src
	base.ModuleTalentOverrides = nil
	gaps := pluginAuditGaps(&base, name, instance, true, catap2Claim)
	for _, raw := range src.ModuleTalentOverrides {
		part := PluginSourceSpec{
			CharID: src.CharID, ModuleID: src.ModuleID,
			ModuleTalentOverrides: []json.RawMessage{raw},
		}
		claim := catap2Claim
		if catap2ModuleTraitTalent(raw) {
			claim.TalentKeys = catap2ModuleKeys
		}
		gaps = append(gaps, pluginAuditGaps(&part, name, instance, false, claim)...)
	}
	if _, err := decodeCatap2(src); err != nil {
		gaps = append(gaps, catap2Gap(name, instance, src.SkillID, "invalid_source", err.Error()))
	}
	return gaps
}

func catap2Gap(name string, instance int, skillID, key, reason string) mechanisms.Gap {
	return mechanisms.Gap{
		ID: "catap2." + key, Source: "operator_spec", Status: "unimplemented", CharID: catap2CharID,
		Operator: name, Instance: instance, SourceID: skillID, Key: key, Reason: reason,
	}
}

func (catap2Handler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, catap2SourceKey)
	return catap2Gaps(src, out.Name, row.PlanIdx), true
}

func (catap2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, catap2SourceKey)
	return catap2Gaps(src, op.Name, instance)
}

type catap2State struct {
	cfg                       catap2Config
	charges                   int
	nextComboHits             int
	activationDP, activatedAt float64
}

func (catap2Handler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	if op.spec.Skill == nil {
		return nil
	}
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, catap2SourceKey)
	if err != nil {
		return err
	}
	cfg, err := decodeCatap2(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &catap2State{cfg: cfg})
	return nil
}

func (catap2Handler) OnExit(op *operator, _ float64, _ *Verdict) {
	setOperatorState(op, nil)
}

func catap2SPOnAttack(op *operator) {
	if op.spec.CharID == catap2CharID && !op.skillActive {
		if _, ok := getOperatorState[catap2State](op); ok {
			sk := op.spec.Skill
			op.sp = op.spClock.AddNumeric(op.sp, sk.Increment, sk.SPCost*float64(sk.MaxCharge))
			return
		}
	}
	spOnAttack(op)
}

func (catap2Handler) OnSkillActivate(op *operator, t float64, passive bool, _ *Verdict) {
	state, ok := getOperatorState[catap2State](op)
	if !ok || passive {
		return
	}
	sk := op.spec.Skill
	// activate has already spent one full charge.
	state.charges = 1 + int(math.Floor(op.sp/sk.SPCost))
	op.sp = 0
	op.spClock.Reset()
	state.activationDP = state.cfg.cost
	state.activatedAt = t
	state.nextComboHits = 5
	op.attackTimer = 0
	op.attackClock.Reset()
	op.skillTimer *= 1 + float64(state.charges)*state.cfg.durationPerCharge
}

func (s *catap2State) activationATKBonus() float64 {
	return float64(s.charges)*s.cfg.atkPerCharge + math.Min(s.activationDP, s.cfg.maxDPStacks)*s.cfg.atkPerDP
}

// Process a Catapult request in the same order as the standard skill loop.
func catap2SkillTickFrame(ops []*operator, t float64, spec *Spec, cost *float64, verdict *Verdict) {
	start := 0
	for i, op := range ops {
		if op.spec.CharID != catap2CharID || !op.alive() {
			continue
		}
		state, ok := getOperatorState[catap2State](op)
		if !ok || op.spec.Skill == nil {
			continue
		}
		skillTickFrame(ops[start:i], t, spec, cost, verdict)
		start = i + 1
		before := op.spCharges
		// The shared tick clears manual requests during a skill.
		retrigger := op.skillActive && state.cfg.slot == 2 && op.skillReq
		auto := op.autoSkill
		if *cost < state.cfg.cost {
			op.autoSkill, op.skillReq = false, false
		}
		skillTickFrame(ops[i:start], t, spec, cost, verdict)
		op.autoSkill = auto
		if !op.skillActive {
			continue
		}
		if op.spCharges != before {
			*cost -= state.activationDP
			state.morph(op, t, verdict)
			continue
		}
		// Auto mode preserves the buff until the last active frame.
		autoFinish := auto && op.skillTimer <= gameLogicDT+1e-9
		if state.cfg.slot == 2 && (retrigger || autoFinish) && *cost >= state.cfg.retriggerCost &&
			op.dozeTimer <= 0 && op.stunTimer <= 0 && op.freezeTimer <= 0 {
			state.finish(op, t, cost, verdict, retrigger)
		}
	}
	skillTickFrame(ops[start:], t, spec, cost, verdict)
}

func catap2Targets(op *operator, enemies []*enemy, limit int, t float64) []*enemy {
	// pickTargets already prepends the operator's own blocked enemies.
	ground := make([]*enemy, 0, len(enemies))
	for _, e := range enemies {
		if e.blockedBy != op && !e.spec.IsFlying {
			ground = append(ground, e)
		}
	}
	return pickTargets(op, ground, limit, t)
}

func catap2SkillTargets(op *operator, t float64) []*enemy {
	if op.sim == nil || op.sim.enemies == nil {
		return nil
	}
	enemies := *op.sim.enemies
	return catap2Targets(op, enemies, len(enemies), t)
}

func (s *catap2State) morph(op *operator, t float64, verdict *Verdict) {
	power := op.atk()
	for _, target := range catap2SkillTargets(op, t) {
		if s.cfg.slot == 1 {
			s.combo(op, target, power, 5, "catap2_morph", t, verdict)
		} else {
			catap2Hit(op, target, power, 1, "PHYSICAL", "catap2_morph", t, verdict)
		}
	}
}

func (s *catap2State) finish(op *operator, t float64, cost *float64, verdict *Verdict, manual bool) {
	targets := catap2SkillTargets(op, t)
	if !manual && len(targets) == 0 {
		return
	}
	*cost -= s.cfg.retriggerCost
	s.activationDP += s.cfg.retriggerCost
	power := op.atk()
	for _, target := range targets {
		catap2Hit(op, target, power, s.cfg.s2PhysicalScale, "PHYSICAL", "catap2_finish", t, verdict)
		for i := 0; i < s.charges && target.alive(); i++ {
			catap2Hit(op, target, power, s.cfg.s2ArtsScale, "MAGIC", "catap2_finish", t, verdict)
		}
	}
	deactivate(op)
	op.attackTimer = 0
	op.attackClock.Reset()
}

func (catap2Handler) PerformAttack(op *operator, _ []*operator, enemies []*enemy, power, t float64, verdict *Verdict) bool {
	s, ok := getOperatorState[catap2State](op)
	if !ok || !op.skillActive || s.cfg.slot != 1 {
		return false
	}
	targets := catap2Targets(op, enemies, op.effectiveBlockLimit(), t)
	if len(targets) == 0 {
		return false
	}
	for _, target := range targets {
		s.combo(op, target, power, s.nextComboHits, "catap2_combo", t, verdict)
	}
	if s.nextComboHits == 5 {
		s.nextComboHits = 10
	} else {
		s.nextComboHits = 5
	}
	return true
}

// Resolve each segment separately so defense, RES, shields and death apply per hit.
func (s *catap2State) combo(op *operator, target *enemy, power float64, hits int, kind string, t float64, verdict *Verdict) {
	for i := 0; i < hits && target.alive(); i++ {
		catap2Hit(op, target, power, s.cfg.s1ArtsScale, "MAGIC", kind, t, verdict)
		catap2Hit(op, target, power, 1, "PHYSICAL", kind, t, verdict)
	}
}

func catap2Hit(op *operator, target *enemy, power, scale float64, damageType, kind string, t float64, verdict *Verdict) {
	if !target.alive() {
		return
	}
	res := target.res()
	damage := resolveDamage(power, damageType, scale, target.def(), res, target.dodgeVs(damageType))
	dealt := target.takeTyped(damage, damageType, op, false)
	if dealt <= 0 || verdict == nil {
		return
	}
	verdict.DamageDealt += dealt
	verdict.Events = append(verdict.Events, Event{T: t, Kind: kind, Who: op.spec.Name, Damage: &DamageEventDetail{
		Target: target.spec.Name, TargetIndex: target.index, DamageType: damageType,
		Raw: power * scale, ResBefore: res, Resolved: damage, Dealt: dealt, HPAfter: target.hp,
	}})
	if !target.alive() && !target.pendingReborn() {
		target.deathTime = t
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
	}
}

func (catap2Handler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, active *Profile) error {
	if sk == nil || active == nil {
		return nil
	}
	src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, catap2SourceKey)
	if err != nil {
		return err
	}
	cfg, err := decodeCatap2(src)
	if err != nil {
		return err
	}
	// The shared binder models cost as a refund. Catapult pays it at the skill gate.
	sk.CostGain = 0
	active.TargetRange = &TargetRangeSpec{Cells: src.SkillRangeAbsCells}
	if cfg.slot == 2 {
		active.ATK = out.ATK * (1 + cfg.s2Atk)
		active.DEF = out.DEF * (1 + cfg.s2Def)
	} else if out.AttackTiming != nil {
		timing := *out.AttackTiming
		timing.BaseAttackTime *= 1 + cfg.s1IntervalPct
		active.AttackTiming = &timing
		active.Interval = timingInterval(&timing, 0)
	}
	return nil
}

func (catap2Handler) ModifyATK(op *operator, current float64) float64 {
	if state, ok := getOperatorState[catap2State](op); ok && op.skillActive {
		return current + op.spec.ATK*state.activationATKBonus()
	}
	return current
}

func (catap2Handler) ModifyIncomingDamageTyped(op *operator, amount float64, damageType string, _ []*operator, t float64, _ *Verdict) float64 {
	if !op.skillActive || (damageType != "PHYSICAL" && damageType != "MAGIC") {
		return amount
	}
	if state, ok := getOperatorState[catap2State](op); ok && state.cfg.slot == 2 {
		elapsed := t - state.activatedAt
		// PRTS documents the guard point from 0.16s to 0.29s after activation.
		if elapsed >= 0.16 && elapsed < 0.29 {
			return amount * (1 - state.cfg.guardResistance)
		}
	}
	return amount
}
