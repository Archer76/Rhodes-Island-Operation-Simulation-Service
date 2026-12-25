# SideStory「时间啊，向前！」(`act55side` / `TL`) 双源权威机制规格

- **创建日期**: 2026-12-08
- **最后更新日期**: 2026-12-08
- **取证范围**:
  1. PRTS Wiki 在线抓取（共 30 个 HTTP 200 页面，另 1 个待查词条 `暗阱` 返回 HTTP 404；已保留原始 HTML/文本与 `manifest.json` 哈希校验）
  2. 本地 `gamedata`（`stage_table.json`、`activity_table.json`、`character_table.json`、`enemy_database.json`、以及 `data/gamedata/map.ark-nights.com/levels/activities/act55side/` 下全部 23 个关卡 JSON）
- **仓外临时取证缓存**: `D:\home\DSH\ak-tactic-worklog\act55side-page-audit-20261208`（按验收规范完整保留，未删除）
- **说明**: 本文档仅作双源取证与工程规格沉淀，未改动任何 Go/Python 业务代码；PRTS 与 `gamedata` 若存在差异，均在第 6 节按来源如实分列，不做主观合并。

---

## 1. PRTS 权威抓取清单（30 页 + 1 条 404 记录）

> 注：`https://prts.wiki/w/%E6%9A%97%E9%98%B1`（`暗阱`）请求返回 **HTTP 404**，PRTS 无独立页面；`<暗阱>` 机制分别完整记载于 `<战壕>`（形态 1）与 `<翻板>` 页面中。

| # | Slug | PRTS 页面标题 | URL | Revision | 抓取时间 (UTC) | SHA256 | Bytes |
|---:|---|---|---|---:|---|---|---:|
| 1 | `event` | SideStory「时间啊，向前！」 | https://prts.wiki/w/%E6%97%B6%E9%97%B4%E5%95%8A%EF%BC%8C%E5%90%91%E5%89%8D%EF%BC%81 | 450528 | 2026-12-08T13:50:02.983824+00:00 | `4a9d87fc6f8b12c9a805d9b4eff920408ec007eab42bd8c2f917e66f75985f77` | 690663 |
| 2 | `tile_trench` | 战壕 | https://prts.wiki/w/%E6%88%98%E5%A3%95 | 450817 | 2026-12-08T13:53:04.417332+00:00 | `561751181a9006dc2d2f777d4f8376e845f10dc50e672dfbdc9879ca41bbc354` | 110058 |
| 3 | `trap_flap` | 翻板 | https://prts.wiki/w/%E7%BF%BB%E6%9D%BF | 448413 | 2026-12-08T13:51:45.435155+00:00 | `117de35958963a60ef08ea7ba98d7d82b63b7b06e0a1c0d4d2ee57007dce6890` | 76317 |
| 4 | `trap_grenade` | 自爆榴弹 | https://prts.wiki/w/%E8%87%AA%E7%88%86%E6%A6%B4%E5%BC%B9 | 447964 | 2026-12-08T13:51:47.506409+00:00 | `41c7baedce83303cb0dcc70f84eef1409d4e89feff60eba12d734545bd022996` | 75945 |
| 5 | `enemy_10253_dsjxb` | “蚯蚓” | https://prts.wiki/w/%E2%80%9C%E8%9A%AF%E8%9A%93%E2%80%9D | 451281 | 2026-12-08T13:51:49.311530+00:00 | `ca807a25c68d7cc70b03389465edac3f3932ffbf67d74694270a21e34f0c8541` | 189203 |
| 6 | `enemy_10253_dsjxb_2` | “巨蚯蚓” | https://prts.wiki/w/%E2%80%9C%E5%B7%A8%E8%9A%AF%E8%9A%93%E2%80%9D | 451280 | 2026-12-08T13:51:51.149733+00:00 | `cf99357e5a7dee51fc4aedf04c48d874680eeb6e3ae9741773e5fd500ce9a5b5` | 188902 |
| 7 | `enemy_10254_dsjarc` | “蚊子” | https://prts.wiki/w/%E2%80%9C%E8%9A%8A%E5%AD%90%E2%80%9D | 448439 | 2026-12-08T13:51:53.050062+00:00 | `33461bdbdc483205bdffaada153c5f0363b80a2d67da029804e83fd603cb516e` | 191874 |
| 8 | `enemy_10254_dsjarc_2` | “复翅蚊子” | https://prts.wiki/w/%E2%80%9C%E5%A4%8D%E7%BF%85%E8%9A%8A%E5%AD%90%E2%80%9D | 448440 | 2026-12-08T13:51:55.583474+00:00 | `645f3fd068439fdcb9e91e140d34d7a48c743897d2263edd8a15d498ab62ad09` | 192326 |
| 9 | `enemy_10255_dsjmgc` | “苍蝇” | https://prts.wiki/w/%E2%80%9C%E8%8B%8D%E8%9D%87%E2%80%9D | 448414 | 2026-12-08T13:51:57.932561+00:00 | `cd988bff77edd6784647b0ac8db4692cf75e9c56321a666ad5ff1ea0a7e5f9e3` | 185091 |
| 10 | `enemy_10255_dsjmgc_2` | “多眼苍蝇” | https://prts.wiki/w/%E2%80%9C%E5%A4%9A%E7%9C%BC%E8%8B%8D%E8%9D%87%E2%80%9D | 448415 | 2026-12-08T13:51:59.777152+00:00 | `9cfb13b62f409934cb6bb8b2ba0f118e2e8a553522c06be75b838cf2dceadba4` | 186226 |
| 11 | `enemy_10256_dsjsld` | “甲虫” | https://prts.wiki/w/%E2%80%9C%E7%94%B2%E8%99%AB%E2%80%9D | 448404 | 2026-12-08T13:52:02.141961+00:00 | `6906fdc57aa3a03bdd0e5e1d05ec070881dc262524ff1fc112112da63be389a8` | 184627 |
| 12 | `enemy_10256_dsjsld_2` | “坚壳甲虫” | https://prts.wiki/w/%E2%80%9C%E5%9D%9A%E5%A3%B3%E7%94%B2%E8%99%AB%E2%80%9D | 448405 | 2026-12-08T13:52:03.945848+00:00 | `e93f3077d65d2bba589bf761b01f1b518b35d37b6205ca280bd327359975ec4c` | 185609 |
| 13 | `enemy_10257_dsjtsz` | 卸石苦力 | https://prts.wiki/w/%E5%8D%B8%E7%9F%B3%E8%8B%A6%E5%8A%9B | 448495 | 2026-12-08T13:52:05.826969+00:00 | `b3ea2319038a669823f6e94dace997b677f57a219ae6c31f4a549f40909741ae` | 188143 |
| 14 | `enemy_10257_dsjtsz_2` | 卸石囚犯 | https://prts.wiki/w/%E5%8D%B8%E7%9F%B3%E5%9B%9A%E7%8A%AF | 448444 | 2026-12-08T13:52:07.636561+00:00 | `adbc19c89f8462db863601c4e71a3aad3f3731a17bd37e4ce3b4f9eb12607a5f` | 188677 |
| 15 | `enemy_10258_dsjccs` | “胡蜂” | https://prts.wiki/w/%E2%80%9C%E8%83%A1%E8%9C%82%E2%80%9D | 448616 | 2026-12-08T13:52:10.027601+00:00 | `6a7e7be0b86efd434cd2fa3478a9d642b298de945422967db14e4c2578ab0d30` | 195261 |
| 16 | `enemy_10258_dsjccs_2` | “失巢胡蜂” | https://prts.wiki/w/%E2%80%9C%E5%A4%B1%E5%B7%A2%E8%83%A1%E8%9C%82%E2%80%9D | 448615 | 2026-12-08T13:52:12.600528+00:00 | `d0cc04c08f9d980deb8c6c281126958fb9b49964f72facb79bcff7c4a337076f` | 195804 |
| 17 | `enemy_10259_dsjpgg` | “监控” | https://prts.wiki/w/%E2%80%9C%E7%9B%91%E6%8E%A7%E2%80%9D | 450811 | 2026-12-08T13:52:14.526585+00:00 | `c8483cf14ae607e2ca1cbb43ae2265bb83c2d872186352aec3c9f495027aba28` | 192495 |
| 18 | `enemy_10259_dsjpgg_2` | “有爪监控” | https://prts.wiki/w/%E2%80%9C%E6%9C%89%E7%88%AA%E7%9B%91%E6%8E%A7%E2%80%9D | 450812 | 2026-12-08T13:52:16.463305+00:00 | `3accdb920fc74cdda41cc5d0e0c23fa97a85213a7b5952d4d7c7f5116d2f975e` | 195134 |
| 19 | `enemy_10260_dsjzds` | “地钻” | https://prts.wiki/w/%E2%80%9C%E5%9C%B0%E9%92%BB%E2%80%9D | 451024 | 2026-12-08T13:52:18.426889+00:00 | `b9e2aebbb965c4c83e1e45b1a7b37e7917476eceb6590232cf625fc1e6119006` | 200658 |
| 20 | `enemy_10260_dsjzds_2` | “装甲地钻” | https://prts.wiki/w/%E2%80%9C%E8%A3%85%E7%94%B2%E5%9C%B0%E9%92%BB%E2%80%9D | 451025 | 2026-12-08T13:52:20.241103+00:00 | `1a4d49f1799b54c3a06e463f8680e88ff120f292dc623b6ae700a0118619cd09` | 202121 |
| 21 | `enemy_10261_dsjcmd` | “蜘蛛” | https://prts.wiki/w/%E2%80%9C%E8%9C%98%E8%9B%9B%E2%80%9D | 455670 | 2026-12-08T13:52:22.181900+00:00 | `eae42cab6ce54f2f7c4586d2b30390827747f3f1c42754bed116ee0f43539a23` | 190602 |
| 22 | `enemy_10261_dsjcmd_2` | “烈毒蜘蛛” | https://prts.wiki/w/%E2%80%9C%E7%83%88%E6%AF%92%E8%9C%98%E8%9B%9B%E2%80%9D | 451257 | 2026-12-08T13:52:24.512264+00:00 | `edb6ee6fe5abd688fda5331c70d3d7d3e4426455cb7b578708d00622aa04963f` | 191611 |
| 23 | `enemy_10262_dsjred` | “惘核”(OB19) | https://prts.wiki/w/%E2%80%9C%E6%83%98%E6%A0%B8%E2%80%9D(OB19) | 451403 | 2026-12-08T13:52:26.375227+00:00 | `a3692827b732c4a79e462ddfabe5facc87dd940b265e30976e51d2b05487e4df` | 187810 |
| 24 | `enemy_10263_dsjblk` | “殆因” | https://prts.wiki/w/%E2%80%9C%E6%AE%86%E5%9B%A0%E2%80%9D | 451404 | 2026-12-08T13:52:28.922203+00:00 | `ad840d9a1d43b4d3a5ccd24719b3c5154f3f0f604051db235a8be705f51e8a2d` | 186819 |
| 25 | `enemy_1602_blksnk` | 不死的黑蛇 | https://prts.wiki/w/%E4%B8%8D%E6%AD%BB%E7%9A%84%E9%BB%91%E8%9B%87 | 450958 | 2026-12-08T13:52:30.766675+00:00 | `df28a9d6a83c2f86831c3973c5416f08ea0324e2e99d2b212b43f7eb12c6b575` | 247554 |
| 26 | `enemy_1602_blksnk2` | 不死的黑蛇(第二形态) | https://prts.wiki/w/%E4%B8%8D%E6%AD%BB%E7%9A%84%E9%BB%91%E8%9B%87(%E7%AC%AC%E4%BA%8C%E5%BD%A2%E6%80%81) | 451168 | 2026-12-08T13:52:32.561360+00:00 | `01aaa08626daa563e75b6a42e01350165e2fe0ba3b8d5b83a98e6d0751140be2` | 246915 |
| 27 | `enemy_1603_hlystp` | 最后的圣愚 | https://prts.wiki/w/%E6%9C%80%E5%90%8E%E7%9A%84%E5%9C%A3%E6%84%9A | 450965 | 2026-12-08T13:52:34.397584+00:00 | `8a385bf315db890a6544c52ea2e66a81c09d16846c447c4fd4d30fe0e21269bf` | 209062 |
| 28 | `enemy_1603_hlystp2` | 最后的圣愚(第二形态) | https://prts.wiki/w/%E6%9C%80%E5%90%8E%E7%9A%84%E5%9C%A3%E6%84%9A(%E7%AC%AC%E4%BA%8C%E5%BD%A2%E6%80%81) | 451072 | 2026-12-08T13:52:36.244206+00:00 | `60a4204e5d7c1a2695133eb67cac6033c856866a93106aeeb6ceb5c1605c97cf` | 256706 |
| 29 | `enemy_1112_emppnt_2` | 帝国炮火中枢先兆者 | https://prts.wiki/w/%E5%B8%9D%E5%9B%BD%E7%82%AE%E7%81%AB%E4%B8%AD%E6%9E%A2%E5%85%88%E5%85%86%E8%80%85 | 444667 | 2026-12-08T13:52:38.225047+00:00 | `f8d88f4aa870e39c59bf0294d524bba4f7c526ff34dc10cf2ac3273c5243657c` | 193173 |
| 30 | `enemy_3001_upeopl` | 乌萨斯平民 | https://prts.wiki/w/%E4%B9%8C%E8%90%A8%E6%96%AF%E5%B9%B3%E6%B0%91 | 436745 | 2026-12-08T13:52:40.126453+00:00 | `60603194047bd3142a74b7c44beaf45eebd4e06b92e25cc828cccadc25f2b02e` | 183768 |

