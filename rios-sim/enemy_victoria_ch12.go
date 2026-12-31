package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// enemy_victoria_ch12.go 实现主线第 12 章（惊霆无声 / All Quiet Under the Thunder）
// 全部 18 名未处理敌人（10 个家族）及其召唤物的精确机制运行时（零近似、完全确定性）：
//   1. enemy_1288_duskls           (深池逐火战士)
//      — 战士形态：半径 1.5 内存在燃烧的芦苇丛时攻击附加 100% ATK 灼燃损伤；
//        被击倒后进入 1s 重生无敌/不可阻挡/停止移动 -> 变为「怨恨的余烬」(HP=5 计次受击每次-1, 隐匿, 缴械, 停止移动)；
//        余烬 10s 内未被击倒则主动重生回战士形态并恢复满血；余烬被打满 5 次伤害则真正死亡。
//   2. enemy_1314_wdnjd / _2       (寻路密探 / 寻路密探长)
//      — 密探：未鉴定时无敌且不攻击；完成两阶段鉴定后移速 +0.05，下一次攻击倍率提升至 200%（一次性）。
//   3. enemy_1315_wdyjd / _2       (岗哨密探 / 岗哨密探长)
//      — 密探：未鉴定时无敌且不攻击；完成两阶段鉴定后移速 +0.20，获得隐匿 (tfHidden)。
//   4. enemy_1316_wdpjd / _2       (武装密探 / 武装密探长)
//      — 密探：未鉴定时无敌且不攻击；完成两阶段鉴定后移速 +0.00（重甲近战显形）。
//   5. enemy_1317_wdexg / _2       (萨卡兹悖谬谍报官 / 谍报长)
//      — 初始 3 发弹药(SP=3)：SP>=1 时可远程攻击并消耗 1 SP，下次成功造成伤害后扣除 2/3 点部署费用（未命中时叠加待扣量）；
//        SP<1 时仅进行近战攻击。
//   6. enemy_1318_wdsmgc / _2      (萨卡兹悖谬裂变学徒 / 术师)
//      — 生命值首次 <=50% 时（仅一次，沉默时失败）在自身位置召唤 1 只自缚嘲讽虚像 (enemy_1324_wdsdw / _2)；
//        自身退场时令自身召唤的虚像立即退场。
//   7. enemy_1320_wdrrl / _2       (萨卡兹悖谬暴虐兵 / 兵长)
//      — 占用 3 个阻挡数；首次攻击触发「暴击」(AOEAttack, 仅一次)：以目标格为中心十字 5 格内所有我方单位受 150% ATK 物理伤害。
//   8. enemy_1321_wdarft / _2      (枯朽萃聚使徒 / 腐败萃聚使徒)
//      — 飞行单位、不普攻；技能「枯朽召唤」(BornBugs, 初动 10s / CD 10s)：0.7s 延迟后在自身、左 1.0、右 1.0 沿自身路径各召唤 1 个枯朽之种/腐败之种 (enemy_1269_nhfly / _2)，种子普攻后若未被控则自毁。
//   9. enemy_1322_wdgyht / _2      (“灰礼帽” / “见习灰礼帽”)
//      — 失衡免疫；攻击回复技能「闪现」(blink, spCost=2, 仅被阻挡触发)：2s 内无敌且不可阻挡，沿路径向下个检查点瞬移 1.5 格，触发 0.3s 后对原阻挡者造成 100% ATK 物理伤害。
//  10. enemy_1323_wdbshd           (解构畸变体)
//      — 飞行单位；每秒对自身造成 250（L1/磨难 300）真实伤害；免疫/取消来自敌方单位的元素损伤。

const victoriaCh12ID = "victoria_ch12"

const (
	// 主线第 12 章 18 名目标敌人 ID
	victoriaCh12Duskls  = "enemy_1288_duskls"
	victoriaCh12Wdnjd   = "enemy_1314_wdnjd"
	victoriaCh12Wdnjd2  = "enemy_1314_wdnjd_2"
	victoriaCh12Wdyjd   = "enemy_1315_wdyjd"
	victoriaCh12Wdyjd2  = "enemy_1315_wdyjd_2"
	victoriaCh12Wdpjd   = "enemy_1316_wdpjd"
	victoriaCh12Wdpjd2  = "enemy_1316_wdpjd_2"
	victoriaCh12Wdexg   = "enemy_1317_wdexg"
	victoriaCh12Wdexg2  = "enemy_1317_wdexg_2"
	victoriaCh12Wdsmgc  = "enemy_1318_wdsmgc"
	victoriaCh12Wdsmgc2 = "enemy_1318_wdsmgc_2"
	victoriaCh12Wdrrl   = "enemy_1320_wdrrl"
	victoriaCh12Wdrrl2  = "enemy_1320_wdrrl_2"
	victoriaCh12Wdarft  = "enemy_1321_wdarft"
	victoriaCh12Wdarft2 = "enemy_1321_wdarft_2"
	victoriaCh12Wdgyht  = "enemy_1322_wdgyht"
	victoriaCh12Wdgyht2 = "enemy_1322_wdgyht_2"
	victoriaCh12Wdbshd  = "enemy_1323_wdbshd"

	// 关联召唤物 ID
	victoriaCh12Wdsdw  = "enemy_1324_wdsdw"
	victoriaCh12Wdsdw2 = "enemy_1324_wdsdw_2"
	victoriaCh12Nhfly  = "enemy_1269_nhfly"
	victoriaCh12Nhfly2 = "enemy_1269_nhfly_2"
)

func init() {
	registerActivityBattleHook(victoriaCh12BattleHook{})
	registerActivityMechSpecBuilder(victoriaCh12ID, buildBurningReeds)
}

func isVictoriaCh12Duskls(id string) bool {
	return id == victoriaCh12Duskls
}

func isVictoriaCh12Wdnjd(id string) bool {
	return id == victoriaCh12Wdnjd || id == victoriaCh12Wdnjd2
}

func isVictoriaCh12Wdyjd(id string) bool {
	return id == victoriaCh12Wdyjd || id == victoriaCh12Wdyjd2
}

func isVictoriaCh12Wdpjd(id string) bool {
	return id == victoriaCh12Wdpjd || id == victoriaCh12Wdpjd2
}

func isVictoriaCh12Spy(id string) bool {
	return isVictoriaCh12Wdnjd(id) || isVictoriaCh12Wdyjd(id) || isVictoriaCh12Wdpjd(id)
}

