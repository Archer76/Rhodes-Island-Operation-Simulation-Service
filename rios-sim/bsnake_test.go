package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestBlackSnakeH84Spec(t *testing.T) {
	out, err := BuildSpecFull("H8-4", "", BuildSpecQuery{AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err = json.Unmarshal(mustJSON(out.Spec), &spec); err != nil {
		t.Fatal(err)
	}
	var cfg mainReunionMechConfig
	if err = json.Unmarshal(spec.MechConfig[mainReunionID], &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.FlameGroups) != 7 || len(cfg.Traps) != 0 {
		t.Fatalf("groups=%d traps=%v", len(cfg.FlameGroups), cfg.Traps)
	}
	for _, group := range cfg.FlameGroups {
		if len(group) != 5 {
			t.Fatal(group)
		}
	}
	if cfg.FlameGroups[0][0] != ([2]int{2, 2}) {
		t.Fatal(cfg.FlameGroups[0])
	}
	var waves [3]int
	var boss SpawnSpec
	for _, sp := range spec.Spawns {
		if sp.EnemyID == mrBossBsnake {
			boss = sp
		}
		if isCivilianID(sp.EnemyID) {
			waves[sp.BlackSnakeWave]++
		}
	}
	if waves != ([3]int{4, 4, 4}) || boss.Time != 141 || len(boss.Legs) != 3 || boss.Legs[1].Kind != "wait" || boss.Legs[1].Seconds != 20 {
		t.Fatalf("waves=%v time=%g legs=%v", waves, boss.Time, boss.Legs)
	}
	hydrateEnemyWeightAndImmunities(&boss)
	if !boss.Immunities["frozenImmune"] {
		t.Fatal("missing freeze immunity")
	}
	spec.Spawns = []SpawnSpec{boss}
	v, err := runSim(&spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.LeakPaths) != 1 || mrHasEvent(v, "main_reunion_flame_pulse") {
		t.Fatalf("wrong unopposed P1: %v", v.LeakEvents)
	}
	visits := v.LeakPaths[0].Visits
	if len(visits) < 3 || math.Abs(visits[2].At-visits[1].At-24) > 0.04 {
		t.Fatal(visits)
	}
}
func TestBlackSnakeTransition(t *testing.T) {
	now := 0.
	ops := []*operator{}
	enemies := []*enemy{}
	ctx := &simCtx{time: &now, ops: &ops, enemies: &enemies, verdict: &Verdict{}}
	cs := &mainReunionCtxState{Enabled: true, MapH: 8}
	setCtxActState(ctx, mainReunionID, cs)
	e := &enemy{spec: SpawnSpec{EnemyID: mrBossBsnake, HP: 60000, ATK: 1000, Immunities: map[string]bool{"frozenImmune": true}}, hp: 60000, sim: ctx}
	enemies = append(enemies, e)
	hook := mainReunionBattleHook{}
	hook.OnEnemyInit(e)
	ctx.SetEnemyFrozen(0, true)
	e.applyFreeze(8, true)
	if e.frozen() {
		t.Fatal("immune boss frozen")
	}
	for phase := 1; phase <= 2; phase++ {
		start := now
		if hook.FilterEnemyDamage(e, e.hp, nil) != 0 || !e.routePaused || !e.spec.Unblockable || e.offMap {
			t.Fatal("lethal interception")
		}
		for frame := 0; frame <= 990; frame++ {
			now = start + float64(frame)/30
			hook.TickEnemies(ctx, 1./30, now)
			absent := frame >= 150 && frame < 990
			if e.offMap != absent || (len(ctx.operatorEnemies()) == 0) != absent {
				t.Fatalf("phase %d frame %d offMap=%t", phase, frame, e.offMap)
			}
			if frame < 990 && (!hook.CustomEnemyMove(e, 1./30) || hook.EnemyCanTargetOperator(e, nil) || !e.invincible) {
				t.Fatal("transition allowed action")
			}
		}
		if mrCountEvents(ctx.verdict, "main_reunion_bsnake_screen_wave") != 10*phase {
			t.Fatal("wrong wave count")
		}
		if phase == 1 {
			if e.hp != 90000 || e.atk() != 1500 || e.invincibleUntil != 48 || e.routePaused || e.spec.Unblockable {
				t.Fatalf("return hp=%g atk=%g until=%g", e.hp, e.atk(), e.invincibleUntil)
			}
			if e.take(100, nil) != 0 {
				t.Fatal("return immunity")
			}
			now = 48
			if e.take(100, nil) != 100 {
				t.Fatal("return immunity expired late")
			}
		}
	}
	if e.alive() || len(ctx.blackSnakeReleases) != 2 {
		t.Fatal("final exit")
	}
}
func TestBlackSnakeFirstCollision(t *testing.T) {
	cs := &mainReunionCtxState{MapH: 8}
	civ := &enemy{hp: 3500, civilian: true, position: [2]float64{12, 2}}
	enemies := []*enemy{civ}
	ctx := &simCtx{enemies: &enemies, time: new(float64)}
	op := &operator{hp: 3000, cell: [2]float64{7, 2}}
	cs.snakeWall(ctx, []*operator{op}, 1500)
	if op.hp != 3000 || civ.hp != 3500 {
		t.Fatal("fireball hit on launch")
	}
	tickEnemyShots(t, ctx, []*operator{op}, enemies, 3.2, 3.2, nil)
	if civ.hp != 3500 || op.hp != 1500 {
		t.Fatalf("hp=%g / %g", civ.hp, op.hp)
	}
	cs.snakeWall(ctx, nil, 1500)
	tickEnemyShots(t, ctx, nil, enemies, 5.2, 8.4, nil)
	if civ.hp != 2000 {
		t.Fatal(civ.hp)
	}
	if starsOf(&Verdict{Won: true, CivilianLosses: []CivilianLoss{{}}}) != 2 {
		t.Fatal("escort loss counted as 3 stars")
	}
}

func TestBlackSnakeStageDroneCanTargetCivilianAlone(t *testing.T) {
	ctx := &simCtx{}
	drone := &enemy{hp: 100, sim: ctx, spec: SpawnSpec{AttackRange: 2, ATK: 1000}, act55: &act55EnemyState{kind: act55EnemyEmppnt}}
	civ := &enemy{hp: 3500, spec: SpawnSpec{EnemyID: act55EnemyUpeopl}, position: [2]float64{1, 0}}
	if !act55OnEnemyAttack(drone, nil, nil, []*enemy{drone, civ}, nil, 0) {
		t.Fatal("no strike")
	}
	strikes := ctx.act55State.empStrikes
	if len(strikes) != 1 || strikes[0].Pos != civ.position || strikes[0].Delay != 3 {
		t.Fatal(strikes)
	}
	civ.offMap = true
	if act55OnEnemyAttack(drone, nil, nil, []*enemy{drone, civ}, nil, 0) {
		t.Fatal("strike with no target")
	}
}

func TestBlackSnakeFireballLogosS3SlowAndClear(t *testing.T) {
	now := 10.0
	verdict := &Verdict{}
	s3Cells := [][2]int{{4, 1}, {5, 1}, {6, 1}, {4, 2}, {5, 2}, {6, 2}}
	logos := &operator{
		spec: OperatorSpec{
			CharID: logosCharID,
			Name:   "逻各斯",
			MaxHP:  2000,
			Range:  s3Cells,
			LogosSource: &LogosSourceSpec{
				Slot:               3,
				SkillRangeAbsCells: s3Cells,
			},
		},
		hp:          2000,
		cell:        [2]float64{5, 0},
		skillActive: true,
		logosState: &LogosBattleState{
			Config: &LogosRuntimeConfig{
				Slot:                  3,
				S3ProjectileMoveScale: 0.05,
			},
			S3WasActive: true,
		},
	}

	// Row 1: covered by Logos S3, civilian at [12, 1]
	// Row 5: NOT covered by Logos S3, civilian at [12, 5]
	// Row 2: front blocker at [2, 2] BEFORE Logos S3 ([4..6, 2]), civilian at [12, 2]
	civCovered := &enemy{hp: 3500, civilian: true, position: [2]float64{12, 1}, spec: SpawnSpec{Name: "平民上"}}
	civUncovered := &enemy{hp: 3500, civilian: true, position: [2]float64{12, 5}, spec: SpawnSpec{Name: "平民下"}}
	civBlocked := &enemy{hp: 3500, civilian: true, position: [2]float64{12, 2}, spec: SpawnSpec{Name: "平民中"}}
	frontOp := &operator{hp: 4000, cell: [2]float64{2, 2}, spec: OperatorSpec{Name: "卡尔顿"}}

	ops := []*operator{logos, frontOp}
	enemies := []*enemy{civCovered, civUncovered, civBlocked}
	ctx := &simCtx{time: &now, ops: &ops, enemies: &enemies, verdict: verdict}
	cs := &mainReunionCtxState{Enabled: true, MapW: 13, MapH: 7}
	setCtxActState(ctx, mainReunionID, cs)

	// Fire a full-screen wall from x=-1
	cs.snakeWall(ctx, ops, 1500)

	logos.sim = ctx
	if len(ctx.enemyProjectiles.Projectiles) != cs.MapH || civUncovered.hp != 3500 || frontOp.hp != 4000 {
		t.Fatal("all rows must launch before any impacts")
	}
	advance := func() {
		now += gameLogicDT
		logosTick(ops, enemies, gameLogicDT, now, verdict)
		tickEnemyShots(t, ctx, ops, enemies, gameLogicDT, now, verdict)
	}
	covered := ctx.enemyProjectiles.Projectiles[1]
	// Advance 2.5s: at real client speed 2.5 cells/s, fireball reaches x=3.5 at 1.8s
	// and stalls at 0.05x speed (0.125 cells/s) inside Logos S3 [4..6, 1].
	for i := 0; i < 75; i++ {
		advance()
	}
	if frontOp.hp != 2500 || civBlocked.hp != 3500 || civCovered.hp != 3500 || civUncovered.hp != 3500 {
		t.Fatal("unexpected collision before 2.5 s")
	}
	posX := covered.Pos[0]
	if posX < 3.5 || posX > 6.5 {
		t.Fatalf("expected stalled fireball inside S3 range [4..6], got x=%.2f", posX)
	}

	// End Logos S3: stalled fireball inside range is cleared (0 damage to civCovered).
	logos.skillActive = false
	advance()
	for i := 0; i < 90; i++ {
		advance()
	}
	if civUncovered.hp != 2000 || civCovered.hp != 3500 || civBlocked.hp != 3500 {
		t.Fatal("wrong fireball intercepted")
	}
	if !mrHasEvent(verdict, "logos_s3_projectile_clear") {
		t.Fatal("expected logos_s3_projectile_clear event")
	}

	ctx.enemyProjectiles.Clear() // isolate the next volley from empty rows
	// 4. Negative control: fireball that exits S3 range before S3 ends survives and hits civCovered.
	logos.skillActive = true
	logos.logosState.S3WasActive = true
	cs.snakeRay(ctx, ops, [2]int{-1, 1}, [2]int{1, 0}, 1500, false)
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("expected 1 projectile spawned, got %d", len(ctx.enemyProjectiles.Projectiles))
	}
	// Advance until it passes x=7 (outside S3 cells [4..6, 1]; at 2.5*0.05=0.125 cells/s,
	// crossing 3 cells takes ~24s -> ~720 frames), then end S3.
	for i := 0; i < 1000 && len(ctx.enemyProjectiles.Projectiles) > 0 && ctx.enemyProjectiles.Projectiles[0].Pos[0] < 7.5; i++ {
		advance()
	}
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("expected projectile still flying past S3 range, got %d", len(ctx.enemyProjectiles.Projectiles))
	}
	logos.skillActive = false
	for i := 0; i < 90 && len(ctx.enemyProjectiles.Projectiles) > 0; i++ {
		advance()
	}
	if civCovered.hp != 2000 {
		t.Fatalf("expected out-of-range fireball to resume full speed and hit civilian, got hp=%g", civCovered.hp)
	}
}

