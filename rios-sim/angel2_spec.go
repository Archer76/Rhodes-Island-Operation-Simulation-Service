package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	angel2CharID    = "char_1041_angel2"
	angel2SourceKey = "angel2_1041_source"
)

func init() {
	core.RegisterImplementedOperator(angel2CharID, "新约能天使")
	registerOperatorHandler(angel2Handler{})
}

var angel2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{"uniequip_002_angel2": true},
	TraitKeys: map[string]bool{
		"hp_ratio":                         true,
		"angel2_tr[e].hp_ratio":            true,
		"angel2_tr[e].sp_recovery_per_sec": true,
	},
	TalentKeys: map[string]bool{
		"aoe_atk_scale": true,
		"atk":           true,
		"damage_scale":  true,
		"hp_ratio":      true,
		"mult":          true,
		"prob":          true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack@atk_scale":    true,
			"attack@trigger_time": true,
			"range_id":            true,
		},
		2: {
			"addtional_ammo_each": true,
			"attack@atk_scale":    true,
			"attack@trigger_time": true,
			"base_attack_time":    true,
			"max_target":          true,
			"recover_each_cnt":    true,
			"shield_max_duration": true,
			"shield_max_hp_ratio": true,
			"steal":               true,
			"steal_max":           true,
		},
		3: {
			"atk":                     true,
			"attack@atk_scale":        true,
			"attack@cannon_atk_scale": true,
			"attack@sp":               true,
			"attack@trigger_time":     true,
			"max_deploy_character":    true,
		},
	},
}

type Angel2Config struct {
	Elite               int
	Potential           int
	Slot                int
	SkillLevel          int
	TraitDrainRate      float64 // 每秒流失最大生命比例 (0.01)
	ModuleSPHPThreshold float64 // 模组 uniequip_002_angel2：生命值高于 80% 时自然回技加速
	ModuleSPRateBonus   float64 // 模组 uniequip_002_angel2：技力自然回复速度 +0.25/s

	T1HealRatio    float64 // 友方消耗弹药时回复自身最大生命比例 (0.06)
	T1BombProb     float64 // T1「火力电台」轰炸概率（精2: 0.25；模组 Lv2: 0.30, Lv3: 0.35）
	T1BombAtkScale float64 // T1「火力电台」轰炸物理溅射倍率（模组 Lv2: 1.65/1.80, Lv3: 1.85/2.00）

	S1AtkScale float64
	S1Ammo     int

	S2AtkScale      float64
	S2Ammo          int
	S2ExtraAmmo     int
	S2StealAspd     float64
	S2BarrierRatio  float64
	S2BarrierMaxDur float64

	S3AtkScale       float64
	S3CannonAtkScale float64
	S3Ammo           int
	S3SPGrant        float64
}

type Angel2Runtime struct {
	Config           Angel2Config
	NeedS2Steal      bool
	StolenTarget     *operator
	StolenAspd       float64
	SelfBarrier      float64
	SelfBarrierMax   float64
	SelfBarrierDecay float64
	AllyBarrier      float64
	AllyBarrierDecay float64
	LastAmmoBySeq    map[int]int
	S2ShotsFired     int
	S3BurstsFired    int
}

