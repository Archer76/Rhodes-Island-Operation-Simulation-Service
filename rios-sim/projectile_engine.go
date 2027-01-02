package main

import (
	"fmt"
	"math"
	"strings"
)

// ProjectileFaction distinguishes enemy projectiles (which interact with
// operator interceptors such as Logos S3) from operator projectiles.
type ProjectileFaction int

const (
	ProjectileFactionEnemy ProjectileFaction = iota
	ProjectileFactionOperator
)

// ProjectileMoveMode enumerates the core client-aligned trajectory primitives
// shared by both enemy and operator projectiles.
type ProjectileMoveMode int

const (
	// ProjMoveHoming tracks a target unit (TargetOp / TargetEnemy) or a fixed
	// destination coordinate (DestPos), corresponding to AdvancedMovement,
	// ParacurveMovement, and BombdMovement.
	ProjMoveHoming ProjectileMoveMode = iota
	// ProjMoveLinear travels along a fixed unit direction vector (Dir) up to
	// MaxDist/LifeTime, supporting both single-hit stop (e.g. Black Snake
	// fireballs, Telex InfiniteAttack) and piercing/strip-width waves (e.g.
	// Oxi S3 waves, Muama/Mutwin line attacks).
	ProjMoveLinear
	// ProjMoveGridBounce steps along cardinal directions (DX, DY), turns right
	// on non-walkable tiles, and resets per-segment hit deduplication on turn
	// (e.g. Chen3 S3 sword qi).
	ProjMoveGridBounce
	// ProjMoveOrbit revolves around an anchor position at fixed radius and
	// angular speed (RotateAroundMovement, e.g. Lrmzrd fireballs).
	ProjMoveOrbit
)

// BattleProjectile is the unified runtime entity for all projectile archetypes
// (enemy or operator, homing, linear, piercing wave, grid-bounce, or orbital).
type BattleProjectile struct {
	ID      int
	Label   string
	Faction ProjectileFaction
	Mode    ProjectileMoveMode

	// Spatial & kinematic state.
	Pos            [2]float64
	Origin         [2]float64
	Dir            [2]float64
	Speed          float64
	ColliderRadius float64
	LifeTime       float64
	Elapsed        float64
	launchedAt     float64
	enteredS3      bool
	barrage        *barragePath
	MaxDist        float64
	Traveled       float64

	// Client taxonomy metadata.
	ProjectileKey string
	MovementClass string
	NotSlowable   bool
	NotClearable  bool

	// Linear / wave collision options.
	Piercing   bool
	MaxHitNum  int
	HitCount   int
	HalfWidth  float64 // >0 enables oriented strip collision (width = 2*HalfWidth)
	ProjRadius float64 // longitudinal half-thickness for strip waves

	// Grid-bounce options (ProjMoveGridBounce).
	DX int
	DY int

	// Orbital options (ProjMoveOrbit).
	OrbitAnchor       *enemy
	OrbitOrigin       [2]float64
	OrbitRadius       float64
	OrbitAngle        float64
	OrbitAngularSpeed float64 // rad/s

	// Homing targets (ProjMoveHoming).
	TargetOp        *operator
	targetDeploySeq int
	TargetEnemy     *enemy
	DestPos         [2]float64
	UseDestPos      bool

	// Per-target deduplication sets.
	HitEnemies map[int]bool
	HitOps     map[*operator]bool
	HitCivs    map[int]bool

	// Lifecycle callbacks.
	OnHitEnemy func(p *BattleProjectile, e *enemy, t float64, verdict *Verdict)
	OnHitOp    func(p *BattleProjectile, op *operator, t float64, verdict *Verdict)
	OnHitCiv   func(p *BattleProjectile, civ *enemy, t float64, verdict *Verdict)
	OnArrive   func(p *BattleProjectile, t float64, verdict *Verdict)
	OnTurn     func(p *BattleProjectile, dx, dy int)
}

// ProjectileEngine manages active BattleProjectiles for operator or enemy
// subsystems, providing reusable kinematics, collision, and Logos S3 field
// interaction without per-character boilerplate.
type ProjectileEngine struct {
	Projectiles []*BattleProjectile
	nextID      int
	ticking     bool
}

func newProjectileEngine() *ProjectileEngine {
	return &ProjectileEngine{}
}

