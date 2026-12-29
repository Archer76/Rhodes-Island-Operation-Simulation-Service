"""游戏本体数据（gamedata）的取数层。

有两个可用镜像，**默认走 ark-nights**：

* **map.ark-nights.com**（PRTS.Map 的部署，第一选择）
  `https://map.ark-nights.com/data/...`，与 gamedata 同构但更精简
  （敌人库 6.4 MB vs 14.9 MB）。站点源码在 github.com/Houdou/prts-map。
* **Kengxxiao/ArknightsGameData**（备选，也是 theresa.wiki 自己声明的测试镜像）
  `https://raw.githubusercontent.com/Kengxxiao/ArknightsGameData/master/zh_CN/gamedata`

两者数据布局一致，差别在于 ark-nights 少一张 `excel/` 表（没有
`enemy_handbook_table.json`），并且**附带一份关卡索引**——这是它最值钱的
东西，见下。

## 关卡索引

ark-nights 的前端把一份 4694 条的关卡索引直接编译进了 JS bundle：

```json
"act54side_ex08": {"difficulty": "NORMAL", "zone_id": "act54side_zone2",
                   "data_path": "activities/act54side/level_act54side_ex08.json",
                   "code": "SR-EX-8"}
```

有了它才能把玩家嘴里的「SR-EX-8」换算成 `act54side_ex08`——活动关的
`levelId` 和显示名之间没有任何可推导的关系（`SR` 这个前缀只存在于活动表里）。
索引没有独立的 JSON 端点，只能从 bundle 里扒，所以这里做了解析 + 缓存。
"""

from __future__ import annotations

import concurrent.futures
import json
import os
import re
import ssl
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, NamedTuple

#: 数据根。ark-nights 的静态数据目录（PRTS.Map 部署）。
ARKNIGHTS_SITE = "https://map.ark-nights.com"
DEFAULT_BASE = f"{ARKNIGHTS_SITE}/data"

#: 备选镜像：站长声明的 gamedata 直链，目录结构完全相同。
GITHUB_BASE = ("https://raw.githubusercontent.com/Kengxxiao/ArknightsGameData/"
               "master/zh_CN/gamedata")

#: 第二备选镜像：ArknightsAssets 自动化抓取仓（目录结构与 Kengxxiao 同构）。
GITHUB_FALLBACK_BASE = ("https://raw.githubusercontent.com/ArknightsAssets/"
                        "ArknightsGamedata/master/cn/gamedata")

#: GitHub 源表镜像顺序：Kengxxiao 优先，不可用时自动回退 ArknightsAssets。
GITHUB_BASES: tuple[str, ...] = (GITHUB_BASE, GITHUB_FALLBACK_BASE)

DEFAULT_CACHE_DIR = Path(__file__).resolve().parents[2] / "data" / "gamedata"

DEFAULT_UA = ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 "
              "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

INDEX_TTL = 7 * 86400


def ssl_context() -> ssl.SSLContext:
    """取数用的 SSL 上下文。

    **不是**为了绕过校验 —— 是为了让"这台机器不认识对方的证书链"这件事有一条
    **具名**的路可走（2026-09-28 博士的 Windows 沙箱实测：prts.wiki 与
    map.ark-nights.com 双双 `CERTIFICATE_VERIFY_FAILED: unable to get local
    issuer certificate`，宿主上的根证书沙箱里没有）：

      ① 设了 `RIOS_CA_BUNDLE` 且文件存在 ⇒ 用它；
      ② 装了 `certifi` ⇒ 叠上它的 bundle（有些 Python 不带系统 CA）；
      ③ 都没有 ⇒ 系统默认（Windows 上会去读系统证书库）。
    """
    ctx = ssl.create_default_context()
    bundle = os.environ.get("RIOS_CA_BUNDLE", "")
    if bundle and Path(bundle).is_file():
        ctx.load_verify_locations(bundle)
        return ctx
    try:
        import certifi                                    # type: ignore
        ctx.load_verify_locations(certifi.where())
    except Exception:                                     # noqa: BLE001
        pass
    return ctx


