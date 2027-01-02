package main

import (
	"math"
	"strings"
)

// --- Logos Runtime ---

// logos_runtime.go：逻各斯（char_4133_logos）在主战斗循环里的状态与机制内核。
//
// 分工：
//
//   - `logos_spec.go`   只存 gamedata 原文（证据链）；
//   - `logos_config.go` 把原文解析成强类型字段（黑板书）；
//   - **本文件**是运行期：天赋二「剜魂具辞」的减益、技能一「殁亡」的斩杀、
//     技能二「提喻」的锁定多段伤害与减速、技能三「延异视阈」的多目标与范围；
//   - `logos_sim_tick.go` 是帧内驱动（`logosTick`）。
//
// ⚠ **不做近似、不掷骰子**。本文件里没有任何 `rand`：判决要可重复，所以凡
// 「随机目标」一律落成**确定性次序**，并把该口径登记进 `Unresolved` 待证。
//
// ⚠ 概率类机制（第一天赋「语汇演化」的 `prob`）属 roadmap 第六节 **V-2**
// 「概率机制的结果语义」待裁定项，**不折成期望值**，在 `mechanism_gaps.go`
// 里作为具名 Gap 拒判——这条是项目记录 2026-10-24 的裁定，不是本文件的选择。

// LogosBattleState 是一名场上逻各斯的可变状态。
//
// 它只装**跨帧**的东西：技能档位的静态数值留在 `Config` 里（部署时解一次），
// 逐帧变化的锁定目标、层数与计时器在这里。
type LogosBattleState struct {
	Config *LogosRuntimeConfig

	// ---- 技能二「提喻」的锁定状态 ----
	// Locked 是当前锁定的目标。**同一帧内不重选**：正文写「锁定」，
	// 每次出手都重挑会让层数永远回到 0（等于没建模）。
	Locked *enemy
	// S2Stack 是「对相同目标的伤害逐渐提高」的层数，上限 `attack@max_stack_cnt`。
	S2Stack int
	// S2Timer 是距下一次锁定伤害的累计秒数（`attack@cooldown` 一拍）。
	S2Timer float64

	// ---- 技能一「殁亡」的斩杀计数（判决留痕用） ----
	S1Kills int
	// ---- 技能二的锁定伤害笔数 ----
	S2Ticks int
	// ---- 天赋二「剜魂具辞」的施加次数 ----
	T2Applied int

	// ---- 第一天赋「语汇演化」的精准抽样状态（V-2 裁定后） ----
	//
	// `RNG` 的种子来自**规格**（`LogosSourceSpec.RNGSeed`），不是运行期生成：
	// 同一份 spec 反序列化后必须得到同一条序列本文件不做任何隐式播种。
	RNG *probRNG
	// T1Rolls 是抽签次数（= 出手次数），T1Procs 是命中次数。
	// 两者分开计：只报"命中了几次"看不出概率闸有没有真的在跑。
	T1Rolls int
	T1Procs int

	// ---- 技能三「延异视阈」敌方弹道追踪 ----
	S3WasActive      bool
	S3ClearEpoch     int
	S3LastClearCells [][2]int
}

func newLogosBattleState(cfg *LogosRuntimeConfig, seed uint64) *LogosBattleState {
	return &LogosBattleState{Config: cfg, RNG: newProbRNG(seed)}
}

// reset 把逐帧状态清零——技能结束/被打断时调用（正文：「被打断或目标倒下时
// 重新索敌且效果重置」；技能结束当然更要重置）。
func (s *LogosBattleState) reset() {
	if s.Locked != nil {
		// 解除减速：层数撤销时要把它挂在那只敌人身上的乘区一并清掉。
		s.Locked.logosMoveDown = 0
	}
	s.Locked = nil
	s.S2Stack = 0
	s.S2Timer = 0
}

// ---------------------------------------------------------------- 天赋二

// enemyCellOf 把敌人的浮点位置折成整数格。
//
// ⚠ 折法与 `pickTargets` 一致（`math.RoundToEven`）：同一次判定里两处用两种
// 取整，"范围里有没有人"会出现两种答案，而症状只是**偶尔**差一格。
func enemyCellOf(e *enemy) [2]int {
	if e == nil {
		return [2]int{}
	}
	return [2]int{
		int(math.RoundToEven(e.position[0])),
		int(math.RoundToEven(e.position[1])),
	}
}

