package main

import (
	"math"
)

// enemy_victoria_ch09.go 实现主线第 9 章（维多利亚·深池 / Dublinn）全部 7 对（14 名）敌人机制（零近似）：
//   1. enemy_1169_duphlx / _2 (深池方阵步兵 / 深池方阵指挥官)
//      — 折射(+70 RES, 可沉默)；半径 1.5 内其他方阵步兵/指挥官 DEF +200（无限叠加，不可沉默）
//   2. enemy_1171_durokt / _2 (深池飞行兵 / 深池飞行大队队长)
//      — 折射(+70 RES, 可沉默)；初始近地悬浮(IsFlying=true, 失衡免疫, 1.3远程攻击)；
//        受晕眩/无法行动/沉睡/冻结/束缚后永久切换步行模式(IsFlying=false, 仅阻挡近战)并晕眩 0.5s
//   3. enemy_1173_duspfr / _2 (深池焚毁者 / 深池焚毁者队长)
//      — 普攻仅阻挡近战物伤；技能「焚毁」(Flame, CD 10s, 持续 6s)：每 0.5s 造成 12% ATK 法伤 + 6% ATK 灼燃损伤（可被沉默/晕眩打断）；
//        天赋可沉默不死 -> 触发「爆炸」(DeadBoom)：半径 1.5 我方 100% ATK 法伤，其他焚毁者 10000% ATK 真伤，随后强制自毁
//   4. enemy_1174_duholy / _2 (深池伙友卫队 / 深池伙友卫队精英)
//      — 折射(+70 RES, 可沉默)；基础嘲讽 +1；自身半径 1.4 内存在伙友影刃/精英时，半径 1.1 内我方单位攻速 -30
//   5. enemy_1175_dushdo / _2 (深池伙友影刃 / 深池伙友影刃精英)
//      — 隐匿(tfHidden)；自身半径 1.4 内存在伙友卫队/精英时，攻击间隔减少 1.2s / 1.3s
//   6. enemy_1176_dusocr / _2 (深池塑能术师 / 深池塑能术师队长)
//      — 不普攻；未被阻挡(SummonFireBall2, 初动5s/CD5s)或被阻挡(SummonFireBall, 初动3s/CD6s)时，
//        在自身位置沿自身剩余路径召唤 1 个净浊之焰（不可沉默）
//   7. enemy_1177_dufrbl / _2 (净浊之焰)
//      — 无敌/不可选中/不可阻挡/无视停驻检查点；10s 内攻击力每 0.1s 线性降低至 30%(-70%)，满 10s 强制自毁；
//        接触 1×1 内低地我方单位时爆炸：半径 1.8 内所有我方单位受当前 100% ATK 法伤 + 100% ATK 灼燃损伤，随后强制自毁

const victoriaCh09ID = "victoria_ch09"

const (
	victoriaCh09Duphlx  = "enemy_1169_duphlx"
	victoriaCh09Duphlx2 = "enemy_1169_duphlx_2"
	victoriaCh09Durokt  = "enemy_1171_durokt"
	victoriaCh09Durokt2 = "enemy_1171_durokt_2"
	victoriaCh09Duspfr  = "enemy_1173_duspfr"
	victoriaCh09Duspfr2 = "enemy_1173_duspfr_2"
	victoriaCh09Duholy  = "enemy_1174_duholy"
	victoriaCh09Duholy2 = "enemy_1174_duholy_2"
	victoriaCh09Dushdo  = "enemy_1175_dushdo"
	victoriaCh09Dushdo2 = "enemy_1175_dushdo_2"
	victoriaCh09Dusocr  = "enemy_1176_dusocr"
	victoriaCh09Dusocr2 = "enemy_1176_dusocr_2"
	victoriaCh09Dufrbl  = "enemy_1177_dufrbl"
	victoriaCh09Dufrbl2 = "enemy_1177_dufrbl_2"
)

func init() {
	registerActivityBattleHook(victoriaCh09BattleHook{})
}

func isVictoriaDuphlx(id string) bool {
	return id == victoriaCh09Duphlx || id == victoriaCh09Duphlx2
}

