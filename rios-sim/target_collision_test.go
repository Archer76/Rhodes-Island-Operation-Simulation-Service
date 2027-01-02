package main

import (
	"math"
	"testing"
)

func collisionPair() (*operator, *enemy) {
	o := &operator{hp: 1000, spec: OperatorSpec{MaxHP: 1000, ATK: 100, AttackInterval: 1, Range: [][2]int{{1, 0}}, BlockCnt: 1}}
	e := &enemy{hp: 1000, haste: 1, position: [2]float64{2.01, 0}, spec: SpawnSpec{MoveSpeed: 1, HP: 1000, ATK: 10, Interval: 1, ApplyWay: "RANGED", AttackRange: 1, Legs: []LegSpec{{Kind: "walk", Length: 2.01, Points: [][2]float64{{2.01, 0}, {0, 0}}}}}}
	return o, e
}
func TestCollisionRangeWalk(t *testing.T) {
	o, e := collisionPair()
	var seen [6]int
	frame := 0
	o.sim = &simCtx{frame: &frame}
	for f := 1; f <= 60; f++ {
		advance(e, gameLogicDT, 1, 1)
		frame = f
		x := e.position[0]
		if math.Abs(x-(2.01-float64(f)/30)) > 1e-12 {
			t.Fatalf("frame %d x=%v", f, x)
		}
		if f <= 3 {
			t.Logf("frame %d x=%.7f", f, x)
		}
		updateBlocking([]*operator{o}, []*enemy{e})
		for i, b := range []bool{math.Abs(x-1) <= .6, len(pickTargets(o, []*enemy{e}, 1, 0)) > 0, x <= 1.25, enemyTarget(e, []*operator{o}, true) == o, e.blockedBy == o, enemyTarget(e, []*operator{o}, false) == o} {
			if b && seen[i] == 0 {
				seen[i] = f
				t.Logf("first %s frame=%d x=%.6f", []string{"op-circle-reference", "pickTargets", "enemy-circle-reference", "enemyTarget", "block", "melee"}[i], f, x)
			}
		}
		if e.blockedBy != nil {
			break
		}
	}
	if seen != [6]int{13, 13, 23, 23, 40, 40} {
		t.Error(seen)
	}
}
func TestCollisionRangeBoundary(t *testing.T) {
	o, e := collisionPair()
	for _, x := range []float64{.39999, .4, .5, 1.5, 1.6, 1.60001} {
		e.position[0] = x
		seen := len(pickTargets(o, []*enemy{e}, 1, 0)) == 1
		t.Log(x, seen)
		if seen != (x >= .4 && x <= 1.6) {
			t.Error(x)
		}
	}
	o.spec.Range = [][2]int{{2, 0}}
	e.position[0] = 1.5
	if len(pickTargets(o, []*enemy{e}, 1, 0)) != 1 {
		t.Error("even cell")
	}
	e.position = [2]float64{1, 0}
	e.hitboxHalfW = .8
	e.hitboxHalfH = .8
	a, b := len(pickTargets(o, []*enemy{e}, 1, 0)), len(inRangeOf(o, []*enemy{e}))
	t.Log("wide target pickTargets/inRangeOf", a, b)
	if a != 1 || b != 1 {
		t.Error(a, b)
	}
}
func TestCollisionRangeExit(t *testing.T) {
	o, e := collisionPair()
	e.position = [2]float64{1.01, 0}
	e.spec.Legs[0].Points = [][2]float64{{1.01, 0}, {3.02, 0}}
	var lost, ref int
	for f := 1; f <= 21; f++ {
		advance(e, gameLogicDT, 1, 1)
		if lost == 0 && len(pickTargets(o, []*enemy{e}, 1, 0)) == 0 {
			lost = f
		}
		if ref == 0 && e.position[0] > 1.6 {
			ref = f
		}
	}
	t.Log("op exit measured/reference", lost, ref)
	if lost != 18 || ref != 18 {
		t.Error(lost, ref)
	}
}
func TestCollisionRangePriority(t *testing.T) {
	o, e := collisionPair()
	o2, e2 := collisionPair()
	o.deploySeq = 1
	o2.deploySeq = 2
	o2.cell = [2]float64{1, 1}
	e.spec.AttackRange = 2
	e.position = [2]float64{1, 0}
	e2.position = e.position
	e2.legU = 1
	if enemyTarget(e, []*operator{o, o2}, true) != o2 {
		t.Error("last deploy")
	}
	o.trenchTauntDelta = 1
	if enemyTarget(e, []*operator{o, o2}, true) != o {
		t.Error("op taunt")
	}
	e.blockedBy = o2
	if enemyTarget(e, []*operator{o, o2}, true) != o2 {
		t.Error("blocker")
	}
	es := []*enemy{e, e2}
	if pickTargets(o, es, 1, 0)[0] != e2 {
		t.Error("remaining distance")
	}
	e.spec.TauntLevel = 1
	if pickTargets(o, es, 1, 0)[0] != e {
		t.Error("enemy taunt")
	}
	o.blocking = []*enemy{e2}
	if pickTargets(o, es, 1, 0)[0] != e2 {
		t.Error("blocked enemy")
	}
}

