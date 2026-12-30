package main

import (
	"encoding/json"
	"math"
	"testing"
)

func batch2AEnemy(id string, level int, ops ...*operator) (*simCtx, *enemy, *victoriaCtxState) {
	ctx, _ := newCh09TestCtx(ops, nil)
	ctx.spec.Mechanisms = []string{mainReunionID}
	(mainReunionBattleHook{}).OnBattleStart(ctx, ctx.spec)
	cs := &victoriaCtxState{Cfg: mainVictoriaConfig{Enabled: true, Chapter: 9}, OpEffects: map[*operator]*victoriaOpEffect{}}
	setCtxActState(ctx, mainVictoriaID, cs)
	e := newEnemy(SpawnSpec{EnemyID: id, Name: id, Level: level, ATK: 100, HP: 95000, DEF: 50, RES: 10, Interval: 2, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 0}, {1, 0}, {2, 0}, {3, 0}}, Length: 3}}}, 0, [2]float64{}, ctx)
	*ctx.enemies = []*enemy{e}
	return ctx, e, cs
}

func TestBatch2AFrostNovaS(t *testing.T) {
	op := makeCh09TestOp("guard", [2]float64{}, 1000, 0, 0, 1)
	ctx, e, _ := batch2AEnemy(mrBossFrstar2+"_s", 0, op)
	hook := mainReunionBattleHook{}
	st, _ := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if hook.EnemyCanTargetOperator(e, op) || !hook.OnEnemyAttack(e, op, *ctx.ops, *ctx.enemies, ctx.verdict, 0) || op.hp != 1000 {
		t.Fatal("normal attack")
	}
	for i := 1; i <= 48; i++ {
		hook.TickEnemies(ctx, 1, float64(i))
		if e.hp != math.Max(0, 95000-2000*float64(i)) || st.Reborning {
			t.Fatalf("second %d HP %v", i, e.hp)
		}
		if mrHasEvent(ctx.verdict, "main_reunion_ice_burst") != (i >= 16) || mrHasEvent(ctx.verdict, "main_reunion_ice_shield") != (i >= 23) {
			t.Fatalf("skill timing at %d", i)
		}
	}
	if st.IceBurstTimer != 969 || st.IceShieldTimer != 976 {
		t.Fatalf("cooldowns %v %v", st.IceBurstTimer, st.IceShieldTimer)
	}
	_, s, _ := batch2AEnemy(mrBossFrstar2+"_s", 0)
	s.take(s.hp, nil)
	if s.alive() {
		t.Fatal("lethal attack revived S")
	}
	_, normal, _ := batch2AEnemy(mrBossFrstar2, 0)
	normal.take(normal.hp, nil)
	ns, _ := getEnemyActState[mainReunionEnemyState](normal, mainReunionID)
	if !ns.Reborning || ns.RebornRem != 10 || ns.IceBurstTimer != 10.5 || ns.IceShieldTimer != 35 {
		t.Fatal("regular FrostNova lost her timers or revival")
	}
}

func TestBatch2ASinger(t *testing.T) {
	for level, init := range []float64{30, 90} {
		op := makeCh09TestOp("guard", [2]float64{}, 1000, 0, 0, 1)
		ctx, e, _ := batch2AEnemy(mrBossSmephi, level, op)
		cs, _ := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
		cs.SingerStops = [][2]int{{2, 0}, {3, 0}}
		// The last MOVE in main_08-14 is also the route end.
		e.spec.Legs[0].Points = append(e.spec.Legs[0].Points, [2]float64{3, 0})
		hook := mainReunionBattleHook{}
		hook.TickEnemies(ctx, init-.01, init-.01)
		if e.invincible {
			t.Fatal("early blink")
		}
		hook.TickEnemies(ctx, .01, init)
		if !e.invincible || !e.spec.Unblockable || !e.isShiftImmune() || enemySelectableByOperator(e, selAbility) || hook.EnemyCanTargetOperator(e, op) || e.take(200, nil) != 0 {
			t.Fatalf("level %d missing blink protection", level)
		}
		hook.TickEnemies(ctx, 2.41, init+2.41)
		if e.position[0] != 0 || !e.invincible {
			t.Fatal("early arrival")
		}
		hook.TickEnemies(ctx, .01, init+2.42)
		if e.position[0] != 2 || e.progress != 2 || e.legU != 2 || e.invincible || e.isShiftImmune() || !enemySelectableByOperator(e, selAbility) {
			t.Fatalf("arrival %v progress %v", e.position, e.progress)
		}
		cd := []float64{15, 60}[level]
		hook.TickEnemies(ctx, cd-2.43, init+cd-.01)
		if e.invincible {
			t.Fatal("short cooldown")
		}
		hook.TickEnemies(ctx, .01, init+cd)
		if !e.invincible {
			t.Fatal("missed second blink")
		}
		hook.TickEnemies(ctx, 2.42, init+cd+2.42)
		if !e.reachedEnd() || e.position[0] != 3 {
			t.Fatal("duplicate endpoint consumed another cooldown")
		}
	}
}

