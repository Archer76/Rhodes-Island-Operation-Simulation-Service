package main

import (
	"math"
	"testing"
)

func TestReunionCh78_HeraldTacticalOrderBuffs(t *testing.T) {
	ctx := &simCtx{}
	herald := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Sotidp, Name: "游击队传令兵", HP: 3000, ATK: 300}, hp: 3000, sim: ctx}
	warrior := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Sotisc, Name: "游击队战士", HP: 3000, ATK: 400}, hp: 3000, sim: ctx}
	mortar := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Soticn, Name: "游击队迫击炮兵", HP: 3000, ATK: 500}, hp: 3000, sim: ctx}
	raider := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Sotiab2, Name: "游击队突袭战士组长", HP: 3000, ATK: 500}, hp: 3000, sim: ctx}
	shield := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Sotisd, Name: "游击队盾卫", HP: 5000}, hp: 5000, sim: ctx}

	enemies := []*enemy{herald, warrior, mortar, raider, shield}
	ctx.enemies = &enemies

	hook := reunionCh78BattleHook{}
	hook.OnEnemyInit(shield)
	if shield.tauntDelta != 1.0 {
		t.Fatalf("expected shield tauntDelta +1, got %v", shield.tauntDelta)
	}
	if mul := hook.EnemyMoveSpeedMul(warrior); math.Abs(mul-1.3) > 1e-6 {
		t.Fatalf("expected warrior speed mul 1.3 under tactical order, got %v", mul)
	}
	if aspd := hook.EnemyAspdDelta(mortar); aspd != 50.0 {
		t.Fatalf("expected mortar ASPD +50 under tactical order, got %v", aspd)
	}
	atkD, defD, _, _ := hook.EnemyStatDeltas(raider)
	// 传令兵 +10% ATK (50) + 突袭组长 +80% ATK (400) = +450 ATK, +100 DEF
	if math.Abs(atkD-450.0) > 1e-6 || math.Abs(defD-100.0) > 1e-6 {
		t.Fatalf("expected raider +450 ATK / +100 DEF, got atk=%v def=%v", atkD, defD)
	}
	// 传令兵阵亡后失效
	herald.hp = 0
	if mul := hook.EnemyMoveSpeedMul(warrior); mul != 1.0 {
		t.Fatalf("expected warrior speed mul 1.0 after herald dies, got %v", mul)
	}
	if aspd := hook.EnemyAspdDelta(mortar); aspd != 0 {
		t.Fatalf("expected mortar ASPD 0 after herald dies, got %v", aspd)
	}
}

func TestReunionCh78_MortarSplashAndSotiwzImmoRage(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	mortar := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Soticn, Name: "迫击炮兵", HP: 3000, ATK: 600}, hp: 3000, sim: ctx}
	sotiwz := &enemy{spec: SpawnSpec{EnemyID: reunionCh7Sotiwz, Name: "游击队萨卡兹术师", HP: 3000, ATK: 400}, hp: 3000, position: [2]float64{2.0, 2.0}, sim: ctx}

	opMain := &operator{spec: OperatorSpec{Name: "主目标", MaxHP: 5000, DEF: 100}, hp: 5000, cell: [2]float64{4.0, 2.0}, sim: ctx}
	opSplash := &operator{spec: OperatorSpec{Name: "溅射目标", MaxHP: 5000, DEF: 100}, hp: 5000, cell: [2]float64{5.0, 3.0}, sim: ctx}
	ops := []*operator{opMain, opSplash}
	enemies := []*enemy{mortar, sotiwz}
	ctx.ops = &ops
	ctx.enemies = &enemies

	hook := reunionCh78BattleHook{}
	hook.OnBattleStart(ctx, nil)
	// 1. 迫击炮兵溅射周围八格（600 - 100 = 500）
	hook.OnEnemyAttackHit(mortar, opMain, ops, ctx.verdict, 1.0)
	if math.Abs((5000.0-opSplash.hp)-500.0) > 1e-6 {
		t.Fatalf("expected 500 splash damage to adjacent operator, got %v", 5000.0-opSplash.hp)
	}

	// 2. 萨卡兹术师未强化时半径 1.5 打不到距离 2.0 的 opMain
	hook.TickEnemies(ctx, 0.1, 1.0)
	if opMain.hp != 5000.0 {
		t.Fatalf("expected base Immo radius 1.5 not to hit distance 2.0, got hp=%v", opMain.hp)
	}
	// 受源石祭坛脉冲进入强化模式（半径 2.5），立刻命中距离 2.0 的 opMain（400 法伤）
	if !notifySotiwzOrePulse(ctx, sotiwz) {
		t.Fatalf("expected notifySotiwzOrePulse to return true for sotiwz")
	}
	hook.TickEnemies(ctx, 0.1, 1.1)
	if math.Abs((5000.0-opMain.hp)-400.0) > 1e-6 {
		t.Fatalf("expected raged Immo radius 2.5 to deal 400 arts, got %v", 5000.0-opMain.hp)
	}
}

