package main

import (
	"math"
	"testing"
)

func newAct3MobsTestSim(ops []*operator, enemies []*enemy) *simCtx {
	now := 0.0
	ctx := &simCtx{
		time:    &now,
		ops:     &ops,
		enemies: &enemies,
	}
	for _, op := range ops {
		if op != nil {
			op.sim = ctx
		}
	}
	for _, e := range enemies {
		if e != nil {
			e.sim = ctx
		}
	}
	hook := act3MainMobsBattleHook{}
	for _, e := range enemies {
		if e != nil {
			hook.OnEnemyInit(e)
		}
	}
	return ctx
}

func makeAct3TestOp(name string, hp, atk, def, res float64, cell [2]float64, prof string) *operator {
	return &operator{
		spec: OperatorSpec{
			Name:       name,
			CharID:     name,
			MaxHP:      hp,
			ATK:        atk,
			DEF:        def,
			RES:        res,
			Profession: prof,
			BlockCnt:   3,
		},
		hp:        hp,
		cell:      cell,
		pos:       cell,
		deathTime: -1,
	}
}

func makeAct3TestEnemy(eid string, hp, atk, def, res, interval, rng float64, pos [2]float64) *enemy {
	return &enemy{
		spec: SpawnSpec{
			Name:        eid,
			EnemyID:     eid,
			HP:          hp,
			ATK:         atk,
			DEF:         def,
			RES:         res,
			Interval:    interval,
			AttackRange: rng,
			MoveSpeed:   0.8,
			DamageType:  "PHYSICAL",
		},
		hp:        hp,
		position:  pos,
		deathTime: -1,
	}
}

func TestAct3MainssMobs_Uaghst_UnblockableAndBlockMcreep(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobUaghst, act3MainMobUaghst2} {
		op := makeAct3TestOp("guard", 3000, 500, 300, 0, [2]float64{2, 2}, "WARRIOR")
		gh := makeAct3TestEnemy(eid, 5000, 600, 100, 0, 2.0, 1.0, [2]float64{2, 2})
		mc1 := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 150, 0, 3.0, 1.0, [2]float64{2.5, 2})
		mc2 := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 150, 0, 3.0, 1.0, [2]float64{2.6, 2})
		ctx := newAct3MobsTestSim([]*operator{op}, []*enemy{gh, mc1, mc2})

		if !gh.spec.Unblockable {
			t.Fatalf("%s should be unblockable", eid)
		}
		if hook.EnemyCanTargetOperator(gh, op) {
			t.Fatalf("%s should not target operators", eid)
		}

		// Tick once: only 1 mcreep should engage (cap=1), ghost stops moving and exchanges blows with mcreep
		hook.TickEnemies(ctx, 0.1, 0.1)
		cs := ensureAct3MainMobsCtx(ctx)
		st := cs.Enemies[gh]
		if len(st.EngagedMcreep) != 1 {
			t.Fatalf("%s expected 1 engaged mcreep, got %d", eid, len(st.EngagedMcreep))
		}
		if hook.EnemyMoveSpeedMul(gh) != 0 {
			t.Fatalf("%s should stop moving while engaged with mcreep", eid)
		}
		if mc1.hp >= 3000 {
			t.Fatalf("%s should have attacked engaged mcreep", eid)
		}
		if gh.hp >= 5000 {
			t.Fatalf("engaged mcreep should have damaged %s", eid)
		}
	}
}

