package main

import (
	"math"
	"sort"
	"strings"
)

// enemy_generic_mech.go 实现跨章节通用的敌人黑板机制运行时（数据驱动，零近似）：
//   1. periodic_damage.damage       — 狂暴宿主士兵/投掷手/冬灵血巫/征用无人机等：每秒无来源真实持续掉血
//   2. vampire.heal_scale (+max_target) — 萨卡兹宿主百夫长/渴血的子裔/新生血裔等：普攻吸血与多目标
//   3. refracting.magic_resistance  — 深池折射系（21名敌人）：入场激活折射法抗加成，可被沉默关闭
//   4. dmg_res.damage_resistance + buff_to_blocker.block_cnt/max_valid_stack_cnt — 大君之触/仁慈之触/大君之赐/慷慨之赐
//   5. boom.atk_scale (+boom.freeze) — 高能源石虫 (r=1.25, 1s延迟, 400%物伤) / 冰爆源石虫 (r=1.65, 1s延迟, 200%物伤+10s寒冷)
//   6. atkup.atk_scale (冻结增伤)    — 雪怪小队/霜牙/雪怪狙击手/凿冰人：攻击冻结干员时攻击力倍率提高

const genericEnemyMechID = "generic_enemy_mech"

func init() {
	registerActivityBattleHook(genericEnemyMechBattleHook{})
}

func isGenericDeathBoomEnemy(enemyID string) bool {
	return strings.HasPrefix(enemyID, "enemy_1021_bslime") ||
		strings.HasPrefix(enemyID, "enemy_1067_snslime")
}

func isGenericFrozenBonusEnemy(enemyID string) bool {
	return strings.HasPrefix(enemyID, "enemy_1064_snsbr") ||
		strings.HasPrefix(enemyID, "enemy_1065_snwolf") ||
		strings.HasPrefix(enemyID, "enemy_1066_snbow") ||
		strings.HasPrefix(enemyID, "enemy_1069_icebrk")
}

type genericPendingBoom struct {
	X, Y      float64
	Radius    float64
	RawPhys   float64
	ColdDur   float64
	RemDelay  float64
	EnemyName string
}

type genericEnemyMechCtxState struct {
	PendingBooms []genericPendingBoom
	OpCold       map[*operator]float64
}

func ensureGenericEnemyMechCtx(ctx *simCtx) *genericEnemyMechCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[genericEnemyMechCtxState](ctx, genericEnemyMechID); ok && cs != nil {
		return cs
	}
	cs := &genericEnemyMechCtxState{
		OpCold: map[*operator]float64{},
	}
	setCtxActState(ctx, genericEnemyMechID, cs)
	return cs
}

type genericEnemyMechBattleHook struct{}

func (genericEnemyMechBattleHook) ActivityID() string { return genericEnemyMechID }

func (genericEnemyMechBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureGenericEnemyMechCtx(ctx)
}

func (genericEnemyMechBattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	// 3. 折射（refracting.magic_resistance）：复用内核 refractionState（可被沉默关闭）
	if e.spec.RefractingResDelta > 0 {
		e.refraction.Set(true)
		e.refractionResDelta = e.spec.RefractingResDelta
	}
}

func (genericEnemyMechBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureGenericEnemyMechCtx(ctx)

	// 推进独立寒冷计时器（非主线 1–8 章时兜底）
	if cs != nil && len(cs.OpCold) > 0 {
		for op, rem := range cs.OpCold {
			if op == nil || !op.alive() {
				delete(cs.OpCold, op)
				continue
			}
			rem -= dt
			if rem <= 0 {
				delete(cs.OpCold, op)
			} else {
				cs.OpCold[op] = rem
			}
		}
	}

	// 1. periodic_damage.damage：每秒无来源无途径真实持续掉血（不触发受击回复）
	if ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.invincible {
				continue
			}
			if e.spec.PeriodicDamage > 0 {
				e.hp -= e.spec.PeriodicDamage * dt
				if e.hp <= 0 {
					e.hp = 0
					releaseEnemyBlock(e)
					dispatchActivityOnEnemyDeath(e, ctx, nil, t)
				}
			}
		}
	}

	// 5. 延迟死亡爆炸结算（高能源石虫 / 冰爆源石虫，1.0s 延迟）
	if cs != nil && len(cs.PendingBooms) > 0 {
		kept := cs.PendingBooms[:0]
		for i := range cs.PendingBooms {
			b := cs.PendingBooms[i]
			b.RemDelay -= dt
			if b.RemDelay > 0 {
				kept = append(kept, b)
				continue
			}
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					dx := float64(op.cell[0]) - b.X
					dy := float64(op.cell[1]) - b.Y
					if math.Hypot(dx, dy) <= b.Radius {
						dmg := resolveDamage(b.RawPhys, "PHYSICAL", 1.0, op.defense(), op.res(), 0)
						if dmg > 0 {
							op.hp -= dmg
							if op.hp <= 0 {
								op.hp = 0
								if ctx.verdict != nil {
									ctx.verdict.Events = append(ctx.verdict.Events, Event{
										T: t, Kind: "death", Who: op.spec.Name,
									})
								}
							}
						}
						if op.alive() && b.ColdDur > 0 {
							applyGenericOperatorCold(ctx, cs, op, b.ColdDur)
						}
					}
				}
			}
		}
		cs.PendingBooms = kept
	}
}

