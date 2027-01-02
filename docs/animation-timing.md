# 敌人与干员的 Spine 动画时间标定

在仓库根目录运行。Python 环境需要 UnityPy，Node.js 负责读取 Spine 时间线。依赖安装到本地忽略目录。使用本机已有的 UnityPy 环境时，可将下方 python 换成该环境的解释器路径。

```powershell
npm install --prefix out/spine --ignore-scripts --no-audit --no-fund @pixi-spine/runtime-3.8@4.0.6 @pixi-spine/runtime-4.0@4.0.6 @pixi-spine/runtime-4.1@4.0.6 @esotericsoftware/spine-core@4.2.121
python -m tools.extract_anim_timing --client E:/Arknights/Arknights_Data --jobs 4
python -X utf8 -m unittest discover -s tests -p test_anim_timing.py -v
```

提取器只读本地客户端，优先使用 PersistentData/Bundles 中的同路径补丁，保留补丁独有的文件。使用 Unity 资源文件名和 PathID 追踪 Animator、SkeletonAnimation、SkeletonDataAsset 与 TextAsset，分别解析干员正面和背面，并扫描 pkgrps/btl_pfb_tokens 与 chararts/token 召唤物资源。支持 Spine 3.8、4.0、4.1、4.2 的二进制和 JSON。版本不支持或已有视图引用解析失败时，命令报错，保留上一次生成的文件。

## 本地数据

默认产物为 `data/anim_timing.json`，仅供本机使用，禁止提交或再分发。原始骨骼和纹理不落盘。数据格式为 schema 1，fps 30。

- `units[id].bindings` 记录 Prefab 层级、能力类型、起止动作键、方向覆盖和模式替换表。空键保留，便于追查默认值。
- `units[id].views` 保存各方向的骨骼版本、来源、状态表和动作时间线。没有解析到视图时此列表为空。
- `states` 将 animKey 映射到 animName。按 animName 查询 clips。每个动作的 on_attack 是全部 OnAttack 帧号，duration 是动作总帧数，均从零开始按 30 fps 就近取整。event_seconds 和 duration_seconds 保留原始秒值。帧号表示动画事件，远程弹道仍有飞行时间。
- `normal[id]` 仅保留可直接使用的普通攻击。要求唯一明确的近战或远程普攻绑定、单事件、非循环、原速、各视图帧数一致，排除方向覆盖和有替换表的单位。
- 双模式敌人须在同一默认 Body 下同时具有远程 Attack 和近战 Combat，两条时间线均满足上述动作检查后才写入 `normal[id + "/Attack"]` 与 `normal[id + "/Combat"]`。例如本地弩手 enemy_1003_ncbow 在第 16 帧发射远程弹道，近战在第 15 帧结算，两段总长均为 30 帧。

例如 enemy_1271_nhkodo 的 Devour 绑定 Attack_A，第 25 帧触发，总长 55 帧。普通攻击 Attack_A2 同样在第 25 帧触发，总长 45 帧。该敌人有模式替换，继续使用已有专用逻辑。

## 实验性战斗开关

```powershell
$env:RIOS_ANIM_TIMING = (Resolve-Path data/anim_timing.json).Path
# 从这个终端启动模拟器。关闭时执行下一行并重启模拟器。
Remove-Item Env:RIOS_ANIM_TIMING
```

默认关闭。设置后按文件路径在进程内缓存，更新同一路径的文件后须重启。显式指定无效文件会报错。标准战斗逐帧入口才使用动画表。未匹配动作、专属攻击接管和未解析的持续施法保留原有处理。

### 我方动作

