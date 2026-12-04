# 工单：阿斯卡纶与国度生产路径断点修复

> 创建日期：2026-12-04 ｜ 最后更新日期：2026-12-04

- **工单编号**：`dispatch/2026-12-04-ascln-dminon-prod-fixes.md`
- **目标**：修复 `docs/operator-status-ledger.md` 中阿斯卡纶（`char_4132_ascln`）与国度（`char_4246_dminon`）在生产 `BuildSpecFull → runSim` 路径上的已知断点，并补齐生产规格回归测试。
- **修复范围与完成判据**：
  1. **阿斯卡纶（`char_4132_ascln`）**：
     - **部署读盘解耦**：核实部署时（`operator_handlers_builtin.go` / `sim.go`）直接调 `LoadStage` 读盘计算四邻高台数的问题，改为在构建规格阶段（`BuildSource` / `AsclnSource`）或从已有 `Spec` 地形数据获取，禁止运行期 `OnDeploy` 读盘；
     - **T2 四邻高台额外攻速生效**：核实 `ascln_sim_tick.go` 算出 T2 额外攻速后丢弃的问题，接入 `operator.interval()` / `asclnHandler.ModifyInterval`（或攻速链路）使其在主循环实际生效；
     - **S2 尸爆 `SpreadMarksOnDeath` 接线**：核实 `SpreadMarksOnDeath` 在生产主循环零调用的问题，在敌人死亡结算链路中正确触发；
     - **S1 充能/追袭 `cnt` 与 S3 嘲讽 / `-1.5s` 攻击间隔**：核实官方数据与现有实现，确定无歧义部分直接接入消费，若涉及未建模通用子机制（如嘲讽值选靶等）则在 `asclnRemainingGapsFromSpec` 具名上报 `Gap` 或汇报请示；
     - 补齐生产规格端到端回归测试。
  2. **国度（`char_4246_dminon`）**：
     - **离场清理 `dminonAspdDown`**：核实国度撤退/倒下清理地块时未清幸存敌人身上的 `dminonAspdDown` 的问题，确保离场后幸存敌人的攻速减益正确清除；
     - **S1/S2/S3 攻速双重消费**：核实生产 `BuildSpecFull` 路径下通用 `Profile.Interval`（`Active.Interval`）与 `dminonHandler.ModifyInterval`（`operator_handlers_builtin.go` / `skill.go`）是否存在攻速双重消费；若存在则限定仅 `o.spec.Active == nil` 兜底补偿（与冻河 S3 同口径），并补生产规格数值断言与回归测试。
  3. **验证读数**：在独立 worktree 中设置 `RIOS_DATA="d:\home\DSH\ak-tactic\data\gamedata"` 与 `RIOS_DB="d:\home\DSH\ak-tactic\data"`，定向测试（`TestAscln.*|TestDminon.*|TestOperatorHandlerRegistry`）全部 PASS、0 FAIL、0 SKIP，且 `go vet ./...` 为 rc=0。
  4. **交付物**：在独立 worktree `.agents/worktrees/ascln-dminon-20261204`（分支 `wip/ascln-dminon-prod-fixes-20261204`）保留干净改动，按五字段回报。
- **停手条件**：
  1. 严禁修改机械师（`mcnist`）、黍（`shu`）、圣聆初雪（`sbell2`）相关文件及 `docs/operator-status-ledger.md`；
  2. 严禁合入 `main`、严禁 `git push`、严禁删除磁盘既有文件或修改全局配置；
  3. 遇到无法靠现行源码/官方数据确定的游戏机制语义，立即停手。
- **ASK ME FIRST**：
  1. 若阿斯卡纶 S3 嘲讽或 S1 充能涉及未建模公共机制且需修改公共接口，先停下汇报并请示；
  2. 若移除运行期 `LoadStage` 需修改 `Spec` / `OperatorSpec` 序列化键集且影响 `fullSpecMissingKeys` 基线，先确认影响面再动。
- **验收档**：必复跑（主会话亲自复跑定向与全量 `go test ./...`、`go vet ./...`）。
- **worker 形态**：子代理（`9c8c9d3b-8745-4cb4-a680-2f00c96b7f60`，独立 worktree `.agents/worktrees/ascln-dminon-20261204`，分支 `wip/ascln-dminon-prod-fixes-20261204`）。
- **模型档**：
  - 路由/主会话：Gemini 4 Neon (Medium)
  - 执行子代理：Gemini 4 Hydrogen (`flash`)
- **状态**：收单（分支 commit `2dc8bac`，已合入 `main` 并清理临时 worktree；主会话复跑 `go vet -C rios-sim ./...` rc=0、全量 `go test -C rios-sim -count=1 ./...` 8 包全绿、`rios-sim` 96.663s）
