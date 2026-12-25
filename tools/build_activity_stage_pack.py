#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""通用活动关卡包构建器：为 `akdb.sqlite` 中任意正式活动构建 `data/stages_<act>.sqlite`。

遵循的口径与约束：
1. 区域筛选：复用 `ak_tactic.db.stages.keeps_zone`（只接受正式活动/插曲/主线活动章，
   拒绝 bossrush / enemyduel / autochess 等小玩法）。
2. 数据库结构：严格对齐 `rios-sim/stage_pack_loader.go`（`manifest` / `stage` /
   `stage_tiles` / `stage_routes` / `stage_tokens` / `stage_spawns`），
   `PRIMARY KEY (stage_id, difficulty)`，其中 `stage_id` 去除 `#f#` / `#s` 后缀。
3. 文件命名：`data/stages_<act>.sqlite`（与 `TryLoadStageFromPacks` 自动发现规则一致）。
4. 原子落盘与严格校验：先验证全部引用关卡 JSON 存在再写入 `.tmp` 并原子替换；
   支持 `--dry-run`（只校验不落盘）与 `--verify`（校验表结构、行数与敌人库依赖）。

用法示例：
  python tools/build_activity_stage_pack.py --list
  python tools/build_activity_stage_pack.py --activity act52side --dry-run
  python tools/build_activity_stage_pack.py --activity act52side --verify
  python tools/build_activity_stage_pack.py --activity act52side --out /tmp/stages_act52side.sqlite --verify
"""

from __future__ import annotations

import argparse
import json
import os
import pathlib
import re
import sqlite3
import sys
from typing import Any

# 确保仓库根目录在 sys.path 中以便直接脚本运行
_REPO_ROOT = pathlib.Path(__file__).resolve().parent.parent
if str(_REPO_ROOT) not in sys.path:
    sys.path.insert(0, str(_REPO_ROOT))

from ak_tactic.db.stages import (  # noqa: E402
    chapter_label,
    clean_activity_name,
    keeps_zone,
    load_stages,
    load_zones,
    zone_title,
)

SCHEMA_VERSION = "2.0.0"

REQUIRED_TABLES = (
    "manifest",
    "stage",
    "stage_tiles",
    "stage_routes",
    "stage_tokens",
    "stage_spawns",
)


def _mask_applies(mask: Any, difficulty: str) -> bool:
    if mask is None or mask == "":
        return True
    if isinstance(mask, int):
        # 兼容极少数早期数值掩码（0/ALL, 1/NORMAL, 2/FOUR_STAR, 3/ALL）
        if mask in (0, 3):
            return True
        if mask == 1:
            return difficulty == "NORMAL"
        if mask == 2:
            return difficulty == "FOUR_STAR"
        return True
    return str(mask) in ("ALL", difficulty)


def _bb_map(rune: dict[str, Any]) -> dict[str, Any]:
    out: dict[str, Any] = {}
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


def _hidden_group_active(runes: list[dict[str, Any]], difficulty: str, hg: Any) -> bool:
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


def _predefine_rune_overrides(
    runes: list[dict[str, Any]], difficulty: str
) -> tuple[set[str], set[str]]:
    """Return (disabled_aliases, enabled_aliases) from active level_predefines_enable runes."""
    disabled: set[str] = set()
    enabled: set[str] = set()
    for r in runes:
        if not _mask_applies(r.get("difficultyMask"), difficulty):
            continue
        if r.get("key") != "level_predefines_enable":
            continue
        bb = _bb_map(r)
        for alias_key, val in bb.items():
            try:
                num = float(val)
            except (TypeError, ValueError):
                continue
            if num == 0.0:
                disabled.add(alias_key)
                enabled.discard(alias_key)
            else:
                enabled.add(alias_key)
                disabled.discard(alias_key)
    return disabled, enabled


def _has_effective_overwrite(ref: dict[str, Any] | None) -> bool:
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


def _parse_forbid_locations(raw_str: str, height: int) -> list[list[int]]:
    coords: list[list[int]] = []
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


def _stage_id_from_level_id(level_id: str) -> str:
    """将 akdb 的 level_id（如 act52side_ex01#f# / main_17-01#s）规整为包内主键 stage_id。"""
    return level_id.split("#", 1)[0]