def tls_hint(err: Exception) -> str:
    """证书链问题的**具名**提示：把三条可操作的路写清楚，别只说"失败了"。"""
    return ("★ 这台机器的 Python 不认识对方的证书链（常见于：代理/杀软做 TLS 检查，"
            "或这个 Python 没带 CA 包）。三条路，任选一条：\n"
            "  ① 设环境变量 RIOS_CA_BUNDLE=<根证书文件路径> 指到能验证它的 CA；\n"
            "  ② `python -m pip install --upgrade certifi` 之后重试；\n"
            "  ③ 换一个 python.org 装的 Python（它自带 CA）。\n"
            "  原始错误：" + str(err))


#: 游戏本体的源表（只有 GitHub 镜像的 `excel/` 提供）。
#: 前六张是 `db build`（干员库）要的，后两张是 `db stage-fetch`（关卡索引）要的。
#: ★ 2026-09-28 补：**这批文件原先没有任何取数步骤** —— 全新机器上首启必挂，
#: 报错还把玩家指去 GitHub 手动下载。现在由 `fetch_gamedata_tables()` 统一取。
GAMEDATA_TABLES: tuple[str, ...] = (
    "excel/character_table.json",
    "excel/skill_table.json",
    "excel/uniequip_table.json",
    "excel/battle_equip_table.json",
    "excel/range_table.json",
    "excel/char_patch_table.json",
    "excel/zone_table.json",
    "excel/stage_table.json",
)

#: **引擎直接读**的 ark-nights 文件（与 excel 那族不同源，所以单列）。
#:
#: ★ 2026-09-29 补（博士实测：「进入解算会报读敌人库失败」）：`rios-sim` 的
#: `LoadEnemyLibrary()`（`enemy.go:183`）读的就是这份 `enemy_database.json`（约 6.4 MB），
#: 而首启取数**从来没取过它** —— 开发树里有（早先留下的），全新发布树里没有 ⇒
#: 一进解算就「读敌人库失败（…\enemydata\enemy_database.json）：open …」。
#: 它与 excel 那八张表**同一个病**：引擎要的文件没人负责取。
ENGINE_FILES: tuple[str, ...] = (
    "levels/enemydata/enemy_database.json",
)


def _is_missing_error(err: BaseException) -> bool:
    """区分镜像 404 与瞬时网络/TLS 抖动：404 不重试，避免白等。"""
    return "镜像里没有这个文件" in str(err)


def download_with_retry(
    src: GameDataSource,
    rel_path: str,
    *,
    retries: int = 3,
    base_delay: float = 0.5,
    sleep=time.sleep,
) -> tuple[int, bool]:
    """带指数退避重试的 `download_to_cache`：瞬时错误重试，404 立刻放弃。"""
    last: BaseException | None = None
    for attempt in range(retries + 1):
        try:
            return src.download_to_cache(rel_path)
        except (GamedataError, OSError) as exc:
            last = exc
            if _is_missing_error(exc) or attempt == retries:
                break
            sleep(min(4.0, base_delay * (2 ** attempt)))
    raise last if last is not None else GamedataError(f"下载失败：{rel_path}")


def ensure_engine_files(
    *,
    src: GameDataSource | None = None,
    retries: int = 3,
    base_delay: float = 0.5,
    sleep=time.sleep,
) -> list[tuple[str, int, bool]]:
    """确保引擎直接读取的 `ENGINE_FILES`（含 `enemy_database.json`）在本地缓存就位。"""
    ark = src or GameDataSource()
    results: list[tuple[str, int, bool]] = []
    for rel in ENGINE_FILES:
        size, fetched = download_with_retry(
            ark, rel, retries=retries, base_delay=base_delay, sleep=sleep
        )
        results.append((rel, size, fetched))
    return results


