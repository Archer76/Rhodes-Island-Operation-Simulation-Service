package main

import (
	"encoding/json"
	"math"
	"rios-sim/core"
	"testing"
)

func TestRosterTrustRoundTrip(t *testing.T) {
	r, err := core.ParseRosterBlob([]byte(`[{"name":"A","id":"char_A","elite":2,"level":60,"trust":31.5}]`), "test")
	if err != nil {
		t.Fatal(err)
	}
	p := planFromState("H11-4", []CandidateRow{{Operator: "A", Direction: "Left"}}, &r)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(mustJSON(p), &raw); err != nil {
		t.Fatal(err)
	}
	p, err = core.ParsePlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	d := p.Deploys[0]
	if d.Trust == nil || *d.Trust != 31.5 {
		t.Fatal("lost fractional trust")
	}
	for _, v := range []float64{31.5, 0} {
		d.Trust = nil
		if v == 0 {
			d.Trust = &v
		}
		e, err := ResolveLoadout(d, r)
		if err != nil || e.Trust == nil || *e.Trust != v {
			t.Fatalf("trust=%v err=%v", e.Trust, err)
		}
	}
}

// Public copilot 92667, with full trust and level 3 for the specified modules.
func TestH11SteamKnightProduction(t *testing.T) {
	var deps []map[string]any
	for _, d := range []struct {
		name, id, dir   string
		x, y, slot, lvl int
	}{
		{"怒潮凛冬", "headb2", "Right", 3, 4, 2, 60},
		{"遥", "haruka", "Right", 3, 3, 2, 60},
		{"乌尔比安", "ulpia", "Left", 10, 4, 2, 90},
		{"歌蕾蒂娅", "glady", "Down", 4, 2, 1, 60},
		{"圣聆初雪", "sbell2", "Down", 8, 2, 2, 90},
	} {
		deps = append(deps, map[string]any{"operator": d.name, "position": [2]int{d.x, d.y}, "direction": d.dir, "skill": d.slot, "skill_level": 10, "mastery": 3, "auto_skill": d.id == "haruka", "potential": 1, "elite": 2, "level": d.lvl, "module": "uniequip_002_" + d.id, "module_level": 3, "trust": 100})
	}
	raw := mustJSON(map[string]any{"stage": "H11-4", "deploys": deps})
	b, err := BuildSpecFull("H11-4", "", BuildSpecQuery{Plan: raw, AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err = json.Unmarshal(mustJSON(b.Spec), &s); err != nil {
		t.Fatal(err)
	}
	var cfg mainVictoriaConfig
	if err := json.Unmarshal(s.MechConfig[mainVictoriaID], &cfg); err != nil {
		t.Fatal(err)
	}
	if len(s.Spawns) != 38 || cfg.H11 == nil || len(cfg.H11.Branches) != 4 {
		t.Fatal("invalid H11-4 stage")
	}
	v, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	if v.Life != 3 || v.Kills != 42 || v.Deployed != 5 || len(v.DeployRejected)+len(v.CostDenied) != 0 || mrCountEvents(v, "ch11_larva_release") != 4 {
		t.Fatalf("life=%d kills=%d deployed=%d", v.Life, v.Kills, v.Deployed)
	}
	var start, enter, land float64
	casts := 0
	for _, e := range v.Events {
		switch e.Kind {
		case "skill":
			if e.Who == "遥" {
				casts++
			}
		case "stmkgt_rebirth":
			start = e.T
		case "stmkgt_p2_enter":
			enter = e.T
		case "stmkgt_herobomb_land":
			if enter > 0 && land == 0 {
				land = e.T
			}
		}
	}
	if casts != 2 || start == 0 || math.Abs(enter-start-8) > 1e-6 || math.Abs(land-enter-13.5) > 1e-6 {
		t.Fatal(casts, start, enter, land)
	}
	delete(s.MechConfig, mainVictoriaID)
	if len(specMechanismGaps(&s)) == 0 {
		t.Fatal("absent H11-4 configuration accepted")
	}
}
