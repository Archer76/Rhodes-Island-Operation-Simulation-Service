#!/usr/bin/env python3
"""Offline extractor for Arknights client projectile taxonomy and unit bindings.

Reads a locally installed Arknights PC client (``Arknights_Data/``) using
``UnityPy`` and generates ``data/projectiles.json`` (gitignored local data,
never redistributed in the repository; see THIRD-PARTY.md).

Extracted sections:
  - ``projectiles``: keyed by prefab name (e.g. ``projectile_enemy_bsnake``),
    recording projectile class, movement class, adjustability/eliminatability
    flags, speed, turn_speed, life_time, collider_radius, hit limits, and
    precomputed ``can_be_slowed`` / ``can_be_cleared`` booleans.
  - ``enemies``: keyed by enemy ``prefabKey`` (e.g. ``enemy_1515_bsnake``),
    recording default attack kind (``PROJECTILE`` / ``INSTANT`` / ``NONE``),
    default projectile key, and all mode/skill ability projectile bindings.
  - ``operators``: keyed by ``charId`` (e.g. ``char_4133_logos``), recording
    default attack kind, default projectile key, and mode/skill bindings.
"""

from __future__ import annotations

import argparse
import json
import os
import pathlib
import sys
from typing import Any

# Movement classes that support speed scaling (Logos S3 "延异视阈").
# Non-adjustable movements (Stationary / AttachToTarget / HarpoonMovement /
# AmiyaDefaultMovement / AmiyaS2Movement / HoveringInPlaceMovement) are
# unconditionally non-slowable per client & PRTS rules.
ADJUSTABLE_MOVEMENT_CLASSES = {
    "AdvancedMovement",
    "AdvancedMovementWithOffset",
    "AdvancedMovementWithRandomBodyOffset",
    "BouncedAdvancedMovement",
    "BouncedWithParacurveMovement",
    "BombdMovement",
    "BrigidS2ParacurveMovement",
    "FarthestPointMovement",
    "NarantS2Movement",
    "NarantS3Movement",
    "NearestHighlandWallBottomMovement",
    "NetCatcherMovement",
    "ParacurveMovement",
    "ParacurveMovementWithRandomLocation",
    "PyczogCurveMovement",
    "ReboundMovement",
    "RotateAroundMovement",
    "ScanMovement",
    "SectorFarthestPointMovement",
    "TargetTileLRFarthestMovement",
    "Thorn2S2AdvancedMovement",
    "TileTargetMovement",
    "VerticleMovement",
}

NON_ADJUSTABLE_MOVEMENT_CLASSES = {
    "Stationary",
    "AttachToTarget",
    "HarpoonMovement",
    "AmiyaDefaultMovement",
    "AmiyaS2Movement",
    "HoveringInPlaceMovement",
    "ArchookMovement",
}

STATUS_ENUM = {
    0: "AUTOMATIC",
    1: "YES",
    2: "NO",
}

PROJECTILE_TYPE_ENUM = {
    0: "NORMAL",
    1: "ALCHEMY_UNIT",
}

PROJECTILE_CORE_CLASSES = {
    "SimpleProjectile",
    "LassoProjectile",
    "HarpoonProjectile",
    "BounceProjectile",
    "LaserProjectile",
    "LinkProjectile",
    "NetCatcherProjectile",
    "Thorn2PolygonProjectile",
    "Projectile",
}

NON_ATTACK_SKIP_CLASSES = {
    "Torappu.Battle.Talent",
    "Torappu.Battle.Enemy",
    "Torappu.Battle.Character",
    "Torappu.Battle.AdvancedSelector",
    "Torappu.Battle.CircleRange",
    "Torappu.Battle.PhysicsRange",
    "Torappu.Battle.TargetValidator",
    "Torappu.Battle.TileSelector",
    "Torappu.Battle.ConstBoxRange",
    "Torappu.Battle.LiteCircleRange",
    "Torappu.Battle.FilterBuffTargetValidator",
    "Torappu.Battle.ChainedSelector",
    "Torappu.Battle.ChainedSelectorWithFilter",
    "Torappu.Battle.NearestRangeSelector",
    "Torappu.Battle.AutoLoadBoxRange",
    "Torappu.Battle.AdvancedProjectileSelector",
}


