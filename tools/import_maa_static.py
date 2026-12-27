"""Import ungrouped deploy-only MAA copilot files with explicit loadout defaults.

The source is a downloaded copilot JSON, or the response of /copilot/get/<id>.
No roster is read. The default assumes full trust and level 3 on a named
module unless its level is explicit. --minimum instead uses unlock floors. Fields that cannot be represented faithfully are rejected.
"""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess

SLOTS = {1: "X", 2: "Y", 3: "A", 4: "D", 5: "B"}
# These are favor points, not percentages. RIOS uses display trust / 2.
FAVOR = {0: 0, 2732: 25, 10070: 50}


def read(path):
    return json.loads(Path(path).read_text(encoding="utf-8-sig"))


def save(path, data):
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def phase(cond):
    return int(cond["phase"].removeprefix("PHASE_"))


def convert(source, characters, equipment, *, minimum=False):
    """Return a standalone plan plus separately auditable inferences."""
    if "data" in source and "content" in source["data"]:
        source = json.loads(source["data"]["content"])
    require(not source.get("groups"), "编组替换需要单独处理")
    stage = source["stage_name"]
    hard = re.fullmatch(r"hard_(\d+)-(\d+)", stage)
    if hard:
        stage = f"H{int(hard[1])}-{int(hard[2])}"
    opers = {op["name"]: op for op in source["opers"]}
    require(len(opers) == len(source["opers"]), "干员重名")
    plan = dict(stage=stage, deploys=[], skills=[], retreats=[])
    audit = dict(defaults="minimum" if minimum else "full", assumptions={}, expected_casts={})
    deployed = set()
    actions = source["actions"]
    require(actions, "缺少操作列表，须使用完整作业")
    for i, action in enumerate(actions):
        if action == {"type": "SpeedUp"}:
            continue
        if action == {"type": "SkillDaemon"} and i == len(actions)-1:
            continue
        require(action.get("type") == "Deploy" and set(action) ==
                {"type", "location", "direction", "name"}, f"不能无损转换操作 {i+1}")
        name = action["name"]
        require(name in opers and name not in deployed, f"缺少编队信息或重复部署 {name}")
        deployed.add(name)
        op = opers[name]
        require(not set(op) - {"name", "skill", "requirements", "skill_usage", "skill_times"},
                f"{name} 含未处理的干员字段")
        candidates = [(k, v) for k, v in characters.items()
                      if k.startswith("char_") and v["name"] == name]
        require(len(candidates) == 1, f"{name} 无法唯一匹配")
        char_id, char = candidates[0]
        r = op.get("requirements", {})
        require(not set(r) - {"elite", "level", "skill_level", "potentiality", "module", "module_level"},
                f"{name} 存在未处理的练度要求")
        sl = r.get("skill_level")
        require(type(sl) is int and 1 <= sl <= 10, f"{name} 技能等级未明确")
        slot = op["skill"]
        require(type(slot) is int and 1 <= slot <= len(char["skills"]), f"{name} 技能编号无效")
        ability = char["skills"][slot-1]
        unlock = [ability["unlockCond"]]
        if sl > 1:
            unlock.append(char["allSkillLvlup"][min(sl, 7)-2]["unlockCond"])
        if sl > 7:
            unlock.append(ability["levelUpCostCond"][sl-8]["unlockCond"])
        usage = op.get("skill_usage", 0)
        if usage == 2:
            # Haruka S2 is permanently active after cast two. Any other cap
            # needs a scheduler. Verify the actual cast count on every replay.
            require(char_id == "char_4202_haruka" and slot == 2 and op.get("skill_times") == 2,
                    f"{name} 限次开技暂不能无损转换")
            audit["expected_casts"][name] = 2
        else:
            require(usage in (0, 1) and "skill_times" not in op, f"{name} 开技策略无法转换")
        position, direction = action["location"], action["direction"]
        require(len(position) == 2 and all(type(n) is int and n >= 0 for n in position)
                and direction in ("Up", "Right", "Down", "Left"), f"{name} 部署坐标或朝向无效")
        d = dict(operator=name, skill=slot, position=position, direction=direction,
                 skill_level=sl, mastery=max(0, sl-7), auto_skill=usage != 0,
                 potential=r.get("potentiality", 1), trust=0 if minimum else 100)
        assumptions = {}
        mod = r.get("module", -1)
        if mod in (-1, 0):
            require(r.get("module_level", 0) in (-1, 0), f"{name} 指定了等级但缺少模组类型")
            if mod == -1:
                assumptions["module"] = "未指定，未装备"
        else:
            require(mod in SLOTS, f"{name} 未知模组类型")
            mods = [m for m in equipment.values() if m["charId"] == char_id
                    and m["typeName2"] == SLOTS[mod]]
            require(len(mods) == 1, f"{name} 模组无法唯一匹配")
            m = mods[0]
            level = r.get("module_level", 1 if minimum else 3)
            require(level in (1, 2, 3), f"{name} 模组等级无效")
            unlock.append(dict(phase=m["unlockEvolvePhase"], level=m["unlockLevel"]))
            favor = m["unlockFavors"][str(level)]
            require(favor in FAVOR, f"{name} 信赖阈值未校验")
            d.update(module=m["uniEquipId"], module_level=level, trust=max(d["trust"], FAVOR[favor]))
            if "module_level" not in r:
                assumptions["module_level"] = level
        elite = max(phase(c) for c in unlock)
        d["elite"] = r.get("elite", elite)
        require(elite <= d["elite"] < len(char["phases"]), f"{name} 精英阶段冲突")
        min_level = max([1] + [c["level"] for c in unlock if phase(c) == d["elite"]])
        d["level"] = r.get("level", min_level)
        require(min_level <= d["level"] <= char["phases"][d["elite"]]["maxLevel"],
                f"{name} 等级冲突")
        require(1 <= d["potential"] <= 6, f"{name} 潜能无效")
        for k, key in [("elite", "elite"), ("level", "level"), ("potentiality", "potential")]:
            if k not in r:
                assumptions[k] = d[key]
        assumptions["display_trust_percent"] = 2*d["trust"]
        audit["assumptions"][name] = assumptions
        plan["deploys"].append(d)
    require(deployed == set(opers), "存在未部署干员，可能涉及编队天赋")
    return plan, audit


