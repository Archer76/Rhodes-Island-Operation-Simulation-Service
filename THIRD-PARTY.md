# 第三方来源、许可与合规说明

本文档说明 R.I.O.S.（`ak-tactic`）所使用的第三方软件依赖、参考项目边界、外部数据来源与合规原则，与根目录 [`LICENSE`](LICENSE)（MIT + No Capture License, MITNC-1.1 / `LicenseRef-MITNC-1.1`）共同构成本仓库的许可说明。

---

## 一、合规总则

| 核查维度 | 合规状态与边界 |
| --- | --- |
| 仓库源码归属 | 本仓库跟踪的 Go、Python、TypeScript 源码与文档均为原创实现，未复制任何受传染性许可（GPL/AGPL）或无授权项目约束的源码。 |
| 第三方数据分发 | 本仓库**不存储亦不分发**任何游戏本体数据、原始 gamedata 文件或社区百科数据库；所有运行时数据与派生产物均落盘于 `.gitignore` 排除目录（如 `data/`、`out/`）。 |
| MITNC-1.1 许可适用范围 | 根目录 `LICENSE`（MITNC-1.1）仅适用于本仓库的原创代码与文档，不覆盖运行时从上游获取或派生的第三方数据。 |
| 版权与隶属声明 | 《明日方舟》游戏内容（干员名、技能文本、数值、地图与图鉴等）版权归**上海鹰角网络科技有限公司**所有。本项目与鹰角网络无隶属关系、未获其授权，亦不提供游戏客户端或资源下载。 |

---

## 二、第三方软件依赖

本项目全部直接第三方依赖均采用宽松开源许可（MIT / BSD / ISC / Apache-2.0），与仓库 MITNC-1.1 许可相容，无传染性义务。

### 2.1 Go 模块依赖（`rios-sim/go.mod`）

| 依赖包 | 许可协议 | 用途 |
| --- | --- | --- |
| `github.com/charmbracelet/bubbletea`、`bubbles`、`lipgloss`、`x/ansi` | MIT | 终端交互界面 `rios-tui` 的视图与样式渲染 |
| `modernc.org/sqlite` | BSD-3-Clause | 纯 Go（无 CGO）只读访问本地 SQLite 数据库（`rios-sim/data`） |
| `github.com/wailsapp/wails/v2` | MIT | 桌面图形客户端 `rios-gui` 宿主容器与前后端桥接 |

其余间接依赖由 Go 工具链自动解析，完整清单见 [`rios-sim/go.mod`](rios-sim/go.mod) 与 `rios-sim/go.sum`。

### 2.2 桌面端前端依赖（`rios-sim/cmd/rios-gui/frontend/package.json`）

| 依赖包 | 许可协议 | 类型 | 用途 |
| --- | --- | --- | --- |
| `react`、`react-dom` | MIT | 运行期 | 桌面端组件视图层 |
| `lucide-react` | ISC | 运行期 | 界面矢量图标集 |
| `typescript`、`vite`、`@vitejs/plugin-react`、`tailwindcss`、`postcss`、`autoprefixer` | Apache-2.0 / MIT | 构建期 | 类型检查、样式编译与静态资源打包 |

### 2.3 Python 依赖（`requirements.txt` 及可选模块）

Python 侧核心数据管线、CLI、公式编译与引擎驱动层仅使用标准库；第三方包全部采用**惰性导入**，未安装时不影响主流程与回归测试：

| 依赖包 | 许可协议 | 所在位置与用途 |
| --- | --- | --- |
| `textual`（含 `rich`） | MIT | 仅 `ak_tactic/tui/`（已退役的旧版 Python TUI），由 `tools/check_tui.py` 守卫惰性导入边界 |
| `qrcode` | BSD | 仅 `ak_tactic/qrterm.py` 及扫码登录路径（仅使用二维码矩阵生成，不依赖 Pillow） |
| `pycryptodome` | BSD-2-Clause / Public Domain | 可选依赖，仅 `ak_tactic/skland_did.py` 生成数美设备指纹时按需导入；未列于 `requirements.txt`，缺失时给出明确提示 |

---

## 三、参考项目与源码隔离红线

以下开源或公开仓库仅用于**公式口径对照、格式互通或协议事实核查**，没有任何源码被复制、移植或链接至本仓库：