func TestCollisionRangeCorner(t *testing.T) {
	o, e := collisionPair()
	for _, tc := range []struct {
		x, y float64
		want bool
	}{
		{1.57, .57, true}, {1.58, .58, false}, {1.6, .5, true}, {1.60001, 0, false},
	} {
		e.position = [2]float64{tc.x, tc.y}
		if (len(pickTargets(o, []*enemy{e}, 1, 0)) == 1) != tc.want || (len(inRangeOf(o, []*enemy{e})) == 1) != tc.want {
			t.Errorf("corner %+v", tc)
		}
	}
}

func TestCollisionRangeBlockScans(t *testing.T) {
	o, far := collisionPair()
	_, near := collisionPair()
	f := 5
	o.sim = &simCtx{frame: &f}
	ops, es := []*operator{o}, []*enemy{far, near}
	far.position[0] = .70711
	updateBlocking(ops, es)
	if far.blockedBy != nil {
		t.Fatal("outside ground radius")
	}
	far.position[0] = .70709
	near.position[0] = .3
	for f = 6; f <= 8; f++ {
		updateBlocking(ops, es)
		if far.blockedBy != nil || (near.blockedBy == o) != (f == 8) {
			t.Fatalf("nearest capture at frame %d", f)
		}
	}
	o.stunTimer = 1
	updateBlocking(ops, es)
	if near.blockedBy != nil {
		t.Fatal("stun must release between scans")
	}
	o.stunTimer = 0
	near.position[0] = 1
	f = 11
	updateBlocking(ops, es)
	if far.blockedBy != o {
		t.Fatal("inside ground radius")
	}
}

func TestCollisionRangePreferences(t *testing.T) {
	o, a := collisionPair()
	_, b := collisionPair()
	a.position[0] = 1
	b.position = a.position
	a.spec.TauntLevel = 1
	es := []*enemy{a, b}
	check := func(label string, want *enemy) {
		t.Helper()
		got := pickTargets(o, es, 1, 0)
		if len(got) != 1 || got[0] != want {
			t.Errorf("wrong target for %s", label)
		}
	}
	o.spec.AirPriority = true
	b.spec.IsFlying = true
	check("air", b)
	b.spec.IsFlying = false
	check("no air", a)
	o.spec.PreferHighestDef = true
	b.spec.DEF = 10
	check("defense", b)
	a.spec.DEF = 10
	check("equal defense", a)
	o.spec.PreferHeaviest = true
	b.spec.Weight = 2
	check("weight", b)
	o.spec.PreferHeaviest = false
	o.spec.RangedPosition = true
	o.blocking = []*enemy{b}
	b.blockedBy = o
	check("ranged operator", a)
}

