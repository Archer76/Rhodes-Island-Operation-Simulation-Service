package main

import (
	"fmt"
	"sync"

	"rios-sim/core"
)

func allDropsExecuted(plan *core.PlayPlan, v *Verdict) bool {
	return v.Deployed == len(plan.Deploys) && len(v.DeployRejected) == 0 && len(v.CostDenied) == 0
}

// Redirect on-field blockers, keeping the original deployment schedule.
func redirectDrops(plan *core.PlayPlan, v *Verdict, legal [][2]int, roles map[string]opRoleInfo) []core.PlayPlan {
	if plan == nil || v == nil || v.Leaks != 1 || len(v.LeakPaths) != 1 || len(v.CivilianLosses) > 0 {
		return nil
	}
	leak := v.LeakPaths[0]
	// Target missed crossings while the rest of the defense holds. A fatal
	// leak has no surviving defense to preserve and needs the ordinary LNS.
	if leak.IsFlying || leak.Time >= v.Elapsed || !allDropsExecuted(plan, v) {
		return nil
	}
	busy := map[[2]int]bool{}
	for _, d := range plan.Deploys {
		busy[d.Position] = true
	}
	var out []core.PlayPlan
	// Match repeated deployments to their own event, not the first use.
	times := map[string][]float64{}
	for _, e := range v.Events {
		if e.Kind == "deploy" {
			name := eventOperatorName(e.Who)
			times[name] = append(times[name], e.T)
		}
	}
	tiles := map[[2]int]bool{}
	for _, cell := range legal {
		tiles[cell] = true
	}
	// Try later drops first to disturb as little of the opening as possible.
	for i := len(plan.Deploys) - 1; i >= 0; i-- {
		d := plan.Deploys[i]
		ts := times[d.Operator]
		if len(ts) == 0 {
			continue
		}
		at := ts[len(ts)-1]
		times[d.Operator] = ts[:len(ts)-1]
		if at >= leak.Time || !roles[d.Operator].IsMelee {
			continue
		}
		visited := map[[2]int]bool{}
		for j := len(leak.Visits) - 1; j >= 0; j-- {
			visit := leak.Visits[j]
			if j+1 < len(leak.Visits) && leak.Visits[j+1].At <= at {
				break
			}
			if !tiles[visit.Cell] || busy[visit.Cell] || visited[visit.Cell] {
				continue
			}
			visited[visit.Cell] = true
			for _, dir := range SearchDirections {
				p := clonePlan(*plan)
				p.Deploys[i].Position = visit.Cell
				p.Deploys[i].Direction = dir
				p.Title = fmt.Sprintf("转线拦截 %s@%v %s", d.Operator, visit.Cell, dir)
				out = append(out, p)
			}
		}
	}
	return out
}

// If revealing one hidden enemy exposes a later crossing, restore coverage
// of the vacated tile with a later melee operator. Try a static lineup up to
// the field limit: reordering invalidates the old slot-release timing.
func coverVacancy(original, moved *core.PlayPlan, roles map[string]opRoleInfo, limit, minOps int) []core.PlayPlan {
	if limit < max(1, minOps) || len(original.Deploys) <= limit || len(original.Retreats) == 0 || len(original.Skills) > 0 {
		return nil
	}
	changed := -1
	for i, d := range original.Deploys {
		if d.Time != nil {
			return nil
		}
		if d.Position != moved.Deploys[i].Position {
			changed = i
		}
	}
	if changed < 0 || changed >= limit {
		return nil
	}
	old := original.Deploys[changed]
	var out []core.PlayPlan
	for j := len(moved.Deploys) - 1; j > changed; j-- {
		d := moved.Deploys[j]
		if !roles[d.Operator].IsMelee {
			continue
		}
		d.Position, d.Direction = old.Position, old.Direction
		for k := min(j, limit-1); k > changed; k-- {
			p := clonePlan(*moved)
			copy(p.Deploys[k+1:j+1], moved.Deploys[k:j])
			p.Deploys[k] = d
			p.Deploys = p.Deploys[:limit]
			p.Retreats = nil
			p.Title = fmt.Sprintf("%s，%s 补位", moved.Title, d.Operator)
			out = append(out, p)
		}
	}
	return out
}

// A repair can expose a later leak on a different path. Rebuild from that
// replay once. Reduce in generation order so equal scores never race.
type postEvaluation struct {
	v       *Verdict
	why     string
	err     error
	skipped bool
}

func (r postEvaluation) record(stats *SolveStats) *Verdict {
	if !r.skipped && stats.record("post", r.why, r.v, r.err) {
		return r.v
	}
	return nil
}

func refineSingleLeak(plan *core.PlayPlan, v *Verdict, legal [][2]int, roles map[string]opRoleInfo, limit, minOps int, stats *SolveStats, eval func(core.PlayPlan) postEvaluation) (*core.PlayPlan, *Verdict, int) {
	const batchSize = 64
	const workers = 8
	best := rankOf(v)
	n := 0
	seen := map[string]bool{}
	var backfill []core.PlayPlan
	for round := 0; round < 2; round++ {
		plans := make([]core.PlayPlan, 0, batchSize)
		for _, p := range append(backfill, redirectDrops(plan, v, legal, roles)...) {
			sig := planCacheSignature(p)
			if seen[sig] || p.Validate() != nil {
				continue
			}
			seen[sig] = true
			plans = append(plans, p)
			if len(plans) == batchSize {
				break
			}
		}
		if len(plans) == 0 {
			break
		}
		results := make([]postEvaluation, len(plans))
		var wg sync.WaitGroup
		for worker := 0; worker < min(workers, len(plans)); worker++ {
			wg.Go(func() {
				for i := worker; i < len(plans); i += workers {
					results[i] = eval(plans[i])
				}
			})
		}
		wg.Wait()
		prev, prior := plan, v
		// Only the caller touches stats, in candidate order regardless of worker scheduling.
		for i, result := range results {
			r := result.record(stats)
			if r == nil {
				continue
			}
			n++
			if len(r.CivilianLosses) > 0 || !allDropsExecuted(&plans[i], r) {
				continue
			}
			if round == 0 && prior.Won && prior.LeakPaths[0].Hidden && r.Won && r.Leaks == 1 && len(r.LeakPaths) == 1 && r.LeakPaths[0].Time > prior.LeakPaths[0].Time && len(backfill) < batchSize {
				backfill = append(backfill, coverVacancy(prev, &plans[i], roles, limit, minOps)...)
			}
			if key := rankOf(r); key.better(best) {
				plan, v, best = &plans[i], r, key
			}
		}
		if starsOf(v) == 3 || (prev == plan && len(backfill) == 0) {
			break
		}
	}
	return plan, v, n
}
