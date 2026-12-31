package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

func init() { registerCustomPlugins() }

func registerCustomPlugins() {
	core.RegisterImplementedOperator(kormrCharID, "虎狼丸")
	registerOperatorHandler(kormrHandler{})

	core.RegisterImplementedOperator(confesCharID, "CONFESS-47")
	registerOperatorHandler(confesHandler{})

	core.RegisterImplementedOperator(aigisCharID, "埃癸斯")
	registerOperatorHandler(aigisHandler{})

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

	v := vendlaHandler{declarativePluginOp{
		charID: "char_494_vendla", name: "刺玫", sourceKey: "vendla_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TraitKeys:      map[string]bool{"scale": true},
			TalentKeys:     map[string]bool{"heal_scale": true},
			SkillKeys: map[int]map[string]bool{
				1: {"attack_speed": true},
				2: {"atk_scale": true, "taunt_level": true, "atk": true},
			},
		},
	}}
	core.RegisterImplementedOperator(v.charID, v.name)
	registerOperatorHandler(v)

	er := eratoHandler{declarativePluginOp{
		charID: "char_4043_erato", name: "埃拉托", sourceKey: "erato_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TalentKeys:     map[string]bool{"def_penetrate": true},
			SkillKeys: map[int]map[string]bool{
				1: {"atk_scale": true, "sleep": true},
				2: {"atk": true, "attack_speed": true},
			},
		},
	}}
	core.RegisterImplementedOperator(er.charID, er.name)
	registerOperatorHandler(er)

	pd := puddHandler{declarativePluginOp{
		charID: "char_4004_pudd", name: "布丁", sourceKey: "pudd_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TraitKeys:      map[string]bool{"attack@max_target": true, "attack@sluggish": true},
			TalentKeys:     map[string]bool{"atk": true},
			SkillKeys: map[int]map[string]bool{
				1: {"attack_speed": true},
				2: {"atk": true, "attack@max_target": true},
			},
		},
	}}
	core.RegisterImplementedOperator(pd.charID, pd.name)
	registerOperatorHandler(pd)
}

const (
	kormrCharID    = "char_4220_kormr"
	kormrSourceKey = "kormr_source"

	confesCharID    = "char_4188_confes"
	confesSourceKey = "confes_source"

	aigisCharID    = "char_4218_aigis"
	aigisSourceKey = "aigis_source"
)

// =========================================================================
// 1. char_4220_kormr (虎狼丸)
// =========================================================================

var kormrClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"atk_scale":       true,
		"final_atk_scale": true,
		"fear":            true,
	},
}

type kormrRuntime struct {
	AtkScale      float64
	FinalAtkScale float64
	FearDur       float64
	BurstFired    bool
}

type kormrHandler struct{}

func (kormrHandler) CharID() string { return kormrCharID }

func (kormrHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, kormrSourceKey, src)
}

func (kormrHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, kormrSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, kormrClaimSpec), true
}

func (kormrHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, kormrSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, false, kormrClaimSpec)
}

func (kormrHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, kormrSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("kormr: missing source")
	}
	rt := &kormrRuntime{AtkScale: 1.5, FinalAtkScale: 3.0, FearDur: 4.0}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			rt.AtkScale = v
		}
		if v, ok := nums["final_atk_scale"]; ok && v > 0 {
			rt.FinalAtkScale = v
		}
		if v, ok := nums["fear"]; ok && v > 0 {
			rt.FearDur = v
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (kormrHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != kormrCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[kormrRuntime](op)
		if !ok || rt.BurstFired {
			continue
		}
		// 部署后寻找周围 1.8 格内最近的 1 名敌人发动 6 次无视闪避的法术斩击 + 恐惧
		var best *enemy
		bestDist := math.MaxFloat64
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.isSleeping() {
				continue
			}
			dx, dy := e.position[0]-op.cell[0], e.position[1]-op.cell[1]
			d2 := dx*dx + dy*dy
			if d2 <= 1.8*1.8+1e-9 && d2 < bestDist {
				bestDist = d2
				best = e
			}
		}
		if best == nil {
			continue
		}
		rt.BurstFired = true
		power := op.atk()
		for h := 0; h < 6; h++ {
			if !best.alive() {
				break
			}
			sc := rt.AtkScale
			if h == 5 {
				sc = rt.FinalAtkScale
			}
			dmg := resolveDamage(power, "MAGIC", sc, best.def(), best.res(), 0) // 无视闪避
			dealt := best.takeTyped(dmg, "MAGIC", op, false)
			if dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
		}
		if best.alive() && rt.FearDur > 0 {
			best.sluggishTimer = math.Max(best.sluggishTimer, rt.FearDur)
		}
		if !best.alive() && !best.pendingReborn() && best.deathTime == 0 {
			best.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: best.spec.Name})
			}
		}
	}
}

