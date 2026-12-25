package main

import (
	"testing"

	"rios-sim/core"
)

func TestAnalyzeStageProfile_OpenerPolicies(t *testing.T) {
	// 1. 低压普通关 -> OpenerDPSBlitz
	lowStage := &Stage{
		LevelID: "main_01-07", Code: "1-7",
		Options: StageOptions{InitialCost: 10, MaxCost: 99, CostIncreaseTime: 1.0, CharacterLimit: 8},
		Routes:  []Route{{Start: [2]int{0, 0}, End: [2]int{24, 0}}},
		Spawns:  []EnemySpawn{{EnemyID: "enemy_1000_gopro", PreDelay: 10, Count: 1, RouteIndex: 0}},
	}
	pLow := analyzeStageProfile(lowStage, nil, "NORMAL")
	if pLow.OpenerPolicy != OpenerDPSBlitz {
		t.Fatalf("expected low-pressure stage to choose OpenerDPSBlitz, got %s (%s)", pLow.OpenerPolicy, pLow.OpenerReason)
	}

	// 2. 早压双门关（如 6-5）-> OpenerTankFirst
	tankStage := &Stage{
		LevelID: "main_06-05", Code: "6-5",
		Options: StageOptions{InitialCost: 10, MaxCost: 99, CostIncreaseTime: 1.0, CharacterLimit: 8},
		Map:     StageMap{Tiles: [][]Tile{{{Key: "tile_end"}, {Key: "tile_end"}}}},
		Routes:  []Route{{Start: [2]int{0, 0}, End: [2]int{12, 0}}},
		Spawns:  []EnemySpawn{{EnemyID: "enemy_1063_rageth", PreDelay: 5, Count: 1, RouteIndex: 0}},
	}
	pTank := analyzeStageProfile(tankStage, nil, "NORMAL")
	if pTank.OpenerPolicy != OpenerTankFirst {
		t.Fatalf("expected early-rush dual-goal stage to choose OpenerTankFirst, got %s (%s)", pTank.OpenerPolicy, pTank.OpenerReason)
	}

	// 3. 锁费密探关（H12-4）-> OpenerDoubleVanguard
	lockStage := &Stage{
		LevelID: "hard_12-04", Code: "H12-4",
		Options: StageOptions{InitialCost: 10, MaxCost: 20, CostIncreaseTime: 1.0, CharacterLimit: 8},
		Spawns:  []EnemySpawn{{EnemyID: "enemy_1314_wdnjd_2", PreDelay: 5, Count: 1, RouteIndex: 0}},
	}
	pLock := analyzeStageProfile(lockStage, nil, "NORMAL")
	if pLock.OpenerPolicy != OpenerDoubleVanguard {
		t.Fatalf("expected cost-capped Ch.12 stage to choose OpenerDoubleVanguard, got %s (%s)", pLock.OpenerPolicy, pLock.OpenerReason)
	}
	if !pLock.HasSpyDisguise {
		t.Fatalf("expected HasSpyDisguise=true on hard_12-04")
	}

	// 4. 全局火雨高压关（H8-4）-> OpenerVanguardRush + extreme survival pressure
	h84Stage := &Stage{
		LevelID: "hard_08-04", Code: "H8-4",
		Options: StageOptions{InitialCost: 10, MaxCost: 99, CostIncreaseTime: 1.0, CharacterLimit: 8},
		Routes:  []Route{{Start: [2]int{0, 0}, End: [2]int{20, 0}}},
		Spawns:  []EnemySpawn{{EnemyID: "enemy_1515_bsnake", PreDelay: 20, Count: 1, RouteIndex: 0}},
	}
	pH84 := analyzeStageProfile(h84Stage, nil, "NORMAL")
	if pH84.SurvivalPressure != "extreme" {
		t.Fatalf("expected H8-4 extreme survival pressure, got %s", pH84.SurvivalPressure)
	}
	if pH84.OpenerPolicy != OpenerVanguardRush {
		t.Fatalf("expected H8-4 OpenerVanguardRush, got %s (%s)", pH84.OpenerPolicy, pH84.OpenerReason)
	}
}

func TestMatchSquadForStage_AndGlobalCarrySafeCorner(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skipf("gamedata unavailable: %v", err)
	}
	roster := &core.RosterRead{
		Entries: []core.RosterEntry{
			{Name: "桃金娘", CharID: "char_151_myrtle", Elite: 2, Level: 70, Mastery: map[string]int{"skchr_myrtle_1": 3}},
			{Name: "望", CharID: "char_2027_wang", Elite: 2, Level: 90, Mastery: map[string]int{"skchr_wang_3": 3}},
			{Name: "星熊", CharID: "char_136_hsguma", Elite: 2, Level: 90, Mastery: map[string]int{"skchr_hsguma_2": 3}},
			{Name: "逻各斯", CharID: "char_4133_logos", Elite: 2, Level: 90, Mastery: map[string]int{"skchr_logos_3": 3}},
			{Name: "乌啾", CharID: "char_4224_turdus", Elite: 2, Level: 80, Mastery: map[string]int{"skchr_turdus_2": 3}},
		},
	}
	res, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 5})
	if err != nil {
		t.Fatalf("MatchSquadForStage failed: %v", err)
	}
	if res.OpenerPolicy != OpenerDPSBlitz {
		t.Fatalf("expected 1-7 OpenerDPSBlitz, got %s", res.OpenerPolicy)
	}
	if len(res.Operators) == 0 || res.Operators[0] != "望" {
		t.Fatalf("expected global carry 望 selected first for 1-7 DPS blitz, got %v", res.Operators)
	}
	// 验证为望 S3 注入安全角落高台位
	injected := injectSafeCornerCandidatesForGlobalCarries(st, nil, roster, res.Operators)
	foundWangS3 := false
	for _, c := range injected {
		if c.Operator == "望" && c.Skill == 3 {
			foundWangS3 = true
			break
		}
	}
	if !foundWangS3 {
		t.Fatalf("expected safe corner S3 candidate injected for 望, got %+v", injected)
	}
}
