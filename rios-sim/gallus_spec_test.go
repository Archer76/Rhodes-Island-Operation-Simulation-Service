package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildGallusOp(t *testing.T, level, pot int, pos [2]int, dir string) *operator {
	t.Helper()
	row := DeployRow{
		Operator:  "GALLUS²",
		Position:  pos,
		Direction: dir,
		Entry: LoadoutEntry{
			CharID:    gallusCharID,
			Elite:     0,
			Level:     level,
			Potential: pot,
		},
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
	if gaps := (gallusHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (gallusHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func gallusNear(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func TestGallusAudit(t *testing.T) {
	wantRes := []float64{-0.15, -0.17, -0.19, -0.21, -0.23, -0.25}
	for pot := 1; pot <= 6; pot++ {
		op := buildGallusOp(t, 30, pot, [2]int{2, 2}, "Right")
		rt, ok := getOperatorState[gallusRuntime](op)
		if !ok {
			t.Fatalf("pot %d: missing runtime state", pot)
		}
		gallusNear(t, rt.WindowDur, 20.0)
		gallusNear(t, rt.BuffDur, 10.0)
		gallusNear(t, rt.ResMulDelta, wantRes[pot-1])
	}
}

func TestGallusProduction(t *testing.T) {
	for _, pot := range []int{1, 6} {
		t.Run(fmt.Sprintf("P%d", pot), func(t *testing.T) {
			entry := map[string]any{
				"charId":    gallusCharID,
				"name":      "GALLUS²",
				"elite":     0,
				"level":     30,
				"potential": pot,
				"trust":     100,
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := `{"stage":"main_01-07","deploys":[{"operator":"GALLUS²","position":[3,3],"direction":"Down","time":10}]}`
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
			if v.DamageDealt <= 0 {
				t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
			}
		})
	}
}

func TestGallusResDebuffAndTargetPriority(t *testing.T) {
	h := gallusHandler{}
	op := buildGallusOp(t, 30, 6, [2]int{2, 2}, "Right")
	now := 0.0
	ops := []*operator{op}
	sc := &simCtx{ops: &ops, time: &now}
	op.sim = sc

	e1 := &enemy{
		index:     1,
		spec:      SpawnSpec{Name: "front", HP: 1e5, RES: 50},
		hp:        1e5,
		position:  [2]float64{3, 2},
		progress:  10.0,
		deathTime: -1,
		rebornAt:  -1,
		sim:       sc,
	}
	e2 := &enemy{
		index:     2,
		spec:      SpawnSpec{Name: "back", HP: 1e5, RES: 50},
		hp:        1e5,
		position:  [2]float64{3, 2},
		progress:  5.0,
		deathTime: -1,
		rebornAt:  -1,
		sim:       sc,
	}
	enemies := []*enemy{e1, e2}
	v := &Verdict{}

	// Attack 1 at t=1.0: hits e1 (higher progress), applies -25% RES (50 -> 37.5) until t=11.0.
	now = 1.0
	if !h.PerformAttack(op, ops, enemies, op.atk(), now, v) {
		t.Fatal("expected attack 1 to fire")
	}
	gallusNear(t, e1.res(), 37.5)
	gallusNear(t, e2.res(), 50.0)
	wantHit := op.atk() * (100.0 - 37.5) / 100.0
	gallusNear(t, 1e5-e1.hp, wantHit)
	gallusNear(t, 1e5-e2.hp, 0)

	// Attack 2 at t=3.0: prioritizes e2 (no debuff) over e1 (already debuffed).
	now = 3.0
	if !h.PerformAttack(op, ops, enemies, op.atk(), now, v) {
		t.Fatal("expected attack 2 to fire")
	}
	gallusNear(t, e2.res(), 37.5)
	gallusNear(t, 1e5-e2.hp, wantHit)

	// At t=12.0: e1's debuff expired (until=11.0), e2's still active (until=13.0).
	now = 12.0
	gallusNear(t, e1.res(), 50.0)
	gallusNear(t, e2.res(), 37.5)

	// Negative control: after 20s window (t=21.0), no new debuff is applied and
	// target priority reverts to normal progress ordering.
	now = 21.0
	e1HPBefore := e1.hp
	if !h.PerformAttack(op, ops, enemies, op.atk(), now, v) {
		t.Fatal("expected attack after window to fire")
	}
	gallusNear(t, e1.res(), 50.0)
	gallusNear(t, e2.res(), 50.0)
	gallusNear(t, e1HPBefore-e1.hp, op.atk()*0.5)

	// OnExit cleans state and removes any active RES modifier.
	h.OnExit(op, now, v)
	if op.handlerState != nil {
		t.Fatal("expected handlerState to be nil after OnExit")
	}
}

func TestGallusDecodeRejectsInvalid(t *testing.T) {
	if _, err := gallusDecode(nil); err == nil {
		t.Fatal("expected error for nil source")
	}
	badElite := &PluginSourceSpec{
		ConsumerImplemented: true,
		CharID:              gallusCharID,
		Elite:               1,
		Level:               1,
		Potential:           1,
	}
	if _, err := gallusDecode(badElite); err == nil {
		t.Fatal("expected error for Elite=1 on 1-star robot")
	}
	badMod := &PluginSourceSpec{
		ConsumerImplemented: true,
		CharID:              gallusCharID,
		Elite:               0,
		Level:               30,
		Potential:           1,
		ModuleID:            "uniequip_002_fake",
		ModuleLevel:         1,
	}
	if _, err := gallusDecode(badMod); err == nil {
		t.Fatal("expected error for unexpected module")
	}
}
