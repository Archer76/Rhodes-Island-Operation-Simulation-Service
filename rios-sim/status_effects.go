package main

import (
	"math"

	"rios-sim/num"
)

// --- Resist ---

// 【抵抗】与「可抵抗状态」的时长／触发口径。
//
// 判据出处：PRTS `可抵抗状态` 页（2026-09-19 抓取，原文）：
//
//	「明日方舟中的每个Buff数据都自带一个名为'抵抗耐性'（statusResistable）的属性，
//	  它有三种类型：不可抵抗（默认）、可抵抗和自动识别。」
//	「当一个Buff的'抵抗耐性'被设置为可抵抗时，会根据干员的'可抵抗状态生效时间倍率
//	  （ONE_MINUS_STATUS_RESISTANCE）'数值来加速自身剩余持续时间的流逝速度。」
//	「当前的持续时间流逝速度倍率 = 1 / 可抵抗状态生效时间倍率
//	  状态实际持续时间 = 原持续时间 × 可抵抗状态生效时间倍率」
//	「减半效果为令可抵抗状态生效时间倍率 × 0.5（最终乘算），同名效果取最高」
//	「因其本质为加速特定状态的持续时间流逝速度，因此会令被抵抗的状态**更频繁触发其
//	  定时触发的效果**（例如'每秒受到一次法术伤害'在抵抗的作用下会变为'每0.5秒受到
//	  一次法术伤害'）；**站内标注为固定的触发间隔不会受可抵抗状态生效时间倍率影响**」
//
// ⚠ 最容易写错的一点：抵抗**不是**"把持续时间一次性砍一半"，而是把计时器的**流逝
// 速度**乘以 `1/倍率`。两者对"还剩多久"等价（`t×(1/f)×f = t`），但对**定时触发的
// 效果**完全不等价——每秒结一次的持续伤害在抵抗下变成每 0.5 秒结一次，**总伤害翻倍**。
// 按"砍一半"实现，这一路会静默丢掉，而且丢得看不出来（时长是对的）。
//
// ⚠ 另一条要落到数据上的：页里区分了"定时触发"与"**固定**触发间隔"。后者**不受**
// 影响。所以本文件只给公式，**哪一条是固定间隔是数据问题**，不许在这里一刀切。

// resistNone 是"没有抵抗"时的可抵抗状态生效时间倍率（原值 1.0）。
const resistNone = 1.0

// resistHalf 是「抵抗」这条本身给出的倍率：令生效时间倍率 ×0.5（最终乘算）。
//
// 于是"持续 10 秒的晕眩"在抵抗下实际是 5 秒；同时它的定时触发的效果间隔也减半。
const resistHalf = 0.5

// resistFactor 按「同名效果取最高」合成两个来源的倍率。
//
// 倍率**越小抵抗越强**（1.0 = 没抵抗，0.5 = 减半），所以"取最高"在数值上就是取小。
// 非正值不是合法游戏值（那意味着状态瞬间结束），这里按"没有抵抗"处理——
// 保守方向：宁可让状态按原时长走，也不要让它瞬间消失。
func resistFactor(a, b float64) float64 {
	if a <= 0 {
		a = resistNone
	}
	if b <= 0 {
		b = resistNone
	}
	return math.Min(a, b)
}

// resistedDuration 是「状态实际持续时间」= 原持续时间 × 生效时间倍率。
//
// 同时就是**定时触发效果的间隔**：页里那句"每秒受到一次法术伤害…变为每 0.5 秒"
// 走的就是这个式子。所以本函数有两个消费点，别只接计时器那一头。
func resistedDuration(base, factor float64) float64 {
	if factor <= 0 {
		factor = resistNone
	}
	if base <= 0 {
		return 0
	}
	return base * factor
}

// advanceStatus 按"加速流逝"推进一个状态计时器，返回推进后的剩余秒数。
//
// 没有抵抗（倍率 1.0）时每帧扣 `dt`；倍率 0.5 时每帧扣 `2×dt`
// （页里的例子：「该晕眩Buff将每帧减少 2/30 秒的剩余持续时间，而非原本的 1/30 秒」）。
//
// ⚠ 调用点必须是**逐帧**推进的那一处（主循环里那一串 `math.Max(0, x-dt)`），
// 不是"施加时把时长改小"——后者是上面说的那个错法。
func advanceStatus(left, dt, factor float64) float64 {
	if factor <= 0 {
		factor = resistNone
	}
	return math.Max(0.0, left-dt/factor)
}

// palsyDecayInterval 是「拥有抵抗的单位每 5 秒流失 1 层」在抵抗下的实际间隔。
//
// ⚠ 这一条是**推导**不是引用：PRTS 只写了"每 5 秒流失 1 层"，没有直接写抵抗下的秒数。
// 推导依据是同页那句"加速流逝 ⇒ 更频繁触发定时效果"，照同一式子得 5 × 倍率 = 2.5 秒。
// 口径若被裁定成别的，只改这里。
func palsyDecayInterval(base, factor float64) float64 {
	if base <= 0 {
		base = 5.0
	}
	return resistedDuration(base, factor)
}

// --- Refraction ---

// 折射（术语 `ba.refraction`）——**敌人侧独有**的状态层。
//
// ── 取证（2026-09-20，取自 `data/enemydb.sqlite` 的游戏自身数据）──
// 敌人库里有 17 行提到折射，跨 `enemy.ability` / `enemy_level.talent` / `description` /
// `params` / `explicit_params`。三条最关键：
//   · **深池暗影术师 / 队长**（`enemy_level.talent`）：
//     「不会攻击飞行单位<br>折射：**法术抗性增加70**（**可被沉默**）」
//   · **假想敌：镜膜**（`enemy_level.talent`）：
//     「{{术语|ba.refraction|折射}}<br>最大生命值+100%（受{{异常效果|沉默}}影响后失效，**无法恢复**）」
//   · **愤怒的守墓石像 / 深池方阵战士 / 方阵指挥官 / 伙友卫队**：只以 `{{术语|ba.refraction|折射}}`
//     引用（术语，即**命名空间 `ba.refraction`**），各自的天赋正文另说效果。
//
// ── ⚠ 由此推翻了词典 tooltip 的判读 ──
// 词典（`docs/mechanics-dictionary.md:60`）写「折射 = 生效时，法术抗性+70」——
// 那只是**深池术师那一个载体**的效果。折射本身是个**状态/术语**：
//   **它生效时做什么，由载体的天赋正文决定**（术师给 RES，镜膜给最大生命值）。
// ⇒ 所以本层**只建状态，不建"+70"**：`+70` 是**实例**，必须由调用方连同它的量一起给出。
//   把 70 写成常量，就等于把"按键名猜语义"写进了内核（记忆 `db214eb4` 那条纪律）。
//
// ── 另一条取证出来的性质：**可被沉默** ──
// 术师那条明写「（可被沉默）」；镜膜那条明写「受沉默影响后失效，**无法恢复**」。
// ⇒ **两种载体在"沉默之后能不能回来"上不同**，而这一点本层**不许替它们决定**：
//   模式由调用方给出（`refractionMode`），本层只负责按模式执行。
//   术师那条**只写了"可被沉默"、没写沉默结束后是否恢复**——那是**未取证**的，
//   所以这里既不当"会恢复"也不当"锁死"，而是让调用方显式选。
//
// ── 与异常效果的关系 ──
// PRTS `异常效果` 权威页（客户端 2.7.61，43 异常效果 + 2 占位 + 2 异常组合 + 9 种抗性）
// 里**没有"折射"**（本仓已抓的 raw 全文零命中）⇒ 它**不是**异常效果，
// 与脆弱、迷彩、元素脆弱同类：**Buff/特殊逻辑层**的东西。所以它不进 `abnormalFlag`。

