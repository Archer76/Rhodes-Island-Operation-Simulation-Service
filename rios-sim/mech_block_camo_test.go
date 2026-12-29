package main

import (
	"encoding/json"
	"math"
	"testing"
)

func loadRealTalentsForMechTest(t *testing.T, charID string, elite, potential int) []resolvedTalent {
	t.Helper()
	chdirRepoRootForData(t)
	table, err := loadCharTable()
	if err != nil {
		t.Fatalf("loadCharTable: %v", err)
	}
	raw, ok := table[charID]
	if !ok {
		t.Fatalf("char %s not found in character_table.json", charID)
	}
	var char struct {
		Talents []json.RawMessage `json:"talents"`
	}
	if err := json.Unmarshal(raw, &char); err != nil {
		t.Fatalf("unmarshal %s talents: %v", charID, err)
	}
	return resolveTalents(char.Talents, elite, 1, potential)
}

func TestMechBlockCamo_Kalts2BlockOverrideAndRadius(t *testing.T) {
	talents := loadRealTalentsForMechTest(t, kalts2CharID, 2, 1)
	var t1 *resolvedTalent
	for i := range talents {
		if talents[i].Name == "遗尘守望" {
			t1 = &talents[i]
			break
		}
	}
	if t1 == nil {
		t.Fatalf("expected 凯尔希·思衡托 talent 遗尘守望, got %+v", talents)
	}

	rules, exact := ParseBlockOverrideRules("talent", t1.RawDescription, t1.Blackboard)
	if !exact || len(rules) != 1 {
		t.Fatalf("expected exact 遗尘守望 block_override rule, exact=%v rules=%+v", exact, rules)
	}
	if !SemanticBlockOverrideClaimed("talent", t1.RawDescription, t1.Blackboard) {
		t.Fatal("expected SemanticBlockOverrideClaimed=true for 遗尘守望")
	}
	r := rules[0]
	if r.Mode != BlockOverrideDelta || r.Value != 1 || r.Condition != BlockCondAlways {
		t.Fatalf("unexpected 遗尘守望 rule: %+v", r)
	}
	if math.Abs(r.BlockRadiusScale-0.23) > 1e-6 {
		t.Fatalf("expected block_radius_scale=0.23, got %v", r.BlockRadiusScale)
	}

	// Real combat blocking test:
	// Base BlockCnt=1, with 遗尘守望 -> effective limit=2, capture radius = 0.35 * 1.23 = 0.4305.
	kalts := &operator{
		spec: OperatorSpec{
			CharID:   kalts2CharID,
			Name:     "凯尔希·思衡托",
			MaxHP:    2500,
			BlockCnt: 1,
		},
		hp:   2500,
		cell: [2]float64{2, 1},
	}
	state := NewMechBlockCamoState(&MechBlockCamoConfig{BlockOverrides: rules})
	state.OnDeploy(kalts, 0)

	if got := EffectiveBlockLimit(kalts, kalts.spec.BlockCnt, state); got != 2 {
		t.Fatalf("expected effective block limit 2, got %d", got)
	}

	// Enemy A at distance 0.40 (> default positionTol 0.35, <= expanded 0.4305).
	enemyA := newEnemy(SpawnSpec{EnemyID: "eA", Name: "源石虫A", HP: 500}, 1, [2]float64{2.40, 1.0}, nil)
	enemyB := newEnemy(SpawnSpec{EnemyID: "eB", Name: "源石虫B", HP: 500}, 2, [2]float64{2.20, 1.0}, nil)
	enemyC := newEnemy(SpawnSpec{EnemyID: "eC", Name: "源石虫C", HP: 500}, 3, [2]float64{2.05, 1.0}, nil)

	// Without 遗尘守望 state, Enemy A at 0.40 is NOT blocked, and only 1 enemy (B) can be blocked.
	UpdateDynamicBlocking([]*operator{kalts}, []*enemy{enemyA, enemyB, enemyC}, nil)
	if enemyA.blockedBy != nil {
		t.Fatalf("without block_radius_scale, enemy at dist 0.40 must NOT be blocked")
	}
	if enemyB.blockedBy != kalts || enemyC.blockedBy != nil {
		t.Fatalf("without block_cnt+1, expected only enemyB blocked; got B=%v C=%v", enemyB.blockedBy, enemyC.blockedBy)
	}

	// Reset and run with 遗尘守望 state.
	EnforceDynamicBlockLimit(kalts, 0)
	stateOf := func(o *operator) *MechBlockCamoState {
		if o == kalts {
			return state
		}
		return nil
	}
	UpdateDynamicBlocking([]*operator{kalts}, []*enemy{enemyA, enemyB, enemyC}, stateOf)
	if enemyA.blockedBy != kalts {
		t.Fatalf("with 遗尘守望 block_radius_scale=0.23, enemyA at dist 0.40 must be blocked")
	}
	if enemyB.blockedBy != kalts {
		t.Fatalf("with 遗尘守望 block_cnt+1 (limit=2), enemyB must also be blocked")
	}
	if enemyC.blockedBy != nil {
		t.Fatalf("enemyC must remain unblocked once limit=2 is full")
	}
}

