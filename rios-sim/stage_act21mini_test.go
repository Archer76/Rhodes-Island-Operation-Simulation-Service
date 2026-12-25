package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct21MiniBlockCostDebuffAndExpose(t *testing.T) {
	cfgRaw, _ := json.Marshal(act21MechConfig{
		Enabled:     true,
		HasGravity:  true,
		GravityBtns: [][2]int{{1, 1}},
		BlockAdd:    -1, // BD-6 4* 阻挡 -1
	})

	defender := OperatorSpec{
		CharID: "char_test_def", Name: "重装测试", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}}, MaxHP: 4000, ATK: 600, DEF: 500, RES: 0,
		BlockCnt: 3, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "act21mini_test", FPS: 30, MaxTime: 8.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act21ID},
		MechConfig: map[string]json.RawMessage{act21ID: cfgRaw},
		Operators:  []OperatorSpec{defender},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_def"}},
		Spawns: []SpawnSpec{{
			Time: 0.2, Name: "肇事者", EnemyID: "enemy_1330_cbrush",
			HP: 12000, ATK: 500, DEF: 200, RES: 0, MoveSpeed: 1.0, Interval: 5.0,
			DamageType: "PHYSICAL", Weight: 3, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {0, 1}}, Length: 3.0}},
		}},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	// defender 基础阻挡 3，受 BD-6 4* (-1) 变为 2，无法阻挡占 3 阻挡的 cbrush，cbrush 应直接漏过
	if v.Leaks < 1 {
		t.Fatalf("expected 3-block cbrush to bypass 2-block defender under BD-6 4* BlockAdd=-1, leaks=%d", v.Leaks)
	}
}

func TestAct21MiniStagePackSmoke(t *testing.T) {
	for _, stage := range []string{"act21mini_01", "act21mini_04", "act21mini_06", "act21mini_08", "act21mini_s01"} {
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
}
