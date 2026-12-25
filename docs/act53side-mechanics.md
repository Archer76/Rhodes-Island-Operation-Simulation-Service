# SideStory「直到大地变成一颗酸橙」(`act53side` / `TO`) 双源权威机制规格与插件映射

- **创建日期**: 2026-12-12
- **最后更新日期**: 2026-12-12
- **取证范围**:
  1. 本地 `gamedata`：`stage_table.json`、`character_table.json`、`skill_table.json`、`range_table.json`、`enemy_database.json`、以及 `data/gamedata/map.ark-nights.com/levels/activities/act53side/` 下全部 25 个关卡 JSON。
  2. 本地 `data/enemydb.sqlite`（PRTS 结构化敌人库，全部 24 条活动敌人 100% 命中）。
  3. PRTS Wiki 在线抓取（5 个 HTTP 200 页面，含 `manifest.json` 哈希校验）。
- **仓外临时取证缓存**: `D:/home/DSH/ak-tactic-worklog/act53side-audit`（完整保留，未删除）
- **说明**: 本文档为纯只读机制审计与 Go 插件实现规格，未改动任何 `.go` / `data/` 文件；PRTS 与 `gamedata` 差异均分来源如实记录。

---

## 1. PRTS 权威抓取清单（5 页 HTTP 200）

> 注：`兔子洞出口` 与 `隐蔽的兔子洞出口` 在 PRTS 均重定向至 `兔子洞入口`（rev `449588`），三者完整记载于同页。

| # | Slug | PRTS 页面标题 | URL | Revision | SHA256 | Bytes |
|---:|---|---|---|---:|---|---:|
| 1 | `event` | SideStory「直到大地变成一颗酸橙」 | https://prts.wiki/w/%E7%9B%B4%E5%88%B0%E5%A4%A7%E5%9C%B0%E5%8F%98%E6%88%90%E4%B8%80%E9%A2%97%E9%85%B8%E6%A9%99 | 446979 | `614af8d7dad4c005b1d7c0fae185fd55f10b59719e44023e714a300d330806a6` | 688785 |
| 2 | `tile_in` | 兔子洞入口 | https://prts.wiki/w/%E5%85%94%E5%AD%90%E6%B4%9E%E5%85%A5%E5%8F%A3 | 449588 | `5cd0a38d86ff2b0ee3cf34e4755a3dafc60bc268d5f770ff2cbecb1b44303676` | 114000 |
| 3 | `tile_out1` | 兔子洞出口（→ 兔子洞入口） | https://prts.wiki/w/%E5%85%94%E5%AD%90%E6%B4%9E%E5%87%BA%E5%8F%A3 | 449588 | `fa04c0577437bfe8b87ee340e69dfed3935d590d3205f56419eb2741b56f89ab` | 114457 |
| 4 | `tile_out2` | 隐蔽的兔子洞出口（→ 兔子洞入口） | https://prts.wiki/w/%E9%9A%90%E8%94%BD%E7%9A%84%E5%85%94%E5%AD%90%E6%B4%9E%E5%87%BA%E5%8F%A3 | 449588 | `ee87bba45bd69c0252fa120d519befe3e57bdbe3a82345e699d552fb4506bbff` | 114510 |
| 5 | `trap_agmbox` | 邮箱 | https://prts.wiki/w/%E9%82%AE%E7%AE%B1 | 447352 | `a6d8048f80f8d1aa73c187c1009318ce16ba7e7ab784127b902573b0d7a577d0` | 89675 |

---

## 2. 活动与关卡全览（37 战斗档位 + 3 剧情关；25 个关卡 JSON）

`stage_table.json` 共收录 40 个 `act53side_*` 条目：
- **纯剧情关（3 个）**：`TO-ST-1`（一封想写的信）、`TO-ST-2`（糖纸星星）、`TO-ST-3`（祝好 终途的我），均 `isStoryOnly=true, levelId=null, apCost=0`。
- **战斗关（25 个关卡 JSON，对应 37 个战斗档位）**：`TO-TR-1`（1）、`TO-1..9`（9）、`TO-P-1..2`（2，特殊教学/趣味关，无邮箱）、`TO-EX-1..8` 普通/突袭（16）、`TO-S-1..4` 普通/突袭（8）、`TO-MO-1`（1，剿灭风高难关：`lim=9, lp=10, cost=50/999, costIncreaseTime=99999` 禁用自然回费）。
- **全局特征**：本活动**不使用 `env_system_new`**；除 `TO-P-1/2` 外全部 23 个战斗关均预置 1 个 `trap_334_agmbox`（邮箱），并通过 `char_skill_cd_add(char="trap_334_agmbox", value=...)` 调整其满载所需信件数（基础 `spCost=3 + value`）。全部 24 个敌人均 `useDb=true`（无 `useDb:false` 内联敌），含 9 处 `overwrittenData`、23 条 `hiddenGroup` 动作与 18 个 `branches` 文件（15 处 `rabbit_hole_route` + 3 处 `agbmes_branch`）。