def discover_activities(akdb_path: pathlib.Path) -> dict[str, dict[str, Any]]:
    """从 akdb.sqlite 发现所有通过 keeps_zone 校验的活动/章节组。"""
    if not akdb_path.exists():
        raise FileNotFoundError(f"找不到 akdb.sqlite: {akdb_path}")

    conn = sqlite3.connect(str(akdb_path))
    try:
        raw_zones = load_zones(conn)
        raw_stages = load_stages(conn)
    finally:
        conn.close()

    kept_zones: dict[str, dict[str, Any]] = {}
    for zid, z in raw_zones.items():
        z_with_id = {"zone_id": zid, **z}
        if keeps_zone(z_with_id):
            kept_zones[zid] = z_with_id

    groups: dict[str, dict[str, Any]] = {}
    for zid, z in kept_zones.items():
        key = (z.get("activity_id") or "").strip() or zid
        grp = groups.setdefault(
            key,
            {
                "activity_id": key,
                "activity_name": "",
                "zone_types": set(),
                "zones": [],
                "stages": [],
            },
        )
        grp["zones"].append(z)
        grp["zone_types"].add(z.get("type") or "")
        if not grp["activity_name"]:
            act_name = clean_activity_name(z.get("activity_name") or "")
            if act_name:
                grp["activity_name"] = act_name

    # 分配关卡并排序
    zone_to_key = {
        z["zone_id"]: key
        for key, grp in groups.items()
        for z in grp["zones"]
    }
    for level_id, st in raw_stages.items():
        zid = st.get("zone_id") or ""
        key = zone_to_key.get(zid)
        if not key:
            continue
        groups[key]["stages"].append({"level_id": level_id, **st})

    for key, grp in groups.items():
        grp["zones"].sort(
            key=lambda z: (
                z.get("zone_index") if z.get("zone_index") is not None else 999,
                z["zone_id"],
            )
        )
        zone_order = {z["zone_id"]: i for i, z in enumerate(grp["zones"])}
        grp["stages"].sort(
            key=lambda s: (
                zone_order.get(s["zone_id"], 999),
                _stage_id_from_level_id(s["level_id"]),
                0 if s.get("difficulty") == "NORMAL" else 1,
                s["level_id"],
            )
        )
        if not grp["activity_name"] and grp["zones"]:
            first = grp["zones"][0]
            grp["activity_name"] = (
                chapter_label(first) or zone_title(first) or key
            )

    return groups


