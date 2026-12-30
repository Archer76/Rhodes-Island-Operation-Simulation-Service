package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func mrHasEvent(v *Verdict, kind string) bool {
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

func mrCountEvents(v *Verdict, kind string) int {
	n := 0
	if v == nil {
		return 0
	}
	for _, ev := range v.Events {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func TestMainReunionStageMatchLogic(t *testing.T) {
	shouldMatch := [][2]string{
		{"level_main_01-01", "1-1"},
		{"level_main_02-10", "2-10"},
		{"level_main_03-08", "3-8"},
		{"level_main_04-10", "4-10"},
		{"level_main_05-10", "5-10"},
		{"level_main_06-16", "6-16"},
		{"level_main_07-18", "7-18"},
		{"level_main_08-01", "R8-1"},
		{"main_08-08", "M8-8"},
		{"main_08-17", "JT8-3"},
		{"level_hard_05-04", "H5-4"},
		{"level_hard_06-04", "H6-4"},
		{"level_hard_07-04", "H7-4"},
		{"level_hard_08-04", "H8-4"},
		{"", "JT8-2"},
		{"", "H7-1"},
	}
	for _, tc := range shouldMatch {
		if !isMainReunionStageMatch(tc[0], tc[1]) {
			t.Errorf("expected match for levelID=%q code=%q", tc[0], tc[1])
		}
	}

	shouldNotMatch := [][2]string{
		{"act56side_01", "DS-1"},
		{"act31side_08", "HS-8"},
		{"act1mainss_01", "14-1"},
		{"act17d0_01", "1-1"}, // act* 支线显式排除
		{"a001_01", "GT-1"},
		{"level_main_09-01", "9-1"},
		{"level_main_14-01", "14-1"},
	}
	for _, tc := range shouldNotMatch {
		if isMainReunionStageMatch(tc[0], tc[1]) {
			t.Errorf("expected NO match for levelID=%q code=%q", tc[0], tc[1])
		}
	}
}

func TestMainReunionCh8TalulaAndDragonFire(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{Enabled: true, StageCode: "JT8-2"})

	// 干员 0：法术打手（ATK=3500），50%血前打 1750/s（~6s 打入半血），半血后塔露拉 RES 50->90 仅打 350/s，
	// 既验证半血 RES+80% 生效，也让塔露拉存活至施放加速后的 DragonFire (7s) 与 DanceFire (15s)
	dpsOp := OperatorSpec{
		CharID: "char_test_dps", Name: "法术打手", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}}, MaxHP: 50000, ATK: 3500, DEF: 500, RES: 50,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "MAGIC",
	}

	spec := &Spec{
		Stage: "main_08-16", FPS: 30, MaxTime: 30.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{dpsOp},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_dps"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "塔露拉", EnemyID: mrBossTalula,
				HP: 20000, ATK: 1000, DEF: 400, RES: 50, MoveSpeed: 0.2, Interval: 3.0,
				AttackRange: 2.5, ApplyWay: "RANGED", DamageType: "ARTS", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.5, 2}, {2, 2}, {0, 2}}, Length: 2.5}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_talula_halfhp") {
		t.Fatalf("expected Talulah to trigger half-HP phase")
	}
	if !mrHasEvent(v, "main_reunion_dragon_fire") {
		t.Fatalf("expected Talulah to cast DragonFire (faster 7s CD below 50%% HP)")
	}
	if !mrHasEvent(v, "main_reunion_dance_fire") {
		t.Fatalf("expected Talulah to cast DanceFire (faster 15s CD below 50%% HP)")
	}
}

