# 派单：M-X1 接入机械师（S3）与维什戴尔（E2/S3）召唤物部署闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done（已合入 `main @ 4354eda`）
> **分支 / Worktree**：`wip/mx1-mcnist-wisdel-20261205` / `.agents/worktrees/mx1-mcnist-wisdel-20261205`
> **前置基线**：`main @ 71e611e`（已含 M-X1 通用召唤物底座 `entity_framework.go`）

## 1. 背景与目标

`M-X1` 通用召唤物部署框架（`EntityDeployer`、`EntityDeployContext`、`SpawnSummon`、`EntityDeploys`、`SkillStops`）已合入 `main`。本单基于该框架将 **机械师（`char_4230_mcnist`）S3** 与 **维什戴尔（`char_1035_wisdel`）E2/S3** 的召唤物部署完整接入主循环，并释放对应 `M-X1` 缺口。

## 2. 具体任务范围

### A. 机械师（`char_4230_mcnist`）S3 活体召唤物
先阅读 `docs/char_4230_mcnist-mechanics.md`、`rios-sim/mcnist_spec.go`、`rios-sim/mcnist_mechanics_test.go` 及 `operator_handlers_builtin.go` 中 `mcnistHandler`：
1. 为 `mcnistHandler` 实现 `EntityDeployer`（支持 `EntityDeploys` 手动部署活体召唤物），以及在 S3 开启或按规格自动召唤护盾/冲锋召唤物（`token_10063_mcnist_shield`）：
   - 通过 `EntityDeployContext.SpawnSummon`（或运行时挂入 `ops`/`onField`）生成活体召唤物，支持正确的血量/阻挡/不占部署位（`deploySlots=0`）/存在时间/归属离场清理与原有 S3 冲锋物伤与护盾结算联动；
   - 在 `mcnist_spec.go` 中释放 `mcnist.skill3.token_deploy` 缺口（并在 `mechanism_gaps.go` 对 `char_4230_mcnist` 精准放行已消费的召唤物占位，严禁放宽其他未审干员）；
   - 更新 `rios-sim/mcnist_mechanics_test.go`：将旧的“S3 拒判 `mcnist.skill3.token_deploy`”用例更新为“S3 零缺口直通 + 活体召唤物生成/阻挡/离场清理”端到端回归测试。

### B. 维什戴尔（`char_1035_wisdel`）E2 天赋二 & S3 魂灵之影（`token_10035_wisdel_ward`）
先阅读 `docs/wisdel-mechanics.md`、`rios-sim/wisdel_spec.go`、`rios-sim/wisdel_sim_tick.go`、`rios-sim/wisdel_mechanics_test.go` 及 `operator_handlers_builtin.go` 中 `wisdelHandler`：
1. 为 `wisdelHandler` 实现 `EntityDeployer`（支持 `EntityDeploys` 在合法格部署魂灵之影 `token_10035_wisdel_ward`，同时尊重库存/数量上限与迷彩联动）；
2. 在维什戴尔 S3 开启时，按 `wisdel` 规格（`S3MaxCount`）自动在合法高台格/自身附近格生成至多 2 个魂灵之影（与既有 `wisdel_sim_tick.go` 的 Ward 状态、迷彩保护、攻击协同及归属离场清理闭环，且与 `SpawnSummon` 统一，不占部署位 `deploySlots=0`）；
3. 在 `wisdel_spec.go` 中释放 `wisdel.talent2.token_deploy` 与 `wisdel.skill3.token_deploy`（并在 `mechanism_gaps.go` 精准放行 `char_1035_wisdel` 已消费的召唤物/迷彩语义占位）；
4. 更新 `rios-sim/wisdel_mechanics_test.go`：将旧的“E2/S3 拒判 `wisdel.*.token_deploy`”用例更新为“E2 手动部署魂灵之影 + S3 自动召唤魂灵之影 + 迷彩/协同/离场清理”端到端回归测试。

## 3. 约束与验收口径

- 严禁放宽 `mechanism_semantics.go` 对未审干员的通用 `summon_entity` / `camouflage` 拒判。
- 仅在 `.agents/worktrees/mx1-mcnist-wisdel-20261205` 内修改代码，**不要执行 `git commit` 或 `git push`**。
- 测试命令必须携带：
  `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"; $env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`
- 完成时按五字段回报（变更文件、核心设计、测试结果、遗留边界、合入建议）。
