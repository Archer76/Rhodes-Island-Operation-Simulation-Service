package main

import (
	"encoding/json"
	"math"
	"testing"
)

func mustMarshalActCfg(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal activity config: %v", err)
	}
	return b
}

// TestP0Batch1_DisplacementUnbalancedControlExit verifies P0-01:
// finishing unbalanced displacement dispatches OnEnemyControlExit("unbalanced"),
// triggering act53side's enemy_10228_agball fall stun & 1000 true damage splash.
func TestP0Batch1_DisplacementUnbalancedControlExit(t *testing.T) {
	walkable := [][2]int{{0, 1}, {1, 1}, {2, 1}, {3, 1}, {4, 1}, {5, 1}}
	spec := &Spec{
		WalkableCells: walkable,
		SpeedScale:    1.0,
		MechConfig: map[string]json.RawMessage{
			act53ID: mustMarshalActCfg(t, act53MechConfig{Enabled: true, Width: 6}),
		},
	}

	ball := &enemy{
		index: 1, hp: 5000, position: [2]float64{1, 1}, deathTime: -1, rebornAt: -1,
		spec: SpawnSpec{
			EnemyID: "enemy_10228_agball", Name: "美食球", HP: 5000, Weight: 1, MoveSpeed: 0,
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1, 1}}}},
		},
	}
	bystander := &enemy{
		index: 2, hp: 2000, position: [2]float64{2.2, 1}, deathTime: -1, rebornAt: -1,
		spec: SpawnSpec{
			EnemyID: "enemy_10221_agporc", Name: "戴面具孩童", HP: 2000, Weight: 1, MoveSpeed: 0,
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2.2, 1}}}},
		},
	}
	pusher := &operator{
		spec: OperatorSpec{Name: "推手", MaxHP: 2000, BlockCnt: 1},
		hp:   2000,
		cell: [2]float64{0, 1},
	}

	ctx, _ := makeDispTestCtx(spec, []*operator{pusher}, []*enemy{ball, bystander})
	ops := []*operator{pusher}
	ctx.ops = &ops
	dispatchActivityBattleStart(ctx, spec)
	dispatchActivityEnemyInit(ball)
	dispatchActivityEnemyInit(bystander)

	applyPush(ball, pusher.cell, [2]float64{1, 0}, 2, pusher)
	if ball.disp == nil || !ball.disp.unbalanced {
		t.Fatalf("expected push displacement to start on agball")
	}
	runFramesForDispTest(t, ctx, 2.0)

	ballSt, ok := getEnemyActState[act53EnemyState](ball, act53ID)
	if !ok {
		t.Fatalf("missing act53 state on agball")
	}
	if ballSt.BallStunRem <= 0 {
		t.Fatalf("expected unbalanced exit to set agball BallStunRem > 0, got %.2f", ballSt.BallStunRem)
	}
	if math.Abs(bystander.hp-1000.0) > 1e-6 {
		t.Fatalf("expected agball unbalanced exit to deal 1000 true damage to bystander, got hp=%.2f", bystander.hp)
	}
	bystanderSt, ok := getEnemyActState[act53EnemyState](bystander, act53ID)
	if !ok || !bystanderSt.MaskBroken {
		t.Fatalf("expected bystander mask broken by agball unbalanced exit splash")
	}
}

