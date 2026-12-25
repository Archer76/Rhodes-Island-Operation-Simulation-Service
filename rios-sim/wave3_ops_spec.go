package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

// wave3_ops_spec.go 实现 6 名最新低缺口干员的零冲突插件：
// 1. char_4136_phonor (PhonoR-0, 1★ 巫役)
// 2. char_4100_caper  (跃跃, 4★ 回环射手)
// 3. char_499_kaitou  (折光, 5★ 本源术师)
// 4. char_194_leto    (烈夏, 5★ 领主)
// 5. char_4208_wintim (冬时, 4★ 情报官)
// 6. char_4051_akkord (协律, 4★ 轰击术师)

const (
	phonorCharID    = "char_4136_phonor"
	phonorSourceKey = "phonor_source"

	caperCharID    = "char_4100_caper"
	caperSourceKey = "caper_source"

	kaitouCharID    = "char_499_kaitou"
	kaitouSourceKey = "kaitou_source"

	letoCharID    = "char_194_leto"
	letoSourceKey = "leto_source"

	wintimCharID    = "char_4208_wintim"
	wintimSourceKey = "wintim_source"

	akkordCharID    = "char_4051_akkord"
	akkordSourceKey = "akkord_source"
)

func init() {
	core.RegisterImplementedOperator(phonorCharID, "PhonoR-0")
	registerOperatorHandler(phonorHandler{})

	core.RegisterImplementedOperator(caperCharID, "跃跃")
	registerOperatorHandler(caperHandler{})

	core.RegisterImplementedOperator(kaitouCharID, "折光")
	registerOperatorHandler(kaitouHandler{})

	core.RegisterImplementedOperator(letoCharID, "烈夏")
	registerOperatorHandler(letoHandler{})

	core.RegisterImplementedOperator(wintimCharID, "冬时")
	registerOperatorHandler(wintimHandler{})

	core.RegisterImplementedOperator(akkordCharID, "协律")
	registerOperatorHandler(akkordHandler{})
}

// =========================================================================
// 1. char_4136_phonor (PhonoR-0)
// =========================================================================

var phonorClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"duration":                 true,
		"attack@dark_damage_value": true,
		"damage_scale":             true,
	},
}

type phonorRuntime struct {
	ActiveUntil float64
	DarkEP      float64
	DmgScale    float64
}

type phonorHandler struct{}

func (phonorHandler) CharID() string { return phonorCharID }
func (phonorHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, phonorSourceKey, src)
}
func (phonorHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, phonorSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, phonorClaimSpec), true
}
func (phonorHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, phonorSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, false, phonorClaimSpec)
}
func (phonorHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, phonorSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("phonor: missing source")
	}
	dur, ep, sc := 40.0, 60.0, 1.1
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["duration"]; ok && v > 0 {
			dur = v
		}
		if v, ok := nums["attack@dark_damage_value"]; ok && v > 0 {
			ep = v
		}
		if v, ok := nums["damage_scale"]; ok && v > 0 {
			sc = v
		}
	}
	setOperatorState(op, &phonorRuntime{ActiveUntil: t + dur, DarkEP: ep, DmgScale: sc})
	return nil
}
func (phonorHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[phonorRuntime](op)
	if !ok || t > rt.ActiveUntil || target == nil || !target.alive() {
		return
	}
	target.applyElementDamage(elemDark, rt.DarkEP, op, t)
}

// =========================================================================
// 2. char_4100_caper (跃跃)
// =========================================================================

var caperClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"prob":      true,
		"atk_scale": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true},
		2: {"atk": true, "cnt": true},
	},
}

type caperRuntime struct {
	Slot     int
	T1Prob   float64
	T1Scale  float64
	S2Hits   int
}

type caperHandler struct{}

func (caperHandler) CharID() string { return caperCharID }
func (caperHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, caperSourceKey, src)
}
func (caperHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, caperSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, caperClaimSpec), true
}
func (caperHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, caperSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, caperClaimSpec)
}
func (caperHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, caperSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("caper: missing source")
	}
	rt := &caperRuntime{Slot: src.Slot, S2Hits: 2}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["prob"]; ok {
			rt.T1Prob = v
		}
		if v, ok := nums["atk_scale"]; ok {
			rt.T1Scale = v
		}
	}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["cnt"]; ok && v > 0 {
			rt.S2Hits = int(math.Round(v))
		}
	}
	setOperatorState(op, rt)
	return nil
}
func (caperHandler) MaxTarget(o *operator) (int, bool) {
	if rt, ok := getOperatorState[caperRuntime](o); ok && rt.Slot == 2 && o.skillActive && rt.S2Hits > 1 {
		return rt.S2Hits, true
	}
	return 1, false
}

// =========================================================================
// 3. char_499_kaitou (折光)
// =========================================================================

var kaitouClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"atk": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"atk": true, "attack@ep_damage_ratio": true, "attack@extra_ep_damage_scale": true},
		2: {"attack_speed": true, "attack@extra_ep_damage_scale": true},
	},
}

type kaitouRuntime struct {
	Slot              int
	T1AtkPct          float64
	S1EpRatio         float64
	ExtraEpDmgScale   float64
}

type kaitouHandler struct{}

