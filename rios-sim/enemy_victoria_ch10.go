package main

import (
	"math"
)

// enemy_victoria_ch10.go 实现主线第 10 章（破碎日冕 / 伦蒂尼姆·萨卡兹子裔）全部 14 名敌人机制运行时（零近似）：
//   1. enemy_1222_dpvt / _2   (萨卡兹子裔战士 / 组长)       — 死亡 1s 后沿自身路径召唤大君之触 / 仁慈之触
//   2. enemy_1223_dmech / _2  (萨卡兹子裔工匠 / 组长)       — 死亡 1s 后召唤大君之触 / 仁慈之触；一次性「副炮充能」(5s 初动，最多 20s 每秒 +1 城防炮 SP，被打断或沉默立即中断并使城防炮 -15 SP)
//   3. enemy_1224_dsuply / _2 (萨卡兹子裔补给车 / 改装补给车) — 在场且未被沉默时，全场重生造物攻击力 +10%（各自上限 5 层，分开计算）且攻击附加各自攻击力 10% 凋亡损伤
//   4. enemy_1225_dkmage / _2 (萨卡兹子裔链术师 / 组长)     — 普攻附加 30% 攻击力凋亡损伤并在最多 4 名我方单位间跳跃（半径 1.6，每跳 0.85× 衰减）；死亡 1s 后召唤大君之赐 / 慷慨之赐
//   5. enemy_1226_dklord / _2 (萨卡兹子裔集恨者 / 集怒者)   — 场上每存在 1 个重生造物自身攻击力 +15% / +25%（上限 6 层）；死亡 1s 后召唤大君之赐 / 慷慨之赐
//   6. enemy_1227_dair / _2   (萨卡兹征用工程 / 尖端无人机) — 隐匿 (tfHidden)；周期自伤由 generic hook 驱动；每次攻击为伦蒂尼姆城防副炮 +1 SP
//   7. enemy_1229_darmy / _2  (萨卡兹王庭军战士 / 精锐战士) — 每次攻击附加自身攻击力 37% 凋亡损伤

const victoriaCh10ID = "victoria_ch10"

const (
	// 重生造物 ID
	victoriaCh10Dzoms  = "enemy_1220_dzoms"   // 大君之触
	victoriaCh10Dzoms2 = "enemy_1220_dzoms_2" // 仁慈之触
	victoriaCh10Dzomg  = "enemy_1221_dzomg"   // 大君之赐
	victoriaCh10Dzomg2 = "enemy_1221_dzomg_2" // 慷慨之赐

	// 主线第 10 章 14 名敌人 ID（7 对）
	victoriaCh10Dpvt    = "enemy_1222_dpvt"     // 萨卡兹子裔战士
	victoriaCh10Dpvt2   = "enemy_1222_dpvt_2"   // 萨卡兹子裔战士组长
	victoriaCh10Dmech   = "enemy_1223_dmech"    // 萨卡兹子裔工匠
	victoriaCh10Dmech2  = "enemy_1223_dmech_2"  // 萨卡兹子裔工匠组长
	victoriaCh10Dsuply  = "enemy_1224_dsuply"   // 萨卡兹子裔补给车
	victoriaCh10Dsuply2 = "enemy_1224_dsuply_2" // 萨卡兹子裔改装补给车
	victoriaCh10Dkmage  = "enemy_1225_dkmage"   // 萨卡兹子裔链术师
	victoriaCh10Dkmage2 = "enemy_1225_dkmage_2" // 萨卡兹子裔链术师组长
	victoriaCh10Dklord  = "enemy_1226_dklord"   // 萨卡兹子裔集恨者
	victoriaCh10Dklord2 = "enemy_1226_dklord_2" // 萨卡兹子裔集怒者
	victoriaCh10Dair    = "enemy_1227_dair"     // 萨卡兹征用工程无人机
	victoriaCh10Dair2   = "enemy_1227_dair_2"   // 萨卡兹征用尖端无人机
	victoriaCh10Darmy   = "enemy_1229_darmy"    // 萨卡兹王庭军战士
	victoriaCh10Darmy2  = "enemy_1229_darmy_2"  // 萨卡兹王庭军精锐战士
)

func init() {
	registerActivityBattleHook(victoriaCh10BattleHook{})
}

