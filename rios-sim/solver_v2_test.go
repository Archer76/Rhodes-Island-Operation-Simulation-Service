package main

import (
	"context"
	"testing"

	"rios-sim/core"
)

func TestSolverV2_OrderAwareDedupePreservesVanguardLead(t *testing.T) {
	vanguard := CandidateRow{Operator: "桃金娘", Position: [2]int{2, 2}, Direction: "Right", Skill: 1}
	coreOp := CandidateRow{Operator: "圣聆初雪", Position: [2]int{5, 6}, Direction: "Left", Skill: 2}

	k1 := stateOrderAwareDedupeKey([]CandidateRow{vanguard, coreOp})
	k2 := stateOrderAwareDedupeKey([]CandidateRow{coreOp, vanguard})
	if k1 == k2 {
		t.Fatalf("expected different dedupe keys for vanguard-first vs core-first, got same %q", k1)
	}
}

func TestSolverV2_VanguardPrependAndFailureFallback(t *testing.T) {
	coreOp := CandidateRow{Operator: "圣聆初雪", Position: [2]int{5, 6}, Direction: "Left", Skill: 2}
	vg := CandidateRow{Operator: "桃金娘", Position: [2]int{2, 2}, Direction: "Right", Skill: 1}
	fallback := CandidateRow{Operator: "冻河", Position: [2]int{6, 2}, Direction: "Right", Skill: 2}

	roles := map[string]opRoleInfo{
		"桃金娘":  {Profession: "PIONEER", IsVanguard: true},
		"圣聆初雪": {Profession: "CASTER"},
		"冻河":   {Profession: "MEDIC", IsSupport: true},
	}
	seed := scoredState{
		state: []CandidateRow{coreOp},
		v:     &Verdict{Won: false, Leaks: 1, LeakEvents: [][3]any{{10.0, "enemy_1", 1}}},
	}

	states, tried := expandDepthStatesV2([]scoredState{seed}, []CandidateRow{vg}, []CandidateRow{fallback}, roles, nil)
	if tried != 3 || len(states) != 3 {
		t.Fatalf("expected 3 states (append vg, prepend vg, fallback), got tried=%d len=%d", tried, len(states))
	}
	foundPrepend := false
	foundFallback := false
	for _, s := range states {
		if len(s) == 2 && s[0].Operator == "桃金娘" && s[1].Operator == "圣聆初雪" {
			foundPrepend = true
		}
		if len(s) == 2 && s[1].Operator == "冻河" {
			foundFallback = true
		}
	}
	if !foundPrepend {
		t.Fatalf("expected vanguard prepend state [桃金娘, 圣聆初雪]")
	}
	if !foundFallback {
		t.Fatalf("expected failure-guided fallback state with 冻河")
	}
}

func TestSolverV2_DiverseBeamProtectsUtilitySlot(t *testing.T) {
	roles := map[string]opRoleInfo{
		"DPS1": {Profession: "SNIPER"},
		"DPS2": {Profession: "CASTER"},
		"DPS3": {Profession: "WARRIOR"},
		"桃金娘":  {Profession: "PIONEER", IsVanguard: true},
	}
	mk := func(op string, kills int) scoredState {
		return scoredState{
			key:   rankKey{stars: 0, life: 3, kills: kills},
			state: []CandidateRow{{Operator: op}},
			v:     &Verdict{Won: false, Life: 3, Kills: kills},
		}
	}
	uniq := []scoredState{mk("DPS1", 20), mk("DPS2", 18), mk("DPS3", 15), mk("桃金娘", 0)}
	kept := selectDiverseBeamV2(uniq, 3, roles)
	if len(kept) != 3 {
		t.Fatalf("expected beam size 3, got %d", len(kept))
	}
	if kept[2].state[0].Operator != "桃金娘" {
		t.Fatalf("expected utility slot to preserve 桃金娘, got %s", kept[2].state[0].Operator)
	}
}

