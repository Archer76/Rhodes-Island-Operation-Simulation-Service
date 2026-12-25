# SideStory「昨日海」(`act52side` / `YW`) 双源权威机制规格与插件映射

- **创建日期**: 2026-12-12
- **最后更新日期**: 2026-12-12
- **取证范围**:
  1. 本地 `gamedata`：`stage_table.json`、`activity_table.json`、`character_table.json`、`skill_table.json`、`range_table.json`、`enemy_database.json`、以及 `data/gamedata/map.ark-nights.com/levels/activities/act52side/` 下全部 17 个关卡 JSON。
  2. 本地 `data/enemydb.sqlite`（PRTS 结构化敌人库，覆盖全部 18 条「昨日海」登场敌人及 4 条客串海嗣/恐鱼条目）。
  3. PRTS Wiki 在线抓取（8 个 HTTP 200 页面，另 2 个待查词条 `塑能力场`、`基质容器` 返回 HTTP 404；完整落盘含 `manifest.json` 哈希校验）。
- **仓外临时取证缓存**: `D:/home/DSH/ak-tactic-worklog/act52side-audit`（按验收规范完整保留，未删除）
- **说明**: 本文档为纯只读机制审计与 Go 插件实现规格，未改动任何 `.go` / `data/` 文件；PRTS 与 `gamedata` 差异均分来源如实记录。

---

## 1. PRTS 权威抓取清单（8 页 HTTP 200 + 2 条 404 记录）

> 注：`塑能力场`、`基质容器` 在 PRTS 无独立词条（HTTP 404）；`<基质容器>` 完整规则记载于各敌人页 `{{特殊机制|基质容器}}` tooltip 中（已从 `boss_presaint/terms.txt` 与 `data/enemydb.sqlite` 提取），`<能量束>` 与 `<塑能力场>` 记载于活动总页、各敌人页交互规则及 17 张地图几何结构中。

| # | Slug | PRTS 页面标题 | URL | Revision | SHA256 | Bytes |
|---:|---|---|---|---:|---|---:|
| 1 | `event` | SideStory「昨日海」 | https://prts.wiki/w/%E6%98%A8%E6%97%A5%E6%B5%B7 | 442250 | `2a5fd9bd275fc54024d4f1d33a0b18f4d79867175dcf0e5115828309429a9639` | 528568 |
| 2 | `tile_alchemy` | 塑能砖 | https://prts.wiki/w/%E5%A1%91%E8%83%BD%E7%A0%96 | 458251 | `b15d8938c2dc863b5357a9086f36fc83f86136164a4c7fb60e3471fa0e2d4491` | 110534 |
| 3 | `trap_almytw` | 能量束发生台 | https://prts.wiki/w/%E8%83%BD%E9%87%8F%E6%9D%9F%E5%8F%91%E7%94%9F%E5%8F%B0 | 440238 | `f85d44332e3d03e03a0a65fcbae9bf7d5743ddbf606b8223e280aa67477895a4` | 70574 |
| 4 | `trap_spksum` | 基质合成台 | https://prts.wiki/w/%E5%9F%BA%E8%B4%A8%E5%90%88%E6%88%90%E5%8F%B0 | 444600 | `851f129dbd65d1786883bf0914c9e03e22d8077f2fd5c5fc5bc263ede5c53cd1` | 85003 |
| 5 | `trap_blkcan` | 不甘的火 | https://prts.wiki/w/%E4%B8%8D%E7%94%98%E7%9A%84%E7%81%AB | 442539 | `6730ebe96b36125f56e3e3ddbb3876ee708e9a661ead594c521b9e1f97828902` | 78890 |
| 6 | `enemy_klhz` | 塑能基质 | https://prts.wiki/w/%E5%A1%91%E8%83%BD%E5%9F%BA%E8%B4%A8 | 440960 | `8e1c81aa7701f0a72a3aa62a0fe99da8adc5ca7eb0c955e27594de7783902aef` | 188133 |
| 7 | `boss_presaint` | 圣徒瓦列里奥 | https://prts.wiki/w/%E5%9C%A3%E5%BE%92%E7%93%A6%E5%88%97%E9%87%8C%E5%A5%A5 | 442928 | `1dee3f5dcf8c0c73b66011fabc3e55a37a9e12f50589b2cae4479fdc8227cef1` | 338689 |
| 8 | `stage_tr01` | YW-TR-1 炼金术遗产考察 | https://prts.wiki/w/YW-TR-1_%E7%82%BC%E9%87%91%E6%9C%AF%E9%81%97%E4%BA%A7%E8%80%83%E5%AF%9F | 442743 | `f0155669632f02d4127d520f538cadc07b6a6912718e9ea11cd4bebc68eb2da8` | 150042 |

---

## 2. 活动与关卡全览（25 战斗档位 + 3 剧情关；17 个关卡 JSON）

`stage_table.json` 共收录 28 个 `act52side_*` 条目：
- **纯剧情关（3 个）**：`YW-ST-1`（`act52side_st01`，羽兽盘旋）、`YW-ST-2`（`act52side_st02`，海声嘈杂）、`YW-ST-3`（`act52side_st03`，留给明天），均 `isStoryOnly=true, levelId=null, apCost=0`。
- **战斗关（17 个关卡文件，对应 25 个战斗档位，无 S/MO 关）**：`YW-TR-1`（1）、`YW-1..8`（8）、`YW-EX-1..8` 普通/突袭（16）。
- **全局公共参数**：所有 17 个战斗关卡均满足 `costIncreaseTime=1`、`moveMultiplier=0.5`、`maxCost=99`、`branches={}`（零支线）；全部关卡顶层 `runes` 均携带 `env_system_new(key="env_044_act52side")`（其中 `TR-1` 及 `YW-1..8` 的 `difficultyMask="NORMAL"`，`YW-EX-1..8` 的 `difficultyMask="ALL"`）。

### 2.1 全战斗关卡档位参数表

> 简写：`lim`=部署上限，`lp`=初始目标生命，`cost`=初始/上限费用；`alch(R/W)`=`tile_alchemy_road` / `tile_alchemy_wall` 格数；`inf`=`tile_infection` 格数；`tel`=`tile_telin`/`tile_telout` 对数；`almytw`=`trap_338_almytw`（能量束发生台）；`spksum`=`trap_331_spksum`（基质合成台）；`env52`=`env_system_new(key="env_044_act52side")`。

