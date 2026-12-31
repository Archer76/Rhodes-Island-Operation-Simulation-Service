package main

import (
	"math"
	"strings"
)

// enemy_victoria_ch11.go 实现主线第 11 章（淬火尘霾 / Return to Mist）全部 18 名敌人机制运行时（零近似）：
//   1.  enemy_1266_nhapos                  (食腐使徒)
//       — 出场按关卡已处理目标比例 (processed/total) 缩放最大生命/攻击/防御（下限 20%、未结束上限 80%、结束 100%）；
//         存活期间自身半径 1.1 投射【污染秽蚀】（低地 50/s、高地 25/s 真实伤害，同名不叠加）
//   2.  enemy_1267_nhpbr / _2              (萨卡兹枯朽战士 / 组长)
//       — 死亡时（非漏怪）在原地生成半径 2.0、持续 8s 的【污染秽蚀】区域
//   3.  enemy_1268_nhnrs / _2              (萨卡兹枯朽术师 / 组长)
//       — 技能「治愈」(Heallarva，初动 5s / CD 15s)：选择攻击范围(2.2)内生命比例最低且未满血的汲营枯枝(larva)，
//         持续施法 8s 每秒恢复其 2% 最大生命值（可被沉默或硬控打断）
//   4.  enemy_1270_nhstlk / _2             (逐腐兽 / 疯狂的逐腐兽)
//       — 普攻使目标 10s 内每秒受到 100 / 150 点无来源法术伤害（不可致死，重复触发刷新），目标受到治疗后立刻解除
//   5.  enemy_1271_nhkodo / _2             (萨卡兹枯朽吞噬者 / 吸纳者)
//       — 初始形态首次被阻挡且半径 0.7 内存在阻挡者时发动「吞噬」(Devour) 吞噬阻挡者并进入饱腹形态（DEF +700、移速 -30%）；
//         被击倒时（非漏怪）返还被吞噬的干员
//   6.  enemy_1272_nhtank / _2             (萨卡兹枯朽战车 / 尖端萨卡兹枯朽战车)
//       — 被阻挡时近战造成 200% ATK 物理伤害；未阻挡时远程(2.2)仅攻击低地单位造成 100% ATK 物理伤害；
//         技能「秽蚀轰击」(PollutedRangedAtk，攻击回复 spCost=2)：对 2.2 内低地目标造成 100% 物理伤害并在目标位置生成半径 1.7、持续 10s 的【污染秽蚀】
//   7.  enemy_1273_stmgun / _2             (伦蒂尼姆城防自行炮 / 高准度伦蒂尼姆城防自行炮)
//       — 技能「轰炸」(Cannon，初动 10s / CD 25s)：锁定攻击范围(3.0)内生命上限最高的我方单位生成 3×3 炮击区，
//         6s 内每 0.5s 对区内生命比例最高的单位造成 55% ATK 法术伤害（最多 10 次），施法期间免疫失衡/晕眩/冻结/浮空/沉睡
//   8.  enemy_1274_stmram / _2             (蒸汽战车 / 极温蒸汽战车)
//       — 生命值首次低于 50% 时永久进入狂暴(Rage)：移速 +100%、攻速 +100，并永久免疫晕眩/冻结/浮空/沉睡
//   9.  enemy_1275_dwlock / _2             (萨卡兹王庭军术师 / 精锐术师)
//       — 普攻附加 25% ATK 凋亡损伤；技能「死亡之眼」(DeathEye，初动 10s / CD 24s)：锁定范围(2.5)内目标持续施法 8s，
//         每秒造成 40% ATK 法术伤害（沉默反制），施法完成时对目标及周围十字 4 格造成 220% / 200% ATK 凋亡损伤
//   10. enemy_1534_stmkgt2                 (蒸汽骑士S)
//       — 演出用首领：P1 入场立刻损失 100% HP 进入 8s 重生（结束后 0s 无敌进入 P2）；
//         P2 获得 999s 蒸汽增压（移速 +30%、攻速 +200、免疫晕眩/冻结/缴械）、DEF -1400、RES -40；
//         「怒守」(Zantetsuken，spCost=3，持续 8s，蓄力 6.5s 后 3×120% ATK 物理伤害，期间延迟「誓死」)；
//         每损失 50% HP 触发「誓死」(HeroBomb[failure])：8s 升空无敌瞄准，随后 5.5s 内每 0.5s 对生命上限最高者 3×3 内生命比例最高者造成 20% ATK 法术伤害（至多 8 次）

const victoriaCh11ID = "victoria_ch11"

const (
	victoriaCh11Nhapos             = "enemy_1266_nhapos"   // 食腐使徒
	victoriaCh11Nhpbr              = "enemy_1267_nhpbr"    // 萨卡兹枯朽战士
	victoriaCh11Nhpbr2             = "enemy_1267_nhpbr_2"  // 萨卡兹枯朽战士组长
	victoriaCh11Nhnrs              = "enemy_1268_nhnrs"    // 萨卡兹枯朽术师
	victoriaCh11Nhnrs2             = "enemy_1268_nhnrs_2"  // 萨卡兹枯朽术师组长
	victoriaCh11Nhstlk             = "enemy_1270_nhstlk"   // 逐腐兽
	victoriaCh11Nhstlk2            = "enemy_1270_nhstlk_2" // 疯狂的逐腐兽
	victoriaCh11Nhkodo             = "enemy_1271_nhkodo"   // 萨卡兹枯朽吞噬者
	victoriaCh11Nhkodo2            = "enemy_1271_nhkodo_2" // 萨卡兹枯朽吸纳者
	victoriaCh11NhkodoDevourWindup = 25.0 / 30.0           // Spine 3.8.99 Attack_A OnAttack = 25F @ 30fps (0.8333s)
	victoriaCh11Nhtank             = "enemy_1272_nhtank"   // 萨卡兹枯朽战车
	victoriaCh11Nhtank2            = "enemy_1272_nhtank_2" // 尖端萨卡兹枯朽战车
	victoriaCh11Stmgun             = "enemy_1273_stmgun"   // 伦蒂尼姆城防自行炮
	victoriaCh11Stmgun2            = "enemy_1273_stmgun_2" // 高准度伦蒂尼姆城防自行炮
	victoriaCh11Stmram             = "enemy_1274_stmram"   // 蒸汽战车
	victoriaCh11Stmram2            = "enemy_1274_stmram_2" // 极温蒸汽战车
	victoriaCh11Dwlock             = "enemy_1275_dwlock"   // 萨卡兹王庭军术师
	victoriaCh11Dwlock2            = "enemy_1275_dwlock_2" // 萨卡兹王庭军精锐术师
	victoriaCh11Stmkgt2            = "enemy_1534_stmkgt2"  // 蒸汽骑士S
)

