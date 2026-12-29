package main

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

type barrageWindow struct{ start, end float64 }

func completedBarrages(events []Event) []barrageWindow {
	type source struct {
		index int
		name  string
	}
	starts := map[source]float64{}
	var windows []barrageWindow
	for _, ev := range events {
		key := source{ev.enemyIndex, ev.Who}
		switch ev.Kind {
		case "main_reunion_bsnake_screen_start":
			starts[key] = ev.T
		case "main_reunion_bsnake_screen_end", "main_reunion_bsnake_final_death":
			if start, ok := starts[key]; ok {
				windows = append(windows, barrageWindow{start, ev.T})
				delete(starts, key)
			}
		}
	}
	return windows
}

type routeVisit struct {
	Cell [2]int
	At   float64
}

// Use only departures observed after the last planned deployment. Reject
// outstanding orders: a later deployment can invalidate the cooldown window.
func routeReturns(sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, cooldown map[string]float64, limit int) []tacticalCandidate {
	return routeReturnsWithMedic(nil, sd, roles, nil, idx, cooldown, limit)
}

func routeReturnsWithMedic(st *Stage, sd scoredState, roles map[string]opRoleInfo, allyPool *allyCoveragePool, idx *leakRouteIndex, cooldown map[string]float64, limit int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || limit <= 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	pending := map[string]int{}
	left := map[string]float64{}

	var meleeSet map[[2]int]bool
	if st != nil {
		spots := st.Map.MeleeSpots()
		meleeSet = make(map[[2]int]bool, len(spots))
		for _, pos := range spots {
			meleeSet[pos] = true
		}
	}
	for _, d := range sd.plan.Deploys {
		occupied[d.Position] = true

		pending[d.Operator]++
	}
	barrageWindows := completedBarrages(sd.v.Events)
	for _, ev := range sd.v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			pending[name]--
			delete(left, name)
		case "death", "retreat":
			left[name] = ev.T
		}
	}
	inBarrage := func(t float64) bool {
		for _, w := range barrageWindows {
			if t >= w.start-1.0 && t <= w.end {
				return true
			}
		}
		return false
	}
	// Track when each previously used tile became free (+Inf if still occupied or pending).
	cellFreeAt := lastCellExits(*sd.plan, sd.v)
	allowVacated := st != nil
	type option struct {
		d             core.DeployOrder
		extra         *core.DeployOrder
		score         int
		visitIdx      int
		allowSameCell bool
	}
	// Collect ready dead/retreated medics for pairing with melee blockers.
	type deadMedic struct {
		ord   core.DeployOrder
		ready float64
	}
	var deadMedics []deadMedic
	if allyPool != nil {
		seenMed := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			if seenMed[name] || roles[name].Profession != "MEDIC" || pending[name] != 0 || cooldown[name] <= 0 {
				continue
			}
			exit, ok := left[name]
			if !ok {
				continue
			}
			seenMed[name] = true
			deadMedics = append(deadMedics, deadMedic{ord: d, ready: exit + cooldown[name] + 0.5})
		}
		sort.SliceStable(deadMedics, func(i, j int) bool {
			if deadMedics[i].ready != deadMedics[j].ready {
				return deadMedics[i].ready < deadMedics[j].ready
			}
			return deadMedics[i].ord.Operator < deadMedics[j].ord.Operator
		})
	}
	var groups [][]option
	for _, leak := range sd.v.LeakPaths {
		if leak.IsFlying {
			continue
		}
		var opts, fire []option
		seen := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			exit, ok := left[name]
			r := roles[name]
			if !ok || pending[name] != 0 || cooldown[name] <= 0 || seen[name] {
				continue
			}
			seen[name] = true
			if !r.IsMelee {
				if leak.Hidden {
					continue
				}
				for _, e := range idx.entries {
					c := e.cand
					if c.Operator != name || c.Skill != d.Skill {
						continue
					}
					reused := false
					minReady := exit + cooldown[name]
					if occupied[c.Position] {
						if !allowVacated {
							continue
						}
						freeAt, hasFree := cellFreeAt[c.Position]
						if !hasFree || math.IsInf(freeAt, 1) {
							continue
						}
						if freeAt+0.5 > minReady {
							minReady = freeAt + 0.5
						}
						reused = true
					}
					hits := 0
					at := 0.0
					for _, u := range leak.Visits {
						if u.At < leak.RevealAt || u.At < minReady || !e.coverSet[u.Cell] {
							continue
						}
						if hits == 0 {
							at = max(minReady, u.At-3)
						}
						hits++
					}
					if hits == 0 || at >= leak.Time {
						continue
					}
					ret := d
					ret.Position = c.Position
					ret.Direction = c.Direction
					ret.Time = &at
					fire = append(fire, option{d: ret, score: hits, allowSameCell: reused})
				}
				continue
			}
			if r.IsFlagBearer || r.NoGroundBlockOnSkill {
				continue
			}
			for j, v := range leak.Visits {
				at := v.At - 0.5
				reused := false
				segEnd := leak.Time
				if j+1 < len(leak.Visits) {
					segEnd = leak.Visits[j+1].At
				}
				readyAt := exit + cooldown[name]
				if occupied[v.Cell] {
					if !allowVacated {
						continue
					}
					freeAt, hasFree := cellFreeAt[v.Cell]
					if !hasFree || math.IsInf(freeAt, 1) {
						continue
					}
					earliest := max(at, float64(actionFrame(freeAt)+1)/gameLogicFPS, readyAt)
					if earliest >= segEnd-0.5 || earliest >= leak.Time-0.5 {
						continue
					}
					at = earliest
					reused = true
				} else if allowVacated && at < readyAt && readyAt <= segEnd-2.0 && readyAt < leak.Time-0.5 {
					// Enemy lingered on an unoccupied tile (e.g. blocked by a summon or waiting)
					// until the operator finished cooldown; deploy right as they become ready.
					at = readyAt
				}
				if at < exit+cooldown[name] || v.At < leak.RevealAt || inBarrage(at) {
					continue
				}
				best := -1
				var dir string
				for _, e := range idx.entries {
					if e.cand.Operator != name || e.cand.Position != v.Cell || e.cand.Skill != d.Skill {
						continue
					}
					score := 0
					for k, u := range leak.Visits {
						if e.coverSet[u.Cell] {
							score++
							if k == j-1 {
								score += 3
							}
						}
					}
					if score > best {
						best, dir = score, e.cand.Direction
					}
				}
				if best < 0 {
					if meleeSet != nil && meleeSet[v.Cell] {
						best = 1
						if r.Block >= 2 {
							best += 2
						}
						dir = "Left"
						if j > 0 {
							dx := leak.Visits[j-1].Cell[0] - v.Cell[0]
							dy := leak.Visits[j-1].Cell[1] - v.Cell[1]
							if dx > 0 {
								dir = "Right"
							} else if dx < 0 {
								dir = "Left"
							} else if dy > 0 {
								dir = "Down"
							} else if dy < 0 {
								dir = "Up"
							}
						}
					} else {
						continue
					}
				}
				if fastRedeploy(cooldown[name]) {
					best += 10
				}
				ret := d
				ret.Position = v.Cell
				ret.Direction = dir
				ret.Time = &at
				opts = append(opts, option{d: ret, score: best, visitIdx: j, allowSameCell: reused})
			}
		}
		sort.SliceStable(opts, func(i, j int) bool { return opts[i].score > opts[j].score })
		// Diversify melee options by operator (round-robin) so one fast-redeploy
		// operator cannot monopolize all slots ahead of heavy blockers/DPS.
		if len(opts) > 1 {
			byOp := map[string][]option{}
			var opOrder []string
			for _, o := range opts {
				if _, ok := byOp[o.d.Operator]; !ok {
					opOrder = append(opOrder, o.d.Operator)
				}
				byOp[o.d.Operator] = append(byOp[o.d.Operator], o)
			}
			diversified := make([]option, 0, len(opts))
			for idxOp := 0; len(diversified) < len(opts); idxOp++ {
				progressed := false
				for _, op := range opOrder {
					if idxOp < len(byOp[op]) {
						diversified = append(diversified, byOp[op][idxOp])
						progressed = true
					}
				}
				if !progressed {
					break
				}
			}
			opts = diversified
		}
		sort.SliceStable(fire, func(i, j int) bool { return fire[i].score > fire[j].score })
		var paired []option
		if len(deadMedics) > 0 && len(opts) > 0 {
			for bi := 0; bi < len(opts) && bi < 4 && len(paired) < 8; bi++ {
				bo := opts[bi]
				if allyPool.rejectHealing[bo.d.Operator] || liveHealingCover(sd, allyPool, bo.d.Operator, *bo.d.Time)[bo.d.Position] {
					continue
				}
				medsForBlocker := 0
				for _, dm := range deadMedics {
					if medsForBlocker >= 2 || len(paired) >= 8 {
						break
					}
					if dm.ready >= leak.Time-2.0 {
						continue
					}
					var bestEntry *allyCoverageEntry
					bestReused := false
					bestFreeAt := 0.0
					for ei := range allyPool.entries {
						e := &allyPool.entries[ei]
						if !e.isMedic || e.cand.Operator != dm.ord.Operator || e.cand.Skill != dm.ord.Skill {
							continue
						}
						if e.cand.Position == bo.d.Position || !e.coverSet[bo.d.Position] {
							continue
						}
						reusedMed := false
						freeAt := 0.0
						if occupied[e.cand.Position] {
							if !allowVacated {
								continue
							}
							fa, ok := cellFreeAt[e.cand.Position]
							if !ok || math.IsInf(fa, 1) || fa+0.5 >= leak.Time-1.5 {
								continue
							}
							reusedMed = true
							freeAt = fa
						}
						if bestEntry == nil || e.allyTiles > bestEntry.allyTiles {
							bestEntry = e
							bestReused = reusedMed
							bestFreeAt = freeAt
						}
					}
					if bestEntry == nil {
						continue
					}
					mt := dm.ready
					if bestReused && bestFreeAt+0.5 > mt {
						mt = bestFreeAt + 0.5
					}
					if bo.d.Time != nil && *bo.d.Time > mt {
						mt = *bo.d.Time
					}
					if mt >= leak.Time-1.5 {
						continue
					}
					medOrd := dm.ord
					medOrd.Position = bestEntry.cand.Position
					medOrd.Direction = bestEntry.cand.Direction
					medOrd.Time = &mt
					paired = append(paired, option{d: bo.d, extra: &medOrd, score: bo.score + 5, allowSameCell: bo.allowSameCell || bestReused})
					medsForBlocker++
				}
			}
		}
		if len(paired) > 0 {
			groups = append(groups, paired)
		}
		if len(opts) > 0 {
			groups = append(groups, opts)
		}
		if len(fire) > 0 {
			groups = append(groups, fire)
		}
	}
	var out []tacticalCandidate
	for i := 0; len(out) < limit; i++ {
		added := false
		for _, g := range groups {
			if i >= len(g) {
				continue
			}
			added = true
			d := g[i].d
			p := clonePlan(*sd.plan)
			p.Deploys = append(p.Deploys, d)
			if g[i].extra != nil {
				p.Deploys = append(p.Deploys, *g[i].extra)
				p.Title = fmt.Sprintf("过格配奶拦截 %s+%s@%.2fs %v", d.Operator, g[i].extra.Operator, *d.Time, d.Position)
			} else {
				p.Title = fmt.Sprintf("过格拦截 %s@%.2fs %v", d.Operator, *d.Time, d.Position)
			}
			out = append(out, tacticalCandidate{label: p.Title, plan: p, state: sd.state, allowSameCell: g[i].allowSameCell})
			if len(out) == limit {
				break
			}
		}
		if !added {
			break
		}
	}
	return out
}

