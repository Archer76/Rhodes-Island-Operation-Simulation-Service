package main

import (
	"math"
	"testing"
)

func makeTestLogosS3Operator(cells [][2]int, moveScale float64) *operator {
	cfg := &LogosRuntimeConfig{
		Slot:                  3,
		S3ProjectileMoveScale: moveScale,
	}
	return &operator{
		spec: OperatorSpec{
			CharID: logosCharID,
			Name:   "Logos",
			MaxHP:  2000,
			Range:  cells,
			LogosSource: &LogosSourceSpec{
				SkillRangeAbsCells: cells,
			},
		},
		hp:          2000,
		cell:        [2]float64{float64(cells[0][0]), float64(cells[0][1])},
		skillActive: true,
		logosState:  newLogosBattleState(cfg, 1),
	}
}

func makeTestTargetOperator(name string, x, y, hp float64) *operator {
	return &operator{
		spec: OperatorSpec{
			CharID: "char_test_op",
			Name:   name,
			MaxHP:  hp,
		},
		hp:   hp,
		cell: [2]float64{x, y},
	}
}

func TestProjectileEngineFourModes(t *testing.T) {
	// 1. Homing (operator -> enemy)
	eng := newProjectileEngine()
	e1 := &enemy{
		index:    1,
		spec:     SpawnSpec{EnemyID: "enemy_test", Name: "Target1", HP: 1000},
		hp:       1000,
		position: [2]float64{4, 0},
	}
	homingHits := 0
	eng.Spawn(&BattleProjectile{
		Label:       "op_homing",
		Faction:     ProjectileFactionOperator,
		Mode:        ProjMoveHoming,
		Pos:         [2]float64{0, 0},
		Speed:       4.0,
		TargetEnemy: e1,
		OnHitEnemy: func(_ *BattleProjectile, e *enemy, _ float64, _ *Verdict) {
			homingHits++
			e.hp -= 250
		},
	})
	if err := eng.Tick(0.5, 0.5, nil, []*enemy{e1}, nil, nil); err != nil {
		t.Fatalf("Tick homing 0.5s: %v", err)
	}
	if homingHits != 0 || len(eng.Projectiles) != 1 {
		t.Fatalf("expected homing still in flight at 0.5s, hits=%d len=%d", homingHits, len(eng.Projectiles))
	}
	if err := eng.Tick(0.6, 1.1, nil, []*enemy{e1}, nil, nil); err != nil {
		t.Fatalf("Tick homing 1.1s: %v", err)
	}
	if homingHits != 1 || e1.hp != 750 || len(eng.Projectiles) != 0 {
		t.Fatalf("expected homing impact, hits=%d hp=%.1f len=%d", homingHits, e1.hp, len(eng.Projectiles))
	}

	// 2. Linear piercing strip wave (operator -> multiple enemies)
	e2 := &enemy{
		index:    2,
		spec:     SpawnSpec{EnemyID: "enemy_test2", Name: "Target2", HP: 1000},
		hp:       1000,
		position: [2]float64{2, 0.4},
	}
	e3 := &enemy{
		index:    3,
		spec:     SpawnSpec{EnemyID: "enemy_test3", Name: "Target3", HP: 1000},
		hp:       1000,
		position: [2]float64{4, -0.4},
	}
	waveHits := 0
	eng.Spawn(&BattleProjectile{
		Label:      "op_wave",
		Faction:    ProjectileFactionOperator,
		Mode:       ProjMoveLinear,
		Pos:        [2]float64{0, 0},
		Dir:        [2]float64{1, 0},
		Speed:      4.0,
		MaxDist:    5.0,
		Piercing:   true,
		HalfWidth:  1.0,
		ProjRadius: 0.6,
		OnHitEnemy: func(_ *BattleProjectile, _ *enemy, _ float64, _ *Verdict) {
			waveHits++
		},
	})
	for i := 0; i < 20; i++ {
		_ = eng.Tick(0.1, float64(i+1)*0.1, nil, []*enemy{e2, e3}, nil, nil)
	}
	if waveHits != 2 {
		t.Fatalf("expected piercing strip wave to hit both enemies once each, got %d", waveHits)
	}

	// 3. Grid-bounce (wall right turn + hit dedup reset)
	walkable := func(x, y int) bool {
		return x >= 0 && x <= 2 && y >= 0 && y <= 2
	}
	eCorner := &enemy{
		index:    4,
		spec:     SpawnSpec{EnemyID: "enemy_corner", Name: "Corner", HP: 5000},
		hp:       5000,
		position: [2]float64{2, 0},
	}
	turns := 0
	cornerHits := 0
	eng.Spawn(&BattleProjectile{
		Label:   "grid_bounce",
		Faction: ProjectileFactionOperator,
		Mode:    ProjMoveGridBounce,
		Pos:     [2]float64{0, 0},
		DX:      1,
		DY:      0,
		Speed:   2.0,
		OnTurn: func(_ *BattleProjectile, _, _ int) {
			turns++
		},
		OnHitEnemy: func(_ *BattleProjectile, _ *enemy, _ float64, _ *Verdict) {
			cornerHits++
		},
	})
	for i := 0; i < 30; i++ {
		_ = eng.Tick(0.1, float64(i+1)*0.1, nil, []*enemy{eCorner}, walkable, nil)
	}
	if turns == 0 {
		t.Fatalf("expected grid-bounce projectile to turn right at boundary")
	}
	if cornerHits == 0 {
		t.Fatalf("expected grid-bounce projectile to hit enemy at corner")
	}

	// 4. Orbit (enemy orbital slowed and cleared by Logos S3)
	s3Cells := [][2]int{{0, 0}, {1, 0}, {2, 0}, {1, 1}, {1, -1}}
	logosOp := makeTestLogosS3Operator(s3Cells, 0.2)
	orbitEng := newProjectileEngine()
	orb := orbitEng.Spawn(&BattleProjectile{
		Label:             "enemy_orbit",
		Faction:           ProjectileFactionEnemy,
		Mode:              ProjMoveOrbit,
		Pos:               [2]float64{1.9, 0},
		OrbitOrigin:       [2]float64{1, 0},
		OrbitRadius:       0.9,
		OrbitAngle:        0,
		OrbitAngularSpeed: math.Pi, // 180 deg/s
		ColliderRadius:    0.45,
	})
	_ = orbitEng.Tick(0.5, 0.5, []*operator{logosOp}, nil, nil, nil)
	// Inside Logos S3 (moveScale=0.2), angle advance in 0.5s should be 0.2 * pi * 0.5 = 0.1*pi.
	if math.Abs(orb.OrbitAngle-0.1*math.Pi) > 1e-6 {
		t.Fatalf("expected orbital slowdown to 0.1*pi, got %.6f", orb.OrbitAngle)
	}
	cleared := orbitEng.ClearEnemyProjectilesInCells(s3Cells)
	if cleared != 1 || len(orbitEng.Projectiles) != 0 {
		t.Fatalf("expected ClearEnemyProjectilesInCells to clear 1 orbital, cleared=%d rem=%d", cleared, len(orbitEng.Projectiles))
	}
}

