# 工单：提丰与逻各斯生产路径断点修复

> 创建日期：2026-12-03 ｜ 最后更新日期：2026-12-03

- **工单编号**：`dispatch/2026-12-03-typhon-logos-prod-fixes.md`
- **目标**：修复 `docs/operator-status-ledger.md` 中提丰（`char_2012_typhon`）与逻各斯（`char_4133_logos`）在生产 `BuildSpecFull → runSim` 路径上的已知断点，并补齐生产规格回归测试。
- **修复范围与完成判据**：
  1. **提丰 S2 同帧双激活 Bug**：核实并修复首次开技时 `skill.go`（调用 `typhonHandler.OnSkillActivate`）与同帧 `typhon_sim_tick.go` 再次触发 `rt.OnSkillActivate` 导致首次开技直接跳至第 2 次开启（无限持续）的问题；补定向正负回归测试，证明首次开技 `S2ActivationCount == 1` 且到期正常结束、二次开技才进入无限持续。
  2. **提丰 S3 生产弹药扣减**：核实生产 `BuildSpecFull` 下提丰 S3 技能 `Ammo` 字段来源（`skillbind.go` / `typhon_spec.go` / `sim.go`），确保真实生产规格进入主循环后 S3 正常装填与扣减弹药并在打空后收技（或若因未完成子机制需具名处理则按规则先请示）；补端到端测试。
  3. **逻各斯 T1 双重概率抽样**：核实 `operators.go` 通用 `TalentProcProbabilities` / `TalentProcScales` 与逻各斯专属 `OnAttackAfter` 概率链的双重抽样问题，消除重复抽样且不破坏通用概率闸门（`mechanism_gaps.go` 中 `specMechanismGaps` 的校验）及其他干员的概率测试；补回归测试。
  4. **验证读数**：在独立 worktree 中设置 `RIOS_DATA="d:\home\DSH\ak-tactic\data\gamedata"` 与 `RIOS_DB="d:\home\DSH\ak-tactic\data"`，定向测试（提丰 / 逻各斯 / `TestProb*` / `TestOperatorHandlerRegistry`）全 PASS，且 `go vet ./...` 为 rc=0。
  5. **交付物**：在独立 worktree 的专用分支 `wip/typhon-logos-prod-fixes-20261203` 上生成干净 commit，回报工作树路径、分支名、commit sha 与实测读数原文。
- **停手条件**：
  1. 严禁修改冻河（`tocka`）、塔露拉（`oxi`）相关代码及 `docs/operator-status-ledger.md`（由主会话收单时统一更新）；
  2. 严禁合入 `main`、严禁 `git push`、严禁修改全局配置或删除工作区外部文件；
  3. 遇到无法靠现行源码/官方数据确定的游戏机制语义，立即停手。
- **ASK ME FIRST**：
  1. 若修复逻各斯双重抽样或提丰 S3 弹药需要改动公共闸门契约（`specMechanismGaps` 或 `SkillSpec` JSON 字段定义）且影响既有测试基线，先停下汇报并请示；
  2. 若发现台账记录与现行源码不符（某项实际已修复或另有更深根因），先汇报事实再决定改动范围。
- **验收档**：必复跑（主会话在合并前亲自复跑定向与全量 `go test ./...`、`go vet ./...`）。
- **worker 形态**：子代理（`2cd5a9b0-6a84-4aeb-aa4d-eb507106c1d1`，独立 worktree `.agents/worktrees/typhon-logos-20261203`，分支 `wip/typhon-logos-prod-fixes-20261203`）。
- **模型档**：
  - 路由/主会话：Gemini 4 Neon (Medium)
  - 执行子代理：Gemini 4 Hydrogen (`flash`)
- **状态**：收单（分支 commit `f4f8c34`，已无冲突合并入 `main`；主会话复跑 `go vet -C rios-sim ./...` rc=0、全量 `go test -C rios-sim -count=1 ./...` 8 包全绿、`rios-sim` 69.953s）
