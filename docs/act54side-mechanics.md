# SideStory「月行水上」(`act54side` / `SR`) 双源权威机制规格

- **创建日期**: 2026-12-12
- **最后更新日期**: 2026-12-12
- **联动主题**: 《女神异闻录 3 Reload》(Persona 3 Reload) 联动 SideStory
- **取证范围**:
  1. PRTS Wiki 完整页面抓取（`月行水上`、`全场总攻击`、`交接！`，留存原始 HTML/正文与 `manifest.json` SHA256 校验）+ `data/enemydb.sqlite`（PRTS 全 21 种敌人词条、天赋、技能与抗性）
  2. 本地 `gamedata`（`stage_table.json`、`character_table.json`、`enemy_database.json`、`enemy_handbook_table.json`、`data/akdb.sqlite`、以及 `data/gamedata/map.ark-nights.com/levels/activities/act54side/` 下全部 17 个战斗关卡 JSON）
- **仓外临时取证缓存**: `D:\home\DSH\ak-tactic-worklog\act54side-audit`（保留原始抓取产物，未删除）
- **关卡包状态**: `data/stages_act54side.sqlite` 已构建并通过 `--verify`（25 战斗档位、2279 地块、698 路线、25 预置装置、673 出怪、`enemy_db_checked=True`）。

---

## 1. PRTS 权威抓取清单

| # | Slug | PRTS 页面标题 | URL | Revision | 抓取时间 (UTC) | SHA256 | Bytes |
|---:|---|---|---|---:|---|---|---:|
| 1 | `event` | SideStory「月行水上」 | https://prts.wiki/w/%E6%9C%88%E8%A1%8C%E6%B0%B4%E4%B8%8A | 440192 | 2026-12-12T12:07:54Z | `26b94b46393be3c7f0fddd6fd2c11bae6bafcee3c86ca8441b0fd6e15b165bc3` | 533574 |
| 2 | `totalattack` | 全场总攻击 | https://prts.wiki/w/%E5%85%A8%E5%9C%BA%E6%80%BB%E6%94%BB%E5%87%BB | 428513 | 2026-12-12T12:07:56Z | `e49570fe8353eb87dd0dae3a9e1f5ee895fd60fee1d6d7e11d99ae0f4cedfefc` | 76869 |
| 3 | `tile_replace` | 交接！ | https://prts.wiki/w/%E4%BA%A4%E6%8E%A5%EF%BC%81 | 449589 | 2026-12-12T12:08:46Z | `825575964d273e1c9b784f26e1bd2ed49df76b47063cabc3e1acb92554995171` | 111302 |

> 注：全部 21 种活动敌人的 PRTS 完整天赋/技能/抗性文本均已与本地 `data/enemydb.sqlite` 和 `enemy_database.json` 双源交叉核对一致，无 `useDb:false` 本地敌人，无 `branches` 分支波次，无 `env_system_new` 环境系统（全局机制由预置装置 `trap_335_totalattack` 驱动）。

---

## 2. 活动与关卡全览（25 战斗档位 + 2 剧情关）

`stage_table.json` 共收录 27 个 `act54side_*` 条目：
- **纯剧情关（2 个）**：`SR-ST-1`（`act54side_st01`，月落）、`SR-ST-2`（`act54side_st02`，满月一生）。
- **战斗关（17 个关卡 JSON，对应 25 个战斗档位）**：`SR-TR-1`（1）、`SR-1..8`（8）、`SR-EX-1..8` 普通/突袭（16）。
- **全局统一参数**：所有 17 个战斗关卡均为 `costIncreaseTime=1.0`，`moveMultiplier=0.5`；所有关卡均预置 **1 个 `trap_335_totalattack`**（无任何手牌 `tokenCards`）。

### 2.1 全战斗关卡档位参数表

