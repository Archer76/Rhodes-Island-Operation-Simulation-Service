// skill.go：技能的**状态机**（攒技力 / 能不能开 / 开多久 / 结束）。
//
// ## 为什么状态机在 Go、数值在 Python
//
// 原版把技能拆成两件事，这两件事的归属**不一样**：
//
//   - **数值**（开着的时候攻击力/攻速/伤害类型是多少）——由 Python 侧用原版
//     自己的读数函数算好，两套一起送过来（`OperatorSpec` 顶层那套 = 没开技能，
//     `Active` 那套 = 技能期间）。Go 一个数都不算。
//   - **状态机**（这一帧攒了多少技力、够不够开、还剩几秒）——**只能在 Go 跑**：
//     "够不够开"取决于战斗中发生的事（出手回复、受击回复、手动请求落在哪一帧），
//     事前算不出来。
//
// ## 与 `sim._skill_tick` 逐条对齐
//
// 帧内位置：**阻挡之后、我方出手之前**（`sim.py` 的 5. 技能）。排在这里是因为
// "刚攒满技力的那一帧就得算数"——晚一帧会让每一次开技都慢一个 dt，
// 而 dt=1/30 时一整局下来能差出好几次出手。
//
// 顺序与判据都照抄原版，包括两处**看起来不一致、但必须照抄**的上限：
//
//   - 攒技力（未开启）时上限是 `sp_cost × max(1, max_charge)`——可充能 N 次的
//     技能允许把 N 次的使用额度攒起来；
//   - 出手回复（`sp_per_attack` / `sp_per_hit`）时上限却是 `sp_cost`。
//
// 两处不一样是真的（`sim.py` 就是这么写的），"顺手统一"会让可充能技能的
// 技力条与手感同时变样。
package main

import (
	"fmt"
	"math"
	"os"
)

// 技力回复方式（与 `ak_tactic/operator/skill.py` 的 SP_* 同源）
const (
	spNone   = "PASSIVE"
	spAuto   = "INCREASE_WITH_TIME"
	spAttack = "INCREASE_WHEN_ATTACK"
	spHit    = "INCREASE_WHEN_TAKEN_DAMAGE"
)

// skillTick 每帧的技能结算（`BattleSimulator._skill_tick`，sim.py）。
//
// `cost` 是指针：回费类技能在**开启那一刻**直接给费用（原版 `_activate` 里
// `self.cost = min(self.max_cost, self.cost + gain)`）。
func skillTick(ops []*operator, dt, t float64, spec *Spec, cost *float64,
	verdict *Verdict) {
	skillTickMode(ops, dt, t, spec, cost, verdict, false)
}

func skillTickFrame(ops []*operator, t float64, spec *Spec, cost *float64, verdict *Verdict) {
	skillTickMode(ops, gameLogicDT, t, spec, cost, verdict, true)
}

func effectiveSPRate(op *operator, base float64) float64 {
	if m, ok := operatorHandlerFor(op.spec.CharID).(SPRateModifier); ok {
		return m.ModifySPRate(op, base)
	}
	return base
}