// logosTalent2OnHit 把「剜魂具辞」施加到被打中的敌人身上。
//
// 原文：「攻击使目标在 N 秒内法术抗性 −M 且受到的法术伤害提高 K 点」。
//
// 三项都在敌人身上取 max 续期（与全仓时限状态的写法一致）：
//   - 剩余秒数取 max，不覆盖；
//   - 法抗削减与法伤加值**按这次的黑板值覆盖**（同一名逻各斯两种数值不会同时存在；
//     取 max 会让换潜能之后旧值残留）。
//
// ⚠ 时点口径：**本次这一击的伤害已经结算完**，减益作用于**之后**的伤害。
// 数据里没有第二个键能判「同一击是否享受」，已登记进 `Unresolved`。
func logosTalent2OnHit(op *operator, target *enemy, t float64, verdict *Verdict) {
	if op == nil || target == nil || op.logosState == nil {
		return
	}
	cfg := op.logosState.Config
	if !cfg.Talent2Enabled || cfg.Talent2Duration <= 0 {
		return
	}
	target.logosDebuffUntil = math.Max(target.logosDebuffUntil, t+cfg.Talent2Duration)
	target.logosMagicResDown = -cfg.Talent2MagicResDelta // 黑板里是 -10，减益是「减 10」
	target.logosMagicFlatBonusValue = cfg.Talent2AtkAddition
	op.logosState.T2Applied++
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "logos_talent2",
			Who: op.spec.Name + " → " + target.spec.Name,
		})
	}
}

// logosTalent2Active 报告这一只敌人此刻是否处在「剜魂具辞」里。
func (e *enemy) logosTalent2Active() bool {
	if e.sim == nil || e.sim.time == nil {
		return false
	}
	return *e.sim.time < e.logosDebuffUntil
}

// ---------------------------------------------------------------- 天赋一

// logosApplyModXEP 模组X 隐藏天赋：造成法术伤害时附带 dealt * ep_damage_ratio 的凋亡损伤。
func logosApplyModXEP(op *operator, target *enemy, dealt, t float64) {
	if op == nil || target == nil || op.logosState == nil || dealt <= 0 {
		return
	}
	cfg := op.logosState.Config
	if cfg == nil || cfg.ModTraitEPDamageRatio <= 0 {
		return
	}
	target.applyElementDamage(elemDark, dealt*cfg.ModTraitEPDamageRatio, op, t)
}

// logosInNecrosisBurst 报告目标当前是否处于凋亡损伤爆发期间。
func logosInNecrosisBurst(target *enemy) bool {
	if target == nil {
		return false
	}
	if target.elemBursts[elemDark].active {
		return true
	}
	return target.element != nil && target.element.cooling(elemDark)
}

// logosGrantModYSP 模组Y 特性：普通攻击命中精英或领袖敌人时获得 N 点技力。
// 技能开启期间不回技力（遵守 active-skill SP lock），且不超过技能技力上限。
func logosGrantModYSP(op *operator, target *enemy) {
	if op == nil || target == nil || op.logosState == nil {
		return
	}
	cfg := op.logosState.Config
	if cfg == nil || cfg.ModTraitSP == 0 {
		return
	}
	if op.skillActive {
		return
	}
	lt := strings.ToUpper(strings.TrimSpace(target.spec.LevelType))
	if lt != "ELITE" && lt != "BOSS" {
		return
	}
	sk := op.spec.Skill
	if sk == nil || sk.Passive {
		return
	}
	capSP := sk.SPCost * math.Max(1, float64(sk.MaxCharge))
	if capSP <= 0 {
		capSP = math.Inf(1)
	}
	op.sp = op.spClock.AddNumeric(op.sp, float64(cfg.ModTraitSP), capSP)
}

