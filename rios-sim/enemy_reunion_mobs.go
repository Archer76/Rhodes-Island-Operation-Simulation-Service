package main

import (
	"math"
)

// enemy_reunion_mobs.go 实现主线第 2–6 章（整合运动篇常规/精英敌人）机制运行时（零近似）：
//   1. enemy_1017_defdrn               (御4)         — 不普攻，半径2.5其他敌方+300 DEF（不可叠加，可沉默）
//   2. enemy_1020_obsv                 (技术侦察兵)   — 自身隐匿，半径3.3我方单位隐匿免疫
//   3. enemy_1022_dmage                (萨卡兹术师)   — 一次性「枷锁」：半径3.0锁未晕眩我方最长20s，每秒35%法伤+持续晕眩，沉默/受控/死亡立即解除
//   4. enemy_1040_bombd / _2           (暴鸰/暴鸰·G)  — 不普攻，1s初动，攻击范围内一次性投弹3×3 100%物伤，随后移速×200%（不可沉默）
//   5. enemy_1042_frostd               (寒霜)         — 不普攻，半径2.5我方单位攻速-50（不可叠加，可沉默）
//   6. enemy_1045_hammer / _2          (粉碎攻坚手/组长) — 攻击2次后第3次攻击令目标晕眩7s
//   7. enemy_1068_snmage / _2          (雪怪术师/组长) — 攻击2次后第3次攻击对目标施加10s寒冷
//   8. enemy_1070_iced                 (虚幻)         — 不普攻，5s初动，攻击范围内一次性轰炸3×3 100%法伤+10s寒冷（不可沉默）

const reunionMobsID = "reunion_mobs"

const (
	reunionMobDefDrn  = "enemy_1017_defdrn"
	reunionMobObsv    = "enemy_1020_obsv"
	reunionMobDmage   = "enemy_1022_dmage"
	reunionMobBombd   = "enemy_1040_bombd"
	reunionMobBombd2  = "enemy_1040_bombd_2"
	reunionMobFrostd  = "enemy_1042_frostd"
	reunionMobHammer  = "enemy_1045_hammer"
	reunionMobHammer2 = "enemy_1045_hammer_2"
	reunionMobSnmage  = "enemy_1068_snmage"
	reunionMobSnmage2 = "enemy_1068_snmage_2"
	reunionMobIced    = "enemy_1070_iced"
)

func init() {
	registerActivityBattleHook(reunionMobsBattleHook{})
}

type reunionMobRuntime struct {
	// 暴鸰 / 虚幻：一次性投弹技能
	SkillCD  float64
	BombUsed bool

	// 萨卡兹术师：一次性「枷锁」施法
	LassoUsed    bool
	LassoActive  bool
	LassoTarget  *operator
	LassoElapsed float64
	LassoTickAcc float64
	LassoMaxDur  float64

	// 粉碎攻坚手 / 雪怪术师：普攻计数（每第 3 次触发）
	HitCount int
}

type reunionMobsCtxState struct {
	Enemies map[*enemy]*reunionMobRuntime
}

func ensureReunionMobsCtx(ctx *simCtx) *reunionMobsCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[reunionMobsCtxState](ctx, reunionMobsID); ok && cs != nil {
		return cs
	}
	cs := &reunionMobsCtxState{
		Enemies: map[*enemy]*reunionMobRuntime{},
	}
	setCtxActState(ctx, reunionMobsID, cs)
	return cs
}

func getOrInitReunionMobState(cs *reunionMobsCtxState, e *enemy) *reunionMobRuntime {
	if cs == nil || e == nil {
		return nil
	}
	st, ok := cs.Enemies[e]
	if ok && st != nil {
		return st
	}
	st = &reunionMobRuntime{
		LassoMaxDur: 20.0,
	}
	switch e.spec.EnemyID {
	case reunionMobBombd, reunionMobBombd2:
		st.SkillCD = 1.0
	case reunionMobIced:
		st.SkillCD = 5.0
	}
	cs.Enemies[e] = st
	return st
}

func isReunionNoNormalAttackMob(id string) bool {
	switch id {
	case reunionMobDefDrn, reunionMobFrostd, reunionMobBombd, reunionMobBombd2, reunionMobIced:
		return true
	}
	return false
}

