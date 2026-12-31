package main

import (
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"
	"weak"

	"rios-sim/core"
)

// Stage maps are fixed during search. Weak keys let completed stages and
// their cached spot lists go away without changing the engine's Stage type.
var stageTopologies sync.Map // weak.Pointer[Stage] -> func() *stageTopology

type stageTopology struct {
	rangedSpots, meleeSpots [][2]int
	rangedSet, meleeSet     map[[2]int]bool
}

func newStageTopology(st *Stage) *stageTopology {
	if st == nil {
		return nil
	}
	key := weak.Make(st)
	if cached, ok := stageTopologies.Load(key); ok {
		return cached.(func() *stageTopology)()
	}
	m := st.Map
	build := sync.OnceValue(func() *stageTopology {
		t := &stageTopology{rangedSpots: m.RangedSpots(), meleeSpots: m.MeleeSpots()}
		t.rangedSet = make(map[[2]int]bool, len(t.rangedSpots))
		t.meleeSet = make(map[[2]int]bool, len(t.meleeSpots))
		for _, p := range t.rangedSpots {
			t.rangedSet[p] = true
		}
		for _, p := range t.meleeSpots {
			t.meleeSet[p] = true
		}
		return t
	})
	cached, loaded := stageTopologies.LoadOrStore(key, build)
	if !loaded {
		runtime.AddCleanup(st, func(k weak.Pointer[Stage]) { stageTopologies.Delete(k) }, key)
	}
	return cached.(func() *stageTopology)()
}

// Return independent copies to callers that need to rearrange spots.
// Hot solver loops iterate the shared, read-only fields directly.
func (t *stageTopology) RangedSpots() [][2]int            { return slices.Clone(t.rangedSpots) }
func (t *stageTopology) MeleeSpots() [][2]int             { return slices.Clone(t.meleeSpots) }
func (t *stageTopology) CanDeployRanged(cell [2]int) bool { return t != nil && t.rangedSet[cell] }
func (t *stageTopology) CanDeployMelee(cell [2]int) bool  { return t != nil && t.meleeSet[cell] }

type occupancyInterval struct{ start, end float64 }
type timeWindow struct{ start, end float64 }

// OccupancyIndex owns sorted, disjoint closed intervals. No references to
// the caller's history or replacement map survive construction.
type OccupancyIndex struct {
	cells map[[2]int][]occupancyInterval
}

type occupancyOptions struct {
	excludeIndices []int
	landedOnly     bool
	plan           core.PlayPlan
	extraRetreatOp string
	extraRetreatAt float64
	// Escort and route returns use the last order in deploymentHistory order,
	// even if a previous exit is unknown. Pending autos reserve the tail.
	lastOrderOnly bool
}

func buildOccupancyIndex(plan core.PlayPlan, v *Verdict) *OccupancyIndex {
	var replace map[[2]int]bool
	if v != nil {
		replace = v.replaceCells
	}
	return newOccupancyIndex(deploymentHistory(plan, v), replace)
}

func newOccupancyIndex(history []deploymentStint, replaceCells map[[2]int]bool) *OccupancyIndex {
	return newOccupancyIndexWithOptions(history, replaceCells, occupancyOptions{})
}

func newOccupancyIndexWithOptions(history []deploymentStint, replaceCells map[[2]int]bool, opts occupancyOptions) *OccupancyIndex {
	o := &OccupancyIndex{cells: make(map[[2]int][]occupancyInterval)}
	for _, a := range history {
		if replaceCells[a.cell] || (opts.landedOnly && !a.landed) || slices.Contains(opts.excludeIndices, a.index) {
			continue
		}
		if math.IsInf(a.start, 1) && !opts.lastOrderOnly {
			continue
		}
		if opts.extraRetreatOp != "" && math.IsInf(a.end, 1) && a.index >= 0 && a.index < len(opts.plan.Deploys) && opts.plan.Deploys[a.index].Operator == opts.extraRetreatOp {
			a.end = opts.extraRetreatAt
		}
		list := o.cells[a.cell]
		if opts.lastOrderOnly {
			// [+Inf,+Inf] intersects only an open-ended tail query.
			list = list[:0]
		}
		o.cells[a.cell] = append(list, occupancyInterval{a.start, a.end})
	}
	for cell, list := range o.cells {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool { return list[i].start < list[j].start })
		merged := list[:1]
		for _, next := range list[1:] {
			prev := &merged[len(merged)-1]
			end := actionFrame(prev.end)
			if end == math.MaxInt64 || actionFrame(next.start) <= end+1 {
				prev.end = max(prev.end, next.end)
			} else {
				merged = append(merged, next)
			}
		}
		o.cells[cell] = merged
	}
	return o
}

// actionFrame saturates at MaxInt64 for +Inf. Deployment precedes
// death/retreat on the same frame, so both endpoints block deployment.
func (o *OccupancyIndex) from(cell [2]int, after float64) []occupancyInterval {
	list := o.cells[cell]
	f := actionFrame(after)
	i := sort.Search(len(list), func(i int) bool { return actionFrame(list[i].end) >= f })
	return list[i:]
}

func (o *OccupancyIndex) IsOccupied(cell [2]int, t float64) bool {
	return !o.IsFreeWindow(cell, t, t)
}

func (o *OccupancyIndex) IsFreeWindow(cell [2]int, start, end float64) bool {
	list := o.from(cell, start)
	return len(list) == 0 || actionFrame(list[0].start) > actionFrame(end)
}

func (o *OccupancyIndex) BusyUntil(cell [2]int) (float64, bool) {
	list := o.cells[cell]
	if len(list) == 0 {
		return 0, false
	}
	return list[len(list)-1].end, true
}

func nextDeploymentTime(end float64) float64 {
	f := actionFrame(end)
	if f == math.MaxInt64 {
		return math.Inf(1)
	}
	return float64(f+1) / gameLogicFPS
}

func (o *OccupancyIndex) NextFreeAt(cell [2]int, after float64) (float64, bool) {
	list := o.from(cell, after)
	if len(list) > 0 && actionFrame(list[0].start) <= actionFrame(after) {
		after = nextDeploymentTime(list[0].end)
	}
	return after, !math.IsInf(after, 1)
}

func (o *OccupancyIndex) FreeWindows(cell [2]int, after, before float64) []timeWindow {
	if after > before {
		return nil
	}
	last := actionFrame(before)
	var out []timeWindow
	for _, busy := range o.from(cell, after) {
		start := actionFrame(busy.start)
		if start > last {
			break
		}
		if actionFrame(after) < start {
			out = append(out, timeWindow{after, float64(start-1) / gameLogicFPS})
		}
		if actionFrame(busy.end) >= last {
			return out
		}
		// An off-grid upper bound can itself request the first free frame.
		after = min(nextDeploymentTime(busy.end), before)
	}
	return append(out, timeWindow{after, before})
}