// logosTalent1OnAttack 是第一天赋「语汇演化」的**精确事件**（项目记录 2026-10-25 裁定）。
//
// 原文（E2 潜能 1）：「对一个目标发起攻击时，有 40% 几率额外对攻击范围内一个
// 随机目标造成相当于攻击力 60% 的法术伤害并使其停顿 0.8 秒」。
//
// 三条实现在这里定死，都是**离散事件**、没有一处折期望：
//
//  1. 触发：`chance(prob)` 抽一次签。命中就走完整分支，没命中就当这一击没有额外事件
//     ——不是"打折伤害"，而是**有时候根本没有这一笔**。
//  2. 目标：在攻击范围内**随机**挑 `emit_count` 个（模组Y 改成两个），互不重复；
//     范围里不够就按现有的挑。
//  3. 结果两半：法术伤害（`atk_scale` × 当前攻击力，按目标法抗结算）＋**停顿**
//     `sluggish` 秒（写进敌人的停顿计时器，与全局 80% 减速口径共用同一状态）。
//  4. 模组X 条件分支：若目标当前处于凋亡损伤爆发期间，额外造成 `atk * element_atk_scale`
//     元素伤害（走 `resolveElementDamage` 按 `EpResistance` 结算）。
func logosTalent1OnAttack(op *operator, enemies []*enemy, atk, t float64, verdict *Verdict) {
	if op == nil || op.logosState == nil {
		return
	}
	st := op.logosState
	cfg := st.Config
	if !cfg.Talent1Enabled || st.RNG == nil {
		return
	}
	// 抽签次数与命中次数分开记：只报命中数看不出闸门有没有在跑。
	st.T1Rolls++
	if !st.RNG.chance(cfg.Talent1Prob) {
		return
	}

	// 候选池：攻击范围内、活着、还在场上的敌人。**一次挑定**再结算——
	// 边打边挑会让"前一个倒下"改变后续候选，同一 seed 也就跑不出同一条线了。
	cells := op.targetRange()
	pool := make([]*enemy, 0, len(enemies))
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if !inCells(cells, enemyCellOf(e)) {
			continue
		}
		pool = append(pool, e)
	}
	if len(pool) == 0 {
		// 范围内没人：抽中了也没有目标可打。不消耗抽目标的那一次随机数。
		return
	}

	want := cfg.Talent1EmitCount
	if want < 1 {
		want = 1
	}
	if want > len(pool) {
		want = len(pool)
	}
	// 无放回抽样：每挑一个就从池里移除，`emit_count=2`（模组Y）因此保证两个不同目标。
	for i := 0; i < want; i++ {
		idx := st.RNG.pick(len(pool))
		target := pool[idx]
		pool = append(pool[:idx], pool[idx+1:]...)

		dmg := resolveDamage(atk, "MAGIC", cfg.Talent1AtkScale,
			target.def(), target.res(), 0)
		dmg += target.logosMagicFlat()
		dealt := target.takeTyped(dmg, "MAGIC", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		var elemDealt float64
		if cfg.Talent1ElementScale > 0 && logosInNecrosisBurst(target) {
			elemDmg := resolveElementDamage(atk*cfg.Talent1ElementScale, target.spec.EpResistance)
			elemDealt = target.takeTyped(elemDmg, "ELEM", op, false)
			if elemDealt > 0 && verdict != nil {
				verdict.DamageDealt += elemDealt
			}
		}
		if dealt > 0 {
			logosApplyModXEP(op, target, dealt, t)
		}
		// 「并使其停顿 N 秒」：取 max 续期（与全仓时限状态同一写法）。
		// 减速比例是全局常数 80%（`sluggishSlowPct`），黑板里给的只是秒数。
		if cfg.Talent1Sluggish > 0 {
			target.sluggishTimer = math.Max(target.sluggishTimer, cfg.Talent1Sluggish)
		}
		if (dealt > 0 || elemDealt > 0) && !target.alive() && !target.pendingReborn() {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events,
					Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "logos_talent1",
				Who: op.spec.Name + " → " + target.spec.Name,
			})
		}
	}
	st.T1Procs++
}

// 两个读数拆成方法而不是字段直读：法抗那一条要在 `enemy.res()` 的唯一入口里
// 乘进去，法伤加值要在伤害结算后加进去，两处都需要「这一刻有没有生效」的判据。
func (e *enemy) logosResDown() float64 {
	if !e.logosTalent2Active() {
		return 0
	}
	return e.logosMagicResDown
}

func (e *enemy) logosMagicFlat() float64 {
	if !e.logosTalent2Active() {
		return 0
	}
	return e.logosMagicFlatBonusValue
}

// ---------------------------------------------------------------- 技能一

