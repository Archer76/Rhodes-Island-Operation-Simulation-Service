// Command rios-tui 提供 R.I.O.S. 终端界面。
// 界面通过 data 包读取关卡和干员数据，通过逐行 JSON 协议调用独立引擎进程。
//
// 无参数启动交互界面，-selftest 执行无终端自检，-chapters 输出章节列表。
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"rios-sim/app/runtimeenv"
	"rios-sim/data"
)

// main 在退出前恢复原控制台代码页。os.Exit 不执行 defer，
// 因此 run 返回退出码，由 main 完成恢复后统一退出。
func main() {
	setupConsole()
	code := run()
	restoreConsole()
	os.Exit(code)
}

func run() int {
	var (
		selftest  = flag.Bool("selftest", false, "无终端自检：逐层渲染并断言，退出码即判据")
		preflight = flag.Bool("preflight", false, "启动前自检：逐项查发布目录是否完整")
		setup     = flag.Bool("setup", false, "准备首次运行环境（安装 Python 前需确认）")
		dumpCh    = flag.Bool("chapters", false, "打印章节表后退出")
		dumpEnv   = flag.String("envs", "", "打印该 zone 的环境分层后退出")
		dumpSt    = flag.String("stages", "", "打印该 zone 的关卡列表后退出（可配 -env 再筛）")
		env       = flag.String("env", "", "与 -stages 连用：按环境分层筛（EASY/NORMAL/TOUGH/ALL）")
		pack      = flag.String("install-datapack", "",
			"装入数据包（prts/theresa 派生，CC BY-NC-SA 4.0）：给 zip 或解开的目录")
		chkUpd = flag.Bool("check-updates", false,
			"只查「上游数据与数据包有没有新版」并打印，不动手")
		noUpd = flag.Bool("no-update-check", false,
			"打开时不做那次自动检查（离线排障用）")
	)
	flag.Parse()

	//: 数据包可以在**没有任何数据**的树上装（它本身就是来补数据的）⇒ 同样排在
	//: `resolveDataDir` 之前，与会话里的其它前置一个处置。
	if *pack != "" {
		return runInstallDatapack(*pack)
	}
	if *chkUpd {
		return runCheckUpdates()
	}

	//: ★ 自检与首次运行准备都要跑在 `resolveDataDir` **之前**：新装好的树本来就没有
	//: sqlite（§12.5：data 不随包），先跑那个的话会在它们有机会动手之前就退出。
	//: `-setup` 尤其如此 —— 它的**全部工作**就是「缺的时候补上」，而那个函数报的正是「缺」。
	if *preflight {
		return runPreflight()
	}
	if *setup {
		code := runSetup()
		if code != 0 {
			pauseIfInteractive("准备没有做完，上面写了缺什么、怎么补。")
		}
		return code
	}

	//: **无参数 ⇒ 这是玩家双击进来的那条路**：先看缺不缺东西，缺就自己跑一遍准备。
	//: 什么都不缺时 `runSetup` 一个字节都不打印（它那条哑路径），所以这里没有噪音。
	//: 判断"是不是无参数"用 flag.NFlag()：任何显式开关都不走这条路。
	if flag.NFlag() == 0 {
		if code := runSetup(); code != 0 {
			pauseIfInteractive("准备没有做完（上面写了缺什么、怎么补）。做完再双击一次就行。")
			return code
		}
		//: ★ 项目记录 2026-09-27：「让用户打开本工具的时候程序自动请求数据文件」。
		//: 数据齐了不代表是新的 —— 打开时顺手查一次（两条很小的请求），
		//: 有更新就按既有的那两条流程自动处理。查不到（离线）静默跳过。
		if *noUpd {
			fmt.Println("（-no-update-check：本次跳过上游更新检查）")
		} else if code := maybeAutoUpdate(); code != 0 {
			pauseIfInteractive("更新未完成，请按上方提示处理。")
			return code
		}
	}

	if err := resolveDataDir(); err != nil {
		if *selftest {
			report := newSelftestReport(selftestManifest)
			report.Skip("prerequisites", err.Error())
			_ = report.Emit(os.Stdout, 3)
		}
		fmt.Fprintln(os.Stderr, err)
		if !*selftest {
			pauseIfInteractive("")
		}
		return 3
	}

	stages, zones, err := data.LoadStageTable()
	if err != nil {
		if *selftest {
			report := newSelftestReport(selftestManifest)
			report.Skip("prerequisites", fmt.Sprintf("读关卡表失败：%v", err))
			_ = report.Emit(os.Stdout, 3)
		}
		fmt.Fprintf(os.Stderr, "★ 读关卡表失败：%v\n", err)
		if !*selftest {
			pauseIfInteractive("")
		}
		return 3
	}

	switch {
	case *selftest:
		return runSelftest(stages, zones)
	case *dumpCh:
		printChapters(stages, zones)
		return 0
	case *dumpEnv != "":
		printEnvs(stages, *dumpEnv)
		return 0
	case *dumpSt != "":
		printStages(stages, *dumpSt, *env)
		return 0
	}

	//: ★ 2026-09-27：开鼠标（博士要「和之前完全一样」——旧界面是 Textual，
	//: 那一排分类行他是拿鼠标点的）。`WithMouseCellMotion` 是**按格**上报，
	//: 够用且比 `AllMotion` 省事件；不认鼠标的屏在 `stack.go` 里被静默忽略。
	//: ⚠ 代价登记：终端里的鼠标从此被程序接管 ⇒ 想用鼠标**选文本**要按住 Shift
	//: （Textual 同理，所以这不是新引入的差异）。
	model := newRoot(newAppCtx(stages, zones), welcomeScreen{})
	defer model.shutdown()
	p := tea.NewProgram(model,
		tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "★ 界面退出：%v\n", err)
		pauseIfInteractive("")
		return 1
	}
	return 0
}

