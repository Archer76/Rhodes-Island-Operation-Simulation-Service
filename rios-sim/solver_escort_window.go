package main

import (
	"math"
	"rios-sim/core"
)

// A second barrage can arrive before an interceptor killed in the first
// cycle recharges. Trade field time for readiness, then replay the actual
// timeline: earlier withdrawal can change the boss phase transition.
func refineEscortWindow(st *Stage, plan *core.PlayPlan, v *Verdict, roles map[string]opRoleInfo, cd map[string]float64, eval func(core.PlayPlan) *Verdict) (*core.PlayPlan, *Verdict, int) {
	if plan == nil || len(v.CivilianLosses) == 0 {
		return plan, v, 0
	}
	var starts []float64
	for _, e := range v.Events {
		if barrageStartsAt(e) {
			starts = append(starts, e.T)
		}
	}
	if len(starts) < 2 {
		return plan, v, 0
	}
	last := starts[len(starts)-1]
	best, bv := plan, v
	seen := map[string]bool{}
	n := 0
	try := func(p core.PlayPlan) *Verdict {
		if n >= 64 || p.Validate() != nil || hasLikelyCellOverlap(p, v) {
			return nil
		}
		key := planCacheSignature(p)
		if seen[key] {
			return nil
		}
		seen[key] = true
		n++
		r := eval(p)
		if r != nil && allDropsExecuted(&p, r) && rankOf(r).better(rankOf(bv)) {
			p.Title = "再部署拦截与协同掩护"
			best, bv = &p, r
		}
		return r
	}
	cd = v.cooldowns(cd)
	facts := extractVerdictFacts(v)
	for _, d := range plan.Deploys {
		name := d.Operator
		role := roles[name]
		death := facts.deathTime[name]
		if !role.ProjectileIntercept || cd[name] <= 0 || death <= starts[len(starts)-2] || death >= last {
			continue
		}
		gap := death + cd[name] + role.ProjectileInterceptChargeSec - last
		if gap <= 0 {
			continue
		}
		// Natural SP is a conservative bound when allies accelerate recovery.
		for _, lead := range []float64{gap + 2, math.Ceil(gap / 2)} {
			at := death - lead
			if at <= facts.lastDeployTime[name] {
				continue
			}
			p := clonePlan(*plan)
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: name, Time: at})
			probe := try(p)
			if starsOf(bv) == 3 {
				return best, bv, n
			}
			if probe == nil || probe.Leaks > 0 {
				continue
			}
			for _, tc := range escortReturns(st, scoredState{v: probe, plan: &p}, roles, cd, nil) {
				if n >= 64 || starsOf(bv) == 3 {
					return best, bv, n
				}
				if len(tc.plan.Skills) <= len(p.Skills) {
					continue
				}
				skill := tc.plan.Skills[len(tc.plan.Skills)-1]
				if skill.Operator != name || skill.Time <= at {
					continue
				}
				r := try(tc.plan)
				if r == nil || !r.Won {
					continue
				}
				next := tc.plan
				if trimmed, ok := withoutDeniedReturns(next, r); ok {
					next = trimmed
					r = try(next)
				}
				if r == nil || !r.Won || !allDropsExecuted(&next, r) {
					continue
				}
				for _, loss := range r.CivilianLosses {
					for i, order := range next.Deploys {
						if order.Time == nil || *order.Time < skill.Time || *order.Time >= loss.Time {
							continue
						}
						spots := st.Map.RangedSpots()
						if roles[order.Operator].IsMelee {
							spots = st.Map.MeleeSpots()
						}
						for _, pos := range spots {
							if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
								continue
							}
							variant := clonePlan(next)
							variant.Deploys[i].Position = pos
							try(variant)
							if n >= 64 || starsOf(bv) == 3 {
								return best, bv, n
							}
						}
					}
				}
			}
		}
	}
	return best, bv, n
}

// Only remove repeated orders explicitly denied at their scheduled time.
// The caller replays the shortened plan and checks every deployment.
func withoutDeniedReturns(p core.PlayPlan, v *Verdict) (core.PlayPlan, bool) {
	out := clonePlan(p)
	out.Deploys = out.Deploys[:0]
	seen := map[string]bool{}
	for _, d := range p.Deploys {
		denied := false
		if seen[d.Operator] && d.Time != nil {
			for _, ev := range v.CostDenied {
				if t, ok := numOf(ev[0]); ok && ev[1] == d.Operator && math.Abs(t-*d.Time) < 0.1 {
					denied = true
					break
				}
			}
		}
		seen[d.Operator] = true
		if !denied {
			out.Deploys = append(out.Deploys, d)
		}
	}
	return out, len(out.Deploys) < len(p.Deploys)
}