func init() {
	registerActivityBattleHook(victoriaCh11BattleHook{})
}

func isVictoriaCh11Nhpbr(id string) bool {
	return id == victoriaCh11Nhpbr || id == victoriaCh11Nhpbr2
}

func isVictoriaCh11Nhnrs(id string) bool {
	return id == victoriaCh11Nhnrs || id == victoriaCh11Nhnrs2
}

func isVictoriaCh11Nhstlk(id string) bool {
	return id == victoriaCh11Nhstlk || id == victoriaCh11Nhstlk2
}

func isVictoriaCh11Nhkodo(id string) bool {
	return id == victoriaCh11Nhkodo || id == victoriaCh11Nhkodo2
}

func isVictoriaCh11Nhtank(id string) bool {
	return id == victoriaCh11Nhtank || id == victoriaCh11Nhtank2
}

func isVictoriaCh11Stmgun(id string) bool {
	return id == victoriaCh11Stmgun || id == victoriaCh11Stmgun2
}

func isVictoriaCh11Stmram(id string) bool {
	return id == victoriaCh11Stmram || id == victoriaCh11Stmram2
}

func isVictoriaCh11Dwlock(id string) bool {
	return id == victoriaCh11Dwlock || id == victoriaCh11Dwlock2
}

func isVictoriaCh11LarvaUnit(e *enemy) bool {
	if e == nil {
		return false
	}
	id := strings.ToLower(e.spec.EnemyID)
	return id == "trap_086_larva" || strings.Contains(id, "larva")
}

// victoriaCh11PollutedZone 表示地面持续存在的【污染秽蚀】区域（战士亡语 / 战车秽蚀轰击）。
type victoriaCh11PollutedZone struct {
	Center [2]float64
	Radius float64
	Rem    float64
	LowDPS float64
	HiDPS  float64
}

// victoriaCh11BleedState 表示逐腐兽施加在干员身上的非致命法术流血状态。
type victoriaCh11BleedState struct {
	DPS float64
	Rem float64
}

type victoriaCh11EnemyState struct {
	// 1. 食腐使徒
	NhaposScaled bool
	NhaposScale  float64

	// 2. 萨卡兹枯朽战士
	PollutedDieTriggered bool

	// 3. 萨卡兹枯朽术师 (Heallarva)
	HealCD      float64
	HealActive  bool
	HealTarget  *enemy
	HealElapsed float64

	// 5. 萨卡兹枯朽吞噬者 (Devour / Stronger)
	Sated         bool
	DevourActive  bool
	DevourTarget  *operator
	DevourElapsed float64
	DevouredOp    *operator
	DevouredHP    float64
	DevouredCell  [2]float64

	// 6. 萨卡兹枯朽战车 (PollutedRangedAtk)
	TankSP int

	// 7. 伦蒂尼姆城防自行炮 (Cannon)
	CannonCD      float64
	CannonActive  bool
	CannonCenter  [2]float64
	CannonElapsed float64
	CannonTickAcc float64
	CannonHits    int
	SavedImm      map[string]bool

	// 8. 蒸汽战车 (Rage)
	Enraged bool

	// 9. 萨卡兹王庭军术师 (DeathEye)
	DeathEyeCD      float64
	DeathEyeActive  bool
	DeathEyeTarget  *operator
	DeathEyeElapsed float64
	DeathEyeTickAcc float64

	// 10. 蒸汽骑士S (enemy_1534_stmkgt2)
	Phase              int
	Reborn             bool
	RebornEl           float64
	BoostRem           float64
	ZantetsuSP         int
	ZantetsuActive     bool
	ZantetsuTarget     *operator
	ZantetsuElapsed    float64
	ZantetsuStruck     bool
	HeroBombNextThr    float64
	HeroBombPending    bool
	HeroBombing        bool
	HeroBombAiming     bool
	HeroBombAimRem     float64
	HeroBombCenter     [2]float64
	HeroBombElapsed    float64
	HeroBombTickAcc    float64
	HeroBombHits       int
	HeroBombSavedImm   map[string]bool
	Stmkgt2InitDropped bool
}

type victoriaCh11CtxState struct {
	Enemies       map[*enemy]*victoriaCh11EnemyState
	PollutedZones []victoriaCh11PollutedZone
	Bleeds        map[*operator]*victoriaCh11BleedState
}

func ensureVictoriaCh11Ctx(ctx *simCtx) *victoriaCh11CtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[victoriaCh11CtxState](ctx, victoriaCh11ID); ok && cs != nil {
		return cs
	}
	cs := &victoriaCh11CtxState{
		Enemies: map[*enemy]*victoriaCh11EnemyState{},
		Bleeds:  map[*operator]*victoriaCh11BleedState{},
	}
	setCtxActState(ctx, victoriaCh11ID, cs)
	return cs
}

func getOrInitVictoriaCh11State(cs *victoriaCh11CtxState, e *enemy) *victoriaCh11EnemyState {
	if cs == nil || e == nil {
		return nil
	}
	st, ok := cs.Enemies[e]
	if ok && st != nil {
		return st
	}
	st = &victoriaCh11EnemyState{}
	switch {
	case isVictoriaCh11Nhnrs(e.spec.EnemyID):
		st.HealCD = 5.0 // initCooldown=5
	case isVictoriaCh11Stmgun(e.spec.EnemyID):
		st.CannonCD = 10.0 // initCooldown=10
	case isVictoriaCh11Dwlock(e.spec.EnemyID):
		st.DeathEyeCD = 10.0 // initCooldown=10
	case e.spec.EnemyID == victoriaCh11Stmkgt2:
		st.Phase = 1
		st.HeroBombNextThr = 0.50
	}
	cs.Enemies[e] = st
	return st
}

