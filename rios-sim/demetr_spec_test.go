package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildDemetrSpec(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) OperatorSpec {
	t.Helper()
	chdirRepoRootForData(t)
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "贝洛内",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    demetrCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &modLevel
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatalf("buildOperatorOut failed: %v", err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("unexpected placeholders: %+v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal OperatorOut: %v", err)
	}
	var spec OperatorSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (demetrHandler{}).RemainingGaps(spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	return spec
}

func buildDemetrOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	spec := buildDemetrSpec(t, elite, level, pot, slot, skillLevel, mod, modLevel, pos, dir)
	op := &operator{
		spec: spec,
		hp:   spec.MaxHP,
		cell: [2]float64{float64(pos[0]), float64(pos[1])},
	}
	if err := (demetrHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestDemetrAudit(t *testing.T) {
	// E0: S1 only, no T1/T2, no module.
	e0 := buildDemetrOp(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 3}, "Right")
	r0, _ := getOperatorState[demetrRuntime](e0)
	if r0.t1Enabled || r0.t2Enabled || r0.s1AtkScale != 2.1 {
		t.Fatalf("unexpected E0 runtime: %+v", r0)
	}

	// E1 Pot1 & Pot5: T1 enabled, no T2.
	e1p1 := buildDemetrOp(t, 1, 80, 1, 2, 7, "", 0, [2]int{2, 3}, "Right")
	r1p1, _ := getOperatorState[demetrRuntime](e1p1)
	if !r1p1.t1Enabled || r1p1.t2Enabled || r1p1.t1DefPerStack != -0.05 || r1p1.t1MaxAddOn != 0.20 {
		t.Fatalf("unexpected E1 Pot1 runtime: %+v", r1p1)
	}
	e1p5 := buildDemetrOp(t, 1, 80, 5, 2, 7, "", 0, [2]int{2, 3}, "Right")
	r1p5, _ := getOperatorState[demetrRuntime](e1p5)
	if r1p5.t1MaxAddOn != 0.28 {
		t.Fatalf("unexpected E1 Pot5 max_add_on_scale: %g", r1p5.t1MaxAddOn)
	}

	// E2: all S1/S2/S3 x Lv1..10 x Module 0..3 (Pot1 and Pot5).
	wantDef := []float64{-0.07, -0.07, -0.07, -0.08}
	wantAddP1 := []float64{0.28, 0.28, 0.42, 0.42}
	wantAddP5 := []float64{0.36, 0.36, 0.50, 0.50}
	for slot := 1; slot <= 3; slot++ {
		for lv := 1; lv <= 10; lv++ {
			for m := 0; m <= 3; m++ {
				mod := ""
				if m > 0 {
					mod = demetrModule
				}
				o1 := buildDemetrOp(t, 2, 90, 1, slot, lv, mod, m, [2]int{2, 3}, "Right")
				r1, _ := getOperatorState[demetrRuntime](o1)
				if !r1.t1Enabled || !r1.t2Enabled ||
					r1.t1DefPerStack != wantDef[m] ||
					r1.t1MaxStacks != 5 || r1.t1S2MaxStacks != 8 ||
					r1.t1DefDuration != 10.0 ||
					r1.t1MaxAddOn != wantAddP1[m] ||
					r1.t2InitProb != 0.8 || r1.t2DecProb != 0.02 || r1.t2TrigCnt != 20 {
					t.Fatalf("slot=%d lv=%d mod=%d pot=1: unexpected runtime %+v", slot, lv, m, r1)
				}
				if m > 0 && (o1.spec.HPAttackSpeed == nil || o1.spec.HPAttackSpeed.Bonus != 10 || o1.spec.HPAttackSpeed.AboveRatio != 0.5) {
					t.Fatalf("slot=%d lv=%d mod=%d: missing HPAttackSpeed %+v", slot, lv, m, o1.spec.HPAttackSpeed)
				}
				if m == 0 && o1.spec.HPAttackSpeed != nil {
					t.Fatalf("slot=%d lv=%d mod=0: unexpected HPAttackSpeed %+v", slot, lv, o1.spec.HPAttackSpeed)
				}
				if lv == 10 {
					o5 := buildDemetrOp(t, 2, 90, 5, slot, lv, mod, m, [2]int{2, 3}, "Right")
					r5, _ := getOperatorState[demetrRuntime](o5)
					if r5.t1MaxAddOn != wantAddP5[m] {
						t.Fatalf("slot=%d mod=%d pot=5: got max_add_on=%g want %g", slot, m, r5.t1MaxAddOn, wantAddP5[m])
					}
				}
			}
		}
	}

	// Negative controls: missing source and unrecognized module key must produce gaps.
	if gaps := (demetrHandler{}).RemainingGaps(OperatorSpec{Name: "贝洛内", CharID: demetrCharID}, 0); len(gaps) == 0 {
		t.Fatal("expected gap for missing custom source")
	}
	badSpec := buildDemetrSpec(t, 2, 90, 1, 1, 10, demetrModule, 3, [2]int{2, 3}, "Right")
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](badSpec, demetrSourceKey)
	src.ModuleTraitOverride = json.RawMessage(`{"blackboard":[{"key":"attack_speed","value":10},{"key":"hp_ratio","value":0.5},{"key":"unexpected_key","value":1}]}`)
	raw, _ := json.Marshal(src)
	badSpec.CustomSources[demetrSourceKey] = raw
	if gaps := (demetrHandler{}).RemainingGaps(badSpec, 0); len(gaps) == 0 {
		t.Fatal("expected gap for unrecognized module trait key")
	}
}

