package main

import (
	"fmt"
	"sort"

	"rios-sim/core"
)

// Never reward a failed run for leaving an enemy near death.
func singleLeakProgress(v *Verdict) float64 {
	if !v.Won || v.Leaks != 1 || len(v.LeakPaths) != 1 {
		return 0
	}
	p := v.LeakPaths[0]
	if p.BossID != "" {
		return 0
	}
	if !(p.MaxHP > 0 && p.HP > 0 && p.HP < p.MaxHP) {
		return 0
	}
	return 1 - p.HP/p.MaxHP
}

// A completed health bar always outweighs partial work on the previous bar.
func bossLeakChip(v *Verdict) float64 {
	if v.Leaks != 1 || len(v.CivilianLosses) != 0 || len(v.LeakPaths) != 1 {
		return 0
	}
	p := v.LeakPaths[0]
	if p.BossID == "" || p.BossPhase < 1 {
		return 0
	}
	work := float64(p.BossPhase - 1)
	if p.MaxHP > 0 && p.HP > 0 && p.HP < p.MaxHP {
		work += 1 - p.HP/p.MaxHP
	}
	return work
}

// Repair a leak by covering an existing or newly inserted blocker. Use
// the attacker's own indexed skill and facing, then simulate the whole plan.
func pairedFire(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead, maxOps, limit int) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || limit < 1 {
		return nil
	}
	t, name := firstLeakInfo(sd.v)
	route, flying := idx.lookupLeakRouteForVerdict(sd.v, t, name)
	if flying || len(route) == 0 {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	var reveal LeakPathRecord
	for _, p := range sd.v.LeakPaths {
		if p.Name == name && p.Time == t && p.Blocker != "" {
			reveal = p
			break
		}
	}
	var roots [][]CandidateRow
	roots = append(roots, sd.state)
	for _, c := range buildLeakInterceptAndMedicCandidates(st, sd, roles, nil, idx, roster, maxOps, 6) {
		roots = append(roots, c.state)
	}
	var out []tacticalCandidate
	seen := map[string]bool{}
	for _, state := range roots {
		occupied := map[[2]int]string{}
		for _, c := range state {
			occupied[c.Position] = c.Operator
		}
		for bi, block := range state {
			identified := reveal.Blocker != "" && block.Operator == reveal.Blocker && block.Position == reveal.RevealCell
			if reveal.Blocker != "" && !identified {
				continue
			}
			r := roles[block.Operator]
			if !r.IsMelee || r.IsFlagBearer || r.NoGroundBlockOnSkill || route[block.Position] == 0 {
				continue
			}
			if dt, ok := facts.deathTime[block.Operator]; ok && !identified && dt < t-15 {
				continue
			}
			type option struct {
				i     int
				c     CandidateRow
				score float64
			}
			var options []option
			for i, old := range state {
				if i == bi {
					continue
				}
				role := roles[old.Operator]
				if role.IsSupport || (!identified && (role.IsVanguard || role.IsMelee)) {
					continue
				}
				for _, e := range idx.entries {
					c := e.cand
					if c.Operator != old.Operator || !e.coverSet[block.Position] || c.Skill != old.Skill {
						continue
					}
					if owner := occupied[c.Position]; owner != "" && owner != old.Operator {
						continue
					}
					score := 0.0
					for _, cell := range c.Cells {
						score += route[cell]
					}
					if identified && !reveal.Hidden {
						for _, cell := range reveal.Cells {
							if cell == block.Position {
								break
							}
							if e.coverSet[cell] {
								score -= route[cell]
							}
						}
					}
					if c.Position == old.Position {
						score += 2
					}
					if c.Position == old.Position && c.Direction == old.Direction && i < bi {
						continue
					}
					options = append(options, option{i, c, score})
				}
			}
			sort.SliceStable(options, func(i, j int) bool {
				a, b := options[i], options[j]
				if a.score != b.score {
					return a.score > b.score
				}
				if a.i != b.i {
					return a.i < b.i
				}
				if a.c.Position[0] != b.c.Position[0] {
					return a.c.Position[0] < b.c.Position[0]
				}
				if a.c.Position[1] != b.c.Position[1] {
					return a.c.Position[1] < b.c.Position[1]
				}
				return a.c.Direction < b.c.Direction
			})
			used := map[int]bool{}
			for _, o := range options {
				if used[o.i] {
					continue
				}
				next := append([]CandidateRow(nil), state...)
				next[o.i].Position = o.c.Position
				next[o.i].Direction = o.c.Direction
				next[o.i].Cells = o.c.Cells
				if o.i > bi && (!identified || o.i > bi+1) {
					shooter := next[o.i]
					copy(next[bi+1:o.i+1], next[bi:o.i])
					next[bi] = shooter
				}
				sig := exactOrderSig(next)
				if seen[sig] {
					continue
				}
				seen[sig] = true
				used[o.i] = true
				p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
				out = append(out, tacticalCandidate{state: next, plan: p, label: fmt.Sprintf("拦截补刀 %s+%s", block.Operator, o.c.Operator)})
				if len(out) >= limit {
					return out
				}
			}
		}
	}
	return out
}
