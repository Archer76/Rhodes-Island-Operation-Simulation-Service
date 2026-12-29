package main

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"rios-sim/core"
)

func TestWave3AMatcherRoutesAndNeutralHeat(t *testing.T) {
	tiles := make([][]Tile, 8)
	for y := range tiles {
		tiles[y] = make([]Tile, 5)
	}
	for _, y := range []int{1, 2, 6} {
		for x := range tiles[y] {
			tiles[y][x].Passable = "ALL"
		}
	}
	tiles[1][2] = Tile{}
	end := [2]int{4, 1}
	st := &Stage{Map: StageMap{Width: 5, Height: 8, Tiles: tiles}, Routes: []Route{
		{Mode: "WALK", Start: [2]int{0, 1}, End: end, Checkpoints: []Checkpoint{{Type: "MOVE", Position: &end}}},
		{Mode: "WALK", Index: 1, Start: [2]int{0, 6}, End: [2]int{4, 6}},
		{Mode: "WALK", Index: 2, Start: [2]int{1, 6}, End: [2]int{1, 6}, Checkpoints: []Checkpoint{{Type: "WAIT_FOR_SECONDS", Wait: 120}}},
	}, Spawns: []EnemySpawn{{EnemyID: "hostile", Count: 1}, {EnemyID: act55EnemyUpeopl, Count: 1, RouteIndex: 1}, {EnemyID: act55EnemyUpeopl, Count: 1, RouteIndex: 2}}}
	speed := 1.
	lib := &EnemyLibrary{ByKey: map[string]map[int]*EnemyStats{"hostile": {0: {EnemyID: "hostile", MoveSpeed: &speed}}}}
	in := &buildInputs{weighted: true}
	in.libraryOnce.Do(func() { in.library = lib })
	var legs []LegSpec
	if err := json.Unmarshal(mustJSON(legsSpec(st.LegsOf(st.Routes[0]))), &legs); err != nil {
		t.Fatal(err)
	}
	actual := map[[2]int]bool{}
	for _, leg := range legs {
		if leg.Kind != "walk" {
			continue
		}
		for i := 0; i <= int(leg.Length*30); i++ {
			actual[cellOf(pointAt(leg.Points, float64(i)/30))] = true
		}
		actual[cellOf(pointAt(leg.Points, leg.Length))] = true
	}
	if got := matcherDangerCells(st); !maps.Equal(actual, got) || !got[[2]int{2, 2}] || got[[2]int{2, 1}] || got[[2]int{2, 6}] {
		t.Fatalf("movement %v danger %v", actual, got)
	}
	idx := &leakRouteIndex{}
	for _, p := range [][2]int{{2, 6}, {2, 1}, {2, 2}} {
		idx.entries = append(idx.entries, opLeakCoverEntry{isMelee: true, cand: CandidateRow{Operator: "block", Position: p}})
	}
	if got := injectEarlyThreatInterceptCandidates(st, in, nil, nil, idx); len(got) != 1 || got[0].Position != [2]int{2, 2} {
		t.Fatal(got)
	}
	arr, _, err := EnemyArrivals(st, lib, 1, nil)
	if err != nil || len(arr) != 1 {
		t.Fatal(arr, err)
	}
	base := solverHeat(in, st, lib, arr)
	for _, speed := range []float64{0, 1} {
		n := EnemyArrival{EnemyID: act55EnemyUpeopl, Speed: speed, Route: 1, ArrivesAt: 120, Visits: []Visit{{Cell: [2]int{1, 6}, Exit: 120}}}
		arr = append(arr, n)
		base.add(n, RoutePlan{}, &EnemyStats{}, 120)
	}
	raw := NewArrivalIndex(arr)
	heat := solverHeat(in, st, lib, arr)
	if raw.Dwell([][2]int{{1, 6}}, 0, 200) != 0 || len(raw.Arrivals) != 1 || heat[[2]int{1, 6}] != 0 || heat[[2]int{2, 2}] <= 0 || !maps.Equal(base, heat) {
		t.Fatal(raw, base, heat)
	}
}

