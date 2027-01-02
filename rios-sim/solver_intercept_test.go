package main

import (
	"rios-sim/core"
	"testing"
)

func TestCrossingDropsPreserveOpenerAndReleaseSharedTile(t *testing.T) {
	opener, crossing, gap := [2]int{2, 3}, [2]int{3, 3}, [2]int{4, 3}
	base := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "front", Position: opener}, {Operator: "late", Position: crossing}}}
	path := LeakPathRecord{Time: 18.93, Visits: []routeVisit{{Cell: gap}, {Cell: opener}, {Cell: crossing}, {Cell: gap}}}
	drops := []core.DeployOrder{{Operator: "reserve", Skill: 2, AutoSkill: true}}
	got := crossingDrops(base, path, [][2]int{opener, crossing}, drops)
	if len(got) != 1 {
		t.Fatalf("expected one legal crossing, got %d", len(got))
	}
	p := got[0]
	if len(p.Deploys) != 3 || p.Deploys[0] != base.Deploys[0] || p.Deploys[2] != base.Deploys[1] || p.Deploys[1].Position != crossing || p.Deploys[1].Direction != "Left" || p.Deploys[1].Skill != 2 {
		t.Fatalf("bad insertion %+v", p.Deploys)
	}
	if len(p.Retreats) != 1 || p.Retreats[0].Operator != "reserve" || p.Retreats[0].Time != 19 {
		t.Fatalf("bad release %+v", p.Retreats)
	}
	if len(base.Retreats) != 0 || len(base.Deploys) != 2 || drops[0].Direction != "" {
		t.Fatal("mutated input")
	}
}

func TestPrimaryOpeningMovesUseObservedWindow(t *testing.T) {
	end := 85.0
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "carry", Skill: 2}}}
	v := &Verdict{Elapsed: 200, Events: []Event{{Kind: "deploy", Who: "carry", T: 25}}, bossTargets: map[int]*bossTargetProgress{1: {conditionalRebirth: true}, 2: {windowBoxes: map[int]bossHitbox{1: {x: 5, y: 3, halfW: 1}}}}, VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 1, Open: 30, Close: &end}, {EnemyIndex: 2, Occurrence: 1, Open: 45, Close: &end}}}
	e := opLeakCoverEntry{cand: CandidateRow{Operator: "carry", Skill: 2, Position: [2]int{3, 3}, Direction: "Right"}, coverSet: map[[2]int]bool{{4, 3}: true}}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{e, e, e}}
	idx.entries[1].isMelee = true
	idx.entries[2].cand.Skill++
	got := primaryOpeningMoves(&p, v, idx)
	if len(got) != 1 || got[0].Deploys[0].Position != e.cand.Position || got[0].Deploys[0].Direction != "Right" || p.Deploys[0].Direction != "" {
		t.Fatalf("wrong move %+v", got)
	}
	v.Leaks = 1
	if len(primaryOpeningMoves(&p, v, idx)) != 0 {
		t.Fatal("must first repair the leak")
	}
	v.Leaks = 0
	v.Events[0].T = end
	if len(primaryOpeningMoves(&p, v, idx)) != 0 {
		t.Fatal("deployment missed window")
	}
}

func TestAutomaticDefenseKeepsUniqueLineupAndReservesSlot(t *testing.T) {
	at := 90.0
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "first"}, {Operator: "late"}, {Operator: "first", Time: &at}}, Retreats: []core.RetreatOrder{{Operator: "first", Time: 20}}}
	v := &Verdict{Events: []Event{{Kind: "deploy", Who: "first", T: 2}}}
	base, ok := automaticDefense(&p, v, 15, 3, 0)
	if !ok || len(base.Deploys) != 2 || len(base.Retreats) != 0 || len(p.Deploys) != 3 || len(p.Retreats) != 1 {
		t.Fatalf("unexpected rebuild %+v", base)
	}
	for _, bounds := range [][3]int{{15, 2, 0}, {15, 3, 2}, {2, 3, 0}} {
		if _, ok := automaticDefense(&p, v, float64(bounds[0]), bounds[1], bounds[2]); ok {
			t.Fatalf("ignored bounds %v", bounds)
		}
	}
	p.Deploys[2].Operator = "unique"
	if _, ok := automaticDefense(&p, v, 15, 4, 0); ok {
		t.Fatal("removed a unique timed operator")
	}
}
