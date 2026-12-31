package main

import (
	"math"
	"strings"
	"testing"

	"rios-sim/core"
)

func TestBossStrategyRegistryResolutionAndInactivity(t *testing.T) {
	// F5: Ordinary encounter (no linked rebirth) must activate zero strategies.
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
		HasOnHitCounter:  true,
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

func TestCardSealWindowsNoLongerActivateStrategy(t *testing.T) {
	// D1: CardSealAvoidance strategy has been removed; CardSealWindows alone must
	// not trigger any strategy binding.
	v := &Verdict{
		Won:     false,
		Elapsed: 400,
		CardSealWindows: []CardSealWindow{
			{Operator: "HighCostA", Start: 6.0, End: 26.0},
		},
	}
	if bindings := ResolveBossStrategies(buildEncounterFromVerdict(v)); len(bindings) != 0 {
		t.Fatalf("expected 0 bindings for CardSealWindows-only verdict, got %+v", bindings)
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
	weakMastery := sup
	weakMastery.Mastery = map[string]int{"1": 0, "2": 0, "3": 1}
	if !supportEntryStronger(weakMastery, sup) {
		t.Fatal("expected weaker mastery entry to be upgraded")
	}
	weakTrust := sup
	weakTrust.Trust = &trust50
	if !supportEntryStronger(weakTrust, sup) {
		t.Fatal("expected lower trust entry to be upgraded")
	}
	weakMod := sup
	weakMod.ModuleLevel = 1
	if !supportEntryStronger(weakMod, sup) {
		t.Fatal("expected weaker module entry to be upgraded")
	}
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

func makePRTSTestStage() *Stage {
	// 8x5 map: ranged tiles on row 1 (x=0..7) and row 2 (x=0..7), melee tiles on row 3 (x=0..7).
	// Primary boss sits at (2, 1).
	tiles := make([][]Tile, 5)
	for y := 0; y < 5; y++ {
		tiles[y] = make([]Tile, 8)
		for x := 0; x < 8; x++ {
			b := "NONE"
			if y == 1 || y == 2 {
				b = "RANGED"
			} else if y == 3 {
				b = "MELEE"
			}
			tiles[y][x] = Tile{Buildable: b}
		}
	}
	return &Stage{Map: StageMap{Width: 8, Height: 5, Tiles: tiles}}
}

func TestPRTSLinkedRebirthF1UnlandedSlotVacancyAndF1bFullFieldPivot(t *testing.T) {
	st := makePRTSTestStage()
	close1, close2 := 130.0, 260.0
	baseVerdict := func(landedCount int) (*Verdict, core.PlayPlan, []CandidateRow, map[string]opRoleInfo) {
		deploys := make([]core.DeployOrder, 10)
		state := make([]CandidateRow, 10)
		roles := map[string]opRoleInfo{}
		stints := make([]deploymentStint, 0, landedCount)
		// 0: Vanguard deployed at t=5s
		// 1: Sole Medic
		// 2: Sole Main Blocker
		// 3..7: Landed ranged DPS
		// 8..9: High-DPH Burst ops (unlanded in F1, landed in F1b)
		names := []string{"Vg1", "Med1", "Tank1", "Dps3", "Dps4", "Dps5", "Dps6", "Dps7", "Burst8", "Burst9"}
		for i, name := range names {
			pos := [2]int{i % 7, 1}
			if i == 0 || i == 2 {
				pos = [2]int{i, 3}
			} else if i >= 7 {
				pos = [2]int{i - 3, 2}
			}
			deploys[i] = core.DeployOrder{Operator: name, Position: pos, Direction: "Right", Skill: 3}
			state[i] = CandidateRow{
				Operator:    name,
				Position:    pos,
				Direction:   "Right",
				Skill:       3,
				Value:       100 + float64(i*20),
				baseCells:   [][2]int{{0, 0}, {1, 0}, {2, 0}, {0, -1}, {1, -1}},
				activeCells: [][2]int{{0, 0}, {1, 0}, {2, 0}, {0, -1}, {1, -1}},
			}
			r := opRoleInfo{DeployCost: 18}
			switch i {
			case 0:
				r = opRoleInfo{IsVanguard: true, IsMelee: true, Block: 2, Profession: "PIONEER", DeployCost: 11}
			case 1:
				r = opRoleInfo{Profession: "MEDIC", IsSupport: true, DeployCost: 18}
			case 2:
				r = opRoleInfo{IsMelee: true, Block: 3, Profession: "TANK", IsSupport: true, DeployCost: 22}
			case 8, 9:
				r = opRoleInfo{Burst: true, Profession: "CASTER", DeployCost: 30}
			default:
				r = opRoleInfo{Profession: "SNIPER", DeployCost: 16}
			}
			roles[name] = r
			if i < landedCount {
				stints = append(stints, deploymentStint{index: i, name: name, cell: pos, start: float64(5 + i*2), end: math.Inf(1)})
			}
		}
		v := &Verdict{
			Won:     false,
			Leaks:   0,
			Elapsed: 420.0,
			stints:  stints,
			bossTargets: map[int]*bossTargetProgress{
				0: {maxHP: 96000, effectiveHP: 96000, onHitCounter: true},
				1: {maxHP: 40000, effectiveHP: 40000, conditionalRebirth: true},
			},
			VulnerabilityWindows: []VulnerabilityWindow{
				{EnemyIndex: 0, Open: 80.0, Close: &close1, Cell: [2]int{2, 1}},
				{EnemyIndex: 0, Open: 210.0, Close: &close2, Cell: [2]int{2, 1}},
			},
		}
		return v, core.PlayPlan{Stage: "test_prts", Deploys: deploys}, state, roles
	}

	// F1: 10/10 in plan.Deploys, but 2 (Burst8, Burst9) failed to land -> landedOps=8 < MaxOps=10.
	// Tier 1 must generate valid moves using the unlanded Burst ops and strip their stale unlanded orders.
	v1, plan1, state1, roles1 := baseVerdict(8)
	enc1 := buildEncounterFromVerdict(v1)
	if !enc1.HasLinkedRebirth || !enc1.HasOnHitCounter {
		t.Fatalf("expected HasLinkedRebirth && HasOnHitCounter, got %+v", enc1)
	}
	bindings1 := ResolveBossStrategies(enc1)
	if len(bindings1) != 1 || bindings1[0].Family != FamilyPRTSLinkedRebirth {
		t.Fatalf("expected FamilyPRTSLinkedRebirth, got %+v", bindings1)
	}
	var moves1 []Move
	bindings1[0].Strategy.Propose(SearchView{
		Stage:       st,
		Seed:        scoredState{plan: &plan1, state: state1, v: v1},
		BaseCands:   state1,
		Roles:       roles1,
		RespawnByOp: map[string]float64{"Burst8": 70, "Burst9": 70},
		MaxOps:      10,
		Targets:     bindings1[0].Targets,
		Budget:      6,
	}, func(m Move) bool {
		moves1 = append(moves1, m)
		return true
	})
	if len(moves1) == 0 {
		t.Fatalf("F1 failed: expected Tier 1 moves when 2 of 10 deploys were unlanded, got 0")
	}
	// Verify stale unlanded auto-deploy for the chosen operator was replaced by timed window deploy(s).
	firstCand := moves1[0].Candidate
	if !strings.Contains(firstCand.label, "空位切窗") {
		t.Fatalf("F1 expected Tier 1 vacant/unlanded label, got %q", firstCand.label)
	}
	hasTimedBurst := false
	for _, d := range firstCand.plan.Deploys {
		if (d.Operator == "Burst8" || d.Operator == "Burst9") && d.Time != nil {
			hasTimedBurst = true
		}
	}
	if !hasTimedBurst {
		t.Fatalf("F1 expected timed window deploy for unlanded Burst op, got %+v", firstCand.plan.Deploys)
	}

	// F1b: 10/10 ALL landed and alive to 420s -> Tier 2 must produce Vacate & Pivot moves
	// and MUST NEVER retreat sole medic (Med1) or sole main blocker (Tank1).
	v2, plan2, state2, roles2 := baseVerdict(10)
	benchBurst := CandidateRow{
		Operator:    "BenchBurst",
		Position:    [2]int{1, 1},
		Direction:   "Right",
		Skill:       3,
		Value:       500,
		baseCells:   [][2]int{{0, 0}, {1, 0}, {2, 0}},
		activeCells: [][2]int{{0, 0}, {1, 0}, {2, 0}},
	}
	roles2["BenchBurst"] = opRoleInfo{Burst: true, Profession: "CASTER", DeployCost: 32}
	allCands2 := append(append([]CandidateRow{}, state2...), benchBurst)

	var moves2 []Move
	bindings1[0].Strategy.Propose(SearchView{
		Stage:       st,
		Seed:        scoredState{plan: &plan2, state: state2, v: v2},
		BaseCands:   allCands2,
		Roles:       roles2,
		RespawnByOp: map[string]float64{"Burst8": 70, "Burst9": 70, "BenchBurst": 70},
		MaxOps:      10,
		Targets:     bindings1[0].Targets,
		Budget:      12,
	}, func(m Move) bool {
		moves2 = append(moves2, m)
		return true
	})
	if len(moves2) == 0 {
		t.Fatalf("F1b failed: expected Tier 2 Vacate & Pivot moves when 10/10 ops are landed and alive, got 0")
	}
	sawVacate := false
	for _, m := range moves2 {
		if len(m.Candidate.plan.Retreats) > 0 {
			sawVacate = true
		}
		for _, r := range m.Candidate.plan.Retreats {
			if r.Operator == "Med1" || r.Operator == "Tank1" {
				t.Fatalf("F1b safety violation: vacated protected operator %s in move %q", r.Operator, m.Candidate.label)
			}
		}
	}
	if !sawVacate {
		t.Fatalf("F1b expected at least one Vacate & Pivot move with a RetreatOrder")
	}
}

func TestRankKeyF3ZeroLeakPriorityWithoutSealDistortion(t *testing.T) {
	// F3: A 0-leak baseline with seal rejects must still beat a leaky candidate
	// that avoided seals, and rankOf must not distort combat progress by seal rejects.
	zeroLeakWithSeal := &Verdict{
		Won:     false,
		Leaks:   0,
		Elapsed: 420,
		Kills:   107,
		DeployRejected: [][3]any{
			{14.0, "OpA", "干员处于源石封印状态"},
		},
		bossTargets: map[int]*bossTargetProgress{
			0: {maxHP: 96000, effectiveHP: 96000},
		},
	}
	leakyNoSeal := &Verdict{
		Won:        false,
		Leaks:      1,
		Elapsed:    420,
		Kills:      106,
		LeakEvents: [][3]any{{120.0, "mob", 1}},
		bossTargets: map[int]*bossTargetProgress{
			0: {maxHP: 96000, effectiveHP: 70000},
		},
	}
	if !rankOf(zeroLeakWithSeal).better(rankOf(leakyNoSeal)) {
		t.Fatal("F3 failed: 0-leak baseline must strictly outrank leaky candidate regardless of seal rejects")
	}

	// Same combat progress, different seal rejects -> neither should beat the other on seal rejects.
	zeroLeakNoSeal := *zeroLeakWithSeal
	zeroLeakNoSeal.DeployRejected = nil
	if rankOf(&zeroLeakNoSeal).better(rankOf(zeroLeakWithSeal)) || rankOf(zeroLeakWithSeal).better(rankOf(&zeroLeakNoSeal)) {
		t.Fatal("F3 failed: seal rejects must not distort rankKey comparison")
	}
}

func TestPRTSOnHitCounterF4PrefersHighDPHOverRapidChip(t *testing.T) {
	// F4: With HasOnHitCounter=true, Bias must reward high-DPH / bypass burst
	// and penalize low-penetration low-DPH rapid chip loadouts.
	enc := Encounter{
		HasLinkedRebirth: true,
		HasVulnWindows:   true,
		HasOnHitCounter:  true,
		BossTargets: map[int]EncounterTarget{
			0: {EnemyIndex: 0, ConditionalRebirth: false, EffectiveMaxHP: 96000, EffectiveHP: 96000},
			1: {EnemyIndex: 1, ConditionalRebirth: true, EffectiveMaxHP: 40000, EffectiveHP: 40000},
		},
	}
	bindings := ResolveBossStrategies(enc)
	if len(bindings) != 1 {
		t.Fatalf("expected 1 binding, got %d", len(bindings))
	}
	strat := bindings[0].Strategy
	ts := bindings[0].Targets

	highDPH := strat.Bias(Loadout{
		Operator:     "TrueBurst",
		BossCycleDmg: 45000,
		BossPenRatio: 0.95,
		EffectiveDPH: 3200,
		Burst:        true,
		Tags:         map[string]bool{"true_dmg": true},
	}, ts)
	rapidChip := strat.Bias(Loadout{
		Operator:     "RapidChip",
		BossCycleDmg: 8000,
		BossPenRatio: 0.10,
		EffectiveDPH: 450,
		Burst:        false,
		Tags:         map[string]bool{"phys_dps": true},
	}, ts)
	if highDPH.Bonus <= 0 {
		t.Fatalf("F4 expected positive bias for high-DPH true_dmg burst, got %+v", highDPH)
	}
	if rapidChip.Bonus >= 0 {
		t.Fatalf("F4 expected negative bias for low-pen low-DPH rapid chip, got %+v", rapidChip)
	}
}

func TestBarrageEscortBossStrategy(t *testing.T) {
	// Verdict with zero barrage waves must not activate FamilyBarrageEscort.
	plain := &Verdict{Won: false, Elapsed: 120}
	for _, b := range ResolveBossStrategies(buildEncounterFromVerdict(plain)) {
		if b.Family == FamilyBarrageEscort {
			t.Fatalf("did not expect %s on non-barrage verdict", FamilyBarrageEscort)
		}
	}

	// Verdict with Black Snake screen-barrage waves activates FamilyBarrageEscort.
	v := &Verdict{
		Won:      false,
		Elapsed:  250,
		Deployed: 8,
		Events: []Event{
			{T: 100.0, Kind: "main_reunion_bsnake_screen_start"},
			{T: 102.0, Kind: "main_reunion_bsnake_screen_wave"},
			{T: 105.0, Kind: "main_reunion_bsnake_screen_wave"},
			{T: 108.0, Kind: "main_reunion_bsnake_screen_wave"},
			{T: 111.0, Kind: "main_reunion_bsnake_screen_wave"},
		},
		CivilianLosses: []CivilianLoss{
			{Time: 109.0, Cell: [2]int{8, 2}},
		},
	}
	enc := buildEncounterFromVerdict(v)
	if !enc.HasScreenBarrage || !enc.HasCivilianLosses {
		t.Fatalf("expected HasScreenBarrage && HasCivilianLosses, got %+v", enc)
	}
	bindings := ResolveBossStrategies(enc)
	var found *Binding
	for i := range bindings {
		if bindings[i].Family == FamilyBarrageEscort {
			found = &bindings[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected %s binding to resolve", FamilyBarrageEscort)
	}

	if d := found.Strategy.Bias(Loadout{Tags: map[string]bool{"projectile_intercept": true}}, found.Targets); d.Bonus <= 0 {
		t.Fatalf("expected positive bias for projectile_intercept, got %+v", d)
	}
	if d := found.Strategy.Bias(Loadout{Tags: map[string]bool{"sniper": true}}, found.Targets); d.Bonus != 0 {
		t.Fatalf("expected zero bias for unrelated loadout, got %+v", d)
	}

	pk := found.Strategy.Progress(Trace{Verdict: v}, found.Targets)
	if pk.PrimaryProgress != 0.75 || pk.Bucket != 3 {
		t.Fatalf("expected Progress (0.75, 3), got %+v", pk)
	}

	vSafe := *v
	vSafe.CivilianLosses = nil
	pkSafe := found.Strategy.Progress(Trace{Verdict: &vSafe}, found.Targets)
	if pkSafe.PrimaryProgress != 1.0 || pkSafe.Bucket != 8 {
		t.Fatalf("expected safe Progress (1.0, 8), got %+v", pkSafe)
	}
}

func farmVerdict(hp float64, kills int) *Verdict {
	return &Verdict{Elapsed: 420, TimedOut: true, Kills: kills, bossTargets: map[int]*bossTargetProgress{
		3: {maxHP: 100, effectiveHP: hp, timeoutPenalty: true},
		8: {maxHP: 100, effectiveHP: 10, conditionalRebirth: true},
	}}
}

func TestLinkedDependentSteppingProgress(t *testing.T) {
	makeVerdict := func(hp float64) *Verdict {
		v := farmVerdict(100, 0)
		v.bossTargets[8].effectiveHP = hp
		v.VulnerabilityWindows = []VulnerabilityWindow{{EnemyIndex: 3}, {EnemyIndex: 8}}
		return v
	}
	base, chunk, unlock := makeVerdict(100), makeVerdict(50), makeVerdict(100)
	chunk.OperatorDeaths = 1
	unlock.VulnerabilityWindows = append(unlock.VulnerabilityWindows, VulnerabilityWindow{EnemyIndex: 3})
	if rankOf(base).bossProgressBucket != 0 || rankOf(chunk).bossProgressBucket != 1 || rankOf(unlock).bossProgressBucket != 4 {
		t.Fatal("unexpected stall, dependent damage or window bucket")
	}
	if !rankOf(chunk).better(rankOf(base)) || rankOf(base).better(rankOf(chunk)) {
		t.Fatal("one death outweighed dependent damage")
	}
	unlock.bossTargets[8].killedByPlayer = true
	if rankOf(unlock).bossProgressBucket != 7 || !rankOf(farmVerdict(90, 0)).better(rankOf(unlock)) {
		t.Fatal("dependent kill and second window should trail primary damage")
	}
	best := scoredState{state: []CandidateRow{{Operator: "base"}}, v: base}
	for _, v := range []*Verdict{chunk, unlock} {
		progress := (prtsLinkedRebirthStrategy{}).Progress(Trace{Verdict: v}, TargetSet{})
		if progress.PrimaryProgress <= 0 || progress.Bucket != rankOf(v).bossProgressBucket {
			t.Fatalf("strategy progress %+v", progress)
		}
		alt := scoredState{state: []CandidateRow{{Operator: "alt"}}, v: v}
		if seeds := bossEliteSeeds(best, []scoredState{alt}, map[string]bool{}); len(seeds) != 2 || seeds[1].v != v {
			t.Fatal("missing progress seed")
		}
	}
	for range 8 {
		unlock.VulnerabilityWindows = append(unlock.VulnerabilityWindows, VulnerabilityWindow{EnemyIndex: 3})
	}
	unlock.bossTargets[9] = &bossTargetProgress{conditionalRebirth: true, maxHP: 100, effectiveHP: 100}
	if math.Abs(unlock.linkedDependentSteppingProgress()-0.1275) > 1e-12 {
		t.Fatal("window cap or dependent average")
	}
	unlock.bossTargets[3].killedByPlayer = true
	if unlock.bossSearchProgress() != 1 {
		t.Fatal("rewarded progress after primary kill")
	}
	ordinary, noWindows, noPrimary := makeVerdict(50), makeVerdict(50), makeVerdict(50)
	delete(ordinary.bossTargets, 8)
	noWindows.VulnerabilityWindows = nil
	noPrimary.bossTargets[3].maxHP = 0
	for _, v := range []*Verdict{ordinary, noWindows, noPrimary} {
		if v.linkedDependentSteppingProgress() != 0 {
			t.Fatal("unexpected stepping progress")
		}
	}
}

func TestLinkedRank(t *testing.T) {
	farm, hit := farmVerdict(90, 99), farmVerdict(50, 85)
	for _, flags := range [][2]bool{{true, true}, {false, true}, {true, false}} {
		for _, v := range []*Verdict{farm, hit} {
			v.bossTargets[3].timeoutPenalty = flags[0]
			v.bossTargets[8].conditionalRebirth = flags[1]
		}
		if !rankOf(hit).better(rankOf(farm)) || rankOf(farm).better(rankOf(hit)) {
			t.Fatalf("farm outranked primary damage for %v", flags)
		}
	}
	hit.Leaks = 1
	if !rankOf(farm).better(rankOf(hit)) {
		t.Fatal("lost clean defense after timeout execution")
	}
}

func TestOrdinaryRank(t *testing.T) {
	farm, hit := farmVerdict(90, 99), farmVerdict(50, 85)
	for _, v := range []*Verdict{farm, hit} {
		delete(v.bossTargets, 8)
		v.bossTargets[3].timeoutPenalty = false
	}
	if rankOf(hit).bossProgressBucket <= rankOf(farm).bossProgressBucket || !rankOf(farm).better(rankOf(hit)) || rankOf(hit).better(rankOf(farm)) {
		t.Fatal("ordinary kill priority changed")
	}
}

func TestPRTSLowDPHBypass(t *testing.T) {
	s := prtsLinkedRebirthStrategy{hasOnHitCounter: true}
	if s.Bias(Loadout{BossCycleDmg: 50000, BossPenRatio: 1, Burst: true, EffectiveDPH: 800, Tags: map[string]bool{"true_dmg": true}}, TargetSet{PrimaryIndices: []int{3}}).Bonus > 0 {
		t.Fatal("low DPH bypass got a hit-counter bonus")
	}
}

func TestPRTSEarlyHitboxAndSuccessiveReturns(t *testing.T) {
	p := core.PlayPlan{Stage: "fixture", Deploys: []core.DeployOrder{{Operator: "late", Position: [2]int{4, 3}, Direction: "Right", Skill: 1}}}
	b := &bossTargetProgress{maxHP: 100, windowBoxes: map[int]bossHitbox{}}
	v := &Verdict{Elapsed: 400, bossTargets: map[int]*bossTargetProgress{1: b}, stints: []deploymentStint{{name: "late", cell: [2]int{4, 3}, start: 85, end: math.Inf(1)}}}
	for i, x := range []int{0, 7, 1, 6} {
		open := 30 + float64(i)*90
		closeAt := open + 30
		v.VulnerabilityWindows = append(v.VulnerabilityWindows, VulnerabilityWindow{EnemyIndex: 1, Occurrence: i + 1, Open: open, Close: &closeAt, Cell: [2]int{x, 4}})
		b.windowBoxes[i+1] = bossHitbox{x: float64(x), y: 1, halfW: 0.4, halfH: 0.4}
	}
	c := CandidateRow{Operator: "burst", Skill: 1, activeCells: [][2]int{{0, 0}}}
	var moves []Move
	prtsLinkedRebirthStrategy{}.Propose(SearchView{Stage: makePRTSTestStage(), Seed: scoredState{plan: &p, v: v}, BaseCands: []CandidateRow{c}, MaxOps: 2, RespawnByOp: map[string]float64{"burst": 45}, Budget: 1, Targets: TargetSet{PrimaryIndices: []int{1}}}, func(m Move) bool { moves = append(moves, m); return true })
	if len(moves) != 1 || len(moves[0].Candidate.plan.Deploys) != 5 {
		t.Fatalf("missing early cycle: %+v", moves)
	}
	for i, d := range moves[0].Candidate.plan.Deploys[1:] {
		w := v.VulnerabilityWindows[i]
		if d.Time == nil || *d.Time > w.Open+1 || !b.windowBoxes[i+1].covers(d.Position) {
			t.Fatalf("bad window %d: %+v", i, d)
		}
	}
}

func TestPRTSWaitsForSlotAndSeal(t *testing.T) {
	st := makePRTSTestStage()
	st.Options.CharacterLimit = 1
	p := core.PlayPlan{Stage: "fixture", Deploys: []core.DeployOrder{{Operator: "guard", Position: [2]int{4, 3}, Direction: "Right", Skill: 1}}}
	closeAt := 80.0
	v := &Verdict{Elapsed: 200, stints: []deploymentStint{{name: "guard", cell: [2]int{4, 3}, start: 1, end: 40}},
		VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 1, Open: 30, Close: &closeAt, Cell: [2]int{1, 1}}},
		CardSealWindows:      []CardSealWindow{{Operator: "burst", Start: 35, End: 50}}}
	c := CandidateRow{Operator: "burst", Skill: 1, activeCells: [][2]int{{0, 0}}}
	count := 0
	prtsLinkedRebirthStrategy{}.Propose(SearchView{Stage: st, Seed: scoredState{plan: &p, v: v}, BaseCands: []CandidateRow{c}, MaxOps: 2, Budget: 1, Targets: TargetSet{PrimaryIndices: []int{1}}}, func(m Move) bool {
		count++
		d := m.Candidate.plan.Deploys[1]
		if d.Time == nil || *d.Time <= 50 || *d.Time >= closeAt {
			t.Fatalf("blocked deploy: %+v", d)
		}
		return true
	})
	if count != 1 {
		t.Fatal("no move after slot and seal released")
	}
}

func TestPRTSFinalWindowExtensionPreservesReturns(t *testing.T) {
	first, second, end := 10.0, 110.0, 150.0
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "unlanded"}, {Operator: "burst", Time: &first}, {Operator: "burst", Time: &second}}, Retreats: []core.RetreatOrder{{Operator: "burst", Time: 30}, {Operator: "burst", Time: 120}}}
	v := farmVerdict(50, 10)
	v.stints = []deploymentStint{{name: "burst", start: first, end: 30}, {name: "burst", start: second, end: 120}}
	v.VulnerabilityWindows = []VulnerabilityWindow{{EnemyIndex: 3, Open: 20, Close: &end}}
	got := finalWindowExtensions(p, v)
	if len(got) != 1 || got[0].Retreats[0].Time != 30 || got[0].Retreats[1].Time != 150.5 || p.Retreats[1].Time != 120 {
		t.Fatalf("unexpected retreat edits %+v", got)
	}
	v.VulnerabilityWindows[0].EnemyIndex = 8
	if len(finalWindowExtensions(p, v)) != 0 {
		t.Fatal("extended on dependent window")
	}
}

