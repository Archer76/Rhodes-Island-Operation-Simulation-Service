package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func surtrOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	row := DeployRow{Operator: "史尔特尔", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: surtrID, Elite: 2, Level: 90, Potential: pot}}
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
	if err = (surtrHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}
func surtrSwing(t *testing.T, o *operator, es ...*enemy) {
	t.Helper()
	o.attackTimer = 10
	if err := operatorsAttack([]*operator{o}, es, gameLogicDT, 1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
}
func surtrEnemy(x int) *enemy {
	return newEnemy(SpawnSpec{HP: 100000, RES: 50, DEF: 2000}, x, [2]float64{float64(x), 5}, nil)
}
func surtrCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}
func surtrActivate(o *operator) {
	o.sp = o.spec.Skill.SPCost
	activate(o, 0, nil, nil, &Verdict{}, false)
}
func TestSurtrArtsAndStrike(t *testing.T) {
	o := surtrOp(t, 1, 1, "", 0)
	e := surtrEnemy(4)
	surtrSwing(t, o, e)
	surtrCheck(t, 100000-e.hp, o.spec.ATK*.7)
	hp := e.hp
	surtrActivate(o)
	surtrSwing(t, o, e)
	surtrCheck(t, hp-e.hp, o.spec.ATK*.7*3.1)
	if o.sp != 0 || o.skillActive {
		t.Fatal("nonkill refunded")
	}
	e.hp = 1
	surtrActivate(o)
	surtrSwing(t, o, e)
	if o.skillActive || e.alive() || o.sp != o.spec.Skill.SPCost {
		t.Fatalf("strike hp=%v sp=%v", e.hp, o.sp)
	}
}
func TestSurtrS2(t *testing.T) {
	o := surtrOp(t, 2, 6, surtrX, 3)
	a, b := surtrEnemy(5), surtrEnemy(4)
	surtrSwing(t, o, a)
	surtrCheck(t, a.hp, 100000)
	surtrActivate(o)
	surtrSwing(t, o, a)
	want := o.spec.ATK * 2.2 * .78
	surtrCheck(t, 100000-a.hp, want*1.6)
	hp := a.hp
	surtrSwing(t, o, a, b)
	surtrCheck(t, hp-a.hp, want)
	surtrCheck(t, 100000-b.hp, want)
}
func TestSurtrAsh(t *testing.T) {
	o := surtrOp(t, 2, 6, surtrY, 3)
	e := surtrEnemy(4)
	o.blocking = []*enemy{e}
	e.blockedBy = o
	tick := func(t float64) { (surtrHandler{}).Tick([]*operator{o}, nil, gameLogicDT, t, nil, nil) }
	tick(2)
	surtrCheck(t, applyEnemyMagicFragile(e, "MAGIC", 100), 110)
	before := o.interval()
	o.take(o.hp + 1)
	if o.hp != 1 || o.interval() >= before {
		t.Fatalf("hp=%v interval=%v vs %v", o.hp, o.interval(), before)
	}
	tick(11.99)
	o.take(1000)
	if o.hp != 1 || !o.alive() {
		t.Fatal("not protected")
	}
	tick(12)
	if !o.retreated || e.magicFragile.Active() || e.blockedBy != nil {
		t.Fatal("forced retreat cleanup")
	}
}
func TestSurtrTwilight(t *testing.T) {
	o := surtrOp(t, 3, 1, "", 0)
	o.hp = 2
	surtrActivate(o)
	maxHP := o.spec.MaxHP + 5000
	if o.hp != maxHP || o.maxHP() != maxHP || !o.spec.Skill.Infinite || o.maxTarget() != 4 {
		t.Fatalf("hp=%v max=%v active=%+v skill=%+v", o.hp, o.maxHP(), o.spec.Active, o.spec.Skill)
	}
	es := []*enemy{surtrEnemy(3), surtrEnemy(4), surtrEnemy(5), surtrEnemy(6)}
	surtrSwing(t, o, es...)
	for _, e := range es {
		surtrCheck(t, 100000-e.hp, o.spec.ATK*4.3*.7)
	}
	tick := func(t float64) { (surtrHandler{}).Tick([]*operator{o}, es, gameLogicDT, t, nil, nil) }
	tick(.19)
	surtrCheck(t, o.hp, maxHP)
	tick(.2)
	surtrCheck(t, o.hp, maxHP*(1-1.0/7500))
	tick(.4)
	surtrCheck(t, o.hp, maxHP*(1-3.0/7500))
	for i := 3; i <= 122; i++ {
		tick(float64(i) / 5)
	}
	if o.hp != 1 || !o.alive() {
		t.Fatalf("drain hp=%v", o.hp)
	}
	tick(32.39)
	if !o.alive() {
		t.Fatal("early retreat")
	}
	tick(32.4)
	if !o.retreated || o.maxHP() != o.spec.MaxHP || o.skillActive || len(o.targetRange()) != 2 {
		t.Fatal("Twilight cleanup")
	}
}
func TestSurtrProduction(t *testing.T) {
	for _, mod := range []string{"", surtrX, surtrY} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": surtrID, "name": "史尔特尔", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"史尔特尔","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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

func TestSurtrStrictSources(t *testing.T) {
	o := surtrOp(t, 3, 1, surtrX, 2)
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, surtrKey)
	if err != nil || s == nil {
		t.Fatal(err)
	}
	r, ok := getOperatorState[surtrRuntime](o)
	if !ok || r.pen != 24 || r.ash != 8 || o.freeAttackSpeed() != 8 {
		t.Fatalf("bad module X %+v", r)
	}
	s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unexpected","value":1}]}`)
	gaps := surtrGaps(s, o.spec.Name, 0)
	if len(gaps) != 2 || gaps[0].Key != "unexpected" {
		t.Fatalf("unexpected audit %v", gaps)
	}
}

func TestSurtrDrainCap(t *testing.T) {
	o := surtrOp(t, 3, 6, "", 0)
	surtrActivate(o)
	for i := 1; i <= 305; i++ {
		o.hp = o.maxHP()
		(surtrHandler{}).Tick([]*operator{o}, nil, gameLogicDT, float64(i)/5, nil, nil)
		surtrCheck(t, o.hp, o.maxHP()*(1-math.Min(float64(i)/7500, .04)))
	}
	o.retreat()
	if o.skillActive || o.maxHP() != o.spec.MaxHP || o.handlerState != nil {
		t.Fatal("manual retreat leaked state")
	}
}
