package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	gladyCharID    = "char_474_glady"
	gladySourceKey = "glady_474_source"
	gladyModuleXID = "uniequip_002_glady"
	gladyModuleYID = "uniequip_003_glady"
)

func init() {
	core.RegisterImplementedOperator(gladyCharID, "歌蕾蒂娅")
	registerOperatorHandler(gladyHandler{})
}

var gladyClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		gladyModuleXID: true,
		gladyModuleYID: true,
	},
	TraitKeys: map[string]bool{
		"dist":     true,
		"interval": true,
		"value":    true,
	},
	TalentKeys: map[string]bool{
		"atk_scale":                           true,
		"attack@delta_force":                  true,
		"attack@range_radius":                 true,
		"damage_resistance":                   true,
		"hp_recovery_per_sec_by_max_hp_ratio": true,
		"skill@delta_force":                   true,
		"skill@range_radius":                  true,
		"value":                               true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale": true,
			"cnt":       true,
			"force":     true,
		},
		2: {
			"attack@atk_scale":  true,
			"attack@force":      true,
			"attack@max_target": true,
			"base_attack_time":  true,
		},
		3: {
			"atk_scale":             true,
			"attack@force":          true,
			"force":                 true,
			"hit_duration":          true,
			"interval":              true,
			"move_speed":            true,
			"projectile_delay_time": true,
		},
	},
}

type GladyConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	AllEnemies bool
	HasModuleX bool
	HasModuleY bool

	// T1 阿戈尔的波涛
	T1RegenRatio float64 // 0.025 (modX 0.035)
	T1DmgRes     float64 // 0.25 (modX 0.30)

	// T2 弱肉强食
	T2WeightLimit float64 // 3.0
	T2AtkScale    float64 // 1.30 (P6 1.36, modY 1.45/1.51)

	// ModX: 拉动距离法伤 800/tile
	ModXDist        float64 // 1.0
	ModXArtsPerTile float64 // 800.0

	// ModY: 距离 >= 2.5 时力度 +1
	ModYRangeRadius float64 // 2.5
	ModYDeltaForce  float64 // 1.0

	// S1
	S1AtkScale  float64 // 2.1
	S1Force     float64 // 2.0
	S1MaxCharge int     // 3

	// S2
	S2BATAdd    float64 // 0.5
	S2MaxTarget int     // 2
	S2AtkScale  float64 // 1.8
	S2Force     float64 // 2.0

	// S3
	S3AtkScale  float64 // 1.3
	S3PullForce float64 // 2.0
	S3EndForce  float64 // 2.0
	S3Interval  float64 // 1.5
	S3MoveSpeed float64 // -0.5
	S3Duration  float64 // 8.0

	SkillRangeAbsCells [][2]int
}

type GladyRuntime struct {
	Config GladyConfig

	// S1 充能强力击就绪标记

	// S3 漩涡运行态
	NeedS3Start    bool
	NeedS3EndPull  bool
	S3Active       bool
	S3VortexTarget *enemy
	S3VortexPos    [2]float64
	S3TickAccum    float64
	S3Slowed       map[*enemy]float64

	// ModX 位移法伤位置追踪
	ModXTrackedPos map[*enemy][2]float64
}

