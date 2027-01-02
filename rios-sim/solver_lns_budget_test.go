package main

import (
	"fmt"
	"slices"
	"testing"

	"rios-sim/core"
)

func TestDiagnoseLNSSeed(t *testing.T) {
	if d := diagnoseLNSSeed(nil, Encounter{HasScreenBarrage: true}); d != (lnsDiagnosis{}) {
		t.Fatalf("nil: %+v", d)
	}
	v := &Verdict{Life: 2, Leaks: 1, LeakEvents: [][3]any{{50.0}, {40.0}}, DeployRejected: [][3]any{{}}, CostDenied: [][4]any{{}}, CardSealWindows: []CardSealWindow{{}}, deviceCells: [][2]int{{}}}
	d := diagnoseLNSSeed(v, Encounter{})
	if !d.HasLeaks || d.LeakCount != 1 || d.FirstLeakTime != 40 || !d.EarlyLeak || !d.NearThreeStar || !d.HasDeployReject || !d.HasCostDenied || !d.HasCardSeal || !d.HasDevices {
		t.Fatalf("opening: %+v", d)
	}
	v = &Verdict{Elapsed: 300, TimedOut: true, Life: 1, Remnants: [][2]any{{}}}
	d = diagnoseLNSSeed(v, Encounter{})
	if !d.ZeroLeakBossTimeout || !d.NearBossTimeout || !d.TimedOutRemnant {
		t.Fatalf("timeout: %+v", d)
	}
	end := v.Elapsed - 5
	enc := Encounter{BossTargets: map[int]EncounterTarget{1: {}, 2: {ConditionalRebirth: true}}}
	v.VulnerabilityWindows = []VulnerabilityWindow{{EnemyIndex: 1, Open: end - 12, Close: &end}, {EnemyIndex: 2, Open: end - 40, Close: &end}}
	d = diagnoseLNSSeed(v, enc)
	if !d.HasPrimaryWindow || !d.HasStalledDependent {
		t.Fatalf("windows: %+v", d)
	}
	v.VulnerabilityWindows[0].Open = 20
	v.VulnerabilityWindows[1].Open++
	enc.HasScreenBarrage = true
	v.CivilianLosses = []CivilianLoss{{}}
	d = diagnoseLNSSeed(v, enc)
	if d.HasPrimaryWindow || d.HasStalledDependent || d.NearBossTimeout || !d.HasCivilianLoss || !d.HasBarrage {
		t.Fatalf("escort: %+v", d)
	}
}

func TestAllocateLNSBudgets(t *testing.T) {
	for _, small := range []bool{false, true} {
		base := allocateLNSBudgets(lnsDiagnosis{HasBarrage: true}, small)
		if base.rejectedRepair != 0 || base.deviceSkill != 0 || base.barrageEscort != 0 {
			t.Fatalf("inactive: %+v", base)
		}
		early := allocateLNSBudgets(lnsDiagnosis{EarlyLeak: true}, small)
		reject := allocateLNSBudgets(lnsDiagnosis{HasDeployReject: true}, small)
		want := [6]int{8, 14, 10, 10, 2, 2}
		if small {
			want = [6]int{4, 6, 3, 5, 1, 1}
		}
		if got := [6]int{early.fastDrop, early.intercept, early.order, reject.rejectedRepair, early.save, early.tactical}; got != want || reject.fastDrop != early.fastDrop || early.rejectedRepair != 0 {
			t.Fatalf("small=%v opening=%+v reject=%+v", small, early, reject)
		}
		boss := allocateLNSBudgets(lnsDiagnosis{HasPrimaryWindow: true, HasStalledDependent: true}, small)
		single := allocateLNSBudgets(lnsDiagnosis{HasStalledDependent: true, HasLeaks: true}, small)
		timeout := allocateLNSBudgets(lnsDiagnosis{ZeroLeakBossTimeout: true}, small)
		want = [6]int{24, 18, 12, 12, 6, 6}
		if small {
			want = [6]int{12, 10, 8, 5, 3, 3}
		}
		if got := [6]int{boss.bossStrategy, single.bossStrategy, timeout.bossStrategy, boss.finisher, boss.skill, boss.burst}; got != want || boss.remnantRedeploy != boss.finisher*2 || single.finisher != base.finisher {
			t.Fatalf("small=%v boss=%v want=%v", small, got, want)
		}
		escort := allocateLNSBudgets(lnsDiagnosis{HasBarrage: true, HasCivilianLoss: true, HasDevices: true}, small)
		if escort.barrageEscort != 36 || escort.deviceSkill != 4 {
			t.Fatalf("escort: %+v", escort)
		}
	}
}

