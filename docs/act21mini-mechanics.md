# 故事集「丛林症结」(`act21mini` / `BD`) 双源权威机制规格

- **创建日期**: 2026-12-12
- **最后更新日期**: 2026-12-12
- **机制形态**: 故事集混合复用型活动，集中复用三套大型 SideStory 机制子系统（**水晶箭行动**掩体/直击、**绿野幻梦**动力装甲/唤醒、**孤星**重力/行星碎屑）
- **取证范围**:
  1. PRTS Wiki 完整页面抓取（`丛林症结` rev `408287`，SHA256 `a588affa3369d6f3170456fafa1d3320f1370ca2979b700d412e44b3cac51338`，329282 bytes，2026-12-12T12:11:31Z）+ `data/enemydb.sqlite`（全 27 种敌人词条、天赋、技能与抗性）
  2. 本地 `gamedata`（`stage_table.json`、`character_table.json`、`skill_table.json`、`enemy_database.json`、`enemy_handbook_table.json`、以及 `data/gamedata/map.ark-nights.com/levels/activities/act21mini/` 下全部 10 个关卡 JSON）
- **仓外临时取证缓存**: `D:\home\DSH\ak-tactic-worklog\act21mini-audit`
- **关卡包状态**: `data/stages_act21mini.sqlite` 已构建并通过 `--verify`（18 战斗档位、1581 地块、445 路线、115 预置装置、648 出怪、`enemy_db_checked=True`）。

---

## 1. 活动与关卡全览（18 战斗档位，0 纯剧情关）

全部 10 个关卡 JSON 对应 **18 个战斗档位**（`BD-1..8` 普通/突袭 16 档 + `BD-S-1..2` 普通 2 档），无 `env_system_new`，无 `useDb:false` 本地敌人；全局 `costIncreaseTime=1.0`，`moveMultiplier=0.5`。

### 1.1 全战斗关卡档位参数表

