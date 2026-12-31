package main

import (
	"fmt"
	"math"
	"reflect"
	"sort"
)

// --- Entelechia Skills ---

// entelechiaHeartCandle 表示隐德来希技能三「灵与欲的惜别」为敌方召唤的心烛（enemy_5601_entlec）。
// 心烛仅受隐德来希攻击影响，被攻击时原敌人流失同等生命值；不可被萃血偷取生命上限。
type entelechiaHeartCandle struct {
	Source *enemy
	MaxHP  float64
	HP     float64
	DEF    float64
	RES    float64
	Alive  bool
}

// EntelechiaRuntime 管理隐德来希（char_4010_etlchi）基础天赋一与 S1/S2/S3 技能运行态。
type EntelechiaRuntime struct {
	Slot int

	// S1「玫影觅迹」
	S1AtkScale       float64
	S1EmpoweredSwing bool

	// S2「绯红壁合」
	S2AtkScale float64
	S2Interval float64
	S2Timer    float64
	S2Ally     *operator

	// S3「灵与欲的惜别」
	S3MaxTarget  int
	S3MaxHPScale float64
	S3DEFScale   float64
	S3RESScale   float64
	S3Candles    []*entelechiaHeartCandle

	// 基础天赋一（E1/E2 未装备 Mod 2/3 时使用；Mod 2/3 仍走 ExactModuleTalent 精确通道）
	BaseStealStep    float64
	BaseStealMax     float64
	BaseStealBaseHP  float64
	BaseStealExpect  float64
	BaseStealAmount  float64
	BaseStealTargets map[*enemy]entelechiaStealTarget
	BaseDOTValue     float64
	BaseDOTDuration  float64
}

func newEntelechiaRuntime(op *operator) *EntelechiaRuntime {
	if op == nil || op.spec.CharID != entelechiaCharID {
		return nil
	}
	src := op.spec.EntelechiaSource
	rt := &EntelechiaRuntime{
		BaseStealBaseHP:  op.spec.MaxHP,
		BaseStealExpect:  op.spec.MaxHP,
		BaseStealTargets: make(map[*enemy]entelechiaStealTarget),
	}
	if src == nil {
		return rt
	}
	rt.Slot = src.Slot
	rt.BaseStealStep = src.Talent1StealHP
	rt.BaseStealMax = src.Talent1StealHPMax
	rt.BaseDOTValue = src.Talent1DOTValue
	rt.BaseDOTDuration = src.Talent1DOTDuration

	switch src.Slot {
	case 1:
		rt.S1AtkScale = src.SkillBlackboard["atk_scale"]
		if rt.S1AtkScale <= 0 {
			rt.S1AtkScale = 1.1
		}
	case 2:
		rt.S2AtkScale = src.SkillBlackboard["atk_scale"]
		if rt.S2AtkScale <= 0 {
			rt.S2AtkScale = 1.3
		}
		rt.S2Interval = src.SkillBlackboard["interval"]
		if rt.S2Interval <= 0 {
			rt.S2Interval = 0.5
		}
	case 3:
		rt.S3MaxTarget = int(math.Round(src.SkillBlackboard["attack@max_target"]))
		if rt.S3MaxTarget <= 0 {
			rt.S3MaxTarget = 3
		}
		rt.S3MaxHPScale = src.SkillBlackboard["attack@max_hp_scale"]
		if rt.S3MaxHPScale <= 0 {
			rt.S3MaxHPScale = 0.6
		}
		rt.S3DEFScale = src.SkillBlackboard["attack@def_scale"]
		if rt.S3DEFScale <= 0 {
			rt.S3DEFScale = 1.0
		}
		rt.S3RESScale = src.SkillBlackboard["attack@magic_resistance_scale"]
		if rt.S3RESScale <= 0 {
			rt.S3RESScale = 1.0
		}
	}
	return rt
}

