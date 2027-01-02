package main

// operators.go：规格里 `operators` 那一串——**按部署顺序、每个部署人次一份干员规格**
// （丙阶段四·第二十四批）。
//
// ## 权威
//
// 一处拼起来的：
//
//	spec.py:1230-1233   operators.append(_operator_spec(inp, d))   ← sorted(sch.deployments, key=time)
//	spec.py:681-842     _operator_spec                              ← 顶层 13 键 ＋ 22 个条件键
//
// 之所以与 `deploys` 共用 `BuildDeployRows`：原版这两个键是**同一个循环里的两次
// append**，次序只能有一份口径（见 `specdeploys.go::DeployRow`）。
//
// ## 这一段落地的是哪 33 个键（判据眼里的「段 A」）
//
//	无条件 13：char_id / name / cell / max_hp / atk / def / res / interval /
//	           damage_type / block_cnt / deploy_cost / redeploy_time / range
//	条件 12：  nation_id / profession                                    （取值非空才送）
//	           splash_radius / splash_scale / splash_damage_scale /
//	           highland_splash_scale / highland_splash_sluggish          （radius > 0 才送）
//	           combo_hits / combo_hit_scale / combo_damage_scale         （hits > 1 才送）
//	           power_attack_count / power_attack_scale                   （count > 0 才送）
//	天赋派生 8：heals / blessing_save / blessing_self_freeze / regen_aura /
//	           team_auras / talent_dodge_phys / talent_dodge_arts / shield
//
// ★ **是 33 不是 34**：`_operator_spec` 一共产出 **35** 个键（13 ＋ 22），
// 段 A 33 ＋ 段 B 2 ＝ 35。这一行是现数的，不是抄来的。
//
// ★ 另有 **1 个「Go 独有键」**（判据那一侧的 `GO_ONLY`）：`hp_drain_per_sec`
// ——职业特性「自身生命会不断流失」（怪杰）的速率。Python 的 `_operator_spec`
// **不送**它（它不是「Python 有、Go 没有」的 `unported`，方向正相反），
// 而 `wire.go::OperatorSpec` 里要有它、`sim.go::traitDrainTick` 要读它。
// ⇒ 判据的身份等式是 **段 A 33 ＋ 段 B 2 ＋ GO_ONLY 1 ＝ wire 的 36 个键**。
//
// ★ 标着「段 B」的那个数字是**判据那一侧的**分段（`check_operators_go.py` 的
// `PORTED` / `UNPORTED`），不是本文件的分段——本文件只负责「产出」。
//
// ## 真正要搬的不是 `inp`，是**活对象**
//
// `_operator_spec` 只读三个 `inp.<attr>`（`range_provider` / `heals` / `effect_source`），
// 而它读 `op.<29 个属性> ＋ d.<3 个>`。那 29 ＋ 3 个名字在这里以常量形式
// **自报**（`OperatorViewFields` / `OperatorDeployFields`），判据拿 `ast` 从
// `spec.py` 里抽一遍与它**双向比对**——「我以为的清单」不能当清单用。
//
// ## 两条**现算**的结构性守卫（判据里重量，非 0 即红）
//
//  1. `op.current_range_id()`：技能改写范围那条。取规格发生在跑之前，
//     那时 `skill_active` 恒为 False ⇒ 恒 `None` ⇒ 走干员自己的 rangeId。
//     Go 这一侧**没有**「技能改写范围」这条路；哪天它非空了，这一段就不成立。
//  2. `op.redeploy_time`：`kw` 里**没有**这个键（`verify.py:314-355` 逐行可查），
//     所以它恒等于 `OperatorView` 的默认值 **70.0**。Go 送的就是这个常量——
//     不是 `respawnTime`（面板里那个数**没有**被 `_operator_spec` 读到）。
//
// ## 具名缺口（不许静默）
//
//  * `normalize_direction` 的**别名表**（`right` / `R` / `右` …）未读——与
//    `range.go` 同一口径：四个正名以外的朝向**大声失败**。原版那条路会
//    `except Exception: pass` 悄悄退化成「自身格 ＋ 前方三格」，Go 不照抄那个静默。
//  * 段 B 剩的 2 个键（`skill` / `active`）**不产出**，具名进 `unported`
//    （见 `OperatorUnported`）。

import (
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/mechanisms"
	"sort"
	"strings"
)

const (
	//: `spec.py` 的 `MIN_INTERVAL`（与 `operator_view.py:42-43` 同源）。
	opsMinInterval = 0.05
	//: `OperatorView.redeploy_time` 的默认值——`kw` 里没有这个键，所以恒是它。
	opsRedeployDefault = 70.0
)

// OperatorUnported 是 `_operator_spec` 会产出、而 Go 这一轮**不产出**的 2 个键。
//
// ★ **逐条写清「为什么是它」**——不写清楚，`unported` 会变成一个没人敢动的黑洞：
//
//	skill / active  要 `skills.skill_spec(inp, d)`（`skills.py:277-317`）：整段
//	                技能效果装配，`op.skill.effects` 那一层 Go 还没有。★ 而且
//	                **24 份夹具的 64 人次里 `deploys[*].skill` 全是 0**
//	                （现数 `{'0': 64}`）⇒ 这一支在真夹具上**零行使**，
//	                接它之前得先造一份绑了 `SkillLevel` 的合成计划。
//
// ★ `shield` **已经产出**（`shieldOf`，见下面那一段的说明）：它读的是
// `d.talents[*].effects` 的五个 `shield_*` 字段（`_shield_of` 取 cap 的较大者），
// 而那一族字段由 `apply_text_rules` 的「护盾破裂」支写出来——判据**只认正文**，
// 天赋侧全库只有两条命中（泥岩「沃土予身」6 档、空弦「铁弦」2 档，现数）。
//
// ★ 上一轮在这里的 `heals` **已经产出**（见 `OperatorUnportedReady` 的说明）。
//
// ★ 这一份是**具名的**：判据会把它与 Go 应答里的 `unported` 做**双向集合比对**
// （像 `check_spawns_go.py` 那样），并每次运行重量一次「Python 那一侧实际送出了
// 其中几个」——哪天 Go 接上了，这里会先红，而不是等到某次对拍少送一个键。
var OperatorUnported = []string{}

// ★ **2026-09-24 起这份清单为空**：`skill` / `active` 两个键 Go 自己产出了
// （`skillbind.go`：槽号 0⇒技 1、等级取 7、黑板走键表算 active 快照）。
// 上面那整段「为什么先不接」的理由因此**整段作废**——尤其是「24 份夹具的
// `deploys[*].skill` 全是 0 ⇒ 这一支零行使」那句：按项目记录 2026-09-24 的口径，
// `skill: 0` 是**默认技能＝技 1**，那不是零行使，是 **64 / 64 人次都在用**。
// ★ 留一个空切片而不是删掉这个变量：判据那一侧靠它做**双向集合比对**
// （「Go 的 unported 与判据的清单逐名相等」），删掉变量会让那条比对失去对象。

// OperatorUnportedReady 已**清空**（原来只有 `heals`）。
//
// `heals` 现在**已产出**（`TextDerived.Heals`，与 Python 同判据同数据源，
// 64 人次里 9 次被行使）。留着这个空表是为了让判据那边的同名守卫继续存在：
// 它答的是「`unported` 里还有没有**其实已经能搬**的条目」——
// 清空之后那句守卫变成「必须为空」，一旦谁再往里塞一条能搬的，它会红。
var OperatorUnportedReady = []string{}

// OperatorViewFields 是 `_operator_spec` 读 `op` 的 **29** 个属性名（含 4 个方法）。
//
// 判据用 `ast` 从 `spec.py` 的 `_operator_spec` 里现抽一份（`op.<x>` 与
// `getattr(op, "<x>", …)` 两种写法），与这里的**双向**比对。
var OperatorViewFields = []string{
	"attack_interval", "attack_speed", "attack_type", "block_cnt", "char_id",
	"combo_damage_scale", "combo_hit_scale", "combo_hits",
	"current_atk", "current_defense", "current_range_id", "current_res",
	"deploy_cost", "direction", "elite", "heals",
	"highland_splash_scale", "highland_splash_sluggish", "max_hp", "name",
	"nation_id", "position", "power_attack_count", "power_attack_scale",
	"profession", "redeploy_time", "splash_damage_scale", "splash_radius",
	"splash_scale",
}

// OperatorDeployFields 是 `_operator_spec` 读 `d` 的 3 个属性名。
var OperatorDeployFields = []string{"direction", "position", "talents"}

