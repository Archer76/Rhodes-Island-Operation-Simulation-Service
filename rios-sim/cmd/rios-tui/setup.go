package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"rios-sim/app/bootstrap"
)

// 首次运行时先检查 Python、游戏数据和派生库。环境完整时不输出准备信息。
// 下载和建库由 tools/rebuild_data.py 执行，子进程直接向终端输出进度。
// 仅在用户明确同意后才通过 winget 安装 Python，标准输入结束时不自动安装。

// wingetPythonIDs 按版本降序列出候选安装包，全部失败时显示官方下载地址。
var wingetPythonIDs = []string{
	"Python.Python.3.14",
	"Python.Python.3.13",
	"Python.Python.3.12",
}

// : 手动安装 Python 使用的官方下载页。
const pythonURL = "https://www.python.org/downloads/"

// pythonTestedMin 为已通过验证的最低 Python 版本。
//
// 2026-09-27 的两条读数（不是「应当能跑」那种自述）：
//
//	· 3.11.9 实测：`compileall ak_tactic tools` 全包通过、`python -m ak_tactic db info` rc=0；
//	· AST 扫全仓 298 个 .py：**3.11／3.12 独占特性各 0 处**（`match`／`except*`／
//	  `tomllib`／`StrEnum`／`Self`／`TaskGroup`／`zip(strict=)`／`bit_count`／`pairwise`
//	  逐个查过；粗扫报出来的两处「运行期联合类型」与一处 `strict=` 复核后是集合运算与
//	  领域参数，不是版本要求），且 280/298 个文件带 `from __future__ import annotations`
//	  ⇒ 注解里的 `X | Y` 不构成版本要求。
//
// ⇒ 判据取**保守**的一侧：**只把实测过的 3.11 当作「确定能跑」**，低于它给一条具名提示
// 而**不拦**（3.10 很可能也行，但我没有那个解释器实测 —— 未核就不许说成「支持」）。
const (
	pythonTestedMinMajor = bootstrap.PythonTestedMinMajor
	pythonTestedMinMinor = bootstrap.PythonTestedMinMinor
)

func parsePyVersion(v string) (int, int, bool) { return bootstrap.ParsePyVersion(v) }
func pythonTooOld(version string) bool         { return bootstrap.PythonTooOld(version) }

type setupStep struct {
	key  string
	what string
	why  string
}

func fromBootstrapSteps(in []bootstrap.SetupStep) []setupStep {
	out := make([]setupStep, 0, len(in))
	for _, s := range in {
		out = append(out, setupStep{key: s.Key, what: s.What, why: s.Why})
	}
	return out
}

func setupPlanFrom(pythonOK, pythonOld, dataOK, derivedOK bool) []setupStep {
	return fromBootstrapSteps(bootstrap.SetupPlanFrom(pythonOK, pythonOld, dataOK, derivedOK))
}
func requiredGamedataFiles(ddir string) []string { return bootstrap.RequiredGamedataFiles(ddir) }
func missingGamedataFile(ddir string) string     { return bootstrap.MissingGamedataFile(ddir) }
func setupPlan() []setupStep                     { return fromBootstrapSteps(bootstrap.NewService().SetupPlan(nil)) }
func probeInterpreter() (string, string)         { return bootstrap.ProbeInterpreter() }
func engRoot() string                            { return bootstrap.EngRoot() }
func rebuildScript() string                      { return bootstrap.RebuildScript() }

