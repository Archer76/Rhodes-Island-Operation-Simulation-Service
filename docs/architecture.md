# R.I.O.S. 系统架构与生产契约

本文档定义 R.I.O.S.（Rhodes Island Operation Simulation Service）现行系统的分层架构、双栈职责边界、30Hz 战斗引擎主循环、可扩展机制注册表与多阶段求解管线，作为日常开发与架构演进的基准文档。

---

## 一、双栈架构与职责边界

系统采用 **Go 主导生产运行（引擎、求解器、领域层与双界面）、Python 承担离线数据管线与工程工具** 的双栈架构：

```text
  ┌───────────────────────────┐     ┌───────────────────────────┐
  │ rios-gui (Wails v2+React) │     │ rios-tui (Go Bubbletea)   │   ← 薄壳视图层
  └─────────────┬─────────────┘     └─────────────┬─────────────┘
                └────────────────┬────────────────┘
                                 ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ rios-sim/app/*  (共享纯领域层，无 UI 依赖，AST 边界守卫)     │
  │ workspace · runtimeenv · bootstrap · catalog · account · solver
  └──────────────────────────────┬──────────────────────────────┘
                    JSON 行协议 (stdin/stdout + stderr 进度)
                                 ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ rios-sim (Go 30Hz 确定性战斗引擎与多阶段求解器)              │
  │ BuildSpecFull → specMechanismGaps → runSimContext → Solver  │
  └──────────────────────────────┬──────────────────────────────┘
                                 │ 只读读取
                                 ▼
  ┌─────────────────────────────────────────────────────────────┐
  │ 本地离线数据层 (data/gamedata, akdb.sqlite, enemydb.sqlite,  │
  │                stages_*.sqlite, operbox/, skland/)          │
  └──────────────────────────────▲──────────────────────────────┘
                                 │ 数据同步、建库、扫码登录桥
  ┌──────────────────────────────┴──────────────────────────────┐
  │ ak_tactic (Python CLI / 数据抓取 / 公式编译 / 审计与回归工具) │
  └─────────────────────────────────────────────────────────────┘
```

各平面职责如下：

| 平面 | 目录 / 入口 | 定位 | 职责边界 |
| --- | --- | --- | --- |
| **桌面图形客户端** | `rios-sim/cmd/rios-gui/` | 交互主界面之一 | Wails v2 薄壳绑定（`api_*.go`）与 React/TypeScript/Tailwind CSS 前端（`frontend/src/`）；全部样式通过 `--rios-*` 语义主题令牌驱动，业务逻辑全部委托至 `rios-sim/app/`。 |
| **终端交互客户端** | `rios-sim/cmd/rios-tui/` | 交互主界面之一 | Bubbletea 14 屏向导（选关 → 编队 → 解算 → 导出）、启动前预检（`-preflight`）、无头自检（`-selftest`）、首启引导（`-setup`）及更新检查。 |
| **共享纯领域层** | `rios-sim/app/` | 跨端业务层 | 包含 `workspace`、`runtimeenv`、`bootstrap`、`catalog`、`account`、`solver` 六个子包。由 `rios-sim/app/boundary_test.go` 的 AST 守卫强制禁止引入 UI/TUI/Wails 库或直接写入标准输出/错误。 |
| **Go 战斗引擎与求解器** | `rios-sim/`（`rios-sim.exe`） | 生产真值引擎 | 基于 `stdin/stdout` 的单行 JSON 协议（`protocolVersion = 1`），负责规格构造、机制完整性门禁、30Hz 逐帧战斗推演、关卡感知干员匹配与多阶段 Beam/LNS 求解。根包不链接 SQLite。 |
| **Go 基础子包** | `rios-sim/{core,data,maa,mech,mechanisms,num,progress,timing}` | 共享基础设施 | 跨包纯数据类型、只读 SQLite 查询、MAA Copilot 导出与安全拒绝校验、关卡机制插件注册表、缺口占位定义、确定性数学与 30Hz 时钟。 |
| **Python 数据与工具层** | `ak_tactic/`、`tools/` | 数据管线与工程桥 | 19 个 CLI 一级子命令；上游 `gamedata` / `prts.wiki` / `theresa.wiki` 抓取与缓存、`akdb.sqlite` 与 `enemydb.sqlite` 构建、森空岛扫码登录与名册桥接、正文公式编译、Go 引擎客户端（`ak_tactic/simgo/`）及回归自检。 |
| **旧版 Python 引擎与界面** | `ak_tactic/battle/`、`ak_tactic/tui/` | 冻结只读（已退役） | 仅保留用于历史差异对照与排查，不随安装包分发，亦不作为 Go 引擎机制正确性的真值标准。 |

---

## 二、核心数据流与生产门禁