// OperatorOut 是 `operators[i]` 的一条。
//
// ★ 为什么**不**直接用 `wire.go::OperatorSpec`：那个结构体是给模拟器**读**的，
// 它的条件键靠 `omitempty` 表达「不送」——而 `splash_scale` 这一个是
// 「送、且值可以是 `0.0`」：`omitempty` 会把它静默吃掉，症状是 Python 有键、
// Go 没有，而两边的**数值**对得上（判据只看值就抓不到）。
// 所以这里用**指针**表达存在性，键名与 `OperatorSpec` 逐个相同；
// 判据比对「（Go 实际送出的键集 − GO_ONLY）∪ unported ＝ `OperatorSpec`
// 的 36 个键减去 GO_ONLY 的 1 个」——三分类的等式见 `check_operators_go.py` §7。
type OperatorOut struct {
	CharID string `json:"char_id"`
	Name   string `json:"name"`
	Cell   [2]int `json:"cell"`

	MaxHP                 float64            `json:"max_hp"`
	ATK                   float64            `json:"atk"`
	DEF                   float64            `json:"def"`
	RES                   float64            `json:"res"`
	AttackInterval        float64            `json:"interval"`
	DamageType            string             `json:"damage_type"`
	BlockCnt              int                `json:"block_cnt"`
	DeployCost            int                `json:"deploy_cost"`
	RedeployTime          float64            `json:"redeploy_time"`
	Range                 [][2]int           `json:"range"`
	AttackSpeedWhenFree   float64            `json:"attack_speed_when_free,omitempty"`
	HPAttackSpeed         *HPAttackSpeedSpec `json:"hp_attack_speed,omitempty"`
	EnemyCountAttackSpeed *EnemyCountASPD    `json:"enemy_count_attack_speed,omitempty"`
	AttackTiming          *AttackTimingSpec  `json:"attack_timing,omitempty"`

	NationID           *string `json:"nation_id,omitempty"`
	Profession         *string `json:"profession,omitempty"`
	AnimationSkillSlot int     `json:"animation_skill_slot,omitempty"`
	RangedPosition     bool    `json:"ranged_position,omitempty"`
	//: 阵营代号（`operator.group_id`，如 `sui`）。与上面两条同一姿势：
	//: 取不到就不送。消费者是黍「天有四时」的【岁】干员计数。
	GroupID *string `json:"group_id,omitempty"`

	//: ---- 职业特性：生命流失（怪杰那一族）----
	//:
	//: 与上面那两条_条件键_**同一姿势**：用**指针**表达存在性，`> 0` 才送。
	//: 为什么 0 就不送（而不是像 `splash_scale` 那样「送、且值可以是 0」）：
	//: `readHPDrain` 的「没有这条特性」**本来就返回 0.0**（特性正文不含那句话
	//: ⇒ 直接 0），而 Python 那侧**根本不送这个键**（`GO_ONLY`）。也就是说
	//: 「送一个 0」在这条通道里没有任何对应的含义——它只会让「这位没有这条特性」
	//: 与「这位有、速率是 0」长得一样，而后者不存在。
	//:
	//: ⚠ `omitempty` 在这里是**语义的一部分**：它让「没有这条特性」表现为
	//: **键缺席**，与 `wire.go::OperatorSpec.HPDrainPerSec` 的 0 同义
	//: （`sim.go::traitDrainTick` 判的就是 `rate <= 0`）。
	//: ⚠ 别拿 `frontend/operator_view.py:179` 的 `self.hp_drain_per_sec = 0.0`
	//: 当反例：那是**另一条路**的视图，不是模拟器读的这份规格。
	HPDrainPerSec *float64 `json:"hp_drain_per_sec,omitempty"`
	//: 特性「攻击附带停顿」的**秒数**（梓兰 凝滞师，特性黑板 `sluggish`）。
	//: 减速比例**不在这里**——那是全局常数 80%（项目记录 2026-09-25 裁定）。
	SlowOnHitSec *float64 `json:"slow_on_hit_sec,omitempty"`
	//: 特性「可以进行远程攻击，但攻击力降低至 v」的 v（月见夜 领主）。
	//: ⚠ 判据是**目标有没有被她挡住**（项目记录 2026-09-25 裁定），不是格子几何。
	//: **「没有这条」是 1.0**（乘数），所以只在 v ≠ 1 时才送。
	RangedAtkScale          *float64                 `json:"ranged_atk_scale,omitempty"`
	SkillRangedExemption    *SkillRangedExemption    `json:"skill_ranged_exemption,omitempty"`
	FriendlyHealRestriction *FriendlyHealRestriction `json:"friendly_heal_restriction,omitempty"`
	ExactModuleTalent       *ExactModuleTalent       `json:"exact_module_talent,omitempty"`
	//: 特性「击杀敌人后获得 N 点部署费用」（翎羽 冲锋手）。**「没有这条」是 0。**
	KillCostOnKill *int `json:"kill_cost_on_kill,omitempty"`
	//: 同一条特性的后半句「撤退时返还初始部署费用」。消费者是撤退动作。
	RetreatRefund *bool `json:"retreat_refund,omitempty"`

	//: ---- 技能那一支（2026-09-24 起由 Go 自己产出）----
	//:
	//: 与 `wire.go::OperatorSpec` 的 `Skill` / `Active` 同名同形。在那之前，
	//: 这两个键在 `OperatorUnported` 里（「Python 有、Go 没有」）——现在是 Go 自己算。
	//: 口径见 `skillbind.go` 的文件头：槽号 `0` ⇒ 技 1；等级取 7。
	WangSource       *WangSourceSpec            `json:"wang_source,omitempty"`
	Chen3Source      *Chen3SourceSpec           `json:"chen3_source,omitempty"`
	LingSource       *LingSourceSpec            `json:"ling_source,omitempty"`
	WisdelSource     *WisdelSourceSpec          `json:"wisdel_source,omitempty"`
	EntelechiaSource *EntelechiaSourceSpec      `json:"entelechia_source,omitempty"`
	SakikoSource     *SakikoSourceSpec          `json:"sakiko_source,omitempty"`
	ShuSource        *ShuSourceSpec             `json:"shu_source,omitempty"`
	AsclnSource      *AsclnSourceSpec           `json:"ascln_source,omitempty"`
	LogosSource      *LogosSourceSpec           `json:"logos_source,omitempty"`
	TyphonSource     *TyphonSourceSpec          `json:"typhon_source,omitempty"`
	OxiSource        *OxiSourceSpec             `json:"oxi_source,omitempty"`
	TockaSource      *TockaSourceSpec           `json:"tocka_source,omitempty"`
	McnistSource     *McnistSourceSpec          `json:"mcnist_source,omitempty"`
	UlpiaSource      *UlpiaSourceSpec           `json:"ulpia_source,omitempty"`
	RadianSource     *RadianSourceSpec          `json:"radian_source,omitempty"`
	DminonSource     *DminonSourceSpec          `json:"dminon_source,omitempty"`
	Sbell2Source     *Sbell2SourceSpec          `json:"sbell2_source,omitempty"`
	CustomSources    map[string]json.RawMessage `json:"custom_sources,omitempty"`
	BlockCamo        *MechBlockCamoConfig       `json:"block_camo,omitempty"`
	Skill            *SkillSpec                 `json:"skill,omitempty"`
	Active           *Profile                   `json:"active,omitempty"`

	//: **只在本进程内用**：这一位干员的技能黑板里落在首发表之外的键。
	//: 不出去（`json:"-"`）——出去的那一份是 bundle 上汇总+去重的 `SkillUnknownKeys`，
	//: 逐人一份会把同一个键重复报很多遍，读的人反而看不出「一共缺哪几个键」。
	SkillUnknownKeys []string         `json:"-"`
	Placeholders     []mechanisms.Gap `json:"mechanism_placeholders,omitempty"`

	//: **天赋折进面板的那三个比例**（`talentpanel.go`），原样透出给判据。
	//:
	//: ★ 为什么必须出去：Go 与 Python 在这一点上**有意分道扬镳**
	//: （项目记录 2026-09-24：不用管 Python，Go 折、Python 不折）。判据要比「两边一致」，
	//: 就得知道**Go 乘了多少**才能把两边还原到同一个量；否则它只能报红，
	//: 而那是把「已登记的口径差」当成缺陷。判据**不猜、不手抄**——这一栏由 Go 自己报。
	TalentPanelMods map[string]float64 `json:"talent_panel_mods,omitempty"`

	//: ---- 天赋的**非面板**效果（2026-09-25，`talenteffects.go`）----
	//:
	//: 每个键以**指针 ＋ omitempty** 出去：「没有这一条」与「有这一条、值是 0」
	//: 必须分得开（本仓记过：用带 `omitempty` 的裸值会让两者长得一样）。
	TalentDeploySP          *float64  `json:"talent_deploy_sp,omitempty"`
	TalentProcScales        []float64 `json:"talent_proc_scales,omitempty"`
	TalentProcProbabilities []float64 `json:"talent_proc_probabilities,omitempty"`
	TalentProcFactor        *float64  `json:"talent_proc_factor,omitempty"`
	TalentExtraHealProb     *float64  `json:"talent_extra_heal_prob,omitempty"`
	TalentDodgeOnHeal       *float64  `json:"talent_dodge_on_heal,omitempty"`
	TalentDodgeSeconds      *float64  `json:"talent_dodge_seconds,omitempty"`
	//: 概率事件的抽样种子（与 `wire.go::OperatorSpec.RNGSeed` 同名同形）。
	//: 建规格时**显式**写默认值：留空会让「没写」与「写了 0」在 JSON 上长得一样，
	//: 而读规格的人无从判断这条时间线是用哪个 seed 采出来的。
	RNGSeed uint64 `json:"rng_seed,omitempty"`
	//: 这一位的天赋黑板里、**键表之外**的键（排序去重）。与 `SkillUnknownKeys`
	//: 同一个姿势：逐位的这一份只在本进程内用，汇总去重的在 bundle 上。
	TalentUnknownKeys []string `json:"-"`

	SplashRadius           *float64 `json:"splash_radius,omitempty"`
	SplashScale            *float64 `json:"splash_scale,omitempty"`
	SplashDamageScale      *float64 `json:"splash_damage_scale,omitempty"`
	HighlandSplashScale    *float64 `json:"highland_splash_scale,omitempty"`
	HighlandSplashSluggish *float64 `json:"highland_splash_sluggish,omitempty"`

	ComboHits        *int     `json:"combo_hits,omitempty"`
	ComboHitScale    *float64 `json:"combo_hit_scale,omitempty"`
	ComboDamageScale *float64 `json:"combo_damage_scale,omitempty"`

	PowerAttackCount *int     `json:"power_attack_count,omitempty"`
	PowerAttackScale *float64 `json:"power_attack_scale,omitempty"`

	//: ---- 天赋派生（段 B 的第一批）----
	//:
	//: ⚠ 这七个键**不用** `wire.go` 的 `TeamAuraSpec` / `RegenAuraSpec`：
	//: 那两个结构体的 json 标签带 `omitempty`，而 Python 那边 `atk_pct` /
	//: `def_pct` / `nation_mult` 是**每次都送**的（值可以是 0）。用它们会让
	//: 「Go 少一个键」与「Python 送了个 0」长得一样，而**数值本身对得上**
	//: ——判据只比值就抓不到这一类。所以这里用裸 map／指针，键完全由我们写。
	Heals               *bool   `json:"heals,omitempty"`
	HealTargets         int     `json:"heal_targets,omitempty"`
	GlobalRegenATKRatio float64 `json:"global_regen_atk_ratio,omitempty"`
	//: 特性正文含「技能可以治疗友方单位」（守护者那一族）：**技能开启期间**平A 变成治疗。
	//: 与 `Heals` 互补，两个键可以同时不出（普通输出手）。
	HealsOnSkill *bool `json:"heals_on_skill,omitempty"`
	//: 特性正文含「优先攻击空中单位」（狙击·速射手那一族）：选目标时**飞行单位优先**。
	//: 「优先」不是「只能」——范围里只有地面单位时照打（过滤掉会让速射手在无空中
	//: 单位的关卡里一次都不出手）。
	AirPriority *bool `json:"air_priority,omitempty"`
	//: 特性正文含「同时攻击阻挡的所有敌人」（泡普卡）：一次出手打**她自己挡住的全部**，
	//: 而不是「范围内所有人」。
	AttacksAllBlocked *bool `json:"attacks_all_blocked,omitempty"`
	//: **天赋**正文含「优先攻击防御力最高的敌人」（史都华德）：选目标时防御力高的优先。
	PreferHighestDef *bool `json:"prefer_highest_def,omitempty"`
	PreferHeaviest   *bool `json:"prefer_heaviest,omitempty"`
	//: **天赋**正文含「优先攻击使用远程武器的敌人」（安德切尔）：`ApplyWay == RANGED` 优先。
	PreferRanged       *bool            `json:"prefer_ranged,omitempty"`
	BlessingSave       *float64         `json:"blessing_save,omitempty"`
	BlessingSelfFreeze *float64         `json:"blessing_self_freeze,omitempty"`
	RegenAura          map[string]any   `json:"regen_aura,omitempty"`
	TeamAuras          []map[string]any `json:"team_auras,omitempty"`
	TalentDodgePhys    *float64         `json:"talent_dodge_phys,omitempty"`
	TalentDodgeArts    *float64         `json:"talent_dodge_arts,omitempty"`

	//: ---- 段 B 第二批：`_shield_of` ----
	//:
	//: ★ 直接用**消费者的** `wire.go::ShieldSpec`，不另立一个同键结构体：
	//: 这五个键（`max_layers` / `layers` / `interval` / `break_heal_ratio` /
	//: `break_sp`）**一个口径一个宿主**——生产侧与消费侧各写一份，
	//: 迟早漂成两个契约（`sim.go:607` 就是读它的那一处）。
	//:
	//: ⚠ 与上面那七个**相反**：那些不能用 `wire` 的类型，是因为那两族结构体的
	//: json 标签带 `omitempty`（值 0 会被静默吃掉）。`ShieldSpec` 的五个内部键
	//: **都没有 `omitempty`**，所以它能原样当生产侧的落点；「没有护盾」由
	//: **指针为 nil** 表达（`omitempty`），与 Python 的 `None` 同义。
	Shield *ShieldSpec `json:"shield,omitempty"`
}