func TestMechBlockCamo_AkafyuDynamicBlockReleaseOnSkill(t *testing.T) {
	chdirRepoRootForData(t)
	meta, err := SkillMetaFor("skchr_akafyu_1", 7)
	if err != nil {
		t.Fatalf("SkillMetaFor(skchr_akafyu_1): %v", err)
	}
	rules, exact := ParseBlockOverrideRules("skill", meta.RawDescription, meta.Blackboard)
	if !exact || len(rules) != 1 {
		t.Fatalf("expected exact skchr_akafyu_1 block_override rule, exact=%v rules=%+v", exact, rules)
	}
	if rules[0].Mode != BlockOverrideSet || rules[0].Value != 0 || rules[0].Condition != BlockCondSkillActive {
		t.Fatalf("unexpected skchr_akafyu_1 rule: %+v", rules[0])
	}

	op := &operator{
		spec: OperatorSpec{CharID: "char_475_akafyu", Name: "赤冬", MaxHP: 2000, BlockCnt: 2},
		hp:   2000,
		cell: [2]float64{3, 2},
	}
	state := NewMechBlockCamoState(&MechBlockCamoConfig{BlockOverrides: rules})
	state.OnDeploy(op, 0)
	stateOf := func(o *operator) *MechBlockCamoState { return state }

	e1 := newEnemy(SpawnSpec{EnemyID: "e1", Name: "敌人1", HP: 1000}, 1, [2]float64{3.1, 2.0}, nil)
	e2 := newEnemy(SpawnSpec{EnemyID: "e2", Name: "敌人2", HP: 1000}, 2, [2]float64{3.0, 2.1}, nil)

	// Skill inactive: blocks both e1 and e2.
	UpdateDynamicBlocking([]*operator{op}, []*enemy{e1, e2}, stateOf)
	if len(op.blocking) != 2 || e1.blockedBy != op || e2.blockedBy != op {
		t.Fatalf("expected 2 enemies blocked before skill, got %d", len(op.blocking))
	}

	// Skill activates -> 阻挡数变为0 -> MUST immediately release both enemies!
	op.skillActive = true
	state.OnSkillActivate(op, false, 1.0)
	UpdateDynamicBlocking([]*operator{op}, []*enemy{e1, e2}, stateOf)
	if len(op.blocking) != 0 || e1.blockedBy != nil || e2.blockedBy != nil {
		t.Fatalf("expected all enemies released when block limit drops to 0, blocking=%d e1=%v e2=%v",
			len(op.blocking), e1.blockedBy, e2.blockedBy)
	}

	// Skill deactivates -> restores block limit 2 and re-acquires enemies.
	op.skillActive = false
	state.OnSkillDeactivate(op)
	UpdateDynamicBlocking([]*operator{op}, []*enemy{e1, e2}, stateOf)
	if len(op.blocking) != 2 {
		t.Fatalf("expected 2 enemies blocked after skill ends, got %d", len(op.blocking))
	}

	// Partial shrink test (LIFO): limit 3 -> 2 releases e3 while keeping e1 & e2.
	opBuffed := &operator{
		spec: OperatorSpec{CharID: "guard", Name: "测试重装", MaxHP: 3000, BlockCnt: 2},
		hp:   3000,
		cell: [2]float64{5, 2},
	}
	buffState := NewMechBlockCamoState(&MechBlockCamoConfig{
		BlockOverrides: []BlockOverrideRule{
			{ID: "skill_plus1", Mode: BlockOverrideDelta, Value: 1, Condition: BlockCondSkillActive},
		},
	})
	opBuffed.skillActive = true
	b1 := newEnemy(SpawnSpec{EnemyID: "b1", HP: 500}, 10, [2]float64{5, 2}, nil)
	b2 := newEnemy(SpawnSpec{EnemyID: "b2", HP: 500}, 11, [2]float64{5, 2}, nil)
	b3 := newEnemy(SpawnSpec{EnemyID: "b3", HP: 500}, 12, [2]float64{5, 2}, nil)
	UpdateDynamicBlocking([]*operator{opBuffed}, []*enemy{b1, b2, b3}, func(*operator) *MechBlockCamoState { return buffState })
	if len(opBuffed.blocking) != 3 {
		t.Fatalf("expected 3 enemies blocked during +1 skill, got %d", len(opBuffed.blocking))
	}
	opBuffed.skillActive = false
	UpdateDynamicBlocking([]*operator{opBuffed}, []*enemy{b1, b2, b3}, func(*operator) *MechBlockCamoState { return buffState })
	if len(opBuffed.blocking) != 2 || b1.blockedBy != opBuffed || b2.blockedBy != opBuffed || b3.blockedBy != nil {
		t.Fatalf("expected LIFO release of b3 on shrink from 3->2, got len=%d b1=%v b2=%v b3=%v",
			len(opBuffed.blocking), b1.blockedBy, b2.blockedBy, b3.blockedBy)
	}
}

