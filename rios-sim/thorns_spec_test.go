package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func thornsOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	return thornsAtElite(t, slot, pot, mod, ml, 2)
}

func thornsAtElite(t *testing.T, slot, pot int, mod string, ml, elite int) *operator {
	t.Helper()
	row := DeployRow{Operator: "棘刺", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: thornsID, Elite: elite, Level: []int{50, 80, 90}[elite], Potential: pot}}
	if elite < 2 {
		row.SkillLevel = 7
		row.Mastery = 0
	}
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
	if err = (thornsHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}
func thornsSwing(t *testing.T, o *operator, es ...*enemy) {
	t.Helper()
	o.attackTimer = 10
	if err := operatorsAttack([]*operator{o}, es, gameLogicDT, 1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
}
func thornsEnemy(x int) *enemy {
	return newEnemy(SpawnSpec{HP: 100000, RES: 50, DEF: 0}, x, [2]float64{float64(x), 5}, nil)
}
func thornsCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}
func thornsActivate(o *operator) {
	o.sp = o.spec.Skill.SPCost
	activate(o, 0, nil, nil, &Verdict{}, false)
}
func TestThornsProduction(t *testing.T) {
	for _, mod := range []string{"", thornsX, thornsDelta} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": thornsID, "name": "棘刺", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["module_level"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"棘刺","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
					src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](spec.Operators[0], thornsKey)
					if err != nil || src == nil || src.ModuleID != mod || mod != "" && src.ModuleLevel != ml || src.Slot != slot {
						t.Fatalf("wrong production loadout %+v %v", src, err)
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

func TestThornsPoison(t *testing.T) {
	for _, ranged := range []bool{false, true} {
		o := thornsOp(t, 1, 1, "", 0)
		e := thornsEnemy(4)
		rate := 62.5
		if ranged {
			e.spec.AttackRange = 2
			rate *= 2
		}
		thornsSwing(t, o, e)
		thornsCheck(t, 100000-e.hp, o.spec.ATK*.8)
		hp := e.hp
		if e.thornsPoison == nil {
			t.Fatal("missing poison")
		}
		e.thornsPoison.tick(e, 2, nil)
		thornsCheck(t, hp-e.hp, rate)
		e.spec.RES = 0
		(thornsHandler{}).OnHitEnemy(o, e, 1, 2, nil, nil)
		e.thornsPoison.tick(e, 6, nil)
		thornsCheck(t, hp-e.hp, 4*rate)
		if e.thornsPoison != nil {
			t.Fatal("expired poison retained")
		}
		thornsActivate(o)
		thornsCheck(t, o.atk(), o.spec.ATK*2)
	}
}

func TestThornsRegen(t *testing.T) {
	for _, pot := range []int{1, 3} {
		o := thornsOp(t, 1, pot, "", 0)
		o.hp = 100
		tick := func(tm float64) { (thornsHandler{}).Tick([]*operator{o}, nil, gameLogicDT, tm, nil, nil) }
		tick(1.99)
		thornsCheck(t, o.hp, 100)
		tick(2)
		ratio := .035
		if pot == 3 {
			ratio = .04
		}
		want := 100 + o.maxHP()*ratio*gameLogicDT
		thornsCheck(t, o.hp, want)
		o.attackTimer = 10
		if err := operatorsAttack([]*operator{o}, []*enemy{thornsEnemy(4)}, gameLogicDT, 3, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		tick(4.99)
		thornsCheck(t, o.hp, want)
		tick(5)
		thornsCheck(t, o.hp, 2*want-100)
	}
}

func TestThornsSpikes(t *testing.T) {
	o := thornsOp(t, 2, 1, "", 0)
	thornsActivate(o)
	thornsCheck(t, o.atk(), 1.6*o.spec.ATK)
	thornsCheck(t, o.defense(), 2.1*o.spec.DEF)
	var es []*enemy
	for i := 0; i < 5; i++ {
		e := thornsEnemy(4)
		e.index = i
		es = append(es, e)
	}
	thornsSwing(t, o, es...)
	for _, e := range es {
		thornsCheck(t, e.hp, 100000)
	}
	hit := func(tm float64) {
		resolveEnemyAttackHits(es[0], o, []*operator{o}, es, 100, 1, "PHYSICAL", 0, tm, &Verdict{})
	}
	hit(1)
	hit(1.59)
	count := 0
	for _, e := range es {
		if e.thornsPoison != nil {
			count++
			thornsCheck(t, 100000-e.hp, o.atk()*.8)
		}
	}
	if count != 4 {
		t.Fatalf("hit %d targets", count)
	}
	hit(1.6)
	total := 0.
	for _, e := range es {
		total += 100000 - e.hp
	}
	thornsCheck(t, total, 8*o.atk()*.8)
	r, _ := getOperatorState[thornsRuntime](o)
	thornsCheck(t, r.idleSince, 0)
}

func TestThornsDestreza(t *testing.T) {
	o := thornsOp(t, 3, 1, "", 0)
	e := thornsEnemy(4)
	thornsSwing(t, o, e)
	thornsCheck(t, o.sp, 1)
	n := len(o.targetRange())
	thornsActivate(o)
	thornsCheck(t, o.skillTimer, 30)
	if len(o.targetRange()) <= n {
		t.Fatal("range did not expand")
	}
	thornsCheck(t, o.spec.Active.AttackTiming.ASPD, o.spec.AttackTiming.ASPD+25)
	hp := e.hp
	thornsSwing(t, o, e)
	thornsCheck(t, hp-e.hp, o.spec.ATK*1.6)
	deactivate(o)
	thornsActivate(o)
	if !math.IsInf(o.skillTimer, 1) {
		t.Fatal("finite second activation")
	}
	thornsCheck(t, o.atk(), o.spec.ATK*2.2)
	thornsCheck(t, o.spec.Active.AttackTiming.ASPD, o.spec.AttackTiming.ASPD+50)
	o.retreat()
	if o.handlerState != nil || o.skillActive {
		t.Fatal("retained stage")
	}
	o.retreated = false
	o.hp = o.spec.MaxHP
	if err := (thornsHandler{}).OnDeploy(o, nil, 10, nil); err != nil {
		t.Fatal(err)
	}
	thornsActivate(o)
	thornsCheck(t, o.skillTimer, 30)
	thornsCheck(t, o.atk(), o.spec.ATK*1.6)
}

func TestThornsModules(t *testing.T) {
	o := thornsOp(t, 1, 6, thornsX, 3)
	e := thornsEnemy(4)
	for i := 0; i < 5; i++ {
		thornsSwing(t, o, e)
	}
	thornsCheck(t, 100000-e.hp, 5*o.atk()*.8*1.05)
	hp := e.hp
	e.thornsPoison.tick(e, 2, nil)
	thornsCheck(t, hp-e.hp, 4*150*.5)
	o = thornsOp(t, 2, 1, thornsDelta, 3)
	e = thornsEnemy(4)
	thornsSwing(t, o, e)
	thornsCheck(t, e.element.max-e.element.ep[elemSanity], o.atk()*.08)
	e.applyElementDamage(elemSanity, 1000, o, 1)
	hp = e.hp
	e.thornsPoison.tick(e, 2, nil)
	thornsCheck(t, hp-e.hp, 300*2.5)
	thornsActivate(o)
	e = thornsEnemy(4)
	resolveEnemyAttackHits(e, o, []*operator{o}, []*enemy{e}, 100, 1, "PHYSICAL", 0, 1, &Verdict{})
	if e.thornsPoison != nil || e.hp == 100000 {
		t.Fatal("Delta counter")
	}
}

func TestThornsAudit(t *testing.T) {
	o := thornsOp(t, 3, 6, thornsDelta, 3)
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, thornsKey)
	if err != nil {
		t.Fatal(err)
	}
	s.ModuleTalentOverrides = nil
	if len(thornsGaps(s, o.spec.Name, 0)) == 0 {
		t.Fatal("missing talent accepted")
	}
	s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown","value":1}]}`)
	gaps := thornsGaps(s, o.spec.Name, 0)
	if len(gaps) < 2 || gaps[0].Key != "unknown" {
		t.Fatalf("unknown skill key: %v", gaps)
	}
}

func TestThornsEliteAndDeath(t *testing.T) {
	for _, tc := range []struct {
		elite, pot int
		damage     float64
	}{{0, 1, 0}, {1, 1, 65}, {1, 5, 80}, {2, 5, 140}} {
		o := thornsAtElite(t, 1, tc.pot, "", 0, tc.elite)
		r, _ := getOperatorState[thornsRuntime](o)
		thornsCheck(t, r.normal, tc.damage)
		if tc.elite < 2 {
			thornsCheck(t, r.regen, 0)
		}
	}
	o := thornsOp(t, 3, 1, "", 0)
	thornsActivate(o)
	deactivate(o)
	thornsActivate(o)
	o.sim = &simCtx{time: new(float64), verdict: &Verdict{}}
	o.takeWithMeta(o.hp+1, "TRUE", nil, 0)
	if o.alive() || o.handlerState != nil || o.skillActive {
		t.Fatal("death retained Destreza")
	}
}
