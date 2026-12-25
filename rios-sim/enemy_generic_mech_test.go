package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestGenericEnemyMech_PeriodicDamageKillsWithoutOperator(t *testing.T) {
	spec := &Spec{
		Stage: "test_periodic", FPS: 30, MaxTime: 20, Life: 3,
		CostInit: 10, CostMax: 99, CostTime: 1.0, SpeedScale: 1.0,
		Spawns: []SpawnSpec{{
			Time: 0, Name: "狂暴宿主投掷手", EnemyID: "enemy_1063_rageth",
			HP: 1000, ATK: 500, DEF: 100, RES: 0, MoveSpeed: 0.05,
			Interval: 2.0, DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 2.0,
			LifeCost: 1, PeriodicDamage: 250,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {5, 1}}, Length: 5}},
		}},
	}
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	if v.Leaks != 0 || v.Kills != 1 {
		t.Fatalf("expected periodic_damage self-drain kill without leak, got kills=%d leaks=%d", v.Kills, v.Leaks)
	}
}

func TestGenericEnemyMech_RefractingResAndSilence(t *testing.T) {
	e := &enemy{
		spec: SpawnSpec{
			EnemyID:            "enemy_1166_dusbr",
			RES:                0,
			RefractingResDelta: 70,
		},
		hp: 1000,
	}
	genericEnemyMechBattleHook{}.OnEnemyInit(e)
	if got := e.res(); math.Abs(got-70.0) > 1e-6 {
		t.Fatalf("expected refracting RES=70, got %.2f", got)
	}
	e.refraction.Silence(true)
	if got := e.res(); math.Abs(got-0.0) > 1e-6 {
		t.Fatalf("expected silenced refracting RES=0, got %.2f", got)
	}
}

func TestGenericEnemyMech_DmgResAndBlockerBlockBonus(t *testing.T) {
	hook := genericEnemyMechBattleHook{}
	ctx := &simCtx{}
	op := &operator{
		spec: OperatorSpec{Name: "重装", MaxHP: 3000},
		hp:   3000,
		sim:  ctx,
	}
	e1 := &enemy{
		spec:      SpawnSpec{EnemyID: "enemy_1220_dzoms", HP: 1000, DmgResRatio: 0.9, BlockerBlockBonus: 1, BlockerBlockMaxStack: 6},
		hp:        1000,
		blockedBy: op,
		sim:       ctx,
	}
	e2 := &enemy{
		spec:      SpawnSpec{EnemyID: "enemy_1220_dzoms", HP: 1000, DmgResRatio: 0.9, BlockerBlockBonus: 1, BlockerBlockMaxStack: 6},
		hp:        1000,
		blockedBy: op,
		sim:       ctx,
	}
	enemies := []*enemy{e1, e2}
	ctx.enemies = &enemies

	if got := hook.FilterEnemyDamageTyped(e1, 1000, "PHYSICAL", op); math.Abs(got-100) > 1e-6 {
		t.Fatalf("expected 90%% phys dmg_res -> 100, got %.2f", got)
	}
	if got := hook.FilterEnemyDamageTyped(e1, 1000, "MAGIC", op); math.Abs(got-100) > 1e-6 {
		t.Fatalf("expected 90%% magic dmg_res -> 100, got %.2f", got)
	}
	if got := hook.FilterEnemyDamageTyped(e1, 1000, "TRUE", op); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected TRUE dmg unaffected by dmg_res -> 1000, got %.2f", got)
	}
	if got := hook.ModifyOperatorBlockCount(op, 3); got != 5 {
		t.Fatalf("expected blocker block count 3+2=5, got %d", got)
	}
}

func TestGenericEnemyMech_VampireMultiTargetAndHeal(t *testing.T) {
	hook := genericEnemyMechBattleHook{}
	op1 := &operator{spec: OperatorSpec{Name: "A", MaxHP: 2000, DEF: 0}, hp: 2000, cell: [2]float64{2, 1}}
	op2 := &operator{spec: OperatorSpec{Name: "B", MaxHP: 2000, DEF: 0}, hp: 2000, cell: [2]float64{2, 1}}
	e := &enemy{
		spec: SpawnSpec{
			EnemyID:           "enemy_1114_rgrdmn",
			HP:                2000,
			ATK:               200,
			DamageType:        "PHYSICAL",
			AttackRange:       1.5,
			VampireHealScale:  1.5,
			VampireMaxTargets: 3,
		},
		position:  [2]float64{2, 1},
		hp:        500,
		blockedBy: op1,
	}
	ops := []*operator{op1, op2}
	enemies := []*enemy{e}
	handled := hook.OnEnemyAttack(e, op1, ops, enemies, &Verdict{}, 1.0)
	if !handled {
		t.Fatalf("expected vampire attack hook to handle attack")
	}
	if op1.hp != 1800 || op2.hp != 1800 {
		t.Fatalf("expected both targets to take 200 dmg, got op1=%.1f op2=%.1f", op1.hp, op2.hp)
	}
	// Total dealt = 400, heal = 400 * 1.5 = 600 -> 500 + 600 = 1100
	if math.Abs(e.hp-1100) > 1e-6 {
		t.Fatalf("expected vampire heal to 1100, got %.2f", e.hp)
	}
}