| 代号 | 难度 | 关卡名 | `stageId` | 尺寸 `w×h` | AP | 推荐等级 | `lim` | `lp` | `cost` | `alch(R/W)` / `inf` / `tel` | 预置装置 `tokenInsts` & 手牌 `tokenCards` | Runes（含突袭词条） | 登场 `enemyDbRefs` |
|---|---|---|---|---|---:|---|---:|---:|---|---|---|---|---|
| YW-TR-1 | NORMAL | 炼金术遗产考察 | `act52side_tr01` | 10×7 | 0 | `-` | 8 | 5 | 10/99 | `2/4` / `0` / `0` | `almytw`×1 `(5,3)R`；预置干员 3 名（隐） | `NORM`: `env52` | `klhz`, `klbm` |
| YW-1 | NORMAL | 互助会 | `act52side_01` | 10×7 | 9 | LV.20 | 8 | 3 | 10/99 | `0/0` / `0` / `0` | 无 | `NORM`: `env52` | `klhz`, `klgn`, `dshond`, **`klgn_a`[F]** |
| YW-2 | NORMAL | 浮浮沉沉 | `act52side_02` | 10×7 | 9 | LV.35 | 8 | 3 | 10/99 | `2/4` / `0` / `0` | `almytw`×1 `(5,8)D` | `NORM`: `env52` | `klhz`, `klbm`, `dshond`, `klgn` |
| YW-3 | NORMAL | 破手铐 | `act52side_03` | 10×7 | 12 | E1 LV.1 | 8 | 3 | 10/99 | `2/4` / `0` / `1` | 无 | `NORM`: `env52` | `klhz`, `klbm`, `klhjd` |
| YW-4 | NORMAL | 走上街道 | `act52side_04` | 11×7 | 12 | E1 LV.20 | 8 | 3 | 10/99 | `4/3` / `0` / `1` | `almytw`×2 `(3,8)L`, `(4,7)D` | `NORM`: `env52` | `klhz`, `klbm`, `klljs`, `kltwhp`, **`klbm_a`[F]** |
| YW-5 | NORMAL | 三岔路口 | `act52side_05` | 11×8 | 12 | E1 LV.30 | 8 | 3 | 20/99 | `3/4` / `0` / `0` | `almytw`×2 `(5,3)D`, `(5,6)D`; `spksum`×1 `(2,2)R` | `NORM`: `env52` | `klhz`, `klbm`, `klhjd`, `klhjdd`, `dshond` |
| YW-6 | NORMAL | 大人物 | `act52side_06` | 11×7 | 21 | E1 LV.50 | 8 | 3 | 10/99 | `3/4` / `1` / `0` | `almytw`×2 `(5,1)R`, `(1,9)L` | `NORM`: `env52` | `klhz`, `kljbp`, `klbm`, `dsbasi` |
| YW-7 | NORMAL | 殉葬品 | `act52side_07` | 12×8 | 21 | E1 LV.60 | 8 | 3 | 10/99 | `2/6` / `0` / `1` | `spksum`×1 `(3,2)L`; `almytw`×2 `(6,9)D`, `(6,7)D` | `NORM`: `env52` | `klhz`, `klgn`, `klxl`, `kljbp`, `dsbasi` |
| YW-8 | NORMAL | 鳞的记忆 | `act52side_08` | 13×9 | 21 | E2 LV.10 | 8 | 3 | 10/99 | `3/8` / `0` / `1` | `almytw`×4 `(5,9)L`, `(2,1)R`, `(5,5)D`, `(2,7)U`; `spksum`×1 `(7,9)D` | `NORM`: `env52` | `klbm`, `klgn`, **`presaint@0`**, `dsbasi`, `kltwhp`, `klhjd`, `klhz` |
| YW-EX-1 | NORMAL / 4★ | 一缕头发 | `act52side_ex01` / `#f#` | 11×7 | 10 | E1 LV.50 / `-` | 8 | 3 | 10/99 | `8/6` / `0` / `1` | `almytw`×1 `(3,7)L` | `ALL`: `env52`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `mul(max_hp=2, klhjd_2)` | `klhz`, `klbm_2`, `klhjd_2`, `klljs_2` |
| YW-EX-2 | NORMAL / 4★ | 一张画报 | `act52side_ex02` / `#f#` | 11×8 | 10 | E1 LV.60 / `-` | 8 | 3 | 10/99 | `4/6` / `0` / `1` | `spksum`×1 `(1,5)U`; `almytw`×2 `(6,9)L`, `(2,3)U` | `ALL`: `env52`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(raid)` | `klbm_2`, `dshond_2`, `klgn_2`, `klhz`, `klxl_2`, **`klbm_2_2`[F]**, `kltwhp_2` |
| YW-EX-3 | NORMAL / 4★ | 一本笔记 | `act52side_ex03` / `#f#` | 11×9 | 15 | E2 LV.1 / `-` | 8 | 3 | 10/99 | `0/0` / `0` / `0` | 手牌：`trap_001_crate`×15 | `ALL`: `env52`; `4★`: `lp=1`, `mul(atk=1.2,def=1.2,hp=1.3,ms=1.3)` | `klhz`, `klbm_2`, `klhjd_2` |
| YW-EX-4 | NORMAL / 4★ | 一朵纸花 | `act52side_ex04` / `#f#` | 12×8 | 15 | E2 LV.1 / `-` | 8 | 3 | 10/99 | `6/1` / `1` / `3` | `almytw`×1 `(5,7)D` | `ALL`: `env52`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `forbid('(6,3)\|(5,3)\|(5,4)')` | `klhz`, `klbm_2`, `klgn_2`, `kljbp_2`, `klhjd_2`, **`kltwhp_2_2`[F]**, `kltwhp_2` |
| YW-EX-5 | NORMAL / 4★ | 一抔骨灰 | `act52side_ex05` / `#f#` | 12×8 | 15 | E2 LV.10 / `-` | 8 | 3 | 10/99 | `2/7` / `0` / `0` | `almytw`×4 `(1,4)U`, `(1,6)U`, `(6,7)D`, `(2,10)U` | `ALL`: `env52`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `skill_cd_mul(klljs_2, summon_fireseed, 0.5)`, `mul(hp=1.5, klljs_2)` | `klhz`, `klljs_2`, `klbm_2`, `klhjdd_2`, **`klhjd_2_a`[F]**, `dsbasi_2`, `klhjd_2` |
| YW-EX-6 | NORMAL / 4★ | 一枚螺栓 | `act52side_ex06` / `#f#` | 11×9 | 15 | E2 LV.20 / `-` | 8 | 3 | 10/99 | `3/5` / `0` / `0` | `almytw`×2 `(4,5)R`, `(7,2)D` | `ALL`: `env52`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `talent_bb_add(klhjdd_2 & kljbp_2: init_stack_cnt+=2, max_stack_cnt+=2)` | `klhz`, `klbm_2`, `klhjdd_2`, `kljbp_2` |
| YW-EX-7 | NORMAL / 4★ | 一口罐头 | `act52side_ex07` / `#f#` | 12×8 | 20 | E2 LV.35 / `-` | 8 | 3 | 10/99 | `2/6` / `1` / `1` | `spksum`×1 `(2,9)L`; `almytw`×2 `(5,1)R`, `(3,6)D` | `ALL`: `env52`; `NORM`: `hidden_enable(norm)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(raid)` | `klhz`, `klbm_2`, `klgn_2`, `klhjd_2`, `klljs_2`, `klxl_2`, `klhjdd_2`, `kljbp_2` |
| YW-EX-8 | NORMAL / 4★ | 一件失物 | `act52side_ex08` / `#f#` | 13×9 | 20 | E2 LV.40 / `-` | 8 | 3 | 10/99 | `3/7` / `0` / `0` | `spksum`×1 `(7,1)R`; `almytw`×3 `(2,5)U`, `(6,8)D`, `(1,10)L` | `ALL`: `env52`; `NORM`: `hidden_enable(normal)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(fstar)` | `klhz`, **`presaint@1`**, `klbm_2`, `kltwhp_2`, `klljs_2`, `klhjdd_2`, `kljbp_2`, **`presaint_now@1`[F]** |