func TestMechBlockCamo_CamouflageLifecycleAndTargeting(t *testing.T) {
	chdirRepoRootForData(t)
	meta, err := SkillMetaFor("skchr_aprl_2", 7)
	if err != nil {
		t.Fatalf("SkillMetaFor(skchr_aprl_2): %v", err)
	}
	camoRules, exact := ParseCamouflageRules("skill", meta.RawDescription, meta.Blackboard)
	if !exact || len(camoRules) != 1 || camoRules[0].Source != CamoSourceSkill {
		t.Fatalf("expected exact skchr_aprl_2 camouflage rule, exact=%v rules=%+v", exact, camoRules)
	}
	if !SemanticCamouflageClaimed("skill", meta.RawDescription, meta.Blackboard) {
		t.Fatal("expected SemanticCamouflageClaimed=true for skchr_aprl_2")
	}

	ally := &operator{
		spec: OperatorSpec{CharID: "ally", Name: "先锋", MaxHP: 2000, BlockCnt: 2},
		hp:   2000,
		cell: [2]float64{2, 2},
	}
	april := &operator{
		spec: OperatorSpec{CharID: "char_365_aprl", Name: "四月", MaxHP: 1500, BlockCnt: 1},
		hp:   1500,
		cell: [2]float64{3, 2},
	}
	aprilState := NewMechBlockCamoState(&MechBlockCamoConfig{CamouflageRules: camoRules})
	aprilState.OnDeploy(april, 0)
	stateOf := func(o *operator) *MechBlockCamoState {
		if o == april {
			return aprilState
		}
		return nil
	}

	// Ranged enemy placed within range of both ally and april; april is deployed later so normally has priority.
	archer := newEnemy(SpawnSpec{
		EnemyID: "archer", Name: "弩手", HP: 1000, ATK: 200,
		ApplyWay: "RANGED", AttackRange: 4.0,
	}, 1, [2]float64{5, 2}, nil)
	ops := []*operator{ally, april}

	// 1. Before skill activates: april has no camo -> archer picks april (last deployed).
	if got := SelectEnemyTargetWithCamouflage(archer, ops, true, selProjectile, stateOf, 0.5); got != april {
		t.Fatalf("before skill, expected archer to target april, got %v", got)
	}

	// 2. Skill activates: april gains camouflage.
	april.skillActive = true
	aprilState.OnSkillActivate(april, false, 1.0)
	if !HasHeldCamouflage(april, aprilState) || !HasEffectiveCamouflage(april, aprilState) || !IsCamouflageDetectable(april, aprilState) {
		t.Fatal("expected held, effective, and detectable camouflage during skill")
	}
	// Exempt from selProjectile and selAbility -> archer falls back to ally.
	if got := SelectEnemyTargetWithCamouflage(archer, ops, true, selProjectile, stateOf, 1.1); got != ally {
		t.Fatalf("during camo, expected selProjectile to skip april and pick ally, got %v", got)
	}
	if CanEnemySelectOperator(archer, april, selAbility, aprilState, 1.1) {
		t.Fatal("camouflaged operator must be exempt from selAbility")
	}
	// Aura / Cell / Midpoint MUST bypass camouflage!
	for _, k := range []selectorKind{selAura, selCell, selMidpoint} {
		if !CanEnemySelectOperator(archer, april, k, aprilState, 1.1) {
			t.Fatalf("selectorKind %d must bypass camouflage", k)
		}
	}

	// 3. Blocking override: if archer is blocked by april, archer MUST force-attack april despite camo!
	archer.blockedBy = april
	if !CanEnemySelectOperator(archer, april, selProjectile, aprilState, 1.2) {
		t.Fatal("blocked enemy must override camouflage and force-attack blocker")
	}
	if got := SelectEnemyTargetWithCamouflage(archer, ops, true, selProjectile, stateOf, 1.2); got != april {
		t.Fatalf("blocked enemy must select its blocker, got %v", got)
	}
	archer.blockedBy = nil

	// 4. Anti-stealth: suppresses selection exemption WITHOUT erasing detectability!
	aprilState.ApplyAntiStealth(3.0)
	if HasEffectiveCamouflage(april, aprilState) {
		t.Fatal("anti-stealth must suppress effective camouflage")
	}
	if !IsCamouflageDetectable(april, aprilState) {
		t.Fatal("PRTS invariant violated: anti-stealth must NOT erase camouflage detectability")
	}
	if got := SelectEnemyTargetWithCamouflage(archer, ops, true, selProjectile, stateOf, 1.5); got != april {
		t.Fatalf("under anti-stealth, archer must be able to target april, got %v", got)
	}

	// 5. Anti-stealth expires after 3.0s tick -> camouflage exemption returns.
	aprilState.Tick(april, 3.0, 4.5)
	if !HasEffectiveCamouflage(april, aprilState) {
		t.Fatal("camouflage must resume once anti-stealth timer expires")
	}
	if got := SelectEnemyTargetWithCamouflage(archer, ops, true, selProjectile, stateOf, 4.6); got != ally {
		t.Fatalf("after anti-stealth expiry, archer must again skip april, got %v", got)
	}

	// 6. Skill deactivates -> skill camouflage ends.
	april.skillActive = false
	aprilState.OnSkillDeactivate(april)
	if HasHeldCamouflage(april, aprilState) {
		t.Fatal("skill camouflage must end on skill deactivate")
	}

	// 7. External timed grant lifecycle + OnExit cleanup.
	aprilState.GrantTimedCamouflage("heavyrain_s1", 4.0)
	if !HasEffectiveCamouflage(april, aprilState) {
		t.Fatal("expected external timed camouflage grant to be active")
	}
	aprilState.Tick(april, 2.0, 6.6)
	if !HasEffectiveCamouflage(april, aprilState) {
		t.Fatal("expected timed camouflage grant to still have 2.0s remaining")
	}
	aprilState.Tick(april, 2.0, 8.6)
	if HasHeldCamouflage(april, aprilState) {
		t.Fatal("expected timed camouflage grant to expire after 4.0s")
	}

	aprilState.GrantTimedCamouflage("heavyrain_s2", 10.0)
	aprilState.OnExit()
	if HasHeldCamouflage(april, aprilState) {
		t.Fatal("expected OnExit to clear all camouflage state")
	}

	// 8. Enemy-side camouflage selection check (symmetrical).
	camoEnemy := newEnemy(SpawnSpec{EnemyID: "ce", Name: "迷彩怪", HP: 1000}, 2, [2]float64{3, 2}, nil)
	camoEnemy.camouflage = true
	if CanOperatorSelectEnemyWithCamouflage(april, camoEnemy, selProjectile, 9.0) {
		t.Fatal("unblocked camouflaged enemy must be exempt from selProjectile")
	}
	if !CanOperatorSelectEnemyWithCamouflage(april, camoEnemy, selMidpoint, 9.0) {
		t.Fatal("camouflaged enemy must still be hit by selMidpoint (splash)")
	}
	camoEnemy.applyAntiStealth(2.0)
	if !CanOperatorSelectEnemyWithCamouflage(april, camoEnemy, selProjectile, 9.1) {
		t.Fatal("anti-stealth must allow selecting camouflaged enemy")
	}
	camoEnemy.targetFree = tfInvincible
	if CanOperatorSelectEnemyWithCamouflage(april, camoEnemy, selProjectile, 9.2) {
		t.Fatal("anti-stealth must NOT suppress tfInvincible")
	}
}