func isReunionBombd(id string) bool {
	return id == reunionMobBombd || id == reunionMobBombd2
}

func isReunionHammer(id string) bool {
	return id == reunionMobHammer || id == reunionMobHammer2
}

func isReunionSnmage(id string) bool {
	return id == reunionMobSnmage || id == reunionMobSnmage2
}

func reunionEnemyControlled(e *enemy) bool {
	if e == nil {
		return true
	}
	return e.silenceTimer > 0 || e.stunTimer > 0 || e.freezeTimer > 0 ||
		e.sleepTimer > 0 || e.isLevitated() || e.isDowned()
}

func reunionEndLasso(st *reunionMobRuntime) {
	if st == nil || !st.LassoActive {
		return
	}
	if st.LassoTarget != nil && st.LassoTarget.alive() {
		st.LassoTarget.stunTimer = 0
	}
	st.LassoActive = false
	st.LassoTarget = nil
}

// reunionPickRangedTarget 按嘲讽优先+后部署优先在半径内选取可被选中的存活我方干员。
func reunionPickRangedTarget(e *enemy, ops []*operator, radius float64, skipStunned bool) *operator {
	if e == nil || radius <= 0 {
		return nil
	}
	var picked *operator
	bestTaunt := math.Inf(-1)
	for _, op := range ops {
		if op == nil || !op.alive() || op.dozeTimer > 0 {
			continue
		}
		if skipStunned && op.stunTimer > 0 {
			continue
		}
		if op.blockCamo != nil {
			var tm float64
			if op.sim != nil && op.sim.time != nil {
				tm = *op.sim.time
			}
			if !CanEnemySelectOperator(e, op, selProjectile, op.blockCamo, tm) {
				continue
			}
		} else if op.hasCamouflage() && camouflageBlocks(selProjectile, false) {
			continue
		}
		if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= radius {
			tl := op.tauntLevel() + op.trenchTauntDelta
			if picked == nil || tl > bestTaunt || (tl == bestTaunt && op.deploySeq >= picked.deploySeq) {
				picked = op
				bestTaunt = tl
			}
		}
	}
	return picked
}

type reunionMobsBattleHook struct{}

func (reunionMobsBattleHook) ActivityID() string { return reunionMobsID }

func (reunionMobsBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureReunionMobsCtx(ctx)
}

func (reunionMobsBattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	if e.spec.EnemyID == reunionMobObsv {
		// 技术侦察兵自带隐匿
		e.targetFree |= tfHidden
	}
}

func (reunionMobsBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil || e.spec.EnemyID != reunionMobDmage {
		return false
	}
	cs, ok := getCtxActState[reunionMobsCtxState](e.sim, reunionMobsID)
	if !ok || cs == nil {
		return false
	}
	if st := cs.Enemies[e]; st != nil && st.LassoActive {
		// 施放「枷锁」期间停留在原地
		return true
	}
	return false
}

func (reunionMobsBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isReunionBombd(e.spec.EnemyID) {
		return 1.0
	}
	cs, ok := getCtxActState[reunionMobsCtxState](e.sim, reunionMobsID)
	if !ok || cs == nil {
		return 1.0
	}
	if st := cs.Enemies[e]; st != nil && st.BombUsed {
		// 投弹结束后移速提升至 200%
		return 2.0
	}
	return 1.0
}

// 御4（enemy_1017_defdrn）：半径 2.5 内其他敌方防御力 +300（不可叠加，可被沉默）
func (reunionMobsBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !e.alive() || e.sim == nil || e.sim.enemies == nil {
		return 0, 0, 0, 0
	}
	for _, other := range *e.sim.enemies {
		if other == nil || other == e || !other.alive() || other.spec.EnemyID != reunionMobDefDrn {
			continue
		}
		if other.silenceTimer > 0 {
			continue
		}
		if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= 2.5 {
			return 0, 300.0, 0, 0
		}
	}
	return 0, 0, 0, 0
}

// 寒霜（enemy_1042_frostd）：半径 2.5 内我方单位攻速 -50（不可叠加，可被沉默）
func (reunionMobsBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || !o.alive() || o.sim == nil || o.sim.enemies == nil {
		return 0
	}
	for _, e := range *o.sim.enemies {
		if e == nil || !e.alive() || e.spec.EnemyID != reunionMobFrostd {
			continue
		}
		if e.silenceTimer > 0 {
			continue
		}
		if math.Hypot(e.position[0]-o.cell[0], e.position[1]-o.cell[1]) <= 2.5 {
			return -50.0
		}
	}
	return 0
}