### 2.2 全 22 条 `hiddenGroup` 动作清单

| 关卡 | `hiddenGroup` | Wave/Frag/Actions | Key（`count`, `preDelay`, `routeIndex`） | 说明 |
|---|---|---|---|---|
| `YW-EX-2` | `raid` (4★) | `w0f2a1`, `w0f2a2`（2 条） | `enemy_10218_klxl_2`（各 1, `pre=10s`, `route=19, 20`） | 突袭额外刷新 2 只“心诚则灵”香炉 |
| `YW-EX-7` | `norm` (普通) | `w0f0a0,2,4`, `w0f2a10,12,14,18,20,22`（9 条） | `enemy_10219_klhjdd_2`（各 1, `route=0,2,4,28,30,32,36,38,40`） | 普通难度戴罪空盔甲波次 |
| `YW-EX-7` | `raid` (4★) | `w0f0a1,3,5`, `w0f2a11,13,15,19,21,23`（9 条） | `enemy_10219_klhjdd_2`（各 1, `route=1,3,5,29,31,33,37,39,41`） | 突袭替换路径的戴罪空盔甲波次 |
| `YW-EX-8` | `normal` (普通) | `w0f0a4`（1 条） | `enemy_1594_presaint`（`lv=1`, 1, `pre=30s`, `route=4`） | 普通难度圣徒瓦列里奥（DB `lv=1`） |
| `YW-EX-8` | `fstar` (4★) | `w0f0a5`（1 条） | `enemy_1594_presaint_now`（`lv=1`, 1, `pre=30s`, `route=5`） | 突袭内联强化首领（`useDb:false`） |

### 2.3 活性源石 (`tile_infection`) 与特殊常规地块清单

| 关卡 | 坐标 `[row, col]` (`x, y`) | `tileKey` | 配置 (`height`/`buildable`/`passable`) | 黑板参数 |
|---|---|---|---|---|
| `YW-6` | `[5, 8]` `(8, 1)` | `tile_infection` | `LOWLAND / MELEE / ALL` | `damage=50`, `duration=3000`, `atk=0.5`, `attack_speed=50` |
| `YW-EX-4` | `[6, 3]` `(3, 1)` | `tile_infection` | `LOWLAND / ALL / ALL` | `damage=100`, `duration=300`, `atk=0.5`, `attack_speed=50`（4★ 被 `forbid` 禁部署） |
| `YW-EX-7` | `[5, 7]` `(7, 2)` | `tile_infection` | `LOWLAND / MELEE / ALL` | `damage=100`, `duration=300`, `atk=0.5`, `attack_speed=50` |

> 其余常规特殊地块：`tile_telin` / `tile_telout`（见 `YW-3, 4, 7, 8, EX-1, 2, 4, 7`）与 `tile_fence_bound`（围栏，见 `YW-1, 4, 7, EX-4, 7, 8`），引擎已原生支持。

---

## 3. 核心地形、环境与装置机制

### 3.1 塑能砖 (`tile_alchemy_road` / `tile_alchemy_wall`)、能量束与塑能力场 (`env_044_act52side`)

- **gamedata 配置**：
  - `tile_alchemy_road`（塑能砖·低地）：`heightType="LOWLAND"`, `buildableType="MELEE"`, `passableMask="ALL"`，描述「部署我方干员时，发出一道能量束」。
  - `tile_alchemy_wall`（塑能砖·高地）：`heightType="HIGHLAND"`, `buildableType="RANGED"`, `passableMask="FLY_ONLY"`，描述同上。
  - 环境词条：`env_system_new` 黑板仅有 `key="env_044_act52side"`（无额外关卡级数值覆盖）。