func isVictoriaDurokt(id string) bool {
	return id == victoriaCh09Durokt || id == victoriaCh09Durokt2
}

func isVictoriaDuspfr(id string) bool {
	return id == victoriaCh09Duspfr || id == victoriaCh09Duspfr2
}

func isVictoriaDuholy(id string) bool {
	return id == victoriaCh09Duholy || id == victoriaCh09Duholy2
}

func isVictoriaDushdo(id string) bool {
	return id == victoriaCh09Dushdo || id == victoriaCh09Dushdo2
}

func isVictoriaDusocr(id string) bool {
	return id == victoriaCh09Dusocr || id == victoriaCh09Dusocr2
}

func isVictoriaDufrbl(id string) bool {
	return id == victoriaCh09Dufrbl || id == victoriaCh09Dufrbl2
}

func isVictoriaCh09Refracting(id string) bool {
	return isVictoriaDuphlx(id) || isVictoriaDurokt(id) || isVictoriaDuholy(id)
}

type victoriaCh09EnemyState struct {
	// 深池飞行兵：是否已永久切入步行模式
	DuroktLanded bool

	// 深池焚毁者：「焚毁」(Flame) 引导与「爆炸」(DeadBoom) 不死
	FlameCD           float64
	FlameActive       bool
	FlameTarget       *operator
	FlameElapsed      float64
	FlameTickAcc      float64
	DeadBoomTriggered bool
	DeadBoomActive    bool

	// 深池伙友影刃：原始基础攻击间隔（用于动态扣除 1.2s / 1.3s 与还原）
	BaseInterval float64

	// 深池塑能术师：被阻挡(SummonFireBall)与未被阻挡(SummonFireBall2)独立冷却
	SummonBlockedCD   float64
	SummonUnblockedCD float64

	// 净浊之焰：存活时间（用于 10s 线性衰减至 30% 及满 10s 自毁）
	FireballAge      float64
	FireballExploded bool
}

type victoriaCh09CtxState struct {
	Enemies map[*enemy]*victoriaCh09EnemyState
}

func ensureVictoriaCh09Ctx(ctx *simCtx) *victoriaCh09CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[victoriaCh09CtxState](ctx, victoriaCh09ID); ok && cs != nil {
		return cs
	}
	cs := &victoriaCh09CtxState{
		Enemies: map[*enemy]*victoriaCh09EnemyState{},
	}
	setCtxActState(ctx, victoriaCh09ID, cs)
	return cs
}

func getOrInitVictoriaCh09State(cs *victoriaCh09CtxState, e *enemy) *victoriaCh09EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &victoriaCh09EnemyState{}
	switch {
	case isVictoriaDuspfr(e.spec.EnemyID):
		st.FlameCD = 0 // 初动 0s
	case isVictoriaDushdo(e.spec.EnemyID):
		base := e.spec.Interval
		if base <= 0 {
			base = 2.1
		}
		st.BaseInterval = base
	case isVictoriaDusocr(e.spec.EnemyID):
		st.SummonBlockedCD = 3.0   // SummonFireBall initCooldown=3
		st.SummonUnblockedCD = 5.0 // SummonFireBall2 initCooldown=5
	}
	cs.Enemies[e] = st
	return st
}