// TryConsumeS1Attack 在隐德来希携带 S1「玫影觅迹」且技力满时，于本次出手消费技力并激活 2 连击强击。
func (rt *EntelechiaRuntime) TryConsumeS1Attack(op *operator, t float64, verdict *Verdict) bool {
	if rt == nil || op == nil || rt.Slot != 1 || op.spec.Skill == nil {
		return false
	}
	sk := op.spec.Skill
	if sk.SPCost <= 0 || op.sp < sk.SPCost-1e-9 {
		return false
	}
	op.sp = op.spClock.SpendNumeric(op.sp, sk.SPCost)
	op.spCharges++
	rt.S1EmpoweredSwing = true
	if traceOn {
		trace("SKILL t=%.4f op=%s activate sp_cost=%.1f duration=0.00 infinite=false ammo=0",
			t, op.spec.Name, sk.SPCost)
	}
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill", Who: op.spec.Name})
	}
	return true
}

// OnSkillActivate 处理隐德来希 S2（选定同伴召唤血镰）与 S3（召唤心烛）的开技瞬间逻辑。
func (rt *EntelechiaRuntime) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if rt == nil || op == nil || !op.alive() {
		return
	}
	switch rt.Slot {
	case 2:
		rt.S2Timer = 0
		rt.S2Ally = pickEntelechiaS2Ally(op)
	case 3:
		rt.S3Candles = summonEntelechiaS3Candles(op, rt, t, verdict)
	}
}

// OnSkillDeactivate 在 S2/S3 结束时清理血镰与心烛状态。
func (rt *EntelechiaRuntime) OnSkillDeactivate(op *operator) {
	if rt == nil {
		return
	}
	rt.S2Timer = 0
	rt.S2Ally = nil
	rt.S3Candles = nil
}

// OnExit 在隐德来希离场（撤退或阵亡）时清理 S2/S3 运行态。
func (rt *EntelechiaRuntime) OnExit() {
	if rt == nil {
		return
	}
	rt.S1EmpoweredSwing = false
	rt.S2Timer = 0
	rt.S2Ally = nil
	rt.S3Candles = nil
}

// pickEntelechiaS2Ally 为 S2「绯红壁合」挑选 1 名其他存活地面友方单位（优先周围 3×3 敌人数最多者）。
func pickEntelechiaS2Ally(op *operator) *operator {
	if op == nil || op.sim == nil || op.sim.objs == nil {
		return nil
	}
	var highland [][2]int
	if op.sim.spec != nil {
		highland = op.sim.spec.HighlandCells
	}
	var enemies []*enemy
	if op.sim.enemies != nil {
		enemies = op.sim.operatorEnemies()
	}
	var best *operator
	bestCount := -1
	for _, other := range *op.sim.objs {
		if other == nil || other == op || !other.alive() {
			continue
		}
		c := cellOf(other.cell)
		if len(highland) > 0 && inCells(highland, c) {
			continue
		}
		cnt := 0
		for _, e := range enemies {
			if e == nil || !e.alive() || e.offMap || e.leaked || e.spec.IsFlying {
				continue
			}
			if entelechiaIn3x3(c, cellOf(e.position)) {
				cnt++
			}
		}
		if cnt > bestCount {
			bestCount = cnt
			best = other
		}
	}
	return best
}

func entelechiaIn3x3(center, target [2]int) bool {
	dx := target[0] - center[0]
	if dx < 0 {
		dx = -dx
	}
	dy := target[1] - center[1]
	if dy < 0 {
		dy = -dy
	}
	return dx <= 1 && dy <= 1
}

