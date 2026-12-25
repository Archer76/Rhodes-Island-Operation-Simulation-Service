package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct2MainPrtsInvincibleAndRebornVulnerability(t *testing.T) {
	cfgRaw, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 420.0})
	// 拟态机械被击倒进入重生后，PRTS 解除无敌被击杀并连带强杀拟态机械
	spec := &Spec{
		Stage: "main_15-test-prts", FPS: 30, MaxTime: 15.0, Life: 3,
		CostInit: 10, CostMax: 99, CostTime: 1.0, SpeedScale: 1,
		Mechanisms: []string{act2MainID},
		MechConfig: map[string]json.RawMessage{act2MainID: cfgRaw},
		Operators: []OperatorSpec{
			{
				CharID: "char_kill_me", Name: "打拟态机械", Cell: [2]int{1, 1},
				Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 10000, ATK: 6000, DEF: 300, RES: 0,
				BlockCnt: 2, AttackInterval: 1.0, DamageType: "TRUE",
			},
			{
				CharID: "char_kill_prts", Name: "打PRTS", Cell: [2]int{5, 1},
				Range: [][2]int{{5, 1}, {6, 1}}, MaxHP: 10000, ATK: 6000, DEF: 300, RES: 0,
				BlockCnt: 1, AttackInterval: 1.0, DamageType: "TRUE",
			},
		},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_kill_me"},
			{Time: 0, Index: 1, CharID: "char_kill_prts"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "PRTS源代码", EnemyID: "enemy_1564_mpprts",
				HP: 10000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
				DamageType: "MAGIC", Weight: 10, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 1}, {6, 1}}, Length: 0.0}},
			},
			{
				Time: 0.1, Name: "拟态机械", EnemyID: "enemy_1565_mpprme",
				HP: 5000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 3.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(prts): %v", err)
	}
	if !v.Won || v.Kills < 2 {
		t.Fatalf("expected PRTS to become vulnerable during mpprme reborn, die, and force-kill mpprme, won=%v kills=%d", v.Won, v.Kills)
	}
}

func TestAct2MainPrtsTimeoutAndMpascl11Pct(t *testing.T) {
	// 1. PRTS 超时扣 99 生命
	cfgTimeout, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 4.0})
	specTimeout := &Spec{
		Stage: "main_15-test-timeout", FPS: 30, MaxTime: 8.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act2MainID},
		MechConfig: map[string]json.RawMessage{act2MainID: cfgTimeout},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "PRTS源代码", EnemyID: "enemy_1564_mpprts",
			HP: 100000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "MAGIC", Weight: 10, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 1}, {6, 1}}, Length: 0.0}},
		}},
	}
	vT, err := runSimContext(context.Background(), specTimeout)
	if err != nil {
		t.Fatalf("runSimContext(timeout): %v", err)
	}
	if vT.Won || vT.Life > 0 {
		t.Fatalf("expected PRTS timeout to deduct -99 life, won=%v life=%d", vT.Won, vT.Life)
	}

	// 2. mpascl 破盾后每次受击 11% 最大生命（10 次命中即死，即便干员 ATK 极低）
	cfgAscl, _ := json.Marshal(act2MainMechConfig{Enabled: true, AsclShieldHP: 0})
	specAscl := &Spec{
		Stage: "main_15-test-ascl", FPS: 30, MaxTime: 15.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act2MainID},
		MechConfig: map[string]json.RawMessage{act2MainID: cfgAscl},
		Operators: []OperatorSpec{{
			CharID: "char_poke", Name: "低攻快攻", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 5000, ATK: 50, DEF: 200, RES: 0,
			BlockCnt: 1, AttackInterval: 0.5, DamageType: "PHYSICAL",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_poke"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "mpascl", EnemyID: "enemy_1566_mpascl",
			HP: 100000, ATK: 10, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	vA, err := runSimContext(context.Background(), specAscl)
	if err != nil {
		t.Fatalf("runSimContext(ascl): %v", err)
	}
	if !vA.Won || vA.Kills < 1 {
		t.Fatalf("expected mpascl to take 11%% maxHP per hit and die in 10 hits, won=%v kills=%d dmg=%.1f", vA.Won, vA.Kills, vA.DamageDealt)
	}
}
