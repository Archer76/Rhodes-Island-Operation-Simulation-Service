# R.I.O.S. · 罗德岛作战演算服务
**Rhodes Island Operation Simulation Service**

给定战场地图与干员名册，演算出部署位置、技能开启时机与胜负判定，**再导出成 MAA 认得的作业 JSON**。
除了解算，它还能复核一份现成打法、搜索一套能三星的阵容、把漏怪归因到具体哪一只哪一秒。

编号得自游戏内的 PRTS 系统：Primitive Rhodes Island Terminal Service。它曾为一次搜救自行演算，
留下 167 份过程记录与 3,711 个执行节点，而其中仅有两个结果能导向成功。本服务做的是同一件事
——把那类「可能导向胜利的计算」做成可复现的程序。区别只在演算对象：一次是博士的搜救，一次是你自己的作战。

> 约定：本仓库里 **PRTS** 一律指游戏内的终端系统；取数用的资料站一律写作 **prts.wiki**。
> 两者同名不同物，按写法分辨即可。

数据有两条来源，分得很清楚：**文字资料查 prts.wiki 资料站，机器要算的数值查 gamedata**。

---

## 已建模的干员与关卡

**先说清楚一件事：干员与关卡都不是「逐个建模」的。** 引擎是通用的 30fps 逐帧推演，
名册里谁上场都能算；真正要一项一项建起来的，是下面这两张表。

### 干员

| 层 | 覆盖面 | 判据（**已取证到哪**） |
| --- | --- | --- |
| **面板层** | **全部 460 位可部署干员**（`character_table.json` 的 `char_` 段 458 ＋ 补丁 2） | 等级插值 ＋ 信赖 ＋ 潜能 ＋ 模组 → `base`／`trust_bonus`／`potential_bonus`／`module_bonus`／`total` 五份 ＋ 攻速三字段，与参照实现**逐字段一致**。**两栏不同口径，跨栏不可比**：真实练度 **679 次折算**＝fixtures 20 位深扫 **468** ＋ 账号名册 **211** 位；合成练度 **1324 次折算**＝`akdb` 的 `char_` 段**全量 460 位** |
| **干员规格层** | **全部 460 位** | 每人 33 个键（含条件键的存在性）逐位一致：64 / 64 人次 |
| **天赋机制层** | **按机制建，不按干员** | 已建模的机制见下，逐位干员与机制的三态核定见 [`docs/operator-status-ledger.md`](docs/operator-status-ledger.md) |
| **技能效果层** | **15 键通用表 + 单干员专属模块** | 17 位三星干员通用技能与多名为专属干员已接通；未识别或未消费键由 `mechanism_placeholders` 具名拒判，详见 [`docs/operator-status-ledger.md`](docs/operator-status-ledger.md) 与 [`docs/go-selfsufficiency.md`](docs/go-selfsufficiency.md) |

⚠ **看清「实现覆盖面」与「判据取证面」是两件事**：实现是通用的、不按名册枚举，
**460 位都在里**；判据现在也盖到了**全部 460 位**，但是**两栏、两类口径**：

- **真实练度 679 次折算**＝fixtures 20 位深扫 **468** ＋ 账号名册 **211** 位。这一栏吃
  **真实练度三元组**（精英／等级／潜能），证明的是「**真名册上算得对**」。
- **合成练度 1324 次折算**＝`akdb` 的 `char_` 段**全量 460 位**，每位取**自己能到的**
  E0／E1／E2 的**上限等级**（现算）、信赖 100、潜能 6、模组取该干员自己的。
  这一栏证明的是「**每一位的数据都被真跑过**」。

两栏是**不同口径，跨栏不可比**，所以分开写、不加成一个数：合成练度**不是**
「真名册上算得对」的证据；反过来，只跑前两栏那 231 位就宣布 460 位全覆盖，
也是不成立的（**取证范围不许窄于结论范围**）。
这是**判据的取证面**，不是实现的覆盖面。

**完整名单不入库**（它是 `akdb` 的 `char_` 段，随每次建库而变）——要就现算：建库后查 `operator` 表，见 [`docs/database.md`](docs/database.md)。

**被实战打法验证过的干员**（出现在 26 份已验收打法里的 17 位）：

> 凯尔希·思衡托 ・ 可露希尔 ・ 圣聆初雪 ・ 怒潮凛冬 ・ 拉普兰德 ・ 提丰 ・ 新约能天使 ・ 星熊 ・ 机械师 ・ 泥岩 ・ 焰狐龙梓兰 ・ 电弧 ・ 结城理 ・ 翎羽 ・ 能天使 ・ 银灰 ・ 阿米娅

### 关卡

**引擎是关卡无关的**：`data/gamedata` 取得到的关卡都能直接跑（关卡索引 4715 条，含突袭档）。
逐关建起来的只有**活动机制**。

