# -*- coding: utf-8 -*-
"""离线单元测试：多线程源表下载、ProgressWriter 并发安全、数据包回退链、同步脚本变更判据。"""

from __future__ import annotations

import concurrent.futures
import json
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from ak_tactic.gamedata.source import (  # noqa: E402
    ENGINE_FILES,
    GAMEDATA_TABLES,
    GamedataError,
    fetch_gamedata_tables,
)
from ak_tactic.progress import ProgressWriter  # noqa: E402
from ak_tactic.updates import parse_pack_meta  # noqa: E402
from tools.sync_wiki_datapack import _parse_version_tag, has_upstream_changed  # noqa: E402


class _FakeSource:
    def __init__(self, *, fail_once: set[str] | None = None, fail_404: set[str] | None = None,
                 delay: float = 0.02) -> None:
        self.fail_once = set(fail_once or ())
        self.fail_404 = set(fail_404 or ())
        self.delay = delay
        self._lock = threading.Lock()
        self.calls: dict[str, int] = {}
        self.active = 0
        self.max_active = 0

    def download_to_cache(self, rel_path: str) -> tuple[int, bool]:
        with self._lock:
            self.calls[rel_path] = self.calls.get(rel_path, 0) + 1
            self.active += 1
            self.max_active = max(self.max_active, self.active)
            should_fail_once = rel_path in self.fail_once
            if should_fail_once:
                self.fail_once.remove(rel_path)
            is_404 = rel_path in self.fail_404
        try:
            time.sleep(self.delay)
            if is_404:
                raise GamedataError(f"镜像里没有这个文件：{rel_path}")
            if should_fail_once:
                raise GamedataError(f"瞬时超时：{rel_path}")
            return 1024, True
        finally:
            with self._lock:
                self.active -= 1

    def level_index(self) -> dict:
        time.sleep(self.delay)
        return {"main_01-07": {"code": "1-7", "data_path": "obt/main/level_main_01-07.json"}}


class TestParallelAndSync(unittest.TestCase):
    def test_parallel_fetch_gamedata_tables_succeeds_and_retries(self) -> None:
        gh = _FakeSource(fail_once={GAMEDATA_TABLES[0]}, delay=0.03)
        ark = _FakeSource(delay=0.03)
        with tempfile.TemporaryDirectory(prefix="rios-par-") as td:
            pf = Path(td) / "progress.jsonl"
            pw = ProgressWriter(str(pf))
            rc = fetch_gamedata_tables(
                pw, log=lambda *a: None, retries=2, sleep=lambda _: None,
                workers=6, gh_src=gh, ark_src=ark,
            )
            self.assertEqual(rc, 0)
            # 确认确实发生了并发执行
            self.assertGreaterEqual(gh.max_active, 2)
            # 瞬时失败项应重试后成功（调用 2 次）
            self.assertEqual(gh.calls[GAMEDATA_TABLES[0]], 2)
            # 进度文件每一行都必须是合法 JSON
            lines = [ln for ln in pf.read_text(encoding="utf-8").splitlines() if ln.strip()]
            self.assertGreaterEqual(len(lines), len(GAMEDATA_TABLES) + len(ENGINE_FILES) + 1)
            events = [json.loads(ln) for ln in lines]
            self.assertEqual(events[-1]["done"], len(GAMEDATA_TABLES) + len(ENGINE_FILES) + 1)

    def test_parallel_fetch_404_no_retry_and_returns_nonzero(self) -> None:
        missing = GAMEDATA_TABLES[1]
        gh = _FakeSource(fail_404={missing}, delay=0.01)
        ark = _FakeSource(delay=0.01)
        rc = fetch_gamedata_tables(
            None, log=lambda *a: None, retries=3, sleep=lambda _: None,
            workers=4, gh_src=gh, ark_src=ark,
        )
        self.assertEqual(rc, 1)
        self.assertEqual(gh.calls[missing], 1)

    def test_progress_writer_thread_safety(self) -> None:
        with tempfile.TemporaryDirectory(prefix="rios-pw-") as td:
            pf = Path(td) / "p.jsonl"
            pw = ProgressWriter(str(pf))

            def worker(i: int) -> None:
                for j in range(20):
                    pw.tick("step", i * 20 + j, 200, bytes_=1024 * j)

            with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
                list(pool.map(worker, range(10)))

            lines = [ln for ln in pf.read_text(encoding="utf-8").splitlines() if ln.strip()]
            self.assertEqual(len(lines), 200)
            for ln in lines:
                obj = json.loads(ln)
                self.assertEqual(obj["ev"], "tick")

    def test_parse_pack_meta_gitee_and_github(self) -> None:
        ver, url = parse_pack_meta("gitee", json.dumps({"version": "data-v1.0", "zip_name": "rios-data-latest.zip"}))
        self.assertEqual(ver, "data-v1.0")
        self.assertTrue(url.endswith("/raw/main/rios-data-latest.zip"))

        ver2, url2 = parse_pack_meta("github", json.dumps({
            "tag_name": "data-v1.1",
            "assets": [{"name": "rios-data-v1.1.zip", "browser_download_url": "https://gh/a.zip"}],
        }))
        self.assertEqual(ver2, "data-v1.1")
        self.assertEqual(url2, "https://gh/a.zip")

    def test_sync_change_detection(self) -> None:
        changed, _ = has_upstream_changed({}, {"data_version": "VersionControl:77.4.0", "theresa_build": "b1"})
        self.assertTrue(changed)
        changed2, _ = has_upstream_changed(
            {"data_version": "VersionControl:77.4.0", "theresa_build": "b1"},
            {"data_version": "VersionControl:77.4.0", "theresa_build": "b1"},
        )
        self.assertFalse(changed2)
        changed3, _ = has_upstream_changed(
            {"data_version": "VersionControl:77.4.0", "theresa_build": "b1"},
            {"data_version": "VersionControl:77.5.0", "theresa_build": "b1"},
        )
        self.assertTrue(changed3)
        self.assertEqual(_parse_version_tag("Stream://x\nVersionControl:77.5.0"), "data-v77.5.0")


if __name__ == "__main__":
    unittest.main()
