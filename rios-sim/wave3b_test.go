package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

func TestWave3BLoadouts(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skip(err)
	}
	e := core.RosterEntry{Name: "逻各斯", CharID: logosCharID, Elite: 2, Level: 90, Potential: 1, Mastery: map[string]int{"skchr_logos_3": 3}}
	rr := &core.RosterRead{Entries: []core.RosterEntry{e}}
	q := SolveQuery{Operators: []string{e.Name}}
	base := []CandidateRow{{Operator: e.Name, CharID: e.CharID, Skill: 1, SkillLevel: 7}}
	r := resolvedRoles(base, rr, q)[e.Name]
	d := planFromState("test", base, rr).Deploys[0]
	r.equipInterceptor(&d)
	if d.Skill != 3 || d.Mastery != 3 || d.SkillLevel == nil || *d.SkillLevel != 10 || r.ProjectileInterceptChargeSec != 15 {
		t.Fatal(d, r)
	}
	if _, err := BuildDeployRows(core.PlayPlan{Stage: st.LevelID, Deploys: []core.DeployOrder{d}}, *rr, st); err != nil {
		t.Fatal(err)
	}
	q.Skills = map[string][2]int{e.Name: {1, 0}}
	if resolvedRoles(base, rr, q)[e.Name].ProjectileIntercept || len(searchLoadouts(q, rr)[e.Name]) != 1 {
		t.Fatal("S1 lock bypassed")
	}
	q.Skills = nil
	rr.Entries[0].Elite = 1
	if resolvedRoles(base, rr, q)[e.Name].ProjectileIntercept {
		t.Fatal("E1 S3")
	}
	rr.Entries[0] = e
	q.supported = map[string][]int{e.Name: {3}}
	if got := searchLoadouts(q, rr)[e.Name]; len(got) != 1 || got[0].Skill != 3 {
		t.Fatal(got)
	}
}

func TestWave3BGlobalAndFinite(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skip(err)
	}
	e := core.RosterEntry{Name: "澄闪", CharID: "char_377_gdglow", Elite: 2, Level: 90, Mastery: map[string]int{"skchr_gdglow_3": 3}}
	rr := &core.RosterRead{Entries: []core.RosterEntry{e, {Name: "望", CharID: wangCharID, Elite: 2, Level: 90}}}
	names := []string{e.Name, "望"}
	got := injectSafeCornerCandidatesForGlobalCarries(st, nil, rr, names)
	if len(got) == 0 {
		t.Fatal("missing unrestricted skill")
	}
	for _, c := range got {
		if c.Operator != e.Name || c.SkillLevel != 10 || c.Mastery != 3 {
			t.Fatal(c)
		}
	}
	if got := injectSafeCornerCandidatesForGlobalCarries(st, nil, rr, names, SolveQuery{Skills: map[string][2]int{e.Name: {1, 0}}}); len(got) > 0 {
		t.Fatal(got)
	}
}

func TestWave3BSeparateRanges(t *testing.T) {
	c := CandidateRow{Direction: "Right"}
	r := loadoutRanges{basic: []Cell{{0, 0}}, active: []Cell{{3, 0}}}
	idx := NewArrivalIndex([]EnemyArrival{{Visits: []Visit{{Cell: [2]int{3, 0}, Exit: 2}}}})
	r.score(&c, idx, nil, 11)
	if c.baseDwell != 0 || c.Dwell != 2 || c.Value != 22 || len(c.Cells) != 1 || c.Cells[0] != [2]int{3, 0} {
		t.Fatal(c)
	}
	r.basic, r.active = r.active, r.basic
	r.score(&c, idx, nil, 11)
	if c.activeDwell != 0 || c.baseDwell != 2 || slices.Contains(c.activeCells, [2]int{3, 0}) {
		t.Fatal(c)
	}
}

func TestWave3BProbeAndGapCache(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skip(err)
	}
	e := core.RosterEntry{Name: "黍", CharID: "char_2025_shu", Elite: 2, Level: 90}
	if rosterOpHasSupportedSkill(e, 3, &Stage{}) || !rosterOpHasSupportedSkill(e, 3, st) {
		t.Fatal("placement probe")
	}
	module := "uniequip_002_myrrh"
	entry := core.RosterEntry{Name: "末药", CharID: "char_117_myrrh", Elite: 2, Level: 70, Module: &module, ModuleLevel: 3, Potential: 1}
	rows, err := BuildDeployRows(core.PlayPlan{Deploys: []core.DeployOrder{{Operator: entry.Name, Skill: 1, Direction: "Right", Position: st.Map.RangedSpots()[0], AutoSkill: true}}}, core.RosterRead{Entries: []core.RosterEntry{entry}}, st)
	if err != nil {
		t.Fatal(err)
	}
	in := newBuildInputs(st.LevelID, "", "")
	for _, i := range []int{0, 3, 0} {
		row := rows[0]
		row.PlanIdx = i
		op, err := buildOperatorOutWithInputs(row, map[string]int{}, "range", in)
		if err != nil || len(op.Placeholders) == 0 {
			t.Fatal(err, op.Placeholders)
		}
		for _, g := range op.Placeholders {
			if g.Instance != i {
				t.Fatal(g)
			}
		}
	}
}

