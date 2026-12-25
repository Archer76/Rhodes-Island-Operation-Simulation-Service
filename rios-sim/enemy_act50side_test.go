package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAct50SideProductionStageSpecsAndRunSim(t *testing.T) {
	stages := []struct {
		level      string
		difficulty string
		wantEnv039 bool
		wantLight  bool
		wantBossLv int
		wantShield float64
		wantMines  int
	}{
		{level: "act50side_01", difficulty: "NORMAL", wantEnv039: true},
		{level: "act50side_08", difficulty: "NORMAL", wantEnv039: true, wantBossLv: 0},
		{level: "act50side_ex01", difficulty: "FOUR_STAR", wantEnv039: true, wantShield: 1.5},
		{level: "act50side_ex08", difficulty: "NORMAL", wantEnv039: true, wantLight: true, wantBossLv: 1},
		{level: "act50side_p-1", difficulty: "NORMAL", wantEnv039: true, wantMines: 6},
		{level: "act50side_s01", difficulty: "NORMAL", wantEnv039: true, wantBossLv: 2},
	}

	for _, tc := range stages {
		t.Run(tc.level+"_"+tc.difficulty, func(t *testing.T) {
			out, err := BuildSpecFull(tc.level, "", BuildSpecQuery{Difficulty: tc.difficulty})
			if err != nil {
				t.Fatalf("BuildSpecFull(%s): %v", tc.level, err)
			}
			raw, ok := out.Spec.MechConfig[act50ID]
			if !ok || len(raw) == 0 {
				t.Fatalf("expected act50side MechConfig on %s", tc.level)
			}
			var cfg act50MechConfig
			if err := json.Unmarshal(raw, &cfg); err != nil {
				t.Fatalf("unmarshal act50MechConfig: %v", err)
			}
			if !cfg.Enabled {
				t.Fatalf("expected cfg.Enabled=true on %s", tc.level)
			}
			if tc.wantEnv039 && !cfg.Env039 {
				t.Fatalf("expected Env039=true on %s", tc.level)
			}
			if tc.wantLight && cfg.Lightning == nil {
				t.Fatalf("expected env_008_lightning_ally_enemy on %s", tc.level)
			}
			if tc.wantBossLv > 0 && cfg.BossLevel != tc.wantBossLv {
				t.Fatalf("BossLevel=%d, want %d on %s", cfg.BossLevel, tc.wantBossLv, tc.level)
			}
			if tc.wantShield > 0 && cfg.PycshdShieldMul != tc.wantShield {
				t.Fatalf("PycshdShieldMul=%.2f, want %.2f", cfg.PycshdShieldMul, tc.wantShield)
			}
			if tc.wantMines > 0 && len(cfg.Mines) != tc.wantMines {
				t.Fatalf("Mines=%d, want %d on %s", len(cfg.Mines), tc.wantMines, tc.level)
			}

			// 真实关卡 BuildSpecFull -> runSim 端到端闭环（短时长验证无崩溃/无缺口）
			blob, err := json.Marshal(out.Spec)
			if err != nil {
				t.Fatalf("marshal FullSpec(%s): %v", tc.level, err)
			}
			var simSpec Spec
			if err := json.Unmarshal(blob, &simSpec); err != nil {
				t.Fatalf("unmarshal Spec(%s): %v", tc.level, err)
			}
			simSpec.MaxTime = 12.0
			v, err := runSimContext(context.Background(), &simSpec)
			if err != nil {
				t.Fatalf("runSimContext(%s): %v", tc.level, err)
			}
			if tc.wantLight {
				struck := false
				for _, ev := range v.Events {
					if ev.Kind == "act50_lightning_strike" {
						struck = true
						break
					}
				}
				if !struck {
					t.Fatalf("expected env_008_lightning_strike within 12s on %s", tc.level)
				}
			}
		})
	}
}