---

## 2. 活动与关卡全览（35 战斗档位 + 4 剧情关）

`stage_table.json` 共收录 39 个 `act55side_*` 条目：
- **纯剧情关（4 个）**：`TL-ST-1`（`act55side_st01`，复生的奇迹）、`TL-ST-2`（`act55side_st02`，激越的灵魂）、`TL-ST-3`（`act55side_st03`，孱弱的团结）、`TL-ST-4`（`act55side_st04`，年轻的未来），均 `isStoryOnly=true, levelId=null, apCost=0`。
- **战斗关（23 个关卡文件，对应 35 个战斗档位）**：`TL-TR-1`（1）、`TL-1..10`（10）、`TL-EX-1..8` 普通/突袭（16）、`TL-S-1..4` 普通/突袭（8）。所有战斗关卡 `costIncreaseTime=1`，`moveMultiplier=0.5`；所有战斗关卡 `stage_table` 自身不写 `runes`，环境与突袭词条全部写在关卡 JSON 顶层 `runes` 数组中。

### 2.1 全战斗关卡档位参数表

> 简写：`lim`=部署上限，`lp`=初始目标生命，`cost`=初始/上限费用，`trench`=战壕格数，`inf`=活性源石格数，`kg`=国度点位数；`env_trench` 即 `env_system_new(key=env_048_act55side_trench, tile.stun=5, tile.taunt_level=-1, attack_speed=100)`；`env_boss(...)` 即 `env_system_new(key=env_050_act55side_boss, ...)`。