func TestMechBlockCamo_KafkaCombinedThreeFamilies(t *testing.T) {
	// 卡夫卡 E2 Talent 1「注意力误导」:
	// "被动技能触发期间攻击力+18%，阻挡数降至0且获得<$ba.camou>迷彩</>"
	// Exercises block_override + camouflage + conditional_panel together!
	talents := loadRealTalentsForMechTest(t, "char_214_kafka", 2, 1)
	var t1 *resolvedTalent
	for i := range talents {
		if talents[i].Name == "注意力误导" {
			t1 = &talents[i]
			break
		}
	}
	if t1 == nil {
		t.Fatalf("expected 卡夫卡 talent 注意力误导, got %+v", talents)
	}

	blockRules, okBlock := ParseBlockOverrideRules("talent", t1.RawDescription, t1.Blackboard)
	camoRules, okCamo := ParseCamouflageRules("talent", t1.RawDescription, t1.Blackboard)
	panelRules, claimedPanel := ParseConditionalPanelRules(t1.RawDescription, t1.Blackboard)
	if !okBlock || !okCamo || !claimedPanel["atk"] {
		t.Fatalf("expected all 3 families parsed for 卡夫卡: block=%v camo=%v panel=%v", okBlock, okCamo, claimedPanel)
	}

	kafka := &operator{
		spec: OperatorSpec{
			CharID:   "char_214_kafka",
			Name:     "卡夫卡",
			MaxHP:    1500,
			ATK:      500,
			BlockCnt: 1,
			Skill:    &SkillSpec{Passive: true},
		},
		hp:   1500,
		cell: [2]float64{2, 2},
	}
	state := NewMechBlockCamoState(&MechBlockCamoConfig{
		BlockOverrides:    blockRules,
		CamouflageRules:   camoRules,
		ConditionalPanels: panelRules,
	})
	state.OnDeploy(kafka, 0)
	stateOf := func(o *operator) *MechBlockCamoState { return state }

	enemy1 := newEnemy(SpawnSpec{EnemyID: "e1", Name: "小兵", HP: 1000}, 1, [2]float64{2, 2}, nil)
	archer := newEnemy(SpawnSpec{EnemyID: "a1", Name: "远程", HP: 1000, ATK: 100, ApplyWay: "RANGED", AttackRange: 4}, 2, [2]float64{4, 2}, nil)

	// Passive skill inactive: blocks enemy1, no camo, base ATK 500.
	UpdateDynamicBlocking([]*operator{kafka}, []*enemy{enemy1}, stateOf)
	if enemy1.blockedBy != kafka {
		t.Fatal("expected kafka to block enemy1 when passive skill inactive")
	}
	if HasEffectiveCamouflage(kafka, state) {
		t.Fatal("expected no camo when passive skill inactive")
	}
	modsOff := EvalConditionalPanels(kafka, []*operator{kafka}, []*enemy{enemy1}, state)
	if got := ApplyConditionalATK(kafka, kafka.spec.ATK, modsOff); math.Abs(got-500) > 1e-6 {
		t.Fatalf("expected ATK=500 when passive skill inactive, got %.2f", got)
	}

	// Passive skill triggers: block -> 0 (releases enemy1), gains camo (exempt from archer), ATK +15%/18%.
	kafka.skillActive = true
	state.OnSkillActivate(kafka, true, 0.5)
	UpdateDynamicBlocking([]*operator{kafka}, []*enemy{enemy1}, stateOf)
	if enemy1.blockedBy != nil || len(kafka.blocking) != 0 {
		t.Fatal("expected kafka passive skill to drop block count to 0 and release enemy1")
	}
	if !HasEffectiveCamouflage(kafka, state) || CanEnemySelectOperator(archer, kafka, selProjectile, state, 0.5) {
		t.Fatal("expected kafka to be camouflaged and exempt from archer during passive skill")
	}
	modsOn := EvalConditionalPanels(kafka, []*operator{kafka}, []*enemy{enemy1}, state)
	wantATK := 500.0 * (1.0 + bbValue(t1.Blackboard, "atk", 0))
	if got := ApplyConditionalATK(kafka, kafka.spec.ATK, modsOn); math.Abs(got-wantATK) > 1e-6 {
		t.Fatalf("expected ATK=%.2f during passive skill, got %.2f", wantATK, got)
	}

	// Passive skill ends: returns to normal.
	kafka.skillActive = false
	state.OnSkillDeactivate(kafka)
	if EffectiveBlockLimit(kafka, kafka.spec.BlockCnt, state) != 1 {
		t.Fatal("expected block limit restored to 1 after passive skill ends")
	}
	if HasEffectiveCamouflage(kafka, state) {
		t.Fatal("expected camo cleared after passive skill ends")
	}
}