func TestWave3AExactFootprints(t *testing.T) {
	rel := solverSkillCells(CandidateRow{CharID: logosCharID, Skill: 3}, nil)
	var row [][2]int
	for x := 0; x <= 12; x++ {
		row = append(row, [2]int{x, 5})
	}
	if len(rel) == 0 || pathHits(rel, [2]int{11, 1}, "Down", row) != 0 || pathHits(rel, [2]int{11, 2}, "Down", row) == 0 {
		t.Fatal(rel)
	}
	for _, tc := range []struct {
		pos, tgt [2]int
		dir      string
	}{
		{[2]int{3, 0}, [2]int{2, 2}, "Down"}, {[2]int{3, 7}, [2]int{4, 5}, "Up"},
		{[2]int{0, 2}, [2]int{2, 3}, "Right"}, {[2]int{12, 3}, [2]int{10, 2}, "Left"},
	} {
		if dir, hits := bestPathFacing([]Cell{{2, 1}}, tc.pos, [][2]int{tc.tgt}); dir != tc.dir || hits != 1 {
			t.Fatal(tc, dir, hits)
		}
	}
	v := &Verdict{}
	ctx := &simCtx{time: new(float64), verdict: v}
	op := &operator{hp: 2000, cell: [2]float64{5, 5}}
	(&mainReunionCtxState{}).snakeRay(ctx, nil, [2]int{-1, 5}, [2]int{1, 0}, 100, false)
	for i := 1; i <= 120; i++ {
		tickEnemyShots(t, ctx, []*operator{op}, nil, 1./30, float64(i)/30, v)
	}
	if len(v.barragePaths) != 1 || op.hp >= 2000 {
		t.Fatal("missing collision")
	}
	trace := v.barragePaths[0].cells
	if !slices.Contains(trace, [2]int{3, 5}) || pathHits(rel, [2]int{11, 2}, "Down", trace) != 0 {
		t.Fatal(trace)
	}
}

func TestWave3AAimedCandidates(t *testing.T) {
	tiles := make([][]Tile, 8)
	for y := range tiles {
		tiles[y] = make([]Tile, 13)
	}
	for _, p := range [][2]int{{11, 1}, {11, 2}, {2, 2}} {
		tiles[p[1]][p[0]].Buildable = "RANGED"
	}
	st := &Stage{LevelID: "fixture", Map: StageMap{Width: 13, Height: 8, Tiles: tiles}}
	roles := map[string]opRoleInfo{"caster": {CharID: logosCharID, ProjectileIntercept: true, ProjectileInterceptSkill: 3}}
	base := []CandidateRow{{Operator: "caster", CharID: logosCharID, Skill: 3}}
	rel := solverSkillCells(base[0], nil)
	v := &Verdict{Elapsed: 110, CivilianLosses: []CivilianLoss{{Time: 65, Cell: [2]int{12, 5}}},
		Events: []Event{{Kind: "main_reunion_bsnake_screen_start", T: 60}, {Kind: "main_reunion_bsnake_screen_wave", T: 62}}}
	ray := &barragePath{launch: 62}
	for x := 0; x <= 12; x++ {
		ray.observe([2]int{x, 5})
	}
	v.barragePaths = []*barragePath{ray}
	sd := scoredState{v: v, plan: &PlayPlan{Stage: "fixture"}}
	found := false
	for _, c := range escortReturnsWithBench(st, sd, base, roles, nil, nil, nil, 1) {
		if len(c.plan.Skills) == 0 {
			continue
		}
		d := c.plan.Deploys[0]
		if pathHits(rel, d.Position, d.Direction, ray.cells) == 0 {
			t.Fatal("missed path", d)
		}
		found = true
	}
	if !found {
		t.Fatal("no feasible intercept")
	}
	v.CivilianLosses = nil
	v.VulnerabilityWindows = []VulnerabilityWindow{
		{EnemyIndex: 1, Open: 30, Cell: [2]int{2, 5}},
		{EnemyIndex: 2, Open: 30, Cell: [2]int{11, 5}},
		{EnemyIndex: 1, Open: 75, Cell: [2]int{5, 2}},
	}
	got := buildZeroLeakRemnantRedeployCandidates(st, sd, base, roles, nil, nil, 1, 5)
	if len(got) != len(v.VulnerabilityWindows) {
		t.Fatal("missing windows", got)
	}
	for i, w := range v.VulnerabilityWindows {
		d := got[i].plan.Deploys[0]
		if d.Time == nil || *d.Time != w.Open || pathHits(rel, d.Position, d.Direction, [][2]int{w.Cell}) != 1 {
			t.Fatal(w, d)
		}
	}
}

