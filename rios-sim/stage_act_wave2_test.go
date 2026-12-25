package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestActWave2StagePacksAndMechanicsSmoke(t *testing.T) {
	for _, stage := range []string{
		"act50side_01", "act50side_08",
		"main_17-01", "hard_17-01",
		"act51side_01", "act51side_08",
		"act20mini_01", "act20mini_08",
	} {
		t.Run(stage, func(t *testing.T) {
			st, err := LoadStage(stage)
			if err != nil {
				t.Fatalf("LoadStage(%s): %v", stage, err)
			}
			if st.Map.Width <= 0 || len(st.Spawns) == 0 {
				t.Fatalf("unexpected empty stage %s", stage)
			}
		})
	}

	// 验证 act50side 首领转阶段 + 充能攻速提升
	cfgRaw, _ := json.Marshal(wave2SimpleMechConfig{Enabled: true})
	op := OperatorSpec{
		CharID: "char_test_dps", Name: "测试输出", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 3000, ATK: 5000, DEF: 200, RES: 0,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "act50side_boss_test", FPS: 30, MaxTime: 10.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act50ID},
		MechConfig: map[string]json.RawMessage{act50ID: cfgRaw},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_dps"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "雷之主", EnemyID: "enemy_1573_pyczog",
			HP: 4000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.1, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if v.Kills < 1 {
		t.Fatalf("expected Boss to reborn after P1 and then be killed in P2, kills=%d", v.Kills)
	}
}