func TestMechBlockCamo_ConditionalPanelCtableAndAkkord(t *testing.T) {
	// 1. 晓歌 (char_497_ctable) Talent 1「万全」:
	//    "未阻挡敌人时攻击速度+12，阻挡敌人时攻击力+12%" (E1/E2)
	ctableTalents := loadRealTalentsForMechTest(t, "char_497_ctable", 2, 1)
	var wanquan *resolvedTalent
	for i := range ctableTalents {
		if ctableTalents[i].Name == "万全" {
			wanquan = &ctableTalents[i]
			break
		}
	}
	if wanquan == nil {
		t.Fatalf("expected 晓歌 talent 万全, got %+v", ctableTalents)
	}
	ctRules, ctClaimed := ParseConditionalPanelRules(wanquan.RawDescription, wanquan.Blackboard)
	if !ctClaimed["attack_speed"] || !ctClaimed["atk"] || len(ctRules) != 2 {
		t.Fatalf("expected both attack_speed and atk claimed for 万全, claimed=%v rules=%+v", ctClaimed, ctRules)
	}

	ctable := &operator{
		spec: OperatorSpec{
			CharID:         "char_497_ctable",
			Name:           "晓歌",
			MaxHP:          1800,
			ATK:            600,
			BlockCnt:       1,
			AttackInterval: 1.0,
			AttackTiming:   &AttackTimingSpec{BaseAttackTime: 1.0, ASPD: 100},
		},
		hp:   1800,
		cell: [2]float64{2, 1},
	}
	ctState := NewMechBlockCamoState(&MechBlockCamoConfig{ConditionalPanels: ctRules})
	wantASPD := bbValue(wanquan.Blackboard, "attack_speed", 0)
	wantATKPct := bbValue(wanquan.Blackboard, "atk", 0)

	// Unblocked: gets ASPD bonus, NO ATK bonus.
	modsFree := EvalConditionalPanels(ctable, []*operator{ctable}, nil, ctState)
	if math.Abs(modsFree.ASPDFlat-wantASPD) > 1e-6 || modsFree.ATKPct != 0 {
		t.Fatalf("unblocked: want ASPD=%.1f ATK=0, got %+v", wantASPD, modsFree)
	}
	fastInterval := ApplyConditionalInterval(ctable, 1.0, modsFree)
	if math.Abs(fastInterval-100.0/(100.0+wantASPD)) > 1e-6 {
		t.Fatalf("unexpected interval with unblocked ASPD: %.6f", fastInterval)
	}

	// Blocking an alive enemy: gets ATK% bonus, NO ASPD bonus.
	foe := newEnemy(SpawnSpec{EnemyID: "f1", HP: 1000}, 1, [2]float64{2, 1}, nil)
	foe.blockedBy = ctable
	ctable.blocking = []*enemy{foe}
	modsBlocked := EvalConditionalPanels(ctable, []*operator{ctable}, []*enemy{foe}, ctState)
	if modsBlocked.ASPDFlat != 0 || math.Abs(modsBlocked.ATKPct-wantATKPct) > 1e-6 {
		t.Fatalf("blocking: want ASPD=0 ATK=%.3f, got %+v", wantATKPct, modsBlocked)
	}
	if gotATK := ApplyConditionalATK(ctable, 600, modsBlocked); math.Abs(gotATK-600*(1+wantATKPct)) > 1e-6 {
		t.Fatalf("unexpected ATK when blocking: %.2f", gotATK)
	}

	// Enemy dies -> immediately reverts to unblocked ASPD bonus!
	foe.hp = 0
	modsAfterKill := EvalConditionalPanels(ctable, []*operator{ctable}, []*enemy{foe}, ctState)
	if math.Abs(modsAfterKill.ASPDFlat-wantASPD) > 1e-6 || modsAfterKill.ATKPct != 0 {
		t.Fatalf("after enemy death: expected unblocked bonus again, got %+v", modsAfterKill)
	}

	// 2. 协律 (char_4051_akkord) Talent 1「律脉同构」:
	//    "攻击范围内至少有1名其他友方干员时，攻击力+15%"
	akkordTalents := loadRealTalentsForMechTest(t, "char_4051_akkord", 2, 1)
	var akT1 *resolvedTalent
	for i := range akkordTalents {
		if akkordTalents[i].Name == "律脉同构" {
			akT1 = &akkordTalents[i]
			break
		}
	}
	if akT1 == nil {
		t.Fatalf("expected 协律 talent 律脉同构, got %+v", akkordTalents)
	}
	akRules, akClaimed := ParseConditionalPanelRules(akT1.RawDescription, akT1.Blackboard)
	if !akClaimed["atk"] || len(akRules) != 1 || akRules[0].Condition != PanelCondAlliesInRange {
		t.Fatalf("expected allies_in_range ATK rule for 律脉同构, claimed=%v rules=%+v", akClaimed, akRules)
	}
	akkord := &operator{
		spec: OperatorSpec{
			CharID: "char_4051_akkord", Name: "协律", MaxHP: 1600, ATK: 700,
			Range: [][2]int{{2, 1}, {3, 1}, {4, 1}},
		},
		hp:   1600,
		cell: [2]float64{2, 1},
	}
	akState := NewMechBlockCamoState(&MechBlockCamoConfig{ConditionalPanels: akRules})
	wantAkATK := bbValue(akT1.Blackboard, "atk", 0)

	// Alone (self does NOT count): no bonus.
	if m := EvalConditionalPanels(akkord, []*operator{akkord}, nil, akState); m.ATKPct != 0 {
		t.Fatalf("self must not satisfy allies_in_range, got %+v", m)
	}
	// Ally outside range: no bonus.
	farAlly := &operator{spec: OperatorSpec{Name: "远方友方", MaxHP: 1000}, hp: 1000, cell: [2]float64{9, 9}}
	if m := EvalConditionalPanels(akkord, []*operator{akkord, farAlly}, nil, akState); m.ATKPct != 0 {
		t.Fatalf("out-of-range ally must not trigger bonus, got %+v", m)
	}
	// Ally inside range: triggers bonus!
	nearAlly := &operator{spec: OperatorSpec{Name: "范围内友方", MaxHP: 1000}, hp: 1000, cell: [2]float64{4, 1}}
	if m := EvalConditionalPanels(akkord, []*operator{akkord, nearAlly}, nil, akState); math.Abs(m.ATKPct-wantAkATK) > 1e-6 {
		t.Fatalf("in-range ally must trigger ATK%%=%.3f, got %+v", wantAkATK, m)
	}
	// Ally retreats: bonus disappears.
	nearAlly.retreated = true
	if m := EvalConditionalPanels(akkord, []*operator{akkord, nearAlly}, nil, akState); m.ATKPct != 0 {
		t.Fatalf("retreated ally must not trigger bonus, got %+v", m)
	}
}