| 代号 | 难度 | 关卡名 | `stageId` | 尺寸 | `lim` | `lp` | `cost` | 机制家族 | 特殊地形 | 预置装置 `tokenInsts` / 手牌 `tokenCards` | Runes（含突袭词条） |
|---|---|---|---|---|---:|---:|---|---|---|---|---|
| BD-1 | NORM / 4★ | 消耗品 | `act21mini_01` / `#f#` | 11×7 | 8 | 3 / 1 | 10/99 | A (掩体/直击) | `telin`×1, `telout`×1 | `sheltk`×6 | 4★: `lp=1`, `mul(1.2×3)`, `enable('normal')`（移除 2 个掩体） |
| BD-2 | NORM / 4★ | 门后世界 | `act21mini_02` / `#f#` | 11×8 | 8 | 3 / 1 | 10/99 | B (动力装甲) | `fence_bound`×2 | `bgarmn`×3, `rmtarmn`×3; branches `line_02..08` | NORM: `enable('normal')`; 4★: `lp=1`, `mul(1.2×3)`, `enable('raid')` |
| BD-3 | NORM / 4★ | “嘀嗒嘀嗒” | `act21mini_03` / `#f#` | 12×8 | 8 | 3 / 1 | 10/99 | A (掩体/爆炸物) | `telin`×2, `telout`×1, `fence_bound`×2 | `barrel`×8, `sheltk`×5 | 4★: `lp=1`, `mul(1.2×3)`, `enemy_skill_cd_mul(gunsho, 0.75)` |
| BD-4 | NORM / 4★ | 失控沙盒 | `act21mini_04` / `#f#` | 12×8 | 8 | 3 / 1 | 10/99 | C (重力/碎屑) | `hole`×12, `ristar_road_forbid`×18, `grvtybtn`×2 | `gractrl`×1 | 4★: `lp=1`, `mul(1.2×3)`, `enable('raid')` |
| BD-5 | NORM / 4★ | 入职邀请 | `act21mini_05` / `#f#` | 11×8 | 8 | 3 / 1 | 10/99 | A (掩体/战术卡) | 无 | `barrel`×4, `sheltk`×7; cards: `rnfcar`×4, `ads`×3, `edd`×2 (均 hidden) | 4★: `lp=1`, `mul(1.2×3)`, `forbid('(3,5)\|(4,6)\|(2,6)')` |
| BD-6 | NORM / 4★ | 实验守则 | `act21mini_06` / `#f#` | 12×8 | 8 | 3 / 1 | 10/99 | C (重力/碎屑) | `fence_bound`×2, `ristar_road_forbid`×7, `ristar_road`×1, `hole`×1, `grvtybtn`×2 | `gractrl`×1 | 4★: `lp=1`, `mul(1.2×3)`, `char_blockcnt_add(-1)` |
| BD-7 | NORM / 4★ | 不断电 | `act21mini_07` / `#f#` | 10×8 | 8 | 3 / 1 | 10/99 | A (掩体/战术卡) | `fence_bound`×1, `telin`×1, `telout`×1 | `sheltk`×12; cards: `rnfcar`×4, `ads`×3, `edd`×2 (均 hidden) | NORM: `enable('normal')`; 4★: `lp=1`, `mul(1.2×3)`, `enable('raid')` |
| BD-8 | NORM / 4★ | 演算的终点 | `act21mini_08` / `#f#` | 12×8 | 8 | 3 / 1 | 10/99 | B (唤醒首领) | `fence_bound`×1 | `bgarmn`×2, `rmtarmn`×2; branches `line_01..04` | 4★: `lp=1`, `mul(1.2×3)`, `mul(enemy_1253_lysytc, max_hp=1.3)` |
| BD-S-1 | NORMAL | “绝不后退” | `act21mini_s01` | 11×7 | 8 | 3 | 10/99 | A (掩体/直击) | 无 | `sheltk`×4 | 无 |
| BD-S-2 | NORMAL | “试启动” | `act21mini_s02` | 10×7 | 7 | 3 | 20/99 | A + 泥岩巨像 | 无 | `sheltk`×3 | 无（注：JSON 内含未启用的 4★ rune，但 `stage_table` 仅开放 NORMAL） |

### 1.2 全 17 条 `hiddenGroup` 动作与 `branches` 清单

- **`BD-1` (`normal`, 4★ 启用)**：`w0f0a0..1` `WITHDRAW_PREDEFINED` 撤除 `trap_141_sheltr#5` 与 `trap_141_sheltr#8`（突袭少 2 个掩体）。
- **`BD-2` (`normal` / `raid`)**：普通刷 `enemy_1251_lysyta`×8（4 波各 2）；突袭替换为 `enemy_1252_lysytb`×8。
- **`BD-4` (`raid`, 4★)**：额外刷 `enemy_1327_cbrokt`×4（`w0f1a5`, `w0f2a4`, `w0f3a9`×2）。
- **`BD-7` (`normal` / `raid`)**：普通/突袭各自按时间轴刷 `enemy_1406_chghmr`×2（突袭首波提前至 `3s`）。
- **`branches`（动力装甲激活出怪）**：
  - `BD-2`：`line_02/03/04` 对应 `enemy_1255_lybgpa`（R-31，route 0/1/2）；`line_06/07/08` 对应 `enemy_1256_lyacpa`（R-11，route 3/4/5）。
  - `BD-8`：`line_01/02` 对应 `enemy_1255_lybgpa`（route 0/1）；`line_03/04` 对应 `enemy_1256_lyacpa`（route 2/3）。

---

## 2. 三大复用机制子系统规格

### 2.1 子系统 A：作战专用掩体、直击与战术装置（水晶箭行动体系）