### 2.1 全战斗关卡档位参数表

> 简写：`rh(in/o1/o2)`=`tile_rabbithole_in_1` / `out_1` / `out_2` 格数；`hole`=`tile_hole` 格数；`box(lv,sp)`=预置 `trap_334_agmbox` 的等级与满载 SP（`3 + char_skill_cd_add`）；`br`=`branches` 名。

| 代号 | 难度 | 关卡名 | `stageId` | 尺寸 | AP | `lim/lp/cost` | `rh(in/o1/o2)` / `hole` | `box(lv,sp)` / 手牌 | Runes（不含邮箱 SP 项） | `br` | 登场敌人（简写） |
|---|---|---|---|---|---:|---|---|---|---|---|---|
| TO-TR-1 | NORM | 写临行的迷惘 | `act53side_tr01` | 12×6 | 0 | `9/3/10` | `1/1/1` / 0 | `(1, 2)` | — | `rh` | `aglina, agpack, agporc` |
| TO-1 | NORM | 收信地：终点 | `act53side_01` | 12×8 | 9 | `8/3/10` | `0/0/0` / 0 | `(1, 5)` | — | — | `agporc, agpack, aglina` |
| TO-2 | NORM | 记新友的混乱 | `act53side_02` | 11×8 | 9 | `8/3/0` | `1/1/1` / 0 | `(1, 5)` | — | `rh` | `agporc, agtski, agtrac, agpack, aglina` |
| TO-3 | NORM | 露营奇“叽” | `act53side_03` | 12×8 | 9 | `8/3/0` | `0/0/0` / 0 | `(1, 5)` | — | — | `agmess, agpack, aglina, agporc, agtski*, agtrac` |
| TO-4 | NORM | 谷里升起太阳 | `act53side_04` | 13×7 | 12 | `8/3/15` | `2/2/1` / 5 | `(1, 5)` | — | `rh` | `agporc, agpbus, agpack, aglina` |
| TO-5 | NORM | 勇敢的短耳朵 | `act53side_05` | 10×7 | 12 | `8/3/10` | `1/0/1` / 0 | `(1, 5)` | — | `rh` | `agporc, agpbus, agprnk, agbomb, agpack, aglina` |
| TO-6 | NORM | 最难坦诚 | `act53side_06` | 12×8 | 12 | `8/3/10` | `5/0/3` / 1 | `(1, 5)` | — | `rh` | `aglina, agpack, agporc, agball, agmess` |
| TO-7 | NORM | 谎言的重量 | `act53side_07` | 11×9 | 21 | `8/3/10` | `6/2/1` / 3 | `(1, 5)` | — | `rh` | `agporc, agtski, agtrac, agactr, agpack, aglina` |
| TO-8 | NORM | 以决心做邮戳 | `act53side_08` | 12×9 | 21 | `8/3/15` | `4/3/2` / 0 | `(1, 5)` | — | `rh` | `agporc, agpack, aglina, agactr, agkiro` |
| TO-9 | NORM | 绘我们的黎明 | `act53side_09` | 15×11 | 21 | `8/3/0` | `0/0/0` / 0 | `(1, 63)` | — | `boss` | `agpack, aglina, agmess, agporc, agactr, agbmes@0*, agball, agbmal@0, agbbms@0` |
| TO-P-1 | NORM | 冒昧的请求 | `act53side_sp01` | 10×7 | 0 | `8/3/10` | `0/0/0` / 3 | 无 | — | — | `agmess_2` |
| TO-P-2 | NORM | 信使的素养 | `act53side_sp02` | 11×7 | 0 | `8/3/30` | `0/0/0` / 0 | 无 | — | — | `agbomb, agprnk, agpbus, agprnk_2` |
| TO-EX-1 | N / 4★ | 电影防沉迷 | `act53side_ex01` | 11×8 | 10 | `8/3/10` | `0/0/0` / 4 (+2 `bigforce`) | `(1, 6)` | `4★`: `lp=1`, `char_atk×0.7`, `mul(1.2,1.2,1.2)` | — | `agpack, aglina*, agporc_2, agball_2*, agactr_2` |
| TO-EX-2 | N / 4★ | 邮包流水线 | `act53side_ex02` | 13×9 | 10 | `8/3/10` | `2/5/2` / 6 | `(1, 6)` | `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden(fstar)` | `rh` | `aglina, agporc, agkiro_2, agball_2, agactr_2, agprnk_2, agbomb, agmess_2, agpack` |
| TO-EX-3 | N / 4★ | 地下捉迷藏 | `act53side_ex03` | 13×11 | 15 | `8/3/10` | `8/4/8` / 0 (+4/2 tel) | `(1, 6)` | `4★`: `lp=1`, `mul(atk=1.2,def=1.2,hp=1.5,ms=1.5)` | `rh` | `aglina, agpack, agporc_2, agprnk_2, agball_2, agactr_2, agbomb@1` |
| TO-EX-4 | N / 4★ | 处处是一撮毛 | `act53side_ex04` | 13×9 | 15 | `8/3/10` | `0/0/0` / 0 | `(1, 6)` | `4★`: `lp=1`, `mul(1.1,1.2,1.2)`, `hidden(raid)` | — | `agpack, aglina, agmess_2, agactr_2, agprnk_2, agkiro_2, agbomb@1` |
| TO-EX-5 | N / 4★ | “勒柄嘘混” | `act53side_ex05` | 12×8 | 15 | `8/3/15` | `1/5/3` / 0 | `(1, 10)` | `4★`: `lp=1`, `placable_char_num-2` | `rh` | `agpack, aglina, agprnk_2, agbomb, agporc_2, agactr_2, agpbus_2` |
| TO-EX-6 | N / 4★ | 信使？术师！ | `act53side_ex06` | 14×8 | 15 | `8/3/10` | `0/0/0` / 14 | **`(3, 26)`** | `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `agpack: talent_bb_max(1.damage_cnt=10), max_sp+5` | `rh`(空) | `agball_2, aglina*, agactr_2, agpack*, agpbus_2` |
| TO-EX-7 | N / 4★ | 卡特斯三个窝 | `act53side_ex07` | 15×11 | 20 | `8/3/10` | `1/3/2` / 0 | `(1, 6)` / `crate`×10 | `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden(bus)` | `rh` | `aglina, agpack, agporc_2, agball_2, agactr_2, agprnk_2, agbomb, agkiro_2, agpbus_2` |
| TO-EX-8 | N / 4★ | 有袋鼷兽奇遇 | `act53side_ex08` | 15×10 | 20 | `8/3/0` | `0/0/0` / 0 | `(1, 63)` | `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `agbmes: Bomb.interval-0.5, fly_duration+10` | `boss` | `agpack, aglina, agbmes@1, agbbms@1, agbmal@0, agporc_2, agmess_2, agprnk_2, agbomb, agactr_2, agkiro_2, agtski_2*, agball_2, agtrac_2` |
| TO-S-1 | N / 4★ | 邮箱保卫战 | `act53side_s01` | 15×10 | 15 | `8/3/10` | `2/0/1` / 1 (+1 tel) | `(1, 10)` | `ALL`: `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `agactr_2: weight+3, Aura.def+800` | `rh` | `aglina, agpack, agporc_2, agball_2, agactr_2, agtski_2*, agtrac_2` |
| TO-S-2 | N / 4★ | 通行新选择 | `act53side_s02` | 12×9 | 15 | `8/3/10` | `0/0/0` / 31 | `(1, 10)` | `ALL`: `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `forbid('(7,5)\|(7,9)\|(4,3)')` | — | `agmess_2, agpbus_2, agkiro_2, agpack, aglina` |
| TO-S-3 | N / 4★ | 交通管理员 | `act53side_s03` | 14×9 | 20 | `8/3/10` | `1/2/1` / 0 | `(1, 10)` | `ALL`: `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden(fstar)` | `rh` | `aglina, agpack, agporc_2, agball_2, agactr_2, agmess_2, agpbus_2, agkiro_2` |
| TO-S-4 | N / 4★ | “家族聚会” | `act53side_s04` | 15×10 | 20 | `9/3/10` | `0/0/0` / 0 | `(1, 20)` | `ALL`: `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.1,1.2,1.2)`, `forbid('(5,4)\|(5,6)\|(5,8)')` | `boss` | `aglina, agpack, agporc_2, agball_2, agactr_2, agkiro_2, agbmes@2, agbmal@2, agbbms@2, agmess_2*` |
| TO-MO-1 | NORM | 大涌泉镇盛宴 | `act53side_mo01` | 13×10 | 0 | `9/10/50` (`inc=99999`) | `5/1/16` / 2 | `(1, 10)` | — | `rh` | 除 Boss 外全部 19 种常规/精英/信使/信件 |