| 代号 | 难度 | 关卡名 | `stageId` | 尺寸 | `lim` | `lp` | `cost` | 特殊地形（格数） | Runes（含突袭词条） |
|---|---|---|---|---|---:|---:|---|---|---|
| SR-TR-1 | NORMAL | 月影 | `act54side_tr01` | 9×7 | 2 | 3 | 10/99 | `replace_wall`×1 | 无 |
| SR-1 | NORMAL | 月出 | `act54side_01` | 9×7 | 8 | 3 | 15/99 | 无 | 无 |
| SR-2 | NORMAL | 月涌 | `act54side_02` | 11×7 | 8 | 3 | 10/99 | `replace_road`×2, `replace_wall`×1, `fence_bound`×2 | 无 |
| SR-3 | NORMAL | 月晕 | `act54side_03` | 9×7 | 8 | 3 | 10/99 | 无 | 无 |
| SR-4 | NORMAL | 月移 | `act54side_04` | 11×8 | 8 | 3 | 10/99 | `telin`×2, `telout`×3 | 无 |
| SR-5 | NORMAL | 月斜 | `act54side_05` | 11×7 | 8 | 3 | 10/99 | `telin`×1, `telout`×1 | 无 |
| SR-6 | NORMAL | 月蚀 | `act54side_06` | 11×8 | 8 | 3 | 10/99 | `hole`×4 | 无 |
| SR-7 | NORMAL | 月悬 | `act54side_07` | 11×8 | 8 | 3 | 10/99 | `replace_wall`×2 | 无 |
| SR-8 | NORMAL | 月满 | `act54side_08` | 13×8 | 9 | 3 | 15/99 | `replace_road`×3, `replace_wall`×3, `telin`×2, `telout`×2, `fence_bound`×5 | 无（BOSS `enemy_1589_pppdth` Lv0） |
| SR-EX-1 | NORMAL / 4★ | 欲求之础 | `act54side_ex01` / `#f#` | 13×9 | 8 | 3 / 1 | 20/99 | `replace_road`×2, `replace_wall`×2 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `global_cost_recovery_mul(scale=2)` |
| SR-EX-2 | NORMAL / 4★ | 封闭之柱 | `act54side_ex02` / `#f#` | 11×7 | 8 | 3 / 1 | 15/99 | `replace_road`×2, `replace_wall`×2, `fence_bound`×3 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `global_cost_recovery_mul(scale=0)`, `global_initial_cost_add(value=35)` |
| SR-EX-3 | NORMAL / 4★ | 否定之壁 | `act54side_ex03` / `#f#` | 11×8 | 8 | 3 / 1 | 15/99 | `replace_road`×2, `replace_wall`×2, `fence_bound`×6 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `enemy_attackradius_mul(enemy='enemy_10192_ppprpr', scale=2)` |
| SR-EX-4 | NORMAL / 4★ | 反刍之堂 | `act54side_ex04` / `#f#` | 11×9 | 8 | 3 / 1 | 15/99 | `replace_road`×2, `replace_wall`×2, `fence_bound`×3 | 4★: `lp=1`, `mul(atk=1.2, def=1.2, max_hp=1.5)` |
| SR-EX-5 | NORMAL / 4★ | 刻板之廊 | `act54side_ex05` / `#f#` | 11×9 | 8 | 3 / 1 | 15/99 | `replace_wall`×1 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `mul(enemy='enemy_10190_pppham_2', max_hp=1.5)` |
| SR-EX-6 | NORMAL / 4★ | 解离之梁 | `act54side_ex06` / `#f#` | 11×8 | 8 | 3 / 1 | 10/99 | `replace_wall`×1 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `level_hidden_group_enable(key='h')` |
| SR-EX-7 | NORMAL / 4★ | 激越之拱 | `act54side_ex07` / `#f#` | 11×9 | 8 | 3 / 1 | 5/99 | `hole`×48, `replace_road`×2, `replace_wall`×2 | NORM: `enable('normal')`; 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `enable('raid')` |
| SR-EX-8 | NORMAL / 4★ | 虚无之顶 | `act54side_ex08` / `#f#` | 13×9 | 8 | 3 / 1 | 10/99 | `replace_road`×6, `replace_wall`×6, `telin`×5, `telout`×1 | 4★: `lp=1`, `mul(1.2,1.2,1.2)`, `char_cost_mul(scale=3)`（BOSS Lv1） |