func skillTickMode(ops []*operator, dt, t float64, spec *Spec, cost *float64, verdict *Verdict, frameMode bool) {
	for _, op := range ops {
		if !op.alive() {
			continue
		}
		// 【冻结】按帧递减（原版 `sim.py:2038-2041`）。干员侧的冻结 = **缴械**、
		// **不动阻挡**，所以它有自己的字段，不能并进别的计时器。
		//
		// ⚠ 必须放在下面 `if sk == nil { continue }` **之前**：原版就在
		// `op.skill is None` 那道 continue 之前递减。放后面的话，**没带技能的
		// 干员被冻住就永远解不开**——而这类偏差在判决上完全看不出来。
		if op.freezeTimer > 0 {
			if frameMode {
				op.freezeTimer = op.freezeClock.StepTime(op.freezeTimer, -1)
				if op.freezeClock.TimeAtMost(0) {
					op.freezeTimer = 0
					op.freezeClock.Reset()
				}
			} else {
				op.freezeClock.Reset()
				op.freezeTimer = math.Max(0.0, op.freezeTimer-dt)
			}
		}
		if op.dozeTimer > 0 {
			if frameMode {
				op.dozeTimer = op.dozeClock.StepTime(op.dozeTimer, -1)
				if op.dozeClock.TimeAtMost(0) {
					op.dozeTimer = 0
					op.dozeClock.Reset()
				}
			} else {
				op.dozeClock.Reset()
				op.dozeTimer = math.Max(0.0, op.dozeTimer-dt)
			}
		}
		// 「每 N 秒获得 1 层护盾」（泥岩「沃土予身」）**与技能无关**，所以必须
		// 放在下面 `if sk == nil { continue }` **之前**——原版就是这么排的
		// （`sim.py:2042-2045`，注释里写明"放后面会让没带技能的泥岩整场不长护盾，
		// 而且是静默的"）。
		//
		// 满层时这一次"获得"**作废、计时照走不攒着**：正文只说"每 9 秒获得 1 层
		// （最多 3 层）"，没说满层挂起（原版 `_shield_tick` 的 while 循环同义）。
		if op.shieldInterval > 0 && op.shieldMaxLayers > 0 {
			if frameMode {
				op.shieldTimer = op.shieldClock.StepTime(op.shieldTimer, 1)
			} else {
				op.shieldClock.Reset()
				op.shieldTimer += dt
			}
			shieldDue := func() bool {
				if frameMode {
					return op.shieldClock.TimeAtLeast(op.shieldInterval)
				}
				return op.shieldTimer >= op.shieldInterval
			}
			for shieldDue() {
				if frameMode {
					op.shieldTimer = op.shieldClock.ConsumeTime(op.shieldInterval)
				} else {
					op.shieldTimer -= op.shieldInterval
				}
				if op.shieldLayers < op.shieldMaxLayers {
					op.shieldLayers++
					if traceOn && op.sim != nil {
						trace("SHIELD t=%.4f op=%s grant %d/%d", t, op.spec.Name,
							op.shieldLayers, op.shieldMaxLayers)
					}
				}
			}
		}
		sk := op.spec.Skill
		if sk == nil {
			continue
		}
		// 被动技能：部署即生效、不耗技力、永不关闭
		if sk.Passive {
			if !op.skillActive {
				activate(op, t, spec, cost, verdict, true)
			}
			continue
		}
		if op.skillActive {
			// 持续时间倒计时（无限持续减不完；提丰 S2 二次开启等运行时动态无限持续亦不倒计时；
			// 维什戴尔 S1 为攻击回复强击，duration=0 需持有一击直至下次出手后关闭）
			isWisdelS1 := op.spec.CharID == wisdelCharID && op.wisdelState != nil && op.wisdelState.Config.Slot == 1
			if !sk.Infinite && !math.IsInf(op.skillTimer, 1) && !isWisdelS1 {
				ended := false
				if frameMode {
					op.skillTimer = op.skillClock.StepTime(op.skillTimer, -1)
					ended = op.skillClock.TimeAtMost(0)
				} else {
					op.skillClock.Reset()
					op.skillTimer -= dt
					ended = op.skillTimer <= 0
				}
				if ended {
					deactivate(op)
					continue
				}
			}
			// 弹药类：打光就结束
			if (sk.Ammo > 0 ||
				(op.spec.CharID == typhonCharID && op.typhonRuntime != nil && op.typhonRuntime.Config.Slot == 3) ||
				(op.spec.CharID == wisdelCharID && op.wisdelState != nil && op.wisdelState.Config.Slot == 3)) && op.ammoLeft <= 0 {
				deactivate(op)
				continue
			}
			// 只有多充能技能在**开启期间**还继续攒技力
			if sk.MaxCharge > 1 && sk.SPType == spAuto {
				rate := effectiveSPRate(op, sk.Increment)
				if frameMode {
					op.sp = op.spClock.StepRate(op.sp, rate, sk.SPCost*float64(sk.MaxCharge))
				} else {
					op.spClock.Reset()
					op.sp = math.Min(sk.SPCost*float64(sk.MaxCharge), op.sp+rate*dt)
				}
			}
			op.skillReq = false
			continue
		}
		// 未开启：按回复方式攒技力（上限见文件头那两条）
		if sk.SPType == spAuto {
			rate := effectiveSPRate(op, sk.Increment)
			cap := sk.SPCost * math.Max(1, float64(sk.MaxCharge))
			if frameMode {
				op.sp = op.spClock.StepRate(op.sp, rate, cap)
			} else {
				op.spClock.Reset()
				op.sp = math.Min(cap, op.sp+rate*dt)
			}
		}
		ready := op.sp >= sk.SPCost
		if frameMode {
			ready = op.spClock.ReadyNumeric(op.sp, sk.SPCost)
		}
		want := op.skillReq || sk.AutoTrigger || op.autoSkill
		if sk.OncePerBattle && op.spCharges >= 1 {
			want = false
		}
		// 塔露拉 S1「照霎白夜」为自动触发强击技能（duration=-1），仅在出手时消费技力并对目标格所有地面敌人触发；
		// 塔露拉 S2「阂断骤雪」为受击触发多充能技能，不可因 SP 满而自动开技清零技力。
		if op.spec.CharID == oxiCharID && op.oxiRuntime != nil && op.oxiRuntime.Config != nil &&
			(op.oxiRuntime.Config.Slot == 1 || op.oxiRuntime.Config.Slot == 2) {
			want = false
		}
		// 歌蕾蒂娅 S1 只在下次攻击时消耗一层充能。
		if op.spec.CharID == gladyCharID {
			if rt, ok := getOperatorState[GladyRuntime](op); ok && rt.Config.Slot == 1 {
				want = false
			}
		}
		// 阿斯卡纶 S1「追袭」为强击类多充能技能，技力攒至 SPCost×MaxCharge，
		// 仅在出手时由 TryConsumeS1Attack 消耗一层充能并触发 2 连击。
		if op.spec.CharID == asclnCharID && op.asclnRuntime != nil && op.asclnRuntime.Config != nil && op.asclnRuntime.Config.Slot == 1 {
			want = false
		}
		// 隐德来希 S1「玫影觅迹」为攻击回复强击技能，仅在出手时消费技力并触发 2 连击。
		if op.spec.CharID == entelechiaCharID && op.entelechiaRuntime != nil && op.entelechiaRuntime.Slot == 1 {
			want = false
		}
		if ready && want && !op.imprisoned() && op.dozeTimer <= 0 {
			activate(op, t, spec, cost, verdict, false)
		}
		op.skillReq = false
	}
}

