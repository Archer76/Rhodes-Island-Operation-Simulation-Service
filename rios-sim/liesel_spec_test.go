package main

import (
	"encoding/json"
	"fmt"
	"math"

	"testing"
)

func buildLieselOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "复奏",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    lieselCharID,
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
	if gaps := (lieselHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (lieselHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func newLieselTestEnemy(name string, hp, res float64, pos [2]float64) *enemy {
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

func TestLieselAudit(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		for lv := 1; lv <= 10; lv++ {
			for m := 0; m <= 3; m++ {
				mod := ""
				if m > 0 {
					mod = lieselModule
				}
				o := buildLieselOp(t, 2, 80, 5, slot, lv, mod, m, [2]int{2, 2}, "Right")
				r, _ := getOperatorState[lieselRuntime](o)
				if r.talent != []float64{1.25, 1.25, 1.30, 1.35}[m] {
					t.Fatalf("%+v", r)
				}
			}
		}
	}
}

func TestLieselProduction(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":     lieselCharID,
					"name":       "复奏",
					"elite":      2,
					"level":      80,
					"potential":  1,
					"trust":      100,
					"skillLevel": 7,
					"mastery": map[string]int{
						"skchr_liesel_1": 3,
						"skchr_liesel_2": 3,
					},
				}
				entry["module"] = lieselBadge
				if level > 0 {
					entry["module"] = lieselModule
				}
				entry["moduleLevel"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"复奏","position":[5,2],"direction":"Down","time":0,"skill":%d,"auto_skill":true}]}`, slot)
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
				spec.CostInit = 99 // Isolate combat from opening DP constraints.
				v, err := runSim(&spec)
				if err != nil || v == nil {
					t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
				}
				if v.DamageDealt <= 0 {
					t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
				}
				skillUsed := false
				for _, ev := range v.Events {
					if ev.Kind == "skill" && ev.Who == "复奏" {
						skillUsed = true
						break
					}
				}
				if !skillUsed {
					t.Fatalf("expected skill activation event for 复奏, events=%+v", v.Events)
				}
			})
		}
	}
}
func TestLieselSplash(t *testing.T) {
	for _, n := range []int{2, 3} {
		o := buildLieselOp(t, 2, 80, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")
		r, _ := getOperatorState[lieselRuntime](o)
		es := make([]*enemy, n)
		for i := range es {
			es[i] = newLieselTestEnemy("dummy", 5000, 0, [2]float64{3, 2})
		}
		v := &Verdict{}
		r.splash(o, es[0], es, 100, true, 0, v)
		want := 180.
		if n == 3 {
			want *= 1.2
		}
		if math.Abs(es[0].hp-5000+want) > 1e-6 {
			t.Fatal(es[0].hp)
		}
		(lieselHandler{}).Tick([]*operator{o}, es, 1, 6, nil, v)
		if math.Abs(es[0].hp-5000+want+210) > 1e-6 {
			t.Fatal(es[0].hp)
		}
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, lieselSourceKey)
		s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown","value":1}]}`)
		if len(lieselGaps(s, "test", 0)) == 0 {
			t.Fatal("unknown key accepted")
		}
	}
}

func TestLieselChargesAndModule(t *testing.T) {
	base := buildLieselOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	for level := 1; level <= 3; level++ {
		o := buildLieselOp(t, 2, 80, 1, 1, 10, lieselModule, level, [2]int{2, 2}, "Right")
		if o.spec.DeployCost != base.spec.DeployCost-8 {
			t.Fatalf("cost %d -> %d", base.spec.DeployCost, o.spec.DeployCost)
		}
	}
	sk := base.spec.Skill
	if sk.MaxCharge != 2 {
		t.Fatal(sk.MaxCharge)
	}
	base.sp = 2 * sk.SPCost
	h := lieselHandler{}
	h.PerformAttack(base, nil, nil, 100, 0, nil)
	if base.sp != 2*sk.SPCost {
		t.Fatal("spent while idle")
	}
	e := newLieselTestEnemy("dummy", 1000, 0, [2]float64{3, 2})
	for i, want := range []float64{790, 580, 480} {
		h.PerformAttack(base, nil, []*enemy{e}, 100, float64(i), nil)
		if math.Abs(e.hp-want) > 1e-6 {
			t.Fatalf("hit %d hp %v SP %v", i, e.hp, base.sp)
		}
	}
	h.OnExit(base, 3, nil)
	if _, ok := getOperatorState[lieselRuntime](base); ok {
		t.Fatal("stale runtime")
	}
}
