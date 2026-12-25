package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct3MainPollutionDeployBlockAndMcreepDispel(t *testing.T) {
	cfgRaw, _ := json.Marshal(act3MainMechConfig{
		Enabled:       true,
		PollutedCells: [][2]int{{1, 1}},
	})
	// 污染格未驱散时禁止部署
	specBlocked := &Spec{
		Stage: "main_16-test-pollute", FPS: 30, MaxTime: 2.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act3MainID},
		MechConfig: map[string]json.RawMessage{act3MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_op", Name: "干员", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}}, MaxHP: 2000, ATK: 500, DEF: 200, RES: 0,
			BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
		}},
		Deploys: []DeploySpec{{Time: 0.5, Index: 0, CharID: "char_op"}},
		Spawns: []SpawnSpec{{
			Time: 0.0, Name: "木桩", EnemyID: "enemy_1000_gopro",
			HP: 5000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 5}, {4, 5}}, Length: 1.0}},
		}},
	}
	v1, err := runSimContext(context.Background(), specBlocked)
	if err != nil {
		t.Fatalf("runSimContext(blocked): %v", err)
	}
	if v1.Deployed != 0 || len(v1.DeployRejected) == 0 {
		t.Fatalf("expected deploy on polluted cell to be rejected, deployed=%d rejected=%v", v1.Deployed, v1.DeployRejected)
	}

	// 有 mcreep 在 3x3 范围内驱散后，可正常部署
	specDispelled := &Spec{
		Stage: "main_16-test-dispel", FPS: 30, MaxTime: 2.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act3MainID},
		MechConfig: map[string]json.RawMessage{act3MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_op", Name: "干员", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}}, MaxHP: 2000, ATK: 500, DEF: 200, RES: 0,
			BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
		}},
		Deploys: []DeploySpec{{Time: 0.5, Index: 0, CharID: "char_op"}},
		Spawns: []SpawnSpec{{
			Time: 0.0, Name: "驱散怪", EnemyID: "enemy_3010_mcreep",
			HP: 5000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {2, 1}}, Length: 0.0}},
		}},
	}
	v2, err := runSimContext(context.Background(), specDispelled)
	if err != nil {
		t.Fatalf("runSimContext(dispelled): %v", err)
	}
	if v2.Deployed != 1 {
		t.Fatalf("expected deploy to succeed after mcreep dispel, deployed=%d rejected=%v", v2.Deployed, v2.DeployRejected)
	}
}

func TestAct3MainMirbstPhaseTransitionPreservesHP(t *testing.T) {
	cfgRaw, _ := json.Marshal(act3MainMechConfig{Enabled: true})
	// P1 锁血 20% 并在 <=50% 触发 10s 转阶段保留血量，之后可被击杀
	spec := &Spec{
		Stage: "main_16-test-mirbst", FPS: 30, MaxTime: 25.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act3MainID},
		MechConfig: map[string]json.RawMessage{act3MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_dps", Name: "真伤输出", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 20000, ATK: 4000, DEF: 500, RES: 0,
			BlockCnt: 2, AttackInterval: 1.0, DamageType: "TRUE",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_dps"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "狂躁异质裂兽", EnemyID: "enemy_1571_mirbst",
			HP: 10000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(mirbst): %v", err)
	}
	if !v.Won || v.Kills < 1 {
		t.Fatalf("expected mirbst to transition to P2 and be killed, won=%v kills=%d", v.Won, v.Kills)
	}
	// 因为 10s 转阶段无敌，击杀时间必然 > 10s
	if v.Elapsed < 10.0 {
		t.Fatalf("expected mirbst 10s P1->P2 transition delay, elapsed=%.2f", v.Elapsed)
	}
}

func TestAct3MainFolchrKingdomAndP2Reborn(t *testing.T) {
	cfgRaw, _ := json.Marshal(act3MainMechConfig{
		Enabled:         true,
		InitialKingdoms: [][2]int{{0, 1}},
	})
	// 圣愚 P1->P2 处决在场干员并将再部署冷却缩短 80%（10s -> 2s），干员在 5.5s（远小于 10s）可再部署并击杀 P2
	spec := &Spec{
		Stage: "main_16-test-folchr", FPS: 30, MaxTime: 22.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act3MainID},
		MechConfig: map[string]json.RawMessage{act3MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_dps", Name: "速切输出", Cell: [2]int{0, 1},
			Range: [][2]int{{0, 1}, {1, 1}, {2, 1}}, MaxHP: 10000, ATK: 12000, DEF: 200, RES: 0,
			BlockCnt: 1, AttackInterval: 1.0, DamageType: "TRUE", RedeployTime: 10.0,
		}},
		Deploys: []DeploySpec{
			{Time: 0.0, Index: 0, CharID: "char_dps"},
			{Time: 5.5, Index: 0, CharID: "char_dps"},
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "圣愚", EnemyID: "enemy_1572_folchr",
			HP: 10000, ATK: 200, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 4.0,
			DamageType: "MAGIC", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(folchr): %v", err)
	}
	if v.Deployed < 2 {
		t.Fatalf("expected -80%% redeploy time to allow 2nd deploy at t=5.5s, deployed=%d rejected=%v", v.Deployed, v.DeployRejected)
	}
	if !v.Won || v.Kills < 1 {
		t.Fatalf("expected folchr to reborn to P2 and be killed after redeploy, won=%v kills=%d", v.Won, v.Kills)
	}
}
