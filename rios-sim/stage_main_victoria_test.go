package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

func mustMarshalVictoriaCfg(t *testing.T, cfg mainVictoriaConfig) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal victoria cfg: %v", err)
	}
	return b
}

func hasEventKind(v *Verdict, kind string) bool {
	if v == nil {
		return false
	}
	for _, ev := range v.Events {
		if ev.Kind == kind {
			return true
		}
	}
	return false
}

func TestMainVictoriaStageMatcher(t *testing.T) {
	pos := []struct {
		lid, code string
		want      int
	}{
		{"main_09-01", "9-1", 9},
		{"hard_09-01", "H9-1", 9},
		{"main_10-01", "10-1", 10},
		{"tough_10-17", "10-17", 10},
		{"easy_10-05", "10-5", 10},
		{"hard_10-03", "H10-3", 10},
		{"main_11-01", "11-1", 11},
		{"tough_11-20", "11-20", 11},
		{"easy_11-02", "11-2", 11},
		{"hard_11-04", "H11-4", 11},
		{"main_12-01", "12-1", 12},
		{"tough_12-20", "12-20", 12},
		{"easy_12-03", "12-3", 12},
		{"hard_12-04", "H12-4", 12},
		{"main_13-01", "13-1", 13},
		{"tough_13-21", "13-21", 13},
		{"easy_13-04", "13-4", 13},
		{"hard_13-04", "H13-4", 13},
		{"tr_19", "TR-19", 9},
		{"tr_21", "TR-21", 10},
		{"tr_24", "TR-24", 13},
	}
	for _, tc := range pos {
		if got := matchVictoriaChapter(tc.lid, tc.code); got != tc.want {
			t.Errorf("matchVictoriaChapter(%q, %q) = %d, want %d", tc.lid, tc.code, got, tc.want)
		}
	}

	neg := []struct{ lid, code string }{
		{"act31side_08", "HS-8"},
		{"act50side_01", "PY-1"},
		{"act56side_08", "DS-8"},
		{"act13side_01", "MN-1"},
		{"act10mini_01", "10-1"},
		{"a001_01", "GT-1"},
		{"main_08-01", "R8-1"},
		{"main_14-01", "14-1"},
	}
	for _, tc := range neg {
		if got := matchVictoriaChapter(tc.lid, tc.code); got != 0 {
			t.Errorf("matchVictoriaChapter(%q, %q) = %d, want 0 (must not match non-Victoria/act*)", tc.lid, tc.code, got)
		}
	}
}

func TestMainVictoriaPackLoading(t *testing.T) {
	chdirRepoRootForData(t)
	dbRoot := stagePackTestDir("data")
	enemyLib, err := LoadPureEnemyLibrary(filepath.Join(dbRoot, "enemydb_pure.sqlite"))
	if err != nil {
		t.Fatalf("LoadPureEnemyLibrary: %v", err)
	}

	for _, ch := range []int{9, 10, 11, 12, 13} {
		t.Run(fmt.Sprintf("main_%d", ch), func(t *testing.T) {
			packPath := filepath.Join(dbRoot, fmt.Sprintf("stages_main_%d.sqlite", ch))
			db, err := sql.Open("sqlite", packPath)
			if err != nil {
				t.Fatalf("open %s: %v", packPath, err)
			}
			defer db.Close()

			rows, err := db.Query(`SELECT stage_id, difficulty, code FROM stage WHERE difficulty = 'NORMAL' LIMIT 3`)
			if err != nil {
				t.Fatalf("query %s: %v", packPath, err)
			}
			defer rows.Close()

			loaded := 0
			for rows.Next() {
				var sid, diff, code string
				if err := rows.Scan(&sid, &diff, &code); err != nil {
					t.Fatalf("scan: %v", err)
				}
				spec, err := LoadStageFromPack(packPath, sid, diff, enemyLib)
				if err != nil {
					t.Fatalf("LoadStageFromPack(%s, %s): %v", sid, diff, err)
				}
				if spec.Life <= 0 {
					t.Fatalf("stage %s has non-positive life %d", sid, spec.Life)
				}
				if got := matchVictoriaChapter(sid, code); got != ch {
					t.Errorf("matchVictoriaChapter(%q, %q) = %d, want %d", sid, code, got, ch)
				}
				loaded++
			}
			if loaded == 0 {
				t.Fatalf("no stages loaded from %s", packPath)
			}
		})
	}
}