def resolve_activity_stages(
    akdb_path: pathlib.Path,
    gamedata_root: pathlib.Path,
    activity_id: str,
) -> tuple[dict[str, Any], list[tuple[dict[str, Any], pathlib.Path]]]:
    """解析指定活动的全部关卡并校验每个引用的关卡 JSON 文件存在。"""
    groups = discover_activities(akdb_path)
    if activity_id not in groups:
        # 区分「被 keeps_zone 拒绝」与「根本不存在」
        conn = sqlite3.connect(str(akdb_path))
        try:
            raw_zones = load_zones(conn)
        finally:
            conn.close()
        rejected = [
            zid
            for zid, z in raw_zones.items()
            if ((z.get("activity_id") or "").strip() == activity_id or zid == activity_id)
            and not keeps_zone({"zone_id": zid, **z})
        ]
        if rejected:
            raise ValueError(
                f"活动 '{activity_id}' 被 ak_tactic.db.stages.keeps_zone 规则排除"
                f"（非正式活动/小玩法，匹配 zone: {rejected}）。"
            )
        raise ValueError(
            f"在 {akdb_path} 中未找到活动 '{activity_id}'。"
            f"请使用 --list 查看可用活动 ID。"
        )

    grp = groups[activity_id]
    stages = grp["stages"]
    if not stages:
        raise ValueError(
            f"活动 '{activity_id}' ({grp['activity_name']}) 在 akdb.sqlite 中没有关联关卡"
            f"（可能是已被复刻替代的旧活动 ID）。"
        )

    levels_root = gamedata_root / "map.ark-nights.com" / "levels"
    resolved: list[tuple[dict[str, Any], pathlib.Path]] = []
    missing_files: list[str] = []
    seen_pk: dict[tuple[str, str], str] = {}

    for st in stages:
        level_id = st["level_id"]
        diff = st.get("difficulty") or "NORMAL"
        stage_id = _stage_id_from_level_id(level_id)
        pk = (stage_id, diff)
        if pk in seen_pk:
            raise ValueError(
                f"主键冲突 ({stage_id}, {diff}): {seen_pk[pk]} 与 {level_id}"
            )
        seen_pk[pk] = level_id

        data_path = (st.get("data_path") or "").strip()
        if not data_path:
            missing_files.append(f"{level_id} (data_path 为空)")
            continue
        json_path = levels_root / data_path
        if not json_path.is_file():
            missing_files.append(f"{level_id} -> {json_path}")
            continue
        resolved.append((st, json_path))

    if missing_files:
        preview = "\n  ".join(missing_files[:20])
        more = f"\n  ... 及其他 {len(missing_files) - 20} 项" if len(missing_files) > 20 else ""
        raise FileNotFoundError(
            f"活动 '{activity_id}' 有 {len(missing_files)} 个关卡 JSON 缺失：\n  {preview}{more}"
        )

    return grp, resolved


def _create_schema(cur: sqlite3.Cursor) -> None:
    cur.execute("""
    CREATE TABLE manifest (
        key TEXT PRIMARY KEY,
        value TEXT
    )
    """)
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
        branches TEXT,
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
    cur.execute("CREATE INDEX idx_tiles_stage ON stage_tiles(stage_id, difficulty)")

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
    cur.execute("CREATE INDEX idx_routes_stage ON stage_routes(stage_id, difficulty)")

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
    cur.execute("CREATE INDEX idx_tokens_stage ON stage_tokens(stage_id, difficulty)")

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
    cur.execute("CREATE INDEX idx_spawns_stage ON stage_spawns(stage_id, difficulty)")


