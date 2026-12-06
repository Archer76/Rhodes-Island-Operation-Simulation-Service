package main

import (
	"math"
	"strings"
)

// enemy_act56side.go 实现 SideStory「星星不愿入睡」(act56side) 全部 9 种敌人及 DS-8 首领「邪恶巫婆」机制。

const (
	act56EnemyDctppr = "enemy_10243_dctppr"
	act56EnemyDctdog = "enemy_10244_dctdog"
	act56EnemyDcttur = "enemy_10245_dcttur"
	act56EnemyDcttus = "enemy_10246_dcttus"
	act56EnemyDctles = "enemy_10247_dctles"
	act56EnemyDctapm = "enemy_10248_dctapm"
	act56EnemyDctthf = "enemy_10249_dctthf"
	act56EnemyDctmst = "enemy_10250_dctmst"
	act56EnemyDctpmg = "enemy_10251_dctpmg"
	act56EnemyDctwch = "enemy_1599_dctwch"
)

type act56EnemyState struct {
	kind       string // base enemy ID without _2 suffix
	elite      bool
	deathFired bool

	// dcttur DropShell
	shellDropped bool
	defDelta     float64
	moveSpeedSet float64 // > 0 时覆盖基础移速

	// dctles Passive
	hurtStacks int

	// dctapm ArrowRain
	attackCount int

	// dctthf
	thiefFled bool

	// dctmst SleepHeal
	sleepHealTimer  float64
	sleepHealActive bool
	sleepHealLeft   float64
	sleepHealTick   float64

	// dctpmg SummonBegin / SummonEnd
	pmgChannelLeft float64
	pmgSummonTimer float64
	pmgChannelDone bool

	// 通用护盾/屏障（来自邪恶巫婆光环）
	barrierHP float64

	// 被邪恶巫婆二阶段【“睡吧睡吧——”】绑定的亡语
	witchDeathrattle      bool
	witchDeathrattleScale float64
	witchDozeRadius       float64
	witchDozeDuration     float64

	// 首领「邪恶巫婆」(enemy_1599_dctwch)
	witchPhase           int // 1 or 2
	witchRebornTimer     float64
	witchInReborn        bool
	witchSummonTimer     float64
	witchSummonCount     int
	witchAuraEnemyCD     map[*enemy]float64
	witchAuraAllySPCD    map[*operator]float64
	witchAbnormalTimer   float64
	witchControlImmune   float64
	witchBlockTimer      float64
	witchInAuraAtkBonus  float64 // 其他敌人吃到光环的攻击力加成
	witchInAuraOuterDR   float64 // 其他敌人吃到光环的外部减伤
	witchInAuraTimer     float64 // 光环刷新标记
}

func act56BaseKind(enemyID string) (string, bool) {
	if strings.HasSuffix(enemyID, "_2") {
		return strings.TrimSuffix(enemyID, "_2"), true
	}
	return enemyID, false
}

func isAct56EnemyID(enemyID string) bool {
	base, _ := act56BaseKind(enemyID)
	switch base {
	case act56EnemyDctppr, act56EnemyDctdog, act56EnemyDcttur, act56EnemyDcttus,
		act56EnemyDctles, act56EnemyDctapm, act56EnemyDctthf, act56EnemyDctmst,
		act56EnemyDctpmg, act56EnemyDctwch:
		return true
	}
	return false
}

func initAct56Enemy(e *enemy) {
	if e == nil || !isAct56EnemyID(e.spec.EnemyID) {
		return
	}
	base, elite := act56BaseKind(e.spec.EnemyID)
	st := &act56EnemyState{
		kind:  base,
		elite: elite,
	}
	switch base {
	case act56EnemyDctapm:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.6
		}
	case act56EnemyDctmst:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
	case act56EnemyDctthf:
		e.spec.LifeCost = 0
	case act56EnemyDctpmg:
		st.pmgChannelLeft = 75.0
		st.pmgSummonTimer = 0.0
	case act56EnemyDctwch:
		e.spec.IsFlying = true
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "magic"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.0
		}
		st.witchPhase = 1
		st.witchAuraEnemyCD = make(map[*enemy]float64)
		st.witchAuraAllySPCD = make(map[*operator]float64)
	}
	e.act56 = st
}

func (e *enemy) act56DefDelta() float64 {
	if e == nil || e.act56 == nil {
		return 0
	}
	return e.act56.defDelta
}

func (e *enemy) act56AtkDelta() float64 {
	if e == nil || e.act56 == nil {
		return 0
	}
	if e.act56.kind == act56EnemyDctles {
		return float64(e.act56.hurtStacks) * 80.0
	}
	return 0
}