### 2.2 全 8 条 `hiddenGroup` 动作清单

| 关卡 | `hiddenGroup` | 难度生效 | Wave/Frag/Action | Enemy Key | `count` | `preDelay` | 说明 |
|---|---|---|---|---|---:|---:|---|
| `SR-EX-6` | `h` | 4★ | `w4f0a2` | `enemy_10188_pppdp_2` | 1 | 4.0s | 突袭额外刷新 1 只咆哮铳 |
| `SR-EX-7` | `normal` | NORMAL | `w2f0a3`, `w2f0a5` | `enemy_10192_ppprpr` | 各 1 | 9.0s | 普通波次 2 只挥铳圣像 |
| `SR-EX-7` | `raid` | 4★ | `w0f0a1`(1s), `w1f0a1`(2s), `w2f0a1`(9s), `w2f0a2`(13s), `w2f0a4`(9s) | `enemy_10192_ppprpr` | 各 1 | 见左 | 突袭波次 5 只挥铳圣像 |

---

## 3. 核心活动机制规格

### 3.1 伤害相性（P3R）与【倒地】状态

所有「月行水上」敌人均持有三槽位黑板 `TotalAttack.PHYSICAL` / `TotalAttack.MAGICAL` / `TotalAttack.ELEMENT`，以及击破阈值 `TotalAttack.weak_max` 与倒地时长 `TotalAttack.fall_duration`：

- **相性枚举值**（与 `ak_tactic/battle/p3r.py`、`rios-sim/enemy_derive.go` 完全一致）：
  - `0` = **弱点 (`P3R_WEAK`)**
  - `1` = **正常 (`P3R_NORMAL`)**
  - `2` = **免疫 (`P3R_IMMUNE`)**
  - `3` = **反射 (`P3R_REFLECT`)**
- **弱点 (`0`) 规则**：
  - **物理/法术弱点**：未处于【倒地】时，实际受到对应类型伤害后，累积**等同于受伤前后生命值变化量（实际掉血量 `dealt`，不含被屏障/护盾吸收部分）**的击破值；累计值 `>= weak_max` 时立即清空计量并进入【倒地】。
  - **元素弱点**：未处于【倒地】时，任意元素损伤爆发时立即清空计量并进入【倒地】。
  - **固定弱点联动**：物理与法术弱点**有且仅有其一**时，单位持有该伤害类型的「固定弱点」，会直接决定「弱点伤害」（如赤刃明霄陈）的输出伤害类型。
  - **弱点失效（抑制）**：可被外部效果暂时抑制（`pppdp`【炸膛增益】触发的 10s 狂暴、`pppmag` 屏障光环、`pppham` 未被阻挡、`pppdth` 恢复模式）；弱点失效期间不再累积击破值，也不因元素爆发倒地（PRTS 注：不影响固定弱点判定）。
- **免疫 (`2`) 规则**：
  - 受到对应类型伤害前，令该伤害归零（`amount = 0`）；元素免疫还会令所受元素损伤归零。
  - 真实伤害（`TRUE`）不落任何相性槽，不受免疫/反射影响，也不累积击破值。
- **反射 (`3`) 规则**：
  - 在免疫（归零伤害/损伤）的基础上，将**归零前的伤害/损伤量的 10%** 以无途径真实持续伤害形式返还给来源干员（直接选中）。
- **【倒地】(`Downed`) 状态**：
  - 本质为 Buff（非模式切换），持续 `fall_duration` 秒：
    1. 开始时附加等时长的**晕眩**（无法移动/攻击/施法；注意 BOSS `pppdth` 未倒地时晕眩免疫，但仍可因弱点击破而倒地并进入晕眩）。
    2. 持续期间**不可阻挡**且**嘲讽等级 -1**。
    3. 【倒地】结束时（自然到期或被全场总攻击提前解除），恢复正常状态（BOSS `pppdth` 倒地自然结束时切换形态；被全场总攻击解除倒地是否切形态见 4.2 节）。

