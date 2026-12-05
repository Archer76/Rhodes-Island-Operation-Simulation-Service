# 派单：M-X2 通用位移框架（推拉／诱导／自身位移）与初雪／乌尔比安／赤刃明霄陈接入

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done（已合入 `main @ 71e611e`）
> **分支 / Worktree**：`wip/mx2-displacement-20261205` / `.agents/worktrees/mx2-displacement-20261205`
> **前置基线**：`main @ e3825a7`

## 1. 背景与目标

`docs/roadmap.md` 中的 `M-X2`（推拉、诱导、自身位移）及 `E-5`（`EnemyStats.Weight` 消费）尚未在 `sim.go` 主循环落地，导致以下 3 位已接主循环的干员在特定技能上仍被具名拒判：
- **圣聆初雪（`char_1046_sbell2`）**：S1 推力（`sbell2.skill1.displacement`）、S3 诱导位移（`sbell2.skill3.displacement`）
- **乌尔比安（`char_4145_ulpia`）**：S1 拖拽（`ulpia.skill1.displacement_force`）、S3 抛锚自身位移与返航（`ulpia.skill3.projectile_displacement`）
- **赤刃明霄陈（`char_1050_chen3`）**：S2 自身位移（`chen3.skill2.displacement`）

本单实现通用位移物理引擎（推拉、诱导牵引、坑洞即死、可行走格碰撞、位移后路线重接、干员自身位移与返航），并将上述 3 位干员的位移技能完整接入主循环，释放对应的位移 Gap（**严禁改动非位移类 Gap**，如乌尔比安 T2 深海猎人光环、赤刃明霄陈 T1 `damage.weakness`、或未审通用干员的 `skill.displacement`）。

## 2. 具体任务范围

1. **通用位移物理引擎（新建 `rios-sim/displacement.go`）**：
   - **敌方位移状态（挂载到 `enemy` 结构体）**：
     - 消费 `e.spec.Weight`（重量，缺失时默认 0）与免疫检查（`e.spec.Immunities["shiftImmune"]` / `e.spec.Immunities["unbalanced"]`）。
     - **推拉力度公式（PRTS 权威阶梯）**：有效力度 `eff = forceLevel - weight`（支持 float64 力度/重量）；`eff <= -2` 不产生位移；`eff == -1` 极微弱晃动（不脱离阻挡/极短位移）；`eff >= 0` 按力度差阶梯给初速度 `v0` 与持续/摩擦衰减模型（参考明日方舟标准推拉物理：摩擦加速度减至 0，保证确定性与可测试性，在注释中清晰标明口径与来源）。
     - **三种敌方位移原语**：
       - `applyPush(e, origin, dir, forceLevel)`：推开（沿来源→敌人方向或指定朝向）；
       - `applyPull(e, targetPos, forceLevel)`：拉近（向目标点牵引，到达目标点附近停止避免过冲）；
       - `applyAttract(e, targetPos, speedOrForce, duration)`：持续诱导牵引（如初雪 S3，在持续时间内向目标点平滑移动）。
     - **位移帧推进与碰撞（在 `sim.go` 帧序 3 敌方推进前/分支执行）**：
       - 失衡位移期间解除阻挡（若已被阻挡则释放 `blockedBy` 并从干员阻挡队列移除），跳过常规 `advance()`，按速度矢量积分 `e.position`；
       - 地图边界与可行走格碰撞（若 `Spec` 提供 `WalkableCells` 或通过地图格校验：地面敌人撞到不可通行格/高台边界按轴截停，飞行敌人不受地面不可通行限制）；
       - **坑洞即死**：在 `wire.go::Spec` / `buildspec.go` / `specgo.go::specKeysGoOnly` 支持可选 `HoleCells [][2]int`（`json:"hole_cells,omitempty"`，从 `Stage` 地图 `tile_hole` 提取），当非飞行敌人位移中心落入坑洞格时立即判死（`hp = 0`, 记入击杀/来源 `lastHitBy`）；
       - **位移结束重接路线**：位移速度归零后，将敌人从当前坐标重新衔接回原路线最近的有效前进点（保持 `legIndex` / `legU` 与 `progress` 合法单调不回退为负，避免瞬移或卡死）。
   - **干员自身位移原语（`relocateOperator`）**：
     - 支持干员在战场内合法格间位移（如乌尔比安 S3 抛锚落地与技能结束返航、赤刃明霄陈 S2 冲锋）：
     - 移动前释放当前阻挡的所有敌人，更新 `op.pos` / `op.cell` 及攻击范围偏移，记录位移事件；
     - 支持保存原位并在技能结束（`OnSkillDeactivate`）时返航原位（若原位已被占据或已离场则安全处理）。