func TestLogosS3InterceptsEnemySkillProjectiles(t *testing.T) {
	// Force empty catalog to also verify builtinAbilityProjectileSpecs fallback works
	// identically on clean checkouts without data/projectiles.json.
	restore := setTestProjectileCatalog(&ProjectileCatalog{
		Projectiles: map[string]*ProjectileSpec{},
		Enemies:     map[string]*UnitAttackProfile{},
		Operators:   map[string]*UnitAttackProfile{},
	})
	defer restore()

	s3Cells := [][2]int{{1, 0}, {2, 0}, {3, 0}, {4, 0}}

	// Case A: Slowable & clearable homing skill projectile (Faust CriticalHit / Mpprme FireBall / Mirbst ThrowStone)
	for _, tc := range []struct {
		name        string
		enemyID     string
		hint        string
		fallbackKey string
		useDest     bool
	}{
		{"FaustCrit", "enemy_1508_faust", "CriticalHit", "projectile_faust_s1", false},
		{"Bombd", "enemy_1040_bombd", "Boomb", "projectile_bombd", true},
		{"DthrowBomb", "enemy_1361_dthrow", "OtherAttack", "projectile_enemy_dthrow", true},
		{"MpprmeFireBall", "enemy_1565_mpprme", "FireBall", "projectile_enemy_mpprme_ball", true},
		{"MirbstThrowStone", "enemy_1571_mirbst", "ThrowStone", "projectile_enemy_mirbst_s", false},
		{"FolchrPower", "enemy_1572_folchr", "PowerAttack", "projectile_enemy_folchr_power", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logosOp := makeTestLogosS3Operator(s3Cells, 0.2)
			victim := makeTestTargetOperator("Victim", 4, 0, 1000)
			ops := []*operator{logosOp, victim}
			src := &enemy{
				spec:     SpawnSpec{EnemyID: tc.enemyID, Name: tc.name, HP: 5000, ATK: 500},
				hp:       5000,
				position: [2]float64{1, 0},
			}
			arrived := false
			ctx := &simCtx{}
			logosOp.sim = ctx
			spawned := spawnEnemySkillProjectile(ctx, src, victim, victim.cell, tc.useDest, tc.hint, tc.fallbackKey, tc.name, 1, func(float64, *Verdict) { arrived = true })
			if !spawned {
				t.Fatalf("%s: expected Logos S3 to intercept slowable/clearable skill projectile", tc.name)
			}
			if arrived {
				t.Fatalf("%s: impact should be deferred while projectile is in flight", tc.name)
			}
			// Advance briefly so projectile moves inside S3 range without arriving, then end S3 to clear it.
			tickEnemyShots(t, ctx, ops, nil, 0.1, 1.1, nil)
			if arrived {
				t.Fatalf("%s: slowed projectile should not arrive in 0.1s across 3 cells", tc.name)
			}
			clearLogosS3ProjectilesInRange(logosOp, logosOp.logosState, 1.2, nil)
			if len(ctx.enemyProjectiles.Projectiles) != 0 {
				t.Fatalf("%s: expected cleared projectile count 0, got %d", tc.name, len(ctx.enemyProjectiles.Projectiles))
			}
			if arrived {
				t.Fatalf("%s: cleared projectile must not deliver damage", tc.name)
			}
		})
	}

	// Case B: Non-slowable, non-clearable skill projectiles (Patriot spear, Polluted Nhtank) must NOT be intercepted.
	for _, tc := range []struct {
		name        string
		enemyID     string
		hint        string
		fallbackKey string
	}{
		{"PatriotSpear", "enemy_1506_patrt", "ThrowSpear", "projectile_spear"},
		{"NhtankPolluted", "enemy_1272_nhtank", "AttackPolluted", "projectile_enemy_nhtank_polluted"},
	} {
		t.Run(tc.name+"_NotIntercepted", func(t *testing.T) {
			logosOp := makeTestLogosS3Operator(s3Cells, 0.2)
			victim := makeTestTargetOperator("Victim", 4, 0, 1000)
			ops := []*operator{logosOp, victim}
			src := &enemy{
				spec:     SpawnSpec{EnemyID: tc.enemyID, Name: tc.name, HP: 5000, ATK: 500},
				hp:       5000,
				position: [2]float64{1, 0},
			}
			ctx := &simCtx{}
			logosOp.sim = ctx
			arrived := false
			spawned := spawnEnemySkillProjectile(ctx, src, victim, victim.cell, false, tc.hint, tc.fallbackKey, tc.name, 1, func(float64, *Verdict) { arrived = true })
			if tc.fallbackKey == "projectile_spear" {
				if spawned {
					t.Fatal("stationary spear must not enter flight queue")
				}
				return
			}
			if !spawned {
				t.Fatal("non-clearable moving shell must travel")
			}
			clearLogosS3ProjectilesInRange(logosOp, logosOp.logosState, 1.1, nil)
			tickEnemyShots(t, ctx, ops, nil, 0.75, 1.75, nil)
			if !arrived {
				t.Fatal("shell was cleared or slowed")
			}
		})
	}

	// Case C: Synthetic piercing linear projectile hits multiple operators unless cleared.
	t.Run("PiercingLinear", func(t *testing.T) {
		logosOp := makeTestLogosS3Operator(s3Cells, 0.2)
		opA := makeTestTargetOperator("OpA", 2, 0, 1000)
		opB := makeTestTargetOperator("OpB", 4, 0, 1000)
		ops := []*operator{logosOp, opA, opB}
		ps, ok := lookupProjectileSpec("projectile_enemy_muama_line_h")
		if !ok {
			t.Fatalf("missing builtin spec for projectile_enemy_muama_line_h")
		}
		hits := map[string]int{}
		ctx := &simCtx{}
		logosOp.sim = ctx
		shot := enemyShot(ps, [2]float64{1, 0}, "piercing", 0)
		shot.Mode, shot.Dir, shot.Piercing = ProjMoveLinear, [2]float64{1, 0}, true
		shot.OnHitOp = func(_ *BattleProjectile, op *operator, _ float64, _ *Verdict) { hits[op.spec.Name]++ }
		ctx.enemyProjectiles.Spawn(shot)
		// Speed=10, moveScale=0.2 => effective speed=2 cells/s.
		// At t=0.6s (traveled 1.2 cells -> x=2.2): hits OpA (x=2), not OpB (x=4).
		for i := 0; i < 6; i++ {
			tickEnemyShots(t, ctx, ops, nil, 0.1, float64(i+1)*0.1, nil)
		}
		if hits["OpA"] != 1 || hits["OpB"] != 0 {
			t.Fatalf("expected OpA=1 OpB=0 before clear, got %v", hits)
		}
		// Clear inside S3 before reaching OpB -> OpB stays safe!
		clearLogosS3ProjectilesInRange(logosOp, logosOp.logosState, 0.7, nil)
		for i := 0; i < 20; i++ {
			tickEnemyShots(t, ctx, ops, nil, 0.1, 0.7+float64(i+1)*0.1, nil)
		}
		if hits["OpB"] != 0 {
			t.Fatalf("expected OpB=0 after Logos S3 cleared piercing projectile, got %v", hits)
		}
	})

	// Case D: Orbital Lrmzrd fireball slowed & cleared via Logos S3 epoch helpers.
	t.Run("LrmzrdOrbitSlowAndClear", func(t *testing.T) {
		logosOp := makeTestLogosS3Operator(s3Cells, 0.2)
		ops := []*operator{logosOp}
		ps, ok := lookupProjectileSpec("projectile_enemy_lrmzrd")
		if !ok {
			t.Fatalf("missing builtin spec for projectile_enemy_lrmzrd")
		}
		scale := logosS3SpeedScaleAt(ops, [2]float64{2, 0}, ps)
		if math.Abs(scale-0.2) > 1e-9 {
			t.Fatalf("expected orbital speed scale 0.2 inside S3, got %.4f", scale)
		}
		cleared, ep := logosS3CheckClearedAt(ops, [2]float64{2, 0}, ps, 0)
		if cleared || ep != 0 {
			t.Fatalf("expected not cleared before S3 end, cleared=%v ep=%d", cleared, ep)
		}
		clearLogosS3ProjectilesInRange(logosOp, logosOp.logosState, 2.0, nil)
		cleared, ep = logosS3CheckClearedAt(ops, [2]float64{2, 0}, ps, ep)
		if !cleared || ep != 1 {
			t.Fatalf("expected orbital cleared on S3 end, cleared=%v ep=%d", cleared, ep)
		}
	})
}

