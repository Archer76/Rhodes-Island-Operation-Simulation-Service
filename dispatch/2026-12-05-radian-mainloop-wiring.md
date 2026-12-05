# Dispatch: 电弧 (char_4195_radian) 主循环接线与生产闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/radian-mainloop-wiring-20261205` / `.agents/worktrees/radian-mainloop-20261205`
> **目标干员**：电弧 (`char_4195_radian`)

## 一、任务范围与验收标准
1. **现状核查**：通读 `radian_config.go`、`radian_spec.go`、`radian_token.go`、`radian_combat.go`、`radian_sim_tick.go`、`operator_handlers_builtin.go` 中 `radianHandler` 及 `mechanism_gaps.go` 对 `char_4195_radian` 的处理；参考 `wisdel` / `chen3` / `mcnist` 的主循环接线与 `M-X1` 具名拒判范式。
2. **主循环 Runtime 接线**：
   - 在 `operator` 结构体与 `sim.go`（部署初始化、逐帧 `radianHandler.Tick` 调用 `radian_sim_tick.go`、技能激活与结束回调、离场清理、攻防与屏障结算等，严禁重复叠攻速/攻击力）接入电弧主循环可闭合部分（本体攻防、S1 屏障与充能/技能状态、已有召唤塔实例推进与 `Verdict.DamageDealt` 记账）。
   - **严格遵守零近似铁律**：对于依赖通用召唤物落位框架（`M-X1`，例如三种召唤塔独立部署落位与独立受击/阻挡实体）且当前 `PlayPlan` / 主循环无法真实落位建模的子机制，必须在 `radianHandler.RemainingGaps` / `radianRemainingGapsFromSpec` 中以具名 `mechanisms.Gap` 精确拒判，绝不静默近似。
3. **专属缺口门禁核定**：
   - 为 `radianHandler` 挂载 `RemainingGaps` 并实现 `radianRemainingGapsFromSpec`：校验配置解码错误、未知黑板键、以及受 `M-X1` 阻塞的召唤塔落位子机制；核对 `ConsumerImplemented` 开关与 `mechanism_gaps.go` 通用层逻辑。
4. **端到端生产回归测试**：
   - 补充 `radian_mechanics_test.go`，覆盖通过 `BuildSpecFull` → `runSim` 的生产集成验证（含本体攻防/S1 屏障/已有塔推进与 `DamageDealt` 记账、离场清理，以及受 `M-X1` 阻塞项的具名 `IncompleteError` 断言）。

## 二、约束边界
- 仅在 `.agents/worktrees/radian-mainloop-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main @ f001f50`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/radian-mainloop-20261205` 及分支 `wip/radian-mainloop-wiring-20261205`。
