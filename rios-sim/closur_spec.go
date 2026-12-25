package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	closurCharID    = "char_4228_closur"
	closurSourceKey = "closur_4228_source"
)

func init() {
	core.RegisterImplementedOperator(closurCharID, "可露希尔")
	registerOperatorHandler(closurHandler{})
}

var closurClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{"uniequip_002_closur": true},
	TraitKeys: map[string]bool{
		"atk_scale": true,
	},
	TalentKeys: map[string]bool{
		"atk":          true,
		"cnt":          true,
		"cost":         true,
		"damage_scale": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"cost":         true,
			"cost_add_max": true,
			"cost_per_add": true,
			"shield_cnt":   true,
		},
		2: {
			"atk":                                  true,
			"attack@max_target":                    true,
			"block_cnt":                            true,
			"closur_s_2[add_cost_period].cost":     true,
			"closur_s_2[add_cost_period].interval": true,
			"cost":                                 true,
			"cost_period":                          true,
			"cost_return":                          true,
			"def":                                  true,
		},
		3: {
			"attack@atk_scale":                     true,
			"attack@max_stack_cnt":                 true,
			"attack@slow_down":                     true,
			"attack@slow_down_max":                 true,
			"attack@slow_down_time":                true,
			"attack_trigger_cnt":                   true,
			"base_attack_time":                     true,
			"closur_s_3[add_cost_period].cost":     true,
			"closur_s_3[add_cost_period].interval": true,
			"cost":                                 true,
			"cost_attack_add":                      true,
			"cost_period":                          true,
			"max_trigger_cnt":                      true,
		},
	},
}

type ClosurConfig struct {
	Elite                   int
	Potential               int
	Slot                    int
	SkillLevel              int
	TraitBlockMult          float64 // 1.5
	ModuleReinforceDmgScale float64 // 1.0 (模组 uniequip_002_closur: 0.85，援军受阻挡敌人伤害 -15%)

	T2RhodesAtkPct float64 // 0.04 (模组 Lv2: 0.06, Lv3: 0.08)

	S1BaseCost   float64 // 3
	S1CostPerAdd float64 // 1
	S1CostMax    float64 // 7
	S1ShieldCnt  int     // 1

	S2InstantCost float64 // 10
	S2PeriodCost  float64 // 15
	S2Interval    float64 // 2.0
	S2AllyBlock   int     // 1
	S2MaxTarget   int     // 2

	S3PeriodCost    float64 // 18
	S3Interval      float64 // 1.66
	S3AtkScale      float64 // 2.5
	S3TriggerCnt    int     // 9
	S3MaxTriggerCnt int     // 6
	S3SlowTime      float64 // 3.0
}

type ClosurRuntime struct {
	Config         ClosurConfig
	S1CastCount    int
	PendingCost    float64
	CostAccum      float64
	CostEmitted    float64
	CostTarget     float64
	CostInterval   float64
	NeedS1Shield   bool
	S3AttackCount  int
	S3BonusTargets int
}

func parseClosurConfig(src *PluginSourceSpec) (ClosurConfig, error) {
	if src == nil {
		return ClosurConfig{}, fmt.Errorf("closur: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := ClosurConfig{
		Elite:                   src.Elite,
		Potential:               src.Potential,
		Slot:                    slot,
		SkillLevel:              src.SkillLevel,
		TraitBlockMult:          1.5,
		ModuleReinforceDmgScale: 1.0,
		S1BaseCost:              3,
		S1CostPerAdd:            1,
		S1CostMax:               7,
		S1ShieldCnt:             1,
		S2InstantCost:           10,
		S2PeriodCost:            15,
		S2Interval:              2.0,
		S2AllyBlock:             1,
		S2MaxTarget:             2,
		S3PeriodCost:            18,
		S3Interval:              1.66,
		S3AtkScale:              2.5,
		S3TriggerCnt:            9,
		S3MaxTriggerCnt:         6,
		S3SlowTime:              3.0,
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.TraitBlockMult = v
		}
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2RhodesAtkPct = v
		}
	}
	for _, mt := range src.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mt)
		if v, ok := nums["damage_scale"]; ok && v > 0 && v < 1.0 {
			cfg.ModuleReinforceDmgScale = v
		}
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2RhodesAtkPct = v
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S1BaseCost = v
			}
			if v, ok := nums["cost_per_add"]; ok && v > 0 {
				cfg.S1CostPerAdd = v
			}
			if v, ok := nums["cost_add_max"]; ok && v > 0 {
				cfg.S1CostMax = v
			}
			if v, ok := nums["shield_cnt"]; ok && v > 0 {
				cfg.S1ShieldCnt = int(math.Round(v))
			}
		case 2:
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S2InstantCost = v
			}
			if v, ok := nums["cost_period"]; ok && v > 0 {
				cfg.S2PeriodCost = v
			}
			if v, ok := nums["closur_s_2[add_cost_period].interval"]; ok && v > 0 {
				cfg.S2Interval = v
			}
			if v, ok := nums["block_cnt"]; ok && v > 0 {
				cfg.S2AllyBlock = int(math.Round(v))
			}
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S2MaxTarget = int(math.Round(v))
			}
		case 3:
			if v, ok := nums["cost_period"]; ok && v > 0 {
				cfg.S3PeriodCost = v
			}
			if v, ok := nums["closur_s_3[add_cost_period].interval"]; ok && v > 0 {
				cfg.S3Interval = v
			}
			if v, ok := nums["attack@atk_scale"]; ok && v > 0 {
				cfg.S3AtkScale = v
			}
			if v, ok := nums["attack_trigger_cnt"]; ok && v > 0 {
				cfg.S3TriggerCnt = int(math.Round(v))
			}
			if v, ok := nums["max_trigger_cnt"]; ok && v > 0 {
				cfg.S3MaxTriggerCnt = int(math.Round(v))
			}
			if v, ok := nums["attack@slow_down_time"]; ok && v > 0 {
				cfg.S3SlowTime = v
			}
		}
	}
	return cfg, nil
}

