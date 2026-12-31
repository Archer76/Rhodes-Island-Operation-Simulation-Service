package main

import (
	"context"
	"encoding/json"
	"rios-sim/core"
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
	cfgAscl, _ := json.Marshal(act2MainMechConfig{Enabled: true, AsclShieldHP: 50})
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
		t.Fatalf("expected mpascl to take 11%% maxHP per hit and die in 10 hits after one shield-breaking hit, won=%v kills=%d dmg=%.1f", vA.Won, vA.Kills, vA.DamageDealt)
	}
}

func TestAct2MainStartFlyRayLineGeometry(t *testing.T) {
	// Distance from point on segment vs off segment
	if d := act2MainPointToSegmentDist(3, 1, 1, 1, 5, 1); d > 1e-6 {
		t.Fatalf("expected on-segment point dist 0, got %v", d)
	}
	if d := act2MainPointToSegmentDist(3, 3, 1, 1, 5, 1); d < 1.9 {
		t.Fatalf("expected off-segment point dist 2, got %v", d)
	}
	// Verify StartFlyRay does not trigger global damage when no weak nodes exist.
	cfgRaw, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 420.0})
	spec := &Spec{
		Stage: "main_15-test-ray", FPS: 30, MaxTime: 11.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Mechanisms: []string{act2MainID},
		MechConfig: map[string]json.RawMessage{act2MainID: cfgRaw},
		Operators: []OperatorSpec{{
			CharID: "char_safe", Name: "线外干员", Cell: [2]int{8, 5},
			Range: [][2]int{{8, 5}}, MaxHP: 1000, ATK: 10, DEF: 0, RES: 0,
			BlockCnt: 1, AttackInterval: 2.0, DamageType: "PHYSICAL",
		}},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "char_safe"}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "拟态机械", EnemyID: "enemy_1565_mpprme",
			HP: 50000, ATK: 1000, DEF: 0, RES: 0, MoveSpeed: 0.0, Interval: 3.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{1, 1}, {1, 1}}, Length: 0.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext(ray): %v", err)
	}
	if v.OperatorDeaths != 0 {
		t.Fatalf("expected off-ray operator to take no StartFlyRay damage when no weak nodes exist, deaths=%d", v.OperatorDeaths)
	}
}

func TestSameCellRedeployRuntime(t *testing.T) {
	// 1. Two operators simultaneously on the same cell: second deploy must be rejected.
	specOverlap := &Spec{
		Stage: "main_15-test-overlap", FPS: 30, MaxTime: 5.0, Life: 3,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{
			{CharID: "char_a", Name: "甲", Cell: [2]int{3, 5}, Range: [][2]int{{3, 5}}, MaxHP: 2000, ATK: 100, BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL"},
			{CharID: "char_b", Name: "乙", Cell: [2]int{3, 5}, Range: [][2]int{{3, 5}}, MaxHP: 2000, ATK: 100, BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL"},
		},
		Deploys: []DeploySpec{
			{Time: 0.5, Index: 0, CharID: "char_a", Cost: 10},
			{Time: 2.0, Index: 1, CharID: "char_b", Cost: 10},
		},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "木桩", EnemyID: "enemy_dummy",
			HP: 99999, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0, Interval: 5.0,
			DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{9, 5}, {9, 5}}, Length: 0}},
		}},
	}
	vOverlap, err := runSimContext(context.Background(), specOverlap)
	if err != nil {
		t.Fatalf("runSimContext(overlap): %v", err)
	}
	if len(vOverlap.DeployRejected) == 0 {
		t.Fatalf("expected second operator on occupied cell to be rejected")
	}

	// 2. First operator retreats at t=1.5s, second operator deploys onto same cell at t=2.0s: succeeds.
	specRelay := *specOverlap
	specRelay.Retreats = []RetreatSpec{{Time: 1.5, Operator: "甲"}}
	vRelay, err := runSimContext(context.Background(), &specRelay)
	if err != nil {
		t.Fatalf("runSimContext(relay): %v", err)
	}
	if len(vRelay.DeployRejected) != 0 {
		t.Fatalf("expected same-cell relay after retreat to succeed, got rejected=%v", vRelay.DeployRejected)
	}
	deploys := 0
	for _, ev := range vRelay.Events {
		if ev.Kind == "deploy" {
			deploys++
		}
	}
	if deploys != 2 {
		t.Fatalf("expected 2 successful deploys on reused cell, got %d", deploys)
	}
}

