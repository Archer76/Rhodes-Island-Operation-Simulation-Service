package main

import "testing"

func chapterTestField(id string) (*simCtx, *enemy, *operator, *operator, *operator) {
	earlier := makeTestTargetOperator("early", -1, 0, 1000)
	later := makeTestTargetOperator("late", 1, 0, 1000)
	hidden := makeTestTargetOperator("hidden", 0, 1, 2000)
	earlier.deploySeq, later.deploySeq, hidden.deploySeq = 1, 2, 3
	hidden.trenchTauntDelta = 2
	hidden.blockCamo = NewMechBlockCamoState(&MechBlockCamoConfig{CamouflageRules: []CamouflageRule{{Source: CamoSourcePermanent}}})
	ops := []*operator{earlier, later, hidden}
	ctx := &simCtx{ops: &ops, time: new(float64), verdict: &Verdict{}, spec: &Spec{SpeedScale: 1}}
	e := &enemy{hp: 1000, sim: ctx, haste: 1, spec: SpawnSpec{EnemyID: id, HP: 1000, ATK: 100, MoveSpeed: 1}}
	ctx.enemies = &[]*enemy{e}
	return ctx, e, earlier, later, hidden
}

func TestChapterLaserAcquisitionAndBeam(t *testing.T) {
	ctx, e, early, late, hidden := chapterTestField(act1MainMobLrwzrd)
	hidden.cell = [2]float64{1, 0}
	late.cell = [2]float64{3, 0}
	st := getOrInitAct1MainMobState(ensureAct1MainMobsCtx(ctx), e)
	st.Charges = 1
	(act1MainMobsBattleHook{}).TickEnemies(ctx, 1, 1)
	if !st.LaserActive || st.LaserDirX != 1 || early.hp != 1000 || late.hp >= 1000 || hidden.hp >= 2000 {
		t.Fatal("wrong beam direction or collision")
	}
	ctx, e, _, _, hidden = chapterTestField(act1MainMobLrwzrd)
	*ctx.ops = []*operator{hidden}
	st = getOrInitAct1MainMobState(ensureAct1MainMobsCtx(ctx), e)
	st.Charges = 1
	(act1MainMobsBattleHook{}).TickEnemies(ctx, 1, 1)
	if st.LaserActive || st.Charges != 1 {
		t.Fatal("locked a camouflaged operator")
	}
}

func TestChapterInformationFlood(t *testing.T) {
	for _, horizontal := range []bool{true, false} {
		ctx, e, early, late, hidden := chapterTestField("enemy_1590_muama")
		late.cell = [2]float64{4, 1}
		hidden.cell = [2]float64{2, 1}
		if !horizontal {
			for _, op := range *ctx.ops {
				op.cell[0], op.cell[1] = op.cell[1], op.cell[0]
			}
		}
		cs := &act4MainCtxState{}
		if !act4MainFireLineAttack(ctx, cs, e, horizontal, 1, 8, 120, 8) || len(ctx.enemyProjectiles.Projectiles) != 3 || hidden.hp != 2000 {
			t.Fatal("expected three traveling shots")
		}
		tickEnemyShots(t, ctx, *ctx.ops, nil, .5, .5, ctx.verdict)
		if hidden.hp != 1900 || late.hp != 1000 || early.hp != 1000 || len(cs.OpDots) != 1 {
			t.Fatalf("wrong direction or piercing hit: %v %v %v", early.hp, late.hp, hidden.hp)
		}
		*ctx.ops = []*operator{hidden}
		if act4MainFireLineAttack(ctx, cs, e, horizontal, 1, 8, 120, 8) {
			t.Fatal("hidden unit triggered a volley")
		}
	}
}

func TestChapterMuwizLock(t *testing.T) {
	ctx, e, early, late, hidden := chapterTestField(act4MainMobMuwiz)
	e.blockedBy = hidden
	early.cell = [2]float64{.5, 0}
	st := getOrInitAct4MainMobState(ensureAct4MainMobsCtx(ctx), e)
	st.LockCD = 0
	(act4MainMobsBattleHook{}).TickEnemies(ctx, gameLogicDT, 1)
	if st.LockTarget != late {
		t.Fatal("lock should ignore blocking, camouflage should exclude the blocker")
	}
}