// refractionMode 说明"被沉默之后会怎样"——两种载体实测不同，故必须显式给。
type refractionMode uint8

const (
	//: 沉默结束后恢复（**未取证**的默认档：术师那条只写了「可被沉默」）
	refractionSilenceRecovers refractionMode = iota
	//: 沉默后**永久失效、无法恢复**（镜膜那条明写「无法恢复」）
	refractionSilenceLatches
)

// refractionState 是"这一只**这一刻**的折射"。
//
// 三件事分开存，别合成一个布尔：
//
//	· `Active`——身上有没有这个状态（由天赋/机制置位）；
//	· `Silenced`——当前是否被沉默（**这也是折射"可被沉默"那条的落点**）；
//	· `Latched`——已经因沉默**永久失效**（只有 `refractionSilenceLatches` 会置它）。
//
// ⚠ 合成一个布尔的话，「被沉默所以暂时不生效」与「已经永久失效」就再也分不开——
// 而那正好是术师与镜膜的差别（记忆 `a312e69c`：判据要拆到"每种失配只可能有一个原因"）。
type refractionState struct {
	Active   bool
	Silenced bool
	Latched  bool
	Mode     refractionMode
}

// Set 置位/清除这个状态。
//
// ⚠ 已 `Latched` 时**置位无效**——镜膜那条写的是「无法恢复」，
// 所以"再给一次折射"也不能把它救回来。这一条是本层唯一会"吃掉输入"的地方，
// 故写成显式分支而不是靠调用方自觉。
func (r *refractionState) Set(active bool) {
	if !active {
		r.Active = false
		return
	}
	if r.Latched {
		return
	}
	r.Active = true
}

// Silence 施加/解除沉默。
//
// 镜膜模式下，**一旦被沉默就锁定**（此后即使解除沉默、甚至重新置位也不生效）。
func (r *refractionState) Silence(on bool) {
	r.Silenced = on
	if on && r.Mode == refractionSilenceLatches {
		r.Latched = true
	}
}

// Effective 是这一只**这一刻**的折射是否真的在起作用。
func (r *refractionState) Effective() bool {
	return r.Active && !r.Silenced && !r.Latched
}

// ApplyResistance 是"折射落到法术抗性上"这一种**用法**（深池术师那条）。
//
// ★ `delta` 必须由调用方给：`+70` 是**那个载体的实例**，不是折射的定义。
// 换成镜膜，落点就不是抗性而是最大生命值——那时该走它自己的消费点，不该来这里。
// 本函数刻意不引用任何常量：一旦这里出现字面量 70，就等于把"按键名猜语义"写进了内核。
func (r *refractionState) ApplyResistance(base, delta float64) float64 {
	if !r.Effective() {
		return base
	}
	return base + delta
}

// TraceRefraction 打一行 `REFRACT` 痕迹。
//
// 为什么折射也要留痕：它是**动态状态**，而它的效果落在**别的字段的读取**上
// （抗性、最大生命值），所以"折射生效/失效"这件事在伤害与血量痕迹里**看不出来**——
// 只能看到"这一笔怎么算得不一样了"（记忆 `e681022e` 那一类）。
// ⚠ `eff` 与 `active` 分开报：`active=true eff=false` 就是"被沉默吃掉了"，
// 这两列混在一起时，"沉默生效了"与"折射本来就没给"无法区分。
func TraceRefraction(t float64, who string, r refractionState, delta, base, got float64) {
	if !r.Active && !r.Latched {
		return // 完全没有折射的敌人不产生噪声
	}
	trace("REFRACT t=%.4f enemy=%s active=%t silenced=%t latched=%t eff=%t delta=%.2f base=%.2f got=%.2f",
		t, who, r.Active, r.Silenced, r.Latched, r.Effective(), delta, base, got)
}

// --- Stealth ---

// 可选性（隐匿 / 迷彩 / 无法选择类效果）——**这一层原先在 Go 里不存在**。
//
// ── 取证（2026-09-19，PRTS `异常效果` 页 raw wikitext，客户端 2.7.61）──
//   · 隐匿 = `INVISIBLE(9)`：「无法被不同阵营选中（属于**无法选择**类效果）」
//     并且原文明确：「*隐匿与"阻挡时解除"没有直接关系，该机制通常由其他效果实现*」
//     ⇒ 词典 tooltip 那句「不阻挡时不成为敌方攻击目标」**不是**它的定义（本文件按原文实现）。
//   · 迷彩 = `CAMOUFLAGE(17)`：「无法被对立阵营的**部分能力和部分弹道**选中；会因隐匿免疫而失效，
//     但在因隐匿免疫而失效的情况下依旧能被检测到」
//     「※由特殊逻辑实现，**不属于**"无法选择"效果」
//     「※所有光环类能力、以及涉及中点判定/格子判定的效果均**不受**迷彩制约」
//   · 「无法选择类异常效果」= `get_targetFree` 检查的**五个**：
//     **隐匿、不可选中、无敌、塔不可选中、对地规避**（索敌者行动方式不为地面时忽略）。
//     「可选性效果」= 上面五个 + 禁疗 + 孤立；**不包括迷彩**。
//   · 反隐（隐匿免疫）：「持有隐匿免疫的单位，身上的迷彩效果会失效。不过其与迷彩免疫不同，
//     **无法真正阻止其他机制对迷彩的检测**，因此同时具有隐匿免疫与迷彩的单位
//     会被部分非索敌能力认为"具有可正常生效的迷彩"。」
//   · 「对于敌方而言，只要被阻挡，就会无视隐匿/不可选中/迷彩/无敌等影响可选性的能力进行强制攻击。」
//     （`作战机制` 页）
//
// ── 两条最容易被做错的，都在这里显式建模 ──
//   ① **迷彩与隐匿不是同一处判**：隐匿在 `get_targetFree` 的五个里，迷彩**不在**。
//      把迷彩塞进同一张掩码，会让"光环/格子/中点"这类本该无视迷彩的效果被拦掉。
//   ② **反隐让迷彩"失效"但不让迷彩"消失"**：选择看不见它，检测仍看得见它。
//      合成一个布尔就会把这两种问法答成同一个答案。
//
// ── 刻意不做的：本层只管"能不能被选中/被什么选中"，不改任何伤害数值 ──
// 伤害是否吃到无敌，仍由既有 `damageVsInvincible` 判——本层提供它的那个输入
//（`notSelectable` 的结果正是原文说的"是否仍持有无敌/隐匿/不可选中/塔不可选中之一"）。

// targetFree 是**无法选择类异常效果**的掩码（原文 `get_targetFree` 查的那五个）。
type targetFree uint8

const (
	tfHidden       targetFree = 1 << iota //: 隐匿 INVISIBLE(9)
	tfUntargetable                        //: 不可选中 TARGET_FREE(2)
	tfInvincible                          //: 无敌 INVINCIBLE(5)
	tfTowerFree                           //: 塔不可选中 TOWER_TARGET_FREE(32)
	tfGroundFree                          //: 对地规避 MOTION_TARGET_FREE(35)
)

