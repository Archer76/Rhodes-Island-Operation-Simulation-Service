package main

import (
	"testing"

	"rios-sim/core"
)

func TestBossStrategyRegistryResolutionAndInactivity(t *testing.T) {
	// Ordinary encounter (no linked rebirth) must activate zero strategies.
	ordinary := Encounter{
		HasLinkedRebirth: false,
		HasVulnWindows:   true,
		BossTargets: map[int]EncounterTarget{
			0: {EnemyIndex: 0, ConditionalRebirth: false, EffectiveMaxHP: 50000, EffectiveHP: 50000},
		},
	}
	if bindings := ResolveBossStrategies(ordinary); len(bindings) != 0 {
		t.Fatalf("expected 0 bindings for ordinary encounter, got %d", len(bindings))
	}

	// Linked-rebirth encounter with primary + dependent boss activates PRTS family.
	linked := Encounter{
		HasLinkedRebirth: true,
		HasVulnWindows:   true,
		BossTargets: map[int]EncounterTarget{
			0: {EnemyIndex: 0, ConditionalRebirth: false, EffectiveMaxHP: 96000, EffectiveHP: 60000},
			1: {EnemyIndex: 1, ConditionalRebirth: true, EffectiveMaxHP: 40000, EffectiveHP: 40000},
		},
	}
	bindings := ResolveBossStrategies(linked)
	if len(bindings) != 1 || bindings[0].Family != FamilyPRTSLinkedRebirth {
		t.Fatalf("expected single %s binding, got %+v", FamilyPRTSLinkedRebirth, bindings)
	}
	ts := bindings[0].Targets
	if len(ts.PrimaryIndices) != 1 || ts.PrimaryIndices[0] != 0 || len(ts.DependentIndices) != 1 || ts.DependentIndices[0] != 1 {
		t.Fatalf("unexpected target partition: %+v", ts)
	}
}

func TestSupportEntryStrongerChecksAllTrainingAxes(t *testing.T) {
	trust100, trust50 := 100.0, 50.0
	sk7 := 7
	modID := "uniequip_002_test"
	sup := core.RosterEntry{
		Name:        "测试干员",
		Elite:       2,
		Level:       90,
		Trust:       &trust100,
		SkillLevel:  &sk7,
		Mastery:     map[string]int{"1": 3, "2": 3, "3": 3},
		Module:      &modID,
		ModuleLevel: 3,
	}
	// Equal elite/level but weaker mastery must be upgraded.
	weakMastery := sup
	weakMastery.Mastery = map[string]int{"1": 0, "2": 0, "3": 1}
	if !supportEntryStronger(weakMastery, sup) {
		t.Fatal("expected weaker mastery entry to be upgraded")
	}
	// Equal elite/level/mastery but lower trust must be upgraded.
	weakTrust := sup
	weakTrust.Trust = &trust50
	if !supportEntryStronger(weakTrust, sup) {
		t.Fatal("expected lower trust entry to be upgraded")
	}
	// Equal elite/level/mastery/trust but lower module level must be upgraded.
	weakMod := sup
	weakMod.ModuleLevel = 1
	if !supportEntryStronger(weakMod, sup) {
		t.Fatal("expected weaker module entry to be upgraded")
	}
	// Identical maxed entry should not be replaced unnecessarily.
	if supportEntryStronger(sup, sup) {
		t.Fatal("identical entry should not report stronger")
	}
}

