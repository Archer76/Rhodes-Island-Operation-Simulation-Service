package main

import (
	"encoding/json"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"rios-sim/app/solver"
	"rios-sim/core"
	"rios-sim/maa"
)

// # 结果屏（对应 Python 的 `ResultScreen`，`app.py:2291`）
//
// 把通过的编队、模组、技能摆出来，并提供**导出**（这一屏存在的理由）。
//
// ## 这一屏**不挂 Esc**（项目记录 2026-09-17 裁定）
//
// 原话：「结果屏只留退出程序和回主界面」。所以 Esc 不被补上 —— 它在这里能做的事
// 与别的出口重复，而这一屏不是向导屏、没有"上一步"可退。
//
// 出口三个 ＋ 一个动作：
//
//   - `Q` 退出程序；
//   - `H` 回 [0] 准备屏（整轮重来，连关卡也忘掉）；
//   - `R` **回选关页**：退到关卡列表为止，章/分部/环境的选择都还留着，**编队也留着**
//     （换一关通常还是同一队）；
//   - `E` 导出 —— 不是出口，是这一屏存在的理由。
//
// ## 导出这一条链与作业本身**同一份取数**
//
// 人名清单走 `maa.OperatorsLines`（与写进 `doc.details` 的是同一个函数），编辑要求
// 取自**名册文件**（那份带 `potential`/`module`），模组名走库里的 `module` 表 ——
// 三处都不另起一份实现，否则屏幕上的字与实际落盘的作业迟早会不一样。

type resultScreen struct {
	//: 导出回执 / 失败原因（**具名**，不许只显示"导出失败"）
	msg string
}

func newResultScreen() *resultScreen { return &resultScreen{} }

func (*resultScreen) title() string { return "结果" }
func (*resultScreen) help() string {
	return "E 导出 · R 重选关卡 · H 主界面 · Q 退出"
}

type verdictView = solver.VerdictView

func starsOfVerdict(v verdictView) int { return solver.StarsOfVerdict(v) }

func (s *resultScreen) view(c *appCtx) string {
	var b strings.Builder
	code, levelID := "（无）", ""
	if c.stage != nil {
		code, levelID = c.stage.Code, c.stage.LevelID
	}
	b.WriteString(styleTitle.Render(code) + "　" + styleDim.Render(levelID) + "\n\n")

	if blocked, gaps := finalMechanismGaps(c); blocked {
		b.WriteString(mechanismIncompleteMessage + "\n\n")
		b.WriteString(mechanismGapLines(gaps))
		b.WriteString("\n导出已禁用；待这些机制完整建模后再解算。")
		if s.msg != "" {
			b.WriteString("\n\n" + s.msg)
		}
		return b.String()
	}
	if len(c.solvePlaceholders) > 0 {
		b.WriteString("以下占位仅属于排除候选，非结果缺口；当前完整计划可显示及导出。\n")
		b.WriteString(mechanismGapLines(c.solvePlaceholders) + "\n")
	}
	var v verdictView
	haveVerdict := false
	if len(c.solveVerdict) > 0 && json.Unmarshal(c.solveVerdict, &v) == nil {
		haveVerdict = true
	}
	switch {
	case c.solveNote != "" && !haveVerdict:
		b.WriteString("解算失败：" + c.solveNote + "\n")
	case !haveVerdict:
		b.WriteString("没有结果。\n")
	case starsOfVerdict(v) < 3:
		b.WriteString("这次没找到三星方案。\n")
	}
	if haveVerdict {
		st := starsOfVerdict(v)
		b.WriteString(fmt.Sprintf("  评价　　　%s%s（%s）\n",
			strings.Repeat("★", st), strings.Repeat("☆", 3-st),
			map[bool]string{true: "胜利", false: "失败"}[v.Won]))
		b.WriteString(fmt.Sprintf("  时长　　　%.1fs\n", v.Elapsed))
		b.WriteString(fmt.Sprintf("  击杀　　　%d\n", v.Kills))
		b.WriteString(fmt.Sprintf("  漏怪　　　%d\n", v.Leaks))
		//: ⚠ 权威的 `Verdict` 有 `max_life`，Go 的判决里没有，而界面手上的
		//: `data.StageRecord` 也没有这一列 ⇒ **分母显示不出来**（**登记为分歧**）。
		//: 要补得给 StageRecord 加列、或让引擎把 max_life 带回来（那会改判决的键集，
		//: 而 sim 那几套判据是逐字段比的，得一并核过）。
		b.WriteString(fmt.Sprintf("  剩余生命　%d\n", v.Life))
		b.WriteString(fmt.Sprintf("  总伤害　　%.0f\n", v.DamageDealt))
	}

	plan, ops, perr := loadSolved(c)
	b.WriteString("\n")
	switch {
	case perr != nil:
		b.WriteString("★ 解算结果取不出来：" + perr.Error() + "\n")
	case plan == nil:
		b.WriteString("没有可导出的编队。\n")
	default:
		b.WriteString(fmt.Sprintf("%s（%d 人，按部署顺序）\n",
			styleTitle.Render("用到的干员"), len(plan.Deploys)))
		for _, ln := range maa.OperatorsLines(ops) {
			b.WriteString("  " + ln + "\n")
		}
		//: 助战那一格**单列一行**：它不在这份打法的 `deploys` 里（是"要求"不是"部署"），
		//: 但会进导出的 `opers` 末尾（口径 1／3）。所以屏上要说清它是什么。
		if n := c.supportForSolve(); n != "" {
			b.WriteString("  " + pad("助战 "+n, 14) +
				styleDim.Render("第 13 格；只写名字，练度不用填") + "\n")
		}
		b.WriteString("\n" + styleDim.Render(
			"编制要求取自名册（真实专精 / 模组 / 信赖）。") + "\n")
	}
	depth := 0
	if n := len(c.solveSteps); n > 0 {
		depth = c.solveSteps[n-1].Depth
	}
	b.WriteString("\n" + styleDim.Render(fmt.Sprintf(
		"已评估 %d 个方案，最深 %d 人。", c.solveEvaluated, depth)) + "\n")
	if c.solveNote != "" {
		//: ★ `note` 必须摆出来：搜索"没有三星方案"有四种完全不同的来路（几何剪枝后
		//: 没候选／没位置可加／全是失败／到了人头上限），只说一句"没找到"的话四种
		//: 长得一模一样 —— 而一句话的差别决定了要不要去查模拟器。
		b.WriteString("\n" + c.solveNote + "\n")
	}
	b.WriteString("\n" + styleDim.Render("E 导出作业到 "+c.guidesDir+"/<关卡名>/"))
	if s.msg != "" {
		b.WriteString("\n\n" + s.msg)
	}
	return b.String()
}

