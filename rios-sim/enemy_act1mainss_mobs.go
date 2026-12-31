package main

import (
	"math"
)

// enemy_act1mainss_mobs.go 实现主线第十四章「慈悲灯塔」(act1mainss) 其余 12 名特有敌人（8 个家族）
// 的完整确定性运行时机制（零近似）：
//   1. enemy_1420_lrmm                (活性源石风暴)
//      — 非首要目标、无敌、不可阻挡、不普攻；追踪场上最晚登场的信标(enemy_1421_lrchld)移动；
//        初始半径 0.8，清除半径内源石污染区每格 +1 层增幅，目标半径 +0.2（上限 8.0），
//        实际半径以 0.0083/帧 (0.249/s) 趋近目标半径；
//        范围内单位自然回技速度 -80%，每秒受 min(200, 50+25*stacks) [Lv1/磨难: min(400, 100+30*stacks)] 真实伤害（同类取最高）。
//   2. enemy_1425_lrcmra / _2         (孽罪奇美拉 / 渎罪奇美拉)
//      — 受源石污染区或活性源石风暴影响后切换至污染模式：普攻转为法术伤害，攻击力 +AtkBoost.atk(默认0)；
//        半径 1.2 范围内单位自然回技速度 -80%，每 0.5s 受 50 真实伤害（同类取最高）。
//   3. enemy_1426_lrthef              (萨卡兹祭坛看护者)
//      — 不可阻挡、不普攻；受击时叠加 1 层 1.5s 移速 -0.15（无限叠加、独立计时）；
//        未携带信标时拾取半径 0.25 内的信标(enemy_1421_lrchld)令其退场；
//        退场时若携带信标，则在自身所在地块中心重新召唤 1 个信标。
//   4. enemy_1429_lrwzrd / _2         (聚焦魂灵残迹 / 棱镜魂灵残迹)
//      — 吸收半径 0.25 内的魂灵涡流(enemy_1428_lrsoul)获得 1 层充能（上限 3 层）并令其退场；
//        技能「巫术激流」(Laser, init=0, cd=15)：持有充能且同行/同列存在我方单位时消耗全部充能，
//        向目标正方向持续 7.8s 发射宽 0.65 激光，每秒对路径内我方单位造成 40%/50% ATK 法术伤害，
//        技能期间攻击力每秒 +40%/+200%，上限 +(消耗层数*25% / *40%)。
//   5. enemy_1430_lrrook / _2         (愧悔魂灵圣杯 / 殉亡魂灵圣杯)
//      — 飞行、静态刚体、不普攻；未消失时令半径 1.7 内未受其他圣杯影响的地面敌方单位
//        所受伤害降至 5% (damage_scale=0.05)，减少的 95% 伤害以真实伤害由自身承担。
//   6. enemy_1431_lrmzrd / _2         (注能魂灵法骸 / 粹影魂灵法骸)
//      — 吸收半径 0.25 内的魂灵涡流(enemy_1428_lrsoul)获得 1 层充能（上限 3 层）并令其退场；
//        技能「巫术旋流」(summonFireball, init=0, cd=15)：消耗 1 层充能召唤 1 颗法球（上限 3 颗），
//        以 50°/s 角速度、0.9 半径逆时针环绕自身，碰撞半径 0.45，命中我方单位（无视迷彩）
//        造成 100%/120% ATK 法术伤害并消散。
//   7. enemy_3007_lrssia              (特蕾西娅，“演出”)
//      — 非首要目标、不普攻、自缚；P1 持续 5s 后经 switch2s1 切入 P2；
//        P2 5s 后释放全屏 AOE（对所有我方单位 1000 真实伤害，推开演出阿米娅并使其 1.5s 移速 -100%），
//        同步经 summonShield 召唤 4 环永恒尘埃（r=1..4, 各5颗, 80°/s, 持续13.4/12.8/12.2/11.5s,
//        触碰 100% ATK 法伤 + 0.5s 移速 -80%）；17.5s 经 cancelShield 清除尘埃；
//        20s 经 summonShield_2 召唤 16 次 r=5.0 追踪演出阿米娅的尘埃（100% ATK 法伤 + 1.0s 移速 -95%）。
//   8. enemy_3008_lramiy              (演出阿米娅)
//      — 飞行、非首要目标、不可阻挡、不普攻、受我方单位伤害降至 0；
//        技能「咒愈」(Heal, init=13)：攻击特蕾西娅，“演出” 1 次并恢复自身与 1 名我方单位 500 生命；
//        技能「捕获特蕾西娅」(CaptureLrssia, r=1.2)：距离 <=1.2 触发 10s 持续施法，
//        每秒对特蕾西娅造成 1000 真实伤害，施法结束 3s 后结算演出胜利退场。

const act1MainMobsID = "act1mainss_mobs"

const (
	// 主线第 14 章 12 名目标敌人 ID
	act1MainMobLrmm    = "enemy_1420_lrmm"
	act1MainMobLrcmra  = "enemy_1425_lrcmra"
	act1MainMobLrcmra2 = "enemy_1425_lrcmra_2"
	act1MainMobLrthef  = "enemy_1426_lrthef"
	act1MainMobLrwzrd  = "enemy_1429_lrwzrd"
	act1MainMobLrwzrd2 = "enemy_1429_lrwzrd_2"
	act1MainMobLrrook  = "enemy_1430_lrrook"
	act1MainMobLrrook2 = "enemy_1430_lrrook_2"
	act1MainMobLrmzrd  = "enemy_1431_lrmzrd"
	act1MainMobLrmzrd2 = "enemy_1431_lrmzrd_2"
	act1MainMobLrssia  = "enemy_3007_lrssia"
	act1MainMobLramiy  = "enemy_3008_lramiy"

	// 联动实体 ID（信标 / 魂灵涡流）
	act1MainMobLrchld = "enemy_1421_lrchld"
	act1MainMobLrsoul = "enemy_1428_lrsoul"
)

