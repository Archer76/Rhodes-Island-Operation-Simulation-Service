package main

import (
	"context"
	"fmt"
	"strings"

	"rios-sim/app/bootstrap"
)

// 启动前自检的无界面核心逻辑已解耦至 rios-sim/app/bootstrap；本文件仅负责终端排版输出与退出码映射。

const repoURL = bootstrap.RepoURL

type pfItem struct {
	name   string
	ok     bool
	fatal  bool
	blocks bool
	detail string
	fix    string
}

func runPreflight() int {
	items := preflightChecks()
	fatal, blocked, todo := 0, 0, 0
	fmt.Println("R.I.O.S. 启动前自检")
	fmt.Println(strings.Repeat("─", 64))
	for _, it := range items {
		mark := "  ✓   "
		switch {
		case it.ok:
		case it.fatal:
			mark = "  ★ 缺 "
			fatal++
		case it.blocks:
			mark = "  起不来 "
			blocked++
		default:
			mark = "  待办 "
			todo++
		}
		fmt.Printf("%s%s\n", mark, it.name)
		if it.detail != "" {
			for _, ln := range strings.Split(it.detail, "\n") {
				fmt.Printf("        %s\n", ln)
			}
		}
		if !it.ok && it.fix != "" {
			for _, ln := range strings.Split(it.fix, "\n") {
				fmt.Printf("        %s\n", ln)
			}
		}
	}
	fmt.Println(strings.Repeat("─", 64))

	switch {
	case fatal > 0:
		fmt.Printf("★ %d 件致命缺件：这套目录不完整，界面不启动。\n", fatal)
		fmt.Println("  这几件本来由安装器保证装上；若你是手动解压的，请重新装一次，")
		fmt.Printf("  或到 %s/releases 重新下载。\n", repoURL)
		return 2
	case blocked > 0:
		fmt.Printf("★ %d 件还没做，界面现在起不来。\n", blocked)
		printFirstRunSteps()
		return 3
	}
	if todo > 0 {
		fmt.Printf("%d 件待办（界面仍可启动，缺的那部分功能会具名报错）。\n", todo)
		printFirstRunSteps()
		return 0
	}
	fmt.Println("全项通过。")
	return 0
}

func printFirstRunSteps() {
	fmt.Println()
	fmt.Println("首次运行要做的几件事（按顺序）：")
	fmt.Println("  1. 装 Python（若上面说没找到解释器）—— 到 https://www.python.org/downloads/ 自行下载")
	fmt.Println("     装完再双击一次 rios-tui.exe；扫码登录还要 pip install qrcode。")
	fmt.Println("  2. 取游戏数据（data/gamedata/）—— 这一步**不能构建，只能下载**。")
	fmt.Printf("     说明与地址：%s/blob/main/docs/data-sources.md\n", repoURL)
	fmt.Println("     ★ 安装出来的目录里工程侧 Python 住在 eng/，它的根也是 eng/ ⇒ 数据")
	fmt.Println("       实际落在 eng/data/gamedata/（两侧认同一处，别分两处放）。")
	fmt.Println("  3. 建派生库 —— 数据到位后跑：python -m ak_tactic db build（约 14 秒）")
	fmt.Println("     或 python tools/rebuild_data.py（把派生数据一次建齐）。")
	fmt.Println("  4. （可选）森空岛名册 —— 不登也能用，编队那一步手动输名字。")
}

func preflightChecks() []pfItem {
	raw := bootstrap.NewService().Preflight(context.Background())
	out := make([]pfItem, 0, len(raw))
	for _, r := range raw {
		out = append(out, pfItem{
			name:   r.Name,
			ok:     r.OK,
			fatal:  r.Fatal,
			blocks: r.Blocks,
			detail: r.Detail,
			fix:    r.Fix,
		})
	}
	return out
}

func interpreterName() string                              { return bootstrap.InterpreterName() }
func probePython(py string) (string, bool, error)          { return bootstrap.ProbePython(py) }
func parseProbeJSON(s string) (string, bool)               { return bootstrap.ParseProbeJSON(s) }
func dataMissDetail(d string, t []string, g string) string { return bootstrap.DataMissDetail(d, t, g) }
func credWord(s string) string                             { return bootstrap.CredWord(s) }
func fileExists(p string) bool                             { return bootstrap.FileExists(p) }
func dedupe(in []string) []string                          { return bootstrap.Dedupe(in) }
func firstNonEmptyLine(s string) string                    { return bootstrap.FirstNonEmptyLine(s) }