func TestMainVictoriaCh13BlordBmbcarDseedOutset(t *testing.T) {
	// 1. blord P1 致命伤触发 20s 血泉无敌并自毁 + BloodFog
	t.Run("BlordP1BloodFountain", func(t *testing.T) {
		cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
			Enabled: true, Chapter: 13,
			Outsets: [][2]int{{0, 0}},
		})
		op := OperatorSpec{
			CharID: "char_dps", Name: "输出", Cell: [2]int{1, 1},
			Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 20000, ATK: 6000, DEF: 200, RES: 20,
			BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
		}
		spec := &Spec{
			Stage: "main_13-21", FPS: 30, MaxTime: 45.0, Life: 3,
			CostInit: 30, CostMax: 99, CostTime: 1, SpeedScale: 1,
			Mechanisms: []string{mainVictoriaID},
			MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
			Operators:  []OperatorSpec{op},
			Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_dps"}},
			SkillUses:  []SkillUseSpec{{Time: 41.0, Cell: [2]int{0, 0}}},
			Spawns: []SpawnSpec{
				{
					Time: 0.1, Name: "杜卡雷P1", EnemyID: "enemy_1547_blord",
					HP: 5000, ATK: 500, DEF: 0, RES: 0, MoveSpeed: 0.05, Interval: 2.0,
					DamageType: "ARTS", Weight: 5, LifeCost: 2,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
				},
				{
					Time: 42.0, Name: "尾波杂兵", EnemyID: "enemy_1000_gopro",
					HP: 100, ATK: 10, DEF: 0, RES: 0, MoveSpeed: 0.5, Interval: 2.0,
					DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
				},
			},
		}
		v, err := runSimContext(context.Background(), spec)
		if err != nil {
			t.Fatalf("runSimContext: %v", err)
		}
		if !hasEventKind(v, "blord_blood_fountain_start") {
			t.Fatalf("expected blord_blood_fountain_start event")
		}
		if !hasEventKind(v, "outset_activated") {
			t.Fatalf("expected outset_activated event after 40s SP + 10 DP")
		}
		if v.Kills < 1 {
			t.Fatalf("expected blord P1 to self-kill after 20s BloodFountain, kills=%d", v.Kills)
		}
	})

	// 2. blord_2 HpAura 被 bmbcar 5000 真伤爆炸关闭 + dseed 无祭坛 10%/s 掉血
	t.Run("Blord2HpAuraBmbcarAndDseed", func(t *testing.T) {
		cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
			Enabled: true, Chapter: 13,
		})
		spec := &Spec{
			Stage: "main_13-21_p2", FPS: 30, MaxTime: 15.0, Life: 10,
			CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
			Mechanisms: []string{mainVictoriaID},
			MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
			Spawns: []SpawnSpec{
				{
					Time: 0.1, Name: "杜卡雷P2", EnemyID: "enemy_1547_blord_2",
					HP: 50000, ATK: 600, DEF: 100, RES: 10, MoveSpeed: 0.01, Interval: 2.0,
					DamageType: "ARTS", Weight: 5, LifeCost: 2,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1.0}},
				},
				{
					Time: 0.5, Name: "变位炸弹", EnemyID: "enemy_1369_bmbcar1",
					HP: 1000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 1.0, Interval: 5.0,
					DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3.4, 1}, {2.4, 1}}, Length: 1.0}},
				},
				{
					Time: 0.1, Name: "血珀", EnemyID: "enemy_1367_dseed",
					HP: 1000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 5.0,
					DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{8, 8}, {8, 8}}, Length: 0.0}},
				},
			},
		}
		v, err := runSimContext(context.Background(), spec)
		if err != nil {
			t.Fatalf("runSimContext: %v", err)
		}
		if !hasEventKind(v, "bmbcar_explode") {
			t.Fatalf("expected bmbcar_explode event")
		}
		if !hasEventKind(v, "blord2_hpaura_disabled") {
			t.Fatalf("expected blord2_hpaura_disabled event")
		}
		// bmbcar self-kills + dseed decays 10%/s over 10s and dies -> kills >= 2
		if v.Kills < 2 {
			t.Fatalf("expected bmbcar + dseed to die, kills=%d", v.Kills)
		}
	})
}

