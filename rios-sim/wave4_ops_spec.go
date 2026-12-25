package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

// wave4_ops_spec.go 实现 6 名 5★ 低缺口干员的零冲突插件：
// 1. char_4114_harold (哈洛德, 5★ 行医)
// 2. char_4081_warmy  (温米, 5★ 本源术师)
// 3. char_4131_odda   (奥达, 5★ 撼地者)
// 4. char_4148_philae (菲莱, 5★ 本源铁卫)
// 5. char_4151_tinman (锡人, 5★ 炼金师)
// 6. char_4126_fuze   (导火索, 5★ 强攻手)

const (
	haroldCharID    = "char_4114_harold"
	haroldSourceKey = "harold_source"

	warmyCharID    = "char_4081_warmy"
	warmySourceKey = "warmy_source"

	oddaCharID    = "char_4131_odda"
	oddaSourceKey = "odda_source"

	philaeCharID    = "char_4148_philae"
	philaeSourceKey = "philae_source"

	tinmanCharID    = "char_4151_tinman"
	tinmanSourceKey = "tinman_source"

	fuzeCharID    = "char_4126_fuze"
	fuzeSourceKey = "fuze_source"
)

func init() {
	core.RegisterImplementedOperator(haroldCharID, "哈洛德")
	registerOperatorHandler(haroldHandler{})

	core.RegisterImplementedOperator(warmyCharID, "温米")
	registerOperatorHandler(warmyHandler{})

	core.RegisterImplementedOperator(oddaCharID, "奥达")
	registerOperatorHandler(oddaHandler{})

	core.RegisterImplementedOperator(philaeCharID, "菲莱")
	registerOperatorHandler(philaeHandler{})

	core.RegisterImplementedOperator(tinmanCharID, "锡人")
	registerOperatorHandler(tinmanHandler{})

	core.RegisterImplementedOperator(fuzeCharID, "导火索")
	registerOperatorHandler(fuzeHandler{})
}

// =========================================================================
// 1. char_4114_harold (哈洛德)
// =========================================================================

var haroldClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys:      map[string]bool{"ep_heal_ratio": true},
	TalentKeys:     map[string]bool{"ep_damage_resistance": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk": true},
		2: {"attack_speed": true, "trait_scale": true},
	},
}

type haroldHandler struct{}

func (haroldHandler) CharID() string { return haroldCharID }
func (haroldHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, haroldSourceKey, src)
}
func (haroldHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, haroldSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, haroldClaimSpec), true
}
func (haroldHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, haroldSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, haroldClaimSpec)
}

// =========================================================================
// 2. char_4081_warmy (温米)
// =========================================================================

var warmyClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"ep_damage_scale": true},
	SkillKeys: map[int]map[string]bool{
		1: {"attack_speed": true, "attack@ep_damage_ratio": true},
		2: {"atk": true, "base_attack_time": true, "enhanced_duration": true, "attack@ep_damage_scale": true},
	},
}

type warmyRuntime struct {
	Slot         int
	S1EpRatio    float64
	S2EpDmgScale float64
}

type warmyHandler struct{}

func (warmyHandler) CharID() string { return warmyCharID }
func (warmyHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, warmySourceKey, src)
}
func (warmyHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, warmySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, warmyClaimSpec), true
}
func (warmyHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, warmySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, warmyClaimSpec)
}
func (warmyHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, warmySourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("warmy: missing source")
	}
	rt := &warmyRuntime{Slot: src.Slot}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		rt.S1EpRatio = nums["attack@ep_damage_ratio"]
		rt.S2EpDmgScale = nums["attack@ep_damage_scale"]
	}
	setOperatorState(op, rt)
	return nil
}
func (warmyHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[warmyRuntime](op)
	if !ok || !op.skillActive || target == nil || !target.alive() {
		return
	}
	power := op.atk()
	if rt.Slot == 1 && rt.S1EpRatio > 0 {
		target.applyElementDamage(elemFire, power*rt.S1EpRatio, op, t)
	}
	if rt.Slot == 2 && rt.S2EpDmgScale > 0 && target.element != nil && target.element.anyCooling() {
		edmg := resolveElementDamage(power*rt.S2EpDmgScale, target.spec.EpResistance)
		if d := target.takeTyped(edmg, "ELEMENT", op, false); d > 0 && verdict != nil {
			verdict.DamageDealt += d
		}
	}
}

// =========================================================================
// 3. char_4131_odda (奥达)
// =========================================================================

var oddaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys:      map[string]bool{"attack@ability_range_radius": true, "attack@atk_scale_2": true},
	TalentKeys:     map[string]bool{"count": true, "atk": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true, "ability_range_radius": true},
		2: {"atk": true, "def": true, "attack@value": true, "attack@levitate_duration": true},
	},
}

type oddaRuntime struct {
	Slot         int
	S2Levitate   float64
}

type oddaHandler struct{}

