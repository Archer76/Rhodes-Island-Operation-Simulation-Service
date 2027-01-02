"""Generated fixtures only. No client assets are required."""
import base64
from copy import deepcopy
import json
from pathlib import Path
import shutil
import struct
import subprocess
import unittest

from tools.extract_anim_timing import index_attacks, normal_attack, operator_timelines

ROOT = Path(__file__).resolve().parents[1]


def skeleton(version):
    """One event definition and a two-hit animation, without geometry."""
    old = version.startswith("3.")
    physics = version.startswith("4.2.")
    header = (b"\x01" if old else bytes(8)) + bytes([len(version)+1]) + version.encode()
    bounds = bytes(21 if physics else 17)
    strings = b"\x01\x09OnAttack"
    empty_sections = bytes(8 if physics else 7)
    events = b"\x01" + (b"\x09OnAttack" if physics else b"\x01") + bytes(7)
    animation = b"\x01\x07Attack" + (b"" if old else b"\x01")
    timelines = bytes(8 if physics else 7) + b"\x02"
    hits = b"".join(struct.pack(">f", t) + bytes(7) for t in (0.1, 0.5))
    return header + bounds + strings + empty_sections + events + animation + timelines + hits


class AnimationTimingTests(unittest.TestCase):
    def setUp(self):
        self.unit = dict(
            bindings=[dict(path="Modes/Default/Body/Attack", animKey="Attack",
                           **{"class": "RangedAttack"})],
            views=[dict(states=[dict(animKey="Attack", animName="A", speed=1, loop=0)],
                        clips={"A": dict(on_attack=[7], duration=22)})],
        )

    def test_prefab_mapping(self):
        self.assertEqual(normal_attack(self.unit), dict(on_attack=[7], duration=22))
        self.unit["bindings"][0]["animKey"] = ""
        self.assertIsNone(normal_attack(self.unit))

    def test_hybrid_requires_both_actions(self):
        self.unit["bindings"].append(dict(path="Modes/Default/Body/Combat", animKey="Combat",
                                          **{"class": "MeleeAttack"}))
        view = self.unit["views"][0]
        view["states"].append(dict(animKey="Combat", animName="B", speed=1, loop=0))
        view["clips"]["B"] = dict(on_attack=[5], duration=20)
        units = {"enemy_test": self.unit, "char_test": self.unit}
        self.assertEqual(index_attacks(units), {"enemy_test/Attack": view["clips"]["A"],
                                                "enemy_test/Combat": view["clips"]["B"]})
        view["clips"]["B"]["on_attack"].append(6)
        self.assertEqual(index_attacks(units), {})

    def test_operator_timelines(self):
        binding = self.unit["bindings"][0]
        binding.update(timeMode=0, maxAnimScale=1.5)
        self.unit["bindings"].append(dict(binding, path="Modes/S2/Body/Attack",
                                          **{"class": "RangedHeal"}))
        units = {"char_test": self.unit, "token_test": self.unit}
        index = operator_timelines(units)
        self.assertEqual(set(index), {"char_test", "char_test/S2", "token_test", "token_test/S2"})
        self.assertTrue(index["char_test/S2"]["healing"])
        self.assertFalse(index["char_test"]["healing"])
        self.assertEqual(index["token_test"]["max_scale"], 1.5)
        binding["timeMode"] = 1
        self.assertNotIn("char_test", operator_timelines(units))
        binding.update(timeMode=0, upAnimKey="missing")
        self.assertNotIn("char_test", operator_timelines(units))

    def test_operator_multihit_is_preserved(self):
        self.unit["bindings"][0].update(timeMode=0, maxAnimScale=1)
        self.unit["views"][0]["clips"]["A"]["on_attack"] = [2, 10]
        index = operator_timelines({"char_test": self.unit})
        self.assertEqual(index["char_test"]["on_attack"], [2, 10])

    def test_skill_replacement_scoped_to_slot(self):
        unit = self.unit
        b = unit["bindings"][0]
        b.update(timeMode=0, maxAnimScale=1)
        unit["bindings"].extend([
            dict(b, path="Modes/s3/Body/Attack"),
            dict(path="Modes/S3", replaceAnimPairs=[dict(fromAnimKey="Attack", toAnimKey="Skill")])
        ])
        view = unit["views"][0]
        view["states"].append(dict(animKey="Skill", animName="B", speed=1, loop=0))
        view["clips"]["B"] = dict(duration=20, on_attack=[12])
        index = operator_timelines({"char_test": unit})
        self.assertEqual(index["char_test"]["on_attack"], [7])
        self.assertEqual(index["char_test/S3"]["on_attack"], [12])
        unit["bindings"].append(dict(b, path="Modes/S3/Body/Combat", animKey="missing"))
        self.assertNotIn("char_test/S3", operator_timelines({"char_test": unit}))

    def test_view_conflict(self):
        other = deepcopy(self.unit["views"][0])
        self.unit["views"].append(other)
        other["clips"]["A"]["duration"] += 1
        self.assertIsNone(normal_attack(self.unit))

    def test_multihit_excluded(self):
        self.unit["views"][0]["clips"]["A"]["on_attack"].append(9)
        self.assertIsNone(normal_attack(self.unit))

    def test_mode_switch_excluded(self):
        self.unit["bindings"].append(dict(path="Modes/S1", replaceAnimPairs=[{}]))
        self.assertIsNone(normal_attack(self.unit))

    @unittest.skipUnless(shutil.which("node") and (ROOT / "out/spine/node_modules").exists(),
                         "optional local Spine runtimes unavailable")
    def test_binary_and_json_events(self):
        versions = ["3.8.99", "4.0.64", "4.1.24", "4.2.40"]
        payloads = [skeleton(v) for v in versions]
        payloads.append(json.dumps(dict(
            skeleton=dict(spine=versions[0]), bones=[dict(name="root")],
            events=dict(OnAttack={}),
            animations=dict(Attack=dict(events=[dict(time=t, name="OnAttack")
                                                for t in (0.1, 0.5)])),
        )).encode())
        result = subprocess.run(
            ["node", "tools/spine_timing.cjs", "out/spine"], cwd=ROOT, check=True,
            input=b"".join(base64.b64encode(p) + b"\n" for p in payloads),
            stdout=subprocess.PIPE, timeout=30,
        )
        rows = result.stdout.splitlines()
        self.assertEqual(len(rows), len(payloads))
        for row, version in zip(rows, versions + versions[:1]):
            with self.subTest(version=version):
                data = json.loads(row)
                self.assertEqual(data.get("version"), version, data)
                clip = data["clips"]["Attack"]
                self.assertEqual(clip["on_attack"], [3, 15])
                self.assertEqual(clip["duration"], 15)