// logosS1Execute 是技能一「殁亡」的逐帧判定：
//
//	攻击范围内生命值低于「逻各斯攻击力 × attack@kill_atk_scale」的敌人立刻倒下；
//	每倒下一名，就对**另一个**范围内的目标造成与其生命值相等的法术伤害。
//
// 口径与出处：
//   - 阈值取**当前**攻击力（技能期间已被 `atk` 抬到 2 倍），所以阈值随技能开关变；
//   - 「立刻倒下」用黑板里的 `attack@kill_damage`（数据上就是 9999999）走同一条
//     伤害入口——这样「击杀归谁」与「累计伤害」两个读数与普攻同源，不留第二套账；
//   - 「另一个随机目标」在 Go 里落成**按敌人列表次序的第一个合格目标**：
//     判决必须可重复，掷骰子会让同一条时间线两次跑出两个数。该口径登记待证。
func logosS1Execute(op *operator, st *LogosBattleState, enemies []*enemy, t float64, verdict *Verdict) {
	cfg := st.Config
	if cfg.S1KillAtkScale <= 0 {
		return
	}
	cells := op.targetRange()
	threshold := op.atk() * cfg.S1KillAtkScale
	if threshold <= 0 {
		return
	}

	// 先把这一帧「够得着且已经低于阈值」的人点出来，再统一倒下：
	// 边遍历边结算会让「先倒下的那个」之后的判定用上被改过的血量。
	var doomed []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if !inCells(cells, enemyCellOf(e)) {
			continue
		}
		if e.hp >= threshold {
			continue
		}
		doomed = append(doomed, e)
	}
	if len(doomed) == 0 {
		return
	}

	for _, e := range doomed {
		if !e.alive() {
			continue
		}
		fallenHP := e.hp
		// 「立刻倒下」：走统一伤害入口。
		dealt := e.takeTyped(math.Max(cfg.S1KillDamage, fallenHP), "TRUE", op, false)
		if dealt <= 0 {
			continue
		}
		st.S1Kills++
		if verdict != nil {
			verdict.DamageDealt += dealt
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "logos_s1_execute",
				Who: op.spec.Name + " → " + e.spec.Name,
			})
		}
		// 「对另一个随机目标造成与倒下单位生命值相等的法术伤害」。
		//
		// ⚠ 这里的「生命值」取**倒下那一刻**的血量（`fallenHP`），不是最大生命值：
		// 正文写的是"倒下单位生命值"，而"立刻倒下"的判据看的也是当前生命值。
		// 同一句话里两处血量同源，才不会有第二种读法。
		victim := logosAnotherTarget(op, enemies, e, cells)
		if victim == nil {
			continue
		}
		// 伤害走标准的法术结算（法抗会削它），并按天赋二加值叠加。
		dmg := resolveDamage(fallenHP, "MAGIC", 1.0, 0, victim.res(), 0)
		dmg += victim.logosMagicFlat()
		got := victim.takeTyped(dmg, "MAGIC", op, false)
		if got > 0 {
			if verdict != nil {
				verdict.DamageDealt += got
			}
			logosApplyModXEP(op, victim, got, t)
		}
		if got > 0 && !victim.alive() && !victim.pendingReborn() {
			victim.deathTime = t
		}
	}
}

// logosAnotherTarget 在范围内挑一个**除 fallen 之外**的存活敌人。
//
// 「随机」在数据里没有种子也没有权重，本实现取**敌人列表次序的第一个合格目标**
// ——确定性、可复核，并登记进 `Unresolved` 待证。
func logosAnotherTarget(op *operator, enemies []*enemy, fallen *enemy, cells [][2]int) *enemy {
	for _, e := range enemies {
		if e == nil || e == fallen {
			continue
		}
		if !e.alive() || e.leaked || e.offMap {
			continue
		}
		if !inCells(cells, enemyCellOf(e)) {
			continue
		}
		return e
	}
	return nil
}

// ---------------------------------------------------------------- 技能二

