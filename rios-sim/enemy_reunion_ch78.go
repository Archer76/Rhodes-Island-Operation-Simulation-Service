package main

import (
	"math"
)

// enemy_reunion_ch78.go 实现主线第 7–8 章（整合运动篇收官）全部未覆盖敌人机制（零近似）：
//   Ch.07 游击队系：
//     - enemy_1080_sotidp / _2 (游击队传令兵/组长)   — 在场提供全场<战术命令> + 敌方ATK+10%/DEF+100
//     - enemy_1078_sotisc / _2 (游击队战士/组长)     — <战术命令>下移速+30%
//     - enemy_1081_sotisd / _2 (游击队盾卫/组长)     — 自身嘲讽等级+1
//     - enemy_1082_soticn / _2 (游击队迫击炮兵/组长) — <战术命令>下攻速+50；炮弹溅射主目标周围八格100%物伤（无视迷彩）
//     - enemy_1083_sotiab / _2 (游击队突袭战士/组长) — <战术命令>下攻击力+50% / +80%
//     - enemy_1085_sotiwz / _2 / _3 (游击队/雇佣军萨卡兹术师) — 不普攻，每5s「献祭」(Immo)半径1.5(受源石祭坛脉冲强化后2.5)100%法伤，免疫源石祭坛脉冲
//   Ch.08 帝国与中立塔露拉系：
//     - enemy_1113_empace / _2 (帝国前锋精锐/百战精锐) — 未阻挡远程50%物伤；HP<50%时攻击力+100%
//     - enemy_1115_embald      (“皇帝的利刃”演出)      — 无敌不攻击，7s后释放「削弱」(BringDown)令斗士塔露拉双抗降至50%
//     - enemy_3002_ftrtal / _s (斗士塔露拉)           — 死亡扣2目标生命；HP<50%狂暴(DEF+50%, RES+50%, 烈焚灼息CD 20s->10s)；烈焚灼息/日冕

const reunionCh78ID = "reunion_ch78"

const (
	reunionCh7Sotisc  = "enemy_1078_sotisc"
	reunionCh7Sotisc2 = "enemy_1078_sotisc_2"
	reunionCh7Sotidp  = "enemy_1080_sotidp"
	reunionCh7Sotidp2 = "enemy_1080_sotidp_2"
	reunionCh7Sotisd  = "enemy_1081_sotisd"
	reunionCh7Sotisd2 = "enemy_1081_sotisd_2"
	reunionCh7Soticn  = "enemy_1082_soticn"
	reunionCh7Soticn2 = "enemy_1082_soticn_2"
	reunionCh7Sotiab  = "enemy_1083_sotiab"
	reunionCh7Sotiab2 = "enemy_1083_sotiab_2"
	reunionCh7Sotiwz  = "enemy_1085_sotiwz"
	reunionCh7Sotiwz2 = "enemy_1085_sotiwz_2"
	reunionCh7Sotiwz3 = "enemy_1085_sotiwz_3"

	reunionCh8Empace  = "enemy_1113_empace"
	reunionCh8Empace2 = "enemy_1113_empace_2"
	reunionCh8Embald  = "enemy_1115_embald"
	reunionCh8Ftrtal  = "enemy_3002_ftrtal"
	reunionCh8FtrtalS = "enemy_3002_ftrtal_s"
)

func init() {
	registerActivityBattleHook(reunionCh78BattleHook{})
}

func isReunionSotidp(id string) bool { return id == reunionCh7Sotidp || id == reunionCh7Sotidp2 }
func isReunionSotisc(id string) bool { return id == reunionCh7Sotisc || id == reunionCh7Sotisc2 }
func isReunionSotisd(id string) bool { return id == reunionCh7Sotisd || id == reunionCh7Sotisd2 }
func isReunionSoticn(id string) bool { return id == reunionCh7Soticn || id == reunionCh7Soticn2 }
func isReunionSotiab(id string) bool { return id == reunionCh7Sotiab || id == reunionCh7Sotiab2 }
func isReunionSotiwz(id string) bool {
	return id == reunionCh7Sotiwz || id == reunionCh7Sotiwz2 || id == reunionCh7Sotiwz3
}
func isReunionEmpace(id string) bool { return id == reunionCh8Empace || id == reunionCh8Empace2 }
func isReunionFtrtal(id string) bool { return id == reunionCh8Ftrtal || id == reunionCh8FtrtalS }

