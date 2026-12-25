package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func taraxaFixture(t *testing.T, elite, level, pot, slot, skillLvl int) (*operator, *TaraxaRuntime, *simCtx) {
	t.Helper()
	mastery := 0
	if skillLvl > 7 {
		mastery = skillLvl - 7
	}
	row := DeployRow{
		Operator:   "风絮",
		Skill:      slot,
		SkillLevel: skillLvl,
		Mastery:    mastery,
		Position:   [2]int{2, 2},
		Direction:  "Right",
		Entry: LoadoutEntry{
			CharID:    taraxaCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatalf("buildOperatorOut: %v", err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("unexpected placeholders: %+v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal OperatorOut: %v", err)
	}
	ctx := &simCtx{time: new(float64), verdict: &Verdict{}, spec: &Spec{}}
	op := &operator{
		cell: [2]float64{2, 2},
		sim:  ctx,
	}
	if err := json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (taraxaHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	if err := (taraxaHandler{}).OnDeploy(op, ctx.spec, 0, ctx.verdict); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	rt, ok := getOperatorState[TaraxaRuntime](op)
	if !ok {
		t.Fatalf("missing TaraxaRuntime after OnDeploy")
	}
	return op, rt, ctx
}

func TestTaraxaProductionAllCombos(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		t.Run(fmt.Sprintf("E2_M3_S%d", slot), func(t *testing.T) {
			entry := map[string]any{
				"charId":       taraxaCharID,
				"name":         "风絮",
				"elite":        2,
				"level":        80,
				"potential":    6,
				"mainSkillLvl": 7,
				"mastery": map[string]int{
					"skchr_taraxa_1": 3,
					"skchr_taraxa_2": 3,
				},
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"风絮","position":[3,3],"direction":"Down","time":10,"skill":%d,"auto_skill":true}]}`, slot)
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
				act := spec.Operators[0].Active
				wantATK := spec.Operators[0].ATK * 2.2
				if act == nil || math.Abs(act.ATK-wantATK) > 1e-4 {
					t.Fatalf("S2 M3 ATK expected %.4f (+120%%), got %+v", wantATK, act)
				}
			}
			v, err := runSim(&spec)
			if err != nil || v == nil {
				t.Fatalf("runSim failed: %v", err)
			}
			used := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "风絮" {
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

func TestTaraxaT1SanctuaryAndBlockBonus(t *testing.T) {
	cases := []struct {
		name      string
		elite     int
		level     int
		pot       int
		wantRes   float64
		wantBlock int
	}{
		{"E0_P1", 0, 50, 1, 0.03, 1},
		{"E0_P5", 0, 50, 5, 0.05, 1},
		{"E1_P1", 1, 70, 1, 0.07, 1},
		{"E1_P5", 1, 70, 5, 0.09, 1},
		{"E2_P1", 2, 80, 1, 0.10, 1},
		{"E2_P5", 2, 80, 5, 0.12, 1},
	}

	h := taraxaHandler{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, rt, _ := taraxaFixture(t, tc.elite, tc.level, tc.pot, 1, 7)
			if math.Abs(rt.Config.T1DamageResistance-tc.wantRes) > 1e-6 {
				t.Fatalf("T1DamageResistance got %.4f, want %.4f", rt.Config.T1DamageResistance, tc.wantRes)
			}
			if rt.Config.T1BlockCnt != tc.wantBlock {
				t.Fatalf("T1BlockCnt got %d, want %d", rt.Config.T1BlockCnt, tc.wantBlock)
			}

			// Flying ally in range (kalts2 is lifted by default)
			flyingInRange := &operator{
				hp:   2000,
				cell: [2]float64{3, 2},
				spec: OperatorSpec{CharID: kalts2CharID, Name: "凯尔希·思衡托", MaxHP: 2000},
			}
			// Non-flying ally in range
			groundInRange := &operator{
				hp:   2000,
				cell: [2]float64{3, 2},
				spec: OperatorSpec{CharID: "char_002_amiya", Name: "阿米娅", MaxHP: 2000},
			}
			// Flying ally out of range
			flyingOutOfRange := &operator{
				hp:   2000,
				cell: [2]float64{9, 9},
				spec: OperatorSpec{CharID: kalts2CharID, Name: "凯尔希·思衡托", MaxHP: 2000},
			}

			if got := h.AllyBlockDeltaFor(op, flyingInRange); got != tc.wantBlock {
				t.Fatalf("AllyBlockDeltaFor flying in range got %d, want %d", got, tc.wantBlock)
			}
			if got := h.AllyBlockDeltaFor(op, groundInRange); got != 0 {
				t.Fatalf("AllyBlockDeltaFor ground ally got %d, want 0", got)
			}
			if got := h.AllyBlockDeltaFor(op, flyingOutOfRange); got != 0 {
				t.Fatalf("AllyBlockDeltaFor out-of-range flying ally got %d, want 0", got)
			}

			gotPhys := h.ModifyAllyDamageFromEnemy(op, flyingInRange, nil, "PHYSICAL", 1000)
			wantDmg := 1000 * (1.0 - tc.wantRes)
			if math.Abs(gotPhys-wantDmg) > 1e-6 {
				t.Fatalf("Sanctuary PHYSICAL got %.4f, want %.4f", gotPhys, wantDmg)
			}
			gotArts := h.ModifyAllyDamageFromEnemy(op, flyingInRange, nil, "MAGIC", 1000)
			if math.Abs(gotArts-wantDmg) > 1e-6 {
				t.Fatalf("Sanctuary MAGIC got %.4f, want %.4f", gotArts, wantDmg)
			}
			gotTrue := h.ModifyAllyDamageFromEnemy(op, flyingInRange, nil, "TRUE", 1000)
			if math.Abs(gotTrue-1000) > 1e-6 {
				t.Fatalf("Sanctuary must not reduce TRUE damage, got %.4f", gotTrue)
			}
			gotGround := h.ModifyAllyDamageFromEnemy(op, groundInRange, nil, "PHYSICAL", 1000)
			if math.Abs(gotGround-1000) > 1e-6 {
				t.Fatalf("Sanctuary must not affect non-flying ally, got %.4f", gotGround)
			}
		})
	}
}

func TestTaraxaS1LiftoffFastIntervalAndRandomHeal(t *testing.T) {
	op, rt, ctx := taraxaFixture(t, 2, 80, 6, 1, 10)
	h := taraxaHandler{}

	if isOperatorLifted(op) {
		t.Fatalf("taraxa should not be lifted before skill activation")
	}
	op.skillActive = true
	h.OnSkillActivate(op, 10.0, false, ctx.verdict)
	if !rt.Lifted || !isOperatorLifted(op) {
		t.Fatalf("taraxa should be lifted during S1")
	}
	if got := h.ModifyBaseAttackTime(op, op.spec.AttackInterval); math.Abs(got-0.2) > 1e-6 {
		t.Fatalf("S1 base attack time expected 0.2, got %.4f", got)
	}
	// Self qualifies for T1 Sanctuary & +1 block when lifted
	if got := h.AllyBlockDeltaFor(op, op); got != 1 {
		t.Fatalf("lifted taraxa should gain +1 block from own T1, got %d", got)
	}

	// Single injured candidate: must consume 0 RNG draws
	a1 := &operator{hp: 500, cell: [2]float64{3, 2}, spec: OperatorSpec{Name: "A1", MaxHP: 2000}}
	op.probRNG = newProbRNG(42)
	power := 500.0
	if !h.PerformAttack(op, []*operator{op, a1}, nil, power, 10.2, ctx.verdict) {
		t.Fatalf("S1 PerformAttack should heal single injured ally")
	}
	if op.probRNG.draws != 0 {
		t.Fatalf("single injured candidate must consume 0 RNG draws, got %d", op.probRNG.draws)
	}
	if math.Abs(a1.hp-800.0) > 1e-6 {
		t.Fatalf("S1 M3 heal (0.6*500=300) expected hp=800, got %.4f", a1.hp)
	}

	// Multiple injured candidates: deterministic RNG selection
	a1.hp = 500
	a2 := &operator{hp: 500, cell: [2]float64{4, 2}, spec: OperatorSpec{Name: "A2", MaxHP: 2000}}
	op.probRNG = newProbRNG(12345)
	for i := 0; i < 6; i++ {
		if !h.PerformAttack(op, []*operator{op, a1, a2}, nil, power, 11.0+float64(i)*0.2, ctx.verdict) {
			t.Fatalf("S1 PerformAttack failed at iter %d", i)
		}
	}
	if op.probRNG.draws != 6 {
		t.Fatalf("expected 6 RNG draws for 6 multi-candidate heals, got %d", op.probRNG.draws)
	}
	totalHealed := (a1.hp - 500) + (a2.hp - 500)
	if math.Abs(totalHealed-6*300.0) > 1e-6 {
		t.Fatalf("expected total healed 1800, got %.4f", totalHealed)
	}

	// Deactivation lands Taraxa
	op.skillActive = false
	h.OnSkillDeactivate(op)
	if rt.Lifted || isOperatorLifted(op) {
		t.Fatalf("taraxa should land on S1 deactivation")
	}
}

func TestTaraxaS2ExtraFlyingTargetAndSplashHeal(t *testing.T) {
	op, rt, ctx := taraxaFixture(t, 2, 80, 6, 2, 10)
	h := taraxaHandler{}

	op.skillActive = true
	h.OnSkillActivate(op, 10.0, false, ctx.verdict)
	if !rt.Lifted || !isOperatorLifted(op) {
		t.Fatalf("taraxa should lift off on S2")
	}

	// Primary target: lowest HP ratio ground ally at (3, 1) (col=+1, row=-1 in y-6)
	primary := &operator{hp: 400, cell: [2]float64{3, 1}, spec: OperatorSpec{Name: "Ground1", MaxHP: 2000}}
	// Three injured allies adjacent to primary (3, 1): (4, 1), (4, 2), and (3, 0)
	adj1 := &operator{hp: 800, cell: [2]float64{4, 1}, spec: OperatorSpec{Name: "Adj1", MaxHP: 2000}}
	adj2 := &operator{hp: 900, cell: [2]float64{4, 2}, spec: OperatorSpec{Name: "Adj2", MaxHP: 2000}}
	adj3 := &operator{hp: 1500, cell: [2]float64{3, 0}, spec: OperatorSpec{Name: "Adj3", MaxHP: 2000}}
	// Extra lifted target in y-6 range at (2, 4) (col=0, row=+2; not adjacent to primary (3, 1))
	flyExtra := &operator{hp: 1200, cell: [2]float64{2, 4}, spec: OperatorSpec{CharID: kalts2CharID, Name: "FlyExtra", MaxHP: 2000}}
	// Ally adjacent to flyExtra at (2, 5)
	flyAdj := &operator{hp: 1000, cell: [2]float64{2, 5}, spec: OperatorSpec{Name: "FlyAdj", MaxHP: 2000}}
	// Far injured ally at (9, 9) — out of range & out of splash range
	farAlly := &operator{hp: 500, cell: [2]float64{9, 9}, spec: OperatorSpec{Name: "Far", MaxHP: 2000}}

	power := 1000.0
	ops := []*operator{op, primary, adj1, adj2, adj3, flyExtra, flyAdj, farAlly}
	if !h.PerformAttack(op, ops, nil, power, 10.5, ctx.verdict) {
		t.Fatalf("S2 PerformAttack should succeed")
	}

	// Primary gets 100% ATK = 1000 -> 1400
	if math.Abs(primary.hp-1400) > 1e-6 {
		t.Fatalf("primary expected hp=1400, got %.4f", primary.hp)
	}
	// Extra flying target gets 100% ATK = 1000 -> 2000 (clamped to maxHP)
	if math.Abs(flyExtra.hp-2000) > 1e-6 {
		t.Fatalf("flyExtra expected hp=2000, got %.4f", flyExtra.hp)
	}
	// Primary's splash (max 2): adj1 (800->1300) and adj2 (900->1400); adj3 (1500) skipped
	if math.Abs(adj1.hp-1300) > 1e-6 {
		t.Fatalf("adj1 expected hp=1300, got %.4f", adj1.hp)
	}
	if math.Abs(adj2.hp-1400) > 1e-6 {
		t.Fatalf("adj2 expected hp=1400, got %.4f", adj2.hp)
	}
	// flyExtra's splash: flyAdj (1000->1500)
	if math.Abs(flyAdj.hp-1500) > 1e-6 {
		t.Fatalf("flyAdj expected hp=1500, got %.4f", flyAdj.hp)
	}
	if math.Abs(adj3.hp-1500) > 1e-6 {
		t.Fatalf("adj3 should not be splashed (exceeded splash_num=2), got %.4f", adj3.hp)
	}
	if math.Abs(farAlly.hp-500) > 1e-6 {
		t.Fatalf("farAlly should not be healed, got %.4f", farAlly.hp)
	}
}
