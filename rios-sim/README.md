# rios-sim

`rios-sim` 是 R.I.O.S. 的 Go 核心模块，包含 30Hz 确定性战斗模拟引擎、关卡感知求解器、跨界面纯领域层（`app/`）、终端交互界面（`cmd/rios-tui`）以及 Wails v2 + React/TypeScript 桌面客户端（`cmd/rios-gui`）。

Python 侧（`ak_tactic/`）负责上游数据抓取、本地数据库构建、森空岛扫码与名册桥接及工程审计脚本；战斗推演与方案求解的现行生产真值统一归属本模块。

---

## 目录结构

```text
rios-sim/
├─ *.go                  # 根包（package main）：JSON 行协议服务、规格装配、30Hz 主循环、
│                        # 干员处理器注册表、弹道/位移/召唤物/元素/异常状态内核、求解器
├─ app/                  # 跨端共享纯领域层（严禁引入 UI/TUI/Wails 依赖，由 boundary_test.go 守卫）
│  ├─ workspace/         # 工作目录与导出路径管理
│  ├─ runtimeenv/        # 路径解析、组件发现与 Windows 子进程无窗封装
│  ├─ bootstrap/         # 环境预检、首启数据引导与版本更新检查
│  ├─ catalog/           # 章节、环境与关卡目录浏览服务
│  ├─ account/           # 账号、森空岛登录桥接与名册读取
│  └─ solver/            # 异步求解调度、进度流转与 MAA 导出编排
├─ cmd/
│  ├─ rios-gui/          # Wails v2 桌面端薄壳绑定与 React/TS/Tailwind 前端（frontend/）
│  └─ rios-tui/          # Bubbletea 14 屏终端向导、-preflight 与 -selftest 入口
├─ core/                 # 跨包纯数据类型（打法、名册、技能练度、已实现干员清单）
├─ data/                 # 只读 SQLite（modernc.org/sqlite）章节与关卡查询层
├─ maa/                  # MAA Copilot JSON 生成与保真校验
├─ mech/                 # 关卡与活动机制插件注册表（田地、积雪、活动专属插件等）
├─ mechanisms/           # 机制缺口占位（Gap）与 IncompleteError 拒判定义
├─ num/                  # 确定性数值运算（如正确舍入的 Hypot）
├─ progress/             # 求解器实时进度事件模型
└─ timing/               # 30Hz 帧时钟与截止时间判定
```

> 根包（`rios-sim` 引擎二进制）不链接 SQLite；章节与干员库查询由 `data/` 子包承担，供 `app/` 与终端/桌面端使用。

---

## 核心设计契约

### 1. 零近似与确定性

- **缺口具名拒判**：在规格构造（`BuildSpecFull`）与仿真入口（`runSimContext`）执行统一的机制完整性检查（`specMechanismGaps`）。遇到未识别黑板键或未完成消费者时生成 `mechanism_placeholders` 并返回 `*mechanisms.IncompleteError`，绝不以残缺结算结果充当胜负判决。
- **确定性概率事件**：概率触发（如闪避、暴击、额外治疗）一律使用由 `Spec.RNGSeed` 驱动的 splitmix64 确定性伪随机流（`prob_rng.go`），禁止使用期望值乘法近似。
- **可插拔机制架构**：
  - 专属干员机制通过 `operator_handler.go` / `operator_handlers_builtin.go` 统一注册生命周期钩子；
  - 关卡与活动机制通过 `mech/` 工厂注册表按规格按需装载，与主循环读写隔离。

### 2. 求解边界与模拟能力

- **搜索策略**：自动求解（`solve`）结合关卡感知干员匹配（`squad_matcher.go`）、几何候选剪枝、多核流式 Beam 搜索、LNS 局部修复与重路由。求解器默认每名干员只生成一次部署动作，落地时刻采用运行期真实费用保序等待（`wait_for_cost=true`）。
- **并发早停**：多核求解采用「首个观察到合格三星即早停」策略，达到 `min_ops` 后协作取消剩余任务并排空回收全部 worker，不返回半成品判决。
- **外部计划复核**：模拟器本体支持执行外部计划中的显式部署时刻、手动开技、主动撤退与击倒冷却后再部署，并严格按实际在场状态、部署位上限、冷却与费用执行或具名拒收。

### 3. MAA Copilot 导出边界

- 导出层（`rios-sim/maa`）仅接收可无损表达为纯顺序自动部署的方案；包含显式定时部署、手动开技或撤退时序时具名拒绝。
- 模组要求按「部署显式覆写 → 显式空串取消继承 → 名册默认值」顺序解析；未知模组 ID、缺失数据表或未映射模组类型均具名拒绝，避免静默忽略。

---

## 数据路径与环境变量