func TestAct3MainssMobs_Uasnip_InterfereAndCommanderOrder(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobUasnip, act3MainMobUasnip2} {
		// Operator at distance 1.0 (inside 1.5 normal radius, outside 0.5 commander radius)
		op := makeAct3TestOp("vanguard", 5000, 400, 0, 0, [2]float64{3.0, 2.0}, "PIONEER")
		snip := makeAct3TestEnemy(eid, 6000, 400, 200, 0, 5.0, 2.5, [2]float64{2.0, 2.0})
		cmd := makeAct3TestEnemy(act3MainMobUacomd, 6000, 500, 200, 0, 2.0, 1.0, [2]float64{8.0, 2.0})

		// 1. Without commander: distance 1.0 <= 1.5 -> interfered, cannot target op unblocked
		ctxNoCmd := newAct3MobsTestSim([]*operator{op}, []*enemy{snip})
		hook.TickEnemies(ctxNoCmd, 0.1, 0.1)
		if hook.EnemyCanTargetOperator(snip, op) {
			t.Fatalf("%s should be interfered at d=1.0 without commander", eid)
		}

		// 2. With commander: radius shrinks to 0.5 -> d=1.0 NOT interfered -> 250% ATK ranged attack
		ctxCmd := newAct3MobsTestSim([]*operator{op}, []*enemy{snip, cmd})
		hook.TickEnemies(ctxCmd, 0.1, 0.1)
		if !hook.EnemyCanTargetOperator(snip, op) {
			t.Fatalf("%s should NOT be interfered at d=1.0 with commander order", eid)
		}
		hpBefore := op.hp
		hook.OnEnemyAttack(snip, op, []*operator{op}, []*enemy{snip, cmd}, nil, 0.2)
		dealtRanged := hpBefore - op.hp
		if math.Abs(dealtRanged-1000.0) > 1e-6 {
			t.Fatalf("%s unblocked ranged attack expected 250%% ATK (1000), got %.2f", eid, dealtRanged)
		}

		// 3. Blocked melee attack: 100% ATK (400)
		snip.blockedBy = op
		hpBefore = op.hp
		hook.OnEnemyAttack(snip, op, []*operator{op}, []*enemy{snip, cmd}, nil, 0.3)
		dealtMelee := hpBefore - op.hp
		if math.Abs(dealtMelee-400.0) > 1e-6 {
			t.Fatalf("%s blocked melee attack expected 100%% ATK (400), got %.2f", eid, dealtMelee)
		}
	}
}

func TestAct3MainssMobs_Uacann_SplashBurnZoneAndCommanderPriority(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	cases := []struct {
		eid     string
		burnDPS float64
	}{
		{act3MainMobUacann, 100.0},
		{act3MainMobUacann2, 150.0},
	}
	for _, tc := range cases {
		opMain := makeAct3TestOp("op1", 5000, 400, 0, 0, [2]float64{5.0, 2.0}, "WARRIOR")
		opSplash := makeAct3TestOp("op2", 5000, 400, 0, 0, [2]float64{5.8, 2.0}, "WARRIOR")   // d=0.8 <= 1.0
		opBurnOnly := makeAct3TestOp("op3", 5000, 400, 0, 0, [2]float64{6.3, 2.0}, "WARRIOR") // d=1.3 (>1.0, <=1.5)
		cann := makeAct3TestEnemy(tc.eid, 8000, 500, 200, 0, 5.0, 10.0, [2]float64{1.0, 2.0})
		ops := []*operator{opMain, opSplash, opBurnOnly}
		enemies := []*enemy{cann}
		ctx := newAct3MobsTestSim(ops, enemies)

		hook.OnEnemyAttack(cann, opMain, ops, enemies, nil, 0.0)
		if math.Abs((5000-opMain.hp)-500) > 1e-6 || math.Abs((5000-opSplash.hp)-500) > 1e-6 {
			t.Fatalf("%s expected 500 splash dmg on op1/op2, got %.1f / %.1f", tc.eid, 5000-opMain.hp, 5000-opSplash.hp)
		}
		if opBurnOnly.hp != 5000 {
			t.Fatalf("%s op3 at d=1.3 should not take initial r=1.0 splash", tc.eid)
		}

		// Tick 3.0s -> BurnZone deals 3 ticks of tc.burnDPS to all 3 ops, then expires
		for i := 1; i <= 30; i++ {
			hook.TickEnemies(ctx, 0.1, float64(i)*0.1)
		}
		gotBurn := 5000 - opBurnOnly.hp
		wantBurn := tc.burnDPS * 3.0
		if math.Abs(gotBurn-wantBurn) > 1e-6 {
			t.Fatalf("%s burn zone expected %.1f total arts dmg over 3s, got %.1f", tc.eid, wantBurn, gotBurn)
		}
		cs := ensureAct3MainMobsCtx(ctx)
		if len(cs.BurnZones) != 0 {
			t.Fatalf("%s burn zone should expire after 3s, still %d left", tc.eid, len(cs.BurnZones))
		}

		// With Commander Order: prioritizes attacking mcreep
		mc := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 0, 0, 3.0, 1.0, [2]float64{8.0, 2.0})
		cmd := makeAct3TestEnemy(act3MainMobUacomd2, 6000, 500, 200, 0, 2.0, 1.0, [2]float64{0.0, 2.0})
		enemies2 := []*enemy{cann, mc, cmd}
		ctx2 := newAct3MobsTestSim([]*operator{opMain}, enemies2)
		_ = ctx2
		hpOpBefore := opMain.hp
		hook.OnEnemyAttack(cann, opMain, []*operator{opMain}, enemies2, nil, 4.0)
		if mc.hp >= 3000 {
			t.Fatalf("%s under commander order should prioritize attacking mcreep", tc.eid)
		}
		if opMain.hp != hpOpBefore {
			t.Fatalf("%s under commander order redirected to distant mcreep should not splash opMain", tc.eid)
		}
	}
}