func TestPRTSSpecialistRejectsShortWindowTail(t *testing.T) {
	for _, tc := range []struct {
		wait, remaining float64
		want            bool
	}{
		{5, 4.5, false}, {5, 11.99, false}, {5, 12, true}, {16, 21.99, false}, {16, 22, true},
	} {
		sk := windowSkill{wait: tc.wait}
		if sk.fits(100-tc.remaining, 100) != tc.want {
			t.Errorf("wait %v remaining %v: expected fits=%v", tc.wait, tc.remaining, tc.want)
		}
	}
	// Delaying entry until a seal expires must run the same check.
	closeAt := 80.0
	v := &Verdict{Elapsed: 180, VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 1, Open: 40, Close: &closeAt, Cell: [2]int{1, 1}}}, CardSealWindows: []CardSealWindow{{Operator: "burst", Start: 0, End: 72}}}
	p := core.PlayPlan{Stage: "fixture"}
	c := CandidateRow{Operator: "burst", Skill: 1, activeCells: [][2]int{{0, 0}}}
	prtsLinkedRebirthStrategy{}.Propose(SearchView{Stage: makePRTSTestStage(), Seed: scoredState{plan: &p, v: v}, BaseCands: []CandidateRow{c}, MaxOps: 1, Budget: 4, Targets: TargetSet{PrimaryIndices: []int{1}}}, func(m Move) bool { t.Fatalf("emitted sealed tail %+v", m); return false })
}

