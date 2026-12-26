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
		if c.Operator == "望" && c.Skill == 3 && c.GlobalSkill == 3 && c.Dwell > 0 && st.Map.Tiles[c.Position[1]][c.Position[0]].DeployableRanged() {
			foundWangS3 = true
			break
		}
	}
	if !foundWangS3 {
		t.Fatalf("expected safe corner S3 candidate injected for 望, got %+v", injected)
	}
}

func TestMatcherSkillSupportProduction(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skipf("gamedata unavailable: %v", err)
	}
	shu := core.RosterEntry{CharID: "char_2025_shu", Name: "黍", Elite: 2, Level: 90}
	module := "uniequip_002_flower"
	perfumer := core.RosterEntry{CharID: "char_181_flower", Name: "调香师", Elite: 2, Level: 70, Module: &module, ModuleLevel: 3}
	if !rosterOpHasSupportedSkill(shu, 3) {
		t.Fatal("Shu incorrectly rejected")
	}
	if rosterOpHasSupportedSkill(perfumer, 2) {
		t.Fatal("unclaimed Perfumer module accepted")
	}
	roster := &core.RosterRead{Entries: []core.RosterEntry{perfumer, shu}}
	got, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 2})
	if err != nil || len(got.Operators) != 1 || got.Operators[0] != shu.Name {
		t.Fatalf("operators=%v err=%v", got.Operators, err)
	}
	plain := perfumer
	plain.Module, plain.ModuleLevel = nil, 0
	roster.Entries = []core.RosterEntry{perfumer, plain}
	// Use a profile that requests a medic, even when the roster has no DPS.
	st = &Stage{LevelID: "hard_08-04", Code: "H8-4", Options: StageOptions{MaxCost: 99, InitialCost: 10, CostIncreaseTime: 1}, Spawns: []EnemySpawn{{EnemyID: "enemy_1515_bsnake", Count: 1, PreDelay: 20}}}
	got, err = MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 1})
	if err != nil || len(got.Operators) != 1 || got.Operators[0] != plain.Name {
		t.Fatalf("module cache poisoned plain loadout: operators=%v err=%v", got.Operators, err)
	}
}

func TestMatcherInesElite(t *testing.T) {
	for _, elite := range []int{1, 2} {
		cands := buildRosterCandidatesForMatcher(&core.RosterRead{Entries: []core.RosterEntry{{CharID: "char_4087_ines", Name: "伊内丝", Elite: elite, Level: 60}}})
		if len(cands) == 0 {
			t.Skip("Ines gamedata unavailable")
		}
		if cands[0].tags["anti_stealth"] != (elite >= 2) {
			t.Fatalf("E%d tags=%v", elite, cands[0].tags)
		}
	}
}

func TestMatcherLowCostBlockingVanguard(t *testing.T) {
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	st := &Stage{LevelID: "test", Options: StageOptions{MaxCost: 20}}
	roster := &core.RosterRead{Entries: []core.RosterEntry{
		{Name: "极境", CharID: "char_401_elysm", Elite: 2, Level: 80},
		{Name: "桃金娘", CharID: "char_151_myrtle", Elite: 2, Level: 70},
		{Name: "讯使", CharID: "char_198_blackd", Elite: 2, Level: 60},
	}}
	got, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 2})
	if err != nil || len(got.Operators) != 2 || got.Operators[1] != "讯使" {
		t.Fatalf("openers=%v err=%v", got.Operators, err)
	}
}

func TestMatcherLowCostBlockerUnderCostCap(t *testing.T) {
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	st := &Stage{LevelID: "hard_12-04", Code: "H12-4", Options: StageOptions{MaxCost: 20, InitialCost: 10, CostIncreaseTime: 1}}
	roster := &core.RosterRead{Entries: []core.RosterEntry{
		{Name: "桃金娘", CharID: "char_151_myrtle", Elite: 2, Level: 70},
		{Name: "风笛", CharID: "char_222_bpipe", Elite: 2, Level: 90},
		{Name: "星熊", CharID: "char_136_hsguma", Elite: 2, Level: 90},
		{Name: "怒潮凛冬", CharID: "char_1051_headb2", Elite: 2, Level: 90},
	}}
	got, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 4})
	if err != nil {
		t.Fatalf("MatchSquadForStage err=%v", err)
	}
	found := false
	for _, pk := range got.Picks {
		if pk.Operator == "怒潮凛冬" && pk.Role == "low_cost_blocker" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected low_cost_blocker 怒潮凛冬 under MaxCost=20 despite 1-block vanguard 风笛, got picks=%+v", got.Picks)
	}
}