| 代号 | 难度 | 关卡名 | `stageId` | AP | 推荐等级 | `lim` | `lp` | `cost` | `trench`/`inf`/`kg` | 预置装置 `tokenInsts` | 手牌 `tokenCards` | Runes（含突袭/全局） | 登场 `enemyDbRefs` |
|---|---|---|---|---:|---|---:|---:|---|---|---|---|---|---|
| TL-TR-1 | NORMAL | 战争的艺术 | `act55side_tr01` | 0 | `-` | 8 | 3 | 10/99 | 16/0/0 | `dsjhye`×12 | `dsjtzd`×3(隐), `dsjhye`×3(隐) | `ALL`: `env_trench` | `dsjxb` |
| TL-1 | NORMAL | 庸俗的实践 | `act55side_01` | 9 | LV.20 | 8 | 3 | 10/99 | 12/0/0 | `dsjhye`×10 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjarc` |
| TL-2 | NORMAL | 孑遗的道路 | `act55side_02` | 9 | LV.35 | 8 | 3 | 5/99 | 17/0/0 | `dsjhye`×13 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjarc`, `dsjsld` |
| TL-3 | NORMAL | 苦难的历程 | `act55side_03` | 9 | E1 LV.1 | 8 | 3 | 15/99 | 0/0/0 | 无 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjarc`, `dsjsld`, `dsjred`, `dsjblk` |
| TL-4 | NORMAL | 刻板的争论 | `act55side_04` | 12 | E1 LV.20 | 8 | 3 | 15/99 | 13/0/0 | `dsjsye`×9 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjmgc`, `dsjarc` |
| TL-5 | NORMAL | 轰鸣的沉默 | `act55side_05` | 12 | E1 LV.30 | 8 | 3 | 10/99 | 16/0/0 | `dsjhye`×11 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjarc`, `dsjtsz`, `dsjcmd_2` |
| TL-6 | NORMAL | 元音的长度 | `act55side_06` | 12 | E1 LV.50 | 8 | 3 | 15/99 | 12/0/0 | `dsjsye`×5 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjsld`, `dsjccs`, `dsjtsz` |
| TL-7 | NORMAL | 滚烫的双眸 | `act55side_07` | 21 | E1 LV.60 | 8 | 3 | 15/99 | 19/0/0 | `dsjhye`×11 | `dsjtzd`×5 | `ALL`: `env_trench` | `dsjxb`, `dsjccs`, `dsjpgg` |
| TL-8 | NORMAL | 潮湿的火焰 | `act55side_08` | 21 | E2 LV.10 | 8 | 3 | 10/99 | 19/0/0 | `dsjhye`×17 | `dsjhye`×3, `dsjtzd`×5 | `ALL`: `env_trench` | `dsjxb`, `dsjtsz`, `dsjcmd`, `dsjarc` |
| TL-9 | NORMAL | 自由的黄昏 | `act55side_09` | 21 | E2 LV.10 | 8 | 3 | 10/99 | 16/0/0 | `dsjsye`×9 | `dsjtzd`×3 | `ALL`: `env_trench` | `dsjxb`, `dsjarc`, `dsjzds`, `dsjtsz` |
| TL-10 | NORMAL | 活着的重量 | `act55side_10` | 10 | E2 LV.10 | 9 | 3 | 10/99 | 29/0/9 | `dsjsye`×8, `dsjfye`×9 | `dsjtzd`×3 | `ALL`: `env_trench`; `env_boss(fireball_col_ranges='1-9|36-48', camera='act55side_camera_move_plugin')` | `dsjxb`, `dsjred`, `dsjblk`, `blksnk`, `blksnk2`, `hlystp`, `hlystp2`, `upeopl`, `dsjcmd` |
| TL-EX-1 | NORMAL / FOUR_STAR | 致我的陛下…… | `act55side_ex01` / `#f#` | 10 | E1 LV.50 / `-` | 8 | 3 | 15/99 | 21/0/0 | `dsjsye`×21 | `dsjtzd`×8 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `token_cnt_add(dsjtzd, -5)` | `dsjxb_2`, `dsjcmd_2`, `dsjarc_2` |
| TL-EX-2 | NORMAL / FOUR_STAR | 致拉·尼·苏沃林 | `act55side_ex02` / `#f#` | 10 | E1 LV.60 / `-` | 8 | 3 | 18/99 | 18/0/0 | `dsjsye`×11 | `dsjtzd`×3 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2, xb_2|sld_2|pgg_2)`, `mul(1.5,1.2,1.2, tsz_2)` | `dsjxb_2`, `dsjsld_2`, `dsjtsz_2`, `dsjpgg_2` |
| TL-EX-3 | NORMAL / FOUR_STAR | 致马特维 | `act55side_ex03` / `#f#` | 15 | E2 LV.1 / `-` | 8 | 3 | 10/99 | 30/0/0 | `dsjhye`×30 | `dsjtzd`×3, `dsjhye`×3 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `char_cost_mul(dsjtzd, 2)` | `dsjxb_2`, `dsjarc_2`, `dsjmgc_2`, `dsjcmd_2` |
| TL-EX-4 | NORMAL / FOUR_STAR | 致谢尔戈·卡拉泽 | `act55side_ex04` / `#f#` | 15 | E2 LV.1 / `-` | 8 | 3 | 15/99 | 15/0/0 | `dsjsye`×12 | `dsjtzd`×6 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `token_cnt_add(dsjtzd, -4)` | `dsjpgg_2`, `dsjzds_2`, `dsjxb_2`, `dsjsld_2` |
| TL-EX-5 | NORMAL / FOUR_STAR | 致雷尔金 | `act55side_ex05` / `#f#` | 15 | E2 LV.10 / `-` | 8 | 3 | 10/99 | 22/0/0 | `dsjsye`×15 | `dsjsye`×5, `dsjtzd`×3 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(raid)` | `dsjccs_2`, `dsjxb_2` |
| TL-EX-6 | NORMAL / FOUR_STAR | 致雷德先生 | `act55side_ex06` / `#f#` | 15 | E2 LV.20 / `-` | 8 | 3 | 15/99 | 18/1/0 | `dsjhye`×6 | `dsjhye`×10, `dsjtzd`×3 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(atk=1.2,def=2,hp=2.5)` | `dsjxb_2`, `dsjarc_2`, `dsjmgc_2`, `dsjtsz_2` |
| TL-EX-7 | NORMAL / FOUR_STAR | 致瓦伊凡小姑娘 | `act55side_ex07` / `#f#` | 20 | E2 LV.35 / `-` | 8 | 3 | 5/99 | 30/0/0 | `dsjsye`×22 | `dsjtzd`×5 | `ALL`: `env_trench`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(raid)` | `dsjxb_2`, `dsjmgc_2`, `dsjtsz_2`, `dsjzds_2`, `dsjsld_2` |
| TL-EX-8 | NORMAL / FOUR_STAR | 致…… | `act55side_ex08` / `#f#` | 20 | E2 LV.60 / `-` | 8 | 3 | 10/99 | 23/0/6 | `dsjfye`×17 | `dsjtzd`×3 | `ALL`: `env_trench`, `env_boss(fireball='0-11')`; `NORM`: `enable(normal),disable(hard)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `enable(hard),disable(normal)` | `dsjxb_2`, `dsjarc_2`, `dsjpgg_2`, `dsjred`, `dsjblk`, `blksnk2@1`, `hlystp2@1`, `dsjzds_2`, `dsjsld_2`, `blksnk2_1@1`, `hlystp2_1@1` |
| TL-S-1 | NORMAL / FOUR_STAR | 雪辙 | `act55side_s01` / `#f#` | 15 | `-` | 8 | 3 | 15/99 | 29/0/0 | `dsjhye`×16 | `dsjtzd`×4 | `ALL`: `env_trench`, `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(atk=1.2,def=1.2,hp=1.2,ms=1.25,aspd=1.25)` | `dsjxb_2`, `dsjarc_2`, `dsjtsz_2`, `dsjpgg_2`, `dsjred`, `emppnt_2` |
| TL-S-2 | NORMAL / FOUR_STAR | 霜解 | `act55side_s02` / `#f#` | 15 | `-` | 8 | 3 | 5/99 | 16/0/0 | `dsjsye`×14 | `dsjtzd`×5 | `ALL`: `env_trench`, `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `forbid('(2,2)\|(2,3)\|(3,2)\|(1,2)')` | `dsjxb_2`, `dsjtsz_2`, `dsjzds_2`, `dsjarc_2` |
| TL-S-3 | NORMAL / FOUR_STAR | 日暖 | `act55side_s03` / `#f#` | 20 | `-` | 8 | 3 | 10/99 | 25/0/0 | `dsjsye`×13 | `dsjtzd`×3 | `ALL`: `env_trench`, `env_boss(fireball='1-13')`, `mul(1.1,1.2,1.2)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `hidden_enable(shark)` | `dsjccs_2`, `dsjcmd_2`, `dsjtsz_2`, `dsjxb_2`, `blksnk@1`, `dsjarc_2`, `dsjmgc_2`, `dsjzds_2` |
| TL-S-4 | NORMAL / FOUR_STAR | 汛潮 | `act55side_s04` / `#f#` | 20 | `-` | 8 | 3 | 20/99 | 14/0/6 | `dsjfye`×11 | `dsjfye`×3, `dsjtzd`×3 | `ALL`: `env_trench`, `env_boss(fireball='0-11')`, `mul(1.1,1.2,1.2)`; `NORM`: `enable(normal)`; `4★`: `lp=1`, `mul(1.2,1.2,1.2)`, `enable(fstar)` | `dsjxb_2`, `dsjtsz_2`, `dsjred`, `dsjblk`, `blksnk2@1`, `hlystp2@1`, `dsjzds_2`, `dsjsld_2` |

### 2.2 全 46 条 `hiddenGroup` 动作清单