func TestMainReunionCh8SmephiThreePhases(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{Enabled: true, StageCode: "M8-8"})

	// 干员 0：高真实伤害打穿歌者三个阶段；干员 1：站在一旁吃毒粉全局真伤
	dps := OperatorSpec{
		CharID: "char_test_smephi_dps", Name: "真伤输出", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}, {4, 2}}, MaxHP: 20000, ATK: 5000, DEF: 200, RES: 0,
		BlockCnt: 2, AttackInterval: 0.8, DamageType: "TRUE",
	}
	bystander := OperatorSpec{
		CharID: "char_test_bystander", Name: "旁观干员", Cell: [2]int{0, 0},
		Range: [][2]int{{0, 0}}, MaxHP: 20000, ATK: 0, DEF: 200, RES: 0,
		BlockCnt: 1, AttackInterval: 99, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_08-08", FPS: 30, MaxTime: 35.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{dps, bystander},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_test_smephi_dps"},
			{Time: 0, Index: 1, CharID: "char_test_bystander"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "梅菲斯特·歌者", EnemyID: mrBossSmephi,
				HP: 12000, ATK: 400, DEF: 100, RES: 20, MoveSpeed: 0.05, Interval: 3.0,
				AttackRange: 2.5, ApplyWay: "RANGED", DamageType: "ARTS", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_smephi_poison_stack") {
		t.Fatalf("expected smephi Poison Dust stack trigger")
	}
	if !mrHasEvent(v, "main_reunion_smephi_phase2") {
		t.Fatalf("expected smephi to enter Phase 2 (Dormant)")
	}
	if !mrHasEvent(v, "main_reunion_smephi_phase3") {
		t.Fatalf("expected smephi to enter Phase 3 (Rage)")
	}
	if v.Kills < 1 {
		t.Fatalf("expected smephi to die after Phase 3, got kills=%d", v.Kills)
	}
}

func TestMainReunionCh8BlackSnakeRebornAndScreenAttack(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{Enabled: true, StageCode: "JT8-3"})

	dps := OperatorSpec{
		CharID: "char_test_bs_dps", Name: "决战输出", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}}, MaxHP: 50000, ATK: 25000, DEF: 300, RES: 20,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "TRUE",
	}
	adj := OperatorSpec{
		CharID: "char_test_bs_adj", Name: "邻格干员", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}}, MaxHP: 50000, ATK: 0, DEF: 300, RES: 20,
		BlockCnt: 1, AttackInterval: 99, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_08-17", FPS: 30, MaxTime: 100.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{dps, adj},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_test_bs_dps"},
			{Time: 0, Index: 1, CharID: "char_test_bs_adj"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "不死的黑蛇", EnemyID: mrBossBsnake,
				HP: 10000, ATK: 500, DEF: 200, RES: 20, MoveSpeed: 0.02, Interval: 4.0,
				AttackRange: 1.5, ApplyWay: "MELEE", DamageType: "TRUE", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.5, 2}, {2, 2}}, Length: 0.5}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_bsnake_reborn_p2") {
		t.Fatalf("expected bsnake 1st death -> P2 reborn")
	}
	if !mrHasEvent(v, "main_reunion_bsnake_reborn_final") {
		t.Fatalf("expected bsnake 2nd death -> final ScreenAttack")
	}
	if mrCountEvents(v, "main_reunion_bsnake_screen_wave") < 20 {
		t.Fatalf("expected 20 total ScreenAttack waves across 2 phases, got %d", mrCountEvents(v, "main_reunion_bsnake_screen_wave"))
	}
	if !mrHasEvent(v, "main_reunion_bsnake_final_death") || v.Kills < 1 {
		t.Fatalf("expected bsnake final death after 2nd ScreenAttack, kills=%d", v.Kills)
	}
}

func TestMainReunionCh8Traps(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{
		Enabled:   true,
		StageCode: "R8-8",
		Traps: []mainReunionTrapSpec{
			{Key: "trap_021_flame", Cell: [2]int{4, 2}},
			{Key: "trap_022_frosts_friend", Cell: [2]int{3, 4}},
			{Key: "trap_023_ore_friend", Cell: [2]int{3, 1}},
		},
	})

	op := OperatorSpec{
		CharID: "char_test_op", Name: "靶子", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}}, MaxHP: 20000, ATK: 0, DEF: 100, RES: 0,
		BlockCnt: 1, AttackInterval: 99, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_08-08", FPS: 30, MaxTime: 27.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_op"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "木桩A", EnemyID: "enemy_1000_gopro",
				HP: 1500, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.001, Interval: 99,
				DamageType: "PHYSICAL", LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {1, 1}}, Length: 1.0}},
			},
			{
				Time: 0.2, Name: "木桩B", EnemyID: "enemy_1000_gopro",
				HP: 5000, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.001, Interval: 99,
				DamageType: "PHYSICAL", LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 4}, {1, 4}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_flame_pulse") {
		t.Fatalf("expected trap_021_flame pulse at 25s")
	}
	if !mrHasEvent(v, "main_reunion_frosts_friend_pulse") {
		t.Fatalf("expected trap_022_frosts_friend pulse at 15s")
	}
	if !mrHasEvent(v, "main_reunion_ore_friend_pulse") {
		t.Fatalf("expected trap_023_ore_friend pulse at 15s")
	}
	// 木桩A (HP 1500) 站在 trap_023_ore_friend 的 x-1=(2,1) 格，15s 时被 2000 真伤秒杀
	if v.Kills < 1 {
		t.Fatalf("expected trap_023_ore_friend to kill 1500 HP enemy in x-1, kills=%d", v.Kills)
	}
}

