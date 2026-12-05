# Dispatch: 令 (char_2023_ling) 主循环接线与生产闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/ling-mainloop-wiring-20261205` / `.agents/worktrees/ling-mainloop-20261205`
> **目标干员**：令 (`char_2023_ling`)

## 一、任务范围与验收标准
1. **现状核查**：通读 `ling_config.go`、`ling_spec.go`、`ling_token.go`、`ling_combat.go`、`operator_handlers_builtin.go` 中 `lingHandler` 及 `mechanism_gaps.go` 对 `char_2023_ling` 的处理；参考 `wisdel` / `chen3` / `mcnist` 的主循环接线与 `M-X1` 具名拒判范式。
2. **主循环 Runtime 接线**：
   - 在 `operator` 结构体与 `sim.go`（部署初始化、逐帧 `lingHandler.Tick`、普攻/技能激活与结束回调、离场清理、`ModifyATK`/`MaxTarget` 等，严禁与通用 Buff 重复叠攻速/攻击力）接入令主循环可闭合部分（本体攻防与技能增益、S1/S2/S3 核心技能状态机、已有弦惊/召唤物实例在 `lingState` 中的状态推进、离场回技力/叠攻与 `Verdict.DamageDealt` 记账）。
   - **严格遵守零近似铁律**：对于依赖通用召唤物落位框架（`M-X1`，例如弦惊独立部署选位、合体落位与独立阻挡/承伤实体）且当前 `PlayPlan` / 主循环无法真实落位建模的子机制，必须在 `lingHandler.RemainingGaps` / `lingRemainingGapsFromSpec` 中以具名 `mechanisms.Gap` 精确拒判（例如 `ling.token.deploy` / `ling.skill*.token_deploy`），绝不静默近似。
3. **专属缺口门禁核定**：
   - 为 `lingHandler` 挂载 `RemainingGaps` 并实现 `lingRemainingGapsFromSpec`：校验配置解码错误、未知黑板键、以及受 `M-X1` 阻塞的召唤物落位子机制；核对 `ConsumerImplemented` 开关与 `mechanism_gaps.go` 通用层逻辑。
4. **端到端生产回归测试**：
   - 补充 `ling_mechanics_test.go`，覆盖通过 `BuildSpecFull` → `runSim` 的生产集成验证（含本体攻防/技能无重复叠 Buff、已接入状态机推进与 `DamageDealt` 记账，以及受 `M-X1` 阻塞项的具名 `IncompleteError` 断言）。

## 二、约束边界
- 仅在 `.agents/worktrees/ling-mainloop-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main @ 4c22351`，源提交 `90796fc`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/ling-mainloop-20261205` 及分支 `wip/ling-mainloop-wiring-20261205`。