| 关卡 | `hiddenGroup` | Wave/Frag/Actions | Key（`count`, `preDelay`） | 说明 |
|---|---|---|---|---|
| `TL-EX-5` | `raid` (4★) | `w0 f0 a4..14`（11 条） | `trap_355_dsjsye#1,#2,#3,#8,#9,#10,#12,#13,#15,#17,#18`（各 1, `0s`） | 突袭额外预置 11 个翻板（S） |
| `TL-EX-7` | `raid` (4★) | `w0 f0 a0..8`（9 条） | `trap_355_dsjsye#21..#29`（各 1, `0s`） | 突袭额外预置 9 个翻板（S） |
| `TL-EX-8` | `normal` (普通) | `w0 f0 a5..7`（3 条） | `a5`: `blksnk2`(1,`92s`); `a6`: `hlystp2`(1,`92s`); `a7`: `hlystp2`(1,`95s`) | 普通双圣愚+单黑蛇 |
| `TL-EX-8` | `hard` (4★) | `w0 f0 a8..11`（4 条） | `a8`: `blksnk2_1`(1,`92s`); `a9`: `blksnk2`(1,`92s`); `a10`: `hlystp2_1`(1,`92s`); `a11`: `hlystp2`(1,`95s`) | 突袭双强化首领+双普通二形态 |
| `TL-S-3` | `shark` (4★) | `w0 f2 a2..3`, `w0 f4 a4..5`（4 条） | `enemy_10260_dsjzds_2`（f2 各 2, f4 各 3, `preDelay=3s`） | 突袭额外刷新 10 只装甲地钻 |
| `TL-S-4` | `normal` (普通) | `w0 f0 a12,14,16,18,20,22`（6 条） | `enemy_10257_dsjtsz_2`（各 1, `0s`） | 普通难度卸石囚犯波次 |
| `TL-S-4` | `fstar` (4★) | `w0 f0 a0..2`, `a13,15,17,19,21,23`（9 条） | `a0..2`: `trap_347_dsjfye#fstar1..3`（各 1, `0s`）; `a13..23`: `dsjtsz_2`（各 1, `0s`） | 突袭额外 3 个翻板（F）及对应路径卸石囚犯 |

### 2.3 `TL-EX-6` 活性源石地块 (`tile_infection`)

- 位置：`(row=2, col=7)`（1 格），`heightType="LOWLAND"`, `buildableType="MELEE"`, `passableMask="ALL"`。
- 黑板参数：`damage=180`（持续真实伤害/秒），`atk=0.5`（+50% 攻击力），`attack_speed=50`（+50 攻速），`duration=300`。

---

## 3. 核心地形、环境与装置机制

### 3.1 战壕 (`tile_trench`) 与 `env_048_act55side_trench`

- **gamedata 基础配置**：`tileKey="tile_trench"`，名称「战壕」，描述「可以部署远程干员，部署后不容易受到伤害」，`isFunctional=true`，`buildableType="RANGED"`，`passableMask="ALL"`。
- **PRTS 双形态机制**：默认地块高度 `-0.4`，存在两种形态（0 = `<战壕>`，1 = `<暗阱>`）：
  - **战壕形态（mode 0，未覆写翻板）**：
    1. 寻路代价提高，在无「可更改高度」装置时视作可 `<阻挡路线>`（部分敌方单位可无视此代价）。
    2. **我方单位**（可对空）进入 0.2s 后永久获得：
       - `tile.taunt_level = -1`（嘲讽等级 -1）。
       - 若所在战壕位于「从侵入点连通到保护目标点的战壕线」上（包含整条连通线上的所有战壕格），获得 `attack_speed = +100`。
    3. **敌方单位**（可对空）进入 0.2s 后：
       - 获得 `tile.stun = 5`（5 秒晕眩，可抵抗；离开战壕进入 `<暗阱>` 或非战壕格后可再次触发）。
       - 单位高度强制覆写为 `-0.4`；离开进入 `<暗阱>` 或非战壕格后强制覆写为 `0`。
  - **暗阱形态（mode 1，存在 `<翻板>`）**：
    - 敌方单位进入时高度强制覆写为 `0`；不再触发战壕高寻路代价与坠落晕眩；可重叠部署远程干员（触发压塌）。

### 3.2 翻板 (`trap_342_dsjhye` / `trap_347_dsjfye` / `trap_355_dsjsye`)

- **gamedata `character_table.json` 基础属性**（三者数值与词条完全一致）：
  - `name="翻板"`，`description="可以部署在<战壕>上形成<暗阱>"`，`profession="TRAP"`, `subProfessionId="notchar2"`，`rangeId="0-1"`（仅自身所在格 `(0,0)`）。
  - `maxHp=100, atk=0, def=0, magicResistance=0, cost=3, respawnTime=5, maxDeployCount=1, blockCnt=0, tauntLevel=0, massLevel=0, attackSpeed=100, baseAttackTime=0`。
  - 天赋：`blackboard=[stun: 3.0]`。
- **PRTS 实测机制与三变体分工**：
  - 实体类型：装置；阵营：我方；阻挡半径：`0.5000`；重写地块：是；占用部署数：0；部署条件：部署于远程位（战壕形态的 `<战壕>`）；撤退策略：不可手动撤退。
  - **重叠部署击倒**：部署翻板后战壕转为暗阱形态且仍允许重叠部署远程干员。重叠部署干员后，**1 秒后**（通常对应部署动画结束）翻板自动被击倒，对重叠干员施加 **3 秒晕眩**（例外：不会对【破梏重生】技能中、“部署战术锚点后”状态下的**凯尔希·思衡托**施加晕眩），所在格恢复 `<战壕>` 形态。
  - **三变体差异**：PRTS 分别记为翻板（H）`trap_342_dsjhye`、翻板（F）`trap_347_dsjfye`、翻板（S）`trap_355_dsjsye`。
    - **可被“甲虫”【拆除】（1.5s 强制击倒）及“监控”失悬（0.1s 摧毁）破坏的仅有翻板（F）与翻板（S）**；翻板（H）不被二者压塌。
    - 玩家手牌中提供的翻板：`TL-8` / `TL-EX-3` / `TL-EX-6` / `TL-TR-1` 为 `dsjhye`（H）；`TL-EX-5` 为 `dsjsye`（S）；`TL-S-4` 为 `dsjfye`（F）。
    - 卸石苦力/囚犯技能 `ThrowSoil` 默认配置为 `dsjhye`（`TL-5/8/10` 等），并在 `TL-6, TL-9, TL-EX-2, TL-EX-7, TL-S-2, TL-S-3` 覆盖为 `dsjsye`，在 `TL-S-4` 覆盖为 `dsjfye`。

### 3.3 自爆榴弹 (`trap_341_dsjtzd`) 与战时新闻委员会降费

- **gamedata `character_table.json`**：
  - `name="自爆榴弹"`，`description="爆炸后摧毁周围所有<翻板>并晕眩周围所有单位"`，`rangeId="x-4"`（以自身为中心的 3×3 九宫格）。
  - `maxHp=100, atk=0, def=0, magicResistance=0, cost=20, respawnTime=20, maxDeployCount=1, blockCnt=0, tauntLevel=0, massLevel=0, attackSpeed=100, baseAttackTime=0`。
  - 天赋：`blackboard=[stun: 5.0]`。
- **PRTS 实测机制**：实体类型：默认；阵营：我方；阻挡半径：`0.7071`；重写地块：否；占用部署数：0；部署条件：可部署于 `<暗阱>`（近战/远程位）；不可手动撤退。部署后 **倒计时 3 秒** 引爆，摧毁 `x-4` 范围内所有翻板，并使范围内**所有敌我单位晕眩 5 秒**（无伤害）。
- **战时新闻委员会影响等级降费表**（`activity_table.json` `battleItemLevelDataList` 核对 PRTS 表格）：

| 影响等级 | 合计销量阈值 (`score`) | 自爆榴弹部署费用 |
|---:|---:|---:|
| 0 | 0 | 20 |
| 1 | 2500 | 18 |
| 2 | 5000 | 17 |
| 3 | 10000 | 15 |
| 4 | 15000 | 13 |
| 5 | 20000 | 10 |

> 注意：`TL-EX-3` 突袭 `char_cost_mul(char='trap_341_dsjtzd', scale=2)` 会将当前部署费用翻倍；`TL-EX-1`（-5）与 `TL-EX-4`（-4）突袭使用 `global_token_cnt_add` 减少携行数量。

### 3.4 双首领环境 `env_050_act55side_boss`（火球边界与国度点位）

- **`fireball_col_ranges`（`【郁结的发抒】`火球撞击边界列区间）**：
  - `level_act55side_10`（50×8，col 0..49，row 0..7）：`1-9|36-48`（P1 左半区非禁用列 `1..9`，P2 右半区非禁用列 `36..48`；另含 `camera_plugin_name=act55side_camera_move_plugin`、`ui_plugin_name=common_camera_move_ui_plugin`，由圣愚 P1 被击倒触发全员强制退场、清国度、移屏至右半区并清空待部署再部署 CD）。
  - `level_act55side_ex08`（12×8，col 0..11，row 0..7）：`0-11`。
  - `level_act55side_sub-1-3`（15×9，col 0..14，row 0..8）：`1-13`。
  - `level_act55side_sub-1-4`（12×9，col 0..11，row 0..8）：`0-11`。
