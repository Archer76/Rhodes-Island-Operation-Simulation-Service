package main

import (
	"context"
	"testing"

	"rios-sim/core"
)

func TestSelectDiverseBeamV5_PreservesVanguardAndSurvival(t *testing.T) {
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"星熊":  {Profession: "TANK", IsSupport: true, IsMelee: true, DeployCost: 23},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	mk := func(op string, kills, deaths int, elapsed float64) scoredState {
		v := &Verdict{Won: false, Life: 0, Leaks: 3, Kills: kills, OperatorDeaths: deaths, Elapsed: elapsed}
		return scoredState{
			key:   rankOf(v),
			state: []CandidateRow{{Operator: op, Position: [2]int{1, 1}, Direction: "Right", Skill: 1}},
			v:     v,
		}
	}
	uniq := []scoredState{
		mk("逻各斯", 15, 2, 30),
		mk("星熊", 12, 2, 35),
		{key: rankOf(&Verdict{Life: 0, Leaks: 3, Kills: 11, OperatorDeaths: 2, Elapsed: 32}),
			state: []CandidateRow{{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Left", Skill: 1}},
			v:     &Verdict{Life: 0, Leaks: 3, Kills: 11, OperatorDeaths: 2, Elapsed: 32}},
		{key: rankOf(&Verdict{Life: 0, Leaks: 3, Kills: 10, OperatorDeaths: 2, Elapsed: 31}),
			state: []CandidateRow{{Operator: "星熊", Position: [2]int{3, 3}, Direction: "Up", Skill: 1}},
			v:     &Verdict{Life: 0, Leaks: 3, Kills: 10, OperatorDeaths: 2, Elapsed: 31}},
		mk("调香师", 8, 0, 55), // 低阵亡且长存
		mk("桃金娘", 2, 0, 40), // 先锋开局
	}
	got := selectDiverseBeamV5(uniq, 4, roles)
	if len(got) != 4 {
		t.Fatalf("want 4 beam states, got %d", len(got))
	}
	hasVG := false
	hasLowDeath := false
	for _, s := range got {
		if roles[s.state[0].Operator].IsVanguard {
			hasVG = true
		}
		if s.v.OperatorDeaths == 0 && s.v.Elapsed >= 50 {
			hasLowDeath = true
		}
	}
	if !hasVG {
		t.Fatalf("expected vanguard opener preserved in shallow beam")
	}
	if !hasLowDeath {
		t.Fatalf("expected low-death long-survival branch preserved in beam")
	}
}

func TestExpandDepthStatesV5_FrontInsertsHealerBeforeDeath(t *testing.T) {
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true},
		"逻各斯": {Profession: "CASTER"},
		"调香师": {Profession: "MEDIC", IsSupport: true},
	}
	seedV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          2,
		OperatorDeaths: 1,
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "桃金娘"},
			{T: 15.0, Kind: "deploy", Who: "逻各斯"},
			{T: 28.0, Kind: "death", Who: "逻各斯"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}
	allyPool := &allyCoveragePool{
		entries: []allyCoverageEntry{
			{
				cand:      CandidateRow{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
				coverSet:  map[[2]int]bool{{2, 2}: true, {1, 1}: true},
				allyTiles: 6,
				isMedic:   true,
			},
		},
	}
	states, _ := expandDepthStatesV5([]scoredState{seed}, nil, nil, roles, nil, allyPool)
	foundFrontInsert := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "桃金娘" && st[1].Operator == "调香师" && st[2].Operator == "逻各斯" {
			foundFrontInsert = true
			break
		}
	}
	if !foundFrontInsert {
		t.Fatalf("expected healer 调香师 front-inserted before dying operator 逻各斯; got %d states", len(states))
	}
}

