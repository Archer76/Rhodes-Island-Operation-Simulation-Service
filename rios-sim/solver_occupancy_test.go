package main

import (
	"math"
	"slices"
	"sync"
	"testing"

	"rios-sim/core"
)

func TestOccupancyTopology(t *testing.T) {
	st := &Stage{Map: StageMap{Width: 2, Height: 2, Tiles: [][]Tile{
		{{Buildable: "ALL"}, {Buildable: "MELEE"}},
		{{Buildable: "RANGED"}, {Buildable: "NONE"}},
	}}}
	var wg sync.WaitGroup
	var shared [16]*stageTopology
	for i := range shared {
		wg.Go(func() { shared[i] = newStageTopology(st) })
	}
	wg.Wait()
	top := shared[0]
	for _, other := range shared {
		if other != top {
			t.Fatal("rebuilt topology")
		}
	}
	ranged, melee := top.RangedSpots(), top.MeleeSpots()
	if !slices.Equal(ranged, st.Map.RangedSpots()) || !slices.Equal(melee, st.Map.MeleeSpots()) {
		t.Fatal(ranged, melee)
	}
	for y := range 3 {
		for x := range 3 {
			p := [2]int{x, y}
			if top.CanDeployRanged(p) != slices.Contains(ranged, p) || top.CanDeployMelee(p) != slices.Contains(melee, p) {
				t.Fatal(p)
			}
		}
	}
	ranged[0], melee[0] = [2]int{9, 9}, [2]int{9, 9}
	if top.RangedSpots()[0] != [2]int{} || top.MeleeSpots()[0] != [2]int{} {
		t.Fatal("mutable spot lists")
	}
}

func TestOccupancyEmptyAndReplaceable(t *testing.T) {
	p := [2]int{2, 4}
	inf := math.Inf(1)
	replace := map[[2]int]bool{p: true}
	idx := newOccupancyIndex([]deploymentStint{{cell: p, end: inf}}, replace)
	delete(replace, p)
	for _, o := range []*OccupancyIndex{idx, buildOccupancyIndex(core.PlayPlan{}, nil), newOccupancyIndex([]deploymentStint{{cell: p, start: inf, end: inf}}, nil)} {
		if o.IsOccupied(p, 2) || !o.IsFreeWindow(p, 0, inf) {
			t.Fatal("unexpected reservation")
		}
		if end, ok := o.BusyUntil(p); ok || end != 0 {
			t.Fatal(end, ok)
		}
		if at, ok := o.NextFreeAt(p, 1.21); !ok || at != 1.21 {
			t.Fatal(at, ok)
		}
		if got := o.FreeWindows(p, 1, inf); !slices.Equal(got, []timeWindow{{1, inf}}) {
			t.Fatal(got)
		}
	}
}

func TestOccupancyFrameBoundaries(t *testing.T) {
	p := [2]int{1, 2}
	inf := math.Inf(1)
	start := math.Nextafter(1, inf)
	end := math.Nextafter(2, inf)
	next := float64(actionFrame(end)+1) / gameLogicFPS
	o := newOccupancyIndex([]deploymentStint{{cell: p, start: start, end: end}}, nil)
	for _, tc := range []struct {
		at   float64
		busy bool
	}{
		{1, false}, {start, true}, {2, true}, {end, true}, {float64(actionFrame(end)) / gameLogicFPS, true}, {next, false},
	} {
		if o.IsOccupied(p, tc.at) != tc.busy || o.IsFreeWindow(p, tc.at, tc.at) == tc.busy {
			t.Fatal(tc)
		}
		want := tc.at
		if tc.busy {
			want = next
		}
		if at, ok := o.NextFreeAt(p, tc.at); !ok || at != want {
			t.Fatal(tc, at, ok)
		}
	}
	if !o.IsFreeWindow(p, 0, 1) || o.IsFreeWindow(p, 0, start) || o.IsFreeWindow(p, end, inf) || !o.IsFreeWindow(p, next, inf) {
		t.Fatal("closed endpoints")
	}
	if got, ok := o.BusyUntil(p); !ok || got != end {
		t.Fatal(got, ok)
	}
	if got := o.FreeWindows(p, 0, inf); !slices.Equal(got, []timeWindow{{0, 1}, {next, inf}}) {
		t.Fatal(got)
	}
	if got := o.FreeWindows(p, start, end); len(got) != 0 {
		t.Fatal(got)
	}
	bound := math.Nextafter(next, 0)
	if got := o.FreeWindows(p, start, bound); !slices.Equal(got, []timeWindow{{bound, bound}}) {
		t.Fatal(got)
	}
	if got := o.FreeWindows(p, 1, 1); !slices.Equal(got, []timeWindow{{1, 1}}) {
		t.Fatal(got)
	}
}

