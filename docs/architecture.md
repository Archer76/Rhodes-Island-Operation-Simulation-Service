# R.I.O.S. 系统架构与生产契约总览

> **文档定位**：本文件定义 R.I.O.S.（Rhodes Island Operation Simulation Service）现行生产系统的架构分层、双栈职责边界、引擎主循环帧序与核心耦合点，作为日常开发、问题排查及「打补丁 vs 重构」决策的权威基准。
> **版本基准**：`main @ 8b4b6ee`（含工作树既有未提交改动的静态核对说明）。

---

## 一、双栈架构与职责边界

自 2026-09-26 迁移完成并经 2026-09-28「Go 独立实现」裁定后，系统采用 **Go 主导生产运行、Python 承担离线数据与工程工具** 的双栈架构：

| 平面 | 目录 / 入口 | 现行生产状态 | 职责边界 |
| --- | --- | --- | --- |
| **Go 终端主界面** | `rios-sim/cmd/rios-tui/`（`rios-tui.exe`） | **主界面（生产默认）** | Bubbletea 14 屏向导（选关 → 编队 → 解算 → 导出）、预检（`-preflight`）、无头自检（`-selftest`）、子进程异步驱动引擎并消费 `stderr` 实时 `solve_progress`、直接只读查询 `data/akdb.sqlite` 及调用 `rios-sim/maa` 导出 MAA Copilot 作业。 |
| **Go 战斗引擎与解算器** | `rios-sim/`（`rios-sim.exe`） | **默认引擎（生产真值）** | 基于 `stdin/stdout` 的 JSON 行协议（`protocolVersion = 1`，共 33 个命令分支）、完整规格构造（`BuildSpecFull`）、机制完整性硬闸门（`specMechanismGaps`）、固定 30Hz 逐帧战斗推演（`runSimContext`）、两阶段几何剪枝 + 多核流式 Beam 解算（`SolveWithProgress`）。**根包不链接 SQLite**。 |
| **Go 共享子包** | `rios-sim/core/`、`timing/`、`num/`、`progress/`、`data/`、`maa/`、`mech/`、`mechanisms/` | **生产基础库** | 跨包纯数据类型（`PlayPlan`/`RosterRead`/技能练度/17 位白名单）、30Hz 精确帧累加器与到期器、正确舍入 `Hypot`、只读 SQLite 章节/关卡查询、MAA 导出与 H3/H5 安全拒绝边界、关卡特有机制插件层（`huai_shu_li.farmland` / `snow.field`）。 |
| **Python 数据与工程包** | `ak_tactic/`（`python -m ak_tactic`） | **数据管线与工程桥** | 19 个 CLI 一级子命令：上游 `gamedata` / `prts.wiki` / `theresa.wiki` 抓取与缓存、构建 `akdb.sqlite` 与 `enemydb.sqlite`、森空岛扫码登录与名册拉取桥（供 Go TUI 调用）、正文公式编译、Go 引擎驱动层（`ak_tactic/simgo/`）。 |
| **Python 旧模拟器与旧界面** | `ak_tactic/battle/`、`ak_tactic/tui/` | **冻结只读（已退役）** | 旧版 Python 模拟器（需显式传 `engine="python"`）与 Textual 界面仅保留作历史对照与差异诊断，**不再随发布包分发，也不作为 Go 机制正确性的真值标准**。 |

---

## 二、核心数据流与生产闭环链路

### 1. 规格构造与完整性硬闸门（`BuildSpecFull` → `specMechanismGaps`）

在生产环境中，任何一次战斗验证（`sim` 查询形态）或方案搜索（`solve`）都必须经过以下单一构造与门禁链路：