func init() {
	registerActivityBattleHook(act1MainMobsBattleHook{})
}

func isAct1MainMobLrmm(id string) bool {
	return id == act1MainMobLrmm
}

func isAct1MainMobLrcmra(id string) bool {
	return id == act1MainMobLrcmra || id == act1MainMobLrcmra2
}

func isAct1MainMobLrthef(id string) bool {
	return id == act1MainMobLrthef
}

func isAct1MainMobLrwzrd(id string) bool {
	return id == act1MainMobLrwzrd || id == act1MainMobLrwzrd2
}

func isAct1MainMobLrrook(id string) bool {
	return id == act1MainMobLrrook || id == act1MainMobLrrook2
}

func isAct1MainMobLrmzrd(id string) bool {
	return id == act1MainMobLrmzrd || id == act1MainMobLrmzrd2
}

func isAct1MainMobLrssia(id string) bool {
	return id == act1MainMobLrssia
}

func isAct1MainMobLramiy(id string) bool {
	return id == act1MainMobLramiy
}

func isAct1MainMobTarget(id string) bool {
	return id == act1MainMobLrchld ||
		isAct1MainMobLrmm(id) ||
		isAct1MainMobLrcmra(id) ||
		isAct1MainMobLrthef(id) ||
		isAct1MainMobLrwzrd(id) ||
		isAct1MainMobLrrook(id) ||
		isAct1MainMobLrmzrd(id) ||
		isAct1MainMobLrssia(id) ||
		isAct1MainMobLramiy(id)
}

type act1MainFireball struct {
	Angle          float64 // rad, 逆时针 50°/s
	LastClearEpoch int     // 追踪最近一次 Logos S3 弹道清除纪元
}

type act1MainDustOrb struct {
	Ring         int     // 1..5
	Radius       float64 // 1..5
	Angle        float64 // rad
	AngularSpd   float64 // rad/s
	Remaining    float64 // s
	SlowRatio    float64 // -0.80 or -0.95
	SlowDuration float64 // 0.5 or 1.0
	Homing       bool    // ring 5 tracks lramiy
	HomingDelay  float64 // delay before homing activates
	Pos          [2]float64
	HasPos       bool
	HitCD        map[*operator]float64
	HitAmiyaCD   float64
}

type act1MainMobState struct {
	// 1. 活性源石风暴 (1420)
	StormRadius       float64
	StormTargetRadius float64
	StormStacks       int
	StormBaseDmg      float64
	StormDmgStep      float64
	StormMaxDmg       float64

	// 2. 孽罪/渎罪奇美拉 (1425 / 1425_2)
	PollutedMode bool
	AtkBoost     float64

	// 3. 萨卡兹祭坛看护者 (1426)
	SlowStacks    []float64 // 每层剩余持续时间 (初始 1.5s, 每层 -0.15 移速)
	CarryingChild bool

	// 4. 聚焦/棱镜魂灵残迹 (1429 / 1429_2) & 6. 注能/粹影魂灵法骸 (1431 / 1431_2)
	Charges int

	// 4. 激光技能 (Laser)
	LaserCD        float64
	LaserActive    bool
	LaserRem       float64
	LaserDirX      float64
	LaserDirY      float64
	LaserTickAccum float64
	LaserCurBonus  float64
	LaserMaxBonus  float64

	// 6. 环绕法球 (summonFireball)
	FireballCD float64
	Fireballs  []act1MainFireball

	// 7. 特蕾西娅，“演出” (3007)
	LrssiaPhase          int // 1 or 2
	LrssiaP1Elapsed      float64
	LrssiaP2Elapsed      float64
	LrssiaAOEDone        bool
	LrssiaShield1Done    bool
	LrssiaCancelDone     bool
	LrssiaShield2Started bool
	LrssiaShield2Waves   int
	LrssiaShield2Timer   float64
	DustOrbs             []act1MainDustOrb

	// 8. 演出阿米娅 (3008)
	AmiyaElapsed     float64
	AmiyaHealDone    bool
	AmiyaSlowRatio   float64 // negative, e.g. -1.0 / -0.95 / -0.80
	AmiyaSlowRem     float64
	CaptureActive    bool
	CaptureElapsed   float64
	CaptureTickAccum float64
	CaptureWinRem    float64
	CaptureFinished  bool
}

type act1MainMobsCtxState struct {
	Enemies        map[*enemy]*act1MainMobState
	PollutedCells  map[[2]int]bool // 本地污染格集合（与 act1MainCtxState.PollutedCells 协同）
	StormTickAccum float64         // 1.0s 活性源石风暴伤害结算周期
	OrigTickAccum  float64         // 0.5s 奇美拉污染光环伤害结算周期
}

func ensureAct1MainMobsCtx(ctx *simCtx) *act1MainMobsCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[act1MainMobsCtxState](ctx, act1MainMobsID); ok && cs != nil {
		return cs
	}
	cs := &act1MainMobsCtxState{
		Enemies:       map[*enemy]*act1MainMobState{},
		PollutedCells: map[[2]int]bool{},
	}
	setCtxActState(ctx, act1MainMobsID, cs)
	return cs
}

func getOrInitAct1MainMobState(cs *act1MainMobsCtxState, e *enemy) *act1MainMobState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &act1MainMobState{}
	id := e.spec.EnemyID
	switch {
	case isAct1MainMobLrmm(id):
		st.StormRadius = 0.8
		st.StormTargetRadius = 0.8
		isLv1 := e.spec.Level > 0
		if !isLv1 && e.sim != nil {
			if mainCS, ok := getCtxActState[act1MainCtxState](e.sim, act1MainID); ok && mainCS != nil && mainCS.IsHard {
				isLv1 = true
			}
		}
		if isLv1 {
			st.StormBaseDmg = 100.0
			st.StormDmgStep = 30.0
			st.StormMaxDmg = 400.0
		} else {
			st.StormBaseDmg = 50.0
			st.StormDmgStep = 25.0
			st.StormMaxDmg = 200.0
		}
	case isAct1MainMobLrssia(id):
		st.LrssiaPhase = 1
	}
	cs.Enemies[e] = st
	return st
}