// runSetup 是 `-setup` 的入口。返回码即判据：0 = 可以起界面。
func runSetup() int {
	plan := setupPlan()

	//: ★ 常规路径：什么都不缺 ⇒ 立刻返回、不打印（入口每次都会调它）。
	if len(plan) == 0 {
		return 0
	}

	fmt.Println("R.I.O.S. 首次运行准备")
	fmt.Println(strings.Repeat("─", 64))
	fmt.Println("待完成的准备步骤：")
	for i, st := range plan {
		fmt.Printf("  %d. %s\n     （%s）\n", i+1, st.what, st.why)
	}
	fmt.Println(strings.Repeat("─", 64))
	fmt.Println("程序将自动完成准备步骤。安装 Python 前会请求确认，也可手动安装。")
	fmt.Println()

	py, ver := probeInterpreter()
	//: 「太旧」也走代装那条路（装上一个新的就盖过旧的），但它**不拦** —— 见 pythonTooOld。
	if py == "" || pythonTooOld(ver) {
		if got := offerPythonInstall(ver); got != "" {
			py = got
		}
	}
	needData := false
	for _, st := range plan {
		if st.key == "data" || st.key == "derived" {
			needData = true
		}
	}
	if needData {
		if py == "" {
			fmt.Println("★ 未检测到可用的 Python，无法下载数据或构建派生库。")
			fmt.Printf("  请从 %s 安装 Python，然后重新启动 rios-tui.exe。\n", pythonURL)
			return 3
		}
		if rc := runRebuildData(py); rc != 0 {
			return rc
		}
	}

	//: 复检：做完再问一遍「现在能不能起」。
	left := setupPlan()
	if len(left) == 0 {
		fmt.Println()
		fmt.Println("准备完成，正在启动界面。")
		return 0
	}
	//: 只剩 Python 这一项、而数据齐了 ⇒ 界面照常能起（登录／名册受限，界面自己会具名）。
	onlyPython := true
	for _, st := range left {
		if st.key != "python" {
			onlyPython = false
		}
	}
	if onlyPython {
		fmt.Println()
		fmt.Println("★ 缺少 Python，登录和名册功能暂不可用。其他功能可继续使用。")
		return 0
	}
	fmt.Println()
	fmt.Println("★ 以下步骤尚未完成：")
	for _, st := range left {
		fmt.Printf("  · %s（%s）\n", st.what, st.why)
	}
	return 3
}

// offerPythonInstall 走项目记录 2026-09-27 裁的那条路：**给链接 ＋ 问一句要不要代装**。
//
// `cur` 是现有解释器的版本（空串 = 没找到）。带上它是为了把话说准：**「没有」与「太旧」
// 是两句话** —— 对后者说「没找到 Python」是错话，而玩家会照着错话去查一个根本不缺的东西。
func offerPythonInstall(cur string) string {
	if cur == "" {
		fmt.Printf("未找到 Python 解释器，无法启动 %s。请选择安装方式。\n", interpreterName())
	} else {
		fmt.Printf("当前 Python 版本为 %s，低于已验证的最低版本 %d.%d。已验证版本为 3.11 和 3.14。\n",
			cur, pythonTestedMinMajor, pythonTestedMinMinor)
		fmt.Println("当前版本的兼容性尚未验证。建议安装已验证的版本。")
	}
	fmt.Printf("  · 手动安装：%s\n", pythonURL)
	fmt.Println("  · 自动安装：通过 winget 将官方包安装到当前用户目录（约 30 MB，无需管理员权限）")
	fmt.Print("按 Enter 手动安装，或输入 y 并按 Enter 确认自动安装： ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	if ans != "y" && ans != "yes" {
		fmt.Println("已选择手动安装。")
		return ""
	}
	//: 候选 id 从新到旧试；winget 自己会说哪个 id 不认。
	for _, id := range wingetPythonIDs {
		fmt.Printf("\n$ winget install --id %s -e\n", id)
		rc := runStreaming("winget", []string{
			"install", "--id", id, "-e",
			"--accept-package-agreements", "--accept-source-agreements",
			"--disable-interactivity",
		}, "")
		if rc != 0 {
			fmt.Printf("%s 安装失败，正在尝试下一个版本。\n", id)
			continue
		}
		//: 装完 PATH **未必**在本进程里刷新 ⇒ 直接去标准位置找它，找到就当场接着用，
		//: 免得玩家还得多开一次终端。
		if found := findFreshPython(); found != "" {
			_ = os.Setenv(envPython, found)
			fmt.Printf("安装完成，当前解释器：%s\n", found)
			return found
		}
		fmt.Println("安装完成。请关闭当前窗口并重新启动 rios-tui.exe，以刷新 PATH。")
		return ""
	}
	fmt.Printf("winget 安装失败。请手动安装：%s\n", pythonURL)
	return ""
}

// findFreshPython 在标准安装位置找刚装上的 python.exe（PATH 没刷新时的兜底）。
func findFreshPython() string {
	pats := []string{}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		pats = append(pats, filepath.Join(la, "Programs", "Python", "Python3*", "python.exe"))
	}
	pats = append(pats,
		filepath.Join("C:", "Python3*", "python.exe"),
		filepath.Join("C:", "Program Files", "Python3*", "python.exe"))
	hits := []string{}
	for _, pat := range pats {
		if got, err := filepath.Glob(pat); err == nil {
			hits = append(hits, got...)
		}
	}
	if len(hits) == 0 {
		return ""
	}
	//: 版本号大的优先（Python3.14 > Python3.9，按目录名字符串比就够用）
	sort.Sort(sort.Reverse(sort.StringSlice(hits)))
	return hits[0]
}