func victoriaCh11EnemyHardControlled(e *enemy) bool {
	if e == nil {
		return true
	}
	return e.stunTimer > 0 || e.freezeTimer > 0 || e.sleepTimer > 0 ||
		e.nightmareTimer > 0 || e.isLevitated() || e.isDowned()
}

func victoriaCh11EnemyControlledOrSilenced(e *enemy) bool {
	if e == nil {
		return true
	}
	return e.silenceTimer > 0 || victoriaCh11EnemyHardControlled(e)
}

func victoriaCh11EnsureImmMap(e *enemy) {
	if e.spec.Immunities == nil {
		e.spec.Immunities = map[string]bool{}
	}
}

func victoriaCh11GrantTempImmunities(e *enemy, keys []string) map[string]bool {
	victoriaCh11EnsureImmMap(e)
	saved := make(map[string]bool, len(keys))
	for _, k := range keys {
		saved[k] = e.spec.Immunities[k]
		e.spec.Immunities[k] = true
	}
	return saved
}

func victoriaCh11RestoreImmunities(e *enemy, saved map[string]bool) {
	if e == nil || saved == nil || e.spec.Immunities == nil {
		return
	}
	for k, v := range saved {
		e.spec.Immunities[k] = v
	}
}

func victoriaCh11ApplyOpDamage(ctx *simCtx, op *operator, raw float64, dmgType string, t float64) float64 {
	if op == nil || !op.alive() || raw <= 0 {
		return 0
	}
	var dmg float64
	switch dmgType {
	case "TRUE":
		dmg = raw
	case "MAGIC", "ARTS":
		dmg = resolveDamage(raw, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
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
	dealt := op.takeWithMeta(dmg, dmgType, nil, 0)
	spOnHit(op, dealt)
	if !op.alive() {
		op.deathTime = t
		if ctx != nil && ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "death", Who: op.spec.Name})
		}
	}
	return dealt
}

func victoriaCh11PickHighestMaxHPOp(ctx *simCtx, e *enemy, maxRange, t float64) *operator {
	if ctx == nil || ctx.ops == nil {
		return nil
	}
	var best *operator
	bestMaxHP := -1.0
	for _, op := range *ctx.ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		if maxRange > 0 && math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) > maxRange+1e-9 {
			continue
		}
		mh := op.maxHP()
		if best == nil || mh > bestMaxHP || (mh == bestMaxHP && higherEnemyPriority(op, best)) {
			best = op
			bestMaxHP = mh
		}
	}
	return best
}

func victoriaCh11PickHighestHPRatioIn3x3(ctx *simCtx, e *enemy, center [2]float64, t float64) *operator {
	if ctx == nil || ctx.ops == nil {
		return nil
	}
	var best *operator
	bestRatio := -1.0
	for _, op := range *ctx.ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		if !victoriaIn3x3(op.cell, center) {
			continue
		}
		mh := op.maxHP()
		if mh <= 0 {
			continue
		}
		ratio := op.hp / mh
		if best == nil || ratio > bestRatio || (ratio == bestRatio && higherEnemyPriority(op, best)) {
			best = op
			bestRatio = ratio
		}
	}
	return best
}

// victoriaCh11ComputeNhaposScale 按食腐使徒机制计算出生缩放系数：
// processed / total，下限 0.20，未结束上限 0.80，已全部处理则为 1.00。
func victoriaCh11ComputeNhaposScale(ctx *simCtx, self *enemy) float64 {
	if ctx == nil {
		return 1.0
	}
	total := 0
	if ctx.spec != nil && len(ctx.spec.Spawns) > 0 {
		total = len(ctx.spec.Spawns)
	} else if ctx.enemies != nil {
		total = len(*ctx.enemies)
	}
	if total <= 0 {
		return 1.0
	}
	processed := 0
	if ctx.enemies != nil {
		for _, other := range *ctx.enemies {
			if other == nil || other == self || (ctx.h11 != nil && other.index >= total) {
				continue
			}
			if !other.alive() || other.leaked {
				processed++
			}
		}
	}
	if ctx.verdict != nil {
		if v := ctx.verdict.Kills + ctx.verdict.Leaks; v > processed {
			processed = v
		}
	}
	if processed >= total {
		return 1.0
	}
	ratio := float64(processed) / float64(total)
	if ratio < 0.20 {
		ratio = 0.20
	}
	if ratio > 0.80 {
		ratio = 0.80
	}
	return ratio
}

func victoriaCh11StartStmkgt2Reborn(e *enemy, st *victoriaCh11EnemyState, t float64) {
	st.Reborn = true
	st.RebornEl = 0
	e.hp = 1
	e.invincible = true
	releaseEnemyBlock(e)
	if e.sim != nil && e.sim.verdict != nil {
		e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
			T: t, Kind: "ch11_stmkgt2_reborn_start", Who: e.spec.Name,
		})
	}
}

func victoriaCh11StartStmkgt2HeroBomb(e *enemy, st *victoriaCh11EnemyState, t float64) {
	st.HeroBombPending = false
	st.HeroBombing = true
	st.HeroBombAiming = true
	st.HeroBombAimRem = 8.0
	st.HeroBombElapsed = 0
	st.HeroBombTickAcc = 0
	st.HeroBombHits = 0
	e.invincible = true
	e.spec.IsFlying = true
	releaseEnemyBlock(e)
	st.HeroBombSavedImm = victoriaCh11GrantTempImmunities(e, []string{"stunImmune", "frozenImmune", "unmovableImmune"})
	if e.sim != nil && e.sim.verdict != nil {
		e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
			T: t, Kind: "ch11_stmkgt2_herobomb_ascend", Who: e.spec.Name,
		})
	}
}