```text
PlayPlan + Roster + Stage JSON + excel/{character,skill,battle_equip}_table.json
        │
        ▼
  buildspec.go::BuildSpecFull (持有请求级只读缓存 buildInputs)
   ├── 1. StageEnv ──────────────────────► 关卡静态环境参数 (fps/cost/life/runes)
   ├── 2. specdeploys.go::buildDeployRowsWithInputs
   │       ├── loadout.go::ResolveLoadout (名册与计划练度合并)
   │       ├── operator.go::OperatorStatsFor (关键帧银行家舍入插值+信赖+潜能+模组+天赋倍率)
   │       └── skill_training.go::resolveDeploymentSkill (技能槽与专精等级解析)
   ├── 3. specdeploys.go::squadInitialCostBonus ──► 编队初费天赋开局加一次
   ├── 4. operators.go::buildOperatorsFromRowsWithInputs
   │       ├── 面板/条件攻速/范围 (operator_aspd / conditional_aspd / hp_aspd / count_module)
   │       ├── 特性/天赋派生 (operator_traits / talentfinders / 护盾 / 团队光环)
   │       ├── 单干员专属 SourceSpec 构造 (build*SourceSpec + attach*SkillRange)
   │       ├── skillbind.go::bindSkillAtLevelWithInputs ──► 通用 (SkillSpec, Profile)
   │       └── mechanism_gaps.go::operatorMechanismGapsWithInputs ──► op.Placeholders
   ├── 5. spawnsOfWithInputs (出怪/难度乘数/重生模板) + UnsupportedGate + MechSpecBuild (田地/雪)
   └── 6. fullSpecMissingKeys (真实 JSON 序列化顶层键集自检：19 共享键 + 4 Go 扩展键)
        │
        ▼
  sim.go::runSimContext & solver.go
   ├── 入口硬闸：mechanism_gaps.go::specMechanismGaps(spec)
   │       ├── 合并 spec.Placeholders / op.Placeholders / Unsupported
   │       ├── 校验 countTimingGaps / hpTimingGaps / exactModuleTalentGaps / 概率抽样链
   │       ├── 调用单干员 *RemainingGapsFromSpec()
   │       └── 若存在任何 Gap ⇒ 立即返回 *mechanisms.IncompleteError（不跑残缺战斗、不给假胜负）
   └── 进入 30Hz 帧循环
```

### 2. 30Hz 战斗主循环帧序（`sim.go::runSimContext`）

引擎固定以 `30fps`（`frameNo++`, `t = float64(frameNo)/30`）推进，单帧内的严格执行顺序如下：

1. **阶段 0 · 自然回费**（`sim.go:969-973`）：`costClock.StepTime` 满 `spec.CostTime` 后 `+1` 并夹在 `spec.CostMax`。
2. **阶段 1 · 部署**（`sim.go:975-1392`）：区分自动等待真实费用队列（`WaitForCost`）与显式定时请求；依次检查「同一干员已在场 / 再部署冷却 `timing.Deadline` / 同时在场上限 `DeployLimit` / 费用」；初始化干员状态与单干员专属 Runtime、授予层数护盾、结算关卡部署瞬间环境伤害（`mechanisms.DeployDamage`）。
3. **阶段 1b · 手动开技请求**（`sim.go:1401-1405`）：按 `timing.Reached(frameNo, u.Time)` 消费。
4. **阶段 1c · 撤退请求**（`sim.go:1416-1468`）：按名字匹配在场干员，执行 `op.retreat()` 与冲锋手 `RetreatRefund`（夹 `CostMax`）。
5. **阶段 2 · 出怪**（`sim.go:1471-1496`）：按 `Time <= t` 生成 `enemy` 实例并初始化元素状态 `newElementState`。
6. **阶段 3 · 敌人推进与计时器递减**（`sim.go:1508-1606`）：锁存 `frozenLatched`，递减各类控制/状态计时器并重置 `frozenSnow`，对可移动敌人调用 `advance`（含减速叠乘与推拉位移恢复）。
7. **阶段 3.4 · 重生结算**（`sim.go:1614-1698`）：重生期召唤、充能、到期复活并进入明识形态 `enterPm2`。
8. **阶段 3.5–3.9 · 关卡机制与天桩**（`sim.go:1717-1738`）：`SnowTickFrame` → `blessingTick`（圣山祝福范围冻结）→ `EnvTickFrame` → `PileTick` → `pileDiverTick` → `pileMarkTick`。
9. **阶段 4 / 4.9 · 阻挡与特性掉血**（`sim.go:1741-1753`）：`updateBlocking` → `intrinsicCountTick`（敌人固有隐匿）→ `traitDrainTick`。
10. **阶段 5–5.6 · 技能、光环与单干员逐帧钩子**（`sim.go:1758-1795`）：`skillTickFrame`（通用技能激活/结束/SP）→ `teamAuraTick` → `regenAuraTick` → `talentTick` → **12 个单干员专属 `*Tick` 依次调用** → `intrinsicCountTick`。
11. **阶段 6–7.6 · 攻防结算**（`sim.go:1797-1827`）：`operatorsAttackFrame` → `enemiesAttackFrame` → `mechanisms.AttackTickFrame` → `mechanisms.PostAttack` → `ctx.pm2Tick`。
12. **阶段 8–9 · 击杀/漏怪结算与终局判定**（`sim.go:1830-1860`）：`resolve`（击杀回费 + 漏怪扣命）→ 记录离场帧 `lastLeft` → 判定 `life <= 0` 或清场胜出 → `mechanisms.Frame` → `frameNo++`。