func TestAct3MainssMobs_Uareap_BlockCostAndSkyProjectile(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobUareap, act3MainMobUareap2} {
		op := makeAct3TestOp("defender", 10000, 400, 0, 0, [2]float64{3.0, 2.0}, "TANK")
		reap := makeAct3TestEnemy(eid, 12000, 1000, 500, 0, 3.5, 1.7, [2]float64{2.0, 2.0})
		ctx := newAct3MobsTestSim([]*operator{op}, []*enemy{reap})

		if got := hook.EnemyBlockCost(reap); got != 3 {
			t.Fatalf("%s expected block cost 3, got %d", eid, got)
		}
		// Advance 5.0s -> SkyProjectile fires 3 missiles * 70% * 1000 = 2100
		for i := 1; i <= 50; i++ {
			hook.TickEnemies(ctx, 0.1, float64(i)*0.1)
		}
		dealtNoCmd := 10000 - op.hp
		if math.Abs(dealtNoCmd-2100.0) > 1e-6 {
			t.Fatalf("%s SkyProjectile without commander expected 2100 dmg (3 missiles), got %.2f", eid, dealtNoCmd)
		}

		// With commander: next cooldown (10s) fires 6 missiles * 700 = 4200
		cmd := makeAct3TestEnemy(act3MainMobUacomd, 6000, 500, 200, 0, 2.0, 1.0, [2]float64{9.0, 2.0})
		cmd.sim = ctx
		*ctx.enemies = append(*ctx.enemies, cmd)
		op.hp = 10000
		for i := 1; i <= 100; i++ {
			hook.TickEnemies(ctx, 0.1, 5.0+float64(i)*0.1)
		}
		dealtCmd := 10000 - op.hp
		if math.Abs(dealtCmd-4200.0) > 1e-6 {
			t.Fatalf("%s SkyProjectile with commander expected 4200 dmg (6 missiles), got %.2f", eid, dealtCmd)
		}
	}
}

func TestAct3MainssMobs_Uashld_TauntAndCommanderDR(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobUashld, act3MainMobUashld2} {
		op := makeAct3TestOp("caster", 2000, 500, 100, 10, [2]float64{4.0, 2.0}, "CASTER")
		shld := makeAct3TestEnemy(eid, 10000, 600, 500, 0, 3.8, 1.0, [2]float64{2.0, 2.0})
		cmd := makeAct3TestEnemy(act3MainMobUacomd, 6000, 500, 200, 0, 2.0, 1.0, [2]float64{8.0, 2.0})

		ctxNoCmd := newAct3MobsTestSim([]*operator{op}, []*enemy{shld})
		_ = ctxNoCmd
		if shld.tauntDelta < 1.0 {
			t.Fatalf("%s expected tauntDelta >= 1.0, got %.2f", eid, shld.tauntDelta)
		}
		if hook.EnemyCanTargetOperator(shld, op) {
			t.Fatalf("%s unblocked should not target operators", eid)
		}
		if got := hook.FilterEnemyDamageTyped(shld, 1000, "PHYSICAL", op); math.Abs(got-1000) > 1e-6 {
			t.Fatalf("%s without commander expected 1000 dmg, got %.2f", eid, got)
		}

		// Add commander: -40% physical & arts DR, TRUE unaffected
		cmd.sim = ctxNoCmd
		*ctxNoCmd.enemies = append(*ctxNoCmd.enemies, cmd)
		if got := hook.FilterEnemyDamageTyped(shld, 1000, "PHYSICAL", op); math.Abs(got-600) > 1e-6 {
			t.Fatalf("%s with commander expected 600 phys dmg (-40%%), got %.2f", eid, got)
		}
		if got := hook.FilterEnemyDamageTyped(shld, 1000, "MAGIC", op); math.Abs(got-600) > 1e-6 {
			t.Fatalf("%s with commander expected 600 arts dmg (-40%%), got %.2f", eid, got)
		}
		if got := hook.FilterEnemyDamageTyped(shld, 1000, "TRUE", op); math.Abs(got-1000) > 1e-6 {
			t.Fatalf("%s with commander expected 1000 true dmg (unreduced), got %.2f", eid, got)
		}
	}
}

