package main

import (
	"fmt"
	"sort"

	"rios-sim/core"
)

// Compare actual barrage progress, not elapsed time (which can simply mean
// the boss took longer to reach the same phase). Leave other fights unchanged.
type escortProgress struct {
	waves, safeWaves, negCivLosses, totalSafeWaves, survivors int
}

func barrageProgress(v *Verdict) escortProgress {
	var p escortProgress
	if v == nil || v.Leaks > 0 || len(v.CivilianLosses) == 0 {
		return p
	}
	retreats := 0
	var waveTimes []float64
	for _, e := range v.Events {
		if e.Kind == "retreat" {
			retreats++
		}
		if e.Kind == "main_reunion_bsnake_screen_wave" {
			p.waves++
			waveTimes = append(waveTimes, e.T)
			if e.T < v.CivilianLosses[0].Time {
				p.safeWaves++
			}
		}
	}
	if p.waves > 0 {
		p.negCivLosses = -len(v.CivilianLosses)
		for _, loss := range v.CivilianLosses {
			for _, wt := range waveTimes {
				if wt < loss.Time {
					p.totalSafeWaves++
				}
			}
		}
		p.survivors = max(0, v.Deployed-v.OperatorDeaths-retreats)
	}
	return p
}

// The screen attack travels horizontally. Prefer an unoccupied tile in
// front of the lost civilian, with a medic covering the interception point.
func escortReturns(st *Stage, sd scoredState, roles map[string]opRoleInfo, cd map[string]float64, ally *allyCoveragePool) []tacticalCandidate {
	if st == nil || sd.plan == nil || barrageProgress(sd.v).waves == 0 {
		return nil
	}
	last := map[string]float64{}
	pending := map[string]int{}
	// Track per-cell occupancy dynamically: a tile whose occupant died or
	// retreated before `lead` (with no later planned deploy there) is reusable.
	cellBusyUntil := map[[2]int]float64{}
	opLastPos := map[string][2]int{}
	deployCursor := map[string]int{}
	opPositions := map[string][][2]int{}
	for _, d := range sd.plan.Deploys {
		pending[d.Operator]++
		opPositions[d.Operator] = append(opPositions[d.Operator], d.Position)
		cellBusyUntil[d.Position] = 1e9
	}
	start := -1.0
	for _, ev := range sd.v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			pending[name]--
			delete(last, name)
			idx := deployCursor[name]
			if idx < len(opPositions[name]) {
				opLastPos[name] = opPositions[name][idx]
				deployCursor[name] = idx + 1
			}
		case "death", "retreat":
			last[name] = ev.T
			if pos, ok := opLastPos[name]; ok {
				// Only mark freed if no later unexecuted deploy targets this cell.
				cellBusyUntil[pos] = ev.T
			}
		case "main_reunion_bsnake_screen_start":
			if ev.T <= sd.v.CivilianLosses[0].Time {
				start = ev.T
			}
		}
	}
	// Any unexecuted deploy (or timed deploy after death) still reserves its cell.
	for op, rem := range pending {
		if rem > 0 {
			for i := deployCursor[op]; i < len(opPositions[op]); i++ {
				cellBusyUntil[opPositions[op][i]] = 1e9
			}
		}
	}
	if start < 0 {
		return nil
	}
	covered := map[[2]int]bool{}
	if ally != nil {
		for _, e := range ally.entries {
			if !e.isMedic {
				continue
			}
			for _, d := range sd.plan.Deploys {
				if d.Operator != e.cand.Operator || d.Position != e.cand.Position || d.Direction != e.cand.Direction || d.Time != nil && *d.Time > start {
					continue
				}
				if t, dead := last[d.Operator]; dead && t < start {
					continue
				}
				for pos := range e.coverSet {
					covered[pos] = true
				}
			}
		}
	}

	// Collect unique operators eligible for redeployment, prioritizing durable blockers.
	var uniqueDeploys []core.DeployOrder
	seenOp := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		if seenOp[d.Operator] {
			continue
		}
		seenOp[d.Operator] = true
		uniqueDeploys = append(uniqueDeploys, d)
	}
	opDurabilityRank := func(op string) int {
		r := roles[op]
		if r.Profession == "TANK" {
			return 4
		}
		if r.IsMelee && !r.IsVanguard {
			return 3
		}
		if r.Profession == "MEDIC" {
			return 2
		}
		if r.IsMelee {
			return 1
		}
		return 0
	}
	sort.SliceStable(uniqueDeploys, func(i, j int) bool {
		return opDurabilityRank(uniqueDeploys[i].Operator) > opDurabilityRank(uniqueDeploys[j].Operator)
	})

	pickCell := func(op string, loss CivilianLoss, lead float64, extraOccupied map[[2]int]bool) ([2]int, bool) {
		spots := st.Map.RangedSpots()
		if roles[op].IsMelee {
			spots = st.Map.MeleeSpots()
		}
		var cells [][2]int
		for _, pos := range spots {
			if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
				continue
			}
			if extraOccupied[pos] {
				continue
			}
			if busyUntil, exists := cellBusyUntil[pos]; exists && busyUntil+0.1 > lead {
				continue
			}
			cells = append(cells, pos)
		}
		if len(cells) == 0 {
			return [2]int{}, false
		}
		sort.SliceStable(cells, func(i, j int) bool {
			if covered[cells[i]] != covered[cells[j]] {
				return covered[cells[i]]
			}
			return cells[i][0] > cells[j][0]
		})
		return cells[0], true
	}

	var out []tacticalCandidate
	type singleChoice struct {
		row   int
		order core.DeployOrder
		lead  float64
	}
	var byRow [][]singleChoice
	seenRow := map[int]int{}
	for _, loss := range sd.v.CivilianLosses {
		rowIdx, exists := seenRow[loss.Cell[1]]
		if !exists {
			rowIdx = len(byRow)
			seenRow[loss.Cell[1]] = rowIdx
			byRow = append(byRow, nil)
		}
		for _, lead := range []float64{start - 1, loss.Time - 1} {
			for _, d := range uniqueDeploys {
				exit, ok := last[d.Operator]
				if !ok || pending[d.Operator] != 0 || cd[d.Operator] <= 0 || exit+cd[d.Operator]+0.1 > lead {
					continue
				}
				cell, ok := pickCell(d.Operator, loss, lead, nil)
				if !ok {
					continue
				}
				at := lead
				ret := d
				ret.Time = &at
				ret.Position = cell
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				p.Deploys = append(p.Deploys, ret)
				out = append(out, tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", d.Operator, at)})
				if len(byRow[rowIdx]) < 4 {
					byRow[rowIdx] = append(byRow[rowIdx], singleChoice{row: loss.Cell[1], order: ret, lead: lead})
				}
			}
		}
	}

	// When two distinct civilian rows fail during the same barrage, prioritize
	// paired redeployments so both threatened rows receive simultaneous cover
	// before the LNS batch quota truncates the candidate list.
	if len(byRow) >= 2 {
		var pairs []tacticalCandidate
		for _, a := range byRow[0] {
			for _, b := range byRow[1] {
				if a.order.Operator == b.order.Operator || a.order.Position == b.order.Position {
					continue
				}
				p := clonePlan(*sd.plan)
				p.Deploys = append(p.Deploys, a.order, b.order)
				pairs = append(pairs, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("双行平民掩护 %s+%s", a.order.Operator, b.order.Operator),
				})
				if len(pairs) >= 8 {
					break
				}
			}
			if len(pairs) >= 8 {
				break
			}
		}
		if len(pairs) > 0 {
			out = append(pairs, out...)
		}
	}
	return out
}