### 2.2 全 23 条 `hiddenGroup` 动作清单

| 关卡 | `hiddenGroup` (均 4★) | 条数 | 召唤敌人 & 关键参数 |
|---|---|---:|---|
| `TO-EX-2` | `fstar` | 3 | `w0f1a12..14`: `enemy_10230_agkiro_2` ×3 (`pre=0`, `route=13..15`) |
| `TO-EX-4` | `raid` | 5 | `w0f0a25,26,31,55,60`: `enemy_10230_agkiro_2` ×5 (`pre=3/185`, `route=25,26,31,55,60`) |
| `TO-EX-7` | `bus` | 10 | `w0f2a11..13`, `w0f3a9..12`, `w0f4a4..6`: `enemy_10225_agpbus_2` ×10 (`pre=15`) |
| `TO-S-3` | `fstar` | 5 | `w0f2a9,10,17..19`: `enemy_10228_agball_2` ×5 (`pre=25,28,105`) |

---

## 3. 核心地形、装置与中立单位机制

### 3.1 兔子洞系统 (`tile_rabbithole_in_1` / `tile_rabbithole_out_1` / `tile_rabbithole_out_2` + `branches.rabbit_hole_route`)

- **地块定义**：
  - `tile_rabbithole_in_1`（兔子洞入口）：低地、不可部署、全通行。地面敌人进入后获 `0.1s`【入洞准备】Buff（离开格则取消）；`0.1s` 后触发【入洞】进入消失状态（`disappear`）。
  - `tile_rabbithole_out_1`（兔子洞出口）：低地、可部署（近战；`TO-EX-5` 为 `ALL`）、全通行；黑板含 `action_index` 与 `prob`（权重）。**上方部署任意我方角色类单位时，该出口被堵死不可选**。
  - `tile_rabbithole_out_2`（隐蔽的兔子洞出口）：低地、不可部署、全通行；黑板含 `action_index` 与 `prob`（权重）。
