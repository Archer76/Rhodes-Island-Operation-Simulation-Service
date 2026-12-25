package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAigisModuleLv1To3AndGroundBonus(t *testing.T) {
	cases := []struct {
		modLv      int
		pot        int
		wantScale  float64
		wantResist float64
		wantGround float64
	}{
		{modLv: 1, pot: 1, wantScale: 1.10, wantResist: 0.10, wantGround: 1.10},
		{modLv: 2, pot: 1, wantScale: 1.13, wantResist: 0.13, wantGround: 1.10},
		{modLv: 3, pot: 1, wantScale: 1.15, wantResist: 0.15, wantGround: 1.10},
		{modLv: 3, pot: 5, wantScale: 1.17, wantResist: 0.17, wantGround: 1.10},
	}
	for _, tc := range cases {
		for _, slot := range []int{1, 2} {
			st := &OperatorStats{
				CharID: aigisCharID, Elite: 2, Level: 80, Potential: tc.pot,
				Module: aigisModuleID, ModuleLevel: tc.modLv,
			}
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("modLv=%d slot=%d buildPluginSourceSpec: %v", tc.modLv, slot, err)
			}
			if gaps := pluginAuditGaps(src, "埃癸斯", 0, true, aigisClaimSpec); len(gaps) != 0 {
				t.Fatalf("modLv=%d slot=%d expected 0 gaps, got %+v", tc.modLv, slot, gaps)
			}
			rawSrc, _ := json.Marshal(src)
			op := &operator{
				spec: OperatorSpec{
					Name: "埃癸斯", CharID: aigisCharID, ATK: 1000, MaxHP: 1800,
					Range:         [][2]int{{2, 2}},
					CustomSources: map[string]json.RawMessage{aigisSourceKey: rawSrc},
				},
				cell: [2]float64{2, 2}, hp: 1800,
			}
			if err := (aigisHandler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
				t.Fatalf("modLv=%d slot=%d OnDeploy: %v", tc.modLv, slot, err)
			}
			rt, ok := getOperatorState[aigisRuntime](op)
			if !ok {
				t.Fatalf("modLv=%d slot=%d missing aigisRuntime", tc.modLv, slot)
			}
			if math.Abs(rt.PhysDmgScale-tc.wantScale) > 1e-6 ||
				math.Abs(rt.PhysDmgResist-tc.wantResist) > 1e-6 ||
				math.Abs(rt.GroundAtkScale-tc.wantGround) > 1e-6 {
				t.Fatalf("modLv=%d pot=%d unexpected runtime: %+v", tc.modLv, tc.pot, rt)
			}
		}
	}

	// 验证模组 Lv3 开启 S1 时：对地面敌人攻击力提升至 110%（防御前乘法），对空中敌人仍为 100%
	st := &OperatorStats{
		CharID: aigisCharID, Elite: 2, Level: 80, Potential: 1,
		Module: aigisModuleID, ModuleLevel: 3,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 1}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	rawSrc, _ := json.Marshal(src)
	op := &operator{
		spec: OperatorSpec{
			Name: "埃癸斯", CharID: aigisCharID, ATK: 1000, MaxHP: 1800,
			Range:         [][2]int{{2, 2}},
			CustomSources: map[string]json.RawMessage{aigisSourceKey: rawSrc},
		},
		cell: [2]float64{2, 2}, hp: 1800, skillActive: true,
	}
	if err := (aigisHandler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	ground := &enemy{spec: SpawnSpec{Name: "地面兵", HP: 5000, DEF: 500, IsFlying: false}, hp: 5000, position: [2]float64{2, 2}, deathTime: -1}
	aerial := &enemy{spec: SpawnSpec{Name: "无人机", HP: 5000, DEF: 500, IsFlying: true}, hp: 5000, position: [2]float64{2, 2}, deathTime: -1}
	v := &Verdict{}
	if !(aigisHandler{}).PerformAttack(op, []*operator{op}, []*enemy{ground, aerial}, 1000, 1.0, v) {
		t.Fatalf("expected PerformAttack override during S1 with module")
	}
	// ground: (1000*1.10 - 500) * 1.15 = 600 * 1.15 = 690
	// aerial: (1000*1.00 - 500) * 1.15 = 500 * 1.15 = 575
	if math.Abs((5000-ground.hp)-690) > 1e-3 {
		t.Fatalf("expected ground damage 690, got %.3f", 5000-ground.hp)
	}
	if math.Abs((5000-aerial.hp)-575) > 1e-3 {
		t.Fatalf("expected aerial damage 575, got %.3f", 5000-aerial.hp)
	}
}
