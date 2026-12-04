# 工单：机械师与黍生产路径断点修复

> 创建日期：2026-12-04 ｜ 最后更新日期：2026-12-04

- **工单编号**：`dispatch/2026-12-04-mcnist-shu-prod-fixes.md`
- **目标**：修复 `docs/operator-status-ledger.md` 中机械师（`char_4230_mcnist`）与黍（`char_2025_shu`）在生产 `BuildSpecFull → runSim` 路径上的已知断点，并补齐生产规格回归测试。
- **修复范围与完成判据**：
  1. **机械师（`char_4230_mcnist`）**：
     - **S2 破盾爆破与 S3 冲锋伤害结算**：核实 `mcnist_runtime.go` / `mcnist_sim_tick.go` 中破盾爆破与冲锋直接调 `e.take(dmg)` 未走法抗/防御结算的问题，按官方技能伤害类型走正确的物理/法术抗性结算并计入 `Verdict.DamageDealt`；
     - **S1 扣弹口径**：核实 S1 五连射按每次命中落点扣弹还是按五连射轮次扣弹的问题，按官方口径修复并补回归测试；
     - **生产召唤物部署入口**：核实 `DeployToken` 在生产环境中缺失的问题——若可在现有 `mcnist` 运行态中明确触发召唤物部署（或通过 `mcnistRemainingGapsFromSpec` 对尚未接入通用召唤物部署调度的 S3 活体召唤依赖具名上报 `Gap`，避免生产静默空转），请先核对官方机制与现有 `mcnist_spec.go` 并在边界内闭合或具名拦截。
  2. **黍（`char_2025_shu`）**：
     - **S1 `shuSkillCells` 朝向旋转与禁疗过滤**：核实 S1 范围格只平移未按部署朝向旋转的问题，以及治疗目标未预滤禁疗目标（如隐德来希/收割者等 `FriendlyHealRestriction`）的问题并修复；
     - **S2/S3 `targetRange()` 扩域分支**：核实 `shuHandler.TargetRange` 是否缺失 S2/S3 技能范围扩域（退回基础范围），在 `BuildSource` 预计算绝对格或在 `TargetRange` 中按朝向/规格正确返回；
     - **S2 庇护天赋倍率与攻速口径**：核实 S2 庇护未乘技能天赋倍率及攻速在 `shuHandler` / `skill.go` 按乘算折算的问题，按游戏公式修复并补生产规格回归测试。
  3. **验证读数**：在独立 worktree 中设置 `RIOS_DATA="d:\home\DSH\ak-tactic\data\gamedata"` 与 `RIOS_DB="d:\home\DSH\ak-tactic\data"`，定向测试（`TestMcnist.*|TestShu.*|TestOperatorHandlerRegistry`）全部 PASS、0 FAIL、0 SKIP，且 `go vet ./...` 为 rc=0。
  4. **交付物**：在独立 worktree `.agents/worktrees/mcnist-shu-20261204`（分支 `wip/mcnist-shu-prod-fixes-20261204`）保留干净改动，按五字段回报。
- **停手条件**：
  1. 严禁修改阿斯卡纶（`ascln`）、国度（`dminon`）、圣聆初雪（`sbell2`）相关文件及 `docs/operator-status-ledger.md`；
  2. 严禁合入 `main`、严禁 `git push`、严禁删除磁盘既有文件或修改全局配置；
  3. 遇到无法靠现行源码/官方数据确定的游戏机制语义，立即停手。
- **ASK ME FIRST**：
  1. 若机械师召唤物在生产环境的部署时机/选格需要引入新的玩家计划字段或通用召唤物框架（`M-X1`），先停下汇报并请示（或具名上报 `Gap`）；
  2. 若黍 S1/S2/S3 改动影响已有怀黍离全关回归测试结果，立即汇报差异。
- **验收档**：必复跑（主会话亲自复跑定向与全量 `go test ./...`、`go vet ./...`）。
- **worker 形态**：子代理（`148f3e97-9269-4d4f-9a23-5c5b14ca8d48`，独立 worktree `.agents/worktrees/mcnist-shu-20261204`，分支 `wip/mcnist-shu-prod-fixes-20261204`）。
- **模型档**：
  - 路由/主会话：Gemini 4 Neon (Medium)
  - 执行子代理：Gemini 4 Hydrogen (`flash`)
- **状态**：收单（分支 commit `f2b9374`，合并提交 `d86ac98`，已清理临时 worktree；主会话复跑 `go vet -C rios-sim ./...` rc=0、全量 `go test -C rios-sim -count=1 ./...` 8 包全绿、`rios-sim` 96.663s）