// activate 开技能（`sim._activate` 的**已移植子集**）。
//
// 原版在这里还顺手做了几件事（剑气、推击、锤击时刻表、屏障、闪避、生命上限
// 加成、击杀叠层、刚连射、换变体）——那些技能在规格生成时就被白名单挡住了
// （见 `ak_tactic/simgo/skills.py`），所以这里只做状态机那几件：
// 扣技力、记次数、定持续、装弹、回费。
func activate(op *operator, t float64, spec *Spec, cost *float64,
	verdict *Verdict, passive bool) {
	sk := op.spec.Skill
	if sk == nil || !op.alive() {
		return
	}
	if !passive {
		op.sp = op.spClock.SpendNumeric(op.sp, sk.SPCost)
	}
	op.skillClock.Reset()
	op.skillActive = true
	//: ★ **行使见证**（2026-09-24）：技能这条机制以前**没有任何运行期痕迹**——
	//: 规格里有没有 `skill` 键、模拟里有没有真开过，在输出上长得一模一样。
	//: 本仓的规矩是「行使判据必须是运行期计数」，所以这里打一行：
	//: 每开一次技能一行，`who` ＋ 花费 ＋ 时长/无限 ＋ 弹药数。
	//: 它同时是「加一名新干员不改判定逻辑」那条验收标准的度量工具——
	//: 新干员的技能只要真被走到，这一行就会出现。
	trace("SKILL t=%.4f op=%s activate sp_cost=%.1f duration=%.2f infinite=%t ammo=%d",
		t, op.spec.Name, sk.SPCost, sk.Duration, sk.Infinite, sk.Ammo)
	if sk.Infinite {
		op.skillTimer = math.Inf(1)
	} else {
		op.skillTimer = sk.Duration
	}
	op.ammoLeft = sk.Ammo
	if sa, ok := operatorHandlerFor(op.spec.CharID).(SkillActivator); ok {
		sa.OnSkillActivate(op, t, passive, verdict)
	}
	if op.blockCamo != nil {
		op.blockCamo.OnSkillActivate(op, passive, t)
	}
	// 冻河 S3 协同响应：持有 S3 标记的干员开启技能时触发加成与标记转移
	if op.sim != nil && op.sim.objs != nil {
		for _, other := range *op.sim.objs {
			if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
				other.tockaRuntime.HandleAllySkillActivated(op, other, *op.sim.objs)
				break
			}
		}
	}
	// 天赋「强击瓶专家」：**部署后首次开启技能时**，接下来 N 轮攻击的攻击力
	// 倍率提升。判据是"本局的第几次开技"，而 `spCharges` 在**下一行**才自增，
	// 所以这里读到的 0 就是首次（原版 `sim.py:2448` 同一位置、同一写法）。
	//
	// 每次开技都重置一遍也无妨——它只在 `== 0` 时触发，之后的技能不动它，
	// 剩余层数照常往下走（这正是原版的行为：层数是**跨技能**消耗的）。
	if op.spCharges == 0 && op.spec.PowerAttackCount > 0 {
		op.powerAttackLeft = float64(op.spec.PowerAttackCount)
	}
	op.spCharges++
	if op.formState != nil {
		op.formState.OnSkillActivate(op, t, verdict)
	}
	if sk.Displacement != nil {
		var enemies []*enemy
		if op.sim != nil && op.sim.enemies != nil {
			enemies = op.sim.operatorEnemies()
		}
		MechDispOnSkillActivate(op, sk.Displacement, "", nil, enemies, op.sim, nil, t, verdict)
	}
	// 技能给的生命上限（原版 `sim.py:2498` → `unit.py:947`）：
	// 「上限和当前血量一起涨」——`hp += 基准 × pct`，这里用绝对值反推：
	// `pct × 基准 = 新上限 − 基准`。少了这一句，"开技能翻倍生命上限"的干员
	// 会少一半血（HS-EX-8 第 3 手圣聆初雪：2058 就倒，原版到 4116）。
	if p := op.profile(); p != nil && p.MaxHP != nil {
		base := op.spec.MaxHP
		op.hp = math.Min(*p.MaxHP, op.hp+(*p.MaxHP-base))
	}
	// Heal once on activation, after any max-HP bonus; use the current cap.
	// This is own recovery, independent of ordinary ally-heal targeting rules.
	if sk.SelfHealMaxHPRatio > 0 {
		want := op.maxHP() * sk.SelfHealMaxHPRatio
		got := op.heal(want)
		trace("SELFHEAL t=%.4f op=%s ratio=%.4f got=%.3f hp=%.3f", t, op.spec.Name, sk.SelfHealMaxHPRatio, got, op.hp)
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "self_heal", Who: op.spec.Name, Heal: &HealEventDetail{Want: want, Got: got, HPAfter: op.hp, MaxHP: op.maxHP()}})
		}
	}
	if sk.CostGain != 0 && cost != nil && spec != nil {
		*cost = math.Min(spec.CostMax, *cost+sk.CostGain)
	}
	if verdict != nil {
		verdict.Events = append(verdict.Events,
			Event{T: t, Kind: "skill", Who: op.spec.Name})
	}
}

