# R.I.O.S. 干员与核心机制生产落地台账

> **创建日期**：2026-11-21 ｜ **最后更新日期**：2026-12-05
> **文档定位**：本文件对 `rios-sim/core/implemented_operators.go` 登记的 **17 位专属机制干员**、**17 位三星库存干员**及**通用/关卡机制层**进行三态分级核定。
> **三态判据（符合 `2026-11-14` 三层闭环纪律）**：
> 1. **生产已闭环**：`operators.go` 已装配 `Build*SourceSpec` 且 `mechanism_gaps.go` 有效挂载 `*RemainingGapsFromSpec`；`sim.go` 主循环已挂载 Runtime 并在 tick / 攻防结算中消费；且不存在阻断常规生产规格（`BuildSpecFull` → `runSimContext`）的已知短路。
> 2. **已接主循环但存生产断点／仅手造规格验证**：`sim.go` 已挂载 Runtime 并有逐帧/攻防调用，但在生产 `BuildSpecFull` 路径上存在未装配 `*Source`、被通用 `Active.MaxTarget=1` 覆盖、同帧双激活、账本漏记/重复计杀，或 `*RemainingGapsFromSpec` 恒返回空切片而掩盖未实现子机制。
> 3. **仅离线内核／未接入主循环（或具名拒判）**：虽有 `*_spec.go` / `*_combat.go` 及针对 helper 的单元测试，但在 `sim.go` 主循环中无状态初始化或无逐帧/出手调用，或由门禁以 `IncompleteError` 具名拒跑。

---

## 一、17 位专属机制干员三态总表（对应 `core/implemented_operators.go`）

