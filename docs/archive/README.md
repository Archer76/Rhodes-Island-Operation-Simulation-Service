# R.I.O.S. 历史迁移、专项审计与过程文档归档索引

> **归档定位**：本目录（`docs/archive/`）存放已完成历史使命的过程方案、早期 Python 时期施工记录、退役关卡基线及单次专项审计报告。
> **阅读原则**：
> 1. 归档文档保留当时的**原始日期、提交树 SHA、仪器（二进制）SHA16 与取证分母**，供追溯「某条规则当初为何如此设计」或「某处历史 Bug 如何定位」，**不得直接当作现行 Go 生产系统的实时覆盖率或行为契约**。
> 2. 现行系统的双栈架构见 [`../architecture.md`](../architecture.md)，干员与机制三态落地状态见 [`../operator-status-ledger.md`](../operator-status-ledger.md)，对外调用接口见 [`../interfaces.md`](../interfaces.md)。

---

## 一、早期规划、界面演进与优化过程

| 归档文档 | 历史时期与主题 | 现行状态对照 |
| --- | --- | --- |
| [`tui-plan.md`](tui-plan.md) | 2026-09-17～09-18：Python Textual 四步向导、扫码恢复、搜索加深、Go 最小版与早期机制对拍记录 | Python TUI 已退役；现行主界面为 `rios-sim/cmd/rios-tui`（Bubbletea），迁移台账见 [`../python-to-go-migration.md`](../python-to-go-migration.md) |
| [`batch2-plan.md`](batch2-plan.md) | 2026-09-18：Python 战斗层批次二（召唤物、屏障、冻结/寒冷、充能、位移、弹药、期望值晕眩）施工记录 | 属旧 Python `ak_tactic/battle/` 记录；现行 Go 引擎禁止概率控场期望值近似，改用确定性 splitmix64 抽样 |
| [`simulation-optimization-plan.md`](simulation-optimization-plan.md) | 模拟器性能与解算优化方案过程稿 | 请求级 `buildInputs` 缓存与多核流式 Beam 早停已在 Go `rios-sim` 落地 |

---

## 二、关卡批量扫描与主线分章历史台账

> **分母与仪器警示**：早期三批扫描（主线 0–10 章 262 键、11–17 章 172 键、非主线 128 键）使用**不同时期的仪器**，不可跨表合算通过率；2026-09-26 同仪器（`f4d389568ed8780f`）复扫记录于 `level-full-sim-ledger.md` 末节。

| 归档文档 | 历史时期与分母 | 核心历史结论与边界 |
| --- | --- | --- |
| [`mainline-chapter-audit.md`](mainline-chapter-audit.md) | 2026-09-23：主线第 0～10 章普通档 108 关逐章静态与对拍普查 | 记录 108 关地图/路线/出怪/敌人逐字段对拍；现行主线口径定义见 [`../mainline-stages.md`](../mainline-stages.md) |
| [`level-sweep-main.md`](level-sweep-main.md) | 2026-09-25：主线 0～10 章缓存可达 262 个关卡 ID（含 `#f#`）三层扫描 | A 层闸门、B 层跑通、C 层非零痕迹的历史快照 |
| [`level-sweep-ch11-17.md`](level-sweep-ch11-17.md) | 2026-09-25～09-26：主线 11～17 章 172 个关卡 ID 扫描与四星乘区修复后复扫 | 记录 `main_16-07#s` 与四星黑板乘区修复前后的 A/B/C 三层读数 |
| [`level-sweep-activity.md`](level-sweep-activity.md) | 2026-09-26：缓存内 128 个非 `main_` 关卡 ID（`easy_*` + `act31side`）扫描 | 仅覆盖当时本地缓存可达集合，非全活动索引 |
| [`level-full-sim-ledger.md`](level-full-sim-ledger.md) | 2026-09-26：562 个缓存关卡 ID 全量三层仿真汇总台账 | C 层无零痕迹仅证明观测标签非零，不等同于逐项机制正确性验收 |