func isVictoriaCh12Wdexg(id string) bool {
	return id == victoriaCh12Wdexg || id == victoriaCh12Wdexg2
}

func isVictoriaCh12Wdsmgc(id string) bool {
	return id == victoriaCh12Wdsmgc || id == victoriaCh12Wdsmgc2
}

func isVictoriaCh12Wdsdw(id string) bool {
	return id == victoriaCh12Wdsdw || id == victoriaCh12Wdsdw2
}

func isVictoriaCh12Wdrrl(id string) bool {
	return id == victoriaCh12Wdrrl || id == victoriaCh12Wdrrl2
}

func isVictoriaCh12Wdarft(id string) bool {
	return id == victoriaCh12Wdarft || id == victoriaCh12Wdarft2
}

func isVictoriaCh12Nhfly(id string) bool {
	return id == victoriaCh12Nhfly || id == victoriaCh12Nhfly2
}

func isVictoriaCh12Wdgyht(id string) bool {
	return id == victoriaCh12Wdgyht || id == victoriaCh12Wdgyht2
}

func isVictoriaCh12Wdbshd(id string) bool {
	return id == victoriaCh12Wdbshd
}

type dusklsPhase int

const (
	dusklsWarrior dusklsPhase = iota
	dusklsReviving
	dusklsEmber
)

type victoriaCh12EnemyState struct {
	// 1. 深池逐火战士
	DusklsPhase  dusklsPhase
	DusklsTimer  float64
	WarriorMaxHP float64

	// 2-4. 密探系 (1314 / 1315 / 1316)
	Sight               *victoriaEnemyState
	SpyUnrevealed       bool
	SpyRevealed         bool
	EnhancedAttackReady bool

	// 5. 萨卡兹悖谬谍报官 / 谍报长 (1317)
	Ammo             int
	PendingCostDrain float64

	// 6. 萨卡兹悖谬裂变学徒 / 术师 (1318)
	ShadowAttempted bool
	ShadowSummon    *enemy

	// 7. 萨卡兹悖谬暴虐兵 / 兵长 (1320)
	AOEUsed bool

	// 8. 枯朽萃聚使徒 / 腐败萃聚使徒 (1321)
	BornBugsCD     float64
	BornBugsDelay  float64
	BornBugsQueued bool

	// 9. “灰礼帽” / “见习灰礼帽” (1322)
	BlinkSP        int
	BlinkActive    bool
	BlinkElapsed   float64
	BlinkDistDone  float64
	BlinkHitDone   bool
	BlinkHitTarget *operator
}

type victoriaCh12CtxState struct {
	Enemies      map[*enemy]*victoriaCh12EnemyState
	BurningReeds [][2]float64
}

func ensureVictoriaCh12Ctx(ctx *simCtx) *victoriaCh12CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[victoriaCh12CtxState](ctx, victoriaCh12ID); ok && cs != nil {
		return cs
	}
	cs := &victoriaCh12CtxState{
		Enemies: map[*enemy]*victoriaCh12EnemyState{},
	}
	setCtxActState(ctx, victoriaCh12ID, cs)
	return cs
}

func getOrInitVictoriaCh12State(cs *victoriaCh12CtxState, e *enemy) *victoriaCh12EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &victoriaCh12EnemyState{}
	id := e.spec.EnemyID
	switch {
	case isVictoriaCh12Duskls(id):
		maxHP := e.spec.HP
		if maxHP <= 0 {
			maxHP = 5000
		}
		st.DusklsPhase = dusklsWarrior
		st.WarriorMaxHP = maxHP
	case isVictoriaCh12Spy(id):
		if _, managed := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); !managed {
			st.Sight = &victoriaEnemyState{Kind: "spy", Unrevealed: true}
		}
		st.SpyUnrevealed = true
	case isVictoriaCh12Wdexg(id):
		st.Ammo = 3
	case isVictoriaCh12Wdarft(id):
		st.BornBugsCD = 10.0 // initCooldown = 10
	}
	cs.Enemies[e] = st
	return st
}

func victoriaCh12HasBurningReedNearby(ctx *simCtx, pos [2]float64, radius float64) bool {
	if ctx == nil || radius <= 0 {
		return false
	}
	cs, ok := getCtxActState[victoriaCh12CtxState](ctx, victoriaCh12ID)
	if !ok || cs == nil || len(cs.BurningReeds) == 0 {
		return false
	}
	for _, r := range cs.BurningReeds {
		if math.Hypot(pos[0]-r[0], pos[1]-r[1]) <= radius+1e-9 {
			return true
		}
	}
	return false
}

func victoriaCh12ApplyOpPhysical(ctx *simCtx, op *operator, raw float64, t float64, verdict *Verdict) float64 {
	if op == nil || !op.alive() || raw <= 0 {
		return 0
	}
	dmg := resolveDamage(raw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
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
		op.finishDeath()
		if op.sim == nil && verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "death", Who: op.spec.Name})
		}
	}
	return dmg
}

func victoriaCh12RevealSpy(ctx *simCtx, e *enemy, st *victoriaCh12EnemyState, t float64) {
	if e == nil || st == nil || !st.SpyUnrevealed {
		return
	}
	st.SpyUnrevealed = false
	st.SpyRevealed = true
	if b := e.blockedBy; b != nil {
		e.revealAt = t
		e.revealCell = mrOpCell(b)
		e.revealedBy = b.spec.Name
	}
	e.invincible = false
	e.disguisedNeutral = false
	switch {
	case isVictoriaCh12Wdnjd(e.spec.EnemyID):
		st.EnhancedAttackReady = true
	case isVictoriaCh12Wdyjd(e.spec.EnemyID):
		e.targetFree |= tfHidden
	}
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "ch12_spy_revealed", Who: e.spec.Name,
		})
	}
}

func victoriaCh12BuildRemainingLegs(caster *enemy, startPos [2]float64) []LegSpec {
	if caster == nil || len(caster.spec.Legs) == 0 || caster.legIndex >= len(caster.spec.Legs) {
		return []LegSpec{{Kind: "walk", Points: [][2]float64{startPos, startPos}, Length: 0}}
	}
	var out []LegSpec
	started := false
	for i := caster.legIndex; i < len(caster.spec.Legs); i++ {
		leg := caster.spec.Legs[i]
		if !started && i == caster.legIndex && leg.Kind == "walk" && len(leg.Points) >= 2 {
			pts := make([][2]float64, 0, len(leg.Points)+1)
			pts = append(pts, startPos)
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
			Seconds: leg.Seconds,
		})
		started = true
	}
	if len(out) == 0 {
		out = []LegSpec{{Kind: "walk", Points: [][2]float64{startPos, startPos}, Length: 0}}
	}
	return out
}