// summonEntelechiaS3Candles 在 S3 开技瞬间为攻击范围内最多 3 名生命值最高的地面敌人召唤心烛。
func summonEntelechiaS3Candles(op *operator, rt *EntelechiaRuntime, t float64, verdict *Verdict) []*entelechiaHeartCandle {
	if op == nil || rt == nil || op.sim == nil || op.sim.enemies == nil {
		return nil
	}
	cells := op.targetRange()
	var cands []*enemy
	for _, e := range op.sim.operatorEnemies() {
		if e == nil || !e.alive() || e.offMap || e.leaked || e.spec.IsFlying {
			continue
		}
		if e.spec.CountVisibility != nil && (e.spec.CountVisibility.Hidden || e.spec.CountVisibility.Camouflage) {
			continue
		}
		if !inCells(cells, cellOf(e.position)) {
			continue
		}
		cands = append(cands, e)
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].hp != cands[j].hp {
			return cands[i].hp > cands[j].hp
		}
		return cands[i].index < cands[j].index
	})
	limit := rt.S3MaxTarget
	if limit > len(cands) {
		limit = len(cands)
	}
	candles := make([]*entelechiaHeartCandle, 0, limit)
	for i := 0; i < limit; i++ {
		src := cands[i]
		hp := math.Max(1.0, src.hp*rt.S3MaxHPScale)
		candles = append(candles, &entelechiaHeartCandle{
			Source: src,
			MaxHP:  hp,
			HP:     hp,
			DEF:    src.def() * rt.S3DEFScale,
			RES:    src.res() * rt.S3RESScale,
			Alive:  true,
		})
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "entelechia_s3_candle_summon", Who: op.spec.Name,
			})
		}
	}
	return candles
}

// entelechiaHasAliveCandles 判断 S3 期间是否仍有存活心烛（即使无真敌在射程内仍可继续挥镰）。
func entelechiaHasAliveCandles(op *operator) bool {
	if op == nil || op.spec.CharID != entelechiaCharID || !op.skillActive || op.entelechiaRuntime == nil || op.entelechiaRuntime.Slot != 3 {
		return false
	}
	for _, c := range op.entelechiaRuntime.S3Candles {
		if c != nil && c.Alive && c.HP > 0 {
			return true
		}
	}
	return false
}

// entelechiaAttackS3Candles 在 S3 每次挥镰时同步攻击所有存活心烛：
// 至少造成 35% 攻击力伤害，并将实扣伤害等价流失至原敌人。返回本次命中的心烛数（计入收割者特性回血）。
func entelechiaAttackS3Candles(op *operator, power, scale, t float64, verdict *Verdict) int {
	if op == nil || !op.skillActive || op.entelechiaRuntime == nil || op.entelechiaRuntime.Slot != 3 {
		return 0
	}
	hits := 0
	minDmg := power * 0.35
	for _, c := range op.entelechiaRuntime.S3Candles {
		if c == nil || !c.Alive || c.HP <= 0 {
			continue
		}
		dmg := resolveDamage(power, "PHYSICAL", scale, c.DEF, c.RES, 0)
		if dmg < minDmg {
			dmg = minDmg
		}
		dealt := math.Min(c.HP, dmg)
		if dealt <= 0 {
			continue
		}
		c.HP -= dealt
		hits++
		if c.HP <= 1e-9 {
			c.HP = 0
			c.Alive = false
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "entelechia_s3_candle_destroy", Who: op.spec.Name,
				})
			}
		}
		// 心烛受击时原敌人流失同等生命值
		if c.Source != nil && c.Source.alive() {
			loss := c.Source.takeTyped(dealt, "TRUE", op, false)
			if verdict != nil && loss > 0 {
				verdict.DamageDealt += loss
				if !c.Source.alive() && !c.Source.pendingReborn() {
					c.Source.deathTime = t
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "kill", Who: c.Source.spec.Name,
					})
				}
			}
		}
	}
	return hits
}

