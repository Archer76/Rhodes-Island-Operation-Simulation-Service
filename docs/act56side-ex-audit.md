# 「星星不愿入睡」（act56side）EX 关卡与数据审计报告

- **创建日期**：2026-12-09
- **最后更新日期**：2026-12-09
- **数据源**：
  - `data/gamedata/map.ark-nights.com/levels/activities/act56side/level_act56side_{tr01,01..08,ex01..08}.json`
  - `data/gamedata/map.ark-nights.com/levels/enemydata/enemy_database.json`
  - `data/gamedata/raw.githubusercontent.com/excel/stage_table.json`
- **构建产物**：
  - `data/enemydb_pure.sqlite`（`enemy`: 2254，`enemy_stats`: 2522）
  - `data/stages_act56side.sqlite`（`stage`: 25，`stage_tiles`: 2163，`stage_routes`: 387，`stage_tokens`: 16，`stage_spawns`: 507）

---

## 1. 全部 25 个官方战斗档位一览

`stage_table.json` 中 `act56side*` 共 28 条，去除 3 条纯剧情关（`act56side_st01` DS-ST-1、`act56side_st02` DS-ST-2、`act56side_st03` DS-ST-3，`levelId=null`），正式战斗档位共 **25** 条（1 教学 + 8 普通主线 + 8 EX 普通 + 8 EX 突袭）：