type closurHandler struct{}

func (closurHandler) CharID() string { return closurCharID }

func (closurHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseClosurConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, closurSourceKey, src)
}

func (closurHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, closurSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, closurClaimSpec), true
}

func (closurHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, closurSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, closurClaimSpec)
}

func (closurHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, closurSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, closurClaimSpec)
}

func (closurHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, closurSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("closur: missing %s", closurSourceKey)
	}
	cfg, err := parseClosurConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &ClosurRuntime{Config: cfg})
	return nil
}

func (closurHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[ClosurRuntime](op)
	if !ok {
		return
	}
	rt.CostAccum = 0
	rt.CostEmitted = 0
	switch rt.Config.Slot {
	case 1:
		target := rt.Config.S1BaseCost + float64(rt.S1CastCount)*rt.Config.S1CostPerAdd
		if target > rt.Config.S1CostMax {
			target = rt.Config.S1CostMax
		}
		rt.S1CastCount++
		rt.CostTarget = target
		rt.CostInterval = 8.0 / math.Max(1, target)
		rt.NeedS1Shield = true
	case 2:
		rt.PendingCost += rt.Config.S2InstantCost
		rt.CostTarget = rt.Config.S2PeriodCost
		rt.CostInterval = rt.Config.S2Interval
	case 3:
		rt.CostTarget = rt.Config.S3PeriodCost
		rt.CostInterval = rt.Config.S3Interval
		rt.S3AttackCount = 0
		rt.S3BonusTargets = 0
	}
}

func (closurHandler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[ClosurRuntime](op); ok {
		if rem := rt.CostTarget - rt.CostEmitted; rem > 1e-6 {
			rt.PendingCost += rem
			rt.CostEmitted = rt.CostTarget
		}
		rt.CostAccum = 0
		rt.S3BonusTargets = 0
	}
}

// T2「极限调度」：【罗德岛】干员攻击力 +4%。
func (closurHandler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || target == nil || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[ClosurRuntime](provider)
	if !ok || rt.Config.Elite < 2 || rt.Config.T2RhodesAtkPct <= 0 {
		return 0
	}
	if strings.EqualFold(target.spec.NationID, "rhodes") {
		return rt.Config.T2RhodesAtkPct
	}
	return 0
}

// S2「模型扩展」：攻击范围内援军阻挡数 +1。
func (closurHandler) AllyBlockDeltaFor(provider *operator, target *operator) int {
	if provider == nil || target == nil || provider == target || !provider.alive() || !target.alive() {
		return 0
	}
	if !provider.skillActive {
		return 0
	}
	rt, ok := getOperatorState[ClosurRuntime](provider)
	if !ok || rt.Config.Slot != 2 || rt.Config.S2AllyBlock <= 0 {
		return 0
	}
	tc := [2]int{int(math.RoundToEven(target.cell[0])), int(math.RoundToEven(target.cell[1]))}
	if inCells(provider.targetRange(), tc) {
		return rt.Config.S2AllyBlock
	}
	return 0
}

func (closurHandler) MaxTarget(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[ClosurRuntime](o)
	if !ok {
		return 0, false
	}
	switch rt.Config.Slot {
	case 2:
		return rt.Config.S2MaxTarget, true
	case 3:
		return 1 + rt.S3BonusTargets, true
	}
	return 0, false
}