func victoriaCh11ActivateStmramRage(e *enemy, st *victoriaCh11EnemyState, t float64) {
	if st.Enraged {
		return
	}
	st.Enraged = true
	victoriaCh11EnsureImmMap(e)
	e.spec.Immunities["stunImmune"] = true
	e.spec.Immunities["frozenImmune"] = true
	e.spec.Immunities["levitateImmune"] = true
	e.spec.Immunities["sleepImmune"] = true
	e.stunTimer = 0
	e.freezeTimer = 0
	e.levitateTimer = 0
	e.sleepTimer = 0
	if e.sim != nil && e.sim.verdict != nil {
		e.sim.verdict.Events = append(e.sim.verdict.Events, Event{
			T: t, Kind: "ch11_stmram_rage", Who: e.spec.Name,
		})
	}
}

// =========================================================================
// ActivityBattleHook 实现
// =========================================================================

type victoriaCh11BattleHook struct{}

func (victoriaCh11BattleHook) ActivityID() string { return victoriaCh11ID }

func (victoriaCh11BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureVictoriaCh11Ctx(ctx)
}

func (victoriaCh11BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs := ensureVictoriaCh11Ctx(e.sim)
	id := e.spec.EnemyID

	switch {
	case isVictoriaCh11Nhtank(id) && e.sim.h11 != nil:
		getOrInitVictoriaCh11State(cs, e).TankSP = e.sim.h11.cfg.TankInitial
	case id == victoriaCh11Nhapos:
		st := getOrInitVictoriaCh11State(cs, e)
		if !st.NhaposScaled {
			scale := victoriaCh11ComputeNhaposScale(e.sim, e)
			st.NhaposScaled = true
			st.NhaposScale = scale
			e.spec.HP *= scale
			e.hp = e.spec.HP
			e.spec.ATK *= scale
			e.spec.DEF *= scale
		}

	case isVictoriaCh11Nhnrs(id), isVictoriaCh11Stmgun(id), isVictoriaCh11Dwlock(id):
		getOrInitVictoriaCh11State(cs, e)

	case id == victoriaCh11Stmkgt2:
		// 接管蒸汽骑士S，避免 mainVictoriaBattleHook 套用 enemy_1533_stmkgt 的参数
		if e.customAct != nil {
			delete(e.customAct, mainVictoriaID)
		}
		st := getOrInitVictoriaCh11State(cs, e)
		if !st.Stmkgt2InitDropped {
			st.Stmkgt2InitDropped = true
			t := 0.0
			if e.sim.time != nil {
				t = *e.sim.time
			}
			// P1 入场立即损失 100% HP 并进入 8s 重生
			victoriaCh11StartStmkgt2Reborn(e, st, t)
		}
	}
}

func (victoriaCh11BattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	cs, ok := getCtxActState[victoriaCh11CtxState](e.sim, victoriaCh11ID)
	if !ok || cs == nil {
		return false
	}
	st := cs.Enemies[e]
	if st == nil {
		return false
	}
	switch {
	case isVictoriaCh11Nhnrs(e.spec.EnemyID):
		return st.HealActive
	case isVictoriaCh11Nhkodo(e.spec.EnemyID):
		return st.DevourActive
	case isVictoriaCh11Stmgun(e.spec.EnemyID):
		return st.CannonActive
	case isVictoriaCh11Dwlock(e.spec.EnemyID):
		return st.DeathEyeActive
	case e.spec.EnemyID == victoriaCh11Stmkgt2:
		return st.Reborn || st.ZantetsuActive || st.HeroBombing
	}
	return false
}

func (victoriaCh11BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 1.0
	}
	cs, ok := getCtxActState[victoriaCh11CtxState](e.sim, victoriaCh11ID)
	if !ok || cs == nil {
		return 1.0
	}
	st := cs.Enemies[e]
	if st == nil {
		return 1.0
	}
	switch {
	case isVictoriaCh11Nhkodo(e.spec.EnemyID):
		if st.Sated {
			return 0.70 // Stronger.move_speed = -0.3 (-30%)
		}
	case isVictoriaCh11Stmram(e.spec.EnemyID):
		if st.Enraged {
			return 2.00 // Rage.move_speed = +1 (+100%)
		}
	case e.spec.EnemyID == victoriaCh11Stmkgt2:
		if st.Phase == 2 && st.BoostRem > 0 {
			return 1.30 // reborn.move_speed = +0.3 (+30%)
		}
	}
	return 1.0
}

func (victoriaCh11BattleHook) EnemyAspdDelta(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[victoriaCh11CtxState](e.sim, victoriaCh11ID)
	if !ok || cs == nil {
		return 0
	}
	st := cs.Enemies[e]
	if st == nil {
		return 0
	}
	switch {
	case isVictoriaCh11Stmram(e.spec.EnemyID):
		if st.Enraged {
			return 100.0 // Rage.attack_speed = +100
		}
	case e.spec.EnemyID == victoriaCh11Stmkgt2:
		if st.Phase == 2 && st.BoostRem > 0 {
			return 200.0 // reborn.attack_speed = +200
		}
	}
	return 0
}