func TestPRTSSpecialistPromptRetreat(t *testing.T) {
	sk := windowSkill{wait: 5, duration: 6}
	const open, closeAt, cd, nextClose = 80.0, 130.0, 70.0, 190.0
	end := sk.burstEnd(open, closeAt, open-sk.wait)
	if end != 86.5 || !sk.fits(end+cd+.1, nextClose) || sk.fits(closeAt+.5+cd+.1, nextClose) {
		t.Fatalf("early retreat did not recover next window: %v", end)
	}
	if end := sk.burstEnd(open, closeAt, 95); end != 106.5 {
		t.Fatalf("late start ignored SP wait: %v", end)
	}
}

func TestPRTSStaggerOnlyRepeatedSpecialist(t *testing.T) {
	first, second := 30., 130.
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "guard"}, {Operator: "burst", Time: &first}, {Operator: "burst", Time: &second}}, Retreats: []core.RetreatOrder{{Operator: "burst", Time: 45}, {Operator: "burst", Time: 145}}}
	a := deploymentStint{name: "burst", start: second, end: 145}
	lane := clonePlan(p)
	lane.Deploys[1].Time = nil
	staggerWindowReturn(&lane, a)
	if len(lane.Deploys) != 3 || len(lane.Retreats) != 2 {
		t.Fatal("changed lane deployment")
	}
	staggerWindowReturn(&p, a)
	if len(p.Deploys) != 2 || p.Deploys[1].Time != &first || len(p.Retreats) != 1 || p.Retreats[0].Time != 45 {
		t.Fatalf("failed to stagger return %+v", p)
	}
}