func victoriaCh12SpawnShadow(ctx *simCtx, caster *enemy, t float64) *enemy {
	if ctx == nil || ctx.enemies == nil || caster == nil {
		return nil
	}
	isElite := caster.spec.EnemyID == victoriaCh12Wdsmgc2
	spawnID := victoriaCh12Wdsdw
	name := "萨卡兹悖谬裂变学徒(虚像)"
	hp := 9000.0
	def := 200.0
	res := 50.0
	if isElite {
		spawnID = victoriaCh12Wdsdw2
		name = "萨卡兹悖谬裂变术师(虚像)"
		hp = 12000.0
		def = 250.0
		res = 60.0
	}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name:        name,
		EnemyID:     spawnID,
		HP:          hp,
		ATK:         500,
		DEF:         def,
		RES:         res,
		MoveSpeed:   0.5,
		Interval:    5.0,
		ApplyWay:    "NONE",
		Unblockable: true,
		Weight:      5,
		TauntLevel:  1,
		LifeCost:    1,
		Immunities: map[string]bool{
			"stunImmune":       true,
			"silenceImmune":    true,
			"sleepImmune":      true,
			"frozenImmune":     true,
			"levitateImmune":   true,
			"unbalancedImmune": true,
		},
		Legs: []LegSpec{{Kind: "static", Points: [][2]float64{caster.position}}},
	}
	ne := newEnemy(sp, idx, caster.position, ctx)
	ne.progress = caster.progress
	*ctx.enemies = append(*ctx.enemies, ne)
	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "wdsmgc_summon_shadow", Who: caster.spec.Name,
		})
	}
	return ne
}

func victoriaCh12DismissShadow(st *victoriaCh12EnemyState) {
	if st == nil || st.ShadowSummon == nil {
		return
	}
	sh := st.ShadowSummon
	st.ShadowSummon = nil
	if sh.alive() {
		sh.spec.LifeCost = 0
		sh.hp = 0
		sh.offMap = true
		releaseEnemyBlock(sh)
	}
}

func victoriaCh12SpawnBugs(ctx *simCtx, caster *enemy, t float64) {
	if ctx == nil || ctx.enemies == nil || caster == nil {
		return
	}
	isElite := caster.spec.EnemyID == victoriaCh12Wdarft2
	bugID := victoriaCh12Nhfly
	bugName := "枯朽之种"
	bugHP := 1200.0
	bugATK := 750.0
	if isElite {
		bugID = victoriaCh12Nhfly2
		bugName = "腐败之种"
		bugHP = 1550.0
		bugATK = 1250.0
	}
	offsets := [3][2]float64{{0, 0}, {-1.0, 0}, {1.0, 0}}
	for _, off := range offsets {
		pos := [2]float64{caster.position[0] + off[0], caster.position[1] + off[1]}
		idx := ctx.nextEnemyIndex
		ctx.nextEnemyIndex++
		sp := SpawnSpec{
			Name:        bugName,
			EnemyID:     bugID,
			HP:          bugHP,
			ATK:         bugATK,
			DEF:         0,
			RES:         0,
			MoveSpeed:   0.6,
			Interval:    1.0,
			AttackRange: 2.0,
			DamageType:  "PHYSICAL",
			ApplyWay:    "RANGED",
			IsFlying:    true,
			Unblockable: true,
			Weight:      0,
			LifeCost:    1,
			Immunities:  map[string]bool{"silenceImmune": true},
			Legs:        victoriaCh12BuildRemainingLegs(caster, pos),
		}
		ne := newEnemy(sp, idx, pos, ctx)
		ne.progress = caster.progress
		*ctx.enemies = append(*ctx.enemies, ne)
	}
	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "wdarft_born_bugs", Who: caster.spec.Name,
		})
	}
}

func victoriaCh12AdvanceAlongPath(e *enemy, dist float64) {
	if e == nil || dist <= 0 {
		return
	}
	rem := dist
	if len(e.spec.Legs) == 0 || e.legIndex >= len(e.spec.Legs) {
		e.position[0] += rem
		e.progress += rem
		return
	}
	guard := 0
	for rem > 1e-12 && e.legIndex < len(e.spec.Legs) && guard < 128 {
		guard++
		leg := e.spec.Legs[e.legIndex]
		if leg.Kind != "walk" {
			e.nextLeg()
			continue
		}
		room := leg.Length - e.legU
		if room <= 1e-12 {
			e.nextLeg()
			continue
		}
		step := math.Min(rem, room)
		e.legU += step
		e.progress += step
		e.position = pointAt(leg.Points, e.legU)
		rem -= step
		if step >= room-1e-9 {
			e.nextLeg()
		}
	}
}

func victoriaCh12IsHardMode(ctx *simCtx) bool {
	if ctx == nil {
		return false
	}
	if csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && csVic != nil {
		return csVic.Cfg.HardMode
	}
	return false
}

// =========================================================================
// ActivityBattleHook 实现
// =========================================================================

type victoriaCh12BattleHook struct{}

func (victoriaCh12BattleHook) ActivityID() string { return victoriaCh12ID }

// Reed terrain belongs to the map, including event maps outside Victoria.
// The suffix f means non-deployable. Only mode=1 starts lit.
func buildBurningReeds(st *Stage, raw map[string]json.RawMessage, _ string, out *MechOut) error {
	if st == nil || out == nil || len(raw["mapData"]) == 0 {
		return nil
	}
	for _, s := range st.Spawns {
		if !isVictoriaCh12Duskls(s.EnemyID) {
			continue
		}
		var md struct {
			Map   [][]int
			Tiles []struct {
				TileKey    string
				Blackboard []BlackboardEntry
			}
		}
		if err := json.Unmarshal(raw["mapData"], &md); err != nil {
			return err
		}
		var cells [][2]float64
		for y, row := range md.Map {
			for x, i := range row {
				if i < 0 || i >= len(md.Tiles) {
					continue
				}
				tile := md.Tiles[i]
				switch tile.TileKey {
				case "tile_reed", "tile_reedw", "tile_reedf":
					if mode := bbNumber(tile.Blackboard, "mode"); mode != nil && *mode == 1 {
						cells = append(cells, [2]float64{float64(x), float64(y)})
					}
				}
			}
		}
		if len(cells) > 0 {
			// The unconditional Ch12 hook has no standalone mechanism ID.
			for _, id := range []string{"act22sre", mainVictoriaID} {
				if blob := out.MechConfig[id]; len(blob) > 0 {
					var cfg map[string]json.RawMessage
					if err := json.Unmarshal(blob, &cfg); err != nil {
						return err
					}
					cfg["burning_reeds"] = mustJSON(cells)
					out.MechConfig[id] = mustJSON(cfg)
					break
				}
			}
		}
		break
	}
	return nil
}