### 3.2 预置装置：全场总攻击 (`trap_335_totalattack`)

- **黑板参数**（`character_table.json` -> `TalentTotalAttack`）：
  - `trigger_cd = 8.0`
  - `attack@base_atk = 15000.0`
  - `attack@atk_scale = 1.0`
  - `attack@all_atk_scale = 1.0`
- **精确触发与结算时序**（PRTS rev 428513）：
  1. 装置自身无敌、不可阻挡、孤立、禁疗、不占部署位、不可手动撤退。
  2. **每 `0.1s` 轮询检测一次**：当场上**所有存活且非消失状态、且持有伤害相性（P3R）的敌方单位**（至少 1 名）**全部处于【倒地】状态**，且不处于 8 秒触发冷却期内时，触发「全场总攻击」。
     - 关键推论：无任何弱点的 `enemy_10192_ppprpr`（挥铳圣像）无法倒地，只要它在场，全场总攻击就**永远无法触发**。
  3. **触发后 `+0.1s`**：直接选中全场所有**角色类我方干员**（不含装置/召唤物），刷新装置攻击力增益为 `(15000 + Σ 所选干员当前攻击力) × 1.0`。
  4. **触发后 `+0.8s`**：对全场所有敌方单位（可对空）造成 **装置攻击力 × 100%** 的**无来源近战途径真实伤害**，随后**立即解除全场所有敌方单位的【倒地】效果**。
  5. **冷却**：触发后的 `8.0s`（`trigger_cd`）内无法再次触发。

### 3.3 特殊地形：交接！(`tile_replace_road` / `tile_replace_wall`)

- **gamedata 配置**：
  - `tile_replace_road`：`LOWLAND` / `MELEE` / `passableMask=ALL` / `blackboard: [{key: "respawn_time", value: 0.2}]`
  - `tile_replace_wall`：`HIGHLAND` / `RANGED` / `passableMask=FLY_ONLY` / `blackboard: [{key: "respawn_time", value: 0.2}]`
- **PRTS 机制（rev 449589）**：
  - 地块上已有干员时，允许在其上**重叠部署**满足高度/部署类型的新干员进行接力（要求当前**可部署人数 > 0**）。
  - 部署新干员的同时令原干员离场，且原干员本次的**再部署时间 × 20%**（`respawn_time = 0.2`，Cardbuff 口径）。

---

## 4. 全 21 种敌人与首领机制清单

### 4.1 敌人面板与 P3R 相性总表（双源核对）

> 相性简写：`W`=弱点(0)，`N`=正常(1)，`I`=免疫(2)，`R`=反射(3)；格式为 `物/法/元`。

