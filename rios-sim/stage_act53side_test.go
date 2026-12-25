package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct53SideLinaNeutralLevitateAndAgballFriendlyFire(t *testing.T) {
	cfgRaw, _ := json.Marshal(act53MechConfig{
		Enabled:       true,
		MailboxMaxSP:  5,
		PackDamageCnt: 5,
	})

	// 干员不应攻击中立友好的 aglina；aglina 浮空 agball 后，agball 落地应对相邻 agporc 造成 1000 真实友伤并碎面具
	sniper := OperatorSpec{
		CharID: "char_test_sniper", Name: "测试狙击", Cell: [2]int{0, 1},
		Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 1500, ATK: 100, DEF: 100, RES: 0,
		BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "act53side_test", FPS: 30, MaxTime: 9.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act53ID},
		MechConfig: map[string]json.RawMessage{act53ID: cfgRaw},
		Operators:  []OperatorSpec{sniper},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_sniper"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "信使安洁莉娜", EnemyID: "enemy_10232_aglina",
				HP: 10000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 99,
				DamageType: "MAGIC", Weight: 0, LifeCost: 0, IsFlying: true,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{1, 1}, {1, 1}}, Length: 0}},
			},
			{
				Time: 0.1, Name: "美食的诱惑", EnemyID: "enemy_10228_agball",
				HP: 12000, ATK: 0, DEF: 400, RES: 20, MoveSpeed: 0.01, Interval: 99,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.1, Name: "戴面具孩童", EnemyID: "enemy_10221_agporc",
				HP: 900, ATK: 0, DEF: 0, RES: 40, MoveSpeed: 0.01, Interval: 99,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.5, 1}, {1, 1}}, Length: 1.5}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	// aglina 在 t=5.1 施加 2s 浮空给 agball；t=7.1 浮空结束时 agball 落地对 900 HP 的 agporc 造成 1000 真伤击杀！
	if v.Kills < 1 {
		t.Fatalf("expected agball levitate-exit 1000 true friendly-fire to kill 900 HP agporc, got kills=%d damage=%.1f", v.Kills, v.DamageDealt)
	}
}

func TestAct53SideStagePackSmoke(t *testing.T) {
	for _, stage := range []string{"act53side_01", "act53side_09", "act53side_ex05", "act53side_ex08", "act53side_mo01"} {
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