引擎与客户端严格区分两个环境变量，不可混用：

| 环境变量 | 含义 | 默认值（未设置时） |
| --- | --- | --- |
| `RIOS_DATA` | 游戏本体 `gamedata` 根目录 | 相对当前工作目录的 `data/gamedata` |
| `RIOS_DB` | 干员库 `akdb.sqlite` 文件路径 | 由 `app/runtimeenv` 按工作目录或发布目录推导 |
| `RIOS_SIM_BIN` | Python 客户端（`ak_tactic.simgo.client.Simgo`）调用的 `rios-sim` 路径 | 无自动回退；未设置且未显式传参时具名报错 |

此外，关卡加载器（`stage_pack_loader.go`）支持自动发现数据目录下的 `stages_*.sqlite` 活动关卡数据包。在独立 Git Worktree 中运行测试时，请直接将 `RIOS_DATA` 与 `RIOS_DB` 指向主仓库的只读 `data/` 目录，切勿创建目录联接。

---

## JSON 行协议

`rios-sim` 可执行文件通过标准输入/输出提供单行 JSON 协议（当前 `protocolVersion = 1`），请求与响应按行一一对应并通过 `id` 关联：

```json
{"id":1,"cmd":"ping"}
```

- **标准输出（`stdout`）**：每条请求对应一行最终 JSON 响应，包含 `ok` 布尔值与具名 `error` / `status` / `placeholders` 字段。
- **标准错误（`stderr`）**：在 `solve` 运行期间输出流式 `solve_progress` JSON 行，用于驱动 GUI/TUI 实时进度刷新。
- **主要命令组**：
  - 协议与环境：`ping`、`load`、`stageenv`、`cells`、`spawns`、`unsupported`、`mechspec`
  - 干员与规格：`enemies`、`opstats`、`range`、`skill`、`maxhp`、`interval`、`panel`、`loadout`、`operators`、`buildspec`、`classify`
  - 路线与候选：`path`、`legs`、`routeplans`、`arrivals`、`spots`、`candidates`
  - 推演与求解：`sim`、`match_squad`、`solve`

Python 驱动端 `ak_tactic.simgo.client.Simgo` 要求显式传入二进制路径或配置 `RIOS_SIM_BIN`，不静默回退至旧二进制或 Python 旧模拟器；超时或协议损坏时立即关闭并回收子进程，避免迟到响应污染后续请求。

---

## 构建与验证

### 1. 构建二进制

在 `rios-sim/` 目录下执行：

```powershell
# 战斗引擎与终端界面
go build -o rios-sim.exe .
go build -o rios-tui.exe ./cmd/rios-tui
```

构建 Wails 桌面端：

```powershell
# 1) 前端类型检查与生产构建
cd cmd/rios-gui/frontend
npx tsc --noEmit
npm run build

# 2) 构建 Wails 桌面二进制
cd ..
wails build
```

### 2. 运行测试与审计

```powershell
$env:RIOS_DATA = "<repo>/data/gamedata"
$env:RIOS_DB   = "<repo>/data/akdb.sqlite"

# 静态检查与全量单元测试（包含 app/ 架构边界测试）
go vet ./...
go test -count=1 ./...
go test -count=1 ./app/... ./cmd/rios-gui/...

# 全量可获取干员缺口审计（输出 JSON 至临时目录）
$env:RIOS_AUDIT_OUT = "$env:TEMP\rios_audit.json"
go test -count=1 -v . -run '^TestAuditAllObtainableOperators$'
```

终端界面无头自检与发布包校验：

```powershell
# 启动前预检与结构化无头自检（输出 RIOS_SELFTEST_REPORT= JSON 行）
./rios-tui.exe -preflight
./rios-tui.exe -selftest

# 仓根运行客户端与发布门禁测试
python tools/test_simgo_client.py
python tools/test_selftest_gate.py
python tools/test_release_identity.py
```

> 使用 `tools/build_release.py` 构建独立分发包时，发布门禁会校验 `RIOS_SELFTEST_REPORT=` 中全部必测项的实际行使结果；跳过自检（`--no-selftest`）生成的构建仅标记为 `unverified`，不得视为验收通过。

---

## 延伸阅读

- 系统整体架构与 30Hz 帧循环详情：[`../docs/architecture.md`](../docs/architecture.md)
- 干员与机制覆盖总账：[`../docs/goal-master-progress.md`](../docs/goal-master-progress.md)、[`../docs/operator-status-ledger.md`](../docs/operator-status-ledger.md)
- 对外接口与环境变量规范：[`../docs/interfaces.md`](../docs/interfaces.md)
- 桌面端主题与前端开发约束：[`cmd/rios-gui/AGENTS.md`](cmd/rios-gui/AGENTS.md)
