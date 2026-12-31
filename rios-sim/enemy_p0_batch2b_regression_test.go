package main

import (
	"errors"
	"testing"

	"rios-sim/mech"
	"rios-sim/mechanisms"
)

func batch2BGap(t *testing.T, s Spec, id string) {
	t.Helper()
	v, err := runSim(&s)
	var inc *mechanisms.IncompleteError
	if v != nil || !errors.As(err, &inc) {
		t.Fatalf("%s expected no verdict and IncompleteError, got %v", s.Stage, err)
	}
	for _, g := range inc.Placeholders {
		if g.SourceID == id && g.Status == "unimplemented" {
			return
		}
	}
	t.Fatalf("missing %s in %v", id, inc)
}

func TestP0Batch2B_Murad(t *testing.T) {
	for level, id := range map[string]string{"main_17-01": "enemy_10202_mubow", "main_17-07": "enemy_10207_mubrut", "main_17-12": "enemy_10207_mubrut_2", "hard_17-03": "enemy_10202_mubow_2"} {
		t.Run(level, func(t *testing.T) { batch2BGap(t, overwriteSpec(t, newBuildInputs(level, "", ""), nil, 1), id) })
	}
}

func TestP0Batch2B_Generic(t *testing.T) {
	for level, id := range map[string]string{"act51side_01": act51ID, "act20mini_01": act20MiniID, "act49side_01": "act49side", "act29side_01": "act29sre"} {
		t.Run(level, func(t *testing.T) { batch2BGap(t, overwriteSpec(t, newBuildInputs(level, "", ""), nil, 1), id) })
	}
	for _, d := range append(append([]wave3ActivityDef{}, remainingOfficialActivities...), wave3Activities...) {
		var out MechOut
		if err := runRegisteredActivityMechBuilders(&Stage{LevelID: d.stageHints[0] + "_01"}, nil, "", &out); err != nil {
			t.Fatal(err)
		}
		var inc *mechanisms.IncompleteError
		if _, err := mech.Load(out.MechConfig, out.Mechanisms...); !errors.As(err, &inc) || inc.Placeholders[0].SourceID != d.id {
			t.Fatalf("%s: %v", d.id, err)
		}
	}
}

func batch2BSpawn(t *testing.T, level, id string) SpawnSpec {
	t.Helper()
	s := overwriteSpec(t, newBuildInputs(level, "", ""), nil, 1)
	if _, err := runSim(&s); err != nil {
		t.Fatal(err)
	}
	for _, sp := range s.Spawns {
		if sp.EnemyID == id {
			return sp
		}
	}
	t.Fatalf("%s missing %s", level, id)
	return SpawnSpec{}
}

func TestP0Batch2B_Blackboard(t *testing.T) {
	sp := batch2BSpawn(t, "act31side_06", "enemy_1397_dhtsxt")
	if sp.DeathToken != mechBlockerKey || sp.DeathCnt != 2 || sp.AuraHitRatio != .5 || sp.AuraHitRadius != .5 || sp.SpeedupMove != 4 || sp.SpeedupDuration != 5 || sp.SpeedupCooldown != 10 {
		t.Fatalf("missing token %s x%d, aura %v/%v, speed %v/%v/%v", sp.DeathToken, sp.DeathCnt, sp.AuraHitRatio, sp.AuraHitRadius, sp.SpeedupMove, sp.SpeedupDuration, sp.SpeedupCooldown)
	}
	c := batchBattle(act4MainID, act4MainMechConfig{})
	e := newEnemy(sp, 0, [2]float64{}, c)
	e.blockedBy = &operator{}
	e.takeTyped(1, "TRUE", nil, false)
	if e.movementHaste() != 1 {
		t.Fatal("blocked speedup")
	}
	e.blockedBy = nil
	e.takeTyped(1, "TRUE", nil, false)
	if e.movementHaste() != 5 {
		t.Fatal("speedup missing")
	}
	*c.time = 5
	e.takeTyped(1, "TRUE", nil, false)
	if e.movementHaste() != 1 {
		t.Fatal("cooldown missing")
	}
	*c.time = 10
	e.takeTyped(1, "TRUE", nil, false)
	if e.movementHaste() != 5 {
		t.Fatal("cooldown stuck")
	}
	sp.Time = 0
	sp.HP = 10
	sp.PeriodicDamage = 100
	sp.Legs = batchUnit("", 0, 0).Legs
	v, err := runSim(&Spec{FPS: 30, MaxTime: 4, Life: 3, CostTime: 1, SpeedScale: 1, Spawns: []SpawnSpec{sp}})
	if err != nil {
		t.Fatal(err)
	}
	if stock, _ := v.MechState["death_tokens"].(map[string]int); stock[mechBlockerKey] != 2 {
		t.Fatalf("token stock %v", stock)
	}
}