func (victoriaCh12BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	cs := ensureVictoriaCh12Ctx(ctx)
	if spec == nil || cs == nil {
		return
	}
	for _, id := range []string{"act22sre", mainVictoriaID} {
		if blob := spec.MechConfig[id]; len(blob) > 0 {
			var cfg struct {
				Cells [][2]float64 `json:"burning_reeds"`
			}
			if json.Unmarshal(blob, &cfg) == nil {
				cs.BurningReeds = cfg.Cells
			}
			break
		}
	}
}

func (victoriaCh12BattleHook) OnEnemyInit(e *enemy) {
	if e == nil {
		return
	}
	id := e.spec.EnemyID
	switch {
	case isVictoriaCh12Spy(id):
		e.invincible = true
		e.disguisedNeutral = true
	case isVictoriaCh12Wdsdw(id):
		e.spec.Unblockable = true
		if e.spec.TauntLevel == 0 {
			e.tauntDelta += 1.0
		}
	case isVictoriaCh12Wdarft(id):
		e.spec.IsFlying = true
		e.spec.ApplyWay = "NONE"
	case isVictoriaCh12Wdgyht(id):
		imm := map[string]bool{}
		for k, v := range e.spec.Immunities {
			imm[k] = v
		}
		imm["unbalancedImmune"] = true
		e.spec.Immunities = imm
	case isVictoriaCh12Wdbshd(id):
		e.spec.IsFlying = true
	}
	if e.sim != nil {
		cs := ensureVictoriaCh12Ctx(e.sim)
		getOrInitVictoriaCh12State(cs, e)
	}
}

// EnemyBlockCost：萨卡兹悖谬暴虐兵 / 兵长占用 3 个阻挡数。
func (victoriaCh12BattleHook) EnemyBlockCost(e *enemy) int {
	if e == nil {
		return 0
	}
	if isVictoriaCh12Wdrrl(e.spec.EnemyID) {
		return 3
	}
	return 0
}

// EnemyMoveSpeedMul：寻路密探显形后移速 +0.05；岗哨密探显形后移速 +0.20；武装密探显形后 +0.00。
func (victoriaCh12BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isVictoriaCh12Spy(e.spec.EnemyID) {
		return 1.0
	}
	cs, ok := getCtxActState[victoriaCh12CtxState](e.sim, victoriaCh12ID)
	if !ok || cs == nil {
		return 1.0
	}
	st := cs.Enemies[e]
	if st == nil || !st.SpyRevealed {
		return 1.0
	}
	base := e.spec.MoveSpeed
	if base <= 0 {
		base = 0.65
	}
	switch {
	case isVictoriaCh12Wdnjd(e.spec.EnemyID):
		return (base + 0.05) / base
	case isVictoriaCh12Wdyjd(e.spec.EnemyID):
		return (base + 0.20) / base
	case isVictoriaCh12Wdpjd(e.spec.EnemyID):
		return 1.0
	}
	return 1.0
}

// EnemyDamageScaleToTarget：寻路密探 / 寻路密探长显形后首次攻击倍率 200%。
func (victoriaCh12BattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || e.sim == nil || !isVictoriaCh12Wdnjd(e.spec.EnemyID) {
		return 1.0
	}
	cs, ok := getCtxActState[victoriaCh12CtxState](e.sim, victoriaCh12ID)
	if !ok || cs == nil {
		return 1.0
	}
	if st := cs.Enemies[e]; st != nil && st.EnhancedAttackReady {
		return 2.0
	}
	return 1.0
}

// CustomEnemyMove：深池逐火战士重生/余烬期间、灰礼帽闪现期间暂停常规寻路。
func (victoriaCh12BattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	cs, ok := getCtxActState[victoriaCh12CtxState](e.sim, victoriaCh12ID)
	if !ok || cs == nil {
		return false
	}
	st := cs.Enemies[e]
	if st == nil {
		return false
	}
	if isVictoriaCh12Duskls(e.spec.EnemyID) && (st.DusklsPhase == dusklsReviving || st.DusklsPhase == dusklsEmber) {
		return true
	}
	if isVictoriaCh12Wdgyht(e.spec.EnemyID) && st.BlinkActive {
		return true
	}
	return false
}

// EnemyCanTargetOperator：
//   - 深池逐火战士重生/余烬形态不攻击；
//   - 密探未鉴定时不攻击；
//   - 谍报官/谍报长弹药耗尽(Ammo<1)时仅可近战攻击阻挡者；
//   - 枯朽/腐败萃聚使徒、裂变虚像不攻击。
func (victoriaCh12BattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil {
		return true
	}
	id := e.spec.EnemyID
	if isVictoriaCh12Wdarft(id) || isVictoriaCh12Wdsdw(id) {
		return false
	}
	if e.sim == nil {
		return true
	}
	cs := ensureVictoriaCh12Ctx(e.sim)
	st := getOrInitVictoriaCh12State(cs, e)
	if st == nil {
		return true
	}
	switch {
	case isVictoriaCh12Duskls(id):
		if st.DusklsPhase != dusklsWarrior {
			return false
		}
	case isVictoriaCh12Spy(id):
		if st.SpyUnrevealed {
			return false
		}
	case isVictoriaCh12Wdexg(id):
		if st.Ammo < 1 {
			return e.blockedBy == op
		}
	case isVictoriaCh12Wdgyht(id):
		if st.BlinkActive {
			return false
		}
	}
	return true
}

