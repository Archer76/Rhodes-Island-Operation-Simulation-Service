package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	mlynarCharID    = "char_4064_mlynar"
	mlynarSourceKey = "mlynar_4064_source"
	mlynarModuleXID = "uniequip_002_mlynar"
)

func init() {
	core.RegisterImplementedOperator(mlynarCharID, "玛恩纳")
	registerOperatorHandler(mlynarHandler{})
}

var mlynarClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		mlynarModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"atk":           true,
		"init_atk":      true,
		"max_stack_cnt": true,
		"mid_stack_cnt": true,
	},
	TalentKeys: map[string]bool{
		"atk_scale":         true,
		"atk_scale_base":    true,
		"atk_scale_up":      true,
		"cnt":               true,
		"damage_resistance": true,
		"init_atk":          true,
		"taunt_level":       true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack@atk_scale": true,
			"def":              true,
		},
		2: {
			"attack@atk_scale": true,
			"base_attack_time": true,
		},
		3: {
			"atk_scale":         true,
			"attack@atk_scale":  true,
			"attack@max_target": true,
			"per_kill_reduce":   true,
			"trait_up":          true,
		},
	},
}

type MlynarConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	// 解放者特性
	TraitMaxAtk  float64 // 2.0 (+200%)
	TraitInitAtk float64 // 0.0 (modX 1.0 -> +100%)
	TraitRampSec float64 // 40.0

	// T1 游侠
	T1AtkScaleBase float64 // 1.10 (P3+ 1.13, modX 1.20/1.23)
	T1AtkScaleUp   float64 // 1.15 (P3+ 1.18, modX 1.25/1.28)
	T1EnemyCnt     int     // 3
	T1DmgRes       float64 // 0.15 (modX 0.25)

	// T2 无动于衷
	T2TauntLevel   float64 // 1.0
	T2ReflectScale float64 // 0.15 (P5+ 0.18)

	// S1
	S1AtkScale float64 // 2.0
	S1DefPct   float64 // 0.6

	// S2
	S2AtkScale float64 // 1.9
	S2BATAdd   float64 // 0.3

	// S3
	S3AtkScale      float64 // 1.8
	S3TrueScale     float64 // 0.12
	S3MaxTarget     int     // 5
	S3TraitUp       float64 // 2.0
	S3PerKillReduce float64 // -0.1

	SkillRangeAbsCells [][2]int
}

type MlynarRuntime struct {
	Config MlynarConfig

	// 特性叠层时间（0..TraitRampSec），仅在技能未开启时增长
	RampElapsed float64

	// T1 周围敌人数（每帧刷新）
	NearbyEnemies int

	// S2 期间是否击杀过敌人（决定技能结束时是否保留特性攻击力加成）
	S2KilledEnemy bool

	// S3 期间击杀数（每击杀 1 名敌人特性加成降低 10%）
	S3Kills int

	// T2 其他卡西米尔友方承伤追踪
	PrevAllyDamageTaken map[*operator]float64

	// S3 范围内敌人血量追踪（检测其他卡西米尔友方命中并追加 12% 真实伤害）
	PrevEnemyHP map[*enemy]float64
}

