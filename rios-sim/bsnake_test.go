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
	if civ.hp != 3500 || op.hp != 1500 {
		t.Fatalf("hp=%g / %g", civ.hp, op.hp)
	}
	cs.snakeWall(ctx, nil, 1500)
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
