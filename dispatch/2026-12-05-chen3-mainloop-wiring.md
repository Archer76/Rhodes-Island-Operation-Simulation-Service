# Dispatch: 赤刃明霄陈 (char_1050_chen3) 主循环接线与生产闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/chen3-mainloop-wiring-20261205` / `.agents/worktrees/chen3-mainloop-20261205`
> **目标干员**：赤刃明霄陈 (`char_1050_chen3`)

## 一、任务范围与验收标准
1. **现状核查**：通读 `chen3_config.go`、`chen3_spec.go`、`chen3_combat.go`、`chen3_qi.go`、`operator_handlers_builtin.go` 中 `chen3Handler` 及 `mechanism_gaps.go` 对 `char_1050_chen3` 的处理。
2. **主循环 Runtime 接线**：
   - 在 `operator` 结构体与 `sim.go`（部署初始化、逐帧 `chen3Handler.Tick`、攻防/技能激活与结束回调、`MaxTarget` / `TargetRange` 等）完整接入赤刃明霄陈的离线状态机（T1/T2 计时与倍率、S1/S2 技能状态、S3 剑气移动/右转/命中结算与 `Verdict.DamageDealt` 记账，确保不重复计杀、不重复叠 Buff）。
   - 将 `Chen3Source.ConsumerImplemented` 在生产构建链路中设为 `true`（仅当主循环真实消费对应状态时）。
3. **专属缺口门禁核定**：
   - 审查 `chen3RemainingGapsFromSpec`，确保它不再恒返回空切片而掩盖未实现子机制：校验配置解码错误、未知黑板键，并将任何未在主循环实现的子机制（如位移、特殊无敌/阻挡规则、未建模模组效果等）具名上报 `mechanisms.Gap`；同时避免通用层对已实现技能键的误拒判。
4. **端到端生产回归测试**：
   - 补充通过 `BuildSpecFull` → `runSim` 的生产集成测试，覆盖 T2 计时/伤害、S1/S2 技能循环、S3 剑气移动右转命中与 `DamageDealt` 记账，以及（如有）未实现子机制的具名 `IncompleteError` 断言。

## 二、约束边界
- 仅在 `.agents/worktrees/chen3-mainloop-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main @ edd82c7`，源提交 `736d9f6`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/chen3-mainloop-20261205` 及分支 `wip/chen3-mainloop-wiring-20261205`。
