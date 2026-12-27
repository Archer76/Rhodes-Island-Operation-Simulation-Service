package main

import (
	"fmt"
	"slices"
	"sort"

	"rios-sim/core"
)

type routeVisit struct {
	Cell [2]int
	At   float64
}

// Use only departures observed after the last planned deployment. Reject
// outstanding orders: a later deployment can invalidate the cooldown window.
func routeReturns(sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, cooldown map[string]float64, limit int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || limit <= 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	pending := map[string]int{}
	left := map[string]float64{}
	for _, d := range sd.plan.Deploys {
		occupied[d.Position] = true
		pending[d.Operator]++
	}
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
	type option struct {
		d     core.DeployOrder
		score int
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
					if c.Operator != name || occupied[c.Position] || c.Skill != d.Skill {
						continue
					}
					hits := 0
					at := 0.0
					for _, u := range leak.Visits {
						if u.At < leak.RevealAt || u.At < exit+cooldown[name] || !e.coverSet[u.Cell] {
							continue
						}
						if hits == 0 {
							at = max(exit+cooldown[name]+0.1, u.At-3)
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
					fire = append(fire, option{ret, hits})
				}
				continue
			}
			if r.IsFlagBearer || r.NoGroundBlockOnSkill {
				continue
			}
			for j, v := range leak.Visits {
				at := v.At - 0.5
				if occupied[v.Cell] || at < exit+cooldown[name] || v.At < leak.RevealAt {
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
					continue
				}
				if fastRedeploy(cooldown[name]) {
					best += 10
				}
				ret := d
				ret.Position = v.Cell
				ret.Direction = dir
				ret.Time = &at
				opts = append(opts, option{ret, best})
			}
		}
		sort.SliceStable(opts, func(i, j int) bool { return opts[i].score > opts[j].score })
		sort.SliceStable(fire, func(i, j int) bool { return fire[i].score > fire[j].score })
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
			p.Title = fmt.Sprintf("过格拦截 %s@%.2fs %v", d.Operator, *d.Time, d.Position)
			out = append(out, tacticalCandidate{label: p.Title, plan: p, state: sd.state})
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
	out := clonePlan(p)
	seen := map[string]bool{}
	out.Deploys = out.Deploys[:0]
	for _, d := range p.Deploys {
		if seen[d.Operator] && d.Time != nil && *d.Time > v.Elapsed {
			continue
		}
		seen[d.Operator] = true
		out.Deploys = append(out.Deploys, d)
	}
	if len(out.Deploys) == len(p.Deploys) || len(out.Deploys) != v.Deployed {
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

// Reserve damage for a long single leak without delaying the opener. Rank
// tiles by actual time in range, testing both an early and a late arrival.
func reserveFire(sd scoredState, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || roster == nil || len(sd.state) >= maxOps || len(sd.v.LeakPaths) != 1 {
		return nil
	}
	leak := sd.v.LeakPaths[0]
	if leak.Hidden || len(leak.Visits) < 2 || leak.Time-leak.Visits[0].At < 30 {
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
	var out []tacticalCandidate
	for _, start := range []float64{leak.Visits[0].At, (leak.Time + leak.Visits[0].At) / 2} {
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
				t := max(u.At, start, leak.RevealAt)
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
		for _, name := range order {
			b := best[name]
			for _, lead := range []float64{0, 10} {
				at := max(0, b.at-lead)
				next := clonePlan(*sd.plan)
				next.Deploys = append(next.Deploys, deployOrderFromCand(b.row, byName, &at))
				next.Title = fmt.Sprintf("后备输出 %s@%.2fs %v", name, at, b.row.Position)
				out = append(out, tacticalCandidate{state: append(append([]CandidateRow(nil), sd.state...), b.row), plan: next, label: next.Title})
			}
		}
	}
	return out
}