def decode_ak_lz4_block(data: bytes, expected: int) -> bytes:
    """Decode Arknights' nibble-swapped, big-endian-offset LZ4 bundle block.

    Adapted from the MIT-licensed MooncellWiki/UnityPy BundleFile decoder.
    """
    from UnityPy.helpers import CompressionHelper

    if not isinstance(expected, int) or expected <= 0:
        raise ValueError("invalid expected uncompressed size")
    buf = bytearray(data)
    ip = 0
    op = 0

    def read_ext(pos: int) -> tuple[int, int]:
        total = 0
        while True:
            if pos >= len(buf):
                raise ValueError("truncated lz4 length extension")
            v = buf[pos]
            pos += 1
            total += v
            if total > expected:
                raise ValueError("lz4 length overflow")
            if v != 255:
                return total, pos

    while True:
        if ip >= len(buf):
            raise ValueError("truncated lz4 token")
        token = buf[ip]
        literal = token & 0x0F
        match = token >> 4
        buf[ip] = (literal << 4) | match
        ip += 1
        if literal == 15:
            extra, ip = read_ext(ip)
            literal += extra
        if ip + literal > len(buf) or op + literal > expected:
            raise ValueError("lz4 literal out of bounds")
        ip += literal
        op += literal
        if expected - op < 12:
            if op != expected or ip != len(buf):
                raise ValueError("lz4 terminal size mismatch")
            break
        if ip + 2 > len(buf):
            raise ValueError("truncated lz4 offset")
        offset = (buf[ip] << 8) | buf[ip + 1]
        if offset == 0 or offset > op:
            raise ValueError("invalid lz4 match offset")
        buf[ip] = offset & 0xFF
        buf[ip + 1] = offset >> 8
        ip += 2
        if match == 15:
            extra, ip = read_ext(ip)
            match += extra
        op += match + 4
        if op > expected:
            raise ValueError("lz4 match out of bounds")

    out = CompressionHelper.decompress_lz4(bytes(buf), expected)
    if len(out) != expected:
        raise ValueError("lz4 decoded size mismatch")
    return out


def register_ak_codec() -> None:
    from UnityPy.enums import CompressionFlags
    from UnityPy.helpers import CompressionHelper

    CompressionHelper.DECOMPRESSION_MAP[CompressionFlags.LZHAM] = decode_ak_lz4_block


def load_monoscript_hashes(ak_data_dir: pathlib.Path) -> dict[bytes, str]:
    import UnityPy

    ggm_path = ak_data_dir / "globalgamemanagers.assets"
    if not ggm_path.exists():
        raise FileNotFoundError(f"missing {ggm_path}")
    env = UnityPy.load(str(ggm_path))
    hash_map: dict[bytes, str] = {}
    for obj in env.objects:
        if obj.type.name != "MonoScript":
            continue
        tt = obj.read_typetree()
        h = tt.get("m_PropertiesHash")
        if isinstance(h, dict):
            hb = bytes(h[f"bytes[{i}]"] for i in range(16))
        elif isinstance(h, (bytes, bytearray)):
            hb = bytes(h)
        else:
            hb = None
        if hb:
            ns = tt.get("m_Namespace", "")
            cn = tt.get("m_ClassName", "")
            hash_map[hb] = f"{ns}.{cn}" if ns else cn
    return hash_map


def resolve_class(obj: Any, hash_map: dict[bytes, str]) -> str:
    st = obj.serialized_type
    if st:
        if st.script_id and bytes(st.script_id) in hash_map:
            return hash_map[bytes(st.script_id)]
        if st.old_type_hash and bytes(st.old_type_hash) in hash_map:
            return hash_map[bytes(st.old_type_hash)]
    return ""


def short_class(fq: str) -> str:
    return fq.rsplit(".", 1)[-1] if fq else ""


def resolve_ab_path(sa_root: pathlib.Path, pd_root: pathlib.Path, rel: str) -> pathlib.Path:
    pd = pd_root / rel
    if pd.exists():
        return pd
    return sa_root / rel


