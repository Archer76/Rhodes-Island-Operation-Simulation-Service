package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func svrashOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	row := DeployRow{Operator: "银灰", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: svrashID, Elite: 2, Level: 90, Potential: pot}}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &ml
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	o := &operator{}
	if err = json.Unmarshal(raw, &o.spec); err != nil {
		t.Fatal(err)
	}
	if len(o.spec.Placeholders) > 0 {
		t.Fatalf("gap %s", o.spec.Placeholders[0].ID)
	}
	o.hp = o.spec.MaxHP
	o.cell = [2]float64{3, 5}
	if err = (svrashHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}

func svrashSwing(t *testing.T, o *operator, es ...*enemy) {
	t.Helper()
	o.attackTimer = 10
	if err := operatorsAttack([]*operator{o}, es, gameLogicDT, 1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
}

func svrashCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func svrashActivate(o *operator) {
	o.sp = o.spec.Skill.SPCost
	activate(o, 0, nil, nil, &Verdict{}, false)
}

func TestSvrashProduction(t *testing.T) {
	for _, mod := range []string{"", svrashX} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": svrashID, "name": "银灰", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"银灰","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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

func svrashEnemy(x int) *enemy {
	return newEnemy(SpawnSpec{HP: 100000}, x, [2]float64{float64(x), 5}, nil)
}

func TestSvrashLeader(t *testing.T) {
	o := svrashOp(t, 1, 1, "", 0)
	svrashCheck(t, o.atk(), o.spec.ATK*1.1)
	svrashCheck(t, o.spec.RedeployTime, 70)
	svrashCheck(t, o.spec.ATK, 713)
	l := svrashSquad(&Spec{Operators: []OperatorSpec{o.spec}})
	svrashCheck(t, l.cooldown("ally", 70), 63)
	o = svrashOp(t, 3, 6, svrashX, 3)
	svrashCheck(t, o.atk(), o.spec.ATK*1.27)
	l = svrashSquad(&Spec{Operators: []OperatorSpec{o.spec}})
	ally := &operator{spec: OperatorSpec{CharID: "ally"}, cell: [2]float64{4, 6}}
	ally.hp = 100
	l.markCards([]*operator{o, ally})
	svrashCheck(t, l.cooldown("ally", 70), 62*.9)
	svrashCheck(t, l.cooldown("other", 70), 62)
	o.retreat()

	svrashCheck(t, l.cooldown("ally", 70), 62)
	svrashCheck(t, l.cooldown(svrashID, 66), 58*.9)
}

func TestSvrashStrike(t *testing.T) {
	o := svrashOp(t, 1, 1, "", 0)
	e := svrashEnemy(5)
	svrashSwing(t, o, e)
	svrashCheck(t, 100000-e.hp, o.atk()*.8)
	hp := e.hp
	svrashActivate(o)
	svrashSwing(t, o, e)
	svrashCheck(t, hp-e.hp, o.atk()*.8*2.9)
	if o.skillActive || o.sp != 0 {
		t.Fatal("strike not consumed")
	}
	e.blockedBy = o
	o.blocking = []*enemy{e}
	hp = e.hp
	svrashSwing(t, o, e)
	svrashCheck(t, hp-e.hp, o.atk())
}

func TestSvrashSurvival(t *testing.T) {
	o := svrashOp(t, 2, 1, "", 0)
	n := len(o.targetRange())
	svrashActivate(o)
	if len(o.targetRange()) >= n || !o.spec.Skill.Infinite {
		t.Fatal("toggle range")
	}
	svrashCheck(t, o.defense(), 2*o.spec.DEF)
	o.hp = o.maxHP() / 2
	(svrashHandler{}).Tick([]*operator{o}, nil, 1, 1, nil, nil)
	svrashCheck(t, o.hp, o.maxHP()*.56)
	e := svrashEnemy(4)
	svrashSwing(t, o, e)
	svrashCheck(t, 100000-e.hp, o.atk()*.8)
	processSkillStops([]*operator{o}, nil, map[string]*operator{svrashID: o}, 30, 1, &Verdict{}, []SkillStopSpec{{Operator: o.spec.Name}})
	if o.skillActive || len(o.targetRange()) != n {
		t.Fatal("toggle stop")
	}
	svrashCheck(t, o.defense(), o.spec.DEF)
}

func TestSvrashEyes(t *testing.T) {
	o := svrashOp(t, 3, 1, "", 0)
	e := svrashEnemy(5)
	e.targetFree = tfHidden
	tick := func(want bool) {
		t.Helper()
		(svrashHandler{}).Tick([]*operator{o}, []*enemy{e}, gameLogicDT, 0, nil, nil)
		if enemySelectableByOperator(e, selAbility) != want {
			t.Fatalf("visibility at %v", e.position)
		}
	}
	tick(true)
	e.position[1] = 6
	tick(false)
	svrashActivate(o)
	tick(true)
	o.retreat()
	if enemySelectableByOperator(e, selAbility) {
		t.Fatal("reveal leaked")
	}
}

func TestSvrashSlash(t *testing.T) {
	o := svrashOp(t, 3, 1, "", 0)
	n := len(o.targetRange())
	svrashActivate(o)
	if len(o.targetRange()) <= n {
		t.Fatal("range")
	}
	svrashCheck(t, o.defense(), .3*o.spec.DEF)
	svrashCheck(t, o.atk(), 3.1*o.spec.ATK)
	es := make([]*enemy, 7)
	for i := range es {
		es[i] = svrashEnemy(6)
		es[i].index = i
		es[i].position = [2]float64{5, 6}
	}
	svrashSwing(t, o, es...)
	hits := 0
	for _, e := range es {
		if e.hp < 100000 {
			hits++
			svrashCheck(t, 100000-e.hp, o.atk())
		}
	}
	if hits != 6 {
		t.Fatalf("hits %d", hits)
	}
	var cost float64
	skillTick([]*operator{o}, 30, 30, &Spec{}, &cost, &Verdict{})
	if o.skillActive || len(o.targetRange()) != n {
		t.Fatal("slash duration")
	}
	svrashCheck(t, o.atk(), 1.1*o.spec.ATK)
	svrashCheck(t, o.defense(), o.spec.DEF)
	svrashActivate(o)
	o.retreat()
	if o.skillActive || len(o.targetRange()) != n || o.handlerState != nil {
		t.Fatal("slash leaked")
	}
}

func TestSvrashModule(t *testing.T) {
	for i, m := range []float64{1, 1.1, 1.15} {
		o := svrashOp(t, 3, 1, svrashX, i+1)
		svrashActivate(o)
		e := svrashEnemy(5)
		e.spec.LevelType = "ELITE"
		e.spec.RES = 50
		svrashSwing(t, o, e)
		svrashCheck(t, 100000-e.hp, o.atk()*m*1.05)
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, svrashKey)
		s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unexpected","value":1}]}`)
		if g := svrashGaps(s, o.spec.Name, 0); len(g) < 2 || g[0].Key != "unexpected" {
			t.Fatalf("audit %+v", g)
		}
	}
}

func TestSvrashSquadCooldown(t *testing.T) {
	o := svrashOp(t, 1, 1, "", 0)
	for i, delay := range []float64{62, 63} {
		spec := redeployPrimitiveSpec(10+delay, 10)
		// Squad membership must work even before SilverAsh's first deployment.
		spec.Operators = append(spec.Operators, o.spec)
		v, err := runSim(spec)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(eventsOf(v, "deploy", "能天使")); got != 1+i {
			t.Fatalf("delay %g deployments %d rejects %v", delay, got, v.DeployRejected)
		}
	}
}

func TestSvrashDeath(t *testing.T) {
	o := svrashOp(t, 3, 1, "", 0)
	e := svrashEnemy(5)
	e.targetFree = tfHidden
	svrashActivate(o)
	(svrashHandler{}).Tick([]*operator{o}, []*enemy{e}, gameLogicDT, 0, nil, nil)
	e.antiStealthTimer = 2 // another operator's timed reveal
	o.hp = 0
	o.runExitCleanup(1, &Verdict{})
	if o.skillActive || o.handlerState != nil || e.antiStealthTimer != 2 {
		t.Fatal("death leaked skill or cleared independent reveal")
	}
}
