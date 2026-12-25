package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func sariaOp(t *testing.T, slot, pot int, mod string, ml int) *operator {
	t.Helper()
	row := DeployRow{Operator: "塞雷娅", Skill: slot, SkillLevel: 10, Mastery: 3, Position: [2]int{3, 5}, Direction: "Right", Entry: LoadoutEntry{CharID: sariaID, Elite: 2, Level: 90, Potential: pot}}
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
	if err = (sariaHandler{}).OnDeploy(o, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	return o
}
func sariaCheck(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("got %v want %v", got, want)
	}
}
func TestSariaProduction(t *testing.T) {
	for _, mod := range []string{"", sariaX, sariaY} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 3; slot++ {
				t.Run(fmt.Sprintf("%s_%d_S%d", mod, ml, slot), func(t *testing.T) {
					entry := map[string]any{"charId": sariaID, "name": "塞雷娅", "elite": 2, "level": 90, "potential": 6, "mainSkillLvl": 7}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"塞雷娅","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
					if err != nil || v == nil {
						t.Fatalf("runSim %v", err)
					}
					used := func(v *Verdict) bool {
						for _, event := range v.Events {
							if event.Kind == "skill" {
								return true
							}
						}
						return false
					}
					if !used(v) {
						// Main 1-7 may never breach half HP against a maxed Guardian.
						// Exercise the same production spec under sustained pressure.
						for i := range spec.Spawns {
							spec.Spawns[i].ATK = spec.Operators[0].DEF + 500
							spec.Spawns[i].HP = 10000
						}
						v, err = runSim(&spec)
						if err != nil || v == nil || !used(v) {
							t.Fatalf("no skill activation under pressure: %v", err)
						}
					}
				})
			}
		}
	}
}
func sariaAlly(x, y float64) *operator {
	return &operator{cell: [2]float64{x, y}, hp: 1000, spec: OperatorSpec{MaxHP: 10000, Skill: &SkillSpec{SPCost: 10}}}
}

func TestSariaSuit(t *testing.T) {
	for _, tc := range []struct {
		mod                string
		ml, pot            int
		interval, atk, def float64
	}{
		{"", 0, 1, 20, .05, .04}, {"", 0, 5, 20, .06, .05}, {sariaY, 2, 1, 18, .06, .05}, {sariaY, 3, 5, 18, .08, .07},
	} {
		o := sariaOp(t, 1, tc.pot, tc.mod, tc.ml)
		for _, n := range []float64{.99, 1, 2, 5, 6} {
			(sariaHandler{}).Tick([]*operator{o}, nil, gameLogicDT, n*tc.interval, nil, nil)
			stacks := math.Min(5, math.Floor(n))
			sariaCheck(t, o.atk(), o.spec.ATK*(1+stacks*tc.atk))
			sariaCheck(t, o.defense(), o.spec.DEF*(1+stacks*tc.def))
		}
		if tc.mod == sariaY {
			sariaCheck(t, o.take(100), 85)
		}
		o.retreat()
		sariaCheck(t, o.atk(), o.spec.ATK)
		sariaCheck(t, o.defense(), o.spec.DEF)
		if o.handlerState != nil {
			t.Fatal("state retained")
		}
	}
}