| 干员 | `char_id` | 生产 `Build*SourceSpec` (`operators.go`) | 专属缺口门禁 (`mechanism_gaps.go`) | `sim.go` 主循环 Runtime 接线 | 现行状态分级 | 生产路径关键断点与静态核对事实 |
| --- | --- | --- | --- | --- | --- | --- |
| **黍** | `char_2025_shu` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，实际校验解码与未知键 | 已接 (部署/tick/治疗/S1 旋转与禁疗过滤/S2-S3 扩域/庇护/传送/岁光环) | **生产已闭环** | （2026-12-04 更新）`f2b9374` 已修复 S1 `shuSkillCells` 朝向旋转与禁疗目标预过滤、补齐 `shuHandler.TargetRange` S2/S3 扩域分支、补齐 S2 庇护天赋倍率及 `BaseAttackTimeModifier` 攻速折算，已补 `TestShuS1RotationAndFriendlyHealRestrictionFilter`、`TestShuProductionS2S3RangeProtectAndASPD`。 |
| **乌尔比安** | `char_4145_ulpia` | 已接 (`operator_handlers_builtin.go` + 技能范围 + `DeployableMeleeCells`) | 已接 (`GapCollector`)，仅对 T2 深海猎人光环返回具名 `Gap`；S1/S3 位移缺口已释放 | 已接 (部署/tick/受击自疗/击杀叠层/阻挡/S1 拖拽/S3 抛锚位移与返航) | **生产已闭环 + T2 光环具名拒判** | （2026-12-05 更新）`71e611e` 已接入 `M-X2` 通用位移框架：S1 拖拽（`applyPull`）与 S3 抛锚位移/返航（`relocateOperator` / `returnOperatorToOrigin`）均已闭环；仅保留 T2 深海猎人跨干员光环具名拒判。 |
| **逻各斯** | `char_4133_logos` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S3 弹道抑制、T1 元素条件、模组元素损伤与回技力返回具名 `Gap` | 已接 (部署/tick/T1 散播/T2 减抗/S2 锁定/S3 多目标) | **生产已闭环 + 未完项具名拒判** | （2026-12-03 更新）1. S3 多目标已由 `dcda68c` 的 `MaxTargetOverride` 优先级前置修复；<br>2. T1 双重概率抽样已由 `f4f8c34` 修复（生产跳过通用 `TalentProc*` 装配，仅走 `logosTalent1OnAttack` 单一确定性抽样链，已补 `TestLogosProductionSpecSingleDeterministicProcChain`）。 |
| **提丰** | `char_2012_typhon` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **`typhonRemainingGapsFromSpec` 恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/破甲/停顿/模组/S2 无限持续/S3 弹药) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S2 多目标已由 `dcda68c` 的 `MaxTargetOverride` 优先级前置修复；<br>2. S2 同帧双激活与二次开启无限持续、S3 生产 `Skill.Ammo` 装配与逐发扣弹收技均已由 `f4f8c34` 修复并补全生产端到端回归测试（`TestTyphonS2SingleActivationFirstFiniteSecondInfinite`、`TestTyphonS3ProductionAmmoConsumptionAndDeactivation`）。 |
| **阿斯卡纶** | `char_4132_ascln` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S3 嘲讽权重（`ascln.skill3.taunt_level`）与未消费键具名上报 `Gap` | 已接 (部署预计算高台/tick/T2 高台攻速/S1 充能追袭/S2 尸爆/S3 范围与间隔) | **生产已闭环 + 未完项具名拒判** | （2026-12-04 更新）`2dc8bac` 已移除运行期 `LoadStage` 读盘改为构建期预计算、接入 T2 四邻高台攻速、接线 S2 尸爆 `SpreadMarksOnDeath` 与 Y 模组击倒结算、修复 S1 强击充能与 2 连击、接入 S3 范围与 `-1.5s` 间隔，并将尚未建模的 S3 `taunt_level` 具名上报 `Gap`。 |
| **塔露拉** | `char_4247_oxi` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/T1 灼燃/S1 恐惧/S2 充能反击/S3 火浪) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S2 群攻优先级与足迹/S2/S3 `DamageDealt` 记账已于 `dcda68c` 修复；<br>2. S3 生产重复加攻与 S2 `Charges` 初始化（`InitSP/SPCost`）、抑制无受击自动清 SP、SP 回充同步均已由 `413afc3` 修复并补生产端到端回归测试（`TestOxiS3ProductionATKNoDoubleBuff`、`TestOxiS2ProductionChargesInitHitAndRecharge`）。 |
| **冻河** | `char_4244_tocka` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/T2 印痕溅射/虚弱/S1 屏障/S2 托管/S3) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S3 多目标与 DoT 记账/重复计杀已于 `dcda68c` 修复；<br>2. S2 托管开技已改走统一 `activate()`、T2 印痕溅射改用 `num.Hypot`、S3 生产攻速双重缩短已由 `413afc3` 修复并补端到端回归测试（`TestTockaSkill2HostedActivationLifecycle`、`TestTockaT2HandlerOnHitSplashNumHypot`、`TestTockaS3ProductionIntervalNoDoubleShorten`）。 |
| **国度** | `char_4246_dminon` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/模组减速/S1-S3/离场清减益) | **主循环已闭合（待核缺口清单）** | （2026-12-04 更新）1. DoT/爆炸/反击记账与重复计杀已于 `dcda68c` 修复；<br>2. `2dc8bac` 已修复离场清理幸存敌人 `dminonAspdDown`、消除 S1–S3 攻速双重消费（含 S2 首次不加攻速），并顺带修复 `operator_aspd.go` 误将对敌 `-15` 攻速天赋扣到自身面板的隐藏断点。 |
| **圣聆初雪** | `char_1046_sbell2` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知键；S1/S3 位移缺口已释放 | 已接 (部署/tick/禁普攻/S1 瞬发法伤寒冷推力与前向扩散/S2 扩域扩散 DoT 离雪寒冷/S3 扩域加速落雪诱导牵引与穿抗/受击反击寒冷) | **生产已闭环** | （2026-12-05 更新）`71e611e` 已接入 `M-X2` 通用位移框架：S1 推力（`applyPush`）与 S3 诱导牵引（`applyAttract` + 离场取消）全链路闭环，零位移缺口直通。 |
| **机械师** | `char_4230_mcnist` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer`) | 已接 (`GapCollector`)，校验解码与未知键；S3 召唤缺口已释放 | 已接 (部署/tick/S1 轮次扣弹/S2 破盾法伤与召唤物屏障/S3 活体召唤物与冲锋物伤结算/战栗/虚弱/离场清理) | **生产已闭环** | （2026-12-05 更新）`4354eda` 已接入 `M-X1` 通用召唤物框架：支持 `EntityDeploys` 手动部署及 S3 自动召唤活体召唤物（`deploySlots=0`）、S2 屏障吸收与归属离场清理，零缺口直通。 |
| **丰川祥子** | `char_4182_oblvns` | 已接 (`operator_handlers_builtin.go` / `buildSakikoSourceSpec`) | 已接 (`RemainingGapsForSpec`)，对 `Mod < 2` 报 `sakiko.talent1.module_required`、对 S1–S3 触发态报 `sakiko.skill{1\|2\|3}.unimplemented` | 已接音符主循环 (部署/tick/转向碰撞核 `sakiko_note_turn.go`/正弦重入/按 note ID 对齐绑定) | **生产已闭环 + S1–S3 具名拒判** | （2026-12-05 更新）`e428bb1` 已接入生产 `buildSakikoSourceSpec`、以 `sakikoOrdinaryTurn` 转向碰撞核替换 `0.2s` 定时命中、按 note `id` 修复混合发射索引错位，并补 `sakiko_prod_regression_test.go`；Mod 2/3 非开技普攻音符配置直通，未实现 S1–S3 具名拒判。 |
| **隐德来希** | `char_4010_etlchi` | 已接 (`operator_handlers_builtin.go` / `buildEntelechiaSourceSpec`) | 已接 (`RemainingGapsForSpec`)，对 `Mod < 2` 报 `entelechia.talent1.module_required`、对 S1–S3 触发态报 `entelechia.skill{1\|2\|3}.unimplemented` | 已接 (部署/1s 脉冲自愈按存活萃血目标判定/DoT 按序结算/无敌判定先于偷取上限/潜能分化充盈) | **生产已闭环 + S1–S3 具名拒判** | （2026-12-05 更新）`e428bb1` 已接入生产 `buildEntelechiaSourceSpec`、修复 `hasEffect` 存活萃血目标判定与无敌敌人偷取上限顺序、按源规格消费 6.0s DoT 与潜能分化充盈，并补 `entelechia_prod_regression_test.go`；Mod 2/3 非开技配置直通，未实现 S1–S3 具名拒判。 |
| **望** | `char_2027_wang` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer` + S3 `4-12` 范围) | 已接 (`wangRemainingGapsFromSpec`)，校验解码/未知键；`M-X1` 缺口已释放 | 已接 (部署/tick/`EntityDeploys` 棋子与跟子落位/S1 DoT 与停顿/S2 `e.wangSlows` 减速/S3 溢出散射、禁普攻与 AOE 穿抗/`SkillStops` 停技返弹/离场清理) | **生产已闭环** | （2026-12-05 更新）`0cdc589` 已接入 `M-X1` 通用召唤物框架与 `SkillStops`：支持 `EntityDeploys`（`deploySlots=0`）落位棋子/跟子、S3 开技溢出散射、20 发弹药耗尽停技与主动停技返弹，零缺口直通。 |
| **赤刃明霄陈** | `char_1050_chen3` | 已接 (`operator_handlers_builtin.go` + `WalkableCells` / `DeployableMeleeCells`) | 已接 (`chen3RemainingGapsFromSpec`)，校验解码/未知键；仅对 T1 弱点报 `damage.weakness`，S2 位移缺口已释放 | 已接 (部署/tick/T2 未受伤计时回血与闪避/S1 连击与沉默/S2 斩击与自身位移返航/S3 剑气移动右转命中/离场清理) | **生产已闭环 + T1 弱点具名拒判** | （2026-12-05 更新）`71e611e` 已接入 `M-X2` 自身位移原语，S2 自身位移与返航闭环并释放 `chen3.skill2.displacement`；E0 全技能零缺口直通，E1/E2 T1 弱点（`damage.weakness`）继续具名拒判。 |
| **令** | `char_2023_ling` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer` + `lingTokenHandler`) | 已接 (`lingRemainingGapsFromSpec`)，校验解码/未知键；`M-X1` 缺口已释放 | 已接 (部署/tick/`EntityDeploys` 清平/逍遥/弦惊部署与部署位权重/S2 瞬发束缚与半血回收/S3 弦惊合体与 0.5s 脉冲/T2 离场回 SP 叠攻/归属离场清理) | **生产已闭环** | （2026-12-05 更新）`c49828b` 已接入 `M-X1` 通用召唤物框架：清平/逍遥/弦惊均以真实召唤实体接入阻挡/攻防/部署位占用（1 位 / 合体 2 位）、S3 合体升格与 T2 回收，零缺口直通。 |
| **电弧** | `char_4195_radian` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer`) | 已接 (`radianRemainingGapsFromSpec`)，校验解码/未知键；`M-X1` 缺口已释放 | 已接 (部署/tick/`EntityDeploys` S1/S2/S3 三种召唤塔部署与部署位/S1 屏障吸收/S3 独立 `magicFragile`/归属离场清理) | **生产已闭环** | （2026-12-05 更新）`0cdc589` 已接入 `M-X1` 通用召唤物框架：S1 戴乌/S2 鳞地/S3 棱镜塔均支持 `EntityDeploys` 扣费、占位、屏障吸收、独立法术脆弱与离场 `entity_exit`，零缺口直通。 |
| **维什戴尔** | `char_1035_wisdel` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer` + S2/S3 `AttackTiming`) | 已接 (`wisdelRemainingGapsFromSpec`)，校验解码/未知键；`M-X1` 缺口已释放 | 已接 (部署/tick/E2 与 S3 自动及 `EntityDeploys` 手动召唤魂灵之影/余震溅射/迷彩保护/S1 眩晕/S2 过载/S3 弹药/离场清理) | **生产已闭环** | （2026-12-05 更新）`4354eda` 已接入 `M-X1` 通用召唤物框架：E2 落地与 S3 开技自动召唤及 `EntityDeploys` 手动部署魂灵之影（`deploySlots=0`），与迷彩保护、攻击协同及离场清理全链路闭环，零缺口直通。 |

---

## 二、通用干员层与 17 位三星库存干员状态

除上述 17 位专属机制干员外，引擎对全库 **460 位可部署干员**（排除 5 位预备干员后的全部常规干员，含 17 位三星干员）提供通用数据驱动支持：

| 机制层级 | 生产实现文件 | 现行状态 | 覆盖范围与边界 |
| --- | --- | --- | --- |
| **面板折算层** | `operator.go`、`talentpanel.go` | **生产已闭环** | 覆盖全部 460 位干员：关键帧银行家舍入插值、信赖（0–100）、潜能（加算与乘算）、模组属性（`battle_equip_table.json`）、天赋常驻面板倍率（`atk`/`def`/`max_hp`）、天赋再部署时间减免（`respawn_time`）。 |
| **通用攻速与条件攻速** | `operator_aspd.go`、`conditional_aspd.go`、`hp_aspd.go`、`count_aspd.go`、`count_module.go` | **生产已闭环** | 常驻天赋/模组攻速；未阻挡攻速 +8（5 个模组白名单）；血量阈值攻速 +10（2 个模组白名单）；攻击范围内敌数 ≥2 攻速 +12（祥子/隐德来希模组 + 2 种固有隐匿敌人 `enemy_1019_jshoot` 状态机）。 |
| **职业特性与通用天赋** | `operator_traits.go`、`talenteffects.go`、`talentfinders.go` | **部分闭环 + 未完项拒判** | 已闭环：普攻连击、强击击、特性溅射、特性掉血、停顿、领主远程 80% 折算、冲锋手击杀回费与撤退返还实付费、部署初始技力、确定性概率暴击/额外治疗（`prob_rng.go`）、圣山祝福免死、团队/回血光环、层数护盾、编队初费（`costbonus.go`）。未闭环特性由 `traitMechanismGaps` 具名拒判。 |
| **通用技能绑定（15 键表）** | `skillmeta.go`、`skilleffects.go`、`skillbind.go`、`skill.go`、`skill_self_heal.go`、`skill_range.go` | **17 位三星干员已闭环；复杂键具名拒判** | 15 个共享黑板键（`atk`/`def`/`attack_speed`/`max_hp`/`base_attack_time`/`atk_scale`/`times`/`max_target`/`cost`/`hp_ratio`/`sp`/`prob`/`damage_type` 等）、3 个瞬发自疗技能（`skcom_heal_self[1/2/3]`）、2 个精确扩域技能（斑点 S1 / 耀骑士临光 S1）已接通；其余 900+ 复杂技能键由 `skillMechanismGaps` 拦截。 |

---

## 三、关卡机制与敌方状态内核三态表

| 模块 / 机制 | 生产实现文件 | 现行状态 | 说明 |
| --- | --- | --- | --- |
| **通用召唤物／装置与主动关技 (`M-X1`)** | `entity_framework.go`、`wire.go`、`buildspec.go`、`sim.go` | **生产已闭环** | （2026-12-05 更新）`2af2b87`..`0cdc589` 打通 `PlayPlan.EntityDeploys` / `SkillStops`、`EntityDeployer` 可选接口、部署位权重计入 `DeployLimit`、扣费与归属离场清理；机械师、维什戴尔、电弧、望、令 5 位干员全部接入。未审召唤师仍由 `mechanism_semantics.go` 严格拒判。 |
| **通用位移框架 (`M-X2` / `E-5`)** | `displacement.go`、`cells.go`、`sim.go`、`skill_range.go` | **生产已闭环** | （2026-12-05 更新）`71e611e` 落地基于 `EnemyStats.Weight` 与免疫的推/拉/诱导物理引擎、分轴碰撞、坑洞即死（`HoleCells`）、路线平滑重接与干员自身位移返航（`relocateOperator`）；圣聆初雪、乌尔比安、赤刃明霄陈 3 位干员已接入。未审推拉干员仍由 `mechanism_semantics.go` 严格拒判。 |
| **怀黍离田地与天桩链** (`huai_shu_li.farmland`) | `mech/huai_shu_li.go`、`mechspec.go`、`enemy_mech.go` | **生产已闭环** | 田地病害三量（缓存/最大/实际）、连通域分割、泵站、清水探针、部署瞬间环境伤害、天桩 4 跳召唤链（含出怪表天桩-乙）、敌方技能「污」及重生明识形态（`enterPm2`）。 |
| **积雪铺场** (`snow.field`) | `mech/snow.go`、`snowspec.go` | **生产已闭环** | （2026-12-04 更新）`5f0da2b` 已在保持 `mech.Mechanism` 原签名不变的前提下接通 S1 前向扩散、S2 多跳扩散上限与雪格法术 DoT/离雪寒冷、以及 S3 加速落雪间隔覆写。 |
| **链式跳跃骨架** (`chain`) | `mech/chain.go` | **仅单测骨架（未接生产）** | `init()` 注册 `"chain"`，仅实现第 1、2 跳，第 3 跳返回 `ErrJumpUndetermined`，未实现任何帧钩子，`mechspec.go` 不产出该机制。 |
| **关卡难度属性与黑板乘数** | `stagemul.go`、`stagemul_bb.go` | **生产已闭环** | `enemy_attribute_mul` / `ebuff_attribute` 属性乘数，以及四星/六星档 `enemy_talent_blackb_mul` / `enemy_skill_blackb_mul` 黑板乘数 + 重跑 `DeriveBlackboardFields()` 均已接通 `spawns.go`。 |
| **元素损伤内核** | `element.go` | **仅塔露拉灼燃局部触发，未通用闭环** | 523 行状态机含 5 元素与两列爆发表，但生产仅 `sim.go:3345-3355` 塔露拉普攻调用 `elemFire` 记录 5s 爆发窗口；爆发表伤害/凋亡/神经/溟痕效果与冷却推进均未接主循环。 |
| **控制与异常状态独立内核** | `control.go`、`fear.go`、`palsy.go`、`resist.go`、`fragile.go`、`stealth.go`、`refraction.go` | **仅单测内核（生产零调用）** | 7 个文件均已完成独立函数/状态机编写与单元测试，但在 `sim.go` 生产主循环中**零调用**（主循环仍使用 `sim.go` 内置的简单 `stunTimer`/`freezeTimer`/`coldTimer`/`fearTimer` 计时器）。 |
