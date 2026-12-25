package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func TestRenatuConfigDecode(t *testing.T) {
	// E1 Pot1 S1 Lv7
	stE1 := &OperatorStats{CharID: renatuCharID, Elite: 1, Level: 70, Potential: 1}
	srcE1, err := buildPluginSourceSpec(stE1, DeployRow{Skill: 1}, 7)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec E1 S1: %v", err)
	}
	cfgE1, err := parseRenatuConfig(srcE1)
	if err != nil {
		t.Fatalf("parseRenatuConfig E1 S1: %v", err)
	}
	if math.Abs(cfgE1.TraitHealScale-0.5) > 1e-6 {
		t.Errorf("E1 TraitHealScale = %.4f, want 0.5", cfgE1.TraitHealScale)
	}
	if !cfgE1.HasTalent1 || math.Abs(cfgE1.T1TriggerDelay-10.0) > 1e-6 || math.Abs(cfgE1.T1DamageScale-1.07) > 1e-6 {
		t.Errorf("E1 Pot1 T1 = (%v, %.2f, %.2f), want (true, 10.0, 1.07)", cfgE1.HasTalent1, cfgE1.T1TriggerDelay, cfgE1.T1DamageScale)
	}
	if math.Abs(cfgE1.S1AtkScale-2.0) > 1e-6 {
		t.Errorf("S1 Lv7 atk_scale = %.4f, want 2.0", cfgE1.S1AtkScale)
	}

	// E2 Pot6 S2 M3 + uniequip_002_renatu Lv3
	stE2Mod := &OperatorStats{
		CharID:      renatuCharID,
		Elite:       2,
		Level:       80,
		Potential:   6,
		Module:      renatuModuleXID,
		ModuleLevel: 3,
	}
	srcE2Mod, err := buildPluginSourceSpec(stE2Mod, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec E2 Mod3 S2: %v", err)
	}
	cfgE2Mod, err := parseRenatuConfig(srcE2Mod)
	if err != nil {
		t.Fatalf("parseRenatuConfig E2 Mod3 S2: %v", err)
	}
	if math.Abs(cfgE2Mod.TraitHealScale-0.6) > 1e-6 {
		t.Errorf("Mod3 TraitHealScale = %.4f, want 0.6", cfgE2Mod.TraitHealScale)
	}
	if math.Abs(cfgE2Mod.T1TriggerDelay-8.0) > 1e-6 || math.Abs(cfgE2Mod.T1DamageScale-1.18) > 1e-6 {
		t.Errorf("E2 Pot6 Mod3 T1 = (%.2f, %.2f), want (8.0, 1.18)", cfgE2Mod.T1TriggerDelay, cfgE2Mod.T1DamageScale)
	}
	if math.Abs(cfgE2Mod.S2AtkPct-1.0) > 1e-6 || cfgE2Mod.S2TriggerLimit != 5 || math.Abs(cfgE2Mod.S2BindDuration-5.0) > 1e-6 {
		t.Errorf("S2 M3 = (atk=%.2f, limit=%d, bind=%.2f), want (1.0, 5, 5.0)", cfgE2Mod.S2AtkPct, cfgE2Mod.S2TriggerLimit, cfgE2Mod.S2BindDuration)
	}
}

func makeRenatuTestOperator(t *testing.T, slot, skillLvl int, modID string, modLvl int, cell [2]int, rng [][2]int) OperatorSpec {
	t.Helper()
	st := &OperatorStats{
		CharID:      renatuCharID,
		Elite:       2,
		Level:       80,
		Potential:   6,
		Module:      modID,
		ModuleLevel: modLvl,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, skillLvl)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	rawSrc, err := json.Marshal(src)
	if err != nil {
		t.Fatalf("marshal src: %v", err)
	}
	op := OperatorSpec{
		CharID:         renatuCharID,
		Name:           "初旬",
		Cell:           cell,
		Range:          rng,
		MaxHP:          1550,
		ATK:            590,
		DEF:            100,
		RES:            20,
		BlockCnt:       1,
		AttackInterval: 1.6,
		DamageType:     "MAGIC",
		DeployCost:     16,
		RedeployTime:   70,
		CustomSources:  map[string]json.RawMessage{renatuCustomSourceKey: rawSrc},
	}
	if slot == 1 {
		op.Skill = &SkillSpec{
			SPType:      "INCREASE_WHEN_ATTACK",
			AutoTrigger: true,
			SPCost:      4,
			InitSP:      3,
			Increment:   1,
			MaxCharge:   1,
			Duration:    0,
		}
		op.Active = &Profile{
			ATK:        op.ATK,
			DEF:        op.DEF,
			RES:        op.RES,
			Interval:   op.AttackInterval,
			DamageType: "MAGIC",
			MaxTarget:  1,
			AtkScale:   1.0,
			HitCount:   1,
		}
	} else if slot == 2 {
		op.Skill = &SkillSpec{
			SPType:      "INCREASE_WITH_TIME",
			AutoTrigger: false,
			SPCost:      30,
			InitSP:      30,
			Increment:   1,
			MaxCharge:   1,
			Duration:    25,
		}
		op.Active = &Profile{
			ATK:        op.ATK * 2.0,
			DEF:        op.DEF,
			RES:        op.RES,
			Interval:   op.AttackInterval,
			DamageType: "MAGIC",
			MaxTarget:  2,
			AtkScale:   1.0,
			HitCount:   1,
		}
	}
	return op
}