def extract_projectiles(
    sa_root: pathlib.Path,
    pd_root: pathlib.Path,
    hash_map: dict[bytes, str],
) -> dict[str, dict[str, Any]]:
    import UnityPy

    proj_ab = resolve_ab_path(sa_root, pd_root, "battle/prefabs/[uc]projectiles.ab")
    env = UnityPy.load(str(proj_ab))

    objs = {o.path_id: o for o in env.objects}
    mb_info: dict[int, tuple[str, dict[str, Any]]] = {}
    for o in env.objects:
        if o.type.name == "MonoBehaviour":
            mb_info[o.path_id] = (resolve_class(o, hash_map), o.read_typetree())

    def is_movement_adjustable(cls_short: str, tt: dict[str, Any], visited: set[int]) -> bool:
        if cls_short in ADJUSTABLE_MOVEMENT_CLASSES:
            return True
        if cls_short in NON_ADJUSTABLE_MOVEMENT_CLASSES:
            return False
        if cls_short == "GroupedMovement":
            subs = tt.get("_movements", [])
            if not subs:
                return False
            for ref in subs:
                pid = ref.get("m_PathID", 0)
                if pid in visited or pid not in mb_info:
                    return False
                visited.add(pid)
                sub_fq, sub_tt = mb_info[pid]
                if not is_movement_adjustable(short_class(sub_fq), sub_tt, visited):
                    return False
            return True
        # MovementSwitchController* wraps movement switches; treat as adjustable
        # unless proven otherwise by explicit _movementAdjustableStatus=NO.
        if cls_short.startswith("MovementSwitchController"):
            return True
        return False

    catalog: dict[str, dict[str, Any]] = {}
    for o in env.objects:
        if o.type.name != "GameObject":
            continue
        gtt = o.read_typetree()
        name = gtt.get("m_Name", "")
        if not name:
            continue

        core_cls = ""
        core_tt: dict[str, Any] | None = None
        move_cls = ""
        move_tt: dict[str, Any] | None = None
        move_pid = 0
        hit_classes: list[str] = []
        collider_radius = 0.0
        box_size: list[float] | None = None

        for comp in gtt.get("m_Component", []):
            cpid = comp["component"]["m_PathID"]
            co = objs.get(cpid)
            if co is None:
                continue
            if co.type.name == "CircleCollider2D":
                ctt = co.read_typetree()
                r = float(ctt.get("m_Radius", 0.0) or 0.0)
                if r > collider_radius:
                    collider_radius = r
            elif co.type.name == "BoxCollider2D":
                ctt = co.read_typetree()
                sz = ctt.get("m_Size", {})
                if isinstance(sz, dict) and (sz.get("x", 0) or sz.get("y", 0)):
                    box_size = [round(float(sz.get("x", 0.0)), 4), round(float(sz.get("y", 0.0)), 4)]
            elif co.type.name == "MonoBehaviour" and cpid in mb_info:
                fq, ctt = mb_info[cpid]
                sc = short_class(fq)
                if sc in PROJECTILE_CORE_CLASSES and core_tt is None:
                    core_cls = sc
                    core_tt = ctt
                elif ("Movement" in sc or sc == "AttachToTarget") and move_tt is None:
                    move_cls = sc
                    move_tt = ctt
                    move_pid = cpid
                elif "HitBehaviour" in sc or "Hitbehaviour" in sc:
                    hit_classes.append(sc)

        if core_tt is None:
            continue

        if not move_cls:
            move_cls = "Stationary"
            move_adj = False
        else:
            move_adj = is_movement_adjustable(move_cls, move_tt or {}, {move_pid})

        main_effect = str(core_tt.get("_mainEffect", "") or "")
        has_main_effect = bool(main_effect)
        adj_status = STATUS_ENUM.get(int(core_tt.get("_movementAdjustableStatus", 0)), "AUTOMATIC")
        elim_status = STATUS_ENUM.get(int(core_tt.get("_eliminatableStatus", 0)), "AUTOMATIC")
        proj_type = PROJECTILE_TYPE_ENUM.get(int(core_tt.get("_projectileType", 0)), "NORMAL")

        if not move_adj:
            can_be_slowed = False
        elif adj_status == "YES":
            can_be_slowed = True
        elif adj_status == "NO":
            can_be_slowed = False
        else:
            can_be_slowed = has_main_effect

        if elim_status == "YES":
            can_be_cleared = True
        elif elim_status == "NO":
            can_be_cleared = False
        else:
            can_be_cleared = can_be_slowed

        speed = 0.0
        turn_speed = 0.0
        move_type = 0
        around_speed = 0.0
        if move_tt is not None:
            speed = float(move_tt.get("_speed", 0.0) or 0.0)
            turn_speed = float(move_tt.get("_turnSpeed", 0.0) or 0.0)
            move_type = int(move_tt.get("_moveType", 0) or 0)
            around_speed = float(move_tt.get("_aroundSpeed", 0.0) or 0.0)

        entry: dict[str, Any] = {
            "projectile_class": core_cls,
            "movement_class": move_cls,
            "movement_adjustable": move_adj,
            "has_main_effect": has_main_effect,
            "adjustable_status": adj_status,
            "eliminatable_status": elim_status,
            "projectile_type": proj_type,
            "can_be_slowed": can_be_slowed,
            "can_be_cleared": can_be_cleared,
            "speed": round(speed, 4),
            "life_time": round(float(core_tt.get("_lifeTime", 0.0) or 0.0), 4),
            "max_hit_num": int(core_tt.get("_maxHitNum", 1) or 0),
        }
        if move_type:
            entry["move_type"] = move_type
        if turn_speed:
            entry["turn_speed"] = round(turn_speed, 4)
        if around_speed:
            entry["around_speed"] = round(around_speed, 4)
        if collider_radius > 0:
            entry["collider_radius"] = round(collider_radius, 4)
        if box_size is not None:
            entry["box_size"] = box_size
        if core_tt.get("_stopAfterFirstHit"):
            entry["stop_after_first_hit"] = True
        if core_tt.get("_stopAfterMaxHit"):
            entry["stop_after_max_hit"] = True
        if core_tt.get("_canHitSameTargetMultipleTimes"):
            entry["can_hit_same_target_multiple_times"] = True
        if hit_classes:
            entry["hit_behaviours"] = sorted(set(hit_classes))

        catalog[name] = entry

    return dict(sorted(catalog.items()))