func TestMechBlockCamo_ConditionalPanelStackingAndHPThresholds(t *testing.T) {
	op := &operator{
		spec: OperatorSpec{
			CharID: "test_stack", Name: "叠层干员",
			MaxHP: 2000, ATK: 1000, DEF: 400, RedeployTime: 70,
			Range: [][2]int{{1, 1}, {2, 1}},
		},
		hp:   2000,
		cell: [2]float64{1, 1},
	}
	state := NewMechBlockCamoState(&MechBlockCamoConfig{
		ConditionalPanels: []ConditionalPanelRule{
			{
				ID:           "atk_on_kill",
				Condition:    PanelCondStacks,
				Stat:         PanelStatATK,
				Value:        0.05,
				StackTrigger: StackTriggerOnKill,
				MaxStacks:    3,
			},
			{
				ID:                 "def_on_attack_skill",
				Condition:          PanelCondStacks,
				Stat:               PanelStatDEF,
				Value:              0.10,
				StackTrigger:       StackTriggerOnAttack,
				MaxStacks:          4,
				RequireSkillActive: true,
				ResetOnSkillEnd:    true,
			},
			{
				ID:            "aspd_periodic",
				Condition:     PanelCondStacks,
				Stat:          PanelStatASPD,
				Value:         5.0,
				StackTrigger:  StackTriggerPeriodic,
				StackInterval: 2.0,
				MaxStacks:     3,
			},
			{
				ID:          "hp_above_80_atk",
				Condition:   PanelCondHPAboveRatio,
				Stat:        PanelStatATK,
				Value:       0.20,
				HPThreshold: 0.80,
			},
			{
				ID:          "hp_below_50_maxhp",
				Condition:   PanelCondHPBelowRatio,
				Stat:        PanelStatMaxHP,
				Value:       0.25,
				HPThreshold: 0.50,
			},
		},
	})
	state.OnDeploy(op, 0)

	// 1. Kill stacking capped at 3 (5% * 3 = 15%), combined multiplicatively with HP>=80% (+20%):
	//    mulPct(0.15, 0.20) = 1.15 * 1.20 - 1 = 0.38.
	for i := 0; i < 5; i++ {
		state.OnKill(op)
	}
	if state.StackCount("atk_on_kill") != 3 {
		t.Fatalf("expected kill stacks capped at 3, got %d", state.StackCount("atk_on_kill"))
	}
	mods := EvalConditionalPanels(op, []*operator{op}, nil, state)
	if math.Abs(mods.ATKPct-0.38) > 1e-6 {
		t.Fatalf("expected multiplicative ATKPct=0.38, got %.6f", mods.ATKPct)
	}
	if gotATK := ApplyConditionalATK(op, 1000, mods); math.Abs(gotATK-1380) > 1e-6 {
		t.Fatalf("expected ATK=1380, got %.2f", gotATK)
	}

	// 2. Skill-gated on-attack DEF stacking & reset on skill end.
	state.OnAttack(op) // skill inactive -> ignored
	if state.StackCount("def_on_attack_skill") != 0 {
		t.Fatal("skill-gated stack must not increment when skill inactive")
	}
	op.skillActive = true
	state.OnAttack(op)
	state.OnAttack(op)
	mods = EvalConditionalPanels(op, []*operator{op}, nil, state)
	if math.Abs(mods.DEFPct-0.20) > 1e-6 {
		t.Fatalf("expected DEFPct=0.20 from 2 stacks, got %.6f", mods.DEFPct)
	}
	if gotDEF := ApplyConditionalDEF(op, 400, mods); math.Abs(gotDEF-480) > 1e-6 {
		t.Fatalf("expected DEF=480, got %.2f", gotDEF)
	}
	op.skillActive = false
	state.OnSkillDeactivate(op)
	if state.StackCount("def_on_attack_skill") != 0 {
		t.Fatal("expected skill-scoped stacks reset on skill deactivate")
	}

	// 3. Periodic ASPD stacking: 5.0s tick with 2.0s interval -> 2 stacks (+10 ASPD).
	state.Tick(op, 5.0, 5.0)
	mods = EvalConditionalPanels(op, []*operator{op}, nil, state)
	if math.Abs(mods.ASPDFlat-10.0) > 1e-6 {
		t.Fatalf("expected ASPDFlat=10 from 2 periodic stacks, got %.2f", mods.ASPDFlat)
	}

	// 4. HP drops to 40% (800/2000): hp_above_80 turns off, hp_below_50 (+25% MaxHP) turns on.
	op.hp = 800
	mods = EvalConditionalPanels(op, []*operator{op}, nil, state)
	if math.Abs(mods.ATKPct-0.15) > 1e-6 {
		t.Fatalf("expected ATKPct=0.15 (only kill stacks) at 40%% HP, got %.6f", mods.ATKPct)
	}
	if math.Abs(mods.MaxHPPct-0.25) > 1e-6 {
		t.Fatalf("expected MaxHPPct=0.25 at 40%% HP, got %.6f", mods.MaxHPPct)
	}
	if gotMaxHP := ApplyConditionalMaxHP(op, 2000, mods); math.Abs(gotMaxHP-2500) > 1e-6 {
		t.Fatalf("expected MaxHP=2500, got %.2f", gotMaxHP)
	}

	// 5. RespawnTime helper floors at 0.
	if got := ApplyConditionalRespawnTime(70, PanelModifiers{RespawnTimeDelta: -20}); math.Abs(got-50) > 1e-6 {
		t.Fatalf("expected respawn=50, got %.2f", got)
	}
	if got := ApplyConditionalRespawnTime(10, PanelModifiers{RespawnTimeDelta: -20}); got != 0 {
		t.Fatalf("expected respawn floored at 0, got %.2f", got)
	}
}