func TestMainVictoriaCh12SightSystemWdslmAndSpies(t *testing.T) {
	cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
		Enabled: true, Chapter: 12, InitMaxCost: 20,
	})
	op := OperatorSpec{
		CharID: "char_blocker", Name: "挡哥", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}, {3, 1}}, MaxHP: 20000, ATK: 3000, DEF: 500, RES: 20,
		BlockCnt: 3, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "main_12-20", FPS: 30, MaxTime: 105.0, Life: 5,
		CostInit: 10, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainVictoriaID},
		MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_blocker"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "平民", EnemyID: "enemy_1313_wdfmr",
				HP: 1000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 2.0, Interval: 5.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.1, Name: "补给箱", EnemyID: "trap_111_wdfarm",
				HP: 1000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.01, Interval: 5.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 0,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 2.0, Name: "密探", EnemyID: "enemy_1314_wdspy",
				HP: 2000, ATK: 100, DEF: 0, RES: 0, MoveSpeed: 1.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1.0}},
			},
			{
				Time: 4.0, Name: "变形者集群", EnemyID: "enemy_1542_wdslm",
				HP: 8000, ATK: 300, DEF: 0, RES: 0, MoveSpeed: 1.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 3, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1.0}},
			},
			{
				Time: 0.5, Name: "过场单位", EnemyID: "enemy_1540_wdncr",
				HP: 1000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 2.0, Interval: 5.0,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {1, 1}}, Length: 2.0}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !hasEventKind(v, "wdfmr_escorted") {
		t.Fatalf("expected wdfmr_escorted event")
	}
	if !hasEventKind(v, "wdfarm_destroyed") {
		t.Fatalf("expected wdfarm_destroyed event")
	}
	if !hasEventKind(v, "victoria_spy_revealed") {
		t.Fatalf("expected victoria_spy_revealed event after detection")
	}
	if !hasEventKind(v, "wdslm_spawn_fragment") {
		t.Fatalf("expected wdslm_spawn_fragment at 50%% P1 HP")
	}
	if !hasEventKind(v, "wdslm_p2_enter") {
		t.Fatalf("expected wdslm_p2_enter after 30s reborn")
	}
	if !hasEventKind(v, "wdslm_mark_retreat") || !hasEventKind(v, "wdslm_force_retreat") {
		t.Fatalf("expected wdslm P2 halfHPSummon to mark and force-retreat operator after 15s")
	}
	// CostMax should have started at 20, +2 (wdfmr) +5 (wdfarm) = 27
	if spec.CostMax != 27 {
		t.Fatalf("expected spec.CostMax=27 (20+2+5), got %.1f", spec.CostMax)
	}
	// Cutscene unit (wdncr) & civilian (wdfmr) must have LifeCost=0
	for _, lk := range v.LeakEvents {
		if name, ok := lk[1].(string); ok && (name == "平民" || name == "过场单位") {
			if cost, ok := lk[2].(int); ok && cost != 0 {
				t.Fatalf("expected %s to have lifeCost=0, got %d", name, cost)
			}
		}
	}
}

func TestMainVictoriaCh11SteamKnightAndTraps(t *testing.T) {
	cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
		Enabled:  true,
		Chapter:  11,
		Larvas:   [][2]int{{0, 0}},
		Alladies: [][2]int{{1, 1}},
	})
	op := OperatorSpec{
		CharID: "char_tank", Name: "重装", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 40000, ATK: 4000, DEF: 500, RES: 20,
		BlockCnt: 3, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "main_11-20", FPS: 30, MaxTime: 40.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainVictoriaID},
		MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_tank"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "最后的蒸汽骑士", EnemyID: "enemy_1533_stmkgt",
				HP: 12000, ATK: 400, DEF: 2000, RES: 50, MoveSpeed: 0.8, Interval: 1.5,
				DamageType: "PHYSICAL", Weight: 6, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.2, Name: "特雷西斯", EnemyID: "enemy_1276_telex",
				HP: 50000, ATK: 1000, DEF: 1000, RES: 50, MoveSpeed: 2.0, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 10, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {0, 1}}, Length: 2.0}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !hasEventKind(v, "stmkgt_herobomb_ascend") || !hasEventKind(v, "stmkgt_herobomb_land") {
		t.Fatalf("expected Steam Knight HeroBomb ascend and land events")
	}
	if !hasEventKind(v, "stmkgt_p2_enter") {
		t.Fatalf("expected Steam Knight P2 enter after 8s reborn")
	}
	if v.Life != 5 {
		t.Fatalf("expected Telex to have life=0, got Life=%d", v.Life)
	}
}

