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
	if idx == nil || sd.v == nil || sd.v.Leaks < 1 || len(sd.v.LeakPaths) == 0 || len(sd.state) < 2 {
		return nil
	}
	path := sd.v.LeakPaths[0]
	for _, other := range sd.v.LeakPaths[1:] {
		if other.Time < path.Time {
			path = other
		}
	}
	if path.IsFlying || len(path.Visits) < 2 {
		return nil
	}
	deployed := extractVerdictFacts(sd.v).firstDeployTime
	first, ok := deployed[sd.state[0].Operator]
	if !ok || first >= path.Time {
		return nil
	}
	if second, ok := deployed[sd.state[1].Operator]; ok && second < path.Time {
		return nil
	}
	opSlot := map[string]int{}
	occupied := map[[2]int]bool{}
	for i, c := range sd.state {
		opSlot[c.Operator] = i
		occupied[c.Position] = true
	}
	// A deployment at t=0 can leave some initial DP unspent.
	spare := 0.0
	if cost := roles[sd.state[0].Operator].DeployCost; first == 0 && cost > 0 {
		spare = max(0, idx.initialCost-float64(cost))
	}
	step := idx.costIncreaseTime
	if len(sd.v.stints) > 0 {
		spare = idx.availableDP(sd.v, first)
		step = sd.v.dpStep
	}
	type choice struct {
		row   CandidateRow
		delta float64
	}
	var candidates []choice
	for _, e := range idx.entries {
		c := e.cand
		r := roles[c.Operator]
		if !r.IsMelee || r.Block <= 0 || r.DeployCost <= 0 || (r.NoGroundBlockOnSkill && !r.IsFlagBearer) {
			continue
		}
		// Allow unused bench operators OR operators queued after the first leak
		// (so a late-queued vanguard/blocker can be promoted & relocated to slot 1).
		if slot, exists := opSlot[c.Operator]; exists {
			if slot < 2 {
				continue
			}
			if depT, wasDep := deployed[c.Operator]; wasDep && depT < path.Time {
				continue
			}
			if occupied[c.Position] && c.Position != sd.state[slot].Position {
				continue
			}
		} else if occupied[c.Position] {
			continue
		}
		if len(sd.v.stints) == 0 && idx.initialMaxCost > 0 && float64(r.DeployCost) > idx.initialMaxCost {
			continue
		}
		eta := first + max(0, float64(r.DeployCost)-spare)*step
		for i, u := range path.Visits {
			if u.Cell != c.Position {
				continue
			}
			end := path.Time
			if i+1 < len(path.Visits) {
				end = path.Visits[i+1].At
			}
			// Rank plausible arrivals first, retain uncertain ones for replay.
			delta := end - eta
			if delta < 0 {
				delta = path.Time - delta
			}
			candidates = append(candidates, choice{c, delta})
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
	limit := 6
	if sd.v.Won && sd.v.Leaks == 1 {
		limit = 12
	}
	var out []CandidateRow
	for _, a := range candidates {
		out = append(out, a.row)
		if len(out) == limit {
			break
		}
	}
	return out
}

func buildOpeningGapCandidates(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	var gap []tacticalCandidate
	for _, c := range openingGap(sd, roles, idx) {
		existing := -1
		for i, prev := range sd.state {
			if prev.Operator == c.Operator {
				existing = i
				break
			}
		}
		var next []CandidateRow
		if existing >= 2 {
			next = make([]CandidateRow, 0, len(sd.state))
			next = append(next, sd.state[0], c)
			next = append(next, sd.state[1:existing]...)
			next = append(next, sd.state[existing+1:]...)
		} else if existing < 0 && len(sd.state) < maxOps {
			next = append([]CandidateRow{sd.state[0], c}, sd.state[1:]...)
		} else {
			continue
		}
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		gap = append(gap, tacticalCandidate{state: next, plan: p, label: "开局间隙拦截 " + c.Operator})
	}
	return gap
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
		if at, ok := facts.firstDeployTime[c.Operator]; ok && at < leak-8 {
			continue
		}
		for j := i - 1; j >= prefix; j-- {
			at, ok := facts.firstDeployTime[sd.state[j].Operator]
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
		at, ok := facts.firstDeployTime[c.Operator]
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

// When a multi-lane wave collapses with heavy operator casualties, swap a
// rapid-death or tail non-core slot for an unused bench medic or main tank
// and insert it ahead of the first casualty wave.
func waveBenchSurvivalRepairs(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	allyPool *allyCoveragePool,
	roster *core.RosterRead,
) []tacticalCandidate {
	if st == nil || sd.v == nil || sd.v.Won || sd.v.TimedOut || sd.v.OperatorDeaths < 4 || len(sd.state) < 5 {
		return nil
	}
	if sd.v.Leaks < 2 && len(sd.v.LeakPaths) < 2 && hasDeployedMedic(sd, roles) {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	usedOp := make(map[string]bool, len(sd.state))
	for _, c := range sd.state {
		usedOp[c.Operator] = true
	}
	// Pick up to 2 replaceable slots: rapid deaths or non-core tail slots.
	var dropSlots []int
	for i, c := range sd.state {
		if dt, died := facts.deathTime[c.Operator]; died {
			if depT, ok := facts.lastDeployTime[c.Operator]; ok && dt-depT <= 15.0 && !roles[c.Operator].WaveClear && roles[c.Operator].Profession != "MEDIC" {
				dropSlots = append(dropSlots, i)
			}
		}
	}
	for i := len(sd.state) - 1; i >= 0 && len(dropSlots) < 2; i-- {
		c := sd.state[i]
		r := roles[c.Operator]
		if r.WaveClear || r.Profession == "MEDIC" || r.IsVanguard {
			continue
		}
		dup := false
		for _, prev := range dropSlots {
			if prev == i {
				dup = true
				break
			}
		}
		if !dup {
			dropSlots = append(dropSlots, i)
		}
	}
	if len(dropSlots) == 0 {
		return nil
	}

	prefix := 0
	for prefix < len(sd.state) && roles[sd.state[prefix].Operator].IsVanguard {
		prefix++
	}
	var out []tacticalCandidate
	for _, drop := range dropSlots {
		rem := make([]CandidateRow, 0, len(sd.state)-1)
		rem = append(rem, sd.state[:drop]...)
		rem = append(rem, sd.state[drop+1:]...)
		usedPos := make(map[[2]int]bool, len(rem))
		for _, c := range rem {
			usedPos[c.Position] = true
		}
		remSeed := sd
		remSeed.state = rem
		var bench []CandidateRow
		seenBench := map[string]bool{}
		add := func(c CandidateRow) {
			if usedOp[c.Operator] || usedPos[c.Position] {
				return
			}
			k := fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
			if seenBench[k] {
				return
			}
			seenBench[k] = true
			bench = append(bench, c)
		}
		if allyPool != nil {
			for _, h := range expandDeathDrivenHealers(remSeed, allyPool, usedOp, usedPos, 2, 4) {
				add(h)
			}
		}
		for _, c := range baseCands {
			if len(bench) >= 10 {
				break
			}
			r := roles[c.Operator]
			if !usedOp[c.Operator] && (r.Profession == "MEDIC" || r.Profession == "TANK" || r.WaveClear) {
				add(c)
			}
		}
		insertPositions := []int{}
		seenPos := map[int]bool{}
		for _, pos := range []int{min(prefix+3, len(rem)), drop, min(prefix+2, len(rem)), prefix} {
			if pos < 0 || pos > len(rem) || seenPos[pos] {
				continue
			}
			seenPos[pos] = true
			insertPositions = append(insertPositions, pos)
		}
		for _, bc := range bench {
			for _, pos := range insertPositions {
				next := make([]CandidateRow, 0, len(rem)+1)
				next = append(next, rem[:pos]...)
				next = append(next, bc)
				next = append(next, rem[pos:]...)
				p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
				out = append(out, tacticalCandidate{
					state: next,
					plan:  p,
					label: fmt.Sprintf("高压替补保活 %s@%v", bc.Operator, bc.Position),
				})
				if len(out) >= 36 {
					return out
				}
			}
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
		at, ok := facts.firstDeployTime[c.Operator]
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
			if c.Position != u.Cell || used[c.Operator] || !r.IsMelee || !r.IsVanguard || r.Block <= 0 || r.DeployCost <= 0 {
				continue
			}
			// One DP tick allows for cost reductions from potential.
			for i := len(sd.state); i > 0; i-- {
				at, ok := facts.firstDeployTime[sd.state[i-1].Operator]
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