func victoriaCh09PickTarget(e *enemy, ops []*operator, radius float64) *operator {
	if e == nil || radius <= 0 {
		return nil
	}
	var picked *operator
	bestTaunt := math.Inf(-1)
	for _, op := range ops {
		if op == nil || !op.alive() || op.dozeTimer > 0 {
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

func victoriaCh09HasNearbyDushdo(ctx *simCtx, e *enemy, radius float64) bool {
	if ctx == nil || ctx.enemies == nil || e == nil {
		return false
	}
	for _, other := range *ctx.enemies {
		if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
			continue
		}
		if !isVictoriaDushdo(other.spec.EnemyID) {
			continue
		}
		if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= radius {
			return true
		}
	}
	return false
}

func victoriaCh09HasNearbyDuholy(ctx *simCtx, e *enemy, radius float64) bool {
	if ctx == nil || ctx.enemies == nil || e == nil {
		return false
	}
	for _, other := range *ctx.enemies {
		if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
			continue
		}
		if !isVictoriaDuholy(other.spec.EnemyID) {
			continue
		}
		if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= radius {
			return true
		}
	}
	return false
}

func victoriaCh09BuildFireballLegs(caster *enemy) []LegSpec {
	if caster == nil || len(caster.spec.Legs) == 0 || caster.legIndex >= len(caster.spec.Legs) {
		pos := [2]float64{}
		if caster != nil {
			pos = caster.position
		}
		return []LegSpec{{Kind: "walk", Points: [][2]float64{pos, pos}, Length: 0}}
	}
	var out []LegSpec
	started := false
	for i := caster.legIndex; i < len(caster.spec.Legs); i++ {
		leg := caster.spec.Legs[i]
		// 净浊之焰无视停驻检查点（跳过 wait 段）
		if leg.Kind == "wait" {
			continue
		}
		if !started && i == caster.legIndex && leg.Kind == "walk" && len(leg.Points) >= 2 {
			// 从施法者当前坐标直接衔接到本段剩余航点
			pts := make([][2]float64, 0, len(leg.Points)+1)
			pts = append(pts, caster.position)
			acc := 0.0
			for j := 1; j < len(leg.Points); j++ {
				dx := leg.Points[j][0] - leg.Points[j-1][0]
				dy := leg.Points[j][1] - leg.Points[j-1][1]
				acc += math.Hypot(dx, dy)
				if acc > caster.legU+1e-6 || j == len(leg.Points)-1 {
					pts = append(pts, leg.Points[j])
				}
			}
			out = append(out, LegSpec{
				Kind:   "walk",
				Points: pts,
				Length: legLength(pts),
			})
			started = true
			continue
		}
		pts := make([][2]float64, len(leg.Points))
		copy(pts, leg.Points)
		out = append(out, LegSpec{
			Kind:    leg.Kind,
			Points:  pts,
			Length:  leg.Length,
			Seconds: 0,
		})
		started = true
	}
	if len(out) == 0 {
		out = []LegSpec{{Kind: "walk", Points: [][2]float64{caster.position, caster.position}, Length: 0}}
	}
	return out
}

func victoriaCh09SpawnFireball(ctx *simCtx, caster *enemy, t float64) *enemy {
	if ctx == nil || ctx.enemies == nil || caster == nil {
		return nil
	}
	fbID := victoriaCh09Dufrbl
	fbATK := 500.0
	if caster.spec.EnemyID == victoriaCh09Dusocr2 {
		fbID = victoriaCh09Dufrbl2
		fbATK = 600.0
	}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name:        "净浊之焰",
		EnemyID:     fbID,
		HP:          100,
		ATK:         fbATK,
		DEF:         0,
		RES:         0,
		MoveSpeed:   2.5,
		Interval:    2.0,
		AttackRange: 1.8,
		DamageType:  "MAGIC",
		ApplyWay:    "MELEE",
		Unblockable: true,
		Weight:      1,
		LifeCost:    0,
		Immunities:  map[string]bool{"stunImmune": true},
		Legs:        victoriaCh09BuildFireballLegs(caster),
	}
	ne := newEnemy(sp, idx, caster.position, ctx)
	*ctx.enemies = append(*ctx.enemies, ne)
	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "dusocr_summon_fireball", Who: caster.spec.Name,
		})
	}
	return ne
}

func victoriaCh09ApplyArtsAndBurn(op *operator, rawArts, burnEP, t float64, verdict *Verdict) {
	if op == nil || !op.alive() {
		return
	}
	if rawArts > 0 {
		dmg := resolveDamage(rawArts, "MAGIC", 1.0, op.defense(), op.res(), 0)
		if dmg > 0 {
			op.hp -= dmg
			if op.hp <= 0 {
				op.hp = 0
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "death", Who: op.spec.Name,
					})
				}
			}
		}
	}
	if burnEP > 0 && op.alive() {
		op.applyElementDamage(elemFire, burnEP, t)
	}
}

type victoriaCh09BattleHook struct{}