- **出洞与路径切换**：
  1. 敌人消失 `3.0s` 后，从所有未被堵死的出口中按 `prob` 权重随机选定一个（注：`TO-TR-1` 与 `TO-4` 的 `out_2` 写 `prob=0`，而 `out_1` 为正权重，表示常规必出 `out_1`，仅当所有正权重出口均被堵死时退化至 `prob=0` 出口，若全部出口均被堵死则**强制击倒自身**）。
  2. 传送至所选出口格中心、解除消失，并将剩余路径替换为 `branches["rabbit_hole_route"].phases[0].actions[action_index].routeIndex` 对应的关卡预设 `extraRoutes` 路径（`actions[action_index].key` 仅作路线占位，实际延续原敌人本体）。

### 3.2 邮箱 (`trap_334_agmbox`)、浮空信件 (`enemy_10231_agpack`) 与信使安洁莉娜 (`enemy_10232_aglina`)

- **邮箱 (`trap_334_agmbox`)**：
  - 阵营：我方；实体：默认；`HP=100000, ATK=100, DEF=500, RES=20, blockCnt=0, taunt=0`；重写所在地块为不可部署、仅飞行、`<阻挡路线>`；持有不死、孤立，免疫晕眩/冻结/寒冷/沉睡。
  - 技能 `sktok_agmbox_1`（仅计条，`increment=0`）：满载 SP = `3 + rune(char_skill_cd_add).value`（各关见 2.1 表）。
  - 三模式循环：
    - **收件模式（初始）**：受致命伤时清空 SP；若清空前 SP 为 `0`，切入**维修模式**。
    - **维修模式**：无敌，每秒回复 `10%` 最大生命（`attack@hp_recovery_per_sec_by_max_hp_ratio=0.1`），每 `0.1s` 检测满血后回到收件模式。
    - **满载模式**：安洁莉娜投递使 SP 达上限时触发，为安洁莉娜提供 `aglina_level` 层【信使等级】（**lv1: `+1`**，`greedy_duration=1s`；**lv2: `+4`**，`1s`；**lv3（`TO-EX-6`）: `+20`**，`999s`），期间无敌，持续 `greedy_duration` 后清空 SP 回到收件模式。
- **浮空信件 (`enemy_10231_agpack`)**：
  - 飞行、`notCountInTotal=true, lp=0, taunt=-1`、非首要目标、静态刚体、免疫晕眩/冻结/寒冷/沉睡、不可阻挡；**受伤害时取消该次伤害**。
  - 黑板：`1.damage_cnt=5`（`TO-EX-6` 4★ 覆写为 `10`）、`1.born_invincible_duration=1.0`；`spData: maxSp=5`（`TO-EX-6` 4★ `max_sp+5=10`）。
  - 每次即将受到来自**未退场且不与自身同格**我方单位的伤害/元素损伤前 `+1 SP`；SP 满时获得 `1s` 无敌、传送至该我方单位所在格中心停驻（同时中止 Boss【搜罗宝物】吸引）、清空 SP。
