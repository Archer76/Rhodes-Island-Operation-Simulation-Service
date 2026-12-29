package main

import (
	"rios-sim/core"
	"testing"
)

func TestCivilianProtection(t *testing.T) {
	for _, id := range []string{"enemy_1313_wdfmr", "enemy_1114_ursciv", "enemy_3001_upeopl", "enemy_3004_speople", "enemy_5061_yrpeop"} {
		t.Run(id, func(t *testing.T) {
			e := newEnemy(SpawnSpec{EnemyID: id, HP: 1000}, 0, [2]float64{}, nil)
			op := &operator{hp: 100, spec: OperatorSpec{BlockCnt: 2, Range: [][2]int{{0, 0}}}}
			if !e.isNeutralAlly() || enemySelectableByOperator(e, selAbility) || op.canBlock(e) {
				t.Fatal("wrong allegiance")
			}
			all := []*enemy{e}
			updateBlocking([]*operator{op}, all)
			UpdateDynamicBlocking([]*operator{op}, all, nil)
			if e.blockedBy != nil || len(op.blocking) > 0 || len(pickTargets(op, all, 1, 0)) > 0 || len(lingPickTargetsInRange(op.spec.Range, nil, all, 1)) > 0 {
				t.Fatal("selected or blocked")
			}
			for _, kind := range []string{"PHYSICAL", "MAGIC", "TRUE", "ELEMENT"} {
				if e.takeTyped(800, kind, op, false) != 0 {
					t.Fatal(kind)
				}
			}
			if e.applyElementDamage(elemSanity, 2000, op, 0) || e.hp != 1000 || e.lastHitBy != nil {
				t.Fatal("friendly damage")
			}
			if e.take(80, nil) != 80 || e.hp != 920 {
				t.Fatal("hostile damage suppressed")
			}
		})
	}
}

func TestCivilianPassesGuard(t *testing.T) {
	spec := deploymentPrimitiveSpec(8)
	addDeploymentPrimitive(spec, "guard", "guard", [2]int{1, 1}, 0, 60)
	spec.Operators[0].BlockCnt = 1
	spec.Operators[0].ATK = 9000
	spec.Operators[0].Range = [][2]int{{1, 1}, {2, 1}}
	spec.Spawns = []SpawnSpec{{EnemyID: "enemy_1313_wdfmr", Name: "escort", HP: 1000, MoveSpeed: 1, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {3, 1}}, Length: 3}}}}
	v, err := runSim(spec)
	if err != nil || !v.Won || v.Deployed != 1 || v.Elapsed > 4 || v.Life != 1 || v.Kills != 0 || v.DamageDealt != 0 || v.Leaks != 0 {
		t.Fatalf("%v %+v", err, v)
	}
}

func TestCivilianViewKeepsSpyAndSpawnOrder(t *testing.T) {
	spy := &enemy{hp: 100, index: 1, disguisedNeutral: true}
	guard := &operator{hp: 100, spec: OperatorSpec{BlockCnt: 1}}
	all := []*enemy{{civilian: true, hp: 100}, spy}
	ctx := &simCtx{enemies: &all}
	if got := ctx.operatorEnemies(); len(got) != 1 || got[0] != spy {
		t.Fatal("spy removed from world")
	}
	updateBlocking([]*operator{guard}, all)
	if spy.blockedBy != guard || enemySelectableByOperator(spy, selAbility) {
		t.Fatal("spy must be blockable while disguised")
	}
	spy.disguisedNeutral = false
	all = append(all, &enemy{index: 2, hp: 100})
	if got := ctx.operatorEnemies(); len(got) != 2 || got[1] != all[2] || !enemySelectableByOperator(spy, selAbility) {
		t.Fatal("reveal or reinforcement lost")
	}
}

func TestGapDropBetweenDeployments(t *testing.T) {
	at := 80.0
	p := core.PlayPlan{Stage: "x", Deploys: []core.DeployOrder{{Operator: "fast", Skill: 1}, {Operator: "fast", Skill: 1, Position: [2]int{1, 1}, Time: &at}}}
	pos := [2]int{2, 1}
	v := &Verdict{Elapsed: 90, Events: []Event{{Kind: "deploy", Who: "fast", T: 1}, {Kind: "death", Who: "fast", T: 10}, {Kind: "deploy", Who: "fast", T: 80}}, LeakPaths: []LeakPathRecord{{Time: 50, Visits: []routeVisit{{pos, 35}}}}}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "fast", Skill: 1, Position: pos, Direction: "Up"}}}}
	run := func() []tacticalCandidate {
		return gapDrops(scoredState{plan: &p, v: v}, idx, map[string]float64{"fast": 20}, map[string]opRoleInfo{"fast": {IsMelee: true}}, 4)
	}
	got := run()
	if len(got) == 0 || len(got[0].plan.Deploys) != 3 || *got[0].plan.Deploys[2].Time != 34.5 || len(p.Deploys) != 2 {
		t.Fatal(got)
	}
	v.Events[1].T = 32
	if len(run()) != 0 {
		t.Fatal("cooldown")
	}
}

