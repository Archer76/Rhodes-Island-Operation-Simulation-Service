package main

import (
	"math"
	"testing"
)

func TestReunionMobs_DefDrnAuraAndSilence(t *testing.T) {
	ctx := &simCtx{}
	drn := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobDefDrn, Name: "御4", HP: 1000, IsFlying: true},
		hp:       1000,
		position: [2]float64{2.0, 2.0},
		sim:      ctx,
	}
	ally := &enemy{
		spec:     SpawnSpec{EnemyID: "enemy_1000_gopro", Name: "源石虫", HP: 1000, DEF: 100},
		hp:       1000,
		position: [2]float64{4.0, 2.0}, // 距离 2.0 <= 2.5
		sim:      ctx,
	}
	far := &enemy{
		spec:     SpawnSpec{EnemyID: "enemy_1000_gopro", Name: "远处虫", HP: 1000, DEF: 100},
		hp:       1000,
		position: [2]float64{5.0, 2.0}, // 距离 3.0 > 2.5
		sim:      ctx,
	}
	enemies := []*enemy{drn, ally, far}
	ctx.enemies = &enemies

	hook := reunionMobsBattleHook{}
	if _, def, _, _ := hook.EnemyStatDeltas(ally); def != 300 {
		t.Fatalf("expected +300 DEF within 2.5, got %v", def)
	}
	if _, def, _, _ := hook.EnemyStatDeltas(drn); def != 0 {
		t.Fatalf("expected DefDrn not to buff itself, got %v", def)
	}
	if _, def, _, _ := hook.EnemyStatDeltas(far); def != 0 {
		t.Fatalf("expected 0 DEF outside 2.5, got %v", def)
	}
	// 沉默关闭光环
	drn.silenceTimer = 3.0
	if _, def, _, _ := hook.EnemyStatDeltas(ally); def != 0 {
		t.Fatalf("expected silenced DefDrn to provide 0 DEF, got %v", def)
	}
}

func TestReunionMobs_ObsvStealthAndAntiStealth(t *testing.T) {
	ctx := &simCtx{}
	obsv := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobObsv, Name: "技术侦察兵", HP: 1000},
		hp:       1000,
		position: [2]float64{3.0, 2.0},
		sim:      ctx,
	}
	op := &operator{
		spec:      OperatorSpec{Name: "隐匿干员", MaxHP: 2000},
		hp:        2000,
		cell:      [2]float64{5.0, 2.0}, // 距离 2.0 <= 3.3
		blockCamo: &MechBlockCamoState{},
		sim:       ctx,
	}
	enemies := []*enemy{obsv}
	ops := []*operator{op}
	ctx.enemies = &enemies
	ctx.ops = &ops

	hook := reunionMobsBattleHook{}
	hook.OnEnemyInit(obsv)
	if obsv.targetFree&tfHidden == 0 {
		t.Fatalf("expected enemy_1020_obsv to initialize with tfHidden")
	}
	hook.TickEnemies(ctx, 1.0/30.0, 1.0)
	if !op.blockCamo.HasAntiStealth() {
		t.Fatalf("expected operator within 3.3 of enemy_1020_obsv to have anti-stealth")
	}
}

func TestReunionMobs_FrostdAspdDebuff(t *testing.T) {
	ctx := &simCtx{}
	frostd := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobFrostd, Name: "寒霜", HP: 1000, IsFlying: true},
		hp:       1000,
		position: [2]float64{2.0, 2.0},
		sim:      ctx,
	}
	op := &operator{
		spec: OperatorSpec{Name: "干员", MaxHP: 2000},
		hp:   2000,
		cell: [2]float64{3.5, 2.0}, // 距离 1.5 <= 2.5
		sim:  ctx,
	}
	enemies := []*enemy{frostd}
	ctx.enemies = &enemies

	hook := reunionMobsBattleHook{}
	if d := hook.OperatorAspdDelta(op); d != -50.0 {
		t.Fatalf("expected -50 ASPD within 2.5 of Frostd, got %v", d)
	}
	frostd.silenceTimer = 2.0
	if d := hook.OperatorAspdDelta(op); d != 0 {
		t.Fatalf("expected 0 ASPD when Frostd silenced, got %v", d)
	}
}

func TestReunionMobs_SarkazCasterLassoAndInterrupt(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	dmage := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobDmage, Name: "萨卡兹术师", HP: 3000, ATK: 500},
		hp:       3000,
		position: [2]float64{2.0, 2.0},
		sim:      ctx,
	}
	op := &operator{
		spec: OperatorSpec{Name: "重装", MaxHP: 3000, RES: 0},
		hp:   3000,
		cell: [2]float64{4.0, 2.0}, // 距离 2.0 <= 3.0
		sim:  ctx,
	}
	enemies := []*enemy{dmage}
	ops := []*operator{op}
	ctx.enemies = &enemies
	ctx.ops = &ops

	hook := reunionMobsBattleHook{}
	hook.OnBattleStart(ctx, nil)
	dt := 1.0 / 30.0
	for i := 0; i < 61; i++ { // 第 0 帧激活 + 60 帧 (2.0s) 施法
		hook.TickEnemies(ctx, dt, float64(i)*dt)
	}
	if op.stunTimer <= 0 {
		t.Fatalf("expected target to be stunned during lasso")
	}
	if !hook.CustomEnemyMove(dmage, dt) {
		t.Fatalf("expected Sarkaz Caster to stop moving during lasso")
	}
	// 2s 内应造成 2 次 35% * 500 = 175 法伤 = 350
	dealt := 3000.0 - op.hp
	if math.Abs(dealt-350.0) > 1.0 {
		t.Fatalf("expected ~350 arts DoT over 2s, got %v", dealt)
	}
	// 沉默立即中断枷锁并解除晕眩
	dmage.silenceTimer = 2.0
	hook.TickEnemies(ctx, dt, 2.1)
	if op.stunTimer != 0 {
		t.Fatalf("expected stun to clear immediately when caster silenced, got %v", op.stunTimer)
	}
	if hook.CustomEnemyMove(dmage, dt) {
		t.Fatalf("expected caster to resume moving after lasso broken")
	}
}

