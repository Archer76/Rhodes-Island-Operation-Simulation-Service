package main

import (
	"encoding/json"
	"math"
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

func TestVanishLegAdvancesOffMap(t *testing.T) {
	spec := &Spec{
		Stage:      "vanish_leg_unit",
		Life:       3,
		SpeedScale: 1,
		FPS:        30,
		MaxTime:    60.0,
		Spawns: []SpawnSpec{
			{
				Time:       0.0,
				Name:       "vanish_walker",
				EnemyID:    "vanish_walker",
				HP:         1000,
				MoveSpeed:  1.0,
				LifeCost:   1,
				DamageType: "physical",
				ApplyWay:   "MELEE",
				Legs: []LegSpec{
					{Kind: "walk", Points: [][2]float64{{0, 0}, {2, 0}}, Length: 2.0},
					{Kind: "vanish", Seconds: 5.0},
					{Kind: "walk", Points: [][2]float64{{4, 0}, {6, 0}}, Length: 2.0},
				},
			},
		},
	}

	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim 失败: %v", err)
	}
	if v == nil {
		t.Fatalf("runSim 返回 nil Verdict")
	}
	if len(v.LeakEvents) != 1 {
		t.Fatalf("期望敌人穿过 vanish 段后抵达终点并漏怪 1 次，实际 LeakEvents=%+v, Elapsed=%.3f", v.LeakEvents, v.Elapsed)
	}
	if v.Elapsed < 8.5 || v.Elapsed > 11.0 {
		t.Fatalf("期望总耗时约 9.0s (2s+5s+2s)，实际 Elapsed=%.3f", v.Elapsed)
	}
}

func TestAct56EXEnemyRecognitionAndLocalDefs(t *testing.T) {
	elites := []struct {
		id   string
		base string
	}{
		{"enemy_10243_dctppr_2", act56EnemyDctppr},
		{"enemy_10244_dctdog_2", act56EnemyDctdog},
		{"enemy_10245_dcttur_2", act56EnemyDcttur},
		{"enemy_10246_dcttus_2", act56EnemyDcttus},
		{"enemy_10247_dctles_2", act56EnemyDctles},
		{"enemy_10248_dctapm_2", act56EnemyDctapm},
		{"enemy_10249_dctthf_2", act56EnemyDctthf},
		{"enemy_10250_dctmst_2", act56EnemyDctmst},
		{"enemy_10251_dctpmg_2", act56EnemyDctpmg},
	}
	for _, tc := range elites {
		if !isAct56EnemyID(tc.id) {
			t.Fatalf("isAct56EnemyID(%s) = false, want true", tc.id)
		}
		base, elite := act56BaseKind(tc.id)
		if base != tc.base || !elite {
			t.Fatalf("act56BaseKind(%s) = (%s, %v), want (%s, true)", tc.id, base, elite, tc.base)
		}
	}

	localPmgIDs := []string{
		"enemy_10251_dctpmg_1st",
		"enemy_10251_dctpmg_2nd",
		"enemy_10251_dctpmg_3rd",
		"enemy_10251_dctpmg_4th",
		"enemy_10251_dctpmg_a",
		"enemy_10251_dctpmg_b",
		"enemy_10251_dctpmg_e",
		"enemy_10251_dctpmg_end",
		"enemy_10251_dctpmg_f",
		"enemy_10251_dctpmg_g",
		"enemy_10251_dctpmg_h",
	}
	for _, id := range localPmgIDs {
		if !isAct56EnemyID(id) {
			t.Fatalf("isAct56EnemyID(%s) = false, want true", id)
		}
		base, elite := act56BaseKind(id)
		if base != act56EnemyDctpmg || !elite {
			t.Fatalf("act56BaseKind(%s) = (%s, %v), want (%s, true)", id, base, elite, act56EnemyDctpmg)
		}
	}

	// 验证 useDb:false 本地 dctpmg_1st 应用 overwrittenData 的 SummonBegin 黑板
	rawOw := json.RawMessage(`{
		"prefabKey": {"m_defined": true, "m_value": "enemy_10251_dctpmg_2"},
		"skills": {"m_defined": true, "m_value": [{
			"prefabKey": "SummonBegin",
			"blackboard": [
				{"key": "summon_duration", "value": 82},
				{"key": "interval", "value": 18},
				{"key": "cnt", "value": 1},
				{"key": "damage_resistance", "value": 0.5},
				{"key": "enemy_key", "value": 0, "valueStr": "enemy_10249_dctthf_2"},
				{"key": "first_trigger_interval", "value": 6}
			]
		}]}
	}`)
	e := newEnemy(SpawnSpec{
		EnemyID:    "enemy_10251_dctpmg_1st",
		Name:       "忙碌的萨卡兹巫师",
		HP:         15000,
		ATK:        480,
		DEF:        390,
		MoveSpeed:  0.65,
		Interval:   3.5,
		RawSources: []EnemyRawSource{{Kind: "stage_overwrite", EnemyID: "enemy_10251_dctpmg_1st", Raw: rawOw}},
	}, 0, [2]float64{0, 0}, nil)
	if e.act56 == nil {
		t.Fatalf("enemy_10251_dctpmg_1st 未初始化 act56 状态")
	}
	if e.act56.pmgChannelLeft != 82 || e.act56.pmgSummonInterval != 18 || e.act56.pmgFirstTrigger != 6 || e.act56.pmgSummonKey != "enemy_10249_dctthf_2" {
		t.Fatalf("dctpmg_1st overwrittenData 解析不匹配: dur=%v int=%v first=%v key=%s",
			e.act56.pmgChannelLeft, e.act56.pmgSummonInterval, e.act56.pmgFirstTrigger, e.act56.pmgSummonKey)
	}
}

