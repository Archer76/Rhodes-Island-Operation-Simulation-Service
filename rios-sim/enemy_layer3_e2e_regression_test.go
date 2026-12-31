package main

import (
	"encoding/json"
	"math"
	"testing"

	"rios-sim/mech"
)

// Compatibility for the two Batch 2B fixtures that still use the old name.
var battleFarmland = (*mech.Set).Farmland

func TestLayer3E2E_NoFarmland(t *testing.T) {
	if (*mech.Set)(nil).Farmland() != nil || new(mech.Set).Farmland() != nil {
		t.Fatal("inactive farmland")
	}
}

func layer3Battle(seconds float64, spawns ...SpawnSpec) *Spec {
	return &Spec{FPS: 30, MaxTime: seconds, Life: 3, CostTime: 1, CostMax: 99, CostInit: 99, SpeedScale: 1, Spawns: spawns}
}

func layer3Run(t *testing.T, s *Spec) *Verdict {
	t.Helper()
	v, err := runSim(s)
	if err != nil {
		t.Fatal(err)
	}
	if v.SpawnsPlaced == 0 || v.Deployed < len(s.Deploys) {
		t.Fatalf("spawns=%d deployed=%d rejected=%v", v.SpawnsPlaced, v.Deployed, v.DeployRejected)
	}
	return v
}

// Preserve the stage and enemy blackboard. Isolate the first matching spawn
// at a known range so other waves cannot contribute damage or auras.
func layer3Stage(t *testing.T, level, id string) *Spec {
	t.Helper()
	s := batch2Spec(t, level)
	for _, sp := range s.Spawns {
		if sp.EnemyID == id {
			sp.Time = 0
			sp.Legs = batch2Static(id, 1, 1).Legs
			s.Spawns = []SpawnSpec{sp}
			s.MaxTime = 2.5
			return s
		}
	}
	t.Fatalf("%s missing %s", level, id)
	return nil
}

func layer3Guard(s *Spec, atk float64) {
	batch2Op(s, [2]int{0, 1}, 100000, atk)
	s.Operators[0].Range = [][2]int{{1, 1}}
}

func TestLayer3E2E_ReunionCh78(t *testing.T) {
	for _, tc := range []struct {
		herald bool
		want   float64
	}{{false, 500}, {true, 400}} {
		herald, want := tc.herald, tc.want
		s := layer3Stage(t, "main_07-05", reunionCh7Sotidp)
		if herald {
			s.Spawns[0].Legs = batch2Static("", 5, 1).Legs
		} else {
			s.Spawns = nil
		}
		s.Spawns = append(s.Spawns, batch2Static(reunionCh7Sotisc, 1, 1))
		layer3Guard(s, 500)
		s.Operators[0].DamageType = "PHYSICAL"
		s.Operators[0].AttackInterval = 1.5
		if v := layer3Run(t, s); v.DamageDealt != want {
			t.Errorf("herald=%v damage=%g want %g", herald, v.DamageDealt, want)
		}
	}
}

func TestLayer3E2E_ReunionMobs(t *testing.T) {
	for _, tc := range []struct {
		x    int
		want float64
	}{{2, 200}, {3, 400}} {
		x, want := tc.x, tc.want
		s := layer3Stage(t, "main_06-10", reunionMobFrostd)
		s.Spawns[0].Legs = batch2Static("", float64(x), 1).Legs
		s.Spawns = append(s.Spawns, batch2Static("target", 1, 1))
		s.MaxTime = 4.5
		layer3Guard(s, 100)
		if v := layer3Run(t, s); v.DamageDealt != want {
			t.Errorf("frostd distance=%d damage=%g want %g", x, v.DamageDealt, want)
		}
	}
}

func TestLayer3E2E_VictoriaCh09(t *testing.T) {
	s := layer3Stage(t, "main_09-11", victoriaCh09Duspfr)
	layer3Guard(s, 50000)
	if v := layer3Run(t, s); batch2Events(v, "duspfr_deadboom") != 1 || v.Kills != 1 || !v.Won {
		t.Fatalf("kills=%d events=%v life=%d elapsed=%g dmg=%g rem=%v", v.Kills, v.Events, v.Life, v.Elapsed, v.DamageDealt, v.Remnants)
	}
}