func (victoriaCh09BattleHook) ActivityID() string { return victoriaCh09ID }

func (victoriaCh09BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureVictoriaCh09Ctx(ctx)
}

func (victoriaCh09BattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	id := e.spec.EnemyID

	// 折射（+70 RES，可被沉默）：与 enemy_generic_mech.go 保持幂等兼容
	if isVictoriaCh09Refracting(id) {
		if e.refractionResDelta <= 0 {
			delta := e.spec.RefractingResDelta
			if delta <= 0 {
				delta = 70.0
			}
			e.refraction.Set(true)
			e.refractionResDelta = delta
		}
	}

	switch {
	case isVictoriaDurokt(id):
		// 初始模式：近地悬浮 + 失衡免疫 + 远程攻击(1.3)
		e.spec.IsFlying = true
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "ALL" {
			e.spec.ApplyWay = "RANGED"
		}
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.3
		}
		imm := map[string]bool{}
		for k, v := range e.spec.Immunities {
			imm[k] = v
		}
		imm["unbalancedImmune"] = true
		e.spec.Immunities = imm

	case isVictoriaDuholy(id):
		// 基础嘲讽等级 +1（若规格未自带 TauntLevel）
		if e.spec.TauntLevel == 0 {
			e.tauntDelta += 1.0
		}

	case isVictoriaDushdo(id):
		// 隐匿
		e.targetFree |= tfHidden

	case isVictoriaDufrbl(id):
		// 无敌、不可选中、不可阻挡
		e.invincible = true
		e.targetFree |= tfUntargetable
		e.spec.Unblockable = true
	}

	if e.sim != nil {
		cs := ensureVictoriaCh09Ctx(e.sim)
		getOrInitVictoriaCh09State(cs, e)
	}
}

// EnemyStatDeltas 处理：
//   - 深池方阵步兵/指挥官：半径 1.5 内每存在 1 名其他方阵步兵/指挥官，DEF +200（无限叠加，不可沉默）
//   - 净浊之焰：10s 内每 0.1s 线性衰减攻击力至 30%（Weaken.atk = -0.7）
func (victoriaCh09BattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !e.alive() || e.sim == nil {
		return 0, 0, 0, 0
	}
	id := e.spec.EnemyID

	if isVictoriaDuphlx(id) && e.sim.enemies != nil {
		for _, other := range *e.sim.enemies {
			if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
				continue
			}
			if !isVictoriaDuphlx(other.spec.EnemyID) {
				continue
			}
			if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= 1.5 {
				defDelta += 200.0
			}
		}
	}

	if isVictoriaDufrbl(id) {
		if cs, ok := getCtxActState[victoriaCh09CtxState](e.sim, victoriaCh09ID); ok && cs != nil {
			if st := cs.Enemies[e]; st != nil && st.FireballAge > 0 {
				steps := math.Floor(st.FireballAge/0.1 + 1e-9)
				if steps > 100 {
					steps = 100
				}
				atkDelta -= e.spec.ATK * 0.7 * (steps / 100.0)
			}
		}
	}

	return atkDelta, defDelta, resDelta, weightDelta
}

// OperatorAspdDelta 处理深池伙友卫队/精英力场：
// 自身半径 1.4 内存在伙友影刃/精英时，半径 1.1 内我方单位攻速 -30（不叠加）
func (victoriaCh09BattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || !o.alive() || o.sim == nil || o.sim.enemies == nil {
		return 0
	}
	for _, e := range *o.sim.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || !isVictoriaDuholy(e.spec.EnemyID) {
			continue
		}
		if math.Hypot(e.position[0]-o.cell[0], e.position[1]-o.cell[1]) > 1.1 {
			continue
		}
		if victoriaCh09HasNearbyDushdo(o.sim, e, 1.4) {
			return -30.0
		}
	}
	return 0
}

