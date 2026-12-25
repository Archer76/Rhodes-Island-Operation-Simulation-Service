package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func aphrisTestOp(t *testing.T, elite, pot, slot, level, mod int) (*operator, *aphrisRuntime) {
	t.Helper()
	e := LoadoutEntry{CharID: aphrisCharID, Elite: elite, Level: []int{50, 80, 90}[elite], Potential: pot}
	if mod > 0 {
		m := aphrisModuleID
		e.Module = &m
		e.ModuleLevel = &mod
	}
	out, err := buildOperatorOut(DeployRow{Operator: "谬因", Entry: e, Skill: slot, SkillLevel: level, Mastery: max(0, level-7), Direction: "Right", Position: [2]int{1, 1}, AutoSkill: true}, map[string]int{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("build gaps %v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	op := &operator{}
	if err = json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatal(err)
	}
	if gaps := specMechanismGaps(&Spec{Operators: []OperatorSpec{op.spec}}); len(gaps) != 0 {
		t.Fatalf("runtime gaps %v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{1, 1}
	if err = (aphrisHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	r, ok := getOperatorState[aphrisRuntime](op)
	if !ok {
		t.Fatal("missing runtime")
	}
	return op, r
}

func aphrisWant(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 || math.IsNaN(got) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAphrisAudit(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		// The 001 badge has no battle_equip phases and is the unequipped panel.
		for mod := 0; mod <= 3; mod++ {
			op, r := aphrisTestOp(t, 2, 1, slot, 10, mod)
			aphrisWant(t, op.atk(), 876+[]float64{0, 45, 60, 70}[mod])
			aphrisWant(t, op.spec.MaxHP, 1660+[]float64{0, 120, 165, 200}[mod])
			aphrisWant(t, r.cfg.relayATK, []float64{.25, .25, .30, .35}[mod])
			aphrisWant(t, r.cfg.lifetime, []float64{25, 25, 35, 35}[mod])
			aphrisWant(t, r.cfg.cooldown, []float64{30, 30, 30, 20}[mod])
			sk := op.spec.Skill
			aphrisWant(t, sk.SPCost, []float64{35, 18, 40}[slot-1])
			aphrisWant(t, sk.InitSP, []float64{0, 16, 33}[slot-1])
			if sk.AutoTrigger != (slot == 1) || sk.Infinite != (slot != 2) || sk.MaxCharge != 1 || sk.Ammo != []int{0, 0, 20}[slot-1] {
				t.Fatalf("S%d skill %+v", slot, sk)
			}
			if mod > 0 && op.spec.DeployCost != 26 {
				t.Fatalf("mod%d cost %d", mod, op.spec.DeployCost)
			}
			t.Logf("S%d module level %d: 0 gaps", slot, mod)
		}
	}
}

func TestAphrisUnknownKeys(t *testing.T) {
	op, _ := aphrisTestOp(t, 2, 1, 3, 10, 3)
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, aphrisSourceKey)
	bad := json.RawMessage(`{"blackboard":[{"key":"future_key","value":1}]}`)
	src.Talents[0].Raw = bad
	src.OperatorSkill.Raw = bad
	src.ModuleTalentOverrides[0] = bad
	src.ModuleTraitOverride = bad
	op.spec.CustomSources[aphrisSourceKey], _ = json.Marshal(src)
	spec := Spec{Operators: []OperatorSpec{op.spec}, FPS: 30}
	gaps := specMechanismGaps(&spec)
	keys := map[string]bool{}
	for _, g := range gaps {
		if g.Key == "future_key" {
			keys[g.Source] = true
		}
	}
	if len(keys) != 4 {
		t.Fatalf("unclaimed keys %v", gaps)
	}
	if _, err := runSim(&spec); err == nil {
		t.Fatal("unknown keys allowed")
	}
}

func aphrisPlace(t *testing.T, op *operator, when float64, x, y int, dir string) {
	t.Helper()
	cost := 3.
	v := &Verdict{}
	ctx := &EntityDeployContext{Cost: &cost, T: when, Verdict: v}
	handled, err := (aphrisHandler{}).OnEntityDeploy(ctx, op, EntityDeploySpec{Position: [2]int{x, y}, Direction: dir})
	if err != nil || !handled || cost != 0 {
		t.Fatalf("deploy failed: %v, %+v", err, v)
	}
}

func TestAphrisRelay(t *testing.T) {
	for elite := 0; elite <= 2; elite++ {
		op, r := aphrisTestOp(t, elite, 1, 1, 7, 0)
		base := op.atk()
		aphrisWant(t, r.cfg.lifetime, float64(15+5*elite))
		aphrisWant(t, r.cfg.penetration, []float64{0, 0, 10}[elite])
		aphrisPlace(t, op, 0, 3, 1, "Down")
		aphrisWant(t, op.atk(), base*(1+[]float64{0, .15, .25}[elite]))
		if len(op.targetRange()) != r.cfg.reach+3 || !inCells(op.targetRange(), [2]int{3, r.cfg.reach + 1}) || inCells(op.targetRange(), [2]int{4, 1}) {
			t.Fatalf("ray %v", op.targetRange())
		}
		r.advance(r.cfg.lifetime, nil)
		aphrisWant(t, op.atk(), base)
		if len(r.ready) != 1 {
			t.Fatal("missing cooldown")
		}
		aphrisPlace(t, op, r.cfg.lifetime+30, 3, 1, "Left")
		if len(op.targetRange()) != 3 {
			t.Fatalf("loop %v", op.targetRange())
		}
		activate(op, 60, &Spec{}, nil, &Verdict{}, false)
		r.advance(200, nil)
		aphrisWant(t, op.atk(), base*(2.2+r.cfg.relayATK))
		op.runExitCleanup(201, nil)
		if _, ok := getOperatorState[aphrisRuntime](op); ok {
			t.Fatal("leaked state")
		}
	}
}
func aphrisEnemy(x, y int) *enemy {
	return &enemy{spec: SpawnSpec{HP: 1e6, RES: 50}, position: [2]float64{float64(x), float64(y)}, hp: 1e6, deathTime: -1, rebornAt: -1}
}
func TestAphrisAllyRES(t *testing.T) {
	for _, pot := range []int{5, 6} {
		op, r := aphrisTestOp(t, 2, pot, 1, 10, 0)
		pen := map[int]float64{5: 10, 6: 13}[pot]
		aphrisWant(t, r.cfg.penetration, pen)
		ally := &operator{hp: 1, cell: [2]float64{2, 1}, spec: OperatorSpec{ATK: 100, AttackInterval: 1, DamageType: "MAGIC", Range: [][2]int{{2, 2}}}}
		for _, y := range []int{1, 2} {
			ally.cell[1] = float64(y)
			e := aphrisEnemy(2, 2)
			if err := operatorsAttack([]*operator{ally, op}, []*enemy{e}, 1, 1, &Spec{}, &Verdict{}); err != nil {
				t.Fatal(err)
			}
			want := 50.
			if y == 1 {
				want += pen
			}
			aphrisWant(t, 1e6-e.hp, want)
			aphrisWant(t, e.res(), 50)
		}
	}
}

func TestAphrisS2Beam(t *testing.T) {
	op, r := aphrisTestOp(t, 2, 1, 2, 10, 0)
	ally := &operator{hp: 1, cell: [2]float64{3, 1}, spec: OperatorSpec{Cell: [2]int{3, 1}, Range: [][2]int{{3, 1}, {3, 2}}, AttackInterval: 99}}
	activate(op, 0, &Spec{}, nil, &Verdict{}, false)
	a, b, c := aphrisEnemy(3, 10), aphrisEnemy(2, 1), aphrisEnemy(4, 1)
	for i := 0; i < 240; i++ {
		if err := operatorsAttackFrame([]*operator{op, ally}, []*enemy{a, b, c}, float64(i)/30, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []*enemy{a, b} {
		aphrisWant(t, 1e6-e.hp, 16*876*1.5*.6)
	}
	aphrisWant(t, 1e6-c.hp, 0)
	aphrisWant(t, r.nextPulse, 8)
}

func TestAphrisS3(t *testing.T) {
	op, r := aphrisTestOp(t, 2, 1, 3, 10, 0)
	aphrisPlace(t, op, 0, 2, 1, "Right")
	activate(op, 1, &Spec{}, nil, &Verdict{}, false)
	if len(r.relays)+len(r.ready) != 0 {
		t.Fatal("failed reset")
	}
	aphrisPlace(t, op, 1, 3, 1, "Down")
	aphrisPlace(t, op, 1, 3, 4, "Right")
	aphrisPlace(t, op, 1, 6, 4, "Down")
	aphrisWant(t, op.atk(), 876*2.7)
	aphrisWant(t, op.interval(), 1.8)
	a, b, c := aphrisEnemy(2, 1), aphrisEnemy(3, 3), aphrisEnemy(6, 5)
	fire := func(when float64) {
		if err := operatorsAttack([]*operator{op}, []*enemy{a, b, c}, 1.81, when, &Spec{}, &Verdict{}); err != nil {
			t.Fatal(err)
		}
	}
	fire(3.99)
	if op.ammoLeft != 20 {
		t.Fatal("fired while charging")
	}
	fire(4)
	aphrisWant(t, 1e6-a.hp, 876*2.7*2*.6)
	aphrisWant(t, a.sluggishTimer, .4)
	for _, e := range []*enemy{b, c} {
		aphrisWant(t, 1e6-e.hp, 876*2.7*2.3*.6)
		aphrisWant(t, e.sluggishTimer, .8)
	}
	for i := 1; i < 20; i++ {
		fire(4 + float64(i)*1.8)
	}
	if op.skillActive || op.ammoLeft != 0 || len(r.relays) != 0 || len(r.ready) != 1 {
		t.Fatalf("bad exhaustion %+v", r)
	}
}

func TestAphrisProduction(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		roster, _ := json.Marshal(writeTempRoster(t, fmt.Sprintf(`[{"charId":"char_4229_aphris","name":"谬因","elite":2,"level":90,"potential":1,"trust":100,"mainSkillLvl":7,"mastery":{"skchr_aphris_%d":3},"module":"uniequip_002_aphris","module_level":%d}]`, slot, slot)))
		plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"谬因","position":[5,2],"direction":"Down","time":20,"skill":%d,"auto_skill":true}]}`, slot)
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
		if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
			t.Fatalf("gaps %v", gaps)
		}
		v, err := runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		if v.DamageDealt <= 0 {
			t.Fatalf("S%d no stage damage: %v %v %v", slot, spec.Deploys, v.CostDenied, v.DeployRejected)
		}
		// Use a stationary target appearing after activation to isolate skill damage.
		start := []float64{0, 56, 21, 28}[slot]
		spec.Spawns = []SpawnSpec{{Time: start, Name: "test", HP: 1e6, RES: 50, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}}}}
		spec.MaxTime = []float64{0, 57, 30, 31}[slot]
		v, err = runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		used := false
		for _, ev := range v.Events {
			if ev.Kind == "skill" && ev.Who == "谬因" {
				used = true
			}
		}
		if !used {
			t.Fatalf("S%d inactive: %+v", slot, v.Events)
		}
		t.Logf("S%d damage %v", slot, v.DamageDealt)
		aphrisWant(t, v.DamageDealt, spec.Operators[0].ATK*.6*[]float64{0, 2.65, 16 * 1.5, 2.45 * 2}[slot])
	}
}

func TestAphrisProductionRelay(t *testing.T) {
	for _, slot := range []int{1, 3} {
		roster, _ := json.Marshal(writeTempRoster(t, fmt.Sprintf(`[{"charId":"char_4229_aphris","name":"谬因","elite":2,"level":90,"potential":1,"mainSkillLvl":7,"mastery":{"skchr_aphris_%d":3}}]`, slot)))
		actions := `"entity_deploys":[{"owner":"谬因","position":[5,3],"direction":"Right","time":50}]`
		start, end, scale := 80., 81., 2.9
		if slot == 3 {
			actions = `"entity_deploys":[{"owner":"谬因","position":[5,3],"direction":"Right","time":30},{"owner":"谬因","position":[5,3],"direction":"Right","time":38}],"skill_stops":[{"operator":"谬因","time":38},{"operator":"谬因","time":41}]`
			start, end, scale = 38., 44., 2.7*2.3
		}
		plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"谬因","position":[5,2],"direction":"Down","time":30,"skill":%d,"auto_skill":true}],%s}`, slot, actions)
		built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true, AllowDevices: true})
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
		spec.MaxTime = end
		spec.Spawns = []SpawnSpec{{Time: start, Name: "test", HP: 1e6, RES: 50, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{7, 3}}}}}}
		v, err := runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		if len(v.DeployRejected) > 0 || len(v.CostDenied) > 0 {
			t.Fatalf("S%d deploy failed %v %v", slot, v.DeployRejected, v.CostDenied)
		}
		t.Logf("S%d: %+v", slot, v.Events)
		aphrisWant(t, v.DamageDealt, spec.Operators[0].ATK*.6*scale)
	}
}