| Enemy ID | 名称 | 级别 | Lv | HP | ATK | DEF | RES | MS | BAT | RNG | WT | LP | 途径 | P3R (物/法/元) | `weak_max` / `fall` | 特有机制摘要 |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|---|---|---|
| `enemy_10184_pppsbr` | 滴答冰淇淋 | 普通 | 0 | 17000 | 320 | 150 | 0 | 0.8 | 2.5 | 0 | 1 | 1 | 近战/地 | `W/W/W` | 2000 / 15s | 标准杂兵 |
| `enemy_10184_pppsbr_2` | 刺溜冰淇淋 | 普通 | 0 | 20000 | 420 | 150 | 0 | 0.8 | 2.5 | 0 | 1 | 1 | 近战/地 | `W/W/W` | 2000 / 15s | EX 强化版 |
| `enemy_10185_pppshd` | 吵闹收音机 | 普通 | 0 | 35000 | 750 | 1500 | 0 | 0.7 | 3.5 | 0 | 3 | 1 | 近战/地 | `N/W/W` | 2000 / 15s | 高甲 |
| `enemy_10185_pppshd_2` | 沉默收音机 | 普通 | 0 | 40000 | 750 | 1750 | 0 | 0.7 | 3.5 | 0 | 3 | 1 | 近战/地 | `N/W/W` | 2000 / 15s | EX 强化版 |
| `enemy_10186_ppparc` | 蹦跶羽兽 | 普通 | 0 | 27000 | 320 | 50 | 0 | 0.9 | 3.0 | 2.0 | 2 | 1 | 远程/地 | `W/N/N` | 2000 / 15s | 近地悬浮（晕/睡→坠落；冻/缚地→预坠落→落地） |
| `enemy_10186_ppparc_2` | 蹒跚羽兽 | 普通 | 0 | 31000 | 420 | 50 | 0 | 0.9 | 3.0 | 2.0 | 2 | 1 | 远程/地 | `W/N/N` | 2000 / 15s | EX 强化版 |
| `enemy_10187_pppwiz` | 失恋花束 | 普通 | 0 | 28000 | 500 | 150 | 50 | 0.8 | 4.0 | 2.2 | 2 | 1 | 远程/法 | `W/N/I` | 2000 / 15s | 元素免疫（伤害与损伤归零） |
| `enemy_10187_pppwiz_2` | 离婚花束 | 普通 | 0 | 33000 | 650 | 150 | 50 | 0.8 | 4.0 | 2.2 | 2 | 1 | 远程/法 | `W/N/I` | 2000 / 15s | EX 强化版 |
| `enemy_10188_pppdp` | 结巴铳 | 精英 | 0 | 22000 | 450 | 600 | 10 | 1.0 | 2.7 | 0 | 2 | 1 | 近战/地 | `N/N/W` | 4000 / 10s | 技能 `AttackSelf`【炸膛】 |
| `enemy_10188_pppdp_2` | 咆哮铳 | 精英 | 0 | 30000 | 450 | 600 | 10 | 1.0 | 2.7 | 0 | 2 | 1 | 近战/地 | `N/N/W` | 4000 / 10s | EX 强化版 |
| `enemy_10189_pppmag` | 伤眼路灯 | 精英 | 0 | 42000 | 650 | 300 | 99 | 0.6 | 5.0 | 2.5 | 2 | 1 | 远程/法 | `W/I/W` | 4000 / 10s | 25% 最大生命屏障 + 十字溅射 + 屏障存在时范围弱点失效 |
| `enemy_10189_pppmag_2` | 吓人路灯 | 精英 | 0 | 50000 | 650 | 300 | 99 | 0.6 | 5.0 | 2.5 | 2 | 1 | 远程/法 | `W/I/W` | 4000 / 10s | EX 强化版 |
| `enemy_10190_pppham` | 几点了钟 | 精英 | 0 | 55000 | 1350 | 99999 | 10 | 0.8 | 3.5 | 0 | 3 | 1 | 近战/地 | `I/W/W` | 4000 / 10s | 未阻挡时弱点失效；攻击 2 次后下次攻击 7s 晕眩 |
| `enemy_10190_pppham_2` | 不知道钟 | 精英 | 0 | 65000 | 1600 | 99999 | 10 | 0.8 | 3.5 | 0 | 3 | 1 | 近战/地 | `I/W/W` | 4000 / 10s | EX 强化版 |
| `enemy_10191_pppgst` | 没办法车 | 普通 | 0 | 20000 | 0 | 200 | 0 | 1.4 | 1.0 | 0 | 1 | 0 | 不攻/地 | `N/W/N` | 2000 / 15s | 不可阻挡、漏怪不扣血、死亡 +50 费用 (`Talent1.cost=50`) |
| `enemy_10191_pppgst_2` | 生气车 | 普通 | 0 | 20000 | 0 | 2000 | 0 | 1.4 | 1.0 | 0 | 1 | 0 | 不攻/地 | `N/W/N` | 2000 / 15s | 同上（高甲，SR-EX-2） |
| `enemy_10191_pppgst_3` | 困惑车 | 普通 | 0 | 20000 | 0 | 1000 | 30 | 1.4 | 1.0 | 0 | 1 | 0 | 不攻/地 | `N/W/N` | 2000 / 15s | 同上（SR-EX-2） |
| `enemy_10191_pppgst_4` | 难过车 | 普通 | 0 | 20000 | 0 | 500 | 60 | 1.4 | 1.0 | 0 | 1 | 0 | 不攻/地 | `N/W/N` | 2000 / 15s | 同上（SR-EX-2） |
| `enemy_10191_pppgst_5` | 无聊车 | 普通 | 0 | 20000 | 0 | 200 | 90 | 1.4 | 1.0 | 0 | 1 | 0 | 不攻/地 | `N/W/N` | 2000 / 15s | 同上（高抗，SR-EX-2） |
| `enemy_10192_ppprpr` | 挥铳圣像 | 精英 | 0 | 25000 | 1500 | 1000 | 40 | 0.7 | 2.0 | 1.5 | 4 | 1 | 远程/飞 | `N/N/N` | 4000 / 10s | 飞行、静态刚体、**无弱点无法倒地**（卡死全场总攻击） |
| `enemy_1589_pppdth` | “死志的凝结” | 领袖 | 0 / 1 | 150k / 180k | 650 / 750 | 600 / 800 | 20 | 0.7 | 6.0 | 2.6 | 7 | 2 | 远程/法 | 见形态 | 6000 / 5s | 双形态切换 + 10s 重生全场 6 击 + 反射 +【最后的奖赏】 |

