package main

import (
	"maps"
	"math"
	"rios-sim/core"
	"slices"
	"sort"
	"sync"
)

// Look for simultaneous flights with distinct approaches to a shared goal.
// The attack must reach both approaches, not just the common final cell.
func splitFlightApproaches(idx *leakRouteIndex) [][2]int {
	if idx == nil {
		return nil
	}
	var best [][2]int
	deadline := 60.0
	for _, id := range slices.Sorted(maps.Keys(idx.byID)) {
		routes := idx.byID[id]
		for i, a := range routes {
			if !a.isFlying || a.approach == a.goal || a.arriveTime >= deadline || a.arriveTime <= 0 {
				continue
			}
			for _, b := range routes[i+1:] {
				if !b.isFlying || b.approach == b.goal || b.arriveTime <= 0 || a.spawnTime != b.spawnTime || a.goal != b.goal || a.approach == b.approach || b.arriveTime > 60 {
					continue
				}
				best = [][2]int{a.approach, b.approach, a.goal}
				deadline = a.arriveTime
			}
		}
	}
	return best
}

// A flag bearer alone cannot hold the lane. Pair its observed first ground
// breach with a blocker facing along a bend and a cross-lane interceptor.
// Evaluate all three together before pruning on partial-plan survival.
func flightOpeners(pool []scoredState, idx *leakRouteIndex, roles map[string]opRoleInfo) [][]CandidateRow {
	cells := splitFlightApproaches(idx)
	if len(cells) == 0 {
		return nil
	}
	var aa []CandidateRow
	for _, e := range idx.entries {
		c := e.cand
		if !e.air.basic || !slices.Contains(c.baseCells, cells[0]) || !slices.Contains(c.baseCells, cells[1]) || !slices.Contains(c.baseCells, cells[2]) {
			continue
		}
		aa = append(aa, c)
	}
	// Prefer focused coverage to limit competing targets.
	sort.SliceStable(aa, func(i, j int) bool { return len(aa[i].baseCells) < len(aa[j].baseCells) })

	var out [][]CandidateRow
	seen := map[string]bool{}
	for _, s := range pool {
		if len(s.state) != 1 || s.v == nil || s.v.Deployed != 1 || len(s.v.LeakPaths) == 0 {
			continue
		}
		vg := s.state[0]
		r := roles[vg.Operator]
		leak := s.v.LeakPaths[0]
		if !r.IsFlagBearer || float64(r.DeployCost) > idx.initialCost || leak.IsFlying || !slices.Contains(leak.Cells, vg.Position) {
			continue
		}
		for i := 1; i+1 < len(leak.Cells); i++ {
			pos, prev, next := leak.Cells[i], leak.Cells[i-1], leak.Cells[i+1]
			if pos == vg.Position || prev[0] == next[0] || prev[1] == next[1] {
				continue
			}
			for _, e := range idx.entries {
				c := e.cand
				role := roles[c.Operator]
				if c.Operator == vg.Operator || !e.isMelee || role.NoGroundBlockOnSkill || role.Block <= 0 || !role.Burst || c.Position != pos || facingVector(c.Direction) != [2]int{next[0] - pos[0], next[1] - pos[1]} {
					continue
				}
				for _, a := range aa {
					if a.Operator == c.Operator || a.Operator == vg.Operator || a.Position == pos || a.Position == vg.Position {
						continue
					}
					row := []CandidateRow{vg, c, a}
					k := exactOrderSig(row)
					if seen[k] {
						continue
					}
					seen[k] = true
					out = append(out, row)
					if len(out) == 64 {
						return out
					}
				}
			}
		}
	}
	return out
}

