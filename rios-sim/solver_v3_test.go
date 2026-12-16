package main

import (
	"context"
	"encoding/json"
	"testing"

	"rios-sim/core"
)

func TestSolverV3_InspectStageDevices(t *testing.T) {
	raw := map[string]json.RawMessage{
		"predefines": json.RawMessage(`{
			"tokenCards": [
				{"initialCnt": 2, "inst": {"characterKey": "trap_001_crate"}},
				{"initialCnt": 4, "inst": {"characterKey": "trap_099_bomb"}}
			],
			"tokenInsts": [
				{"position": {"row": 1, "col": 5}, "direction": "RIGHT", "inst": {"characterKey": "trap_075_lrcore"}}
			]
		}`),
	}
	inv := inspectStageDevices(raw, 7)
	if len(inv.TokenCards) != 2 || inv.TokenCards[0].CharID != "trap_001_crate" || inv.TokenCards[0].InitialCnt != 2 {
		t.Fatalf("unexpected tokenCards: %+v", inv.TokenCards)
	}
	if len(inv.TokenInsts) != 1 || inv.TokenInsts[0].Position != [2]int{5, 5} {
		t.Fatalf("expected inverted MAA coordinate [5 5], got %+v", inv.TokenInsts)
	}
}

func TestSolverV3_VanguardRetreatOnDeployLimit(t *testing.T) {
	st := &Stage{
		LevelID: "test_limit_stage",
		Options: StageOptions{CharacterLimit: 2, MaxLifePoint: 3},
	}
	myrtle := CandidateRow{Operator: "桃金娘", Position: [2]int{2, 3}, Direction: "Right", Skill: 1}
	wisdel := CandidateRow{Operator: "维什戴尔", Position: [2]int{4, 2}, Direction: "Left", Skill: 3}
	kalts := CandidateRow{Operator: "凯尔希", Position: [2]int{5, 3}, Direction: "Left", Skill: 3}

	seed := scoredState{
		state: []CandidateRow{myrtle, wisdel},
		v: &Verdict{
			Won:   false,
			Leaks: 1,
			Events: []Event{
				{T: 5.0, Kind: "deploy", Who: "桃金娘"},
				{T: 22.0, Kind: "deploy", Who: "维什戴尔"},
			},
			LeakEvents:     [][3]any{{55.0, "enemy_boss", 1}},
			DeployRejected: [][3]any{{32.0, "凯尔希", "同时部署上限已满"}},
		},
	}
	roles := map[string]opRoleInfo{
		"桃金娘":  {Profession: "PIONEER", IsVanguard: true},
		"维什戴尔": {Profession: "SNIPER"},
		"凯尔希":  {Profession: "MEDIC", IsSupport: true},
	}
	cands := buildTacticalRefinements(st, seed, []CandidateRow{myrtle, wisdel, kalts}, nil, roles, map[string]float64{"桃金娘": 70, "维什戴尔": 70}, nil, 16)
	foundSwap := false
	for _, tc := range cands {
		if err := tc.plan.Validate(); err != nil {
			t.Fatalf("generated invalid plan (%s): %v", tc.label, err)
		}
		if len(tc.plan.Retreats) == 1 && tc.plan.Retreats[0].Operator == "桃金娘" && len(tc.plan.Deploys) == 3 && tc.plan.Deploys[2].Operator == "凯尔希" {
			foundSwap = true
			if tc.plan.Retreats[0].Time >= 32.0 || tc.plan.Deploys[2].Time == nil || *tc.plan.Deploys[2].Time <= tc.plan.Retreats[0].Time {
				t.Fatalf("invalid retreat/replace timing: retreat=%+v deploy=%+v", tc.plan.Retreats[0], tc.plan.Deploys[2])
			}
		}
	}
	if !foundSwap {
		t.Fatalf("expected vanguard retreat + replacement candidate, got %d candidates", len(cands))
	}
}

