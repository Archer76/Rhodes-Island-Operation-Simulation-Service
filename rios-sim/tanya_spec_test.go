package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func tanyaFixture(t *testing.T, elite, level, pot, slot, skillLvl int, mod string, modLvl int) (*operator, *TanyaRuntime, *simCtx) {
	t.Helper()
	st := &OperatorStats{
		CharID:      tanyaCharID,
		Elite:       elite,
		Level:       level,
		Potential:   pot,
		Module:      mod,
		ModuleLevel: modLvl,
	}
	row := DeployRow{
		Skill:     slot,
		Position:  [2]int{2, 2},
		Direction: "Right",
	}
	src, err := buildPluginSourceSpec(st, row, skillLvl)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	raw, err := json.Marshal(src)
	if err != nil {
		t.Fatalf("marshal src: %v", err)
	}
	ctx := &simCtx{time: new(float64), verdict: &Verdict{}, spec: &Spec{}}
	op := &operator{
		hp:   3000,
		cell: [2]float64{2, 2},
		sim:  ctx,
		spec: OperatorSpec{
			CharID:        tanyaCharID,
			Name:          "裂响",
			ATK:           600,
			DEF:           500,
			MaxHP:         3000,
			BlockCnt:      3,
			DamageType:    "PHYSICAL",
			CustomSources: map[string]json.RawMessage{tanyaSourceKey: raw},
		},
	}
	if err := (tanyaHandler{}).OnDeploy(op, ctx.spec, 0, ctx.verdict); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	rt, ok := getOperatorState[TanyaRuntime](op)
	if !ok {
		t.Fatalf("missing TanyaRuntime after OnDeploy")
	}
	return op, rt, ctx
}

func TestTanyaProductionAllCombos(t *testing.T) {
	for _, mod := range []string{"", tanyaModuleXID} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 2; slot++ {
				name := fmt.Sprintf("nomod_S%d", slot)
				if mod != "" {
					name = fmt.Sprintf("%s_lv%d_S%d", mod, ml, slot)
				}
				t.Run(name, func(t *testing.T) {
					entry := map[string]any{
						"charId":       tanyaCharID,
						"name":         "裂响",
						"elite":        2,
						"level":        80,
						"potential":    6,
						"mainSkillLvl": 7,
					}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"裂响","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
					built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true})
					if err != nil {
						t.Fatalf("BuildSpecFull: %v", err)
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
						t.Fatalf("unexpected gaps: %+v", gaps)
					}
					if len(spec.Operators[0].Placeholders) != 0 {
						t.Fatalf("unexpected placeholders: %+v", spec.Operators[0].Placeholders)
					}
					if slot == 2 {
						sk := spec.Operators[0].Skill
						if sk == nil || sk.Infinite || sk.Duration != 0 {
							t.Fatalf("S2 must be instant (Infinite=false, Duration=0), got %+v", sk)
						}
						if act := spec.Operators[0].Active; act != nil && math.Abs(act.DEF-spec.Operators[0].DEF) > 1e-6 {
							t.Fatalf("S2 static profile DEF should equal base DEF %.2f, got %.2f", spec.Operators[0].DEF, act.DEF)
						}
					}
					v, err := runSim(&spec)
					if err != nil || v == nil {
						t.Fatalf("runSim failed: %v", err)
					}
					used := false
					for _, ev := range v.Events {
						if ev.Kind == "skill" && ev.Who == "裂响" {
							used = true
							break
						}
					}
					if !used {
						t.Fatalf("expected skill activation event, rejected=%v", v.DeployRejected)
					}
				})
			}
		}
	}
}

