package main

import (
	"testing"

	"rios-sim/core"
)

func TestInterceptSpanAndEarliestSpan(t *testing.T) {
	track := []bossVisit{
		{at: 250, cell: [2]int{5, 7}},
		{at: 265, cell: [2]int{4, 2}},
		{at: 274, cell: [2]int{4, 3}},
		{at: 280, cell: [2]int{10, 2}},
		{at: 340, cell: [2]int{4, 4}},
		{at: 380, cell: [2]int{4, 3}},
	}
	cover := map[[2]int]bool{
		{4, 2}: true,
		{4, 3}: true,
		{4, 4}: true,
	}

	// Longest dwell is [340, 420] = 80s.
	sLong, dwLong := interceptSpan(track, cover, 260, 420)
	if sLong != 340 || dwLong != 80 {
		t.Fatalf("interceptSpan = (%.1f, %.1f), want (340.0, 80.0)", sLong, dwLong)
	}

	// Earliest viable span >= 5s is [265, 280] = 15s across adjacent covered cells.
	sEarly, dwEarly := earliestInterceptSpan(track, cover, 260, 420, 5)
	if sEarly != 265 || dwEarly != 15 {
		t.Fatalf("earliestInterceptSpan = (%.1f, %.1f), want (265.0, 15.0)", sEarly, dwEarly)
	}

	// Clipping ready past the early lap should fall through to [340, 420].
	sLate, dwLate := earliestInterceptSpan(track, cover, 278, 420, 5)
	if sLate != 340 || dwLate != 80 {
		t.Fatalf("earliestInterceptSpan(ready=278) = (%.1f, %.1f), want (340.0, 80.0)", sLate, dwLate)
	}
}

func TestCoversBossWindowUsesHitbox(t *testing.T) {
	box := bossHitbox{x: 1, y: 7, halfW: 1.5, halfH: 1.5}
	cover := map[[2]int]bool{{2, 6}: true}
	if !coversBossWindow(cover, [2]int{1, 7}, box) {
		t.Fatalf("expected hitbox coverage on (2,6) to match box centered at (1,7)")
	}
	if coversBossWindow(cover, [2]int{1, 7}, bossHitbox{}) {
		t.Fatalf("expected fallback cell-only check to miss (1,7) when only (2,6) is covered")
	}
}

func TestLinkedReturnsTrajectoryAndLiveGuard(t *testing.T) {
	wClose := 420.0
	v := &Verdict{
		Elapsed: 420,
		Events: []Event{
			{T: 10, Kind: "deploy", Who: "attacker"},
			{T: 100, Kind: "death", Who: "attacker"},
			{T: 12, Kind: "deploy", Who: "sole_medic"},
		},
		VulnerabilityWindows: []VulnerabilityWindow{
			{EnemyIndex: 1, Occurrence: 1, Open: 245, Close: &wClose, Cell: [2]int{5, 7}},
		},
		bossTargets: map[int]*bossTargetProgress{
			1: {
				conditionalRebirth: true,
				maxHP:              48000,
				effectiveHP:        37000,
				track: []bossVisit{
					{at: 250, cell: [2]int{5, 7}},
					{at: 270, cell: [2]int{4, 2}},
					{at: 285, cell: [2]int{10, 2}},
					{at: 340, cell: [2]int{4, 4}},
				},
			},
		},
	}
	p := &core.PlayPlan{
		Stage: "test_stage",
		Deploys: []core.DeployOrder{
			{Operator: "attacker", Position: [2]int{8, 6}, Direction: "Right", Skill: 3},
			{Operator: "sole_medic", Position: [2]int{7, 6}, Direction: "Up", Skill: 2},
		},
	}
	idx := &leakRouteIndex{
		entries: []opLeakCoverEntry{
			{
				cand:     CandidateRow{Operator: "attacker", Position: [2]int{5, 2}, Direction: "Left", Skill: 3},
				coverSet: map[[2]int]bool{{4, 2}: true},
			},
			{
				cand:     CandidateRow{Operator: "attacker", Position: [2]int{5, 4}, Direction: "Left", Skill: 3},
				coverSet: map[[2]int]bool{{4, 4}: true},
			},
			{
				cand:     CandidateRow{Operator: "sole_medic", Position: [2]int{5, 4}, Direction: "Left", Skill: 2},
				coverSet: map[[2]int]bool{{4, 4}: true},
			},
		},
	}
	view := SearchView{
		Roles: map[string]opRoleInfo{
			"attacker":   {Profession: "CASTER"},
			"sole_medic": {Profession: "MEDIC"},
		},
	}
	cd := map[string]float64{"attacker": 70, "sole_medic": 70}
	skills := map[string]map[int]windowSkill{
		"attacker":   {3: {wait: 5, duration: 20, damage: bossDamageEstimate{CycleDmg: 25000, EffectiveDPH: 3000}}},
		"sole_medic": {2: {wait: 5, duration: 20, damage: bossDamageEstimate{CycleDmg: 20000, EffectiveDPH: 2500}}},
	}

	got := linkedReturns(p, v, idx, view, cd, skills)
	if len(got) == 0 {
		t.Fatalf("expected linkedReturns to emit trajectory intercept candidates")
	}
	sawEarly, sawLate := false, false
	for _, cand := range got {
		for _, r := range cand.Retreats {
			if r.Operator == "sole_medic" {
				t.Fatalf("must not retreat sole live medic")
			}
		}
		last := cand.Deploys[len(cand.Deploys)-1]
		if last.Operator == "attacker" && last.Time != nil {
			if *last.Time <= 270 {
				sawEarly = true
			}
			if *last.Time >= 330 {
				sawLate = true
			}
		}
	}
	if !sawEarly || !sawLate {
		t.Fatalf("expected both earliest-lap and longest-dwell intercepts, got sawEarly=%v sawLate=%v", sawEarly, sawLate)
	}
}
