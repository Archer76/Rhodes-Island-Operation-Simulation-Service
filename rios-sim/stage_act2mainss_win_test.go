package main

import (
	"encoding/json"
	"testing"
)

func TestAct2MainSSH154Clear(t *testing.T) {
	out, err := BuildSpecFull("H15-4", "", BuildSpecQuery{AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err = json.Unmarshal(mustJSON(out.Spec), &s); err != nil {
		t.Fatal(err)
	}
	// Keep the entire production timeline, routes, stats and boss mechanics.
	// A controlled attacker isolates clearance from roster and solver choices.
	op := OperatorSpec{CharID: "test_clear", Name: "clear", Cell: [2]int{1, 1}, MaxHP: 1e8, ATK: 1e6, AttackInterval: 0.1, DamageType: "PHYSICAL", SplashRadius: 15, SplashScale: 1, SplashDamageScale: 1}
	for x := 0; x < 14; x++ {
		for y := 0; y < 10; y++ {
			op.Range = append(op.Range, [2]int{x, y})
		}
	}
	s.Operators = []OperatorSpec{op}
	s.Deploys = []DeploySpec{{Index: 0, CharID: op.CharID}}
	var carrier, boss string
	for _, e := range s.Spawns {
		switch e.EnemyID {
		case act2MainMobMpprhd:
			carrier = e.Name
			if !e.NotCountInTotal || e.LifeCost != 0 || e.Legs[0].Kind != "wait" {
				t.Fatal("missing non-primary carrier")
			}
		case "enemy_1564_mpprts":
			boss = e.Name
		}
	}
	v, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	killed := false
	for _, ev := range v.Events {
		if ev.Kind == "kill" {
			if ev.Who == boss {
				killed = true
			}
			if ev.Who == carrier {
				t.Fatal("carrier killed")
			}
		}
	}
	if carrier == "" || boss == "" || !killed || v.SpawnsPlaced != len(s.Spawns) || !v.Won || v.Leaks != 0 || starsOf(v) != 3 || len(v.LeakEvents)+len(v.LeakPaths) > 0 {
		t.Fatalf("boss killed=%t placed=%d won=%t kills=%d elapsed=%v leaks=%v left=%v", killed, v.SpawnsPlaced, v.Won, v.Kills, v.Elapsed, v.LeakEvents, v.Remnants)
	}
}

func TestAct2MainSS1520WeakNodeExempt(t *testing.T) {
	out, err := BuildSpecFull("15-20", "", BuildSpecQuery{AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err = json.Unmarshal(mustJSON(out.Spec), &s); err != nil {
		t.Fatal(err)
	}
	foundWeak := false
	for _, e := range s.Spawns {
		if e.EnemyID == "enemy_10082_mpweak" {
			foundWeak = true
			if !e.NotCountInTotal || e.LifeCost != 0 {
				t.Fatalf("enemy_10082_mpweak must be exempt: NotCountInTotal=%v LifeCost=%d", e.NotCountInTotal, e.LifeCost)
			}
		}
	}
	if !foundWeak {
		t.Fatal("expected enemy_10082_mpweak in 15-20 spawns")
	}
}

func TestNotCountInTotal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flag  bool
		cost  int
		speed float64
		won   bool
		leaks int
	}{
		{"primary", false, 0, 0, false, 0}, {"primaryGoal", false, 0, 10, true, 1}, {"exempt", true, 0, 0, true, 0}, {"exemptGoal", true, 0, 100, true, 0}, {"positive", true, 1, 10, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := SpawnSpec{Name: "target", HP: 100, Interval: 1, NotCountInTotal: tc.flag, LifeCost: tc.cost, MoveSpeed: tc.speed, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 0}, {1, 0}}, Length: 1}}}
			s := Spec{Stage: "test", FPS: 30, SpeedScale: 1, Life: 3, MaxTime: 2, CostTime: 1, Spawns: []SpawnSpec{e}}
			v, err := runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			if v.Won != tc.won || v.Leaks != tc.leaks || len(v.LeakEvents) != tc.leaks || len(v.LeakPaths) != tc.leaks || v.Life != 3-tc.cost {
				t.Fatalf("won=%t life=%d leaks=%d events=%v", v.Won, v.Life, v.Leaks, v.LeakEvents)
			}
		})
	}
}
func TestNotCountInTotalOverwrite(t *testing.T) {
	lib, err := LoadEnemyLibrary()
	if err != nil {
		t.Fatal(err)
	}
	const id = "enemy_1576_spbell"
	st, err := lib.At(id, 0)
	if err != nil || !st.NotCountInTotal || *st.LifePointReduce != 1 {
		t.Fatalf("bell: %v %v", st, err)
	}
	changed, err := lib.WithOverwrite(id, 0, map[string]json.RawMessage{"notCountInTotal": mustJSON(map[string]bool{"m_defined": true, "m_value": false})})
	if err != nil || changed.NotCountInTotal || !st.NotCountInTotal {
		t.Fatalf("override failed: %v", err)
	}
}

func TestBetaSplash(t *testing.T) {
	op := OperatorSpec{CharID: "splash", Name: "splash", Cell: [2]int{1, 1}, Range: [][2]int{{2, 1}}, MaxHP: 10000, ATK: 10000, AttackInterval: 1, DamageType: "PHYSICAL", SplashRadius: 1.5, SplashScale: 1, SplashDamageScale: 1}
	stationary := func(x float64) []LegSpec {
		return []LegSpec{{Kind: "walk", Points: [][2]float64{{x, 1}, {x + 1, 1}}, Length: 1}}
	}
	s := Spec{Stage: "test", FPS: 30, Life: 3, CostTime: 1, SpeedScale: 1, MaxTime: 9, Operators: []OperatorSpec{op}, Deploys: []DeploySpec{{CharID: op.CharID}}, Spawns: []SpawnSpec{
		{Name: "anchor", HP: 1e6, Interval: 1, Legs: stationary(2)},
		{EnemyID: act2MainMobMpplai2, Name: "beta", HP: 1000, Interval: 1, Legs: stationary(3)},
	}}
	v, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range v.Events {
		if ev.Kind == "kill" && ev.Who == "beta" && ev.T >= 5 && ev.T < 7 {
			return
		}
	}
	t.Fatalf("expected conversion after four splashes and two seconds: %v", v.Events)
}