// Retain distinct operator orders by time to first breach. Different
// skills or directions alone must not consume all slots for one order.
func flightBeam(pool []scoredState, beam int) []scoredState {
	until := func(s scoredState) float64 {
		if s.v.Leaks == 0 {
			return s.v.Elapsed
		}
		t, _ := firstLeakInfo(s.v)
		return t
	}
	rest := slices.Clone(pool)
	sort.SliceStable(rest, func(i, j int) bool { return until(rest[i]) > until(rest[j]) })
	var out []scoredState
	seen := map[string]bool{}
	for _, s := range rest {
		k := ""
		for _, c := range s.state {
			k += c.Operator + "\x00"
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
		if len(out) == beam {
			break
		}
	}
	return out
}

// After a successful opening, change only timed returns. A turn may clear
// the first leak, revealing a cluster at a different exit. Bring late
// returns forward there, withdrawing early enough to pay the cooldown.
func returnRepairs(p *core.PlayPlan, v *Verdict, idx *leakRouteIndex, cd map[string]float64, turn bool) []core.PlayPlan {
	if len(v.LeakPaths) == 0 || !allDropsExecuted(p, v) || len(v.CivilianLosses) > 0 {
		return nil
	}
	l := v.LeakPaths[0]
	if len(l.Cells) == 0 {
		return nil
	}
	goal := l.Cells[len(l.Cells)-1]
	var plans []core.PlayPlan
	for i := len(p.Deploys) - 1; i >= 0; i-- {
		d := p.Deploys[i]
		if d.Time == nil || *d.Time >= l.Time {
			continue
		}
		if turn {
			for _, dir := range SearchDirections {
				if dir != d.Direction {
					x := clonePlan(*p)
					x.Deploys[i].Direction = dir
					plans = append(plans, x)
				}
			}
			continue
		}
		if l.Time-*d.Time > 10 || cd[d.Operator] <= 0 {
			continue
		}
		var prev *deploymentStint
		for _, a := range deploymentHistory(*p, v) {
			if a.name == d.Operator && a.landed && a.start < *d.Time && a.index != i {
				prev = &a
			}
		}
		if prev == nil {
			continue
		}
		for _, e := range idx.entries {
			c := e.cand
			if c.Operator != d.Operator || c.Skill != d.Skill || e.isMelee || math.Abs(float64(c.Position[0]-goal[0]))+math.Abs(float64(c.Position[1]-goal[1])) > 4 {
				continue
			}
			for _, lead := range []float64{10, 18} {
				at := math.Floor(l.Time - lead)
				rt := at - cd[d.Operator] - 0.5
				if rt <= prev.start {
					continue
				}
				x := clonePlan(*p)
				x.Deploys[i].Time = &at
				x.Deploys[i].Position = c.Position
				x.Deploys[i].Direction = c.Direction
				if rt < prev.end {
					if slices.ContainsFunc(p.Retreats, func(r core.RetreatOrder) bool { return r.Operator == d.Operator }) {
						continue
					}
					x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: d.Operator, Time: rt})
				}
				plans = append(plans, x)
			}
		}
	}
	return plans
}

func repairFlightReturns(p *core.PlayPlan, v *Verdict, idx *leakRouteIndex, view SearchView, stats *SolveStats, eval func(core.PlayPlan) postEvaluation) (*core.PlayPlan, *Verdict) {
	seen := map[string]bool{}
	for round := 0; round < 3 && v.Leaks > 0 && !v.Won; round++ {
		plans := returnRepairs(p, v, idx, v.cooldowns(view.RespawnByOp), round == 0)
		p, v = bestPostPlan(p, v, plans, seen, stats, eval)
	}
	return p, v
}

func repairLinkedReturns(p *core.PlayPlan, v *Verdict, idx *leakRouteIndex, view SearchView, stats *SolveStats, eval func(core.PlayPlan) postEvaluation) (*core.PlayPlan, *Verdict) {
	seen := map[string]bool{}
	// Once the defense holds, rerun boss proposals and trajectory-aware
	// linked-boss returns against the new window trace. Reject any candidate
	// that would undo the repaired defense.
	skills := windowSkills(view.Stage, view.Roster, view.BaseCands)
	for round := 0; round < 16 && !v.Won && v.Leaks == 0 && rankOf(v).linkedSafe > 0; round++ {
		view.Seed = scoredState{plan: p, v: v, state: planState(*p, view.BaseCands), key: rankOf(v)}
		view.Budget = 64
		cds := v.cooldowns(view.RespawnByOp)
		plans := linkedReturns(p, v, idx, view, cds, skills)
		plans = append(plans, primaryReturns(p, v, idx, cds)...)
		for _, binding := range ResolveBossStrategies(buildEncounterFromVerdict(v)) {
			view.Targets = binding.Targets
			binding.Strategy.Propose(view, func(m Move) bool {
				plans = append(plans, m.Candidate.plan)
				return len(plans) < view.Budget+96
			})
		}
		prev := p
		p, v = bestPostPlan(p, v, plans, seen, stats, eval)
		if p == prev {
			break
		}
	}
	return p, v
}