// newAppCtx 组装共享态。尺寸先给一个常见默认值，真值由 `tea.WindowSizeMsg` 补上。
func newAppCtx(stages []data.StageRecord, zones []data.ZoneRecord) *appCtx {
	return &appCtx{
		stages:    stages,
		zones:     zones,
		chapters:  data.ListChapters(stages, zones),
		w:         90,
		h:         26,
		dataDir:   data.DataDBDir(),
		guidesDir: guidesDir(),
		mode:      "auto", //: 照 Python 的 `State.__init__`（缺省「允许程序补充」）
		//: 助战开关的初值：**不用**。上限跟着它走（口径 1：不用 12、用 13），
		//: 只有这一处给出初值，屏上读的是它。
		squadLimit: squadLimitOf(false),
	}
}

func resolveDataDir() error           { return runtimeenv.ResolveDataDir() }
func dataDirCandidates() []string     { return runtimeenv.DataDirCandidates() }
func findDataDir() (string, []string) { return runtimeenv.FindDataDir() }

func printChapters(stages []data.StageRecord, zones []data.ZoneRecord) {
	for i, c := range data.ListChapters(stages, zones) {
		fmt.Printf("%3d  %-10s %-22s %-14s 关数=%-4d 部=%d\n",
			i, c.Key, c.Title, c.Subtitle, c.Levels, len(c.Parts))
	}
}

func printEnvs(stages []data.StageRecord, zone string) {
	envs := data.ZoneEnvs(zone, stages)
	fmt.Printf("zone=%s 环境分层 %d 档，界面是否展示=%v\n", zone, len(envs), data.ZoneEnvsShown(envs))
	for _, e := range envs {
		fmt.Printf("  %-8s %-12s 关数=%d\n", e.Env, e.Label, e.Levels)
	}
}

func printStages(stages []data.StageRecord, zone, env string) {
	got := data.ListStages(stages, data.StageFilter{ZoneID: zone, Env: env})
	fmt.Printf("zone=%s env=%q ⇒ %d 关\n", zone, env, len(got))
	for _, s := range got {
		fmt.Printf("  %-18s %-10s %-12s %-10s %s\n", s.LevelID, s.Code, s.Difficulty, s.DiffGroup, s.Name)
	}
}