// selectorKind 是"谁来选"——因为迷彩对不同的选取方式答案不同（原文列的例外）。
type selectorKind uint8

const (
	selAbility    selectorKind = iota //: 普通能力选取（受迷彩制约）
	selProjectile                     //: 弹道选取（受迷彩制约）
	selAura                           //: 光环类能力（原文：不受迷彩制约）
	selCell                           //: 涉及格子判定的效果（原文：不受迷彩制约）
	selMidpoint                       //: 涉及中点判定的效果（原文：不受迷彩制约；溅射属此类）
)

// selectorIsGround 报告索敌者的行动方式是不是地面。
//
// 它只影响**对地规避**这一条：原文写「对地规避（索敌者行动方式不为地面的情况下忽略）」。
// 「所有角色类单位的行动方式均为地面，无论其模型表现如何」（同页）——
// 所以浮空干员**仍然**是地面索敌者，这条不能靠"看起来在天上"判。
func camouflageApplies(k selectorKind) bool {
	switch k {
	case selAura, selCell, selMidpoint:
		return false
	}
	return true
}

// notSelectable 回答"不同阵营能否选中它"——即原文的 `get_targetFree`。
//
// `selectorGround` = 索敌者的行动方式是否为地面（只影响对地规避）。
// ⚠ **迷彩不在这里**，这是原文的分工，不是漏写。
func notSelectable(f targetFree, selectorGround bool) bool {
	f &^= 0 // 保持纯函数语义（不就地改调用方的值）
	if f&tfGroundFree != 0 && !selectorGround {
		f &^= tfGroundFree // 索敌者是空中 ⇒ 对地规避被忽略
	}
	return f&(tfHidden|tfUntargetable|tfInvincible|tfTowerFree|tfGroundFree) != 0
}

// selectableFrom 是 above 的"我方视角"包装：默认索敌者是地面单位
// （「所有角色类单位的行动方式均为地面」）。
func selectableFrom(f targetFree) bool { return !notSelectable(f, true) }

// camouflageBlocks 回答"迷彩能不能挡住这一次选取"。
//
// `hasAntiStealth` = 该单位是否处在隐匿免疫（反隐）效果下。
func camouflageBlocks(k selectorKind, hasAntiStealth bool) bool {
	if hasAntiStealth {
		return false // 反隐 ⇒ 迷彩失效（但"能不能被检测到"不受影响，见 camouflageDetectable）
	}
	if !camouflageApplies(k) {
		return false // 光环 / 格子 / 中点判定本就不受迷彩制约
	}
	return true
}

// camouflageDetectable 回答的是**另一个问题**：「其他机制还能不能检测到它身上有迷彩」。
//
// ★ 这一条是原文里最容易被合成一个布尔的那句：
//
//	「…无法真正阻止其他机制对迷彩的检测，因此同时具有隐匿免疫与迷彩的单位
//	  会被部分非索敌能力认为"具有可正常生效的迷彩"」。
//	所以：**反隐不改变本函数的返回值**。它与 `camouflageBlocks` 是两个问法。
func camouflageDetectable(hasCamouflage bool) bool { return hasCamouflage }

// antiStealthSuppresses 施加反隐（隐匿免疫）后**用于选择判定**的那张掩码。
//
// 原文：「"解除隐匿"本质上是使敌方获得一个反隐 Buff，其隐匿、迷彩效果会因此失效。」
// ⇒ 选择判定层面：隐匿与对地规避之外的"看不见"效果一并失效，但**无敌仍在**
// （无敌不是"看不见"，它是免伤；反隐不解除它）。
func antiStealthSuppresses(f targetFree) targetFree {
	return f &^ (tfHidden | tfUntargetable | tfTowerFree | tfGroundFree)
}

// blockingOverridesSelection 是被阻挡时的强制攻击规则（`作战机制` 页）：
// 「对于敌方而言，只要被阻挡，就会无视隐匿/不可选中/迷彩/无敌等影响可选性的能力进行强制攻击。」
//
// ⚠ 只对**敌方**成立（原文限定"对于敌方而言"）；我方近战被阻挡时的优先索敌是另一条规则
// （「我方索敌优先级：阻挡（近战限定）…」），别拿这一条去改我方。
func blockingOverridesSelection(blocked bool) bool { return blocked }

// TraceSelection 打一行 `SEL` 痕迹。
//
// 键值形状与 `ELEM`/`FRAGILE` 一致，`tools/trace_kv.py` 是唯一解析入口。
// 为什么选取也要留痕：**没被选中**这件事在别处不会留下任何痕迹——
// 一支箭飞过去没打中任何东西，在伤害/命中痕迹里是"什么都没发生"，
// 与"本来就没有目标"无法区分（记忆 223402c9 那一类假信号）。
func TraceSelection(t float64, who, target string, f targetFree, k selectorKind,
	hasAnti bool, blocked bool, picked bool) {
	if !picked && f == 0 && !blocked {
		return // 什么都没拦、也没选上：不是本层造成的，别打噪声
	}
	trace("SEL t=%.4f who=%s target=%s flags=%d kind=%d anti=%t blocked=%t picked=%t",
		t, who, target, uint8(f), uint8(k), hasAnti, blocked, picked)
}

// --- Fragile ---

// 脆弱（fragile）：使目标**受到的伤害提升相应比例**。
//
// ── 取证（2026-09-19）──
//   - **它不是异常效果**。PRTS `异常效果` 权威表（`?action=raw`，客户端 2.7.61）逐行核对，
//     43 个异常效果 + 2 占位里**没有**脆弱。它是 Buff / 伤判效果。
//     ⇒ 别去 `abnormalFlag` 里找它——那里没有，硬找只会误抓别的开关。
//   - 词典原文：「受到的物理、法术、真实伤害提升相应比例（**同名效果取最高**）」。
//   - 公式层**已经认得它**：`formula.py` 的 `fragile`（`attr="脆弱"`）与 `fragile_effect`、
//     `enemy_formula.py` 的 `e_fragile`（`attr="=a"`）与 `e_damage_amp`（`attr="受到伤害"`）；
//     **引擎侧零消费**——本文件补的就是被消费的那一段。
//
// ── ⚠ 一处未取证：**不同名**的脆弱之间怎么合 ──
// 词典只写了「同名取最高」，**没有**写异名之间是相加还是相乘。
// 本实现取**异名相加**（依据是 `作战机制` 页战斗 Buff 的通用模型那一栏
// 「直接乘算 Y₂=Y₁(1+b₁%+b₂%)」），但**没有针对脆弱的权威原句**，所以：
//   ① `ratioFor` 把这个选择写死，并用守卫钉住（`TestFragileDistinctNamesAdd`）；
//   ② 取到权威原句后要改它，**守卫会先红**——不许静默改口径；
//   ③ 这一条与元素损伤口径那一条同性质，属于「要先取证再定」的，不靠猜。
//
// ── ⚠ 另一处刻意不做的：**元素脆弱是另一条** ──
// 「元素脆弱」（`ep_fragile`）只提升**元素损伤**，与「脆弱」只提升**物理/法术/真实伤害**
// 是两条不同的轴。本实现**不**把元素损伤算进来，并有守卫钉住这一点
// （`TestFragileDoesNotAmplifyElementDamage`）——混轴会让两边都错。