// A surviving escort can keep a cleared map active. Try withdrawing its
// blockers, then all deployed operators if another block lies downstream.
func releaseEscorts(sd scoredState) []tacticalCandidate {
	v := sd.v
	if sd.plan == nil || v == nil || !v.TimedOut || len(v.escortBlockers) == 0 || v.clearableRemnants() != 0 || v.SpawnsPlaced != v.SpawnsTotal {
		return nil
	}
	live := map[string]float64{}
	for _, ev := range v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			live[name] = ev.T
		case "retreat", "death":
			delete(live, name)
		}
	}
	var out []tacticalCandidate
	for _, all := range []bool{false, true} {
		p := clonePlan(*sd.plan)
		added := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			t, ok := live[name]
			if !ok || added[name] || (!all && !slices.Contains(v.escortBlockers, name)) {
				continue
			}
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: name, Time: max(v.lastHostile, t) + 1})
			added[name] = true
		}
		if len(added) > 0 {
			p.Title = "清场后撤退放行"
			out = append(out, tacticalCandidate{state: sd.state, plan: p, label: p.Title})
		}
		if len(added) == len(live) {
			break
		}
	}
	return out
}

// A late collapse may leave the best partial squad without a DP generator.
// Try adding a bench vanguard before the opener, preserving timed actions.
func frontVanguards(st *Stage, sd scoredState, base []CandidateRow, roles map[string]opRoleInfo, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if st == nil || len(sd.state) >= maxOps || len(sd.state) == 0 || sd.v == nil || sd.v.Life > 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		if roles[c.Operator].IsVanguard {
			return nil
		}
		occupied[c.Position] = true
	}
	var out []tacticalCandidate
	count := map[string]int{}
	for _, c := range base {
		if !roles[c.Operator].IsVanguard || occupied[c.Position] || count[c.Operator] >= 2 {
			continue
		}
		count[c.Operator]++
		next := append([]CandidateRow{c}, sd.state...)
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: p, label: "补入先锋 " + c.Operator})
	}
	return out
}