func isVictoriaCh10RebornCreation(id string) bool {
	switch id {
	case victoriaCh10Dzoms, victoriaCh10Dzoms2, victoriaCh10Dzomg, victoriaCh10Dzomg2:
		return true
	}
	return false
}

func isVictoriaCh10Dmech(id string) bool {
	return id == victoriaCh10Dmech || id == victoriaCh10Dmech2
}

func isVictoriaCh10Dkmage(id string) bool {
	return id == victoriaCh10Dkmage || id == victoriaCh10Dkmage2
}

func isVictoriaCh10Dair(id string) bool {
	return id == victoriaCh10Dair || id == victoriaCh10Dair2
}

func isVictoriaCh10Darmy(id string) bool {
	return id == victoriaCh10Darmy || id == victoriaCh10Darmy2
}

// victoriaCh10DeathrattleTarget 返回死亡 1s 后召唤的重生造物 ID；无亡语时返回空串。
func victoriaCh10DeathrattleTarget(id string) string {
	switch id {
	case victoriaCh10Dpvt, victoriaCh10Dmech:
		return victoriaCh10Dzoms
	case victoriaCh10Dpvt2, victoriaCh10Dmech2:
		return victoriaCh10Dzoms2
	case victoriaCh10Dkmage, victoriaCh10Dklord:
		return victoriaCh10Dzomg
	case victoriaCh10Dkmage2, victoriaCh10Dklord2:
		return victoriaCh10Dzomg2
	}
	return ""
}

// buildVictoriaCh10RebornSpec 按 enemy_database.json 精确 L0 数值构建重生造物规格。
func buildVictoriaCh10RebornSpec(spawnID string, legs []LegSpec) SpawnSpec {
	var clonedLegs []LegSpec
	if len(legs) > 0 {
		clonedLegs = append([]LegSpec(nil), legs...)
	}
	base := SpawnSpec{
		EnemyID:              spawnID,
		DamageType:           "PHYSICAL",
		ApplyWay:             "MELEE",
		LifeCost:             1,
		DmgResRatio:          0.9,
		BlockerBlockBonus:    1,
		BlockerBlockMaxStack: 6,
		Legs:                 clonedLegs,
	}
	switch spawnID {
	case victoriaCh10Dzoms:
		base.Name = "大君之触"
		base.HP = 1500
		base.ATK = 280
		base.DEF = 100
		base.RES = 10
		base.MoveSpeed = 1.0
		base.Interval = 2.5
		base.Weight = 0
	case victoriaCh10Dzoms2:
		base.Name = "仁慈之触"
		base.HP = 1500
		base.ATK = 380
		base.DEF = 100
		base.RES = 10
		base.MoveSpeed = 1.0
		base.Interval = 2.5
		base.Weight = 0
	case victoriaCh10Dzomg:
		base.Name = "大君之赐"
		base.HP = 3000
		base.ATK = 680
		base.DEF = 200
		base.RES = 20
		base.MoveSpeed = 0.7
		base.Interval = 4.0
		base.Weight = 3
	case victoriaCh10Dzomg2:
		base.Name = "慷慨之赐"
		base.HP = 3000
		base.ATK = 800
		base.DEF = 200
		base.RES = 20
		base.MoveSpeed = 0.7
		base.Interval = 4.0
		base.Weight = 3
	}
	return base
}

type victoriaCh10PendingSpawn struct {
	SpawnID  string
	Position [2]float64
	Progress float64
	LegIndex int
	LegU     float64
	Legs     []LegSpec
	RemDelay float64
}

type victoriaCh10EnemyState struct {
	DeathrattleQueued bool

	// 萨卡兹子裔工匠 / 组长：「副炮充能」(charge_gunctrl)
	ChargeSP          float64 // 0 -> 5.0 触发
	ChargeUsed        bool    // 仅可触发一次
	Charging          bool
	ChargeElapsed     float64
	ChargeTickAcc     float64
	ChargeInterrupted bool
}

type victoriaCh10CtxState struct {
	Enemies       map[*enemy]*victoriaCh10EnemyState
	PendingSpawns []victoriaCh10PendingSpawn
}

func ensureVictoriaCh10Ctx(ctx *simCtx) *victoriaCh10CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[victoriaCh10CtxState](ctx, victoriaCh10ID); ok && cs != nil {
		return cs
	}
	cs := &victoriaCh10CtxState{
		Enemies: map[*enemy]*victoriaCh10EnemyState{},
	}
	setCtxActState(ctx, victoriaCh10ID, cs)
	return cs
}