func TestLNSBatchFillGroupsRoundRobin(t *testing.T) {
	b := lnsBatch{limit: 6, minOps: 1, maxOps: 1, seen: map[string]bool{}}
	groups := make([]lnsOperatorGroup, 3)
	for i := range groups {
		g := &groups[i]
		g.name = fmt.Sprint(i)
		g.quota = 5
		for j := 0; j < 5; j++ {
			op := fmt.Sprintf("%d-%d", i, j)
			state := []CandidateRow{{Operator: op, Skill: 1, Direction: "Right"}}
			g.plans = append(g.plans, tacticalCandidate{label: op, state: state, plan: planFromState(t.Name(), state, nil)})
		}
	}
	groups[1].plans = append([]tacticalCandidate{{}, groups[0].plans[0]}, groups[1].plans...)
	b.fillGroups(nil, nil, groups)
	var got []string
	for _, c := range b.items {
		got = append(got, c.label)
	}
	if !slices.Equal(got, []string{"0-0", "1-0", "2-0", "0-1", "1-1", "2-1"}) {
		t.Fatalf("rotation: %v", got)
	}
}

func TestPRTSLinkedRebirthStalledRoundRobinTiers(t *testing.T) {
	st := makePRTSTestStage()
	state := []CandidateRow{{Operator: "starter", Skill: 1, Direction: "Right", Position: [2]int{0, 3}}}
	var bench []CandidateRow
	for i, op := range []string{"pivotA", "pivotB", "benchA", "benchB"} {
		c := CandidateRow{Operator: op, Skill: 1, Direction: "Right", Position: [2]int{i, 1}, activeCells: [][2]int{{0, 0}, {1, 0}, {2, 0}}}
		if i < 2 {
			state = append(state, c)
		} else {
			bench = append(bench, c)
		}
	}
	st.Options.CharacterLimit = len(state)
	p := planFromState(t.Name(), state, nil)
	end := float64(st.Map.Width * 40)
	v := &Verdict{Elapsed: end, VulnerabilityWindows: []VulnerabilityWindow{{EnemyIndex: 2, Open: end / 3, Close: &end, Cell: [2]int{st.Map.Width / 2, 1}}}}
	for i, c := range state {
		v.Events = append(v.Events, Event{Kind: "deploy", Who: c.Operator, T: float64(i + 1)})
	}
	view := SearchView{Stage: st, Seed: scoredState{plan: &p, state: state, v: v}, BaseCands: append(state, bench...), Roles: map[string]opRoleInfo{"starter": {IsVanguard: true}}, MaxOps: len(state), Budget: 6, Targets: TargetSet{PrimaryIndices: []int{1}}}
	var got []string
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		plan := m.Candidate.plan
		for _, d := range plan.Deploys {
			if d.Time == nil {
				continue
			}
			tier := "swap"
			if len(plan.Retreats) > 0 {
				tier = "pivot"
				if plan.Retreats[0].Operator == "starter" {
					tier = "vacate"
				}
			}
			got = append(got, tier+"/"+d.Operator)
		}
		return true
	})
	want := []string{"vacate/benchA", "vacate/benchB", "pivot/pivotA", "pivot/pivotB", "swap/benchA", "swap/benchB"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}

	// With no later tiers, even a mixed two-slot budget can cover both attackers.
	v.Events = nil
	v.VulnerabilityWindows = append(v.VulnerabilityWindows, VulnerabilityWindow{EnemyIndex: 1, Open: end / 2, Close: &end, Cell: v.VulnerabilityWindows[0].Cell})
	view.Seed = scoredState{plan: &core.PlayPlan{Stage: t.Name()}, v: v}
	view.BaseCands = bench
	view.Budget = 2
	got = nil
	prtsLinkedRebirthStrategy{}.Propose(view, func(m Move) bool {
		got = append(got, m.Candidate.plan.Deploys[0].Operator)
		return true
	})
	if !slices.Equal(got, []string{"benchA", "benchB"}) {
		t.Fatalf("mixed-window rotation: %v", got)
	}
}

func TestBalancedBeamDeduplication(t *testing.T) {
	seeds := []scoredState{{state: []CandidateRow{{Operator: "A"}}}, {state: []CandidateRow{{Operator: "B"}}}}
	expand := func(seed []scoredState) ([][]CandidateRow, int) {
		name := seed[0].state[0].Operator
		return [][]CandidateRow{{{Operator: "common"}}, {{Operator: name}}, {{Operator: name + "2"}}}, 3
	}
	for limit, want := range map[int][]string{0: nil, 1: {"common"}, 3: {"common", "B", "A"}, 8: {"common", "B", "A", "B2", "A2"}} {
		rows, n := expandBalancedBeam(seeds, expand, limit)
		var got []string
		for _, r := range rows {
			got = append(got, r[0].Operator)
		}
		if n != 6 || !slices.Equal(got, want) {
			t.Fatalf("limit %d: tried %d got %v want %v", limit, n, got, want)
		}
	}
}