---

## 三、现行结构耦合点与技术债清单（供补丁 vs 重构评估）

以下问题均由全仓静态通读与代码交叉核对确认，按「可局部打补丁」与「需结构性重构」两类分列：

### 1. 需结构性重构的核心耦合点

1. **单干员机制的散落式硬编码（跨 7 个核心热点文件）**
   - **现状**：每接入一位带专属机制的干员，除了编写独立的 `<op>_spec.go` / `<op>_config.go` / `<op>_runtime.go` / `<op>_sim_tick.go` 外，还必须在以下公共文件中手写 `if CharID == ...` 分支与字段：
     - `rios-sim/operators.go`：在 `OperatorOut` 结构体平铺 `*Source` 字段（`:207-223`），并在长达 565 行的 `buildOperatorOutWithInputs`（`:672-1236`）中顺序调用 `build<Op>SourceSpec`；
     - `rios-sim/wire.go`：在 `OperatorSpec` 平铺 17 个 `*SourceSpec` 指针字段（`:183-199`）；
     - `rios-sim/mechanism_gaps.go`：在 `specMechanismGaps` 中逐个判断并调用 `<op>RemainingGapsFromSpec`（`:294-327`）；
     - `rios-sim/skill.go`：在 `activate`、`maxHP`、`atk`、`defense`、`res`、`dodgeVs`、`interval`、`damageType`、`maxTarget`、`atkScale`、`hitCount` 共 11 个方法中硬编码角色分支；
     - `rios-sim/skill_range.go`：在 `targetRange()` 硬编码技能范围切换分支（`:181-207`）；
     - `rios-sim/sim.go`（5,100 行）：在 `operator` 结构体平铺 12 个 Runtime 字段，在部署初始化（`:1117-1309`）、阶段 5.6 逐帧 Tick（`:1779-1790`）、移动减速（`:2604-2632`）、我方出手（`:2864-3432`）、敌方出手（`:4141-4286`）、受击扣血（`:4862-4960`）中插入角色分支与全队线性扫描。
   - **对比参照**：关卡特有机制层 `rios-sim/mech/` 已经采用了 `RegisterFactory` + 可选钩子接口（`EnvTicker`/`SnowTicker`/`PostAttacker` 等）+ `Ctx` 读写隔离的插件化设计，新增关卡机制几乎不侵入 `sim.go`。将单干员机制收敛为类似的 `OperatorHandler` 注册表与生命周期钩子接口，是解耦 `sim.go` / `operators.go` / `skill.go` 的最清晰切入点。

2. **状态效果与控制内核「有实现、未接线」**
   - **现状**：
     - `rios-sim/control.go`（268 行，PRTS 异常效果/行动方式位图掩码与 10 个判定函数）在生产代码中**零调用**（仅单元测试调用）。
     - `rios-sim/fear.go`（231 行）、`palsy.go`（132 行）、`resist.go`（89 行）、`fragile.go`（143 行）、`stealth.go`（134 行）、`refraction.go`（117 行）均为独立编写并带有单测的状态机内核，但**均未接入 `sim.go` 主循环**。
     - `rios-sim/element.go`（523 行，五种元素损伤与两列爆发表）：生产主循环仅在 `sim.go:380` 初始化敌人 `elementState`，并在 `sim.go:3345-3355` 塔露拉普攻正伤路径调用 `target.element.damage(elemFire, epAmount)` 记录灼燃爆发窗口；其余元素类型、爆发表效果载荷、元素抗性结算均未在生产主循环闭环，且 `element.go:106-112` 在抗性 ≥100 时仍保留 5% 下限，与 `sim.go:5077-5087` 法伤满抗归零的公式不一致。

