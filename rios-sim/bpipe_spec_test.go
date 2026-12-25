package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestBpipeTalentsSkillsAndModules(t *testing.T) {
	// 1. 真实 gamedata 解析：无模组、模组 X、模组 Y 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", bpipeModuleXID, bpipeModuleYID} {
		st := &OperatorStats{
			CharID: bpipeCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "风笛", 0, true, bpipeClaimSpec); len(gaps) != 0 {
				t.Fatalf("bpipe mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X：击杀 +2 DP、撤退 100% 返还部署费用、自身部署 +4 SP、T2 先锋全队 +8 SP、S3 3 连击
	stX := &OperatorStats{
		CharID: bpipeCharID, Elite: 2, Level: 90, Potential: 6,
		Module: bpipeModuleXID, ModuleLevel: 3,
	}
	src3, err := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg3, err := parseBpipeConfig(src3)
	if err != nil {
		t.Fatalf("parseBpipeConfig(S3): %v", err)
	}
	if !cfg3.HasModuleX || cfg3.KillCost != 2.0 || !cfg3.ModXFullRefund || cfg3.T2VanguardSP != 8.0 || cfg3.T2ModXSelfSP != 4.0 {
		t.Fatalf("unexpected bpipe modX S3 config: %+v", cfg3)
	}
	raw3, _ := json.Marshal(src3)
	bp := &operator{
		spec: OperatorSpec{
			Name: "风笛", CharID: bpipeCharID, Profession: "PIONEER", ATK: 1000, MaxHP: 2400,
			Range:         [][2]int{{1, 1}, {2, 1}},
			Skill:         &SkillSpec{SPCost: 40, InitSP: 25, Duration: 20, MaxCharge: 1},
			CustomSources: map[string]json.RawMessage{bpipeSourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2400, sp: 25,
	}
	allyVG := &operator{
		spec: OperatorSpec{
			Name: "桃金娘", CharID: "char_151_myrtle", Profession: "PIONEER",
			Skill: &SkillSpec{SPCost: 22, InitSP: 10, MaxCharge: 1},
		},
		hp: 1500, sp: 10,
	}
	if err := (bpipeHandler{}).OnDeploy(bp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	if bp.spec.KillCostOnKill != 2 || !bp.spec.RetreatRefund {
		t.Fatalf("expected modX KillCostOnKill=2 & RetreatRefund=true, got %d %v", bp.spec.KillCostOnKill, bp.spec.RetreatRefund)
	}
	// 部署时自身先 +4 SP -> 29，再在 Tick 中吃 T2 先锋 +8 SP -> 37；桃金娘 10 + 8 = 18
	if math.Abs(bp.sp-29.0) > 1e-6 {
		t.Fatalf("expected modX self deploy +4 SP -> 29, got %.1f", bp.sp)
	}
	(bpipeHandler{}).Tick([]*operator{bp, allyVG}, nil, 0.1, 0.1, &Spec{}, nil)
	if math.Abs(bp.sp-37.0) > 1e-6 || math.Abs(allyVG.sp-18.0) > 1e-6 {
		t.Fatalf("expected T2 Vanguard +8 SP (self=37, ally=18), got self=%.1f ally=%.1f", bp.sp, allyVG.sp)
	}
	bp.skillActive = true
	if hc, ok := (bpipeHandler{}).HitCount(bp); !ok || hc != 3 {
		t.Fatalf("expected S3 3-hit attacks, got %d (ok=%v)", hc, ok)
	}

	// 3. 验证模组 Y + S2：对 <40% HP 敌人 115% 伤害、T1 36% 概率 140% 倍率 + 额外 1 目标、S2 200% 2 连击
	stY := &OperatorStats{
		CharID: bpipeCharID, Elite: 2, Level: 90, Potential: 6,
		Module: bpipeModuleYID, ModuleLevel: 3,
	}
	src2, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 2}, 10)
	cfg2, _ := parseBpipeConfig(src2)
	if !cfg2.HasModuleY || math.Abs(cfg2.T1Prob-0.36) > 1e-6 || math.Abs(cfg2.T1AtkScale-1.40) > 1e-6 || math.Abs(cfg2.ModYLowHPScale-1.15) > 1e-6 {
		t.Fatalf("unexpected bpipe modY S2 config: %+v", cfg2)
	}
	raw2, _ := json.Marshal(src2)
	bp2 := &operator{
		spec: OperatorSpec{
			Name: "风笛S2", CharID: bpipeCharID, Profession: "PIONEER", ATK: 1000, MaxHP: 2400,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{bpipeSourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2400,
	}
	_ = (bpipeHandler{}).OnDeploy(bp2, &Spec{}, 0, nil)
	(bpipeHandler{}).OnSkillActivate(bp2, 1.0, false, nil)
	if sc, ok := (bpipeHandler{}).AtkScale(bp2); !ok || math.Abs(sc-2.0) > 1e-6 {
		t.Fatalf("expected S2 2.0 AtkScale, got %.2f (ok=%v)", sc, ok)
	}
	if hc, ok := (bpipeHandler{}).HitCount(bp2); !ok || hc != 2 {
		t.Fatalf("expected S2 2-hit, got %d (ok=%v)", hc, ok)
	}
	eLow := &enemy{spec: SpawnSpec{Name: "残血怪", HP: 10000, DEF: 0}, hp: 3000, position: [2]float64{2, 1}, index: 1, deathTime: -1, rebornAt: -1}
	eExtra := &enemy{spec: SpawnSpec{Name: "副目标", HP: 10000, DEF: 0}, hp: 10000, position: [2]float64{2, 1}, index: 2, deathTime: -1, rebornAt: -1}
	if modDmg := (bpipeHandler{}).ModifyDamageToTarget(bp2, eLow, "PHYSICAL", 1000, 1); math.Abs(modDmg-1150.0) > 1e-6 {
		t.Fatalf("expected modY 115%% vs <40%% HP -> 1150, got %.1f", modDmg)
	}
	// 连续 3 次挥击（3 × 0.36 = 1.08 >= 1.0）触发 T1 精密填弹，副目标受伤
	v := &Verdict{}
	(bpipeHandler{}).OnHitEnemy(bp2, eLow, 1000, 1.0, []*enemy{eLow, eExtra}, v)
	(bpipeHandler{}).OnHitEnemy(bp2, eLow, 1000, 2.0, []*enemy{eLow, eExtra}, v)
	(bpipeHandler{}).OnHitEnemy(bp2, eLow, 1000, 3.0, []*enemy{eLow, eExtra}, v)
	if eExtra.hp >= 10000 {
		t.Fatalf("expected T1 extra target hit on 3rd swing (3*0.36>=1.0), eExtra.hp=%.1f", eExtra.hp)
	}
}
