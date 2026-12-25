#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
tools/build_stages_act55side.py:
构建《时间啊，向前！》（act55side，代号 TL）全 35 个战斗难度档位数据包：
- TL-TR-1 (act55side_tr01, NORMAL)
- TL-1 .. TL-10 (act55side_01 .. 10, NORMAL)
- TL-EX-1 .. TL-EX-8 (act55side_ex01 .. ex08, NORMAL + FOUR_STAR)
- TL-S-1 .. TL-S-4 (act55side_s01 .. s04, NORMAL + FOUR_STAR, level_act55side_sub-1-1 .. 1-4)
输出到 data/stages_act55side.sqlite
"""

import json
import pathlib
import re
import sqlite3
import sys

# 官方关卡中文名称映射（依据 gamedata stage_table.json 官方数据）
OFFICIAL_NAMES = {
    "act55side_tr01": "战争的艺术",
    "act55side_01": "庸俗的实践",
    "act55side_02": "孑遗的道路",
    "act55side_03": "苦难的历程",
    "act55side_04": "刻板的争论",
    "act55side_05": "轰鸣的沉默",
    "act55side_06": "元音的长度",
    "act55side_07": "滚烫的双眸",
    "act55side_08": "潮湿的火焰",
    "act55side_09": "自由的黄昏",
    "act55side_10": "活着的重量",
    "act55side_ex01": "致我的陛下……",
    "act55side_ex02": "致拉·尼·苏沃林",
    "act55side_ex03": "致马特维",
    "act55side_ex04": "致谢尔戈·卡拉泽",
    "act55side_ex05": "致雷尔金",
    "act55side_ex06": "致雷德先生",
    "act55side_ex07": "致瓦伊凡小姑娘",
    "act55side_ex08": "致……",
    "act55side_s01": "雪辙",
    "act55side_s02": "霜解",
    "act55side_s03": "日暖",
    "act55side_s04": "汛潮",
}

STAGES_CONFIG = [
    ("act55side_tr01", "TL-TR-1", "NORMAL", "level_act55side_tr01"),
    ("act55side_01", "TL-1", "NORMAL", "level_act55side_01"),
    ("act55side_02", "TL-2", "NORMAL", "level_act55side_02"),
    ("act55side_03", "TL-3", "NORMAL", "level_act55side_03"),
    ("act55side_04", "TL-4", "NORMAL", "level_act55side_04"),
    ("act55side_05", "TL-5", "NORMAL", "level_act55side_05"),
    ("act55side_06", "TL-6", "NORMAL", "level_act55side_06"),
    ("act55side_07", "TL-7", "NORMAL", "level_act55side_07"),
    ("act55side_08", "TL-8", "NORMAL", "level_act55side_08"),
    ("act55side_09", "TL-9", "NORMAL", "level_act55side_09"),
    ("act55side_10", "TL-10", "NORMAL", "level_act55side_10"),
    ("act55side_ex01", "TL-EX-1", "NORMAL", "level_act55side_ex01"),
    ("act55side_ex01", "TL-EX-1", "FOUR_STAR", "level_act55side_ex01"),
    ("act55side_ex02", "TL-EX-2", "NORMAL", "level_act55side_ex02"),
    ("act55side_ex02", "TL-EX-2", "FOUR_STAR", "level_act55side_ex02"),
    ("act55side_ex03", "TL-EX-3", "NORMAL", "level_act55side_ex03"),
    ("act55side_ex03", "TL-EX-3", "FOUR_STAR", "level_act55side_ex03"),
    ("act55side_ex04", "TL-EX-4", "NORMAL", "level_act55side_ex04"),
    ("act55side_ex04", "TL-EX-4", "FOUR_STAR", "level_act55side_ex04"),
    ("act55side_ex05", "TL-EX-5", "NORMAL", "level_act55side_ex05"),
    ("act55side_ex05", "TL-EX-5", "FOUR_STAR", "level_act55side_ex05"),
    ("act55side_ex06", "TL-EX-6", "NORMAL", "level_act55side_ex06"),
    ("act55side_ex06", "TL-EX-6", "FOUR_STAR", "level_act55side_ex06"),
    ("act55side_ex07", "TL-EX-7", "NORMAL", "level_act55side_ex07"),
    ("act55side_ex07", "TL-EX-7", "FOUR_STAR", "level_act55side_ex07"),
    ("act55side_ex08", "TL-EX-8", "NORMAL", "level_act55side_ex08"),
    ("act55side_ex08", "TL-EX-8", "FOUR_STAR", "level_act55side_ex08"),
    ("act55side_s01", "TL-S-1", "NORMAL", "level_act55side_sub-1-1"),
    ("act55side_s01", "TL-S-1", "FOUR_STAR", "level_act55side_sub-1-1"),
    ("act55side_s02", "TL-S-2", "NORMAL", "level_act55side_sub-1-2"),
    ("act55side_s02", "TL-S-2", "FOUR_STAR", "level_act55side_sub-1-2"),
    ("act55side_s03", "TL-S-3", "NORMAL", "level_act55side_sub-1-3"),
    ("act55side_s03", "TL-S-3", "FOUR_STAR", "level_act55side_sub-1-3"),
    ("act55side_s04", "TL-S-4", "NORMAL", "level_act55side_sub-1-4"),
    ("act55side_s04", "TL-S-4", "FOUR_STAR", "level_act55side_sub-1-4"),
]


def _mask_applies(mask, difficulty: str) -> bool:
    if mask is None or mask == "":
        return True
    return mask in ("ALL", difficulty)


def _bb_map(rune: dict) -> dict:
    out = {}
    for entry in rune.get("blackboard") or []:
        key = entry.get("key")
        if not key:
            continue
        vstr = entry.get("valueStr")
        if vstr is not None and str(vstr).strip() != "":
            out[key] = str(vstr).strip()
        else:
            out[key] = entry.get("value", 0)
    return out


def _hidden_group_active(runes: list, difficulty: str, hg) -> bool:
    if hg is None or hg == "":
        return True
    disabled = False
    enabled = False
    for r in runes:
        if not _mask_applies(r.get("difficultyMask"), difficulty):
            continue
        bb = _bb_map(r)
        if bb.get("key") != hg:
            continue
        rkey = r.get("key")
        if rkey == "level_hidden_group_disable":
            disabled = True
        elif rkey == "level_hidden_group_enable":
            enabled = True
    if disabled:
        return False
    return enabled


def _has_effective_overwrite(ref: dict) -> bool:
    if not ref:
        return False
    if ref.get("useDb") is False:
        return True
    ow = ref.get("overwrittenData")
    if not isinstance(ow, dict):
        return False
    for k, v in ow.items():
        if k == "attributes" and isinstance(v, dict):
            if any(isinstance(av, dict) and av.get("m_defined") for av in v.values()):
                return True
        elif k in ("skills", "talentBlackboard"):
            if isinstance(v, list) and len(v) > 0:
                return True
        elif isinstance(v, dict) and v.get("m_defined"):
            return True
    return False


def _parse_forbid_locations(raw_str: str, height: int) -> list:
    coords = []
    for part in str(raw_str).split("|"):
        part = part.strip()
        m = re.match(r"^\(\s*(-?\d+)\s*,\s*(-?\d+)\s*\)$", part)
        if not m:
            continue
        raw_row = int(m.group(1))
        col = int(m.group(2))
        y = height - 1 - raw_row
        coords.append([col, y])
    return coords


def _parse_col_ranges(raw_str: str) -> list:
    ranges = []
    for part in str(raw_str).split("|"):
        part = part.strip()
        m = re.match(r"^(\d+)\s*-\s*(\d+)$", part)
        if m:
            ranges.append([int(m.group(1)), int(m.group(2))])
    return ranges


def build_stage_pack(gamedata_root: pathlib.Path, out_db: pathlib.Path):
    print(f"Building act55side stage pack: {out_db}...")
    if out_db.exists():
        out_db.unlink()

    conn = sqlite3.connect(out_db)
    cur = conn.cursor()

    cur.execute("CREATE TABLE manifest (key TEXT PRIMARY KEY, value TEXT)")
    cur.execute("""
    CREATE TABLE stage (
        stage_id TEXT,
        difficulty TEXT,
        code TEXT,
        name TEXT,
        map_width INTEGER,
        map_height INTEGER,
        life INTEGER,
        cost_init REAL,
        cost_max REAL,
        cost_time REAL,
        deploy_limit INTEGER,
        speed_scale REAL,
        fps INTEGER,
        mechanisms TEXT,
        mech_config TEXT,
        required_enemies TEXT,
        PRIMARY KEY (stage_id, difficulty)
    )
    """)

    cur.execute("""
    CREATE TABLE stage_tiles (
        stage_id TEXT,
        difficulty TEXT,
        col INTEGER,
        row INTEGER,
        tile_key TEXT,
        buildable_type TEXT,
        PRIMARY KEY (stage_id, difficulty, col, row)
    )
    """)

    cur.execute("""
    CREATE TABLE stage_routes (
        stage_id TEXT,
        difficulty TEXT,
        route_index INTEGER,
        start_col REAL,
        start_row REAL,
        end_col REAL,
        end_row REAL,
        checkpoints TEXT,
        PRIMARY KEY (stage_id, difficulty, route_index)
    )
    """)

    cur.execute("""
    CREATE TABLE stage_tokens (
        stage_id TEXT,
        difficulty TEXT,
        token_index INTEGER,
        character_key TEXT,
        col INTEGER,
        row INTEGER,
        direction TEXT,
        blackboard TEXT,
        PRIMARY KEY (stage_id, difficulty, token_index)
    )
    """)

    cur.execute("""
    CREATE TABLE stage_spawns (
        stage_id TEXT,
        difficulty TEXT,
        spawn_index INTEGER,
        enemy_id TEXT,
        time REAL,
        level INTEGER,
        route_index INTEGER,
        overwritten_data TEXT,
        PRIMARY KEY (stage_id, difficulty, spawn_index)
    )
    """)

    stage_table_path = gamedata_root / "raw.githubusercontent.com" / "excel" / "stage_table.json"
    stage_table = {}
    if stage_table_path.exists():
        try:
            stage_table = json.loads(stage_table_path.read_text(encoding="utf-8")).get("stages", {})
        except Exception as e:
            print(f"Warning: could not read stage_table.json: {e}", file=sys.stderr)

    cur.execute("INSERT INTO manifest VALUES ('activity_id', 'act55side')")
    cur.execute("INSERT INTO manifest VALUES ('activity_name', '时间啊，向前！')")
    cur.execute("INSERT INTO manifest VALUES ('stage_count', ?)", (str(len(STAGES_CONFIG)),))
    cur.execute("INSERT INTO manifest VALUES ('version', '2.0.0')")

    levels_dir = gamedata_root / "map.ark-nights.com" / "levels" / "activities" / "act55side"

    for stage_id, code, diff, file_prefix in STAGES_CONFIG:
        file_path = levels_dir / f"{file_prefix}.json"
        if not file_path.exists():
            raise FileNotFoundError(f"关卡 JSON 文件缺失: {file_path}")

        raw_level = json.loads(file_path.read_text(encoding="utf-8"))
        runes = raw_level.get("runes") or []
        opt = raw_level.get("options") or {}

        map_data = raw_level.get("mapData") or {}
        map_grid = map_data.get("map") or []
        tiles_meta = map_data.get("tiles") or []
        H = len(map_grid)
        W = len(map_grid[0]) if H > 0 else 0

        # 解析当前难度下有效的 runes
        life_override = None
        forbid_locations = []
        forbid_set = set()
        token_cnt_add = {}
        char_cost_mul = {}
        trench_env = {
            "tile_stun": 5.0,
            "tile_taunt_level": -1,
            "attack_speed": 100.0,
        }
        boss_cfg = None

        for r in runes:
            if not _mask_applies(r.get("difficultyMask"), diff):
                continue
            rkey = r.get("key")
            bb = _bb_map(r)
            if rkey == "global_lifepoint" and "value" in bb:
                life_override = int(float(bb["value"]))
            elif rkey == "global_forbid_location" and "location" in bb:
                for col, row in _parse_forbid_locations(bb["location"], H):
                    if (col, row) not in forbid_set:
                        forbid_set.add((col, row))
                        forbid_locations.append([col, row])
            elif rkey == "global_token_cnt_add" and "char" in bb and "value" in bb:
                ck = str(bb["char"])
                token_cnt_add[ck] = token_cnt_add.get(ck, 0) + int(float(bb["value"]))
            elif rkey == "char_cost_mul" and "char" in bb and "scale" in bb:
                ck = str(bb["char"])
                char_cost_mul[ck] = char_cost_mul.get(ck, 1.0) * float(bb["scale"])
            elif rkey == "env_system_new":
                ekey = bb.get("key")
                if ekey == "env_048_act55side_trench":
                    if "tile.stun" in bb:
                        trench_env["tile_stun"] = float(bb["tile.stun"])
                    if "tile.taunt_level" in bb:
                        trench_env["tile_taunt_level"] = int(float(bb["tile.taunt_level"]))
                    if "attack_speed" in bb:
                        trench_env["attack_speed"] = float(bb["attack_speed"])
                elif ekey == "env_050_act55side_boss" and "fireball_col_ranges" in bb:
                    raw_ranges = str(bb["fireball_col_ranges"])
                    boss_cfg = {
                        "fireball_col_ranges": _parse_col_ranges(raw_ranges),
                        "fireball_col_ranges_raw": raw_ranges,
                        "has_camera_plugin": bb.get("camera_plugin_name") == "act55side_camera_move_plugin",
                    }

        # 1. 地块写入（保持 tile_trench 真实 buildableType=RANGED，并应用 global_forbid_location）
        trench_cells = []
        for row_idx, row in enumerate(map_grid):
            for col_idx, tile_idx in enumerate(row):
                tm = tiles_meta[tile_idx]
                tkey = tm.get("tileKey", "tile_road")
                btype = tm.get("buildableType", "ALL")
                if tkey == "tile_trench":
                    trench_cells.append([col_idx, row_idx])
                if (col_idx, row_idx) in forbid_set:
                    btype = "NONE"

                cur.execute("""
                INSERT INTO stage_tiles (stage_id, difficulty, col, row, tile_key, buildable_type)
                VALUES (?, ?, ?, ?, ?, ?)
                """, (stage_id, diff, col_idx, row_idx, tkey, btype))

        # 2. 路线写入 (路线 Y 轴在 Ark-Nights 口径中翻转: H - 1 - y)
        routes = raw_level.get("routes") or []
        route_modes = {}
        for r_idx, r in enumerate(routes):
            if not r:
                continue
            mm = r.get("motionMode")
            if mm in ("WALK", "FLY"):
                route_modes[str(r_idx)] = mm
            sp = r.get("startPosition") or {}
            ep = r.get("endPosition") or {}
            start_col = float(sp.get("col", 0))
            start_row = float(H - 1 - sp.get("row", 0))
            end_col = float(ep.get("col", 0))
            end_row = float(H - 1 - ep.get("row", 0))

            cps = []
            for cp in r.get("checkpoints") or []:
                pos = cp.get("position") or {}
                cps.append({
                    "type": cp.get("type", 0),
                    "time": cp.get("time", 0.0),
                    "col": float(pos.get("col", 0)),
                    "row": float(H - 1 - pos.get("row", 0)),
                })

            cur.execute("""
            INSERT INTO stage_routes (stage_id, difficulty, route_index, start_col, start_row, end_col, end_row, checkpoints)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?)
            """, (stage_id, diff, r_idx, start_col, start_row, end_col, end_row, json.dumps(cps)))

        # 3. 波次遍历：收集激活的 ACTIVATE_PREDEFINED alias 与有效 SPAWN
        waves = raw_level.get("waves") or []
        activated_aliases = set()
        for w in waves:
            for f in w.get("fragments") or []:
                for a in f.get("actions") or []:
                    if a.get("actionType") in ("ACTIVATE_PREDEFINED", 5):
                        if _hidden_group_active(runes, diff, a.get("hiddenGroup")):
                            if a.get("key"):
                                activated_aliases.add(a["key"])

        # 4. 预定义装置写入（过滤未激活的 hidden token 与非激活 hiddenGroup；Y 翻转）
        tokens = (raw_level.get("predefines") or {}).get("tokenInsts") or []
        active_tokens = []
        for t in tokens:
            is_hidden = bool(t.get("hidden", False))
            alias = t.get("alias")
            hg = t.get("hiddenGroup")
            if not _hidden_group_active(runes, diff, hg):
                continue
            if is_hidden and alias not in activated_aliases:
                continue
            ckey = (t.get("inst") or {}).get("characterKey", "")
            pos = t.get("position") or {}
            col = int(pos.get("col", 0))
            row = int(H - 1 - pos.get("row", 0))
            direction = t.get("direction", "Right")
            bb = t.get("overrideSkillBlackboard") or []
            t_idx = len(active_tokens)

            cur.execute("""
            INSERT INTO stage_tokens (stage_id, difficulty, token_index, character_key, col, row, direction, blackboard)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?)
            """, (stage_id, diff, t_idx, ckey, col, row, direction, json.dumps(bb, ensure_ascii=False)))

            active_tokens.append({
                "alias": alias,
                "character_key": ckey,
                "col": col,
                "row": row,
                "direction": direction,
                "hidden": is_hidden,
                "hidden_group": hg,
                "blackboard": bb,
            })

        # 5. 波次展开出怪（对齐 stage.go 的波次/片段时间与 hiddenGroup 过滤，并写入真实 level 与 overwrittenData）
        enemy_refs = {
            r["id"]: r
            for r in (raw_level.get("enemyDbRefs") or [])
            if isinstance(r, dict) and r.get("id")
        }

        spawns = []
        for wi, w in enumerate(waves):
            t_wave = float(w.get("preDelay") or 0.0)
            for fi, f in enumerate(w.get("fragments") or []):
                t_wave += float(f.get("preDelay") or 0.0)
                frag_start = t_wave
                frag_span = 0.0
                for a in f.get("actions") or []:
                    if a.get("actionType") not in (0, "SPAWN"):
                        continue
                    cnt = int(a.get("count") or 1)
                    interval = 1.0 if a.get("interval") is None else float(a["interval"])
                    pre_delay = float(a.get("preDelay") or 0.0)
                    span = pre_delay + max(0, cnt - 1) * interval
                    if span > frag_span:
                        frag_span = span

                    if not _hidden_group_active(runes, diff, a.get("hiddenGroup")):
                        continue

                    ekey = a.get("key", "")
                    route_idx = int(a.get("routeIndex") or 0)
                    ref = enemy_refs.get(ekey) or {}
                    lvl = int(ref.get("level") or 0)

                    ow_payload = None
                    if _has_effective_overwrite(ref):
                        ow_payload = ref.get("overwrittenData")
                    if a.get("overwrittenData"):
                        ow_payload = a.get("overwrittenData")
                    ow_json = json.dumps(ow_payload, ensure_ascii=False) if ow_payload else None

                    for i in range(cnt):
                        spawn_t = frag_start + pre_delay + i * interval
                        spawns.append((spawn_t, wi, fi, ekey, lvl, route_idx, ow_json))

                t_wave = frag_start + frag_span

        spawns.sort(key=lambda x: (x[0], x[1], x[2]))
        req_enemies = set()
        for s_idx, (st_time, _wi, _fi, ekey, lvl, r_idx, ow_json) in enumerate(spawns):
            req_enemies.add(ekey)
            cur.execute("""
            INSERT INTO stage_spawns (stage_id, difficulty, spawn_index, enemy_id, time, level, route_index, overwritten_data)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?)
            """, (stage_id, diff, s_idx, ekey, st_time, lvl, r_idx, ow_json))

        # 6. 读取 options 与 stage_table 基础参数，构建 mechanisms 与 mech_config
        table_key = f"{stage_id}#f#" if diff == "FOUR_STAR" else stage_id
        s_info = stage_table.get(table_key) or stage_table.get(stage_id, {})
        stage_name = s_info.get("name") or OFFICIAL_NAMES.get(stage_id, code)

        if life_override is not None:
            life = life_override
        elif diff == "FOUR_STAR":
            life = 1
        else:
            life = int(opt.get("maxLifePoint", 3))
        cost_init = float(opt.get("initialCost", 10.0))
        cost_max = float(opt.get("maxCost", 99.0))
        cost_time = float(opt.get("costIncreaseTime", 1.0))
        deploy_limit = int(opt.get("characterLimit", 8))
        speed_scale = float(opt.get("moveMultiplier", 0.5))
        fps = 30

        mechanisms = ["act55side.trench"]
        mech_config = {
            "act55side.trench": {
                "trench_cells": trench_cells,
                "env_params": trench_env,
                "tokens": active_tokens,
                "token_cnt_add": token_cnt_add,
                "char_cost_mul": char_cost_mul,
                "forbid_locations": forbid_locations,
            }
        }
        if boss_cfg is not None:
            mechanisms.append("act55side.boss")
            mech_config["act55side.boss"] = boss_cfg
        if runes:
            mech_config["runes"] = runes
        if any(m == "FLY" for m in route_modes.values()):
            mech_config["route_modes"] = route_modes

        cur.execute("""
        INSERT INTO stage (
            stage_id, difficulty, code, name, map_width, map_height,
            life, cost_init, cost_max, cost_time, deploy_limit, speed_scale,
            fps, mechanisms, mech_config, required_enemies
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
        """, (
            stage_id, diff, code, stage_name, W, H,
            life, cost_init, cost_max, cost_time, deploy_limit, speed_scale,
            fps,
            json.dumps(mechanisms, ensure_ascii=False),
            json.dumps(mech_config, ensure_ascii=False),
            json.dumps(sorted(req_enemies), ensure_ascii=False),
        ))

    conn.commit()
    conn.close()
    print(f"Act55Side stage pack build complete: {len(STAGES_CONFIG)} stages written to {out_db}.")


def main():
    root = pathlib.Path("data/gamedata")
    out_dir = pathlib.Path("data")
    out_dir.mkdir(parents=True, exist_ok=True)

    stage_pack_path = out_dir / "stages_act55side.sqlite"
    build_stage_pack(root, stage_pack_path)


if __name__ == "__main__":
    main()