func TestMatcherLowCostBlockersMultiGoalUnderCostCap(t *testing.T) {
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	st := &Stage{
		LevelID: "test_multi_goal_cap",
		Options: StageOptions{MaxCost: 20, InitialCost: 10, CostIncreaseTime: 1},
		Map:     StageMap{Tiles: [][]Tile{{{Key: "tile_end"}, {Key: "tile_end"}}}},
	}
	roster := &core.RosterRead{Entries: []core.RosterEntry{
		{Name: "桃金娘", CharID: "char_151_myrtle", Elite: 2, Level: 70},
		{Name: "风笛", CharID: "char_222_bpipe", Elite: 2, Level: 90},
		{Name: "星熊", CharID: "char_136_hsguma", Elite: 2, Level: 90},
		{Name: "怒潮凛冬", CharID: "char_1051_headb2", Elite: 2, Level: 90},
		{Name: "拉普兰德", CharID: "char_140_whitew", Elite: 2, Level: 80},
		{Name: "逻各斯", CharID: "char_4133_logos", Elite: 2, Level: 90},
	}}
	got, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 5})
	if err != nil {
		t.Fatalf("MatchSquadForStage err=%v", err)
	}
	blockers := 0
	for _, pk := range got.Picks {
		if pk.Role == "low_cost_blocker" {
			blockers++
		}
	}
	if blockers < 2 {
		t.Fatalf("expected at least 2 low_cost_blocker picks on multi-goal cost-capped stage, got %d (picks=%+v)", blockers, got.Picks)
	}

	// Fallback to block>=1 when only one block>=2 low-cost melee is available.
	rosterFallback := &core.RosterRead{Entries: []core.RosterEntry{
		{Name: "桃金娘", CharID: "char_151_myrtle", Elite: 2, Level: 70},
		{Name: "星熊", CharID: "char_136_hsguma", Elite: 2, Level: 90},
		{Name: "怒潮凛冬", CharID: "char_1051_headb2", Elite: 2, Level: 90},
		{Name: "山", CharID: "char_264_f12yin", Elite: 2, Level: 90},
		{Name: "逻各斯", CharID: "char_4133_logos", Elite: 2, Level: 90},
	}}
	gotFB, err := MatchSquadForStage(st, nil, rosterFallback, SquadMatchQuery{MaxSquad: 5})
	if err != nil {
		t.Fatalf("MatchSquadForStage fallback err=%v", err)
	}
	fbBlockers := 0
	for _, pk := range gotFB.Picks {
		if pk.Role == "low_cost_blocker" {
			fbBlockers++
		}
	}
	if fbBlockers < 2 {
		t.Fatalf("expected block>=1 fallback for 2nd low_cost_blocker, got %d (picks=%+v)", fbBlockers, gotFB.Picks)
	}
}

func TestMatcherLowCostBlockerExcludesSkywalker(t *testing.T) {
	if !isUnstableGroundBlockerSubProf("skywalker") || !isUnstableGroundBlockerSubProf("dollkeeper") || !isUnstableGroundBlockerSubProf("bearer") {
		t.Fatalf("expected skywalker/dollkeeper/bearer to be flagged as unstable ground blockers")
	}
	if isUnstableGroundBlockerSubProf("hammer") || isUnstableGroundBlockerSubProf("hookmaster") {
		t.Fatalf("stable melee subprofessions must not be excluded")
	}
}

func TestMatcherProfileResistanceAndImmunityExtraction(t *testing.T) {
	st := &Stage{
		LevelID: "test_resist",
		Code:    "TEST-RES",
		Options: StageOptions{InitialCost: 10, MaxCost: 99, CostIncreaseTime: 1, CharacterLimit: 8},
		Map: StageMap{
			Width: 3, Height: 1,
			Tiles: [][]Tile{{
				{Key: "tile_start"},
				{Key: "tile_road", Buildable: "MELEE", Height: "LOWLAND"},
				{Key: "tile_end"},
			}},
		},
		Routes: []Route{{Start: [2]int{0, 0}, End: [2]int{2, 0}}},
		Spawns: []EnemySpawn{{EnemyID: "enemy_1542_wdslm", Level: 1, Count: 2, RouteIndex: 0}},
	}
	prof := analyzeStageProfile(st, nil, "NORMAL")
	if prof.TotalEnemies != 2 {
		t.Fatalf("expected 2 enemies, got %d", prof.TotalEnemies)
	}
	if prof.StatusImmuneRatio <= 0 {
		t.Fatalf("expected non-zero status immune ratio for boss enemy_1542_wdslm, got %+v", prof)
	}
}