func TestWave3AHealingCoverage(t *testing.T) {
	roster := core.RosterRead{Entries: []core.RosterEntry{
		{Name: "tank", CharID: "char_136_hsguma", Elite: 2, Level: 60, Potential: 1},
		{Name: "guardian", CharID: "char_284_spot", Elite: 1, Level: 55, Potential: 1},
		{Name: "med", CharID: "char_181_flower", Elite: 2, Level: 60, Potential: 1},
	}}
	tiles := [][]Tile{{{Buildable: "ALL"}, {Buildable: "ALL"}, {Buildable: "ALL"}}}
	pool := buildAllyCoveragePool(&Stage{Map: StageMap{Width: 3, Height: 1, Tiles: tiles}}, SolveQuery{Operators: []string{"tank", "guardian", "med"}}, &roster, nil, nil)
	target := [2]int{1, 0}
	choices := findCoveringHealersForCell(pool, nil, target, nil, nil, nil, 0, 5)
	if len(choices) != 2 || choices[0].Operator != "med" || choices[1].Operator != "guardian" {
		t.Fatal(choices)
	}
	seed := scoredState{state: []CandidateRow{choices[0], {Operator: "tank", Position: target}}, v: &Verdict{OperatorDeaths: 1}}
	for _, tc := range []struct {
		deploy, death float64
		want          bool
	}{{1, 11, true}, {1, 9, false}, {11, 20, false}} {
		seed.v.Events = []Event{{T: tc.deploy, Kind: "deploy", Who: "med"}, {Kind: "death", Who: "tank", T: 10}, {Kind: "death", Who: "med", T: tc.death}}
		if got := liveHealingCover(seed, pool, "tank", 10)[target]; got != tc.want {
			t.Fatalf("%+v got %v", tc, got)
		}
	}
	nonHealer := &allyCoveragePool{entries: []allyCoverageEntry{{cand: CandidateRow{Operator: "support"}, coverSet: map[[2]int]bool{target: true}}}}
	if got := expandDeathDrivenHealers(seed, nonHealer, nil, nil, 1, 1); len(got) != 0 {
		t.Fatal("non-healer in rescue pool", got)
	}
	block := &operator{spec: OperatorSpec{Name: "tank"}}
	guardian := &operator{hp: 100, spec: OperatorSpec{HealsOnSkill: true, Range: [][2]int{target}}}
	for i := 0; i < 3; i++ {
		guardian.skillActive = i > 0
		block.unhealable = i == 2
		at := float64(i)
		seed.v.recordHealingAtDeath(block, []*operator{guardian}, at)
		if got := liveHealingCover(seed, pool, "tank", at)[target]; got != (i == 1) {
			t.Fatal(i, got)
		}
	}
}

func TestWave3ALNSPermutations(t *testing.T) {
	denied := [][4]any{{0, "cost"}}
	verdicts := []*Verdict{{CostDenied: denied}, {Won: true, Leaks: 1}, {Won: true, CostDenied: denied}}
	state := func(i int) scoredState {
		return scoredState{v: verdicts[i], key: rankOf(verdicts[i]), plan: &PlayPlan{Title: []string{"seed", "two", "three"}[i]}}
	}
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		r := newLNSReduction(state(0))
		for _, i := range order {
			r.consider(state(i), i)
		}
		if r.index != 2 || r.winner.plan.Title != "three" {
			t.Fatal(order, r)
		}
		r.consider(state(2), 1)
		if r.index != 1 {
			t.Fatal("unstable rank tie")
		}
	}
}

