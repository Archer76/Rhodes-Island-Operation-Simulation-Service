package main

import (
	"math"
	"strings"
)

// enemy_victoria_ch13.go 实现主线第 13 章（恶兆湍流 / The Whirlpool That Is Passion）
// 全部 16 名未处理敌人（10 个家族）及其与血珀/唤血祭坛联动的精确机制运行时（零近似、完全确定性）：
//   1. enemy_1360_dfello           (新生血裔)
//      — 平时近战造成法术伤害；攻击倍率提升至 100% + 20% × 目标当前阻挡的敌人数量（与通用 vampire.heal_scale=2.2 兼容）；
//        攻击范围内存在反巫术变位炸弹主体时可对其远程物理攻击（令炸弹 -1 SP）；死亡时召唤 1 个血珀 (enemy_1367_dseed)。
//   2. enemy_1361_dthrow / _2      (萨卡兹子裔轰击者 / 毁击者)
//      — 远程发射高爆弹，4s 后引爆，对半径 1.1 内我方单位造成 100% ATK 物理伤害（范围内若有反巫术变位炸弹主体则使其 -1 SP）；
//        死亡 1s 后在自身位置召唤 1 只大君之触 / 仁慈之触 (enemy_1220_dzoms / _2)。
//   3. enemy_1362_dfat / _2        (萨卡兹子裔责罚者 / 惩戒者)
//      — 攻击回复技能「责罚」(StunAttack, spCost=3)：对自身半径 1.0 内所有我方单位造成 4s 晕眩与 100% ATK 物理伤害；
//        死亡后立即在自身位置召唤 1 只大君之赐 / 慷慨之赐 (enemy_1221_dzomg / _2)。
//   4. enemy_1363_spnshd / _2      (萨卡兹骸骨卫士 / 卫士长)
//      — 受我方单位伤害后令伤害来源在 5s 内攻击速度 -40（重复时不叠加、不重置持续时间）；
//        令自身半径 1.0 内的反巫术变位炸弹获得束缚（停止移动）；死亡后召唤 2 个血珀。
//   5. enemy_1364_spnaxe / _2      (萨卡兹骸骨鞭笞者 / 拷打者)
//      — 被阻挡时造成 100% ATK 物理伤害，未被阻挡时造成 50% ATK 物理伤害；
//        半径 1.0 内我方或敌方单位（排除召唤物/血珀/炸弹副体）退场时回复 15% 最大生命值并永久获得 +10% 攻击力（上限 15 层）；
//        死亡后召唤 2 个血珀。
//   6. enemy_1365_spnwiz / _2      (萨卡兹骸骨漂泊术师 / 术师长)
//      — 术师形态在唤血祭坛存在时被击倒 -> 2s 重生满血进入漂流形态（无敌、自缚、不可阻挡、不攻击）；
//        若场上已无唤血祭坛则漂流形态立刻退场；接触唤血祭坛脉冲波后主动重生回归术师形态。
//   7. enemy_1366_dcolle / _2      (萨卡兹敛血行者 / 萃血行者)
//      — 无法被阻挡、不普攻；自动吸收半径 0.5 内的血珀（上限 5 个）；
//        受唤血祭坛脉冲波影响时按储存数触发对应次数的祭坛召唤（生成新生血裔）并清空储存；
//        被击倒时按当前储存数掉落对应数量的血珀。
//   8. enemy_1368_spilot           (指挥官厄尔苏拉)
//      — 技能「凝髓隙环」(Charge, init=10s, cd=20s, 持续施法 10s，可被沉默打断)：
//        存在未升级唤血祭坛时，施法期间令自身半径 1.7 内我方单位攻速 -80，施法完成时令最近未升级祭坛升级；
//        被击倒时随机标记一座活跃唤血祭坛，20s 后按祭坛预设路径重新召唤；若标记祭坛被毁则转移至另一座活跃祭坛并重置 20s。
//   9. enemy_1369_bmbcar1          (反巫术变位炸弹 - 主体)
//      — 中立单位、不可阻挡、不普攻；登场时绑定/召唤 1 个副体 (enemy_1370_bmbcar2)，退场时强制击杀副体；
//        SP 上限 10，移速按 (SP × 10)% 缩放，SP=0 时自缚；受伤害时 -1 SP；
//        副体 3s 以上未受击每秒 -1 SP，6s 以上未受击每秒 -2 SP；
//        抵达祭坛半径 1.0 内或杜卡雷 P2 半径 0.5 内触发「爆炸」(1000% ATK 真实伤害, r=1.7, 摧毁祭坛并退场)。
//  10. enemy_1370_bmbcar2          (反巫术变位炸弹 - 副体)
//      — 不死、不可阻挡、不攻击、元素免疫、强制跟随主体移动；
//        受到我方攻击伤害时取消该伤害并使主体 +1 SP（重置未受击计时）；独立存在时亦支持抵达祭坛/杜卡雷 P2 触发「爆炸」。

const victoriaCh13ID = "victoria_ch13"

const (
	// 主线第 13 章 16 名目标敌人 ID
	victoriaCh13Dfello  = "enemy_1360_dfello"
	victoriaCh13Dthrow  = "enemy_1361_dthrow"
	victoriaCh13Dthrow2 = "enemy_1361_dthrow_2"
	victoriaCh13Dfat    = "enemy_1362_dfat"
	victoriaCh13Dfat2   = "enemy_1362_dfat_2"
	victoriaCh13Spnshd  = "enemy_1363_spnshd"
	victoriaCh13Spnshd2 = "enemy_1363_spnshd_2"
	victoriaCh13Spnaxe  = "enemy_1364_spnaxe"
	victoriaCh13Spnaxe2 = "enemy_1364_spnaxe_2"
	victoriaCh13Spnwiz  = "enemy_1365_spnwiz"
	victoriaCh13Spnwiz2 = "enemy_1365_spnwiz_2"
	victoriaCh13Dcolle  = "enemy_1366_dcolle"
	victoriaCh13Dcolle2 = "enemy_1366_dcolle_2"
	victoriaCh13Spilot  = "enemy_1368_spilot"
	victoriaCh13Bmbcar1 = "enemy_1369_bmbcar1"
	victoriaCh13Bmbcar2 = "enemy_1370_bmbcar2"

	// 关联召唤物 ID
	victoriaCh13Dseed  = "enemy_1367_dseed"
	victoriaCh13Dzoms  = "enemy_1220_dzoms"
	victoriaCh13Dzoms2 = "enemy_1220_dzoms_2"
	victoriaCh13Dzomg  = "enemy_1221_dzomg"
	victoriaCh13Dzomg2 = "enemy_1221_dzomg_2"
)

func init() {
	registerActivityBattleHook(victoriaCh13BattleHook{})
}

func isVictoriaCh13Dfello(id string) bool {
	return id == victoriaCh13Dfello
}