// entelechiaStealBeforeDamage 执行隐德来希第一天赋「萃血」的伤害前生命上限偷取：
// Mod 2/3 走精确 entelechiaStealStore；E1/E2 未装备 Mod 2/3 走基础天赋数值；E0 天赋未解锁则无操作。
func entelechiaStealBeforeDamage(op *operator, target *enemy, t float64) {
	if op == nil || target == nil || !op.alive() || !target.alive() {
		return
	}
	if op.entelechiaSteal != nil {
		_, _ = op.entelechiaSteal.beforeDamage(t, target, entelechiaStealEligible, true)
		return
	}
	rt := op.entelechiaRuntime
	if rt == nil || rt.BaseStealStep <= 0 || rt.BaseStealMax <= 0 {
		return
	}
	if op.spec.MaxHP != rt.BaseStealExpect || !validEntelechiaHP(op.spec.MaxHP, op.hp) {
		return
	}
	entry, ok := rt.BaseStealTargets[target]
	if !ok {
		entry = entelechiaStealTarget{base: target.spec.HP, expected: target.spec.HP}
	}
	if target.spec.HP != entry.expected || !validEntelechiaHP(target.spec.HP, target.hp) {
		return
	}
	own := math.Min(rt.BaseStealMax, rt.BaseStealAmount+rt.BaseStealStep)
	enemyAmount := math.Min(rt.BaseStealMax, entry.amount+rt.BaseStealStep)
	ownMax := rt.BaseStealBaseHP + own
	enemyMax := math.Max(1, entry.base-enemyAmount)
	ownHP, enemyHP := op.hp, target.hp
	if ownMax != rt.BaseStealExpect {
		ownHP = op.hp / rt.BaseStealExpect * ownMax
	}
	if enemyMax != entry.expected {
		enemyHP = target.hp / entry.expected * enemyMax
	}
	if !validEntelechiaHP(ownMax, ownHP) || !validEntelechiaHP(enemyMax, enemyHP) {
		return
	}
	op.spec.MaxHP = ownMax
	op.hp = ownHP
	rt.BaseStealAmount = own
	rt.BaseStealExpect = ownMax
	target.spec.HP = enemyMax
	target.hp = enemyHP
	entry.amount = enemyAmount
	entry.expected = enemyMax
	rt.BaseStealTargets[target] = entry
}

// entelechiaApplyDOT 在命中敌人后挂上/刷新第一天赋「萃血」法术 DoT（E0 天赋未解锁时不挂）。
func entelechiaApplyDOT(op *operator, target *enemy, t float64) {
	if op == nil || target == nil || op.entelechiaDOTTargets == nil {
		return
	}
	dotDur := 0.0
	dotVal := 0.0
	if op.spec.EntelechiaSource != nil {
		dotDur = op.spec.EntelechiaSource.Talent1DOTDuration
		dotVal = op.spec.EntelechiaSource.Talent1DOTValue
	} else if op.spec.ExactModuleTalent != nil {
		dotDur = bbValue(op.spec.ExactModuleTalent.Blackboard, "dot_duration", 5.0)
		dotVal = bbValue(op.spec.ExactModuleTalent.Blackboard, "magic_value", 0)
	}
	if dotDur <= 0 || dotVal <= 0 {
		return
	}
	op.entelechiaDOTTargets[target] = t + dotDur
}

// entelechiaConsumeDOTPulseBase 处理无 Mod 2/3 时的基础萃血 DoT 脉冲。
func entelechiaConsumeDOTPulseBase(op *operator, t float64, target *enemy, verdict *Verdict) {
	if op == nil || !op.alive() || target == nil || !target.alive() {
		return
	}
	if op.spec.ExactModuleTalent != nil {
		_, _ = op.consumeEntelechiaDOTPulse(t, target, verdict)
		return
	}
	rt := op.entelechiaRuntime
	if rt == nil || rt.BaseDOTValue <= 0 {
		return
	}
	raw := rt.BaseDOTValue
	resBefore := target.res()
	dmg := resolveDamage(raw, "MAGIC", 1, target.def(), resBefore, 0)
	got := target.takeTyped(dmg, "MAGIC", op, false)
	killed := got > 0 && !target.alive() && !target.pendingReborn()
	if killed {
		target.deathTime = t
	}
	if verdict != nil {
		verdict.DamageDealt += got
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "entelechia_dot_pulse", Who: op.spec.Name,
			Damage: &DamageEventDetail{
				Target: target.spec.Name, TargetIndex: target.index, DamageType: "MAGIC",
				ResBefore: resBefore, Raw: raw, Resolved: dmg, Dealt: got, HPAfter: target.hp,
			},
		})
		if killed {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
}

