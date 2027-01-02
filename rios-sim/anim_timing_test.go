package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func setTestAnimation(t *testing.T, normal string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "timing.json")
	if err := os.WriteFile(path, []byte(`{"schema":1,"fps":30,"normal":{`+normal+`}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RIOS_ANIM_TIMING", path)
}

func TestAnimTimingProduction(t *testing.T) {
	t.Setenv("RIOS_ANIM_TIMING", "")
	s := batch2Spec(t, "main_01-07")
	s.MaxTime = 5
	s.Spawns = []SpawnSpec{batch2Static("enemy_test", 1, 1)}
	batch2Op(s, [2]int{1, 1}, 10000, 20000)
	before := batch2Run(t, s)
	setTestAnimation(t, `"char_test_guard":{"on_attack":[11],"duration":30}`)
	after := batch2Run(t, s)
	if before.Kills != 1 || after.Kills != 1 || math.Abs(after.Elapsed-11.0/30) > 1e-8 {
		t.Fatalf("kills %d/%d time %v/%v", before.Kills, after.Kills, before.Elapsed, after.Elapsed)
	}
	setTestAnimation(t, `"other":{"on_attack":[11],"duration":30}`)
	if batch2Run(t, s).Elapsed != before.Elapsed {
		t.Fatal("unknown ID affected combat")
	}
	setTestAnimation(t, `"char_test_guard":{"on_attack":[31],"duration":30}`)
	if _, err := runSim(s); err == nil {
		t.Fatal("invalid event accepted")
	}
}

func TestAnimTimingFrameLoop(t *testing.T) {
	f := 0
	ctx := &simCtx{frame: &f, animations: animationIndex{"guard": {Events: []int{5}, Duration: 20}, "enemy": {Events: []int{7}, Duration: 21}}}
	op := hpSpeedUnit()
	op.spec.CharID = "guard"
	op.sim = ctx
	e := &enemy{hp: 1000, position: [2]float64{1, 0}, spec: SpawnSpec{EnemyID: "enemy", Interval: 1, ATK: 50}, blockedBy: op, sim: ctx}
	ops, enemies := []*operator{op}, []*enemy{e}
	v := &Verdict{}
	s := &Spec{EnemyWindup: 2}
	ctx.spec = s
	ctx.ops, ctx.enemies, ctx.verdict = &ops, &enemies, v
	for f = 1; f <= 68; f++ {
		now := float64(f) / 30
		ctx.time = &now
		tickEnemyStatusTimers(e, gameLogicDT)
		if err := operatorsAttackFrame(ops, enemies, now, s, v); err != nil {
			t.Fatal(err)
		}
		enemiesAttackFrame(ops, enemies, now, s, v)
		wantHP := 1000.0
		if f >= 6 {
			wantHP -= 100
		}
		if f >= 33 {
			wantHP -= 100
		}
		if f >= 60 {
			wantHP -= 100
		}
		hits := 0
		if f >= 8 {
			hits++
		}
		if f >= 38 {
			hits++
		}
		if f >= 68 {
			hits++
		}
		if e.hp != wantHP || e.hits != hits {
			t.Fatalf("frame %d hp %v hits %d", f, e.hp, e.hits)
		}
		if f == 1 && e.attackPause != 21.0/30 || f == 8 && math.Abs(e.attackPause-14.0/30) > 1e-8 || f == 22 && e.attackPause != 0 {
			t.Fatalf("pause %d %v", f, e.attackPause)
		}
	}
}

func TestAnimTimingInterrupt(t *testing.T) {
	var w attackWindup[int]
	var a, b int
	for _, step := range []struct {
		frame      int
		target     *int
		start, hit bool
	}{
		{1, &a, true, false}, {2, &a, false, false}, {4, &a, true, false}, {5, &b, true, false}, {6, &b, false, false}, {7, &b, false, true}, {8, &b, true, false},
	} {
		start, hit := w.step(step.frame, step.target, attackAnimation{Events: []int{2}, Duration: 10})
		if start != step.start || hit != step.hit {
			t.Fatal(step)
		}
	}
}

func TestAnimTimingHybridLock(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		f := 0
		first := makeTestTargetOperator("first", 5, 0, 1000)
		later := makeTestTargetOperator("later", 4, 0, 1000)
		first.deploySeq, later.deploySeq = 1, 2
		ops := []*operator{first}
		const id = "enemy_1003_ncbow"
		e := &enemy{hp: 1000, spec: SpawnSpec{EnemyID: id, ApplyWay: "RANGED", AttackRange: 6, ATK: 100, DamageType: "PHYSICAL", Interval: 2}}
		enemies := []*enemy{e}
		ctx := &simCtx{frame: &f, ops: &ops, enemies: &enemies, animations: animationIndex{id + "/Attack": {Events: []int{16}, Duration: 30}, id + "/Combat": {Events: []int{15}, Duration: 30}}}
		e.sim = ctx
		event := 16
		if blocked {
			e.blockedBy = first
			event = 15
		}
		for f = 0; f <= 16; f++ {
			if f == 1 {
				ops = append(ops, later)
				if blocked {
					e.blockedBy = nil
				} else {
					e.blockedBy = later
				}
			}
			enemiesAttackFrame(ops, enemies, float64(f)/30, &Spec{RangedEnemies: true}, &Verdict{})
			if (e.hits == 1) != (f >= event) {
				t.Fatalf("blocked=%t frame=%d hits=%d", blocked, f, e.hits)
			}
		}
		shots := ctx.enemyProjectiles.Projectiles
		if blocked {
			if len(shots) != 0 || first.hp != 900 || later.hp != 1000 {
				t.Fatalf("melee hp=%v/%v shots=%d", first.hp, later.hp, len(shots))
			}
		} else if len(shots) != 1 || shots[0].TargetOp != first || first.hp != 1000 || later.hp != 1000 {
			t.Fatal("ranged attack lost its original target or mode")
		}
	}
}

func TestAnimTimingEnemyCooldownAndRedeploy(t *testing.T) {
	f := 0
	o, e := collisionPair()
	e.spec.EnemyID = "enemy"
	e.sim = &simCtx{frame: &f, animations: animationIndex{"enemy": {Events: []int{3}, Duration: 15}}}
	e.spec.ApplyWay = "MELEE"
	for f = 0; f <= 65; f++ {
		if f == 5 || f == 59 {
			e.blockedBy = o
		}
		if f == 6 {
			o.deploySeq++
		}
		if f == 10 {
			e.blockedBy = nil
		}
		enemiesAttackFrame([]*operator{o}, []*enemy{e}, float64(f)/30, &Spec{}, &Verdict{})
		want := 0
		if f >= 9 {
			want++
		}
		if f >= 62 {
			want++
		}
		if e.hits != want {
			t.Fatalf("frame=%d hits=%d want=%d", f, e.hits, want)
		}
	}
}

func TestAnimTimingEnemyProduction(t *testing.T) {
	s := batch2Spec(t, "main_01-07")
	s.MaxTime = .5
	batch2Op(s, [2]int{1, 1}, 100, 0)
	s.Spawns = []SpawnSpec{batch2Static("enemy_test", 1, 1)}
	t.Setenv("RIOS_ANIM_TIMING", "")
	if v := batch2Run(t, s); v.OperatorDeaths != 0 {
		t.Fatal("control attacked before initial interval")
	}
	setTestAnimation(t, `"enemy_test":{"on_attack":[6],"duration":30}`)
	if v := batch2Run(t, s); v.OperatorDeaths != 1 {
		t.Fatalf("first swing did not land: %+v", v.Events)
	}
}

func TestAnimTimingScale(t *testing.T) {
	a := attackAnimation{Duration: 30, Events: []int{10}, MaxScale: 1.5}
	for _, tc := range []struct {
		interval float64
		want     int
	}{{.01, 1}, {.5, 5}, {1, 10}, {1.2, 12}, {2, 15}} {
		if got := a.eventFrames(tc.interval)[0]; got != tc.want {
			t.Errorf("interval %v: %d", tc.interval, got)
		}
	}
	a.Seconds = []float64{.35}
	a.Length = 1
	if a.eventFrames(1.2)[0] != 13 {
		t.Fatal("rounded before scaling")
	}
}

func TestAnimTimingSkillGroup(t *testing.T) {
	o, a := collisionPair()
	_, b := collisionPair()
	_, c := collisionPair()
	a.position[0], b.position[0], c.position[0] = 1, 1, 2
	o.spec.CharID = "guard"
	o.spec.AnimationSkillSlot = 2
	o.spec.Active = &Profile{MaxTarget: 2, Interval: 1, ATK: 100, AtkScale: 1}
	f := 0
	o.sim = &simCtx{frame: &f, animations: animationIndex{"guard": {Events: []int{5}, Duration: 15}, "guard/S2": {Events: []int{2}, Duration: 15}}}
	for f = 0; f <= 4; f++ {
		if f == 1 {
			o.skillActive = true
		}
		if f == 2 {
			a.position[0] = 2
			b.hp = 0
			c.position[0] = 1
			c.spec.TauntLevel = 2
		}
		if err := operatorsAttackFrame([]*operator{o}, []*enemy{a, b, c}, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		if (a.hp < 1000) != (f >= 3) || c.hp != 1000 {
			t.Fatalf("frame %d hp %v/%v", f, a.hp, c.hp)
		}
	}
}

func TestAnimTimingHealLock(t *testing.T) {
	o, _ := collisionPair()
	a, _ := collisionPair()
	b, _ := collisionPair()
	a.cell[0], b.cell[0] = 1, 1
	a.hp, b.hp = 300, 400
	o.spec.Heals = true
	o.spec.CharID = "medic"
	o.spec.HealTargets = 2
	f := 0
	o.sim = &simCtx{frame: &f, animations: animationIndex{"medic": {Events: []int{3}, Duration: 10, Healing: true}}}
	for f = 0; f <= 4; f++ {
		if f == 1 {
			a.cell[0] = 2
			b.deploySeq++
		}
		if err := operatorsAttackFrame([]*operator{o, a, b}, nil, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		if (a.hp == 400) != (f >= 3) || b.hp != 400 {
			t.Fatalf("frame %d hp %v/%v", f, a.hp, b.hp)
		}
	}
}

func TestAnimTimingSplitHits(t *testing.T) {
	for _, events := range [][]int{{2, 4}, {2, 2}} {
		o, e := collisionPair()
		e.position[0] = 1
		o.spec.CharID = "char_252_bibeak"
		f := 0
		o.sim = &simCtx{frame: &f, animations: animationIndex{o.spec.CharID: {Events: events, Duration: 15}}}
		for f = 0; f <= 6; f++ {
			if err := operatorsAttackFrame([]*operator{o}, []*enemy{e}, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
				t.Fatal(err)
			}
			want := 1000.
			for _, frame := range events {
				if f >= frame {
					want -= 100
				}
			}
			if e.hp != want {
				t.Fatalf("events %v frame %d hp %.1f want %.1f", events, f, e.hp, want)
			}
		}
	}
}

func TestAnimTimingSummon(t *testing.T) {
	o, e := collisionPair()
	o.spec.CharID = "token_test"
	o.isSummon = true
	e.position[0] = 1
	f := 0
	o.sim = &simCtx{frame: &f, animations: animationIndex{"token_test": {Events: []int{6}, Duration: 60, MaxScale: 1}}}
	for f = 0; f <= 4; f++ {
		if err := operatorsAttackFrame([]*operator{o}, []*enemy{e}, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		if (e.hp < 1000) != (f >= 3) {
			t.Fatalf("frame %d hp %v", f, e.hp)
		}
	}
}

func TestAnimTimingOperatorCatalog(t *testing.T) {
	s := batch2Spec(t, "main_01-07")
	s.MaxTime = 3
	s.Spawns = []SpawnSpec{batch2Static("enemy_test", 1, 1)}
	batch2Op(s, [2]int{1, 1}, 10000, 20000)
	s.Operators[0].AttackInterval = .5
	path := filepath.Join(t.TempDir(), "catalog.json")
	data := `{"schema":1,"fps":30,"operators":{"char_test_guard":{"on_attack":[12],"duration":30,"event_seconds":[0.4],"duration_seconds":1,"max_scale":1.5}}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RIOS_ANIM_TIMING", path)
	if v := batch2Run(t, s); v.Kills != 1 || math.Abs(v.Elapsed-6.0/30) > 1e-8 {
		t.Fatalf("kills=%d t=%v", v.Kills, v.Elapsed)
	}
}

func TestAnimTimingInterruptedComboCooldown(t *testing.T) {
	o, e := collisionPair()
	_, next := collisionPair()
	o.spec.CharID = "char_252_bibeak"
	f := 0
	o.sim = &simCtx{frame: &f, animations: animationIndex{o.spec.CharID: {Events: []int{2, 5}, Duration: 15}}}
	for f = 0; f <= 65; f++ {
		if f == 32 {
			e.position[0] = 1
			e.hp = 1
		}
		if f == 35 {
			next.position[0] = 1
		}
		if err := operatorsAttackFrame([]*operator{o}, []*enemy{e, next}, float64(f)/30, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		if (next.hp < 1000) != (f >= 64) {
			t.Fatalf("frame %d hp=%v", f, next.hp)
		}
	}
}
