# R.I.O.S. (`rios-sim/`) 模拟引擎审查与修复任务书（供 Astra 直接执行）

> **用途**：本任务书汇总了 2026-12-28 对 `rios-sim/` 进行三路全量审查（Batch A 引擎内核 / Batch B 敌人与机制 / Batch C 求解器契约）的全部实证结果。
>
> **最新进度（2026-12-29 15:26 — 审查修复全线收官）**：
> - ✅ **Pre-Check + Wave 1（已验收 `verified_pass`）**：消除 21 处跨章节双倍扣血、修齐 ASPD 20–600 与 30 FPS 帧取整、完成全部 6 项引擎 P0（`P0-A1`, `P0-A2`, `P0-B1`, `P0-B2`, `P0-B4`, `P0-C01`），新增 `combat_rules_test.go` / `perfumer_test.go` / `stage_overrides_test.go`。
> - ✅ **Wave 2（全部落地并全绿）**：完成 `P0-B3`（统一引擎弹道队列，解耦 Logos S3 门控，`logos_projectile.go` 精简 550+ 行）、`P0-C02`（`SpecSkillUse` 保留干员/装置身份与部署次序，含复用同一 operator 对象二次部署绑定原部署行，新增 `skill_identity_test.go`）及 6 处章节特殊索敌核查（新增 `chapter_targeting_test.go`）。
> - ✅ **Wave 3A（已验收 `verified_pass`）**：完成全部 7 项高影响求解器/匹配器契约修复（`C03`, `C04`, `C07`, `C13`, `C15`, `C16`, `C18`），新增 `wave3a_test.go` / `solver_footprint.go`。
> - ✅ **Wave 3B（主体已全部落地并经独立全量验证 PASS）**：完成剩余全部 9 项 P1（`C05, C06, C08–C12, C14, C17`）与 8 项 P2（`C19–C26`）代码修改与 4 处定向回归微调；独立跑通 `go vet ./core/... ./app/... .` 与全量 `go test -count=1 ./...`（**13/13 包 PASS，0 FAIL**）。
> - ⏳ **下一步**：在最新完整修复构建上跑 **H8-4**、**H15-4（含 1 名满练助战）** 与 **9 关全自动串联回归**；如仍需调香师进 H8-4 自动选人，再评估补齐名册调香师所配模组的实现。

---

## 0. 执行环境与铁律（必读）

- **唯一目标工作区**：`C:\Users\asus\.gemini\codex-castor\v2\worktrees\20261228-155118-368aa6-r1`（分支 `codex/20261228-155118-368aa6-r1`，基于 `53fffff`，含前期 23 处未提交修复）。
  - 主仓库 `d:\home\DSH\ak-tactic` 保持干净，**不要**在主仓库直接改代码，也**不要**合并到 `main` 或 `git push`。
- **只读参考数据与测试环境变量**（PowerShell）：
  ```powershell
  $env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"
  $env:RIOS_DB   = "d:\home\DSH\ak-tactic\data\akdb.sqlite"
  $env:GOCACHE   = "d:\home\DSH\ak-tactic\.gocache"
  ```
  - 敌人库只读路径：`d:\home\DSH\ak-tactic\data\enemydb.sqlite`
  - Batch C 完整 26 条原始报告（供查阅细节反例）：`C:\Users\asus\.gemini\codex-castor\v2\tasks\20261228-231335-82505b\report-r1.json`
- **铁律**：
  1. **零硬编码、零近似**：`solver*.go` / `squad_matcher*.go` 禁止写死关卡或干员解；`sim.go` / `enemy_*.go` 禁止用近似捷径替代实机规则。
  2. **保留黑蛇「点燃」实机修正**：`enemy_main_reunion.go` 中黑蛇 `Ignite` 已按实机修正为「嘲讽降序 → 最后部署优先（`deploySeq` 降序）」。**严禁回退**，哪怕旧固定计划测试 `TestSnakeLocal` 因此失败（待后续重录计划）。
  3. **禁止破坏性操作**：禁止 `git clean -xdf`，禁止对 `data/` 建 Windows junction，禁止提交 `data/gamedata/`、`data/skland/`、`out/`、`*.exe`、`*.sqlite`。
  4. **派发提示（给 Orchestrator）**：Windows 上调 `codex-castor` **不要**传 `permission_mode="read_only"`（会触发沙箱拦截所有文件读取）；应省略 `permission_mode` 沿用默认设置。

---

## 1. Pre-Check：补查 Batch A / B 配额中断前的遗留线索（约 5–10 分钟）

在动手改代码前，先只读补全 Batch A / B 因配额耗尽中断前的 3 条未定位线索，确认精确 `file:line` 后直接纳入 Wave 1 一起修：