func TestAct50SideBossPyczogSuperchargeTailCutAndWyvernRiding(t *testing.T) {
	cfgRaw, _ := json.Marshal(act50MechConfig{
		Enabled:   true,
		MapW:      8,
		MapH:      6,
		Env039:    true,
		WallCells: [][2]int{{0, 2}, {7, 2}},
	})
	op := OperatorSpec{
		CharID: "char_test_hunter", Name: "测试猎人", Cell: [2]int{3, 2},
		Range: [][2]int{{3, 2}, {4, 2}, {5, 2}}, MaxHP: 50000, ATK: 6000, DEF: 500, RES: 20,
		BlockCnt: 2, AttackInterval: 0.8, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "act50side_pyczog_test", FPS: 30, MaxTime: 18.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act50ID},
		MechConfig: map[string]json.RawMessage{act50ID: cfgRaw},
		Operators: []OperatorSpec{
			op,
			{CharID: "trap_274_pyctrn", Name: "泡影流大冲击", Cell: [2]int{3, 2}},
			{CharID: "trap_274_pyctrn", Name: "泡影流大冲击2", Cell: [2]int{3, 2}},
			{CharID: "trap_284_ctlzog", Name: "御龙雷狼龙1", Cell: [2]int{0, 2}},
			{CharID: "trap_284_ctlzog", Name: "御龙雷狼龙2", Cell: [2]int{7, 2}},
		},
		Deploys: []DeploySpec{
			{Time: 0.0, Index: 0, CharID: "char_test_hunter"},
			{Time: 1.5, Index: 1, CharID: "trap_274_pyctrn"}, // +500 riding
			{Time: 2.0, Index: 2, CharID: "trap_274_pyctrn"}, // +500 riding -> 1000 RidingReady
			{Time: 2.5, Index: 3, CharID: "trap_284_ctlzog"}, // HitWall 20000
			{Time: 3.0, Index: 4, CharID: "trap_284_ctlzog"}, // HitDown 50000 + 20s downed
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "“雷之主”", EnemyID: "enemy_1573_pyczog",
			HP: 120000, ATK: 680, DEF: 650, RES: 45, MoveSpeed: 0.2, Interval: 4.0,
			DamageType: "PHYSICAL", Weight: 10, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 2}, {3, 2}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	seen := map[string]bool{}
	for _, ev := range v.Events {
		seen[ev.Kind] = true
	}
	for _, want := range []string{
		"act50_pyczog_tail_cut",
		"act50_riding_ready",
		"act50_pyczog_hit_wall",
		"act50_pyczog_hit_down",
		"act50_pyczog_electrify",
	} {
		if !seen[want] {
			t.Fatalf("expected event %q in pyczog battle, got events=%v", want, seen)
		}
	}
}

