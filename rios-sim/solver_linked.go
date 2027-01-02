package main

import (
	"math"
	"rios-sim/core"
	"slices"
	"sort"
)

// interceptSpan returns the longest contiguous coverage run [start, start+dwell]
// of track inside cover within [ready, close].
func interceptSpan(track []bossVisit, cover map[[2]int]bool, ready, close float64) (start, dwell float64) {
	var run float64
	for i, x := range track {
		if x.at >= close {
			break
		}
		end := close
		if i+1 < len(track) {
			end = min(end, track[i+1].at)
		}
		if end <= ready {
			continue
		}
		if !cover[x.cell] {
			run = 0
			continue
		}
		run += end - max(ready, x.at)
		if run > dwell {
			start, dwell = end-run, run
		}
	}
	return
}

// earliestInterceptSpan returns the earliest contiguous coverage run with
// duration >= minDwell within [ready, close].
func earliestInterceptSpan(track []bossVisit, cover map[[2]int]bool, ready, close, minDwell float64) (start, dwell float64) {
	var run, runStart float64
	for i, x := range track {
		if x.at >= close {
			break
		}
		end := close
		if i+1 < len(track) {
			end = min(end, track[i+1].at)
		}
		if end <= ready {
			continue
		}
		if !cover[x.cell] {
			if run >= minDwell {
				return runStart, run
			}
			run = 0
			continue
		}
		segStart := max(ready, x.at)
		if run == 0 {
			runStart = segStart
		}
		run += end - segStart
	}
	if run >= minDwell {
		return runStart, run
	}
	return 0, 0
}

func coversBossWindow(cover map[[2]int]bool, cell [2]int, box bossHitbox) bool {
	if box != (bossHitbox{}) {
		for c := range cover {
			if box.covers(c) {
				return true
			}
		}
		return false
	}
	return cover[cell]
}

type linkedChoice struct {
	c       CandidateRow
	at      float64
	retreat float64 // >0 means add post-window retreat for cooldown recycling
	score   float64
}

func hasRetreatNear(retreats []core.RetreatOrder, op string, t float64) bool {
	for _, r := range retreats {
		if r.Operator == op && math.Abs(r.Time-t) <= 1.0 {
			return true
		}
	}
	return false
}

