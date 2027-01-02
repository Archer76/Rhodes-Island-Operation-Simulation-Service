"""Offline Spine timing and battle prefab bindings. See docs/animation-timing.md."""
import argparse
import base64
import json
import os
import subprocess
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

from tools import extract_projectiles as ab


def ref(obj, pointer):
    file_id = pointer["m_FileID"]
    asset = obj.assets_file
    name = asset.externals[file_id - 1].path.split("/")[-1] if file_id else asset.name
    return name.lower(), pointer["m_PathID"]


def init(hashes, modules):
    global classes, decoder
    classes = hashes
    ab.register_ak_codec()
    decoder = subprocess.Popen(
        ["node", str(Path(__file__).with_name("spine_timing.cjs")), modules],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE,
    )


def read_bundle(path):
    import UnityPy
    env = UnityPy.load(str(path))
    names, parents, transforms, objects, links, clips = {}, {}, {}, [], {}, {}
    for obj in env.objects:
        kind = obj.type.name
        pid = obj.path_id
        key = (obj.assets_file.name.lower(), pid)
        if kind == "TextAsset":
            asset = obj.read()
            if asset.m_Name.startswith("build_"):
                continue
            if asset.m_Name.endswith(".skel") or asset.m_Script.startswith('{"skeleton":'):
                raw = asset.m_Script.encode("utf8", "surrogateescape")
                decoder.stdin.write(base64.b64encode(raw) + b"\n")
                decoder.stdin.flush()
                clips[key] = dict(json.loads(decoder.stdout.readline()), source=asset.m_Name)
        elif kind == "GameObject":
            names[pid] = obj.read_typetree()["m_Name"]
        elif kind == "Transform":
            t = obj.read_typetree()
            parents[pid] = t["m_Father"]["m_PathID"]
            transforms[pid] = t["m_GameObject"]["m_PathID"]
        elif kind == "MonoBehaviour":
            cls = ab.short_class(ab.resolve_class(obj, classes))
            t = obj.read_typetree()
            if cls in ("SkeletonDataAsset", "SkeletonAnimation"):
                links[key] = ref(obj, t["skeletonJSON" if cls == "SkeletonDataAsset" else "skeletonDataAsset"])
            elif "_animations" in t or "_animKey" in t or t.get("_replaceAnimPairs") or "_oneshotAnim" in t:
                objects.append((obj, cls, t))

    reverse = {go: tf for tf, go in transforms.items()}
    units = {}
    for obj, cls, t in objects:
        tf = reverse.get(t["m_GameObject"]["m_PathID"])
        parts = []
        while tf:
            parts.append(names[transforms[tf]])
            tf = parents[tf]
        if not parts:
            continue
        root = parts.pop()
        if path.parent.name == "chararts":
            root = path.stem
        if not root.startswith(("enemy_", "char_", "token_")):
            continue
        unit = units.setdefault(root, {"bindings": [], "views": []})
        record = {"path": "/".join(reversed(parts)), "class": cls}
        for field in ("_animKey", "_endAnimKey", "_upAnimKey", "_downAnimKey",
                      "_timeMode", "_maxAnimScale", "_replaceAnimPairs", "_beginAnim", "_oneshotAnim", "_endAnim"):
            if t.get(field) or (field in ("_animKey", "_timeMode") and field in t):
                record[field[1:]] = t[field]
        if "animKey" in record or "replaceAnimPairs" in record or "oneshotAnim" in record:
            unit["bindings"].append(record)
        for side in ("front", "back", "skeleton"):
            pointer = t.get("_" + side, {})
            if not isinstance(pointer, dict):
                continue
            pointer = pointer.get("skeleton", pointer)
            if pointer.get("m_PathID") and "_animations" in t:
                unit["views"].append(dict(record, side=side, link=ref(obj, pointer),
                                          states=t["_animations"]))
    return units, links, clips