func TestP0Batch2B_Derived(t *testing.T) {
	sp := batch2BSpawn(t, "act54side_05", "enemy_10189_pppmag")
	if sp.ShieldHPRatio != .25 || sp.P3RFallDuration == nil || *sp.P3RFallDuration != 10 {
		t.Fatal("P3R spec")
	}
	c := batchBattle(act4MainID, act4MainMechConfig{})
	armed, weak := true, 1.
	sp.P3RArmed = &armed
	sp.P3RWeakMax = &weak
	e := newEnemy(sp, 0, [2]float64{}, c)
	if e.takeTyped(sp.HP*.25, "ARTS", nil, false) != 0 || e.hp != sp.HP {
		t.Fatal("shield")
	}
	if e.takeTyped(2, "PHYSICAL", nil, false) != 2 || e.downedTimer != 10 {
		t.Fatalf("fall %v", e.downedTimer)
	}
	active := batchBattle(act54ID, act54MechConfig{Enabled: true})
	fall := 7.
	sp.P3RFallDuration = &fall
	sp.ShieldHPRatio = .125
	hooked := newEnemy(sp, 0, [2]float64{}, active)
	st, ok := getEnemyActState[act54EnemyState](hooked, act54ID)
	if !ok || st.FallDur != 7 || st.BarrierHP != sp.HP*.125 || hooked.shieldHP != 0 {
		t.Fatal("activity profile overrode the derived values or applied a second shield")
	}
	stone := batch2BSpawn(t, "main_09-07", "enemy_1172_dugago")
	if stone.RebornPrefix != "stone." || stone.RebornLeft != 1 || stone.RebornDelay != 10 {
		t.Fatalf("stone %q %d %v", stone.RebornPrefix, stone.RebornLeft, stone.RebornDelay)
	}
	victoria := batchBattle(mainVictoriaID, mainVictoriaConfig{Enabled: true, Chapter: 9})
	gargoyle := newEnemy(stone, 0, [2]float64{}, victoria)
	*victoria.enemies = []*enemy{gargoyle}
	gargoyle.take(gargoyle.hp, nil)
	if gargoyle.rebornLeft != 0 || gargoyle.hp != stone.HP {
		t.Fatal("stone should intercept lethal damage exactly once")
	}
	(mainVictoriaBattleHook{}).TickEnemies(victoria, stone.RebornDelay, stone.RebornDelay)
	if !gargoyle.spec.IsFlying {
		t.Fatal("stone did not transition to flight")
	}
}