3. **两套关卡加载器口径分裂（`stage.go` vs `stage_pack_loader.go`）**
   - **现状**：`LoadStage`（`stage.go:230`）优先调用 `TryLoadStageFromPacks`（`stage_pack_loader.go:456-498`），但 SQLite 活动包加载路径硬编码 `difficulty = "NORMAL"` 与 `knownPacks`（仅 `act31side`/`act55side`），且不还原 `Runes`、`LocalEnemies`、`Branches`、`ExtraRoutes`、`Tile.Height`，出怪 `PreDelay` 与 `FragmentStart` 均填入 `t`（存在 `2*t` 翻倍风险）。

### 2. 可局部打补丁的明确缺陷与断点

1. **通用 `Profile.MaxTarget = 1` 覆盖单干员多目标上限**
   - `skillbind.go:100-111` 为常规技能生成的 `Active` 默认置 `MaxTarget: 1`；而 `skill.go:601-604` 的 `maxTarget()` 优先返回 `p.MaxTarget > 0`，导致后方的逻各斯技 3（`:615`）、提丰技 2（`:620`）、冻河技 3（`:625`）、伏击客/收割者群攻（`:629`）在携带通用 `Active` 的生产规格下被短路为单目标（手造无 `Active` 的单测夹具无法发现此问题）。
2. **提丰技 2 首次开技同帧双激活**
   - 通用 `activate`（`skill.go:218`）在阶段 5 调用一次 `typhonState.OnSkillActivate()`，同帧阶段 5.6 的 `typhonTick`（`typhon_sim_tick.go:19-22`）因 `LastSkillActive` 仍为 `false` 再次调用 `OnSkillActivate()`，使首次开技当帧直接跳到第 2 次开启并切为无限持续。
3. **专属伤害路径漏记 `Verdict.DamageDealt` 与终局重复计杀**
   - 冻河 T2 DoT（`tocka_sim_tick.go:219`）、国度 T1 DoT（`dminon_sim_tick.go:102`）、国度 T2 离场引爆（`dminon_runtime.go:207`）、国度 S3 反击（`sim.go:4253`）、阿斯卡纶 T1 DoT（`ascln_sim_tick.go:74`）、塔露拉足迹/反击/火浪（`oxi_runtime.go:217,289,525`）在调用 `enemy.take` 扣血时均未累加 `verdict.DamageDealt`；且前五处在致死点直接执行 `verdict.Kills++`，而主循环收尾（`sim.go:1873-1878`）会再次对列表中 `!e.alive() && !e.leaked && !e.pendingReborn()` 的敌人执行 `verdict.Kills++`，造成同一敌人被计杀两次。
4. **单干员攻速加成在 `skill.go::interval()` 中写成乘算而非同层加算**
   - `skill.go:539-587` 对黍、冻河、国度的运行期攻速加成对已算出的 `interval` 再乘 `100 / max(20, 100+aspd)`，当干员基础攻速不为 100 或叠加其他攻速时偏离同层加算规则；且当通用 `Active` 已吸收技能黑板 `attack_speed` 时，冻河 S3 / 国度 S1、S2、S3 会被双重缩短攻击间隔。
5. **包级全局缓存缺互斥锁与主循环直接读盘**
   - `operator.go`（`charTableCache`/`battleEquipCache`）、`loadout.go`（`charOrderCache`）、`range.go`（`rangeTableCache`）缺少 `skillmeta.go` 已有的 `sync.Mutex` 保护；`sim.go:1190-1194` 阿斯卡纶部署初始化在 `runSimContext` 内直接调用 `LoadStage(spec.Stage)` 读盘。
6. **单干员生产闭环与门禁缺口**
   - 详见 [`docs/operator-status-ledger.md`](operator-status-ledger.md)。
