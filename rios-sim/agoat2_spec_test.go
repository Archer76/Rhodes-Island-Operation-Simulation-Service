package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAgoat2TalentsSkillsAndModules(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组、模组 X、模组 Y 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", agoat2ModuleXID, agoat2ModuleYID} {
		st := &OperatorStats{
			CharID: agoat2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "纯烬艾雅法拉", 0, true, agoat2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("agoat2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + S3：Trait 60% 元素回复 + T1 氤氲 HoT(3层) + T2 5倍(MaxHP +50%, EP抗性 +70%) + S3 全场 5连发 60%
	stX := &OperatorStats{
		CharID: agoat2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: agoat2ModuleXID, ModuleLevel: 3,
	}
	src3, err := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg3, err := parseAgoat2Config(src3)
	if err != nil {
		t.Fatalf("parseAgoat2Config(S3): %v", err)
	}
	if math.Abs(cfg3.TraitEPHealRatio-0.6) > 1e-6 || math.Abs(cfg3.T2MaxHPPct-0.10) > 1e-6 || math.Abs(cfg3.T2EPDmgRes-0.14) > 1e-6 {
		t.Fatalf("unexpected agoat2 modX config: %+v", cfg3)
	}
	raw3, _ := json.Marshal(src3)
	op := &operator{
		spec: OperatorSpec{
			Name: "纯烬艾雅法拉", CharID: agoat2CharID, ATK: 500, MaxHP: 1600,
			Range: [][2]int{{1, 1}, {2, 1}}, CustomSources: map[string]json.RawMessage{agoat2SourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 1600,
	}
	allyFar := &operator{
		spec: OperatorSpec{Name: "远端友方", MaxHP: 2000},
		cell: [2]float64{8, 8}, hp: 1000,
	}
	allyFar.ensureElement().ep[elemFire] = 500

	if err := (agoat2Handler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	// 开启 S3：全场范围 + T2 5x (+50% MaxHP -> 3000, +70 EP 抗性)
	op.skillActive = true
	(agoat2Handler{}).Tick([]*operator{op, allyFar}, nil, 0.1, 0.1, &Spec{}, nil)
	if math.Abs(allyFar.maxHP()-3000.0) > 1e-3 {
		t.Fatalf("expected S3 5x T2 maxHP 3000, got %.2f", allyFar.maxHP())
	}
	if math.Abs(allyFar.element.resist-70.0) > 1e-3 {
		t.Fatalf("expected S3 5x T2 EP resist 70, got %.2f", allyFar.element.resist)
	}
	// S3 5连发治疗远端友方：每发 500*0.6 = 300 HP, 180 EP，并叠满 3 层 T1 HoT
	hpBefore := allyFar.hp
	epBefore := allyFar.element.ep[elemFire]
	(agoat2Handler{}).PerformAttack(op, []*operator{op, allyFar}, nil, 500, 0.2, nil)
	if allyFar.hp <= hpBefore+999 {
		t.Fatalf("expected S3 global 5-hit heal on far ally, before=%.1f after=%.1f", hpBefore, allyFar.hp)
	}
	if allyFar.element.ep[elemFire] <= epBefore+400 {
		t.Fatalf("expected S3 global EP recovery, before=%.1f after=%.1f", epBefore, allyFar.element.ep[elemFire])
	}

	// 3. 验证 S2：瞬发范围治疗 + 20s 900% ATK 元素护盾吸收元素损伤
	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	raw2, _ := json.Marshal(src2)
	op2 := &operator{
		spec: OperatorSpec{
			Name: "纯烬艾雅法拉S2", CharID: agoat2CharID, ATK: 500, MaxHP: 1600,
			Range: [][2]int{{1, 1}, {2, 1}}, CustomSources: map[string]json.RawMessage{agoat2SourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 1600,
	}
	allyNear := &operator{
		spec: OperatorSpec{Name: "近端友方", MaxHP: 2000},
		cell: [2]float64{2, 1}, hp: 1500,
	}
	allyNear.ensureElement().ep[elemFire] = 800
	_ = (agoat2Handler{}).OnDeploy(op2, &Spec{}, 0, nil)
	(agoat2Handler{}).OnSkillActivate(op2, 0.1, false, nil)
	(agoat2Handler{}).Tick([]*operator{op2, allyNear}, nil, 0.1, 0.2, &Spec{}, nil)
	// 瞬发回血 + 护盾建立 (4500 EP)
	if allyNear.element.ep[elemFire] < 1000-1e-6 {
		t.Fatalf("expected S2 instant EP heal to full 1000, got %.1f", allyNear.element.ep[elemFire])
	}
	// 模拟友方受到 300 元素损伤，护盾应立刻吸收恢复
	allyNear.element.ep[elemFire] -= 300
	(agoat2Handler{}).Tick([]*operator{op2, allyNear}, nil, 0.1, 0.3, &Spec{}, nil)
	if allyNear.element.ep[elemFire] < 999.0 {
		t.Fatalf("expected S2 EP shield to absorb 300 EP damage, got %.1f", allyNear.element.ep[elemFire])
	}
}
