package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func cairnFixture(t *testing.T, elite, level, pot, slot, skillLvl int, mod string, modLvl int) (*operator, *CairnRuntime, *simCtx) {
	t.Helper()
	mastery := 0
	if skillLvl > 7 {
		mastery = skillLvl - 7
	}
	row := DeployRow{
		Operator:   "响石",
		Skill:      slot,
		SkillLevel: skillLvl,
		Mastery:    mastery,
		Position:   [2]int{2, 2},
		Direction:  "Right",
		Entry: LoadoutEntry{
			CharID:    cairnCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &modLvl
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
	if gaps := (cairnHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	if err := (cairnHandler{}).OnDeploy(op, ctx.spec, 0, ctx.verdict); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	rt, ok := getOperatorState[CairnRuntime](op)
	if !ok {
		t.Fatalf("missing CairnRuntime after OnDeploy")
	}
	return op, rt, ctx
}

func TestCairnProductionAllCombos(t *testing.T) {
	combos := []struct {
		mod string
		ml  int
	}{
		{"", 0},
		{cairnBadgeID, 0},
		{cairnModuleXID, 1},
		{cairnModuleXID, 2},
		{cairnModuleXID, 3},
	}
	for _, cb := range combos {
		for slot := 1; slot <= 2; slot++ {
			name := fmt.Sprintf("nomod_S%d", slot)
			if cb.mod != "" {
				name = fmt.Sprintf("%s_lv%d_S%d", cb.mod, cb.ml, slot)
			}
			t.Run(name, func(t *testing.T) {
				entry := map[string]any{
					"charId":       cairnCharID,
					"name":         "响石",
					"elite":        2,
					"level":        80,
					"potential":    6,
					"mainSkillLvl": 7,
					"mastery": map[string]int{
						"skchr_cairn_1": 3,
						"skchr_cairn_2": 3,
					},
				}
				if cb.mod != "" {
					entry["module"] = cb.mod
					entry["moduleLevel"] = cb.ml
				}
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))
				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"响石","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
				if slot == 1 {
					act := spec.Operators[0].Active
					if act == nil || act.MaxHP == nil || math.Abs(*act.MaxHP-spec.Operators[0].MaxHP*2.3) > 1e-3 {
						t.Fatalf("S1 M3 MaxHP expected %.2f (+130%%), got %+v", spec.Operators[0].MaxHP*2.3, act)
					}
				}
				if slot == 2 {
					sk := spec.Operators[0].Skill
					if sk == nil || sk.Infinite || sk.Duration != 0 {
						t.Fatalf("S2 must be instant (Infinite=false, Duration=0), got %+v", sk)
					}
				}
				v, err := runSim(&spec)
				if err != nil || v == nil {
					t.Fatalf("runSim failed: %v", err)
				}
				used := false
				for _, ev := range v.Events {
					if ev.Kind == "skill" && ev.Who == "响石" {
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

func TestCairnT1NeuralDamageAndModules(t *testing.T) {
	cases := []struct {
		name           string
		elite          int
		level          int
		pot            int
		mod            string
		modLvl         int
		wantRatio      float64
		wantModEpScale float64
	}{
		{"E0_NoT1", 0, 50, 1, "", 0, 0.0, 1.0},
		{"E1_P1", 1, 70, 1, "", 0, 0.04, 1.0},
		{"E1_P5", 1, 70, 5, "", 0, 0.05, 1.0},
		{"E2_P1", 2, 80, 1, "", 0, 0.09, 1.0},
		{"E2_P5", 2, 80, 5, "", 0, 0.10, 1.0},
		{"ModLv1_P1", 2, 80, 1, cairnModuleXID, 1, 0.09, 1.15},
		{"ModLv2_P1", 2, 80, 1, cairnModuleXID, 2, 0.10, 1.15},
		{"ModLv2_P5", 2, 80, 5, cairnModuleXID, 2, 0.11, 1.15},
		{"ModLv3_P1", 2, 80, 1, cairnModuleXID, 3, 0.11, 1.15},
		{"ModLv3_P5", 2, 80, 5, cairnModuleXID, 3, 0.12, 1.15},
	}

	h := cairnHandler{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, rt, ctx := cairnFixture(t, tc.elite, tc.level, tc.pot, 1, 7, tc.mod, tc.modLvl)
			if math.Abs(rt.Config.T1EpDamageRatio-tc.wantRatio) > 1e-6 {
				t.Fatalf("T1EpDamageRatio got %.4f, want %.4f", rt.Config.T1EpDamageRatio, tc.wantRatio)
			}
			if math.Abs(rt.Config.ModEpDamageScale-tc.wantModEpScale) > 1e-6 {
				t.Fatalf("ModEpDamageScale got %.4f, want %.4f", rt.Config.ModEpDamageScale, tc.wantModEpScale)
			}

			blocked := &enemy{
				rebornAt:  -1,
				deathTime: -1,
				hp:        10000,
				position:  [2]float64{2, 2},
				blockedBy: op,
				sim:       ctx,
				spec:      SpawnSpec{Name: "Blocked", HP: 10000},
			}
			unblocked := &enemy{
				rebornAt:  -1,
				deathTime: -1,
				hp:        10000,
				position:  [2]float64{3, 2},
				sim:       ctx,
				spec:      SpawnSpec{Name: "Unblocked", HP: 10000},
			}
			op.blocking = []*enemy{blocked}
			h.Tick([]*operator{op}, []*enemy{blocked, unblocked}, 1.0, 1.0, ctx.spec, ctx.verdict)

			wantLoss := op.atk() * tc.wantRatio * tc.wantModEpScale
			if wantLoss == 0 {
				if blocked.element != nil && blocked.element.ep[elemSanity] != blocked.element.max {
					t.Fatalf("E0 should deal 0 neural damage, got EP %.4f", blocked.element.ep[elemSanity])
				}
			} else {
				gotLoss := blocked.element.max - blocked.element.ep[elemSanity]
				if math.Abs(gotLoss-wantLoss) > 1e-4 {
					t.Fatalf("blocked neural damage got %.4f, want %.4f", gotLoss, wantLoss)
				}
			}
			if unblocked.element != nil && unblocked.element.ep[elemSanity] != unblocked.element.max {
				t.Fatalf("unblocked enemy should take 0 T1 neural damage")
			}
		})
	}
}

func TestCairnS2BarrierAndGroundAura(t *testing.T) {
	op, rt, ctx := cairnFixture(t, 2, 80, 6, 2, 10, cairnModuleXID, 3)
	h := cairnHandler{}

	// Activate S2: instant barrier 90% maxHP (capped at 90% maxHP) + 10s aura
	h.OnSkillActivate(op, 10.0, false, ctx.verdict)
	wantBarrier := op.maxHP() * 0.90
	if math.Abs(rt.BarrierHP-wantBarrier) > 1e-4 || math.Abs(rt.BarrierLeft-10.0) > 1e-6 {
		t.Fatalf("S2 barrier got hp=%.2f left=%.2f, want hp=%.2f left=10", rt.BarrierHP, rt.BarrierLeft, wantBarrier)
	}
	// Re-casting respects shield_max_hp_ratio cap
	h.OnSkillActivate(op, 10.0, false, ctx.verdict)
	if math.Abs(rt.BarrierHP-wantBarrier) > 1e-4 {
		t.Fatalf("S2 barrier cap violated: got %.2f, want %.2f", rt.BarrierHP, wantBarrier)
	}

	// Barrier absorbs PHYSICAL/MAGIC/TRUE, ignores LIFE_LOSS
	if rem := h.ModifyIncomingDamageTyped(op, 1000, "PHYSICAL", nil, 10.5, ctx.verdict); math.Abs(rem) > 1e-6 {
		t.Fatalf("barrier should absorb 1000 PHYSICAL, rem=%.2f", rem)
	}
	if rem := h.ModifyIncomingDamageTyped(op, 500, "LIFE_LOSS", nil, 10.5, ctx.verdict); math.Abs(rem-500) > 1e-6 {
		t.Fatalf("barrier must not absorb LIFE_LOSS, rem=%.2f", rem)
	}

	// Ground enemy in 3x3 range (unblocked), blocked enemy, flying enemy in range, out-of-range ground enemy
	blocked := &enemy{
		rebornAt:  -1,
		deathTime: -1,
		hp:        20000,
		position:  [2]float64{2, 2},
		blockedBy: op,
		sim:       ctx,
		spec:      SpawnSpec{Name: "Blocked", HP: 20000, RES: 20},
	}
	groundNear := &enemy{
		rebornAt:  -1,
		deathTime: -1,
		hp:        20000,
		position:  [2]float64{3, 3},
		sim:       ctx,
		spec:      SpawnSpec{Name: "GroundNear", HP: 20000, RES: 20},
	}
	flyingNear := &enemy{
		rebornAt:  -1,
		deathTime: -1,
		hp:        20000,
		position:  [2]float64{3, 2},
		sim:       ctx,
		spec:      SpawnSpec{Name: "FlyingNear", HP: 20000, IsFlying: true},
	}
	groundFar := &enemy{
		rebornAt:  -1,
		deathTime: -1,
		hp:        20000,
		position:  [2]float64{6, 6},
		sim:       ctx,
		spec:      SpawnSpec{Name: "GroundFar", HP: 20000},
	}
	op.blocking = []*enemy{blocked}
	enemies := []*enemy{blocked, groundNear, flyingNear, groundFar}

	h.Tick([]*operator{op}, enemies, 1.0, 11.0, ctx.spec, ctx.verdict)

	// Arts DoT: 0.8 * ATK * (1 - 20/100)
	wantArts := op.atk() * 0.8 * 0.8
	if math.Abs((20000-groundNear.hp)-wantArts) > 1e-3 {
		t.Fatalf("groundNear arts dmg got %.4f, want %.4f", 20000-groundNear.hp, wantArts)
	}
	if math.Abs((20000-blocked.hp)-wantArts) > 1e-3 {
		t.Fatalf("blocked arts dmg got %.4f, want %.4f", 20000-blocked.hp, wantArts)
	}
	if flyingNear.hp != 20000 || flyingNear.element != nil {
		t.Fatalf("flying enemy must be ignored by S2 ground aura")
	}
	if groundFar.hp != 20000 || groundFar.element != nil {
		t.Fatalf("out-of-range enemy must be ignored by S2 aura")
	}

	// Neural damage with ModX Lv3 (1.15x while blocking):
	// groundNear gets S2 neural only: ATK * 0.10 * 1.15
	wantNearEP := op.atk() * 0.10 * 1.15
	gotNearEP := groundNear.element.max - groundNear.element.ep[elemSanity]
	if math.Abs(gotNearEP-wantNearEP) > 1e-3 {
		t.Fatalf("groundNear neural dmg got %.4f, want %.4f", gotNearEP, wantNearEP)
	}
	// blocked gets T1 (0.12) + S2 (0.10) = 0.22 * ATK * 1.15
	wantBlockedEP := op.atk() * (0.12 + 0.10) * 1.15
	gotBlockedEP := blocked.element.max - blocked.element.ep[elemSanity]
	if math.Abs(gotBlockedEP-wantBlockedEP) > 1e-3 {
		t.Fatalf("blocked neural dmg got %.4f, want %.4f", gotBlockedEP, wantBlockedEP)
	}

	// Advance 9 more seconds -> aura & barrier expire at 10s
	h.Tick([]*operator{op}, enemies, 9.0, 20.0, ctx.spec, ctx.verdict)
	if rt.BarrierLeft != 0 || rt.BarrierHP != 0 || rt.S2AuraLeft != 0 {
		t.Fatalf("expected barrier and aura expired after 10s, got barrier=(%.2f,%.2f) aura=%.2f", rt.BarrierHP, rt.BarrierLeft, rt.S2AuraLeft)
	}
}