func TestAct2MainDeviceSkillPlanAndDebuff(t *testing.T) {
	// Verify PlayPlan.DeviceSkills -> BuildSkillUses -> OnDeviceSkillUse (-50% DEF/-50% RES in 3x3).
	plan := PlayPlan{
		Stage: "main_15-test-dev",
		Deploys: []DeployOrder{{
			Operator: "测试干员", Position: [2]int{5, 5}, Direction: "Right", Skill: 0,
		}},
		DeviceSkills: []core.DeviceSkillOrder{{Cell: [2]int{6, 7}, Time: 0.5}},
	}
	if err := plan.Validate(); err != nil {
		t.Fatalf("plan.Validate() failed: %v", err)
	}
	uses := BuildSkillUses(plan)
	if len(uses) != 1 || uses[0].Cell != [2]int{6, 7} || uses[0].Time != 0.5 {
		t.Fatalf("unexpected BuildSkillUses output: %+v", uses)
	}

	cfgRaw, _ := json.Marshal(act2MainMechConfig{
		Enabled:     true,
		PrtsTimeout: 420.0,
		WeakNodes:   [][2]int{{6, 7}},
	})
	makeSpec := func(withDevice bool) *Spec {
		s := &Spec{
			Stage: "main_15-test-dev", FPS: 30, MaxTime: 6.0, Life: 3,
			CostInit: 50, CostMax: 99, CostTime: 1, SpeedScale: 1,
			Mechanisms: []string{act2MainID},
			MechConfig: map[string]json.RawMessage{act2MainID: cfgRaw},
			Operators: []OperatorSpec{{
				CharID: "char_dps", Name: "测试干员", Cell: [2]int{5, 7},
				Range: [][2]int{{5, 7}, {6, 7}}, MaxHP: 5000, ATK: 1000, DEF: 0, RES: 0,
				BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
			}},
			Deploys: []DeploySpec{{Time: 0.1, Index: 0, CharID: "char_dps", Cost: 10}},
			Spawns: []SpawnSpec{{
				Time: 0.2, Name: "高甲木桩", EnemyID: "enemy_test_dummy",
				HP: 50000, ATK: 0, DEF: 1000, RES: 50, MoveSpeed: 0.0, Interval: 3.0,
				DamageType: "PHYSICAL", Weight: 5, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 7}, {6, 7}}, Length: 0.0}},
			}},
		}
		if withDevice {
			s.SkillUses = uses
		}
		return s
	}
	vNoDev, err := runSimContext(context.Background(), makeSpec(false))
	if err != nil {
		t.Fatalf("runSimContext(noDev): %v", err)
	}
	vWithDev, err := runSimContext(context.Background(), makeSpec(true))
	if err != nil {
		t.Fatalf("runSimContext(withDev): %v", err)
	}
	if len(vWithDev.deviceCells) != 1 || vWithDev.deviceCells[0] != [2]int{6, 7} {
		t.Fatalf("expected verdict.deviceCells=[[6 7]], got %v", vWithDev.deviceCells)
	}
	if vWithDev.DamageDealt <= vNoDev.DamageDealt*3.0 {
		t.Fatalf("expected weak node -50%% DEF debuff to sharply increase damage, noDev=%.1f withDev=%.1f", vNoDev.DamageDealt, vWithDev.DamageDealt)
	}
}