func parseAngel2Config(src *PluginSourceSpec) (Angel2Config, error) {
	if src == nil {
		return Angel2Config{}, fmt.Errorf("angel2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	cfg := Angel2Config{
		Elite:           src.Elite,
		Potential:       src.Potential,
		Slot:            slot,
		SkillLevel:      src.SkillLevel,
		TraitDrainRate:  0.01,
		T1HealRatio:     0.06,
		S1Ammo:          8,
		S2Ammo:          35,
		S2ExtraAmmo:     5,
		S2BarrierMaxDur: 30.0,
		S3Ammo:          50,
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.TraitDrainRate = v
		}
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.TraitDrainRate = v
		}
		if v, ok := nums["angel2_tr[e].hp_ratio"]; ok && v > 0 {
			cfg.ModuleSPHPThreshold = v
		}
		if v, ok := nums["angel2_tr[e].sp_recovery_per_sec"]; ok && v > 0 {
			cfg.ModuleSPRateBonus = v
		}
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.T1HealRatio = v
		}
		if v, ok := nums["prob"]; ok && v > 0 {
			cfg.T1BombProb = v
		}
		if v, ok := nums["aoe_atk_scale"]; ok && v > 0 {
			cfg.T1BombAtkScale = v
		} else if v, ok := nums["damage_scale"]; ok && v > 0 {
			cfg.T1BombAtkScale = v
		}
	}
	for _, mt := range src.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mt)
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.T1HealRatio = v
		}
		if v, ok := nums["prob"]; ok && v > 0 {
			cfg.T1BombProb = v
		}
		if v, ok := nums["aoe_atk_scale"]; ok && v > 0 {
			cfg.T1BombAtkScale = v
		} else if v, ok := nums["damage_scale"]; ok && v > 0 {
			cfg.T1BombAtkScale = v
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			cfg.S1AtkScale = nums["attack@atk_scale"]
			if v, ok := nums["attack@trigger_time"]; ok && v > 0 {
				cfg.S1Ammo = int(math.Round(v))
			}
		case 2:
			cfg.S2AtkScale = nums["attack@atk_scale"]
			if v, ok := nums["attack@trigger_time"]; ok && v > 0 {
				cfg.S2Ammo = int(math.Round(v))
			}
			if v, ok := nums["addtional_ammo_each"]; ok && v > 0 {
				cfg.S2ExtraAmmo = int(math.Round(v))
			}
			cfg.S2StealAspd = nums["steal"]
			cfg.S2BarrierRatio = nums["shield_max_hp_ratio"]
			if v, ok := nums["shield_max_duration"]; ok && v > 0 {
				cfg.S2BarrierMaxDur = v
			}
		case 3:
			cfg.S3AtkScale = nums["attack@atk_scale"]
			cfg.S3CannonAtkScale = nums["attack@cannon_atk_scale"]
			if v, ok := nums["attack@trigger_time"]; ok && v > 0 {
				cfg.S3Ammo = int(math.Round(v))
			}
			cfg.S3SPGrant = nums["attack@sp"]
		}
	}
	return cfg, nil
}

type angel2Handler struct{}

func (angel2Handler) CharID() string { return angel2CharID }

func (angel2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseAngel2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, angel2SourceKey, src)
}

func (angel2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, angel2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseAngel2Config(src)
	if err != nil {
		return err
	}
	if sk != nil {
		sk.Infinite = true
		sk.Duration = -1
		switch cfg.Slot {
		case 1:
			sk.Ammo = cfg.S1Ammo
		case 2:
			sk.Ammo = cfg.S2Ammo
		case 3:
			sk.Ammo = cfg.S3Ammo
		}
	}
	if act != nil {
		act.DamageType = "PHYSICAL"
		switch cfg.Slot {
		case 1:
			if cfg.S1AtkScale > 0 {
				act.AtkScale = cfg.S1AtkScale
			}
		case 2:
			if cfg.S2AtkScale > 0 {
				act.AtkScale = cfg.S2AtkScale
			}
		case 3:
			if cfg.S3AtkScale > 0 {
				act.AtkScale = cfg.S3AtkScale
			}
			act.HitCount = 5
		}
	}
	return nil
}

func (angel2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, angel2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, angel2ClaimSpec), true
}

func (angel2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, angel2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, angel2ClaimSpec)
}

func (angel2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, angel2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, angel2ClaimSpec)
}

func (angel2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, angel2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("angel2: missing %s", angel2SourceKey)
	}
	cfg, err := parseAngel2Config(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &Angel2Runtime{
		Config:        cfg,
		LastAmmoBySeq: map[int]int{},
	})
	return nil
}

