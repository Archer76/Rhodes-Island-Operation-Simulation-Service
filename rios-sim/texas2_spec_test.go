package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestTexas2TalentsSkillsAndModules(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组、模组 Y、模组 X 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", texas2ModuleYID, texas2ModuleXID} {
		st := &OperatorStats{
			CharID: texas2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "缄默德克萨斯", 0, true, texas2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("texas2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + S3：T2 首次击杀前 +17 ASPD & 35% 减伤；S3 落地 2x 165% 法伤 + 2s 晕眩；首次击杀回满血并刷新被动技能；每 1s 剑雨 130% 法伤 + 0.2s 晕眩
	stX := &OperatorStats{
		CharID: texas2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: texas2ModuleXID, ModuleLevel: 3,
	}
	src3, err := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg3, err := parseTexas2Config(src3)
	if err != nil {
		t.Fatalf("parseTexas2Config(S3): %v", err)
	}
	if cfg3.T2ASPD != 17 || math.Abs(cfg3.T2DmgRes-0.35) > 1e-6 || math.Abs(cfg3.S3AppearScale-1.65) > 1e-6 {
		t.Fatalf("unexpected texas2 modX S3 config: %+v", cfg3)
	}
	raw3, _ := json.Marshal(src3)
	tx := &operator{
		spec: OperatorSpec{
			Name: "缄默德克萨斯", CharID: texas2CharID, ATK: 1000, MaxHP: 2000, AttackInterval: 1.0,
			Range:         [][2]int{{1, 1}, {2, 1}},
			Skill:         &SkillSpec{Passive: true, Duration: 8.0},
			CustomSources: map[string]json.RawMessage{texas2SourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 1000, skillActive: true, skillTimer: 8.0,
	}
	if err := (texas2Handler{}).OnDeploy(tx, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S3): %v", err)
	}
	// T1 被动期间 +20% ATK -> 1200
	if gotATK := (texas2Handler{}).ModifyATK(tx, 1000); math.Abs(gotATK-1200) > 1e-6 {
		t.Fatalf("expected T1 +20%% ATK -> 1200, got %.1f", gotATK)
	}
	// T2 首杀前 35% 减伤与 +17 ASPD
	if dmg := (texas2Handler{}).ModifyIncomingDamage(tx, 1000); math.Abs(dmg-650) > 1e-6 {
		t.Fatalf("expected T2 35%% dmg reduction -> 650, got %.1f", dmg)
	}
	if intvl := (texas2Handler{}).ModifyInterval(tx, 1.0); math.Abs(intvl-100.0/117.0) > 1e-4 {
		t.Fatalf("expected T2 +17 ASPD interval %.4f, got %.4f", 100.0/117.0, intvl)
	}

	// 落地 S3 2x 165% 法伤击杀小怪 -> 触发 T1 首杀回满血并再次触发 S3 落地爆发
	eWeak := &enemy{spec: SpawnSpec{Name: "小怪", HP: 2000, RES: 0}, hp: 2000, position: [2]float64{2, 1}, index: 1, deathTime: -1, rebornAt: -1}
	eBoss := &enemy{spec: SpawnSpec{Name: "大怪", HP: 20000, RES: 0}, hp: 20000, position: [2]float64{1, 2}, index: 2, deathTime: -1, rebornAt: -1}
	v := &Verdict{}
	(texas2Handler{}).Tick([]*operator{tx}, []*enemy{eWeak, eBoss}, 0.1, 0.1, &Spec{}, v)
	if eWeak.alive() {
		t.Fatalf("expected S3 appear burst to kill eWeak")
	}
	if tx.hp < 1999.0 {
		t.Fatalf("expected T1 first kill to heal Texas2 to 100%% HP (2000), got %.1f", tx.hp)
	}
	// 首杀后 T2 失效
	if dmgAfter := (texas2Handler{}).ModifyIncomingDamage(tx, 1000); math.Abs(dmgAfter-1000) > 1e-6 {
		t.Fatalf("expected T2 dmg reduction disabled after first kill, got %.1f", dmgAfter)
	}
	// 下一帧触发刷新后的 S3 爆发 + 1s 剑雨
	(texas2Handler{}).Tick([]*operator{tx}, []*enemy{eWeak, eBoss}, 1.0, 1.1, &Spec{}, v)
	if eBoss.stunTimer <= 0 {
		t.Fatalf("expected S3 stun on eBoss, got %.2f", eBoss.stunTimer)
	}

	// 3. 验证 S2：落地 240% 法伤 + 10s -30% 法抗 + 普攻法术 2 连击
	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	raw2, _ := json.Marshal(src2)
	tx2 := &operator{
		spec: OperatorSpec{
			Name: "缄默德克萨斯S2", CharID: texas2CharID, ATK: 1000, MaxHP: 2000,
			Range: [][2]int{{1, 1}, {2, 1}}, CustomSources: map[string]json.RawMessage{texas2SourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (texas2Handler{}).OnDeploy(tx2, &Spec{}, 0, nil)
	if dt, ok := (texas2Handler{}).DamageType(tx2); !ok || dt != "MAGIC" {
		t.Fatalf("expected S2 MAGIC damage type, got %s (ok=%v)", dt, ok)
	}
	if hc, ok := (texas2Handler{}).HitCount(tx2); !ok || hc != 2 {
		t.Fatalf("expected S2 2-hit attacks, got %d (ok=%v)", hc, ok)
	}
	e2 := &enemy{spec: SpawnSpec{Name: "法抗怪", HP: 10000, RES: 50}, hp: 10000, position: [2]float64{2, 1}, index: 9, deathTime: -1, rebornAt: -1}
	(texas2Handler{}).Tick([]*operator{tx2}, []*enemy{e2}, 0.1, 0.1, &Spec{}, &Verdict{})
	if mul, _ := (texas2Handler{}).EnemyResModifierFor(tx2, e2.index); math.Abs(mul+0.3) > 1e-6 {
		t.Fatalf("expected S2 -30%% RES debuff, got %.4f", mul)
	}

	// 4. 验证 S1：攻击附带 10s 沉默 + 400 法术 DoT/s
	src1, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	tx1 := &operator{
		spec: OperatorSpec{
			Name: "缄默德克萨斯S1", CharID: texas2CharID, ATK: 1000, MaxHP: 2000,
			CustomSources: map[string]json.RawMessage{texas2SourceKey: raw1},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (texas2Handler{}).OnDeploy(tx1, &Spec{}, 0, nil)
	e1 := &enemy{spec: SpawnSpec{Name: "自爆虫", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{1, 1}, index: 10, deathTime: -1, rebornAt: -1}
	(texas2Handler{}).OnHitEnemy(tx1, e1, 1000, 0.1, []*enemy{e1}, nil)
	if e1.silenceTimer < 9.9 {
		t.Fatalf("expected S1 10s silence, got %.2f", e1.silenceTimer)
	}
	v1 := &Verdict{}
	(texas2Handler{}).Tick([]*operator{tx1}, []*enemy{e1}, 2.0, 2.1, &Spec{}, v1)
	if math.Abs(v1.DamageDealt-800.0) > 1.0 {
		t.Fatalf("expected S1 2s * 400 = 800 Arts DoT, got %.1f", v1.DamageDealt)
	}
}