// entelechiaApplyReaperTraitHeal 按本次命中数执行收割者特性回血（上限为自身阻挡数）。
func entelechiaApplyReaperTraitHeal(op *operator, hits int) {
	if op == nil || !op.alive() || hits <= 0 {
		return
	}
	maxTargets := math.Min(float64(hits), float64(op.spec.BlockCnt))
	if maxTargets < 1 {
		maxTargets = 1
	}
	traitHeal := 50.0
	if op.spec.EntelechiaSource != nil && op.spec.EntelechiaSource.TraitValue > 0 {
		traitHeal = op.spec.EntelechiaSource.TraitValue
	}
	op.heal(maxTargets * traitHeal)
}

// entelechiaTickS2 驱动 S2「绯红壁合」每 0.5s 一次的血镰切割（自身及 1 名其他地面友方周围 3×3）。
func entelechiaTickS2(op *operator, enemies []*enemy, dt, t float64, verdict *Verdict) {
	rt := op.entelechiaRuntime
	if rt == nil || !op.skillActive || rt.Slot != 2 {
		return
	}
	iv := rt.S2Interval
	if iv <= 0 {
		iv = 0.5
	}
	rt.S2Timer += dt
	for rt.S2Timer >= iv-1e-9 {
		rt.S2Timer -= iv
		anchors := [][2]int{cellOf(op.cell)}
		if rt.S2Ally != nil && rt.S2Ally.alive() {
			anchors = append(anchors, cellOf(rt.S2Ally.cell))
		}
		power := op.atk()
		sliceHits := 0
		for _, anchor := range anchors {
			for _, e := range enemies {
				if e == nil || !e.alive() || e.offMap || e.leaked || e.spec.IsFlying {
					continue
				}
				if e.spec.CountVisibility != nil && (e.spec.CountVisibility.Hidden || e.spec.CountVisibility.Camouflage) {
					continue
				}
				if !entelechiaIn3x3(anchor, cellOf(e.position)) {
					continue
				}
				dmg := resolveDamage(power, "PHYSICAL", rt.S2AtkScale, e.def(), e.res(), e.dodgeVs("PHYSICAL"))
				targetInvincible := e.invincible || (e.sim != nil && e.sim.time != nil && *e.sim.time < e.invincibleUntil)
				if !targetInvincible && dmg > 0 {
					entelechiaStealBeforeDamage(op, e, t)
				}
				dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
				if dealt > 0 {
					sliceHits++
					entelechiaApplyDOT(op, e, t)
					if verdict != nil {
						verdict.DamageDealt += dealt
						if !e.alive() && !e.pendingReborn() {
							e.deathTime = t
							verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
						}
					}
				}
			}
		}
		if sliceHits > 0 {
			entelechiaApplyReaperTraitHeal(op, sliceHits)
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "entelechia_s2_slice", Who: op.spec.Name,
			})
		}
	}
}