func isVictoriaCh13Dthrow(id string) bool {
	return id == victoriaCh13Dthrow || id == victoriaCh13Dthrow2
}

func isVictoriaCh13Dfat(id string) bool {
	return id == victoriaCh13Dfat || id == victoriaCh13Dfat2
}

func isVictoriaCh13Spnshd(id string) bool {
	return id == victoriaCh13Spnshd || id == victoriaCh13Spnshd2
}

func isVictoriaCh13Spnaxe(id string) bool {
	return id == victoriaCh13Spnaxe || id == victoriaCh13Spnaxe2
}

func isVictoriaCh13Spnwiz(id string) bool {
	return id == victoriaCh13Spnwiz || id == victoriaCh13Spnwiz2
}

func isVictoriaCh13Dcolle(id string) bool {
	return id == victoriaCh13Dcolle || id == victoriaCh13Dcolle2
}

func isVictoriaCh13Spilot(id string) bool {
	return id == victoriaCh13Spilot
}

func isVictoriaCh13Bmbcar1(id string) bool {
	return strings.HasPrefix(id, "enemy_1369_bmbcar")
}

func isVictoriaCh13Bmbcar2(id string) bool {
	return id == victoriaCh13Bmbcar2
}

func isVictoriaCh13Dseed(id string) bool {
	return id == victoriaCh13Dseed
}

type spnwizPhase int

const (
	spnwizCaster spnwizPhase = iota
	spnwizReborning
	spnwizDrifting
)

type victoriaCh13Altar struct {
	Cell       [2]int
	Alive      bool
	Upgraded   bool
	PulseTimer float64
}

type victoriaCh13PendingBomb struct {
	Pos    [2]float64
	Timer  float64
	Radius float64
	RawATK float64
	Source string
}

type victoriaCh13PendingSpawn struct {
	Due     float64
	Delay   float64
	EnemyID string
	Parent  *enemy
	Pos     [2]float64
}

type victoriaCh13OpEffect struct {
	// 萨卡兹骸骨卫士/卫士长受击反制：5s 内 -40 ASPD（不叠加、不重置）
	SpnshdSlowRem float64
	// 指挥官厄尔苏拉凝髓隙环施法期：r=1.7 内 -80 ASPD
	SpilotSlowRem float64
}

type victoriaCh13EnemyState struct {
	// 1. 新生血裔 (1360) 攻击炸弹计时
	DfelloBmbAtkCD float64

	// 3. 萨卡兹子裔责罚者 / 惩戒者 (1362)
	StunSP int

	// 5. 萨卡兹骸骨鞭笞者 / 拷打者 (1364)
	SpnaxeStacks int

	// 6. 萨卡兹骸骨漂泊术师 / 术师长 (1365)
	SpnwizPhase spnwizPhase
	SpnwizTimer float64

	// 7. 萨卡兹敛血行者 / 萃血行者 (1366)
	CollectedSeeds int

	// 8. 指挥官厄尔苏拉 (1368)
	SpilotChargeCD     float64
	SpilotCharging     bool
	SpilotChargeRem    float64
	SpilotChargeTarget *victoriaCh13Altar
	SpilotReborning    bool
	SpilotRebornRem    float64
	SpilotRebornAltar  *victoriaCh13Altar

	// 9-10. 反巫术变位炸弹主体 (1369) & 副体 (1370)
	BmbSP                        float64
	BmbNoHitTime                 float64
	BmbSub                       *enemy
	BmbMain                      *enemy
	BmbExploded                  bool
	Payload                      *victoriaOutsetState
	BmbSpeedSP, BmbSampleElapsed float64
}

type victoriaCh13CtxState struct {
	AltarRNG      *probRNG
	Enemies       map[*enemy]*victoriaCh13EnemyState
	OpEffects     map[*operator]*victoriaCh13OpEffect
	Altars        []*victoriaCh13Altar
	PendingBombs  []victoriaCh13PendingBomb
	PendingSpawns []victoriaCh13PendingSpawn
	AltarPulses   int
}

func ensureVictoriaCh13Ctx(ctx *simCtx) *victoriaCh13CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[victoriaCh13CtxState](ctx, victoriaCh13ID); ok && cs != nil {
		victoriaCh13SyncMainAltars(ctx, cs)
		return cs
	}
	cs := &victoriaCh13CtxState{
		Enemies:   map[*enemy]*victoriaCh13EnemyState{},
		OpEffects: map[*operator]*victoriaCh13OpEffect{},
	}
	setCtxActState(ctx, victoriaCh13ID, cs)
	victoriaCh13SyncMainAltars(ctx, cs)
	return cs
}

// victoriaCh13SyncMainAltars 将 main_victoria 预置的唤血祭坛同步到 Ch.13 视图中，保证双向状态一致。
func victoriaCh13SyncMainAltars(ctx *simCtx, cs *victoriaCh13CtxState) {
	if ctx == nil || cs == nil {
		return
	}
	csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || csVic == nil || len(csVic.Altars) == 0 {
		return
	}
	for _, va := range csVic.Altars {
		if va == nil {
			continue
		}
		var found *victoriaCh13Altar
		for _, ca := range cs.Altars {
			if ca.Cell == va.Cell {
				found = ca
				break
			}
		}
		if found == nil {
			cs.Altars = append(cs.Altars, &victoriaCh13Altar{
				Cell:       va.Cell,
				Alive:      va.Alive,
				PulseTimer: va.PulseTimer,
			})
		} else if !va.Alive {
			found.Alive = false
		}
	}
}

func victoriaCh13AddAltar(ctx *simCtx, cell [2]int) *victoriaCh13Altar {
	cs := ensureVictoriaCh13Ctx(ctx)
	if cs == nil {
		return nil
	}
	a := &victoriaCh13Altar{
		Cell:       cell,
		Alive:      true,
		PulseTimer: 20.0,
	}
	cs.Altars = append(cs.Altars, a)
	return a
}

func victoriaCh13DestroyAltar(ctx *simCtx, a *victoriaCh13Altar) {
	if a == nil || !a.Alive {
		return
	}
	a.Alive = false
	if ctx != nil {
		if csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && csVic != nil {
			for _, va := range csVic.Altars {
				if va != nil && va.Cell == a.Cell {
					va.Alive = false
				}
			}
		}
	}
}

func victoriaCh13HasAliveAltar(cs *victoriaCh13CtxState) bool {
	if cs == nil {
		return false
	}
	for _, a := range cs.Altars {
		if a != nil && a.Alive {
			return true
		}
	}
	return false
}