func parseGladyConfig(src *PluginSourceSpec) (GladyConfig, error) {
	if src == nil {
		return GladyConfig{}, fmt.Errorf("glady: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 1
	}
	modID := strings.TrimSpace(src.ModuleID)
	cfg := GladyConfig{
		Elite:      src.Elite,
		Potential:  src.Potential,
		Slot:       slot,
		SkillLevel: src.SkillLevel,
		HasModuleX: modID == gladyModuleXID, AllEnemies: modID == gladyModuleXID && src.ModuleLevel >= 2,
		HasModuleY:         modID == gladyModuleYID,
		T1RegenRatio:       0.025,
		T1DmgRes:           0.25,
		T2WeightLimit:      3.0,
		T2AtkScale:         1.30,
		ModXDist:           1.0,
		ModXArtsPerTile:    800.0,
		ModYRangeRadius:    2.5,
		ModYDeltaForce:     1.0,
		S1AtkScale:         2.1,
		S1Force:            2.0,
		S1MaxCharge:        3,
		S2BATAdd:           0.5,
		S2MaxTarget:        2,
		S2AtkScale:         1.8,
		S2Force:            2.0,
		S3AtkScale:         1.3,
		S3PullForce:        2.0,
		S3EndForce:         2.0,
		S3Interval:         1.5,
		S3MoveSpeed:        -0.5,
		S3Duration:         8.0,
		SkillRangeAbsCells: append([][2]int(nil), src.SkillRangeAbsCells...),
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["dist"]; ok && v > 0 {
			cfg.ModXDist = v
		}
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.ModXArtsPerTile = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["hp_recovery_per_sec_by_max_hp_ratio"]; ok && v > 0 {
			cfg.T1RegenRatio = v
		}
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1DmgRes = v
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.T2AtkScale = v
		}
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.T2WeightLimit = v
		}
		if v, ok := nums["skill@range_radius"]; ok && v > 0 {
			cfg.ModYRangeRadius = v
		}
		if v, ok := nums["skill@delta_force"]; ok && v > 0 {
			cfg.ModYDeltaForce = v
		}
		if v, ok := nums["attack@range_radius"]; ok && v > 0 {
			cfg.ModYRangeRadius = v
		}
		if v, ok := nums["attack@delta_force"]; ok && v > 0 {
			cfg.ModYDeltaForce = v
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
		switch slot {
		case 1:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S1AtkScale = v
			}
			if v, ok := nums["force"]; ok && v != 0 {
				cfg.S1Force = v
			}
			if v, ok := nums["cnt"]; ok && v > 0 {
				cfg.S1MaxCharge = int(math.Round(v))
			}
		case 2:
			if v, ok := nums["base_attack_time"]; ok && v != 0 {
				cfg.S2BATAdd = v
			}
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S2MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["attack@atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["attack@force"]; ok && v != 0 {
				cfg.S2Force = v
			}
		case 3:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3AtkScale = v
			}
			if v, ok := nums["attack@force"]; ok && v != 0 {
				cfg.S3PullForce = v
			}
			if v, ok := nums["force"]; ok && v != 0 {
				cfg.S3EndForce = v
			}
			if v, ok := nums["interval"]; ok && v > 0 {
				cfg.S3Interval = v
			}
			if v, ok := nums["move_speed"]; ok && v != 0 {
				cfg.S3MoveSpeed = v
			}
		}
	}
	return cfg, nil
}

func isAbyssalHunter(op *operator) bool {
	if op == nil {
		return false
	}
	return op.spec.GroupID == "abyssal" || op.spec.CharID == gladyCharID
}

type gladyHandler struct{}

func (gladyHandler) CharID() string { return gladyCharID }

func (gladyHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseGladyConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, gladySourceKey, src)
}

func (gladyHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, gladySourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseGladyConfig(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if sk != nil {
			sk.AutoTrigger = true
			sk.Duration = 0
			if cfg.S1MaxCharge > sk.MaxCharge {
				sk.MaxCharge = cfg.S1MaxCharge
			}
		}
	case 3:
		if sk != nil && sk.Duration <= 0 {
			sk.Duration = cfg.S3Duration
		}
	}
	return nil
}

func (gladyHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, gladySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, gladyClaimSpec), true
}

func (gladyHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, gladySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, gladyClaimSpec)
}

func (gladyHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, gladySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, gladyClaimSpec)
}

func (gladyHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, gladySourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("glady: missing %s", gladySourceKey)
	}
	cfg, err := parseGladyConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &GladyRuntime{
		Config:         cfg,
		S3Slowed:       map[*enemy]float64{},
		ModXTrackedPos: map[*enemy][2]float64{},
	})
	return nil
}

func (gladyHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {

	case 3:
		rt.NeedS3Start = true
		rt.NeedS3EndPull = false
		rt.S3Active = true
		rt.S3TickAccum = 0
		rt.S3VortexTarget = nil
	}
}

func (gladyHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 3 && rt.S3Active {
		gladyClearS3Slow(rt)
		rt.S3Active = false
		rt.NeedS3Start = false
		rt.NeedS3EndPull = true
	}
}

func (gladyHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok {
		return
	}
	gladyClearS3Slow(rt)
	rt.S3Active = false
	rt.NeedS3Start = false
	rt.NeedS3EndPull = false
	rt.S3VortexTarget = nil
	rt.ModXTrackedPos = map[*enemy][2]float64{}
}