- **能量束 (Energy Beam) 发射与传播规则**：
  1. **发射源**：
     - 预置装置 `trap_338_almytw`（能量束发生台）沿自身预设朝向 `direction` 持续发射。
     - 部署于 `tile_alchemy_road` / `tile_alchemy_wall` 的我方干员沿部署朝向 `direction` 持续发射。
     - **中断条件**：干员撤退/被击倒，或受到 `enemy_10216_kltwhp` / `kltwhp_2`【迎宾】技能附带的专属晕眩时，**无法发出能量束**。
  2. **传播与阻断**：
     - 射线从发射源所在格 `(row, col)` 出发，沿四向基矢量 (`UP/DOWN/LEFT/RIGHT`) 逐格直线延伸至地图边界（**无固定 4 格长度上限**，由 `YW-6` 的 6–7 格、`YW-EX-6` 的 6–7 格、`YW-EX-8` 的 5–9 格地图几何实证）。
     - 若路径上存在处于活跃态（初始模式）的 `enemy_10215_klhjd` / `klhjd_2`（三曲足仪仗盾 / “永恒奔跑”仪仗盾），则能量束被其**阻断于其所在格**（其所在格及后方格子均不再受该束覆盖）。
- **塑能力场 (Alchemy Field) 闭合判定与效果**：
  1. **闭合判定**：多条活跃能量束在网格上围出闭合区域时，构成**塑能力场**。
     - 网格判定算法：将所有活跃能量束覆盖格标记为边界格；从地图外围四向泛洪（flood-fill）标记「外部开放格」；所有**无法到达外部的内部格**，**加上直接围成该闭合区域的边界能量束格本身**，共同构成「塑能力场」集合。
     - **PRTS 实证边界归属**：`忏悔香炉` PRTS 备注明确指出「`能量束发生台` 会被香炉选中计入塑能力场内总人数」，且 `YW-2`/`YW-TR-1` 敌人路线紧贴能量束边界格，证明**闭合环路上的边界格与发射源格均属于塑能力场**；未参与闭合的悬空光束尾段仅为能量束，不形成力场。
  2. **力场交互效果汇总**：
     - **塑能基质 (`enemy_10212_klhz`)**：每 `0.25s` 检测，若自身位于力场内或被力场内干员阻挡，立即死亡并令力场内所有干员回复 `2 SP`（`sp_gain_in_area=2`）。
     - **小型基质容器 (`klbm`, `klgn`, `kltwhp`)**：每 `0.25s` 检测，位于力场内后经 `0.5~1.5s` 随机延迟消耗 1 基质并强制自杀→触发 1s 重生进入失活模式（`klhjd` **不**在力场内流失基质）。
     - **大型基质容器 (`klxl`, `klhjdd`, `presaint`)**：位于力场内时每 `3.0s` 流失 1 个基质；`klhjdd` 额外获得 `attack_speed = -60`；`presaint` 位于力场内时天赋【绝罚】暂时失效（`kljbp` **不**在力场内流失基质）。
     - **所有基质容器**：位于力场内时**无法吸收**周围的实体化塑能基质。
     - **特殊技能联动**：`klgn` 普攻命中力场**内**目标时不触发 `x-5` 溅射；`klxl` 技能命中力场**内**目标时伤害由力场内所有角色类单位平摊；`kljbp` 在力场内瘫痪/死亡时释放的基质不召怪，改为令力场内所有干员回复 `2 × 消耗基质数` SP。

### 3.2 通用机制：基质容器 (`fireseedAbility` / `absorb_fireseed` / `over_fireseed`)

依据 PRTS `{{特殊机制|基质容器}}` 与 `enemy_database.json` 黑板：
- **吸收规则**：容器每 `0.25s`（首领 `presaint` 为 `0.1s`）扫描自身半径 `absorb_fireseed.range_radius = 0.7` 内的所有 `enemy_10212_klhz`（独立判定）。若容器未处于【瘫痪】、未处于重生、且未位于塑能力场内，则尝试强制击杀该 `klhz` 并使自身基质层数 `+1`。
- **两类容器分支**：
  1. **小型容器（1/1 · 不可超上限）** — `klbm`、`klgn`、`klhjd`、`kltwhp`（及 `_2` 与 `useDb:false` 变体）：
     - 满层（1/1）时无法继续吸收 `klhz`。
     - **初始模式**：被击倒时触发 `reborn.duration = 1.0s` 重生（满血，基质归 0），结束后进入**失活模式**。注：`useDb:false` 的 `init_stack_cnt=0` 变体登场即直接进入失活模式。
     - **失活模式**：`max_hp` 修正 `reborn_attr.max_hp = -0.4`（即 60% 最大生命），持有不可阻挡、自缚、失衡免疫、浮空免疫，无法攻击/被阻挡；停留 `suicide.interval = 500s` 后强制自杀；若在失活期间获得 1 个基质，立即触发 `reborn_default.duration = 1.0s` 主动重生（满血）回到初始模式。
  2. **大型容器（可超上限瘫痪）** — `klxl`(4/5)、`klhjdd`(4/6)、`kljbp`(1/8)、`presaint`(P1: 3/6, P2: 4/7)：
     - 达上限后仍可吸收基质；一旦超限（`stacks > max_stack_cnt`），该次基质不储存，立即进入**【瘫痪】**状态（Buff）：
       - 先获得短暂僵直（`klxl`/`kljbp` `0.66s`，`klhjdd` `0.5s`，`presaint` `0s`）期间不可阻挡+缴械+自缚；
       - 随后：① 清空基质（`kljbp` 触发释放结算）；② 获得 `over_fireseed.duration = 15.0s` 晕眩（可穿透首领常规晕眩免疫）；③ 15s 后结束【瘫痪】（`klxl`/`klhjdd`/`kljbp` 进入恢复模式，执行一次无伤害持续攻击后回到初始模式；`presaint` 直接恢复）。
     - 属性加成：每层基质提供 `ATK += fireseedAbility.atk`（直接加算）与物理/法术减伤 `fireseedAbility.damage_resistance × stacks`（上限按具体层数计算）。

### 3.3 全部 4 种地图装置 / 召唤物

