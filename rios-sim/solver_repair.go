package main

import (
	"fmt"
	"sort"

	"rios-sim/core"
)

// Keep a successful opener running while its next expensive deployment waits.
// Search the actual path in travel order. Even a flag bearer can hold briefly
// before skill activation. Only a full replay decides whether it holds long enough.
func openingGap(sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex) []CandidateRow {
	if idx == nil || sd.v == nil || !sd.v.Won || sd.v.Leaks != 1 || len(sd.v.LeakPaths) != 1 || len(sd.state) < 2 {
		return nil
	}
	path := sd.v.LeakPaths[0]
	if path.IsFlying || len(path.Visits) < 2 || idx.costIncreaseTime <= 0 {
		return nil
	}
	deployed := extractVerdictFacts(sd.v).deployTime
	first, ok := deployed[sd.state[0].Operator]
	if !ok || first >= path.Time {
		return nil
	}
	if second, ok := deployed[sd.state[1].Operator]; ok && second < path.Time {
		return nil
	}
	used := map[string]bool{}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		used[c.Operator] = true
		occupied[c.Position] = true
	}
	// A deployment at t=0 can leave some initial DP unspent.
	spare := 0.0
	if cost := roles[sd.state[0].Operator].DeployCost; first == 0 && cost > 0 {
		spare = max(0, idx.initialCost-float64(cost))
	}
	type choice struct {
		row   CandidateRow
		delta float64
	}
	var candidates []choice
	for _, e := range idx.entries {
		c := e.cand
		r := roles[c.Operator]
		if !r.IsMelee || r.Block <= 0 || r.DeployCost <= 0 || used[c.Operator] || occupied[c.Position] || (r.NoGroundBlockOnSkill && !r.IsFlagBearer) {
			continue
		}
		if idx.initialMaxCost > 0 && float64(r.DeployCost) > idx.initialMaxCost {
			continue
		}
		eta := first + max(0, float64(r.DeployCost)-spare)*idx.costIncreaseTime
		if eta >= path.Time {
			continue
		}
		for i, u := range path.Visits {
			if u.Cell != c.Position {
				continue
			}
			end := path.Time
			if i+1 < len(path.Visits) {
				end = path.Visits[i+1].At
			}
			// Base costs omit potential reductions. Allow one cell of slack.
			if end+(end-u.At) < eta {
				continue
			}
			candidates = append(candidates, choice{c, end - eta})
			break
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if roles[a.row.Operator].IsVanguard != roles[b.row.Operator].IsVanguard {
			return roles[a.row.Operator].IsVanguard
		}
		return a.delta < b.delta
	})
	var out []CandidateRow
	for _, a := range candidates {
		out = append(out, a.row)
		if len(out) == 12 {
			break
		}
	}
	return out
}

// When a wave overwhelms several lanes, a strong unit may be facing the
// wrong lane or be waiting behind a long deployment queue. Reconsider each
// core independently, including placements outside the static dwell shortlist.
func waveRepairs(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || sd.v.Won || sd.v.TimedOut || len(sd.v.LeakPaths) < 2 || sd.v.Deployed < 5 {
		return nil
	}
	leak, _ := firstLeakInfo(sd.v)
	if leak <= 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		occupied[c.Position] = true
	}
	facts := extractVerdictFacts(sd.v)
	var out []tacticalCandidate
	push := func(seq []CandidateRow, c CandidateRow) {
		p := planFromStatePreservingTactics(st.LevelID, seq, sd.plan, roster)
		out = append(out, tacticalCandidate{state: seq, plan: p, label: fmt.Sprintf("波次防守 %s@%v", c.Operator, c.Position)})
	}
	prefix := 0
	for prefix < len(sd.state) && roles[sd.state[prefix].Operator].IsVanguard {
		prefix++
	}
	for i, c := range sd.state {
		r := roles[c.Operator]
		if !r.WaveClear && r.Profession != "TANK" {
			continue
		}
		if at, ok := facts.deployTime[c.Operator]; ok && at < leak-8 {
			continue
		}
		for j := i - 1; j >= prefix; j-- {
			at, ok := facts.deployTime[sd.state[j].Operator]
			if !ok || at > leak {
				continue
			}
			next := append([]CandidateRow(nil), sd.state...)
			copy(next[j+1:i+1], sd.state[j:i])
			next[j] = c
			push(next, c)
		}
	}
	// Round-robin across deployed damage dealers so a large footprint or
	// one operator's many legal tiles cannot exhaust the neighborhood.
	var groups [][]CandidateRow
	var slots []int
	for i, c := range sd.state {
		if !roles[c.Operator].WaveClear {
			continue
		}
		at, ok := facts.deployTime[c.Operator]
		if !ok {
			continue
		}
		var options []CandidateRow
		for _, e := range idx.entries {
			a := e.cand
			if a.Operator != c.Operator || a.Skill != c.Skill || (occupied[a.Position] && a.Position != c.Position) || (a.Position == c.Position && a.Direction == c.Direction) {
				continue
			}
			score := 0
			for _, path := range sd.v.LeakPaths {
				for _, u := range path.Visits {
					if u.At >= at && (e.coverSet[u.Cell] || (e.isMelee && !path.IsFlying && a.Position == u.Cell)) {
						score++
					}
				}
			}
			if score > 0 {
				a.Value = float64(score)
				options = append(options, a)
			}
		}
		sort.SliceStable(options, func(a, b int) bool { return options[a].Value > options[b].Value })
		groups = append(groups, options)
		slots = append(slots, i)
	}
	for j := 0; ; j++ {
		before := len(out)
		for k, g := range groups {
			if j >= len(g) {
				continue
			}
			next := append([]CandidateRow(nil), sd.state...)
			next[slots[k]] = g[j]
			push(next, g[j])
		}
		if len(out) == before {
			break
		}
	}
	return out
}

