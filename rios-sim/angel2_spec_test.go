package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAngel2S2AspdStealBarrierExtraAmmoAndS3FiveHit(t *testing.T) {
	// 1. 验证 S2（开火成瘾症）
	st := &OperatorStats{CharID: angel2CharID, Elite: 2, Level: 60, Potential: 1}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg, err := parseAngel2Config(src)
	if err != nil {
		t.Fatalf("parseAngel2Config(S2): %v", err)
	}
	if cfg.S2Ammo != 35 || cfg.S2ExtraAmmo != 5 || math.Abs(cfg.S2AtkScale-3.0) > 1e-6 || math.Abs(cfg.S2StealAspd-70) > 1e-6 {
		t.Fatalf("unexpected angel2 S2 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	aOp := &operator{
		spec: OperatorSpec{
			Name: "新约能天使", CharID: angel2CharID, ATK: 800, MaxHP: 2000,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{angel2SourceKey: rawSrc},
		},
		cell: [2]float64{1, 1}, hp: 1500, deploySeq: 1,
	}
	ally := &operator{
		spec: OperatorSpec{Name: "被偷攻速友方", MaxHP: 2000},
		cell: [2]float64{2, 1}, hp: 2000, deploySeq: 2,
	}
	if err := (angel2Handler{}).OnDeploy(aOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	aOp.skillActive = true
	(angel2Handler{}).OnSkillActivate(aOp, 1.0, false, nil)
	(angel2Handler{}).Tick([]*operator{aOp, ally}, nil, 0.1, 1.1, &Spec{}, nil)

	// 应偷取 70 攻速、总弹药 35+5=40、获得 250% (5000) 屏障
	if aOp.ammoLeft != 40 {
		t.Fatalf("expected S2 ammo=40 after steal, got %d", aOp.ammoLeft)
	}
	if math.Abs(aOp.shuAspd-70) > 1e-6 || math.Abs(ally.shuAspd-(-70)) > 1e-6 {
		t.Fatalf("expected +70/-70 ASPD steal, got self=%.1f ally=%.1f", aOp.shuAspd, ally.shuAspd)
	}
	if rem := (angel2Handler{}).ModifyIncomingDamage(aOp, 3000); rem != 0 {
		t.Fatalf("expected 5000 barrier to fully absorb 3000 damage, got rem=%.1f", rem)
	}

	// 消耗 1 发弹药造成 300% 物理伤害并触发 T1 回血 6% (120 HP)
	e := &enemy{spec: SpawnSpec{Name: "靶标", HP: 10000, DEF: 400}, hp: 10000, position: [2]float64{3, 1}, deathTime: -1}
	beforeHP := aOp.hp
	(angel2Handler{}).PerformAttack(aOp, []*operator{aOp, ally}, []*enemy{e}, 800, 1.5, &Verdict{})
	// 800*3.0 - 400 = 2000
	if math.Abs(e.hp-(10000-2000)) > 1.0 {
		t.Fatalf("expected S2 2000 phys dmg, got remaining hp=%.1f", e.hp)
	}
	if aOp.hp <= beforeHP+110 {
		t.Fatalf("expected T1 6%% heal (+120) on ammo spend, before=%.1f after=%.1f", beforeHP, aOp.hp)
	}
	// 关技返还偷取的攻速
	(angel2Handler{}).OnSkillDeactivate(aOp)
	if math.Abs(aOp.shuAspd) > 1e-6 || math.Abs(ally.shuAspd) > 1e-6 {
		t.Fatalf("expected ASPD steal restored on deactivate, self=%.1f ally=%.1f", aOp.shuAspd, ally.shuAspd)
	}

	// 2. 验证 S3（使命必达！5 连击 + 每次消耗 5 发弹药）
	src3, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	raw3, _ := json.Marshal(src3)
	aOp3 := &operator{
		spec: OperatorSpec{
			Name: "新约能天使", CharID: angel2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{angel2SourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	if err := (angel2Handler{}).OnDeploy(aOp3, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	(angel2Handler{}).OnSkillActivate(aOp3, 1.0, false, nil)
	e3 := &enemy{spec: SpawnSpec{Name: "重靶", HP: 20000, DEF: 600}, hp: 20000, position: [2]float64{2, 1}, deathTime: -1}
	(angel2Handler{}).PerformAttack(aOp3, []*operator{aOp3}, []*enemy{e3}, 1000, 1.5, &Verdict{})
	// 5 hits of (1000*1.6 - 600) = 5000 dmg, ammo 50 -> 45
	if aOp3.ammoLeft != 45 || math.Abs(e3.hp-(20000-5000)) > 1.0 {
		t.Fatalf("expected S3 5-hit 5000 dmg & ammo=45, got hp=%.1f ammo=%d", e3.hp, aOp3.ammoLeft)
	}
}
