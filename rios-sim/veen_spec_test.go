package main

import (
	"encoding/json"
	"fmt"
	"math"

	"testing"
)

func buildVeenOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "维伊",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    veenCharID,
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
	if gaps := (veenHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (veenHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func newVeenTestEnemy(name string, hp, res float64, pos [2]float64) *enemy {
	return &enemy{
		spec: SpawnSpec{
			Name: name,
			HP:   hp,
			RES:  res,
		},
		hp:        hp,
		position:  pos,
		deathTime: -1,
		rebornAt:  -1,
	}
}

func TestVeenAudit(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		for lv := 1; lv <= 10; lv++ {
			for m := 0; m <= 3; m++ {
				mod := ""
				if m > 0 {
					mod = veenModule
				}
				o := buildVeenOp(t, 2, 90, 5, slot, lv, mod, m, [2]int{2, 2}, "Right")
				r, _ := getOperatorState[veenRuntime](o)
				if r.atk != .12 || r.value != []float64{90, 90, 100, 120}[m] || r.cap != []int{3, 3, 4, 4}[m] {
					t.Fatalf("%+v", r)
				}
			}
		}
	}
}

func TestVeenProduction(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":     veenCharID,
					"name":       "维伊",
					"elite":      2,
					"level":      90,
					"potential":  1,
					"trust":      100,
					"skillLevel": 7,
					"mastery": map[string]int{
						"skchr_veen_3": 3, "skchr_veen_1": 3,
						"skchr_veen_2": 3,
					},
				}
				entry["module"] = veenBadge
				if level > 0 {
					entry["module"] = veenModule
				}
				entry["moduleLevel"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"维伊","position":[3,3],"direction":"Down","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
				skillUsed := false
				for _, ev := range v.Events {
					if ev.Kind == "skill" && ev.Who == "维伊" {
						skillUsed = true
						break
					}
				}
				if !skillUsed {
					t.Fatalf("expected skill activation event for 维伊, events=%+v", v.Events)
				}
			})
		}
	}
}