func TestSolverV2_AblateThreeStarPlanRemovesRedundantOps(t *testing.T) {
	// 假设只要包含 A 和 C 就能 3★，B 和 D 是冗余干员
	a := CandidateRow{Operator: "A"}
	b := CandidateRow{Operator: "B"}
	c := CandidateRow{Operator: "C"}
	d := CandidateRow{Operator: "D"}

	best := scoredState{
		key:   rankKey{stars: 3, life: 3, kills: 10},
		state: []CandidateRow{a, b, c, d},
		v:     &Verdict{Won: true, Leaks: 0, Life: 3, Kills: 10},
	}
	eval := func(_ context.Context, seq []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
		hasA, hasC := false, false
		for _, x := range seq {
			if x.Operator == "A" {
				hasA = true
			}
			if x.Operator == "C" {
				hasC = true
			}
		}
		if hasA && hasC {
			return &core.PlayPlan{Title: "ok"}, &Verdict{Won: true, Leaks: 0, Life: 3, Kills: 10}, "", nil
		}
		return &core.PlayPlan{}, &Verdict{Won: false, Leaks: 1, Life: 2, Kills: 5}, "", nil
	}

	reduced, evals := ablateThreeStarPlan(context.Background(), best, 1, eval)
	if len(reduced.state) != 2 {
		t.Fatalf("expected 2 operators after ablation, got %d (%+v)", len(reduced.state), reduced.state)
	}
	if evals == 0 {
		t.Fatalf("expected ablation to run evaluations")
	}
}

func TestSolverV2_S1DescriptionFilterRealSkills(t *testing.T) {
	skillTable, err := LoadSkillTable()
	if err != nil {
		t.Skipf("skill_table unavailable: %v", err)
	}
	chars, err := loadCharTable()
	if err != nil {
		t.Skipf("char_table unavailable: %v", err)
	}
	// 从真实 character_table 取桃金娘（char_151_myrtle）与塞雷娅（char_202_demkni）的 S1，验证纯文字描述/类型自动识别
	myrtle, ok := loadSolverCharMeta(chars, "char_151_myrtle")
	if !ok || len(myrtle.Skills) == 0 || !shouldIncludeS1ByDescription(skillTable, myrtle.Skills[0].SkillID) {
		t.Fatalf("expected 桃金娘 S1 (%+v) to be included", myrtle.Skills)
	}
	saria, ok := loadSolverCharMeta(chars, "char_202_demkni")
	if !ok || len(saria.Skills) == 0 || !shouldIncludeS1ByDescription(skillTable, saria.Skills[0].SkillID) {
		t.Fatalf("expected 塞雷娅 S1 (%+v) to be included", saria.Skills)
	}
	if shouldIncludeS1ByDescription(skillTable, "skcom_atk_up[3]") {
		t.Fatalf("did not expect plain manual atk_up S1 to be included")
	}
}