def run(exe, plan, audit):
    request = dict(id=1, cmd="sim", level=plan["stage"],
                   spec=dict(plan=plan, allow_devices=True, allow_skills=True))
    result = subprocess.run([str(exe)], input=(json.dumps(request)+"\n").encode(),
                            stdout=subprocess.PIPE, check=True)
    ans = json.loads(result.stdout)
    require(ans.get("ok") and ans.get("status") == "complete" and not ans.get("unsupported"),
            f"模拟器拒绝或存在缺口 {ans.get('error')} {ans.get('unsupported')}")
    v = ans["verdict"]
    events = v["events"]
    counts = {n: sum(e["kind"] == "skill" and e["who"] == n for e in events)
              for n in audit["expected_casts"]}
    audit["actual_casts"] = counts
    audit["deployed_in_order"] = ([e["who"] for e in events if e["kind"] == "deploy"]
                                  == [d["operator"] for d in plan["deploys"]])
    audit["replayed_all"] = (counts == audit["expected_casts"] and audit["deployed_in_order"]
                             and not v["deploy_rejected"] and not v["cost_denied"])
    return ans


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--data", type=Path, default=os.environ.get("RIOS_DATA"))
    parser.add_argument("--sim", type=Path)
    parser.add_argument("--minimum", action="store_true",
                        help="把未注明的模组等级和信赖降至解锁下限，供对照回放")
    args = parser.parse_args()
    if not args.data:
        parser.error("需要 RIOS_DATA 或 --data")
    excel = args.data / "raw.githubusercontent.com" / "excel"
    plan, audit = convert(read(args.source), read(excel/"character_table.json"),
                          read(excel/"uniequip_table.json")["equipDict"], minimum=args.minimum)
    args.out.mkdir(parents=True, exist_ok=True)
    save(args.out/"plan.json", plan)
    if args.sim:
        ans = run(args.sim, plan, audit)
        save(args.out/"replay.json", ans)
        v = ans["verdict"]
        print(plan["stage"], "kills", v["kills"], "life", v["life"], "leaks", v["leak_events"],
              "all actions executed", audit["replayed_all"])
    save(args.out/"requirements.json", audit)


if __name__ == "__main__":
    main()
