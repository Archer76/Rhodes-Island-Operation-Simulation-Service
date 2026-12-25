package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct1MainOriginiumPollutionSPAndTrueDot(t *testing.T) {
	cfgRaw, _ := json.Marshal(act1MainMechConfig{
		Enabled:       true,
		PollutedCells: [][2]int{{1, 1}},
	})
	// 站在源石污染格上的干员每秒掉 50 真伤且自然回技 -80%（10s 仅回 2 SP，达不到 5 SP 技能门槛）
	spec := &Spec{
		Stage: "main_14-test-pollute", FPS: 30, MaxTime: 10.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act1MainID},
		MechConfig: map[string]json.RawMessage{act1MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_op", Name: "污染测试员", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}}, MaxHP: 400, ATK: 100, DEF: 1000, RES: 100,
			BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
			Skill: &SkillSpec{SPType: "INCREASE_WITH_TIME", SPCost: 5, Increment: 1.0, AutoTrigger: true},
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_op"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "木桩", EnemyID: "enemy_1555_lrking",
			HP: 10000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 5}, {5, 5}}, Length: 0.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(pollute): %v", err)
	}
	// 400 HP 在 50 True/s 下 8s 必然阵亡
	if v.OperatorDeaths == 0 {
		t.Fatalf("expected operator on polluted tile to die from 50 True/s DoT, operator_deaths=%d", v.OperatorDeaths)
	}
}

func TestAct1MainLrdeadP1InvincibleAndP2GoldLaser(t *testing.T) {
	// 1. P1 在 4 核心未破时无敌，超时扣 99 生命
	cfgP1, _ := json.Marshal(act1MainMechConfig{
		Enabled:         true,
		InitialCoresBrk: 2,
		P1Timeout:       4.0,
	})
	specP1 := &Spec{
		Stage: "main_14-test-lrdead-p1", FPS: 30, MaxTime: 8.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act1MainID},
		MechConfig: map[string]json.RawMessage{act1MainID: cfgP1},
		Operators: []OperatorSpec{{
			CharID: "char_dps", Name: "输出", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 5000, ATK: 5000, DEF: 200, RES: 0,
			BlockCnt: 1, AttackInterval: 1.0, DamageType: "TRUE",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_dps"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "魔王P1", EnemyID: "enemy_1553_lrdead_2",
			HP: 10000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "MAGIC", Weight: 10, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {2, 1}}, Length: 0.0}},
		}},
	}
	v1, err := runSimContext(context.Background(), specP1)
	if err != nil {
		t.Fatalf("runSimContext(lrdead_p1): %v", err)
	}
	if v1.Won || v1.Life > 0 {
		t.Fatalf("expected lrdead_2 with <4 broken cores to remain invincible and timeout -99 life, won=%v life=%d", v1.Won, v1.Life)
	}

	// 2. P2 金区激光对 lrdead P2 造成 ×100 倍率真伤将其快速击杀
	cfgP2, _ := json.Marshal(act1MainMechConfig{
		Enabled:        true,
		InitialAllyEng: 5.0,
		LaserBase:      100.0,
		LaserStep:      50.0,
		LaserBound:     600.0,
		P2SuicideTime:  200.0,
	})
	specP2 := &Spec{
		Stage: "main_14-test-lrdead-p2", FPS: 30, MaxTime: 10.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act1MainID},
		MechConfig: map[string]json.RawMessage{act1MainID: cfgP2},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "魔王P2", EnemyID: "enemy_1553_lrdead",
			HP: 100000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "MAGIC", Weight: 10, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {2, 1}}, Length: 0.0}},
		}},
	}
	v2, err := runSimContext(context.Background(), specP2)
	if err != nil {
		t.Fatalf("runSimContext(lrdead_p2): %v", err)
	}
	if !v2.Won || v2.Kills < 1 {
		t.Fatalf("expected gold zone x100 true damage to kill lrdead P2, won=%v kills=%d", v2.Won, v2.Kills)
	}
}

func TestAct1MainLrtsiaThreePhaseAndVictory(t *testing.T) {
	cfgRaw, _ := json.Marshal(act1MainMechConfig{Enabled: true, TsiaLevel: 0})
	// 特蕾西娅 P1 -> 10s重生 -> P2(+200%HP) -> 5s重生 -> P3(13s无敌→胜利退场)
	spec := &Spec{
		Stage: "main_14-test-lrtsia", FPS: 30, MaxTime: 45.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act1MainID},
		MechConfig: map[string]json.RawMessage{act1MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_dps", Name: "真伤输出", Cell: [2]int{2, 1},
			Range: [][2]int{{2, 1}, {1, 1}}, MaxHP: 20000, ATK: 20000, DEF: 500, RES: 50,
			BlockCnt: 2, AttackInterval: 0.5, DamageType: "TRUE",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_dps"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "特蕾西娅", EnemyID: "enemy_1554_lrtsia",
			HP: 10000, ATK: 100, DEF: 100, RES: 50, MoveSpeed: 0.0, Interval: 3.0,
			DamageType: "MAGIC", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {2, 1}}, Length: 0.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(lrtsia): %v", err)
	}
	// 10s(P1->P2) + 5s(P2->P3) + 13s(P3) = 至少 28s
	if !v.Won || v.Elapsed < 28.0 {
		t.Fatalf("expected lrtsia full 3-phase flow (>=28s) to end in victory, won=%v elapsed=%.2f kills=%d", v.Won, v.Elapsed, v.Kills)
	}
}