// fragileBuff 是一条脆弱效果：**每条各自计时**，不合并。
//
// 为什么不合并成"每个名字一条"：同名效果取最高，但**各自的时间是独立的**——
// 合并会把"短的那条到期了、长的还在"这种情形算错（比例会跟着短的那条一起消失）。
// 所以这里保留每一条，取值时再按名字分组取最大。
type fragileBuff struct {
	Name   string  //: 效果名——「同名取最高」就按它分组
	Ratio  float64 //: 提升比例：0.3 表示受到伤害 +30%
	Remain float64 //: 剩余秒数
}

// fragileState 是单位身上的一整套脆弱。
type fragileState struct {
	Buffs []fragileBuff
}

// Add 施加一条脆弱。比例或时长非正的一律不记（数据里 0 值很常见，记下来会变成"永久的 +0%"）。
func (f *fragileState) Add(name string, ratio, secs float64) {
	if name == "" || ratio <= 0 || secs <= 0 {
		return
	}
	f.Buffs = append(f.Buffs, fragileBuff{Name: name, Ratio: ratio, Remain: secs})
}

// Tick 推进计时并丢弃到期的。返回是否发生了变化（供痕迹/快照判断用）。
func (f *fragileState) Tick(dt float64) bool {
	if len(f.Buffs) == 0 {
		return false
	}
	live := f.Buffs[:0]
	for _, b := range f.Buffs {
		b.Remain -= dt
		if b.Remain > 0 {
			live = append(live, b)
		}
	}
	f.Buffs = live
	return true
}

// Ratio 返回当前的伤害提升比例。
//
// 规则（两条，分别是取证过的与未取证的）：
//   - **同名取最高**（词典原文）：同名效果只算比例最大的那一条，**不相加**；
//   - **异名相加**（未取证，见文件头）：不同名的各自相加。
func (f *fragileState) Ratio() float64 {
	if len(f.Buffs) == 0 {
		return 0
	}
	byName := make(map[string]float64, len(f.Buffs))
	var order []string
	for _, b := range f.Buffs {
		if cur, ok := byName[b.Name]; ok {
			if b.Ratio > cur {
				byName[b.Name] = b.Ratio
			}
			continue
		}
		byName[b.Name] = b.Ratio
		order = append(order, b.Name)
	}
	var sum float64
	for _, n := range order {
		sum += byName[n]
	}
	return sum
}

// Apply 把脆弱作用在**一次已经算好的伤害**上。
//
// ⚠ 输入是伤害、**不是攻击力**：脆弱提升的是「受到的伤害」。
// 这正是元素损伤那条口径歧义的反面——这里原文写的就是伤害，不含糊。
// 元素损伤**不**走这里（见文件头最后一段）。
func (f *fragileState) Apply(dmg float64) float64 {
	if dmg <= 0 {
		return dmg
	}
	return dmg * (1 + f.Ratio())
}

// Active 报告当前是否有效，供调用方决定要不要打痕迹。
func (f *fragileState) Active() bool { return len(f.Buffs) > 0 }

// Names 返回当前生效的效果名（去重、稳定顺序），供痕迹用。
func (f *fragileState) Names() []string {
	var out []string
	seen := make(map[string]bool, len(f.Buffs))
	for _, b := range f.Buffs {
		if seen[b.Name] {
			continue
		}
		seen[b.Name] = true
		out = append(out, b.Name)
	}
	return out
}

// TraceFragile 打一行 `FRAGILE` 痕迹。
//
// 键值形状与 `ELEM`/`HITOP` 一致（`<TAG> t=%.4f k=v …`），`tools/trace_kv.py` 是唯一解析入口。
// 刻意打出 `ratio` 与 `names`：脆弱是**乘在伤害上**的效果，不把乘出来的结果打出来，
// 事后就无法回答"这一笔伤害为什么比面板高"（记忆 62 5ec7b4：机制直伤要共用扣血入口，
// 而增伤类效果必须在**伤害发生的那一刻**留下值，事后无法反推）。
func TraceFragile(t float64, who string, ratio, before, after float64, names []string) {
	if ratio <= 0 {
		return
	}
	joined := ""
	for i, n := range names {
		if i > 0 {
			joined += ","
		}
		joined += n
	}
	trace("FRAGILE t=%.4f who=%s ratio=%.4f before=%.3f after=%.3f names=%s",
		t, who, ratio, before, after, joined)
}

// --- Palsy ---

// 【麻痹】与【麻痹震颤】——"层数换打断"的机制。
//
// 判据出自**两处，分工不同，缺一条就会写歪**：
//
// ① PRTS `异常效果` 页（PALSY 序号 39 / PALSYING 序号 40）给的是**时机与状态机**：
//
//	「敌人类单位在进行普通攻击动作期间，**即将攻击的瞬间**或**动作开始一定时间
//	  （默认2秒）后**获得 **0.5s 麻痹震颤**。状态机尝试切换至 PALSY
//	  （**无法攻击、释放技能**）。
//	  ※通常由异常效果麻痹机制添加的BUFF携带**以打断本次普通攻击**。
//	  ※此异常效果相关机制主要由Buff实现，并非异常本身的效果。」
//
// ② `敌人一览/数据` 页的 tooltip 词典给的是**层数规则**（①里没有这一段）：
//
//	「**每层**麻痹可以使敌人在普通攻击时**打断本次攻击**，**上限3层**；
//	  麻痹**未被消耗时持续时间无限**，**拥有抵抗的单位每5秒流失1层**。」
//
// ⚠ 只读 ① 会把它写成"麻痹＝另一种晕眩"（一次性、按时长）；只读 ② 会漏掉
// "动作开始 2 秒后也会触发"这个第二个时机。两条合起来才是完整的。
//
// ⚠ 还有一处**作用面**容易漏：`麻痹震颤` 不只挡"攻击"，
// 站内技能正文里明记「其他普通攻击行为（如猎手装弹、秘术师储存能量）同样无法进行」——
// 即一切**普通攻击型行为**都被挡，不是只有造成伤害的那一下。
//
// ⚠ 对象是**敌人类单位**（①的原文如此）。

const (
	//: 麻痹层数上限（tooltip 词典：「上限3层」）。
	palsyMaxStacks = 3
	//: 每次触发打断时给多少秒【麻痹震颤】（`异常效果` 页：「0.5s 麻痹震颤」）。
	palsyShakeSecs = 0.5
	//: 普攻动作开始多久之后也算一个触发时机（页里「默认2秒」——原文写了"默认"，
	//: 说明可被覆盖，所以留成常量而不是硬写进判据里）。
	palsyWindupSecs = 2.0
	//: 「拥有抵抗的单位每5秒流失1层」里的那个 5 秒。
	palsyDecayBaseSecs = 5.0
)

// palsyState 是【麻痹】层数 ＋ 【麻痹震颤】计时器。
//
// 页里那句「此异常效果相关机制主要由Buff实现，并非异常本身的效果」，正是说这一族
// 在引擎里应当做成一个**挂在单位上的状态**，而不是一次性动作——所以这里是状态。
type palsyState struct {
	//: 剩余层数。**未被消耗时不清零**（"麻痹未被消耗时持续时间无限"）。
	stacks int
	//: 【麻痹震颤】剩余秒数；> 0 时该单位无法攻击、无法释放技能。
	shake float64
	//: 【麻痹免疫】：使自身的麻痹**失效**，但**不清除相关Buff**——即层数照记、
	//: 照显示，就是不触发打断。（`元素` 页：麻痹免疫「使自身的麻痹失效，但不会
	//: 清除相关Buff，获得3层麻痹」。）所以它是"是否生效"的开关，不是"有没有层"。
	immune bool
	//: 抵抗带来的"每 5 秒流失 1 层"计时器（只在有抵抗时累加）。
	decay float64
}