// =========================================================================
// 2. char_4188_confes (CONFESS-47)
// =========================================================================

var confesClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"cost":  true,
		"cnt":   true,
		"sleep": true,
	},
}

type confesRuntime struct {
	CostGain   float64
	ChargesRem int
	SleepDur   float64
}

type confesHandler struct{}

func (confesHandler) CharID() string { return confesCharID }

func (confesHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, confesSourceKey, src)
}

func (confesHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, confesSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, confesClaimSpec), true
}

func (confesHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, confesSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, false, confesClaimSpec)
}

func (confesHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, confesSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("confes: missing source")
	}
	rt := &confesRuntime{CostGain: 4.0, ChargesRem: 1, SleepDur: 8.0}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["cost"]; ok && v > 0 {
			rt.CostGain = v
		}
		if v, ok := nums["cnt"]; ok && v > 0 {
			rt.ChargesRem = int(math.Round(v))
		}
		if v, ok := nums["sleep"]; ok && v > 0 {
			rt.SleepDur = v
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (confesHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != confesCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[confesRuntime](op)
		if !ok || rt.ChargesRem <= 0 || len(op.blocking) == 0 {
			continue
		}
		target := op.blocking[0]
		if target == nil || !target.alive() {
			continue
		}
		rt.ChargesRem--
		if op.sim != nil && op.sim.cost != nil && spec != nil {
			*op.sim.cost = math.Min(spec.CostMax, *op.sim.cost+rt.CostGain)
		}
		target.applySleep(rt.SleepDur, op, t, verdict)
	}
}

// =========================================================================
// 3. char_4218_aigis (埃癸斯, P3R 联动 5★ 巡空者)
// =========================================================================

const aigisModuleID = "uniequip_002_aigis"

var aigisClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		aigisModuleID: true,
	},
	TalentKeys: map[string]bool{
		"damage_scale":      true,
		"damage_resistance": true,
		"atk_scale":         true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":  true,
			"def":  true,
			"stun": true,
		},
		2: {
			"times":          true,
			"atk_scale":      true,
			"kick_atk_scale": true,
		},
	},
}

type aigisRuntime struct {
	Slot           int
	PhysDmgScale   float64
	PhysDmgResist  float64
	GroundAtkScale float64
	S1StunDur      float64
	S2Times        int
	S2AtkScale     float64
	S2KickAtkScale float64
}

type aigisHandler struct{}

func (aigisHandler) CharID() string { return aigisCharID }

func (aigisHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, aigisSourceKey, src)
}

func (aigisHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if sk != nil && row.Skill == 2 {
		sk.Infinite = false
		sk.Duration = 0
	}
	if act != nil {
		act.DamageType = "PHYSICAL"
	}
	return nil
}

func (aigisHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, aigisSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, aigisClaimSpec), true
}

func (aigisHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, aigisSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, aigisClaimSpec)
}

func (aigisHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, aigisSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, aigisClaimSpec)
}