// OnEnemyAttack：
//   - 逐火战士非战士态 / 密探未鉴定 / 萃聚使徒 / 裂变虚像：不执行普攻；
//   - 谍报官 / 谍报长：弹药>=1 时攻击消耗 1 SP 并累加待扣费用(2/3)，放行普攻在命中时扣除；
//   - 暴虐兵 / 暴虐兵长：首次攻击触发一次性十字 5 格 150% ATK 物理溅射；
//   - 灰礼帽 / 见习灰礼帽：2 次攻击蓄满 SP 后，被阻挡时触发 2s 1.5 格闪现与 0.3s 延迟 100% ATK 物理打击。
func (victoriaCh12BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil {
		return false
	}
	id := e.spec.EnemyID
	if isVictoriaCh12Wdarft(id) || isVictoriaCh12Wdsdw(id) {
		return true
	}
	if e.sim == nil {
		return false
	}
	cs := ensureVictoriaCh12Ctx(e.sim)
	st := getOrInitVictoriaCh12State(cs, e)
	if st == nil {
		return false
	}

	switch {
	case isVictoriaCh12Duskls(id):
		return st.DusklsPhase != dusklsWarrior

	case isVictoriaCh12Spy(id):
		return st.SpyUnrevealed

	case isVictoriaCh12Wdexg(id):
		if st.Ammo >= 1 {
			st.Ammo--
			drain := 2.0
			if id == victoriaCh12Wdexg2 {
				drain = 3.0
			}
			st.PendingCostDrain += drain
		}
		return false

	case isVictoriaCh12Wdrrl(id):
		if !st.AOEUsed && op != nil {
			st.AOEUsed = true
			raw := e.atk() * 1.5
			center := op.cell
			hitAny := false
			for _, cand := range ops {
				if cand == nil || !cand.alive() {
					continue
				}
				if victoriaSameOrCross(cand.cell, center) {
					victoriaCh12ApplyOpPhysical(e.sim, cand, raw, t, verdict)
					hitAny = true
				}
			}
			if !hitAny && op.alive() {
				victoriaCh12ApplyOpPhysical(e.sim, op, raw, t, verdict)
			}
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "wdrrl_aoe_attack", Who: e.spec.Name,
				})
			}
			return true
		}
		return false

	case isVictoriaCh12Wdgyht(id):
		if st.BlinkActive {
			return true
		}
		if e.blockedBy == op && op != nil && st.BlinkSP >= 2 {
			st.BlinkSP = 0
			st.BlinkActive = true
			st.BlinkElapsed = 0
			st.BlinkDistDone = 0
			st.BlinkHitDone = false
			st.BlinkHitTarget = op
			releaseEnemyBlock(e)
			e.spec.Unblockable = true
			e.invincible = true
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "wdgyht_blink", Who: e.spec.Name,
				})
			}
			return true
		}
		if st.BlinkSP < 2 {
			st.BlinkSP++
		}
		return false
	}
	return false
}

// OnEnemyAttackHit：
//   - 深池逐火战士：附近 r=1.5 有燃烧芦苇丛时附加 100% ATK 灼燃损伤；
//   - 寻路密探 / 寻路密探长：消耗显形后的 200% 强化攻击；
//   - 谍报官 / 谍报长：命中时扣除累计待扣部署费用（下限 0）；
//   - 枯朽之种 / 腐败之种：普攻结束后若未处于晕眩/冻结/浮空/沉睡，强制自毁。
func (victoriaCh12BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.sim == nil {
		return
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh12Ctx(e.sim)
	st := getOrInitVictoriaCh12State(cs, e)

	switch {
	case isVictoriaCh12Duskls(id):
		if st != nil && st.DusklsPhase == dusklsWarrior && op != nil && op.alive() {
			if victoriaCh12HasBurningReedNearby(e.sim, e.position, 1.5) {
				op.applyElementDamage(elemFire, e.atk(), t)
				if e.sim.verdict != nil {
					e.sim.verdict.Events = append(e.sim.verdict.Events, Event{T: t, Kind: "duskls_reed_burn", Who: op.spec.Name})
				}
			}
		}

	case isVictoriaCh12Wdnjd(id):
		if st != nil && st.EnhancedAttackReady {
			st.EnhancedAttackReady = false
		}

	case isVictoriaCh12Wdexg(id):
		if st != nil && st.PendingCostDrain > 0 {
			if e.sim.cost != nil {
				*e.sim.cost = math.Max(0, *e.sim.cost-st.PendingCostDrain)
			}
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "wdexg_cost_drain", Who: e.spec.Name,
				})
			}
			st.PendingCostDrain = 0
		}

	case isVictoriaCh12Nhfly(id):
		if e.alive() && e.stunTimer <= 0 && !e.frozen() && !e.isLevitated() && e.sleepTimer <= 0 && e.nightmareTimer <= 0 {
			e.spec.LifeCost = 0
			e.hp = 0
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "nhfly_self_destruct", Who: e.spec.Name,
				})
			}
		}
	}
}

// FilterEnemyDamage：深池逐火战士战士态致命伤转 1s 重生 -> 5 次计次受击余烬。
func (victoriaCh12BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || e.sim == nil || amount <= 0 || !isVictoriaCh12Duskls(e.spec.EnemyID) {
		return amount
	}
	cs := ensureVictoriaCh12Ctx(e.sim)
	st := getOrInitVictoriaCh12State(cs, e)
	if st == nil {
		return amount
	}
	switch st.DusklsPhase {
	case dusklsReviving:
		return 0
	case dusklsEmber:
		// 特殊生命值机制：每次受到伤害仅扣除 1 点生命值（共需 5 次伤害击倒）
		return 1.0
	case dusklsWarrior:
		if amount >= e.hp {
			st.DusklsPhase = dusklsReviving
			st.DusklsTimer = 1.0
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
					T: t, Kind: "duskls_enter_revive", Who: e.spec.Name,
				})
			}
			return 0
		}
	}
	return amount
}

func (victoriaCh12BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	return amount
}

// OnEnemyDamagedTyped：萨卡兹悖谬裂变学徒 / 术师首次血量 <=50% 时召唤虚像（受沉默时尝试失败）。
func (victoriaCh12BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || e.sim == nil || dealt <= 0 || !e.alive() || !isVictoriaCh12Wdsmgc(e.spec.EnemyID) {
		return
	}
	cs := ensureVictoriaCh12Ctx(e.sim)
	st := getOrInitVictoriaCh12State(cs, e)
	if st == nil || st.ShadowAttempted || e.spec.HP <= 0 {
		return
	}
	if e.hp <= e.spec.HP*0.50 {
		st.ShadowAttempted = true
		if e.silenceTimer > 0 {
			return
		}
		st.ShadowSummon = victoriaCh12SpawnShadow(e.sim, e, t)
	}
}

// FilterEnemyElementInjury：解构畸变体取消来自敌方/外部的元素损伤。
func (victoriaCh12BattleHook) FilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64 {
	if e != nil && isVictoriaCh12Wdbshd(e.spec.EnemyID) && attacker == nil {
		return 0
	}
	return amount
}

