# 工单：圣聆初雪生产路径技能机制闭环与未建模位移具名门禁

> 创建日期：2026-12-04 ｜ 最后更新日期：2026-12-04

- **工单编号**：`dispatch/2026-12-04-sbell2-prod-fixes.md`
- **目标**：闭合 `docs/operator-status-ledger.md` 中圣聆初雪（`char_1046_sbell2`）的技能专属机制生产断点（S1 扩散/寒冷、S2 雪层 DoT/离雪寒冷、S3 加速落雪），并将尚依赖未建模位移框架（`M-X2`）的 S1 推力与 S3 诱导位移在 `sbell2RemainingGapsFromSpec` 中按零近似原则具名上报 `Gap`，杜绝空转与静默忽略。
- **修复范围与完成判据**：
  1. **S1 技能结算与推力边界**：核实 `sbell2_runtime.go` / `sbell2_sim_tick.go` / `mech/snow.go` 中 S1 的积雪扩散与寒冷施加，接入实际战斗结算；因推力位移依赖通用位移框架（`M-X2`），核实推力是否已在 `sbell2RemainingGapsFromSpec` 具名上报 `Gap`（若未上报则补齐具名 `Gap`，不做静默近似）。
  2. **S2 雪层 DoT、扩展扩散上限与离雪寒冷**：核实 `mech/snow.go:330-349` 置零未接的 S2 扩散上限与雪格 DoT、以及 `Sbell2Runtime` 中离雪寒冷，按官方 `skill_table.json` / `sbell2_spec.go` 接通实际战斗结算并计入 `Verdict.DamageDealt`；补生产规格回归测试。
  3. **S3 加速落雪与诱导位移边界**：核实 S3 开启期间的加速落雪与 `snow.field` 联动，接入实际加速铺雪结算；因诱导位移涉及位移框架（`M-X2`），在 `sbell2RemainingGapsFromSpec` 中具名上报 `Gap`（不静默空转）。
  4. **验证读数**：在独立 worktree 中设置 `RIOS_DATA="d:\home\DSH\ak-tactic\data\gamedata"` 与 `RIOS_DB="d:\home\DSH\ak-tactic\data"`，定向测试（`TestSbell2.*|TestSnow.*|TestOperatorHandlerRegistry`）全部 PASS、0 FAIL、0 SKIP，且 `go vet ./...` 为 rc=0。
  5. **交付物**：在独立 worktree `.agents/worktrees/sbell2-20261204`（分支 `wip/sbell2-prod-fixes-20261204`）保留干净改动，按五字段回报。
- **停手条件**：
  1. 严禁修改其他干员专属文件及 `docs/operator-status-ledger.md`；
  2. 严禁合入 `main`、严禁 `git push`、严禁删除磁盘既有文件或修改全局配置；
  3. 遇到无法靠现行源码/官方数据确定的游戏机制语义，立即停手。
- **ASK ME FIRST**：
  1. 若 `mech/snow.go` 扩展接口需要改动 `mech.Mechanism` 公共接口签名影响 `huai_shu_li.farmland` 等其他机制插件，先汇报影响面并请示；
  2. 若 S2 雪层 DoT 伤害公式或寒冷持续时间在官方数据中存在未取证歧义，先汇报并请示。
- **验收档**：必复跑（主会话亲自复跑定向与全量 `go test ./...`、`go vet ./...`）。
- **worker 形态**：子代理（`01fbd59b-7f50-4ea4-9ea6-4e44ba2aa3d9`，独立 worktree `.agents/worktrees/sbell2-20261204`，分支 `wip/sbell2-prod-fixes-20261204`）。
- **模型档**：
  - 路由/主会话：Gemini 4 Neon (Medium)
  - 执行子代理：Gemini 4 Hydrogen (`flash`)
- **状态**：收单（分支 commit `5f0da2b`，已无冲突合入 `main` 并清理临时 worktree；主会话复跑 `go vet -C rios-sim ./...` rc=0、全量 `go test -C rios-sim -count=1 ./...` 8 包全绿、`rios-sim` 91.946s）