func TestDemetrProduction(t *testing.T) {
	chdirRepoRootForData(t)
	for slot := 1; slot <= 3; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":     demetrCharID,
					"name":       "贝洛内",
					"elite":      2,
					"level":      90,
					"potential":  1,
					"trust":      100,
					"skillLevel": 7,
					"mastery": map[string]int{
						"skchr_demetr_1": 3,
						"skchr_demetr_2": 3,
						"skchr_demetr_3": 3,
					},
				}
				entry["module"] = demetrBadge
				if level > 0 {
					entry["module"] = demetrModule
				}
				entry["moduleLevel"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"贝洛内","position":[2,3],"direction":"Right","time":10,"skill":%d,"auto_skill":true}]}`, slot)
				built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
					Plan:        json.RawMessage(plan),
					Roster:      roster,
					AllowSkills: true,
				})
				if err != nil {
					t.Fatalf("BuildSpecFull failed: %v", err)
				}
				raw, err := json.Marshal(built.Spec)
				if err != nil {
					t.Fatalf("marshal spec: %v", err)
				}
				var spec Spec
				if err := json.Unmarshal(raw, &spec); err != nil {
					t.Fatalf("unmarshal spec: %v", err)
				}
				if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
					t.Fatalf("unexpected specMechanismGaps: %+v", gaps)
				}
				if len(spec.Operators) == 0 || len(spec.Operators[0].Placeholders) != 0 {
					t.Fatalf("unexpected operator placeholders: %+v", spec.Operators)
				}
				v, err := runSim(&spec)
				if err != nil {
					t.Fatalf("runSim failed: %v", err)
				}
				if v.DamageDealt <= 0 {
					t.Fatalf("expected positive damage dealt, got %g", v.DamageDealt)
				}
			})
		}
	}
}

func makeDemetrSandboxSpec(op OperatorSpec, enemies []SpawnSpec, maxTime float64, seed uint64) *Spec {
	op.RNGSeed = seed
	return &Spec{
		FPS:        30,
		MaxTime:    maxTime,
		Life:       10,
		CostInit:   99,
		CostMax:    99,
		CostTime:   1,
		SpeedScale: 1,
		Operators:  []OperatorSpec{op},
		Deploys: []DeploySpec{{
			Time:      0,
			Index:     0,
			CharID:    op.CharID,
			Cost:      0,
			AutoSkill: true,
		}},
		Spawns: enemies,
	}
}

func makeStaticEnemy(name string, hp, atk, def float64, dmgType, levelType string, pos [2]float64, interval float64) SpawnSpec {
	return SpawnSpec{
		Time:       0,
		Name:       name,
		EnemyID:    "test_" + name,
		HP:         hp,
		ATK:        atk,
		DEF:        def,
		RES:        0,
		LevelType:  levelType,
		MoveSpeed:  0.5,
		Interval:   interval,
		DamageType: dmgType,
		ApplyWay:   "MELEE",
		LifeCost:   1,
		Static:     true,
		Legs:       []LegSpec{{Kind: "static", Points: [][2]float64{pos}}},
	}
}

func TestDemetrTalent1DefDebuffAndLowHP(t *testing.T) {
	// Compare E2 Mod0 vs E2 Mod3 vs E0 against a high-DEF, high-HP dummy.
	// Mod3 has -8% DEF/stack (up to -40% at 5 stacks) and +42% low-HP damage vs Mod0 -7%/+28% vs E0 0%/0%.
	run := func(elite, level int, mod string, modLv int) float64 {
		op := buildDemetrSpec(t, elite, level, 1, 1, 10, mod, modLv, [2]int{2, 2}, "Right")
		// Disable S1 auto-trigger by setting high SPCost so we isolate pure auto-attack T1 behavior.
		op.Skill = nil
		op.Active = nil
		enemy := makeStaticEnemy("armored", 20000, 0, 600, "PHYSICAL", "NORMAL", [2]float64{3, 2}, 99)
		spec := makeDemetrSandboxSpec(op, []SpawnSpec{enemy}, 12.0, 42)
		v, err := runSim(spec)
		if err != nil {
			t.Fatalf("runSim failed: %v", err)
		}
		return v.DamageDealt
	}
	dmgE0 := run(0, 50, "", 0)
	dmgMod0 := run(2, 90, "", 0)
	dmgMod3 := run(2, 90, demetrModule, 3)
	if !(dmgMod3 > dmgMod0 && dmgMod0 > dmgE0) {
		t.Fatalf("expected dmgMod3 (%g) > dmgMod0 (%g) > dmgE0 (%g)", dmgMod3, dmgMod0, dmgE0)
	}

	// Direct unit check on T1 low-HP interpolation and DEF debuff stacking + expiry.
	op := buildDemetrOp(t, 2, 90, 5, 1, 10, demetrModule, 3, [2]int{2, 2}, "Right")
	r, _ := getOperatorState[demetrRuntime](op)
	e := &enemy{index: 7, hp: 1000, spec: SpawnSpec{HP: 1000, DEF: 500}}
	if got := r.t1LowHPMultiplier(e); math.Abs(got-1.0) > 1e-9 {
		t.Fatalf("100%% HP mult = %g, want 1.0", got)
	}
	e.hp = 600 // halfway between 1.0 and 0.2 -> +0.25 (Pot5 Mod3 max=0.50)
	if got := r.t1LowHPMultiplier(e); math.Abs(got-1.25) > 1e-9 {
		t.Fatalf("60%% HP mult = %g, want 1.25", got)
	}
	e.hp = 100 // <= 20% -> +0.50
	if got := r.t1LowHPMultiplier(e); math.Abs(got-1.50) > 1e-9 {
		t.Fatalf("10%% HP mult = %g, want 1.50", got)
	}
	for i := 0; i < 7; i++ {
		r.applyT1Debuff(op, e, 1.0)
	}
	mul, flat := (demetrHandler{}).EnemyDefModifierFor(op, e.index)
	if math.Abs(mul-(-0.40)) > 1e-9 || flat != 0 {
		t.Fatalf("5-stack Mod3 DEF debuff = (%g, %g), want (-0.40, 0)", mul, flat)
	}
	// After 10s expiry, debuff clears.
	now := 11.1
	op.sim = &simCtx{time: &now}
	mul, _ = (demetrHandler{}).EnemyDefModifierFor(op, e.index)
	if mul != 0 {
		t.Fatalf("expired DEF debuff = %g, want 0", mul)
	}
}

func TestDemetrTalent2DodgeDecayAndDeterminism(t *testing.T) {
	// 1. E0/E1 consumes 0 probRNG draws on physical attacks.
	opE1 := buildDemetrSpec(t, 1, 80, 1, 1, 7, "", 0, [2]int{2, 2}, "Right")
	opE1.MaxHP = 100000
	attacker := makeStaticEnemy("hitter", 50000, 300, 0, "PHYSICAL", "NORMAL", [2]float64{2, 2}, 0.5)
	vE1, err := runSim(makeDemetrSandboxSpec(opE1, []SpawnSpec{attacker}, 5.0, 12345))
	if err != nil {
		t.Fatalf("E1 runSim failed: %v", err)
	}
	for _, ev := range vE1.Events {
		if ev.Kind == "talent_dodge" {
			t.Fatalf("unexpected talent_dodge at E1: %+v", ev)
		}
	}

	// 2. E2 TRUE damage consumes 0 probRNG draws (never dodged).
	opE2True := buildDemetrSpec(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opE2True.MaxHP = 100000
	trueAttacker := makeStaticEnemy("true_hitter", 50000, 100, 0, "TRUE", "NORMAL", [2]float64{2, 2}, 0.5)
	vTrue, err := runSim(makeDemetrSandboxSpec(opE2True, []SpawnSpec{trueAttacker}, 5.0, 12345))
	if err != nil {
		t.Fatalf("E2 TRUE runSim failed: %v", err)
	}
	for _, ev := range vTrue.Events {
		if ev.Kind == "talent_dodge" {
			t.Fatalf("TRUE damage must not trigger talent_dodge: %+v", ev)
		}
	}

	// 3. E2 PHYSICAL & MAGIC dodge is deterministic for same seed and decays from 80% -> 40% over 20s.
	opE2 := buildDemetrSpec(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opE2.MaxHP = 100000
	opE2.Skill = nil
	opE2.Active = nil
	physAttacker := makeStaticEnemy("phys_hitter", 999999, 200, 0, "PHYSICAL", "NORMAL", [2]float64{2, 2}, 0.5)
	vA, err := runSim(makeDemetrSandboxSpec(opE2, []SpawnSpec{physAttacker}, 30.0, 7777))
	if err != nil {
		t.Fatalf("E2 phys runSim A failed: %v", err)
	}
	vB, err := runSim(makeDemetrSandboxSpec(opE2, []SpawnSpec{physAttacker}, 30.0, 7777))
	if err != nil {
		t.Fatalf("E2 phys runSim B failed: %v", err)
	}
	if len(vA.Events) != len(vB.Events) || vA.DamageDealt != vB.DamageDealt {
		t.Fatalf("non-deterministic probRNG output between identical seeds")
	}
	earlyDodges, lateDodges := 0, 0
	for _, ev := range vA.Events {
		if ev.Kind == "talent_dodge" {
			if ev.T < 10.0 {
				earlyDodges++
			} else if ev.T >= 20.0 {
				lateDodges++
			}
		}
	}
	if earlyDodges == 0 || lateDodges == 0 {
		t.Fatalf("expected dodges both early (%d) and late (%d)", earlyDodges, lateDodges)
	}
	if earlyDodges <= lateDodges {
		t.Fatalf("expected early dodge count (%d, ~70-80%%) > late dodge count (%d, ~40%%)", earlyDodges, lateDodges)
	}

	// Exact unit check on t2DodgeProb formula.
	u := buildDemetrOp(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	r, _ := getOperatorState[demetrRuntime](u)
	r.deployTime = 5.0
	if math.Abs(r.t2DodgeProb(5.0)-0.80) > 1e-9 ||
		math.Abs(r.t2DodgeProb(15.0)-0.60) > 1e-9 ||
		math.Abs(r.t2DodgeProb(25.0)-0.40) > 1e-9 ||
		math.Abs(r.t2DodgeProb(100.0)-0.40) > 1e-9 {
		t.Fatalf("unexpected T2 dodge decay curve: t=0:%g t=10:%g t=20:%g t=95:%g",
			r.t2DodgeProb(5.0), r.t2DodgeProb(15.0), r.t2DodgeProb(25.0), r.t2DodgeProb(100.0))
	}
}

func TestDemetrS1PowerStrike(t *testing.T) {
	// Compare E2 M3 with S1 vs no-skill over 4 attacks (~3.5s):
	// After 3 attacks (SP=3), the 4th attack fires S1 (2 hits x 250% ATK = 500% ATK instead of 100%).
	opWithS1 := buildDemetrSpec(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opNoSkill := buildDemetrSpec(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opNoSkill.Skill = nil
	opNoSkill.Active = nil

	dummy := makeStaticEnemy("dummy", 50000, 0, 200, "PHYSICAL", "NORMAL", [2]float64{3, 2}, 99)
	vS1, err := runSim(makeDemetrSandboxSpec(opWithS1, []SpawnSpec{dummy}, 4.0, 1))
	if err != nil {
		t.Fatalf("S1 runSim failed: %v", err)
	}
	vNo, err := runSim(makeDemetrSandboxSpec(opNoSkill, []SpawnSpec{dummy}, 4.0, 1))
	if err != nil {
		t.Fatalf("NoSkill runSim failed: %v", err)
	}
	if vS1.DamageDealt <= vNo.DamageDealt*1.5 {
		t.Fatalf("expected S1 2-hit 250%% power strike (%g) >> normal attacks (%g)", vS1.DamageDealt, vNo.DamageDealt)
	}
}

func TestDemetrS2MultiTargetAndMaxStackSluggish(t *testing.T) {
	op := buildDemetrSpec(t, 2, 90, 1, 2, 10, demetrModule, 3, [2]int{2, 2}, "Right")
	if op.Active == nil || op.Active.TargetRange == nil || len(op.Active.TargetRange.Cells) != 8 {
		t.Fatalf("expected S2 3-13 TargetRange with 8 cells, got %+v", op.Active)
	}
	op.Skill.AutoTrigger = true
	// Start with full SP so S2 activates immediately.
	op.Skill.InitSP = op.Skill.SPCost

	// 3 enemies inside S2's 3-13 range: (3,2), (4,2), (5,2) -> all 3 should be hit simultaneously.
	e1 := makeStaticEnemy("m1", 50000, 0, 500, "PHYSICAL", "NORMAL", [2]float64{3, 2}, 99)
	e2 := makeStaticEnemy("m2", 50000, 0, 500, "PHYSICAL", "NORMAL", [2]float64{4, 2}, 99)
	e3 := makeStaticEnemy("m3", 50000, 0, 500, "PHYSICAL", "NORMAL", [2]float64{5, 2}, 99)
	v3, err := runSim(makeDemetrSandboxSpec(op, []SpawnSpec{e1, e2, e3}, 5.0, 1))
	if err != nil {
		t.Fatalf("S2 3-target runSim failed: %v", err)
	}
	v1, err := runSim(makeDemetrSandboxSpec(op, []SpawnSpec{e1}, 5.0, 1))
	if err != nil {
		t.Fatalf("S2 1-target runSim failed: %v", err)
	}
	if v3.DamageDealt < v1.DamageDealt*2.8 {
		t.Fatalf("expected S2 3-target damage (%g) ~= 3x 1-target (%g)", v3.DamageDealt, v1.DamageDealt)
	}

	// Unit check: S2 raises T1 DEF debuff cap from 5 to 8 and applies sluggish at 8 stacks.
	u := buildDemetrOp(t, 2, 90, 1, 2, 10, demetrModule, 3, [2]int{2, 2}, "Right")
	u.skillActive = true
	r, _ := getOperatorState[demetrRuntime](u)
	target := &enemy{index: 1, hp: 10000, spec: SpawnSpec{HP: 10000, DEF: 1000}}
	for i := 0; i < 8; i++ {
		r.applyT1Debuff(u, target, 1.0)
	}
	mul, _ := (demetrHandler{}).EnemyDefModifierFor(u, target.index)
	if math.Abs(mul-(-0.64)) > 1e-9 {
		t.Fatalf("S2 8-stack Mod3 DEF debuff = %g, want -0.64", mul)
	}
	if target.sluggishTimer <= 0 {
		t.Fatalf("expected S2 8-stack to apply sluggish, got sluggishTimer=%g", target.sluggishTimer)
	}
}

func TestDemetrS3DashCritRetargetFatalAndReturn(t *testing.T) {
	// 1. S3 immediate dash to ground enemy + crit + return to origin on skill end.
	op := buildDemetrSpec(t, 2, 90, 1, 3, 10, demetrModule, 3, [2]int{1, 2}, "Right")
	op.Skill.AutoTrigger = true
	op.Skill.InitSP = op.Skill.SPCost
	op.Skill.Duration = 4.0 // shorten for test so we observe full S3 cycle + return

	// Enemy at (3, 2): outside 1-1 base range [(1,2),(2,2)], inside S3 search radius (dist=2.0).
	target := makeStaticEnemy("boss_dummy", 50000, 0, 300, "PHYSICAL", "BOSS", [2]float64{3, 2}, 99)
	spec := makeDemetrSandboxSpec(op, []SpawnSpec{target}, 6.0, 999)
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("S3 dash runSim failed: %v", err)
	}
	relocatedToEnemy, returnedToOrigin := false, false
	for _, ev := range v.Events {
		if ev.Kind == "operator_relocate" {
			if ev.Who == "贝洛内 -> (3,2)" {
				relocatedToEnemy = true
			}
			if ev.Who == "贝洛内 -> (1,2)" {
				returnedToOrigin = true
			}
		}
	}
	if !relocatedToEnemy || !returnedToOrigin {
		t.Fatalf("expected S3 dash to (3,2) and return to (1,2), got events=%+v", v.Events)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive S3 damage after dashing to enemy, got %g", v.DamageDealt)
	}

	// 2. S3 bond ("牵绊") blocks another operator from deploying onto origin tile (1,2) while S3 is active.
	opBond := buildDemetrSpec(t, 2, 90, 1, 3, 10, "", 0, [2]int{1, 2}, "Right")
	opBond.Skill.AutoTrigger = true
	opBond.Skill.InitSP = opBond.Skill.SPCost
	otherOp := OperatorSpec{
		Name: "阻挡测试员", CharID: "char_test_other",
		MaxHP: 2000, ATK: 300, DEF: 200, AttackInterval: 1.0,
		DamageType: "PHYSICAL", BlockCnt: 1, Cell: [2]int{1, 2}, Range: [][2]int{{1, 2}},
	}
	specBond := makeDemetrSandboxSpec(opBond, []SpawnSpec{target}, 5.0, 999)
	specBond.Operators = append(specBond.Operators, otherOp)
	specBond.Deploys = append(specBond.Deploys, DeploySpec{Time: 1.0, Index: 1, CharID: otherOp.CharID, Cost: 0})
	vBond, err := runSim(specBond)
	if err != nil {
		t.Fatalf("S3 bond runSim failed: %v", err)
	}
	if len(vBond.DeployRejected) == 0 {
		t.Fatalf("expected deploy onto S3 bond origin (1,2) to be rejected")
	}

	// 3. S3 fatal damage prevention: survives, ends S3, and returns to origin.
	opFatal := buildDemetrSpec(t, 2, 90, 1, 3, 10, "", 0, [2]int{1, 2}, "Right")
	opFatal.Skill.AutoTrigger = true
	opFatal.Skill.InitSP = opFatal.Skill.SPCost
	// TRUE damage 99999 guarantees lethal hit (bypasses T2 dodge).
	lethalBoss := makeStaticEnemy("lethal_boss", 50000, 99999, 0, "TRUE", "BOSS", [2]float64{3, 2}, 1.0)
	vFatal, err := runSim(makeDemetrSandboxSpec(opFatal, []SpawnSpec{lethalBoss}, 4.0, 42))
	if err != nil {
		t.Fatalf("S3 fatal runSim failed: %v", err)
	}
	sawFatalEnd, sawReturn, sawDeath := false, false, false
	for _, ev := range vFatal.Events {
		switch ev.Kind {
		case "demetr_s3_fatal_end":
			sawFatalEnd = true
		case "operator_relocate":
			if ev.Who == "贝洛内 -> (1,2)" {
				sawReturn = true
			}
		case "death":
			if ev.Who == "贝洛内" {
				sawDeath = true
			}
		}
	}
	if !sawFatalEnd || !sawReturn || sawDeath {
		t.Fatalf("expected fatal interception + return without death (fatal=%v return=%v death=%v), events=%+v",
			sawFatalEnd, sawReturn, sawDeath, vFatal.Events)
	}

	// 4. S3 Elite/Boss kill retargeting + 1s idle retargeting.
	opRetarget := buildDemetrSpec(t, 2, 90, 1, 3, 10, demetrModule, 3, [2]int{1, 2}, "Right")
	opRetarget.Skill.AutoTrigger = true
	opRetarget.Skill.InitSP = opRetarget.Skill.SPCost
	elite1 := makeStaticEnemy("elite_1", 1000, 0, 0, "PHYSICAL", "ELITE", [2]float64{3, 2}, 99)
	elite2 := makeStaticEnemy("elite_2", 10000, 0, 0, "PHYSICAL", "ELITE", [2]float64{5, 2}, 99)
	elite2.Time = 2.0 // arrives outside (3,2)'s 1-1 range -> requires S3 idle retarget + dash to (5,2)
	vRet, err := runSim(makeDemetrSandboxSpec(opRetarget, []SpawnSpec{elite1, elite2}, 8.0, 55))
	if err != nil {
		t.Fatalf("S3 retarget runSim failed: %v", err)
	}
	moved1, moved2 := false, false
	for _, ev := range vRet.Events {
		if ev.Kind == "operator_relocate" {
			if ev.Who == "贝洛内 -> (3,2)" {
				moved1 = true
			}
			if ev.Who == "贝洛内 -> (5,2)" {
				moved2 = true
			}
		}
	}
	if !moved1 || !moved2 {
		t.Fatalf("expected S3 to dash to (3,2) then retarget to (5,2), events=%+v", vRet.Events)
	}
}