| 类 | 已验收的清单 |
| --- | --- |
| **主线 · 第 0～10 章** | **108 关全部**（`main_00-01` … `main_10-15`，不含 `#f#` 突袭档）：**同一把尺子下一次跑完** —— `108 / 108 关逐字段一致`、`593 只敌人逐字段一致`；逐章读数、口径总表与未核清单见 [`docs/archive/mainline-chapter-audit.md`](docs/archive/mainline-chapter-audit.md) |
| **活动 · 怀黍离**（`act31side`） | **19 关全部**：`01`～`09`、`ex01`～`ex08`、`tr01`、`tr02`（另含 `ex08` 突袭档 `#f#`） |
| 回归基线 | `1-7`、`SR-6`、`SR-EX-8` 三条（见「快速开始」） |

主线那 108 关的读法是：Go 与参照实现**逐字段一致**（地图／路线／出怪／敌人），
并且它们已经落在**关卡静态、格表、寻路、部分规格、机制规格、单一入口**六套判据的取证范围里。

### 已建模的机制

权威清单就是 `ping` 的应答：

```bash
echo '{"cmd":"ping"}' | rios-sim.exe
# → {"...","spec_done":true,"mechanisms":["chain","huai_shu_li.farmland","snow.field"]}
```

| 代号 | 是什么 |
| --- | --- |
| `chain` | 天桩召唤链（天桩-甲／乙／天标，含 `diver` 与落点爆炸） |
| `huai_shu_li.farmland` | 怀黍离的田地与泵站：病害值、层数护盾、装置接入 |
| `snow.field` | 积雪：铺场、扩散、减速与满层冻结 |

另有两类**未实现即具名拒跑**的线（见 `unsupported`）：`devices`（装置通道，目前只装泵站与天桩）
与 `snow_talent`。碰到它们的关卡**不会被静默跑出一个错结果**，而是明确拒跑并给出理由。

## 下载