func (reunionMobsBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil {
		return false
	}
	// 御4 / 寒霜 / 暴鸰 / 虚幻：不进行普通攻击
	if isReunionNoNormalAttackMob(e.spec.EnemyID) {
		return true
	}
	// 萨卡兹术师施放「枷锁」期间不进行普通攻击
	if e.spec.EnemyID == reunionMobDmage && e.sim != nil {
		if cs, ok := getCtxActState[reunionMobsCtxState](e.sim, reunionMobsID); ok && cs != nil {
			if st := cs.Enemies[e]; st != nil && st.LassoActive {
				return true
			}
		}
	}
	return false
}

func (reunionMobsBattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || op == nil || !op.alive() || e.sim == nil {
		return
	}
	id := e.spec.EnemyID
	if !isReunionHammer(id) && !isReunionSnmage(id) {
		return
	}
	cs := ensureReunionMobsCtx(e.sim)
	st := getOrInitReunionMobState(cs, e)
	if st == nil {
		return
	}
	st.HitCount++
	if st.HitCount < 3 {
		return
	}
	// 攻击 2 次后，第 3 次攻击触发技能
	st.HitCount = 0
	if e.silenceTimer > 0 {
		return
	}
	if isReunionHammer(id) {
		// 粉碎攻坚手 / 组长：「眩晕打击」使目标晕眩 7 秒
		if 7.0 > op.stunTimer {
			op.stunTimer = 7.0
		}
		return
	}
	if isReunionSnmage(id) {
		// 雪怪术师 / 组长：「寒霜一击」施加 10 秒寒冷
		applyGenericOperatorCold(e.sim, ensureGenericEnemyMechCtx(e.sim), op, 10.0)
	}
}

func (reunionMobsBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	if cs, ok := getCtxActState[reunionMobsCtxState](ctx, reunionMobsID); ok && cs != nil {
		if st := cs.Enemies[e]; st != nil && st.LassoActive {
			reunionEndLasso(st)
		}
	}
}