func TestBlackSnakeH84LogosS3ProductionClear(t *testing.T) {
	plan := json.RawMessage(`{
		"stage":"H8-4",
		"deploys":[
			{"operator":"逻各斯","position":[6,1],"direction":"Down","elite":2,"level":90,"skill":3,"skill_level":10,"mastery":3,"potential":1,"trust":100,"auto_skill":false}
		],
		"skills":[
			{"operator":"逻各斯","slot":3,"time":20.0}
		]
	}`)
	out, err := BuildSpecFull("H8-4", "", BuildSpecQuery{
		Plan:         plan,
		AllowDevices: true,
		AllowSkills:  true,
		MaxTime:      60,
	})
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err := json.Unmarshal(mustJSON(out.Spec), &spec); err != nil {
		t.Fatal(err)
	}
	// Keep only the first-wave civilians and one low-HP Black Snake that Logos immediately pushes into ScreenAttack.
	var kept []SpawnSpec
	for _, sp := range spec.Spawns {
		if isCivilianID(sp.EnemyID) && sp.BlackSnakeWave == 0 {
			sp.Time = 1.0
			kept = append(kept, sp)
		} else if sp.EnemyID == mrBossBsnake {
			sp.Time = 14.0
			sp.HP = 100 // Logos immediately triggers P1->P2 5s reborn (~14.5s) + 28s ScreenAttack (~19.5s..47.5s)
			sp.MoveSpeed = 0.01
			sp.Legs = []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 2}, {6, 3}}, Length: 1}}
			kept = append(kept, sp)
		}
	}
	spec.Spawns = kept
	spec.MaxTime = 70
	spec.Life = 10 // Keep battle running past uncovered bottom-row civilian losses so Logos S3 finishes its full 30s duration.
	// Ensure Logos deploys cleanly at t=0 and has full SP ready at t=20s.
	spec.CostInit = 99
	spec.Operators[0].Skill.InitSP = spec.Operators[0].Skill.SPCost
	v, err := runSim(&spec)
	if err != nil {
		t.Fatal(err)
	}
	spawns := mrCountEvents(v, "logos_s3_projectile_spawn")
	clears := mrCountEvents(v, "logos_s3_projectile_clear")
	if spawns < 20 || clears == 0 {
		t.Fatalf("expected production H8-4 Logos S3 to intercept & clear Black Snake fireballs: spawns=%d clears=%d screen_waves=%d",
			spawns, clears, mrCountEvents(v, "main_reunion_bsnake_screen_wave"))
	}
	// Top-row civilians (y=1,2) covered by Logos S3 [6,1] Down must be delayed
	// significantly compared to uncovered bottom-row civilians (y=5,6), and
	// projectiles still inside the S3 field when S3 ends must be cleared.
	earliestTop, earliestBottom := 1e9, 1e9
	for _, cl := range v.CivilianLosses {
		if cl.Cell[1] == 1 || cl.Cell[1] == 2 {
			if cl.Time < earliestTop {
				earliestTop = cl.Time
			}
		} else if cl.Cell[1] == 5 || cl.Cell[1] == 6 {
			if cl.Time < earliestBottom {
				earliestBottom = cl.Time
			}
		}
	}
	if earliestTop < earliestBottom+8.0 {
		t.Fatalf("expected Logos S3 to delay covered top-row fireball impacts by >=8s: top=%.2fs bottom=%.2fs losses=%+v",
			earliestTop, earliestBottom, v.CivilianLosses)
	}
	t.Logf("H8-4 production Logos S3: spawns=%d clears=%d screen_waves=%d top=%.2fs bottom=%.2fs",
		spawns, clears, mrCountEvents(v, "main_reunion_bsnake_screen_wave"), earliestTop, earliestBottom)
}