func TestSolverV2_YituliuSkillPriorDistinguishesSingleDualAndTripleCore(t *testing.T) {
	priors := loadYituliuSkillPriors()
	if len(priors) == 0 {
		t.Skip("data/yituliu_operator_stats.json not present")
	}
	chars, err := loadCharTable()
	if err != nil {
		t.Skipf("char_table unavailable: %v", err)
	}
	skillTable, _ := LoadSkillTable()

	// 1. 维什戴尔（六星）：S3 第一主推
	wisdelMeta, _ := loadSolverCharMeta(chars, "char_1035_wisdel")
	wSlots := selectPreferredSkillSlots(priors, skillTable, "char_1035_wisdel", wisdelMeta, 2, false)
	if len(wSlots) == 0 || wSlots[0] != 3 {
		t.Fatalf("expected 维什戴尔 primary skill S3, got %v", wSlots)
	}
	// 2. 圣聆初雪（六星双核）：S2 第一主推，同时必须保留 S3 备选（不被一图流单边高专三率裁掉）
	sbellMeta, _ := loadSolverCharMeta(chars, "char_1046_sbell2")
	sSlots := selectPreferredSkillSlots(priors, skillTable, "char_1046_sbell2", sbellMeta, 2, false)
	hasS3 := false
	for _, s := range sSlots {
		if s == 3 {
			hasS3 = true
		}
	}
	if len(sSlots) < 2 || sSlots[0] != 2 || !hasS3 {
		t.Fatalf("expected 圣聆初雪 dual-core [2, 3], got %v", sSlots)
	}
	// 3. 四星桃金娘：非六星直接返回 nil，沿用默认技能不走一图流展开
	myrtleMeta, _ := loadSolverCharMeta(chars, "char_151_myrtle")
	mSlots := selectPreferredSkillSlots(priors, skillTable, "char_151_myrtle", myrtleMeta, 2, false)
	if len(mSlots) != 0 {
		t.Fatalf("expected non-6-star 桃金娘 to skip multi-skill expansion (use default), got %v", mSlots)
	}
	// 4. 凯尔希（六星）：S3 主推 + S2 备选
	kaltsMeta, _ := loadSolverCharMeta(chars, "char_003_kalts")
	kSlots := selectPreferredSkillSlots(priors, skillTable, "char_003_kalts", kaltsMeta, 2, false)
	if len(kSlots) < 2 || kSlots[0] != 3 || kSlots[1] != 2 {
		t.Fatalf("expected 凯尔希 dual-core [3 2], got %v", kSlots)
	}
	// 5. 冻河（char_4244_tocka）S2 自动识别为全员自动开技能赋能者，且触发输出优先选技模式
	tockaMeta, ok := loadSolverCharMeta(chars, "char_4244_tocka")
	if !ok {
		t.Skip("char_4244_tocka not in character_table")
	}
	if slot := findAutoSkillEnablerSlot(skillTable, tockaMeta, 2); slot != 2 {
		t.Fatalf("expected 冻河 auto-skill enabler slot 2, got %d", slot)
	}
	tSlots := selectPreferredSkillSlots(priors, skillTable, "char_4244_tocka", tockaMeta, 2, true)
	if len(tSlots) == 0 || tSlots[0] != 2 {
		t.Fatalf("expected 冻河 primary skill S2 in enabler mode, got %v", tSlots)
	}
	// 冻河协同模式下，输出优先选技应把高输出技能排在首位（如维什戴尔 S3、凯尔希 S3）
	kOffense := selectPreferredSkillSlots(priors, skillTable, "char_003_kalts", kaltsMeta, 2, true)
	if len(kOffense) == 0 || kOffense[0] != 3 {
		t.Fatalf("expected 凯尔希 offense-priority primary S3 with 冻河 S2, got %v", kOffense)
	}
}

func TestSolverV2_FailureGuidedSkillSwap(t *testing.T) {
	coreOp := CandidateRow{Operator: "圣聆初雪", Position: [2]int{5, 6}, Direction: "Left", Skill: 2, Mastery: 3, SkillLevel: 10}
	seed := scoredState{
		state: []CandidateRow{coreOp},
		v:     &Verdict{Won: false, Leaks: 1, LeakEvents: [][3]any{{15.0, "enemy_1", 1}}},
	}
	altSkills := map[string][]altSkillChoice{
		"圣聆初雪": {{Skill: 2, Mastery: 3, SkillLevel: 10}, {Skill: 3, Mastery: 0, SkillLevel: 7}},
	}
	states, _ := expandDepthStatesV2([]scoredState{seed}, nil, nil, map[string]opRoleInfo{}, altSkills)
	if len(states) != 1 || len(states[0]) != 1 || states[0][0].Skill != 3 || states[0][0].SkillLevel != 7 || states[0][0].Mastery != 0 {
		t.Fatalf("expected in-place skill swap to S3 with synced SkillLevel=7 Mastery=0, got %+v", states)
	}
}

func TestSolverV2_SkillSwapSyncsSkillLevelWithRoster(t *testing.T) {
	chars, err := loadCharTable()
	if err != nil {
		t.Skipf("char_table unavailable: %v", err)
	}
	tockaMeta, ok := loadSolverCharMeta(chars, "char_4244_tocka")
	if !ok || len(tockaMeta.Skills) < 3 {
		t.Skip("char_4244_tocka unavailable")
	}
	baseLv := 7
	roster := &core.RosterRead{
		Entries: []core.RosterEntry{
			{
				Name:       "冻河",
				Elite:      2,
				SkillLevel: &baseLv,
				Mastery: map[string]int{
					tockaMeta.Skills[1].SkillID: 0, // S2 未专精 => Lv7
					tockaMeta.Skills[2].SkillID: 3, // S3 专三 => Lv10
				},
			},
		},
	}
	// 初始候选来自 S3（SkillLevel=10, Mastery=3），展开后切到 S2 时 SkillLevel 必须同步为 7
	expanded := expandMultiSkillCandidates([]CandidateRow{
		{Operator: "冻河", CharID: "char_4244_tocka", Position: [2]int{3, 3}, Direction: "Right", Skill: 3, Mastery: 3, SkillLevel: 10},
	}, SolveQuery{}, roster)
	if len(expanded) == 0 {
		t.Fatalf("expected expanded candidates")
	}
	for _, c := range expanded {
		sid := tockaMeta.Skills[c.Skill-1].SkillID
		lv := c.SkillLevel
		d := core.DeployOrder{Operator: c.Operator, Skill: c.Skill, Mastery: c.Mastery, MasterySet: true, SkillLevel: &lv}
		if _, _, err := core.ResolveSkillTraining(d, &roster.Entries[0], sid); err != nil {
			t.Fatalf("skill training conflict after multi-skill expansion (slot=%d lv=%d m=%d): %v", c.Skill, c.SkillLevel, c.Mastery, err)
		}
	}
}