### 4.2 关键精英与首领详细规则

1. **结巴铳 / 咆哮铳 (`enemy_10188_pppdp` / `_2`) — 技能 `AttackSelf`【炸膛】**：
   - 参数：`initCooldown=5`, `cooldown=5`, `self_damage=100`, `attr_duration=10`, `move_speed=2`, `attack_speed=1`。
   - 效果：令全场所有其他持有 P3R 相性的敌人（自身不可获得）获得无限持续的【炸膛增益】（直至该敌人【倒地】开始时解除），随后对自身造成 100 真实伤害。
   - 【炸膛增益】期间：① `NORMAL` 槽位变为 `IMMUNE`；② 任一 `IMMUNE`/`REFLECT` 槽位归零伤害或损伤时，受益者获得 `10s` 狂暴（攻速 `+100%`、移速 `×2.0`、弱点效果暂时失效；不可刷新，随【炸膛增益】解除而提前解除）。
2. **伤眼路灯 / 吓人路灯 (`enemy_10189_pppmag` / `_2`)**：
   - 参数：`Shield.shield_hp_ratio = 0.25`。
   - 出场获得 `0.25 × MaxHP` 的物理/法术伤害屏障；屏障存在期间，自身攻击范围（`2.5` 格）内所有敌方单位的弱点效果暂时失效。
   - 普攻对主目标造成 100% ATK 近战途径法术伤害，并对主目标周围十字 4 格（`x-5` 除中心）内所有我方单位（无视迷彩、不可对空）造成 100% ATK 远程途径法术伤害。
3. **几点了钟 / 不知道钟 (`enemy_10190_pppham` / `_2`)**：
   - 参数：`PowerAttackTrigger.trigger_cnt = 2`, `PowerAttackTrigger.attack@stun = 7`。
   - 未被阻挡时，自身弱点效果暂时失效；普攻累计命中 2 次后，下一次普攻附加 `7.0s` 晕眩并清空计数。