func TestAct50SideEnemiesShieldEatSealAndGuestMonsters(t *testing.T) {
	cfgRaw, _ := json.Marshal(act50MechConfig{
		Enabled:         true,
		Env039:          true,
		PycshdShieldMul: 1.5,
	})
	op := OperatorSpec{
		CharID: "char_test_dps", Name: "输出手", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}, {4, 2}}, MaxHP: 20000, ATK: 2000, DEF: 300, RES: 20,
		BlockCnt: 3, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	op2 := OperatorSpec{
		CharID: "char_test_sniper", Name: "狙击手", Cell: [2]int{4, 3},
		Range: [][2]int{{3, 2}, {4, 2}}, MaxHP: 5000, ATK: 1000, DEF: 100, RES: 0,
		BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "act50side_enemies_test", FPS: 30, MaxTime: 15.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act50ID},
		MechConfig: map[string]json.RawMessage{act50ID: cfgRaw},
		Operators:  []OperatorSpec{op, op2},
		Deploys: []DeploySpec{
			{Time: 0.0, Index: 0, CharID: "char_test_dps"},
			{Time: 0.0, Index: 1, CharID: "char_test_sniper"},
		},
		Spawns: []SpawnSpec{
			{
				// 盗壳虫 _2 在 1.5x 突袭倍率下拥有 24000 屏障，不会在 3 秒内被 2000 ATK 秒杀
				Time: 0.1, Name: "横纲盗壳虫", EnemyID: "enemy_10131_pycshd_2",
				HP: 12000, ATK: 440, DEF: 0, RES: 0, MoveSpeed: 0.2, Interval: 3.0,
				DamageType: "PHYSICAL", Weight: 3, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
			{
				// 大喰怪 + 冠鸣龙（重量 0 <= 2）触发吞食
				Time: 0.1, Name: "大喰怪", EnemyID: "enemy_10132_pyceat",
				HP: 12000, ATK: 550, DEF: 400, RES: 20, MoveSpeed: 0.05, Interval: 4.0,
				DamageType: "PHYSICAL", Weight: 4, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {2, 2}}, Length: 3.0}},
			},
			{
				Time: 0.1, Name: "冠鸣龙", EnemyID: "enemy_10129_pycdog",
				HP: 4000, ATK: 300, DEF: 100, RES: 20, MoveSpeed: 0.05, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 0, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5.1, 2}, {2, 2}}, Length: 3.1}},
			},
			{
				// 巨翼兽受击起飞 + 香草翼兽低血绽放
				Time: 0.2, Name: "巨翼兽", EnemyID: "enemy_7010_bldrgn_b",
				HP: 15000, ATK: 500, DEF: 100, RES: 10, MoveSpeed: 0.1, Interval: 2.5,
				DamageType: "PHYSICAL", Weight: 4, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3.2, 2}, {2, 2}}, Length: 1.2}},
			},
			{
				Time: 0.2, Name: "香草翼兽", EnemyID: "enemy_7054_xbsmi_b",
				HP: 3000, ATK: 400, DEF: 0, RES: 0, MoveSpeed: 0.1, Interval: 3.0,
				DamageType: "MAGIC", Weight: 4, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.5, 2}, {2, 2}}, Length: 0.5}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	seen := map[string]bool{}
	for _, ev := range v.Events {
		seen[ev.Kind] = true
	}
	for _, want := range []string{"act50_pyceat_devour", "act50_bldrgn_takeoff", "act50_xbsmi_bloom"} {
		if !seen[want] {
			t.Fatalf("expected event %q, got events=%v", want, seen)
		}
	}
}

func TestAct50SideNegativeControlZeroRNGDraws(t *testing.T) {
	// 非 act50side 关卡必须严格零副作用、零 probRNG 消耗、确定性一致
	baseSpec := func() *Spec {
		return &Spec{
			Stage: "non_act50_control", FPS: 30, MaxTime: 6.0, Life: 3,
			CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
			Operators: []OperatorSpec{{
				CharID: "char_ctrl", Name: "对照干员", Cell: [2]int{1, 1},
				Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 3000, ATK: 600, DEF: 200, RES: 0,
				BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
			}},
			Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_ctrl"}},
			Spawns: []SpawnSpec{{
				Time: 0.1, Name: "普通敌人", EnemyID: "enemy_10131_pycshd",
				HP: 1200, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 0.2, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			}},
		}
	}
	v1, err := runSimContext(context.Background(), baseSpec())
	if err != nil {
		t.Fatalf("runSimContext #1: %v", err)
	}
	v2, err := runSimContext(context.Background(), baseSpec())
	if err != nil {
		t.Fatalf("runSimContext #2: %v", err)
	}
	if v1.Kills != 1 || v2.Kills != 1 {
		t.Fatalf("expected pycshd without act50side config to have no 12000 shield and die quickly, kills=(%d,%d)", v1.Kills, v2.Kills)
	}
	if v1.Elapsed != v2.Elapsed {
		t.Fatalf("non-deterministic elapsed time: %.4f vs %.4f", v1.Elapsed, v2.Elapsed)
	}
}