2. **接入三位位移干员并释放对应位移 Gap**：
   - 先仔细阅读以下现有实现与文档：
     - `docs/char_1046_sbell2-mechanics.md`、`rios-sim/sbell2_spec.go`、`rios-sim/sbell2_mechanics_test.go`
     - `docs/char_4145_ulpia-mechanics.md`、`rios-sim/ulpia_spec.go`、`rios-sim/ulpia_mechanics_test.go`
     - `docs/chen3-mechanics.md`、`rios-sim/chen3_spec.go`、`rios-sim/chen3_mechanics_test.go`
   - **圣聆初雪（`sbell2`）**：
     - S1 释放时对命中敌人调用 `applyPush`（使用黑板 `force` 与干员朝向）；
     - S3 释放时对目标施加 `applyAttract`（使用黑板 `attract_time`）；
     - 解除 `sbell2.skill1.displacement` 与 `sbell2.skill3.displacement` 缺口，更新 `sbell2_mechanics_test.go` 中旧的“拒判位移”断言为“位移实际生效 + 零位移缺口”回归测试。
   - **乌尔比安（`ulpia`）**：
     - S1 释放时对命中敌人调用 `applyPull`（使用黑板 `force` 拉向乌尔比安）；
     - S3 开启时按 `projectile_range` 与朝向寻找最远合法可部署地面格（或目标格）抛锚并调用 `relocateOperator` 位移，技能结束（`OnSkillDeactivate`）时返航原位；
     - 解除 `ulpia.skill1.displacement_force` 与 `ulpia.skill3.projectile_displacement` 缺口（**保留 T2 深海猎人光环 Gap 不动**），更新 `ulpia_mechanics_test.go`。
   - **赤刃明霄陈（`chen3`）**：
     - S2 斩击触发时调用 `relocateOperator` 执行自身位移并更新阻挡/斩击坐标；
     - 解除 `chen3.skill2.displacement` 缺口（**保留 T1 `damage.weakness` Gap 不动**），更新 `chen3_mechanics_test.go`。
3. **测试（新建 `rios-sim/displacement_test.go` + 更新 3 个干员测试）**：
   - 覆盖：重量 vs 力度差（轻敌推远、重敌不动、`shiftImmune` 免疫）、拉近不越界、诱导持续牵引、墙壁阻挡、坑洞即死、位移后顺利重接路线继续走到终点、干员位移释放阻挡与返航；
   - 覆盖：初雪 S1 推力 + S3 诱导、乌尔比安 S1 拖拽 + S3 抛锚位移返航、赤刃明霄陈 S2 自身位移端到端回归测试。

## 3. 约束与验收口径

- 严格遵守零近似原则：**不要修改 `mechanism_semantics.go` 中面向通用未审干员的 `skill.displacement` 拒判门禁**（只释放本次真正接入并验证的初雪/乌尔比安/赤刃明霄陈 3 位干员的专属位移 Gap，以及在 `mechanism_gaps.go` 中对这 3 位已消费的位移键做精准放行）。
- 仅在 `.agents/worktrees/mx2-displacement-20261205` 内修改代码，**不要执行 `git commit` 或 `git push`**。
- 测试命令必须携带：
  `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"; $env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`
- 完成时按五字段回报（变更文件、核心设计、测试结果、遗留风险/边界、待主控合入确认）。