不想装 Go 的话，用 [Releases](https://github.com/Archer76/Rhodes-Island-Operation-Simulation-Service/releases)
里的预编译引擎（Windows amd64）：

```powershell
$env:RIOS_SIM_BIN = "D:\path\to\rios-sim.exe"     # cmd: set RIOS_SIM_BIN=D:\path\to\rios-sim.exe
```

Python 侧仍是本仓库的 `ak_tactic/`。**Release 里只有代码与二进制，不含任何游戏数据**
——关卡、敌人与干员数值要自己按 [`docs/data-sources.md`](docs/data-sources.md) 取，
或在本机跑 `python tools/rebuild_data.py` 一条命令重建。

## 这个仓库里有什么

**只放「拿它做事的人用得到的东西」。** 这句不是修辞，它是一条会执行的判据：凡是只有在这一台机器上、
只有配上当时那一版引擎与夹具才有意义的文件，一律不进仓库——排障用的一次性探针、逐轮的审计仪器、
在建过程中的工作台账，都属于这一类。它们留在开发机上，且**随时可能与本仓库不同步**。

因此这里**没有**：验证流水线、基准测试框架、逐关闸门台账、进度报告。
下面每一节都只描述**克隆下来就成立**的东西。

| 目录 | 是什么 |
| --- | --- |
| `ak_tactic/` | Python 侧全部产品代码（CLI、取数、属性、正文编译、解算、搜索、**旧终端界面**、两个本地库）。界面已迁到 Go（见 `rios-sim/cmd/rios-tui`），Python 那套保留作对照 |
| `rios-sim/` | Go 侧模拟器内核（默认引擎）＋ `cmd/rios-tui`（**界面本体**，bubbletea） |
| `tools/` | 面向使用者的脚本：自检套件、三条回归基线、名册与账号、生成物 |
| `fixtures/` | **判据集**：可执行作业与回归基线（按 schema 认，不按文件名）。子目录 `fixtures/golden/` 是**冻结基线**——把每套判据的期望值冻进版本控制，让判据可以「Go 现读 vs 冻结基线」地跑，不再实时对拍 Python（迁移进度见 [`docs/golden-baseline.md`](docs/golden-baseline.md)） |
| `docs/` | 实测报告与口径文档 |

## 它能做什么

| 节点 | 职能 |
| --- | --- |
| 情报整备 | 建立两份离线档案：干员档案（gamedata，**不联网**）与敌人档案（prts.wiki，**要联网**）；地块字典另循 theresa.wiki |
| 属性核定 | 核定一名干员的真实面板：等级插值 ＋ 信赖 ＋ 潜能 ＋ 模组；攻击速度 ＝ 天赋 ＋ 模组特性改写 ＋ 技能 |
| 作战演算 | 30fps 逐帧推演：伤害（物理／法术／真实，含 5% 保底与法抗满值免疫）、阻挡与目标选择（敌人优先攻击最后部署的干员）、伤害相性与击破倒地、全场总攻击装置 |
| 正文编译 | 将技能／天赋／模组／敌技的**中文正文**编译为可结算的公式项——只读黑板会漏算，不读正文会算错 |
| 方案求解 | 复核一份打法、搜索一套可三星的阵容、按该次作战的费用环境编成名册 |
| 记录导出 | 摆位图／时间轴／路线热度／漏怪归因报告，以及 MAA copilot 作业 |

## 终端界面

**Go 版是主界面**（`rios-sim/cmd/rios-tui`，bubbletea）。安装包装好的目录里双击 `rios-tui.exe`；
从克隆自己建也可以：

```bash
cd rios-sim
go build -o rios-tui.exe ./cmd/rios-tui
go build -o rios-sim.exe .          # 引擎：界面是**子进程**调它，两个 exe 放同目录
./rios-tui.exe                      # 没有 data/ 会具名报缺什么、怎么补
```

四步走完：**选关卡 → 指定编队 → 解算 → 导出**。不用记子命令与参数，算完直接把作业 JSON 落地。

| 屏 | 按键 |
| --- | --- |
| `[0]` 准备 | `Enter` 开始 ・ `D` 改导出目录 ・ `L` 登录 ・ `Q` 退出程序 |
| 登录 | `L` 扫码登录 ・ `S` 切换账号 ・ `U` 补全账号信息 ・ `O` 退出账号 ・ `Esc` 返回 |
| 改导出目录 | `Tab` 补全 ・ `Enter` 确定 ・ `Esc` 返回（不修改） |
| 选章／选部／选环境／选关卡 | `↑` `↓` 移动 ・ `Enter` 选定 ・ `Esc` 返回 ・ `Q` 退出 |
| 问编队 | `1`–`9` 选择 ・ `Esc` 返回 |
| 选人 | `↑` `↓` 移动 ・ `空格` 勾选 ・ `T` 助战（用／不用）・ `M` 切换模式 ・ `Enter` 进入下一步 ・ `Esc` 返回 |
| 挑助战 | `↑` `↓` 移动 ・ `Enter` 选定 ・ `Esc` 取消（不用助战） |
| 解算 | `Q` 中止（**退回上一步**，不是退出程序）・ 跑完自动进结果屏 |
| 结果 | `E` 导出 ・ `R` 重选关卡 ・ `H` 主界面 ・ `Q` 退出程序 |

`Esc` 逐层返回，一路退回到 `[0]`；**最外层按 `Esc` 什么都不做**，退出是 `Q`。
解算屏与结果屏不挂 `Esc` —— 那两屏的出口是明确的（中止退回上一步／回主界面）。
无终端判据：`rios-tui.exe -selftest`（退出码即判据，含负对照）；
启动前自检：`rios-tui.exe -preflight`。

解算时 TUI 与模拟器是独立进程，界面异步接收后端进度。本轮输入固定；耗时与转轮独立刷新，
搜索深度、已评估数、几何候选数、当前层完成／总数、保留数和最佳结果按后端实际事件刷新。
进度条表示**当前层已完成尝试比例**，不是整个搜索的完成率；尚无分母时明确显示等待。
中止会取消并回收本轮引擎，旧任务的结果、进度与心跳不能更新新解算。退出界面也会回收任务。
引擎标准输出仍只返回最终 JSON 应答，实时进度使用标准错误上的 `solve_progress` JSON 行。
界面与引擎须成对构建，旧引擎不会提供实时快照。

**机制未完成不是战斗失败。** 当前选中的技能与已解锁天赋按来源生成 `mechanism_placeholders`，
区分 `unidentified`（载荷尚未认领）与 `unimplemented`（机制已识别、战斗消费者未完成）。
占位保留干员、部署实例、技能／天赋身份、键值、原始黑板及原因；全局 `Unported` 目录不直接阻断每场。
存在实际方案占位时不运行残缺战斗、不返回胜败／星数，也不导出为已验证作战；概率攻击、额外治疗和闪避
的旧期望值路径不能冒充精确机制。预构造规格同样检查占位与已知近似字段。
搜索仅有未完成候选时返回 `status=incomplete`、`stars=-1` 和具名清单；有完整候选结果时保留该结果，
其它候选的占位仅作排除账，不阻断最终完整方案。后一轮未完成也不会抹掉前轮完整最佳方案。
这是一道来源保全与拒判防线，**不是已核清全部机制的证明**：空占位只表示当前识别范围没有发现缺口，
完整机制建模与逐机制验证仍需后续补齐。

**搜索只生成每名干员一次部署的方案。** 博士 2026-10-06 裁定跳过 O3 撤退／再部署搜索扩展，以控制解算时间；当前搜索不生成主动撤退、重复部署或延后落地时刻枚举。这里的“一次性放完”不是要求所有干员同帧落地：自动部署仍按计划顺序等待运行期费用。搜索范围限制不等于模拟器能力缺失：复核外部计划时，Go 模拟器仍支持撤退／被击倒后的再部署，并按实际在场状态、真实冷却、费用与同时部署上限执行或具名拒收，不删除已有能力。

**规格构造的固定输入按请求／解算复用。** 每次解算只装配一份敌人库，候选共用只读关卡、名册及按完整练度／技能等级索引的元数据；下一次请求重新读取固定输入，不使用跨请求的敌人／关卡全局缓存。关卡本身难度与请求有效难度保留原有口径，不修改共享关卡。
**并行三星早停采用首个消费者观察到的合格三星胜出。** 达到 `min_ops` 后锁定该方案，立即取消后续调度与在途模拟；逐帧协作取消不返回部分判决。仍排空结果通道并等待 worker、调度协程退出，后到的更优三星或较低索引结果不替换胜者。取消与截止后丢弃分别计入 `canceled`／`discarded`，不冒充模拟失败；未启动状态不计取消。低于 `min_ops` 或无三星时保持完整求值、索引归序及稳定 rank。首三星可能随并行完成顺序不同，此规则不是全层最佳或索引优先。规格构建只在前后检查取消，不能抢占构建内部；TUI 外部取消仍按子进程终止并等待回收。

每个候选的部署行只构造一次，供干员、费用排程与机制排程使用；落点、技能使用、撤退和雪等计划相关规格仍独立生成。构造输出不直接暴露缓存的面板修正／技能原始黑板；运行期继续通过 JSON 转换取得独立规格。单次 `sim` 请求仍需装配自己的敌人库，这项复用并不等于持久引擎服务。

**自动部署使用运行期真实费用。** 计划未写 `time` 的部署生成 `wait_for_cost=true`，不再用原始关卡参数预测固定落地时刻；费用、技能回费、撤退退款及击杀奖励均由同一战斗循环消费。自动请求彼此保序，显式时刻独立到点尝试，同帧可尝试请求按原计划先后；费用不足的自动请求等待，不反复计作费用拒收。在场、冷却与部署位满仍为一次具名拒收，不改成等待。技能／撤退在部署阶段之后到账，下一帧才可使用；自然回费的既有帧边界不变。战斗结束仍待部署的自动请求记录具名未执行原因。
环境初费、上限与回费周期共用 `StageEnv`；计划中唯一上阵干员的纯初费天赋开局加一次，重复部署不重复加，冲突天赋练度具名拒收。初始费用不新增夹上限规则。雪拥有者继续按对象索引及真实在场状态工作，不把自动 eligibility=0 当作已落地时刻。
预构造旧规格未带 `wait_for_cost`／`plan_order` 时仍保留按时间排序的一次请求。MAA 导出只接收纯顺序自动部署，显式部署时刻、手动技能计划与撤退时序无法保真时具名拒绝；导出形状验证不等于 MAA 实机时序验证。
MAA 模组要求先统一解析部署与名册的有效值，再按已部署干员需求加载表。部署 `module` 非空覆盖继承，显式空串取消继承，nil 才退回名册；未部署干员的模组不触发加载。非空有效 ID 缺表、未知 ID 或未映射类型均具名拒绝，不静默显示“无”或省略机器要求；表中已确认的证章空类型仍省略。人读模组名、类型、等级与机器 `requirements.module` 共用同一解析结果。Python 旧导出并不具有全部安全拒绝边界，不用其静默输出否定 Go 的拒绝；本轮不更改已退役 Python 产品导出口。

**自检与发布严格区分“实际通过”与“未行使”。** `rios-tui -selftest` 输出唯一 `RIOS_SELFTEST_REPORT=` JSON 行，固定清单逐项记录 pass/fail/skip、原因、断言明细和实际行使次数。全部现有项目必测，包括真实名册、在线扫码、源码扫描；缺少任何前置、执行出错或 skip 都不允许全绿，退出码非零。前置数据加载失败也输出完整未行使清单。固定循环夹具有最低行使次数，清单与源码调用点及 Python 发布门有一致性回归。
发布门独立复算机器报告，不再按勾号数量或人读“全绿”放行。`--no-selftest` 仍可构建，但只记录 `verification.json` 的 `unverified`，不能宣称验收通过。发布目录缺源码等必测条件时同样拒绝；不能将受控协议夹具通过当作真实账号与网络健康证明。

### 旧界面（Python，**已退役**）

```bash
python -m ak_tactic tui      # 需要 textual
```

它**不再是主界面**：迁到 Go 之后两版**用户可见行为对等**，那 14 屏的逐屏判据与
27 套「Go vs Python 逐字段对拍」是这次迁移的回归网。它保留下来作**对照与排障**用，
不再随安装包发布。迁移的施工图、逐屏状态、每一处分道扬镳的登记与未核项见
[`docs/python-to-go-migration.md`](docs/python-to-go-migration.md)；旧界面的原始方案与裁定见
[`docs/archive/tui-plan.md`](docs/archive/tui-plan.md)。

## 快速开始

**依赖三个第三方包**（清单见 [`requirements.txt`](requirements.txt)）：
`textual`（含 `rich`，只给终端界面用）、`qrcode`（只给二维码用）、`pycryptodome`（只给数美设备指纹用）。
**三个都是惰性导入**——不装 `textual` 与 `qrcode`，模拟、验证、搜索与全部自检照跑不误。

```bash
pip install -r requirements.txt        # 可选：不装就少一个终端界面与扫码登录
```

本机实测 **Python 3.14.4**；未用版本敏感语法，3.10+ 应当都能跑。

```bash
cd <仓库目录>

# 1) 建两个本地库
python -m ak_tactic db build          # 干员库，不联网，约 3.4s
python -m ak_tactic enemydb build     # 敌人库，要联网，首次约 53s（prts.wiki 限速 1.2s/请求）
#    也可以一条命令把 data/ 下该有的东西全建出来（含上面两步与 prts 备注库、范围表）：
#    python tools/rebuild_data.py --offline   # 只跑不联网的
#    python tools/rebuild_data.py             # 全量

# 2) 跑全套自检 —— 全绿才算没退化
#    套数会随规则增删而变，本文件不写死：ls tools/check_*.py 就是当前清单
#    各套的项数同样不写死，每套末行会自报当前项数
for f in tools/check_*.py; do python "$f" || echo "FAIL $f"; done

# 3) 复现三条回归基线（改战斗模型后必须逐字不变）
python -m ak_tactic verify main_01-07 \
    --team "阿米娅:5,2:Left:0@1; 德克萨斯:4,3:Right:0@5; 拉普兰德:2,3:Right:0@9"
python tools/run_sr6.py
python tools/export_srx8.py
```

**三条基线**（任何一处改动后都要重新对这三个数）：

| 关卡 | 配置 | 结果 |
| --- | --- | --- |
| 1-7 | 阿米娅(5,2)朝左 + 德克萨斯(4,3)朝右 + 拉普兰德(2,3)朝右，1/5/9s 落地 | **137.0s / 41 杀 / 0 漏**，总伤害 60,750 |
| SR-6 | `tools/run_sr6.py` 三个档位 | **196.6 / 201.4 / 196.6 s**，21 杀 0 漏剩 3 命，617,000 |
| SR-EX-8 | `tools/export_srx8.py` 四人剑气 | **219.8s / 38 杀 / 1 漏 / 剩 2 命（二星）** |

> 这三条是**回归锚点**，不是可执行作业——1-7 那条的开局三人在费用上其实都做不到
> （见 [`docs/limitations.md`](docs/limitations.md) 第 14 条），它锚的是地图／路线／伤害的一致性。

**需要联网的两处**：gamedata（关卡与敌人数值，走 `map.ark-nights.com` 与 GitHub 镜像）与
prts.wiki（干员文字资料、敌人页面）。两者的响应都落 `data/cache/`，**7 天 TTL**，重复跑不会重新请求。
干员库建库完全不联网。

### 两个引擎

战斗推演有两套实现，**默认走 Go**：

| | 位置 | 状态 |
| --- | --- | --- |
| Go | `rios-sim/`（由 `ak_tactic/simgo/` 驱动） | **默认引擎**，`Verifier(engine="go")` |
| Python | `ak_tactic/battle/` | 历史实现保留；`engine="python"` 显式切换。可作差异比较，不是 Go 机制真值标准 |

★ 这一点必须说清楚，因为它会**静默**改变语义：仓里凡是必须拿到 Python 结果的地方，都要**显式**传
`engine="python"`。裸 `Verifier()` 现在是 Go。

Python Go 客户端须传明确 exe 或设置 `RIOS_SIM_BIN`；未钉定或指定文件不存在时具名拒绝，**不静默回退到旧二进制或 Python 模拟器**。单次 timeout 覆盖获得连接锁后的写入、flush 和完整响应行等待，不含序列化与锁排队；超时／协议损坏会终止并回收连接，不能继续使用迟到响应。Go TUI 的组件发现规则另有同目录查找，不应混写成 Python 客户端的自动回退。

发布构建隔离继承的引擎、桥、数据与 Python 路径覆盖，包内引擎及桥分别离线握手并记录协议、路径和 SHA256；缺件负例不允许外部组件补位。`--no-selftest` 只生成 **unverified 测试包**，包内 smoke 不等于全部 required 自检或 MAA 实机验证。

## 作业规程

- **只搬不推**：档案存原文（关键帧、黑板），插值与加成留在核定层——两处各算一遍，迟早对不上。
- **未知量必须实测标定**：编出来的默认值未必保守，它可能正好落在好看的那一边。
- **数字不写死在文档里**：水位与项数会漂，写查询命令而不是写结果。
- **能重跑就不手写**：裁定表、待裁定清单、敌人字段总账都由脚本生成，手改会在下次再生时丢掉。
- **中文正文的引号一律用「」**：由 `tools/cjk_quote_lint.py` 在提交前拦下，非 0 退出即不许提交。

## 常用命令

```bash
python -m ak_tactic get 银灰                 # 干员数据
python -m ak_tactic stats 银灰 --elite 2 --level 90 --trust 100 --potential 6
python -m ak_tactic stage main_01-07         # 关卡：地图 / 路线 / 波次时间轴
python -m ak_tactic verify main_01-07 --team "…"   # 验证一份打法（退出码 0=三星）
python -m ak_tactic search SR-EX-8 --beam …  # 搜索一套能三星的阵容
python -m ak_tactic team SR-6                # 按角色出名册建议
python tools/export_srx8.py                  # 导出 MAA copilot 作业
python -m ak_tactic tui                      # 旧界面（已退役，见「终端界面」一节）
```

全部子命令、参数与退出码见 [`docs/cli.md`](docs/cli.md)；库表结构与查询示例见
[`docs/database.md`](docs/database.md) 与 [`docs/interfaces.md`](docs/interfaces.md)。

## 代码结构

```
ak-tactic/
├─ ak_tactic/
│  ├─ cli.py                 命令行入口（get/list/stats/…/db/enemydb/verify）
│  ├─ prts/                  prts.wiki 接入层（干员的文字资料、敌人页面）
│  │  ├─ client.py           API 客户端：限速、重试、磁盘缓存、批量 titles
│  │  ├─ wikitext.py         模板扫描 / 参数切分 / 内联标记还原
│  │  ├─ operator.py         干员页 → Operator 对象
│  │  ├─ enemy.py            敌人页 → 逐档数值 / 抗性 / 技能（含继承合并）
│  │  ├─ grid.py             攻击范围 SVG → 网格
│  │  └─ ranges.py           攻击范围代号的取数与本地索引
│  ├─ gamedata/              游戏本体数据接入层（机器要算的数值）
│  │  ├─ source.py           取数：远端 raw + 磁盘缓存 + 大文件内存释放
│  │  ├─ stage.py            关卡 JSON → 地图 / 路线 / 时间轴（坐标 = MAA 口径）
│  │  └─ enemy.py            敌人图鉴 + 属性库 → EnemyStats
│  ├─ operator/              干员属性计算
│  │  ├─ stats.py            等级插值 + 信赖 + 潜能 + 模组 → 面板数值
│  │  ├─ skill.py            技能 / 天赋 / 模组 → 战斗效果
│  │  ├─ attack_speed.py     总攻速 = 基础 100 + 天赋 + 模组特性改写（含条件性）
│  │  └─ talent.py           天赋按练度取值（潜能门槛）
│  ├─ formula.py             正文 → 公式项（解析器 + 干员规则表）
│  ├─ enemy_formula.py       正文 → 公式项（敌人规则表 + wiki 模板清洗）
│  ├─ mechanics.py           地图机制 → 公式项（活动术语表 + 关卡页锚点）
│  ├─ activity.py            活动机制完整性盘点（已实现 / 待实现 / 不需要）
│  ├─ skland.py              森空岛登录与名册拉取（凭据按 uid 分文件，可切号）
│  ├─ qrterm.py              终端二维码渲染（▄ 逐格上色，不塞 ANSI 串）
│  ├─ maa_export.py          打法 → MAA copilot JSON（模组编号 / 计时条件口径）
│  ├─ fetchplan.py           取数预估：体积现测、耗时用实测值
│  ├─ tui/                   终端界面（Textual 只在这里惰性导入）
│  │  ├─ app.py              各屏与向导推进（`Esc` 逐层返回靠自记路径）
│  │  ├─ data.py             名册 / 关卡 / 配置的取数（名册按当前账号取）
│  │  └─ theme.py            配色与步骤条
│  ├─ db/                    两个本地库（建库 + 查询，共用 store.py）
│  │  ├─ store.py            连接与公共工具（默认只读连接）
│  │  ├─ schema.py           干员库表结构（含 DB_VERSION）
│  │  ├─ build.py            干员库建库（gamedata 的 excel/ 六张表，不联网）
│  │  ├─ api.py              干员库查询
│  │  ├─ tiles.py            地块字典（theresa.wiki；本库唯一的非 gamedata 表）
│  │  ├─ enemy_schema.py     敌人库表结构（与干员库各自独立）
│  │  ├─ enemy_build.py      敌人库建库（prts.wiki，含逐档继承合并）
│  │  └─ enemy_api.py        敌人库查询
│  ├─ plan.py            ★  关卡无关的「打法」：阵容/落位/朝向/时机 + JSON
│  ├─ eta.py             ★  敌人到达时刻：速度+路线 → 几点到哪一格（解析式）
│  ├─ verify.py          ★  通用验证器：打法 → 三星判定 + 归因（engine= 在此选）
│  ├─ search.py          ★  搜索器：几何剪枝 → beam search（落位/朝向/顺序）
│  ├─ parallel.py        ★  批量并行：进程池 + 跨调用复用（搜索 / 参数扫描）
│  ├─ team.py            ★  组队建议：按角色位挑人（回费先锋 / 骗伤 / 低费位）
│  ├─ diagram.py         ★  输出：摆位图 / 路线热度图 / 时间轴表格 / 完整报告
│  ├─ simgo/             Go 引擎驱动层（规格编译 client.py + 机制/技能规格 + verifier）
│  └─ battle/                战斗模型（Python 侧；见上文「两个引擎」）
│     ├─ damage.py           物理 / 法术 / 真实 / 治疗
│     ├─ unit.py             干员与敌人在战斗中的可变态
│     ├─ range.py            攻击范围 → 实际覆盖格（朝向旋转）
│     ├─ talents.py          战斗内天赋（积雪、费用加成…）
│     ├─ p3r.py              相性（P3R）与「全场总攻击」装置
│     └─ sim.py              模拟器本体（帧级推进）
├─ rios-sim/                 Go 引擎（默认）。`go build` 出二进制；源码与 go.mod 入库
├─ tools/                    面向使用者的脚本（清单以目录为准，别写死）
│  ├─ check_*.py             自检套件：每套一个主题，非 0 退出即有退化
│  ├─ cjk_quote_lint.py      提交闸门：中文正文的引号必须是「」
│  ├─ gated_commit.py        带闸门的提交助手（检查不过就不提交）
│  ├─ rebuild_data.py        一条命令重建 data/ 下的可再生派生物（见 .gitignore 注释）
│  ├─ golden_go.py           判据集 fixtures/ 的读写：--check 逐项核对 / --extend 追加
│  ├─ run_sr6.py / run_srx8.py / export_srx8.py    三条回归基线与 MAA 导出
│  ├─ skland.py / skland_did.py / roster.py / operbox_path.py / squad.py   名册与账号
│  ├─ unit_audit.py / uncertainty_audit.py / enemy_field_audit.py   三份生成物（非 0 退出即有缺口）
│  ├─ gen_*.py               视图与夹具生成：干员视图 / 敌人视图 / 天赋检测器 / 田地金样
│  ├─ selftest.py / smoke_hsl.py / audit_coverage.py / audit_unmodelled_abilities.py
│  ├─ spec_deps.py / spec_imports.py / simgo_cost.py / trace_kv.py / check_spec_keys.py
│  ├─ gate_ledger.py / mainline_strata.py / parity_plan.py / parity_ledger.py
│  └─ chain_judge_independence.py / check_mech_spec.py
├─ fixtures/                 可执行作业与回归基线（**判据集**，按 schema 认）
├─ docs/                     实测报告与口径文档（全部条目见下方导航）
└─ data/
   ├─ cache/prts/            prts.wiki HTTP 响应缓存（7 天）
   ├─ ranges.json            攻击范围索引
   ├─ gamedata/              gamedata 原始文件缓存（约 17 MB，可随时删）
   ├─ akdb.sqlite            干员库（纯派生物，db build 约 3.4s 重建）
   └─ enemydb.sqlite         敌人库（纯派生物，enemydb build 冷启约 53s）
```

分层只有两个原则：**把上游的脏活关在 `client.py` / `source.py` 里**——403、SSL 抖动、限速、翻页、
15 MB JSON 的内存膨胀，上层一概看不见；**坐标在入口处一次定型**——全项目内部一律 MAA 口径
（原点左上、y 向下），再往下的每一层都不许再翻。

> `tools/` 与 `docs/` 里的**内部件**（一次性探针、逐轮审计仪器、在建台账）不进本仓库。
> 所以你在别处看到的 `tools/xxx.py` 引用，不一定能在克隆里找到——那是有意为之，不是漏了。

## 文档导航（三层架构）

本仓库文档按 **「现行系统与生产契约」**、**「验收与基线读数」**、**「历史迁移与过程归档（`docs/archive/`）」** 三层切分：

### 一、现行系统与生产契约（日常开发与重构评估首选）

| 想了解 | 看哪份 |
| --- | --- |
| **双栈架构、主循环 30Hz 帧序与核心耦合点（补丁 vs 重构基准）** | [`docs/architecture.md`](docs/architecture.md) |
| **17 位专属干员、三星干员与机制层的三态落地台账** | [`docs/operator-status-ledger.md`](docs/operator-status-ledger.md) |
| **全部对外接口（Go 界面/引擎协议、19 个 CLI 命令、环境变量）** | [`docs/interfaces.md`](docs/interfaces.md)、[`docs/cli.md`](docs/cli.md) |
| **全部数据源、按需缓存 vs 批量重建纪律** | [`docs/data-sources.md`](docs/data-sources.md)、[`docs/prts-wiki.md`](docs/prts-wiki.md)、[`docs/gamedata.md`](docs/gamedata.md) |
| 两个本地库的结构与为什么分成两个 | [`docs/database.md`](docs/database.md)、[`docs/operator-db.md`](docs/operator-db.md)、[`docs/enemy-db.md`](docs/enemy-db.md) |
| 正文怎么编译成公式项、取源对照与量纲 | [`docs/formula-model.md`](docs/formula-model.md)、[`docs/formula-maintenance.md`](docs/formula-maintenance.md)、[`docs/enemy-formula.md`](docs/enemy-formula.md)、[`docs/formula-sources.md`](docs/formula-sources.md)、[`docs/formula-units.md`](docs/formula-units.md) |
| 地图机制、关卡环境、元素损伤与机制词典 | [`docs/mechanics.md`](docs/mechanics.md)、[`docs/environment.md`](docs/environment.md)、[`docs/activity.md`](docs/activity.md)、[`docs/element-damage.md`](docs/element-damage.md)、[`docs/mechanics-dictionary.md`](docs/mechanics-dictionary.md) |
| 主线关卡分层分母与远程敌人规则 | [`docs/mainline-stages.md`](docs/mainline-stages.md)、[`docs/ranged-enemy-rule.md`](docs/ranged-enemy-rule.md) |
| 单干员机制补全工作流与各干员专项机制规格 | [`docs/operator-mechanics-workflow.md`](docs/operator-mechanics-workflow.md)、[`docs/wang-mechanics.md`](docs/wang-mechanics.md)、[`docs/ling-mechanics.md`](docs/ling-mechanics.md)、[`docs/wisdel-mechanics.md`](docs/wisdel-mechanics.md)、[`docs/chen3-mechanics.md`](docs/chen3-mechanics.md) 及 `docs/char_*-mechanics.md` |
| 实施缺口路线图、待裁定清单与已知局限 | [`docs/roadmap.md`](docs/roadmap.md)、[`docs/uncertainties.md`](docs/uncertainties.md)、[`docs/limitations.md`](docs/limitations.md) |

### 二、验收与基线读数（保留仪器身份与分母边界）

> **验收铁律**：`闸门放行 ≠ 判决一致 ≠ 机制实际行使`；`当前 Go 与冻结 Go 一致` 仅证明已覆盖样本未漂移，不自动证明机制正确。

| 想了解 | 看哪份 |
| --- | --- |
| 冻结基线（逐套状态、四种态、信任模型） | [`docs/golden-baseline.md`](docs/golden-baseline.md) |
| 整闸在具体树上的读数（树／仪器／输入／结果四件套） | [`docs/gate-readings.md`](docs/gate-readings.md) |
| Go 自足进度、闸门条目与静态盘点 | [`docs/go-selfsufficiency.md`](docs/go-selfsufficiency.md)、[`docs/gate-inventory.md`](docs/gate-inventory.md) |

### 三、历史迁移与过程归档（`docs/archive/`，只读留存）

| 想了解 | 看哪份 |
| --- | --- |
| **历史过程文档总索引**（旧 TUI 方案、批次二记录、各期关卡扫表、专项审计与退役 SR 基线） | [`docs/archive/README.md`](docs/archive/README.md) |
| Python → Go 迁移施工与分道扬镳台账 | [`docs/python-to-go-migration.md`](docs/python-to-go-migration.md) |

## 已知局限

挑几条最要紧的说，全部条目见 [`docs/limitations.md`](docs/limitations.md)：

- **属性计算固定走 GitHub 镜像**——`excel/` 三张表只有 GitHub 有。一旦 GitHub 直链不通，`stats` 会整体不可用，而 `stage` / `enemy` 不受影响。
- **三星判定是一条假设**，不是从数据里读出来的（现按「不漏怪 3 星、漏 1 只 2 星、漏 ≥2 只 1 星」判），没有用实机验证过。
- **计划里的时刻是「请求」不是「保证」**：显式部署到点只尝试一次，费用不足会具名拒收；未写时刻的自动部署按计划顺序等待真实费用。两者均受实际在场、冷却与同时部署上限约束。
- **搜索不生成主动撤退或同一名干员的二次部署**：按博士 2026-10-06 裁定，O3 扩展跳过，保持每人一次部署以控制解算时间。Go 模拟器可复核含再部署的外部计划；同人同时在场、冷却未结束、部署位已满或显式请求费用不足会具名拒收，不能将搜索范围误写成模拟器不支持。
- 对手侧的抬手与攻击动作时长仍未对齐；prts.wiki 缓存是朴素 7 天 TTL，没做条件请求。

## 许可

**MIT License**，全文见 [LICENSE](LICENSE)。第三方来源、许可与合规说明见
[THIRD-PARTY.md](THIRD-PARTY.md)。

干员数值与关卡数据取自游戏本体 gamedata，敌人资料取自 prts.wiki，地块字典取自 theresa.wiki
——版权归各自权利人所有。两个数据库文件不入库（克隆后自行 `db build` 重建），**仓库里不含
任何游戏数据副本**。本项目与鹰角网络无隶属关系、未获其授权，也不提供游戏资源下载。

⚠️ **代码与数据是两件事**：本仓库的**代码**是 MIT，允许商用；但由 prts.wiki、theresa.wiki
派生的**数据**随其 **CC BY-NC-SA 4.0**（署名—非商业—相同方式共享）走，不在 MIT 覆盖范围内。
要再分发建好的库，请先读 [THIRD-PARTY.md](THIRD-PARTY.md) 第六节的自查清单。