- **`trap_183_sheltk`（作战专用掩体）**：
  - 阻挡敌方视线与「直击」弹道，**不会被敌人远程攻击**（可被近战破坏）；被 `trap_143_rnfcar` 加固后进入 Lv30「已加固」形态：`max_hp +100%`、`def +100%`（`hp_ratio=1.0, max_hp=1.0, def=1.0`）。
- **`trap_142_barrel`（源石爆炸物）**：
  - 被击破时爆炸，对周围所有单位造成 `3000` 物理伤害（`atk_scale=1.0`，对掩体 `sheltr_atk_scale=2.0`）并晕眩 `5.0s`。
- **战术手牌（`BD-5`, `BD-7` 中 `hidden=true`）**：
  - `trap_143_rnfcar`（封阻加固装置，`sktok_rnfcar`）：加固前方掩体（HP/DEF +100%）。
  - `trap_144_ads`（临时掩护装置，`sktok_ads`）：消除周围敌人的「直击」子弹最多 `4` 次（`trigger_time=4.0, block_cnt=4.0, duration=5.0, shield_time=1.0`）。
  - `trap_145_edd`（诡雷布设装置，`sktok_edd`）：向前方发射侦测线（遇高台止），敌人触碰安装炸弹（`value=2000.0`, `stun=5.0s`, `projectile_time=1.0s`），可引爆源石爆炸物。
- **「直击」与「暴露」机制**：
  - `enemy_1403_gunsho` / `_2`、`enemy_1404_msnip` 与我方处于同行/同列直线且无掩体遮挡时发射直击弹道，命中首个单位（含掩体）。
  - `enemy_1402_tgshd`（受击使攻击者暴露 `5s`）与 `enemy_1407_hummbd`（死亡使 `r=1.7` 我方暴露 `8s`）：暴露期间无法借掩体避开敌方视线，且受到伤害 `×1.2`（`Expose.damage_scale=1.2`）。

### 2.2 子系统 B：R 系列动力装甲与首领“唤醒”（绿野幻梦体系）

- **`trap_075_bgarmn`（R-31 重型动力装甲）& `trap_077_rmtarmn`（R-11 突击动力装甲）**：
  - 未激活时为免疫控制的敌方装置（`range_radius=1.0`），吸收进入范围内的多萝西实验体（`Dor-1/2` 击杀回 `50 SP`，`Dor-3` 击杀回 `100 SP`）；`enemy_1250_lyengs` 技能 `Charge` 可每 `30s` 为其持续 `10s` 每秒回复 `5%` MaxHP。
  - SP 满时（或首领“唤醒”进入二阶段强制充满 SP 时）立即启动，触发对应 `branches`（`line_01..08`）生成对应精英敌人 `enemy_1255_lybgpa` 或 `enemy_1256_lyacpa`。
- **首领 `enemy_1531_bbrain`（“唤醒”，`BD-8`）**：
  - `HP=37500, ATK=1200, DEF=650, RES=50, WT=10, LP=2`；失衡免疫、自缚、不可阻挡、免疫冻结/恐惧/沉睡/沉默/浮空/眩晕/诱导。
  - **伤害分摊 (`DamageSplit.damage_resistance=0.5`)**：场上存在多萝西实验体（`Dor-1/2/3`）时，所受伤害的 `50%` 转为生命流失平均分摊给场上所有实验体（不转移斩杀伤害）。
  - **一阶段**：
    - `Blink`（`initCD=50s, CD=38s`）：闪现至下一检查点（前后摇各 0.5s 保护），1s 后强制释放 `Aoe`【破碎愿景】（蓄力 `3s`，对全场我方造成 `500% ATK / 目标数` 近战物理伤害）。
    - `AttackLR`【旅程】（`initCD=5s, CD=5s`）：向左右发射弹道（速 3.0，最长 6s，半径 0.5，首击 `100% ATK` 物理）。
  - **重生与二阶段**：
    - 首次击败重生 `10s` 回满 100% HP，重生结束立刻充满全场所有未激活 R 系列动力装甲 SP，进入二阶段：`ATK +25%`（`M2.atk=0.25`），`AoeM2` 额外对远程位附加 `15 / 高台目标数` 秒晕眩，`AttackUDLR` 改为上下左右 4 向发射弹道。