// OperatorsParams 是这次构造的**入参回执**（人读的痕迹，判据不看它）。
type OperatorsParams struct {
	Plan   string `json:"plan"`
	Roster string `json:"roster"`
	//: `getattr(inp, "heal_mode", "range")`——只影响 `regen_aura.strict` 那一位
	//: （`target` = 严格读法：只算光环落地之后才进场的友方）。**生产路径恒
	//: `range`**，所以这一位由调用方给定、判据两侧各跑一次（与 `p3r_armed` 同形）。
	HealMode string `json:"heal_mode,omitempty"`
}

// OperatorsBundle 是 `operators` 命令的一整份应答。
type OperatorsBundle struct {
	Operators    []OperatorOut
	Unported     []string
	Covered      map[string]int
	Scanned      int
	Params       OperatorsParams
	ViewFields   []string
	DeployFields []string
	//: **技能黑板里落在首发表之外的键**（排序去重）。空＝这一批技能恰好都在表里。
	//:
	//: ★ 为什么单独一栏而不是只留一个计数：验收标准是「落在表外的新键要**具名**
	//: 出现在覆盖账上」。**计数说不出是哪个键**，而「是哪个键」正是下一步要补的东西。
	SkillUnknownKeys []string
	//: **天赋黑板里落在首发表之外的键**（同一套汇总/去重/排序，与技能那一栏分账）。
	//: 空＝这一批天赋恰好都在表里；非空要能**指名**——验收标准就是这一条。
	TalentUnknownKeys []string
	Placeholders      []mechanisms.Gap
}

// OperatorsCoveredKeys 是 `covered` 的**全部**计数器。
//
// ★ 全部预置为 0 再往上加，不用「有才出现」的 map：漏一个键的症状是
// 「这一档没被行使到」与「这一档的计数器根本不存在」长得一模一样，
// 而后者会让两侧的行使计数对账**静默少比一项**（判据的尺子少一格）。
var OperatorsCoveredKeys = []string{
	"range_code_in_table", "range_code_missing", "range_origin_added",
	"nation_id_empty", "profession_empty",
	"splash_radius_nonzero", "highland_splash_scale_nonzero",
	"highland_splash_sluggish_nonzero",
	"combo_hits_gt1", "power_attack_count_gt0",
	//: ---- 段 B 第一批（天赋派生）----
	"heals_true", "heals_on_skill_true", "air_priority_true",
	"attacks_all_blocked_true", "prefer_highest_def_true", "prefer_ranged_true",
	"slow_on_hit_nonzero", "ranged_atk_scale_nonzero", "kill_cost_on_kill_nonzero",
	"retreat_refund_true",
	"blessing_nonzero", "regen_aura_nonzero",
	"team_auras_nonzero", "talent_dodge_nonzero",
	"regen_strict_true", "regen_strict_false",
	//: ---- 段 B 第二批 ----
	//: `shield` 非空的人次（**不是**「字段非空」那种空口径：它数的是
	//: `_shield_of` 真的返回了一份配置的那些人次）。判据那一侧**独立**再数一遍
	//: （`check_operators_go.py::live_counters`），两数不等即红。
	"shield_nonzero",
	//: ---- 技能那一支（2026-09-24）----
	//: 三名会计：绑上的部署人次／没有技能槽的人次／**未识别黑板键的实例数**。
	//: ⚠ 第三个数是**覆盖账**：它回答「这一批技能里有多少个键落在首发表之外」。
	//: 零要有理由（这一批恰好都在表里），非零要能指名——名字走
	//: `OperatorsBundle.SkillUnknownKeys`（同一个响应里）。
	"skill_bound", "skill_none", "skill_unknown_key_instances",
	//: ---- 天赋的非面板效果（`talenteffects.go`，2026-09-25）----
	//: 四个**行使计数器**（不是「字段非空」：每一位都要它这一项真的非零才 +1）＋
	//: 一个**未识别键实例数**。零要有理由，非零要能指名——名字走
	//: `OperatorsBundle.TalentUnknownKeys`（同一个响应里）。
	"talent_deploy_sp", "talent_proc", "talent_extra_heal",
	"talent_dodge_on_heal", "talent_unknown_key_instances",
}

// newOperatorsCovered 造一张**每个键都在、值为 0** 的计数表。
func newOperatorsCovered() map[string]int {
	out := make(map[string]int, len(OperatorsCoveredKeys))
	for _, k := range OperatorsCoveredKeys {
		out[k] = 0
	}
	return out
}

// ---------------------------------------------------------------- 取值小工具

// totalRequire 取一个**必须有**的面板项（原版是 `float(t["atk"])` 这种写法，
// 缺键会 `TypeError`）。缺键在这里也要**大声失败**，不许静默给 0——
// 静默给 0 的症状是「这名干员面板是 0」，而规格看上去是完整的。
func totalRequire(m map[string]any, key string) (float64, error) {
	v, ok := m[key]
	if !ok {
		return 0, fmt.Errorf("面板 total 里没有 %s", key)
	}
	f, ok := toFloat(v)
	if !ok {
		return 0, fmt.Errorf("面板 %s 不是数：%T", key, v)
	}
	return f, nil
}

// totalOrDef 复刻 `float(t.get(k, d) or d)`：键不在用 d，值是 0 也用 d。
func totalOrDef(m map[string]any, key string, def float64) (float64, error) {
	v, ok := m[key]
	if !ok {
		return def, nil
	}
	f, ok := toFloat(v)
	if !ok {
		return 0, fmt.Errorf("面板 %s 不是数：%T", key, v)
	}
	if f == 0 {
		return def, nil
	}
	return f, nil
}

// pyOrOne 复刻 `float(getattr(op, k, 1.0) or 1.0)`——**「没有这条」是 1.0**。
// 写成 0 会让每一位没有这条的干员在 Go 那边被当成 0 倍率。
func pyOrOne(v float64) float64 {
	if v == 0 {
		return 1.0
	}
	return v
}

// ---------------------------------------------------------------- 范围

