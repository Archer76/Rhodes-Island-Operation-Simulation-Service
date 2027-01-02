# R.I.O.S. 文档索引

本目录收录 R.I.O.S.（Rhodes Island Operation Simulation Service）的系统架构、接口契约、数据源与公式模型、覆盖率台账、回归基准以及各干员与活动的专项机制规格。项目总览请见根目录 [`README.md`](../README.md)。

---

文档文件名采用小写英文和连字符。干员、活动等游戏标识符保留原拼写和下划线，目录索引使用 `README.md`。历史文档中的 `archive/`、`verdicts-pending.md` 及 `rios-full-census-20261008/` 为本地审计材料，不随仓库分发。

## 一、系统架构与对外接口

| 文档 | 内容摘要 |
| --- | --- |
| [`astra-audit-fix-plan.md`](astra-audit-fix-plan.md) | 模拟引擎历史审查范围、修复顺序与验收条件 |
| [`architecture.md`](architecture.md) | 双栈架构、共享领域层（`rios-sim/app/`）、30Hz 战斗主循环、机制插件层与求解管线 |
| [`interfaces.md`](interfaces.md) | 全部对外接口：Go 界面与引擎协议、Python CLI、公开 API、数据格式与环境变量 |
| [`cli.md`](cli.md) | `python -m ak_tactic` 命令行常用示例与退出码速查 |
| [`limitations.md`](limitations.md) | 当前引擎、求解器与数据层的已知边界与局限 |
| [`roadmap.md`](roadmap.md) | 缺失机制占位清单、优先级与设计裁定记录 |
| [`uncertainties.md`](uncertainties.md) | 数值与机制待裁定项台账（由脚本生成并保留人工裁定节） |

---

## 二、数据源、本地库与公式模型

| 文档 | 内容摘要 |
| --- | --- |
| [`data-sources.md`](data-sources.md) | 外部数据源总账、本地 `data/` 落点清单、重建命令与更新流程（供 `tools/check_data_ready.py` 解析） |
| [`gamedata.md`](gamedata.md) | 游戏本体 `gamedata` 镜像策略、关卡数据结构与坐标口径 |
| [`prts-wiki.md`](prts-wiki.md) | prts.wiki 抓取入口、模板解析与攻击范围 SVG 网格规范 |
| [`database.md`](database.md) | 双本地 SQLite 库（`akdb.sqlite` / `enemydb.sqlite`）架构与查询示例 |
| [`operator-db.md`](operator-db.md) | 干员数据库表结构与建库口径 |
| [`enemy-db.md`](enemy-db.md) | 敌人数据库表结构与逐档继承合并规则 |
| [`formula-model.md`](formula-model.md) | 干员技能/天赋/模组正文编译至公式项的模型定义 |
| [`formula-maintenance.md`](formula-maintenance.md) | 正文公式解析器的维护规范与回归流程 |
| [`enemy-formula.md`](enemy-formula.md) | 敌方技能与天赋正文公式编译规则 |
| [`formula-sources.md`](formula-sources.md) | 伤害、攻速、SP 与取整公式的外部口径对照与实测锚点 |
| [`formula-units.md`](formula-units.md) | 公式量纲与单位换算约定 |

---

## 三、通用机制与关卡规则

| 文档 | 内容摘要 |
| --- | --- |
| [`mechanics.md`](mechanics.md) | 地图机制与关卡特性解析模型 |
| [`mechanics-dictionary.md`](mechanics-dictionary.md) | 异常状态与战斗术语词典定义及落地状态 |
| [`element-damage.md`](element-damage.md) | 五类元素损伤阈值、抗性与爆发效果规格 |
| [`environment.md`](environment.md) | 关卡环境参数与词条口径 |
| [`activity.md`](activity.md) | 活动机制完整性盘点规范 |
| [`mainline-stages.md`](mainline-stages.md) | 主线关卡分层分母与覆盖口径 |
| [`ranged-enemy-rule.md`](ranged-enemy-rule.md) | 远程敌人攻击判定与射程规则 |
| [`operator-mechanics-workflow.md`](operator-mechanics-workflow.md) | 单干员三层机制闭环（规格、运行期、测试）工作流 |

---

## 四、进度台账、回归基线与迁移记录