| Key | 名称 | 阵营 / 实体 | 属性 (`HP/ATK/DEF/RES/cost`) | 范围 | 技能 & 黑板 / 机制 |
|---|---|---|---|---|---|
| `trap_338_almytw` | 能量束发生台 | 我方 / 装置 | `100 / 0 / 100 / 0 / 0` | `0-1` | 无技能；不可选中、不可阻挡、无敌、不死、孤立、不可手动撤退；沿预设朝向持续发射能量束（在塑能力场内会计入香炉分摊总人数但不受伤）。 |
| `trap_331_spksum` | 基质合成台 | 我方 / 装置 | `100 / 0 / 100 / 0 / 0` | `0-1` | `sktok_spksum_1`（手动触发，自动回复 `initSp=0, spCost=5, inc=1.0/s`）：`cost=12` DP、`cnt=3`、`enemy_key="enemy_10212_klhz"`。在最近可通行格中心 0.6 方形区随机位置以自动路径（指向最近保护目标）召唤 3 名 `klhz`；不可选中/不可阻挡/无敌。 |
| `trap_332_blkcan` | 不甘的火 | **敌方** / 默认 | `5000 / 0 / 300 / 0 / 0` | `0-1` | 无技能；由首领【报偿】在无单位目标格召唤；**使当前地块不可部署**；敌方阵营可被我方攻击击破；免疫晕眩/冻结/浮空/寒冷/沉默/沉睡；不计入歼灭数与漏怪扣血。 |
| `trap_001_crate` | 障碍物 | 我方 / 障碍物 | `100 / 0 / 0 / 0 / 5` (`blockCnt=3`) | 无 | 仅 `YW-EX-3` 手牌提供 15 个；阻挡地面路径并迫使敌人绕路，若完全封路则被敌人攻击破坏。 |

---

## 4. 全部敌人与首领规格（28 条 ID：10 组活动敌 + 2 组客串 + 1 首领 + 6 内联 `useDb:false`）

> 除特别注明外，`attackSpeed=100, hpRecoveryPerSec=0, spRecoveryPerSec=0, lifePointReduce=1, notCountInTotal=false, tauntLevel=0`；全部常规与精英活动敌 11 项异常免疫均为 `false`。

### 4.1 常规、精英与客串敌人

| ID | 名称 | 定位 / 攻击 / 射程 | HP | ATK | DEF | RES | 移速 | 攻间 | 重 | 容器 (`init/max`) | 核心黑板 & 机制摘要（`enemy_database.json` + PRTS） |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|
| `enemy_10212_klhz` | 塑能基质 | 普通 / 近战物理 / `-1` | 3000 | 300 | 300 | 50 | 0.9 | 1.8 | 0 | — | `sp_gain_in_area=2, sp_gain_outside_area=2`。每 0.25s 检测位于力场内或被力场内干员阻挡即死亡并为力场内全体干员 +2 SP；场外被干员击杀时为击杀者 +2 SP。 |
| `enemy_10213_klbm` / `_2` | 远航灯 / “远海遗声”灯 | 普通 / 不攻击 / `-1` | 3500 / 4500 | 100 | 80 / 100 | 10 | 0.7 | 1.0 | 0 | `1/1` (不可超限) | 不可阻挡；力场内 `0.5~1.5s` 延迟失活；击倒→1s 重生→失活(`max_hp -40%`, `500s` 自杀)。 |
| `enemy_10214_klgn` / `_2` | 训练用手弩 / “驯服大海”弩 | 普通 / 远程物理 / `2.0` | 5500 / 6500 | 320 / 450 | 120 / 150 | 10 | 0.8 | 2.5 | 0 | `1/1` (不可超限) | 不对空；普攻命中**力场外**目标时，对目标周围 `x-5`（除目标外）所有我方单位造成 100% ATK 无途径物理溅射（可对空、无视迷彩）；力场内 `0.5~1.5s` 延迟失活。 |
| `enemy_10215_klhjd` / `_2` | 三曲足仪仗盾 / “永恒奔跑”仪仗盾 | 精英 / 近战物理 / `-1` | 8000 / 10000 | 800 / 930 | 700 / 900 | 10 | 0.7 | 2.5 | 5 | `1/1` (不可超限) | **占用阻挡数 2**；**阻挡自身所在格的能量束**；初始模式失衡免疫；**不在力场内流失基质**（无 `enemy_enter_alchemy_area` 键）。 |
| `enemy_10216_kltwhp` / `_2` | 迎宾花瓶 / “千帆来朝”花瓶 | 普通 / 远程物理 / `2.5` | 7500 / 9500 | 660 / 760 | 300 / 400 | 10 | 0.5 | 3.0 | 3 | `1/1` (不可超限) | 技能 `Lasso`(`init=0, cd=30`, `hit_duration=10, atk_scale=0.5`)：锁定非飞行目标持续施法至多 10s，每秒 50% ATK 物理伤害并附加持续晕眩（技能结束解除，**期间无法发出能量束**），受沉默立即打断；力场内 `0.5~1.5s` 延迟失活。 |
| `enemy_10217_klljs` / `_2` | 禁术学徒 / 老练禁术学徒 | 普通 / 远程法术 / `2.5` | 9000 / 10500 | 420 / 480 | 240 / 290 | 60 | 0.5 | 3.5 | 3 | — | 技能 `summon_fireseed`(`init=10, cd=20`, `cnt=1, max_target=1`；**`YW-EX-5` 突袭 `cd×0.5=10`**)：令攻击范围内最近 1 名不在力场、未满层、未瘫痪的容器 +1 基质；若无合法目标则在最近可通行格 1.0 方形区随机位置召唤 1 名 `klhz`。 |
| `enemy_10218_klxl` / `_2` | 忏悔香炉 / “心诚则灵”香炉 | 精英 / 远程法术 / `2.5` | 12000 / 14000 | 420 / 520 | 550 / 700 | 60 | 0.5 | 7.0 | 5 | `4/5` (超限瘫痪) | 力场内每 3s 失 1 基质；超限僵直 0.66s → 15s 瘫痪晕眩 → 恢复模式。技能 `cost_fireseed`(`init=0, cd=0`, `base_atk_scale=2, hit_duration=8`)：需 ≥1 基质，消耗 1 基质锁定非飞行目标持续 8s（期间沉默免疫），每秒结算：目标在力场外则受 200% ATK 法伤；在力场内则由该力场内所有角色类单位（含 `almytw`）计入总人数 `N`，对所有默认实体我方单位（无视迷彩）造成 `200%/N` 无途径法伤。 |
| `enemy_10219_klhjdd` / `_2` | 空盔甲 / 戴罪空盔甲 | 精英 / 近战物理 / `-1` | 18000 / 21000 | 850 / 1050 | 950 / 1150 | 10 | 0.6 | 3.5 | 5 | `4/6` (超限瘫痪；`EX-6` 4★ `6/8`) | 每层基质 `ATK +180/+200`、减伤 `15%×层`；可对周围 `x-5`（4 格）发动近战物理攻击（不对空）；力场内 `attack_speed -60` 且每 3s 失 1 基质；超限僵直 0.5s → 15s 瘫痪晕眩 → 恢复模式。 |
| `enemy_10220_kljbp` / `_2` | 炼金术师净手盆 / “至伟之术”净手盆 | 精英 / 近战物理 / `-1` | 48000 / 58000 | 1700 / 2100 | 240 / 320 | 50 | 0.3 | 6.0 | 5 | `1/8` (超限瘫痪；`EX-6` 4★ `3/10`) | 每层基质 `ATK +100`、减伤 `10%×层`；每受 `kljbp_t.atk_cnt=5` 次伤害/生命流失 +1 基质（瘫痪时不储存）；**不在力场内流失基质**；超限瘫痪（0.66s 僵直后）或受致命伤时释放所有基质：力场内令所有干员回复 `2×层数` SP，力场外 0.7s 内随机召唤等量 `klhz`。 |
| `enemy_1147_dshond` / `_2` | 壳海狂奔者 / 富营养的狂奔者 | 普通 / 近战物理 / `0` | 3000 / 4000 | 280 / 340 | 0 | 20 | 1.9 | 1.3 | 0 | — | 客串白板高移速近战（`YW-1, 2, 5, EX-2`）。 |
| `enemy_1433_dsbasi` / `_2` | 单核掠食者 / 异光体掠食者 | 普通 / 近战物理 / `-1` | 4300 / 5700 | 280 / 350 | 0 | 10 | 1.6 | 1.1 | 0 | — | 客串白板近战（`YW-6, 7, 8, EX-5`）。 |