func (victoriaCh11BattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !e.alive() || e.sim == nil {
		return 0, 0, 0, 0
	}
	cs, ok := getCtxActState[victoriaCh11CtxState](e.sim, victoriaCh11ID)
	if !ok || cs == nil {
		return 0, 0, 0, 0
	}
	st := cs.Enemies[e]
	if st == nil {
		return 0, 0, 0, 0
	}
	switch {
	case isVictoriaCh11Nhkodo(e.spec.EnemyID):
		if st.Sated {
			defDelta += 700.0 // Stronger.def = +700
		}
	case e.spec.EnemyID == victoriaCh11Stmkgt2:
		if st.Phase == 2 {
			defDelta -= 1400.0 // reborn.def = -1400
			resDelta -= 40.0   // reborn.magic_resistance = -40
		}
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (victoriaCh11BattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || op == nil {
		return true
	}
	// 6. 萨卡兹枯朽战车：未被阻挡时只攻击低地单位（高台 BlockCnt <= 0 不可作为目标）
	if isVictoriaCh11Nhtank(e.spec.EnemyID) && e.blockedBy == nil {
		return !ch11Highland(e.sim, op)
	}
	return true
}

func (victoriaCh11BattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil {
		return 1.0
	}
	// 6. 萨卡兹枯朽战车：被阻挡时近战攻击造成 200% ATK 物理伤害
	if isVictoriaCh11Nhtank(e.spec.EnemyID) && e.blockedBy != nil {
		return 2.0
	}
	return 1.0
}

func (victoriaCh11BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	cs := ensureVictoriaCh11Ctx(e.sim)
	st := getOrInitVictoriaCh11State(cs, e)
	id := e.spec.EnemyID

	switch {
	case isVictoriaCh11Nhnrs(id):
		return st.HealActive

	case isVictoriaCh11Nhkodo(id):
		return st.DevourActive

	case isVictoriaCh11Stmgun(id):
		return st.CannonActive

	case isVictoriaCh11Dwlock(id):
		return st.DeathEyeActive

	case isVictoriaCh11Nhtank(id):
		if op == nil || !op.alive() {
			return false
		}
		// 秽蚀轰击 (PollutedRangedAtk, spCost=2)：SP 满且目标在 2.2 格内低地时释放
		if st.TankSP >= 2 && !ch11Highland(e.sim, op) && math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 2.2+1e-9 {
			st.TankSP = 0
			p := ch11Pollution{50, 25}
			if e.sim.h11 != nil {
				p = e.sim.h11.cfg.Tank
			}
			// The damage and zone have separate catalog entries. Only the
			// damaging shell is adjustable and eliminatable.
			dest, atk := op.cell, e.atk()
			damage := func(hitT float64, _ *Verdict) { victoriaCh11ApplyOpDamage(e.sim, op, atk, "PHYSICAL", hitT) }
			zone := func(float64, *Verdict) {
				cs.PollutedZones = append(cs.PollutedZones, victoriaCh11PollutedZone{
					Center: dest,
					Radius: 1.7,
					Rem:    10.0,
					LowDPS: p.Low, HiDPS: p.High,
				})
			}
			if !spawnEnemySkillProjectile(e.sim, e, op, dest, false, "PollutedRangedAtk/Attack", "projectile_enemy_nhtank", e.spec.Name, t, damage) {
				damage(t, verdict)
			}
			if !spawnEnemySkillProjectile(e.sim, e, nil, dest, true, "AttackPolluted", "projectile_enemy_nhtank_polluted", e.spec.Name, t, zone) {
				zone(t, verdict)
			}
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "ch11_nhtank_polluted_atk", Who: e.spec.Name,
				})
			}
			return true
		}
		// 常规普攻（近战 200% 或远程 100%）累计 1 点 SP
		st.TankSP++
		return false

	case id == victoriaCh11Stmkgt2:
		if st.Reborn || st.ZantetsuActive || st.HeroBombing {
			return true
		}
		if op == nil || !op.alive() {
			return false
		}
		// 怒守 (Zantetsuken, spCost=3)：每第 3 次攻击进入 8s 技能态，6.5s 蓄力后造成 3×120% ATK 物理伤害
		st.ZantetsuSP++
		if st.ZantetsuSP >= 3 {
			st.ZantetsuSP = 0
			st.ZantetsuActive = true
			st.ZantetsuTarget = op
			st.ZantetsuElapsed = 0
			st.ZantetsuStruck = false
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "ch11_stmkgt2_zantetsuken_start", Who: e.spec.Name,
				})
			}
			return true
		}
	}
	return false
}

func (victoriaCh11BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || op == nil || !op.alive() || e.sim == nil {
		return
	}
	id := e.spec.EnemyID

	// 4. 逐腐兽 / 疯狂的逐腐兽：普攻附加 10s 100 / 150 DPS 非致命法术流血，受治疗立刻解除
	if isVictoriaCh11Nhstlk(id) {
		cs := ensureVictoriaCh11Ctx(e.sim)
		dps := 100.0
		if id == victoriaCh11Nhstlk2 {
			dps = 150.0
		}
		if cur, ok := cs.Bleeds[op]; ok && cur != nil {
			if dps > cur.DPS {
				cur.DPS = dps
			}
			cur.Rem = 10.0
		} else {
			cs.Bleeds[op] = &victoriaCh11BleedState{
				DPS: dps,
				Rem: 10.0,
			}
		}
		return
	}

	// 9. 萨卡兹王庭军术师 / 精锐术师：普攻附加 25% ATK 凋亡损伤
	if isVictoriaCh11Dwlock(id) {
		op.applyElementDamage(elemDark, e.atk()*0.25, t)
	}
}

func (victoriaCh11BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || e.sim == nil || amount <= 0 {
		return amount
	}
	if e.spec.EnemyID != victoriaCh11Stmkgt2 {
		return amount
	}
	cs := ensureVictoriaCh11Ctx(e.sim)
	st := getOrInitVictoriaCh11State(cs, e)
	if st.Reborn || st.HeroBombing {
		return 0
	}
	if st.Phase == 1 && amount >= e.hp {
		t := 0.0
		if e.sim.time != nil {
			t = *e.sim.time
		}
		victoriaCh11StartStmkgt2Reborn(e, st, t)
		return 0
	}
	return amount
}

func (victoriaCh11BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	return amount
}

func (victoriaCh11BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || e.sim == nil || dealt <= 0 {
		return
	}
	id := e.spec.EnemyID
	cs := ensureVictoriaCh11Ctx(e.sim)

	// 8. 蒸汽战车 / 极温蒸汽战车：HP 首次低于 50% 永久狂暴
	if isVictoriaCh11Stmram(id) && e.spec.HP > 0 && e.hp < e.spec.HP*0.50 {
		st := getOrInitVictoriaCh11State(cs, e)
		victoriaCh11ActivateStmramRage(e, st, t)
		return
	}

	// 10. 蒸汽骑士S：P2 每损失 50% 最大生命值触发「誓死」(HeroBomb[failure])
	if id == victoriaCh11Stmkgt2 && e.spec.HP > 0 {
		st := getOrInitVictoriaCh11State(cs, e)
		if st.Phase == 2 && !st.Reborn && !st.HeroBombing && st.HeroBombNextThr > 0 && e.hp <= e.spec.HP*st.HeroBombNextThr {
			st.HeroBombNextThr = 0 // 单次 50% 阈值（P2 满血 100% -> 50%）
			if st.ZantetsuActive {
				st.HeroBombPending = true
			} else {
				victoriaCh11StartStmkgt2HeroBomb(e, st, t)
			}
		}
	}
}