- **信使安洁莉娜 (`enemy_10232_aglina`)**：
  - **中立/友好飞行单位**，`notCountInTotal=true, lp=0`，无敌，不普攻；初始 `Lv=0`。
  - 加速天赋：每 `0.2s` 检测所在格 `0-1` 存在我方干员时，获 `8s` 移速最终提升至 `300%`（`SpeedUpMeetChar.move_speed=3, duration=8`）。
  - 四模式 AI 巡游：
    1. **揽件模式（初始）**：每 `0.3s` 寻全场最近 `agpack` 飞去；同格停驻（`0.2s` 检）时强制击杀 `agpack` → 切**派送模式**；无信件则切**追击模式**。
    2. **派送模式**：移速降至 `70%`（`MoveSlow.move_speed=-0.3`）；飞向最近收件模式邮箱；抵达后令邮箱 `+1 SP`：若邮箱未满 → 回揽件模式并强触 **`S1AllyBonus`【信使的支援+】**；若邮箱满载 → 邮箱入满载、自身 `+aglina_level`、回揽件模式并强触 **`S2AttackEnemy`【信使的追击+】**。无收件邮箱则切**派送式追击模式**。
    3. **追击 / 派送式追击模式**：入态 `1s` 自缚，每 `2s` 追向全场仇恨最高敌人；出现信件/收件邮箱（`0.5s` 检）即切回对应模式。
  - 技能参数（`M0..M3` 通用，**`TO-EX-6` 有强力覆写见第 5 节**）：
    - `M*AllyBonus`（`prio=1, init=5, cd=10`）：全场最近 `2+Lv` 名干员，`10s` 内 ASPD `+(20+20×Lv)` 并回复 `2+2×Lv` SP。
    - `S1AllyBonus`（投递触发）：全场最近 `10+Lv` 名干员，同上数值。
    - `M*AttackEnemy`（`prio=0, init=10, cd=5`）：射程 `2.5` 内最近 `2+Lv` 名非信件敌人，施加 `2s` 浮空 + `4+Lv s` 停顿。
    - `S2AttackEnemy`（满载触发，`init=3, cd=7`）：射程 `2.5` 内**所有**非信件敌人，施加 `8s` 浮空 + `12+4×Lv s` 停顿。

---

## 4. 全部敌人与首领规格（24 条 ID）

### 4.1 常规与精英敌人（除 `agpack`/`aglina` 外共 9 组）

| ID | 名称 | 定位 / 攻击 / 行动 / 射程 | HP | ATK | DEF | RES | 移速 | 攻间 | 重 | 免疫 | 核心黑板 & 机制摘要 |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|
| `enemy_10221_agporc` / `_2` | 戴面具/入戏太深的孩童 | 普通 / 近战物理 / 地面 / `-1` | 1600 / 2000 | 280 / 320 | 0 | 40 | 1.0 | 2.0 | 1 | 无 | 初始 `DefUp.def = +500 / +600`；每 `0.4s` 检浮空解除/失衡退出/被 `agball` 砸中 → 强触 `DoMaskBreak` 永久失去防御加成。 |
| `enemy_10222_agtski` / `_2` | 凑热闹/勇争第一的矿工 | 普通 / 近战物理 / 地面 / `-1` | 6500 / 8000 | 400 / 480 | 0 | 20 | 0.8 | 3.5 | 0 | 无 | 与 `agtrac`/`_2` 叠叠乐（载客半径 `0.2`）：组合模式 `ATK +600/+720, DEF +800/+1000`；受浮空/失衡立即下车（`0.9s` 卸客延迟）。 |
| `enemy_10223_agtrac` / `_2` | 手推小/传奇矿车 | 精英 / 远程无 / 地面 / `2.8` | 4500 | 400 | 800 | 0 | 0.35 | 5.0 | 3 | `silence` | `lp=0, notCnt=true, taunt=-2`；无敌、孤立、自缚、不攻击/不可阻挡；供矿工驾驶。 |
| `enemy_10224_agmess` / `_2` | “小帽子” / “大披风” | 普通 / 远程法术 / 飞行 / `1.2` | 8000 / 9600 | 240 | 0 | 20 | 0.8 | 4.0 | 1 | 无 | `lp=0`；技能 `TryPickAgpack`(`init=0, cd=30`) 强杀射程内 `agpack` 切携带模式，死后原地召 1 `agpack`（`TO-S-4` 覆写 `born_carry_package=1`）。 |
| `enemy_10225_agpbus` / `_2` | 欢乐/庆典校车 | 精英 / 不攻击 / 地面(悬浮) / `2.8` | 20000 / 24000 | 400 | 150 / 160 | 20 | 0.6 | 2.0 | 4 | 无(失衡免疫) | 近地悬浮；载客上限 `Bus.max_cnt=2`（半径 `0.5`，非领袖非机械地面敌）；死后 `0.4` 方形区释放乘客并继承自身剩余路径。 |
| `enemy_10226_agprnk` / `_2` | 好外号/惊艳事热衷者 | 普通 / 近战物理 / 地面 / `-1` | 6500 / 7200 | 500 / 600 | 200 | 20 | 1.5 | 2.5 | 0 | 无 | 首次普攻在目标格中心召 1 只 `enemy_10227_agbomb` 并切模式（**重置攻击间隔**，可立刻再攻一次）。 |
| `enemy_10227_agbomb` `lv=0/1` | “惊喜信件” | 普通 / 不攻击物理 / 飞行 / `1.3` | 8000 / 9600 | 500 / 600 | 0 | 10 | 0.35 | 5.0 | 1 | `silence`(+晕冻寒睡) | `lp=0, taunt=1`；`5s` 倒计时结束无敌爆炸（`r=1.3` 地面我方 `100% ATK` 近战物理 + `5s` 晕眩后退场）；受非同格我方 `1` 次伤害即传送至攻击者格、重置 `5s` 倒计时并获 `1s` 无敌。 |
| `enemy_10228_agball` / `_2` | “美食的诱惑/奴隶” | 精英 / 近战物理 / 地面 / `-1` | 12000 / 13000 | 800 / 900 | 400 | 20 | 0.8 | 3.0 | 1 | `silence` | 初始 `DEF+1200, RES+40`（`EX-1` `+60`）`MS×200%`；浮空解除/失衡退出时：① 永久消增益，② 对 `r=1.75` 内所有其他敌方造成 `1000` 真伤并砸碎孩童面具，③ 入瘫痪模式（自缚/不可阻挡/不攻击），直至连续 `5s` 无浮空/失衡后 `1s` 恢复。 |
| `enemy_10229_agactr` / `_2` | 优雅/炫目刀技厨师 | 精英 / 近战法术 / 地面 / `-1` | 15000 / 18000 | 600 | 400 / 500 | 20 | 0.8 | 4.0 | 0 | 无 | 光环 `r=2.5` 内地面敌方 `RES +20/+25, ASPD +35/+50, DEF +0`（可叠加；**`TO-S-1` 4★ `weight+3, Aura.def+800`**）。 |
| `enemy_10230_agkiro` / `_2` | 好心肠/热心肠老板 | 精英 / 远程物理 / 飞行 / `1.2` | 25000 / 30000 | 1000 / 1200 | 600 | 20 | 0.6 | 5.0 | 3 | `stun, sleep, frozen` | 不普攻；每 `1.0s` 向自身位置投弹（`1s` 落地，半径 `0.45`，`100% ATK` 缓存物理，无视迷彩，不中飞行阻挡；动画 `2s` 可被下次投弹打断）。 |