1. **跨章节双倍扣血（`Some handlers subtract HP twice`）**：
   - 检查所有 `enemy_*.go` 与 `mech/*.go` 中既调用伤害结算 helper（如 `take`/`takeWithMeta`/`DamageOperator`/`applyOpDamage`）又手动 `hp -=` 的位置，或 `OnEnemyAttack` 未返回拦截标志导致引擎继续结算一次普攻的位置。
2. **ASPD 上下限与 30 FPS 帧取整**：
   - 检查 `operator_aspd.go`、`operator.go`、`sim.go`、`timing/interval.go`：核实是否缺少上限 `600` 截断、下限是 `10`（PRTS 实机 10–600）还是 `20`、以及攻击间隔是否按 30 FPS 正确取整。
3. **裸 `for _, op := range` 索敌/嘲讽扫描**：
   - 快速扫描 `enemy_*.go` 中直接遍历干员列表的技能，标记遗漏 `CanEnemySelectOperator` 或遗漏嘲讽/`deploySeq` 降序的章节技能。

---

## 2. Wave 1：引擎核心 P0 物理止血 + 属性守门测试（最高优先级）

> **目标**：先彻底修好引擎层 6 处已实锤跨关卡 P0（及 Pre-Check 确认的双倍扣血/ASPD 缺陷），每一条必须配最小复现单测或跨文件不变式测试。

### P0-A1：多目标干员重复选中被阻挡敌人
- **位置**：`rios-sim/sim.go:5019-5128`（`pickTargets`）
- **根因**：先将 `op.blocking` 填入 `out`，后续扫描 `enemies` 构建 `inRange` 时仅特判排除了 `ulpiaCharID` 和 `clemntID`（`5049-5054`），其余多目标干员会把同一被阻挡敌人再次加入 `out`，重复占满多个攻击槽。
- **修复**：在构建 `inRange` 时通用跳过已在 `out` 中的敌人（不再依赖单干员特判）。
- **必写测试**：群卫/多目标近卫阻挡 1 敌、射程内另有 2 敌时，`pickTargets` 返回 3 个互异目标。

### P0-A2：通用索敌按“已行进距离”而非“距蓝门剩余距离”排序
- **位置**：`rios-sim/sim.go:5121-5139`（`pickTargets`）
- **根因**：最终排序键使用 `a.progress > b.progress`（已走距离）。多路线长度不同时，已走距离长不等于离蓝门近，会导致优先打远离蓝门的敌人。
- **修复**：改为按距蓝门剩余路径长度（`remainDist` 升序）排序；同时同步更新 `5131-5138` 的默认规则指纹判定。
- **必写测试**：长路线已走 6 格（剩 8 格）vs 短路线已走 3 格（剩 2 格），必须优先选后者。

### P0-B1：维多利亚两处法术伤害传 `"ARTS"`，落入物理护甲结算
- **位置**：`rios-sim/sim.go:7062-7088`（`resolveDamage`）、`rios-sim/enemy_main_victoria.go:488-490`、`rios-sim/enemy_victoria_ch13.go:354-356`
- **根因**：`resolveDamage` 的 `switch damageType` 只识别 `"MAGIC"` 与 `"TRUE"`，`default` 按物理防御扣减；维多利亚两处 helper 在 `case "ARTS":` 里直接把 `"ARTS"` 传给了 `resolveDamage`。
- **修复**：在 `resolveDamage` 中统一支持 `case "MAGIC", "ARTS":`（并排查全仓所有 `resolveDamage` 调用方）。
- **必写测试**：`resolveDamage(..., "ARTS", ...)` 与 `resolveDamage(..., "MAGIC", ...)` 结果完全一致，且不受 `defense` 影响。

### P0-B2：7 个章节/活动装置加载器漏做 `H - 1 - row` Y 轴翻转
- **位置**：
  - `rios-sim/enemy_act1mainss.go:84-105`
  - `rios-sim/enemy_act3mainss.go:53-70`
  - `rios-sim/enemy_act4mainss.go:51-68`
  - `rios-sim/enemy_act50side.go:235-260`
  - `rios-sim/enemy_act52side.go:72-90`
  - `rios-sim/enemy_act53side.go:61-80`
  - `rios-sim/enemy_main_victoria.go:245-270`
- **根因**：地图路径与干员坐标已统一 `y = H - 1 - row`（`enemy_act2mainss.go`、`enemy_main_reunion.go`、`mechspec.go` 均已翻转），但这 7 处解析 `predefines.tokenInsts` 时直接使用原始 `row`，导致装置落在上下镜像错位。
- **修复**：抽取公共 helper（如 `parsePredefinedTokens(st, raw)`）统一做 `H - 1 - row` 翻转并替换上述 7 处；逐一核查各处下游消费方是否也假设已翻转坐标系。
- **必写测试**：不对称高度地图加载测试 + 跨文件不变式检查，防止新增未翻转 `TokenInsts` 解析。