- **`dsjkingdom1` / `dsjkingdom2` 国度生成目标点位**（gamedata 地图原始坐标 `[row, col]` 与 PRTS 上下翻转坐标 `(x=col, y=h-1-row)` 完全对应，按 `value` 升序、同 `value` 按地块扫描序依次循环选取无国度的目标格）：

| 关卡 | 地图尺寸 `w×h` | Key | `[row, col]` (`tileKey`, `val`) | PRTS 显示序列 `(x, y)` |
|---|---|---|---|---|
| `TL-10` (P1) | `50×8` (`y=7-row`) | `dsjkingdom1` | `[1,7]`(`tile_road`, `v=1`), `[3,7]`(`tile_road`, `v=2`), `[5,7]`(`tile_road`, `v=3`) | `(7,6), (7,4), (7,2)` |
| `TL-10` (P2) | `50×8` (`y=7-row`) | `dsjkingdom2` | `[6,41]`(`tile_floor`, `v=1`), `[6,43]`(`tile_floor`, `v=1`), `[2,37]`(`tile_road`, `v=2`), `[2,47]`(`tile_road`, `v=2`), `[4,39]`(`tile_road`, `v=3`), `[4,45]`(`tile_road`, `v=3`) | `(41,1), (43,1), (37,5), (47,5), (39,3), (45,3)` |
| `TL-EX-8` | `12×8` (`y=7-row`) | `dsjkingdom2` | `[4,2]`(`tile_road`, `v=1`), `[6,2]`(`tile_road`, `v=1`), `[4,6]`(`tile_road`, `v=2`), `[6,6]`(`tile_road`, `v=2`), `[1,5]`(`tile_road`, `v=3`), `[1,7]`(`tile_road`, `v=3`) | `(2,1), (2,3), (6,1), (6,3), (5,6), (7,6)` |
| `TL-S-4` | `12×9` (`y=8-row`) | `dsjkingdom2` | `[1,8]`(`tile_road`, `v=1`), `[3,8]`(`tile_road`, `v=1`), `[5,8]`(`tile_road`, `v=1`), `[1,3]`(`tile_road`, `v=2`), `[3,3]`(`tile_road`, `v=2`), `[5,3]`(**`tile_trench`**, `v=2`) | `(8,3), (8,5), (8,7), (3,3), (3,5), (3,7)` |

> **工程细节**：`TL-S-4` 的 `[5,3]` 为 `tile_trench`，实现时国度判定与战壕互不覆盖；此外两个独立【国度】属于不同来源标识（`dsjkingdom1` vs `dsjkingdom2`），其中位于最后的圣愚生成【国度】内的**除自身外所有单位攻击速度 -70**，被圣愚击倒时全部清除。

---

## 4. 全部敌人与双首领规格

### 4.1 常规与精英敌人（10 组 × 2 变体 + 召唤物 2 个 + 客串 2 个）

> 数值均以 `enemy_database.json` 原始字段为准；若无特殊说明，`attackSpeed=100, hpRecoveryPerSec=0, spRecoveryPerSec=0, lifePointReduce=1, notCountInTotal=false`。

| ID | 名称 | 定位 / 攻击 / 行动 / 射程 | HP | ATK | DEF | RES | 移速 | 攻间 | 重量 | 免疫 (`True` 项) | 天赋黑板 & 技能 / PRTS 解析机制 |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|
| `enemy_10253_dsjxb` | “蚯蚓” | 普通 / 近战物理 / 地面 / `-1` | 5000 | 500 | 200 | 0 | 0.9 | 3.2 | 1 | 无 | 仅阻挡攻击；可被蜘蛛施加【驱使】：无视战壕寻路代价并追踪半径 3.5（碰撞判定）内直线最近我方单位（无视嘲讽）。 |
| `enemy_10253_dsjxb_2` | “巨蚯蚓” | 普通 / 近战物理 / 地面 / `-1` | 6800 | 600 | 300 | 0 | 0.9 | 3.2 | 1 | 无 | 同上。 |
| `enemy_10254_dsjarc` | “蚊子” | 普通 / 远程物理 / 地面 / `5` | 8000 | 500 | 50 | 0 | 0.7 | 5.0 | 1 | 无 | PRTS：每 0.2s 检测是否位于特殊地形模式 0（战壕形态），若在战壕内无法攻击战壕外，反之亦然；被阻挡时使用不同阻挡攻击动画。 |
| `enemy_10254_dsjarc_2` | “复翅蚊子” | 普通 / 远程物理 / 地面 / `5` | 10000 | 700 | 100 | 10 | 0.7 | 5.0 | 1 | 无 | 同上。 |
| `enemy_10255_dsjmgc` | “苍蝇” | 普通 / 远程法术 / 地面 / `2` | 8000 | 370 | 150 | 60 | 0.7 | 3.5 | 2 | `silence` | `talentBB`: `Passive.damage_scale=0.5`（攻击位于战壕上目标伤害降至 50%）。技能 `MultiAttack`（攻击回复 0/2，PRTS）：`max_target=3`（下次攻击同时攻击 3 目标）。 |
| `enemy_10255_dsjmgc_2` | “多眼苍蝇” | 普通 / 远程法术 / 地面 / `2` | 10000 | 500 | 250 | 70 | 0.7 | 3.5 | 2 | `silence` | 同上。 |
| `enemy_10256_dsjsld` | “甲虫” | 普通 / 近战法术 / 地面 / `-1` | 10000 | 500 | 1200 | 30 | 0.7 | 5.0 | 5 | `levitate` | `talentBB`: `Passive.interval=1.5`。PRTS：每次进入地块清空已施加【拆除】Buff；若为战壕格，对其上翻板（F）/（S）施加【拆除】，1.5s 后尝试强制击倒一次。 |
| `enemy_10256_dsjsld_2` | “坚壳甲虫” | 普通 / 近战法术 / 地面 / `-1` | 18000 | 600 | 1500 | 35 | 0.7 | 5.0 | 5 | `levitate` | 同上。 |
| `enemy_10257_dsjtsz` | 卸石苦力 | 普通 / 近战物理 / 地面 / `-1` | 12000 | 750 | 500 | 20 | 0.7 | 3.5 | 3 | `silence, levitate` | 技能 `ThrowSoil` (`init=3, cd=10`, **7 关覆盖 `cd=999`**): `atk_scale=2, stun=5, loop_duration=3, range_radius=2, token_key="trap_342_dsjhye"`。PRTS：半径 2.0 内有战壕形态战壕时投掷，造成 200% 物理伤害与 5s 晕眩，若目标格无单位则部署翻板并切换为无石模式。 |
| `enemy_10257_dsjtsz_2` | 卸石囚犯 | 普通 / 近战物理 / 地面 / `-1` | 16000 | 1000 | 550 | 20 | 0.7 | 3.5 | 3 | `silence, levitate` | 同上。 |
| `enemy_10258_dsjccs` | “胡蜂” | 普通 / 近战物理 / 地面 / `-1` | 20000 | 1000 | 500 | 20 | 1.0 | 3.0 | 3 | `silence, sleep, disarmedCombat, feared, attract` | `talentBB`: `CollideChar.atk_scale_collide=3, CollideChar.move_speed=1.2, CheckStun.atk=-0.5`。技能 `rush`(`init=0, cd=999`)、`rushEndNormal`(`init=0, cd=1`)。PRTS：移动前方同行/列有我方单位时冲锋（移速 120%，无视战壕寻路），0.5 半径碰撞到我方（无视迷彩，不可对空）造成 300% 无途径物理伤害后结束；首次受晕眩获得【禁用冲锋】，攻击力降至 50%。 |
| `enemy_10258_dsjccs_2` | “失巢胡蜂” | 普通 / 近战物理 / 地面 / `-1` | 30000 | 1500 | 500 | 20 | 1.0 | 3.0 | 3 | `silence, sleep, disarmedCombat, feared, attract` | 同上。 |
| `enemy_10259_dsjpgg` | “监控” | 普通 / 远程法术* / 地面→悬浮→地面 / `1.5` | 25000 | 800 | 50 | 50 | 0.7 | 3.2 | 5 | `silence, sleep, frozen, levitate` | `talentBB`: `PassiveCheckHp.hp_ratio=0.5, GroundPassive.base_attack_time=3.5`。PRTS：初始【近地悬浮】（飞行单位、地面寻路、无视战壕代价、远程途径**法术**伤害）；HP 首次 `<50%` 切换步行形态（仅阻挡攻击，失去无视战壕代价，攻间 `+3.5` 即 6.7s），0.1s 后摧毁所在格翻板（F）/（S）。 |
| `enemy_10259_dsjpgg_2` | “有爪监控” | 普通 / 远程法术* / 地面→悬浮→地面 / `1.5` | 30000 | 1000 | 100 | 50 | 0.7 | 3.2 | 5 | `silence, sleep, frozen, levitate, groundBound` | 同上（注意 DB 额外具有 `groundBoundImmune=true`）。 |
| `enemy_10260_dsjzds` | “地钻” | 精英 / 近战物理 / 地面 / `-1` | 25000 | 1000 | 800 | 30 | 0.9 | 2.0 | 3 | `levitate` | 技能 `In`(`init=0, cd=5`)、`Out`(`init=0, cd=0`)。PRTS：免疫战壕晕眩且无视战壕寻路代价；初始钻地状态（不攻击、隐匿、不可阻挡），每 0.05s 检查位于无翻板战壕时强制【出地】；处于非战壕或有翻板战壕时尝试【入地】。 |
| `enemy_10260_dsjzds_2` | “装甲地钻” | 精英 / 近战物理 / 地面 / `-1` | 35000 | 1500 | 1000 | 30 | 0.9 | 2.0 | 3 | `levitate` | 同上。 |
| `enemy_10261_dsjcmd` | “蜘蛛” | 精英 / 远程物理 / 地面 / `1.5` | 25000 | 700 | 500 | 30 | 0.7 | 2.5 | 3 | 无 | 技能 `Summon`(`init=5, cd=999`): `loop_duration=2.1, buff_duration=30, enemy_key="enemy_10253_dsjxb", cnt=2, move_speed=2, attack_speed=100`。PRTS：未被阻挡时触发，1s 后在周围 `(±0.5, ±0.5)` 以自身路径召唤 2 只“蚯蚓”，技能期间每 0.2s 对全场所有蚯蚓/巨蚯蚓施加 30s【驱使】（攻速 +100，移速 ×200%）。 |
| `enemy_10261_dsjcmd_2` | “烈毒蜘蛛” | 精英 / 远程物理 / 地面 / `1.5` | 30000 | 900 | 550 | 35 | 0.7 | 2.5 | 3 | 无 | 同上，召唤 `enemy_key="enemy_10253_dsjxb_2"`, `cnt=2`（**`TL-5` 覆盖 `cnt=0, enemy_key="enemy_10253_dsjxb"`**）。 |
| `enemy_10262_dsjred` | “惘核” | 普通 / 不攻击(`NONE`) / 飞行 / `3` | 1 | 500 | 50 | 20 | 0.5 | 1.0 | 1 | 无 | 静态刚体，强制缴械；在场时使双方首领获得 70% 物理/法术减伤（伤害降至 30%）。 |
| `enemy_10263_dsjblk` | “殆因” | 普通 / 不攻击(`NONE`) / 飞行 / `3` | 1 | 500 | 50 | 20 | 0.5 | 1.0 | 1 | 无 | 同上。 |
| `enemy_1112_emppnt_2` | 帝国炮火中枢先兆者 | 精英(无人机) / 远程物理 / 飞行 / `2` | 16000 | 1200 | 800 | 50 | 0.5 | 5.0 | 4 | 无（仅定义基础属性） | 仅 `TL-S-1` 登场（4 只）。普攻锁定目标位置 3s 后对半径 1.2 内我方造成 100% 物理伤害（缓存攻击力，无视迷彩），同嘲讽优先平民/塔露拉/矿工游击队。 |
| `enemy_3001_upeopl` | 乌萨斯平民 | 普通(中立) / 不攻击(`NONE`) / 地面 / `0` | 3500 (`TL-10` 覆写 `5000`) | 0 | 50 | 0 | 0.65 | 0.0 | 1 | 沉睡免疫（PRTS 判定） | `lifePointReduce=0, notCountInTotal=false`（实际由 `dead.value=-1` 实现：撤回不扣生命，死亡扣 1 生命；不计入歼灭数；不可被阻挡）。`TL-10` 共 17 人（W0 左区 7 + W2 右区 10）。 |