func TestChapterDrivenMovementIgnoresTaunt(t *testing.T) {
	ctx, e, early, late, _ := chapterTestField(act55EnemyDsjxb)
	*ctx.ops = []*operator{early, late}
	late.cell = [2]float64{2, 0}
	late.trenchTauntDelta = 3
	e.act55 = &act55EnemyState{kind: act55EnemyDsjxb, drivenTimer: 1}
	if !e.act55CustomMove(.1) || e.position[0] >= 0 {
		t.Fatal("driven movement did not pursue nearest collision")
	}
}

func TestChapterVictoriaPriority(t *testing.T) {
	ctx, e, early, late, hidden := chapterTestField("enemy_1523_mandra")
	early.spec.ATK, late.spec.ATK, hidden.spec.ATK = 100, 100, 1000
	for _, atk := range []bool{false, true} {
		if victoriaPickTargetOp(ctx, e, 1.5, atk, 1) != late {
			t.Fatal("priority tie should prefer later deployment")
		}
	}
	if victoriaCh10PickNextChainTarget(e, &operator{}, *ctx.ops, nil, 1.6, 1) != late {
		t.Fatal("chain tie")
	}
	early.trenchTauntDelta = 1
	if victoriaPickTargetOp(ctx, e, 1.5, true, 1) != early {
		t.Fatal("taunt tie")
	}
	late.spec.ATK = 200
	if victoriaPickTargetOp(ctx, e, 1.5, true, 1) != late {
		t.Fatal("highest attack must win")
	}
	early.cell = [2]float64{-4, 0}
	if wdslmMarkTarget(ctx, e, 1) != early {
		t.Fatal("isolated operator must win")
	}
}

func TestChapterCannonAndSteamKnight(t *testing.T) {
	ctx, e, early, late, hidden := chapterTestField(steamKnightID)
	if victoriaCh11PickHighestMaxHPOp(ctx, e, 3, 1) != late || victoriaCh11PickHighestHPRatioIn3x3(ctx, e, e.position, 1) != late {
		t.Fatal("HP tie should prefer latest selectable unit")
	}
	early.trenchTauntDelta = 1
	early.hp = 500
	if victoriaCh11PickHighestMaxHPOp(ctx, e, 3, 1) != early || victoriaCh11PickHighestHPRatioIn3x3(ctx, e, e.position, 1) != late {
		t.Fatal("max HP and current fraction must be independent")
	}
	logos := makeTestLogosS3Operator([][2]int{{-1, 0}, {0, 0}, {1, 0}}, .05)
	logos.cell = [2]float64{0, 0}
	logos.spec.MaxHP, logos.hp = 900, 450
	logos.sim = ctx
	*ctx.ops = append(*ctx.ops, logos)
	k := &steamKnightRuntime{cfg: steamKnightConfig{heroBombConfig: heroBombConfig{BombScale: [2]float64{.5, .4}}}, aimEnd: 1, landAt: 6.5}
	st := &victoriaEnemyState{Phase: 1, HeroBombing: true}
	k.tickBomb(ctx, e, st, 1)
	if len(k.strikes) != 1 || k.strikes[0].center != early.cell {
		t.Fatal("wrong bombardment anchor")
	}
	clearLogosS3ProjectilesInRange(logos, logos.logosState, 1.2, ctx.verdict)
	k.tickBomb(ctx, e, st, 1.5)
	if early.hp != 450 || hidden.hp != 2000 || len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatal("stationary strike cleared or misdirected")
	}
}

func TestChapterTalulaDragonFire(t *testing.T) {
	ctx, e, early, late, hidden := chapterTestField(mrBossTalula)
	cs := &mainReunionCtxState{}
	st := &mainReunionEnemyState{DanceFireTimer: 99}
	cs.tickTalula(ctx, e, st, *ctx.ops, gameLogicDT, 1)
	if !cs.hasDragonFire(late) || cs.hasDragonFire(early) || cs.hasDragonFire(hidden) {
		t.Fatal("wrong first lock")
	}
	st.DragonFireTimer = 0
	cs.tickTalula(ctx, e, st, *ctx.ops, gameLogicDT, 2)
	if !cs.hasDragonFire(early) || cs.hasDragonFire(hidden) {
		t.Fatal("did not skip burning unit")
	}
}