### 4.2 首领家族：“酣睡飞行员” (`enemy_1595_agbmes` `lv=0/1/2`) + “超惊喜信件” (`1596`) + “酣酣睡飞行员” (`1597`)

- **共性**：`lp=3, W=5, MS=0.8, BAT=5.0, RNG=2.0`；免疫 `stun, frozen, levitate`（**`lv=1/2` 额外 `silenceImmune=true`**，`lv=0` 可沉默技能！）。
- **三档数值与 `TO-9` 覆写 / `TO-EX-8` 突袭对照**：

| 参数 / 技能 | `lv=0` DB（`TO-9` 实装覆写） | `lv=1` (`TO-EX-8` 普通 / **4★ 词条**) | `lv=2` (`TO-S-4`) |
|---|---|---|---|
| `HP / ATK` | `120000 / 800` | `140000 / 1000` (4★ ×1.2) | `160000 / 1200` (ALL/4★ 叠乘) |
| `AgpackCarry` (`init / def / res`) | `0 / +100 / +3` (**`TO-9`: `+2.5`**) | `8 / +150 / +3.5` | `15 / +200 / +4` |
| 悬浮轰炸 `Bomb.interval` (`atk_scale=1, r=0.45`) | `2.0s` | `1.5s` (**4★ `-0.5` → `1.0s`**) | `1.0s` |
| 悬浮时长 / 连续阻挡坠机 (`fly / block`) | `30s / 15s` (**`TO-9`: P1 `20s/5s`, P2 `30s/5s`**) | `30s / 15s` (**4★ `+10` → `40s`**) | `30s / 15s` |
| `T0Swallow` / `T1Swallow` (【搜罗宝物】) | `init=60` (**`TO-9`: `10`**), `cd=40, dur=10` / `init=0, cd=99999, dur=25` | `init=10, cd=40` / `0, 99999` | `init=60, cd=40` / `0, 99999` |
| `T0Agbmal` / `T1Agbmal` (【超惊喜派送】`prio=1`) | `max_target=1`, `(15,20)` / `(15,15)` | `max_target=2`, `(15,20)` / `(15,15)` | `max_target=3`, `(15,20)` / `(15,12)` |
| `T0Fly` / `T1Fly` (【巡回偷袭】`prio=2`) | `(40,30)` / `(40,20)` (**`TO-9`: `(5,30)`**) | `(40,30)` / `(5,20)` | `(40,30)` / `(5,16)` |
| `T1Bombard` (【领地宣示！】`prio=4`) | `max_target=1`, `(init=20, cd=15)` | `max_target=2`, `(20,15)` | `max_target=3`, `(20,12)` |

