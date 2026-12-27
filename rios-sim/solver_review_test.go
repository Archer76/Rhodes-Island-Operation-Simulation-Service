package main

import (
	"rios-sim/core"
	"testing"
)

func TestReviewRosterTraits(t *testing.T) {
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	rr := &core.RosterRead{}
	for _, id := range []string{"char_376_therex", "char_237_gravel", "char_272_strong", "char_4087_ines", "char_450_necras", "char_4152_morphs", "char_1012_skadi2", "char_1031_slent2", "char_279_excu", "char_4102_threye", "char_4064_mlynar"} {
		rr.Entries = append(rr.Entries, core.RosterEntry{CharID: id, Name: id, Elite: 0, Level: 30, Potential: 1})
	}
	got := map[string]scoredRosterOp{}
	var rows []CandidateRow
	for _, op := range buildRosterCandidatesForMatcher(rr) {
		got[op.entry.CharID] = op
		rows = append(rows, CandidateRow{Operator: op.entry.Name, CharID: op.entry.CharID})
	}
	if len(got) != len(rr.Entries) {
		t.Fatalf("roster %d/%d", len(got), len(rr.Entries))
	}
	for id, seconds := range map[string]float64{"char_376_therex": 200, "char_237_gravel": 18, "char_272_strong": 25, "char_4087_ines": 35} {
		op := got[id]
		if op.redeploy != seconds || op.tags["fast_redeploy"] != (seconds <= 25) {
			t.Errorf("%s: %.1fs %v", id, op.redeploy, op.tags)
		}
	}
	for id, tag := range map[string]string{"char_272_strong": "dp_drain", "char_450_necras": "summon_blocker", "char_4152_morphs": "summon_blocker", "char_1031_slent2": "healer_support", "char_279_excu": "range_aoe", "char_4102_threye": "elemental"} {
		if !got[id].tags[tag] {
			t.Errorf("%s missing %s", id, tag)
		}
	}
	if got["char_1012_skadi2"].tags["arts_dps"] || got["char_1012_skadi2"].tags["anti_air"] {
		t.Error("bard counted as ranged attacker")
	}
	roles := buildOpRoleIndex(rows)
	for _, id := range []string{"char_376_therex", "char_4064_mlynar"} {
		if !roles[id].NoGroundBlockOnSkill {
			t.Errorf("unstable blocker %s", id)
		}
	}
	rr.Entries[1].Potential = 6
	rt := loadOpRespawnTimes(rows, rr)
	if rt["char_237_gravel"] <= 0 || rt["char_237_gravel"] >= 18 {
		t.Errorf("potential not applied: %v", rt)
	}
}

func TestReviewImmunities(t *testing.T) {
	p := StageProfile{TotalEnemies: 10, StunImmuneCount: 9, SleepImmuneCount: 5}
	for desc, want := range map[string]bool{"眩晕": true, "沉睡": true, "冻结": false, "寒冷": false, "浮空和眩晕": false} {
		tags := map[string]bool{}
		markControls(tags, desc)
		if controlsResisted(p, tags) != want {
			t.Errorf("mismatched control: %s", desc)
		}
	}
}

func TestReviewLeakRank(t *testing.T) {
	a := Verdict{Won: true, Life: 1, Leaks: 1, DamageDealt: 100, LeakPaths: []LeakPathRecord{{HP: 65, MaxHP: 100}}}
	b := a
	b.DamageDealt = 80
	b.LeakPaths = []LeakPathRecord{{HP: 2, MaxHP: 100}}
	if !rankOf(&b).better(rankOf(&a)) {
		t.Fatal("lower HP should win")
	}
	b.Won = false
	if singleLeakProgress(&b) != 0 || rankOf(&b).better(rankOf(&a)) {
		t.Fatal("failed run outranked clear")
	}
}

