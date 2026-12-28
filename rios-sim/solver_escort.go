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
	if v == nil {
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
			if len(v.CivilianLosses) == 0 || e.T < v.CivilianLosses[0].Time {
				p.safeWaves++
			}
		}
	}
	if p.waves > 0 {
		p.negCivLosses = -len(v.CivilianLosses)
		if len(v.CivilianLosses) == 0 {
			// Surviving all barrage waves with zero civilian losses must outrank
			// any plan that lost civilians during the barrage.
			p.totalSafeWaves = p.waves * 2
		} else {
			for _, loss := range v.CivilianLosses {
				for _, wt := range waveTimes {
					if wt < loss.Time {
						p.totalSafeWaves++
					}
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
	return escortReturnsWithBench(st, sd, nil, roles, cd, ally, nil, 0)
}

func escortReturnsWithBench(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	cd map[string]float64,
	ally *allyCoveragePool,
	roster *core.RosterRead,
	maxOps int,
) []tacticalCandidate {
	if st == nil || sd.plan == nil || sd.v == nil || len(sd.v.CivilianLosses) == 0 || barrageProgress(sd.v).waves == 0 {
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
		if ev.Kind == "main_reunion_bsnake_screen_start" && ev.T <= sd.v.CivilianLosses[0].Time {
			start = ev.T
		}
	}
	if start < 0 {
		return nil
	}
	rowLastDeath := map[int]float64{}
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
				// Note: core.PlayPlan.Validate() forbids any two deploys from sharing
				// the same coordinate across a plan, so cellBusyUntil stays reserved
				// for all cells already present in sd.plan.Deploys.
				if ev.T >= start {
					if prev, ok := rowLastDeath[pos[1]]; !ok || ev.T > prev {
						rowLastDeath[pos[1]] = ev.T
					}
				}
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

	// Collect unique operators eligible for redeployment (plus unused bench ops if under maxOps).
	type escortUnit struct {
		order   core.DeployOrder
		isBench bool
	}
	var units []escortUnit
	seenOp := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		if seenOp[d.Operator] {
			continue
		}
		seenOp[d.Operator] = true
		units = append(units, escortUnit{order: d, isBench: false})
	}
	// Also collect unused bench projectile-intercept operators even when at maxOps
	// if an existing deploy never landed (e.g. DeployRejected due to characterLimit),
	// so we can replace the dead-weight slot cleanly.
	var droppedOp string
	if maxOps > 0 && len(seenOp) >= maxOps {
		for i := len(sd.plan.Deploys) - 1; i >= 0; i-- {
			op := sd.plan.Deploys[i].Operator
			if pending[op] > 0 {
				droppedOp = op
				break
			}
		}
	}
	if maxOps > 0 && (len(seenOp) < maxOps || droppedOp != "") {
		for _, c := range baseCands {
			if seenOp[c.Operator] {
				continue
			}
			r := roles[c.Operator]
			if len(seenOp) >= maxOps {
				if !r.ProjectileIntercept {
					continue
				}
			} else if r.Profession != "TANK" && r.Profession != "MEDIC" && !r.IsMelee && !r.ProjectileIntercept {
				continue
			}
			seenOp[c.Operator] = true
			units = append(units, escortUnit{
				order:   planFromState(st.LevelID, []CandidateRow{c}, roster).Deploys[0],
				isBench: true,
			})
		}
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
	sort.SliceStable(units, func(i, j int) bool {
		return opDurabilityRank(units[i].order.Operator) > opDurabilityRank(units[j].order.Operator)
	})

	readyAt := func(u escortUnit, lead float64) bool {
		if lead < 0 {
			return false
		}
		if u.isBench {
			return true
		}
		exit, ok := last[u.order.Operator]
		return ok && pending[u.order.Operator] == 0 && cd[u.order.Operator] > 0 && exit+cd[u.order.Operator]+0.1 <= lead
	}

	cellFreeAt := func(pos [2]int, lead float64, extraOccupied map[[2]int]bool) bool {
		if extraOccupied[pos] {
			return false
		}
		if busyUntil, exists := cellBusyUntil[pos]; exists && busyUntil+0.1 > lead {
			return false
		}
		return true
	}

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
			if !cellFreeAt(pos, lead, extraOccupied) {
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

	// Find a ranged medic placement that covers targetCell while staying behind it
	// on the same row (shielded from horizontal barrage) or on a safe tile.
	pickBackingMedicCell := func(medicOp string, targetCell [2]int, civCell [2]int, lead float64) ([2]int, string, bool) {
		extra := map[[2]int]bool{targetCell: true}
		if ally != nil {
			type choice struct {
				pos     [2]int
				dir     string
				sameRow bool
				dist    int
			}
			var best *choice
			for _, e := range ally.entries {
				if !e.isMedic || e.cand.Operator != medicOp {
					continue
				}
				if !e.coverSet[targetCell] || !cellFreeAt(e.cand.Position, lead, extra) {
					continue
				}
				sameRowBehind := e.cand.Position[1] == civCell[1] && e.cand.Position[0] > targetCell[0] && e.cand.Position[0] < civCell[0]
				// Avoid placing the medic in front of the blocker on the same barrage row.
				if e.cand.Position[1] == civCell[1] && e.cand.Position[0] <= targetCell[0] {
					continue
				}
				dx := e.cand.Position[0] - targetCell[0]
				if dx < 0 {
					dx = -dx
				}
				dy := e.cand.Position[1] - targetCell[1]
				if dy < 0 {
					dy = -dy
				}
				dist := dx + dy
				c := choice{pos: e.cand.Position, dir: e.cand.Direction, sameRow: sameRowBehind, dist: dist}
				if best == nil || (c.sameRow && !best.sameRow) || (c.sameRow == best.sameRow && c.dist < best.dist) {
					best = &c
				}
			}
			if best != nil {
				return best.pos, best.dir, true
			}
		}
		// Fallback without allyCoveragePool: ranged tile behind blocker on the same row within 3 tiles.
		for _, pos := range st.Map.RangedSpots() {
			if pos[1] != civCell[1] || pos[0] <= targetCell[0] || pos[0] >= civCell[0] || pos[0]-targetCell[0] > 3 {
				continue
			}
			if cellFreeAt(pos, lead, extra) {
				return pos, "Left", true
			}
		}
		return [2]int{}, "", false
	}

	var out []tacticalCandidate
	var interceptCandidates []tacticalCandidate
	var blockerMedicPairs []tacticalCandidate

	// If a projectile-intercepting operator is available (on field, dead & ready, or
	// on bench), generate timed intercept deployments/activations aligned to `start`
	// so enemy barrage projectiles entering their range are slowed and erased.
	lossRows := map[int]bool{}
	maxLossX := 0
	for _, loss := range sd.v.CivilianLosses {
		lossRows[loss.Cell[1]] = true
		if loss.Cell[0] > maxLossX {
			maxLossX = loss.Cell[0]
		}
	}
	for _, u := range units {
		r := roles[u.order.Operator]
		if !r.ProjectileIntercept || r.ProjectileInterceptSkill <= 0 {
			continue
		}
		charge := r.ProjectileInterceptChargeSec
		if charge < 5 {
			charge = 5
		}
		// Case 1: Already deployed and alive before `start` — schedule manual activation at `start`.
		if !u.isBench && pending[u.order.Operator] == 0 {
			if _, dead := last[u.order.Operator]; !dead {
				p := clonePlan(*sd.plan)
				for i := range p.Deploys {
					if p.Deploys[i].Operator == u.order.Operator {
						p.Deploys[i].Skill = r.ProjectileInterceptSkill
						p.Deploys[i].AutoSkill = false
					}
				}
				p.Skills = append(p.Skills, core.SkillOrder{
					Operator: u.order.Operator,
					Time:     start,
					Slot:     r.ProjectileInterceptSkill,
				})
				interceptCandidates = append(interceptCandidates, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("弹道拦截开技 %s@%.1fs", u.order.Operator, start),
				})
				continue
			}
		}
		// Case 2: Bench or dead & ready — deploy ahead of `start` on a ranged tile covering
		// the threatened civilian row(s), with manual activation right at `start`.
		depT := start - charge - 2.0
		if depT < 12.0 {
			depT = 12.0
		}
		if !u.isBench {
			exit, ok := last[u.order.Operator]
			if !ok || pending[u.order.Operator] != 0 || cd[u.order.Operator] <= 0 {
				continue
			}
			earliest := exit + cd[u.order.Operator] + 0.5
			if earliest > start-1.0 {
				continue
			}
			if earliest > depT {
				depT = earliest
			}
		}
		type spotChoice struct {
			pos   [2]int
			dir   string
			score int
		}
		var spots []spotChoice
		for _, pos := range st.Map.RangedSpots() {
			if pos[0] >= maxLossX || !cellFreeAt(pos, depT, nil) {
				continue
			}
			// Evaluate how many threatened rows a 3x4 directional range covers.
			for _, dir := range []string{"Down", "Up", "Left"} {
				sc := 0
				for y := range lossRows {
					dy := y - pos[1]
					switch dir {
					case "Down":
						if dy <= 0 && dy >= -4 {
							sc += 10
						}
					case "Up":
						if dy >= 0 && dy <= 4 {
							sc += 10
						}
					case "Left":
						if dy >= -1 && dy <= 1 {
							sc += 8
						}
					}
				}
				if sc > 0 {
					// Prefer tiles closer to the civilian column (x) so fireballs stay inside range longer.
					sc += pos[0]
					spots = append(spots, spotChoice{pos: pos, dir: dir, score: sc})
				}
			}
		}
		sort.SliceStable(spots, func(i, j int) bool {
			return spots[i].score > spots[j].score
		})
		for i, sp := range spots {
			if i >= 6 {
				break
			}
			at := depT
			ret := u.order
			ret.Time = &at
			ret.Position = sp.pos
			ret.Direction = sp.dir
			ret.Skill = r.ProjectileInterceptSkill
			ret.AutoSkill = false
			p := clonePlan(*sd.plan)
			nextState := sd.state
			if u.isBench && droppedOp != "" {
				filtered := make([]core.DeployOrder, 0, len(p.Deploys))
				for _, d := range p.Deploys {
					if d.Operator != droppedOp {
						filtered = append(filtered, d)
					}
				}
				p.Deploys = filtered
				stFiltered := make([]CandidateRow, 0, len(sd.state))
				for _, r := range sd.state {
					if r.Operator != droppedOp {
						stFiltered = append(stFiltered, r)
					}
				}
				nextState = stFiltered
			}
			p.Deploys = append(p.Deploys, ret)
			p.Skills = append(p.Skills, core.SkillOrder{
				Operator: u.order.Operator,
				Time:     start,
				Slot:     r.ProjectileInterceptSkill,
			})
			interceptCandidates = append(interceptCandidates, tacticalCandidate{
				state: nextState,
				plan:  p,
				label: fmt.Sprintf("弹道拦截护卫 %s@%v:%s", u.order.Operator, sp.pos, sp.dir),
			})
		}
	}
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
		var leads []float64
		if dT, ok := rowLastDeath[loss.Cell[1]]; ok && dT >= start && dT+0.5 < loss.Time-1.0 {
			leads = append(leads, dT+0.5)
		}
		leads = append(leads, loss.Time-1, start-1)

		for _, lead := range leads {
			addedForLead := 0
			for _, u := range units {
				if !readyAt(u, lead) {
					continue
				}
				cell, ok := pickCell(u.order.Operator, loss, lead, nil)
				if !ok {
					continue
				}
				at := lead
				ret := u.order
				ret.Time = &at
				ret.Position = cell
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				p.Deploys = append(p.Deploys, ret)
				out = append(out, tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", u.order.Operator, at)})
				if addedForLead < 2 && len(byRow[rowIdx]) < 6 {
					byRow[rowIdx] = append(byRow[rowIdx], singleChoice{row: loss.Cell[1], order: ret, lead: lead})
					addedForLead++
				}

				// For a melee blocker on a threatened row, also try pairing it with a
				// ready backing medic so the blocker sustains through the full barrage.
				if roles[u.order.Operator].IsMelee && len(blockerMedicPairs) < 8 {
					for _, mu := range units {
						if mu.order.Operator == u.order.Operator || roles[mu.order.Operator].Profession != "MEDIC" {
							continue
						}
						if !readyAt(mu, lead) {
							continue
						}
						mCell, mDir, mok := pickBackingMedicCell(mu.order.Operator, cell, loss.Cell, lead)
						if !mok {
							continue
						}
						mAt := lead + 0.3
						mRet := mu.order
						mRet.Time = &mAt
						mRet.Position = mCell
						mRet.Direction = mDir
						mp := clonePlan(*sd.plan)
						mp.Deploys = append(mp.Deploys, ret, mRet)
						blockerMedicPairs = append(blockerMedicPairs, tacticalCandidate{
							state: sd.state,
							plan:  mp,
							label: fmt.Sprintf("掩护配奶 %s+%s@%.1fs", u.order.Operator, mu.order.Operator, at),
						})
						break
					}
				}
			}
		}
	}

	// When two distinct civilian rows fail during the same barrage, prioritize
	// paired redeployments so both threatened rows receive simultaneous cover
	// before the LNS batch quota truncates the candidate list.
	var front []tacticalCandidate
	if len(byRow) >= 2 {
		for _, a := range byRow[0] {
			for _, b := range byRow[1] {
				if a.order.Operator == b.order.Operator || a.order.Position == b.order.Position {
					continue
				}
				p := clonePlan(*sd.plan)
				p.Deploys = append(p.Deploys, a.order, b.order)
				front = append(front, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("双行平民掩护 %s+%s", a.order.Operator, b.order.Operator),
				})
				if len(front) >= 8 {
					break
				}
			}
			if len(front) >= 8 {
				break
			}
		}
	}
	if len(interceptCandidates) > 0 {
		front = append(interceptCandidates, front...)
	}
	if len(blockerMedicPairs) > 0 {
		front = append(front, blockerMedicPairs...)
	}
	if len(front) > 0 {
		out = append(front, out...)
	}
	return out
}