### P0-B4：数据库加载的敌人跳过关卡级 `overwrittenData` 覆写
- **位置**：`rios-sim/spawns.go:1098-1113`
- **根因**：仅在数据库查不到敌人时才走本地定义 + `WithOverwrite`，导致数据库命中时跳过关卡内对该敌人的覆写。
- **修复**：无论敌人来自数据库还是本地定义，均统一叠加关卡 `enemyData` 覆写（先校验现有单测是否受影响并核对实机关卡数据）。
- **必写测试**：构造数据库已有敌人 + 关卡 `overwrittenData` 修改 HP/ATK/黑板的用例，断言覆写生效。

### P0-C01：普通调香师（群奶 `ringhealer`）被引擎模拟为物理输出干员
- **位置**：`rios-sim/operator_traits.go:572-582`、`rios-sim/squad_matcher.go:694-705`、`rios-sim/sim.go:4201-4223`
- **根因**：`textDerived` 用 `strings.Contains(plain, "恢复友方单位生命")` 判断治疗，而 `char_181_flower` 特性为 `同时恢复三个友方单位的生命`，导致 `Heals=false`、默认 `DamageType="PHYSICAL"`；且普攻路径默认 `healCount := 1`，全局回血天赋 `atk_to_hp_recovery_ratio` 缺少普通干员消费者。
- **修复**：按子职业（`ringhealer` 等医疗分支）绑定结构化治疗配置（治疗模式、多目标治疗数 `3`、调香师全局每秒 `5%` 攻击力回血，且保留 `operator_plugin_ext.go:671-684` 对未支持模组的有意拒绝）。
- **必写测试**：E2 潜 1 调香师，射程内 3 名受伤友方 + 射程外 1 名受伤友方 + 1 名敌人：必须同时治疗 3 名射程内友方、全场（含射程外）触发 5% ATK/s 回血、且不对敌人造成普通物理伤害。

---

## 3. Wave 2：弹道引擎解耦与手动指令身份闭环

### P0-B3：敌方有限速弹道仅在 Logos S3 激活时飞行，否则瞬发
- **位置**：`rios-sim/logos_projectile.go:110-390`、`rios-sim/enemy_act4mainss.go:486`、`rios-sim/projectile_engine.go`
- **根因**：多条敌方弹道路径先检查 `findActiveLogosS3(ops)`，仅在 Logos S3 已开启时才生成/追踪弹道，平时直接瞬发伤害（既丢失真实飞行时间，也导致“弹道飞在半空再开 Logos S3 拦截”失效）。
- **实机核实参考**：蒸汽骑士轰炸为定点不可被 Logos S3 拦截；黑蛇火球为飞行弹道可被 Logos S3 减速/清除；本地弹道目录确认 Logos、令、敌方弩手均为有限速弹道。
- **修复**：有限速弹道统一无条件通过 `projectile_engine.go` 生成与推进，Logos S3 仅作为弹道场的减速/清除拦截者。
- **必写测试**：无 Logos 在场时验证黑蛇火球/远程弹道存在真实飞行延迟；弹道发射后 0.2s 再开启 Logos S3 仍能正确减速并清除弹道。

### P0-C02：手动技能指令丢失干员/装置身份，同格复用误触发他人技能
- **位置**：`rios-sim/specdeploys.go:36-86`、`rios-sim/core/plan.go:671-680`、`rios-sim/sim.go:2045-2051`、`rios-sim/skill.go:456-464`
- **根因**：`SpecSkillUse` 只有 `Time` 和 `Cell`，丢失干员名、部署次序与动作类型（干员 vs 装置）。A 阵亡/撤退后 B 占同格，A 预约的技能会触发 B；无对应装置的装置动作也会误触发同格干员。
- **修复**：在 `SpecSkillUse` 中保留动作类型（`operator`/`device`）与部署实例身份，执行时校验在场实例并显式记录未命中事件。
- **必写测试**：覆盖“A 阵亡后 B 占同格”、“延迟部署”、“同一干员两次部署”、“无装置时发装置技能”、“干员与装置同格” 5 种场景，断言零误触发。

---

## 4. Wave 3：求解器与匹配器高价值 P1 / P2 清理

> 完整 26 条详情见 `C:\Users\asus\.gemini\codex-castor\v2\tasks\20261228-231335-82505b\report-r1.json`。按对 H8-4 / H15-4 与 9 关全自动求解的影响排序，分两批推进：