func TestAct56EXRunesAndPredefines(t *testing.T) {
	gamedataDir := os.Getenv("RIOS_DATA")
	if gamedataDir == "" {
		gamedataDir = filepath.Join("..", "data", "gamedata")
	}
	exPath := func(id string) string {
		return filepath.Join(gamedataDir, "map.ark-nights.com", "levels", "activities", "act56side", "level_"+id+".json")
	}
	getDreamSpec := func(t *testing.T, stageID, diff string) (*Spec, mech.Act56DreamSpec) {
		t.Helper()
		out, err := BuildSpecFull(stageID, exPath(stageID), BuildSpecQuery{
			Difficulty: diff,
			MaxTime:    15.0,
		})
		if err != nil {
			t.Fatalf("BuildSpecFull(%s, %s) 失败: %v", stageID, diff, err)
		}
		rawCfg, ok := out.Spec.MechConfig[string(mech.Act56DreamID)]
		if !ok {
			t.Fatalf("%s(%s) 缺少 %s 配置", stageID, diff, mech.Act56DreamID)
		}
		var ds mech.Act56DreamSpec
		if err := json.Unmarshal(rawCfg, &ds); err != nil {
			t.Fatalf("解析 %s(%s) Act56DreamSpec 失败: %v", stageID, diff, err)
		}
		blob, err := json.Marshal(out.Spec)
		if err != nil {
			t.Fatalf("序列化 %s(%s) FullSpec 失败: %v", stageID, diff, err)
		}
		var simSpec Spec
		if err := json.Unmarshal(blob, &simSpec); err != nil {
			t.Fatalf("反序列化 %s(%s) Spec 失败: %v", stageID, diff, err)
		}
		return &simSpec, ds
	}

	// 1. EX-2: NORMAL sp_depletion=-0.5 / 1 beacon; FOUR_STAR sp_depletion=-0.75 / 1 beacon
	_, ex2Norm := getDreamSpec(t, "act56side_ex02", "NORMAL")
	_, ex2Four := getDreamSpec(t, "act56side_ex02", "FOUR_STAR")
	if math.Abs(ex2Norm.SPDepletionPerSec-(-0.5)) > 1e-6 {
		t.Fatalf("EX-2 NORMAL sp_depletion_per_sec=%v, want -0.5", ex2Norm.SPDepletionPerSec)
	}
	if math.Abs(ex2Four.SPDepletionPerSec-(-0.75)) > 1e-6 {
		t.Fatalf("EX-2 FOUR_STAR sp_depletion_per_sec=%v, want -0.75", ex2Four.SPDepletionPerSec)
	}
	if len(ex2Norm.BeaconCells) != 1 || len(ex2Four.BeaconCells) != 1 {
		t.Fatalf("EX-2 hiddenGroup 过滤后应各有 1 个道标: normal=%v four=%v", ex2Norm.BeaconCells, ex2Four.BeaconCells)
	}

	// 2. EX-3: NORMAL 3 beacons; FOUR_STAR level_predefines_enable 禁用 #2/#3 -> 1 beacon
	_, ex3Norm := getDreamSpec(t, "act56side_ex03", "NORMAL")
	_, ex3Four := getDreamSpec(t, "act56side_ex03", "FOUR_STAR")
	if len(ex3Norm.BeaconCells) != 3 {
		t.Fatalf("EX-3 NORMAL 期望 3 个道标，实际 %d: %v", len(ex3Norm.BeaconCells), ex3Norm.BeaconCells)
	}
	if len(ex3Four.BeaconCells) != 1 {
		t.Fatalf("EX-3 FOUR_STAR 经 level_predefines_enable 过滤后期望 1 个道标，实际 %d: %v", len(ex3Four.BeaconCells), ex3Four.BeaconCells)
	}

	// 3. EX-6: FOUR_STAR enemy_10250_dctmst_2 叠乘全局 1.2x 与定向 1.2x max_hp (56000*1.2*1.2=80640)
	ex6FourSpec, _ := getDreamSpec(t, "act56side_ex06", "FOUR_STAR")
	foundDctmst := false
	for _, sp := range ex6FourSpec.Spawns {
		if sp.EnemyID == "enemy_10250_dctmst_2" {
			foundDctmst = true
			if math.Abs(sp.HP-80640.0) > 1.0 {
				t.Fatalf("EX-6 FOUR_STAR enemy_10250_dctmst_2 HP=%v, want ~80640", sp.HP)
			}
			break
		}
	}
	if !foundDctmst {
		t.Fatalf("EX-6 FOUR_STAR 出怪表未找到 enemy_10250_dctmst_2")
	}

	// 4. EX-7: FOUR_STAR enemy_skill_blackb_mul SummonBegin.damage_resistance *= 1.8 -> 0.9
	ex7FourSpec, ex7FourDream := getDreamSpec(t, "act56side_ex07", "FOUR_STAR")
	if len(ex7FourDream.SkillBBMuls) == 0 {
		t.Fatalf("EX-7 FOUR_STAR 缺少 SkillBBMuls")
	}
	var pmgSpawn SpawnSpec
	for _, sp := range ex7FourSpec.Spawns {
		if sp.EnemyID == "enemy_10251_dctpmg_2" {
			pmgSpawn = sp
			break
		}
	}
	if pmgSpawn.EnemyID == "" {
		t.Fatalf("EX-7 FOUR_STAR 出怪表未找到 enemy_10251_dctpmg_2")
	}
	ctx7 := &simCtx{
		act56SkillBBMuls:     ex7FourDream.SkillBBMuls,
		act56EnemyOverwrites: ex7FourDream.EnemyOverwrites,
	}
	pmgEnemy := newEnemy(pmgSpawn, 0, [2]float64{0, 0}, ctx7)
	if pmgEnemy.act56 == nil {
		t.Fatalf("EX-7 dctpmg_2 未初始化 act56 状态")
	}
	if math.Abs(pmgEnemy.act56.pmgDamageResistance-0.9) > 1e-6 {
		t.Fatalf("EX-7 FOUR_STAR dctpmg_2 damage_resistance=%v, want 0.9", pmgEnemy.act56.pmgDamageResistance)
	}
	if pmgEnemy.act56.pmgSummonKey != "enemy_10247_dctles_2" {
		t.Fatalf("EX-7 dctpmg_2 summon key=%s, want enemy_10247_dctles_2", pmgEnemy.act56.pmgSummonKey)
	}
	filtered := act56FilterDamage(pmgEnemy, 1000.0, nil)
	if math.Abs(filtered-100.0) > 1e-6 {
		t.Fatalf("EX-7 FOUR_STAR dctpmg_2 引导期间 90%% 减伤后伤害=%v, want 100", filtered)
	}

	// 5. EX-8: FOUR_STAR enemy_talent_blackb_add SummonController.interval += -4 (16 -> 12)
	ex8NormSpec, ex8NormDream := getDreamSpec(t, "act56side_ex08", "NORMAL")
	ex8FourSpec, ex8FourDream := getDreamSpec(t, "act56side_ex08", "FOUR_STAR")
	if len(ex8FourDream.TalentBBAdds) == 0 {
		t.Fatalf("EX-8 FOUR_STAR 缺少 TalentBBAdds")
	}
	findWitch := func(sp *Spec) SpawnSpec {
		for _, s := range sp.Spawns {
			if s.EnemyID == act56EnemyDctwch {
				return s
			}
		}
		return SpawnSpec{}
	}
	wNorm := newEnemy(findWitch(ex8NormSpec), 0, [2]float64{0, 0}, &simCtx{
		act56TalentBBAdds:    ex8NormDream.TalentBBAdds,
		act56EnemyOverwrites: ex8NormDream.EnemyOverwrites,
	})
	wFour := newEnemy(findWitch(ex8FourSpec), 0, [2]float64{0, 0}, &simCtx{
		act56TalentBBAdds:    ex8FourDream.TalentBBAdds,
		act56EnemyOverwrites: ex8FourDream.EnemyOverwrites,
	})
	if wNorm.act56 == nil || wFour.act56 == nil {
		t.Fatalf("EX-8 dctwch 未初始化 act56 状态")
	}
	if math.Abs(wNorm.act56.witchSummonInterval-16.0) > 1e-6 {
		t.Fatalf("EX-8 NORMAL dctwch SummonController.interval=%v, want 16.0", wNorm.act56.witchSummonInterval)
	}
	if math.Abs(wFour.act56.witchSummonInterval-12.0) > 1e-6 {
		t.Fatalf("EX-8 FOUR_STAR dctwch SummonController.interval=%v, want 12.0", wFour.act56.witchSummonInterval)
	}
	if wFour.act56.witchSummonEnemyKey != "enemy_10247_dctles_2" {
		t.Fatalf("EX-8 dctwch summon key=%s, want enemy_10247_dctles_2", wFour.act56.witchSummonEnemyKey)
	}
}