func (victoriaCh12BattleHook) OnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64) {
}

// OnEnemyDeath：裂变学徒 / 术师退场时令其召唤的虚像一并退场。
func (victoriaCh12BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil || !isVictoriaCh12Wdsmgc(e.spec.EnemyID) {
		return
	}
	cs, ok := getCtxActState[victoriaCh12CtxState](ctx, victoriaCh12ID)
	if !ok || cs == nil {
		return
	}
	victoriaCh12DismissShadow(cs.Enemies[e])
}

func (victoriaCh12BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 || ctx.enemies == nil {
		return
	}
	cs := ensureVictoriaCh12Ctx(ctx)
	snapshot := make([]*enemy, len(*ctx.enemies))
	copy(snapshot, *ctx.enemies)

	for _, e := range snapshot {
		if e == nil {
			continue
		}
		id := e.spec.EnemyID

		// 裂变学徒 / 术师漏怪或离场时同步清除虚像
		if isVictoriaCh12Wdsmgc(id) && (!e.alive() || e.leaked || e.offMap) {
			victoriaCh12DismissShadow(cs.Enemies[e])
			continue
		}
		if !e.alive() || e.leaked || e.offMap {
			continue
		}

		switch {
		case isVictoriaCh12Duskls(id):
			st := getOrInitVictoriaCh12State(cs, e)
			switch st.DusklsPhase {
			case dusklsReviving:
				st.DusklsTimer -= dt
				if st.DusklsTimer <= 0 {
					st.DusklsPhase = dusklsEmber
					st.DusklsTimer = 10.0
					e.invincible = false
					e.spec.Unblockable = false
					e.spec.HP = 5.0
					e.hp = 5.0
					e.targetFree |= tfHidden
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "duskls_enter_ember", Who: e.spec.Name,
						})
					}
				}
			case dusklsEmber:
				st.DusklsTimer -= dt
				if st.DusklsTimer <= 0 && e.alive() {
					st.DusklsPhase = dusklsWarrior
					st.DusklsTimer = 0
					e.spec.HP = st.WarriorMaxHP
					e.hp = st.WarriorMaxHP
					e.targetFree &^= tfHidden
					e.spec.Unblockable = false
					if ctx.verdict != nil {
						ctx.verdict.Events = append(ctx.verdict.Events, Event{
							T: t, Kind: "duskls_revive_warrior", Who: e.spec.Name,
						})
					}
				}
			}

		case isVictoriaCh12Spy(id):
			st := getOrInitVictoriaCh12State(cs, e)
			// The main chapter hook owns detection when both hooks are installed.
			if _, managed := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); !managed && st.SpyUnrevealed {
				st.Sight.detect(ctx, e, ch12InstigatorActive(ctx), dt, t)
			}

		case isVictoriaCh12Wdarft(id):
			st := getOrInitVictoriaCh12State(cs, e)
			if st.BornBugsQueued {
				st.BornBugsDelay -= dt
				if st.BornBugsDelay <= 0 {
					st.BornBugsQueued = false
					st.BornBugsDelay = 0
					victoriaCh12SpawnBugs(ctx, e, t)
				}
			} else {
				st.BornBugsCD -= dt
				if st.BornBugsCD <= 0 {
					st.BornBugsCD += 10.0
					st.BornBugsQueued = true
					st.BornBugsDelay = 0.7
				}
			}

		case isVictoriaCh12Wdgyht(id):
			st := getOrInitVictoriaCh12State(cs, e)
			if st.BlinkActive {
				prev := st.BlinkElapsed
				st.BlinkElapsed += dt
				if !st.BlinkHitDone && st.BlinkElapsed >= 0.3 {
					st.BlinkHitDone = true
					if st.BlinkHitTarget != nil && st.BlinkHitTarget.alive() {
						victoriaCh12ApplyOpPhysical(ctx, st.BlinkHitTarget, e.atk()*1.0, t, ctx.verdict)
					}
				}
				targetDist := math.Min(1.5, 1.5*(st.BlinkElapsed/2.0))
				if step := targetDist - st.BlinkDistDone; step > 0 {
					victoriaCh12AdvanceAlongPath(e, step)
					st.BlinkDistDone += step
				}
				if prev < 2.0 && st.BlinkElapsed >= 2.0 {
					st.BlinkActive = false
					st.BlinkHitTarget = nil
					e.spec.Unblockable = false
					e.invincible = false
				}
			}

		case isVictoriaCh12Wdbshd(id):
			// 解构畸变体：每秒流失 250（L1/磨难 300）真实生命值（若通用 periodic_damage 已处理则不重复扣）
			if e.spec.PeriodicDamage <= 0 && !e.invincible {
				lossPerSec := 250.0
				if e.spec.HP >= 4500 || victoriaCh12IsHardMode(ctx) {
					lossPerSec = 300.0
				}
				e.hp -= lossPerSec * dt
				if e.hp <= 0 {
					e.hp = 0
					releaseEnemyBlock(e)
				}
			}
		}
	}
}

const wdslmID = "enemy_1542_wdslm"

type wdslmConfig struct {
	SyncSummonCooldown   float64
	Fixed                float64
	Hard, Stand, Suicide *wdslmBranch
	Mark, Aberration     SpawnSpec
}
type wdslmBranch struct {
	Threshold float64
	Start     [2]int
	Child     SpawnSpec
}

