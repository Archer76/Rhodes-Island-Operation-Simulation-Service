# 派单：M-X1 接入电弧（召唤塔）与望（棋子／跟子／S3）部署闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done（已合入 `main @ 0cdc589`）
> **分支 / Worktree**：`wip/mx1-radian-wang-20261205` / `.agents/worktrees/mx1-radian-wang-20261205`
> **前置基线**：`main @ 71e611e`（已含 M-X1 通用召唤物底座 `entity_framework.go`）

## 1. 背景与目标

`M-X1` 通用召唤物部署框架已合入 `main`。本单基于 `EntityDeployer` / `EntityDeployContext` 将 **电弧（`char_4195_radian`）** 与 **望（`char_2027_wang`）** 的召唤物／装置部署完整接入主循环，并释放对应 `M-X1` 缺口。

## 2. 具体任务范围

### A. 电弧（`char_4195_radian`）三种召唤塔部署闭环
先阅读 `docs/char_4195_radian-mechanics.md`、`rios-sim/radian_spec.go`、`rios-sim/radian_token.go`、`rios-sim/radian_sim_tick.go`、`rios-sim/radian_mechanics_test.go`：
1. 为 `radianHandler` 实现 `EntityDeployer`：
   - 接收 `EntityDeploys` 请求，根据当前装备技能槽（S1 屏障塔 / S2 链式塔 / S3 法术脆弱塔）与库存/同时在场上限、费用扣除（`ctx.SpendCost`）、部署位占用校验（`ctx.CanOccupySlots`，按 `radian_token.go` 规定不占部署位或按规格占用），部署召唤塔并注册进 `owner.radianState`（由既有 `radian_sim_tick.go` 驱动攻击/屏障/脆弱/回收）；
   - 同时通过 `ctx.SpawnSummon` 或归属 `onExit` 确保电弧离场时统一回收全部在场召唤塔；
2. 在 `radian_spec.go` 中释放 `radian.talent1.token_deploy` 与 `radian.skill{1,2,3}.token_deploy`（并在 `mechanism_gaps.go` 精准放行 `char_4195_radian` 已消费的召唤物占位）；
3. 更新 `rios-sim/radian_mechanics_test.go`：将旧的“E0–E2 S1–S3 拒判 `radian.*.token_deploy`”断言升级为“零缺口直通 + 通过 `EntityDeploys` 部署 S1/S2/S3 召唤塔并触发屏障/伤害/脆弱/回收与离场清理”端到端回归测试。

### B. 望（`char_2027_wang`）棋子／跟子与 S3 溢出部署闭环
先阅读 `docs/wang-mechanics.md`、`rios-sim/wang_spec.go`、`rios-sim/wang_inventory.go`、`rios-sim/wang_skill_runtime.go`、`rios-sim/wang_mechanics_test.go`：
1. 为 `wangHandler` 实现 `EntityDeployer`：
   - 接收 `EntityDeploys` 请求，按 `wang_inventory.go` 校验库存/费用/落位合法性并调用 `commitPlacementBatch` 落位棋子与跟子（不占部署位 `deploySlots=0`），同步接入 `owner.wangState`（触发既有 S1 DoT/停顿、S2 `e.wangSlows` 减速、S3 棋子消耗与 AOE 穿抗、离场清理）；
   - 确保 S3 开启/触发时，若存在溢出跟子部署按 `wang_skill_runtime.go` 与裁定 16 统一弹药口径正确落地与消耗；
2. 在 `wang_spec.go` 中释放 `wang.trap.deploy` 与 `wang.skill3.token_deploy`（并在 `mechanism_gaps.go` 精准放行 `char_2027_wang` 已消费的 `trap_placement` / `summon_entity` 占位）；
3. 更新 `rios-sim/wang_mechanics_test.go`：将旧的“拒判 `wang.trap.deploy` / `wang.skill3.token_deploy`”断言升级为“零缺口直通 + 通过 `EntityDeploys` 落位棋子/跟子 + S1/S2/S3 交互与弹药扣减 + 离场清理”端到端回归测试。

## 3. 约束与验收口径

- 严禁放宽 `mechanism_semantics.go` 对未审干员的通用 `summon_entity` / `trap_placement` 拒判。
- 仅在 `.agents/worktrees/mx1-radian-wang-20261205` 内修改代码，**不要执行 `git commit` 或 `git push`**。
- 测试命令必须携带：
  `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"; $env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`
- 完成时按五字段回报（变更文件、核心设计、测试结果、遗留边界、合入建议）。