// TestP0Batch1_VictoriaCh11CanonicalImmunities verifies P0-02:
// ch11 granted immunities use canonical engine keys ("frozenImmune", "unbalancedImmune", etc.)
// and actually block freeze and displacement in the simulation engine.
func TestP0Batch1_VictoriaCh11CanonicalImmunities(t *testing.T) {
	// 1. runSim end-to-end: stmram enters Rage below 50% HP and becomes immune to freeze.
	spec := deploymentPrimitiveSpec(10)
	addDeploymentPrimitive(spec, "guard", "guard", [2]int{2, 1}, 0, 60)
	spec.Operators[0].MaxHP = 10000
	spec.Operators[0].ATK = 6000
	spec.Operators[0].AttackInterval = 1.0
	spec.Operators[0].BlockCnt = 1
	spec.Operators[0].Range = [][2]int{{1, 1}, {2, 1}}
	spec.Spawns = []SpawnSpec{{
		EnemyID:   victoriaCh11Stmram,
		Name:      "stmram",
		HP:        10000,
		ATK:       10,
		MoveSpeed: 0.7,
		LifeCost:  1,
		Legs:      []LegSpec{{Kind: "walk", Points: [][2]float64{{1, 1}, {2, 1}, {5, 1}}, Length: 4}},
	}}
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	sawRage := false
	for _, ev := range v.Events {
		if ev.Kind == "ch11_stmram_rage" {
			sawRage = true
			break
		}
	}
	if !sawRage {
		t.Fatalf("expected ch11_stmram_rage event in runSim, events=%+v", v.Events)
	}

	// Verify canonical frozenImmune actually blocks enemy.applyFreeze and unbalancedImmune blocks applyDisplacement.
	walkable := [][2]int{{0, 1}, {1, 1}, {2, 1}, {3, 1}}
	dSpec := &Spec{WalkableCells: walkable, SpeedScale: 1.0}
	stmram := newEnemy(SpawnSpec{EnemyID: victoriaCh11Stmram, Name: "stmram", HP: 10000}, 1, [2]float64{1, 1}, nil)
	stmgun := newEnemy(SpawnSpec{
		EnemyID: victoriaCh11Stmgun, Name: "stmgun", HP: 15000, ATK: 500, Weight: 1, AttackRange: 3.0,
		Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1, 1}}}},
	}, 2, [2]float64{1, 1}, nil)
	tank := &operator{spec: OperatorSpec{Name: "tank", MaxHP: 4000, BlockCnt: 3}, hp: 4000, cell: [2]float64{2, 1}, slot: 1}
	ctx, _ := makeDispTestCtx(dSpec, []*operator{tank}, []*enemy{stmram, stmgun})
	ops := []*operator{tank}
	ctx.ops = &ops
	hook := victoriaCh11BattleHook{}
	hook.OnBattleStart(ctx, dSpec)
	hook.OnEnemyInit(stmram)
	hook.OnEnemyInit(stmgun)

	stmram.hp = 4000
	hook.OnEnemyDamagedTyped(stmram, 6000, "PHYSICAL", tank, 1.0)
	if !stmram.spec.Immunities["frozenImmune"] {
		t.Fatalf("expected frozenImmune on enraged stmram, got %+v", stmram.spec.Immunities)
	}
	stmram.applyFreeze(5.0, false)
	if stmram.freezeTimer > 0 {
		t.Fatalf("expected frozenImmune to block applyFreeze, got freezeTimer=%.2f", stmram.freezeTimer)
	}

	hook.TickEnemies(ctx, 10.0, 10.0)
	if !stmgun.spec.Immunities["unbalancedImmune"] {
		t.Fatalf("expected unbalancedImmune on channeling stmgun, got %+v", stmgun.spec.Immunities)
	}
	applyPush(stmgun, tank.cell, [2]float64{1, 0}, 3, tank)
	if stmgun.disp != nil && stmgun.disp.unbalanced {
		t.Fatalf("expected unbalancedImmune to block displacement on channeling stmgun")
	}
}

