package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func clemntOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	row := DeployRow{Operator: "克莱门莎", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: clemntID, Elite: 2, Level: 90, Potential: pot}}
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
	if err = (clemntHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}
func clemntSwing(t *testing.T, o *operator, es ...*enemy) {
	t.Helper()
	o.attackTimer = 10
	if err := operatorsAttack([]*operator{o}, es, gameLogicDT, 1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
}
func clemntEnemy(x int) *enemy {
	return newEnemy(SpawnSpec{HP: 100000, RES: 50, DEF: 2000}, x, [2]float64{float64(x), 5}, nil)
}
func clemntCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}
func clemntActivate(o *operator) {
	o.sp = o.spec.Skill.SPCost
	activate(o, 0, nil, nil, &Verdict{}, false)
}
func TestClemntProduction(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		t.Run(fmt.Sprintf("S%d", slot), func(t *testing.T) {
			entry := map[string]any{"charId": clemntID, "name": "克莱门莎", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"克莱门莎","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
func TestClemntTalents(t *testing.T) {
	for _, pot := range []int{1, 3, 5} {
		o := clemntOp(t, 1, pot, "", 0)
		r, _ := getOperatorState[clemntRuntime](o)
		if r.normal != .25 || r.special != .5 || r.crit != map[int]float64{1: 1.35, 3: 1.5, 5: 1.5}[pot] {
			t.Fatal(r)
		}
		e := clemntEnemy(4)
		e.spec.DEF = 200
		o.probRNG = newProbRNG(7)
		ref := newProbRNG(7)
		for i := 0; i < 40; i++ {
			p := .25
			if i >= 20 {
				p = .5
				e.elemDefDown = 120
			}
			atk := 1000.
			if ref.chance(p) {
				atk *= r.crit
			}
			clemntCheck(t, r.physical(o, e, 1000, 1), atk-e.def())
		}
		if o.probRNG.draws != 40 {
			t.Fatal(o.probRNG.draws)
		}
		check := func(kind string, want float64) {
			d, _ := (clemntHandler{}).OnEnemyAttackSegment(o, e, kind, 100, nil, nil, 0, nil)
			clemntCheck(t, d, want)
		}
		want := 70.
		if pot == 5 {
			want = 65
		}
		check("PHYSICAL", want)
		check("TRUE", 100)
		e.spec.RawSources = []EnemyRawSource{{Raw: json.RawMessage(`{"enemyTags":{"m_defined":true,"m_value":["seamonster"]}}`)}}
		check("MAGIC", want-20)
		e.position[0] = 2
		check("PHYSICAL", 100)
	}
}
func TestClemntS1(t *testing.T) {
	o := clemntOp(t, 1, 1, "", 0)
	e := clemntEnemy(4)
	if o.spec.BlockCnt != 2 || o.spec.Skill.SPCost != 2 || o.spec.Skill.SPType != "INCREASE_WHEN_ATTACK" {
		t.Fatal(o.spec.Skill)
	}
	clemntSwing(t, o, e)
	clemntSwing(t, o, e)
	clemntCheck(t, o.sp, 2)
	clemntActivate(o)
	if o.atkScale() != 2.9 {
		t.Fatal(o.atkScale())
	}
	before := e.hp
	clemntSwing(t, o, e)
	if o.skillActive || o.sp != 0 || e.hp == before {
		t.Fatal("strike not consumed")
	}
	clemntCheck(t, 1000-e.ensureElement().ep[elemWater], (before-e.hp)*.35)
}
func TestClemntStorm(t *testing.T) {
	o := clemntOp(t, 2, 1, "", 0)
	clemntActivate(o)
	if o.spec.Active.Interval >= o.spec.AttackInterval || o.spec.Skill.Duration != 16 {
		t.Fatalf("interval %v active %+v", o.spec.AttackInterval, o.spec.Active)
	}
	r, _ := getOperatorState[clemntRuntime](o)
	a, b, air := clemntEnemy(4), clemntEnemy(4), clemntEnemy(6)
	a.spec.Weight = 8
	b.spec.Weight = 1
	air.spec.IsFlying = true
	es := []*enemy{a, b, air}
	r.storm(o, es, .5)
	if !a.offMap || b.offMap || air.offMap {
		t.Fatal("passenger selection")
	}
	r.storm(o, es, 1.5)
	if a.offMap || a.position[0] != 6 || a.clemntSlow != -.7 || b.clemntSlow != 0 {
		t.Fatal("storm position")
	}
	r.storm(o, es, 2.5)
	for _, e := range []*enemy{a, air} {
		clemntCheck(t, e.ensureElement().ep[elemWater], 800)
		if e.hp >= e.spec.HP {
			t.Fatal("pulse")
		}
	}
	es = []*enemy{air}
	for i := 0; i < 6; i++ {
		es = append(es, clemntEnemy(5))
	}
	before := air.hp
	clemntSwing(t, o, es...)
	if air.hp != before || es[5].hp == es[5].spec.HP || es[6].hp != es[6].spec.HP {
		t.Fatal("splash cap")
	}
	deactivate(o)
	if a.clemntSlow != 0 || air.clemntSlow != 0 {
		t.Fatal("slow leaked")
	}
}
func TestClemntBombard(t *testing.T) {
	o := clemntOp(t, 3, 1, "", 0)
	clemntActivate(o)
	es := []*enemy{clemntEnemy(4), clemntEnemy(4), clemntEnemy(4), clemntEnemy(4)}
	clemntSwing(t, o, es...)
	if o.ammoLeft != 10 || es[3].hp != es[3].spec.HP {
		t.Fatal("ordinary attack consumed ammo or hit fourth target")
	}
	for _, e := range es[:3] {
		if e.hp == e.spec.HP {
			t.Fatal("target count")
		}
		clemntCheck(t, 1000-e.ensureElement().ep[elemWater], (e.spec.HP-e.hp)*.2)
	}
	ops := []*operator{o}
	center, side, far, air := clemntEnemy(10), clemntEnemy(11), clemntEnemy(12), clemntEnemy(10)
	air.spec.IsFlying = true
	center.sim = &simCtx{ops: &ops}
	es = []*enemy{center, side, far, air}
	if !center.applyElementDamage(elemWater, 1000, nil, 1) {
		t.Fatal("burst")
	}
	r, _ := getOperatorState[clemntRuntime](o)
	r.bombard(o, es, 1)
	if o.ammoLeft != 9 || len(r.shots) != 1 || center.elemDefDown != 120 {
		t.Fatal("global burst")
	}
	before := side.hp
	for i := 2; i <= 4; i++ {
		r.bombard(o, es, float64(i))
		if side.hp >= before-o.atk()*2.5 {
			t.Fatal("missing mixed hit")
		}
		before = side.hp
	}
	if far.hp != far.spec.HP || air.hp != air.spec.HP || o.ammoLeft != 9 {
		t.Fatal("cross geometry")
	}
	o.ammoLeft = 1
	clemntMark(o, side, 5)
	r.bombard(o, es, 5)
	if o.skillActive || len(r.shots) != 1 {
		t.Fatal("final shell")
	}
	r.bombard(o, es, 6)
	if side.hp >= before {
		t.Fatal("last shell cancelled")
	}
}
func TestClemntExit(t *testing.T) {
	for _, kill := range []bool{true, false} {
		o := clemntOp(t, 2, 1, "", 0)
		clemntActivate(o)
		e := clemntEnemy(4)
		(clemntHandler{}).Tick([]*operator{o}, []*enemy{e}, gameLogicDT, .5, nil, nil)
		if !e.clemntCarried {
			t.Fatal("no passenger")
		}
		if kill {
			now := .5
			o.sim = &simCtx{time: &now, verdict: &Verdict{}}
			o.take(o.hp * 2)
		} else {
			o.retreat()
		}
		if e.clemntCarried || e.offMap || o.handlerState != nil || o.skillActive {
			t.Fatal("exit leaked state")
		}
	}
}
func TestClemntStrict(t *testing.T) {
	o := clemntOp(t, 3, 1, "", 0)
	for _, mutate := range []func(*PluginSourceSpec){
		func(s *PluginSourceSpec) { s.ModuleID = "unknown" },
		func(s *PluginSourceSpec) { s.Talents = nil },
		func(s *PluginSourceSpec) {
			s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown","value":1}]}`)
		},
		func(s *PluginSourceSpec) { s.SkillLevel-- },
	} {
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, clemntKey)
		mutate(s)
		if len(clemntGaps(s, "", 0)) == 0 {
			t.Fatal("invalid evidence accepted")
		}
	}
	if len(clemntGaps(nil, "", 0)) == 0 {
		t.Fatal("missing source accepted")
	}
}
func TestClemntSourceLevels(t *testing.T) {
	for elite := 0; elite <= 2; elite++ {
		for slot := 1; slot <= elite+1; slot++ {
			for level := 1; level <= 10; level++ {
				st := &OperatorStats{CharID: clemntID, Elite: elite, Level: 1, Potential: 1}
				s, err := buildPluginSourceSpec(st, DeployRow{Skill: slot, Direction: "Right"}, level)
				if err != nil {
					t.Fatal(err)
				}
				r, err := clemntDecode(s)
				if err != nil {
					t.Fatalf("E%d S%d L%d: %v", elite, slot, level, err)
				}
				if elite == 0 && r.normal != 0 || elite == 1 && (r.crit != 1.2 || r.resist != 0) || elite == 2 && (r.crit != 1.35 || r.resist != .3) {
					t.Fatalf("talents %+v", r)
				}
			}
		}
	}
}
func TestClemntObstacles(t *testing.T) {
	o := clemntOp(t, 2, 1, "", 0)
	r, _ := getOperatorState[clemntRuntime](o)
	r.walk = [][2]int{{3, 5}, {4, 5}, {6, 5}}
	clemntActivate(o)
	e := clemntEnemy(4)
	e.spec.Immunities = map[string]bool{"teleportImmune": true}
	r.storm(o, []*enemy{e}, .5)
	if e.offMap || !r.moving {
		t.Fatal("immune target carried or early stop")
	}
	r.storm(o, []*enemy{e}, .6)
	if r.moving || e.clemntSlow != -.7 {
		t.Fatal("wall stop")
	}
	clemntCheck(t, r.distance, 1.1)
	o.retreat()
	if e.clemntSlow != 0 {
		t.Fatal("slow leaked")
	}
}
func TestClemntMarkPriority(t *testing.T) {
	o := clemntOp(t, 3, 1, "", 0)
	clemntActivate(o)
	r, _ := getOperatorState[clemntRuntime](o)
	a, b, c := clemntEnemy(10), clemntEnemy(5), clemntEnemy(5)
	es := []*enemy{a, b, c}
	for _, e := range es {
		clemntMark(o, e, 1)
	}
	r.bombard(o, es, 1)
	if len(r.shots) != 1 || r.shots[0].cell[0] != 5 || len(r.marks) != 1 {
		t.Fatal("nearest tile and coalescing")
	}
	clemntMark(o, b, 1.1)
	r.bombard(o, es, 1.1)
	r.bombard(o, es, 1.2)
	if o.ammoLeft != 8 || len(r.shots) != 2 {
		t.Fatal("overlapping center")
	}
	r.bombard(o, es, 4.7)
	if o.ammoLeft != 8 || len(r.marks) != 0 || len(r.shots) != 0 {
		t.Fatal("expired marker or projectile")
	}
}
