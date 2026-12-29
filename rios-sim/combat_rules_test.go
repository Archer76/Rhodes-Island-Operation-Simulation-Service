package main

import (
	"math"
	"slices"
	"testing"

	"rios-sim/timing"
)

func TestChapterSingleHit(t *testing.T) {
	for _, tc := range []struct {
		name string
		hit  func(*operator, *enemy)
		want float64
	}{
		{"Talula blocked", func(op *operator, e *enemy) {
			e.sim = &simCtx{}
			e.blockedBy = op
			setCtxActState(e.sim, mainReunionID, &mainReunionCtxState{Enabled: true})
			setEnemyActState(e, mainReunionID, &mainReunionEnemyState{BossKind: mrBossTalula})
			if !(mainReunionBattleHook{}).OnEnemyAttack(e, op, []*operator{op}, []*enemy{e}, &Verdict{}, 0) {
				t.Error("attack would fall through")
			}
		}, 100},
		{"Act56 death", func(op *operator, e *enemy) {
			e.lastHitBy = op
			e.act56 = &act56EnemyState{kind: act56EnemyDctppr, pprAtkScale: 1.5}
			act56OnEnemyDeath(e, []*operator{op}, 0)
		}, 130},
		{"Act56 splash", func(op *operator, e *enemy) {
			e.act56 = &act56EnemyState{kind: act56EnemyDctapm, apmAtkCountMax: 1, apmAtkScale: 2}
			act56OnEnemyAttackHit(e, op, []*operator{op}, &Verdict{}, 0)
		}, 180},
		{"Act56 witch", func(op *operator, e *enemy) {
			e.act56 = &act56EnemyState{witchDeathrattle: true, witchDozeRadius: 1, witchDeathrattleScale: 1}
			act56OnEnemyDeath(e, []*operator{op}, 0)
		}, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := &operator{hp: 1000, spec: OperatorSpec{MaxHP: 1000, DEF: 20}}
			tc.hit(op, &enemy{hp: 100, spec: SpawnSpec{ATK: 100}})
			if op.hp != 1000-tc.want || op.damageTaken != tc.want {
				t.Fatalf("hp=%v taken=%v want one hit of %v", op.hp, op.damageTaken, tc.want)
			}
		})
	}
}

func TestNormalAttackFrameRoundingAndASPD(t *testing.T) {
	for _, tc := range []struct{ speed, seconds float64 }{{-100, 5}, {10, 5}, {20, 5}, {100, 1}, {600, 1.0 / 6}, {1000, 1.0 / 6}} {
		if got := AttackInterval(1, 100, 0, tc.speed-100); got != tc.seconds {
			t.Errorf("ASPD %v snapshot %v", tc.speed, got)
		}
		if got := timingInterval(&AttackTimingSpec{BaseAttackTime: 1, ASPD: 100}, tc.speed-100); got != tc.seconds {
			t.Errorf("ASPD %v dynamic %v", tc.speed, got)
		}
	}
	if got := timing.AttackInterval(1.05); got != 32.0/30 {
		t.Fatalf("half frame %v", got)
	}
	op := hpSpeedUnit()
	e := &enemy{hp: 1000, position: [2]float64{1, 0}, spec: SpawnSpec{Interval: 1.01, ATK: 50}}
	v := &Verdict{}
	ops, enemies := []*operator{op}, []*enemy{e}
	// 30/1.1 = 27.27 frames. The attack must fire on frame 27.
	for frame := 1; frame <= 27; frame++ {
		if err := operatorsAttackFrame(ops, enemies, float64(frame)/30, &Spec{}, v); err != nil {
			t.Fatal(err)
		}
		if (e.hp == 900) != (frame == 27) {
			t.Fatalf("frame %d hp %v", frame, e.hp)
		}
	}
	e.blockedBy = op
	for frame := 1; frame <= 30; frame++ {
		enemiesAttackFrame(ops, enemies, float64(frame)/30, &Spec{}, v)
		if (e.hits == 1) != (frame == 30) {
			t.Fatalf("enemy frame %d hits %d", frame, e.hits)
		}
	}
	e.dminonAspdDown = 150
	if got := e.interval(); math.Abs(got-5.05) > 1e-9 {
		t.Fatalf("enemy ASPD floor %v", got)
	}
}