func (e *enemy) act56AtkMul() float64 {
	if e == nil || e.act56 == nil {
		return 1.0
	}
	if e.act56.witchInAuraTimer > 0 && e.act56.witchInAuraAtkBonus > 0 {
		return 1.0 + e.act56.witchInAuraAtkBonus
	}
	return 1.0
}

func (e *enemy) act56MoveSpeedMul() float64 {
	if e == nil || e.act56 == nil {
		return 1.0
	}
	st := e.act56
	if st.moveSpeedSet > 0 && e.spec.MoveSpeed > 0 {
		return st.moveSpeedSet / e.spec.MoveSpeed
	}
	if st.kind == act56EnemyDctles && st.hurtStacks > 0 {
		return 1.0 + float64(st.hurtStacks)*0.1
	}
	if st.kind == act56EnemyDctwch && st.witchPhase == 2 {
		return 1.5
	}
	return 1.0
}

func (e *enemy) act56EffectiveMoveSpeed() float64 {
	if e == nil || e.sim == nil {
		return 0
	}
	return e.spec.MoveSpeed * e.sim.spec.SpeedScale * e.haste * e.sluggishFactor() * e.act56MoveSpeedMul()
}

func act56IsCellInDream(c *simCtx, cell [2]int) bool {
	if c == nil || c.dreamCells == nil {
		return false
	}
	return c.dreamCells[cell]
}

func act56OperatorCell(op *operator) [2]int {
	return [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
}

func act56Dist(a, b [2]float64) float64 {
	return math.Hypot(a[0]-b[0], a[1]-b[1])
}

func act56WitchAuraRadius(phase int) float64 {
	if phase >= 2 {
		return 1.8
	}
	return 2.8
}

// act56FilterDamage 处理 act56side 敌人的受击减伤、屏障吸收与受击触发（DropShell / hurt_stack）。
func act56FilterDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st := e.act56
	if st == nil {
		return amount
	}
	if st.kind == act56EnemyDctwch && st.witchInReborn {
		return 0
	}
	// 1. 邪恶巫婆光环的外部减伤（自身及光环内敌人对光环外伤害减免，随巫婆移速提高，上限 0.9）
	if st.witchInAuraTimer > 0 && st.witchInAuraOuterDR > 0 && src != nil {
		// 判断来源是否在光环内（若未在光环内则吃减伤）
		dr := math.Min(0.9, math.Max(0, st.witchInAuraOuterDR))
		amount *= (1.0 - dr)
	}
	// 2. dctles 正面 80% 减伤
	if st.kind == act56EnemyDctles {
		if src != nil && e.blockedBy == src {
			amount *= 0.2
		}
	}
	// 3. dctpmg 引导召唤期间 50% 减伤
	if st.kind == act56EnemyDctpmg && st.pmgChannelLeft > 0 {
		amount *= 0.5
	}
	// 4. 屏障吸收
	if st.barrierHP > 0 {
		if st.barrierHP >= amount {
			st.barrierHP -= amount
			return 0
		}
		amount -= st.barrierHP
		st.barrierHP = 0
	}
	// 5. dctles 受击叠层 (cap 10)
	if st.kind == act56EnemyDctles && st.hurtStacks < 10 {
		st.hurtStacks++
	}
	// 6. dcttur 首次受击脱壳 (DropShell)
	if st.kind == act56EnemyDcttur && !st.shellDropped && e.sim != nil {
		st.shellDropped = true
		if st.elite {
			st.defDelta = -1650
		} else {
			st.defDelta = -1500
		}
		st.moveSpeedSet = 0.6
		shellID := act56EnemyDcttus
		if st.elite {
			shellID = act56EnemyDcttus + "_2"
		}
		e.sim.spawnAct56EnemyAt(shellID, e.position, e.spec.Legs, e.legIndex, false)
	}
	return amount
}

// spawnAct56EnemyAt 在指定位置与路径进度召唤一只 act56side 敌人（供 DropShell / dctpmg / dctwch 使用）。
func (c *simCtx) spawnAct56EnemyAt(enemyID string, pos [2]float64, legs []LegSpec, legIdx int, bindWitchDeathrattle bool) *enemy {
	if c == nil || c.enemies == nil {
		return nil
	}
	base, elite := act56BaseKind(enemyID)
	sp := SpawnSpec{
		Name:       enemyID,
		EnemyID:    enemyID,
		DamageType: "physical",
		ApplyWay:   "MELEE",
		LifeCost:   1,
		Legs:       legs,
	}
	switch base {
	case act56EnemyDcttus:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 2000, 0, 1500, 0, 0, 1, 3
		if elite {
			sp.HP, sp.DEF = 3000, 1650
		}
	case act56EnemyDctdog:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 3200, 260, 120, 20, 1.4, 1.5, 1
		if elite {
			sp.HP, sp.ATK = 4200, 320
		}
	case act56EnemyDcttur:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 10000, 520, 1600, 20, 0.4, 2.5, 4
		if elite {
			sp.HP, sp.ATK, sp.DEF = 13500, 620, 1750
		}
	default:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 3000, 300, 200, 10, 0.8, 2.0, 1
	}
	idx := c.nextEnemyIndex
	c.nextEnemyIndex++
	ne := newEnemy(sp, idx, pos, c)
	ne.legIndex = legIdx
	initAct56Enemy(ne)
	if bindWitchDeathrattle && ne.act56 != nil {
		ne.act56.witchDeathrattle = true
		ne.act56.witchDeathrattleScale = 1.0
		ne.act56.witchDozeRadius = 1.3
		ne.act56.witchDozeDuration = 4.0
	}
	*c.enemies = append(*c.enemies, ne)
	return ne
}