// Only moving shots use the flight queue. Interception flags never determine
// whether a shot travels (e.g. a non-clearable parabolic shell still flies).
func enemyShot(ps *ProjectileSpec, pos [2]float64, label string, t float64) *BattleProjectile {
	if ps == nil || ps.Speed <= 0 || ps.MovementClass == MovementStationary || ps.MovementClass == MovementAttachToTarget {
		return nil
	}
	return &BattleProjectile{
		Faction: ProjectileFactionEnemy, Mode: ProjMoveHoming, Pos: pos, Label: label, launchedAt: t,
		ProjectileKey: ps.Key, MovementClass: ps.MovementClass, Speed: ps.Speed,
		ColliderRadius: ps.ColliderRadius, LifeTime: ps.LifeTime,
		NotSlowable: !ps.EffectiveSlowable(), NotClearable: !ps.EffectiveClearable(),
	}
}

func spawnEnemySkillProjectile(ctx *simCtx, e *enemy, target *operator, dest [2]float64, fixed bool, hint, key, label string, t float64, deliver func(float64, *Verdict)) bool {
	ps, _ := resolveEnemyAbilityProjectile(e.spec.EnemyID, hint, key)
	p := enemyShot(ps, e.position, label, t)
	if p == nil {
		return false
	}
	p.TargetOp, p.DestPos, p.UseDestPos = target, dest, fixed
	p.OnArrive = func(_ *BattleProjectile, hitT float64, v *Verdict) { deliver(hitT, v) }
	ctx.enemyProjectiles.Spawn(p)
	return true
}

// Snapshot attack parameters at launch. Resolve defenses and hit hooks against
// the original target and the current battlefield at impact.
func spawnEnemyAttack(e *enemy, target *operator, ops []*operator, atk float64, times int, t float64) bool {
	return spawnEnemyAttackMode(e, target, ops, atk, times, t, e.blockedBy != nil)
}

func spawnEnemyAttackMode(e *enemy, target *operator, ops []*operator, atk float64, times int, t float64, blockedAtLaunch bool) bool {
	if e.sim == nil || e.spec.ApplyWay != "RANGED" {
		return false
	}
	if blockedAtLaunch {
		// Hybrid units switch to a melee Combat action when blocked.
		profile, ok := lookupEnemyAttackProfile(e.spec.EnemyID)
		if !ok {
			return false
		}
		for _, a := range profile.Abilities {
			if strings.HasSuffix(a.Path, "/Combat") && a.Class == "MeleeAttack" {
				return false
			}
		}
	}
	ps, _ := resolveEnemyNormalProjectile(e.spec.EnemyID, e.spec.ApplyWay)
	p := enemyShot(ps, e.position, e.spec.Name, t)
	if p == nil {
		return false
	}
	if atk < 0 {
		atk = computeEnemyAttackATK(e, ops)
	}
	kind, bonus := e.spec.DamageType, e.rebornChargeBonus()
	p.TargetOp = target
	p.OnArrive = func(_ *BattleProjectile, hitT float64, v *Verdict) {
		resolveEnemyAttackHits(e, target, *e.sim.ops, *e.sim.enemies, atk, times, kind, bonus, hitT, v)
	}
	e.sim.enemyProjectiles.Spawn(p)
	return true
}

// Spawn registers a projectile into the engine and initializes its Origin and
// hit-dedup maps if needed.
func (pe *ProjectileEngine) Spawn(p *BattleProjectile) *BattleProjectile {
	if pe == nil || p == nil {
		return p
	}
	pe.nextID++
	p.ID = pe.nextID
	if p.TargetOp != nil {
		p.targetDeploySeq = p.TargetOp.deploySeq
	}
	if p.Origin == ([2]float64{}) {
		p.Origin = p.Pos
	}
	if p.Mode == ProjMoveGridBounce && p.HitEnemies == nil {
		p.HitEnemies = make(map[int]bool)
	}
	pe.Projectiles = append(pe.Projectiles, p)
	return p
}

// Clear removes all active projectiles from the engine.
func (pe *ProjectileEngine) Clear() {
	if pe == nil {
		return
	}
	pe.Projectiles = nil
}

