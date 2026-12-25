package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestClosurS3ScalingTargetsDPAndS2AllyBlockAndT2RhodesAura(t *testing.T) {
	// 1. 验证 S3（Q.E.D.）：18 DP 产出 + 250% 物理伤害（援军阻挡乘 150%）+ 每 9 次攻击目标 +1
	st := &OperatorStats{CharID: closurCharID, Elite: 2, Level: 60, Potential: 1}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg, err := parseClosurConfig(src)
	if err != nil {
		t.Fatalf("parseClosurConfig(S3): %v", err)
	}
	if cfg.S3PeriodCost != 18 || math.Abs(cfg.S3AtkScale-2.5) > 1e-6 || cfg.S3TriggerCnt != 9 || math.Abs(cfg.T2RhodesAtkPct-0.04) > 1e-6 {
		t.Fatalf("unexpected closur S3 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	cOp := &operator{
		spec: OperatorSpec{
			Name: "可露希尔", CharID: closurCharID, NationID: "rhodes", ATK: 600, MaxHP: 1800,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{closurSourceKey: rawSrc},
		},
		cell: [2]float64{1, 1}, hp: 1800,
	}
	if err := (closurHandler{}).OnDeploy(cOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	// T2 罗德岛 +4% 攻击力光环
	if pct := (closurHandler{}).AllyATKPctFor(cOp, cOp); math.Abs(pct-0.04) > 1e-6 {
		t.Fatalf("expected T2 Rhodes +4%% ATK aura, got %.4f", pct)
	}

	cOp.skillActive = true
	(closurHandler{}).OnSkillActivate(cOp, 0.5, false, nil)
	// 30s 产出 18 DP
	dp := (closurHandler{}).GenerateCost([]*operator{cOp}, 30.0, 30.5, &Spec{})
	if math.Abs(dp-18.0) > 1e-6 {
		t.Fatalf("expected S3 18 DP over 30s, got %.2f", dp)
	}

	// 援军阻挡的目标吃 250% * 150% = 375% = 2250 物理伤害；攻击 9 次后 MaxTarget 变为 2
	ally := &operator{spec: OperatorSpec{Name: "援军", MaxHP: 2000}, cell: [2]float64{2, 1}, hp: 2000}
	e := &enemy{spec: SpawnSpec{Name: "木桩", HP: 100000, DEF: 0}, hp: 100000, position: [2]float64{2, 1}, blockedBy: ally, deathTime: -1}
	v := &Verdict{}
	for i := 0; i < 9; i++ {
		(closurHandler{}).PerformAttack(cOp, []*operator{cOp, ally}, []*enemy{e}, 600, float64(i+1), v)
	}
	if math.Abs(v.DamageDealt-9*2250.0) > 5.0 {
		t.Fatalf("expected 9 * 2250 = 20250 dmg, got %.1f", v.DamageDealt)
	}
	if mt, ok := (closurHandler{}).MaxTarget(cOp); !ok || mt != 2 {
		t.Fatalf("expected S3 MaxTarget=2 after 9 attacks, got %d (ok=%v)", mt, ok)
	}

	// 2. 验证 S2（模型扩展）：10 瞬发 + 15 持续 DP，攻击范围内援军阻挡 +1
	src2, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	raw2, _ := json.Marshal(src2)
	cOp2 := &operator{
		spec: OperatorSpec{
			Name: "可露希尔", CharID: closurCharID, Range: [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{closurSourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 1800, skillActive: true,
	}
	if err := (closurHandler{}).OnDeploy(cOp2, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S2): %v", err)
	}
	(closurHandler{}).OnSkillActivate(cOp2, 1.0, false, nil)
	if blk := (closurHandler{}).AllyBlockDeltaFor(cOp2, ally); blk != 1 {
		t.Fatalf("expected S2 +1 block for ally in range, got %d", blk)
	}
	dp2 := (closurHandler{}).GenerateCost([]*operator{cOp2}, 30.0, 31.0, &Spec{})
	if math.Abs(dp2-25.0) > 1e-6 {
		t.Fatalf("expected S2 total 25 DP (10 instant + 15 period), got %.2f", dp2)
	}
}

func TestClosurExclusiveModuleLv1To3AndZeroGaps(t *testing.T) {
	wantAtk := map[int]float64{1: 0.04, 2: 0.06, 3: 0.08}
	for _, lv := range []int{1, 2, 3} {
		st := &OperatorStats{
			CharID: closurCharID, Elite: 2, Level: 60, Potential: 1,
			Module: "uniequip_002_closur", ModuleLevel: lv,
		}
		src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
		if err != nil {
			t.Fatalf("lv%d buildPluginSourceSpec: %v", lv, err)
		}
		if gaps := pluginAuditGaps(src, "可露希尔", 0, true, closurClaimSpec); len(gaps) > 0 {
			t.Fatalf("lv%d expected 0 audit gaps, got %v", lv, gaps)
		}
		cfg, err := parseClosurConfig(src)
		if err != nil {
			t.Fatalf("lv%d parseClosurConfig: %v", lv, err)
		}
		if math.Abs(cfg.ModuleReinforceDmgScale-0.85) > 1e-6 {
			t.Fatalf("lv%d expected ModuleReinforceDmgScale=0.85, got %.4f", lv, cfg.ModuleReinforceDmgScale)
		}
		if math.Abs(cfg.T2RhodesAtkPct-wantAtk[lv]) > 1e-6 {
			t.Fatalf("lv%d expected T2RhodesAtkPct=%.2f, got %.4f", lv, wantAtk[lv], cfg.T2RhodesAtkPct)
		}
	}
	// 运行时验证：攻击范围内援军受到阻挡敌人的伤害降低 15%（×0.85），非阻挡敌人不减伤
	st3 := &OperatorStats{
		CharID: closurCharID, Elite: 2, Level: 60, Potential: 1,
		Module: "uniequip_002_closur", ModuleLevel: 3,
	}
	src3, _ := buildPluginSourceSpec(st3, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	cOp := &operator{
		spec: OperatorSpec{
			Name: "可露希尔", CharID: closurCharID, NationID: "rhodes", MaxHP: 1800,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{closurSourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 1800,
	}
	if err := (closurHandler{}).OnDeploy(cOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	ally := &operator{spec: OperatorSpec{Name: "援军", NationID: "rhodes", MaxHP: 2000}, cell: [2]float64{2, 1}, hp: 2000}
	blockedEnemy := &enemy{spec: SpawnSpec{Name: "被阻挡敌人"}, hp: 1000, blockedBy: ally, deathTime: -1}
	freeEnemy := &enemy{spec: SpawnSpec{Name: "未阻挡敌人"}, hp: 1000, blockedBy: nil, deathTime: -1}
	if got := (closurHandler{}).ModifyAllyDamageFromEnemy(cOp, ally, blockedEnemy, "PHYSICAL", 1000); math.Abs(got-850) > 1e-6 {
		t.Fatalf("expected 850 dmg from blocked enemy, got %.2f", got)
	}
	if got := (closurHandler{}).ModifyAllyDamageFromEnemy(cOp, ally, freeEnemy, "PHYSICAL", 1000); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected unreduced 1000 dmg from non-blocked enemy, got %.2f", got)
	}
	if pct := (closurHandler{}).AllyATKPctFor(cOp, ally); math.Abs(pct-0.08) > 1e-6 {
		t.Fatalf("expected Lv3 Rhodes ATK aura +8%%, got %.4f", pct)
	}
}