func (oddaHandler) CharID() string { return oddaCharID }
func (oddaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, oddaSourceKey, src)
}
func (oddaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil && row.Skill == 1 {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}
func (oddaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, oddaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, oddaClaimSpec), true
}
func (oddaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, oddaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, oddaClaimSpec)
}
func (oddaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, oddaSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("odda: missing source")
	}
	rt := &oddaRuntime{Slot: src.Slot}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		rt.S2Levitate = nums["attack@levitate_duration"]
	}
	setOperatorState(op, rt)
	return nil
}
func (oddaHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[oddaRuntime](op)
	if !ok || rt.Slot != 2 || !op.skillActive || target == nil || !target.alive() {
		return
	}
	if rt.S2Levitate > 0 {
		target.applyLevitate(rt.S2Levitate)
	}
}

// =========================================================================
// 4. char_4148_philae (菲莱)
// =========================================================================

var philaeClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"damage_resistance": true, "sp": true},
	SkillKeys: map[int]map[string]bool{
		1: {"max_hp": true, "shield_value": true},
		2: {"atk_scale": true, "ep_damage_ratio": true, "atk": true, "aoe_cd": true, "max_hp": true},
	},
}

type philaeRuntime struct {
	Slot         int
	T1DR         float64
	S2AoeCD      float64
	S2AoeAccum   float64
	S2AtkScale   float64
	S2EpRatio    float64
}

type philaeHandler struct{}

func (philaeHandler) CharID() string { return philaeCharID }
func (philaeHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, philaeSourceKey, src)
}
func (philaeHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, philaeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, philaeClaimSpec), true
}
func (philaeHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, philaeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, philaeClaimSpec)
}
func (philaeHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, philaeSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("philae: missing source")
	}
	rt := &philaeRuntime{Slot: src.Slot, S2AoeCD: 2.0}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["damage_resistance"]; ok {
			rt.T1DR = v
		}
	}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["aoe_cd"]; ok && v > 0 {
			rt.S2AoeCD = v
		}
		rt.S2AtkScale = nums["atk_scale"]
		rt.S2EpRatio = nums["ep_damage_ratio"]
	}
	setOperatorState(op, rt)
	return nil
}
func (philaeHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64 {
	rt, ok := getOperatorState[philaeRuntime](op)
	if !ok || rt.T1DR <= 0 || amount <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.T1DR)
}
func (philaeHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != philaeCharID || !op.alive() || !op.skillActive {
			continue
		}
		rt, ok := getOperatorState[philaeRuntime](op)
		if !ok || rt.Slot != 2 || rt.S2AoeCD <= 0 {
			continue
		}
		rt.S2AoeAccum += dt
		if rt.S2AoeAccum >= rt.S2AoeCD {
			rt.S2AoeAccum -= rt.S2AoeCD
			power := op.atk()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				dx, dy := e.position[0]-op.cell[0], e.position[1]-op.cell[1]
				if dx*dx+dy*dy <= 1.5*1.5+1e-9 {
					dmg := resolveDamage(power, "MAGIC", rt.S2AtkScale, e.def(), e.res(), e.dodgeVs("MAGIC"))
					if d := e.takeTyped(dmg, "MAGIC", op, false); d > 0 && verdict != nil {
						verdict.DamageDealt += d
					}
					if rt.S2EpRatio > 0 && e.alive() {
						e.applyElementDamage(elemDark, power*rt.S2EpRatio, op, t)
					}
				}
			}
		}
	}
}

// =========================================================================
// 5. char_4151_tinman (锡人)
// =========================================================================

var tinmanClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"skill@damage_scale": true},
	SkillKeys: map[int]map[string]bool{
		1: {"projectile_delay_time": true, "atk": true, "atk_scale": true, "projectile_range": true},
		2: {"projectile_delay_time": true, "hp_recovery_per_sec_ratio": true, "atk_scale": true, "projectile_range": true},
	},
}

type tinmanHandler struct{}

func (tinmanHandler) CharID() string { return tinmanCharID }
func (tinmanHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, tinmanSourceKey, src)
}
func (tinmanHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}
func (tinmanHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, tinmanSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, tinmanClaimSpec), true
}
func (tinmanHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, tinmanSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, tinmanClaimSpec)
}

// =========================================================================
// 6. char_4126_fuze (导火索)
// =========================================================================

var fuzeClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"prob": true},
	SkillKeys: map[int]map[string]bool{
		1: {"ability_range_forward_extend": true, "atk": true, "attack_speed": true, "attack@trigger_time": true},
		2: {"atk_scale": true, "skill_max_trigger_time": true},
	},
}

type fuzeHandler struct{}

func (fuzeHandler) CharID() string { return fuzeCharID }
func (fuzeHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, fuzeSourceKey, src)
}
func (fuzeHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil && row.Skill == 2 {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}
func (fuzeHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, fuzeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, fuzeClaimSpec), true
}
func (fuzeHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, fuzeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, fuzeClaimSpec)
}