### 1. 规格构造与完整性门禁（`BuildSpecFull` → `specMechanismGaps`）

所有生产仿真（`sim`）与自动求解（`solve`）统一经过单一规格构造与缺口拦截链路：

```text
PlayPlan + Roster + Stage JSON / stages_*.sqlite + excel/*.json
        │
        ▼
  buildspec.go::BuildSpecFull（请求级只读缓存 buildInputs）
   ├── 1. StageEnv（关卡静态环境参数：fps / 初始费用 / 上限 / 回费周期 / 生命 / 词条）
   ├── 2. specdeploys.go::buildDeployRowsWithInputs
   │       ├── loadout.go::ResolveLoadout（合并名册与计划练度）
   │       ├── operator.go::OperatorStatsFor（关键帧银行家舍入插值 + 信赖 + 潜能 + 模组 + 常驻天赋倍率）
   │       └── skill_training.go::resolveDeploymentSkill（解析技能槽与专精等级）
   ├── 3. specdeploys.go::squadInitialCostBonus（编队初费天赋开局结算）
   ├── 4. operators.go::buildOperatorsFromRowsWithInputs
   │       ├── 面板、常规与条件攻速、攻击范围（operator_aspd / conditional_aspd / hp_aspd / count_module_resolver）
   │       ├── 职业特性、通用天赋、护盾与光环（operator_traits / talentfinders）
   │       ├── 干员专属处理器规格装配（operator_handler.go / operator_handlers_builtin.go）
   │       ├── 通用技能绑定（skillbind.go::bindSkillAtLevelWithInputs）
   │       └── 干员机制缺口收集（mechanism_gaps.go::operatorMechanismGapsWithInputs → op.Placeholders）
   ├── 5. 出怪与难度乘数（spawns.go / stagemul.go / stagemul_bb.go）+ 关卡机制规格（mechspec.go）
   └── 6. 顶层键完整性校验（fullSpecMissingKeys）
        │
        ▼
  sim.go::runSimContext & solver.go
   ├── 入口硬门禁：mechanism_gaps.go::specMechanismGaps(spec)
   │       ├── 汇总 spec.Placeholders / op.Placeholders / Unsupported
   │       ├── 校验计时条件、模组天赋与各已注册 OperatorHandler 的 GapCollector
   │       └── 存在任意 Gap ⇒ 立即返回 *mechanisms.IncompleteError（禁止输出残缺胜负）
   └── 进入确定性 30Hz 主循环
```

### 2. 确定性 30Hz 战斗主循环（`sim.go::runSimContext`）

引擎以固定帧率 `30fps`（`frameNo++`，`t = float64(frameNo)/30`）推进，单帧核心阶段顺序如下：

1. **自然回费**：`costClock` 到达 `CostTime` 时费用 `+1` 并夹取至 `CostMax`。
2. **部署与召唤物落位**：处理自动等待费用队列（`WaitForCost`）与显式定时请求，按「在场唯一性 → 再部署冷却 → 部署位上限 → 当前费用」校验并初始化干员、`OperatorHandler` 运行态、层数护盾与部署瞬间环境伤害；同时支持 `EntityDeploys` 召唤物/装置部署。
3. **手动开技、主动关技与撤退**：消费 `SkillUses`、`SkillStops` 与 `Retreats`（结算撤退费用返还、部署位回收与归属召唤物清理）。
4. **出怪与初始化**：按 `Time <= t` 生成敌方实例，初始化路线状态、元素损伤状态机（`element.go`）与敌方专属活动钩子。
5. **敌方移动与状态计时**：更新异常状态（冻结、眩晕、寒冷、停顿、束缚、沉默、恐惧、麻痹、战栗、抵抗加速衰减、隐匿/迷彩与折射）并执行路线推进或位移物理（`displacement.go`，含权重判定、分轴碰撞与坑洞即死）。
6. **敌方重生与关卡机制帧步进**：执行敌方多阶段重生，并依次触发 `mech/` 注册插件的帧钩子（田地病害与泵站、积雪铺场、天桩链与各活动专属环境机制）。
7. **阻挡更新与特性掉血**：更新干员/召唤物阻挡关系与固有隐匿、特性持续扣血。
8. **技能状态机、光环与干员处理器帧钩子**：推进通用技能 SP/持续时间、团队光环、回血光环与所有在场干员已注册的 `OperatorHandler` 逐帧钩子。
9. **弹道步进与攻防结算**：步进统一弹道引擎（`projectile_engine.go`），执行我方出手、敌方出手、元素损伤累积与爆发（`element_sim.go`）、状态内核判定（`status_kernels_sim.go`）以及 `mechanisms.PostAttack`。
10. **击杀/漏怪与终局判定**：结算击杀回费与漏怪扣命，记录离场帧并判定生命归零或全清胜出，推进至下一帧。

