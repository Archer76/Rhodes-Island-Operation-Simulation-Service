package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestInesTalentsSkillsAndModule(t *testing.T) {
	// 1. 真实 gamedata 解析：伊内丝 E2 90 P6，模组 X Lv3，验证 T1/T2/S1/S2/S3 配置与 0 缺口
	st := &OperatorStats{
		CharID: inesCharID, Elite: 2, Level: 90, Potential: 6,
		Module: inesModuleXID, ModuleLevel: 3,
	}
	for _, slot := range []int{1, 2, 3} {
		src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
		if err != nil {
			t.Fatalf("buildPluginSourceSpec(S%d): %v", slot, err)
		}
		if gaps := pluginAuditGaps(src, "伊内丝", 0, true, inesClaimSpec); len(gaps) != 0 {
			t.Fatalf("ines S%d modX unexpected gaps: %+v", slot, gaps)
		}
	}

	// 2. 测试 T1(首次命中 5s 束缚 + 偷取 120 攻击) + T2(反隐 + -30% 移速) + S2(隐匿 + 每次攻击 +1 DP & 偷 +7 ASPD 上限 70)
	src2, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg2, err := parseInesConfig(src2)
	if err != nil {
		t.Fatalf("parseInesConfig(S2): %v", err)
	}
	if !cfg2.HasModuleX || cfg2.T1StealAtk != 120 || cfg2.T1BindDur != 5.0 || math.Abs(cfg2.T2MoveSpeed+0.3) > 1e-6 {
		t.Fatalf("unexpected ines S2 config: %+v", cfg2)
	}
	raw2, _ := json.Marshal(src2)
	inesOp := &operator{
		spec: OperatorSpec{
			Name: "伊内丝", CharID: inesCharID, ATK: 600, MaxHP: 2000, AttackInterval: 1.0,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{inesSourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2000,
	}
	if err := (inesHandler{}).OnDeploy(inesOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S2): %v", err)
	}
	e := &enemy{
		spec: SpawnSpec{Name: "隐匿兵", HP: 10000, ATK: 600, DEF: 0},
		hp:   10000, position: [2]float64{2, 1}, index: 1, deathTime: -1,
	}
	// T2 反隐与减速
	(inesHandler{}).Tick([]*operator{inesOp}, []*enemy{e}, 0.1, 0.1, &Spec{}, nil)
	if !e.antiStealth || math.Abs(e.logosMoveDown+0.3) > 1e-6 {
		t.Fatalf("expected T2 antiStealth=true & moveDown=-0.3, got antiStealth=%v moveDown=%.2f", e.antiStealth, e.logosMoveDown)
	}

	// 开启 S2：隐匿 + 命中偷攻/束缚/偷攻速/回费
	inesOp.skillActive = true
	(inesHandler{}).OnSkillActivate(inesOp, 0.2, false, nil)
	if !(inesHandler{}).HasCamouflage(inesOp) {
		t.Fatalf("expected Ines S2 camouflage active")
	}
	(inesHandler{}).OnHitEnemy(inesOp, e, 500, 0.5, []*enemy{e}, nil)
	if e.bindTimer < 4.9 {
		t.Fatalf("expected T1 5s bind on first hit, got %.2f", e.bindTimer)
	}
	if gotATK := (inesHandler{}).ModifyATK(inesOp, 600); math.Abs(gotATK-720) > 1e-6 {
		t.Fatalf("expected T1 +120 stolen ATK -> 720, got %.1f", gotATK)
	}
	if debuff := (inesHandler{}).EnemyAtkModifierFor(inesOp, e.index); math.Abs(debuff+0.2) > 1e-6 {
		t.Fatalf("expected enemy ATK debuff -0.2 (-120/600), got %.4f", debuff)
	}
	if dp := (inesHandler{}).GenerateCost([]*operator{inesOp}, 0.1, 0.6, &Spec{}); math.Abs(dp-1.0) > 1e-6 {
		t.Fatalf("expected S2 +1 DP on hit, got %.2f", dp)
	}
	// 连续命中 10 次偷满 +70 ASPD -> 间隔缩小至 100/170
	for i := 0; i < 12; i++ {
		(inesHandler{}).OnHitEnemy(inesOp, e, 500, 1.0+float64(i)*0.5, []*enemy{e}, nil)
	}
	gotIntvl := (inesHandler{}).ModifyInterval(inesOp, 1.0)
	if math.Abs(gotIntvl-100.0/170.0) > 1e-4 {
		t.Fatalf("expected S2 capped +70 ASPD interval %.4f, got %.4f", 100.0/170.0, gotIntvl)
	}

	// 3. 测试 S1(3s 80% ATK/s 法术 DoT + 2 DP) 与 S3(部署收回影哨 200% ATK 物理群伤 + 每命中 1 名 +1 DP)
	src1, _ := buildPluginSourceSpec(st, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	inesS1 := &operator{
		spec: OperatorSpec{
			Name: "伊内丝S1", CharID: inesCharID, ATK: 500, MaxHP: 2000,
			Range: [][2]int{{1, 1}, {2, 1}}, CustomSources: map[string]json.RawMessage{inesSourceKey: raw1},
		},
		cell: [2]float64{1, 1}, hp: 2000,
	}
	_ = (inesHandler{}).OnDeploy(inesS1, &Spec{}, 0, nil)
	(inesHandler{}).OnSkillActivate(inesS1, 0.1, false, nil)
	e1 := &enemy{spec: SpawnSpec{Name: "木桩1", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{2, 1}, index: 2, deathTime: -1}
	(inesHandler{}).OnHitEnemy(inesS1, e1, 500, 0.2, []*enemy{e1}, nil)
	if dp1 := (inesHandler{}).GenerateCost([]*operator{inesS1}, 0.1, 0.3, &Spec{}); math.Abs(dp1-2.0) > 1e-6 {
		t.Fatalf("expected S1 +2 DP, got %.2f", dp1)
	}
	v1 := &Verdict{}
	(inesHandler{}).Tick([]*operator{inesS1}, []*enemy{e1}, 3.0, 3.2, &Spec{}, v1)
	// 偷攻后 ATK = 500 + 120 = 620，80% = 496/s × 3s = 1488
	if math.Abs(v1.DamageDealt-3*620*0.8) > 1.0 {
		t.Fatalf("expected S1 3s Arts DoT %.1f, got %.1f", 3*620*0.8, v1.DamageDealt)
	}

	src3, _ := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	inesS3 := &operator{
		spec: OperatorSpec{
			Name: "伊内丝S3", CharID: inesCharID, ATK: 1000, MaxHP: 2000,
			Range: [][2]int{{1, 1}, {2, 1}, {3, 1}}, CustomSources: map[string]json.RawMessage{inesSourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (inesHandler{}).OnDeploy(inesS3, &Spec{}, 0, nil)
	e3a := &enemy{spec: SpawnSpec{Name: "敌A", HP: 10000}, hp: 10000, position: [2]float64{2, 1}, index: 3, deathTime: -1}
	e3b := &enemy{spec: SpawnSpec{Name: "敌B", HP: 10000}, hp: 10000, position: [2]float64{3, 1}, index: 4, deathTime: -1}
	v3 := &Verdict{}
	(inesHandler{}).Tick([]*operator{inesS3}, []*enemy{e3a, e3b}, 0.1, 0.1, &Spec{}, v3)
	if math.Abs(v3.DamageDealt-4000.0) > 1.0 {
		t.Fatalf("expected S3 shadow recall 2 * 2000 = 4000 phys dmg, got %.1f", v3.DamageDealt)
	}
	if dp3 := (inesHandler{}).GenerateCost([]*operator{inesS3}, 0.1, 0.2, &Spec{}); math.Abs(dp3-2.0) > 1e-6 {
		t.Fatalf("expected S3 recall +2 DP for 2 hits, got %.2f", dp3)
	}
}