def bundles(client):
    base = client / "StreamingAssets/AB/Windows"
    patch = client / "PersistentData/Bundles"
    for pattern in ("battle/enm_pfb_*.ab", "refs/arts/enm_art_*.ab",
                    "charpack/char_*.ab", "chararts/char_*.ab",
                    "pkgrps/btl_pfb_tokens_*.ab", "chararts/token_*.ab"):
        paths = {p.relative_to(root) for root in (base, patch) for p in root.glob(pattern)}
        if not paths and "token" not in pattern:
            raise FileNotFoundError(pattern)
        for rel in sorted(paths):
            yield ab.resolve_ab_path(base, patch, rel)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, default=os.getenv(
        "ARKNIGHTS_CLIENT_DATA", "E:/Arknights/Arknights_Data"))
    parser.add_argument("--modules", default="out/spine")
    parser.add_argument("--out", type=Path, default=Path("data/anim_timing.json"))
    parser.add_argument("--jobs", type=int, default=4)
    args = parser.parse_args()
    if args.out.suffix != ".json":
        parser.error("--out must be a .json file")
    ab.register_ak_codec()
    hashes = ab.load_monoscript_hashes(args.client)
    units, links, clips = {}, {}, {}
    with ProcessPoolExecutor(args.jobs, initializer=init, initargs=(hashes, args.modules)) as pool:
        for i, (batch, refs, data) in enumerate(pool.map(read_bundle, bundles(args.client))):
            if i % 100 == 0:
                print(i, len(units), len(clips), flush=True)
            if links.keys() & refs.keys() or clips.keys() & data.keys():
                raise ValueError("Duplicate Unity object reference across bundles")
            links.update(refs)
            clips.update(data)
            for key, unit in batch.items():
                target = units.setdefault(key, {"bindings": [], "views": []})
                for field in unit:
                    target[field].extend(unit[field])
    write_catalog(args.out, units, links, clips)


def normal_attack(unit, action=None):
    """Only unambiguous ordinary attacks with matching views and no mode switches."""
    paths = {prefix + action for prefix in (
        "Modes/Default/Body/", "Mode/Default/Body/", "Default/Body/", "Mode/Body/", "Body/"
    ) for action in ("Attack", "Combat")}
    candidates = [b for b in unit["bindings"] if b["path"] in paths and "animKey" in b]
    if action is not None:
        if len(candidates) != 2:
            return None
        by_action = {b["path"].rsplit("/", 1)[1]: b for b in candidates}
        if (set(by_action) != {"Attack", "Combat"}
                or by_action["Attack"]["class"] != "RangedAttack"
                or by_action["Combat"]["class"] != "MeleeAttack"
                or by_action["Attack"]["path"].rsplit("/", 1)[0] != by_action["Combat"]["path"].rsplit("/", 1)[0]):
            return None
        candidates = [by_action[action]]
    if len(candidates) != 1 or not unit["views"]:
        return None
    ability = candidates[0]
    if not ability["animKey"] or ability["class"] not in ("MeleeAttack", "RangedAttack"):
        return None
    if any(k in ability for k in ("upAnimKey", "downAnimKey")):
        return None
    if any("replaceAnimPairs" in b or (
            b.get("animKey") and "/Body/" in b["path"] and b["path"] not in paths
            and not b["path"].startswith(("Modes/S1/", "Modes/S2/", "Modes/S3/")))
           for b in unit["bindings"]):
        return None
    result = None
    for view in unit["views"]:
        states = [s for s in view["states"] if s["animKey"] == ability["animKey"]]
        if len(states) != 1 or states[0]["speed"] != 1 or states[0]["loop"]:
            return None
        clip = view["clips"].get(states[0]["animName"])
        if not clip or len(clip["on_attack"]) != 1 or clip["duration"] <= 0:
            return None
        timing = {k: clip[k] for k in ("on_attack", "duration")}
        if result is not None and result != timing:
            return None
        result = timing
    return result