func TestBossEliteSeedsCombinedProgress(t *testing.T) {
	seed := func(name string, hp float64) scoredState {
		return scoredState{state: []CandidateRow{{Operator: name}}, v: &Verdict{
			Elapsed: 420, Events: []Event{{Kind: "main_reunion_bsnake_screen_wave", T: 10}},
			VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 0, Open: 20}},
			bossTargets:          map[int]*bossTargetProgress{0: {maxHP: 100, effectiveHP: hp}, 1: {conditionalRebirth: true}},
		}}
	}
	low, high := seed("low", 90), seed("high", 10)
	if len(ResolveBossStrategies(buildEncounterFromVerdict(low.v))) != 2 {
		t.Fatal("expected both strategies")
	}
	got := bossEliteSeeds(seed("best", 100), []scoredState{low, high}, map[string]bool{})
	if len(got) != 2 || got[1].v != high.v {
		t.Fatalf("expected higher secondary progress, got %+v", got)
	}
}

func TestPRTSMedicWindowsAndPlateau(t *testing.T) {
	st := makePRTSTestStage()
	roster := prtsMedicRoster()
	var rows []CandidateRow
	roles := map[string]opRoleInfo{}
	for _, e := range roster.Entries {
		rows = append(rows, CandidateRow{Operator: e.Name, CharID: e.CharID, Skill: 2, SkillLevel: 7})
		roles[e.Name] = opRoleInfo{Profession: "MEDIC", IsSupport: true}
	}
	closeAt := 240.0
	v := &Verdict{VulnerabilityWindows: []VulnerabilityWindow{{Open: 150, Close: &closeAt, Cell: [2]int{2, 1}}}}
	plan := core.PlayPlan{Stage: "fixture"}
	view := SearchView{Stage: st, Seed: scoredState{plan: &plan, v: v}, Roles: roles, BaseCands: rows, Roster: roster, MaxOps: 1, Budget: 20}
	moves := func() []core.PlayPlan {
		var out []core.PlayPlan
		prtsLinkedRebirthStrategy{hasOnHitCounter: true}.Propose(view, func(m Move) bool {
			out = append(out, m.Candidate.plan)
			return true
		})
		return out
	}
	for _, tc := range []struct {
		leaks   int
		elapsed float64
		want    bool
	}{{2, 299.9, false}, {2, 300, true}, {3, 420, false}, {2, 420, true}} {
		v.Leaks, v.Elapsed = tc.leaks, tc.elapsed
		got := moves()
		if (len(got) > 0) != tc.want {
			t.Fatalf("%+v got %d plans, skills %+v", tc, len(got), windowSkills(st, roster, rows))
		}
		for _, p := range got {
			if len(p.Deploys) != 1 || p.Deploys[0].Operator != rows[0].Operator || p.Deploys[0].Time == nil {
				t.Fatalf("unexpected window deploys %+v", p.Deploys)
			}
		}
	}
	// A full field permits both proactive pivots and bench swaps, unless protected.
	pos := [2]int{6, 1}
	plan.Deploys = []core.DeployOrder{{Operator: rows[0].Operator, Position: pos, Direction: "Right", Skill: 2}}
	v.stints = []deploymentStint{{name: rows[0].Operator, cell: pos, start: 5, end: math.Inf(1)}}
	view.Seed.state = rows[:1]
	view.BaseCands = append(rows, CandidateRow{Operator: "bench", Skill: 1, activeCells: [][2]int{{0, 0}}})
	if got := moves(); len(got) != 0 {
		t.Fatalf("sole medic was displaced: %+v", got[0])
	}
	delete(roles, rows[0].Operator)
	if len(moves()) == 0 {
		t.Fatal("unprotected control had no moves")
	}
}