def _parse_single_stage(
    st: dict[str, Any],
    json_path: pathlib.Path,
    stage_table: dict[str, Any],
) -> dict[str, Any]:
    """解析单个关卡 JSON，返回待写入 SQLite 的结构化载荷。"""
    level_id = st["level_id"]
    stage_id = _stage_id_from_level_id(level_id)
    diff = st.get("difficulty") or "NORMAL"
    code = st.get("code") or stage_id

    raw_level = json.loads(json_path.read_text(encoding="utf-8"))
    opts = raw_level.get("options") or {}
    runes = raw_level.get("runes") or []
    map_data = raw_level.get("mapData") or {}
    map_grid = map_data.get("map") or []
    tiles_meta = map_data.get("tiles") or []
    height = len(map_grid)
    width = len(map_grid[0]) if height > 0 else 0

    # 1. 解析当前难度下有效的 runes
    life_override: int | None = None
    forbid_locations: list[list[int]] = []
    forbid_set: set[tuple[int, int]] = set()
    token_cnt_add: dict[str, int] = {}
    char_cost_mul: dict[str, float] = {}
    env_systems: list[dict[str, Any]] = []
    env_keys: list[str] = []

    for r in runes:
        if not _mask_applies(r.get("difficultyMask"), diff):
            continue
        rkey = r.get("key")
        bb = _bb_map(r)
        if rkey == "global_lifepoint" and "value" in bb:
            life_override = int(float(bb["value"]))
        elif rkey == "global_forbid_location" and "location" in bb:
            for col, row in _parse_forbid_locations(bb["location"], height):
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
            ekey = str(bb.get("key") or "")
            if ekey and ekey not in env_keys:
                env_keys.append(ekey)
            env_systems.append({"key": ekey, "blackboard": bb})

    disabled_predefines, enabled_predefines = _predefine_rune_overrides(runes, diff)

    # 2. 地块解析（应用 global_forbid_location）
    tile_rows: list[tuple[Any, ...]] = []
    for row_idx, row in enumerate(map_grid):
        for col_idx, tile_idx in enumerate(row):
            tm = tiles_meta[tile_idx]
            tkey = tm.get("tileKey", "tile_road")
            btype = tm.get("buildableType", "ALL")
            if (col_idx, row_idx) in forbid_set:
                btype = "NONE"
            tile_rows.append((stage_id, diff, col_idx, row_idx, tkey, btype))

    # 3. 路线解析（Y 轴翻转: height - 1 - y）
    routes = raw_level.get("routes") or []
    route_modes: dict[str, str] = {}
    route_rows: list[tuple[Any, ...]] = []
    for r_idx, r in enumerate(routes):
        if not r:
            continue
        mm = r.get("motionMode")
        if mm in ("WALK", "FLY"):
            route_modes[str(r_idx)] = mm
        sp = r.get("startPosition") or {}
        ep = r.get("endPosition") or {}
        start_col = float(sp.get("col", 0))
        start_row = float(height - 1 - sp.get("row", 0))
        end_col = float(ep.get("col", 0))
        end_row = float(height - 1 - ep.get("row", 0))

        cps = []
        for cp in r.get("checkpoints") or []:
            pos = cp.get("position") or {}
            cps.append({
                "type": cp.get("type", 0),
                "time": cp.get("time", 0.0),
                "col": float(pos.get("col", 0)),
                "row": float(height - 1 - pos.get("row", 0)),
            })

        route_rows.append((
            stage_id,
            diff,
            r_idx,
            start_col,
            start_row,
            end_col,
            end_row,
            json.dumps(cps, ensure_ascii=False),
        ))

    # 4. 波次中激活的 ACTIVATE_PREDEFINED alias
    waves = raw_level.get("waves") or []
    activated_aliases: set[str] = set()
    for w in waves:
        for f in w.get("fragments") or []:
            for a in f.get("actions") or []:
                if a.get("actionType") in ("ACTIVATE_PREDEFINED", 5):
                    if _hidden_group_active(runes, diff, a.get("hiddenGroup")):
                        if a.get("key"):
                            activated_aliases.add(str(a["key"]))

    # 5. 预定义装置解析（Y 轴翻转，过滤 hiddenGroup / 未激活 hidden / 禁用 predefine）
    token_rows: list[tuple[Any, ...]] = []
    active_tokens: list[dict[str, Any]] = []
    tokens = (raw_level.get("predefines") or {}).get("tokenInsts") or []
    for t in tokens:
        is_hidden = bool(t.get("hidden", False))
        alias = t.get("alias")
        hg = t.get("hiddenGroup")
        if not _hidden_group_active(runes, diff, hg):
            continue
        if alias and alias in disabled_predefines:
            continue
        if is_hidden and alias not in activated_aliases and alias not in enabled_predefines:
            continue

        ckey = (t.get("inst") or {}).get("characterKey", "")
        pos = t.get("position") or {}
        col = int(pos.get("col", 0))
        row = int(height - 1 - pos.get("row", 0))
        direction = t.get("direction", "Right")
        bb = t.get("overrideSkillBlackboard") or []
        override_talents = t.get("overrideTalents") or []
        t_idx = len(active_tokens)

        token_rows.append((
            stage_id,
            diff,
            t_idx,
            ckey,
            col,
            row,
            str(direction),
            json.dumps(bb, ensure_ascii=False),
        ))
        active_tokens.append({
            "alias": alias,
            "character_key": ckey,
            "col": col,
            "row": row,
            "direction": direction,
            "hidden": is_hidden,
            "hidden_group": hg,
            "blackboard": bb,
            "override_talents": override_talents,
        })

    # 6. enemyDbRefs 与出怪展开（对齐 rios-sim/stage.go 波次/片段时间口径）
    enemy_refs = {
        r["id"]: r
        for r in (raw_level.get("enemyDbRefs") or [])
        if isinstance(r, dict) and r.get("id")
    }
    local_enemies = {
        eid: ref.get("overwrittenData")
        for eid, ref in enemy_refs.items()
        if ref.get("useDb") is False and ref.get("overwrittenData")
    }

    spawns_raw: list[tuple[float, int, int, str, int, int, str | None]] = []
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

                ekey = str(a.get("key") or "")
                if not ekey:
                    continue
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
                    spawns_raw.append((spawn_t, wi, fi, ekey, lvl, route_idx, ow_json))

            t_wave = frag_start + frag_span

    spawns_raw.sort(key=lambda x: (x[0], x[1], x[2]))
    spawn_rows: list[tuple[Any, ...]] = []
    req_enemies: set[str] = set()
    for s_idx, (st_time, _wi, _fi, ekey, lvl, r_idx, ow_json) in enumerate(spawns_raw):
        req_enemies.add(ekey)
        spawn_rows.append((stage_id, diff, s_idx, ekey, st_time, lvl, r_idx, ow_json))

    # 7. branches 解析
    branches_raw = raw_level.get("branches") or {}
    branches_out: dict[str, Any] = {}
    for bname, bobj in branches_raw.items():
        if not isinstance(bobj, dict):
            continue
        phases_out = []
        for ph in bobj.get("phases") or []:
            acts_out = []
            for a in ph.get("actions") or []:
                if not _hidden_group_active(runes, diff, a.get("hiddenGroup")):
                    continue
                acts_out.append({
                    "actionType": a.get("actionType"),
                    "key": a.get("key", ""),
                    "count": a.get("count", 1),
                    "preDelay": a.get("preDelay", 0.0),
                    "interval": a.get("interval", 0.0),
                    "routeIndex": a.get("routeIndex", 0),
                })
            phases_out.append({"preDelay": ph.get("preDelay", 0.0), "actions": acts_out})
        branches_out[bname] = {"phases": phases_out}

    # 8. 基础选项与名称
    s_info = stage_table.get(level_id) or stage_table.get(stage_id) or {}
    stage_name = (st.get("name") or "").strip() or (s_info.get("name") or "").strip() or code

    if life_override is not None:
        life = life_override
    elif diff == "FOUR_STAR":
        life = 1
    else:
        life = int(opts.get("maxLifePoint", 3))

    cost_init = float(opts.get("initialCost", 10.0))
    cost_max = float(opts.get("maxCost", 99.0))
    raw_cost_time = opts.get("costIncreaseTime")
    cost_time = float(raw_cost_time) if raw_cost_time not in (None, 0, 0.0) else 1.0
    deploy_limit = int(opts.get("characterLimit", 8))
    raw_speed = opts.get("moveMultiplier")
    speed_scale = float(raw_speed) if raw_speed not in (None, 0, 0.0) else 0.5
    fps = 30

    mechanisms = list(env_keys)
    mech_config: dict[str, Any] = {}
    if env_systems:
        mech_config["env_systems"] = env_systems
    if active_tokens:
        mech_config["tokens"] = active_tokens
    if forbid_locations:
        mech_config["forbid_locations"] = forbid_locations
    if token_cnt_add:
        mech_config["token_cnt_add"] = token_cnt_add
    if char_cost_mul:
        mech_config["char_cost_mul"] = char_cost_mul
    if runes:
        mech_config["runes"] = runes
    if any(m == "FLY" for m in route_modes.values()):
        mech_config["route_modes"] = route_modes
    if local_enemies:
        mech_config["local_enemies"] = local_enemies

    stage_row = (
        stage_id,
        diff,
        code,
        stage_name,
        width,
        height,
        life,
        cost_init,
        cost_max,
        cost_time,
        deploy_limit,
        speed_scale,
        fps,
        json.dumps(mechanisms, ensure_ascii=False),
        json.dumps(mech_config, ensure_ascii=False),
        json.dumps(sorted(req_enemies), ensure_ascii=False),
        json.dumps(branches_out, ensure_ascii=False),
    )

    return {
        "stage_id": stage_id,
        "difficulty": diff,
        "code": code,
        "name": stage_name,
        "stage_row": stage_row,
        "tile_rows": tile_rows,
        "route_rows": route_rows,
        "token_rows": token_rows,
        "spawn_rows": spawn_rows,
        "required_enemies": req_enemies,
        "local_enemies": set(local_enemies.keys()),
        "env_keys": env_keys,
    }