---

## 三、专项机制与代码审计报告

| 归档文档 | 审计对象与基线 | 核心结论与后续演进 |
| --- | --- | --- |
| [`three-star-modelling.md`](three-star-modelling.md) | 2026-09-24～09-25：17 位三星玩家库存干员 × 4 层建模施工台账 | 面板、特性、天赋、15 键通用技能与瞬发自疗/扩域在 Go 侧落地过程 |
| [`three-star-audit.md`](three-star-audit.md) | 2026-09-25：三星干员建模独立复核（`8846393`） | 核出安德切尔范围归因与撤退未接等历史问题（后于 `e8a50a2` 跟进） |
| [`retreat-audit.md`](retreat-audit.md) | 2026-09-25 & 09-29：撤退机制（`e8a50a2`）复核与二次部署、同时部署上限、真实再部署时间落地 | §1–§6 为 09-25 初审；§2.4–§2.6 记录 09-29 二次部署与真实冷却闭环 |
| [`aura-audit.md`](aura-audit.md) | 2026-09-26：光环主人离场守卫（`f6c446c`）与「医者丰碑」持存复核 | 确认 `teamAuraTick` 按帧判存活、`regenAuraTick` 仅在授予时判存活 |
| [`four-star-gap.md`](four-star-gap.md) | 2026-09-25～09-26：四星档 `enemy_talent_blackb_mul` / `enemy_skill_blackb_mul` 调查与 `ApplyBBMuls` 落地 | §§1–7 为缺口调查，§8 为接入黑板乘数并重跑 `DeriveBlackboardFields` 后的验收读数 |
| [`enemy-mechanism-audit.md`](enemy-mechanism-audit.md) | 2026-09-24：敌方机制黑板键两面求差静态审计 | 区分已消费、具名 `unported`（只填不用）与两引擎共同边界 |
| [`literal-bracket-audit.md`](literal-bracket-audit.md) | 2026-09-21：含字面方括号黑板键（`12f35f7`）宽窄口径消费审计 | 阐明选择器命中变体名不等于具体字段已在战斗结算中被消费 |
| [`squad-skill-audit.md`](squad-skill-audit.md) | 早期主力编队干员技能黑板键静态审计（Python 口径） | 早期 Python 键名盘点，不代表当前 Go 生产状态 |
| [`official-terminology-audit-report.md`](official-terminology-audit-report.md) | 官方 77 个子职业与干员/技能规范中文术语核对台账 | 确立全仓 100% 遵循 `gamedata` 官方中文名、禁用俗称的术语基准 |

---

## 四、早期关卡报告与退役基线（1-7 / SR-6 / SR-EX-8）

> **退役说明**：`SR-6` 与 `SR-EX-8`（月行水上 `act54side`）的早期 Python 解法与基线已于 2026-09-18 退役（活动结束且旧版「技能倍率乘两次」修正后原数值不再作为回归坐标）。

| 归档文档 | 内容说明 |
| --- | --- |
| [`stage-1-7.md`](stage-1-7.md) | 主线 `1-7` 地图、路线与早期三人回归锚点说明 |
| [`stage-sr-6.md`](stage-sr-6.md) | `SR-6`（`act54side_06`）关卡数据、P3R 相性阈值与早期三档测试记录 |
| [`stage-sr-ex-8.md`](stage-sr-ex-8.md) | `SR-EX-8`（`act54side_ex08`）传送地图、60s 待命路线与出怪表快照 |
| [`enemies-sr-ex-8.md`](enemies-sr-ex-8.md) | `SR-EX-8` 8 种敌人与全场总攻击装置的原始解包数据与相性拆解 |
| [`srx8-qi-solution.md`](srx8-qi-solution.md) | `SR-EX-8` 早期 Python 四人剑气方案（1.2 格/秒实测修订与历史敏感度表） |
| [`real-run-srx8.md`](real-run-srx8.md) | `SR-EX-8` 早期实机运行与模拟器对读记录 |
