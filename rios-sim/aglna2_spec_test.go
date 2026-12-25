package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestAglna2S3AmmoExtraFlyTargetT1ArtsAndT2Aura(t *testing.T) {
	st := &OperatorStats{CharID: aglna2CharID, Elite: 2, Level: 90, Potential: 1}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg, err := parseAglna2Config(src)
	if err != nil {
		t.Fatalf("parseAglna2Config(S3): %v", err)
	}
	if cfg.S3Ammo != 33 || math.Abs(cfg.S3AtkScale-3.8) > 1e-6 || math.Abs(cfg.T1AtkScaleHi-0.35) > 1e-6 || math.Abs(cfg.T2LiftAtkPct-0.13) > 1e-6 {
		t.Fatalf("unexpected aglna2 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	aglnaSpec := OperatorSpec{
		Name:           "予愿安洁莉娜",
		CharID:         aglna2CharID,
		Profession:     "SPECIAL",
		Cell:           [2]int{1, 1},
		ATK:            650,
		DEF:            300,
		MaxHP:          2000,
		BlockCnt:       2,
		AttackInterval: 1.0,
		Range:          [][2]int{{1, 1}, {2, 1}, {3, 1}},
		DamageType:     "PHYSICAL",
		DeployCost:     18,
		RedeployTime:   70,
		CustomSources:  map[string]json.RawMessage{aglna2SourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false,
			SPCost: 30, InitSP: 30, Increment: 1, MaxCharge: 1,
			Duration: -1, Infinite: true, Ammo: 33,
		},
		Active: &Profile{
			ATK: 650 * 1.3, DEF: 300, RES: 0, Interval: 1.0,
			DamageType: "PHYSICAL", MaxTarget: 4, AtkScale: 3.8, HitCount: 1,
			TargetRange: &TargetRangeSpec{Cells: [][2]int{{1, 1}, {2, 1}, {3, 1}, {4, 1}}},
		},
	}

	// 端到端：3 个地面敌人 + 1 个飞行敌人，S3 一次出手应同时命中 4 目标并附带 T1 额外法伤
	spec := &Spec{
		Stage: "test_aglna2_s3", FPS: 30, MaxTime: 4.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{aglnaSpec},
		Deploys:   []DeploySpec{{Time: 0, Index: 0, CharID: aglna2CharID}},
		SkillUses: []SkillUseSpec{{Time: 0.1, Cell: [2]int{1, 1}}},
		Spawns: []SpawnSpec{
			{Time: 0.05, Name: "步兵1", EnemyID: "e1", HP: 2500, DEF: 200, RES: 0, MoveSpeed: 0.01, Interval: 99, Weight: 1, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1}}},
			{Time: 0.05, Name: "步兵2", EnemyID: "e2", HP: 2500, DEF: 200, RES: 0, MoveSpeed: 0.01, Interval: 99, Weight: 1, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1}}},
			{Time: 0.05, Name: "步兵3", EnemyID: "e3", HP: 2500, DEF: 200, RES: 0, MoveSpeed: 0.01, Interval: 99, Weight: 1, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1}}},
			{Time: 0.05, Name: "无人机", EnemyID: "e4", HP: 2500, DEF: 200, RES: 0, MoveSpeed: 0.01, Interval: 99, Weight: 1, IsFlying: true, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 1}, {3, 1}}, Length: 1}}},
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
	if kills != 4 {
		t.Fatalf("expected Aglna2 S3 to kill all 4 targets (3 ground + 1 flying), got %d kills", kills)
	}

	// 单元测试：T2 起飞攻击光环 + S3 65% 对空庇护减伤
	op := &operator{spec: aglnaSpec, cell: [2]float64{1, 1}, hp: 2000, skillActive: true}
	if err := (aglna2Handler{}).OnDeploy(op, spec, 0, v); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	(aglna2Handler{}).OnSkillActivate(op, 0.1, false, v)
	if pct := (aglna2Handler{}).AllyATKPctFor(op, op); math.Abs(pct-0.13) > 1e-6 {
		t.Fatalf("expected T2 lifted ATK aura 0.13, got %.4f", pct)
	}
	if reduced := (aglna2Handler{}).ModifyIncomingDamage(op, 1000); math.Abs(reduced-350) > 1e-3 {
		t.Fatalf("expected S3 65%% air damage resistance -> 350, got %.2f", reduced)
	}
}
