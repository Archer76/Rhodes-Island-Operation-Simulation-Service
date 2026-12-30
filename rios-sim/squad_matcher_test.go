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
	if len(res.Operators) == 0 {
		t.Fatal("no supported picks")
	}
	for _, c := range injectSafeCornerCandidatesForGlobalCarries(st, nil, roster, []string{"望"}) {
		if c.Operator == "望" {
			t.Fatalf("finite opening treated as unrestricted: %+v", c)
		}
	}
}
func probeTestMap() StageMap {
	return StageMap{Width: 1, Height: 1, Tiles: [][]Tile{{{Buildable: "ALL"}}}}
}

func TestMatcherSkillSupportProduction(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skipf("gamedata unavailable: %v", err)
	}
	shu := core.RosterEntry{CharID: "char_2025_shu", Name: "黍", Elite: 2, Level: 90}
	flowerMod := "uniequip_002_flower"
	perfumer := core.RosterEntry{CharID: "char_181_flower", Name: "调香师", Elite: 2, Level: 70, Module: &flowerMod, ModuleLevel: 3}
	if !rosterOpHasSupportedSkill(shu, 3, st) {
		t.Fatal("Shu incorrectly rejected")
	}
	if !rosterOpHasSupportedSkill(perfumer, 2, st) {
		t.Fatal("claimed Perfumer Y3 module incorrectly rejected")
	}
	unclaimedMod := "uniequip_002_myrrh"
	myrrh := core.RosterEntry{CharID: "char_117_myrrh", Name: "末药", Elite: 2, Level: 70, Module: &unclaimedMod, ModuleLevel: 3}
	if rosterOpHasSupportedSkill(myrrh, 2, st) {
		t.Fatal("unclaimed Myrrh module accepted")
	}
	roster := &core.RosterRead{Entries: []core.RosterEntry{myrrh, shu}}
	got, err := MatchSquadForStage(st, nil, roster, SquadMatchQuery{MaxSquad: 2})
	if err != nil || len(got.Operators) != 1 || got.Operators[0] != shu.Name {
		t.Fatalf("operators=%v err=%v", got.Operators, err)
	}
	plain := myrrh
	plain.Module, plain.ModuleLevel = nil, 0
	roster.Entries = []core.RosterEntry{myrrh, plain}
	// Use a profile that requests a medic, even when the roster has no DPS.
	st = &Stage{Map: probeTestMap(), LevelID: "hard_08-04", Code: "H8-4", Options: StageOptions{MaxCost: 99, InitialCost: 10, CostIncreaseTime: 1}, Spawns: []EnemySpawn{{EnemyID: "enemy_1515_bsnake", Count: 1, PreDelay: 20}}}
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

func TestSupportOperatorInjectedAndMatched(t *testing.T) {
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Skipf("gamedata unavailable: %v", err)
	}
	base := &core.RosterRead{
		Entries: []core.RosterEntry{{CharID: "char_2025_shu", Name: "黍", Elite: 2, Level: 90, Potential: 1}},
		Names:   []string{"黍"},
	}
	in := newBuildInputs(st.LevelID, "", "")
	withSup := ensureSupportInRoster(base, st, in, "维什戴尔")
	if len(base.Entries) != 1 {
		t.Fatal("base roster mutated")
	}
	if len(withSup.Entries) != 2 {
		t.Fatalf("expected 2 entries with borrowed support, got %d", len(withSup.Entries))
	}
	sup := withSup.Entries[1]
	if sup.Name != "维什戴尔" || sup.CharID != "char_1035_wisdel" || sup.Elite != 2 || sup.Level != 90 {
		t.Fatalf("unexpected synthesized support entry: %+v", sup)
	}
	in.roster = withSup
	got, err := MatchSquadForStage(st, in, withSup, SquadMatchQuery{MaxSquad: 1, Support: "维什戴尔"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Operators) != 2 || got.Operators[0] != "黍" || got.Operators[1] != "维什戴尔" {
		t.Fatalf("expected own slot + support slot, got operators=%v sup=%+v slotsSup=%v",
			got.Operators, sup, supportedRosterSlots(st, in, sup, 3))
	}
	if got.Picks[1].Role != "support_carry" {
		t.Fatalf("expected support_carry role, got %q", got.Picks[1].Role)
	}
	// Regression check: builtin SpecBuilder handlers without BuildGapCollector (e.g., Wang, Mcnist) must remain supported.
	for _, entry := range []core.RosterEntry{
		{CharID: "char_2027_wang", Name: "望", Elite: 2, Level: 90, Potential: 1},
		{CharID: "char_4230_mcnist", Name: "机械师", Elite: 2, Level: 90, Potential: 1},
	} {
		if !rosterOpHasSupportedSkill(entry, 3, st) {
			t.Fatalf("builtin operator %s rejected by probeRosterSlot", entry.Name)
		}
	}
}