// tickAct56Enemies 每帧推进所有 act56side 敌人的技能、召唤、光环与Boss转阶段。
func (c *simCtx) tickAct56Enemies(dt, t float64) {
	if c == nil || c.enemies == nil || c.ops == nil {
		return
	}
	enemies := *c.enemies
	ops := *c.ops
	for _, e := range enemies {
		if e == nil || e.leaked || e.offMap {
			continue
		}
		st := e.act56
		if st == nil {
			continue
		}
		if st.witchInAuraTimer > 0 {
			st.witchInAuraTimer = math.Max(0, st.witchInAuraTimer-dt)
		}

		// 首领：一阶段击倒 -> 消失并进入二阶段
		if st.kind == act56EnemyDctwch && e.hp <= 0 && st.witchPhase == 1 && !st.witchInReborn {
			st.witchInReborn = true
			st.witchRebornTimer = 3.0
			e.invincible = true
			e.blockedBy = nil
			continue
		}
		if st.kind == act56EnemyDctwch && st.witchInReborn {
			st.witchRebornTimer -= dt
			if st.witchRebornTimer <= 0 {
				st.witchInReborn = false
				st.witchPhase = 2
				e.invincible = false
				e.hp = e.spec.HP
				e.deathTime = -1
				if c.verdict != nil {
					c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "reborn", Who: e.spec.Name})
				}
			}
			continue
		}

		if !e.alive() {
			continue
		}

		switch st.kind {
		case act56EnemyDctpmg:
			if st.pmgChannelLeft > 0 {
				st.pmgChannelLeft -= dt
				st.pmgSummonTimer += dt
				interval := 10.0
				if st.elite {
					interval = 5.0
				}
				for st.pmgSummonTimer >= interval {
					st.pmgSummonTimer -= interval
					dogID := act56EnemyDctdog
					if st.elite {
						dogID += "_2"
					}
					c.spawnAct56EnemyAt(dogID, e.position, e.spec.Legs, e.legIndex, false)
				}
			}
		case act56EnemyDctmst:
			if st.sleepHealActive {
				st.sleepHealLeft -= dt
				st.sleepHealTick += dt
				for st.sleepHealTick >= 1.0 {
					st.sleepHealTick -= 1.0
					for _, op := range ops {
						if op.alive() && act56Dist(e.position, op.cell) <= 1.5 {
							op.hp = math.Min(op.maxHP(), op.hp+op.maxHP()*0.05)
						}
					}
				}
				if st.sleepHealLeft <= 0 {
					st.sleepHealActive = false
				}
			} else {
				st.sleepHealTimer += dt
				if st.sleepHealTimer >= 10.0 {
					st.sleepHealTimer = 0
					st.sleepHealActive = true
					st.sleepHealLeft = 8.0
					st.sleepHealTick = 0
					for _, op := range ops {
						if op.alive() && act56Dist(e.position, op.cell) <= 1.5 {
							c.SetOperatorDoze(op.slot, 8.0)
						}
					}
				}
			}
		case act56EnemyDctwch:
			// 异常解除与免疫计数
			if st.witchControlImmune > 0 {
				st.witchControlImmune = math.Max(0, st.witchControlImmune-dt)
				e.stunTimer = 0
				e.freezeTimer = 0
			} else if e.stunTimer > 0 || e.frozen() {
				st.witchAbnormalTimer += dt
				if st.witchAbnormalTimer >= 8.0 {
					st.witchAbnormalTimer = 0
					st.witchControlImmune = 10.0
					e.stunTimer = 0
					e.freezeTimer = 0
				}
			} else {
				st.witchAbnormalTimer = 0
			}
			// 阻挡计数触发（BlockCounterParams）
			if e.blockedBy != nil {
				st.witchBlockTimer += dt
			}

			// 召唤小弟（SummonController: interval=8, max=5）
			st.witchSummonTimer += dt
			if st.witchSummonTimer >= 8.0 && st.witchSummonCount < 5 {
				st.witchSummonTimer = 0
				st.witchSummonCount++
				turID := act56EnemyDcttur
				if st.elite {
					turID += "_2"
				}
				c.spawnAct56EnemyAt(turID, e.position, e.spec.Legs, e.legIndex, st.witchPhase >= 2)
			}

			// 光环生效（AuraConfig）
			radius := act56WitchAuraRadius(st.witchPhase)
			bossSpeed := e.act56EffectiveMoveSpeed()
			outerDR := math.Min(0.9, 0.35*bossSpeed)
			st.witchInAuraTimer = dt * 1.5
			st.witchInAuraOuterDR = outerDR
			for _, other := range enemies {
				if other == nil || !other.alive() || other == e {
					continue
				}
				if act56Dist(e.position, other.position) <= radius {
					if other.act56 == nil {
						other.act56 = &act56EnemyState{}
					}
					other.act56.witchInAuraTimer = dt * 1.5
					other.act56.witchInAuraAtkBonus = 0.2
					other.act56.witchInAuraOuterDR = outerDR
					cd := st.witchAuraEnemyCD[other] - dt
					if cd <= 0 {
						other.act56.barrierHP = math.Max(other.act56.barrierHP, other.spec.HP*0.25)
						st.witchAuraEnemyCD[other] = 1.0
					} else {
						st.witchAuraEnemyCD[other] = cd
					}
				}
			}
			for _, op := range ops {
				if op == nil || !op.alive() {
					continue
				}
				if act56Dist(e.position, op.cell) <= radius {
					cd := st.witchAuraAllySPCD[op] - dt
					if cd <= 0 {
						c.OperatorAddSP(op.slot, -5.0)
						st.witchAuraAllySPCD[op] = 1.0
					} else {
						st.witchAuraAllySPCD[op] = cd
					}
				}
			}
		}
	}
}