// deactivate 关技能（`sim._deactivate` 的已移植子集）：技力清零、状态归位。
//
// 原版还会清击杀叠层、闪避、屏障——那些都不在白名单里（拒跑），所以这里不写；
// 写了反而是给"以后接了它们"埋一个假的已完成状态。
func deactivate(op *operator) {
	op.skillClock.Reset()
	isLingS2 := op.spec.CharID == lingCharID && op.lingState != nil && op.lingState.Deployment.Config.Slot == 2
	if (op.spec.Skill == nil || op.spec.Skill.MaxCharge <= 1) && !isLingS2 {
		op.spClock.Reset()
		op.sp = 0
	}
	op.skillActive = false
	op.skillTimer = 0
	op.ammoLeft = 0
	if op.typhonRuntime != nil {
		op.typhonRuntime.LastSkillActive = false
		op.typhonRuntime.ResetT2PerSkill()
		if op.typhonRuntime.Config.Slot == 3 {
			op.typhonRuntime.S3RemainingAmmo = 0
		}
	}
	if op.mcnistRuntime != nil && (op.mcnistRuntime.Config.Slot == 1 || op.mcnistRuntime.Config.Slot == 2) {
		op.mcnistRuntime.AmmoRemaining = 0
		op.mcnistRuntime.S1Firing = false
	}
	if sd, ok := operatorHandlerFor(op.spec.CharID).(SkillDeactivator); ok {
		sd.OnSkillDeactivate(op)
	}
	if op.wisdelState != nil {
		op.wisdelState.EndSkill()
	}
	if op.blockCamo != nil {
		op.blockCamo.OnSkillDeactivate(op)
	}
	var deactT float64
	var deactVerdict *Verdict
	if op.sim != nil {
		if op.sim.time != nil {
			deactT = *op.sim.time
		}
		deactVerdict = op.sim.verdict
	}
	if op.spec.Skill != nil && op.spec.Skill.Displacement != nil {
		MechDispOnSkillDeactivate(op, op.spec.Skill.Displacement, deactT, deactVerdict)
	}
	if op.formState != nil {
		op.formState.OnSkillDeactivate(op, deactT, deactVerdict)
	}
	// 生命上限还原（原版 `revert_max_hp_bonus`，unit.py:956）：上限回到基准，
	// 当前血量按新上限夹一次——**不是**把涨上去那部分再扣掉。
	op.hp = math.Min(op.hp, op.spec.MaxHP)
}