func (aigisHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, aigisSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("aigis: missing source")
	}
	rt := &aigisRuntime{Slot: src.Slot, PhysDmgScale: 1.0, GroundAtkScale: 1.0}
	applyAigisTalentBB := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["damage_scale"]; ok && v > 0 {
			rt.PhysDmgScale = v
		}
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			rt.PhysDmgResist = v
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			rt.GroundAtkScale = v
		}
	}
	for _, tal := range src.Talents {
		applyAigisTalentBB(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyAigisTalentBB(mTal)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch src.Slot {
		case 1:
			rt.S1StunDur = nums["stun"]
		case 2:
			rt.S2Times = int(math.Round(nums["times"]))
			rt.S2AtkScale = nums["atk_scale"]
			rt.S2KickAtkScale = nums["kick_atk_scale"]
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (aigisHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	rt, ok := getOperatorState[aigisRuntime](op)
	if !ok || dmgType != "PHYSICAL" || rt.PhysDmgScale <= 1.0 {
		return dmg
	}
	return dmg * rt.PhysDmgScale
}

func (aigisHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64 {
	rt, ok := getOperatorState[aigisRuntime](op)
	if !ok || dmgType != "PHYSICAL" || rt.PhysDmgResist <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.PhysDmgResist)
}

func (aigisHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[aigisRuntime](op)
	if !ok || !op.skillActive || rt.Slot != 1 || rt.GroundAtkScale <= 1.0 {
		return false
	}
	// 模组特性：技能开启时降落，攻击造成群体物理伤害且攻击地面敌人时攻击力提升至 110%
	targets := pickTargets(op, enemies, 64, t)
	if len(targets) == 0 {
		return true
	}
	for _, target := range targets {
		if target == nil || !target.alive() {
			continue
		}
		targetPower := power
		if !target.spec.IsFlying && !target.isLevitated() {
			targetPower *= rt.GroundAtkScale
		}
		dmg := resolveDamage(targetPower, "PHYSICAL", 1.0, target.def(), target.res(), target.dodgeVs("PHYSICAL")) * rt.PhysDmgScale
		if dealt := target.takeTyped(dmg, "PHYSICAL", op, false); dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
	return true
}

func (aigisHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[aigisRuntime](op)
	if !ok || rt.Slot != 2 || op.sim == nil || op.sim.enemies == nil {
		return
	}
	// S2「全弹发射」：对范围内敌人连续造成 times 次 atk_scale 物理伤害 + 终结踢击 kick_atk_scale 物理伤害
	// 模组特性：技能开启时降落，攻击地面敌人时攻击力提升至 110%
	power := op.atk()
	targets := pickTargets(op, *op.sim.enemies, 64, t)
	for _, target := range targets {
		if target == nil || !target.alive() {
			continue
		}
		targetPower := power
		if !target.spec.IsFlying && !target.isLevitated() && rt.GroundAtkScale > 1.0 {
			targetPower *= rt.GroundAtkScale
		}
		for h := 0; h < rt.S2Times; h++ {
			if !target.alive() {
				break
			}
			dmg := resolveDamage(targetPower, "PHYSICAL", rt.S2AtkScale, target.def(), target.res(), target.dodgeVs("PHYSICAL")) * rt.PhysDmgScale
			if dealt := target.takeTyped(dmg, "PHYSICAL", op, false); dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
		}
		if target.alive() && rt.S2KickAtkScale > 0 {
			dmg := resolveDamage(targetPower, "PHYSICAL", rt.S2KickAtkScale, target.def(), target.res(), target.dodgeVs("PHYSICAL")) * rt.PhysDmgScale
			if dealt := target.takeTyped(dmg, "PHYSICAL", op, false); dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
}

func (aigisHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[aigisRuntime](op)
	if !ok || rt.Slot != 1 || rt.S1StunDur <= 0 {
		return
	}
	op.applyStun(rt.S1StunDur)
}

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
	Slot    int
	T1Prob  float64
	T1Scale float64
	S2Hits  int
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
	Slot            int
	T1AtkPct        float64
	S1EpRatio       float64
	ExtraEpDmgScale float64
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
	Slot       int
	S2Levitate float64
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
	Slot       int
	T1DR       float64
	S2AoeCD    float64
	S2AoeAccum float64
	S2AtkScale float64
	S2EpRatio  float64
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

// ---- 1. char_494_vendla (刺玫, 咒愈师) ----

type vendlaHandler struct{ declarativePluginOp }

func (h vendlaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.Heals = nil
	out.DamageType = "MAGIC"
	if act != nil {
		act.DamageType = "MAGIC"
	}
	return nil
}

func (h vendlaHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	targets := pickTargets(op, enemies, 1, t)
	if len(targets) == 0 {
		return false
	}
	target := targets[0]
	dmg := resolveDamage(power, "MAGIC", 1.0, target.def(), target.res(), target.dodgeVs("MAGIC"))
	dealt := target.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 {
		if verdict != nil {
			verdict.DamageDealt += dealt
		}
		allies := pickHeals(op, ops, 1)
		for _, a := range allies {
			a.healFromCharacter(op, dmg*0.5, verdict)
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
	return true
}

// ---- 2. char_4043_erato (埃拉托, 沉睡穿透 + S1 沉睡) ----

type eratoRuntime struct {
	Slot         int
	DefPenetrate float64
	S1SleepDur   float64
}

type eratoHandler struct{ declarativePluginOp }

func (h eratoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, h.sourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("erato: missing source")
	}
	rt := &eratoRuntime{Slot: src.Slot, DefPenetrate: 0.5, S1SleepDur: 5.0}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["def_penetrate"]; ok && v > 0 {
			rt.DefPenetrate = v
		}
	}
	if src.OperatorSkill != nil && src.Slot == 1 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["sleep"]; ok && v > 0 {
			rt.S1SleepDur = v
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (h eratoHandler) CanDamageSleeping(op *operator) bool { return true }

func (h eratoHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[eratoRuntime](op)
	if !ok || rt.Slot != 1 || !op.skillActive || target == nil || !target.alive() {
		return
	}
	target.applySleep(rt.S1SleepDur, op, t, verdict)
}

// ---- 3. char_4004_pudd (布丁, 链术师 4 目标 + 停顿) ----

type puddHandler struct{ declarativePluginOp }

func (h puddHandler) MaxTarget(o *operator) (int, bool) { return 4, true }

func (h puddHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	if target != nil && target.alive() {
		target.sluggishTimer = math.Max(target.sluggishTimer, 0.5)
	}
}

const fartthID = "char_430_fartth"

type fartthHandler struct{ declarativePluginOp }
type fartthRuntime struct{ atk, delay, remaining float64 }

func (h fartthHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, h.sourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("fartth: missing %s", h.sourceKey)
	}
	for _, tal := range src.Talents {
		n, _, _ := extractRawBlackboardMap(tal.Raw)
		if n["delay"] > 0 && n["atk"] > 0 {
			setOperatorState(o, &fartthRuntime{atk: n["atk"], delay: n["delay"]})
			return nil
		}
	}
	if src.Elite > 0 {
		return fmt.Errorf("fartth: missing focus blackboard")
	}
	return nil
}

func (fartthHandler) ModifyATK(o *operator, cur float64) float64 {
	if rt, ok := getOperatorState[fartthRuntime](o); ok && rt.remaining <= 1e-9 {
		return cur + o.spec.ATK*rt.atk
	}
	return cur
}

func (fartthHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if rt, ok := getOperatorState[fartthRuntime](o); ok && rt.remaining > 0 && o.alive() {
			rt.remaining -= dt
		}
	}
}

func fartthPlugin() declarativePluginOp {
	return declarativePluginOp{
		charID: "char_430_fartth", name: "远牙", sourceKey: "fartth_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TalentKeys:     map[string]bool{"atk": true, "delay": true, "taunt_level": true},
			SkillKeys: map[int]map[string]bool{
				1: {"atk": true, "attack_speed": true},
				2: {"attack_speed": true},
				3: {"atk": true, "damage_scale": true},
			},
		},
	}
}

func registerFartth(d declarativePluginOp) {
	registerOperatorHandler(fartthHandler{d})
}
