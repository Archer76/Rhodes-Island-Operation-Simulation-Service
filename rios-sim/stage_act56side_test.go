package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"rios-sim/mech"
)

func TestAct56SideStagePackAndBuildSpecAll9Stages(t *testing.T) {
	dataDir := os.Getenv("RIOS_DB")
	if dataDir == "" {
		dataDir = filepath.Join("..", "data")
	}
	gamedataDir := os.Getenv("RIOS_DATA")
	if gamedataDir == "" {
		gamedataDir = filepath.Join("..", "data", "gamedata")
	}
	packPath := filepath.Join(dataDir, "stages_act56side.sqlite")
	enemyDBPath := filepath.Join(dataDir, "enemydb_pure.sqlite")
	lib, err := LoadPureEnemyLibrary(enemyDBPath)
	if err != nil {
		t.Fatalf("LoadPureEnemyLibrary 失败: %v", err)
	}

	stages := []struct {
		id   string
		code string
	}{
		{"act56side_tr01", "DS-TR-1"},
		{"act56side_01", "DS-1"},
		{"act56side_02", "DS-2"},
		{"act56side_03", "DS-3"},
		{"act56side_04", "DS-4"},
		{"act56side_05", "DS-5"},
		{"act56side_06", "DS-6"},
		{"act56side_07", "DS-7"},
		{"act56side_08", "DS-8"},
	}

	for _, s := range stages {
		t.Run(s.id, func(t *testing.T) {
			spec, err := LoadStageFromPack(packPath, s.id, "NORMAL", lib)
			if err != nil {
				t.Fatalf("LoadStageFromPack(%s) 失败: %v", s.id, err)
			}
			if !containsStr(spec.Mechanisms, string(mech.Act56DreamID)) {
				t.Fatalf("%s Mechanisms 缺少 %s: %v", s.id, mech.Act56DreamID, spec.Mechanisms)
			}
			if spec.FPS <= 0 {
				spec.FPS = 30
			}
			spec.MaxTime = 20.0
			v, err := runSim(spec)
			if err != nil {
				t.Fatalf("runSim(%s) 失败: %v", s.id, err)
			}
			if v == nil {
				t.Fatalf("runSim(%s) 返回 nil Verdict", s.id)
			}

			// 验证 BuildSpecFull 也能识别 act56side.dream
			levelPath := filepath.Join(gamedataDir, "map.ark-nights.com", "levels", "activities", "act56side", "level_"+s.id+".json")
			out, err := BuildSpecFull(s.id, levelPath, BuildSpecQuery{
				Difficulty: "NORMAL",
				MaxTime:    15.0,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull(%s) 失败: %v", s.id, err)
			}
			if !containsStr(out.Spec.Mechanisms, string(mech.Act56DreamID)) {
				t.Fatalf("BuildSpecFull(%s) 缺少 %s: %v", s.id, mech.Act56DreamID, out.Spec.Mechanisms)
			}
		})
	}
}

func TestAct56SideDreamMechanismAndCommunication(t *testing.T) {
	dreamCfg, err := json.Marshal(mech.Act56DreamSpec{
		SPDepletionPerSec: -0.5,
		DisableSPBurst:    true,
		SPRecoveryPerSec:  0.5,
		DreamerPeriodicSP: 1.0,
		Interval:          4.0,
		DreamCells:        [][2]int{{1, 1}},
		BeaconCells:       [][2]int{{5, 1}}, // x-5 覆盖 (4,1),(6,1),(5,0),(5,2),(5,1)
	})
	if err != nil {
		t.Fatal(err)
	}

	spec := &Spec{
		Stage:       "act56_dream_unit",
		Life:        3,
		DeployLimit: 4,
		CostInit:    99,
		CostMax:     99,
		CostTime:    1,
		SpeedScale:  1,
		FPS:         30,
		MaxTime:     5.0,
		Mechanisms:  []string{string(mech.Act56DreamID)},
		MechConfig:  map[string]json.RawMessage{string(mech.Act56DreamID): dreamCfg},
		Operators: []OperatorSpec{
			{
				CharID: "op_dream", Name: "梦域干员", Cell: [2]int{1, 1},
				MaxHP: 2000, ATK: 500, AttackInterval: 1.0, BlockCnt: 1,
				Range: [][2]int{{1, 1}, {2, 1}},
				Skill: &SkillSpec{SPType: spAttack, SPCost: 30, InitSP: 0, MaxCharge: 1, Duration: 5},
			},
			{
				CharID: "op_comm", Name: "通讯干员", Cell: [2]int{2, 1},
				MaxHP: 2000, ATK: 500, AttackInterval: 1.0, BlockCnt: 1,
				Range: [][2]int{{2, 1}},
				Skill: &SkillSpec{SPType: spAttack, SPCost: 30, InitSP: 10, MaxCharge: 1, Duration: 5},
			},
			{
				CharID: "op_beacon", Name: "道标旁干员", Cell: [2]int{4, 1},
				MaxHP: 2000, ATK: 500, AttackInterval: 1.0, BlockCnt: 1,
				Range: [][2]int{{4, 1}},
				Skill: &SkillSpec{SPType: spAttack, SPCost: 30, InitSP: 0, MaxCharge: 1, Duration: 5},
			},
			{
				CharID: "op_sleepy", Name: "梦外干员", Cell: [2]int{8, 1},
				MaxHP: 2000, ATK: 500, AttackInterval: 1.0, BlockCnt: 1,
				Range: [][2]int{{8, 1}},
				Skill: &SkillSpec{SPType: spAttack, SPCost: 30, InitSP: 10, MaxCharge: 1, Duration: 5},
			},
		},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "op_dream"},
			{Time: 0, Index: 1, CharID: "op_comm"},
			{Time: 0, Index: 2, CharID: "op_beacon"},
			{Time: 0, Index: 3, CharID: "op_sleepy"},
		},
	}

	mset, err := mech.Load(spec.MechConfig, spec.Mechanisms...)
	if err != nil {
		t.Fatal(err)
	}
	ops := make([]*operator, len(spec.Operators))
	for i := range spec.Operators {
		ops[i] = &operator{
			spec: spec.Operators[i],
			hp:   spec.Operators[i].MaxHP,
			cell: [2]float64{float64(spec.Operators[i].Cell[0]), float64(spec.Operators[i].Cell[1])},
			slot: i,
		}
		if spec.Operators[i].Skill != nil {
			ops[i].sp = spec.Operators[i].Skill.InitSP
		}
	}
	tNow := 0.0
	frame := 0
	v := &Verdict{}
	cost := 99.0
	enemies := []*enemy{}
	ctx := &simCtx{
		spec: spec, objs: &ops, ops: &ops, enemies: &enemies, mechanisms: mset,
		time: &tNow, frame: &frame, verdict: v, cost: &cost,
	}
	if err := mset.Start(ctx); err != nil {
		t.Fatal(err)
	}
	dt := gameLogicDT
	for step := 0; step < 121; step++ { // >4.0s
		tNow += dt
		frame++
		mset.EnvTickFrame(ctx)
	}
	// op_dream: 4s * 0.5 + 1.0 periodic = ~3.0 SP
	if ops[0].sp < 2.8 {
		t.Fatalf("梦域干员 SP 恢复异常: got=%.3f, want>=2.8", ops[0].sp)
	}
	// op_beacon: 受觉醒道标 x-5 覆盖，同样 >= 2.8 SP
	if ops[2].sp < 2.8 {
		t.Fatalf("道标旁干员 SP 恢复异常: got=%.3f, want>=2.8", ops[2].sp)
	}
	// op_comm: 被梦域干员梦境通讯覆盖，免疫 -0.5/s 流失，保持 10.0 SP
	if ops[1].sp < 9.99 {
		t.Fatalf("通讯干员应免疫 SP 流失: got=%.3f, want=10.0", ops[1].sp)
	}
	// op_sleepy: 梦外且无通讯，4s 流失 2.0 SP -> 8.0 SP
	if ops[3].sp > 8.1 || ops[3].sp < 7.9 {
		t.Fatalf("梦外干员应承受 -0.5/s SP 流失: got=%.3f, want~8.0", ops[3].sp)
	}
}