### 4.2 首领：圣徒瓦列里奥 (`enemy_1594_presaint` `lv=0/1` & `enemy_1594_presaint_now` 突袭内联)

- **基础共性**：`levelType=BOSS`, `applyWay=MELEE`, `motion=WALK`, `rangeRadius=2.5`, `moveSpeed=0.35`, `baseAttackTime=2.5`, `massLevel=10`, `lifePointReduce=2`, `spData.spType=INCREASE_WHEN_ATTACK (inc=1)`；免疫 `silence, sleep, frozen, levitate`（**非瘫痪态持有条件晕眩免疫**，瘫痪时可被 15s 晕眩）；吸收 `klhz` 扫描间隔为 **`0.1s`**（非 0.25s），半径 `0.7`；力场内每 `3.0s` 流失 1 基质。
- **三档数值对照**：

| 字段 / 技能黑板 | `lv=0` (`YW-8`) | `lv=1` (`YW-EX-8` 普通) | `presaint_now` (`YW-EX-8` 突袭 `useDb:false`，**再叠 4★ `1.2×` 乘区**) |
|---|---|---|---|
| 基础属性 `HP / ATK / DEF / RES` | `90000 / 650 / 1700 / 20` | `120000 / 850 / 2000 / 20` | `130000 / 1150 / 2000 / 20` |
| 基质加成 `atk` / `damage_resistance` | `+100` / `12%` 每层 | `+130` / `12%` 每层 | `+130` / `12%` 每层 |
| 容器容量 P1 / P2 | `3/6` / `4/7`（超限 `15s` 瘫痪） | `3/6` / `4/7`（超限 `15s` 瘫痪） | `3/6` / `4/7`（超限 `15s` 瘫痪） |
| 转阶段 `Reborn` (`dur=10s, invi=10s`) | `max_hp +25000, def -700, res +40` | `max_hp +35000, def -600, res +40` | `max_hp +35000, def -600, res +40` |
| 天赋【绝罚】`boom_area_1` (P1, `r=3.0`) | `atk_scale=0.6`, 灼烧 `200` 法伤 + `50` 灼燃/s (`10s`) | `atk_scale=0.7`, `300` 法伤 + `60` 灼燃/s (`10s`) | `atk_scale=0.7`, `300` 法伤 + `60` 灼燃/s (`10s`) |
| 天赋【绝罚】`boom_area_2` (P2, `r=3.5`) | `atk_scale=0.8`, 灼烧 `200` 法伤 + `50` 灼燃/s (`10s`) | `atk_scale=0.8`, `300` 法伤 + `60` 灼燃/s (`10s`) | `atk_scale=0.8`, `300` 法伤 + `60` 灼燃/s (`10s`) |
| P2 普攻 & 内圈光环 `fire_area` (`r=1.25`) | 普攻法伤+`20% ATK` 灼燃；光环 `200` 法伤+`50` 灼燃/s | 普攻法伤+`20% ATK` 灼燃；光环 `300` 法伤+`60` 灼燃/s | 普攻法伤+`20% ATK` 灼燃；光环 `300` 法伤+`60` 灼燃/s |
| 技能 `FireSeed_Headshot_1` (P1【审判】) | `sp=5`, `dur=3s`, `init_times=3`, `atk_scale=1.3`, 范围 `1-1` | `sp=4`, `dur=3s`, `init_times=3`, `atk_scale=1.5`, 范围 `1-1` | `sp=4`, `dur=3s`, `init_times=3`, `atk_scale=1.5`, 范围 `1-1` |
| 技能 `FireSeed_Headshot_2` (P2【审判】) | `sp=4`, `dur=3s`, `init_times=3`, `atk_scale=1.0`, 范围 `3-2` | `sp=3`, `dur=3s`, `init_times=3`, `atk_scale=1.1`, 范围 `3-2` | `sp=3`, `dur=3s`, `init_times=3`, `atk_scale=**1.5**`, 范围 `3-2` |
| 技能 `Shootgun_1` (P1【报偿】) | `init=60, cd=60`, `max_cnt=2, dur=5, stun=5, atk_scale=1.0` | `init=50, cd=50`, `max_cnt=2, dur=5, stun=5, atk_scale=1.3` | `init=**40**, cd=**35**`, `max_cnt=2, dur=5, stun=5, atk_scale=1.3` |
| 技能 `Shootgun_2` (P2【报偿】) | `init=50, cd=50`, `max_cnt=3, dur=5, stun=5, atk_scale=1.0` | `init=45, cd=45`, `max_cnt=3, dur=5, stun=5, atk_scale=1.3` | `init=**30**, cd=**25**`, `max_cnt=3, dur=5, stun=5, atk_scale=1.3` |