func TestTanyaT1ElementResistanceAndModules(t *testing.T) {
	cases := []struct {
		name           string
		elite          int
		level          int
		pot            int
		mod            string
		modLvl         int
		wantFireLoss   float64
		wantWaterLoss  float64
		wantModEpScale float64
	}{
		{"E0_NoT1", 0, 50, 1, "", 0, 100.0, 100.0, 1.0},
		{"E1_Pot1", 1, 50, 1, "", 0, 95.0, 90.0, 1.0},
		{"E1_Pot5", 1, 50, 5, "", 0, 93.0, 86.0, 1.0},
		{"E2_Pot1", 2, 80, 1, "", 0, 90.0, 80.0, 1.0},
		{"E2_Pot5", 2, 80, 5, "", 0, 88.0, 76.0, 1.0},
		{"ModLv1_Pot1", 2, 80, 1, tanyaModuleXID, 1, 90.0, 80.0, 1.15},
		{"ModLv2_Pot1", 2, 80, 1, tanyaModuleXID, 2, 87.0, 72.0, 1.15},
		{"ModLv2_Pot5", 2, 80, 5, tanyaModuleXID, 2, 85.0, 68.0, 1.15},
		{"ModLv3_Pot1", 2, 80, 1, tanyaModuleXID, 3, 87.0, 69.0, 1.15},
		{"ModLv3_Pot5", 2, 80, 5, tanyaModuleXID, 3, 85.0, 65.0, 1.15},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, rt, _ := tanyaFixture(t, tc.elite, tc.level, tc.pot, 1, 7, tc.mod, tc.modLvl)
			if math.Abs(rt.Config.ModEpDamageScale-tc.wantModEpScale) > 1e-6 {
				t.Fatalf("ModEpDamageScale = %.4f, want %.4f", rt.Config.ModEpDamageScale, tc.wantModEpScale)
			}
			op.applyElementDamage(elemFire, 100, 0)
			fireLoss := defaultMaxEP - op.element.ep[elemFire]
			if math.Abs(fireLoss-tc.wantFireLoss) > 1e-6 {
				t.Fatalf("fire EP loss = %.4f, want %.4f", fireLoss, tc.wantFireLoss)
			}
			op.applyElementDamage(elemWater, 100, 0)
			waterLoss := defaultMaxEP - op.element.ep[elemWater]
			if math.Abs(waterLoss-tc.wantWaterLoss) > 1e-6 {
				t.Fatalf("water EP loss = %.4f, want %.4f", waterLoss, tc.wantWaterLoss)
			}
		})
	}

	// Negative control: unrelated operator takes full unreduced EP damage
	other := &operator{
		hp:   2000,
		spec: OperatorSpec{CharID: "char_002_amiya", Name: "阿米娅", MaxHP: 2000},
	}
	other.applyElementDamage(elemWater, 100, 0)
	if got := defaultMaxEP - other.element.ep[elemWater]; math.Abs(got-100.0) > 1e-6 {
		t.Fatalf("negative control operator water EP loss = %.4f, want 100.0", got)
	}
}

func TestTanyaS1MaxHPAndEPHeal(t *testing.T) {
	op, rt, ctx := tanyaFixture(t, 2, 80, 6, 1, 10, tanyaModuleXID, 3)
	if math.Abs(rt.Config.S1MaxHPPct-1.0) > 1e-6 || math.Abs(rt.Config.S1EpHealPerS-120.0) > 1e-6 {
		t.Fatalf("unexpected S1 config: %+v", rt.Config)
	}
	s1MaxHP := op.spec.MaxHP * (1 + rt.Config.S1MaxHPPct)
	op.spec.Skill = &SkillSpec{
		SPCost:   30,
		Duration: 20,
	}
	op.spec.Active = &Profile{
		ATK:        op.spec.ATK,
		DEF:        op.spec.DEF,
		MaxHP:      &s1MaxHP,
		DamageType: "PHYSICAL",
	}

	// Deal elemental damage before S1
	op.applyElementDamage(elemWater, 500, 0) // 500 * (1 - 0.35) = 325 -> EP = 675
	op.applyElementDamage(elemFire, 400, 0)  // 400 * (1 - 0.15) = 340 -> EP = 660
	waterBefore := op.element.ep[elemWater]
	fireBefore := op.element.ep[elemFire]

	// Negative control: inactive S1 must NOT heal EP
	(tanyaHandler{}).Tick([]*operator{op}, nil, 1.0, 1.0, ctx.spec, ctx.verdict)
	if op.element.ep[elemWater] != waterBefore || op.element.ep[elemFire] != fireBefore {
		t.Fatalf("inactive S1 should not heal EP: water %.2f->%.2f, fire %.2f->%.2f",
			waterBefore, op.element.ep[elemWater], fireBefore, op.element.ep[elemFire])
	}

	// Activate S1: MaxHP doubles and current HP increases by delta
	activate(op, 2.0, ctx.spec, nil, ctx.verdict, false)
	if math.Abs(op.maxHP()-6000.0) > 1e-6 || math.Abs(op.hp-6000.0) > 1e-6 {
		t.Fatalf("S1 active maxHP=%.1f hp=%.1f, want 6000/6000", op.maxHP(), op.hp)
	}

	// Tick 2s: heals 240 EP per damaged element
	(tanyaHandler{}).Tick([]*operator{op}, nil, 2.0, 4.0, ctx.spec, ctx.verdict)
	if math.Abs(op.element.ep[elemWater]-(waterBefore+240.0)) > 1e-6 {
		t.Fatalf("water EP = %.2f, want %.2f", op.element.ep[elemWater], waterBefore+240.0)
	}
	if math.Abs(op.element.ep[elemFire]-(fireBefore+240.0)) > 1e-6 {
		t.Fatalf("fire EP = %.2f, want %.2f", op.element.ep[elemFire], fireBefore+240.0)
	}

	// Tick 2s more: clamps at defaultMaxEP (1000)
	(tanyaHandler{}).Tick([]*operator{op}, nil, 2.0, 6.0, ctx.spec, ctx.verdict)
	if op.element.ep[elemWater] != defaultMaxEP || op.element.ep[elemFire] != defaultMaxEP {
		t.Fatalf("EP should clamp at %.1f, got water=%.2f fire=%.2f", defaultMaxEP, op.element.ep[elemWater], op.element.ep[elemFire])
	}

	// Negative control: during burst cooldown, S1 cannot recover EP
	op.applyElementDamage(elemFire, 2000, 6.0)
	if !op.element.anyCooling() {
		t.Fatalf("expected burst cooldown to be active")
	}
	(tanyaHandler{}).Tick([]*operator{op}, nil, 1.0, 7.0, ctx.spec, ctx.verdict)
	if op.element.ep[elemFire] != 0 {
		t.Fatalf("EP should not recover during burst cooldown, got %.2f", op.element.ep[elemFire])
	}

	// Deactivate S1: MaxHP and HP clamp back to 3000
	deactivate(op)
	if math.Abs(op.maxHP()-3000.0) > 1e-6 || op.hp > 3000.0 {
		t.Fatalf("after S1 deactivate: maxHP=%.1f hp=%.1f", op.maxHP(), op.hp)
	}
}