func TestAct3MainssMobs_Uacomd_GlobalOrderAndBlockMcreep(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobUacomd, act3MainMobUacomd2} {
		cmd := makeAct3TestEnemy(eid, 6000, 500, 200, 0, 2.0, 1.0, [2]float64{2.0, 2.0})
		mc1 := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 150, 0, 3.0, 1.0, [2]float64{2.4, 2.0})
		mc2 := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 150, 0, 3.0, 1.0, [2]float64{2.5, 2.0})
		ctx := newAct3MobsTestSim(nil, []*enemy{cmd, mc1, mc2})

		if !act3MainHasCommanderOrder(ctx) {
			t.Fatalf("%s alive should enable commander order", eid)
		}
		hook.TickEnemies(ctx, 0.1, 0.1)
		if len(ensureAct3MainMobsCtx(ctx).Enemies[cmd].EngagedMcreep) != 1 {
			t.Fatalf("%s expected BlockMcreep cap 1", eid)
		}
		cmd.hp = 0
		if act3MainHasCommanderOrder(ctx) {
			t.Fatalf("%s dead should disable commander order", eid)
		}
	}
}

func TestAct3MainssMobs_Rkbomb_ShieldReflectAndMcreepBreak(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobRkbomb, act3MainMobRkbomb2} {
		op := makeAct3TestOp("sniper", 2000, 500, 100, 0, [2]float64{5.0, 2.0}, "SNIPER")
		opDoze := makeAct3TestOp("dozing", 2000, 500, 100, 0, [2]float64{6.0, 2.0}, "SNIPER")
		opDoze.dozeTimer = 5.0 // takeWithMeta returns 0 -> reflect fails!
		bug := makeAct3TestEnemy(eid, 10000, 400, 0, 0, 2.0, 1.0, [2]float64{2.0, 2.0})
		mc := makeAct3TestEnemy(act3MainMobMcreep, 3000, 600, 150, 0, 3.0, 1.0, [2]float64{2.3, 2.0})
		ctx := newAct3MobsTestSim([]*operator{op, opDoze}, []*enemy{bug, mc})

		if bug.tauntDelta < 1.0 {
			t.Fatalf("%s should have tauntDelta +1 while shield active", eid)
		}
		// 1. Normal op hits bug: reflects 200 arts to op, and reduces damage by 50%
		dmg := hook.FilterEnemyDamageTyped(bug, 1000, "PHYSICAL", op)
		if math.Abs(dmg-500) > 1e-6 {
			t.Fatalf("%s expected 500 dmg (-50%%) when reflect succeeds, got %.2f", eid, dmg)
		}
		if math.Abs((2000-op.hp)-200) > 1e-6 {
			t.Fatalf("%s expected 200 arts reflect to attacker, got %.2f", eid, 2000-op.hp)
		}
		// 2. Dozing op (reflect fails): NO 50% DR
		dmgFail := hook.FilterEnemyDamageTyped(bug, 1000, "PHYSICAL", opDoze)
		if math.Abs(dmgFail-1000) > 1e-6 {
			t.Fatalf("%s expected unreduced 1000 dmg when reflect fails, got %.2f", eid, dmgFail)
		}

		// 3. Mcreep attacks twice (600 * 2 = 1200 >= 10% of 10000 = 1000) -> breaks shield!
		hook.TickEnemies(ctx, 0.1, 0.1) // 1st hit (600)
		if !ensureAct3MainMobsCtx(ctx).Enemies[bug].HasSpecialShield {
			t.Fatalf("%s shield should still be active after 600/1000 dmg", eid)
		}
		hook.TickEnemies(ctx, 3.0, 3.1) // 2nd hit (600 -> breaks 1000 shield)
		if ensureAct3MainMobsCtx(ctx).Enemies[bug].HasSpecialShield {
			t.Fatalf("%s shield should be broken after 1200/1000 mcreep dmg", eid)
		}
		if bug.tauntDelta != 0 {
			t.Fatalf("%s tauntDelta should return to 0 after shield breaks, got %.2f", eid, bug.tauntDelta)
		}
		opHpBefore := op.hp
		dmgAfter := hook.FilterEnemyDamageTyped(bug, 1000, "PHYSICAL", op)
		if math.Abs(dmgAfter-1000) > 1e-6 || op.hp != opHpBefore {
			t.Fatalf("%s after shield break should have no DR (got %.1f) and no reflect", eid, dmgAfter)
		}
	}
}

