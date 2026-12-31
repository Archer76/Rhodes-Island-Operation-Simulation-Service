package main

import (
	"testing"

	"rios-sim/core"
)

func TestSolverV4_AllyCoveragePoolFindsBacklineHealerOnH8_4(t *testing.T) {
	st, err := LoadStage("hard_08-04")
	if err != nil {
		t.Skipf("hard_08-04 unavailable: %v", err)
	}
	baseLv := 7
	roster := &core.RosterRead{
		Entries: []core.RosterEntry{
			{Name: "白面鸮", CharID: "char_128_plosis", Elite: 2, Level: 80, SkillLevel: &baseLv},
			{Name: "流明", CharID: "char_4042_lumen", Elite: 2, Level: 90, SkillLevel: &baseLv},
		},
	}
	roles := map[string]opRoleInfo{}
	pool := buildAllyCoveragePool(st, SolveQuery{Operators: []string{"白面鸮", "流明"}}, roster, roles, nil)
	if pool == nil || len(pool.entries) == 0 {
		t.Fatalf("expected non-empty ally coverage pool on H8-4")
	}
	// 验证真实作业 H8-4_28575.json 中的白面鸮 [10,2] Left（覆盖前排 [8,3]）在池中且方向正确
	foundPtilopsisLeft := false
	for _, e := range pool.entries {
		if e.cand.Operator == "白面鸮" && e.cand.Position == [2]int{10, 2} && e.cand.Direction == "Left" {
			if e.coverSet[[2]int{8, 3}] {
				foundPtilopsisLeft = true
				break
			}
		}
	}
	if !foundPtilopsisLeft {
		t.Fatalf("expected 白面鸮@[10,2] Left covering [8,3] in ally coverage pool")
	}
}

func TestSolverV4_DeathDrivenHealerTargetingCoversDyingOp(t *testing.T) {
	st, err := LoadStage("hard_08-04")
	if err != nil {
		t.Skipf("hard_08-04 unavailable: %v", err)
	}
	baseLv := 7
	roster := &core.RosterRead{
		Entries: []core.RosterEntry{
			{Name: "白面鸮", CharID: "char_128_plosis", Elite: 2, Level: 80, SkillLevel: &baseLv},
		},
	}
	pool := buildAllyCoveragePool(st, SolveQuery{Operators: []string{"白面鸮"}}, roster, map[string]opRoleInfo{}, nil)
	seed := scoredState{
		state: []CandidateRow{
			{Operator: "棘刺", Position: [2]int{8, 3}, Direction: "Left", Skill: 3},
			{Operator: "塞雷娅", Position: [2]int{8, 5}, Direction: "Left", Skill: 1},
		},
		v: &Verdict{
			Won:            false,
			OperatorDeaths: 1,
			Events: []Event{
				{T: 42.0, Kind: "death", Who: "棘刺"},
			},
		},
	}
	usedOp := map[string]bool{"棘刺": true, "塞雷娅": true}
	usedPos := map[[2]int]bool{{8, 3}: true, {8, 5}: true}
	healers := expandDeathDrivenHealers(seed, pool, usedOp, usedPos, 2, 4)
	if len(healers) == 0 {
		t.Fatalf("expected targeted healer candidates covering dying 棘刺@[8,3]")
	}
	// 验证推荐的第一个奶位确实覆盖 [8,3]
	foundCover := false
	for _, e := range pool.entries {
		if e.cand.Operator == healers[0].Operator && e.cand.Position == healers[0].Position && e.cand.Direction == healers[0].Direction {
			foundCover = e.coverSet[[2]int{8, 3}]
			break
		}
	}
	if !foundCover {
		t.Fatalf("top death-driven healer %+v does not cover dying ally [8,3]", healers[0])
	}
}