func TestRankTwoLeakBossProgress(t *testing.T) {
	low, high := farmVerdict(90, 10), farmVerdict(10, 10)
	low.Leaks, high.Leaks = 2, 2
	low.Elapsed, high.Elapsed = 300, 300
	a, b := rankOf(low), rankOf(high)
	if b.linkedSafe != 0 || b.linkedProgress != 0 || !b.better(a) || a.better(b) {
		t.Fatalf("unexpected ranks %+v %+v", a, b)
	}
	high.Life = 1
	for _, n := range []int{0, 1} {
		clean := farmVerdict(100, 0)
		clean.Leaks = n
		for _, multi := range []rankKey{b, rankOf(high)} {
			if !rankOf(clean).better(multi) || multi.better(rankOf(clean)) {
				t.Fatalf("%d leaks lost to two: %+v", n, multi)
			}
		}
	}
	high.Elapsed = 299.9
	if rankOf(high).bossProgressBucket != 0 {
		t.Fatal("early two-leak progress counted")
	}
}

func prtsMedicRoster() *core.RosterRead {
	lv := 7
	return &core.RosterRead{Entries: []core.RosterEntry{
		{Name: "凯尔希·思衡托", CharID: "char_1052_kalts2", Elite: 2, Level: 90, SkillLevel: &lv},
		{Name: "闪灵", CharID: "char_147_shining", Elite: 2, Level: 90, SkillLevel: &lv},
	}}
}

