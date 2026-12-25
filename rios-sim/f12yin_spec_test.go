package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func f12yinOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	row := DeployRow{Operator: "山", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: f12yinID, Elite: 2, Level: 90, Potential: pot}}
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
	if err = (f12yinHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}

func f12yinSwing(t *testing.T, o *operator, es ...*enemy) {
	t.Helper()
	o.attackTimer = 10
	if err := operatorsAttack([]*operator{o}, es, gameLogicDT, 1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
}

func f12yinCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}

func f12yinActivate(o *operator) {
	o.sp = o.spec.Skill.SPCost
	activate(o, 0, nil, nil, &Verdict{}, false)
}

func TestF12yinProduction(t *testing.T) {
	for _, mod := range []string{"", f12yinY, f12yinX} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": f12yinID, "name": "山", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"山","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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

func f12yinEnemy(x int) *enemy {
	return newEnemy(SpawnSpec{HP: 100000}, x, [2]float64{float64(x), 5}, nil)
}
func TestF12yinHook(t *testing.T) {
	replay := func(seed uint64) uint64 {
		o := f12yinOp(t, 1, 1, "", 0)
		o.spec.RNGSeed = seed
		e := f12yinEnemy(4)
		var seq uint64
		for i := 0; i < 64; i++ {
			hp := e.hp
			f12yinSwing(t, o, e)
			seq <<= 1
			if hp-e.hp > o.atk()+1 {
				f12yinCheck(t, hp-e.hp, o.atk()*1.6)
				seq++
			} else {
				f12yinCheck(t, hp-e.hp, o.atk())
			}
		}
		if o.procRolls != 64 || seq == 0 {
			t.Fatalf("rolls %d sequence %x", o.procRolls, seq)
		}
		return seq
	}
	if replay(9) != replay(9) || replay(9) == replay(10) {
		t.Fatal("seed replay")
	}
	o := f12yinOp(t, 1, 6, f12yinY, 3)
	r, _ := getOperatorState[f12yinRuntime](o)
	f12yinCheck(t, r.prob, .25)
	f12yinCheck(t, r.scale, 1.75)
	if o.spec.HPAttackSpeed == nil {
		t.Fatal("missing conditional speed")
	}
	fast := o.interval()
	o.hp = o.maxHP() / 2
	if o.interval() <= fast {
		t.Fatal("HP threshold")
	}
	r.prob = 1
	e := f12yinEnemy(4)
	h := f12yinHandler{}
	for _, dt := range []float64{2, 2} {
		f12yinSwing(t, o, e)
		h.Tick([]*operator{o}, nil, dt, 0, nil, nil)
		f12yinCheck(t, h.EnemyAtkModifierFor(o, e.index), -.15)
	}
	h.Tick([]*operator{o}, nil, 1, 0, nil, nil)
	f12yinCheck(t, h.EnemyAtkModifierFor(o, e.index), 0)
}

func TestF12yinBody(t *testing.T) {
	o := f12yinOp(t, 2, 1, "", 0)
	f12yinCheck(t, o.defense(), o.spec.DEF*1.1)
	f12yinCheck(t, o.spec.TalentDodgePhys, .15)
	o = f12yinOp(t, 2, 1, f12yinX, 3)
	f12yinCheck(t, o.defense(), o.spec.DEF*1.2)
	f12yinCheck(t, o.spec.TalentDodgePhys, .25+.75*.15)
	rng := newProbRNG(operatorProbSeed(o.spec))
	for i := 0; i < 64; i++ {
		if o.rollTalentDodge("MAGIC") || o.rollTalentDodge("PHYSICAL") != rng.chance(.3625) {
			t.Fatal("dodge draw mismatch")
		}
	}
	e := f12yinEnemy(4)
	e.blockedBy = o
	ops := []*operator{o}
	f12yinSwing(t, o, e)
	if !f12yinTrembleBlocked(e, ops) {
		t.Fatal("missing tremble")
	}
	f12yinHandler{}.Tick(ops, nil, 3, 0, nil, nil)
	if f12yinTrembleBlocked(e, ops) {
		t.Fatal("stale tremble")
	}
}

func f12yinTargets(n int) []*enemy {
	es := make([]*enemy, n)
	for i := range es {
		es[i] = f12yinEnemy(3)
		es[i].index = i
	}
	return es
}
func TestF12yinStrike(t *testing.T) {
	o := f12yinOp(t, 1, 1, "", 0)
	r, _ := getOperatorState[f12yinRuntime](o)
	r.prob = 0
	es := f12yinTargets(3)
	f12yinActivate(o)
	f12yinSwing(t, o, es...)
	for i, e := range es {
		want := 0.
		if i < 2 {
			want = o.atk() * 2.3
		}
		f12yinCheck(t, 100000-e.hp, want)
	}
	if o.skillActive {
		t.Fatal("strike not spent")
	}
}

func TestF12yinStance(t *testing.T) {
	o := f12yinOp(t, 2, 1, "", 0)
	base := len(o.targetRange())
	f12yinCheck(t, o.interval(), .78)
	o.hp = o.maxHP() / 2
	f12yinActivate(o)
	f12yinCheck(t, o.atk(), o.spec.ATK*1.8)
	f12yinCheck(t, o.defense(), o.spec.DEF*.9)
	if len(o.targetRange()) >= base || o.effectiveBlockLimit() != 2 {
		t.Fatal("stance range or block")
	}
	ops := []*operator{o}
	es := f12yinTargets(3)
	updateBlocking(ops, es)
	f12yinSwing(t, o, es...)
	if es[0].hp == 100000 || es[1].hp == 100000 || es[2].hp != 100000 {
		t.Fatal("stance targets")
	}
	f12yinHandler{}.Tick(ops, nil, 1, 0, nil, nil)
	f12yinCheck(t, o.hp, .57*o.maxHP())
	o.skillReq = true
	f12yinChargeStance(o)
	if !o.skillActive {
		t.Fatal("early toggle")
	}
	o.skillReq = false
	for i := 1; i < 150; i++ {
		o.skillReq = i == 149
		if f12yinChargeStance(o) {
			deactivate(o)
		}
	}
	if o.skillActive || len(o.targetRange()) != base || o.effectiveBlockLimit() != 1 || len(o.blocking) != 1 {
		t.Fatalf("toggle cleanup %v %v %v", o.skillActive, o.sp, len(o.blocking))
	}
	f12yinCheck(t, o.defense(), o.spec.DEF*1.1)
	f12yinCheck(t, o.atk(), o.spec.ATK)
	f12yinActivate(o)
	o.retreat()
	if o.skillActive || o.effectiveBlockLimit() != 1 {
		t.Fatal("retreat")
	}
}

func TestF12yinEarthshatter(t *testing.T) {
	o := f12yinOp(t, 3, 1, "", 0)
	base := len(o.targetRange())
	f12yinActivate(o)
	f12yinCheck(t, o.interval(), 1.48)
	f12yinCheck(t, o.atk(), o.spec.ATK*2)
	if len(o.targetRange()) <= base {
		t.Fatal("range")
	}
	es := f12yinTargets(5)
	crit := newProbRNG(operatorProbSeed(o.spec)).chance(.75)
	want := 2 * o.atk()
	if crit {
		want *= 1.6
	}
	f12yinSwing(t, o, es...)
	for i, e := range es {
		if i == 4 {
			want = 0
		}
		f12yinCheck(t, 100000-e.hp, want)
		if e.isUnbalanced() != (i < 4) {
			t.Fatal("push", i)
		}
	}
	deactivate(o)
	f12yinCheck(t, o.interval(), .78)
	if len(o.targetRange()) != base {
		t.Fatal("range cleanup")
	}
}

func TestF12yinAuditAndDeath(t *testing.T) {
	o := f12yinOp(t, 3, 1, f12yinX, 2)
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, f12yinKey)
	if err != nil {
		t.Fatal(err)
	}
	s.ModuleTalentOverrides[2] = json.RawMessage(`{"blackboard":[{"key":"not_combat","value":1},{"key":"unknown","value":1}]}`)
	if len(f12yinGaps(s, o.spec.Name, 0)) == 0 {
		t.Fatal("accepted unknown module key")
	}
	f12yinActivate(o)
	o.sim = &simCtx{time: new(float64), verdict: &Verdict{}}
	o.take(o.maxHP() * 2)
	if o.alive() || o.skillActive {
		t.Fatal("death cleanup")
	}
	if _, ok := getOperatorState[f12yinRuntime](o); ok {
		t.Fatal("stale runtime")
	}
}