func tickEnemyShots(t *testing.T, ctx *simCtx, ops []*operator, enemies []*enemy, dt, now float64, v *Verdict) {
	t.Helper()
	if err := ctx.enemyProjectiles.Tick(dt, now, ops, enemies, nil, v); err != nil {
		t.Fatal(err)
	}
}

func TestEnemyFlightAndLateLogos(t *testing.T) {
	for _, late := range []bool{false, true} {
		name := "without Logos"
		if late {
			name = "activate at 0.2s"
		}
		t.Run(name, func(t *testing.T) {
			target := makeTestTargetOperator("target", 5, 0, 1000)
			ops := []*operator{target}
			shooter := &enemy{hp: 1000, attackTimer: 1, rebornAt: -1, rebornChargeAt: -1, spec: SpawnSpec{EnemyID: "enemy_1003_ncbow", Name: "crossbow", ApplyWay: "RANGED", AttackRange: 6, ATK: 100, DamageType: "PHYSICAL", Interval: 1}}
			enemies := []*enemy{shooter}
			now := 0.0
			ctx := &simCtx{ops: &ops, enemies: &enemies, time: &now, verdict: &Verdict{}}
			shooter.sim = ctx
			logos := makeTestLogosS3Operator([][2]int{{2, 0}, {3, 0}, {4, 0}}, .05)
			logos.sim = ctx
			logos.skillActive = false
			if late {
				ops = append([]*operator{logos}, ops...)
			}
			enemiesAttackMode(ops, enemies, gameLogicDT, 0, &Spec{FPS: 30, RangedEnemies: true}, ctx.verdict, false)
			if target.hp != 1000 || len(ctx.enemyProjectiles.Projectiles) != 1 {
				t.Fatal("no flight on launch")
			}
			p := ctx.enemyProjectiles.Projectiles[0]
			if p.TargetOp != target {
				t.Fatal("wrong target")
			}
			step := func(frame int) {
				now = float64(frame) * gameLogicDT
				logosTick(ops, enemies, gameLogicDT, now, ctx.verdict)
				tickEnemyShots(t, ctx, ops, enemies, gameLogicDT, now, ctx.verdict)
			}
			for i := 1; i <= 6; i++ {
				step(i)
			}
			x := p.Pos[0]
			if math.Abs(x-.2*p.Speed) > 1e-9 || target.hp != 1000 {
				t.Fatalf("at t=.2 pos=%v hp=%v", p.Pos, target.hp)
			}
			if late {
				logos.skillActive = true
			}
			arrival := int(math.Ceil(5 * gameLogicFPS / p.Speed))
			for i := 7; i < arrival; i++ {
				step(i)
			}
			if target.hp != 1000 {
				t.Fatal("early impact")
			}
			step(arrival)
			if late {
				want := x + float64(arrival-6)*gameLogicDT*p.Speed*.05
				if math.Abs(p.Pos[0]-want) > 1e-9 || target.hp != 1000 {
					t.Fatalf("not slowed pos=%v want=%v", p.Pos, want)
				}
				logos.skillActive = false
				step(arrival + 1)
				if !mrHasEvent(ctx.verdict, "logos_s3_projectile_clear") || target.hp != 1000 {
					t.Fatal("live shot not cleared")
				}
			} else if target.hp != 900 {
				t.Fatalf("impact hp=%v", target.hp)
			}
			if len(ctx.enemyProjectiles.Projectiles) != 0 {
				t.Fatal("stale shot")
			}
		})
	}
}
