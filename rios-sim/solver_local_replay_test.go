package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rios-sim/core"
)

func TestSolverLocalReplay(t *testing.T) {
	root := os.Getenv("RIOS_REPLAY_ROOT")
	if root == "" {
		t.Skip("requires local recorded solve outputs")
	}
	files, _ := filepath.Glob(filepath.Join(root, "data", "skland", "roster_*.json"))
	if len(files) != 1 {
		t.Fatal("need one roster")
	}
	q := SolveQuery{Roster: files[0]}
	rr, err := core.ReadRoster(q.Roster)
	if err != nil {
		t.Fatal(err)
	}
	type record struct{ run, level string }
	cases := []record{{"check", "H12-4"}, {"final", "H8-4"}, {"check", "H8-4"}}
	if os.Getenv("RIOS_CIVILIAN_REPLAY") == "1" {
		cases = append(cases, record{"civilian-auto", "H8-4"}, record{"civilian-best", "H8-4"}, record{"civilian-search", "H12-4"})
	}
	seed := os.Getenv("RIOS_REFINE_SEED")
	if seed != "" {
		if filepath.Base(seed) != seed || os.Getenv("RIOS_REFINE") == "" {
			t.Fatal("need a local output stem and RIOS_REFINE level")
		}
		cases = []record{{seed, os.Getenv("RIOS_REFINE")}}
	}
	if os.Getenv("RIOS_VERIFY_RESULTS") == "1" {
		for _, level := range []string{"H8-4", "H12-4"} {
			cases = append(cases, record{"refine", level})
		}
		for _, level := range []string{"1-7", "5-3", "6-5", "7-18", "H11-4", "H12-4", "H14-4", "H8-4", "H15-4"} {
			cases = append(cases, record{"nine", level})
		}
	}
	for _, tc := range cases {
		prefix := "review-"
		verify := tc.run == "refine" || tc.run == "nine"
		if verify {
			prefix = "follow-"
		}
		if tc.run == "civilian-auto" || tc.run == "civilian-best" || tc.run == "civilian-search" || tc.run == seed {
			prefix = ""
			verify = tc.run != seed
		}
		raw, err := os.ReadFile(filepath.Join(root, "out", prefix+tc.run+"-"+tc.level+".json"))
		if err != nil {
			if os.IsNotExist(err) {
				t.Skipf("archived local replay not present: %s", prefix+tc.run+"-"+tc.level+".json")
			}
			t.Fatal(err)
		}
		type saved struct {
			Plan    map[string]json.RawMessage
			Stars   int
			Verdict Verdict
		}
		var result struct{ Response struct{ Solve saved } }
		if err = json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		sol := result.Response.Solve
		if sol.Plan == nil {
			if err = json.Unmarshal(raw, &sol); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := core.ParsePlan(sol.Plan)
		if err != nil {
			t.Fatal(err)
		}
		st, err := LoadStage(tc.level)
		if err != nil {
			t.Fatal(err)
		}
		in := newBuildInputs(tc.level, "", "")
		in.roster = &rr
		in.gateOnce.Do(func() { in.gateStage = st })
		eval := func(p core.PlayPlan) *Verdict {
			_, v, _, err := evalPlanWithInputsContext(context.Background(), tc.level, "", q, st, p, in)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		v := eval(plan)
		if tc.run == seed {
			refineSaved(t, root, tc.level, st, in, q, rr, plan, v)
			continue
		}
		if verify {
			t.Logf("VERIFY %s %s stars=%d life=%d kills=%d leaks=%d deployed=%d/%d losses=%v cost=%v rejected=%v", tc.run, tc.level, starsOf(v), v.Life, v.Kills, v.Leaks, v.Deployed, len(plan.Deploys), v.CivilianLosses, v.CostDenied, v.DeployRejected)
			// Explicitly retain the old escort plans as regression witnesses.
			// The early retreat in the archived refinement is now too late.
			if tc.level == "H12-4" && tc.run == "refine" {
				if v.Won || v.Life != 0 || v.Kills != 78 || v.Leaks != 2 || len(v.DeployRejected) != 1 || v.DeployRejected[0][0] != float64(86) || len(v.CivilianLosses) != 0 || len(v.CostDenied) != 0 || v.Deployed != len(plan.Deploys) {
					t.Error("unexpected archived escort replay")
				}
				continue
			}
			same := v.Kills == sol.Verdict.Kills && v.Life == sol.Verdict.Life && v.Leaks == sol.Verdict.Leaks && starsOf(v) == sol.Stars
			if tc.level == "H12-4" && tc.run == "nine" {
				same = v.Won && starsOf(v) == 2 && v.Life == 2 && v.Kills == 103 && v.Leaks == 1
			}
			if !same || len(v.CivilianLosses) > 0 || len(v.CostDenied) > 0 || len(v.DeployRejected) > 0 || v.Deployed != len(plan.Deploys) {
				t.Errorf("check %s %s replay", tc.run, tc.level)
			}
			continue
		}
		if tc.level == "H12-4" && len(v.escortBlockers) > 0 {
			t.Error("blocked escort")
		}
		// The archived plan predates wave release, fireball trajectory, and burn rules.
		// Its first screen kills unprotected civilians once the barrage begins.
		archivedScreen := tc.run == "check" && tc.level == "H8-4"
		if archivedScreen {
			if v.Won || v.Kills != 38 || v.Leaks != 0 || len(v.CivilianLosses) < 3 || mrCountEvents(v, "main_reunion_bsnake_screen_wave") < 3 {
				t.Fatalf("unexpected first-screen witness kills=%d leaks=%d losses=%v", v.Kills, v.Leaks, v.CivilianLosses)
			}
		}
		if tc.run == "check" && os.Getenv("RIOS_REFINE") == tc.level {
			refineSaved(t, root, tc.level, st, in, q, rr, plan, v)
		}
		t.Logf("%s %s stars=%d kills=%d losses=%+v leaks=%+v", tc.run, tc.level, starsOf(v), v.Kills, v.CivilianLosses, v.LeakPaths)
		// Note: 2026-12-26 archived review-final-H8-4 predates current fireball/burn rules;
		// current 3-star 0-civilian-loss H8-4 verification lives in TestSnakeLocal (H8-4-v5.json).
		// Similarly, 2026-12-26 review-check-H12-4 predates Batch 2B two-stage 30s spy detection,
		// so brief blocks no longer reveal spies instantaneously.
		if tc.level == "H12-4" && len(v.LeakPaths) == 0 {
			t.Error("missing leak paths on archived H12-4 replay")
		}
	}
}

func refineSaved(t *testing.T, root, level string, st *Stage, in *buildInputs, q SolveQuery, rr core.RosterRead, p core.PlayPlan, v *Verdict) {
	q.Skills = map[string][2]int{}
	var state []CandidateRow
	for _, d := range p.Deploys {
		if _, ok := q.Skills[d.Operator]; ok {
			continue
		}
		q.Operators = append(q.Operators, d.Operator)
		q.Skills[d.Operator] = [2]int{d.Skill, d.Mastery}
		id, ok := byNameCharID(d.Operator)
		if !ok {
			t.Fatal(d.Operator)
		}
		state = append(state, CandidateRow{Operator: d.Operator, CharID: id, Skill: d.Skill, Position: d.Position, Direction: d.Direction, Mastery: d.Mastery})
	}
	if os.Getenv("RIOS_RESERVES") == "1" {
		for _, c := range buildRosterCandidatesForMatcher(&rr) {
			if _, ok := q.Skills[c.entry.Name]; ok || c.entry.Elite < 2 || c.stars != 6 || c.entry.Level < 80 || len(c.meta.Skills) < 3 {
				continue
			}
			q.Operators = append(q.Operators, c.entry.Name)
			q.Skills[c.entry.Name] = [2]int{3, c.entry.Mastery[c.meta.Skills[2].SkillID]}
		}
		t.Log(q.Operators)
	}
	rows, err := CandidatesFor(level, "", "", CandidatesQuery{inputs: in, Roster: q.Roster, Operators: q.Operators, Skills: q.Skills})
	if err != nil {
		t.Fatal(err)
	}
	base := rows.Rows
	roles := buildOpRoleIndex(base)
	idx := buildLeakRouteIndex(st, in, q, &rr, roles, base)
	if idx == nil {
		t.Fatal("no route index")
	}
	for i, c := range state {
		for _, e := range idx.entries {
			if c.Operator == e.cand.Operator && c.Position == e.cand.Position && c.Direction == e.cand.Direction {
				state[i] = e.cand
				break
			}
		}
	}
	cd := loadOpRespawnTimes(base, &rr)
	seed := scoredState{rankOf(v), state, &p, v}
	for _, c := range gapDrops(seed, idx, cd, roles, 10) {
		t.Log(c.label)
	}
	eval := func(ctx context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
		return evalPlanWithInputsContext(ctx, level, "", q, st, p, in)
	}
	best, n, label := refineWithV5LNSWithBudget(context.Background(), st, []scoredState{seed}, base, base, roles, buildAltSkillsByOp(base, q, &rr), buildAllyCoveragePool(st, q, &rr, roles, base), idx, cd, &rr, 1, 10, 90*time.Second, eval)
	if best == nil {
		best = &seed
	}
	_, check, _, err := eval(context.Background(), *best.plan)
	if err != nil {
		t.Fatal(err)
	}
	if rankOf(check) != best.key || len(check.CivilianLosses) > 0 || len(check.DeployRejected) > 0 || len(check.CostDenied) > 0 || check.Deployed != len(best.plan.Deploys) {
		t.Fatalf("invalid replay: deployed=%d/%d losses=%v rejected=%v cost=%v", check.Deployed, len(best.plan.Deploys), check.CivilianLosses, check.DeployRejected, check.CostDenied)
	}
	t.Logf("remaining %+v", check.LeakPaths)
	t.Logf("REFINE %s eval=%d %s stars=%d kills=%d life=%d leaks=%v rejected=%v cost=%v", level, n, label, starsOf(check), check.Kills, check.Life, check.LeakEvents, check.DeployRejected, check.CostDenied)
	prefix := "follow-refine-"
	if os.Getenv("RIOS_REFINE_SEED") != "" {
		prefix = "civilian-search-"
	}
	if err := os.WriteFile(filepath.Join(root, "out", prefix+level+".json"), mustJSON(map[string]any{"plan": best.plan, "verdict": check, "stars": starsOf(check), "evaluated": n}), 0600); err != nil {
		t.Fatal(err)
	}
}
