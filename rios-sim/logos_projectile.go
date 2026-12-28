package main

import "math"

const (
	defaultEnemyProjectileSpeed  = 8.0
	defaultProjectileColliderRad = 0.25
	defaultUnitHitboxRadius      = 0.25
)

// logosEnemyProjectile tracks an enemy ranged attack or linear skill projectile
// spawned while Logos S3 ("延异视阈") is active and intersecting the S3 field range.
type logosEnemyProjectile struct {
	Pos         [2]float64
	Source      *enemy
	Target      *operator
	EnemyATK    float64
	DamageType  string
	AttackTimes int
	RebornBonus float64

	// Client projectile taxonomy metadata (optional; zero values keep legacy
	// slowable/clearable tracking defaults for direct test struct literals).
	ProjectileKey  string
	MovementClass  string
	Speed          float64
	ColliderRadius float64
	LifeTime       float64
	Elapsed        float64
	NotSlowable    bool
	NotClearable   bool

	// Linear projectile fields (e.g. Black Snake ScreenAttack / Flame cross fireballs).
	Linear   bool
	Dir      [2]float64
	MaxDist  float64
	Traveled float64
	OnHitOp  func(op *operator, t float64, verdict *Verdict)
	OnHitCiv func(civ *enemy, t float64, verdict *Verdict)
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
// Logos S3 field intersects the projectile path AND the enemy's normal attack
// spawns a slowable/clearable projectile according to the client projectile
// taxonomy. Returns true when a tracked projectile was spawned (so immediate
// impact is deferred).
func logosTrySpawnEnemyProjectile(ops []*operator, e *enemy, target *operator, t float64, verdict *Verdict) bool {
	if e == nil || target == nil {
		return false
	}
	logosOp, s3Cells, moveScale := findActiveLogosS3(ops)
	if logosOp == nil || moveScale <= 0 {
		return false
	}
	ps, hasProj := resolveEnemyNormalProjectile(e.spec.EnemyID, e.spec.ApplyWay)
	if !hasProj || ps == nil {
		return false
	}
	slowable := ps.EffectiveSlowable()
	clearable := ps.EffectiveClearable()
	if !slowable && !clearable {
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
		Pos:            e.position,
		Source:         e,
		Target:         target,
		EnemyATK:       computeEnemyAttackATK(e, ops),
		DamageType:     e.spec.DamageType,
		AttackTimes:    times,
		RebornBonus:    e.rebornChargeBonus(),
		ProjectileKey:  ps.Key,
		MovementClass:  ps.MovementClass,
		Speed:          ps.EffectiveSpeed(defaultEnemyProjectileSpeed),
		ColliderRadius: ps.ColliderRadius,
		LifeTime:       ps.LifeTime,
		NotSlowable:    !slowable,
		NotClearable:   !clearable,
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
		trace("LOGOS-PROJ-SPAWN t=%.4f enemy=%s proj=%s move=%s speed=%.2f slow=%v clear=%v target=%s pos=%.2f,%.2f",
			t, e.spec.Name, ps.Key, ps.MovementClass, proj.Speed, slowable, clearable, target.spec.Name, e.position[0], e.position[1])
	}
	return true
}

// logosTrySpawnLinearProjectile intercepts a straight-line enemy skill
// projectile (such as Black Snake fireballs) when an active Logos S3 field
// intersects its path up to its current first collision point.
func logosTrySpawnLinearProjectile(
	ops []*operator,
	start, dir [2]float64,
	hitDist, maxDist, speed float64,
	label string,
	t float64,
	verdict *Verdict,
	onHitOp func(op *operator, t float64, verdict *Verdict),
	onHitCiv func(civ *enemy, t float64, verdict *Verdict),
) bool {
	return logosTrySpawnLinearProjectileSpec(
		ops, nil, start, dir, hitDist, maxDist, speed, label, t, verdict, onHitOp, onHitCiv,
	)
}

// logosTrySpawnLinearProjectileSpec intercepts a straight-line enemy skill
// projectile governed by an optional client ProjectileSpec.
func logosTrySpawnLinearProjectileSpec(
	ops []*operator,
	ps *ProjectileSpec,
	start, dir [2]float64,
	hitDist, maxDist, fallbackSpeed float64,
	label string,
	t float64,
	verdict *Verdict,
	onHitOp func(op *operator, t float64, verdict *Verdict),
	onHitCiv func(civ *enemy, t float64, verdict *Verdict),
) bool {
	logosOp, s3Cells, moveScale := findActiveLogosS3(ops)
	if logosOp == nil || moveScale <= 0 {
		return false
	}
	slowable := true
	clearable := true
	if ps != nil {
		slowable = ps.EffectiveSlowable()
		clearable = ps.EffectiveClearable()
		if !slowable && !clearable {
			return false
		}
	}
	dirLen := math.Hypot(dir[0], dir[1])
	if dirLen <= 1e-9 || maxDist <= 0 {
		return false
	}
	ndir := [2]float64{dir[0] / dirLen, dir[1] / dirLen}
	checkDist := hitDist
	if math.IsInf(checkDist, 1) || checkDist <= 0 || checkDist > maxDist {
		checkDist = maxDist
	}
	end := [2]float64{start[0] + ndir[0]*checkDist, start[1] + ndir[1]*checkDist}
	if !logosSegmentIntersectsCells(start, end, s3Cells) {
		return false
	}
	speed := fallbackSpeed
	if ps != nil && ps.Speed > 0 {
		speed = ps.Speed
	}
	if speed <= 0 {
		speed = defaultEnemyProjectileSpeed
	}
	proj := &logosEnemyProjectile{
		Pos:          start,
		Linear:       true,
		Dir:          ndir,
		MaxDist:      maxDist,
		Speed:        speed,
		NotSlowable:  !slowable,
		NotClearable: !clearable,
		OnHitOp:      onHitOp,
		OnHitCiv:     onHitCiv,
	}
	if ps != nil {
		proj.ProjectileKey = ps.Key
		proj.MovementClass = ps.MovementClass
		proj.ColliderRadius = ps.ColliderRadius
		proj.LifeTime = ps.LifeTime
	}
	logosOp.logosState.S3Projectiles = append(logosOp.logosState.S3Projectiles, proj)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T:    t,
			Kind: "logos_s3_projectile_spawn",
			Who:  label,
		})
	}
	if traceOn {
		trace("LOGOS-LINEAR-PROJ-SPAWN t=%.4f label=%s proj=%s speed=%.2f r=%.2f pos=%.2f,%.2f dir=%.2f,%.2f",
			t, label, proj.ProjectileKey, proj.Speed, proj.ColliderRadius, start[0], start[1], ndir[0], ndir[1])
	}
	return true
}