func TestReserveFireWindow(t *testing.T) {
	cell := [2]int{2, 2}
	p := core.PlayPlan{Stage: "x", Deploys: []core.DeployOrder{{Operator: "start"}}}
	v := &Verdict{LeakPaths: []LeakPathRecord{{Time: 90, Visits: []routeVisit{{[2]int{1, 2}, 10}, {cell, 40}}}}}
	sd := scoredState{state: []CandidateRow{{Operator: "start"}}, plan: &p, v: v}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "bench", Skill: 2, Position: [2]int{3, 2}, Direction: "Left"}, coverSet: map[[2]int]bool{cell: true}}}}
	rr := &core.RosterRead{Entries: []core.RosterEntry{{Name: "bench"}}}
	got := reserveFire(sd, idx, rr, 2)
	if len(got) == 0 || len(got[0].state) != 2 || *got[0].plan.Deploys[1].Time != 35 || len(sd.plan.Deploys) != 1 {
		t.Fatal(got)
	}
	if len(reserveFire(sd, idx, rr, 1)) != 0 {
		t.Fatal("exceeded squad size")
	}
	v.LeakPaths[0].Hidden = true
	if len(reserveFire(sd, idx, rr, 2)) != 0 {
		t.Fatal("hidden target")
	}
	// Dual-leak medium-duration paths (15-29s) should also emit queued tail candidates.
	v.LeakPaths = []LeakPathRecord{
		{Time: 65, Visits: []routeVisit{{[2]int{0, 2}, 40}, {[2]int{9, 9}, 60}}},
		{Time: 108, Visits: []routeVisit{{[2]int{1, 2}, 88}, {cell, 98}}},
	}
	dual := reserveFire(sd, idx, rr, 2)
	sawTail := false
	for _, tc := range dual {
		if len(tc.plan.Deploys) == 2 && tc.plan.Deploys[1].Time == nil {
			sawTail = true
		}
	}
	if !sawTail {
		t.Fatalf("expected queued tail candidate for second medium-duration leak, got %d", len(dual))
	}
}

func TestReserveFireScoreAndQueue(t *testing.T) {
	a, b := [2]int{1, 0}, [2]int{2, 0}
	p := core.PlayPlan{Stage: "fixture", Deploys: []core.DeployOrder{{Operator: "start"}}}
	v := &Verdict{LeakPaths: []LeakPathRecord{{Time: 60, Visits: []routeVisit{{a, 10}, {b, 20}}}}, Events: []Event{{Kind: "deploy", Who: "start", T: 70}}}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{
		{cand: CandidateRow{Operator: "short", Position: a}, coverSet: map[[2]int]bool{a: true}},
		{cand: CandidateRow{Operator: "long", Position: b}, coverSet: map[[2]int]bool{b: true}},
	}}
	sd := scoredState{plan: &p, v: v, state: []CandidateRow{{Operator: "start"}}}
	for _, n := range []int{2, 4} {
		got := reserveFire(sd, idx, &core.RosterRead{}, 2)
		if len(got) != n {
			t.Fatalf("expected %d, got %d", n, len(got))
		}
		for i, c := range got {
			d := c.plan.Deploys[1]
			if (d.Time == nil) != (i >= 2) || d.Operator != []string{"long", "short"}[i%2] {
				t.Fatalf("drop %d: %+v", i, d)
			}
		}
		v.Events[0].T = 5
	}
}

func TestEscortPrunedTile(t *testing.T) {
	st := &Stage{Map: StageMap{Width: 1, Height: 1, Tiles: [][]Tile{{{Buildable: "MELEE"}}}}}
	late := 125.
	p := core.PlayPlan{Stage: "fixture", Deploys: []core.DeployOrder{{Operator: "tank", Time: &late}}, Skills: []core.SkillOrder{{Operator: "tank", Time: 126, Occurrence: 1}}}
	v := &Verdict{Elapsed: 120, CivilianLosses: []CivilianLoss{{Time: 118, Cell: [2]int{1, 0}}}, Events: []Event{{Kind: "main_reunion_bsnake_screen_start", T: 100}, {Kind: "main_reunion_bsnake_screen_wave", T: 102}}}
	got := escortReturns(st, scoredState{plan: &p, v: v}, map[string]opRoleInfo{"tank": {IsMelee: true}}, nil, nil)
	if len(got) == 0 || len(got[0].plan.Skills) != 0 || len(got[0].plan.Deploys) != 1 || *got[0].plan.Deploys[0].Time >= 118 {
		t.Fatalf("sole tile unavailable: %+v", got)
	}
}

func TestReserveQuota(t *testing.T) {
	for _, support := range []string{"", "assist"} {
		var plans []tacticalCandidate
		for _, name := range []string{"first", "second", "heavy", "assist"} {
			plans = append(plans, tacticalCandidate{state: []CandidateRow{{Operator: name}}})
		}
		prioritizeReserve(plans, 2, support, map[string]opRoleInfo{"heavy": {DeployCost: 30}})
		want := support
		if want == "" {
			want = "heavy"
		}
		if plans[0].state[0].Operator != "first" || plans[1].state[0].Operator != want || plans[2].state[0].Operator != "second" {
			t.Fatalf("unexpected quota order: %+v", plans)
		}
	}
}