| 参考项目 | 许可状态 | 参照内容 | 是否复制代码 | 后续维护红线 |
| --- | --- | --- | --- | --- |
| [xulai1001/akdata](https://github.com/xulai1001/akdata) | MIT | 伤害、攻速、SP 回转与攻击次数公式口径对照（见 `docs/formula-sources.md`） | 否（独立实现） | 保留来源标注即可 |
| [wxhwwla/calc-framework](https://github.com/wxhwwla/calc-framework) | **AGPL-3.0 / 商业双许可** | 仅用于法术保底、攻速下限与攻击力取整分歧的口径反面对照 | 否 | **严禁复制任何源码**，否则将触发 AGPL-3.0 传染性条款并破坏 MITNC-1.1 许可 |
| [arkntools/arknights-toolbox](https://github.com/arkntools/arknights-toolbox) | MIT | 核查经验/升级数据结构边界 | 否 | 遵循 MIT 归属要求 |
| [MaaAssistantArknights](https://github.com/MaaAssistantArknights/MaaAssistantArknights) | **AGPL-3.0** | 仅按其公开的 Copilot JSON 数据规范导出作业文件 | 否 | **严禁链接、嵌入或复制其代码**；数据格式互通不构成衍生作品 |
| [Arknights-yituliu/BackEndV3](https://github.com/Arknights-yituliu/BackEndV3) | **未声明许可**（保留全部权利） | 核对鹰角官方扫码端点（`as.hypergryph.com`）及状态码语义等公开事实 | 否（独立实现） | **严禁复制任何代码** |
| [Arknights-yituliu/frontend-v2-plus](https://github.com/Arknights-yituliu/frontend-v2-plus) | **无有效许可**（`LICENSE` 为模板占位文本，保留全部权利） | 确认扫码轮询周期与 deep link 前缀等行为事实 | 否（独立实现） | **严禁复制任何代码** |

> 关于森空岛扫码登录：本项目仅基于上述项目揭示的鹰角官方公开端点等事实信息，由用户本机直接发起请求，所有请求、签名、渲染与轮询代码均为本仓库独立编写。

---

## 四、外部数据来源与分仓边界

### 4.1 运行时外部数据源

下表所列数据均在用户本地运行时按需获取或构建，落盘于 `.gitignore` 排除目录，不随本仓库分发：

| 来源 | 许可声明 | 获取内容 | 本地落点 | 是否入库 |
| --- | --- | --- | --- | --- |
| 游戏本体 gamedata / [Kengxxiao 镜像](https://github.com/Kengxxiao/ArknightsGameData) / [ArknightsAssets 备选镜像](https://github.com/ArknightsAssets/ArknightsGamedata) | 镜像未声明许可（默认保留全部权利）；游戏内容版权属鹰角网络 | 关卡地图、路线、敌人数值、攻击范围、干员/技能/模组表 | `data/gamedata/`、`data/akdb.sqlite` | 否 |
| [map.ark-nights.com](https://map.ark-nights.com) | 站点未声明许可 | 同上（精简关卡与索引首选源） | `data/gamedata/`（按域名分目录） | 否 |
| [prts.wiki](https://prts.wiki) | **CC BY-NC-SA 4.0**（署名—非商业性使用—相同方式共享） | 敌人页正文与模板、干员备注与攻击范围图 | `data/cache/prts/`、`data/enemydb.sqlite`、`data/prts-notes.sqlite` | 否 |
| [theresa.wiki](https://theresa.wiki) | **CC BY-NC-SA 4.0**（署名—非商业性使用—相同方式共享） | 地块字典（`tile` 表） | `data/cache/theresa/`、`data/akdb.sqlite` | 否 |
| [arknights.wiki.gg](https://arknights.wiki.gg) | 以站点声明为准（未复制内容） | 仅文档引用伤害口径用于交叉验证 | 无 | 否 |

### 4.2 代码许可与数据许可分离

- 本仓库**代码**遵循 **MITNC-1.1**（`LicenseRef-MITNC-1.1`，Source-Available）许可，对所有非排除方允许商业与非商业使用；
- 由 `prts.wiki` 与 `theresa.wiki` 派生的**数据**（包括敌人库、地块字典及备注文本）遵循 **CC BY-NC-SA 4.0**，受**非商业性使用（NC）**与**相同方式共享（SA）**约束，不受 MITNC-1.1 许可覆盖；
- 游戏本体 `gamedata` 版权归鹰角网络所有，未经授权不得随衍生作品再分发。

### 4.3 独立社区数据包仓库（`rios-data`）

为降低使用者反复抓取社区百科的开销，许可明确的社区派生数据被隔离发布于独立仓库：

- **仓库地址**：<https://github.com/Archer76/rios-data>（整仓以 **CC BY-NC-SA 4.0** 发布）
- **包含内容**：仅包含 `enemydb.sqlite`（派生自 `prts.wiki`）与 `theresa/tile_info.json`（派生自 `theresa.wiki`）
- **严格排除**：不含任何游戏本体数据（无关卡 JSON、无 `enemy_database.json`、无 `excel/` 源表）
- **代码级门禁**：`ak_tactic/datapack.py` 在导出与装入双侧均执行强校验（`offending()` 与 `missing_decl()`），缺失许可声明文件或夹带游戏本体数据时直接拒绝安装
- **仓库隔离原则**：`rios-data` 中的内容不得合入本仓库，且不受本仓库 MITNC-1.1 许可覆盖

---

## 五、文档引文边界

本仓库文档中偶尔出现的短句技能或天赋描述片段，仅用于阐明公式解析规则与机制语义对照，不构成游戏数据再分发；文档中的仿真数值基线均由本引擎独立计算生成。

---

## 六、数据再分发自查清单

若第三方计划打包或再分发基于本工具生成的产物，请逐项确认以下边界：

1. **是否包含本地数据文件**：若分发物含 `data/*.sqlite`、`data/gamedata/` 或 `data/cache/`，则属于数据再分发而非纯工具分发。
2. **是否含社区派生内容**：凡含 `prts.wiki` / `theresa.wiki` 派生数据时，必须遵守 CC BY-NC-SA 4.0（署名、非商业、相同方式共享）。
3. **是否涉及商业用途**：受 NC 条款限制，未经权利人另行授权不得商用上述社区派生数据。
4. **是否含游戏本体数据**：关卡与源表版权归鹰角网络所有，未经授权不得再分发。
5. **是否引入 AGPL 代码**：若将 `calc-framework` 或 `MAA` 源码并入仓库，整体许可将转为 AGPL-3.0 义务。

---

## 七、合规复核命令

可使用以下命令定期复核上游协议与本仓库清洁度（PowerShell）：

```powershell
# 核查上游参考仓库的 GitHub 许可字段
curl.exe -s -H "User-Agent: audit" https://api.github.com/repos/wxhwwla/calc-framework
curl.exe -s -H "User-Agent: audit" https://api.github.com/repos/xulai1001/akdata
curl.exe -s -H "User-Agent: audit" https://api.github.com/repos/MaaAssistantArknights/MaaAssistantArknights

# 核查 prts.wiki 站点版权信息
python -c "from ak_tactic.prts.client import default_client as d; print(d().get_json({'action':'query','meta':'siteinfo','siprop':'rightsinfo'}))"

# 核查本仓库是否误纳入游戏数据或数据库文件
git ls-files | Select-String -Pattern '\.(sqlite|db)$|gamedata|level_.*\.json'

# 核查参考项目引用仅限于文档与注释
git grep -n -i "calc-framework"
git grep -n -i "akdata"
```

---

## 八、实机行为只读核验边界

在开发与模型标定阶段，项目曾将模拟器计算结果与真实客户端的运行行为进行对照，以修正伤害、时序与机制模型误差。相关验证工作严格遵循以下只读边界：

- **仅采用公开只读观察手段**：包括使用操作系统公开只读接口读取进程状态、离线解析客户端自带元数据、窗口外部截图以及基于系统性能计数器的时间对齐；**不申请写权限，不执行内存写入、代码注入、函数挂钩或线程干预**。
- **不针对或对抗反作弊机制**：不尝试绕过、隐藏或探测任何安全防护逻辑。
- **零产物入库**：全部核验记录与临时产物均保存在本仓库之外的独立工作目录中（为避免自指污染仓库检索，本文不具名该仓外路径），绝不纳入版本控制，亦不随本仓库分发。
- **法律与用户协议声明**：上述核验仅用于校对自有仿真模型的数值一致性，不替代亦不复制游戏资源。本项目不保证此类验证方式在所有司法辖区或账号条款下均无争议；使用者应自行评估并遵守适用法律法规与服务协议。

---

*若本文所列上游许可信息发生变更，以上游最新官方声明为准，并欢迎同步修订本文档。*