func angel2ReleaseSteal(op *operator, rt *Angel2Runtime) {
	if rt.StolenAspd > 0 {
		op.shuAspd -= rt.StolenAspd
		if rt.StolenTarget != nil && rt.StolenTarget.alive() {
			rt.StolenTarget.shuAspd += rt.StolenAspd
		}
		rt.StolenAspd = 0
		rt.StolenTarget = nil
	}
}

func (angel2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Angel2Runtime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		if op.ammoLeft <= 0 {
			op.ammoLeft = rt.Config.S1Ammo
		}
	case 2:
		if op.ammoLeft <= 0 {
			op.ammoLeft = rt.Config.S2Ammo
		}
		rt.NeedS2Steal = true
		rt.S2ShotsFired = 0
	case 3:
		if op.ammoLeft <= 0 {
			op.ammoLeft = rt.Config.S3Ammo
		}
		rt.S3BurstsFired = 0
	}
}

func (angel2Handler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[Angel2Runtime](op); ok {
		angel2ReleaseSteal(op, rt)
		rt.NeedS2Steal = false
	}
}

func (angel2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	if rt, ok := getOperatorState[Angel2Runtime](op); ok {
		angel2ReleaseSteal(op, rt)
	}
}

// 模组 uniequip_002_angel2：生命值高于 80% 时，技力自然回复速度 +0.25/秒。
func (angel2Handler) ModifySPRate(op *operator, curRate float64) float64 {
	if op == nil || !op.alive() || op.spec.MaxHP <= 0 {
		return curRate
	}
	rt, ok := getOperatorState[Angel2Runtime](op)
	if !ok || rt.Config.ModuleSPRateBonus <= 0 {
		return curRate
	}
	if op.hp/op.spec.MaxHP > rt.Config.ModuleSPHPThreshold {
		return curRate + rt.Config.ModuleSPRateBonus
	}
	return curRate
}

func angel2TryBombing(op *operator, rt *Angel2Runtime, sourceOp *operator, spent int, enemies []*enemy, t float64, verdict *Verdict) {
	if op == nil || !op.alive() || rt == nil || sourceOp == nil || spent <= 0 {
		return
	}
	if rt.Config.T1BombProb <= 0 || rt.Config.T1BombAtkScale <= 0 {
		return
	}
	rng := sourceOp.targetRange()
	curATK := op.atk()
	for s := 0; s < spent; s++ {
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
			break
		}
		if !op.ensureProbRNG().chance(rt.Config.T1BombProb) {
			continue
		}
		for _, e := range inRange {
			if !e.alive() {
				continue
			}
			dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.T1BombAtkScale, e.def(), e.res(), 0)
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
		}
	}
}

// S2 屏障吸收伤害
func (angel2Handler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[Angel2Runtime](op)
	if !ok || rt.SelfBarrier <= 0 {
		return amount
	}
	if rt.SelfBarrier >= amount {
		rt.SelfBarrier -= amount
		return 0
	}
	rem := amount - rt.SelfBarrier
	rt.SelfBarrier = 0
	return rem
}

