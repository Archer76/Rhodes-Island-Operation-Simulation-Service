package main

import (
	"testing"
	"time"

	"rios-sim/core"
)

func TestAutoMatchRemainingBudget(t *testing.T) {
	beam, lns := solveWallBudgets(SolveQuery{MaxOps: 8})
	total := beam + lns
	if total != 180*time.Second {
		t.Fatalf("unexpected shared budget %v", total)
	}
	for _, tc := range []struct {
		left    time.Duration
		allowed bool
	}{
		{31 * time.Second, true}, {30 * time.Second, true}, {30*time.Second - time.Nanosecond, false}, {0, false}, {-time.Second, false},
	} {
		remaining, ok := remainingAutoMatchBudget(total, total-tc.left)
		if remaining != tc.left || ok != tc.allowed {
			t.Errorf("with %v left got %v, allowed=%t", tc.left, remaining, ok)
		}
	}
}

func TestAutoMatchPassGates(t *testing.T) {
	normal := SolveQuery{MaxOps: 8}
	loss := &Verdict{}
	for _, tc := range []struct {
		name             string
		q                SolveQuery
		manual           bool
		stars            int
		v                *Verdict
		direct, weighted bool
	}{
		{"loss", normal, false, 0, loss, true, true},
		{"multiple leaks", normal, false, 2, &Verdict{Won: true, Leaks: 2}, true, true},
		{"single leak", normal, false, 2, &Verdict{Won: true, Leaks: 1}, false, true},
		{"explicit budget", SolveQuery{MaxOps: 8, MaxWallSec: 180}, false, 0, loss, false, false},
		{"manual", normal, true, 0, loss, false, false},
		{"small", SolveQuery{MaxOps: 7}, false, 0, loss, false, false},
		{"solved", normal, false, 3, loss, false, false},
		{"direct already tried", SolveQuery{MaxOps: 8, directDefense: true}, false, 0, loss, false, true},
		{"weighted already tried", SolveQuery{MaxOps: 8, weighted: true}, false, 0, loss, false, false},
		{"no verdict", normal, false, 0, nil, false, true},
		{"incomplete", normal, false, -1, nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := SolveOut{Stars: tc.stars}
			if !tc.manual {
				out.Params = map[string]any{"matched_squad": SquadMatchResult{}}
			}
			direct, weighted := shouldTryDirectDefensePass(tc.q, out, tc.v), shouldTryWeightedPass(tc.q, out)
			if direct != tc.direct || weighted != tc.weighted {
				t.Fatalf("direct, weighted = %t, %t, want %t, %t", direct, weighted, tc.direct, tc.weighted)
			}
		})
	}
}

func TestBarrageEscortBossStrategyWindow(t *testing.T) {
	strategy := barrageEscortStrategy{}
	v := &Verdict{Events: []Event{
		{T: 10, Kind: "main_reunion_bsnake_screen_start"},
		{T: 12, Kind: "main_reunion_bsnake_screen_wave"},
		{T: 20, Kind: "death", Who: "guard"},
		{T: 30, Kind: "main_reunion_bsnake_screen_start"},
		{T: 32, Kind: "main_reunion_bsnake_screen_wave"},
	}, CivilianLosses: []CivilianLoss{{Time: 31}}}
	bp := barrageProgress(v)
	key := strategy.Progress(Trace{Verdict: v}, TargetSet{})
	if bp.safeWaves != 1 || bp.waves != 2 || key.PrimaryProgress != 0.5 || key.Bucket != bp.totalSafeWaves {
		t.Fatalf("progress mismatch %+v %+v", bp, key)
	}
	plan := &core.PlayPlan{Stage: "H8-4", Deploys: []core.DeployOrder{{Operator: "guard"}}}
	roles := map[string]opRoleInfo{"guard": {ProjectileIntercept: true}}
	cd := map[string]float64{"guard": 15}
	calls := 0
	eval := func(p core.PlayPlan) *Verdict {
		calls++
		if len(p.Retreats) != 1 || p.Retreats[0].Operator != "guard" {
			t.Fatalf("missing interceptor retreat %+v", p.Retreats)
		}
		return nil
	}
	wantPlan, wantV, wantN := refineEscortWindow(nil, plan, v, roles, cd, eval)
	calls = 0
	gotPlan, gotV, gotN := strategy.RefineWindow(nil, plan, v, roles, cd, eval)
	if gotPlan != wantPlan || gotV != wantV || gotN != wantN || calls != wantN || calls == 0 {
		t.Fatalf("refinement evaluated %d plans (%d calls), want %d", gotN, calls, wantN)
	}
}
