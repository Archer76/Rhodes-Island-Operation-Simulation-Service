package solver

import (
	"encoding/json"
	"fmt"
	"strings"

	"rios-sim/core"
	"rios-sim/data"
	"rios-sim/maa"
	"rios-sim/mechanisms"
)

// VerdictView 是引擎战斗判决的核心展示字段。
type VerdictView struct {
	CivilianLosses []json.RawMessage  `json:"civilian_losses,omitempty"`
	Won            bool               `json:"won"`
	Elapsed        float64            `json:"elapsed"`
	Kills          int                `json:"kills"`
	Leaks          int                `json:"leaks"`
	Life           int                `json:"life"`
	DamageDealt    float64            `json:"damage_dealt"`
	ActionTraces   []core.ActionTrace `json:"action_traces,omitempty"`
}

// StarsOfVerdict 计算战斗判决对应的星级（0/2/3）。
func StarsOfVerdict(v VerdictView) int {
	if !v.Won {
		return 0
	}
	if v.Leaks > 0 || len(v.CivilianLosses) > 0 {
		return 2
	}
	return 3
}

// ExportRequest 封装导出 MAA 作业所需的全部无界面输入。
type ExportRequest struct {
	LevelID      string           `json:"level_id"`
	StageCode    string           `json:"stage_code"`
	Difficulty   string           `json:"difficulty"`
	RosterPath   string           `json:"roster_path"`
	GuidesDir    string           `json:"guides_dir"`
	SquadNames   []string         `json:"squad_names"`
	Support      string           `json:"support,omitempty"`
	Status       string           `json:"status"`
	Placeholders []mechanisms.Gap `json:"placeholders,omitempty"`
	PlanRaw      json.RawMessage  `json:"plan"`
	VerdictRaw   json.RawMessage  `json:"verdict"`
}

// ExportResult 返回 MAA 作业写盘结果及已用干员摘要。
type ExportResult struct {
	OutputPath string             `json:"output_path"`
	Plan       *core.PlayPlan     `json:"plan"`
	Operators  []maa.UsedOperator `json:"operators"`
	Brief      string             `json:"brief"`
	Stars      int                `json:"stars"`
}

// InspectSolvedPlan 将解算出的 plan JSON 结合名册文件还原为 PlayPlan 与 UsedOperator 列表。
func InspectSolvedPlan(planRaw json.RawMessage, rosterPath string) (*core.PlayPlan, []maa.UsedOperator, error) {
	if len(planRaw) == 0 {
		return nil, nil, nil
	}
	var plan core.PlayPlan
	if err := json.Unmarshal(planRaw, &plan); err != nil {
		return nil, nil, fmt.Errorf("解算结果不是一份打法：%v", err)
	}
	if strings.TrimSpace(rosterPath) == "" {
		return nil, nil, fmt.Errorf("名册没有可用路径，导出的编制要求取不到")
	}
	rr, err := core.ReadRoster(rosterPath)
	if err != nil {
		return nil, nil, fmt.Errorf("读名册 %s 失败：%w", rosterPath, err)
	}
	tbl := moduleTableBestEffort()
	ops, err := maa.UsedOperators(plan, &rr, tbl)
	if err != nil {
		return nil, nil, err
	}
	return &plan, ops, nil
}

// ExportMAA 校验机制缺口并写出 MAA 作业 JSON。
func (s *Service) ExportMAA(req ExportRequest) (*ExportResult, error) {
	if blocked, _ := CheckMechanismGaps(req.Status, req.Placeholders, req.VerdictRaw, req.PlanRaw); blocked {
		return nil, fmt.Errorf("%s；导出已禁用。", MechanismIncompleteMessage)
	}
	plan, ops, err := InspectSolvedPlan(req.PlanRaw, req.RosterPath)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, fmt.Errorf("没有可导出的编队。")
	}
	if strings.TrimSpace(req.LevelID) == "" {
		return nil, fmt.Errorf("没有选中的关卡")
	}

	note := ""
	stars := 0
	var v VerdictView
	if len(req.VerdictRaw) > 0 && json.Unmarshal(req.VerdictRaw, &v) == nil {
		stars = StarsOfVerdict(v)
		note = fmt.Sprintf("模拟预测：%s，%.1fs，击杀 %d，漏怪 %d，剩余生命 %d，总伤害 %.0f。\n",
			map[bool]string{true: "胜利", false: "失败"}[v.Won], v.Elapsed, v.Kills,
			v.Leaks, v.Life, v.DamageDealt)
		if stars < 3 {
			note += "**注意：这份方案不是三星**（有漏怪或掉命），放进 MAA 之前请先自行确认。\n"
		}
	}

	squad := "自动编队"
	if len(req.SquadNames) > 0 {
		squad = strings.Join(req.SquadNames, " ")
	}
	if req.Support != "" {
		squad += " +助战 " + req.Support
	}

	rr, err := core.ReadRoster(req.RosterPath)
	var rosterPtr *core.RosterRead
	if err == nil {
		rosterPtr = &rr
	}

	db, derr := data.OpenReadOnly("akdb")
	var tbl map[string]maa.ModuleInfo
	if derr == nil {
		defer db.Close()
		if t, terr := maa.ModuleTable(db); terr == nil {
			tbl = t
		}
	}

	job, err := maa.ToMaa(*plan, rosterPtr, tbl, db, maa.MaaOptions{
		StageName:    req.LevelID,
		Difficulty:   req.Difficulty,
		Title:        req.StageCode + " " + squad,
		Details:      note + "由 R.I.O.S. 解算导出；编制要求取自名册，含真实专精与模组。",
		SupportName:  req.Support,
		ActionTraces: v.ActionTraces,
	})
	if err != nil {
		return nil, err
	}
	path, err := maa.WriteJob(job, req.GuidesDir, req.StageCode)
	if err != nil {
		return nil, fmt.Errorf("写出作业失败：%w", err)
	}
	return &ExportResult{
		OutputPath: path,
		Plan:       plan,
		Operators:  ops,
		Brief:      maa.OperatorsBrief(ops),
		Stars:      stars,
	}, nil
}

func moduleTableBestEffort() map[string]maa.ModuleInfo {
	db, err := data.OpenReadOnly("akdb")
	if err != nil {
		return nil
	}
	defer db.Close()
	tbl, err := maa.ModuleTable(db)
	if err != nil {
		return nil
	}
	return tbl
}