func TestMainVictoriaCh10ManfredAndGunCtrl(t *testing.T) {
	cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
		Enabled: true, Chapter: 10,
		GunCtrls: []victoriaGunCtrlSpec{{Cell: [2]int{0, 0}, InitSP: 115, SPCost: 120}},
	})
	lowBlk := OperatorSpec{
		CharID: "char_vanguard", Name: "低阻挡", Cell: [2]int{5, 5},
		Range: [][2]int{{5, 5}}, MaxHP: 10000, ATK: 100, DEF: 100, RES: 0,
		BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	highBlk := OperatorSpec{
		CharID: "char_defender", Name: "高阻挡", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 20000, ATK: 4000, DEF: 300, RES: 10,
		BlockCnt: 3, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "main_10-17", FPS: 30, MaxTime: 40.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainVictoriaID},
		MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
		Operators:  []OperatorSpec{lowBlk, highBlk},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_vanguard"},
			{Time: 0, Index: 1, CharID: "char_defender"},
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "曼弗雷德", EnemyID: "enemy_1528_manfri",
			HP: 10000, ATK: 400, DEF: 100, RES: 10, MoveSpeed: 0.5, Interval: 1.5,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !hasEventKind(v, "gunctrl_fire") {
		t.Fatalf("expected gunctrl_fire event")
	}
	// Verify gunctrl targeted the highest-block operator ("高阻挡")
	targetedHigh := false
	for _, ev := range v.Events {
		if ev.Kind == "gunctrl_fire" && ev.Who == "高阻挡" {
			targetedHigh = true
			break
		}
	}
	if !targetedHigh {
		t.Fatalf("expected gunctrl to target highest-block operator '高阻挡'")
	}
	if !hasEventKind(v, "manfri_gunctrl_break") {
		t.Fatalf("expected manfri_gunctrl_break event when hit by gunctrl")
	}
	if !hasEventKind(v, "manfri_p2_enter") {
		t.Fatalf("expected manfri_p2_enter after 20s reborn")
	}
}

func TestMainVictoriaCh9MandraAndPillars(t *testing.T) {
	cfg := mustMarshalVictoriaCfg(t, mainVictoriaConfig{
		Enabled: true, Chapter: 9,
		Pillars: []victoriaPillarSpec{{Cell: [2]int{0, 1}, Dir: [2]int{1, 0}}}, // topples onto (1,1) and (2,1)
	})
	sacOp := OperatorSpec{
		CharID: "char_sac", Name: "被砸撤退", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}}, MaxHP: 10000, ATK: 100, DEF: 100, RES: 0,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	dpsOp := OperatorSpec{
		CharID: "char_dps", Name: "高攻输出", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 1}, {2, 2}}, MaxHP: 20000, ATK: 6000, DEF: 100, RES: 10,
		BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}
	spec := &Spec{
		Stage: "main_09-19", FPS: 30, MaxTime: 25.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainVictoriaID},
		MechConfig: map[string]json.RawMessage{mainVictoriaID: cfg},
		Operators:  []OperatorSpec{sacOp, dpsOp},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_sac"},
			{Time: 0, Index: 1, CharID: "char_dps"},
		},
		// t=1.0 手动推倒位于 (0,1) 的破碎支柱，砸向 (1,1) 与 (2,1)
		SkillUses: []SkillUseSpec{{Time: 1.0, Cell: [2]int{0, 1}}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "蔓德拉", EnemyID: "enemy_1523_mandra",
				HP: 25000, ATK: 400, DEF: 100, RES: 10, MoveSpeed: 0.01, Interval: 2.0,
				DamageType: "ARTS", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.1, Name: "深池石像鬼", EnemyID: "enemy_1172_dugago",
				HP: 50000, ATK: 400, DEF: 1000, RES: 50, MoveSpeed: 0.01, Interval: 2.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !hasEventKind(v, "dupilr_topple") {
		t.Fatalf("expected dupilr_topple event")
	}
	if !hasEventKind(v, "dupilr_force_retreat") {
		t.Fatalf("expected dupilr_force_retreat on ally in pillar path")
	}
	if !hasEventKind(v, "dupilr_instakill_dugago") {
		t.Fatalf("expected dupilr_instakill_dugago on enemy_1172_dugago")
	}
	if !hasEventKind(v, "mandra_stoneskin_broken") {
		t.Fatalf("expected mandra_stoneskin_broken event")
	}
	if !hasEventKind(v, "mandra_p2_enter") {
		t.Fatalf("expected mandra_p2_enter after P1 death + 5s reborn")
	}
	if !hasEventKind(v, "mandra_petrified_ray") {
		t.Fatalf("expected mandra_petrified_ray targeting highest-ATK operator")
	}
}