func TestAphrisProductionAlly(t *testing.T) {
	roster, _ := json.Marshal(writeTempRoster(t, `[{"charId":"char_4229_aphris","name":"谬因","elite":2,"level":90,"potential":1,"mainSkillLvl":7},{"charId":"char_501_durin","name":"杜林","elite":0,"level":30,"potential":1}]`))
	for _, dir := range []string{"Right", "Left"} {
		plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"谬因","position":[5,2],"direction":"%s","time":30,"skill":1},{"operator":"杜林","position":[6,2],"direction":"Right","time":50}]}`, dir)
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
		spec.MaxTime = 52
		spec.Spawns = []SpawnSpec{{Time: 50, Name: "test", HP: 1e6, RES: 50, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{7, 3}}}}}}
		v, err := runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		rate := .5
		if dir == "Right" {
			rate = .6
		}
		aphrisWant(t, v.DamageDealt, spec.Operators[1].ATK*rate)
	}
}

func TestAphrisLevels(t *testing.T) {
	for level := 1; level <= 10; level++ {
		for slot := 1; slot <= 3; slot++ {
			op, r := aphrisTestOp(t, 2, 1, slot, level, 0)
			switch slot {
			case 1:
				aphrisWant(t, r.cfg.atk, []float64{.6, .7, .8, .9, 1, 1.1, 1.2, 1.35, 1.5, 1.65}[level-1])
			case 2:
				aphrisWant(t, op.spec.Skill.Duration, 8)
				aphrisWant(t, r.cfg.scale, .5+.1*float64(level))
			case 3:
				aphrisWant(t, r.cfg.scale, []float64{1.25, 1.3, 1.35, 1.4, 1.45, 1.5, 1.55, 1.7, 1.85, 2}[level-1])
				aphrisWant(t, r.cfg.slow, []float64{.2, .2, .2, .2, .2, .2, .4, .4, .4, .4}[level-1])
			}
		}
	}
}

func TestAphrisExitAndCost(t *testing.T) {
	for _, dead := range []bool{false, true} {
		op, r := aphrisTestOp(t, 2, 1, 1, 10, 3)
		rng := op.ensureProbRNG()
		cost := 2.
		v := &Verdict{}
		ctx := &EntityDeployContext{Cost: &cost, T: 0, Verdict: v}
		req := EntityDeploySpec{Position: [2]int{2, 1}, Direction: "Down"}
		place := func() {
			if _, err := (aphrisHandler{}).OnEntityDeploy(ctx, op, req); err != nil {
				t.Fatal(err)
			}
		}
		place()
		if cost != 2 || len(r.relays) != 0 || len(v.CostDenied) != 1 {
			t.Fatal("DP denial changed relay state")
		}
		cost = 9
		place()
		ctx.T = 35
		place()
		if cost != 6 || len(r.relays) != 0 || len(v.DeployRejected) != 1 {
			t.Fatal("cooldown failed")
		}
		ctx.T = 55
		place()
		if cost != 3 || len(r.relays) != 1 {
			t.Fatal("module 3 recharge failed")
		}
		op.sim = &simCtx{verdict: v, time: &ctx.T}
		if dead {
			op.take(op.hp + 1)
		} else {
			op.retreat()
		}
		if op.handlerState != nil || op.alive() || len(r.relays) != 0 || rng.draws != 0 {
			t.Fatalf("state leak on death=%t, draws=%d", dead, rng.draws)
		}
	}
}

type aphrisTestAttack struct{ res *float64 }

func (aphrisTestAttack) CharID() string { return "test_ally" }
func (a aphrisTestAttack) PerformAttack(_ *operator, _ []*operator, enemies []*enemy, _, _ float64, _ *Verdict) bool {
	*a.res = enemies[0].res()
	return false
}
func TestAphrisOverrideIsolation(t *testing.T) {
	op, r := aphrisTestOp(t, 2, 1, 1, 10, 0)
	ctx := &simCtx{}
	ally := &operator{hp: 1, cell: [2]float64{2, 1}, sim: ctx}
	target := aphrisEnemy(3, 1)
	target.sim = ctx
	var got float64
	a := aphrisAllyAttack{aphrisTestAttack{&got}, r.penetration(ally)}
	a.PerformAttack(ally, nil, []*enemy{target}, 100, 0, nil)
	aphrisWant(t, got, 40)
	aphrisWant(t, target.res(), 50)
	op.retreat()
	aphrisWant(t, r.penetration(ally), 0)
	if ally.ensureProbRNG().draws != 0 {
		t.Fatal("unexpected draw")
	}
}