func (victoriaCh09BattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || op == nil {
		return true
	}
	id := e.spec.EnemyID
	// 深池焚毁者：普攻仅进行阻挡攻击（远程火力走 Flame 技能）
	if isVictoriaDuspfr(id) {
		return e.blockedBy == op
	}
	// 深池飞行兵：切入步行模式后仅进行阻挡攻击
	if isVictoriaDurokt(id) && e.sim != nil {
		if cs, ok := getCtxActState[victoriaCh09CtxState](e.sim, victoriaCh09ID); ok && cs != nil {
			if st := cs.Enemies[e]; st != nil && st.DuroktLanded {
				return e.blockedBy == op
			}
		}
	}
	return true
}

func (victoriaCh09BattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	id := e.spec.EnemyID
	if isVictoriaDuspfr(id) {
		if cs, ok := getCtxActState[victoriaCh09CtxState](e.sim, victoriaCh09ID); ok && cs != nil {
			if st := cs.Enemies[e]; st != nil && (st.FlameActive || st.DeadBoomActive) {
				// 引导「焚毁」或触发「爆炸」期间停在原地
				return true
			}
		}
	}
	return false
}

func (victoriaCh09BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil {
		return false
	}
	id := e.spec.EnemyID
	// 深池塑能术师、净浊之焰不走常规普攻
	if isVictoriaDusocr(id) || isVictoriaDufrbl(id) {
		return true
	}
	// 深池焚毁者在引导「焚毁」或「爆炸」期间不执行常规普攻
	if isVictoriaDuspfr(id) && e.sim != nil {
		if cs, ok := getCtxActState[victoriaCh09CtxState](e.sim, victoriaCh09ID); ok && cs != nil {
			if st := cs.Enemies[e]; st != nil && (st.FlameActive || st.DeadBoomActive) {
				return true
			}
		}
	}
	return false
}

