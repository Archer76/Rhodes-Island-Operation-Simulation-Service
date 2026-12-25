# 干员机制口径文档：初旬 (`char_4241_renatu` / Renature)

- **创建日期**: 2026-12-12
- **最后更新日期**: 2026-12-12
- **实现状态**: 机制审计与插件映射完成（待实现 `rios-sim/renatu_spec.go`）
- **权威取证来源**:
  1. PRTS Wiki 完整页面：[`初旬`](https://prts.wiki/w/%E5%88%9D%E6%97%AC)（Revision `458446`，抓取时间 `2026-12-12T12:14:41Z`，SHA256 `58968b4f720eee61360823a97d2671ec0afc3fe1fbc3e7eb353e4fd46ac514cb`，423,497 bytes）
  2. 本地 `gamedata`：`character_table.json`、`skill_table.json`、`battle_equip_table.json`、`uniequip_table.json`、`range_table.json`
- **仓外临时取证缓存**: `D:/home/DSH/ak-tactic-worklog/char_4241_renatu-audit`（待封板验收后按规程清理）

---

## 1. 基础面板与成长矩阵

| 项目 | 数值 / 定义 |
|---|---|
| ID / 名称 / 代号 | `char_4241_renatu` / 初旬 / Renature |
| 稀有度 / 职业 / 分支 | 5★ (`TIER_5`) / `MEDIC` / `incantationmedic`（咒愈师） |
| 站位 / 攻击间隔 / 阻挡数 | `RANGED` / `1.6s` / `1` |
| 费用 / 再部署时间 | E0 `17`，E1/E2 `19`（P2/P4/P6 各 `-1` → 满潜 `14/16`）；`80s`（P3 `-10s` → `70s`） |
| 攻击范围 `rangeId` | E0: `3-1`（10 格，正前方 3×3 + 最远中格 `(0,3)`）；E1/E2: `3-3`（12 格，正前方 3×4） |
| 信赖满值加成 | `maxHp +150`, `atk +40` |
| 潜能提升 | P2: 费用 `-1`；P3: 再部署 `-10s`；P4: 费用 `-1`；P5: 天赋伤害提升 `+3%`；P6: 费用 `-1` |

| 阶段 | HP | ATK | DEF | RES |
|---|---:|---:|---:|---:|
| E0 Lv.1 → Lv.50 | `768 → 1011` | `192 → 316` | `44 → 64` | `10` |
| E1 Lv.1 → Lv.70 | `1011 → 1204` | `316 → 440` | `64 → 80` | `15` |
| E2 Lv.1 → Lv.80 | `1204 → 1400` | `440 → 550` | `80 → 100` | `20` |

---

## 2. 特性（咒愈师 `incantationmedic`）

- **gamedata 黑板**: `trait.blackboard = [scale: 0.5]`（装备 X 模组 Lv1~3 覆写为 `scale: 0.6`）。
- **原文**: 攻击造成法术伤害，攻击敌人时为攻击范围内一名友方干员治疗相当于 `{scale:0%}`（50% / 模组 60%）伤害的生命值。
- **PRTS 细则**:
  1. 攻击为法术伤害，**可对空**。
  2. 仅当自身**成功造成伤害**且攻击范围内存在合法治疗目标（受【禁疗】`FriendlyHealFilter` 制约）时触发治疗；默认优先治疗攻击范围内生命百分比最低的友方干员。
  3. 治疗量在**伤害数值确定后、正式应用生命值扣除前**确定：受目标法抗、屏障吸收、脆弱及自身天赋增伤等影响，但**不受**目标「特殊 1 血机制」「重生」「不死」锁血截断的影响。

---

## 3. 天赋：「新编大百科全书」

- **解锁条件**: E1 Lv.1。
- **gamedata 黑板**: `trigger_delay`, `damage_scale`。

| 阶段 / 模组 | 潜能 1~4 (`trigger_delay` / `damage_scale`) | 潜能 5~6 (`trigger_delay` / `damage_scale`) |
|---|---|---|
| E1 | `10.0s` / `1.07` (+7%) | `10.0s` / `1.10` (+10%) |
| E2 | `10.0s` / `1.12` (+12%) | `10.0s` / `1.15` (+15%) |
| E2 + `INC-X` Lv.2 | `9.0s` / `1.14` (+14%) | `9.0s` / `1.17` (+17%) |
| E2 + `INC-X` Lv.3 | `8.0s` / `1.15` (+15%) | `8.0s` / `1.18` (+18%) |

- **PRTS 备注（机制约束）**:
  - 伤害提升效果于**单位受到伤害时处理（后于法术抗性计算）**，属于乘算增伤区（与法术抗性相乘，且会放大咒愈师特性的回血量）。
  - 敌人**离开初旬攻击范围后立即失效，再次进入需重新从 0 计时**。

---

## 4. 技能全量数值表（Lv.1 ~ Lv.10）

### 4.1 技能 1：「无接触救助」(`skchr_renatu_1`)

- **类型**: 自动触发 (`AUTO`) / 攻击回复 (`INCREASE_WHEN_ATTACK`) / `duration = 0.0`（强力击类下一次攻击触发）/ 无范围变化 (`rangeId = null`)。
- **效果**: 下次攻击的攻击力提升至 `atk_scale`（法术伤害），且触发的特性**额外治疗一个目标**（共治疗攻击范围内至多 **2 名**不同友方干员，每人各回复 `scale × 实际伤害` 生命值）。

| 等级 | `initSp` | `spCost` | `atk_scale` |
|---:|---:|---:|---:|
| 1 | 0 | 6 | `1.40` |
| 2 | 0 | 6 | `1.50` |
| 3 | 0 | 6 | `1.60` |
| 4 | 1 | 6 | `1.70` |
| 5 | 1 | 6 | `1.80` |
| 6 | 1 | 6 | `1.90` |
| 7 | 2 | 5 | `2.00` |
| 8 | 2 | 5 | `2.10` |
| 9 (M1) | 3 | 5 | `2.30` |
| 10 (M3) | 3 | 4 | `2.50` |

### 4.2 技能 2：「标志重捕法」(`skchr_renatu_2`)

- **类型**: 手动触发 (`MANUAL`) / 自动回复 (`INCREASE_WITH_TIME`) / `duration = 25.0s` / 无范围变化 (`rangeId = null`)。
- **效果**: 攻击力 `+atk%`（直接乘算），同时攻击 **2 名敌人**（每次命中分别触发咒愈师特性治疗 1 名友方干员）；技能持续期间，使至多 `trigger_limit`（全等级 `5`）个**不同敌人**进入初旬攻击范围后被**束缚 (`Bind`，无法移动)** `bind_duration` 秒。
- **束缚判定细则**:
  - 每次开启技能重置已触发集合 `boundSet` 与计数（上限 `5`）；同一敌人单次技能期间至多被束缚 1 次。
  - 敌人进入初旬攻击范围（含开技瞬间新进入/已在范围内首次被检出，按逐帧集合差分判定；对具备束缚/免疫控制的敌人走引擎 `e.applyBind`）。

| 等级 | `initSp` | `spCost` | `duration` | `atk` | `trigger_limit` | `bind_duration` |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | 0 | 40 | 25s | `+0.30` | `5` | `3.0s` |
| 2 | 0 | 40 | 25s | `+0.35` | `5` | `3.0s` |
| 3 | 0 | 40 | 25s | `+0.40` | `5` | `3.0s` |
| 4 | 5 | 37 | 25s | `+0.45` | `5` | `3.5s` |
| 5 | 5 | 37 | 25s | `+0.50` | `5` | `3.5s` |
| 6 | 5 | 37 | 25s | `+0.55` | `5` | `3.5s` |
| 7 | 10 | 35 | 25s | `+0.60` | `5` | `4.0s` |
| 8 (M1) | 10 | 34 | 25s | `+0.75` | `5` | `4.0s` |
| 9 (M2) | 10 | 33 | 25s | `+0.90` | `5` | `4.5s` |
| 10 (M3) | 15 | 30 | 25s | `+1.00` | `5` | `5.0s` |

---

## 5. 专属模组：`uniequip_002_renatu`「“全新开放”」(`INC-X`)

| 模组等级 | 面板加成 | 特性更新 | 天赋更新（潜能 1~4 / 潜能 5~6） |
|---:|---|---|---|
| Lv.1 | `HP +100, ATK +20` | 治疗比例 `scale`: `0.5 → 0.6` | 无 |
| Lv.2 | `HP +114, ATK +29` | 治疗比例 `scale`: `0.6` | `trigger_delay: 9.0s`, `damage_scale: 1.14 / 1.17` |
| Lv.3 | `HP +130, ATK +40` | 治疗比例 `scale`: `0.6` | `trigger_delay: 8.0s`, `damage_scale: 1.15 / 1.18` |

---

## 6. 全量黑板键审计与 `operator_plugin_ext.go` 零冲突映射

### 6.1 黑板键清单（共 7 个键，100% 消费）

| 来源 | 黑板键 | 归宿 |
|---|---|---|
| Trait / Module Trait | `scale` | 已消费：咒愈师造成法术伤害后回血比例（`0.5` / 模组 `0.6`） |
| Talent 1 / Module Talent | `trigger_delay` | 已消费：敌人在攻击范围内连续停留触发阈值（`10/9/8s`） |
| Talent 1 / Module Talent | `damage_scale` | 已消费：满足停留阈值后的后置乘算伤害倍率（`1.07~1.18`） |
| S1 `skchr_renatu_1` | `atk_scale` | 已消费：强力击倍率（`1.40~2.50`） |
| S2 `skchr_renatu_2` | `atk` | 已消费：技能期直接乘算攻击力加成（`+0.30~+1.00`） |
| S2 `skchr_renatu_2` | `trigger_limit` | 已消费：单次技能至多束缚不同敌人数（`5`） |
| S2 `skchr_renatu_2` | `bind_duration` | 已消费：束缚时长（`3.0~5.0s`） |

### 6.2 `operator_plugin_ext.go` 插件映射（**零新增引擎钩子**）

`char_4241_renatu` 可直接作为独立零冲突插件 `rios-sim/renatu_spec.go` 实现，**无需改动任何引擎核心文件**：

- **`OperatorHandler.BuildSourceSpec` / `AuditGaps`**: 调用 `buildPluginSourceSpec` 与 `pluginAuditGaps`，认领 `AllowedModules: {"uniequip_002_renatu": true}` 及上述 7 个黑板键。
- **`SkillSpecAdjuster.AdjustBoundSkill`**: 保证 S1/S2 绑定为 `DamageType = "MAGIC"`，S1 `AttackRecovery = true`、S2 `Targets = 2`（并由 `PerformAttack` 精确接管）。
- **`OperatorHandler.OnDeploy`**: 在 `setOperatorState(op, &renatuState{...})` 初始化范围停留计时表 `dwell map[*enemy]float64`、S2 已束缚集合 `s2Bound map[*enemy]bool` 与在范围状态 `inRange map[*enemy]bool`。
- **`OperatorHandler.OnTick`**:
  1. 每帧更新攻击范围内全部存活敌人的连续停留时长 `dwell[e] += dt`，离开范围的敌人立即 `delete(dwell, e)`。
  2. 当 S2 激活时，检测进入攻击范围且未在 `s2Bound` 中且 `len(s2Bound) < trigger_limit` 的敌人，调用已有引擎接口 **`e.applyBind(bind_duration)`** 并记入 `s2Bound`；S2 结束时清空 `s2Bound`。
- **`AttackActionOverride.PerformAttack`**:
  1. 按咒愈师规则索敌（可对空；普攻/S1 选 1 名敌人，S2 激活时选至多 2 名敌人）。
  2. 计算最终攻击力（含 S2 `+atk%` 与 S1 满 SP 触发的 `×atk_scale`），走法术抗性结算后，若 `dwell[target] >= trigger_delay` 则乘以天赋 `damage_scale`。
  3. 依据确定后的实际伤害值 `dealt`，按 `scale × dealt` 治疗攻击范围内生命比例最低的 1 名友方干员（S1 触发时改为至多 2 名不同友方干员，尊重 `FriendlyHealFilter` 禁疗校验）。
  4. S1 普攻回复 1 SP，满 SP 时消耗 `spCost` 执行强化攻击。

---

## 7. 非战斗备注（按规程单列）

- **后勤技能**：
  - E0「社会化训练·α」：进驻人力办公室时，人脉资源的联络速度 `+30%`，心情每小时消耗 `+1`。
  - E2「社会化训练·β」：进驻人力办公室时，人脉资源的联络速度 `+45%`，心情每小时消耗 `+1`。
- **剧情/敌方关联**：在 SideStory「星星不愿入睡」中作为敌方领袖「“邪恶巫婆”」(`enemy_1599_dctwch`) 登场，与干员战斗机制无关。
