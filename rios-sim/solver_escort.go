package main

import (
	"fmt"
	"sort"
)

// Compare actual barrage progress, not elapsed time (which can simply mean
// the boss took longer to reach the same phase). Leave other fights unchanged.
type escortProgress struct {
	waves, safeWaves, survivors int
}

func barrageProgress(v *Verdict) escortProgress {
	var p escortProgress
	if v == nil || v.Leaks > 0 || len(v.CivilianLosses) == 0 {
		return p
	}
	retreats := 0
	for _, e := range v.Events {
		if e.Kind == "retreat" {
			retreats++
		}
		if e.Kind == "main_reunion_bsnake_screen_wave" {
			p.waves++
			if e.T < v.CivilianLosses[0].Time {
				p.safeWaves++
			}
		}
	}
	if p.waves > 0 {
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
	occupied := map[[2]int]bool{}
	for _, d := range sd.plan.Deploys {
		pending[d.Operator]++
		occupied[d.Position] = true
	}
	start := -1.0
	for _, ev := range sd.v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			pending[name]--
			delete(last, name)
		case "death", "retreat":
			last[name] = ev.T
		case "main_reunion_bsnake_screen_start":
			if ev.T <= sd.v.CivilianLosses[0].Time {
				start = ev.T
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
	var out []tacticalCandidate
	for _, loss := range sd.v.CivilianLosses {
		for _, lead := range []float64{start - 1, loss.Time - 1} {
			seen := map[string]bool{}
			for _, d := range sd.plan.Deploys {
				if seen[d.Operator] {
					continue
				}
				seen[d.Operator] = true
				exit, ok := last[d.Operator]
				if !ok || pending[d.Operator] != 0 || cd[d.Operator] <= 0 || exit+cd[d.Operator]+0.1 > lead {
					continue
				}
				spots := st.Map.RangedSpots()
				if roles[d.Operator].IsMelee {
					spots = st.Map.MeleeSpots()
				}
				var cells [][2]int
				for _, pos := range spots {
					if pos[1] == loss.Cell[1] && pos[0] < loss.Cell[0] && !occupied[pos] {
						cells = append(cells, pos)
					}
				}
				sort.SliceStable(cells, func(i, j int) bool {
					if covered[cells[i]] != covered[cells[j]] {
						return covered[cells[i]]
					}
					return cells[i][0] > cells[j][0]
				})
				if len(cells) == 0 {
					continue
				}
				at := lead
				ret := d
				ret.Time = &at
				ret.Position = cells[0]
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				p.Deploys = append(p.Deploys, ret)
				out = append(out, tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", d.Operator, at)})
			}
		}
	}
	return out
}