func getOrInitVictoriaCh10State(cs *victoriaCh10CtxState, e *enemy) *victoriaCh10EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	st, ok := cs.Enemies[e]
	if ok && st != nil {
		return st
	}
	st = &victoriaCh10EnemyState{}
	cs.Enemies[e] = st
	return st
}

func victoriaCh10EnemyControlled(e *enemy) bool {
	if e == nil {
		return true
	}
	return e.silenceTimer > 0 || e.stunTimer > 0 || e.freezeTimer > 0 ||
		e.sleepTimer > 0 || e.nightmareTimer > 0 || e.isLevitated() || e.isDowned()
}

func victoriaCh10GetGunCtrlCtx(ctx *simCtx) *victoriaCtxState {
	if ctx == nil {
		return nil
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || cs == nil || len(cs.GunCtrls) == 0 {
		return nil
	}
	return cs
}

func victoriaCh10ReduceGunCtrlSP(ctx *simCtx, amount float64) {
	if amount <= 0 {
		return
	}
	csVic := victoriaCh10GetGunCtrlCtx(ctx)
	if csVic == nil {
		return
	}
	for _, gc := range csVic.GunCtrls {
		gc.SP = math.Max(0, gc.SP-amount)
	}
}

func victoriaCh10InterruptDmechCharge(ctx *simCtx, e *enemy, st *victoriaCh10EnemyState, t float64) {
	if st == nil || !st.Charging {
		return
	}
	st.Charging = false
	st.ChargeInterrupted = true
	victoriaCh10ReduceGunCtrlSP(ctx, 15.0)
	if ctx != nil && ctx.verdict != nil && e != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "dmech_charge_interrupted", Who: e.spec.Name,
		})
	}
}

func victoriaCh10CountRebornCreations(ctx *simCtx) int {
	if ctx == nil || ctx.enemies == nil {
		return 0
	}
	cnt := 0
	for _, e := range *ctx.enemies {
		if e != nil && e.alive() && !e.leaked && !e.offMap && isVictoriaCh10RebornCreation(e.spec.EnemyID) {
			cnt++
		}
	}
	return cnt
}

func victoriaCh10CountSupplyAuras(ctx *simCtx) (normalStacks, eliteStacks int) {
	if ctx == nil || ctx.enemies == nil {
		return 0, 0
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.silenceTimer > 0 {
			continue
		}
		switch e.spec.EnemyID {
		case victoriaCh10Dsuply:
			if normalStacks < 5 {
				normalStacks++
			}
		case victoriaCh10Dsuply2:
			if eliteStacks < 5 {
				eliteStacks++
			}
		}
	}
	return normalStacks, eliteStacks
}

// victoriaCh10PickNextChainTarget 在距 cur.cell 半径 maxRadius 内选取最近的未访问存活我方单位。
func victoriaCh10PickNextChainTarget(e *enemy, cur *operator, ops []*operator, visited map[*operator]bool, maxRadius, t float64) *operator {
	if cur == nil || maxRadius <= 0 {
		return nil
	}
	var best *operator
	bestDist := math.Inf(1)
	for _, cand := range ops {
		if cand == nil || visited[cand] || !CanEnemySelectOperator(e, cand, selAbility, cand.blockCamo, t) {
			continue
		}
		d := math.Hypot(cand.cell[0]-cur.cell[0], cand.cell[1]-cur.cell[1])
		if d > maxRadius+1e-9 {
			continue
		}
		if best == nil || d < bestDist || (d == bestDist && higherEnemyPriority(cand, best)) {
			best = cand
			bestDist = d
		}
	}
	return best
}

type victoriaCh10BattleHook struct{}

func (victoriaCh10BattleHook) ActivityID() string { return victoriaCh10ID }

func (victoriaCh10BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureVictoriaCh10Ctx(ctx)
}

func (victoriaCh10BattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	// 6. 萨卡兹征用工程 / 尖端无人机：自带隐匿
	if isVictoriaCh10Dair(e.spec.EnemyID) {
		e.targetFree |= tfHidden
	}
}