// add 叠加层数，**按上限截断**。n ≤ 0 时不动（别把"没有这条"写成"减一层"）。
//
// 免疫状态**不阻止记层**：原文明说免疫只是让麻痹失效、Buff 照挂在身上。
func (p *palsyState) add(n int) {
	if n <= 0 {
		return
	}
	p.stacks += n
	if p.stacks > palsyMaxStacks {
		p.stacks = palsyMaxStacks
	}
}

// active 报告"这一刻麻痹是否**生效**"：有层、且没有被免疫。
func (p *palsyState) active() bool { return p.stacks > 0 && !p.immune }

// canAttack 报告"这一刻能不能攻击／释放技能"。
//
// 只看震颤。⚠ 调用点要覆盖**一切普通攻击型行为**（含装弹、储能量这类非伤害行为），
// 不只是造成伤害的那一下——正文里明写了这一类也被挡。
func (p *palsyState) canAttack() bool { return p.shake <= 0 }

// interrupt 是"即将攻击的瞬间"这个时机的触发：消耗 1 层、进入（或续上）震颤，
// 返回 true 表示**本次普攻被打断**（调用方据此取消这一击）。
//
// 层数为 0、或处于麻痹免疫时返回 false 且**不消耗任何东西**——
// "没层数就不打断"与"打断了但没层数"是两件事。
func (p *palsyState) interrupt() bool {
	if !p.active() {
		return false
	}
	p.stacks--
	if palsyShakeSecs > p.shake {
		p.shake = palsyShakeSecs
	}
	return true
}

// windupReached 是第二个时机：普攻动作开始 `elapsed` 秒后，越过了页里那个
// "一定时间（默认2秒）"的阈值就该触发（同样是一次中断，由调用方走 interrupt）。
//
// 之所以单独给一个判据而不是写死进 interrupt：原文写的是"默认2秒"，
// 说明这是可被覆盖的参数；写死会让日后想改的人只能改判据。
func (p *palsyState) windupReached(elapsed float64) bool {
	return elapsed >= palsyWindupSecs
}

// tick 推进一秒内的状态：震颤倒计时 ＋ 抵抗者的层数流失。
//
// `resistFactor` 是[可抵抗状态生效时间倍率]（1.0 = 没有抵抗，0.5 = 抵抗减半），
// 走 `resist.go` 的同一套口径：**加速流逝**，所以"每 5 秒"在抵抗下变成 2.5 秒。
//
// ⚠ 震颤计时器**不**乘这个倍率：被抵抗的那一条原文说的是"麻痹等状态每5秒流失1层"，
// 加速的是**层数流失**，不是震颤那 0.5 秒的时长。这条如果写反，症状是震颤被砍半、
// 看起来"更弱"，不会报错。
//
// ⚠ 层数流失只在**有抵抗时**发生：没有抵抗的单位"未被消耗时持续时间无限"，
// 一个计时器跑到底也不该掉层。
func (p *palsyState) tick(dt, resistFactor float64) {
	if p.shake > 0 {
		p.shake = math.Max(0.0, p.shake-dt)
	}
	if resistFactor <= 0 || resistFactor >= resistNone || p.stacks <= 0 {
		p.decay = 0
		return
	}
	p.decay += dt
	need := palsyDecayInterval(palsyDecayBaseSecs, resistFactor)
	for p.decay >= need && p.stacks > 0 {
		p.decay -= need
		p.stacks--
	}
}

// --- Fear ---

// 【恐惧】与【诱导】的移动（诱发移动）——几何与选择那一层。
//
// 判据出处：PRTS `诱发移动` 页（2026-09-19 抓取，原文存
// `tmp/prts/页-诱发移动.txt`）。`异常效果` 页对恐惧只写了一句
// 「激活单位的恐惧控制器，详细机制请见`诱发移动#恐惧`」——**细节全在这一页**，
// 所以光看异常效果页是写不出这条机制的。
//
// 原文（`诱发移动` 页）：
//
//	「恐惧是一个拥有着复杂机制的BUFF，激活恐惧控制器，令敌人以**远离施加者**的
//	  "方式"进行特殊的"恐惧移动"……※自惧与恐惧完全相等，且可以代替恐惧维持恐惧控制器。
//	  ===恐惧可达地块===
//	  施加恐惧效果时，恐惧控制器会建立一个列表，以特殊逻辑记录下若干个地块以供"四散逃跑"。
//	  如果存在效果源以**被命中位置**为扇形中心，**半径10格**内、**远离效果源方向**的
//	  **左右各45°**扇形区域中的地块若满足以下条件则将被记录为"恐惧可达地块"：
//	  * 该格中心点位于给定范围内；
//	  * 该格可抵达其终点；
//	  * 该格为可通行地块（**不论该格是否有障碍物**）；
//	  * 该格**不为保护目标点或地穴**。
//	  特殊地，如果效果源与目标自身的距离为0（完全重合），则最终将**不存在任何有效的
//	  恐惧可达地块**。……如果不存在效果源或是效果源为自己，则直接视为**不存在任何有效的
//	  恐惧可达地块**。
//	  ===恐惧移动===
//	  受恐惧控制器影响的单位会以恐惧可达地块中距离自身**寻路距离5格**内的**随机1格**
//	  作为新的临时检查点（具有**0.5边长正方形**的随机偏移）生成临时路径。若不存在
//	  恐惧可达地块，则代用当前地块（相同随机偏移）生成临时路径。……
//	  * 如果找不到可用地块或找到的恐惧可达地块寻路距离>5，则地块将回落至自身所在地块。
//	  : 因为距离过长的情况下回落至自身所在格时，之前选择的"5距离之外"格子会**永久**
//	    从当次恐惧的恐惧可达地块中剔除（直到恐惧可达地块范围被刷新）。
//	  * 重复获得恐惧时**立刻以当前位置刷新**恐惧可达地块范围及新的检查点。
//	  : 持有多个恐惧效果时，**任一恐惧效果结束也会立刻刷新**新的检查点。
//	  ==诱移优先级==
//	  当一个目标同时拥有多种诱发移动效果时，按 **恐惧>诱导** 的优先级取最高一个在当前
//	  时刻有效。」
//
// ⚠ 本层**只管几何与选择**：随机量由调用方按单位随机数传入，时间与生命周期
// （持续多久、结束时清除【恐惧移动】）属接线范围——这样这一层才是确定的、可自证的。
//
// ⚠ tooltip 词典说恐惧是「无法被阻挡并四散逃跑」，但 `异常效果` 页与 `诱发移动` 页
// **都没有**"不可阻挡"这一句，且 FEARED 不在三张清单（阻止攻击/能力/移动）里。
// 故"不可阻挡"按**词典独有的说法**处理，登记为待核，不在本层实现。

const (
	//: 「半径10格内」。
	fearRadius = 10.0
	//: 「远离效果源方向的左右各45°」。
	fearHalfAngle = math.Pi / 4
	//: 「距离自身寻路距离5格内」。
	fearLocalPathDist = 5
	//: 「0.5边长正方形」→ 以格中心为原点的 ±0.25 偏移。
	fearOffsetHalf = 0.25
)