func TestReunionMobs_BombdAndIcedOneShotBombs(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	bombd := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobBombd, Name: "暴鸰", HP: 2000, ATK: 800, AttackRange: 2.0, IsFlying: true},
		hp:       2000,
		position: [2]float64{2.0, 2.0},
		sim:      ctx,
	}
	iced := &enemy{
		spec:     SpawnSpec{EnemyID: reunionMobIced, Name: "虚幻", HP: 2000, ATK: 500, AttackRange: 2.5, IsFlying: true},
		hp:       2000,
		position: [2]float64{2.0, 2.0},
		sim:      ctx,
	}
	opMain := &operator{
		spec: OperatorSpec{Name: "主目标", MaxHP: 5000, DEF: 100, RES: 0},
		hp:   5000,
		cell: [2]float64{3.0, 2.0},
		sim:  ctx,
	}
	opSplash := &operator{
		spec: OperatorSpec{Name: "溅射目标", MaxHP: 5000, DEF: 100, RES: 0},
		hp:   5000,
		cell: [2]float64{4.0, 3.0}, // 周围八格 (dx=1, dy=1)
		sim:  ctx,
	}
	enemies := []*enemy{bombd, iced}
	ops := []*operator{opMain, opSplash}
	ctx.enemies = &enemies
	ctx.ops = &ops

	hook := reunionMobsBattleHook{}
	hook.OnBattleStart(ctx, nil)
	dt := 0.5
	// 1.5s 后暴鸰投弹（初动 1s），虚幻尚未投弹（初动 5s）
	for i := 0; i < 3; i++ {
		hook.TickEnemies(ctx, dt, float64(i)*dt)
		tickEnemyShots(t, ctx, ops, enemies, dt, float64(i)*dt, ctx.verdict)
	}
	if mul := hook.EnemyMoveSpeedMul(bombd); mul != 2.0 {
		t.Fatalf("expected Bombd move speed 2.0 after bomb, got %v", mul)
	}
	// 暴鸰 800 - 100 DEF = 700 物伤命中主目标与溅射目标
	if math.Abs((5000.0-opMain.hp)-700.0) > 1.0 || math.Abs((5000.0-opSplash.hp)-700.0) > 1.0 {
		t.Fatalf("expected 700 phys bomb damage to both main and splash, got main=%v splash=%v", 5000-opMain.hp, 5000-opSplash.hp)
	}

	// 再推进 4.0s（总 5.5s），虚幻触发 500 法伤 + 10s 寒冷
	for i := 0; i < 8; i++ {
		hook.TickEnemies(ctx, dt, 1.5+float64(i)*dt)
		tickEnemyShots(t, ctx, ops, enemies, dt, 1.5+float64(i)*dt, ctx.verdict)
	}
	if math.Abs((5000.0-opMain.hp)-1200.0) > 1.0 {
		t.Fatalf("expected total 1200 damage after Iced bomb, got %v", 5000-opMain.hp)
	}
	genCS := ensureGenericEnemyMechCtx(ctx)
	if genCS.OpCold[opMain] <= 0 || genCS.OpCold[opSplash] <= 0 {
		t.Fatalf("expected Iced bomb to apply Cold to both main and splash")
	}
}

func TestReunionMobs_HammerStunAndSnmageColdEvery3rdHit(t *testing.T) {
	ctx := &simCtx{}
	hammer := &enemy{spec: SpawnSpec{EnemyID: reunionMobHammer, Name: "粉碎攻坚手"}, hp: 5000, sim: ctx}
	snmage := &enemy{spec: SpawnSpec{EnemyID: reunionMobSnmage, Name: "雪怪术师"}, hp: 5000, sim: ctx}
	op1 := &operator{spec: OperatorSpec{Name: "重装1", MaxHP: 5000}, hp: 5000, sim: ctx}
	op2 := &operator{spec: OperatorSpec{Name: "重装2", MaxHP: 5000}, hp: 5000, sim: ctx}

	hook := reunionMobsBattleHook{}
	hook.OnBattleStart(ctx, nil)
	for i := 1; i <= 2; i++ {
		hook.OnEnemyAttackHit(hammer, op1, nil, nil, float64(i))
		hook.OnEnemyAttackHit(snmage, op2, nil, nil, float64(i))
	}
	if op1.stunTimer != 0 {
		t.Fatalf("expected no stun before 3rd hit, got %v", op1.stunTimer)
	}
	if ensureGenericEnemyMechCtx(ctx).OpCold[op2] != 0 {
		t.Fatalf("expected no cold before 3rd hit")
	}
	// 第 3 次命中触发
	hook.OnEnemyAttackHit(hammer, op1, nil, nil, 3.0)
	hook.OnEnemyAttackHit(snmage, op2, nil, nil, 3.0)
	if op1.stunTimer != 7.0 {
		t.Fatalf("expected 7.0s stun on 3rd hit, got %v", op1.stunTimer)
	}
	if ensureGenericEnemyMechCtx(ctx).OpCold[op2] < 9.9 {
		t.Fatalf("expected 10s cold on 3rd hit, got %v", ensureGenericEnemyMechCtx(ctx).OpCold[op2])
	}
}