func (kaitouHandler) CharID() string { return kaitouCharID }
func (kaitouHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, kaitouSourceKey, src)
}
func (kaitouHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, kaitouSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, kaitouClaimSpec), true
}
func (kaitouHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, kaitouSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, kaitouClaimSpec)
}
func (kaitouHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, kaitouSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("kaitou: missing source")
	}
	rt := &kaitouRuntime{Slot: src.Slot}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["atk"]; ok {
			rt.T1AtkPct = v
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		rt.S1EpRatio = nums["attack@ep_damage_ratio"]
		rt.ExtraEpDmgScale = nums["attack@extra_ep_damage_scale"]
	}
	setOperatorState(op, rt)
	return nil
}
func (kaitouHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[kaitouRuntime](op)
	if !ok || !op.skillActive || target == nil || !target.alive() {
		return
	}
	power := op.atk()
	if rt.Slot == 1 && rt.S1EpRatio > 0 {
		target.applyElementDamage(elemFire, power*rt.S1EpRatio, op, t)
	}
	if rt.ExtraEpDmgScale > 0 && target.element != nil && target.element.anyCooling() {
		edmg := resolveElementDamage(power*rt.ExtraEpDmgScale, target.spec.EpResistance)
		if d := target.takeTyped(edmg, "ELEMENT", op, false); d > 0 && verdict != nil {
			verdict.DamageDealt += d
		}
	}
}

// =========================================================================
// 4. char_194_leto (烈夏)
// =========================================================================

var letoClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys: map[string]bool{
		"atk_scale": true,
	},
	TalentKeys: map[string]bool{
		"attack_speed": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"atk": true, "attack_speed": true},
		2: {"atk": true, "attack@max_target": true},
	},
}

type letoRuntime struct {
	Slot        int
	S2MaxTarget int
}

type letoHandler struct{}

func (letoHandler) CharID() string { return letoCharID }
func (letoHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, letoSourceKey, src)
}
func (letoHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, letoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, letoClaimSpec), true
}
func (letoHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, letoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, letoClaimSpec)
}
func (letoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, letoSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("leto: missing source")
	}
	rt := &letoRuntime{Slot: src.Slot, S2MaxTarget: 2}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["attack@max_target"]; ok && v > 0 {
			rt.S2MaxTarget = int(math.Round(v))
		}
	}
	setOperatorState(op, rt)
	return nil
}
func (letoHandler) MaxTarget(o *operator) (int, bool) {
	if rt, ok := getOperatorState[letoRuntime](o); ok && rt.Slot == 2 && o.skillActive && rt.S2MaxTarget > 1 {
		return rt.S2MaxTarget, true
	}
	return 1, false
}

// =========================================================================
// 5. char_4208_wintim (冬时)
// =========================================================================

var wintimClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"attack_speed": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"cost": true, "atk_scale": true},
		2: {"attack_speed": true, "attack@sluggish": true, "cost": true},
	},
}

type wintimRuntime struct {
	Slot       int
	S2Sluggish float64
	S2CostGain float64
}

type wintimHandler struct{}

func (wintimHandler) CharID() string { return wintimCharID }
func (wintimHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, wintimSourceKey, src)
}
func (wintimHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, wintimSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, wintimClaimSpec), true
}
func (wintimHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, wintimSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, wintimClaimSpec)
}
func (wintimHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, wintimSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("wintim: missing source")
	}
	rt := &wintimRuntime{Slot: src.Slot}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		rt.S2Sluggish = nums["attack@sluggish"]
		rt.S2CostGain = nums["cost"]
	}
	setOperatorState(op, rt)
	return nil
}
func (wintimHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[wintimRuntime](op)
	if !ok || rt.Slot != 2 || !op.skillActive || target == nil {
		return
	}
	if rt.S2Sluggish > 0 {
		target.sluggishTimer = math.Max(target.sluggishTimer, rt.S2Sluggish)
	}
	if rt.S2CostGain > 0 && op.sim != nil && op.sim.cost != nil && op.sim.spec != nil {
		*op.sim.cost = math.Min(op.sim.spec.CostMax, *op.sim.cost+rt.S2CostGain)
	}
}

// =========================================================================
// 6. char_4051_akkord (协律)
// =========================================================================

var akkordClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"atk": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true},
		2: {"atk": true, "attack@aoe_atk_scale": true, "attack@range_radius": true},
	},
}

type akkordRuntime struct {
	Slot        int
	S2AoeScale  float64
	S2AoeRadius float64
}

type akkordHandler struct{}

func (akkordHandler) CharID() string { return akkordCharID }
func (akkordHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, akkordSourceKey, src)
}
func (akkordHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, akkordSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, akkordClaimSpec), true
}
func (akkordHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, akkordSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, akkordClaimSpec)
}
func (akkordHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, akkordSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("akkord: missing source")
	}
	rt := &akkordRuntime{Slot: src.Slot}
	if src.OperatorSkill != nil && src.Slot == 2 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		rt.S2AoeScale = nums["attack@aoe_atk_scale"]
		rt.S2AoeRadius = nums["attack@range_radius"]
	}
	setOperatorState(op, rt)
	return nil
}
func (akkordHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[akkordRuntime](op)
	if !ok || rt.Slot != 2 || !op.skillActive || rt.S2AoeScale <= 0 || rt.S2AoeRadius <= 0 || target == nil {
		return
	}
	power := op.atk()
	r2 := rt.S2AoeRadius*rt.S2AoeRadius + 1e-9
	for _, other := range enemies {
		if other == nil || !other.alive() || other.leaked || other.offMap || other.isNeutralAlly() {
			continue
		}
		dx, dy := other.position[0]-target.position[0], other.position[1]-target.position[1]
		if dx*dx+dy*dy <= r2 {
			dmg := resolveDamage(power, "MAGIC", rt.S2AoeScale, other.def(), other.res(), other.dodgeVs("MAGIC"))
			if d := other.takeTyped(dmg, "MAGIC", op, false); d > 0 && verdict != nil {
				verdict.DamageDealt += d
			}
		}
	}
}