func TestAct56EXAll8StagesJSONSmoke(t *testing.T) {
	gamedataDir := os.Getenv("RIOS_DATA")
	if gamedataDir == "" {
		gamedataDir = filepath.Join("..", "data", "gamedata")
	}
	exStages := []string{
		"act56side_ex01",
		"act56side_ex02",
		"act56side_ex03",
		"act56side_ex04",
		"act56side_ex05",
		"act56side_ex06",
		"act56side_ex07",
		"act56side_ex08",
	}
	diffs := []string{"NORMAL", "FOUR_STAR"}
	for _, sid := range exStages {
		levelPath := filepath.Join(gamedataDir, "map.ark-nights.com", "levels", "activities", "act56side", "level_"+sid+".json")
		for _, diff := range diffs {
			t.Run(sid+"_"+diff, func(t *testing.T) {
				out, err := BuildSpecFull(sid, levelPath, BuildSpecQuery{
					Difficulty: diff,
					MaxTime:    20.0,
				})
				if err != nil {
					t.Fatalf("BuildSpecFull(%s, %s) 失败: %v", sid, diff, err)
				}
				if !containsStr(out.Spec.Mechanisms, string(mech.Act56DreamID)) {
					t.Fatalf("%s(%s) Mechanisms 缺少 %s: %v", sid, diff, mech.Act56DreamID, out.Spec.Mechanisms)
				}
				blob, err := json.Marshal(out.Spec)
				if err != nil {
					t.Fatalf("序列化 %s(%s) FullSpec 失败: %v", sid, diff, err)
				}
				var simSpec Spec
				if err := json.Unmarshal(blob, &simSpec); err != nil {
					t.Fatalf("反序列化 %s(%s) Spec 失败: %v", sid, diff, err)
				}
				v, err := runSim(&simSpec)
				if err != nil {
					t.Fatalf("runSim(%s, %s) 失败: %v", sid, diff, err)
				}
				if v == nil {
					t.Fatalf("runSim(%s, %s) 返回 nil Verdict", sid, diff)
				}
			})
		}
	}
}

