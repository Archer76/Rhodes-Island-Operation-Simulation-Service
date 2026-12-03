# 工单：冻河与塔露拉生产路径断点修复

> 创建日期：2026-12-03 ｜ 最后更新日期：2026-12-03

- **工单编号**：`dispatch/2026-12-03-tocka-oxi-prod-fixes.md`
- **目标**：修复 `docs/operator-status-ledger.md` 中冻河（`char_4244_tocka`）与塔露拉（`char_4247_oxi`）在生产 `BuildSpecFull → runSim` 路径上的已知断点，并补齐生产规格回归测试。
- **修复范围与完成判据**：
  1. **冻河 S2 托管开技绕过 `activate()`**：核实 `tocka_sim_tick.go` 中 `S2AutoTrigger` 直接写 `ally.skillActive = true; ally.sp = 0` 的问题，改为走统一 `activate()` 链路以正确初始化持续时间、弹药与专属开技钩子；补回归测试验证托管开技后持续时间/弹药/收技正常。
  2. **冻河 T2 印痕溅射距离口径**：将 `operator_handlers_builtin.go` 中冻河 T2 溅射的 `math.Hypot` 替换为 `num.Hypot`，对齐引擎正确舍入几何口径。
  3. **冻河 S3 攻速双重缩短**：核实生产规格下冻河 S3 的通用 `Active` 与 `tockaHandler` 是否存在攻速双重缩短间隔；若存在则修复并补生产规格数值断言，若已不存在则给出源码证据。
  4. **塔露拉 S3 重复加攻 & S2 `Charges` 回充**：核实生产规格下塔露拉 S3 通用 `Profile.ATK` 与 `oxiHandler` 是否存在重复加攻，以及 S2 `Charges` 的初始化/扣减/回充与 SP 同步逻辑；修复确凿断点并补生产规格回归测试。
  5. **验证读数**：在独立 worktree 中设置 `RIOS_DATA="d:\home\DSH\ak-tactic\data\gamedata"` 与 `RIOS_DB="d:\home\DSH\ak-tactic\data"`，定向测试（冻河 / 塔露拉 / `TestOperatorHandlerRegistry`）全 PASS，且 `go vet ./...` 为 rc=0。
  6. **交付物**：在独立 worktree 的专用分支 `wip/tocka-oxi-prod-fixes-20261203` 上生成干净 commit，回报工作树路径、分支名、commit sha 与实测读数原文。
- **停手条件**：
  1. 严禁修改提丰（`typhon`）、逻各斯（`logos`）相关代码及 `docs/operator-status-ledger.md`（由主会话收单时统一更新）；
  2. 严禁合入 `main`、严禁 `git push`、严禁修改全局配置或删除工作区外部文件；
  3. 遇到无法靠现行源码/官方数据确定的游戏机制语义，立即停手。
- **ASK ME FIRST**：
  1. 若塔露拉 S2 充能回充或冻河 S2 托管开技与游戏原版规则存在未取证歧义，先汇报并请示，不做猜测或近似；
  2. 若修复需要改动公共 `activate()` 签名影响大量调用点，先评估影响面并回报确认。
- **验收档**：必复跑（主会话在合并前亲自复跑定向与全量 `go test ./...`、`go vet ./...`）。
- **worker 形态**：子代理（`dd636272-96a6-462c-a315-2c223626a3c0`，独立 worktree `.agents/worktrees/tocka-oxi-20261203`，分支 `wip/tocka-oxi-prod-fixes-20261203`）。
- **模型档**：
  - 路由/主会话：Gemini 4 Neon (Medium)
  - 执行子代理：Gemini 4 Hydrogen (`flash`)
- **状态**：收单（分支 commit `413afc3`，已无冲突合并入 `main`；主会话复跑 `go vet -C rios-sim ./...` rc=0、全量 `go test -C rios-sim -count=1 ./...` 8 包全绿、`rios-sim` 69.953s）
