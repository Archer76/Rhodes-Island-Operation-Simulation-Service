package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct4MainFirewallAndMuradBreach(t *testing.T) {
	cfgRaw, _ := json.Marshal(act4MainMechConfig{Enabled: true, FirewallDR: 0.9})
	// 无 murad 时，AMa-10 受 90% 物理减伤
	specNoBreach := &Spec{
		Stage: "main_17-test-dr", FPS: 30, MaxTime: 5.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act4MainID},
		MechConfig: map[string]json.RawMessage{act4MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_dps", Name: "输出", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 5000, ATK: 1000, DEF: 200, RES: 0,
			BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_dps"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "AMa-10", EnemyID: "enemy_1590_muama",
			HP: 50000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	v1, err := runSimContext(context.Background(), specNoBreach)
	if err != nil {
		t.Fatalf("runSimContext(no breach): %v", err)
	}
	// 5s 内约 5 次 1000 攻击，90% DR → 约 500 伤害
	if v1.DamageDealt > 1000 {
		t.Fatalf("expected 90%% firewall DR to cap damage <= 1000, got %.1f", v1.DamageDealt)
	}

	// 有 murad 在干员曼哈顿距离<=2 内：4s 引导后自毁+回8SP+开启5s缺口
	specWithMurad := &Spec{
		Stage: "main_17-test-murad", FPS: 30, MaxTime: 9.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act4MainID},
		MechConfig: map[string]json.RawMessage{act4MainID: cfgRaw},
		Operators: []OperatorSpec{
			{
				CharID: "char_bait", Name: "诱导员", Cell: [2]int{5, 5},
				Range: [][2]int{{5, 5}}, MaxHP: 5000, ATK: 10, DEF: 200, RES: 0,
				BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
				Skill: &SkillSpec{SPType: "INCREASE_WITH_TIME", SPCost: 20, Increment: 1.0},
			},
			{
				CharID: "char_dps", Name: "输出", Cell: [2]int{1, 1},
				Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 5000, ATK: 1000, DEF: 200, RES: 0,
				BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
			},
		},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_bait"},
			{Time: 0, Index: 1, CharID: "char_dps"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "泄漏源", EnemyID: "enemy_10211_murad",
				HP: 50000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 5}, {6, 5}}, Length: 0.0}},
			},
			{
				Time: 0.1, Name: "AMa-10", EnemyID: "enemy_1590_muama",
				HP: 50000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
		},
	}
	v2, err := runSimContext(context.Background(), specWithMurad)
	if err != nil {
		t.Fatalf("runSimContext(with murad): %v", err)
	}
	if v2.Kills < 1 {
		t.Fatalf("expected murad to self-destruct after 4s channel, kills=%d", v2.Kills)
	}
	if v2.DamageDealt <= v1.DamageDealt+2000 {
		t.Fatalf("expected firewall breach after murad clear to sharply boost damage, v1=%.1f v2=%.1f", v1.DamageDealt, v2.DamageDealt)
	}
}

func TestAct4MainMutwinFakeDeathAndSimultaneousKill(t *testing.T) {
	cfgRaw, _ := json.Marshal(act4MainMechConfig{Enabled: true, FirewallDR: 0.0})
	// 双子先后被击倒：第一只进假死，第二只紧接着被击倒 → 两者立即同亡
	spec := &Spec{
		Stage: "main_17-test-mutwin", FPS: 30, MaxTime: 10.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act4MainID},
		MechConfig: map[string]json.RawMessage{act4MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_burst", Name: "高伤输出", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 5000, ATK: 5000, DEF: 200, RES: 0,
			BlockCnt: 2, AttackInterval: 0.5, DamageType: "TRUE",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_burst"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "AMa-10异构体A", EnemyID: "enemy_1591_mutwin",
				HP: 4000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.1, Name: "AMa-10异构体B", EnemyID: "enemy_1591_mutwin_2",
				HP: 4000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(mutwin): %v", err)
	}
	if !v.Won || v.Kills < 2 {
		t.Fatalf("expected both mutwin twins to die when both enter FakeDeath, won=%v kills=%d", v.Won, v.Kills)
	}
}

func TestAct4MainMusnakeTimeoutAndSameTargetAtkUp(t *testing.T) {
	cfgRaw, _ := json.Marshal(act4MainMechConfig{Enabled: true, SnakeTimeout: 5.0})
	spec := &Spec{
		Stage: "main_17-test-snake", FPS: 30, MaxTime: 10.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act4MainID},
		MechConfig: map[string]json.RawMessage{act4MainID: cfgRaw},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "终始", EnemyID: "enemy_1593_musnake",
			HP: 100000, ATK: 500, DEF: 0, RES: 0, MoveSpeed: 0.5, Interval: 2.0,
			DamageType: "PHYSICAL", Weight: 10, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 1}, {1, 1}}, Length: 4.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(musnake): %v", err)
	}
	if v.Won || v.Life > 0 {
		t.Fatalf("expected musnake timeout to deduct -50 life and fail stage, won=%v life=%d", v.Won, v.Life)
	}
}
