package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct54SideP3RWeakBreakTotalAttackAndRelay(t *testing.T) {
	cfgRaw, _ := json.Marshal(act54MechConfig{
		Enabled:        true,
		HasTotalAttack: true,
		ReplaceCells:   [][2]int{{2, 1}},
	})

	op1 := OperatorSpec{
		CharID: "char_test_op1", Name: "前锋甲", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}, {3, 1}}, MaxHP: 2000, ATK: 1200, DEF: 200, RES: 0,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL", DeployCost: 10, RedeployTime: 70,
	}
	op2 := OperatorSpec{
		CharID: "char_test_op2", Name: "接力乙", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}, {3, 1}}, MaxHP: 2000, ATK: 1200, DEF: 200, RES: 0,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL", DeployCost: 10, RedeployTime: 70,
	}

	spec := &Spec{
		Stage: "act54side_test", FPS: 30, MaxTime: 8.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act54ID},
		MechConfig: map[string]json.RawMessage{act54ID: cfgRaw},
		Operators:  []OperatorSpec{op1, op2},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_test_op1", Cost: 10},
			{Time: 1.5, Index: 1, CharID: "char_test_op2", Cost: 10}, // 交接！同格替换 op1
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "滴答冰淇淋", EnemyID: "enemy_10184_pppsbr",
			HP: 17000, ATK: 100, DEF: 150, RES: 0, MoveSpeed: 0.1, Interval: 2.5,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1.0}},
		}},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if len(v.DeployRejected) != 0 {
		t.Fatalf("expected relay deploy on tile_replace to succeed, got rejected: %+v", v.DeployRejected)
	}
	totalAttacks := 0
	for _, ev := range v.Events {
		if ev.Kind == "act54_total_attack" {
			totalAttacks++
		}
	}
	if totalAttacks < 1 {
		t.Fatalf("expected >= 1 act54_total_attack event after weak break, got %d (damage=%.1f)", totalAttacks, v.DamageDealt)
	}
}

func TestAct54SideStagePackSmoke(t *testing.T) {
	for _, sc := range []struct {
		stage string
		diff  string
	}{
		{"act54side_01", "NORMAL"},
		{"act54side_08", "NORMAL"},
		{"act54side_ex02", "FOUR_STAR"},
		{"act54side_ex08", "FOUR_STAR"},
	} {
		t.Run(sc.stage+"_"+sc.diff, func(t *testing.T) {
			st, err := LoadStage(sc.stage)
			if err != nil {
				t.Fatalf("LoadStage(%s): %v", sc.stage, err)
			}
			env := StageEnv(st.Options, st.Runes, sc.diff)
			if sc.stage == "act54side_ex02" && sc.diff == "FOUR_STAR" {
				if env.CostTime < 1e8 || env.CostInit < 50 {
					t.Errorf("SR-EX-2 4* expected stopped cost recovery & +35 init cost, got CostTime=%.1f CostInit=%.1f", env.CostTime, env.CostInit)
				}
			}
			if sc.stage == "act54side_ex08" && sc.diff == "FOUR_STAR" {
				if mul := globalCharCostMul(st.Runes, sc.diff); mul != 3.0 {
					t.Errorf("SR-EX-8 4* expected globalCharCostMul=3.0, got %.2f", mul)
				}
			}
		})
	}
}
