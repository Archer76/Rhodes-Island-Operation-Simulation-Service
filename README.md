# R.I.O.S. · 罗德岛作战演算服务

**Rhodes Island Operation Simulation Service**

R.I.O.S. 是一套面向《明日方舟》的离线作战仿真、阵容求解与作业导出工具集。给定关卡地图与干员名册，系统可在本地以 30Hz 帧级精度推演战斗过程、复核已有打法、自动搜索三星通关阵容并归因漏怪，最终导出兼容 [MAA](https://github.com/MaaAssistantArknights/MaaAssistantArknights) 的 Copilot 作业 JSON。

> **术语约定**：本仓库中 **PRTS** 指代游戏内终端系统（Primitive Rhodes Island Terminal Service）；资料站统一写作 **prts.wiki**。文字与机制描述参考 prts.wiki，数值计算统一以游戏本体 `gamedata` 为准。

---

## 核心特性

- **双形态交互界面**：提供基于 Wails v2 + React/TypeScript 的桌面图形客户端（`rios-gui`）与基于 Bubbletea 的终端向导（`rios-tui`），两者共享无 UI 依赖的 `rios-sim/app/` 领域层，覆盖「选关 → 编队 → 解算 → 导出」完整流程。
- **确定性 30Hz Go 战斗引擎**：固定帧率推进战斗循环，支持物理/法术/真实/元素伤害、五类元素损伤与爆发、异常状态与控制内核、通用位移（推/拉/诱导与地形坑洞）、通用召唤物框架、统一弹道系统及关卡专属机制插件。
- **零静默近似原则**：未实现的技能、天赋或地图机制均通过 `mechanism_placeholders` 具名拦截，并返回 `IncompleteError` / `status=incomplete`，避免输出带有隐性误差的伪判决；概率事件采用可复现的确定性 RNG（splitmix64），不使用期望值近似。
- **关卡感知求解器**：结合干员职能匹配、几何候选剪枝、多核流式 Beam 搜索、大邻域局部修复（LNS）与首三星并行早停策略，在给定名册与练度约束下自动求解可行部署序列。
- **离线双库与多源名册**：基于 `gamedata` 与社区资料构建离线干员库（`data/akdb.sqlite`）和敌人库（`data/enemydb.sqlite`），支持森空岛扫码登录同步练度与模组，或导入 MAA OperBox 导出名册。
- **可视化诊断与作业导出**：支持生成摆位图、路线热度图、作战时间轴、漏怪归因报告与符合安全保真边界的 MAA Copilot 作业文件。

---

## 覆盖范围与可信边界

引擎采用「通用数据驱动层 + 专属机制闭环层」分层设计：任意存在于本地 `gamedata` 中的干员与关卡均可进入规格装配与仿真管线，专属机制按三层闭环标准（规格提取与缺口门禁、主循环运行期接线、端到端测试）逐步补齐。

实时覆盖水位与逐项核定状态统一维护于以下权威台账（不在本文件重复抄录易漂移的计数）：

- **干员与官方活动覆盖总账**：[`docs/goal-master-progress.md`](docs/goal-master-progress.md)
- **干员与核心机制落地台账**：[`docs/operator-status-ledger.md`](docs/operator-status-ledger.md)
- **缺失机制路线图与裁定记录**：[`docs/roadmap.md`](docs/roadmap.md)

主要语义边界：

- **机制完整性门禁**：若候选方案涉及尚未建模的技能/天赋黑板键或环境机制，引擎拒绝给出胜负与星数判定；当且仅当存在零缺口方案时才产出有效判决与导出结果。
- **搜索范围与模拟能力分离**：自动求解默认每名干员仅部署一次（按运行期真实费用保序等待落地），以控制搜索空间；模拟器内核本身支持复核包含撤退、击倒及冷却后再部署的外部计划。
- **MAA 导出保真约束**：仅允许导出可无损映射为纯顺序自动部署的方案；包含显式部署时刻、手动开技、撤退时序或未知模组映射的方案将具名拒绝导出。

---

## 快速开始

### 环境要求

- **Go 1.26+**：构建战斗引擎（`rios-sim`）、终端界面（`rios-tui`）与桌面端后端。
- **Python 3.10+**：数据同步、构建本地 SQLite 数据库、CLI 查询与回归检查。
- **Node.js 18+ & Wails v2**（可选）：仅在本地构建或开发桌面图形界面 `rios-gui` 时需要。
- Windows 用户亦可直接从 [Releases](https://github.com/Archer76/Rhodes-Island-Operation-Simulation-Service/releases) 获取预编译二进制（仅含程序，不含游戏数据）。

Python 核心模拟与数据脚本仅依赖标准库；以下可选第三方依赖均为惰性导入（详见 [`requirements.txt`](requirements.txt)）：

```bash
pip install -r requirements.txt      # textual（旧版 Python TUI）与 qrcode（终端扫码渲染）
# 如需生成森空岛数美设备指纹，另需安装 pycryptodome
```

### 1. 准备离线数据

本仓库不包含任何游戏本体数据或预构建数据库。克隆后可通过统一脚本重建本地 `data/` 目录，或先安装社区派生数据包（详见 [`docs/data-sources.md`](docs/data-sources.md)）：

```bash
# 方式 A：一条命令重建本地可再生数据（--offline 仅执行离线步骤）
python tools/rebuild_data.py

# 方式 B：分步构建核心数据库
python -m ak_tactic db build         # 干员库 data/akdb.sqlite（离线读取本地 gamedata）
python -m ak_tactic enemydb build    # 敌人库 data/enemydb.sqlite（联网读取 prts.wiki）

# 可选：导入社区派生数据包（含敌人库与地块字典，CC BY-NC-SA 4.0）
python -m ak_tactic datapack --install <datapack.zip>
```

运行 Go 引擎或测试时，建议显式配置两个数据环境变量（在独立 Git Worktree 中必须指向主仓库的只读 `data/`）：

```powershell
$env:RIOS_DATA = "<repo>/data/gamedata"     # 指向 gamedata 目录，而非 data/
$env:RIOS_DB   = "<repo>/data/akdb.sqlite"  # 指向干员数据库文件
```

### 2. 构建与启动应用

#### 终端界面（`rios-tui`）与引擎（`rios-sim`）

```bash
cd rios-sim
go build -o rios-sim.exe .
go build -o rios-tui.exe ./cmd/rios-tui

# 启动交互向导（rios-sim.exe 需与 rios-tui.exe 位于同目录，或通过 RIOS_SIM_BIN 指定）
./rios-tui.exe

# 启动前环境预检与无头自检
./rios-tui.exe -preflight
./rios-tui.exe -selftest
```

#### 桌面图形界面（`rios-gui`，Wails v2 + React/TS）

```bash
# 编译前端静态资源
cd rios-sim/cmd/rios-gui/frontend
npm install
npm run build

# 使用 Wails 构建桌面安装包 / 可执行文件
cd ..
wails build
```

### 3. 常用 CLI 命令

```bash
python -m ak_tactic get 银灰                                        # 查询干员资料（prts.wiki）
python -m ak_tactic stats 银灰 --elite 2 --level 90 --trust 100     # 核定干员面板数值
python -m ak_tactic stage main_01-07                                # 查看关卡地图、路线与波次
python -m ak_tactic db char 望                                      # 查询本地干员库
python -m ak_tactic enemydb show 源石虫                              # 查询本地敌人库
python -m ak_tactic verify main_01-07 --team "阿米娅:5,2:Left:0@1"   # 验证打法（默认调用 Go 引擎）
python -m ak_tactic search SR-EX-8 --box <roster.json>              # 搜索三星阵容
```

完整子命令、选项与退出码见 [`docs/cli.md`](docs/cli.md) 与 [`docs/interfaces.md`](docs/interfaces.md)。

---

## 仓库结构

```text
ak-tactic/
├─ rios-sim/                 # Go 核心模块：战斗引擎、求解器、领域层与界面
│  ├─ app/                   # 共享纯领域层（workspace/runtimeenv/bootstrap/catalog/account/solver）
│  ├─ cmd/
│  │  ├─ rios-gui/           # Wails v2 + React/TypeScript/Tailwind CSS 桌面端
│  │  └─ rios-tui/           # Bubbletea 终端交互界面
│  ├─ core/                  # 跨包纯数据结构（打法、名册、技能练度等）
│  ├─ data/                  # 只读 SQLite 章节与关卡查询层
│  ├─ maa/                   # MAA Copilot 作业导出与保真校验
│  ├─ mech/                  # 关卡与活动机制插件注册表（田地、积雪、活动专属插件等）
│  ├─ mechanisms/            # 机制缺口占位与 IncompleteError 定义
│  ├─ num/ timing/ progress/ # 数学精度、30Hz 帧时钟与流式进度协议
│  └─ *.go                   # 30Hz 引擎主循环、干员处理器注册表、弹道/位移/召唤物/元素/求解器
├─ ak_tactic/                # Python 数据管线、CLI、公式编译、森空岛登录桥与 Go 引擎驱动
│  ├─ db/                    # akdb.sqlite 与 enemydb.sqlite 建库与只读查询
│  ├─ gamedata/ prts/        # 游戏本体数据与 prts.wiki 抓取解析层
│  ├─ operator/              # 面板插值、攻速、天赋与技能解析
│  ├─ simgo/                 # Go 引擎进程客户端（需显式指定二进制或 RIOS_SIM_BIN）
│  ├─ battle/ tui/           # 历史 Python 模拟器与旧版 Textual 界面（已退役，仅作对照）
│  └─ cli.py / verify.py / search.py / diagram.py / maa_export.py
├─ tools/                    # 数据重建、自检脚本（check_*.py）、发布构建与提交闸门
├─ fixtures/                 # 可执行作业样本与冻结回归基线（fixtures/golden/）
├─ tests/                    # Python 单元测试套件
├─ docs/                     # 架构、接口、机制规格、覆盖台账与已知局限文档
└─ data/                     # 本地运行期数据与缓存（已 .gitignore，不入库）
```

---

## 测试与校验

```bash
# Go 引擎、领域边界与 GUI 绑定测试
cd rios-sim
go vet ./...
go test -count=1 ./...

# 桌面端前端类型检查与构建
cd cmd/rios-gui/frontend
npx tsc --noEmit
npm run build

# 回到仓库根目录：Python 单元测试、文档链接与中文引号规范检查
cd ../../../..
python -m unittest discover -s tests -v
python tools/check_docs.py
python tools/cjk_quote_lint.py
```

提交规范要求中文散文统一使用直角引号「」，由 [`tools/cjk_quote_lint.py`](tools/cjk_quote_lint.py) 负责检查。

---

## 文档导航

完整分类索引见 [`docs/README.md`](docs/README.md)。常用核心文档如下：

| 主题 | 文档 |
| --- | --- |
| 系统架构、双栈职责、30Hz 主循环与求解管线 | [`docs/architecture.md`](docs/architecture.md) |
| Go 模块说明、JSON 协议与本地构建 | [`rios-sim/README.md`](rios-sim/README.md) |
| 全部对外接口（GUI/TUI/引擎协议/CLI/环境变量） | [`docs/interfaces.md`](docs/interfaces.md)、[`docs/cli.md`](docs/cli.md) |
| 干员与官方活动覆盖总账、核心机制三态台账 | [`docs/goal-master-progress.md`](docs/goal-master-progress.md)、[`docs/operator-status-ledger.md`](docs/operator-status-ledger.md) |
| 外部数据源、本地落点与离线重建流程 | [`docs/data-sources.md`](docs/data-sources.md)、[`docs/database.md`](docs/database.md) |
| 机制路线图、待裁定清单与已知局限 | [`docs/roadmap.md`](docs/roadmap.md)、[`docs/uncertainties.md`](docs/uncertainties.md)、[`docs/limitations.md`](docs/limitations.md) |
| 冻结回归基线与验收读数口径 | [`docs/golden-baseline.md`](docs/golden-baseline.md)、[`docs/gate-readings.md`](docs/gate-readings.md) |

---

## 许可与合规

- **代码许可**：本仓库原创代码与文档采用 **MIT + No Capture License (MITNC-1.1)**（`LicenseRef-MITNC-1.1`，Source-Available），全文见 [`LICENSE`](LICENSE)。
- **数据边界**：本仓库不存储亦不分发任何《明日方舟》游戏本体数据或社区百科副本。游戏内容版权归上海鹰角网络科技有限公司所有，本项目与鹰角网络无隶属关系且未获其授权。
- **社区派生数据**：由 prts.wiki 与 theresa.wiki 派生的数据适用 **CC BY-NC-SA 4.0**（署名—非商业—相同方式共享），不在 MITNC-1.1 许可范围内。

完整的第三方依赖清单、参考项目合规边界与数据再分发自查条目，请查阅 [`THIRD-PARTY.md`](THIRD-PARTY.md)。