// operatorRangeCode 复刻 `verify.py:204-207` 的 `range_id_of`：
// `phases[clamp(elite)].rangeId or "1-1"`。
//
// ⚠ 夹取与 `OperatorStatsFor` 的**大声失败**不同口径：原版这里 `min` 到最后一阶，
// 所以 `elite` 越界在取范围这一步不会报错。照抄。
func operatorRangeCode(charID string, elite int) (string, error) {
	tbl, err := loadCharTable()
	if err != nil {
		return "", err
	}
	raw, ok := tbl[charID]
	if !ok || string(raw) == "null" {
		return "", fmt.Errorf("character_table 里没有 %q", charID)
	}
	var c struct {
		Phases []struct {
			RangeID string `json:"rangeId"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", fmt.Errorf("%s 的 phases 解析失败：%w", charID, err)
	}
	if len(c.Phases) == 0 {
		return "", fmt.Errorf("%s 一个精英阶段都没有", charID)
	}
	e := elite
	if e < 0 {
		e = 0
	}
	if e > len(c.Phases)-1 {
		e = len(c.Phases) - 1
	}
	code := c.Phases[e].RangeID
	if code == "" {
		code = "1-1"
	}
	return code, nil
}

// fortressSubProfession 是**要塞**的子职业代号。
//
// 它是「这一位的攻击范围要不要补上自身格」这条判据的唯一依据。
const fortressSubProfession = "fortress"

// operatorCoversSelfCell 判这一位的攻击范围要不要**补上自身格 `(0,0)`**。
//
// 判据：**子职业 == `fortress`（要塞）**。其余一律不补。数据驱动，
// **不按干员名硬编码**。
//
// # 为什么不是「阻挡数 > 0」
//
// 曾经用过 `blockCnt > 0` 那条判据（Python 侧写成 `block_of=lambda c, e: 1`）。
// 它是**错的**，而且是**双向**错的：
//
//   - 要塞（`fortress`）的阻挡数确实 > 0，但**普通近战也 > 0**——
//     那条判据把「补自身格」发给了所有近战，只是其中大多数范围代号
//     （73 个里的 64 个）本来就含 `(0,0)`，**补了也看不出来**，所以一直没暴露；
//   - 攻城手（`siegesniper`）的阻挡数也是 **1**（> 0）⇒ 那条判据还让攻城手
//     **多补**了一格，而与游戏行为相反（见下）。数据与判据在这一点上原本就是矛盾的。
//
// 阻挡数刻画的是「能挡几个人」，与「攻击范围盖不盖自己脚下」是两件事。
//
// # 为什么只有要塞补
//
//   - **要塞**：prts.wiki 那 3 位（号角／火哨／灰毫）的页面都写着
//     *※通常情况下，该干员的攻击范围为自身所在地块＋常规攻击范围组成的复合攻击范围*。
//     「自身所在地块」入范围，所以补。要塞是**近战**（`position == "MELEE"`），
//     而敌人会被它挡在**面前一格**、并不会站到它脚下——所以这一格**不是**
//     「打自己挡住的人」用的（那是阻挡数那条旧判据编出来的理由），
//     它就是 wiki 明写的复合范围本身。
//   - **攻城手**：那 6 位（提丰／早露／熔泉／埃拉托／铅踝／矩）的页面**都没写**这一条，
//     特性只有「优先攻击重量最重的敌人」；数据侧一致——`4-3`／`4-4` 的 `grids` 不含 `(0,0)`。
//     机制上也讲得通：**高台格上出现敌人只有一种情形——飞行敌人**，
//     而**攻城手打不到飞过自己头顶的敌人** ⇒ 自身格确实不该在范围里。
//
// ⇒ 于是 `4-5`／`4-6`（要塞）补、`4-3`／`4-4`（攻城手）不补。
//
// # 为什么读 character_table 而不读 `data/akdb.sqlite` 的 `sub_profession_id`
//
// 两处数据**实测一致**（9 位逐个比过，含装置那条），但这里必须走
// `character_table.json`：
//
//  1. **与 Python 同源**。Python 侧读的就是 `calc.character(cid)["subProfessionId"]`
//     （同一份 `character_table.json`）⇒ 两侧判据**不可能漂**；
//     换成 sqlite 就多了「库与 JSON 版本不一致」这一条分叉路。
//  2. **保住引擎不链 sqlite 这条性质**。`rios-sim/plan.go:16-18` 明确记着：
//     引擎 exe 里 `go version -m` **没有** `modernc.org/sqlite`
//     （链了数据层的 TUI 才有），实测 5,077,504 vs 10,720,000 字节。
//     根包一行都不 import `rios-sim/data`（只有 `cmd/rios-tui/*`、`maa/*` 用）——
//     为了读一列子职业把那 5.6 MB 与启动开销捡回来，是拿最热的路径替最冷的付钱。
//  3. `loadCharTable()` **只留 `char_` 前缀**（`operator.go:191`）⇒ 装置／召唤物
//     （`trap_*` / `token_*`）在这里查不到，与 `loadout.go:169` 同一道闸。
//     顺带把 `notchar2`（`TRAP`）那条分支**结构性地**关掉：装置也引用这 9 个代号里的
//     `2-7`/`4-13`/`4-6`（`trap_099_mhflsb` 眩光手雷 / `trap_316_ubtower` 警戒塔 /
//     `trap_493_xbabal` 追猎发射台，`4-6` 还与要塞**共用**），
//     但它们根本走不到干员路径上。
func operatorCoversSelfCell(charID string) (bool, error) {
	tbl, err := loadCharTable()
	if err != nil {
		return false, err
	}
	raw, ok := tbl[charID]
	if !ok || string(raw) == "null" {
		return false, fmt.Errorf("character_table 里没有 %q", charID)
	}
	var c struct {
		SubProfessionID string `json:"subProfessionId"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return false, fmt.Errorf("%s 的 subProfessionId 解析失败：%w", charID, err)
	}
	return c.SubProfessionID == fortressSubProfession, nil
}

// facingVector 复刻 `geometry.facing`：认不出的一律朝右。
func facingVector(direction string) [2]int {
	switch direction {
	case "Left":
		return [2]int{-1, 0}
	case "Up":
		return [2]int{0, -1}
	case "Down":
		return [2]int{0, 1}
	default:
		return [2]int{1, 0}
	}
}

// degenerateRange 复刻 `range_of` 的退化范围：自身格 ＋ 朝向前方三格。
func degenerateRange(direction string, pos [2]int) [][2]int {
	f := facingVector(direction)
	out := make([][2]int, 0, 4)
	for i := 0; i <= 3; i++ {
		out = append(out, [2]int{pos[0] + f[0]*i, pos[1] + f[1]*i})
	}
	sortRangeCells(out)
	return out
}

// sortRangeCells 复刻 Python 的 `sorted([int(x), int(y)] for …)`：按 (x, y) 字典序。
//
// ⚠ 名字带 `Range` 是**必须的**：本包已经有一个 `sortCells`（`mechspec.go:644`，
// 另一条会话的机制规格在用）。两个都叫 `sortCells` 时 `go build` 直接报
// 「redeclared in this block」——实测撞过一次；这正是「同一个名字在同一个包里
// 只能有一个宿主」在**同一语言内**的样子（跨语言的同名不同义是另一回事）。
func sortRangeCells(cells [][2]int) {
	sort.Slice(cells, func(i, j int) bool {
		if cells[i][0] != cells[j][0] {
			return cells[i][0] < cells[j][0]
		}
		return cells[i][1] < cells[j][1]
	})
}

// operatorRange 复刻 `RangeProvider.__call__` ＋ `geometry.range_of`：
//
//	code = range_id or range_id_of(char_id, elite)
//	cells = 表[code]（⚠ 不是「表里恒含自身格」——73 个代号里 9 个不含）
//	if 取不到 code: 退化范围（自身格 ＋ 前方三格）
//	if coversSelf: cells ∪ {(0,0)}   ← 判据见 `operatorCoversSelfCell`（只有要塞）
//	footprint(cells, direction, position)   ← 旋转 ＋ 平移
//
// ★ `coversSelf` 是**由调用方传进来的**，判据只有一份（`operatorCoversSelfCell`）：
// 这里原来写死「无条件补」，`candidates.go` 那边则是「一例都不补」——
// 同一个干员的**搜索用范围**与**执行用范围**因此是两个集合。
//
// ⚠ 这是一次**语义修正**，不是重构：本函数产出的 `OperatorOut.Range` 就是模拟器
// 选靶吃的那个 `spec.Range`（`sim.go:2747` 的 `inRangeOf`、`:2568` 的医疗选目标、
// `:3648` 的圣山祝福）。原先的无条件补**让攻城手能打自己头顶的飞行单位**，
// 与游戏行为相反（攻城手打不到飞过自己头顶的敌人，见 `operatorCoversSelfCell`）。
//
// ★ 当前语料上**零影响**（已实测，别再重查）：28 份夹具里只有
// `fixtures/hsex8_max.json:66` 部署了一位攻城手（提丰 @ `act31side_ex08`、
// 位置 `[7,2]`、Right、elite 2），而该格 `dwell = 0`
// （`ArrivalIndex` 里没有任何敌人经过它）⇒ 现有夹具的模拟读数一条都不变。
//
// 返回值第二、三个是**行使计数**用的两个标记：代号在不在表里、以及这一次是不是
// 真的靠 `∪ {(0,0)}` 补上了（只有要塞、且那张表不含自身格时才为真）。
func operatorRange(code, direction string, pos [2]int,
	coversSelf bool) ([][2]int, bool, bool, error) {
	switch direction {
	case "Right", "Up", "Left", "Down":
	default:
		//: 原版走 `normalize_direction` 的别名表，认不出就 `except Exception: pass`
		//: 静默退化成「自身格 ＋ 前方三格」。Go 不照抄那个静默——`range.go` 已经
		//: 把这条定成具名缺口（只认四个正名），在集成处同样大声失败。
		return nil, false, false, fmt.Errorf(
			"认不出的朝向 %q（`operators` 只认 Right/Left/Up/Down 四个正名；"+
				"原版的别名表未读，见 range.go 文件头）", direction)
	}
	tbl, err := LoadRangeTable()
	if err != nil {
		return nil, false, false, err
	}
	raw, inTable := tbl[code]
	if !inTable {
		return degenerateRange(direction, pos), false, false, nil
	}
	rel := make(map[Cell]bool, len(raw)+1)
	for _, c := range raw {
		rel[c] = true
	}
	//: 只有要塞补；`added` 的含义是「**这一次真的补上了**」——表里本来就有
	//: `(0,0)` 时它是 false（73 个代号里 64 个属于这种，补了也是恒等）。
	added := false
	if coversSelf && !rel[Cell{0, 0}] {
		rel[Cell{0, 0}] = true
		added = true
	}
	list := make([]Cell, 0, len(rel))
	for c := range rel {
		list = append(list, c)
	}
	fp, err := Footprint(list, direction, pos[0], pos[1])
	if err != nil {
		return nil, false, false, err
	}
	out := make([][2]int, 0, len(fp))
	for _, c := range fp {
		out = append(out, [2]int{c[0], c[1]})
	}
	sortRangeCells(out)
	return out, true, added, nil
}

// ---------------------------------------------------------------- 一条干员规格

// buildOperatorOut 造 `operators[i]`，并把这一次**行使到了哪些条件键**记进
// `covered`（零信息量的绿要防：某个键 64 次一次都没送出去，它的「逐位相等」
// 就是「两边都没有」这种空洞的相等）。
func buildOperatorOut(r DeployRow, covered map[string]int,
	healMode string) (OperatorOut, error) {
	return buildOperatorOutWithInputs(r, covered, healMode, nil)
}
func buildOperatorOutWithInputs(r DeployRow, covered map[string]int, healMode string, inputs *buildInputs) (OperatorOut, error) {
	if inputs != nil {
		e := r.Entry
		key := opOutCacheKey{
			planIdx:    r.PlanIdx,
			charID:     e.CharID,
			operator:   r.Operator,
			elite:      e.Elite,
			level:      e.Level,
			hasTrust:   e.Trust != nil,
			potential:  e.Potential,
			skill:      r.Skill,
			skillLevel: r.SkillLevel,
			mastery:    r.Mastery,
			autoSkill:  r.AutoSkill,
			direction:  r.Direction,
			pos:        r.Position,
			healMode:   healMode,
			adjHG:      r.AdjacentHighground,
			walkables:  len(r.WalkableCells),
		}
		if e.Trust != nil {
			key.trust = *e.Trust
		}
		if e.Module != nil {
			key.module = *e.Module
		}
		if e.ModuleLevel != nil {
			key.modLevel = *e.ModuleLevel
		}
		inputs.opOutMu.Lock()
		if inputs.opOuts == nil {
			inputs.opOuts = map[opOutCacheKey]*opOutEntry{}
		}
		entry := inputs.opOuts[key]
		if entry == nil {
			entry = &opOutEntry{}
			inputs.opOuts[key] = entry
		}
		inputs.opOutMu.Unlock()
		entry.once.Do(func() {
			localCov := map[string]int{}
			entry.value, entry.err = buildOperatorOutUncached(r, localCov, healMode, inputs)
			entry.covered = localCov
		})
		if entry.err != nil {
			return OperatorOut{}, entry.err
		}
		if covered != nil {
			for k, v := range entry.covered {
				covered[k] += v
			}
		}
		cloned := entry.value
		if len(entry.value.TalentPanelMods) > 0 {
			m := make(map[string]float64, len(entry.value.TalentPanelMods))
			for k, v := range entry.value.TalentPanelMods {
				m[k] = v
			}
			cloned.TalentPanelMods = m
		}
		return cloned, nil
	}
	return buildOperatorOutUncached(r, covered, healMode, nil)
}

func buildOperatorOutUncached(r DeployRow, covered map[string]int, healMode string, inputs *buildInputs) (OperatorOut, error) {
	e := r.Entry
	trust := 0.0
	if e.Trust != nil {
		trust = float64(*e.Trust)
	}
	module := ""
	if e.Module != nil {
		module = *e.Module
	}
	modLevel := 0
	if e.ModuleLevel != nil {
		modLevel = *e.ModuleLevel
	}
	cfg := OperatorCalcConfig{
		CharID: e.CharID, Elite: e.Elite, Level: e.Level, Trust: trust,
		Potential: e.Potential, Module: module, ModuleLevel: modLevel,
	}
	st, err := inputs.operatorStats(cfg)
	if err != nil {
		return OperatorOut{}, err
	}
	t := st.Total

	atk, err := totalRequire(t, "atk")
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	def, err := totalRequire(t, "def")
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	maxHP, err := totalRequire(t, "maxHp")
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	res, err := totalOrDef(t, "magicResistance", 0.0)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	base, err := totalOrDef(t, "baseAttackTime", 1.0)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	//: ⚠ 攻速 = 面板 ＋ 天赋/模组特性给的那一份（`verify.py:326` 的 `+ aspd.flat`）。
	//: 漏掉 `AttackSpeedBonus.Flat` 的症状是**间隔整体偏大**：实测 64 人次里
	//: 8 人次非零（能天使一族，面板 100 / 加成后 115，间隔 0.8695652173913043）。
	aspd, err := totalOrDef(t, "attackSpeed", 100.0)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	hpASPD, err := hpModuleSpeed(st)
	if err != nil {
		return OperatorOut{}, err
	}
	countASPD, err := countModuleSpeed(st)
	if err != nil {
		return OperatorOut{}, err
	}
	spd := aspd + st.AttackSpeedBonus.Flat
	if countASPD != nil {
		spd -= countASPD.Bonus
	}
	// Only this exact unlocked candidate's known old Flat contribution is removed.
	if hpASPD != nil {
		spd -= hpASPD.Bonus
	}
	interval := math.Max(opsMinInterval, base*100.0/clampASPD(spd))

	blockCnt, err := totalOrDef(t, "blockCnt", 0.0)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s：%v", e.CharID, err)
	}
	//: 已有面板时复用 CostOf 的统一转换，不重算同一练度。
	//: deploys 与 operators 仍通过同一 costFromStats 取值。
	cost, err := costFromStats(st)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s（%s）的部署费用：%v",
			r.Operator, e.CharID, err)
	}
	//: 再部署时间：面板那一份（基底 ＋ 潜能 ＋ 模组，见 `CalculateOperator`），
	//: 天赋的平摊减免已经折在里面了；取不到退回默认 70。
	redeploy, err := totalOrDef(t, "respawnTime", opsRedeployDefault)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s（%s）的再部署时间：%v",
			r.Operator, e.CharID, err)
	}

	code, err := operatorRangeCode(e.CharID, e.Elite)
	if err != nil {
		return OperatorOut{}, err
	}
	//: 自身格的判据只有一份（`operatorCoversSelfCell`），与 `candidates.go` 共用。
	coversSelf, err := operatorCoversSelfCell(e.CharID)
	if err != nil {
		return OperatorOut{}, err
	}
	cells, inTable, originAdded, err := operatorRange(code, r.Direction, r.Position,
		coversSelf)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s（%s）：%v", r.Operator, e.CharID, err)
	}
	if inTable {
		covered["range_code_in_table"]++
	} else {
		covered["range_code_missing"]++
	}
	if originAdded {
		covered["range_origin_added"]++
	}

	out := OperatorOut{
		CharID: e.CharID, Name: st.Name, Cell: r.Position,
		MaxHP: maxHP, ATK: atk, DEF: def, RES: res,
		AttackInterval: interval, DamageType: st.TextDerived.DamageType,
		BlockCnt: int(blockCnt), DeployCost: cost,
		//: ★ **再部署时间取真值**（项目记录 2026-09-29 裁定：「连天赋／模组的再部署减免
		//: 一起算」）——「快速复活」那一族要建模撤退／二次部署，这一列必须是真数：
		//: 处决者是 **18s**、THRM-EX 是 200s，而原先（照 `verify.py:314-355` 的口径）
		//: 所有人恒 70s ⇒ 骗伤位的二次落位节奏会**差 3.9 倍**。
		//:
		//: 组成：`total["respawnTime"]` 里已经含**基底（关卡表相位属性）＋ 潜能
		//: （`RESPAWN_TIME`，见 `potentialAttrMap`）＋ 模组（`respawn_time`，见
		//: `moduleKeyMap`）**三项；天赋那一份是 `CalculateOperator` 里另外折进去的
		//: （与 atk/def/maxHp 那三个倍率同一处）。取不到就退回 `opsRedeployDefault`
		//: （70）——那是**老口径**，与「这一位真的是 70」分不开，所以判据钉的是
		//: 处决者 18 / THRM-EX 200 这两个**不可能撞上默认值**的数。
		//:
		//: ⚠ **有意与 Python 分道**：Python 侧 `OperatorView.redeploy_time` 恒为默认
		//: 70（`kw` 里没有这个键），所以「与 Python 逐字段一致」的判据会在这一栏看见
		//: 差值 ⇒ 已在那条判据里具名登记，见 `docs/retreat-audit.md` §2.6。
		RedeployTime: redeploy,
		Range:        cells,
	}
	freeASPD, _, err := conditionalModuleSpeed(st)
	if err != nil {
		return OperatorOut{}, err
	}
	out.HPAttackSpeed = hpASPD
	out.EnemyCountAttackSpeed = countASPD
	out.AttackTiming = &AttackTimingSpec{BaseAttackTime: base, ASPD: spd}
	if freeASPD != 0 || hpASPD != nil || countASPD != nil {
		out.AttackSpeedWhenFree = freeASPD
	}
	//: 势力代号：取不到就是空串（等于不翻倍），原版据此**不送这个键**。
	if st.NationID != "" {
		v := st.NationID
		out.NationID = &v
	} else {
		covered["nation_id_empty"]++
	}
	out.RangedPosition = st.RangedPosition
	if st.Profession != "" {
		v := st.Profession
		out.Profession = &v
	} else {
		covered["profession_empty"]++
	}
	if st.GroupID != "" {
		v := st.GroupID
		out.GroupID = &v
	}
	//: 职业特性「自身生命会不断流失」（怪杰）：`> 0` 才送，与 `splash_*` 同族。
	//: ★ 这是**段 A 之外的键**（Python 的 `_operator_spec` 不产出它）——
	//: 判据那一侧具名进 `GO_ONLY`，见 `wire.go` 上那一段的说明。
	if st.HPDrainPerSec > 0.0 {
		v := st.HPDrainPerSec
		out.HPDrainPerSec = &v
	}
	//: 特性「攻击附带停顿」（梓兰）：**秒数**透出，减速比例是全局常数 80%。
	if st.TraitSlowSec > 0.0 {
		covered["slow_on_hit_nonzero"]++
		v := st.TraitSlowSec
		out.SlowOnHitSec = &v
	}
	//: 特性「远程攻击降攻」（月见夜）：v ≠ 1 才送（1 是「没有这条」）。
	if st.RangedAtkScale > 0.0 && st.RangedAtkScale != 1.0 {
		covered["ranged_atk_scale_nonzero"]++
		v := st.RangedAtkScale
		out.RangedAtkScale = &v
	}
	out.SkillRangedExemption, err = sakikoSkillRangedExemption(st)
	if err != nil {
		return OperatorOut{}, err
	}
	out.FriendlyHealRestriction, err = entelechiaFriendlyHealRestriction(st)
	if err != nil {
		return OperatorOut{}, err
	}
	out.ExactModuleTalent, err = resolveExactCountModuleTalent(st)
	if err != nil {
		return OperatorOut{}, err
	}
	//: 特性「击杀得费」（翎羽）。
	if st.KillCostOnKill > 0 {
		covered["kill_cost_on_kill_nonzero"]++
		v := st.KillCostOnKill
		out.KillCostOnKill = &v
	}
	//: 特性后半句「撤退时返还初始部署费用」（翎羽那一族）。
	if st.RetreatRefund {
		covered["retreat_refund_true"]++
		b := true
		out.RetreatRefund = &b
	}
	//: 职业特性溅射：`radius > 0` 才整族送出去。
	if st.SplashRadius > 0.0 {
		covered["splash_radius_nonzero"]++
		rad, sc := st.SplashRadius, st.SplashScale
		out.SplashRadius, out.SplashScale = &rad, &sc
		ds := pyOrOne(st.SplashDamageScale)
		out.SplashDamageScale = &ds
		if st.HighlandSplashScale > 0.0 {
			covered["highland_splash_scale_nonzero"]++
			hi := st.HighlandSplashScale
			out.HighlandSplashScale = &hi
			if st.HighlandSplashSluggish > 0.0 {
				covered["highland_splash_sluggish_nonzero"]++
				sl := st.HighlandSplashSluggish
				out.HighlandSplashSluggish = &sl
			}
		}
	}
	//: 普攻连击：「没有这条」是 1 / 1.0 / 1.0，原版判的是 `> 1`。
	if st.ComboAttack.Hits > 1 {
		covered["combo_hits_gt1"]++
		h := st.ComboAttack.Hits
		hs := pyOrOne(st.ComboAttack.HitScale)
		ds := pyOrOne(st.ComboAttack.DamageScale)
		out.ComboHits, out.ComboHitScale, out.ComboDamageScale = &h, &hs, &ds
	}
	//: 「强击瓶专家」：`count > 0` 才送，`scale` 的「没有这条」是 1.0。
	if st.PowerAttack.Count > 0 {
		covered["power_attack_count_gt0"]++
		n := st.PowerAttack.Count
		sc := pyOrOne(st.PowerAttack.Scale)
		out.PowerAttackCount, out.PowerAttackScale = &n, &sc
	}

	//: ---- 天赋派生（段 B 第一批）----
	//:
	//: 权威那五段（`_shield_of` 除外）的共同点：**读 `d.talents` 现算，不读运行期
	//: 属性**——`op.blessing_*` / `op.shield_*` / `op.talent_dodge_*` 要到
	//: `_do_deploy` 那一刻才被写上（`sim.py:3417` / `3157` / `2688`），而规格
	//: 正是**在那之前**取的。读运行期只会读到 0，而「规格里是 0」与「这个干员
	//: 本来就没有」在 Go 那边长得一模一样 —— 是**静默**的。
	talents, err := charTalents(e.CharID, e.Elite, e.Level, e.Potential)
	if err != nil {
		return OperatorOut{}, fmt.Errorf("%s（%s）的天赋：%v", r.Operator, e.CharID, err)
	}
	//: `heals`：Python 读 `op.heals`，Go 侧同一判据的现成字段是
	//: `TextDerived.Heals`（特性正文含「恢复友方单位生命」）。
	if st.TextDerived.Heals {
		covered["heals_true"]++
		b := true
		out.Heals = &b
		out.HealTargets = st.HealTargets
		// This blackboard key has other, non-global uses outside Perfumer's talent.
		if e.CharID == "char_181_flower" {
			for _, talent := range talents {
				if bbHas(talent.Blackboard, "atk_to_hp_recovery_ratio") {
					out.GlobalRegenATKRatio = bbValue(talent.Blackboard, "atk_to_hp_recovery_ratio", 0)
				}
			}
			if st.Module != "" && st.ModuleLevel > 0 {
				if parts, err := moduleParts(st.Module, st.ModuleLevel); err == nil {
					if v, ok := moduleTalentBBFloat(parts, e.Elite, e.Level, e.Potential, "atk_to_hp_recovery_ratio"); ok {
						out.GlobalRegenATKRatio = v
					}
				}
			}
		}
	}
	//: `heals_on_skill`：特性正文含「技能可以治疗友方单位」（守护者那一族）。
	//: 与上面的 `heals` **互补**、不是同一条的强弱——两族的判据在 `sim.go` 里
	//: 分两路走（见 `operator_traits.go::TextDerived.HealsOnSkill` 的注释）。
	if st.TextDerived.HealsOnSkill {
		covered["heals_on_skill_true"]++
		b := true
		out.HealsOnSkill = &b
	}
	//: 特性那两条**只在正文里**的（黑板是空的，见 `operator_traits.go` 的常量注释）：
	//: 「优先攻击空中单位」与「同时攻击阻挡的所有敌人」。
	if st.TextDerived.AirPriority {
		covered["air_priority_true"]++
		b := true
		out.AirPriority = &b
	}
	if st.TextDerived.AttacksAllBlocked {
		covered["attacks_all_blocked_true"]++
		b := true
		out.AttacksAllBlocked = &b
	}
	//: 两条**天赋**正文里的选目标优先（史都华德 铠甲突破／安德切尔 短板突破）——
	//: 与上面两条同族，只是出处是**天赋**正文（黑板里一个字都没写）。
	if st.TextDerived.PreferHighestDef {
		covered["prefer_highest_def_true"]++
		b := true
		out.PreferHighestDef = &b
	}
	if st.TextDerived.PreferHeaviest {
		covered["prefer_heaviest_true"]++
		b := true
		out.PreferHeaviest = &b
	}
	if st.TextDerived.PreferRanged {
		covered["prefer_ranged_true"]++
		b := true
		out.PreferRanged = &b
	}
	//: `blessing_save` / `blessing_self_freeze`：判据是 `find_blessing` 的两个
	//: 黑板键**同时**在（`c2e_freeze` / `freeze`），只在 `c2e_freeze > 0` 时送。
	if tb, ok := tfFindBlessing(talents); ok {
		save := bbValue(tb.Blackboard, "c2e_freeze", 0.0)
		if save > 0.0 {
			covered["blessing_nonzero"]++
			fz := bbValue(tb.Blackboard, "freeze", 0.0)
			out.BlessingSave, out.BlessingSelfFreeze = &save, &fz
		}
	}
	//: `talent_dodge_phys` / `_arts`：`find_damage_block` 的 `prob`，**两个键同值**。
	//: 只在任一个非零时送（原版是 `if talent_phys or talent_arts:`）。
	if tb, ok := tfFindDamageBlock(talents); ok {
		v := bbValue(tb.Blackboard, "prob", 0.0)
		if v != 0.0 {
			covered["talent_dodge_nonzero"]++
			out.TalentDodgePhys, out.TalentDodgeArts = &v, &v
		}
	}
	//: `regen_aura`：**五个键一律写**（Python 一个都不省）。
	//: `strict` 跟 `inp.heal_mode` 走——生产路径恒 `range` ⇒ false，
	//: 但这里把两支都计上数，免得「那一支从没跑过」与「那一支跑了 0 次」混成一个。
	if tb, ok := tfFindRegen(talents); ok {
		covered["regen_aura_nonzero"]++
		nation, mult := "", 1.0
		if tm, ok := tfFindMedicMonument(talents); ok {
			nation = tfRhodesNation
			mult = bbValue(tm.Blackboard, "rhodes_bonus", 1.0)
		}
		strict := healMode == "target"
		if strict {
			covered["regen_strict_true"]++
		} else {
			covered["regen_strict_false"]++
		}
		out.RegenAura = map[string]any{
			"hp_per_sec":  bbValue(tb.Blackboard, "hp_recovery_per_sec", 0.0),
			"duration":    bbValue(tb.Blackboard, "buff_duration", 0.0),
			"nation":      nation,
			"nation_mult": mult,
			"strict":      strict,
		}
	}
	//: `team_auras`：五条互不重叠的探测器，**顺序是契约**（Python 那个 list 的顺序）。
	//:
	//: ⚠ `double_scale` **每次都送**：原版那个字段的默认值是 2.0，
	//: 靠 `omitempty` 省掉它，Go 侧读到的就是 0——主人一开技能，加成会被乘成 0。
	if auras := teamAurasOf(talents, out.Name, e.CharID); len(auras) > 0 {
		covered["team_auras_nonzero"]++
		out.TeamAuras = auras
	}
	//: ---- 段 B 第二批：`_shield_of`（层数护盾）----
	//:
	//: 与上面那五段同一个姿势：**读 `d.talents` 现算**，不读 `op.shield_*`
	//: ——那一族属性要到 `_do_deploy` 里 `_attach_talent_shield`
	//: （`sim.py:3157-3182`）才被写上，而规格正是在**那之前**取的。
	if sh := shieldOf(talents); sh != nil {
		covered["shield_nonzero"]++
		out.Shield = sh
	}
	//: ---- 技能那一支（槽号 → 技能 id → 状态机 ＋ active 快照）----
	//:
	//: 口径见 `skillbind.go` 的文件头：计划里的槽号 `0` **不等于「不用技能」**
	//: 未指定时选技1；技能等级取部署行按名册实际练度解析的等级。
	//:
	//: ★ 未识别的黑板键**不许静默丢**：计数进 `covered`，名字进 bundle 的
	//: `SkillUnknownKeys`（调用方在 `BuildOperators` 里汇总）。
	skillLevel, err := deployRowSkillLevel(r)
	if err != nil {
		return OperatorOut{}, err
	}
	if sb, ok := operatorHandlerFor(e.CharID).(SpecBuilder); ok {
		if err := sb.BuildSource(&out, st, r, skillLevel); err != nil {
			return OperatorOut{}, err
		}
	}
	if sk, act, unknown, err := bindSkillAtLevelWithInputs(e.CharID, r.Skill, skillLevel, atk, def, res,
		maxHP, spd, interval, st.TextDerived.DamageType, inputs); err != nil {
		return OperatorOut{}, fmt.Errorf("%s（%s）的技能绑定：%v", r.Operator, e.CharID, err)
	} else if sk != nil {
		covered["skill_bound"]++
		//: ★ 伤害类型**不再在这里填**：`bindSkillTo` 已经按项目记录 2026-09-24 的口径算好了
		//: ——基准由**特性**决定（没写「法术伤害」就一律物理），技能正文写明
		//: 「伤害类型变为 …」时按那句话切换（`DamageTypeFromSkillText`，按短语不按名字）。
		//: 留空串会让技能期间每一次出手都带空类型往下走：`sim.go` 按它选物理/法术，
		//: 空串既不是物理也不是法术，**不报错**，只是伤害算错。
		id, slot, err := selectedSkillID(e.CharID, r.Skill)
		if err != nil {
			return OperatorOut{}, err
		}
		meta, err := inputs.skillMeta(id, skillLevel)
		if err != nil {
			return OperatorOut{}, err
		}
		mods, _ := ApplyBlackboard(meta.Blackboard)
		rawBase := base
		if mods.BaseAttackTime > 0 {
			rawBase = mods.BaseAttackTime
		}
		act.AttackTiming = &AttackTimingSpec{BaseAttackTime: rawBase, ASPD: spd + mods.AttackSpeed}
		if out.AttackSpeedWhenFree != 0 || out.HPAttackSpeed != nil || out.EnemyCountAttackSpeed != nil {
			act.Interval = timingInterval(act.AttackTiming, 0)
		}
		act.TargetRange, err = bindSkillTargetRange(r, inputs)
		if err != nil {
			return OperatorOut{}, fmt.Errorf("%s技能范围绑定：%w", r.Operator, err)
		}
		if act.TargetRange != nil {
			covered["skill_target_range_bound"]++
		}
		if out.TyphonSource != nil && out.TyphonSource.Slot == 3 {
			if cfg, err := decodeTyphonRuntimeConfig(out.TyphonSource); err == nil && cfg.S3TriggerTime > 0 {
				sk.Ammo = cfg.S3TriggerTime
			}
		}
		// 阿斯卡纶 S1「追袭」官方 duration=-1.0 是强击充能哨兵，不是无限持续技能；
		// 由运行期在下次出手时消耗一层充能触发 2 连击。
		if out.AsclnSource != nil && out.AsclnSource.Slot == 1 {
			sk.Infinite = false
			sk.Duration = 0
		}
		// 圣聆初雪 S1「铃音吹雪」官方 duration=-1.0 是瞬发可充能技能，不是无限持续技能。
		if out.Sbell2Source != nil && out.Sbell2Source.Slot == 1 {
			sk.Infinite = false
			sk.Duration = 0
		}
		// 乌尔比安 S1「必须促成的接触」官方 duration=-1.0 是瞬发技能，不是无限持续技能。
		if out.UlpiaSource != nil && out.UlpiaSource.Slot == 1 {
			sk.Infinite = false
			sk.Duration = 0
		}
		// 令 S2「笑鸣瑟」官方 duration=-1.0 是瞬发可充能技能，不是无限持续技能。
		if out.LingSource != nil && out.LingSource.Slot == 2 {
			sk.Infinite = false
			sk.Duration = 0
		}
		if out.McnistSource != nil && out.McnistSource.Slot == 1 {
			if cfg, err := decodeMcnistRuntimeConfig(out.McnistSource); err == nil && cfg.S1TriggerTime > 0 {
				sk.Ammo = cfg.S1TriggerTime
			}
		}
		if out.WisdelSource != nil {
			if cfg, err := decodeWisdelRuntimeConfig(out.WisdelSource); err == nil {
				if out.WisdelSource.Slot == 2 && cfg.S2BaseAttackTime != 0 {
					adjBase := base + cfg.S2BaseAttackTime
					if adjBase < 0.2 {
						adjBase = 0.2
					}
					act.AttackTiming = &AttackTimingSpec{BaseAttackTime: adjBase, ASPD: spd + mods.AttackSpeed}
					act.Interval = timingInterval(act.AttackTiming, 0)
				} else if out.WisdelSource.Slot == 3 {
					if cfg.S3TriggerTime > 0 {
						sk.Ammo = cfg.S3TriggerTime
					}
					if cfg.S3BaseAttackTime != 0 {
						adjBase := base + cfg.S3BaseAttackTime
						if adjBase < 0.2 {
							adjBase = 0.2
						}
						act.AttackTiming = &AttackTimingSpec{BaseAttackTime: adjBase, ASPD: spd + mods.AttackSpeed}
						act.Interval = timingInterval(act.AttackTiming, 0)
					}
				}
			}
		}
		if adj, ok := operatorHandlerFor(e.CharID).(SkillSpecAdjuster); ok {
			if err := adj.AdjustBoundSkill(&out, st, r, meta, sk, act); err != nil {
				return OperatorOut{}, err
			}
		}
		out.Skill, out.Active = sk, act
		out.AnimationSkillSlot = slot
		// Populate skill-sourced block_override and camouflage rules into out.BlockCamo.
		if meta != nil {
			if bRules, ok := ParseBlockOverrideRules("skill", meta.RawDescription, meta.Blackboard); ok {
				if out.BlockCamo == nil {
					out.BlockCamo = &MechBlockCamoConfig{}
				}
				out.BlockCamo.BlockOverrides = append(out.BlockCamo.BlockOverrides, bRules...)
			}
			if cRules, ok := ParseCamouflageRules("skill", meta.RawDescription, meta.Blackboard); ok {
				if out.BlockCamo == nil {
					out.BlockCamo = &MechBlockCamoConfig{}
				}
				out.BlockCamo.CamouflageRules = append(out.BlockCamo.CamouflageRules, cRules...)
			}
		}
		if len(unknown) > 0 {
			covered["skill_unknown_key_instances"] += len(unknown)
			if out.SkillUnknownKeys == nil {
				out.SkillUnknownKeys = []string{}
			}
			out.SkillUnknownKeys = append(out.SkillUnknownKeys, unknown...)
		}
	} else {
		covered["skill_none"]++
		if len(unknown) > 0 {
			covered["skill_unknown_key_instances"] += len(unknown)
			out.SkillUnknownKeys = append(out.SkillUnknownKeys, unknown...)
		}
	}
	//: **天赋折进面板的三个比例**原样透出（判据靠它把两边还原到同一个量）。
	//: 没有天赋给面板加成时**不送这个键**（`omitempty`）——与「有这条、比例是 0」
	//: 分开：后者不出现（`talentPanelMods` 只在真有非零比例时才写）。
	if len(st.TalentPanelMods) > 0 {
		nonzero := false
		for _, v := range st.TalentPanelMods {
			if v != 0 {
				nonzero = true
			}
		}
		if nonzero {
			out.TalentPanelMods = make(map[string]float64, len(st.TalentPanelMods))
			for key, value := range st.TalentPanelMods {
				out.TalentPanelMods[key] = value
			}
		}
	}
	//: ---- 天赋的**非面板**效果（`talenteffects.go`，2026-09-25）----
	//:
	//: 与上面那三个比例同一个理由透出：这些量**发生在场上**（部署给技力、出手判概率、
	//: 治疗授闪避），判据要能看见「Go 到底送了什么」，否则只能靠判决反推。
	//:
	//: ⚠ 四项各自 `omitempty`：**「没有这一条」与「有这一条、值是 0」必须分得开**
	//: ——后者在语义上等于没有，但把它送出去会让判据以为这一位带了机制。
	te := st.TalentEffects
	if te.DeploySP != 0 {
		covered["talent_deploy_sp"]++
		v := te.DeploySP
		out.TalentDeploySP = &v
	}
	//: 概率抽样种子：**每一位干员都显式带上**，不靠 `omitempty` 表达"用默认"。
	//: 引擎级概率事件（`talent_proc_*` 与 `talent_extra_heal_prob`）在运行期
	//: 用自己的这一份建抽样器；同一份规格反序列化后必然得到同一条序列。
	out.RNGSeed = defaultProbRNGSeed
	//: 概率强化当次攻击：**原始事件来源**（逐条天赋的 p 与 M）在这里送出去，
	//: 运行期逐击抽签。期望倍率 `TalentProcFactor` 只作证据/自校验，不再参与战斗。
	//:
	//: ⚠ 判据与闸门**同源**：`mechanism_gaps.go::sampledProcChain` 决定"这条载荷
	//: 算不算被精确抽样接走"，这里就用同一个函数决定要不要送那对 (p, M)。
	//: 两边分叉的那天，闸门放行的是一条链、真正跑的却是另一条。
	//:
	//: ⚠ 这一循环**不放在 `ProcFactor != 1` 里**：`1 + p·(M−1)` 恰好等于 1 时
	//: （M=1 或 p=0 的退化载荷）前者为假，而抽样链仍然认这条天赋——
	//: 把两者绑在一起会让"闸门放行、运行期不抽"成为可能。
	// 逻各斯第一天赋「语汇演化」由专属概率链（logosTalent1OnAttack）消费 `prob`/`atk_scale`，
	// 其 `atk_scale` 是额外散射法术伤害的倍率，并非通用主目标普攻乘区 `talent_proc_*`；
	// 跳过通用装配以避免与 LogosSource 冲突或双重抽样。
	if !(e.CharID == logosCharID && out.LogosSource != nil && out.LogosSource.ConsumerImplemented) {
		for _, talent := range talents {
			if sampledProcChain(talent.Blackboard) {
				out.TalentProcProbabilities = append(out.TalentProcProbabilities, bbValue(talent.Blackboard, "prob", 0))
				out.TalentProcScales = append(out.TalentProcScales, bbValue(talent.Blackboard, "atk_scale", 1))
			}
		}
		if len(out.TalentProcProbabilities) > 0 {
			covered["talent_proc"]++
		}
		if te.ProcFactor != 1.0 {
			v := te.ProcFactor
			out.TalentProcFactor = &v
		}
	}
	if te.ExtraHealProb != 0 {
		covered["talent_extra_heal"]++
		v := te.ExtraHealProb
		out.TalentExtraHealProb = &v
	}
	if te.DodgeOnHeal != 0 {
		covered["talent_dodge_on_heal"]++
		v, d := te.DodgeOnHeal, te.DodgeSeconds
		out.TalentDodgeOnHeal, out.TalentDodgeSeconds = &v, &d
	}
	if len(st.TalentUnknownKeys) > 0 {
		covered["talent_unknown_key_instances"] += len(st.TalentUnknownKeys)
		out.TalentUnknownKeys = append([]string{}, st.TalentUnknownKeys...)
	}
	// Populate talent-sourced block_override, camouflage, and conditional_panel rules into out.BlockCamo.
	for _, t := range talents {
		if bRules, ok := ParseBlockOverrideRules("talent", t.RawDescription, t.Blackboard); ok {
			if out.BlockCamo == nil {
				out.BlockCamo = &MechBlockCamoConfig{}
			}
			out.BlockCamo.BlockOverrides = append(out.BlockCamo.BlockOverrides, bRules...)
		}
		if cRules, ok := ParseCamouflageRules("talent", t.RawDescription, t.Blackboard); ok {
			if out.BlockCamo == nil {
				out.BlockCamo = &MechBlockCamoConfig{}
			}
			out.BlockCamo.CamouflageRules = append(out.BlockCamo.CamouflageRules, cRules...)
		}
		if t.Name != tfTeamAuraName {
			if pRules, _ := ParseConditionalPanelRules(t.RawDescription, t.Blackboard); len(pRules) > 0 {
				if out.BlockCamo == nil {
					out.BlockCamo = &MechBlockCamoConfig{}
				}
				out.BlockCamo.ConditionalPanels = append(out.BlockCamo.ConditionalPanels, pRules...)
			}
		}
	}
	var gaps []mechanisms.Gap
	skillActivates := r.AutoSkill || (out.Skill != nil && (out.Skill.AutoTrigger || out.Skill.Passive))
	handled := false
	if bgc, ok := operatorHandlerFor(r.Entry.CharID).(BuildGapCollector); ok {
		gaps, handled = bgc.BuildGaps(&out, r, skillActivates)
	}
	if !handled {
		gaps, err = operatorMechanismGapsWithInputs(r, st, talents, inputs)
		if err != nil {
			return OperatorOut{}, err
		}
	}
	if len(out.CustomSources) > 0 && len(gaps) > 0 {
		var caps SummonFormGapCapabilities
		if raw, ok := out.CustomSources[mechSummonCustomSourceKey]; ok && len(raw) > 0 {
			var sc MechSummonConfig
			if json.Unmarshal(raw, &sc) == nil && sc.ConsumerReady() {
				caps.Summon = &sc
			}
		}
		if raw, ok := out.CustomSources[mechFormCustomSourceKey]; ok && len(raw) > 0 {
			var fc MechFormConfig
			if json.Unmarshal(raw, &fc) == nil && fc.ConsumerReady() {
				caps.Form = &fc
			}
		}
		if caps.Summon != nil || caps.Form != nil {
			gaps = FilterSummonFormConsumedGaps(gaps, caps)
		}
	}
	for i := range gaps {
		gaps[i].Instance = r.PlanIdx
	}
	out.Placeholders = gaps
	return out, nil
}

// shieldOf 复刻 `_shield_of`（`spec.py:647-678`）：这一次部署的**层数护盾**配置，
// 这个干员没有护盾就返回 `nil`（＝ Python 的 `None`，`_operator_spec` 据此**不送**键）。
//
// ## 三处必须照抄的口径
//
//  1. **只取第一个命中的**：原版那一句是 `return`，不是求并集。所以「同时带两条
//     护盾天赋」时后面的那条被丢掉——Go 也丢掉（`return` 而不是继续扫）。
//  2. **cap 取大者**：`max(shield_max_layers, shield_layers_on_deploy)`，**送的是
//     cap 而不是黑板上的 `max_times`**。实证：空弦「铁弦」的黑板只有 `sp`，
//     `max_times` 缺键 ⇒ `shield_max_layers=0`，可正文写着「获得**一层**护盾」
//     ⇒ `cap = max(0, 1) = 1` ⇒ **这一位仍然有护盾**。写成 `max_times` 会让
//     她整条天赋静默消失（层数 0 ⇒ 跳过 ⇒ Go 少送一个键，而两边的数都对得上）。
//  3. **`cap <= 0` 就跳过**：不是「送一份全 0 的配置」。
//
// ## 五个字段从哪来：`apply_text_rules` 的「护盾破裂」支
//
// 见 `shieldEffectOf`。**判据是正文，不是黑板键**——天赋侧全库（1375 位干员、
// 全部候选）只有 8 条候选命中「正文同时含【护盾】与【破裂】」，落在两个人身上：
// 泥岩「沃土予身」（6 档）与空弦「铁弦」（2 档）。现数，取证见
// `check_operators_go.py` 的同名判据与交付回报。
func shieldOf(talents []resolvedTalent) *ShieldSpec {
	for _, t := range talents {
		maxLayers, layers, interval, healRatio, sp := shieldEffectOf(t)
		cap := maxLayers
		if layers > cap {
			cap = layers
		}
		if cap <= 0 {
			continue
		}
		return &ShieldSpec{
			MaxLayers: cap, Layers: layers, Interval: interval,
			BreakHealRatio: healRatio, BreakSP: sp,
		}
	}
	return nil
}

// shieldEffectOf 复刻 `apply_text_rules` 的「护盾破裂」那一段（`skill.py:2073-2092`）
// **在一条天赋上**求值——不是（全部为 0 的）`SkillEffects` 默认值。
//
// 逐句对应（**原文照抄，故整段包反引号**——代码里的字符串字面量不许改成「」，
// 改了就成了另一段代码）：
//
//	`if "护盾" in description and "破裂" in description:`   ← 两个词**都要在**
//	`    eff.shield_interval        = float(bb.get("interval") or 0.0)`
//	`    eff.shield_max_layers      = int(bb.get("max_times") or 0)`
//	`    layers                     = int(bb.get("times") or 0)`
//	`    if not layers and "一层护盾" in description: layers = 1`
//	`    eff.shield_break_heal_ratio= float(bb.get("hp_ratio") or 0.0)`
//	`    eff.shield_break_sp        = float(bb.get("sp") or 0.0)`
//
// ⚠ 那两个 `or 0.0` 的含义是「**键不在**（`None`）当 0」——`bbValue` 的默认值
// 就是这个口径；键在、值是 0 时也一样是 0，两种写法在这里同值。
func shieldEffectOf(t resolvedTalent) (maxLayers, layers int,
	interval, healRatio, sp float64) {
	if !strings.Contains(t.Description, "护盾") ||
		!strings.Contains(t.Description, "破裂") {
		return 0, 0, 0, 0, 0
	}
	interval = bbValue(t.Blackboard, "interval", 0.0)
	maxLayers = int(bbValue(t.Blackboard, "max_times", 0.0))
	layers = int(bbValue(t.Blackboard, "times", 0.0))
	//: 部署时给几层：泥岩在黑板 `times` 里；空弦的黑板只有 `sp`，层数写在正文
	//: （「获得**一层**护盾」）——**按正文取，不猜**。注意判据是字面「一层护盾」：
	//: 泥岩的正文写的是「1层护盾」，所以走到的是上面那行（`times=1`），不是这里。
	if layers == 0 && strings.Contains(t.Description, "一层护盾") {
		layers = 1
	}
	healRatio = bbValue(t.Blackboard, "hp_ratio", 0.0)
	sp = bbValue(t.Blackboard, "sp", 0.0)
	return maxLayers, layers, interval, healRatio, sp
}

// teamAurasOf 复刻 `_team_auras_of`（`spec.py:551-644`）。
//
// 一名干员可以同时命中多条（「万众巨潮」与「特种作战策略」是并列的两条天赋），
// 所以是 list；**顺序**与权威逐个相同（team → class → covenant → angel → dispatch）。
func teamAurasOf(talents []resolvedTalent, owner, charID string) []map[string]any {
	out := []map[string]any{}
	if tb, ok, faction := tfFindTeamAura(talents); ok {
		atk := bbValue(tb.Blackboard, "atk", 0.0)
		def := bbValue(tb.Blackboard, "def", 0.0)
		if faction {
			//: 「万众巨潮」：只在主人技能期间生效，且对【乌萨斯学生自治团】
			//: **按 char_id 名单**翻倍。
			out = append(out, map[string]any{
				"owner": owner, "atk_pct": atk, "def_pct": def,
				"skill_only":    true,
				"faction":       append([]string{}, tfStudentTeam...),
				"faction_scale": bbValue(tb.Blackboard, "scale_bonus", 2.0),
				"double_scale":  2.0,
			})
		} else {
			//: 「青色怒火」：常驻 ＋ 主人开技能时加倍。
			out = append(out, map[string]any{
				"owner": owner, "atk_pct": atk, "def_pct": def,
				"double_scale": 2.0,
			})
		}
	}
	if tb, prof, ok := tfFindClassAura(talents); ok {
		out = append(out, map[string]any{
			"owner":   owner,
			"atk_pct": bbValue(tb.Blackboard, "atk", 0.0),
			"def_pct": bbValue(tb.Blackboard, "def", 0.0),
			//: ⚠ 这里是**主职业代号**（`TANK`），不是阵营 char_id 名单。
			"profession":   prof,
			"double_scale": 2.0,
		})
	}
	if tb, ok := tfFindAmmoCovenant(talents); ok {
		out = append(out, map[string]any{
			"owner":           owner,
			"atk_pct":         bbValue(tb.Blackboard, "atk", 0.0),
			"def_pct":         bbValue(tb.Blackboard, "def", 0.0),
			"double_scale":    bbValue(tb.Blackboard, "mult", 2.0),
			"ammo_skill_only": true,
			//: 按**势力**翻倍（【拉特兰】），与按名单翻倍是两种数据形态。
			"nation_double": tfLateranoNation,
		})
	}
	if tb, ok := tfFindAngelBlessing(talents); ok {
		out = append(out, map[string]any{
			"owner":        owner,
			"atk_pct":      bbValue(tb.Blackboard, "atk", 0.0),
			"def_pct":      0.0,
			"self_only":    true,
			"double_scale": 2.0,
		})
	}
	if tb, ok := tfFindLimitDispatch(talents); ok {
		out = append(out, map[string]any{
			"owner":   owner,
			"atk_pct": bbValue(tb.Blackboard, "atk", 0.0),
			"def_pct": 0.0,
			//: `faction_only` 是**筛选**（不匹配的一律 0），不是 `nation_double`
			//: 那种「该势力 ×2、别人 ×1」。两个字段别混。
			"faction_only": tfRhodesNation,
			"double_scale": 2.0,
		})
	}
	return out
}

// ---------------------------------------------------------------- 入口

// BuildOperators 造 `operators` 那一串（以及 unported / covered / 两份字段表）。
func BuildOperators(plan PlayPlan, roster RosterRead,
	stage *Stage, params OperatorsParams) (*OperatorsBundle, error) {
	rows, err := BuildDeployRows(plan, roster, stage)
	if err != nil {
		return nil, err
	}
	return buildOperatorsFromRows(rows, params)
}

// buildOperatorsFromRows consumes this plan's already resolved schedule.
func buildOperatorsFromRows(rows []DeployRow, params OperatorsParams) (*OperatorsBundle, error) {
	return buildOperatorsFromRowsWithInputs(rows, params, nil)
}
func buildOperatorsFromRowsWithInputs(rows []DeployRow, params OperatorsParams, inputs *buildInputs) (*OperatorsBundle, error) {
	//: ★ **同一 `char_id` 出现多次是合法的**（项目记录 2026-09-29：「不许一个干员**同时
	//: 在场**两次；被击倒／撤退回待部署区、冷却结束后可以再次部署」）。
	//:
	//: 这里曾经无条件拒收，理由是「配对靠 `char_id`」——但真正配对的是**下标**：
	//: `BuildDeploys`（`specdeploys.go:185-199`）给第 i 行 `Index: i`，本函数给出的
	//: `operators[]` 也是同一份 `rows` 的顺序 ⇒ 一一对应，与 char_id 重不重复无关。
	//:
	//: 为什么**每条部署一个对象**（而不是同一人复用一个）：一个 `OperatorOut` 上挂着
	//: **这一次部署的落点与朝向**（`Cell`／`Direction`／技能槽），再部署换一格就得是
	//: 另一个对象——`wire.go:454` 的 `DeploySpec.Index` 说明写的就是这条。
	//: 模拟器那边按 `char_id` 判「在不在场」与再部署冷却（`sim.go:609/615`），
	//: 所以两个对象同 char_id 不会骗过它。
	//:
	//: ⚠ **副作用（已登记，不修）**：`Covered`／`Scan` 那套覆盖计数按**行**累加，
	//: 同一个人上两次会让他的键计两遍。它只影响覆盖表的读数，不影响判决；
	//: 24 份夹具里没有重复部署，Go↔Python 的对拍读数不变。
	//: 真值形状见 `docs/retreat-audit.md` §2.3。
	covered := newOperatorsCovered()
	out := make([]OperatorOut, 0, len(rows))
	for _, r := range rows {
		o, err := buildOperatorOutWithInputs(r, covered, params.HealMode, inputs)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	//: 技能未识别键：**汇总 ＋ 去重 ＋ 排序**。逐人一份会把同一个键重复报很多遍，
	//: 读的人反而看不出「一共缺哪几个键」——而那正是要补的东西。
	unknownKeys := collectUnknownKeys(out, func(o OperatorOut) []string {
		return o.SkillUnknownKeys
	})
	//: 天赋未识别键：同一套**汇总 ＋ 去重 ＋ 排序**（两族各记一份账，不合并——
	//: 合并之后「技能缺哪个键」与「天赋缺哪个键」就分不开了，而那两族是分开补的）。
	talentUnknownKeys := collectUnknownKeys(out, func(o OperatorOut) []string {
		return o.TalentUnknownKeys
	})
	var placeholders []mechanisms.Gap
	for _, op := range out {
		placeholders = mechanisms.Merge(placeholders, op.Placeholders)
	}
	return &OperatorsBundle{
		Placeholders: placeholders,
		Operators:    out,
		Unported:     append([]string{}, OperatorUnported...),
		Covered:      covered,
		//: `scanned` 与 `len(Operators)` **同源**（不是第二次计数）：一个量只能
		//: 有一个口径来源，两处各数一遍迟早印出两个数。
		Scanned:           len(out),
		Params:            params,
		ViewFields:        append([]string{}, OperatorViewFields...),
		DeployFields:      append([]string{}, OperatorDeployFields...),
		SkillUnknownKeys:  unknownKeys,
		TalentUnknownKeys: talentUnknownKeys,
	}, nil
}

// collectUnknownKeys 把逐位干员身上的某一份未识别键清单**汇总 ＋ 去重 ＋ 排序**。
//
// ★ 抽出来是因为现在有**两族**（技能／天赋）要同一套动作：写在两处的复制品迟早
// 只改一处。`pick` 是「从这个人身上取哪一份清单」。
func collectUnknownKeys(ops []OperatorOut, pick func(OperatorOut) []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, o := range ops {
		for _, k := range pick(o) {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	if out == nil {
		out = []string{}
	}
	return out
}

// BuildOperatorsFor 从两条路径读入，造 `operators`（命令用）。
//
// `healMode` 空串按权威的默认值 `range` 走（`getattr(inp, "heal_mode", "range")`）。
func BuildOperatorsFor(planPath, rosterPath, healMode string) (*OperatorsBundle, error) {
	if planPath == "" {
		return nil, fmt.Errorf("operators 少了 plan 路径")
	}
	if healMode == "" {
		healMode = "range"
	}
	plan, err := ReadPlan(planPath)
	if err != nil {
		return nil, err
	}
	var rs RosterRead
	if rosterPath != "" {
		if rs, err = ReadRoster(rosterPath); err != nil {
			return nil, err
		}
	}
	st, err := LoadStage(plan.Stage)
	if err != nil {
		return nil, err
	}
	return BuildOperators(plan, rs, st,
		OperatorsParams{Plan: planPath, Roster: rosterPath, HealMode: healMode})
}