- `operators[id]` 表示基础攻击或治疗，`operators[id + "/S1"]` 至 `/S3` 对应实际技能槽。战斗规格字段 `animation_skill_slot` 使用构建时解析的槽号。旧规格缺少槽号时不推断技能。召唤物按自身 token ID 查询。
- 使用预制体同一模式的 replaceAnimPairs 映射动作。仅替换 Idle 不影响 Attack。要求各视图、方向及共存的攻击方式有相同时间线。循环动作、非原速状态、冲突映射和未确认的动作不进入可缩放表。单事件旧表 normal 保持兼容，同名的 operators 记录优先。
- 按 [PRTS 作战机制草稿](https://prts.wiki/w/作战机制/sandbox) 的 timeMode=0 规则，缩放系数取攻击间隔除以动作原时长，限制在 0.1 至 maxAnimScale。起手时按当时的攻击间隔计算，将事件原始秒数乘系数及 30 后就近取整。原时长缺失的旧表使用原帧数，攻击间隔短于动作时回到旧逻辑。其他 timeMode 不参与此缩放。
- 我方首击采用实验假设，在可攻击且有有效目标的第一帧起手。后续冷却从起手帧算起。没有额外模拟部署动画。按 [PRTS 索敌的概念](https://prts.wiki/w/索敌的概念) 锁定攻击目标，多目标中途死亡或离场不补选。治疗同时记录部署序号，额外治疗概率只在选靶时抽一次。中断、切换技能状态或整组目标失效时清除原动作。
- 多个事件要求伤害段数与事件数一致才拆帧。按 [PRTS 柏喙](https://prts.wiki/w/柏喙) 的剑豪特性确认普攻两段。相同逻辑帧内的多个事件均结算，保留末击倍率，每轮仅消耗一次攻击次数类增益。仅有多个动画事件不能推断额外伤害。专属技能、多段齐射和持续施法仍需逐个核对。
- 这里校准的是进入原攻击或治疗结算流程的帧。未给所有我方远程攻击补建弹道飞行模型。客户端资源可证明事件位置，无法单独证明初次攻击就绪、技能打断与游戏逻辑帧顺序。

### 敌方起手与前摇

- 满足攻击条件且有可用时间线时，首击从首次可选中目标的帧 F 开始，F 加事件帧数时结算或发射，弹道另计飞行时间。攻击间隔从起手计，出手后暂时失去目标仍可恢复冷却。动作期按表中总时长暂停正常移动。
- 敌方前摇记录目标部署序号及起手时的阻挡状态。后来出现的高嘲讽目标、阻挡改变不切换本次普攻或弹道。死亡、撤退、重部署和中断后须重新起手。这些规则有模拟回归，尚未逐帧核验客户端。敌方技能替换、多段事件及攻速缩放需单独核对。

### 单敌阻挡偏移

[PRTS 阻挡](https://prts.wiki/w/阻挡) 给出单敌内阻挡的触发距离和终点，持续帧数待补。战斗 Spec 可选字段 `block_offset_progress` 供校准回放使用，每项为自阻挡下一帧起到径向 0.5 格终点的累计进度。必须在 0 至 1 间非递减且末项为 1。仅当中心距离严格大于 0.00001 格且小于 0.5 格时生效。未提供样本时不应用偏移。多敌挤位、外部强制位移不沿用这条单敌路径。测试中的进度数组是合成样本，不能作为实测时长。

### H8-4 固定回放

`TestSnakeLocal` 从本地 H8-4-v5 读取原队伍与练度，按 `snakeV6Plan` 重建 v6 操作。默认和完整动画表分别使用两套时序。两者都要求 39 击杀、2 点生命、零漏怪、零平民损失、全部部署成功、两次转阶段、20 波火球、能量聚合体激活，以及平民精确按转阶段后的 3 秒和 5 秒出场。默认回放的首次转阶段位于第 7604 帧。在秒数上直接加 3 会因浮点舍入让首批平民晚一帧出场，现用帧差判定。

- [先兆者](https://prts.wiki/w/帝国炮火中枢先兆者) 的专用索敌按单位碰撞半径判断距离，同嘲讽优先平民。延迟炮击保留落点和攻击力，经过 90 帧结算物理伤害。爆炸范围仍按原落点和目标中心计算。
- [黑蛇](https://prts.wiki/w/“不死的黑蛇”) 的引爆顺序为直伤、结束灼息、溅射。当前把直接击倒目标或目标已离场视作后续步骤无法继续。这项解释待实机验证。先兆者、火雨和能量聚合体的致死伤害分别记入平民损失的 `LastHit`。
- `TestSnakeArchivedScreen` 保留原 v5 操作作为火雨击杀平民的对照。旧 `review-check-H8-4` 则在首轮火雨前被先兆者击败，由 `TestSolverLocalReplay` 核对。上述固定回放未验证自动求解器或客户端。