func TestSolverV2_OffensePriorityAvoidsWeakS1(t *testing.T) {
	chars, err := loadCharTable()
	if err != nil {
		t.Skipf("char_table unavailable: %v", err)
	}
	skillTable, err := LoadSkillTable()
	if err != nil {
		t.Skipf("skill_table unavailable: %v", err)
	}
	priors := loadYituliuSkillPriors()
	for _, tc := range []struct {
		name   string
		charID string
	}{
		{"圣聆初雪", "char_1046_sbell2"},
		{"提丰", "char_2012_typhon"},
		{"阿斯卡纶", "char_4132_ascln"},
	} {
		meta, ok := loadSolverCharMeta(chars, tc.charID)
		if !ok {
			t.Skipf("%s (%s) not in character_table", tc.name, tc.charID)
		}
		slots := selectPreferredSkillSlots(priors, skillTable, tc.charID, meta, 2, true)
		if len(slots) == 0 {
			t.Fatalf("%s returned empty skill slots in offensePriority mode", tc.name)
		}
		if slots[0] == 1 {
			t.Fatalf("%s should NOT pick weak S1 as primary in 冻河 S2 offensePriority mode, got %v", tc.name, slots)
		}
		t.Logf("%s offensePriority slots = %v", tc.name, slots)
	}
}

func TestSolverV2_EarlyLeakAndUndeployedFrontInsert(t *testing.T) {
	sbell := CandidateRow{Operator: "圣聆初雪", Position: [2]int{4, 4}, Direction: "Right", Skill: 3}
	tocka := CandidateRow{Operator: "冻河", Position: [2]int{1, 5}, Direction: "Right", Skill: 2}
	ascln := CandidateRow{Operator: "阿斯卡纶", Position: [2]int{3, 4}, Direction: "Left", Skill: 2}

	seed := scoredState{
		state: []CandidateRow{sbell, tocka},
		v: &Verdict{
			Won:        false,
			Elapsed:    37.1,
			Deployed:   1, // 队尾冻河未能在失败前落地
			Leaks:      2,
			LeakEvents: [][3]any{{35.0, "enemy_1", 1}, {37.1, "enemy_2", 1}},
		},
	}
	roles := map[string]opRoleInfo{
		"圣聆初雪": {Profession: "CASTER", DeployCost: 24, IsMelee: false},
		"冻河":   {Profession: "SUPPORT", DeployCost: 16, IsMelee: false, IsAutoSkillEnabler: true},
		"阿斯卡纶": {Profession: "SPECIAL", DeployCost: 21, IsMelee: true},
	}
	states, _ := expandDepthStatesV2([]scoredState{seed}, []CandidateRow{ascln}, nil, roles, nil)

	foundMeleeHead := false
	foundCheaperReorder := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "阿斯卡纶" && st[1].Operator == "圣聆初雪" && st[2].Operator == "冻河" {
			foundMeleeHead = true
		}
		if len(st) == 2 && st[0].Operator == "冻河" && st[1].Operator == "圣聆初雪" {
			foundCheaperReorder = true
		}
	}
	if !foundMeleeHead {
		t.Fatalf("expected early-leak front insertion [阿斯卡纶, 圣聆初雪, 冻河], got %d states", len(states))
	}
	if !foundCheaperReorder {
		t.Fatalf("expected undeployed cheaper-op head promotion [冻河, 圣聆初雪], got %d states", len(states))
	}
}