func TestPRTSFullSquadStalledDependent(t *testing.T) {
	st := makePRTSTestStage()
	state := []CandidateRow{
		{Operator: "starter", Position: [2]int{0, 3}, Direction: "Right", Skill: 1},
		{Operator: "pivot", Position: [2]int{0, 1}, Direction: "Right", Skill: 1, activeCells: [][2]int{{0, 0}}},
	}
	bench := CandidateRow{Operator: "reserve", Skill: 1, activeCells: [][2]int{{0, 0}}}
	p := planFromState("fixture", state, nil)
	st.Options.CharacterLimit = len(state)
	closeAt, primaryEnd := 300., 220.
	target := [2]int{3, 1}
	v := &Verdict{Elapsed: closeAt, Events: []Event{{Kind: "deploy", Who: "starter", T: 5}, {Kind: "deploy", Who: "pivot", T: 15}},
		VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 2, Open: 30, Close: &closeAt, Cell: target}, {EnemyIndex: 1, Open: 160, Close: &primaryEnd, Cell: [2]int{6, 1}}}}
	view := SearchView{Stage: st, Seed: scoredState{plan: &p, state: state, v: v}, BaseCands: append(state, bench), Roles: map[string]opRoleInfo{"starter": {IsVanguard: true}}, MaxOps: len(state), Budget: 3, Targets: TargetSet{PrimaryIndices: []int{1}}, RespawnByOp: map[string]float64{"pivot": 60}}
	var vacate, pivot, swap bool
	count := 0
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		count++
		c := m.Candidate
		squad := map[string]bool{}
		for _, row := range c.state {
			squad[row.Operator] = true
		}
		if err := c.plan.Validate(); err != nil || len(squad) != view.MaxOps || len(c.state) != view.MaxOps {
			t.Fatalf("invalid squad %+v: %v", c, err)
		}
		for _, d := range c.plan.Deploys {
			if !squad[d.Operator] {
				t.Fatalf("deployment outside squad: %+v", d)
			}
			if d.Time == nil || d.Position != target {
				continue
			}
			if len(c.plan.Retreats) == 0 {
				swap = d.Operator == "reserve"
				continue
			}
			r := c.plan.Retreats[0]
			switch r.Operator {
			case "starter":
				vacate = d.Operator == "reserve" && r.Time == 50 && *d.Time >= 50.5
			case "pivot":
				pivot = d.Operator == "pivot" && r.Time == 35 && *d.Time >= 95.5
			}
		}
		return true
	})
	if count != view.Budget || !vacate || !pivot || !swap {
		t.Fatalf("moves=%d vacate=%v pivot=%v swap=%v", count, vacate, pivot, swap)
	}
}

