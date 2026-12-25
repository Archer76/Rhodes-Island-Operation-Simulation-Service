package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestSvash2TalentsSkillsAndModule(t *testing.T) {
	// 1. Real gamedata audit: 0 gaps across S1/S2/S3 both without module and with uniequip_002_svash2.
	for _, mod := range []string{"", svash2ModuleXID} {
		st := &OperatorStats{
			CharID: svash2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "凛御银灰", 0, true, svash2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("svash2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. Verify modX T1 (+4 SP, -25% redeploy, +10% ATK) + T2 Kjerag (Freeze immune, +80 DEF, 2% regen, doubles after 15s) + S1 (+10 DP, next ally -5 cost & 50% maxHP shield).
	stX := &OperatorStats{
		CharID: svash2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: svash2ModuleXID, ModuleLevel: 3,
	}
	src1, err := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S1): %v", err)
	}
	cfg1, err := parseSvash2Config(src1)
	if err != nil {
		t.Fatalf("parseSvash2Config(S1): %v", err)
	}
	if !cfg1.HasModuleX || math.Abs(cfg1.T1RespawnScale-0.75) > 1e-6 || math.Abs(cfg1.T1ModAtkPct-0.10) > 1e-6 || math.Abs(cfg1.T2DefAdd-80.0) > 1e-6 || math.Abs(cfg1.T2RegenRate-0.02) > 1e-6 {
		t.Fatalf("unexpected svash2 modX config: %+v", cfg1)
	}
	raw1, _ := json.Marshal(src1)
	sv1 := &operator{
		spec: OperatorSpec{
			Name: "凛御银灰", CharID: svash2CharID, NationID: "kjerag",
			ATK: 1000, DEF: 400, MaxHP: 2000, RedeployTime: 80,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{svash2SourceKey: raw1},
		},
		cell: [2]float64{2, 2}, hp: 1500,
	}
	if err := (svash2Handler{}).OnDeploy(sv1, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S1): %v", err)
	}
	if math.Abs(sv1.sp-4.0) > 1e-6 || math.Abs(sv1.spec.RedeployTime-60.0) > 1e-6 {
		t.Fatalf("expected T1 self +4 SP & 80*0.75=60s redeploy, got sp=%.1f redeploy=%.1f", sv1.sp, sv1.spec.RedeployTime)
	}
	if atk := (svash2Handler{}).ModifyATK(sv1, 1000); math.Abs(atk-1100) > 1e-6 {
		t.Fatalf("expected modX T1 +10%% ATK -> 1100, got %.1f", atk)
	}

	kjeragAlly := &operator{
		spec: OperatorSpec{Name: "喀兰友方", NationID: "kjerag", DEF: 300, MaxHP: 2000, RedeployTime: 80},
		cell: [2]float64{3, 2}, hp: 1000, freezeTimer: 5.0,
	}
	(svash2Handler{}).OnSkillActivate(sv1, 1.0, false, nil)
	if dp := (svash2Handler{}).GenerateCost([]*operator{sv1}, 0.1, 1.0, &Spec{}); math.Abs(dp-10.0) > 1e-6 {
		t.Fatalf("expected S1 immediate +10 DP, got %.1f", dp)
	}
	// Deploy kjeragAlly -> T1 (+4 SP, -25% redeploy, +10% ATK aura) + S1 (-5 cost refund + 1000 shield).
	(svash2Handler{}).OnTileOperatorDeployed(sv1, [2]int{3, 2}, kjeragAlly, []*operator{sv1, kjeragAlly}, 1.5, nil)
	if math.Abs(kjeragAlly.sp-4.0) > 1e-6 || math.Abs(kjeragAlly.spec.RedeployTime-60.0) > 1e-6 {
		t.Fatalf("expected T1 ally +4 SP & 60s redeploy, got sp=%.1f redeploy=%.1f", kjeragAlly.sp, kjeragAlly.spec.RedeployTime)
	}
	if aura := (svash2Handler{}).AllyATKPctFor(sv1, kjeragAlly); math.Abs(aura-0.10) > 1e-6 {
		t.Fatalf("expected modX T1 ally +10%% ATK aura, got %.2f", aura)
	}
	if dp := (svash2Handler{}).GenerateCost([]*operator{sv1, kjeragAlly}, 0.1, 1.5, &Spec{}); math.Abs(dp-5.0) > 1e-6 {
		t.Fatalf("expected S1 next-ally -5 cost refund as +5 DP, got %.1f", dp)
	}
	// T2 before 15s: Freeze cleared, +80 DEF, 2% maxHP/s regen (+40 HP over 1s).
	(svash2Handler{}).Tick([]*operator{sv1, kjeragAlly}, nil, 1.0, 2.5, &Spec{}, nil)
	if kjeragAlly.freezeTimer != 0 {
		t.Fatalf("expected T2 Kjerag Freeze immunity, got freezeTimer=%.2f", kjeragAlly.freezeTimer)
	}
	if math.Abs(kjeragAlly.spec.DEF-380.0) > 1e-6 {
		t.Fatalf("expected T2 +80 DEF -> 380, got %.1f", kjeragAlly.spec.DEF)
	}
	if math.Abs(kjeragAlly.hp-1040.0) > 1.0 {
		t.Fatalf("expected T2 2%%/s regen (+40) -> 1040, got %.1f", kjeragAlly.hp)
	}
	// S1 shield absorbs 600 damage on kjeragAlly.
	kjeragAlly.hp -= 600
	(svash2Handler{}).Tick([]*operator{sv1, kjeragAlly}, nil, 0.0, 2.6, &Spec{}, nil)
	if math.Abs(kjeragAlly.hp-1040.0) > 1.0 {
		t.Fatalf("expected S1 1000 shield to fully absorb 600 damage, got hp=%.1f", kjeragAlly.hp)
	}
	// Advance to >= 15s on field: T2 doubles (+160 DEF).
	(svash2Handler{}).Tick([]*operator{sv1, kjeragAlly}, nil, 14.5, 17.1, &Spec{}, nil)
	if math.Abs(kjeragAlly.spec.DEF-460.0) > 1e-6 {
		t.Fatalf("expected T2 doubled +160 DEF after 15s -> 460, got %.1f", kjeragAlly.spec.DEF)
	}

	// 3. Verify S2: 380% ATK phys to up to 6 enemies + 6s Cold + anti-stealth.
	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2, Position: [2]int{2, 2}, Direction: "right"}, 10)
	raw2, _ := json.Marshal(src2)
	sv2 := &operator{
		spec: OperatorSpec{
			Name: "凛御银灰S2", CharID: svash2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{svash2SourceKey: raw2},
		},
		cell: [2]float64{2, 2}, hp: 2000,
	}
	_ = (svash2Handler{}).OnDeploy(sv2, &Spec{}, 0, nil)
	(svash2Handler{}).OnSkillActivate(sv2, 5.0, false, nil)
	e2 := &enemy{spec: SpawnSpec{Name: "隐匿怪", HP: 10000, DEF: 0}, hp: 10000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1}
	v := &Verdict{}
	(svash2Handler{}).Tick([]*operator{sv2}, []*enemy{e2}, 0.1, 5.1, &Spec{}, v)
	// ATK = 1000 + 100 (modX T1) = 1100; 380% = 4180 phys.
	if math.Abs(e2.hp-(10000-4180)) > 1.0 {
		t.Fatalf("expected S2 380%% ATK (4180) phys dmg, got hp=%.1f", e2.hp)
	}
	if !e2.antiStealth || e2.coldTimer < 5.9 {
		t.Fatalf("expected S2 anti-stealth & 6s Cold, got antiStealth=%v cold=%.2f", e2.antiStealth, e2.coldTimer)
	}

	// 4. Verify S3: +9 DP immediately + 1 DP every 2s (24 DP over 48s) + line 200% ATK phys + 30% Fragile + anti-stealth.
	src3, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 3, Position: [2]int{2, 2}, Direction: "right"}, 10)
	raw3, _ := json.Marshal(src3)
	sv3 := &operator{
		spec: OperatorSpec{
			Name: "凛御银灰S3", CharID: svash2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{svash2SourceKey: raw3},
		},
		cell: [2]float64{2, 2}, hp: 2000, skillActive: true,
	}
	_ = (svash2Handler{}).OnDeploy(sv3, &Spec{}, 0, nil)
	(svash2Handler{}).OnSkillActivate(sv3, 10.0, false, nil)
	dpStart := (svash2Handler{}).GenerateCost([]*operator{sv3}, 0.0, 10.0, &Spec{})
	if math.Abs(dpStart-9.0) > 1e-6 {
		t.Fatalf("expected S3 immediate +9 DP, got %.1f", dpStart)
	}
	dpOver48 := (svash2Handler{}).GenerateCost([]*operator{sv3}, 48.0, 58.0, &Spec{})
	if math.Abs(dpOver48-24.0) > 1e-6 {
		t.Fatalf("expected S3 +24 DP over 48s, got %.1f", dpOver48)
	}
	e3 := &enemy{spec: SpawnSpec{Name: "S3目标", HP: 10000, DEF: 0}, hp: 10000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1}
	(svash2Handler{}).PerformAttack(sv3, []*operator{sv3}, []*enemy{e3}, 1.0, 11.0, v)
	// ATK = 1100, 200% = 2200, with 30% Fragile applied before takeTyped -> 2200 * 1.3 = 2860.
	if math.Abs(e3.fragile.Ratio()-0.3) > 1e-6 || !e3.antiStealth {
		t.Fatalf("expected S3 30%% Fragile & anti-stealth, got fragile=%.2f antiStealth=%v", e3.fragile.Ratio(), e3.antiStealth)
	}
	if math.Abs(e3.hp-(10000-2860)) > 1.0 {
		t.Fatalf("expected S3 200%% ATK * 1.3 Fragile (2860) phys dmg, got hp=%.1f", e3.hp)
	}
}
