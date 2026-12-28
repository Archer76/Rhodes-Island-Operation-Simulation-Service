package main

import (
	"testing"

	"rios-sim/core"
)

func TestSolverOpeningGap(t *testing.T) {
	start, turn, goal := [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}
	sd := scoredState{
		state: []CandidateRow{{Operator: "caster", Position: start, Direction: "Right"}, {Operator: "guard", Position: goal, Direction: "Left"}},
		v: &Verdict{Won: true, Life: 1, Leaks: 1, Events: []Event{{Kind: "deploy", Who: "caster", T: 3}, {Kind: "deploy", Who: "guard", T: 21}},
			LeakPaths: []LeakPathRecord{{Time: 16, Visits: []routeVisit{{start, 6}, {turn, 10}, {goal, 13}}}}},
	}
	roles := map[string]opRoleInfo{"flag": {IsMelee: true, Block: 1, IsVanguard: true, IsFlagBearer: true, NoGroundBlockOnSkill: true, DeployCost: 9},
		"expensive": {IsMelee: true, Block: 3, DeployCost: 20}, "unstable": {IsMelee: true, Block: 1, NoGroundBlockOnSkill: true, DeployCost: 8}}
	idx := &leakRouteIndex{costIncreaseTime: 1, initialMaxCost: 30}
	for _, name := range []string{"flag", "expensive", "unstable", "guard"} {
		for _, pos := range [][2]int{start, turn, goal} {
			idx.entries = append(idx.entries, opLeakCoverEntry{cand: CandidateRow{Operator: name, Position: pos, Direction: "Left"}})
		}
	}
	run := func() []CandidateRow { return openingGap(sd, roles, idx) }
	if got := run(); len(got) != 1 || got[0].Position != turn || got[0].Operator != "flag" {
		t.Fatalf("gap candidates %+v", got)
	}
	pool := lnsBatch{minOps: 1, maxOps: 3, limit: 1, seen: map[string]bool{}}
	pool.addSeed(&Stage{LevelID: "test"}, sd, nil, nil, roles, nil, nil, idx, nil, nil, false)
	if len(pool.items) != 1 || len(pool.items[0].state) != 3 || pool.items[0].state[0].Operator != "caster" || pool.items[0].state[1].Operator != "flag" {
		t.Fatal("lost opener or insertion")
	}
	idx.initialMaxCost = 8
	if len(run()) != 0 {
		t.Fatal("over DP cap")
	}
	idx.initialMaxCost = 30
	sd.v.LeakPaths[0].IsFlying = true
	if len(run()) != 0 {
		t.Fatal("cannot block air")
	}
	sd.v.LeakPaths[0].IsFlying = false
	sd.v.Events[1].T = 10
	if len(run()) != 0 {
		t.Fatal("second deployment already in time")
	}
	sd.v.Events[0].T = 0
	sd.v.Events[1].T = 21
	roles["caster"] = opRoleInfo{DeployCost: 12}
	idx.initialCost = 20
	idx.costIncreaseTime = 2
	if len(run()) != 1 {
		t.Fatal("unused initial DP lost")
	}
}

func TestSquadWaveClear(t *testing.T) {
	for _, tc := range []struct {
		tags []string
		want bool
	}{
		{[]string{"core_carry", "range_aoe"}, true}, {[]string{"multi_target", "core_carry"}, true},
		{[]string{"tank", "range_aoe"}, false}, {[]string{"core_carry", "block_aoe"}, false},
	} {
		if (SquadPick{Tags: tc.tags}).waveClear() != tc.want {
			t.Errorf("tags %v", tc.tags)
		}
	}
}