def collect_proj_keys_from_tt(tt: dict[str, Any]) -> list[str]:
    keys: list[str] = []
    for k, v in tt.items():
        if "proj" not in k.lower():
            continue
        if isinstance(v, str) and v:
            keys.append(v)
        elif isinstance(v, list):
            for item in v:
                if isinstance(item, str) and item:
                    keys.append(item)
    return keys


def extract_unit_bindings_from_ab(
    ab_path: pathlib.Path,
    hash_map: dict[bytes, str],
    prefix: str,
) -> dict[str, dict[str, Any]]:
    import UnityPy

    env = UnityPy.load(str(ab_path))
    go_name: dict[int, str] = {}
    tf_to_go: dict[int, int] = {}
    tf_parent: dict[int, int] = {}
    for o in env.objects:
        if o.type.name == "GameObject":
            go_name[o.path_id] = o.read_typetree().get("m_Name", "")
        elif o.type.name == "Transform":
            tt = o.read_typetree()
            tf_to_go[o.path_id] = tt["m_GameObject"]["m_PathID"]
            tf_parent[o.path_id] = tt["m_Father"]["m_PathID"]
    go_to_tf = {v: k for k, v in tf_to_go.items()}

    def hierarchy_path(go_pid: int) -> list[str]:
        tf = go_to_tf.get(go_pid)
        parts: list[str] = []
        seen: set[int] = set()
        while tf and tf not in seen:
            seen.add(tf)
            parts.append(go_name.get(tf_to_go.get(tf, 0), ""))
            tf = tf_parent.get(tf, 0)
        parts.reverse()
        return parts

    raw_units: dict[str, list[dict[str, Any]]] = {}
    for o in env.objects:
        if o.type.name != "MonoBehaviour":
            continue
        fq = resolve_class(o, hash_map)
        if not fq or fq in NON_ATTACK_SKIP_CLASSES or "EffectEmitter" in fq or "Audio" in fq:
            continue
        sc = short_class(fq)
        tt = o.read_typetree()
        pkeys = collect_proj_keys_from_tt(tt)
        is_atk_ability = (
            "Attack" in sc
            or "Heal" in sc
            or "Projectile" in sc
            or "Emitter" in sc
            or bool(pkeys)
        )
        if not is_atk_ability:
            continue
        gid = tt.get("m_GameObject", {}).get("m_PathID", 0)
        parts = hierarchy_path(gid)
        if not parts or not parts[0].startswith(prefix):
            continue
        root = parts[0]
        rel_path = "/".join(parts[1:]) if len(parts) > 1 else parts[0]
        rec: dict[str, Any] = {
            "path": rel_path,
            "class": sc,
        }
        if pkeys:
            rec["projectile_keys"] = sorted(set(pkeys))
        raw_units.setdefault(root, []).append(rec)

    units: dict[str, dict[str, Any]] = {}
    for root, abilities in raw_units.items():
        # Deduplicate identical ability entries
        dedup: list[dict[str, Any]] = []
        seen_sig: set[str] = set()
        for ab in sorted(abilities, key=lambda x: (x["path"], x["class"])):
            sig = json.dumps(ab, sort_keys=True)
            if sig not in seen_sig:
                seen_sig.add(sig)
                dedup.append(ab)

        # Classify default normal attack from Default/Body/Attack (preferring
        # ranged Attack over melee Combat when a unit defines both), falling
        # back to Default/Body/Combat and non-skill Default abilities.
        def is_default_attack(path: str) -> bool:
            return (
                "Default/Body/Attack" in path
                or path == "Body/Attack"
                or path.startswith("Body/Attack/")
                or path.endswith("/Default/Attack")
                or "/Default/Attack/" in path
            )

        def is_default_combat(path: str) -> bool:
            return (
                "Default/Body/Combat" in path
                or "Mode/Body/Combat" in path
                or path == "Body/Combat"
                or path.startswith("Body/Combat/")
            )

        def is_skill_mode(path: str) -> bool:
            parts = path.split("/")
            if len(parts) >= 2 and parts[0] in ("Modes", "Mode"):
                m = parts[1]
                if m.startswith(("S1", "S2", "S3")) or "Skill" in m:
                    return True
            return "Skills/" in path

        default_atks = [ab for ab in dedup if is_default_attack(ab["path"])]
        if not default_atks:
            default_atks = [ab for ab in dedup if is_default_combat(ab["path"])]
        if not default_atks:
            default_atks = [
                ab
                for ab in dedup
                if ("Default/" in ab["path"] or not is_skill_mode(ab["path"]))
                and ("/Attack" in ab["path"] or "/Combat" in ab["path"] or ab["path"] in ("Attack", "Combat"))
            ]

        normal_proj = ""
        has_default_ranged_proj = False
        has_default_instant = False
        for ab in default_atks:
            pkeys = ab.get("projectile_keys", [])
            if pkeys:
                has_default_ranged_proj = True
                if not normal_proj:
                    normal_proj = pkeys[0]
            elif "Attack" in ab["class"] or "Heal" in ab["class"]:
                has_default_instant = True

        # Fallback: if Default/Body/Attack had no projectile, check other non-skill Default abilities.
        if not has_default_ranged_proj:
            for ab in dedup:
                if "Default/" in ab["path"] and not is_skill_mode(ab["path"]) and ab.get("projectile_keys"):
                    if "Attack" in ab["class"] or "Heal" in ab["class"]:
                        has_default_ranged_proj = True
                        normal_proj = ab["projectile_keys"][0]
                        break

        if has_default_ranged_proj:
            attack_kind = "PROJECTILE"
        elif has_default_instant:
            attack_kind = "INSTANT"
        else:
            attack_kind = "NONE"

        entry: dict[str, Any] = {
            "attack_kind": attack_kind,
            "abilities": dedup,
        }
        if normal_proj:
            entry["normal_projectile_key"] = normal_proj
        units[root] = entry

    return units


