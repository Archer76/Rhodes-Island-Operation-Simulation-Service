package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildSnhuntTestSpec(t *testing.T, slot int, module string, level, elite, potential int) Spec {
	t.Helper()
	entry := map[string]any{
		"charId": snhuntCharID, "name": "雪猎", "elite": elite, "level": []int{50, 70, 80}[elite],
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
	plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"雪猎","position":[4,2],"direction":"Left","time":0,"skill":%d,"auto_skill":true}]}`, slot)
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

func TestSnhuntCombat(t *testing.T) {
	for slot := 1; slot <= 2; slot++ {
		for l := 0; l <= 3; l++ {
			m := snhuntModule
			if l == 0 {
				m = ""
			}
			s := buildSnhuntTestSpec(t, slot, m, l, 2, 1)
			if g := specMechanismGaps(&s); len(g) > 0 {
				t.Fatal(g)
			}
			o := s.Operators[0]
			s.CostInit = 99
			s.MaxTime = 4
			s.Spawns = []SpawnSpec{{Name: "dummy", EnemyID: "enemy_dummy", HP: 99999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}}
			s.Operators[0].Skill.InitSP = o.Skill.SPCost
			v, err := runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			want := []float64{1.8, 1.8, 1.95, 2.05}[l] + 1.2*2 + 1.2
			if slot == 2 {
				want = []float64{1.8, 1.8, 1.95, 2.05}[l] + 1.8*2 + 1.2*2
			}
			if math.Abs(v.DamageDealt/o.ATK-want) > .001 {
				t.Fatalf("S%d L%d got %v want %v events %v skill %+v", slot, l, v.DamageDealt/o.ATK, want, v.Events, o.Skill)
			}
		}
	}
}

func TestSnhuntReloadAndModule(t *testing.T) {
	run := func(module string, modLvl int) (reloads, hits int) {
		s := buildSnhuntTestSpec(t, 1, module, modLvl, 2, 1)
		s.CostInit = 99
		s.MaxTime = 18.0 // 11 actions @ 1.6s (17.6s): 8 shots + reload + 2 actions
		s.Operators[0].Skill.InitSP = 0
		s.Operators[0].Skill.SPCost = 999
		s.Spawns = []SpawnSpec{{Name: "dummy", EnemyID: "enemy_dummy", HP: 999999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}}
		v, err := runSim(&s)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range v.Events {
			switch ev.Kind {
			case "reload":
				reloads++
			case "damage":
				hits++
			}
		}
		return reloads, hits
	}
	reloads0, hits0 := run("", 0)
	reloads1, hits1 := run(snhuntModule, 1)
	// Without module: 8 shots, reload(1), 1 shot, reload(1) => 2 reloads, 9 hits.
	// With module Lv1: 8 shots, reload(+2), 2 shots => 1 reload, 10 hits.
	if reloads0 != 2 || hits0 != 9 {
		t.Fatalf("without module: got reloads=%d hits=%d, want 2/9", reloads0, hits0)
	}
	if reloads1 != 1 || hits1 != 10 {
		t.Fatalf("with module Lv1: got reloads=%d hits=%d, want 1/10", reloads1, hits1)
	}
}

func TestSnhuntS2StationaryAndColdFreeze(t *testing.T) {
	// Stationary enemy ("wait" leg) triggers atk_scale_2 (2.1 at L7).
	s := buildSnhuntTestSpec(t, 2, "", 0, 2, 1)
	o := s.Operators[0]
	s.CostInit = 99
	s.MaxTime = 0.5
	s.Operators[0].Skill.InitSP = o.Skill.SPCost
	s.Spawns = []SpawnSpec{{Name: "turret", EnemyID: "enemy_dummy", HP: 99999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "wait", Points: [][2]float64{{2, 2}}, Seconds: 10}}}}
	v, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	wantStationary := 1.8 + 2.1*2
	if math.Abs(v.DamageDealt/o.ATK-wantStationary) > .001 {
		t.Fatalf("S2 stationary got %v want %v", v.DamageDealt/o.ATK, wantStationary)
	}

	// Moving enemy hit by 2 consecutive S2 charges:
	// Charge 1 applies Cold (moving => 1.8*2), Charge 2 upgrades Cold -> Freeze (stationary => 2.1*2).
	s2 := buildSnhuntTestSpec(t, 2, "", 0, 2, 1)
	o2 := s2.Operators[0]
	s2.CostInit = 99
	s2.MaxTime = 0.5
	s2.Operators[0].Skill.InitSP = o2.Skill.SPCost * 2
	s2.Spawns = []SpawnSpec{{Name: "runner", EnemyID: "enemy_dummy", HP: 99999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}}
	v2, err := runSim(&s2)
	if err != nil {
		t.Fatal(err)
	}
	wantDouble := (1.8 + 1.8*2) + (1.8 + 2.1*2)
	if math.Abs(v2.DamageDealt/o2.ATK-wantDouble) > .001 {
		t.Fatalf("S2 double charge cold->freeze got %v want %v", v2.DamageDealt/o2.ATK, wantDouble)
	}
}

func TestSnhuntElitePotentialAndBadge(t *testing.T) {
	cases := []struct {
		name      string
		slot      int
		module    string
		modLvl    int
		elite     int
		potential int
		wantT1    float64
	}{
		{name: "E0_S1", slot: 1, elite: 0, potential: 1, wantT1: 0},
		{name: "E1_Pot1", slot: 1, elite: 1, potential: 1, wantT1: 1.5},
		{name: "E1_Pot5", slot: 1, elite: 1, potential: 5, wantT1: 1.55},
		{name: "E2_Badge_Pot5", slot: 1, module: snhuntBadge, modLvl: 0, elite: 2, potential: 5, wantT1: 1.85},
		{name: "E2_Mod3_Pot5", slot: 1, module: snhuntModule, modLvl: 3, elite: 2, potential: 5, wantT1: 2.1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := buildSnhuntTestSpec(t, tc.slot, tc.module, tc.modLvl, tc.elite, tc.potential)
			if g := specMechanismGaps(&s); len(g) > 0 {
				t.Fatalf("unexpected gaps: %+v", g)
			}
			o := s.Operators[0]
			s.CostInit = 99
			s.MaxTime = 2.0
			s.Operators[0].Skill.InitSP = o.Skill.SPCost
			s.Spawns = []SpawnSpec{{Name: "dummy", EnemyID: "enemy_dummy", HP: 99999, Weight: 3, MoveSpeed: .01, Interval: 99, LifeCost: 1, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 2}, {3, 2}}, Length: 1}}}}
			v, err := runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			want := tc.wantT1 + 1.2*2.0
			if math.Abs(v.DamageDealt/o.ATK-want) > .001 {
				t.Fatalf("got %v want %v", v.DamageDealt/o.ATK, want)
			}
		})
	}
}