func (cs *victoriaCh13CtxState) randomAltar(ctx *simCtx) *victoriaCh13Altar {
	var candidates []*victoriaCh13Altar
	for _, a := range cs.Altars {
		if a != nil && a.Alive {
			candidates = append(candidates, a)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	// Seeds live on OperatorSpec in this wire format. Keep the chapter
	// stream independent so altar selection never advances operator RNG.
	if cs.AltarRNG == nil {
		seed := defaultProbRNGSeed
		if ctx.spec != nil {
			for _, op := range ctx.spec.Operators {
				if op.RNGSeed != 0 {
					seed = op.RNGSeed
					break
				}
			}
		}
		cs.AltarRNG = newProbRNG(seed)
	}
	return candidates[cs.AltarRNG.pick(len(candidates))]
}

func respawnSpilot(ctx *simCtx, e *enemy, a *victoriaCh13Altar, t float64) {
	sp := e.spec
	sp.Time = t
	pos := [2]float64{float64(a.Cell[0]), float64(a.Cell[1])}
	sp.Legs = victoriaCh12BuildRemainingLegs(e, pos)
	if len(sp.Legs) > 0 && sp.Legs[0].Kind == "static" {
		sp.Legs = nil
	}
	if main, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok {
		for _, d := range main.Cfg.DeviceSpawns {
			if d.Cell == a.Cell && d.Unit.EnemyID == victoriaCh13Spilot {
				sp.Legs = d.Unit.Legs
				break
			}
		}
	}
	ctx.spawnBossUnit(sp, pos)
}

func victoriaCh13PickAliveAltar(cs *victoriaCh13CtxState, origin [2]float64, onlyUnupgraded bool) *victoriaCh13Altar {
	if cs == nil {
		return nil
	}
	var best *victoriaCh13Altar
	bestDist := math.Inf(1)
	for _, a := range cs.Altars {
		if a == nil || !a.Alive {
			continue
		}
		if onlyUnupgraded && a.Upgraded {
			continue
		}
		d := victoriaDistCell(origin, a.Cell)
		if best == nil || d < bestDist {
			best = a
			bestDist = d
		}
	}
	return best
}

func (cs *victoriaCh13CtxState) opEff(op *operator) *victoriaCh13OpEffect {
	if cs.OpEffects == nil {
		cs.OpEffects = map[*operator]*victoriaCh13OpEffect{}
	}
	ef, ok := cs.OpEffects[op]
	if !ok {
		ef = &victoriaCh13OpEffect{}
		cs.OpEffects[op] = ef
	}
	return ef
}

func getOrInitVictoriaCh13State(cs *victoriaCh13CtxState, e *enemy) *victoriaCh13EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &victoriaCh13EnemyState{}
	switch {
	case isVictoriaCh13Spilot(e.spec.EnemyID):
		st.SpilotChargeCD = 10.0 // initCooldown = 10
	case isVictoriaCh13Bmbcar1(e.spec.EnemyID):
		st.BmbSP = 0
	}
	cs.Enemies[e] = st
	return st
}

func victoriaCh13ApplyOpDamage(ctx *simCtx, op *operator, raw float64, dmgType string, t float64, verdict *Verdict) float64 {
	if op == nil || !op.alive() || raw <= 0 {
		return 0
	}
	var dmg float64
	switch dmgType {
	case "TRUE":
		dmg = raw
	case "ARTS", "MAGIC":
		dmg = resolveDamage(raw, dmgType, 1.0, op.defense(), op.res(), op.dodgeVs(dmgType))
	default:
		dmg = resolveDamage(raw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
	}
	if ctx != nil {
		if csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && csVic != nil {
			dmg = csVic.absorbOpBarrier(op, dmg)
		}
	}
	if dmg <= 0 {
		return 0
	}
	op.hp -= dmg
	if op.hp <= 0 {
		op.hp = 0
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "death", Who: op.spec.Name})
		}
	}
	return dmg
}

func victoriaCh13SpawnEnemy(ctx *simCtx, enemyID string, parent *enemy, pos [2]float64, t float64) *enemy {
	if ctx == nil || ctx.enemies == nil {
		return nil
	}
	var sp SpawnSpec
	switch enemyID {
	case victoriaCh13Dseed:
		sp = SpawnSpec{
			EnemyID:     victoriaCh13Dseed,
			Name:        "血珀",
			HP:          3000,
			ATK:         100,
			DEF:         3000,
			RES:         90,
			MoveSpeed:   1.0,
			Interval:    1.0,
			AttackRange: 1.0,
			Weight:      2,
			LifeCost:    0,
			Unblockable: true,
		}
	case victoriaCh13Dfello:
		sp = SpawnSpec{
			EnemyID:          victoriaCh13Dfello,
			Name:             "新生血裔",
			HP:               4000,
			ATK:              100,
			DEF:              200,
			RES:              20,
			MoveSpeed:        0.8,
			Interval:         2.0,
			AttackRange:      1.0,
			DamageType:       "ARTS",
			Weight:           1,
			LifeCost:         1,
			VampireHealScale: 2.2,
		}
	case victoriaCh13Dzoms, victoriaCh13Dzoms2, victoriaCh13Dzomg, victoriaCh13Dzomg2:
		sp = buildVictoriaCh10RebornSpec(enemyID, nil)
	case victoriaCh13Bmbcar2:
		sp = SpawnSpec{
			EnemyID:     victoriaCh13Bmbcar2,
			Name:        "反巫术变位炸弹(副体)",
			HP:          10000,
			ATK:         500,
			DEF:         200,
			RES:         0,
			MoveSpeed:   0.4,
			Interval:    1.0,
			AttackRange: 1.7,
			Weight:      5,
			LifeCost:    0,
			Unblockable: true,
		}
	default:
		return nil
	}

	var legs []LegSpec
	var legIndex int
	var legU, progress float64
	if parent != nil {
		legs = parent.spec.Legs
		legIndex = parent.legIndex
		legU = parent.legU
		progress = parent.progress
	}
	sp.Legs = legs

	spawned := &enemy{
		spec:      sp,
		hp:        sp.HP,
		position:  pos,
		progress:  progress,
		legIndex:  legIndex,
		legU:      legU,
		rebornAt:  -1,
		sim:       ctx,
		index:     ctx.nextEnemyIndex,
		customAct: map[string]any{},
	}
	ctx.nextEnemyIndex++
	*ctx.enemies = append(*ctx.enemies, spawned)

	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "ch13_summon_" + enemyID, Who: spawned.spec.Name,
		})
	}
	return spawned
}

func victoriaCh13SpawnSeeds(ctx *simCtx, parent *enemy, count int, t float64) {
	if ctx == nil || parent == nil || count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		victoriaCh13SpawnEnemy(ctx, victoriaCh13Dseed, parent, parent.position, t)
	}
}

func victoriaCh13IsBoundBySpnshd(ctx *simCtx, pos [2]float64) bool {
	if ctx == nil || ctx.enemies == nil {
		return false
	}
	for _, other := range *ctx.enemies {
		if other == nil || !other.alive() || !isVictoriaCh13Spnshd(other.spec.EnemyID) {
			continue
		}
		if victoriaDist(pos, other.position) <= 1.0+1e-9 {
			return true
		}
	}
	return false
}