func bestPostPlan(p *core.PlayPlan, v *Verdict, options []core.PlayPlan, seen map[string]bool, stats *SolveStats, eval func(core.PlayPlan) postEvaluation) (*core.PlayPlan, *Verdict) {
	var plans []core.PlayPlan
	for _, x := range options {
		sig := planCacheSignature(x)
		if seen[sig] || x.Validate() != nil {
			continue
		}
		seen[sig] = true
		plans = append(plans, x)
		if len(plans) >= 96 {
			break
		}
	}
	results := make([]postEvaluation, len(plans))
	var wg sync.WaitGroup
	for j := 0; j < min(8, len(plans)); j++ {
		wg.Go(func() {
			for i := j; i < len(plans); i += 8 {
				results[i] = eval(plans[i])
			}
		})
	}
	wg.Wait()
	best := rankOf(v)
	for i, r := range results {
		got := r.record(stats)
		if got == nil || (v.Leaks == 0 && got.Leaks != 0) || !allDropsExecuted(&plans[i], got) || len(got.CivilianLosses) > 0 {
			continue
		}
		if k := rankOf(got); k.better(best) || (best.linkedSafe > 0 && k.linkedSafe > 0 && got.bossSearchProgress() > v.bossSearchProgress()) {
			plans[i].Title = "分路防守与窗口再部署"
			p, v, best = &plans[i], got, k
		}
	}
	return p, v
}

// Reuse the exact skill that survived the defense. The matcher's best
// offensive slot can differ from the one actually equipped, particularly
// for medics whose basic attacks do not target enemies.
func primaryReturns(p *core.PlayPlan, v *Verdict, idx *leakRouteIndex, cd map[string]float64) []core.PlayPlan {
	history := deploymentHistory(*p, v)
	latest := map[string]int{}
	for _, a := range history {
		if a.landed {
			latest[a.name] = a.index
		}
	}
	var out []core.PlayPlan
	for _, w := range v.VulnerabilityWindows {
		target := v.bossTargets[w.EnemyIndex]
		if target == nil || !target.onHitCounter || !validBossWindow(w, v.Elapsed) {
			continue
		}
		for _, a := range history {
			if !a.landed || a.index != latest[a.name] || cd[a.name] <= 0 {
				continue
			}
			ready := a.end + cd[a.name] + 0.5
			if ready >= *w.Close-8 {
				continue
			}
			d := p.Deploys[a.index]
			for _, e := range idx.entries {
				c := e.cand
				if c.Operator != a.name || c.Skill != d.Skill || !e.coverSet[w.Cell] {
					continue
				}
				for _, lead := range []float64{0, 8} {
					at := math.Ceil(max(w.Open-lead, ready))
					x := clonePlan(*p)
					d.Position, d.Direction, d.Time = c.Position, c.Direction, &at
					x.Deploys = append(x.Deploys, d)
					out = append(out, x)
				}
				break
			}
		}
	}
	return out
}

// Give the threat-weighted squad the full first pass when a DP rush
// must sustain both simultaneous split-flight air defense and repeated boss windows.
func preferFlightMatch(m SquadMatchResult) bool {
	return m.OpenerPolicy == OpenerDoubleVanguard && m.Profile.FlyingCount > 0 && slices.ContainsFunc(m.Profile.BossProfiles, func(b BossTargetProfile) bool { return b.HasLinkedRebirth })
}

func stageHasSplitFlights(st *Stage, inputs *buildInputs, speedScale float64) bool {
	if st == nil {
		return false
	}
	var (
		lib *EnemyLibrary
		err error
	)
	if inputs != nil {
		lib, err = inputs.enemies()
	} else {
		lib, err = LoadEnemyLibrary()
	}
	if err != nil || lib == nil {
		return false
	}
	arrivals, _, err := EnemyArrivals(st, lib, speedScale, nil)
	if err != nil {
		return false
	}
	routeFlying := make(map[int]bool, len(st.Routes))
	for _, rt := range st.Routes {
		if rt.Mode == "FLY" || rt.Mode == "fly" {
			routeFlying[rt.Index] = true
		}
	}
	byID := map[string][]leakEnemyRoute{}
	for _, arr := range arrivals {
		if len(arr.Visits) < 2 {
			continue
		}
		flying := routeFlying[arr.Route]
		if !flying {
			if es, serr := StatsForSpawn(lib, st, arr.EnemyID, arr.Level); serr == nil && es != nil {
				flying = es.IsFlying
			}
		}
		if !flying {
			continue
		}
		n := len(arr.Visits)
		byID[arr.EnemyID] = append(byID[arr.EnemyID], leakEnemyRoute{
			goal:       arr.Visits[n-1].Cell,
			approach:   arr.Visits[n-2].Cell,
			isFlying:   true,
			spawnTime:  arr.Spawn,
			arriveTime: arr.ArrivesAt,
		})
	}
	return len(splitFlightApproaches(&leakRouteIndex{byID: byID})) > 0
}