func (angel2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != angel2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Angel2Runtime](op)
		if !ok {
			continue
		}
		// 怪杰特性：每秒流失 1% 最大生命值（最低保留 1 HP，不因自然流血直接消失，由敌方攻击致死）
		if rt.Config.TraitDrainRate > 0 && op.spec.MaxHP > 0 {
			drain := op.spec.MaxHP * rt.Config.TraitDrainRate * dt
			if op.hp-drain > 1.0 {
				op.hp -= drain
			} else if op.hp > 1.0 {
				op.hp = 1.0
			}
		}
		// S2 屏障随时间线性衰减（30s）
		if rt.SelfBarrier > 0 && rt.SelfBarrierDecay > 0 {
			rt.SelfBarrier = math.Max(0, rt.SelfBarrier-rt.SelfBarrierDecay*dt)
		}
		// S2 开技偷取范围内 1 名友方 70 攻速 + 双方 250% 最大生命屏障 + 额外 5 发弹药
		if op.skillActive && rt.Config.Slot == 2 && rt.NeedS2Steal {
			rt.NeedS2Steal = false
			rng := op.targetRange()
			var victim *operator
			for _, ally := range ops {
				if ally == nil || ally == op || !ally.alive() {
					continue
				}
				ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
				if inCells(rng, ac) {
					victim = ally
					break
				}
			}
			if rt.Config.S2BarrierRatio > 0 {
				b := op.spec.MaxHP * rt.Config.S2BarrierRatio
				rt.SelfBarrier = b
				rt.SelfBarrierMax = b
				if rt.Config.S2BarrierMaxDur > 0 {
					rt.SelfBarrierDecay = b / rt.Config.S2BarrierMaxDur
				}
			}
			if victim != nil && rt.Config.S2StealAspd > 0 {
				rt.StolenTarget = victim
				rt.StolenAspd = rt.Config.S2StealAspd
				op.shuAspd += rt.StolenAspd
				victim.shuAspd -= rt.StolenAspd
				op.ammoLeft += rt.Config.S2ExtraAmmo
				if rt.Config.S2BarrierRatio > 0 {
					rt.AllyBarrier = victim.spec.MaxHP * rt.Config.S2BarrierRatio
					if rt.Config.S2BarrierMaxDur > 0 {
						rt.AllyBarrierDecay = rt.AllyBarrier / rt.Config.S2BarrierMaxDur
					}
				}
			}
		}
		// T1「火力电台」：监测其他友方干员弹药消耗，每消耗 1 发回复自身 6% 最大生命值
		if rt.LastAmmoBySeq == nil {
			rt.LastAmmoBySeq = map[int]int{}
		}
		for _, ally := range ops {
			if ally == nil || ally == op || !ally.alive() {
				continue
			}
			prev, seen := rt.LastAmmoBySeq[ally.deploySeq]
			if seen && ally.ammoLeft < prev {
				spent := prev - ally.ammoLeft
				op.heal(op.spec.MaxHP * rt.Config.T1HealRatio * float64(spent))
				angel2TryBombing(op, rt, ally, spent, enemies, t, verdict)
			}
			rt.LastAmmoBySeq[ally.deploySeq] = ally.ammoLeft
		}
	}
}

func (angel2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	rt, ok := getOperatorState[Angel2Runtime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()

	var target *enemy
	bestFly := false
	bestProg := -1.0
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(rng, ec) {
			continue
		}
		if rt.Config.Slot == 1 {
			// S1 优先攻击空中单位
			if target == nil || (e.spec.IsFlying && !bestFly) || (e.spec.IsFlying == bestFly && e.progress > bestProg) {
				target = e
				bestFly = e.spec.IsFlying
				bestProg = e.progress
			}
		} else if target == nil || e.progress > bestProg {
			target = e
			bestProg = e.progress
		}
	}
	if target == nil {
		return true
	}

	curATK := op.atk()
	hits := 1
	ammoCost := 1
	scale := 1.0
	switch rt.Config.Slot {
	case 1:
		scale = rt.Config.S1AtkScale
	case 2:
		scale = rt.Config.S2AtkScale
		rt.S2ShotsFired++
	case 3:
		scale = rt.Config.S3AtkScale
		hits = 5
		ammoCost = 5
		rt.S3BurstsFired++
	}

	for i := 0; i < hits && target.alive(); i++ {
		dmg := resolveDamage(curATK, "PHYSICAL", scale, target.def(), target.res(), 0)
		dealt := target.takeTyped(dmg, "PHYSICAL", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}

	// 自身消耗弹药 -> 触发 T1 回血
	spent := ammoCost
	if op.ammoLeft < spent {
		spent = op.ammoLeft
	}
	op.ammoLeft -= spent
	if spent > 0 && rt.Config.T1HealRatio > 0 {
		op.heal(op.spec.MaxHP * rt.Config.T1HealRatio * float64(spent))
	}
	if spent > 0 {
		angel2TryBombing(op, rt, op, spent, enemies, t, verdict)
	}
	if op.ammoLeft <= 0 {
		deactivate(op)
	}
	return true
}