func TestMechBlockCamo_ZeroApproximationNegativeControls(t *testing.T) {
	// Ally-granting camouflage must NOT be claimed by self-camouflage consumer.
	if SemanticCamouflageClaimed("skill", "使周围一名友方干员获得迷彩，持续10秒", map[string]any{"duration": 10.0}) {
		t.Fatal("ally-granting camouflage must NOT be falsely claimed")
	}
	// Summon-adjacent camouflage must NOT be claimed by generic parser.
	if SemanticCamouflageClaimed("talent", "在召唤物周围4格内时获得迷彩", nil) {
		t.Fatal("summon-adjacent camouflage must NOT be falsely claimed")
	}
	// Unmodeled surrounding condition must NOT claim conditional_panel key.
	if SemanticConditionalPanelClaimedKey("周围8格有敌人时攻击力+20%", map[string]any{"atk": 0.2}, "atk") {
		t.Fatal("unmodeled surrounding condition must NOT be falsely claimed")
	}
	// Stacking without known max cap must NOT be claimed (no fabricated cap).
	if SemanticConditionalPanelClaimedKey("每次攻击叠加攻击力+5%", map[string]any{"atk": 0.05}, "atk") {
		t.Fatal("stacking without max_stack_cnt/max_times/cap must NOT be falsely claimed")
	}
	// Ally block count grant must NOT be claimed as self block_override.
	if SemanticBlockOverrideClaimed("talent", "使攻击范围内友方干员阻挡数+1", map[string]any{"block_cnt": 1.0}) {
		t.Fatal("ally block_override must NOT be falsely claimed as self block_override")
	}
}