def extract_all(ak_data_dir: pathlib.Path, out_path: pathlib.Path) -> dict[str, Any]:
    register_ak_codec()
    sa_root = ak_data_dir / "StreamingAssets" / "AB" / "Windows"
    pd_root = ak_data_dir / "PersistentData" / "Bundles"
    if not sa_root.exists():
        raise FileNotFoundError(f"missing StreamingAssets AB directory: {sa_root}")

    print(f"[1/4] Loading MonoScript hashes from {ak_data_dir / 'globalgamemanagers.assets'}...")
    hash_map = load_monoscript_hashes(ak_data_dir)
    print(f"      loaded {len(hash_map)} MonoScript hashes")

    print("[2/4] Extracting projectiles from [uc]projectiles.ab...")
    projectiles = extract_projectiles(sa_root, pd_root, hash_map)
    print(f"      extracted {len(projectiles)} projectile prefabs")

    print("[3/4] Extracting enemy attack/projectile bindings from battle/enm_pfb_*.ab...")
    enemies: dict[str, dict[str, Any]] = {}
    enm_abs = sorted((sa_root / "battle").glob("enm_pfb_*.ab"))
    for ab in enm_abs:
        use_ab = resolve_ab_path(sa_root, pd_root, f"battle/{ab.name}")
        enemies.update(extract_unit_bindings_from_ab(use_ab, hash_map, "enemy_"))
    enemies = dict(sorted(enemies.items()))
    print(f"      extracted {len(enemies)} enemy prefabs across {len(enm_abs)} bundles")

    print("[4/4] Extracting operator attack/projectile bindings from charpack/char_*.ab...")
    operators: dict[str, dict[str, Any]] = {}
    char_abs = sorted((sa_root / "charpack").glob("char_*.ab"))
    for ab in char_abs:
        use_ab = resolve_ab_path(sa_root, pd_root, f"charpack/{ab.name}")
        operators.update(extract_unit_bindings_from_ab(use_ab, hash_map, "char_"))
    operators = dict(sorted(operators.items()))
    print(f"      extracted {len(operators)} operator prefabs across {len(char_abs)} bundles")

    # Summary stats
    slowable_cnt = sum(1 for p in projectiles.values() if p["can_be_slowed"])
    clearable_cnt = sum(1 for p in projectiles.values() if p["can_be_cleared"])
    enm_proj = sum(1 for e in enemies.values() if e["attack_kind"] == "PROJECTILE")
    enm_inst = sum(1 for e in enemies.values() if e["attack_kind"] == "INSTANT")
    op_proj = sum(1 for op in operators.values() if op["attack_kind"] == "PROJECTILE")
    op_inst = sum(1 for op in operators.values() if op["attack_kind"] == "INSTANT")

    payload = {
        "schema_version": 1,
        "stats": {
            "projectiles_total": len(projectiles),
            "projectiles_slowable": slowable_cnt,
            "projectiles_clearable": clearable_cnt,
            "enemies_total": len(enemies),
            "enemies_default_projectile": enm_proj,
            "enemies_default_instant": enm_inst,
            "operators_total": len(operators),
            "operators_default_projectile": op_proj,
            "operators_default_instant": op_inst,
        },
        "projectiles": projectiles,
        "enemies": enemies,
        "operators": operators,
    }

    out_path.parent.mkdir(parents=True, exist_ok=True)
    out_path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"\nWrote {out_path} ({out_path.stat().st_size:,} bytes)")
    print("Stats:", json.dumps(payload["stats"], ensure_ascii=False))
    return payload


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Extract Arknights client projectile taxonomy and unit bindings to data/projectiles.json"
    )
    parser.add_argument(
        "--client-data",
        default=os.environ.get("ARKNIGHTS_CLIENT_DATA", r"E:\Arknights\Arknights_Data"),
        help="Path to local Arknights_Data directory (default: $ARKNIGHTS_CLIENT_DATA or E:\\Arknights\\Arknights_Data)",
    )
    parser.add_argument(
        "--out",
        default=str(pathlib.Path(__file__).resolve().parent.parent / "data" / "projectiles.json"),
        help="Output JSON path (default: data/projectiles.json)",
    )
    args = parser.parse_args()
    extract_all(pathlib.Path(args.client_data), pathlib.Path(args.out))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