func TestMainReunionCh7PatriotAndTraps(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{
		Enabled:         true,
		StageCode:       "7-18",
		HighGroundCells: [][2]int{{0, 0}, {5, 0}},
		Traps: []mainReunionTrapSpec{
			{Key: "trap_011_ore", Cell: [2]int{3, 2}},
		},
	})

	dps := OperatorSpec{
		CharID: "char_test_pat_dps", Name: "真伤近卫", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}}, MaxHP: 80000, ATK: 5000, DEF: 500, RES: 0,
		BlockCnt: 2, AttackInterval: 1.0, DamageType: "TRUE",
	}
	sniperFar := OperatorSpec{
		CharID: "char_test_sniper", Name: "远高台狙击", Cell: [2]int{5, 0},
		Range: [][2]int{{5, 0}}, MaxHP: 5000, ATK: 0, DEF: 100, RES: 0,
		BlockCnt: 0, Profession: "SNIPER", AttackInterval: 99, DamageType: "PHYSICAL",
	}
	mineToken := OperatorSpec{
		CharID: "trap_012_mine", Name: "源石地雷", Cell: [2]int{4, 3},
		Range: [][2]int{{4, 3}}, MaxHP: 100, ATK: 0, DEF: 0, RES: 0,
		BlockCnt: 0, AttackInterval: 99, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_07-18", FPS: 30, MaxTime: 90.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{dps, sniperFar, mineToken},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "char_test_pat_dps"},
			{Time: 0, Index: 1, CharID: "char_test_sniper"},
			{Time: 0.1, Index: 2, CharID: "trap_012_mine"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "爱国者", EnemyID: mrBossPatrt,
				HP: 12000, ATK: 1000, DEF: 700, RES: 45, MoveSpeed: 0.2, Interval: 3.0,
				AttackRange: 0.85, ApplyWay: "MELEE", DamageType: "PHYSICAL", Weight: 7, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.1, 2}, {2, 2}, {0, 2}}, Length: 2.1}},
			},
			// 26s 刷出踩雷小怪，验证地雷 25s 装填后引爆 2000 真伤
			{
				Time: 26.0, Name: "踩雷兵", EnemyID: "enemy_1000_gopro",
				HP: 1800, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.5, Interval: 99,
				DamageType: "PHYSICAL", LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 3}, {3, 3}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_patriot_reborn") {
		t.Fatalf("expected Patriot P1->60s reborn")
	}
	if !mrHasEvent(v, "main_reunion_patriot_p2") {
		t.Fatalf("expected Patriot to enter P2 after 60s reborn")
	}
	if !mrHasEvent(v, "main_reunion_patriot_spear") {
		t.Fatalf("expected Patriot P2 throwspear[Rage] to fire on farthest high-ground op; events=%+v", v.Events)
	}
	if !mrHasEvent(v, "main_reunion_ore_pulse") {
		t.Fatalf("expected trap_011_ore pulse")
	}
	if !mrHasEvent(v, "main_reunion_mine_detonate") {
		t.Fatalf("expected deployed trap_012_mine to arm (25s) and detonate on enemy")
	}
}

