package main

import (
	"slices"
	"testing"

	"rios-sim/core"
)

func TestRemnantRouteGeometry(t *testing.T) {
	e := &enemy{legU: 1.51, spec: SpawnSpec{Legs: []LegSpec{
		{Kind: "walk", Points: [][2]float64{{0, 0}, {4, 0}}},
		{Kind: "vanish"},
		{Kind: "walk", Points: [][2]float64{{7, 0}, {9, 2}}},
	}}}
	past, future := remnantRoute(e)
	if !slices.Equal(past, [][2]int{{1, 0}, {0, 0}}) || !slices.Equal(future, [][2]int{{2, 0}, {3, 0}, {4, 0}, {7, 0}, {8, 1}, {9, 2}}) {
		t.Fatalf("%v / %v", past, future)
	}
	r := RemnantPosRecord{Cell: [2]int{2, 0}, X: 1.51, Invincible: true, Recent: past, Upcoming: future}
	legal := map[[2]int]bool{{1, 0}: true, {2, 0}: true, {2, 1}: true}
	if got := remnantBlockSpots([]RemnantPosRecord{r}, legal); got[0] != future[0] {
		t.Fatal(got)
	}
	r.Frozen = true
	if got := remnantBlockSpots([]RemnantPosRecord{r}, legal); !slices.Equal(got, [][2]int{{1, 0}, {2, 0}}) {
		t.Fatal(got)
	}
	r.X = 1.7
	if got := remnantBlockSpots([]RemnantPosRecord{r}, legal); got[0] != r.Cell {
		t.Fatal(got)
	}
	r.IsFlying = true
	if len(remnantBlockSpots([]RemnantPosRecord{r}, legal)) != 0 {
		t.Fatal("flying target")
	}
}

func TestFinisherClusterCoverage(t *testing.T) {
	st := &Stage{LevelID: "test", Map: StageMap{Width: 3, Height: 1, Tiles: [][]Tile{{{Buildable: "MELEE"}, {Buildable: "MELEE"}, {Buildable: "MELEE"}}}}}
	seed := scoredState{v: &Verdict{RemnantPositions: []RemnantPosRecord{
		{Invincible: true, Upcoming: [][2]int{{1, 0}}},
		{Invincible: true, Cell: [2]int{2, 0}, X: 2},
	}}}
	roles := map[string]opRoleInfo{"flag": {IsMelee: true, Block: 1, IsFlagBearer: true}, "zero": {IsMelee: true}, "tank": {IsMelee: true, Block: 3}, "guard": {IsMelee: true, Block: 2}}
	base := []CandidateRow{{Operator: "flag"}, {Operator: "zero"}, {Operator: "guard"}, {Operator: "tank"}}
	got := buildRemnantFinisherCandidates(st, seed, base, roles, nil, 6)
	for i, want := range []int{0, 2, 1} {
		c := got[i+2].state[0]
		if c.Operator != "tank" || c.Position[0] != want {
			t.Fatalf("choice %d: %+v", i, c)
		}
	}
	if got[0].state[1].Operator != "guard" || got[0].state[0].Position == got[1].state[0].Position {
		t.Fatal("missing coordinated alternatives")
	}
}

func TestGlobalFinisherSkillAndFacing(t *testing.T) {
	st := &Stage{Map: StageMap{Width: 1, Height: 3, Tiles: [][]Tile{{{}}, {{}}, {{Buildable: "ALL"}}}}}
	base := []CandidateRow{{Operator: "local", Skill: 3, Dwell: 60}, {Operator: "global", Skill: 2, GlobalSkill: 2, Dwell: 10}}
	seed := scoredState{v: &Verdict{}}
	first := func() CandidateRow { return buildRemnantFinisherCandidates(st, seed, base, nil, nil, 1)[0].state[0] }
	if first().Operator != "global" {
		t.Fatal("nonzero dwell global skill overlooked")
	}
	base[1].Skill = 1
	if first().Operator != "local" {
		t.Fatal("bonus survived skill swap")
	}
	base[1].Skill = 2
	base[1].CharID = logosCharID
	seed.v.RemnantPositions = []RemnantPosRecord{{Invincible: true}}
	if c := buildRemnantFinisherCandidates(st, seed, base, nil, nil, 2)[1].state[0]; c.Position != [2]int{0, 2} || c.Direction != "Up" {
		t.Fatal(c)
	}
}