// maxHP 这一刻的生命上限：技能开着且有值就用技能给的，否则用规格里的基准值。
//
// 凡是"夹血量 / 算血量比例"的地方都该走这里，而不是直接读 `spec.MaxHP`：
// 直接读会在技能期间把上限算小（回血夹在旧上限、血量比例偏高）。
func (o *operator) maxHP() float64 {
	base := o.spec.MaxHP
	if p := o.profile(); p != nil && p.MaxHP != nil {
		base = *p.MaxHP
	}
	// 黍「天有四时」：场上有三名不同职业干员时所有干员生命上限提高。
	if o.shuMaxHpPct != 0 {
		base *= 1 + o.shuMaxHpPct
	}
	base += o.ulpiaAuraMaxHP
	if mh, ok := operatorHandlerFor(o.spec.CharID).(MaxHPModifier); ok {
		base = mh.ModifyMaxHP(o, base)
	}
	if o.formState != nil {
		base = o.formState.ModifyMaxHP(o, base)
	}
	if o.blockCamo != nil && len(o.blockCamo.Config.ConditionalPanels) > 0 {
		var simOps []*operator
		var simEnemies []*enemy
		if o.sim != nil {
			if o.sim.ops != nil {
				simOps = *o.sim.ops
			}
			if o.sim.enemies != nil {
				simEnemies = o.sim.operatorEnemies()
			}
		}
		mods := EvalConditionalPanels(o, simOps, simEnemies, o.blockCamo)
		base = ApplyConditionalMaxHP(o, base, mods)
	}
	return base
}

// spOnAttack 出手回复的技力（`_operators_attack` 尾部）。
//
// **只在技能没开着的时候回**，且上限是 `sp_cost`（不是 `× max_charge`——
// 见文件头）。按"出手"算，不按打中几个目标算。
func spOnAttack(op *operator) {
	sk := op.spec.Skill
	if sk == nil || sk.Passive || op.skillActive {
		return
	}
	if sk.SPType != spAttack || sk.Increment == 0 {
		return
	}
	capSP := sk.SPCost
	if op.spec.CharID == sakikoCharID && op.sakikoState != nil && op.sakikoState.Slot == 1 {
		maxCharge := sk.MaxCharge
		if maxCharge <= 0 && op.spec.SakikoSource != nil {
			maxCharge = op.spec.SakikoSource.SkillMaxCharge
		}
		if maxCharge > 1 {
			capSP = sk.SPCost * float64(maxCharge)
		}
	}
	op.sp = op.spClock.AddNumeric(op.sp, sk.Increment, capSP)
}

// spOnHit 受击回复的技力（`_enemies_attack` 尾部）：这一下**真的掉血了**才回。
func spOnHit(op *operator, dealt float64) {
	sk := op.spec.Skill
	if dealt <= 0 || sk == nil || sk.Passive || op.skillActive {
		return
	}
	if sk.SPType != spHit || sk.Increment == 0 {
		return
	}
	op.sp = op.spClock.AddNumeric(op.sp, sk.Increment, sk.SPCost)
}

// Only legacy cell-only specs try a device before looking for an operator.
// A failed typed action is consumed once and never retargeted or queued.
func (ctx *simCtx) requestSkill(u SkillUseSpec, t float64) bool {
	switch u.Kind {
	case "device":
		return u.Operator == "" && u.DeployIndex == nil && dispatchActivityDeviceSkillUse(ctx, u.Cell, t)
	case "operator":
		if u.Operator == "" || u.DeployIndex == nil || *u.DeployIndex < 0 {
			return false
		}
	case "":
		if u.Operator != "" || u.DeployIndex != nil {
			return false
		}
		if dispatchActivityDeviceSkillUse(ctx, u.Cell, t) {
			return true
		}
	default:
		return false
	}
	matched := false
	for _, op := range *ctx.ops {
		if op == nil || !op.alive() {
			continue
		}
		if op.imprisoned() {
			continue
		}
		if u.Kind == "operator" && (op.deploymentRow == 0 || op.deploymentRow-1 != *u.DeployIndex || (op.spec.Name != u.Operator && op.spec.CharID != u.Operator)) {
			continue
		}
		if int(op.cell[0]) == u.Cell[0] && int(op.cell[1]) == u.Cell[1] {
			op.skillReq = true
			matched = true
		}
	}
	if matched {
		veenStopRequested(*ctx.ops)
	}
	return matched
}

