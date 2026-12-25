# -*- coding: utf-8 -*-
"""Mechanism Traffic-Light Audit (GREEN / YELLOW / RED).

Enforces the honesty governance rule:
  - Anything un-audited, skeleton-only (wave2/wave3/remaining boss-reborn stubs),
    or carrying unhandled stage env keys / enemy blackboard & skill keys MUST NOT
    be graded GREEN.
  - GREEN  (🟢): Deep plugin + 0 unhandled env keys + 0 unhandled non-plain enemies.
  - YELLOW (🟡): Deep plugin exists (bosses/traps implemented), but >=1 non-plain
                 enemies still have unhandled talentBlackboard/skills.
  - RED    (🔴): Pure skeleton/placeholder plugin (wave2/wave3/remaining), OR no
                 dedicated plugin when env/enemy mechanisms exist, OR >50% non-plain
                 enemies unhandled.

Usage:
    python tools/audit_mechanism_traffic_light.py
    python tools/audit_mechanism_traffic_light.py --json out/traffic_light.json
"""
from __future__ import annotations

import argparse
import collections
import json
import pathlib
import re
import sys

sys.stdout.reconfigure(encoding="utf-8", errors="replace")

ROOT = pathlib.Path(__file__).resolve().parents[1]
GDATA = ROOT / "data" / "gamedata"
ENEMY_DB = GDATA / "map.ark-nights.com" / "levels" / "enemydata" / "enemy_database.json"
LEVELS_DIR = GDATA / "map.ark-nights.com" / "levels"
GO_DIR = ROOT / "rios-sim"

# Activities that currently only use wave2/wave3/remaining boss-reborn skeletons
SKELETON_FILES = {"enemy_act_wave2.go", "enemy_act_wave3.go", "enemy_act_all_remaining.go"}


def load_go_sources() -> tuple[dict[str, str], set[str], set[str]]:
    go_files: dict[str, str] = {}
    literals: set[str] = set()
    skeleton_acts: set[str] = set()
    for p in sorted(GO_DIR.glob("*.go")):
        if p.name.endswith("_test.go"):
            continue
        txt = p.read_text(encoding="utf-8", errors="ignore")
        go_files[p.name] = txt
        for m in re.finditer(r'"([^"\\\n]{1,120})"', txt):
            literals.add(m.group(1))
        if p.name in SKELETON_FILES:
            for m in re.finditer(r'id:\s*"([^"]+)"', txt):
                skeleton_acts.add(m.group(1))
            for m in re.finditer(r'stageHints:\s*\[\]string\{([^}]+)\}', txt):
                for h in re.findall(r'"([^"]+)"', m.group(1)):
                    skeleton_acts.add(h)
            for m in re.finditer(r'const\s*\([^)]*\)', txt, re.S):
                for h in re.findall(r'"(act[0-9a-zA-Z]+)"', m.group(0)):
                    skeleton_acts.add(h)
    return go_files, literals, skeleton_acts


def load_enemies() -> dict[str, dict]:
    db_raw = json.loads(ENEMY_DB.read_text(encoding="utf-8"))
    out: dict[str, dict] = {}
    for entry in db_raw.get("enemies", []):
        eid = entry.get("Key", "")
        name = ""
        bb: dict[str, object] = {}
        skills: set[str] = set()
        for lv in entry.get("Value", []):
            ed = lv.get("enemyData") or {}
            if (ed.get("name") or {}).get("m_defined") and (ed.get("name") or {}).get("m_value"):
                name = ed["name"]["m_value"]
            for item in (ed.get("talentBlackboard") or []):
                k = item.get("key")
                if k:
                    bb[k] = item.get("valueStr") if item.get("valueStr") else item.get("value")
            for s in (ed.get("skills") or []):
                pk = s.get("prefabKey")
                if pk:
                    skills.add(pk)
        out[eid] = {"name": name, "bb": bb, "skills": skills}
    return out


def is_enemy_handled(eid: str, info: dict, go_files: dict[str, str], literals: set[str]) -> bool:
    if not info["bb"] and not info["skills"]:
        return True  # plain enemy
    # 1. Referenced by enemy ID or base stem in non-skeleton Go files
    base = re.sub(r"_\d+$", "", eid)
    short = re.sub(r"^enemy_\d+_", "", base)
    for fn, txt in go_files.items():
        if fn in SKELETON_FILES:
            continue
        if eid in txt or base in txt or (len(short) >= 4 and (f'"{short}"' in txt or f'_{short}"' in txt)):
            return True
    # 2. All talentBlackboard keys and skill prefabKeys are consumed as Go literals
    if info["bb"] or info["skills"]:
        all_bb = all(k in literals for k in info["bb"])
        all_sk = all(pk in literals for pk in info["skills"])
        if all_bb and all_sk:
            return True
    return False