func TestTanyaS2StacksDefAndErosionRetaliation(t *testing.T) {
	op, rt, ctx := tanyaFixture(t, 2, 80, 6, 2, 10, tanyaModuleXID, 3)
	if rt.Config.S2GainStacks != 5 || rt.Config.S2MaxStacks != 5 || math.Abs(rt.Config.S2DefPerStack-0.20) > 1e-6 || math.Abs(rt.Config.S2EpDamageRatio-0.35) > 1e-6 {
		t.Fatalf("unexpected S2 config: %+v", rt.Config)
	}

	eGroundNear := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "ground_near", HP: 10000}}
	eGroundDiag := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{1, 1}, spec: SpawnSpec{Name: "ground_diag", HP: 10000}}
	eGroundFar := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{4, 2}, spec: SpawnSpec{Name: "ground_far", HP: 10000}}
	eFlyingNear := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{2, 3}, spec: SpawnSpec{Name: "flying_near", HP: 10000, IsFlying: true}}
	eNeutral := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, friendlyNeutral: true, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "neutral", HP: 10000}}
	enemies := []*enemy{eGroundNear, eGroundDiag, eGroundFar, eFlyingNear, eNeutral}

	h := tanyaHandler{}

	// Before S2 activation: 0 stacks, base DEF = 500, being hit does nothing
	if math.Abs(op.defense()-500.0) > 1e-6 {
		t.Fatalf("base DEF = %.2f, want 500", op.defense())
	}
	h.OnEnemyAttackSegment(op, eGroundNear, "PHYSICAL", 100, []*operator{op}, enemies, 1.0, ctx.verdict)
	if eGroundNear.element != nil && eGroundNear.element.ep[elemWater] < defaultMaxEP {
		t.Fatalf("0-stack Tanya should not deal S2 erosion damage")
	}

	// Activate S2: 5 stacks -> DEF = 500 * (1 + 5*0.20) = 1000
	h.OnSkillActivate(op, 2.0, false, ctx.verdict)
	if rt.S2Stacks != 5 || math.Abs(op.defense()-1000.0) > 1e-6 {
		t.Fatalf("after S2 activate: stacks=%d def=%.2f, want 5/1000", rt.S2Stacks, op.defense())
	}
	// Deactivate (instant cast ends on next tick): stacks MUST persist
	h.OnSkillDeactivate(op)
	if rt.S2Stacks != 5 {
		t.Fatalf("S2 stacks must persist after instant-cast deactivate, got %d", rt.S2Stacks)
	}
	// Re-casting at 5 stacks caps at max_stack_cnt (5)
	h.OnSkillActivate(op, 3.0, false, ctx.verdict)
	if rt.S2Stacks != 5 {
		t.Fatalf("S2 stacks should cap at 5, got %d", rt.S2Stacks)
	}

	// Attack 1 (NOT blocking): deals 600 * 0.35 = 210 erosion (no 1.15x module bonus)
	h.OnEnemyAttackSegment(op, eGroundNear, "PHYSICAL", 100, []*operator{op}, enemies, 4.0, ctx.verdict)
	if rt.S2Stacks != 4 || math.Abs(op.defense()-900.0) > 1e-6 {
		t.Fatalf("after hit 1: stacks=%d def=%.2f, want 4/900", rt.S2Stacks, op.defense())
	}
	wantUnblockedEP := 600.0 * 0.35
	for _, e := range []*enemy{eGroundNear, eGroundDiag} {
		got := defaultMaxEP - e.element.ep[elemWater]
		if math.Abs(got-wantUnblockedEP) > 1e-6 {
			t.Fatalf("%s unblocked erosion = %.4f, want %.4f", e.spec.Name, got, wantUnblockedEP)
		}
	}
	// Negative controls: far ground, flying, neutral ally take 0 erosion
	for _, e := range []*enemy{eGroundFar, eFlyingNear, eNeutral} {
		if e.element != nil && e.element.ep[elemWater] < defaultMaxEP {
			t.Fatalf("negative control %s should not take S2 erosion, ep=%.2f", e.spec.Name, e.element.ep[elemWater])
		}
	}

	// Attack 2 (BLOCKING): deals 600 * 0.35 * 1.15 = 241.5 erosion
	op.blocking = []*enemy{eGroundNear}
	h.OnEnemyAttackSegment(op, eGroundNear, "PHYSICAL", 100, []*operator{op}, enemies, 5.0, ctx.verdict)
	if rt.S2Stacks != 3 || math.Abs(op.defense()-800.0) > 1e-6 {
		t.Fatalf("after hit 2: stacks=%d def=%.2f, want 3/800", rt.S2Stacks, op.defense())
	}
	wantTotalEP := wantUnblockedEP + 600.0*0.35*1.15
	if got := defaultMaxEP - eGroundNear.element.ep[elemWater]; math.Abs(got-wantTotalEP) > 1e-6 {
		t.Fatalf("blocked erosion total = %.4f, want %.4f", got, wantTotalEP)
	}

	// Retreat / death cleanup
	h.OnExit(op, 6.0, ctx.verdict)
	if op.handlerState != nil || math.Abs(op.defense()-500.0) > 1e-6 {
		t.Fatalf("OnExit must clear state and restore base DEF, got state=%v def=%.2f", op.handlerState, op.defense())
	}
}

