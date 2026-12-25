# -*- coding: utf-8 -*-
"""Gitee 匿名下载实测脚本（不带 Cookie / Token）。

用于验证 `https://gitee.com/Archer_76/rios-data` 的以下几条匿名访问路径：
1. 仓库 OpenAPI v5：`GET /api/v5/repos/{owner}/{repo}` 与 `/releases/latest`
2. 仓库 raw 直链：`https://gitee.com/{owner}/{repo}/raw/main/manifest.json`
3. 仓库 raw zip 直链：`https://gitee.com/{owner}/{repo}/raw/main/rios-data-latest.zip`
4. 若存在 Release 附件：测试 `browser_download_url` 匿名下载是否被拦截跳转登录页。
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
import time
import urllib.error
import urllib.request
import zipfile
import io

UA = "rios-gitee-probe/0.1"


def probe_url(url: str, *, expect_json: bool = False, expect_zip: bool = False,
              timeout: float = 30.0) -> dict:
    t0 = time.perf_counter()
    req = urllib.request.Request(url, headers={"User-Agent": UA})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            status = resp.status
            final_url = resp.geturl()
            ctype = resp.headers.get("Content-Type", "")
            raw = resp.read()
        dt = time.perf_counter() - t0
    except urllib.error.HTTPError as e:
        return {
            "url": url, "ok": False, "status": e.code,
            "error": f"HTTP {e.code}: {e.reason}", "seconds": round(time.perf_counter() - t0, 2),
        }
    except Exception as e:  # noqa: BLE001
        return {
            "url": url, "ok": False, "status": 0,
            "error": f"{type(e).__name__}: {e}", "seconds": round(time.perf_counter() - t0, 2),
        }

    is_html = "text/html" in ctype.lower() or raw[:64].lstrip().startswith((b"<!DOCTYPE", b"<html"))
    info = {
        "url": url,
        "final_url": final_url,
        "status": status,
        "content_type": ctype,
        "bytes": len(raw),
        "seconds": round(dt, 2),
        "mb_per_s": round((len(raw) / 1048576.0) / max(dt, 0.001), 2),
        "is_html_login_or_page": is_html,
        "sha256_16": hashlib.sha256(raw).hexdigest()[:16],
        "ok": status == 200 and not is_html,
    }
    if expect_json and info["ok"]:
        try:
            info["json"] = json.loads(raw.decode("utf-8"))
        except ValueError as e:
            info["ok"] = False
            info["error"] = f"JSON 解析失败: {e}"
    if expect_zip and info["ok"]:
        try:
            with zipfile.ZipFile(io.BytesIO(raw)) as z:
                info["zip_entries"] = z.namelist()
        except zipfile.BadZipFile as e:
            info["ok"] = False
            info["error"] = f"不是合法 zip: {e}"
    return info


def main() -> int:
    for s in (sys.stdout, sys.stderr):
        try:
            s.reconfigure(encoding="utf-8")  # type: ignore[union-attr]
        except Exception:  # noqa: BLE001
            pass

    ap = argparse.ArgumentParser(description="实测 Gitee 匿名下载通道（无登录态）")
    ap.add_argument("--repo", default="Archer_76/rios-data", help="Gitee 仓库 owner/repo")
    ap.add_argument("--branch", default="main", help="分支名（默认 main）")
    ap.add_argument("--zip-name", default="rios-data-latest.zip", help="raw 分支上的 zip 文件名")
    args = ap.parse_args()

    owner, name = args.repo.split("/", 1)
    print(f"== Gitee 匿名下载实测：{args.repo}（分支 {args.branch}） ==")

    tests = [
        ("1. OpenAPI 仓库元信息", f"https://gitee.com/api/v5/repos/{owner}/{name}", True, False),
        ("2. OpenAPI 最新 Release", f"https://gitee.com/api/v5/repos/{owner}/{name}/releases/latest", True, False),
        ("3. Raw manifest.json", f"https://gitee.com/{owner}/{name}/raw/{args.branch}/manifest.json", True, False),
        (f"4. Raw {args.zip_name}", f"https://gitee.com/{owner}/{name}/raw/{args.branch}/{args.zip_name}", False, True),
    ]

    rel_assets = []
    for label, url, ej, ez in tests:
        res = probe_url(url, expect_json=ej, expect_zip=ez)
        icon = "✅" if res.get("ok") else "❌"
        print(f"\n{icon} {label}")
        print(f"   URL: {url}")
        if res.get("ok"):
            print(f"   HTTP {res['status']} | {res['bytes']:,} B | {res['seconds']}s ({res['mb_per_s']} MB/s) | sha256={res['sha256_16']}")
            if res.get("final_url") and res["final_url"] != url:
                print(f"   重定向 → {res['final_url']}")
            if "zip_entries" in res:
                print(f"   Zip 条目({len(res['zip_entries'])}): {res['zip_entries']}")
            if label.startswith("2.") and isinstance(res.get("json"), dict):
                rel_assets = res["json"].get("assets") or []
                print(f"   Release tag={res['json'].get('tag_name')} | assets={len(rel_assets)}")
        else:
            print(f"   失败: status={res.get('status')} html={res.get('is_html_login_or_page')} err={res.get('error')}")
            if res.get("final_url") and res["final_url"] != url:
                print(f"   重定向 → {res['final_url']}")

    for a in rel_assets:
        dl = a.get("browser_download_url")
        if dl and str(a.get("name", "")).endswith(".zip"):
            res = probe_url(dl, expect_zip=True)
            icon = "✅" if res.get("ok") else "❌"
            print(f"\n{icon} 5. Release 附件匿名下载 ({a.get('name')})")
            print(f"   URL: {dl}")
            if res.get("ok"):
                print(f"   HTTP {res['status']} | {res['bytes']:,} B | {res['seconds']}s ({res['mb_per_s']} MB/s) | sha256={res['sha256_16']}")
            else:
                print(f"   失败: status={res.get('status')} html={res.get('is_html_login_or_page')} err={res.get('error')}")
                if res.get("final_url") and res["final_url"] != dl:
                    print(f"   重定向 → {res['final_url']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