func TestLayer3E2E_VictoriaCh10(t *testing.T) {
	s := layer3Stage(t, "main_10-03", victoriaCh10Dpvt)
	layer3Guard(s, 50000)
	s.MaxTime = 4
	if v := layer3Run(t, s); batch2Events(v, "ch10_deathrattle_spawn") != 1 || v.Kills != 2 || !v.Won {
		t.Fatalf("kills=%d events=%v", v.Kills, v.Events)
	}
}

// A scheduled operator deployment exposes the live enemies without replacing
// any battle hooks or reconstructing their state outside the combat loop.
type layer3Probe struct{ inspect func([]*enemy) }

func (layer3Probe) CharID() string { return "char_layer3_probe" }
func (p layer3Probe) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	p.inspect(*op.sim.enemies)
	return nil
}

func layer3Observe(t *testing.T, s *Spec, at float64, inspect func([]*enemy)) {
	t.Helper()
	p := layer3Probe{inspect}
	registerOperatorHandler(p)
	t.Cleanup(func() { delete(operatorHandlers, p.CharID()) })
	s.Deploys = append(s.Deploys, DeploySpec{Time: at, Index: len(s.Operators), CharID: p.CharID()})
	s.Operators = append(s.Operators, OperatorSpec{CharID: p.CharID(), Name: "probe", Cell: [2]int{0, 0}, MaxHP: 10000, AttackInterval: 1})
}

func TestLayer3E2E_VictoriaCh11(t *testing.T) {
	for _, at := range []float64{11, 16} {
		s := layer3Battle(17, batch2Static(victoriaCh11Stmgun, 1, 1))
		layer3Guard(s, 1)
		checked := false
		layer3Observe(t, s, at, func(es []*enemy) {
			for _, e := range es {
				if e.spec.EnemyID != victoriaCh11Stmgun {
					continue
				}
				e.applyFreeze(2, true)
				applyPush(e, [2]float64{0, 1}, [2]float64{1, 0}, 10)
				susceptible := at == 16
				if (e.freezeTimer > 0) != susceptible || e.isUnbalanced() != susceptible {
					t.Errorf("at %g freeze=%g pushed=%v", at, e.freezeTimer, e.isUnbalanced())
				}
				checked = true
			}
		})
		v := layer3Run(t, s)
		if !checked || batch2Events(v, "ch11_stmgun_cannon_start") != 1 || batch2Events(v, "ch11_stmgun_cannon_hit") != 10 {
			t.Fatalf("at %g checked=%v events=%v", at, checked, v.Events)
		}
	}
}

func TestLayer3E2E_VictoriaCh12(t *testing.T) {
	for _, tc := range []struct {
		hp   int
		want float64
	}{{500, 2}, {4500, 15}} {
		hp, want := tc.hp, tc.want
		sp := batch2Static(victoriaCh12Wdbshd, 1, 1)
		sp.HP = float64(hp)
		v := layer3Run(t, layer3Battle(want+1, sp))
		if v.Kills != 1 || !v.Won || math.Abs(v.Elapsed-want) > 2.0/30 {
			t.Errorf("hp=%d kills=%d elapsed=%g won=%v", hp, v.Kills, v.Elapsed, v.Won)
		}
	}
}

func TestLayer3E2E_VictoriaCh13LastThrower(t *testing.T) {
	s := layer3Battle(4, batch2Static(victoriaCh13Dthrow, 1, 1))
	layer3Guard(s, 50000)
	if v := layer3Run(t, s); batch2Events(v, "ch13_summon_"+victoriaCh13Dzoms) != 1 || v.Kills != 2 || !v.Won {
		t.Fatalf("kills=%d events=%v", v.Kills, v.Events)
	}
}

func TestLayer3E2E_VictoriaCh13(t *testing.T) {
	s := layer3Battle(3, batch2Static(victoriaCh13Spnaxe, 1, 1))
	batch2Op(s, [2]int{1, 1}, 1, 1)
	if v := layer3Run(t, s); v.OperatorDeaths != 1 || batch2Events(v, "spnaxe_frenzy_stack") != 1 {
		t.Fatalf("deaths=%d events=%v", v.OperatorDeaths, v.Events)
	}
	s = layer3Stage(t, "main_13-11", victoriaCh13Dfello)
	layer3Guard(s, 50000)
	s.Operators[0].AttackInterval = 1.5
	seen := false
	layer3Observe(t, s, 2, func(es []*enemy) {
		for _, e := range es {
			if e.spec.EnemyID == victoriaCh13Dseed && e.alive() && e.spec.TauntLevel == -2 {
				seen = true
			}
		}
	})
	if v := layer3Run(t, s); !seen || v.Kills != 1 {
		t.Fatalf("seed=%v kills=%d events=%v", seen, v.Kills, v.Events)
	}
}