func TestPRTSStalledDependentSlotSealAndBurst(t *testing.T) {
	st := makePRTSTestStage()
	st.Options.CharacterLimit = 1
	roster := prtsMedicRoster()
	e := roster.Entries[1]
	c := CandidateRow{Operator: e.Name, CharID: e.CharID, Skill: 3, SkillLevel: 7, activeCells: [][2]int{{0, 0}}}
	state := []CandidateRow{{Operator: "guard", Position: [2]int{4, 3}, Direction: "Right", Skill: 1}}
	p := planFromState("fixture", state, nil)
	closeAt := 300.
	v := &Verdict{Elapsed: closeAt, Events: []Event{{Kind: "deploy", Who: "guard", T: 1}, {Kind: "death", Who: "guard", T: 40}},
		VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 2, Open: 30, Close: &closeAt, Cell: [2]int{2, 1}}},
		CardSealWindows:      []CardSealWindow{{Operator: c.Operator, Start: 35, End: 50}}}
	view := SearchView{Stage: st, Seed: scoredState{plan: &p, state: state, v: v}, Roster: roster, BaseCands: []CandidateRow{c}, MaxOps: 2, Budget: 2, Targets: TargetSet{PrimaryIndices: []int{1}}}
	sk := windowSkills(st, roster, view.BaseCands)[c.Operator][c.Skill]
	var burst, hold bool
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		p := m.Candidate.plan
		if len(p.Deploys) != 2 {
			return true
		}
		d := p.Deploys[1]
		if d.Time == nil || *d.Time != 50.1 || len(m.Candidate.state) != 2 {
			t.Fatalf("bad entry %+v", p)
		}
		if len(p.Retreats) == 0 {
			hold = true
		} else {
			burst = p.Retreats[0].Operator == c.Operator && p.Retreats[0].Time == sk.burstEnd(30, closeAt, *d.Time) && p.Retreats[0].Time < closeAt-5
		}
		return true
	})
	if !burst || !hold {
		t.Fatalf("burst=%v hold=%v skill=%+v", burst, hold, sk)
	}
}