def fetch_gamedata_tables(
    progress: object | None = None,
    *,
    log=print,
    retries: int = 3,
    sleep=time.sleep,
    workers: int | None = None,
    gh_src: GameDataSource | None = None,
    ark_src: GameDataSource | None = None,
) -> int:
    """把 `GAMEDATA_TABLES`（GitHub 镜像的 excel）＋ `ENGINE_FILES`（ark-nights）＋
    `_level_index.json` **多线程并发**取到本地缓存。**可续跑**（盘上有就跳过）。rc：0 = 齐了。

    每一份完成时在锁保护下报一次 `tick("gamedata 源表", done, total, bytes_=累计字节)`
    —— 界面靠它画百分比与下载速度（与别的步骤同一个形状，见 `ak_tactic/progress.py`）。
    """
    gh = gh_src or GameDataSource(base=GITHUB_BASE)
    ark = ark_src or GameDataSource()      #: 默认 base 就是 ark-nights
    jobs: list[tuple[GameDataSource, str]] = (
        [(gh, rel) for rel in GAMEDATA_TABLES] + [(ark, rel) for rel in ENGINE_FILES]
    )
    total = len(jobs) + 1                  #: +1 为 _level_index.json
    if workers is None:
        try:
            workers = int(os.environ.get("RIOS_DL_WORKERS", "6"))
        except ValueError:
            workers = 6
    max_workers = max(1, min(workers, total))

    lock = threading.Lock()
    done = 0
    cum = 0
    failed: list[tuple[str, str]] = []

    if progress is not None:
        progress.tick("gamedata 源表", 0, total, bytes_=0)

    def _run_file_job(src: GameDataSource, rel: str) -> None:
        nonlocal done, cum
        try:
            size, fetched = download_with_retry(src, rel, retries=retries, sleep=sleep)
        except (GamedataError, OSError) as exc:
            with lock:
                failed.append((rel, str(exc)))
                if progress is not None:
                    progress.tick("gamedata 源表", done, total, bytes_=cum)
            return
        with lock:
            done += 1
            cum += size
            log("  %s %-46s %7.2f MB%s"
                % ("+" if fetched else "-", rel, size / 1048576.0,
                   "" if fetched else " (跳过)"))
            if progress is not None:
                progress.tick("gamedata 源表", done, total, bytes_=cum)

    def _run_index_job() -> None:
        nonlocal done
        idx_err: BaseException | None = None
        for attempt in range(retries + 1):
            try:
                idx = ark.level_index()
                with lock:
                    done += 1
                    log("  + %-46s %7d 个关卡键" % ("_level_index.json", len(idx)))
                    if progress is not None:
                        progress.tick("gamedata 源表", done, total, bytes_=cum)
                return
            except (GamedataError, OSError) as exc:
                idx_err = exc
                if _is_missing_error(exc) or attempt == retries:
                    break
                sleep(min(4.0, 0.5 * (2 ** attempt)))
        if idx_err is not None:
            with lock:
                failed.append(("_level_index.json", str(idx_err)))
                if progress is not None:
                    progress.tick("gamedata 源表", done, total, bytes_=cum)

    with concurrent.futures.ThreadPoolExecutor(max_workers=max_workers) as pool:
        futs = [pool.submit(_run_file_job, src, rel) for src, rel in jobs]
        futs.append(pool.submit(_run_index_job))
        concurrent.futures.wait(futs)

    log("源表：%d / %d 就位、共 %.1f MB（%d 线程）"
        % (done, total, cum / 1048576.0, max_workers))
    for rel, err in failed[:8]:
        log("  ✗ %s\n      %s" % (rel, err.splitlines()[0] if err else ""))
    return 0 if not failed else 1


class GamedataError(RuntimeError):
    """取不到数据，或数据长得不像 gamedata。"""


class LevelEntry(NamedTuple):
    """关卡索引里的一条。"""

    level_id: str          # 如 act54side_ex08（四星版为 act54side_ex08#f#）
    code: str              # 玩家看到的关卡号，如 SR-EX-8
    zone_id: str           # 所属区域，如 act54side_zone2
    data_path: str         # 相对 levels/ 的路径
    difficulty: str        # NORMAL / FOUR_STAR