func TestPickDistinctBlockAndRemainingRoute(t *testing.T) {
	op := &operator{spec: OperatorSpec{Range: [][2]int{{1, 0}}, BlockCnt: 3}}
	makeFoe := func(total, walked float64) *enemy {
		return &enemy{hp: 100, position: [2]float64{1, 0}, progress: walked, legU: walked, spec: SpawnSpec{Legs: []LegSpec{{Kind: "walk", Length: total}}}}
	}
	long, short, blocked := makeFoe(14, 6), makeFoe(5, 3), makeFoe(3, 2)
	for _, pool := range [][]*enemy{{long, short}, {short, long}} {
		if got := pickTargets(op, pool, 1, 0); !slices.Equal(got, []*enemy{short}) {
			t.Errorf("expected remaining 2 before 8, got %v", got)
		}
	}
	blocked.blockedBy = op
	op.blocking = []*enemy{blocked}
	if got := pickTargets(op, []*enemy{blocked, long, short}, 3, 0); !slices.Equal(got, []*enemy{blocked, short, long}) {
		t.Fatalf("expected blocker plus two distinct targets, got %v", got)
	}
	long.spec.Legs = []LegSpec{{Kind: "walk", Length: 6}, {Kind: "wait", Seconds: 30}, {Kind: "walk", Length: 8}}
	long.legIndex, long.legU = 1, 20
	if long.remainDist() != 8 {
		t.Fatal("wait time counted as distance")
	}
}

func TestArtsResolvesAgainstRES(t *testing.T) {
	for _, def := range []float64{0, 900} {
		for _, res := range []float64{0, 40, 99, 100} {
			arts := resolveDamage(1000, "ARTS", 1, def, res, 0)
			if magic := resolveDamage(1000, "MAGIC", 1, def, res, 0); arts != magic || res == 40 && arts != 600 {
				t.Fatalf("DEF %v RES %v arts %v magic %v", def, res, arts, magic)
			}
		}
	}
	op := &operator{hp: 3000, spec: OperatorSpec{MaxHP: 3000, DEF: 900, RES: 40}}
	if victoriaApplyOpDamage(nil, op, 1000, "ARTS") != 600 || victoriaCh13ApplyOpDamage(nil, op, 1000, "ARTS", 0, &Verdict{}) != 600 || op.hp != 1800 {
		t.Fatalf("Victoria hp=%v", op.hp)
	}
}

func TestChapterTargetPriority(t *testing.T) {
	e := &enemy{}
	late := &operator{hp: 100, deploySeq: 4}
	early := &operator{hp: 100, deploySeq: 1}
	taunt := &operator{hp: 100, deploySeq: 2, trenchTauntDelta: 1}
	asleep := &operator{hp: 100, deploySeq: 5, dozeTimer: 1, trenchTauntDelta: 2}
	hidden := &operator{hp: 100, deploySeq: 6, trenchTauntDelta: 2, blockCamo: NewMechBlockCamoState(&MechBlockCamoConfig{CamouflageRules: []CamouflageRule{{Source: CamoSourcePermanent}}})}
	ops := []*operator{asleep, late, early, taunt, hidden}
	if nearestChapterTarget(e, ops, 3, 0) != taunt {
		t.Fatal("nearest target tie priority")
	}
	if got := chapterTargets(e, ops, 3, 0); !slices.Equal(got, []*operator{taunt, late, early}) {
		t.Fatal("targetability/taunt/deployment priority")
	}
	if reunionPickRangedTarget(e, ops[:3], 3, false) != late || victoriaCh09PickTarget(e, ops[:3], 3) != late {
		t.Fatal("slice order replaced deployment order")
	}
}