func TestSolverWaveRepairs(t *testing.T) {
	st := &Stage{LevelID: "test"}
	cell := [2]int{7, 0}
	v := &Verdict{Deployed: 5, Leaks: 2, LeakEvents: [][3]any{{50.0, "a", 1}, {62.0, "b", 1}},
		LeakPaths: []LeakPathRecord{{Visits: []routeVisit{{cell, 9}}}, {Visits: []routeVisit{{cell, 56}}}}}
	sd := scoredState{v: v}
	for i, n := range []string{"dp", "front", "first", "second", "late", "reserve"} {
		sd.state = append(sd.state, CandidateRow{Operator: n, Position: [2]int{i, 0}, Direction: "Left", Skill: 1})
		if i < 5 {
			v.Events = append(v.Events, Event{Kind: "deploy", Who: n, T: float64(i) * 12})
		}
	}
	roles := map[string]opRoleInfo{"dp": {IsVanguard: true}, "first": {WaveClear: true}, "second": {WaveClear: true}, "late": {Profession: "TANK"}, "reserve": {WaveClear: true}}
	idx := &leakRouteIndex{}
	for _, i := range []int{2, 3, 5} {
		for _, pos := range [][2]int{sd.state[1].Position, cell} {
			c := sd.state[i]
			c.Position = pos
			idx.entries = append(idx.entries, opLeakCoverEntry{cand: c, coverSet: map[[2]int]bool{cell: true}})
		}
	}
	var tank, core bool
	moved := map[string]bool{}
	for _, tc := range waveRepairs(st, sd, roles, idx, nil) {
		if tc.state[0].Operator != "dp" || len(tc.state) != len(sd.state) {
			t.Fatal("broke opener or squad size")
		}
		tank = tank || tc.state[1].Operator == "late"
		core = core || tc.state[1].Operator == "reserve"
		for _, c := range tc.state {
			if c.Position == cell {
				moved[c.Operator] = true
			}
			if c.Position == sd.state[1].Position && c.Operator != "front" {
				t.Fatal("occupied tile")
			}
		}
	}
	if !tank || !core || !moved["first"] || !moved["second"] || len(moved) != 2 || sd.state[1].Operator != "front" {
		t.Fatalf("tank %t core %t moved %v", tank, core, moved)
	}
	v.LeakPaths = v.LeakPaths[:1]
	if len(waveRepairs(st, sd, roles, idx, nil)) != 0 {
		t.Fatal("single leak triggered mass repair")
	}
}

func TestSolverEscortProgress(t *testing.T) {
	a := Verdict{Deployed: 4, OperatorDeaths: 3, CivilianLosses: []CivilianLoss{{Time: 8}}, Events: []Event{{Kind: "main_reunion_bsnake_screen_wave", T: 8}}}
	b := a
	b.DamageDealt = 999
	a.OperatorDeaths--
	if !rankOf(&a).better(rankOf(&b)) {
		t.Fatal("survivors lost to damage")
	}
	b.CivilianLosses = []CivilianLoss{{Time: 9}}
	if !rankOf(&b).better(rankOf(&a)) {
		t.Fatal("ignored safe waves")
	}
	a.Events = append(a.Events, Event{Kind: "main_reunion_bsnake_screen_wave", T: 10})
	if !rankOf(&a).better(rankOf(&b)) {
		t.Fatal("ignored total waves")
	}
	a.Leaks = 1
	b.CivilianLosses = nil
	if rankOf(&a).escort != (escortProgress{}) || rankOf(&b).escort != (escortProgress{}) {
		t.Fatal("unrelated fight changed")
	}
}

func TestSolverEscortReturns(t *testing.T) {
	spots := []Tile{{Buildable: "MELEE"}, {Buildable: "MELEE"}, {Buildable: "MELEE"}, {Buildable: "RANGED"}, {Buildable: "MELEE"}}
	st := &Stage{Map: StageMap{Width: len(spots), Height: 1, Tiles: [][]Tile{spots}}}
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "guard", Position: [2]int{2, 0}, Skill: 2}, {Operator: "medic", Position: [2]int{3, 0}, Direction: "Left"}}}
	v := &Verdict{CivilianLosses: []CivilianLoss{{Time: 60, Cell: [2]int{4, 0}}}, Events: []Event{
		{Kind: "deploy", Who: "guard"}, {Kind: "deploy", Who: "medic"}, {Kind: "death", Who: "guard", T: 15},
		{Kind: "main_reunion_bsnake_screen_start", T: 50}, {Kind: "main_reunion_bsnake_screen_wave", T: 52}}}
	sd := scoredState{plan: &p, v: v}
	roles := map[string]opRoleInfo{"guard": {IsMelee: true}}
	cd := map[string]float64{"guard": 35}
	ally := &allyCoveragePool{entries: []allyCoverageEntry{{isMedic: true, cand: CandidateRow{Operator: "medic", Position: [2]int{3, 0}, Direction: "Left"}, coverSet: map[[2]int]bool{{0, 0}: true}}}}
	run := func() []tacticalCandidate { return escortReturns(st, sd, roles, cd, ally) }
	got := run()
	if len(got) != 1 || len(p.Deploys) != 2 {
		t.Fatal("cooldown or plan mutation")
	}
	d := got[0].plan.Deploys[2]
	if *d.Time != 59 || d.Skill != 2 || d.Position != [2]int{0, 0} {
		t.Fatalf("wrong return %+v", d)
	}
	cd["guard"] = 20
	if len(run()) != 2 {
		t.Fatal("missing pre-barrage return")
	}
	p.Deploys = append(p.Deploys, d)
	if len(run()) != 0 {
		t.Fatal("pending order ignored")
	}
	v.Events = append(v.Events, Event{Kind: "deploy", Who: "guard", T: 55})
	if len(run()) != 0 {
		t.Fatal("live operator redeployed")
	}
}