func (victoriaCh10BattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil || !isVictoriaCh10Dmech(e.spec.EnemyID) {
		return false
	}
	cs, ok := getCtxActState[victoriaCh10CtxState](e.sim, victoriaCh10ID)
	if !ok || cs == nil {
		return false
	}
	if st := cs.Enemies[e]; st != nil && st.Charging {
		// 持续为伦蒂尼姆城防副炮充能施法期间停留原地
		return true
	}
	return false
}

func (victoriaCh10BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.sim == nil || !isVictoriaCh10Dmech(e.spec.EnemyID) {
		return false
	}
	cs, ok := getCtxActState[victoriaCh10CtxState](e.sim, victoriaCh10ID)
	if !ok || cs == nil {
		return false
	}
	if st := cs.Enemies[e]; st != nil && st.Charging {
		// 持续充能施法期间不进行普通攻击
		return true
	}
	return false
}

func (victoriaCh10BattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !e.alive() || e.sim == nil {
		return 0, 0, 0, 0
	}
	id := e.spec.EnemyID

	// 3. 萨卡兹子裔补给车 / 改装补给车光环：重生造物攻击力 +10%/层（各自上限 5 层，分开计算，可被沉默）
	if isVictoriaCh10RebornCreation(id) {
		n1, n2 := victoriaCh10CountSupplyAuras(e.sim)
		if n1+n2 > 0 {
			atkDelta += e.spec.ATK * 0.10 * float64(n1+n2)
		}
	}

	// 5. 萨卡兹子裔集恨者 / 集怒者：场上每存在 1 个重生造物攻击力 +15% / +25%（上限 6 层）
	if id == victoriaCh10Dklord || id == victoriaCh10Dklord2 {
		cnt := victoriaCh10CountRebornCreations(e.sim)
		if cnt > 6 {
			cnt = 6
		}
		if cnt > 0 {
			perStack := 0.15
			if id == victoriaCh10Dklord2 {
				perStack = 0.25
			}
			atkDelta += e.spec.ATK * perStack * float64(cnt)
		}
	}

	return atkDelta, defDelta, resDelta, weightDelta
}

func (victoriaCh10BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil {
		return
	}
	id := e.spec.EnemyID

	// 6. 萨卡兹征用工程 / 尖端无人机：每次攻击为伦蒂尼姆城防副炮 +1 SP
	if isVictoriaCh10Dair(id) {
		if csVic := victoriaCh10GetGunCtrlCtx(e.sim); csVic != nil {
			victoriaGrantGunCtrlSP(csVic, 1.0)
		}
		return
	}

	if op == nil {
		return
	}

	// 7. 萨卡兹王庭军战士 / 精锐战士：每次攻击附加攻击力 37% 凋亡损伤
	if isVictoriaCh10Darmy(id) {
		if op.alive() {
			op.applyElementDamage(elemDark, e.atk()*0.37, t)
		}
		return
	}

	// 3. 补给车光环下的重生造物：攻击附加各自攻击力 10% 凋亡损伤（补给车与改装补给车分别计算）
	if isVictoriaCh10RebornCreation(id) && e.sim != nil && op.alive() {
		n1, n2 := victoriaCh10CountSupplyAuras(e.sim)
		if n1 > 0 && op.alive() {
			op.applyElementDamage(elemDark, e.atk()*0.10, t)
		}
		if n2 > 0 && op.alive() {
			op.applyElementDamage(elemDark, e.atk()*0.10, t)
		}
		return
	}

	// 4. 萨卡兹子裔链术师 / 组长：主目标附加 30% 攻击力凋亡损伤 + 最多 4 目标跳跃（半径 1.6，每跳 0.85× 衰减）
	if isVictoriaCh10Dkmage(id) {
		baseATK := e.atk()
		if op.alive() {
			op.applyElementDamage(elemDark, baseATK*0.30, t)
		}
		visited := map[*operator]bool{op: true}
		cur := op
		scale := 1.0
		for len(visited) < 4 {
			next := victoriaCh10PickNextChainTarget(e, cur, ops, visited, 1.6, t)
			if next == nil {
				break
			}
			visited[next] = true
			scale *= 0.85
			raw := baseATK * scale
			dmg := resolveDamage(raw, "MAGIC", 1.0, next.defense(), next.res(), next.dodgeVs("MAGIC"))
			dealt := next.takeWithMeta(dmg, "MAGIC", nil, 0)
			spOnHit(next, dealt)
			if !next.alive() {
				next.deathTime = t
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "death", Who: next.spec.Name,
					})
				}
			} else {
				next.applyElementDamage(elemDark, raw*0.30, t)
			}
			cur = next
		}
	}
}