type reunionCh78EnemyState struct {
	// 游击队萨卡兹术师：「献祭」(Immo / Immo[Rage])
	ImmoCD   float64
	ImmoRage bool

	// “皇帝的利刃”演出：「削弱」(BringDown)
	BringDownCD   float64
	BringDownUsed bool

	// 斗士塔露拉：狂暴状态 / 削弱标记 / 烈焚灼息CD
	FtrtalHalfHP   bool
	FtrtalWeakened bool
	DragonFireCD   float64
}

type reunionCh78DragonBurn struct {
	Remaining float64
	Elapsed   float64
	TickAcc   float64
}

type reunionCh78CtxState struct {
	Enemies      map[*enemy]*reunionCh78EnemyState
	DragonBurns  map[*enemy]*reunionCh78DragonBurn
	HeraldActive int // 当前场上存活传令兵数量
}

func ensureReunionCh78Ctx(ctx *simCtx) *reunionCh78CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[reunionCh78CtxState](ctx, reunionCh78ID); ok && cs != nil {
		return cs
	}
	cs := &reunionCh78CtxState{
		Enemies:     map[*enemy]*reunionCh78EnemyState{},
		DragonBurns: map[*enemy]*reunionCh78DragonBurn{},
	}
	setCtxActState(ctx, reunionCh78ID, cs)
	return cs
}

func getOrInitReunionCh78State(cs *reunionCh78CtxState, e *enemy) *reunionCh78EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	st, ok := cs.Enemies[e]
	if ok && st != nil {
		return st
	}
	st = &reunionCh78EnemyState{}
	switch {
	case isReunionSotiwz(e.spec.EnemyID):
		st.ImmoCD = 0 // 初动 0s
	case e.spec.EnemyID == reunionCh8Embald:
		st.BringDownCD = 7.0
	case isReunionFtrtal(e.spec.EnemyID):
		st.DragonFireCD = 20.0
	}
	cs.Enemies[e] = st
	return st
}

// notifySotiwzOrePulse 由主线 1-8 章源石祭坛脉冲（trap_011_ore）调用：
// 游击队/雇佣军萨卡兹术师免疫脉冲伤害并进入强化模式（献祭半径 1.5 -> 2.5）。
func notifySotiwzOrePulse(ctx *simCtx, e *enemy) bool {
	if e == nil || !isReunionSotiwz(e.spec.EnemyID) {
		return false
	}
	if ctx != nil {
		cs := ensureReunionCh78Ctx(ctx)
		if st := getOrInitReunionCh78State(cs, e); st != nil {
			st.ImmoRage = true
		}
	}
	return true
}

func countAliveHeralds(ctx *simCtx) int {
	if ctx == nil || ctx.enemies == nil {
		return 0
	}
	n := 0
	for _, e := range *ctx.enemies {
		if e != nil && e.alive() && !e.leaked && !e.offMap && isReunionSotidp(e.spec.EnemyID) {
			n++
		}
	}
	return n
}

type reunionCh78BattleHook struct{}

func (reunionCh78BattleHook) ActivityID() string { return reunionCh78ID }

func (reunionCh78BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureReunionCh78Ctx(ctx)
}

func (reunionCh78BattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	id := e.spec.EnemyID
	if isReunionSotisd(id) {
		// 游击队盾卫 / 组长：自身嘲讽等级 +1
		e.tauntDelta += 1.0
	}
	if id == reunionCh8Embald {
		// 演出用“皇帝的利刃”：无敌、不攻击
		e.invincible = true
	}
}

func (reunionCh78BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isReunionSotisc(e.spec.EnemyID) {
		return 1.0
	}
	if countAliveHeralds(e.sim) > 0 {
		// 游击队战士 / 组长：受到<战术命令>影响时，移动速度 +30%
		return 1.3
	}
	return 1.0
}

func (reunionCh78BattleHook) EnemyAspdDelta(e *enemy) float64 {
	if e == nil || e.sim == nil || !isReunionSoticn(e.spec.EnemyID) {
		return 0
	}
	if countAliveHeralds(e.sim) > 0 {
		// 游击队迫击炮兵 / 组长：受到<战术命令>影响时，攻击速度 +50
		return 50.0
	}
	return 0
}