func TestBatch2APetrifiedRay(t *testing.T) {
	for level := 0; level <= 1; level++ {
		near := makeCh09TestOp("near", [2]float64{1, 0}, 1000, 200, 20, 1)
		far := makeCh09TestOp("far", [2]float64{1.55, 0}, 1000, 200, 20, 1)
		near.spec.ATK, far.spec.ATK = 100, 300
		ctx, e, cs := batch2AEnemy("enemy_1523_mandra", level, near, far)
		hook := mainVictoriaBattleHook{}
		hook.TickEnemies(ctx, 5, 5)
		target := []*operator{near, far}[level]
		if math.Abs(victoriaRayInterval(target, .6)-2) > 1e-9 || hook.OperatorAspdDelta(target) != 0 {
			t.Fatalf("level %d wrong lock or final ASPD", level)
		}
		near.spec.ATK = 500
		hook.TickEnemies(ctx, .99, 5.99)
		if target.hp != 1000 {
			t.Fatal("early hit")
		}
		hook.TickEnemies(ctx, .01, 6)
		if target.hp != 920 {
			t.Fatalf("first hit HP %v", target.hp)
		}
		hook.TickEnemies(ctx, 1, 7)
		if target.hp != 840 {
			t.Fatalf("second hit HP %v", target.hp)
		}
		cell := mrOpCell(target)
		if level == 0 {
			target.retreat()
		} else {
			target.take(10000)
		}
		if !cs.Destroyed[cell] || dispatchActivityValidateOperatorDeploy(ctx, target, cell, 7).RejectReason == "" || victoriaRayInterval(target, .6) != .6 {
			t.Fatalf("tile or cleanup %v", cs.Destroyed)
		}
		if !e.alive() {
			t.Fatal("caster died")
		}
	}
	op := makeCh09TestOp("survivor", [2]float64{}, 2000, 0, 0, 1)
	ctx, _, cs := batch2AEnemy("enemy_1523_mandra", 0, op)
	hook := mainVictoriaBattleHook{}
	hook.TickEnemies(ctx, 5, 5)
	hook.TickEnemies(ctx, 7.1, 12.1)
	if op.hp != 1300 || victoriaRayInterval(op, 1) != 1 || len(cs.Destroyed) != 0 {
		t.Fatal("bad natural channel end")
	}
}

func TestBatch2ASteamKnight(t *testing.T) {
	for _, abort := range []string{"", "exit", "phase", "death"} {
		op := makeCh09TestOp("guard", [2]float64{}, 1000, 25, 0, 1)
		ctx, e, _ := batch2AEnemy("enemy_1533_stmkgt", 0, op)
		hook := mainVictoriaBattleHook{}
		for i := 1; i <= 4; i++ {
			if hook.OnEnemyAttack(e, op, *ctx.ops, *ctx.enemies, ctx.verdict, 0) != (i == 4) {
				t.Fatalf("attack %d", i)
			}
		}
		hook.TickEnemies(ctx, 4.49, 4.49)
		if op.hp != 1000 {
			t.Fatal("early slash")
		}
		switch abort {
		case "exit":
			op.retreat()
			op.hp = 1000
			op.retreated = false
			op.deploySeq++
		case "phase":
			e.take(e.hp, nil)
		case "death":
			e.hp = 0
		}
		hook.TickEnemies(ctx, .01, 4.5)
		if abort == "" && op.hp != 700 || abort != "" && op.hp != 1000 {
			t.Fatalf("abort %q HP %v", abort, op.hp)
		}
	}
}