func parseMlynarConfig(src *PluginSourceSpec) (MlynarConfig, error) {
	if src == nil {
		return MlynarConfig{}, fmt.Errorf("mlynar: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	modID := strings.TrimSpace(src.ModuleID)
	cfg := MlynarConfig{
		Elite:              src.Elite,
		Potential:          src.Potential,
		Slot:               slot,
		SkillLevel:         src.SkillLevel,
		HasModuleX:         modID == mlynarModuleXID,
		TraitMaxAtk:        2.0,
		TraitInitAtk:       0.0,
		TraitRampSec:       40.0,
		T1AtkScaleBase:     1.10,
		T1AtkScaleUp:       1.15,
		T1EnemyCnt:         3,
		T1DmgRes:           0.15,
		T2TauntLevel:       1.0,
		T2ReflectScale:     0.15,
		S1AtkScale:         2.0,
		S1DefPct:           0.6,
		S2AtkScale:         1.9,
		S2BATAdd:           0.3,
		S3AtkScale:         1.8,
		S3TrueScale:        0.12,
		S3MaxTarget:        5,
		S3TraitUp:          2.0,
		S3PerKillReduce:    -0.1,
		SkillRangeAbsCells: append([][2]int(nil), src.SkillRangeAbsCells...),
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.TraitMaxAtk = v
		}
		if v, ok := nums["max_stack_cnt"]; ok && v > 0 {
			cfg.TraitRampSec = v
		}
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["init_atk"]; ok && v > 0 {
			cfg.TraitInitAtk = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["atk_scale_base"]; ok && v > 0 {
			cfg.T1AtkScaleBase = v
		}
		if v, ok := nums["atk_scale_up"]; ok && v > 0 {
			cfg.T1AtkScaleUp = v
		}
		if v, ok := nums["cnt"]; ok && v > 0 {
			cfg.T1EnemyCnt = int(math.Round(v))
		}
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1DmgRes = v
		}
		if v, ok := nums["taunt_level"]; ok && v != 0 {
			cfg.T2TauntLevel = v
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.T2ReflectScale = v
		}
		if v, ok := nums["init_atk"]; ok && v > 0 {
			cfg.TraitInitAtk = v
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
			if v, ok := nums["attack@atk_scale"]; ok && v > 0 {
				cfg.S1AtkScale = v
			}
			if v, ok := nums["def"]; ok && v != 0 {
				cfg.S1DefPct = v
			}
		case 2:
			if v, ok := nums["attack@atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["base_attack_time"]; ok && v != 0 {
				cfg.S2BATAdd = v
			}
		case 3:
			if v, ok := nums["attack@atk_scale"]; ok && v > 0 {
				cfg.S3AtkScale = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3TrueScale = v
			}
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S3MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["trait_up"]; ok && v > 0 {
				cfg.S3TraitUp = v
			}
			if v, ok := nums["per_kill_reduce"]; ok && v != 0 {
				cfg.S3PerKillReduce = v
			}
		}
	}
	return cfg, nil
}

func isKazimierzAlly(op *operator) bool {
	if op == nil {
		return false
	}
	return op.spec.NationID == "kazimierz" || op.spec.CharID == mlynarCharID
}

func (rt *MlynarRuntime) traitAtkBonus(skillActive bool) float64 {
	if rt == nil {
		return 0
	}
	rampSec := rt.Config.TraitRampSec
	if rampSec <= 0 {
		rampSec = 40.0
	}
	frac := math.Min(1.0, math.Max(0.0, rt.RampElapsed/rampSec))
	initAtk := 0.0
	if rt.Config.HasModuleX && rt.Config.TraitInitAtk > 0 {
		initAtk = rt.Config.TraitInitAtk
	}
	bonus := initAtk + (rt.Config.TraitMaxAtk-initAtk)*frac
	if skillActive && rt.Config.Slot == 3 {
		bonus = bonus*rt.Config.S3TraitUp + float64(rt.S3Kills)*rt.Config.S3PerKillReduce
		if bonus < 0 {
			bonus = 0
		}
	}
	return bonus
}

func (rt *MlynarRuntime) t1AtkMultiplier() float64 {
	if rt == nil {
		return 1.0
	}
	if rt.NearbyEnemies >= rt.Config.T1EnemyCnt && rt.Config.T1AtkScaleUp > 0 {
		return rt.Config.T1AtkScaleUp
	}
	if rt.Config.T1AtkScaleBase > 0 {
		return rt.Config.T1AtkScaleBase
	}
	return 1.0
}

type mlynarHandler struct{}

func (mlynarHandler) CharID() string { return mlynarCharID }

func (mlynarHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseMlynarConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, mlynarSourceKey, src)
}

func (mlynarHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, mlynarSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseMlynarConfig(src)
	if err != nil {
		return err
	}
	if cfg.Slot == 2 && act != nil {
		act.HitCount = 2
	}
	return nil
}

func (mlynarHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, mlynarSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, mlynarClaimSpec), true
}

func (mlynarHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, mlynarSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, mlynarClaimSpec)
}

func (mlynarHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, mlynarSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, mlynarClaimSpec)
}

func (mlynarHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, mlynarSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("mlynar: missing %s", mlynarSourceKey)
	}
	cfg, err := parseMlynarConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &MlynarRuntime{
		Config:              cfg,
		PrevAllyDamageTaken: map[*operator]float64{},
		PrevEnemyHP:         map[*enemy]float64{},
	})
	return nil
}

func (mlynarHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok {
		return
	}
	rt.S2KilledEnemy = false
	rt.S3Kills = 0
	rt.PrevEnemyHP = map[*enemy]float64{}
}

func (mlynarHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok {
		return
	}
	// 技能结束时重置特性攻击力叠层；若 S2 期间击杀过敌人则保留叠层
	if !(rt.Config.Slot == 2 && rt.S2KilledEnemy) {
		rt.RampElapsed = 0
	}
	rt.S2KilledEnemy = false
	rt.S3Kills = 0
	rt.PrevEnemyHP = map[*enemy]float64{}
}

