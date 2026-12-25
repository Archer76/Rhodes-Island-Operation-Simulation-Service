package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	jcintaCharID    = "char_4237_jcinta"
	jcintaSourceKey = "jcinta_4237_source"
	jcintaModuleXID = "uniequip_002_jcinta"
)

func init() {
	core.RegisterImplementedOperator(jcintaCharID, "嘉辛塔")
	registerOperatorHandler(jcintaHandler{})
}

var jcintaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		jcintaModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"block_cnt": true,
	},
	TalentKeys: map[string]bool{
		"damage_resistance": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"cost":     true,
			"interval": true,
			"value":    true,
		},
		2: {
			"attack@heal_max_target": true,
			"attack@heal_scale":      true,
			"cost":                   true,
			"interval":               true,
			"talent_range_flag":      true,
			"talent_scale":           true,
			"value":                  true,
		},
	},
}

type JcintaConfig struct {
	Elite       int
	Potential   int
	Slot        int
	SkillLevel  int
	HasModuleX  bool
	ModuleLevel int
	ModBlockCnt int

	T1AirDmgRes float64

	TotalCost         float64
	Interval          float64
	CostPerTick       float64
	S2TalentScale     float64
	S2TalentRangeFlag float64
	S2HealScale       float64
	S2HealMaxTarget   int
	S2HealInterval    float64
}

type jcintaAllyDamageTrack struct {
	deploySeq   int
	damageTaken float64
}

type JcintaRuntime struct {
	Config           JcintaConfig
	CostAccum        float64
	CostEmitted      float64
	PendingRemainder float64
	HealAccum        float64
	PrevAllyDamage   map[*operator]jcintaAllyDamageTrack
}

func parseJcintaConfig(src *PluginSourceSpec) (JcintaConfig, error) {
	if src == nil {
		return JcintaConfig{}, fmt.Errorf("jcinta: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 1
	}
	hasModX := strings.TrimSpace(src.ModuleID) == jcintaModuleXID && src.ModuleLevel > 0
	cfg := JcintaConfig{
		Elite:          src.Elite,
		Potential:      src.Potential,
		Slot:           slot,
		SkillLevel:     src.SkillLevel,
		HasModuleX:     hasModX,
		ModuleLevel:    src.ModuleLevel,
		CostPerTick:    1.0,
		S2HealInterval: 1.0,
	}

	if hasModX {
		cfg.ModBlockCnt = 1
		if len(src.ModuleTraitOverride) > 0 {
			nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
			if v, ok := nums["block_cnt"]; ok && v > 0 {
				cfg.ModBlockCnt = int(math.Round(v))
			}
		}
	}

	applyTalent := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1AirDmgRes = v
		}
	}
	for _, tal := range src.Talents {
		applyTalent(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyTalent(mTal)
	}

	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.TotalCost = v
		}
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.Interval = v
		}
		if v, ok := nums["cost"]; ok && v > 0 {
			cfg.CostPerTick = v
		}
		if slot == 2 {
			if v, ok := nums["talent_scale"]; ok && v > 0 {
				cfg.S2TalentScale = v
			}
			if v, ok := nums["talent_range_flag"]; ok {
				cfg.S2TalentRangeFlag = v
			}
			if v, ok := nums["attack@heal_scale"]; ok && v > 0 {
				cfg.S2HealScale = v
			}
			if v, ok := nums["attack@heal_max_target"]; ok && v > 0 {
				cfg.S2HealMaxTarget = int(math.Round(v))
			}
		}
	}

	if cfg.TotalCost <= 0 {
		if slot == 2 {
			cfg.TotalCost = 27
		} else {
			cfg.TotalCost = 18
		}
	}
	if cfg.Interval <= 0 {
		if slot == 2 {
			cfg.Interval = 1.11
		} else {
			cfg.Interval = 0.44
		}
	}
	if slot == 2 {
		if cfg.S2HealMaxTarget <= 0 && cfg.S2HealScale > 0 {
			cfg.S2HealMaxTarget = 1
		}
	}
	return cfg, nil
}

func (rt *JcintaRuntime) effectiveAirShelter(op *operator) float64 {
	if rt == nil || op == nil || !op.alive() || rt.Config.T1AirDmgRes <= 0 {
		return 0
	}
	res := rt.Config.T1AirDmgRes
	if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2TalentScale > 0 {
		res *= rt.Config.S2TalentScale
	}
	if res < 0 {
		return 0
	}
	if res > 1 {
		return 1
	}
	return res
}