func (victoriaCh10BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	cs := ensureVictoriaCh10Ctx(ctx)
	st := getOrInitVictoriaCh10State(cs, e)

	// 工匠充能期间阵亡：视为被打断，城防副炮损失 15 SP
	if isVictoriaCh10Dmech(e.spec.EnemyID) && st != nil && st.Charging {
		victoriaCh10InterruptDmechCharge(ctx, e, st, t)
	}

	// 1/2/4/5. 死亡 1s 后沿自身路径召唤对应重生造物（进入蓝门漏怪不触发）
	if e.leaked {
		return
	}
	spawnID := victoriaCh10DeathrattleTarget(e.spec.EnemyID)
	if spawnID == "" || (st != nil && st.DeathrattleQueued) {
		return
	}
	if st != nil {
		st.DeathrattleQueued = true
	}
	var legs []LegSpec
	if len(e.spec.Legs) > 0 {
		legs = append([]LegSpec(nil), e.spec.Legs...)
	}
	cs.PendingSpawns = append(cs.PendingSpawns, victoriaCh10PendingSpawn{
		SpawnID:  spawnID,
		Position: e.position,
		Progress: e.progress,
		LegIndex: e.legIndex,
		LegU:     e.legU,
		Legs:     legs,
		RemDelay: 1.0,
	})
}

func (victoriaCh10BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureVictoriaCh10Ctx(ctx)

	// 1. 推进延迟亡语召唤（1.0s 后落地重生造物）
	if len(cs.PendingSpawns) > 0 && ctx.enemies != nil {
		kept := cs.PendingSpawns[:0]
		for i := range cs.PendingSpawns {
			p := cs.PendingSpawns[i]
			p.RemDelay -= dt
			if p.RemDelay > 1e-9 {
				kept = append(kept, p)
				continue
			}
			spec := buildVictoriaCh10RebornSpec(p.SpawnID, p.Legs)
			spawned := newEnemy(spec, ctx.nextEnemyIndex, p.Position, ctx)
			ctx.nextEnemyIndex++
			spawned.progress = p.Progress
			spawned.legIndex = p.LegIndex
			spawned.legU = p.LegU
			*ctx.enemies = append(*ctx.enemies, spawned)
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "ch10_deathrattle_spawn", Who: spawned.spec.Name,
				})
			}
		}
		cs.PendingSpawns = kept
	}

	if ctx.enemies == nil {
		return
	}

	// 2. 推进萨卡兹子裔工匠 / 组长「副炮充能」(charge_gunctrl)
	for _, e := range *ctx.enemies {
		if e == nil || !isVictoriaCh10Dmech(e.spec.EnemyID) {
			continue
		}
		st := getOrInitVictoriaCh10State(cs, e)
		if !e.alive() {
			if st.Charging {
				victoriaCh10InterruptDmechCharge(ctx, e, st, t)
			}
			continue
		}
		if e.leaked || e.offMap {
			continue
		}
		if st.Charging {
			// 被控制或沉默立即打断，令城防副炮损失 15 SP
			if victoriaCh10EnemyControlled(e) {
				victoriaCh10InterruptDmechCharge(ctx, e, st, t)
				continue
			}
			st.ChargeElapsed += dt
			st.ChargeTickAcc += dt
			for st.ChargeTickAcc >= 1.0-1e-9 {
				st.ChargeTickAcc -= 1.0
				if csVic := victoriaCh10GetGunCtrlCtx(ctx); csVic != nil {
					victoriaGrantGunCtrlSP(csVic, 1.0)
				}
			}
			if st.ChargeElapsed >= 20.0-1e-9 {
				st.Charging = false
			}
			continue
		}
		if st.ChargeUsed {
			continue
		}
		st.ChargeSP += dt
		if st.ChargeSP >= 5.0-1e-9 && !victoriaCh10EnemyControlled(e) {
			if victoriaCh10GetGunCtrlCtx(ctx) != nil {
				st.ChargeUsed = true
				st.Charging = true
				st.ChargeElapsed = 0
				st.ChargeTickAcc = 0
			}
		}
	}
}