func (mlynarHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok {
		return
	}
	rt.RampElapsed = 0
	rt.S2KilledEnemy = false
	rt.S3Kills = 0
	rt.PrevAllyDamageTaken = map[*operator]float64{}
	rt.PrevEnemyHP = map[*enemy]float64{}
}

// 解放者特性：技能未开启时阻挡数为 0。
func (mlynarHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() {
		return cur
	}
	if !o.skillActive {
		return 0
	}
	return cur
}

// 解放者特性：技能未开启时不进行攻击。
func (mlynarHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	if !op.skillActive {
		return true
	}
	return false
}

// 解放者特性叠层攻击力 + T1「游侠」攻击力倍率（110%/115%，模组 X 120%/125%）。
func (mlynarHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok {
		return cur
	}
	traitBonus := rt.traitAtkBonus(o.skillActive)
	total := cur + o.spec.ATK*traitBonus
	return total * rt.t1AtkMultiplier()
}

// S1「未竟的辉光」：技能期间防御力 +60%。
func (mlynarHandler) ModifyDEF(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || rt.Config.Slot != 1 || rt.Config.S1DefPct <= 0 {
		return cur
	}
	if o.profile() != nil && o.profile().DEF > o.spec.DEF+1e-6 {
		return cur
	}
	return cur + o.spec.DEF*rt.Config.S1DefPct
}

// T1「游侠」：周围存在 >=3 名敌人时，受到的伤害降低 15%（模组 X 25%）。
func (mlynarHandler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok || rt.NearbyEnemies < rt.Config.T1EnemyCnt || rt.Config.T1DmgRes <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.Config.T1DmgRes)
}

// T2「无动于衷」：更容易成为敌人的攻击目标（嘲讽等级 +1）。
func (mlynarHandler) ModifyTauntLevel(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || rt.Config.Elite < 2 {
		return cur
	}
	return cur + rt.Config.T2TauntLevel
}

// S2/S3 技能攻击范围覆盖（S2: 2-3, S3: 3-18）。
func (mlynarHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || (rt.Config.Slot != 2 && rt.Config.Slot != 3) || len(rt.Config.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.Config.SkillRangeAbsCells, true
}

// S2「未决的誓约」：基础攻击间隔 +0.3s。
func (mlynarHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return base
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.Config.S2BATAdd == 0 {
		return base
	}
	if o.spec.AttackTiming != nil && base > o.spec.AttackTiming.BaseAttackTime+1e-6 {
		return base
	}
	return base + rt.Config.S2BATAdd
}

// S1/S2/S3 攻击倍率覆盖。
func (mlynarHandler) AtkScale(o *operator) (float64, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok {
		return 0, false
	}
	switch rt.Config.Slot {
	case 1:
		return rt.Config.S1AtkScale, true
	case 2:
		return rt.Config.S2AtkScale, true
	case 3:
		return rt.Config.S3AtkScale, true
	}
	return 0, false
}

// S2「未决的誓约」：2 连击。
func (mlynarHandler) HitCount(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || rt.Config.Slot != 2 {
		return 0, false
	}
	return 2, true
}

// S3「未照耀的荣光」：同时攻击最多 5 个目标。
func (mlynarHandler) MaxTarget(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[MlynarRuntime](o)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3MaxTarget <= 0 {
		return 0, false
	}
	return rt.Config.S3MaxTarget, true
}

func mlynarRecordKill(op *operator, rt *MlynarRuntime, e *enemy, t float64, verdict *Verdict) {
	if e != nil && !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
		if op != nil && rt != nil && op.skillActive {
			if rt.Config.Slot == 2 {
				rt.S2KilledEnemy = true
			} else if rt.Config.Slot == 3 {
				rt.S3Kills++
			}
		}
	}
}

