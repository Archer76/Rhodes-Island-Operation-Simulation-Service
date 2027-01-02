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
			mark = "  无法启动 "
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
		fmt.Printf("★ 缺少 %d 项必要文件，无法启动界面。\n", fatal)
		fmt.Println("  请重新运行安装程序，")
		fmt.Printf("  或到 %s/releases 重新下载。\n", repoURL)
		return 2
	case blocked > 0:
		fmt.Printf("★ 有 %d 项必要步骤未完成，无法启动界面。\n", blocked)
		printFirstRunSteps()
		return 3
	}
	if todo > 0 {
		fmt.Printf("有 %d 项可选步骤未完成。界面可正常启动，使用相关功能时会显示提示。\n", todo)
		printFirstRunSteps()
		return 0
	}
	fmt.Println("全项通过。")
	return 0
}

func printFirstRunSteps() {
	fmt.Println()
	fmt.Println("首次运行请依次完成以下步骤：")
	fmt.Println("  1. 如未找到解释器，请从 https://www.python.org/downloads/ 下载并安装 Python。")
	fmt.Println("     安装后重新启动 rios-tui.exe。扫码登录还需执行 pip install qrcode。")
	fmt.Println("  2. 下载游戏数据到 data/gamedata/。此数据无法在本地生成。")
	fmt.Printf("     说明与地址：%s/blob/main/docs/data-sources.md\n", repoURL)
	fmt.Println("     安装版使用 eng/ 作为 Python 项目根目录。")
	fmt.Println("       请将数据放在 eng/data/gamedata/，无需重复下载。")
	fmt.Println("  3. 构建派生库。下载完成后运行：python -m ak_tactic db build（约 14 秒）")
	fmt.Println("     或 python tools/rebuild_data.py（构建全部派生数据）。")
	fmt.Println("  4. 可选：登录森空岛同步名册，或在编队时手动输入干员名称。")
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