def _load_stage_table(gamedata_root: pathlib.Path) -> dict[str, Any]:
    path = gamedata_root / "raw.githubusercontent.com" / "excel" / "stage_table.json"
    if not path.is_file():
        return {}
    try:
        return json.loads(path.read_text(encoding="utf-8")).get("stages") or {}
    except Exception:
        return {}


def build_pack(
    activity_id: str,
    akdb_path: pathlib.Path,
    gamedata_root: pathlib.Path,
    out_path: pathlib.Path,
    *,
    dry_run: bool = False,
) -> dict[str, Any]:
    """构建（或 dry-run 演练）指定活动的关卡包。"""
    grp, resolved = resolve_activity_stages(akdb_path, gamedata_root, activity_id)
    stage_table = _load_stage_table(gamedata_root)

    parsed_stages: list[dict[str, Any]] = []
    all_enemies: set[str] = set()
    all_local_enemies: set[str] = set()
    all_env_keys: set[str] = set()
    total_tiles = 0
    total_routes = 0
    total_tokens = 0
    total_spawns = 0

    for st, json_path in resolved:
        payload = _parse_single_stage(st, json_path, stage_table)
        parsed_stages.append(payload)
        all_enemies.update(payload["required_enemies"])
        all_local_enemies.update(payload["local_enemies"])
        all_env_keys.update(payload["env_keys"])
        total_tiles += len(payload["tile_rows"])
        total_routes += len(payload["route_rows"])
        total_tokens += len(payload["token_rows"])
        total_spawns += len(payload["spawn_rows"])

    summary = {
        "activity_id": activity_id,
        "activity_name": grp["activity_name"],
        "zones": [z["zone_id"] for z in grp["zones"]],
        "stage_count": len(parsed_stages),
        "unique_json_count": len({p for _, p in resolved}),
        "total_tiles": total_tiles,
        "total_routes": total_routes,
        "total_tokens": total_tokens,
        "total_spawns": total_spawns,
        "unique_enemies": len(all_enemies),
        "local_enemies": sorted(all_local_enemies),
        "env_keys": sorted(all_env_keys),
        "out_path": str(out_path),
        "dry_run": dry_run,
    }

    if dry_run:
        return summary

    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out_path.with_suffix(out_path.suffix + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()

    conn = sqlite3.connect(str(tmp_path))
    try:
        cur = conn.cursor()
        _create_schema(cur)

        cur.executemany(
            "INSERT INTO manifest (key, value) VALUES (?, ?)",
            [
                ("activity_id", activity_id),
                ("activity_name", grp["activity_name"]),
                ("stage_count", str(len(parsed_stages))),
                ("version", SCHEMA_VERSION),
                ("builder", "tools/build_activity_stage_pack.py"),
            ],
        )

        for payload in parsed_stages:
            cur.execute(
                """
                INSERT INTO stage (
                    stage_id, difficulty, code, name, map_width, map_height,
                    life, cost_init, cost_max, cost_time, deploy_limit, speed_scale,
                    fps, mechanisms, mech_config, required_enemies, branches
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                payload["stage_row"],
            )
            cur.executemany(
                """
                INSERT INTO stage_tiles (stage_id, difficulty, col, row, tile_key, buildable_type)
                VALUES (?, ?, ?, ?, ?, ?)
                """,
                payload["tile_rows"],
            )
            cur.executemany(
                """
                INSERT INTO stage_routes (
                    stage_id, difficulty, route_index,
                    start_col, start_row, end_col, end_row, checkpoints
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """,
                payload["route_rows"],
            )
            cur.executemany(
                """
                INSERT INTO stage_tokens (
                    stage_id, difficulty, token_index,
                    character_key, col, row, direction, blackboard
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """,
                payload["token_rows"],
            )
            cur.executemany(
                """
                INSERT INTO stage_spawns (
                    stage_id, difficulty, spawn_index,
                    enemy_id, time, level, route_index, overwritten_data
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """,
                payload["spawn_rows"],
            )

        conn.commit()
    except Exception:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()

    os.replace(tmp_path, out_path)
    return summary


def verify_pack(
    pack_path: pathlib.Path,
    enemydb_path: pathlib.Path | None = None,
) -> dict[str, Any]:
    """校验已落盘的关卡包 SQLite 结构、数据完整性与敌人库依赖。"""
    if not pack_path.is_file():
        raise FileNotFoundError(f"关卡包不存在: {pack_path}")

    conn = sqlite3.connect(str(pack_path))
    try:
        tables = {
            r[0]
            for r in conn.execute(
                "SELECT name FROM sqlite_master WHERE type='table'"
            ).fetchall()
        }
        missing_tables = [t for t in REQUIRED_TABLES if t not in tables]
        if missing_tables:
            raise AssertionError(f"缺少必需数据表: {missing_tables}")

        manifest = dict(conn.execute("SELECT key, value FROM manifest").fetchall())
        stage_rows = conn.execute(
            """
            SELECT stage_id, difficulty, code, map_width, map_height,
                   required_enemies
            FROM stage
            """
        ).fetchall()

        expected_count = int(manifest.get("stage_count", "-1"))
        if expected_count != len(stage_rows):
            raise AssertionError(
                f"manifest.stage_count={expected_count} 与实际 stage 行数 {len(stage_rows)} 不一致"
            )

        known_enemies: set[str] | None = None
        if enemydb_path and enemydb_path.is_file():
            econn = sqlite3.connect(str(enemydb_path))
            try:
                known_enemies = {
                    r[0]
                    for r in econn.execute(
                        "SELECT DISTINCT enemy_id FROM enemy_stats"
                    ).fetchall()
                }
            finally:
                econn.close()

        zero_tile_stages: list[str] = []
        missing_enemy_deps: list[str] = []

        for stage_id, diff, code, map_w, map_h, req_json in stage_rows:
            tile_cnt = conn.execute(
                "SELECT COUNT(*) FROM stage_tiles WHERE stage_id=? AND difficulty=?",
                (stage_id, diff),
            ).fetchone()[0]
            if tile_cnt != map_w * map_h or tile_cnt == 0:
                zero_tile_stages.append(f"{stage_id}({diff}): tiles={tile_cnt} vs {map_w}x{map_h}")

            if known_enemies is not None:
                req_list = json.loads(req_json or "[]")
                ow_map = {}
                for eid, ow_str in conn.execute(
                    "SELECT enemy_id, overwritten_data FROM stage_spawns "
                    "WHERE stage_id=? AND difficulty=? AND overwritten_data IS NOT NULL",
                    (stage_id, diff),
                ).fetchall():
                    if eid not in ow_map and ow_str:
                        ow_map[eid] = ow_str
                for eid in req_list:
                    if eid in known_enemies:
                        continue
                    ow_str = ow_map.get(eid)
                    if ow_str:
                        try:
                            ow_obj = json.loads(ow_str)
                            prefab = ow_obj.get("prefabKey")
                            if isinstance(prefab, dict):
                                prefab = prefab.get("m_value") if prefab.get("m_defined") else ""
                            if not prefab or prefab in known_enemies:
                                continue
                        except Exception:
                            pass
                    missing_enemy_deps.append(f"{code}({stage_id}/{diff}):{eid}")

        if zero_tile_stages:
            raise AssertionError(f"地块尺寸不匹配: {zero_tile_stages[:10]}")
        if missing_enemy_deps:
            raise AssertionError(
                f"存在 {len(missing_enemy_deps)} 处缺失中央敌人库依赖: {missing_enemy_deps[:10]}"
            )

        counts = {
            t: conn.execute(f"SELECT COUNT(*) FROM {t}").fetchone()[0]
            for t in REQUIRED_TABLES
        }
        return {
            "pack_path": str(pack_path),
            "manifest": manifest,
            "table_counts": counts,
            "enemy_db_checked": known_enemies is not None,
            "status": "PASS",
        }
    finally:
        conn.close()


def _cmd_list(akdb_path: pathlib.Path, data_dir: pathlib.Path) -> int:
    groups = discover_activities(akdb_path)
    buildable = [g for g in groups.values() if g["stages"]]
    buildable.sort(key=lambda g: g["activity_id"])
    print(f"Found {len(buildable)} buildable official activity/chapter groups in {akdb_path}:")
    for g in buildable:
        aid = g["activity_id"]
        pack_exists = (data_dir / f"stages_{aid}.sqlite").is_file()
        tag = "[PACKED]" if pack_exists else "[      ]"
        types = ",".join(sorted(g["zone_types"]))
        print(
            f"  {tag} {aid:<14} {g['activity_name']:<18} "
            f"zones={len(g['zones'])} stages={len(g['stages']):>3} ({types})"
        )
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Build data/stages_<act>.sqlite for any official activity in akdb.sqlite."
    )
    parser.add_argument("--activity", help="Activity ID (e.g. act52side, act54side, act21mini, act4mainss)")
    parser.add_argument("--list", action="store_true", help="List all buildable official activities in akdb.sqlite")
    parser.add_argument("--akdb", default="data/akdb.sqlite", help="Path to akdb.sqlite (default: data/akdb.sqlite)")
    parser.add_argument("--gamedata", default="data/gamedata", help="Path to gamedata root (default: data/gamedata)")
    parser.add_argument("--out", help="Output SQLite path (default: data/stages_<activity>.sqlite)")
    parser.add_argument("--dry-run", action="store_true", help="Validate inputs and parse stages without writing SQLite")
    parser.add_argument("--verify", action="store_true", help="Verify the built (or existing) SQLite pack")
    parser.add_argument(
        "--enemydb",
        default="data/enemydb_pure.sqlite",
        help="Path to enemydb_pure.sqlite for --verify dependency checks",
    )
    args = parser.parse_args(argv)

    akdb_path = pathlib.Path(args.akdb)
    gamedata_root = pathlib.Path(args.gamedata)

    if args.list:
        return _cmd_list(akdb_path, pathlib.Path("data"))

    if not args.activity:
        parser.error("必须指定 --activity <act_id> 或 --list")

    out_path = pathlib.Path(args.out) if args.out else pathlib.Path("data") / f"stages_{args.activity}.sqlite"

    summary = build_pack(
        args.activity,
        akdb_path,
        gamedata_root,
        out_path,
        dry_run=args.dry_run,
    )
    mode = "DRY-RUN" if args.dry_run else "BUILT"
    print(f"[{mode}] {summary['activity_id']} ({summary['activity_name']})")
    print(
        f"  zones={len(summary['zones'])} stages={summary['stage_count']} "
        f"jsons={summary['unique_json_count']} tiles={summary['total_tiles']} "
        f"routes={summary['total_routes']} tokens={summary['total_tokens']} "
        f"spawns={summary['total_spawns']} enemies={summary['unique_enemies']}"
    )
    if summary["env_keys"]:
        print(f"  env_keys={summary['env_keys']}")
    if summary["local_enemies"]:
        print(f"  local_enemies({len(summary['local_enemies'])})={summary['local_enemies'][:10]}")
    if not args.dry_run:
        print(f"  output={summary['out_path']}")

    if args.verify:
        if args.dry_run:
            print("[VERIFY] skipped because --dry-run did not write a SQLite file.")
        else:
            v = verify_pack(out_path, pathlib.Path(args.enemydb))
            print(
                f"[VERIFY] {v['status']} | pack={v['pack_path']} | "
                f"tables={v['table_counts']} | enemy_db_checked={v['enemy_db_checked']}"
            )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