// P1SummonHLevel is independent of P1SummonStand. H12-1 explicitly
// disables it, despite using the same enemy level as H12-3 and H12-4.
func buildWdslmConfig(st *Stage, ref victoriaRef, refs []victoriaRef, lib *EnemyLibrary) (*wdslmConfig, error) {
	es, err := lib.At(ref.ID, ref.Level)
	if err != nil {
		return nil, err
	}
	b := es.Clone().TalentBlackboard
	for _, v := range ref.OverwrittenData.TalentBlackboard {
		if v.ValueStr != "" {
			b[v.Key] = v.ValueStr
		} else {
			b[v.Key] = v.Value
		}
	}
	skills, err := h11Skills(es)
	if err != nil {
		return nil, err
	}
	cfg := &wdslmConfig{}
	for _, s := range append(skills, ref.OverwrittenData.Skills...) {
		if s.PrefabKey == "syncAttackWithSummon" {
			if s.Cooldown > 0 {
				cfg.SyncSummonCooldown = s.Cooldown
			}
			for _, v := range s.Blackboard {
				if v.Key != "fixedValueDamage" || v.ValueStr != "" {
					return nil, fmt.Errorf("wdslm: invalid syncAttackWithSummon %s", v.Key)
				}
				cfg.Fixed = v.Value
			}
		}
	}
	if cfg.Fixed <= 0 {
		return nil, fmt.Errorf("wdslm: invalid fixedValueDamage")
	}

	muls := ParseRuneMuls(st.Runes, st.Difficulty)
	var suicide map[string]any
	childSpec := func(id string, legs []RouteLeg) (SpawnSpec, error) {
		var sp SpawnSpec
		for _, r := range refs {
			if r.ID != id {
				continue
			}
			child, err := lib.At(id, r.Level)
			if err != nil {
				return sp, err
			}
			child, _ = ApplyBBMuls(ApplyAttrMuls(child, muls), muls)
			if id == wdslmID+"_4" {
				suicide = child.TalentBlackboard
			}
			v := viewOf(child, id, r.Level, legs, nil, lib, false)
			err = json.Unmarshal(mustJSON(unitSpecOf(v, 0, nil)), &sp)
			return sp, err
		}
		return sp, fmt.Errorf("wdslm: missing %s", id)
	}
	branchSpec := func(bb map[string]any, prefix, id string) (*wdslmBranch, error) {
		key, _ := bb[prefix+"branch_id"].(string)
		actions := st.Branches[key]
		idx, ok := toFloat(bb[prefix+"action_index"])
		if !ok || idx != math.Trunc(idx) || idx < 0 || idx >= float64(len(actions)) {
			return nil, fmt.Errorf("wdslm: invalid %s[%v]", key, idx)
		}
		a := actions[int(idx)]
		if a.EnemyKey != id || a.Count != 1 || a.PreDelay != 0 || a.RouteIndex < 0 || a.RouteIndex >= len(st.ExtraRoutes) {
			return nil, fmt.Errorf("wdslm: unsupported %s action %v", key, a)
		}
		route := st.ExtraRoutes[a.RouteIndex]
		sp, err := childSpec(id, st.LegsOf(route))
		return &wdslmBranch{Threshold: bbFloat(bb, prefix+"hp_ratio"), Start: route.Start, Child: sp}, err
	}
	if cfg.Mark, err = childSpec(wdslmID+"_4", nil); err != nil {
		return nil, err
	}
	if cfg.Aberration, err = childSpec(victoriaCh12Wdbshd, nil); err != nil {
		return nil, err
	}
	if cfg.Stand, err = branchSpec(b, "P1SummonStand.", wdslmID+"_2"); err != nil {
		return nil, err
	}
	if cfg.Stand.Threshold <= 0 || cfg.Stand.Threshold >= 1 {
		return nil, fmt.Errorf("wdslm: invalid stand threshold")
	}
	if cfg.Suicide, err = branchSpec(suicide, "suicideAndSummon.", wdslmID+"_3"); err != nil {
		return nil, err
	}
	mark, ok := toFloat(b["P1SummonHLevel.hlevel_mark"])
	if !ok || (mark != 0 && mark != 1) {
		return nil, fmt.Errorf("wdslm: invalid hlevel_mark")
	}
	if mark == 1 {
		if cfg.Hard, err = branchSpec(b, "P1SummonHLevel.", wdslmID+"_2"); err != nil {
			return nil, err
		}
		if cfg.Hard.Threshold <= 0 || cfg.Hard.Threshold >= 1 {
			return nil, fmt.Errorf("wdslm: invalid hard threshold")
		}
	}
	return cfg, nil
}

// Keep escort allegiance and damage protection independent of blocking.
func (e *enemy) civilianBlocksDisabled() bool {
	if !e.civilian {
		return false
	}
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	return !ok || st.Kind != "wdfmr" || !st.Unrevealed || e.spec.Unblockable
}

// Stage two begins at 300. Decay can take the unit back into stage one.
type ch12Sight struct {
	elapsed  float64
	progress int
}

func ch12InstigatorActive(ctx *simCtx) bool {
	if ctx.enemies == nil {
		return false
	}
	for _, e := range *ctx.enemies {
		if e != nil && (e.spec.EnemyID == "enemy_1319_wdfmpm" || e.spec.EnemyID == "enemy_1319_wdfmpm_2") && e.alive() && !e.leaked && !e.offMap && (e.blockedBy == nil || !e.blockedBy.alive()) {
			return true
		}
	}
	return false
}

func (st *victoriaEnemyState) detect(ctx *simCtx, e *enemy, aura bool, dt, t float64) {
	e.spec.Unblockable = aura
	if aura && e.blockedBy != nil {
		releaseEnemyBlock(e)
	}
	s := &st.Sight
	s.elapsed += dt
	ticks := int((s.elapsed + 1e-9) * 10)
	if ticks == 0 {
		return
	}
	s.elapsed -= float64(ticks) / 10
	seen := e.blockedBy != nil && e.blockedBy.alive()
	if !seen && ctx.ops != nil {
		x, y := e.cell()
		for _, op := range *ctx.ops {
			if op != nil && op.alive() && inCells(op.targetRange(), [2]int{x, y}) {
				seen = true
				break
			}
		}
	}
	if !seen {
		s.progress = max(0, s.progress-ticks)
		return
	}
	s.progress = min(600, s.progress+2*ticks)
	if s.progress < 600 {
		return
	}
	st.Unrevealed = false
	e.spec.Unblockable = st.Kind == "wdfmr"
	if e.spec.Unblockable {
		releaseEnemyBlock(e)
		return
	}
	e.invincible = false
	e.disguisedNeutral = false
	e.revealAt = t
	if isVictoriaCh12Spy(e.spec.EnemyID) {
		victoriaCh12RevealSpy(ctx, e, getOrInitVictoriaCh12State(ensureVictoriaCh12Ctx(ctx), e), t)
	}
	steamEvent(ctx, t, "victoria_spy_revealed", e.spec.Name)
}

func (victoriaCh12BattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	if cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && op != nil && cs.ForbiddenRedeploy[op.spec.CharID] {
		return ActivityDeployDecision{RejectReason: "变形者集群禁止再部署"}
	}
	return ActivityDeployDecision{}
}

func (cs *victoriaCtxState) finishWdslmMark(ctx *simCtx, op *operator, ef *victoriaOpEffect, t float64) {
	ef.RetreatMarked = false
	if cs.ForbiddenRedeploy == nil {
		cs.ForbiddenRedeploy = map[string]bool{}
	}
	cs.ForbiddenRedeploy[op.spec.CharID] = true
	pos := ch12Tile(op)
	cs.spawnWdslm(ctx, ef.MarkBoss, wdslmID+"_4", &pos, t)
	ef.MarkBoss = nil
}