func TestDynamicLeakReservesDirectBlock(t *testing.T) {
	cells := [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}, {5, 0}, {6, 0}, {7, 0}}
	v := &Verdict{Leaks: 1, LeakEvents: [][3]any{{20.0, "split", 1}}, LeakPaths: []LeakPathRecord{{Name: "split", Time: 20, Cells: cells}}}
	cover := map[[2]int]bool{}
	for _, p := range cells {
		cover[p] = true
	}
	idx := &leakRouteIndex{}
	for _, op := range []string{"guard", "a", "b", "c"} {
		idx.entries = append(idx.entries, opLeakCoverEntry{cand: CandidateRow{Operator: op, Position: [2]int{1, 1}}, coverSet: cover, isMelee: op == "guard"})
	}
	idx.entries = append(idx.entries, opLeakCoverEntry{cand: CandidateRow{Operator: "guard"}, isMelee: true})
	got := idx.findInterceptCandidates(scoredState{v: v}, map[string]opRoleInfo{"guard": {Profession: "WARRIOR", Block: 2}}, nil, nil, "", 1, 3)
	for _, c := range got {
		if c.Operator == "guard" && c.Position == cells[0] {
			return
		}
	}
	t.Fatalf("indirect coverage spent reserved slot: %v", got)
}

func TestMedicComplement(t *testing.T) {
	single := map[string]bool{"single_medic": true}
	for _, tag := range []string{"chain_medic", "wandering_medic", "aoe_medic"} {
		group := map[string]bool{tag: true}
		if medicComplementBonus(single, "extreme") <= medicComplementBonus(group, "extreme") || medicComplementBonus(single, "medium") >= medicComplementBonus(group, "medium") {
			t.Fatal(tag)
		}
	}
}

func TestMedicRescuePreservesOpener(t *testing.T) {
	seed := scoredState{v: &Verdict{Leaks: 1, OperatorDeaths: 3}, state: []CandidateRow{{Operator: "tank"}, {Operator: "dps", Position: [2]int{1, 0}}, {Operator: "support", Position: [2]int{2, 0}}}}
	roles := map[string]opRoleInfo{"heal": {Profession: "MEDIC"}}
	pool := &allyCoveragePool{entries: []allyCoverageEntry{{isMedic: true, cand: CandidateRow{Operator: "heal", Position: [2]int{1, 1}}, coverSet: map[[2]int]bool{{1, 0}: true}}}}
	got := buildMedicRescueCandidates(&Stage{}, seed, pool, roles, nil)
	if len(got) != 2 || got[0].state[0].Operator != "tank" || got[0].state[1].Operator != "heal" || got[1].state[2].Operator != "heal" {
		t.Fatal(got)
	}
	seed.v.Events = []Event{{Kind: "deploy", Who: "heal"}}
	if len(buildMedicRescueCandidates(&Stage{}, seed, pool, roles, nil)) != 0 {
		t.Fatal("medic already deployed")
	}
}

func TestBlockCapacityAndDynamicOnlyIndex(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skip(err)
	}
	copyStage := *st
	st = &copyStage
	st.Spawns = nil
	roster := &core.RosterRead{Entries: []core.RosterEntry{{Name: "星熊", CharID: "char_136_hsguma", Elite: 2, Level: 90}}}
	q := SolveQuery{Operators: []string{"星熊"}}
	base := []CandidateRow{{Operator: "星熊", CharID: "char_136_hsguma", Skill: 2}}
	roles := buildOpRoleIndex(base)
	buildAllyCoveragePool(st, q, roster, roles, base)
	if roles["星熊"].Block != 3 {
		t.Fatalf("support pool lost block capacity: %+v", roles)
	}
	idx := buildLeakRouteIndex(st, nil, q, roster, roles, base)
	if idx == nil || len(idx.entries) == 0 {
		t.Fatal("no coverage for dynamic routes")
	}
	pos := st.Map.MeleeSpots()[0]
	seed := scoredState{v: &Verdict{Leaks: 1, LeakEvents: [][3]any{{20.0, "dynamic", 1}}, LeakPaths: []LeakPathRecord{{Name: "dynamic", Time: 20, Cells: [][2]int{pos}}}}}
	if got := idx.findInterceptCandidates(seed, roles, nil, nil, "", 1, 3); len(got) != 1 || got[0].Position != pos {
		t.Fatal(got)
	}
}