// ClearEnemyProjectilesInCells destroys all clearable enemy-faction
// projectiles currently inside cells and returns the count removed.
func (pe *ProjectileEngine) ClearEnemyProjectilesInCells(cells [][2]int) int {
	if pe == nil || len(pe.Projectiles) == 0 || len(cells) == 0 {
		return 0
	}
	cleared := 0
	for i, p := range pe.Projectiles {
		if p != nil && p.Faction == ProjectileFactionEnemy && !p.NotClearable && inCells(cells, cellOf(p.Pos)) {
			pe.Projectiles[i] = nil
			cleared++
		}
	}
	// A hit can kill Logos and clear other shots from inside their Tick.
	// Keep indices stable until all callbacks have returned.
	if !pe.ticking && cleared > 0 {
		pe.compact()
	}
	return cleared
}

func (pe *ProjectileEngine) compact() {
	kept := pe.Projectiles[:0]
	for _, p := range pe.Projectiles {
		if p != nil {
			kept = append(kept, p)
		}
	}
	clear(pe.Projectiles[len(kept):])
	pe.Projectiles = kept
}

// Tick advances all projectiles in the engine by dt seconds.
func (pe *ProjectileEngine) Tick(
	dt, t float64,
	ops []*operator,
	enemies []*enemy,
	walkable func(x, y int) bool,
	verdict *Verdict,
) error {
	if pe == nil || len(pe.Projectiles) == 0 {
		return nil
	}
	if dt < 0 {
		return fmt.Errorf("invalid dt for projectile engine: %v", dt)
	}
	if dt == 0 {
		return nil
	}

	_, s3Cells, moveScale := findActiveLogosS3(ops)
	s3Active := len(s3Cells) > 0 && moveScale > 0

	pe.ticking = true
	for i, p := range pe.Projectiles {
		if p == nil || (p.Faction == ProjectileFactionEnemy && t <= p.launchedAt) {
			continue
		}
		p.Elapsed += dt
		if p.LifeTime > 0 && p.Elapsed > p.LifeTime+1e-9 {
			pe.Projectiles[i] = nil
			continue
		}

		if p.barrage != nil {
			p.barrage.observe(cellOf(p.Pos))
		}
		speedMul := 1.0
		if p.Faction == ProjectileFactionEnemy && s3Active && !p.NotSlowable && inCells(s3Cells, cellOf(p.Pos)) {
			speedMul = moveScale
			// Retain the interception witness, now at first field contact.
			if !p.enteredS3 && verdict != nil {
				p.enteredS3 = true
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "logos_s3_projectile_spawn", Who: p.Label})
			}
		}

		alive := true
		switch p.Mode {
		case ProjMoveHoming:
			alive = pe.tickHoming(p, dt, t, speedMul, verdict)
		case ProjMoveLinear:
			alive = pe.tickLinear(p, dt, t, speedMul, ops, enemies, verdict)
		case ProjMoveGridBounce:
			alive = pe.tickGridBounce(p, dt, t, speedMul, walkable, enemies, verdict)
		case ProjMoveOrbit:
			alive = pe.tickOrbit(p, dt, t, speedMul, ops, enemies, verdict)
		}
		if !alive || (p.LifeTime > 0 && p.Elapsed >= p.LifeTime-1e-9) {
			pe.Projectiles[i] = nil
		}
	}
	pe.ticking = false
	pe.compact()
	return nil
}

func (pe *ProjectileEngine) tickHoming(p *BattleProjectile, dt, t, speedMul float64, verdict *Verdict) bool {
	var dest [2]float64
	if p.UseDestPos {
		dest = p.DestPos
	} else if p.Faction == ProjectileFactionEnemy {
		if p.TargetOp == nil || !p.TargetOp.alive() || p.TargetOp.deploySeq != p.targetDeploySeq {
			return false
		}
		dest = p.TargetOp.cell
	} else {
		if p.TargetEnemy == nil || !p.TargetEnemy.alive() || p.TargetEnemy.leaked || p.TargetEnemy.offMap {
			return false
		}
		dest = p.TargetEnemy.position
	}

	speed := p.Speed
	if speed <= 0 {
		speed = defaultEnemyProjectileSpeed
	}
	step := speed * speedMul * dt
	dx := dest[0] - p.Pos[0]
	dy := dest[1] - p.Pos[1]
	dist := math.Hypot(dx, dy)
	if dist <= step+1e-9 {
		p.Pos = dest
		if p.OnArrive != nil {
			p.OnArrive(p, t, verdict)
		} else if p.Faction == ProjectileFactionEnemy && p.OnHitOp != nil && p.TargetOp != nil && p.TargetOp.alive() {
			p.OnHitOp(p, p.TargetOp, t, verdict)
		} else if p.Faction == ProjectileFactionOperator && p.OnHitEnemy != nil && p.TargetEnemy != nil && p.TargetEnemy.alive() {
			p.OnHitEnemy(p, p.TargetEnemy, t, verdict)
		}
		return false
	}
	p.Pos[0] += (dx / dist) * step
	p.Pos[1] += (dy / dist) * step
	return true
}

