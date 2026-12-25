package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

// wave2_ops_spec.go 实现最新一批 4 名干员的零冲突插件：
// 1. char_4220_kormr (虎狼丸, 1★ 剑豪)
// 2. char_4188_confes (CONFESS-47, 1★ 尖兵)
// 3. char_4227_gallus (GALLUS², 1★ 中坚术师)
// 4. char_4218_aigis (埃癸斯, 5★ 巡空者)

const (
	kormrCharID    = "char_4220_kormr"
	kormrSourceKey = "kormr_source"

	confesCharID    = "char_4188_confes"
	confesSourceKey = "confes_source"

	gallusCharID    = "char_4227_gallus"
	gallusSourceKey = "gallus_source"

	aigisCharID    = "char_4218_aigis"
	aigisSourceKey = "aigis_source"
)

func init() {
	core.RegisterImplementedOperator(kormrCharID, "虎狼丸")
	registerOperatorHandler(kormrHandler{})

	core.RegisterImplementedOperator(confesCharID, "CONFESS-47")
	registerOperatorHandler(confesHandler{})

	core.RegisterImplementedOperator(gallusCharID, "GALLUS²")
	registerOperatorHandler(gallusHandler{})

	core.RegisterImplementedOperator(aigisCharID, "埃癸斯")
	registerOperatorHandler(aigisHandler{})
}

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
// 3. char_4227_gallus (GALLUS²)
// =========================================================================

var gallusClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"duration":         true,
		"buff_duration":    true,
		"magic_resistance": true,
	},
}

type gallusRuntime struct {
	ActiveUntil float64
	BuffDur     float64
	ResMulDelta float64
	DebuffUntil map[int]float64
}

type gallusHandler struct{}

func (gallusHandler) CharID() string { return gallusCharID }

func (gallusHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, gallusSourceKey, src)
}

func (gallusHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, gallusSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, gallusClaimSpec), true
}

func (gallusHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, gallusSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, false, gallusClaimSpec)
}

func (gallusHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, gallusSourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("gallus: missing source")
	}
	dur, buffDur, resMul := 20.0, 10.0, -0.25
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["duration"]; ok && v > 0 {
			dur = v
		}
		if v, ok := nums["buff_duration"]; ok && v > 0 {
			buffDur = v
		}
		if v, ok := nums["magic_resistance"]; ok && v != 0 {
			resMul = v
		}
	}
	setOperatorState(op, &gallusRuntime{
		ActiveUntil: t + dur,
		BuffDur:     buffDur,
		ResMulDelta: resMul,
		DebuffUntil: map[int]float64{},
	})
	return nil
}

func (gallusHandler) EnemyResModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64) {
	rt, ok := getOperatorState[gallusRuntime](op)
	if !ok {
		return 0, 0
	}
	if until, has := rt.DebuffUntil[enemyIndex]; has {
		if op.sim == nil || op.sim.time == nil || *op.sim.time < until {
			return rt.ResMulDelta, 0
		}
	}
	return 0, 0
}

func (gallusHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[gallusRuntime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()
	cands := make([]*enemy, 0, 8)
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.isSleeping() {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			cands = append(cands, e)
		}
	}
	if len(cands) == 0 {
		return false
	}
	activeWindow := t <= rt.ActiveUntil
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if activeWindow {
			ad := rt.DebuffUntil[a.index] > t
			bd := rt.DebuffUntil[b.index] > t
			if ad != bd {
				return !ad // 优先未获得此效果的敌人
			}
		}
		if a.tauntLevel() != b.tauntLevel() {
			return a.tauntLevel() > b.tauntLevel()
		}
		return a.progress > b.progress
	})
	target := cands[0]
	if activeWindow {
		rt.DebuffUntil[target.index] = t + rt.BuffDur
	}
	dmg := resolveDamage(power, "MAGIC", 1.0, target.def(), target.res(), target.dodgeVs("MAGIC"))
	dealt := target.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
	}
	if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
		target.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
	return true
}

// =========================================================================
// 4. char_4218_aigis (埃癸斯, P3R 联动 5★ 巡空者)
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