// A hidden enemy can walk past a blocker before it deploys. Move the
// blocker downstream without changing the queue, or time a reserve by
// inserting it as late as possible before the first reachable crossing.
func hiddenCrossings(st *Stage, sd scoredState, roles map[string]opRoleInfo, skills map[string][]altSkillChoice, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || !sd.v.Won || len(sd.v.LeakPaths) == 0 {
		return nil
	}
	path := sd.v.LeakPaths[0]
	if !path.Hidden || path.IsFlying || len(path.Visits) < 2 {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	used := map[string]bool{}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		used[c.Operator] = true
		occupied[c.Position] = true
	}
	legal := map[[2]int]bool{}
	for _, pos := range st.Map.MeleeSpots() {
		legal[pos] = true
	}
	var out []tacticalCandidate
	push := func(next []CandidateRow, c CandidateRow) {
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: p, label: fmt.Sprintf("过格阻挡 %s@%v", c.Operator, c.Position)})
	}
	for i, c := range sd.state {
		r := roles[c.Operator]
		at, ok := facts.deployTime[c.Operator]
		if !ok || !r.IsMelee || r.NoGroundBlockOnSkill || r.Block <= 0 {
			continue
		}
		missed := false
		for j, u := range path.Visits {
			if u.Cell == c.Position && j+1 < len(path.Visits) && path.Visits[j+1].At <= at {
				missed = true
			}
			if !missed || !legal[u.Cell] || occupied[u.Cell] || (j+1 < len(path.Visits) && path.Visits[j+1].At <= at) {
				continue
			}
			c.Position = u.Cell
			next := append([]CandidateRow(nil), sd.state...)
			next[i] = c
			push(next, c)
			for _, s := range skills[c.Operator] {
				if s.Skill == c.Skill {
					continue
				}
				alt := append([]CandidateRow(nil), next...)
				alt[i].Skill, alt[i].SkillLevel, alt[i].Mastery = s.Skill, s.SkillLevel, s.Mastery
				push(alt, alt[i])
			}
			break
		}
	}
	if len(sd.state) >= maxOps || idx.costIncreaseTime <= 0 {
		return out
	}
	for _, u := range path.Visits {
		if !legal[u.Cell] || occupied[u.Cell] {
			continue
		}
		for _, e := range idx.entries {
			c := e.cand
			r := roles[c.Operator]
			if c.Position != u.Cell || used[c.Operator] || !r.IsMelee || !r.IsVanguard || r.Block <= 0 || r.DeployCost <= 0 || (idx.initialMaxCost > 0 && float64(r.DeployCost) > idx.initialMaxCost) {
				continue
			}
			// One DP tick allows for cost reductions from potential.
			for i := len(sd.state); i > 0; i-- {
				at, ok := facts.deployTime[sd.state[i-1].Operator]
				if !ok || at+float64(r.DeployCost-1)*idx.costIncreaseTime > u.At {
					continue
				}
				next := append([]CandidateRow(nil), sd.state[:i]...)
				next = append(next, c)
				push(append(next, sd.state[i:]...), c)
				used[c.Operator] = true
				break
			}
		}
	}
	return out
}