// logosS2Tick 是技能二「提喻」的逐帧驱动：
//
//	停攻 → 锁定一个目标 → 每 `attack@cooldown` 秒结算一次法术伤害；
//	同一目标每结算一次，伤害倍率 +(attack@atk_scale_delta)、移速 −(|attack@move_speed|)，
//	两者都以 `attack@max_stack_cnt` 封顶（10 层 ⇒ 倍率 3 倍、移速 40%，正合
//	「锁定 5 秒后达到上限」：10 层 × 0.5 秒 = 5 秒）。
func logosS2Tick(op *operator, st *LogosBattleState, enemies []*enemy, dt, t float64, verdict *Verdict) {
	cfg := st.Config
	if cfg.S2Cooldown <= 0 {
		return
	}
	cells := op.targetRange()

	// 目标倒下 / 跑出范围 / 不存在 ⇒ 重新索敌并**重置**效果。
	if st.Locked != nil {
		ok := st.Locked.alive() && !st.Locked.leaked && !st.Locked.offMap &&
			inCells(cells, enemyCellOf(st.Locked))
		if !ok {
			st.reset()
		}
	}
	if st.Locked == nil {
		picked := pickTargets(op, enemies, 1, t)
		if len(picked) == 0 {
			return
		}
		st.Locked = picked[0]
		st.S2Stack = 0
		st.S2Timer = 0
	}

	st.S2Timer += dt
	// while 而不是 if：低帧率夹具里 dt 可能跨过一拍以上，漏掉的拍数会让
	// 层数与伤害同时偏少，而症状只是"伤害偏低"。
	for st.S2Timer >= cfg.S2Cooldown {
		st.S2Timer -= cfg.S2Cooldown
		target := st.Locked
		if target == nil || !target.alive() {
			st.reset()
			return
		}
		if st.S2Stack < cfg.S2MaxStackCnt {
			st.S2Stack++
		}
		// 倍率：`base + delta × 层数`（10 层 ⇒ 0.75 + 1.5 = 2.25 = 3 × base）。
		scale := cfg.S2AtkScaleBase + cfg.S2AtkScaleDelta*float64(st.S2Stack)
		dmg := resolveDamage(op.atk(), "MAGIC", scale, target.def(), target.res(), 0)
		dmg += target.logosMagicFlat()
		got := target.takeTyped(dmg, "MAGIC", op, false)
		st.S2Ticks++
		if got > 0 {
			if verdict != nil {
				verdict.DamageDealt += got
			}
			logosApplyModXEP(op, target, got, t)
		}
		// 移速：`attack@move_speed` 数据里就是**每层的负比例**（-0.06），
		// 直接相加即可（10 层 ⇒ -0.6 ⇒ 移速 40%）。乘上负号会变成加速——
		// 症状是"被她盯上的敌人跑得更快"，且只在技能二的局里出现。
		target.logosMoveDown = cfg.S2MoveSpeedDelta * float64(st.S2Stack)
		if got > 0 && !target.alive() && !target.pendingReborn() {
			target.deathTime = t
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "logos_s2_tick",
				Who: op.spec.Name + " → " + target.spec.Name,
			})
		}
		if !target.alive() {
			// 目标倒下：重新索敌、效果重置（正文原话）。
			st.reset()
			return
		}
	}
}

// logosMoveScale 是逻各斯技能二叠出来的**移速乘区**（没叠过就是 1.0）。
//
// ⚠ 与【停顿】不是一回事：停顿是全局常数 80%，这一条是**按层爬坡**的
// （每层 -6%，10 层到 40%），所以不能复用 `sluggishTimer`。
func (e *enemy) logosMoveScale() float64 {
	if e.logosMoveDown == 0 {
		return 1
	}
	s := 1 + e.logosMoveDown
	if s < 0 {
		return 0
	}
	return s
}

// --- Logos Sim Tick ---

// logos_sim_tick.go：把逻各斯的机制接到主战斗循环的帧序上。
//
// 位置与理由（照 `shuTick` 的先例）：
//
//   - 排在**我方出手之前**（帧序 5）：本帧要结算的斩杀与锁定伤害用的是这一帧
//     刚算出来的面板（含技能 `atk` 与法抗加成），放到帧末会让"技能刚开的那一拍"
//     迟到一帧；
//   - 技力与技能开关**不在这里**：那是引擎既有 `skillTick` 的职责。这里再自建
//     一套 SP 时钟，同一个技能就会被两条时钟驱动。
//
// 本文件只做三件事，全部是逻各斯独有的：
//
//	1. 技能一「殁亡」的逐帧斩杀（`logosS1Execute`）；
//	2. 技能二「提喻」的锁定多段伤害与减速（`logosS2Tick`）；
//	3. 技能结束/目标消失时的状态重置。
//
// 天赋二「剜魂具辞」**不在这里**：它是"打中那一刻"的效果，挂在上伤害的
// 出手点（`sim.go` 的 `operatorsAttackMode`），放到逐帧 tick 里会变成
// "每一帧都在给同一个人续一次减益"，时长永远续满。

