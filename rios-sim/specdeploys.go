package main

import (
	"fmt"
	"sort"
	"strings"
)

// specdeploys.go：规格里的 `deploys` 那一串。
// H3: 未写 time 的部署保留运行期费用等待意图，不能在构造期预测
// 技能/撤退/击杀带来的费用。显式 time 保留一次性截止请求。
// 初费天赋按唯一上阵干员汇总一次，环境参数与模拟共用 StageEnv。

// SpecDeploy 是 `deploys` 里的一条。
type SpecDeploy struct {
	Time        float64 `json:"time"`
	Index       int     `json:"index"`
	CharID      string  `json:"char_id"`
	Cost        int     `json:"cost"`
	AutoSkill   bool    `json:"auto_skill"`
	WaitForCost bool    `json:"wait_for_cost,omitempty"`
	PlanOrder   bool    `json:"plan_order,omitempty"`
}

// DeployIndex is the zero-based row in the original deployment plan, independent of
// the order in which deployments succeed. A pointer preserves index zero in JSON.
type SpecSkillUse struct {
	Time        float64 `json:"time"`
	Cell        [2]int  `json:"cell"`
	Kind        string  `json:"kind,omitempty"`
	Operator    string  `json:"operator,omitempty"`
	DeployIndex *int    `json:"deploy_index,omitempty"`
}

// BuildSkillUses 造 `skill_uses`（计划顺序；若含 device_skills 则按时刻稳定合并）。
func BuildSkillUses(plan PlayPlan) []SpecSkillUse {
	out := make([]SpecSkillUse, 0, len(plan.Skills)+len(plan.DeviceSkills))
	for _, s := range plan.Skills {
		idx := skillDeploymentIndex(plan.Deploys, s)
		if idx < 0 {
			//: `Plan.validate` 已经拦过「给没部署的干员开技能」，走到这里
			//: 说明校验被绕过了——不静默给 (0,0)，那会变成「在原点开技能」。
			continue
		}
		out = append(out, SpecSkillUse{Time: s.Time, Cell: plan.Deploys[idx].Position, Kind: "operator", Operator: s.Operator, DeployIndex: &idx})
	}
	if len(plan.DeviceSkills) > 0 {
		for _, ds := range plan.DeviceSkills {
			out = append(out, SpecSkillUse{Time: ds.Time, Cell: ds.Cell, Kind: "device"})
		}
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].Time < out[j].Time
		})
	}
	return out
}

// A planned return changes the skill target cell only once its time arrives.
// Keep the first cell for early requests so the simulator can reject them
// at runtime as usual. The order of the skill requests remains unchanged.
func skillDeploymentIndex(deploys []DeployOrder, skill SkillOrder) int {
	first, active := -1, -1
	occurrence := 0
	for i, d := range deploys {
		if d.Operator != skill.Operator {
			continue
		}
		if skill.Occurrence != 0 {
			occurrence++
			if occurrence == skill.Occurrence {
				return i
			}
			continue
		}
		if first < 0 {
			first = i
		}
		if d.Time != nil && *d.Time > skill.Time {
			continue
		}
		if active < 0 || deploys[active].Time == nil || (d.Time != nil && *d.Time >= *deploys[active].Time) {
			active = i
		}
	}
	if active < 0 {
		return first
	}
	return active
}

// BuildEntityDeploys converts plan.EntityDeploys into EntityDeploySpec entries,
// resolving each owner name to the planned operator's CharID.
func BuildEntityDeploys(plan PlayPlan, rows []DeployRow) []EntityDeploySpec {
	if len(plan.EntityDeploys) == 0 {
		return nil
	}
	charByOp := make(map[string]string, len(rows))
	for _, r := range rows {
		if _, ok := charByOp[r.Operator]; !ok {
			charByOp[r.Operator] = r.Entry.CharID
		}
	}
	out := make([]EntityDeploySpec, 0, len(plan.EntityDeploys))
	for _, d := range plan.EntityDeploys {
		out = append(out, EntityDeploySpec{
			Time:        d.Time,
			Owner:       d.Owner,
			OwnerCharID: charByOp[d.Owner],
			Position:    d.Position,
			Direction:   d.Direction,
		})
	}
	return out
}

// BuildSkillStops converts plan.SkillStops into SkillStopSpec entries.
func BuildSkillStops(plan PlayPlan) []SkillStopSpec {
	if len(plan.SkillStops) == 0 {
		return nil
	}
	out := make([]SkillStopSpec, 0, len(plan.SkillStops))
	for _, s := range plan.SkillStops {
		out = append(out, SkillStopSpec{
			Time:     s.Time,
			Operator: s.Operator,
		})
	}
	return out
}

