#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""跨实现对拍：**单一入口** —— Go 一次造齐 `build_spec` 的 19 个顶层键。

## 对的是什么

`ak_tactic/simgo/spec.py::build_spec` 的**返回值**：19 个顶层键。Go 侧的命令是
`buildspec`（`rios-sim/buildspec.go`），它**只接线不重算**——每个键都调各自那批
已经过了对拍的函数。

## 三个口径（判据按同一口径取期望值，不手抄任何一个键）

| 口径 | 取证面 | 期望值来源 |
|---|---|---|
| A 计划口径 | **24 份夹具**（带计划） | `check_specgo_go.real_specs()`（生产路径，`allow_devices=True`） |
| B 空计划口径 | **缓存可达的 55 关** | `SpecInputs.from_stage` ＋ `build_spec`（同一口径，无排程） |
| C 计划侧合成 | 3 例（撤退／技能槽／手动开技能） | `check_specgo_go._capture(raw)` |

★ B 与 C 的作用是**补覆盖**：真夹具的 `unsupported` 与 `skill_uses` 全是空的
（实测 24/24 为 0），只比 A 的话这两条支的「一致」是两边都为空的空洞相等。

## 雪：**已搬进 Go**（第三十九批），不再是口径差

第三十八批以前这里有一条具名放行：Go 判不出雪（要 `find_snow`），于是带雪的
那几关允许 `mechanisms` 少一条、`mech_config` 少一个键、`goal_cells` 恒空。
**雪搬进 Go 之后那三项逐字段相同**，放行段整段删掉（见 `diff_one`）——
留着它等于把一条已经造对的路径重新放行。

★ 但「带雪几例」这个**计数**留着，而且第五节要求它 **> 0**：24 份夹具里带雪的
是 **2 份**（`hsex8_max` / `plan-hs07`）。若哪天变成 0，那条绿就是零信息量的。

## `freeze` 那条的现算可达性（与 `p3r_armed` 同一规矩）

`snow.field.freeze` 是可选入参，**没送就是 true**（权威的默认值）。这条缺省
**不是靠注释担保**的：第五节每次现算两件事 ——
① 扫 `fixtures/ data/ tools/` 有没有人真的送 `freeze`（当前零命中）；
② 现读一次**不送 `freeze`** 的产物，断言它真是 `true`。
哪天有人真送 `false`，缺省路径就得重新证明自己。

## 覆盖率纪律

19 个键**逐个**数「有几例非空」。某个键在全部用例里都是空的 ⇒ 那条「一致」是
零信息量的绿 ⇒ 必须登记（`EMPTY_REGISTRY`），否则记为差异。

## 冻结基线（`tools/freeze_baseline.py`，套名「单一入口」）

三个口径的期望值全部走 `G.expect()` 冻住；**问题集也一起冻**（A 的夹具清单与关卡号、
B 的缓存关卡批次、C 的计划原文）——只冻答案不冻问题，分母会静默缩水。

* **冻**：A／B／C 三个口径的期望值（键自带输入身份：夹具内容 sha16／关卡 id ＋
  缓存文件 sha16／计划原文 sha16）、四类问题集（`("query", …)`）、一个判定参数键
  （`("consts", "A_fixture_levels")`，`§六·b` 拿它去问 Go）、
  `from_stage_defaults`（那四项静默默认值的**唯一痕迹**）与 `p3r_reachable`
  （Python 侧的可达关数）；
* **不冻**（`SECTIONS` 里逐段具名）：槽账（§二·四）、allowance 白名单两侧守卫、
  §五 契约、§六·b 的 freeze 可达性 —— 它们的宾语是**活 Go** 的产物，
  冻住就没有宾语（冻 Go 自己的产物＝两条同源读数互证，证不了「参数真被读」）。
  ⇒ 这一套的状态是**部分覆盖**，**不进「跑通」的分子**。

跑法：
    python tools\\freeze_baseline.py --record 单一入口
    $env:RIOS_GOLDEN="check"
    python tools\\freeze_baseline.py --run-script tools\\check_buildspec_go.py

用法:
    python tools\\check_buildspec_go.py
    python tools\\check_buildspec_go.py --mutate