### 2.3 子系统 C：重力感应机关与“行星碎屑”（孤星体系）

- **`tile_grvtybtn`（重力感应机关）& `trap_121_gractrl`（重力，`sktok_gractrl`）**：
  - `tile_grvtybtn`：`source_direction=0`, `activate_block_cnt=1`（部署阻挡数 ≥ 1 的干员可激活翻转重力方向）。
  - **全局重力修正（`sktok_gractrl` 黑板）**：
    - 我方干员朝向与重力同向：`attack_speed +25`；反向：`attack_speed -25`。
    - 敌方移动与重力同向：`move_speed ×1.2`（`mass_ristar=2.0`）；反向：`move_speed ×0.6`（`mass_ristar=0.9`）。
- **首领型机关单位 `enemy_1334_ristar`（“行星碎屑”，`BD-4`, `BD-6`）**：
  - `HP=12000, ATK=100, DEF=3300, RES=60, MS=4.5, WT=4, LP=0`；沿 `tile_ristar_road` / `tile_ristar_road_forbidden` 受重力滑动。
  - 碰撞敌我双方造成 `3000` 伤害（`HitEnemy.enemy_damage=3000`, `HitAlly.ally_damage=3000`；`HitEnemy.force=1`）；累计受击叠 `StarMark`（最高 80 层，满层 `DEF -4000`, `RES -80`, `damage_resistance 0.3`）；近身光环 `CloseAura.attack_speed = -25`；摧毁时触发 `DeathGlobalBuff.move_speed = +0.1`。

---

## 3. 全 27 种敌人面板与核心能力速查表

