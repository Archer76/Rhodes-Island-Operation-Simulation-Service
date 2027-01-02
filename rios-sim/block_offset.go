package main

import (
	"fmt"
	"math"
)

// PRTS「阻挡」只给出了单敌偏移终点。按实测逐帧进度回放，不猜持续帧数。
type blockOffset struct {
	blocker          *operator
	deploySeq        int
	start, end, last [2]float64
	next             int
}

func validateBlockOffset(progress []float64) error {
	prev := 0.0
	for i, p := range progress {
		if math.IsNaN(p) || p < prev || p > 1 {
			return fmt.Errorf("invalid block_offset_progress[%d]: %v", i, p)
		}
		prev = p
	}
	if len(progress) > 0 && prev != 1 {
		return fmt.Errorf("block_offset_progress must end at 1")
	}
	return nil
}

func startBlockOffset(e *enemy, op *operator) {
	if len(op.blocking) != 1 || e.sim == nil || e.sim.spec == nil || len(e.sim.spec.BlockOffsetProgress) == 0 {
		return
	}
	dx, dy := e.position[0]-op.cell[0], e.position[1]-op.cell[1]
	d := math.Hypot(dx, dy)
	if d <= .00001 || d >= .5 {
		return
	}
	e.offsetPath = &blockOffset{blocker: op, deploySeq: op.deploySeq, start: e.position, last: e.position, end: [2]float64{op.cell[0] + dx*.5/d, op.cell[1] + dy*.5/d}}
}

// Called before normal movement. A forced reposition takes ownership of the
// coordinates immediately. Reconnect once when an offset blocker releases.
func (e *enemy) stepBlockOffset() {
	path := e.offsetPath
	if path == nil {
		return
	}
	if e.position != path.last || e.isUnbalanced() || e.clemntCarried || e.offMap || e.leaked || !e.alive() {
		e.offsetPath = nil
		return
	}
	if e.blockedBy != path.blocker || path.blocker.deploySeq != path.deploySeq || !path.blocker.alive() {
		e.offsetPath = nil
		if e.position != path.start && e.blockedBy == nil {
			reconnectRoute(e)
		}
		return
	}
	samples := e.sim.spec.BlockOffsetProgress
	if len(path.blocker.blocking) > 1 {
		path.next = len(samples)
	}
	if path.next >= len(samples) || e.routePaused {
		return
	}
	p := samples[path.next]
	path.next++
	for i := range e.position {
		e.position[i] = path.start[i] + p*(path.end[i]-path.start[i])
	}
	path.last = e.position
}