func (pe *ProjectileEngine) tickLinear(
	p *BattleProjectile,
	dt, t, speedMul float64,
	ops []*operator,
	enemies []*enemy,
	verdict *Verdict,
) bool {
	speed := p.Speed
	if speed <= 0 {
		speed = defaultEnemyProjectileSpeed
	}
	step := speed * speedMul * dt

	if p.Faction == ProjectileFactionOperator {
		p.Traveled += step
		p.Pos[0] = p.Origin[0] + p.Dir[0]*p.Traveled
		p.Pos[1] = p.Origin[1] + p.Dir[1]*p.Traveled
		if p.OnHitEnemy != nil {
			for _, e := range enemies {
				if e == nil || e.hp <= 0 || e.leaked || e.offMap {
					continue
				}
				if p.HitEnemies != nil && p.HitEnemies[e.index] {
					continue
				}
				if projectileLinearHitsPoint(p, e.position) {
					if p.HitEnemies == nil {
						p.HitEnemies = make(map[int]bool)
					}
					p.HitEnemies[e.index] = true
					p.HitCount++
					p.OnHitEnemy(p, e, t, verdict)
					if !p.Piercing && (p.MaxHitNum <= 1 || p.HitCount >= p.MaxHitNum) {
						return false
					}
					if p.MaxHitNum > 0 && p.HitCount >= p.MaxHitNum {
						return false
					}
				}
			}
		}
		return p.MaxDist <= 0 || p.Traveled < p.MaxDist
	}

	// Enemy-faction linear projectile.
	projRad := p.ColliderRadius
	if projRad <= 0 {
		projRad = defaultProjectileColliderRad
	}
	hitHalfWidth := projRad + defaultUnitHitboxRadius
	if p.HalfWidth > 0 {
		hitHalfWidth = p.HalfWidth
	}

	if p.Piercing {
		for _, o := range ops {
			if o == nil || !o.alive() {
				continue
			}
			if p.HitOps != nil && p.HitOps[o] {
				continue
			}
			dx := o.cell[0] - p.Pos[0]
			dy := o.cell[1] - p.Pos[1]
			d := dx*p.Dir[0] + dy*p.Dir[1]
			perp := math.Abs(dx*p.Dir[1] - dy*p.Dir[0])
			if d >= -projRad && d <= step+projRad && perp <= hitHalfWidth {
				if p.HitOps == nil {
					p.HitOps = make(map[*operator]bool)
				}
				p.HitOps[o] = true
				p.HitCount++
				if p.OnHitOp != nil {
					p.OnHitOp(p, o, t, verdict)
				}
				if p.MaxHitNum > 0 && p.HitCount >= p.MaxHitNum {
					return false
				}
			}
		}
		p.Pos[0] += p.Dir[0] * step
		p.Pos[1] += p.Dir[1] * step
		p.Traveled += step
		return p.MaxDist <= 0 || p.Traveled < p.MaxDist
	}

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
		if p.OnHitCiv == nil || e == nil || !e.civilian || !e.alive() || e.leaked || e.offMap {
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
			p.OnHitOp(p, hitOp, t, verdict)
		}
		return false
	}
	if hitCiv != nil {
		if p.OnHitCiv != nil {
			p.OnHitCiv(p, hitCiv, t, verdict)
		}
		return false
	}
	p.Pos[0] += p.Dir[0] * step
	p.Pos[1] += p.Dir[1] * step
	p.Traveled += step
	return p.MaxDist <= 0 || p.Traveled < p.MaxDist
}