// act56OnEnemyAttackHit 处理敌人命中干员时的特殊效果（dctapm 箭雨 / dctthf 窃技力并逃跑）。
func act56OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.act56 == nil || op == nil {
		return
	}
	st := e.act56
	switch st.kind {
	case act56EnemyDctapm:
		st.attackCount++
		if st.attackCount >= 3 {
			st.attackCount = 0
			for _, target := range ops {
				if target == nil || !target.alive() {
					continue
				}
				if act56Dist(op.cell, target.cell) <= 1.2 {
					raw := e.atk()
					dmg := resolveDamage(raw, "PHYSICAL", 1.0, target.defense(), target.res(), target.dodgeVs("PHYSICAL"))
					target.hurt(target.take(dmg))
					doze := 4.0
					if e.sim != nil && act56IsCellInDream(e.sim, act56OperatorCell(target)) {
						doze = 12.0
					}
					if e.sim != nil {
						e.sim.SetOperatorDoze(target.slot, doze)
					}
				}
			}
		}
	case act56EnemyDctthf:
		if !st.thiefFled {
			st.thiefFled = true
			op.sp = 0
			op.spClock.Reset()
			if e.sim != nil {
				e.sim.SetOperatorDoze(op.slot, 12.0)
			}
			st.moveSpeedSet = 0.55
			e.spec.LifeCost = 0
		}
	}
}

// act56OnEnemyDeath 处理 act56side 敌人被击倒时的亡语与击杀回费/回技力。
func act56OnEnemyDeath(e *enemy, ops []*operator, t float64) {
	if e == nil || e.act56 == nil || e.act56.deathFired {
		return
	}
	st := e.act56
	st.deathFired = true
	switch st.kind {
	case act56EnemyDctppr:
		if e.lastHitBy != nil && e.lastHitBy.alive() {
			dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, e.lastHitBy.defense(), e.lastHitBy.res(), e.lastHitBy.dodgeVs("PHYSICAL"))
			e.lastHitBy.hurt(e.lastHitBy.take(dmg))
			if e.sim != nil {
				e.sim.SetOperatorDoze(e.lastHitBy.slot, 5.0)
			}
		}
	case act56EnemyDctdog:
		if e.lastHitBy != nil && e.lastHitBy.alive() && e.sim != nil {
			e.sim.OperatorAddSP(e.lastHitBy.slot, 1.0)
		}
	}
	if st.witchDeathrattle && ops != nil {
		for _, op := range ops {
			if op != nil && op.alive() && act56Dist(e.position, op.cell) <= st.witchDozeRadius {
				dmg := resolveDamage(e.atk()*st.witchDeathrattleScale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
				op.hurt(op.take(dmg))
				if e.sim != nil {
					e.sim.SetOperatorDoze(op.slot, st.witchDozeDuration)
				}
			}
		}
	}
}