| `stage_id` | `code` | 名称 | `difficulty` | 地图 | `life` | `cost` (init/max/time) | `deploy_limit` | 有效出怪 | 有效装置 | 生效 `runes` 摘要 |
| --- | --- | --- | --- | --- | ---: | --- | ---: | ---: | ---: | --- |
| `act56side_tr01` | DS-TR-1 | 幻想集 | `NORMAL` | 9×7 | 5 | 10 / 99 / 1.0 | 8 | 6 | 1 | `env_system_new` (`sp_depletion_per_sec=-0.5`, `disable_sp_burst=1`) |
| `act56side_01` | DS-1 | 小仙女 | `NORMAL` | 10×6 | 3 | 10 / 99 / 1.0 | 8 | 13 | 0 | `env_system_new` (`-0.5`) |
| `act56side_02` | DS-2 | 藏宝屋 | `NORMAL` | 9×6 | 3 | 10 / 99 / 1.0 | 8 | 15 | 1 | `env_system_new` (`-0.5`) |
| `act56side_03` | DS-3 | 兔子洞 | `NORMAL` | 11×7 | 3 | 10 / 99 / 1.0 | 8 | 25 | 0 | `env_system_new` (`-0.5`) |
| `act56side_04` | DS-4 | 忘忧乡 | `NORMAL` | 12×7 | 3 | 10 / 99 / 1.0 | 8 | 22 | 0 | `env_system_new` (`-0.5`) |
| `act56side_05` | DS-5 | 告别日 | `NORMAL` | 11×7 | 3 | 10 / 99 / 1.0 | 8 | 14 | 1 | `env_system_new` (`-0.5`) |
| `act56side_06` | DS-6 | 旧回忆 | `NORMAL` | 10×8 | 3 | 10 / 99 / 1.0 | 8 | 30 | 0 | `env_system_new` (`-0.5`) |
| `act56side_07` | DS-7 | 冒险记 | `NORMAL` | 10×8 | 3 | 10 / 99 / 1.0 | 8 | 20 | 1 | `env_system_new` (`-0.5`) |
| `act56side_08` | DS-8 | 奇妙夜 | `NORMAL` | 12×8 | 3 | 12 / 99 / 1.0 | 9 | 22 | 2 | `env_system_new` (`-0.5`) |
| `act56side_ex01` | DS-EX-1 | 坏巫婆 | `NORMAL` | 11×9 | 3 | 10 / 99 / 1.0 | 8 | 4 | 0 | `env_system_new` (`-0.5`) |
| `act56side_ex01` | DS-EX-1 | 坏巫婆 | `FOUR_STAR` | 11×9 | 1 | 10 / 99 / 1.0 | 8 | 6 | 0 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`hp/atk/def ×1.2`)；`level_hidden_group_enable(raid)` |
| `act56side_ex02` | DS-EX-2 | 空心洞 | `NORMAL` | 12×8 | 3 | 10 / 99 / 1.0 | 8 | 24 | 1 | `env_system_new` (`-0.5`)；`level_hidden_group_enable(normal)` |
| `act56side_ex02` | DS-EX-2 | 空心洞 | `FOUR_STAR` | 12×8 | 1 | 10 / 99 / 1.0 | 8 | 24 | 1 | `env_system_new` (`-0.75`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`level_hidden_group_enable(raid)` |
| `act56side_ex03` | DS-EX-3 | 红纽扣 | `NORMAL` | 11×8 | 3 | 10 / 99 / 1.0 | 8 | 26 | 3 | `env_system_new` (`-0.5`) |
| `act56side_ex03` | DS-EX-3 | 红纽扣 | `FOUR_STAR` | 11×8 | 1 | 10 / 99 / 1.0 | 8 | 26 | 1 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`level_predefines_enable(trap_340_dctnode#2=0, #3=0)` |
| `act56side_ex04` | DS-EX-4 | 硬纸箱 | `NORMAL` | 11×9 | 3 | 14 / 99 / 1.0 | 8 | 32 | 0 | `env_system_new` (`-0.5`) |
| `act56side_ex04` | DS-EX-4 | 硬纸箱 | `FOUR_STAR` | 11×9 | 1 | 14 / 99 / 1.0 | 8 | 36 | 0 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`level_hidden_group_enable(raid)` |
| `act56side_ex05` | DS-EX-5 | 碎弹珠 | `NORMAL` | 13×7 | 3 | 10 / 99 / 1.0 | 8 | 7 | 0 | `env_system_new` (`-0.5`)；`level_hidden_group_enable(normal)` |
| `act56side_ex05` | DS-EX-5 | 碎弹珠 | `FOUR_STAR` | 13×7 | 1 | 10 / 99 / 1.0 | 8 | 7 | 0 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`level_hidden_group_enable(raid)` |
| `act56side_ex06` | DS-EX-6 | 厚毛衣 | `NORMAL` | 11×7 | 3 | 12 / 99 / 1.0 | 8 | 24 | 0 | `env_system_new` (`-0.5`) |
| `act56side_ex06` | DS-EX-6 | 厚毛衣 | `FOUR_STAR` | 11×7 | 1 | 12 / 99 / 1.0 | 8 | 24 | 0 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`enemy_attribute_mul(enemy_10250_dctmst_2, max_hp=1.2)` |
| `act56side_ex07` | DS-EX-7 | 旧挎包 | `NORMAL` | 11×8 | 3 | 10 / 99 / 1.0 | 8 | 17 | 1 | `env_system_new` (`-0.5`) |
| `act56side_ex07` | DS-EX-7 | 旧挎包 | `FOUR_STAR` | 11×8 | 1 | 10 / 99 / 1.0 | 8 | 17 | 1 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`enemy_skill_blackb_mul(enemy_10251_dctpmg_2, SummonBegin, damage_resistance=1.8)` |
| `act56side_ex08` | DS-EX-8 | 待继章 | `NORMAL` | 12×9 | 3 | 10 / 99 / 1.0 | 9 | 33 | 1 | `env_system_new` (`-0.5`) |
| `act56side_ex08` | DS-EX-8 | 待继章 | `FOUR_STAR` | 12×9 | 1 | 10 / 99 / 1.0 | 9 | 33 | 1 | `env_system_new` (`-0.5`)；`global_lifepoint=1`；`enemy_attribute_mul` (`×1.2`)；`enemy_talent_blackb_add(SummonController.interval=-4)` |

---

## 2. 全部 9 种 `_2` 精英变体敌人（vs 基础敌人对比）

`enemy_database.json` 共收录 20 个 `dct*` 敌人（9 组基础+`_2` 精英、1 个辅助实体 `enemy_10252_dctmcn`、1 个 2 档位 Boss `enemy_1599_dctwch`）。

| 基础 ID → `_2` ID | 名称对比 | HP | ATK | DEF | RES | 移速 / 攻间隔 / 射程 / 运动 | 天赋与技能差异（`_2` vs 基础） |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `enemy_10243_dctppr` → `_2` | 飞天试卷 → 不及格试卷 | 5500 → **7500** | 360 → **420** | 100 → **120** | 0 → 0 | 0.7 / 1.0 / -1 / FLY | `Deathrattle` 参数一致（`atk_scale=1`, `doze_duration=5`） |
| `enemy_10244_dctdog` → `_2` | “吱呀”邮差 → “吱呀吱呀”邮差 | 4500 → **6500** | 300 → **350** | 100 → **150** | 10 → 10 | 1.5 / 1.4 / 0 / WALK | `DeathSp.sp_gain=1` 一致 |
| `enemy_10245_dcttur` → `_2` | 邪恶钢笔 → 超级邪恶钢笔 | 15000 → **18000** | 600 → **650** | 1500 → **1650** | 30 → 30 | 0.5 / 3.0 / 0 / WALK | `DropShell`: `def=-1500 → -1650`，`enemy_key`: `dcttus` → **`enemy_10246_dcttus_2`**（`move_speed=0.6` 一致） |
| `enemy_10246_dcttus` → `_2` | “沉重的知识” → “沉重的知识” | 10000 → **12000** | 0 → 0 | 1500 → **1650** | 0 → 0 | 0 / 3.0 / 0 / WALK | `massLevel=2`, `tauntLevel=1`, `lifePointReduce=0` 一致 |
| `enemy_10247_dctles` → `_2` | 复仇向阳者 → 火爆的复仇向阳者 | 10000 → **12000** | 150 → **250** | 120 → **150** | 15 → 15 | 0.75 / 3.0 / 1.5 / WALK | `Passive.*` 黑板一致（`damage_resistance=0.8`, `stack_cap=10`, `atk_per_stack=80`, `move_speed_per_stack=0.1`） |
| `enemy_10248_dctapm` → `_2` | 林中怪屋 → 林中凶屋 | 12000 → **14400** | 500 → **550** | 360 → **450** | 20 → 20 | 0.9 / 3.3 / 1.8 / WALK | `ArrowRain` 一致（`sp=3`, `attack_count_max=3`, `doze_duration_normal=4`, `doze_duration_dreamer=12`） |
| `enemy_10249_dctthf` → `_2` | “雨天抱怨” → 强烈的“雨天抱怨” | 9000 → **11000** | 650 → **750** | 320 → 320 | 30 → 30 | 0.75 / 2.5 / 1.2 / WALK | `Passive.move_speed=0.55` 一致 |
| `enemy_10250_dctmst` → `_2` | 简单视力表 → 复杂视力表 | 45000 → **56000** | 0 → 0 | 100 → **150** | 10 → 10 | 0.8 / 1.0 / 1.5 / FLY | `SleepHeal` 一致（`sp=10`, `range_radius=1.5`, `hp_ratio=0.05`, `max_target=99`, `skill_duration=8`） |
| `enemy_10251_dctpmg` → `_2` | 悠闲的萨卡兹巫师 → 忙碌的萨卡兹巫师 | 10000 → **15000** | 400 → **480** | 350 → **390** | 50 → 50 | 0.65 / 3.5 / 1.5 / WALK | `SummonBegin`: **`spCost=20 → 5`**，**`interval=10 → 5`**（其余 `summon_duration=75`, `cnt=1`, `damage_resistance=0.5`, `enemy_key=enemy_10244_dctdog` 一致） |

### 附：Boss `enemy_1599_dctwch`（“邪恶巫婆”）L0（DS-8）vs L1（DS-EX-8）

| 档位 | HP | ATK | DEF | RES | 移速 / 攻间隔 / 射程 / 质量 / 运动 | `SummonController.enemy_key` | 其余天赋/技能 |
| --- | ---: | ---: | ---: | ---: | --- | --- | --- |
| L0 (DS-8) | 56000 | 550 | 500 | 50 | 1.0 / 3.0 / 2.0 / 10 / FLY | `enemy_10245_dcttur` | `SummonController.interval=8`（关卡覆写为 20）；`AuraConfig.*`、`Reborn.*`、`dctwch_deathrattle_bind_skill`、`Doom`、`RemoveControlSkill` |
| L1 (DS-EX-8) | **75000** | **650** | **800** | 50 | 1.0 / 3.0 / 2.0 / 10 / FLY | **`enemy_10245_dcttur_2`**（关卡覆写为 `enemy_10247_dctles_2`） | 见第 4 节 DS-EX-8 `overwrittenData` |

---

## 3. 全部 11 个 `useDb: false` 本地敌人定义

全部 11 个本地敌人均为 `prefabKey: "enemy_10251_dctpmg_2"`（忙碌的萨卡兹巫师），分布于 **DS-EX-1**（7 个：`a/b/e/f/g/h/end`）与 **DS-EX-5**（4 个：`1st/2nd/3rd/4th`）。

### 共同基础属性（全部 11 个一致）
- `name`: `忙碌的萨卡兹巫师`；`prefabKey`: `enemy_10251_dctpmg_2`；`levelType`: `ELITE`；`enemyTags`: `["sarkaz"]`
- `maxHp=15000`, `atk=480`, `def=390`, `magicResistance=50`, `moveSpeed=0.65`, `attackSpeed=100`, `baseAttackTime=3.5`, `massLevel=2`, `tauntLevel=0`, `lifePointReduce=1`, `rangeRadius=1.5`, `applyWay="RANGED"`, `motion="WALK"`（全异常免疫均为 `false`）
- 技能均包含 `SummonBegin`（`priority=0, cooldown=0, initCooldown=0`）与空黑板 `SummonEnd`。

### 逐个 `SummonBegin` 黑板与召唤链明细

| 关卡 | 本地敌人 ID | 出场方式 | `spCost` | `summon_duration` | `interval` | `first_trigger_interval` | `cnt` | `damage_resistance` | `enemy_key`（召唤目标） |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| DS-EX-1 | `enemy_10251_dctpmg_a` | `waves` w0f0 ×2 (ALL) | 8 | 85 | 90 | 4 | 1 | 0.5 | `enemy_10251_dctpmg_b` |
| DS-EX-1 | `enemy_10251_dctpmg_b` | 由 `_a` 召唤 | 8 | 60 | 10 | 4 | 1 | 0.5 | `enemy_10244_dctdog_2` |
| DS-EX-1 | `enemy_10251_dctpmg_e` | `waves` w1f0 ×2 (ALL) | 4 | 85 | 120 | 4 | 1 | 0.5 | `enemy_10251_dctpmg_f` |
| DS-EX-1 | `enemy_10251_dctpmg_f` | 由 `_e` 召唤 | 4 | 80 | 80 | 4 | 1 | 0.5 | `enemy_10251_dctpmg_g` |
| DS-EX-1 | `enemy_10251_dctpmg_g` | 由 `_f` 召唤 | 4 | 60 | 80 | 4 | 1 | 0.5 | `enemy_10251_dctpmg_h` |
| DS-EX-1 | `enemy_10251_dctpmg_h` | 由 `_g` 召唤 | 4 | 40 | 3 | 4 | 1 | 0.5 | `enemy_10244_dctdog_2` |
| DS-EX-1 | `enemy_10251_dctpmg_end` | `waves` w2f0 ×2 (`raid`) | 4 | 75 | 74 | 4 | 1 | 0.5 | `enemy_10251_dctpmg_end`（自我循环套娃） |
| DS-EX-5 | `enemy_10251_dctpmg_1st` | `waves` w0f0 (`normal` r2 / `raid` r3) | 14 | 82 | 18 | 6 | 1 | 0.5 | `enemy_10249_dctthf_2` |
| DS-EX-5 | `enemy_10251_dctpmg_2nd` | `waves` w0f0 (`normal` r0 / `raid` r1) | 8 | 80 | 12 | 6 | 1 | 0.5 | `enemy_10244_dctdog_2` |
| DS-EX-5 | `enemy_10251_dctpmg_3rd` | `waves` w0f0 (`normal` r6 / `raid` r7) | 14 | 80 | 12 | 6 | 1 | 0.5 | `enemy_10249_dctthf_2` |
| DS-EX-5 | `enemy_10251_dctpmg_4th` | `waves` w0f0 (`normal` r4 / `raid` r5) | 8 | 80 | 7 | 6 | 1 | 0.5 | `enemy_10244_dctdog_2` |

> 说明：在 `stages_act56side.sqlite` 中，直接从 `waves` 出场的 7 个本地敌人已将其完整 `overwrittenData` 写入 `stage_spawns.overwritten_data`；同时全部 11 个 `useDb: false` 本地敌人（含动态召唤出的 `_b/_f/_g/_h`）均已写入对应关卡的 `mech_config.local_enemies`。

---

## 4. EX 关卡中 `useDb: true` 敌人的 `overwrittenData` 覆写

1. **DS-EX-1 · `enemy_10251_dctpmg_2`（level=0）**
   - 仅覆写 `description: "可以持续施法召唤其他敌人"`（未在 `waves` 中直接出场，作为图鉴/模板引用）。
2. **DS-EX-7 · `enemy_10251_dctpmg_2`（level=0）**
   - 覆写 `skills`: `SummonBegin`（`spCost=5`, `summon_duration=75`, **`interval=15`**（DB 为 5）, `cnt=1`, `damage_resistance=0.5`, **`enemy_key="enemy_10247_dctles_2"`**（DB 为 `dctdog`）, **`first_trigger_interval=2`**）+ `SummonEnd`。
   - 突袭下再叠加 `enemy_skill_blackb_mul`：`damage_resistance × 1.8`（即 `0.5 × 1.8 = 0.9`）。
3. **DS-EX-8 · `enemy_1599_dctwch`（`level=1`）**
   - 覆写整段 `talentBlackboard`，相对 `enemy_database.json` L1 的关键差异：
     - `Reborn.disappear_duration`: `3` → **`2`**
     - `Reborn.reborn_disappear_duration`: `8` → **`18`**
     - `PhaseControl.p2_action_cnt`: `3` → **`2`**（对应 `branches.dctwch_p2_route` 含 2 条路由 `routeIndex=0, 1`）
     - `SummonController.interval`: `8` → **`16`**（突袭下叠加 `enemy_talent_blackb_add(-4)` 后为 **`12`**）
     - `SummonController.enemy_key`: `enemy_10245_dcttur_2` → **`enemy_10247_dctles_2`**
   - *(对照：普通主线 DS-8 `enemy_1599_dctwch` 为 `level=0`，`SummonController.interval=20`, `enemy_key="enemy_10245_dcttur"`, `PhaseControl.p2_action_cnt=3`)*

---

## 5. `hiddenGroup`、`level_predefines_enable` 与 EX 突袭 `runes` 机制详单

全部 8 个 EX 关在 `FOUR_STAR` 下均具备基础突袭三件套：`global_lifepoint(value=1)` + `enemy_attribute_mul(atk=1.2, def=1.2, max_hp=1.2)`，外加各关专属突袭规则：

| 关卡 | 突袭条件描述 | `hiddenGroup` / `predefines` / 特殊 `runes` 实装细节 |
| --- | --- | --- |
| **DS-EX-1** | 出现额外敌人 | `FOUR_STAR`: `level_hidden_group_enable(key="raid")` 激活 w2f0 额外 2 名 `enemy_10251_dctpmg_end`（`NORMAL` 4 怪 → `FOUR_STAR` 6 怪）。 |
| **DS-EX-2** | 不处于梦域/通讯中单位技力恢复额外降低 | `NORMAL`: `env_system_new(sp_depletion_per_sec=-0.5)` + `level_hidden_group_enable("normal")` → `ACTIVATE_PREDEFINED` 激活 `trap_340_dctnode#1`（`(col=10, row=4)`，`DreamkeeperAura.sp_recovery_per_sec=0.5`）。<br>`FOUR_STAR`: `env_system_new(sp_depletion_per_sec=-0.75)` + `level_hidden_group_enable("raid")` → `ACTIVATE_PREDEFINED` 激活 `trap_340_dctnode#2`（`(col=10, row=4)`，`DreamkeeperAura.sp_recovery_per_sec=0.75`）。 |
| **DS-EX-3** | 部分“觉醒道标”消失 | `NORMAL`: 3 个 `trap_340_dctnode`（`#1` `(5,5)`、`#2` `(9,5)`、`#3` `(2,1)`）全启用。<br>`FOUR_STAR`: `level_predefines_enable`（`trap_340_dctnode#2: 0`, `trap_340_dctnode#3: 0`）禁用 `#2/#3`，仅保留 `#1` `(5,5)`。 |
| **DS-EX-4** | 出现额外敌人 | `FOUR_STAR`: `level_hidden_group_enable(key="raid")` 激活 w0f0 额外 4 名 `enemy_10249_dctthf_2`（route 0~3，`NORMAL` 32 怪 → `FOUR_STAR` 36 怪）。 |
| **DS-EX-5** | 部分敌人路线有所不同 | `NORMAL`: `level_hidden_group_enable("normal")` 启用 `dctpmg_1st/2nd/3rd/4th` 的偶数路线（route `0, 2, 4, 6`）。<br>`FOUR_STAR`: `level_hidden_group_enable("raid")` 切换为奇数路线（route `1, 3, 5, 7`，且 `1st`/`2nd` 出场时间互换 `3s↔14s`，`4th` 推迟 `1s` 至 `106s`）。两边均为 7 怪（含 3 名公共 `dctmst_2` FLY 路线 `8, 9, 10`）。 |
| **DS-EX-6** | 复杂视力表的生命值提升 | `FOUR_STAR`: 额外 `enemy_attribute_mul(enemy="enemy_10250_dctmst_2", max_hp=1.2)`（叠乘全局 1.2 后为 1.44×）。 |
| **DS-EX-7** | 忙碌的萨卡兹巫师召唤时减伤大幅提升 | `FOUR_STAR`: `enemy_skill_blackb_mul(enemy="enemy_10251_dctpmg_2", skill="SummonBegin", damage_resistance=1.8)`（0.5 × 1.8 = 0.90 减伤）。 |
| **DS-EX-8** | “邪恶巫婆”释放【“帮手快快来！”】间隔缩短 | `FOUR_STAR`: `enemy_talent_blackb_add(SummonController.interval=-4)`（由关卡覆写值 16s 缩短至 12s）。 |

---

## 6. SQLite 资源包构建与核验结果

已更新 `tools/build_stage_and_enemy_packs.py` 并重新运行构建：

- `data/enemydb_pure.sqlite`：`enemy` = **2254**，`enemy_stats` = **2522**；9 个 `enemy_102*_dct*_2` 精英与 `enemy_1599_dctwch`（L0/L1）全部入库。
- `data/stages_act56side.sqlite`：`stage` = **25**，`stage_tiles` = **2163**，`stage_routes` = **387**，`stage_tokens` = **16**，`stage_spawns` = **507**。
- **引用完整性校验**：`stage_spawns` 中未出现在 `enemydb_pure.sqlite` 且 `overwritten_data` 为空的记录数 = **0**；7 个直接出场的 `useDb: false` 本地敌人均有非空 `overwritten_data`，全部 11 个 `useDb: false` 定义均写入 `mech_config.local_enemies`。
- **EX `mech_config` 键**：
  - 顶层键：`["act56side.dream", "local_enemies", "route_modes", "runes"]`（`local_enemies` / `route_modes` 按关卡存在性写入）
  - `act56side.dream` 键：`["beacon_cells", "disable_sp_burst", "dream_cells", "dreamer_periodic_sp", "interval", "sp_depletion_per_sec", "sp_recovery_per_sec", "tokens"]`