func loadSolved(c *appCtx) (*core.PlayPlan, []maa.UsedOperator, error) {
	rosterPath := ""
	if c.roster != nil {
		rosterPath = c.roster.Path
	}
	return solver.InspectSolvedPlan(c.solvePlan, rosterPath)
}

// export 把结果编队写成 MAA 认得的作业（`ResultScreen.action_export`）。
func (s *resultScreen) export(c *appCtx) action {
	if blocked, _ := finalMechanismGaps(c); blocked {
		s.msg = mechanismIncompleteMessage + "；导出已禁用。"
		return action{kind: actNone}
	}
	if len(c.solvePlan) == 0 {
		s.msg = "没有可导出的编队。"
		return action{kind: actNone}
	}
	if c.stage == nil {
		s.msg = "★ 导出失败：没有选中的关卡"
		return action{kind: actNone}
	}
	rosterPath := ""
	if c.roster != nil {
		rosterPath = c.roster.Path
	}
	res, err := solver.NewService().ExportMAA(solver.ExportRequest{
		LevelID:      c.stage.LevelID,
		StageCode:    c.stage.Code,
		Difficulty:   c.stage.Difficulty,
		RosterPath:   rosterPath,
		GuidesDir:    c.guidesDir,
		SquadNames:   c.squad,
		Support:      c.supportForSolve(),
		Status:       c.solveStatus,
		Placeholders: c.solvePlaceholders,
		PlanRaw:      c.solvePlan,
		VerdictRaw:   c.solveVerdict,
	})
	if err != nil {
		s.msg = "★ 导出失败：" + err.Error()
		return action{kind: actNone}
	}
	c.exportPath = res.OutputPath
	s.msg = fmt.Sprintf("已导出 %s\n  用了 %d 名干员：%s", res.OutputPath, len(res.Plan.Deploys), res.Brief)
	return action{kind: actNone}
}

func (s *resultScreen) update(c *appCtx, k tea.KeyMsg) (screen, action) {
	switch {
	case keyIs(k, "e"):
		return s, s.export(c)
	case keyIs(k, "r"):
		//: 回**选关页**（`stageScreen`）：章／分部／环境的选择都留着，编队也留着
		return s, action{kind: actPopTo, match: func(scr screen) bool {
			_, ok := scr.(*stageScreen)
			return ok
		}}
	case keyIs(k, "h"):
		//: 回 [0] 准备屏（整轮重来，连关卡也忘掉）
		return s, action{kind: actPopTo, match: func(scr screen) bool {
			_, ok := scr.(welcomeScreen)
			return ok
		}}
	case keyIs(k, "q"):
		return s, action{kind: actQuit}
	}
	//: ★ **这里故意不处理 Esc**（见文件头：项目记录 2026-09-17 裁定）。
	return s, action{kind: actNone}
}