func TestLateRepairFinisherBudget(t *testing.T) {
	s := scoredState{v: &Verdict{TimedOut: true, Life: 3, Remnants: [][2]any{{"live", false}}}}
	if !needsFinisherPass(s, 3, 2, 1, 0) || !needsFinisherPass(s, 3, 2, 0, finisherBudget) {
		t.Fatal("late repair lost its finisher")
	}
	if needsFinisherPass(s, 3, 2, 1, finisherBudget) || needsFinisherPass(s, 3, 0, 0, 0) || needsFinisherPass(s, 4, 2, 0, 0) {
		t.Fatal("unneeded extra pass")
	}
	s.v.Remnants[0][1] = true
	if needsFinisherPass(s, 3, 2, 0, 0) {
		t.Fatal("ignored remnant triggered extra pass")
	}
}

func TestShouldBreakBeamForRemnantFinisher(t *testing.T) {
	pos := []RemnantPosRecord{{Name: "a", Cell: [2]int{5, 5}}}
	// Shallow stall with many remnants and deaths (e.g. H14-4 depth=3) must NOT break Beam Search.
	shallowStall := &Verdict{
		TimedOut: true, Leaks: 0, Life: 3, OperatorDeaths: 1,
		RemnantPositions: pos,
		Remnants:         [][2]any{{"a", false}, {"b", false}, {"c", false}, {"d", false}},
	}
	if shouldBreakBeamForRemnantFinisher(3, 0, 10, 3, shallowStall) {
		t.Fatal("shallow stall with 4 remnants and 1 death should continue Beam Search")
	}
	// Clean near-clear (<=2 remnants, 0 deaths) SHOULD break for LNS finisher.
	nearClear := &Verdict{
		TimedOut: true, Leaks: 0, Life: 3, OperatorDeaths: 0,
		RemnantPositions: pos,
		Remnants:         [][2]any{{"a", false}, {"b", false}, {"static", true}},
	}
	if !shouldBreakBeamForRemnantFinisher(3, 0, 10, 3, nearClear) {
		t.Fatal("clean 2-remnant timeout should hand off to LNS finisher")
	}
	// Near operator cap SHOULD break even with more remnants.
	if !shouldBreakBeamForRemnantFinisher(8, 0, 10, 3, shallowStall) {
		t.Fatal("near-cap timeout should hand off to LNS finisher")
	}
}

func TestRemnantMedicUsesOnlyOffensiveSlot(t *testing.T) {
	c := CandidateRow{Operator: "凯尔希·思衡托", CharID: kalts2CharID, Skill: 2, SkillLevel: 10, Mastery: 3}
	heal := c
	heal.Skill = 1
	if !enemyPriorityMedic(c, nil) || enemyPriorityMedic(heal, nil) {
		t.Fatal("wrong enemy-priority loadout")
	}
	st := &Stage{LevelID: "test"}
	st.Map.Width, st.Map.Height = 5, 1
	st.Map.Tiles = [][]Tile{{{Buildable: "RANGED"}, {Buildable: "RANGED"}, {}, {Buildable: "RANGED"}, {Buildable: "RANGED"}}}
	v := &Verdict{RemnantPositions: []RemnantPosRecord{{Cell: [2]int{2, 0}}}}
	sd := scoredState{v: v, state: []CandidateRow{{Operator: "taken", Position: [2]int{0, 0}}}}
	roles := map[string]opRoleInfo{c.Operator: {Profession: "MEDIC"}}
	got := buildRemnantFinisherCandidates(st, sd, []CandidateRow{heal, c}, roles, nil, 4)
	if len(got) == 0 {
		t.Fatal("offensive medic ignored")
	}
	for _, x := range got {
		row := x.state[1]
		if row.Skill != 2 || row.Position == sd.state[0].Position || pathHits(solverSkillCells(row, nil), row.Position, row.Direction, [][2]int{{2, 0}}) == 0 {
			t.Fatal(row)
		}
	}
	v.RemnantPositions[0].Invincible = true
	if len(buildRemnantFinisherCandidates(st, sd, []CandidateRow{heal, c}, roles, nil, 4)) != 0 {
		t.Fatal("invincible target")
	}
}