### 4.2 双首领（24 项 DB 条目中的 4 个形态 + 2 个 `useDb:false` 内联强化形态）

> 注：`enemy_database.json` 中 `enemy_1602_blksnk2` 与 `enemy_1603_hlystp2` 的 `skills` 为空 `[]`，其技能全部由关卡 `overwrittenData` 下发；全部首领基础重量 `massLevel=10`，`lifePointReduce=3`，全免疫项中除 `disarmedCombatImmune=false`、`teleportImmune=false`、`groundBoundImmune=false` 外，其余 8 项（`stun, silence, sleep, frozen, levitate, feared, palsy, attract`）均为 `true`（`useDb:false` 内联条目未显式定义 `teleportImmune`，`disarmedCombat`/`groundBound` 为 `false`）。

| ID & 级别/来源 | 名称 | 攻击 / 射程 / 攻间 | HP | ATK | DEF | RES | 移速 | 技能清单 & 关键机制（DB / 覆写 + PRTS） |
|---|---|---|---:|---:|---:|---:|---:|---|
| `enemy_1602_blksnk` `lv=0` (DB, `TL-10` P1) | 不死的黑蛇 | 远程物理 / `1` / `3.0` | 50000 | 1000 | 1000 | 70 | 0.6 | `IgniteHand`(`init=15, cd=35`, `atk_scale=1.2, hp_ratio=0.5, edge_damage=1000`); `Skill2Hp0`(`init=0, cd=3`)。PRTS：【怨怒的煽动】半径 1.5 造成 180% 物理伤害并赋予待部署区全员【郁结的发抒】；干员部署时流失 50% 最大生命（真实、不致命）、清周围国度与待部署区【郁结】、1s 延迟后向左右发射 2 格/s 火球（碰撞半径 0.2，撞首个我方造伤，P1 无边界爆伤）；【死意的直叩】即将致命时触发获得不死（注：PRTS 说明中含 P1 对战壕/国度外致命攻击表述，见第 6 节）。场上有殆因/惘核时受物/法伤降至 30%。 |
| `enemy_1602_blksnk` `lv=1` (`TL-S-3` 覆写) | 不死的黑蛇 | 远程物理 / `1` / `3.0` | DB `100000` → **`TL-S-3` `120000`** | DB `1500` → **`1800`** | DB `1500` → **`1800`** | 70 | 0.6 | `TL-S-3` 覆写 `IgniteHand`(`init=15, cd=30`, `atk_scale=1.2, hp_ratio=0.5, edge_damage=1000`), `Skill2Hp0`(`init=0, cd=3`)。火球撞入 `fireball_col_ranges='1-13'` 边界时对全场造成 `edge_damage=1000` 预计算法伤。 |
| `enemy_1602_blksnk2` `lv=0` (`TL-10` P2) | 不死的黑蛇(第二形态) | 远程物理 / `1` / `3.0` | 50000 | 1300 | 1000 | 70 | 0.6 | `TL-10` 覆写：`Skill2OnlyHp50`(`0,3`), `blkhlySharedSkill`(`init=15, cd=30`, `atk_scale=1.2, hp_ratio=0.5, edge_damage=750, cnt=5`), `Skill3`(`init=0, cd=1`, `range_radius=2.5, atk=1`)。技能每次额外召唤 5 个“殆因”；HP `<50%` 强击倒非战壕且非国度内我方干员；圣愚二形态死亡后狂暴（ATK+100%，技能半径扩至 2.5，每 0.5s 补挂【郁结】且部署不再清他人状态，火球 180% ATK、撞边 1500）。 |
| `enemy_1602_blksnk2` `lv=1` (`TL-EX-8` / `TL-S-4`) | 不死的黑蛇(第二形态) | 远程物理 / `1` / `3.0` | DB `90000` (`TL-S-4` **`100000`**) | 1600 | 1500 | 70 | 0.6 | `TL-EX-8`: `Skill2OnlyHp50`, `blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, edge_damage=2000, cnt=5)`, `Skill3`。<br>`TL-S-4`: **`Skill2Hp75`, `Skill2Hp50`, `Skill2Hp25`**（三次 HP 阈值！）, `blkhlySharedSkill(init=10, cd=20, atk_scale=1.2, edge_damage=2000, cnt=5)`, `Skill3`。 |
| `enemy_1602_blksnk2_1` `lv=1` (`useDb:false`, `TL-EX-8` 突袭) | “不死的黑蛇” | 远程物理 / **`1.1`** / `3.0` | **150000** | **1600** | **1500** | 70 | 0.6 | `spData: INCREASE_WITH_TIME(1/s)`；`Skill2OnlyHp50`, `blkhlySharedSkill(init=15, cd=20, atk_scale=1.5, hp_ratio=0.5, edge_damage=3000, cnt=8)`, `Skill3(range_radius=2.5, atk=1)`。叠加 `TL-EX-8` 4★ 乘区 `(1.2, 1.2, 1.2)`。 |
| `enemy_1603_hlystp` `lv=0` (DB, `TL-10` P1) | 最后的圣愚 | 远程法术 / `12` / `5.0` | 50000 | 700 | 1000 | 70 | 0.6 | `Skill2Hp0`(`0,3`), `SummonKingdom`(`init=15, cd=30, atk_scale=1.2, range_radius=1.5, cnt=1, zone_cnt=1`)。PRTS：1.5 半径 120% 法伤并按 `dsjkingdom1` 选 1 格生成【国度】（其中除自身外单位攻速 -70）；首次受致命伤触发【丧亡的赐告】强击倒【国度】内我方干员；P1 被击倒后强击倒全场我方、清国度、延迟移屏至 P2 并清空待部署干员再部署 CD。 |
| `enemy_1603_hlystp2` `lv=0` (`TL-10` P2) | 最后的圣愚(第二形态) | 远程法术 / `12` / `5.0` | 50000 | 700 | 1000 | 70 | 0.6 | `TL-10` 覆写：`Skill2OnlyHp50`, `blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2)`, `Skill3(range_radius=2.5, zone_cnt=6, atk=1)`。召唤 5 个“惘核”并在 2 个 `dsjkingdom2` 点位生成【国度】；HP `<50%` 强击倒国度内我方；黑蛇二形态死后狂暴（ATK+100%，【愚妄的布施】立即在 6 个目标格生成国度）；离场清除自身全部国度。 |
| `enemy_1603_hlystp2` `lv=1` (`TL-EX-8` / `TL-S-4`) | 最后的圣愚(第二形态) | 远程法术 / `12` / `5.0` | DB `90000` (`TL-S-4` **`100000`**) | 900 | 1500 | 70 | 0.6 | `TL-EX-8`: `Skill2OnlyHp50`, `blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2)`, `Skill3`。<br>`TL-S-4`: **`Skill2Hp75`, `Skill2Hp50`, `Skill2Hp25`**, `blkhlySharedSkill(init=10, cd=20, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2)`, `Skill3`。 |
| `enemy_1603_hlystp2_1` `lv=1` (`useDb:false`, `TL-EX-8` 突袭) | “最后的圣愚” | 远程法术 / `12` / `5.0` | **150000** | **1000** | **1500** | 70 | 0.6 | `spData: INCREASE_WITH_TIME(1/s)`；`Skill2OnlyHp50`, `blkhlySharedSkill(init=15, cd=20, atk_scale=1.5, range_radius=1.5, cnt=8, zone_cnt=2)`, `Skill3(range_radius=2.5, zone_cnt=6, atk=1)`。叠加 `TL-EX-8` 4★ 乘区 `(1.2, 1.2, 1.2)`。 |