"""
from __future__ import annotations

import copy
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

sys.stdout.reconfigure(encoding="utf-8", errors="backslashreplace")

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
sys.path.insert(0, str(ROOT / "tools"))
import freeze_baseline as GB                                   # noqa: E402

GO_BIN = os.environ.get(
    "RIOS_SIM_BIN", str(ROOT / "out" / "acceptance" / "rios-sim-stage3.exe"))
DATA = ROOT / "data" / "gamedata"
FIXDIR = ROOT / "fixtures"
ROSTER_FIX = str(FIXDIR / "roster_max_modelled.json")

FARMLAND_ID = "huai_shu_li.farmland"
SNOW_ID = "snow.field"

#: 19 个键（顺序照 `build_spec` 的书写顺序；**现算**一份跟它对账，见 main）。
SPEC_KEYS = ("stage", "fps", "max_time", "life", "cost_init", "cost_max",
             "cost_time", "enemy_windup", "ranged_enemies", "speed_scale",
             "highland_cells", "goal_cells", "operators", "deploys", "spawns",
             "skill_uses", "unsupported", "mechanisms", "mech_config")

#: 有雪时**允许**不同的三个键（其余 16 个必须逐键相同）。
SNOW_DIFF_KEYS = ("mechanisms", "mech_config", "goal_cells")

#: 全部用例里都为空的键 —— 必须在这里具名登记（带证据），否则记为差异。
#: `goal_cells` 在 **Go 口径**下恒空（门是「有雪」而雪判不出），但**期望值**里
#: 有 2 例非空 ⇒ 它不是「零覆盖」，是「具名口径差」；故不进这张表，
#: 由 `diff_spec` 的三条断言盯着。
EMPTY_REGISTRY: dict[str, str] = {}

#: 逐段声明覆盖面（第四态「部分覆盖」的依据）。★ **只有真不适用等值冻结的段才写上来**：
#: 全可冻的段不许声明 —— 声明了就把这一套变成「部分覆盖」，永远不进「跑通」的分子。
SECTIONS = [
    {"id": "§二 A 计划口径（24 份夹具）", "class": "frozen",
     "why": "Python 的生产规格（check_specgo_go.real_specs 里那句 build_spec）"
            "↔ Go buildspec 的 19 键，逐路径比"},
    {"id": "§二 B 空计划口径（缓存可达的关卡）", "class": "frozen",
     "why": "py_from_stage（SpecInputs.from_stage ＋ build_spec）↔ Go buildspec"},
    {"id": "§二 C 计划侧合成（3 例）", "class": "frozen",
     "why": "check_specgo_go._capture(raw) ↔ Go buildspec（把真夹具零行使的两条支走到）"},
    {"id": "§二·四 槽账 missing_keys／gated_keys／unported", "class": "live_both",
     "why": "断言打的是**活 Go 记录自己**那三个槽（非空即记差异、每条来源至少一条）——"
            "脚本侧只有结构规则，没有可冻的 Python 期望值；冻住等于把 Go 自己的产物"
            "跟它自己比（恒等假绿）"},
    {"id": "§二 allowance 白名单两侧守卫", "class": "live_both",
     "why": "反向注入用 _deepdrop 删**活 Go 规格**里的一条路径"
            "（operators[0].max_hp）再看判据记不记出差异 —— 冻住就没有宾语，"
            "而「有宾语」正是这一段要证的事"},
    {"id": "§三 19 键行使计数", "class": "frozen",
     "why": "计数现算自**冻的**期望值（每个键在全部用例里几例非空）：某个键全空 ⇒ "
            "那条「一致」是两边都为空的空洞相等 ⇒ 记为差异（EMPTY_REGISTRY 的纪律）"},
    {"id": "§五 认不得的 spec 键必须具名失败", "class": "live_both",
     "why": "宾语是**活 Go** 的应答（传拼错的 plans 必须拒跑并点到那个键）；"
            "脚本侧没有可取期望值的 Python 产物 ⇒ 冻住没有宾语"},
    {"id": "§六 p3r 可达性", "class": "frozen",
     "why": "Python 侧 make_total_attack 的**可达关数**（现算值冻住；非 0 即记差异）"},
    {"id": "§六·b 积雪 freeze 缺省可达性", "class": "live_both",
     "why": "两次都读**活 Go** 的产物（不送 freeze ↔ 送 freeze=false）＋一次仓库扫描；"
            "冻 Go 自己的产物＝两条同源读数互证，证不了「参数真被读」"},
    {"id": "§七 反向守卫（--mutate）", "class": "frozen",
     "why": "8 处注入打在**冻的**期望值上，记为差异来源是活 Go 的逐路径比；"
            "注入空转即记为差异"},
]


# ---------------------------------------------------------------- Go 侧

def go_buildspec_batch(levels: list[str], plan: str = "") -> list[tuple[bool, dict]]:
    """一条进程批量问，**如实**回传 `(ok, 整个应答)`。

    ⚠ 不在这里把 `ok=false` 抛掉：单一入口有**三种结局**，其中一种是**具名拒跑**
    （`SpawnsOf` 对未实现的敌人修饰层），那是登记在案的行为、不是本判据的失败。
    把三态压成「成功/失败」会把「拒跑」读成「入口坏了」。
    """
    env = dict(os.environ)
    env["RIOS_DATA"] = str(DATA)
    body: dict[str, object] = {"roster": ROSTER_FIX, "allow_devices": True}
    if plan:
        body["plan"] = plan
    lines = [json.dumps({"id": i + 1, "cmd": "buildspec", "level": lv,
                         "spec": body}) for i, lv in enumerate(levels)]
    p = subprocess.run([GO_BIN], input=("\n".join(lines) + "\n").encode("utf-8"),
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    if p.returncode != 0:
        raise SystemExit("Go rc=%d：%s" % (p.returncode,
                                           p.stderr.decode("utf-8", "replace")[:400]))
    rows = p.stdout.decode("utf-8", "replace").strip().splitlines()
    if len(rows) != len(levels):
        raise SystemExit("Go 回了 %d 行、问了 %d 关" % (len(rows), len(levels)))
    out = []
    for lv, row in zip(levels, rows):
        resp = json.loads(row)
        out.append((bool(resp.get("ok")), resp))
    return out


#: 具名拒跑：`SpawnsOf` 对「Go 未实现的敌人修饰层」大声失败（`spawns.go` 的
#: `UnportedRuneMuls`）。那是登记在案的行为——**跟着原版按普通档算**才是错的。
REFUSE_MARK = "未实现的敌人修饰层"


def is_named_refusal(resp: dict) -> bool:
    return REFUSE_MARK in str(resp.get("error", ""))


def go_buildspec_raw(req: dict) -> tuple[bool, dict]:
    env = dict(os.environ)
    env["RIOS_DATA"] = str(DATA)
    p = subprocess.run([GO_BIN], input=(json.dumps(req) + "\n").encode("utf-8"),
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    if p.returncode != 0:
        raise SystemExit("Go rc=%d：%s" % (p.returncode,
                                           p.stderr.decode("utf-8", "replace")[:400]))
    rows = p.stdout.decode("utf-8", "replace").strip().splitlines()
    if not rows:
        raise SystemExit("Go 没有回任何东西")
    resp = json.loads(rows[0])
    return bool(resp.get("ok")), resp


# ---------------------------------------------------------------- 期望值

#: 现算计数：`SpecInputs.from_stage` 那四项静默默认值**实际影响到几例**、
#: 以及受影响的一个样例。★ 这一条**必须印出来**（见 `py_from_stage` 的说明）：
#: 不印的话，下一个人会以为 B 口径测的就是生产路径。
FROM_STAGE_DEFAULTS: dict[str, object] = {"n": 0, "sample": "", "fields": {}}


def py_from_stage(level: str) -> dict:
    """空计划口径的权威：`SpecInputs.from_stage` ＋ `build_spec`。

    ★ **必须把四项补回去**（实测，这是 Python 那个构造器的一处静默默认值）：
    `from_stage` 里写的是 `getattr(env, "fps", 30)` / `getattr(env, "speed_scale", 1.0)`
    …，而 `frontend/stage_env.py` 返回的是**dict** ⇒ `getattr` 取不到，四项**静默落默认**。
    实测 `act31side_05`：`stage_env()["speed_scale"] == 0.5`（1-7 的移速 ×0.5），
    而 `from_stage(...).speed_scale == 1.0`。而且这四项**连传都传不进去**——
    `from_stage(..., speed_scale=…)` 会 `got multiple values for keyword argument`。

    ⇒ 期望值要的是「同一个 `build_spec` 在真实关卡静态下的输出」，所以在这里
    **就地改写这四个字段**（它们是 `SpecInputs` 的 dataclass 字段，可写）。
    ★ 这一改**不是**为了迁就 Go：Go 的 `StageEnv` 与 `stage_env` 有逐字段对拍
    （`check_stageenv_go.py` 126/126），这四项 Go 侧本来就是对的。
    """
    from ak_tactic.frontend.inputs import SpecInputs
    from ak_tactic.frontend.schedule import Schedule
    from ak_tactic.frontend.stage_env import stage_env
    from ak_tactic.gamedata.enemy import EnemyLibrary
    from ak_tactic.gamedata.stage import load_stage
    from ak_tactic.simgo.spec import build_spec

    lib = EnemyLibrary()
    stage = load_stage(level)
    inp = SpecInputs.from_stage(stage, enemy_at=lib.get,
                                species_provider=lib.species_of,
                                schedule=Schedule())
    env = stage_env(stage, environment_difficulty=inp.environment_difficulty)
    #: ★ 把「被静默默认掉」的**事实与规模**记下来（现算，印在第二节）：
    #: 只改值不留痕，下一个人会以为这一口径本来就是对的。
    drifted = {"fps": (inp.fps, int(env["fps"])),
               "speed_scale": (inp.speed_scale, float(env["speed_scale"])),
               "ranged_enemies": (inp.ranged_enemies, bool(env["ranged_enemies"])),
               "enemy_windup": (inp.enemy_windup, float(env["enemy_windup"]))}
    if any(a != b for a, b in drifted.values()):
        FROM_STAGE_DEFAULTS["n"] = int(FROM_STAGE_DEFAULTS["n"]) + 1
        if not FROM_STAGE_DEFAULTS["sample"]:
            FROM_STAGE_DEFAULTS["sample"] = (
                "%s：from_stage 给 %s，stage_env 给 %s"
                % (level,
                   {k: a for k, (a, b) in drifted.items() if a != b},
                   {k: b for k, (a, b) in drifted.items() if a != b}))
        for k, (a, b) in drifted.items():
            if a != b:
                d = FROM_STAGE_DEFAULTS["fields"]
                d[k] = d.get(k, 0) + 1
    inp.fps = int(env["fps"])
    inp.speed_scale = float(env["speed_scale"])
    inp.ranged_enemies = bool(env["ranged_enemies"])
    inp.enemy_windup = float(env["enemy_windup"])
    #: `allow_devices=True` 与 A/C 两个口径**同口径**（对拍台的取值）；不加这一句
    #: 时 B 的 `unsupported` 会多一条「关卡装置 ×N」——那是**我的请求与期望值不同口径**，
    #: 不是实现差异（实测：act31side_05/06/07 各差 1 条，正是这一条）。
    return build_spec(inp, allow_devices=True)


def plan_variants() -> list[tuple[str, dict]]:
    """C 口径：三条合成计划（把真夹具零行使的两条支走到）。

    ⚠ 干员名从夹具**自己那一条**里取（`hsex8.json` 部署的是星熊／银灰／阿米娅）：
    写死一个名字会在 `Plan.validate` 的「撤退了没部署过的干员」上炸掉——
    那会看起来像「Go 拒了」，实际是**我这条夹具写错了**。
    """
    base = json.loads((FIXDIR / "hsex8.json").read_text(encoding="utf-8-sig"))
    who = base["deploys"][0]["operator"]
    retreat = copy.deepcopy(base)
    retreat["retreats"] = [{"operator": who, "time": 30.0}]
    slot = copy.deepcopy(base)
    slot["deploys"][0]["skill"] = 1
    skills = copy.deepcopy(base)
    skills["skills"] = [{"operator": who, "time": 30.0, "slot": 0}]
    return [("C1 撤退 ×1", retreat), ("C2 技能槽 1", slot),
            ("C3 手动开技能（skill_uses）", skills)]


# ---------------------------------------------------------------- 冻结通道的取数口

_A_BATCH = None


def fixture_records() -> list[dict]:
    """夹具批次的**输入身份**：文件名 ＋ 文件字节 sha16（数据侧算，冻结档也跑得动）。

    ★ 入选条件与 `check_specgo_go.real_specs()` **逐字同口径**（带 deploys／deploy
    的那几份）：判据侧要能**独立**数出「这一批该问几份」，否则分母只能照抄 Python。
    """
    out: list[dict] = []
    for f in sorted(FIXDIR.glob("*.json")):
        try:
            d = json.loads(f.read_text(encoding="utf-8-sig"))
        except Exception:                                        # noqa: BLE001
            continue
        if isinstance(d, dict) and ("deploys" in d or "deploy" in d):
            out.append({"name": f.name, "sha16": GB.file_sha16(f)})
    return out


def _a_batch() -> list:
    """A 口径的 Python 侧取数（★ **只在非冻结档调**）：`real_specs()` 的原样。

    ★ 缓存一份：`real_specs()` 每份夹具要走一次生产路径（排程 ＋ `build_spec`），
    不缓存的话 24 个键会各跑一遍。
    """
    global _A_BATCH
    if _A_BATCH is None:
        import check_specgo_go as C                              # noqa: PLC0415
        _A_BATCH = list(C.real_specs())
    return _A_BATCH


def _a_query() -> list:
    """A 口径的问题集：夹具名 ＋ 关卡 id（★ 关卡 id 只有 Python 侧算得出来）。"""
    return [[r[0], r[3]] for r in _a_batch()]


def _a_lv_map() -> dict:
    """A 口径的**判定参数**：夹具名 → 关卡 id（`§六·b` 要拿它去问 Go）。"""
    return {r[0]: r[3] for r in _a_batch()}


def _a_expect(name: str) -> dict:
    """A 口径的期望值：一份夹具的生产规格；抄不到就连具名错因一起交上去。"""
    for n, spec, err, _lv in _a_batch():
        if n == name:
            if spec is None:
                return {"spec": None, "why": err or ""}
            return {"spec": spec, "why": ""}
    raise SystemExit("★ 生产规格那一批里没有这份夹具：%s" % name)


def _c_query() -> list:
    """C 口径的问题集：标签 ＋ 计划原文 ＋ 计划原文 sha16。

    ★ 计划原文**必须一起冻**：冻结档写不出喂给 Go 的那份计划文件就没有宾语
    （与 `check_specgo_go` 的 syn 那批同一条规矩）。
    """
    out: list = []
    for label, raw in plan_variants():
        out.append([label, raw,
                    GB.sh16(json.dumps(raw, sort_keys=True, ensure_ascii=False,
                                       separators=(",", ":")).encode("utf-8"))])
    return out


def _c_capture(raw: dict) -> dict:
    """C 口径的期望值：把一份打法 dict 走生产路径抄成规格。★ import 住函数里。"""
    import check_specgo_go as C                                  # noqa: PLC0415
    spec, err = C._capture(raw)
    return {"spec": spec, "why": err or ""}


def _fsd_snapshot() -> dict:
    """`FROM_STAGE_DEFAULTS` 的现算快照（`py_from_stage` 逐关累加出来的）。

    ★ **一个读数之所以要冻，不是因为它是个数，而是因为它是某件事的唯一痕迹**
    （出处：本轮交付方给的逐段审计）：那四项静默默认值**只在 Python 侧**算得出来，
    它是「B 口径与真实关卡静态差在哪」这件事的唯一痕迹。冻结档里 `py_from_stage`
    不会被调用（期望值直接读冻的那份）——不冻这一行，第二节那句「N / M 关受影响」
    就会退化成恒为 0 的空话。
    """
    return {"n": int(FROM_STAGE_DEFAULTS["n"]),
            "sample": str(FROM_STAGE_DEFAULTS["sample"]),
            "fields": dict(FROM_STAGE_DEFAULTS["fields"])}


# ---------------------------------------------------------------- 比较

#: **已登记的「Go 侧缺这个键」** —— ★ **本批清空**（2026-09-23，第三十八批）。
#:
#:   · `farmland.devices[].child` ⇒ **已搬进 Go**（天桩召唤链四跳），条目已摘；
#:   · `operators[].shield`       ⇒ **已搬进 Go**（天赋侧五个 `shield_*`），条目已摘。
#:
#: 剩下的两条（`operators[].skill`／`active`）**也没有留**：它们在 80 个用例里
#: **一次都没被走到**（24 份夹具的 `deploys[].skill` 全是 0，所以规格里根本
#: 不会出现这两个键）⇒ 留着就是一张**没人走的放行表**，那是真回归最好的藏身处
#: （「又缺了」与「本来就登记着」长得一模一样）。本文件自己的守卫会记为差异，
#: 这次记出差异是对的：**表该空**。
#:
#: ⚠ 于是现在**任何**「Go 缺了权威有的键」都记为差异。哪天真有夹具用上技能槽，
#: 它会记出差异——那正是要的信号：要么把 `skill` 搬进 Go，要么**连证据一起**登记
#: （「它在这一例里真的被缺到了」），不许只加一行正则。
REGISTERED_MISSING: tuple[tuple[str, str], ...] = ()
REGISTERED_RX = tuple((re.compile(p), src) for p, src in REGISTERED_MISSING)

#: **已登记的「Go 侧多出这个键」** —— 与 `REGISTERED_MISSING` **方向相反**：
#: 上面那类是「权威有、Go 缺」，这一类是「Go 有、权威不产出」。
#:
#: ⚠ 两类的方向**不许合并成一张表**：判词、守卫、以及「这意味着什么」都不同
#: （缺键＝Go 少了一条路；多键＝这条通道是 Go 独有的，权威那侧压根不产出它）。
#:
#: `operators[].hp_drain_per_sec`：职业特性「自身生命会不断流失」（怪杰那一族，
#: 如新约能天使 `char_1041_angel2`）的每秒流失比例。**它是 Go 独有键**：
#: `ak_tactic/simgo/spec.py::_operator_spec` 逐行可查，既不读也不写它
#: （`frontend/operator_view.py:179` 那个同名属性属于**另一条路**的视图）。
#: ⇒ 权威那侧永远 `<缺>`，而 Go 送 0.01。**这不是缺陷，是这条通道的形状**。
#:
#: 它落地的是哪一处缺失：Go 侧原来只有**取数**（`operator.go` 的
#: `OperatorStats.HPDrainPerSec`）没有**消费**——值到不了模拟器读的那份规格
#: （`wire.go::OperatorSpec`），`sim.go` 里也没有按秒扣干员血的那一步。
#: 现修成三段：`operators.go` 送键 → `traitDrainTick` 逐帧扣 → `DRAIN` 痕迹见证。
#:
#: ★ 反向守卫与它成对（见 `allowance_guards`）：**没登记的多键必须记为差异**，
#: 且这一行必须在真用例里**真的被多出来过**——否则它就是真回归的藏身处。
REGISTERED_EXTRA: tuple[tuple[str, str], ...] = (
    (r"^\.operators\[\d+\]\.hp_drain_per_sec$",
     "干员职业特性「自身生命会不断流失」的速率；Python 的 `_operator_spec` 不产出它"),
    (r"^\.operators\[\d+\]\.skill$",
     "技能槽（博士 2026-09-24 口径：计划里 `skill: 0` ＝ 默认技能＝技 1）；"
     "Python 那条路在槽号 0 上**不绑**技能，所以它没有这个键"),
    (r"^\.operators\[\d+\]\.active$",
     "同上：技能开启期间的数值快照。有 `skill` 才有它，两者同来同去"),
    (r"^\.operators\[\d+\]\.talent_panel_mods$",
     "**天赋折进面板的那三个比例**，Go 自己报出来的；判据靠它把两边还原到同一个量。"
     "Python 不折天赋，所以它没有这个键"),
    #: ---- 2026-09-25：天赋的**非面板**效果 ＋ `heals_on_skill` ----
    #:
    #: 与上面 `talent_panel_mods` 同一性质：**博士的 Go 侧口径**，Python 那一版
    #: 根本没有这条机制（`talenteffects.go` 是 2026-09-25 新写的，Python 侧不存在
    #: 对应实现），所以它一个都不送。四个量各自对应一条运行期痕迹
    #: （`TALSP` / `TALPROC` / `TALXHEAL` / `TALDODGE`，见 `tools/three_star_check.py`）。
    (r"^\.operators\[\d+\]\.talent_deploy_sp$",
     "天赋「快速技能使用」：部署后立即获得的技力。Python 无此机制"),
    (r"^\.operators\[\d+\]\.talent_proc_factor$",
     "天赋「要害瞄准·初级」：概率强化当次攻击的**期望倍率**。Python 无此机制"),
    (r"^\.operators\[\d+\]\.talent_extra_heal_prob$",
     "天赋「附加治疗」：额外治疗一名的概率。Python 无此机制"),
    (r"^\.operators\[\d+\]\.talent_dodge_on_heal$",
     "天赋「烟雾加装」：治疗友方后授出的物理闪避比例。Python 无此机制"),
    (r"^\.operators\[\d+\]\.talent_dodge_seconds$",
     "同上那条闪避的持续秒数（与上一条同来同去）"),
    (r"^\.operators\[\d+\]\.heals_on_skill$",
     "特性「技能可以治疗友方单位」（守护者那一族）：技能开启期间平A 变治疗。"
     "Python 只认「恢复友方单位生命」那一条，没有这一支"),
    #: ★ 2026-09-25 第二批：② 特性那两条**只在正文里**的（黑板是空的，Python 也没有这一支）。
    (r"^\.operators\[\d+\]\.air_priority$",
     "特性「优先攻击空中单位」（狙击·速射手）：选目标时飞行单位优先。Python 无此机制"),
    (r"^\.operators\[\d+\]\.attacks_all_blocked$",
     "特性「同时攻击阻挡的所有敌人」（泡普卡）：一次出手打挡住的全员。Python 无此机制"),
    #: ★ 2026-09-25 第三批：**天赋**正文里的选目标优先（史都华德／安德切尔）。
    (r"^\.operators\[\d+\]\.prefer_highest_def$",
     "天赋「铠甲突破」（史都华德）：选目标时防御力最高的优先。Python 无此机制"),
    (r"^\.operators\[\d+\]\.prefer_ranged$",
     "天赋「短板突破」（安德切尔）：选目标时使用远程武器的敌人优先。Python 无此机制"),
    #: ★ 2026-09-25 第四批：特性「攻击附带停顿」的**秒数**（梓兰）。
    (r"^\.operators\[\d+\]\.slow_on_hit_sec$",
     "特性「攻击附带停顿」的秒数（梓兰 凝滞师，特性黑板 sluggish）。"
     "减速比例是全局常数 80%（博士 2026-09-25 裁定），不随这一栏走；Python 无此机制"),
    #: ★ 2026-09-25 第五批：两条特性。
    (r"^\.operators\[\d+\]\.ranged_atk_scale$",
     "特性「可以进行远程攻击，但攻击力降低至 v」（领主那一族，月见夜）。"
     "判据是目标有没有被她挡住（博士 2026-09-25 裁定），不是格子几何；Python 无此机制"),
    (r"^\.operators\[\d+\]\.kill_cost_on_kill$",
     "特性「击杀敌人后获得 N 点部署费用」（冲锋手那一族，翎羽）。Python 无此机制"),
    #: ★ 2026-09-26：**同一条特性的后半句**（「撤退时返还初始部署费用」）。
    #: 它与上面那条是同族的**两个键**，而 `diff_paths` 是**逐路径**报的 ⇒ 必须各登记一次
    #: （只登记一个，另一个照样记出差异）。
    #: ⚠ **为什么到这一天**才暴露：在这之前**没有任何夹具部署过冲锋手**
    #: （24 份夹具的 `operators.retreat_refund_true` 实测恒为 0）⇒ 这个键一次都没被行使过，
    #: 是一条「没人走到」的登记缺口。新夹具 `plan-main-01-07-refund.json` 部署了三星翎羽，
    #: 它第一次出现，判据当场记出差异 —— **这正是判据在做它该做的事**（登记缺口被行使照出来）。
    (r"^\.operators\[\d+\]\.retreat_refund$",
     "特性「撤退时返还初始部署费用」（冲锋手那一族，翎羽）。Python 无此机制；"
     "行使见证见 `fixtures/plan-main-01-07-refund.json`（痕迹 `RETREAT … refund=8`）"),
    #: ★★ 2026-09-25 第六批：**撤退**。它是 Go 单方面扩的**顶层**键
    #: （见 `TOP_LEVEL_GO_ONLY`）——顶层键集那一道已经登记了，但**逐路径**这一道
    #: 还要再登记一次：`diff_paths` 会走进 `.retreats` 并按路径报「Go 多出来」。
    #: 独立复核 F3 抓到的正是「只改了顶层那一句、逐路径这一句没改」的后果。
    #: ⚠ 两条登记**指向同一份事实**（`rios-sim/specgo.go::specKeysGoOnly`），
    #: 三处都具名是**故意的**：少一处就是一条会记出差异的判据。
    (r"^\.retreats$",
     "撤退请求（时刻 ＋ 干员名）。博士 2026-09-25「你现在把撤退机制做了吧」⇒ "
     "Go 实现了撤退（`sim.go` 帧序 1c 执行），而 Python 侧仍把撤退整条拒跑"
     "（`spec.py:146-151`）⇒ 它永远不送这个键"),
    #: ★★ 2026-09-29 第七批：**同时部署上限**（第二个 Go 单方面的顶层键）。
    #: 项目记录 2026-09-29「编队中的 12 人依旧都可以上场，只要**同时在场**的部署位占用
    #: 不超过关卡上限即可（例：令的召唤物占用部署位）」⇒ 上限是运行期判据，
    #: 真值在模拟器（`sim.go` 部署那一支的具名拒）；Python 侧既没有这个键、
    #: 也没有这条判据。与 `retreats` 一样，**逐路径**这一道也要登记。
    (r"^\.mechanism_placeholders$",
     "当前方案未完成机制的具名占位；Go 不用近似结果替代完整建模，非空拒绝战斗判决"),
    (r"^\.operators\[\d+\]\.talent_proc_(probabilities|scales)$",
     "Go概率来源保全字段；只有端点且与倍率一致时才允许确定性结果"),
    (r"^\.operators\[\d+\]\.mechanism_placeholders$",
     "逐部署来源保全的未完成机制占位，含原始载荷，非全局能力目录"),
    (r"^\.deploy_limit$",
     "同时部署上限（`options.characterLimit`）。Go 在 `sim.go` 的部署那一支按它"
     "具名拒「部署位已满」；Python 侧没有这个键（且它的普通部署路径根本不判同时上限，"
     "只在召唤物那一路判 `allowance.simultaneous`）"),
)
REGISTERED_EXTRA_RX = tuple((re.compile(p), src) for p, src in REGISTERED_EXTRA)

#: **Go 多出来的「顶层」键**（与 `REGISTERED_EXTRA` 是两件事：那是**逐路径**的，
#: 这是**规格顶层**的）。现有两族，各一条：
#:
#:   · `retreats` —— 撤退请求。项目记录 2026-09-25「你现在把撤退机制做了吧」⇒
#:     Go 实现了撤退（规格多一个顶层键、`sim.go` 帧序 1c 执行、特性
#:     「撤退时返还初始部署费用」跟着兑现）；而 Python 侧仍然把撤退整条拒跑
#:     （`spec.py:146-151`）⇒ 它**永远不会**送这个键。
#:   · `deploy_limit` —— 同时部署上限（`options.characterLimit`）。项目记录 2026-09-29
#:     「编队中的 12 人依旧都可以上场，只要**同时在场**的部署位占用不超过关卡上限
#:     即可」⇒ 上限是**运行期**判据（占用随撤退／阵亡释放），Go 在部署那一支具名拒
#:     「部署位已满」；Python 侧没有这个键。
#:
#: ⚠ 与 `specgo.go::specKeysGoOnly` 是**同一份事实的两处落点**（那一侧给 Go 自己的
#: 反键守卫用，这一侧给跨源判据用）。两处都**具名**，且都必须配两侧守卫。
TOP_LEVEL_GO_ONLY: tuple[str, ...] = ("retreats", "deploy_limit", "mechanism_placeholders")
TOP_LEVEL_SEEN: dict = {}
TOP_LEVEL_FROM_PY: dict = {}

MISSING = "<缺>"

#: 「这一例里天赋面板倍率抬了哪几项」——给结论行印出来用（登记不等于不说）。
TALENT_LIFTED: dict[str, list[str]] = {}


def lift_talent_panel(py: dict, go: dict) -> tuple[dict, list[str]]:
    """把 Python 那一侧的干员面板**抬到 Go 的口径**再比。

    Go 从 2026-09-24 起把**天赋的面板倍率**折进了 `atk`／`def`／`max_hp`
    （`rios-sim/talentpanel.go`），而 Python 一个都不折——实测 212 / 460 位干员
    带这类天赋，所以这一处差值**必然**出现。

    做法：按 **Go 自己报出来的** `talent_panel_mods`（判据不猜、不手抄）把 Python 的值
    乘上去、按整数四舍五入（Go 的 `applyRounding` 也取整），再交给 `diff_paths` 去比
    ⇒ **这不是容差，是把两边还原到同一个量**。
    没有这一栏的干员原样不动；乘不上的（比例在而键不在）原样比、照旧可能记为差异。
    """
    ops = go.get("operators")
    py_ops = py.get("operators")
    if not isinstance(ops, list) or not isinstance(py_ops, list) or not py_ops:
        return py, []
    lifted: list[str] = []
    new_ops = []
    for i, po in enumerate(py_ops):
        if not isinstance(po, dict) or i >= len(ops) or not isinstance(ops[i], dict):
            new_ops.append(po)
            continue
        mods = ops[i].get("talent_panel_mods") or {}
        if not mods:
            new_ops.append(po)
            continue
        po = dict(po)
        for mk, tk in (("atk", "atk"), ("def", "def"), ("max_hp", "max_hp")):
            pct = float(mods.get(mk) or 0.0)
            v = po.get(tk)
            if pct and isinstance(v, (int, float)):
                po[tk] = float(round(v * (1.0 + pct)))
                lifted.append("%s+%.0f%%" % (tk, pct * 100.0))
        new_ops.append(po)
    out = dict(py)
    out["operators"] = new_ops
    return out, lifted


def lift_retreat_unsupported(py: dict, go: dict) -> tuple[dict, list[str]]:
    """把 Python 的 `unsupported` 里那条**撤退**理由摘掉再比。

    ★ 为什么：博士 2026-09-25「你现在把撤退机制做了吧」⇒ Go 侧实现了撤退
    （规格多一个顶层键 `retreats`、`sim.go` 帧序 1c 执行、特性
    「撤退时返还初始部署费用」跟着兑现），于是**不再把「撤退 ×N」当拒跑理由**；
    而参照实现（`ak_tactic/simgo/spec.py:146-151`）仍然报它。
    这不是「Go 少了什么」，是**Go 多做了一步**——判据这一侧要跟着改口径，
    否则会把「多做了」读成差异。

    ⚠ **只摘这一条**：正则锚死 `^撤退 ×\\d+$`，别的理由一条都不动。
    ⚠ 摘了几处**要报出来**（`RETREAT_LIFTED`），否则它就成了一次静默放宽。
    """
    if not isinstance(py, dict):
        return py, []
    uns = py.get("unsupported")
    if not isinstance(uns, list):
        return py, []
    keep = [u for u in uns if not (isinstance(u, str) and RETREAT_RX.match(u))]
    if len(keep) == len(uns):
        return py, []
    dropped = [u for u in uns if isinstance(u, str) and RETREAT_RX.match(u)]
    out = dict(py)
    out["unsupported"] = keep
    return out, dropped


RETREAT_RX = re.compile(r"^撤退 ×\d+$")

#: 「这一例里 Python 报了、Go 不再报的撤退理由」——给结论行印出来用（登记不等于不说）。
RETREAT_LIFTED: dict[str, list[str]] = {}


def diff_paths(a, b, p: str = "") -> list[tuple[str, object, object]]:
    """递归走两侧，只收**真差异**（`a != b`）。

    ⚠ 不用「整块 `!=`」：那样只能印出「这个键不同」，而 `30.0` 与 `30` 在 Python 里
    相等、`json.dumps` 的截断视图又长得不一样 —— 实测第一版就是这么把
    **一处真差异**埋进 2351 条噪声里的（类型噪声与真差异混在一张表）。这里按路径走，
    印的是 `路径 + repr(两侧值)`，一眼能分。
    """
    out: list[tuple[str, object, object]] = []
    if isinstance(a, dict) and isinstance(b, dict):
        for k in sorted(set(a) | set(b)):
            if k not in a:
                out.append((p + "." + k, MISSING, b[k]))
            elif k not in b:
                out.append((p + "." + k, a[k], MISSING))
            else:
                out += diff_paths(a[k], b[k], p + "." + k)
    elif isinstance(a, list) and isinstance(b, list):
        if len(a) != len(b):
            out.append((p + ".len", len(a), len(b)))
        for i, (x, y) in enumerate(zip(a, b)):
            out += diff_paths(x, y, "%s[%d]" % (p, i))
    elif a != b:
        out.append((p, a, b))
    return out


def canon_groups(spec: dict) -> list:
    """把 `mech_config.<farmland>.groups` 按「第一个格」排序，**返回排序前的原始次序**。

    ⚠ 这是本判据**唯一**的一处规范化，理由与 `check_mechspec_go.py` 同源：
    Python 的分组种子是 `todo.pop()`（从一个 `set` 里弹），次序由 CPython 集合布局
    决定——复刻不了、也不该复刻。**组内 `cells` 不归一化**（两侧都是 `sorted()`，
    必须逐位相同）；**其余每一张表都保持顺序敏感**（`spawns` / `deploys` /
    `operators` / `actual` / `severed` 的次序全是契约）。

    原始次序取回来是要当成**读数**印出来的：它是「这条规范化是必要的」的证据。
    """
    mc = spec.get("mech_config") or {}
    f = mc.get(FARMLAND_ID)
    if not isinstance(f, dict) or not f.get("groups"):
        return []
    before = [[list(c) for c in g["cells"]] for g in f["groups"]]
    f["groups"] = sorted(f["groups"], key=lambda g: [list(c) for c in g["cells"]])
    return before


def diff_one(py: dict, go: dict, name: str) -> tuple[list[str], dict, bool]:
    """逐**路径**比一份规格。返回 `(问题, 计数, 是否有雪)`。"""
    bad: list[str] = []
    cnt = {"registered_missing": 0, "registered_extra": 0, "compared_paths": 0}
    snow = SNOW_ID in (py.get("mechanisms") or [])
    #: ★ 口径变更登记（见 `lift_talent_panel`）：把 Python 那一侧抬到 Go 的天赋口径再比。
    py, _lifted = lift_talent_panel(py, go)
    if _lifted:
        TALENT_LIFTED[name] = _lifted
    #: ★★ 2026-09-25：**撤退**——Go 实现了它，于是不再把「撤退 ×N」当拒跑理由；
    #: Python 侧仍然报（`spec.py:146-151`）⇒ 把 Python 那一侧的**这一条**摘掉再比。
    #: ⚠ 只摘这一条（正则锚死 `^撤退 ×\d+$`），别的理由一条都不许跟着消失；
    #: 摘了几处要记下来印在结论里（`RETREAT_LIFTED`），免得变成静默放宽。
    py, _r = lift_retreat_unsupported(py, go)
    if _r:
        RETREAT_LIFTED[name] = _r
    #: ★★ 2026-09-25：**顶层键集不再是「相等」**——Go 单方面多了一个 `retreats`
    #: （博士「你现在把撤退机制做了吧」，撤退整条从拒跑变成实现）。
    #: 这一路原来只认「相等」，所以那笔改动**没被这道闸门保护到**（独立复核 F3 抓到）。
    #: 处置与 `REGISTERED_EXTRA` 同一个姿势：**具名**列出 Go 多出来的顶层键，
    #: 先从 Go 的键集里摘掉再比；摘掉的每一条都要**两侧守卫**（Go 真的送过它、
    #: Python 一次都没送过），见 `top_level_extra_guards`。
    go_extra = set(go) - set(py)
    unregistered = sorted(go_extra - set(TOP_LEVEL_GO_ONLY))
    if unregistered:
        bad.append("%s：Go 多出**没登记**的顶层键 %s\n      Go   %s\n      期望 %s"
                   % (name, unregistered, sorted(go), sorted(py)))
        return bad, cnt, snow
    for k in sorted(go_extra):
        cnt["registered_extra"] += 1
        TOP_LEVEL_SEEN[k] = TOP_LEVEL_SEEN.get(k, 0) + 1
        TOP_LEVEL_FROM_PY[k] = TOP_LEVEL_FROM_PY.get(k, 0) + (1 if k in py else 0)
    py_missing = sorted(set(py) - set(go))
    if py_missing:
        bad.append("%s：Go 少了顶层键 %s\n      期望 %s\n      Go   %s"
                   % (name, py_missing, sorted(py), sorted(go)))
        return bad, cnt, snow
    #: ⚠ 2026-09-23（第三十九批）：**这里原先有一段「有雪时按具名三项差放行」** ——
    #: 那时 Go 判不出雪（`mechanisms` 少一条、`mech_config` 少一个键、
    #: `goal_cells` 因门恒关而为空）。雪搬进 Go 之后那三项**必须逐字段相同**，
    #: 所以整段删掉：现在雪那一路与别的路**同一条判据**，不再有特例。
    #: 下面只剩一条**断言性的**计数用途：`snow` 用来数「带雪几例」，
    #: 免得「没有一份带雪」这种零行使的绿蒙混过去（见第五节）。
    for path, pv, gv in diff_paths(py, go):
        cnt["compared_paths"] += 1
        #: ★ 缺键与多键**分两栏**判：`gv is MISSING` ＝ Go 少了一个键；
        #: `pv is MISSING` ＝ Go 多了一个键。两张表各自要具名，且**各自配守卫**
        #: （`allowance_guards`），否则「已经有登记了」与「本来就登记过」长得一样。
        if gv is MISSING:
            hit = [src for rx, src in REGISTERED_RX if rx.match(path)]
            if hit:
                cnt["registered_missing"] += 1
                continue
        elif pv is MISSING:
            hit = [src for rx, src in REGISTERED_EXTRA_RX if rx.match(path)]
            if hit:
                cnt["registered_extra"] += 1
                continue
        bad.append("%s：路径 %s\n      期望 %s\n      Go   %s"
                   % (name, path, repr(pv)[:220], repr(gv)[:220]))
    return bad, cnt, snow


def check_slots(rec: dict, name: str, *, expect_plan: bool) -> list[str]:
    """`missing_keys` / `gated_keys` / `unported` 三槽的账。

    ⚠ `operators` 那一族来源条目**只在传了计划时**才该出现：空计划口径下
    `BuildOperatorsFor` 根本不被调用，那时要求它有 `operators:` 条目就是**判据错**
    （实测：B 口径 53 例全被这条误报）。
    """
    bad: list[str] = []
    if rec.get("missing_keys") != []:
        bad.append("%s：missing_keys 非空 %s —— 19 键没造齐"
                   % (name, rec.get("missing_keys")))
    if rec.get("gated_keys") != []:
        bad.append("%s：gated_keys 非空 %s —— 单一入口的两道门都该接上了"
                   % (name, rec.get("gated_keys")))
    #: `unported` 必须**并进来了**：各来源至少一条（合并静默为空是最坏的一种，
    #: 因为「没有未搬项」与「忘了并」长得一模一样）。
    #
    #: ★★ 2026-09-23（第三十九批）**按口径改了这一条**：`mechspec` 那一路（田地 ＋ 雪）
    #: 现在**有排程就全造得出来**，于是带计划的用例里 `mechspec:` **应当一条都没有**。
    #: 「至少一条」那条老规矩在这里会变成**假差异**。改成两条各自可判的：
    #:   · 带计划（有排程）⇒ `mechspec` 必须**零条**（全造得出来）；
    #:   · 不带计划（`mechspec` 命令那条口径）⇒ 必须**恰有雪那一条**（它确实做不到）。
    #: 这样「合并静默为空」照样盖得住：真静默丢时，前者会出现不该有的条目、
    #: 后者会少一条。
    unp = rec.get("unported") or []
    mech_entries = [u for u in unp if u.startswith("mechspec: ")]
    if expect_plan:
        if mech_entries:
            bad.append("%s：带计划的用例里 `mechspec` 还有未搬条目 %s —— "
                       "有排程时田地与雪都该造得出来" % (name, mech_entries))
    else:
        if len(mech_entries) != 1:
            bad.append("%s：不带计划的用例里 `mechspec` 的未搬条目应恰有 1 条"
                       "（雪），实得 %d 条：%s" % (name, len(mech_entries),
                                                  mech_entries))
    srcs = ["spawns", "unsupported"]
    for src in srcs:
        if not any(u.startswith(src + ": ") for u in unp):
            bad.append("%s：unported 里没有 %s 的来源条目（合并静默为空？）现得 %s"
                       % (name, src, json.dumps(unp, ensure_ascii=False)[:200]))
    #: ★★ **2026-09-24 又按口径改了一条**（与上面 `mechspec` 那次同一个理由）：
    #: `operators` 那一族现在**零 unported** —— Go 自己产出了 `skill` / `active`
    #: （`rios-sim/skillbind.go`），`OperatorUnported` 因此清空。
    #: 老规矩「每个来源至少一条」在这里变成**假差异**（实测 27 例全是这一条）。
    #: 改成两条各自可判的：
    #:   · 带计划 ⇒ `operators` 那族**必须零条**（全造得出来）；
    #:   · 不带计划 ⇒ 不要求它出现（那时 `BuildOperatorsFor` 根本没被调用）。
    #: ⚠ 「合并静默为空」并没有因此失去覆盖：它现在露在**19 键齐不齐**与**键集逐位比**
    #: 那两条上（真忘了并，`operators` 那族会出现不该有的条目 —— 即下面这条记为差异）。
    ops_entries = [u for u in unp if u.startswith("operators: ")]
    if expect_plan and ops_entries:
        bad.append("%s：带计划的用例里 `operators` 还有未搬条目 %s —— "
                   "Go 现在自己产出 skill／active，那一族应当零条"
                   % (name, ops_entries))
    #: 本入口自己那条：★ `goal_cells：` **已删**（第三十九批，雪搬进来之后那道门
    #: 会开、不再需要放行），所以这里只剩 `p3r_armed` 一条。
    for own in ("spawns[].p3r_armed：",):
        if not any(u.startswith(own) for u in unp):
            bad.append("%s：unported 里缺本入口自己的那条 %s" % (name, own))
    return bad


# ---------------------------------------------------------------- 反向守卫

MUTATIONS = ("改一个标量", "少一条 spawn", "operators 少一个", "mechanisms 少一个",
             "mech_config 挖空", "goal_cells 塞一格",
             "雪 interval 改一个数", "雪 ground 排序打乱")


def mutate(cases: list[dict], which: str):
    """注入做在**期望值**上（比较是纯函数，六处各自落在不同的键上）。"""
    out = copy.deepcopy(cases)
    for c in out:
        py = c["py"]
        if which == "改一个标量":
            py["life"] = py["life"] + 1
            return out
        if which == "少一条 spawn" and py.get("spawns"):
            py["spawns"] = py["spawns"][:-1]
            return out
        if which == "operators 少一个" and py.get("operators"):
            py["operators"] = py["operators"][:-1]
            return out
        if which == "mechanisms 少一个" and py.get("mechanisms"):
            py["mechanisms"] = py["mechanisms"][:-1]
            return out
        if which == "mech_config 挖空" and py.get("mech_config"):
            py["mech_config"] = {}
            return out
        if which == "goal_cells 塞一格" and not py.get("goal_cells"):
            py["goal_cells"] = [[0, 0]]
            return out
        #: ★ 第三十九批：**雪那一支**的两处注入（PM 指定）。
        #: ① 改一个数：`interval` 是「每几秒铺一层」，逐字段比必须看见它；
        #: ② 排序打乱：`ground` 的顺序是**硬约束**（扩散上限先被谁占掉）——
        #:    它被打乱而判据没记出差异的话，「顺序一致」这句话就没人证过。
        if which.startswith("雪 "):
            cfg = (py.get("mech_config") or {}).get(SNOW_ID)
            if not cfg or not cfg.get("fields"):
                continue
            f0 = cfg["fields"][0]
            if which == "雪 interval 改一个数":
                f0["interval"] = float(f0.get("interval", 0.0)) + 1.0
                return out
            if which == "雪 ground 排序打乱" and f0.get("ground"):
                f0["ground"] = list(reversed(f0["ground"]))
                return out
            continue
    return out


def add_case(cases: list[dict], name: str, py: dict, rec: dict,
             *, expect_plan: bool) -> None:
    """收一条可比用例：**先规范化那一个字段**，再把「原始次序是否不同」记成读数。"""
    gospec = rec["spec"]
    py_before = canon_groups(py)
    go_before = canon_groups(gospec)
    cases.append({"name": name, "py": py, "go": rec, "expect_plan": expect_plan,
                  "groups_order_diff": bool(py_before) and py_before != go_before})


def freeze_reachability(cases: list[dict], lv_map: dict) -> tuple[list[str], dict]:
    """`freeze` 缺省值的**现算可达性** —— 与 `p3r_reachable` 同一条规矩。

    ⚠ `lv_map`（夹具名 → 关卡号）是**参数**：它只有 Python 侧算得出来，冻结档
    读的是冻的那一份（`("consts", "A_fixture_levels")`）—— 本函数自己**不 import
    `ak_tactic`**，冻的是参数不是宾语。

    三件事都要真做，缺一条这段就是零信息量的绿：

      ① **缺省面**：**不送** `freeze` 时产物里 `snow.field.freeze` 必须是 `true`
         （与权威的默认值同值）；
      ② **正对照**：**送** `freeze: false` 必须**翻成 false** —— 没有这一条，
         「缺省 true」可能只是**参数根本没被读**（那种绿最像真的）；
      ③ **仓库面**：`git grep -n snow_freeze -- fixtures data tools` 在**排除本文件**
         之后必须**零命中**（rc=1）。有人在夹具/工具里真送 `snow_freeze`，
         这条缺省就得重新证明。
         ⚠ 排除本文件是**必须的**：判据自己的正文里就有这四个字（上面这两行、
         以及下面那条 `git grep` 的实参）—— 不排除的话它**扫到自己**、
         永远命中，那条断言就成了恒假差异。本仓为此记过一条：
         「在文档里写名字去证明『它不在仓库里』会自指」（`9d74eab8`）。
    """
    import subprocess

    bad: list[str] = []
    cov = {"snow_cases": 0, "default_true": 0, "flip_false": 0, "scan_hits": 0,
           "scan_excluded": 0}
    snow = [c for c in cases if SNOW_ID in (c["py"].get("mechanisms") or [])]
    cov["snow_cases"] = len(snow)
    if not snow:
        bad.append("没有一份带雪的用例 —— `freeze` 这条**无从取证**（要么雪没造出来，"
                   "要么 24 份里真的没雪，两种都要看）")
        return bad, cov
    #: ③ 仓库面：用 `git grep`（快且只扫在库文件；`data/` 很大不能 rglob）。
    #: ⚠ **排除本文件**，原因见 docstring 的 ③（不排除就是自指、恒假差异）。
    self_rel = str(Path(__file__).resolve().relative_to(ROOT)).replace("\\", "/")
    p = subprocess.run(["git", "-C", str(ROOT), "grep", "-n", "snow_freeze",
                        "--", "fixtures", "data", "tools"],
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    hits = []
    for ln in p.stdout.decode("utf-8", "replace").splitlines():
        f = ln.split(":", 1)[0].replace("\\", "/")
        if f == self_rel:
            cov["scan_excluded"] += 1
            continue
        hits.append(ln)
    if hits:
        cov["scan_hits"] = len(hits)
        bad.append("仓库里有 %d 处真的写了 `snow_freeze`（取证范围：fixtures/ data/ "
                   "tools/，**已排除本判据自己** %d 处）——缺省 true 这条要重证：\n      %s"
                   % (cov["scan_hits"], cov["scan_excluded"],
                      "\n      ".join(hits)[:400]))
    #: ① ② 现读两次产物（同一关同一计划，只差一个 `freeze`）。
    #: ⚠ 用例名带口径前缀（`A hsex8_max.json`／`C …`）——**取末段**当夹具名，
    #: 别直接拿它去查表（第一版就 `KeyError: 'A hsex8_max.json'`）。
    name = snow[0]["name"].split()[-1]
    if name not in lv_map:
        #: ★ 具名失败，不猜：冻结档的判定参数键里没有它 ⇒ 这一段的宾语不见了。
        bad.append("冻结档的判定参数键里没有这份夹具的关卡号（%s）—— "
                   "`§六·b` 无从取证" % name)
        return bad, cov
    for tag, extra, want, key in (("不送 freeze", {}, True, "default_true"),
                                  ("送 freeze=false", {"freeze": False}, False,
                                   "flip_false")):
        ok, resp = go_buildspec_raw({"id": 1, "cmd": "buildspec",
                                     "level": lv_map[name],
                                     "spec": {"plan": str(FIXDIR / name),
                                              "roster": ROSTER_FIX,
                                              "allow_devices": True, **extra}})
        if not ok:
            bad.append("%s：buildspec 失败 %s" % (tag, resp.get("error")))
            continue
        got = (((resp["build_spec"]["spec"].get("mech_config") or {})
                .get(SNOW_ID) or {}).get("freeze"))
        if got is not want:
            if key == "flip_false":
                bad.append("%s：`freeze` 送 false 却没翻（实得 %r）—— 参数**根本没被读**，"
                           "那条「缺省 true」的绿是假的" % (tag, got))
            else:
                bad.append("%s：`snow.field.freeze`=%r，应为 true（权威默认值）" % (tag, got))
        else:
            cov[key] = 1
        print("  %-18s（%s）→ freeze=%r %s" % (tag, name, got,
                                               "✓" if got is want else "✗"))
    return bad, cov


def compare(cases: list[dict]) -> tuple[list[str], dict]:
    problems: list[str] = []
    cov = {k: 0 for k in SPEC_KEYS}
    cov["_cases"] = 0
    cov["_snow_cases"] = 0
    cov["_registered_missing"] = 0
    cov["_registered_extra"] = 0
    cov["_groups_order_diff"] = 0
    for c in cases:
        cov["_cases"] += 1
        bad, cnt, snow = diff_one(c["py"], c["go"]["spec"], c["name"])
        problems += bad
        cov["_snow_cases"] += snow
        cov["_registered_missing"] += cnt["registered_missing"]
        cov["_registered_extra"] += cnt["registered_extra"]
        cov["_groups_order_diff"] += c.get("groups_order_diff", False)
        problems += check_slots(c["go"], c["name"], expect_plan=c["expect_plan"])
        for k in SPEC_KEYS:
            v = c["py"].get(k)
            if v not in (None, [], {}, "", 0, 0.0, False):
                cov[k] += 1
    return problems, cov


# ---------------------------------------------------------------- 主流程

def allowance_guards(cases: list[dict]) -> tuple[list[str], dict]:
    """`REGISTERED_MISSING` 这张表**两侧各配一条守卫**（它是个白名单，白名单必须有边界）。

    白名单的危险是**长成"谁都能往里加"的静默容差**。所以：

      · 反向：把一条**没登记**的缺键造出来（删掉 Go 侧的 `operators[0].max_hp`）
        ⇒ 必须记为差异。**它记不出差异，这张表就是一块万能挡板。**
      · 正向：**真用例里必须真的出现「登记过、也确实缺」的路径**，而且它**不**记为差异。

    ⚠ 正向那一条**改过一次**（2026-09-23，第三十八批）：原来写的是
    `pretend("operators[0].shield")` —— 那是个**空转守卫**：`shield` 当时在 Go 侧
    **本来就不存在**（未搬），「从 Go 的规格里删掉它」是**空操作** ⇒ 永远不记为差异
    ⇒ 守卫恒过，两边都没被证过。本文件自己的 docstring 早就写着「空转的守卫比
    没有守卫更坏」，这条正是那个形状。现在改成**要求证据存在**：
    登记表里至少要有一条路径在真用例里**真的**被用到，否则这条守卫记为差异
    （空表要么是过期了、要么是没人走 —— 两种都该看，不该绿）。
    """
    problems: list[str] = []
    cnt = {"registered_paths": {}, "registered_extra_paths": {},
           "unregistered_red": 0, "registered_green": 0,
           "registered_vacuous": 0, "registered_extra": 0,
           "unregistered_extra_red": 0, "registered_extra_green": 0}
    #: ① 报告：登记缺键**按路径分组**印出来（不让它变成看不见的一坨）。
    #: 条数**现算**，不写死（上一版这里的注释写着 86，那是 child 75 ＋ shield 11）。
    #: ★ 多键那一栏**同口径**再数一遍（两张表的方向不同，不许并成一个数）。
    for c in cases:
        py, go = c["py"], c["go"]["spec"]
        _, one, _snow = diff_one(py, go, c["name"])
        for path, pv, gv in diff_paths(py, go):
            if gv is MISSING and any(rx.match(path) for rx, _s in REGISTERED_RX):
                key = re.sub(r"\[\d+\]", "[]", path)
                cnt["registered_paths"][key] = cnt["registered_paths"].get(key, 0) + 1
            elif pv is MISSING and any(rx.match(path)
                                       for rx, _s in REGISTERED_EXTRA_RX):
                key = re.sub(r"\[\d+\]", "[]", path)
                cnt["registered_extra_paths"][key] = \
                    cnt["registered_extra_paths"].get(key, 0) + 1
    if not cases:
        return ["allowance 守卫：没有可比用例，无从取证"], cnt
    base = cases[0]

    def pretend(drop: str) -> bool:
        """在 Go 侧删掉一条路径末尾的键，看判据记不记出差异。返回「记出差异了」。"""
        bad, _c, _s = diff_one(base["py"], _deepdrop(base["go"]["spec"], drop),
                              base["name"])
        return bool(bad)

    if not _deepdrop(base["go"]["spec"], "operators[0].max_hp") != base["go"]["spec"]:
        problems.append("allowance 反向守卫：注入**没落到对象上**（那条路径不存在？）")
    elif pretend("operators[0].max_hp"):
        cnt["unregistered_red"] = 1
    else:
        problems.append("allowance 反向守卫不成立：造了一条**没登记**的缺键"
                        "（operators[0].max_hp）却没记为差异 —— 这张表成了万能挡板")
    #: 正向：**要证据**。`registered_paths` 是从真用例的 diff 里数出来的，
    #: 它非空才说明这张表**真的被走到过**（而不是空转或过期）。
    #: ★ 本批清空之后这条反向来写：**表必须空**（空表 = 任何缺键都记为差异）。
    #: 谁要往里加一行，就得同时说明「它在哪一例里真的被缺到了」——只加正则不加
    #: 证据，这条守卫会记出差异。
    if REGISTERED_MISSING:
        cnt["registered_vacuous"] = 1
        problems.append("allowance 表非空（%d 条），但 80 个用例里被走到的只有 %s "
                        "—— 每一行都必须能指着「它真被缺到的那一例」，否则它就是"
                        "真回归的藏身处。本批已清空：child 与 shield 都搬进 Go 了"
                        % (len(REGISTERED_MISSING), sorted(cnt["registered_paths"]) or "无"))
    else:
        cnt["registered_green"] = 1

    #: ---- ② `REGISTERED_EXTRA`（**方向相反**：Go 多出来的键）的两侧守卫 ----
    #: 与缺键那张表同一条纪律，但**不能共用**：一类是「Go 少了一条路」，
    #: 一类是「这条通道是 Go 独有」，判词与守卫都不是同一件事。
    #:   · 反向：往**活 Go 的规格**里塞一条**没登记**的多键（`operators[0]` 上
    #:     一个不存在的字段）⇒ 必须记为差异。记不出差异，这张表就是万能挡板。
    #:   · 正向：这一行必须在真用例里**真的被多出来过**（`registered_extra > 0`），
    #:     否则它是一张没人走的放行表——真回归最好的藏身处。
    probe = "operators[0].__unregistered_extra_probe__"
    injected = _deepput(base["go"]["spec"], probe, 1)
    if injected == base["go"]["spec"]:
        problems.append("extra 反向守卫：注入**没落到对象上**（那条路径不存在？）")
    elif bool(diff_one(base["py"], injected, base["name"])[0]):
        cnt["unregistered_extra_red"] = 1
    else:
        problems.append("extra 反向守卫不成立：造了一条**没登记**的 Go 多键"
                        "（%s）却没记为差异 —— 这张表成了万能挡板" % probe)
    if REGISTERED_EXTRA:
        cnt["registered_extra"] = sum(cnt["registered_extra_paths"].values())
        if cnt["registered_extra"] <= 0:
            problems.append("EXTRA 表非空（%d 条），但 %d 个用例里**一次都没被走到**"
                            "（分组计数 %s）—— 每一行都必须能指着「它真被多出来的"
                            "那一例」，否则它就是真回归的藏身处"
                            % (len(REGISTERED_EXTRA), len(cases),
                               sorted(cnt["registered_extra_paths"]) or "无"))
        else:
            cnt["registered_extra_green"] = 1
    return problems, cnt


def _deepdrop(obj, path: str):
    """按 `a.b[0].c` 这种路径**深拷后**删掉末尾那个键（不动原对象）。"""
    import copy as _copy
    node = _copy.deepcopy(obj)
    cur = node
    parts = re.findall(r"[^.\[\]]+|\[\d+\]", path)
    for step in parts[:-1]:
        cur = cur[int(step[1:-1])] if step.startswith("[") else cur[step]
    last = parts[-1]
    if last.startswith("["):
        del cur[int(last[1:-1])]
    else:
        cur.pop(last, None)
    return node


def _deepput(obj, path: str, value):
    """按 `a.b[0].c` 这种路径**深拷后**写入末尾那个键（不动原对象）。

    与 `_deepdrop` 同族、同路径语法：一个删一个写。反向守卫要用它造一条
    **没登记的多键**（`REGISTERED_EXTRA` 的反向那一侧）。
    """
    import copy as _copy
    node = _copy.deepcopy(obj)
    cur = node
    parts = re.findall(r"[^.\[\]]+|\[\d+\]", path)
    for step in parts[:-1]:
        cur = cur[int(step[1:-1])] if step.startswith("[") else cur[step]
    last = parts[-1]
    if last.startswith("["):
        cur[int(last[1:-1])] = value
    else:
        cur[last] = value
    return node


def main() -> int:
    G = GB.bind("单一入口", __file__)
    #: ★ **逐段声明覆盖面**（第四态「部分覆盖」的依据）。工具按 `class` 计数，
    #: 不按形容词：声明过的段里只要有一段不适用等值冻结，这一套就不进「跑通」的分子。
    G.sections(SECTIONS)
    mutate_mode = "--mutate" in sys.argv
    print("Go 侧仪器：%s" % GO_BIN)
    print("Python 侧权威：`simgo/spec.py::build_spec`（三个口径，见文件头）")

    try:
        from check_go_all import cached_levels
        levels = cached_levels()
    except Exception as e:                                       # noqa: BLE001
        raise SystemExit("取不到缓存关卡清单：%s" % e)

    # ============================================================ 问题集（都走通道）
    #: ★ 「**问哪些问题**」本身就是 Python 侧的产物：A 的**关卡号**只有
    #: `real_specs()` 算得出来（四星档 `#f#` 住在 id 上，不在显示代号上），
    #: C 的**计划原文**要一起带走才写得出发给 Go 的那份文件。只冻答案不冻问题，
    #: 冻结档要么当场响，要么有人「顺手」把查询集改小、分母静默缩水而零差异。
    live_a = fixture_records()
    fsha = {r["name"]: r["sha16"] for r in live_a}
    cov_a = G.coverage("A_plan", [(r["name"], r["sha16"]) for r in live_a])
    if G.mode == GB.CHECK:
        a_batch = G.expect(("query", "A_fixtures"), lambda: live_a)
        lv_map = G.expect(("consts", "A_fixture_levels"), lambda: {})
        covered_a = {tuple(x) for x in cov_a.covered}
        #: ⚠ 未覆盖的**不比**（对账里会具名）——猜＝自己写一份期望值。
        rows = [(r["name"], lv_map[r["name"]]) for r in a_batch
                if r["name"] in lv_map
                and (r["name"], fsha.get(r["name"], "")) in covered_a]
    else:
        if G.mode == GB.RECORD:
            G.expect(("query", "A_fixtures"), lambda: live_a)
            G.expect(("consts", "A_fixture_levels"), lambda: _a_lv_map())
        lv_map = _a_lv_map()
        rows = [(r[0], r[3]) for r in _a_batch()]

    #: B 的批次身份＝「关卡 id ＋ 缓存文件内容 sha16」两件：`cached_levels()` 只决定
    #: 「问哪些」，内容身份另算（数据侧算，冻结档也跑得动）。
    batch = GB.level_inputs(DATA, levels)
    #: 批次**记录**：`--check` 拿现读与它对账。★ 它**不参与判定**（内容身份住在**键**
    #: 里）⇒ 本套**不声明** `batch_consumed`，`--control` 的 P4 因此不适用（具名印出）。
    #: ⚠ 它的**值**还有第二个用处：记下「录基线时问过哪几个对象」，好让冻结档把
    #: 「录完才出现的新对象」与「录过、现在答不上来的对象」分开（见 B 那一圈）。
    q_b = G.expect(("query", "B_level_batch"), lambda: batch)
    asked_b = {(r["level"], r["sha16"]) for r in q_b}

    c_q = G.expect(("query", "C_plans"), lambda: _c_query())

    print("分母：A 计划口径 %d 份夹具；B 空计划口径 %d 关；C 计划侧合成 %d 例"
          % (len(rows), len(levels), len(c_q)))
    if not rows or not levels:
        print("★ 分母是 0 —— 判据瞎了，不给判定")
        return 1
    print()

    cases: list[dict] = []
    problems_early: list[str] = []
    tmp = Path(tempfile.mkdtemp(prefix="buildspec_"))

    # ---- A：24 份夹具（带计划）----
    #: A 的 plan 逐份不同 ⇒ 只能一份一条请求（B 那批共用空计划，可以批量）。
    #: ★ 期望值键自带**夹具内容 sha16**：夹具一改内容，键就配不上（由对账如实报出）。
    for name, lv in rows:
        want = G.expect(("A_plan", name, fsha.get(name, "")),
                        lambda n=name: _a_expect(n))
        if want["spec"] is None:
            raise SystemExit("生产规格抄不到（%s）：%s" % (name, want["why"]))
        ok, resp = go_buildspec_raw({
            "id": 1, "cmd": "buildspec", "level": lv,
            "spec": {"plan": str(FIXDIR / name), "roster": ROSTER_FIX,
                     "allow_devices": True}})
        if not ok:
            raise SystemExit("Go 回 error（%s）：%s" % (name, resp.get("error")))
        add_case(cases, "A %s" % name, want["spec"], resp["build_spec"],
                 expect_plan=True)

    # ---- B：缓存可达的关卡（空计划）----
    #: ⚠ 三态：**可比** / **具名拒跑** / 其它错。拒跑不是本判据的失败，
    #: 但必须**逐关具名**列出来——把它算进「比了 N 例」就是把没比的说成比了。
    #: ★ 对账里的「这一批问过的对象」＝**真的比得到的那些**：具名拒跑是**登记在案的
    #: 结局**，不是覆盖面的洞——把它算成「未覆盖」，这一套在冻结档就永久 rc=6，
    #: 那正是本仓记过的「永久假差异等于没有判据」。
    b_levels = [r["level"] for r in batch]
    b_sha = {r["level"]: r["sha16"] for r in batch}
    got_b = go_buildspec_batch(b_levels)
    n_refused = 0
    refused: list[str] = []
    cmp_b: list[tuple[str, dict]] = []
    for lv, (ok, resp) in zip(b_levels, got_b):
        if ok:
            cmp_b.append((lv, resp["build_spec"]))
            continue
        if is_named_refusal(resp):
            n_refused += 1
            refused.append(lv)
            continue
        if G.mode == GB.CHECK and (lv, b_sha[lv]) not in asked_b:
            #: ★ 录基线时**没问过**这个对象（缓存长大了、或那份内容换了）⇒ 判据对它
            #: **没有期望值**：既不比、也不记为差异。它的出现由下面的批次对账具名报出
            #: （rc=6 ＝「读数不可用、该重录」）。把它的 Go 应答当成**判据差异**，
            #: 就是本仓禁的「把两种因压成一个数」——下一个人会去查实现，而真因是
            #: 对象集变了。
            continue
        problems_early.append("B %s：Go 回了**非具名**的错误：%s"
                              % (lv, str(resp.get("error"))[:160]))
    cov_b = G.coverage("B_plan", [(lv, b_sha[lv]) for lv, _g in cmp_b])
    covered_b = {tuple(x) for x in cov_b.covered}
    for lv, gspec in cmp_b:
        if G.mode == GB.CHECK and (lv, b_sha[lv]) not in covered_b:
            #: ⚠ 未覆盖的**不比**（对账里会具名）——猜＝自己写一份期望值。
            continue
        add_case(cases, "B %s" % lv,
                 G.expect(("B_plan", lv, b_sha[lv]),
                          lambda lv=lv: py_from_stage(lv)),
                 gspec, expect_plan=False)

    #: ★ 那四项静默默认值的**唯一痕迹**：`py_from_stage` 在 B 那一圈里逐关累加，
    #: 累完就地**冻住**（口径见 `_fsd_snapshot` 的 docstring）。
    fsd = G.expect(("from_stage_defaults",), _fsd_snapshot)

    # ---- C：计划侧合成 ----
    for label, raw, c_sha in c_q:
        p = tmp / ("plan_%s.json" % label.split()[0])
        p.write_text(json.dumps(raw, ensure_ascii=False, indent=1), encoding="utf-8")
        want = G.expect(("C_plan", label, c_sha),
                        lambda raw=raw: _c_capture(raw))
        if want["spec"] is None:
            raise SystemExit("合成计划抄不到（%s）：%s" % (label, want["why"]))
        ok, resp = go_buildspec_raw({
            "id": 1, "cmd": "buildspec", "level": str(raw["stage"]),
            "spec": {"plan": str(p), "roster": ROSTER_FIX,
                     "allow_devices": True}})
        if not ok:
            raise SystemExit("Go 回 error（%s）：%s" % (label, resp.get("error")))
        add_case(cases, "C %s" % label, want["spec"], resp["build_spec"],
                 expect_plan=True)

    print("一 · 三种结局（分母现算：不把「拒跑」算进「比了」）")
    print("  A 计划口径 %d 例：全部可比（实测 24/24）" % len(rows))
    print("  B 空计划口径 %d 关：可比 %d ＋ 具名拒跑 %d %s"
          % (len(b_levels), len(b_levels) - n_refused, n_refused, refused))
    print("  C 计划侧合成 %d 例" % len(c_q))
    print("  可比合计 %d 例" % len(cases))
    print()
    print("二 · 逐用例逐路径对拍（%d 例）" % len(cases))
    problems, cov = compare(cases)
    problems = problems_early + problems
    print("  带雪（**已逐字段比**）%d 例；已登记缺键 %d 处；已登记多键 %d 处；"
          "groups 原始次序不同的用例 %d 例（那一处已按格集合口径规范化，见 canon_groups）"
          % (cov["_snow_cases"], cov["_registered_missing"], cov["_registered_extra"],
             cov["_groups_order_diff"]))
    #: ★ Python 侧那处静默默认值的**规模与样例**（现算）——不印出来，下一个人
    #: 会以为 B 口径测的就是生产路径。
    print("  ⚠ `SpecInputs.from_stage` 的 fps／speed_scale／ranged_enemies／enemy_windup"
          " 四项**静默落默认**（它用 getattr 读一个 dict），本判据就地补回真实值："
          "%d / %d 关受影响 %s" % (fsd["n"], len(b_levels), fsd["fields"]))
    if fsd["sample"]:
        print("     样例：%s" % fsd["sample"])
    #: 白名单两侧的守卫 ＋ 逐条（按路径分组）报告。
    aguard, acnt = allowance_guards(cases)
    problems += aguard
    print("  REGISTERED_MISSING 逐路径分组（%d 条）:" % len(acnt["registered_paths"]))
    for path, n in sorted(acnt["registered_paths"].items()):
        print("    %-52s %d 处" % (path, n))
    print("    两侧守卫：没登记的缺键记为差异=%s、登记过的缺键不记为差异=%s"
          % ("✓" if acnt["unregistered_red"] else "✗",
             "✓" if acnt["registered_green"] else "✗"))
    #: ★ 多键那一栏**分开印**（方向不同，不许并成一个数）：
    #: 它是「这条通道 Go 独有」，不是「Go 缺了一条路」。
    print("  REGISTERED_EXTRA（**Go 多出来的键**）逐路径分组（%d 条）:"
          % len(acnt["registered_extra_paths"]))
    for path, n in sorted(acnt["registered_extra_paths"].items()):
        print("    %-52s %d 处" % (path, n))
    print("    两侧守卫：没登记的多键记为差异=%s、登记过的多键真被多出来过=%s"
          % ("✓" if acnt["unregistered_extra_red"] else "✗",
             "✓" if acnt["registered_extra_green"] else "✗"))
    print()

    print("三 · 覆盖率（19 个键逐个：有几例非空）")
    empty: list[str] = []
    for k in SPEC_KEYS:
        n = cov[k]
        if n == 0 and k not in EMPTY_REGISTRY:
            empty.append(k)
        print("  %s %-14s %d 例非空%s" % ("✓" if n else "✗", k, n,
                                          "" if n else "  ← 全空，须登记"))
    for k, why in EMPTY_REGISTRY.items():
        print("  登记 %-14s 全空：%s" % (k, why))
    if empty:
        problems.append("这些键在全部用例里都为空，而『一致』只是两边都为空的空洞相等：%s"
                        % empty)
    print()

    print("四 · 账（missing_keys / gated_keys / unported）")
    n_missing = sum(1 for c in cases if c["go"].get("missing_keys"))
    n_gated = sum(1 for c in cases if c["go"].get("gated_keys"))
    print("  missing_keys 非空的用例 %d / %d" % (n_missing, len(cases)))
    print("  gated_keys  非空的用例 %d / %d" % (n_gated, len(cases)))
    print()

    print("五 · 契约：不认识的 spec 键必须具名失败")
    ok, resp = go_buildspec_raw({"id": 1, "cmd": "buildspec", "level": levels[0],
                                 "spec": {"plans": "x"}})
    if ok:
        problems.append("拼错的键（plans）被静默忽略 —— 会造出一份内容全空的规格"
                        "而看不出错")
    elif "plans" not in str(resp.get("error", "")):
        problems.append("失败信息没点到那个键：%r" % resp.get("error"))
    else:
        print("  D1 传 plans（拼错）→ 具名失败 ✓")

    print()
    print("六 · 仪器的 p3r 可达性（现算；非 0 即记差异）")
    #: ★ 那条可达性是**只有 Python 侧算得出来**的读数（`make_total_attack` 的宾语），
    #: 非冻结档现算、冻结档读冻的那份 —— 它的输入集就是 B 那批缓存关卡，
    #: 那一批变了由上面的批次对账具名报出。
    n_p3r = G.expect(("p3r_reachable",), lambda: p3r_reachable(levels))
    print("  缓存 %d 关里 total_attack 非 None 的：%d" % (len(levels), n_p3r))
    if n_p3r:
        problems.append("有 %d 关带 total_attack —— 单一入口必须改成收 p3r_armed 输入"
                        "（现在恒传 false）" % n_p3r)

    print()
    print("六·b · 积雪的 `freeze` 缺省值可达性（现算；三件都要真做）")
    fbad, fcov = freeze_reachability(cases, lv_map)
    problems += fbad
    for m in fbad:
        print("  ✗ %s" % m)
    print("  分母：带雪用例 %d 份；缺省 true=%d；送 false 会翻=%d；"
          "仓库面 `snow_freeze` 命中 %d 处"
          % (fcov["snow_cases"], fcov["default_true"], fcov["flip_false"],
             fcov["scan_hits"]))

    if mutate_mode:
        print()
        print("七 · 反向守卫（每处注入都要独立记为差异）")
        if problems:
            print("★ 基线本身不干净 ⇒ 反向守卫无从成立")
            return 1
        bad_guard = 0
        for which in MUTATIONS:
            m = mutate(cases, which)
            if m == cases:
                print("  ✗ 注入「%s」**没有落到任何对象上**（空转）" % which)
                bad_guard += 1
                continue
            mp, _c = compare(m)
            ok2 = bool(mp)
            if not ok2:
                bad_guard += 1
            print("  %s 注入「%s」→ %s"
                  % ("✓" if ok2 else "✗", which, "记为差异" if ok2 else "没记出差异（守卫未成立）"))
        if bad_guard:
            print("★ %d / %d 处注入没记为差异或空转" % (bad_guard, len(MUTATIONS)))
            return 1
        print("  反向守卫成立：%d / %d 处注入都记为差异" % (len(MUTATIONS), len(MUTATIONS)))
        return 0

    #: ★ **先给这一跑定性**：工具（`freeze_baseline.named_reason`）认「输出里第一句 ★
    #: 且提到冻结基线的行」当这一套的原因，而下面那行通道读数正是这种行——不先定性，
    #: 它会把「判据差异」或「该重录」读成同一句话（那正是两个不同的意思压成一个值，
    #: 本仓记过的那类假信号）。
    if problems:
        print("★ 这一跑是**判据差异**（rc=1，%d 处不一致）：宾语是活 Go 的应答，"
              "与通道、与对象集对账都无关（那两者各有自己的码与具名消息）"
              % len(problems))
        print()
    elif G.mode == GB.CHECK and not (cov_a.ok and cov_b.ok):
        print("★ 这一跑是**通道自己的 6**（rc=6）：录的是哪一批对象变了 ⇒ 这读数不可用、"
              "该重录；它与「Go 漂移了」那条判据差异分开（对账明细见下）")
        print()

    #: 通道自己的读数：record 档「收下 N 个期望值」／check 档「取期望值 N 次全部命中
    #: 冻的那份，零次吃 Python」。★ 这一行是「这一套真的走通道了吗」的现场证据。
    _sum = GB.channel_summary()
    if _sum:
        print(_sum)
        print()

    #: ★ **输入批次对账**：只在冻结档、且两边对不齐时印。它把两种因分开：
    #: 「对象集变了（多了／少了／换了内容）」是**读数不可用**（rc=6，该重录），
    #: 「Go 漂移了」才是判据差异（rc=1）——压成一个数，下一个人就无从处置。
    if G.mode == GB.CHECK and not (cov_a.ok and cov_b.ok):
        for _tag, _cov, _n in (("A_plan", cov_a, len(live_a)),
                               ("B_plan", cov_b, len(batch))):
            if _cov.ok:
                continue
            print(_cov.report(_tag, _n))
            _ex = {g[0] for g in _cov.extra}
            _ms = {g[0] for g in _cov.missing}
            _chg, _add, _gone = sorted(_ex & _ms), sorted(_ex - _ms), sorted(_ms - _ex)
            if _chg:
                print("  · ★ **内容变了**（同一个对象的内容 sha 变了，%d 个）：%s"
                      % (len(_chg), "、".join(_chg[:8])))
            if _add:
                print("  · **对象集变了**（新增、基线里没有，%d 个）：%s"
                      % (len(_add), "、".join(_add[:8])))
            if _gone:
                print("  · **对象集变了**（这次没问、但冻着，%d 个）：%s"
                      % (len(_gone), "、".join(_gone[:8])))
        print()

    if problems:
        print("★ %d 处不一致：" % len(problems))
        for m in problems[:20]:
            print("  · %s" % m)
        if len(problems) > 20:
            print("  · …（另有 %d 条）" % (len(problems) - 20))
        print("结论：单一入口对拍**与 Python 有差异**（%d 处）" % len(problems))
        return 1
    if G.mode != GB.CHECK:
        #: ⚠ 默认档这一档「一致」的宾语是**现算的 Python 期望值**，不是冻的那份：
        #: 不许把它印成「与冻结的基线一致」——本档没有冻的那份，那句话是恒等的、
        #: 零信息量（本仓记过的那类假信号）。
        print("⊘ 默认档不适用「与冻结的基线一致」这一句：本档没有冻的那份，"
              "期望值现取自 Python（这一跑只用来录基线）")
    #: ★ **结论行带上覆盖面**：读这一行的人当场就知道这一档没覆盖哪几段，
    #: 不用另外去跑 `--status`。
    print("结论：%d 例逐路径一致（A 计划 %d ＋ B 空计划 %d ＋ C 合成 %d）；"
          "带雪 %d 例已逐字段比；已登记缺键 %d 处；已登记多键 %d 处；19 键全部造齐"
          "（missing_keys 空、gated_keys 空）；具名拒跑 %d 关（不计入可比分母）%s"
          % (len(cases), len(rows), len(b_levels) - n_refused, len(c_q),
             cov["_snow_cases"], cov["_registered_missing"],
             cov["_registered_extra"], n_refused,
             G.uncovered_sections_text()))
    if G.mode == GB.CHECK and not (cov_a.ok and cov_b.ok):
        #: 比过的部分一致，但**对象集/内容变了** ⇒ 读数不可用（rc=6），不是判据差异。
        return GB.RC_CHANNEL
    return 0


def p3r_reachable(levels: list[str]) -> int:
    """`total_attack is not None` 的关数（现算）——`p3r_armed` 那个输入的可达性。"""
    from ak_tactic.battle.sim import make_total_attack
    from ak_tactic.gamedata.stage import load_stage

    n = 0
    for lv in levels:
        try:
            if make_total_attack(load_stage(lv)) is not None:
                n += 1
        except Exception:                                        # noqa: BLE001
            continue
    return n


if __name__ == "__main__":
    raise SystemExit(main())