func layer3Walker(id string) SpawnSpec {
	sp := batch2Static(id, 0, 1)
	sp.MoveSpeed = 1
	sp.Legs = []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {3, 1}}, Length: 3}}
	return sp
}

func TestLayer3E2E_Act1Mainss(t *testing.T) {
	s := batch2Spec(t, "main_14-01")
	var cfg act1MainMechConfig
	if err := json.Unmarshal(s.MechConfig[act1MainID], &cfg); err != nil || len(cfg.PollutedCells) == 0 {
		t.Fatalf("missing stage pollution: %v", err)
	}
	c := cfg.PollutedCells[0]
	s.MaxTime = 5
	s.Spawns = []SpawnSpec{layer3Walker(act1MainMobLrchld), batch2Static(act1MainMobLrcmra, float64(c[0]), float64(c[1]))}
	batch2Op(s, [2]int{0, 2}, 100000, 50000)
	s.Operators[0].Range = [][2]int{{0, 1}}
	beacon, chimera := false, false
	layer3Observe(t, s, 4, func(es []*enemy) {
		for _, e := range es {
			switch e.spec.EnemyID {
			case act1MainMobLrchld:
				beacon = e.invincible && e.alive() && !e.leaked
			case act1MainMobLrcmra:
				chimera = e.spec.DamageType == "MAGIC"
			}
		}
	})
	if v := layer3Run(t, s); !beacon || !chimera || v.Leaks != 0 {
		t.Fatalf("beacon=%v polluted chimera=%v leaks=%d events=%v", beacon, chimera, v.Leaks, v.Events)
	}
}

func TestLayer3E2E_Act2Mainss(t *testing.T) {
	s := batch2Spec(t, "15-20")
	s.MaxTime = 46
	s.Life = 99
	v := layer3Run(t, s)
	for _, grab := range v.Events {
		if grab.Kind != "mpprhd_grab" {
			continue
		}
		for _, drop := range v.Events {
			if drop.Kind == "mpprhd_drop" && drop.Who == grab.Who && drop.T > grab.T {
				return
			}
		}
	}
	t.Fatalf("missing passenger grab followed by drop: %v", v.Events)
}

func TestLayer3E2E_Act3Mainss(t *testing.T) {
	for _, tc := range []struct {
		block int
		want  int
	}{{2, 1}, {3, 0}} {
		block, want := tc.block, tc.want
		s := layer3Battle(5, layer3Walker(act3MainMobUareap))
		batch2Op(s, [2]int{1, 1}, 100000, 1)
		s.Operators[0].BlockCnt = block
		if v := layer3Run(t, s); v.Leaks != want || v.Kills != 0 {
			t.Errorf("block=%d leaks=%d kills=%d", block, v.Leaks, v.Kills)
		}
	}
}

func TestLayer3E2E_Act4Mainss(t *testing.T) {
	for _, tc := range []struct {
		x    int
		want int
	}{{3, 0}, {4, 1}} {
		x, want := tc.x, tc.want
		source := batch2Static(act4MainMobMuradID, float64(x), 1)
		source.Time = 1.5
		s := layer3Battle(3.5, batch2Static(act4MainMobMuinf, 1, 1), source)
		layer3Guard(s, 3500)
		if v := layer3Run(t, s); v.Kills != want {
			t.Errorf("source x=%d kills=%d damage=%g events=%v", x, v.Kills, v.DamageDealt, v.Events)
		}
	}
}

func TestLayer3E2E_Generic(t *testing.T) {
	for _, tc := range []struct {
		res  int
		want float64
	}{{0, 100}, {70, 30}} {
		res, want := tc.res, tc.want
		sp := batch2Static("target", 1, 1)
		sp.RefractingResDelta = float64(res)
		s := layer3Battle(1, sp)
		layer3Guard(s, 100)
		s.Operators[0].DamageType = "MAGIC"
		if v := layer3Run(t, s); math.Abs(v.DamageDealt-want) > 1e-6 {
			t.Errorf("refraction=%d damage=%g want %g", res, v.DamageDealt, want)
		}
	}
}
