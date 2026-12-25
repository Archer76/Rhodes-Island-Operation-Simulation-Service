package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildJuTestSpec(t *testing.T, slot int, module string, level, elite, potential int) Spec {
	t.Helper()
	entry := map[string]any{
		"charId": juCharID, "name": "矩", "elite": elite, "level": []int{50, 70, 80}[elite],
		"potential": potential, "mainSkillLvl": 7, "module": module, "module_level": level,
	}
	data, err := json.Marshal([]any{entry})
	if err != nil {
		t.Fatal(err)
	}
	roster, err := json.Marshal(writeTempRoster(t, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"矩","position":[4,2],"direction":"Left","time":0,"skill":%d,"auto_skill":true}]}`, slot)
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Operators) != 1 || spec.Operators[0].Skill == nil {
		t.Fatalf("expected a single operator with a bound skill, got %+v", spec.Operators)
	}
	return spec
}

func TestJuCombat(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		for l := 0; l <= 3; l++ {
			m := juModule
			if l == 0 {
				m = ""
			}
			s := buildJuTestSpec(t, slot, m, l, 2, 5)
			if g := specMechanismGaps(&s); len(g) > 0 {
				t.Fatal(g)
			}
			o := s.Operators[0]
			s.CostInit = 99
			s.MaxTime = 4
			s.Spawns = []SpawnSpec{{Name: "dummy", EnemyID: "enemy_dummy", HP: 99999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}}
			light := s.Spawns[0]
			light.Weight = 1
			light.Name = "light"
			light.DEF = 500
			s.Spawns = []SpawnSpec{light, s.Spawns[0]}
			v, err := runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			want := o.ATK
			if l > 0 {
				want *= 1.15
			}
			if math.Abs(v.DamageDealt-want) > .01 || !o.PreferHeaviest {
				t.Fatalf("%v %v got %v want %v trait %v events %v", slot, l, v.DamageDealt, want, o.PreferHeaviest, v.Events)
			}
			s.Operators[0].Skill.InitSP = o.Skill.SPCost
			s.Spawns[1].HP = 1.8 * want
			s.MaxTime = 8
			scale := 2.25
			if slot == 2 {
				scale = 1.75
				s.Spawns[1].HP *= scale
			}
			v, err = runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			var hits []Event
			dual := false
			for _, ev := range v.Events {
				if ev.Damage != nil && ev.Damage.Target == "light" && ev.T < 3 {
					dual = true
				}
				if ev.Damage != nil && ev.Damage.Target == "dummy" {
					hits = append(hits, ev)
				}
			}
			if len(hits) != 2 || dual != (slot == 2) {
				t.Fatalf("S%d L%d %v", slot, l, v.Events)
			}
			h := hits[1].Damage
			expected := want * scale * []float64{1, 1, 1.08, 1.12}[l]
			if math.Abs(h.Resolved-expected) > .01 || h.HPAfter != 1 || v.Kills != 0 {
				t.Fatalf("S%d L%d want %v got %+v %v", slot, l, expected, h, v.Events)
			}
			if slot == 2 && (hits[1].T-hits[0].T > 1.2 || hits[1].T-hits[0].T < .89) {
				t.Fatal(hits)
			}
		}
	}
}
func TestJuWound(t *testing.T) {
	s := buildJuTestSpec(t, 1, "", 0, 2, 5)
	s.CostInit = 99
	s.MaxTime = 14
	target := SpawnSpec{Name: "victim", EnemyID: "enemy_dummy", HP: 100, Weight: 3, MoveSpeed: .1, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}
	s.Spawns = []SpawnSpec{target}
	run := func() *Verdict {
		v, err := runSim(&s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := run()
	if v.Kills != 1 || v.DamageDealt != 99 || v.Elapsed < 12 || v.Elapsed > 13 {
		t.Fatalf("expiry %v %v %v", v.Elapsed, v.Kills, v.Events)
	}
	// Unslowed travel takes 10s. After the wound only 20% speed remains.
	s.MaxTime = 7
	ally := OperatorSpec{Name: "ally", CharID: "test_ju_ally", Cell: [2]int{2, 1}, Range: [][2]int{{2, 2}, {3, 2}}, MaxHP: 1000, ATK: 100, DamageType: "PHYSICAL", AttackInterval: 1, Skill: &SkillSpec{SPType: "INCREASE_WHEN_ATTACK", SPCost: 3, MaxCharge: 1, Increment: 1, Duration: 5, AutoTrigger: true}}
	s.Operators = append(s.Operators, ally)
	s.Deploys = append(s.Deploys, DeploySpec{Index: 1, CharID: ally.CharID, Time: 3, AutoSkill: true})
	target.MoveSpeed = .001
	target.Name = "survivor"
	target.HP = 99999
	target.Weight = 1
	s.Spawns = append(s.Spawns, target)
	v = run()
	for _, ev := range v.Events {
		if ev.Kind == "skill" && ev.Who == "ally" && ev.T < 5 && v.Kills == 1 {
			return
		}
	}
	t.Fatalf("missing immediate 1 attack SP + 2 killer SP: %v", v.Events)
}