func TestTanyaS2NoModuleBlockingNoBonus(t *testing.T) {
	op, _, ctx := tanyaFixture(t, 2, 80, 6, 2, 10, "", 0)
	e := &enemy{hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "mob", HP: 10000}}
	op.blocking = []*enemy{e}
	h := tanyaHandler{}
	h.OnSkillActivate(op, 1.0, false, ctx.verdict)
	h.OnEnemyAttackSegment(op, e, "PHYSICAL", 100, []*operator{op}, []*enemy{e}, 2.0, ctx.verdict)
	want := 600.0 * 0.35
	if got := defaultMaxEP - e.element.ep[elemWater]; math.Abs(got-want) > 1e-6 {
		t.Fatalf("without module, blocked erosion = %.4f, want %.4f", got, want)
	}
}

func TestTanyaStrictClaimSpecRejectsUnknownKeys(t *testing.T) {
	src := &PluginSourceSpec{
		CharID:              tanyaCharID,
		ConsumerImplemented: true,
		Slot:                2,
		SkillID:             "skchr_tanya_2",
		ModuleID:            "uniequip_999_fake",
		ModuleTraitOverride: json.RawMessage(`{"blackboard":[{"key":"unknown_trait_key","value":1}]}`),
		OperatorSkill: &PluginSourceLevel{
			ID:    "skchr_tanya_2",
			Level: 10,
			Raw:   json.RawMessage(`{"blackboard":[{"key":"cnt","value":5},{"key":"unexpected_key","value":2}]}`),
		},
	}
	gaps := pluginAuditGaps(src, "裂响", 0, true, tanyaClaimSpec)
	if len(gaps) != 3 {
		t.Fatalf("expected 3 gaps (unknown trait key, unrecognized module, unexpected skill key), got %d: %+v", len(gaps), gaps)
	}
}