func TestMainReunionCh6FrostNovaAndFrostTrap(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{
		Enabled:         true,
		StageCode:       "6-17",
		DeployableCells: [][2]int{{2, 2}, {2, 3}, {3, 2}, {3, 3}},
		Traps: []mainReunionTrapSpec{
			{Key: "trap_010_frosts", Cell: [2]int{3, 3}},
		},
	})

	op := OperatorSpec{
		CharID: "char_test_fn_op", Name: "前排", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}}, MaxHP: 20000, ATK: 0, DEF: 200, RES: 20,
		BlockCnt: 2, AttackInterval: 99, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_06-17", FPS: 30, MaxTime: 40.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_fn_op"}},
		Spawns: []SpawnSpec{
			// 6-17 特殊霜星 S（enemy_1510_frstar2_s）无普攻、无重生，每秒流失 2000 HP：HP=34000 -> 17s 自行耗尽阵亡（覆盖 15s 冰晶脉冲）
			{
				Time: 0.2, Name: "霜星·冬痕", EnemyID: "enemy_1510_frstar2_s",
				HP: 34000, ATK: 600, DEF: 200, RES: 50, MoveSpeed: 0.01, Interval: 4.0,
				AttackRange: 2.5, ApplyWay: "RANGED", DamageType: "ARTS", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if mrHasEvent(v, "main_reunion_frstar2_reborn") {
		t.Fatalf("enemy_1510_frstar2_s must not trigger reborn (P0-02)")
	}
	if mrHasEvent(v, "main_reunion_frstar2_p2") {
		t.Fatalf("enemy_1510_frstar2_s must not enter P2 (P0-02)")
	}
	if !mrHasEvent(v, "main_reunion_frosts_pulse") {
		t.Fatalf("expected trap_010_frosts pulse at 15s")
	}
	if v.Kills < 1 {
		t.Fatalf("expected enemy_1510_frstar2_s to die from HP drain without reborn, kills=%d", v.Kills)
	}
}

func TestMainReunionCh5MephistoFaustAndBallista(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{
		Enabled:   true,
		StageCode: "5-10",
		Traps: []mainReunionTrapSpec{
			{Key: "trap_007_ballis", Cell: [2]int{0, 2}, Dir: "Right"},
		},
	})

	op := OperatorSpec{
		CharID: "char_test_ch5_op", Name: "重装", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}}, MaxHP: 20000, ATK: 500, DEF: 500, RES: 0,
		BlockCnt: 3, AttackInterval: 2.0, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "main_05-10", FPS: 30, MaxTime: 20.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{op},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_ch5_op"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "梅菲斯特", EnemyID: mrBossMephi,
				HP: 20000, ATK: 500, DEF: 200, RES: 20, MoveSpeed: 0.01, Interval: 4.0,
				AttackRange: 2.5, ApplyWay: "RANGED", DamageType: "ARTS", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
			{
				Time: 0.2, Name: "浮士德", EnemyID: mrBossFaust,
				HP: 20000, ATK: 800, DEF: 200, RES: 20, MoveSpeed: 0.01, Interval: 4.0,
				AttackRange: 5.0, ApplyWay: "RANGED", DamageType: "PHYSICAL", Weight: 5, LifeCost: 2,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 2}, {2, 2}}, Length: 2.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_mephi_heal") {
		t.Fatalf("expected Mephisto Ch5 to heal injured enemies every 6s")
	}
	if !mrHasEvent(v, "main_reunion_faust_crit") {
		t.Fatalf("expected Faust to fire CriticalHit at 17s")
	}
	if !mrHasEvent(v, "main_reunion_ballista_hit") {
		t.Fatalf("expected trap_007_ballis to hit first op along Right ray")
	}
}

