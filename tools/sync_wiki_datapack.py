# -*- coding: utf-8 -*-
"""本地定期同步脚本：检查 prts.wiki / theresa.wiki 更新，打包并推送到 GitHub。

## 设计原则
1. **轻量变更探测**：默认先拉取上游 `excel/data_version.txt`（几百字节）与 `theresa.wiki`
   的 Next.js build id，与本地状态文件 `data/wiki_sync_state.json` 比对。无变更则几秒退出，
   不触发 1800 页 prts.wiki 抓取，也不做无意义提交。
2. **合规自验**：导出完全复用 `ak_tactic.datapack.export_pack()`，强制携带五份
   CC BY-NC-SA 4.0 声明并拦截任何游戏本体数据（`excel/*`、`level_*.json`、`akdb.sqlite`）。
3. **分发架构**：
   - 本地只推送到 GitHub `Archer76/rios-data`（`main` 分支 + `gh release create/upload`）；
   - Gitee `Archer_76/rios-data` 通过 Gitee 官方的 GitHub 仓库同步功能自动镜像，无需本地二次推送。
4. **安全演练**：支持 `--dry-run`（只探测与规划）、`--no-push`（打包并写入镜像目录但不推送）、
   `--skip-fetch`（复用本机现有的 `enemydb.sqlite` 与 `tile_info.json` 直接打包）。

用法：
    python tools/sync_wiki_datapack.py --dry-run
    python tools/sync_wiki_datapack.py --force --skip-fetch --no-push
    python tools/sync_wiki_datapack.py --force --github-release
    python tools/sync_wiki_datapack.py --print-schedule-cmd
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request
import zipfile
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from ak_tactic.datapack import export_pack  # noqa: E402
from ak_tactic.db.enemy_build import build_enemy_db  # noqa: E402
from ak_tactic.db.tiles import current_build_id, fetch_tile_info  # noqa: E402
from ak_tactic.updates import VERSION_URL, _default_fetcher  # noqa: E402

DEFAULT_DATA_DIR = ROOT / "data"
DEFAULT_MIRROR_DIR = ROOT / "rios-data-mirror"
DEFAULT_STATE_FILE = DEFAULT_DATA_DIR / "wiki_sync_state.json"

DEFAULT_GITHUB_REPO = "Archer76/rios-data"
DEFAULT_GITEE_REPO = "Archer_76/rios-data"
DEFAULT_GITHUB_URL = f"https://github.com/{DEFAULT_GITHUB_REPO}.git"
DEFAULT_GITEE_URL = f"https://gitee.com/{DEFAULT_GITEE_REPO}.git"


def _now_iso() -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%S")


def _sha256_16(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()[:16]


def _parse_version_tag(data_version_text: str) -> str:
    """从 data_version.txt 提取适合做版本号/tag 的标识，提取不到则回退日期。"""
    text = (data_version_text or "").strip()
    m = re.search(r"VersionControl:([0-9A-Za-z._-]+)", text)
    if m:
        ver = re.sub(r"[^0-9A-Za-z._-]", "-", m.group(1))
        return f"data-v{ver}"
    return "data-" + time.strftime("%Y%m%d")


def _load_state(path: Path) -> dict[str, Any]:
    if not path.is_file():
        return {}
    try:
        return json.loads(path.read_text(encoding="utf-8")) or {}
    except (OSError, ValueError):
        return {}


def _save_state(path: Path, state: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(state, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def probe_upstream() -> dict[str, str]:
    """轻量探测上游版本戳，不抓取大文件。"""
    out = {"data_version": "", "theresa_build": "", "checked_at": _now_iso()}
    try:
        out["data_version"] = _default_fetcher(VERSION_URL).strip()
    except Exception as e:  # noqa: BLE001
        print(f"  ⚠ 读取上游 data_version.txt 失败：{type(e).__name__}: {e}")
    try:
        out["theresa_build"] = current_build_id()
    except Exception as e:  # noqa: BLE001
        print(f"  ⚠ 读取 theresa.wiki build id 失败：{type(e).__name__}: {e}")
    return out


def has_upstream_changed(prev: dict[str, Any], cur: dict[str, str]) -> tuple[bool, str]:
    """判断上游是否有变化。若两边都探测不到，则保守返回 False（避免断网误重抓）。"""
    if not cur.get("data_version") and not cur.get("theresa_build"):
        return False, "上游版本戳均未取到（可能离线），跳过本次同步"
    if not prev:
        return True, "首次同步（无本地状态记录）"
    diffs: list[str] = []
    if cur.get("data_version") and cur["data_version"] != prev.get("data_version", ""):
        old_line = (prev.get("data_version") or "无").splitlines()[-1]
        new_line = cur["data_version"].splitlines()[-1]
        diffs.append(f"gamedata 版本变化：{old_line} → {new_line}")
    if cur.get("theresa_build") and cur["theresa_build"] != prev.get("theresa_build", ""):
        diffs.append(f"theresa build 变化：{prev.get('theresa_build') or '无'} → {cur['theresa_build']}")
    if diffs:
        return True, "；".join(diffs)
    return False, "上游版本与上次同步一致，无需重抓"


def _run(argv: list[str], *, cwd: Path, check: bool = True) -> subprocess.CompletedProcess:
    print("  $", " ".join(argv))
    return subprocess.run(argv, cwd=str(cwd), check=check)


def _git(mirror_dir: Path, *args: str) -> list[str]:
    """构造带 safe.directory 的 git 命令，避免 Windows 管理员目录归属差异导致报错。"""
    safe_dir = mirror_dir.resolve().as_posix()
    return ["git", "-c", f"safe.directory={safe_dir}", *args]


def ensure_mirror_repo(mirror_dir: Path, *, github_url: str) -> None:
    """确保本地镜像仓库存在且配置了 origin（GitHub）remote。"""
    mirror_dir.mkdir(parents=True, exist_ok=True)
    if not (mirror_dir / ".git").exists():
        _run(_git(mirror_dir, "init", "-b", "main"), cwd=mirror_dir)
    existing = subprocess.run(
        _git(mirror_dir, "remote"), cwd=str(mirror_dir), capture_output=True, text=True, check=False
    ).stdout.split()
    if "origin" in existing:
        _run(_git(mirror_dir, "remote", "set-url", "origin", github_url), cwd=mirror_dir)
    else:
        _run(_git(mirror_dir, "remote", "add", "origin", github_url), cwd=mirror_dir)


def stage_mirror_files(
    zip_path: Path,
    mirror_dir: Path,
    *,
    version: str,
    keep_latest_zip: bool = True,
) -> Path:
    """把 zip 里的五份声明文件解到镜像仓根目录，并放入最新 zip 产物。"""
    decl_names = ("README.md", "DATA-LICENSE.md", "LICENSE-CC-BY-NC-SA-4.0.txt",
                  "SOURCES.md", "manifest.json")
    with zipfile.ZipFile(zip_path) as z:
        for name in decl_names:
            if name in z.namelist():
                (mirror_dir / name).write_bytes(z.read(name))

    # 补充 zip 自身的 sha256 与最新文件名到 manifest.json，便于客户端 raw 直链校验
    man_path = mirror_dir / "manifest.json"
    if man_path.is_file():
        man = json.loads(man_path.read_text(encoding="utf-8"))
        man["zip_name"] = "rios-data-latest.zip" if keep_latest_zip else zip_path.name
        man["zip_versioned_name"] = zip_path.name
        man["zip_bytes"] = zip_path.stat().st_size
        man["zip_sha256_16"] = _sha256_16(zip_path)
        man_path.write_text(json.dumps(man, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")

    # 清理旧版本 zip，避免仓库历史中同时堆积多份历史快照
    for old_zip in mirror_dir.glob("rios-data-*.zip"):
        if old_zip.name not in ("rios-data-latest.zip", zip_path.name):
            old_zip.unlink()

    target_zip = mirror_dir / ("rios-data-latest.zip" if keep_latest_zip else zip_path.name)
    shutil.copy2(zip_path, target_zip)
    print(f"  ✓ 镜像仓已就绪：{target_zip.name}（{target_zip.stat().st_size / 1048576.0:.2f} MB）")
    return target_zip


def commit_and_push_mirror(
    mirror_dir: Path,
    *,
    version: str,
    amend_history: bool = False,
) -> None:
    """提交镜像仓变更并推送到 GitHub（Gitee 通过官方同步自动镜像）。"""
    _run(_git(mirror_dir, "add", "-A"), cwd=mirror_dir)
    diff = subprocess.run(_git(mirror_dir, "diff", "--cached", "--quiet"), cwd=str(mirror_dir), check=False)
    if diff.returncode == 0:
        print("  · 镜像仓内容无变化，跳过提交")
    else:
        msg = f"sync: rios-data {version} ({_now_iso()})"
        if amend_history:
            has_head = subprocess.run(
                _git(mirror_dir, "rev-parse", "--verify", "HEAD"), cwd=str(mirror_dir),
                capture_output=True, check=False
            ).returncode == 0
            if has_head:
                _run(_git(mirror_dir, "commit", "--amend", "-m", msg), cwd=mirror_dir)
            else:
                _run(_git(mirror_dir, "commit", "-m", msg), cwd=mirror_dir)
        else:
            _run(_git(mirror_dir, "commit", "-m", msg), cwd=mirror_dir)

    force_flag = ["--force-with-lease"] if amend_history else []
    _run(_git(mirror_dir, "push", *force_flag, "origin", "HEAD:main"), cwd=mirror_dir)


def publish_github_release(zip_path: Path, *, repo: str, version: str) -> None:
    """使用本机已登录的 gh CLI 发布或更新 GitHub Release。"""
    view = subprocess.run(
        ["gh", "release", "view", version, "--repo", repo],
        capture_output=True, text=True, check=False,
    )
    notes = (
        f"R.I.O.S. 社区派生数据包 `{version}`（同步时间：{_now_iso()}）。\n\n"
        "- 来源：`prts.wiki`（`enemydb.sqlite`）+ `theresa.wiki`（`tile_info.json`）\n"
        "- 许可：**CC BY-NC-SA 4.0**（署名-非商业性使用-相同方式共享）\n"
        "- 不含任何游戏本体数据。\n"
    )
    if view.returncode == 0:
        _run(["gh", "release", "upload", version, str(zip_path), "--repo", repo, "--clobber"],
             cwd=ROOT)
    else:
        _run([
            "gh", "release", "create", version, str(zip_path),
            "--repo", repo,
            "--title", f"rios-data {version}",
            "--notes", notes,
        ], cwd=ROOT)


def publish_gitee_release(zip_path: Path, *, repo: str, version: str, token: str) -> None:
    """若环境变量提供 GITEE_TOKEN，则通过 Gitee OpenAPI v5 创建 Release 并上传附件。"""
    owner, name = repo.split("/", 1)
    api = f"https://gitee.com/api/v5/repos/{owner}/{name}/releases"
    payload = json.dumps({
        "access_token": token,
        "tag_name": version,
        "name": f"rios-data {version}",
        "body": f"R.I.O.S. 社区派生数据包 {version}（CC BY-NC-SA 4.0，不含游戏本体数据）。",
        "target_commitish": "main",
    }).encode("utf-8")
    req = urllib.request.Request(
        api, data=payload,
        headers={"Content-Type": "application/json", "User-Agent": "rios-wiki-sync"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            rel = json.loads(resp.read().decode("utf-8"))
        rel_id = rel.get("id")
        print(f"  ✓ Gitee Release 已创建：id={rel_id}, tag={version}")
    except urllib.error.HTTPError as e:
        print(f"  ⚠ Gitee Release 创建返回 HTTP {e.code}（可能 tag 已存在），跳过 Release 创建")


def print_schedule_command(interval_days: int = 10) -> None:
    """打印 Windows 任务计划程序注册命令（不自动执行，需确认后手动/授权运行）。"""
    py = sys.executable
    script = Path(__file__).resolve()
    task_name = "RIOS-Wiki-Datapack-Sync"
    print("== Windows 任务计划程序参考命令（每 %d 天执行一次，默认 15:00） ==" % interval_days)
    print(
        f'schtasks /Create /TN "{task_name}" /SC DAILY /MO {interval_days} /ST 15:00 '
        f'/TR "\\"{py}\\" \\"{script}\\" --github-release" /F'
    )
    print("\n说明：脚本启动后会先做几秒钟的轻量版本探测，上游无变化直接退出，不会重复抓取。")


def main(argv: list[str] | None = None) -> int:
    for s in (sys.stdout, sys.stderr):
        try:
            s.reconfigure(encoding="utf-8")  # type: ignore[union-attr]
        except Exception:  # noqa: BLE001
            pass

    ap = argparse.ArgumentParser(
        description="按活动周期检查 prts.wiki / theresa.wiki 更新，打包并双推至 GitHub 与 Gitee"
    )
    ap.add_argument("--data-dir", type=Path, default=DEFAULT_DATA_DIR, help="本地 data/ 目录")
    ap.add_argument("--mirror-dir", type=Path, default=DEFAULT_MIRROR_DIR, help="本地镜像仓库目录")
    ap.add_argument("--state-file", type=Path, default=DEFAULT_STATE_FILE, help="同步状态记录文件")
    ap.add_argument("--github-repo", default=os.environ.get("RIOS_GITHUB_DATA_REPO", DEFAULT_GITHUB_REPO))
    ap.add_argument("--gitee-repo", default=os.environ.get("RIOS_GITEE_DATA_REPO", DEFAULT_GITEE_REPO))
    ap.add_argument("--version", default="", help="手动指定版本 tag（默认从上游 data_version.txt 提取）")
    ap.add_argument("--force", action="store_true", help="忽略版本比对，强制执行同步")
    ap.add_argument("--skip-fetch", action="store_true", help="跳过现场抓取，直接打包本地现有库")
    ap.add_argument("--dry-run", action="store_true", help="只做版本探测与计划打印，不落盘不推送")
    ap.add_argument("--no-push", action="store_true", help="完成打包与镜像仓整理，但不执行 git push / release")
    ap.add_argument("--no-github", action="store_true", help="不推送到 GitHub")
    ap.add_argument("--no-gitee", action="store_true", help="不推送到 Gitee")
    ap.add_argument("--github-release", action="store_true", help="使用 gh CLI 同步发布 GitHub Release")
    ap.add_argument("--gitee-release", action="store_true", help="使用环境变量 GITEE_TOKEN 同步发布 Gitee Release")
    ap.add_argument("--amend", action="store_true", help="覆盖上一次提交以控制二进制仓库体积")
    ap.add_argument("--print-schedule-cmd", action="store_true", help="打印 Windows 计划任务注册命令后退出")
    args = ap.parse_args(argv)

    if args.print_schedule_cmd:
        print_schedule_command()
        return 0

    print("== [1/4] 轻量检查上游变更 ==")
    prev = _load_state(args.state_file)
    cur = probe_upstream()
    changed, reason = has_upstream_changed(prev, cur)
    print(f"  判据：{reason}")
    if not changed and not args.force:
        print("⇒ 无需同步，结束。")
        return 0

    version = args.version or _parse_version_tag(cur.get("data_version", ""))
    print(f"  目标版本：{version}")
    if args.dry_run:
        print("== --dry-run：仅演练至此，未抓取、未打包、未推送 ==")
        return 0

    print("\n== [2/4] 更新本地 Wiki 派生数据 ==")
    if args.skip_fetch:
        print("  · --skip-fetch：复用本地已有的 enemydb.sqlite 与 tile_info.json")
    else:
        print("  · 刷新 theresa.wiki 地块字典…")
        tiles = fetch_tile_info(cache_dir=args.data_dir / "cache" / "theresa", force=True)
        print(f"    ✓ 地块字典 {len(tiles)} 条")
        print("  · 重建 prts.wiki 敌人库（enemydb.sqlite）…")
        rep = build_enemy_db(db_path=args.data_dir / "enemydb.sqlite")
        print(f"    ✓ 敌人库完成：{rep.counts}")

    print("\n== [3/4] 导出并校验 CC BY-NC-SA 4.0 数据包 ==")
    out_dir = ROOT / "out" / "datapack"
    out_dir.mkdir(parents=True, exist_ok=True)
    zip_path = out_dir / f"rios-data-{version}.zip"
    export_pack(zip_path, version=version, data_dir=args.data_dir)

    print("\n== [4/4] 整理镜像仓并推送到 GitHub（Gitee 走官方同步） ==")
    gh_url = f"https://github.com/{args.github_repo}.git"
    ensure_mirror_repo(args.mirror_dir, github_url=gh_url)
    stage_mirror_files(zip_path, args.mirror_dir, version=version, keep_latest_zip=True)

    if args.no_push:
        print("  · --no-push：已完成本地打包与镜像仓整理，未执行远程推送。")
    else:
        commit_and_push_mirror(
            args.mirror_dir,
            version=version,
            amend_history=args.amend,
        )
        if args.github_release:
            publish_github_release(zip_path, repo=args.github_repo, version=version)

    _save_state(args.state_file, {
        **cur,
        "last_version": version,
        "last_zip_sha256_16": _sha256_16(zip_path),
        "synced_at": _now_iso(),
        "pushed": not args.no_push,
    })
    print("\n✅ 同步流程完成。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