- **首领技能与天赋细则**：
  1. **【审判】(`FireSeed_Headshot_1/2`)**：受击/攻回 SP（`INCREASE_WHEN_ATTACK`，每次普攻 +1 SP），当面向移动方向的 `1-1`（`[(0,0),(0,1)]`）或 `3-2`（`[(0,0),(0,1),(0,2),(0,3)]`）内存在我方单位时触发；蓄力 3s 后对范围内所有我方单位造成 `floor(3 + stacks/2)` 次近战物理连击（不因丢失目标中断）。
  2. **【报偿】(`Shootgun_1/2`)**：攻击半径 `2.5` 内存在我方单位时触发，选至多 `max_cnt` 个目标（优先级：**阻挡自身 > 位于激活塑能砖发出能量束的干员 > 最近我方单位**），锁定其所在格（可重叠锁定），蓄力 5s 后各发射 1 枚弹道，对落点半径 `1.2` 内所有我方单位（无视迷彩）造成 `atk_scale` 物理伤害 + `5s` 晕眩；落地 `0.2s` 后若该格无部署单位（且非侵入点/保护目标）则召唤 1 个 1 级 `trap_332_blkcan`（不甘的火）。
  3. **【绝罚】(`boom_area_1/2`)**：半径 `3.0`/`3.5` 内有我方干员因击倒或撤退离场时（自身不在塑能力场且非重生态）：① 为攻击范围内至多 256 名在场外、未满层、未瘫痪的容器敌各 +1 基质；② 对该干员周围 `x-5` 内所有我方单位造成 `atk_scale` 无途径法术溅射；③ 在该 `x-5` 全部 5 格留下持续 `10s` 的 1×1 燃烧区域（每秒 `200/300` 预计算法伤 + 造成伤害后 `50/60` 灼燃损伤，不叠加）。
  4. **转阶段 (`Reborn`)**：首次致命伤触发 10s 重生（满血，释放当前波次），结束时进入 P2：容器重设为 `4/7`、SP `-999`、属性叠加 `Reborn.*`、获得 `10s` 无敌。

---

## 5. 全部 6 处 `useDb:false` 内联敌人清单

> `act52side` 无 `useDb:true` 的局部覆写，全部 6 处定制条目均为 `useDb:false` 完整内联定义：

| # | 关卡 JSON | 敌人 ID `@lvl` | `prefabKey` | 与 DB 原版的核心差异 |
|---:|---|---|---|---|
| 1 | `level_act52side_01` | `enemy_10214_klgn_a@0` | `enemy_10214_klgn` | `fireseedAbility.init_stack_cnt=0`（登场即入失活模式，其余同 `klgn`） |
| 2 | `level_act52side_04` | `enemy_10213_klbm_a@0` | `enemy_10213_klbm` | `fireseedAbility.init_stack_cnt=0`（登场即入失活模式，其余同 `klbm`） |
| 3 | `level_act52side_ex02` | `enemy_10213_klbm_2_2@0` | `enemy_10213_klbm_2` | `fireseedAbility.init_stack_cnt=0`（登场即入失活模式，其余同 `klbm_2`） |
| 4 | `level_act52side_ex04` | `enemy_10216_kltwhp_2_2@0` | `enemy_10216_kltwhp_2` | `fireseedAbility.init_stack_cnt=0` 且 **`skills=null`**（登场即失活，且无 `Lasso` 技能） |
| 5 | `level_act52side_ex05` | `enemy_10215_klhjd_2_a@0` | `enemy_10215_klhjd_2` | `fireseedAbility.init_stack_cnt=0`（登场即入失活模式，其余同 `klhjd_2`） |
| 6 | `level_act52side_ex08` | `enemy_1594_presaint_now@1` | `enemy_1594_presaint` | 突袭强化首领：`HP=130000, ATK=1150`，`FireSeed_Headshot_2.atk_scale=1.5`，`Shootgun_1(40/35)`，`Shootgun_2(30/25)` |

---

## 6. `activity_plugin_ext.go` 零冲突插件精确映射与缺失引擎钩子清单

### 6.1 已有钩子直接映射（`rios-sim/enemy_act52side.go` + `rios-sim/mech/act52side.go`）