func TestWave3BSquadAndIdentity(t *testing.T) {
	a := CandidateRow{Operator: "a", Direction: "Left", Skill: 1}
	b := CandidateRow{Operator: "b", Direction: "Right", Position: [2]int{1, 0}}
	c := CandidateRow{Operator: "c", Direction: "Right", Position: [2]int{2, 0}}
	rows := []CandidateRow{a, b, c}
	key := stateOrderAwareDedupeKey(rows)
	if key == stateOrderAwareDedupeKey([]CandidateRow{a, c, b}) {
		t.Fatal("order collapsed")
	}
	a.Direction = "Up"
	if key == stateOrderAwareDedupeKey([]CandidateRow{a, b, c}) {
		t.Fatal("direction collapsed")
	}
	p := planFromState("test", rows, nil)
	batch := lnsBatch{minOps: 2, maxOps: 2, limit: 3, seen: map[string]bool{}}
	batch.add(1, nil, nil, []tacticalCandidate{{plan: p, state: rows[:2]}})
	if len(batch.items) != 0 {
		t.Fatal("bench exceeded max")
	}
	batch.maxOps = 3
	batch.add(1, nil, nil, []tacticalCandidate{{plan: p, state: rows[:2]}})
	if len(batch.items) != 1 || len(batch.items[0].state) != 3 {
		t.Fatal("bench lost")
	}
	rebuilt := planFromStatePreservingTactics("test", batch.items[0].state, &p, nil)
	if len(rebuilt.Deploys) != 3 || rebuilt.Deploys[2].Operator != "c" {
		t.Fatal(rebuilt)
	}
	pool, stats := evalDepthStreamingContext(context.Background(), [][]CandidateRow{{a, b, a}, rows}, true, func(ctx context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
		return nil, &Verdict{Won: true}, "", nil
	}, nil, 3)
	if len(pool) != 2 || stats.Evaluated != 2 {
		t.Fatal("undersized reorder stopped search", stats)
	}
}

func TestWave3BDeploymentIntervals(t *testing.T) {
	a, b, c := 0., 1., 2.
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "a", Time: &a}, {Operator: "b", Time: &b}, {Operator: "a", Time: &c}}, Retreats: []core.RetreatOrder{{Operator: "a", Time: 1}, {Operator: "b", Time: 1.9}}}
	if !hasLikelyCellOverlap(p, nil) {
		t.Fatal("same-frame retreat")
	}
	if hasLikelyCellOverlap(p, &Verdict{replaceCells: map[[2]int]bool{{}: true}}) {
		t.Fatal("relay blocked")
	}
	b = 1 + 1.0/gameLogicFPS
	if hasLikelyCellOverlap(p, nil) {
		t.Fatal("next frame blocked")
	}
	p.Deploys[0], p.Deploys[2] = p.Deploys[2], p.Deploys[0]
	if hasLikelyCellOverlap(p, nil) {
		t.Fatal("list order")
	}
	p.Deploys[0].Position = [2]int{1, 0}
	exits := lastCellExits(p, nil)
	if exits[[2]int{}] != 1.9 || !math.IsInf(exits[[2]int{1, 0}], 1) {
		t.Fatal(exits)
	}
	p.Deploys[2].Time = nil
	v := &Verdict{Events: []Event{{Kind: "deploy", Who: "a", T: 0.9}}}
	if hasLikelyCellOverlap(p, v) {
		t.Fatal("delayed automatic deployment")
	}
}

func TestWave3BEconomics(t *testing.T) {
	for _, full := range []bool{false, true} {
		s := costPrimitive(11, 11, 100)
		addCostPrimitive(s, "a", 11, 0, false)
		s.Operators[0].RetreatRefund = full
		s.Retreats = []RetreatSpec{{Time: 0.5, Operator: "a"}}
		v := runCostPrimitive(t, s)
		want := 5.
		if full {
			want = 11
		}
		if got := (&leakRouteIndex{}).availableDP(v, 1); got != want || v.peakSlots != 1 {
			t.Fatal(got, v.peakSlots)
		}
	}
	op := &operator{spec: OperatorSpec{RedeployTime: 70}}
	if got := deploymentCooldown(op, &svrashLeader{respawn: -0.1}, 0.2); math.Abs(got-12.6) > 1e-9 {
		t.Fatal(got)
	}
}

