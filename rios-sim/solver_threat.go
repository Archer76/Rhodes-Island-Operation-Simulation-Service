package main

import "math"

// threatHeat is a solver-only estimate. Keep the public arrival index in
// unweighted enemy-seconds, including its original visit ordering.
type threatHeat map[[2]int]float64

func (h threatHeat) score(idx *ArrivalIndex, cells [][2]int) float64 {
	if h == nil {
		return idx.Dwell(cells, negInf(), posInf())
	}
	var sum float64
	for _, p := range cells {
		sum += h[p]
	}
	return sum
}

func solverHeat(in *buildInputs, st *Stage, lib *EnemyLibrary, arr []EnemyArrival) threatHeat {
	if in == nil || !in.weighted {
		return nil
	}
	plans, _, _ := st.RoutePlans()
	// Bound indefinite holds by the projected end of traffic.
	end := 0.0
	for _, a := range arr {
		if friendlyNeutralSpawn(a.EnemyID) {
			continue
		}
		end = math.Max(end, a.Spawn)
		if !math.IsInf(a.ArrivesAt, 1) {
			end = math.Max(end, a.ArrivesAt)
		}
	}
	h := threatHeat{}
	for _, a := range arr {
		if friendlyNeutralSpawn(a.EnemyID) {
			continue
		}
		es, err := StatsForSpawn(lib, st, a.EnemyID, a.Level)
		if err != nil {
			continue
		}
		h.add(a, plans[a.Route], es, math.Max(1, end-a.Spawn))
	}
	return h
}

func (h threatHeat) add(a EnemyArrival, p RoutePlan, es *EnemyStats, horizon float64) {
	if friendlyNeutralSpawn(a.EnemyID) {
		return
	}
	// Compress extreme life penalties so chokepoints remain competitive.
	weight := math.Sqrt(computeEnemyThreat(es)) * (1 + math.Min(1, derefFloat(es.Defense)/1500) + math.Min(1, derefFloat(es.MagicRes)/100))
	var start [2]int
	if len(p.Points) > 0 {
		start = [2]int{int(math.RoundToEven(p.Points[0][0])), int(math.RoundToEven(p.Points[0][1]))}
	} else if len(a.Visits) > 0 {
		start = a.Visits[0].Cell
	} else {
		return
	}
	if a.Speed <= 0 && !a.Vanished {
		h[start] += horizon * weight
		return
	}
	for _, v := range a.Visits {
		h[v.Cell] += v.Dwell() * weight
	}
	// Arrival visits fold checkpoint waits into the preceding walk. A
	// leading wait has no preceding visit and needs its own contribution.
	if !p.HasLegs() && len(a.Visits) == 0 {
		h[start] += p.Wait * weight
	}
	for _, leg := range p.Legs {
		if leg.Kind != "wait" {
			break
		}
		h[start] += leg.Seconds * weight
	}
}

// Occurrence distinguishes repeated openings in the same phase of a spawn.
// A nil close means the gate remained open at the observation horizon.
type VulnerabilityWindow struct {
	EnemyID    string   `json:"enemy_id"`
	EnemyIndex int      `json:"enemy_index"`
	Phase      int      `json:"phase,omitempty"`
	Occurrence int      `json:"occurrence"`
	Cell       [2]int   `json:"cell"`
	Open       float64  `json:"open"`
	Close      *float64 `json:"close,omitempty"`
}

func closeWindow(e *enemy, t float64, v *Verdict) {
	if e.openWindow != 0 {
		v.VulnerabilityWindows[e.openWindow-1].Close = &t
		e.openWindow = 0
	}
}

// Sample the effective selection and damage gates immediately before skills.
func observeWindow(e *enemy, t float64, v *Verdict) {
	protected := !e.alive() || e.leaked || e.offMap || e.invincible || e.clemntCarried || t < e.invincibleUntil || e.isSleeping() || !enemySelectableByOperator(e, selAbility)
	if protected {
		closeWindow(e, t, v)
	} else if e.protected {
		e.windowPhase++
		v.VulnerabilityWindows = append(v.VulnerabilityWindows, VulnerabilityWindow{
			EnemyID: e.spec.EnemyID, EnemyIndex: e.index, Phase: e.bossPhase(), Occurrence: e.windowPhase, Cell: cellOf(e.position), Open: t,
		})
		e.openWindow = len(v.VulnerabilityWindows)
		// Retain the existing wire projection for time-only clients.
		if len(v.VulnerableAt) == 0 || v.VulnerableAt[len(v.VulnerableAt)-1] != t {
			v.VulnerableAt = append(v.VulnerableAt, t)
		}
	}
	e.protected = protected
}

func (v *Verdict) openingTimes() []float64 {
	if len(v.VulnerabilityWindows) == 0 {
		return v.VulnerableAt
	}
	var times []float64
	for _, w := range v.VulnerabilityWindows {
		if len(times) == 0 || times[len(times)-1] != w.Open {
			times = append(times, w.Open)
		}
	}
	return times
}

func hubScore(seed scoredState, cover map[[2]int]bool, roles map[string]opRoleInfo, dying map[[2]int]bool) float64 {
	if roles == nil {
		return 0
	}
	score := 0.
	count := 0
	for _, c := range seed.state {
		if !cover[c.Position] {
			continue
		}
		r := roles[c.Operator]
		score += 1 + math.Min(3, seed.v.pressure[c.Operator])
		if dying[c.Position] {
			score += 3
		}
		if r.Block >= 2 || r.WaveClear || (!r.IsSupport && !r.IsVanguard) {
			score += 2
			count++
		}
	}
	return score + float64(count*(count-1))/2
}
