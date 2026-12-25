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
| **乌尔比安** | `char_4145_ulpia` | 已接 (`operator_handlers_builtin.go` + 技能范围 + `DeployableMeleeCells`) | 已接 (`GapCollector`)，校验解码与未知键；S1/S3 位移与 T2 光环缺口均已释放 | 已接 (部署/tick/受击自疗/击杀叠层/阻挡/S1 拖拽/S3 抛锚位移与返航/T2 深海猎人跨干员光环) | **生产已闭环** | （2026-12-05 更新）`71e611e` 接入 `M-X2` S1 拖拽与 S3 抛锚位移/返航；`069ed91` 补齐 `GroupID=="abyssal"` 跨干员 T2 深海猎人光环与离场清理，零缺口直通。 |
| **逻各斯** | `char_4133_logos` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知键；4 项缺口均已释放 | 已接 (部署/tick/T1 散播与凋亡爆发追伤/T2 减抗/模组 X 凋亡损伤/模组 Y 精英领袖回技力/S2 锁定/S3 多目标与敌方弹道减速清空) | **生产已闭环** | （2026-12-05 更新）`09eb9ef` 依托通用元素损伤与敌方弹道追踪（`logos_projectile.go`）全量闭环模组 X 凋亡损伤、T1 凋亡爆发元素追伤、模组 Y 精英/领袖回技力与 S3 弹道抑制，零缺口直通。 |
| **提丰** | `char_2012_typhon` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知黑板键；零缺口直通 | 已接 (部署/tick/T1 连击破甲/T2 技能期首(双)击增攻与停顿/模组 X·Y/S1 强力击/S2 双靶无限持续/S3 5.5s 间隔弹药全图锁定) | **生产已闭环** | （2026-12-05 更新）`cdfebb0` 完成全量 gamedata 审计与语义闭环：修复 T2「重如沼泥」技能期触发与模组 Y `max_stack_cnt=2` 计数、修复 T1 连击跨目标不重置、修复 S3 攻击间隔加算 `2.4+3.1=5.5s`，并升级 `typhonRemainingGapsFromSpec` 为解码与未知键门禁（24 组合矩阵 0 缺口直通）。 |
| **阿斯卡纶** | `char_4132_ascln` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知键；S3 嘲讽缺口已释放 | 已接 (部署预计算高台/tick/T2 高台攻速/S1 充能追袭/S2 尸爆/S3 范围、间隔与嘲讽权重) | **生产已闭环** | （2026-12-05 更新）`069ed91` 落地通用干员 `tauntLevel` 选靶权重并接入阿斯卡纶 S3 `taunt_level`，零缺口直通。 |
| **塔露拉** | `char_4247_oxi` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知黑板键；零缺口直通 | 已接 (部署/tick/T1 停攻增伤与灼燃损伤/T2 全场灼燃爆发足迹与地面过滤/S1 强击目标格地面 AoE 恐惧/S2 5 层充能反击与灼燃联动/S3 火浪元素爆发) | **生产已闭环** | （2026-12-05 更新）`cdfebb0` 完成全量 gamedata 审计与语义闭环：修复 S1 无限持续与目标格地面 AoE 恐惧、修复 S2 `maxChargeTime` 键名与 `damage_remaining_scale`/T1 联动、修复 S3 爆发期走 `ELEMENT` 伤害与 T1 联动、补齐 T2 全场灼燃爆发监听与飞行单位过滤、修正 T1 单次出手衰减频次，并升级 `oxiRemainingGapsFromSpec` 为解码与未知键门禁（全矩阵 0 缺口直通）。 |
| **冻河** | `char_4244_tocka` | 已接 (`operator_handlers_builtin.go` + `operators.go`) | 已接 (`GapCollector`)，校验解码与未知黑板键；零缺口直通 | 已接 (部署/tick/T1 回技力治疗/T2 强化普攻范围溅射虚弱 DoT/S1 衰减屏障反击晕眩/S2 托管/S3 标记转移与增攻) | **生产已闭环** | （2026-12-05 更新）`bb80bca` 完成全量 gamedata 审计与语义闭环：补齐 T2「雪的印痕」强化普攻半径 1.5 物理溅射伤害、S3 标记转移排除冻河自身、S3 额外回技力尊重队友开技状态，并将 `tockaRemainingGapsFromSpec` 升级为解码与未知黑板键门禁接入 `operators.go`，全练度零缺口直通。 |
| **国度** | `char_4246_dminon` | 已接 (`operator_handlers_builtin.go` + `operators.go`) | 已接 (`GapCollector`)，校验解码与未知黑板键；零缺口直通 | 已接 (部署/tick/T1 坍缩降攻速与 DoT/T2 离场引爆清理/AMB-X 减速/S1 停顿/S2-S3 扩域/S3 地面过滤与四格 AoE 反击) | **生产已闭环** | （2026-12-05 更新）`bb80bca` 完成全量 gamedata 审计与语义闭环：补齐 `dminonHandler.TargetRange`（S2 `y-3` / S3 `y-10` 扩域生效）、S3 攻击国度敌人过滤飞行单位与不可选中目标、修复 S3 受击反击四格 AoE 结算与重复计杀，并将 `dminonRemainingGapsFromSpec` 升级为解码与未知黑板键门禁接入 `operators.go`，全练度零缺口直通。 |
| **圣聆初雪** | `char_1046_sbell2` | 已接 (`operator_handlers_builtin.go`) | 已接 (`GapCollector`)，校验解码与未知键；S1/S3 位移缺口已释放 | 已接 (部署/tick/禁普攻/S1 瞬发法伤寒冷推力与前向扩散/S2 扩域扩散 DoT 离雪寒冷/S3 扩域加速落雪诱导牵引与穿抗/受击反击寒冷) | **生产已闭环** | （2026-12-05 更新）`71e611e` 已接入 `M-X2` 通用位移框架：S1 推力（`applyPush`）与 S3 诱导牵引（`applyAttract` + 离场取消）全链路闭环，零位移缺口直通。 |
| **机械师** | `char_4230_mcnist` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer`) | 已接 (`GapCollector`)，校验解码与未知键；S3 召唤缺口已释放 | 已接 (部署/tick/S1 轮次扣弹/S2 破盾法伤与召唤物屏障/S3 活体召唤物与冲锋物伤结算/战栗/虚弱/离场清理) | **生产已闭环** | （2026-12-05 更新）`4354eda` 已接入 `M-X1` 通用召唤物框架：支持 `EntityDeploys` 手动部署及 S3 自动召唤活体召唤物（`deploySlots=0`）、S2 屏障吸收与归属离场清理，零缺口直通。 |
| **丰川祥子** | `char_4182_oblvns` | 已接 (`operator_handlers_builtin.go` / `buildSakikoSourceSpec` + S3 范围) | 已接 (`RemainingGapsForSpec`)，校验未知黑板键；无模组与 S1–S3 缺口均已释放 | 已接全链路 (无模组/Mod1 基础音符/Mod2-3 转向碰撞核/T2 Fever/S1 充能 8 音符/S2 钢琴风琴切换与 Fever 二连/S3 扩域双音色极值索敌与免死) | **生产已闭环** | （2026-12-05 更新）`2299391` 补齐无模组与 Mod 1 基础音符、T2 Fever、S1–S3 技能本体（`sakiko_skills.go`），保持 Mod 2/3 音符转向核逐位不变，全练度全技能零缺口直通。 |
| **隐德来希** | `char_4010_etlchi` | 已接 (`operator_handlers_builtin.go` / `buildEntelechiaSourceSpec` + S3 范围) | 已接 (`RemainingGapsForSpec`)，校验未知黑板键；无模组与 S1–S3 缺口均已释放 | 已接全链路 (E0-E2 无模组及 Mod1-3 T1 偷血 DoT 与 T2 重盈/S1 强击二连/S2 双血镰 0.5s 切割/S3 扩域心烛分摊与 35% 最低伤) | **生产已闭环** | （2026-12-05 更新）`140e20b` 补齐 E0–E2 无模组与 Mod 1 基础分支及 S1–S3 技能本体（`entelechia_skills.go`），保持 Mod 2/3 回归逐位不变，全练度全技能零缺口直通。 |
| **望** | `char_2027_wang` | 已接 (`operator_handlers_builtin.go` + `EntityDeployer` + S3 `4-12` 范围) | 已接 (`wangRemainingGapsFromSpec`)，校验解码/未知键；`M-X1` 缺口已释放 | 已接 (部署/tick/`EntityDeploys` 棋子与跟子落位/S1 DoT 与停顿/S2 `e.wangSlows` 减速/S3 溢出散射、禁普攻与 AOE 穿抗/`SkillStops` 停技返弹/离场清理) | **生产已闭环** | （2026-12-05 更新）`0cdc589` 已接入 `M-X1` 通用召唤物框架与 `SkillStops`：支持 `EntityDeploys`（`deploySlots=0`）落位棋子/跟子、S3 开技溢出散射、20 发弹药耗尽停技与主动停技返弹，零缺口直通。 |
| **赤刃明霄陈** | `char_1050_chen3` | 已接 (`operator_handlers_builtin.go` + `WalkableCells` / `DeployableMeleeCells`) | 已接 (`chen3RemainingGapsFromSpec`)，校验解码/未知键；S2 位移与 T1 弱点缺口均已释放 | 已接 (部署/tick/T1 形意洞照弱点伤害/T2 未受伤计时回血与闪避/S1 连击与沉默/S2 斩击与自身位移返航/S3 剑气移动右转命中/离场清理) | **生产已闭环** | （2026-12-05 更新）`71e611e` 接入 S2 自身位移与返航；`069ed91` 补齐 T1「形意洞照」弱点伤害（`damage.weakness`），E0/E1/E2 全技能零缺口直通。 |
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
| **元素损伤内核** | `element.go`、`element_sim.go` | **生产已闭环** | （2026-12-05 更新）`ee992e9` 已将 5 元素状态机、领袖 2000 EP / 常规 1000 EP、`EpDamageResistance` / `EpResistance`、`burstOnEnemy` 全部爆发效果（直伤/永久减防/减抗/衰减虚弱/麻痹/持续伤）与冷却免疫重置接入 `sim.go` 主循环，并统一塔露拉灼燃与逻各斯凋亡入口。 |
| **控制与异常状态独立内核** | `control.go`、`fear.go`、`palsy.go`、`resist.go`、`fragile.go`、`stealth.go`、`refraction.go`、`status_kernels_sim.go` | **生产已闭环** | （2026-12-05 更新）`5713338` 已将全部 7 个独立内核接入 `sim.go` 生产主循环（通用脆弱/法术脆弱、麻痹打断、折射与沉默失效、抵抗加速衰减、隐匿/迷彩/反隐索敌、恐惧扇区逃跑与诱导优先级、能力与战栗控制门控），并附 `status_kernels_sim_test.go` 端到端验收。 |
| **星星不愿入睡（明晰梦域／沉睡／全敌人）** (`act56side.dream`) | `mech/act56side.go`、`enemy_act56side.go`、`mechspec.go`、`stage_pack_loader.go`、`tools/build_stage_and_enemy_packs.py` | **生产已闭环（Week-1 9 关）** | （2026-12-06 更新）同步 `act56side` 最新数据并构建 `data/stages_act56side.sqlite`（`DS-TR-1`、`DS-1`..`DS-8`）；实现全局技力惩罚、明晰梦域地块与觉醒道标（`trap_340_dctnode` `x-5`）、梦境通讯逐层唤醒与传技力、干员沉睡（无敌/不可行动/不可阻挡）、9 种敌方机制与 DS-8 首领「邪恶巫婆」二阶段光环/屏障/召唤/亡语，并附 `stage_act56side_test.go` 回归测试。 |