func TestReviewPairedFire(t *testing.T) {
	pos := [2]int{2, 2}
	tank := CandidateRow{Operator: "tank", Skill: 1, Direction: "Right", Position: pos}
	gun := CandidateRow{Operator: "gun", Skill: 1, Direction: "Left", Position: [2]int{1, 1}}
	v := &Verdict{Leaks: 1, Life: 2, LeakEvents: [][3]any{{42.0, "a", 1}}, LeakPaths: []LeakPathRecord{{Name: "a", Time: 42, Cells: [][2]int{pos}}}}
	sd := scoredState{state: []CandidateRow{tank, gun}, v: v}
	roles := map[string]opRoleInfo{"tank": {IsMelee: true, Block: 1}, "gun": {Profession: "SNIPER"}}
	gun.Direction = "Right"
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: gun, coverSet: map[[2]int]bool{pos: true}}}}
	run := func() []tacticalCandidate { return pairedFire(&Stage{LevelID: "x"}, sd, roles, idx, nil, 2, 4) }
	out := run()
	if len(out) != 1 || out[0].state[0].Operator != "gun" || out[0].state[0].Direction != "Right" || sd.state[1].Direction != "Left" {
		t.Fatalf("pair %+v", out)
	}
	v.LeakPaths[0].IsFlying = true
	if len(run()) != 0 {
		t.Error("ground block proposed against air")
	}
}

func TestReviewChooseSquad(t *testing.T) {
	makeResult := func(hp float64) SolveOut {
		v := Verdict{Won: true, Life: 1, Leaks: 1, LeakPaths: []LeakPathRecord{{HP: hp, MaxHP: 100}}}
		return SolveOut{Params: map[string]any{}, Verdict: mustJSON(v), resultKey: rankOf(&v), Evaluated: 3, Covered: SolveStats{Evaluated: 3}}
	}
	a, b := makeResult(90), makeResult(5)
	winner := chooseSquadResult(a, b)
	if winner.Params["alternative_selected"] != true || winner.Evaluated != 6 || winner.Covered.Evaluated != 6 {
		t.Fatal("lost alternative or evaluation counts")
	}
	if chooseSquadResult(b, a).Params["alternative_selected"] != false {
		t.Fatal("regressed")
	}
	if chooseSquadResult(a, SolveOut{resultKey: rankKey{stars: 3}}).Params["alternative_selected"] != false {
		t.Fatal("accepted a missing verdict")
	}
}

func TestRevealPersistsPastBlockerDeath(t *testing.T) {
	pos := [2]int{2, 2}
	tank := CandidateRow{Operator: "guard", Skill: 1, Direction: "Right", Position: pos}
	gun := CandidateRow{Operator: "gun", Skill: 1, Direction: "Left", Position: [2]int{1, 1}}
	v := &Verdict{Leaks: 1, Life: 2, LeakEvents: [][3]any{{60.0, "spy", 1}}, LeakPaths: []LeakPathRecord{{Name: "spy", Time: 60, Cells: [][2]int{pos}, RevealAt: 39, RevealCell: pos, Blocker: "guard"}}, Events: []Event{{Kind: "death", Who: "guard", T: 42}}}
	sd := scoredState{state: []CandidateRow{tank, gun}, v: v}
	roles := map[string]opRoleInfo{"guard": {IsMelee: true, Block: 1}, "gun": {Profession: "SNIPER"}}
	gun.Direction = "Right"
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: gun, coverSet: map[[2]int]bool{pos: true}}}}
	run := func() []tacticalCandidate { return pairedFire(&Stage{LevelID: "x"}, sd, roles, idx, nil, 2, 4) }
	if len(run()) == 0 {
		t.Fatal("ignored early reveal")
	}
	v.LeakPaths[0].Time = 61
	if len(run()) != 0 {
		t.Fatal("reused another spy's evidence")
	}
}

func TestRouteReturns(t *testing.T) {
	a, b, c := [2]int{1, 1}, [2]int{2, 1}, [2]int{3, 1}
	d := core.DeployOrder{Operator: "guard", Position: a, Skill: 2}
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{d}}
	v := &Verdict{Events: []Event{{T: 1, Kind: "deploy", Who: "guard"}, {T: 10, Kind: "death", Who: "guard"}},
		LeakPaths: []LeakPathRecord{
			{Time: 32, Visits: []routeVisit{{b, 29}, {a, 31}}},
			{Time: 42, Visits: []routeVisit{{c, 40}}, Hidden: true},
		}}
	idx := &leakRouteIndex{}
	for _, cell := range [][2]int{a, b, c} {
		idx.entries = append(idx.entries, opLeakCoverEntry{cand: CandidateRow{Operator: "guard", Skill: 2, Position: cell, Direction: "Left"}})
	}
	run := func() []tacticalCandidate {
		return routeReturns(scoredState{plan: &p, v: v}, map[string]opRoleInfo{"guard": {IsMelee: true}}, idx, map[string]float64{"guard": 20}, 4)
	}
	got := run()
	if len(got) != 1 || got[0].plan.Validate() != nil || len(p.Deploys) != 1 {
		t.Fatalf("cooldown/occupancy %v", got)
	}
	ret := got[0].plan.Deploys[1]
	if ret.Position != c || *ret.Time != 39.5 || ret.Skill != 2 {
		t.Fatal(ret)
	}
	p.Deploys = append(p.Deploys, ret)
	v.LeakPaths[0].Visits = []routeVisit{{b, 80}}
	if len(run()) > 0 {
		t.Fatal("scheduled twice")
	}
	v.Events = append(v.Events, Event{Kind: "deploy", Who: "guard", T: 39.5})
	if len(run()) > 0 {
		t.Fatal("already on field")
	}
	v.Events = append(v.Events, Event{Kind: "death", Who: "guard", T: 65})
	if len(run()) > 0 {
		t.Fatal("used first death")
	}
	v.LeakPaths[0].Time = 92
	v.LeakPaths[0].Visits = []routeVisit{{b, 90}}
	if len(run()) != 1 {
		t.Fatal("missing second return")
	}
}

