# Dispatch: 丰川祥子 / 隐德来希生产 Source 装配与主循环缺陷闭环

> **创建日期**：2026-12-05 ｜ **最后更新日期**：2026-12-05
> **状态**：done
> **分支 / Worktree**：`wip/sakiko-etlchi-prod-wiring-20261205` / `.agents/worktrees/sakiko-etlchi-20261205`
> **目标干员**：丰川祥子 (`char_4182_oblvns`)、隐德来希 (`char_4010_etlchi`)

## 一、任务范围与验收标准

### 1. 丰川祥子 (`char_4182_oblvns`)
1. **生产 `SakikoSource` 装配**：在 `sakikoHandler.BuildSource`（`operator_handlers_builtin.go`）与 `sakiko_spec.go` 中实现基于真实 `OperatorStats` / `gamedata`（`character_table`、`battle_equip_table`、`skill_table`）的 `buildSakikoSourceSpec`，按精英化/等级/潜能/模组等级动态装配 `SakikoSourceSpec`（含 `ConsumerImplemented: true`），不再依赖单测手填 `defaultSakikoSource()`。
2. **主循环音符缺陷修复**：
   - 修复追踪态按 `t - born >= 0.2s` 直接定时命中的问题，接入 `sakiko_note_turn.go` 转向碰撞核（保留既有单测与生命周期契约）。
   - 修复有目标 `launch` 与无目标 `launchSine` 混合时 `sakikoNoteBindings` 切片下标错位隐患。
3. **三技能与未实现子机制具名 Gap 核定**：核查 `mechanism_gaps.go` 中祥子门禁逻辑；凡 S1–S3 技能专属效果、模组或天赋中尚未在主循环实现的子机制，必须在 `sakikoHandler.RemainingGaps` / `mechanism_gaps.go` 中具名上报 `mechanisms.Gap`（绝不静默近似）；而仅靠普攻/音符/已有模组天赋即可跑通的配置应可通过生产 `BuildSpecFull` 放行。
4. **端到端生产回归测试**：补充通过 `BuildSpecFull` 路径（不手填 `SakikoSource`）驱动 `runSim` 的回归测试，验证音符转向命中、混合发射索引一致、以及未实现技能具名拒判。

### 2. 隐德来希 (`char_4010_etlchi`)
1. **生产 `EntelechiaSource` 装配**：在 `entelechiaHandler.BuildSource` 与 `entelechia_spec.go` 中实现基于真实 `OperatorStats` / `gamedata` 的 `buildEntelechiaSourceSpec`（按精英化/潜能/模组动态读取偷取血量/上限/DoT/自愈/减伤参数，`ConsumerImplemented: true`）。
2. **主循环缺陷修复**：
   - 修复 `sim.go` 调用 `consumeEntelechiaSelfRecovery` 时硬传 `hasEffect=true` 的问题：改为检查场上是否存在存活且带有隐德来希萃血（DoT/偷取）效果的目标。
   - 修复普攻前先执行 `beforeDamage` 偷取上限早于 `enemy.take` 无敌判定的顺序问题（无敌敌人不得被偷取 HP 上限）。
3. **收割者特性与模组/技能门禁核定**：核查 `mechanism_gaps.go` 中隐德来希的 `trait.reaper.group_attack`、`recovery_lifecycle` 及技能/模组缺口；若收割者群攻（`MaxTarget: 99`）与普攻回血/1s 脉冲自愈已在主循环完整消费，则对已实现项放行，对尚未实现的 S1–S3 专属效果或特殊子机制保持具名 `mechanisms.Gap` 拒判（绝不静默放行未实现技能）。
4. **端到端生产回归测试**：补充通过 `BuildSpecFull` 驱动 `runSim` 的回归测试，覆盖无存活萃血目标时不触发自愈、无敌敌人不被偷取上限、以及生产常规配置跑通与未实现技能具名拒判。

## 二、约束边界
- 仅在 `.agents/worktrees/sakiko-etlchi-20261205` 内修改，严禁碰主工作区或其他干员文件。
- 严禁静默近似未实现机制；缺失项一律具名报 `mechanisms.Gap`。
- 不要执行 `git commit` / `git push`（由主会话统一验收、提交、合并并清理 worktree）。
- 验证命令必须设置 `$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"` 与 `$env:RIOS_DB = "d:\home\DSH\ak-tactic\data"`，且不得对测试命令使用截断管道。

## 三、交付回执
- 状态：done（已合入 `main @ e428bb1`）
- 全量验收：`go vet -C rios-sim ./...` 与 `go test -C rios-sim -count=1 ./...` 均 exit 0（全 9 个测试包 PASS）。
- 临时工作树：已清理 `.agents/worktrees/sakiko-etlchi-20261205` 及分支 `wip/sakiko-etlchi-prod-wiring-20261205`。