func ch12Tile(op *operator) [2]float64 {
	return [2]float64{math.RoundToEven(op.cell[0]), math.RoundToEven(op.cell[1])}
}

func (cs *victoriaCtxState) wdslmThreshold(e *enemy, st *victoriaEnemyState, t float64) {
	if !e.alive() || st.Reborn || e.spec.HP <= 0 {
		return
	}
	ctx := e.sim
	c := cs.Cfg.Wdslm
	duration := 0.0
	if st.Phase == 1 {
		threshold := 0.5
		if c != nil && c.Stand != nil {
			threshold = c.Stand.Threshold
		}
		if !st.HalfHP1Triggered && e.hp <= e.spec.HP*threshold {
			st.HalfHP1Triggered = true
			cs.spawnWdslm(ctx, e, wdslmID+"_2", nil, t)
			duration = 2
		}
		if c != nil && c.Hard != nil && !st.HardSummoned && e.hp <= e.spec.HP*c.Hard.Threshold {
			st.HardSummoned = true
			cs.spawnWdslm(ctx, e, wdslmID+"_2", nil, t)
		}
	} else if st.Phase == 2 && !st.HalfHP2Triggered && e.hp <= e.spec.HP*0.5 {
		st.HalfHP2Triggered = true
		duration = 20
		if op := wdslmMarkTarget(ctx, e, t); op != nil {
			ef := cs.opEff(op)
			ef.MarkBoss = e
			ef.RetreatMarked = true
			ef.RetreatMarkAt = t + 15
			steamEvent(ctx, t, "wdslm_mark_retreat", op.spec.Name)
		}
	}
	if duration == 0 {
		return
	}
	e.invincibleUntil = math.Max(e.invincibleUntil, t+duration)
	if ctx.enemies != nil {
		for _, f := range *ctx.enemies {
			if fs, ok := getEnemyActState[victoriaEnemyState](f, mainVictoriaID); ok && fs.IsWdslmFragment && f.alive() && !f.leaked {
				f.invincibleUntil = math.Max(f.invincibleUntil, t+duration)
			}
		}
	}
}

// Only hand-written specs lack the stage's branch and enemy templates.
func (cs *victoriaCtxState) spawnWdslm(ctx *simCtx, boss *enemy, id string, tile *[2]float64, t float64) {
	if ctx.enemies == nil || boss == nil {
		return
	}
	bs, _ := getEnemyActState[victoriaEnemyState](boss, mainVictoriaID)
	pos := boss.position
	sp := SpawnSpec{EnemyID: id, Name: id, HP: boss.spec.HP, MoveSpeed: boss.spec.MoveSpeed}
	event := "wdslm_spawn_fragment"
	var branch *wdslmBranch
	if c := cs.Cfg.Wdslm; c != nil {
		switch id {
		case wdslmID + "_2":
			branch = c.Stand
			if bs != nil && bs.HardSummoned {
				branch = c.Hard
				event = "wdslm_hard_summon"
			}
		case wdslmID + "_3":
			branch = c.Suicide
		case wdslmID + "_4":
			if c.Mark.EnemyID != "" {
				sp = c.Mark
			}
		case victoriaCh12Wdbshd:
			if c.Aberration.EnemyID != "" {
				sp = c.Aberration
			}
		}
	}
	if branch != nil {
		sp = branch.Child
		pos = [2]float64{float64(branch.Start[0]), float64(branch.Start[1])}
	} else {
		if tile != nil {
			pos = *tile
		}
		sp.Legs = victoriaCh12BuildRemainingLegs(boss, pos)
		// A cast can begin during a route wait. Keep only the remaining
		// wait and start the next walk on the sigil, unless a warp intervenes.
		if len(sp.Legs) > 0 && sp.Legs[0].Kind == "wait" {
			sp.Legs[0].Seconds = math.Max(0, sp.Legs[0].Seconds-boss.legU)
			for i := 1; i < len(sp.Legs); i++ {
				leg := &sp.Legs[i]
				if leg.Kind == "wait" {
					continue
				}
				if leg.Kind == "walk" && len(leg.Points) > 1 {
					leg.Points[0] = pos
					leg.Length = legLength(leg.Points)
				}
				break
			}
		}
	}
	if id == victoriaCh12Wdbshd {
		event = "wdslm_spawn_aberration"
	}
	sp.Time = t
	child := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
	ctx.nextEnemyIndex++
	if fs, ok := getEnemyActState[victoriaEnemyState](child, mainVictoriaID); ok && fs.IsWdslmFragment {
		child.hp = boss.hp
		child.invincibleUntil = boss.invincibleUntil
		if bs != nil {
			fs.Phase = bs.Phase
		}
		if id == wdslmID+"_4" {
			fs.FragmentBoss = boss
		}
	}
	*ctx.enemies = append(*ctx.enemies, child)
	steamEvent(ctx, t, event, child.spec.Name)
}

func (cs *victoriaCtxState) tickSigils(ctx *simCtx, e *enemy, st *victoriaEnemyState, dt, t float64) {
	st.SyncSummonAtkCD -= dt
	c := cs.Cfg.Wdslm
	if len(st.Sigils) > 0 && t+1e-9 >= st.DetonateAt {
		damage := 375.0
		if c != nil && c.Fixed > 0 {
			damage = c.Fixed
		}
		for _, pos := range st.Sigils {
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op != nil && op.alive() && victoriaSameOrCross(op.cell, pos) {
						resolveEnemyAttackHits(e, op, *ctx.ops, *ctx.enemies, damage, 1, "MAGIC", 0, t, ctx.verdict)
					}
				}
			}
			cs.spawnWdslm(ctx, e, victoriaCh12Wdbshd, &pos, t)
		}
		st.Sigils = nil
	}
	if st.SyncSummonAtkCD > 1e-9 || len(st.Sigils) > 0 {
		return
	}
	st.SyncSummonAtkCD = 50
	if c != nil && c.SyncSummonCooldown > 0 {
		st.SyncSummonAtkCD = c.SyncSummonCooldown
	}
	st.DetonateAt = t + 6
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op != nil && op.alive() {
				st.Sigils = append(st.Sigils, ch12Tile(op))
				steamEvent(ctx, t, "wdslm_sigil", op.spec.Name)
			}
		}
	}
}