class GameDataSource:
    """gamedata 的取数门面。

    base 可以换成任何同构镜像：

        GameDataSource(base=GITHUB_BASE)          # 换回 GitHub 直链
        GameDataSource(base="https://your-mirror/gamedata")
    """

    def __init__(
        self,
        *,
        base: str = DEFAULT_BASE,
        fallback_bases: tuple[str, ...] | list[str] | None = None,
        site: str | None = None,
        cache_dir: Path | str | None = None,
        use_cache: bool = True,
        ttl: int | None = None,
        index_ttl: int = INDEX_TTL,
        timeout: float = 300.0,
        user_agent: str = DEFAULT_UA,
    ) -> None:
        self.base = base.rstrip("/")
        if fallback_bases is None:
            if self.base == GITHUB_BASE.rstrip("/"):
                self.fallback_bases: tuple[str, ...] = (GITHUB_FALLBACK_BASE.rstrip("/"),)
            else:
                self.fallback_bases = ()
        else:
            self.fallback_bases = tuple(
                b.rstrip("/") for b in fallback_bases
                if b and b.rstrip("/") != self.base
            )
        # 站点根：只有 ark-nights 源才用得上（取 bundle 扒索引）
        self.site = (site or (ARKNIGHTS_SITE if "ark-nights" in self.base else "")).rstrip("/")
        self.cache_dir = Path(cache_dir) if cache_dir else DEFAULT_CACHE_DIR
        self.use_cache = use_cache
        self.ttl = ttl              # None = 永不过期（gamedata 是版本化的快照）
        self.index_ttl = index_ttl
        self.timeout = timeout
        self.user_agent = user_agent
        self._lock = threading.Lock()
        self._mem: dict[str, Any] = {}
        self._index: dict[str, dict] | None = None
        self.stats = {"downloads": 0, "disk_hits": 0, "mem_hits": 0, "bytes": 0}

    # ---------------------------------------------------------------- 路径

    def _url(self, rel_path: str, base: str | None = None) -> str:
        root = (base if base is not None else self.base).rstrip("/")
        return f"{root}/{rel_path.lstrip('/')}"

    def _download_rel(self, rel_path: str, *, accept: str = "application/json,*/*",
                      timeout: float | None = None) -> bytes:
        """按主源 → fallback_bases 顺序下载相对路径；主源命中时零额外请求。"""
        bases = (self.base, *self.fallback_bases)
        last_err: GamedataError | None = None
        for b in bases:
            try:
                return self._download(self._url(rel_path, b), accept=accept, timeout=timeout)
            except GamedataError as exc:
                last_err = exc
        assert last_err is not None
        if len(bases) > 1:
            raise GamedataError(f"{last_err}\n  （已尝试 {len(bases)} 个镜像）") from last_err
        raise last_err

    def _mirror_id(self) -> str:
        """缓存分目录用的镜像标识。

        两个镜像的 gamedata 路径完全同名（`levels/enemydata/enemy_database.json`），
        按路径缓存会互相顶替——先用 ark-nights 抓一份，再换 GitHub 就会
        命中错的缓存。所以按域名分开放。
        """
        host = urllib.parse.urlparse(self.base).netloc or "local"
        return re.sub(r"[^0-9A-Za-z._-]", "_", host)

    def local_path(self, rel_path: str) -> Path:
        safe = rel_path.replace("\\", "/").lstrip("/")
        return self.cache_dir / self._mirror_id() / safe

    # ---------------------------------------------------------------- 取数

    def fetch_json(self, rel_path: str, *, use_cache: bool | None = None) -> Any:
        """取一个 JSON 文件。内存 → 磁盘 → 网络，三级取数。"""
        if rel_path in self._mem:
            self.stats["mem_hits"] += 1
            return self._mem[rel_path]

        cache_on = self.use_cache if use_cache is None else use_cache
        local = self.local_path(rel_path)

        if cache_on and local.exists():
            if self.ttl is None or (time.time() - local.stat().st_mtime) < self.ttl:
                self.stats["disk_hits"] += 1
                data = self._read_json(local)
                self._mem[rel_path] = data
                return data

        raw = self._download_rel(rel_path)
        data = self._parse(raw, rel_path)
        if cache_on:
            self._write_cache(local, raw)
        self._mem[rel_path] = data
        return data

    def fetch_text(self, rel_path: str, *, use_cache: bool | None = None) -> str:
        """取一个纯文本文件（如 `excel/data_version.txt`）。三级取数同 `fetch_json`。

        用途主要是**版本戳**：把 data_version.txt 的原文存进本地库，日后才答得上
        "这个库是哪一版数据建的"。内存键加 `text:` 前缀，免得与同路径的 JSON 撞。
        """
        key = f"text:{rel_path}"
        if key in self._mem:
            self.stats["mem_hits"] += 1
            return self._mem[key]

        cache_on = self.use_cache if use_cache is None else use_cache
        local = self.local_path(rel_path)

        if cache_on and local.exists():
            if self.ttl is None or (time.time() - local.stat().st_mtime) < self.ttl:
                self.stats["disk_hits"] += 1
                text = local.read_text(encoding="utf-8-sig")
                self._mem[key] = text
                return text

        raw = self._download_rel(rel_path, accept="text/plain,*/*")
        text = raw.decode("utf-8-sig")
        if cache_on:
            self._write_cache(local, raw)
        self._mem[key] = text
        return text

    def download_to_cache(self, rel_path: str, *,
                          validate: bool = True) -> tuple[int, bool]:
        """把一个文件**只落盘**（不解析、不常驻内存），返回 `(字节数, 是否真下了)`。

        与 `fetch_json` 的差别，正是「一次性取齐上千个关卡文件」这个场景要的三件：

        * **不看 TTL，盘上有就算有** —— 关卡是版本化快照，续跑时不该重下；
        * **不进 `_mem`** —— `fetch_json` 会把每个解析结果留在内存里，取齐 1500 个
          关卡文件白占几百 MB，而那些对象这个场景一个都用不上；
        * **可选校验** —— 先 `json.loads` 过一遍，截断的响应**不落盘**并抛错，
          免得把一个坏文件当成"已有缓存"永久留在盘上。

        写盘走 `_write_cache`（临时文件 + `replace`，原子），所以多线程取**不同**
        路径是安全的；同一路径重复取由调用方去重保证。
        """
        local = self.local_path(rel_path)
        if local.exists():
            with self._lock:
                self.stats["disk_hits"] += 1
            return local.stat().st_size, False

        raw = self._download_rel(rel_path)
        if validate:
            try:
                json.loads(raw.decode("utf-8-sig"))
            except ValueError as e:
                raise GamedataError(
                    f"下载回来的不是合法 JSON（{len(raw)} 字节）：{rel_path}\n  {e}") from e
        self._write_cache(local, raw)
        return len(raw), True

    def _write_cache(self, local: Path, raw: bytes) -> None:
        local.parent.mkdir(parents=True, exist_ok=True)
        tmp = local.with_suffix(f"{local.suffix}.part.{threading.get_ident()}")
        try:
            tmp.write_bytes(raw)
            tmp.replace(local)
        except Exception:
            try:
                tmp.unlink(missing_ok=True)
            except OSError:
                pass
            raise

    def _download(self, url: str, *, accept: str = "application/json,*/*",
                  timeout: float | None = None) -> bytes:
        with self._lock:
            self.stats["downloads"] += 1
        req = urllib.request.Request(url, headers={
            "User-Agent": self.user_agent,
            "Accept": accept,
        })
        try:
            with urllib.request.urlopen(req, timeout=timeout or self.timeout,
                                        context=ssl_context()) as resp:
                raw = resp.read()
        except urllib.error.HTTPError as e:
            if e.code == 404:
                raise GamedataError(
                    f"镜像里没有这个文件：{url}\n"
                    f"  （关卡路径由关卡索引给出，形如 levels/obt/main/level_main_01-07.json "
                    f"或 levels/activities/act54side/level_act54side_ex08.json）") from e
            raise GamedataError(f"下载失败 HTTP {e.code}：{url}") from e
        except ssl.SSLError as e:
            raise GamedataError(f"下载失败（证书）：{url}\n{tls_hint(e)}") from e
        except urllib.error.URLError as e:
            if isinstance(getattr(e, "reason", None), ssl.SSLError) or \
                    "CERTIFICATE_VERIFY_FAILED" in str(e):
                raise GamedataError(f"下载失败（证书）：{url}\n{tls_hint(e)}") from e
            raise GamedataError(f"下载失败：{url}\n  {e}") from e
        except (TimeoutError, OSError) as e:
            raise GamedataError(f"下载失败：{url}\n  {e}") from e
        with self._lock:
            self.stats["bytes"] += len(raw)
        return raw

    @staticmethod
    def _parse(raw: bytes, label: str) -> Any:
        text = raw.decode("utf-8-sig")
        try:
            return json.loads(text)
        except ValueError as e:
            raise GamedataError(f"{label} 不是合法 JSON：{e}") from e

    @staticmethod
    def _read_json(path: Path) -> Any:
        return json.loads(path.read_text(encoding="utf-8-sig"))

    # ------------------------------------------------------------ 关卡索引

    @property
    def index_path(self) -> Path:
        return self.cache_dir / "_level_index.json"

    def level_index(self, *, refresh: bool = False) -> dict[str, dict]:
        """关卡索引：levelId → {code, zone_id, data_path, difficulty}。

        ark-nights 把它编译进了 JS bundle，没有独立端点，所以这里先把
        bundle 拉下来、把那份 `JSON.parse('...')` 里最长的字典抠出来，
        再缓存到本地。首次约 7 MB，之后走缓存。
        """
        if self._index is not None and not refresh:
            return self._index

        cache = self.index_path
        if not refresh and cache.exists() and \
                (time.time() - cache.stat().st_mtime) < self.index_ttl:
            self._index = self._read_json(cache)
            return self._index

        if not self.site:
            raise GamedataError(
                "当前镜像没有关卡索引（只有 ark-nights 源带这份索引）。\n"
                "  用 levelId 直接取关卡，或换成 GameDataSource(base=DEFAULT_BASE)")
        try:
            index = self._scrape_index()
        except GamedataError:
            if cache.exists():          # 扒不到就先用旧的，别把路堵死
                self._index = self._read_json(cache)
                return self._index
            raise

        self._write_cache(cache, json.dumps(index, ensure_ascii=False).encode("utf-8"))
        self._index = index
        return index

    def _scrape_index(self) -> dict[str, dict]:
        html = self._download(f"{self.site}/", accept="text/html",
                             timeout=60).decode("utf-8", "replace")
        names = re.findall(r'"(/bundle\.[0-9a-fA-F]+\.js)"', html)
        if not names:
            raise GamedataError("站点首页里找不到 bundle 文件名，关卡索引扒不到")

        best: dict[str, dict] | None = None
        for name in names:
            js = self._download(f"{self.site}{name}", accept="*/*",
                                timeout=180).decode("utf-8", "replace")
            for m in re.finditer(r"JSON\.parse\(", js):
                q = js.find("'", m.end())
                if q < 0 or q > m.end() + 30:
                    continue
                i = q + 1
                while i < len(js):
                    c = js[i]
                    if c == "\\":
                        i += 2
                        continue
                    if c == "'":
                        break
                    i += 1
                try:
                    obj = json.loads(js[q + 1:i])
                except ValueError:
                    continue
                if isinstance(obj, dict) and obj and \
                        all(isinstance(v, dict) and "data_path" in v for v in obj.values()):
                    if best is None or len(obj) > len(best):
                        best = obj
        if best is None:
            raise GamedataError("bundle 里没找到关卡索引")
        return best

    def resolve_level(self, query: str) -> LevelEntry:
        """把玩家写的关卡号或 levelId 解析成一条索引。

        认得这几种写法：``SR-EX-8``、``main_01-07``、``1-7``、``act54side_ex08``。
        默认取普通难度；带 `#f#` 后缀的是四星限定版，要用的话直接写全。
        """
        q = query.strip()
        try:
            index = self.level_index()
        except GamedataError:
            index = {}

        if q in index:
            v = index[q]
            return LevelEntry(q, v.get("code", q), v.get("zone_id", ""),
                              v["data_path"], v.get("difficulty", "NORMAL"))

        upper = q.upper()
        hits = [(k, v) for k, v in index.items()
                if (v.get("code") or "").upper() == upper]
        if hits:
            # 同 code 可能有普通/四星两条，优先普通
            k, v = next(((k, v) for k, v in hits if v.get("difficulty") == "NORMAL"),
                        hits[0])
            return LevelEntry(k, v.get("code", q), v.get("zone_id", ""),
                              v["data_path"], v.get("difficulty", "NORMAL"))

        # 索引里没有（新关卡、或非 ark-nights 源）：按老规矩猜主线路径
        head = q.split("_", 1)[0]
        guess = f"obt/{head}/level_{q}.json"
        return LevelEntry(q, q, "", guess, "NORMAL")

    def search_levels(self, keyword: str, *, limit: int = 30) -> list[LevelEntry]:
        """按 code 或 levelId 模糊找关卡。"""
        kw = keyword.strip().upper()
        out: list[LevelEntry] = []
        for k, v in self.level_index().items():
            if kw in k.upper() or kw in (v.get("code") or "").upper() \
                    or kw in (v.get("zone_id") or "").upper():
                out.append(LevelEntry(k, v.get("code", k), v.get("zone_id", ""),
                                      v["data_path"], v.get("difficulty", "NORMAL")))
        # 普通难度在前，同 code 去重
        out.sort(key=lambda e: ("#f#" in e.level_id, e.code))
        seen: set[str] = set()
        uniq: list[LevelEntry] = []
        for e in out:
            if e.code in seen:
                continue
            seen.add(e.code)
            uniq.append(e)
        return uniq[:limit]

    # ------------------------------------------------------------ 语义接口

    def level(self, level_id: str, *, chapter: str | None = None) -> dict:
        """取一份关卡数据。

        参数可以是 levelId（``act54side_ex08``），也可以是玩家写的关卡号
        （``SR-EX-8``）——后者靠关卡索引换算。
        """
        entry = self.resolve_level(level_id)
        rel = f"levels/{entry.data_path}"
        data = self.fetch_json(rel)
        if isinstance(data, dict):
            # 关卡文件自己不记录关卡号，回填进去省得调用方再查一遍
            data.setdefault("_levelId", entry.level_id)
            data.setdefault("_code", entry.code)
        return data

    def level_path(self, level_id: str) -> str:
        return f"levels/{self.resolve_level(level_id).data_path}"

    def enemy_database(self) -> dict:
        """敌人属性库。约 6.4 MB（ark-nights）或 14.9 MB（GitHub）。"""
        return self.fetch_json("levels/enemydata/enemy_database.json")

    def enemy_handbook(self) -> dict:
        """敌人图鉴：名字、编号、描述、伤害类型。

        **只有 GitHub 镜像有这张表**；ark-nights 没有 `excel/`，
        这时返回空字典，名字改用属性库里的 `name` 字段。
        """
        try:
            return self.fetch_json("excel/enemy_handbook_table.json")
        except GamedataError:
            return {}

    def has_handbook(self) -> bool:
        try:
            self.fetch_json("excel/enemy_handbook_table.json")
            return True
        except GamedataError:
            return False

    # ---------------------------------------------------------------- 维护

    def release(self, rel_path: str) -> None:
        """丢掉内存里的一份数据（磁盘缓存不动）。

        给 `EnemyLibrary` 用：属性库解析成精简索引后，原始对象没有留着的
        必要，而它变成 Python 对象后会膨胀好几倍。
        """
        self._mem.pop(rel_path, None)

    def cached_files(self) -> list[Path]:
        if not self.cache_dir.exists():
            return []
        return sorted(p for p in self.cache_dir.rglob("*") if p.is_file())

    def cache_size(self) -> int:
        return sum(p.stat().st_size for p in self.cached_files())

    def clear_cache(self) -> tuple[int, int]:
        """删掉本地 gamedata 缓存，返回 (文件数, 释放字节数)。"""
        files = self.cached_files()
        total = sum(p.stat().st_size for p in files)
        for p in files:
            try:
                p.unlink()
            except OSError:
                pass
        self._mem.clear()
        self._index = None
        return len(files), total