func TestMechBlockCamo_NonRecursiveHooks(t *testing.T) {
	// 1. StateHasHeldCamouflage must return false cleanly without recursing into operator.hasCamouflage().
	plain := &operator{
		spec: OperatorSpec{CharID: "plain_op", Name: "普通干员", MaxHP: 2000, BlockCnt: 2},
		hp:   2000,
	}
	emptyState := NewMechBlockCamoState(nil)
	if StateHasHeldCamouflage(plain, emptyState) {
		t.Fatal("expected StateHasHeldCamouflage=false for operator with no camo rules")
	}
	if HasHeldCamouflage(plain, emptyState) {
		t.Fatal("expected HasHeldCamouflage=false for plain operator")
	}

	// 2. Simulate wired operator.maxHP() calling EvalConditionalPanels on an HP-threshold MaxHP rule,
	//    plus HP-threshold BlockOverrideRule, including active skill Profile.MaxHP.
	activeMaxHP := 3000.0
	hpOp := &operator{
		spec: OperatorSpec{
			CharID: "hp_thresh_op", Name: "血量阈值干员", MaxHP: 2000, BlockCnt: 1,
			Active: &Profile{MaxHP: &activeMaxHP},
		},
		hp:          1200, // 40% of activeMaxHP (3000), 60% of base MaxHP (2000)
		skillActive: true,
	}
	hpState := NewMechBlockCamoState(&MechBlockCamoConfig{
		BlockOverrides: []BlockOverrideRule{
			{ID: "low_hp_block", Mode: BlockOverrideDelta, Value: 1, Condition: BlockCondHPBelow, HPThreshold: 0.50},
		},
		ConditionalPanels: []ConditionalPanelRule{
			{ID: "low_hp_maxhp", Condition: PanelCondHPBelowRatio, Stat: PanelStatMaxHP, Value: 0.20, HPThreshold: 0.50},
		},
	})
	// Wired maxHP() path: compute base, then EvalConditionalPanels (uses nonRecursiveBaseMaxHP = 3000 -> 1200/3000 = 0.40 <= 0.50).
	mods := EvalConditionalPanels(hpOp, []*operator{hpOp}, nil, hpState)
	if math.Abs(mods.MaxHPPct-0.20) > 1e-6 {
		t.Fatalf("expected non-recursive HP-below-50%% MaxHPPct=0.20 (using active profile MaxHP=3000), got %+v", mods)
	}
	if got := ApplyConditionalMaxHP(hpOp, nonRecursiveBaseMaxHP(hpOp), mods); math.Abs(got-3600) > 1e-6 {
		t.Fatalf("expected folded MaxHP=3600, got %.2f", got)
	}
	if gotBlock := EffectiveBlockLimit(hpOp, hpOp.spec.BlockCnt, hpState); gotBlock != 2 {
		t.Fatalf("expected non-recursive HP-below-50%% block limit=2, got %d", gotBlock)
	}
}