func TestSolverV4_SurvivalDiverseBeamProtectsLowDeathAndHealerSlot(t *testing.T) {
	roles := map[string]opRoleInfo{
		"桃金娘":  {Profession: "PIONEER", IsVanguard: true},
		"夜莺":   {Profession: "MEDIC", IsSupport: true},
		"棘刺":   {Profession: "GUARD"},
		"维什戴尔": {Profession: "SNIPER"},
		"逻各斯":  {Profession: "CASTER"},
	}
	mk := func(ops []string, kills, deaths int) scoredState {
		st := make([]CandidateRow, 0, len(ops))
		for i, op := range ops {
			st = append(st, CandidateRow{Operator: op, Position: [2]int{i, 1}, Direction: "Left"})
		}
		return scoredState{
			key:   rankKey{stars: 0, life: 0, kills: kills},
			state: st,
			v:     &Verdict{Won: false, Kills: kills, OperatorDeaths: deaths},
		}
	}
	uniq := []scoredState{
		mk([]string{"桃金娘", "棘刺"}, 20, 2),
		mk([]string{"桃金娘", "维什戴尔"}, 19, 2),
		mk([]string{"桃金娘", "逻各斯"}, 18, 2),
		mk([]string{"桃金娘", "棘刺", "夜莺"}, 15, 0), // 低阵亡 + 含医疗
	}
	got := selectSurvivalDiverseBeam(uniq, 3, roles)
	if len(got) != 3 {
		t.Fatalf("expected beam=3, got %d", len(got))
	}
	hasNightingale := false
	for _, s := range got {
		for _, c := range s.state {
			if c.Operator == "夜莺" && s.v.OperatorDeaths == 0 {
				hasNightingale = true
			}
		}
	}
	if !hasNightingale {
		t.Fatalf("expected survival diverse beam to preserve 0-death healer branch even when Vanguard is already present")
	}
}

func TestMultiDirTargetFacing(t *testing.T) {
	st := makePRTSTestStage()
	target := [2]int{1, 2}
	st.Routes = []Route{{Mode: "FLY", Start: target, End: target}}
	c := CandidateRow{Operator: "克洛丝", CharID: "char_124_kroos", Position: [2]int{4, 2}, Direction: "Right", Dwell: 100, Value: 1000}
	c.Cells = absoluteCells(resolvedRanges(c, nil).basic, c)
	for _, tc := range []struct {
		enemy string
		want  bool
	}{{"enemy_10211_murad", true}, {"enemy_1500_skulsr", true}, {"enemy_1007_slime", false}} {
		st.Spawns = []EnemySpawn{{EnemyID: tc.enemy, Count: 1}}
		got := buildMultiDirFallbackPool(st, nil, 1, []CandidateRow{c}, 1)
		if !tc.want {
			if len(got) != 0 {
				t.Fatalf("ordinary enemy yielded %+v", got)
			}
			continue
		}
		if len(got) != 1 || got[0].Direction != "Left" || got[0].Dwell != 0 {
			t.Fatalf("%s missing zero-dwell opposite facing: %+v", tc.enemy, got)
		}
	}
}

func TestMultiDirIndependentBudgets(t *testing.T) {
	st := makePRTSTestStage()
	st.Routes = []Route{
		{Mode: "FLY", Start: [2]int{6, 1}, End: [2]int{6, 3}},
		{Index: 1, Mode: "FLY", Start: [2]int{0, 2}, End: [2]int{2, 2}},
	}
	st.Spawns = []EnemySpawn{
		{EnemyID: "enemy_1007_slime", Count: 10},
		{EnemyID: "enemy_1500_skulsr", RouteIndex: 1, Count: 1},
	}
	var base []CandidateRow
	for _, x := range []int{7, 4, 3} {
		c := CandidateRow{Operator: "克洛丝", CharID: "char_124_kroos", Position: [2]int{x, 2}, Direction: "Right", Dwell: 100, Value: 1000}
		if x == 7 {
			c.Dwell, c.Value = 1, 10
		}
		c.Cells = absoluteCells(resolvedRanges(c, nil).basic, c)
		base = append(base, c)
	}
	got := buildMultiDirFallbackPool(st, nil, 1, base, 1)
	if len(got) != 2 || got[0].Position != base[0].Position || got[1].Position != base[1].Position ||
		got[1].Direction != "Left" || got[1].Dwell <= 0 || got[1].Dwell >= 0.55*base[1].Dwell {
		t.Fatalf("expected ordinary facing and one low-dwell boss visit facing: %+v", got)
	}
}
