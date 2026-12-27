package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The plans contain roster-specific training and stay in the ignored output directory.
func TestSnakeLocal(t *testing.T) {
	root := os.Getenv("RIOS_REPLAY_ROOT")
	if root == "" {
		t.Skip("set RIOS_REPLAY_ROOT for local H8-4 replay")
	}
	for _, variant := range []string{"safe", "light"} {
		raw, err := os.ReadFile(filepath.Join(root, "out", "H8-4-Haruka-"+variant+".plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		out, err := BuildSpecFull("H8-4", "", BuildSpecQuery{Plan: raw, AllowDevices: true, AllowSkills: true})
		if err != nil {
			t.Fatal(err)
		}
		var spec Spec
		if err = json.Unmarshal(mustJSON(out.Spec), &spec); err != nil {
			t.Fatal(err)
		}
		if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
			t.Fatal(gaps)
		}
		v, err := runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		if starsOf(v) != 3 || v.Kills != 39 || v.Life != 2 || v.SpawnsPlaced != 51 || len(v.DeployRejected)+len(v.CostDenied) != 0 || v.Deployed != len(spec.Deploys) {
			t.Fatalf("%s kills=%d life=%d deployed=%d rejected=%v cost=%v", variant, v.Kills, v.Life, v.Deployed, v.DeployRejected, v.CostDenied)
		}
		if mrCountEvents(v, "main_reunion_bsnake_screen_wave") != 20 || mrCountEvents(v, "main_reunion_flame_pulse") != 10 {
			t.Fatal("screen or branch count")
		}
		var releases, starts, ends, escorts []float64
		for _, ev := range v.Events {
			switch ev.Kind {
			case "main_reunion_bsnake_reborn_p2", "main_reunion_bsnake_reborn_final":
				releases = append(releases, ev.T)
			case "main_reunion_bsnake_screen_start":
				starts = append(starts, ev.T)
			case "main_reunion_bsnake_screen_end", "main_reunion_bsnake_final_death":
				ends = append(ends, ev.T)
			case "spawn":
				if ev.Who == "乌萨斯平民" {
					escorts = append(escorts, ev.T)
				}
			case "main_reunion_fireball_hit":
				if variant == "safe" && ev.Who == "乌萨斯平民" {
					t.Fatalf("escort hit at %g", ev.T)
				}
			}
		}
		if len(releases) != 2 || len(starts) != 2 || len(ends) != 2 || len(escorts) != 12 {
			t.Fatal(releases, starts, ends, escorts)
		}
		for i, at := range releases {
			if math.Abs(starts[i]-at-5) > 1e-8 || math.Abs(ends[i]-starts[i]-28) > 1e-8 {
				t.Fatal(releases, starts, ends)
			}
			for j := 0; j < 4; j++ {
				if math.Abs(escorts[4+i*4+j]-at-float64(3+2*(j/2))) > 1e-8 {
					t.Fatal(escorts)
				}
			}
		}
		t.Logf("%s life=%d kills=%d time=%.2f releases=%v", variant, v.Life, v.Kills, v.Elapsed, releases)
	}
}
