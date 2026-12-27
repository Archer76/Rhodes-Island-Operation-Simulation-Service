package main

import "math"

// These are targetable, stationary enemy devices. Their own destruction is
// not a scheduled kill. The branch child, once spawned, must be defeated.
type h11Larva struct {
	branch   ch11Branch
	unit     *enemy
	released bool
	pulse    float64
}

type h11Battle struct {
	cfg          *h11Config
	high, sealed map[[2]int]bool
	larvas       []*h11Larva
}

func (ctx *simCtx) initH11(cfg *h11Config) {
	h := &h11Battle{cfg: cfg, sealed: make(map[[2]int]bool), high: make(map[[2]int]bool)}
	ctx.h11 = h
	for _, c := range cfg.Highlands {
		h.high[c] = true
	}
	for _, br := range cfg.Branches {
		pos := [2]float64{float64(br.Cell[0]), float64(br.Cell[1])}
		// Lv.1 汲营枯枝 (PRTS). stage enemy attribute runes do not modify traps.
		sp := SpawnSpec{EnemyID: larvaID, Name: "汲营枯枝", HP: 40000, ATK: 250, RES: 10, TauntLevel: -1, Unblockable: true, SkillAtkNoNormal: true,
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}}
		e := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
		ctx.nextEnemyIndex++
		l := &h11Larva{branch: br, unit: e}
		h.larvas = append(h.larvas, l)
		*ctx.enemies = append(*ctx.enemies, e)
	}
}

func (h *h11Battle) tickLarvas(ctx *simCtx, dt, t float64) {
	if ctx.ops == nil {
		return
	}
	for _, l := range h.larvas {
		e := l.unit
		if l.released || !e.alive() || e.hp > e.spec.HP*0.5 {
			continue
		}
		l.pulse += dt
		for l.pulse >= 4-1e-9 {
			l.pulse -= 4
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDist(op.cell, e.position) <= 1.1+1e-9 {
					op.applyElementDamage(elemDark, e.spec.ATK, t)
				}
			}
		}
	}
}

func (h *h11Battle) releaseLarvas(ctx *simCtx, scheduledDone bool, t float64) {
	if scheduledDone {
		for _, e := range *ctx.enemies {
			if e.index < len(ctx.spec.Spawns) && !e.leaked && (e.alive() || e.pendingReborn()) {
				scheduledDone = false
				break
			}
		}
	}
	for _, l := range h.larvas {
		if l.released || (!scheduledDone && l.unit.alive()) {
			continue
		}
		l.released = true
		l.unit.hp = 0
		l.unit.costAwarded = true
		sp := l.branch.Child
		sp.Time = t
		child := newEnemy(sp, ctx.nextEnemyIndex, l.unit.position, ctx)
		ctx.nextEnemyIndex++
		*ctx.enemies = append(*ctx.enemies, child)
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "ch11_larva_release", Who: child.spec.Name})
		}
		ctx.Trace("LARVA t=%.4f idx=%d pos=%v hp=%.1f end=%t", t, child.index, child.position, child.hp, scheduledDone)
	}
}

func ch11Highland(ctx *simCtx, op *operator) bool {
	if ctx != nil && ctx.h11 != nil {
		return ctx.h11.high[mrOpCell(op)]
	}
	return op.spec.BlockCnt <= 0
}

func (h *h11Battle) larvaExposure(cell [2]float64, dt float64) (low, high float64) {
	for _, l := range h.larvas {
		if l.released || !l.unit.alive() || victoriaDist(cell, l.unit.position) > 1.1+1e-9 {
			continue
		}
		low = math.Max(low, l.branch.Pollution.Low*dt)
		high = math.Max(high, l.branch.Pollution.High*dt)
	}
	return
}
