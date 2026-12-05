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
| **乌尔比安** | `char_4145_ulpia` | 已接 (`:1085` + 技能范围 `:1089`) | 已接 (`:297`)，对 S1 位移力度、S3 抛锚位移、T2 深海猎人光环返回具名 `Gap` | 已接 (`:1240` 部署、`:1783` tick、`:4860` 受击自疗、`:4356` 击杀叠层、`:842` 阻挡) | **部分闭环 + 未完项具名拒判** | T1 受击自疗（含 X 模组）、T2 击杀加攻/HP、Y 模组阻挡增伤及 S2 属性已接主循环；**因 T2 深海猎人光环在 E2 恒产出具名 `Gap`，E2 生产规格进 `runSim` 会被门禁具名拒跑**（符合不静默近似原则）。 |
| **逻各斯** | `char_4133_logos` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S3 弹道抑制、T1 元素条件、模组元素损伤与回技力返回具名 `Gap` | 已接 (部署/tick/T1 散播/T2 减抗/S2 锁定/S3 多目标) | **生产已闭环 + 未完项具名拒判** | （2026-12-03 更新）1. S3 多目标已由 `dcda68c` 的 `MaxTargetOverride` 优先级前置修复；<br>2. T1 双重概率抽样已由 `f4f8c34` 修复（生产跳过通用 `TalentProc*` 装配，仅走 `logosTalent1OnAttack` 单一确定性抽样链，已补 `TestLogosProductionSpecSingleDeterministicProcChain`）。 |
| **提丰** | `char_2012_typhon` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **`typhonRemainingGapsFromSpec` 恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/破甲/停顿/模组/S2 无限持续/S3 弹药) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S2 多目标已由 `dcda68c` 的 `MaxTargetOverride` 优先级前置修复；<br>2. S2 同帧双激活与二次开启无限持续、S3 生产 `Skill.Ammo` 装配与逐发扣弹收技均已由 `f4f8c34` 修复并补全生产端到端回归测试（`TestTyphonS2SingleActivationFirstFiniteSecondInfinite`、`TestTyphonS3ProductionAmmoConsumptionAndDeactivation`）。 |
| **阿斯卡纶** | `char_4132_ascln` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S3 嘲讽权重（`ascln.skill3.taunt_level`）与未消费键具名上报 `Gap` | 已接 (部署预计算高台/tick/T2 高台攻速/S1 充能追袭/S2 尸爆/S3 范围与间隔) | **生产已闭环 + 未完项具名拒判** | （2026-12-04 更新）`2dc8bac` 已移除运行期 `LoadStage` 读盘改为构建期预计算、接入 T2 四邻高台攻速、接线 S2 尸爆 `SpreadMarksOnDeath` 与 Y 模组击倒结算、修复 S1 强击充能与 2 连击、接入 S3 范围与 `-1.5s` 间隔，并将尚未建模的 S3 `taunt_level` 具名上报 `Gap`。 |
| **塔露拉** | `char_4247_oxi` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/T1 灼燃/S1 恐惧/S2 充能反击/S3 火浪) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S2 群攻优先级与足迹/S2/S3 `DamageDealt` 记账已于 `dcda68c` 修复；<br>2. S3 生产重复加攻与 S2 `Charges` 初始化（`InitSP/SPCost`）、抑制无受击自动清 SP、SP 回充同步均已由 `413afc3` 修复并补生产端到端回归测试（`TestOxiS3ProductionATKNoDoubleBuff`、`TestOxiS2ProductionChargesInitHitAndRecharge`）。 |
| **冻河** | `char_4244_tocka` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/T2 印痕溅射/虚弱/S1 屏障/S2 托管/S3) | **主循环已闭合（待核缺口清单）** | （2026-12-03 更新）1. S3 多目标与 DoT 记账/重复计杀已于 `dcda68c` 修复；<br>2. S2 托管开技已改走统一 `activate()`、T2 印痕溅射改用 `num.Hypot`、S3 生产攻速双重缩短已由 `413afc3` 修复并补端到端回归测试（`TestTockaSkill2HostedActivationLifecycle`、`TestTockaT2HandlerOnHitSplashNumHypot`、`TestTockaS3ProductionIntervalNoDoubleShorten`）。 |
| **国度** | `char_4246_dminon` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，但 **专属函数恒返回空切片**（待核实是否遗漏未实现子机制） | 已接 (部署/tick/模组减速/S1-S3/离场清减益) | **主循环已闭合（待核缺口清单）** | （2026-12-04 更新）1. DoT/爆炸/反击记账与重复计杀已于 `dcda68c` 修复；<br>2. `2dc8bac` 已修复离场清理幸存敌人 `dminonAspdDown`、消除 S1–S3 攻速双重消费（含 S2 首次不加攻速），并顺带修复 `operator_aspd.go` 误将对敌 `-15` 攻速天赋扣到自身面板的隐藏断点。 |
| **圣聆初雪** | `char_1046_sbell2` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S1 推力（`sbell2.skill1.displacement`）、S3 诱导位移（`sbell2.skill3.displacement`）与未消费键具名上报 `Gap` | 已接 (部署/tick/禁普攻/S1 瞬发法伤寒冷与前向扩散/S2 扩域扩散 DoT 离雪寒冷/S3 扩域加速落雪与穿抗/受击反击寒冷) | **生产已闭环 + 位移项具名拒判** | （2026-12-04 更新）`5f0da2b` 已闭合 S1 瞬发范围法伤/寒冷/前向扩散与多充能保留、S2 `mech/snow.go` 多跳扩散上限/雪格 DoT/离雪寒冷、S3 `x-2` 扩域与 `1.5s` 加速落雪，并修复模组 Y 潜能漏滤与 `AtkScale`；尚依赖位移框架（`M-X2`）的 S1 推力与 S3 诱导位移已具名上报 `Gap`。 |
| **机械师** | `char_4230_mcnist` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，对 S3 活体召唤物生产部署（`mcnist.skill3.token_deploy`）与未消费键具名上报 `Gap` | 已接 (部署/tick/S1 轮次扣弹/S2 破盾法伤结算/S3 冲锋物伤结算/屏障/战栗/虚弱) | **生产已闭环 + S3 召唤具名拒判** | （2026-12-04 更新）`f2b9374` 已修复 S2 破盾法伤与 S3 冲锋物伤抗性结算及 `DamageDealt` 记账、修复 S1 按五连射轮次扣弹及 S2 普攻倍率/加攻重复；因通用召唤物部署框架（`M-X1`）尚未支持 `PlayPlan` 落位，S3 由 `mcnist.skill3.token_deploy` 具名拒判，不再静默空转。 |
| **丰川祥子** | `char_4182_oblvns` | 已接 (`operator_handlers_builtin.go` / `buildSakikoSourceSpec`) | 已接 (`RemainingGapsForSpec`)，对 `Mod < 2` 报 `sakiko.talent1.module_required`、对 S1–S3 触发态报 `sakiko.skill{1\|2\|3}.unimplemented` | 已接音符主循环 (部署/tick/转向碰撞核 `sakiko_note_turn.go`/正弦重入/按 note ID 对齐绑定) | **生产已闭环 + S1–S3 具名拒判** | （2026-12-05 更新）`e428bb1` 已接入生产 `buildSakikoSourceSpec`、以 `sakikoOrdinaryTurn` 转向碰撞核替换 `0.2s` 定时命中、按 note `id` 修复混合发射索引错位，并补 `sakiko_prod_regression_test.go`；Mod 2/3 非开技普攻音符配置直通，未实现 S1–S3 具名拒判。 |
| **隐德来希** | `char_4010_etlchi` | 已接 (`operator_handlers_builtin.go` / `buildEntelechiaSourceSpec`) | 已接 (`RemainingGapsForSpec`)，对 `Mod < 2` 报 `entelechia.talent1.module_required`、对 S1–S3 触发态报 `entelechia.skill{1\|2\|3}.unimplemented` | 已接 (部署/1s 脉冲自愈按存活萃血目标判定/DoT 按序结算/无敌判定先于偷取上限/潜能分化充盈) | **生产已闭环 + S1–S3 具名拒判** | （2026-12-05 更新）`e428bb1` 已接入生产 `buildEntelechiaSourceSpec`、修复 `hasEffect` 存活萃血目标判定与无敌敌人偷取上限顺序、按源规格消费 6.0s DoT 与潜能分化充盈，并补 `entelechia_prod_regression_test.go`；Mod 2/3 非开技配置直通，未实现 S1–S3 具名拒判。 |
| **望** | `char_2027_wang` | 已接 (`operator_handlers_builtin.go` + S3 `4-12` 范围，统一弹药口径，`ConsumerImplemented=true`) | 已接 (`wangRemainingGapsFromSpec`)，校验解码/未知键，对受 `M-X1` 阻塞的棋子/跟子落位与 S3 溢出部署报 `wang.trap.deploy` / `wang.skill3.token_deploy` | 已接 (部署/tick/S1 DoT 与停顿/S2 `e.wangSlows` 减速与过期清理/S3 禁普攻与 AOE 穿抗结算/`DamageDealt` 记账/离场清理) | **生产已闭环 + 装置落位 `M-X1` 具名拒判** | （2026-12-05 更新）`e0505fa` 已依据 `docs/wang-mechanics.md` 裁定 16 统一 `wang_inventory.go` 与 `wang_skill_runtime.go` 的弹药扣减口径（4 跟子均扣 4 弹），接入 `sim.go` 主循环与离场 `e.wangSlows` 清理并补 `wang_mechanics_test.go`；棋子/跟子独立落位受 `M-X1` 阻塞具名拒判。 |
| **赤刃明霄陈** | `char_1050_chen3` | 已接 (`operator_handlers_builtin.go` + `WalkableCells` 预收集) | 已接 (`chen3RemainingGapsFromSpec`)，校验解码/未知键，对 T1 弱点报 `damage.weakness`、对 S2 位移报 `chen3.skill2.displacement` | 已接 (部署/tick/T2 未受伤计时回血与闪避/S1 连击与沉默/S2 斩击状态/S3 剑气移动右转命中与 `DamageDealt` 记账/离场清理) | **生产已闭环 + 弱点/S2 位移具名拒判** | （2026-12-05 更新）`736d9f6`（merge `edd82c7`）已将离线状态机与剑气完整接入 `sim.go` 主循环并补 `chen3_mechanics_test.go`；E0+S1 生产规格零缺口直通，E1/E2 T1 弱点（`damage.weakness`）与 S2 自身位移（`chen3.skill2.displacement`）具名拒判。 |
| **令** | `char_2023_ling` | 已接 (`operator_handlers_builtin.go` + 排除 T2 静态折算 + S2 瞬发充能) | 已接 (`lingRemainingGapsFromSpec`)，校验解码/未知键，对受 `M-X1` 阻塞的召唤物落位与合体报 `ling.token.deploy` / `ling.skill{1\|2\|3}.token_deploy` | 已接 (部署/tick/敌方 `bindTimer` 束缚/S2 瞬发法伤束缚与 SP 保留/S3 弦惊 0.5s 脉冲与在场召唤物推进/T2 离场回 SP 叠攻/`DamageDealt` 记账/离场清理) | **生产已闭环 + 召唤体 `M-X1` 具名拒判** | （2026-12-05 更新）`90796fc`（merge `4c22351`）已接入 `sim.go` 主循环、新增 `enemy.bindTimer` 束缚与离场清理并补 `ling_mechanics_test.go`；召唤物独立落位与合体受 `M-X1` 阻塞具名拒判。 |
| **电弧** | `char_4195_radian` | 已接 (`operator_handlers_builtin.go` + 防 T2 面板重复折算) | 已接 (`radianRemainingGapsFromSpec`)，校验解码/未知键，对受 `M-X1` 阻塞的召唤塔落位报 `radian.talent1.token_deploy` / `radian.skill{1\|2\|3}.token_deploy` | 已接 (部署/tick 消费 `radian_sim_tick.go`/S1 屏障吸收/S3 独立 `magicFragile` 法术脆弱与停顿/已有塔推进与 `DamageDealt` 记账/离场清理) | **生产已闭环 + 召唤塔 `M-X1` 具名拒判** | （2026-12-05 更新）`f001f50` 已接入 `sim.go` 主循环（含 S1 屏障吸收、S3 独立法术脆弱 `magicFragile`、已有召唤塔推进与离场清理）并补 `radian_mechanics_test.go`；三种召唤塔独立落位受 `M-X1` 阻塞具名拒判。 |
| **维什戴尔** | `char_1035_wisdel` | 已接 (`operator_handlers_builtin.go` + S2/S3 `AttackTiming` 与 S3 `Ammo=6`) | 已接 (`wisdelRemainingGapsFromSpec`)，校验解码/未知键，对依赖 `M-X1` 的 E2/S3 魂灵之影部署报 `wisdel.talent2.token_deploy` / `wisdel.skill3.token_deploy` | 已接 (部署/tick/投掷手禁对空/余震溅射/确定性爆破/迷彩免远程索敌/S1 眩晕强击/S2 过载多目标/S3 弹药消耗/已有 Ward 协同/离场清理) | **生产已闭环 + 召唤体 `M-X1` 具名拒判** | （2026-12-05 更新）`3457239`（merge `f253472`）已修复模组潜能筛选与 E0 默认爆破误触，并将攻防/余震/迷彩/S1–S3 接入主循环、补 `wisdel_mechanics_test.go`；E0 S1 / E1 S1 / E1 S2 零缺口直通，E2/S3 魂灵之影落位受 `M-X1` 阻塞具名拒判。 |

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
| **怀黍离田地与天桩链** (`huai_shu_li.farmland`) | `mech/huai_shu_li.go`、`mechspec.go`、`enemy_mech.go` | **生产已闭环** | 田地病害三量（缓存/最大/实际）、连通域分割、泵站、清水探针、部署瞬间环境伤害、天桩 4 跳召唤链（含出怪表天桩-乙）、敌方技能「污」及重生明识形态（`enterPm2`）。 |
| **积雪铺场** (`snow.field`) | `mech/snow.go`、`snowspec.go` | **生产已闭环** | （2026-12-04 更新）`5f0da2b` 已在保持 `mech.Mechanism` 原签名不变的前提下接通 S1 前向扩散、S2 多跳扩散上限与雪格法术 DoT/离雪寒冷、以及 S3 加速落雪间隔覆写。 |
| **链式跳跃骨架** (`chain`) | `mech/chain.go` | **仅单测骨架（未接生产）** | `init()` 注册 `"chain"`，仅实现第 1、2 跳，第 3 跳返回 `ErrJumpUndetermined`，未实现任何帧钩子，`mechspec.go` 不产出该机制。 |
| **关卡难度属性与黑板乘数** | `stagemul.go`、`stagemul_bb.go` | **生产已闭环** | `enemy_attribute_mul` / `ebuff_attribute` 属性乘数，以及四星/六星档 `enemy_talent_blackb_mul` / `enemy_skill_blackb_mul` 黑板乘数 + 重跑 `DeriveBlackboardFields()` 均已接通 `spawns.go`。 |
| **元素损伤内核** | `element.go` | **仅塔露拉灼燃局部触发，未通用闭环** | 523 行状态机含 5 元素与两列爆发表，但生产仅 `sim.go:3345-3355` 塔露拉普攻调用 `elemFire` 记录 5s 爆发窗口；爆发表伤害/凋亡/神经/溟痕效果与冷却推进均未接主循环。 |
| **控制与异常状态独立内核** | `control.go`、`fear.go`、`palsy.go`、`resist.go`、`fragile.go`、`stealth.go`、`refraction.go` | **仅单测内核（生产零调用）** | 7 个文件均已完成独立函数/状态机编写与单元测试，但在 `sim.go` 生产主循环中**零调用**（主循环仍使用 `sim.go` 内置的简单 `stunTimer`/`freezeTimer`/`coldTimer`/`fearTimer` 计时器）。 |