// victoriaCh13NotifySpnaxeNearbyExit 通知半径 1.0 内存活的骸骨鞭笞者/拷打者：
// 回复 15% 最大生命值并永久叠加 1 层 +10% 攻击力（上限 15 层）。
func victoriaCh13NotifySpnaxeNearbyExit(ctx *simCtx, cs *victoriaCh13CtxState, pos [2]float64, exclude *enemy, t float64) {
	if ctx == nil || cs == nil || ctx.enemies == nil {
		return
	}
	for _, other := range *ctx.enemies {
		if other == nil || other == exclude || !other.alive() || !isVictoriaCh13Spnaxe(other.spec.EnemyID) {
			continue
		}
		if victoriaDist(pos, other.position) <= 1.0+1e-9 {
			st := getOrInitVictoriaCh13State(cs, other)
			if other.spec.HP > 0 {
				other.hp = math.Min(other.spec.HP, other.hp+other.spec.HP*0.15)
			}
			if st.SpnaxeStacks < 15 {
				st.SpnaxeStacks++
			}
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "spnaxe_frenzy_stack", Who: other.spec.Name,
				})
			}
		}
	}
}

func victoriaCh13TriggerBmbcarExplosion(ctx *simCtx, cs *victoriaCh13CtxState, bmb *enemy, st *victoriaCh13EnemyState, triggerAltar *victoriaCh13Altar, t float64) {
	if st == nil || st.BmbExploded {
		return
	}
	st.BmbExploded = true
	bmb.invincible = true

	pos := bmb.position
	atk := bmb.atk()
	if atk <= 0 {
		atk = 500
	}
	rawTrue := atk * 10.0 // Explosion.atk_scale = 10 -> 5000 真实伤害
	radius := bmb.spec.AttackRange
	if radius <= 0 {
		radius = 1.7
	}

	// 摧毁触发祭坛及爆炸范围内祭坛
	if triggerAltar != nil {
		victoriaCh13DestroyAltar(ctx, triggerAltar)
	}
	for _, a := range cs.Altars {
		if a != nil && a.Alive && victoriaDistCell(pos, a.Cell) <= radius+1e-9 {
			victoriaCh13DestroyAltar(ctx, a)
		}
	}

	disableDur := 15.0
	if csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && csVic != nil && csVic.Cfg.HardMode {
		disableDur = 10.0
	}

	if ctx.enemies != nil {
		for _, other := range *ctx.enemies {
			if other == nil || other == bmb || other == st.BmbSub || other == st.BmbMain || !other.alive() {
				continue
			}
			if victoriaDist(pos, other.position) <= radius+1e-9 {
				if ost, ok := getEnemyActState[victoriaEnemyState](other, mainVictoriaID); ok && ost.Kind == "blord" && ost.IsP2 {
					if bmb.alive() && triggerAltar == nil && victoriaDist(pos, other.position) <= 0.5+1e-9 {
						startBloodFountain2(ost, st.Payload)
					}
					ost.HpAuraDisabledRem = disableDur
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "blord2_hpaura_disabled", Who: other.spec.Name,
						})
					}
				}
				other.takeTyped(rawTrue, "TRUE", nil, true)
			}
		}
	}

	// 若存在关联副体，一并强制退场
	if st.BmbSub != nil && st.BmbSub.alive() {
		st.BmbSub.invincible = false
		st.BmbSub.spec.LifeCost = 0
		st.BmbSub.hp = 0
	}
	bmb.invincible = false
	bmb.spec.LifeCost = 0
	bmb.hp = 0

	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "bmbcar_explode", Who: bmb.spec.Name,
		})
	}
}

// victoriaCh13TriggerAltarPulse 结算一次唤血祭坛脉冲波：
//   - 漂流态漂泊术师/术师长回归术师形态；
//   - 血珀触发 1 次新生血裔召唤并退场；
//   - 敛血行者/萃血行者按储存数触发新生血裔召唤并清空储存；
//   - 已升级祭坛额外产生 1 个血珀。
func victoriaCh13TriggerAltarPulse(ctx *simCtx, cs *victoriaCh13CtxState, altar *victoriaCh13Altar, t float64) {
	if ctx == nil || cs == nil || altar == nil || !altar.Alive || ctx.enemies == nil {
		return
	}
	cs.AltarPulses++
	altarPos := [2]float64{float64(altar.Cell[0]), float64(altar.Cell[1])}

	snapshot := make([]*enemy, len(*ctx.enemies))
	copy(snapshot, *ctx.enemies)

	for _, e := range snapshot {
		if e == nil || !e.alive() {
			continue
		}
		id := e.spec.EnemyID
		switch {
		case isVictoriaCh13Spnwiz(id):
			st := getOrInitVictoriaCh13State(cs, e)
			if st.SpnwizPhase == spnwizDrifting {
				st.SpnwizPhase = spnwizCaster
				st.SpnwizTimer = 0
				e.invincible = false
				e.spec.Unblockable = false
				if e.spec.HP > 0 {
					e.hp = e.spec.HP
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "spnwiz_revive", Who: e.spec.Name,
					})
				}
			}

		case isVictoriaCh13Dseed(id):
			e.spec.LifeCost = 0
			e.hp = 0
			victoriaCh13SpawnEnemy(ctx, victoriaCh13Dfello, e, altarPos, t)

		case isVictoriaCh13Dcolle(id):
			st := getOrInitVictoriaCh13State(cs, e)
			if st.CollectedSeeds > 0 {
				cnt := st.CollectedSeeds
				st.CollectedSeeds = 0
				for i := 0; i < cnt; i++ {
					victoriaCh13SpawnEnemy(ctx, victoriaCh13Dfello, e, altarPos, t)
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "dcolle_pulse_release", Who: e.spec.Name,
					})
				}
			}
		}
	}

	if altar.Upgraded {
		victoriaCh13SpawnEnemy(ctx, victoriaCh13Dseed, nil, altarPos, t)
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "altar_upgraded_spawn_dseed", Who: "trap_125_bonore",
			})
		}
	}
}

// =========================================================================
// ActivityBattleHook 实现
// =========================================================================

type victoriaCh13BattleHook struct{}

func (victoriaCh13BattleHook) ActivityID() string { return victoriaCh13ID }

func (victoriaCh13BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureVictoriaCh13Ctx(ctx)
}