func TestEventOperatorNameStripsDamageSuffix(t *testing.T) {
	if got := eventOperatorName("桃金娘（承受 2284 伤害）"); got != "桃金娘" {
		t.Fatalf("want 桃金娘, got %q", got)
	}
	if got := eventOperatorName("星熊(承受 3513 伤害)"); got != "星熊" {
		t.Fatalf("want 星熊, got %q", got)
	}
	v := &Verdict{Events: []Event{{T: 22.8, Kind: "death", Who: "桃金娘（承受 2284 伤害）"}}}
	facts := extractVerdictFacts(v)
	if facts.deathTime["桃金娘"] != 22.8 {
		t.Fatalf("expected deathTime[桃金娘]=22.8, got %+v", facts.deathTime)
	}
}

func TestBuildOrderSwapCandidates_MovesVanguardAndHealer(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	seedV := &Verdict{
		OperatorDeaths: 1,
		Events:         []Event{{T: 25.0, Kind: "death", Who: "逻各斯"}},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
		},
		v: seedV,
	}
	cands := buildOrderSwapCandidates(st, seed, roles, nil, 10)
	hasVGFirst := false
	hasHealerFirst := false
	for _, c := range cands {
		if len(c.state) == 3 && c.state[0].Operator == "桃金娘" {
			hasVGFirst = true
		}
		if len(c.state) == 3 && c.state[0].Operator == "调香师" {
			hasHealerFirst = true
		}
	}
	if !hasVGFirst || !hasHealerFirst {
		t.Fatalf("expected vanguard-first (%v) and healer-before-death (%v)", hasVGFirst, hasHealerFirst)
	}
}

func TestBuildManualSkillTimingCandidates_AlignsCrisisWindow(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
	}
	seedV := &Verdict{
		Leaks:      1,
		LeakEvents: [][3]any{{40.0, "enemy_boss", 1}},
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "桃金娘"},
			{T: 14.0, Kind: "deploy", Who: "逻各斯"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}
	cands := buildManualSkillTimingCandidates(st, seed, roles, nil, 8)
	if len(cands) == 0 {
		t.Fatalf("expected manual skill timing candidates aligned to crisis @40.0s")
	}
	for _, c := range cands {
		if len(c.plan.Skills) != 1 || c.plan.Skills[0].Operator != "逻各斯" {
			t.Fatalf("unexpected skill order: %+v", c.plan.Skills)
		}
		if c.plan.Deploys[1].AutoSkill {
			t.Fatalf("expected AutoSkill=false on manually timed operator")
		}
	}
}

func TestRefineWithV5LNS_MultiRoundImprovementAndEarlyStop(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	initV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          2,
		Kills:          10,
		OperatorDeaths: 1,
		Events:         []Event{{T: 22.0, Kind: "death", Who: "逻各斯"}},
	}
	initState := []CandidateRow{
		{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
		{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
	}
	initPlan := planFromState(st.LevelID, initState, nil)
	seed := scoredState{key: rankOf(initV), state: initState, plan: &initPlan, v: initV}

	// 模拟两轮递增：第 1 轮把桃金娘前置到首位（25 杀），第 2 轮再把调香师前移到逻各斯前达成 3★！
	eval := func(_ context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
		pCopy := p
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" && p.Deploys[1].Operator == "调香师" {
			return &pCopy, &Verdict{Won: true, Life: 3, Leaks: 0, Kills: 40}, "", nil
		}
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" {
			return &pCopy, &Verdict{
				Won: false, Life: 0, Leaks: 1, Kills: 25, OperatorDeaths: 1,
				Events: []Event{{T: 30.0, Kind: "death", Who: "逻各斯"}},
			}, "", nil
		}
		return &pCopy, &Verdict{Won: false, Life: 0, Leaks: 2, Kills: 10, OperatorDeaths: 1}, "", nil
	}

	got, evals, label := refineWithV5LNS(context.Background(), st, []scoredState{seed}, nil, nil, roles, nil, nil, nil, nil, eval)
	if evals == 0 || got == nil {
		t.Fatalf("expected refinement result, got nil (evals=%d)", evals)
	}
	if starsOf(got.v) != 3 {
		t.Fatalf("expected 3-star via 2-round LNS, got stars=%d label=%q", starsOf(got.v), label)
	}
}
