package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestThumpyProduction(t *testing.T) {
	for _, mod := range []string{"", thumpyModule} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": thumpyID, "name": "珊比", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"珊比","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
					built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true})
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
					if g := specMechanismGaps(&spec); len(g) > 0 {
						t.Fatalf("gap %s %s", g[0].ID, g[0].Reason)
					}
					if len(spec.Operators[0].Placeholders) != 0 {
						t.Fatal("placeholders")
					}
					v, err := runSim(&spec)
					if v != nil {
						used := false
						for _, ev := range v.Events {
							if ev.Kind == "skill" {
								used = true
							}
						}
						if !used {
							t.Fatalf("no skill: rejected=%v deploys=%+v", v.DeployRejected, spec.Deploys)
						}
					}
					if err != nil || v == nil {
						t.Fatalf("runSim %v", err)
					}
				})
			}
		}
	}
}

func thumpyFixture(t *testing.T, slot int) (*operator, *enemy, *thumpyRuntime) {
	t.Helper()
	s, err := buildPluginSourceSpec(&OperatorStats{CharID: thumpyID, Elite: 2, Level: 90, Potential: 6, Module: thumpyModule, ModuleLevel: 3}, DeployRow{Skill: slot, Direction: "Right"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(s)
	spec := &Spec{WalkableCells: [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}, {1, 1}, {1, -1}}}
	ctx := &simCtx{time: new(float64), verdict: &Verdict{}, spec: spec}
	o := &operator{hp: 4000, sim: ctx, skillActive: true, spec: OperatorSpec{CharID: thumpyID, ATK: 1000, DEF: 500, MaxHP: 4000, BlockCnt: 3, CustomSources: map[string]json.RawMessage{thumpyKey: raw}}}
	e := &enemy{hp: 50000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{1, 0}, spec: SpawnSpec{HP: 50000}}
	ctx.ops = &[]*operator{o}
	ctx.objs = ctx.ops
	ctx.enemies = &[]*enemy{e}
	if err := (thumpyHandler{}).OnDeploy(o, spec, 0, ctx.verdict); err != nil {
		t.Fatal(err)
	}
	r, _ := getOperatorState[thumpyRuntime](o)
	return o, e, r
}

func TestThumpyErosionAndBarrier(t *testing.T) {
	o, e, r := thumpyFixture(t, 1)
	o.applyElementDamage(elemFire, 100, 0)
	if o.element.ep[elemFire] != 920 {
		t.Fatal(o.element)
	}
	e.takeTyped(1, "PHYSICAL", o, false)
	if e.element.ep[elemWater] != 880 {
		t.Fatal(e.element)
	}
	o.blocking = []*enemy{e}
	e.takeTyped(1, "PHYSICAL", o, false)
	if e.element.ep[elemWater] != 742 {
		t.Fatal(e.element)
	}
	if !e.applyElementDamage(elemWater, 742, nil, 0) || r.stacks != 1 || r.barrier != 480 || o.atk() != 1006 || o.defense() != 515 {
		t.Fatalf("burst %+v atk %v def %v", r, o.atk(), o.defense())
	}
	e.takeTyped(1, "PHYSICAL", o, false)
	if e.element.cool[elemWater] != 6.8 {
		t.Fatal(e.element)
	}
	for i := 0; i < 6; i++ {
		e.takeTyped(1, "PHYSICAL", o, false)
	}
	if e.element.cool[elemWater] != 0 || e.element.ep[elemWater] != 1000 || e.elemBursts[elemWater].active {
		t.Fatal(e.element)
	}
	o.take(500)
	if o.hp != 3980 || r.barrier != 0 {
		t.Fatal(o.hp, r.barrier)
	}
	for i := 0; i < 40; i++ {
		thumpyBurst(o, e)
	}
	if r.stacks != 30 || r.barrier != 12000 {
		t.Fatal(r)
	}
	o.take(20000)
	if o.alive() || o.sim.thumpy != nil || o.handlerState != nil {
		t.Fatal("death cleanup")
	}
}

func TestThumpyPush(t *testing.T) {
	o, e, _ := thumpyFixture(t, 1)
	e.position = [2]float64{0, 1}
	h := thumpyHandler{}
	h.OnHitEnemy(o, e, 1, 0, nil, nil)
	if e.disp == nil || e.disp.vel[1] <= 0 || e.disp.vel[0] != 0 {
		t.Fatal(e.disp)
	}
	o.blocking = []*enemy{e, {hp: 100}, {hp: 100}}
	if o.maxTarget() != 3 {
		t.Fatal(o.maxTarget())
	}
	o.skillActive = false
	if o.maxTarget() != 1 {
		t.Fatal(o.maxTarget())
	}
}

func TestThumpyGlue(t *testing.T) {
	o, e, r := thumpyFixture(t, 2)
	e.position = [2]float64{1, 1}
	a := &operator{hp: 100}
	e.takeTyped(1, "MAGIC", a, false)
	e.takeTyped(1, "PHYSICAL", nil, false)
	if e.element != nil {
		t.Fatal("wrong source")
	}
	e.takeTyped(1, "PHYSICAL", a, false)
	if e.element.ep[elemWater] != 850 || r.marked[e] {
		t.Fatal(e.element)
	}
	h := thumpyHandler{}
	h.Tick([]*operator{o}, []*enemy{e}, .7, .7, nil, o.sim.verdict)
	if e.sluggishTimer != .5 || e.element.ep[elemWater] != 730 || o.sim.verdict.DamageDealt != 500 {
		t.Fatal(e.sluggishTimer, e.element, o.sim.verdict.DamageDealt)
	}
	e.position = [2]float64{3, 0}
	e.takeTyped(1, "PHYSICAL", a, false)
	if e.element.ep[elemWater] != 730 {
		t.Fatal("outside glue")
	}
	r.cells = nil
	r.field([2]int{}, [][2]int{{0, 0}, {0, -1}, {0, 1}, {0, 2}, {1, 1}, {1, 0}}, [][2]int{{1, 0}})
	if len(r.cells) != 5 || r.cells[1] != [2]int{0, -1} || r.cells[3] != [2]int{0, 2} {
		t.Fatal(r.cells)
	}
	o.skillActive = false
	h.OnSkillDeactivate(o)
	e.position = [2]float64{0, 1}
	e.takeTyped(1, "PHYSICAL", a, false)
	if e.element.ep[elemWater] != 730 || r.elapsed != 0 {
		t.Fatal("expired glue")
	}
	o.retreat()
	if o.sim.thumpy != nil || o.handlerState != nil {
		t.Fatal("retreat cleanup")
	}
}

func TestThumpyBelt(t *testing.T) {
	o, e, r := thumpyFixture(t, 3)
	h := thumpyHandler{}
	if h.ModifyBlockCount(o, 3) != 5 {
		t.Fatal("block")
	}
	e.spec.Weight = 4
	e.spec.Legs = []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 0}, {4, 0}}, Length: 4}}
	e.position[0] = 3
	tick := func() { h.Tick([]*operator{o}, []*enemy{e}, 1, 1, nil, o.sim.verdict) }
	tick()
	if e.position[0] != 2.2 || e.legU != 2.2 || e.hp != 49600 {
		t.Fatal(e.position, e.legU, e.hp)
	}
	e.spec.Weight = 5
	tick()
	if e.position[0] != 2.2 || e.hp != 49200 {
		t.Fatal("weight filter")
	}
	e.spec.Weight = 1
	e.blockedBy = o
	tick()
	if e.position[0] != 2.2 {
		t.Fatal("blocked")
	}
	e.applyElementDamage(elemWater, 1000, nil, 1)
	if e.elemDefDown != 150 || r.stacks != 1 {
		t.Fatal(e.elemDefDown, r.stacks)
	}
	o.skillActive = false
	h.OnSkillDeactivate(o)
	if h.ModifyBlockCount(o, 3) != 3 || r.stacks != 1 {
		t.Fatal("expired belt")
	}
}

func TestThumpyStrictSource(t *testing.T) {
	o, _, _ := thumpyFixture(t, 2)
	for i, change := range []func(*PluginSourceSpec){
		func(s *PluginSourceSpec) { s.Talents = nil },
		func(s *PluginSourceSpec) { s.ModuleLevel = 2 },
		func(s *PluginSourceSpec) { s.ModuleTraitOverride = nil },
		func(s *PluginSourceSpec) {
			s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown","value":0}]}`)
		},
		func(s *PluginSourceSpec) { s.ConsumerImplemented = false },
		func(s *PluginSourceSpec) { s.SkillID = "wrong" },
	} {
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, thumpyKey)
		change(s)
		if len(thumpyGaps(s, "珊比", 0)) == 0 {
			t.Fatalf("accepted %d", i)
		}
	}
	if len(thumpyGaps(nil, "", 0)) == 0 {
		t.Fatal("accepted missing source")
	}
}