func TestWave3AVulnerabilityAndTerminalBarrage(t *testing.T) {
	v := &Verdict{Elapsed: 110, deviceCells: [][2]int{{0, 1}}, Events: []Event{{Kind: "deploy", Who: "burst", T: 1}}}
	a := newEnemy(SpawnSpec{EnemyID: "a", HP: 10}, 1, [2]float64{2, 1}, nil)
	b := newEnemy(SpawnSpec{EnemyID: "b", HP: 10}, 2, [2]float64{8, 1}, nil)
	phase := &mainReunionEnemyState{Phase: 1}
	setEnemyActState(a, mainReunionID, phase)
	for _, e := range []*enemy{a, b} {
		e.protected = true
		observeWindow(e, 30, v)
	}
	a.invincible = true
	observeWindow(a, 40, v)
	a.position = [2]float64{4, 1}
	phase.Phase = 2
	a.invincible = false
	observeWindow(a, 75, v)
	w := v.VulnerabilityWindows
	if len(w) != 3 || w[0].Close == nil || *w[0].Close != 40 || w[0].Cell != [2]int{2, 1} || w[1].EnemyIndex != 2 || w[1].Close != nil || w[2].Occurrence != 2 || w[2].Phase != 2 || w[2].Cell != [2]int{4, 1} || w[2].Open != 75 {
		t.Fatal(w)
	}
	seed := scoredState{v: v, plan: &PlayPlan{}, state: []CandidateRow{{Operator: "burst", Skill: 1, Direction: "Right"}}}
	manual := buildManualSkillTimingCandidates(&Stage{}, seed, nil, nil, 10)
	devices := buildDeviceSkillCandidates(&Stage{}, seed, 10)
	if len(manual) != 2 || manual[1].plan.Skills[0].Time != 75 || len(devices) != 2 || devices[1].plan.DeviceSkills[0].Time != 73 {
		t.Fatal(manual, devices)
	}
	bars := completedBarrages([]Event{{Kind: "main_reunion_bsnake_screen_start", T: 1}, {Kind: "main_reunion_bsnake_screen_end", T: 29}, {Kind: "main_reunion_bsnake_screen_start", T: 80}, {Kind: "main_reunion_bsnake_final_death", T: 108}})
	if !slices.Equal(bars, []barrageWindow{{1, 29}, {80, 108}}) {
		t.Fatal(bars)
	}
}

func TestWave3AMatcherStatsAndAuras(t *testing.T) {
	roster := core.RosterRead{Entries: []core.RosterEntry{{Name: "tank", CharID: "char_136_hsguma", Elite: 2, Level: 60, Potential: 1},
		{Name: "group", CharID: "char_181_flower", Elite: 2, Level: 60, Potential: 1},
		{Name: "single", CharID: "char_147_shining", Elite: 2, Level: 60, Potential: 1}}}
	c := buildRosterCandidatesForMatcher(&roster)
	if len(c) != 3 {
		t.Fatal(len(c))
	}
	tank := c[0]
	zero := 0.
	tank.entry.Trust = &zero
	explicit := interpolateOpBaseStats(tank.entry, tank.meta)
	if explicit != tank.baseStats() || explicit.DEF == 0 {
		t.Fatal(explicit, tank.baseStats())
	}
	full := 100.
	tank.entry.Trust = &full
	if interpolateOpBaseStats(tank.entry, tank.meta) == explicit {
		t.Fatal("trust ignored")
	}
	for _, tc := range []struct {
		pot       int
		prob, def float64
	}{{1, .25, .06}, {3, .28, .06}, {6, .28, .08}} {
		tank.entry.Potential = tc.pot
		bb, _ := collectTalentBlackboard(tank.entry, tank.meta)
		if bb["prob"] != tc.prob || bb["def"] != tc.def {
			t.Fatal(tc, bb)
		}
		tank.auras = passiveAuras(tank)
		if auraValue([]scoredRosterOp{tank, c[1]}) != 0 || auraValue([]scoredRosterOp{tank, c[0]}) <= 0 {
			t.Fatal(tank.auras)
		}
	}
	if c[2].power-c[1].power != 80 || sustainedMedicScore(c[1]) <= sustainedMedicScore(c[2]) {
		t.Fatal(c[1].power, c[2].power, sustainedMedicScore(c[1]), sustainedMedicScore(c[2]))
	}
}