func (rt *JcintaRuntime) inTalentRange(op *operator, target *operator) bool {
	if rt == nil || op == nil || target == nil || !op.alive() || !target.alive() {
		return false
	}
	px := int(math.RoundToEven(op.cell[0]))
	py := int(math.RoundToEven(op.cell[1]))
	tx := int(math.RoundToEven(target.cell[0]))
	ty := int(math.RoundToEven(target.cell[1]))
	dx := tx - px
	if dx < 0 {
		dx = -dx
	}
	dy := ty - py
	if dy < 0 {
		dy = -dy
	}
	// S2 期间 talent_range_flag > 0 时范围由 x-4（3x3 九格）扩大为 x-1（曼哈顿距离 <= 2，十三格）
	if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2TalentRangeFlag > 0 {
		return dx+dy <= 2
	}
	return dx <= 1 && dy <= 1
}

func jcintaIsAirShelterDmgType(dmgType string) bool {
	dt := strings.ToUpper(strings.TrimSpace(dmgType))
	return dt == "" || dt == "PHYSICAL" || dt == "MAGIC"
}

func jcintaHasFlyingAttackerFor(ally *operator, enemies []*enemy) bool {
	if ally == nil || !ally.alive() {
		return false
	}
	for _, e := range enemies {
		if e == nil || !e.alive() || e.deathTime >= 0 || e.offMap || e.leaked || e.isNeutralAlly() {
			continue
		}
		if !e.spec.IsFlying || !jcintaIsAirShelterDmgType(e.spec.DamageType) {
			continue
		}
		dist := math.Hypot(e.position[0]-ally.cell[0], e.position[1]-ally.cell[1])
		reach := e.spec.AttackRange
		if reach > 0 {
			if dist <= reach+0.5 {
				return true
			}
		} else if dist <= 1.25 {
			return true
		}
	}
	return false
}

// JcintaAllyAirShelterFor 返回所有在场嘉辛塔对指定友方在面对空中敌人攻击时提供的最高对空庇护减伤比例（同名取最高）。
func JcintaAllyAirShelterFor(ops []*operator, target *operator, attacker *enemy, dmgType string) float64 {
	if target == nil || !target.alive() || attacker == nil || !attacker.spec.IsFlying {
		return 0
	}
	if !jcintaIsAirShelterDmgType(dmgType) {
		return 0
	}
	best := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != jcintaCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[JcintaRuntime](op)
		if !ok || !rt.inTalentRange(op, target) {
			continue
		}
		if s := rt.effectiveAirShelter(op); s > best {
			best = s
		}
	}
	return best
}

type jcintaHandler struct{}

func (jcintaHandler) CharID() string { return jcintaCharID }

func (jcintaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseJcintaConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, jcintaSourceKey, src)
}

func (jcintaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, jcintaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, jcintaClaimSpec), true
}

func (jcintaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, jcintaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, jcintaClaimSpec)
}

func (jcintaHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, jcintaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, jcintaClaimSpec)
}

func (jcintaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, jcintaSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("jcinta: missing %s", jcintaSourceKey)
	}
	cfg, err := parseJcintaConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &JcintaRuntime{
		Config:         cfg,
		PrevAllyDamage: map[*operator]jcintaAllyDamageTrack{},
	})
	return nil
}

func (jcintaHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	setOperatorState(op, nil)
}

func (jcintaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if rt, ok := getOperatorState[JcintaRuntime](op); ok {
		rt.CostAccum = 0
		rt.CostEmitted = 0
		rt.HealAccum = 0
	}
}

func (jcintaHandler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[JcintaRuntime](op); ok {
		if rem := rt.Config.TotalCost - rt.CostEmitted; rem > 1e-6 {
			rt.PendingRemainder += rem
			rt.CostEmitted = rt.Config.TotalCost
		}
		rt.CostAccum = 0
		rt.HealAccum = 0
	}
}

// 特性：技能发动期间阻挡数变为 0。
func (jcintaHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || o.spec.CharID != jcintaCharID {
		return cur
	}
	if o.skillActive {
		return 0
	}
	return cur
}

// 模组 BEA-X「弹射起步」：技能发动期间阻挡数变为 0，但使身前一名干员阻挡数 +1。
func (jcintaHandler) AllyBlockDeltaFor(provider *operator, target *operator) int {
	if provider == nil || target == nil || provider == target || !provider.alive() || !target.alive() {
		return 0
	}
	if !provider.skillActive {
		return 0
	}
	rt, ok := getOperatorState[JcintaRuntime](provider)
	if !ok || !rt.Config.HasModuleX || rt.Config.ModBlockCnt <= 0 {
		return 0
	}
	pCell := [2]int{int(math.RoundToEven(provider.cell[0])), int(math.RoundToEven(provider.cell[1]))}
	tCell := [2]int{int(math.RoundToEven(target.cell[0])), int(math.RoundToEven(target.cell[1]))}
	if pCell == tCell {
		return 0
	}
	if inCells(provider.spec.Range, tCell) {
		return rt.Config.ModBlockCnt
	}
	return 0
}