func TestAct3MainssMobs_Rkmbst_ShieldAspdImmunityAndBreak(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	for _, eid := range []string{act3MainMobRkmbst, act3MainMobRkmbst2} {
		op := makeAct3TestOp("guard", 3000, 500, 200, 0, [2]float64{5.0, 2.0}, "WARRIOR")
		bst := makeAct3TestEnemy(eid, 10000, 700, 0, 0, 3.0, 1.0, [2]float64{2.0, 2.0})
		mc := makeAct3TestEnemy(act3MainMobMcreep, 3000, 600, 150, 0, 3.0, 1.0, [2]float64{2.3, 2.0})
		ctx := newAct3MobsTestSim([]*operator{op}, []*enemy{bst, mc})

		if bst.tauntDelta < 1.0 {
			t.Fatalf("%s expected tauntDelta +1 with shield", eid)
		}
		if got := hook.EnemyAspdDelta(bst); math.Abs(got-100.0) > 1e-6 {
			t.Fatalf("%s expected +100 ASPD with shield, got %.1f", eid, got)
		}
		if !bst.spec.Immunities["sleepImmune"] || !bst.spec.Immunities["fearedImmune"] {
			t.Fatalf("%s expected sleep & fear immunity while shield active", eid)
		}
		if got := hook.FilterEnemyDamageTyped(bst, 1000, "MAGIC", op); math.Abs(got-500) > 1e-6 {
			t.Fatalf("%s expected -50%% DR with shield, got %.1f", eid, got)
		}

		// Mcreep hit (600 >= 5% of 10000 = 500) breaks shield in 1 hit!
		hook.TickEnemies(ctx, 0.1, 0.1)
		if ensureAct3MainMobsCtx(ctx).Enemies[bst].HasSpecialShield {
			t.Fatalf("%s shield (500) should break on 600 mcreep hit", eid)
		}
		if hook.EnemyAspdDelta(bst) != 0 || bst.tauntDelta != 0 || bst.spec.Immunities["sleepImmune"] || bst.spec.Immunities["fearedImmune"] {
			t.Fatalf("%s should lose ASPD, taunt, and immunities after shield break", eid)
		}
		if got := hook.FilterEnemyDamageTyped(bst, 1000, "MAGIC", op); math.Abs(got-1000) > 1e-6 {
			t.Fatalf("%s expected unreduced 1000 dmg after shield break, got %.1f", eid, got)
		}
	}
}