func (victoriaCh13BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs := ensureVictoriaCh13Ctx(e.sim)
	id := e.spec.EnemyID
	switch {
	case isVictoriaCh13Dfello(id):
		if e.spec.DamageType == "" {
			e.spec.DamageType = "ARTS"
		}
		if e.spec.VampireHealScale <= 0 {
			e.spec.VampireHealScale = 2.2
		}
		getOrInitVictoriaCh13State(cs, e)

	case isVictoriaCh13Dthrow(id), isVictoriaCh13Dfat(id), isVictoriaCh13Spnshd(id), isVictoriaCh13Spnaxe(id), isVictoriaCh13Spnwiz(id):
		getOrInitVictoriaCh13State(cs, e)

	case isVictoriaCh13Dcolle(id):
		e.spec.Unblockable = true
		getOrInitVictoriaCh13State(cs, e)

	case isVictoriaCh13Spilot(id):
		getOrInitVictoriaCh13State(cs, e)

	case isVictoriaCh13Bmbcar1(id):
		e.spec.Unblockable = true
		st := getOrInitVictoriaCh13State(cs, e)
		// 登场时自动在自身位置生成并绑定 1 个副体 (enemy_1370_bmbcar2)
		if st.BmbSub == nil && e.sim.enemies != nil {
			t := 0.0
			if e.sim.time != nil {
				t = *e.sim.time
			}
			sub := victoriaCh13SpawnEnemy(e.sim, victoriaCh13Bmbcar2, e, e.position, t)
			if sub != nil {
				st.BmbSub = sub
				subSt := getOrInitVictoriaCh13State(cs, sub)
				subSt.BmbMain = e
			}
		}

	case isVictoriaCh13Bmbcar2(id):
		e.spec.Unblockable = true
		getOrInitVictoriaCh13State(cs, e)
	}
}

func (victoriaCh13BattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh13Ctx(e.sim)
	switch {
	case isVictoriaCh13Spnwiz(id):
		st := getOrInitVictoriaCh13State(cs, e)
		return st.SpnwizPhase != spnwizCaster

	case isVictoriaCh13Spilot(id):
		st := getOrInitVictoriaCh13State(cs, e)
		return st.SpilotReborning || st.SpilotCharging

	case isVictoriaCh13Bmbcar1(id):
		st := getOrInitVictoriaCh13State(cs, e)
		if st.BmbExploded {
			return true
		}
		if victoriaCh13IsBoundBySpnshd(e.sim, e.position) {
			return true
		}
		return st.BmbSP <= 0

	case isVictoriaCh13Bmbcar2(id):
		// 副体由主体强制同步位置；若独立存在且被骸骨卫士束缚也停止移动
		st := getOrInitVictoriaCh13State(cs, e)
		if st.BmbMain != nil {
			return true
		}
		return victoriaCh13IsBoundBySpnshd(e.sim, e.position)
	}
	return false
}

func (victoriaCh13BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 1.0
	}
	if isVictoriaCh13Bmbcar1(e.spec.EnemyID) {
		cs := ensureVictoriaCh13Ctx(e.sim)
		st := getOrInitVictoriaCh13State(cs, e)
		// Passive.multiplier = 0.1 -> 移速缩放为 (当前SP × 10)%
		if st.BmbSP <= 0 {
			return 0
		}
		return math.Max(0, math.Min(1.0, st.BmbSpeedSP*0.1))
	}
	return 1.0
}

func victoriaCh13CountBlocked(op *operator, self *enemy) int {
	if op == nil {
		return 0
	}
	blocked := 0
	for _, b := range op.blocking {
		if b != nil && b.alive() {
			blocked++
		}
	}
	if blocked == 0 && self != nil && self.blockedBy == op {
		blocked = 1
	}
	return blocked
}

func (victoriaCh13BattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || e.sim == nil {
		return 0, 0, 0, 0
	}
	switch {
	case isVictoriaCh13Dfello(e.spec.EnemyID):
		// 新生血裔：DamageUp.add_on=1, DamageUp.scale_ratio=0.2 -> 被阻挡时攻击力 +(20% × 目标当前阻挡的敌人数量)
		// 通过 EnemyStatDeltas 生效，确保与通用 vampire 钩子 (vampire.heal_scale=2.2) 完全兼容且不重复乘算。
		if e.blockedBy != nil && e.blockedBy.alive() {
			blocked := victoriaCh13CountBlocked(e.blockedBy, e)
			atkDelta = e.spec.ATK * 0.2 * float64(blocked)
		}
	case isVictoriaCh13Spnaxe(e.spec.EnemyID):
		cs := ensureVictoriaCh13Ctx(e.sim)
		st := getOrInitVictoriaCh13State(cs, e)
		if st.SpnaxeStacks > 0 {
			atkDelta = e.spec.ATK * 0.10 * float64(st.SpnaxeStacks)
		}
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (victoriaCh13BattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[victoriaCh13CtxState](o.sim, victoriaCh13ID)
	if !ok || cs == nil {
		return 0
	}
	ef, ok := cs.OpEffects[o]
	if !ok || ef == nil {
		return 0
	}
	delta := 0.0
	if ef.SpnshdSlowRem > 0 {
		delta -= 40.0
	}
	if ef.SpilotSlowRem > 0 {
		delta -= 80.0
	}
	return delta
}

func (victoriaCh13BattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || e.sim == nil {
		return true
	}
	id := e.spec.EnemyID
	switch {
	case isVictoriaCh13Dcolle(id), isVictoriaCh13Bmbcar1(id), isVictoriaCh13Bmbcar2(id):
		return false
	case isVictoriaCh13Spnwiz(id):
		cs := ensureVictoriaCh13Ctx(e.sim)
		st := getOrInitVictoriaCh13State(cs, e)
		return st.SpnwizPhase == spnwizCaster
	case isVictoriaCh13Spilot(id):
		cs := ensureVictoriaCh13Ctx(e.sim)
		st := getOrInitVictoriaCh13State(cs, e)
		return !st.SpilotReborning && !st.SpilotCharging
	}
	return true
}

func (victoriaCh13BattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || op == nil {
		return 1.0
	}
	id := e.spec.EnemyID
	switch {
	case isVictoriaCh13Dfello(id):
		// 当 e.blockedBy == op 时加成已由 EnemyStatDeltas 计入 e.atk()，避免重复乘算；
		// 仅在未被该干员阻挡但直接攻击时按目标当前阻挡数补足倍率。
		if e.blockedBy == op {
			return 1.0
		}
		return 1.0 + 0.2*float64(victoriaCh13CountBlocked(op, e))

	case isVictoriaCh13Spnaxe(id):
		// 骸骨鞭笞者 / 拷打者：被阻挡时 100%，未被阻挡时 50% (Attack.attack@ranged_atk_scale=0.5)
		if e.blockedBy == op {
			return 1.0
		}
		return 0.5
	}
	return 1.0
}

func (victoriaCh13BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh13Ctx(e.sim)

	switch {
	case isVictoriaCh13Dcolle(id), isVictoriaCh13Bmbcar1(id), isVictoriaCh13Bmbcar2(id):
		return true

	case isVictoriaCh13Spnwiz(id):
		st := getOrInitVictoriaCh13State(cs, e)
		return st.SpnwizPhase != spnwizCaster

	case isVictoriaCh13Spilot(id):
		st := getOrInitVictoriaCh13State(cs, e)
		return st.SpilotReborning || st.SpilotCharging

	case isVictoriaCh13Dthrow(id):
		// 轰击者 / 毁击者：高爆弹延迟 4s 引爆，半径 1.1 范围 100% ATK 物理伤害
		if op == nil {
			return true
		}
		dest := op.cell
		rawATK := e.atk()
		srcName := e.spec.Name
		deliver := func(hitT float64, v *Verdict) {
			cs.PendingBombs = append(cs.PendingBombs, victoriaCh13PendingBomb{
				Pos:    dest,
				Timer:  4.0,
				Radius: 1.1,
				RawATK: rawATK,
				Source: srcName,
			})
			if v != nil {
				v.Events = append(v.Events, Event{
					T: hitT, Kind: "dthrow_bomb_launch", Who: srcName,
				})
			}
		}
		if !spawnEnemySkillProjectile(e.sim, e, op, dest, true, "OtherAttack", "projectile_enemy_dthrow", srcName+"→bomb", t, deliver) {
			deliver(t, verdict)
		}
		return true

	case isVictoriaCh13Dfat(id):
		// 责罚者 / 惩戒者：StunAttack (spCost=3, stun=4s, r=1.0 范围 100% ATK 物理伤害)
		st := getOrInitVictoriaCh13State(cs, e)
		if st.StunSP >= 3 {
			st.StunSP = 0
			raw := e.atk()
			hitAny := false
			for _, cand := range ops {
				if cand == nil || !cand.alive() {
					continue
				}
				if victoriaDist(e.position, cand.cell) <= 1.0+1e-9 {
					victoriaCh13ApplyOpDamage(e.sim, cand, raw, "PHYSICAL", t, verdict)
					cand.applyStun(4.0)
					hitAny = true
				}
			}
			if !hitAny && op != nil && op.alive() {
				victoriaCh13ApplyOpDamage(e.sim, op, raw, "PHYSICAL", t, verdict)
				op.applyStun(4.0)
			}
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "dfat_stun_attack", Who: e.spec.Name,
				})
			}
			return true
		}
		st.StunSP++
		return false
	}
	return false
}