func gladyClearS3Slow(rt *GladyRuntime) {
	for e, delta := range rt.S3Slowed {
		if e != nil {
			e.logosMoveDown -= delta
		}
	}
	rt.S3Slowed = map[*enemy]float64{}
}

// S2「水无常形之戟」：攻击范围扩大（rangeId=3-14）。
func (gladyHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[GladyRuntime](o)
	if !ok || rt.Config.Slot != 2 || len(rt.Config.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.Config.SkillRangeAbsCells, true
}

// S2「水无常形之戟」：基础攻击间隔 +0.5s。
func (gladyHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return base
	}
	rt, ok := getOperatorState[GladyRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.Config.S2BATAdd == 0 {
		return base
	}
	if o.spec.AttackTiming != nil && base > o.spec.AttackTiming.BaseAttackTime+1e-6 {
		return base
	}
	return base + rt.Config.S2BATAdd
}

// S2「水无常形之戟」：同时攻击最多 2 个敌人。
func (gladyHandler) MaxTarget(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[GladyRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.Config.S2MaxTarget <= 0 {
		return 0, false
	}
	return rt.Config.S2MaxTarget, true
}

// 模组 X 二级前的减伤仅适用于海怪。普通攻击保留攻击者来源，不能把环境污染当成海怪攻击。
func (gladyHandler) ModifyAllyDamageFromEnemy(owner, target *operator, e *enemy, dmgType string, dmg float64) float64 {
	rt, ok := getOperatorState[GladyRuntime](owner)
	if !ok || rt.Config.AllEnemies || !isAbyssalHunter(target) || e == nil || (dmgType != "PHYSICAL" && dmgType != "MAGIC") {
		return dmg
	}
	for i := len(e.spec.RawSources) - 1; i >= 0; i-- {
		var src struct {
			Tags struct {
				Defined bool     `json:"m_defined"`
				Tags    []string `json:"m_value"`
			} `json:"enemyTags"`
		}
		if json.Unmarshal(e.spec.RawSources[i].Raw, &src) != nil || !src.Tags.Defined {
			continue
		}
		for _, tag := range src.Tags.Tags {
			if tag == "seamonster" {
				return dmg * (1 - rt.Config.T1DmgRes)
			}
		}
		break
	}
	return dmg
}

// X 模组二级及以上对所有敌人的物理和法术伤害提供减免。
func (gladyHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64 {
	if op == nil || !op.alive() || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok || !rt.Config.AllEnemies || rt.Config.T1DmgRes <= 0 {
		return amount
	}
	if dmgType == "PHYSICAL" || dmgType == "MAGIC" {
		return amount * math.Max(0, 1.0-rt.Config.T1DmgRes)
	}
	return amount
}

// T2「弱肉强食」：攻击重量 <= 3 的敌人时攻击力提升至 130%（P6 136%，模组 Y 145%/151%）。
func (gladyHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	if op == nil || target == nil || !op.alive() || dmg <= 0 {
		return dmg
	}
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok || rt.Config.Elite < 2 || rt.Config.T2AtkScale <= 1.0 {
		return dmg
	}
	if target.weight() <= rt.Config.T2WeightLimit+1e-9 {
		return dmg * rt.Config.T2AtkScale
	}
	return dmg
}

func gladyEffectiveATK(rt *GladyRuntime, baseATK float64, e *enemy) float64 {
	if rt != nil && rt.Config.Elite >= 2 && e != nil && e.weight() <= rt.Config.T2WeightLimit+1e-9 && rt.Config.T2AtkScale > 1.0 {
		return baseATK * rt.Config.T2AtkScale
	}
	return baseATK
}

func gladyEffectiveForce(op *operator, rt *GladyRuntime, e *enemy, baseForce float64) float64 {
	if rt != nil && rt.Config.HasModuleY && op != nil && e != nil {
		dist := math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1])
		if dist+1e-9 >= rt.Config.ModYRangeRadius {
			return baseForce + rt.Config.ModYDeltaForce
		}
	}
	return baseForce
}

func gladyApplyPull(op *operator, rt *GladyRuntime, e *enemy, targetPos [2]float64, baseForce float64) {
	if op == nil || rt == nil || e == nil || !e.alive() {
		return
	}
	force := gladyEffectiveForce(op, rt, e, baseForce)
	applyPull(e, targetPos, force, op)
	if rt.Config.HasModuleX && e.disp != nil && e.disp.unbalanced && e.disp.dispSource == op {
		rt.ModXTrackedPos[e] = e.position
	}
}

func gladyRecordKill(e *enemy, t float64, verdict *Verdict) {
	if e != nil && !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

// PerformAttack 接管：
// - S3 期间不进行普攻（专心维持漩涡）
// - S1 充能就绪时打出 210% ATK 物理伤害 + 中等力度拉动
// - S2 期间同时攻击最多 2 名目标（优先被阻挡敌人），180% ATK 物理伤害 + 中等力度拉动
func (gladyHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[GladyRuntime](op)
	if !ok {
		return false
	}
	// S3 期间维持漩涡，不执行普攻
	if op.skillActive && rt.Config.Slot == 3 {
		return true
	}
	// S1 充能强力击
	if rt.Config.Slot == 1 {
		if sk := op.spec.Skill; sk != nil && sk.SPCost > 0 && op.spClock.ReadyNumeric(op.sp, sk.SPCost) {
			targets := pickTargets(op, enemies, 1, t)
			if len(targets) == 0 {
				return false
			}
			op.sp = op.spClock.SpendNumeric(op.sp, sk.SPCost)
			op.spCharges++
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill", Who: op.spec.Name})
			}
			e := targets[0]
			effATK := gladyEffectiveATK(rt, power, e)
			dmg := resolveDamage(effATK, "PHYSICAL", rt.Config.S1AtkScale, e.def(), e.res(), 0)
			dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
			if dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
			if e.alive() {
				gladyApplyPull(op, rt, e, op.cell, rt.Config.S1Force)
			}
			gladyRecordKill(e, t, verdict)
			return true
		}
		return false
	}
	// S2 期间：最多 2 名目标（优先被阻挡敌人），180% ATK 物理 + 拉动
	if op.skillActive && rt.Config.Slot == 2 {
		rng := op.targetRange()
		var blockedCands, otherCands []*enemy
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
				continue
			}
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if !inCells(rng, ec) {
				continue
			}
			if e.blockedBy != nil {
				blockedCands = append(blockedCands, e)
			} else {
				otherCands = append(otherCands, e)
			}
		}
		sortByProgressDesc := func(list []*enemy) {
			for i := 0; i < len(list); i++ {
				for j := i + 1; j < len(list); j++ {
					if list[j].progress > list[i].progress {
						list[i], list[j] = list[j], list[i]
					}
				}
			}
		}
		sortByProgressDesc(blockedCands)
		sortByProgressDesc(otherCands)
		cands := append(blockedCands, otherCands...)
		maxT := rt.Config.S2MaxTarget
		if maxT <= 0 {
			maxT = 2
		}
		if len(cands) > maxT {
			cands = cands[:maxT]
		}
		if len(cands) == 0 {
			return false
		}
		for _, e := range cands {
			effATK := gladyEffectiveATK(rt, power, e)
			dmg := resolveDamage(effATK, "PHYSICAL", rt.Config.S2AtkScale, e.def(), e.res(), 0)
			dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
			if dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
			if e.alive() {
				gladyApplyPull(op, rt, e, op.cell, rt.Config.S2Force)
			}
			gladyRecordKill(e, t, verdict)
		}
		return true
	}
	return false
}