---

## 5. 全部 18 处关卡 `overwrittenData` 与 `useDb:false` 清单

| # | 关卡 JSON | 敌人 ID `@lvl` | `useDb` | 具体覆写 / 内联字段 |
|---:|---|---|---:|---|
| 1 | `level_act55side_05` | `enemy_10261_dsjcmd_2@0` | `true` | `skills[0]=Summon(init=3, cd=999, enemy_key="enemy_10253_dsjxb", cnt=0, loop_duration=2.1, buff_duration=30, move_speed=2, attack_speed=100)`（**不召唤蚯蚓，仅驱动buff**） |
| 2 | `level_act55side_06` | `enemy_10257_dsjtsz@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, atk_scale=2, stun=5, loop_duration=3, range_radius=2, token_key="trap_355_dsjsye")` |
| 3 | `level_act55side_09` | `enemy_10257_dsjtsz@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_355_dsjsye")` |
| 4 | `level_act55side_10` | `enemy_1602_blksnk2@0` | `true` | `skills=[Skill2OnlyHp50(0,3), blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, hp_ratio=0.5, edge_damage=750, cnt=5), Skill3(0,1, range_radius=2.5, atk=1)]` |
| 5 | `level_act55side_10` | `enemy_1603_hlystp2@0` | `true` | `skills=[Skill2OnlyHp50(0,3), blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2), Skill3(0,1, range_radius=2.5, zone_cnt=6, atk=1)]` |
| 6 | `level_act55side_10` | `enemy_3001_upeopl@0` | `true` | `attrs.maxHp=5000` |
| 7 | `level_act55side_ex02` | `enemy_10257_dsjtsz_2@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_355_dsjsye")` |
| 8 | `level_act55side_ex07` | `enemy_10257_dsjtsz_2@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_355_dsjsye")` |
| 9 | `level_act55side_ex08` | `enemy_1602_blksnk2@1` | `true` | `skills=[Skill2OnlyHp50(0,3), blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, hp_ratio=0.5, edge_damage=2000, cnt=5), Skill3(0,1, range_radius=2.5, atk=1)]` |
| 10 | `level_act55side_ex08` | `enemy_1603_hlystp2@1` | `true` | `skills=[Skill2OnlyHp50(0,3), blkhlySharedSkill(init=15, cd=30, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2), Skill3(0,1, range_radius=2.5, zone_cnt=6, atk=1)]` |
| 11 | `level_act55side_ex08` | `enemy_1602_blksnk2_1@1` | `false` | 内联完整定义：`maxHp=150000, atk=1600, def=1500, magicResistance=70, moveSpeed=0.6, baseAttackTime=3, massLevel=10, rangeRadius=1.1, lifePointReduce=3`, `spData={INCREASE_WITH_TIME, inc=1}`, `blkhlySharedSkill(init=15, cd=20, atk_scale=1.5, hp_ratio=0.5, edge_damage=3000, cnt=8)` 等 |
| 12 | `level_act55side_ex08` | `enemy_1603_hlystp2_1@1` | `false` | 内联完整定义：`maxHp=150000, atk=1000, def=1500, magicResistance=70, moveSpeed=0.6, baseAttackTime=5, massLevel=10, rangeRadius=12, lifePointReduce=3`, `spData={INCREASE_WITH_TIME, inc=1}`, `blkhlySharedSkill(init=15, cd=20, atk_scale=1.5, range_radius=1.5, cnt=8, zone_cnt=2)` 等 |
| 13 | `level_act55side_sub-1-2` | `enemy_10257_dsjtsz_2@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_355_dsjsye")` |
| 14 | `level_act55side_sub-1-3` | `enemy_10257_dsjtsz_2@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_355_dsjsye")` |
| 15 | `level_act55side_sub-1-3` | `enemy_1602_blksnk@1` | `true` | `attrs={maxHp:120000, atk:1800, def:1800}`, `skills=[IgniteHand(init=15, cd=30, atk_scale=1.2, hp_ratio=0.5, edge_damage=1000), Skill2Hp0(0,3)]` |
| 16 | `level_act55side_sub-1-4` | `enemy_10257_dsjtsz_2@0` | `true` | `skills[0]=ThrowSoil(init=3, cd=999, ..., token_key="trap_347_dsjfye")` |
| 17 | `level_act55side_sub-1-4` | `enemy_1602_blksnk2@1` | `true` | `attrs={maxHp:100000}`, `skills=[Skill2Hp75(0,3), Skill2Hp50(0,3), Skill2Hp25(0,3), blkhlySharedSkill(init=10, cd=20, atk_scale=1.2, hp_ratio=0.5, edge_damage=2000, cnt=5), Skill3(0,1, range_radius=2.5, atk=1)]` |
| 18 | `level_act55side_sub-1-4` | `enemy_1603_hlystp2@1` | `true` | `attrs={maxHp:100000}`, `skills=[Skill2Hp75(0,3), Skill2Hp50(0,3), Skill2Hp25(0,3), blkhlySharedSkill(init=10, cd=20, atk_scale=1.2, range_radius=1.5, cnt=5, zone_cnt=2), Skill3(0,1, range_radius=2.5, zone_cnt=6, atk=1)]` |

---

## 6. PRTS 与本地 gamedata 差异对照表（分来源如实记录）