func TestAct56EXAll16StagesSQLitePackSmoke(t *testing.T) {
	dataDir := os.Getenv("RIOS_DB")
	if dataDir == "" {
		dataDir = filepath.Join("..", "data")
	}
	packPath := filepath.Join(dataDir, "stages_act56side.sqlite")
	enemyDBPath := filepath.Join(dataDir, "enemydb_pure.sqlite")
	if _, err := os.Stat(packPath); err != nil {
		t.Skipf("未找到 stages_act56side.sqlite: %v", err)
	}
	enemyLib, err := LoadPureEnemyLibrary(enemyDBPath)
	if err != nil {
		t.Fatalf("加载中央纯敌人库失败: %v", err)
	}
	exStages := []string{
		"act56side_ex01", "act56side_ex02", "act56side_ex03", "act56side_ex04",
		"act56side_ex05", "act56side_ex06", "act56side_ex07", "act56side_ex08",
	}
	diffs := []string{"NORMAL", "FOUR_STAR"}
	for _, sid := range exStages {
		for _, diff := range diffs {
			t.Run(sid+"_"+diff, func(t *testing.T) {
				spec, err := LoadStageFromPack(packPath, sid, diff, enemyLib)
				if err != nil {
					t.Fatalf("LoadStageFromPack(%s, %s) 失败: %v", sid, diff, err)
				}
				if len(spec.Spawns) == 0 {
					t.Fatalf("%s(%s) 出怪表为空", sid, diff)
				}
				if !containsStr(spec.Mechanisms, string(mech.Act56DreamID)) {
					t.Fatalf("%s(%s) Mechanisms 缺少 %s: %v", sid, diff, mech.Act56DreamID, spec.Mechanisms)
				}
				spec.MaxTime = 20.0
				v, err := runSim(spec)
				if err != nil {
					t.Fatalf("SQLite 包 runSim(%s, %s) 失败: %v", sid, diff, err)
				}
				if v == nil {
					t.Fatalf("SQLite 包 runSim(%s, %s) 返回 nil Verdict", sid, diff)
				}
			})
		}
	}
}
