package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestKalts2S2TrueSplashSluggishHealAmmoAndT2Shield(t *testing.T) {
	// 1. 真实 gamedata 解析：凯尔希·思衡托 E2 62，S2 M3
	st := &OperatorStats{
		CharID: kalts2CharID, Elite: 2, Level: 62, Potential: 1,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg, err := parseKalts2Config(src)
	if err != nil {
		t.Fatalf("parseKalts2Config(S2): %v", err)
	}
	if cfg.S2Ammo != 10 || math.Abs(cfg.S2AtkScale-3.8) > 1e-6 || math.Abs(cfg.S2HealScale-2.0) > 1e-6 || math.Abs(cfg.S2Sluggish-5.0) > 1e-6 {
		t.Fatalf("unexpected kalts2 S2 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	baseATK := 600.0
	activeATK := baseATK * (1.0 + cfg.S2AtkPct) // 600 * 2.5 = 1500; True splash = 1500 * 3.8 = 5700

	kaltsSpec := OperatorSpec{
		Name:           "凯尔希·思衡托",
		CharID:         kalts2CharID,
		Profession:     "MEDIC",
		NationID:       "rhodes",
		Cell:           [2]int{1, 1},
		ATK:            baseATK,
		DEF:            400,
		MaxHP:          2500,
		BlockCnt:       2,
		AttackInterval: 2.85,
		Range:          [][2]int{{1, 1}, {2, 1}, {3, 1}},
		DamageType:     "HEAL",
		DeployCost:     20,
		RedeployTime:   70,
		CustomSources:  map[string]json.RawMessage{kalts2SourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false,
			SPCost: 35, InitSP: 35, Increment: 1, MaxCharge: 1,
			Duration: -1, Infinite: true, Ammo: 10,
		},
		Active: &Profile{
			ATK: activeATK, DEF: 400, RES: 0, Interval: 2.85,
			DamageType: "TRUE", MaxTarget: 1, AtkScale: 3.8, HitCount: 1,
			TargetRange: &TargetRangeSpec{Cells: [][2]int{{1, 1}, {2, 1}, {3, 1}, {4, 1}}},
		},
	}
	allySpec := OperatorSpec{
		Name:           "罗德岛先锋",
		CharID:         "test_rhodes_ally",
		Profession:     "PIONEER",
		NationID:       "rhodes",
		Cell:           [2]int{3, 1},
		ATK:            500,
		DEF:            300,
		MaxHP:          4000,
		BlockCnt:       2,
		AttackInterval: 1.0,
		Range:          [][2]int{{3, 1}},
		DamageType:     "PHYSICAL",
	}

	// 2. 端到端战斗验证：高双抗重甲敌人（DEF=9999, RES=99）必须吃满真实伤害并被击杀，且 10 发弹药打完自动收技
	spec := &Spec{
		Stage: "test_kalts2_s2", FPS: 30, MaxTime: 10.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{kaltsSpec, allySpec},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: kalts2CharID},
			{Time: 0.1, Index: 1, CharID: "test_rhodes_ally"},
		},
		SkillUses: []SkillUseSpec{{Time: 0.2, Cell: [2]int{1, 1}}},
		Spawns: []SpawnSpec{
			{
				Time: 0.1, Name: "高抗目标A", EnemyID: "enemy_armored_a",
				HP: 5000, ATK: 0, DEF: 9999, RES: 99, MoveSpeed: 0.01, Interval: 99,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 1}, {3, 1}}, Length: 1.0}},
			},
			{
				Time: 0.1, Name: "高抗溅射B", EnemyID: "enemy_armored_b",
				HP: 5000, ATK: 0, DEF: 9999, RES: 99, MoveSpeed: 0.01, Interval: 99,
				DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 0}, {3, 0}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	kills := 0
	for _, ev := range v.Events {
		if ev.Kind == "kill" {
			kills++
		}
	}
	if kills != 2 {
		t.Fatalf("expected Kal'tsit S2 True AOE to kill both 9999-DEF/99-RES enemies, got %d kills (dmg=%.1f)", kills, v.DamageDealt)
	}

	// 3. 单元验证：T2 入场 1 层护盾（不重复叠加）+ S2 停顿 5s + 群奶 + 弹药归零自动收技
	kOp := &operator{spec: kaltsSpec, cell: [2]float64{1, 1}, hp: 2500, deploySeq: 1}
	if err := (kalts2Handler{}).OnDeploy(kOp, spec, 0, v); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	aOp := &operator{spec: allySpec, cell: [2]float64{3, 1}, hp: 1000, deploySeq: 2}
	(kalts2Handler{}).Tick([]*operator{kOp, aOp}, nil, 0.1, 0.1, spec, v)
	(kalts2Handler{}).Tick([]*operator{kOp, aOp}, nil, 0.1, 0.2, spec, v)
	if aOp.shieldLayers != 1 {
		t.Fatalf("expected T2 to grant exactly 1 shield layer on entry, got %d", aOp.shieldLayers)
	}

	kOp.skillActive = true
	kOp.ammoLeft = 1
	e := &enemy{
		spec:      SpawnSpec{Name: "精英怪", HP: 20000, DEF: 5000, RES: 90},
		hp:        20000,
		position:  [2]float64{3, 1},
		deathTime: -1,
	}
	handled := (kalts2Handler{}).PerformAttack(kOp, []*operator{kOp, aOp}, []*enemy{e}, activeATK, 1.0, v)
	if !handled {
		t.Fatalf("expected S2 PerformAttack to handle attack")
	}
	if math.Abs(e.hp-(20000-5700)) > 1.0 {
		t.Fatalf("expected 5700 True damage, remaining hp=%.1f", e.hp)
	}
	if e.sluggishTimer < 4.99 {
		t.Fatalf("expected 5.0s sluggish applied, got %.2f", e.sluggishTimer)
	}
	if math.Abs(aOp.hp-(1000+3000)) > 1.0 {
		t.Fatalf("expected 3000 AOE heal (200%% of 1500), got ally hp=%.1f", aOp.hp)
	}
	if kOp.skillActive || kOp.ammoLeft != 0 {
		t.Fatalf("expected S2 to auto-deactivate when last ammo spent, active=%v ammo=%d", kOp.skillActive, kOp.ammoLeft)
	}
}

