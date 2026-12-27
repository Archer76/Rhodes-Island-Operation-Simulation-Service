import unittest

from tools.import_maa_static import convert


class StaticCopilotTests(unittest.TestCase):
    def setUp(self):
        unlock = {"phase": "PHASE_1", "level": 1}
        self.chars = {"char_test": {
            "name": "A", "skills": [{"unlockCond": unlock}],
            "phases": [{"maxLevel": x} for x in (50, 80, 90)],
            "allSkillLvlup": [{"unlockCond": unlock}] * 6,
        }}
        self.mods = {"x": {
            "charId": "char_test", "typeName2": "X", "uniEquipId": "mod",
            "unlockEvolvePhase": "PHASE_2", "unlockLevel": 60,
            "unlockFavors": {"1": 0, "2": 2732, "3": 10070},
        }}
        self.req = {"skill_level": 7, "module": 1}
        self.job = {
            "stage_name": "hard_11-04",
            "opers": [{"name": "A", "skill": 1, "requirements": self.req}],
            "actions": [{"type": "Deploy", "name": "A", "location": [2, 3],
                         "direction": "Up"}],
        }

    def read(self, **kwargs):
        p, audit = convert(self.job, self.chars, self.mods, **kwargs)
        self.assertEqual(p["stage"], "H11-4")
        return p["deploys"][0]

    def test_defaults_and_explicit_overrides(self):
        d = self.read()
        self.assertEqual((d["trust"], d["module_level"], d["level"]), (100, 3, 60))
        self.req.update(module_level=2, level=75, potentiality=3)
        d = self.read()
        self.assertEqual((d["module_level"], d["level"], d["potential"]), (2, 75, 3))
        self.assertEqual(self.read(minimum=True)["trust"], 25)

    def test_no_module_invented(self):
        self.req["module"] = -1
        d = self.read()
        self.assertNotIn("module", d)
        self.assertEqual(d["trust"], 100)

    def test_do_not_drop_conditions(self):
        self.job["actions"][0]["kills"] = 3
        with self.assertRaises(ValueError):
            self.read()

    def test_conflicting_level(self):
        self.req.update(level=59)
        with self.assertRaises(ValueError):
            self.read()