// act1MainMobStormDPS 返回活性源石风暴当前的每秒真实环境伤害。
func act1MainMobStormDPS(st *act1MainMobState) float64 {
	if st == nil {
		return 0
	}
	return math.Min(st.StormMaxDmg, st.StormBaseDmg+st.StormDmgStep*float64(st.StormStacks))
}

// act1MainMobIsPollutedCell 判断地块是否处于源石污染区（同时检查主钩子与本模块）。
func act1MainMobIsPollutedCell(ctx *simCtx, cs *act1MainMobsCtxState, cell [2]int) bool {
	if cs != nil && cs.PollutedCells[cell] {
		return true
	}
	if ctx != nil {
		if mainCS, ok := getCtxActState[act1MainCtxState](ctx, act1MainID); ok && mainCS != nil && mainCS.PollutedCells[cell] {
			return true
		}
	}
	return false
}

// act1MainMobClearPollutedInRadius 清除半径内源石污染格并返回清除数量。
func act1MainMobClearPollutedInRadius(ctx *simCtx, cs *act1MainMobsCtxState, pos [2]float64, radius float64) int {
	cleared := 0
	seen := map[[2]int]bool{}
	clearMap := func(m map[[2]int]bool) {
		if len(m) == 0 {
			return
		}
		var toDel [][2]int
		for c := range m {
			if math.Hypot(float64(c[0])-pos[0], float64(c[1])-pos[1]) <= radius+1e-9 {
				toDel = append(toDel, c)
			}
		}
		for _, c := range toDel {
			delete(m, c)
			if !seen[c] {
				seen[c] = true
				cleared++
			}
		}
	}
	if cs != nil {
		clearMap(cs.PollutedCells)
	}
	if ctx != nil {
		if mainCS, ok := getCtxActState[act1MainCtxState](ctx, act1MainID); ok && mainCS != nil {
			clearMap(mainCS.PollutedCells)
		}
	}
	return cleared
}

// act1MainMobFindLatestBeacon 返回场上最晚登场的存活信标 (enemy_1421_lrchld)。
func act1MainMobFindLatestBeacon(ctx *simCtx) *enemy {
	if ctx == nil || ctx.enemies == nil {
		return nil
	}
	var latest *enemy
	for _, cand := range *ctx.enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if cand.spec.EnemyID == act1MainMobLrchld {
			latest = cand
		}
	}
	return latest
}

// act1MainMobSpawnBeacon 在指定地块中心召唤一个信标 (enemy_1421_lrchld)。
func act1MainMobSpawnBeacon(ctx *simCtx, pos [2]float64) *enemy {
	if ctx == nil || ctx.enemies == nil {
		return nil
	}
	cellPos := [2]float64{math.Round(pos[0]), math.Round(pos[1])}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name:            "信标",
		EnemyID:         act1MainMobLrchld,
		HP:              25000,
		ATK:             900,
		DEF:             300,
		RES:             20,
		MoveSpeed:       0,
		Interval:        3.0,
		DamageType:      "PHYSICAL",
		Weight:          2,
		LifeCost:        0,
		NotCountInTotal: true,
		Unblockable:     true,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{cellPos, cellPos}, Length: 0}},
	}
	ne := newEnemy(sp, idx, cellPos, ctx)
	ne.invincible = true
	*ctx.enemies = append(*ctx.enemies, ne)
	return ne
}

// act1MainMobAbsorbSouls 吸收半径 0.25 内的魂灵涡流 (enemy_1428_lrsoul)，最多充能至 3 层。
func act1MainMobAbsorbSouls(ctx *simCtx, e *enemy, st *act1MainMobState) {
	if ctx == nil || ctx.enemies == nil || e == nil || st == nil || st.Charges >= 3 {
		return
	}
	for _, cand := range *ctx.enemies {
		if st.Charges >= 3 {
			break
		}
		if cand == nil || cand == e || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if cand.spec.EnemyID != act1MainMobLrsoul {
			continue
		}
		if math.Hypot(cand.position[0]-e.position[0], cand.position[1]-e.position[1]) <= 0.25+1e-9 {
			st.Charges++
			cand.hp = 0
			cand.offMap = true
		}
	}
}