func TestPRTSLinkedRebirthStalledDependentMultiTileFallback(t *testing.T) {
	st := makePRTSTestStage()
	cell := [2]int{3, 3}
	closeAt := 300.
	v := &Verdict{Elapsed: closeAt, VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 2, Open: 30, Close: &closeAt, Cell: cell}}}
	p := core.PlayPlan{Stage: "fixture"}
	c := CandidateRow{Operator: "burst", Skill: 1, activeCells: [][2]int{{0, 0}, {1, 0}}}
	view := SearchView{Stage: st, Seed: scoredState{plan: &p, v: v}, BaseCands: []CandidateRow{c}, Roles: map[string]opRoleInfo{c.Operator: {IsMelee: true}}, MaxOps: 1, Budget: 4, Targets: TargetSet{PrimaryIndices: []int{1}}}
	holds := map[[2]int]bool{}
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		plan := m.Candidate.plan
		if len(plan.Retreats) == 0 && len(plan.Deploys) == 1 {
			d := plan.Deploys[0]
			holds[d.Position] = true
		}
		return true
	})
	for _, dx := range []int{-1, 0, 1} {
		pos := [2]int{cell[0] + dx, cell[1]}
		if !holds[pos] {
			t.Errorf("missing hold at %v, got %v", pos, holds)
		}
	}
}

func TestPRTSLinkedRebirthTier1StalledDependentRoundRobin(t *testing.T) {
	st := makePRTSTestStage()
	cell := [2]int{st.Map.Width / 2, st.Map.Height / 2}
	end := float64(st.Map.Width * 30)
	v := &Verdict{Elapsed: end, VulnerabilityWindows: []VulnerabilityWindow{
		{EnemyIndex: 1, Open: end / 2, Close: &end, Cell: cell},
		{EnemyIndex: 2, Open: end / 4, Close: &end, Cell: cell},
	}}
	view := SearchView{
		Stage: st, Seed: scoredState{plan: &core.PlayPlan{Stage: t.Name()}, v: v},
		MaxOps: 3, Budget: 16, Targets: TargetSet{PrimaryIndices: []int{1}},
	}
	for i := 0; i < view.MaxOps; i++ {
		view.BaseCands = append(view.BaseCands, CandidateRow{
			Operator: string(rune('A' + i)), Skill: 1, activeCells: [][2]int{{0, 0}, {1, 0}, {2, 0}},
		})
	}

	var got []string
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		if strings.HasPrefix(m.Candidate.label, "策略清理联动目标") {
			got = append(got, m.Candidate.plan.Deploys[0].Operator)
		}
		return true
	})
	if len(got) != view.Budget/4 {
		t.Fatalf("expected four Tier 1 moves, got %v", got)
	}
	for i, op := range got {
		if want := view.BaseCands[i%view.MaxOps].Operator; op != want {
			t.Fatalf("move %d: want %s in priority rotation, got %v", i, want, got)
		}
	}
}