func linkedReturns(
	p *core.PlayPlan,
	v *Verdict,
	idx *leakRouteIndex,
	view SearchView,
	cd map[string]float64,
	skills map[string]map[int]windowSkill,
) []core.PlayPlan {
	if p == nil || v == nil || idx == nil {
		return nil
	}
	history := deploymentHistory(*p, v)
	lastIdx := map[string]int{}
	liveMedics, liveMainBlockers := 0, 0
	for _, a := range history {
		if !a.landed {
			continue
		}
		lastIdx[a.name] = a.index
		if math.IsInf(a.end, 1) {
			r := view.Roles[a.name]
			if r.Profession == "MEDIC" {
				liveMedics++
			}
			if r.IsMelee && r.Block >= 2 && !r.IsVanguard && !r.NoGroundBlockOnSkill {
				liveMainBlockers++
			}
		}
	}
	isProtectedLive := func(op string) bool {
		r := view.Roles[op]
		if r.Profession == "MEDIC" && liveMedics <= 1 {
			return true
		}
		if r.IsMelee && r.Block >= 2 && !r.IsVanguard && !r.NoGroundBlockOnSkill && liveMainBlockers <= 1 {
			return true
		}
		return false
	}

	var plans []core.PlayPlan
	addCandidate := func(x core.PlayPlan) {
		plans = append(plans, x)
	}

	// Sort operators by boss-damage priority so high-DPH / burst attackers are explored first.
	var latestStints []deploymentStint
	for _, a := range history {
		if a.landed && lastIdx[a.name] == a.index && cd[a.name] > 0 {
			latestStints = append(latestStints, a)
		}
	}
	sort.SliceStable(latestStints, func(i, j int) bool {
		di := p.Deploys[latestStints[i].index]
		dj := p.Deploys[latestStints[j].index]
		si := skills[latestStints[i].name][di.Skill].damage
		sj := skills[latestStints[j].name][dj.Skill].damage
		scoreI := si.CycleDmg + si.EffectiveDPH*12
		scoreJ := sj.CycleDmg + sj.EffectiveDPH*12
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return latestStints[i].name < latestStints[j].name
	})

	// Group A & B: Off-field returns AND proactive live-operator pivots onto
	// (1) stalled moving dependent targets and (2) open primary vulnerability windows.
	for _, w := range v.VulnerabilityWindows {
		b := v.bossTargets[w.EnemyIndex]
		if b == nil || w.Close == nil {
			continue
		}
		isPrimary := !b.conditionalRebirth && b.maxHP > 0 && validBossWindow(w, v.Elapsed)
		isStalledDep := b.conditionalRebirth && stalledBossWindow(w, v.Elapsed)
		if !isPrimary && !isStalledDep {
			continue
		}
		var box bossHitbox
		if isPrimary && b.windowBoxes != nil {
			box = b.windowBoxes[w.Occurrence]
		}

		for _, a := range latestStints {
			d := p.Deploys[a.index]
			r := view.Roles[a.name]
			if r.IsVanguard {
				continue
			}
			sk := skills[a.name][d.Skill]
			if sk.damage.CycleDmg <= 0 {
				continue
			}
			if isPrimary && b.onHitCounter && sk.damage.EffectiveDPH < 1200 && sk.damage.CycleDmg < 15000 {
				continue
			}

			opCD := cd[a.name]
			isLive := math.IsInf(a.end, 1)
			if isLive && isProtectedLive(a.name) {
				continue
			}

			if isStalledDep {
				var ready float64
				if !isLive {
					ready = math.Ceil((a.end+opCD+0.5)*10) / 10
				} else {
					ready = math.Ceil((a.start+15.0+opCD+0.5)*10) / 10
				}
				if ready+sk.wait >= *w.Close {
					continue
				}
				var earliest, longest []linkedChoice
				for _, e := range idx.entries {
					c := e.cand
					if c.Operator != a.name || c.Skill != d.Skill {
						continue
					}
					if s1, dw1 := earliestInterceptSpan(b.track, e.coverSet, max(w.Open, ready+sk.wait), *w.Close, 5.0); dw1 >= 5.0 {
						at := math.Ceil(max(ready, s1-sk.wait)*10) / 10
						earliest = append(earliest, linkedChoice{c: c, at: at, score: -s1 + 0.05*dw1})
					}
					if s2, dw2 := interceptSpan(b.track, e.coverSet, max(w.Open, ready+sk.wait), *w.Close); dw2 >= 2.0 {
						at := math.Ceil(max(ready, s2-sk.wait)*10) / 10
						longest = append(longest, linkedChoice{c: c, at: at, score: dw2 - 0.08*(s2-w.Open)})
					}
				}
				sort.SliceStable(earliest, func(i, j int) bool { return earliest[i].score > earliest[j].score })
				sort.SliceStable(longest, func(i, j int) bool { return longest[i].score > longest[j].score })
				var picked []linkedChoice
				picked = append(picked, earliest[:min(3, len(earliest))]...)
				picked = append(picked, longest[:min(3, len(longest))]...)
				for _, opt := range picked {
					x := clonePlan(*p)
					if isLive {
						retAt := math.Floor((opt.at-opCD-0.5)*10) / 10
						if retAt <= a.start+12.0 {
							continue
						}
						x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: a.name, Time: retAt})
					}
					nd := d
					nd.Position, nd.Direction, nd.Time = opt.c.Position, opt.c.Direction, &opt.at
					x.Deploys = insertTimedDeployOrdered(x.Deploys, nd)
					addCandidate(x)
				}
				continue
			}

			// Primary vulnerability window
			var choices []linkedChoice
			for _, e := range idx.entries {
				c := e.cand
				if c.Operator != a.name || c.Skill != d.Skill || !coversBossWindow(e.coverSet, w.Cell, box) {
					continue
				}
				leads := []float64{min(sk.wait, 12), 0, -0.5}
				for _, lead := range leads {
					var at float64
					if !isLive {
						ready := math.Ceil((a.end+opCD+0.5)*10) / 10
						at = math.Ceil(max(ready, w.Open-lead)*10) / 10
					} else {
						minReady := math.Ceil((a.start+15.0+opCD+0.5)*10) / 10
						at = math.Ceil(max(minReady, w.Open-lead)*10) / 10
					}
					if at+sk.wait >= *w.Close-3.0 {
						continue
					}
					choices = append(choices, linkedChoice{c: c, at: at, score: -math.Abs(at - (w.Open - min(sk.wait, 10)))})
					if *w.Close+opCD+10.0 < v.Elapsed {
						retT := math.Ceil((*w.Close+0.5)*10) / 10
						choices = append(choices, linkedChoice{c: c, at: at, retreat: retT, score: -math.Abs(at-(w.Open-min(sk.wait, 10))) + 0.5})
					}
				}
			}
			sort.SliceStable(choices, func(i, j int) bool { return choices[i].score > choices[j].score })
			for _, opt := range choices[:min(4, len(choices))] {
				x := clonePlan(*p)
				if isLive {
					retAt := math.Floor((opt.at-opCD-0.5)*10) / 10
					if retAt <= a.start+12.0 {
						continue
					}
					x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: a.name, Time: retAt})
				}
				nd := d
				nd.Position, nd.Direction, nd.Time = opt.c.Position, opt.c.Direction, &opt.at
				x.Deploys = insertTimedDeployOrdered(x.Deploys, nd)
				if opt.retreat > 0 {
					x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: a.name, Time: opt.retreat})
				}
				addCandidate(x)
			}
		}
	}

	// Group C: Protect timed primary-window attackers that died before window close.
	if view.AllyPool != nil {
		for _, w := range v.VulnerabilityWindows {
			b := v.bossTargets[w.EnemyIndex]
			if b == nil || b.conditionalRebirth || w.Close == nil || !validBossWindow(w, v.Elapsed) {
				continue
			}
			for _, a := range history {
				if !a.landed || p.Deploys[a.index].Time == nil || math.IsInf(a.end, 1) {
					continue
				}
				if a.start > *w.Close || a.end <= w.Open+1.0 || a.end >= *w.Close-3.0 {
					continue
				}
				if hasRetreatNear(p.Retreats, a.name, a.end) {
					continue
				}
				// Find a medic covering a.cell that can be deployed before a.end.
				for _, m := range latestStints {
					if m.name == a.name || view.Roles[m.name].Profession != "MEDIC" {
						continue
					}
					md := p.Deploys[m.index]
					mLive := math.IsInf(m.end, 1)
					if mLive && isProtectedLive(m.name) {
						continue
					}
					mCD := cd[m.name]
					var mReady float64
					if !mLive {
						mReady = math.Ceil((m.end+mCD+0.5)*10) / 10
					} else {
						mReady = math.Ceil((m.start+15.0+mCD+0.5)*10) / 10
					}
					if mReady >= a.end-1.0 {
						continue
					}
					added := 0
					for _, e := range view.AllyPool.entries {
						if added >= 4 {
							break
						}
						if e.cand.Operator != m.name || e.cand.Skill != md.Skill || !e.coverSet[a.cell] || e.cand.Position == a.cell {
							continue
						}
						for _, targetT := range []float64{max(mReady, w.Open-2.0), max(mReady, a.end-4.0)} {
							at := math.Ceil(targetT*10) / 10
							if at >= a.end-0.5 {
								continue
							}
							x := clonePlan(*p)
							if mLive {
								retAt := math.Floor((at-mCD-0.5)*10) / 10
								if retAt <= m.start+12.0 {
									continue
								}
								x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: m.name, Time: retAt})
							}
							nd := md
							nd.Position, nd.Direction, nd.Time = e.cand.Position, e.cand.Direction, &at
							x.Deploys = insertTimedDeployOrdered(x.Deploys, nd)
							addCandidate(x)
							added++
							break
						}
					}
				}
			}
		}
	}

	// Group D: Recycle a timed primary-window attacker who stayed alive after a closed
	// window by retreating right after w1.Close so they can redeploy into a later window w2.
	var primaryClosed []VulnerabilityWindow
	for _, w := range v.VulnerabilityWindows {
		b := v.bossTargets[w.EnemyIndex]
		if b != nil && !b.conditionalRebirth && b.maxHP > 0 && w.Close != nil && validBossWindow(w, v.Elapsed) {
			primaryClosed = append(primaryClosed, w)
		}
	}
	if len(primaryClosed) >= 2 {
		sort.SliceStable(primaryClosed, func(i, j int) bool { return primaryClosed[i].Open < primaryClosed[j].Open })
		for _, a := range latestStints {
			if !math.IsInf(a.end, 1) || p.Deploys[a.index].Time == nil {
				continue
			}
			d := p.Deploys[a.index]
			opCD := cd[a.name]
			if opCD <= 0 {
				continue
			}
			for wi, w1 := range primaryClosed {
				if a.start > *w1.Close || a.start < w1.Open-18.0 {
					continue
				}
				retAt := math.Ceil((*w1.Close+0.5)*10) / 10
				ready := math.Ceil((retAt+opCD+0.5)*10) / 10
				if slices.ContainsFunc(p.Retreats, func(r core.RetreatOrder) bool { return r.Operator == a.name && r.Time >= a.start }) {
					continue
				}
				for _, w2 := range primaryClosed[wi+1:] {
					if ready >= *w2.Close-8.0 {
						continue
					}
					at := math.Ceil(max(ready, w2.Open-8.0)*10) / 10
					x := clonePlan(*p)
					x.Retreats = append(x.Retreats, core.RetreatOrder{Operator: a.name, Time: retAt})
					nd := d
					nd.Time = &at
					x.Deploys = insertTimedDeployOrdered(x.Deploys, nd)
					addCandidate(x)
					break
				}
				break
			}
		}
	}

	return plans
}

