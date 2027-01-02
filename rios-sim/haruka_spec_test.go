package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestHarukaTalentsSkillsAndModule(t *testing.T) {
	// 1. Real gamedata audit: 0 gaps across S1/S2/S3 both without module and with uniequip_002_haruka.
	for _, mod := range []string{"", harukaModuleYID} {
		st := &OperatorStats{
			CharID: harukaCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "遥", 0, true, harukaClaimSpec); len(gaps) != 0 {
				t.Fatalf("haruka mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. Verify modY config + S2 1st vs 2nd cast (+40% ATK & infinite) + S2 heal splash (200% heal as Arts to <=3 enemies in r=1.7).
	stY := &OperatorStats{
		CharID: harukaCharID, Elite: 2, Level: 90, Potential: 6,
		Module: harukaModuleYID, ModuleLevel: 3,
	}
	src2, err := buildPluginSourceSpec(stY, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg2, err := parseHarukaConfig(src2)
	if err != nil {
		t.Fatalf("parseHarukaConfig(S2): %v", err)
	}
	if !cfg2.HasModuleY || cfg2.TraitMaxTarget != 2 || cfg2.TraitMaxTargetHeal != 2 || math.Abs(cfg2.T2HealScale-0.28) > 1e-6 || math.Abs(cfg2.T2ModSPProb-0.2) > 1e-6 {
		t.Fatalf("unexpected haruka modY config: %+v", cfg2)
	}
	raw2, _ := json.Marshal(src2)
	h2 := &operator{
		spec: OperatorSpec{
			Name: "遥", CharID: harukaCharID, ATK: 1000, MaxHP: 2000, AttackInterval: 1.6,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{harukaSourceKey: raw2},
		},
		cell: [2]float64{2, 2}, hp: 2000,
	}
	ally := &operator{spec: OperatorSpec{Name: "友方", MaxHP: 3000}, cell: [2]float64{3, 2}, hp: 1000}
	if err := (harukaHandler{}).OnDeploy(h2, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S2): %v", err)
	}

	// 1st cast of S2: no +40% ATK yet.
	h2.skillActive = true
	(harukaHandler{}).OnSkillActivate(h2, 1.0, false, nil)
	if atk1 := (harukaHandler{}).ModifyATK(h2, 1000); math.Abs(atk1-1000) > 1e-6 {
		t.Fatalf("expected S2 1st cast ATK=1000, got %.1f", atk1)
	}
	// 2nd cast of S2: +40% ATK & infinite timer.
	(harukaHandler{}).OnSkillActivate(h2, 30.0, false, nil)
	if atk2 := (harukaHandler{}).ModifyATK(h2, 1000); math.Abs(atk2-1400) > 1e-6 {
		t.Fatalf("expected S2 2nd cast ATK=1400, got %.1f", atk2)
	}
	if h2.skillTimer < 1e6 {
		t.Fatalf("expected S2 2nd cast infinite timer, got %.1f", h2.skillTimer)
	}

	// S2 heal -> 75% ATK = 1050 heal on ally -> 200% of heal (2100 Arts) to up to 3 enemies within r=1.7.
	e1 := &enemy{spec: SpawnSpec{Name: "怪1", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{3.5, 2}, deathTime: -1, rebornAt: -1}
	e2 := &enemy{spec: SpawnSpec{Name: "怪2", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{4.0, 2}, deathTime: -1, rebornAt: -1}
	eFar := &enemy{spec: SpawnSpec{Name: "远怪", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{6.0, 2}, deathTime: -1, rebornAt: -1}
	v := &Verdict{}
	(harukaHandler{}).PerformAttack(h2, []*operator{h2, ally}, []*enemy{e1, e2, eFar}, 1.0, 31.0, v)
	if math.Abs(ally.hp-(1000+1050)) > 1.0 {
		t.Fatalf("expected ally healed by 1050 to 2050, got %.1f", ally.hp)
	}
	if math.Abs(e1.hp-(10000-2100)) > 1.0 || math.Abs(e2.hp-(10000-2100)) > 1.0 || math.Abs(eFar.hp-10000) > 1.0 {
		t.Fatalf("expected S2 splash 2100 Arts on e1/e2 only, got e1=%.1f e2=%.1f eFar=%.1f", e1.hp, e2.hp, eFar.hp)
	}

	// 3. Verify S1 bubble transfer on pop + T1 30% Shelter + T2 28% ATK heal.
	src1, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	h1 := &operator{
		spec: OperatorSpec{
			Name: "遥S1", CharID: harukaCharID, ATK: 1000, MaxHP: 2000, AttackInterval: 1.6,
			Range:         [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}},
			CustomSources: map[string]json.RawMessage{harukaSourceKey: raw1},
		},
		cell: [2]float64{1, 2}, hp: 2000, skillActive: true,
	}
	allyA := &operator{spec: OperatorSpec{Name: "友A", MaxHP: 3000}, cell: [2]float64{3, 2}, hp: 2000}
	allyB := &operator{spec: OperatorSpec{Name: "友B", MaxHP: 3000}, cell: [2]float64{4, 2}, hp: 2500}
	_ = (harukaHandler{}).OnDeploy(h1, &Spec{}, 0, nil)
	(harukaHandler{}).Tick([]*operator{h1, allyA, allyB}, nil, 1.6, 1.6, &Spec{}, nil)
	rt1, _ := getOperatorState[HarukaRuntime](h1)
	if _, has := rt1.Bubbles[allyA]; !has {
		t.Fatalf("expected lowest-HP-ratio allyA to receive T1 bubble")
	}
	// allyA takes 1000 dmg -> 30% Shelter prevents 300 -> net 700 (hp=1300), pop starts; after 0.5s pops -> T2 heals 280 -> hp=1580, bubble transfers to allyB.
	allyA.takeWithMeta(1000, "PHYSICAL", nil, 0)
	(harukaHandler{}).Tick([]*operator{h1, allyA, allyB}, nil, 0.25, 1.85, &Spec{}, nil)
	if math.Abs(allyA.hp-1300) > 1.0 {
		t.Fatalf("expected T1 30%% Shelter -> allyA hp=1300, got %.1f", allyA.hp)
	}
	(harukaHandler{}).Tick([]*operator{h1, allyA, allyB}, nil, 0.30, 2.15, &Spec{}, nil)
	if math.Abs(allyA.hp-1580) > 1.0 {
		t.Fatalf("expected T2 28%% ATK pop heal (+280) -> allyA hp=1580, got %.1f", allyA.hp)
	}
	if _, hasB := rt1.Bubbles[allyB]; !hasB {
		t.Fatalf("expected S1 bubble pop to immediately transfer bubble to allyB")
	}

	// 4. Verify S3: BAT -0.6s, Shelter 2x (60%), Levitate 4s + 80% ATK/s Arts DoT on attacker.
	src3, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	h3 := &operator{
		spec: OperatorSpec{
			Name: "遥S3", CharID: harukaCharID, ATK: 1000, MaxHP: 2000, AttackInterval: 1.6,
			Range:         [][2]int{{2, 2}},
			CustomSources: map[string]json.RawMessage{harukaSourceKey: raw3},
		},
		cell: [2]float64{2, 2}, hp: 2000, skillActive: true,
	}
	_ = (harukaHandler{}).OnDeploy(h3, &Spec{}, 0, nil)
	if bat := (harukaHandler{}).ModifyBaseAttackTime(h3, 1.6); math.Abs(bat-1.0) > 1e-6 {
		t.Fatalf("expected S3 BAT 1.6-0.6=1.0, got %.2f", bat)
	}
	rt3, _ := getOperatorState[HarukaRuntime](h3)
	harukaAttachBubble(h3, rt3, h3)
	if dmg := h3.takeWithMeta(1000, "MAGIC", nil, 0); math.Abs(dmg-400) > 1e-6 {
		t.Fatalf("expected S3 60%% Shelter -> 400 dmg, got %.1f", dmg)
	}
	attacker := &enemy{spec: SpawnSpec{Name: "攻击怪", HP: 10000, RES: 0}, hp: 10000, position: [2]float64{2, 2}, deathTime: -1, rebornAt: -1}
	h3.takeHit(500, "PHYSICAL", nil, 0, attacker, true)
	if attacker.levitateTimer < 3.9 {
		t.Fatalf("expected S3 4s Levitate on attacker, got %.2f", attacker.levitateTimer)
	}
	(harukaHandler{}).Tick([]*operator{h3}, []*enemy{attacker}, 1.0, 6.0, &Spec{}, v)
	if math.Abs(attacker.hp-(10000-800)) > 1.0 {
		t.Fatalf("expected S3 80%% ATK/s (800) Arts DoT, got hp=%.1f", attacker.hp)
	}
}

func TestHarukaAllyDamageWindow(t *testing.T) {
	now := 10.
	owner := &operator{hp: 2000, skillActive: true, spec: OperatorSpec{CharID: harukaCharID, MaxHP: 2000, ATK: 1000}, sim: &simCtx{time: &now}}
	ally := &operator{hp: 800, spec: OperatorSpec{MaxHP: 2000}, deploySeq: 2}
	rt := &HarukaRuntime{Config: HarukaConfig{Slot: 3, T1DmgRes: .3, T1PopDelay: .5, S3ShelterScale: 2, S3LevitateDur: 4, T2HealScale: .25}, Bubbles: map[*operator]*harukaBubbleState{}, S3Dots: map[*enemy]*harukaS3DotState{}}
	setOperatorState(owner, rt)
	harukaAttachBubble(owner, rt, ally)
	a, b := &enemy{hp: 100}, &enemy{hp: 100}
	ally.shieldLayers = 1
	ally.takeHit(1000, "MAGIC", nil, 0, a, true)
	ally.takeHit(100, "TRUE", nil, 0, nil, false)
	if ally.hp != 700 || rt.Bubbles[ally].Popping || a.levitateTimer != 0 {
		t.Fatal("shield or allied loss armed bubble")
	}
	ally.takeHit(1000, "PHYSICAL", nil, 0, a, true)
	if ally.hp != 300 || a.levitateTimer != 4 || b.levitateTimer != 0 {
		t.Fatal("shelter or counter target", ally.hp)
	}
	now = 10.4
	ally.takeHit(100, "TRUE", nil, 0, b, true)
	if ally.hp != 200 || b.levitateTimer != 4 {
		t.Fatal("true damage or second counter")
	}
	ops := []*operator{owner, ally}
	(harukaHandler{}).Tick(ops, nil, gameLogicDT, now, &Spec{}, nil)
	if ally.hp != 200 {
		t.Fatal("early pop")
	}
	now = 10.5
	(harukaHandler{}).Tick(ops, nil, gameLogicDT, now, &Spec{}, nil)
	if ally.hp != 450 || ally.harukaBubbleOwner != nil {
		t.Fatal("pop deadline or cleanup", ally.hp)
	}
	harukaAttachBubble(owner, rt, ally)
	ally.deploySeq++
	if got := ally.takeWithMeta(100, "MAGIC", nil, 0); got != 100 {
		t.Fatal("stale protection", got)
	}
	harukaAttachBubble(owner, rt, ally)
	(harukaHandler{}).OnExit(owner, now, nil)
	if ally.harukaBubbleOwner != nil {
		t.Fatal("source left")
	}
}
