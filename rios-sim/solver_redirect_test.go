package main

import (
	"context"
	"testing"

	"rios-sim/core"
)

func TestRedirectDropsVisitWindow(t *testing.T) {
	late := 17.0
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{
		{Operator: "guard", Position: [2]int{0, 0}},
		{Operator: "ranged", Position: [2]int{1, 0}},
		{Operator: "guard", Position: [2]int{2, 0}, Time: &late},
	}}
	cell := [2]int{3, 0}
	legal := [][2]int{{0, 0}, {1, 0}, cell}
	roles := map[string]opRoleInfo{"guard": {IsMelee: true}}
	v := Verdict{Elapsed: 30, Leaks: 1, Deployed: 3,
		Events: []Event{{Kind: "deploy", Who: "guard", T: 4}, {Kind: "deploy", Who: "ranged", T: 5}, {Kind: "deploy", Who: "guard", T: late}},
		LeakPaths: []LeakPathRecord{{Time: 20, Hidden: true, Visits: []routeVisit{
			{Cell: [2]int{0, 0}, At: 5}, {Cell: cell, At: 8}, {Cell: [2]int{1, 0}, At: 16}, {Cell: [2]int{4, 0}, At: 18},
		}}},
	}
	before := planCacheSignature(p)
	got := redirectDrops(&p, &v, legal, roles)
	if len(got) != len(SearchDirections) {
		t.Fatalf("got %d candidates", len(got))
	}
	for i, c := range got {
		if c.Validate() != nil || c.Deploys[0].Position != cell || c.Deploys[0].Direction != SearchDirections[i] || c.Deploys[2] != p.Deploys[2] {
			t.Fatalf("bad move %+v", c)
		}
	}
	if planCacheSignature(p) != before {
		t.Fatal("mutated seed")
	}
	for _, change := range []func(*Verdict){
		func(w *Verdict) { w.Leaks++ },
		func(w *Verdict) { w.CivilianLosses = []CivilianLoss{{}} },
		func(w *Verdict) { w.Deployed-- },
		func(w *Verdict) { w.Elapsed = w.LeakPaths[0].Time },
		func(w *Verdict) { w.LeakPaths[0].IsFlying = true },
	} {
		w := v
		change(&w)
		if len(redirectDrops(&p, &w, legal, roles)) != 0 {
			t.Fatal("ineligible seed")
		}
	}
}

func testPostEval(eval func(core.PlayPlan) *Verdict) func(core.PlayPlan) postEvaluation {
	return func(p core.PlayPlan) postEvaluation { return postEvaluation{v: eval(p)} }
}

func TestRefineSingleLeakFeedback(t *testing.T) {
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "guard"}}}
	a, b := [2]int{1, 0}, [2]int{2, 0}
	roles := map[string]opRoleInfo{"guard": {IsMelee: true}}
	replay := func(cell [2]int, kills int) *Verdict {
		return &Verdict{Won: true, Life: 1, Elapsed: 40, Kills: kills, Deployed: 1, Leaks: 1,
			Events:    []Event{{Kind: "deploy", Who: "guard"}},
			LeakPaths: []LeakPathRecord{{Time: 20, Visits: []routeVisit{{Cell: cell, At: 10}}}}}
	}
	seed := replay(a, 1)
	var stats SolveStats
	best, v, n := refineSingleLeak(&p, seed, [][2]int{a, b}, roles, 1, 1, &stats, testPostEval(func(c core.PlayPlan) *Verdict {
		d := c.Deploys[0]
		if d.Position == a {
			return replay(b, 2)
		}
		return &Verdict{Won: true, Life: 2, Deployed: 1}
	}))
	if stats.Evaluated != n || stats.Stars3 != len(SearchDirections) {
		t.Fatalf("stats=%+v", stats)
	}
	if n != 2*len(SearchDirections) || starsOf(v) != 3 || best.Deploys[0].Position != b || best.Deploys[0].Direction != SearchDirections[0] {
		t.Fatalf("unstable or missed repair %d %+v", n, best)
	}
	for _, bad := range []*Verdict{nil, {Won: true}, {Won: true, Deployed: 1, CostDenied: [][4]any{{}}}, {Won: true, Deployed: 1, DeployRejected: [][3]any{{}}}, {Won: true, Deployed: 1, Life: 2, CivilianLosses: []CivilianLoss{{}}}, seed} {
		got, _, _ := refineSingleLeak(&p, seed, [][2]int{a}, roles, 1, 1, &SolveStats{}, testPostEval(func(core.PlayPlan) *Verdict { return bad }))
		if got != &p {
			t.Fatal("accepted incomplete, rejected or tied replay")
		}
	}
}