// With the lanes covered, try assigning an automatic ranged deployment
// directly to the primary target. This can exploit the first window without
// paying a retreat cooldown. The complete defense is replayed for each move.
func primaryOpeningMoves(p *core.PlayPlan, v *Verdict, idx *leakRouteIndex) []core.PlayPlan {
	if idx == nil || v.Leaks != 0 || v.Won {
		return nil
	}
	for _, w := range v.VulnerabilityWindows {
		b := v.bossTargets[w.EnemyIndex]
		if b == nil || b.conditionalRebirth || !validBossWindow(w, v.Elapsed) {
			continue
		}
		var plans []core.PlayPlan
		for _, a := range deploymentHistory(*p, v) {
			d := p.Deploys[a.index]
			if !a.landed || d.Time != nil || a.start >= *w.Close || a.end <= w.Open {
				continue
			}
			for _, e := range idx.entries {
				c := e.cand
				if e.isMelee || c.Operator != d.Operator || c.Skill != d.Skill || !coversBossWindow(e.coverSet, w.Cell, b.windowBoxes[w.Occurrence]) {
					continue
				}
				x := clonePlan(*p)
				x.Deploys[a.index].Position = c.Position
				x.Deploys[a.index].Direction = c.Direction
				plans = append(plans, x)
			}
		}
		return plans
	}
	return nil
}