func TestOccupancyMergeAndGaps(t *testing.T) {
	p := [2]int{}
	f := func(i int) float64 { return float64(i) / gameLogicFPS }
	inf := math.Inf(1)
	history := []deploymentStint{
		{start: f(20), end: inf}, {start: f(8), end: f(10)}, {start: f(2), end: f(5)},
		{start: f(4), end: f(7)}, {start: f(3), end: f(3)}, {start: f(12), end: f(14)},
		{start: f(22), end: f(24)}, {cell: [2]int{1, 1}, end: inf},
	}
	o := newOccupancyIndex(history, nil)
	if got := o.cells[p]; !slices.Equal(got, []occupancyInterval{{f(2), f(10)}, {f(12), f(14)}, {f(20), inf}}) {
		t.Fatal(got)
	}
	if got := o.FreeWindows(p, 0, inf); !slices.Equal(got, []timeWindow{{0, f(1)}, {f(11), f(11)}, {f(15), f(19)}}) {
		t.Fatal(got)
	}
	if got := o.FreeWindows(p, f(5), f(16)); !slices.Equal(got, []timeWindow{{f(11), f(11)}, {f(15), f(16)}}) {
		t.Fatal(got)
	}
	if at, ok := o.NextFreeAt(p, f(4)); !ok || at != f(11) {
		t.Fatal(at, ok)
	}
	if at, ok := o.NextFreeAt(p, f(20)); ok || at != inf {
		t.Fatal(at, ok)
	}
	if end, ok := o.BusyUntil(p); !ok || end != inf {
		t.Fatal(end, ok)
	}
	for i := range 30 {
		for j := i; j < 30; j++ {
			wantFree := true
			for _, a := range history {
				if a.cell == p && actionFrame(a.start) <= int64(j) && actionFrame(a.end) >= int64(i) {
					wantFree = false
				}
			}
			if o.IsFreeWindow(p, f(i), f(j)) != wantFree {
				t.Fatal(i, j)
			}
		}
	}
}

func TestOccupancyFilters(t *testing.T) {
	p, q := [2]int{}, [2]int{1, 0}
	inf := math.Inf(1)
	plan := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "A"}, {Operator: "B"}, {Operator: "A"}, {Operator: "C"}}}
	h := []deploymentStint{
		{index: 0, cell: p, landed: true, start: 1, end: 3},
		{index: 1, cell: q, landed: true, start: 2, end: inf},
		{index: 2, cell: p, landed: true, start: 5, end: inf},
		{index: 3, cell: p, start: 9, end: inf},
	}
	o := newOccupancyIndexWithOptions(h, nil, occupancyOptions{landedOnly: true, plan: plan, extraRetreatOp: "A", extraRetreatAt: 7})
	if o.IsOccupied(p, 4) || !o.IsOccupied(p, 7) || !o.IsFreeWindow(p, 8, inf) || !o.IsOccupied(q, 10) {
		t.Fatal("virtual retreat or landed filter")
	}
	o = newOccupancyIndexWithOptions(h, nil, occupancyOptions{excludeIndices: []int{0, 2}})
	if !o.IsFreeWindow(p, 0, 8) || !o.IsOccupied(p, 9) {
		t.Fatal("index exclusions")
	}
	if !math.IsInf(h[2].end, 1) {
		t.Fatal("changed input")
	}
}

func TestOccupancyLastOrderReservations(t *testing.T) {
	p := [2]int{}
	inf := math.Inf(1)
	plan := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "A"}, {Operator: "B"}, {Operator: "C"}}}
	v := &Verdict{stints: []deploymentStint{{name: "A", start: 1, end: inf}, {name: "B", start: 3, end: 5}}}
	h := deploymentHistory(plan, v)
	if buildOccupancyIndex(plan, v).IsFreeWindow(p, 6, inf) {
		t.Fatal("normal index lost permanent stint")
	}
	tail := newOccupancyIndexWithOptions(h, nil, occupancyOptions{lastOrderOnly: true})
	if tail.IsFreeWindow(p, 6, inf) {
		t.Fatal("pending automatic order must reserve tail")
	}
	tail = newOccupancyIndexWithOptions(h, nil, occupancyOptions{lastOrderOnly: true, excludeIndices: []int{2}})
	if tail.IsFreeWindow(p, 5, inf) || !tail.IsFreeWindow(p, 6, inf) {
		t.Fatal("last remaining order must control exit")
	}
	if end, ok := tail.BusyUntil(p); !ok || end != 5 {
		t.Fatal(end, ok)
	}
}
