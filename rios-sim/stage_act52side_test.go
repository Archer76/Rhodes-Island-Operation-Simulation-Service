package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct52SideAlchemyFieldClosureAndFireseedSP(t *testing.T) {
	// 构造 6x6 地图：2 个预置发生台 + 2 名塑能砖上的干员围出闭合塑能力场
	// 上边 y=4 (0..5) Right，下边 y=1 (5..0) Left，左边 x=1 (0..5) Up，右边 x=4 (5..0) Down
	cfgRaw, _ := json.Marshal(act52MechConfig{
		Enabled: true,
		MapW:    6,
		MapH:    6,
		Emitters: []act52BeamSource{
			{Cell: [2]int{0, 4}, Dir: "Right"},
			{Cell: [2]int{5, 1}, Dir: "Left"},
			{Cell: [2]int{1, 0}, Dir: "Up"},
			{Cell: [2]int{4, 5}, Dir: "Down"},
		},
		Synthesizers: [][2]int{{0, 0}},
	})

	opInField := OperatorSpec{
		CharID: "char_test_field_op", Name: "场内干员", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}}, MaxHP: 2000, ATK: 0, DEF: 200, RES: 0,
		BlockCnt: 2, AttackInterval: 99, DamageType: "PHYSICAL",
		Skill: &SkillSpec{
			SPType: "INCREASE_WHEN_ATTACK", AutoTrigger: false,
			SPCost: 10, InitSP: 0, Increment: 1, MaxCharge: 1, Duration: 10,
		},
		Active: &Profile{ATK: 0, DEF: 200, RES: 0, Interval: 99, DamageType: "PHYSICAL", MaxTarget: 1, AtkScale: 1, HitCount: 1},
	}

	spec := &Spec{
		Stage: "act52side_test", FPS: 30, MaxTime: 8.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act52ID},
		MechConfig: map[string]json.RawMessage{act52ID: cfgRaw},
		Operators:  []OperatorSpec{opInField},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_field_op"}},
		SkillUses:  []SkillUseSpec{{Time: 5.5, Cell: [2]int{0, 0}}}, // 触发基质合成台
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "塑能基质", EnemyID: "enemy_10212_klhz",
				HP: 3000, ATK: 0, DEF: 300, RES: 50, MoveSpeed: 0.1, Interval: 99,
				DamageType: "PHYSICAL", Weight: 0, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 3}, {2, 2}}, Length: 1.0}},
			},
			{
				Time: 6.5, Name: "尾波木桩", EnemyID: "enemy_1147_dshond",
				HP: 3000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.5, Interval: 99,
				DamageType: "PHYSICAL", Weight: 0, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 5}, {5, 4}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if v.Kills < 1 {
		t.Fatalf("expected klhz inside closed AlchemyField to die automatically, got kills=%d", v.Kills)
	}
	synthFired := false
	for _, ev := range v.Events {
		if ev.Kind == "act52_spksum_activate" {
			synthFired = true
		}
	}
	if !synthFired {
		t.Fatalf("expected act52_spksum_activate event on manual synthesizer SkillUse")
	}
}

func TestAct52SideStagePackSmoke(t *testing.T) {
	for _, stage := range []string{"act52side_01", "act52side_08", "act52side_ex05", "act52side_ex06", "act52side_ex08"} {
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