// 模组 uniequip_002_closur：援军（攻击范围内友方）受到来自自身阻挡敌人的伤害降低 15%（damage_scale=0.85）。
func (closurHandler) ModifyAllyDamageFromEnemy(provider *operator, target *operator, attacker *enemy, dmgType string, dmg float64) float64 {
	if provider == nil || target == nil || attacker == nil || provider == target || !provider.alive() || !target.alive() {
		return dmg
	}
	rt, ok := getOperatorState[ClosurRuntime](provider)
	if !ok || rt.Config.ModuleReinforceDmgScale <= 0 || rt.Config.ModuleReinforceDmgScale >= 1.0 {
		return dmg
	}
	if attacker.blockedBy != target {
		return dmg
	}
	tc := [2]int{int(math.RoundToEven(target.cell[0])), int(math.RoundToEven(target.cell[1]))}
	if inCells(provider.targetRange(), tc) {
		return dmg * rt.Config.ModuleReinforceDmgScale
	}
	return dmg
}

// 特性：攻击援军（攻击范围内友方）阻挡的敌人时攻击力提升至 150%。
func (closurHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	if op == nil || target == nil || target.blockedBy == nil || !op.alive() {
		return dmg
	}
	rt, ok := getOperatorState[ClosurRuntime](op)
	if !ok {
		return dmg
	}
	bc := [2]int{int(math.RoundToEven(target.blockedBy.cell[0])), int(math.RoundToEven(target.blockedBy.cell[1]))}
	if inCells(op.targetRange(), bc) {
		return dmg * rt.Config.TraitBlockMult
	}
	return dmg
}

func (closurHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != closurCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[ClosurRuntime](op)
		if !ok {
			continue
		}
		// S1：立刻使攻击范围内援军获得 1 层护盾（不叠加）
		if rt.NeedS1Shield {
			rt.NeedS1Shield = false
			rng := op.targetRange()
			for _, ally := range ops {
				if ally == nil || ally == op || !ally.alive() {
					continue
				}
				ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
				if inCells(rng, ac) && ally.shieldLayers < rt.Config.S1ShieldCnt {
					ally.shieldLayers = rt.Config.S1ShieldCnt
					if ally.shieldMaxLayers < ally.shieldLayers {
						ally.shieldMaxLayers = ally.shieldLayers
					}
				}
			}
		}
	}
}

func (closurHandler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	total := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != closurCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[ClosurRuntime](op)
		if !ok {
			continue
		}
		if rt.PendingCost > 0 {
			total += rt.PendingCost
			rt.PendingCost = 0
		}
		if !op.skillActive || rt.CostInterval <= 0 || rt.CostEmitted >= rt.CostTarget {
			continue
		}
		rt.CostAccum += dt
		for rt.CostAccum+1e-9 >= rt.CostInterval && rt.CostEmitted < rt.CostTarget {
			rt.CostAccum -= rt.CostInterval
			step := 1.0
			if rt.CostEmitted+step > rt.CostTarget {
				step = rt.CostTarget - rt.CostEmitted
			}
			rt.CostEmitted += step
			total += step
		}
	}
	return total
}

// S3「Q.E.D.」：250% 物理伤害（援军阻挡乘 150%）+ 3s 迟钝 + 每 9 次攻击目标数 +1（最多 +6 → 7 目标）。
func (closurHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	rt, ok := getOperatorState[ClosurRuntime](op)
	if !ok || rt.Config.Slot != 3 {
		return false
	}
	rng := op.targetRange()
	var inRange []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			inRange = append(inRange, e)
		}
	}
	if len(inRange) == 0 {
		return true
	}
	for i := 0; i < len(inRange); i++ {
		for j := i + 1; j < len(inRange); j++ {
			if inRange[j].progress > inRange[i].progress {
				inRange[i], inRange[j] = inRange[j], inRange[i]
			}
		}
	}
	maxT := 1 + rt.S3BonusTargets
	if len(inRange) > maxT {
		inRange = inRange[:maxT]
	}

	curATK := op.atk()
	for _, e := range inRange {
		scale := rt.Config.S3AtkScale
		if e.blockedBy != nil {
			bc := [2]int{int(math.RoundToEven(e.blockedBy.cell[0])), int(math.RoundToEven(e.blockedBy.cell[1]))}
			if inCells(rng, bc) {
				scale *= rt.Config.TraitBlockMult
			}
		}
		dmg := resolveDamage(curATK, "PHYSICAL", scale, e.def(), e.res(), 0)
		dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
			e.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
		}
		if e.alive() && rt.Config.S3SlowTime > 0 {
			e.sluggishTimer = math.Max(e.sluggishTimer, rt.Config.S3SlowTime)
		}
	}
	rt.S3AttackCount++
	if rt.Config.S3TriggerCnt > 0 && rt.S3AttackCount%rt.Config.S3TriggerCnt == 0 && rt.S3BonusTargets < rt.Config.S3MaxTriggerCnt {
		rt.S3BonusTargets++
	}
	return true
}