| Enemy ID | 名称 | 家族 | HP | ATK | DEF | RES | MS | BAT | RNG | WT | 关键机制 |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---|
| `enemy_1401_pogpro` / `_2` | 联合政府军犬 / pro | A | 2500 / 3500 | 320 / 380 | 100 | 20 | 1.9 | 1.4 | — | 0 | 高速近战 |
| `enemy_1402_tgshd` | 装甲侦察兵 | A | 11000 | 600 | 1200 | 0 | 0.7 | 3.0 | — | 4 | 受击使攻击者暴露 5s（易伤 1.2×，破掩体） |
| `enemy_1403_gunsho` / `_2` | 速射轻/劲弩手 | A | 4500 / 5500 | 350 / 400 | 180 / 250 | 10 | 0.9 | 2.0 | 直线 | 1 | 直击 3 连箭 100% 物理（initCD 2s, CD 5s） |
| `enemy_1404_msnip` | 重弩突袭者 | A | 6000 | 400 | 180 | 60 | 0.7 | 3.5 | 直线 | 1 | 隐匿；直击蓄力 1.4s 100% 法伤 + 5s 晕（CD 8s） |
| `enemy_1405_boomer` | 鲁莽掷弹兵 | A | 4000 | 450 | 700 | 60 | 0.7 | 2.8 | — | 3 | 首次未阻挡受击 4 向炸弹（200% 物理 r=1.1），随后 MS+0.7, WT-2 |
| `enemy_1406_chghmr` / `_2` | 战线推进/突破者 | A | 15k / 20k | 1350 / 1750 | 1000 | 0 | 0.8 | 5.0 | — | 4 | 非加固掩体 2.5× 伤；入场/解阻挡获强击（+80% ATK） |
| `enemy_1407_hummbd` | 远眺 | A | 4500 | 250 | 120 | 20 | 0.7 | 3.0 | 2.0 | 1 | 飞行；死亡使 r=1.7 我方暴露 8s（1.2×） |
| `enemy_1092_mdgint` | 泥岩巨像 | A/S2 | 100000 | 3000 | 700 | 30 | 0.4 | 7.0 | — | 5 | 超高面板精英（仅 BD-S-2） |
| `enemy_1249_lysdb` | 莱茵生命防卫科成员 | B | 4500 | 410 | 250 | 0 | 1.0 | 2.8 | — | 2 | 初始 1 层物/法护盾 |
| `enemy_1250_lyengs` | 莱茵生命工程科成员 | B | 6500 | 300 | 100 | 50 | 0.7 | 3.8 | 2.5 | 1 | 治疗未激活 R 装甲（5%/s × 10s，CD 30s） |
| `enemy_1251_lysyta` | Dor-1号失败品 | B | 2750 | 310 | 0 | 50 | 1.5 | 1.8 | — | 0 | 被 R 装甲吸收回 50 SP |
| `enemy_1252_lysytb` | Dor-2号复制体 | B | 8000 | 390 | 0 | 50 | 0.9 | 3.2 | 2.2 | 2 | 远程；被 R 装甲吸收回 50 SP |
| `enemy_1253_lysytc` | Dor-3号改造体 | B | 5000 | 500 | 1000 | 50 | 0.8 | 3.0 | — | 3 | 未阻挡减伤 50%；被 R 装甲吸收回 100 SP |
| `enemy_1255_lybgpa` | R-31重型动力装甲 | B | 25000 | 1600 | 1200 | 20 | 0.3 | 4.0 | — | 5 | 阻挡触发【超负载】10×75% 物理 + 2s 晕（CD 20s） |
| `enemy_1256_lyacpa` | R-11突击动力装甲 | B | 25000 | 1200 | 1200 | 20 | 0.3 | 5.0 | 5.0 | 5 | 未阻挡 4 目标 50% 远程物理；被阻挡 100% 近战 |
| `enemy_1531_bbrain` | “唤醒” (BOSS) | B | 37500 | 1200 | 650 | 50 | 0.1 | 5.0 | — | 10 | 50% 分摊、闪现+破碎愿景、旅程、重生激活全 R 装甲 |
| `enemy_1325_cbgpro` | 军用猎狗 | C | 3800 | 290 | 0 | 30 | 1.7 | 1.5 | — | 1 | 高速猎狗 |
| `enemy_1326_cbagen` | 特里蒙城防军 | C | 5800 | 400 | 150 | 40 | 1.2 | 1.5 | — | 1 | 命中阻挡 -1 (3s)；重力格上阻挡 ×0 (3s) |
| `enemy_1327_cbrokt` | 弧光突击队 | C | 5750 | 350 | 170 | 40 | 0.8 | 3.0 | 1.4 | 1 | 移速 > 基础或 > 0.9 持续 1s 起飞悬浮（MS+10%, RNG 179%） |
| `enemy_1328_cbjedi` | 弧光锋卫 | C | 10000 | 700 | 550 | 50 | 0.75 | 3.0 | — | 1 | 失衡移动每 0.066s 受 400 真伤 |
| `enemy_1329_cbshld` | 弧光镜卫 | C | 10000 | 700 | 3300 | 60 | 0.75 | 3.0 | — | 3 | 每次受击叠【抗性降低】（≥2 层生效，每层 DEF-50/RES-2，最高 80 层） |
| `enemy_1330_cbrush` | “肇事者”量产型 | C | 12000 | 1000 | 1100 | 0 | 1.1 | 5.0 | — | 3 | 占 3 阻挡；冲撞造成 40% ATK + MS×800 物理 |
| `enemy_1331_cbsisy` | “十字路口”量产型 | C | 15000 | 190 | 800 | 10 | 0.8 | 0.6 | — | 4 | 不停顿每秒 4 向 50% 法术弹道 + r=0.7 100% 法伤；推动碎屑 |
| `enemy_1334_ristar` | “行星碎屑” (BOSS) | C | 12000 | 100 | 3300 | 60 | 4.5 | — | — | 4 | 重力滚球，撞击敌我 3000 伤 + 叠层降抗 + 减速光环 |

