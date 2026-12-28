package main

import (
	"fmt"
	"math"
)

// Direction to coordinate step: (dx, dy)
// MAA convention: Right is (+1, 0), Left is (-1, 0), Up is (0, -1), Down is (0, 1)
func dirToDelta(dir string) (int, int) {
	switch dir {
	case "Right":
		return 1, 0
	case "Left":
		return -1, 0
	case "Up":
		return 0, -1
	case "Down":
		return 0, 1
	default:
		return 1, 0
	}
}

// Right turn: (dx, dy) -> (-dy, dx)
func rotateRight(dx, dy int) (int, int) {
	return -dy, dx
}

// chen3Qi wraps a unified ProjMoveGridBounce BattleProjectile for Chen3 S3
// ("赤刃明宵陈" 剑气), keeping its public fields synced for existing callers/tests.
type chen3Qi struct {
	Owner       string
	Atk         float64
	MinAtkScale float64
	HPRatio     float64
	Speed       float64 // 1.2
	X           float64
	Y           float64
	DX          int
	DY          int
	Hit         map[int]bool // enemy index -> hit during current straight segment

	engine *ProjectileEngine
	proj   *BattleProjectile
}

func newChen3Qi(owner string, pos Cell, dir string, atk, minAtkScale, hpRatio, speed float64) *chen3Qi {
	dx, dy := dirToDelta(dir)
	q := &chen3Qi{
		Owner:       owner,
		Atk:         atk,
		MinAtkScale: minAtkScale,
		HPRatio:     hpRatio,
		Speed:       speed,
		X:           float64(pos[0]),
		Y:           float64(pos[1]),
		DX:          dx,
		DY:          dy,
		Hit:         make(map[int]bool),
		engine:      newProjectileEngine(),
	}
	q.proj = q.engine.Spawn(&BattleProjectile{
		Label:         "chen3_s3_qi",
		Faction:       ProjectileFactionOperator,
		Mode:          ProjMoveGridBounce,
		ProjectileKey: "projectile_chr_chen3_s3",
		Pos:           [2]float64{q.X, q.Y},
		Origin:        [2]float64{q.X, q.Y},
		Dir:           [2]float64{float64(dx), float64(dy)},
		DX:            dx,
		DY:            dy,
		Speed:         speed,
		HitEnemies:    q.Hit,
	})
	return q
}

type chen3QiDamageEvent struct {
	EnemyIndex int
	Damage     float64
	Now        float64
}

// Tick moves qi, turns right when blocked, and collects hits via the unified
// ProjectileEngine (ProjMoveGridBounce).
func (q *chen3Qi) Tick(dt float64, walkable func(x, y int) bool, enemies []*enemy, now float64) ([]chen3QiDamageEvent, error) {
	if dt < 0 {
		return nil, fmt.Errorf("invalid dt for chen3 qi")
	}
	if q.engine == nil || q.proj == nil {
		q.engine = newProjectileEngine()
		if q.Hit == nil {
			q.Hit = make(map[int]bool)
		}
		q.proj = q.engine.Spawn(&BattleProjectile{
			Label:         "chen3_s3_qi",
			Faction:       ProjectileFactionOperator,
			Mode:          ProjMoveGridBounce,
			ProjectileKey: "projectile_chr_chen3_s3",
			Pos:           [2]float64{q.X, q.Y},
			Origin:        [2]float64{q.X, q.Y},
			Dir:           [2]float64{float64(q.DX), float64(q.DY)},
			DX:            q.DX,
			DY:            q.DY,
			Speed:         q.Speed,
			HitEnemies:    q.Hit,
		})
	}
	// Sync any external field mutations before stepping.
	q.proj.Pos[0] = q.X
	q.proj.Pos[1] = q.Y
	q.proj.DX = q.DX
	q.proj.DY = q.DY
	q.proj.Speed = q.Speed
	if q.Hit != nil {
		q.proj.HitEnemies = q.Hit
	}

	var events []chen3QiDamageEvent
	q.proj.OnHitEnemy = func(_ *BattleProjectile, e *enemy, t float64, _ *Verdict) {
		hpDmg := e.hp * q.HPRatio
		minDmg := q.Atk * q.MinAtkScale
		dmg := math.Max(hpDmg, minDmg)
		events = append(events, chen3QiDamageEvent{
			EnemyIndex: e.index,
			Damage:     dmg,
			Now:        t,
		})
	}
	if err := q.engine.Tick(dt, now, nil, enemies, walkable, nil); err != nil {
		return nil, err
	}
	q.X = q.proj.Pos[0]
	q.Y = q.proj.Pos[1]
	q.DX = q.proj.DX
	q.DY = q.proj.DY
	q.Hit = q.proj.HitEnemies
	return events, nil
}