| 文档 | 内容摘要 |
| --- | --- |
| [`goal-master-progress.md`](goal-master-progress.md) | 全量可获取干员与官方活动覆盖进度的单一真相源（红黄绿诚实标准） |
| [`operator-status-ledger.md`](operator-status-ledger.md) | 干员与核心机制三态生产落地台账 |
| [`golden-baseline.md`](golden-baseline.md) | 冻结回归基线的维护规范、状态分级与信任边界 |
| [`gate-readings.md`](gate-readings.md) | 验收门禁在具体代码树上的历史读数记录 |
| [`gate-inventory.md`](gate-inventory.md) | 自动化检查与闸门条目总清单 |
| [`go-selfsufficiency.md`](go-selfsufficiency.md) | Go 引擎独立性与自足度追踪 |
| [`python-to-go-migration.md`](python-to-go-migration.md) | Python 至 Go 迁移架构演进与行为差异登记 |

---

## 五、活动与干员专项机制规格

### 活动专项机制

- 丛林症结（`act21mini`）：[`act21mini-mechanics.md`](act21mini-mechanics.md)
- 昨日海（`act52side`）：[`act52side-mechanics.md`](act52side-mechanics.md)
- 直到大地变成一颗酸橙（`act53side`）：[`act53side-mechanics.md`](act53side-mechanics.md)
- 月行水上（`act54side`）：[`act54side-mechanics.md`](act54side-mechanics.md)
- 时间啊，向前！（`act55side`）：[`act55side-mechanics.md`](act55side-mechanics.md)

### 干员专项机制

| 干员 / 代号 | 文档 |
| --- | --- |
| 令（`char_2023_ling`） | [`ling-mechanics.md`](ling-mechanics.md) |
| 望（`char_2027_wang`） | [`wang-mechanics.md`](wang-mechanics.md) |
| 维什戴尔（`char_1035_wisdel`） | [`wisdel-mechanics.md`](wisdel-mechanics.md) |
| 赤刃明霄陈（`char_1050_chen3`） | [`chen3-mechanics.md`](chen3-mechanics.md) |
| 圣聆初雪（`char_1046_sbell2`） | [`char_1046_sbell2-mechanics.md`](char_1046_sbell2-mechanics.md) |
| 提丰（`char_2012_typhon`） | [`char_2012_typhon-mechanics.md`](char_2012_typhon-mechanics.md) |
| 黍（`char_2025_shu`） | [`char_2025_shu-mechanics.md`](char_2025_shu-mechanics.md) |
| 阿斯卡纶（`char_4132_ascln`） | [`char_4132_ascln-mechanics.md`](char_4132_ascln-mechanics.md) |
| 逻各斯（`char_4133_logos`） | [`char_4133_logos-mechanics.md`](char_4133_logos-mechanics.md) |
| 乌尔比安（`char_4145_ulpia`） | [`char_4145_ulpia-mechanics.md`](char_4145_ulpia-mechanics.md) |
| 莫菲丝（`char_4152_morphs`） | [`char_4152_morphs-mechanics.md`](char_4152_morphs-mechanics.md) |
| 镜匠（`char_4169_caledo`） | [`char_4169_caledo-mechanics.md`](char_4169_caledo-mechanics.md) |
| 丰川祥子（`char_4182_oblvns`） | [`char_4182_oblvns-mechanics.md`](char_4182_oblvns-mechanics.md) |
| 电弧（`char_4195_radian`） | [`char_4195_radian-mechanics.md`](char_4195_radian-mechanics.md) |
| 机械师（`char_4230_mcnist`） | [`char_4230_mcnist-mechanics.md`](char_4230_mcnist-mechanics.md) |
| 罗兰（`char_4240_roland`） | [`char_4240_roland-mechanics.md`](char_4240_roland-mechanics.md) |
| 初旬（`char_4241_renatu`） | [`char_4241_renatu-mechanics.md`](char_4241_renatu-mechanics.md) |
| 冻河（`char_4244_tocka`） | [`char_4244_tocka-mechanics.md`](char_4244_tocka-mechanics.md) |
| 奥尔佳（`char_4245_alga`） | [`char_4245_alga-mechanics.md`](char_4245_alga-mechanics.md) |
| 国度（`char_4246_dminon`） | [`char_4246_dminon-mechanics.md`](char_4246_dminon-mechanics.md) |
| 塔露拉（`char_4247_oxi`） | [`char_4247_oxi-mechanics.md`](char_4247_oxi-mechanics.md) |
