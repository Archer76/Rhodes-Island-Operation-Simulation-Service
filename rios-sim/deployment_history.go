package main

import (
	"maps"
	"math"
	"rios-sim/core"
	"sort"
)

// A successful deployment owns its exit and cooldown, even when the same
// operator is subsequently deployed on a different tile.
type deploymentStint struct {
	index                int
	name                 string
	cell                 [2]int
	start, end, cooldown float64
	balance, exitBalance float64
	paid                 int
}

func (v *Verdict) finishStint(op *operator, t, balance float64, leader *svrashLeader, mul float64) {
	for i := len(v.stints) - 1; i >= 0; i-- {
		a := &v.stints[i]
		if a.name != op.spec.Name || !math.IsInf(a.end, 1) {
			continue
		}
		a.end, a.exitBalance = t, balance
		a.cooldown = deploymentCooldown(op, leader, mul)
		return
	}
}
func deploymentCooldown(op *operator, leader *svrashLeader, mul float64) float64 {
	rd := op.spec.RedeployTime
	if leader != nil {
		rd = leader.cooldown(op.spec.CharID, rd)
	}
	if mul > 0 {
		rd *= mul
	}
	return rd
}
func (v *Verdict) cooldowns(base map[string]float64) map[string]float64 {
	if v == nil || len(v.stints) == 0 {
		return base
	}
	out := maps.Clone(base)
	if out == nil {
		out = map[string]float64{}
	}
	for _, a := range v.stints {
		if a.cooldown > 0 {
			out[a.name] = a.cooldown
		}
	}
	return out
}

// First simulation frame at or after the request, using the runtime's
// float64(frame)/FPS comparison (including strict grid neighbours).
func actionFrame(t float64) int64 {
	if t >= float64(math.MaxInt64)/gameLogicFPS {
		return math.MaxInt64
	}
	f := int64(t * gameLogicFPS)
	if float64(f)/gameLogicFPS < t {
		f++
	}
	return f
}

func deploymentHistory(p core.PlayPlan, v *Verdict) []deploymentStint {
	var history []deploymentStint
	// Match observed starts by occurrence, keeping pending automatic orders
	// unknown. Explicit orders execute independently of the automatic queue.
	observed := map[string][]deploymentStint{}
	if v != nil {
		for _, a := range v.stints {
			observed[a.name] = append(observed[a.name], a)
		}
		if len(v.stints) == 0 {
			for _, e := range v.Events {
				name := eventOperatorName(e.Who)
				list := observed[name]
				switch e.Kind {
				case "deploy":
					observed[name] = append(list, deploymentStint{start: e.T, end: math.Inf(1)})
				case "death", "retreat":
					if len(list) > 0 {
						list[len(list)-1].end = e.T
					}
				}
			}
		}
	}
	for i, d := range p.Deploys {
		a := deploymentStint{index: i, name: d.Operator, cell: d.Position, start: math.Inf(1), end: math.Inf(1)}
		if d.Time != nil {
			a.start = *d.Time
		}
		for j, old := range observed[a.name] {
			if d.Time != nil && actionFrame(old.start) != actionFrame(a.start) {
				continue
			}
			if len(v.stints) > 0 && old.cell != a.cell {
				continue
			}
			a.start, a.end = old.start, old.end
			observed[a.name] = append(observed[a.name][:j], observed[a.name][j+1:]...)
			break
		}
		history = append(history, a)
	}
	sort.SliceStable(history, func(i, j int) bool { return actionFrame(history[i].start) < actionFrame(history[j].start) })
	// One retreat can close only the occurrence live on that frame.
	for _, r := range p.Retreats {
		for i := len(history) - 1; i >= 0; i-- {
			a := &history[i]
			if a.name != r.Operator || actionFrame(a.start) > actionFrame(r.Time) {
				continue
			}
			a.end = min(a.end, r.Time)
			break
		}
	}
	return history
}
func lastCellExits(p core.PlayPlan, v *Verdict) map[[2]int]float64 {
	out := map[[2]int]float64{}
	for _, a := range deploymentHistory(p, v) {
		out[a.cell] = a.end
	}
	return out
}
func hasLikelyCellOverlap(p core.PlayPlan, v *Verdict) bool {
	if !hasAnyCellReuse(p) {
		return false
	}
	previous := map[[2]int]deploymentStint{}
	for _, a := range deploymentHistory(p, v) {
		if math.IsInf(a.start, 1) {
			continue
		}
		if old, ok := previous[a.cell]; ok && (v == nil || !v.replaceCells[a.cell] || old.name == a.name) {
			// Death and retreat settle after deployment. Unknown future exits
			// remain a runtime decision, except simultaneous deployments.
			if actionFrame(old.start) == actionFrame(a.start) || (!math.IsInf(old.end, 1) && actionFrame(old.end) >= actionFrame(a.start)) {
				return true
			}
		}
		previous[a.cell] = a
	}
	return false
}