func TestBatch2AGargoyles(t *testing.T) {
	for _, id := range []string{"enemy_1172_dugago", "enemy_1172_dugago_2"} {
		t.Run(id, func(t *testing.T) {
			op := makeCh09TestOp("guard", [2]float64{1, 0}, 1000, 200, 20, 1)
			ctx, e, _ := batch2AEnemy(id, 0, op)
			hook := mainVictoriaBattleHook{}
			e.hp = 1
			e.take(10, nil)
			hook.TickEnemies(ctx, 9.99, 9.99)
			if e.hp != e.spec.HP || e.def() != 850 || e.res() != 40 || !hook.CustomEnemyMove(e, 1) || hook.EnemyCanTargetOperator(e, op) || e.spec.IsFlying {
				t.Fatalf("stone HP %v DEF %v RES %v", e.hp, e.def(), e.res())
			}
			hook.TickEnemies(ctx, .01, 10)
			if !e.spec.IsFlying || !e.spec.Unblockable || e.def() != 50 || e.res() != 10 || e.spec.DamageType != "MAGIC" || enemyTarget(e, *ctx.ops, true) != op {
				t.Fatal("flight transition")
			}
			resolveEnemyAttackHits(e, op, *ctx.ops, *ctx.enemies, -1, 1, e.spec.DamageType, 0, 10, ctx.verdict)
			if op.hp != 920 {
				t.Fatalf("ranged hit HP %v", op.hp)
			}
			op.spec.CharID = "token_10005_mgllan_drone1"
			if enemyTarget(e, *ctx.ops, true) != nil {
				t.Fatal("targeted drone")
			}
			e.take(e.hp, nil)
			if e.alive() {
				t.Fatal("revived twice")
			}
			ctx, e, cs := batch2AEnemy(id, 0)
			victoriaTriggerPillarTopple(ctx, cs, &victoriaPillarState{Cell: [2]int{-1, 0}, Dir: [2]int{1, 0}}, 0)
			if e.alive() {
				t.Fatal("survived pillar")
			}
		})
	}
}

func TestBatch2APurifyingFlame(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{{"zero", true}, {"high", false}, {"friendly obstacle", true}, {"enemy obstacle", true}, {"outside", false}, {"air", false}, {"blocked", true}} {
		t.Run(tc.name, func(t *testing.T) {
			op := makeCh09TestOp("target", [2]float64{.5, .5}, 1000, 0, 0, 0)
			ctx, e, cs := batch2AEnemy(victoriaCh09Dufrbl, 0, op)
			switch tc.name {
			case "high":
				cs.Cfg.HighGroundCells = [][2]int{mrOpCell(op)}
				op.spec.BlockCnt = 1
			case "friendly obstacle":
				op.spec.CharID = "trap_001_crate"
				cs.Cfg.HighGroundCells = [][2]int{mrOpCell(op)}
			case "enemy obstacle":
				op.cell = [2]float64{1, 0}
				*ctx.enemies = append(*ctx.enemies, newEnemy(SpawnSpec{EnemyID: "trap_001_crate", HP: 300}, 1, [2]float64{}, ctx))
			case "outside":
				op.cell[0] = .51
			case "air":
				op.spec.CharID = "token_10005_mgllan_drone1"
			case "blocked":
				op.cell[0] = .8
				e.blockedBy = op
			}
			(victoriaCh09BattleHook{}).TickEnemies(ctx, .1, .1)
			if e.alive() == tc.want {
				t.Fatal("incorrect trigger")
			}
			if tc.want && (op.element == nil || math.Abs(op.element.max-op.element.ep[elemFire]-99.3) > 1e-6 || math.Abs(op.hp-900.7) > 1e-6) {
				t.Fatalf("missing weakened burn HP %v", op.hp)
			}
		})
	}
}

func TestBatch2AProductionFrostNova(t *testing.T) {
	roster, _ := json.Marshal(writeTempRoster(t, `[{"charId":"char_284_spot","name":"斑点","elite":0,"level":1,"potential":1,"trust":0,"mainSkillLvl":1}]`))
	built, err := BuildSpecFull("main_06-15", "", BuildSpecQuery{Plan: json.RawMessage(`{"stage":"main_06-15","deploys":[{"operator":"斑点","position":[3,3],"direction":"Right","time":24}]}`), Roster: roster, AllowDevices: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	v, err := runSim(&spec)
	if err != nil {
		t.Fatal(err)
	}
	// The unblocked tutorial route ends before self-drain can exhaust 95k HP.
	if mrHasEvent(v, "main_reunion_frstar2_reborn") || mrCountEvents(v, "main_reunion_ice_burst") != 1 || mrCountEvents(v, "main_reunion_ice_shield") != 1 {
		t.Fatalf("kills %d events %v", v.Kills, v.Events)
	}
	for _, event := range v.Events {
		if event.Kind == "main_reunion_ice_burst" && math.Abs(event.T-16) > .034 || event.Kind == "main_reunion_ice_shield" && math.Abs(event.T-23) > .034 {
			t.Fatalf("unexpected cast %+v", event)
		}
	}
}