func TestCollisionRangeProduction(t *testing.T) {
	s := batch2Spec(t, "main_01-07")
	s.MaxTime = 3
	batch2Op(s, [2]int{1, 1}, 10000, 20000)
	s.Operators[0].BlockCnt = 0
	for _, tc := range []struct {
		x     float64
		kills int
	}{{1.59, 1}, {1.61, 0}} {
		s.Spawns = []SpawnSpec{batch2Static("enemy_test", tc.x, 1)}
		if v := batch2Run(t, s); v.Kills != tc.kills {
			t.Fatalf("x=%v kills=%d want %d", tc.x, v.Kills, tc.kills)
		}
	}
}

func TestCollisionRangeWindupLock(t *testing.T) {
	for _, dead := range []bool{false, true} {
		o, a := collisionPair()
		_, b := collisionPair()
		f := 0
		o.spec.CharID = "guard"
		o.attackTimer = 1
		o.sim = &simCtx{frame: &f, animations: animationIndex{"guard": {Events: []int{2}, Duration: 15}}}
		a.position[0] = 1.59
		es := []*enemy{a, b}
		for f = 0; f <= 3; f++ {
			if f == 1 {
				a.position[0] = 2
				if dead {
					a.hp = 0
				}
				b.position[0] = 1
				b.spec.TauntLevel = 2
			}
			if err := operatorsAttackFrame([]*operator{o}, es, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
				t.Fatal(err)
			}
			if !dead && ((a.hp < 1000) != (f >= 2) || b.hp != 1000) || dead && (b.hp < 1000) != (f >= 3) {
				t.Fatalf("dead=%t frame=%d hp=%v/%v", dead, f, a.hp, b.hp)
			}
		}
	}
}

func TestBlockOffsetSamples(t *testing.T) {
	for _, x := range []float64{0, .00001, .25, .5, .65} {
		o, e := collisionPair()
		e.sim = &simCtx{spec: &Spec{BlockOffsetProgress: []float64{.25, 1}}}
		e.position = [2]float64{x, 0}
		updateBlocking([]*operator{o}, []*enemy{e})
		if (e.offsetPath != nil) != (x == .25) {
			t.Fatalf("x=%v activation", x)
		}
		for _, p := range e.sim.spec.BlockOffsetProgress {
			e.stepBlockOffset()
			want := x
			if x == .25 {
				want += p * .25
			}
			if e.position[0] != want {
				t.Fatalf("x=%v got %v want %v", x, e.position, want)
			}
		}
		if x == .25 {
			releaseEnemyBlock(e)
			e.stepBlockOffset()
			if e.offsetPath != nil || math.Abs(e.legU-1.51) > 1e-8 {
				t.Fatalf("reconnect u=%v", e.legU)
			}
		}
	}
	for _, bad := range [][]float64{{.2}, {.5, .4, 1}, {-1, 1}, {math.NaN(), 1}} {
		if validateBlockOffset(bad) == nil {
			t.Fatal(bad)
		}
	}
}

func TestBlockOffsetProduction(t *testing.T) {
	s := batch2Spec(t, "main_01-07")
	s.MaxTime = 3
	batch2Op(s, [2]int{1, 1}, 10000, 0)
	shooter := s.Operators[0]
	shooter.CharID = "char_test_shooter"
	shooter.Cell = [2]int{3, 1}
	shooter.Range = [][2]int{{2, 1}}
	shooter.ATK = 20000
	shooter.BlockCnt = 0
	s.Operators = append(s.Operators, shooter)
	s.Deploys = append(s.Deploys, DeploySpec{Index: 1, CharID: shooter.CharID})
	s.Spawns = []SpawnSpec{batch2Static("enemy_test", 1.2, 1)}
	if v := batch2Run(t, s); v.Kills != 0 {
		t.Fatal("target already in range")
	}
	s.BlockOffsetProgress = []float64{.25, .75, 1}
	if v := batch2Run(t, s); v.Kills != 1 {
		t.Fatalf("offset failed: %+v", v.Events)
	}
}