// Truncate only repeat deployments that fall after the terminal frame.
// Removing an initial deployment could change squad passives or minOps.
func withoutLateReturns(p core.PlayPlan, v *Verdict) (core.PlayPlan, bool) {
	if v == nil || v.Deployed >= len(p.Deploys) {
		return p, false
	}
	seen := map[string]bool{}
	var drop []int
	for i, d := range p.Deploys {
		if seen[d.Operator] && d.Time != nil && actionFrame(*d.Time) > actionFrame(v.Elapsed) {
			drop = append(drop, i)
		}
		seen[d.Operator] = true
	}
	out := p
	if len(drop) == 0 || len(p.Deploys)-len(drop) != v.Deployed || !pruneDeployIndices(&out, drop) {
		return p, false
	}
	out.Title = fmt.Sprintf("%d 人（按实战结束时间截取）", len(seen))
	return out, true
}

// Try an on-deploy attacker in a measured gap between deployments. A
// scheduled return occupying the intercept tile can be exchanged, but
// initial deployments and later orders stay intact for full simulation.
func gapDrops(sd scoredState, idx *leakRouteIndex, cd map[string]float64, roles map[string]opRoleInfo, limit int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || limit <= 0 {
		return nil
	}
	p := sd.plan
	used := map[[2]int]int{}
	first := map[string]int{}
	for i, d := range p.Deploys {
		used[d.Position] = i
		if _, ok := first[d.Operator]; !ok {
			first[d.Operator] = i
		}
	}
	var out []tacticalCandidate
	for i, d := range p.Deploys {
		name := d.Operator
		r := roles[name]
		if first[name] != i || !r.IsMelee || r.NoGroundBlockOnSkill || !fastRedeploy(cd[name]) {
			continue
		}
		type gap struct{ from, until float64 }
		var windows []gap
		count := 0
		last := -1.0
		for _, ev := range sd.v.Events {
			if eventOperatorName(ev.Who) != name {
				continue
			}
			switch ev.Kind {
			case "deploy":
				count++
				if last >= 0 {
					windows = append(windows, gap{last + cd[name], ev.T - cd[name]})
				}
				last = -1
			case "death", "retreat":
				last = ev.T
			}
		}
		for _, a := range p.Deploys {
			if a.Operator == name {
				count--
			}
		}
		if count != 0 {
			continue
		}
		if last >= 0 {
			windows = append(windows, gap{last + cd[name], sd.v.Elapsed})
		}
		for _, leak := range sd.v.LeakPaths {
			if leak.IsFlying {
				continue
			}
			for j := len(leak.Visits) - 1; j >= 0; j-- {
				u := leak.Visits[j]
				old, occupied := used[u.Cell]
				if occupied {
					prev := p.Deploys[old]
					if prev.Time == nil || old == first[prev.Operator] || prev.Operator == name || *prev.Time > leak.Time {
						continue
					}
				}
				dir := ""
				for _, e := range idx.entries {
					if e.cand.Operator == name && e.cand.Position == u.Cell && e.cand.Skill == d.Skill {
						if dir == "" {
							dir = e.cand.Direction
						}
						if j > 0 && e.coverSet[leak.Visits[j-1].Cell] {
							dir = e.cand.Direction
							break
						}
					}
				}
				if dir == "" {
					continue
				}
				end := leak.Time
				if j+1 < len(leak.Visits) {
					end = leak.Visits[j+1].At
				}
				for _, at := range []float64{u.At - 0.5, u.At + 0.5, end - 1} {
					if at >= end || at < leak.RevealAt {
						continue
					}
					for _, w := range windows {
						if at < w.from || at >= w.until {
							continue
						}
						next := clonePlan(*p)
						ret := d
						ret.Position = u.Cell
						ret.Direction = dir
						when := at
						ret.Time = &when
						if occupied {
							next.Deploys[old] = ret
						} else {
							next.Deploys = append(next.Deploys, ret)
						}
						next.Title = fmt.Sprintf("窗口空降 %s@%.2fs %v", name, at, u.Cell)
						out = append(out, tacticalCandidate{state: sd.state, plan: next, label: next.Title})
						if len(out) >= limit {
							return out
						}
					}
				}
			}
		}
	}
	return out
}