// entelechiaTickAll 驱动隐德来希的 S2 血镰切割、周期性自愈脉冲（Mod 2/3）与 DoT 法术脉冲（基础 + Mod 2/3）。
func entelechiaTickAll(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op.spec.CharID != entelechiaCharID || !op.alive() {
			continue
		}
		// 1. S2「绯红壁合」每 0.5s 血镰切割
		if op.skillActive && op.entelechiaRuntime != nil && op.entelechiaRuntime.Slot == 2 {
			entelechiaTickS2(op, enemies, dt, t, verdict)
		}
		// 2. 第一天赋「萃血」1s 周期：Mod 2/3 自愈脉冲 + DoT 法术脉冲
		op.entelechiaPulseTimer += dt
		if op.entelechiaPulseTimer >= 1.0 {
			op.entelechiaPulseTimer -= 1.0
			activeTargets := make([]*enemy, 0, len(op.entelechiaDOTTargets))
			for e, expire := range op.entelechiaDOTTargets {
				if e == nil || !e.alive() || e.leaked || e.offMap || t > expire {
					delete(op.entelechiaDOTTargets, e)
					continue
				}
				activeTargets = append(activeTargets, e)
			}
			hasEffect := len(activeTargets) > 0
			// Mod 2/3 自身回血脉冲（仅场上存在存活萃血目标时触发；无 Mod 2/3 不触发自愈）
			if op.spec.ExactModuleTalent != nil {
				_, _ = op.consumeEntelechiaRecoveryPulse(t, hasEffect, verdict)
			}
			// 目标 DoT 脉冲
			sort.Slice(activeTargets, func(i, j int) bool {
				return activeTargets[i].index < activeTargets[j].index
			})
			for _, e := range activeTargets {
				entelechiaConsumeDOTPulseBase(op, t, e, verdict)
				if !e.alive() {
					delete(op.entelechiaDOTTargets, e)
				}
			}
		}
	}
}

// --- Entelechia Direct Hit ---

// Applies an externally resolved, uncancelled ordinary direct-damage event.
// Not an attack scheduler, shield/dodge resolver, DoT applier, or full talent.
// Only no-simulation-callback fixtures are supported until callback integration
// and dynamic cancellation ordering are proved.
func (s *entelechiaStealStore) applyDirectHit(t float64, target *enemy, resolved float64, class entelechiaStealTargetClass, exclusive bool) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 || math.IsNaN(resolved) || math.IsInf(resolved, 0) || resolved < 0 {
		return 0, fmt.Errorf("萃血直接伤害事件时间或数值非法")
	}
	if s.owner == nil || target == nil || !target.alive() {
		return 0, fmt.Errorf("萃血直接伤害事件缺少活体对象")
	}
	if target.sim != nil {
		return 0, fmt.Errorf("萃血直接伤害取消及真实回调排序尚未接通")
	}
	if target.invincible || resolved == 0 {
		return 0, nil
	}
	if _, e := s.beforeDamage(t, target, class, exclusive); e != nil {
		return 0, e
	}
	got := target.takeTyped(resolved, s.owner.damageType(), s.owner, false)
	if got > 0 && !target.alive() && !target.pendingReborn() {
		target.deathTime = t
	}
	return got, nil
}

// --- Entelechia DoT ---

