package main

import (
	"rios-sim/core"
	"testing"
)

func TestFlightOpeners(t *testing.T) {
	goal, north, south := [2]int{4, 4}, [2]int{4, 3}, [2]int{4, 5}
	path := [][2]int{{1, 1}, {2, 1}, {2, 2}}
	vg := CandidateRow{Operator: "flag", Position: path[0]}
	block := CandidateRow{Operator: "guard", Position: path[1], Direction: "Down"}
	aa := CandidateRow{Operator: "cross", Position: north, baseCells: [][2]int{goal, north, south}}
	routes := []leakEnemyRoute{{goal: goal, approach: north, isFlying: true, spawnTime: 20, arriveTime: 30}, {goal: goal, approach: south, isFlying: true, spawnTime: 20, arriveTime: 31}}
	idx := &leakRouteIndex{initialCost: 8, byID: map[string][]leakEnemyRoute{"fly": routes}, entries: []opLeakCoverEntry{{cand: block, isMelee: true}, {cand: aa, air: airModes{basic: true}}}}
	roles := map[string]opRoleInfo{"flag": {IsFlagBearer: true, DeployCost: 8}, "guard": {Block: 2, Burst: true}}
	pool := []scoredState{{state: []CandidateRow{vg}, v: &Verdict{Deployed: 1, LeakPaths: []LeakPathRecord{{Cells: path}}}}}
	check := func(want int) {
		t.Helper()
		got := flightOpeners(pool, idx, roles)
		if len(got) != want || want > 0 && (got[0][0].Operator != "flag" || got[0][1].Operator != "guard" || got[0][2].Operator != "cross") {
			t.Fatalf("unexpected opening %v", got)
		}
	}
	check(1)
	idx.initialCost--
	check(0)
	idx.initialCost++
	routes[1].spawnTime++
	check(0)
	routes[1].spawnTime--
	routes[1].approach = north
	check(0)
	routes[1].approach = south
	idx.entries[0].cand.Direction = "Left"
	check(0)
	idx.entries[0].cand.Direction = "Down"
	idx.entries[1].air.basic = false
	check(0)
	idx.entries[1].air.basic = true
	idx.entries[1].cand.baseCells = aa.baseCells[:2]
	check(0)
}

func TestFlightBeamDiversity(t *testing.T) {
	seed := func(name string, at float64) scoredState {
		return scoredState{state: []CandidateRow{{Operator: name}}, v: &Verdict{Leaks: 1, LeakEvents: [][3]any{{at, "unit", 1}}}}
	}
	pool := []scoredState{seed("a", 15), seed("b", 30), seed("b", 35), seed("c", 25)}
	got := flightBeam(pool, 2)
	if len(got) != 2 || got[0].v != pool[2].v || got[1].v != pool[3].v {
		t.Fatal("expected distinct lineups with latest breaches")
	}
}

func TestLinkedDefenseRank(t *testing.T) {
	v := &Verdict{Elapsed: 90, Leaks: 1, LeakEvents: [][3]any{{89.5, "unit", 3}}, bossTargets: map[int]*bossTargetProgress{1: {conditionalRebirth: true}}}
	later := *v
	later.Elapsed = 165
	later.Leaks = 3
	later.LeakEvents = [][3]any{{120., "small", 1}, {130., "small", 1}, {165., "small", 1}}
	if !rankOf(&later).better(rankOf(v)) {
		t.Fatal("early fatal leak beat sustained defense")
	}
	v.Leaks = 0
	v.LeakEvents = nil
	v.Elapsed = 400
	if !rankOf(v).better(rankOf(&later)) {
		t.Fatal("lost clean timeout")
	}
}