- **Boss 模式与衍生物**：
  1. **地面 ↔ 悬浮 ↔ 瘫痪循环**：【巡回偷袭】进入悬浮模式（近地悬浮、不普攻、P2 持不死；周期轰炸自身 `r=0.45`）；达 `fly_duration`、或被连续阻挡 `block_duration`（`0.1s` 检）、或 P1 悬浮态首次受致命伤触发 1s 锁血无敌后，`1s` 切**瘫痪模式**（`8.7s`，自缚+缴械，每受 `5` 次有来源伤害掉 1 层【信件】并在 `2.0` 方形区召 1 `agpack`）。
  2. **转阶段恢复模式**：首次被击倒 → `1.87s` 重生（回 1% HP）→ **恢复模式**（`10.7s`，无敌/不可阻挡/不死/自缚，释放当前波次、触发 `branches["agbmes_branch"]` 召一批 `agpack`、选全场至多 3 名干员/召唤物触发【地毯式轰炸】、`10s` 内 `+10% HP/s` 回满血 → 进 P2 地面模式）。
  3. **“超惊喜信件” (`enemy_1596_agbmal`)**：同 `agbomb`，仅属性更高（`lv0/1/2`: `HP 15k/20k/22.5k, ATK 800/900/1000, lp=3`，额外 `levitateImmune=true`）。
  4. **“酣酣睡飞行员” (`enemy_1597_agbbms`)**：由【地毯式轰炸】在目标所在行最左侧召唤，停驻 `5s` 后以 `MS=10` 飞向最右侧，每 `0.1s` 投弹（`0.5s` 落地 + `0.3s` 延迟，`r=0.45`, `100% ATK` 缓存物理，无敌/孤立/不可阻挡；`lv0/1/2` ATK `800/1000/1050`）。

---

## 5. 全部 9 处关卡 `overwrittenData` 清单

| # | 关卡 JSON | 敌人 ID `@lvl` | 覆写内容 |
|---:|---|---|---|
| 1 | `level_act53side_03` | `enemy_10222_agtski@0` | `talentBB: TryBus.mode=1` |
| 2 | `level_act53side_09` | `enemy_1595_agbmes@0` | `T0M1Land.fly_duration=20, block_duration=5`; `T1M5Land.block_duration=5`; `AgpackCarry.magic_resistance=2.5`; `T0Swallow.init=10`; `T1Fly(init=5, cd=30)` |
| 3 | `level_act53side_ex01` | `enemy_10232_aglina@0` | 仅未定义占位字段（`m_defined=false`，无实际数值改动） |
| 4 | `level_act53side_ex01` | `enemy_10228_agball_2@0` | `talentBB: DefUp.magic_resistance=60`（DB 为 40） |
| 5 | `level_act53side_ex06` | `enemy_10232_aglina@0` | `rangeRadius=12`；`M0AllyBonus.sp_each_level=10`，`M1..M3AllyBonus.sp_each_level=20`；`S2AttackEnemy.levitate_duration_each_level=1` |
| 6 | `level_act53side_ex06` | `enemy_10231_agpack@0` | 仅未定义占位字段（`m_defined=false`） |
| 7 | `level_act53side_ex08` | `enemy_10222_agtski_2@0` | 与 DB 一致的完整 `talentBB` 显式写入 |
| 8 | `level_act53side_sub-1-1` | `enemy_10222_agtski_2@0` | `TryBus.mode=1`, `TryBus.enemy_key="enemy_10223_agtrac"`, `AtkUp.def=0` |
| 9 | `level_act53side_sub-1-4` | `enemy_10224_agmess_2@0` | `talentBB: BornSwitch.born_carry_package=1`（登场即携带 `agpack`） |

---

## 6. `activity_plugin_ext.go` 零冲突插件映射与缺失引擎钩子清单

### 6.1 已有钩子直接映射（`rios-sim/enemy_act53side.go` + `rios-sim/mech/act53side.go`）