func TestMainReunionCh1To4BossesAndEMP(t *testing.T) {
	cfgRaw, _ := json.Marshal(mainReunionMechConfig{
		Enabled:   true,
		StageCode: "1-12",
		Traps: []mainReunionTrapSpec{
			{Key: "trap_002_emp", Cell: [2]int{3, 2}},
		},
	})

	tank := OperatorSpec{
		CharID: "char_test_tank", Name: "盾卫", Cell: [2]int{2, 2},
		Range: [][2]int{{2, 2}, {3, 2}}, MaxHP: 30000, ATK: 600, DEF: 600, RES: 20,
		BlockCnt: 3, AttackInterval: 1.5, DamageType: "TRUE",
	}

	spec := &Spec{
		Stage: "main_01-12", FPS: 30, MaxTime: 25.0, Life: 10,
		CostInit: 30, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{mainReunionID: cfgRaw},
		Operators:  []OperatorSpec{tank},
		Deploys:    []DeploySpec{{Time: 0, Index: 0, CharID: "char_test_tank"}},
		SkillUses:  []SkillUseSpec{{Time: 2.0, Cell: [2]int{3, 2}}}, // 手动触发 EMP (10 DP)
		Spawns: []SpawnSpec{
			{
				Time: 0.2, Name: "W", EnemyID: mrBossCqbw,
				HP: 5000, ATK: 500, DEF: 100, RES: 10, MoveSpeed: 0.01, Interval: 4.0,
				AttackRange: 3.0, ApplyWay: "RANGED", DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
			{
				Time: 0.2, Name: "弑君者", EnemyID: mrBossCrowns,
				HP: 20000, ATK: 400, DEF: 100, RES: 10, MoveSpeed: 0.8, Interval: 2.0,
				AttackRange: 0, ApplyWay: "MELEE", DamageType: "PHYSICAL", Weight: 3, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {1, 2}}, Length: 2.0}},
			},
			{
				Time: 0.2, Name: "碎骨", EnemyID: mrBossSkulsr,
				HP: 10000, ATK: 600, DEF: 200, RES: 10, MoveSpeed: 0.01, Interval: 3.0,
				AttackRange: 3.0, ApplyWay: "RANGED", DamageType: "PHYSICAL", Weight: 4, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 2}, {2, 2}}, Length: 2.0}},
			},
			{
				Time: 0.2, Name: "霜星", EnemyID: mrBossFrstar,
				HP: 15000, ATK: 500, DEF: 200, RES: 30, MoveSpeed: 0.01, Interval: 4.0,
				AttackRange: 2.5, ApplyWay: "RANGED", DamageType: "ARTS", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if !mrHasEvent(v, "main_reunion_emp_activate") {
		t.Fatalf("expected manual trap_002_emp activation at t=2.0")
	}
	if !mrHasEvent(v, "main_reunion_w_c4_plant") || !mrHasEvent(v, "main_reunion_w_c4_explode") {
		t.Fatalf("expected W C4 plant and explode events")
	}
	if !mrHasEvent(v, "main_reunion_crowns_blink") {
		t.Fatalf("expected Crownslayer blink when blocked")
	}
	if !mrHasEvent(v, "main_reunion_arctic_blast") {
		t.Fatalf("expected Ch4 FrostNova ArcticBlast event")
	}
}

func TestMainReunionStagePackLoadingCh1To8(t *testing.T) {
	chdirRepoRootForData(t)
	dbRoot := stagePackTestDir("data")
	enemyDBPath := filepath.Join(dbRoot, "enemydb_pure.sqlite")
	if _, err := os.Stat(enemyDBPath); err != nil {
		t.Skipf("enemydb_pure.sqlite not found at %s: %v", enemyDBPath, err)
	}
	enemyLib, err := LoadPureEnemyLibrary(enemyDBPath)
	if err != nil {
		t.Fatalf("LoadPureEnemyLibrary: %v", err)
	}

	for ch := 1; ch <= 8; ch++ {
		packPath := filepath.Join(dbRoot, fmt.Sprintf("stages_main_%d.sqlite", ch))
		t.Run(fmt.Sprintf("main_%d", ch), func(t *testing.T) {
			if _, err := os.Stat(packPath); err != nil {
				t.Fatalf("missing pack %s: %v", packPath, err)
			}
			db, err := sql.Open("sqlite", packPath)
			if err != nil {
				t.Fatalf("open %s: %v", packPath, err)
			}
			defer db.Close()

			rows, err := db.Query(`SELECT stage_id, difficulty, code FROM stage LIMIT 3`)
			if err != nil {
				t.Fatalf("query stage table in %s: %v", packPath, err)
			}
			defer rows.Close()

			loaded := 0
			for rows.Next() {
				var stageID, diff, code string
				if err := rows.Scan(&stageID, &diff, &code); err != nil {
					t.Fatalf("scan: %v", err)
				}
				spec, err := LoadStageFromPack(packPath, stageID, diff, enemyLib)
				if err != nil {
					t.Fatalf("LoadStageFromPack(%s, %s, %s): %v", packPath, stageID, diff, err)
				}
				if spec.Life <= 0 {
					t.Fatalf("expected positive life for %s (%s), got %d", stageID, code, spec.Life)
				}
				loaded++
			}
			if loaded == 0 {
				t.Fatalf("no stages found in %s", packPath)
			}
		})
	}
}