---

## 4. `rios-sim/activity_plugin_ext.go` 映射与缺失引擎钩子分析

### 4.1 可复用现有接口

- `ActivityMechSpecBuilder` + `ActivityBattleStarter`：解析 `tokenInsts`（掩体/爆炸物/R装甲/重力器）、`tile_grvtybtn`、`branches` 与 4★ runes。
- `ActivityEnemyTicker`：推进重力方向翻转、行星碎屑滑动碰撞、R 装甲吸收实验体回 SP 与分支激活、唤醒闪现/破碎愿景/旅程、十字路口每秒 4 向弹道、弧光突击队起飞检测。
- `ActivityEnemySpeedScaler` / `ActivityOperatorAspdModifier`：直接驱动 `sktok_gractrl` 重力同向/反向移速（`×1.2 / ×0.6`）与攻速（`+25 / -25`）。
- `ActivityEnemyDamageFilter`：`Dor-3` 未阻挡 50% 减伤、`lysdb` 1 层护盾、`bbrain` 50% 伤害转 LifeLoss 分摊、`cbshld` 受击叠层降双抗。
- `ActivityEnemyAttackOverride` / `ActivityEnemyAttackHitHook`：`gunsho`/`msnip` 直击、`chghmr` 强击、`lybgpa` 超负载、`lyacpa` 4 目标远程、`cbagen` 降阻挡。

### 4.2 需要补齐的引擎钩子（共 5 项，均为跨活动通用能力）

1. **(P0) `branches` 延迟条件触发生成接口 (`simCtx.TriggerBranch(name)`)**
   - **缺口**：`BD-2`/`BD-8` 的 R-31 / R-11 动力装甲激活后需按 `branches[line_XX]` 生成敌人，目前 `Stage.Branches` 仅在 `stage.go` 解析，未在 `simCtx` 暴露给活动插件按需触发。
2. **(P0) 敌方单位动态阻挡消费 (`BlockConsume`) 与干员动态阻挡数减益 (`ActivityOperatorBlockModifier`)**
   - **缺口**：`enemy_1330_cbrush` 占用 3 阻挡、`BD-6` 4★ `char_blockcnt_add(-1)`、`enemy_1326_cbagen` 命中降阻挡 -1 / 重力格归 0（3s）均需在阻挡分配路径支持活动级修正（与 `act52side` 的 `klhjd` 2 阻挡共享同一需求）。
3. **(P1) 直线弹道与掩体视线遮挡系统 (`DirectShot` / `Shelter` 实体模型)**
   - **缺口**：`trap_183_sheltk`（掩体挡视线/抗远程/可加固）与 `trap_142_barrel`（可被敌我击破的爆炸物）、`trap_144_ads`（拦截直击弹道）需要统一的场地可破坏装置实体与直线射线碰撞辅助函数（可被 `act33side` 水晶箭行动完整复用）。
4. **(P1) `WITHDRAW_PREDEFINED` 波次动作与 `enemy_skill_cd_mul` / `char_blockcnt_add` Rune**
   - **缺口**：`BD-1` 4★ 通过 `WITHDRAW_PREDEFINED` 移除预置掩体；`BD-3` 4★ 使用 `enemy_skill_cd_mul(0.75)`（与 `act52side` `EX-5` 同需求）；`BD-6` 4★ 使用 `char_blockcnt_add(-1)`。
5. **(P2) `enemy` 动态防御/法抗修正钩子 (`ActivityEnemyDefResModifier`)**
   - **缺口**：`enemy_1329_cbshld`（最多 -4000 DEF / -160 RES）与 `enemy_1334_ristar`（`StarMark` 最多 -4000 DEF / -80 RES）需要活动插件动态修改敌人实时 DEF/RES。
