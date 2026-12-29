package main

const (
	defaultEnemyProjectileSpeed  = 8.0
	defaultProjectileColliderRad = 0.25
	defaultUnitHitboxRadius      = 0.25
)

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

// logosS3SpeedScaleAt returns the active Logos S3 projectile movement multiplier
// at pos for a projectile governed by ps (1.0 when unaffected).
func logosS3SpeedScaleAt(ops []*operator, pos [2]float64, ps *ProjectileSpec) float64 {
	if ps != nil && !ps.EffectiveSlowable() {
		return 1.0
	}
	_, s3Cells, moveScale := findActiveLogosS3(ops)
	if len(s3Cells) == 0 || moveScale <= 0 {
		return 1.0
	}
	if inCells(s3Cells, cellOf(pos)) {
		return moveScale
	}
	return 1.0
}

// logosS3ConsumeClearedAt reports whether any Logos S3 clear event since lastEpoch
// covered pos for a clearable projectile, returning (cleared, latestEpoch).
func logosS3CheckClearedAt(ops []*operator, pos [2]float64, ps *ProjectileSpec, lastEpoch int) (bool, int) {
	if ps != nil && !ps.EffectiveClearable() {
		return false, lastEpoch
	}
	maxEpoch := lastEpoch
	cleared := false
	for _, op := range ops {
		if op == nil || op.spec.CharID != logosCharID || op.logosState == nil {
			continue
		}
		st := op.logosState
		if st.S3ClearEpoch > lastEpoch {
			if st.S3ClearEpoch > maxEpoch {
				maxEpoch = st.S3ClearEpoch
			}
			if inCells(st.S3LastClearCells, cellOf(pos)) {
				cleared = true
			}
		}
	}
	return cleared, maxEpoch
}

// clearLogosS3ProjectilesInRange destroys all clearable tracked projectiles
// currently inside Logos's S3 range (dealing 0 damage). Out-of-range or
// non-clearable projectiles are kept.
func clearLogosS3ProjectilesInRange(op *operator, st *LogosBattleState, t float64, verdict *Verdict) {
	if st == nil {
		return
	}
	s3Cells := logosS3Range(op)
	if len(s3Cells) == 0 {
		return
	}
	st.S3ClearEpoch++
	st.S3LastClearCells = s3Cells
	if op.sim != nil && op.sim.enemyProjectiles.ClearEnemyProjectilesInCells(s3Cells) > 0 && verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "logos_s3_projectile_clear", Who: op.spec.Name})
	}
}