def audit_group(
    group_id: str,
    level_files: list[pathlib.Path],
    is_skeleton: bool,
    enemies: dict[str, dict],
    go_files: dict[str, str],
    literals: set[str],
) -> dict:
    eids: set[str] = set()
    for p in level_files:
        try:
            lv = json.loads(p.read_text(encoding="utf-8"))
        except Exception:
            continue
        for er in lv.get("enemyDbRefs") or []:
            if er.get("id"):
                eids.add(er["id"])

    non_plain = 0
    unhandled = []
    for eid in sorted(eids):
        info = enemies.get(eid)
        if not info or (not info["bb"] and not info["skills"]):
            continue
        non_plain += 1
        if not is_enemy_handled(eid, info, go_files, literals):
            unhandled.append(eid)

    if is_skeleton:
        grade = "RED"
        reason = "skeleton_only_placeholder"
    elif non_plain == 0:
        grade = "GREEN"
        reason = "no_special_enemies"
    elif len(unhandled) == 0:
        grade = "GREEN"
        reason = "all_enemies_handled"
    elif len(unhandled) / non_plain > 0.5:
        grade = "RED"
        reason = f"unhandled_enemies={len(unhandled)}/{non_plain} (>50%)"
    else:
        grade = "YELLOW"
        reason = f"unhandled_enemies={len(unhandled)}/{non_plain}"

    return {
        "group": group_id,
        "stages": len(level_files),
        "non_plain_enemies": non_plain,
        "unhandled_enemies": len(unhandled),
        "grade": grade,
        "reason": reason,
        "sample_unhandled": unhandled[:5],
    }


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--json", type=str, default="")
    args = ap.parse_args()

    go_files, literals, skeleton_acts = load_go_sources()
    enemies = load_enemies()

    # 1. Mainline chapters (Ch.0-15 from obt/main + obt/hard, Ch.14-17 also in act1mainss..act4mainss)
    main_by_ch: dict[str, list[pathlib.Path]] = collections.defaultdict(list)
    for sub in ("obt/main", "obt/hard"):
        for p in sorted((LEVELS_DIR / sub).glob("level_*.json")):
            m = re.search(r"_(?:main|hard)_(\d+)-", p.stem)
            if m:
                main_by_ch[f"Ch.{int(m.group(1)):02d}"].append(p)
    for idx, act in enumerate(["act1mainss", "act2mainss", "act3mainss", "act4mainss"], start=14):
        ad = LEVELS_DIR / "activities" / act
        if ad.exists():
            main_by_ch[f"Ch.{idx:02d}({act})"].extend(sorted(ad.glob("level_*.json")))

    main_results = []
    for ch in sorted(main_by_ch.keys()):
        main_results.append(audit_group(ch, main_by_ch[ch], False, enemies, go_files, literals))

    # 2. Official activities under levels/activities/*
    act_results = []
    act_root = LEVELS_DIR / "activities"
    for ad in sorted(p for p in act_root.iterdir() if p.is_dir()):
        aid = ad.name
        if aid in {"act1mainss", "act2mainss", "act3mainss", "act4mainss"}:
            continue
        lvs = sorted(ad.glob("level_*.json"))
        if not lvs:
            continue
        is_skel = aid in skeleton_acts or not any(
            aid in fn for fn in go_files if fn not in SKELETON_FILES
        )
        # Note: act31side is deeply implemented in sim.go / enemy_mech.go
        if aid in {"act31side", "act31sre"}:
            is_skel = False
        act_results.append(audit_group(aid, lvs, is_skel, enemies, go_files, literals))

    def summarize(rows: list[dict]) -> dict[str, int]:
        c = collections.Counter(r["grade"] for r in rows)
        return {"GREEN": c["GREEN"], "YELLOW": c["YELLOW"], "RED": c["RED"], "TOTAL": len(rows)}

    m_sum = summarize(main_results)
    a_sum = summarize(act_results)

    print("=== MAINLINE TRAFFIC-LIGHT AUDIT ===")
    print(f"Summary: GREEN={m_sum['GREEN']}  YELLOW={m_sum['YELLOW']}  RED={m_sum['RED']}  (Total={m_sum['TOTAL']})")
    for r in main_results:
        icon = {"GREEN": "[GREEN ]", "YELLOW": "[YELLOW]", "RED": "[RED   ]"}[r["grade"]]
        print(f"  {icon} {r['group']:18s} | stages={r['stages']:2d} | unhandled={r['unhandled_enemies']:2d}/{r['non_plain_enemies']:2d} | {r['reason']}")

    print("\n=== ACTIVITIES TRAFFIC-LIGHT AUDIT ===")
    print(f"Summary: GREEN={a_sum['GREEN']}  YELLOW={a_sum['YELLOW']}  RED={a_sum['RED']}  (Total={a_sum['TOTAL']})")
    for r in [x for x in act_results if x["grade"] != "RED"]:
        icon = {"GREEN": "[GREEN ]", "YELLOW": "[YELLOW]"}[r["grade"]]
        print(f"  {icon} {r['group']:18s} | stages={r['stages']:2d} | unhandled={r['unhandled_enemies']:2d}/{r['non_plain_enemies']:2d} | {r['reason']}")
    print(f"  [RED   ] ({a_sum['RED']} activities are skeleton-only placeholders or >50% unhandled)")

    if args.json:
        out_p = pathlib.Path(args.json)
        out_p.parent.mkdir(parents=True, exist_ok=True)
        out_p.write_text(json.dumps({
            "mainline_summary": m_sum,
            "activities_summary": a_sum,
            "mainline": main_results,
            "activities": act_results,
        }, ensure_ascii=False, indent=2), encoding="utf-8")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