func (reunionCh78BattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !e.alive() || e.sim == nil {
		return 0, 0, 0, 0
	}
	id := e.spec.EnemyID

	// 1. 游击队传令兵光环（全场敌方 ATK +10%, DEF +100，多只可叠加；不作用在无敌演出或中立斗士塔露拉上）
	heralds := countAliveHeralds(e.sim)
	if heralds > 0 && !isReunionFtrtal(id) {
		atkDelta += e.spec.ATK * 0.10 * float64(heralds)
		defDelta += 100.0 * float64(heralds)
		// 游击队突袭战士 / 组长：<战术命令>下攻击力额外 +50% / +80%
		if id == reunionCh7Sotiab {
			atkDelta += e.spec.ATK * 0.50
		} else if id == reunionCh7Sotiab2 {
			atkDelta += e.spec.ATK * 0.80
		}
	}

	// 2. 帝国前锋精锐 / 百战精锐：HP < 50% 时攻击力 +100%
	if isReunionEmpace(id) && e.spec.HP > 0 && e.hp < e.spec.HP*0.5 {
		atkDelta += e.spec.ATK
	}

	// 3. 斗士塔露拉：HP < 50% 狂暴（DEF +50%, RES +50%）& “皇帝的利刃”削弱（双抗最终降至 50%）
	if isReunionFtrtal(id) {
		cs, ok := getCtxActState[reunionCh78CtxState](e.sim, reunionCh78ID)
		var st *reunionCh78EnemyState
		if ok && cs != nil {
			st = cs.Enemies[e]
		}
		halfHP := (e.spec.HP > 0 && e.hp < e.spec.HP*0.5) || (st != nil && st.FtrtalHalfHP)
		mul := 1.0
		if halfHP {
			mul *= 1.5
		}
		if st != nil && st.FtrtalWeakened {
			mul *= 0.5
		}
		if mul != 1.0 {
			defDelta += e.spec.DEF * (mul - 1.0)
			resDelta += e.spec.RES * (mul - 1.0)
		}
	}

	return atkDelta, defDelta, resDelta, weightDelta
}

func (reunionCh78BattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || !isReunionEmpace(e.spec.EnemyID) {
		return 1.0
	}
	// 帝国前锋精锐 / 百战精锐：未被阻挡时远程攻击造成 50% 物理伤害
	if e.blockedBy == nil {
		return 0.5
	}
	return 1.0
}

func (reunionCh78BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil {
		return false
	}
	// 游击队萨卡兹术师 / 演出用“皇帝的利刃”：不进行普通攻击
	if isReunionSotiwz(e.spec.EnemyID) || e.spec.EnemyID == reunionCh8Embald {
		return true
	}
	return false
}

func (reunionCh78BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || op == nil || !isReunionSoticn(e.spec.EnemyID) {
		return
	}
	// 游击队迫击炮兵 / 组长：炮弹对主目标周围八格（3×3）其他存活我方单位造成 100% 物理溅射伤害（无视迷彩）
	for _, other := range ops {
		if other == nil || other == op || !other.alive() {
			continue
		}
		if math.Abs(other.cell[0]-op.cell[0]) <= 1.05 &&
			math.Abs(other.cell[1]-op.cell[1]) <= 1.05 {
			dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, other.defense(), other.res(), 0)
			if dmg > 0 {
				other.hp -= dmg
				if other.hp <= 0 {
					other.hp = 0
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "death", Who: other.spec.Name,
						})
					}
				}
			}
		}
	}
}

func (reunionCh78BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || !isReunionFtrtal(e.spec.EnemyID) {
		return
	}
	// 斗士塔露拉死亡时扣除 2 目标生命值（dead.value = -2）
	if life != nil {
		*life -= 2
	}
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "ftrtal_death_life_loss", Who: e.spec.Name,
		})
	}
}