// T2「无动于衷」：玛恩纳自身受击时反弹 15%（P6 18%）攻击力的真实伤害。
func (mlynarHandler) OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (float64, bool) {
	if op == nil || !op.alive() || attacker == nil || !attacker.alive() {
		return rawDmg, false
	}
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok || rt.Config.Elite < 2 || rt.Config.T2ReflectScale <= 0 {
		return rawDmg, false
	}
	reflectDmg := op.atk() * rt.Config.T2ReflectScale
	if reflectDmg > 0 {
		dealt := attacker.takeTyped(reflectDmg, "TRUE", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		mlynarRecordKill(op, rt, attacker, t, verdict)
	}
	return rawDmg, false
}

// S3「未照耀的荣光」：自身（卡西米尔干员）攻击命中范围内敌人时，额外造成 12% 玛恩纳攻击力的真实伤害。
func (mlynarHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() || !op.skillActive {
		return
	}
	rt, ok := getOperatorState[MlynarRuntime](op)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3TrueScale <= 0 {
		return
	}
	if target.alive() {
		bonusTrue := op.atk() * rt.Config.S3TrueScale
		if bonusTrue > 0 {
			td := target.takeTyped(bonusTrue, "TRUE", op, false)
			if td > 0 && verdict != nil {
				verdict.DamageDealt += td
			}
			mlynarRecordKill(op, rt, target, t, verdict)
		}
	}
}

// S2 击杀保留叠层；S3 每次击杀使特性加成降低 10%。
func (mlynarHandler) OnEnemyKilled(listener *operator, killer *operator, victim *enemy, cost *float64, t float64, verdict *Verdict) {
	if listener == nil || killer == nil || listener != killer || !listener.alive() || !listener.skillActive {
		return
	}
	rt, ok := getOperatorState[MlynarRuntime](listener)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 2:
		rt.S2KilledEnemy = true
	case 3:
		rt.S3Kills++
	}
}

func mlynarInRange(op *operator, e *enemy) bool {
	if op == nil || e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
		return false
	}
	rng := op.targetRange()
	if len(rng) > 0 {
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		return inCells(rng, ec)
	}
	return math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= 3.1
}

func (mlynarHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != mlynarCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[MlynarRuntime](op)
		if !ok {
			continue
		}

		// 1. 解放者特性：技能未开启时攻击力在 40s 内线性叠层
		if !op.skillActive && dt > 0 {
			rampMax := rt.Config.TraitRampSec
			if rampMax <= 0 {
				rampMax = 40.0
			}
			rt.RampElapsed = math.Min(rampMax, rt.RampElapsed+dt)
		}

		// 2. T1「游侠」：统计周围敌人数量（周围 8 格或攻击范围内）
		nearby := 0
		px := math.RoundToEven(op.cell[0])
		py := math.RoundToEven(op.cell[1])
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
				continue
			}
			ex := math.RoundToEven(e.position[0])
			ey := math.RoundToEven(e.position[1])
			if (math.Abs(ex-px) <= 1 && math.Abs(ey-py) <= 1) || mlynarInRange(op, e) {
				nearby++
			}
		}
		rt.NearbyEnemies = nearby

		// 3. T2「无动于衷」：其他【卡西米尔】友方受击时反弹 15%/18% 玛恩纳攻击力的真实伤害
		if rt.Config.Elite >= 2 && rt.Config.T2ReflectScale > 0 {
			for _, ally := range ops {
				if ally == nil || ally == op || !ally.alive() || !isKazimierzAlly(ally) {
					continue
				}
				prev, tracked := rt.PrevAllyDamageTaken[ally]
				if tracked && ally.damageTaken > prev+1e-9 {
					var attacker *enemy
					bestDist := math.Inf(1)
					for _, e := range enemies {
						if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
							continue
						}
						if e.blockedBy == ally {
							attacker = e
							break
						}
						d := math.Hypot(e.position[0]-ally.cell[0], e.position[1]-ally.cell[1])
						if d < bestDist {
							bestDist = d
							attacker = e
						}
					}
					if attacker != nil {
						reflectDmg := op.atk() * rt.Config.T2ReflectScale
						dealt := attacker.takeTyped(reflectDmg, "TRUE", op, false)
						if dealt > 0 && verdict != nil {
							verdict.DamageDealt += dealt
						}
						mlynarRecordKill(op, rt, attacker, t, verdict)
					}
				}
				rt.PrevAllyDamageTaken[ally] = ally.damageTaken
			}
		}

		// 4. S3「未照耀的荣光」：范围内敌人受到其他【卡西米尔】友方攻击时，额外受到 12% 玛恩纳攻击力的真实伤害
		if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3TrueScale > 0 {
			curATK := op.atk()
			for _, e := range enemies {
				if !mlynarInRange(op, e) {
					delete(rt.PrevEnemyHP, e)
					continue
				}
				prevHP, tracked := rt.PrevEnemyHP[e]
				if tracked && e.hp < prevHP-1e-9 && e.lastHitBy != nil && e.lastHitBy != op && isKazimierzAlly(e.lastHitBy) {
					bonusTrue := curATK * rt.Config.S3TrueScale
					dealt := e.takeTyped(bonusTrue, "TRUE", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					mlynarRecordKill(op, rt, e, t, verdict)
				}
				if e.alive() {
					rt.PrevEnemyHP[e] = e.hp
				} else {
					delete(rt.PrevEnemyHP, e)
				}
			}
		}
	}
}
