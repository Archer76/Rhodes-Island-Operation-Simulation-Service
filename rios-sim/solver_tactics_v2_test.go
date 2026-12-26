package main

import (
	"testing"
)

func TestCoordinatedBurstAndHealSkills(t *testing.T) {
	st := &Stage{LevelID: "hard_14-04"}
	roles := map[string]opRoleInfo{
		"望":    {Profession: "CASTER", DeployCost: 22},
		"圣聆初雪": {Profession: "CASTER", DeployCost: 24},
		"调香师":  {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	seedV := &Verdict{
		Leaks:          1,
		OperatorDeaths: 1,
		LeakEvents:     [][3]any{{80.0, "爱国者", 1}},
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "望"},
			{T: 15.0, Kind: "deploy", Who: "圣聆初雪"},
			{T: 25.0, Kind: "deploy", Who: "调香师"},
			{T: 50.0, Kind: "death", Who: "圣聆初雪"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "望", Position: [2]int{8, 6}, Direction: "Left", Skill: 3, Dwell: 20},
			{Operator: "圣聆初雪", Position: [2]int{5, 3}, Direction: "Right", Skill: 3, Dwell: 18},
			{Operator: "调香师", Position: [2]int{6, 3}, Direction: "Left", Skill: 2, Dwell: 5},
		},
		v: seedV,
	}

	cands := buildCoordinatedBurstAndHealSkillCandidates(st, seed, roles, nil, 6)
	hasDualBurst := false
	hasHealSave := false
	for _, tc := range cands {
		if len(tc.plan.Skills) == 2 && tc.plan.Skills[0].Time == tc.plan.Skills[1].Time {
			hasDualBurst = true
		}
		if len(tc.plan.Skills) == 1 && tc.plan.Skills[0].Operator == "调香师" && tc.plan.Skills[0].Time < 50.0 {
			hasHealSave = true
		}
	}
	if !hasDualBurst {
		t.Fatalf("expected coordinated dual-core burst skill candidate before leak @80s")
	}
	if !hasHealSave {
		t.Fatalf("expected medic save skill candidate before death @50s")
	}
}

func TestCrisisRetreatSaveCandidates(t *testing.T) {
	st := &Stage{LevelID: "hard_08-04"}
	st.Map = StageMap{Width: 7, Height: 4, Tiles: make([][]Tile, 4)}
	st.Map.Tiles[3] = make([]Tile, 7)
	for _, x := range []int{0, 5, 6} {
		st.Map.Tiles[3][x].Buildable = "MELEE"
	}
	st.Map.Tiles[3][4].Buildable = "RANGED"
	roles := map[string]opRoleInfo{
		"星熊": {Profession: "TANK", IsMelee: true, DeployCost: 23},
	}
	seedV := &Verdict{
		OperatorDeaths: 1,
		Events: []Event{
			{T: 10.0, Kind: "deploy", Who: "星熊"},
			{T: 42.0, Kind: "death", Who: "星熊（承受 3500 伤害）"},
		},
	}
	seed := scoredState{
		key:   rankOf(seedV),
		state: []CandidateRow{{Operator: "星熊", Position: [2]int{5, 3}, Direction: "Left", Skill: 2}},
		v:     seedV,
	}
	cands := buildCrisisRetreatSaveCandidates(st, seed, roles, nil, map[string]float64{"星熊": 70}, nil, 4)
	if len(cands) == 0 {
		t.Fatalf("expected pre-death retreat save candidate")
	}
	p := cands[0].plan
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Deploys) != 2 || p.Deploys[1].Position != [2]int{6, 3} {
		t.Fatalf("expected nearest unoccupied melee tile: %v", p.Deploys)
	}
	if len(p.Retreats) != 1 || p.Retreats[0].Time != 40.0 {
		t.Fatalf("expected retreat at 40.0s (2s before 42.0s death), got %+v", p.Retreats)
	}
	if len(p.Deploys) != 2 || p.Deploys[1].Time == nil || *p.Deploys[1].Time != 111.0 {
		t.Fatalf("expected redeploy at 111.0s (40+70+1), got %+v", p.Deploys)
	}
}
