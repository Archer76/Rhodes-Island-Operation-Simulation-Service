package main

import "math"

const defaultEnemyProjectileSpeed = 8.0

// logosEnemyProjectile tracks an enemy ranged attack projectile spawned while
// Logos S3 ("延异视阈") is active and intersecting the S3 field range.
type logosEnemyProjectile struct {
	Pos         [2]float64
	Source      *enemy
	Target      *operator
	EnemyATK    float64
	DamageType  string
	AttackTimes int
	RebornBonus float64
}

// logosS3Range returns Logos's S3 absolute cell footprint (independent of
// whether op.skillActive is currently true, so S3 deactivation/exit can still
// clear projectiles inside the S3 range).
func logosS3Range(op *operator) [][2]int {
	if op == nil {
		return nil
	}
	if op.spec.LogosSource != nil && len(op.spec.LogosSource.SkillRangeAbsCells) > 0 {
		return op.spec.LogosSource.SkillRangeAbsCells
	}
	return op.spec.Range
}

func findActiveLogosS3(ops []*operator) (*operator, [][2]int, float64) {
	for _, op := range ops {
		if op == nil || !op.alive() || op.spec.CharID != logosCharID || op.logosState == nil {
			continue
		}
		cfg := op.logosState.Config
		if op.skillActive && cfg != nil && cfg.Slot == 3 && cfg.S3ProjectileMoveScale > 0 {
			return op, logosS3Range(op), cfg.S3ProjectileMoveScale
		}
	}
	return nil, nil, 0
}

func logosSegmentIntersectsCells(start, end [2]float64, cells [][2]int) bool {
	if len(cells) == 0 {
		return false
	}
	if inCells(cells, cellOf(start)) || inCells(cells, cellOf(end)) {
		return true
	}
	dx := end[0] - start[0]
	dy := end[1] - start[1]
	dist := math.Hypot(dx, dy)
	if dist <= 0 {
		return false
	}
	steps := int(math.Ceil(dist / 0.25))
	for i := 1; i < steps; i++ {
		f := float64(i) / float64(steps)
		p := [2]float64{start[0] + dx*f, start[1] + dy*f}
		if inCells(cells, cellOf(p)) {
			return true
		}
	}
	return false
}

// logosTrySpawnEnemyProjectile intercepts a ranged enemy attack when an active
// Logos S3 field intersects the projectile path. Returns true when a tracked
// projectile was spawned (so immediate impact is deferred).
func logosTrySpawnEnemyProjectile(ops []*operator, e *enemy, target *operator, t float64, verdict *Verdict) bool {
	if e == nil || target == nil {
		return false
	}
	logosOp, s3Cells, moveScale := findActiveLogosS3(ops)
	if logosOp == nil || moveScale <= 0 {
		return false
	}
	if !logosSegmentIntersectsCells(e.position, target.cell, s3Cells) {
		return false
	}
	times := e.spec.AttackTimes
	if times < 1 {
		times = 1
	}
	proj := &logosEnemyProjectile{
		Pos:         e.position,
		Source:      e,
		Target:      target,
		EnemyATK:    computeEnemyAttackATK(e, ops),
		DamageType:  e.spec.DamageType,
		AttackTimes: times,
		RebornBonus: e.rebornChargeBonus(),
	}
	logosOp.logosState.S3Projectiles = append(logosOp.logosState.S3Projectiles, proj)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T:    t,
			Kind: "logos_s3_projectile_spawn",
			Who:  e.spec.Name + " → " + target.spec.Name,
		})
	}
	if traceOn {
		trace("LOGOS-PROJ-SPAWN t=%.4f enemy=%s target=%s pos=%.2f,%.2f",
			t, e.spec.Name, target.spec.Name, e.position[0], e.position[1])
	}
	return true
}

// tickLogosS3Projectiles advances all tracked projectiles on LogosBattleState.
// Projectiles inside an active Logos S3 range move at baseSpeed * S3ProjectileMoveScale;
// projectiles outside (or after S3 ends for out-of-range survivors) move at baseSpeed.
func tickLogosS3Projectiles(op *operator, st *LogosBattleState, ops []*operator, enemies []*enemy, dt, t float64, verdict *Verdict) {
	if st == nil || len(st.S3Projectiles) == 0 || dt <= 0 {
		return
	}
	var s3Cells [][2]int
	moveScale := 1.0
	s3Active := op != nil && op.alive() && op.skillActive && st.Config != nil &&
		st.Config.Slot == 3 && st.Config.S3ProjectileMoveScale > 0
	if s3Active {
		s3Cells = logosS3Range(op)
		moveScale = st.Config.S3ProjectileMoveScale
	}

	remaining := st.S3Projectiles[:0]
	for _, p := range st.S3Projectiles {
		if p == nil || p.Target == nil || !p.Target.alive() {
			continue
		}
		speed := defaultEnemyProjectileSpeed
		if s3Active && inCells(s3Cells, cellOf(p.Pos)) {
			speed *= moveScale
		}
		dx := p.Target.cell[0] - p.Pos[0]
		dy := p.Target.cell[1] - p.Pos[1]
		dist := math.Hypot(dx, dy)
		step := speed * dt
		if dist <= step || dist <= 1e-6 {
			resolveEnemyAttackHits(p.Source, p.Target, ops, enemies, p.EnemyATK, p.AttackTimes, p.DamageType, p.RebornBonus, t, verdict)
			continue
		}
		p.Pos[0] += (dx / dist) * step
		p.Pos[1] += (dy / dist) * step
		remaining = append(remaining, p)
	}
	st.S3Projectiles = remaining
}

// clearLogosS3ProjectilesInRange destroys all tracked projectiles currently
// inside Logos's S3 range (dealing 0 damage). Out-of-range projectiles are kept.
func clearLogosS3ProjectilesInRange(op *operator, st *LogosBattleState, t float64, verdict *Verdict) {
	if st == nil || len(st.S3Projectiles) == 0 {
		return
	}
	s3Cells := logosS3Range(op)
	if len(s3Cells) == 0 {
		return
	}
	remaining := st.S3Projectiles[:0]
	cleared := 0
	for _, p := range st.S3Projectiles {
		if p == nil {
			continue
		}
		if inCells(s3Cells, cellOf(p.Pos)) {
			cleared++
			continue
		}
		remaining = append(remaining, p)
	}
	st.S3Projectiles = remaining
	if cleared > 0 {
		if verdict != nil {
			who := ""
			if op != nil {
				who = op.spec.Name
			}
			verdict.Events = append(verdict.Events, Event{
				T:    t,
				Kind: "logos_s3_projectile_clear",
				Who:  who,
			})
		}
		if traceOn {
			trace("LOGOS-PROJ-CLEAR t=%.4f cleared=%d remaining=%d", t, cleared, len(remaining))
		}
	}
}
