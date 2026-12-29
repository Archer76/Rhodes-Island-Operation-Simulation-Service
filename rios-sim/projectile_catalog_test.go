package main

import (
	"os"
	"testing"
)

func TestProjectileSpecEffectiveSlowAndClearMatrix(t *testing.T) {
	cases := []struct {
		name      string
		spec      ProjectileSpec
		wantSlow  bool
		wantClear bool
	}{
		{
			name: "adjustable_automatic_with_effect",
			spec: ProjectileSpec{
				MovementClass:      MovementAdvanced,
				MovementAdjustable: true,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusAutomatic,
				EliminatableStatus: ProjectileStatusAutomatic,
			},
			wantSlow:  true,
			wantClear: true,
		},
		{
			name: "adjustable_automatic_without_effect",
			spec: ProjectileSpec{
				MovementClass:      MovementAdvanced,
				MovementAdjustable: true,
				HasMainEffect:      false,
				AdjustableStatus:   ProjectileStatusAutomatic,
				EliminatableStatus: ProjectileStatusAutomatic,
			},
			wantSlow:  false,
			wantClear: false,
		},
		{
			name: "non_adjustable_attach_cannot_slow_even_if_yes",
			spec: ProjectileSpec{
				MovementClass:      MovementAttachToTarget,
				MovementAdjustable: false,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusYes,
				EliminatableStatus: ProjectileStatusAutomatic,
			},
			wantSlow:  false,
			wantClear: false,
		},
		{
			name: "decoupled_clearable_yes_but_slowable_no",
			spec: ProjectileSpec{
				MovementClass:      MovementHarpoon,
				MovementAdjustable: false,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusNo,
				EliminatableStatus: ProjectileStatusYes,
			},
			wantSlow:  false,
			wantClear: true,
		},
		{
			name: "decoupled_slowable_yes_but_clearable_no",
			spec: ProjectileSpec{
				MovementClass:      MovementFarthestPoint,
				MovementAdjustable: true,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusYes,
				EliminatableStatus: ProjectileStatusNo,
			},
			wantSlow:  true,
			wantClear: false,
		},
		{
			name: "explicit_no_overrides_main_effect",
			spec: ProjectileSpec{
				MovementClass:      MovementAdvanced,
				MovementAdjustable: true,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusNo,
				EliminatableStatus: ProjectileStatusNo,
			},
			wantSlow:  false,
			wantClear: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.spec.EffectiveSlowable(); got != tc.wantSlow {
				t.Fatalf("EffectiveSlowable()=%v, want %v", got, tc.wantSlow)
			}
			if got := tc.spec.EffectiveClearable(); got != tc.wantClear {
				t.Fatalf("EffectiveClearable()=%v, want %v", got, tc.wantClear)
			}
		})
	}
}

