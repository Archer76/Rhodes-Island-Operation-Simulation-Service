# 派单：M-X1 通用召唤物／装置部署框架与主动关技（SkillStops）底座

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done（已合入 `main @ 2af2b87`）
> **分支 / Worktree**：`wip/mx1-framework-20261205` / `.agents/worktrees/mx1-framework-20261205`
> **前置基线**：`main @ e3825a7`

## 1. 背景与目标

`core/plan.go` 已经解析并校验了 `PlayPlan.EntityDeploys`（`EntityDeployOrder`）和 `PlayPlan.SkillStops`（`SkillStopOrder`），但 `BuildSpecFull`、`wire.go::Spec` 与 `sim.go` 主循环尚未接入，导致机械师 S3、维什戴尔 E2/S3、电弧、望、令共 5 位干员全部卡在 `M-X1` 缺口。

本单聚焦于 **M-X1 通用框架底座与 `SkillStops` 闭环**（不包含 5 位具体干员的业务逻辑迁移，那将在下一批基于本底座并行完成），使任何干员都可以标准地通过 `OperatorHandler` 可选接口接入召唤物／装置部署、部署位占用、费用扣除、归属离场清理与主动关技。

## 2. 具体任务范围

1. **协议与规格层（向后兼容，严禁破坏既有 19 键契约）**：
   - `rios-sim/wire.go`：
     - 新增 `EntityDeploySpec`（`Time`, `Owner`, `OwnerCharID`, `Position [2]int`, `Direction string`, `TokenKey string`, `Cost int`, `DeploySlots int` 等合理字段，保持 `omitempty`）；
     - 新增 `SkillStopSpec`（`Time float64`, `Operator string`）；
     - 在 `Spec` 中新增 `EntityDeploys []EntityDeploySpec` (`json:"entity_deploys,omitempty"`) 和 `SkillStops []SkillStopSpec` (`json:"skill_stops,omitempty"`)。
   - `rios-sim/specgo.go`：
     - 在 `specKeysGoOnly` 具名登记新增的 Go-only 顶层键（不动 `specKeysAll`）。
   - `rios-sim/buildspec.go` & `rios-sim/specdeploys.go`：
     - 在 `FullSpec` 与 `BuildSpecFull` 中从 `plan.EntityDeploys` 与 `plan.SkillStops` 组装出 `EntityDeploys` 和 `SkillStops`（将 `Owner` 对应到已规划干员的 `CharID`），无输入时保持空/省略，不破坏既有 spec 键集与 `plan_entity_actions_test.go`。
2. **通用召唤物／装置运行时框架（新建 `rios-sim/entity_framework.go`）**：
   - 在 `rios-sim/operator_handler.go` 定义清晰的可选扩展接口（不破坏既有 `OperatorHandler` 实现）：
     - `EntityDeployer`：`OnEntityDeploy(sim *simRuntime, owner *operator, req EntityDeploySpec) (handled bool, err error)`（或以现有 `sim.go` 风格的回调/上下文结构体传递 `cost`、`onField`、`deployLimit`、`t`、事件记录等，保持 `sim.go` 代码整洁可读）。
     - 若干员没有自定义 `EntityDeployer`，提供**通用召唤物实体（`operator` 上增加 `isSummon bool`, `owner *operator`, `deploySlots int`）** 的默认部署与生命周期管理：
       - **部署位计数**：更新 `onFieldCount(onField)` 为按部署位权重汇总（常规干员默认 `1`，召唤物按 `deploySlots` 计算——如 `0` 表示装置/不占部署位，`1` 或 `2` 表示占 1/2 位；若 `deploySlots` 为 0 且 `!isSummon` 则按 1 计，确保对所有旧用例 100% 向后兼容！）。
       - **费用检查与扣除**：部署时检查当前费用是否足够，不足则记录事件/拒绝（或等待）。
       - **归属干员离场联动**：在干员撤退或阵亡的统一离场路径中，自动清理所有 `o.isSummon && o.owner == exitingOp` 的在场召唤物（释放阻挡、释放部署位、记录事件），并触发其 `OnExit` 钩子。
       - **召唤物可独立参与阻挡、受击、攻击、治疗、撤退**（与常规 `operator` 共用战斗循环，避免另起一套平行循环）。
3. **主循环接线（`rios-sim/sim.go`）**：
   - 在帧序 1（部署阶段，紧随常规干员部署）按时间顺序消费 `spec.EntityDeploys`。
   - 在技能/撤退控制阶段按时间顺序消费 `spec.SkillStops`：找到在场且技能处于激活态的对应干员，立即调用 `deactivate()`（同时走 `SkillDeactivator.OnSkillDeactivate` 钩子），并记录事件。
4. **验证与测试（新建 `rios-sim/entity_framework_test.go`）**：
   - 测试 `PlayPlan` → `BuildSpecFull` → `Spec` 的 `EntityDeploys` & `SkillStops` 透传与序列化兼容；
   - 测试通用召唤物部署：费用扣除、部署位占用与 `DeployLimit` 拦阻、`deploySlots=0` 不占部署位、归属干员未在场时拒部署；
   - 测试归属干员撤退/阵亡时自动清理下属召唤物并释放部署位与敌人阻挡；
   - 测试 `EntityDeployer` handler 自定义拦截回调；
   - 测试 `SkillStops` 在指定时刻提前关闭开启中的技能并触发 `OnSkillDeactivate`。

## 3. 约束与验收口径

- 严禁破坏任何既有测试（特别是 `specgo` 键集核对、`plan_entity_actions_test.go`、既有 17 干员测试）。
- 仅在 `.agents/worktrees/mx1-framework-20261205` 内修改代码，**不要执行 `git commit` 或 `git push`**。
- 测试命令必须携带：
  `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"; $env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`
- 完成时按五字段回报（变更文件、核心设计、测试结果、遗留风险/边界、待主控合入确认）。