// Reserve damage for 1–2 medium/long leaks without delaying the opener. Rank
// tiles by actual time in range, testing early/late timed drops plus a queued
// tail drop (Time=nil) so DP-tight stages still land the extra carry cleanly.
func reserveFire(sd scoredState, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || roster == nil || len(sd.state) >= maxOps || len(sd.v.LeakPaths) == 0 || len(sd.v.LeakPaths) > 2 {
		return nil
	}
	used := map[string]bool{}
	occupied := map[[2]int]bool{}
	for _, d := range sd.plan.Deploys {
		used[d.Operator] = true
		occupied[d.Position] = true
	}
	byName := map[string]core.RosterEntry{}
	for _, e := range roster.Entries {
		byName[e.Name] = e
	}
	// An appended automatic order cannot jump an observed queue predecessor.
	var lastAuto float64
	for _, a := range deploymentHistory(*sd.plan, sd.v) {
		if a.landed && sd.plan.Deploys[a.index].Time == nil {
			lastAuto = max(lastAuto, a.start)
		}
	}
	var out []tacticalCandidate
	seenTail := map[string]bool{}
	for _, leak := range sd.v.LeakPaths {
		if leak.Hidden || len(leak.Visits) < 2 || leak.Time-leak.Visits[0].At < 15 {
			continue
		}
		// The full path dominates every suffix for nonnegative dwell scores.
		type choice struct {
			row       CandidateRow
			at, score float64
		}
		best := map[string]choice{}
		var order []string
		for _, e := range idx.entries {
			c := e.cand
			if used[c.Operator] || occupied[c.Position] || e.isVanguard {
				continue
			}
			score, at := 0.0, 0.0
			for j, u := range leak.Visits {
				if !e.coverSet[u.Cell] && !(e.isMelee && u.Cell == c.Position) {
					continue
				}
				end := leak.Time
				if j+1 < len(leak.Visits) {
					end = leak.Visits[j+1].At
				}
				t := max(u.At, leak.RevealAt)
				if t >= end {
					continue
				}
				if score == 0 {
					at = max(0, t-5)
				}
				score += end - t
			}
			if score <= best[c.Operator].score {
				continue
			}
			if _, ok := best[c.Operator]; !ok {
				order = append(order, c.Operator)
			}
			best[c.Operator] = choice{c, at, score}
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := order[i], order[j]
			if best[a].score != best[b].score {
				return best[a].score > best[b].score
			}
			return a < b
		})
		// Emit timed drops first so a short quota can reach more operators.
		for _, name := range order {
			b := best[name]
			next := clonePlan(*sd.plan)
			next.Deploys = append(next.Deploys, deployOrderFromCand(b.row, byName, &b.at))
			next.Title = fmt.Sprintf("后备输出 %s@%.2fs %v", name, b.at, b.row.Position)
			out = append(out, tacticalCandidate{state: append(slices.Clone(sd.state), b.row), plan: next, label: next.Title})
		}
		if actionFrame(lastAuto) > actionFrame(leak.Time) {
			continue
		}
		for _, name := range order {
			b := best[name]
			tailKey := fmt.Sprintf("%s@%v:%s", name, b.row.Position, b.row.Direction)
			if !seenTail[tailKey] {
				seenTail[tailKey] = true
				next := clonePlan(*sd.plan)
				next.Deploys = append(next.Deploys, deployOrderFromCand(b.row, byName, nil))
				next.Title = fmt.Sprintf("后备输出(队尾) %s %v", name, b.row.Position)
				out = append(out, tacticalCandidate{state: append(slices.Clone(sd.state), b.row), plan: next, label: next.Title})
			}
		}
	}
	return out
}

// Keep the best drop for the requested support within the batch. If none
// is available, prefer the most expensive carry, breaking ties by value.
func prioritizeReserve(plans []tacticalCandidate, quota int, support string, roles map[string]opRoleInfo) {
	if quota <= 0 || len(plans) <= quota {
		return
	}
	best := 0
	for i, c := range plans {
		row := c.state[len(c.state)-1]
		if row.Operator == support {
			best = i
			break
		}
		prev := plans[best].state
		other := prev[len(prev)-1]
		cost, prevCost := roles[row.Operator].DeployCost, roles[other.Operator].DeployCost
		if cost > prevCost || cost == prevCost && row.Value > other.Value {
			best = i
		}
	}
	if best >= quota {
		c := plans[best]
		copy(plans[quota:best+1], plans[quota-1:best])
		plans[quota-1] = c
	}
}