// An explicitly supplied periodic-damage event, not a scheduler or effect store.
// Public talent notes exclude this DoT from steal/reapplication and reaper heals.
// Unknown first tick, refresh phase and death/retreat persistence remain refused.
func (o *operator) consumeEntelechiaDOTPulse(t float64, target *enemy, v *Verdict) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
		return 0, fmt.Errorf("萃血持续伤害脉冲时间非法")
	}
	if o.spec.CharID != "char_4010_etlchi" || o.spec.ExactModuleTalent == nil {
		return 0, fmt.Errorf("萃血持续伤害事件缺少精确升级来源")
	}
	r := o.spec.ExactModuleTalent
	p, e := resolveExactCountModuleTalentPart(&OperatorStats{CharID: o.spec.CharID, Module: r.ModuleID, ModuleLevel: r.ModuleLevel, Elite: r.Elite, Level: r.Level, Potential: r.Potential}, r.RawPart)
	if e != nil || p == nil || !reflect.DeepEqual(p, r) {
		return 0, fmt.Errorf("萃血持续伤害事件来源或派生载荷不一致")
	}
	// Source absence does not decide scheduled effects after death/retreat.
	if !o.alive() {
		return 0, fmt.Errorf("萃血持续伤害来源离场后的效果存续未证")
	}
	if target == nil || !target.alive() {
		return 0, nil
	}
	raw := bbValue(p.Blackboard, "magic_value", 0)
	resBefore := target.res()
	dmg := resolveDamage(raw, "MAGIC", 1, target.def(), resBefore, 0)
	got := target.takeTyped(dmg, "MAGIC", o, false)
	killed := got > 0 && !target.alive() && !target.pendingReborn()
	if killed {
		target.deathTime = t
	}
	if v != nil {
		v.DamageDealt += got
		v.Events = append(v.Events, Event{T: t, Kind: "entelechia_dot_pulse", Who: o.spec.Name, Damage: &DamageEventDetail{Target: target.spec.Name, TargetIndex: target.index, DamageType: "MAGIC", ResBefore: resBefore, Raw: raw, Resolved: dmg, Dealt: got, HPAfter: target.hp, ModuleID: p.ModuleID, ModuleLevel: p.ModuleLevel, CandidateIndex: p.CandidateIndex}})
		if killed {
			v.Events = append(v.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
	return got, nil
}

// --- Entelechia Recovery ---

// Consume exactly one explicitly scheduled own-recovery pulse. No dt scaling,
// effect discovery, tick scheduling or expiry inference is authorized here.
// Public condition: https://prts.wiki/w/隐德来希#天赋 . Lifecycle remains refused.
func (o *operator) consumeEntelechiaRecoveryPulse(t float64, hasEffect bool, v *Verdict) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
		return 0, fmt.Errorf("萃血恢复脉冲时间非法")
	}
	if o.spec.CharID != "char_4010_etlchi" || o.spec.ExactModuleTalent == nil {
		return 0, fmt.Errorf("萃血恢复脉冲缺少精确隐德来希升级来源")
	}
	r := o.spec.ExactModuleTalent
	picked, e := resolveExactCountModuleTalentPart(&OperatorStats{CharID: o.spec.CharID, Module: r.ModuleID, ModuleLevel: r.ModuleLevel, Elite: r.Elite, Level: r.Level, Potential: r.Potential}, r.RawPart)
	if e != nil || picked == nil || !reflect.DeepEqual(picked, r) {
		return 0, fmt.Errorf("萃血恢复脉冲来源或派生载荷不一致")
	}
	if !hasEffect || !o.alive() {
		return 0, nil
	}
	want := o.maxHP() * bbValue(picked.Blackboard, "hp_recovery_per_sec_by_max_hp_ratio", 0)
	got := o.heal(want)
	if v != nil {
		v.Events = append(v.Events, Event{T: t, Kind: "entelechia_recovery_pulse", Who: o.spec.Name, Heal: &HealEventDetail{Want: want, Got: got, HPAfter: o.hp, MaxHP: o.maxHP()}})
	}
	return got, nil
}

// --- Entelechia Steal ---

// Explicit ordinary successful-damage-before event. Eligibility classification
// is certified by caller, not inferred from names. No generic attack hook yet.
type entelechiaStealTargetClass uint8

const (
	entelechiaStealUnknown entelechiaStealTargetClass = iota
	entelechiaStealEligible
	entelechiaStealDevice
	entelechiaStealSpecialHP
	entelechiaStealHeartCandle
)

type entelechiaStealTarget struct{ base, expected, amount float64 }

// Exclusive single-source attribute channel. Other MAX_HP changes and skill
// profiles must be integrated as final-add channels before this can be general.
type entelechiaStealStore struct {
	owner                  *operator
	source                 *ExactModuleTalent
	base, expected, amount float64
	targets                map[*enemy]entelechiaStealTarget
}

