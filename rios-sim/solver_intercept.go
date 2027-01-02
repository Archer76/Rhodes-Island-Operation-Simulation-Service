package main

import (
	"math"
	"slices"

	"rios-sim/core"
)

// A sealed deployment queue can leave one crossing unguarded. Keep the
// established opener, borrow a cheap blocker for that crossing, then free
// the slot before the automatic lineup finishes deploying.
func sealInterceptions(p *core.PlayPlan, v *Verdict, view SearchView, q SolveQuery) []core.PlayPlan {
	if v.Leaks != 1 || len(v.LeakPaths) != 1 || len(v.CivilianLosses) > 0 || view.Roster == nil {
		return nil
	}
	leak := v.LeakPaths[0]
	if leak.Hidden || leak.IsFlying || leak.Time >= v.Elapsed || len(leak.Visits) < 2 || !slices.ContainsFunc(v.CardSealWindows, func(w CardSealWindow) bool { return w.Start < leak.Time && leak.Time < w.End }) {
		return nil
	}
	base, ok := automaticDefense(p, v, leak.Time, view.MaxOps, q.MaxSquad)
	if !ok {
		return nil
	}
	var drops []core.DeployOrder
	for _, op := range buildRosterCandidatesForMatcher(view.Roster) {
		e := op.entry
		if op.block <= 0 || op.meta.Position != "MELEE" || slices.ContainsFunc(base.Deploys, func(d core.DeployOrder) bool { return d.Operator == e.Name }) {
			continue
		}
		// Keep the reserve pool bounded to short-cycle blockers. The observed
		// breach time is the budget for one redeployment cycle.
		if cd := rosterRedeploy(e, op.meta); cd <= 0 || cd > leak.Time {
			continue
		}
		for k := range op.meta.Skills {
			slot := k + 1
			if !q.slotAllowed(e, slot) {
				continue
			}
			level, mastery, err := resolveSlotTraining(e, slot, q.Skills)
			if err != nil {
				continue
			}
			c := CandidateRow{Operator: e.Name, Skill: slot, SkillLevel: level, Mastery: mastery}
			drops = append(drops, deployOrderFromCand(c, map[string]core.RosterEntry{e.Name: e}, nil))
		}
	}
	return crossingDrops(base, leak, view.Stage.Map.MeleeSpots(), drops)
}

func automaticDefense(p *core.PlayPlan, v *Verdict, deadline float64, maxOps, maxSquad int) (core.PlayPlan, bool) {
	// Old returns and their retreats depend on the old death/window trace.
	// Rebuild them after validating the new automatic defense.
	base := clonePlan(*p)
	base.Deploys = slices.DeleteFunc(base.Deploys, func(d core.DeployOrder) bool { return d.Time != nil })
	base.Retreats = nil
	n := len(planState(base, nil))
	if n == 0 || n >= maxOps || n >= 12 || maxSquad > 0 && n >= maxSquad || n != len(base.Deploys) || n != len(planState(*p, nil)) {
		return core.PlayPlan{}, false
	}
	first, landed := extractVerdictFacts(v).firstDeployTime[base.Deploys[0].Operator]
	if !landed || first >= deadline {
		return core.PlayPlan{}, false
	}
	return base, true
}

func crossingDrops(base core.PlayPlan, leak LeakPathRecord, legal [][2]int, drops []core.DeployOrder) []core.PlayPlan {
	var plans []core.PlayPlan
	for _, d := range drops {
		for j, z := range leak.Visits {
			if j == 0 || !slices.Contains(legal, z.Cell) || z.Cell == base.Deploys[0].Position {
				continue
			}
			prev := leak.Visits[j-1].Cell
			for _, dir := range SearchDirections {
				step := facingVector(dir)
				if step[0]*(prev[0]-z.Cell[0])+step[1]*(prev[1]-z.Cell[1]) <= 0 {
					continue
				}
				d.Position, d.Direction = z.Cell, dir
				x := clonePlan(base)
				x.Deploys = slices.Insert(x.Deploys, 1, d)
				x.Retreats = []core.RetreatOrder{{Operator: d.Operator, Time: math.Ceil(leak.Time*10) / 10}}
				plans = append(plans, x)
				break
			}
		}
	}
	return plans
}