4. **首领：“死志的凝结” (`enemy_1589_pppdth`, Lv0 = SR-8, Lv1 = SR-EX-8)**：
   - **抗性**：免疫冻结、恐惧、战栗、沉睡、沉默、浮空、缚地、诱导、麻痹（9 项）；未处于【倒地】时免疫晕眩。
   - **第一形态 (`Mode_A`，初始)**：
     - `Mode_A.attack_speed = +50`，相性 `W/I/N`（重生后为 `W/R/N`），切换进入时清空击破值并获 `5s` 无敌。
     - 【未来的期盼】普攻累计 `2` 次（`Mode_A.trigger_cnt=2`）后，下次普攻为近战途径物理伤害，倍率 `2.5`（Lv0）/ `3.5`（Lv1）（`Mode_A.attack@power_atk_scale`），切形态清空计数。
     - 【倒地】结束时切换为 `Mode_B`。
   - **第二形态 (`Mode_B`)**：
     - 移速提升至 `200%`（注：gamedata Lv0 `Mode_B.move_speed=2`, Lv1 `Mode_B.move_speed=1`；PRTS 两侧均记为 200%，建模以 `move_speed` 乘区语义为准并核对 Lv1 行为），且**不可阻挡**；相性 `I/W/N`（重生后为 `R/W/N`）；进入时清空击破值并获 `5s` 无敌。
     - 【过去的悔恨】普攻累计 `2` 次后，下次普攻为近战途径 **6 连击**，每击对攻击范围（`2.6` 格）内所有我方单位造成 `0.6 × ATK` 物理伤害（不可对空）。
     - 【倒地】结束时切换为 `Mode_A`。
   - **重生与恢复模式 (`TalentReborn` + `Reborn`)**：
     - 首次 HP 归零后经历 `0.1s` 重生（回复 1% HP），进入**恢复模式**：无敌、不可阻挡、失衡免疫、自缚、弱点失效。
     - 持续 `10s` 每 `0.1s` 回复 1% MaxHP（共回满），期间普攻范围扩至全场，对所有我方单位造成 `0.5 × ATK` 近战途径法术伤害（最多 `6` 次，`Reborn.attack@attack_trigger_cnt=6`）。
     - `10.33s` 后重置【最后的奖赏】冷却，切换至**另一形态**（若进入重生时已处于【倒地】，则进入与该次【倒地】相同的形态），并获得永久增益：自身所有 `IMMUNE` 槽位升级为 `REFLECT`（10% 真实伤害反伤）。
   - **技能 `Skill_Revelation`【最后的奖赏】**（仅重生后可用）：
     - `initCooldown=25`, `cooldown=30`, `idle_duration=5`（PRTS 实测蓄力 `5.33s`）, `hp_ratio=0.99`, `disarmed_duration=7`。
     - 蓄力 `5.33s`（可被【倒地】打断）后，对全场所有我方单位造成 `当前最大生命值 × 99%` 的无途径真实伤害（**不会致命**，至少留 1 HP）。
     - 蓄力完成后获得 `7.0s` 强制缴械 + 自缚（无法攻击和移动）。

---

## 5. `rios-sim/activity_plugin_ext.go` 映射与缺失引擎钩子分析

### 5.1 可直接复用现有 `activity_plugin_ext.go` 的部分

| 活动机制 | 对应现有钩子 | 说明 |
|---|---|---|
| 关卡识别与全局状态初始化 (`trap_335_totalattack`、交接格坐标表) | `ActivityMechSpecBuilder` + `ActivityBattleStarter` | 在 `mech/act54side.go` + `enemy_act54side.go` 的 `init()` 零冲突注册 |
| 敌人 P3R 动态状态/屏障/形态初始化 | `ActivityEnemyInitializer` | 通过 `setEnemyActState(e, "act54side", &act54EnemyState{...})` 挂载 |
| 全场总攻击 0.1s 轮询 / +0.1s 算攻 / +0.8s 结算 / 8s CD、炸膛 CD、BOSS 重生恢复模式与【最后的奖赏】蓄力 | `ActivityEnemyTicker` | 在 `TickEnemies(ctx, dt, t)` 统一推进 |
| BOSS `Mode_B` 移速、炸膛狂暴移速 | `ActivityEnemySpeedScaler` | `EnemyMoveSpeedMul(e)` |
| BOSS `Mode_A` +50 攻速、炸膛狂暴 +100% 攻速 | `ActivityEnemyAspdModifier` | `EnemyAspdDelta(e)` |
| `pppmag` 十字溅射、`pppham` 2 击 7s 晕、`pppdth` 特殊普攻（250%/350% 单体、6×60% 范围、重生 6×50% 全场） | `ActivityEnemyAttackOverride` + `ActivityEnemyAttackHitHook` | 覆写普攻与命中计数 |
| `pppgst` 死亡 +50 DP、BOSS 首次死亡进入重生恢复模式 | `ActivityEnemyDeathHook` | `OnEnemyDeath`（`KillCost` 亦已由 `enemy_derive.go` 派生，可复核是否重复给费） |

