package main

import (
	"rios-sim/core"
	"slices"
	"sort"
)

var cardinalDirections = [...]string{"Right", "Left", "Up", "Down"}

// Resolve the selected level, falling back to the basic range only when the
// skill has no independent range. Never infer a shape from a distance.
func rosterForCandidate(c CandidateRow, roster *core.RosterRead) core.RosterEntry {
	if roster != nil {
		for _, e := range roster.Entries {
			if e.Name == c.Operator {
				if e.CharID == "" {
					e.CharID = c.CharID
				}
				return e
			}
		}
	}
	return core.RosterEntry{CharID: c.CharID, Name: c.Operator}
}

type loadoutRanges struct{ basic, active []Cell }

func resolvedRanges(c CandidateRow, roster *core.RosterRead) loadoutRanges {
	e := rosterForCandidate(c, roster)
	if e.CharID == "" {
		return loadoutRanges{}
	}
	table, err := LoadRangeTable()
	if err != nil {
		return loadoutRanges{}
	}
	code, _ := operatorRangeCode(e.CharID, e.Elite)
	self, _ := operatorCoversSelfCell(e.CharID)
	base := withSelfCell(table[code], self)
	r := loadoutRanges{basic: base, active: base}
	if c.Skill > 0 {
		id, _, err := selectedSkillID(e.CharID, c.Skill)
		if err != nil {
			return r
		}
		level := c.SkillLevel
		if level == 0 {
			level, _, _ = core.ResolveSkillTraining(core.DeployOrder{Operator: e.Name}, &e, id)
		}
		if sk, err := SkillMetaFor(id, level); err == nil && sk.RangeID != nil && *sk.RangeID != "" {
			if cells, ok := table[*sk.RangeID]; ok {
				r.active = cells
			}
		}
	}
	return r
}
func solverSkillCells(c CandidateRow, roster *core.RosterRead) []Cell {
	return resolvedRanges(c, roster).active
}

func absoluteCells(rel []Cell, c CandidateRow) [][2]int {
	fp, err := Footprint(rel, c.Direction, c.Position[0], c.Position[1])
	if err != nil {
		return nil
	}
	cells := make([][2]int, len(fp))
	for i, p := range fp {
		cells[i] = p
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i][0] != cells[j][0] {
			return cells[i][0] < cells[j][0]
		}
		return cells[i][1] < cells[j][1]
	})
	return slices.Compact(cells)
}

// Keep each mode independent. Cells and Dwell always describe the same
// mode, never the union of mutually exclusive attack ranges.
func (r loadoutRanges) score(c *CandidateRow, index *ArrivalIndex, heat threatHeat, atk float64) {
	c.baseCells = absoluteCells(r.basic, *c)
	c.activeCells = c.baseCells
	if !slices.Equal(r.basic, r.active) {
		c.activeCells = absoluteCells(r.active, *c)
	}
	c.baseDwell = heat.score(index, c.baseCells)
	c.activeDwell = heat.score(index, c.activeCells)
	c.Cells, c.Dwell = c.baseCells, c.baseDwell
	if c.activeDwell > c.Dwell {
		c.Cells, c.Dwell = c.activeCells, c.activeDwell
	}
	c.Visits = index.Count(c.Cells, negInf(), posInf())
	c.Value = c.Dwell * atk
}

func pathHits(rel []Cell, pos [2]int, dir string, path [][2]int) int {
	fp, err := Footprint(rel, dir, pos[0], pos[1])
	if err != nil {
		return 0
	}
	hits := 0
	for _, pt := range path {
		for _, cell := range fp {
			if pt == [2]int(cell) {
				hits++
				break
			}
		}
	}
	return hits
}

func bestPathFacing(rel []Cell, pos [2]int, path [][2]int) (string, int) {
	dir, best := "", 0
	for _, d := range cardinalDirections {
		if hits := pathHits(rel, pos, d, path); hits > best {
			dir, best = d, hits
		}
	}
	return dir, best
}

func remnantPath(records []RemnantPosRecord) [][2]int {
	var path [][2]int
	for _, rp := range records {
		path = append(path, rp.Cell)
		path = append(path, rp.Recent...)
		path = append(path, rp.Upcoming...)
	}
	return path
}

// Samples are captured at the same instant as the projectile field check.
// A collision automatically terminates the trace.
type barragePath struct {
	launch float64
	cells  [][2]int
}

func (p *barragePath) observe(cell [2]int) {
	if n := len(p.cells); n == 0 || p.cells[n-1] != cell {
		p.cells = append(p.cells, cell)
	}
}
