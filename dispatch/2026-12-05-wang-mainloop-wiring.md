# Dispatch: 望 (char_2027_wang) 主循环接线、弹药账目统一与生产闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/wang-mainloop-wiring-20261205` / `.agents/worktrees/wang-mainloop-20261205`
> **目标干员**：望 (`char_2027_wang`)

## 一、任务范围与验收标准
1. **现状核查与内部账目分歧裁定**：
   - 通读 `wang_*.go`（重点 `wang_spec.go`、`wang_config.go`、`wang_combat.go`、`wang_inventory.go`、`wang_skill_runtime.go`、`wang_dot_consumer.go`、`wang_effects.go`、`wang_hits.go`）、`operator_handlers_builtin.go` 中 `wangHandler`、`sim.go` 中已预留的 `e.wangSlows` 以及 `mechanism_gaps.go`。
   - **修复内部弹药账目分歧**：核对 `gamedata`（`skill_table` / `character_table`）权威数据，解决台账记录的 `wang_inventory.go`（4 跟子扣 4 弹）与 `wang_skill_runtime.go:88`（首枚跟子免费，4 跟子扣 3 弹）不一致问题，统一口径并同步校验对应单测。
2. **主循环 Runtime 接线**：
   - 在 `operator` 结构体与 `sim.go`（部署初始化、逐帧 `wangHandler.Tick`、普攻/技能激活与结束回调、离场清理、S1 DoT 与 `e.wangSlows` 减速消费、已有棋子/连线/S2/S3 命中结算与 `Verdict.DamageDealt` 记账，严禁重复计杀与重复叠 Buff）接入望主循环可闭合部分。
   - **严格遵守零近似铁律**：对于依赖通用召唤物/装置落位框架（`M-X1`，例如棋子/陷阱在 `PlayPlan` 外的独立部署落位与活体承伤）且当前主循环无法真实落位建模的子机制，必须在 `wangHandler.RemainingGaps` / `wangRemainingGapsFromSpec` 中以具名 `mechanisms.Gap` 精确拒判（如 `wang.trap.deploy` / `skill.summon_entity` / `trait.trap_placement`），绝不静默近似。
3. **专属缺口门禁核定**：
   - 为 `wangHandler` 挂载 `RemainingGaps` 并完善 `wangRemainingGapsFromSpec`：校验配置解码错误、未知黑板键、以及受 `M-X1` 阻塞的棋子/陷阱落位子机制；核对 `ConsumerImplemented` 开关与 `mechanism_gaps.go` 通用层逻辑。
4. **端到端生产回归测试**：
   - 补充 `wang_mechanics_test.go`，覆盖弹药账目统一验证、通过 `BuildSpecFull` → `runSim` 的生产集成验证（含本体攻防、S1 DoT/`e.wangSlows` 减速与 `DamageDealt` 记账、离场清理，以及受 `M-X1` 阻塞项的具名 `IncompleteError` 断言）。

## 二、约束边界
- 仅在 `.agents/worktrees/wang-mainloop-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main`，源提交 `e0505fa`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/wang-mainloop-20261205` 及分支 `wip/wang-mainloop-wiring-20261205`。
