from __future__ import annotations

import tempfile
import unittest
from pathlib import Path
from unittest import mock

from ak_tactic.gamedata import source
from tools import rios_bridge


class _FlakySource:
    def __init__(self, fail_first: int, err_msg: str, payload_size: int = 2048) -> None:
        self.left = fail_first
        self.err_msg = err_msg
        self.payload_size = payload_size
        self.calls: list[str] = []

    def download_to_cache(self, rel_path: str) -> tuple[int, bool]:
        self.calls.append(rel_path)
        if self.left > 0:
            self.left -= 1
            raise source.GamedataError(self.err_msg)
        return self.payload_size, True


class TestGamedataEnemyDbResilience(unittest.TestCase):
    def test_download_with_retry_recovers_from_transient_errors(self) -> None:
        flaky = _FlakySource(2, "下载失败：https://map.ark-nights.com/x\n  <urlopen error [SSL: EOF]>")
        sleeps: list[float] = []
        size, fetched = source.download_with_retry(
            flaky,
            "levels/enemydata/enemy_database.json",
            retries=3,
            base_delay=0.5,
            sleep=sleeps.append,
        )
        self.assertEqual((size, fetched), (2048, True))
        self.assertEqual(len(flaky.calls), 3)
        self.assertEqual(sleeps, [0.5, 1.0])

    def test_download_with_retry_does_not_retry_404(self) -> None:
        missing = _FlakySource(99, "镜像里没有这个文件：https://map.ark-nights.com/x")
        sleeps: list[float] = []
        with self.assertRaises(source.GamedataError):
            source.download_with_retry(
                missing,
                "levels/enemydata/enemy_database.json",
                retries=3,
                sleep=sleeps.append,
            )
        self.assertEqual(len(missing.calls), 1)
        self.assertEqual(sleeps, [])

    def test_download_with_retry_bounds_attempts(self) -> None:
        forever = _FlakySource(99, "下载失败：timeout")
        sleeps: list[float] = []
        with self.assertRaises(source.GamedataError):
            source.download_with_retry(
                forever,
                "levels/enemydata/enemy_database.json",
                retries=2,
                sleep=sleeps.append,
            )
        self.assertEqual(len(forever.calls), 3)
        self.assertEqual(len(sleeps), 2)

    def test_ensure_engine_files_skips_network_when_cached(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            src = source.GameDataSource(cache_dir=Path(td))
            enemy_rel = "levels/enemydata/enemy_database.json"
            local = src.local_path(enemy_rel)
            local.parent.mkdir(parents=True, exist_ok=True)
            local.write_bytes(b'{"enemies": []}')

            with mock.patch.object(src, "_download", side_effect=AssertionError("should not download")):
                res = source.ensure_engine_files(src=src, sleep=lambda _: None)

            self.assertEqual(res, [(enemy_rel, len(b'{"enemies": []}'), False)])

    def test_ensure_engine_files_downloads_when_missing(self) -> None:
        flaky = _FlakySource(1, "下载失败：connection reset", payload_size=7000385)
        res = source.ensure_engine_files(src=flaky, retries=2, sleep=lambda _: None)
        self.assertEqual(res, [("levels/enemydata/enemy_database.json", 7000385, True)])
        self.assertEqual(len(flaky.calls), 2)

    def test_bridge_ensure_level_ensures_engine_files_and_preserves_response(self) -> None:
        fake_level = {
            "level": "main_09-12",
            "data_path": "obt/main/level_main_09-12.json",
            "cached": True,
            "bytes": 12345,
        }
        with mock.patch("ak_tactic.gamedata.levels.ensure_level_file", return_value=fake_level) as m_lvl, \
             mock.patch("ak_tactic.gamedata.source.ensure_engine_files", return_value=[]) as m_eng:
            out = rios_bridge.cmd_ensure_level({"level": "main_09-12"})

        m_lvl.assert_called_once_with("main_09-12")
        m_eng.assert_called_once_with()
        self.assertEqual(out, fake_level)


if __name__ == "__main__":
    unittest.main()