// fearSectorHit 报告"格 center 是否落在以 hit 为扇形中心、朝 awayFrom 方向张开
// ±45°、半径 10 格的扇形内"。
//
// 三个前置：`source` 与 `hit` 完全重合、或 `source == self`（效果源为自己）时，
// 原文规定**不存在任何有效的恐惧可达地块**，故整条判据直接为假。
//
// ⚠ 「远离效果源方向」= 从效果源指向被命中位置的那个方向；扇形张在**命中位置**上，
// 不是张在效果源上（原文写的是"以被命中位置为扇形中心"）。这两个中心差 10 格量级，
// 写反了会得到一整套错误地块，而且不会报错。
func fearSectorHit(hit, source, center [2]float64) bool {
	dx, dy := hit[0]-source[0], hit[1]-source[1]
	if dx == 0 && dy == 0 {
		return false // 效果源与被命中位置完全重合
	}
	ox, oy := center[0]-hit[0], center[1]-hit[1]
	if ox*ox+oy*oy > fearRadius*fearRadius {
		return false // 半径 10 格之外
	}
	if ox == 0 && oy == 0 {
		return true // 扇形中心自身（角度未定义但距离为 0，按在内处理）
	}
	// 用点积比较夹角，避开 atan2 的分支与精度问题。
	// 加 1e-12 是给"恰好 45°"留余量：边界上两侧算出来的余弦不会逐位相等，
	// 不留余量会让边界格的结果取决于浮点误差（本项目栽过"边界差一个"）。
	dot := dx*ox + dy*oy
	cosAngle := dot / (num.Hypot(dx, dy) * num.Hypot(ox, oy))
	return cosAngle >= math.Cos(fearHalfAngle)-1e-12
}

// fearCellOK 是可达地块的四个条件（原文那四条）。
//
// ⚠ 「该格为可通行地块（**不论该格是否有障碍物**）」——括号那句是重点：
// 占着障碍物也算可通行。它与"该格可抵达其终点"是**两条**，不是同一条的同义反复。
// 传进来的三个谓词各自回答一条，别把它们合并。
type fearCellOK struct {
	Reachable func(cell [2]int) bool //: 「该格可抵达其终点」
	Passable  func(cell [2]int) bool //: 「该格为可通行地块（不论是否有障碍物）」
	GoalOrPit func(cell [2]int) bool //: 「该格为保护目标点或地穴」——这一条是**排除**用
}