// FilterEnemyDamage 处理深池焚毁者可沉默不死（触发「爆炸」DeadBoom）
func (victoriaCh09BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || !isVictoriaDuspfr(e.spec.EnemyID) || e.sim == nil {
		return amount
	}
	cs := ensureVictoriaCh09Ctx(e.sim)
	st := getOrInitVictoriaCh09State(cs, e)
	if st == nil {
		return amount
	}
	if st.DeadBoomActive {
		return 0
	}
	if amount >= e.hp && !st.DeadBoomTriggered && e.silenceTimer <= 0 {
		st.DeadBoomTriggered = true
		st.DeadBoomActive = true
		st.FlameActive = false
		st.FlameTarget = nil
		e.hp = 1
		e.invincible = true
		e.targetFree |= tfUntargetable
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func (victoriaCh09BattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	if cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && cs.Destroyed[cell] {
		return ActivityDeployDecision{RejectReason: "tile_destroyed_by_petrified_ray"}
	}
	return ActivityDeployDecision{}
}

// Friendly aerial units are represented by summon IDs, not terrain height.
func ch09FlyingUnit(op *operator) bool {
	switch op.spec.CharID {
	case "token_10005_mgllan_drone1", "token_10005_mgllan_drone2", "token_10005_mgllan_drone3", "trap_726_cdrone", "trap_727_cdronea", "trap_728_cdroneb":
		return true
	}
	return false
}

func ch09Obstacle(id string) bool {
	return id == "trap_001_crate" || id == "trap_043_dupilr"
}

func ch09FlameContact(ctx *simCtx, e *enemy, ops []*operator, enemies []*enemy) bool {
	if e.blockedBy != nil && e.blockedBy.alive() {
		return true
	}
	inside := func(pos [2]float64) bool {
		return math.Abs(e.position[0]-pos[0]) <= 0.5 && math.Abs(e.position[1]-pos[1]) <= 0.5
	}
	cs, _ := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	for _, op := range ops {
		if op == nil || !op.alive() || !inside(op.cell) || ch09FlyingUnit(op) {
			continue
		}
		if ch09Obstacle(op.spec.CharID) {
			return true
		}
		high := false
		if cs != nil {
			for _, cell := range cs.Cfg.HighGroundCells {
				if mrOpCell(op) == cell {
					high = true
					break
				}
			}
		}
		if !high {
			return true
		}
	}
	for _, other := range enemies {
		if other != nil && other.alive() && !other.leaked && !other.offMap && !other.spec.IsFlying && ch09Obstacle(other.spec.EnemyID) && inside(other.position) {
			return true
		}
	}
	if cs != nil {
		for _, p := range cs.Pillars {
			if !p.Toppled && inside([2]float64{float64(p.Cell[0]), float64(p.Cell[1])}) {
				return true
			}
		}
	}
	return false
}

func (victoriaCh09BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 || ctx.enemies == nil {
		return
	}
	cs := ensureVictoriaCh09Ctx(ctx)
	var ops []*operator
	if ctx.ops != nil {
		ops = *ctx.ops
	}

	// 快照当前列表以便召唤物追加时迭代安全
	snapshot := make([]*enemy, len(*ctx.enemies))
	copy(snapshot, *ctx.enemies)

	for _, e := range snapshot {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		id := e.spec.EnemyID

		switch {
		case isVictoriaDurokt(id):
			// 深池飞行兵 / 飞行大队队长：受晕眩/无法行动/沉睡/冻结/束缚后永久落地 + 0.5s 晕眩
			st := getOrInitVictoriaCh09State(cs, e)
			if !st.DuroktLanded {
				triggered := e.stunTimer > 0 ||
					e.frozen() ||
					e.sleepTimer > 0 ||
					e.nightmareTimer > 0 ||
					e.bindTimer > 0 ||
					e.downedTimer > 0 ||
					(e.extraAbnormalFlags&(flagStun|flagUnableAction|flagFrozen|flagSleeping|flagAsleep|flagBind)) != 0
				if triggered {
					st.DuroktLanded = true
					e.spec.IsFlying = false
					e.spec.ApplyWay = "MELEE"
					if e.spec.Immunities != nil {
						delete(e.spec.Immunities, "unbalancedImmune")
					}
					e.stunTimer = math.Max(e.stunTimer, 0.5)
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "durokt_land", Who: e.spec.Name,
						})
					}
				}
			}

		case isVictoriaDuspfr(id):
			// 深池焚毁者 / 队长：爆炸结算 + 焚毁引导
			st := getOrInitVictoriaCh09State(cs, e)
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 1.5
			}
			if st.DeadBoomActive {
				boomATK := e.atk()
				// 对半径 1.5 内我方单位造成 100% ATK 法术伤害
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= rng {
						victoriaCh09ApplyArtsAndBurn(op, boomATK, 0, t, ctx.verdict)
					}
				}
				// 对半径 1.5 内其他深池焚毁者/队长造成 10000% ATK 真实伤害
				for _, other := range *ctx.enemies {
					if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
						continue
					}
					if !isVictoriaDuspfr(other.spec.EnemyID) {
						continue
					}
					if math.Hypot(e.position[0]-other.position[0], e.position[1]-other.position[1]) <= rng {
						other.takeTyped(boomATK*100.0, "TRUE", nil, true)
					}
				}
				// 强制击杀自身（无来源）
				st.DeadBoomActive = false
				e.invincible = false
				e.hp = 0
				e.lastHitBy = nil
				releaseEnemyBlock(e)
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "duspfr_deadboom", Who: e.spec.Name,
					})
				}
				dispatchActivityOnEnemyDeath(e, ctx, nil, t)
				continue
			}

			// 焚毁 (Flame)：每 0.5s 12% ATK 法伤 + 6% ATK 灼燃损伤，持续 6s，CD 10s；沉默/晕眩立即打断
			if st.FlameActive {
				broken := e.silenceTimer > 0 ||
					e.stunTimer > 0 ||
					e.frozen() ||
					e.sleepTimer > 0 ||
					e.isLevitated() ||
					e.isDowned() ||
					st.FlameTarget == nil ||
					!st.FlameTarget.alive() ||
					math.Hypot(e.position[0]-st.FlameTarget.cell[0], e.position[1]-st.FlameTarget.cell[1]) > rng
				if broken {
					st.FlameActive = false
					st.FlameTarget = nil
					st.FlameCD = 10.0
				} else {
					st.FlameElapsed += dt
					st.FlameTickAcc += dt
					for st.FlameTickAcc >= 0.5-1e-9 {
						st.FlameTickAcc -= 0.5
						if st.FlameTarget == nil || !st.FlameTarget.alive() {
							break
						}
						curATK := e.atk()
						victoriaCh09ApplyArtsAndBurn(st.FlameTarget, curATK*0.12, curATK*0.06, t, ctx.verdict)
					}
					if st.FlameElapsed >= 6.0-1e-9 || st.FlameTarget == nil || !st.FlameTarget.alive() {
						st.FlameActive = false
						st.FlameTarget = nil
						st.FlameCD = 10.0
					}
				}
			} else {
				if st.FlameCD > 0 {
					st.FlameCD -= dt
				}
				if st.FlameCD <= 1e-9 && e.silenceTimer <= 0 && !blocksAbility(e.abnormalFlags()) {
					if target := victoriaCh09PickTarget(e, ops, rng); target != nil {
						st.FlameActive = true
						st.FlameTarget = target
						st.FlameElapsed = 0
						st.FlameTickAcc = 0
					}
				}
			}

		case isVictoriaDushdo(id):
			// 深池伙友影刃 / 精英：半径 1.4 内存在伙友卫队/精英时，基础攻击间隔 -1.2s / -1.3s
			st := getOrInitVictoriaCh09State(cs, e)
			if victoriaCh09HasNearbyDuholy(ctx, e, 1.4) {
				reduction := 1.2
				if id == victoriaCh09Dushdo2 {
					reduction = 1.3
				}
				e.spec.Interval = math.Max(0.1, st.BaseInterval-reduction)
			} else {
				e.spec.Interval = st.BaseInterval
			}

		case isVictoriaDusocr(id):
			// 深池塑能术师 / 队长：被阻挡(3s/6s)与未被阻挡(5s/5s)召唤净浊之焰（不可沉默）
			st := getOrInitVictoriaCh09State(cs, e)
			if st.SummonBlockedCD > 0 {
				st.SummonBlockedCD = math.Max(0, st.SummonBlockedCD-dt)
			}
			if st.SummonUnblockedCD > 0 {
				st.SummonUnblockedCD = math.Max(0, st.SummonUnblockedCD-dt)
			}
			if blocksAbility(e.abnormalFlags()) {
				continue
			}
			if e.blockedBy != nil && e.blockedBy.alive() {
				if st.SummonBlockedCD <= 1e-9 {
					victoriaCh09SpawnFireball(ctx, e, t)
					st.SummonBlockedCD = 6.0
				}
			} else {
				if st.SummonUnblockedCD <= 1e-9 {
					victoriaCh09SpawnFireball(ctx, e, t)
					st.SummonUnblockedCD = 5.0
				}
			}

		case isVictoriaDufrbl(id):
			// 净浊之焰：无视停驻检查点；10s 线性衰减至 30% 后自毁；遇 1×1 低地我方单位爆炸
			st := getOrInitVictoriaCh09State(cs, e)
			if st.FireballExploded {
				continue
			}
			// 跳过任何 wait 检查点
			for e.legIndex < len(e.spec.Legs) && e.spec.Legs[e.legIndex].Kind == "wait" {
				e.legIndex++
				e.legU = 0
			}
			st.FireballAge += dt
			if ch09FlameContact(ctx, e, ops, snapshot) {
				st.FireballExploded = true
				curATK := e.atk()
				rng := e.spec.AttackRange
				if rng <= 0 {
					rng = 1.8
				}
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if !ch09FlyingUnit(op) && (op == e.blockedBy || math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= rng) {
						victoriaCh09ApplyArtsAndBurn(op, curATK, curATK, t, ctx.verdict)
					}
				}
				e.invincible = false
				e.hp = 0
				e.lastHitBy = nil
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "dufrbl_explode", Who: e.spec.Name,
					})
				}
				dispatchActivityOnEnemyDeath(e, ctx, nil, t)
				continue
			}
			// 满 10s 强制击杀自身
			if st.FireballAge >= 10.0-1e-9 {
				st.FireballExploded = true
				e.invincible = false
				e.hp = 0
				e.lastHitBy = nil
				dispatchActivityOnEnemyDeath(e, ctx, nil, t)
			}
		}
	}
}