// TestP0Batch1_VictoriaCh12WdbshdSingleDeath verifies P0-05:
// 1. wdbshd periodic HP loss death in runSim triggers kill/OnEnemyDeath cleanly once.
// 2. victoriaCh12ApplyOpPhysical does not emit duplicate death events when op.sim != nil.
func TestP0Batch1_VictoriaCh12WdbshdSingleDeath(t *testing.T) {
	spec := deploymentPrimitiveSpec(8)
	spec.Spawns = []SpawnSpec{{
		EnemyID:   victoriaCh12Wdbshd,
		Name:      "wdbshd",
		HP:        500,
		MoveSpeed: 0.2,
		LifeCost:  1,
		Legs:      []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {5, 1}}, Length: 5}},
	}}
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	if v.Kills != 1 || v.Leaks != 0 || !v.Won {
		t.Fatalf("expected wdbshd to die from HP loss with 1 kill and 0 leaks, got %+v", v)
	}

	// Verify victoriaCh12ApplyOpPhysical emits exactly 1 death event when op.sim != nil.
	simTime := 3.0
	verdict := &Verdict{}
	ctx := &simCtx{verdict: verdict, time: &simTime}
	op := &operator{spec: OperatorSpec{Name: "vanguard", MaxHP: 1000}, hp: 200, cell: [2]float64{1, 1}, sim: ctx}
	victoriaCh12ApplyOpPhysical(ctx, op, 1000, simTime, verdict)
	if !op.deathLogged {
		t.Fatalf("expected op.finishDeath() to set deathLogged=true")
	}
	deathEvents := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "death" {
			deathEvents++
		}
	}
	if deathEvents != 1 {
		t.Fatalf("expected exactly 1 death event from victoriaCh12ApplyOpPhysical, got %d (%+v)", deathEvents, verdict.Events)
	}
}

// TestP0Batch1_VictoriaCh13FinishDeathAndSpawnInit verifies P0-06 & P0-07:
// 1. victoriaCh13ApplyOpDamage calls op.finishDeath(), triggering dispatchActivityOperatorExit for spnaxe.
// 2. victoriaCh13SpawnEnemy uses newEnemy() + dispatchActivityEnemyInit and sets dseed TauntLevel == -2.
func TestP0Batch1_VictoriaCh13FinishDeathAndSpawnInit(t *testing.T) {
	simTime := 2.0
	verdict := &Verdict{}
	spec := &Spec{
		MechConfig: map[string]json.RawMessage{
			victoriaCh13ID: mustMarshalActCfg(t, map[string]any{"enabled": true}),
		},
	}
	ctx := &simCtx{spec: spec, verdict: verdict, time: &simTime, nextEnemyIndex: 10}
	op := &operator{spec: OperatorSpec{Name: "fragile", MaxHP: 500}, hp: 100, cell: [2]float64{2, 1}, sim: ctx}
	spnaxe := newEnemy(SpawnSpec{EnemyID: victoriaCh13Spnaxe, Name: "spnaxe", HP: 5000, ATK: 500}, 1, [2]float64{2.2, 1}, ctx)
	ops := []*operator{op}
	enemies := []*enemy{spnaxe}
	ctx.ops = &ops
	ctx.enemies = &enemies

	dispatchActivityBattleStart(ctx, spec)
	dispatchActivityEnemyInit(spnaxe)

	victoriaCh13ApplyOpDamage(ctx, op, 1000, "TRUE", simTime, verdict)
	if !op.deathLogged {
		t.Fatalf("expected victoriaCh13ApplyOpDamage to invoke op.finishDeath()")
	}
	deathEvents := 0
	spnaxeEvents := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "death" {
			deathEvents++
		}
		if ev.Kind == "spnaxe_frenzy_stack" {
			spnaxeEvents++
		}
	}
	if deathEvents != 1 {
		t.Fatalf("expected exactly 1 death event, got %d (%+v)", deathEvents, verdict.Events)
	}
	if spnaxeEvents != 1 {
		t.Fatalf("expected spnaxe to receive OnOperatorExit frenzy stack, got %d (%+v)", spnaxeEvents, verdict.Events)
	}

	// P0-07: victoriaCh13SpawnEnemy initializes dseed via newEnemy() with TauntLevel=-2.
	parent := newEnemy(SpawnSpec{
		EnemyID: "enemy_1550_dslord", Name: "parent", HP: 10000,
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {5, 1}}, Length: 5}},
	}, 2, [2]float64{1.5, 1}, ctx)
	parent.legIndex = 0
	parent.legU = 0.3
	parent.progress = 1.5

	seed := victoriaCh13SpawnEnemy(ctx, victoriaCh13Dseed, parent, parent.position, simTime)
	if seed == nil {
		t.Fatalf("expected non-nil spawned dseed")
	}
	if seed.spec.TauntLevel != -2 {
		t.Fatalf("expected dseed TauntLevel == -2, got %d", seed.spec.TauntLevel)
	}
	if seed.deathTime != -1 || seed.rebornAt != -1 {
		t.Fatalf("expected newEnemy defaults (deathTime=-1, rebornAt=-1), got deathTime=%.1f rebornAt=%.1f", seed.deathTime, seed.rebornAt)
	}
	if seed.legU != parent.legU || seed.progress != parent.progress {
		t.Fatalf("expected parent route progress preserved on spawned dseed")
	}
	if _, ok := getCtxActState[victoriaCh13CtxState](ctx, victoriaCh13ID); !ok {
		t.Fatalf("expected victoriaCh13 ctx state present")
	}
}

