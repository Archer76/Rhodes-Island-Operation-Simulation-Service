# Master Progress Tracker: Full Operator & Official Activity Coverage

> Single-source-of-truth tracker for achieving full `rios-sim` (Go) coverage across all **443 obtainable operators** and **79 official activities** in newest-to-oldest order.

## 1. Summary Metrics (Traffic-Light Honesty Standard)

> **红黄绿判据**（自动化审计工具：[tools/audit_mechanism_traffic_light.py](file:///d:/home/DSH/ak-tactic/tools/audit_mechanism_traffic_light.py)）：
> - **🟢 绿（深审闭环）**：专用深度插件 + 零未建模敌人黑板/技能键 + 完整三层测试。
> - **🟡 黄（部分实现）**：已有深度插件（首领/主装置已通），但仍有 ≤50% 的带机制普通/精英敌人未闭合，或干员仅声明式封装未过严格三层闭环。
> - **🔴 红（占位/未审/大缺口）**：仅 `wave2`/`wave3`/`remaining` 纯首领重生骨架占位，或 >50% 的带机制敌人尚未实现。

| Track | Total | 🟢 Green (Deep Zero-Gap) | 🟡 Yellow (Partial / Unaudited) | 🔴 Red (Placeholder / Major Gap) |
| --- | ---: | ---: | ---: | ---: |
| Obtainable Operators | 443 | **113** (25.51%, strict 3-layer zero-gap) | **324** (declarative/engine-guarded only) | **6** (explicit unresolved gaps) |
| Mainline Chapters (Ch.0–17) | 18 | **2** (`Ch.00`, `Ch.01`) | **5** (`Ch.02`–`Ch.04`, `Ch.06`, `Ch.08`) | **11** (`Ch.05`, `Ch.07`, `Ch.09`–`Ch.17`, bosses/traps done but >50% special mobs unhandled) |
| Official Activities (non-mainss) | 75 | **4** (`act52side`, `act54side`, `act55side`, `act56side`) | **4** (`act21mini`, `act31side`, `act50side`, `act53side`) | **67** (stage packs ready, boss-reborn skeleton placeholder only) |
| Official Activity Stage Packs (JSON/SQLite Loadable) | 2143 | 2143 / 2143 loadable (data-pack layer only; ≠ mechanism closure) | — | — |

### Operator Breakdown by Rarity

| Rarity | Total | Implemented | Remaining |
| --- | ---: | ---: | ---: |
| 6★ | 142 | 18 | 124 |
| 5★ | 205 | 13 | 192 |
| 4★ | 62 | 4 | 58 |
| 3★ | 17 | 14 | 3 |
| 2★ | 5 | 2 | 3 |
| 1★ | 12 | 4 | 8 |

## 2. Stage-0 Infrastructure Checklist

- [x] Authoritative newest-to-oldest ledgers audited (443 obtainable operators; 79 official activities, 0 missing JSONs)
- [x] Dynamic `stages_*.sqlite` auto-discovery in `rios-sim/stage_pack_loader.go` (`TryLoadStageFromPacks`)
- [x] Reusable generic activity stage-pack builder `tools/build_activity_stage_pack.py` (`--list`, `--activity`, `--out`, `--dry-run`, `--verify`)
- [x] Master progress tracker `docs/goal-master-progress.md` initialized
- [x] Baseline `go test ./...` & stage-pack verification gate green before Wave 1 (Stage-0 verified green in #15)

## 3. Wave 1 Active Queue

### Wave 1 Activities (Newest Unpacked)

| Rank | Debut | Activity | Title | Stages | Env Keys | Bosses | Status |
| ---: | --- | --- | --- | ---: | --- | --- | --- |
| #3 | 2026-10-08 | `act52side` | 昨日海 | 25 | `env_044_act52side` | 圣徒瓦列里奥 | `[x]` done (`enemy_act52side.go`) |
| #4 | 2026-09-03 | `act54side` | 月行水上 | 25 | — | “死志的凝结” | `[x]` done (`enemy_act54side.go`) |
| #5 | 2026-07-31 | `act53side` | 直到大地变成一颗酸橙 | 37 | — | “酣睡飞行员” | `[x]` done (`enemy_act53side.go`) |
| #6 | 2026-07-09 | `act21mini` | 丛林症结 | 18 | — | “行星碎屑”, “唤醒” | `[x]` done (`enemy_act21mini.go`) |
| #7 | 2026-05-31 | `act50side` | 泡影苍霆 | 27 | `env_008_lightning_ally_enemy`, `env_039_act50side` | “异兽”熔火蜗, “雷之主”, 巨翼兽, 香草翼兽 | `[x]` done (`enemy_act50side.go`) |
| #8 | 2026-04-30 | `act4mainss` | 第十七章　相变临界 | 36 | `env_v073_mainline17_boss_ctrl`, `env_v073_mainline17_ctrl` | AMa-10, AMa-10异构体, “终始” | `[ ]` queued |

### Wave 1 Operators (Newest Unimplemented, Starting with `char_4152_morphs`)

| Rank | Online Time | Char ID | Name | Rarity | Class / Archetype | Gaps | Status |
| ---: | --- | --- | --- | --- | --- | ---: | --- |
| #1 | 2026年12月2日 12:00 | `char_4152_morphs` | 莫菲丝 | 6★ | CASTER/soulcaster | 0 | `[x]` done (`morphs_spec.go`) |
| #2 | 2026年12月2日 12:00 | `char_4240_roland` | 罗兰 | 5★ | SNIPER/mechanizedrifleman | 0 | `[x]` done (`roland_spec.go`) |
| #3 | 2026年12月2日 12:00 | `char_4241_renatu` | 初旬 | 5★ | MEDIC/incantationmedic | 0 | `[x]` done (`renatu_spec.go`) |
| #7 | 2026年11月1日 12:00 | `char_4245_alga` | 奥尔佳 | 5★ | WARRIOR/instructor | 0 | `[x]` done (`alga_spec.go`) |
| #8 | 2026年11月1日 12:00 | `char_4169_caledo` | 镜匠 | 5★ | TANK/primprotector | 0 | `[x]` done (`caledo_spec.go`) |
| #9 | 2026年11月1日 12:00 | `char_4170_hdbell` | 行铃 | 4★ | SPECIAL/dispatcher | 0 | `[x]` done (`hdbell_spec.go`) |
| #10 | 2026年10月9日 12:00 | `char_4231_clemnt` | 克莱门莎 | 6★ | WARRIOR/primguard | 0 | `[x]` done (`clemnt_spec.go`) |
| #11 | 2026年10月9日 12:00 | `char_393_toledo` | 德·托莱多 | 5★ | SUPPORT/underminer | 0 | `[x]` done (`toledo_spec.go`) |
| #12 | 2026年10月9日 12:00 | `char_4232_hbound` | 旅骨 | 5★ | SPECIAL/alchemist | 0 | `[x]` done (`hbound_spec.go`, `uniequip_002_hbound`) |
| #13 | 2026年9月4日 12:00 | `char_4217_makoto` | 结城理 | 6★ | SPECIAL/dollkeeper | 0 | `[x]` done (`makoto_spec.go`, `uniequip_002_makoto`) |
| #14 | 2026年9月4日 12:00 | `char_4218_aigis` | 埃癸斯 | 5★ | SNIPER/skybreaker | 0 | `[x]` done (`wave2_ops_spec.go`, `uniequip_002_aigis`) |
| #15 | 2026年9月4日 12:00 | `char_4219_yukari` | 岳羽由加莉 | 5★ | SUPPORT/supportiveranger | 0 | `[x]` done (`yukari_spec.go`, `uniequip_002_yukari`) |
| #16 | 2026年9月4日 12:00 | `char_4220_kormr` | 虎狼丸 | 1★ | WARRIOR/sword | 0 | `[x]` done (`wave2_ops_spec.go`) |
| #17 | 2026年8月1日 12:00 | `char_1015_aglna2` | 予愿安洁莉娜 | 6★ | SPECIAL/skywalker | 0 | `[x]` done (`aglna2_spec.go`) |
| #18 | 2026年8月1日 12:00 | `char_4235_thumpy` | 珊比 | 6★ | TANK/primprotector | 0 | `[x]` done (`thumpy_spec.go`) |

## 4. Already Completed Baseline

### Packed Official Activities (7 / 79: 3 Full + 4 Pack-Built / Mech Pending)

| Rank | Debut | Activity | Title | Stages | Pack File | Status |
| ---: | --- | --- | --- | ---: | --- | --- |
| #1 | 2026-12-01 | `act56side` | 星星不愿入睡 | 25 | `data/stages_act56side.sqlite` | `[x]` full (pack + mech) |
| #2 | 2026-10-31 | `act55side` | 时间啊，向前！ | 35 | `data/stages_act55side.sqlite` | `[x]` full (pack + mech) |
| #3 | 2026-10-08 | `act52side` | 昨日海 | 25 | `data/stages_act52side.sqlite` | `[~]` pack built (mech pending) |
| #4 | 2026-09-03 | `act54side` | 月行水上 | 25 | `data/stages_act54side.sqlite` | `[~]` pack built (mech pending) |
| #5 | 2026-07-31 | `act53side` | 直到大地变成一颗酸橙 | 37 | `data/stages_act53side.sqlite` | `[~]` pack built (mech pending) |
| #6 | 2026-07-09 | `act21mini` | 丛林症结 | 18 | `data/stages_act21mini.sqlite` | `[~]` pack built (mech pending) |
| #35 | 2024-02-01 | `act31sre` | 怀黍离 | 36 | `data/stages_act31side.sqlite` | `[x]` full (pack + mech) |

### Implemented & Registered Operators (17 / 443)

| Rank | Online Time | Char ID | Name | Rarity | Class / Archetype |
| ---: | --- | --- | --- | --- | --- |
| #4 | 2026年11月1日 12:00 | `char_4247_oxi` | 塔露拉 | 6★ | WARRIOR/primguard |
| #5 | 2026年11月1日 12:00 | `char_4244_tocka` | 冻河 | 6★ | SUPPORT/supportiveranger |
| #6 | 2026年11月1日 12:00 | `char_4246_dminon` | 国度 | 6★ | SPECIAL/stalker |
| #21 | 2026年7月17日 16:00 | `char_4230_mcnist` | 机械师 | 6★ | TANK/shotprotector |
| #37 | 2026年2月10日 12:00 | `char_2027_wang` | 望 | 6★ | SPECIAL/traper |
| #38 | 2026年2月10日 12:00 | `char_1050_chen3` | 赤刃明霄陈 | 6★ | WARRIOR/artsfghter |
| #48 | 2025年11月1日 12:00 | `char_1046_sbell2` | 圣聆初雪 | 6★ | CASTER/phalanx |
| #56 | 2025年9月4日 16:00 | `char_4182_oblvns` | 丰川祥子 | 6★ | WARRIOR/lord |
| #65 | 2025年7月15日 16:00 | `char_4195_radian` | 电弧 | 6★ | SUPPORT/summoner |
| #82 | 2025年2月14日 16:00 | `char_4010_etlchi` | 隐德来希 | 6★ | WARRIOR/reaper |
| #111 | 2024年6月5日 16:00 | `char_4145_ulpia` | 乌尔比安 | 6★ | WARRIOR/crusher |
| #115 | 2024年5月1日 16:00 | `char_1035_wisdel` | 维什戴尔 | 6★ | SNIPER/bombarder |
| #116 | 2024年5月1日 16:00 | `char_4133_logos` | 逻各斯 | 6★ | CASTER/corecaster |
| #120 | 2024年4月11日 16:00 | `char_4132_ascln` | 阿斯卡纶 | 6★ | SPECIAL/stalker |
| #129 | 2024年2月1日 16:00 | `char_2025_shu` | 黍 | 6★ | TANK/guardian |
| #156 | 2023年7月6日 16:00 | `char_2012_typhon` | 提丰 | 6★ | SNIPER/siegesniper |
| #221 | 2022年1月25日 16:00 | `char_2023_ling` | 令 | 6★ | SUPPORT/summoner |

## 5. Official Activities Master Table (All 79, Newest-to-Oldest)

| Rank | Debut | Activity | Title | Stages (JSONs) | Packed | Env Keys | Bosses |
| ---: | --- | --- | --- | --- | --- | --- | --- |
| #1 | 2026-12-01 | `act56side` | 星星不愿入睡 | 25 (17/17) | `[x]` | `env_056_act56side_dreamkeeper_manager_iter2` | “邪恶巫婆” |
| #2 | 2026-10-31 | `act55side` | 时间啊，向前！ | 35 (23/23) | `[x]` | `env_048_act55side_trench`, `env_050_act55side_boss` | 不死的黑蛇, 最后的圣愚, “不死的黑蛇” (+1) |
| #3 | 2026-10-08 | `act52side` | 昨日海 | 25 (17/17) | `[~]` | `env_044_act52side` | 圣徒瓦列里奥 |
| #4 | 2026-09-03 | `act54side` | 月行水上 | 25 (17/17) | `[~]` | — | “死志的凝结” |
| #5 | 2026-07-31 | `act53side` | 直到大地变成一颗酸橙 | 37 (25/25) | `[~]` | — | “酣睡飞行员” |
| #6 | 2026-07-09 | `act21mini` | 丛林症结 | 18 (10/10) | `[~]` | — | “行星碎屑”, “唤醒” |
| #7 | 2026-05-31 | `act50side` | 泡影苍霆 | 27 (19/19) | `[ ]` | `env_008_lightning_ally_enemy`, `env_039_act50side` | “异兽”熔火蜗, “雷之主”, 巨翼兽 (+1) |
| #8 | 2026-04-30 | `act4mainss` | 第十七章　相变临界 | 36 (22/22) | `[ ]` | `env_v073_mainline17_boss_ctrl`, `env_v073_mainline17_ctrl` | AMa-10, AMa-10异构体, “终始” |
| #9 | 2026-04-06 | `act51side` | 人们，我们 | 25 (17/17) | `[ ]` | `env_044_act51side` | 巴普洛维奇，枢密官 |
| #10 | 2026-03-09 | `act20mini` | 十字路口 | 18 (10/10) | `[ ]` | — | — |
| #11 | 2026-02-09 | `act49side` | 辞岁行 | 37 (25/25) | `[ ]` | `env_037_act49side_print_manager`, `env_040_act49side_boss_manager` | “执白者”, 岁影, 岁·左爪 (+7) |
| #12 | 2026-01-08 | `act48side` | 雅赛努斯复仇记 | 25 (17/17) | `[ ]` | `env_040_act48side` | 赞索斯，复仇者, “无数的伊萨科斯” |
| #13 | 2025-12-04 | `act47sre` | 未许之地 | 25 (17/17) | `[ ]` | `env_038_act47side` | 女妖河谷的拂哀菈 |
| #14 | 2025-10-31 | `act46sre` | 雪山降临1101 | 37 (24/24) | `[ ]` | `env_037_act46side` | 披挂冰雪的少女, 耶拉冈德 |
| #15 | 2025-10-08 | `act3mainss` | 第十六章　反常光谱 | 37 (22/22) | `[ ]` | `env_v066_mainline16_ctrl` | 狂躁异质裂兽, 圣愚, “皇帝的利刃”，折戟者 |
| #16 | 2025-09-04 | `act45side` | 无忧梦呓 | 25 (17/17) | `[ ]` | `env_034_act45side_light` | 莫菲丝 |
| #17 | 2025-08-02 | `act44sre` | 墟 | 37 (25/25) | `[ ]` | `env_act44side_level_ctrl` | 三船光平 |
| #18 | 2025-07-08 | `act19mini` | 镜中集 | 18 (10/10) | `[ ]` | `env_010_act31side_pollute` | “自在” |
| #19 | 2025-06-05 | `act43sre` | 红丝绒 | 25 (17/17) | `[ ]` | `env_031_act43side` | “酒神” |
| #20 | 2025-05-01 | `act42sre` | 众生行记 | 37 (24/24) | `[ ]` | `env_act42side_level_ctrl` | “圣徒” |
| #21 | 2025-04-07 | `act2mainss` | 第十五章　离解复合 | 39 (23/23) | `[ ]` | `env_030_random_tile_selector`, `env_v060_mainline15_prtsCtrl` | PRTS，“源代码”, 拟态机械, “阿斯卡纶” |
| #22 | 2025-03-07 | `act41sre` | 挽歌燃烧殆尽 | 25 (17/17) | `[ ]` | `env_026_act41side`, `env_028_act41side_boss` | “万火归一” |
| #23 | 2025-02-14 | `act18mini` | 我们明日见 | 18 (10/10) | `[ ]` | — | — |
| #24 | 2025-01-22 | `act40sre` | 相见欢 | 35 (23/23) | `[ ]` | — | 无餍 |
| #25 | 2024-12-05 | `act39sre` | 出苍白海 | 25 (17/17) | `[ ]` | — | 安纳斯塔西奥，赎罪者 |
| #26 | 2024-11-01 | `act38sre` | 揭幕者们 | 40 (27/27) | `[ ]` | `env_020_act38side` | “狂欢之主” |
| #27 | 2024-10-09 | `act37sre` | 追迹日落以西 | 26 (18/18) | `[ ]` | — | 阿利斯泰尔，帝国余晖, “最后的蒸汽骑士” |
| #28 | 2024-09-02 | `act36side` | 泰拉饭 | 25 (17/17) | `[ ]` | — | 大鲍勃, “巨大的丑东西”, “三头犬” (+2) |
| #29 | 2024-08-01 | `act35sre` | 太阳甩在身后 | 35 (23/23) | `[ ]` | `env_017_act35side` | 祖巴伊达姆，从往昔来 |
| #30 | 2024-07-09 | `act17mini` | 熔炉“还魂”记 | 18 (10/10) | `[ ]` | `env_007_act27side` | 潘乔·萨拉斯 |
| #31 | 2024-06-05 | `act34sre` | 生路 | 26 (18/18) | `[ ]` | — | 玛利图斯，“海嗣” |
| #32 | 2024-05-01 | `act1mainss` | 第十四章　慈悲灯塔 | 61 (43/43) | `[ ]` | `env_v050_mainline14_lrdeadP2Ctrl` | 引火的死魂灵, 特蕾西娅, 爱国者 (+2) |
| #33 | 2024-04-11 | `act33sre` | 巴别塔 | 36 (24/24) | `[ ]` | `env_012_act33side` | 特蕾西娅，“魔王”, “阿米娅” |
| #34 | 2024-03-07 | `act32side` | 水晶箭行动 | 26 (18/18) | `[ ]` | — | 马特奥上尉 |
| #35 | 2024-02-01 | `act31sre` | 怀黍离 | 36 (24/24) | `[x]` | `env_010_act31side_pollute` | “祟” |
| #36 | 2024-01-09 | `act16mini` | 去咧嘴谷 | 18 (10/10) | `[ ]` | — | 弑君者 |
| #37 | 2023-12-05 | `act30sre` | 银心湖列车 | 25 (17/17) | `[ ]` | — | 哈洛德·克雷加文, 子爵 |
| #38 | 2023-11-01 | `act29sre` | 崔林特尔梅之金 | 38 (25/25) | `[ ]` | `env_008_act29side_audio_type_switcher` | 赫尔昏佐伦，“巫王” |
| #39 | 2023-09-05 | `act28sre` | 不义之财 | 25 (17/17) | `[ ]` | — | “桥夹”克里夫 |
| #40 | 2023-08-01 | `act27sre` | 火山旅梦 | 40 (27/27) | `[ ]` | `env_007_act27side` | 多利，“羊之主” |
| #41 | 2023-07-06 | `act15mini` | 眠于树影之中 | 18 (10/10) | `[ ]` | — | “殉道者”，安多恩 |
| #42 | 2023-06-08 | `act26sre` | 空想花庭 | 26 (18/18) | `[ ]` | — | “花匠” |
| #43 | 2023-05-01 | `act25sre` | 孤星 | 38 (29/29) | `[ ]` | `env_006_act25side_extra` | “行星碎屑”, 克丽斯腾 |
| #44 | 2023-03-07 | `act24sre` | 落叶逐火 | 27 (19/19) | `[ ]` | — | 火龙 |
| #45 | 2023-02-14 | `act14mini` | 春分 | 18 (10/10) | `[ ]` | — | “皇帝的利刃”，追猎者 |
| #46 | 2023-01-17 | `act23sre` | 登临意 | 26 (18/18) | `[ ]` | — | “睚”, 蜃景, 妄境 |
| #47 | 2022-12-15 | `act22sre` | 照我以火 | 26 (18/18) | `[ ]` | — | “领袖”  |
| #48 | 2022-11-01 | `act21sre` | 叙拉古人 | 51 (29/29) | `[ ]` | — | 扎罗，“狼之主”  |
| #49 | 2022-09-15 | `act13mini` | 好久不见 | 17 (9/9) | `[ ]` | — | — |
| #50 | 2022-09-08 | `act12mini` | 日暮寻路 | 18 (10/10) | `[ ]` | — | 萨卡兹百夫长 |
| #51 | 2022-08-11 | `act20sre` | 理想城：长夏狂欢季 | 37 (25/25) | `[ ]` | — | “物欲拮抗者” |
| #52 | 2022-07-19 | `act11mini` | 未尽篇章 | 16 (8/8) | `[ ]` | — | 杰斯顿·威廉姆斯 |
| #53 | 2022-07-05 | `act19sre` | 绿野幻梦 | 27 (19/19) | `[ ]` | — | “唤醒” |
| #54 | 2022-06-09 | `act18sre` | 尘影余音 | 26 (18/18) | `[ ]` | — | 白垩，“尘世遗骸” |
| #55 | 2022-05-01 | `act17sre` | 愚人号 | 36 (28/28) | `[ ]` | — | 屠谕者，大群意志 |
| #56 | 2022-03-15 | `act16sre` | 吾导先路 | 25 (17/17) | `[ ]` | — | “殉道者”，安多恩 |
| #57 | 2022-02-15 | `act10mini` | 阴云火花 | 18 (10/10) | `[ ]` | — | 弑君者, 萨卡兹百夫长 |
| #58 | 2022-01-25 | `act15sre` | 将进酒 | 25 (17/17) | `[ ]` | — | 岁相 |
| #59 | 2021-12-21 | `act14sre` | 风雪过境 | 26 (18/18) | `[ ]` | — | 锏 |
| #60 | 2021-11-01 | `act13sre` | 长夜临光 | 38 (25/25) | `[ ]` | — | 血骑士狄开俄波利斯 |
| #61 | 2021-10-15 | `act9mini` | 红松林 | 12 (6/6) | `[ ]` | — | — |
| #62 | 2021-08-03 | `act12sre` | 多索雷斯假日 | 36 (24/24) | `[ ]` | — | 潘乔·萨拉斯 |
| #63 | 2021-07-13 | `act8mini` | 如我所见 | 14 (7/7) | `[ ]` | — | 梅菲斯特, 浮士德, 霜星，“冬痕” (+4) |
| #64 | 2021-06-01 | `act7mini` | 灯火序曲 | 10 (5/5) | `[ ]` | — | — |
| #65 | 2021-05-01 | `act11sre` | 覆潮之下 | 26 (18/18) | `[ ]` | — | 盐风主教昆图斯 |
| #66 | 2021-04-15 | `act10sre` | 遗尘漫步 | 25 (17/17) | `[ ]` | — | “皇帝的利刃”，追猎者 |
| #67 | 2021-02-05 | `act9sre` | 画中人 | 27 (19/19) | `[ ]` | — | “自在” |
| #68 | 2021-02-03 | `act1r6sre` | 源石尘行动 | 25 (17/17) | `[ ]` | — | “进化的本质” |
| #69 | 2021-01-05 | `act15d5` | 此地之外 | 16 (8/8) | `[ ]` | — | 弑君者, 碎骨, 鼠王 |
| #70 | 2020-12-17 | `act8sre` | 孤岛风云 | 25 (17/17) | `[ ]` | — | 杰斯顿·威廉姆斯 |
| #71 | 2020-10-15 | `act7sre` | 玛莉娅·临光 | 25 (17/17) | `[ ]` | — | 腐败骑士, 凋零骑士 |
| #72 | 2020-09-24 | `act13d0` | 踏寻往昔之风 | 16 (8/8) | `[ ]` | — | 碎骨, “庞贝”, 浮士德 (+1) |
| #73 | 2020-08-25 | `act6sre` | 密林悍将归来 | 26 (18/18) | `[ ]` | — | “巨大的丑东西” |
| #74 | 2020-07-09 | `act5sre` | 沃伦姆德的薄暮 | 30 (20/20) | `[ ]` | — | 泥岩 |
| #75 | 2020-06-18 | `act10d5` | 乌萨斯的孩子们 | 14 (7/7) | `[ ]` | — | 碎骨 |
| #76 | 2020-04-21 | `act17d5` | 生于黑夜 | 21 (15/15) | `[ ]` | — | 萨卡兹百夫长 |
| #77 | 2019-11-19 | `act14d7` | 喧闹法则 | 26 (18/18) | `[ ]` | — | 鼠王 |
| #78 | 2019-08-27 | `act11d7` | 火蓝之心 | 24 (18/18) | `[ ]` | — | “庞贝” |
| #79 | 2019-05-30 | `act13d2` | 骑兵与猎人 | 15 (12/12) | `[ ]` | — | 大鲍勃, 大亚当 |

## 6. Operator Wave Breakdown (443 Obtainable, Newest-to-Oldest)

| Wave | Rank Range | Debut Span | Total | Done | Remaining | 6★ Remaining |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| Wave 01 | #1–#30 | 2026年12月2日 → 2026年5月1日 | 30 | 4 | 26 | 10 |
| Wave 02 | #31–#60 | 2026年5月1日 → 2025年9月4日 | 30 | 4 | 26 | 7 |
| Wave 03 | #61–#90 | 2025年8月2日 → 2024年12月5日 | 30 | 2 | 28 | 12 |
| Wave 04 | #91–#120 | 2024年11月1日 → 2024年4月11日 | 30 | 4 | 26 | 9 |
| Wave 05 | #121–#150 | 2024年4月11日 → 2023年9月5日 | 30 | 1 | 29 | 9 |
| Wave 06 | #151–#180 | 2023年8月1日 → 2022年12月15日 | 30 | 1 | 29 | 12 |
| Wave 07 | #181–#210 | 2022年12月15日 → 2022年5月1日 | 30 | 0 | 30 | 12 |
| Wave 08 | #211–#240 | 2022年5月1日 → 2021年9月17日 | 30 | 1 | 29 | 9 |
| Wave 09 | #241–#270 | 2021年9月17日 → 2020年12月17日 | 30 | 0 | 30 | 13 |
| Wave 10 | #271–#300 | 2020年12月17日 → 2020年7月9日 | 30 | 0 | 30 | 7 |
| Wave 11 | #301–#330 | 2020年6月18日 → 2019年12月10日 | 30 | 0 | 30 | 9 |
| Wave 12 | #331–#360 | 2019年12月10日 → 2019年5月23日 | 30 | 0 | 30 | 6 |
| Wave 13 | #361–#390 | 2019年4月30日 → 2019年4月30日 | 30 | 0 | 30 | 10 |
| Wave 14 | #391–#420 | 2019年4月30日 → 2019年4月30日 | 30 | 0 | 30 | 0 |
| Wave 15 | #421–#443 | 2019年4月30日 → 2019年4月30日 | 23 | 0 | 23 | 0 |

## 7. Full Obtainable Operators Ledger (443, Newest-to-Oldest)

<details>
<summary>Expand all 443 obtainable operators (newest-to-oldest)</summary>

| Rank | Online Time | Char ID | Name | Rarity | Class / Archetype | Skills | Modules | Gaps | Status |
| ---: | --- | --- | --- | --- | --- | ---: | ---: | ---: | --- |
| #1 | 2026年12月2日 | `char_4152_morphs` | 莫菲丝 | 6★ | CASTER/soulcaster | 3 | 1 | 30 | `[ ]` |
| #2 | 2026年12月2日 | `char_4240_roland` | 罗兰 | 5★ | SNIPER/mechanizedrifleman | 2 | 0 | 6 | `[ ]` |
| #3 | 2026年12月2日 | `char_4241_renatu` | 初旬 | 5★ | MEDIC/incantationmedic | 2 | 1 | 5 | `[ ]` |
| #4 | 2026年11月1日 | `char_4247_oxi` | 塔露拉 | 6★ | WARRIOR/primguard | 3 | 0 | 0 | `[x]` |
| #5 | 2026年11月1日 | `char_4244_tocka` | 冻河 | 6★ | SUPPORT/supportiveranger | 3 | 0 | 0 | `[x]` |
| #6 | 2026年11月1日 | `char_4246_dminon` | 国度 | 6★ | SPECIAL/stalker | 3 | 1 | 0 | `[x]` |
| #7 | 2026年11月1日 | `char_4245_alga` | 奥尔佳 | 5★ | WARRIOR/instructor | 2 | 1 | 9 | `[ ]` |
| #8 | 2026年11月1日 | `char_4169_caledo` | 镜匠 | 5★ | TANK/primprotector | 2 | 1 | 5 | `[ ]` |
| #9 | 2026年11月1日 | `char_4170_hdbell` | 行铃 | 4★ | SPECIAL/dispatcher | 2 | 0 | 9 | `[ ]` |
| #10 | 2026年10月9日 | `char_4231_clemnt` | 克莱门莎 | 6★ | WARRIOR/primguard | 3 | 0 | 24 | `[ ]` |
| #11 | 2026年10月9日 | `char_393_toledo` | 德·托莱多 | 5★ | SUPPORT/underminer | 2 | 1 | 5 | `[ ]` |
| #12 | 2026年10月9日 | `char_4232_hbound` | 旅骨 | 5★ | SPECIAL/alchemist | 2 | 1 | 9 | `[ ]` |
| #13 | 2026年9月4日 | `char_4217_makoto` | 结城理 | 6★ | SPECIAL/dollkeeper | 3 | 1 | 27 | `[ ]` |
| #14 | 2026年9月4日 | `char_4218_aigis` | 埃癸斯 | 5★ | SNIPER/skybreaker | 2 | 1 | 4 | `[ ]` |
| #15 | 2026年9月4日 | `char_4219_yukari` | 岳羽由加莉 | 5★ | SUPPORT/supportiveranger | 2 | 1 | 8 | `[ ]` |
| #16 | 2026年9月4日 | `char_4220_kormr` | 虎狼丸 | 1★ | WARRIOR/sword | 0 | 0 | 3 | `[ ]` |
| #17 | 2026年8月1日 | `char_1015_aglna2` | 予愿安洁莉娜 | 6★ | SPECIAL/skywalker | 3 | 0 | 23 | `[ ]` |
| #18 | 2026年8月1日 | `char_4235_thumpy` | 珊比 | 6★ | TANK/primprotector | 3 | 1 | 20 | `[ ]` |
| #19 | 2026年8月1日 | `char_4237_jcinta` | 嘉辛塔 | 5★ | PIONEER/bearer | 2 | 1 | 9 | `[ ]` |
| #20 | 2026年8月1日 | `char_4236_tmslot` | 时隙 | 5★ | CASTER/funnel | 2 | 1 | 7 | `[ ]` |
| #21 | 2026年7月17日 | `char_4230_mcnist` | 机械师 | 6★ | TANK/shotprotector | 3 | 1 | 0 | `[x]` |
| #22 | 2026年7月10日 | `char_4229_aphris` | 谬因 | 6★ | CASTER/blastcaster | 3 | 1 | 15 | `[ ]` |
| #23 | 2026年7月10日 | `char_4234_pedro` | 佩德洛 | 5★ | SUPPORT/supportiveranger | 2 | 0 | 7 | `[ ]` |
| #24 | 2026年6月1日 | `char_1048_orchd2` | 焰狐龙梓兰 | 6★ | SNIPER/closerange | 3 | 1 | 29 | `[ ]` |
| #25 | 2026年6月1日 | `char_1049_catap2` | 雷狼龙S空爆 | 5★ | WARRIOR/mercenary | 2 | 1 | 12 | `[ ]` |
| #26 | 2026年6月1日 | `char_4215_buddy` | 罗德岛隐秘队 | 1★ | PIONEER/tactician | 0 | 0 | 9 | `[ ]` |
| #27 | 2026年5月1日 | `char_1052_kalts2` | 凯尔希·思衡托 | 6★ | MEDIC/watchman | 3 | 0 | 15 | `[ ]` |
| #28 | 2026年5月1日 | `char_4228_closur` | 可露希尔 | 6★ | PIONEER/tactician | 3 | 1 | 29 | `[ ]` |
| #29 | 2026年5月1日 | `char_4226_veen` | 维伊 | 6★ | CASTER/mystic | 3 | 1 | 17 | `[ ]` |
| #30 | 2026年5月1日 | `char_4225_tanya` | 裂响 | 5★ | TANK/primprotector | 2 | 1 | 7 | `[ ]` |
| #31 | 2026年5月1日 | `char_4227_gallus` | GALLUS² | 1★ | CASTER/corecaster | 0 | 0 | 3 | `[ ]` |
| #32 | 2026年4月7日 | `char_1051_headb2` | 怒潮凛冬 | 6★ | WARRIOR/hammer | 3 | 1 | 14 | `[ ]` |
| #33 | 2026年4月7日 | `char_4224_turdus` | 乌啾 | 5★ | MEDIC/chainhealer | 2 | 1 | 13 | `[ ]` |
| #34 | 2026年4月7日 | `char_4223_botany` | 伯塔尼 | 5★ | SUPPORT/ritualist | 2 | 1 | 10 | `[ ]` |
| #35 | 2026年3月10日 | `char_4037_demetr` | 贝洛内 | 6★ | WARRIOR/fighter | 3 | 1 | 28 | `[ ]` |
| #36 | 2026年3月10日 | `char_4031_liesel` | 复奏 | 5★ | CASTER/splashcaster | 2 | 1 | 7 | `[ ]` |
| #37 | 2026年2月10日 | `char_2027_wang` | 望 | 6★ | SPECIAL/traper | 3 | 1 | 0 | `[x]` |
| #38 | 2026年2月10日 | `char_1050_chen3` | 赤刃明霄陈 | 6★ | WARRIOR/artsfghter | 3 | 1 | 0 | `[x]` |
| #39 | 2026年2月10日 | `char_4222_taraxa` | 风絮 | 5★ | MEDIC/watchman | 2 | 0 | 11 | `[ ]` |
| #40 | 2026年2月10日 | `char_4221_ju` | 矩 | 5★ | SNIPER/siegesniper | 2 | 1 | 6 | `[ ]` |
| #41 | 2026年1月9日 | `char_4056_titi` | 缇缇 | 6★ | MEDIC/incantationmedic | 3 | 1 | 14 | `[ ]` |
| #42 | 2026年1月9日 | `char_1022_flwr2` | 撷英调香师 | 5★ | SUPPORT/blessing | 2 | 1 | 9 | `[ ]` |
| #43 | 2026年1月9日 | `char_4166_varkis` | 摆渡人 | 5★ | WARRIOR/centurion | 2 | 1 | 5 | `[ ]` |
| #44 | 2025年12月5日 | `char_4212_nasti` | 娜斯提 | 6★ | SUPPORT/craftsman | 3 | 1 | 18 | `[ ]` |
| #45 | 2025年12月5日 | `char_4214_cairn` | 响石 | 5★ | TANK/primprotector | 2 | 1 | 6 | `[ ]` |
| #46 | 2025年12月5日 | `char_4213_skybx` | 天空盒 | 5★ | SNIPER/skybreaker | 2 | 0 | 4 | `[ ]` |
| #47 | 2025年11月1日 | `char_1045_svash2` | 凛御银灰 | 6★ | PIONEER/counsellor | 3 | 1 | 31 | `[ ]` |
| #48 | 2025年11月1日 | `char_1046_sbell2` | 圣聆初雪 | 6★ | CASTER/phalanx | 3 | 1 | 0 | `[x]` |
| #49 | 2025年11月1日 | `char_1047_halo2` | 溯光星源 | 6★ | SUPPORT/slower | 3 | 2 | 23 | `[ ]` |
| #50 | 2025年11月1日 | `char_4211_snhunt` | 雪猎 | 5★ | SNIPER/hunter | 2 | 1 | 7 | `[ ]` |
| #51 | 2025年11月1日 | `char_394_hadiya` | 哈蒂娅 | 5★ | WARRIOR/mercenary | 2 | 0 | 7 | `[ ]` |
| #52 | 2025年11月1日 | `char_4051_akkord` | 协律 | 4★ | CASTER/blastcaster | 2 | 1 | 3 | `[ ]` |
| #53 | 2025年10月9日 | `char_4204_mantra` | 真言 | 6★ | CASTER/primcaster | 3 | 1 | 14 | `[ ]` |
| #54 | 2025年10月9日 | `char_4207_branch` | 折桠 | 5★ | TANK/unyield | 2 | 1 | 4 | `[ ]` |
| #55 | 2025年10月9日 | `char_4208_wintim` | 冬时 | 4★ | PIONEER/agent | 2 | 1 | 2 | `[ ]` |
| #56 | 2025年9月4日 | `char_4182_oblvns` | 丰川祥子 | 6★ | WARRIOR/lord | 3 | 1 | 0 | `[x]` |
| #57 | 2025年9月4日 | `char_4184_dolris` | 三角初华 | 5★ | SUPPORT/bard | 2 | 1 | 12 | `[ ]` |
| #58 | 2025年9月4日 | `char_4183_mortis` | 若叶睦 | 5★ | SPECIAL/dollkeeper | 2 | 1 | 19 | `[ ]` |
| #59 | 2025年9月4日 | `char_4186_tmoris` | 八幡海铃 | 5★ | SPECIAL/stalker | 2 | 1 | 10 | `[ ]` |
| #60 | 2025年9月4日 | `char_4185_amoris` | 祐天寺若麦 | 5★ | WARRIOR/hammer | 2 | 1 | 9 | `[ ]` |
| #61 | 2025年8月2日 | `char_1044_hsgma2` | 斩业星熊 | 6★ | TANK/artsprotector | 3 | 1 | 21 | `[ ]` |
| #62 | 2025年8月2日 | `char_4202_haruka` | 遥 | 6★ | SUPPORT/blessing | 3 | 1 | 19 | `[ ]` |
| #63 | 2025年8月2日 | `char_4203_kichi` | 吉星 | 5★ | SNIPER/reaperrange | 2 | 1 | 7 | `[ ]` |
| #64 | 2025年8月2日 | `char_4199_makiri` | 松桐 | 5★ | PIONEER/counsellor | 2 | 1 | 10 | `[ ]` |
| #65 | 2025年7月15日 | `char_4195_radian` | 电弧 | 6★ | SUPPORT/summoner | 3 | 2 | 0 | `[x]` |
| #66 | 2025年7月8日 | `char_1043_leizi2` | 司霆惊蛰 | 6★ | WARRIOR/librator | 3 | 1 | 21 | `[ ]` |
| #67 | 2025年7月8日 | `char_4196_reckpr` | 录武官 | 5★ | MEDIC/physician | 2 | 1 | 7 | `[ ]` |
| #68 | 2025年6月5日 | `char_1042_phatm2` | 酒神 | 6★ | SUPPORT/ritualist | 3 | 1 | 25 | `[ ]` |
| #69 | 2025年6月5日 | `char_4191_tippi` | 蒂比 | 5★ | SPECIAL/skywalker | 2 | 0 | 4 | `[ ]` |
| #70 | 2025年6月5日 | `char_4198_christ` | Miss.Christine | 5★ | CASTER/primcaster | 2 | 1 | 7 | `[ ]` |
| #71 | 2025年5月1日 | `char_1041_angel2` | 新约能天使 | 6★ | SPECIAL/geek | 3 | 1 | 19 | `[ ]` |
| #72 | 2025年5月1日 | `char_4193_lemuen` | 蕾缪安 | 6★ | SNIPER/longrange | 3 | 2 | 20 | `[ ]` |
| #73 | 2025年5月1日 | `char_4194_rmixer` | 信仰搅拌机 | 6★ | TANK/shotprotector | 3 | 2 | 14 | `[ ]` |
| #74 | 2025年5月1日 | `char_4187_graceb` | 聆音 | 5★ | WARRIOR/primguard | 2 | 0 | 8 | `[ ]` |
| #75 | 2025年5月1日 | `char_4188_confes` | CONFESS-47 | 1★ | PIONEER/pioneer | 0 | 0 | 3 | `[ ]` |
| #76 | 2025年4月7日 | `char_4179_monstr` | Mon3tr | 6★ | MEDIC/chainhealer | 3 | 1 | 14 | `[ ]` |
| #77 | 2025年4月7日 | `char_4178_alanna` | 阿兰娜 | 5★ | SUPPORT/craftsman | 2 | 1 | 6 | `[ ]` |
| #78 | 2025年4月7日 | `char_445_wscoot` | 骋风 | 4★ | WARRIOR/librator | 2 | 1 | 8 | `[ ]` |
| #79 | 2025年3月7日 | `char_450_necras` | 死芒 | 6★ | CASTER/soulcaster | 3 | 1 | 29 | `[ ]` |
| #80 | 2025年3月7日 | `char_4171_wulfen` | 钼铅 | 5★ | SPECIAL/traper | 2 | 1 | 5 | `[ ]` |
| #81 | 2025年3月7日 | `char_4177_brigid` | 水灯心 | 5★ | SNIPER/loopshooter | 2 | 1 | 7 | `[ ]` |
| #82 | 2025年2月14日 | `char_4010_etlchi` | 隐德来希 | 6★ | WARRIOR/reaper | 3 | 2 | 0 | `[x]` |
| #83 | 2025年2月14日 | `char_4173_nowell` | 诺威尔 | 5★ | MEDIC/healer | 2 | 1 | 9 | `[ ]` |
| #84 | 2025年1月22日 | `char_2026_yu` | 余 | 6★ | TANK/primprotector | 3 | 1 | 17 | `[ ]` |
| #85 | 2025年1月22日 | `char_1040_blaze2` | 烛煌 | 6★ | CASTER/primcaster | 3 | 2 | 19 | `[ ]` |
| #86 | 2025年1月22日 | `char_4052_surfer` | 寻澜 | 5★ | PIONEER/agent | 2 | 1 | 4 | `[ ]` |
| #87 | 2025年1月22日 | `char_4172_xingzh` | 行箸 | 5★ | SUPPORT/blessing | 2 | 1 | 8 | `[ ]` |
| #88 | 2024年12月5日 | `char_1039_thorn2` | 引星棘刺 | 6★ | SPECIAL/alchemist | 3 | 2 | 33 | `[ ]` |
| #89 | 2024年12月5日 | `char_4164_tecno` | 特克诺 | 5★ | CASTER/soulcaster | 2 | 1 | 10 | `[ ]` |
| #90 | 2024年12月5日 | `char_4163_rosesa` | 瑰盐 | 5★ | MEDIC/ringhealer | 2 | 1 | 7 | `[ ]` |
| #91 | 2024年11月1日 | `char_1038_whitw2` | 荒芜拉普兰德 | 6★ | CASTER/funnel | 3 | 1 | 20 | `[ ]` |
| #92 | 2024年11月1日 | `char_4026_vulpis` | 忍冬 | 6★ | PIONEER/pioneer | 3 | 2 | 13 | `[ ]` |
| #93 | 2024年11月1日 | `char_1502_crosly` | 弑君者 | 6★ | SPECIAL/executor | 3 | 2 | 16 | `[ ]` |
| #94 | 2024年11月1日 | `char_4155_talr` | 裁度 | 5★ | SPECIAL/merchant | 2 | 1 | 11 | `[ ]` |
| #95 | 2024年11月1日 | `char_4148_philae` | 菲莱 | 5★ | TANK/primprotector | 2 | 1 | 4 | `[ ]` |
| #96 | 2024年11月1日 | `char_4165_ctrail` | 云迹 | 4★ | SPECIAL/skywalker | 2 | 0 | 8 | `[ ]` |
| #97 | 2024年10月9日 | `char_1019_siege2` | 维娜·维多利亚 | 6★ | WARRIOR/artsfghter | 3 | 2 | 7 | `[ ]` |
| #98 | 2024年10月9日 | `char_487_bobb` | 波卜 | 5★ | SUPPORT/ritualist | 2 | 1 | 7 | `[ ]` |
| #99 | 2024年10月9日 | `char_4162_cathy` | 凯瑟琳 | 5★ | SUPPORT/craftsman | 2 | 1 | 6 | `[ ]` |
| #100 | 2024年9月2日 | `char_4141_marcil` | 玛露西尔 | 6★ | CASTER/splashcaster | 3 | 1 | 17 | `[ ]` |
| #101 | 2024年9月2日 | `char_4142_laios` | 莱欧斯 | 5★ | WARRIOR/fearless | 2 | 1 | 5 | `[ ]` |
| #102 | 2024年9月2日 | `char_4144_chilc` | 齐尔查克 | 5★ | PIONEER/agent | 2 | 1 | 9 | `[ ]` |
| #103 | 2024年9月2日 | `char_4143_sensi` | 森西 | 5★ | TANK/guardian | 2 | 1 | 6 | `[ ]` |
| #104 | 2024年8月1日 | `char_4058_pepe` | 佩佩 | 6★ | WARRIOR/hammer | 3 | 2 | 9 | `[ ]` |
| #105 | 2024年8月1日 | `char_4138_narant` | 娜仁图亚 | 6★ | SNIPER/loopshooter | 3 | 2 | 19 | `[ ]` |
| #106 | 2024年8月1日 | `char_4140_lasher` | 衡沙 | 5★ | SUPPORT/summoner | 2 | 1 | 7 | `[ ]` |
| #107 | 2024年8月1日 | `char_4139_papyrs` | 莎草 | 5★ | MEDIC/chainhealer | 2 | 1 | 7 | `[ ]` |
| #108 | 2024年7月16日 | `char_4151_tinman` | 锡人 | 5★ | SPECIAL/alchemist | 2 | 1 | 4 | `[ ]` |
| #109 | 2024年7月9日 | `char_4146_nymph` | 妮芙 | 6★ | CASTER/primcaster | 3 | 2 | 14 | `[ ]` |
| #110 | 2024年7月9日 | `char_4147_mitm` | 渡桥 | 5★ | PIONEER/tactician | 2 | 1 | 25 | `[ ]` |
| #111 | 2024年6月5日 | `char_4145_ulpia` | 乌尔比安 | 6★ | WARRIOR/crusher | 3 | 2 | 0 | `[x]` |
| #112 | 2024年6月5日 | `char_4079_haini` | 海霓 | 5★ | SUPPORT/underminer | 2 | 1 | 6 | `[ ]` |
| #113 | 2024年6月5日 | `char_4137_udflow` | 深巡 | 5★ | TANK/shotprotector | 2 | 1 | 8 | `[ ]` |
| #114 | 2024年5月1日 | `char_1037_amiya3` | 阿米娅(医疗) | 5★ | MEDIC/incantationmedic | 2 | 0 | 13 | `[ ]` |
| #115 | 2024年5月1日 | `char_1035_wisdel` | 维什戴尔 | 6★ | SNIPER/bombarder | 3 | 1 | 0 | `[x]` |
| #116 | 2024年5月1日 | `char_4133_logos` | 逻各斯 | 6★ | CASTER/corecaster | 3 | 2 | 0 | `[x]` |
| #117 | 2024年5月1日 | `char_4134_cetsyr` | 魔王 | 6★ | SUPPORT/bard | 3 | 1 | 20 | `[ ]` |
| #118 | 2024年5月1日 | `char_1036_fang2` | 历阵锐枪芬 | 5★ | PIONEER/charger | 2 | 1 | 5 | `[ ]` |
| #119 | 2024年5月1日 | `char_4136_phonor` | PhonoR-0 | 1★ | SUPPORT/ritualist | 0 | 0 | 3 | `[ ]` |
| #120 | 2024年4月11日 | `char_4132_ascln` | 阿斯卡纶 | 6★ | SPECIAL/stalker | 3 | 2 | 0 | `[x]` |
| #121 | 2024年4月11日 | `char_446_aroma` | 阿罗玛 | 5★ | CASTER/blastcaster | 2 | 1 | 5 | `[ ]` |
| #122 | 2024年4月11日 | `char_4131_odda` | 奥达 | 5★ | WARRIOR/hammer | 2 | 1 | 4 | `[ ]` |
| #123 | 2024年4月11日 | `char_4130_luton` | 露托 | 4★ | TANK/unyield | 2 | 1 | 7 | `[ ]` |
| #124 | 2024年3月7日 | `char_4123_ela` | 艾拉 | 6★ | SPECIAL/traper | 3 | 1 | 16 | `[ ]` |
| #125 | 2024年3月7日 | `char_4125_rdoc` | 医生 | 5★ | WARRIOR/instructor | 2 | 1 | 8 | `[ ]` |
| #126 | 2024年3月7日 | `char_4124_iana` | 双月 | 5★ | SPECIAL/dollkeeper | 2 | 1 | 16 | `[ ]` |
| #127 | 2024年3月7日 | `char_4126_fuze` | 导火索 | 5★ | WARRIOR/centurion | 2 | 1 | 4 | `[ ]` |
| #128 | 2024年2月3日 | `char_4023_rfalcn` | 红隼 | 5★ | PIONEER/pioneer | 2 | 1 | 6 | `[ ]` |
| #129 | 2024年2月1日 | `char_2025_shu` | 黍 | 6★ | TANK/guardian | 3 | 2 | 0 | `[x]` |
| #130 | 2024年2月1日 | `char_4121_zuole` | 左乐 | 6★ | WARRIOR/musha | 3 | 2 | 21 | `[ ]` |
| #131 | 2024年2月1日 | `char_4122_grabds` | 小满 | 5★ | SUPPORT/slower | 2 | 1 | 5 | `[ ]` |
| #132 | 2024年2月1日 | `char_4119_wanqin` | 万顷 | 5★ | PIONEER/bearer | 2 | 1 | 14 | `[ ]` |
| #133 | 2024年1月9日 | `char_4117_ray` | 莱伊 | 6★ | SNIPER/hunter | 3 | 2 | 16 | `[ ]` |
| #134 | 2024年1月9日 | `char_4081_warmy` | 温米 | 5★ | CASTER/primcaster | 2 | 1 | 4 | `[ ]` |
| #135 | 2023年12月5日 | `char_4116_blkkgt` | 锏 | 6★ | WARRIOR/sword | 3 | 2 | 18 | `[ ]` |
| #136 | 2023年12月5日 | `char_194_leto` | 烈夏 | 5★ | WARRIOR/lord | 2 | 1 | 2 | `[ ]` |
| #137 | 2023年12月5日 | `char_4114_harold` | 哈洛德 | 5★ | MEDIC/wandermedic | 2 | 1 | 3 | `[ ]` |
| #138 | 2023年11月1日 | `char_245_cello` | 塑心 | 6★ | SUPPORT/ritualist | 3 | 2 | 12 | `[ ]` |
| #139 | 2023年11月1日 | `char_4098_vvana` | 薇薇安娜 | 6★ | WARRIOR/artsfghter | 3 | 2 | 18 | `[ ]` |
| #140 | 2023年11月1日 | `char_4011_lessng` | 止颂 | 6★ | WARRIOR/fearless | 3 | 2 | 8 | `[ ]` |
| #141 | 2023年11月1日 | `char_4109_baslin` | 深律 | 5★ | TANK/guardian | 2 | 1 | 8 | `[ ]` |
| #142 | 2023年11月1日 | `char_499_kaitou` | 折光 | 5★ | CASTER/primcaster | 2 | 1 | 2 | `[ ]` |
| #143 | 2023年11月1日 | `char_4100_caper` | 跃跃 | 4★ | SNIPER/loopshooter | 2 | 1 | 1 | `[ ]` |
| #144 | 2023年10月8日 | `char_4088_hodrer` | 赫德雷 | 6★ | WARRIOR/crusher | 3 | 2 | 13 | `[ ]` |
| #145 | 2023年10月8日 | `char_494_vendla` | 刺玫 | 5★ | MEDIC/incantationmedic | 2 | 1 | 3 | `[ ]` |
| #146 | 2023年10月8日 | `char_4110_delphn` | 戴菲恩 | 5★ | CASTER/mystic | 2 | 1 | 13 | `[ ]` |
| #147 | 2023年10月8日 | `char_4107_vrdant` | 维荻 | 4★ | SPECIAL/dollkeeper | 2 | 1 | 10 | `[ ]` |
| #148 | 2023年9月5日 | `char_1034_jesca2` | 涤火杰西卡 | 6★ | TANK/shotprotector | 3 | 2 | 16 | `[ ]` |
| #149 | 2023年9月5日 | `char_4105_almond` | 杏仁 | 5★ | SPECIAL/hookmaster | 2 | 1 | 6 | `[ ]` |
| #150 | 2023年9月5日 | `char_4104_coldst` | 冰酿 | 5★ | SNIPER/hunter | 2 | 1 | 6 | `[ ]` |
| #151 | 2023年8月1日 | `char_1016_agoat2` | 纯烬艾雅法拉 | 6★ | MEDIC/wandermedic | 3 | 2 | 13 | `[ ]` |
| #152 | 2023年8月1日 | `char_1033_swire2` | 琳琅诗怀雅 | 6★ | SPECIAL/merchant | 3 | 3 | 17 | `[ ]` |
| #153 | 2023年8月1日 | `char_488_buildr` | 青枳 | 5★ | PIONEER/pioneer | 2 | 1 | 13 | `[ ]` |
| #154 | 2023年8月1日 | `char_4106_bryota` | 苍苔 | 5★ | WARRIOR/instructor | 2 | 1 | 4 | `[ ]` |
| #155 | 2023年7月13日 | `char_4102_threye` | 凛视 | 5★ | SUPPORT/ritualist | 2 | 1 | 5 | `[ ]` |
| #156 | 2023年7月6日 | `char_2012_typhon` | 提丰 | 6★ | SNIPER/siegesniper | 3 | 3 | 1 | `[x]` |
| #157 | 2023年7月6日 | `char_341_sntlla` | 寒檀 | 5★ | CASTER/splashcaster | 2 | 1 | 5 | `[ ]` |
| #158 | 2023年6月8日 | `char_1032_excu2` | 圣约送葬人 | 6★ | WARRIOR/reaper | 3 | 2 | 17 | `[ ]` |
| #159 | 2023年6月8日 | `char_4015_spuria` | 空构 | 5★ | SPECIAL/geek | 2 | 1 | 6 | `[ ]` |
| #160 | 2023年6月8日 | `char_498_inside` | 隐现 | 5★ | SNIPER/fastshot | 2 | 1 | 5 | `[ ]` |
| #161 | 2023年5月22日 | `char_4093_frston` | Friston-3 | 1★ | TANK/protector | 0 | 0 | 2 | `[ ]` |
| #162 | 2023年5月1日 | `char_249_mlyss` | 缪尔赛思 | 6★ | PIONEER/tactician | 3 | 3 | 21 | `[ ]` |
| #163 | 2023年5月1日 | `char_4027_heyak` | 霍尔海雅 | 6★ | CASTER/corecaster | 3 | 3 | 11 | `[ ]` |
| #164 | 2023年5月1日 | `char_1031_slent2` | 淬羽赫默 | 6★ | SUPPORT/blessing | 3 | 2 | 11 | `[ ]` |
| #165 | 2023年5月1日 | `char_4006_melnte` | 玫拉 | 5★ | SNIPER/closerange | 2 | 1 | 3 | `[ ]` |
| #166 | 2023年4月6日 | `char_4087_ines` | 伊内丝 | 6★ | PIONEER/agent | 3 | 1 | 12 | `[ ]` |
| #167 | 2023年4月6日 | `char_464_cement` | 洋灰 | 5★ | TANK/duelist | 2 | 1 | 5 | `[ ]` |
| #168 | 2023年4月6日 | `char_154_morgan` | 摩根 | 5★ | WARRIOR/fearless | 2 | 1 | 7 | `[ ]` |
| #169 | 2023年4月6日 | `char_491_humus` | 休谟斯 | 4★ | WARRIOR/reaper | 2 | 1 | 13 | `[ ]` |
| #170 | 2023年4月1日 | `char_4091_ulika` | U-Official | 1★ | SUPPORT/bard | 0 | 0 | 3 | `[ ]` |
| #171 | 2023年3月7日 | `char_1029_yato2` | 麒麟R夜刀 | 6★ | SPECIAL/executor | 3 | 2 | 11 | `[ ]` |
| #172 | 2023年3月7日 | `char_1030_noirc2` | 火龙S黑角 | 5★ | WARRIOR/musha | 2 | 1 | 14 | `[ ]` |
| #173 | 2023年3月7日 | `char_4077_palico` | 泰拉大陆调查团 | 1★ | SNIPER/bombarder | 0 | 0 | 8 | `[ ]` |
| #174 | 2023年2月14日 | `char_4082_qiubai` | 仇白 | 6★ | WARRIOR/lord | 3 | 2 | 11 | `[ ]` |
| #175 | 2023年2月14日 | `char_4083_chimes` | 铎铃 | 5★ | WARRIOR/crusher | 2 | 1 | 6 | `[ ]` |
| #176 | 2023年1月17日 | `char_2024_chyue` | 重岳 | 6★ | WARRIOR/fighter | 3 | 2 | 9 | `[ ]` |
| #177 | 2023年1月17日 | `char_4080_lin` | 林 | 6★ | CASTER/phalanx | 3 | 2 | 13 | `[ ]` |
| #178 | 2023年1月17日 | `char_493_firwhl` | 火哨 | 5★ | TANK/fortress | 2 | 1 | 7 | `[ ]` |
| #179 | 2023年1月17日 | `char_4078_bdhkgt` | 截云 | 5★ | SNIPER/aoesniper | 2 | 1 | 6 | `[ ]` |
| #180 | 2022年12月15日 | `char_1020_reed2` | 焰影苇草 | 6★ | MEDIC/incantationmedic | 3 | 2 | 17 | `[ ]` |
| #181 | 2022年12月15日 | `char_297_hamoni` | 和弦 | 5★ | CASTER/mystic | 2 | 1 | 6 | `[ ]` |
| #182 | 2022年12月15日 | `char_4017_puzzle` | 谜图 | 5★ | PIONEER/agent | 2 | 1 | 6 | `[ ]` |
| #183 | 2022年11月1日 | `char_1028_texas2` | 缄默德克萨斯 | 6★ | SPECIAL/executor | 3 | 2 | 20 | `[ ]` |
| #184 | 2022年11月1日 | `char_4065_judge` | 斥罪 | 6★ | TANK/unyield | 3 | 2 | 13 | `[ ]` |
| #185 | 2022年11月1日 | `char_427_vigil` | 伺夜 | 6★ | PIONEER/tactician | 3 | 2 | 13 | `[ ]` |
| #186 | 2022年11月1日 | `char_4014_lunacu` | 子月 | 5★ | SNIPER/longrange | 2 | 1 | 7 | `[ ]` |
| #187 | 2022年11月1日 | `char_466_qanik` | 雪绒 | 5★ | CASTER/corecaster | 2 | 1 | 7 | `[ ]` |
| #188 | 2022年11月1日 | `char_4063_quartz` | 石英 | 4★ | WARRIOR/crusher | 2 | 1 | 5 | `[ ]` |
| #189 | 2022年10月11日 | `char_4072_ironmn` | 白铁 | 6★ | SUPPORT/craftsman | 3 | 2 | 7 | `[ ]` |
| #190 | 2022年10月11日 | `char_4071_peper` | 明椒 | 5★ | MEDIC/chainhealer | 2 | 1 | 6 | `[ ]` |
| #191 | 2022年10月11日 | `char_157_dagda` | 达格达 | 5★ | WARRIOR/fighter | 2 | 1 | 8 | `[ ]` |
| #192 | 2022年10月11日 | `char_4062_totter` | 铅踝 | 4★ | SNIPER/siegesniper | 2 | 1 | 3 | `[ ]` |
| #193 | 2022年9月27日 | `char_4066_highmo` | 海沫 | 5★ | WARRIOR/reaper | 2 | 1 | 6 | `[ ]` |
| #194 | 2022年9月15日 | `char_4067_lolxh` | 罗小黑 | 4★ | WARRIOR/lord | 2 | 1 | 8 | `[ ]` |
| #195 | 2022年9月8日 | `char_4064_mlynar` | 玛恩纳 | 6★ | WARRIOR/librator | 3 | 1 | 15 | `[ ]` |
| #196 | 2022年9月8日 | `char_4032_provs` | 但书 | 5★ | SUPPORT/slower | 2 | 1 | 4 | `[ ]` |
| #197 | 2022年8月11日 | `char_1026_gvial2` | 百炼嘉维尔 | 6★ | WARRIOR/centurion | 3 | 3 | 16 | `[ ]` |
| #198 | 2022年8月11日 | `char_4055_bgsnow` | 鸿雪 | 6★ | SNIPER/closerange | 3 | 2 | 7 | `[ ]` |
| #199 | 2022年8月11日 | `char_497_ctable` | 晓歌 | 5★ | PIONEER/agent | 2 | 1 | 5 | `[ ]` |
| #200 | 2022年8月11日 | `char_4054_malist` | 至简 | 5★ | CASTER/funnel | 2 | 1 | 5 | `[ ]` |
| #201 | 2022年7月5日 | `char_4048_doroth` | 多萝西 | 6★ | SPECIAL/traper | 3 | 2 | 10 | `[ ]` |
| #202 | 2022年7月5日 | `char_1027_greyy2` | 承曦格雷伊 | 5★ | SNIPER/bombarder | 2 | 1 | 7 | `[ ]` |
| #203 | 2022年7月5日 | `char_135_halo` | 星源 | 5★ | CASTER/chain | 2 | 1 | 11 | `[ ]` |
| #204 | 2022年6月9日 | `char_4046_ebnhlz` | 黑键 | 6★ | CASTER/mystic | 3 | 3 | 14 | `[ ]` |
| #205 | 2022年6月9日 | `char_1024_hbisc2` | 濯尘芙蓉 | 5★ | MEDIC/incantationmedic | 2 | 1 | 6 | `[ ]` |
| #206 | 2022年6月9日 | `char_4047_pianst` | 车尔尼 | 5★ | TANK/artsprotector | 2 | 1 | 8 | `[ ]` |
| #207 | 2022年5月19日 | `char_4043_erato` | 埃拉托 | 5★ | SNIPER/siegesniper | 2 | 1 | 2 | `[ ]` |
| #208 | 2022年5月1日 | `char_1023_ghost2` | 归溟幽灵鲨 | 6★ | SPECIAL/dollkeeper | 3 | 3 | 12 | `[ ]` |
| #209 | 2022年5月1日 | `char_4009_irene` | 艾丽妮 | 6★ | WARRIOR/sword | 3 | 3 | 10 | `[ ]` |
| #210 | 2022年5月1日 | `char_4042_lumen` | 流明 | 6★ | MEDIC/healer | 3 | 2 | 16 | `[ ]` |
| #211 | 2022年5月1日 | `char_433_windft` | 掠风 | 5★ | SUPPORT/craftsman | 2 | 1 | 8 | `[ ]` |
| #212 | 2022年4月14日 | `char_4039_horn` | 号角 | 6★ | TANK/fortress | 3 | 3 | 18 | `[ ]` |
| #213 | 2022年4月14日 | `char_4040_rockr` | 洛洛 | 5★ | CASTER/funnel | 2 | 1 | 9 | `[ ]` |
| #214 | 2022年4月14日 | `char_4045_heidi` | 海蒂 | 5★ | SUPPORT/bard | 2 | 1 | 5 | `[ ]` |
| #215 | 2022年4月14日 | `char_4041_chnut` | 褐果 | 4★ | MEDIC/wandermedic | 2 | 1 | 6 | `[ ]` |
| #216 | 2022年3月15日 | `char_300_phenxi` | 菲亚梅塔 | 6★ | SNIPER/aoesniper | 3 | 3 | 17 | `[ ]` |
| #217 | 2022年3月15日 | `char_4016_kazema` | 风丸 | 5★ | SPECIAL/dollkeeper | 2 | 1 | 11 | `[ ]` |
| #218 | 2022年3月15日 | `char_4036_forcer` | 见行者 | 5★ | SPECIAL/pusher | 2 | 1 | 12 | `[ ]` |
| #219 | 2022年2月15日 | `char_377_gdglow` | 澄闪 | 6★ | CASTER/funnel | 3 | 2 | 10 | `[ ]` |
| #220 | 2022年2月15日 | `char_492_quercu` | 夏栎 | 5★ | SUPPORT/blessing | 2 | 1 | 4 | `[ ]` |
| #221 | 2022年1月25日 | `char_2023_ling` | 令 | 6★ | SUPPORT/summoner | 3 | 1 | 0 | `[x]` |
| #222 | 2022年1月25日 | `char_322_lmlee` | 老鲤 | 6★ | SPECIAL/merchant | 3 | 2 | 21 | `[ ]` |
| #223 | 2022年1月25日 | `char_476_blkngt` | 夜半 | 5★ | PIONEER/tactician | 2 | 1 | 13 | `[ ]` |
| #224 | 2022年1月25日 | `char_1021_kroos2` | 寒芒克洛丝 | 5★ | SNIPER/fastshot | 2 | 1 | 3 | `[ ]` |
| #225 | 2022年1月10日 | `char_4019_ncdeer` | 九色鹿 | 5★ | SUPPORT/blessing | 2 | 1 | 5 | `[ ]` |
| #226 | 2022年1月5日 | `char_4025_aprot2` | 暮落 | 5★ | TANK/artsprotector | 2 | 1 | 6 | `[ ]` |
| #227 | 2021年12月21日 | `char_206_gnosis` | 灵知 | 6★ | SUPPORT/underminer | 3 | 3 | 7 | `[ ]` |
| #228 | 2021年12月21日 | `char_422_aurora` | 极光 | 5★ | TANK/duelist | 2 | 1 | 7 | `[ ]` |
| #229 | 2021年12月21日 | `char_4013_kjera` | 耶拉 | 5★ | CASTER/funnel | 2 | 1 | 10 | `[ ]` |
| #230 | 2021年11月1日 | `char_1014_nearl2` | 耀骑士临光 | 6★ | WARRIOR/fearless | 3 | 2 | 11 | `[ ]` |
| #231 | 2021年11月1日 | `char_420_flamtl` | 焰尾 | 6★ | PIONEER/pioneer | 3 | 2 | 11 | `[ ]` |
| #232 | 2021年11月1日 | `char_489_serum` | 蚀清 | 5★ | CASTER/blastcaster | 2 | 1 | 4 | `[ ]` |
| #233 | 2021年11月1日 | `char_496_wildmn` | 野鬃 | 5★ | PIONEER/charger | 2 | 1 | 7 | `[ ]` |
| #234 | 2021年11月1日 | `char_449_glider` | 蜜莓 | 5★ | MEDIC/wandermedic | 2 | 1 | 5 | `[ ]` |
| #235 | 2021年11月1日 | `char_4004_pudd` | 布丁 | 4★ | CASTER/chain | 2 | 1 | 3 | `[ ]` |
| #236 | 2021年11月1日 | `char_4000_jnight` | 正义骑士号 | 1★ | SNIPER/fastshot | 0 | 0 | 3 | `[ ]` |
| #237 | 2021年10月15日 | `char_430_fartth` | 远牙 | 6★ | SNIPER/longrange | 3 | 2 | 4 | `[ ]` |
| #238 | 2021年10月15日 | `char_431_ashlok` | 灰毫 | 5★ | TANK/fortress | 2 | 1 | 3 | `[ ]` |
| #239 | 2021年9月17日 | `char_479_sleach` | 琴柳 | 6★ | PIONEER/bearer | 3 | 2 | 18 | `[ ]` |
| #240 | 2021年9月17日 | `char_473_mberry` | 桑葚 | 5★ | MEDIC/wandermedic | 2 | 1 | 5 | `[ ]` |
| #241 | 2021年9月17日 | `char_484_robrta` | 罗比菈塔 | 4★ | SUPPORT/craftsman | 2 | 1 | 6 | `[ ]` |
| #242 | 2021年8月3日 | `char_1013_chen2` | 假日威龙陈 | 6★ | SNIPER/reaperrange | 3 | 2 | 14 | `[ ]` |
| #243 | 2021年8月3日 | `char_437_mizuki` | 水月 | 6★ | SPECIAL/stalker | 3 | 3 | 13 | `[ ]` |
| #244 | 2021年8月3日 | `char_421_crow` | 羽毛笔 | 5★ | WARRIOR/reaper | 2 | 1 | 6 | `[ ]` |
| #245 | 2021年8月3日 | `char_486_takila` | 龙舌兰 | 5★ | WARRIOR/librator | 2 | 1 | 11 | `[ ]` |
| #246 | 2021年7月2日 | `char_485_pallas` | 帕拉斯 | 6★ | WARRIOR/instructor | 3 | 2 | 13 | `[ ]` |
| #247 | 2021年6月1日 | `char_426_billro` | 卡涅利安 | 6★ | CASTER/phalanx | 3 | 2 | 10 | `[ ]` |
| #248 | 2021年6月1日 | `char_478_kirara` | 绮良 | 5★ | SPECIAL/stalker | 2 | 1 | 7 | `[ ]` |
| #249 | 2021年6月1日 | `char_369_bena` | 贝娜 | 5★ | SPECIAL/dollkeeper | 2 | 1 | 10 | `[ ]` |
| #250 | 2021年6月1日 | `char_469_indigo` | 深靛 | 4★ | CASTER/mystic | 2 | 1 | 9 | `[ ]` |
| #251 | 2021年5月1日 | `char_1012_skadi2` | 浊心斯卡蒂 | 6★ | SUPPORT/bard | 3 | 2 | 10 | `[ ]` |
| #252 | 2021年5月1日 | `char_003_kalts` | 凯尔希 | 6★ | MEDIC/physician | 3 | 3 | 8 | `[ ]` |
| #253 | 2021年5月1日 | `char_474_glady` | 歌蕾蒂娅 | 6★ | SPECIAL/hookmaster | 3 | 2 | 17 | `[ ]` |
| #254 | 2021年5月1日 | `char_475_akafyu` | 赤冬 | 5★ | WARRIOR/musha | 2 | 1 | 6 | `[ ]` |
| #255 | 2021年4月15日 | `char_472_pasngr` | 异客 | 6★ | CASTER/chain | 3 | 3 | 20 | `[ ]` |
| #256 | 2021年4月15日 | `char_363_toddi` | 熔泉 | 5★ | SNIPER/siegesniper | 2 | 1 | 6 | `[ ]` |
| #257 | 2021年4月15日 | `char_304_zebra` | 暴雨 | 5★ | TANK/protector | 2 | 1 | 5 | `[ ]` |
| #258 | 2021年3月9日 | `char_456_ash` | 灰烬 | 6★ | SNIPER/fastshot | 3 | 2 | 14 | `[ ]` |
| #259 | 2021年3月9日 | `char_458_rfrost` | 霜华 | 5★ | SPECIAL/traper | 2 | 1 | 6 | `[ ]` |
| #260 | 2021年3月9日 | `char_457_blitz` | 闪击 | 5★ | TANK/shotprotector | 2 | 1 | 7 | `[ ]` |
| #261 | 2021年3月9日 | `char_459_tachak` | 战车 | 5★ | WARRIOR/sword | 2 | 1 | 6 | `[ ]` |
| #262 | 2021年2月5日 | `char_2015_dusk` | 夕 | 6★ | CASTER/splashcaster | 3 | 3 | 10 | `[ ]` |
| #263 | 2021年2月5日 | `char_362_saga` | 嵯峨 | 6★ | PIONEER/pioneer | 3 | 2 | 11 | `[ ]` |
| #264 | 2021年2月5日 | `char_455_nothin` | 乌有 | 5★ | SPECIAL/merchant | 2 | 1 | 15 | `[ ]` |
| #265 | 2021年2月5日 | `char_1011_lava2` | 炎狱炎熔 | 5★ | CASTER/splashcaster | 2 | 1 | 7 | `[ ]` |
| #266 | 2021年1月19日 | `char_402_tuye` | 图耶 | 5★ | MEDIC/physician | 2 | 1 | 6 | `[ ]` |
| #267 | 2021年1月5日 | `char_332_archet` | 空弦 | 6★ | SNIPER/fastshot | 3 | 3 | 10 | `[ ]` |
| #268 | 2021年1月5日 | `char_338_iris` | 爱丽丝 | 5★ | CASTER/mystic | 2 | 1 | 6 | `[ ]` |
| #269 | 2021年1月5日 | `char_452_bstalk` | 豆苗 | 4★ | PIONEER/tactician | 2 | 1 | 9 | `[ ]` |
| #270 | 2020年12月17日 | `char_264_f12yin` | 山 | 6★ | WARRIOR/fighter | 3 | 2 | 16 | `[ ]` |
| #271 | 2020年12月17日 | `char_214_kafka` | 卡夫卡 | 5★ | SPECIAL/executor | 2 | 1 | 5 | `[ ]` |
| #272 | 2020年12月17日 | `char_451_robin` | 罗宾 | 5★ | SPECIAL/traper | 2 | 1 | 7 | `[ ]` |
| #273 | 2020年12月17日 | `char_440_pinecn` | 松果 | 4★ | SNIPER/reaperrange | 2 | 1 | 14 | `[ ]` |
| #274 | 2020年11月1日 | `char_1001_amiya2` | 阿米娅(近卫) | 5★ | WARRIOR/artsfghter | 2 | 0 | 11 | `[ ]` |
| #275 | 2020年11月1日 | `char_391_rosmon` | 迷迭香 | 6★ | SNIPER/bombarder | 3 | 2 | 12 | `[ ]` |
| #276 | 2020年11月1日 | `char_311_mudrok` | 泥岩 | 6★ | TANK/unyield | 3 | 2 | 8 | `[ ]` |
| #277 | 2020年11月1日 | `char_436_whispr` | 絮雨 | 5★ | MEDIC/healer | 2 | 1 | 8 | `[ ]` |
| #278 | 2020年11月1日 | `char_347_jaksel` | 杰克 | 4★ | WARRIOR/fighter | 2 | 1 | 7 | `[ ]` |
| #279 | 2020年10月15日 | `char_423_blemsh` | 瑕光 | 6★ | TANK/guardian | 3 | 2 | 8 | `[ ]` |
| #280 | 2020年10月15日 | `char_346_aosta` | 奥斯塔 | 5★ | SNIPER/reaperrange | 2 | 1 | 5 | `[ ]` |
| #281 | 2020年10月15日 | `char_265_sophia` | 鞭刃 | 5★ | WARRIOR/instructor | 2 | 1 | 7 | `[ ]` |
| #282 | 2020年10月15日 | `char_381_bubble` | 泡泡 | 4★ | TANK/protector | 2 | 1 | 2 | `[ ]` |
| #283 | 2020年9月24日 | `char_350_surtr` | 史尔特尔 | 6★ | WARRIOR/artsfghter | 3 | 2 | 11 | `[ ]` |
| #284 | 2020年9月24日 | `char_365_aprl` | 四月 | 5★ | SNIPER/fastshot | 2 | 1 | 3 | `[ ]` |
| #285 | 2020年9月24日 | `char_388_mint` | 薄绿 | 5★ | CASTER/phalanx | 2 | 1 | 10 | `[ ]` |
| #286 | 2020年9月24日 | `char_271_spikes` | 芳汀 | 4★ | WARRIOR/lord | 2 | 1 | 7 | `[ ]` |
| #287 | 2020年8月25日 | `char_416_zumama` | 森蚺 | 6★ | TANK/duelist | 3 | 3 | 8 | `[ ]` |
| #288 | 2020年8月25日 | `char_415_flint` | 燧石 | 5★ | WARRIOR/fighter | 2 | 1 | 8 | `[ ]` |
| #289 | 2020年8月25日 | `char_411_tomimi` | 特米米 | 5★ | CASTER/corecaster | 2 | 1 | 6 | `[ ]` |
| #290 | 2020年8月25日 | `char_366_acdrop` | 酸糖 | 4★ | SNIPER/closerange | 2 | 1 | 2 | `[ ]` |
| #291 | 2020年8月11日 | `char_293_thorns` | 棘刺 | 6★ | WARRIOR/lord | 3 | 2 | 15 | `[ ]` |
| #292 | 2020年8月11日 | `char_218_cuttle` | 安哲拉 | 5★ | SNIPER/longrange | 2 | 1 | 3 | `[ ]` |
| #293 | 2020年8月11日 | `char_272_strong` | 孑 | 4★ | SPECIAL/merchant | 2 | 1 | 6 | `[ ]` |
| #294 | 2020年7月28日 | `char_349_chiave` | 贾维 | 5★ | PIONEER/pioneer | 2 | 1 | 3 | `[ ]` |
| #295 | 2020年7月28日 | `char_344_beewax` | 蜜蜡 | 5★ | CASTER/phalanx | 2 | 1 | 6 | `[ ]` |
| #296 | 2020年7月28日 | `char_336_folivo` | 稀音 | 5★ | SUPPORT/summoner | 2 | 1 | 8 | `[ ]` |
| #297 | 2020年7月9日 | `char_358_lisa` | 铃兰 | 6★ | SUPPORT/slower | 3 | 2 | 6 | `[ ]` |
| #298 | 2020年7月9日 | `char_294_ayer` | 断崖 | 5★ | WARRIOR/lord | 2 | 1 | 5 | `[ ]` |
| #299 | 2020年7月9日 | `char_345_folnic` | 亚叶 | 5★ | MEDIC/physician | 2 | 1 | 5 | `[ ]` |
| #300 | 2020年7月9日 | `char_328_cammou` | 卡达 | 4★ | CASTER/funnel | 2 | 1 | 8 | `[ ]` |
| #301 | 2020年6月18日 | `char_197_poca` | 早露 | 6★ | SNIPER/siegesniper | 3 | 2 | 6 | `[ ]` |
| #302 | 2020年6月18日 | `char_373_lionhd` | 莱恩哈特 | 5★ | CASTER/splashcaster | 2 | 1 | 6 | `[ ]` |
| #303 | 2020年6月18日 | `char_405_absin` | 苦艾 | 5★ | CASTER/corecaster | 2 | 1 | 4 | `[ ]` |
| #304 | 2020年6月18日 | `char_258_podego` | 波登可 | 4★ | SUPPORT/slower | 2 | 1 | 2 | `[ ]` |
| #305 | 2020年6月2日 | `char_343_tknogi` | 月禾 | 5★ | SUPPORT/blessing | 2 | 1 | 7 | `[ ]` |
| #306 | 2020年6月2日 | `char_378_asbest` | 石棉 | 5★ | TANK/artsprotector | 2 | 1 | 4 | `[ ]` |
| #307 | 2020年5月1日 | `char_113_cqbw` | W | 6★ | SNIPER/aoesniper | 3 | 2 | 7 | `[ ]` |
| #308 | 2020年5月1日 | `char_400_weedy` | 温蒂 | 6★ | SPECIAL/pusher | 3 | 2 | 17 | `[ ]` |
| #309 | 2020年5月1日 | `char_401_elysm` | 极境 | 5★ | PIONEER/bearer | 2 | 1 | 9 | `[ ]` |
| #310 | 2020年5月1日 | `char_376_therex` | THRM-EX | 1★ | SPECIAL/executor | 0 | 0 | 4 | `[ ]` |
| #311 | 2020年4月21日 | `char_250_phatom` | 傀影 | 6★ | SPECIAL/executor | 3 | 3 | 13 | `[ ]` |
| #312 | 2020年4月21日 | `char_254_vodfox` | 巫恋 | 5★ | SUPPORT/underminer | 2 | 1 | 4 | `[ ]` |
| #313 | 2020年4月21日 | `char_333_sidero` | 铸铁 | 5★ | WARRIOR/artsfghter | 2 | 1 | 5 | `[ ]` |
| #314 | 2020年4月21日 | `char_301_cutter` | 刻刀 | 4★ | WARRIOR/sword | 2 | 1 | 5 | `[ ]` |
| #315 | 2020年4月1日 | `char_159_peacok` | 断罪者 | 4★ | WARRIOR/fearless | 2 | 1 | 12 | `[ ]` |
| #316 | 2020年3月17日 | `char_222_bpipe` | 风笛 | 6★ | PIONEER/charger | 3 | 2 | 4 | `[ ]` |
| #317 | 2020年3月17日 | `char_379_sesa` | 慑砂 | 5★ | SNIPER/aoesniper | 2 | 1 | 4 | `[ ]` |
| #318 | 2020年3月17日 | `char_252_bibeak` | 柏喙 | 5★ | WARRIOR/sword | 2 | 1 | 6 | `[ ]` |
| #319 | 2020年3月17日 | `char_337_utage` | 宴 | 4★ | WARRIOR/musha | 2 | 1 | 8 | `[ ]` |
| #320 | 2020年3月3日 | `char_385_finlpp` | 清流 | 4★ | MEDIC/healer | 2 | 1 | 5 | `[ ]` |
| #321 | 2020年2月25日 | `char_2013_cerber` | 刻俄柏 | 6★ | CASTER/corecaster | 3 | 2 | 8 | `[ ]` |
| #322 | 2020年2月25日 | `char_306_leizi` | 惊蛰 | 5★ | CASTER/chain | 2 | 1 | 3 | `[ ]` |
| #323 | 2020年1月16日 | `char_2014_nian` | 年 | 6★ | TANK/protector | 3 | 2 | 14 | `[ ]` |
| #324 | 2020年1月16日 | `char_225_haak` | 阿 | 6★ | SPECIAL/geek | 3 | 2 | 6 | `[ ]` |
| #325 | 2020年1月16日 | `char_226_hmau` | 吽 | 5★ | TANK/guardian | 2 | 1 | 4 | `[ ]` |
| #326 | 2020年1月9日 | `char_383_snsant` | 雪雉 | 5★ | SPECIAL/hookmaster | 2 | 1 | 7 | `[ ]` |
| #327 | 2019年12月24日 | `char_017_huang` | 煌 | 6★ | WARRIOR/centurion | 3 | 2 | 13 | `[ ]` |
| #328 | 2019年12月24日 | `char_367_swllow` | 灰喉 | 5★ | SNIPER/fastshot | 2 | 1 | 2 | `[ ]` |
| #329 | 2019年12月24日 | `char_302_glaze` | 安比尔 | 4★ | SNIPER/longrange | 2 | 1 | 4 | `[ ]` |
| #330 | 2019年12月10日 | `char_356_broca` | 布洛卡 | 5★ | WARRIOR/centurion | 2 | 1 | 4 | `[ ]` |
| #331 | 2019年12月10日 | `char_261_sddrag` | 苇草 | 5★ | PIONEER/charger | 2 | 1 | 3 | `[ ]` |
| #332 | 2019年11月19日 | `char_213_mostma` | 莫斯提马 | 6★ | CASTER/splashcaster | 3 | 2 | 7 | `[ ]` |
| #333 | 2019年11月19日 | `char_243_waaifu` | 槐琥 | 5★ | SPECIAL/executor | 2 | 1 | 11 | `[ ]` |
| #334 | 2019年11月19日 | `char_325_bison` | 拜松 | 5★ | TANK/protector | 2 | 1 | 7 | `[ ]` |
| #335 | 2019年11月19日 | `char_133_mm` | 梅 | 4★ | SNIPER/fastshot | 2 | 1 | 5 | `[ ]` |
| #336 | 2019年11月1日 | `char_275_breeze` | 微风 | 5★ | MEDIC/ringhealer | 2 | 1 | 3 | `[ ]` |
| #337 | 2019年11月1日 | `char_355_ethan` | 伊桑 | 4★ | SPECIAL/stalker | 2 | 1 | 6 | `[ ]` |
| #338 | 2019年10月15日 | `char_248_mgllan` | 麦哲伦 | 6★ | SUPPORT/summoner | 3 | 2 | 6 | `[ ]` |
| #339 | 2019年10月15日 | `char_279_excu` | 送葬人 | 5★ | SNIPER/reaperrange | 2 | 1 | 3 | `[ ]` |
| #340 | 2019年10月15日 | `char_131_flameb` | 炎客 | 5★ | WARRIOR/fearless | 2 | 1 | 3 | `[ ]` |
| #341 | 2019年10月15日 | `char_190_clour` | 红云 | 4★ | SNIPER/fastshot | 2 | 1 | 2 | `[ ]` |
| #342 | 2019年10月1日 | `char_260_durnar` | 坚雷 | 4★ | TANK/artsprotector | 2 | 1 | 0 | `[ ]` |
| #343 | 2019年9月10日 | `char_188_helage` | 赫拉格 | 6★ | WARRIOR/musha | 3 | 2 | 9 | `[ ]` |
| #344 | 2019年9月10日 | `char_274_astesi` | 星极 | 5★ | WARRIOR/artsfghter | 2 | 1 | 5 | `[ ]` |
| #345 | 2019年9月10日 | `char_151_myrtle` | 桃金娘 | 4★ | PIONEER/bearer | 2 | 1 | 6 | `[ ]` |
| #346 | 2019年8月27日 | `char_340_shwaz` | 黑 | 6★ | SNIPER/closerange | 3 | 2 | 3 | `[ ]` |
| #347 | 2019年8月27日 | `char_326_glacus` | 格劳克斯 | 5★ | SUPPORT/slower | 2 | 1 | 7 | `[ ]` |
| #348 | 2019年8月27日 | `char_348_ceylon` | 锡兰 | 5★ | MEDIC/healer | 2 | 1 | 9 | `[ ]` |
| #349 | 2019年8月27日 | `char_298_susuro` | 苏苏洛 | 4★ | MEDIC/physician | 2 | 1 | 3 | `[ ]` |
| #350 | 2019年7月9日 | `char_010_chen` | 陈 | 6★ | WARRIOR/sword | 3 | 2 | 6 | `[ ]` |
| #351 | 2019年7月9日 | `char_308_swire` | 诗怀雅 | 5★ | WARRIOR/instructor | 2 | 1 | 4 | `[ ]` |
| #352 | 2019年7月9日 | `char_253_greyy` | 格雷伊 | 4★ | CASTER/splashcaster | 2 | 1 | 2 | `[ ]` |
| #353 | 2019年7月9日 | `char_284_spot` | 斑点 | 3★ | TANK/guardian | 1 | 0 | 1 | `[ ]` |
| #354 | 2019年7月9日 | `char_281_popka` | 泡普卡 | 3★ | WARRIOR/centurion | 1 | 0 | 0 | `[ ]` |
| #355 | 2019年5月30日 | `char_263_skadi` | 斯卡蒂 | 6★ | WARRIOR/fearless | 3 | 2 | 2 | `[ ]` |
| #356 | 2019年5月30日 | `char_220_grani` | 格拉尼 | 5★ | PIONEER/charger | 2 | 1 | 4 | `[ ]` |
| #357 | 2019年5月30日 | `char_164_nightm` | 夜魔 | 5★ | CASTER/corecaster | 2 | 1 | 8 | `[ ]` |
| #358 | 2019年5月30日 | `char_137_brownb` | 猎蜂 | 4★ | WARRIOR/fighter | 2 | 1 | 4 | `[ ]` |
| #359 | 2019年5月30日 | `char_283_midn` | 月见夜 | 3★ | WARRIOR/lord | 1 | 0 | 0 | `[ ]` |
| #360 | 2019年5月23日 | `char_282_catap` | 空爆 | 3★ | SNIPER/aoesniper | 1 | 0 | 1 | `[ ]` |
| #361 | 2019年4月30日 | `char_230_savage` | 暴行 | 5★ | WARRIOR/centurion | 2 | 1 | 5 | `[ ]` |
| #362 | 2019年4月30日 | `char_172_svrash` | 银灰 | 6★ | WARRIOR/lord | 3 | 1 | 4 | `[ ]` |
| #363 | 2019年4月30日 | `char_202_demkni` | 塞雷娅 | 6★ | TANK/guardian | 3 | 2 | 10 | `[ ]` |
| #364 | 2019年4月30日 | `char_136_hsguma` | 星熊 | 6★ | TANK/protector | 3 | 2 | 1 | `[ ]` |
| #365 | 2019年4月30日 | `char_179_cgbird` | 夜莺 | 6★ | MEDIC/ringhealer | 3 | 2 | 8 | `[ ]` |
| #366 | 2019年4月30日 | `char_147_shining` | 闪灵 | 6★ | MEDIC/physician | 3 | 2 | 3 | `[ ]` |
| #367 | 2019年4月30日 | `char_291_aglina` | 安洁莉娜 | 6★ | SUPPORT/slower | 3 | 3 | 5 | `[ ]` |
| #368 | 2019年4月30日 | `char_180_amgoat` | 艾雅法拉 | 6★ | CASTER/corecaster | 3 | 2 | 17 | `[ ]` |
| #369 | 2019年4月30日 | `char_134_ifrit` | 伊芙利特 | 6★ | CASTER/blastcaster | 3 | 2 | 7 | `[ ]` |
| #370 | 2019年4月30日 | `char_112_siege` | 推进之王 | 6★ | PIONEER/pioneer | 3 | 2 | 5 | `[ ]` |
| #371 | 2019年4月30日 | `char_103_angel` | 能天使 | 6★ | SNIPER/fastshot | 3 | 2 | 3 | `[ ]` |
| #372 | 2019年4月30日 | `char_241_panda` | 食铁兽 | 5★ | SPECIAL/pusher | 2 | 1 | 7 | `[ ]` |
| #373 | 2019年4月30日 | `char_215_mantic` | 狮蝎 | 5★ | SPECIAL/stalker | 2 | 1 | 5 | `[ ]` |
| #374 | 2019年4月30日 | `char_101_sora` | 空 | 5★ | SUPPORT/bard | 2 | 1 | 4 | `[ ]` |
| #375 | 2019年4月30日 | `char_195_glassb` | 真理 | 5★ | SUPPORT/slower | 2 | 1 | 3 | `[ ]` |
| #376 | 2019年4月30日 | `char_174_slbell` | 初雪 | 5★ | SUPPORT/underminer | 2 | 1 | 5 | `[ ]` |
| #377 | 2019年4月30日 | `char_173_slchan` | 崖心 | 5★ | SPECIAL/hookmaster | 2 | 1 | 8 | `[ ]` |
| #378 | 2019年4月30日 | `char_158_milu` | 守林人 | 5★ | SNIPER/longrange | 2 | 1 | 2 | `[ ]` |
| #379 | 2019年4月30日 | `char_145_prove` | 普罗旺斯 | 5★ | SNIPER/closerange | 2 | 1 | 3 | `[ ]` |
| #380 | 2019年4月30日 | `char_163_hpsts` | 火神 | 5★ | TANK/unyield | 2 | 1 | 6 | `[ ]` |
| #381 | 2019年4月30日 | `char_201_moeshd` | 可颂 | 5★ | TANK/protector | 2 | 1 | 9 | `[ ]` |
| #382 | 2019年4月30日 | `char_107_liskam` | 雷蛇 | 5★ | TANK/shotprotector | 2 | 1 | 7 | `[ ]` |
| #383 | 2019年4月30日 | `char_144_red` | 红 | 5★ | SPECIAL/executor | 2 | 1 | 4 | `[ ]` |
| #384 | 2019年4月30日 | `char_148_nearl` | 临光 | 5★ | TANK/guardian | 2 | 1 | 4 | `[ ]` |
| #385 | 2019年4月30日 | `char_171_bldsk` | 华法琳 | 5★ | MEDIC/physician | 2 | 1 | 8 | `[ ]` |
| #386 | 2019年4月30日 | `char_108_silent` | 赫默 | 5★ | MEDIC/physician | 2 | 1 | 3 | `[ ]` |
| #387 | 2019年4月30日 | `char_242_otter` | 梅尔 | 5★ | SUPPORT/summoner | 2 | 1 | 7 | `[ ]` |
| #388 | 2019年4月30日 | `char_166_skfire` | 天火 | 5★ | CASTER/splashcaster | 2 | 1 | 3 | `[ ]` |
| #389 | 2019年4月30日 | `char_002_amiya` | 阿米娅 | 5★ | CASTER/corecaster | 3 | 3 | 10 | `[ ]` |
| #390 | 2019年4月30日 | `char_219_meteo` | 陨星 | 5★ | SNIPER/aoesniper | 2 | 1 | 2 | `[ ]` |
| #391 | 2019年4月30日 | `char_204_platnm` | 白金 | 5★ | SNIPER/fastshot | 2 | 1 | 5 | `[ ]` |
| #392 | 2019年4月30日 | `char_129_bluep` | 蓝毒 | 5★ | SNIPER/fastshot | 2 | 1 | 4 | `[ ]` |
| #393 | 2019年4月30日 | `char_143_ghost` | 幽灵鲨 | 5★ | WARRIOR/centurion | 2 | 1 | 2 | `[ ]` |
| #394 | 2019年4月30日 | `char_140_whitew` | 拉普兰德 | 5★ | WARRIOR/lord | 2 | 1 | 2 | `[ ]` |
| #395 | 2019年4月30日 | `char_155_tiger` | 因陀罗 | 5★ | WARRIOR/fighter | 2 | 1 | 6 | `[ ]` |
| #396 | 2019年4月30日 | `char_106_franka` | 芙兰卡 | 5★ | WARRIOR/fearless | 2 | 1 | 2 | `[ ]` |
| #397 | 2019年4月30日 | `char_102_texas` | 德克萨斯 | 5★ | PIONEER/pioneer | 2 | 1 | 2 | `[ ]` |
| #398 | 2019年4月30日 | `char_115_headbr` | 凛冬 | 5★ | PIONEER/pioneer | 2 | 1 | 2 | `[ ]` |
| #399 | 2019年4月30日 | `char_128_plosis` | 白面鸮 | 5★ | MEDIC/ringhealer | 2 | 1 | 2 | `[ ]` |
| #400 | 2019年4月30日 | `char_277_sqrrel` | 阿消 | 4★ | SPECIAL/pusher | 2 | 1 | 5 | `[ ]` |
| #401 | 2019年4月30日 | `char_183_skgoat` | 地灵 | 4★ | SUPPORT/slower | 2 | 1 | 3 | `[ ]` |
| #402 | 2019年4月30日 | `char_110_deepcl` | 深海色 | 4★ | SUPPORT/summoner | 2 | 1 | 6 | `[ ]` |
| #403 | 2019年4月30日 | `char_196_sunbr` | 古米 | 4★ | TANK/guardian | 2 | 1 | 5 | `[ ]` |
| #404 | 2019年4月30日 | `char_150_snakek` | 蛇屠箱 | 4★ | TANK/protector | 2 | 1 | 3 | `[ ]` |
| #405 | 2019年4月30日 | `char_199_yak` | 角峰 | 4★ | TANK/protector | 2 | 1 | 3 | `[ ]` |
| #406 | 2019年4月30日 | `char_181_flower` | 调香师 | 4★ | MEDIC/ringhealer | 2 | 1 | 1 | `[ ]` |
| #407 | 2019年4月30日 | `char_187_ccheal` | 嘉维尔 | 4★ | MEDIC/physician | 2 | 1 | 7 | `[ ]` |
| #408 | 2019年4月30日 | `char_117_myrrh` | 末药 | 4★ | MEDIC/physician | 2 | 1 | 3 | `[ ]` |
| #409 | 2019年4月30日 | `char_236_rope` | 暗索 | 4★ | SPECIAL/hookmaster | 2 | 1 | 6 | `[ ]` |
| #410 | 2019年4月30日 | `char_237_gravel` | 砾 | 4★ | SPECIAL/executor | 2 | 1 | 4 | `[ ]` |
| #411 | 2019年4月30日 | `char_185_frncat` | 慕斯 | 4★ | WARRIOR/artsfghter | 2 | 1 | 5 | `[ ]` |
| #412 | 2019年4月30日 | `char_127_estell` | 艾丝黛尔 | 4★ | WARRIOR/centurion | 2 | 1 | 2 | `[ ]` |
| #413 | 2019年4月30日 | `char_193_frostl` | 霜叶 | 4★ | WARRIOR/lord | 2 | 1 | 5 | `[ ]` |
| #414 | 2019年4月30日 | `char_289_gyuki` | 缠丸 | 4★ | WARRIOR/fearless | 2 | 1 | 1 | `[ ]` |
| #415 | 2019年4月30日 | `char_130_doberm` | 杜宾 | 4★ | WARRIOR/instructor | 2 | 1 | 3 | `[ ]` |
| #416 | 2019年4月30日 | `char_290_vigna` | 红豆 | 4★ | PIONEER/charger | 2 | 1 | 2 | `[ ]` |
| #417 | 2019年4月30日 | `char_149_scave` | 清道夫 | 4★ | PIONEER/pioneer | 2 | 1 | 2 | `[ ]` |
| #418 | 2019年4月30日 | `char_198_blackd` | 讯使 | 4★ | PIONEER/pioneer | 2 | 1 | 11 | `[ ]` |
| #419 | 2019年4月30日 | `char_118_yuki` | 白雪 | 4★ | SNIPER/aoesniper | 2 | 1 | 5 | `[ ]` |
| #420 | 2019年4月30日 | `char_126_shotst` | 流星 | 4★ | SNIPER/fastshot | 2 | 1 | 2 | `[ ]` |
| #421 | 2019年4月30日 | `char_235_jesica` | 杰西卡 | 4★ | SNIPER/fastshot | 2 | 1 | 2 | `[ ]` |
| #422 | 2019年4月30日 | `char_109_fmout` | 远山 | 4★ | CASTER/splashcaster | 2 | 1 | 3 | `[ ]` |
| #423 | 2019年4月30日 | `char_141_nights` | 夜烟 | 4★ | CASTER/corecaster | 2 | 1 | 2 | `[ ]` |
| #424 | 2019年4月30日 | `char_278_orchid` | 梓兰 | 3★ | SUPPORT/slower | 1 | 0 | 0 | `[ ]` |
| #425 | 2019年4月30日 | `char_210_stward` | 史都华德 | 3★ | CASTER/corecaster | 1 | 0 | 0 | `[ ]` |
| #426 | 2019年4月30日 | `char_212_ansel` | 安赛尔 | 3★ | MEDIC/physician | 1 | 0 | 1 | `[ ]` |
| #427 | 2019年4月30日 | `char_120_hibisc` | 芙蓉 | 3★ | MEDIC/physician | 1 | 0 | 0 | `[ ]` |
| #428 | 2019年4月30日 | `char_121_lava` | 炎熔 | 3★ | CASTER/splashcaster | 1 | 0 | 0 | `[ ]` |
| #429 | 2019年4月30日 | `char_211_adnach` | 安德切尔 | 3★ | SNIPER/fastshot | 1 | 0 | 0 | `[ ]` |
| #430 | 2019年4月30日 | `char_124_kroos` | 克洛丝 | 3★ | SNIPER/fastshot | 1 | 0 | 0 | `[ ]` |
| #431 | 2019年4月30日 | `char_122_beagle` | 米格鲁 | 3★ | TANK/protector | 1 | 0 | 0 | `[ ]` |
| #432 | 2019年4月30日 | `char_209_ardign` | 卡缇 | 3★ | TANK/protector | 1 | 0 | 0 | `[ ]` |
| #433 | 2019年4月30日 | `char_208_melan` | 玫兰莎 | 3★ | WARRIOR/fearless | 1 | 0 | 0 | `[ ]` |
| #434 | 2019年4月30日 | `char_192_falco` | 翎羽 | 3★ | PIONEER/charger | 1 | 0 | 0 | `[ ]` |
| #435 | 2019年4月30日 | `char_240_wyvern` | 香草 | 3★ | PIONEER/pioneer | 1 | 0 | 0 | `[ ]` |
| #436 | 2019年4月30日 | `char_123_fang` | 芬 | 3★ | PIONEER/pioneer | 1 | 0 | 0 | `[ ]` |
| #437 | 2019年4月30日 | `char_009_12fce` | 12F | 2★ | CASTER/splashcaster | 0 | 0 | 1 | `[ ]` |
| #438 | 2019年4月30日 | `char_501_durin` | 杜林 | 2★ | CASTER/corecaster | 0 | 0 | 1 | `[ ]` |
| #439 | 2019年4月30日 | `char_503_rang` | 巡林者 | 2★ | SNIPER/fastshot | 0 | 0 | 1 | `[ ]` |
| #440 | 2019年4月30日 | `char_500_noirc` | 黑角 | 2★ | TANK/protector | 0 | 0 | 0 | `[ ]` |
| #441 | 2019年4月30日 | `char_502_nblade` | 夜刀 | 2★ | PIONEER/pioneer | 0 | 0 | 0 | `[ ]` |
| #442 | 2019年4月30日 | `char_286_cast3` | Castle-3 | 1★ | WARRIOR/fearless | 0 | 0 | 1 | `[ ]` |
| #443 | 2019年4月30日 | `char_285_medic2` | Lancet-2 | 1★ | MEDIC/physician | 0 | 0 | 1 | `[ ]` |

</details>