| `activity_plugin_ext.go` 接口 / 注册点 | `act52side` 职责分配 |
|---|---|
| `registerActivityMechSpecBuilder("act52side", ...)` | 检测 `env_system_new(key="env_044_act52side")`；产出 `mech.Act52AlchemyID` (`"act52side.alchemy"`) 配置：全部 `tile_alchemy_road`/`tile_alchemy_wall` 坐标、预置 `trap_338_almytw` 与 `trap_331_spksum` 坐标与朝向、解析 `YW-EX-5` `enemy_skill_cd_mul` 与 `YW-EX-6` `enemy_talent_blackb_add`（当前 `stagemul.go` 未解析这两条 rune）、以及 6 个 `useDb:false` 内联模板。 |
| `ActivityBattleStarter.OnBattleStart` | 在 `simCtx.customAct["act52side"]` 初始化 `act52CtxState`：塑能砖集合、发生台列表、基质合成台状态、活跃能量束与塑能力场缓存、首领【绝罚】1×1 燃烧区列表、`trap_332_blkcan` 占格表。 |
| `ActivityEnemyInitializer.OnEnemyInit` | 在 `e.customAct["act52side"]` 初始化 `act52EnemyState`：解析 `prefabKey`/基类、容器 `init/max`（叠 `EX-6` `talent_bb_add`）、`klbm` 设 `e.spec.Unblockable=true`、`init_stack_cnt==0` 立即切失活模式（`max_hp×0.6`, `Unblockable=true`, 自缚）、`klljs` 技能 CD 叠 `EX-5` `skill_cd_mul`、首领 P1/P2 全套参数。 |
| `ActivityOperatorDeployHook.OnOperatorDeploy` | 若干员部署在 `tile_alchemy_*` 上，登记能量束发射源并标记重算能量束与塑能力场。 |
| `ActivityEnemyTicker.TickEnemies` | ① 动态重算能量束（剔除 `kltwhp` Lasso 晕眩源、`klhjd` 阻断格）与塑能力场（外围 4 邻域 flood-fill 求闭合区 + 边界格）；② `klhz` `0.25s` 力场/阻挡吸收入池（+2 SP）；③ 容器 `0.25s`/`0.1s` 半径 `0.7` 吸收 `klhz`；④ 小容器力场 `0.5~1.5s` 延迟失活与 `500s` 自杀；⑤ 大容器力场 `3s` 失基质、瘫痪僵直/15s 晕眩/恢复模式状态机；⑥ `klljs` 召唤/充能、`kltwhp` Lasso 持续施法（沉默打断）、`klxl` 分摊持续施法；⑦ 首领重生转阶段、P2 `fire_area` 光环、【绝罚】燃烧区每秒结算、【报偿】蓄力发射与 `0.2s` 后召唤 `trap_332_blkcan`、【审判】蓄力多连击。 |
| `ActivityEnemyAspdModifier.EnemyAspdDelta` | `klhjdd` / `klhjdd_2` 处于塑能力场内时返回 `-60`。 |
| `ActivityEnemyAttackOverride.OnEnemyAttack` | ① `klhjdd` 在 `x-5` 四格范围内主动近战出手；② `presaint` P2 普攻覆写为法术伤害 + `20% ATK` 灼燃损伤 + `+1 SP`（P1 普攻同样 `+1 SP`）；③ 失活/瘫痪/恢复模式/引导技能期间接管普攻。 |
| `ActivityEnemyAttackHitHook.OnEnemyAttackHit` | `klgn` / `klgn_2` 命中不在激活塑能力场内的目标时，对目标周围 `x-5`（除主目标外）所有我方单位造成 `100% ATK` 物理溅射。 |
| `ActivityEnemyDamageFilter.FilterEnemyDamage` | ① 记录 `lastAttacker = src`（供 `klhz` 场外击杀回 SP 使用）；② 按 `fireseedAbility.damage_resistance × stacks` 减免物/法伤；③ `kljbp` 计数受击次数（每 5 次 +1 基质，超限触发瘫痪）；④ 拦截小型容器与首领 P1 致命伤，切入 `1s`/`10s` 重生而不死亡。 |
| `ActivityEnemyDeathHook.OnEnemyDeath` | ① `klhz` 场内死亡令力场全体干员 +2 SP，场外死亡令 `lastAttacker` +2 SP；② `kljbp` 致命死亡时释放全部基质（力场内回 SP / 场外召 `klhz`）。 |

### 6.2 需补充的引擎钩子与能力缺口（明确标记）

按优先级列出 `rios-sim` 当前缺失、无法纯靠现有 `activity_plugin_ext.go` 零误差表达的 **6 项引擎能力**：

1. **【P0·缺失钩子】`ActivityEnemyAtkModifier`（敌人动态加算攻击力）**：
   - **需求**：`klhjdd` (`+180/+200 × 层`)、`kljbp` (`+100 × 层`)、`presaint` (`+100/+130 × 层`) 的基质加成均为**防御计算前的直接加算 ATK**。现有 `ActivityEnemyDamageScaler` 仅提供最终乘法缩放，无法等价替代；需在 `element_sim.go` 的 `(e *enemy) atk()` 中接入 `dispatchActivityEnemyAtkDelta(e)`（或由引擎暴露 `e.atkDelta`）。
2. **【P0·缺失能力】我方干员承受元素损伤与灼燃爆发 (`operator` 侧 Burning Elemental Damage)**：
   - **需求**：`element_sim.go` 目前仅实现敌方承受元素损伤，尚未实现干员承受首领 `presaint` P2 普攻（`20% ATK` 灼燃）、`fire_area`（`50/60`/s）与【绝罚】燃烧区（`50/60`/s）的灼燃累计（满 `1000` 触发 10s 法抗 `-20` + `1200` 法伤爆发）。
3. **【P0·缺失钩子】`ActivityOperatorExitHook`（干员击倒/撤退瞬时回调）**：
   - **需求**：首领天赋【绝罚】要求在半径 `3.0/3.5` 内干员死亡或撤退的**当帧**触发（加周围容器基质 + `x-5` 法伤溅射 + 留 10s 燃烧区），且能量束需在干员离场瞬间断开。虽可在 `TickEnemies` 轮询 `op.alive` 差分作临时替代，但正式接入 `OnOperatorExit(op, reason, ctx, t)` 可消除半帧延迟与撤退/击倒区分歧义。
4. **【P1·缺失能力】敌人占用多格阻挡数 (`BlockConsume = 2`)**：
   - **需求**：`enemy_10215_klhjd` / `klhjd_2` 占用 **2 点阻挡数**；当前 `sim.go:1173` 与 `updateBlocking` 按 `len(o.blocking) < limit` 固定每敌占 1 阻挡，需引入 `e.spec.BlockConsume`（默认 1，仪仗盾设为 2）或 `ActivityEnemyBlockCost`。
5. **【P1·缺失能力】预置地图装置手动技能调度 (`trap_331_spksum` 基质合成台)**：
   - **需求**：`YW-5, 7, 8, EX-2, 7, 8` 含预置 `trap_331_spksum`，玩家可在战术计划中指定时刻 `t` 消耗 `12 DP + 5 SP` 手动触发生成 3 名 `klhz`；当前 `Plan` / `DeployRow` 仅支持干员/手牌装置部署与干员技能，需扩展预置装置技能指令（或借助 `ActivityTrapDeployer` 虚拟命令槽位）。
6. **【P1·缺失能力】动态禁部署格校验 (`trap_332_blkcan` 不甘的火) 与路障动态重寻路 (`trap_001_crate` @ `YW-EX-3`)**：
   - **需求**：① `trap_332_blkcan` 存活期间需阻止我方在同格部署（现有 `OnOperatorDeploy` 位于部署之后，需 `ActivityDeployValidator` 或在部署前检查禁部署格，并允许将其作为可被我方攻击的敌方静态实体生成）；② `YW-EX-3` 的 15 个 `trap_001_crate` 需在部署/被毁时触发地面敌人动态重寻路。