func TestBlackSnakeDroneRangeAndImpact(t *testing.T) {
	op := &operator{hp: 2000, cell: [2]float64{2.25, 0}}
	civ := &enemy{hp: 500, civilian: true, spec: SpawnSpec{EnemyID: act55EnemyUpeopl}, act55: &act55EnemyState{kind: act55EnemyUpeopl}, position: [2]float64{2.1, 0}}
	ops, enemies := []*operator{op}, []*enemy{civ}
	ctx := &simCtx{ops: &ops, enemies: &enemies, verdict: &Verdict{}}
	drone := &enemy{hp: 100, sim: ctx, spec: SpawnSpec{ATK: 1000, AttackRange: 2}, act55: &act55EnemyState{kind: act55EnemyEmppnt}}
	if pos, ok := act55EmpPickTarget(drone, ops, enemies); !ok || pos != civ.position {
		t.Fatal("civilian should win equal taunt at edge", pos)
	}
	civ.position[0] += 0.001
	if pos, ok := act55EmpPickTarget(drone, ops, enemies); !ok || pos != op.cell {
		t.Fatal("operator at edge", pos)
	}
	op.cell[0] += 0.001
	if _, ok := act55EmpPickTarget(drone, ops, enemies); ok {
		t.Fatal("both beyond range")
	}
	civ.position[0] = 2
	if !act55OnEnemyAttack(drone, nil, ops, enemies, nil, 0) {
		t.Fatal("no strike")
	}
	drone.hp = 0
	for f := 1; f < 90; f++ {
		ctx.tickAct55Enemies(gameLogicDT, float64(f)/30)
	}
	if !civ.alive() || op.hp != 2000 {
		t.Fatal("early impact")
	}
	ctx.tickAct55Enemies(gameLogicDT, 3)
	if civ.alive() || op.hp != 1000 {
		t.Fatalf("impact hp=%g/%g", civ.hp, op.hp)
	}
	life := 2
	act55OnEnemyDeath(civ, ctx, &life, 3)
	if life != 1 || ctx.verdict.CivilianLosses[0].LastHit != act55EnemyEmppnt {
		t.Fatal(ctx.verdict.CivilianLosses)
	}
}

func TestBlackSnakeExplodeSequence(t *testing.T) {
	for _, hp := range []float64{500, 1500} {
		cs := &mainReunionCtxState{}
		src := &operator{hp: hp}
		adj := &operator{hp: 2000, cell: [2]float64{1, 0}}
		cs.applyDragonFire(src)
		st := &mainReunionEnemyState{Phase: 1, IgniteTimer: 19}
		cs.tickBsnake(&simCtx{}, &enemy{spec: SpawnSpec{ATK: 1000}}, st, []*operator{src, adj}, gameLogicDT, 0)
		wantHP := 2000.0
		if hp > 1000 {
			wantHP = 1000
		}
		if cs.hasDragonFire(src) || cs.hasDragonFire(adj) != (hp > 1000) || adj.hp != wantHP {
			t.Fatalf("hp=%g adj=%g fire=%v", hp, adj.hp, cs.hasDragonFire(adj))
		}
	}
}