func veenNear(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func TestVeenStorageAndDot(t *testing.T) {
	h := veenHandler{}
	o := buildVeenOp(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	r, _ := getOperatorState[veenRuntime](o)
	v := &Verdict{}
	base := o.spec.ATK
	veenNear(t, o.interval(), 300.0/115)
	o.skillActive = true
	veenNear(t, o.interval(), 300.0/215)
	for i := 1; i <= 10; i++ {
		h.PerformAttack(o, nil, nil, o.atk(), float64(i), v)
		if r.stored != min(i, 9) {
			t.Fatal(r.stored)
		}
		if i < 3 {
			veenNear(t, o.atk(), base)
		} else {
			veenNear(t, o.atk(), base*1.10)
			veenNear(t, o.interval(), 1.5)
		}
	}
	if !veenFullIdle(o, nil, 10) {
		t.Fatal("full charge should wait")
	}
	e := newVeenTestEnemy("a", 1e6, 20, [2]float64{3, 2})
	es := []*enemy{e}
	h.PerformAttack(o, nil, es, o.atk(), 11, v)
	veenNear(t, v.DamageDealt, base*11*.8)
	if r.stored != 0 || r.dots[e].stacks != 3 || r.target(o, es, 12) != nil {
		t.Fatal("volley or exclusion")
	}
	h.PerformAttack(o, nil, es, o.atk(), 12, v)
	if r.stored != 1 {
		t.Fatal("excluded target did not allow storage")
	}
	for i := 1; i <= 5; i++ {
		h.Tick([]*operator{o}, es, 1, 11+float64(i), nil, v)
		veenNear(t, v.DamageDealt, base*11*.8+float64(i)*216)
	}
	if r.target(o, es, 16) != e {
		t.Fatal("target still excluded")
	}
	if o.probRNG != nil {
		t.Fatal("deterministic attacks consumed RNG")
	}
	h.OnExit(o, 16, v)
	if o.handlerState != nil {
		t.Fatal("state leak")
	}
}

func TestVeenS2Volley(t *testing.T) {
	o := buildVeenOp(t, 2, 90, 1, 2, 10, veenModule, 2, [2]int{2, 2}, "Right")
	r, _ := getOperatorState[veenRuntime](o)
	o.skillActive = true
	r.stored = 1
	veenNear(t, o.interval(), 250.0/145)
	r.stored = 4
	veenNear(t, o.interval(), 250.0/130)
	e := newVeenTestEnemy("a", 1e6, 0, [2]float64{3, 2})
	v := &Verdict{}
	h := veenHandler{}
	h.PerformAttack(o, nil, []*enemy{e}, o.atk(), 1, v)
	veenNear(t, v.DamageDealt, o.spec.ATK*(3*1.1+1.55+1.70))
	if r.stacks != 5 || r.dots[e].stacks != 4 {
		t.Fatal("wrong S2 or module stacks")
	}
	veenNear(t, o.interval(), 250.0/155)
	r.stored = 9
	h.PerformAttack(o, nil, []*enemy{newVeenTestEnemy("b", 1e6, 0, [2]float64{3, 2})}, o.atk(), 2, v)
	if r.stacks != 9 {
		t.Fatal(r.stacks)
	}
	deactivate(o)
	if r.stacks != 0 {
		t.Fatal("S2 buff persisted")
	}
}

func TestVeenS3Chain(t *testing.T) {
	o := buildVeenOp(t, 2, 90, 1, 3, 10, veenModule, 3, [2]int{2, 2}, "Right")
	r, _ := getOperatorState[veenRuntime](o)
	h := veenHandler{}
	v := &Verdict{}
	o.skillActive = true
	o.ammoLeft = o.spec.Skill.Ammo
	veenNear(t, o.interval(), 300.0/295)
	a := newVeenTestEnemy("a", 1e6, 0, [2]float64{3, 2})
	b := newVeenTestEnemy("b", 1e6, 0, [2]float64{4, 2})
	es := []*enemy{a, b}
	ops := []*operator{o}
	h.PerformAttack(o, nil, es, o.atk(), 0, v)
	if o.ammoLeft != 27 || len(r.chains) != 0 {
		t.Fatal("main attack spent ammo")
	}
	r.stored = 3
	atk := o.atk()
	h.PerformAttack(o, nil, es, o.atk(), .1, v)
	if o.ammoLeft != 24 || len(r.chains) != 1 || r.chains[0].left != 3 {
		t.Fatal("bad transposition")
	}
	h.Tick(ops, es, .39, .49, nil, v)
	veenNear(t, v.DamageDealt, o.spec.ATK+atk)
	h.Tick(ops, es, .01, .5, nil, v)
	veenNear(t, 1e6-a.hp, o.spec.ATK+1.65*atk)
	h.Tick(ops, es, .4, .9, nil, v)
	veenNear(t, 1e6-b.hp, atk*2.65)
	h.Tick(ops, es, .4, 1.3, nil, v)
	if len(r.chains) != 0 || r.dots[a].stacks != 3 {
		t.Fatal("chain did not finish")
	}
	o.ammoLeft = 1
	r.stored = 3
	c := newVeenTestEnemy("c", 1e6, 0, [2]float64{3, 2})
	h.PerformAttack(o, nil, []*enemy{c}, o.atk(), 2, v)
	if o.skillActive || len(r.chains) != 1 {
		t.Fatal("last volley")
	}
	o.skillActive = true
	(&simCtx{ops: &ops}).requestSkill(SkillUseSpec{Cell: [2]int{2, 2}}, 0)
	if o.skillActive || o.skillReq {
		t.Fatal("manual stop")
	}
}

func TestVeenEarlyAndUnknown(t *testing.T) {
	for elite := 0; elite < 2; elite++ {
		o := buildVeenOp(t, elite, 50, 1, elite+1, 1, "", 0, [2]int{2, 2}, "Right")
		r, _ := getOperatorState[veenRuntime](o)
		if r.cap != 0 || r.atk != .02 || r.speed != 5 {
			t.Fatalf("%+v", r)
		}
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, veenSourceKey)
		s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"attack_speed","value":50},{"key":"unexpected","value":1}]}`)
		found := false
		for _, g := range veenGaps(s, "维伊", 0) {
			if g.Key == "unexpected" {
				found = true
			}
		}
		if !found {
			t.Fatal("unknown key escaped audit")
		}
	}
}
