# 数据源与离线构建规范

本文档维护 R.I.O.S. 所依赖的全部外部数据源、抓取约束、本地 `data/` 落点清单以及版本更新与离线重建规程。

> **自动化解析约定**：`tools/check_data_ready.py` 会直接解析本文档「二、全部数据源」表格的「本地落点」列与「四、本地落点一览」代码块作为权威文件清单。维护本文档时请保持这两个小节的标题与结构稳定。

---

## 一、核心机制参考页面

开发过程中作为数值与机制口径依据的关键 `prts.wiki` 页面记录如下（原始页面文本不入库，仅在仓外临时目录留存核验）：

| 页面 | 提取的核心口径 | 关联产出 |
| --- | --- | --- |
| [`prts.wiki/w/游戏数据基础`](https://prts.wiki/w/游戏数据基础) | 属性修饰器四型（`ADDTION` / `MULTIPLIER` / `FINAL_ADDITION` / `FINAL_SCALER`）、最终属性公式 \(A_f=F_t[(A+D_p)(1+D_t)+F_p]\)、最终乘算彼此相乘，以及伤害倍率独立于属性面板的结算分工 | `docs/formula-sources.md` |
| [`prts.wiki/w/作战机制`](https://prts.wiki/w/作战机制) | 地块部署语义（`buildableType`）、通行掩码（`passableMask`）、合法部署规则与地形标签；关联「部署费用」页（注：源标题含零宽空格 `U+200B`，请求前需去除） | `docs/mechanics.md` |
| [`prts.wiki/w/敌人一览/数据`](https://prts.wiki/w/敌人一览/数据) | 全敌人基础 JSON 字段与 `mc-tooltips` 机制词典（寒冷降攻速 30、冻结降法抗 15、停顿降移速 80%、抵抗衰减、异常状态及五种元素损伤 1000 阈值与爆发规则） | `docs/mechanics-dictionary.md`、`docs/element-damage.md` |

---

## 二、全部数据源

| # | 来源 | 入口 / 地址 | 获取内容 | 约束与特性 | 本地落点 | 抓取入口 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | **prts.wiki** | MediaWiki API（`action=query&prop=revisions&rvslots=main`、`action=parse`、`cargoquery`、`ask`） | 干员与敌人词条正文及模板、干员备注、机制参考页 | 必带合法 User-Agent；串行限速 ≥ 1.2 秒/请求；中文参数偶发 403 需重试；SMW 稀有度从 0 起算 | `data/enemydb.sqlite`、`data/prts-notes.sqlite`、`data/cache/prts/` | `ak_tactic/prts/client.py`、`tools/fetch_prts_notes.py` |
| 2 | **map.ark-nights.com**（首选源） | `https://map.ark-nights.com/data/...` | 关卡地图、路线、波次、`enemy_database.json` 及关卡索引（`levelId ↔ 关卡号`） | 关卡索引内嵌于前端 JS Bundle，无独立 JSON 端点；索引缓存 7 天 TTL | `data/gamedata/map.ark-nights.com/`、`data/cache/_fetch_stats.json` | `ak_tactic/gamedata/source.py`（`GameDataSource`） |
| 3 | **Kengxxiao/ArknightsGameData**（源表主镜像，自动回退 **ArknightsAssets/ArknightsGamedata**） | `https://raw.githubusercontent.com/.../zh_CN/gamedata`（回退 `.../cn/gamedata`） | `excel/` 核心源表（`character_table`、`uniequip_table`、`battle_equip_table`、`skill_table`、`range_table`、`char_patch_table`、`enemy_handbook_table`） | 仅 GitHub 镜像完整提供 `excel/` 源表；按上游域名分目录缓存，两镜像共享 `raw.githubusercontent.com` 目录无缝回退 | `data/gamedata/raw.githubusercontent.com/excel/` | `GameDataSource(base=GITHUB_BASE)` |
| 4 | **theresa.wiki** | 站点地图数据接口 | 地块字典（`tile_floor`、`tile_forbidden` 等 95 条，弥补官方 `excel/` 缺失） | 仅走数据接口；极少数特殊地块（如 `tile_xbdpsea`）缺失，登记于 `ak_tactic/db/tiles.py` 的 `KNOWN_GAPS` | `data/cache/theresa/` | `python -m ak_tactic db tiles`、`db tile-fetch --force` |
| 5 | **xulai1001/akdata** | GitHub 仓库（`dpsv2.js`、`attributes.js`、`dps_anim.json`） | 伤害、攻速、SP 与帧数补正的公式口径对照 | 仅用于口径核对，不复制源码；与 Wiki 分歧处以实测裁定为准（如攻速下限取 20） | —（对照参考） | 见 `docs/formula-sources.md` |
| 6 | **wxhwwla/calc-framework** | GitHub 仓库 | 公式结构反面交叉验证 | AGPL-3.0 / 商业双许可，严禁复制代码（见 `THIRD-PARTY.md`） | —（对照参考） | 见 `docs/formula-sources.md` |
| 7 | **MAA OperBox / 森空岛** | 本地导出文件 / 森空岛官方 API | 玩家干员名册、练度、专精与模组信息 | MAA 导出不含专精与模组，完整练度需走森空岛；模组序号按 `typeName2` 映射（`X/Y/A/D/B` → 1–5） | `data/operbox/`、`data/skland/` | `ak_tactic/skland.py`、`ak_tactic/skland_roster.py` |
| 8 | **游戏本体 `enemy_database.json`** | 随来源 #2 / #3 获取 | 敌人逐档真实数值，用于与 prts.wiki 跨源对账 | 字段采用 Unity 序列化包装（`Key/Value`、`m_defined/m_value`） | `data/gamedata/*/levels/enemydata/` | `ak_tactic.gamedata.EnemyLibrary` |
| 9 | **prts.wiki `Widget:Range/*`** | 攻击范围 SVG 页面 | 干员攻击范围网格图 | 站位格存在 `<use xlink:href="#1">` 与内联蓝色 `<path fill:#27a6f3>` 两种画法，统一以颜色而非 ID 识别 | `data/ranges.json` | `ak_tactic/prts/grid.py`、`ak_tactic/prts/ranges.py` |

---

## 三、抓取与合规纪律

- **请求标识与限速**：访问 `prts.wiki` 必须携带明确 User-Agent 并保持 ≥ 1.2 秒/请求的串行节流，禁止并发抓取。
- **渲染页与源码分工**：提取机制词典等散文定义时读取渲染 HTML 并剥离标签；提取结构化词条字段时读取 MediaWiki `wikitext`。
- **零宽字符清洗**：部分百科标题内含 `U+200B` 等不可见字符，请求前需做清洗。
- **数据严禁入库**：`data/` 目录已在 `.gitignore` 中全面排除。严禁通过 `git add` 提交任何 `level_*.json`、数据库文件或个人名册（详见 [`../THIRD-PARTY.md`](../THIRD-PARTY.md)）。

---

## 四、本地落点一览

```text
data/akdb.sqlite          干员库（来源 #3 的 excel/ 六张表 + 地块字典，离线构建）
data/enemydb.sqlite       敌人库（来源 #1 的「分类:敌人」，联网构建）
data/prts-notes.sqlite    干员备注库（来源 #1 干员备注语料）
data/op-briefs.txt        干员备注展平文本（由 prts-notes.sqlite 生成）
data/ranges.json          攻击范围索引（来源 #9，可重建）
data/gamedata/            关卡地图与敌人原始数据（来源 #2 / #3，按域名分目录缓存）
data/cache/{prts,prts_calc,theresa}/ 上游 HTTP 原始响应缓存
```

> **安全警示**：上述文件均被 `.gitignore` 忽略，**严禁在主工作区执行 `git clean -xdf`**，否则会清除本地 `data/gamedata/`、`data/operbox/` 与 `data/skland/`。活动关卡数据包（`data/stages_*.sqlite`）由 `tools/build_activity_stage_pack.py` 生成并被引擎自动发现。

---

## 五、离线重建 `data/` 目录

项目提供统一重建入口 `tools/rebuild_data.py`，确保所有可再生派生产物均可一键恢复：

```bash
python tools/rebuild_data.py            # 全量重建（含联网步骤）
python tools/rebuild_data.py --offline  # 仅执行无需联网的离线步骤
python tools/rebuild_data.py --dry-run  # 仅输出执行计划，不写入文件
python tools/rebuild_data.py --list     # 列出各产物来源、联网需求与失败特征
```

### 5.1 各产物来源与重建特性

| 产物 | 数据来源 | 需要联网 | 需要登录 | 失败表现与注意事项 |
| --- | --- | --- | --- | --- |
| `data/akdb.sqlite` | 本地 `data/gamedata/` 的 `excel/` 源表 | 否 | 否 | 缺失 `gamedata` 时抛出 `FileNotFoundError`；`operator` 表为 0 行即异常 |
| `akdb.sqlite` 中 `stage`/`zone` 表 | `map.ark-nights.com` 索引 + `zone_table`/`stage_table` | 是 | 否 | 仅离线建库时 `stage` 表为空，需运行 `python -m ak_tactic db stage-fetch` |
| `data/enemydb.sqlite` | `prts.wiki`「分类:敌人」 | 是 | 否 | 首次冷启约 50–60 秒；若遭遇 403 或行数异常将报错退出 |
| `data/prts-notes.sqlite` | `prts.wiki` 干员页备注字段 | 是 | 否 | 全量抓取受限速约束耗时约 10–15 分钟，失败页会逐一列出 |
| `data/op-briefs.txt` | 由 `prts-notes.sqlite` 展平生成 | 否 | 否 | 备注库不存在时自动跳过 |
| `data/ranges.json` | `prts.wiki` 的 `Widget:Range/*` | 是 | 否 | 区分「上游不存在」与「解析失败」两类输出；重建须使用 `RangeRegistry(fresh=True)` 避免复用旧缓存 |
| `data/gamedata/` | Kengxxiao 镜像（`excel/`）+ `map.ark-nights.com`（关卡 JSON） | 是 | 否 | 日常运行与 TUI 引导按需缓存逐关地图；全量工程补齐可通过 `rebuild_data.py` 或 `python -m ak_tactic cache --fetch-gamedata --fetch-levels` 执行 |
| `data/operbox/`、`data/skland/` | 玩家本地 MAA 导出 / 森空岛账号登录 | — / 是 | 否 / 是 | 属用户外部输入，不可离线重建，脚本仅如实报告存在状态 |

### 5.2 重建与数据勘察原则

1. **只覆写不误删**：重建脚本仅按目标覆写，不静默清理无关目录。
2. **空表显式归因**：每步构建后逐表报告行数，禁止以 0 行空表返回成功退出码。
3. **缓存不等于上游全量**：`data/gamedata/` 属于按需落盘缓存，某关卡文件暂不存在于本地缓存并不代表上游缺失该关卡。
4. **注意查询副作用**：`Verifier().stage(...)` 等接口在本地未命中缓存时会按需联网拉取并写入缓存目录，执行纯只读审计前应明确是否允许写盘。
5. **攻击范围口径差异**：`prts.wiki` 解析得到的 `AttackRange.cells` 不含干员自身格，而 `gamedata` 的 `range_table.json` 在覆盖自身时包含 `(0, 0)`，跨源对账时应按此规则对齐。

---

## 六、游戏版本更新流程

### 6.1 版本差异检查

系统通过以下两条轻量探针检测上游更新（离线时静默跳过）：

- **游戏数据版本**：比对上游 `excel/data_version.txt` 与本地 `akdb.sqlite` 的 `meta.data_version`；
- **社区数据包版本**：比对 `Archer76/rios-data` 最新 Release 标签与本地 `data/datapack.json`。

检查命令：

```powershell
rios-tui.exe -check-updates          # 终端交互程序版本探针（无参启动时亦会自动检查）
python -m ak_tactic.updates --json   # 机器可读 JSON 输出
```

排障或离线场景可通过 `rios-tui.exe -no-update-check` 跳过启动期自动检查。

### 6.2 维护侧版本同步步骤

游戏本体更新后，维护者按以下顺序完成数据与回归同步：

1. **同步源表与重建本地库**：执行 `python tools/rebuild_data.py`（开发全量同步可加跑 `python -m ak_tactic cache --fetch-levels`）。
2. **更新数据就绪水位**：运行 `python tools/check_data_ready.py --write-ratchet` 并核对 diff。
3. **重录受影响的冻结基线**：按 `docs/golden-baseline.md` 规程更新受版本变动影响的黄金基线。
4. **执行全量自检**：运行 Go 单元测试、Python 自检套件与文档检查，逐项归因任何红项。
5. **发布更新产物**：通过 `tools/build_release.py` 构建程序包，并通过 `python -m ak_tactic datapack --export <out.zip>` 导出合规社区数据包（仅含 `prts.wiki` / `theresa.wiki` 派生内容）发布至 `Archer76/rios-data`。

---

## 七、延伸阅读

- `prts.wiki` 解析细节与模板结构：[`prts-wiki.md`](prts-wiki.md)
- `gamedata` 镜像与关卡结构说明：[`gamedata.md`](gamedata.md)
- 双本地数据库表结构：[`database.md`](database.md)、[`operator-db.md`](operator-db.md)、[`enemy-db.md`](enemy-db.md)
- 公式口径对照与量纲规范：[`formula-sources.md`](formula-sources.md)、[`formula-units.md`](formula-units.md)
- 机制词典、待裁定项与已知局限：[`mechanics-dictionary.md`](mechanics-dictionary.md)、[`uncertainties.md`](uncertainties.md)、[`limitations.md`](limitations.md)
