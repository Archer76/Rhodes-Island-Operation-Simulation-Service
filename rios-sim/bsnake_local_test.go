package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Keep the original local v5 artifact read-only. Only battle orders change in
// v6. The original operator training is required for a meaningful replay.
func snakeV6Plan(t *testing.T, raw json.RawMessage) PlayPlan {
	t.Helper()
	var input map[string]json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	p, err := ParsePlanShape(input)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"桃金娘", "圣聆初雪", "莫菲丝", "凯尔希·思衡托", "蜜莓", "机械师", "焰狐龙梓兰", "逻各斯", "泥岩", "调香师", "焰狐龙梓兰", "机械师", "蜜莓", "莫菲丝", "桃金娘", "凯尔希·思衡托", "圣聆初雪"}
	if len(p.Deploys) != len(names) || len(p.Retreats) != 1 || p.Retreats[0].Operator != names[3] {
		t.Fatal("unexpected H8-4-v5 orders")
	}
	for i, name := range names {
		if p.Deploys[i].Operator != name {
			t.Fatalf("unexpected H8-4-v5 deployment %d: %s", i, p.Deploys[i].Operator)
		}
	}
	// The two timing models require different orders. Both replays must
	// satisfy the same escort, barrage and boss-strategy checks below.
	p.Title, p.Notes = "H8-4 P2-4", ""
	p.Skills = []SkillOrder{{Operator: "逻各斯", Time: 250, Slot: 3, Occurrence: 1}}
	times := []float64{72, 83.1, 233, 363, 365, 300, 315, 368, 387, 376, 433, 378}
	if os.Getenv("RIOS_ANIM_TIMING") != "" {
		// Withdraw Morphs before the second barrage so her summons can
		// intercept the upper lanes after redeployment.
		p.Title += " (animation timing)"
		p.Retreats = []RetreatOrder{{Operator: "莫菲丝", Time: 300}}
		p.Deploys = append(p.Deploys, p.Deploys[7], p.Deploys[6])
		p.Deploys[17].AutoSkill = true
		p.Deploys[14].Position = [2]int{9, 6}
		p.Deploys[16].Position = [2]int{10, 1}
		p.Deploys[18].Position = [2]int{10, 2}
		times = []float64{72, 83.1, 233, 300, 299, 305, 310, 314, 385, 375, 350, 385, 391, 399}
	} else {
		// Hold Morphs' fifth skill and use Logos for the last shots on row 2.
		p.Deploys[2].AutoSkill = false
		p.Deploys[13] = p.Deploys[7]
		p.Deploys[13].Position = [2]int{11, 2}
		p.Deploys[13].AutoSkill = true
		p.Deploys[15].Position = [2]int{11, 4}
		p.Deploys[16].Position = [2]int{11, 5}
		p.Retreats[0].Time = 360
		for _, frame := range []int{1048, 3208, 5368, 7528, 9750} {
			p.Skills = append(p.Skills, SkillOrder{Operator: "莫菲丝", Time: float64(frame) / gameLogicFPS, Slot: 3})
		}
	}
	// The first five deployments still wait for DP, as in the saved plan.
	for i, at := range times {
		p.Deploys[i+5].Time = &at
	}
	return p
}

func snakeLocalFixture(t *testing.T) json.RawMessage {
	t.Helper()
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

	return raw
}

func replaySnakeLocal(t *testing.T, raw json.RawMessage) (*Verdict, int) {
	t.Helper()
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
	return v, len(spec.Deploys)
}

// Keep the original v5 orders as a negative control. The first barrage
// reaches three undefended rows under the default collision rules.
func TestSnakeArchivedScreen(t *testing.T) {
	t.Setenv("RIOS_ANIM_TIMING", "")
	v, _ := replaySnakeLocal(t, snakeLocalFixture(t))
	if v.Won || v.Kills != 38 || v.Leaks != 0 || len(v.CivilianLosses) != 3 || mrCountEvents(v, "main_reunion_bsnake_screen_wave") < 3 {
		t.Fatalf("unexpected first-screen witness kills=%d leaks=%d losses=%v", v.Kills, v.Leaks, v.CivilianLosses)
	}
	for _, loss := range v.CivilianLosses {
		if loss.LastHit != mrBossBsnake+"/ScreenAttack" {
			t.Fatalf("unexpected fatal hit: %+v", loss)
		}
	}
}

func TestSnakeLocal(t *testing.T) {
	plan := snakeV6Plan(t, snakeLocalFixture(t))
	t.Log(plan.Title)
	v, deploys := replaySnakeLocal(t, mustJSON(plan))
	if starsOf(v) != 3 || v.Kills != 39 || v.Life != 2 || v.Leaks != 0 || len(v.CivilianLosses) != 0 || v.SpawnsPlaced != 51 || len(v.DeployRejected)+len(v.CostDenied) != 0 || v.Deployed != deploys {
		t.Fatalf("H8-4-v6 stars=%d kills=%d life=%d leaks=%d civLoss=%d spawns=%d deployed=%d/%d rejected=%v cost=%v",
			starsOf(v), v.Kills, v.Life, v.Leaks, len(v.CivilianLosses), v.SpawnsPlaced, v.Deployed, deploys, v.DeployRejected, v.CostDenied)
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
	t.Logf("H8-4-v6 life=%d kills=%d time=%.2f releases=%v", v.Life, v.Kills, v.Elapsed, releases)
}
