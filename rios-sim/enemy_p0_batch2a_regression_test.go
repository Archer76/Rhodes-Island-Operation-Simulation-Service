package main

import (
	"context"
	"encoding/json"
	"testing"
)

func batch2Spec(t *testing.T, stage string) *Spec {
	t.Helper()
	b, err := BuildSpecFull(stage, "", BuildSpecQuery{AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err = json.Unmarshal(mustJSON(b.Spec), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func batch2Run(t *testing.T, s *Spec) *Verdict {
	t.Helper()
	v, err := runSimContext(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func batch2Op(s *Spec, cell [2]int, hp, atk float64) {
	s.CostInit = 99
	s.Operators = []OperatorSpec{{CharID: "char_test_guard", Name: "guard", Cell: cell, Range: [][2]int{cell}, MaxHP: hp, ATK: atk, BlockCnt: 1, AttackInterval: 1, DamageType: "TRUE"}}
	s.Deploys = []DeploySpec{{Index: 0, CharID: "char_test_guard"}}
}

func batch2Static(id string, x, y float64) SpawnSpec {
	return SpawnSpec{EnemyID: id, Name: id, HP: 10000, ATK: 150, Interval: 1, DamageType: "PHYSICAL", LifeCost: 1, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{x, y}}}}}
}

func batch2Events(v *Verdict, kind string) int {
	n := 0
	for _, e := range v.Events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestP0Batch2A_Larva(t *testing.T) {
	for _, c := range []struct {
		cell   [2]int
		atk    float64
		deaths int
	}{{[2]int{10, 1}, 0, 1}, {[2]int{2, 1}, 0, 0}, {[2]int{10, 1}, 50000, 0}} {
		s := batch2Spec(t, "main_11-06")
		s.MaxTime = 5
		s.Spawns = []SpawnSpec{batch2Static("enemy_1147_dshond", 0, 0)}
		batch2Op(s, c.cell, 120, c.atk)
		s.Operators[0].Range = [][2]int{{10, 2}}
		v := batch2Run(t, s)
		if v.Deployed != 1 || v.OperatorDeaths != c.deaths || c.atk > 0 && batch2Events(v, "ch11_larva_release") != 1 {
			t.Errorf("%+v deaths %d events %v", c, v.OperatorDeaths, v.Events)
		}
	}
}

func TestP0Batch2A_LarvaCoordinates(t *testing.T) {
	s := batch2Spec(t, "main_11-06")
	s.MaxTime = 5
	s.MechConfig[mainVictoriaID] = mustJSON(mainVictoriaConfig{Enabled: true, Chapter: 11, Larvas: [][2]int{{3, 3}, {3, 5}}})
	s.Spawns = []SpawnSpec{batch2Static("enemy_1147_dshond", 0, 0)}
	batch2Op(s, [2]int{3, 4}, 300, 0)
	if v := batch2Run(t, s); v.Deployed != 1 || v.OperatorDeaths != 0 {
		t.Fatal("overlapping erosion should not stack")
	}
	s.Operators[0].MaxHP = 200
	if v := batch2Run(t, s); v.OperatorDeaths != 1 {
		t.Fatal("coordinate-only larvae did not apply erosion")
	}
}

func TestP0Batch2A_Reeds(t *testing.T) {
	for _, c := range []struct {
		stage string
		x     float64
		lit   bool
	}{{"act22side_06", 3, true}, {"act22side_06", 1, false}, {"main_12-14", 3, false}} {
		s := batch2Spec(t, c.stage)
		// P0-14 gates generic-stub activities like act22side_06; strip only the
		// generic-activity gate here so this test exercises burning_reeds runtime wiring.
		filtered := s.Mechanisms[:0]
		for _, m := range s.Mechanisms {
			if m != "enemy.genericActivity" {
				filtered = append(filtered, m)
			}
		}
		s.Mechanisms = filtered
		delete(s.MechConfig, "enemy.genericActivity")
		s.MaxTime = 4
		s.Spawns = []SpawnSpec{batch2Static(victoriaCh12Duskls, c.x, 3)}
		batch2Op(s, [2]int{int(c.x), 3}, 5000, 0)
		v := batch2Run(t, s)
		if v.Deployed != 1 || (batch2Events(v, "duskls_reed_burn") > 0) != c.lit {
			t.Errorf("%+v events %v config %s", c, v.Events, s.MechConfig["act22sre"])
		}
	}
}

func TestP0Batch2A_Shield(t *testing.T) {
	for _, override := range []int{-1, 0, 1} {
		s := batch2Spec(t, "main_15-01")
		var cfg act2MainMechConfig
		if err := json.Unmarshal(s.MechConfig[act2MainID], &cfg); err != nil || cfg.AsclShieldHP != 7000 {
			t.Fatalf("shield %g err %v", cfg.AsclShieldHP, err)
		}
		if override == 0 {
			s.MechConfig = nil
			s.Mechanisms = nil
		}
		if override == 1 {
			cfg.AsclShieldHP = 1
			s.MechConfig[act2MainID] = mustJSON(cfg)
		}
		s.MaxTime = 4
		s.Spawns = []SpawnSpec{batch2Static("enemy_1566_mpascl", 3, 3)}
		batch2Op(s, [2]int{3, 3}, 5000, 1000)
		v := batch2Run(t, s)
		if v.Deployed != 1 || (v.DamageDealt > 0) != (override == 1) {
			t.Errorf("override %d damage %g events %v", override, v.DamageDealt, v.Events)
		}
	}
}

func TestP0Batch2A_ShieldBlackboard(t *testing.T) {
	s := batch2Spec(t, "main_15-01")
	s.MechConfig = nil
	s.Mechanisms = nil
	s.MaxTime = 4
	sp := batch2Static("enemy_1566_mpascl", 3, 3)
	sp.RawSources = []EnemyRawSource{{Kind: "stage_overwrite", EnemyID: sp.EnemyID, Raw: json.RawMessage(`{"talentBlackboard":[{"key":"Shield.hp_ratio","value":0.1}]}`)}}
	s.Spawns = []SpawnSpec{sp}
	batch2Op(s, [2]int{3, 3}, 5000, 1000)
	if v := batch2Run(t, s); v.DamageDealt <= 0 {
		t.Fatal("stage shield ratio should allow breaking shield on first hit")
	}
}

func TestP0Batch2A_Grab(t *testing.T) {
	for _, stage := range []string{"15-20", "H15-4"} {
		s := batch2Spec(t, stage)
		s.MaxTime = 46
		s.Life = 99
		v := batch2Run(t, s)
		if batch2Events(v, "mpprhd_grab") == 0 || batch2Events(v, "mpprhd_drop") == 0 {
			t.Errorf("%s no grab/drop %v", stage, v.Events)
		}
	}
}

func TestP0Batch2A_Angry(t *testing.T) {
	s := batch2Spec(t, "H15-4")
	s.MaxTime = 46
	s.Life = 99
	batch2Op(s, [2]int{6, 2}, 100000, 0)
	v := batch2Run(t, s)
	if batch2Events(v, "mpprhd_angry") != 1 {
		t.Errorf("expected one failed drop: %v", v.Events)
	}
}

func TestP0Batch2A_Synth(t *testing.T) {
	s := batch2Spec(t, "act52side_05")
	s.CostInit = 99
	s.MaxTime = 10
	s.Spawns = []SpawnSpec{batch2Static("enemy_1147_dshond", 0, 0)}
	batch2Op(s, [2]int{2, 4}, 5000, 5000)
	s.Operators[0].Range = [][2]int{{2, 5}}
	s.Operators[0].AttackInterval = 0.2
	s.SkillUses = []SkillUseSpec{{Time: 5.5, Cell: [2]int{2, 5}}, {Time: 6, Cell: [2]int{2, 5}}}
	v := batch2Run(t, s)
	if v.Kills != 3 || v.Leaks != 0 || batch2Events(v, "act52_spksum_activate") != 1 {
		t.Errorf("kills %d events %v leaks %d", v.Kills, v.Events, v.Leaks)
	}
}