func (reunionMobsBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 || ctx.enemies == nil {
		return
	}
	cs := ensureReunionMobsCtx(ctx)
	var ops []*operator
	if ctx.ops != nil {
		ops = *ctx.ops
	}

	for _, e := range *ctx.enemies {
		if e == nil {
			continue
		}
		id := e.spec.EnemyID
		if !e.alive() {
			if st := cs.Enemies[e]; st != nil && st.LassoActive {
				reunionEndLasso(st)
			}
			continue
		}

		// 2. 技术侦察兵（enemy_1020_obsv）：半径 3.3 内我方单位获得隐匿免疫
		if id == reunionMobObsv {
			for _, op := range ops {
				if op == nil || !op.alive() {
					continue
				}
				if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= 3.3 {
					if op.blockCamo == nil {
						op.blockCamo = &MechBlockCamoState{}
					}
					op.blockCamo.ApplyAntiStealth(dt + 0.05)
				}
			}
			continue
		}

		// 3. 萨卡兹术师（enemy_1022_dmage）：一次性「枷锁」
		if id == reunionMobDmage {
			st := getOrInitReunionMobState(cs, e)
			if st.LassoActive {
				// 检查中断条件：自身被沉默/控制、目标离场、超过 20s
				if reunionEnemyControlled(e) || st.LassoTarget == nil || !st.LassoTarget.alive() {
					reunionEndLasso(st)
					continue
				}
				st.LassoElapsed += dt
				st.LassoTickAcc += dt
				// 持续维持目标晕眩
				if st.LassoTarget.stunTimer < dt+0.15 {
					st.LassoTarget.stunTimer = dt + 0.15
				}
				for st.LassoTickAcc >= 1.0-1e-9 {
					st.LassoTickAcc -= 1.0
					dmg := resolveDamage(e.atk()*0.35, "MAGIC", 1.0, st.LassoTarget.defense(), st.LassoTarget.res(), 0)
					if dmg > 0 {
						st.LassoTarget.hp -= dmg
						if st.LassoTarget.hp <= 0 {
							st.LassoTarget.hp = 0
							if ctx.verdict != nil {
								ctx.verdict.Events = append(ctx.verdict.Events, Event{
									T: t, Kind: "death", Who: st.LassoTarget.spec.Name,
								})
							}
							reunionEndLasso(st)
							break
						}
					}
				}
				if st.LassoActive && st.LassoElapsed >= st.LassoMaxDur-1e-9 {
					reunionEndLasso(st)
				}
				continue
			}
			if !st.LassoUsed && !reunionEnemyControlled(e) {
				target := reunionPickRangedTarget(e, ops, 3.0, true)
				if target != nil {
					st.LassoUsed = true
					st.LassoActive = true
					st.LassoTarget = target
					st.LassoElapsed = 0
					st.LassoTickAcc = 0
					if target.stunTimer < dt+0.15 {
						target.stunTimer = dt + 0.15
					}
				}
			}
			continue
		}

		// 4. 暴鸰 / 暴鸰·G（enemy_1040_bombd / _2）：一次性投弹 + 200% 移速
		if isReunionBombd(id) {
			st := getOrInitReunionMobState(cs, e)
			if st.BombUsed {
				continue
			}
			if st.SkillCD > 0 {
				st.SkillCD -= dt
				if st.SkillCD > 0 {
					continue
				}
			}
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 2.0
			}
			mainTarget := reunionPickRangedTarget(e, ops, rng, false)
			if mainTarget == nil {
				continue
			}
			st.BombUsed = true
			// 对主目标及其周围八格（3×3）造成 100% 物理伤害，无视迷彩
			dest := mainTarget.cell
			atkVal := e.atk()
			fallbackKey := "projectile_bombd"
			if id == reunionMobBombd2 {
				fallbackKey = "projectile_bombd_2"
			}
			deliver := func(hitT float64, v *Verdict) {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Abs(op.cell[0]-dest[0]) <= 1.05 &&
						math.Abs(op.cell[1]-dest[1]) <= 1.05 {
						dmg := resolveDamage(atkVal, "PHYSICAL", 1.0, op.defense(), op.res(), 0)
						if dmg > 0 {
							op.hp -= dmg
							if op.hp <= 0 {
								op.hp = 0
								if v != nil {
									v.Events = append(v.Events, Event{
										T: hitT, Kind: "death", Who: op.spec.Name,
									})
								}
							}
						}
					}
				}
			}
			if !spawnEnemySkillProjectile(ctx, e, mainTarget, dest, true, "Boomb", fallbackKey, e.spec.Name+"→bomb", t, deliver) {
				deliver(t, ctx.verdict)
			}
			continue
		}

		// 8. 虚幻（enemy_1070_iced）：5s 初动，一次性轰炸 3×3 100% 法伤 + 10s 寒冷
		if id == reunionMobIced {
			st := getOrInitReunionMobState(cs, e)
			if st.BombUsed {
				continue
			}
			if st.SkillCD > 0 {
				st.SkillCD -= dt
				if st.SkillCD > 0 {
					continue
				}
			}
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 2.5
			}
			mainTarget := reunionPickRangedTarget(e, ops, rng, false)
			if mainTarget == nil {
				continue
			}
			st.BombUsed = true
			genCS := ensureGenericEnemyMechCtx(ctx)
			dest := mainTarget.cell
			atkVal := e.atk()
			deliver := func(hitT float64, v *Verdict) {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Abs(op.cell[0]-dest[0]) <= 1.05 &&
						math.Abs(op.cell[1]-dest[1]) <= 1.05 {
						dmg := resolveDamage(atkVal, "MAGIC", 1.0, op.defense(), op.res(), 0)
						if dmg > 0 {
							op.hp -= dmg
							if op.hp <= 0 {
								op.hp = 0
								if v != nil {
									v.Events = append(v.Events, Event{
										T: hitT, Kind: "death", Who: op.spec.Name,
									})
								}
							}
						}
						if op.alive() {
							applyGenericOperatorCold(ctx, genCS, op, 10.0)
						}
					}
				}
			}
			if !spawnEnemySkillProjectile(ctx, e, mainTarget, dest, true, "Bomb", "projectile_iced", e.spec.Name+"→icebomb", t, deliver) {
				deliver(t, ctx.verdict)
			}
		}
	}
}