func (victoriaCh11BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	cs := ensureVictoriaCh11Ctx(ctx)
	st := getOrInitVictoriaCh11State(cs, e)
	id := e.spec.EnemyID

	// 2. 萨卡兹枯朽战士 / 组长：被击倒时（非漏怪）释放半径 2.0、持续 8s 的【污染秽蚀】
	if isVictoriaCh11Nhpbr(id) && !e.leaked && !st.PollutedDieTriggered {
		st.PollutedDieTriggered = true
		p := ch11Pollution{50, 25}
		if ctx.h11 != nil {
			p = ctx.h11.cfg.Warrior
		}
		cs.PollutedZones = append(cs.PollutedZones, victoriaCh11PollutedZone{
			Center: e.position,
			Radius: 2.0,
			Rem:    8.0,
			LowDPS: p.Low, HiDPS: p.High,
		})
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "ch11_nhpbr_polluted_die", Who: e.spec.Name,
			})
		}
		return
	}

	// 5. 萨卡兹枯朽吞噬者 / 吸纳者：被击倒时（非漏怪）返还被吞噬的干员
	if isVictoriaCh11Nhkodo(id) && !e.leaked && st.DevouredOp != nil {
		op := st.DevouredOp
		st.DevouredOp = nil
		op.retreated = false
		if st.DevouredHP > 0 {
			op.hp = math.Min(op.maxHP(), st.DevouredHP)
		} else {
			op.hp = op.maxHP()
		}
		op.cell = st.DevouredCell
		if ctx.onField != nil && op.spec.CharID != "" {
			ctx.onField[op.spec.CharID] = op
		}
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "ch11_nhkodo_release", Who: op.spec.Name,
			})
		}
	}
}

func (victoriaCh11BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureVictoriaCh11Ctx(ctx)

	// ---- 1. 逐腐兽非致命法术流血结算（受治疗立刻解除）----
	for op, bl := range cs.Bleeds {
		if op == nil || !op.alive() {
			delete(cs.Bleeds, op)
			continue
		}
		step := math.Min(dt, bl.Rem)
		if step > 0 {
			raw := bl.DPS * step
			dmg := resolveDamage(raw, "MAGIC", 1.0, op.defense(), op.res(), 0)
			if csVic, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && csVic != nil {
				dmg = csVic.absorbOpBarrier(op, dmg)
			}
			// 不可致死：保留至少 1 点生命值
			if op.hp > 1.0 && dmg > 0 {
				capped := math.Min(dmg, op.hp-1.0)
				if capped > 0 {
					op.takeWithMeta(capped, "MAGIC", nil, 0)
				}
			}
		}
		bl.Rem -= dt
		if bl.Rem <= 1e-9 {
			delete(cs.Bleeds, op)
		}
	}

	// ---- 2. 统一按非叠加口径结算【污染秽蚀】伤害，再推进并清理到期区域 ----
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			lowDmg, hiDmg := 0.0, 0.0
			aura := ch11Pollution{50, 25}
			if ctx.h11 != nil {
				lowDmg, hiDmg = ctx.h11.larvaExposure(op.cell, dt)
				aura = ctx.h11.cfg.Apostle
			}
			// 检查地面污染区域（按本帧有效持续时间 min(dt, z.Rem) 结算）
			for i := range cs.PollutedZones {
				z := cs.PollutedZones[i]
				if z.Rem <= 1e-9 {
					continue
				}
				if math.Hypot(op.cell[0]-z.Center[0], op.cell[1]-z.Center[1]) <= z.Radius+1e-9 {
					step := math.Min(dt, z.Rem)
					if d := z.LowDPS * step; d > lowDmg {
						lowDmg = d
					}
					if d := z.HiDPS * step; d > hiDmg {
						hiDmg = d
					}
				}
			}
			// 检查存活食腐使徒 (enemy_1266_nhapos) 自身 1.1 半径光环
			if ctx.enemies != nil {
				for _, e := range *ctx.enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.EnemyID != victoriaCh11Nhapos {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 1.1+1e-9 {
						if d := aura.Low * dt; d > lowDmg {
							lowDmg = d
						}
						if d := aura.High * dt; d > hiDmg {
							hiDmg = d
						}
						break
					}
				}
			}
			// 同名效果不叠加：每名干员每帧至多结算一次（低地 50/s，高地 25/s 真实伤害）
			dmg := lowDmg
			if ch11Highland(ctx, op) {
				dmg = hiDmg
			}
			if dmg > 0 {
				victoriaCh11ApplyOpDamage(ctx, op, dmg, "TRUE", t)
			}
		}
	}
	if len(cs.PollutedZones) > 0 {
		kept := cs.PollutedZones[:0]
		for i := range cs.PollutedZones {
			z := cs.PollutedZones[i]
			z.Rem -= dt
			if z.Rem > 1e-9 {
				kept = append(kept, z)
			}
		}
		cs.PollutedZones = kept
	}

	if ctx.enemies == nil {
		return
	}

	// ---- 3. 逐敌人推进个体技能与状态 ----
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		id := e.spec.EnemyID
		switch {
		case isVictoriaCh11Nhnrs(id):
			tickVictoriaCh11Nhnrs(ctx, cs, e, dt, t)
		case isVictoriaCh11Nhkodo(id):
			tickVictoriaCh11Nhkodo(ctx, cs, e, dt, t)
		case isVictoriaCh11Stmgun(id):
			tickVictoriaCh11Stmgun(ctx, cs, e, dt, t)
		case isVictoriaCh11Stmram(id):
			if e.spec.HP > 0 && e.hp < e.spec.HP*0.50 {
				st := getOrInitVictoriaCh11State(cs, e)
				victoriaCh11ActivateStmramRage(e, st, t)
			}
		case isVictoriaCh11Dwlock(id):
			tickVictoriaCh11Dwlock(ctx, cs, e, dt, t)
		case id == victoriaCh11Stmkgt2:
			tickVictoriaCh11Stmkgt2(ctx, cs, e, dt, t)
		}
	}
}