func TestMatcherLowCostBlockingVanguard(t *testing.T) {
	if _, err := loadCharTable(); err != nil {
		t.Skip(err)
	}
	st := &Stage{Map: probeTestMap(), LevelID: "test", Options: StageOptions{MaxCost: 20}}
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
	st := &Stage{Map: probeTestMap(), LevelID: "hard_12-04", Code: "H12-4", Options: StageOptions{MaxCost: 20, InitialCost: 10, CostIncreaseTime: 1}}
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
		Map:     StageMap{Width: 3, Height: 1, Tiles: [][]Tile{{{Key: "tile_end"}, {Key: "tile_end"}, {Buildable: "ALL"}}}},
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

func TestSupportPromotionAndMastery(t *testing.T) {
	chdirRepoRootForData(t)
	st, err := LoadStage("main_01-07")
	if err != nil {
		t.Fatal(err)
	}
	in := newBuildInputs(st.LevelID, "", "")
	// Even E0/E1-only rosters can borrow full E2 support units, with M3 only on the primary or requested skill.
	for _, tc := range []struct {
		ownElite, slot int
		skill          string
	}{
		{0, 0, "skchr_wisdel_3"},
		{1, 0, "skchr_wisdel_3"},
		{1, 2, "skchr_wisdel_2"},
		{2, 2, "skchr_wisdel_2"},
	} {
		base := &core.RosterRead{Entries: []core.RosterEntry{{Name: "黍", Elite: tc.ownElite}}}
		got := ensureSupportInRoster(base, st, in, "维什戴尔", tc.slot).Entries[1]
		if got.Elite != 2 || got.Level != 90 || got.Potential != 1 || got.DefaultSkillID != tc.skill || *got.SkillLevel != 7 {
			t.Fatalf("%+v got %+v", tc, got)
		}
		if len(got.Mastery) != 1 || got.Mastery[tc.skill] != 3 {
			t.Fatalf("expected single-skill M3 on %s, got mastery=%+v", tc.skill, got.Mastery)
		}
	}
}

func TestDistinctBossTargets(t *testing.T) {
	prof := StageProfile{BossCount: 2, BossMaxDEF: 3000, BossMaxRES: 90, BossProfiles: []BossTargetProfile{
		{EnemyID: "A", DEF: 3000}, {EnemyID: "B", RES: 90},
	}}
	for _, tag := range []string{"phys_dps", "arts_dps"} {
		c := scoredRosterOp{meta: makeMatcherTestChar(1000, 1000, 0, 0, 1, "", ""), tags: map[string]bool{tag: true}}
		dmg := estimateOpBossDamage(c, prof, nil)
		unarmored := estimateOpBossDamage(c, StageProfile{BossCount: 1}, nil)
		if dmg.CycleDmg <= 0 || dmg != unarmored {
			t.Fatalf("%s got %+v want %+v", tag, dmg, unarmored)
		}
	}
}

func TestLinkedRebirthProfile(t *testing.T) {
	counter := StageProfile{BossCount: 1, BossHasOnHitCounter: true, BossProfiles: []BossTargetProfile{{EnemyID: "counter", MaxHP: 100, HasOnHitCounter: true}}}
	if enc := counter.bossEncounter(); enc.HasLinkedRebirth || enc.HasVulnWindows || matchPRTSLinkedRebirth(enc) {
		t.Fatalf("counter alone: %+v", enc)
	}
	chdirRepoRootForData(t)
	st, err := LoadStage("15-20")
	if err != nil {
		t.Fatal(err)
	}
	prof := analyzeStageProfile(st, newBuildInputs("15-20", "", ""), "")
	if len(prof.BossProfiles) != 2 || !matchPRTSLinkedRebirth(prof.bossEncounter()) {
		t.Fatalf("15-20 profiles %+v", prof.BossProfiles)
	}
}