func TestSolverV3_FastRedeployAndPostDeathRedeployOnLeak(t *testing.T) {
	st := &Stage{
		LevelID: "test_redeploy_stage",
		Options: StageOptions{CharacterLimit: 8, MaxLifePoint: 3},
	}
	texas2 := CandidateRow{Operator: "缄默德克萨斯", Position: [2]int{3, 3}, Direction: "Right", Skill: 3}
	texas2Alt := CandidateRow{Operator: "缄默德克萨斯", Position: [2]int{6, 3}, Direction: "Left", Skill: 3}
	gravel := CandidateRow{Operator: "砾", Position: [2]int{2, 4}, Direction: "Right", Skill: 2}
	gravelAlt := CandidateRow{Operator: "砾", Position: [2]int{7, 4}, Direction: "Left", Skill: 2}

	seed := scoredState{
		state: []CandidateRow{texas2, gravel},
		v: &Verdict{
			Won:   false,
			Leaks: 1,
			Events: []Event{
				{T: 8.0, Kind: "deploy", Who: "缄默德克萨斯"},
				{T: 10.0, Kind: "deploy", Who: "砾"},
				{T: 25.0, Kind: "death", Who: "砾"},
			},
			LeakEvents: [][3]any{{70.0, "enemy_runner", 1}},
		},
	}
	respawns := map[string]float64{"缄默德克萨斯": 18, "砾": 18}
	cands := buildTacticalRefinements(st, seed, []CandidateRow{texas2, texas2Alt, gravel, gravelAlt}, nil, map[string]opRoleInfo{}, respawns, nil, 16)

	foundPostDeath := false
	foundRetreatRedeploy := false
	for _, tc := range cands {
		if err := tc.plan.Validate(); err != nil {
			t.Fatalf("invalid tactical plan (%s): %v", tc.label, err)
		}
		if len(tc.plan.Retreats) == 0 && len(tc.plan.Deploys) == 3 && tc.plan.Deploys[2].Operator == "砾" && tc.plan.Deploys[2].Position == [2]int{7, 4} {
			if tc.plan.Deploys[2].Time != nil && *tc.plan.Deploys[2].Time >= 25.0+18.0 && *tc.plan.Deploys[2].Time < 70.0 {
				foundPostDeath = true
			}
		}
		if len(tc.plan.Retreats) == 1 && tc.plan.Retreats[0].Operator == "缄默德克萨斯" && len(tc.plan.Deploys) == 3 && tc.plan.Deploys[2].Operator == "缄默德克萨斯" {
			if tc.plan.Deploys[2].Time != nil && *tc.plan.Deploys[2].Time >= tc.plan.Retreats[0].Time+18.0 && *tc.plan.Deploys[2].Time < 70.0 {
				foundRetreatRedeploy = true
			}
		}
	}
	if !foundPostDeath {
		t.Fatalf("expected post-death redeploy candidate for 砾")
	}
	if !foundRetreatRedeploy {
		t.Fatalf("expected retreat+redeploy candidate for 缄默德克萨斯")
	}
}

func TestSolverV3_RefineWithTacticalActionsEarlyStopsOnThreeStar(t *testing.T) {
	st := &Stage{
		LevelID: "test_refine",
		Options: StageOptions{CharacterLimit: 2, MaxLifePoint: 3},
	}
	myrtle := CandidateRow{Operator: "桃金娘", Position: [2]int{2, 3}, Direction: "Right", Skill: 1}
	wisdel := CandidateRow{Operator: "维什戴尔", Position: [2]int{4, 2}, Direction: "Left", Skill: 3}
	kalts := CandidateRow{Operator: "凯尔希", Position: [2]int{5, 3}, Direction: "Left", Skill: 3}
	seed := scoredState{
		key:   rankKey{stars: 2, life: 2, kills: 10},
		state: []CandidateRow{myrtle, wisdel},
		v: &Verdict{
			Won:   true,
			Life:  2,
			Leaks: 1,
			Events: []Event{
				{T: 5.0, Kind: "deploy", Who: "桃金娘"},
				{T: 20.0, Kind: "deploy", Who: "维什戴尔"},
			},
			LeakEvents:     [][3]any{{50.0, "e1", 1}},
			DeployRejected: [][3]any{{30.0, "凯尔希", "部署上限"}},
		},
	}
	roles := map[string]opRoleInfo{"桃金娘": {Profession: "PIONEER", IsVanguard: true}}

	best, evals, label := refineWithTacticalActions(
		context.Background(),
		st,
		[]scoredState{seed},
		[]CandidateRow{myrtle, wisdel, kalts},
		nil,
		roles,
		map[string]float64{"桃金娘": 70, "维什戴尔": 70},
		nil,
		func(_ context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
			cp := p
			if len(p.Retreats) == 1 && len(p.Deploys) == 3 {
				return &cp, &Verdict{Won: true, Life: 3, Leaks: 0, Kills: 11}, "", nil
			}
			return &cp, &Verdict{Won: true, Life: 2, Leaks: 1, Kills: 10}, "", nil
		},
	)
	if best == nil || starsOf(best.v) != 3 || evals == 0 || label == "" {
		t.Fatalf("expected 3-star refinement, got best=%+v evals=%d label=%q", best, evals, label)
	}
}