func tickVictoriaCh11Nhnrs(ctx *simCtx, cs *victoriaCh11CtxState, e *enemy, dt, t float64) {
	st := getOrInitVictoriaCh11State(cs, e)
	rng := e.spec.AttackRange
	if rng <= 0 {
		rng = 2.2
	}
	if st.HealActive {
		if victoriaCh11EnemyControlledOrSilenced(e) || st.HealTarget == nil || !st.HealTarget.alive() ||
			st.HealTarget.hp >= st.HealTarget.spec.HP-1e-9 ||
			math.Hypot(st.HealTarget.position[0]-e.position[0], st.HealTarget.position[1]-e.position[1]) > rng+1e-9 {
			st.HealActive = false
			st.HealTarget = nil
			st.HealCD = 15.0
			return
		}
		step := math.Min(dt, 8.0-st.HealElapsed)
		if step > 0 {
			healAmt := st.HealTarget.spec.HP * 0.02 * step
			st.HealTarget.hp = math.Min(st.HealTarget.spec.HP, st.HealTarget.hp+healAmt)
		}
		st.HealElapsed += dt
		if st.HealElapsed >= 8.0-1e-9 {
			st.HealActive = false
			st.HealTarget = nil
			st.HealCD = 15.0
		}
		return
	}

	st.HealCD -= dt
	if st.HealCD > 1e-9 || victoriaCh11EnemyControlledOrSilenced(e) {
		return
	}
	// 选择攻击范围内生命比例最低且未满血的汲营枯枝 (larva)
	var best *enemy
	bestRatio := 2.0
	for _, other := range *ctx.enemies {
		if other == nil || !other.alive() || !isVictoriaCh11LarvaUnit(other) || other.spec.HP <= 0 || other.hp >= other.spec.HP-1e-9 {
			continue
		}
		if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) > rng+1e-9 {
			continue
		}
		ratio := other.hp / other.spec.HP
		if best == nil || ratio < bestRatio-1e-9 || (math.Abs(ratio-bestRatio) <= 1e-9 && other.index < best.index) {
			best = other
			bestRatio = ratio
		}
	}
	if best != nil {
		st.HealActive = true
		st.HealTarget = best
		st.HealElapsed = 0
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "ch11_nhnrs_heallarva", Who: e.spec.Name,
			})
		}
	}
}

func tickVictoriaCh11Nhkodo(ctx *simCtx, cs *victoriaCh11CtxState, e *enemy, dt, t float64) {
	st := getOrInitVictoriaCh11State(cs, e)
	if st.Sated {
		st.DevourActive = false
		st.DevourTarget = nil
		st.DevourElapsed = 0
		return
	}
	if e.blockedBy == nil || !e.blockedBy.alive() || victoriaCh11EnemyHardControlled(e) {
		st.DevourActive = false
		st.DevourTarget = nil
		st.DevourElapsed = 0
		return
	}
	op := e.blockedBy
	if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) > 0.7+1e-9 {
		st.DevourActive = false
		st.DevourTarget = nil
		st.DevourElapsed = 0
		return
	}
	if !st.DevourActive || st.DevourTarget != op {
		st.DevourActive = true
		st.DevourTarget = op
		st.DevourElapsed = 0
	}
	st.DevourElapsed += dt
	if st.DevourElapsed < victoriaCh11NhkodoDevourWindup-1e-9 {
		return
	}
	// Attack_A OnAttack (25F / 30fps): 吞噬阻挡者并进入饱腹形态 (DEF +700, 移速 -30%)
	st.DevourActive = false
	st.DevourTarget = nil
	st.DevourElapsed = 0
	st.Sated = true
	st.DevouredOp = op
	st.DevouredHP = op.hp
	st.DevouredCell = op.cell
	e.attackTimer = 0
	e.attackClock.Reset()
	releaseEnemyBlock(e)
	op.retreat()
	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{
			T: t, Kind: "ch11_nhkodo_devour", Who: op.spec.Name,
		})
	}
}

func tickVictoriaCh11Stmgun(ctx *simCtx, cs *victoriaCh11CtxState, e *enemy, dt, t float64) {
	st := getOrInitVictoriaCh11State(cs, e)
	if st.CannonActive {
		st.CannonElapsed += dt
		st.CannonTickAcc += dt
		for st.CannonTickAcc >= 0.5-1e-9 && st.CannonHits < 10 {
			st.CannonTickAcc -= 0.5
			if tgt := victoriaCh11PickHighestHPRatioIn3x3(ctx, e, st.CannonCenter, t); tgt != nil {
				victoriaCh11ApplyOpDamage(ctx, tgt, e.atk()*0.55, "MAGIC", t)
				st.CannonHits++
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "ch11_stmgun_cannon_hit", Who: tgt.spec.Name,
					})
				}
			}
		}
		if st.CannonElapsed >= 6.0-1e-9 || st.CannonHits >= 10 {
			st.CannonActive = false
			st.CannonCD = 25.0
			victoriaCh11RestoreImmunities(e, st.SavedImm)
			st.SavedImm = nil
		}
		return
	}

	st.CannonCD -= dt
	if st.CannonCD > 1e-9 || victoriaCh11EnemyHardControlled(e) {
		return
	}
	rng := e.spec.AttackRange
	if rng <= 0 {
		rng = 3.0
	}
	if anchor := victoriaCh11PickHighestMaxHPOp(ctx, e, rng, t); anchor != nil {
		st.CannonActive = true
		st.CannonCenter = anchor.cell
		st.CannonElapsed = 0
		st.CannonTickAcc = 0
		st.CannonHits = 0
		st.SavedImm = victoriaCh11GrantTempImmunities(e, []string{
			"unbalancedImmune", "stunImmune", "frozenImmune", "levitateImmune", "sleepImmune",
		})
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "ch11_stmgun_cannon_start", Who: e.spec.Name,
			})
		}
	}
}

