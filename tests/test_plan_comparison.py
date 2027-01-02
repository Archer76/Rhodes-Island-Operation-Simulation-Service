import unittest
from tools.check_plan_go import DEPLOY_FIELDS, diff_plan


class PlanComparisonTest(unittest.TestCase):
    def setUp(self):
        self.row = dict.fromkeys(DEPLOY_FIELDS)
        self.row.update(position=[1, 2], mastery=0)
        self.expected = dict(stage="1-7", title="", notes="", deploys=[self.row],
                             skills=[], retreats=[])
        self.actual = dict(self.expected, deploys=[self.row.copy()])

    def test_omitted_mastery_matches_python_default(self):
        self.actual["deploys"][0].pop("mastery")
        self.assertEqual(diff_plan(self.actual, self.expected), [])

    def test_omitted_mastery_still_detects_training_difference(self):
        self.actual["deploys"][0].pop("mastery")
        self.row["mastery"] = 2
        self.assertIn("mastery", diff_plan(self.actual, self.expected)[0])

    def test_explicit_null_is_not_zero(self):
        self.actual["deploys"][0]["mastery"] = None
        self.assertIn("mastery", diff_plan(self.actual, self.expected)[0])