func TestReleaseEscorts(t *testing.T) {
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "guard"}, {Operator: "other", Position: [2]int{1, 0}}}}
	v := &Verdict{TimedOut: true, Life: 1, lastHostile: 101, escortBlockers: []string{"guard", "guard"}, Events: []Event{{Kind: "deploy", Who: "guard"}, {Kind: "deploy", Who: "other"}}}
	sd := scoredState{plan: &p, v: v}
	got := releaseEscorts(sd)
	if len(got) != 2 || len(got[0].plan.Retreats) != 1 || len(got[1].plan.Retreats) != 2 || got[0].plan.Retreats[0].Time <= 101 || len(p.Retreats) != 0 {
		t.Fatal(got)
	}
	v.pendingRebirths = 1
	if len(releaseEscorts(sd)) != 0 {
		t.Fatal("pending rebirth")
	}
}

func TestWindowFireAfterReveal(t *testing.T) {
	a, b := [2]int{2, 1}, [2]int{3, 1}
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "gun", Skill: 1}}}
	v := &Verdict{Events: []Event{{T: 1, Kind: "deploy", Who: "gun"}, {T: 5, Kind: "death", Who: "gun"}},
		LeakPaths: []LeakPathRecord{{Time: 40, RevealAt: 32, Visits: []routeVisit{{a, 28}, {b, 36}}}}}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: CandidateRow{Operator: "gun", Position: [2]int{3, 2}, Skill: 1}, coverSet: map[[2]int]bool{a: true, b: true}}}}
	run := func() []tacticalCandidate {
		return routeReturns(scoredState{plan: &p, v: v}, map[string]opRoleInfo{"gun": {Profession: "SNIPER"}}, idx, map[string]float64{"gun": 20}, 2)
	}
	got := run()
	if len(got) != 1 || *got[0].plan.Deploys[1].Time != 33 {
		t.Fatal(got)
	}
	v.LeakPaths[0].Hidden = true
	if len(run()) != 0 {
		t.Fatal("unrevealed target")
	}
}

func TestFrontVanguards(t *testing.T) {
	seed := scoredState{v: &Verdict{Leaks: 2}, state: []CandidateRow{{Operator: "carry"}}}
	base := []CandidateRow{{Operator: "vg", Position: [2]int{1, 0}}, {Operator: "vg"}}
	roles := map[string]opRoleInfo{"vg": {IsVanguard: true}}
	run := func() []tacticalCandidate { return frontVanguards(&Stage{LevelID: "test"}, seed, base, roles, nil, 2) }
	got := run()
	if len(got) != 1 || got[0].state[0].Operator != "vg" || got[0].plan.Validate() != nil {
		t.Fatal(got)
	}
	seed.v.Life = 1
	if len(run()) != 0 {
		t.Fatal("changed surviving opener")
	}
}

func TestWithoutLateReturns(t *testing.T) {
	t1, t2 := 10.0, 11.0
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "a"}, {Operator: "a", Time: &t1}, {Operator: "a", Time: &t2}}}
	v := &Verdict{Elapsed: 10, Deployed: 2}
	q, ok := withoutLateReturns(p, v)
	if !ok || len(q.Deploys) != 2 || q.Deploys[1].Time != &t1 || len(p.Deploys) != 3 {
		t.Fatal(q)
	}
	p.Deploys[2].Operator = "b"
	if _, ok := withoutLateReturns(p, v); ok {
		t.Fatal("changed squad")
	}
}