func (victoriaCh13BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || e.sim == nil || amount <= 0 {
		return amount
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh13Ctx(e.sim)

	switch {
	case isVictoriaCh13Bmbcar2(id):
		// 副体不死：受到我方攻击伤害时取消该伤害，并使主体 +1 SP 且重置未受击计时
		st := getOrInitVictoriaCh13State(cs, e)
		if src != nil && st.BmbMain != nil && st.BmbMain.alive() {
			mainSt := getOrInitVictoriaCh13State(cs, st.BmbMain)

			mainSt.BmbSP = math.Min(10.0, mainSt.BmbSP+1.0)
			mainSt.BmbNoHitTime = 0
		}
		return 0

	case isVictoriaCh13Spnwiz(id):
		st := getOrInitVictoriaCh13State(cs, e)
		if st.SpnwizPhase != spnwizCaster {
			return 0
		}
		if amount >= e.hp && victoriaCh13HasAliveAltar(cs) {
			st.SpnwizPhase = spnwizReborning
			st.SpnwizTimer = 2.0
			e.hp = 1
			e.invincible = true
			e.spec.Unblockable = true
			releaseEnemyBlock(e)
			t := 0.0
			if e.sim.time != nil {
				t = *e.sim.time
			}
			if e.sim.verdict != nil {
				e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
					T: t, Kind: "spnwiz_enter_reborn", Who: e.spec.Name,
				})
			}
			return 0
		}

	case isVictoriaCh13Spilot(id):
		st := getOrInitVictoriaCh13State(cs, e)
		if st.SpilotReborning {
			return 0
		}
		if amount >= e.hp {
			if targetAltar := cs.randomAltar(e.sim); targetAltar != nil {
				st.SpilotReborning = true
				st.SpilotRebornRem = 20.0
				st.SpilotRebornAltar = targetAltar
				st.SpilotCharging = false
				st.SpilotChargeRem = 0
				st.SpilotChargeTarget = nil
				// Keep an off-map countdown until the branch spawns, even if no other enemies remain.
				e.hp = 1
				e.invincible = true
				e.offMap = true
				releaseEnemyBlock(e)
				t := 0.0
				if e.sim.time != nil {
					t = *e.sim.time
				}
				if e.sim.verdict != nil {
					e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
						T: t, Kind: "spilot_retreat_to_altar", Who: e.spec.Name,
					})
				}
				return 0
			}
		}
	}
	return amount
}

func (victoriaCh13BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	return amount
}

func (victoriaCh13BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || e.sim == nil || dealt <= 0 {
		return
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh13Ctx(e.sim)

	switch {
	case isVictoriaCh13Spnshd(id):
		// 骸骨卫士/卫士长：受我方伤害后令伤害来源 5s 内 -40 ASPD（不叠加、不重置持续时间）
		if src != nil && src.alive() {
			ef := cs.opEff(src)
			if ef.SpnshdSlowRem <= 0 {
				ef.SpnshdSlowRem = 5.0
				if e.sim.verdict != nil {
					e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
						T: t, Kind: "spnshd_aspd_slow", Who: src.spec.Name,
					})
				}
			}
		}

	case isVictoriaCh13Bmbcar1(id):
		// 炸弹主体受伤害时 -1 SP
		st := getOrInitVictoriaCh13State(cs, e)
		st.BmbSP = math.Max(0, st.BmbSP-1.0)
	}
}

func (victoriaCh13BattleHook) FilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64 {
	if e != nil && isVictoriaCh13Bmbcar2(e.spec.EnemyID) {
		return 0
	}
	return amount
}

func (victoriaCh13BattleHook) OnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64) {
}

func (victoriaCh13BattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	if op == nil || ctx == nil {
		return
	}
	cs := ensureVictoriaCh13Ctx(ctx)
	victoriaCh13NotifySpnaxeNearbyExit(ctx, cs, op.cell, nil, t)
}