// ---------------------------------------------------------------- 跟踪

// traceOn 打开逐帧跟踪（`RIOS_TRACE=1`）。
//
// 对拍分叉时唯一能定量的手段：判决只说"两边不一样"，而**哪一帧开始不一样**
// 得从逐帧读数里看。默认关，且只写 stderr——stdout 是协议通道，一个字都不能多。
//
// 为什么不做成协议里的一条命令：协议是给调用方用的，跟踪是给查错的人用的，
// 两者的生命周期不一样（这条查完就没人再跑，也没有版本兼容的负担）。
var traceOn = os.Getenv("RIOS_TRACE") == "1"

// tracePosName 只对**这一只敌人**逐帧打坐标（空 = 不打）。
//
// 为什么要单独一个开关：坐标是每帧每只一行，全开就是几万行，捞不出东西；
// 而"某只敌人推进得不一样"这类差异，**逐帧坐标比出手笔数早暴露得多**
// （出手是位置的结果，位置是第一手）。按名字筛而不是按下标：下标在排查时
// 要先反查名单，名字直接对应到看得见的那一只。
var tracePosName = os.Getenv("RIOS_TRACE_POS")

func trace(format string, args ...any) {
	if traceOn {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

// ---------------------------------------------------------------- 数值读数

// profile 是这一刻生效的那套数值：技能开着就是 `Active`，否则是顶层那套。
//
// 返回 nil = 用顶层字段（`spec.ATK` 那一族）。这样调用方写成
// `if p := op.profile(); p != nil { … } else { … }` 就能直接识别
// "技能开着没有"，不需要另立一个布尔量（两个状态源必然有一天不一致）。
func (o *operator) profile() *Profile {
	if o.skillActive && o.spec.Active != nil {
		return o.spec.Active
	}
	return nil
}

// atk 是这名干员**这一刻**的攻击力面板（原版 `OperatorUnit.current_atk()`）。
//
// 全场光环那一段**必须加成、不能在技能面板上连乘**：原版写的是
// `self.atk * (1 + 技能增益 + … + aura_atk_pct)`——光环的贡献是
// `self.atk × aura_atk_pct`，底子是**不含技能增益**的那个数。
// 写成 `p.ATK * (1 + aura)` 会多出一项 `p.ATK × 技能增益 × aura`，
// 技能一开就对不上（本次的关卡里技能恒关，所以那个错会**一直藏着**）。
func (o *operator) atk() float64 {
	base := o.spec.ATK
	if p := o.profile(); p != nil {
		base = p.ATK
	}
	res := base + o.spec.ATK*(o.auraAtkPct+o.shuAtkPct) + o.ulpiaAuraAtk + o.inspiredATK
	if am, ok := operatorHandlerFor(o.spec.CharID).(ATKModifier); ok {
		res = am.ModifyATK(o, res)
	}
	// 友方干员受冻河 S3 协同衰减攻击力加成
	if o.sim != nil && o.sim.objs != nil {
		for _, other := range *o.sim.objs {
			if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
				res += o.spec.ATK * other.tockaRuntime.OpAtkModifier(o)
				break
			}
		}
	}
	if o.formState != nil {
		res = o.formState.ModifyATK(o, res)
	}
	if o.blockCamo != nil && len(o.blockCamo.Config.ConditionalPanels) > 0 {
		var simOps []*operator
		var simEnemies []*enemy
		if o.sim != nil {
			if o.sim.ops != nil {
				simOps = *o.sim.ops
			}
			if o.sim.enemies != nil {
				simEnemies = o.sim.operatorEnemies()
			}
		}
		mods := EvalConditionalPanels(o, simOps, simEnemies, o.blockCamo)
		res = ApplyConditionalATK(o, res, mods)
	}
	return res
}

func (o *operator) defense() float64 {
	base := o.spec.DEF
	if p := o.profile(); p != nil {
		base = p.DEF
	}
	// 同 `atk()`：光环的底子是 `spec.DEF`，不是技能面板。
	res := base + o.spec.DEF*o.auraDefPct + o.inspiredDEF
	if dm, ok := operatorHandlerFor(o.spec.CharID).(DEFModifier); ok {
		res = dm.ModifyDEF(o, res)
	}
	if o.isSummon && o.radianToken != nil && o.owner != nil && o.owner.radianState != nil {
		st := o.owner.radianState
		if (o.owner.skillActive || st.SkillActive) && st.Deployment.Config.Slot == 1 {
			res += base * st.Deployment.Config.S1DefBuff
		}
	}
	if o.elemDefDown != 0 {
		res = math.Max(0, res-o.elemDefDown)
	}
	if o.formState != nil {
		res = o.formState.ModifyDEF(o, res)
	}
	if o.blockCamo != nil && len(o.blockCamo.Config.ConditionalPanels) > 0 {
		var simOps []*operator
		var simEnemies []*enemy
		if o.sim != nil {
			if o.sim.ops != nil {
				simOps = *o.sim.ops
			}
			if o.sim.enemies != nil {
				simEnemies = o.sim.operatorEnemies()
			}
		}
		mods := EvalConditionalPanels(o, simOps, simEnemies, o.blockCamo)
		res = ApplyConditionalDEF(o, res, mods)
	}
	return res
}

func (o *operator) res() float64 {
	base := o.spec.RES
	if p := o.profile(); p != nil {
		base = p.RES
	}
	if rm, ok := operatorHandlerFor(o.spec.CharID).(RESModifier); ok {
		base = rm.ModifyRES(o, base)
	}
	if o.elemResDown != 0 {
		base -= o.elemResDown
	}
	if o.formState != nil {
		base = o.formState.ModifyRES(o, base)
	}
	return base
}

// tauntLevel 返回这名干员当前的嘲讽等级（默认为 0，含伏击客基础 -1 与技能/天赋/友方增益加成）。
func (o *operator) tauntLevel() float64 {
	if o == nil {
		return 0
	}
	tl := 0.0
	if tm, ok := operatorHandlerFor(o.spec.CharID).(TauntLevelModifier); ok {
		tl = tm.ModifyTauntLevel(o, tl)
	}
	if len(operatorAllyTauntProviders) > 0 && o.sim != nil && o.sim.ops != nil {
		for _, provider := range *o.sim.ops {
			if provider == nil || !provider.alive() {
				continue
			}
			if tp, ok := operatorHandlerFor(provider.spec.CharID).(AllyTauntLevelProvider); ok {
				tl += tp.AllyTauntDeltaFor(provider, o)
			}
		}
	}
	return tl
}

// Only skill and handler overrides enter resolveDamage. Talent dodge rolls in takeWithMeta.
func (o *operator) dodgeVs(damageType string) float64 {
	if damageType == "ARTS" {
		damageType = "MAGIC"
	}
	if dv, ok := operatorHandlerFor(o.spec.CharID).(DodgeOverride); ok {
		if d, hit := dv.DodgeVs(o, damageType); hit {
			return d
		}
	}
	skillDodge := 0.0
	if p := o.profile(); p != nil {
		if damageType == "MAGIC" {
			skillDodge = p.DodgeArts
		} else {
			skillDodge = p.DodgePhys
		}
	}
	return skillDodge
}

func (o *operator) interval() float64 {
	if o.spec.EnemyCountAttackSpeed != nil {
		panic("敌数攻速必须使用显式实时场景intervalForEnemies")
	}
	extraAspd := o.shuAspd
	if b := o.elemAspdBonus(); b != 0 {
		extraAspd += b
	}
	if o.formState != nil {
		extraAspd += o.formState.ExtraASPDFor(o)
	}
	// 友方干员受冻河 S2 协同攻速加成
	if o.sim != nil && o.sim.objs != nil {
		for _, other := range *o.sim.objs {
			if other != nil && other.spec.CharID == tockaCharID && other.tockaRuntime != nil {
				if aspd := other.tockaRuntime.OpAspdModifier(o); aspd != 0 {
					extraAspd += aspd
				}
				break
			}
		}
	}
	var interval float64
	timing := o.spec.AttackTiming
	if p := o.profile(); p != nil && p.AttackTiming != nil {
		timing = p.AttackTiming
	}
	bm, hasBM := operatorHandlerFor(o.spec.CharID).(BaseAttackTimeModifier)
	if timing != nil && (o.spec.AttackSpeedWhenFree != 0 || o.spec.HPAttackSpeed != nil || extraAspd != 0 || hasBM) {
		baseTime := timing.BaseAttackTime
		if hasBM {
			baseTime = bm.ModifyBaseAttackTime(o, baseTime)
		}
		adjTiming := AttackTimingSpec{BaseAttackTime: baseTime, ASPD: timing.ASPD}
		interval = timingInterval(&adjTiming, o.freeAttackSpeed()+o.hpAttackSpeed()+extraAspd)
	} else {
		if p := o.profile(); p != nil {
			interval = p.Interval
		} else {
			interval = o.spec.AttackInterval
		}
		if hasBM {
			interval = bm.ModifyBaseAttackTime(o, interval)
		}
		if extraAspd != 0 {
			interval *= 100 / clampASPD(100+extraAspd)
		}
	}
	if im, ok := operatorHandlerFor(o.spec.CharID).(IntervalModifier); ok {
		interval = im.ModifyInterval(o, interval)
	}
	if o.blockCamo != nil && len(o.blockCamo.Config.ConditionalPanels) > 0 {
		var simOps []*operator
		var simEnemies []*enemy
		if o.sim != nil {
			if o.sim.ops != nil {
				simOps = *o.sim.ops
			}
			if o.sim.enemies != nil {
				simEnemies = o.sim.operatorEnemies()
			}
		}
		mods := EvalConditionalPanels(o, simOps, simEnemies, o.blockCamo)
		interval = ApplyConditionalInterval(o, interval, mods)
	}
	return interval
}

func (o *operator) damageType() string {
	if dt, ok := operatorHandlerFor(o.spec.CharID).(DamageTypeOverride); ok {
		if typ, hit := dt.DamageType(o); hit {
			return typ
		}
	}
	if o.formState != nil {
		if typ, ok := o.formState.OverrideDamageType(); ok {
			return typ
		}
	}
	if p := o.profile(); p != nil {
		return p.DamageType
	}
	return o.spec.DamageType
}

func (o *operator) maxTarget() int {
	if mt, ok := operatorHandlerFor(o.spec.CharID).(MaxTargetOverride); ok {
		if n, hit := mt.MaxTarget(o); hit {
			return n
		}
	}
	if p := o.profile(); p != nil && p.MaxTarget > 0 {
		return p.MaxTarget
	}
	//: ---- 特性「同时攻击阻挡的所有敌人」（泡普卡）----
	//:
	//: 一次出手打**她自己挡住的全部**敌人。⚠ 不是「范围内所有人」：
	//: 从范围里挑（`pickTargets` 的第二个循环）会让没被挡住的过路敌人也挨一发。
	//:
	//: ⚠ 只在她**真的挡住两个以上**时才放宽（`n > 1`）：`n` 取 0 会让
	//: `pickTargets` 空手而归 ⇒ 这位干员在没挡住人的时候**一次都不出手**；
	//: 而「没挡住人的近战打不到人」看起来与「机制没接」一模一样。
	if o.spec.AttacksAllBlocked || (o.formState != nil && o.formState.AttacksAllBlocked()) {
		if n := len(o.blocking); n > 1 {
			return n
		}
	}
	return 1
}

// atkScale / hitCount / finalHitScale 是"这一击怎么打"的三个数；
// 没有技能（或没开）时是 1 / 1 / 无。
func (o *operator) atkScale() float64 {
	if as, ok := operatorHandlerFor(o.spec.CharID).(AtkScaleOverride); ok {
		if scale, hit := as.AtkScale(o); hit {
			return scale
		}
	}
	if p := o.profile(); p != nil {
		return p.AtkScale
	}
	return 1.0
}

func (o *operator) hitCount() int {
	if hc, ok := operatorHandlerFor(o.spec.CharID).(HitCountOverride); ok {
		if n, hit := hc.HitCount(o); hit {
			return n
		}
	}
	if p := o.profile(); p != nil && p.HitCount > 0 {
		return p.HitCount
	}
	return 1
}

// finalHitScale 的"有没有"看**指针是不是 nil**，不看数值——理由见 `Profile`
// 里那个字段的注释（`null` 会变成 0，而 0 倍率是一记 0 伤害）。
func (o *operator) finalHitScale() (float64, bool) {
	if p := o.profile(); p != nil && p.FinalHitScale != nil {
		return *p.FinalHitScale, true
	}
	return 0, false
}