func act1MainMobApplyMagicOp(op *operator, raw float64) float64 {
	if op == nil || !op.alive() || raw <= 0 {
		return 0
	}
	dmg := resolveDamage(raw, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
	if dmg <= 0 {
		return 0
	}
	return op.takeWithMeta(dmg, "MAGIC", nil, 0)
}

func act1MainMobSpawnShield1(e *enemy, st *act1MainMobState) {
	if e == nil || st == nil {
		return
	}
	rings := []struct {
		ring   int
		radius float64
		life   float64
	}{
		{1, 1.0, 13.4},
		{2, 2.0, 12.8},
		{3, 3.0, 12.2},
		{4, 4.0, 11.5},
	}
	angSpd := 80.0 * math.Pi / 180.0
	for _, r := range rings {
		for k := 0; k < 5; k++ {
			ang := float64(k) * (2.0 * math.Pi / 5.0)
			st.DustOrbs = append(st.DustOrbs, act1MainDustOrb{
				Ring:         r.ring,
				Radius:       r.radius,
				Angle:        ang,
				AngularSpd:   angSpd,
				Remaining:    r.life,
				SlowRatio:    -0.80,
				SlowDuration: 0.5,
				HitCD:        map[*operator]float64{},
			})
		}
	}
}

func act1MainMobSpawnShield2Wave(e *enemy, st *act1MainMobState, waveIdx int) {
	if e == nil || st == nil {
		return
	}
	ang := float64(waveIdx) * (2.0 * math.Pi / 16.0)
	px := e.position[0] + 5.0*math.Cos(ang)
	py := e.position[1] + 5.0*math.Sin(ang)
	st.DustOrbs = append(st.DustOrbs, act1MainDustOrb{
		Ring:         5,
		Radius:       5.0,
		Angle:        ang,
		AngularSpd:   60.0 * math.Pi / 180.0,
		Remaining:    15.0,
		SlowRatio:    -0.95,
		SlowDuration: 1.0,
		Homing:       true,
		HomingDelay:  0.5,
		Pos:          [2]float64{px, py},
		HasPos:       true,
		HitCD:        map[*operator]float64{},
	})
}

type act1MainMobsBattleHook struct{}

func (act1MainMobsBattleHook) ActivityID() string { return act1MainMobsID }

func (act1MainMobsBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureAct1MainMobsCtx(ctx)
}

func (act1MainMobsBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return
	}
	cs := ensureAct1MainMobsCtx(e.sim)
	getOrInitAct1MainMobState(cs, e)
	switch {
	case isAct1MainMobLrmm(e.spec.EnemyID):
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.Legs = nil // 移动完全由 CustomEnemyMove 追踪信标接管
	case e.spec.EnemyID == act1MainMobLrchld:
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.MoveSpeed = 0
		e.spec.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{e.position}}}
	case isAct1MainMobLrthef(e.spec.EnemyID):
		e.spec.Unblockable = true
	case isAct1MainMobLrrook(e.spec.EnemyID):
		e.spec.IsFlying = true
	case isAct1MainMobLramiy(e.spec.EnemyID):
		e.spec.IsFlying = true
		e.spec.Unblockable = true
		e.spec.TauntLevel = -1
	}
}

func (act1MainMobsBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return false
	}
	cs := ensureAct1MainMobsCtx(e.sim)
	st := getOrInitAct1MainMobState(cs, e)

	switch {
	case isAct1MainMobLrmm(e.spec.EnemyID):
		beacon := act1MainMobFindLatestBeacon(e.sim)
		if beacon == nil {
			return false
		}
		spd := e.spec.MoveSpeed
		if spd <= 0 {
			spd = 0.4
		}
		dx := beacon.position[0] - e.position[0]
		dy := beacon.position[1] - e.position[1]
		dist := math.Hypot(dx, dy)
		step := spd * dt
		if dist <= step || dist <= 1e-9 {
			e.position = beacon.position
		} else {
			e.position[0] += (dx / dist) * step
			e.position[1] += (dy / dist) * step
		}
		return true

	case e.spec.EnemyID == act1MainMobLrchld:
		return true

	case isAct1MainMobLrwzrd(e.spec.EnemyID):
		// 发射激光期间原地停止移动
		return st.LaserActive

	case isAct1MainMobLrssia(e.spec.EnemyID):
		// 自缚
		return true
	}
	return false
}

func (act1MainMobsBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return 1.0
	}
	cs := ensureAct1MainMobsCtx(e.sim)
	st := getOrInitAct1MainMobState(cs, e)

	switch {
	case isAct1MainMobLrthef(e.spec.EnemyID):
		if len(st.SlowStacks) == 0 {
			return 1.0
		}
		base := e.spec.MoveSpeed
		if base <= 0 {
			base = 1.3
		}
		eff := base - 0.15*float64(len(st.SlowStacks))
		if eff < 0 {
			eff = 0
		}
		return eff / base

	case isAct1MainMobLrssia(e.spec.EnemyID):
		return 0.0

	case isAct1MainMobLramiy(e.spec.EnemyID):
		if st.CaptureActive || st.CaptureWinRem > 0 {
			return 0.0
		}
		if st.AmiyaSlowRem > 0 {
			mul := 1.0 + st.AmiyaSlowRatio
			if mul < 0 {
				mul = 0
			}
			return mul
		}
	}
	return 1.0
}

func (act1MainMobsBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || e.sim == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return 0, 0, 0, 0
	}
	cs := ensureAct1MainMobsCtx(e.sim)
	st := getOrInitAct1MainMobState(cs, e)

	switch {
	case isAct1MainMobLrcmra(e.spec.EnemyID):
		if st.PollutedMode && st.AtkBoost != 0 {
			atkDelta += st.AtkBoost
		}
	case isAct1MainMobLrwzrd(e.spec.EnemyID):
		if st.LaserActive && st.LaserCurBonus > 0 {
			atkDelta += e.spec.ATK * st.LaserCurBonus
		}
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (act1MainMobsBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return true
	}
	switch {
	case isAct1MainMobLrmm(e.spec.EnemyID),
		isAct1MainMobLrthef(e.spec.EnemyID),
		isAct1MainMobLrrook(e.spec.EnemyID),
		isAct1MainMobLrssia(e.spec.EnemyID),
		isAct1MainMobLramiy(e.spec.EnemyID),
		e.spec.EnemyID == act1MainMobLrchld:
		return false
	case isAct1MainMobLrwzrd(e.spec.EnemyID):
		if e.sim != nil {
			cs := ensureAct1MainMobsCtx(e.sim)
			if st := getOrInitAct1MainMobState(cs, e); st.LaserActive {
				return false
			}
		}
	}
	return true
}

func (act1MainMobsBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return false
	}
	switch {
	case isAct1MainMobLrmm(e.spec.EnemyID),
		isAct1MainMobLrthef(e.spec.EnemyID),
		isAct1MainMobLrrook(e.spec.EnemyID),
		isAct1MainMobLrssia(e.spec.EnemyID),
		isAct1MainMobLramiy(e.spec.EnemyID),
		e.spec.EnemyID == act1MainMobLrchld:
		return true
	case isAct1MainMobLrwzrd(e.spec.EnemyID):
		if e.sim != nil {
			cs := ensureAct1MainMobsCtx(e.sim)
			if st := getOrInitAct1MainMobState(cs, e); st.LaserActive {
				return true
			}
		}
	}
	return false
}