func (victoriaCh13BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	cs := ensureVictoriaCh13Ctx(ctx)
	id := e.spec.EnemyID

	// 通知半径 1.0 内的骸骨鞭笞者/拷打者（不对血珀与炸弹副体生效）
	if !isVictoriaCh13Dseed(id) && !isVictoriaCh13Bmbcar2(id) {
		victoriaCh13NotifySpnaxeNearbyExit(ctx, cs, e.position, e, t)
	}

	switch {
	case isVictoriaCh13Dfello(id):
		victoriaCh13SpawnSeeds(ctx, e, 1, t)

	case isVictoriaCh13Dthrow(id):
		summonID := victoriaCh13Dzoms
		if id == victoriaCh13Dthrow2 {
			summonID = victoriaCh13Dzoms2
		}
		cs.PendingSpawns = append(cs.PendingSpawns, victoriaCh13PendingSpawn{
			Delay:   1.0,
			EnemyID: summonID,
			Parent:  e,
			Pos:     e.position,
		})

	case isVictoriaCh13Dfat(id):
		summonID := victoriaCh13Dzomg
		if id == victoriaCh13Dfat2 {
			summonID = victoriaCh13Dzomg2
		}
		victoriaCh13SpawnEnemy(ctx, summonID, e, e.position, t)

	case isVictoriaCh13Spnshd(id), isVictoriaCh13Spnaxe(id):
		victoriaCh13SpawnSeeds(ctx, e, 2, t)

	case isVictoriaCh13Dcolle(id):
		st := getOrInitVictoriaCh13State(cs, e)
		if st.CollectedSeeds > 0 {
			cnt := st.CollectedSeeds
			st.CollectedSeeds = 0
			victoriaCh13SpawnSeeds(ctx, e, cnt, t)
		}

	case isVictoriaCh13Bmbcar1(id):
		st := getOrInitVictoriaCh13State(cs, e)
		if main, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && main.Cfg.Enabled && !st.BmbExploded {
			victoriaCh13TriggerBmbcarExplosion(ctx, cs, e, st, nil, t)
		}
		if st.BmbSub != nil && st.BmbSub.alive() {
			st.BmbSub.invincible = false
			st.BmbSub.spec.LifeCost = 0
			st.BmbSub.hp = 0
		}
	}
}

