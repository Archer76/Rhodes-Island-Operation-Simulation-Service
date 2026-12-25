package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestWhitw2TalentsSkillsAndModule(t *testing.T) {
	// 1. 真实 gamedata 解析：荒芜拉普兰德 E2 90 P6，无模组与模组 X Lv3，验证 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", whitw2ModuleXID} {
		st := &OperatorStats{
			CharID: whitw2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "荒芜拉普兰德", 0, true, whitw2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("whitw2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证 T1 头狼三阶段（P6 16s: 16s 上限×1.1, 32s 沉默 2s, 48s 浮游+1）+ T2 叙拉古 +6 SP & modX 首次开技后 +10 ASPD + S3 全球追击（恐惧 3s + 非叠加 -50% 减速 + 120% ATK/s 法术 DoT）
	stX := &OperatorStats{
		CharID: whitw2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: whitw2ModuleXID, ModuleLevel: 3,
	}
	src3, err := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg3, err := parseWhitw2Config(src3)
	if err != nil {
		t.Fatalf("parseWhitw2Config(S3): %v", err)
	}
	if !cfg3.HasModuleX || math.Abs(cfg3.InitAtkScale-0.35) > 1e-6 || cfg3.MaxStackCnt != 5 ||
		math.Abs(cfg3.T1Interval-16.0) > 1e-6 || math.Abs(cfg3.T2SiracusaSP-6.0) > 1e-6 || math.Abs(cfg3.T2ModXASPD-10.0) > 1e-6 {
		t.Fatalf("unexpected whitw2 modX S3 config: %+v", cfg3)
	}

	raw3, _ := json.Marshal(src3)
	op := &operator{
		spec: OperatorSpec{
			Name: "荒芜拉普兰德", CharID: whitw2CharID, ATK: 1000, MaxHP: 1600, AttackInterval: 1.3,
			NationID:      "siracusa",
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			Skill:         &SkillSpec{SPCost: 54, InitSP: 38, Duration: 40, MaxCharge: 1},
			CustomSources: map[string]json.RawMessage{whitw2SourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 1600, sp: 38,
	}
	allySiracusa := &operator{
		spec: OperatorSpec{
			Name: "叙拉古队友", CharID: "char_siracusa_dummy", NationID: "siracusa",
			Skill: &SkillSpec{SPCost: 30, InitSP: 10, MaxCharge: 1},
		},
		hp: 1000, sp: 10,
	}
	if err := (whitw2Handler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}

	eFar := &enemy{spec: SpawnSpec{Name: "远处怪", HP: 50000, RES: 0}, hp: 50000, position: [2]float64{8, 5}, index: 1, deathTime: -1, rebornAt: -1}
	eNear := &enemy{spec: SpawnSpec{Name: "近处怪", HP: 50000, RES: 0}, hp: 50000, position: [2]float64{2, 1}, index: 2, deathTime: -1, rebornAt: -1}

	// 推进 0.1s：验证 T2 叙拉古 +6 SP
	(whitw2Handler{}).Tick([]*operator{op, allySiracusa}, []*enemy{eFar, eNear}, 0.1, 0.1, &Spec{}, &Verdict{})
	if math.Abs(allySiracusa.sp-16.0) > 1e-6 || math.Abs(op.sp-44.0) > 1e-6 {
		t.Fatalf("expected T2 Siracusa +6 SP (ally=16, self=44), got ally=%.1f self=%.1f", allySiracusa.sp, op.sp)
	}

	// 推进到 48s 解锁 T1 三阶段
	rt, _ := getOperatorState[Whitw2Runtime](op)
	rt.OnFieldTime = 48.0
	if rt.t1Stage() != 3 {
		t.Fatalf("expected T1 stage 3 at 48s, got %d", rt.t1Stage())
	}
	if math.Abs(rt.effectiveMaxScale()-1.21) > 1e-6 {
		t.Fatalf("expected T1 stage 1 max scale 1.1*1.1=1.21, got %.4f", rt.effectiveMaxScale())
	}
	// T1 阶段 2 命中沉默 2s
	(whitw2Handler{}).OnHitEnemy(op, eNear, 500, 48.1, []*enemy{eNear}, nil)
	if eNear.silenceTimer < 1.99 {
		t.Fatalf("expected T1 stage 2 2s silence, got %.2f", eNear.silenceTimer)
	}

	// 开启 S3：触发 modX +10 ASPD，浮游数 = 1(基础) + 1(T1-3) + 2(S3) = 4
	op.skillActive = true
	(whitw2Handler{}).OnSkillActivate(op, 48.2, false, nil)
	if gotIntvl := (whitw2Handler{}).ModifyInterval(op, 1.3); math.Abs(gotIntvl-1.3*100.0/110.0) > 1e-4 {
		t.Fatalf("expected modX +10 ASPD interval %.4f, got %.4f", 1.3*100.0/110.0, gotIntvl)
	}
	if cnt := rt.droneCount(op); cnt != 4 {
		t.Fatalf("expected 4 drones (base 1 + T1 1 + S3 2), got %d", cnt)
	}
	v3 := &Verdict{}
	(whitw2Handler{}).Tick([]*operator{op}, []*enemy{eFar, eNear}, 1.0, 49.2, &Spec{}, v3)
	if eFar.fearTimer < 2.9 {
		t.Fatalf("expected S3 global drone 3s Fear on eFar, got %.2f", eFar.fearTimer)
	}
	if math.Abs(eFar.logosMoveDown+0.5) > 1e-6 {
		t.Fatalf("expected S3 non-stacking -50%% move speed on eFar, got %.2f", eFar.logosMoveDown)
	}
	if v3.DamageDealt < 1200.0 {
		t.Fatalf("expected S3 120%% ATK/s Arts DoT (>=1200) on chased enemies, got %.1f", v3.DamageDealt)
	}

	// 3. 验证 S1 被动浮游 +1 & 切换后锁定全场静止敌人，以及 S2 范围与额外 +3 浮游
	src1, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	op1 := &operator{
		spec: OperatorSpec{
			Name: "荒芜拉普兰德S1", CharID: whitw2CharID, ATK: 800, MaxHP: 1600, AttackInterval: 1.3,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{whitw2SourceKey: raw1},
		},
		cell: [2]float64{1, 1}, hp: 1600, skillActive: true,
	}
	_ = (whitw2Handler{}).OnDeploy(op1, &Spec{}, 0, nil)
	rt1, _ := getOperatorState[Whitw2Runtime](op1)
	if rt1.droneCount(op1) != 2 {
		t.Fatalf("expected S1 passive +1 drone -> 2, got %d", rt1.droneCount(op1))
	}
	eStill := &enemy{spec: SpawnSpec{Name: "罚站怪", HP: 10000, RES: 0, MoveSpeed: 0}, hp: 10000, position: [2]float64{9, 9}, index: 3, deathTime: -1, rebornAt: -1}
	v1 := &Verdict{}
	(whitw2Handler{}).Tick([]*operator{op1}, []*enemy{eStill}, 1.3, 1.3, &Spec{}, v1)
	if v1.DamageDealt <= 0 {
		t.Fatalf("expected S1 toggle drones to attack global stationary enemy")
	}

	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2, Position: [2]int{1, 1}, Direction: "Right"}, 10)
	raw2, _ := json.Marshal(src2)
	op2 := &operator{
		spec: OperatorSpec{
			Name: "荒芜拉普兰德S2", CharID: whitw2CharID, ATK: 800, MaxHP: 1600, AttackInterval: 1.3,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{whitw2SourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 1600, skillActive: true,
	}
	_ = (whitw2Handler{}).OnDeploy(op2, &Spec{}, 0, nil)
	if rng, ok := (whitw2Handler{}).TargetRange(op2); !ok || len(rng) == 0 {
		t.Fatalf("expected S2 TargetRange override from rangeId 3-18")
	}
	rt2, _ := getOperatorState[Whitw2Runtime](op2)
	if rt2.droneCount(op2) != 4 {
		t.Fatalf("expected S2 +3 drones -> 4, got %d", rt2.droneCount(op2))
	}
}