func TestLogosS3RespectsInstantAndNonAdjustableEnemies(t *testing.T) {
	cat := &ProjectileCatalog{
		Projectiles: map[string]*ProjectileSpec{
			"proj_slow_clear": {
				Key:                "proj_slow_clear",
				MovementClass:      MovementAdvanced,
				MovementAdjustable: true,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusAutomatic,
				EliminatableStatus: ProjectileStatusAutomatic,
				Speed:              4.0,
				LifeTime:           10.0,
			},
			"proj_no_slow_no_clear": {
				Key:                "proj_no_slow_no_clear",
				MovementClass:      MovementAttachToTarget,
				MovementAdjustable: false,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusAutomatic,
				EliminatableStatus: ProjectileStatusAutomatic,
				Speed:              0,
				LifeTime:           2.0,
			},
			"proj_slow_only": {
				Key:                "proj_slow_only",
				MovementClass:      MovementAdvanced,
				MovementAdjustable: true,
				HasMainEffect:      true,
				AdjustableStatus:   ProjectileStatusYes,
				EliminatableStatus: ProjectileStatusNo,
				Speed:              4.0,
				LifeTime:           10.0,
			},
		},
		Enemies: map[string]*UnitAttackProfile{
			"enemy_instant_caster": {
				AttackKind: UnitAttackInstant,
			},
			"enemy_real_proj": {
				AttackKind:          UnitAttackProjectile,
				NormalProjectileKey: "proj_slow_clear",
			},
			"enemy_attach_proj": {
				AttackKind:          UnitAttackProjectile,
				NormalProjectileKey: "proj_no_slow_no_clear",
			},
			"enemy_slow_only": {
				AttackKind:          UnitAttackProjectile,
				NormalProjectileKey: "proj_slow_only",
			},
		},
		Operators: map[string]*UnitAttackProfile{},
	}
	restore := setTestProjectileCatalog(cat)
	defer restore()

	logos := logosProdTestOp(t, 3, "", 0, [2]int{1, 2}, [][2]int{{1, 2}, {2, 2}, {3, 2}}, "Right")
	logos.spec.LogosSource.SkillRangeAbsCells = [][2]int{{1, 2}, {2, 2}, {3, 2}}
	logos.skillActive = true
	logos.logosState.S3WasActive = true

	makeTarget := func() *operator {
		return &operator{
			hp: 2000, cell: [2]float64{1, 2},
			spec: OperatorSpec{Name: "目标干员", CharID: "char_dummy", MaxHP: 2000},
		}
	}
	ctx := &simCtx{}
	logos.sim = ctx
	makeEnemy := func(id string) *enemy {
		return &enemy{
			sim: ctx, hp: 5000, position: [2]float64{3, 2},
			rebornAt: -1, rebornChargeAt: -1,
			spec: SpawnSpec{
				Name: id, EnemyID: id, HP: 5000, ATK: 200,
				DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 4.0, Interval: 1.0,
			},
			attackTimer: 1.0,
		}
	}

	specRanged := &Spec{FPS: 30, RangedEnemies: true}

	// 1. Instant RANGED enemy (e.g. 高阶术师 / 妖怪MKII): must hit immediately, 0 projectiles spawned.
	tgt1 := makeTarget()
	e1 := makeEnemy("enemy_instant_caster")
	enemiesAttackMode([]*operator{logos, tgt1}, []*enemy{e1}, gameLogicDT, 1.0, specRanged, &Verdict{}, false)
	if tgt1.hp != 1800 || len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatalf("instant ranged enemy should bypass Logos S3: hp=%g projs=%d", tgt1.hp, len(ctx.enemyProjectiles.Projectiles))
	}

	// 2. Non-adjustable AttachToTarget projectile: must hit immediately, 0 projectiles spawned.
	tgt2 := makeTarget()
	e2 := makeEnemy("enemy_attach_proj")
	enemiesAttackMode([]*operator{logos, tgt2}, []*enemy{e2}, gameLogicDT, 1.0, specRanged, &Verdict{}, false)
	if tgt2.hp != 1800 || len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatalf("non-adjustable projectile should bypass Logos S3: hp=%g projs=%d", tgt2.hp, len(ctx.enemyProjectiles.Projectiles))
	}

	// 3. Real projectile (Speed=4.0): spawned with Speed=4.0 -> 0.2 cells/s inside S3!
	// After 5.0s it travels 1.0 tile (< 2.0 tiles), so target is still untouched.
	tgt3 := makeTarget()
	e3 := makeEnemy("enemy_real_proj")
	enemiesAttackMode([]*operator{logos, tgt3}, []*enemy{e3}, gameLogicDT, 1.0, specRanged, &Verdict{}, false)
	if len(ctx.enemyProjectiles.Projectiles) != 1 || ctx.enemyProjectiles.Projectiles[0].Speed != 4.0 {
		t.Fatalf("expected 1 tracked projectile at speed 4.0, got count=%d", len(ctx.enemyProjectiles.Projectiles))
	}
	for f := 0; f < 150; f++ {
		tickEnemyShots(t, ctx, []*operator{logos, tgt3}, []*enemy{e3}, gameLogicDT, 1.0+float64(f)*gameLogicDT, &Verdict{})
	}
	if tgt3.hp != 2000 {
		t.Fatalf("slowed speed=4.0 projectile should not hit after 5s across 2 tiles, got hp=%g", tgt3.hp)
	}
	clearLogosS3ProjectilesInRange(logos, logos.logosState, 6.0, &Verdict{})
	if len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatalf("expected clearable projectile removed, remaining=%d", len(ctx.enemyProjectiles.Projectiles))
	}

	// 4. Slowable-only (NotClearable=true): slowed during S3, survives S3 end and hits target!
	tgt4 := makeTarget()
	e4 := makeEnemy("enemy_slow_only")
	ctx.ops = &[]*operator{logos, tgt4}
	ctx.enemies = &[]*enemy{e4}
	enemiesAttackMode([]*operator{logos, tgt4}, []*enemy{e4}, gameLogicDT, 1.0, specRanged, &Verdict{}, false)
	if len(ctx.enemyProjectiles.Projectiles) != 1 || !ctx.enemyProjectiles.Projectiles[0].NotClearable {
		t.Fatalf("expected 1 NotClearable projectile, got %+v", ctx.enemyProjectiles.Projectiles)
	}
	clearLogosS3ProjectilesInRange(logos, logos.logosState, 2.0, &Verdict{})
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("NotClearable projectile must survive S3 clear, remaining=%d", len(ctx.enemyProjectiles.Projectiles))
	}
	logos.skillActive = false
	for f := 0; f < 30; f++ {
		tickEnemyShots(t, ctx, []*operator{logos, tgt4}, []*enemy{e4}, gameLogicDT, 2.0+float64(f)*gameLogicDT, &Verdict{})
	}
	if tgt4.hp != 1800 {
		t.Fatalf("surviving NotClearable projectile should land 200 dmg after S3 ends, got hp=%g", tgt4.hp)
	}
}