func TestAct3MainssMobs_Fearpj_AoeInfiniteFearAndSelfDestruct(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	op := makeAct3TestOp("guard", 3000, 500, 200, 0, [2]float64{2.0, 2.0}, "WARRIOR")
	medic := makeAct3TestOp("medic", 2000, 3000, 100, 0, [2]float64{3.0, 2.0}, "MEDIC")
	fp := makeAct3TestEnemy(act3MainMobFearpj, 4000, 700, 100, 0, 1.0, 1.0, [2]float64{2.2, 2.0})
	mc := makeAct3TestEnemy(act3MainMobMcreep, 3000, 500, 150, 0, 3.0, 1.0, [2]float64{2.5, 2.0})
	ops := []*operator{op, medic}
	enemies := []*enemy{fp, mc}
	ctx := newAct3MobsTestSim(ops, enemies)

	if !fp.spec.IsFlying || !fp.spec.Unblockable {
		t.Fatalf("fearpj should be flying and unblockable")
	}

	// Attack explodes: hits op & mc for 700 arts, inflicts infinite fear on mc, and self-destructs
	hook.OnEnemyAttack(fp, op, ops, enemies, nil, 0.5)
	if math.Abs((3000-op.hp)-700) > 1e-6 {
		t.Fatalf("fearpj expected 700 arts AOE to op, got %.2f", 3000-op.hp)
	}
	if fp.alive() {
		t.Fatalf("fearpj should self-destruct when not controlled")
	}
	mst := ensureAct3MainMobsCtx(ctx).Enemies[mc]
	if !mst.McreepInfiniteFear {
		t.Fatalf("mcreep should have infinite fear after fearpj hit")
	}

	// Medic (3000 ATK -> 1500 heal/s) heals mc to full at t=1.0s; 0.5s check clears infinite fear
	for i := 1; i <= 15; i++ {
		hook.TickEnemies(ctx, 0.1, 0.5+float64(i)*0.1)
	}
	if mst.McreepInfiniteFear {
		t.Fatalf("mcreep infinite fear should clear once healed to full HP by medic")
	}

	// Stunned fearpj should NOT self-destruct on attack
	fp2 := makeAct3TestEnemy(act3MainMobFearpj, 4000, 700, 100, 0, 1.0, 1.0, [2]float64{2.2, 2.0})
	fp2.stunTimer = 2.0
	ctx2 := newAct3MobsTestSim([]*operator{op}, []*enemy{fp2})
	_ = ctx2
	hook.OnEnemyAttack(fp2, op, []*operator{op}, []*enemy{fp2}, nil, 2.0)
	if !fp2.alive() {
		t.Fatalf("stunned fearpj should NOT self-destruct")
	}
}

func TestAct3MainssMobs_Dyegrd_DelayBloodDotAndCollapseFear(t *testing.T) {
	hook := act3MainMobsBattleHook{}
	op := makeAct3TestOp("guard", 5000, 500, 0, 0, [2]float64{4.0, 2.0}, "WARRIOR") // d=1.5 from mcreep (<=2.0)
	dg := makeAct3TestEnemy(act3MainMobDyegrd, 20000, 1200, 500, 30, 4.0, 2.0, [2]float64{1.0, 2.0})
	mc := makeAct3TestEnemy(act3MainMobMcreep, 10000, 500, 0, 0, 3.0, 1.0, [2]float64{2.5, 2.0}) // d=1.5 from dyegrd (<=2.0)
	ctx := newAct3MobsTestSim([]*operator{op}, []*enemy{dg, mc})

	if !dg.spec.Unblockable || hook.EnemyCanTargetOperator(dg, op) {
		t.Fatalf("dyegrd should be unblockable and not target operators directly")
	}

	// Advance 10.0s -> 坍缩恐惧 triggers on mcreep + op (200% * 1200 = 2400 phys)
	for i := 1; i <= 100; i++ {
		hook.TickEnemies(ctx, 0.1, float64(i)*0.1)
	}
	if math.Abs((5000-op.hp)-2400.0) > 1e-6 {
		t.Fatalf("dyegrd CollapseFear expected 2400 phys dmg on op, got %.2f", 5000-op.hp)
	}
	if dg.hp != 20000 {
		t.Fatalf("dyegrd should not take DelayBloodDot before 75s, hp=%.1f", dg.hp)
	}

	// Advance another 65.0s (to t=75.0s) -> SelfBind activates
	for i := 1; i <= 650; i++ {
		hook.TickEnemies(ctx, 0.1, 10.0+float64(i)*0.1)
	}
	if dg.extraAbnormalFlags&flagSelfBind == 0 || hook.EnemyMoveSpeedMul(dg) != 0 {
		t.Fatalf("dyegrd should be self-bound at t=75s")
	}

	// Advance 3.0s (to t=78.0s) -> 3 ticks * 5% * 20000 = 3000 true dmg
	for i := 1; i <= 30; i++ {
		hook.TickEnemies(ctx, 0.1, 75.0+float64(i)*0.1)
	}
	if math.Abs((20000-dg.hp)-3000.0) > 1e-6 {
		t.Fatalf("dyegrd DelayBloodDot expected 3000 true dmg over 3s, got %.2f", 20000-dg.hp)
	}
}