// DeployRow resolves one deployment's loadout, cost, request intent and plan identity.
//
// 为什么单独抽出来（第二十四批 `operators` 要用）：`build_spec` 里 `deploys` 与
// `operators` 是**同一个循环**里的两次 append ——
//
//	for d in sorted(sch.deployments, key=lambda d: d.time):
//	    operators.append(_operator_spec(inp, d))     # 顺序 = 这一串
//	    deploys.append({...})
//
// 所以两个键的**次序口径只能有一份**。各写一遍的症状是「两个键各自看着都合理、
// 但第 7 位起错开一格」——而配错人的面板在判决上只表现为「某个干员数字不对」。
type DeployRow struct {
	//: `plan.Deploys` 里的下标（**排序前**的先后，配对用）。
	PlanIdx   int
	Operator  string
	Position  [2]int
	Direction string
	Entry     LoadoutEntry
	Cost      int
	// Explicit deadline, or earliest eligibility (zero) for an automatic request.
	At        float64
	AutoSkill bool
	//: 计划里的**技能槽号**（`DeployOrder.Skill`，0–3）。
	//:
	//: ★ 口径（项目记录 2026-09-24）：**`0` 不等于「不用技能」**——除了一二星干员是真的
	//: 没有技能之外，0 都会选到**玩家的默认技能**；测试期间把 `0` 认定为 `1`。
	//: 绑定发生在 `buildOperatorOut`（走 `OperatorSkillIDs` 把槽号映射成技能 id）。
	Skill                 int
	Mastery               int
	SkillLevel            int
	WaitForCost           bool
	AdjacentHighground    bool
	WalkableCells         [][2]int
	DeployableMeleeCells  [][2]int
	DeployableAllCells    [][2]int
	DeployableRangedCells [][2]int
	NonDeployGroundCells  [][2]int
	MapKnown              bool
}