func TestSquadAirWaveBonus(t *testing.T) {
	prof := StageProfile{TotalEnemies: 30, FlyingCount: 10}
	tags := map[string]bool{"ranged": true, "anti_air": true, "multi_target": true}
	multi := airWaveBonus(prof, tags)
	tags["range_aoe"] = true
	if multi <= 0 || airWaveBonus(prof, tags) <= multi {
		t.Fatal("expected air coverage priority")
	}
	for _, tag := range []string{"ranged", "anti_air"} {
		tags[tag] = false
		if airWaveBonus(prof, tags) != 0 {
			t.Errorf("awarded without %s", tag)
		}
		tags[tag] = true
	}
	prof.FlyingCount--
	if airWaveBonus(prof, tags) != 0 || airWaveBonus(StageProfile{}, tags) != 0 {
		t.Fatal("not an air wave")
	}
}

func TestSolverHiddenCrossings(t *testing.T) {
	start, mid, end := [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}
	st := &Stage{LevelID: "test", Map: StageMap{Width: 3, Height: 1, Tiles: [][]Tile{{{Buildable: "MELEE"}, {Buildable: "MELEE"}, {Buildable: "MELEE"}}}}}
	sd := scoredState{state: []CandidateRow{{Operator: "pull", Skill: 1, Direction: "Left", Position: start}, {Operator: "tank", Position: end, Direction: "Right"}},
		v: &Verdict{Won: true, Leaks: 1, Events: []Event{{Kind: "deploy", Who: "pull", T: 10}, {Kind: "deploy", Who: "tank", T: 21}},
			LeakPaths: []LeakPathRecord{{Hidden: true, Time: 30, Visits: []routeVisit{{start, 5}, {mid, 9}, {end, 25}}}}}}
	idx := &leakRouteIndex{costIncreaseTime: 1, initialMaxCost: 15, entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "cheap", Position: mid, Direction: "Up"}}}}
	roles := map[string]opRoleInfo{"pull": {IsMelee: true, Block: 2}, "cheap": {IsMelee: true, IsVanguard: true, Block: 1, DeployCost: 6}}
	skills := map[string][]altSkillChoice{"pull": {{Skill: 2, Mastery: 2, SkillLevel: 9}}}
	run := func() []tacticalCandidate { return hiddenCrossings(st, sd, roles, skills, idx, nil, 3) }
	got := run()
	if len(got) != 2 || got[0].state[0].Position != mid || got[1].state[0].Skill != 2 || got[1].state[0].Mastery != 2 || sd.state[0].Position != start {
		t.Fatalf("downstream blockers %+v", got)
	}
	sd.v.LeakPaths[0].Visits[1].At = 15
	got = run()
	if len(got) != 1 || got[0].state[1].Operator != "cheap" || len(got[0].plan.Deploys) != 3 {
		t.Fatal("wrong reserve timing")
	}
	if len(hiddenCrossings(st, sd, roles, skills, idx, nil, 2)) != 0 {
		t.Fatal("exceeded squad size")
	}
	sd.v.LeakPaths[0].Hidden = false
	if len(run()) != 0 {
		t.Fatal("visible enemy triggered hidden repair")
	}
}

func TestSolverInterceptCoverageStableOrder(t *testing.T) {
	cells := [][2]int{{1, 1}, {1, 2}, {1, 3}, {1, 4}}
	dwell := map[[2]int]float64{}
	cover := map[[2]int]bool{}
	for i, c := range cells {
		dwell[c] = []float64{1, 1e-16, 1e-16, 1e-16}[i]
		cover[c] = true
	}
	idx := &leakRouteIndex{byName: map[string][]leakEnemyRoute{"fly": {{arriveTime: 15, cellDwell: dwell, isFlying: true}}}}
	for _, op := range []string{"a", "b"} {
		idx.entries = append(idx.entries, opLeakCoverEntry{cand: CandidateRow{Operator: op}, coverSet: cover})
	}
	seed := scoredState{v: &Verdict{Leaks: 1, LeakEvents: [][3]any{{15.0, "fly", 1}}}}
	for i := 0; i < 32; i++ {
		got := idx.findInterceptCandidates(seed, nil, nil, nil, "", 1, 2)
		if len(got) != 2 || got[0].Operator != "a" || got[0].Value != got[1].Value {
			t.Fatal("identical coverage was not tied")
		}
	}
}