func (reunionCh78BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 || ctx.enemies == nil {
		return
	}
	cs := ensureReunionCh78Ctx(ctx)
	cs.HeraldActive = countAliveHeralds(ctx)

	var ops []*operator
	if ctx.ops != nil {
		ops = *ctx.ops
	}

	// 推进斗士塔露拉「烈焚灼息」真实持续伤害（200/s -> 20s 线性升至 400/s，持续 30.5s）
	for target, burn := range cs.DragonBurns {
		if target == nil || !target.alive() {
			delete(cs.DragonBurns, target)
			continue
		}
		burn.Remaining -= dt
		burn.Elapsed += dt
		burn.TickAcc += dt
		for burn.TickAcc >= 1.0-1e-9 {
			burn.TickAcc -= 1.0
			ratio := math.Min(1.0, burn.Elapsed/20.0)
			dps := 200.0 + 200.0*ratio
			target.hp -= dps
			if target.hp <= 0 {
				target.hp = 0
				releaseEnemyBlock(target)
				dispatchActivityOnEnemyDeath(target, ctx, nil, t)
				delete(cs.DragonBurns, target)
				break
			}
		}
		if burn.Remaining <= 0 {
			delete(cs.DragonBurns, target)
		}
	}

	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		id := e.spec.EnemyID

		// 1. 游击队/雇佣军萨卡兹术师：「献祭」(Immo / Immo[Rage])
		if isReunionSotiwz(id) {
			st := getOrInitReunionCh78State(cs, e)
			if st.ImmoCD > 0 {
				st.ImmoCD -= dt
				if st.ImmoCD > 0 {
					continue
				}
			}
			if e.stunTimer > 0 || e.freezeTimer > 0 || e.sleepTimer > 0 || e.isLevitated() || e.isDowned() {
				continue
			}
			radius := 1.5
			if st.ImmoRage {
				radius = 2.5
			}
			// 仅在范围内有存活地面我方单位时触发（或直接脉冲）
			hitAny := false
			for _, op := range ops {
				if op == nil || !op.alive() {
					continue
				}
				if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= radius {
					hitAny = true
					dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), 0)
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
				}
			}
			if hitAny {
				st.ImmoCD = 5.0
			}
			continue
		}

		// 2. “皇帝的利刃”演出：「削弱」(BringDown) — 7s 后令斗士塔露拉双抗降至 50%
		if id == reunionCh8Embald {
			st := getOrInitReunionCh78State(cs, e)
			if st.BringDownUsed {
				continue
			}
			st.BringDownCD -= dt
			if st.BringDownCD <= 0 {
				st.BringDownUsed = true
				for _, other := range *ctx.enemies {
					if other != nil && other.alive() && isReunionFtrtal(other.spec.EnemyID) {
						fst := getOrInitReunionCh78State(cs, other)
						fst.FtrtalWeakened = true
					}
				}
			}
			continue
		}

		// 3. 斗士塔露拉：HP<50% 狂暴 + 周期性「烈焚灼息」(DragonFire / DragonFire[Half])
		if isReunionFtrtal(id) {
			st := getOrInitReunionCh78State(cs, e)
			if !st.FtrtalHalfHP && e.spec.HP > 0 && e.hp < e.spec.HP*0.5 {
				st.FtrtalHalfHP = true
				if st.DragonFireCD > 10.0 {
					st.DragonFireCD = 10.0
				}
			}
			st.DragonFireCD -= dt
			if st.DragonFireCD <= 0 {
				// 对 1.5 半径内未附带烈焚灼息的敌方单位施加 30.5s 烈焚灼息
				rng := e.spec.AttackRange
				if rng <= 0 {
					rng = 1.5
				}
				var target *enemy
				for _, other := range *ctx.enemies {
					if other == nil || other == e || !other.alive() || other.invincible || isReunionFtrtal(other.spec.EnemyID) {
						continue
					}
					if _, burning := cs.DragonBurns[other]; burning {
						continue
					}
					if math.Hypot(e.position[0]-other.position[0], e.position[1]-other.position[1]) <= rng {
						target = other
						break
					}
				}
				if target != nil {
					cs.DragonBurns[target] = &reunionCh78DragonBurn{Remaining: 30.5}
					if st.FtrtalHalfHP {
						st.DragonFireCD = 10.0
					} else {
						st.DragonFireCD = 20.0
					}
				}
			}
		}
	}
}
