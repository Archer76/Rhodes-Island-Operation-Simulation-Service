package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The plan contains roster-specific training and stays in the ignored output directory.
func TestSnakeLocal(t *testing.T) {
	root := os.Getenv("RIOS_REPLAY_ROOT")
	if root == "" {
		t.Skip("set RIOS_REPLAY_ROOT for local H8-4 replay")
	}
	planPath := filepath.Join(root, "out", "post-audit-20261229", "H8-4-v5.json")
	rawWrapper, err := os.ReadFile(planPath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("local H8-4 replay fixture not present: %s", planPath)
		}
		t.Fatal(err)
	}
	var envelope struct {
		Response struct {
			Solve struct {
				Plan json.RawMessage `json:"plan"`
			} `json:"solve"`
		} `json:"response"`
	}
	if err := json.Unmarshal(rawWrapper, &envelope); err != nil {
		t.Fatal(err)
	}
	raw := envelope.Response.Solve.Plan
	if len(raw) == 0 {
		t.Fatalf("missing response.solve.plan in %s", planPath)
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
	if starsOf(v) != 3 || v.Kills != 39 || v.Life != 2 || v.Leaks != 0 || len(v.CivilianLosses) != 0 || v.SpawnsPlaced != 51 || len(v.DeployRejected)+len(v.CostDenied) != 0 || v.Deployed != len(spec.Deploys) {
		t.Fatalf("H8-4-v5 stars=%d kills=%d life=%d leaks=%d civLoss=%d spawns=%d deployed=%d/%d rejected=%v cost=%v",
			starsOf(v), v.Kills, v.Life, v.Leaks, len(v.CivilianLosses), v.SpawnsPlaced, v.Deployed, len(spec.Deploys), v.DeployRejected, v.CostDenied)
	}
	if mrCountEvents(v, "main_reunion_bsnake_screen_wave") != 20 || mrCountEvents(v, "main_reunion_flame_pulse") == 0 {
		t.Fatalf("unexpected screen=%d or flame_pulse=%d count",
			mrCountEvents(v, "main_reunion_bsnake_screen_wave"), mrCountEvents(v, "main_reunion_flame_pulse"))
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
		}
	}
	if len(releases) != 2 || len(starts) != 2 || len(ends) != 2 || len(escorts) != 12 {
		t.Fatalf("unexpected timeline counts: releases=%v starts=%v ends=%v escorts=%d", releases, starts, ends, len(escorts))
	}
	for i, at := range releases {
		if math.Abs(starts[i]-at-5) > 1e-8 || math.Abs(ends[i]-starts[i]-28) > 1e-8 {
			t.Fatalf("unexpected barrage timing: releases=%v starts=%v ends=%v", releases, starts, ends)
		}
		for j := 0; j < 4; j++ {
			if math.Abs(escorts[4+i*4+j]-at-float64(3+2*(j/2))) > 1e-8 {
				t.Fatalf("unexpected escort spawn timing: escorts=%v", escorts)
			}
		}
	}
	// Verify BossStrategy resolves FamilyBarrageEscort on the production H8-4 verdict.
	enc := buildEncounterFromVerdict(v)
	bindings := ResolveBossStrategies(enc)
	matchedBarrage := false
	for _, b := range bindings {
		if b.Family == FamilyBarrageEscort {
			matchedBarrage = true
			if pk := b.Strategy.Progress(Trace{Verdict: v}, b.Targets); pk.PrimaryProgress != 1.0 {
				t.Fatalf("expected full safe barrage progress 1.0, got %+v", pk)
			}
		}
	}
	if !matchedBarrage {
		t.Fatalf("expected %s binding on H8-4 verdict", FamilyBarrageEscort)
	}
	t.Logf("H8-4-v5 life=%d kills=%d time=%.2f releases=%v", v.Life, v.Kills, v.Elapsed, releases)
}