| 主题 | PRTS 页面记载 | 本地 `gamedata` 记载 | 核对结论 / 处理建议 |
|---|---|---|---|
| `dsjtsz` / `dsjtsz_2` `ThrowSoil` CD 与翻板类型 | 仅显示 `init=3, cd=10` (`3 10/`), 文案统一写“部署一个翻板” | DB 为 `cd=10, token_key=trap_342_dsjhye`；但 `TL-6/9/EX-2/EX-7/S-2/S-3` 覆写为 `cd=999, token_key=trap_355_dsjsye`，`TL-S-4` 覆写为 `cd=999, token_key=trap_347_dsjfye` | 模拟器必须严格按关卡 `overwrittenData` 加载 `cd` 与 `token_key`（否则在 `S-4`/`EX-2` 等关变成每 10s 无限抛土且翻板类型错误） |
| `dsjcmd_2` `TL-5` 召唤数 | 仅展示 `cnt=2` (`init=5, cd=999`) | `TL-5` 覆写 `init=3, cnt=0, enemy_key=enemy_10253_dsjxb` | 按关卡 `overwrittenData` 执行，`TL-5` 烈毒蜘蛛不召唤蚯蚓 |
| `hlystp2` 技能 CD（`讹谬的播撒`） | `lv=0` 写 `15 30/`，`lv=1` 写 `10 20/` | DB 无 `skills`；`TL-10`(`lv=0`) 与 `TL-EX-8` 普通(`lv=1`) 均为 `15 / 30`，仅 `TL-S-4`(`lv=1`) 为 `10 / 20`，`TL-EX-8` 突袭(`_1`) 为 `15 / 20` | 不可对 `lv=1` 硬编码 `10/20`，必须读取各关 `overwrittenData` |
| `blksnk2` & `hlystp2` `TL-S-4` 阈值技 | 摘要与技能均写“生命值首次低于 50%”触发 1 次 | `TL-S-4` 覆写为 `Skill2Hp75`, `Skill2Hp50`, `Skill2Hp25`（3 个独立阈值技，各触发 1 次） | 模拟器需完整支持 `Skill2Hp75` / `Skill2Hp50` / `Skill2Hp25` / `Skill2OnlyHp50` / `Skill2Hp0` 五种触发器 |
| `blksnk` & `blksnk2` 技能伤害倍率 `180%` vs `atk_scale=1.2` | `怨怒的煽动` AoE 伤害均标 `180%`；`blksnk` 火球标 `180%`、`blksnk2` 火球标 `120%`（狂暴 `180%`） | `IgniteHand` 与 `blkhlySharedSkill` 黑板中仅给出 `atk_scale=1.2`（`blksnk2_1` 为 `1.5`），未单独给出 `1.8` 键 | 黑板 `atk_scale`（1.2 / 1.5）用于火球伤害或基础倍率，而 PRTS 测得 AoE 与狂暴火球为 `180%`（以及 `TL-EX-8` 突袭 `blksnk2_1` 的 `atk_scale=1.5`）；需待进场实装验证预制件内固定系数 |
| `blksnk` P1 `Skill2Hp0` 文案差异 | 词条总览写“对场上所有处于战壕与国度外的单位造成致命攻击”，技能明细写“获得不死” | DB 仅有 `Skill2Hp0(init=0, cd=3)`，无击杀黑板 | 实装需结合 P1 退场/不死动画验证是否仅转阶段不秒杀，或仅 P2 `Skill2OnlyHp50` 斩杀场外干员 |
| `dsjpgg` / `dsjpgg_2` 攻击方式与抗性 | 顶部标签 `攻击性: 远程 物理`（PRTS 备注说明为标签占位，正文标“远程途径的法术伤害”）；异常抗性仅列 `沉默 · 沉睡` | `applyWay=RANGED`；DB 除 `silence, sleep` 外还含 `frozenImmune=true, levitateImmune=true`，且 `dsjpgg_2` 含 **`groundBoundImmune=true`** | 伤害类型取法术；免疫字段必须全部从 `enemy_database.json` 读取 |
| `dsjccs` / `dsjccs_2` 异常抗性 | 异常抗性栏仅列 `沉默 · 沉睡` | DB 实为 `silence, sleep, disarmedCombat, feared, attract` 五项全 `true` | 以 `enemy_database.json` 为准 |
| `blksnk2_1` & `hlystp2_1` | PRTS 未单列这两个突袭强化条目（归入 `TL-EX-8`） | 仅存在于 `level_act55side_ex08.json` 内联 `useDb:false`（150000 HP，`_1` 专属 `atk_scale=1.5, edge_damage=3000, cnt=8, cd=20`） | 解析器加载关卡时必须优先支持 `useDb:false` 完整构建敌方模板 |

---

## 7. `rios-sim/mech` Go 实现约束与工程边界摘要

结合 `rios-sim/mech/mech.go` 与 `act56side.go` 的机制框架契约：
1. **机制注册契约**：所有 `act55side` 机制必须通过包级 `init()` 调用 `RegisterFactory(ID("act55side.<mech>"), ...)` 注册，由关卡 `Spec.Mechanisms`（或 `env_system_new` 映射）驱动实例化；未知机制名应直接拒绝，**禁止在主循环硬编码关卡 ID 特判**。
2. **建议拆分模块**：
   - `act55side.trench`（对应 `env_048_act55side_trench` + `tile_trench` + `trap_342/347/355` + `trap_341`）：
     - 维护战壕格的 `mode ∈ {0: 战壕, 1: 暗阱}`、每帧更新/校验「侵入点 → 保护目标」战壕连通集（连通集内我方 `attack_speed +100`）、单位进出 `0.2s` 延迟状态（我方永久 `tauntLevel -1`；敌方 `5s` 晕眩可抵抗且仅在离开战壕/进入暗阱后重置可再触发标记）。
     - 实现翻板重叠部署 1s 击倒 + 3s 晕眩、`甲虫` 1.5s【拆除】与`监控` <50% HP 0.1s 仅作用于 `(F)/(S)` 不作用于 `(H)`、以及 `自爆榴弹` `x-4` 3s 引爆清翻板 + 5s 敌我晕眩 + 影响等级基础费用表。
   - `act55side.boss`（对应 `env_050_act55side_boss`）：
     - 管理 `fireball_col_ranges` 边界碰撞（火球 1s 延迟 + 2 格/s + 半径 0.2 碰首个我方或撞入非区间外边界触发全屏 `edge_damage`）、待部署区【郁结的发抒】状态（部署扣 50% 最大生命真实非致命伤害并清自身周边国度）、`dsjkingdom1`/`dsjkingdom2` 有序选点与攻速 `-70` 地面领域、以及黑蛇/圣愚互死狂暴与 `TL-10` P1→P2 切屏清空再部署 CD。
3. **关键数据加载防踩坑**：
   - 必须完整合并 `overwrittenData`（不仅覆盖 `attributes`，还需覆盖 `skills` 列表、黑板字段与 `useDb:false` 全量模板）。
   - `TL-10` 平民 `enemy_3001_upeopl` 的 `dead.value=-1`、`notCountInTotal` 与 `maxHp=5000` 覆盖需纳入终局生命与击杀统计边界。
   - 寻路层需区分“普通地面敌人受战壕高寻路代价阻挡”与“驱使蚯蚓 / 冲锋胡蜂 / 悬浮监控 / 地钻无视战壕代价”。

---

## 8. 实装闭环与临时文件清理记录

- **Section 6 歧义闭环（2026-12-09）**：
  - `blksnk` P1 `Skill2Hp0`（`【死意的直叩】`）：依据 PRTS 完整文本，确认为首次致命伤锁血（不死 + 无敌 + 自束缚），`1.0s` 后强制所有未处于 `<战壕>` 内的我方干员与自身撤退并清除等待中的 `【郁结的发抒】`。
  - `blksnk` / `blksnk2` `IgniteHand`（`【郁结的发抒】` / `blkhlySharedSkill`）：AoE（常规半径 `1.5`、狂暴 `2.5`）固定 `180%` 物理；火球为法术，P1 `blksnk` 为 `180%`（无镜头插件时边缘伤 `1000`），P2 `blksnk2`/`blksnk2_1` 为 `atk_scale`（`1.2`/`1.5`），狂暴后升级为 `max(1.8, atk_scale)` 且边缘伤 `max(1500, edge_damage)`。
- **PRTS 临时审计目录清理（2026-12-09）**：
  - 全量验证与 `v0.4.1-act55side` 发布验收通过后，已确认归属并删除 `D:\home\DSH\ak-tactic-worklog\act55side-page-audit-20261208`（共 332 项），`Test-Path` 复核返回 `False`。