func applyGenericOperatorCold(ctx *simCtx, cs *genericEnemyMechCtxState, op *operator, dur float64) {
	if op == nil || !op.alive() || dur <= 0 {
		return
	}
	// 若本局激活了主线 1-8 章环境，直接走统一的 mainReunionCtxState 寒冷/冻结系统
	if mr, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID); ok && mr != nil {
		mr.applyOperatorCold(op, dur)
		return
	}
	if cs == nil {
		return
	}
	if cs.OpCold == nil {
		cs.OpCold = map[*operator]float64{}
	}
	if cs.OpCold[op] > 0 || op.freezeTimer > 0 {
		op.freezeTimer = math.Max(op.freezeTimer, dur)
		delete(cs.OpCold, op)
		return
	}
	cs.OpCold[op] = math.Max(cs.OpCold[op], dur)
}

func (genericEnemyMechBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || !o.alive() || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[genericEnemyMechCtxState](o.sim, genericEnemyMechID)
	if !ok || cs == nil {
		return 0
	}
	if cs.OpCold[o] > 0 {
		return -30.0
	}
	return 0
}

// 4a. dmg_res.damage_resistance：受到的物理/法术伤害降低（真实与元素伤害不受影响）
func (genericEnemyMechBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 || e.spec.DmgResRatio <= 0 {
		return amount
	}
	if isPhysOrArtsDamage(dmgType) {
		// Crimson Crown resolves the maximum of both shelter values.
		if e.spec.EnemyID == blord2ID && e.sim != nil {
			cs, enabled := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
			if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && enabled && cs.Cfg.Chapter == 13 && st.HpAuraDisabledRem <= 0 {
				return amount
			}
		}
		scale := math.Max(0.0, 1.0-e.spec.DmgResRatio)
		return amount * scale
	}
	return amount
}

func (genericEnemyMechBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
}

// 4b. buff_to_blocker.block_cnt / max_valid_stack_cnt：阻挡该敌人的单位阻挡数上限提升
func (genericEnemyMechBattleHook) ModifyOperatorBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || o.sim == nil || o.sim.enemies == nil {
		return cur
	}
	bonus := 0
	maxCap := 0
	for _, e := range *o.sim.enemies {
		if e == nil || !e.alive() || e.blockedBy != o || e.spec.BlockerBlockBonus <= 0 {
			continue
		}
		bonus += e.spec.BlockerBlockBonus
		if e.spec.BlockerBlockMaxStack > maxCap {
			maxCap = e.spec.BlockerBlockMaxStack
		}
	}
	if bonus <= 0 {
		return cur
	}
	if maxCap > 0 && bonus > maxCap {
		bonus = maxCap
	}
	return cur + bonus
}

// 6. atkup.atk_scale：雪怪小队系攻击冻结目标时攻击力倍率提升
func (genericEnemyMechBattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || op == nil || e.spec.FrozenTargetAtkScale <= 0 {
		return 1.0
	}
	if op.freezeTimer > 0 {
		return e.spec.FrozenTargetAtkScale
	}
	return 1.0
}

// 2. vampire.heal_scale (+ vampire.attack@max_target)：攻击吸血与多目标
func (genericEnemyMechBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.spec.VampireHealScale <= 0 || op == nil || !op.alive() {
		return false
	}
	maxTargets := e.spec.VampireMaxTargets
	if maxTargets < 1 {
		maxTargets = 1
	}

	targets := []*operator{op}
	if maxTargets > 1 {
		type cand struct {
			op   *operator
			dist float64
		}
		var extras []cand
		rng := e.spec.AttackRange
		if rng <= 0 {
			rng = 1.0
		}
		for _, other := range ops {
			if other == nil || other == op || !other.alive() {
				continue
			}
			d := math.Hypot(float64(other.cell[0])-e.position[0], float64(other.cell[1])-e.position[1])
			if other == e.blockedBy || d <= rng {
				extras = append(extras, cand{op: other, dist: d})
			}
		}
		sort.Slice(extras, func(i, j int) bool {
			if extras[i].dist != extras[j].dist {
				return extras[i].dist < extras[j].dist
			}
			return extras[i].op.deploySeq > extras[j].op.deploySeq
		})
		for _, c := range extras {
			if len(targets) >= maxTargets {
				break
			}
			targets = append(targets, c.op)
		}
	}

	times := e.spec.AttackTimes
	if times < 1 {
		times = 1
	}
	totalDealt := 0.0
	for _, tgt := range targets {
		if !tgt.alive() {
			continue
		}
		hpBefore := tgt.hp
		resolveEnemyAttackHits(e, tgt, ops, enemies, -1.0, times, e.spec.DamageType, e.rebornChargeBonus(), t, verdict)
		if dealt := hpBefore - tgt.hp; dealt > 0 {
			totalDealt += dealt
		}
	}
	if totalDealt > 0 && e.alive() {
		e.hp = math.Min(e.spec.HP, e.hp+totalDealt*e.spec.VampireHealScale)
	}
	return true
}

// 5. 死亡爆炸入队（高能源石虫 / 冰爆源石虫；被沉默时不触发）
func (genericEnemyMechBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil || e.spec.DeathBoomAtkScale <= 0 {
		return
	}
	if e.silenceTimer > 0 {
		return
	}
	radius := 1.25
	if strings.HasPrefix(e.spec.EnemyID, "enemy_1067_snslime") {
		radius = 1.65
	}
	cs := ensureGenericEnemyMechCtx(ctx)
	if cs == nil {
		return
	}
	cs.PendingBooms = append(cs.PendingBooms, genericPendingBoom{
		X:         e.position[0],
		Y:         e.position[1],
		Radius:    radius,
		RawPhys:   e.atk() * e.spec.DeathBoomAtkScale,
		ColdDur:   e.spec.DeathBoomFreeze,
		RemDelay:  1.0,
		EnemyName: e.spec.Name,
	})
}