func TestKalts2S3DualTargetAndAnchorMove(t *testing.T) {
	st := &OperatorStats{
		CharID: kalts2CharID, Elite: 2, Level: 62, Potential: 1,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg, err := parseKalts2Config(src)
	if err != nil {
		t.Fatalf("parseKalts2Config(S3): %v", err)
	}
	if math.Abs(cfg.S3AtkPct-1.5) > 1e-6 || math.Abs(cfg.S3BaseAtkTimeAdd-(-1.55)) > 1e-6 {
		t.Fatalf("unexpected kalts2 S3 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)
	kOp := &operator{
		spec: OperatorSpec{
			Name:          "凯尔希·思衡托",
			CharID:        kalts2CharID,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{kalts2SourceKey: rawSrc},
		},
		cell: [2]float64{1, 1},
		hp:   2500,
	}
	if err := (kalts2Handler{}).OnDeploy(kOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	rt, _ := getOperatorState[Kalts2Runtime](kOp)
	anchor := [2]int{4, 2}
	rt.Config.S3AnchorCell = &anchor
	kOp.skillActive = true
	(kalts2Handler{}).OnSkillActivate(kOp, 1.0, false, nil)
	if mt, ok := (kalts2Handler{}).MaxTarget(kOp); !ok || mt != 2 {
		t.Fatalf("expected S3 MaxTarget=2, got %d (ok=%v)", mt, ok)
	}
	if kOp.cell != [2]float64{4, 2} || !rt.S3MovedToAnchor {
		t.Fatalf("expected S3 anchor move to (4,2), got cell=%v moved=%v", kOp.cell, rt.S3MovedToAnchor)
	}
	gotRange := kOp.targetRange()
	if len(gotRange) != 2 || gotRange[0] != [2]int{4, 2} || gotRange[1] != [2]int{5, 2} {
		t.Fatalf("expected S3 range shifted by (+3,+1), got %v", gotRange)
	}
}
