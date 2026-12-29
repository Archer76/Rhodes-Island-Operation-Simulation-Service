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

    def test_github_base_falls_back_to_arknights_assets_and_shares_cache(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            src = source.GameDataSource(base=source.GITHUB_BASE, cache_dir=Path(td))
            self.assertEqual(src.fallback_bases, (source.GITHUB_FALLBACK_BASE,))
            seen_urls: list[str] = []

            def fake_download(url: str, *, accept: str = "application/json,*/*",
                              timeout: float | None = None) -> bytes:
                seen_urls.append(url)
                if "Kengxxiao" in url:
                    raise source.GamedataError(f"下载失败 HTTP 503：{url}")
                return b'{"ok": true}'

            with mock.patch.object(src, "_download", side_effect=fake_download):
                data = src.fetch_json("excel/range_table.json")

            self.assertEqual(data, {"ok": True})
            self.assertEqual(len(seen_urls), 2)
            self.assertIn("Kengxxiao/ArknightsGameData/master/zh_CN/gamedata/excel/range_table.json", seen_urls[0])
            self.assertIn("ArknightsAssets/ArknightsGamedata/master/cn/gamedata/excel/range_table.json", seen_urls[1])
            cached = Path(td) / "raw.githubusercontent.com" / "excel" / "range_table.json"
            self.assertTrue(cached.is_file())

    def test_github_fallback_all_404_still_skips_retry(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            src = source.GameDataSource(base=source.GITHUB_BASE, cache_dir=Path(td))
            seen_urls: list[str] = []

            def fake_404(url: str, *, accept: str = "application/json,*/*",
                         timeout: float | None = None) -> bytes:
                seen_urls.append(url)
                raise source.GamedataError(f"镜像里没有这个文件：{url}")

            sleeps: list[float] = []
            with mock.patch.object(src, "_download", side_effect=fake_404):
                with self.assertRaises(source.GamedataError) as ctx:
                    source.download_with_retry(
                        src, "excel/nonexistent.json", retries=3, sleep=sleeps.append
                    )

            self.assertEqual(len(seen_urls), 2)
            self.assertEqual(sleeps, [])
            self.assertIn("镜像里没有这个文件", str(ctx.exception))
            self.assertIn("已尝试 2 个镜像", str(ctx.exception))

    def test_non_github_or_empty_fallback_does_not_probe_fallback_mirror(self) -> None:
        ark = source.GameDataSource(base=source.DEFAULT_BASE)
        self.assertEqual(ark.fallback_bases, ())
        gh_no_fb = source.GameDataSource(base=source.GITHUB_BASE, fallback_bases=())
        self.assertEqual(gh_no_fb.fallback_bases, ())

    def test_updates_falls_back_to_arknights_assets_version_url(self) -> None:
        from ak_tactic import updates

        seen: list[str] = []

        def fake_fetch(url: str, timeout: float = 20.0) -> str:
            seen.append(url)
            if url == updates.VERSION_URL:
                raise OSError("primary down")
            if url == updates.VERSION_FALLBACK_URL:
                return "VersionControl:78.0.0"
            raise AssertionError(f"unexpected url: {url}")

        with tempfile.TemporaryDirectory() as td:
            res = updates.check_updates(data_dir=Path(td), db_path=Path(td) / "none.sqlite",
                                        fetcher=fake_fetch, packs=False)

        self.assertTrue(res["checked"])
        self.assertEqual(res["data_remote"], "VersionControl:78.0.0")
        self.assertEqual(seen, [updates.VERSION_URL, updates.VERSION_FALLBACK_URL])


if __name__ == "__main__":
    unittest.main()