func TestGenericEnemyMech_DeathBoomAndSilenceSuppression(t *testing.T) {
	hook := genericEnemyMechBattleHook{}
	ctx := &simCtx{verdict: &Verdict{}}
	op := &operator{spec: OperatorSpec{Name: "防卫者", MaxHP: 2000, DEF: 200}, hp: 2000, cell: [2]float64{2, 1}, sim: ctx}
	ops := []*operator{op}
	ctx.ops = &ops
	hook.OnBattleStart(ctx, &Spec{})

	// 1. 冰爆源石虫死亡：1.0s 后造成 200% 物伤并施加 10s 寒冷
	e := &enemy{
		spec: SpawnSpec{
			EnemyID:           "enemy_1067_snslime",
			Name:              "冰爆源石虫",
			ATK:               400,
			DeathBoomAtkScale: 2.0,
			DeathBoomFreeze:   10.0,
		},
		position: [2]float64{2.0, 1.0},
	}
	hook.OnEnemyDeath(e, ctx, nil, 1.0)
	hook.TickEnemies(ctx, 0.5, 1.5)
	if op.hp != 2000 {
		t.Fatalf("expected 1.0s delay before boom, got hp=%.1f at t=1.5", op.hp)
	}
	hook.TickEnemies(ctx, 0.5, 2.0)
	// Raw phys = 800, DEF = 200 -> 600 dmg -> hp = 1400
	if math.Abs(op.hp-1400) > 1e-6 {
		t.Fatalf("expected 600 phys boom dmg -> hp=1400, got %.1f", op.hp)
	}
	if d := hook.OperatorAspdDelta(op); d != -30.0 {
		t.Fatalf("expected cold -30 ASPD after 1st ice boom, got %.1f", d)
	}

	// 2. 被沉默的高能源石虫死亡：不触发爆炸
	eSilenced := &enemy{
		spec: SpawnSpec{
			EnemyID:           "enemy_1021_bslime",
			Name:              "高能源石虫",
			ATK:               400,
			DeathBoomAtkScale: 4.0,
		},
		position:     [2]float64{2.0, 1.0},
		silenceTimer: 5.0,
	}
	hook.OnEnemyDeath(eSilenced, ctx, nil, 2.0)
	hook.TickEnemies(ctx, 1.5, 3.5)
	if math.Abs(op.hp-1400) > 1e-6 {
		t.Fatalf("expected silenced boom to deal 0 dmg, got hp=%.1f", op.hp)
	}
}

func TestGenericEnemyMech_FrozenTargetAtkScale(t *testing.T) {
	hook := genericEnemyMechBattleHook{}
	e := &enemy{spec: SpawnSpec{EnemyID: "enemy_1064_snsbr", FrozenTargetAtkScale: 1.5}}
	op := &operator{freezeTimer: 0}
	if got := hook.EnemyDamageScaleToTarget(e, op); got != 1.0 {
		t.Fatalf("expected 1.0x against unfrozen target, got %.2f", got)
	}
	op.freezeTimer = 5.0
	if got := hook.EnemyDamageScaleToTarget(e, op); got != 1.5 {
		t.Fatalf("expected 1.5x against frozen target, got %.2f", got)
	}
}

func TestGenericEnemyMech_Main0605BuildSpecPopulatesPeriodicDamage(t *testing.T) {
	out, err := BuildSpecFull("main_06-05", "", BuildSpecQuery{
		Plan: json.RawMessage(`{"stage":"main_06-05","deploys":[{"operator":"星熊","position":[6,3],"direction":"Left","skill":2,"elite":2,"level":90,"mastery":3}]}`),
	})
	if err != nil {
		t.Fatalf("main_06-05 BuildSpecFull failed: %v", err)
	}
	raw, err := json.Marshal(out.Spec)
	if err != nil {
		t.Fatalf("marshal FullSpec failed: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal Spec failed: %v", err)
	}
	found := 0
	for _, sp := range spec.Spawns {
		if sp.EnemyID == "enemy_1063_rageth" || sp.EnemyID == "enemy_1062_rager" {
			if sp.PeriodicDamage <= 0 {
				t.Fatalf("expected %s to have PeriodicDamage > 0, got %.1f", sp.EnemyID, sp.PeriodicDamage)
			}
			found++
		}
	}
	if found == 0 {
		t.Fatalf("expected main_06-05 spawns to include rageth/rager enemies")
	}
}
