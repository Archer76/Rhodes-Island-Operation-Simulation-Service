package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMyrtleS1DPAndZeroBlockAndModuleXAndTalent(t *testing.T) {
	// 1. 真实 gamedata 解析：桃金娘 E2 40，S1 M3，模组 BEA-X Lv3
	st := &OperatorStats{
		CharID: myrtleCharID, Elite: 2, Level: 40, Potential: 6,
		Module: myrtleModuleXID, ModuleLevel: 3,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 1}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	cfg, err := parseMyrtleConfig(src)
	if err != nil {
		t.Fatalf("parseMyrtleConfig: %v", err)
	}
	if !cfg.HasModuleX || cfg.TotalCost != 14 || cfg.T1HPRecoveryPerSec < 30 {
		t.Fatalf("unexpected myrtle config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	myrtleSpec := OperatorSpec{
		Name:           "桃金娘",
		CharID:         myrtleCharID,
		Profession:     "PIONEER",
		Cell:           [2]int{1, 1},
		ATK:            520,
		DEF:            335,
		MaxHP:          1715,
		BlockCnt:       1,
		AttackInterval: 1.3,
		Range:          [][2]int{{1, 1}, {2, 1}}, // 面朝右，身前格为 (2,1)
		DamageType:     "PHYSICAL",
		DeployCost:     8,
		RedeployTime:   70,
		CustomSources:  map[string]json.RawMessage{myrtleSourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false,
			SPCost: 22, InitSP: 22, Increment: 1, MaxCharge: 1, Duration: 8.0,
		},
		Active: &Profile{
			ATK: 520, DEF: 335, RES: 0, Interval: 1.3,
			DamageType: "PHYSICAL", MaxTarget: 1, AtkScale: 1.0, HitCount: 1,
		},
	}
	guardSpec := OperatorSpec{
		Name:           "身前干员",
		CharID:         "test_front_guard",
		Profession:     "WARRIOR",
		Cell:           [2]int{2, 1},
		ATK:            500,
		DEF:            400,
		MaxHP:          2500,
		BlockCnt:       1,
		AttackInterval: 1.2,
		Range:          [][2]int{{2, 1}},
		DamageType:     "PHYSICAL",
		DeployCost:     0,
		RedeployTime:   70,
	}
	lateOpSpec := OperatorSpec{
		Name:           "费用验收干员",
		CharID:         "test_late_op",
		Profession:     "PIONEER",
		Cell:           [2]int{0, 1},
		ATK:            400,
		DEF:            200,
		MaxHP:          1500,
		BlockCnt:       1,
		AttackInterval: 1.0,
		Range:          [][2]int{{0, 1}},
		DamageType:     "PHYSICAL",
		DeployCost:     14,
		RedeployTime:   70,
	}

	// 关闭自然回费（CostTime=1e9），初始费用 0；桃金娘 t=0.2 开 S1，8s 产出 14 DP 后 lateOp 必须成功部署。
	spec := &Spec{
		Stage: "test_myrtle_s1", FPS: 30, MaxTime: 12.0, Life: 5,
		CostInit: 0, CostMax: 99, CostTime: 1e9, SpeedScale: 1,
		Operators: []OperatorSpec{myrtleSpec, guardSpec, lateOpSpec},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: myrtleCharID, Cost: 0},
			{Time: 0, Index: 1, CharID: "test_front_guard", Cost: 0},
			{Time: 0.5, Index: 2, CharID: "test_late_op", Cost: 14, WaitForCost: true},
		},
		SkillUses: []SkillUseSpec{{Time: 0.2, Cell: [2]int{1, 1}}},
		Spawns: []SpawnSpec{{
			Time: 0, Name: "木桩", EnemyID: "enemy_dummy",
			HP: 99999, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.05, Interval: 99,
			DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{9, 1}, {8, 1}}, Length: 1.0}},
		}},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	foundLateDeploy := false
	for _, ev := range v.Events {
		if ev.Kind == "deploy" && ev.Who == "费用验收干员" {
			foundLateDeploy = true
			if ev.T < 7.0 || ev.T > 9.0 {
				t.Fatalf("expected late op deploy around t=8.2s after Myrtle S1 14 DP, got t=%.2f", ev.T)
			}
		}
	}
	if !foundLateDeploy {
		t.Fatalf("expected 14-cost operator to deploy using Myrtle S1 DP, but it never deployed")
	}

	// 单元行为验证：开技时自身 0 阻挡、身前干员 +1 阻挡、停止攻击、先锋回血
	mOp := &operator{spec: myrtleSpec, cell: [2]float64{1, 1}, hp: 1000, skillActive: true}
	if err := (myrtleHandler{}).OnDeploy(mOp, spec, 0, v); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	gOp := &operator{spec: guardSpec, cell: [2]float64{2, 1}, hp: 2000}
	if got := (myrtleHandler{}).ModifyBlockCount(mOp, 1); got != 0 {
		t.Fatalf("expected Myrtle block=0 during skill, got %d", got)
	}
	if delta := (myrtleHandler{}).AllyBlockDeltaFor(mOp, gOp); delta != 1 {
		t.Fatalf("expected BEA-X +1 block for front ally, got %d", delta)
	}
	if handled := (myrtleHandler{}).PerformAttack(mOp, []*operator{mOp, gOp}, nil, 520, 1.0, v); !handled {
		t.Fatalf("expected Myrtle to stop attacking during skill")
	}
	beforeHP := mOp.hp
	(myrtleHandler{}).Tick([]*operator{mOp, gOp}, nil, 1.0, 1.0, spec, v)
	if mOp.hp <= beforeHP+32.9 {
		t.Fatalf("expected Myrtle T1 to heal PIONEER by 33/s, before=%.1f after=%.1f", beforeHP, mOp.hp)
	}
	if gOp.hp != 2000 {
		t.Fatalf("expected Myrtle T1 not to heal WARRIOR, got hp=%.1f", gOp.hp)
	}
}