func TestLocalClientProjectileCatalogSmoke(t *testing.T) {
	chdirRepoRootForData(t)
	path := resolveProjectileCatalogPath()
	if path == "" {
		t.Skip("local data/projectiles.json not generated")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("catalog unavailable: %v", err)
	}
	cat, err := loadProjectileCatalogFromFile(path)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	if len(cat.Projectiles) < 2000 || len(cat.Enemies) < 1000 || len(cat.Operators) < 300 {
		t.Fatalf("unexpected catalog size: projs=%d enemies=%d ops=%d",
			len(cat.Projectiles), len(cat.Enemies), len(cat.Operators))
	}
	// Verify Black Snake fireball exact client parameters.
	bs, ok := cat.Projectiles["projectile_enemy_bsnake"]
	if !ok || bs.MovementClass != MovementFarthestPoint || bs.Speed != 2.5 || bs.ColliderRadius != 0.25 || !bs.EffectiveSlowable() || !bs.EffectiveClearable() {
		t.Fatalf("unexpected projectile_enemy_bsnake: ok=%v spec=%+v", ok, bs)
	}
	// Verify instant ranged enemies are classified as INSTANT (not PROJECTILE).
	for _, eid := range []string{"enemy_1018_aoemag", "enemy_1005_yokai_2"} {
		prof, ok := cat.Enemies[eid]
		if !ok || prof.AttackKind != UnitAttackInstant {
			t.Fatalf("expected %s AttackKind=INSTANT, got ok=%v prof=%+v", eid, ok, prof)
		}
	}
	// Verify operator classifications (Exusiai instant normal attack, Logos & Wis'adel projectile normal attack).
	if prof := cat.Operators["char_103_angel"]; prof == nil || prof.AttackKind != UnitAttackInstant {
		t.Fatalf("expected char_103_angel AttackKind=INSTANT, got %+v", prof)
	}
	if prof := cat.Operators["char_4133_logos"]; prof == nil || prof.AttackKind != UnitAttackProjectile || prof.NormalProjectileKey != "projectile_chr_logos" {
		t.Fatalf("expected char_4133_logos AttackKind=PROJECTILE/projectile_chr_logos, got %+v", prof)
	}
	if prof := cat.Operators["char_1035_wisdel"]; prof == nil || prof.AttackKind != UnitAttackProjectile || prof.NormalProjectileKey != "projectile_chr_wisdel_default" {
		t.Fatalf("expected char_1035_wisdel AttackKind=PROJECTILE/projectile_chr_wisdel_default, got %+v", prof)
	}
}
