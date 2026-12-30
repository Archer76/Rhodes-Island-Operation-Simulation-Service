package main

import (
	"encoding/json"
	"testing"

	"rios-sim/core"
)

func TestExplicitSupportDeployment(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"黍","charId":"char_2025_shu","elite":2,"level":90,"potential":1}]`)
	q := SolveQuery{Roster: roster, Operators: []string{"黍"}, Support: " 维什戴尔 ", Skills: map[string][2]int{"维什戴尔": {3, 3}}, PerOp: 3, MaxOps: 1}
	out, err := Solve("main_01-07", "", q)
	if err != nil {
		t.Fatal(err)
	}
	var plan core.PlayPlan
	if err := json.Unmarshal(out.Plan, &plan); err != nil {
		t.Fatalf("%v %s", err, out.Note)
	}
	if out.Params["operators"] != 2 || out.Params["support_deployed"] != true || len(plan.Deploys) != 1 || plan.Deploys[0].Operator != out.Support {
		t.Fatalf("params=%v plan=%+v", out.Params, plan)
	}
}

func TestFailureAttribution(t *testing.T) {
	for _, tc := range []struct {
		reason     string
		overall    *scoredState
		incomplete int
		exhausted  bool
	}{
		{"incomplete_mechanisms", nil, 2, true},
		{"budget_exhausted", nil, 0, true},
		{"combat_failed", &scoredState{v: &Verdict{}, plan: &core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "own"}}}}, 0, false},
		{"sub_3star", &scoredState{v: &Verdict{Won: true, Leaks: 1}}, 0, true},
	} {
		out := SolveOut{Params: map[string]any{}, Support: "borrowed", Covered: SolveStats{Incomplete: tc.incomplete}}
		out.recordSolveFacts(tc.overall, tc.exhausted)
		facts := out.Params["failure_attribution"].(map[string]any)
		if facts["reason"] != tc.reason || facts["incomplete_count"] != tc.incomplete || facts["budget_exhausted"] != tc.exhausted || facts["has_placeholders"] != false || out.Params["support_deployed"] != false {
			t.Fatalf("want %s got %v", tc.reason, out.Params)
		}
	}
}