func TestWave3BDevices(t *testing.T) {
	spec := &Spec{MechConfig: map[string]json.RawMessage{
		mainVictoriaID: mustJSON(mainVictoriaConfig{Enabled: true, Outsets: [][2]int{{1, 1}}, Pillars: []victoriaPillarSpec{{Cell: [2]int{2, 1}}}, Alladies: [][2]int{{3, 1}}}),
		mainReunionID:  mustJSON(mainReunionMechConfig{Enabled: true, Traps: []mainReunionTrapSpec{{Key: "trap_002_emp", Cell: [2]int{4, 1}}, {Key: "other"}}}),
		act1MainID:     mustJSON(act1MainMechConfig{Enabled: true, CoreCells: [][2]int{{5, 1}}}),
		act2MainID:     mustJSON(act2MainMechConfig{Enabled: true, WeakNodes: [][2]int{{6, 1}}}),
		act52ID:        mustJSON(act52MechConfig{Enabled: true, Synthesizers: [][2]int{{7, 1}}}),
	}}
	cells := discoverActivityDeviceCells(spec)
	if len(cells) != 7 || slices.Contains(cells, [2]int{}) {
		t.Fatal(cells)
	}
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "a", Direction: "Right"}}}
	v := &Verdict{Won: true, Elapsed: 8, CivilianLosses: []CivilianLoss{{Time: 7}}, deviceCells: cells[:2]}
	sd := scoredState{v: v, plan: &p, state: planState(p, nil)}
	batch := lnsBatch{minOps: 1, maxOps: 1, limit: 4, seen: map[string]bool{}}
	batch.addSeed(&Stage{LevelID: "test"}, sd, nil, nil, nil, nil, nil, nil, nil, nil, false)
	seen := map[[2]int]bool{}
	for _, tc := range batch.items {
		for _, d := range tc.plan.DeviceSkills {
			if d.Time < 8 {
				seen[d.Cell] = true
			}
		}
	}
	if len(seen) != 2 {
		t.Fatal(seen)
	}
}

func TestWave3BFlight(t *testing.T) {
	for _, end := range [][2]float64{{6, 0}, {6, 6}, {-6, 0}} {
		visits, arr := walkVisits([][2]float64{{0, 0}, end}, 2, 1, "fly", "fly", 0)
		var sum float64
		for _, v := range visits {
			sum += v.Exit - v.Enter
		}
		if len(visits) != 7 || math.Abs(sum-(arr-2)) > 1e-9 || visits[6].Exit != arr {
			t.Fatal(visits)
		}
	}
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	if a := airEligibility(core.RosterEntry{CharID: wisdelCharID, Elite: 2}, 3); a.basic || a.active {
		t.Fatal("ground-only shooter")
	}
	if a := airEligibility(core.RosterEntry{CharID: logosCharID, Elite: 2}, 3); !a.active {
		t.Fatal("air shooter missing")
	}
}

func TestWave3BRankingAndTimes(t *testing.T) {
	v := &Verdict{Leaks: 1, LeakPaths: []LeakPathRecord{{MaxHP: 100, HP: 1}}}
	if bossLeakChip(v) != 0 {
		t.Fatal("ordinary leak")
	}
	p := &v.LeakPaths[0]
	p.BossID = "boss"
	p.BossPhase = 1
	a := rankOf(v)
	p.BossPhase = 2
	p.HP = 100
	if !rankOf(v).better(a) {
		t.Fatal("phase reset")
	}
	p.BossPhase = 3
	p.MaxHP = 1
	p.HP = 1
	if bossLeakChip(v) != 2 {
		t.Fatal("terminal phase")
	}
	if !rankOf(&Verdict{Won: true}).better(rankOf(&Verdict{Won: true, OperatorDeaths: 6, DamageDealt: 1000})) {
		t.Fatal("death tie")
	}
	for _, at := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 0, 0.5} {
		for i := range 3 {
			plan := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "a"}}}
			switch i {
			case 0:
				plan.Deploys[0].Time = &at
			case 1:
				plan.Retreats = []core.RetreatOrder{{Operator: "a", Time: at}}
			case 2:
				plan.Skills = []core.SkillOrder{{Operator: "a", Time: at}}
			}
			if (plan.ValidateShape() == nil) != (at >= 0 && !math.IsInf(at, 1)) {
				t.Fatal(i, at)
			}
		}
	}
}

func TestWave3BAccountingAndDeadline(t *testing.T) {
	var stats SolveStats
	for _, why := range []string{"plan_invalid", "sim_failed", "spec_failed", "canceled"} {
		stats.record("lns", why, nil, errors.New(why))
	}
	for range 2 {
		stats.record("lns", "incomplete", nil, &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{{ID: "missing"}}})
	}
	if stats.Incomplete != 2 || len(stats.Placeholders) != 1 || stats.Canceled != 1 || stats.PlanInvalid != 1 || stats.SimFailed != 1 || stats.SpecFailed != 1 {
		t.Fatal(stats)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	pool, sub := evalDepthStreamingContext(ctx, [][]CandidateRow{{{Operator: "a"}}, {{Operator: "b"}}}, false, func(ctx context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
		if s[0].Operator == "a" {
			return nil, &Verdict{Won: true}, "", nil
		}
		<-ctx.Done()
		return nil, nil, "canceled", ctx.Err()
	}, nil)
	if len(pool) != 1 || sub.Evaluated != 1 || sub.Canceled != 1 {
		t.Fatal(sub)
	}
}