func TestBossEliteSeedsPreservesIndependentLeakAndCycleLanes(t *testing.T) {
	mkState := func(leaks int, firstLeak float64, bossProg float64, retreats int, opName string) scoredState {
		p := core.PlayPlan{
			Stage:   "test",
			Deploys: []core.DeployOrder{{Operator: opName, Position: [2]int{1, 1}, Direction: "Right", Skill: 3}},
		}
		for i := 0; i < retreats; i++ {
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: opName, Time: float64(100 + i*50)})
		}
		v := &Verdict{
			Won:     false,
			Leaks:   leaks,
			Elapsed: 400,
			bossTargets: map[int]*bossTargetProgress{
				0: {maxHP: 100000, effectiveHP: 100000 * (1 - bossProg)},
			},
		}
		if leaks > 0 {
			v.LeakEvents = [][3]any{{firstLeak, "beta", 1}}
		}
		return scoredState{plan: &p, v: v, key: rankOf(v)}
	}

	best := mkState(1, 70.0, 0.35, 0, "A")
	leakRepair := mkState(0, 0, 0.10, 0, "B")
	highProg := mkState(1, 70.0, 0.60, 0, "C")
	cycleSeed := mkState(1, 70.0, 0.25, 1, "D")

	used := map[string]bool{}
	seeds := bossEliteSeeds(best, []scoredState{highProg, leakRepair, cycleSeed}, used)
	if len(seeds) < 4 {
		t.Fatalf("expected 4 protected lanes (best, leak, progress, cycle), got %d", len(seeds))
	}
	ops := map[string]bool{}
	for _, s := range seeds {
		ops[s.plan.Deploys[0].Operator] = true
	}
	for _, want := range []string{"A", "B", "C", "D"} {
		if !ops[want] {
			t.Fatalf("missing protected lane %s in seeds: %v", want, ops)
		}
	}
}

func TestCardSealAvoidanceBossStrategy(t *testing.T) {
	seals := []CardSealWindow{
		{Operator: "HighCostA", Start: 6.0, End: 26.0},
		{Operator: "HighCostB", Start: 6.0, End: 26.0},
	}
	v := &Verdict{
		Won:             false,
		Elapsed:         400,
		CardSealWindows: seals,
		stints: []deploymentStint{
			{index: 0, start: 2.0, end: 400},  // LowCost1 landed before seal
			{index: 1, start: 26.1, end: 400}, // HighCostA blocked until unseal
			{index: 2, start: 26.5, end: 400}, // LowCost2 delayed behind HighCostA
		},
	}
	enc := buildEncounterFromVerdict(v)
	if !enc.HasCardSeal || len(enc.CardSeals) != 2 {
		t.Fatalf("expected HasCardSeal=true with 2 windows, got %+v", enc)
	}
	bindings := ResolveBossStrategies(enc)
	found := false
	for _, b := range bindings {
		if b.Family == FamilyCardSealAvoidance {
			found = true
			t15 := 15.0
			plan := core.PlayPlan{
				Stage: "test",
				Deploys: []core.DeployOrder{
					{Operator: "LowCost1", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
					{Operator: "HighCostA", Position: [2]int{2, 1}, Direction: "Right", Skill: 3},
					{Operator: "LowCost2", Position: [2]int{3, 1}, Direction: "Right", Skill: 2},
					{Operator: "HighCostB", Position: [2]int{4, 1}, Direction: "Right", Skill: 3, Time: &t15},
				},
			}
			var got []Move
			b.Strategy.Propose(SearchView{
				Seed:   scoredState{plan: &plan, v: v},
				Budget: 4,
			}, func(m Move) bool {
				got = append(got, m)
				return true
			})
			if len(got) != 1 {
				t.Fatalf("expected 1 deferred-seal move, got %d", len(got))
			}
			deps := got[0].Candidate.plan.Deploys
			if len(deps) != 4 {
				t.Fatalf("expected 4 deploys preserved, got %d", len(deps))
			}
			// Unsealed low-cost ops stay at front with Time == nil
			if deps[0].Operator != "LowCost1" || deps[0].Time != nil || deps[1].Operator != "LowCost2" || deps[1].Time != nil {
				t.Fatalf("expected unsealed ops first with Time==nil, got %+v %+v", deps[0], deps[1])
			}
			// Sealed high-cost ops are deferred strictly past End+0.5s (26.5s)
			for _, d := range deps[2:] {
				if d.Time == nil || *d.Time < 26.5 {
					t.Fatalf("expected sealed op %s deferred >=26.5s, got time=%v", d.Operator, d.Time)
				}
			}
		}
	}
	if !found {
		t.Fatalf("expected FamilyCardSealAvoidance binding resolved")
	}
}