// logosTick 驱动场上所有逻各斯。
func logosTick(ops []*operator, enemies []*enemy, dt, t float64, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != logosCharID || op.logosState == nil {
			continue
		}
		st := op.logosState
		if st.S3WasActive && (!op.alive() || !op.skillActive || st.Config.Slot != 3) {
			clearLogosS3ProjectilesInRange(op, st, t, verdict)
			st.S3WasActive = false
		}
		if !op.alive() {
			// 撤退/倒下：把挂在敌人身上的减速撤销，再清状态。
			st.reset()
			continue
		}
		if !op.skillActive {
			// 技能没开（或刚结束）：重置。技能一/二的效果只在技能期间成立。
			st.reset()
			continue
		}
		switch st.Config.Slot {
		case 1:
			logosS1Execute(op, st, enemies, t, verdict)
		case 2:
			logosS2Tick(op, st, enemies, dt, t, verdict)
		case 3:
			// 技能三「延异视阈」：攻击力与多目标走引擎既有面板链，范围扩大走
			// `targetRange()`，敌方子弹减速与结束时清除由 `logos_projectile.go` 驱动。
			st.S3WasActive = true
		}
	}
}

// --- Logos Projectile ---

const (
	defaultEnemyProjectileSpeed  = 8.0
	defaultProjectileColliderRad = 0.25
	defaultUnitHitboxRadius      = 0.25
)

// logosS3Range returns Logos's S3 absolute cell footprint (independent of
// whether op.skillActive is currently true, so S3 deactivation/exit can still
// clear projectiles inside the S3 range).
func logosS3Range(op *operator) [][2]int {
	if op == nil {
		return nil
	}
	if op.spec.LogosSource != nil && len(op.spec.LogosSource.SkillRangeAbsCells) > 0 {
		return op.spec.LogosSource.SkillRangeAbsCells
	}
	return op.spec.Range
}

func findActiveLogosS3(ops []*operator) (*operator, [][2]int, float64) {
	for _, op := range ops {
		if op == nil || !op.alive() || op.spec.CharID != logosCharID || op.logosState == nil {
			continue
		}
		cfg := op.logosState.Config
		if op.skillActive && cfg != nil && cfg.Slot == 3 && cfg.S3ProjectileMoveScale > 0 {
			return op, logosS3Range(op), cfg.S3ProjectileMoveScale
		}
	}
	return nil, nil, 0
}

// logosS3SpeedScaleAt returns the active Logos S3 projectile movement multiplier
// at pos for a projectile governed by ps (1.0 when unaffected).
func logosS3SpeedScaleAt(ops []*operator, pos [2]float64, ps *ProjectileSpec) float64 {
	if ps != nil && !ps.EffectiveSlowable() {
		return 1.0
	}
	_, s3Cells, moveScale := findActiveLogosS3(ops)
	if len(s3Cells) == 0 || moveScale <= 0 {
		return 1.0
	}
	if inCells(s3Cells, cellOf(pos)) {
		return moveScale
	}
	return 1.0
}

// logosS3ConsumeClearedAt reports whether any Logos S3 clear event since lastEpoch
// covered pos for a clearable projectile, returning (cleared, latestEpoch).
func logosS3CheckClearedAt(ops []*operator, pos [2]float64, ps *ProjectileSpec, lastEpoch int) (bool, int) {
	if ps != nil && !ps.EffectiveClearable() {
		return false, lastEpoch
	}
	maxEpoch := lastEpoch
	cleared := false
	for _, op := range ops {
		if op == nil || op.spec.CharID != logosCharID || op.logosState == nil {
			continue
		}
		st := op.logosState
		if st.S3ClearEpoch > lastEpoch {
			if st.S3ClearEpoch > maxEpoch {
				maxEpoch = st.S3ClearEpoch
			}
			if inCells(st.S3LastClearCells, cellOf(pos)) {
				cleared = true
			}
		}
	}
	return cleared, maxEpoch
}

// clearLogosS3ProjectilesInRange destroys all clearable tracked projectiles
// currently inside Logos's S3 range (dealing 0 damage). Out-of-range or
// non-clearable projectiles are kept.
func clearLogosS3ProjectilesInRange(op *operator, st *LogosBattleState, t float64, verdict *Verdict) {
	if st == nil {
		return
	}
	s3Cells := logosS3Range(op)
	if len(s3Cells) == 0 {
		return
	}
	st.S3ClearEpoch++
	st.S3LastClearCells = s3Cells
	if op.sim != nil && op.sim.enemyProjectiles.ClearEnemyProjectilesInCells(s3Cells) > 0 && verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "logos_s3_projectile_clear", Who: op.spec.Name})
	}
}