// shouldAutoSetup 判「这次该不该先跑一遍首次运行准备」。
//
// 判据两条，都是**必要**的：
//
//	· `nflag == 0` —— 玩家双击进来的那条路（无参数）。任何显式开关（`-selftest`、
//	  `-preflight`、`-dump*`…）都不走它，免得判据与排障被"顺手下载几十 MB"污染。
//	· 计划非空 —— 什么都不缺时 `runSetup` 本来就是哑的，这条只是让调用点读起来清楚。
//
// 单独抽成纯函数是为了能被判据直接喂两格走一遍：真跑一遍会去下载（长等待），
// 不该塞进无终端自检。
func shouldAutoSetup(nflag int, plan []setupStep) bool {
	return nflag == 0 && len(plan) > 0
}

// playerSteps 是**玩家真正需要的**那几步（`rebuild_data.py --only` 的 key，精确匹配）。
//
// ★ 为什么不是整跑（项目记录 2026-09-27 问「为什么 release 包还会拉 wiki 的干员正文和备注」）：
// 实测「谁在读这些产物」——Go 运行时与 `ak_tactic` 的**产品路径**里，
// `prts-notes.sqlite`（wiki 干员备注）与 `op-briefs.txt`（备注语料展平）**零命中**，
// `ranges.json` 也只被 prts 抓取器自己读。它们只在**判据与开发审计**里用
// （`check_data_ready.py`／`audit_op_notes.py`／`fetch_prts_notes.py`）。
//
// 而这三步是硬依赖：
//
//	· `akdb.sqlite`    —— 界面取关卡表、干员库（`rios-sim/data`）都读它；
//	· `stage 表`       —— 关卡索引，顺带产出引擎要的 `gamedata/_level_index.json` 缓存；
//	· `enemydb.sqlite` —— 引擎的 `refraction.go` 在读（敌人抗性那一族）。
//
// ★ 2026-09-27 项目决策：**关卡数据随用随取** —— 「关卡文件」那一步**从这份清单里去掉了**
// （它本来会一次下 1765 个文件、98 MB、5～25 分钟）。改成玩家选定某一关时，由
// `onStagePicked` 调桥的 `ensure_level` 取那**一个**文件（约 60 KB）。
// ⇒ 首次运行只剩下面三步；想一次取齐的人仍旧可以跑 `cache --fetch-levels`。
//
// ⇒ 整跑会让玩家白等两段联网抓取（prts 备注与范围页），还顺带把
// `fetch_prts_notes.py` 拖进安装包 —— 那两件都该只留在开发侧。
// ★ 2026-09-28 补第一步「gamedata 源表」：离线建干员库要 8 张 excel 源表
// （`excel/character_table.json` 等），而"随用随取"只覆盖关卡文件 —— 这批源表
// **原先没有任何取数步骤**，全新机器上首启必然挂在第一步（报错还把玩家指去
// GitHub 手动下载）。现在它是正经的一步：联网取、可续跑、带百分比与速度。
var playerSteps = []string{"gamedata 源表", "akdb.sqlite", "stage 表", "enemydb.sqlite"}

// runCheckUpdates 只查一次更新并打印读数，**不动手**（`-check-updates`）。
//
// 这一条是给排障与发布前核对用的：它把「本地记的是哪一版、上游是哪一版、
// 该不该动手」原样摆出来，而 `maybeAutoUpdate` 是它的自动版（查完就做）。
func runCheckUpdates() int {
	info, err := checkUpdates()
	if err != nil {
		fmt.Printf("★ 检查更新失败：%s\n", err)
		return 3
	}
	pl, lt := info.PackLocal, info.PackLatest
	if pl == "" {
		pl = "（未安装）"
	}
	if lt == "" {
		lt = "（没查到）"
	}
	fmt.Println("== 上游游戏数据 ==")
	fmt.Printf("  本地版本：%s\n", lastLineOf(info.DataLocal))
	fmt.Printf("  上游版本：%s\n", lastLineOf(info.DataRemote))
	fmt.Printf("  结论：%s\n", info.Note)
	fmt.Println("== 数据包 ==")
	fmt.Printf("  已安装：%s｜最新：%s\n", pl, lt)
	if info.PackUpdate {
		fmt.Println("  结论：有新版")
	} else {
		fmt.Println("  结论：无更新或尚未核实")
	}
	if acts := updateActions(info); len(acts) == 0 {
		fmt.Println("⇒ 不需要更新。")
	} else {
		fmt.Printf("下次启动时将自动执行：%s\n", strings.Join(acts, "、"))
	}
	return 0
}