// projectileLinearHitsPoint checks whether an oriented strip wave or circular
// linear projectile overlaps targetPos.
func projectileLinearHitsPoint(p *BattleProjectile, targetPos [2]float64) bool {
	if p.HalfWidth > 0 {
		projDist := (targetPos[0]-p.Origin[0])*p.Dir[0] + (targetPos[1]-p.Origin[1])*p.Dir[1]
		lateralDist := math.Abs((targetPos[0]-p.Origin[0])*(-p.Dir[1]) + (targetPos[1]-p.Origin[1])*p.Dir[0])
		thick := p.ProjRadius
		if thick <= 0 {
			thick = 0.5
		}
		return math.Abs(projDist-p.Traveled) <= thick && lateralDist <= p.HalfWidth
	}
	rad := p.ColliderRadius
	if rad <= 0 {
		rad = defaultProjectileColliderRad
	}
	return math.Hypot(targetPos[0]-p.Pos[0], targetPos[1]-p.Pos[1]) <= rad+defaultUnitHitboxRadius
}

func (pe *ProjectileEngine) tickGridBounce(
	p *BattleProjectile,
	dt, t, speedMul float64,
	walkable func(x, y int) bool,
	enemies []*enemy,
	verdict *Verdict,
) bool {
	step := p.Speed * speedMul * dt
	remain := step
	for remain > 0 {
		move := math.Min(remain, 1.0)
		nx := p.Pos[0] + float64(p.DX)*move
		ny := p.Pos[1] + float64(p.DY)*move
		tx := int(math.Round(nx))
		ty := int(math.Round(ny))

		if walkable != nil && !walkable(tx, ty) {
			turned := false
			curDX, curDY := p.DX, p.DY
			for i := 0; i < 4; i++ {
				curDX, curDY = rotateRight(curDX, curDY)
				if walkable(int(math.Round(p.Pos[0]))+curDX, int(math.Round(p.Pos[1]))+curDY) {
					p.DX = curDX
					p.DY = curDY
					p.Dir = [2]float64{float64(curDX), float64(curDY)}
					p.HitEnemies = make(map[int]bool)
					if p.OnTurn != nil {
						p.OnTurn(p, curDX, curDY)
					}
					turned = true
					break
				}
			}
			if !turned {
				remain = 0
				break
			}
			remain -= move
			continue
		}

		p.Pos[0] = nx
		p.Pos[1] = ny
		p.Traveled += move
		remain -= move

		if p.OnHitEnemy != nil {
			curCell := Cell{int(math.Round(p.Pos[0])), int(math.Round(p.Pos[1]))}
			for _, e := range enemies {
				if e == nil || e.hp <= 0 || e.leaked || e.offMap {
					continue
				}
				ex, ey := e.cell()
				if ex == curCell[0] && ey == curCell[1] {
					if p.HitEnemies == nil {
						p.HitEnemies = make(map[int]bool)
					}
					if !p.HitEnemies[e.index] {
						p.HitEnemies[e.index] = true
						p.HitCount++
						p.OnHitEnemy(p, e, t, verdict)
					}
				}
			}
		}
	}
	return true
}

func (pe *ProjectileEngine) tickOrbit(
	p *BattleProjectile,
	dt, t, speedMul float64,
	ops []*operator,
	enemies []*enemy,
	verdict *Verdict,
) bool {
	origin := p.OrbitOrigin
	if p.OrbitAnchor != nil {
		if !p.OrbitAnchor.alive() || p.OrbitAnchor.leaked || p.OrbitAnchor.offMap {
			return false
		}
		origin = p.OrbitAnchor.position
	}
	p.OrbitAngle = math.Mod(p.OrbitAngle+p.OrbitAngularSpeed*speedMul*dt, 2.0*math.Pi)
	p.Pos[0] = origin[0] + p.OrbitRadius*math.Cos(p.OrbitAngle)
	p.Pos[1] = origin[1] + p.OrbitRadius*math.Sin(p.OrbitAngle)

	rad := p.ColliderRadius
	if rad <= 0 {
		rad = 0.45
	}
	if p.Faction == ProjectileFactionEnemy {
		for _, op := range ops {
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-p.Pos[0], op.cell[1]-p.Pos[1]) <= rad+1e-9 {
				if p.OnHitOp != nil {
					p.OnHitOp(p, op, t, verdict)
				}
				if !p.Piercing {
					return false
				}
			}
		}
	} else {
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			if math.Hypot(e.position[0]-p.Pos[0], e.position[1]-p.Pos[1]) <= rad+1e-9 {
				if p.OnHitEnemy != nil {
					p.OnHitEnemy(p, e, t, verdict)
				}
				if !p.Piercing {
					return false
				}
			}
		}
	}
	return true
}