func stageNonDeployGroundCells(stage *Stage) [][2]int {
	if stage == nil || stage.Map.Tiles == nil {
		return nil
	}
	var out [][2]int
	for y := 0; y < stage.Map.Height && y < len(stage.Map.Tiles); y++ {
		for x := 0; x < stage.Map.Width && x < len(stage.Map.Tiles[y]); x++ {
			t := stage.Map.Tiles[y][x]
			if !t.DeployableMelee() && !t.DeployableRanged() && stage.Map.Walkable(x, y) {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

func stageWalkableCells(stage *Stage) [][2]int {
	if stage == nil || stage.Map.Tiles == nil {
		return nil
	}
	var out [][2]int
	for y := 0; y < stage.Map.Height; y++ {
		for x := 0; x < stage.Map.Width; x++ {
			if stage.Map.Walkable(x, y) {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

func stageHasAdjacentHighground(stage *Stage, col, row int) bool {
	if stage == nil || stage.Map.Tiles == nil {
		return false
	}
	for _, n := range [4][2]int{{col, row - 1}, {col, row + 1}, {col - 1, row}, {col + 1, row}} {
		nc, nr := n[0], n[1]
		if nr >= 0 && nr < len(stage.Map.Tiles) && nc >= 0 && nc < len(stage.Map.Tiles[nr]) {
			if strings.EqualFold(stage.Map.Tiles[nr][nc].Height, "HIGHLAND") {
				return true
			}
		}
	}
	return false
}

// BuildDeployRows resolves loadouts in plan order without predicting dynamic DP.
// At is an explicit deadline, or zero eligibility time when WaitForCost is true.
func BuildDeployRows(plan PlayPlan, roster RosterRead,
	stage *Stage) ([]DeployRow, error) {
	return buildDeployRowsWithInputs(plan, roster, stage, nil)
}
func buildDeployRowsWithInputs(plan PlayPlan, roster RosterRead, stage *Stage, inputs *buildInputs) ([]DeployRow, error) {
	if stage == nil && inputs != nil && (inputs.level != "" || inputs.path != "") {
		if st, _, err := inputs.stageData(); err == nil {
			stage = st
		}
	}
	rows := make([]DeployRow, 0, len(plan.Deploys))
	for i, d := range plan.Deploys {
		e, err := ResolveLoadout(d, roster)
		if err != nil {
			return nil, err
		}
		trust := 0.0
		if e.Trust != nil {
			trust = float64(*e.Trust)
		}
		module := ""
		if e.Module != nil {
			module = *e.Module
		}
		modLevel := 0
		if e.ModuleLevel != nil {
			modLevel = *e.ModuleLevel
		}
		stats, err := inputs.operatorStats(OperatorCalcConfig{
			CharID: e.CharID, Elite: e.Elite, Level: e.Level, Trust: trust,
			Potential: e.Potential, Module: module, ModuleLevel: modLevel,
		})
		if err != nil {
			return nil, fmt.Errorf("%s（%s）的部署费用：%v", d.Operator, e.CharID, err)
		}
		cost, err := costFromStats(stats)
		if err != nil {
			return nil, fmt.Errorf("%s（%s）的部署费用：%v", d.Operator, e.CharID, err)
		}
		// No predicted affordability time: the simulator owns the live balance.
		at := 0.0
		if d.Time != nil {
			at = *d.Time
		}
		slot, skillLevel, mastery, err := resolveDeploymentSkill(d, roster, e.CharID, inputs)
		if err != nil {
			return nil, fmt.Errorf("%s 的技能练度：%w", d.Operator, err)
		}
		var walkable [][2]int
		var deployableMelee [][2]int
		var deployableAll [][2]int
		var deployableRanged [][2]int
		var nonDeployGround [][2]int
		var mapKnown bool
		if e.CharID == clemntID || e.CharID == sbell2CharID || e.CharID == chen3CharID || e.CharID == ulpiaCharID || e.CharID == mcnistCharID {
			walkable = stageWalkableCells(stage)
		}
		if (e.CharID == chen3CharID || e.CharID == ulpiaCharID || e.CharID == mcnistCharID || e.CharID == radianCharID || e.CharID == wangCharID) && stage != nil && stage.Map.Tiles != nil {
			deployableMelee = stage.Map.MeleeSpots()
		}
		if e.CharID == wisdelCharID && stage != nil && stage.Map.Tiles != nil {
			melee := stage.Map.MeleeSpots()
			ranged := stage.Map.RangedSpots()
			deployableAll = make([][2]int, 0, len(melee)+len(ranged))
			deployableAll = append(deployableAll, melee...)
			deployableAll = append(deployableAll, ranged...)
		}
		if (e.CharID == radianCharID || e.CharID == wangCharID) && stage != nil && stage.Map.Tiles != nil {
			mapKnown = true
			deployableRanged = stage.Map.RangedSpots()
		}
		if e.CharID == wangCharID && stage != nil && stage.Map.Tiles != nil {
			nonDeployGround = stageNonDeployGroundCells(stage)
		}
		rows = append(rows, DeployRow{
			PlanIdx: i, Operator: d.Operator, Position: d.Position,
			Direction: d.Direction, Entry: e, Cost: cost, At: at,
			AutoSkill: d.AutoSkill, Skill: slot, Mastery: mastery, SkillLevel: skillLevel, WaitForCost: d.Time == nil,
			AdjacentHighground:    stageHasAdjacentHighground(stage, d.Position[0], d.Position[1]),
			WalkableCells:         walkable,
			DeployableMeleeCells:  deployableMelee,
			DeployableAllCells:    deployableAll,
			DeployableRangedCells: deployableRanged,
			NonDeployGroundCells:  nonDeployGround,
			MapKnown:              mapKnown,
		})
	}
	// Preserve plan identity/order. Explicit deadlines are independent at runtime.
	return rows, nil
}

// squadInitialCostBonus counts each deployed character once, before any action.
func squadInitialCostBonus(rows []DeployRow) (float64, error) {
	seen := map[string]DeployRow{}
	total := 0.0
	for _, r := range rows {
		e := r.Entry
		if previous, ok := seen[e.CharID]; ok {
			p := previous.Entry
			if p.Elite != e.Elite || p.Level != e.Level || p.Potential != e.Potential {
				return 0, fmt.Errorf("%s 重复部署的初费天赋练度冲突：计划第%d条 E%d/L%d/P%d，第%d条 E%d/L%d/P%d", e.CharID, previous.PlanIdx+1, p.Elite, p.Level, p.Potential, r.PlanIdx+1, e.Elite, e.Level, e.Potential)
			}
			continue
		}
		seen[e.CharID] = r
		bonus, err := TalentCostBonus(e.CharID, e.Elite, e.Level, e.Potential)
		if err != nil {
			return 0, err
		}
		total += bonus
	}
	return total, nil
}

// BuildDeploys 造 `deploys` 那一串。
func BuildDeploys(plan PlayPlan, roster RosterRead, stage *Stage) ([]SpecDeploy, error) {
	rows, err := BuildDeployRows(plan, roster, stage)
	if err != nil {
		return nil, err
	}
	return deploysFromRows(rows), nil
}

func deploysFromRows(rows []DeployRow) []SpecDeploy {
	out := make([]SpecDeploy, 0, len(rows))
	for i, r := range rows {
		out = append(out, SpecDeploy{
			Time: r.At, Index: i, CharID: r.Entry.CharID, Cost: r.Cost,
			AutoSkill: r.AutoSkill, WaitForCost: r.WaitForCost, PlanOrder: true,
		})
	}
	return out
}

// BuildDeploysFor 从两条路径读入，造 `deploys`（命令用）。
func BuildDeploysFor(planPath, rosterPath string) ([]SpecDeploy, error) {
	plan, err := ReadPlan(planPath)
	if err != nil {
		return nil, err
	}
	var rs RosterRead
	if rosterPath != "" {
		if rs, err = ReadRoster(rosterPath); err != nil {
			return nil, err
		}
	}
	st, err := LoadStage(plan.Stage)
	if err != nil {
		return nil, err
	}
	return BuildDeploys(plan, rs, st)
}