### Wave 3A（直接影响 H8-4 / 常规解法质量 — 优先修）
1. **C03（P1）**：`squad_matcher.go:1547-1555, 1697-1731` — 删除对已翻转路径坐标的**第二次 Y 轴翻转**，直接消费 `Stage.RoutePlans` 规范坐标。
2. **C04（P1）**：`solver_escort.go:449-486`、`solver_v5.go:3096-3134` — 枚举全部 4 个朝向，用 `range.go` 旋转后的真实技能范围与弹道轨迹求交（不再手写 `dy <= 4` 近似）。
3. **C07（P1）**：`solver_v4.go:106-124, 301-327`、`solver_v5.go:1442-1455, 2124-2139` — 从真实干员 profile 推导治疗能力（不再把所有 `TANK` 标为 `isTankHeal`），并按死亡时刻构建在场奶妈覆盖表。
4. **C13（P1）**：`solver_v5.go:2754-2804` — 消除并行 LNS 验收的返回顺序依赖（不再用可变 `best` 的 `CostDenied`/`DeployRejected` 提前否决 3★ 解，统一不可变基线 + 确定性全序归约）。
5. **C15（P1）**：`solver_threat.go:76-94`、`solver_v5.go:1789-1795, 2979-2985`、`solver_window.go:55-70`、`enemy_main_reunion.go:1777-1785` — 易伤窗口改为结构化起止事件（修复 `i%2 == 0` 隔一个丢一个），并闭合 `final_death` 终局火雨窗口。
6. **C16（P1）**：`arrivals.go:224-291`、`solver_threat.go:9-72` — 将平民/中立单位与敌方进攻威胁热度彻底分离。
7. **C18（P2）**：`squad_matcher_metrics.go:81-146, 462-528`、`squad_synergy.go:26-54`、`squad_matcher.go:1147-1196` — 统一使用生产面板/潜能/信赖计算（修星熊潜 1 被按潜 6 算、重装光环误当全局光环、4★ 群奶因星级基线差 80 分被挤掉）。

### Wave 3B（搜索契约健壮性 — 紧随其后）
- **C05（P1）**：候选技能切换时同步重算 `SkillLevel`/`Mastery`/初始技力并尊重技能锁。
- **C06（P1）**：射程剪枝与技能射程重评统一基础/技能两套覆盖，避免 0 基础停留的技能格被提前误删。
- **C08（P1）**：`rosterOpHasSupportedSkill` 使用与生产等价的完整面板与合法站位探针，不把 panic/缺接口误判为 `true`。
- **C09 / C10（P1）**：统一规范的去重干员状态校验 `MinOps`/`MaxOps`（防 Bench 超编与 Beam 深度不增人数误触发 `MinOps`）。
- **C11 / C12（P1）**：按部署实例与帧区间建模同格占用（对齐 `sim.go` 先部署后同帧撤退语义），修正 DP/冷却/部署位可行性模型。
- **C14（P1）**：所有已实现 `OnDeviceSkillUse` 的章节统一暴露 `InteractiveDeviceCells`，并允许 2★ 种子参与装置修复搜索。
- **C17（P1）**：`FLY` 路径按格边界补齐中间格停留，按真实干员/技能防空资格过滤。
- **C19–C26（P2）**：`char_2027_wang` 安全角校验、Beam 去重键保留朝向与序、`bossLeakChip` 阶段归一化、`rankKey` 稳定性偏好、`core/plan.go` 拦 `NaN`/`Inf`/负时间、`OperatorOut` 缓存键补 `PlanIdx`、LNS 保留失败分类、`MaxWallSec` 端到端 deadline。

---

## 5. 验收与回归清单（每 Wave 完成后执行）

1. **格式化与静态检查**（在 `rios-sim/` 目录执行）：
   ```powershell
   gofmt -w .
   go vet ./core/... ./app/... .
   ```
2. **全量 Go 单元测试**：
   ```powershell
   $env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"
   $env:RIOS_DB   = "d:\home\DSH\ak-tactic\data\akdb.sqlite"
   $env:GOCACHE   = "d:\home\DSH\ak-tactic\.gocache"
   go test -count=1 ./...
   ```
   - 预期：除 `TestSnakeLocal`（因保留黑蛇 Ignite 实机逆序规则、旧固定计划尚未重录）外，其余测试全部 PASS；记录精确 PASS/FAIL/SKIP 数量。
3. **Wave 1–3A 全部完成后**：
   - 重新运行 **H8-4** 自动求解（验证能否产出带正常治疗/坦度支撑的常规 3★ 解，而非 16 阵亡换人杂技）；
   - 重新运行 **H15-4**（允许借 1 位满练助战）与 **9 关全自动串联回归**。