| `activity_plugin_ext.go` 接口 / 注册点 | `act53side` 职责分配 |
|---|---|
| `registerActivityMechSpecBuilder("act53side", ...)` | 识别 `tile_rabbithole_*` / `trap_334_agmbox` / `enemy_10232_aglina`；产出 `mech.Act53LimeID` 配置：兔子洞入出口坐标/`action_index`/`prob` 与 `branches.rabbit_hole_route` 路线映射、邮箱位置/等级/`spCost`（解析 `char_skill_cd_add`）、Boss `agbmes_branch`、以及 `EX-6`/`EX-8`/`S-1` 的 `enemy_talent_blackb_add`/`max`/`enemy_skill_sp_max_init_add`/`enemy_weight_add` 词条。 |
| `ActivityBattleStarter.OnBattleStart` | 初始化 `act53CtxState`（兔子洞表、邮箱运行时状态机、安洁莉娜引用、在途弹道列表）。 |
| `ActivityEnemyInitializer.OnEnemyInit` | 初始化各敌 `act53EnemyState`（面具/矿车/校车/美食球/老板/信件/安洁莉娜/Boss P1-P2 参数及 `overwrittenData`）。 |
| `ActivityEnemyCustomMover.CustomEnemyMove` | ① 驱动**信使安洁莉娜 (`aglina`)** 4 模式动态追踪目标移动；② 驱动 Boss【搜罗宝物】期间场上信件向 Boss 移动；③ 驱动兔子洞 `3s` 消失传送与路线切换、信件受击传送停驻、校车卸载乘客继承路径。 |
| `ActivityEnemySpeedScaler.EnemyMoveSpeedMul` | `agball` 初始 `×2.0`；`aglina` 派送态 `×0.7` / 偶遇干员 `×3.0`。 |
| `ActivityEnemyAspdModifier` & `ActivityOperatorAspdModifier` | `agactr` 光环对周围地面敌 `+35/+50` ASPD；`aglina` 【信使的支援 / 支援+】对目标干员 `+(20+20×Lv)` ASPD。 |
| `ActivityEnemyTicker.TickEnemies` | ① 兔子洞 `0.1s` 入洞与 `3.0s` 出洞调度；② 邮箱维修回血/满载计时；③ 安洁莉娜 4 模式检测器与 4 组技能（对敌浮空/停顿、对友攻速/SP）；④ 矿工上车/校车载客、老板/Boss/酣酣睡飞行员周期投弹弹道结算、信件倒计时爆炸、Boss 全套 6 模式状态机与【地毯式轰炸】。 |
| `ActivityEnemyAttackHitHook.OnEnemyAttackHit` | `agprnk` 首次攻击在目标格召 `agbomb` 并重置攻间。 |
| `ActivityEnemyDamageFilter.FilterEnemyDamage` | ① `agpack` 取消全部 HP 伤害并累计受击次数→满层传送；② `agbomb`/`agbmal` 首次受非同格伤害传送重置倒计时；③ Boss P1 悬浮锁血、瘫痪每 5 击掉信件、初次致命入重生；④ 邮箱受致命伤清 SP/进维修。 |
| `ActivityEnemyDeathHook.OnEnemyDeath` | `agmess` 携带态死亡召 `agpack`；`agpbus` 死亡释放车内乘客；兔子洞全堵死强制击倒。 |

### 6.2 需补充的引擎钩子与能力缺口（明确标记）

1. **【P0·缺失钩子】`ActivityEnemyDefResModifier`（动态敌方 DEF/RES/Weight 修正）**：
   - `agporc` (`+500/+600 DEF`)、`agtski` (`+600/+720 ATK, +800/+1000 DEF`)、`agball` (`+1200 DEF, +40/+60 RES`)、`agactr` 光环 (`+20/+25 RES`, `S-1` 4★ `+800 DEF`)、`agbmes` (`+100/150/200 DEF, +2.5/3/3.5/4 RES × 信件数`) 均需在战斗中动态增减 DEF/RES（以及 `agtski` 叠叠乐加 ATK）；当前 `activity_plugin_ext.go` 缺少 `EnemyAtkDelta` / `EnemyDefDelta` / `EnemyResDelta`。
2. **【P0·缺失能力】敌人友伤 & 中立友好单位 (`enemy_10232_aglina`) 阵营机制**：
   - ① `aglina` 在关卡 JSON 中作为敌方槽位刷出，但实际是**友好/中立单位**（不可被我方干员索敌攻击、对敌方施加浮空/停顿、对我方干员加攻速/回 SP）；② `agball` 摔倒需对周围其他**敌方单位**造成 `1000` 真伤并触发 `agporc` 碎面具。需引擎提供 `e.isFriendlyNeutral`（跳过我方索敌）以及敌人对敌人结算真实伤害的辅助接口。
3. **【P0·缺失钩子】敌人状态变更回调（浮空解除 / 失衡退出事件）**：
   - `agporc`（碎面具）、`agtski`（下矿车）、`agball`（摔倒真伤+瘫痪）均严格在**浮空结束或失衡结束**时触发；需暴露 `e.isLevitated()` / `e.isUnbalanced()` 状态查询（或边沿回调），并在 `TickEnemies` 中可由活动插件主动对敌人施加浮空/停顿（供 `aglina` 技能使用）。
4. **【P1·缺失能力】`trap_334_agmbox` 作为可被敌方攻击的我方默认实体 + 阻挡地面寻路**：
   - 邮箱是预置的我方默认实体（敌方会攻击它触发清 SP/维修模式），且重写所在地块为不可部署/仅飞行/`<阻挡路线>`；需确保预置 `trap_334_agmbox` 进入我方可受击实体列表并参与地面寻路阻挡。
5. **【P1·缺失能力】`stagemul.go` 扩展新词条 & `TO-EX-7` 路障重寻路**：
   - `act53side` 使用了 4 条尚未进 `stagemul.go` 的突袭词条：`char_skill_cd_add`、`enemy_talent_blackb_add`、`enemy_talent_blackb_max`、`enemy_skill_sp_max_init_add`、`enemy_weight_add`、`global_placable_char_num_add`（以及 `TO-EX-1` `char_attribute_mul(atk=0.7)`），其中部分可由 `ActivityMechSpecBuilder` 在规格层解析，干员全局词条（`char_attribute_mul`、`global_placable_char_num_add`）需引擎规格构建器支持；`TO-EX-7` 的 10 个 `trap_001_crate` 同 `act52side` 需要动态重寻路支持。