// lastLineOf 取多行版本串的最后一行（`data_version.txt` 的第三行才是版本号）。
func lastLineOf(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "（无记录）"
	}
	lines := strings.Split(s, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// maybeAutoUpdate 在**打开工具时**自动请求一次数据文件（项目记录 2026-09-27 要求）：
// 「让用户打开本工具的时候程序自动请求数据文件」。
//
// 三件性质：
//   - **便宜**：两条很小的请求（上游版本戳几百字节 ＋ 一次 releases API）；
//   - **不误报**：查不到（离线、被墙）就**静默跳过**，绝不把"没问到"说成"有新版本"；
//   - **不动手就没损失**：真要更新时走的是既有的那两条流程（重建 / 拉数据包），
//     它们本来就"只加不删、缺件具名、每项任务一条进度条"。
func maybeAutoUpdate() int {
	info, err := checkUpdates()
	if err != nil || info == nil || !info.Checked {
		return 0 //: 查不到当无事发生；不打印、不拦路
	}
	acts := updateActions(info)
	if len(acts) == 0 {
		return 0
	}
	fmt.Println()
	fmt.Println("检测到新版本，正在更新：")
	if info.DataUpdate {
		fmt.Printf("  · 游戏数据：%s → %s\n",
			lastLineOf(info.DataLocal), lastLineOf(info.DataRemote))
	}
	if info.PackUpdate {
		fmt.Printf("  · 数据包：%s → %s\n", info.PackLocal, info.PackLatest)
	}
	for _, a := range acts {
		switch a {
		case "rebuild":
			py, _ := probeInterpreter()
			if py == "" {
				fmt.Printf("★ 未检测到可用的 Python，无法重建数据。下载地址：%s\n", pythonURL)
				return 3
			}
			if rc := runRebuildData(py); rc != 0 {
				return rc
			}
		case "pack":
			if rc := runDatapackFetch(); rc != 0 {
				return rc
			}
		}
	}
	fmt.Println("更新完成。")
	return 0
}

// runDatapackFetch 从数据仓拉最新数据包并装入（`datapack --fetch-latest`）。
func runDatapackFetch() int {
	script := rebuildScript()
	if script == "" {
		fmt.Println("★ 找不到 tools/rebuild_data.py。请检查安装目录中的 eng/tools/。")
		return 3
	}
	root := filepath.Dir(filepath.Dir(script))
	py, _ := probeInterpreter()
	if py == "" {
		fmt.Printf("★ 缺少 Python，无法更新数据包。下载地址：%s\n", pythonURL)
		return 3
	}
	fmt.Println("  正在从公开仓库下载数据包（约 2.5 MB）。")
	rc := runStreaming(py, []string{"-m", "ak_tactic", "datapack", "--fetch-latest"}, root)
	if rc != 0 {
		fmt.Printf("★ 数据包更新失败（退出码 %d）。游戏数据不受影响。\n", rc)
		return 3
	}
	return 0
}

// runInstallDatapack 装入数据包（`-install-datapack <zip|目录>`）。
//
// ★ 这个包是**可选**的：它只装 prts.wiki 与 theresa.wiki 那两块派生数据
// （许可是 CC BY-NC-SA 4.0，见仓里的 THIRD-PARTY.md）。装上就不必再去抓那两站。
// 游戏本体数据**不在包里**（那部分不可再分发），照样要自己取。
//
// 走的就是 Python 那条命令（校验逻辑只有一份，在 `ak_tactic/datapack.py` 里：
// 先验包内五份许可/来源文件齐不齐、有没有夹带本体数据，缺一件就拒装）。
func runInstallDatapack(pack string) int {
	if _, err := os.Stat(pack); err != nil {
		fmt.Printf("★ 找不到数据包：%s\n", pack)
		return 3
	}
	script := rebuildScript()
	if script == "" {
		fmt.Println("★ 找不到 tools/rebuild_data.py。请检查安装目录中的 eng/tools/。")
		return 3
	}
	root := filepath.Dir(filepath.Dir(script))
	py, ver := probeInterpreter()
	if py == "" {
		fmt.Printf("★ 缺少 Python，无法安装数据包。下载地址：%s\n", pythonURL)
		return 3
	}
	_ = ver
	fmt.Println("装入数据包（会先校验包内许可与来源文件，并拒绝含游戏本体数据的包）：")
	fmt.Printf("  $ %s -m ak_tactic datapack --install \"%s\"\n", py, pack)
	fmt.Println()
	rc := runStreaming(py, []string{"-m", "ak_tactic", "datapack",
		"--install", pack}, root)
	if rc != 0 {
		fmt.Println()
		fmt.Printf("★ 安装失败（退出码 %d）。请查看上方的错误详情。\n", rc)
		return 3
	}
	fmt.Println()
	fmt.Println("安装完成。数据包不含关卡地图、敌人数值和游戏源表。")
	fmt.Println("      启动 rios-tui.exe 后，程序将自动下载缺失的数据。")
	return 0
}

// runRebuildData 跑那条「把数据与派生库一次做齐」的命令。
//
// ★ 2026-09-27 改：**每项任务一条进度条**（博士要求：「初次运行时的下载不用逐条
// 给出在下载什么东西，每项任务渲染一个进度条就行了」）。做法是
// `--progress-file` ＋ `--quiet`：子进程把进度写成 JSONL 到文件、把各步的原话
// 改写成日志文件；这边按偏移量增量读那个文件、原地重画进度条。
// 失败时那一步的 msg 里已经带着日志尾部（Python 侧拼好的），照旧具名。
func runRebuildData(py string) int {
	script := rebuildScript()
	if script == "" {
		fmt.Println("★ 找不到 tools/rebuild_data.py。请检查安装目录中的 eng/tools/。")
		fmt.Println("  请检查安装是否完整，或手动运行：python tools/rebuild_data.py")
		return 3
	}
	root := filepath.Dir(filepath.Dir(script))
	only := strings.Join(playerSteps, ",")
	pf := filepath.Join("./temp", fmt.Sprintf("rios-progress-%d.jsonl", os.Getpid()))
	_ = os.MkdirAll(filepath.Dir(pf), 0o755)
	defer func() { _ = os.Remove(pf) }()

	fmt.Println()
	fmt.Printf("正在下载数据并构建数据库（共 %d 步）：\n", len(playerSteps))
	fmt.Println("  本次处理游戏源表、干员库、关卡索引和敌人库。")
	fmt.Println("  关卡地图按需下载。")
	fmt.Println("  本次不下载开发工具使用的 Wiki 备注语料与范围索引。")
	fmt.Println("  按 Ctrl+C 可中断，下次启动时继续。")
	fmt.Println()

	err := waitWithBars(func(progressFile string) error {
		c := exec.Command(py, script, "--only", only,
			"--progress-file", progressFile, "--quiet")
		c.Dir = root
		//: ★ 2026-09-28 补 `c.Env`：不设就继承本进程的环境，而中文 Windows 上
		//: Python 的 stdout 会是 **cp936**，日志落盘成 GBK、界面按 UTF-8 读 ⇒
		//: 失败原因那几行全是乱码（首次启动截图里就是"�� gamedata �ؽ���Ա�⡭"）。
		//: 与桥那条**用同一份** `pythonEnv()`（UTF-8 两项 ＋ 不写 __pycache__）。
		c.Env = pythonEnv()
		//: **继承 stdio，不抓管道**（本机沙箱下抓管道会 EPERM；见 progress.go 的文件头）
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		return c.Run()
	}, pf)

	rc := 0
	if err != nil {
		rc = 1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			rc = ee.ExitCode()
		}
	}
	if rc != 0 {
		fmt.Println()
		fmt.Printf("★ 当前步骤失败（退出码 %d）。\n", rc)
		fmt.Println("  手动运行以下命令可查看详细输出：")
		fmt.Printf("    cd /d \"%s\"\n", root)
		fmt.Printf("    %s tools\\rebuild_data.py --only %s\n", py, only)
		fmt.Println("  请根据输出中的步骤名称和缺失项排查。")
		return 3
	}
	return 0
}

// runStreaming 将子进程的标准输入、输出和错误流连接到当前终端，实时显示安装进度。
func runStreaming(exe string, args []string, dir string) int {
	cmd := exec.Command(exe, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	//: 环境**一处拼装**（`pythonEnv`）：UTF-8 两项防编码崩，`PYTHONDONTWRITEBYTECODE`
	//: 防它往 eng/ 里写 __pycache__ —— 那一项原先由 `启动.cmd` 设，现在搬进了 Go（§12.9）。
	cmd.Env = pythonEnv()
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	if err := cmd.Start(); err != nil {
		fmt.Printf("★ 启动失败：%v\n", err)
		return 1
	}
	//: 给一个宽到不会误杀的上限：下载与建库是分钟级的。
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			return 1
		}
		return 0
	case <-time.After(2 * time.Hour):
		_ = cmd.Process.Kill()
		fmt.Println("★ 超过 2 小时仍未结束，已中止。")
		return 1
	}
}