// fearCells 建**恐惧可达地块**列表：扇区内中心点合格、可抵达终点、可通行、
// 且不是保护目标点或地穴。
//
// `candidates` 由调用方给（通常是必经地图全格或扇区内格），本函数只做筛选——
// 这样测试不必造一整张地图。
func fearCells(hit, source [2]float64, candidates [][2]int, ok fearCellOK) [][2]int {
	if hit == source {
		return nil // 「不存在任何有效的恐惧可达地块」
	}
	out := make([][2]int, 0, len(candidates))
	for _, c := range candidates {
		center := [2]float64{float64(c[0]), float64(c[1])}
		if !fearSectorHit(hit, source, center) {
			continue
		}
		if ok.Reachable != nil && !ok.Reachable(c) {
			continue
		}
		if ok.Passable != nil && !ok.Passable(c) {
			continue
		}
		if ok.GoalOrPit != nil && ok.GoalOrPit(c) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// fearTargets 是「当次恐惧」的可达地块池，负责原文那条**永久剔除**规则。
//
// 「之前选择的"5距离之外"格子会永久从当次恐惧的恐惧可达地块中剔除
//
//	（**直到恐惧可达地块范围被刷新**）」——所以池子是可变的，而刷新（重复获得恐惧）
//
// 由调用方重建一个新的 fearTargets。
type fearTargets struct {
	cells [][2]int
	gone  map[[2]int]bool
}

func newFearTargets(cells [][2]int) *fearTargets {
	return &fearTargets{cells: cells, gone: map[[2]int]bool{}}
}

// alive 是剔除后剩下还能选的格子数（0 表示"找不到可用地块"）。
func (f *fearTargets) alive() int {
	n := 0
	for _, c := range f.cells {
		if !f.gone[c] {
			n++
		}
	}
	return n
}

// pick 选一个临时检查点。
//
// 规则按原文：在**寻路距离 ≤ 5** 的格子里随机取 1 格；若没有这样的格子
// （找不到可用地块，或所有格子的寻路距离都 > 5），则**回落至自身所在格**，
// 并把那些"5 距离之外"的格子**永久剔除**。
//
// `u` ∈ [0,1) 是调用方给的随机数——本层自己不取随机，保持确定可测。
// 返回 (检查点, 是否用了回落)。
func (f *fearTargets) pick(self [2]int, pathDist func(a, b [2]int) int, u float64) ([2]int, bool) {
	local := make([][2]int, 0, len(f.cells))
	tooFar := make([][2]int, 0, len(f.cells))
	for _, c := range f.cells {
		if f.gone[c] {
			continue
		}
		if pathDist(self, c) <= fearLocalPathDist {
			local = append(local, c)
		} else {
			tooFar = append(tooFar, c)
		}
	}
	if len(local) == 0 {
		// 回落，并永久剔除这一批"5 距离之外"的格子
		for _, c := range tooFar {
			f.gone[c] = true
		}
		return self, true
	}
	if u < 0 {
		u = 0
	}
	if u >= 1 {
		u = 0.9999999999
	}
	idx := int(u * float64(len(local)))
	if idx >= len(local) {
		idx = len(local) - 1
	}
	return local[idx], false
}

// fearOffset 把两个单位随机数（各 ∈ [0,1)）变成"0.5 边长正方形"内的偏移量。
//
// ⚠ 是**正方形**不是圆：两条轴各自独立平移到 [−0.25, +0.25]，不要写成
// 极坐标的"半径 0.25 圆内"——两者在角上的分布明显不同，且都不报错。
func fearOffset(u1, u2 float64) [2]float64 {
	return [2]float64{
		(u1 - 0.5) * (fearOffsetHalf * 2),
		(u2 - 0.5) * (fearOffsetHalf * 2),
	}
}

// lureKind 是"当前时刻生效的诱发移动"。
type lureKind int

const (
	lureNone    lureKind = iota //: 都没有
	lureFear                    //: 恐惧
	lureAttract                 //: 诱导
)

// activeLure 是「诱移优先级」：同时拥有恐惧与诱导时取**恐惧**。
//
// 返回三态而不是 bool：本项目反复栽在"不可比≠相同"上——"有诱发移动"与
// "哪一种在生效"是两个问题，压成一个布尔会让调用方分不清该走哪条路径。
func activeLure(hasFear, hasAttract bool) lureKind {
	if hasFear {
		return lureFear
	}
	if hasAttract {
		return lureAttract
	}
	return lureNone
}

// --- Control ---

// 【阻止攻击 / 阻止能力 / 阻止移动】三张清单 ＋【战栗】【沉睡】【浮空】三条机制。
//
// 判据出处：PRTS `异常效果` 页（2026-09-19 抓取）。三张清单是该页原文小节，
// 逐字抄在下面——**它们不是子集关系**，别按"一个比一个宽"去猜：
//
//	「"阻止攻击类异常效果"指的是在处理单位"能否攻击或阻挡攻击？"（get_canUseAtkOrCbt）
//	  方法时检查的八个异常效果：晕眩、无法行动、浮空、冻结、麻痹震颤、缴械
//	  （持有无敌情况下忽略）、强制缴械、小睡」
//	「"阻止能力类异常效果"……六个：晕眩、无法行动、浮空、冻结、麻痹震颤、小睡」
//	「"阻止移动类异常效果"……四个：束缚、自缚、冻结、浮空」
//
// ⚠ 两个反直觉点（都配了守卫）：
//  1. **战栗不在"阻止攻击"那八项里**。页里专门点了一句：「战栗虽然能在实质上阻止
//     敌方单位在阻挡状态下发动攻击，但不属于上述八者，因此**不会影响此检查**」。
//     所以它不是"八项之一"，而是一条**条件成立才生效**的独立机制（见战栗那一段）。
//  2. **缴械在"持有无敌情况下忽略"**——而**强制缴械没有这个括号**。两者写法相邻，
//     照抄时极易一视同仁。
//
// ⚠ 「晕眩、无法行动、麻痹震颤同样因切换状态机而让单位无法移动，但不属于
//   [阻止移动] 此类效果」——所以"实际动不了"与"被判为阻止移动"是两件事。

// abnormalFlag 是一条异常效果。用位图是因为三张清单要按集合算，且清单之间不是包含关系。
type abnormalFlag uint16

const (
	flagStun         abnormalFlag = 1 << iota //: 晕眩 STUN
	flagUnableAction                          //: 无法行动 UNABLE_ACTION
	flagLevitate                              //: 浮空 LEVITATE
	flagFrozen                                //: 冻结 FROZEN
	flagPalsyShake                            //: 麻痹震颤 PALSYING
	flagDisarm                                //: 缴械 DISARMED
	flagForceDisarm                           //: 强制缴械 FORCE_DISARMED
	flagAsleep                                //: 小睡 ASLEEP
	flagSleeping                              //: 沉睡 SLEEPING
	flagBind                                  //: 束缚 BIND
	flagSelfBind                              //: 自缚
)

// 三张清单，逐字照原文列名。
const (
	//: 「能否攻击或阻挡攻击？」——八个（缴械的例外在 blocksAttack 里处理）
	maskBlocksAttack = flagStun | flagUnableAction | flagLevitate | flagFrozen |
		flagPalsyShake | flagDisarm | flagForceDisarm | flagAsleep
	//: 「能否使用能力？」——六个
	maskBlocksAbility = flagStun | flagUnableAction | flagLevitate | flagFrozen |
		flagPalsyShake | flagAsleep
	//: 「能否移动？」——四个（注意它含束缚/自缚，不含晕眩/无法行动/麻痹震颤）
	maskBlocksMove = flagBind | flagSelfBind | flagFrozen | flagLevitate
)

// blocksAttack 是"能否攻击或阻挡攻击？"这一检定的判据。
//
// `invincible` 用来兑现原文那个括号：「缴械（**持有无敌情况下忽略**）」。
// ⚠ 只忽略**缴械**，不忽略**强制缴械**——两者在原文里是并列的两项，括号只挂在前面那个。
func blocksAttack(flags abnormalFlag, invincible bool) bool {
	f := flags
	if invincible {
		f &^= flagDisarm
	}
	return f&maskBlocksAttack != 0
}

// blocksAbility 是"能否使用能力？"的判据。
func blocksAbility(flags abnormalFlag) bool { return flags&maskBlocksAbility != 0 }

// blocksMove 是"能否移动？"的判据。
func blocksMove(flags abnormalFlag) bool { return flags&maskBlocksMove != 0 }

// ---- 战栗（DISARMED_COMBAT）----
//
// 原文：「若状态机处于 COMBAT 则无法触发普通攻击
//
//	※打断当前正在进行的普通攻击的效果为相关Buff操控，非异常效果战栗本身的效果
//	※其他普通攻击行为（如替换攻击的技能）同样无法进行」
//
// 即：**"被阻挡"是条件**，不是无条件禁攻。`blocking` 就是"状态机是否处于 COMBAT"。
//
// ⚠ 上面那句"打断是 Buff 操控、不是战栗本身的效果"要落到实现上：
// `trembleBlocksAttack` 只回答"这一击能不能出手"，**不负责取消已经出手的那一击**；
// 取消是施加方的 Buff 行为，混在一起写会让"谁打断的"无从归因。
func trembleBlocksAttack(trembling, blocking bool) bool {
	return trembling && blocking
}

// ---- 沉睡（SLEEPING）----
//
// 原文：「无法行动+无敌+不可阻挡」。
//
// ⚠ 工具页的 tooltip 词典只写了「无敌且无法行动」——**漏了"不可阻挡"**。
// 以本页为准（同族差异在本项目里已出现过多次：沉睡、冻结、元素损伤都是）。
const maskSleeping = flagUnableAction | flagSleeping // 语义标记：沉睡带来的"无法行动"

// canDamageSleepingTarget 报告"这一次伤害能不能落在一个处于【无敌】的目标身上"。
//
// 原文（`异常效果` 页 §7「可影响沉睡单位的伤害」）：
//
//	「部分干员的伤害可以"无视沉睡"，其逻辑本质上是让自己的伤害具有 8 号 SharedFlag
//	  （即 DAMAGE_CAN_HURT_SLEEPING_ENTITY）。
//	  单位在处理目标无敌异常效果所带来的"无法受到伤害与元素损伤效果"时，会**先判定**
//	  "假定目标具有沉睡免疫的情况下，是否仍具有无敌/隐匿/不可选中/塔不可选中之一"。
//	  若通过，视为"即使无视沉睡也无法造成伤害"，因而不论是否具有该 SharedFlag 伤害都会被归零；
//	  若未通过，则可因上述 SharedFlag 而"无视无敌"造成伤害。」
//
// 所以判据是**两级**的：先问"拿掉沉睡还剩不剩别的无敌理由"，再问"这一击带不带那个标记"。
//
// `otherInvincibility` = "假定目标有沉睡免疫时，是否仍持有无敌/隐匿/不可选中/塔不可选中
// 之一"。原文另记：「目标处于出场/部署/消失状态机中会**自动通过**这一判定」——
// 即那三种状态要算进 `otherInvincibility`（通过 ⇒ 打不动）。
func canDamageSleepingTarget(sourceIgnoresSleep, otherInvincibility bool) bool {
	if otherInvincibility {
		return false
	}
	return sourceIgnoresSleep
}

// damageVsInvincible 是上面那条判据的"倍率"形式：能打中返回 1，打不中返回 0。
//
// `sleeping` 为假时**不适用本判据**：这里的上下文是"目标已经被判为无敌"，
// 沉睡只是"有没有那个可以无视它的标记"的来源。非沉睡的无敌同样走这一支，
// 区别只在 `sourceIgnoresSleep` 的取值来源（沉睡是干员的 8 号标记）。
func damageVsInvincible(sleeping, sourceIgnoresSleep, otherInvincibility bool) float64 {
	if !sleeping {
		return 0 // 非沉睡的无敌：本条不给出放行
	}
	if canDamageSleepingTarget(sourceIgnoresSleep, otherInvincibility) {
		return 1
	}
	return 0
}

// ---- 浮空（LEVITATE）／缚地（GROUNDED）／近地悬浮／轨地滑行 ----
//
// 判据出处：PRTS **`行动方式` 页**（2026-09-19 抓取，原文存 tmp/prts/页-行动方式.txt）。
//
// ⚠ 这一节的**第一版只读了 `异常效果` 页里那一段**，结果写漏了三处——所以本轮把判据
// 的引用从"一句话"升级成整页原文，并把三处漏项都变成守卫：
//   ① 漏了「**已持有浮空异常**的单位也无法被施加浮空Buff」（只处理了"行动类型为飞行"）；
//   ② 漏了**缚地的镜像条件**；
//   ③ 重量减半只做了一次，而原文说**两样都有要累乘至四分之一**。
// 旧版那两条守卫当时全绿——**正例守卫全绿不等于实现对**，这三处正是靠读整页才暴露的。
//
// 原文要点：
//
//	「单位具有行动方式，有两种：地面 WALK 与飞行 FLY……地面单位会在遇到不可通行地块时
//	  绕道而行，而飞行单位通常不会。
//	  **注意，起飞的干员仍然是地面单位，不是飞行单位。**
//	  ===近地悬浮===
//	  近地悬浮指的是一类让地面单位行动方式变为飞行，但**寻路方式不变**的效果，与官方
//	  术语中所述的"无法阻挡或近战攻击"**没有任何关系**。处于近地悬浮状态的单位是真正的
//	  飞行单位，唯一的区别是仍会以地面单位的方式寻路……
//	  ===轨地滑行===
//	  与近地悬浮类似……让飞行单位行动方式变为地面，但寻路方式不变……
//	  ==浮空与缚地==
//	  浮空异常依靠"让单位进入浮空状态机"来控制单位；期间，单位会被**浮空与缚地以外的
//	  任何机制**视为飞行单位。缚地异常依靠"激活单位的缚地控制器"；期间，单位会被
//	  **浮空与缚地以外的任何机制**视为地面单位。
//	  行动类型（数据）为飞行的单位、以及**已持有浮空异常**的单位**无法被施加浮空Buff**。
//	  **若其持有缚地异常**，将可以无视上述条件……**若本次施加的Buff还携带浮空强化异常**，
//	  本次Buff将可以无视"已持有浮空异常"这一条限制。
//	  ===对高重量单位时间减半===
//	  当施加的Buff中包含浮空或缚地异常效果时，**不论目标是否持有相应免疫**，只要当前的
//	  重量属性**高于3**，本Buff的持续时间都将减半（**如果两个异常效果都有则会累乘至
//	  四分之一**）。由于直接对Buff的持续时间做手脚，**即使Buff期间单位的重量变化也无法
//	  影响Buff的持续时间**。
//	  ===浮空缚地叠加===
//	  当尝试将浮空单位缚地、或将缚地单位浮空时，单位的具体状态会取决于单位的浮空Buff
//	  数量与缚地Buff数量：> ⇒ 与只有浮空异常时一样变为浮空；< ⇒ 变为缚地；
//	  = ⇒ **原本是飞行单位的会变为浮空，原本是地面单位的会变为缚地**。
//	  一旦发生浮空缚地叠加，浮空与缚地的自不可叠加都会被"解除"来允许玩家进行"抵消"。」

// airKind 是"别的机制怎么看这个单位"的行动方式。
type airKind int

const (
	airGround airKind = iota //: 被当作地面单位
	airFlying                //: 被当作飞行单位
)

// levitateBuffApplies 报告"这一次**浮空**Buff 能不能挂上"。
//
// 不可施加的两种情形（原文并列，**不是一种**）：
//   - 行动类型（数据）为飞行；
//   - **已持有浮空异常**。
//
// 两种例外：
//   - 持有**缚地**异常 ⇒ 两条都可无视（允许玩家"抵消"）；
//   - 本 Buff 携带**浮空强化** ⇒ **只**无视"已持有浮空异常"那一条，
//     行动类型为飞行仍然挂不上（原文那句限制只点了后一条）。
func levitateBuffApplies(unitIsFlying, hasLevitate, hasGround bool, carriesForce bool) bool {
	if unitIsFlying && !hasGround {
		return false
	}
	if hasLevitate && !hasGround && !carriesForce {
		return false
	}
	return true
}

// groundBuffApplies 是上面那条的**镜像**（缚地 Buff）。
//
// ⚠ 上一版就是漏了这个镜像。原文：「行动类型（数据）**不为飞行**的单位、以及已持有
// 缚地异常的单位无法被施加缚地Buff；若其持有浮空异常，将可以无视上述条件」。
func groundBuffApplies(unitIsFlying, hasLevitate, hasGround bool, carriesForce bool) bool {
	if !unitIsFlying && !hasLevitate {
		return false
	}
	if hasGround && !hasLevitate && !carriesForce {
		return false
	}
	return true
}

// heavyDuration 实现「对高重量单位时间减半」。
//
// 规则：只要**当前重量高于 3**，且本次 Buff 带浮空和/或缚地，就**各减半一次**——
// 两个异常都有 ⇒ ×0.5×0.5 = **四分之一**。没带这两个异常则不减。
//
// ⚠ 两处容易写错：
//  1. 是**累乘**不是"减半一次"。上一版只减半一次，等于漏掉了四分之一那一档。
//  2. 判定用的是**施加时刻**的重量：原文「即使Buff期间单位的重量变化也无法影响Buff的
//     持续时间」——所以这个函数只在施加时调一次，之后不许按当前重量重算。
//     （这一点与"可抵抗状态生效时间倍率"相反：那个是逐帧乘进流逝速度的。）
//  3. 「不论目标是否持有相应免疫」——本函数**不看免疫**。
func heavyDuration(base, weight float64, carriesLevitate, carriesGround bool) float64 {
	if weight <= 3 {
		return base
	}
	out := base
	if carriesLevitate {
		out *= 0.5
	}
	if carriesGround {
		out *= 0.5
	}
	return out
}

// airStateAfterStack 实现「浮空缚地叠加」时单位最终是什么状态。
//
// 比数量：浮空多 ⇒ 浮空；缚地多 ⇒ 缚地；**相等** ⇒ 看单位**原本**是飞行还是地面
// （原本飞行取浮空，原本地面取缚地）。
//
// ⚠ 原文最后一句「当任意浮空Buff与缚地Buff结束时，单位的状态都会根据双方的数量发生
// 更新」被该页自己标了**（存疑）**。本函数给的是"按数量重算"这一读法，
// 调用方在实现"某个 Buff 结束"时请照这句存疑标注处理，不要当成已确证口径。
func airStateAfterStack(originallyFlying bool, levitateBuffs, groundBuffs int) airKind {
	switch {
	case levitateBuffs > groundBuffs:
		return airFlying
	case levitateBuffs < groundBuffs:
		return airGround
	default:
		if originallyFlying {
			return airFlying
		}
		return airGround
	}
}

// ⚠ 本文件**不含**近地悬浮／轨地滑行与起飞：三者口径已取证（原文存
// tmp/prts/页-行动方式.txt），但按项目经理通告 #2 三.1「停止新增内核」，
// P4 剩余条目挂起，等接线清零到一半再续。取证结论已写进
// `docs/mechanics-dictionary.md`，续做时不必重新抓页。
//
// ⚠ 那句「**注意，起飞的干员仍然是地面单位，不是飞行单位**」也一并登记在文档里：
// 起飞**不改行动方式**，它只改阻挡与被攻击关系，别把它当成浮空的一种。
