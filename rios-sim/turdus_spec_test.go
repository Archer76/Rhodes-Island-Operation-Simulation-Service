package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildTurdusOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "乌啾",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    turdusCharID,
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
	op := &operator{}
	if err := json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (turdusHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (turdusHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func turdusNear(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-5 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func newTurdusAlly(name string, maxHP, hp float64, pos [2]float64) *operator {
	return &operator{
		spec: OperatorSpec{
			Name:  name,
			MaxHP: maxHP,
		},
		hp:   hp,
		cell: pos,
	}
}

func TestTurdusAudit(t *testing.T) {
	// E0 S1: no T1 unlocked
	opE0 := buildTurdusOp(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 2}, "Right")
	rtE0, _ := getOperatorState[turdusRuntime](opE0)
	if rtE0.ChainMaxTarget != 3 || rtE0.T1SelfHealScale != 0 {
		t.Fatalf("unexpected E0 runtime: %+v", rtE0)
	}
	turdusNear(t, rtE0.ChainDecay, 0.75)

	// E1 P1 vs P5
	opE1P1 := buildTurdusOp(t, 1, 70, 1, 2, 7, "", 0, [2]int{2, 2}, "Right")
	rtE1P1, _ := getOperatorState[turdusRuntime](opE1P1)
	turdusNear(t, rtE1P1.T1SelfHealScale, 1.10)

	opE1P5 := buildTurdusOp(t, 1, 70, 5, 2, 7, "", 0, [2]int{2, 2}, "Right")
	rtE1P5, _ := getOperatorState[turdusRuntime](opE1P5)
	turdusNear(t, rtE1P5.T1SelfHealScale, 1.15)

	// E2 full matrix: slots 1..2 x levels 1..10 x modules 0..3 (P1 and P5)
	wantDecay := []float64{0.75, 0.85, 0.85, 0.85}
	wantScaleP1 := []float64{1.20, 1.20, 1.25, 1.30}
	wantScaleP5 := []float64{1.25, 1.25, 1.30, 1.35}
	for slot := 1; slot <= 2; slot++ {
		for lv := 1; lv <= 10; lv++ {
			for m := 0; m <= 3; m++ {
				mod := ""
				if m > 0 {
					mod = turdusModuleX
				}
				o1 := buildTurdusOp(t, 2, 80, 1, slot, lv, mod, m, [2]int{2, 2}, "Right")
				r1, _ := getOperatorState[turdusRuntime](o1)
				turdusNear(t, r1.ChainDecay, wantDecay[m])
				turdusNear(t, r1.T1SelfHealScale, wantScaleP1[m])

				o5 := buildTurdusOp(t, 2, 80, 5, slot, lv, mod, m, [2]int{2, 2}, "Right")
				r5, _ := getOperatorState[turdusRuntime](o5)
				turdusNear(t, r5.ChainDecay, wantDecay[m])
				turdusNear(t, r5.T1SelfHealScale, wantScaleP5[m])
			}
		}
	}

	// Badge module (uniequip_001_turdus)
	opBadge := buildTurdusOp(t, 2, 80, 1, 1, 10, turdusBadge, 0, [2]int{2, 2}, "Right")
	rtBadge, _ := getOperatorState[turdusRuntime](opBadge)
	turdusNear(t, rtBadge.ChainDecay, 0.75)
	turdusNear(t, rtBadge.T1SelfHealScale, 1.20)
}

func TestTurdusProduction(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":     turdusCharID,
					"name":       "乌啾",
					"elite":      2,
					"level":      80,
					"potential":  5,
					"trust":      100,
					"skillLevel": 7,
					"mastery": map[string]int{
						"skchr_turdus_1": 3,
						"skchr_turdus_2": 3,
					},
				}
				if level == 0 {
					entry["module"] = turdusBadge
				} else {
					entry["module"] = turdusModuleX
				}
				entry["moduleLevel"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"乌啾","position":[3,3],"direction":"Down","time":10,"skill":%d,"auto_skill":true}]}`, slot)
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
				if err != nil || v == nil {
					t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
				}
				skillUsed := false
				for _, ev := range v.Events {
					if ev.Kind == "skill" && ev.Who == "乌啾" {
						skillUsed = true
						break
					}
				}
				if !skillUsed {
					t.Fatalf("expected skill activation event for 乌啾, events=%+v", v.Events)
				}
			})
		}
	}
}

func TestTurdusChainHealAndT1SelfBounce(t *testing.T) {
	h := turdusHandler{}

	// Case 1: No self-bounce (Turdus at full HP), no module -> 3 targets: 100%, 75%, 56.25%; 4th untouched.
	op := buildTurdusOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	atk := op.atk()
	a1 := newTurdusAlly("a1", 5000, 1000, [2]float64{3, 2}) // 20%
	a2 := newTurdusAlly("a2", 5000, 1500, [2]float64{3, 2}) // 30%
	a3 := newTurdusAlly("a3", 5000, 2000, [2]float64{3, 2}) // 40%
	a4 := newTurdusAlly("a4", 5000, 2500, [2]float64{3, 2}) // 50%
	ops := []*operator{op, a1, a2, a3, a4}
	if !h.PerformAttack(op, ops, nil, atk, 1.0, nil) {
		t.Fatal("expected chain heal to fire")
	}
	turdusNear(t, a1.hp-1000, atk)
	turdusNear(t, a2.hp-1500, atk*0.75)
	turdusNear(t, a3.hp-2000, atk*0.75*0.75)
	turdusNear(t, a4.hp-2500, 0) // 4th target not healed without self-bounce

	// Case 2: Self-bounce with ModX Lv3 P5 (decay=0.85, T1=1.35):
	// a1 (20%) gets 100%, Turdus (30%) gets 85%*1.35=114.75% + extra non-decaying bounce,
	// a2 (40%) gets 85% (non-decaying!), a3 (50%) gets 85%*85%=72.25%.
	opM3 := buildTurdusOp(t, 2, 80, 5, 1, 10, turdusModuleX, 3, [2]int{2, 2}, "Right")
	atkM3 := opM3.atk()
	opM3.hp = opM3.spec.MaxHP * 0.30
	opM3Before := opM3.hp
	b1 := newTurdusAlly("b1", 5000, 1000, [2]float64{3, 2}) // 20%
	b2 := newTurdusAlly("b2", 5000, 2000, [2]float64{3, 2}) // 40%
	b3 := newTurdusAlly("b3", 5000, 2500, [2]float64{3, 2}) // 50%
	opsM3 := []*operator{opM3, b1, b2, b3}
	if !h.PerformAttack(opM3, opsM3, nil, atkM3, 2.0, nil) {
		t.Fatal("expected ModX Lv3 chain heal to fire")
	}
	turdusNear(t, b1.hp-1000, atkM3)
	turdusNear(t, opM3.hp-opM3Before, atkM3*0.85*1.35)
	turdusNear(t, b2.hp-2000, atkM3*0.85)
	turdusNear(t, b3.hp-2500, atkM3*0.85*0.85)

	// Case 3 (Negative control): E0 Turdus has no T1 -> self-heal is NOT boosted and no 4th bounce.
	opE0 := buildTurdusOp(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 2}, "Right")
	atkE0 := opE0.atk()
	opE0.hp = opE0.spec.MaxHP * 0.30
	opE0Before := opE0.hp
	c1 := newTurdusAlly("c1", 5000, 1000, [2]float64{3, 2}) // 20%
	c2 := newTurdusAlly("c2", 5000, 2000, [2]float64{3, 2}) // 40%
	c3 := newTurdusAlly("c3", 5000, 2500, [2]float64{3, 2}) // 50%
	if !h.PerformAttack(opE0, []*operator{opE0, c1, c2, c3}, nil, atkE0, 3.0, nil) {
		t.Fatal("expected E0 chain heal to fire")
	}
	turdusNear(t, c1.hp-1000, atkE0)
	turdusNear(t, opE0.hp-opE0Before, atkE0*0.75)
	turdusNear(t, c2.hp-2000, atkE0*0.75*0.75)
	turdusNear(t, c3.hp-2500, 0)
}

func TestTurdusS1SpeedAndExtraBounce(t *testing.T) {
	h := turdusHandler{}
	op := buildTurdusOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	baseInterval := op.interval()
	op.skillActive = true
	// S1 M3 adds +80 ASPD (100 -> 180) without double-counting.
	turdusNear(t, op.interval(), baseInterval*100.0/180.0)

	// S1 grants +1 bounce (3 -> 4 targets without self-bounce).
	atk := op.atk()
	a1 := newTurdusAlly("a1", 5000, 1000, [2]float64{3, 2})
	a2 := newTurdusAlly("a2", 5000, 1500, [2]float64{3, 2})
	a3 := newTurdusAlly("a3", 5000, 2000, [2]float64{3, 2})
	a4 := newTurdusAlly("a4", 5000, 2500, [2]float64{3, 2})
	a5 := newTurdusAlly("a5", 5000, 3000, [2]float64{3, 2})
	ops := []*operator{op, a1, a2, a3, a4, a5}
	h.PerformAttack(op, ops, nil, atk, 1.0, nil)
	turdusNear(t, a4.hp-2500, atk*0.75*0.75*0.75)
	turdusNear(t, a5.hp-3000, 0)

	deactivate(op)
	turdusNear(t, op.interval(), baseInterval)
}

func TestTurdusS2SelfDamageHoTAndCamo(t *testing.T) {
	h := turdusHandler{}
	op := buildTurdusOp(t, 2, 80, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")
	atk := op.atk()
	a1 := newTurdusAlly("a1", 5000, 1000, [2]float64{3, 2})   // in range, 20%
	a2 := newTurdusAlly("a2", 5000, 2000, [2]float64{3, 2})   // in range, 40%
	a3 := newTurdusAlly("a3", 5000, 2500, [2]float64{3, 2})   // in range, 50%
	far := newTurdusAlly("far", 5000, 1000, [2]float64{9, 9}) // out of range (negative control)
	ops := []*operator{op, a1, a2, a3, far}
	sc := &simCtx{ops: &ops}
	op.sim = sc

	// Start Turdus at full HP; S2 drains 15% current HP -> Turdus becomes injured (85%),
	// so S2's immediate chain heal bounces a1 -> a2 -> a3 -> Turdus? Wait: a1 (20%), a2 (40%), a3 (50%),
	// Turdus is 85% (4th). Let's lower Turdus HP slightly or check with 2 injured allies so Turdus is in top 3.
	op.hp = op.spec.MaxHP * 0.50 // after 15% current HP loss -> 42.5% (between a2 40% and a3 50%)
	opStart := op.hp
	h.OnSkillActivate(op, 10.0, false, nil)

	// Verify self-damage + T1 self-bounce + extra bounce reached a3 as 4th target!
	expectedOpAfterDrain := opStart * 0.85
	expectedOpAfterHeal := math.Min(op.spec.MaxHP, expectedOpAfterDrain+atk*0.75*0.75*1.20)
	turdusNear(t, op.hp, expectedOpAfterHeal)
	turdusNear(t, a1.hp-1000, atk)
	turdusNear(t, a2.hp-2000, atk*0.75)
	turdusNear(t, a3.hp-2500, atk*0.75*0.75) // non-decaying after Turdus self-bounce!
	turdusNear(t, far.hp-1000, 0)

	// Verify Camouflage granted to all 4 healed targets, and NOT to out-of-range ally.
	for _, u := range []*operator{op, a1, a2, a3} {
		if !u.hasCamouflage() {
			t.Fatalf("expected %s to have camouflage from Turdus S2", u.spec.Name)
		}
	}
	if far.hasCamouflage() {
		t.Fatal("out-of-range ally should not have camouflage")
	}

	// Verify HoT ticks at 0.35 * ATK per second for 12s, and expires cleanly after 12s.
	a1AfterImmediate := a1.hp
	h.Tick(ops, nil, 1.0, 11.0, nil, nil)
	turdusNear(t, a1.hp-a1AfterImmediate, atk*0.35)
	if a1.blockCamo != nil {
		a1.blockCamo.Tick(a1, 1.0, 11.0)
	}
	if !a1.hasCamouflage() {
		t.Fatal("camouflage should still be active at t+1s")
	}

	// Advance remaining 11s -> total 12s elapsed; HoT and Camo expire.
	for i := 0; i < 11; i++ {
		h.Tick(ops, nil, 1.0, 12.0+float64(i), nil, nil)
		for _, u := range ops {
			if u.blockCamo != nil {
				u.blockCamo.Tick(u, 1.0, 12.0+float64(i))
			}
		}
	}
	turdusNear(t, a1.hp-a1AfterImmediate, atk*0.35*12.0)
	if a1.hasCamouflage() {
		t.Fatal("camouflage should expire after 12s")
	}
	a1AfterExpire := a1.hp
	h.Tick(ops, nil, 1.0, 25.0, nil, nil)
	turdusNear(t, a1.hp, a1AfterExpire)

	h.OnExit(op, 25.0, nil)
	if op.handlerState != nil {
		t.Fatal("expected handlerState to be nil after OnExit")
	}
}

func TestTurdusDecodeRejectsInvalid(t *testing.T) {
	if _, err := turdusDecode(nil); err == nil {
		t.Fatal("expected error for nil source")
	}
	// E0 cannot use S2
	e0s2 := &PluginSourceSpec{
		ConsumerImplemented: true,
		CharID:              turdusCharID,
		Elite:               0,
		Level:               50,
		Potential:           1,
		Slot:                2,
		SkillID:             "skchr_turdus_2",
		SkillLevel:          7,
	}
	if _, err := turdusDecode(e0s2); err == nil {
		t.Fatal("expected error for E0 S2")
	}
	// Invalid module ID
	badMod := &PluginSourceSpec{
		ConsumerImplemented: true,
		CharID:              turdusCharID,
		Elite:               2,
		Level:               80,
		Potential:           1,
		Slot:                1,
		SkillID:             "skchr_turdus_1",
		SkillLevel:          10,
		ModuleID:            "uniequip_003_turdus",
		ModuleLevel:         1,
	}
	if _, err := turdusDecode(badMod); err == nil {
		t.Fatal("expected error for unknown module ID")
	}
}