// tickLogosS3Projectiles advances all tracked projectiles on LogosBattleState.
// Slowable projectiles inside an active Logos S3 range move at
// baseSpeed * S3ProjectileMoveScale; projectiles outside (or non-slowable ones)
// move at baseSpeed.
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
		if p == nil {
			continue
		}
		p.Elapsed += dt
		if p.Linear {
			if p.LifeTime > 0 && p.Elapsed >= p.LifeTime {
				continue
			}
			speed := p.Speed
			if speed <= 0 {
				speed = defaultEnemyProjectileSpeed
			}
			if s3Active && !p.NotSlowable && inCells(s3Cells, cellOf(p.Pos)) {
				speed *= moveScale
			}
			projRad := p.ColliderRadius
			if projRad <= 0 {
				projRad = defaultProjectileColliderRad
			}
			hitHalfWidth := projRad + defaultUnitHitboxRadius
			step := speed * dt
			bestD := step + 1e-9
			var hitOp *operator
			var hitCiv *enemy
			for _, o := range ops {
				if o == nil || !o.alive() {
					continue
				}
				dx := o.cell[0] - p.Pos[0]
				dy := o.cell[1] - p.Pos[1]
				d := dx*p.Dir[0] + dy*p.Dir[1]
				perp := math.Abs(dx*p.Dir[1] - dy*p.Dir[0])
				if d > 1e-9 && d <= bestD && perp <= hitHalfWidth {
					bestD = d
					hitOp = o
					hitCiv = nil
				}
			}
			for _, e := range enemies {
				if e == nil || !e.civilian || !e.alive() || e.leaked || e.offMap {
					continue
				}
				dx := e.position[0] - p.Pos[0]
				dy := e.position[1] - p.Pos[1]
				d := dx*p.Dir[0] + dy*p.Dir[1]
				perp := math.Abs(dx*p.Dir[1] - dy*p.Dir[0])
				if d > 1e-9 && d < bestD && perp <= hitHalfWidth {
					bestD = d
					hitOp = nil
					hitCiv = e
				}
			}
			if hitOp != nil {
				if p.OnHitOp != nil {
					p.OnHitOp(hitOp, t, verdict)
				}
				continue
			}
			if hitCiv != nil {
				if p.OnHitCiv != nil {
					p.OnHitCiv(hitCiv, t, verdict)
				}
				continue
			}
			p.Pos[0] += p.Dir[0] * step
			p.Pos[1] += p.Dir[1] * step
			p.Traveled += step
			if p.Traveled < p.MaxDist {
				remaining = append(remaining, p)
			}
			continue
		}
		if p.Target == nil || !p.Target.alive() {
			continue
		}
		speed := p.Speed
		if speed <= 0 {
			speed = defaultEnemyProjectileSpeed
		}
		if s3Active && !p.NotSlowable && inCells(s3Cells, cellOf(p.Pos)) {
			speed *= moveScale
		}
		dx := p.Target.cell[0] - p.Pos[0]
		dy := p.Target.cell[1] - p.Pos[1]
		dist := math.Hypot(dx, dy)
		step := speed * dt
		if dist <= step || dist <= 1e-6 || (p.LifeTime > 0 && p.Elapsed >= p.LifeTime) {
			resolveEnemyAttackHits(p.Source, p.Target, ops, enemies, p.EnemyATK, p.AttackTimes, p.DamageType, p.RebornBonus, t, verdict)
			continue
		}
		p.Pos[0] += (dx / dist) * step
		p.Pos[1] += (dy / dist) * step
		remaining = append(remaining, p)
	}
	st.S3Projectiles = remaining
}

// clearLogosS3ProjectilesInRange destroys all clearable tracked projectiles
// currently inside Logos's S3 range (dealing 0 damage). Out-of-range or
// non-clearable projectiles are kept.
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
		if !p.NotClearable && inCells(s3Cells, cellOf(p.Pos)) {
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