func TestReunionCh78_EmpaceEmbaldAndFtrtal(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	empace := &enemy{spec: SpawnSpec{EnemyID: reunionCh8Empace, Name: "帝国前锋精锐", HP: 10000, ATK: 800}, hp: 10000, sim: ctx}
	embald := &enemy{spec: SpawnSpec{EnemyID: reunionCh8Embald, Name: "“皇帝的利刃”", HP: 99999}, hp: 99999, sim: ctx}
	ftrtal := &enemy{spec: SpawnSpec{EnemyID: reunionCh8Ftrtal, Name: "斗士塔露拉", HP: 10000, DEF: 400, RES: 40}, hp: 4000, sim: ctx}
	enemies := []*enemy{empace, embald, ftrtal}
	ctx.enemies = &enemies

	hook := reunionCh78BattleHook{}
	hook.OnBattleStart(ctx, nil)
	hook.OnEnemyInit(embald)
	if !embald.invincible {
		t.Fatalf("expected scripted Embald to be invincible")
	}
	// 帝国前锋精锐：未阻挡远程 50% 伤害，HP < 50% 时 ATK +100%
	if sc := hook.EnemyDamageScaleToTarget(empace, nil); sc != 0.5 {
		t.Fatalf("expected unblocked Empace ranged scale 0.5, got %v", sc)
	}
	empace.hp = 4000
	if atkD, _, _, _ := hook.EnemyStatDeltas(empace); math.Abs(atkD-800.0) > 1e-6 {
		t.Fatalf("expected Empace <50%% HP to gain +800 ATK, got %v", atkD)
	}
	// 斗士塔露拉 HP<50% 狂暴：DEF +50% (+200), RES +50% (+20)
	_, defD, resD, _ := hook.EnemyStatDeltas(ftrtal)
	if math.Abs(defD-200.0) > 1e-6 || math.Abs(resD-20.0) > 1e-6 {
		t.Fatalf("expected Ftrtal <50%% HP +200 DEF / +20 RES, got def=%v res=%v", defD, resD)
	}
	// 7.1s 后皇帝的利刃释放削弱（双抗最终降至 50%：400*1.5*0.5=300 => delta=-100; 40*1.5*0.5=30 => delta=-10）
	hook.TickEnemies(ctx, 7.1, 7.1)
	_, defD, resD, _ = hook.EnemyStatDeltas(ftrtal)
	if math.Abs(defD-(-100.0)) > 1e-6 || math.Abs(resD-(-10.0)) > 1e-6 {
		t.Fatalf("expected weakened+halfHP Ftrtal defDelta=-100 resDelta=-10, got def=%v res=%v", defD, resD)
	}
	// 斗士塔露拉死亡扣 2 目标生命
	life := 3
	hook.OnEnemyDeath(ftrtal, ctx, &life, 10.0)
	if life != 1 {
		t.Fatalf("expected Ftrtal death to deduct 2 life (3->1), got %d", life)
	}
}
