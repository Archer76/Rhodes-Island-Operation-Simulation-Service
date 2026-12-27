package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestPhatm2TalentsSkillsAndModule(t *testing.T) {
	// 1. Real gamedata audit: 0 gaps across S1/S2/S3 both without module and with uniequip_002_phatm2.
	for _, mod := range []string{"", phatm2ModuleXID} {
		st := &OperatorStats{
			CharID: phatm2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "酒神", 0, true, phatm2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("phatm2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. Verify modX config + S1 (2-hit 150% ATK Arts + 3s Bind + 1.8x Nervous Impairment + 1.18x vs ELITE).
	stX := &OperatorStats{
		CharID: phatm2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: phatm2ModuleXID, ModuleLevel: 3,
	}
	src1, err := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S1): %v", err)
	}
	cfg1, err := parsePhatm2Config(src1)
	if err != nil {
		t.Fatalf("parsePhatm2Config(S1): %v", err)
	}
	if !cfg1.HasModuleX || math.Abs(cfg1.ModEliteBossEPScale-1.18) > 1e-6 || math.Abs(cfg1.T1DirectEPRatio-0.33) > 1e-6 || math.Abs(cfg1.T2BurstASPDDelta-(-24.0)) > 1e-6 || math.Abs(cfg1.T2AttackTriggerEP-90.0) > 1e-6 {
		t.Fatalf("unexpected phatm2 modX config: %+v", cfg1)
	}
	raw1, _ := json.Marshal(src1)
	p1 := &operator{
		spec: OperatorSpec{
			Name: "酒神S1", CharID: phatm2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{phatm2SourceKey: raw1},
		},
		cell: [2]float64{2, 2}, hp: 2000,
	}
	_ = (phatm2Handler{}).OnDeploy(p1, &Spec{}, 0, nil)
	(phatm2Handler{}).OnSkillActivate(p1, 1.0, false, nil)
	eElite := &enemy{
		spec: SpawnSpec{Name: "精英怪", HP: 10000, RES: 0, LevelType: "ELITE"},
		hp:   10000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1,
	}
	eNear := &enemy{
		spec: SpawnSpec{Name: "溅射怪", HP: 10000, RES: 0, LevelType: "NORMAL"},
		hp:   10000, position: [2]float64{4.0, 2}, deathTime: -1, rebornAt: -1,
	}
	v := &Verdict{}
	(phatm2Handler{}).PerformAttack(p1, []*operator{p1}, []*enemy{eElite, eNear}, 1.0, 1.0, v)
	// 2 hits * 1500 = 3000 Arts dmg + 6000 Sanity burst direct damage = 9000 total -> hp=1000
	if math.Abs(eElite.hp-(10000-9000)) > 1.0 {
		t.Fatalf("expected S1 2-hit 3000 Arts + 6000 Sanity burst = 9000 dmg -> hp=1000, got hp=%.1f", eElite.hp)
	}
	if eElite.bindTimer < 2.9 {
		t.Fatalf("expected S1 3s Bind, got %.2f", eElite.bindTimer)
	}
	// eElite receives T1 direct (330) + splash (230) = 560 * 1.18 (modX ELITE) * 1.8 (S1 Bind) = 1189.44 -> triggers Sanity burst!
	if !eElite.elemBursts[elemSanity].active {
		t.Fatalf("expected eElite to trigger Nervous Impairment burst from 1.8x Bind * 1.18x modX")
	}
	// eNear (dist=1.0 <= 1.3) receives T1 splash 230 EP -> remaining 770.
	if eNear.element == nil || math.Abs(eNear.element.ep[elemSanity]-(1000-230)) > 1.0 {
		t.Fatalf("expected eNear T1 splash 230 EP -> 770, got %.1f", eNear.element.ep[elemSanity])
	}

	// T2: eElite in Sanity burst suffers -24 ASPD; eNear attacking inside range takes 90 Nervous Impairment.
	(phatm2Handler{}).Tick([]*operator{p1}, []*enemy{eElite, eNear}, 0.1, 1.1, &Spec{}, v)
	if math.Abs(eElite.dminonAspdDown-24.0) > 1e-6 {
		t.Fatalf("expected T2 burst ASPD -24, got %.1f", eElite.dminonAspdDown)
	}
	eNear.position = [2]float64{3, 2}
	eNear.hits = 1
	(phatm2Handler{}).Tick([]*operator{p1}, []*enemy{eElite, eNear}, 0.1, 1.2, &Spec{}, v)
	if math.Abs(eNear.element.ep[elemSanity]-(770-90)) > 1.0 {
		t.Fatalf("expected T2 attack-in-range 90 EP -> 680, got %.1f", eNear.element.ep[elemSanity])
	}

	// 3. Verify S2 summon lure: 0.5s interval -> 6s Sluggish + 150% ATK Arts (1500) + 25% ATK EP (250).
	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	raw2, _ := json.Marshal(src2)
	p2 := &operator{
		spec: OperatorSpec{
			Name: "酒神S2", CharID: phatm2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{phatm2SourceKey: raw2},
		},
		cell: [2]float64{2, 2}, hp: 2000, skillActive: true,
	}
	_ = (phatm2Handler{}).OnDeploy(p2, &Spec{}, 0, nil)
	e2 := &enemy{spec: SpawnSpec{Name: "S2目标", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1}
	h := phatm2Handler{}
	h.Tick([]*operator{p2}, []*enemy{e2}, 0.5, 1.0, &Spec{}, v)
	if e2.hp != 10000 || e2.element != nil {
		t.Fatal("activation alone deployed a lure")
	}
	cost := 5.0
	ctx := &EntityDeployContext{Cost: &cost, T: 1.4, Verdict: v}
	if handled, err := h.OnEntityDeploy(ctx, p2, EntityDeploySpec{Position: [2]int{3, 2}}); err != nil || !handled || cost != 0 {
		t.Fatal(handled, err, cost)
	}
	p2.auraAtkPct = 1
	h.Tick([]*operator{p2}, []*enemy{e2}, 0.1, 1.5, &Spec{}, v)
	h.Tick([]*operator{p2}, []*enemy{e2}, 0.5, 2.0, &Spec{}, v)
	if e2.sluggishTimer < 5.9 {
		t.Fatalf("expected S2 lure 6s Sluggish, got %.2f", e2.sluggishTimer)
	}
	if math.Abs(e2.hp-(10000-1500)) > 1.0 {
		t.Fatalf("expected S2 lure 1500 Arts dmg, got hp=%.1f", e2.hp)
	}
	if e2.element == nil || math.Abs(e2.element.ep[elemSanity]-(1000-250)) > 1.0 {
		t.Fatalf("expected S2 lure 250 EP -> 750, got %.1f", e2.element.ep[elemSanity])
	}

	// 4. Verify S3: 10% ATK/s Nervous Impairment DoT until burst + burst cooldown recovery +50%.
	src3, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	p3 := &operator{
		spec: OperatorSpec{
			Name: "酒神S3", CharID: phatm2CharID, ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{phatm2SourceKey: raw3},
		},
		cell: [2]float64{2, 2}, hp: 2000, skillActive: true,
	}
	_ = (phatm2Handler{}).OnDeploy(p3, &Spec{}, 0, nil)
	e3 := &enemy{spec: SpawnSpec{Name: "S3目标", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1}
	(phatm2Handler{}).OnHitEnemy(p3, e3, 1000, 3.0, []*enemy{e3}, v)
	epBefore := e3.element.ep[elemSanity]
	(phatm2Handler{}).Tick([]*operator{p3}, []*enemy{e3}, 1.0, 4.0, &Spec{}, v)
	if math.Abs(e3.element.ep[elemSanity]-(epBefore-100)) > 1.0 {
		t.Fatalf("expected S3 10%% ATK/s (100) EP DoT, before=%.1f after=%.1f", epBefore, e3.element.ep[elemSanity])
	}
	// Burst cooldown recovery +50%: cool=10.0, after dt=2.0 extra recovery=1.0 -> cool=9.0.
	e3.element.cool[elemSanity] = 10.0
	(phatm2Handler{}).Tick([]*operator{p3}, []*enemy{e3}, 2.0, 6.0, &Spec{}, v)
	if math.Abs(e3.element.cool[elemSanity]-9.0) > 1e-6 {
		t.Fatalf("expected S3 +50%% burst cooldown recovery (10 -> 9 over 2s), got %.2f", e3.element.cool[elemSanity])
	}
}
