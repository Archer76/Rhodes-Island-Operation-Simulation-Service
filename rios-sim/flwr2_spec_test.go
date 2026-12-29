package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func TestFlwr2Production(t *testing.T) {
	// These protection checks require damage on the attack frame.
	restore := setTestProjectileCatalog(&ProjectileCatalog{Enemies: map[string]*UnitAttackProfile{"dummy_hitscan": {AttackKind: UnitAttackInstant}}})
	defer restore()
	for slot := 1; slot <= 2; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":       flwr2CharID,
					"name":         "撷英调香师",
					"elite":        2,
					"level":        80,
					"potential":    1,
					"trust":        100,
					"mainSkillLvl": 7,
					"mastery": map[string]int{
						"skchr_flwr2_1": 3,
						"skchr_flwr2_2": 3,
					},
				}
				entry["module"] = flwr2Badge
				if level > 0 {
					entry["module"] = flwr2Module
				}
				entry["module_level"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"撷英调香师","position":[5,2],"direction":"Down","time":0,"skill":%d,"auto_skill":true}]}`, slot)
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
				spec.CostInit = 99
				o := &spec.Operators[0]
				src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](*o, flwr2SourceKey)
				if src.ModuleLevel != level {
					t.Fatal(src.ModuleLevel)
				}
				check := func(label string, got, want float64) {
					t.Helper()
					if math.Abs(got-want) > 1e-5 {
						t.Errorf("%s got %g want %g", label, got, want)
					}
				}
				n := 1
				if level > 0 {
					n = 2
				}
				protect := []float64{.14, .14, .18, .20}[level]
				// The fixture specifies full trust (+50 ATK), on top of the module bonus.
				check("module ATK", o.ATK, 420+50+[]float64{0, 25, 40, 50}[level])

				spec.MaxTime = 7
				spec.Deploys[0].AutoSkill = false
				point := [2]float64{5, 3}
				e := SpawnSpec{EnemyID: "dummy_hitscan", Name: "dummy", HP: 1e6, DEF: 10000, RES: 20, Interval: 1, ATK: 200, AttackRange: 5, DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackTimes: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{point, {5, 4}}, Length: 1}}}
				spec.Spawns = []SpawnSpec{e, e}
				for i := range spec.Spawns {
					spec.Spawns[i].ATK = 0
				}
				v, err := runSim(&spec)
				if err != nil {
					t.Fatal(err)
				}
				if slot == 1 {
					check("four arts volleys", v.DamageDealt, 4*.8*o.ATK*float64(n))
					if o.Skill.MaxCharge != 2 {
						t.Fatal("missing S1 charge")
					}
				} else {
					check("passive healing replaces attacks", v.DamageDealt, 0)
					spec.MaxTime = 34
					later, err := runSim(&spec)
					if err != nil || later.DamageDealt <= 0 {
						t.Fatalf("no arts after S2 expiry: %v", err)
					}
					spec.MaxTime = 7
				}
				if slot == 2 {
					e.ATK = 160
				}
				spec.Spawns = []SpawnSpec{e, e}
				spec.Deploys[0].AutoSkill = true

				for i, c := range [][2]int{{5, 3}, {6, 3}} {
					name := fmt.Sprint("ally", i)
					spec.Operators = append(spec.Operators, OperatorSpec{Name: name, CharID: name, Cell: c, MaxHP: 10000, DEF: 100, ATK: 100, AttackInterval: 1, DamageType: "MAGIC", Range: [][2]int{{5, 3}}, HPDrainPerSec: .01})
					spec.Deploys = append(spec.Deploys, DeploySpec{Index: i + 1, CharID: name})
				}
				if slot == 2 && level == 0 {
					spec.Operators[1].HPDrainPerSec = 0
				}
				v, err = runSim(&spec)
				if err != nil {
					t.Fatal(err)
				}

				var heals []Event
				for _, ev := range v.Events {
					if ev.Kind == "flwr2_heal" {
						heals = append(heals, ev)
					}
				}
				if slot == 1 {
					if len(heals) != n {
						t.Fatal(heals)
					}
					for _, h := range heals {
						check("instant", h.T, 0)
						check("S1", h.Heal.Want, 5*o.ATK)
					}
					// A second cast measures missing HP after the first cast's DEF buff.
					spec.Operators = spec.Operators[:2]
					spec.Deploys = spec.Deploys[:2]
					spec.MaxTime = 9.5
					v, err = runSim(&spec)
					if err != nil {
						t.Fatal(err)
					}
					for _, ev := range v.Events {
						if ev.Kind == "flwr2_heal" && ev.T > 0 {
							check("recharge", ev.T, 9)
							check("drain plus nine pairs of protected hits", ev.Heal.Got, 900+18*(200-125)*(1-protect))
							return
						}
					}
					t.Fatal("missing second heal")
				}
				if len(heals) != 6*n {
					t.Fatal(heals)
				}
				check("S2 interval", heals[n].T-heals[0].T, 32./30)
				check("trait", heals[0].Heal.Want, .75*o.ATK)
				check("scaled protection", heals[0].Heal.Got, 100*32./30+120*(1-2*protect))
				check("refreshed drain", heals[n].Heal.Got, 200*32./30+120*(1-2*protect))
				// Each ally attacks seven times, with six attacks buffed per healed ally.
				check("S2 ally ATK", v.DamageDealt, .8*(1400+6*30*float64(n)))
			})
		}
	}
}

func TestFlwr2Protection(t *testing.T) {
	p := &operator{spec: OperatorSpec{CharID: flwr2CharID, MaxHP: 100, Range: [][2]int{{1, 1}}}, hp: 50}
	a := &operator{spec: OperatorSpec{MaxHP: 200}, hp: 100, cell: [2]float64{1, 1}}
	ops := []*operator{p, a}
	p.sim = &simCtx{ops: &ops, hasFlwr2: true}
	a.sim = p.sim
	setOperatorState(p, &flwr2Runtime{protect: .14})
	if flwr2Protection(a) != .14 || flwr2Protection(p) != 0 {
		t.Fatal("equal HP ratios or self exclusion")
	}
	a.hp++
	if flwr2Protection(a) != 0 {
		t.Fatal("higher ratio")
	}
	a.hp = 80
	a.cell[0] = 2
	if flwr2Protection(a) != 0 {
		t.Fatal("outside range")
	}
	a.cell[0] = 1
	p.retreated = true
	if flwr2Protection(a) != 0 {
		t.Fatal("retreated source")
	}
}