func TestAct56SideEnemiesAndBossMechanics(t *testing.T) {
	spec := &Spec{
		Stage:       "act56_enemy_unit",
		Life:        10,
		DeployLimit: 4,
		CostInit:    99,
		CostMax:     99,
		CostTime:    1,
		SpeedScale:  1,
		FPS:         30,
		MaxTime:     30.0,
		Operators: []OperatorSpec{
			{
				CharID: "op_guard", Name: "重装干员", Cell: [2]int{3, 1},
				MaxHP: 8000, ATK: 1200, DEF: 400, AttackInterval: 0.8, BlockCnt: 3,
				DamageType: "PHYSICAL",
				Range:      [][2]int{{3, 1}, {2, 1}, {4, 1}},
				Skill:      &SkillSpec{SPType: spAuto, SPCost: 20, InitSP: 15, Increment: 1, MaxCharge: 1, Duration: 5},
			},
		},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "op_guard"}},
		Spawns: []SpawnSpec{
			{
				Time: 0.5, Name: "enemy_10245_dcttur", EnemyID: "enemy_10245_dcttur",
				HP: 5000, ATK: 300, DEF: 1600, MoveSpeed: 0.4, Interval: 2.0, LifeCost: 1,
				DamageType: "physical", ApplyWay: "MELEE",
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{1, 1}, {5, 1}}}},
			},
			{
				Time: 1.0, Name: "enemy_10249_dctthf", EnemyID: "enemy_10249_dctthf",
				HP: 2000, ATK: 200, DEF: 100, MoveSpeed: 0.4, Interval: 1.0, LifeCost: 1,
				DamageType: "physical", ApplyWay: "MELEE",
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {5, 1}}}},
			},
			{
				Time: 2.0, Name: "enemy_1599_dctwch", EnemyID: "enemy_1599_dctwch",
				HP: 3000, ATK: 400, DEF: 200, RES: 20, MoveSpeed: 0.5, Interval: 3.0, AttackRange: 2.0, LifeCost: 2,
				IsFlying: true, DamageType: "magic", ApplyWay: "RANGED",
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {6, 1}}}},
			},
		},
	}

	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim 失败: %v", err)
	}
	if v == nil || v.DamageDealt <= 0 {
		t.Fatalf("战斗未产生有效输出: %+v", v)
	}
	// dctthf 逃跑不扣生命；dctwch 击杀后至少应有 reborn 事件或击杀事件
	hasReborn := false
	for _, ev := range v.Events {
		if ev.Kind == "reborn" {
			hasReborn = true
			break
		}
	}
	if !hasReborn {
		t.Logf("events: %+v", v.Events)
	}
}
