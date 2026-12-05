# Dispatch: 维什戴尔 (char_1035_wisdel) 主循环接线与生产闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/wisdel-mainloop-wiring-20261205` / `.agents/worktrees/wisdel-mainloop-20261205`
> **目标干员**：维什戴尔 (`char_1035_wisdel`)

## 一、任务范围与验收标准
1. **现状核查**：通读 `wisdel_config.go`、`wisdel_spec.go`、`wisdel_combat.go`、`wisdel_ward.go`、`operator_handlers_builtin.go` 中 `wisdelHandler` 及 `mechanism_gaps.go` 对 `char_1035_wisdel` 的处理。
2. **主循环 Runtime 接线**：
   - 在 `operator` 结构体与 `sim.go`（部署初始化、逐帧 `wisdelHandler.Tick`、攻击/余震/爆裂黎明/技能激活与结束回调、弹药消耗、`Verdict.DamageDealt` 记账与击杀统计）接入维什戴尔主循环可闭合部分（余震附着与引爆、T2 迷彩/伪装状态、S1/S2/S3 核心攻击与弹药/攻击间隔/倍率逻辑）。
   - 对于依赖通用召唤物框架（`M-X1`，例如魂灵之影/祖宗独立落位部署与独立攻击体）且当前 `PlayPlan` / 主循环无法真实落位建模的子机制：**严禁静默近似**，必须在 `wisdelHandler.RemainingGaps` / `wisdelRemainingGapsFromSpec` 中以具名 `mechanisms.Gap` 精确拒判（参考 `mcnist.skill3.token_deploy` 模式）；若已有 `wisdel_ward.go` 的伪装/协同逻辑能在主循环准确消费则如实接线，不能准确落位的召唤体部分具名报 Gap。
3. **专属缺口门禁核定**：
   - 为 `wisdelHandler` 挂载 `RemainingGaps`，核对 `ConsumerImplemented` 开关与 `mechanism_gaps.go` 通用层放行条件，保证配置解码错误、未知键、未实现召唤物子机制全部具名上报。
4. **端到端生产回归测试**：
   - 补充通过 `BuildSpecFull` → `runSim` 的生产集成测试，验证已闭合部分（普攻/余震/技能弹药与伤害记账等）及依赖 `M-X1` 召唤物子机制的具名 `IncompleteError` 拒判。

## 二、约束边界
- 仅在 `.agents/worktrees/wisdel-mainloop-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main @ f253472`，源提交 `3457239`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/wisdel-mainloop-20261205` 及分支 `wip/wisdel-mainloop-wiring-20261205`。