func TestReturnRepairs(t *testing.T) {
	at := 90.
	d := core.DeployOrder{Operator: "carry", Skill: 2, Direction: "Up"}
	p := &core.PlayPlan{Deploys: []core.DeployOrder{d, d}}
	p.Deploys[1].Time = &at
	v := &Verdict{Deployed: 2, Leaks: 1, LeakPaths: []LeakPathRecord{{Time: 95, Cells: [][2]int{{1, 1}}}}, Events: []Event{{Kind: "deploy", Who: "carry", T: 1}, {Kind: "death", Who: "carry", T: 60}, {Kind: "deploy", Who: "carry", T: 90}}}
	cd := map[string]float64{"carry": 30}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "carry", Skill: 2, Position: [2]int{1, 2}, Direction: "Left"}}}}
	turns := returnRepairs(p, v, idx, cd, true)
	if len(turns) != 3 || turns[0].Deploys[0].Direction != "Up" {
		t.Fatal("wrong turn")
	}
	got := returnRepairs(p, v, idx, cd, false)
	if len(got) != 2 || len(got[0].Retreats) != 1 || *got[0].Deploys[1].Time != 85 || got[0].Retreats[0].Time != 54.5 || got[0].Deploys[1].Position != [2]int{1, 2} || *p.Deploys[1].Time != 90 || len(p.Retreats) != 0 {
		t.Fatal("timed return did not preserve cooldown or mutated original")
	}
	v.Deployed = 1
	if len(returnRepairs(p, v, idx, cd, false)) > 0 {
		t.Fatal("pending return moved")
	}
}

func TestBestPostPlanProtectsDefense(t *testing.T) {
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "unit", Direction: "Up"}}}
	v := &Verdict{Deployed: 1}
	var options []core.PlayPlan
	for _, dir := range []string{"Right", "Down", "Left", "Left"} {
		x := clonePlan(p)
		x.Deploys[0].Direction = dir
		options = append(options, x)
	}
	stats := &SolveStats{}
	best, _ := bestPostPlan(&p, v, options, map[string]bool{}, stats, func(x core.PlayPlan) postEvaluation {
		r := &Verdict{Deployed: 1, Kills: 5}
		switch x.Deploys[0].Direction {
		case "Right":
			r.Won = true
			r.Leaks = 1
		case "Down":
			r.Won = true
			r.Deployed = 0
		}
		return postEvaluation{v: r}
	})
	if stats.Evaluated != 3 || best.Deploys[0].Direction != "Left" {
		t.Fatal("duplicate, missed deployment or leak accepted")
	}
}

func TestPrimaryReturns(t *testing.T) {
	end := 170.
	cell := [2]int{4, 1}
	w := VulnerabilityWindow{Open: 120, Close: &end, Cell: cell}
	p := &core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "medic", Skill: 2, Direction: "Right"}}}
	v := &Verdict{Elapsed: 200, Deployed: 1, Events: []Event{{Kind: "deploy", Who: "medic", T: 2}, {Kind: "death", Who: "medic", T: 40}}, bossTargets: map[int]*bossTargetProgress{0: {onHitCounter: true}}, VulnerabilityWindows: []VulnerabilityWindow{w}}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "medic", Skill: 2, Direction: "Left"}, coverSet: map[[2]int]bool{cell: true}}}}
	cd := map[string]float64{"medic": 75}
	got := primaryReturns(p, v, idx, cd)
	if len(got) != 2 || *got[0].Deploys[1].Time != 120 || *got[1].Deploys[1].Time != 116 || got[0].Deploys[1].Skill != 2 {
		t.Fatal("missing equipped loadout or cooldown")
	}
	cd["medic"] = 130
	if len(primaryReturns(p, v, idx, cd)) != 0 {
		t.Fatal("cooldown extends past window")
	}
	cd["medic"] = 75
	idx.entries[0].cand.Skill = 1
	if len(primaryReturns(p, v, idx, cd)) != 0 {
		t.Fatal("returned on different skill")
	}
}

func TestPreferFlightMatch(t *testing.T) {
	m := SquadMatchResult{OpenerPolicy: OpenerDoubleVanguard, Profile: StageProfile{FlyingCount: 4, BossProfiles: []BossTargetProfile{{HasLinkedRebirth: true}}}}
	if !preferFlightMatch(m) {
		t.Fatal("missed linked aerial pressure")
	}
	m.Profile.FlyingCount = 0
	if preferFlightMatch(m) {
		t.Fatal("ground-only profile changed")
	}
	m.Profile.FlyingCount = 4
	m.Profile.BossProfiles = nil
	if preferFlightMatch(m) {
		t.Fatal("ordinary profile changed")
	}
}