def index_attacks(units):
    result = {}
    for key, unit in units.items():
        normal = normal_attack(unit)
        if normal:
            result[key] = normal
        elif key.startswith("enemy_"):
            pair = {key + "/" + mode: normal_attack(unit, mode)
                    for mode in ("Attack", "Combat")}
            if all(pair.values()):
                result.update(pair)
    return result


def operator_timelines(units):
    """Resolve explicit default and skill slots. Never infer a replacement animation."""
    result = {}
    modes = {"modes/default": "", "modes/defaultmode": "", "": "",
             **{f"modes/s{i}": f"/S{i}" for i in range(1, 4)}}
    for key, unit in units.items():
        if not key.startswith(("char_", "token_")) or not unit["views"]:
            continue
        groups = {}
        for b in unit["bindings"]:
            if "animKey" not in b:
                continue
            parts = b["path"].lower().split("/")
            mode = "/".join(parts[:-2])
            if (len(parts) >= 2 and parts[-2] == "body" and mode in modes
                    and parts[-1] in ("attack", "heal", "combat")):
                groups.setdefault(modes[mode], []).append((mode, b))
        for suffix, bindings in groups.items():
            actions = [bound_timeline(unit, mode, b) for mode, b in bindings]
            if actions[0] and all(a == actions[0] for a in actions):
                result[key + suffix] = actions[0]
    return result


def bound_timeline(unit, mode, b):
    if (not b["animKey"] or b.get("timeMode") != 0 or b.get("maxAnimScale", 0) < .1
            or b["class"] not in ("MeleeAttack", "RangedAttack", "RangedHeal", "Heal",
                                  "MultiRangedAttack", "MultiMeleeAttack")):
        return None
    keys = {b[k] for k in ("animKey", "upAnimKey", "downAnimKey") if b.get(k)}
    replacements = {}
    for binding in unit["bindings"]:
        path = binding["path"].lower()
        for pair in binding.get("replaceAnimPairs", []):
            source, target = pair.get("fromAnimKey"), pair.get("toAnimKey")
            if not source or not target:
                return None
            if path != mode:
                if not path.startswith("modes/") and source in keys:
                    return None
                continue
            if source in replacements and replacements[source] != target:
                return None
            replacements[source] = target
    names = {replacements.get(k, k) for k in keys}
    if names.intersection(replacements):
        return None
    clips = [resolve_events(view, name) for view in unit["views"] for name in names]
    if not clips[0] or not all(c == clips[0] for c in clips):
        return None
    return dict(clips[0], max_scale=b["maxAnimScale"],
                healing=b["class"] in ("Heal", "RangedHeal"))


def resolve_events(view, key):
    states = [s for s in view["states"] if s["animKey"] == key]
    if len(states) != 1 or states[0]["loop"] or states[0]["speed"] != 1:
        return None
    clip = view["clips"].get(states[0]["animName"])
    if not clip or not clip["on_attack"] or clip["duration"] <= 0:
        return None
    return {k: clip[k] for k in ("on_attack", "duration", "event_seconds", "duration_seconds")
            if k in clip}


def write_catalog(path, units, links, clips):
    catalog = {"schema": 1, "fps": 30, "units": units, "normal": {}}
    for key, unit in units.items():
        for view in unit["views"]:
            link = view.pop("link")
            data = clips.get(links.get(links.get(link)))
            if not data or "error" in data:
                raise ValueError(f"{key} {view['side']}: {data or link}")
            view.update(data)
    catalog["normal"] = index_attacks(units)
    catalog["operators"] = operator_timelines(units)
    if not catalog["normal"]:
        raise ValueError("No usable attacks")
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(catalog, ensure_ascii=False, sort_keys=True,
                              allow_nan=False, separators=(",", ":")), encoding="utf8")
    tmp.replace(path)
    print(f"{len(units)} units, {len(catalog['normal'])} normal attacks -> {path}")


if __name__ == "__main__":
    main()