func TestHiddenLeakVacancy(t *testing.T) {
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{
		{Operator: "first", Position: [2]int{1, 1}, Direction: "Up"},
		{Operator: "support", Position: [2]int{2, 1}},
		{Operator: "reserve", Position: [2]int{3, 1}},
	}, Retreats: []core.RetreatOrder{{Operator: "first", Time: 25}}}
	roles := map[string]opRoleInfo{"first": {IsMelee: true}, "reserve": {IsMelee: true}}
	crossing := [2]int{1, 2}
	seed := &Verdict{Won: true, Life: 1, Elapsed: 40, Leaks: 1, Deployed: 3,
		Events:    []Event{{Kind: "deploy", Who: "first", T: 1}, {Kind: "deploy", Who: "reserve", T: 26}},
		LeakPaths: []LeakPathRecord{{Time: 10, Hidden: true, Visits: []routeVisit{{Cell: crossing, At: 5}}}}}
	// A later leak can be a useful intermediate even when the score ties.
	eval := func(c core.PlayPlan) *Verdict {
		if len(c.Deploys) == 2 && len(c.Retreats) == 0 && c.Deploys[0].Position == crossing && c.Deploys[1].Operator == "reserve" && c.Deploys[1].Position == p.Deploys[0].Position && c.Deploys[1].Direction == "Up" {
			return &Verdict{Won: true, Life: 2, Deployed: 2}
		}
		w := *seed
		w.LeakPaths = []LeakPathRecord{{Time: 20}}
		return &w
	}
	got, v, _ := refineSingleLeak(&p, seed, [][2]int{crossing}, roles, 2, 1, &SolveStats{}, testPostEval(eval))
	if starsOf(v) != 3 || got.Validate() != nil || len(p.Retreats) != 1 || len(p.Deploys) != 3 {
		t.Fatal("missed static coverage or mutated seed")
	}
	moved := clonePlan(p)
	moved.Deploys[0].Position = crossing
	if len(coverVacancy(&p, &moved, roles, 2, 3)) != 0 {
		t.Fatal("ignored minimum size")
	}
	p.Skills = []core.SkillOrder{{Operator: "reserve"}}
	if len(coverVacancy(&p, &moved, roles, 2, 1)) != 0 {
		t.Fatal("discarded skill schedule")
	}
	p.Skills = nil
	at := 3.0
	p.Deploys[1].Time = &at
	if len(coverVacancy(&p, &moved, roles, 2, 1)) != 0 {
		t.Fatal("reordered timed drop")
	}
}

func TestPlanCacheSignatureActions(t *testing.T) {
	base := planCacheSignature(core.PlayPlan{})
	entity := planCacheSignature(core.PlayPlan{EntityDeploys: []core.EntityDeployOrder{{Owner: "a", Time: 1}}})
	stop := planCacheSignature(core.PlayPlan{SkillStops: []core.SkillStopOrder{{Operator: "a", Time: 1}}})
	if base == entity || base == stop || entity == stop {
		t.Fatal("action signature collision")
	}
}
func TestExtractVerdictFactsRedeploy(t *testing.T) {
	for _, exit := range []string{"death", "retreat"} {
		f := extractVerdictFacts(&Verdict{Events: []Event{{Kind: "deploy", Who: "guard", T: 0}, {Kind: exit, Who: "guard", T: 10}, {Kind: "deploy", Who: "guard (return)", T: 80}}})
		first, ok := f.firstDeployTime["guard"]
		if !ok || first != 0 || f.lastDeployTime["guard"] != 80 || len(f.deathTime) != 0 {
			t.Fatalf("%s: %+v", exit, f)
		}
	}
}

func TestRefineSingleLeakSharedInputs(t *testing.T) {
	const level = "1-7"
	st, err := LoadStage(level)
	if err != nil {
		t.Fatal(err)
	}
	inputs := newBuildInputs(level, "", "")
	p := core.PlayPlan{Stage: level, Deploys: []core.DeployOrder{{Operator: "芬", Direction: "Right", Elite: new(1), Level: new(55), Skill: 1}}}
	spots := st.Map.MeleeSpots()
	var visits []routeVisit
	for _, cell := range spots {
		if cell != ([2]int{}) {
			visits = append(visits, routeVisit{Cell: cell, At: 10})
			if len(visits) == 2 {
				break
			}
		}
	}
	seed := &Verdict{Won: true, Life: 1, Elapsed: 40, Deployed: 1, Leaks: 1, Events: []Event{{Kind: "deploy", Who: "芬"}}, LeakPaths: []LeakPathRecord{{Time: 20, Visits: visits}}}
	var stats SolveStats
	_, _, n := refineSingleLeak(&p, seed, spots, map[string]opRoleInfo{"芬": {IsMelee: true}}, 1, 1, &stats, func(p core.PlayPlan) postEvaluation {
		_, v, why, err := evalPlanWithInputsContext(context.Background(), level, "", SolveQuery{}, st, p, inputs)
		if err != nil {
			t.Errorf("eval %s: %v", why, err)
		}
		return postEvaluation{v: v, why: why, err: err}
	})
	if n < 2 || stats.Evaluated != n {
		t.Fatalf("evaluated=%d stats=%+v", n, stats)
	}
}
