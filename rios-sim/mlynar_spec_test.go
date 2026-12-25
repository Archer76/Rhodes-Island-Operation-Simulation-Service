package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestMlynarTraitTalentsSkillsAndModule(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组、模组 X 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", mlynarModuleXID} {
		st := &OperatorStats{
			CharID: mlynarCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "玛恩纳", 0, true, mlynarClaimSpec); len(gaps) != 0 {
				t.Fatalf("mlynar mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证基础特性（无模组）：未开技 0 阻挡且不攻击；40s 线性叠层至 +200%；T1 113%/118% 与 >=3 敌人 15% 减伤；T2 +1 嘲讽 & 18% 真伤反弹
	stBase := &OperatorStats{
		CharID: mlynarCharID, Elite: 2, Level: 90, Potential: 6,
	}
	src3Base, err := buildPluginSourceSpec(stBase, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(base,S3): %v", err)
	}
	raw3Base, _ := json.Marshal(src3Base)
	ml := &operator{
		spec: OperatorSpec{
			Name: "玛恩纳", CharID: mlynarCharID, NationID: "kazimierz",
			ATK: 1000, DEF: 500, MaxHP: 4000, BlockCnt: 3,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{mlynarSourceKey: raw3Base},
		},
		cell: [2]float64{1, 1}, hp: 4000, skillActive: false,
	}
	if err := (mlynarHandler{}).OnDeploy(ml, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(mlynar): %v", err)
	}
	if blk := (mlynarHandler{}).ModifyBlockCount(ml, 3); blk != 0 {
		t.Fatalf("expected 0 block when skill inactive, got %d", blk)
	}
	if handled := (mlynarHandler{}).PerformAttack(ml, []*operator{ml}, nil, 1000, 0.5, nil); !handled {
		t.Fatalf("expected PerformAttack to suppress attack when skill inactive")
	}
	if taunt := (mlynarHandler{}).ModifyTauntLevel(ml, 0); math.Abs(taunt-1.0) > 1e-6 {
		t.Fatalf("expected T2 +1 taunt, got %.2f", taunt)
	}
	// 推进 20s -> 特性 +100% ATK，再乘 T1 P6 1.13 = 2000 * 1.13 = 2260
	(mlynarHandler{}).Tick([]*operator{ml}, nil, 20.0, 20.0, &Spec{}, nil)
	if got := (mlynarHandler{}).ModifyATK(ml, 1000); math.Abs(got-2260) > 1e-4 {
		t.Fatalf("expected 20s ramp ATK 2260, got %.2f", got)
	}
	// 再推进 20s 且周围有 3 名敌人 -> 特性 +200% ATK，T1 提升至 1.18 -> 3000 * 1.18 = 3540；减伤 15%
	e1 := &enemy{spec: SpawnSpec{Name: "敌1", HP: 10000, DEF: 2000, RES: 90}, hp: 10000, position: [2]float64{2, 1}, index: 1, deathTime: -1, rebornAt: -1}
	e2 := &enemy{spec: SpawnSpec{Name: "敌2", HP: 10000}, hp: 10000, position: [2]float64{2, 2}, index: 2, deathTime: -1, rebornAt: -1}
	e3 := &enemy{spec: SpawnSpec{Name: "敌3", HP: 10000}, hp: 10000, position: [2]float64{1, 2}, index: 3, deathTime: -1, rebornAt: -1}
	(mlynarHandler{}).Tick([]*operator{ml}, []*enemy{e1, e2, e3}, 20.0, 40.0, &Spec{}, nil)
	if got := (mlynarHandler{}).ModifyATK(ml, 1000); math.Abs(got-3540) > 1e-4 {
		t.Fatalf("expected 40s ramp + >=3 enemies ATK 3540, got %.2f", got)
	}
	if dmg := (mlynarHandler{}).ModifyIncomingDamage(ml, 1000); math.Abs(dmg-850) > 1e-4 {
		t.Fatalf("expected T1 15%% dmg resistance -> 850, got %.2f", dmg)
	}
	// T2 自身受击反弹 18% ATK 真实伤害（无视 2000 防御 / 90 法抗）
	vRef := &Verdict{}
	(mlynarHandler{}).OnEnemyAttackSegment(ml, e1, "PHYSICAL", 500, []*operator{ml}, []*enemy{e1, e2, e3}, 40.1, vRef)
	wantReflect := 3540.0 * 0.18
	if math.Abs(vRef.DamageDealt-wantReflect) > 1e-2 {
		t.Fatalf("expected T2 reflect True dmg %.2f, got %.2f", wantReflect, vRef.DamageDealt)
	}

	// 3. 验证 S3：特性加成 2x（+400% -> 5000 * 1.18 = 5900），击杀 1 敌降 10%（+390% -> 4900 * 1.18 = 5782），5 目标，180% 倍率，卡西米尔命中附带 12% 真实伤害
	ml.skillActive = true
	(mlynarHandler{}).OnSkillActivate(ml, 41.0, false, nil)
	if blk := (mlynarHandler{}).ModifyBlockCount(ml, 3); blk != 3 {
		t.Fatalf("expected 3 block when skill active, got %d", blk)
	}
	if mt, ok := (mlynarHandler{}).MaxTarget(ml); !ok || mt != 5 {
		t.Fatalf("expected S3 MaxTarget 5, got %d (ok=%v)", mt, ok)
	}
	if sc, ok := (mlynarHandler{}).AtkScale(ml); !ok || math.Abs(sc-1.8) > 1e-6 {
		t.Fatalf("expected S3 AtkScale 1.8, got %.2f (ok=%v)", sc, ok)
	}
	if got := (mlynarHandler{}).ModifyATK(ml, 1000); math.Abs(got-5900) > 1e-4 {
		t.Fatalf("expected S3 2x trait ATK 5900, got %.2f", got)
	}
	vS3 := &Verdict{}
	(mlynarHandler{}).OnHitEnemy(ml, e1, 1000, 41.5, []*enemy{e1}, vS3)
	if math.Abs(vS3.DamageDealt-5900*0.12) > 1e-2 {
		t.Fatalf("expected S3 12%% True bonus dmg %.2f, got %.2f", 5900*0.12, vS3.DamageDealt)
	}
	// 击杀 1 敌后特性加成降 10%
	(mlynarHandler{}).OnEnemyKilled(ml, ml, e2, nil, 42.0, nil)
	if got := (mlynarHandler{}).ModifyATK(ml, 1000); math.Abs(got-5782) > 1e-3 {
		t.Fatalf("expected S3 after 1 kill ATK 5782, got %.2f", got)
	}
	// 技能结束重置叠层
	ml.skillActive = false
	(mlynarHandler{}).OnSkillDeactivate(ml)
	if got := (mlynarHandler{}).ModifyATK(ml, 1000); math.Abs(got-1180) > 1e-3 {
		t.Fatalf("expected post-S3 reset ATK 1180, got %.2f", got)
	}

	// 4. 验证模组 X + S2：初始即 +100% 特性攻击力；T1 123%/128% 与 25% 减伤；S2 BAT+0.3s 2 连击 190%；击杀敌人后结束不重置叠层
	stModX := &OperatorStats{
		CharID: mlynarCharID, Elite: 2, Level: 90, Potential: 6,
		Module: mlynarModuleXID, ModuleLevel: 3,
	}
	src2X, err := buildPluginSourceSpec(stModX, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(modX,S2): %v", err)
	}
	raw2X, _ := json.Marshal(src2X)
	ml2 := &operator{
		spec: OperatorSpec{
			Name: "玛恩纳S2X", CharID: mlynarCharID, NationID: "kazimierz",
			ATK: 1000, DEF: 500, MaxHP: 4000, BlockCnt: 3,
			CustomSources: map[string]json.RawMessage{mlynarSourceKey: raw2X},
		},
		cell: [2]float64{1, 1}, hp: 4000, skillActive: false,
	}
	_ = (mlynarHandler{}).OnDeploy(ml2, &Spec{}, 0, nil)
	// 模组 X 落地立即 +100% -> 2000 * 1.23 = 2460
	if got := (mlynarHandler{}).ModifyATK(ml2, 1000); math.Abs(got-2460) > 1e-4 {
		t.Fatalf("expected modX init +100%% ATK -> 2460, got %.2f", got)
	}
	// 20s 后模组 X 叠层到 +150% -> 2500 * 1.23 = 3075
	(mlynarHandler{}).Tick([]*operator{ml2}, nil, 20.0, 20.0, &Spec{}, nil)
	if got := (mlynarHandler{}).ModifyATK(ml2, 1000); math.Abs(got-3075) > 1e-4 {
		t.Fatalf("expected modX 20s ramp +150%% ATK -> 3075, got %.2f", got)
	}
	ml2.skillActive = true
	(mlynarHandler{}).OnSkillActivate(ml2, 20.0, false, nil)
	if bat := (mlynarHandler{}).ModifyBaseAttackTime(ml2, 1.2); math.Abs(bat-1.5) > 1e-6 {
		t.Fatalf("expected S2 BAT 1.2+0.3=1.5, got %.2f", bat)
	}
	if hc, ok := (mlynarHandler{}).HitCount(ml2); !ok || hc != 2 {
		t.Fatalf("expected S2 2-hit, got %d (ok=%v)", hc, ok)
	}
	if sc, ok := (mlynarHandler{}).AtkScale(ml2); !ok || math.Abs(sc-1.9) > 1e-6 {
		t.Fatalf("expected S2 AtkScale 1.9, got %.2f (ok=%v)", sc, ok)
	}
	// S2 期间击杀敌人 -> 技能结束保留 20s 叠层（仍为 3075）
	(mlynarHandler{}).OnEnemyKilled(ml2, ml2, e1, nil, 25.0, nil)
	ml2.skillActive = false
	(mlynarHandler{}).OnSkillDeactivate(ml2)
	if got := (mlynarHandler{}).ModifyATK(ml2, 1000); math.Abs(got-3075) > 1e-4 {
		t.Fatalf("expected S2 kill to preserve ramp ATK 3075, got %.2f", got)
	}

	// 5. 验证 S1：200% ATK 倍率 + +60% DEF
	src1, _ := buildPluginSourceSpec(stBase, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	ml1 := &operator{
		spec: OperatorSpec{
			Name: "玛恩纳S1", CharID: mlynarCharID, NationID: "kazimierz",
			ATK: 1000, DEF: 500, MaxHP: 4000,
			CustomSources: map[string]json.RawMessage{mlynarSourceKey: raw1},
		},
		cell: [2]float64{1, 1}, hp: 4000, skillActive: true,
	}
	_ = (mlynarHandler{}).OnDeploy(ml1, &Spec{}, 0, nil)
	if sc, ok := (mlynarHandler{}).AtkScale(ml1); !ok || math.Abs(sc-2.0) > 1e-6 {
		t.Fatalf("expected S1 AtkScale 2.0, got %.2f (ok=%v)", sc, ok)
	}
	if def := (mlynarHandler{}).ModifyDEF(ml1, 500); math.Abs(def-800) > 1e-4 {
		t.Fatalf("expected S1 +60%% DEF -> 800, got %.2f", def)
	}
}
