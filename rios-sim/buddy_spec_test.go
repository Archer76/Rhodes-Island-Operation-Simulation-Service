package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestBuddyBombAttachAllyDetonateStunCostAndZeroGaps(t *testing.T) {
	// 潜能 1（index 0）-> 150% 倍率、2.0s 晕眩；潜能 6（index 5）-> 500% 倍率、3.0s 晕眩
	for _, tc := range []struct {
		pot       int
		wantScale float64
		wantStun  float64
	}{
		{1, 1.5, 2.0},
		{6, 5.0, 3.0},
	} {
		st := &OperatorStats{CharID: buddyCharID, Elite: 0, Level: 30, Potential: tc.pot}
		src, err := buildPluginSourceSpec(st, DeployRow{Skill: 0}, 1)
		if err != nil {
			t.Fatalf("pot=%d buildPluginSourceSpec: %v", tc.pot, err)
		}
		if gaps := pluginAuditGaps(src, "罗德岛隐秘队", 0, false, buddyClaimSpec); len(gaps) > 0 {
			t.Fatalf("pot=%d expected 0 audit gaps, got %v", tc.pot, gaps)
		}
		cfg, err := parseBuddyConfig(src)
		if err != nil {
			t.Fatalf("pot=%d parseBuddyConfig: %v", tc.pot, err)
		}
		if math.Abs(cfg.BoomAtkScale-tc.wantScale) > 1e-6 || math.Abs(cfg.BoomStunDur-tc.wantStun) > 1e-6 {
			t.Fatalf("pot=%d expected (%.2f, %.2f), got (%.2f, %.2f)", tc.pot, tc.wantScale, tc.wantStun, cfg.BoomAtkScale, cfg.BoomStunDur)
		}
	}

	// 运行时验证：满潜（500% / 3.0s 晕眩 / +1 DP）附着 -> 友方攻击引爆 -> 自身普攻不误引爆
	st6 := &OperatorStats{CharID: buddyCharID, Elite: 0, Level: 30, Potential: 6}
	src6, _ := buildPluginSourceSpec(st6, DeployRow{Skill: 0}, 1)
	raw6, _ := json.Marshal(src6)
	op := &operator{
		spec: OperatorSpec{
			Name: "罗德岛隐秘队", CharID: buddyCharID, ATK: 120, MaxHP: 690,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{buddySourceKey: raw6},
		},
		cell: [2]float64{1, 1}, hp: 690,
	}
	if err := (buddyHandler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	e := &enemy{spec: SpawnSpec{Name: "靶标", HP: 5000, DEF: 100}, hp: 5000, position: [2]float64{2, 1}, deathTime: -1}
	v := &Verdict{}

	// 首次攻击：附着猫式起爆龙弹，不造成普攻伤害
	(buddyHandler{}).PerformAttack(op, []*operator{op}, []*enemy{e}, 120, 1.0, v)
	if e.hp != 5000 {
		t.Fatalf("expected first attack to attach bomb without damage, hp=%.1f", e.hp)
	}
	// 第二次自身普攻：造成 120-100=20 物理伤害，但不引爆龙弹
	(buddyHandler{}).PerformAttack(op, []*operator{op}, []*enemy{e}, 120, 2.0, v)
	(buddyHandler{}).Tick([]*operator{op}, []*enemy{e}, 0.1, 2.1, &Spec{}, v)
	if e.stunTimer > 0 {
		t.Fatalf("expected self attack not to detonate bomb, stun=%.2f", e.stunTimer)
	}

	// 友方造成伤害（扣血 100）-> Tick 引爆：120*5.0 - 100 = 500 物理伤害 + 3.0s 晕眩 + 1 DP
	e.hp -= 100
	hpBeforeDet := e.hp
	(buddyHandler{}).Tick([]*operator{op}, []*enemy{e}, 0.1, 2.2, &Spec{}, v)
	if math.Abs((hpBeforeDet-e.hp)-500.0) > 1.0 {
		t.Fatalf("expected bomb detonation 500 dmg, got %.1f", hpBeforeDet-e.hp)
	}
	if math.Abs(e.stunTimer-3.0) > 1e-6 {
		t.Fatalf("expected 3.0s stun on detonation, got %.2f", e.stunTimer)
	}
	if dp := (buddyHandler{}).GenerateCost([]*operator{op}, 0.1, 2.2, &Spec{}); math.Abs(dp-1.0) > 1e-6 {
		t.Fatalf("expected +1 DP on detonation, got %.2f", dp)
	}
}