---

## 三、核心引擎子系统

| 子系统 | 核心文件 | 设计要点 |
| --- | --- | --- |
| **干员处理器注册表** | `operator_handler.go`、`operator_handlers_builtin.go`、`*_spec.go` | 将专属干员的规格提取、缺口收集（`GapCollector`）、范围覆写与主循环生命周期钩子收拢至统一注册表，降低对主循环的侵入。 |
| **关卡与活动机制插件** | `rios-sim/mech/`（`mech.go`、`act_plugins.go`、`huai_shu_li.go`、`snow.go`、`act55side.go`、`act56side.go` 等） | 采用 `RegisterFactory` 与可选接口（帧步进、环境伤害、攻防后置）实现读写隔离的关卡机制扩展。 |
| **通用召唤物与装置框架** | `entity_framework.go` | 统一管理自动/手动召唤物（`EntityDeploys`）、部署位权重占用、费用结算、屏障吸收及归属干员离场联动清理。 |
| **通用位移与地形物理** | `displacement.go`、`mech_displacement.go` | 基于敌人重量等级与免疫属性执行推、拉、诱导位移与分轴碰撞、坑洞即死及干员位移返航。 |
| **统一弹道引擎** | `projectile_engine.go`、`projectile_catalog.go` | 统一建模我方与敌方的直线/追踪/抛物线弹道、飞行速度、拦截与减速清除机制。 |
| **元素损伤与异常状态内核** | `element.go`、`element_sim.go`、`control.go`、`status_kernels_sim.go` 等 | 涵盖五类元素损伤（1000/2000 阈值与爆发表）以及脆弱、麻痹、折射、抵抗、隐匿/迷彩、恐惧、战栗等完整状态内核。 |
| **确定性概率流** | `prob_rng.go` | 基于 `Spec.RNGSeed` 的 splitmix64 PRNG，保证概率事件零期望近似且跨次运行逐位可复现；未启用特性时消耗零随机数以维持黄金基线不变。 |
| **动态关卡数据包加载** | `stage_pack_loader.go`、`stage.go` | 支持自动发现数据目录下的 `stages_*.sqlite` 活动数据包并与 `data/gamedata` 原始关卡 JSON 协同加载。 |

---

## 四、多阶段求解器架构

自动求解（`solve` 命令）按「阵容预选 → 候选剪枝 → 多核搜索 → 局部修复 → 导出校验」流水线运行：

1. **关卡感知干员匹配（`squad_matcher.go`、`squad_matcher_metrics.go`）**：结合关卡路线压力、敌方抗性/免疫/Boss 特性与干员职能标签，量化评估有效输出、地面阻挡耐久、治疗与对空/护航能力。
2. **几何候选剪枝（`candidates.go`、`spots.go`、`arrivals.go`）**：基于敌人到达时间表与干员攻击范围，过滤无效站位与朝向，缩小搜索空间。
3. **流式多核 Beam 搜索（`solver.go`、`solver_v2.go`–`solver_v5.go`）**：按请求复用只读关卡与元数据快照；采用「首个消费者观察到合格三星即早停」机制，达到最小人数约束后协作取消剩余任务并实时通过 `stderr` 上报 `solve_progress`。
4. **近三星大邻域修复（`solver_repair.go`、`solver_redirect.go`、`solver_escort.go`、`solver_pair.go`）**：针对单漏或少量漏怪的近三星候选，执行确定性漏怪重定向、空位回填、双人联防（阻挡+医疗）与弹道护航修复。
5. **MAA 保真校验与导出（`rios-sim/maa/`）**：验证方案是否为纯顺序自动部署并统一解析模组需求，不满足保真前提时具名拒绝。

---

## 五、质量守卫与架构红线

- **领域层边界测试**：`rios-sim/app/boundary_test.go` 通过 Go AST 静态检查确保 `app/` 保持纯领域语义，不反向依赖界面框架或污染标准流。
- **三层机制闭环**：任何新干员或活动机制须同时完成「规格与缺口门禁」「主循环运行期接线」「端到端生产规格测试」，并登记至 [`goal-master-progress.md`](goal-master-progress.md) 与 [`operator-status-ledger.md`](operator-status-ledger.md)。
- **零静默回退**：Python 侧 Go 客户端（`ak_tactic/simgo/client.py`）须显式指定引擎路径或 `RIOS_SIM_BIN`，缺失或协议异常时直接报错，不静默降级至历史 Python 模拟器。
- **数据合规隔离**：`data/` 目录始终排除在 Git 追踪之外，绝不将原始 `gamedata` 或个人名册纳入版本控制（详见 [`../THIRD-PARTY.md`](../THIRD-PARTY.md)）。