// TestP0Batch1_Act1MainMobsLrchldInit verifies P0-08:
// enemy_1421_lrchld is recognized by isAct1MainMobTarget and initialized in runSim
// as invincible, unblockable, and with Legs cleared.
func TestP0Batch1_Act1MainMobsLrchldInit(t *testing.T) {
	if !isAct1MainMobTarget(act1MainMobLrchld) {
		t.Fatalf("expected isAct1MainMobTarget(%q) == true", act1MainMobLrchld)
	}
	spec := deploymentPrimitiveSpec(5)
	addDeploymentPrimitive(spec, "guard", "guard", [2]int{1, 1}, 0, 60)
	spec.Operators[0].ATK = 9000
	spec.Operators[0].BlockCnt = 1
	spec.Operators[0].Range = [][2]int{{0, 1}, {1, 1}, {2, 1}}
	spec.Spawns = []SpawnSpec{{
		EnemyID:   act1MainMobLrchld,
		Name:      "lrchld",
		HP:        1000,
		MoveSpeed: 1.0,
		LifeCost:  1,
		Legs:      []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {3, 1}}, Length: 3}},
	}}
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	// Invincible & Legs==nil: should neither be killed nor leak.
	if v.Kills != 0 || v.DamageDealt != 0 || v.Leaks != 0 {
		t.Fatalf("expected lrchld to be invincible with nil legs (0 kills, 0 damage, 0 leaks), got %+v", v)
	}
}