func TestRenatuRuntimeS1AndTalent1(t *testing.T) {
	rng := [][2]int{{1, 0}, {2, 0}, {3, 0}}
	renatu := makeRenatuTestOperator(t, 1, 10, renatuModuleXID, 3, [2]int{1, 0}, rng)

	// 两名在射程内的友方干员（通过持续流血掉血，验证 S1 触发双目标治疗）
	ally1 := OperatorSpec{
		CharID: "char_test_ally1", Name: "友方甲", Cell: [2]int{2, 0}, Range: [][2]int{{2, 0}},
		MaxHP: 3000, ATK: 0, DEF: 200, RES: 0, BlockCnt: 3, AttackInterval: 99, DamageType: "PHYSICAL",
		HPDrainPerSec: 120,
	}
	ally2 := OperatorSpec{
		CharID: "char_test_ally2", Name: "友方乙", Cell: [2]int{3, 0}, Range: [][2]int{{3, 0}},
		MaxHP: 3000, ATK: 0, DEF: 200, RES: 0, BlockCnt: 3, AttackInterval: 99, DamageType: "PHYSICAL",
		HPDrainPerSec: 120,
	}

	spec := &Spec{
		Stage: "test_renatu_s1", FPS: 30, MaxTime: 16.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{renatu, ally1, ally2},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: renatuCharID, AutoSkill: true},
			{Time: 0, Index: 1, CharID: "char_test_ally1"},
			{Time: 0, Index: 2, CharID: "char_test_ally2"},
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "木桩敌", EnemyID: "enemy_test_dummy",
			HP: 50000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.5, Interval: 99,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 0}, {2, 0}, {0, 0}}, Length: 3.0}},
		}},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	s1Count := 0
	for _, ev := range v.Events {
		if ev.Kind == "renatu_s1_strike" {
			s1Count++
		}
	}
	if s1Count < 2 {
		t.Fatalf("expected >= 2 renatu_s1_strike events in 16s, got %d", s1Count)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive damage dealt, got %.2f", v.DamageDealt)
	}
}

func TestRenatuRuntimeS2BindLimitAndMultiTarget(t *testing.T) {
	rng := [][2]int{{1, 0}, {2, 0}, {3, 0}, {4, 0}}
	renatu := makeRenatuTestOperator(t, 2, 10, "", 0, [2]int{1, 0}, rng)

	var spawns []SpawnSpec
	for i := 0; i < 7; i++ {
		spawns = append(spawns, SpawnSpec{
			Time: 0.5 + float64(i)*0.4,
			Name: fmt.Sprintf("快步敌%d", i+1), EnemyID: fmt.Sprintf("enemy_runner_%d", i+1),
			HP: 20000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 1.0, Interval: 99,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 0}, {0, 0}}, Length: 4.0}},
		})
	}

	spec := &Spec{
		Stage: "test_renatu_s2", FPS: 30, MaxTime: 10.0, Life: 10,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{renatu},
		Deploys:   []DeploySpec{{Time: 0, Index: 0, CharID: renatuCharID, AutoSkill: false}},
		SkillUses: []SkillUseSpec{{Time: 0.2, Cell: [2]int{1, 0}}},
		Spawns:    spawns,
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	bindEvents := 0
	for _, ev := range v.Events {
		if ev.Kind == "renatu_s2_bind" {
			bindEvents++
		}
	}
	if bindEvents != 5 {
		t.Fatalf("expected exactly 5 renatu_s2_bind events (trigger_limit=5 with 7 enemies), got %d", bindEvents)
	}
}