func newEntelechiaStealStore(o *operator) (*entelechiaStealStore, error) {
	if o == nil || o.spec.CharID != "char_4010_etlchi" || o.spec.ExactModuleTalent == nil {
		return nil, fmt.Errorf("萃血偷取缺少精确来源")
	}
	p := o.spec.ExactModuleTalent
	r, e := resolveExactCountModuleTalentPart(&OperatorStats{CharID: o.spec.CharID, Module: p.ModuleID, ModuleLevel: p.ModuleLevel, Elite: p.Elite, Level: p.Level, Potential: p.Potential}, p.RawPart)
	if e != nil || r == nil || !reflect.DeepEqual(r, p) {
		return nil, fmt.Errorf("萃血偷取来源载荷不一致")
	}
	if (o.spec.Active != nil && o.spec.Active.MaxHP != nil) || !o.alive() || !validEntelechiaHP(o.spec.MaxHP, o.hp) {
		return nil, fmt.Errorf("萃血偷取其它生命上限通道或来源状态未覆盖")
	}
	return &entelechiaStealStore{owner: o, source: r, base: o.spec.MaxHP, expected: o.spec.MaxHP, targets: map[*enemy]entelechiaStealTarget{}}, nil
}
func validEntelechiaHP(max, hp float64) bool {
	return !math.IsNaN(max) && !math.IsInf(max, 0) && max >= 1 && !math.IsNaN(hp) && !math.IsInf(hp, 0) && hp > 0 && hp <= max
}

// Mutates real maxima and ratio-preserved HP; this is not damage or healing.
// Caller certifies exclusive target MAX_HP channel and no bound overwrite.
func (s *entelechiaStealStore) beforeDamage(t float64, target *enemy, class entelechiaStealTargetClass, exclusive bool) (float64, error) {
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
		return 0, fmt.Errorf("萃血偷取事件时间非法")
	}
	if s.owner == nil || s.owner.spec.CharID != "char_4010_etlchi" || !s.owner.alive() || !reflect.DeepEqual(s.source, s.owner.spec.ExactModuleTalent) {
		return 0, fmt.Errorf("萃血偷取来源离场或变更后的效果未证")
	}
	if class < entelechiaStealEligible || class > entelechiaStealHeartCandle {
		return 0, fmt.Errorf("萃血偷取目标排除条件未证")
	}
	if class != entelechiaStealEligible {
		return 0, nil
	}
	if !exclusive || (s.owner.spec.Active != nil && s.owner.spec.Active.MaxHP != nil) || s.owner.spec.MaxHP != s.expected {
		return 0, fmt.Errorf("萃血偷取多来源或其它上限通道未覆盖")
	}
	if target == nil || !target.alive() {
		return 0, fmt.Errorf("萃血偷取目标不存在或已离场")
	}
	entry, ok := s.targets[target]
	if !ok {
		entry = entelechiaStealTarget{base: target.spec.HP, expected: target.spec.HP}
	}
	if target.spec.HP != entry.expected || !validEntelechiaHP(target.spec.HP, target.hp) || !validEntelechiaHP(s.expected, s.owner.hp) {
		return 0, fmt.Errorf("萃血偷取上限通道变更或血量非法")
	}
	step, cap := bbValue(s.source.Blackboard, "attack@steal_hp", 0), bbValue(s.source.Blackboard, "attack@steal_hp_max", 0)
	own := math.Min(cap, s.amount+step)
	enemyAmount := math.Min(cap, entry.amount+step)
	ownMax := s.base + own
	enemyMax := math.Max(1, entry.base-enemyAmount)
	ownHP, enemyHP := s.owner.hp, target.hp
	// Only a real attribute change resizes HP; capped/no-change events must not
	// introduce a divide-then-multiply rounding update.
	if ownMax != s.expected {
		ownHP = s.owner.hp / s.expected * ownMax
	}
	if enemyMax != entry.expected {
		enemyHP = target.hp / entry.expected * enemyMax
	}
	if !validEntelechiaHP(ownMax, ownHP) || !validEntelechiaHP(enemyMax, enemyHP) {
		return 0, fmt.Errorf("萃血偷取结果血量非法")
	}
	delta := own - s.amount
	s.owner.spec.MaxHP = ownMax
	s.owner.hp = ownHP
	s.amount = own
	s.expected = ownMax
	target.spec.HP = enemyMax
	target.hp = enemyHP
	entry.amount = enemyAmount
	entry.expected = enemyMax
	s.targets[target] = entry
	return delta, nil
}