// S1「支援号令·γ型」与 S2「伞下乘荫」技能期间停止攻击。
func (jcintaHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	return true
}

// 天赋「淑女风范」：嘉辛塔自身受到空中敌人物理/法术伤害时直接按对空庇护减免。
func (jcintaHandler) OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (float64, bool) {
	if op == nil || !op.alive() || op.spec.CharID != jcintaCharID || attacker == nil || rawDmg <= 0 {
		return rawDmg, false
	}
	if !attacker.spec.IsFlying || !jcintaIsAirShelterDmgType(dmgType) {
		return rawDmg, false
	}
	rt, ok := getOperatorState[JcintaRuntime](op)
	if !ok {
		return rawDmg, false
	}
	res := rt.effectiveAirShelter(op)
	if res <= 0 {
		return rawDmg, false
	}
	return rawDmg * math.Max(0, 1.0-res), false
}

func (jcintaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != jcintaCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[JcintaRuntime](op)
		if !ok {
			continue
		}
		if rt.PrevAllyDamage == nil {
			rt.PrevAllyDamage = map[*operator]jcintaAllyDamageTrack{}
		}

		// 1. 天赋「淑女风范」：为天赋范围内其他友方提供对空庇护减伤补偿（自身减伤已在 OnEnemyAttackSegment 直接结算）。
		shelter := rt.effectiveAirShelter(op)
		for _, ally := range ops {
			if ally == nil || ally == op {
				continue
			}
			if !ally.alive() {
				delete(rt.PrevAllyDamage, ally)
				continue
			}
			prev, tracked := rt.PrevAllyDamage[ally]
			if tracked && prev.deploySeq == ally.deploySeq && ally.damageTaken > prev.damageTaken+1e-9 {
				if shelter > 0 && rt.inTalentRange(op, ally) && jcintaHasFlyingAttackerFor(ally, enemies) {
					delta := ally.damageTaken - prev.damageTaken
					ally.hp = math.Min(ally.maxHP(), ally.hp+delta*shelter)
				}
			}
			rt.PrevAllyDamage[ally] = jcintaAllyDamageTrack{
				deploySeq:   ally.deploySeq,
				damageTaken: ally.damageTaken,
			}
		}

		// 2. S2「伞下乘荫」：每秒治疗天赋范围内的 attack@heal_max_target 名友方干员相当于嘉辛塔 attack@heal_scale 攻击力的生命值。
		if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2HealScale > 0 && rt.Config.S2HealMaxTarget > 0 {
			healIv := rt.Config.S2HealInterval
			if healIv <= 0 {
				healIv = 1.0
			}
			rt.HealAccum += dt
			for rt.HealAccum+1e-9 >= healIv {
				rt.HealAccum -= healIv
				var candidates []*operator
				for _, ally := range ops {
					if ally == nil || !ally.alive() || ally.maxHP() <= 0 || ally.hp >= ally.maxHP() {
						continue
					}
					if !ally.acceptsFriendlyHealing() {
						continue
					}
					if !rt.inTalentRange(op, ally) {
						continue
					}
					candidates = append(candidates, ally)
				}
				if len(candidates) == 0 {
					continue
				}
				sort.Slice(candidates, func(i, j int) bool {
					ri := candidates[i].hp / candidates[i].maxHP()
					rj := candidates[j].hp / candidates[j].maxHP()
					if math.Abs(ri-rj) > 1e-9 {
						return ri < rj
					}
					return candidates[i].slot < candidates[j].slot
				})
				n := rt.Config.S2HealMaxTarget
				if n > len(candidates) {
					n = len(candidates)
				}
				healAmt := op.atk() * rt.Config.S2HealScale
				for i := 0; i < n; i++ {
					candidates[i].heal(healAmt)
				}
			}
		}
	}
}

func (jcintaHandler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	totalDelta := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != jcintaCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[JcintaRuntime](op)
		if !ok {
			continue
		}
		if rt.PendingRemainder > 0 {
			totalDelta += rt.PendingRemainder
			rt.PendingRemainder = 0
		}
		if !op.skillActive || rt.Config.Interval <= 0 || rt.CostEmitted >= rt.Config.TotalCost {
			continue
		}
		rt.CostAccum += dt
		for rt.CostAccum+1e-9 >= rt.Config.Interval && rt.CostEmitted < rt.Config.TotalCost {
			rt.CostAccum -= rt.Config.Interval
			step := rt.Config.CostPerTick
			if step <= 0 {
				step = 1.0
			}
			if rt.CostEmitted+step > rt.Config.TotalCost {
				step = rt.Config.TotalCost - rt.CostEmitted
			}
			rt.CostEmitted += step
			totalDelta += step
		}
	}
	return totalDelta
}