// TestP0Batch1_Act50AndAct52TypedDamageFilter verifies P0-13:
// xbsmi Blooming DR, pycshd shield (act50side), and DRPerStack (act52side)
// mitigate PHYSICAL/ARTS damage but do NOT mitigate TRUE or ELEMENT damage.
func TestP0Batch1_Act50AndAct52TypedDamageFilter(t *testing.T) {
	// 1. act50side: xbsmi Blooming 80% DR
	simTime := 1.0
	spec50 := &Spec{
		MechConfig: map[string]json.RawMessage{
			act50ID: mustMarshalActCfg(t, act50MechConfig{Enabled: true, PycshdShieldMul: 1.0}),
		},
	}
	ctx50 := &simCtx{spec: spec50, verdict: &Verdict{}, time: &simTime}
	dispatchActivityBattleStart(ctx50, spec50)

	xbsmi := newEnemy(SpawnSpec{EnemyID: "enemy_7054_xbsmi", Name: "xbsmi", HP: 10000}, 1, [2]float64{1, 1}, ctx50)
	xst, ok := getEnemyActState[act50EnemyState](xbsmi, act50ID)
	if !ok {
		t.Fatalf("missing act50 state on xbsmi")
	}
	xst.XbsmiBloomRem = 10.0

	if got := xbsmi.takeTyped(1000, "PHYSICAL", nil, false); math.Abs(got-200) > 1e-6 {
		t.Fatalf("expected xbsmi Blooming 80%% DR on PHYSICAL (200), got %.2f", got)
	}
	if got := xbsmi.takeTyped(1000, "ARTS", nil, false); math.Abs(got-200) > 1e-6 {
		t.Fatalf("expected xbsmi Blooming 80%% DR on ARTS (200), got %.2f", got)
	}
	if got := xbsmi.takeTyped(1000, "TRUE", nil, false); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected xbsmi Blooming NOT to mitigate TRUE damage (1000), got %.2f", got)
	}
	if got := xbsmi.takeTyped(1000, "ELEMENT", nil, false); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected xbsmi Blooming NOT to mitigate ELEMENT damage (1000), got %.2f", got)
	}

	// 2. act50side: pycshd shield absorption
	pycshd := newEnemy(SpawnSpec{EnemyID: "enemy_10131_pycshd", Name: "pycshd", HP: 10000}, 2, [2]float64{2, 1}, ctx50)
	pst, ok := getEnemyActState[act50EnemyState](pycshd, act50ID)
	if !ok || pst.ShieldHP <= 0 {
		t.Fatalf("expected pycshd shield initialized, got %+v", pst)
	}
	shieldBefore := pst.ShieldHP
	if got := pycshd.takeTyped(500, "TRUE", nil, false); math.Abs(got-500) > 1e-6 {
		t.Fatalf("expected TRUE damage to bypass pycshd shield (500), got %.2f", got)
	}
	if got := pycshd.takeTyped(500, "ELEMENT", nil, false); math.Abs(got-500) > 1e-6 {
		t.Fatalf("expected ELEMENT damage to bypass pycshd shield (500), got %.2f", got)
	}
	if math.Abs(pst.ShieldHP-shieldBefore) > 1e-6 {
		t.Fatalf("expected pycshd shield untouched by TRUE/ELEMENT, before=%.1f after=%.1f", shieldBefore, pst.ShieldHP)
	}
	if got := pycshd.takeTyped(500, "PHYSICAL", nil, false); got != 0 {
		t.Fatalf("expected PHYSICAL damage absorbed by pycshd shield (0), got %.2f", got)
	}
	if math.Abs(pst.ShieldHP-(shieldBefore-500)) > 1e-6 {
		t.Fatalf("expected pycshd shield reduced by 500 on PHYSICAL, got %.1f", pst.ShieldHP)
	}

	// 3. act52side: DRPerStack
	spec52 := &Spec{
		MechConfig: map[string]json.RawMessage{
			act52ID: mustMarshalActCfg(t, act52MechConfig{Enabled: true}),
		},
	}
	ctx52 := &simCtx{spec: spec52, verdict: &Verdict{}, time: &simTime}
	dispatchActivityBattleStart(ctx52, spec52)

	c52 := newEnemy(SpawnSpec{EnemyID: "enemy_10220_kljbp", Name: "kljbp", HP: 10000}, 1, [2]float64{1, 1}, ctx52)
	st52, ok := getEnemyActState[act52EnemyState](c52, act52ID)
	if !ok {
		t.Fatalf("missing act52 state on kljbp")
	}
	st52.DRPerStack = 0.25
	st52.Stacks = 2 // 50% DR

	if got := c52.takeTyped(1000, "PHYSICAL", nil, false); math.Abs(got-500) > 1e-6 {
		t.Fatalf("expected act52 DRPerStack 50%% DR on PHYSICAL (500), got %.2f", got)
	}
	if got := c52.takeTyped(1000, "ARTS", nil, false); math.Abs(got-500) > 1e-6 {
		t.Fatalf("expected act52 DRPerStack 50%% DR on ARTS (500), got %.2f", got)
	}
	if got := c52.takeTyped(1000, "TRUE", nil, false); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected act52 DRPerStack NOT to mitigate TRUE (1000), got %.2f", got)
	}
	if got := c52.takeTyped(1000, "ELEMENT", nil, false); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected act52 DRPerStack NOT to mitigate ELEMENT (1000), got %.2f", got)
	}
}