func TestP0Batch2B_Valves(t *testing.T) {
	c := batchBattle(act4MainID, act4MainMechConfig{})
	c.valves = []flowValve{{cell: [2]int{1, 1}, hpRatio: 1, buildAt: 1}}
	farm := batchBattle(string(mech.FarmlandID), map[string]any{"groups": []any{map[string]any{"cells": [][2]int{{0, 1}, {1, 1}, {2, 1}}}}})
	set, err := mech.Load(farm.spec.MechConfig, farm.spec.Mechanisms...)
	if err != nil {
		t.Fatal(err)
	}
	c.farmland = battleFarmland(set)
	if c.farmland == nil {
		t.Fatal("no live farmland")
	}

	sp := batchUnit("enemy_1396_dhdts", 1, 1)
	sp.AuraHitRatio = .5
	sp.AuraHitRadius = .5
	e := newEnemy(sp, 0, [2]float64{1.5, 1}, c)
	*c.enemies = []*enemy{e}
	for i, x := range []float64{1.5, 1, 2, 1} {
		e.position[0] = x
		if err := c.tickValves(float64(i + 1)); err != nil {
			t.Fatal(err)
		}
		if connected := c.farmland.FieldAt(0, 1) == c.farmland.FieldAt(2, 1); connected != (i == 3) {
			t.Fatalf("frame %d, connected=%t", i, connected)
		}
		if got := c.valves[0].hpRatio; got != []float64{.5, .5, .5, 0}[i] {
			t.Fatalf("frame %d hp %v", i, got)
		}
	}
}

func TestP0Batch2B_Pollution(t *testing.T) {
	sp := batch2BSpawn(t, "act31side_09", "enemy_1550_dhnzzh")
	if sp.Pm2CleanRes != -30 || sp.Pm2CleanMove != -2 || sp.Pm2PollutThreshold != 100 {
		t.Fatalf("clean modifiers %v %v threshold %v", sp.Pm2CleanRes, sp.Pm2CleanMove, sp.Pm2PollutThreshold)
	}
	c := batchBattle(string(mech.FarmlandID), map[string]any{"groups": []any{map[string]any{"cells": [][2]int{{0, 0}, {1, 0}}}}, "actual": [][3]float64{{1, 0, 100}, {2, 0, 70}}, "pollut_max": 100})
	var err error
	c.mechanisms, err = mech.Load(c.spec.MechConfig, c.spec.Mechanisms...)
	c.farmland = battleFarmland(c.mechanisms)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnemy(sp, 0, [2]float64{}, c)
	*c.enemies = []*enemy{e}
	c.enterPm2(e, 0)
	res := e.spec.RES
	c.pm2Tick(c, 0, nil)
	if e.spec.RES != res-30 || e.haste != 1 || e.pm2Polluted {
		t.Fatalf("clean %v %v", e.spec.RES, e.haste)
	}
	e.position[0] = 1
	c.pm2Tick(c, 1, nil)
	if e.spec.RES != res || e.haste != 3 || !e.pm2Polluted {
		t.Fatalf("dirty %v %v", e.spec.RES, e.haste)
	}
	e.position[0] = 2
	e.spec.AwakeValueEff = 70
	e.spec.AwakeValue = 100
	e.spec.PollutFull = 100
	e.invincible = true
	c.SetEnemyHP(0, e.spec.HP*.7)
	if !e.awakeWarning || !e.invincible {
		t.Fatal("warning must precede activation")
	}
}

func TestP0Batch2B_SkillTargets(t *testing.T) {
	drink := batch2BSpawn(t, "act31side_04", "enemy_1393_dhele")
	if drink.SkillAtkTargets != 1 || drink.SkillAtkCross != 1 {
		t.Fatal("Drink must select one center and retain its cross splash")
	}
	c := batchBattle(act4MainID, act4MainMechConfig{})
	sp := batchUnit("test", 0, 0)
	sp.ATK = 100
	sp.SkillAtkScalePhys = 1
	sp.SkillAtkTargets = 2
	sp.SkillAtkGroundOnly = true
	e := newEnemy(sp, 0, [2]float64{}, c)
	*c.enemies = []*enemy{e}
	c.objs = c.ops
	for i := 0; i < 4; i++ {
		op := &operator{spec: OperatorSpec{MaxHP: 1000, BlockCnt: 1}, hp: 1000, cell: [2]float64{float64(i), 1}}
		if i == 3 {
			op.spec.BlockCnt = 0
		}
		*c.objs = append(*c.objs, op)
	}
	if err := c.tickProseSkills(); err != nil {
		t.Fatal(err)
	}
	for i, op := range *c.objs {
		if op.hp != []float64{1000, 900, 900, 1000}[i] {
			t.Fatalf("target %d hp=%v", i, op.hp)
		}
	}
}