func tickVictoriaCh11Dwlock(ctx *simCtx, cs *victoriaCh11CtxState, e *enemy, dt, t float64) {
	st := getOrInitVictoriaCh11State(cs, e)
	rng := e.spec.AttackRange
	if rng <= 0 {
		rng = 2.5
	}
	if st.DeathEyeActive {
		// 技能期间持有沉默反制，仅硬控或目标阵亡打断
		if victoriaCh11EnemyHardControlled(e) || st.DeathEyeTarget == nil || !st.DeathEyeTarget.alive() {
			st.DeathEyeActive = false
			st.DeathEyeTarget = nil
			st.DeathEyeCD = 24.0
			return
		}
		st.DeathEyeElapsed += dt
		st.DeathEyeTickAcc += dt
		for st.DeathEyeTickAcc >= 1.0-1e-9 {
			st.DeathEyeTickAcc -= 1.0
			if st.DeathEyeTarget != nil && st.DeathEyeTarget.alive() {
				victoriaCh11ApplyOpDamage(ctx, st.DeathEyeTarget, e.atk()*0.40, "MAGIC", t)
			}
		}
		if st.DeathEyeElapsed >= 8.0-1e-9 {
			target := st.DeathEyeTarget
			st.DeathEyeActive = false
			st.DeathEyeTarget = nil
			st.DeathEyeCD = 24.0
			if target != nil && target.alive() && ctx.ops != nil {
				epRatio := 2.2
				if e.spec.EnemyID == victoriaCh11Dwlock2 {
					epRatio = 2.0
				}
				epDmg := e.atk() * epRatio
				for _, op := range *ctx.ops {
					if op != nil && op.alive() && victoriaSameOrCross(op.cell, target.cell) {
						op.applyElementDamage(elemDark, epDmg, t)
					}
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "ch11_dwlock_deatheye_finish", Who: e.spec.Name,
					})
				}
			}
		}
		return
	}

	st.DeathEyeCD -= dt
	if ctx.ops == nil || st.DeathEyeCD > 1e-9 || victoriaCh11EnemyControlledOrSilenced(e) {
		return
	}
	if targets := chapterTargets(e, *ctx.ops, rng, t); len(targets) > 0 {
		tgt := targets[0]
		st.DeathEyeActive = true
		st.DeathEyeTarget = tgt
		st.DeathEyeElapsed = 0
		st.DeathEyeTickAcc = 0
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{
				T: t, Kind: "ch11_dwlock_deatheye_start", Who: e.spec.Name,
			})
		}
	}
}

func tickVictoriaCh11Stmkgt2(ctx *simCtx, cs *victoriaCh11CtxState, e *enemy, dt, t float64) {
	st := getOrInitVictoriaCh11State(cs, e)

	// 1. P1 -> P2 重生 (8s, 结束后 0s 无敌)
	if st.Reborn {
		st.RebornEl += dt
		if st.RebornEl >= 8.0-1e-9 {
			st.Reborn = false
			st.Phase = 2
			st.BoostRem = 999.0
			st.HeroBombNextThr = 0.50
			e.invincible = false
			e.hp = e.spec.HP
			victoriaCh11EnsureImmMap(e)
			e.spec.Immunities["stunImmune"] = true
			e.spec.Immunities["frozenImmune"] = true
			e.spec.Immunities["disarmedCombatImmune"] = true
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "ch11_stmkgt2_p2_enter", Who: e.spec.Name,
				})
			}
		}
		return
	}

	if st.Phase == 2 && st.BoostRem > 0 {
		st.BoostRem = math.Max(0, st.BoostRem-dt)
	}

	// 2. 誓死 HeroBomb[failure]：8s 瞄准 -> 5.5s 内每 0.5s 轰炸（至多 8 次，20% ATK 法伤）
	if st.HeroBombing {
		if st.HeroBombAiming {
			st.HeroBombAimRem -= dt
			if st.HeroBombAimRem <= 1e-9 {
				st.HeroBombAiming = false
				if anchor := victoriaCh11PickHighestMaxHPOp(ctx, e, 0, t); anchor != nil {
					st.HeroBombCenter = anchor.cell
				} else {
					st.HeroBombCenter = e.position
				}
			}
			return
		}
		st.HeroBombElapsed += dt
		st.HeroBombTickAcc += dt
		for st.HeroBombTickAcc >= 0.5-1e-9 && st.HeroBombHits < 8 {
			st.HeroBombTickAcc -= 0.5
			if tgt := victoriaCh11PickHighestHPRatioIn3x3(ctx, e, st.HeroBombCenter, t); tgt != nil {
				victoriaCh11ApplyOpDamage(ctx, tgt, e.atk()*0.20, "MAGIC", t)
				st.HeroBombHits++
			}
		}
		if st.HeroBombElapsed >= 5.5-1e-9 || st.HeroBombHits >= 8 {
			st.HeroBombing = false
			e.invincible = false
			e.spec.IsFlying = false
			victoriaCh11RestoreImmunities(e, st.HeroBombSavedImm)
			st.HeroBombSavedImm = nil
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "ch11_stmkgt2_herobomb_land", Who: e.spec.Name,
				})
			}
		}
		return
	}

	// 3. 怒守 Zantetsuken：持续 8s，蓄力 6.5s 后造成 3×120% ATK 物理伤害，结束时若积压「誓死」则立刻释放
	if st.ZantetsuActive {
		st.ZantetsuElapsed += dt
		if !st.ZantetsuStruck && st.ZantetsuElapsed >= 6.5-1e-9 {
			st.ZantetsuStruck = true
			if st.ZantetsuTarget != nil && st.ZantetsuTarget.alive() {
				for i := 0; i < 3 && st.ZantetsuTarget.alive(); i++ {
					victoriaCh11ApplyOpDamage(ctx, st.ZantetsuTarget, e.atk()*1.20, "PHYSICAL", t)
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{
						T: t, Kind: "ch11_stmkgt2_zantetsuken_hit", Who: e.spec.Name,
					})
				}
			}
		}
		if st.ZantetsuElapsed >= 8.0-1e-9 {
			st.ZantetsuActive = false
			st.ZantetsuTarget = nil
			if st.HeroBombPending {
				victoriaCh11StartStmkgt2HeroBomb(e, st, t)
			}
		}
	}
}
