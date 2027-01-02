// sim.go：最小版本的战斗主循环（常规关卡：无装置、无召唤、无手动技能、
// 无位移与硬控）。
//
// ## 它的权威性从哪来
//
// 这一份**不是**权威实现——`ak_tactic/battle/sim.py` 才是。Go 版存在的唯一理由是
// 速度（HS-EX-4 一次解算 214 秒），所以它的每一步都必须能在原版里指出出处。
// 下面每个阶段都标了原版的行号区间；改这里之前先回去读那一段。
//
// ## 帧内顺序（与 `BattleSimulator.run` 逐条对齐）
//
//  0. 费用回复          （sim.py 1689-1692）
//  1. 部署              （1694-1695）
//  2. 出怪              （1753-1760）
//  3. 推进与计时器递减  （1767-1806）
//  4. 阻挡              （1846 → _update_blocking 2289）
//  6. 我方出手          （1870 → _operators_attack 2687）
//  7. 敌方出手          （1873 → _enemies_attack 2882）
//  8. 结算：击杀奖励与漏怪（1886 → _resolve 3720）
//
// 顺序不能乱，两条最要命的：
//
//   - **推进在阻挡之前**：反过来的话敌人会"穿过"干员那一格，跑到下一格才被拦下；
//   - **费用回复在部署之前**：放帧尾的话，部署看到的是上一帧的池子，恰好差一个
//     节拍——"刚好攒够"的那一手会被冤枉地判成付不起（原版 1683-1688 的正文里
//     记的就是这一条）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"rios-sim/core"
	"rios-sim/mech"
	"rios-sim/mechanisms"
	"rios-sim/num"
	"rios-sim/timing"
)

// : 与原版同源的两个常量（`unit.py` 27-40）。攻击间隔的下限与攻速下限一起用。
const (
	positionTol         = 0.35
	groundBlockRadiusSq = 0.49999037
)

// PRTS 单位属性: ATTACK_SPEED has a floor of 20 before the formula's 10..600 clamp.
func clampASPD(speed float64) float64 {
	return math.Max(20, math.Min(600, speed))
}

// : 【寒冷】的攻击速度折减。出处：PRTS《敌人一览/数据》tooltip 词典——
// : 「寒冷：攻击速度下降 30，如果在持续时间内再次受到寒冷效果则会变为冻结」。
// : 这是项目此前**明确记为"拿不到"**的那个数（`异常效果`页不给数、
// : `excel/buff_table.json` 两个公开镜像都 404），2026-09-19 由用户提供该页解开。
const coldASPDDown = 30.0

// : 【冻结】期间敌方法术抗性的降低值。与 `coldASPDDown` 同一条 tooltip：
// : 「冻结：……敌方被冻结时，法术抗性-15」。**动态**生效（冻结一结束就恢复），
// : 所以读法走 `enemy.res()` 而不是把 −15 写进 `spec.RES`。
// : ⚠ 判据来源订正（2026-09-19）：上面那句 tooltip 读起来像"看**目标阵营**"，
// : 但 PRTS `可抵抗状态` 页写明「**仅友方冻结**会令目标法术抗性-15（直接加算），
// : **与被冻结的是否是敌方单位无关**……敌人施加的均为敌方冻结」——**看的是施加方**。
// : 权威页更具体、且明确排除了目标阵营这条读法，故以它为准（见 `freezeFriendly`）。
const frozenResDown = 15.0

type enemy struct {
	offsetPath                *blockOffset
	windup                    attackWindup[operator]
	windupDeploySeq           int
	windupBlocked             bool
	shieldHP, weakDamage      float64
	speedUntil, speedReady    float64
	awakeWarning, pm2Polluted bool
	valveContacts             map[[2]int]bool
	proseFrames               int64
	proseStarted              bool
	juWound                   *juWound
	juMarked                  bool
	thornsPoison              *thornsPoison
	countWasBlocked           bool
	countHiddenRestoreAt      float64
	countClock                float64
	spec                      SpawnSpec

	hp            float64
	position      [2]float64
	progress      float64
	legIndex      int
	legU          float64
	offMap        bool
	routePaused   bool
	blockedBy     *operator
	hitboxHalfW   float64
	hitboxHalfH   float64
	hitboxOffsetY float64

	//: ---- 天桩-乙（`spec.Diver`；原版 `_pile_diver_tick`，帧序 3.9）
	//:
	//: 三件状态缺一不可，少哪个都会让乙"已经贴上去了还在扑"或者"扑不完就自毁"：
	//: `diverIdle`（登场自缚，剩余秒数；出怪表刷的乙是 0）、
	//: `diverBitten`（已咬过一口，原版 `attacked_once`）、
	//: `diverBoomAt`（自毁时刻，-1 = 还没排）。
	diverIdle   float64
	diverBitten bool
	diverBoomAt float64

	//: ---- 身上的天标（原版 `_pile_attach_mark` / `_pile_mark_tick`）
	//:
	//: 它**同时是两样东西**，缺哪一样都会差一次：① 每秒对附着对象结算一次
	//: `attachDamage`（定额、不吃防御也不吃法抗）；② 它自己是一个 `hp=1.0`
	//: 的**普通敌人**，会被我方索敌——`act31side_09` 的出手账里原版就有一笔
	//: `t=47.1000 → 身上的天标 1.00`。所以它是**造一个敌人**，不是给干员挂 buff。
	//:
	//: `attached` 是**登场那一刻的快照**（原版 `mark.attached`），不是每帧现算：
	//: 附着范围内的单位是"那一刻站在这一格的人"。
	attachDamage float64
	attachRadius float64
	attachTimer  float64
	attached     []*operator

	//: 甲的监测态无敌：挨打掉 0 血，**但照旧会被索敌**——它会白吃干员的输出，
	//: 这正是它在场上改变胜负的方式（原版 `always_invincible`，由 `spec.Invincible`
	//: 起步、激活时由机制关掉）。
	invincible bool

	//: 第 12 章伪装成平民的未显形单位（密探 / 变形者集群）：身份确认前视作中立平民，
	//: 不可被我方干员索敌，且免疫寒冷/冻结/积雪冻结等控制；但仍可被地面干员阻挡核查以显形。
	visits           []routeVisit
	disguisedNeutral bool
	revealAt         float64
	revealCell       [2]int
	revealedBy       string

	attackTimer float64
	attackClock timing.Accumulator
	attackPause float64
	stunTimer   float64
	bindTimer   float64
	hits        int
	leaked      bool
	leakTime    float64
	deathTime   float64
	costAwarded bool
	//: **最后打中它的那一名干员**（`take` 里记）。用途只有一个：特性
	//: 「击杀敌人后获得 N 点部署费用」（翎羽）要问「**这一只是不是她杀的**」。
	//:
	//: ⚠ 机制伤害（`src == nil`）会把这里**置空**——「被田地/病害打死」不该算作
	//: 哪一名干员的击杀。写成"保留上一次的 src"会让一笔机制伤害替前一位干员
	//: 领赏，而那笔费用只会表现为"回费比预期多一点"。
	lastHitBy *operator

	//: 积雪写的那一半冻结（原版 `sim.py:1156` 由 `_snow_tick` 置位；
	//: 每帧先被重置成 false）。与 `freezeTimer` 合成原版的 `frozen`——
	//: 读写都走 `frozen()` 这一个入口，见 `simCtx.SetEnemyFrozen`。
	frozenSnow bool

	//: **推进门控专用的锁存值**，每帧在递减计时器**之前**算一次
	//: （`= freezeTimer > 0 || frozenSnow`）。
	//:
	//: ⚠ 它存在的唯一理由是原版的 `e.frozen` 是个**锁存字段**而非现算判据：
	//: 它由上一帧的 `_snow_tick`（`sim.py:1139`）写，而 `advance()` 在本帧
	//: 递减 `freeze_timer` **之后**才读它 → 读到的是**减之前**的值。
	//: 详见主循环 3 那一段的长注释。除推进门控外一律用 `frozen()`（现算），
	//: 因为 `_enemies_attack`（原版 :2851）跑在 `_snow_tick`（:2773）**之后**。
	frozenLatched bool

	// ---- 重生（原版 `_reborn_tick`，帧序 3.4）
	//
	// 两件事共用这套状态：BOSS 的"多一条命"（`Reborn.*`）与怀黍离
	// 「瘴 / 鄙瘴」的**重生期充能**（`Reborning.*`）。原版把它们写在同一个
	// `pending_reborn` 分支里，所以这里也放在一起。
	//
	// ⚠ 等重生的（`rebornAt >= 0`）既不算活、也不算死：它不推路（帧序 3 的
	// 条件是 `alive()`）、不出手（帧序 7 同理）、**不进击杀数**（收尾结算里
	// 由 `pendingReborn()` 排除）。少排一条，判决就会多记一次击杀。
	rebornLeft            int
	rebornAt              float64 //: >= 0 = 倒下等重生；-1 = 不在窗口里
	rebornChargeAt        float64
	rebornDeadline        timing.Deadline
	rebornChargeDeadline  timing.Deadline
	rebornSummonDeadlines []timing.Deadline
	rebornCharge          int
	rebornDefBase         float64 //: 防御力基准：充能加成每次都按它重算，不能累乘
	//: 重生期召唤的下一拍时刻（与 `spec.RebornSummons` 一一对应，-1 = 不排了）
	rebornSummonAt []float64

	// ---- 蜕皮（原版 `Passive_Hit.*`，「祟」的混沌形态）
	//
	//: 挨打次数（每满 `PhitCnt` 就消耗掉一层；原版 `phit_hits`）
	phitHits int
	//: 已经叠到的层数（上限 `PhitMaxStack`，到顶后整段不再发生）
	phitStacks int

	// ---- 明识形态（原版 `PassiveM2.*`，「祟」重生归来后的第二形态）
	pm2Active  bool
	pm2Applied bool //: 属性改写只做一次（反复乘会让攻击力指数衰减）
	pm2Clean   bool //: 当前是否处于"清水"
	//: 无敌到什么时候（原版 `invincible_until`；`take` 里读它）
	invincibleUntil        float64
	trackWindow, protected bool
	windowPhase            int
	openWindow             int // one-based index into Verdict.VulnerabilityWindows
	//: 被这一只**标记**过的我方单位（原版 `marked_ops`，存的是身份不是下标）
	marked map[int]bool
	//: 移速乘区（原版 `haste_multiplier`）。明识形态会把"清水"状态折进它；
	//: 推进时乘上去（`advance` 与 `EnemyMoveSpeed` 两处必须同源）。
	haste float64
	//: 上一次打进 `RIOS_TRACE` 的移速（只为"变化即记一笔"用，不参与计算）。
	traceSpeed float64
	//: 【停顿】剩余秒数（原版 `sluggish_timer`）。
	//:
	//: ★★ **2026-09-25 项目裁定：停顿＝减速 80%**（「梓兰特性的停顿与其他的相同，
	//: 都是减速 80%」）。落点因此从「整帧不移动」改成**乘在 `advance` 的速度式上**
	//: （`sluggishFactor`）——见 `sluggishSlowPct`。
	//:
	//: ⚠ 这一条**推翻了本文件此前的读法**：原来 `sluggishTimer > 0` 与晕眩/束缚并列在
	//: 推进门控那一串 early return 里（照抄 `unit.py:1533` 的写法），等于按 −100% 算。
	//: 而同一份参照实现的两处注释写的是 −80%（`unit.py:1065`「停顿 = 不能移动」／
	//: `unit.py:1085-1087`「停顿降 80%：该不该乘 0.2」——三处互相打架）。
	//: 裁定之后以 −80% 为准，**这不只改梓兰**：怒潮凛冬的高台溅射停顿
	//: （`attack@sluggish`，0.5 秒）与技能里的 `sluggish` 走的是同一个计时器。
	sluggishTimer float64
	// Run-local independent Wang slow layers. Nil preserves legacy movement.
	wangSlows     *wangSlowEffects
	sariaSlow     float64
	clemntSlow    float64
	clemntCarried bool
	//: 逻各斯技能二「提喻」叠出来的**移速乘区**（`attack@move_speed` × 层数）。
	//: 0 表示没有，`logosMoveScale()` 此时恒返回精确的 1.0 —— 于是没被她盯上的
	//: 敌人在这次接线前后**逐位相同**（与 `sluggishFactor` 同一套理由）。
	logosMoveDown float64
	//: 天赋二「剜魂具辞」的减益状态：到期时刻、法抗削减、受到法术伤害的平坦加值。
	//: 三项分开存而不是塞一个小结构体，是因为 `enemy.res()` 只读其中一项，
	//: 而 `res()` 是法抗的**唯一入口**，别的地方不该再去问第二遍。
	logosDebuffUntil         float64
	logosMagicResDown        float64
	logosMagicFlatBonusValue float64
	dminonAspdDown           float64
	//: 冻结剩余秒数（原版 `freeze_timer` / `frozen`，unit.py:1015-1023）。
	//: 冻结与停顿**不是**一回事：停顿只是走得慢，冻结是**这一帧既不走也不出手**
	//: （`advance` 与 `_enemies_attack` 两处都拦）。目前唯一的来源是圣聆初雪的
	//: 「圣山的祝福」免死那一下——她攻击范围内的敌人被冻 `c2e_freeze` 秒。
	freezeTimer    float64
	dozeTimer      float64
	actedThisFrame bool
	freezeClock    timing.Accumulator
	//: 上面这段冻结是**友方冻结**还是**敌方冻结**。
	//:
	//: 判据出处（2026-09-19 抓到，PRTS `可抵抗状态` 页原文）：
	//: 「游戏中存在两类冻结：敌方冻结与友方冻结（颜色偏绿）。**仅友方冻结**会令目标
	//:   法术抗性-15（直接加算），**与被冻结的是否是敌方单位无关**。站内没有明确
	//:   注明的情况下，干员与我方召唤物直接施加的均为友方冻结，敌人施加的均为敌方冻结。」
	//:
	//: ⚠ 这一条**推翻**了本文件 2026-09-19 早些时候按 tooltip 词典写的判据
	//: （「敌方被冻结时，法术抗性-15」）。词典那句话读起来像"看目标是不是敌人"，
	//: 而权威页明说"**与被冻结的是否是敌方单位无关**"——看的是**施加方**。
	//: 本项目目前唯一的冻结来源（圣山的祝福、积雪）都是干员给的，所以既有行为不变；
	//: 但这个字段必须在，否则哪天敌人之间互相冻结就会凭空多出 −15。
	freezeFriendly bool
	//: 【寒冷】剩余秒数（原版 `cold_timer`）。
	//:
	//: 数值效果出自 **PRTS《敌人一览/数据》** 的 tooltip 词典（2026-09-19 用户提供）：
	//: 「寒冷：**攻击速度下降 30**，如果在持续时间内**再次**受到寒冷效果则会变为冻结」。
	//: 折减落在 `interval()`（与干员侧同一条攻速公式），"再次中招转冻结"落在
	//: `applyCold()`。此前这条数两台引擎都拿不到——见 `docs/mechanics-dictionary.md`。
	coldTimer            float64
	fearTimer            float64
	sleepTimer           float64
	nightmareTimer       float64
	nightmareDamageAccum float64
	nightmareThreshold   float64
	nightmareOwner       *operator
	nightmareAtkSnap     float64
	element              *elementState
	elemBursts           [numElements + 1]elemBurstRuntime
	elemDefDown          float64

	//: ---- 状态效果与控制内核（fragile / palsy / refraction / resist / stealth / control）----
	fragile            fragileState
	magicFragile       fragileState
	palsy              palsyState
	refraction         refractionState
	refractionResDelta float64
	silenceTimer       float64
	resist             float64
	targetFree         targetFree
	camouflage         bool
	antiStealth        bool
	antiStealthTimer   float64
	trembling          bool
	extraAbnormalFlags abnormalFlag
	fearSourceCell     [2]int
	hasFearSource      bool
	fearTargets        *fearTargets
	fearCheckpoint     [2]float64
	hasFearCheckpoint  bool
	fearMoved          bool
	act56              *act56EnemyState
	act55              *act55EnemyState
	customAct          map[string]any
	fearRNGState       uint64

	//: 造它的那个模拟器——挨打效果（蜕皮加病害）要问机制层，机制层挂在
	//: 模拟器上。之所以用反向指针而不是给 `take()` 加参数：`take()` 有多个
	//: 调用点（普攻、技能、机制伤害），**加参数就会有下一次忘记的地方**，
	//: 而忘记的症状是"这一族效果静默不生效"。指针在 `newEnemy` 里一次设好。
	sim *simCtx

	disp *displacementState //: 通用位移状态（推拉失衡 / 诱导牵引 / 重接平滑目标）

	civilian        bool
	friendlyNeutral bool
	blockConsume    int
	downedTimer     float64
	levitateTimer   float64
	tauntDelta      float64

	index int //: 出生顺序（同分排序用，等价于原版敌人列表的顺序）
}

// Phase reported by the active chapter, if available. A protection
// transition alone does not imply a new boss form.
func (e *enemy) bossPhase() int {
	if st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID); ok && st.Phase > 0 {
		return st.Phase
	}
	if cs, ok := getCtxActState[victoriaCh11CtxState](e.sim, victoriaCh11ID); ok {
		if st := cs.Enemies[e]; st != nil && st.Phase > 0 {
			return st.Phase
		}
	}
	if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && st.Phase > 0 {
		return st.Phase
	}
	if st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID); ok && st.Phase > 0 {
		return st.Phase
	}
	if st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID); ok && st.RebornCount > 0 {
		return st.RebornCount + 1
	}
	if st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID); ok && st.Phase > 0 {
		return st.Phase
	}
	return 0
}

func (e *enemy) alive() bool { return e.hp > 0 }

func (e *enemy) abnormalFlags() abnormalFlag {
	flags := e.extraAbnormalFlags
	if e.stunTimer > 0 || e.downedTimer > 0 {
		flags |= flagStun
	}
	if e.levitateTimer > 0 {
		flags |= flagLevitate
	}
	if e.bindTimer > 0 {
		flags |= flagBind
	}
	if e.frozen() {
		flags |= flagFrozen
	}
	if !e.palsy.canAttack() {
		flags |= flagPalsyShake
	}
	if e.diverIdle > 0 {
		flags |= flagSelfBind
	}
	if e.sleepTimer > 0 || e.nightmareTimer > 0 {
		flags |= maskSleeping
	}
	return flags
}

func (e *enemy) isDowned() bool {
	return e != nil && e.downedTimer > 0
}

func (e *enemy) isLevitated() bool {
	return e != nil && e.levitateTimer > 0
}

func (e *enemy) applyDowned(duration float64) bool {
	if e == nil || !e.alive() || duration <= 0 {
		return false
	}
	e.downedTimer = math.Max(e.downedTimer, duration)
	releaseEnemyBlock(e)
	return true
}

func (e *enemy) applyLevitate(duration float64) bool {
	if e == nil || !e.alive() || duration <= 0 {
		return false
	}
	if e.spec.Immunities != nil && e.spec.Immunities["levitateImmune"] {
		return false
	}
	e.levitateTimer = math.Max(e.levitateTimer, duration)
	releaseEnemyBlock(e)
	return true
}

func (e *enemy) blockCost() int {
	if e == nil {
		return 1
	}
	if c := dispatchActivityEnemyBlockCost(e); c > 0 {
		return c
	}
	if e.blockConsume > 0 {
		return e.blockConsume
	}
	return 1
}

func (e *enemy) tauntLevel() float64 {
	if e == nil {
		return 0
	}
	tl := float64(e.spec.TauntLevel) + e.tauntDelta
	if e.downedTimer > 0 {
		tl -= 1.0
	}
	if e.sim != nil && e.sim.ops != nil {
		for _, op := range *e.sim.ops {
			if op == nil || !op.alive() {
				continue
			}
			if tm, ok := operatorHandlerFor(op.spec.CharID).(EnemyTauntModifier); ok {
				tl += tm.EnemyTauntDeltaFor(op, e)
			}
		}
	}
	return tl
}

func (e *enemy) isSleeping() bool {
	return e != nil && e.sleepTimer > 0
}

func (e *enemy) isNightmare() bool {
	return e != nil && e.nightmareTimer > 0
}

func (e *enemy) isSleepingOrNightmare() bool {
	return e != nil && (e.sleepTimer > 0 || e.nightmareTimer > 0)
}

func (e *enemy) applySleep(duration float64, src *operator, t float64, verdict *Verdict) bool {
	if e == nil || !e.alive() || duration <= 0 {
		return false
	}
	if e.spec.Immunities != nil && e.spec.Immunities["sleepImmune"] {
		return false
	}
	if e.sim != nil && e.sim.ops != nil {
		for _, listener := range *e.sim.ops {
			if listener != nil && listener.alive() {
				if sh, ok := operatorHandlerFor(listener.spec.CharID).(EnemySleepHook); ok {
					if sh.OnEnemyApplySleep(listener, e, duration, src, t, verdict) {
						return true
					}
				}
			}
		}
	}
	e.sleepTimer = math.Max(e.sleepTimer, duration)
	releaseEnemyBlock(e)
	return true
}

func (e *enemy) applyNightmare(duration, thresholdRatio float64, owner *operator, atkSnap float64) bool {
	if e == nil || !e.alive() || duration <= 0 {
		return false
	}
	if e.spec.Immunities != nil && (e.spec.Immunities["sleepImmune"] || e.spec.Immunities["nightmareImmune"]) {
		return false
	}
	e.sleepTimer = 0
	e.nightmareTimer = math.Max(e.nightmareTimer, duration)
	e.nightmareDamageAccum = 0
	if thresholdRatio > 0 {
		e.nightmareThreshold = e.spec.HP * thresholdRatio
	} else {
		e.nightmareThreshold = 0
	}
	e.nightmareOwner = owner
	e.nightmareAtkSnap = atkSnap
	releaseEnemyBlock(e)
	return true
}

func (e *enemy) tickSleepAndNightmare(dt, t float64, verdict *Verdict) {
	if e == nil {
		return
	}
	if e.downedTimer > 0 {
		e.downedTimer -= dt
		if e.downedTimer <= 0 {
			e.downedTimer = 0
			dispatchActivityOnEnemyControlExit(e, "downed", e.sim, t)
		}
	}
	if e.levitateTimer > 0 {
		factor := effectiveResistFactor(e.resist)
		e.levitateTimer = advanceStatus(e.levitateTimer, dt, factor)
		if e.levitateTimer <= 0 {
			e.levitateTimer = 0
			dispatchActivityOnEnemyControlExit(e, "levitate", e.sim, t)
		}
	}
	if e.sleepTimer <= 0 && e.nightmareTimer <= 0 {
		return
	}
	factor := effectiveResistFactor(e.resist)
	if e.sleepTimer > 0 {
		e.sleepTimer = advanceStatus(e.sleepTimer, dt, factor)
	}
	if e.nightmareTimer > 0 {
		e.nightmareTimer = advanceStatus(e.nightmareTimer, dt, factor)
		if e.nightmareTimer <= 0 {
			e.wakeFromNightmare(false, t, verdict)
		}
	}
}

func (e *enemy) wakeFromNightmare(byDamage bool, t float64, verdict *Verdict) {
	if e == nil {
		return
	}
	owner := e.nightmareOwner
	atkSnap := e.nightmareAtkSnap
	e.sleepTimer = 0
	e.nightmareTimer = 0
	e.nightmareDamageAccum = 0
	e.nightmareThreshold = 0
	e.nightmareOwner = nil
	e.nightmareAtkSnap = 0
	if owner != nil {
		if wh, ok := operatorHandlerFor(owner.spec.CharID).(EnemyNightmareWakeHook); ok {
			wh.OnEnemyNightmareWake(owner, e, atkSnap, byDamage, t, verdict)
		}
	}
}

func (e *enemy) effectiveRes(delta float64) float64 {
	return e.refraction.ApplyResistance(e.spec.RES, delta)
}

func (e *enemy) weight() float64 {
	if e == nil {
		return 0
	}
	w := e.spec.Weight
	if wd := dispatchActivityEnemyWeightDelta(e); wd != 0 {
		w += wd
	}
	return w
}

func (e *enemy) applyStun(duration float64) {
	if e == nil || duration <= 0 {
		return
	}
	if e.spec.Immunities != nil && e.spec.Immunities["stunImmune"] {
		return
	}
	e.stunTimer = math.Max(e.stunTimer, duration)
}

func (e *enemy) applyBind(duration float64) {
	if e == nil || duration <= 0 {
		return
	}
	if e.spec.Immunities != nil && e.spec.Immunities["unmovableImmune"] {
		return
	}
	e.bindTimer = math.Max(e.bindTimer, duration)
}

func (e *enemy) applyFear(duration float64, sourceCell [2]int) {
	if e == nil || duration <= 0 {
		return
	}
	if e.spec.Immunities != nil && e.spec.Immunities["fearedImmune"] {
		return
	}
	e.fearTimer = math.Max(e.fearTimer, duration)
	releaseEnemyBlock(e)
	e.fearSourceCell = sourceCell
	e.hasFearSource = true
	e.fearTargets = nil
	e.hasFearCheckpoint = false
}

// cell 是原版 `EnemyUnit.cell()`：**四舍五入**到整数格（不是截断）。
//
// ⚠ 同一段机制里两种取格口径并存，抄的时候别互换：原版 `_pollute_around`
// 选圆心时，**没被挡**那一支走 `e.cell()`（四舍五入），**被挡**那一支走
// `int(blocked_by.position)`（截断）。两者在敌人走在格子中间时给出不同的格。
func (e *enemy) cell() (int, int) {
	return int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))
}

// pendingReborn 是原版的 `e.pending_reborn`：倒下等待重生。
func (e *enemy) pendingReborn() bool { return e.rebornAt >= 0 }

// rebornCharge 是原版的 `e.reborn_charge`——重生期吸到的病害层数。它只在
// **重生窗口里**增长（原文「重生期间每0.5s」），重生完成即定住。
func (e *enemy) rebornChargeBonus() float64 {
	if e.rebornCharge == 0 || e.spec.RebornDamageMagic == 0 {
		return 0.0
	}
	return e.atk() * e.spec.RebornDamageMagic * float64(e.rebornCharge)
}

// dodgeVs 是这只敌人针对某个伤害类型的闪避比例。
//
// **恒为 0**，与原版同值：原版 `sim.py:3921` 读 `target.dodge_phys +
// target.talent_dodge_phys`，而 `EnemyUnit.dodge_phys` 是个没有任何地方写过的
// 字段、敌人侧也没有天赋抵挡那一对字段。留着这个方法是为了让"这一路上有没有闪避"
// 这件事**有名字**——写成裸 0 会让下一个人以为这里漏了。
func (e *enemy) dodgeVs(string) float64 { return 0 }

func (e *enemy) p3rImmune(slot string) bool {
	if e == nil || e.spec.P3RArmed == nil || !*e.spec.P3RArmed || len(e.spec.P3R) == 0 {
		return false
	}
	aff, ok := e.spec.P3R[slot]
	return ok && (aff == 2 || aff == 3)
}

// summonFrom 是**机制造出来的敌人**（天桩链的甲/乙/天标）。
//
// 与出怪表里的敌人共用同一个 `enemy` 结构，只有两点不同：
//
//  1. **没有路线**——给一条 `kind: "static"` 的腿。自缚的甲站在装置那一格，
//     乙在扑出去之前也站着，天标钉在干员脚下。`advance` 见到这条腿一步不走，
//     `reachedEnd` 也永远是假（腿没走完），于是它们既不会移动、也不会被判成漏怪。
//  2. **不进 `verdict` 的"这一关有多少敌人"**——`spawns_placed/spawns_total`
//     只数出怪表（原版也如此：那三个数是 `_spawn_cursor` 与 `len(self._spawns)`）。
func (c *simCtx) Summon(template json.RawMessage, cell [2]float64) int {
	var spec SpawnSpec
	if err := json.Unmarshal(template, &spec); err != nil {
		// 模板是 Python 侧生成的，解不开说明两边对不上——静默造一个空单位
		// 比造不出来更糟（那会变成场上一个 0 血的幽灵）。
		panic(fmt.Sprintf("机制递来的召唤模板解不开：%v", err))
	}
	spec.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{cell}}}
	e := newEnemy(spec, c.nextEnemyIndex, cell, c)
	c.nextEnemyIndex++
	*c.enemies = append(*c.enemies, e)
	return e.index
}

// newEnemy 是**所有**敌人生成的唯一入口（出怪表与机制召唤共用）。
//
// 为什么必须只有一个：敌人身上有一批"初始化不变量"，它们的零值**不是**默认值——
// `rebornAt`/`rebornChargeAt` 必须是 -1（0 会被 `pendingReborn()` 读成"正在等
// 重生"，于是这一只在生成的那一帧就被按 `reborn_hp_ratio` 重置了 hp、清空了
// `blockedBy`，还多记一笔重生事件）；`deathTime` 必须是 -1（0 会被读成"在 0 秒
// 就阵亡了"）。
//
// 召唤路径曾经自己拼 `&enemy{}`，恰好漏掉这三个。判决当时没变，但那是运气：
// 甲被"复活"过一次、刚贴上来的阻挡被清掉过一次，只是那几帧里没人受影响。
// 这一类缺口不会自己报错，只会偶尔改一个判决——所以把口子合成一个。
func newEnemy(spec SpawnSpec, index int, position [2]float64, c *simCtx) *enemy {
	// Cached spawn templates are shared by concurrent solver evaluations.
	spec.Immunities = maps.Clone(spec.Immunities)
	spec.RawSources = cloneEnemySources(spec.RawSources)
	hydrateEnemyWeightAndImmunities(&spec)
	spec.IntrinsicCountVisibility = cloneIntrinsic(spec.IntrinsicCountVisibility)
	if spec.CountVisibility != nil {
		v := *spec.CountVisibility
		spec.CountVisibility = &v
	}
	if c != nil && c.spec != nil && sceneUsesCount(c.spec) && (spec.CountVisibility == nil || spec.IntrinsicCountVisibility != nil && (!validIntrinsicRule(spec.IntrinsicCountVisibility) || intrinsicForSpawn(spec) == nil)) {
		c.countError = &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{countVisibilityGap(spec, index)}}
	}
	birthClock := 0.0
	if c != nil && c.time != nil {
		birthClock = *c.time
	}
	e := &enemy{
		countClock:  birthClock,
		spec:        spec,
		trackWindow: isEnemyBossLevelType(spec.LevelType) || spec.LifeCost > 1,
		hp:          spec.HP,
		position:    position,
		index:       index,
		invincible:  spec.Invincible,
		deathTime:   -1.0,
		sim:         c,
		// 重生：窗口从 -1 起步（不在窗口里）；防御力基准按原版在
		// `_build_enemy` 里取一次（`sim.py:1663`）——充能的防御加成按它重算，
		// 二次重生时不会把上次的加成再乘一遍。
		rebornLeft:      spec.RebornLeft,
		rebornAt:        -1.0,
		rebornChargeAt:  -1.0,
		rebornDefBase:   spec.DEF,
		invincibleUntil: -1.0,
		haste:           1.0,
		traceSpeed:      -1.0,
		//: 天桩-乙的自毁时刻从 -1 起步（0 会被读成"开局就该自毁"）。
		diverBoomAt: -1.0,
		resist:      resistNone,
		element:     initEnemyElement(spec),
	}
	if spec.Immunities != nil {
		e.palsy.immune = spec.Immunities["palsyImmune"]
	}
	if n := len(spec.RebornSummons); n > 0 {
		// 原版 `_build_enemy` 就给每只排好这一列（-1 = 不在窗口里，不排拍）
		e.rebornSummonAt = make([]float64, n)
		e.rebornSummonDeadlines = make([]timing.Deadline, n)
		for i := range e.rebornSummonAt {
			e.rebornSummonAt[i] = -1.0
		}
	}
	if isCivilianID(spec.EnemyID) {
		e.civilian = true
		e.friendlyNeutral = true
		e.spec.Unblockable = true
	}
	initAct56Enemy(e)
	initAct55Enemy(e)
	c.bossTarget(e)
	dispatchActivityEnemyInit(e)
	if c != nil && c.ownsProseSkill(&spec) {
		c.hasProseSkills = true
	}
	// The activity hook owns its barrier (including nearby weakness suppression).
	// Override its profile after initialization, never add a second shield.
	if st, ok := getEnemyActState[act54EnemyState](e, act54ID); ok && st.HasP3R {
		if spec.P3RFallDuration != nil && *spec.P3RFallDuration > 0 {
			st.FallDur = *spec.P3RFallDuration
		}
		if spec.ShieldHPRatio > 0 {
			st.BarrierHP = spec.HP * spec.ShieldHPRatio
		}
	} else if spec.ShieldHPRatio > 0 {
		e.shieldHP = spec.HP * spec.ShieldHPRatio
	}
	// Victoria intercepts lethal damage in-place for stone statues.
	if spec.RebornPrefix == "stone." {
		if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && st.Kind == "dugago" {
			e.rebornLeft = 0
		}
	}
	return e
}

func (e *enemy) movementHaste() float64 {
	if e.speedUntil > 0 && e.sim != nil && e.sim.time != nil && e.sim.Now() < e.speedUntil {
		return e.haste * (1 + e.spec.SpeedupMove)
	}
	return e.haste
}

func (e *enemy) reachedEnd() bool {
	return e.legIndex >= len(e.spec.Legs)
}

// legLength 是一条走段的总长（原版 `stage.map.path_length(path)`：逐段直线
// 距离之和）。召唤物要靠它把"还剩几格"换算成时间。
func legLength(pts [][2]float64) float64 {
	total := 0.0
	for i := 1; i < len(pts); i++ {
		dx := pts[i][0] - pts[i-1][0]
		dy := pts[i][1] - pts[i-1][1]
		total += math.Sqrt(dx*dx + dy*dy)
	}
	return total
}

type operator struct {
	harukaBubbleOwner *operator
	swing             *operatorSwing
	hasSwung          bool
	// Separate ownership keeps ordinary stun timers intact on cocoon death.
	cocoon      *enemy
	spec        OperatorSpec
	attackClock timing.Accumulator
	shieldClock timing.Accumulator
	skillClock  timing.Accumulator
	spClock     timing.Accumulator
	freezeClock timing.Accumulator
	dozeClock   timing.Accumulator

	hp                float64
	cell              [2]float64
	pos               [2]float64
	relocateOrigin    [2]int
	hasRelocateOrigin bool
	rangeOffset       [2]int
	blocking          []*enemy
	attackTimer       float64
	//: 【冻结】剩余秒数（原版 `OperatorUnit.freeze_timer`，`unit.py` 的
	//: `Combatant` 字段）。干员侧的冻结 = **缴械**：`_operators_attack` 开头
	//: 有一道 `if op.freeze_timer > 0: continue`（`sim.py:3978`），
	//: **连出手计时器都不走**；但它**不动阻挡**（这是它与晕眩的区别，
	//: 所以不能拿晕眩的字段顶替）。
	//:
	//: ⚠ 这个字段的消费点曾经**整条缺失**：`hurt` 里早就送了
	//: `spec.BlessingSelfFreeze`，但没有任何地方读它——"没有消费点的字段
	//: 就是假完成"，判决上只表现为"某一门干员比原版多出手几次"。
	//: 来源：`hurt`（圣山祝福的自冻结）；递减：`skillTick`。
	freezeTimer       float64
	dozeTimer         float64
	stunTimer         float64
	stunClock         timing.Accumulator
	actedThisFrame    bool
	trenchTauntDelta  float64
	trenchAspdBonus   float64
	infectionAtkPct   float64
	infectionAspd     float64
	kingdomAspdDelta  float64
	act55IgniteDebuff bool
	element           *elementState
	elemBursts        [numElements + 1]elemBurstRuntime
	elemResDown       float64
	elemDefDown       float64
	//: 【增益治疗】（天赋「医者丰碑」）剩余秒数。**从吃到那一刻起算**，
	//: 与光环主人是否还活着**无关**——原版把这句话写在 `RegenAura.tick` 里：
	//: 「增益已经挂在身上了，就算光环本人倒掉也照样跳完」（`talents.py:689`；
	//: ★ 2026-09-26 独立复核更正：原写 `talents.py:811`，那落在
	//: `find_summon_allowance` 的 docstring 里，与光环无关）。
	regenLeft float64
	//: 这份增益的**每秒回复量**（已按势力翻过倍）。与 `regenLeft` 成对：
	//: 归零时两个一起清。
	regenPerSec float64
	//: 已经吃过哪些光环主人的增益（按**光环主人在 `ops` 里的下标**）。
	//: 「不可叠加」= 同一个人只触发一次；按主人分账是因为场上可能不止一位
	//: 带这条天赋的干员，各自独立计数（原版 `granted` 是挂在 aura 上的集合）。
	regenGrantedBy []int
	//: 【全场光环】当前对这**一位**干员生效的攻击力 / 防御力比例（原版
	//: `op.aura_atk_pct` / `op.aura_def_pct`，由 `_refresh_auras` 每帧刷）。
	//:
	//: 为什么每帧刷而不是部署时一次定死：「光环主人开技能期间效果加倍」是
	//: 随时间变的。多条光环**相加**（不是连乘）。
	//:
	//: 怎么折进面板：原版是 `self.atk * (1 + … + aura_atk_pct)`，也就是光环
	//: 的贡献 = `self.atk × aura_atk_pct`，其中 `self.atk` 是**底子**（不含技能
	//: 增益）。Go 侧 `spec.ATK` 正是那个底子——所以加成是**加上去**、
	//: 不是在技能面板上**乘上去**（两者在有技能时不等价）。
	inspiredATK, inspiredDEF float64
	auraAtkPct               float64
	auraDefPct               float64
	flwr2Buff                *flwr2Buff
	allyBlockBonus           int
	retreated                bool
	//: 这一次部署**实际付出的**费用（`_do_deploy` 里扣多少就记多少）。
	//: 只给特性「撤退时返还初始部署费用」那一族用（翎羽）——退的是**付出去的**，
	//: 不是面板上的 `DeployCost`（潜能/信赖/天赋都会改它，两处取法迟早分叉）。
	paidCost    int
	leftAt      float64
	deathTime   float64
	damageTaken float64
	//: 造它的那个模拟器。与敌人同款的反向指针：受伤入账要写一条"阵亡"留痕
	//: （时刻＋累计承伤），而 `take()` 有五个调用点——给它加参数就迟早会漏一个。
	sim *simCtx
	//: 阵亡痕迹是否已经写过（`take` 与机制的直伤两条路都要过 `hurt`）。
	deathLogged bool
	slot        int //: 列表下标 = 部署顺序（敌人挑"最后部署的"要看它）
	//: **这一次部署**的身份号（每次部署递增）。原版每次落地都是新的
	//: `OperatorUnit` 对象，明识形态的"标记退场"记的是对象身份；Go 侧一名
	//: 干员复用同一个结构体，用这个号代替——"撤了再下同一个人"因此不算同一个。
	deploySeq     int
	nextBlockScan int
	deploymentRow int // one-based original plan row, zero for unscheduled units
	dreamCells    map[[2]int]bool
	// M-X1 通用召唤物/装置归属与离场清理字段
	isSummon      bool
	owner         *operator
	deploySlots   int
	exitHookFired bool
	onExit        func(op *operator, t float64, verdict *Verdict)
	//: 「圣山的祝福」的免死**这一局用过没有**（原版 `blessing_used`，
	//: unit.py:492：一次部署只免一回）。
	blessingUsed bool
	//: 欠下的那次"攻击范围内全体敌人冻结"的秒数（原版 `blessing_freeze`，
	//: unit.py:495）。免死发生在掉血那一刻，而那里够不着地图，所以先记在这里、
	//: 由下一帧的 `blessingTick` 兑现——差一帧，与原版同。
	blessingFreeze float64

	// ---- 层数护盾（原版 `OperatorUnit.shield_*`，`unit.py:412-421`）
	//:
	//: 语义是**次数制抵挡**、不是一条可以吸的血条：`interval` 秒加一层、上限
	//: `maxLayers` 层、部署时给 `layers` 层，**任何一次受伤消耗一层并把这一下
	//: 整笔归零**（`unit.py:613-620`）。破裂时按 `breakHeal` 回血、按 `breakSP`
	//: 给技力——位置在屏障分支**之前**（伤判顺序：先裂、先回血，再把伤害归零）。
	//:
	//: 为什么单列一段而不是蹭 `blessingUsed` 之类的现成字段：它是**唯一会
	//: 把伤害整笔吃掉**的干员侧机制，而这一族在 Go 里长期**一个字都没有**。
	//: 代价实测（`tr02`，单人泥岩）：原版她前三下**一下都没挨**（`take(0)`），
	//: Go 每下按 5% 保底扣 14.5 ⇒ 她在 Go 里提前阵亡、187.33s 三漏判负，
	//: 而原版打到 430.13s、零漏。判决四项里**只看得到这个结果，看不到原因**。
	shieldLayers    int     //: 当前层数
	shieldMaxLayers int     //: 上限
	shieldBreaks    int     //: 累计破裂几层（层数会被补回来，看它看不出发生过几次）
	shieldTimer     float64 //: 「每 N 秒加一层」的计时
	shieldInterval  float64
	shieldBreakHeal float64 //: 破裂回血（原版是 `ratio × max_hp`，部署时算死）
	shieldBreakSP   float64 //: 破裂给技力

	// ---- 通用机制模块运行态（mech_block_camo / mech_summon_form）
	blockCamo  *MechBlockCamoState
	summonPool *MechSummonPool
	formState  *MechFormState

	// ---- 技能状态（`skill.go`；没有技能槽时这几个字段一直不动）
	//:
	//: 每次部署都**从零起**（原版每次部署都是一个全新的 `OperatorUnit` 对象，
	//: 这里复用对象，所以得自己清）：见 `runSim` 的部署那一段。
	sp          float64 //: 当前技力
	spCharges   int     //: 这一局开过几次（`once_per_battle` 与"第二次及以后"要看它）
	skillActive bool
	skillTimer  float64
	ammoLeft    int
	skillReq    bool //: 手动开技能的请求，`skillTick` 里消费
	autoSkill   bool //: 来自**这一次部署**的 `DeploySpec.AutoSkill`

	//: 天赋「强击瓶专家」的剩余轮数。**部署后首次开技**时置为 `spec.PowerAttackCount`
	//: （原版 `sim.py:2448` 读 `sp_charges == 0`，位置在它自增**之前**），
	//: 之后每出一轮扣一层。每次部署都从 0 起——所以它和技能状态一起清。
	powerAttackLeft float64
	// Timed on-heal dodge, independent of innate dodge. Reset on deployment.
	dodgeGrantLeft float64
	dodgeGrantProb float64

	// ---- 隐德来希（char_4010_etlchi）机制状态
	entelechiaSteal        *entelechiaStealStore
	entelechiaRuntime      *EntelechiaRuntime
	entelechiaDOTTargets   map[*enemy]float64
	entelechiaPulseTimer   float64
	entelechiaLowHPTrigger bool

	// ---- 丰川祥子（char_4182_oblvns）机制状态
	sakikoStore               *sakikoOrdinaryStore
	sakikoSineBindings        []*sakikoFreeSineBinding
	sakikoMotions             map[int]*sakikoNoteMotion
	sakikoState               *sakikoRuntimeState
	sakikoFeverDeathPrevented bool

	// ---- 黍（char_2025_shu）机制状态
	shuState *ShuBattleState
	//: 黍天赋一给的「生命回复速度」属性（每秒回复量）。PRTS 备注明确：
	//: 地块回血的提供方式是增加生命回复速度、不受治疗加成与禁疗影响，
	//: 所以它不走 `heal()`（治疗类能力），而是累加到本字段、每帧按秒结算。
	shuRecoveryPerSec float64
	//: 天赋二「天有四时」与技能三「离离枯荣」的**动态面板加成**。
	//: 它们随场上职业构成、编队【岁】人数、地面敌人是否踩田逐帧变化，
	//: 所以不能写进 `OperatorSpec`（那是部署前算好的静态快照）。
	shuMaxHpPct float64
	shuAspd     float64
	shuAtkPct   float64

	// ---- 逻各斯（char_4133_logos）机制状态
	//: 技能二的锁定目标/层数/计时器与技能一的斩杀计数都住在这里。
	//: 天赋二与技能三没有跨帧状态（前者挂在敌人身上，后者走既有面板链）。
	logosState *LogosBattleState

	// ---- 乌尔比安（char_4145_ulpia）机制状态
	ulpiaState     *UlpiaBattleState
	ulpiaAuraMaxHP float64
	ulpiaAuraAtk   float64

	// ---- 阿斯卡纶（char_4132_ascln）机制状态
	asclnRuntime *AsclnRuntime

	// ---- 提丰（char_2012_typhon）机制状态
	typhonRuntime *TyphonRuntime

	// ---- 塔露拉（char_4247_oxi）机制状态
	oxiRuntime *OxiRuntime

	// ---- 冻河（char_4244_tocka）机制状态
	tockaRuntime *TockaRuntime

	// ---- 国度（char_4246_dminon）机制状态
	dminonRuntime *DminonRuntime

	// ---- 圣聆初雪（char_1046_sbell2）机制状态
	sbell2Runtime *Sbell2Runtime
	// ---- 机械师（char_4230_mcnist）机制状态
	mcnistRuntime *McnistRuntime
	// ---- 赤刃明霄陈（char_1050_chen3）机制状态
	chen3State *chen3CombatState
	// ---- 望（char_2027_wang）机制状态
	wangState *wangBattleState
	// ---- 维什戴尔（char_1035_wisdel）机制状态
	wisdelState *wisdelCombatState
	wisdelWard  *wisdelWard
	// ---- 电弧（char_4195_radian）机制状态
	radianState *RadianCombatState
	radianToken *RadianTokenEntity
	// ---- 令（char_2023_ling）机制状态
	lingState *LingCombatState
	lingToken *LingTokenEntity

	// ---- 零冲突插件干员运行态槽位（部署时清零）
	handlerState any
	unhealable   bool

	// ---- 引擎级概率事件（V-2 裁定后由期望值改精确抽样） ----
	//
	// `probRNG` 是这位干员的抽样器，种子来自**规格**（`OperatorSpec.RNGSeed`）。
	// 它与 `logosRNG` 共用同一套取数口（`prob_rng.go`），只是**实例分开**：
	// 逻各斯那条链有自己的证据包与 seed，引擎级事件用这一份。
	probRNG *probRNG
	//: 种子事件只打一次，而且**在第一次真的抽签时**才打：没有概率事件的干员
	//: 不该在判决里多出一条与它无关的标注。
	probRNGAnnounced bool
	//: 抽签数 / 命中数分开记（只报命中数看不出闸有没有在跑）。
	procRolls int
	procHits  int
	healRolls int
	healHits  int
}

// operatorProbSeed 取这位干员的抽样种子：规格优先，缺失时回落到
// 逻各斯证据包里的那一份（手工规格可能只填了后者），再缺就是写死的默认值。
//
// ⚠ 三处都不生成随机数——种子只有一个来源，就是规格。
func operatorProbSeed(spec OperatorSpec) uint64 {
	if spec.RNGSeed != 0 {
		return spec.RNGSeed
	}
	if spec.LogosSource != nil && spec.LogosSource.RNGSeed != 0 {
		return spec.LogosSource.RNGSeed
	}
	return defaultProbRNGSeed
}

// ensureProbRNG 取（必要时建）抽取器。手工构造的 `operator`（测试夹具）没有
// 走部署分支，这里按规格补一个，保证"同一份规格 ⇒ 同一条序列"仍然成立。
func (o *operator) ensureProbRNG() *probRNG {
	if o.probRNG == nil {
		o.probRNG = newProbRNG(operatorProbSeed(o.spec))
	}
	return o.probRNG
}

// probChance 是一次**引擎级**概率判定：抽一次签，并把 seed 标注补进判决。
//
// `kind` 只用于痕迹与计数分账（`talent_proc` / `talent_extra_heal`），
// 不参与判定。命中时调用方自己写语义事件。
func (o *operator) probChance(p float64, kind string, t float64, verdict *Verdict) bool {
	if p <= 0 {
		return false
	}
	rng := o.ensureProbRNG()
	if !o.probRNGAnnounced {
		o.probRNGAnnounced = true
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "prob_rng_seed",
				Who: fmt.Sprintf("%s seed=%d", o.spec.Name, operatorProbSeed(o.spec)),
			})
		}
	}
	hit := rng.chance(p)
	if kind == "talent_proc" {
		o.procRolls++
		if hit {
			o.procHits++
		}
	} else if kind != "talent_dodge" {
		o.healRolls++
		if hit {
			o.healHits++
		}
	}
	return hit
}

func (o *operator) alive() bool { return o.hp > 0 && !o.retreated }

// heal 是原版 `Combatant.heal`：回复**夹在生命上限**，返回**实际回复量**
// （不是治疗量）。返回值要拿去记日志与累计，所以不能只改 hp 就完事。
//
// ⚠ 这是干员回血的**唯一入口**（与 `hurt` 对称）。受击有 `OPDMG` 痕迹而回血
// 什么都没有的时候，"Go 的人倒得更早但累计承伤反而更少"这种差异只能瞎猜：
// 承伤少而倒得早，要么是治疗没走到，要么是有一路伤害不留痕。
func (o *operator) heal(amount float64) float64 {
	before := o.hp
	o.hp = math.Min(o.maxHP(), o.hp+math.Max(0, amount))
	got := o.hp - before
	if got > 0 && o.sim != nil {
		if cs, ok := getCtxActState[victoriaCh11CtxState](o.sim, victoriaCh11ID); ok && cs.Bleeds[o] != nil {
			delete(cs.Bleeds, o)
			if o.sim.time != nil {
				steamEvent(o.sim, *o.sim.time, "ch11_bleed_cleansed", o.spec.Name)
			}
		}
	}
	if traceOn && o.sim != nil && got > 0 {
		trace("OPHEAL t=%.4f op=%s want=%.3f got=%.3f hp=%.3f max=%.3f",
			*o.sim.time, o.spec.Name, amount, got, o.hp, o.maxHP())
	}
	return got
}

// grantTalentDodge 授出/续期一份**限时闪避**（天赋「烟雾加装」）。
//
// 两处口径：
//   - **取 max 续期**，不覆盖：与 `sluggishTimer` / `regenLeft` / `shieldTimer`
//     全仓一致的写法。覆盖会让"连续治疗"把剩余时间越续越短。
//   - 上一份已经过期（`left <= 0`）时先把比例清掉再挂新的：否则「吃了 25% 的人
//     过期后又吃到 10%」会留下 25%。
func (o *operator) grantTalentDodge(prob, seconds float64) {
	if prob <= 0 || seconds <= 0 {
		return
	}
	if o.dodgeGrantLeft <= 0 {
		o.dodgeGrantProb = 0
	}
	o.dodgeGrantProb = math.Max(o.dodgeGrantProb, prob)
	o.dodgeGrantLeft = math.Max(o.dodgeGrantLeft, seconds)
}

// talentTick 是天赋授出的**限时**效果的递减（帧序 5.6：光环/增益治疗之后、
// 我方出手之前）。
//
// 位置的理由：本帧刚授出的那一份，本帧敌方出手（帧序 7）**就该吃得上**——
// 放到帧末递减会让「刚治完就被打」的那一下就白挂。
func talentTick(ops []*operator, dt float64) {
	for _, op := range ops {
		if op.dodgeGrantLeft <= 0 {
			continue
		}
		op.dodgeGrantLeft -= dt
		// Repeated 1/30 s ticks can leave a sub-nanosecond residue at expiry.
		if op.dodgeGrantLeft <= 1e-9 {
			op.dodgeGrantLeft = 0
			op.dodgeGrantProb = 0
		}
	}
}

const (
	sakikoNoteSpeed     = 1.3
	sakikoNoteHitRadius = 0.25
)

type sakikoNoteMotion struct {
	pos      [2]float64
	dir      [2]float64
	turn     sakikoOrdinaryTurn
	sine     *sakikoOrdinarySine
	positive bool
}

func sakikoUnitDirOrDefault(from, to, fallback [2]float64) [2]float64 {
	dx, dy := to[0]-from[0], to[1]-from[1]
	l := math.Hypot(dx, dy)
	if l == 0 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	return [2]float64{dx / l, dy / l}
}

func sakikoSineTangent(s sakikoOrdinarySine, t float64) [2]float64 {
	x := (t - s.entered) * sakikoNoteSpeed
	period := math.Min(3, math.Floor(x/(2*math.Pi))+1)
	dydx := s.sign * 0.3 * period * math.Cos(x)
	tx := s.axis[0] - s.axis[1]*dydx
	ty := s.axis[1] + s.axis[0]*dydx
	l := math.Hypot(tx, ty)
	if l == 0 || math.IsNaN(l) || math.IsInf(l, 0) {
		return s.axis
	}
	return [2]float64{tx / l, ty / l}
}

func sakikoPointToSegmentDist(p, a, b [2]float64) float64 {
	abx, aby := b[0]-a[0], b[1]-a[1]
	lenSq := abx*abx + aby*aby
	if lenSq == 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	u := ((p[0]-a[0])*abx + (p[1]-a[1])*aby) / lenSq
	if u < 0 {
		u = 0
	} else if u > 1 {
		u = 1
	}
	cx, cy := a[0]+u*abx, a[1]+u*aby
	return math.Hypot(p[0]-cx, p[1]-cy)
}

func (o *operator) setSakikoSineBinding(id int, b *sakikoFreeSineBinding) {
	if id < 0 {
		return
	}
	for len(o.sakikoSineBindings) <= id {
		o.sakikoSineBindings = append(o.sakikoSineBindings, nil)
	}
	o.sakikoSineBindings[id] = b
}

func (o *operator) getSakikoSineBinding(id int) *sakikoFreeSineBinding {
	if id >= 0 && id < len(o.sakikoSineBindings) {
		if b := o.sakikoSineBindings[id]; b != nil && b.id == id {
			return b
		}
	}
	for _, b := range o.sakikoSineBindings {
		if b != nil && b.id == id {
			return b
		}
	}
	return nil
}

func (o *operator) initSakikoNoteMotion(id int, hadTargetAtLaunch bool, origin, targetPos [2]float64, positive bool) {
	if o.sakikoMotions == nil {
		o.sakikoMotions = make(map[int]*sakikoNoteMotion)
	}
	turn, _ := newSakikoOrdinaryTurn(o.spec, hadTargetAtLaunch)
	dir := [2]float64{1, 0}
	if hadTargetAtLaunch {
		dir = sakikoUnitDirOrDefault(origin, targetPos, dir)
	}
	o.sakikoMotions[id] = &sakikoNoteMotion{
		pos:      origin,
		dir:      dir,
		turn:     turn,
		positive: positive,
	}
}

func (o *operator) ensureSakikoMotion(id int, sn *sakikoStoredNote, t float64) *sakikoNoteMotion {
	if o.sakikoMotions == nil {
		o.sakikoMotions = make(map[int]*sakikoNoteMotion)
	}
	if m := o.sakikoMotions[id]; m != nil {
		return m
	}
	if b := o.getSakikoSineBinding(id); b != nil {
		pos, err := b.trajectory.position(t)
		if err != nil {
			pos = b.trajectory.origin
		}
		turn, _ := newSakikoOrdinaryTurn(o.spec, false)
		m := &sakikoNoteMotion{
			pos:      pos,
			dir:      sakikoSineTangent(b.trajectory, t),
			turn:     turn,
			positive: b.trajectory.sign > 0,
		}
		o.sakikoMotions[id] = m
		return m
	}
	hadTarget := sn.state.target >= 0
	turn, _ := newSakikoOrdinaryTurn(o.spec, hadTarget)
	m := &sakikoNoteMotion{
		pos:      [2]float64{float64(o.cell[0]), float64(o.cell[1])},
		dir:      [2]float64{1, 0},
		turn:     turn,
		positive: id%2 == 0,
	}
	o.sakikoMotions[id] = m
	return m
}

// entelechiaTick 驱动隐德来希（char_4010_etlchi）的周期性自愈脉冲与 DoT 法术脉冲。
func entelechiaTick(ops []*operator, dt, t float64, verdict *Verdict) {
	for _, op := range ops {
		if op.spec.CharID != "char_4010_etlchi" || !op.alive() {
			continue
		}
		op.entelechiaPulseTimer += dt
		if op.entelechiaPulseTimer >= 1.0 {
			op.entelechiaPulseTimer -= 1.0
			activeTargets := make([]*enemy, 0, len(op.entelechiaDOTTargets))
			for e, expire := range op.entelechiaDOTTargets {
				if e == nil || !e.alive() || e.leaked || e.offMap || t > expire {
					delete(op.entelechiaDOTTargets, e)
					continue
				}
				activeTargets = append(activeTargets, e)
			}
			hasEffect := len(activeTargets) > 0
			// 1. 自身回血脉冲（仅场上存在存活萃血目标时触发）
			_, _ = op.consumeEntelechiaRecoveryPulse(t, hasEffect, verdict)
			// 2. 目标 DoT 脉冲
			sort.Slice(activeTargets, func(i, j int) bool {
				return activeTargets[i].index < activeTargets[j].index
			})
			for _, e := range activeTargets {
				_, _ = op.consumeEntelechiaDOTPulse(t, e, verdict)
				if !e.alive() {
					delete(op.entelechiaDOTTargets, e)
				}
			}
		}
	}
}

// sakikoTick 驱动丰川祥子（char_4182_oblvns）的音符飞行轨迹、索敌追踪、转向与碰撞命中结算。
func sakikoTick(ops []*operator, enemies []*enemy, dt, t float64, verdict *Verdict) {
	for _, op := range ops {
		if op.spec.CharID != "char_4182_oblvns" || op.sakikoStore == nil {
			continue
		}
		// 若已阵亡或撤退，清理自由音符
		if !op.alive() {
			op.sakikoStore.sourceRetreat()
			continue
		}

		// 构造有效敌人候选
		candidates := make([]sakikoNoteCandidate, 0, len(enemies))
		for _, e := range enemies {
			if e.alive() && !e.spec.IsFlying {
				candidates = append(candidates, sakikoNoteCandidate{
					index:    e.index,
					position: e.position,
				})
			}
		}

		// 逐个音符驱动状态
		for id, sn := range op.sakikoStore.notes {
			if sn.state.phase == sakikoNoteRemoved {
				continue
			}
			motion := op.ensureSakikoMotion(id, sn, t)

			// 1. 自由状态（正弦轨迹飞行与索敌）
			if sn.state.phase == sakikoNoteFree {
				if sn.state.target >= 0 {
					targetIdx := sn.state.target
					valid := false
					for _, e := range enemies {
						if e.index == targetIdx && e.alive() {
							valid = true
							motion.dir = sakikoUnitDirOrDefault(motion.pos, e.position, motion.dir)
							break
						}
					}
					motion.pos[0] += motion.dir[0] * sakikoNoteSpeed * dt
					motion.pos[1] += motion.dir[1] * sakikoNoteSpeed * dt
					_ = op.sakikoStore.update(id, t, valid, -1)
					if sn.state.phase == sakikoNoteTracking {
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
						})
					}
				} else {
					binding := op.getSakikoSineBinding(id)
					if binding != nil && sn.state.freeGeneration == binding.generation {
						pos, err := binding.acquire(t, candidates)
						if err != nil {
							sn.state.phase = sakikoNoteRemoved
							continue
						}
						motion.pos = pos
						motion.dir = sakikoSineTangent(binding.trajectory, t)
						if sn.state.phase == sakikoNoteTracking {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
							})
						}
					} else if motion.sine != nil {
						pos, err := motion.sine.position(t)
						if err != nil {
							sn.state.phase = sakikoNoteRemoved
							continue
						}
						motion.pos = pos
						motion.dir = sakikoSineTangent(*motion.sine, t)
						_ = op.sakikoStore.acquire(id, t, pos, candidates)
						if sn.state.phase == sakikoNoteTracking {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
							})
						}
					} else {
						_ = op.sakikoStore.acquire(id, t, motion.pos, candidates)
						if sn.state.phase == sakikoNoteTracking {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
							})
						}
					}
				}
			}

			// 2. 追踪状态（接入 sakiko_note_turn 加权转向与空间碰撞核）
			if sn.state.phase == sakikoNoteTracking {
				targetIdx := sn.state.target
				var target *enemy
				for _, e := range enemies {
					if e.index == targetIdx {
						target = e
						break
					}
				}
				if target == nil || !target.alive() {
					_ = sn.state.update(t, false, -1)
					if binding := op.getSakikoSineBinding(id); binding != nil && sn.state.freeGeneration == binding.generation+1 {
						if nb, err := binding.reenter(t, motion.pos, motion.dir, motion.positive); err == nil {
							op.setSakikoSineBinding(id, nb)
						}
					} else if s, err := newSakikoOrdinarySine(op.spec, t, motion.pos, motion.dir, motion.positive); err == nil {
						motion.sine = &s
					}
					continue
				}

				_ = sn.state.update(t, true, target.index)

				dist := math.Hypot(target.position[0]-motion.pos[0], target.position[1]-motion.pos[1])
				hit := dist <= sakikoNoteHitRadius
				if !hit {
					if nextDir, err := motion.turn.next(motion.dir, motion.pos, target.position); err == nil {
						motion.dir = nextDir
					}
					step := sakikoNoteSpeed * dt
					nextPos := [2]float64{
						motion.pos[0] + motion.dir[0]*step,
						motion.pos[1] + motion.dir[1]*step,
					}
					if sakikoPointToSegmentDist(target.position, motion.pos, nextPos) <= sakikoNoteHitRadius {
						hit = true
					}
					motion.pos = nextPos
				}

				if hit {
					dealt, err := op.sakikoStore.hit(t, id, target, 0, 0)
					if err == nil {
						if dealt > 0 && op.sakikoState != nil && op.spec.SakikoSource != nil && op.spec.SakikoSource.Talent2FeverCount > 0 {
							op.sakikoState.addFever(op.spec.SakikoSource.Talent2FeverCount, t, op.spec.Name, verdict)
						}
						verdict.DamageDealt += dealt
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "sakiko_note_hit", Who: op.spec.Name,
						})
						if !target.alive() && !target.pendingReborn() {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "kill", Who: target.spec.Name,
							})
						}
					}
				}
			}
		}
	}
}

func (o *operator) blockedWeight() int {
	w := 0
	for _, b := range o.blocking {
		if b != nil {
			w += b.blockCost()
		}
	}
	return w
}

// effectiveBlockLimit 返回干员当前动态有效阻挡上限（含专属机制、block_override、form_switch）。
func (o *operator) effectiveBlockLimit() int {
	limit := o.spec.BlockCnt
	// 黍「嘉禾盈仓」：技能开启期间阻挡数 +block_cnt。
	if o.spec.CharID == shuCharID && o.shuState != nil && o.skillActive &&
		o.shuState.Config.Slot == 2 {
		limit += o.shuState.Config.S2BlockBonus
	}
	// 乌尔比安：技能二「必须维系的界限」阻挡数 +1，以及模组Y 达到 9 层击杀叠加后阻挡数 +1
	if o.spec.CharID == ulpiaCharID && o.ulpiaState != nil {
		limit += o.ulpiaBlockCntBonus()
	}
	if m, ok := operatorHandlerFor(o.spec.CharID).(BlockCountModifier); ok {
		limit = m.ModifyBlockCount(o, limit)
	} else if o.owner != nil {
		if m, ok := operatorHandlerFor(o.owner.spec.CharID).(BlockCountModifier); ok {
			limit = m.ModifyBlockCount(o, limit)
		}
	}
	if len(registeredActivityBattleHooks) > 0 {
		limit = dispatchActivityOperatorBlockCount(o, limit)
	}
	limit += o.allyBlockBonus
	if o.blockCamo != nil {
		limit = EffectiveBlockLimit(o, limit, o.blockCamo)
	}
	if o.formState != nil {
		limit = o.formState.ModifyBlockCount(limit)
	}
	return limit
}

// canBlock 对应 `OperatorUnit.can_block`：飞行单位挡不住，阻挡位满也挡不住。
func (o *operator) canBlock(e *enemy) bool {
	if e.civilianBlocksDisabled() || e.spec.IsFlying || e.isDowned() || e.isLevitated() || o.imprisoned() || o.dozeTimer > 0 || o.stunTimer > 0 {
		return false
	}
	limit := o.effectiveBlockLimit()
	return limit > 0 && o.blockedWeight()+e.blockCost() <= limit
}

// runSim 把一份规格推成判决。
func runSim(spec *Spec) (*Verdict, error) {
	return runSimContext(context.Background(), spec)
}

// runSimContext cancels at initialization and frame boundaries. A cancelled run
// returns no verdict: an unfinished battle is not a simulation result.
func runSimContext(cancelCtx context.Context, spec *Spec) (*Verdict, error) {
	if err := cancelCtx.Err(); err != nil {
		return nil, err
	}
	if err := validateBlockOffset(spec.BlockOffsetProgress); err != nil {
		return nil, err
	}
	if gaps := specMechanismGaps(spec); len(gaps) > 0 {
		return nil, &mechanisms.IncompleteError{Placeholders: gaps}
	}
	if len(spec.Unsupported) > 0 {
		return nil, fmt.Errorf("这一局用到了最小版本还没覆盖的机制，不跑：%v",
			spec.Unsupported)
	}
	if err := validateLogicFPS(spec.FPS); err != nil {
		return nil, err
	}
	// **关卡特有机制按需取用**（mech 包）：点名的名字取不到就整场拒跑，
	// 见 `mech.Load` 与 wire.go 里那段注释。规格按名字一起交出去。
	mechanisms, err := mech.Load(spec.MechConfig, spec.Mechanisms...)
	if err != nil {
		return nil, err
	}
	start := time.Now()

	dt := gameLogicDT
	cost := spec.CostInit
	costTimer := 0.0
	var costClock timing.Accumulator
	life := spec.Life

	// Preserve request identity across deadline sorting and automatic retries.
	type scheduledDeploy struct {
		DeploySpec
		row int
	}
	deploys := make([]scheduledDeploy, len(spec.Deploys))
	for i, d := range spec.Deploys {
		deploys[i] = scheduledDeploy{d, i + 1}
	}
	// Timed-only legacy specs keep deadline ordering. Mixed specs preserve plan
	// order; timed requests can bypass a blocked automatic queue independently.
	hasAutomatic := false
	for _, d := range deploys {
		if d.WaitForCost || d.PlanOrder {
			hasAutomatic = true
			break
		}
	}
	if !hasAutomatic {
		sort.SliceStable(deploys, func(i, j int) bool { return deploys[i].Time < deploys[j].Time })
	}
	skillUses := append([]SkillUseSpec(nil), spec.SkillUses...)
	sort.SliceStable(skillUses, func(i, j int) bool { return skillUses[i].Time < skillUses[j].Time })
	//: 撤退请求：与部署／开技能同一套「按时刻排序的队列」。**排序是必须的**：
	//: 计划里的撤退顺序不保证按时间写，而下面那个循环只吃队首。
	retreats := append([]RetreatSpec(nil), spec.Retreats...)
	sort.SliceStable(retreats, func(i, j int) bool { return retreats[i].Time < retreats[j].Time })
	entityDeploys := append([]EntityDeploySpec(nil), spec.EntityDeploys...)
	sort.SliceStable(entityDeploys, func(i, j int) bool { return entityDeploys[i].Time < entityDeploys[j].Time })
	skillStops := append([]SkillStopSpec(nil), spec.SkillStops...)
	sort.SliceStable(skillStops, func(i, j int) bool { return skillStops[i].Time < skillStops[j].Time })

	var ops []*operator
	var enemies []*enemy

	onField := map[string]*operator{} //: char_id → 当前在场的那一个（含已阵亡的）
	leader := svrashSquad(spec)
	lastLeft := map[string]int64{}              //: char_id → 最近一次离场时刻
	lastLeftRedeployMul := map[string]float64{} //: char_id → 离场时的再部署冷却倍率（如 P3R 交接 0.2）

	cursor := 0
	steamWaveStart := -1.0
	spawns := spec.Spawns
	bossQueueReleased := false
	for _, sp := range spawns {
		if sp.BossWave > 0 {
			spawns = append([]SpawnSpec(nil), spawns...)
			sort.SliceStable(spawns, func(i, j int) bool { return spawns[i].BossWave < spawns[j].BossWave })
			break
		}
	}
	for _, sp := range spawns {
		if sp.BlackSnakeWave > 0 || sp.AfterSteamWave {
			spawns = append([]SpawnSpec(nil), spawns...)
			sort.SliceStable(spawns, func(i, j int) bool {
				if spawns[i].AfterSteamWave != spawns[j].AfterSteamWave {
					return !spawns[i].AfterSteamWave
				}
				return spawns[i].BlackSnakeWave < spawns[j].BlackSnakeWave
			})
			break
		}
	}
	spawnsPlaced := 0
	verdict := &Verdict{
		Life:           life,
		SpawnsTotal:    len(spec.Spawns),
		deviceCells:    discoverActivityDeviceCells(spec),
		LeakEvents:     [][3]any{},
		DeployRejected: [][3]any{},
		CostDenied:     [][4]any{},
		Events:         []Event{},
	}
	// 每个单位对象只建一次，重复部署时复用（血量在那一刻重置）
	objs := make([]*operator, len(spec.Operators))
	for i := range spec.Operators {
		os := spec.Operators[i]
		c := [2]float64{float64(os.Cell[0]), float64(os.Cell[1])}
		objs[i] = &operator{spec: os, leftAt: -1, cell: c, pos: c}
	}

	t := 0.0
	frameNo := 0
	successfulDeploys := 0
	// 机制看到的世界：**读**用只读视图，**写**一律走效果请求，由主循环施加
	// （帧内顺序的权威只有一处）。空机制时这一层不产生任何行为——`Empty()` 直接跳。
	animations, err := loadAnimations()
	if err != nil {
		return nil, err
	}
	ctx := &simCtx{animations: animations, life: &life, spec: spec, objs: &objs, ops: &ops, onField: onField, lastLeft: lastLeft, enemies: &enemies, mechanisms: mechanisms,
		time: &t, frame: &frameNo, verdict: verdict, cost: &cost,
		//: 召唤物的下标发号从**出怪表之后**开始。见 `simCtx.nextEnemyIndex`。
		nextEnemyIndex: len(spec.Spawns)}
	if raw := spec.MechConfig[string(mech.FarmlandID)]; len(raw) > 0 {
		ctx.farmland = mechanisms.Farmland()
		if ctx.farmland == nil {
			return nil, missingFarmlandAccess()
		}
		var field struct {
			Severed [][2]int `json:"severed"`
		}
		if err := json.Unmarshal(raw, &field); err != nil {
			return nil, err
		}
		for _, cell := range field.Severed {
			ctx.valves = append(ctx.valves, flowValve{cell: cell, hpRatio: 1})
		}
	}
	if rawDream, ok := spec.MechConfig[string(mech.Act56DreamID)]; ok && len(rawDream) > 0 {
		var dspec mech.Act56DreamSpec
		if err := json.Unmarshal(rawDream, &dspec); err == nil {
			ctx.dreamCells = make(map[[2]int]bool, len(dspec.DreamCells)+len(dspec.BeaconCells)*5)
			for _, c := range dspec.DreamCells {
				ctx.dreamCells[c] = true
			}
			dirs := [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}}
			for _, bc := range dspec.BeaconCells {
				for _, d := range dirs {
					ctx.dreamCells[[2]int{bc[0] + d[0], bc[1] + d[1]}] = true
				}
			}
			ctx.act56SkillBBMuls = dspec.SkillBBMuls
			ctx.act56TalentBBAdds = dspec.TalentBBAdds
			ctx.act56EnemyOverwrites = dspec.EnemyOverwrites
		}
	}
	// 干员在这里才拿得到 ctx（对象数组比 ctx 先建），所以回填一次。
	for _, o := range objs {
		if o != nil {
			o.sim = ctx
		}
	}
	if err := cancelCtx.Err(); err != nil {
		return nil, err
	}
	startErr := mechanisms.Start(ctx)
	if err := cancelCtx.Err(); err != nil {
		return nil, err
	}
	if startErr != nil {
		return nil, startErr
	}
	dispatchActivityBattleStart(ctx, spec)
	verdict.initialDP, verdict.dpCap, verdict.dpStep = cost, spec.CostMax, spec.CostTime
	if cs, ok := getCtxActState[act54CtxState](ctx, act54ID); ok && cs.Enabled {
		verdict.replaceCells = cs.ReplaceCells
	}

	if cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok && cs.Cfg.H11 != nil {
		ctx.initH11(cs.Cfg.H11)
	}
	won := false
	for t < spec.MaxTime {
		if err := cancelCtx.Err(); err != nil {
			return nil, err
		}
		// ---- 0. 费用回复（1689-1692）
		costTimer = costClock.StepTime(costTimer, 1)
		if spec.CostTime > 0 && costClock.TimeAtLeast(spec.CostTime) {
			costTimer = costClock.ConsumeTime(spec.CostTime)
			cost = math.Min(spec.CostMax, cost+1.0)
		}

		// ---- 1. 部署（1694-1695 → _do_deploy 2117）
		pending := deploys[:0]
		autoBlocked := false
		for _, d := range deploys {
			if d.WaitForCost && autoBlocked {
				pending = append(pending, d)
				continue
			}
			if d.Time > t {
				pending = append(pending, d)
				if d.WaitForCost {
					autoBlocked = true
				}
				continue
			}
			if d.Index < 0 || d.Index >= len(objs) {
				return nil, fmt.Errorf("部署时刻 %.3fs 的 index=%d 越界（共 %d 个干员）",
					d.Time, d.Index, len(objs))
			}
			op := objs[d.Index]
			if trapDeployer, ok := isRegisteredActivityTrapKey(d.CharID); ok {
				if float64(d.Cost) > cost {
					if d.WaitForCost {
						pending = append(pending, d)
						autoBlocked = true
						continue
					}
					verdict.CostDenied = append(verdict.CostDenied,
						[4]any{t, op.spec.Name, d.Cost, cost})
					continue
				}
				if trapDeployer.DeployStageTrap(ctx, d.CharID, op.spec.Cell) {
					cost = math.Max(0, cost-float64(d.Cost))
					successfulDeploys++
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "deploy", Who: op.spec.Name})
				} else {
					verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, op.spec.Name, "装置部署目标格无效"})
				}
				continue
			}
			if mech.IsFlipboardKey(d.CharID) || d.CharID == mech.TrapGrenade {
				if float64(d.Cost) > cost {
					if d.WaitForCost {
						pending = append(pending, d)
						autoBlocked = true
						continue
					}
					verdict.CostDenied = append(verdict.CostDenied,
						[4]any{t, op.spec.Name, d.Cost, cost})
					continue
				}
				if ctx.deployAct55Trap(d.CharID, op.spec.Cell) {
					cost = math.Max(0, cost-float64(d.Cost))
					successfulDeploys++
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "deploy", Who: op.spec.Name})
				} else {
					verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, op.spec.Name, "装置部署目标格无效"})
				}
				continue
			}
			// ① 同一干员不能同时在场上（`_can_deploy_again` 2096-2101）
			if owner := onField[aphrisCharID]; owner != nil && aphrisOccupied(owner, op.spec.Cell, t, verdict) {
				verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, op.spec.Name, "中继器占用该格"})
				continue
			}
			if owner := onField[demetrCharID]; owner != nil && demetrOriginOccupied(owner, op.spec.Cell) {
				verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, op.spec.Name, "牵绊占用该格"})
				continue
			}
			if cur, ok := onField[d.CharID]; ok && cur.alive() {
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, op.spec.Name, "同一干员已在场"})
				continue
			}
			// ② 再部署冷却（2102-2108）：只看**同一个 char_id**
			last, previouslyLeft := lastLeft[d.CharID]
			var cooldown timing.Deadline
			if previouslyLeft {
				rd := deploymentCooldown(op, leader, lastLeftRedeployMul[d.CharID])
				cooldown.Set(last, rd)
			}
			if previouslyLeft && !cooldown.Due(int64(frameNo)) {
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, op.spec.Name, "再部署冷却中"})
				continue
			}
			// ②.5 活动级部署校验与「交接」替换（H5）
			var relayReplace *operator
			var relayMul float64
			if len(registeredActivityBattleHooks) > 0 {
				dec := dispatchActivityValidateOperatorDeploy(ctx, op, op.spec.Cell, t)
				if dec.RejectReason != "" {
					if d.WaitForCost && dec.DeferAutoDeploy {
						pending = append(pending, d)
						continue
					}
					verdict.DeployRejected = append(verdict.DeployRejected,
						[3]any{t, op.spec.Name, dec.RejectReason})
					continue
				}
				relayReplace = dec.ReplaceOp
				relayMul = dec.RedeployMul
			}
			// ②.6 运行期占格校验：同格跨时间复用（前任阵亡/撤退后放行；常规干员在场时具名拒收）
			cellBlockedBy := ""
			for _, existing := range ops {
				if existing == nil || existing.isSummon || !existing.alive() || existing.retreated || existing == relayReplace {
					continue
				}
				if existing.spec.Cell == op.spec.Cell {
					cellBlockedBy = existing.spec.Name
					break
				}
			}
			if cellBlockedBy != "" {
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, op.spec.Name, fmt.Sprintf("目标格 (%d,%d) 已有干员 %s 在场", op.spec.Cell[0], op.spec.Cell[1], cellBlockedBy)})
				continue
			}
			// ③ 部署位满了吗（项目记录 2026-09-29 定的规则）
			//
			// 「即时关卡部署上限是 9 人或更少，**编队中的 12 人依旧都可以上场**，
			// 只要**同时在场**的部署位占用不超过关卡上限即可。」
			//
			// 判的是**此刻在场上的人数**（`alive()`：阵亡与已撤退的不占位，
			// 所以「撤一个再上一个」在满位时照样成立）。计划里排多少条部署**不管**
			// ——那是编队的事，上限只约束同一时刻。
			//
			// ⚠ **没送上限（`0`）就不判**：老调用方那份「造好的规格」不带这个键，
			// 行为必须一个字不变（与 `DeployLimit` 的注释同一口径）。
			// ⚠ **召唤物也占位**，而 Go 侧现在**没有友方召唤物**（令那一族整个没建模）
			// ⇒ 这一条现在只数干员，缺口已登记在 `docs/retreat-audit.md` §2.5。
			if spec.DeployLimit > 0 {
				slots := onFieldCountWithOps(onField, ops)
				verdict.peakSlots = max(verdict.peakSlots, slots)
				if slots >= spec.DeployLimit {
					verdict.DeployRejected = append(verdict.DeployRejected,
						[3]any{t, op.spec.Name,
							fmt.Sprintf("部署位已满（同时上限 %d）", spec.DeployLimit)})
					continue
				}
			}
			// ④ 付得起吗（`_affordable` 2064-2077）
			if float64(d.Cost) > cost {
				if d.WaitForCost {
					pending = append(pending, d)
					autoBlocked = true
					continue
				}
				verdict.CostDenied = append(verdict.CostDenied,
					[4]any{t, op.spec.Name, d.Cost, cost})
				continue
			}
			if relayReplace != nil && relayReplace.alive() {
				relayReplace.retreat()
				lastLeft[relayReplace.spec.CharID] = int64(frameNo)
				if relayMul > 0 {
					lastLeftRedeployMul[relayReplace.spec.CharID] = relayMul
				} else {
					delete(lastLeftRedeployMul, relayReplace.spec.CharID)
				}
				delete(onField, relayReplace.spec.CharID)
			}
			if leader != nil {
				delete(leader.cards, d.CharID)
			}
			delete(lastLeftRedeployMul, d.CharID)
			op.element = nil
			op.elemBursts = [numElements + 1]elemBurstRuntime{}
			op.elemResDown = 0
			op.elemDefDown = 0
			op.freezeTimer = 0
			op.freezeClock.Reset()
			op.dozeTimer = 0
			op.dozeClock.Reset()
			op.stunTimer = 0
			op.stunClock.Reset()
			op.trenchTauntDelta = 0
			op.trenchAspdBonus = 0
			op.infectionAtkPct = 0
			op.infectionAspd = 0
			op.kingdomAspdDelta = 0
			op.actedThisFrame = false
			op.blessingUsed = false
			op.blessingFreeze = 0
			op.deathLogged = false
			op.attackClock.Reset()
			op.shieldClock.Reset()
			op.skillClock.Reset()
			op.spClock.Reset()
			op.hp = op.spec.MaxHP
			op.cell = [2]float64{float64(op.spec.Cell[0]), float64(op.spec.Cell[1])}
			op.pos = op.cell
			op.relocateOrigin = op.spec.Cell
			op.hasRelocateOrigin = false
			op.rangeOffset = [2]int{}
			op.blocking = nil
			op.attackTimer = 0
			op.damageTaken = 0
			op.exitHookFired = false
			op.onExit = nil
			op.handlerState = nil
			op.unhealable = false
			// 「医者丰碑」的增益是**跟着这一次部署**的：撤了再下等于换了一个人，
			// 上一局吃到的那份不跟过来（原版每次部署都是全新的 OperatorUnit，
			// 那几个字段自然从零起）。
			//
			// ⚠ `regenGrantedBy` **不在这里清**：原版那个"吃过没有"的集合是挂在
			// **光环主人**身上的（`aura.granted`），友方重新部署**不会**把它抹掉
			// （它按名字记）。Go 侧改用主人的 `deploySeq` 作键，语义等价：
			// 主人每次部署都是新的一份光环、历史为空。
			op.regenLeft = 0
			op.regenPerSec = 0
			op.auraAtkPct = 0
			op.auraDefPct = 0
			op.flwr2Buff = nil
			op.allyBlockBonus = 0
			op.retreated = false
			op.leftAt = -1
			// 这一次部署的**身份号**：原版每次部署都是全新的 OperatorUnit 对象，
			// 明识形态的"标记"记的是对象身份；Go 侧一名干员复用同一个结构体，
			// 于是用这个号代替对象身份——否则"撤了再下同一个人"会被误认成同一次
			// 部署，标记退场给的病害就永远算不对。
			op.deploySeq = ctx.nextDeploySeq()
			op.swing = nil
			op.hasSwung = false
			op.nextBlockScan = frameNo
			op.deploymentRow = d.row
			// 技能状态从零起（等价于原版"每次部署一个全新的 OperatorUnit"）：
			// 技力回到 `init_sp`，开启次数归零，上一局的持续/弹药不带到这一局。
			op.autoSkill = d.AutoSkill
			op.spCharges = 0
			op.skillReq = false
			op.ammoLeft = 0
			op.skillTimer = 0
			op.skillActive = false
			op.sp = 0
			// 「强击瓶专家」的剩余层数也从零起：它由**本局的首次开技**点亮，
			// 上一局的余量带过来会让这一局开场就多打几十轮加成。
			op.powerAttackLeft = 0
			op.dodgeGrantLeft = 0
			op.dodgeGrantProb = 0
			if sk := op.spec.Skill; sk != nil && !sk.Passive {
				op.sp = sk.InitSP
			}
			//: ---- 天赋「快速技能使用」（`talenteffects.go` 的 `sp`）----
			//:
			//: 「部署后立即获得 N 点技力」：**加在 `init_sp` 之上**，并夹在
			//: 「开一次技能要多少」上——与 `skillTick` 里那两处夹法同一个上限
			//: （`spCost × maxCharge`）。不夹的话，技力超过消耗会让 `sp` 这个数
			//: 与两侧的其他读数分叉（它同时是"还差多少"的分子）。
			if op.spec.TalentDeploySP != 0 {
				cap := math.Inf(1)
				if sk := op.spec.Skill; sk != nil && sk.SPCost > 0 {
					if c := sk.SPCost * float64(sk.MaxCharge); c > 0 {
						cap = c
					}
				}
				ceiling := op.spClock.AddNumeric(op.sp, op.spec.TalentDeploySP, cap)
				gained := ceiling - op.sp
				op.sp = ceiling
				if traceOn {
					//: ★ 行使指纹：打在**真的加了**那一刻。加 0 也打——那说明
					//: 上限已经满了，而"加 0"与"这一条没生效"长得一样，
					//: 只有这一行分得开。
					trace("TALSP t=%.4f op=%s want=%.4f gained=%.4f sp=%.4f",
						t, op.spec.Name, op.spec.TalentDeploySP, gained, op.sp)
				}
			}
			// 单干员专属部署初始化（收敛至 OperatorHandler.Deployer）
			if d, ok := operatorHandlerFor(op.spec.CharID).(Deployer); ok {
				if err := d.OnDeploy(op, spec, t, verdict); err != nil {
					return nil, err
				}
			}
			// 通用机制模块部署初始化（block_override / camouflage / conditional_panel / summon_entity / form_switch）
			if op.spec.BlockCamo != nil {
				op.blockCamo = NewMechBlockCamoState(op.spec.BlockCamo)
				op.blockCamo.OnDeploy(op, t)
			}
			if pool, form, err := ParseOperatorSummonFormFromSpec(op.spec); err != nil {
				return nil, err
			} else {
				op.summonPool, op.formState = pool, form
			}

			// 圣聆初雪（char_1046_sbell2）部署初始化
			if op.spec.CharID == sbell2CharID {
				if op.spec.Sbell2Source == nil {
					return nil, fmt.Errorf("sbell2 deploy: Sbell2Source is nil")
				}
				cfg, err := decodeSbell2RuntimeConfig(op.spec.Sbell2Source)
				if err != nil {
					return nil, fmt.Errorf("sbell2 deploy decode config: %w", err)
				}
				op.sbell2Runtime = newSbell2Runtime(cfg)
			}
			// 引擎级概率事件的抽样器：**在部署时建**，不在首次抽签时建——
			// 建得晚会让"什么时候第一次抽"影响序列起点，同一份规格就可能跑出
			// 两条时间线。手工夹具没有部署分支，由 `ensureProbRNG` 兜底。
			op.probRNG = newProbRNG(operatorProbSeed(op.spec))

			// ---- 层数护盾（原版 `_attach_talent_shield`，`sim.py:3157-3182`，
			// 在 `_do_deploy` 里、紧随部署时技能/天赋效果之后）
			//
			// ⚠ 破裂回血是**在这里定死的**：原版写的是
			// `op.shield_break_heal = ratio × op.max_hp`，用的是**部署那一刻**的
			// 生命上限。规格只送比例，正是为了让两边都用"此刻"的上限——
			// 送绝对值就把那个时刻固化了，日后任何改上限的机制都会让两边对不上。
			op.shieldLayers = 0
			op.shieldMaxLayers = 0
			op.shieldBreaks = 0
			op.shieldTimer = 0
			op.shieldInterval = 0
			op.shieldBreakHeal = 0
			op.shieldBreakSP = 0
			if sh := op.spec.Shield; sh != nil && sh.MaxLayers > 0 {
				op.shieldMaxLayers = sh.MaxLayers
				op.shieldInterval = sh.Interval
				op.shieldBreakHeal = sh.BreakHealRatio * op.maxHP()
				op.shieldBreakSP = sh.BreakSP
				//: 部署时那几层：原版是一层层调 `_grant_shield_layer`，
				//: 到上限即作废——所以这里也夹一次，别直接赋 `sh.Layers`。
				for i := 0; i < sh.Layers; i++ {
					if op.shieldLayers >= op.shieldMaxLayers {
						break
					}
					op.shieldLayers++
				}
				if traceOn {
					ctx.Trace("SHIELD t=%.4f op=%s 部署授予 %d/%d interval=%.3f "+
						"breakHeal=%.3f", t, op.spec.Name, op.shieldLayers,
						op.shieldMaxLayers, op.shieldInterval, op.shieldBreakHeal)
				}
			}
			// A reused deployment object must have exactly one runtime entry.
			// Remove its historical entry before appending in latest deployment order.
			unique := ops[:0]
			for _, existing := range ops {
				if existing != op {
					unique = append(unique, existing)
				}
			}
			ops = append(unique, op)
			successfulDeploys++
			onField[d.CharID] = op
			// 部署瞬间的**一次性**环境伤害（原版 `sim.py:3383-3394`，在 `_do_deploy`
			// 里：技能/天赋的部署时效果之后，扣费用与建积雪之前）。
			//
			// ⚠ 这一下**额外于**每秒结算，不是它的第一次——原文是两句分开的话
			//（「部署时立刻受到 …」与「每秒受到 …」），加起来才是落地那一秒的总量。
			// 并进 `EnvTick` 会让"落地那一拍不整秒"的干员少挨一整下。
			//
			// 本来这条在机制层是**实现了、也有黄金测试、却一个调用点都没有**的：
			// 规格在、算术在、单测绿，模拟里一次都没跑过。实测代价见 `DeployDamager`。
			dmg := mechanisms.DeployDamage(op.spec.Cell)
			// 打痕迹而不是只改数字：这一下没有别的可观测量，事后只能从承伤账
			// 反推"是不是少挨了一整下"，而从下游猜是猜不是测。
			// **无条件打**（含 dmg=0 的情形）：为 0 才是最需要看见的那种情况——
			// 分不清"这一下不适用"与"落位格读错了"。
			if traceOn {
				ctx.Trace("DEPLOYDMG t=%.4f name=%s cell=%d,%d dmg=%.3f",
					t, op.spec.Name, op.spec.Cell[0], op.spec.Cell[1], dmg)
			}
			if dmg > 0 {
				dealt := op.take(dmg)
				if traceOn {
					ctx.Trace("DEPLOYDMG t=%.4f name=%s 扣血 dealt=%.3f 余=%.3f",
						t, op.spec.Name, dealt, op.hp)
				}
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "env", Who: op.spec.Name})
			}
			costBefore := int(cost)
			cost = math.Max(0, cost-float64(d.Cost))
			op.paidCost = d.Cost
			verdict.peakSlots = max(verdict.peakSlots, onFieldCountWithOps(onField, ops))
			verdict.stints = append(verdict.stints, deploymentStint{index: d.Index, name: op.spec.Name, cell: op.spec.Cell, start: t, end: math.Inf(1), balance: cost, paid: d.Cost})

			verdict.Events = append(verdict.Events,
				Event{T: t, Kind: "deploy", Who: op.spec.Name})
			posCopy := op.spec.Cell
			appendActionTrace(verdict, core.ActionTrace{
				Kind:         "deploy",
				Operator:     op.spec.Name,
				Position:     &posCopy,
				OrderIndex:   d.Index,
				Frame:        frameNo,
				Time:         t,
				Kills:        countCurrentKills(enemies),
				Cost:         costBefore,
				CoolingCount: countCoolingOps(objs, onField, t),
			})
			mechanisms.Act55OnOperatorDeploy(d.Index, op.spec.CharID, op.spec.Cell)
			act55OnOperatorDeploy(op, ctx, t)
			dispatchActivityOperatorDeploy(op, ctx, t)
			for _, listener := range ops {
				if listener != nil && listener.alive() {
					if th, ok := operatorHandlerFor(listener.spec.CharID).(TileOperatorDeployHook); ok {
						th.OnTileOperatorDeployed(listener, op.spec.Cell, op, ops, t, verdict)
					}
				}
			}
		}

		deploys = pending

		// ---- 1a. 召唤物/装置部署（紧随常规干员部署） ----
		if len(entityDeploys) > 0 {
			var remEntityDeploys []EntityDeploySpec
			for i, req := range entityDeploys {
				if timing.Reached(int64(frameNo), req.Time) && req.Owner == "" && req.OwnerCharID == "" {
					if req.TokenKey == mechBlockerKey {
						if ctx.deathTokens[req.TokenKey] <= 0 || ctx.hasValve(req.Position) || ctx.farmland != nil && !ctx.farmland.IsFarmland(req.Position[0], req.Position[1]) {
							verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, req.TokenKey, "valve unavailable"})
							continue
						}
						if float64(req.Cost) > cost {
							verdict.CostDenied = append(verdict.CostDenied, [4]any{t, req.TokenKey, req.Cost, cost})
							continue
						}
						ctx.deathTokens[req.TokenKey]--
						cost -= float64(req.Cost)
						// DEVICE_REGISTRY: a deployed flow valve takes three seconds to build.
						ctx.valves = append(ctx.valves, flowValve{cell: req.Position, hpRatio: 1, buildAt: t + 3})
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "entity_deploy", Who: req.TokenKey})
						continue
					}
					if trapDeployer, ok := isRegisteredActivityTrapKey(req.TokenKey); ok {
						if float64(req.Cost) > cost {
							verdict.CostDenied = append(verdict.CostDenied, [4]any{t, req.TokenKey, req.Cost, cost})
							continue
						}
						if trapDeployer.DeployStageTrap(ctx, req.TokenKey, req.Position) {
							costBefore := int(cost)
							cost = math.Max(0, cost-float64(req.Cost))
							verdict.Events = append(verdict.Events, Event{T: t, Kind: "entity_deploy", Who: req.TokenKey})
							posCopy := req.Position
							appendActionTrace(verdict, core.ActionTrace{
								Kind:         "entity_deploy",
								Operator:     req.TokenKey,
								Position:     &posCopy,
								Frame:        frameNo,
								Time:         t,
								Kills:        countCurrentKills(enemies),
								Cost:         costBefore,
								CoolingCount: countCoolingOps(objs, onField, t),
							})
						} else {
							verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, req.TokenKey, "装置部署目标格无效"})
						}
						continue
					}
				}
				if timing.Reached(int64(frameNo), req.Time) && req.Owner == "" && req.OwnerCharID == "" &&
					(mech.IsFlipboardKey(req.TokenKey) || req.TokenKey == mech.TrapGrenade) {
					if float64(req.Cost) > cost {
						verdict.CostDenied = append(verdict.CostDenied, [4]any{t, req.TokenKey, req.Cost, cost})
						continue
					}
					if ctx.deployAct55Trap(req.TokenKey, req.Position) {
						cost = math.Max(0, cost-float64(req.Cost))
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "entity_deploy", Who: req.TokenKey})
					} else {
						verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, req.TokenKey, "装置部署目标格无效"})
					}
					continue
				}
				if !timing.Reached(int64(frameNo), req.Time) {
					remEntityDeploys = append(remEntityDeploys, entityDeploys[i:]...)
					break
				}
				remEntityDeploys = append(remEntityDeploys, req)
			}
			entityDeploys = remEntityDeploys
		}
		if len(entityDeploys) > 0 {
			edCtx := &EntityDeployContext{
				Spec:    spec,
				T:       t,
				Frame:   frameNo,
				Cost:    &cost,
				Ops:     &ops,
				Enemies: &enemies,
				OnField: onField,
				Verdict: verdict,
				Sim:     ctx,
				nextSeq: ctx.nextDeploySeq,
			}
			entityDeploys, err = processEntityDeploys(edCtx, entityDeploys)
			if err != nil {
				return nil, err
			}
		}

		if len(verdict.deviceCells) > 0 {
			ctx.observeDevices(t)
		}
		// ---- 1b. 手动开技能的请求（原版 2006-2009，紧随部署之后）
		//
		// Doctor ruling: execute on the first frame not earlier than the request.
		// Half-frame requests are no longer silently discarded or executed early.
		for len(skillUses) > 0 && timing.Reached(int64(frameNo), skillUses[0].Time) {
			u := skillUses[0]
			skillUses = skillUses[1:]
			if !ctx.requestSkill(u, t) {
				who := u.Operator
				if who == "" {
					who = fmt.Sprintf("%s%v", u.Kind, u.Cell)
				}
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill_missed", Who: who})
			} else {
				tr := core.ActionTrace{
					Kind:         "skill",
					Operator:     u.Operator,
					Frame:        frameNo,
					Time:         t,
					Kills:        countCurrentKills(enemies),
					Cost:         int(cost),
					CoolingCount: countCoolingOps(objs, onField, t),
				}
				if u.Kind == "device" || (u.Operator == "" && u.Cell != [2]int{}) {
					tr.Kind = "device_skill"
					posCopy := u.Cell
					tr.Position = &posCopy
				}
				appendActionTrace(verdict, tr)
			}
		}

		// ---- 1c. 撤退请求（项目记录 2026-09-25：「你现在把撤退机制做了吧」）----
		//
		// 位置：与部署同一族（都是「到点对某个人做一件事」），排在部署与手动开技
		// 之后、出怪之前——**这一帧刚撤走的人，这一帧就不该再出手**。
		//
		// ⚠ 这一支**必须存在**：`unsupported.go` 原来把带撤退的计划整条拒跑，
		// 那条理由撤掉之后，如果模拟器不执行撤退，带撤退的计划就会**静默地
		// 不撤退**——判决看上去「跑完了」，而少了一整条指令。本仓把这种叫
		// 「没有消费点的字段就是假完成」。
		for len(retreats) > 0 && retreats[0].Time <= t {
			r := retreats[0]
			retreats = retreats[1:]
			//: ⚠ **按名字找人要不重不漏**：重复部署的计划里，同一个名字在 `objs` 里
			//: 有**多个对象**（每条部署一个，见 `DeploySpec.Index` 的说明）。只按名字
			//: 取第一个会取到**第一次那条部署的对象**——它多半已经撤过／死过，于是这条
			//: 撤退请求会被下面第 797 行判成「已经不在场」而**静默不撤**，真正在场的
			//: 那一个留在场上。所以**在场的优先**。
			if r.Operator == "中继器" && aphrisRecall(onField[aphrisCharID], t, verdict) {
				continue
			}
			op := findRetreatTarget(onField, objs, ops, r.Operator)
			if op != nil && op.imprisoned() {
				continue
			}
			if op != nil && op.spec.CharID == iceGoalID {
				verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, r.Operator, "冻结保护目标无法手动撤退"})
				continue
			}
			if op == nil {
				//: 找不到人（名字写错／这一关没这人）**什么也不发生**——
				//: 撤退请求不是命令，与 `SkillUseSpec` 同一口径；但要记一笔，
				//: 否则「请求发了没人接」与「没发请求」长得一样。
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, r.Operator, "撤退请求找不到人"})
				continue
			}
			//: ⚠⚠ **「还没部署」与「已死／已撤」必须分开**（2026-09-25 独立复核 F1）。
			//: 原来是 `if !op.alive() { continue }` 一句话吞掉两种情形，而**未部署的人
			//: `hp` 是零值**（`newEnemy` 之外，干员在 `runSim` 里构造时 hp 还没种）⇒
			//: 「撤退请求排在部署之前」那一局：**既没撤退、也没记一笔**，彻底静默。
			//: 那正是本文件自己反复记的那个形状：「请求发了没人接」与「没发请求」同形。
			if !op.retreated && op.hp <= 0 && op.leftAt >= 0 {
				//: 已倒下或已撤退：再撤一次确实无事发生（不重复记 `leftAt`、不重复退费），
				//: 但仍要**留痕**——否则「重复请求」与「请求没送到」分不开。
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, r.Operator, "撤退请求：这个人已经不在场（阵亡或已撤退）"})
				ctx.Trace("RETREAT-SKIP t=%.4f op=%s 已不在场", t, op.spec.Name)
				continue
			}
			if !op.isSummon && onField[op.spec.CharID] != op {
				//: 还没部署到场上（请求排在部署之前）：**具名记一笔**，不是静默。
				verdict.DeployRejected = append(verdict.DeployRejected,
					[3]any{t, r.Operator, "撤退请求：这个人此刻还没部署"})
				ctx.Trace("RETREAT-SKIP t=%.4f op=%s 还没部署", t, op.spec.Name)
				continue
			}
			refund := 0
			if op.spec.RetreatRefund {
				refund = op.paidCost
			} else if !op.isSummon && op.paidCost > 0 {
				// 常规干员主动撤退返还当前部署费用的 50%（向下取整）；召唤物不返费
				refund = op.paidCost / 2
			}
			costBefore := int(cost)
			op.retreat()
			if refund > 0 {
				//: ⚠ 退费是**回费**，必须与其余回费路一样**夹在上限**（独立复核 F6：
				//: 实测 `cost_max=99` 时撤@84 被顶到 103）。`cost_max` 是全仓唯一的
				//: 费用上限口径（`0. 费用回复` 与 `skill.go` 的开技回费都夹它）。
				cost = math.Min(spec.CostMax, cost+float64(refund))
			}
			verdict.Events = append(verdict.Events,
				Event{T: t, Kind: "retreat", Who: op.spec.Name})
			posCopy := op.spec.Cell
			appendActionTrace(verdict, core.ActionTrace{
				Kind:         "retreat",
				Operator:     op.spec.Name,
				Position:     &posCopy,
				Frame:        frameNo,
				Time:         t,
				Kills:        countCurrentKills(enemies),
				Cost:         costBefore,
				CoolingCount: countCoolingOps(objs, onField, t),
			})
			ctx.Trace("RETREAT t=%.4f op=%s refund=%d cost=%.1f",
				t, op.spec.Name, refund, cost)
		}

		// ---- 2. 出怪（1753-1760）
		if len(ctx.pendingBranch) > 0 {
			pending := ctx.pendingBranch[:0]
			for _, child := range ctx.pendingBranch {
				if ctx.skipBossWave && child.BossWave == ctx.skippedWave {
					continue
				}
				if child.Time <= t+1e-9 {
					ctx.spawnBossUnit(child, [2]float64{})
				} else {
					pending = append(pending, child)
				}
			}
			ctx.pendingBranch = pending
		}
		// Release and merge future waves even if the old wave still has
		// scheduled actions. The cached input spec must remain immutable.
		if ctx.bossReleased && !bossQueueReleased && cursor < len(spawns) && spawns[len(spawns)-1].BossWave > 0 {
			bossQueueReleased = true
			for i := cursor; i < len(spawns); i++ {
				if spawns[i].BossWave > 0 {
					spawns[i].Time += ctx.bossRelease
				}
			}
			rest := spawns[cursor:]
			sort.SliceStable(rest, func(i, j int) bool { return rest[i].Time < rest[j].Time })
		}
		for cursor < len(spawns) {
			sp := spawns[cursor]
			if ctx.skipBossWave && sp.BossWave == ctx.skippedWave {
				cursor++
				continue
			}
			if sp.BossWave > 0 {
				if !ctx.bossReleased {
					break
				}
				if sp.EnemyID == "enemy_1553_lrdead" {
					// The transition already instantiated this scheduled body.
					spawnsPlaced++
					cursor++
					continue
				}

			}
			if sp.AfterSteamWave {
				if steamWaveStart < 0 {
					if !steamWaveCleared(enemies) {
						break
					}
					steamWaveStart = t
				}
				sp.Time += steamWaveStart
			}
			if sp.BlackSnakeWave > 0 {
				if sp.BlackSnakeWave > len(ctx.blackSnakeReleases) {
					break
				}
				// Compare the escort delay against elapsed frames. Adding the
				// release time in seconds can move an exact deadline one frame late.
				release := ctx.blackSnakeReleases[sp.BlackSnakeWave-1]
				if !timing.Reached(int64(frameNo)-release, sp.Time) {
					break
				}
				sp.Time = t
			} else if sp.Time > t {
				break
			}
			e := newEnemy(sp, cursor, [2]float64{}, ctx)
			e.legIndex = 0
			// 起点 = **第一段有点的腿**的第一个点。
			//
			// 原版 `_build_enemy` 给的是 `position=pts[0] if pts else (0,0)`，
			// 而 `pts` 是拼接后的整条路线——开头的待命段（`kind: wait`）**没有点**，
			// 所以原版的起点是**待命段之后那条走段的首点**，也就是出生点。
			//
			// 这里原来只看 `Legs[0].Points`，遇到"待命打头"的出怪（怀黍离 HS-EX-8
			// 的头三只就是）就取不到，位置留在 (0, 0)：那几只在待命期间**不在
			// 出生点、进不了任何人的范围**，白挨一段时间的打没了。实测差三次高台
			// 溅射、604.6 点伤害，判决从"守住"变成"漏怪"。
			for _, leg := range sp.Legs {
				if len(leg.Points) > 0 {
					e.position = leg.Points[0]
					break
				}
			}
			enemies = append(enemies, e)
			verdict.Events = append(verdict.Events,
				Event{T: t, Kind: "spawn", Who: sp.Name})
			cursor++
			spawnsPlaced++
		}

		// ---- 3. 推进与计时器递减（1767-1806）
		//
		// ⚠ **先递减、再判能不能走**，三根计时器（出手停帧 / 停顿 / 冻结）都是。
		// 原版这一段（`sim.py:2720-2761`）就是"先把所有时限状态各减一次 `dt`，
		// 然后 `e.advance(dt, ...)`"，而 `advance()` 里读到的是**减过之后**的值。
		//
		// 顺序反过来（先判后减）症状是"每段停顿/冻结都多挡一帧"：停帧设 0.5 秒
		// 本该挡 15 帧，反着写会挡到 16 帧——**不报错、只有坐标看得出**。HS-EX-8
		// 单手作业上它与原版整整差一帧的位移，就是这么来的（停帧相位差一帧，
		// 见 `docs/` 里那条对拍水位）。
		for _, e := range enemies {
			// ⚠⚠ **必须先锁存 `frozen`，再递减计时器**——本文件里最容易写错的一处。
			//
			// 原版的 `e.frozen` **不是**一个现算的复合判据，而是一个**锁存字段**：
			// 它只在两处被写——`_snow_tick` 的 `sim.py:1139`
			// （`e.frozen = e.freeze_timer > 0.0`）和圣山祝福的 `:1088`。
			// 而 `advance()` 读的就是这个字段。帧序于是是：
			//
			//	本帧 :2755  减 `freeze_timer`
			//	本帧 :2761  `advance()` 读 `e.frozen` ← **上一帧锁的值**
			//	本帧 :2773  `_snow_tick` 重新锁一次
			//
			// 所以推进门控用的是**减之前**的 `freeze_timer`：冻结在最后一帧仍然
			// 生效，要再等一帧才动。
			//
			// Go 原来写成 `!e.frozen()`（现算、且在递减之后）＝把冻结算**晚**了一帧，
			// 于是敌人**早一帧**解冻。HS-EX-8 第 3 手实测：厌肮@12.5 在 Go 侧
			// t=71.3333 就开始走，原版要到 t=71.3667，差值恰好一帧位移（0.0064 格），
			// 一路累出判决上的 −0.5 秒。
			//
			// 注意 `attackPause` / `sluggishTimer` **不是**这样：那两个是 `advance()`
			// 现读的，所以它们"先减再判"才是对的（见下面那段注释）。别把三者一起改。
			tickEnemyStatusTimers(e, dt)
			e.tickSleepAndNightmare(dt, t, verdict)
			if e.thornsPoison != nil {
				e.thornsPoison.tick(e, t, verdict)
			}
			e.tickElementBurst(dt, t)
			// 积雪写的那一半冻结**每帧在这里重置**（原版 `sim.py:1139`
			// `e.frozen = e.freeze_timer > 0`，写在推进那一段里）。本帧稍后的
			// 帧序 3.5 由积雪重新置位。
			//
			// ⚠ 这一句**必须由主循环做**，不能只放在积雪那一层里：没有积雪的
			// 关卡上"上一帧留下的 true"就永远没人清，而它会同时挡住推进与出手
			// ——症状是"敌人莫名停住"，且只在挂过雪的那一局里出现。
			e.frozenSnow = false
			if e.offsetPath != nil {
				e.stepBlockOffset()
			}
			// 通用位移引擎（帧序 3 分支）：失衡推拉、持续诱导/恐惧与横向位移后重接优先级高于常规推进。
			if e.routePaused {
				// The transition freezes forced movement and route timers alike.
			} else if e.clemntCarried {
				// The pod owns the passenger position until release.
			} else if stepEnemyMotion(e, dt, t, spec, ctx, verdict) {
				// 位移已在本帧执行（含失衡、诱导、坑洞即死与重接平滑移动），跳过常规 advance()
				// 注意：不可用 !e.offMap 门控 advance()；vanish 段由 advance() 置位 e.offMap 并递减 Seconds，
				// 若此处拦住 !e.offMap 会导致进入 vanish 的敌人永久卡死在场外直至 max_time。
			} else if e.alive() && !e.leaked && e.blockedBy == nil &&
				e.attackPause <= 0 && !e.frozenLatched && e.stunTimer <= 0 &&
				!e.isSleepingOrNightmare() && !blocksMove(e.abnormalFlags()) {
				if !e.act55CustomMove(dt) && !dispatchActivityCustomEnemyMove(e, dt) {
					advance(e, dt, spec.SpeedScale, ctx.speedFor(e.index))
				}
			}
			// 逐帧坐标（按名字门控，见 `tracePosName`）。`blocked/sluggish/freeze`
			// 一起记：坐标不动有三种截然不同的原因，不写清楚就得分不出来。
			if traceOn && tracePosName != "" && e.spec.Name == tracePosName {
				// ⚠ `x`/`y`/`legu` 打到 **17 位有效数字**（`%.17g`，双精度的往返精度）。
				// 4 位精度下前半程完全看不出滴漏；**7 位同样不够**——`hsex07`
				// 那只除秽的 x 原版是 `7.4999999999999885`、Go 是 `7.5`，
				// 差 1.15e-14，`%.7f` 两边都显示 `7.5000000`，等于没有痕迹。
				// 而这一点点差正好把落格从 7 翻到 8、把主目标翻成溅射受害者
				// （见 `AK-TACTIC-进度.md` §3.15）。
				// `cell` 单列一项：判决只认落格，坐标只是通往落格的中间量。
				// 冻结那一列**必须两半都打**：`freeze` 是计时器那一半，`snow` 是
				// 积雪那一半，`latch` 才是推进门控真正读的值。
				//
				// ⚠ 更隐蔽的一点：痕迹跑在**本帧 `frozenSnow` 已被重置之后**，
				// 所以"敌人明明被雪冻住"的那一刻，`snow=` 恰好显示 `false`、
				// 而 `latch=true`。**这不是矛盾，是顺序**——只看 `freeze`/`snow`
				// 会得出"没有原因却不动"，我为此白追了一轮。
				trace("POS t=%.4f idx=%d name=%s x=%.17g y=%.17g cell=%d,%d hp=%.1f blocked=%t pause=%.2f sluggish=%.2f freeze=%.4f snow=%t latch=%t leg=%d legu=%.17g cold=%.4f invincible=%t",
					*ctx.time, e.index, e.spec.Name, e.position[0], e.position[1],
					int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1])),
					e.hp,
					e.blockedBy != nil, e.attackPause, e.sluggishTimer, e.freezeTimer,
					e.frozenSnow, e.frozenLatched,
					e.legIndex, e.legU, e.coldTimer, e.invincible || t < e.invincibleUntil)
			}
		}

		// ---- 3.4 重生结算（原版 2264 → `_reborn_tick`）
		//
		// 位置照原版：**推进之后、机制（3.5）之前**。怀黍离的重生期充能要读
		// 敌人所在格的病害值并从那里扣走，所以它必须排在田地那一步前面。
		//
		// 两件事共用这个窗口：BOSS 的"多一条命"，与「瘴 / 鄙瘴」的重生期充能。
		for _, e := range enemies {
			if e.juWound != nil && !e.leaked && !e.offMap && t+1e-9 >= e.juWound.until {
				e.hp = 0
				e.lastHitBy = nil
				e.juWound = nil
				e.deathTime = t
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
			if e.leaked {
				continue
			}
			if e.pendingReborn() {
				// 重生期召唤：窗口内每 `Interval` 秒在**自己脚下**召唤 `Count` 个。
				// 排在充能之前（原版 4176-4184 在 4188 那段之前），
				// 所以同一帧既召唤又充能是可能的。
				for i := range e.rebornSummonAt {
					for e.rebornSummonAt[i] >= 0 && e.rebornSummonDeadlines[i].Due(int64(frameNo)) {
						// 间隔非正就是"没有这一拍"，先退出——否则 while 不收敛
						if e.spec.RebornSummons[i].Interval <= 0 {
							e.rebornSummonAt[i] = -1.0
							break
						}
						e.rebornSummonAt[i] += e.spec.RebornSummons[i].Interval
						e.rebornSummonDeadlines[i].Add(e.spec.RebornSummons[i].Interval)
						ctx.summonReborn(e, i, t, verdict)
					}
				}

				// 充能：窗口内按 interval 逐个结算。用 while 而不是 if——
				// fps 高时不会漏，fps=1 的粗扫时又会一次补上欠下的所有拍。
				for e.rebornChargeAt >= 0 && e.rebornChargeDeadline.Due(int64(frameNo)) {
					// 间隔非正就是"没有充能节拍"，先退出——否则
					// `rebornChargeAt` 会原地踏步，这个 while 永不收敛。
					if e.spec.RebornInterval <= 0 {
						break
					}
					e.rebornChargeAt += e.spec.RebornInterval
					e.rebornChargeDeadline.Add(e.spec.RebornInterval)
					// 原文把"降低病害值"与"获得1层充能"写在同一个条件里：
					// 本格病害值 > 0 才**同时**发生两件事，否则一件都不发生。
					// `DrainPollution` 在 ≤0 时返回 0，正好当这个条件用。
					//
					// ⚠ 必须用四舍五入到整数格的坐标（原版 `e.cell()`）——病害值
					// 的键是**整数格**，传浮点进去不会报错，只是永远取不到，
					// 于是充能永远是 0 层、整条机制静默失效。
					cell := [2]int{int(math.RoundToEven(e.position[0])),
						int(math.RoundToEven(e.position[1]))}
					if moved := mechanisms.DrainPollution(cell, e.spec.RebornPollut); moved > 0 {
						e.rebornCharge++
					}
				}
				if e.rebornDeadline.Due(int64(frameNo)) {
					e.rebornAt = -1.0
					e.rebornChargeAt = -1.0
					// 召唤的排期随窗口一起清掉（原版 4214）
					for i := range e.rebornSummonAt {
						e.rebornSummonAt[i] = -1.0
					}
					e.juMarked = false
					e.hp = e.spec.HP * e.spec.RebornHPRatio
					ctx.recordBossRebirth(e)
					// 重生后：防御力 +(def_add × 层数)%。从**基准**重算，
					// 免得二次重生时把上一次的加成再乘一遍。
					if e.rebornCharge > 0 && e.spec.RebornDefAdd != 0 {
						e.spec.DEF = e.rebornDefBase *
							(1.0 + e.spec.RebornDefAdd*float64(e.rebornCharge))
					}
					e.blockedBy = nil
					e.deathTime = -1.0
					// 归来即入明识形态（原版 4122 `_enter_pm2`）
					ctx.enterPm2(e, t)
					verdict.Events = append(verdict.Events,
						Event{T: t, Kind: "reborn", Who: e.spec.Name})
				}
			} else if e.hp <= 0 && e.rebornLeft > 0 {
				e.rebornLeft--
				e.rebornAt = t + e.spec.RebornDelay
				e.rebornDeadline.Set(int64(frameNo), e.spec.RebornDelay)
				// 充能窗口与重生窗口同长：进来就排第一拍
				if e.spec.RebornInterval > 0 {
					e.rebornChargeAt = t + e.spec.RebornInterval
					e.rebornChargeDeadline.Set(int64(frameNo), e.spec.RebornInterval)
				} else {
					e.rebornChargeAt = -1.0
				}
				// 召唤窗口同样与重生窗口同长：进来给每一"拍"排上第一拍
				for i := range e.rebornSummonAt {
					if e.spec.RebornSummons[i].Interval > 0 {
						e.rebornSummonAt[i] = t + e.spec.RebornSummons[i].Interval
						e.rebornSummonDeadlines[i].Set(int64(frameNo), e.spec.RebornSummons[i].Interval)
					}
				}
			}
		}

		// ---- 3.5 关卡特有机制：**推进之后、阻挡之前**（原版 2164）
		//
		// 位置是照原版逐行核出来的，不是随手挑的：怀黍离的田地/病害值要在这里算
		// "这一秒站在田地上的干员吃多少环境伤害、回多少血"（原版 `_environment_tick`），
		// 而原版把它排在**阻挡与出手之前**。挪到帧末会让"这一帧刚被阻挡的敌人把
		// 干员打退场"与"这一帧的环境伤害"的先后关系反过来——每一秒都差一次。
		//
		// 空机制整段跳过，通用关卡一帧都不多花。
		//
		// `blessingTick` 排在这里是照原版 3.5（`sim.py:2775`，紧跟 `_snow_tick`
		// 之后、`_qi_tick` 之前）：免死欠下的那次范围冻结要在**本帧出手之前**兑现，
		// 否则被冻的敌人还会多打一帧。
		//
		// ⚠ **积雪排在 `blessingTick` 之前**（原版 `sim.py:2773` 在 2775 之前），
		// 而且必须排在**这一帧的推进之后**：它要判"敌人这一帧踏进了哪一格"，
		// 写下的减速给**下一帧**的 `advance` 用（见 `mech.SnowTicker`）。
		// 挪到推进之前，踏入判定会晚一帧、减速也晚一帧生效。
		if !mechanisms.Empty() {
			mechanisms.SnowTickFrame(ctx)
		}

		blessingTick(ops, ctx.operatorEnemies(), t, verdict)
		if !mechanisms.Empty() {
			mechanisms.EnvTickFrame(ctx)
			// ---- 3.9 天桩链（原版 3884，紧跟 `_device_tick` 之后）
			//
			// 和 3.7 同一处"推进之后、阻挡之前"。甲监测的是**这一帧已经被环境
			// 算过**的病害值，乙扑咬与天标每秒伤害又要与本帧的阻挡/出手对齐——
			// 挪到帧末会让天标的每秒伤害晚一整帧到账。
			mechanisms.PileTick(ctx, dt)
		}
		if len(ctx.valves) > 0 {
			if err := ctx.tickValves(t); err != nil {
				return nil, err
			}
		}
		ctx.tickAct56Enemies(dt, t)
		ctx.tickAct55Enemies(dt, t)
		dispatchActivityTickEnemies(ctx, dt, t)

		// 出怪表刷出来的天桩-乙**不在** `mechanisms` 的记账里（那边只管装置
		// 召唤的甲/乙/天标），但它们照样要跑 `_pile_diver_tick`——原版
		// `_pile_tick` 的第 ② 段是**遍历全体敌人**按类型分派（`sim.py:4651`）。
		pileDiverTick(enemies, ops, t, ctx)
		// 天标的每秒结算。⚠ 与 `pileDiverTick` 的**帧内交错**同样没有对齐：
		// 原版三种单位在同一次遍历里按敌人列表顺序分派（`sim.py:4651`），
		// 这里是"甲/乙跑完再跑天标"。本关没有装置召唤的甲，所以先按这个顺序落。
		pileMarkTick(enemies, t, dt)

		// ---- 4. 阻挡（1846 → 2289）
		updateBlocking(ops, enemies)
		intrinsicCountTick(enemies, t)
		for _, e := range enemies {
			if e.trackWindow {
				before := len(verdict.VulnerabilityWindows)
				observeWindow(e, t, verdict)
				if len(verdict.VulnerabilityWindows) > before && (e.hitboxHalfW > 0 || e.hitboxHalfH > 0) {
					if b := ctx.bossTarget(e); b != nil {
						if b.windowBoxes == nil {
							b.windowBoxes = make(map[int]bossHitbox)
						}
						b.windowBoxes[e.windowPhase] = e.bossHitbox()
					}
				}
			}
		}

		// ---- 4.9 职业特性「**自身生命会不断流失**」（怪杰那一族；原版 `_trait_tick`）
		//
		// 位置照原版（`sim.py:2772-2774`）：**阻挡之后、技能之前**。原版那句注释
		// 就是理由——「与技能无关，所以排在技能之前」；它不能塞进 `skillTick`，
		// 那个函数在没有技能的干员上会 `continue`（`spec.Skill == nil`），
		// 而这条特性与有没有技能毫无关系。
		//
		// 它与阻挡同属「我方出手之前」这一簇：本帧掉的血本帧就见效
		// （掉到 0 的干员本帧的选敌/阻挡/结算都已按 `alive()` 排除她）。
		traitDrainTick(ops, dt, t)

		// ---- 5. 技能（原版 2156，**阻挡之后、我方出手之前**）
		//
		// 位置是定的：刚攒满技力的那一帧就得算数，晚一帧会让每次开技都慢一个 dt。
		var stunMasked []*operator
		var mountainOff []*operator
		for _, op := range ops {
			if op != nil && op.spec.CharID == f12yinID && f12yinChargeStance(op) {
				mountainOff = append(mountainOff, op)
			}
			if op != nil && op.spec.CharID == flwr2CharID {
				flwr2Prepare(op, ops)
			}
			if op != nil && op.spec.CharID == juCharID && op.spec.Skill != nil && op.spec.Skill.MaxCharge == 2 {
				op.autoSkill = false
				op.skillReq = false
			}
			if op != nil && op.spec.CharID == snhuntCharID {
				snhuntPrepare(op, ctx.operatorEnemies(), t)
			}
			if op != nil && op.spec.CharID == lieselCharID {
				lieselPrepare(op, ctx.operatorEnemies(), t)
			}
			if op != nil && op.spec.CharID == sariaID && op.skillReq && sariaAutomatic(op) {
				op.skillReq = false
			}
			if op != nil && op.stunTimer > 0 {
				op.stunTimer = op.stunClock.StepTime(op.stunTimer, -1)
				if op.stunClock.TimeAtMost(0) {
					op.stunTimer = 0
					op.stunClock.Reset()
				} else if op.dozeTimer <= 0 {
					op.dozeTimer = 1e-9
					stunMasked = append(stunMasked, op)
				}
			}
		}
		catap2SkillTickFrame(ops, t, spec, &cost, verdict)
		// End after the skill tick so the off-switch frame cannot charge twice.
		for _, op := range mountainOff {
			deactivate(op)
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill", Who: op.spec.Name})
		}
		for _, op := range stunMasked {
			op.dozeTimer = 0
			op.dozeClock.Reset()
		}
		if len(skillStops) > 0 {
			if owner := onField[aphrisCharID]; owner != nil {
				skillStops = aphrisFilterStops(owner, skillStops, t)
			}
			skillStops = processSkillStops(ops, objs, onField, frameNo, t, verdict, skillStops)
		}

		// ---- 5.4 全场光环（原版 2831-2832）
		//
		// 位置是定的：排在**技能之后**——「光环主人开技能期间效果加倍」是随
		// 技能状态变的，本帧刚开的技能必须本帧就吃到加倍，不然会晚一帧。
		if len(ops) > 0 {
			teamAuraTick(ops)
			for _, op := range ops {
				if op != nil && op.alive() && op.element != nil {
					op.tickElementBurst(dt, t)
				}
			}
		}

		// ---- 5.5 天赋「医者丰碑」的增益治疗（原版 2834-2840）
		//
		// 位置是定的：排在**技能之后**（本帧刚上场的干员当帧就能吃到），
		// 又在**我方出手之前**（这一帧治回来的血，出手前就已经在身上）。
		regenAuraTick(ops, dt)

		// ---- 5.6 天赋授出的**限时**效果递减（`talenteffects.go`）
		//
		// 位置是定的：排在**我方出手之前**——本帧刚授出的那一份，本帧敌方出手
		// （帧序 7）就该吃得上；放到帧末递减会让「刚治完就被打」的那一下白挂。
		talentTick(ops, dt)
		var mechEdCtx *EntityDeployContext
		for _, op := range ops {
			if op == nil || !op.alive() {
				continue
			}
			if op.blockCamo != nil {
				op.blockCamo.Tick(op, dt, t)
			}
			if op.summonPool != nil {
				if mechEdCtx == nil {
					mechEdCtx = &EntityDeployContext{
						Spec:    spec,
						T:       t,
						Frame:   frameNo,
						Cost:    &cost,
						Ops:     &ops,
						Enemies: &enemies,
						OnField: onField,
						Verdict: verdict,
						Sim:     ctx,
						nextSeq: ctx.nextDeploySeq,
					}
				}
				if err := op.summonPool.Tick(mechEdCtx, op, dt, t); err != nil {
					return nil, err
				}
			}
			if op.formState != nil {
				op.formState.Tick(op, dt, t, verdict)
			}
		}
		for _, tk := range operatorTickers {
			tk.Tick(ops, ctx.operatorEnemies(), dt, t, spec, verdict)
		}
		// Use this frame's skill fields, but advance only previously fired shots.
		if err := ctx.enemyProjectiles.Tick(dt, t, ops, enemies, nil, verdict); err != nil {
			return nil, err
		}
		for _, cg := range operatorCostGenerators {
			if delta := cg.GenerateCost(ops, dt, t, spec); delta != 0 {
				cost = math.Min(spec.CostMax, math.Max(0, cost+delta))
			}
		}

		intrinsicCountTick(enemies, t)
		if ctx.countError != nil {
			return nil, ctx.countError
		}
		// ---- 6. 我方出手（1870 → 2687）
		var savedAct55Aspd []float64
		var act55AspdOps []*operator
		for _, op := range ops {
			if op != nil {
				d := op.act55AspdDelta() + dispatchActivityOperatorAspdDelta(op)
				if op.spec.CharID == botanyCharID {
					if r, ok := getOperatorState[BotanyRuntime](op); ok {
						d += float64(r.Stacks) * r.Config.Speed
					}
				}
				if d != 0 {
					savedAct55Aspd = append(savedAct55Aspd, op.shuAspd)
					act55AspdOps = append(act55AspdOps, op)
					op.shuAspd += d
				}
			}
		}
		if err := operatorsAttackFrame(ops, ctx.operatorEnemies(), t, spec, verdict); err != nil {
			for i, op := range act55AspdOps {
				op.shuAspd = savedAct55Aspd[i]
			}
			return nil, err
		}
		for i, op := range act55AspdOps {
			op.shuAspd = savedAct55Aspd[i]
		}
		// ---- 7. 敌方出手（1873 → 2882）
		enemiesAttackFrame(ops, enemies, t, spec, verdict)

		// ---- 7.2 关卡特有机制：敌方**技能出手**（原版 2221 之前那一处，帧序 7.2）
		//
		// 排在普攻之后、被击倒效果之前：技能出手自己会占住敌人的动作时间，
		// 也可能正好把人打死——那个"打死"要到 7.5 才结算。
		if !mechanisms.Empty() {
			if err := mechanisms.AttackTickFrame(ctx); err != nil {
				return nil, err
			}
		}
		if ctx.hasProseSkills {
			if err := ctx.tickProseSkills(); err != nil {
				return nil, err
			}
		}

		// ---- 7.5 关卡特有机制：**两次出手之后、结算之前**（原版 2221）
		//
		// 这一处专门处理"这一帧谁把谁打倒了"之后的一次性效果（怀黍离：被击倒的
		// 敌人给田地加病害 → 记入【缓存】）。排在这里而不是帧末，理由写在原版
		// 那一行上：出手之后才看得见"谁倒下了"，结算之前才不会漏掉这一次效果。
		if !mechanisms.Empty() {
			mechanisms.PostAttack(ctx, dt)
		}

		// ---- 7.6 明识形态（原版 `_enemy_mech_tick` 里紧跟机制之后那一段，4008）
		//
		// 「祟」归来的第二形态逐帧要判两件事：**清水**（站在病害值 0 的田地、
		// 或在清澈泵站范围内 → 防御与移速都要改）与**标记退场**（被它标记过的
		// 干员离场时给脚下加病害）。放在 7.5 之后、结算之前，与原版同序。
		ctx.pm2Tick(ctx, t, ops)

		// ---- 8. 结算（1886 → 3720）
		resolve(enemies, &cost, &life, t, verdict)
		if ctx.h11 != nil && life > 0 {
			ctx.h11.releaseLarvas(ctx, cursor == len(spawns), t)
		}
		asclnResolveDeaths(ops, enemies, t, verdict)
		intrinsicCountTick(enemies, t)
		if leader != nil && leader.nearby != 0 {
			leader.markCards(ops)
		}
		// 离场时刻（1743-1750）：阵亡统一在这里记一次，再部署冷却靠它
		for _, op := range ops {
			if op.leftAt < 0 && (op.retreated || op.hp <= 0) {
				op.leftAt = t
				if !op.isSummon && !op.retreated {
					verdict.recordHealingAtDeath(op, ops, t)
				}
				if !op.isSummon {
					verdict.finishStint(op, t, cost, leader, lastLeftRedeployMul[op.spec.CharID])
					lastLeft[op.spec.CharID] = int64(frameNo)
				}
				op.removeSummonFromOnField()
				op.runExitCleanup(t, verdict)
			}
		}

		if life <= 0 {
			won = false
			break
		}
		if cursor >= len(spec.Spawns) && !anyActive(enemies) && !ctx.hasPendingSpawns() {
			won = true
			break
		}
		// ---- 9. 关卡特有机制（`mech` 包）：**帧末、t += dt 之前**
		//
		// 位置是定的：机制看到的是一个已经结算完的帧（伤害、击杀、漏怪都记过了），
		// 它自己造成的影响落在下一帧。放到帧中间会让"谁先谁后"变成机制之间的事，
		// 而机制之间**不许有顺序**——它们各自只跟主循环打交道。
		//
		// 空机制（通用关卡）整段跳过，一帧都不多花。
		if !mechanisms.Empty() {
			mechanisms.Frame(ctx, dt)
			intrinsicCountTick(enemies, t)
		}
		frameNo++
		t = float64(frameNo) / gameLogicFPS
	}

	for _, d := range deploys {
		if d.WaitForCost && d.Index >= 0 && d.Index < len(objs) {
			verdict.DeployRejected = append(verdict.DeployRejected, [3]any{t, objs[d.Index].spec.Name, "自动部署未执行：等待费用或前序自动部署，战斗已结束"})
		}
	}
	verdict.Won = won
	verdict.Elapsed = t
	verdict.Life = life
	verdict.SpawnsPlaced = spawnsPlaced
	verdict.Deployed = successfulDeploys
	verdict.TimedOut = !won && life > 0

	for _, e := range enemies {
		// 等重生的既不算活也不算死（原版收尾结算里同样排除 `pending_reborn`）：
		// 少排这一条，一只"重生过一次"的敌人会被记成两次击杀。
		if e.spec.EnemyID == larvaID {
			continue
		}
		if e.isNeutralAlly() {
			if verdict.TimedOut && e.alive() && !e.leaked && e.blockedBy != nil && !e.cannotClear() {
				verdict.escortBlockers = append(verdict.escortBlockers, e.blockedBy.spec.Name)
			}
			continue
		}
		if !e.alive() && !e.leaked && !e.pendingReborn() {
			verdict.Kills++
		}
		if e.isNonPrimaryExempt() {
			continue
		}
		if e.leaked {
			verdict.Leaks++
		}
		if e.pendingReborn() && !e.leaked {
			verdict.pendingRebirths++
		}
		//: **跑满上限时还剩谁**（原版 `BattleResult.leftover_units`，sim.py:2899）。
		//: 判据与原版收尾那一段逐字一致：活着且没漏的。
		//: 「清不掉」那一项就是结束判据里被忽略的那一类——它非空时这一局
		//: **永远收不了场**，而杀/漏/伤害可以全对。
		if e.alive() && !e.leaked {
			static := e.cannotClear()
			verdict.Remnants = append(verdict.Remnants, [2]any{e.spec.Name, static})
			if static {
				continue // Keep the diagnostic entry, but never target it for a finisher.
			}
			var recent, upcoming [][2]int
			if verdict.TimedOut {
				recent, upcoming = remnantRoute(e)
			}
			verdict.RemnantPositions = append(verdict.RemnantPositions, RemnantPosRecord{
				X: e.position[0], Y: e.position[1],
				Recent: recent, Upcoming: upcoming,
				Frozen:      e.frozen(),
				Name:        e.spec.Name,
				EnemyID:     e.spec.EnemyID,
				Cell:        [2]int{int(math.Floor(e.position[0] + 0.5)), int(math.Floor(e.position[1] + 0.5))},
				Invincible:  e.invincible || e.invincibleUntil > t,
				Unblockable: e.spec.Unblockable,
				IsFlying:    e.spec.IsFlying,
			})
		}
	}
	for _, o := range ops {
		if !o.isSummon && !o.alive() && !o.retreated {
			verdict.OperatorDeaths++
		}
	}
	verdict.SimMS = float64(time.Since(start).Microseconds()) / 1000.0
	// 机制状态进判决，供对拍逐项比（判决本身不读它，见 `mech.Snapshotter`）。
	verdict.MechState = mechanisms.States()
	if len(ctx.deathTokens) > 0 {
		if verdict.MechState == nil {
			verdict.MechState = map[string]any{}
		}
		verdict.MechState["death_tokens"] = ctx.deathTokens
	}
	if ctx.countError != nil {
		return nil, ctx.countError
	}
	return verdict, nil
}

// ================================================================ 机制层的接口实现

// simCtx 把主循环的状态借给 `mech` 包。
//
// 指针字段是**故意的**：`ops`/`enemies` 在循环里会被 append 重新分配，视图必须
// 每次现取，不能在第一帧把切片头存下来（否则机制看到的是一个冻结的、越用越旧的
// 列表——这类错只在"敌人变多的那一刻"才现形）。
type simCtx struct {
	animations     animationIndex
	deathTokens    map[string]int
	valves         []flowValve
	farmland       *mech.Farmland
	hasProseSkills bool
	life           *int
	pendingBranch  []SpawnSpec
	bossReleased   bool
	bossRelease    float64
	skipBossWave   bool
	skippedWave    int

	enemyProjectiles   ProjectileEngine
	h11                *h11Battle
	blackSnakeReleases []int64
	absentSnake        *enemy
	targets            operatorTargets
	hasFlwr2           bool
	hasDolris          bool
	aphrisAttackPen    float64

	thumpy     *operator
	countError error
	spec       *Spec
	objs       *[]*operator
	ops        *[]*operator
	onField    map[string]*operator
	lastLeft   map[string]int64
	enemies    *[]*enemy
	mechanisms *mech.Set
	time       *float64
	frame      *int
	verdict    *Verdict
	cost       *float64
	//: 部署身份号的发号器（见 `operator.deploySeq`）
	deploySeq            int
	dreamCells           map[[2]int]bool
	act56SkillBBMuls     []mech.Act56SkillBBMul
	act56TalentBBAdds    []mech.Act56TalentBBAdd
	act56EnemyOverwrites map[string]json.RawMessage
	act55State           *act55BattleState
	customAct            map[string]any
	actHooks             *activeActivityHooks

	//: 本场被请求的推进速度乘区（**出怪顺序下标** → 乘区）。机制只提请求，
	//: 主循环在推进那一步施加。没被请求过的敌人乘区是 1.0。
	//:
	//: 语义是"一直有效，直到改口"（不是"只管一帧"）：田地那种按"敌人此刻站在
	//: 哪"生效的机制每帧重报一次即可；而"脱战就恢复"的实现者也只需在自己认
	//: 为恢复时报回 1.0，不必依赖主循环替它清理。
	speedReq map[int]float64

	//: **召唤物的下标发号器**（见 `Summon`）。
	//:
	//: ⚠ 出怪表的敌人下标是它的**排期位置**（`0 … len(Spawns)-1`，主循环里就是
	//: `cursor`），而召唤物曾经用 `len(*c.enemies)` 发号——那只是"**此刻已经上场
	//: 几只**"，在出怪表跑完之前**恒小于** `len(Spawns)`。于是任何一次召唤都会
	//: 与**还没出场的某只表内敌人**撞下标。
	//:
	//: 下标不是"编号"而是**身份**：`lastCell`/`firstOn`（积雪）、`speedReq`、
	//: `frozenSnow`、天桩链的写血通道全按它记账。撞号之后两个实体轮流写同一个
	//: 槽位，症状是"某格的首敌归属永远清不掉"——判决上看不出，机制上全错。
	//:
	//: 实测（HS-EX-8，k=3）：`idx=5` 同一帧同时属于「失控天桩-甲」与「除秽」。
	nextEnemyIndex int

	//: 机制视图切片复用缓冲：避免机制包每帧多次调用产生大量短命堆切片
	opViewBuf    []mech.OpView
	enemyViewBuf []mech.EnemyView
	snowViewBuf  []mech.EnemyView
	dispGrid     *dispEnv
}

func (c *simCtx) Time() float64 { return *c.time }
func (c *simCtx) Frame() int    { return *c.frame }
func (c *simCtx) DT() float64   { return gameLogicDT }

// speedFor 是某一只敌人此刻的速度乘区（没请求过就是 1.0）。
func (c *simCtx) speedFor(index int) float64 {
	if c.speedReq == nil {
		return 1.0
	}
	if s, ok := c.speedReq[index]; ok {
		return s
	}
	return 1.0
}

// Operators 列的是**`Spec.Operators` 里的每一个单位对象**（不在场的也在，`Alive`
// 为 false）。用对象下标而不是"在场列表的下标"：后者随部署顺序增长，机制拿到的
// 编号会随着场上人数变化而漂。
func (c *simCtx) Operators() []mech.OpView {
	objs := *c.objs
	if cap(c.opViewBuf) < len(objs) {
		c.opViewBuf = make([]mech.OpView, 0, len(objs))
	} else {
		c.opViewBuf = c.opViewBuf[:0]
	}
	for i, op := range objs {
		v := mech.OpView{
			Index: i, CharID: op.spec.CharID, Name: op.spec.Name,
			Cell: [2]int{int(op.cell[0]), int(op.cell[1])}, HP: op.hp,
			MaxHP: op.spec.MaxHP,
			Alive: op.alive(), BlockCnt: op.spec.BlockCnt,
			// `atk()` 而不是 `op.spec.ATK`：后者是"无技能帧的定值"，
			// 而积雪的踏入伤害读的是**当前**攻击力（会随技能开关变）。
			ATK: op.atk(),
		}
		if op.spec.CharID == sbell2CharID && op.sbell2Runtime != nil && op.sbell2Runtime.Config != nil {
			cfg := op.sbell2Runtime.Config
			v.SnowGroundOnly = cfg.Slot == 2
			v.SnowIntervalOverride = cfg.T1Interval
			v.SnowMaxLayersOverride = cfg.T1MaxCastCnt
			v.SnowSlowOverride = math.Abs(cfg.T1MoveSpeed)
			v.SnowMagicScaleOverride = cfg.T1TalentMagicScale
			v.SnowFirstSnow = cfg.T1FirstSnow
			if op.spec.Sbell2Source != nil {
				v.SnowWalkable = op.spec.Sbell2Source.WalkableCells
			}
			if op.skillActive && cfg.Slot == 2 {
				v.SnowSpreadCap = cfg.S2MaxCastTileCount
				v.SnowDotScale = cfg.S2TalentS2MagicScale
				v.SnowLeaveCold = cfg.S2TalentCold
			} else if op.skillActive && cfg.Slot == 3 {
				if cfg.S3Interval > 0 {
					v.SnowIntervalOverride = cfg.S3Interval
				}
				if len(v.SnowWalkable) > 0 {
					walkSet := make(map[[2]int]bool, len(v.SnowWalkable))
					for _, wc := range v.SnowWalkable {
						walkSet[wc] = true
					}
					for _, rc := range op.targetRange() {
						if walkSet[rc] {
							v.SnowGroundOverride = append(v.SnowGroundOverride, rc)
						}
					}
				}
			}
		}
		c.opViewBuf = append(c.opViewBuf, v)
	}
	return c.opViewBuf
}

func (c *simCtx) snowExcluded(e *enemy) bool {
	return e.spec.IsFlying || e.isLevitated() || e.invincible || (c.time != nil && *c.time < e.invincibleUntil) || e.targetFree&(tfHidden|tfUntargetable|tfInvincible) != 0
}

// SnowEnemies snapshots the live targets in spawn order. Snow never reads
// combat stats, which would require running all activity modifiers per frame.
func (c *simCtx) SnowEnemies() ([]mech.EnemyView, int) {
	c.snowViewBuf = c.snowViewBuf[:0]
	for _, e := range *c.enemies {
		if !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
			continue
		}
		x, y := e.cell()
		c.snowViewBuf = append(c.snowViewBuf, mech.EnemyView{
			Alive: true, Index: e.index, Name: e.spec.Name, Cell: [2]int{x, y}, SnowExcluded: c.snowExcluded(e),
		})
	}
	return c.snowViewBuf, len(*c.enemies)
}

func (c *simCtx) Enemies() []mech.EnemyView {
	enemies := *c.enemies
	if cap(c.enemyViewBuf) < len(enemies) {
		c.enemyViewBuf = make([]mech.EnemyView, 0, len(enemies))
	} else {
		c.enemyViewBuf = c.enemyViewBuf[:0]
	}
	for _, e := range enemies {
		ex, ey := e.cell()
		v := mech.EnemyView{
			SnowExcluded: c.snowExcluded(e),
			Neutral:      e.isNeutralAlly() || e.disguisedNeutral,
			Index:        e.index, Name: e.spec.Name, Position: e.position,
			Cell: [2]int{ex, ey},
			HP:   e.hp, Alive: e.alive(), Blocked: e.blockedBy != nil,
			Leaked: e.leaked, OffMap: e.offMap, Frozen: e.frozen(),
			PollutOnDeath: e.spec.PassivePollut, PollutRadius: e.spec.PassiveRadius,
			ATK: e.atk(), AttackInterval: e.interval(),
			SkillAtkScalePhys:  e.spec.SkillAtkScalePhys,
			SkillAtkScaleMagic: e.spec.SkillAtkScaleMagic,
			SkillAtkInit:       e.spec.SkillAtkInit,
			SkillAtkInterval:   e.spec.SkillAtkInterval,
			SkillAtkCross:      e.spec.SkillAtkCross,
			SkillAtkPollut:     e.spec.SkillAtkPollut,
			SkillAtkGroundOnly: e.spec.SkillAtkGroundOnly,
			AbilityBlocked:     blocksAbility(e.abnormalFlags()),
		}
		// 原版 `_pollute_around` 读的是 `e.blocked_by is not None and
		// e.blocked_by.alive`——**活着**的阻挡者才算数（挡它的那位这一帧刚倒，
		// 圆心就该落回敌人自己那一格）。
		if b := e.blockedBy; b != nil && b.alive() {
			v.HasBlocker = true
			v.BlockerCell = [2]int{int(b.cell[0]), int(b.cell[1])}
		}
		if c.hasProseSkills && c.ownsProseSkill(&e.spec) {
			v.SkillAtkScalePhys, v.SkillAtkScaleMagic = 0, 0
		}
		c.enemyViewBuf = append(c.enemyViewBuf, v)
	}
	return c.enemyViewBuf
}

// DamageOperator 施加机制请求的伤害。
//
// **按单位对象下标**取人（与 `Operators()` 的 `Index` 同一套编号，也就是
// `DeploySpec.Index`）：同一位干员的不同次部署是不同的对象，所以"扣血"扣的一定是
// 机制想扣的那一个。
func (c *simCtx) DamageOperator(index int, raw float64, trueDamage bool) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	op := objs[index]
	if !op.alive() {
		return
	}
	// 真伤不吃防御与法抗；否则按**物理**口径扣（机制自己说要哪种，这里不猜）。
	dealt := raw
	if !trueDamage {
		// `op.defense()` 而不是 `op.spec.DEF`：原版走的是 `current_defense()`，
		// 含技能增益、固值加成与**全场光环**（`unit.py:851`）。读规格那个定值
		// 会把光环给的防御整个漏掉，而且**不报错**。
		dealt = math.Max(raw-op.defense(), raw*0.05)
	}
	// ⚠ **必须走 `take`，不能直接 `hurt`。** 原版的机制直伤与敌方普攻是**同一个**
	// 入口（`op.take(...)`，`sim.py` 的 `_environment_tick` 就是这么写的），
	// 而「层数护盾」那道闸门就在 `take` 里（`unit.py:612-622`）：
	// 有一层就把这一下**整笔吃掉**，并按 `shield_break_heal` 回血。
	//
	// 这里曾经写 `op.hurt(dealt)`，于是**机制直伤无视层数护盾**——
	// `hsex07` 的泥岩上暴发成：t=81.0333 补的那一层没被 t=82.0 的田地病害
	// （430）吃掉，一直留到 86.3333 才破，导致它在 t=82.0 白掉 430 血、
	// 比原版早**一帧**阵亡（89.3333 vs 89.3667）。一帧之差让天桩甲改扑凯尔希，
	// 4 枚天标的归属整体挪位，可露希尔少打 4 手——判决差出 伤害 −1,100.8。
	//
	// 层数护盾的**次数制**在这里特别容易漏：它不是"少减一点伤害"，
	// 而是"这一笔完全不进血"，且会**回血**。走 `take` 才有这两件事。
	dmgType := "PHYSICAL"
	if trueDamage {
		dmgType = "TRUE"
	}
	op.takeHit(dealt, dmgType, nil, 0, nil, false)
}

// HealOperator 施加机制请求的回血。
//
// 与"负伤害"不是一回事：回血不吃减伤、也不触发受击类效果，上限是这名干员的
// 最大生命（`unit.py:111` 的 `Combatant.heal`）。怀黍离的田地病害值为 0 时
// 每秒走的就是这一条。
func (c *simCtx) HealOperator(index int, amount float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	op := objs[index]
	if !op.alive() || amount <= 0 {
		return
	}
	// 走唯一的回血入口（`operator.heal`），否则这条路上的回血不留痕迹、
	// 上限也读不到技能期间的那个（见 `heal` 与 `maxHP` 的说明）。
	op.heal(amount)
}

func (c *simCtx) ScaleEnemySpeed(index int, scale float64) {
	if c.speedReq == nil {
		c.speedReq = map[int]float64{}
	}
	c.speedReq[index] = scale
}

// HitEnemy 施加机制发起的一次**分类型**伤害（原版 `_damage_enemy` 那一路）。
//
// 与 `HitOperator` 对称，方向相反：倍率由机制算好（`raw` = 攻击力 × 倍率），
// 防御/法抗/闪避与 5% 保底由主循环按这一只**这一刻**的数值结算；
// 无敌窗口、蜕皮叠层、加速、明识形态记名也一并走主循环那唯一的出口
// （`enemy.take` → `simCtx.onEnemyHit`）。
//
// 第一个使用者是**积雪的踏入伤害**（原版 `_snow_hit`）：`magic_scale ×
// 干员当前攻击力`，**走正规法抗结算、不吃物理的 5% 保底**——所以这里必须
// 分类型，不能复用 `DamageEnemy(trueDamage)` 那种真伤通道。
//
// `src` 是伤害来源的干员下标；机制造成的伤害通常没有明确来源，传 -1
// （原版 `_damage_enemy(..., source=None)`：明识形态的记名会因此跳过，
// 而那正是原版的写法）。
func (c *simCtx) DamageEnemyTrue(e *enemy, amount float64, t float64) float64 {
	if c == nil || e == nil || !e.alive() || amount <= 0 {
		return 0
	}
	dealt := e.takeTyped(amount, "TRUE", nil, false)
	if dealt > 0 {
		if c.verdict != nil {
			c.verdict.DamageDealt += dealt
		}
		if !e.alive() && !e.pendingReborn() && e.deathTime == 0 {
			e.deathTime = t
			if c.verdict != nil {
				c.verdict.Events = append(c.verdict.Events,
					Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
		}
	}
	return dealt
}

func (c *simCtx) HitEnemy(index int, raw float64, damageType string, src int) float64 {
	e := c.enemyAt(index)
	if e == nil || raw <= 0 || (src >= 0 && e.civilian) {
		return 0
	}
	var source *operator
	if src >= 0 {
		objs := *c.objs
		if src < len(objs) {
			source = objs[src]
		}
	}
	hitDmg := resolveDamage(raw, damageType, 1.0,
		e.def(), e.res(), e.dodgeVs(damageType))
	if source != nil {
		hitDmg = applyEnemyMagicFragile(e, damageType, hitDmg)
	}
	dealt := e.takeTyped(hitDmg, damageType, source, false)
	if dealt > 0 {
		// 打向敌人的伤害在这里累计（原版 `_damage_enemy` 里的
		// `result.damage_dealt += dealt`）。与 `splashHit` 同一口径。
		c.verdict.DamageDealt += dealt
		if !e.alive() && !e.pendingReborn() {
			e.deathTime = *c.time
			c.verdict.Events = append(c.verdict.Events,
				Event{T: *c.time, Kind: "kill", Who: e.spec.Name})
		}
	}
	if traceOn {
		// `resbase` / `resdown` / `res` 三列是给"**冻结 −15**"这条动态改写的可观测量
		// （`enemy.res()` 是**动态读**，不写 `spec.RES`，所以 `PM2RES`/`PHITRES` 那两行覆盖不到它）。
		// 它们回答的是同一个问题的三半：本来多少、被拿掉多少、实际用了多少。
		//
		// ⚠ 为什么要在这里加而不是在 `res()` 里：`res()` 是**无 ctx** 的纯方法，
		// 这个文件的约定是"ctx 侧留痕"；而且 `res()` 会被每次伤害结算调用，
		// 逐帧打会淹掉痕迹（记忆：痕迹被噪声淹没比没有痕迹更糟）。
		//
		// 出处：深水用例上 `t=81.1333` 起首处分岔就是这条——同一次 SNOWENTRY、raw 相同（696），
		// 减伤因子一边 ×0.9（按 RES 10）、一边 ×1.05（按 RES −5），差额 104.38 与血量差逐位吻合。
		// `resdown=15` 一出现，就说明这一笔吃到了那条改写。
		cx, cy := e.cell()
		base := e.spec.RES
		eff := e.res()
		trace("HITENEMY t=%.4f enemy=%s idx=%d ecell=%d,%d raw=%.3f type=%s resbase=%.2f resdown=%.2f res=%.2f frozen=%t dealt=%.3f hp=%.3f",
			*c.time, e.spec.Name, e.index, cx, cy, raw, damageType,
			base, base-eff, eff, e.friendlyFrozen(), dealt, e.hp)
	}
	return dealt
}

// IsGoalCell 回答"这一格是不是防守点"（原版 `_is_goal`：`tile_end`）。
//
// Go 没有地图（`wire.go` 文件头那条原则），所以这份几何由 Python 随规格送来
// （`snow.go` 规格里的 `goal_cells`）。积雪的满层冻结要用它：**终点格豁免**——
// 把已经踏到终点的敌人冻在离终点半格处，它永远到不了终点，等于白送一条命。
//
// ⚠ 与 `spec.HighlandCells` 同一个口径：**不在表里就当没有**。所以 Python 侧
// 漏送 `goal_cells` 的症状是"终点格也被冻"——那会让漏怪数**变少**，
// 是一眼能看出的那种偏差；反过来漏送高台格是"溅射少一段"，两者都不许静默。
func (c *simCtx) IsGoalCell(cell [2]int) bool {
	for _, g := range c.spec.GoalCells {
		if g == cell {
			return true
		}
	}
	return false
}

// SetEnemyFrozen 把一只敌人标记为**被冻住**（原版 `e.frozen`）。
//
// ⚠ 原版的 `frozen` 是**复合判据**（`sim.py:1139`）：每帧重置成
// `freeze_timer > 0`，然后由积雪在 1156 那一行补上"所站格满层"。守这个字段的
// 是"不推进、不出手"两处闸门，所以少写一半的后果是**冻结静默失效**——
// 敌人照走照打，而判决上看不出"是冻结没生效"还是"本来就没人冻它"。
//
// 于是实现上分成两个字段：`frozenSnow` 是机制写的那一半（本方法），
// `freezeTimer` 是计时器那一半。读的地方一律用 `e.frozen()`（复合）。
func (c *simCtx) SetEnemyFrozen(index int, on bool) {
	if e := c.enemyAt(index); e != nil {
		if on && (e.isNeutralAlly() || e.disguisedNeutral || e.offMap || e.spec.Immunities["frozenImmune"]) {
			e.frozenSnow = false
			return
		}
		e.frozenSnow = on
	}
}

// ApplyEnemyCold 对存活且未漏怪/离场的敌人施加寒冷秒数（已有寒冷时由 applyCold 转为冻结）。
func (c *simCtx) ApplyEnemyCold(index int, seconds float64, friendly bool) {
	if e := c.enemyAt(index); e != nil && e.alive() && !e.leaked && !e.offMap {
		e.applyCold(seconds, friendly)
	}
}

func (c *simCtx) OperatorAddSP(index int, delta float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	op := objs[index]
	if !op.alive() || op.spec.Skill == nil || op.spec.Skill.Passive || op.skillActive {
		return
	}
	sk := op.spec.Skill
	cap := sk.SPCost * math.Max(1, float64(sk.MaxCharge))
	if delta >= 0 {
		op.sp = op.spClock.AddNumeric(op.sp, delta, cap)
	} else {
		op.sp = math.Max(0, op.sp+delta)
		op.spClock.Reset()
	}
}

func (c *simCtx) OperatorActedThisFrame(index int) bool {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return false
	}
	return objs[index].actedThisFrame
}

func (c *simCtx) OperatorRangeCells(index int) [][2]int {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return nil
	}
	return objs[index].targetRange()
}

func (c *simCtx) SetOperatorDoze(index int, duration float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	op := objs[index]
	if !op.alive() || duration <= 0 {
		return
	}
	if duration > op.dozeTimer {
		op.dozeTimer = duration
		op.dozeClock.Reset()
	}
}

func (c *simCtx) OperatorSP(index int) float64 {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return 0
	}
	return objs[index].sp
}

func (o *operator) applyStun(duration float64) {
	if o == nil || !o.alive() || duration <= 0 {
		return
	}
	if duration > o.stunTimer {
		o.stunTimer = duration
		o.stunClock.Reset()
	}
}

func (o *operator) act55AspdDelta() float64 {
	if o == nil {
		return 0
	}
	return o.trenchAspdBonus + o.infectionAspd + o.kingdomAspdDelta
}

func (c *simCtx) ApplyOperatorStun(index int, seconds float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	objs[index].applyStun(seconds)
}

func (c *simCtx) ApplyEnemyStun(index int, seconds float64) {
	if e := c.enemyAt(index); e != nil && e.alive() && !e.leaked && !e.offMap {
		e.applyStun(seconds)
	}
}

func (c *simCtx) ApplyEnemyTrenchStun(index int, seconds float64) {
	if e := c.enemyAt(index); e != nil && e.alive() && !e.leaked && !e.offMap && !e.act55ImmuneToTrenchStun() {
		e.applyStun(seconds)
	}
}

func (c *simCtx) SetOperatorTrenchBuff(index int, tauntDelta float64, aspdBonus float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	objs[index].trenchTauntDelta = tauntDelta
	objs[index].trenchAspdBonus = aspdBonus
}

func (c *simCtx) SetOperatorInfectionBuff(index int, atkBonus float64, aspdBonus float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	objs[index].infectionAtkPct = atkBonus
	objs[index].infectionAspd = aspdBonus
}

func (c *simCtx) SetOperatorKingdomASPD(index int, delta float64) {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return
	}
	objs[index].kingdomAspdDelta = delta
}

func (c *simCtx) StageRouteEndpoints() ([][2]int, [][2]int) {
	var starts [][2]int
	var goals [][2]int
	seenS := map[[2]int]bool{}
	seenG := map[[2]int]bool{}
	if c.spec != nil {
		for _, g := range c.spec.GoalCells {
			if !seenG[g] {
				seenG[g] = true
				goals = append(goals, g)
			}
		}
		for _, sp := range c.spec.Spawns {
			var firstPt, lastPt [2]float64
			hasWalk := false
			for _, leg := range sp.Legs {
				if leg.Kind == "walk" && len(leg.Points) > 0 {
					if !hasWalk {
						firstPt = leg.Points[0]
						hasWalk = true
					}
					lastPt = leg.Points[len(leg.Points)-1]
				}
			}
			if hasWalk {
				sc := [2]int{int(math.RoundToEven(firstPt[0])), int(math.RoundToEven(firstPt[1]))}
				gc := [2]int{int(math.RoundToEven(lastPt[0])), int(math.RoundToEven(lastPt[1]))}
				if !seenS[sc] {
					seenS[sc] = true
					starts = append(starts, sc)
				}
				if !seenG[gc] {
					seenG[gc] = true
					goals = append(goals, gc)
				}
			}
		}
	}
	return starts, goals
}

func (c *simCtx) StageID() string {
	if c.spec == nil {
		return ""
	}
	return c.spec.Stage
}

func (c *simCtx) deployAct55Trap(key string, cell [2]int) bool {
	if c.mechanisms == nil {
		return false
	}
	if mech.IsFlipboardKey(key) {
		return c.mechanisms.Act55PlaceFlipboard(cell, key)
	}
	if key == mech.TrapGrenade {
		return c.mechanisms.Act55DeployGrenade(cell)
	}
	return false
}

// HitOperator 施加机制发起的一次**分类型**伤害（原版 `resolve_damage` 那一路）。
// 与 `DamageOperator` 的分工：那个是真伤（田地每秒伤害就不吃减伤），这个要先过
// 这名干员**这一刻**的防御/法抗/闪避与 5% 保底——那些数只有主循环有，机制不该
// 自己抄一份（抄了就会随技能开关而漂）。受击回技力也在这里补上，与主循环自己
// 出手时共用 `spOnHit`。
func (c *simCtx) HitOperator(index int, raw float64, damageType string) float64 {
	objs := *c.objs
	if index < 0 || index >= len(objs) {
		return 0
	}
	op := objs[index]
	if !op.alive() {
		return 0
	}
	if op.spec.CharID == chen3CharID && op.chen3State != nil {
		isPhysOrMagic := (damageType == "PHYSICAL" || damageType == "MAGIC")
		if op.chen3State.CheckAndConsumeDodgeWithRNG(isPhysOrMagic, op.ensureProbRNG()) {
			return 0
		}
	}
	dealt := op.takeWithMeta(resolveDamage(raw, damageType, 1.0,
		op.defense(), op.res(), op.dodgeVs(damageType)), damageType, nil, 0)
	if traceOn {
		// 机制打干员的**唯一**入口（含怀黍离技能「污」与全场总攻击装置）。
		trace("HITOP t=%.4f op=%s raw=%.3f type=%s dealt=%.3f",
			*c.time, op.spec.Name, raw, damageType, dealt)
	}
	spOnHit(op, dealt)
	return dealt
}

// PauseEnemy 把这一只敌人的动作停顿推到一个下限（原版
// `e.attack_pause = max(e.attack_pause, self.enemy_windup)`）。
func (c *simCtx) PauseEnemy(index int, seconds float64) {
	for _, e := range *c.enemies {
		if e.index == index {
			e.attackPause = math.Max(e.attackPause, seconds)
			return
		}
	}
}

// enemyAt 按**出怪顺序下标**取对象（机制递过来的下标就是它）。
func (c *simCtx) enemyAt(index int) *enemy {
	for _, e := range *c.enemies {
		if e.index == index {
			return e
		}
	}
	return nil
}

// EnemyHP / EnemyMaxHP / SetEnemyHP —— 天桩链的**直接写血**通道。
//
// ⚠ 这里刻意**不走 `take`**：原版那三处（甲监测重设生命、激活自伤、乙/天标自毁）
// 全是 `e.hp = ...` 的直写，既不计入"我方造成的伤害"，也不该触发任何受击类效果。
// 用 `take` 会把它们记成战果——那是"看不出错"的那类差别（判决里只差一个数）。
func (c *simCtx) EnemyHP(index int) float64 {
	if e := c.enemyAt(index); e != nil {
		return e.hp
	}
	return 0
}

func (c *simCtx) EnemyMaxHP(index int) float64 {
	if e := c.enemyAt(index); e != nil {
		return e.spec.HP
	}
	return 0
}

func (c *simCtx) SetEnemyHP(index int, hp float64) {
	if e := c.enemyAt(index); e != nil {
		if hp < 0 {
			hp = 0
		}
		if e.juWound != nil && hp > e.hp {
			return
		}
		e.hp = hp
		// Pile monitor HP tracks actual pollution / pollut_full. value_eff is
		// the warning threshold. The pile mechanic alone owns activation.
		if e.invincible && e.spec.AwakeValueEff > 0 && e.spec.AwakeValue > 0 && c.farmland != nil {
			warning := c.pollutionAt(e.cell()) >= e.spec.AwakeValueEff
			if warning && !e.awakeWarning && c.verdict != nil {
				c.verdict.Events = append(c.verdict.Events, Event{T: c.Now(), Kind: "awake_warning", Who: e.spec.Name})
			}
			e.awakeWarning = warning
		}
	}
}

func (c *simCtx) EnemyPosition(index int) [2]float64 {
	if e := c.enemyAt(index); e != nil {
		return e.position
	}
	return [2]float64{}
}

func (c *simCtx) SetEnemyPosition(index int, position [2]float64) {
	if e := c.enemyAt(index); e != nil {
		e.position = position
	}
}

// SetEnemyRoute 把一只敌人的走位换成一条新的折线（原版 `e.route = [...]` 之后
// 交给普通推进；`e.progress = 0` 重新从这条线的头开始量）。
//
// ⚠ 走完**就是漏怪**：`advance` 把腿走完 → `reachedEnd` 成立 → 第 8 步结算扣命。
// 乙的"扑向干员"用的正是这条路，所以它可以自己飞到目标格（贴到 0.5 之内时机
// 制再把它钉住），也可能扑空走完、以漏怪收场——原版两件事都会发生。
//
// **只给一个点**时＝"钉在这一格"（换成自缚腿）：原版「贴到目标」那一步就是
// `e.route = [op.cell]` ＋ `e.legs = []`，一条单点路线永远走不完，于是它既不动
// 也不会漏怪。⚠ 只改位置而不换路线是个真错：旧的那条飞行路线还挂着，下一帧
// `advance` 会沿着它继续往前挪（实测 HS-S-1 就是这么让一只乙在自毁前多挨了一下）。
func (c *simCtx) SetEnemyRoute(index int, points [][2]float64) {
	e := c.enemyAt(index)
	if e == nil || len(points) == 0 {
		return
	}
	setRoute(e, points)
}

// setRoute 把一名敌人的路线**整个换掉**（原版就是直接写 `e.route` / `e.legs`）。
//
// 天桩-乙每帧都会调它（`_pile_diver_tick` 的两支：扑向目标 / 贴上去后钉住），
// 所以它与 `SetEnemyRoute` 必须是**同一段实现**——两份的话，"钉住"那一支
// 迟早只在一边改对。单点路线给 `static`（不动，也不会被判成走到终点）。
func setRoute(e *enemy, points [][2]float64) {
	e.progress = 0
	e.legU = 0
	e.legIndex = 0
	e.offMap = false
	if len(points) == 1 {
		e.spec.Legs = []LegSpec{{Kind: "static", Points: points}}
		e.position = points[0]
		return
	}
	length := 0.0
	for i := 1; i < len(points); i++ {
		length += num.Hypot(points[i][0]-points[i-1][0], points[i][1]-points[i-1][1])
	}
	e.spec.Legs = []LegSpec{{Kind: "walk", Points: points, Length: length}}
}

// pileDiverTick 是**出怪表刷出来的**天桩-乙的行为（原版 `_pile_diver_tick`，
// `sim.py:4734-4785`，帧位 3.9）。
//
// 为什么它不在机制层：原版跑这段的 `_pile_tick` 第 ② 段是**遍历全体敌人**
// 按类型分派（`sim.py:4651-4659`），`_pile_mark_key` 认的是**所有**乙，
// 不区分"装置召唤的"还是"出怪表刷的"。机制层的 `PileTick` 只管它自己的
// `m.units`（`huai_shu_li.go:192`）——本关一个天桩装置都没有，那边的记账是空的，
// 于是这些乙在 Go 里**没人推**，只会沿出怪表的腿一路走出图外漏掉。
//
// ⚠ 与机制层的**帧内交错**没有对齐：原版三种单位在同一次遍历里按敌人列表顺序
// 分派，这里是"机制层跑完再跑这一段"。本关（无天桩装置）两者不可能同时非空，
// 所以先按这个顺序落；将来遇到"既有装置召唤的乙、又有出怪表刷的乙"的关卡，
// 要回来把两者合进同一次遍历。
func pileDiverTick(enemies []*enemy, ops []*operator, t float64, c *simCtx) {
	for _, e := range enemies {
		if !e.spec.Diver {
			continue
		}
		//: 原版 `_pile_tick` 第 ② 段的四道闸门（`sim.py:4652`）
		if e.hp <= 0 || e.leaked || e.offMap || e.rebornAt >= 0 {
			continue
		}
		// ① 「攻击结束时强制击杀自身」。走**直接写血**（原版 `e.hp = 0.0`）：
		//    按原版注释，"这不是我方击杀，也不该触发任何『被击倒』类效果"。
		//    Go 的击杀数在挨打那条路上记账，直接写 hp 不会进 `verdict.Kills`；
		//    而乙的 `kill_cost` 本来就是 0，结算里那条奖励也不会触发。
		if e.diverBoomAt >= 0 && t >= e.diverBoomAt {
			e.hp = 0
			e.deathTime = t
			if traceOn {
				trace("PILEBOOM t=%.4f enemy=%s idx=%d", t, e.spec.Name, e.index)
			}
			continue
		}
		// ② 登场自缚没走完，或已经咬过一口了 → 什么都不做
		if e.diverIdle > 0 || e.diverBitten {
			continue
		}
		// ③ 最近的**存活**干员。原版不设距离上限：正文写的是「扑到…身上」，
		//    而数据里 `rangeRadius = −1`，加一个上限就是凭空造数
		//    （两种读法都登记在 `docs/verdicts-pending.md`）。
		target := nearestAliveOperator(ops, e.position)
		if target == nil {
			continue
		}
		dx := target.cell[0] - e.position[0]
		dy := target.cell[1] - e.position[1]
		if num.Hypot(dx, dy) <= 0.5 && e.canUseAbility() {
			// 已经贴到目标格：钉住——换成单点路线，免得"走到路线终点"被判成漏怪
			setRoute(e, [][2]float64{target.cell})
			dmg := resolveDamage(e.atk(), e.spec.DamageType, 1.0,
				target.defense(), target.res(), target.dodgeVs(e.spec.DamageType))
			dealt := target.takeWithMeta(dmg, e.spec.DamageType, nil, 0)
			spOnHit(target, dealt)
			e.diverBitten = true
			e.diverBoomAt = t + c.EnemyWindup()
			attachMark(e, target, ops, t, c)
			if traceOn {
				trace("PILEBITE t=%.4f enemy=%s idx=%d target=%s dealt=%.3f boom=%.4f",
					t, e.spec.Name, e.index, target.spec.Name, dealt, e.diverBoomAt)
			}
			continue
		}
		// ④ 还没到 → 朝目标扑。**每帧都指一遍**：目标换人、或目标刚登场时，
		//    路线都要重设（原版 4781-4785 的注释就是这么写的）。
		setRoute(e, [][2]float64{e.position, target.cell})
	}
}

// nearestAliveOperator 是离 `from` 最近的**存活且未撤退**的干员。
// 原版用 `math.dist` 比欧氏距离、并列取先遇到的（`<` 不是 `<=`）。
func nearestAliveOperator(ops []*operator, from [2]float64) *operator {
	var best *operator
	bestD := math.Inf(1)
	for _, op := range ops {
		if !op.alive() {
			continue
		}
		d := num.Hypot(op.cell[0]-from[0], op.cell[1]-from[1])
		if d < bestD {
			bestD = d
			best = op
		}
	}
	return best
}

// attachMark 是乙咬中之后挂天标那一步（原版 `_pile_attach_mark`，
// `sim.py:4787-4807`）。
//
// 在**目标所在地块中心**造一个天标敌人。⚠ 三个容易漏的点：
//
//  1. 它是**敌人**，不是 buff——要进 `*c.enemies`，否则我方索敌看不见它
//     （原版的出手账里确实有一笔打在它身上）。
//  2. 路线必须是**单点**（`static`）：原版 `reached_end` 要求路线长度 > 0，
//     单点路线长度为 0，所以它既不动、也不会被判成走到终点而漏怪。
//     主循环的 `SpawnSpec.Static` **没有被消费**（只有机制层那份模板认它），
//     所以这里直接改腿，别指望那个字段。
//  3. `attached` 是**登场那一刻的快照**：半径 0.3 从格心量出去够不到别格
//     （干员都在格心、相邻 1.0 格），所以快照就是这一格的人。
func attachMark(diver *enemy, target *operator, ops []*operator,
	t float64, c *simCtx) {
	if diver.spec.Mark == nil {
		return
	}
	cell := target.cell
	spec := *diver.spec.Mark
	spec.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{cell}}}
	m := newEnemy(spec, c.nextEnemyIndex, cell, c)
	c.nextEnemyIndex++
	//: ⚠ 不可阻挡读的是 `spec.Unblockable`（`sim.go:1686`），敌人身上**没有**
	//: 单独的 `unblockable` 位——写成 `m.unblockable = true` 编译不过，
	//: 而如果哪天有人"顺手加一个字段"，它会静默不生效。改规格这一份才对。
	m.spec.Unblockable = true
	m.attachDamage = spec.AttachDamage
	m.attachRadius = spec.AttachRadius
	radius := spec.AttachRadius
	if radius <= 0 {
		radius = 0.3
	}
	for _, op := range ops {
		if !op.alive() {
			continue
		}
		if num.Hypot(op.cell[0]-cell[0], op.cell[1]-cell[1]) <= radius {
			m.attached = append(m.attached, op)
		}
	}
	*c.enemies = append(*c.enemies, m)
	if traceOn {
		trace("PILEMARK t=%.4f enemy=%s idx=%d cell=%.4f,%.4f attached=%d dmg=%.3f",
			t, m.spec.Name, m.index, cell[0], cell[1], len(m.attached), m.attachDamage)
	}
}

// pileMarkTick 是身上的天标的每秒结算（原版 `_pile_mark_tick`，`sim.py:4809-4824`）。
//
// 附着对象**全部退场就自毁**（直接写血，不是我方击杀）。
// 伤害是「预计算无途径物理伤害」= 定额，**不走 `resolveDamage`**（不吃防御、
// 不吃法抗），所以这里直接 `take`。
//
// ⚠ 原版这一行还套了一层 `_species_resist(op, e, ...)`（泥岩「手足相惜」一类
// 的按物种减伤），**Go 侧还没有这个机制**。差在哪只能靠对拍发现——写在这里
// 免得下一次又要从头找。
func pileMarkTick(enemies []*enemy, t float64, dt float64) {
	for _, e := range enemies {
		if e.attachDamage <= 0 {
			continue
		}
		if e.hp <= 0 || e.leaked || e.offMap || e.rebornAt >= 0 {
			continue
		}
		//: 快照里还有谁是活的（原版 `[op for op in e.attached if ...]`）
		alive := e.attached[:0:0]
		for _, op := range e.attached {
			if op.alive() {
				alive = append(alive, op)
			}
		}
		if len(alive) == 0 {
			e.hp = 0
			e.deathTime = t
			if traceOn {
				trace("PILEMARKGONE t=%.4f enemy=%s idx=%d", t, e.spec.Name, e.index)
			}
			continue
		}
		e.attachTimer += dt
		for e.attachTimer >= 1.0 {
			e.attachTimer -= 1.0
			for _, op := range alive {
				dealt := op.takeWithMeta(e.attachDamage, "PHYSICAL", nil, 0)
				if traceOn {
					trace("PILEMARKDMG t=%.4f enemy=%s idx=%d target=%s dealt=%.3f",
						t, e.spec.Name, e.index, op.spec.Name, dealt)
				}
			}
		}
	}
}

// EnemyMoveSpeed 是这一只**这一刻**的推进速度：与主循环 `advance` 用的是同一个
// 算式（`spec.MoveSpeed × 自身乘区 × 关卡乘区 × 机制请求的乘区`），免得机制自己
// 抄一份。`自身乘区`就是原版 `haste_multiplier`（明识形态的清水会改它）。
func (c *simCtx) EnemyMoveSpeed(index int) float64 {
	if e := c.enemyAt(index); e != nil {
		//: 与 `advance` 同一口径、同一顺序（原版六项连乘，见那里的注释）：
		//: 机制看到的移速与真正推进用的移速必须**逐位**相同，否则
		//: "机制按 A 减速、主循环按 B 推进"会在末位长期分家。
		speed := e.spec.MoveSpeed * c.spec.SpeedScale * c.speedFor(index) * e.movementHaste()
		if e.juWound != nil {
			speed *= e.juWound.speed
		}
		if e.clemntSlow != 0 {
			speed *= 1 + e.clemntSlow
		}
		if e.sariaSlow != 0 {
			speed *= 1 + e.sariaSlow
		}
		if e.sim != nil && e.sim.objs != nil {
			for _, op := range *e.sim.objs {
				if op != nil && op.alive() {
					if ms, ok := operatorHandlerFor(op.spec.CharID).(EnemyMoveSpeedModifier); ok {
						if delta := ms.EnemyMoveSpeedDeltaFor(op, e); delta != 0 {
							factor := 1.0 + delta
							if factor < 0.1 {
								factor = 0.1
							}
							speed *= factor
						}
					}
				}
			}
		}
		return speed
	}
	return 0
}

// SetEnemyInvincible 关掉/打开甲的监测态无敌（原版 `always_invincible`）。
func (c *simCtx) SetEnemyInvincible(index int, on bool) {
	if e := c.enemyAt(index); e != nil {
		e.invincible = on
	}
}

// EnemyWindup 是这一关的"出手动作时间"（原版 `self.enemy_windup`）。
func (c *simCtx) EnemyWindup() float64 { return c.spec.EnemyWindup }

func (c *simCtx) Log(format string, args ...any) {
	c.verdict.Events = append(c.verdict.Events, Event{
		T: *c.time, Kind: "mech", Who: fmt.Sprintf(format, args...)})
}

func (c *simCtx) Now() float64 { return *c.time }

// Trace 写一行痕迹：只有 `RIOS_TRACE=1` 才输出，且只走 stderr。
// 与 `Log` 分开——`Log` 会进判决的 `events`，痕迹不该改变判决的载荷。
func (c *simCtx) Trace(format string, args ...any) {
	if traceOn {
		trace(format, args...)
	}
}

// initMechTrace 把主包的痕迹通道交给机制层（`mech.Trace`）。
//
// 机制内部那些拿不到 `Ctx` 的小方法（`tick`/`cast`/`add`）要靠它才能打痕迹，
// 而"计时器为什么不动、施放为什么没发生"只能在这些地方问。
// 未调用时 `mech.Trace` 是 no-op——单测里不需要任何桩。
func initMechTrace() {
	if traceOn {
		mech.Trace = trace
		mech.TraceOn = true
	}
}

// ================================================================ 推进

// advance 沿分段计划推进 dt 秒（`EnemyUnit._advance_legs`，unit.py）。
//
// sluggishSlowPct 是【停顿】的减速比例。
//
// ★ 项目记录 2026-09-25 裁定：「梓兰特性的停顿与其他的相同，都是**减速 80%**」。
// 依 `<@ba.…>` 无关的既有约定，这是一个**全局常数**，不是每名干员各带一个数——
// 干员黑板里的 `sluggish`（梓兰 0.8）是**持续秒数**（出处：`formula.py:585` 的
// note「文案未给时长，数值在黑板 sluggish」，与 `attack@sluggish` 同一条口径）。
const sluggishSlowPct = 0.8

// sluggishFactor 是推进速度上要乘的那个系数。
//
// ⚠ **没有停顿时必须恰好是 1.0**：调用点是左到右连乘的末尾（`advance` 的注释里
// 写了为什么不许提前合并），乘 1.0 在 IEEE754 下是精确的 ⇒ 没中停顿的敌人在这次
// 改动前后**逐位相同**。这正是这次改语义还能保住既有读数可比性的原因。
func (e *enemy) sluggishFactor() float64 {
	if e.sluggishTimer > 0 {
		return 1.0 - sluggishSlowPct
	}
	return 1.0
}

// advance 把一只敌人按 `dt` 推进（原版 `EnemyUnit.advance`）。
//
// 三种段共用 `legU`：走段里它是已走格数，等待/离场段里是已过秒数。
// 整个循环**以时间为预算**——按格数当预算的话，等待段会被移速缩放，
// 3 秒的待命会被拉成好几分钟。
func advance(e *enemy, dt, speedScale, speedMult float64) {
	// `e.haste` 是原版 `haste_multiplier`（明识形态的清水会改它）。
	//
	//: ⚠⚠ **四项必须逐项、按原版的顺序左到右连乘，不许提前合并任何两项。**
	//: 原版（`unit.py:1493-1496`）是**六项**连乘：
	//:     move_speed * speed_scale * speed_multiplier * haste_multiplier
	//:                * (1 - slow_pct) * lock_slow
	//: （后两项在本关恒为 1.0，乘 1.0 是精确的，省略无害。）
	//:
	//: ★ 2026-09-25 起末尾多一项 `sluggishFactor()`（【停顿】＝减速 80%，项目裁定）。
	//: 它**必须挂在最末**、不许并进前面任何一项：没停顿的敌人乘的是精确的 1.0，
	//: 于是这次改语义对它们**逐位无影响**——这是能用既有读数当参照的前提。
	//:
	//: 这里曾经写成 `MoveSpeed * haste * (SpeedScale * speedFor(idx))`——
	//: 把 `speed_scale * speed_multiplier` **先乘成一个数**再参与。
	//: 浮点乘法**不满足结合律**，`(mv*h)*(ss*sm)` 与 `((mv*ss)*sm)*h`
	//: 在末位就分了家。每帧差 ~1e-16，累加 500 帧就是 1e-14 量级，
	//: 足以让**卡在半整数坐标上**的敌人翻格——`hsex07` 里那只除秽的
	//: x 原版算成 `7.4999999999999885`（落格 7、在凛冬范围内、当主目标），
	//: Go 算成 `7.5000000`（落格 8、不在范围、只能当溅射受害者），
	//: 判决因此差出 杀 +1 / 用时 +12.7s。排查全过程见
	//: `AK-TACTIC-进度.md` §3.12–§3.15。
	if e.juWound != nil {
		speedMult *= e.juWound.speed
	}
	speed := e.spec.MoveSpeed * speedScale * speedMult * e.movementHaste() * e.sluggishFactor() * e.act56MoveSpeedMul() * e.act55MoveSpeedMul()
	if e.clemntSlow != 0 {
		speed *= 1 + e.clemntSlow
	}
	if e.sariaSlow != 0 {
		speed *= 1 + e.sariaSlow
	}
	if actMul := dispatchActivityEnemyMoveSpeedMul(e); actMul != 1.0 {
		speed *= actMul
	}
	if e.wangSlows != nil && e.sim != nil && e.sim.time != nil {
		speed = e.wangSlows.speed(speed, *e.sim.time)
	}
	//: 逻各斯技能二「提喻」：被锁定的目标移速按层爬坡下降。
	//: `logosMoveScale()` 在没叠过层时**恰好返回 1.0**，乘 1.0 在 IEEE754 下
	//: 是精确的 ⇒ 没被她盯上的敌人这次接线前后逐位相同。
	if e.logosMoveDown != 0 {
		speed *= e.logosMoveScale()
	}
	// 阿斯卡纶第一天赋与技能减速
	if e.sim != nil && e.sim.objs != nil {
		for _, op := range *e.sim.objs {
			if op != nil && op.spec.CharID == asclnCharID && op.asclnRuntime != nil && op.alive() {
				cx, cy := e.cell()
				inRange := inCells(op.targetRange(), [2]int{cx, cy})
				asclnMod := op.asclnRuntime.EnemyMoveSpeedModifier(e.index, inRange)
				if asclnMod != 0 {
					factor := 1.0 + asclnMod
					if factor < 0.1 {
						factor = 0.1 // 舟游移速下限通常保底 0.1
					}
					speed *= factor
				}
			}
			// 国度（char_4246_dminon）模组 AMB-X 特性范围内移速 -20%
			if op != nil && op.spec.CharID == dminonCharID && op.dminonRuntime != nil && op.alive() {
				cx, cy := e.cell()
				inRange := inCells(op.targetRange(), [2]int{cx, cy})
				dminonMod := op.dminonRuntime.EnemyMoveSpeedModifier(inRange)
				if dminonMod != 0 {
					factor := 1.0 + dminonMod
					if factor < 0.1 {
						factor = 0.1
					}
					speed *= factor
				}
			}
			// 通用插件干员敌人移速修正钩子（如旅骨炼金单元减速）
			if op != nil && op.alive() {
				if ms, ok := operatorHandlerFor(op.spec.CharID).(EnemyMoveSpeedModifier); ok {
					if delta := ms.EnemyMoveSpeedDeltaFor(op, e); delta != 0 {
						factor := 1.0 + delta
						if factor < 0.1 {
							factor = 0.1
						}
						speed *= factor
					}
				}
			}
		}
	}
	if speed <= 0 {
		return
	}
	// 移速**变化即记一笔**（不逐帧打，那样 72 只 × 2900 帧没法看）。
	//
	// ⚠ 只看"整速变化"不够：机制自己算的那一段（如积雪的 `speed_multiplier`）
	// 是**每帧重算**的，整速不变不代表它没变。要盯那一段得看机制的痕迹
	// （`SNOWSLOW`），两者并排才是完整的现场。
	if traceOn && speed != e.traceSpeed {
		e.traceSpeed = speed
		trace("SPEED t=%.4f enemy=%s speed=%.6f move=%.4f haste=%.6f scale=%.6f mult=%.6f",
			*e.sim.time, e.spec.Name, speed, e.spec.MoveSpeed, e.haste, speedScale, speedMult)
	}
	left := dt
	guard := 0
	for left > 1e-12 && e.legIndex < len(e.spec.Legs) {
		guard++
		if guard > 4096 {
			break
		}
		leg := e.spec.Legs[e.legIndex]
		e.offMap = leg.Kind == "vanish"
		if leg.Kind == "static" {
			// 自缚：**站位不动，但 `progress` 照涨**。
			//
			// 原版对"没有分段计划"的敌人走的是（`unit.py:1504-1505`）
			//     self.progress += speed * dt
			//     self.position = point_at(self.route, self.progress)
			// 而自缚者的 `route` 只有**一个点**，`point_at` 对单点折线
			// 循环体一次都不进、直接 `return points[-1]` —— 也就是
			// **位置钉死、`progress` 一直在涨**。
			//
			// `legU` **不涨**：它只喂 `pointAt`，涨了会被 `reachedEnd` 当成
			// 走到终点（原版靠"路线长度 > 0 才算走到终点"达到同一效果）。
			e.progress += speed * left
			break
		}
		if leg.Kind == "walk" {
			room := leg.Length - e.legU
			if room <= 0 {
				e.nextLeg()
				continue
			}
			can := speed * left
			step := math.Min(can, room)
			e.legU += step
			e.progress += step
			e.position = pointAt(leg.Points, e.legU)
			left -= step / speed
			if step >= room-1e-9 {
				e.nextLeg()
			} else {
				break
			}
		} else {
			room := leg.Seconds - e.legU
			if room <= 0 {
				e.nextLeg()
				continue
			}
			step := math.Min(left, room)
			e.legU += step
			left -= step
			if step >= room-1e-9 {
				e.nextLeg()
			} else {
				break
			}
		}
	}
	if e.legIndex >= len(e.spec.Legs) {
		e.offMap = false
	}
}

func (e *enemy) nextLeg() {
	e.legIndex++
	e.legU = 0
}

// pointAt 沿折线走 travelled 格之后的位置（`unit.point_at`）。
func pointAt(points [][2]float64, travelled float64) [2]float64 {
	if len(points) == 0 {
		return [2]float64{0, 0}
	}
	if travelled <= 0 {
		return points[0]
	}
	acc := 0.0
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		seg := num.Hypot(b[0]-a[0], b[1]-a[1])
		if seg <= 0 {
			continue
		}
		if acc+seg >= travelled {
			k := (travelled - acc) / seg
			return [2]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k}
		}
		acc += seg
	}
	return points[len(points)-1]
}

// PRTS「阻挡」：出场即扫描，之后每 3 帧一次。解除阻挡仍逐帧处理。
func (op *operator) blockScanDue() bool {
	if op.sim == nil || op.sim.frame == nil {
		return true
	}
	f := op.sim.Frame()
	if f < op.nextBlockScan {
		return false
	}
	op.nextBlockScan = f + 3
	return true
}

// Re-scan after each capture because the remaining capacity can change.
// Equal distances retain spawn order.
func acquireGroundBlocks(op *operator, enemies []*enemy, limit int, state *MechBlockCamoState) {
	if !op.alive() || op.imprisoned() || op.stunTimer > 0 || op.dozeTimer > 0 || limit <= 0 {
		return
	}
	radiusSq := groundBlockRadiusSq
	if state != nil {
		radiusSq = EffectiveBlockRadiusSq(op, math.Sqrt(groundBlockRadiusSq), state)
	}
	for free := limit - op.blockedWeight(); free > 0; {
		var nearest *enemy
		best := radiusSq
		for _, e := range enemies {
			if e == nil || e.hp <= 0 || e.leaked || e.offMap || e.blockedBy != nil || e.spec.IsFlying || e.spec.Unblockable || e.juWound != nil {
				continue
			}
			dx, dy := e.position[0]-op.cell[0], e.position[1]-op.cell[1]
			d := dx*dx + dy*dy
			if d > best || (nearest != nil && d == best) || e.civilianBlocksDisabled() || e.isUnbalanced() || e.isSleepingOrNightmare() || e.isDowned() || e.isLevitated() || e.blockCost() > free {
				continue
			}
			nearest, best = e, d
		}
		if nearest == nil {
			return
		}
		nearest.blockedBy = op
		op.blocking = append(op.blocking, nearest)
		startBlockOffset(nearest, op)
		free -= nearest.blockCost()
	}
}

func updateBlocking(ops []*operator, enemies []*enemy) {
	for _, op := range ops {
		if len(op.blocking) == 0 {
			continue
		}
		if !op.alive() || op.imprisoned() || op.stunTimer > 0 || op.dozeTimer > 0 {
			for _, e := range op.blocking {
				if e != nil && e.blockedBy == op {
					e.blockedBy = nil
				}
			}
			op.blocking = op.blocking[:0]
			continue
		}
		keep := op.blocking[:0]
		for _, e := range op.blocking {
			if e != nil && e.hp > 0 && !e.leaked && !e.offMap && e.blockedBy == op && !e.civilianBlocksDisabled() && !e.isSleepingOrNightmare() {
				keep = append(keep, e)
			} else if e != nil && e.blockedBy == op {
				e.blockedBy = nil
			}
		}
		op.blocking = keep
		EnforceDynamicBlockLimit(op, op.effectiveBlockLimit())
	}
	for _, op := range ops {
		if op.blockScanDue() {
			acquireGroundBlocks(op, enemies, op.effectiveBlockLimit(), op.blockCamo)
		}
	}
	for _, e := range enemies {
		if b := e.blockedBy; b != nil && (!b.alive() || b.imprisoned() || b.stunTimer > 0 || b.dozeTimer > 0) {
			e.blockedBy = nil
		}
	}
}

// traitDrainTick 是原版 `_trait_tick`（`sim.py:1975`）：每帧扣一次职业特性
// 「**自身生命会不断流失**」（怪杰那一族，如新约能天使）的血。
//
// 逐条复刻原版那四行：
//
//		for op in self.operators:
//		    if op.hp_drain_per_sec <= 0.0 or not op.alive: continue
//		    op.hp = max(0.0, op.hp - op.max_hp * op.hp_drain_per_sec * dt)
//
//	  * `rate <= 0` 或**已经倒下/已撤退**的干员直接跳过（原版判 `not op.alive`，
//	    Go 的同名读法是 `alive()`：`hp > 0 && !retreated`）；
//	  * 扣的是**生命上限**的比例，不是当前血量的比例；
//	  * **封底到 0**，不在这里做撤退——原版写得很清楚：「扣到 0 之后 `alive` 就是
//	    False，后面几段都会跳过她，不必在这里做撤退」。额外的撤退会多记一笔
//	    离场，那是判决级的偏差。
//
// ⚠ 上限走 `o.maxHP()` 而**不是** `o.spec.MaxHP`：技能可以改生命上限
// （原版 `apply_max_hp_bonus`，见 `wire.go::Profile.MaxHP`），全仓取上限
// 只有 `maxHP()` 这一个入口。这里再写一遍公式，就是本仓记过的
// 「同一个公式两处各写一份，一改就对不上」。
//
// ★ `DRAIN` 是这条机制**唯一**的行使判据：它在判决面上**看不见**——以
// main_00-01 为例，76.43 秒 × 1%/s 只掉掉约 76% 生命上限，不足以致死，
// 判决四数可以逐位不变（那种「绿」是零信息量的）。没有痕迹就没有证据
// 说明这一段真的跑过，所以每次**真的扣了血**都打一行。
func traitDrainTick(ops []*operator, dt, t float64) {
	for _, op := range ops {
		if b := op.flwr2Buff; b != nil {
			b.tick(op, dt)
		}
		rate := op.spec.HPDrainPerSec
		if rate <= 0 || !op.alive() {
			continue
		}
		op.hp = math.Max(0.0, op.hp-op.maxHP()*rate*dt)
		if traceOn {
			trace("DRAIN t=%.4f who=%s rate=%.6f hp=%.4f max=%.4f",
				t, op.spec.Name, rate, op.hp, op.maxHP())
		}
	}
}

// operatorsAttack 我方出手（`_operators_attack`，sim.py 2995）。
//
// 一个容易写错的细节：**没有目标时不重置攻击计时器**（原版 3026-3027 的
// `continue` 在 `attack_timer = 0` 之前）——重置的话，范围里一直没人的干员
// 会在敌人一进范围的那一帧立刻出手，比原版快半拍。
//
// 技能期间的三个数（倍率 / 连击数 / 末击倍率）都由 `Profile` 送来：
//
//   - `atk_scale` 乘在 `resolve_damage(scale=…)` 那一处（2026-09-18 项目裁定：
//     主循环**不**再自己乘一遍）；
//   - `hit_count` 是"一次出手打几下"，**每一击都各减一次防御**；
//   - `final_hit_scale` 只改最后一击的倍率。
func operatorsAttack(ops []*operator, enemies []*enemy, dt, t float64,
	spec *Spec, verdict *Verdict) error {
	return operatorsAttackMode(ops, enemies, dt, t, spec, verdict, false)
}
func operatorsAttackFrame(ops []*operator, enemies []*enemy, t float64, spec *Spec, verdict *Verdict) error {
	return operatorsAttackMode(ops, enemies, gameLogicDT, t, spec, verdict, true)
}
func operatorsAttackMode(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict, frameMode bool) error {
	aphris, err := aphrisPrepare(ops, enemies, t, verdict)
	if err != nil {
		return err
	}
	for _, op := range ops {
		op.actedThisFrame = false
		if op.spec.CharID == clemntID && op.skillActive {
			if r, ok := getOperatorState[clemntRuntime](op); ok && r.moving {
				continue
			}
		}
		if !op.alive() {
			continue
		}
		if op.imprisoned() || op.freezeTimer > 0 || op.dozeTimer > 0 || op.stunTimer > 0 {
			continue
		}
		//: 逻各斯技能二「提喻」：攻击**改为**锁定一个目标的周期性法术伤害，
		//: 所以平A 整段停摆（含出手计时器）。伤害那一支在 `logosTick` 里独立结算。
		//:
		//: ⚠ 只在这一档跳过。技能一/三的平A 照旧——它们的伤害来自正常的
		//: 出手（`atk`／`atk_scale` 已经进了面板），不是替换掉攻击。
		if op.spec.CharID == logosCharID && op.logosState != nil && op.skillActive &&
			op.logosState.Config.Slot == 2 {
			continue
		}
		if op.spec.CharID == skadi2ID {
			if _, ok := getOperatorState[bardS2](op); ok {
				continue
			}
		}
		if op.spec.CharID == iceGoalID {
			continue
		} // 无视野
		// 阵法术师特性（圣聆初雪）：未开启技能时不攻击
		if op.spec.CharID == sbell2CharID && op.sbell2Runtime != nil && !op.sbell2Runtime.CanNormalAttack(op.skillActive) {
			continue
		}
		// 赤刃明霄陈技能二「赤霄·绝影-驰」：技能期间由 TickS2 结算斩击，跳过普攻
		if op.spec.CharID == chen3CharID && op.chen3State != nil && op.skillActive && op.chen3State.Config.Slot == 2 {
			continue
		}
		// 望（char_2027_wang）技能三「天下劫」开启期间停止普通攻击
		if op.spec.CharID == wangCharID && op.wangState != nil && !op.wangState.Skill.canOrdinaryAttack() {
			continue
		}
		interval, err := op.intervalForEnemies(enemies)
		if err != nil {
			return err
		}
		if op.isSummon && interval <= 0 {
			continue
		}
		if op.skillActive && op.spec.CharID == sariaID {
			interval = sariaInterval(op, interval)
		}
		interval = victoriaRayInterval(op, interval)
		if frameMode && !op.skillActive {
			interval = timing.AttackInterval(interval)
		} else if op.skillActive {
			interval, err = quantizedSkillInterval(interval)
			if err != nil {
				return err
			}
		}
		if op.spec.CharID == snhuntCharID && snhuntReloading(op) {
			interval = snhuntReloadInterval
		}
		due := false
		if frameMode {
			op.attackTimer = op.attackClock.StepTime(op.attackTimer, 1)
			due = op.attackClock.TimeAtLeast(interval)
		} else {
			op.attackClock.Reset()
			op.attackTimer += dt
			due = op.attackTimer >= interval
		}
		var action attackAnimation
		var timed bool
		var swing *operatorSwing
		if frameMode && op.sim != nil && op.sim.animations != nil {
			action, timed = op.attackAnimationFor(interval)
			swing = op.resumeSwing()
			if swing != nil || timed && !op.hasSwung {
				due = true
			}
		}
		if aphris != nil && aphris.owner == op {
			due = aphris.due(t, due)
		}
		if !due {
			continue
		}
		if op.spec.CharID == oxiCharID && op.oxiRuntime != nil && op.skillActive && op.oxiRuntime.Config.Slot == 3 {
			op.attackTimer = 0
			continue
		}
		if op.spec.CharID == entelechiaCharID && op.skillActive && op.entelechiaRuntime != nil && op.entelechiaRuntime.Slot == 2 {
			op.attackTimer = 0
			continue
		}
		if op.spec.CharID == veenCharID && veenFullIdle(op, enemies, t) {
			continue
		}
		if op.spec.CharID == flwr2CharID && op.skillActive && flwr2HealAttack(op, ops, t, verdict) {
			continue
		}
		if ao, ok := operatorHandlerFor(op.spec.CharID).(AttackActionOverride); ok {
			if aphris != nil && op.sim != nil {
				if pen := aphris.penetration(op); pen > 0 {
					ao = aphrisAllyAttack{ao, pen}
				}
			}
			if ao.PerformAttack(op, ops, enemies, op.atk(), t, verdict) {
				op.attackTimer = 0
				op.attackClock.Reset()
				op.actedThisFrame = true
				continue
			}
		}
		targetPool := enemies
		if op.spec.CharID == chen3CharID && op.chen3State != nil && op.skillActive && op.chen3State.Config.Slot == 3 {
			ground := make([]*enemy, 0, len(enemies))
			for _, e := range enemies {
				if e != nil && !e.spec.IsFlying {
					ground = append(ground, e)
				}
			}
			targetPool = ground
		}
		limit := op.maxTarget()
		if aphris != nil && aphris.owner == op {
			limit = len(targetPool)
		}
		// PRTS「索敌的概念」：前摇锁住整组目标，死亡或离场不补新目标。
		var targets []*enemy
		if swing != nil {
			targets = swing.targets
		} else {
			targets = pickTargets(op, targetPool, limit, t)
		}
		//: ★ 行使指纹：逻各斯技能三「延异视阈」的「同时攻击 max_target 个目标」
		//: **真的在一次出手里命中 ≥2 个**。判据与「泡普卡同时攻击阻挡的所有
		//: 敌人」同形：不是"目标数配成 4 了"，而是这一击确实打到两个以上。
		if swing == nil && op.spec.CharID == logosCharID && op.logosState != nil && op.skillActive &&
			op.logosState.Config.Slot == 3 && len(targets) > 1 {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "logos_s3_multi", Who: op.spec.Name,
			})
		}
		// 提丰（char_2012_typhon）目标定制：S3 全图锁定追踪 与 S2 双箭选靶
		if swing == nil && op.spec.CharID == typhonCharID && op.typhonRuntime != nil && op.skillActive {
			if op.typhonRuntime.Config.Slot == 3 {
				locked := op.typhonRuntime.GetLockedEnemy(enemies)
				if locked == nil {
					locked = op.typhonRuntime.AcquireS3Lock(op, enemies)
				}
				if locked != nil {
					targets = []*enemy{locked}
				} else {
					targets = nil
				}
			} else if op.typhonRuntime.Config.Slot == 2 {
				if len(targets) == 1 {
					targets = []*enemy{targets[0], targets[0]}
				}
			}
		}
		// 国度（char_4246_dminon）技能三「无人之国度」：同时攻击“国度”上所有地面敌人
		if swing == nil && op.spec.CharID == dminonCharID && op.dminonRuntime != nil && op.skillActive && op.dminonRuntime.Config.Slot == 3 {
			targets = nil
			for _, e := range enemies {
				if e == nil || !e.alive() || e.spec.IsFlying || e.offMap || e.leaked {
					continue
				}
				if !enemySelectableByOperator(e, selAbility) {
					continue
				}
				ecell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if op.dminonRuntime.IsOnRealm(ecell) {
					targets = append(targets, e)
				}
			}
		}
		// ---- 医疗：平A 是**治疗**，不是伤害（原版 3994-4019）
		//
		// 判据两段：① 这个人是医疗（`op.heals`）；② 这一击**没被技能改成伤害**
		// ——技能自己写了攻击倍率就是改成伤害了（凯尔希·思衡托技2「攻击变为射出
		// 医疗单元」）。只写 `op.heals` 不看技能，会让她的技2 变成"边打边治"。
		//
		// ⚠ 这一段的判据必须在**选完伤害目标之后、判有没有目标之前**：医疗通常
		// 范围里没有敌人，而"没有伤害目标"在原版那里就等于"没得治"——
		// 把顺序写反会让医疗一次都不出手。
		scaleNow := op.atkScale()
		//: ---- 「平A 是不是治疗」：**两族互补**，不是一条的强弱 ----
		//:
		//:   · `spec.Heals`（医疗，特性「恢复友方单位生命」）：平A 恒为治疗；
		//:   · `spec.HealsOnSkill`（守护者，特性「技能可以治疗友方单位」）：
		//:     平A 恒为伤害，**技能开启期间**才改成治疗（斑点「次级治疗模式」，
		//:     黑板只有 `atk` 与 `base_attack_time`——那个 `atk` 抬的是**治疗量**）。
		//:
		//: ⚠ 下面那条 `scaleNow != 1.0 ⇒ 改成伤害` 的判据**只对医疗那一族成立**
		//: （凯尔希·思衡托技2「攻击变为射出医疗单元」）。把它也套到守护者身上会
		//: 正好反过来：斑点的技能本来就带 `atk`，于是「一开技能就改打人」，
		//: 一整场治不出一次——症状与「技能可以治疗友方单位没接」一模一样。
		skillHeals := op.spec.HealsOnSkill && op.skillActive
		if op.spec.CharID == shuCharID && op.shuState != nil && op.skillActive &&
			op.shuState.Config.Slot == 3 {
			// 黍技能三「离离枯荣」：攻击**同时**可治疗我方干员。她不是
			// 「平A 改成治疗」（`HealsOnSkill` 那种），所以这里要把它从纯治疗
			// 分支里排除，治疗那一半在伤害结算之后单独走。
			skillHeals = false
		}
		healsNow := op.spec.Heals || skillHeals
		turnedToDamage := op.spec.Heals && !skillHeals && math.Abs(scaleNow-1.0) > 1e-9
		deals := !healsNow || turnedToDamage
		var heals []*operator
		var extraHeal *operator
		if swing != nil {
			for _, l := range swing.heals {
				heals = append(heals, l.target)
			}
			extraHeal = swing.extra.target
		} else if !deals {
			targets = nil
			// 黍「嘉禾盈仓」：专注治疗范围内**至多两名**友方。其余守护者
			// （斑点那一族）仍然只治一名。
			healCount := max(1, op.spec.HealTargets)
			if op.spec.CharID == shuCharID && op.shuState != nil && op.skillActive &&
				op.shuState.Config.Slot == 2 {
				healCount = op.shuState.Config.S2MaxTarget
			}
			heals = pickHeals(op, ops, healCount)
			//: 天赋「附加治疗」（安赛尔，`talenteffects.go` 的 `attack@prob`）：
			//: 有 p 的几率**额外**再治一名友方。**精确事件**：抽一次签，抽中了才
			//: 多治一名、且治整份治疗量；没抽中这一击就只有一名。
			//:
			//: ⚠ 第二名**必须在这一刻就挑出来**：治疗第一个人的循环跑完之后，
			//: 那个人的血已经涨上去了，可能满血而被 `pickHeals` 排除——池子变了，
			//: 挑到的会是另一个人。写成「先治再挑」的症状是「额外治疗永远治在一个
			//: 更健康的人身上」，判决上只表现为治疗量偏低，查起来要命。
			//:
			//: ⚠ 抽签位置也在这一刻（挑人之前）：它决定的是"这一击有没有第二名"，
			//: 而不是"挑到谁之后再说"。放到后面会让同一份规格的序列随候选池变化。
			if op.spec.TalentExtraHealProb > 0 &&
				op.probChance(op.spec.TalentExtraHealProb, "talent_extra_heal", t, verdict) {
				if two := pickHeals(op, ops, 2); len(two) >= 2 {
					extraHeal = two[1]
				}
			}
		}
		if traceOn {
			//: ⚠ 这一行**必须是自描述的 `key=value`**：它是"这次出手计时到了，
			//: 我选到了谁"的**唯一**记录，而"某位干员一次都没出力"只有它看得见。
			//: 第一版写成 `OPATK  8.0333 怒潮凛冬 …`（前两个字段没有键名），
			//: 结果 `trace_kv` 一行都解析不出来——探针报"0 笔"，
			//: 与"她真的没出手"**长得一模一样**。列表用 `|` 连接，
			//: 空格会破坏 `key=value` 的切分。
			trace("OPATK t=%.4f op=%s skill=%v interval=%.4f timer=%.4f "+
				"block=%s pick=%s inrange=%s heals=%s",
				t, op.spec.Name, op.skillActive, interval, op.attackTimer,
				strings.Join(names(op.blocking), "|"),
				strings.Join(names(targets), "|"),
				strings.Join(names(inRangeOf(op, enemies)), "|"),
				strings.Join(namesOp(heals), "|"))
		}
		if len(targets) == 0 && len(heals) == 0 && extraHeal == nil && !entelechiaHasAliveCandles(op) {
			// 黍技能三「离离枯荣」：PRTS 备注「无攻击目标时普通攻击可直接
			// 进行治疗」。旧实现在这里直接 continue，等于没有目标就不出手。
			if op.spec.CharID == shuCharID && op.shuState != nil && op.skillActive &&
				op.shuState.Config.Slot == 3 {
				healPower := op.atk()
				cells := op.targetRange()
				healed := false
				for _, ally := range ops {
					if !ally.alive() {
						continue
					}
					if !inCells(cells, cellOf(ally.cell)) {
						continue
					}
					op.shuState.markS3Healed(cellOf(ally.cell))
					if ally.healFromCharacter(op, healPower, verdict) > 0 {
						healed = true
					}
				}
				if healed {
					op.attackTimer = 0
					op.attackClock.Reset()
					op.actedThisFrame = true
					spOnAttack(op)
				}
			}
			if op.spec.CharID == "char_4182_oblvns" && (op.sakikoStore != nil || op.sakikoState != nil) {
				op.attackTimer = 0
				op.attackClock.Reset()
				if sakikoShouldInterceptAttack(op) {
					sakikoExecuteNoTargetAttack(op, t, verdict)
				} else if op.sakikoStore != nil {
					positive := (len(op.sakikoStore.notes)%2 == 0)
					power := op.atk()
					origin := [2]float64{float64(op.cell[0]), float64(op.cell[1])}
					binding, err := op.sakikoStore.launchSine(t, origin, [2]float64{1, 0}, positive, power, scaleNow)
					if err == nil {
						op.setSakikoSineBinding(binding.id, binding)
						op.initSakikoNoteMotion(binding.id, false, origin, [2]float64{origin[0] + 1, origin[1]}, positive)
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "sakiko_note_launch", Who: op.spec.Name,
						})
					}
					spOnAttack(op)
				}
			}
			continue
		}
		firstHit, endHit := 0, 0
		split, more := false, false
		if timed && swing == nil && (len(targets) > 0 || len(heals) > 0) && action.Healing == !deals {
			swing = op.beginSwing(action, interval, targets, heals, extraHeal)
		}
		if swing != nil {
			firstHit, endHit = swing.advance(op.sim.Frame())
			if firstHit == endHit {
				continue
			}
			split = len(swing.events) > 1
			more = endHit < len(swing.events)
			// Keep elapsed cooldown if all remaining targets die between hits.
			op.attackTimer = float64(swing.last-swing.start) / gameLogicFPS
			op.attackClock.Reset()
			if !more {
				op.swing = nil
			}
		} else {
			op.attackTimer = 0
			op.attackClock.Reset()
		}
		op.hasSwung = true
		op.actedThisFrame = true
		// 丰川祥子（char_4182_oblvns）：无模组/Mod 1 基础音符、S2 音色与 S3 双音色齐射
		if sakikoShouldInterceptAttack(op) {
			sakikoExecuteAttack(op, targets, enemies, t, verdict)
			continue
		}
		// 维什戴尔（char_1035_wisdel）：投掷手余震、残影爆破、S1/S2 过载与 S3 弹药消耗
		if op.spec.CharID == wisdelCharID && op.wisdelState != nil {
			wisdelExecuteAttack(op, targets, enemies, t, verdict)
			continue
		}
		// 阿斯卡纶技能一「追袭」：每次出手前若有充能则消耗一层，本次攻击倍率改为 atk_scale 且连续攻击两次。
		if op.spec.CharID == asclnCharID && op.asclnRuntime != nil && op.asclnRuntime.Config != nil && op.asclnRuntime.Config.Slot == 1 {
			op.asclnRuntime.TryConsumeS1Attack(op, t, verdict)
			scaleNow = op.atkScale()
		}
		// 隐德来希技能一「玫影觅迹」：技力满时本次攻击倍率改为 atk_scale 且连续攻击两次。
		if op.spec.CharID == entelechiaCharID && op.entelechiaRuntime != nil && op.entelechiaRuntime.Slot == 1 {
			op.entelechiaRuntime.TryConsumeS1Attack(op, t, verdict)
			scaleNow = op.atkScale()
		}
		// 塔露拉技能一「照霎白夜」：技力满时消费技力，对主目标所在地块上的所有地面敌人造成 atk_scale 法伤并施加恐惧。
		if op.spec.CharID == oxiCharID && op.oxiRuntime != nil && op.oxiRuntime.Config != nil && op.oxiRuntime.Config.Slot == 1 {
			op.oxiRuntime.TryConsumeS1Attack(op, t, verdict)
			if (op.oxiRuntime.S1EmpoweredSwing || op.skillActive) && len(targets) > 0 {
				scaleNow = op.atkScale()
				tx, ty := targets[0].cell()
				tCell := [2]int{tx, ty}
				tileTargets := make([]*enemy, 0, len(targets))
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
						continue
					}
					ex, ey := e.cell()
					if ex == tCell[0] && ey == tCell[1] {
						tileTargets = append(tileTargets, e)
					}
				}
				if len(tileTargets) > 0 {
					targets = tileTargets
				}
			}
		}
		// 黍技能一「化被草木」：下一次攻击为周围血量不足一半的一名友方
		// 恢复攻击力 × heal_scale 的生命，消耗一层充能。
		if op.spec.CharID == shuCharID && op.shuState != nil {
			applyShuS1Heal(op, ops, verdict)
		}
		scale := scaleNow
		hits := op.hitCount()
		//: ★ 行使指纹两族（建模族清点用）：**公式层**（这一击真的走了倍率解析）
		//: 与**普攻连击**（`hits > 1` 才算这一族在场上；等于 1 是普通一击，
		//: 打出来只会让计数变成「这场出手了几次」，与这一族无关）。
		if traceOn {
			trace("ATKSCALE t=%.4f op=%s v=%.6f", t, op.spec.Name, scaleNow)
			if hits > 1 {
				trace("COMBO t=%.4f op=%s hits=%d", t, op.spec.Name, hits)
			}
		}
		finalScale, hasFinal := op.finalHitScale()
		// 普攻连击（焰狐龙梓兰的**隐藏天赋**）：普通攻击为三连击、每击 100%，
		// **计算防御/法抗之后**再 ×33.3%（原版 `sim.py:4049-4062` + 4135）。
		//
		// 「是不是普攻」的判据与上面 `deals` 同一套写法：**看技能有没有改写这一击
		// 的攻击倍率**，不看技能开没开——她的技2 是 +buff 型、技1 是改攻击型，
		// 两者在这一点上不同。`scaleNow` 就是 `effects.atk_scale`。
		//
		// ⚠ 三连击是**覆盖** `hits` 与 `scale`，不是相加：技能自己写了
		// `hit_count`（她的技2 是 13 笔）时那条判据已经把它排除在外了。
		comboDmgScale := 1.0
		if op.spec.ComboHits > 1 && math.Abs(scaleNow-1.0) < 1e-9 {
			hits = op.spec.ComboHits
			scale = op.spec.ComboHitScale
			comboDmgScale = op.spec.ComboDamageScale
		}
		// 提丰技能三「永恒狩猎」：每发弹药发射 S3MaxHitNum 次打击，每击造成 S3AtkScale 物理伤害
		if op.spec.CharID == typhonCharID && op.typhonRuntime != nil && op.skillActive && op.typhonRuntime.Config.Slot == 3 {
			hits = op.typhonRuntime.Config.S3MaxHitNum
			if hits <= 0 {
				hits = 5
			}
			scale = op.typhonRuntime.Config.S3AtkScale
			if scale <= 0 {
				scale = 1.0
			}
		}
		//: ★ 行使指纹：特性「同时攻击阻挡的所有敌人」（泡普卡）**真的打到两个以上**。
		//: 判在 `deals`（这一击是伤害还是治疗）之外、也判在目标定下来之后——
		//: 「她挡住了三个」不是这条机制的见证，**一次出手命中 ≥2 个**才是。
		if traceOn && op.spec.AttacksAllBlocked && len(targets) > 1 {
			trace("TRAITMULTI t=%.4f op=%s blocked=%d picked=%d",
				t, op.spec.Name, len(op.blocking), len(targets))
		}
		var power float64
		if split && firstHit > 0 {
			power = swing.power
		} else {
			power = op.atk()
			//: ---- 天赋「要害瞄准·初级」（`talenteffects.go` 的 `atk_scale` ＋ `prob`）----
			//:
			//: ---- 天赋「要害瞄准·初级」：**逐次抽签**（V-2 裁定后） ----
			//:
			//: 正文：「攻击时，N% 几率当次攻击的攻击力提升至 M%」。这是**离散事件**：
			//: 每一击独立抽一次签，命中则把这一击的攻击力乘 `M`、没命中就原样——
			//: 不是把 `1 + p·(M − 1)` 折进面板。折期望会让"这一击到底加没加成"
			//: 永远无法回答，而它同时是**阈值判断的输入**（伤害与后续归属）。
			//:
			//: 多条天赋各给一条时**各自独立抽签**、命中者相乘：这正是期望公式
			//: `Π(1 + p_i(s_i − 1))` 的精确对应物（分布相同、时刻不同）。
			//:
			//: ⚠ 乘在 `power` 上（与「强击瓶专家」同一处），所以它**先于**防御/法抗生效
			//: ——正文说的是"当次攻击的攻击力"，不是"最终伤害"。
			//:
			//: ⚠ `TalentProcFactor`（期望倍率）**不再参与战斗**：它留给证据链与
			//: `mechanism_gaps` 的自校验（"原始事件来源是否齐"）。只有拿不到原始
			//: 概率/倍率对（手工规格）时才回落到它——那种规格本来就会被闸门拦住。
			if !(op.spec.CharID == logosCharID && op.logosState != nil) {
				if n := len(op.spec.TalentProcProbabilities); n > 0 &&
					n == len(op.spec.TalentProcScales) {
					for i, p := range op.spec.TalentProcProbabilities {
						if !op.probChance(p, "talent_proc", t, verdict) {
							continue
						}
						scale := op.spec.TalentProcScales[i]
						power *= scale
						if traceOn {
							trace("TALPROC t=%.4f op=%s p=%.6f scale=%.6f power=%.4f",
								t, op.spec.Name, p, scale, power)
						}
						if verdict != nil {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "talent_proc", Who: op.spec.Name,
							})
						}
					}
				} else if op.spec.TalentProcFactor != 0 && op.spec.TalentProcFactor != 1.0 {
					//: 回落分支：没有原始概率/倍率对，只能按期望倍率乘。
					//: 这类规格在 `mechanism_gaps` 里会被报成 `talent_proc_factor`
					//: （"仅有期望倍率，缺少原始精确事件来源"）⇒ 整场拒跑，走不到这里。
					if traceOn {
						trace("TALPROC-EXPECTED t=%.4f op=%s factor=%.6f power=%.4f",
							t, op.spec.Name, op.spec.TalentProcFactor, power)
					}
					power *= op.spec.TalentProcFactor
				}
			}
			// 天赋「强击瓶专家」：接下来 N **轮**攻击的攻击力倍率提升。备注写明
			// "于弹道脱手前对当次连击的所有弹道生效" ⇒ 乘在这一轮的全部箭矢上，
			// 整轮只扣一层（原版 `sim.py:4088-4101`）。
			//
			// ⚠ 原版的 `rounds` 会因"技2 三轮齐射 ＋ 落地点射""技1 刚连射"而大于 1；
			// 那三样（`volley_arrows` / `landing_scale` / `charge_arrows`）**还没进
			// Go 的 `Profile`**。所以这里只兑现 `rounds = 1` 这一种，闸门负责把
			// 剩下的挡在门外——两边都不许猜。
			if op.powerAttackLeft > 0 {
				//: ★ 行使指纹：只有在**剩余层数 > 0 且这一轮真的要乘**时才打。
				if traceOn {
					trace("POWERATK t=%.4f op=%s left=%.0f", t, op.spec.Name, op.powerAttackLeft)
				}
				power *= op.spec.PowerAttackScale
				op.powerAttackLeft = math.Max(0, op.powerAttackLeft-1)
			}
			if split {
				swing.power = power
			}
		}
		dmgType := op.damageType()
		if !deals {
			// 治疗量 = 当前攻击力 × 治疗倍率（医疗干员平A 的倍率是 1）。
			// `heal` 自己夹在生命上限，返回**实际回复量**。
			for _, ally := range heals {
				got := ally.healFromCharacter(op, power, verdict)
				if traceOn && got > 0 {
					trace("%8.4f %s 治疗 %s +%.0f（%.0f/%.0f）",
						t, op.spec.Name, ally.spec.Name, got, ally.hp, ally.spec.MaxHP)
				}
			}
			//: 额外那一名：**精确事件**（V-2 裁定后）。抽中了就按**整份治疗量**
			//: 治一名（不是 `p × 治疗量`），没抽中就没有这一笔。
			if extraHeal != nil {
				amount := power
				got := extraHeal.healFromCharacter(op, amount, verdict)
				if traceOn {
					trace("TALXHEAL t=%.4f op=%s target=%s prob=%.6f amount=%.4f got=%.4f",
						t, op.spec.Name, extraHeal.spec.Name,
						op.spec.TalentExtraHealProb, amount, got)
				}
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "talent_extra_heal",
						Who: op.spec.Name + " → " + extraHeal.spec.Name,
					})
				}
			}
			// 出手回报照算（原版把这一句放在出手之后、与打伤害同路）。
			spOnAttack(op)
			continue
		}
		entelechiaHits := 0
		if op.spec.CharID == f12yinID {
			power = f12yinAttack(op, targets, power, t, verdict)
		}
		for _, target := range targets {
			//: ---- 特性「可以进行远程攻击，但攻击力降低至 v」（领主那一族，月见夜）----
			//:
			//: ★ 判据**不是格子几何**——项目记录 2026-09-25 裁定：「只要被攻击的敌人在攻击
			//: 范围内**并且未被月见夜阻挡**，这个时候对这名敌人的攻击就是远程攻击；
			//: 如果是被阻挡的敌人那么无论是前后左右都算近战攻击」。
			//: ⇒ 现读 `target.blockedBy != op`。写成按格距/按前后排判都会与这条不符。
			//:
			//: ⚠ 逐**目标**算，不是每次出手算一次：同一次出手可能打到"被挡的那个"
			//: 与"没被挡的那个"，两个倍率不同。写在出手那一层会让其中一个用错倍率。
			atkBase := power
			rangedScale := op.rangedScaleFor(target)
			if op.spec.CharID == svrashID {
				rangedScale = svrashScale(op, target, rangedScale)
			}
			if op.spec.CharID == thornsID {
				rangedScale = thornsSwingScale(op, t, rangedScale)
			}
			if target.blockedBy != op && op.skillActive && op.spec.RangedAtkScale > 0 && op.spec.RangedAtkScale != 1 && validSkillRangedExemption(op.spec.CharID, op.spec.SkillRangedExemption) {
				verdict.SkillRangedExemptions++
				if traceOn {
					trace("MODRANGED t=%.4f op=%s target=%s module=%s level=%d", t, op.spec.Name, target.spec.Name, op.spec.SkillRangedExemption.ModuleID, op.spec.SkillRangedExemption.ModuleLevel)
				}
			}
			if rangedScale != 1 {
				atkBase = power * rangedScale
				if traceOn {
					trace("TRAITRANGED t=%.4f op=%s target=%s scale=%.4f atk=%.3f→%.3f",
						t, op.spec.Name, target.spec.Name, rangedScale,
						power, atkBase)
				}
			}
			// 提丰（char_2012_typhon）特性追加：模组 X 对重量 >= min_weight 敌人攻击力提升
			if op.spec.CharID == typhonCharID && op.typhonRuntime != nil {
				atkBase *= op.typhonRuntime.CheckModX(target)
			}
			targetHits := hits
			if aphris != nil && aphris.owner == op && aphris.active(3) && aphris.redirected(target) {
				targetHits += aphris.cfg.maxExtras
			}
			if split {
				hits = op.timedHits()
				targetHits = endHit
			}
			for i := firstHit; i < targetHits; i++ {
				if !target.alive() {
					break
				}
				hitAtkBase := atkBase
				// 提丰第二天赋「重如沼泥」：技能期间对每个敌人首次（模组 Y2/3 为前两次）造成伤害时增伤并停顿
				if op.spec.CharID == typhonCharID && op.typhonRuntime != nil {
					t2Scale, applySluggish := op.typhonRuntime.CheckT2(target, op.skillActive)
					hitAtkBase *= t2Scale
					if applySluggish {
						target.sluggishTimer = math.Max(target.sluggishTimer, op.typhonRuntime.Config.T2Sluggish)
						op.typhonRuntime.TotalT2SluggishApplied++
					}
				}
				hitScale := scale
				if aphris != nil && i >= hits {
					hitScale = aphris.cfg.extraScale
				}
				if hasFinal && i == hits-1 {
					hitScale = finalScale
				}
				// 闪避走 `target.dodgeVs`：这一路（我方打敌方）原版读的是**敌人**
				// 的 `dodge_phys + talent_dodge_phys`（`sim.py:3921`）。那个值恒为 0
				// （原因写在 `enemy.dodgeVs` 上），所以这里不是"先不管"，
				// 而是"与原版同值、并且有名字"。
				if op.spec.CharID == "char_4182_oblvns" && op.sakikoStore != nil {
					if id, err := op.sakikoStore.launch(t, target.index, hitAtkBase, hitScale); err == nil {
						op.setSakikoSineBinding(id, nil)
						op.initSakikoNoteMotion(id, true, [2]float64{float64(op.cell[0]), float64(op.cell[1])}, target.position, false)
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "sakiko_note_launch", Who: op.spec.Name,
						})
					}
				}
				targetDEF := target.def()
				if op.spec.CharID == typhonCharID && op.typhonRuntime != nil {
					targetDEF = op.typhonRuntime.EffectiveDEF(target)
				}
				targetRES := target.res()
				if aphris != nil && targetRES > 0 {
					if pen := aphris.penetration(op); pen > 0 {
						targetRES = math.Max(0, targetRES-pen)
					}
				}
				if op.spec.CharID == surtrID {
					targetRES, hitScale = surtrAttackParams(op, targetRES, hitScale, len(targets))
				}
				if op.spec.CharID == sbell2CharID && op.sbell2Runtime != nil && op.skillActive && op.sbell2Runtime.Config.Slot == 3 {
					targetRES = math.Max(0.0, targetRES-op.sbell2Runtime.Config.S3MagicResistPenetrateFixed)
				}
				effectiveDodge := target.dodgeVs(dmgType)
				// 国度（char_4246_dminon）技能二「受戮」：使“国度”上的敌人无法闪避物法攻击
				for _, opFinder := range ops {
					if opFinder != nil && opFinder.spec.CharID == dminonCharID && opFinder.dminonRuntime != nil && opFinder.alive() {
						tcell := [2]int{int(math.RoundToEven(target.position[0])), int(math.RoundToEven(target.position[1]))}
						if opFinder.dminonRuntime.IsEnemyUndodgeable(tcell) {
							effectiveDodge = 0
						}
						break
					}
				}
				var dmg float64
				usedType := dmgType
				if op.spec.CharID == chen3CharID && op.chen3State != nil && op.chen3State.Config.Talent1Weak {
					dmg, usedType = chen3ResolveWeaknessDamage(hitAtkBase, hitScale, comboDmgScale, target, targetDEF, targetRES, target.dodgeVs("PHYSICAL"), target.dodgeVs("MAGIC"))
				} else {
					dmg = resolveDamage(hitAtkBase, dmgType, hitScale,
						targetDEF, targetRES, effectiveDodge)
					// 连击的 `ComboDamageScale` **乘在这里**：原版是
					// `self._damage_enemy(target, dmg.final * combo_dmg_scale, ...)`
					// （`sim.py:4135`），也就是**算完防御/法抗之后**再整笔缩放。
					// 乘进 `hitScale`（结算之前）会得到完全不同的数——那是法抗/
					// 防御也一起被缩放，症状是"伤害偏低且随目标防御变化"。
					dmg *= comboDmgScale
					// 提丰模组 Y：远距离伤害加成（最高 12%）
					if op.spec.CharID == typhonCharID && op.typhonRuntime != nil {
						dmg *= op.typhonRuntime.CheckModY([2]float64{float64(op.cell[0]), float64(op.cell[1])}, target.position)
					}
					// 乌尔比安模组Y：对被阻挡的敌人造成的伤害提升至 damage_scale (1.1) 倍
					if op.spec.CharID == ulpiaCharID && op.ulpiaState != nil {
						dmg *= op.ulpiaDamageScale(target)
					}
					// 塔露拉（char_4247_oxi）：第一天赋法术增伤
					if op.spec.CharID == oxiCharID && op.oxiRuntime != nil {
						dmg *= op.oxiRuntime.GetArcaneDamageMultiplier()
					}
					// 圣聆初雪（char_1046_sbell2）：模组 Y 范围内敌人越多伤害越高
					if op.spec.CharID == sbell2CharID && op.sbell2Runtime != nil {
						dmg *= op.sbell2Runtime.DamageMultiplier(len(targets))
					}
					//: 逻各斯天赋二「剜魂具辞」的另一半：「受到的法术伤害提高 N 点」。
					//: 它是**平坦值**，加在防御/法抗结算**之后**（正文说的是"受到的
					//: 法术伤害"，不是"法术攻击力"）。加在结算之前会顺带被法抗削一遍，
					//: 症状是"对高法抗目标这条天赋几乎不生效"。
					if dmgType == "MAGIC" {
						dmg += target.logosMagicFlat()
						dmg = applyEnemyMagicFragile(target, dmgType, dmg)
					}
				}
				if tm, ok := operatorHandlerFor(op.spec.CharID).(TargetDamageModifier); ok {
					dmg = tm.ModifyDamageToTarget(op, target, usedType, dmg, len(targets))
				}
				_ = usedType
				targetInvincible := target.invincible || (target.sim != nil && target.sim.time != nil && *target.sim.time < target.invincibleUntil)
				if op.spec.CharID == "char_4010_etlchi" && !targetInvincible && dmg > 0 {
					entelechiaStealBeforeDamage(op, target, t)
				}
				if op.spec.CharID == svrashID {
					svrashArts(op, target, hitAtkBase*hitScale, targetRES)
				}
				dealt := target.takeTyped(dmg, usedType, op, false)
				//: 逻各斯天赋二：**打中**之后把减益挂上去（作用于之后的伤害）。
				//: 时点口径见 `logos_runtime.go::logosTalent2OnHit`；`dealt > 0`
				//: 才挂——0 伤害是"没打中"（免疫/无敌窗口），不该吃到减益。
				if dealt > 0 {
					if h, ok := operatorHandlerFor(op.spec.CharID).(HitEnemyHook); ok {
						h.OnHitEnemy(op, target, dealt, t, enemies, verdict)
					}
					if op.spec.CharID == "char_4010_etlchi" {
						entelechiaHits++
						entelechiaApplyDOT(op, target, t)
					}
				}
				if traceOn {
					trace("        打 %s 攻=%.1f 类型=%s 倍率=%.3f 防=%.1f 抗=%.1f 伤害=%.3f 实扣=%.3f 剩=%.3f",
						target.spec.Name, atkBase, dmgType, hitScale, target.def(),
						target.res(), dmg, dealt, target.hp)
				}
				if dealt <= 0 {
					continue
				}
				// 打向敌人的伤害在这里累计（原版 `_damage_enemy` 里的
				// `result.damage_dealt += dealt`）；**不是**干员承受的伤害——
				// 两者名字都叫 damage，混起来会让对拍看起来"完全对不上"。
				verdict.DamageDealt += dealt
				if !target.alive() && !target.pendingReborn() {
					target.deathTime = t
					verdict.Events = append(verdict.Events,
						Event{T: t, Kind: "kill", Who: target.spec.Name})
				}
			}
			if more {
				continue
			}
			//: 逻各斯第一天赋「语汇演化」：**每普通出手抽一次签**（V-2 裁定后走
			//: 精确抽样，不折期望）。位置在主目标循环**之后**：判据是"这一击确实发生了"
			//: （`targets` 非空且走到这里），而不是"站在范围里就算一次"。
			//:
			//: ⚠ 只用 `power`（本击的攻击力）——天赋正文说的是"相当于攻击力 N%"，
			//: 所以技能 `atk` 加成自然进得来，倍率与连击**不重复乘**（那是主目标
			//: 那一击的 `hitScale`，不是这一笔的）。
			if op.spec.CharID == logosCharID && op.logosState != nil {
				logosTalent1OnAttack(op, enemies, power, t, verdict)
			}
			// 特性溅射：**每个主目标各一次**（原版把调用写在主目标循环里、
			// 连击循环外面）。不判主目标死活。
			if op.spec.SplashRadius > 0 {
				traitSplash(op, spec, enemies, target, power, t, verdict)
			}
			//: 特性「攻击附带停顿」（梓兰 凝滞师）：**每个主目标各一次**，与溅射同一处。
			//:
			//: ★ 减速比例是全局常数 80%（`sluggishSlowPct`，项目记录 2026-09-25 裁定），
			//: 规格里送来的只有**秒数**。取 max 续期，与全仓的时限状态一致。
			//:
			//: ⚠ 位置在主目标循环里、**连击循环外**：一次出手只挂一次，不是每一击
			//: 挂一次。写成每一击会让三连击的干员把停顿续到三倍时长（本仓记过
			//: 「时限状态写成 `=` 还是 `max`」是两件不同的事）。
			if op.spec.SlowOnHitSec > 0 {
				target.sluggishTimer = math.Max(target.sluggishTimer, op.spec.SlowOnHitSec)
				if traceOn {
					trace("TRAITSLOW t=%.4f op=%s target=%s sec=%.4f slow=%.2f timer=%.4f",
						t, op.spec.Name, target.spec.Name, op.spec.SlowOnHitSec,
						sluggishSlowPct, target.sluggishTimer)
				}
			}
			if op.skillActive && op.spec.Skill != nil && op.spec.Skill.Displacement != nil {
				MechDispOnHitEnemy(op, op.spec.Skill.Displacement, "", target, t, verdict)
			}
		}
		if more {
			continue
		}
		if op.spec.CharID == asclnCharID && op.asclnRuntime != nil {
			op.asclnRuntime.S1EmpoweredSwing = false
		}
		if op.spec.CharID == oxiCharID && op.oxiRuntime != nil {
			if len(targets) > 0 {
				op.oxiRuntime.OnAttack(targets[0], t)
			}
			op.oxiRuntime.S1EmpoweredSwing = false
		}
		// 隐德来希技能三「灵与欲的惜别」：挥镰同步攻击所有存活心烛
		if op.spec.CharID == entelechiaCharID && op.skillActive && op.entelechiaRuntime != nil && op.entelechiaRuntime.Slot == 3 {
			entelechiaHits += entelechiaAttackS3Candles(op, power, scale, t, verdict)
		}
		// 收割者特性（隐德来希）：每击中一名敌人回复 50 点生命值，上限为自身阻挡数
		if op.spec.CharID == "char_4010_etlchi" && entelechiaHits > 0 {
			entelechiaApplyReaperTraitHeal(op, entelechiaHits)
		}
		// 黍技能三「离离枯荣」：攻击**同时**治疗范围内的我方干员。
		// 治疗量 = 攻击力（与守护者「治疗量相当于攻击力」同一口径）。
		// 口径登记：正文写「攻击同时可治疗我方干员」，没写人数上限，按范围内
		// 全体存活友方建模；该口径记在 `ShuRuntimeConfig.Unresolved`（无依据、
		// 按现实现保留，不报 Gap）。
		if op.spec.CharID == shuCharID && op.shuState != nil && op.skillActive &&
			op.shuState.Config.Slot == 3 {
			cells := op.targetRange()
			for _, ally := range ops {
				if !ally.alive() {
					continue
				}
				if !inCells(cells, cellOf(ally.cell)) {
					continue
				}
				// PRTS 备注的补播种规则：被黍作为主目标治疗过（或被其治疗
				// 目标周围四格覆盖）的地块，也可检查并施加播种标记。
				op.shuState.markS3Healed(cellOf(ally.cell))
				ally.healFromCharacter(op, power, verdict)
			}
		}
		// 出手回报：攻击回复的技力与弹药消耗（原版 3187-3205，在整次出手之后）
		entelechiaS1Swing := op.spec.CharID == entelechiaCharID && op.entelechiaRuntime != nil && op.entelechiaRuntime.S1EmpoweredSwing
		if entelechiaS1Swing {
			op.entelechiaRuntime.S1EmpoweredSwing = false
		} else {
			catap2SPOnAttack(op)
		}
		if op.spec.CharID == f12yinID && op.skillActive {
			f12yinFinish(op, targets)
		}
		if op.spec.CharID == svrashID && op.skillActive {
			svrashFinishStrike(op)
		}
		if op.spec.CharID == surtrID && op.skillActive {
			surtrFinishStrike(op, targets)
		}
		if op.blockCamo != nil {
			op.blockCamo.OnAttack(op)
		}
		if op.skillActive && op.ammoLeft > 0 &&
			((op.spec.Skill != nil && op.spec.Skill.Ammo > 0) ||
				(op.spec.CharID == typhonCharID && op.typhonRuntime != nil && op.typhonRuntime.Config.Slot == 3)) {
			op.ammoLeft--
			if aphris != nil && aphris.owner == op && op.ammoLeft == 0 {
				deactivate(op)
			}
			if op.typhonRuntime != nil && op.typhonRuntime.Config.Slot == 3 {
				op.typhonRuntime.S3RemainingAmmo = op.ammoLeft
			}
		}
		if op.skillActive && op.spec.CharID == mcnistCharID && op.mcnistRuntime != nil && op.mcnistRuntime.Config.Slot == 1 {
			op.mcnistRuntime.TotalClusterAttacks++
			if op.mcnistRuntime.AmmoRemaining > 0 {
				op.mcnistRuntime.AmmoRemaining--
				if op.mcnistRuntime.AmmoRemaining <= 0 {
					deactivate(op)
				}
			} else if op.spec.Skill != nil && op.spec.Skill.Ammo > 0 && op.ammoLeft <= 0 {
				deactivate(op)
			}
		}
	}
	return nil
}

// splashTiles 以 `center` 为心、`radius` 为半径的圆**盖到的地块**——**重叠判定**
// （原版 `battle/traits.py:splash_tiles`）。
//
// 地块 `(x, y)` 是以整数点为心、边长 1 的正方形；"被盖到"判的是圆心到这张
// 正方形的**最近点**距离 ≤ 半径，最近点距离按分量算（`max(|d| - 0.5, 0)` 再取
// 欧氏范数）。所以半径 1.0 时斜邻格也在内（近角距 ≈ 0.707）——**这是 3×3 九格，
// 不是十字五格**；半径 ≤ 0.707 时斜邻才掉出去。
//
// ⚠ 圆心是**连续坐标**，不是格心：圆心在格内挪半格，斜邻格的取舍就会变。
func splashTiles(center [2]float64, radius float64) [][2]int {
	if radius < 0 {
		return nil
	}
	x, y := center[0], center[1]
	baseX, baseY := int(math.Floor(x)), int(math.Floor(y))
	reach := int(math.Ceil(radius + 0.5))
	var out [][2]int
	for dx := -reach; dx <= reach; dx++ {
		for dy := -reach; dy <= reach; dy++ {
			tx, ty := baseX+dx, baseY+dy
			gx := math.Max(math.Abs(x-float64(tx))-0.5, 0)
			gy := math.Max(math.Abs(y-float64(ty))-0.5, 0)
			if num.Hypot(gx, gy) <= radius+1e-9 {
				out = append(out, [2]int{tx, ty})
			}
		}
	}
	return out
}

// crossCells 是「周围 4 格 + 本格」——**格子判定**（原版 `cross_cells`，范围码 `x-5`）。
// 高台那一半用它，与上面的半径圆不是同一套几何，不能互相顶替。
func crossCells(cell [2]int) [5][2]int {
	x, y := cell[0], cell[1]
	return [5][2]int{{x, y}, {x + 1, y}, {x - 1, y}, {x, y + 1}, {x, y - 1}}
}

// traitSplash 是职业特性溅射 + 天赋「汹涌怒火」的高台那一半
// （原版 `BattleSimulator._trait_splash`，sim.py 2931）。
//
// 三条口径：
//  1. 主目标**自己不吃这一份**（正文写的是"目标**周围的其他**敌人"），
//     天赋的增伤也只乘溅射、不乘主目标；
//  2. 高台溅射是**另一套几何**：被溅射到的每个高台，对「它自己周围四格 + 本格」
//     里的**地面**敌人再打一次（`crossCells`）；
//  3. `HighlandCells` 由 Python 随规格送来（Go 没有地图）——不在表里就当没有高台。
//
// ⚠ 已知未接：高台溅射附带的【停顿】（`highland_splash_sluggish`）与
// 「每次高台触发回 N 点技力」（`sp_per_highland`）。两者都在闸门里挡着，
// 不会静默少算。
func traitSplash(op *operator, spec *Spec, enemies []*enemy, target *enemy,
	power, t float64, verdict *Verdict) {
	cells := splashTiles(target.position, op.spec.SplashRadius)
	if len(cells) == 0 {
		return
	}
	if traceOn {
		hi := 0
		hm := map[[2]int]bool{}
		for _, c := range spec.HighlandCells {
			hm[[2]int{c[0], c[1]}] = true
		}
		for _, c := range cells {
			if hm[c] {
				hi++
			}
		}
		// 场上敌人清单也一起打：溅射的受害者是按"格"挑的，两边算出的覆盖面
		// 一模一样却少打中一次时，唯一还没比过的就是**那一刻谁站在哪一格**。
		parts := make([]string, 0, len(enemies))
		for _, e := range enemies {
			if e.hp <= 0 || e.leaked {
				continue
			}
			cx, cy := e.cell()
			parts = append(parts, fmt.Sprintf("%s@%.4f,%.4f#%d,%d/hp%.1f",
				e.spec.Name, e.position[0], e.position[1], cx, cy, e.hp))
		}
		trace("SPLASH-CENTER t=%.4f op=%s target=%s pos=%.4f,%.4f cells=%d highland=%d enemies=%s",
			t, op.spec.Name, target.spec.Name, target.position[0],
			target.position[1], len(cells), hi, strings.Join(parts, "|"))
	}
	scale := op.spec.SplashScale * op.spec.SplashDamageScale
	for _, e := range enemies {
		if e == target || e.hp <= 0 || e.leaked {
			continue
		}
		cx, cy := e.cell()
		if !hasCell(cells, cx, cy) {
			continue
		}
		splashHit(op, e, power, scale, t, verdict, "radius", target)
	}
	if op.spec.HighlandSplashScale <= 0 {
		return
	}
	highland := map[[2]int]bool{}
	for _, c := range spec.HighlandCells {
		highland[[2]int{c[0], c[1]}] = true
	}
	for _, cell := range cells {
		if !highland[cell] {
			continue
		}
		for _, victimCell := range crossCells(cell) {
			for _, e := range enemies {
				if e.hp <= 0 || e.leaked || e.spec.IsFlying {
					continue
				}
				cx, cy := e.cell()
				if cx != victimCell[0] || cy != victimCell[1] {
					continue
				}
				splashHit(op, e, power, op.spec.HighlandSplashScale, t,
					verdict, "highland", target)
			}
		}
	}
}

// splashHit 是一次溅射伤害的落地（与主目标那一路同一个伤害口径：
// `resolve_damage` → `take` → 记击杀）。
//
// `kind` 与 `from` **只为 `RIOS_TRACE` 那条可数痕迹存在**：溅射到底少算了多少点，
// 只能靠"逐次落点 + 倍率 + 实际扣血"和原版对出来；只看伤害总量，连是哪一半
// （半径圆 / 高台十字）缺的都分不出来。
func splashHit(op *operator, e *enemy, power, scale, t float64, verdict *Verdict,
	kind string, from *enemy) {
	if e.isNeutralAlly() {
		return
	}
	dmg := resolveDamage(power, "PHYSICAL", scale,
		e.def(), e.res(), e.dodgeVs("PHYSICAL"))
	dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
	if kind == "highland" && op.spec.HighlandSplashSluggish > 0 {
		// 原版 `sim.py:3855-3857`：高台那一半溅到谁，就给谁挂【停顿】
		// （天赋 `attack@sluggish` = 0.5 秒）。取 max 而不是覆盖，与
		// `sluggish_timer` 全仓一致的写法。
		e.sluggishTimer = math.Max(e.sluggishTimer, op.spec.HighlandSplashSluggish)
		if traceOn {
			//: ★ 行使指纹。这一支此前**一句痕迹都没有**——它只经由 `POS` 那一行
			//: 的 `sluggish=` 字段侧面可见，而 `POS` 是按名字门控的（得先知道盯谁）。
			//: 2026-09-25 换停顿语义时要回答「哪几份夹具真的挂着停顿」，
			//: 没有这一行就只能靠猜。
			trace("SPLASHSLOW t=%.4f op=%s victim=%s sec=%.4f slow=%.2f timer=%.4f",
				t, op.spec.Name, e.spec.Name, op.spec.HighlandSplashSluggish,
				sluggishSlowPct, e.sluggishTimer)
		}
	}
	if traceOn {
		trace("SPLASH t=%.4f op=%s kind=%s from=%s victim=%s scale=%.4f dmg=%.3f dealt=%.3f hp=%.3f",
			t, op.spec.Name, kind, from.spec.Name, e.spec.Name, scale, dmg, dealt, e.hp)
	}
	if dealt <= 0 {
		return
	}
	verdict.DamageDealt += dealt
	if !e.alive() && !e.pendingReborn() {
		e.deathTime = t
		verdict.Events = append(verdict.Events,
			Event{T: t, Kind: "kill", Who: e.spec.Name})
	}
}

func hasCell(cells [][2]int, x, y int) bool {
	for _, c := range cells {
		if c[0] == x && c[1] == y {
			return true
		}
	}
	return false
}

// pickHeals 治疗目标：攻击范围内**血量比例最低**、且没满血的友方
// （原版 `_pick_heals`，sim.py 3683）。
//
// ⚠ 排序键是 **(血量比例, 血量)** 两条：比例相同时血少的先治。只比比例会让
// 同比例的两个人在排序里保持原顺序，治错人——而且这种错在计数上看不出来。
//
// 范围用**四舍五入后的格**（与索敌同一口径），不是连续坐标。
func pickHeals(op *operator, ops []*operator, n int) []*operator {
	type cand struct {
		o   *operator
		rat float64
	}
	var pool []cand
	for _, o := range ops {
		// ⚠ **不能排除自己**：原版 `_pick_heals` 的候选池是
		// `[o for o in self.operators if o.alive and o.hp < o.max_hp]`
		// （`sim.py:3691`）——**没有 `o is not op` 这一条**，
		// 所以医疗可以把自己的平A治在自己身上。
		//
		// 多写一个 `o == op` 的症状极具误导性：她**照常出手、照常有治疗痕迹**，
		// 只是永远治不到自己；于是"医疗是全场唯一没人治的人"，她会比原版
		// 早 107 秒倒下（k=4：84.3667 vs 191.2000），而她的治疗量看起来
		// 完全正常——顺着治疗量查一辈子也查不到。
		if !o.alive() || o.hp >= o.spec.MaxHP || !o.acceptsFriendlyHealing() {
			continue
		}
		cell := [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))}
		if !inCells(op.targetRange(), cell) {
			continue
		}
		pool = append(pool, cand{o: o, rat: o.hp / o.spec.MaxHP})
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].rat != pool[j].rat {
			return pool[i].rat < pool[j].rat
		}
		return pool[i].o.hp < pool[j].o.hp
	})
	out := make([]*operator, 0, n)
	for _, c := range pool {
		if len(out) >= n {
			break
		}
		out = append(out, c.o)
	}
	return out
}

// Only walk legs contribute distance. legU measures seconds during waits.
func (e *enemy) remainDist() float64 {
	var remaining float64
	for i := e.legIndex; i < len(e.spec.Legs); i++ {
		leg := &e.spec.Legs[i]
		if leg.Kind != "walk" {
			continue
		}
		if i == e.legIndex {
			remaining += math.Max(0, leg.Length-e.legU)
		} else {
			remaining += leg.Length
		}
	}
	return remaining
}

// pickTargets 目标选择（`_pick_targets`，sim.py 2343）。
//
// 先选阻挡中的敌人，再按优先规则和剩余步行距离补足目标。
func pickTargets(op *operator, enemies []*enemy, n int, t float64) []*enemy {
	if n <= 0 {
		return nil
	}
	out := make([]*enemy, 0, n)
	for _, e := range op.blocking {
		if op.spec.RangedPosition || op.spec.CharID == aphrisCharID {
			break
		}
		if e.hp > 0 && !e.leaked && !e.offMap && !e.isNeutralAlly() && !e.disguisedNeutral && !slices.Contains(out, e) {
			out = append(out, e)
			if len(out) >= n {
				return out
			}
		}
	}
	cells := op.targetRange()
	inRange := make([]*enemy, 0, 8)
	for _, e := range enemies {
		if e.hp <= 0 || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
			continue
		}
		if op.spec.CharID == juCharID && e.juWound != nil {
			continue
		}
		if slices.Contains(out, e) {
			continue
		}
		if e.spec.IsFlying && !allowsFlyingTarget(op.spec.CharID) {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) {
			continue
		}
		if e.isSleeping() {
			canHitSleep := false
			if sb, ok := operatorHandlerFor(op.spec.CharID).(SleepDamageBypassProvider); ok {
				canHitSleep = sb.CanDamageSleeping(op)
			} else if op.owner != nil {
				if sb, ok := operatorHandlerFor(op.owner.spec.CharID).(SleepDamageBypassProvider); ok {
					canHitSleep = sb.CanDamageSleeping(op)
				}
			}
			if !canHitSleep {
				continue
			}
		}
		if !e.intersectsAttackCells(cells) {
			continue
		}
		inRange = append(inRange, e)
	}
	// PRTS「仇恨」：特性与天赋排序在仇恨值之前，同组再比较剩余路径。
	// 安德切尔同时拥有两种偏好时沿用原有的空中优先顺序。
	// Compare against the default choice before the stable sort changes tie order.
	var def *enemy
	if traceOn && len(out) == 0 && len(inRange) > 1 {
		for _, e := range inRange {
			if def == nil || e.tauntLevel() > def.tauntLevel() ||
				(e.tauntLevel() == def.tauntLevel() && e.remainDist() < def.remainDist()) {
				def = e
			}
		}
	}
	sort.SliceStable(inRange, func(i, j int) bool {
		a, b := inRange[i], inRange[j]
		if op.spec.AirPriority && a.spec.IsFlying != b.spec.IsFlying {
			return a.spec.IsFlying
		}
		if op.spec.PreferHeaviest && a.weight() != b.weight() {
			return a.weight() > b.weight()
		}
		if op.spec.PreferHighestDef && a.def() != b.def() {
			return a.def() > b.def()
		}
		if op.spec.PreferRanged {
			//: 口径见 `isRangedWeaponTarget`：**有远程攻击范围的地面敌人**（项目裁定）。
			ar, br := isRangedWeaponTarget(a), isRangedWeaponTarget(b)
			if ar != br {
				return ar
			}
		}
		at, bt := a.tauntLevel(), b.tauntLevel()
		if at != bt {
			return at > bt
		}
		return a.remainDist() < b.remainDist()
	})
	for _, e := range inRange {
		out = append(out, e)
		if len(out) >= n {
			break
		}
	}
	//: ★ 行使指纹：**只有这一次选择真的被优先规则改变过**才打。
	//:
	//: 判据一律是同一个：**「默认规则会选的那一个」与「实际选中的那一个」不是同一个**。
	//: 默认规则＝(嘲讽, 剩余路径长度) 那条既有排序。这一条比「选中的是飞行的」强得多——
	//: 后者在满屏飞行单位的关卡里恒真，是零信息量的绿；而「默认会选 A、实际选了 B」
	//: 才是"这条规则真的插进来做了事"。
	if def != nil && def != out[0] {
		//: ⚠⚠ 归因**必须逐条判「这条规则是不是真的偏好选中者」**，不能只看
		//: 「这个干员带不带这条规则」。
		switch {
		case op.spec.AirPriority && preferFlying(out[0], def):
			trace("TRAITAIR t=%.4f op=%s pick=%s def=%s",
				t, op.spec.Name, out[0].spec.Name, def.spec.Name)
		case op.spec.PreferHighestDef && out[0].def() > def.def():
			trace("TRAITDEF t=%.4f op=%s pick=%s(def=%.1f) def=%s(def=%.1f)",
				t, op.spec.Name, out[0].spec.Name, out[0].def(),
				def.spec.Name, def.def())
		case op.spec.PreferHeaviest && out[0].weight() > def.weight():
			trace("TRAITWEIGHT t=%.4f op=%s pick=%s(w=%.1f) def=%s(w=%.1f)",
				t, op.spec.Name, out[0].spec.Name, out[0].weight(),
				def.spec.Name, def.weight())
		case op.spec.PreferRanged && preferRangedWay(out[0], def):
			//: 打出来的两个量是**判据本身**（是不是地面 ＋ 远程攻击范围），
			//: 不是 `ApplyWay`——后者只是旁证，写成它会让读的人以为判据是那个。
			trace("TRAITRANGE t=%.4f op=%s pick=%s(fly=%t rng=%.2f) def=%s(fly=%t rng=%.2f)",
				t, op.spec.Name, out[0].spec.Name, out[0].spec.IsFlying,
				out[0].spec.AttackRange,
				def.spec.Name, def.spec.IsFlying, def.spec.AttackRange)
		}
	}
	return out
}

// isRangedWeaponTarget 判「这一只算不算『使用远程武器的敌人』」（安德切尔 短板突破）。
//
// ★★ 口径由项目记录 2026-09-25 给定：「**有远程攻击范围的地面敌人**」——
// **不是**飞行敌人。两条判据缺一不可：
//
//	!e.spec.IsFlying          地面（飞行的一律不算）
//	e.spec.AttackRange > 0    有远程攻击范围
//
// ⚠ 与 `sim.go` 里**敌人出手**用的那条（`ApplyWay == "RANGED"`）不是同一件事：
// 那一条问的是「它会不会从远处打我们」，这一条问的是「它是不是带远程武器的**地面**单位」。
// 本实现按博士给的两条走；`ApplyWay` 只当旁证，两者的差异已在文档里量过。
func isRangedWeaponTarget(e *enemy) bool {
	return !e.spec.IsFlying && e.spec.AttackRange > 0
}

// preferFlying / preferRangedWay 是两条优先规则的**偏好谓词**，只给痕迹归因用。
//
// ★ 为什么归因要判「这条规则偏不偏好选中者」，而不是「这个干员带不带这条规则」：
// 安德切尔**同时**带特性「优先攻击空中单位」与天赋「优先攻击使用远程武器」。
// 按后者的写法，只要他这一击重排过，痕迹就一律记到空中那条头上，天赋那条的
// 运行期计数**永远是 0**——而那个 0 与「规则没接」判不出来。
func preferFlying(a, b *enemy) bool { return a.spec.IsFlying && !b.spec.IsFlying }

func preferRangedWay(a, b *enemy) bool {
	return isRangedWeaponTarget(a) && !isRangedWeaponTarget(b)
}

// names / inRangeOf 只给跟踪用（`RIOS_TRACE=1`）。放在这里而不是单独文件，
// 是因为它们读的就是上面那套判据——两者必须一起改，分开写迟早会不一致。
func names(list []*enemy) []string {
	out := make([]string, 0, len(list))
	for _, e := range list {
		out = append(out, fmt.Sprintf("%s(%.0f)", e.spec.Name, e.hp))
	}
	return out
}

func namesOp(list []*operator) []string {
	out := make([]string, 0, len(list))
	for _, o := range list {
		out = append(out, fmt.Sprintf("%s(%.0f)", o.spec.Name, o.hp))
	}
	return out
}

type bossHitbox struct{ x, y, halfW, halfH float64 }

func (e *enemy) bossHitbox() bossHitbox {
	return bossHitbox{e.position[0], e.position[1] + e.hitboxOffsetY, e.hitboxHalfW, e.hitboxHalfH}
}

func (box bossHitbox) covers(rc [2]int) bool {
	return math.Abs(float64(rc[0])-box.x) <= box.halfW+0.5 && math.Abs(float64(rc[1])-box.y) <= box.halfH+0.5
}

// PRTS「单位碰撞面积」：普通索敌用圆与格子的交集，所属格效果仍用 cell()。
const enemyHitRadius = 0.1
const operatorHitRadius = 0.25

func (e *enemy) intersectsAttackCells(cells [][2]int) bool {
	if e.hitboxHalfW > 0 || e.hitboxHalfH > 0 {
		box := e.bossHitbox()
		for _, c := range cells {
			if box.covers(c) {
				return true
			}
		}
		return false
	}
	x, y := e.position[0], e.position[1]
	for _, c := range cells {
		cx, cy := float64(c[0]), float64(c[1])
		if x < cx-(.5+enemyHitRadius) || x > cx+(.5+enemyHitRadius) || y < cy-(.5+enemyHitRadius) || y > cy+(.5+enemyHitRadius) {
			continue
		}
		dx, dy := math.Abs(x-cx)-.5, math.Abs(y-cy)-.5
		if dx <= 0 || dy <= 0 || dx*dx+dy*dy <= enemyHitRadius*enemyHitRadius {
			return true
		}
	}
	return false
}

func inRangeOf(op *operator, enemies []*enemy) []*enemy {
	out := make([]*enemy, 0, 8)
	cells := op.targetRange()
	for _, e := range enemies {
		if e.hp > 0 && !e.leaked && !e.offMap && !e.isNeutralAlly() && !e.disguisedNeutral && e.intersectsAttackCells(cells) {
			out = append(out, e)
		}
	}
	return out
}

// teamAuraTick 把全场光环的当前数值刷到每个干员身上（原版 `_refresh_auras`，
// `sim.py:3547`；帧位 5.4，`sim.py:2831-2832`）。
//
// 三条口径：
//  1. **按目标逐个算**，不能先算一份再刷给所有人——「万众巨潮」对
//     【乌萨斯学生自治团】翻倍、对别人不翻，取值因人而异。
//  2. 多条光环**相加**，不是连乘。
//  3. ★ **2026-09-25 项目裁定：光环主人倒下/撤退后光环消失** ⇒ 内层循环判
//     `owner.alive()`（`alive() = hp > 0 && !o.retreated`，「阵亡」与「已撤退」
//     由同一个判据兑现）。所以这里**不是**「主人倒了光环照旧」——
//     那一版读法已被裁定取代，见 `docs/golden-baseline.md` 节点十三。
//     ⚠ 旧读法的依据是**参照实现的实现细节**（原版 `self.team_auras` 只 append、
//     没有删除点；`talents.py:580` 的 `TeamAura.current(target)` 两侧都不看主人死活），
//     实现细节不是口径依据。★ 这段函数头曾经**忘了跟着改**，与 18 行之后的代码
//     正相反，2026-09-26 由独立复核具名指出后改正。
func teamAuraTick(ops []*operator) {
	for _, op := range ops {
		atk, def := 0.0, 0.0
		allyBlock := 0
		//: ★ 痕迹要能**指名**：`from` 是这一帧真给出非零光环的主人（`|` 连接）。
		//: 只打「吃到了多少」而不打「谁给的」，出分歧时归因不到人。
		from := make([]string, 0, len(ops))
		for _, owner := range ops {
			//: ★★ **光环主人倒下/撤退之后，光环消失**——项目记录 2026-09-25 裁定。
			//:
			//: 这一句是「口径落地」，不是"顺手补一个判据"：它**会改判决**
			//: （实测 `plan-hsex03` 的伤害 23280.1 → 23086.6），所以它配了一次
			//: 冻结基线重录与具名登记（见 `docs/golden-baseline.md` 节点十三）。
			//:
			//: ⚠ 另一条同族的路（下方的 `give := owner.alive()`）**本来就判了**
			//: ⇒ 这一句同时把 Go 内部两处对上口径。参照实现两侧都没过滤
			//: （`talents.py:702` 的 `TeamAura.current(target)` 不看主人死活），
			//: 所以这是**项目裁定的口径**，不是"与 Python 对齐"。
			if !owner.alive() {
				continue
			}
			for i := range owner.spec.TeamAuras {
				x, y := owner.spec.TeamAuras[i].current(owner, op)
				atk += x
				def += y
				if x != 0 || y != 0 {
					from = append(from, owner.spec.Name)
				}
			}
			if p, ok := operatorHandlerFor(owner.spec.CharID).(AllyATKBuffProvider); ok {
				if x := p.AllyATKPctFor(owner, op); x != 0 {
					atk += x
					from = append(from, owner.spec.Name)
				}
			}
			if bp, ok := operatorHandlerFor(owner.spec.CharID).(AllyBlockCountProvider); ok {
				allyBlock += bp.AllyBlockDeltaFor(owner, op)
			}
		}
		op.inspiredATK, op.inspiredDEF = 0, 0
		op.auraAtkPct = atk + op.infectionAtkPct
		op.auraDefPct = def
		if b := op.flwr2Buff; b != nil {
			op.auraDefPct += b.def
			op.auraAtkPct += b.atk
		}
		op.allyBlockBonus = allyBlock
		//: ★ 行使指纹（建模族清点用）：**只在真的算出了非零光环时**才打。
		//: 打在「入口被调用」上会退化成「每帧都打」——那种计数证明不了这一族被行使。
		if traceOn && (atk != 0 || def != 0) {
			trace("AURA-TEAM op=%s atk=%.4f def=%.4f from=%s",
				op.spec.Name, atk, def, strings.Join(from, "|"))
		}
	}
}

// current 是原版 `TeamAura.current(target)`（`talents.py:702`）——
// **唯一的判定函数**。`owner` 是光环主人（判它开没开技能），`target` 是吃光环的人。
//
// 分支顺序照抄原版：`self_only` → `ammo_skill_only` → `faction_only`
// → `profession` → 最后才是"常驻 / 技能期间"那条。
// **顺序有意义**：某条光环可能同时带着筛选与倍率，先命中的分支说了算。
func (a *TeamAuraSpec) current(owner, target *operator) (float64, float64) {
	if a.SelfOnly && target != owner {
		return 0.0, 0.0
	}
	if a.AmmoSkillOnly {
		sk := target.spec.Skill
		if sk == nil || sk.DurationType != "AMMO" {
			return 0.0, 0.0
		}
		k := 1.0
		if a.NationDouble != "" && target.spec.NationID == a.NationDouble {
			k = a.DoubleScale
		}
		return a.AtkPct * k, a.DefPct * k
	}
	if a.FactionOnly != "" {
		if target.spec.NationID != a.FactionOnly {
			return 0.0, 0.0
		}
		return a.AtkPct, a.DefPct
	}
	if a.Profession != "" {
		if target.spec.Profession != a.Profession {
			return 0.0, 0.0
		}
		return a.AtkPct, a.DefPct
	}
	active := owner.skillActive
	if a.SkillOnly {
		if !active {
			return 0.0, 0.0
		}
		k := 1.0
		for _, id := range a.Faction {
			if id == target.spec.CharID {
				k = a.FactionScale
				break
			}
		}
		return a.AtkPct * k, a.DefPct * k
	}
	k := 1.0
	if active {
		k = a.DoubleScale
	}
	return a.AtkPct * k, a.DefPct * k
}

// regenAuraTick 兑现天赋「医者丰碑」的增益治疗光环（原版 `RegenAura.tick`，
// `talents.py:772`；帧位 5.5，`sim.py:2834-2840`）。
//
// 三件事按顺序：① 判"谁**进入**了光环主人的攻击范围"（每人只触发一次）；
// ② 给吃到的人挂上剩余时长与每秒回复量；③ **所有**身上还挂着增益的人跳一次回血
// ——注意 ③ 与 ① 是分开的：光环主人倒下之后不再发新的，**但已经发出去的照跳完**。
//
// ⚠ 部署进射程**也算"进入"**：游戏里干员落地那一刻就是在范围里，天赋照样触发。
// 所以这里在部署当帧就判一次，不等它"走进来"。
func regenAuraTick(ops []*operator, dt float64) {
	for _, owner := range ops {
		// Continuous regeneration uses current ATK and includes allies outside
		// direct healing range, including units that reject targeted healing.
		if owner.spec.GlobalRegenATKRatio > 0 && owner.alive() {
			amount := owner.atk() * owner.spec.GlobalRegenATKRatio * dt
			for _, ally := range ops {
				if ally.alive() && ally.hp < ally.maxHP() {
					ally.heal(amount)
				}
			}
		}
		au := owner.spec.RegenAura
		if au == nil {
			continue
		}
		//: 每一份光环的身份 = 主人的 `deploySeq`（原版每次部署 append 一个新的
		//: `RegenAura` 对象，那个对象就是身份）。
		auraID := owner.deploySeq
		give := owner.alive()
		for _, op := range ops {
			if op == owner || !op.alive() {
				continue
			}
			cell := [2]int{int(math.RoundToEven(op.cell[0])),
				int(math.RoundToEven(op.cell[1]))}
			// 严格读法只认**光环之后**才进场的人（原版按 `operators` 里的先后）。
			eligible := !au.Strict || indexOfOp(ops, op) > indexOfOp(ops, owner)
			if give && eligible && !op.hasRegenGrant(auraID) &&
				inCells(owner.spec.Range, cell) {
				op.markRegenGranted(auraID)
				op.regenLeft = math.Max(op.regenLeft, au.Duration)
				// 【罗德岛】翻的是**速率**，不是持续时间（原文那句话紧跟在
				// "每秒回复 N 点"后面）。倍率取黑板，不写死 2.0。
				rate := au.HPPerSec
				if au.Nation != "" && op.spec.NationID == au.Nation {
					rate *= au.NationMult
				}
				op.regenPerSec = math.Max(op.regenPerSec, rate)
				//: ★ 行使指纹：打在**真的授出**那一刻（`markRegenGranted` 之后），不是函数入口。
				if traceOn {
					trace("AURA-REGEN op=%s target=%s rate=%.4f dur=%.4f",
						owner.spec.Name, op.spec.Name, rate, au.Duration)
				}
			}
			if op.regenLeft > 0 {
				// `step` 夹在剩余时长上：最后一帧只跳剩下的那点，不能多跳一帧的整量。
				step := math.Min(dt, op.regenLeft)
				op.heal(op.regenPerSec * step)
				op.regenLeft = math.Max(0.0, op.regenLeft-dt)
				if op.regenLeft <= 0 {
					op.regenPerSec = 0
				}
			}
		}
	}
}

// indexOfOp 是 `ops` 里的位置（找不到给 -1）。
func indexOfOp(ops []*operator, want *operator) int {
	for i, o := range ops {
		if o == want {
			return i
		}
	}
	return -1
}

// hasRegenGrant 问"这一份光环（按主人的部署序号认）发的那份增益，我吃过没有"。
func (o *operator) hasRegenGrant(auraID int) bool {
	for _, v := range o.regenGrantedBy {
		if v == auraID {
			return true
		}
	}
	return false
}

// markRegenGranted 记下"吃过了"。
func (o *operator) markRegenGranted(auraID int) {
	o.regenGrantedBy = append(o.regenGrantedBy, auraID)
}

func inCells(cells [][2]int, cell [2]int) bool {
	for _, c := range cells {
		if c == cell {
			return true
		}
	}
	return false
}

// enemiesAttack 敌方出手（`_enemies_attack`，sim.py 2882）。
func enemiesAttack(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec,
	verdict *Verdict) {
	enemiesAttackMode(ops, enemies, dt, t, spec, verdict, false)
}
func enemiesAttackFrame(ops []*operator, enemies []*enemy, t float64, spec *Spec, verdict *Verdict) {
	enemiesAttackMode(ops, enemies, gameLogicDT, t, spec, verdict, true)
}
func enemiesAttackMode(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict, frameMode bool) {
	for _, e := range enemies {
		if e.hp <= 0 || e.leaked || e.offMap {
			continue
		}
		// 天赋「不进行远程普通攻击」（玷 / 勿玷）：普攻这一整条路关掉，
		// 它的伤害全部走技能（原版 `_enemies_attack` 的
		// `if e.skill_atk_no_normal: continue`）。漏掉这条闸门，这只敌人会
		// **技能与普攻双份出手**——HS-EX-8 第 2 手多出的两笔 192 就是这么来的。
		if e.spec.SkillAtkNoNormal {
			continue
		}
		// 冻结：**既不走也不出手**（原版 `_enemies_attack` 的 `e.frozen` 闸门）。
		// 与「停顿」不是一回事——停顿只是移速降 80%，照样打人。
		//
		// ⚠ 读的是**复合**的 `frozen()`：原版的 `frozen` 是
		// `freeze_timer > 0` **或**"所站格满层"（积雪），只读计时器会让
		// 积雪那一半静默失效（敌人照打）。
		if blocksAttack(e.abnormalFlags(), e.invincible) || e.fearTimer > 0 {
			continue
		}
		// 战栗 (Tremble)：阻挡该敌人的干员使其无法攻击
		if isEnemyTrembleBlocked(e, ops) || f12yinTrembleBlocked(e, ops) || toledoTrembleBlocked(e, ops) {
			continue
		}
		hasEmpTarget := false
		if e.act55 != nil && e.act55.kind == act55EnemyEmppnt {
			_, hasEmpTarget = act55EmpPickTarget(e, ops, enemies)
		}
		var anim attackAnimation
		var timed bool
		if frameMode && e.sim != nil && e.sim.animations != nil && !hasEmpTarget {
			anim, timed = e.normalAnimation()
		}
		// An attack belongs to one deployment, even when a slot is reused.
		var op *operator
		if timed {
			op = e.windup.target
		}
		if op == nil {
			op = enemyTarget(e, ops, spec.RangedEnemies)
		}
		noTarget := (op == nil || !op.alive()) && !hasEmpTarget
		if noTarget && !timed {
			continue
		}
		due := false
		if frameMode {
			// Experimental normal attacks start ready. Once fired, recharge even
			// while no target is available. Windup duration is fixed at launch.
			if timed && (e.hits == 0 || e.windup.target != nil) {
				due = true
			} else {
				e.attackTimer = e.attackClock.StepTime(e.attackTimer, 1)
				due = e.attackClock.TimeAtLeast(timing.AttackInterval(e.interval()))
			}
		} else {
			e.attackClock.Reset()
			e.attackTimer += dt
			due = e.attackTimer >= e.interval()
		}
		if noTarget {
			continue
		}
		if checkEnemyPalsyInterrupt(e, due) {
			e.windup.target = nil
			continue
		}
		if !due {
			continue
		}
		pause, carried := spec.EnemyWindup, 0.0
		blockedAtLaunch := e.blockedBy != nil
		if timed {
			started, hit := e.windup.step(e.sim.Frame(), op, anim)
			if started {
				e.windupDeploySeq = op.deploySeq
				e.windupBlocked = blockedAtLaunch
				e.attackPause = math.Max(e.attackPause, float64(anim.Duration)/gameLogicFPS)
			}
			if !hit {
				continue
			}
			blockedAtLaunch = e.windupBlocked
			carried = float64(anim.Events[0]) / gameLogicFPS
			pause = 0
		}
		e.attackTimer = carried
		e.attackClock.Reset()
		e.hits++
		e.onEnemyElementAbility()
		// 出手占用一段动作时间，这期间它不走路（但动作一结束就继续推进）
		e.attackPause = math.Max(e.attackPause, pause)
		if traceOn {
			// 出手那一帧的**计时器与停帧值**：对拍"前摇停帧的相位差"时，
			// 光看坐标只能知道"有一帧不一样"，看不出是谁在什么时候出手的。
			// 与 POS 痕迹同一族（`RIOS_TRACE` 总开关）。
			cx, cy := e.cell()
			trace("ATK t=%.4f enemy=%s idx=%d ecell=%d,%d interval=%.4f "+
				"pause=%.4f hits=%d",
				t, e.spec.Name, e.index, cx, cy, e.spec.Interval,
				e.attackPause, e.hits)
		}
		times := e.spec.AttackTimes
		if times < 1 {
			times = 1
		}
		if act55OnEnemyAttack(e, op, ops, enemies, verdict, t) || dispatchActivityOnEnemyAttack(e, op, ops, enemies, verdict, t) {
			continue
		}
		atkOverride := -1.0
		dScale := e.act55DamageScaleToTarget(op)
		if actScale := dispatchActivityEnemyDamageScale(e, op); actScale != 1.0 {
			dScale *= actScale
		}
		if dScale != 1.0 {
			atkOverride = computeEnemyAttackATK(e, ops) * dScale
		}
		if spawnEnemyAttackMode(e, op, ops, atkOverride, times, t, blockedAtLaunch) {
			continue
		}
		resolveEnemyAttackHits(e, op, ops, enemies, atkOverride, times, e.spec.DamageType, e.rebornChargeBonus(), t, verdict)
	}
}

func computeEnemyAttackATK(e *enemy, ops []*operator) float64 {
	enemyATK := e.atk()
	// 冻河第二天赋虚弱攻击力降低
	for _, other := range ops {
		if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
			if mod := other.tockaRuntime.EnemyAtkModifier(e.index); mod != 0 {
				enemyATK *= (1.0 + mod)
			}
			break
		}
	}
	// 机械师三技能虚弱光环降低敌人攻击力
	for _, other := range ops {
		if other != nil && other.spec.CharID == mcnistCharID && other.mcnistRuntime != nil {
			if mod := other.mcnistRuntime.EnemyAtkModifier(e.index); mod != 0 {
				enemyATK *= (1.0 + mod)
			}
			break
		}
	}
	for _, other := range ops {
		if other != nil && other.alive() {
			if dh, ok := operatorHandlerFor(other.spec.CharID).(EnemyAtkDebuffHook); ok {
				if mod := dh.EnemyAtkModifierFor(other, e.index); mod != 0 {
					enemyATK *= (1.0 + mod)
				}
			}
		}
	}
	return enemyATK
}

func resolveEnemyAttackHits(
	e *enemy,
	op *operator,
	ops []*operator,
	enemies []*enemy,
	atkOverride float64,
	times int,
	dmgType string,
	rebornBonus float64,
	t float64,
	verdict *Verdict,
) {
	if op == nil || !op.alive() {
		return
	}
	if times < 1 {
		times = 1
	}
	// 连击逐段结算：两段的防御/法抗各减一次。把 atk 乘 2 再打一次会少减
	// 一次防御，对高防目标能差出成倍的伤害（原版 2909-2920 的正文）。
	// 防御/法抗取**这一刻**的数（技能给防御的，敌人打上来时就得吃到）。
	dealt := 0.0
	for seg := 0; seg < times; seg++ {
		// 阿斯卡纶技能 3 命中率抽样与闪避判定（V-2 规范）
		if e != nil && op.spec.CharID == asclnCharID && op.asclnRuntime != nil {
			isPhysical := (dmgType == "PHYSICAL")
			cx, cy := e.cell()
			inRange := inCells(op.targetRange(), [2]int{cx, cy})
			isGround := !e.spec.IsFlying
			hit, reason := op.asclnRuntime.SampleHitChance(isPhysical, inRange, isGround)
			if !hit {
				// 触发未命中或闪避：结算生命回复
				heal := op.asclnRuntime.OnEvadeOrMiss(op.maxHP())
				if heal > 0 {
					op.hp = math.Min(op.maxHP(), op.hp+heal)
				}
				if traceOn {
					trace("ASCLN-EVADE t=%.4f op=%s reason=%s heal=%.1f hp=%.1f", t, op.spec.Name, reason, heal, op.hp)
				}
				continue
			}
		}

		// 赤刃明霄陈第二天赋/技2闪避判定
		if op.spec.CharID == chen3CharID && op.chen3State != nil {
			isPhysOrMagic := isTypedPhysOrArtsDamage(dmgType)
			if op.chen3State.CheckAndConsumeDodgeWithRNG(isPhysOrMagic, op.ensureProbRNG()) {
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "chen3_dodge", Who: op.spec.Name,
					})
				}
				continue
			}
		}

		// 通用插件干员敌人命中率削减钩子（如旅骨天赋「潜水作业」）
		if e != nil && isTypedPhysOrArtsDamage(dmgType) {
			hitRateDelta := 0.0
			var hitRateProvider *operator
			for _, other := range ops {
				if other == nil || !other.alive() {
					continue
				}
				if hm, ok := operatorHandlerFor(other.spec.CharID).(EnemyHitRateModifier); ok {
					if d := hm.EnemyHitRateDeltaFor(other, e, dmgType); d != 0 {
						hitRateDelta += d
						if hitRateProvider == nil {
							hitRateProvider = other
						}
					}
				}
			}
			if hitRateDelta < 0 && hitRateProvider != nil {
				missProb := -hitRateDelta
				if missProb > 1.0 {
					missProb = 1.0
				}
				if hitRateProvider.ensureProbRNG().chance(missProb) {
					if traceOn {
						trace("ENEMY-MISS t=%.4f enemy=%s target=%s src=%s dmgType=%s missProb=%.3f",
							t, e.spec.Name, op.spec.Name, hitRateProvider.spec.Name, dmgType, missProb)
					}
					continue
				}
			}
		}

		enemyATK := atkOverride
		if enemyATK < 0 && e != nil {
			enemyATK = computeEnemyAttackATK(e, ops)
		}
		if enemyATK < 0 {
			enemyATK = 0
		}

		// 冻河 S1 受击响应：持有 S1 协同标记受到攻击时获得衰减屏障并眩晕攻击者
		if e != nil {
			for _, other := range ops {
				if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
					other.tockaRuntime.HandleAllyDamaged(op, e, other, ops)
					break
				}
			}
		}

		// 国度（char_4246_dminon）技能三「无人之国度」受击响应：扩散国度并对伤害来源及周围四格造成 AoE 物理伤害
		if e != nil && e.alive() && !e.spec.IsFlying {
			for _, other := range ops {
				if other != nil && other.spec.CharID == dminonCharID && other.dminonRuntime != nil && other.alive() {
					dminonRt := other.dminonRuntime
					opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
					if dminonRt.SkillActive && dminonRt.Config.Slot == 3 && dminonRt.IsOnRealm(opCell) {
						ecell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
						if diffCells, ok := dminonRt.TryS3Counter(ecell); ok {
							aoeCells := make(map[[2]int]bool, len(diffCells)+1)
							aoeCells[ecell] = true
							for _, c := range diffCells {
								aoeCells[c] = true
							}
							counterAtk := other.atk()
							counterScale := dminonRt.Config.S3AoeAtkScale
							for _, targetE := range enemies {
								if targetE == nil || !targetE.alive() || targetE.spec.IsFlying || targetE.offMap || targetE.leaked {
									continue
								}
								tcell := [2]int{int(math.RoundToEven(targetE.position[0])), int(math.RoundToEven(targetE.position[1]))}
								if !aoeCells[tcell] {
									continue
								}
								actualCounterDmg := resolveDamage(counterAtk, "PHYSICAL", counterScale, targetE.def(), targetE.res(), targetE.dodgeVs("PHYSICAL"))
								dealtCounter := targetE.takeTyped(actualCounterDmg, "PHYSICAL", other, false)
								dminonRt.TotalCounterDamage += dealtCounter
								if verdict != nil {
									verdict.DamageDealt += dealtCounter
									if !targetE.alive() {
										verdict.Events = append(verdict.Events, Event{
											T: t, Kind: "kill", Who: targetE.spec.Name + " (无人之国度反击)",
										})
									}
								}
							}
							if verdict != nil {
								verdict.Events = append(verdict.Events, Event{
									T: t, Kind: "dminon_s3_counter", Who: other.spec.Name,
								})
							}
						}
					}
					break
				}
			}
		}

		dmg := resolveDamage(enemyATK, dmgType, 1.0,
			op.defense(), op.res(), op.dodgeVs(dmgType))
		// 塔露拉技能二「阂断骤雪」受击减伤与反击吸血
		if op.spec.CharID == oxiCharID && op.oxiRuntime != nil && op.oxiRuntime.Config != nil && op.oxiRuntime.Config.Slot == 2 {
			dmg = op.oxiRuntime.OnTakeDamage(t, e, dmg, op, enemies, verdict)
		}
		// 圣聆初雪第二天赋受击反击寒冷
		if op.spec.CharID == sbell2CharID && op.sbell2Runtime != nil {
			op.sbell2Runtime.OnTakeDamage(e, true)
		}
		if eh, ok := operatorHandlerFor(op.spec.CharID).(EnemyHitOperatorHook); ok {
			var evaded bool
			dmg, evaded = eh.OnEnemyAttackSegment(op, e, dmgType, dmg, ops, enemies, t, verdict)
			if evaded {
				continue
			}
		}
		for _, prov := range ops {
			if prov == nil || !prov.alive() {
				continue
			}
			if am, ok := operatorHandlerFor(prov.spec.CharID).(AllyEnemyAttackDamageModifier); ok {
				dmg = am.ModifyAllyDamageFromEnemy(prov, op, e, dmgType, dmg)
			}
		}
		dealt += op.takeHit(dmg, dmgType, nil, 0, e, true)
		if traceOn && e != nil {
			// `ecell` 不是装饰：同一个名字的敌人有好几只（HS-EX-8 上「勿玷」
			// 一度同时有六七只），只记名字会把它们全归到同一个键上，于是
			// "某一只多打了一笔"从痕迹上根本看不出来——对拍时两边笔数不同
			// 却找不到是哪一只，只能干猜。同一族痕迹（SKILLATK）早就带了它，
			// 这里补齐。
			cx, cy := e.cell()
			trace("ENEMYATK t=%.4f enemy=%s ecell=%d,%d atk=%.1f target=%s seg=%d/%d dmg=%.3f",
				t, e.spec.Name, cx, cy, enemyATK, op.spec.Name, seg+1, times, dmg)
		}
		if !op.alive() {
			op.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events,
					Event{T: t, Kind: "death", Who: op.spec.Name})
			}
			break
		}
	}
	// 受击回复的技力：这一下**真的掉血了**才回（原版 3301-3306）
	spOnHit(op, dealt)

	// 【怀黍离】重生后的普攻附加伤害（瘴 / 鄙瘴）：「普通攻击附加攻击力
	// (10×充能层数)%的无途径法术普通伤害」（原版 3447-3465）。
	//
	// 「无途径」= 不受攻击方式/途径影响，所以这里独立结算：攻击力 × 比例
	// × 层数，**按法术算**（吃目标法抗），独立判定天赋闪避。
	// ⚠ 它是**附加**在普攻上的，不是替代——上面那次已经结算完了。
	if rebornBonus > 0.0 && op.alive() {
		extra := resolveDamage(rebornBonus, "MAGIC", 1.0, op.defense(), op.res(),
			op.dodgeVs("MAGIC"))
		dmg := op.takeHit(extra, "MAGIC", nil, 0, e, true)
		if traceOn && e != nil {
			trace("ENEMYATK-BONUS t=%.4f enemy=%s target=%s bonus=%.3f dmg=%.3f",
				t, e.spec.Name, op.spec.Name, rebornBonus, dmg)
		}
		spOnHit(op, dmg)
		if !op.alive() {
			op.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events,
					Event{T: t, Kind: "death", Who: op.spec.Name})
			}
		}
	}
	act56OnEnemyAttackHit(e, op, ops, verdict, t)
	dispatchActivityOnEnemyAttackHit(e, op, ops, verdict, t)
}

func (o *operator) hasCamouflage() bool {
	if o == nil {
		return false
	}
	if o.spec.CharID == wisdelCharID && o.wisdelState != nil && o.wisdelState.HasCamouflage() {
		return true
	}
	if cp, ok := operatorHandlerFor(o.spec.CharID).(CamouflageProvider); ok {
		if cp.HasCamouflage(o) {
			return true
		}
	}
	if StateHasHeldCamouflage(o, o.blockCamo) {
		return true
	}
	return false
}

func higherEnemyPriority(a, b *operator) bool {
	at, bt := a.tauntLevel()+a.trenchTauntDelta, b.tauntLevel()+b.trenchTauntDelta
	if at != bt {
		return at > bt
	}
	return a.deploySeq > b.deploySeq
}

// For targeted chapter abilities only. Area damage and collision checks do
// not select operators and must not inherit camouflage or taunt filtering.
func chapterTargets(e *enemy, ops []*operator, radius float64, t float64) []*operator {
	var pool []*operator
	for _, op := range ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		if radius > 0 && math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) > radius {
			continue
		}
		pool = append(pool, op)
	}
	sort.SliceStable(pool, func(i, j int) bool { return higherEnemyPriority(pool[i], pool[j]) })
	return pool
}

// Distance is the primary rule for skills explicitly targeting the nearest unit.
// Break distance ties using the normal taunt and deployment priorities.
func nearestChapterTarget(e *enemy, ops []*operator, radius, t float64) *operator {
	var best *operator
	bestD := radius
	for _, op := range ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		d := math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1])
		if d < bestD || d == bestD && (best == nil || higherEnemyPriority(op, best)) {
			best, bestD = op, d
		}
	}
	return best
}

// enemyTarget 敌人该打谁（`_enemy_target`，sim.py 2851）。
//
// ① 挡住自己的干员最优先；② 否则射程内嘲讽等级最高且**最后部署**的那一个（同嘲讽值下后下优先）。
func enemyTarget(e *enemy, ops []*operator, ranged bool) *operator {
	if e.routePaused {
		return nil
	}
	if e.blockedBy != nil && e.blockedBy.alive() {
		return e.blockedBy
	}
	if !ranged || e.spec.ApplyWay != "RANGED" || e.spec.AttackRange <= 0 ||
		e.spec.ATK <= 0 {
		return nil
	}
	var picked *operator
	bestTaunt := math.Inf(-1)
	for _, op := range ops {
		if !op.alive() || op.imprisoned() || op.dozeTimer > 0 {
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
		if !act55CanTargetOperator(e, op) || !dispatchActivityEnemyCanTargetOperator(e, op) {
			continue
		}
		if num.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <=
			e.spec.AttackRange+operatorHitRadius {
			tl := op.tauntLevel() + op.trenchTauntDelta
			// 无部署序号的调用方按传入顺序部署，后者优先。
			if picked == nil || tl > bestTaunt || (tl == bestTaunt && (op.deploySeq > picked.deploySeq || op.deploySeq == 0 && picked.deploySeq == 0)) {
				picked = op
				bestTaunt = tl
			}
		}
	}
	return picked
}

// resolve 收尾结算（`_resolve`，sim.py 3720）：击杀奖励费用与漏怪扣命。
func resolve(enemies []*enemy, cost *float64, life *int, t float64,
	verdict *Verdict) {
	for _, e := range enemies {
		if e.spec.EnemyID == larvaID {
			continue
		}
		if !e.isNeutralAlly() && !e.leaked && (e.alive() || e.pendingReborn() || !e.costAwarded) && !e.cannotClear() {
			verdict.lastHostile = t
		}
		if e.hp > 0 && !e.leaked && !e.offMap && !e.spec.IsFlying && !e.isNeutralAlly() {
			x, y := e.cell()
			cell := [2]int{x, y}
			if n := len(e.visits); n == 0 || e.visits[n-1].Cell != cell {
				e.visits = append(e.visits, routeVisit{cell, t})
			}
		}
		if e.openWindow != 0 && !e.alive() {
			closeWindow(e, t, verdict)
		}
		if e.hp <= 0 && !e.leaked && !e.costAwarded {
			// 乌尔比安天赋二「血脉的哺养」：击倒敌人时叠加层数（Mod Y Lv2/3 下任意【深海猎人】击倒均叠加）
			if e.lastHitBy != nil {
				if e.lastHitBy.blockCamo != nil {
					e.lastHitBy.blockCamo.OnKill(e.lastHitBy)
				}
				if e.lastHitBy.spec.CharID == ulpiaCharID && e.lastHitBy.ulpiaState != nil {
					ulpiaTalent2OnKill(e.lastHitBy, e, t, verdict)
					if e.lastHitBy.sim != nil && e.lastHitBy.sim.ops != nil {
						ulpiaRefreshAbyssalAura(*e.lastHitBy.sim.ops)
					}
				} else if e.lastHitBy.spec.GroupID == "abyssal" && e.lastHitBy.sim != nil && e.lastHitBy.sim.ops != nil {
					ops := *e.lastHitBy.sim.ops
					for _, u := range ops {
						if u != nil && u.spec.CharID == ulpiaCharID && u.ulpiaState != nil && u.alive() &&
							u.ulpiaState.Config != nil && u.ulpiaState.Config.Talent2OnAnyAbyssalKill {
							ulpiaTalent2OnKill(u, e, t, verdict)
						}
					}
					ulpiaRefreshAbyssalAura(ops)
				}
			}
			//: 两笔账**分开算、都要加**：
			//:   ① 敌人自己的 `kill_cost`（敌方天赋 `Talent1.cost`，`enemy_derive.go` 读的）；
			//:   ② **击杀者**的特性「击杀敌人后获得 N 点部署费用」（翎羽，博士新增的落点）。
			//: 合并成一笔会让"谁给的费"不可分——判决上只表现为回费多/少一点。
			bonus := 0
			if e.lastHitBy != nil && e.lastHitBy.spec.KillCostOnKill > 0 {
				bonus = e.lastHitBy.spec.KillCostOnKill
			}
			if e.spec.KillCost != 0 || bonus != 0 {
				*cost += float64(e.spec.KillCost + bonus)
				if traceOn && bonus != 0 {
					//: ★ 行使指纹：**击杀者是这一名干员**才打。
					trace("TRAITKILLCOST t=%.4f op=%s enemy=%s gain=%d cost=%.1f",
						t, e.lastHitBy.spec.Name, e.spec.Name, bonus, *cost)
				}
			}
			if e.sim != nil && e.sim.ops != nil {
				for _, listener := range *e.sim.ops {
					if listener != nil && listener.alive() {
						if kh, ok := operatorHandlerFor(listener.spec.CharID).(KillEnemyHook); ok {
							kh.OnEnemyKilled(listener, e.lastHitBy, e, cost, t, verdict)
						}
					}
				}
			}
			if key := e.spec.DeathToken; key != "" && e.spec.DeathCnt > 0 && e.sim != nil && !e.pendingReborn() && e.rebornLeft == 0 {
				if e.sim.deathTokens == nil {
					e.sim.deathTokens = map[string]int{}
				}
				e.sim.deathTokens[key] += e.spec.DeathCnt
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "token_grant", Who: key})
				}
			}
			e.costAwarded = true
			if e.sim != nil && e.sim.ops != nil {
				act56OnEnemyDeath(e, *e.sim.ops, t)
			}
			act55OnEnemyDeath(e, e.sim, life, t)
			dispatchActivityOnEnemyDeath(e, e.sim, life, t)
		}
		if e.hp > 0 && !e.leaked && !e.offMap && e.reachedEnd() {
			if e.act56 != nil && witchRouteEnd(e) {
				continue
			}
			e.leaked = true
			e.leakTime = t
			closeWindow(e, t, verdict)
			if e.isNeutralAlly() || e.isNonPrimaryExempt() {
				continue
			}
			*life -= e.spec.LifeCost
			verdict.LeakEvents = append(verdict.LeakEvents,
				[3]any{t, e.spec.Name, e.spec.LifeCost})
			var bossID string
			var phase int
			if e.spec.LevelType == "BOSS" {
				bossID = e.spec.EnemyID
				phase = max(1, e.bossPhase())
			}
			verdict.LeakPaths = append(verdict.LeakPaths, LeakPathRecord{
				BossID: bossID, BossPhase: phase,
				HP: e.hp, MaxHP: e.spec.HP,
				RevealAt: e.revealAt, RevealCell: e.revealCell, Blocker: e.revealedBy, Hidden: e.disguisedNeutral || e.targetFree&tfHidden != 0, Visits: e.visits,
				Time:     t,
				Name:     e.spec.Name,
				IsFlying: e.spec.IsFlying,
				Cells:    extractEnemyRouteCells(e),
			})
			verdict.Events = append(verdict.Events,
				Event{T: t, Kind: "leak", Who: e.spec.Name})
		}
	}
}

// extractEnemyRouteCells 从敌人当前的真实路径腿中采样去重保序的经过格（MAA 坐标）。
func extractEnemyRouteCells(e *enemy) [][2]int {
	if e == nil || len(e.spec.Legs) == 0 {
		return nil
	}
	seen := make(map[[2]int]bool, 16)
	cells := make([][2]int, 0, 16)
	push := func(x, y float64) {
		c := [2]int{int(math.Round(x)), int(math.Round(y))}
		if !seen[c] {
			seen[c] = true
			cells = append(cells, c)
		}
	}
	for _, leg := range e.spec.Legs {
		if leg.Kind == "wait" || leg.Kind == "static" || len(leg.Points) == 0 {
			continue
		}
		if len(leg.Points) == 1 {
			push(leg.Points[0][0], leg.Points[0][1])
			continue
		}
		for i := 0; i+1 < len(leg.Points); i++ {
			p0, p1 := leg.Points[i], leg.Points[i+1]
			steps := int(math.Ceil(math.Max(math.Abs(p1[0]-p0[0]), math.Abs(p1[1]-p0[1]))))
			if steps <= 0 {
				push(p0[0], p0[1])
				continue
			}
			for s := 0; s <= steps; s++ {
				u := float64(s) / float64(steps)
				push(p0[0]+(p1[0]-p0[0])*u, p0[1]+(p1[1]-p0[1])*u)
			}
		}
	}
	return cells
}

func (c *simCtx) hasPendingSpawns() bool {
	if len(c.pendingBranch) > 0 {
		return true
	}
	// The last enemy can die a full second before its reborn unit appears.
	if ch, ok := getCtxActState[victoriaCh10CtxState](c, victoriaCh10ID); ok && ch != nil && len(ch.PendingSpawns) > 0 {
		return true
	}
	ch, ok := getCtxActState[victoriaCh13CtxState](c, victoriaCh13ID)
	return ok && ch != nil && len(ch.PendingSpawns) > 0
}

// anyActive：场上还有"活着的、没漏的、清得掉的"敌人吗（run 1907-1912）。
func anyActive(enemies []*enemy) bool {
	for _, e := range enemies {
		if (e.alive() || e.pendingReborn() || e.rebornLeft > 0) && !e.leaked && !e.cannotClear() {
			return true
		}
	}
	return false
}

// Grab orders contain only spawn templates. Released passengers have their own
// enemy entry and independently participate in clearance.
func (e *enemy) isNonPrimaryExempt() bool { return e.spec.NotCountInTotal && e.spec.LifeCost == 0 }

// cannotClear 是原版的 `Sim._cannot_clear`（`sim.py:2596`）——这个单位
// **有没有可能被清掉**：要么被打死，要么走到目标点。两个条件**同时**成立才算。
//
//   - **打不死** → `always_invincible`。⚠ 这是**运行期**字段：天桩-甲的监测形态
//     常驻无敌，激活时机制会把它摘掉（改成每秒自损 1%），那时它就打得死了。
//   - **不会离场** → 单点路线。原版判 `route_length == 0`；Go 侧"自缚"落地成的
//     是一条 `static` 腿（见 `advance` 里那句"这条腿永远走不完"），口径等价。
//
// ⚠ **不能读 `spec.CannotClear`**：那是规格在**开局**算好的定值，而
// `always_invincible` 要到这只怪**出场那一刻**才被机制写上——于是它恒为 false，
// 天桩-甲永远被算成"能清掉"。症状极具迷惑性：**杀、漏、伤害全对，
// 只有用时等于时间上限**（这一局根本收不了场），而 Go 的判决里此前
// 连"场上还剩谁"都不报，只能看到一个 +80 秒然后去猜。
func (e *enemy) cannotClear() bool {
	// Temporary boss immunity on a stationary route must not end the battle.
	switch e.spec.EnemyID {
	case "enemy_1593_musnake", "enemy_1553_lrdead_2", "enemy_1554_lrtsia", "enemy_1572_folchr", "enemy_1595_agbmes", "enemy_1599_dctwch":
		return false
	}
	if e.isNonPrimaryExempt() {
		return true
	}
	if e.routePaused {
		return false
	}
	if !e.invincible {
		return false
	}
	// A stationary flamethrower is invincible only until the explosion tick.
	if isVictoriaDuspfr(e.spec.EnemyID) {
		if ch, ok := getCtxActState[victoriaCh09CtxState](e.sim, victoriaCh09ID); ok && ch != nil {
			if st := ch.Enemies[e]; st != nil && st.DeadBoomActive {
				return false
			}
		}
	}
	for _, leg := range e.spec.Legs {
		if leg.Kind != "static" {
			return false
		}
	}
	return true
}

// frozen 是原版的 `EnemyUnit.frozen`——**复合判据**（`sim.py:1139` 每帧重置成
// `freeze_timer > 0`，再由积雪在 1156 那一行补上"所站格满层"）。
//
// 为什么合成一个方法而不是散着判：读它的地方有两处（推进闸门、出手闸门），
// 而"两处都记得读两个字段"这种约定迟早会破——漏一处就是**冻结静默失效**，
// 判决上看不出"是冻结没生效"还是"本来就没人冻它"。写成方法，漏读会编译不过。
func (e *enemy) frozen() bool { return e.freezeTimer > 0 || e.frozenSnow }

// Apply the ASPD bounds to the total, then round only at the attack clock.
func (e *enemy) interval() float64 {
	aspd := derefNone(e.spec.AttackSpeed, 100)
	if e.coldTimer > 0 {
		aspd -= coldASPDDown
	}
	if e.dminonAspdDown > 0 {
		aspd -= e.dminonAspdDown
	}
	aspd += e.elemAspdBonus()
	aspd += e.act55AspdDelta()
	if d := dispatchActivityEnemyAspdDelta(e); d != 0 {
		aspd += d
	}
	return e.spec.Interval * 100.0 / clampASPD(aspd)
}

// res 是这一只**这一刻**的法术抗性：冻结期间 −15（PRTS《敌人一览/数据》tooltip）。
//
// ⚠ 必须是**动态**判据而不是写进 `spec.RES`：冻结解除后抗性要回来，而
// `spec.RES` 是整局的静态规格（改写它会让同一只敌人"冻过一次就永久变脆"）。
// 所有"敌人作为受击方"的结算都要走这里读，直接读 `spec.RES` 就是漏这条。
func (e *enemy) res() float64 {
	base := e.effectiveRes(e.refractionResDelta)
	if e.friendlyFrozen() {
		base -= frozenResDown
	}
	// 逻各斯天赋二「剜魂具辞」：攻击使目标在 N 秒内法术抗性 −M。
	// 挂在 `res()` 这个**唯一入口**上，所以任何来源的法术伤害都吃到它，
	// 不会有"普攻吃到了、技能伤害没吃到"这种分裂。
	if down := e.logosResDown(); down != 0 {
		base -= down
	}
	if down := e.elemResDown(); down != 0 {
		base -= down
	}
	if ad := dispatchActivityEnemyResDelta(e); ad != 0 {
		base += ad
	}
	if e.sim != nil && e.sim.ops != nil {
		mulD, flatD := 0.0, 0.0
		for _, op := range *e.sim.ops {
			if op == nil || !op.alive() {
				continue
			}
			if rh, ok := operatorHandlerFor(op.spec.CharID).(EnemyResDebuffHook); ok {
				m, f := rh.EnemyResModifierFor(op, e.index)
				mulD += m
				flatD += f
			}
		}
		if flatD != 0 {
			base += flatD
		}
		if mulD != 0 {
			base *= math.Max(0.0, 1.0+mulD)
		}
	}
	if base > 0 && e.sim != nil && e.sim.aphrisAttackPen > 0 {
		return math.Max(0, base-e.sim.aphrisAttackPen)
	}
	return base
}

// friendlyFrozen 报告这一只**这一刻**是否处于【友方冻结】。
//
// 法抗 −15 只看这个，**不看目标是不是敌人**（见 `freezeFriendly` 与 `frozenResDown`
// 的出处）。积雪那一半（`frozenSnow`）恒定是干员造成的，所以无条件算友方。
func (e *enemy) friendlyFrozen() bool {
	return (e.freezeTimer > 0 && e.freezeFriendly) || e.frozenSnow
}

// applyCold 施加【寒冷】秒数；**已在寒冷中则转为【冻结】**。
//
// 来源是 PRTS《敌人一览/数据》tooltip：「寒冷：攻击速度下降 30，如果在持续时间
// 内再次受到寒冷效果则会变为冻结」。
//
// ⚠ 转冻结之后的**时长**，tooltip 没有给数。本函数按"触发那一次的秒数"取——
// 这是一条**假设**，不是查到的定论，已登记进 `docs/uncertainties.md`
// （键：`寒冷转冻结后的时长`）。要改成别的口径，只改这一处。
func (e *enemy) applyCold(secs float64, friendly bool) {
	if secs <= 0 || e.isNeutralAlly() || e.disguisedNeutral {
		return
	}
	if e.coldTimer > 0 {
		// 转为冻结时，冻结的来源形别跟着这次寒冷的来源走。
		e.applyFreeze(secs, friendly)
		return
	}
	e.coldTimer = math.Max(e.coldTimer, secs)
}

// applyFreeze 施加【冻结】秒数。取较大值与既有那条来源（圣山的祝福 `blessingTick`）
// 同款，免得"后到的短冻结把先到的长冻结顶掉"。
func (e *enemy) applyFreeze(secs float64, friendly bool) {
	if secs <= 0 || e.spec.Immunities["frozenImmune"] || e.isNeutralAlly() || e.disguisedNeutral {
		return
	}
	// 生效的是"剩得更久的那一笔"，所以来源形别也跟着那一笔走：
	// 先挨一发 2 秒敌方冻结、再挨一发 5 秒友方冻结，这 5 秒里算友方冻结（吃 −15）。
	// 这是**近似**：真正精确要按来源各记一份计时器，混合来源时 −15 应当随友方那一份
	// 到期而结束。当前项目里没有混合来源的用法，先按"较长者定形别"实现并登记。
	if secs >= e.freezeTimer {
		e.freezeFriendly = friendly
		e.freezeTimer = secs
		e.freezeClock.Reset()
	}
	// A shorter reapplication must not reset the hidden exact remainder.
}

func (e *enemy) take(amount float64, src *operator) float64 {
	return e.takeTyped(amount, "", src, false)
}

func (e *enemy) takeWithFlags(amount float64, src *operator, ignoresSleep bool) float64 {
	return e.takeTyped(amount, "", src, ignoresSleep)
}

// Untyped legacy enemy hits participate in physical/Arts mitigation.
// They have no specific affinity and must not count as either hit type.
func isPhysOrArtsDamage(dmgType string) bool {
	return dmgType == "" || isTypedPhysOrArtsDamage(dmgType)
}

// Operator hit triggers require an explicit damage type.
func isTypedPhysOrArtsDamage(dmgType string) bool {
	return dmgType == "PHYSICAL" || canonicalDamageType(dmgType) == "MAGIC"
}

func canonicalDamageType(dmgType string) string {
	if dmgType == "ARTS" {
		return "MAGIC"
	}
	return dmgType
}

func (e *enemy) takeTyped(amount float64, dmgType string, src *operator, ignoresSleep bool) float64 {
	// Enemy and map damage has no operator source and still applies.
	if src != nil && e.civilian {
		return 0
	}
	if ctx := e.sim; ctx != nil && ctx.aphrisAttackPen > 0 {
		pen := ctx.aphrisAttackPen
		ctx.aphrisAttackPen = 0
		defer func() { ctx.aphrisAttackPen = pen }()
	}
	if e.invincible || e.clemntCarried {
		// 监测态的甲：**挨打掉 0 血**，但目标选择照旧把它算进去（原版
		// `_damage_enemy` 里 `always_invincible` 就是返回 0）。
		return 0
	}
	// 明识形态的限时无敌窗口（原版 `_damage_enemy` 里那一支
	// `now < target.invincible_until`）。`src` 只用于记名，与伤害无关。
	if e.sim != nil && e.sim.time != nil && *e.sim.time < e.invincibleUntil {
		return 0
	}
	if e.isSleeping() {
		bypass := ignoresSleep
		if !bypass && src != nil {
			if sb, ok := operatorHandlerFor(src.spec.CharID).(SleepDamageBypassProvider); ok {
				bypass = sb.CanDamageSleeping(src)
			} else if src.owner != nil {
				if sb, ok := operatorHandlerFor(src.owner.spec.CharID).(SleepDamageBypassProvider); ok {
					bypass = sb.CanDamageSleeping(src)
				}
			}
		}
		if !canDamageSleepingTarget(bypass, false) {
			return 0
		}
	}
	amount = applyEnemyFragile(e, amount, src)
	dmgType = canonicalDamageType(dmgType)
	amount = act56FilterDamage(e, amount, dmgType, src)
	amount = act55FilterDamage(e, amount, dmgType, src)
	// Finish typed mitigation and redirects before any phase changes.
	amount = dispatchActivityFilterEnemyDamageTyped(e, amount, dmgType, src)
	if amount > 0 && e.shieldHP > 0 && isTypedPhysOrArtsDamage(dmgType) {
		absorbed := math.Min(amount, e.shieldHP)
		e.shieldHP -= absorbed
		amount -= absorbed
	}
	amount = dispatchActivityFilterEnemyDamage(e, amount, src)
	amount = act55InterceptLethal(e, amount)
	if e.act56 != nil && amount >= e.hp && e.hp > 0 && startWitchRebirth(e) {
		return 0
	}
	dealt := math.Min(e.hp, math.Max(0, amount))
	if dealt > 0 && dealt == e.hp && (e.juWound != nil || src != nil && src.spec.CharID == juCharID) {
		dealt = juLethal(e, src, dealt)
	}
	e.hp -= dealt

	//: 记「最后打中它的是谁」——只给「击杀得费」那一族用（见 `enemy.lastHitBy`）。
	//: ⚠ 只在 `dealt > 0` 时记：0 伤害（免疫/无敌窗口）不是一次"打中"。
	//: ⚠ 机制伤害 `src == nil` 要**置空**，不是跳过：被机制打死的那一只不该
	//: 让上一位干员领赏。
	if dealt > 0 {
		e.lastHitBy = src
	}
	if e.isNightmare() && dealt > 0 {
		e.nightmareDamageAccum += dealt
		if e.nightmareThreshold > 0 && e.nightmareDamageAccum >= e.nightmareThreshold && e.alive() {
			var tm float64
			var v *Verdict
			if e.sim != nil {
				if e.sim.time != nil {
					tm = *e.sim.time
				}
				v = e.sim.verdict
			}
			e.wakeFromNightmare(true, tm, v)
		}
	}
	//: 敌人**受伤的唯一汇点**留痕（原版对应 `Combatant.take`，`unit.py:104`）。
	//:
	//: 为什么要有这一条：`HITENEMY`（机制直伤）、`SPLASH`（溅射）、普攻各有各的
	//: 痕迹，**总伤害对不上时无从下手**——三路加起来差 1,392 点，是"某一路多打了"
	//: 还是"同一个敌人被多打了一次"，只能靠一个**统一的**账本回答。
	//: 原版侧用同样的钩子（钩 `Combatant.take`）就能逐笔对。
	if traceOn && e.sim != nil && e.sim.time != nil && dealt > 0 {
		//: `src` 就是出手的干员（没有来源的机制伤害是 nil）。**必须带上**：
		//: 只记"这只敌人挨了多少"能定位到"哪一只不对"，记不到"谁打的那一下"——
		//: 而多出来的那一笔往往正是某一门干员**多出手了一次**。
		who := "(机制)"
		if src != nil {
			who = src.spec.Name
		}
		trace("DMGENEMY t=%.4f enemy=%s idx=%d src=%s amount=%.3f dealt=%.3f hp=%.3f",
			*e.sim.time, e.spec.Name, e.index, who, amount, dealt, e.hp)
	}
	if dealt > 0 && e.sim != nil {
		if src != nil && e.sim.verdict != nil && e.spec.LevelType == "BOSS" {
			if b := e.sim.bossTarget(e); b != nil && !b.frozen {
				b.effectiveHP = math.Max(0, e.hp)
				b.killedByPlayer = e.hp <= 0
			}
		}
		// 挨打的附加效果（原版 `_enemy_on_hit`）。放在 `take` 里而不是放在
		// 各个调用点上：普攻、技能、机制伤害都会走到这里，漏一个就是
		// "某一族效果静默不生效"。
		e.sim.onEnemyHit(e, src)
		if e.spec.P3RArmed != nil && *e.spec.P3RArmed && e.alive() && !e.isDowned() && isTypedPhysOrArtsDamage(dmgType) {
			if _, owned := getEnemyActState[act54EnemyState](e, act54ID); !owned && e.spec.P3RWeakMax != nil && *e.spec.P3RWeakMax > 0 && e.spec.P3RFallDuration != nil && *e.spec.P3RFallDuration > 0 {
				slot := "physical"
				if dmgType == "MAGIC" {
					slot = "magical"
				}
				if a, ok := e.spec.P3R[slot]; ok && a == act54AffinityWeak {
					e.weakDamage += dealt
					if e.weakDamage >= *e.spec.P3RWeakMax {
						e.weakDamage = 0
						e.applyDowned(*e.spec.P3RFallDuration)
					}
				}
			}
		}
		if e.sim.thumpy != nil && src != nil && dmgType == "PHYSICAL" {
			thumpyPhysical(e.sim.thumpy, src, e)
		}
		if len(registeredActivityBattleHooks) > 0 {
			var tm float64
			if e.sim.time != nil {
				tm = *e.sim.time
			}
			dispatchActivityOnEnemyDamagedTyped(e, dealt, dmgType, src, tm)
		}
		if len(operatorEnemyDamagedHooks) > 0 && e.sim.ops != nil {
			var tm float64
			if e.sim.time != nil {
				tm = *e.sim.time
			}
			for _, op := range *e.sim.ops {
				if op == nil || !op.alive() {
					continue
				}
				if dh, ok := operatorHandlerFor(op.spec.CharID).(EnemyDamagedHook); ok {
					dh.OnEnemyDamaged(op, e, dealt, dmgType, src, tm, e.sim.verdict)
				}
			}
		}
	}
	return dealt
}

// retreat 让这名干员**主动离场**（参照实现 `sim.py:2624-2635` 的 `retreat`）。
//
// 做的只有三件：打上 `retreated` 标记、清掉她的阻挡、**把血清零**。
//   - `leftAt`（离场时刻）由帧循环里那段「离场时刻」统一记——死亡与撤退
//     走**同一条**，不在这里重复记（重复记会让两种离场的口径各写一遍，迟早分叉）。
//   - 清 `blocking` 是**立即**的：她这一帧就不该再挡人。敌方的 `blockedBy` 不用在这里
//     遍历清理——`updateBlocking` 的第二段本来就有一条 `!b.alive() ⇒ blockedBy = nil`，
//     本帧稍后会走到。两处都做会在「谁负责清」上留下第二份实现。
//   - 血清零**参照实现是这么做的**（`op.hp = 0`）。独立复核逐个查过 5 个候选消费者，
//     它们都先判 `alive()` ⇒ 这一句**不是判决级**的；写它是为了与参照同形，
//     免得将来有人写一个不判 `alive` 的消费者，在「撤退后还剩一截血」上咬一口。
func (o *operator) retreat() {
	o.retreated = true
	if o.isSummon {
		o.clearBlockingTargets()
		o.removeSummonFromOnField()
	} else {
		o.blocking = nil
	}
	o.hp = 0
	o.hasRelocateOrigin = false
	if o.sim != nil && o.sim.enemies != nil {
		cancelAttractFrom(o, *o.sim.enemies)
	}
	if o.spec.CharID == chen3CharID && o.chen3State != nil {
		o.chen3State.CleanupOnExit()
	}
	if o.spec.CharID == wangCharID && o.wangState != nil {
		o.wangState.CleanupOnExit()
	}
	if o.wisdelState != nil {
		o.wisdelState.EndSkill()
		o.wisdelState.Wards = nil
		clear(o.wisdelState.MarkedEnemies)
	}
	if o.radianState != nil {
		o.radianState.CleanupOnExit(nil)
	}
	if o.isSummon && o.radianToken != nil {
		o.radianToken.CurrentHp = 0
		o.radianToken.BarrierHp = 0
		if o.owner != nil && o.owner.radianState != nil {
			o.owner.radianState.NotifyTokenRemoval(o.radianToken, nil)
		}
	}
	if o.lingState != nil {
		o.lingState.CleanupOnExit()
	}
	var tm float64
	var v *Verdict
	if o.sim != nil {
		if o.sim.time != nil {
			tm = *o.sim.time
		}
		v = o.sim.verdict
	}
	o.runExitCleanup(tm, v)
	if o.sim != nil {
		dispatchActivityOperatorExit(o, "retreat", o.sim, tm)
	}
}

// onFieldCount 数**此刻占着部署位**的在场单位权重之和（常规干员默认 1，召唤物按 deploySlots 计算）。
func onFieldCount(onField map[string]*operator) int {
	n := 0
	for _, o := range onField {
		n += operatorDeploySlots(o)
	}
	return n
}

// opOnFieldByName 按名字找人，**此刻在场的那一个优先**（撤退请求用）。
//
// 一个名字可能对应多个对象（同一干员的多次部署，见 `DeploySpec.Index` 的说明）。
// `onField` 按 `char_id` 记着「此刻在场的那个对象」（含已阵亡的，见它的声明），
// 所以先拿它认人；不在场上时退回到**最后一个**同名的对象——那个是最近一次部署的，
// 让「还没部署」「已经不在场」这两句诊断指向正确的对象。
//
// ⚠ **找不到返回 `nil`**（这一关没有这个人），由调用方决定怎么办——本仓的规矩是
// 「请求不是命令」，但**必须记一笔**，否则「请求发了没人接」与「没发请求」长得一样。
// （2026-09-29 之前这里叫 `findOpByName`：只取第一个同名的对象，重复部署的计划下会
// 取到**上一次**那条部署的对象 ⇒ 撤退请求被判成「已经不在场」而静默不撤。）
func opOnFieldByName(onField map[string]*operator, objs []*operator, name string) *operator {
	var last *operator
	for _, o := range objs {
		if o.spec.Name != name {
			continue
		}
		if cur, ok := onField[o.spec.CharID]; ok && cur == o {
			return o
		}
		last = o
	}
	return last
}

// nextDeploySeq 发一个"这一次部署"的身份号（见 `operator.deploySeq`）。
func (c *simCtx) nextDeploySeq() int {
	c.deploySeq++
	return c.deploySeq
}

// onEnemyHit 是一只敌人**挨了一次伤害**之后要发生的事（原版 `_enemy_on_hit`
// 里与蜕皮、受击加速有关的分支）。
func (c *simCtx) onEnemyHit(e *enemy, src *operator) {
	sp := &e.spec
	if sp.SpeedupMove > 0 && sp.SpeedupDuration > 0 && e.blockedBy == nil && c.time != nil && c.Now() >= e.speedReady {
		e.speedUntil = c.Now() + sp.SpeedupDuration
		e.speedReady = c.Now() + sp.SpeedupCooldown
	}
	// 明识形态记名：形态里**被我方打中**就把那位记下来（原版
	// `marked_ops.add(id(source))`）。机制造成的伤害没有来源，不记。
	//
	// ⚠ 这一条排在"蜕皮层满就整段 return"**之前**：两者是并列的两件事，
	// 蜕皮的层满了不该连带把记名也吞掉。
	if e.pm2Active && src != nil {
		if e.marked == nil {
			e.marked = map[int]bool{}
		}
		e.marked[src.deploySeq] = true
	}
	// ⚠ 整个判据只有一层：层满了就连病害都不再加（原版把加病害写在同一个
	// `if` 里，不是并列的两件事）。
	if sp.PhitCnt <= 0 || e.phitStacks >= sp.PhitMaxStack {
		return
	}
	e.phitHits++
	for e.phitHits >= sp.PhitCnt && e.phitStacks < sp.PhitMaxStack {
		e.phitHits -= sp.PhitCnt
		e.phitStacks++
		// 黑板里 atk/def/res/move 存的都是**增量**（攻防那几项是负数）
		sp.ATK += sp.PhitAtk
		sp.DEF += sp.PhitDef
		//: 改写类机制**没有可观测量**（记忆 e681022e）：RES 被改了多少，下游只能看到
		//: "伤害被顶到 5% 保底"这种间接信号，从下游反推必偏。
		//: 所以在这里把**改写前后**直接打出来——"RES 变负"这类事应该在这里就能看见。
		beforeRES := sp.RES
		sp.RES += sp.PhitRes
		c.Trace("PHITRES t=%.4f enemy=%s idx=%d stack=%d/%d before=%.2f delta=%.2f after=%.2f",
			c.Now(), sp.Name, e.index, e.phitStacks, sp.PhitMaxStack,
			beforeRES, sp.PhitRes, sp.RES)
		sp.MoveSpeed += sp.PhitMove
		c.Trace("PHIT t=%.4f name=%s 层=%d/%d atk=%.2f def=%.2f res=%.2f",
			c.Now(), sp.Name, e.phitStacks, sp.PhitMaxStack,
			sp.ATK, sp.DEF, sp.RES)
		// 原版还按 `phit_weight_cnt` 每 N 层重量等级 −1。Go 侧没有重量字段
		// （阻挡只看 block_cnt，位移那套不在本模拟器范围内），故不减——这
		// 一条是**已知边界**，写在 `docs/uncertainties.md` 的口径里。
	}
	// 加病害：被挡用 `PhitBlockPollut`、没被挡用 `PhitPollut`。
	//
	// ⚠ 两处分寸都不一样，别照抄击倒那一路：
	//   · 选**用量**看的是 `blocked_by is not None`（挡它的那位这一帧刚倒也算）；
	//   · 选**圆心**还要求那位**活着**（`_pollute_around` 1294 行），否则退回自己脚下。
	amount := sp.PhitPollut
	if e.blockedBy != nil {
		amount = sp.PhitBlockPollut
	}
	c.polluteFromEnemy(e, amount, 1.0)
}

// enterPm2 是"归来即入明识形态"（原版 `_enter_pm2`，`sim.py:4122-4151`）。
//
// 三条容易抄错的地方：
//
//  1. **触发条件是"有没有那三个量"**，不是"有没有重生"——`pm2_atk / pm2_move /
//     pm2_invincible` 全 0 就不进形态（原版 4229）。
//  2. 面板只改**一次**（`pm2_applied`）：反复乘会让攻击力指数衰减。攻击力用
//     乘法、抗性用加法、防御也走乘法——逐个照原文，别"统一"。
//  3. `attack_times = 2` 与 `apply_way = "RANGED"` 都**只在射程大于 0 时**才改
//     出手方式：近战那只连击两次仍然按近战结算。
func (c *simCtx) enterPm2(e *enemy, t float64) {
	sp := &e.spec
	if sp.Pm2Atk == 0 && sp.Pm2Move == 0 && sp.Pm2Invincible == 0 {
		return
	}
	e.pm2Active = true
	//: ⚠ 这两套改写（`phit_*` 蜕皮、`pm2_*` 归来）改的是**普通字段**，原版与 Go
	//: 都不产生任何可观测量，下游只能看到"伤害被顶到 5% 保底"这种间接信号。
	//: 拿间接信号反推"防御被改成了多少"是猜；所以在这里把**改写前后**直接打出来。
	c.Trace("PM2 t=%.4f name=%s 前 层=%d atk=%.2f def=%.2f res=%.2f",
		t, sp.Name, e.phitStacks, sp.ATK, sp.DEF, sp.RES)
	if !e.pm2Applied {
		e.pm2Applied = true
		beforeRES := sp.RES
		sp.ATK *= 1.0 + sp.Pm2Atk
		sp.DEF *= 1.0 + sp.Pm2Def
		sp.RES += sp.Pm2Res
		//: 与 `PM2 前/后` 同族，但**只有这一行**能回答"这次真的改了没有、改了多少"：
		//: 那两行在重复进入时照样打（`applied` 已是 true），于是"前后有差"
		//: 与"这一次改的"是两件事，混在一起就会把重复改写读成正常。
		c.Trace("PM2RES t=%.4f enemy=%s idx=%d applied_before=%t before=%.2f delta=%.2f after=%.2f",
			t, sp.Name, e.index, false, beforeRES, sp.Pm2Res, sp.RES)
		e.haste = 1.0 + sp.Pm2Move
		sp.AttackTimes = 2
		if sp.AttackRange > 0 {
			sp.ApplyWay = "RANGED"
		}
	}
	c.Trace("PM2 t=%.4f name=%s 后 层=%d atk=%.2f def=%.2f res=%.2f applied=%t",
		t, sp.Name, e.phitStacks, sp.ATK, sp.DEF, sp.RES, e.pm2Applied)
	if sp.Pm2Invincible > 0 {
		e.invincibleUntil = t + sp.Pm2Invincible
	}
}

func (c *simCtx) pollutionAt(x, y int) float64 {
	if c.farmland != nil {
		return c.farmland.ActualAt(x, y)
	}
	return 0
}

// pm2Tick 是明识形态的逐帧部分（原版 `_pm2_tick`，`sim.py:4044-4088`）。
//
// 两件事：**清水**开关（重新算防御与移速乘区）与**标记退场**（被记名的干员
// 离场时给脚下加病害）。
func (c *simCtx) pm2Tick(ctx mech.Ctx, t float64, ops []*operator) {
	// 场上所有活着的我方单位脚下的格子：泵站"水源地上有人"那一支要用它。
	// 每次投票现攒，不缓存——它是逐帧量（有人刚落地/刚倒下都会变）。
	allies := make([][2]int, 0, len(ops))
	for _, op := range ops {
		if op.alive() {
			allies = append(allies, [2]int{int(op.cell[0]), int(op.cell[1])})
		}
	}
	for _, e := range *c.enemies {
		if !e.pm2Active || e.hp <= 0 {
			continue
		}
		cx, cy := e.cell()
		// ---- 清水：站在病害值 0 的田地上，或在清澈泵站的射程里
		clean := false
		if ctx != nil {
			clean = c.mechanisms.IsClear(ctx, [2]int{cx, cy}, allies)
		}
		//: ⚠ 判据**只有"切换"这一支**（原版 `if clean != e.pm2_clean:`）。
		//: 曾经多写了一个 `|| !e.pm2Clean`，本意是"进去时先算一次"，实际效果是
		//: **只要不在清水里就每帧重算** —— 而重算是"从 `rebornDefBase` 覆盖"，
		//: 于是「蜕皮」每帧攒下的 `−50/层` 被逐帧冲掉（80 层本该 `350→−245`，
		//: 实测停在 `4000×0.3 − 50 = 1150`）。症状是**物理伤害被顶到 5% 保底**
		//: （`525.20 × 5% = 26.26`），一只 BOSS 因此整场打不死。
		//: 进去那一次不需要这里补：`enterPm2` 已经乘过 `(1 + Pm2Def)` 了。
		if threshold := e.spec.Pm2PollutThreshold; threshold > 0 {
			polluted := c.pollutionAt(cx, cy) >= threshold
			if polluted && !e.pm2Polluted && c.verdict != nil {
				c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "pm2_pollution_threshold", Who: e.spec.Name})
			}
			e.pm2Polluted = polluted
		}
		if clean != e.pm2Clean {
			e.pm2Clean = clean
			// 防御**从基准重算**，不是加减：清水能来回切，累乘会指数漂。
			e.spec.DEF = e.rebornDefBase *
				(1.0 + e.spec.Pm2Def + boolToFloat(clean, e.spec.Pm2CleanDef))
			// 移速乘区：清水时不加成（原版 4070）
			e.haste = 1 + e.spec.Pm2Move + boolToFloat(clean, e.spec.Pm2CleanMove)
			if clean {
				e.spec.RES += e.spec.Pm2CleanRes
			} else {
				e.spec.RES -= e.spec.Pm2CleanRes
			}
		}
		// ---- 标记退场：被它打过的干员里，已经不在场上的那些
		if len(e.marked) == 0 || e.spec.Pm2MarkPollut <= 0 {
			continue
		}
		stillHere := map[int]bool{}
		for _, op := range ops {
			if op.alive() {
				stillHere[op.deploySeq] = true
			}
		}
		for seq := range e.marked {
			if stillHere[seq] {
				continue
			}
			delete(e.marked, seq)
			// 只在**没被阻挡**时加（原版 4085 那一支）
			if e.blockedBy == nil {
				c.polluteFromEnemy(e, e.spec.Pm2MarkPollut, 1.0)
			}
		}
	}
}

func boolToFloat(b bool, v float64) float64 {
	if b {
		return v
	}
	return 0
}

// summonReborn 是重生期召唤的一"拍"（原版 `_summon_at`，`sim.py:4176-4184` 调用）。
//
// 召唤位置是**自己脚下那一格**（原文写的"1.0 边长正方形范围内随机位置"正好覆盖
// 脚下那格，本项目按可复现收口，不做随机）。
//
// ⚠ 路线按"哪一格出发"查表：召唤那一刻站在哪一格只有跑到才知道，Python 把
// 地图每一格的路线都算好随规格发来了。查不到就**当场拒跑**——绝不"随便给条
// 路"，那会让漏怪判定悄悄偏。
func (c *simCtx) summonReborn(e *enemy, i int, t float64, verdict *Verdict) {
	rs := e.spec.RebornSummons[i]
	if rs.Template == nil || rs.Count <= 0 {
		return
	}
	cx, cy := e.cell()
	key := strconv.Itoa(cx) + "," + strconv.Itoa(cy)
	points, ok := rs.Paths[key]
	if !ok {
		panic(fmt.Sprintf(
			"重生期召唤：%s 倒在 %s，而规格里没有这一格的路线——"+
				"这一份规格不能用，拒绝跑下去（宁可拒跑也不给一条错的路）",
			e.spec.Name, key))
	}
	pts := make([][2]float64, 0, len(points))
	for _, p := range points {
		pts = append(pts, [2]float64{p[0], p[1]})
	}
	legs := []LegSpec{{Kind: "walk", Points: pts, Length: legLength(pts)}}
	for n := 0; n < rs.Count; n++ {
		tmpl := *rs.Template
		tmpl.Legs = legs
		e2 := newEnemy(tmpl, c.nextEnemyIndex, [2]float64{float64(cx), float64(cy)}, c)
		c.nextEnemyIndex++
		*c.enemies = append(*c.enemies, e2)
		verdict.Events = append(verdict.Events,
			Event{T: t, Kind: "summon", Who: e2.spec.Name})
	}
}

// polluteFromEnemy 是原版 `_pollute_around`（`sim.py:1280-1303`）：在
// 「挡它的干员 / 它自己」脚下那一格半径 `radius` 内给田地加病害。
func (c *simCtx) polluteFromEnemy(e *enemy, amount float64, radius float64) float64 {
	if amount <= 0 {
		return 0
	}
	cx, cy := e.cell()
	if b := e.blockedBy; b != nil && b.alive() {
		// ⚠ 这一支原版用的是 `int(position)`（**截断**），与上面那支的
		// `e.cell()`（四舍五入）不是同一个口径——照抄，别"统一"。
		cx, cy = int(b.cell[0]), int(b.cell[1])
	}
	got := c.mechanisms.PolluteAround([2]int{cx, cy}, amount, radius)
	if got > 0 {
		c.Log("%s 蜕皮 → 田地病害 +%g 记入缓存", e.spec.Name, got)
	}
	return got
}

func (o *operator) take(amount float64) float64 {
	return o.takeWithMeta(amount, "", nil, 0)
}

// Roll once per eligible hit. Independent sources multiply the chances of taking damage.
func (o *operator) rollTalentDodge(dmgType string) bool {
	var p float64
	switch dmgType {
	case "PHYSICAL":
		p = o.spec.TalentDodgePhys
	case "MAGIC", "ARTS":
		p = o.spec.TalentDodgeArts
	default:
		return false
	}
	if o.dodgeGrantLeft > 0 {
		p = math.Max(0, p)
		p += (1 - p) * o.dodgeGrantProb
	}
	if p <= 0 {
		return false
	}
	var t float64
	var v *Verdict
	if o.sim != nil {
		v = o.sim.verdict
		if o.sim.time != nil {
			t = *o.sim.time
		}
	}
	if !o.probChance(p, "talent_dodge", t, v) {
		return false
	}
	if o.spec.CharID == f12yinID {
		if r, ok := getOperatorState[f12yinRuntime](o); ok && r.tremble > 0 {
			r.armed = true
		}
	}
	if v != nil {
		v.Events = append(v.Events, Event{T: t, Kind: "talent_dodge", Who: o.spec.Name})
	}
	return true
}

func (o *operator) takeWithMeta(amount float64, dmgType string, srcOp *operator, fromSkillSlot int) float64 {
	// Typed enemy skills can have no individual attacker (e.g. pollution).
	return o.takeHit(amount, dmgType, srcOp, fromSkillSlot, nil, srcOp == nil && (isTypedPhysOrArtsDamage(dmgType) || dmgType == "TRUE"))
}

func (o *operator) takeHit(amount float64, dmgType string, srcOp *operator, fromSkillSlot int, attacker *enemy, hostile bool) float64 {
	if o.imprisoned() {
		return 0
	}
	dmgType = canonicalDamageType(dmgType)
	if o.dozeTimer > 0 {
		return 0
	}
	amount = math.Max(0, amount)
	if dmgType != "LIFE_LOSS" {
		o.beforeUlpiaHit(amount)
	}
	if amount > 0 && o.rollTalentDodge(dmgType) {
		return 0
	}
	// 隐德来希（char_4010_etlchi）充盈天赋：触发后获得物理伤害减免
	if o.spec.CharID == "char_4010_etlchi" && o.entelechiaLowHPTrigger {
		resist := 0.1
		if o.spec.EntelechiaSource != nil && o.spec.EntelechiaSource.Talent2DamageResist > 0 {
			resist = o.spec.EntelechiaSource.Talent2DamageResist
		}
		amount *= 1 - resist
	}
	// 黍「百谷长青」：站在播种地块上的友方获得庇护（伤害减免）。
	// 地块效果是环境效果：施加者撤退后仍按地块结算（该口径登记在
	// `ShuRuntimeConfig.Unresolved`，只有行为证据能定死）。
	pProtect := o.sownProtect()
	bubbleOwner, bubbles, bubble := harukaBubbleFor(o)
	if bubble != nil && isTypedPhysOrArtsDamage(dmgType) {
		pProtect = max(pProtect, bubbles.effectiveShelter(bubbleOwner))
	}
	if o.sim != nil && o.sim.hasFlwr2 && isTypedPhysOrArtsDamage(dmgType) {
		pProtect = max(pProtect, flwr2Protection(o))
	}
	if p := pProtect; p > 0 {
		amount *= 1 - p
	}
	// 黍 Y 模组特性「受到的伤害减少 15%」：**只作用于黍自身承伤**。
	// 结构依据：这条住在 `operator_trait`（干员特性），特性主语就是该干员本人；
	// 描述没有写「使我方」或「使周围」，不扩散到友方。
	// 顺序：与地块庇护同一段、在**层数护盾之前**——护盾是按次数吃掉整笔，
	// 减伤放在护盾之后只会让"盾破那一笔"少算，不会让护盾少裂一层。
	if o.spec.CharID == shuCharID && o.shuState != nil && o.shuState.Config.TraitDamageResistance > 0 {
		amount *= 1 - o.shuState.Config.TraitDamageResistance
	}
	// 「层数护盾」：**次数制抵挡**，一层把这一下**整笔**吃掉（原版
	// `unit.py:613-620`，位置在屏障分支之前）。顺序是原版定的：先裂、先回血，
	// 再把这一下归零——所以"回血之后血量更高"是原版的语义，不是笔误。
	//
	// ⚠ 判据是 `amount > 0`：伤害本来就是 0 的那一下**不消耗层数**
	// （原版同一句）。漏掉这个条件会让护盾被"0 伤害"白白吃掉。
	if o.shieldLayers > 0 && amount > 0 {
		o.shieldLayers--
		o.shieldBreaks++
		amount = 0
		if o.shieldBreakHeal > 0 {
			o.hp = math.Min(o.maxHP(), o.hp+o.shieldBreakHeal)
		}
		if o.shieldBreakSP > 0 {
			o.sp = o.spClock.AddNumeric(o.sp, o.shieldBreakSP, math.Inf(1))
		}
		if traceOn && o.sim != nil {
			//: 这一族**没有别可观测量**：它把伤害变成 0，判决里只剩"谁活到最后"。
			//: 所以破裂点必须打痕迹——`tr02` 就是靠它认出"原版前三下没挨"的。
			trace("SHIELD t=%.4f op=%s break %d/%d heal=%.3f hp=%.3f",
				*o.sim.time, o.spec.Name, o.shieldLayers, o.shieldMaxLayers,
				o.shieldBreakHeal, o.hp)
		}
	}
	// 冻河 S1 衰减屏障吸收伤害
	if o.sim != nil && o.sim.objs != nil {
		for _, other := range *o.sim.objs {
			if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
				amount = other.tockaRuntime.AbsorbDamageWithBarrier(o, amount)
				break
			}
		}
	}
	// 机械师【生命方程】屏障吸收与超额防护
	owner := o
	if o.spec.CharID == mcnistTokenID {
		owner = o.owner
	}
	if owner != nil && owner.mcnistRuntime != nil {
		rt := owner.mcnistRuntime
		holder := &rt.OwnerBarrier
		if owner != o {
			holder = &rt.TokenBarrier
		}
		if holder.Barrier > 0 && amount > 0 {
			amount = rt.AbsorbDamageWithBarrier(o, amount)
			if holder.Barrier <= 0 && o.sim != nil && o.sim.enemies != nil {
				rt.CheckAndHandleS2BarrierBurst(owner == o, owner, *o.sim.enemies)
			}
		}
	}
	// 电弧 S1【律动线】屏障吸收伤害
	if o.spec.CharID == radianCharID && o.radianState != nil {
		amount = o.radianState.AbsorbOwnerDamage(amount)
	}
	if o.isSummon && o.radianToken != nil {
		amount = absorbRadianTokenDamage(o.radianToken, amount)
	}
	if im, ok := operatorHandlerFor(o.spec.CharID).(IncomingDamageModifier); ok {
		amount = math.Max(0, im.ModifyIncomingDamage(o, amount))
	}
	if o.spec.CharID != gladyCharID && o.sim != nil && o.sim.ops != nil && isAbyssalHunter(o) && isTypedPhysOrArtsDamage(dmgType) {
		for _, ally := range *o.sim.ops {
			if ally != nil && ally.spec.CharID == gladyCharID && ally.alive() {
				amount = (gladyHandler{}).ModifyIncomingDamageTyped(ally, amount, dmgType, nil, 0, nil)
				break
			}
		}
	}
	if tim, ok := operatorHandlerFor(o.spec.CharID).(TypedIncomingDamageModifier); ok {
		var ops []*operator
		var tm float64
		var v *Verdict
		if o.sim != nil {
			if o.sim.ops != nil {
				ops = *o.sim.ops
			}
			if o.sim.time != nil {
				tm = *o.sim.time
			}
			v = o.sim.verdict
		}
		amount = math.Max(0, tim.ModifyIncomingDamageTyped(o, amount, dmgType, ops, tm, v))
	}
	if o.formState != nil {
		amount = math.Max(0, o.formState.ModifyIncomingDamage(amount, dmgType))
	}
	// Dolris can save a lethal hit. Resolve her heal before clamping overkill.
	if amount > 0 && dmgType != "LIFE_LOSS" && o.sim != nil && o.sim.hasDolris {
		dolrisBeforeDamage(o)
	}
	before := o.hp
	dealt := math.Min(o.hp, amount)
	o.hurtWithMeta(dealt, dmgType, srcOp, fromSkillSlot)
	if hostile && bubble != nil && o.hp < before && o.alive() {
		bubble.damaged(bubbleOwner, bubbles, attacker)
	}
	return dealt
}

func (o *operator) beforeUlpiaHit(amount float64) {
	// 乌尔比安第一天赋「本性的坚守」：每次受到伤害时治疗自身
	if o.spec.CharID == ulpiaCharID && o.ulpiaState != nil && o.alive() {
		var tm float64
		var v *Verdict
		if o.sim != nil {
			if o.sim.time != nil {
				tm = *o.sim.time
			}
			v = o.sim.verdict
		}
		ulpiaTalent1OnHit(o, amount, tm, v)
	}
}

// hurt 是干员**受击入账的唯一入口**：扣血、累计承伤、阵亡留痕，一次做完。
//
// 为什么必须收成一个口子：`take()`（敌方普攻/技能打的）与 `DamageOperator()`
// （机制直伤，怀黍离的田地病害走这条）是两条互不相干的路。早先只有前者留痕，
// 于是"被机制打倒"的干员在判决里只剩一个数量、没有时刻——而**时刻**才是对拍
// 要看的量：HS-EX-8 第 2 手原版机械师 56.3s 倒、怒潮凛冬 70.3s 倒，Go 只报
// "阵亡 2"，看不出是谁先塌的，也就找不到那 21% 的输出缺口。
func (o *operator) hurt(dealt float64) {
	o.beforeUlpiaHit(dealt)
	if dealt > 0 && o.sim != nil && o.sim.hasDolris {
		dolrisBeforeDamage(o)
	}
	o.hurtWithMeta(dealt, "", nil, 0)
}

func (o *operator) hurtWithMeta(dealt float64, dmgType string, srcOp *operator, fromSkillSlot int) {
	if o.imprisoned() || dealt <= 0 {
		return
	}
	if sakikoTryPreventFatalDamage(o, dealt) {
		return
	}
	if o.hp-dealt <= 0 {
		if fh, ok := operatorHandlerFor(o.spec.CharID).(FatalDamageHook); ok {
			if fh.OnPreFatalDamage(o, dealt, dmgType, srcOp, fromSkillSlot) {
				return
			}
		} else if o.owner != nil {
			if fh, ok := operatorHandlerFor(o.owner.spec.CharID).(FatalDamageHook); ok {
				if fh.OnPreFatalDamage(o, dealt, dmgType, srcOp, fromSkillSlot) {
					return
				}
			}
		}
		if o.formState != nil {
			var tm float64
			var v *Verdict
			if o.sim != nil {
				if o.sim.time != nil {
					tm = *o.sim.time
				}
				v = o.sim.verdict
			}
			if o.formState.TryInterceptFatalDamage(o, dealt, tm, v) {
				return
			}
		}
	}
	hpBefore := o.hp
	o.hp = math.Max(0, o.hp-dealt)
	o.damageTaken += dealt
	if o.sim != nil && o.sim.verdict != nil && o.spec.MaxHP > 0 && dealt > 0 {
		v := o.sim.verdict
		if v.pressure == nil {
			v.pressure = make(map[string]float64)
		}
		v.pressure[o.spec.Name] += dealt / o.spec.MaxHP
	}
	if o.spec.CharID == fartthID && dmgType != "LIFE_LOSS" {
		if rt, ok := getOperatorState[fartthRuntime](o); ok {
			rt.remaining = rt.delay
		}
	}
	if o.alive() && o.blockCamo != nil {
		o.blockCamo.OnDamaged(o)
	}
	if !o.alive() && o.sim != nil && o.sim.enemies != nil {
		cancelAttractFrom(o, *o.sim.enemies)
	}
	// 赤刃明霄陈第二天赋「寒暑觉知」：受到伤害时重置未受伤计时；阵亡时即时清理场内剑气与沉默
	if o.spec.CharID == chen3CharID && o.chen3State != nil {
		if o.alive() {
			o.chen3State.OnDamageTaken()
		} else {
			o.chen3State.CleanupOnExit()
		}
	}
	// 电弧：同步当前血量或阵亡离场清理
	if o.spec.CharID == radianCharID && o.radianState != nil {
		if o.alive() {
			o.radianState.OwnerHp = o.hp
		} else {
			o.radianState.CleanupOnExit(nil)
		}
	}
	if o.isSummon && o.radianToken != nil {
		o.radianToken.CurrentHp = o.hp
		if !o.alive() && o.owner != nil && o.owner.radianState != nil {
			o.owner.radianState.NotifyTokenRemoval(o.radianToken, nil)
		}
	}
	// 令（char_2023_ling）：阵亡时清理技能状态与在场召唤物实例
	if o.spec.CharID == lingCharID && o.lingState != nil && !o.alive() {
		o.lingState.CleanupOnExit()
	}
	// 维什戴尔魂灵之影：同步生命并在阵亡时解除迷彩与在场记录
	if o.wisdelWard != nil {
		o.wisdelWard.HP = o.hp
		if !o.alive() {
			o.wisdelWard.Alive = false
			o.wisdelWard.HP = 0
		}
	}
	// 隐德来希第二天赋·重盈：生命低于 25% 时一次性回复最大生命比例，并在此后获得减伤（E2 解锁）
	if o.spec.CharID == "char_4010_etlchi" && !o.entelechiaLowHPTrigger && o.alive() {
		hpThreshold := 0.25
		healRatio := 0.5
		unlocked := true
		if o.spec.EntelechiaSource != nil {
			if o.spec.EntelechiaSource.Talent2HealRatio <= 0 {
				unlocked = false
			} else {
				if o.spec.EntelechiaSource.Talent2HPRatio > 0 {
					hpThreshold = o.spec.EntelechiaSource.Talent2HPRatio
				}
				healRatio = o.spec.EntelechiaSource.Talent2HealRatio
			}
		}
		if unlocked && o.hp/o.maxHP() <= hpThreshold {
			o.entelechiaLowHPTrigger = true
			o.heal(o.maxHP() * healRatio)
		}
	}
	if traceOn && o.sim != nil {
		// 每一笔都记：对拍要看的是**承伤曲线**，不是总量。原版那边三种来源
		// 各有明细（敌方普攻 / 敌方技能 / 田地病害）；两边总量相同而阵亡
		// 时刻差 6 秒时，只有曲线能指出是哪一路快了。
		trace("OPDMG t=%.4f op=%s dealt=%.3f cum=%.3f hp=%.3f",
			*o.sim.time, o.spec.Name, dealt, o.damageTaken, o.hp)
	}
	// 「圣山的祝福」：**受到致命伤害时不撤退**——免死一次、满血复活，并冻结
	// 自身若干秒（原版判在 `take()` 里，unit.py:643-650；分派到各调用方必然
	// 漏一处，而漏掉的那一处会让这个"免死一次"在某个伤害来源下悄悄失效——
	// 这一句是原版注释里的原话，也是它把判据放在掉血唯一入口的理由）。
	//
	// ⚠ 本条兑现的是"免死 + 满血复活 + 攻击范围内全体敌人冻结 + **自身冻结
	// N 秒**"。自身冻结（黑板 `freeze` → `blessing_self_freeze`）**是缴械**：
	// 原版 `_operators_attack` 的开头就有 `if op.freeze_timer > 0: continue`
	// （`sim.py:3978`），冻结期间**不出手**（但不动阻挡）。
	//
	// 漏掉它的症状**在 Go 的痕迹里完全看不见**——它不是"算错了一个数"，
	// 是"少了一道闸门"，所以只会表现为"某一门干员比原版多打了几次"。
	// HS-EX-8 第 3 手实测：圣聆初雪在 t=63.3 免死并自冻 4 秒，正好吃掉
	// 65.0 / 67.0 两次出手；Go 多打 2 笔 696 = 1,392 点，正好是总伤害残差。
	//: ⚠ 判据必须带 `!o.retreated`：`retreat()` 会把 `hp` 清零（见它自己的注释），
	//: 于是「`hp <= 0`」同时覆盖了**阵亡**与**主动撤退**两件事，
	//: 而免死只该救阵亡的人。口径与 `sim.go` 里那条**权威计数**
	//: （`if !o.alive() && !o.retreated { OperatorDeaths++ }`）同形。
	if !o.alive() && !o.retreated && !o.blessingUsed && o.spec.BlessingSave > 0 {
		o.blessingUsed = true
		o.hp = o.maxHP()
		// 空间查询留到**下一帧**兑现：掉血那一刻够不着地图（原版同理由，
		// sim.py:1065-1071：把空间查询塞进 `take()` 会让纯数值函数反向依赖
		// 整张地图）。差一帧，与原版同。
		o.blessingFreeze = o.spec.BlessingSave
		// 自冻结：取 `max`（原版 `unit.py:646` 就是 `max`），递减在 `skillTick`。
		if o.spec.BlessingSelfFreeze > 0 {
			o.freezeTimer = math.Max(o.freezeTimer, o.spec.BlessingSelfFreeze)
			o.freezeClock.Reset()
		}
		if traceOn && o.sim != nil {
			trace("BLESSING t=%.4f op=%s 免死→满血 %.1f（待冻结攻击范围内敌人 %.2fs；自冻结 %.2fs）",
				*o.sim.time, o.spec.Name, o.hp, o.spec.BlessingSave,
				o.spec.BlessingSelfFreeze)
		}
	}
	//: 同上：撤退过的人**不许被记成阵亡**（`retreat()` 把 `hp` 清零了）。
	if o.spec.CharID == tanyaCharID && dmgType != "LIFE_LOSS" && o.hp < hpBefore {
		tanyaAfterHPLoss(o)
	}
	o.finishDeath()
}

// Forced deaths bypass damage prevention but still need the same exit hooks.
func (o *operator) finishDeath() {
	if !o.alive() && !o.retreated && !o.deathLogged && o.sim != nil {
		if o.spec.CharID == wangCharID && o.wangState != nil {
			o.wangState.CleanupOnExit()
		}
		if o.isSummon {
			o.clearBlockingTargets()
			o.removeSummonFromOnField()
		}
		var tm float64
		if o.sim.time != nil {
			tm = *o.sim.time
		}
		o.runExitCleanup(tm, o.sim.verdict)
		dispatchActivityOperatorExit(o, "death", o.sim, tm)
		o.deathLogged = true
		if o.sim.verdict == nil {
			return
		}
		// 措辞照原版日志那一行：`阵亡（承受 N 伤害）`。
		o.sim.verdict.Events = append(o.sim.verdict.Events, Event{
			T: tm, Kind: "death",
			Who: fmt.Sprintf("%s（承受 %.0f 伤害）", o.spec.Name, o.damageTaken)})
	}
}

// blessingTick 兑现「圣山的祝福」欠下的那次"攻击范围内全体敌人冻结"
// （原版 `_blessing_tick`，sim.py:1065-1094）。
//
// 为什么欠一帧：免死发生在掉血那一刻（`hurt`），而那里够不着地图——原版的
// 理由一样（把空间查询塞进 `take()` 会让纯数值函数反向依赖整张地图）。
//
// 范围用的是**规格里那份归一化后的绝对格集合**（`spec.Range`，Python 侧
// `_range_of(op)` 同一来源），不是自己按射程重算一遍——重算就是第二套口径。
func blessingTick(ops []*operator, enemies []*enemy, t float64, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.blessingFreeze <= 0 || !op.alive() {
			continue
		}
		secs := op.blessingFreeze
		op.blessingFreeze = 0
		cells := make(map[[2]int]bool, len(op.spec.Range))
		for _, c := range op.spec.Range {
			cells[[2]int{c[0], c[1]}] = true
		}
		hit := 0
		for _, e := range enemies {
			if !e.alive() || e.leaked || e.offMap {
				continue
			}
			cx, cy := e.cell()
			if !cells[[2]int{cx, cy}] || e.spec.Immunities["frozenImmune"] {
				continue
			}
			// **取更大值**而不是覆盖：她已经冻着的敌人不该因为这次触发被缩短
			// （原版注释原话，与 `sluggish_timer` 的写法一致）。
			// 来源形别 = **友方**：这是干员天赋直接施加的冻结（见 `freezeFriendly`）。
			e.applyFreeze(secs, true)
			hit++
		}
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "mech",
			Who: fmt.Sprintf("%s 圣山的祝福触发：生命值回满，攻击范围内 %d 名敌人冻结 %gs",
				op.spec.Name, hit, secs)})
		if traceOn {
			trace("BLESSING-TICK t=%.4f op=%s secs=%.2f hit=%d", t, op.spec.Name, secs, hit)
		}
	}
}

// resolveDamage 伤害结算（`battle/damage.py:resolve_damage` 的最小子集）。
//
// 物理 `max(atk - def, atk × 5%)`；法术 `max(atk × (1 - res/100), atk × 5%)`，
// 但 `res >= 100` 是**免疫**，保底不覆盖它；真实伤害就是 `atk`。
// 此处只处理原有的技能与专属处理器闪避。干员天赋在 takeWithMeta 逐段抽样。
func resolveDamage(atk float64, damageType string, scale, defense, res,
	dodge float64) float64 {
	raw := atk * scale
	floor := raw * 0.05
	var dealt float64
	switch damageType {
	case "MAGIC", "ARTS":
		if res >= 100.0 {
			dealt = 0
		} else {
			eff := math.Min(100.0, math.Max(-100.0, res))
			dealt = raw * (100.0 - eff) / 100.0
			if dealt < floor {
				dealt = floor
			}
		}
	case "TRUE":
		dealt = raw
	default: // PHYSICAL
		dealt = raw - math.Max(0, defense)
		if dealt < floor {
			dealt = floor
		}
	}
	if damageType != "TRUE" && dodge > 0 {
		dealt *= 1.0 - math.Min(1.0, math.Max(0.0, dodge))
	}
	return dealt
}

// remnantRoute projects grid centres onto walk segments in travel order.
// Split at leg progress, not the nearest rounded cell (routes can loop).
// Never interpolate across teleports. Recent cells are nearest first.
func remnantRoute(e *enemy) (recent, upcoming [][2]int) {
	for i, leg := range e.spec.Legs {
		if leg.Kind != "walk" {
			continue
		}
		distance := 0.0
		for j := 1; j < len(leg.Points); j++ {
			a, b := leg.Points[j-1], leg.Points[j]
			dx, dy := b[0]-a[0], b[1]-a[1]
			length := math.Hypot(dx, dy)
			if length == 0 {
				continue
			}
			// Sampling every half tile finds the nearest integer centre for every
			// possible hit. Test exact perpendicular distance before accepting it.
			steps := int(math.Ceil(2 * length))
			for k := 0; k <= steps; k++ {
				u := float64(k) / float64(steps)
				c := [2]int{int(math.Round(a[0] + u*dx)), int(math.Round(a[1] + u*dy))}
				x, y := float64(c[0])-a[0], float64(c[1])-a[1]
				along := min(length, max(0.0, (x*dx+y*dy)/length))
				if math.Hypot(x-along*dx/length, y-along*dy/length) > positionTol {
					continue
				}
				dst := &upcoming
				if i < e.legIndex || i == e.legIndex && distance+along < e.legU {
					dst = &recent
				}
				if n := len(*dst); n == 0 || (*dst)[n-1] != c {
					*dst = append(*dst, c)
				}
			}
			distance += length
		}
	}
	for l, r := 0, len(recent)-1; l < r; l, r = l+1, r-1 {
		recent[l], recent[r] = recent[r], recent[l]
	}
	return recent, upcoming
}

func (c *simCtx) bossTarget(e *enemy) *bossTargetProgress {
	if c == nil || c.verdict == nil || e == nil || e.spec.LevelType != "BOSS" {
		return nil
	}
	v := c.verdict
	if v.bossTargets == nil {
		v.bossTargets = make(map[int]*bossTargetProgress)
	}
	if v.bossTargets[e.index] == nil {
		v.bossTargets[e.index] = &bossTargetProgress{maxHP: e.spec.HP, effectiveHP: e.spec.HP}
	}
	return v.bossTargets[e.index]
}

func (c *simCtx) markBossConditionalRebirth(e *enemy) {
	if b := c.bossTarget(e); b != nil {
		b.conditionalRebirth = true
	}
}

func (c *simCtx) markBossOnHitCounter(e *enemy) {
	if b := c.bossTarget(e); b != nil {
		b.onHitCounter = true
	}
}

func (c *simCtx) recordBossRebirth(e *enemy) {
	if b := c.bossTarget(e); b != nil && !b.frozen {
		b.rebirthCount++
		b.killedByPlayer = false
		b.effectiveHP = e.hp
		if b.rebirthCount >= 2 {
			c.markBossConditionalRebirth(e)
		}
	}
}

func (c *simCtx) freezeBossProgressBeforeExecution(e *enemy, timeoutPenalty bool) {
	if b := c.bossTarget(e); b != nil && !b.frozen {
		b.frozen = true
		b.timeoutPenalty = timeoutPenalty
	}
}

func countCurrentKills(enemies []*enemy) int {
	n := 0
	for _, e := range enemies {
		if e == nil || e.spec.EnemyID == larvaID || e.isNeutralAlly() || e.spec.NotCountInTotal {
			continue
		}
		if !e.alive() && !e.leaked && !e.pendingReborn() {
			n++
		}
	}
	return n
}

func countCoolingOps(objs []*operator, onField map[string]*operator, t float64) int {
	seen := make(map[string]bool, len(objs))
	n := 0
	for _, op := range objs {
		if op == nil || op.isSummon || op.spec.CharID == "" || seen[op.spec.CharID] {
			continue
		}
		if onField[op.spec.CharID] != nil {
			continue
		}
		if op.leftAt >= 0 && op.spec.RedeployTime > 0 && t < op.leftAt+op.spec.RedeployTime {
			seen[op.spec.CharID] = true
			n++
		}
	}
	return n
}

func appendActionTrace(v *Verdict, tr core.ActionTrace) {
	if v == nil {
		return
	}
	if n := len(v.ActionTraces); n > 0 {
		tr.CostDelta = tr.Cost - v.ActionTraces[n-1].Cost
	}
	v.ActionTraces = append(v.ActionTraces, tr)
}

// Flow valves are the only AuraHit targets. Their damage is expressed entirely
// as a fraction of maximum HP, so no device stat lookup or rounding is needed.
type flowValve struct {
	cell             [2]int
	hpRatio, buildAt float64
}

func (c *simCtx) hasValve(cell [2]int) bool {
	for _, v := range c.valves {
		if v.hpRatio > 0 && v.cell == cell {
			return true
		}
	}
	return false
}

func missingFarmlandAccess() error {
	return &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{{
		ID: "farmland.live", Status: "unimplemented", SourceID: string(mech.FarmlandID), Key: "field",
		Reason: "live farmland unavailable for valve and pollution mechanics",
	}}}
}

func (c *simCtx) tickValves(t float64) error {
	for i := range c.valves {
		v := &c.valves[i]
		if v.buildAt > 0 && t >= v.buildAt {
			if c.farmland != nil {
				c.farmland.Sever(v.cell[0], v.cell[1])
			}
			v.buildAt = 0
		}
	}
	for _, e := range *c.enemies {
		if e.spec.AuraHitRatio <= 0 || e.spec.AuraHitRadius <= 0 {
			continue
		}
		if !e.alive() || e.leaked || e.offMap || e.pendingReborn() {
			e.valveContacts = nil
			continue
		}
		for i := range c.valves {
			v := &c.valves[i]
			if v.hpRatio <= 0 || v.buildAt > 0 || math.Hypot(e.position[0]-float64(v.cell[0]), e.position[1]-float64(v.cell[1])) > e.spec.AuraHitRadius {
				delete(e.valveContacts, v.cell)
				continue
			}
			if e.valveContacts[v.cell] {
				continue
			}
			if e.valveContacts == nil {
				e.valveContacts = map[[2]int]bool{}
			}
			e.valveContacts[v.cell] = true
			v.hpRatio = math.Max(0, v.hpRatio-e.spec.AuraHitRatio)
			c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "valve_hit", Who: e.spec.Name})
			if v.hpRatio == 0 {
				if c.farmland != nil {
					c.farmland.Restore(v.cell[0], v.cell[1])
				}
				c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "valve_destroyed", Who: mechBlockerKey})
			}
		}
	}
	return nil
}

// Farmland already runs the single-center Drink clock. Own explicit
// multi-center attacks here, and explicit prose attacks outside farmland.
// Legacy specs without a target count retain their original clock.
func (c *simCtx) ownsProseSkill(s *SpawnSpec) bool {
	if s.SkillAtkTargets <= 0 || s.SkillAtkScalePhys == 0 && s.SkillAtkScaleMagic == 0 {
		return false
	}
	return s.SkillAtkTargets > 1 || c.spec == nil || len(c.spec.MechConfig[string(mech.FarmlandID)]) == 0
}

func (c *simCtx) tickProseSkills() error {
	for _, e := range *c.enemies {
		sp := &e.spec
		if !c.ownsProseSkill(sp) || !e.alive() || e.leaked || e.offMap || e.frozen() || blocksAbility(e.abnormalFlags()) {
			continue
		}
		wait := sp.SkillAtkInit
		if e.proseStarted {
			wait = sp.SkillAtkInterval
			if wait == 0 {
				wait = e.interval()
			}
		}
		frames, err := timing.SkillFrames(wait)
		if err != nil {
			return err
		}
		e.proseFrames++
		if e.proseFrames < frames {
			continue
		}
		e.proseFrames, e.proseStarted = 0, true
		ops := c.Operators()
		centers := make([][2]int, 0, min(len(ops), sp.SkillAtkTargets))
		for i := len(ops) - 1; i >= 0 && len(centers) < sp.SkillAtkTargets; i-- {
			op := ops[i]
			if op.Alive && op.HP > 0 && (!sp.SkillAtkGroundOnly || op.BlockCnt > 0) {
				centers = append(centers, op.Cell)
			}
		}
		if len(centers) == 0 {
			continue
		}
		c.PauseEnemy(e.index, c.EnemyWindup())
		polluted := c.pollutionAt(e.cell()) > 0
		offsets := [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		if sp.SkillAtkCross <= 0 {
			offsets = offsets[:1]
		}
		for _, center := range centers {
			for _, d := range offsets {
				cell := [2]int{center[0] + d[0], center[1] + d[1]}
				for _, op := range ops {
					if op.Alive && op.Cell == cell {
						c.HitOperator(op.Index, e.atk()*sp.SkillAtkScalePhys, "PHYSICAL")
						if polluted && sp.SkillAtkScaleMagic > 0 {
							c.HitOperator(op.Index, e.atk()*sp.SkillAtkScaleMagic, "MAGIC")
						}
						break
					}
				}
			}
			if polluted && sp.SkillAtkPollut > 0 {
				c.farmland.PolluteCell(center[0], center[1], sp.SkillAtkPollut)
			}
		}
	}
	return nil
}