func (victoriaCh13BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureVictoriaCh13Ctx(ctx)

	// ---- 1. 干员身上的持续减攻速状态衰减 ----
	for op, ef := range cs.OpEffects {
		if op == nil || !op.alive() {
			continue
		}
		if ef.SpnshdSlowRem > 0 {
			ef.SpnshdSlowRem = math.Max(0, ef.SpnshdSlowRem-dt)
		}
		if ef.SpilotSlowRem > 0 {
			ef.SpilotSlowRem = math.Max(0, ef.SpilotSlowRem-dt)
		}
	}

	// ---- 2. 轰击者 / 毁击者 延迟高爆弹结算 ----
	if len(cs.PendingBombs) > 0 {
		remaining := cs.PendingBombs[:0]
		for _, b := range cs.PendingBombs {
			b.Timer -= dt
			if b.Timer <= 0 {
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op != nil && op.alive() && victoriaDist(op.cell, b.Pos) <= b.Radius+1e-9 {
							victoriaCh13ApplyOpDamage(ctx, op, b.RawATK, "PHYSICAL", t, ctx.verdict)
						}
					}
				}
				// 若高爆弹爆炸波及反巫术变位炸弹主体，使其 -1 SP
				if ctx.enemies != nil {
					for _, e := range *ctx.enemies {
						if e != nil && e.alive() && isVictoriaCh13Bmbcar1(e.spec.EnemyID) && victoriaDist(e.position, b.Pos) <= b.Radius+1e-9 {
							bst := getOrInitVictoriaCh13State(cs, e)
							bst.BmbSP = math.Max(0, bst.BmbSP-1.0)
						}
					}
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "dthrow_bomb_explode", Who: b.Source,
					})
				}
			} else {
				remaining = append(remaining, b)
			}
		}
		cs.PendingBombs = remaining
	}

	// ---- 3. 轰击者 / 毁击者 死亡 1s 后延迟召唤大君之触 / 仁慈之触 ----
	if len(cs.PendingSpawns) > 0 {
		remaining := cs.PendingSpawns[:0]
		for _, ps := range cs.PendingSpawns {
			ps.Delay -= dt
			if (ps.Due > 0 && t >= ps.Due-1e-9) || (ps.Due == 0 && ps.Delay <= 1e-9) {
				victoriaCh13SpawnEnemy(ctx, ps.EnemyID, ps.Parent, ps.Pos, t)
			} else {
				remaining = append(remaining, ps)
			}
		}
		cs.PendingSpawns = remaining
	}

	// ---- 4. 唤血祭坛 20s 脉冲波结算 ----
	for _, a := range cs.Altars {
		if a == nil || !a.Alive {
			continue
		}
		a.PulseTimer -= dt
		if a.PulseTimer <= 0 {
			a.PulseTimer += 20.0
			victoriaCh13TriggerAltarPulse(ctx, cs, a, t)
		}
	}

	if ctx.enemies == nil {
		return
	}
	snapshot := make([]*enemy, len(*ctx.enemies))
	copy(snapshot, *ctx.enemies)

	// ---- 5. 各敌人个体周期逻辑 ----
	for _, e := range snapshot {
		if e == nil || !e.alive() || e.leaked || (e.offMap && !(isVictoriaCh13Spilot(e.spec.EnemyID) && cs.Enemies[e] != nil && cs.Enemies[e].SpilotReborning)) {
			continue
		}
		id := e.spec.EnemyID
		switch {
		case isVictoriaCh13Dfello(id):
			// 新生血裔：未被阻挡时可远程物理攻击 r=1.0 内的反巫术变位炸弹主体（-1 SP）
			st := getOrInitVictoriaCh13State(cs, e)
			if st.DfelloBmbAtkCD > 0 {
				st.DfelloBmbAtkCD = math.Max(0, st.DfelloBmbAtkCD-dt)
			}
			if e.blockedBy == nil && st.DfelloBmbAtkCD <= 0 {
				for _, other := range snapshot {
					if other != nil && other.alive() && isVictoriaCh13Bmbcar1(other.spec.EnemyID) && victoriaDist(e.position, other.position) <= 1.0+1e-9 {
						bst := getOrInitVictoriaCh13State(cs, other)
						bst.BmbSP = math.Max(0, bst.BmbSP-1.0)
						bat := e.spec.Interval
						if bat <= 0 {
							bat = 2.0
						}
						st.DfelloBmbAtkCD = bat
						break
					}
				}
			}

		case isVictoriaCh13Spnwiz(id):
			st := getOrInitVictoriaCh13State(cs, e)
			switch st.SpnwizPhase {
			case spnwizReborning:
				st.SpnwizTimer -= dt
				if st.SpnwizTimer <= 0 {
					st.SpnwizPhase = spnwizDrifting
					st.SpnwizTimer = 0
					if e.spec.HP > 0 {
						e.hp = e.spec.HP
					}
					e.invincible = true
					e.spec.Unblockable = true
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "spnwiz_enter_drift", Who: e.spec.Name,
						})
					}
				}
			case spnwizDrifting:
				// 漂流形态下若场上不存在活跃唤血祭坛，立刻退场
				if !victoriaCh13HasAliveAltar(cs) {
					e.invincible = false
					e.spec.LifeCost = 0
					e.hp = 0
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "spnwiz_drift_vanish", Who: e.spec.Name,
						})
					}
				}
			}

		case isVictoriaCh13Dcolle(id):
			// 敛血行者 / 萃血行者：吸收 r=0.5 内的血珀，最多储存 5 个
			st := getOrInitVictoriaCh13State(cs, e)
			if st.CollectedSeeds < 5 {
				for _, other := range snapshot {
					if st.CollectedSeeds >= 5 {
						break
					}
					if other == nil || !other.alive() || !isVictoriaCh13Dseed(other.spec.EnemyID) {
						continue
					}
					if victoriaDist(e.position, other.position) <= 0.5+1e-9 {
						other.spec.LifeCost = 0
						other.hp = 0
						st.CollectedSeeds++
						if ctx.verdict != nil {
							ctx.verdict.Events = append(ctx.verdict.Events, Event{
								T: t, Kind: "dcolle_collect_seed", Who: e.spec.Name,
							})
						}
					}
				}
			}

		case isVictoriaCh13Spilot(id):
			st := getOrInitVictoriaCh13State(cs, e)
			if st.SpilotReborning {
				// 检查被标记的祭坛是否仍存活；若被毁则转移至另一座活跃祭坛并重置 20s
				if st.SpilotRebornAltar == nil || !st.SpilotRebornAltar.Alive {
					nextAltar := cs.randomAltar(ctx)
					if nextAltar == nil {
						// 场上已无活跃祭坛，立即彻底死亡
						st.SpilotReborning = false
						e.invincible = false
						e.hp = 0
						continue
					}
					st.SpilotRebornAltar = nextAltar
					st.SpilotRebornRem = 20.0
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "spilot_reborn_transfer", Who: e.spec.Name,
						})
					}
					continue
				}
				st.SpilotRebornRem -= dt
				if st.SpilotRebornRem <= 1e-9 {
					st.SpilotReborning = false
					e.hp = 0
					e.invincible = false
					respawnSpilot(ctx, e, st.SpilotRebornAltar, t)
					st.SpilotRebornAltar = nil
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "spilot_reborn_complete", Who: e.spec.Name,
						})
					}
				}
				continue
			}

			// 技能「凝髓隙环」(Charge): init=10s, cd=20s, 持续施法 10s (可被沉默打断)
			if st.SpilotCharging {
				if e.silenceTimer > 0 || st.SpilotChargeTarget == nil || !st.SpilotChargeTarget.Alive {
					st.SpilotCharging = false
					st.SpilotChargeRem = 0
					st.SpilotChargeTarget = nil
					st.SpilotChargeCD = 20.0
					continue
				}
				// 施法期间半径 1.7 内我方单位攻速 -80
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op != nil && op.alive() && victoriaDist(e.position, op.cell) <= 1.7+1e-9 {
							ef := cs.opEff(op)
							ef.SpilotSlowRem = math.Max(ef.SpilotSlowRem, 0.25)
						}
					}
				}
				st.SpilotChargeRem -= dt
				if st.SpilotChargeRem <= 0 {
					st.SpilotCharging = false
					if st.SpilotChargeTarget != nil && st.SpilotChargeTarget.Alive {
						st.SpilotChargeTarget.Upgraded = true
						if ctx.verdict != nil {
							ctx.verdict.Events = append(ctx.verdict.Events, Event{
								T: t, Kind: "spilot_altar_upgraded", Who: e.spec.Name,
							})
						}
					}
					st.SpilotChargeTarget = nil
					st.SpilotChargeCD = 20.0
				}
			} else {
				st.SpilotChargeCD -= dt
				if st.SpilotChargeCD <= 0 {
					if altar := victoriaCh13PickAliveAltar(cs, e.position, true); altar != nil && e.silenceTimer <= 0 {
						st.SpilotCharging = true
						st.SpilotChargeRem = 10.0
						st.SpilotChargeTarget = altar
						if ctx.verdict != nil {
							ctx.verdict.Events = append(ctx.verdict.Events, Event{
								T: t, Kind: "spilot_charge_start", Who: e.spec.Name,
							})
						}
					}
				}
			}

		case isVictoriaCh13Bmbcar1(id):
			st := getOrInitVictoriaCh13State(cs, e)
			if st.BmbExploded {
				continue
			}
			// 同步副体位置
			if st.BmbSub != nil && st.BmbSub.alive() {
				st.BmbSub.position = e.position
			}
			// SpCtrl 衰减：副体 >=3s 未受击每秒 -1 SP，>=6s 未受击每秒 -2 SP
			st.BmbNoHitTime += dt
			if st.BmbNoHitTime >= 6.0 {
				st.BmbSP = math.Max(0, st.BmbSP-2.0*dt)
			} else if st.BmbNoHitTime >= 3.0 {
				st.BmbSP = math.Max(0, st.BmbSP-1.0*dt)
			}

			st.BmbSampleElapsed += dt
			if st.BmbSampleElapsed >= 0.1-1e-9 {
				st.BmbSampleElapsed = math.Max(0, st.BmbSampleElapsed-0.1*math.Floor((st.BmbSampleElapsed+1e-9)/0.1))
				st.BmbSpeedSP = st.BmbSP
			}
			// 检测引爆条件：抵达祭坛 r=1.0 或杜卡雷 P2 r=0.5
			var hitAltar *victoriaCh13Altar
			for _, a := range cs.Altars {
				if a != nil && a.Alive && victoriaDistCell(e.position, a.Cell) <= 1.0+1e-9 {
					hitAltar = a
					break
				}
			}
			hitBlord2 := false
			if hitAltar == nil {
				for _, other := range snapshot {
					if other == nil || other == e || !other.alive() {
						continue
					}
					if other.spec.EnemyID == "enemy_1547_blord_2" && victoriaDist(e.position, other.position) <= 0.5+1e-9 {
						hitBlord2 = true
						break
					}
				}
			}
			if hitAltar != nil || hitBlord2 {
				victoriaCh13TriggerBmbcarExplosion(ctx, cs, e, st, hitAltar, t)
			}

		case isVictoriaCh13Bmbcar2(id):
			st := getOrInitVictoriaCh13State(cs, e)
			// 副体免疫控制状态
			e.stunTimer = 0
			e.sleepTimer = 0
			// 若副体独立存在（无关联主体），同样支持抵达祭坛 r=1.0 或杜卡雷 P2 r=0.5 触发爆炸
			if st.BmbMain == nil && !st.BmbExploded {
				var hitAltar *victoriaCh13Altar
				for _, a := range cs.Altars {
					if a != nil && a.Alive && victoriaDistCell(e.position, a.Cell) <= 1.0+1e-9 {
						hitAltar = a
						break
					}
				}
				hitBlord2 := false
				if hitAltar == nil {
					for _, other := range snapshot {
						if other == nil || other == e || !other.alive() {
							continue
						}
						if other.spec.EnemyID == "enemy_1547_blord_2" && victoriaDist(e.position, other.position) <= 0.5+1e-9 {
							hitBlord2 = true
							break
						}
					}
				}
				if hitAltar != nil || hitBlord2 {
					victoriaCh13TriggerBmbcarExplosion(ctx, cs, e, st, hitAltar, t)
				}
			}
		}
	}
}