func TestSariaFirstAid(t *testing.T) {
	o := sariaOp(t, 1, 1, "", 0)
	a, b := sariaAlly(4, 6), sariaAlly(5, 5)
	a.hp = 5000
	ops := []*operator{o, a, b}
	skillTick(ops, 20, 20, nil, nil, nil)
	swing := func() {
		o.attackTimer = 10
		if err := operatorsAttack(ops[:1], nil, gameLogicDT, 20, &Spec{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	swing()
	sariaCheck(t, o.sp, 12)
	cast := func() bool { return (sariaHandler{}).PerformAttack(o, ops, nil, o.atk(), 20, nil) }
	if cast() {
		t.Fatal("triggered at half HP or out of range")
	}
	a.hp = 4999
	a.unhealable = true
	if cast() {
		t.Fatal("consumed on restricted ally")
	}
	a.unhealable = false
	if !cast() {
		t.Fatal("missed adjacent ally")
	}
	sariaCheck(t, a.hp, 4999+o.atk()*1.8)
	sariaCheck(t, a.sp, 1)
	sariaCheck(t, o.sp, 8)
	o.hp = 1
	swing()
	sariaCheck(t, o.hp, 1+o.atk()*1.8)
	sariaCheck(t, o.sp, 4)
}

func TestSariaMedicine(t *testing.T) {
	for _, tc := range []struct {
		mod              string
		ml               int
		scale, sp, rhine float64
	}{
		{"", 0, 1, 1, 1}, {sariaX, 1, 1.15, 1, 1}, {sariaX, 2, 1.15, 2, 2}, {sariaX, 3, 1.15, 2, 3},
	} {
		o := sariaOp(t, 2, 1, tc.mod, tc.ml)
		a, b, c, d, e := sariaAlly(5, 6), sariaAlly(3, 3), sariaAlly(5, 7), sariaAlly(2, 5), sariaAlly(4, 5)
		a.spec.GroupID = "rhine"
		b.hp = 5000
		d.unhealable = true
		e.skillActive = true
		o.sp = o.spec.Skill.SPCost
		h := sariaHandler{}
		h.Tick([]*operator{o, c, d}, nil, gameLogicDT, 1, nil, nil)
		sariaCheck(t, o.sp, 7)
		h.Tick([]*operator{o, a, b, c, d, e}, nil, gameLogicDT, 2, nil, nil)
		sariaCheck(t, o.sp, 0)
		sariaCheck(t, a.hp, 1000+o.atk()*1.4*tc.scale)
		sariaCheck(t, b.hp, 5000+o.atk()*1.4)
		sariaCheck(t, a.sp, tc.rhine)
		sariaCheck(t, b.sp, tc.sp)
		sariaCheck(t, e.sp, 0)
		sariaCheck(t, e.hp, 1000+o.atk()*1.4*tc.scale)
		for _, x := range []*operator{c, d} {
			sariaCheck(t, x.hp, 1000)
			sariaCheck(t, x.sp, 0)
		}
	}
}

func TestSariaCalcification(t *testing.T) {
	o := sariaOp(t, 3, 1, "", 0)
	a, b := sariaAlly(3, 8), sariaAlly(4, 5)
	ops := []*operator{o, a, b}
	e := newEnemy(SpawnSpec{HP: 10000, MoveSpeed: 1}, 0, [2]float64{4, 5}, nil)
	enemies := []*enemy{e}
	ctx := simCtx{enemies: &enemies, spec: &Spec{SpeedScale: 1}}
	tick := func() { (sariaHandler{}).Tick(ops, enemies, gameLogicDT, 1, nil, nil) }
	start := func() { o.sp = o.spec.Skill.SPCost; activate(o, 0, nil, nil, nil, false); tick() }
	start()
	sariaCheck(t, applyEnemyMagicFragile(e, "MAGIC", 100), 155)
	sariaCheck(t, applyEnemyMagicFragile(e, "PHYSICAL", 100), 100)
	sariaCheck(t, ctx.EnemyMoveSpeed(0), .4)
	for i := 1; i <= 60; i++ {
		if err := operatorsAttackFrame([]*operator{o, a, b}, enemies, float64(i)*gameLogicDT, &Spec{}, nil); err != nil {
			t.Fatal(err)
		}
		for _, ally := range []*operator{a, b} {
			sariaCheck(t, ally.hp, 1000+float64(i/30)*o.atk()*.35)
			sariaCheck(t, ally.sp, float64(i/30))
		}
	}
	sariaCheck(t, e.hp, 10000)
	clean := func() {
		t.Helper()
		sariaCheck(t, ctx.EnemyMoveSpeed(0), 1)
		sariaCheck(t, applyEnemyMagicFragile(e, "MAGIC", 100), 100)
	}
	e.position[0] = 7
	tick()
	clean()
	e.position[0] = 4
	tick()
	skillTick(ops, 30, 30, nil, nil, nil)
	clean()
	start()
	o.retreat()
	clean()
	o = sariaOp(t, 3, 1, "", 0)
	ops[0] = o
	now := 1.0
	ctx.time = &now
	ctx.verdict = &Verdict{}
	o.sim = &ctx
	start()
	sariaCheck(t, ctx.EnemyMoveSpeed(0), .4)
	o.take(o.maxHP() * 2)
	clean()
	if o.handlerState != nil {
		t.Fatal("death retained Saria runtime")
	}
}

func TestSariaInvalidSource(t *testing.T) {
	o := sariaOp(t, 3, 1, sariaX, 3)
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, sariaKey)
	if err != nil || s == nil {
		t.Fatal(err)
	}
	s.ModuleTalentOverrides = nil
	if len(sariaGaps(s, o.spec.Name, 0)) == 0 {
		t.Fatal("missing upgrade accepted")
	}
	s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown","value":1}]}`)
	if g := sariaGaps(s, o.spec.Name, 0); len(g) < 2 || g[0].Key != "unknown" {
		t.Fatal(g)
	}
}