func (gladyHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != gladyCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[GladyRuntime](op)
		if !ok {
			continue
		}

		// 1. T1「阿戈尔的波涛」：在场时所有【深海猎人】每秒回复 2.5%（模组 X 3.5%）最大生命值，
		for _, ally := range ops {
			if ally == nil || !ally.alive() || !isAbyssalHunter(ally) {
				continue
			}
			if rt.Config.T1RegenRatio > 0 && dt > 0 {
				regen := ally.maxHP() * rt.Config.T1RegenRatio * dt
				ally.hp = math.Min(ally.maxHP(), ally.hp+regen)
			}
		}

		// 2. 模组 X：被歌蕾蒂娅拉动的敌人按位移距离受到法术伤害（800 / 格）
		if rt.Config.HasModuleX && rt.Config.ModXArtsPerTile > 0 {
			distUnit := rt.Config.ModXDist
			if distUnit <= 0 {
				distUnit = 1.0
			}
			for e, prevPos := range rt.ModXTrackedPos {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					delete(rt.ModXTrackedPos, e)
					continue
				}
				moved := math.Hypot(e.position[0]-prevPos[0], e.position[1]-prevPos[1])
				if moved > 1e-6 {
					rawArts := (moved / distUnit) * rt.Config.ModXArtsPerTile
					dmg := resolveDamage(rawArts, "MAGIC", 1.0, e.def(), e.res(), 0)
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					gladyRecordKill(e, t, verdict)
					rt.ModXTrackedPos[e] = e.position
				}
				if e.disp == nil || !e.disp.unbalanced || e.disp.dispSource != op {
					delete(rt.ModXTrackedPos, e)
				}
			}
		}

		// 3. S3「碎浪之锚」：锁定远处敌人并束缚，在目标位置生成漩涡（-50% 移速，每 1.5s 130% ATK 法伤 + 拉向中心）
		const vortexRadius = 2.2
		if rt.NeedS3Start && rt.Config.Slot == 3 {
			rt.NeedS3Start = false
			rng := op.targetRange()
			var farthest *enemy
			bestDist := -1.0
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if len(rng) > 0 && !inCells(rng, ec) {
					continue
				}
				d := math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1])
				if d > bestDist {
					bestDist = d
					farthest = e
				}
			}
			if farthest != nil {
				dur := rt.Config.S3Duration
				if op.spec.Skill != nil && op.spec.Skill.Duration > 0 {
					dur = op.spec.Skill.Duration
				}
				farthest.applyBind(dur)
				rt.S3VortexTarget = farthest
				rt.S3VortexPos = farthest.position
			} else {
				rt.S3VortexPos = op.cell
			}
		}

		if op.skillActive && rt.Config.Slot == 3 && rt.S3Active {
			if rt.S3VortexTarget != nil && rt.S3VortexTarget.alive() {
				rt.S3VortexPos = rt.S3VortexTarget.position
			}
			inVortex := map[*enemy]bool{}
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				if math.Hypot(e.position[0]-rt.S3VortexPos[0], e.position[1]-rt.S3VortexPos[1]) <= vortexRadius {
					inVortex[e] = true
					if _, slowed := rt.S3Slowed[e]; !slowed && rt.Config.S3MoveSpeed != 0 {
						e.logosMoveDown += rt.Config.S3MoveSpeed
						rt.S3Slowed[e] = rt.Config.S3MoveSpeed
					}
				}
			}
			for e, delta := range rt.S3Slowed {
				if !inVortex[e] {
					if e != nil {
						e.logosMoveDown -= delta
					}
					delete(rt.S3Slowed, e)
				}
			}
			if rt.Config.S3Interval > 0 {
				rt.S3TickAccum += dt
				for rt.S3TickAccum+1e-9 >= rt.Config.S3Interval {
					rt.S3TickAccum -= rt.Config.S3Interval
					curATK := op.atk()
					for e := range inVortex {
						if !e.alive() {
							continue
						}
						effATK := gladyEffectiveATK(rt, curATK, e)
						dmg := resolveDamage(effATK, "MAGIC", rt.Config.S3AtkScale, e.def(), e.res(), 0)
						dealt := e.takeTyped(dmg, "MAGIC", op, false)
						if dealt > 0 && verdict != nil {
							verdict.DamageDealt += dealt
						}
						if e.alive() {
							gladyApplyPull(op, rt, e, rt.S3VortexPos, rt.Config.S3PullForce)
						}
						gladyRecordKill(e, t, verdict)
					}
				}
			}
		}

		// S3 结束时将漩涡周围敌人拉向歌蕾蒂娅自身
		if rt.NeedS3EndPull {
			rt.NeedS3EndPull = false
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				if math.Hypot(e.position[0]-rt.S3VortexPos[0], e.position[1]-rt.S3VortexPos[1]) <= vortexRadius {
					gladyApplyPull(op, rt, e, op.cell, rt.Config.S3EndForce)
				}
			}
			rt.S3VortexTarget = nil
		}
	}
}