### 5.2 需要补齐的引擎钩子（共 5 项，按优先级排序）

1. **(P0) 敌人带类型伤害拦截与实伤回传钩子 (`ActivityEnemyTypedDamageHook`)**
   - **现状缺口**：`activity_plugin_ext.go:107` 的 `FilterEnemyDamage(e, amount, src)` 缺少 `dmgType`（`"physical"` / `"magic"` / `"true"` / `"elemental"`）参数，且 `sim.go:479` 的 `e.p3rImmune(slot)` 仅读取静态 `e.spec.P3R`，无法感知动态相性（BOSS 切形态/反射、炸膛增益、路灯屏障、未阻挡钟）。
   - **需求**：在 `sim.go` 敌人受伤汇点提供 `FilterEnemyDamageTyped(e, amount, dmgType, src)`（处理免疫归零、反射 10% 真实伤害反伤、炸膛触发狂暴、`pppmag` 25% 屏障吸收）与 `OnEnemyDamagedTyped(e, dealt, dmgType, src)`（按实际掉血量 `dealt` 累积物理/法术弱点击破值并触发【倒地】）。
2. **(P0) 敌人元素损伤与元素爆发活动钩子 (`ActivityEnemyElementHook`)**
   - **现状缺口**：`element_sim.go:36` (`applyElementDamage`) 与 `element_sim.go:63` (`triggerElementBurst`) 目前无活动层钩子。
   - **需求**：
     - `FilterEnemyElementInjury(e, kind, amount, attacker) float64`：元素免疫/反射时归零损伤（反射返还 10% 真实伤害；炸膛增益时触发 10s 狂暴）。
     - `OnEnemyElementBurst(e, kind, attacker, now)`：元素弱点未失效且未倒地时，元素爆发立即清空击破值并触发【倒地】。
3. **(P1) 活动关卡缺失 Rune 补齐 (`global_cost_recovery_mul`、`global_initial_cost_add`、`enemy_attackradius_mul`、全局 `char_cost_mul`)**
   - **现状缺口**：`SR-EX-1`（回费 ×2）、`SR-EX-2`（回费 ×0 + 初始费 +35）、`SR-EX-3`（圣像射程 ×2）、`SR-EX-8`（全体干员费用 ×3，无 `char` 键）的突袭词条在 `stage_pack_loader.go` / `mechspec.go` 中尚未完整生效。
   - **需求**：在 `ParseRuneMuls` / `LoadStageFromPack` / `sim.go` 费用恢复计算处补齐这 4 个通用 rune。
4. **(P1) 「交接！」地块重叠部署与 0.2× 再部署时间 (`tile_replace_road` / `tile_replace_wall`)**
   - **现状缺口**：`sim.go` 部署路径拒绝向已占用格部署新干员，且无地块触发的 `0.2×` 再部署时间倍率。
   - **需求**：在部署逻辑允许对 `tile_replace_road`/`tile_replace_wall` 上已部署干员执行接力替换（检查剩余部署位 > 0），令原干员撤退并将本次再部署时间乘以 `0.2`。
5. **(P2) `enemy` 侧【倒地】晕眩绕过 BOSS 晕眩免疫 + 嘲讽 -1**
   - **现状缺口**：`pppdth` 未倒地时 `stunImmune=true`，但【倒地】必须能强制使其进入 `fall_duration` 晕眩、不可阻挡且嘲讽 -1，同时保留其平时对干员技能晕眩的免疫。
   - **需求**：在 `enemy` 上支持活动层驱动的强制倒地晕眩（或 `downedUntil` 字段，在移动/攻击/阻挡/嘲讽/晕眩免疫判定中优先检查）。
