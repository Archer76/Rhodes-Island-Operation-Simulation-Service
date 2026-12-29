package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

func barrageStartsAt(e Event) bool { return e.Kind == "main_reunion_bsnake_screen_start" }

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

	// Track per-cell occupancy dynamically: a tile whose occupant died or
	// retreated before `lead` (with no later planned deploy there) is reusable.
	history := deploymentHistory(*sd.plan, sd.v)
	cellBusyUntil := map[[2]int]float64{}
	landed := map[string]bool{}
	unlanded := map[string][]int{}
	for _, a := range history {
		cellBusyUntil[a.cell] = a.end
		if a.landed {
			landed[a.name] = true
		} else {
			unlanded[a.name] = append(unlanded[a.name], a.index)
		}
	}
	start := -1.0
	for _, ev := range sd.v.Events {
		if barrageStartsAt(ev) && ev.T <= sd.v.CivilianLosses[0].Time {
			start = ev.T
		}
	}
	if start < 0 {
		return nil
	}
	rowLastDeath := map[int]float64{}
	for _, a := range history {
		if !a.landed {
			continue
		}
		delete(last, a.name)
		if !math.IsInf(a.end, 1) && (sd.v.Elapsed <= 0 || actionFrame(a.end) <= actionFrame(sd.v.Elapsed)) {
			last[a.name] = a.end
			if a.end >= start {
				rowLastDeath[a.cell[1]] = max(rowLastDeath[a.cell[1]], a.end)
			}
		}
	}
	covered := liveHealingCover(sd, ally, "", start)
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
			if len(unlanded[op]) > 0 && !landed[op] {
				droppedOp = op
				break
			}
		}
	}
	squadSize := len(seenOp)
	if maxOps > 0 && (len(seenOp) < maxOps || droppedOp != "") {
		for _, c := range baseCands {
			if seenOp[c.Operator] {
				continue
			}
			r := roles[c.Operator]
			if squadSize >= maxOps {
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

	busyExcluding := func(stale []int) map[[2]int]float64 {
		if len(stale) == 0 {
			return cellBusyUntil
		}
		busy := map[[2]int]float64{}
		for _, a := range history {
			if !slices.Contains(stale, a.index) {
				busy[a.cell] = a.end
			}
		}
		return busy
	}

	readyAt := func(u escortUnit, lead, lossTime float64) ([]int, bool) {
		if lead < 0 {
			return nil, false
		}
		if u.isBench {
			return nil, true
		}
		stale, ok := stalePendingIndices(*sd.plan, unlanded[u.order.Operator], lossTime, sd.v.Elapsed)
		if !ok {
			return nil, false
		}
		// An operator whose only planned deploy(s) never landed before the loss/end
		// has not entered the field yet and is immediately deployable once retargeted.
		if !landed[u.order.Operator] {
			return stale, true
		}
		exit, exited := last[u.order.Operator]
		if !exited || cd[u.order.Operator] <= 0 || actionFrame(exit+cd[u.order.Operator]) > actionFrame(lead) {
			return nil, false
		}
		return stale, true
	}

	cellFreeAt := func(busy map[[2]int]float64, pos [2]int, lead float64, extraOccupied map[[2]int]bool) bool {
		if extraOccupied[pos] {
			return false
		}
		if busyUntil, exists := busy[pos]; exists && !sd.v.replaceCells[pos] && actionFrame(busyUntil) >= actionFrame(lead) {
			return false
		}
		return true
	}

	pickCell := func(op string, loss CivilianLoss, lead float64, stale []int) ([2]int, bool) {
		busy := busyExcluding(stale)
		spots := st.Map.RangedSpots()
		if roles[op].IsMelee {
			spots = st.Map.MeleeSpots()
		}
		var cells [][2]int
		for _, pos := range spots {
			if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
				continue
			}
			if !cellFreeAt(busy, pos, lead, nil) {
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
	pickBackingMedicCell := func(medicOp string, targetCell [2]int, civCell [2]int, lead float64, stale []int) ([2]int, string, bool) {
		busy := busyExcluding(stale)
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
				if !e.coverSet[targetCell] || !cellFreeAt(busy, e.cand.Position, lead, extra) {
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
		return [2]int{}, "", false
	}

	var out []tacticalCandidate
	var interceptCandidates []tacticalCandidate
	var blockerMedicPairs []tacticalCandidate

	// If a projectile-intercepting operator is available (on field, dead & ready, or
	// on bench), generate timed intercept deployments/activations aligned to `start`
	// so enemy barrage projectiles entering their range are slowed and erased.
	paths := map[int][][][2]int{}
	for _, loss := range sd.v.CivilianLosses {
		y := loss.Cell[1]
		for _, ray := range sd.v.barragePaths {
			if ray.launch >= start && ray.launch <= loss.Time && len(ray.cells) > 0 && ray.cells[0][1] == y {
				paths[y] = append(paths[y], ray.cells)
			}
		}
	}
	rows := slices.Sorted(maps.Keys(paths))
	for _, u := range units {
		r := roles[u.order.Operator]
		if !r.ProjectileIntercept || r.ProjectileInterceptSkill <= 0 {
			continue
		}
		rel := solverSkillCells(CandidateRow{Operator: u.order.Operator, CharID: r.CharID, Skill: r.ProjectileInterceptSkill}, roster)
		if len(rel) == 0 || len(rows) == 0 {
			continue
		}
		rowHits := func(pos [2]int, dir string, y int) int {
			hits := 0
			for _, path := range paths[y] {
				hits += pathHits(rel, pos, dir, path)
			}
			return hits
		}
		coverage := func(pos [2]int, dir string) (int, int) {
			count, hits := 0, 0
			for _, y := range rows {
				if n := rowHits(pos, dir, y); n > 0 {
					count++
					hits += n
				}
			}
			return count, hits
		}
		charge := r.ProjectileInterceptChargeSec
		readyForSkill := func(at float64) bool { return actionFrame(at)+actionFrame(charge) <= actionFrame(start) }
		// Case 1: Already deployed and alive at `start` — schedule manual activation at `start`.
		// Note: an operator killed AFTER `start` (e.g. by the barrage itself) was still alive at `start`.
		if !u.isBench && len(unlanded[u.order.Operator]) == 0 {
			if deathT, dead := last[u.order.Operator]; !dead || deathT > start {
				ready := false
				for _, a := range history {
					if a.name == u.order.Operator && a.start <= start && a.end >= start {
						u.order = sd.plan.Deploys[a.index]
						ready = readyForSkill(a.start)
						break
					}
				}
				if !ready {
					continue
				}
				if n, _ := coverage(u.order.Position, u.order.Direction); n == 0 {
					continue
				}
				p := clonePlan(*sd.plan)
				for i := range p.Deploys {
					if p.Deploys[i].Operator == u.order.Operator {
						r.equipInterceptor(&p.Deploys[i])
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
				// When multiple civilian rows are threatened, an in-place interceptor
				// may only shield one side; pair it with a ready blocker on an uncovered row.
				if len(rows) >= 2 {
					lead := start - 1.0
					if lead < 12.0 {
						lead = 12.0
					}
					paired := 0
					for _, loss := range sd.v.CivilianLosses {
						if rowHits(u.order.Position, u.order.Direction, loss.Cell[1]) > 0 {
							continue
						}
						for _, bu := range units {
							if paired >= 4 {
								break
							}
							stale, ok := readyAt(bu, lead, loss.Time)
							if bu.order.Operator == u.order.Operator || !ok {
								continue
							}
							if bu.isBench && droppedOp != "" {
								continue
							}
							cell, ok := pickCell(bu.order.Operator, loss, lead, stale)
							if !ok {
								continue
							}
							at := lead
							ret := bu.order
							ret.Time = &at
							ret.Position = cell
							ret.Direction = "Left"
							p2 := clonePlan(p)
							if !pruneDeployIndices(&p2, stale) {
								continue
							}
							p2.Deploys = append(p2.Deploys, ret)
							interceptCandidates = append(interceptCandidates, tacticalCandidate{
								state: sd.state,
								plan:  p2,
								label: fmt.Sprintf("弹道拦截+另路掩护 %s+%s@%.1fs", u.order.Operator, bu.order.Operator, start),
							})
							paired++
						}
						if paired >= 4 {
							break
						}
					}
				}
				continue
			}
		}
		// Case 2: Bench or dead & ready — deploy ahead of `start` on a ranged tile covering
		// the threatened civilian row(s), with manual activation right at `start`.
		depT := max(0, start-charge-2)
		if !u.isBench {
			exit, ok := last[u.order.Operator]
			if !ok || len(unlanded[u.order.Operator]) != 0 || cd[u.order.Operator] <= 0 {
				continue
			}
			depT = max(depT, exit+cd[u.order.Operator])
		}
		if !readyForSkill(depT) {
			continue
		}
		type spotChoice struct {
			pos        [2]int
			dir        string
			rows, hits int
		}
		var drop []int
		if u.isBench {
			drop = unlanded[droppedOp]
		}
		busy := busyExcluding(drop)
		var spots []spotChoice
		for _, pos := range st.Map.RangedSpots() {
			if !cellFreeAt(busy, pos, depT, nil) {
				continue
			}
			for _, dir := range cardinalDirections {
				if count, hits := coverage(pos, dir); count > 0 {
					spots = append(spots, spotChoice{pos, dir, count, hits})
				}
			}
		}
		sort.SliceStable(spots, func(i, j int) bool {
			if spots[i].rows != spots[j].rows {
				return spots[i].rows > spots[j].rows
			}
			return spots[i].hits > spots[j].hits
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
			r.equipInterceptor(&ret)
			p := clonePlan(*sd.plan)
			if !pruneDeployIndices(&p, drop) {
				continue
			}
			for j := range p.Deploys {
				if p.Deploys[j].Operator == ret.Operator {
					r.equipInterceptor(&p.Deploys[j])
				}
			}
			p.Deploys = append(p.Deploys, ret)
			p.Skills = append(p.Skills, core.SkillOrder{
				Operator: u.order.Operator,
				Time:     start,
				Slot:     r.ProjectileInterceptSkill,
			})
			interceptCandidates = append(interceptCandidates, tacticalCandidate{
				state: sd.state,
				plan:  p,
				label: fmt.Sprintf("弹道拦截护卫 %s@%v:%s", u.order.Operator, sp.pos, sp.dir),
			})
		}
	}
	type singleChoice struct {
		row   int
		order core.DeployOrder
		lead  float64
		stale []int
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
			var staleOut []tacticalCandidate
			for _, u := range units {
				stale, ok := readyAt(u, lead, loss.Time)
				if !ok {
					continue
				}
				cell, ok := pickCell(u.order.Operator, loss, lead, stale)
				if !ok {
					continue
				}
				at := lead
				ret := u.order
				ret.Time = &at
				ret.Position = cell
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				if !pruneDeployIndices(&p, stale) {
					continue
				}
				p.Deploys = append(p.Deploys, ret)
				tc := tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", u.order.Operator, at)}
				if len(stale) > 0 {
					staleOut = append(staleOut, tc)
				} else {
					out = append(out, tc)
				}
				if addedForLead < 3 && len(byRow[rowIdx]) < 6 {
					byRow[rowIdx] = append(byRow[rowIdx], singleChoice{row: loss.Cell[1], order: ret, lead: lead, stale: stale})
					addedForLead++
				}

				// For a melee blocker on a threatened row, also try pairing it with a
				// ready backing medic so the blocker sustains through the full barrage.
				if roles[u.order.Operator].IsMelee && len(blockerMedicPairs) < 8 {
					for _, mu := range units {
						if mu.order.Operator == u.order.Operator || roles[mu.order.Operator].Profession != "MEDIC" {
							continue
						}
						mStale, mokReady := readyAt(mu, lead, loss.Time)
						if !mokReady {
							continue
						}
						mCell, mDir, mok := pickBackingMedicCell(mu.order.Operator, cell, loss.Cell, lead, slices.Concat(stale, mStale))
						if !mok {
							continue
						}
						mAt := lead + 0.3
						mRet := mu.order
						mRet.Time = &mAt
						mRet.Position = mCell
						mRet.Direction = mDir
						mp := clonePlan(*sd.plan)
						if !pruneDeployIndices(&mp, slices.Concat(stale, mStale)) {
							continue
						}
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
			out = append(out, staleOut...)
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
				if !pruneDeployIndices(&p, slices.Concat(a.stale, b.stale)) {
					continue
				}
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
	valid := out[:0]
	for _, tc := range out {
		tc.state = planState(tc.plan, append(slices.Clone(baseCands), tc.state...))
		if maxOps > 0 && len(tc.state) > maxOps {
			continue
		}
		tc.allowSameCell = true
		valid = append(valid, tc)
	}
	return valid
}

func stalePendingIndices(p core.PlayPlan, unlanded []int, lossTime, elapsed float64) ([]int, bool) {
	for _, i := range unlanded {
		d := p.Deploys[i]
		if d.Time == nil {
			return nil, false
		}
		f := actionFrame(*d.Time)
		if f <= actionFrame(lossTime) && (elapsed <= 0 || f <= actionFrame(elapsed)) {
			return nil, false
		}
	}
	return unlanded, true
}