func (act1MainMobsBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	// 1. 活性源石风暴无敌
	if isAct1MainMobLrmm(e.spec.EnemyID) {
		return 0
	}
	// 8. 演出阿米娅受到我方单位的伤害降低至 0
	if isAct1MainMobLramiy(e.spec.EnemyID) && src != nil {
		return 0
	}
	// 5. 愧悔/殉亡魂灵圣杯：半径 1.7 内未受其他圣杯影响的地面敌方单位伤害降至 5%，95% 由圣杯以真实伤害承担
	if e.sim != nil && e.sim.enemies != nil && !e.spec.IsFlying && !isAct1MainMobLrrook(e.spec.EnemyID) && dmgType != "EXECUTE" {
		for _, cand := range *e.sim.enemies {
			if cand == nil || cand == e || !cand.alive() || cand.leaked || cand.offMap {
				continue
			}
			if !isAct1MainMobLrrook(cand.spec.EnemyID) {
				continue
			}
			if math.Hypot(cand.position[0]-e.position[0], cand.position[1]-e.position[1]) <= 1.7+1e-9 {
				kept := amount * 0.05
				redirected := amount - kept
				cand.hp -= redirected
				if cand.hp < 0 {
					cand.hp = 0
				}
				return kept
			}
		}
	}
	return amount
}

func (act1MainMobsBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || e.sim == nil || dealt <= 0 {
		return
	}
	// 3. 萨卡兹祭坛看护者：受击时叠加 1 层 1.5s 移速 -0.15（无限叠加、独立计时）
	if isAct1MainMobLrthef(e.spec.EnemyID) {
		cs := ensureAct1MainMobsCtx(e.sim)
		st := getOrInitAct1MainMobState(cs, e)
		st.SlowStacks = append(st.SlowStacks, 1.5)
	}
}

func (act1MainMobsBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil || !isAct1MainMobTarget(e.spec.EnemyID) {
		return
	}
	cs := ensureAct1MainMobsCtx(ctx)
	st := getOrInitAct1MainMobState(cs, e)
	switch {
	case isAct1MainMobLrthef(e.spec.EnemyID):
		if st.CarryingChild {
			st.CarryingChild = false
			act1MainMobSpawnBeacon(ctx, e.position)
		}
	case isAct1MainMobLrmzrd(e.spec.EnemyID):
		st.Fireballs = nil
	case isAct1MainMobLrssia(e.spec.EnemyID):
		st.DustOrbs = nil
	}
}

func (act1MainMobsBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || ctx.enemies == nil || dt <= 0 {
		return
	}
	cs := ensureAct1MainMobsCtx(ctx)

	// 收集存活的风暴与污染奇美拉用于环境光环结算（「同类效果取最高」）
	var storms []*enemy
	var pollutedChimeras []*enemy
	var lrssia *enemy
	var lramiy *enemy

	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if isAct1MainMobLrssia(e.spec.EnemyID) {
			lrssia = e
		} else if isAct1MainMobLramiy(e.spec.EnemyID) {
			lramiy = e
		}
		if !isAct1MainMobTarget(e.spec.EnemyID) {
			continue
		}
		st := getOrInitAct1MainMobState(cs, e)

		switch {
		case isAct1MainMobLrmm(e.spec.EnemyID):
			// 实际影响半径以 0.0083/帧 (30fps = 0.249/s) 趋近目标影响半径
			if st.StormRadius < st.StormTargetRadius {
				st.StormRadius = math.Min(st.StormTargetRadius, st.StormRadius+0.0083*30.0*dt)
			} else if st.StormRadius > st.StormTargetRadius {
				st.StormRadius = math.Max(st.StormTargetRadius, st.StormRadius-0.0083*30.0*dt)
			}
			// 清除影响半径内的源石污染区，每清除 1 块 +1 增幅，目标半径 +0.2（最大 8.0）
			if cleared := act1MainMobClearPollutedInRadius(ctx, cs, e.position, st.StormRadius); cleared > 0 {
				st.StormStacks += cleared
				st.StormTargetRadius = math.Min(8.0, 0.8+0.2*float64(st.StormStacks))
			}
			storms = append(storms, e)

		case isAct1MainMobLrcmra(e.spec.EnemyID):
			if !st.PollutedMode {
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if act1MainMobIsPollutedCell(ctx, cs, ec) {
					st.PollutedMode = true
					e.spec.DamageType = "MAGIC"
				}
			}
			if st.PollutedMode {
				pollutedChimeras = append(pollutedChimeras, e)
			}

		case isAct1MainMobLrthef(e.spec.EnemyID):
			// 衰减独立计时的减速层数
			if len(st.SlowStacks) > 0 {
				kept := st.SlowStacks[:0]
				for _, rem := range st.SlowStacks {
					rem -= dt
					if rem > 0 {
						kept = append(kept, rem)
					}
				}
				st.SlowStacks = kept
			}
			// 未携带信标时拾取半径 0.25 内的信标
			if !st.CarryingChild {
				for _, cand := range *ctx.enemies {
					if cand == nil || cand == e || !cand.alive() || cand.leaked || cand.offMap {
						continue
					}
					if cand.spec.EnemyID != act1MainMobLrchld {
						continue
					}
					if math.Hypot(cand.position[0]-e.position[0], cand.position[1]-e.position[1]) <= 0.25+1e-9 {
						st.CarryingChild = true
						cand.hp = 0
						cand.offMap = true
						break
					}
				}
			}

		case isAct1MainMobLrwzrd(e.spec.EnemyID):
			act1MainMobAbsorbSouls(ctx, e, st)
			if st.LaserCD > 0 {
				st.LaserCD = math.Max(0, st.LaserCD-dt)
			}
			atkScale := 0.4
			atkStep := 0.4
			atkLadder := 0.25
			if e.spec.EnemyID == act1MainMobLrwzrd2 {
				atkScale = 0.5
				atkStep = 2.0
				atkLadder = 0.4
			}
			if !st.LaserActive && st.LaserCD <= 0 && st.Charges > 0 && ctx.ops != nil {
				// 寻找同行或同列我方单位
				var bestOp *operator

				dirX, dirY := 0.0, 0.0
				for _, op := range *ctx.ops {
					if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
						continue
					}
					dx := op.cell[0] - e.position[0]
					dy := op.cell[1] - e.position[1]
					sameRow := math.Abs(dy) <= 0.5
					sameCol := math.Abs(dx) <= 0.5
					if !sameRow && !sameCol {
						continue
					}
					if bestOp == nil || higherEnemyPriority(op, bestOp) {
						bestOp = op
						if sameRow && (!sameCol || math.Abs(dx) >= math.Abs(dy)) {
							if dx >= 0 {
								dirX, dirY = 1, 0
							} else {
								dirX, dirY = -1, 0
							}
						} else {
							if dy >= 0 {
								dirX, dirY = 0, 1
							} else {
								dirX, dirY = 0, -1
							}
						}
					}
				}
				if bestOp != nil {
					consumed := st.Charges
					st.Charges = 0
					st.LaserActive = true
					st.LaserRem = 7.8
					st.LaserCD = 15.0
					st.LaserDirX = dirX
					st.LaserDirY = dirY
					st.LaserCurBonus = 0
					st.LaserMaxBonus = float64(consumed) * atkLadder
					st.LaserTickAccum = 0
				}
			}
			if st.LaserActive {
				st.LaserRem -= dt
				st.LaserCurBonus = math.Min(st.LaserMaxBonus, st.LaserCurBonus+atkStep*dt)
				st.LaserTickAccum += dt
				for st.LaserTickAccum >= 1.0 {
					st.LaserTickAccum -= 1.0
					if ctx.ops != nil {
						raw := e.atk() * atkScale
						for _, op := range *ctx.ops {
							if op == nil || !op.alive() {
								continue
							}
							dx := op.cell[0] - e.position[0]
							dy := op.cell[1] - e.position[1]
							proj := dx*st.LaserDirX + dy*st.LaserDirY
							perp := math.Abs(dx*st.LaserDirY - dy*st.LaserDirX)
							if proj >= -0.325 && perp <= 0.325+1e-9 {
								act1MainMobApplyMagicOp(op, raw)
							}
						}
					}
				}
				if st.LaserRem <= 0 {
					st.LaserActive = false
					st.LaserRem = 0
					st.LaserCurBonus = 0
				}
			}

		case isAct1MainMobLrmzrd(e.spec.EnemyID):
			act1MainMobAbsorbSouls(ctx, e, st)
			if st.FireballCD > 0 {
				st.FireballCD = math.Max(0, st.FireballCD-dt)
			}
			if st.FireballCD <= 0 && st.Charges > 0 && len(st.Fireballs) < 3 {
				st.Charges--
				st.FireballCD = 15.0
				st.Fireballs = append(st.Fireballs, act1MainFireball{Angle: 0})
			}
			if len(st.Fireballs) > 0 {
				atkScale := 1.0
				if e.spec.EnemyID == act1MainMobLrmzrd2 {
					atkScale = 1.2
				}
				ps, _ := resolveEnemyAbilityProjectile(e.spec.EnemyID, "summonFireball", "projectile_enemy_lrmzrd")
				baseAngSpd := 50.0 * math.Pi / 180.0
				var ops []*operator
				if ctx.ops != nil {
					ops = *ctx.ops
				}
				kept := st.Fireballs[:0]
				for _, fb := range st.Fireballs {
					curPos := [2]float64{
						e.position[0] + 0.9*math.Cos(fb.Angle),
						e.position[1] + 0.9*math.Sin(fb.Angle),
					}
					if cleared, ep := logosS3CheckClearedAt(ops, curPos, ps, fb.LastClearEpoch); cleared {
						continue
					} else {
						fb.LastClearEpoch = ep
					}
					angSpd := baseAngSpd * logosS3SpeedScaleAt(ops, curPos, ps)
					fb.Angle = math.Mod(fb.Angle+angSpd*dt, 2.0*math.Pi)
					fx := e.position[0] + 0.9*math.Cos(fb.Angle)
					fy := e.position[1] + 0.9*math.Sin(fb.Angle)
					hit := false
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-fx, op.cell[1]-fy) <= 0.45+1e-9 {
							act1MainMobApplyMagicOp(op, e.atk()*atkScale)
							hit = true
							break
						}
					}
					if !hit {
						kept = append(kept, fb)
					}
				}
				st.Fireballs = kept
			}
		}
	}

	// 检查风暴范围是否把尚未污染的奇美拉转化为污染模式
	if len(storms) > 0 {
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || !isAct1MainMobLrcmra(e.spec.EnemyID) {
				continue
			}
			st := getOrInitAct1MainMobState(cs, e)
			if st.PollutedMode {
				continue
			}
			for _, s := range storms {
				sSt := getOrInitAct1MainMobState(cs, s)
				if math.Hypot(e.position[0]-s.position[0], e.position[1]-s.position[1]) <= sSt.StormRadius+1e-9 {
					st.PollutedMode = true
					e.spec.DamageType = "MAGIC"
					pollutedChimeras = append(pollutedChimeras, e)
					break
				}
			}
		}
	}

	// 结算风暴与污染奇美拉对干员的技力减速 (-80%) 与真实持续环境伤害（同类效果取最高）
	if ctx.ops != nil && (len(storms) > 0 || len(pollutedChimeras) > 0) {
		opStormDPS := map[*operator]float64{}
		opInChimera := map[*operator]bool{}
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			for _, s := range storms {
				sSt := getOrInitAct1MainMobState(cs, s)
				if math.Hypot(op.cell[0]-s.position[0], op.cell[1]-s.position[1]) <= sSt.StormRadius+1e-9 {
					dps := act1MainMobStormDPS(sSt)
					if dps > opStormDPS[op] {
						opStormDPS[op] = dps
					}
				}
			}
			for _, ch := range pollutedChimeras {
				if math.Hypot(op.cell[0]-ch.position[0], op.cell[1]-ch.position[1]) <= 1.2+1e-9 {
					opInChimera[op] = true
					break
				}
			}
			if opStormDPS[op] > 0 || opInChimera[op] {
				if op.spec.Skill != nil && op.spec.Skill.SPType == spAuto && !op.skillActive && op.sp > 0 {
					inc := op.spec.Skill.Increment
					if inc <= 0 {
						inc = 1.0
					}
					op.sp = math.Max(0, op.sp-0.80*inc*dt)
					op.spClock.Reset()
				}
			}
		}

		// 奇美拉光环：每 0.5s 造成 50 真伤（等价 100 DPS；若同时处于 >100 DPS 的风暴中，由风暴结算更高伤害）
		if len(pollutedChimeras) > 0 {
			cs.OrigTickAccum += dt
			for cs.OrigTickAccum >= 0.5 {
				cs.OrigTickAccum -= 0.5
				for op := range opInChimera {
					if !op.alive() {
						continue
					}
					if opStormDPS[op] > 100.0 {
						continue
					}
					op.takeWithMeta(50.0, "TRUE", nil, 0)
				}
			}
		} else {
			cs.OrigTickAccum = 0
		}

		// 活性源石风暴：每 1.0s 造成 min(maxDmg, base+step*stacks) 真伤（若同时处于奇美拉光环且风暴 DPS <= 100，由奇美拉结算更高伤害）
		if len(storms) > 0 {
			cs.StormTickAccum += dt
			for cs.StormTickAccum >= 1.0 {
				cs.StormTickAccum -= 1.0
				for op, dps := range opStormDPS {
					if !op.alive() || dps <= 0 {
						continue
					}
					if opInChimera[op] && dps <= 100.0 {
						continue
					}
					op.takeWithMeta(dps, "TRUE", nil, 0)
				}
			}
		} else {
			cs.StormTickAccum = 0
		}
	}

	// 先衰减演出阿米娅已有减速时长，再结算特蕾西娅本帧施加的新减速
	if lramiy != nil {
		aSt := getOrInitAct1MainMobState(cs, lramiy)
		if aSt.AmiyaSlowRem > 0 {
			aSt.AmiyaSlowRem = math.Max(0, aSt.AmiyaSlowRem-dt)
			if aSt.AmiyaSlowRem == 0 {
				aSt.AmiyaSlowRatio = 0
			}
		}
	}

	// 7. 特蕾西娅，“演出” (enemy_3007_lrssia) 演出脚本推进
	if lrssia != nil {
		st := getOrInitAct1MainMobState(cs, lrssia)
		if st.LrssiaPhase == 1 {
			st.LrssiaP1Elapsed += dt
			if st.LrssiaP1Elapsed >= 5.0 {
				st.LrssiaPhase = 2
				st.LrssiaP2Elapsed = 0
			}
		} else if st.LrssiaPhase == 2 {
			st.LrssiaP2Elapsed += dt
			// P2 5s: 全屏 AOE (1000 TRUE + 推开演出阿米娅 + 1.5s 移速 -100%) + summonShield (4 环永恒尘埃)
			if !st.LrssiaAOEDone && st.LrssiaP2Elapsed >= 5.0 {
				st.LrssiaAOEDone = true
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						op.takeWithMeta(1000.0, "TRUE", nil, 0)
					}
				}
				if lramiy != nil && lramiy.alive() {
					aSt := getOrInitAct1MainMobState(cs, lramiy)
					aSt.AmiyaSlowRatio = -1.0
					aSt.AmiyaSlowRem = 1.5
					dx := lramiy.position[0] - lrssia.position[0]
					dy := lramiy.position[1] - lrssia.position[1]
					dist := math.Hypot(dx, dy)
					if dist <= 1e-9 {
						dx, dy, dist = 1, 0, 1
					}
					// force=5 极大力推开
					lramiy.position[0] += (dx / dist) * 2.5
					lramiy.position[1] += (dy / dist) * 2.5
				}
			}
			if !st.LrssiaShield1Done && st.LrssiaP2Elapsed >= 5.0 {
				st.LrssiaShield1Done = true
				act1MainMobSpawnShield1(lrssia, st)
			}
			// P2 17.5s: cancelShield 清除所有永恒尘埃
			if !st.LrssiaCancelDone && st.LrssiaP2Elapsed >= 17.5 {
				st.LrssiaCancelDone = true
				st.DustOrbs = nil
			}
			// P2 20.0s: summonShield_2 召唤 16 次追踪演出阿米娅的尘埃
			if !st.LrssiaShield2Started && st.LrssiaP2Elapsed >= 20.0 {
				st.LrssiaShield2Started = true
				st.LrssiaShield2Timer = 0
			}
			if st.LrssiaShield2Started && st.LrssiaShield2Waves < 16 {
				st.LrssiaShield2Timer -= dt
				for st.LrssiaShield2Timer <= 0 && st.LrssiaShield2Waves < 16 {
					act1MainMobSpawnShield2Wave(lrssia, st, st.LrssiaShield2Waves)
					st.LrssiaShield2Waves++
					st.LrssiaShield2Timer += 0.5
				}
			}

			// 推进所有永恒尘埃轨道、追踪与碰撞
			if len(st.DustOrbs) > 0 {
				kept := st.DustOrbs[:0]
				for i := range st.DustOrbs {
					orb := st.DustOrbs[i]
					orb.Remaining -= dt
					if orb.Remaining <= 0 {
						continue
					}
					var ox, oy float64
					if orb.Homing {
						if orb.HomingDelay > 0 {
							orb.HomingDelay -= dt
							orb.Angle = math.Mod(orb.Angle+orb.AngularSpd*dt, 2.0*math.Pi)
							ox = lrssia.position[0] + orb.Radius*math.Cos(orb.Angle)
							oy = lrssia.position[1] + orb.Radius*math.Sin(orb.Angle)
							orb.Pos = [2]float64{ox, oy}
							orb.HasPos = true
						} else if lramiy != nil && lramiy.alive() {
							dx := lramiy.position[0] - orb.Pos[0]
							dy := lramiy.position[1] - orb.Pos[1]
							dist := math.Hypot(dx, dy)
							step := 2.0 * dt
							if dist <= step || dist <= 1e-9 {
								orb.Pos = lramiy.position
							} else {
								orb.Pos[0] += (dx / dist) * step
								orb.Pos[1] += (dy / dist) * step
							}
							ox, oy = orb.Pos[0], orb.Pos[1]
						} else {
							ox, oy = orb.Pos[0], orb.Pos[1]
						}
					} else {
						orb.Angle = math.Mod(orb.Angle+orb.AngularSpd*dt, 2.0*math.Pi)
						ox = lrssia.position[0] + orb.Radius*math.Cos(orb.Angle)
						oy = lrssia.position[1] + orb.Radius*math.Sin(orb.Angle)
					}

					// 碰撞我方干员
					if ctx.ops != nil {
						for _, op := range *ctx.ops {
							if op == nil || !op.alive() {
								continue
							}
							if cd, okCD := orb.HitCD[op]; okCD && t < cd {
								continue
							}
							if math.Hypot(op.cell[0]-ox, op.cell[1]-oy) <= 0.35+1e-9 {
								act1MainMobApplyMagicOp(op, lrssia.atk())
								orb.HitCD[op] = t + 1.0
							}
						}
					}
					// 碰撞演出阿米娅
					if lramiy != nil && lramiy.alive() && t >= orb.HitAmiyaCD {
						if math.Hypot(lramiy.position[0]-ox, lramiy.position[1]-oy) <= 0.35+1e-9 {
							dmg := resolveDamage(lrssia.atk(), "MAGIC", 1.0, lramiy.def(), lramiy.res(), 0)
							lramiy.hp = math.Max(1.0, lramiy.hp-dmg)
							aSt := getOrInitAct1MainMobState(cs, lramiy)
							if orb.SlowRatio <= aSt.AmiyaSlowRatio || aSt.AmiyaSlowRem <= 0 {
								aSt.AmiyaSlowRatio = orb.SlowRatio
							}
							if orb.SlowDuration > aSt.AmiyaSlowRem {
								aSt.AmiyaSlowRem = orb.SlowDuration
							}
							orb.HitAmiyaCD = t + 1.0
							if orb.Homing {
								continue // 追踪尘埃命中后消散
							}
						}
					}
					kept = append(kept, orb)
				}
				st.DustOrbs = kept
			}
		}
	}

	// 8. 演出阿米娅 (enemy_3008_lramiy) 脚本推进
	if lramiy != nil {
		aSt := getOrInitAct1MainMobState(cs, lramiy)
		aSt.AmiyaElapsed += dt

		// 技能 0「咒愈」(Heal, init=13s)：对特蕾西娅发动 1 次攻击，随后恢复自身与 1 名我方单位 500 生命
		if !aSt.AmiyaHealDone && aSt.AmiyaElapsed >= 13.0 {
			aSt.AmiyaHealDone = true
			if lrssia != nil && lrssia.alive() {
				dmg := resolveDamage(lramiy.atk(), "MAGIC", 1.0, lrssia.def(), lrssia.res(), 0)
				lrssia.hp = math.Max(0, lrssia.hp-dmg)
			}
			lramiy.hp = math.Min(lramiy.spec.HP, lramiy.hp+500.0)
			if ctx.ops != nil {
				var targetOp *operator
				bestRatio := 2.0
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					r := op.hp / math.Max(1.0, op.maxHP())
					if r < bestRatio {
						bestRatio = r
						targetOp = op
					}
				}
				if targetOp != nil {
					targetOp.heal(500.0)
				}
			}
		}

		// 技能 1「捕获特蕾西娅」(CaptureLrssia, r=1.2)：10s 持续施法每秒 1000 真实伤害，结束后 3s 战斗结束
		if !aSt.CaptureFinished {
			if !aSt.CaptureActive && aSt.CaptureWinRem <= 0 && lrssia != nil && lrssia.alive() {
				if math.Hypot(lramiy.position[0]-lrssia.position[0], lramiy.position[1]-lrssia.position[1]) <= 1.2+1e-9 {
					aSt.CaptureActive = true
					aSt.CaptureElapsed = 0
					aSt.CaptureTickAccum = 0
				}
			}
			if aSt.CaptureActive {
				aSt.CaptureElapsed += dt
				aSt.CaptureTickAccum += dt
				for aSt.CaptureTickAccum >= 1.0 {
					aSt.CaptureTickAccum -= 1.0
					if lrssia != nil && lrssia.alive() {
						ctx.DamageEnemyTrue(lrssia, 1000.0, t)
					}
				}
				if aSt.CaptureElapsed >= 10.0 {
					aSt.CaptureActive = false
					aSt.CaptureWinRem = 3.0
				}
			} else if aSt.CaptureWinRem > 0 {
				aSt.CaptureWinRem -= dt
				if aSt.CaptureWinRem <= 0 {
					aSt.CaptureWinRem = 0
					aSt.CaptureFinished = true
					if lrssia != nil && lrssia.alive() {
						lrssia.hp = 0
					}
					lramiy.hp = 0
				}
			}
		}
	}
}
