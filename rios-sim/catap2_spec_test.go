package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildCatap2TestSpec(t *testing.T, slot int, module string, level, elite, potential int) Spec {
	t.Helper()
	entry := map[string]any{
		"charId": catap2CharID, "name": "雷狼龙S空爆", "elite": elite, "level": []int{50, 70, 80}[elite],
		"potential": potential, "mainSkillLvl": 7, "module": module, "module_level": level,
	}
	data, err := json.Marshal([]any{entry})
	if err != nil {
		t.Fatal(err)
	}
	roster, err := json.Marshal(writeTempRoster(t, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"雷狼龙S空爆","position":[4,2],"direction":"Left","time":0,"skill":%d,"auto_skill":true}]}`, slot)
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Operators) != 1 || spec.Operators[0].Skill == nil {
		t.Fatalf("expected a single operator with a bound skill, got %+v", spec.Operators)
	}
	return spec
}

func TestCatap2ModuleAndSkillAudit(t *testing.T) {
	for _, slot := range []int{1, 2} {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module_level_%d", slot, level), func(t *testing.T) {
				module := catap2ModuleID
				if level == 0 {
					module = catap2BadgeID // INITIAL badge has no battle levels.
				}
				spec := buildCatap2TestSpec(t, slot, module, level, 2, 5)
				if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
					t.Fatalf("unexpected source gaps: %+v", gaps)
				}
				op := spec.Operators[0]
				src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op, catap2SourceKey)
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := decodeCatap2(src)
				if err != nil {
					t.Fatal(err)
				}
				wantAtk := []float64{0, 0, .03, .04}[level]
				wantHP := []float64{0, 200, 250, 280}[level]
				wantDEF := []float64{0, 40, 50, 55}[level]
				if cfg.atkPerCharge != wantAtk || cfg.durationPerCharge != .5 ||
					cfg.atkPerDP != ([]float64{0, .02, .02, .02})[level] ||
					op.MaxHP != 3010+wantHP || op.DEF != 407+wantDEF {
					t.Fatalf("bad module, talent, or stats: cfg=%+v HP=%.1f DEF=%.1f", cfg, op.MaxHP, op.DEF)
				}
				if op.Skill.MaxCharge != 5 || op.Skill.SPCost != 2 || op.Skill.Duration != 4 {
					t.Fatalf("unexpected skill charge/duration: %+v", op.Skill)
				}
				if slot == 1 && (cfg.cost != 20 || cfg.s1ArtsScale != .26 || op.Active.AttackTiming.BaseAttackTime != 2.5) {
					t.Fatalf("unexpected S1: %+v timing=%+v", cfg, op.Active.AttackTiming)
				}
				if slot == 2 && (cfg.cost != 5 || cfg.retriggerCost != 10 || cfg.s2PhysicalScale != 2.8 ||
					cfg.s2ArtsScale != 1.1 || cfg.s2Atk != .85 || cfg.s2Def != .85) {
					t.Fatalf("unexpected S2: %+v", cfg)
				}
				src.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"unknown_test_key","value":1}]}`)
				gaps := catap2Gaps(src, op.Name, 0)
				if len(gaps) == 0 || gaps[0].Key != "unknown_test_key" {
					t.Fatalf("unknown key passed the audit: %+v", gaps)
				}
			})
		}
	}
}

func TestCatap2ChargeAndActivation(t *testing.T) {
	spec := buildCatap2TestSpec(t, 2, catap2ModuleID, 3, 2, 5)
	op := &operator{spec: spec.Operators[0], hp: spec.Operators[0].MaxHP, autoSkill: true}
	h := catap2Handler{}
	if err := h.OnDeploy(op, &spec, 0, nil); err != nil {
		t.Fatal(err)
	}
	state, _ := getOperatorState[catap2State](op)
	ops := []*operator{op}
	dp := 5.0
	catap2SkillTickFrame(ops, 0, &spec, &dp, &Verdict{})
	if dp != 5 || op.skillActive {
		t.Fatalf("zero-charge activation: dp=%v active=%t", dp, op.skillActive)
	}
	for range 20 {
		catap2SPOnAttack(op)
	}
	if op.sp != 10 {
		t.Fatalf("SP = %v, want 10", op.sp)
	}
	dp = 4
	catap2SkillTickFrame(ops, 0, &spec, &dp, &Verdict{})
	if dp != 4 || op.sp != 10 || op.skillActive || !op.autoSkill {
		t.Fatalf("insufficient-DP attempt: dp=%v SP=%v active=%t", dp, op.sp, op.skillActive)
	}
	dp = 5
	catap2SkillTickFrame(ops, 0, &spec, &dp, &Verdict{})
	if dp != 0 || op.sp != 0 || state.charges != 5 || op.skillTimer != 14 {
		t.Fatalf("paid opening: dp=%v SP=%v charges=%d duration=%v", dp, op.sp, state.charges, op.skillTimer)
	}
	if math.Abs(op.atk()-op.spec.ATK*2.15) > 1e-6 || math.Abs(op.defense()-op.spec.DEF*1.85) > 1e-6 {
		t.Fatalf("S2 panels ATK=%v DEF=%v", op.atk(), op.defense())
	}
	if math.Abs(state.activationATKBonus()-.30) > 1e-9 ||
		h.ModifyIncomingDamageTyped(op, 100, "PHYSICAL", nil, .2, nil) != 50 ||
		h.ModifyIncomingDamageTyped(op, 100, "TRUE", nil, .2, nil) != 100 ||
		h.ModifyIncomingDamageTyped(op, 100, "MAGIC", nil, .3, nil) != 100 {
		t.Fatal("unexpected module or guard-point effect")
	}
	h.OnExit(op, 0, nil)
	if _, ok := getOperatorState[catap2State](op); ok {
		t.Fatal("operator state survived exit")
	}
}

func TestCatap2ProductionCombat(t *testing.T) {
	for _, slot := range []int{1, 2} {
		t.Run(fmt.Sprintf("S%d", slot), func(t *testing.T) {
			spec := buildCatap2TestSpec(t, slot, catap2ModuleID, 1, 2, 5)
			spec.MaxTime, spec.CostTime = 15, 1e9
			spec.Deploys[0].AutoSkill = false
			op := spec.Operators[0]
			// Four ordinary attacks grant two charges before the manual opening.
			spec.SkillUses = []SkillUseSpec{{Time: 6, Cell: op.Cell}}
			if slot == 2 {
				spec.SkillUses = append(spec.SkillUses, SkillUseSpec{Time: 12, Cell: op.Cell})
			}
			spec.Spawns = nil
			for i, x := range []float64{4, 2} {
				specimen := SpawnSpec{
					Name: []string{"near", "extended"}[i], EnemyID: "enemy_dummy", HP: 999999, DEF: 100, RES: 25, MoveSpeed: .01, Interval: 99,
					Weight: 1, LifeCost: 1, DamageType: "PHYSICAL",
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{x, 2}, {x + 1, 2}}, Length: 1}},
				}
				spec.Spawns = append(spec.Spawns, specimen)
			}
			// Read the actual remaining DP through the next deployment request.
			probe := OperatorSpec{Name: "probe", CharID: "test_dp_probe", Cell: [2]int{1, 1}, MaxHP: 1000, AttackInterval: 1, DeployCost: 50}
			spec.Operators = append(spec.Operators, probe)
			spec.Deploys = append(spec.Deploys, DeploySpec{Time: 14.5, Index: 1, CharID: probe.CharID, Cost: 50})
			run := func(budget, remaining float64) *Verdict {
				t.Helper()
				spec.CostInit = float64(spec.Deploys[0].Cost) + budget
				v, err := runSim(&spec)
				if err != nil || v == nil {
					t.Fatalf("runSim failed: %v", err)
				}
				if len(v.CostDenied) != 1 || v.CostDenied[0][3] != remaining {
					t.Fatalf("budget %.0f expected remaining %.0f, got %v", budget, remaining, v.CostDenied)
				}
				return v
			}
			cost := []float64{20, 5}[slot-1]
			low := run(cost-1, cost-1)
			if low.DamageDealt <= 0 {
				t.Fatal("no ordinary attacks")
			}
			for _, ev := range low.Events {
				if ev.Kind == "skill" || ev.Damage != nil {
					t.Fatalf("unpaid skill event %+v", ev)
				}
			}
			budget := cost
			if slot == 2 {
				short := run(14, 9)
				for _, ev := range short.Events {
					if ev.Kind == "catap2_finish" {
						t.Fatal("finisher fired without 10 DP")
					}
				}
				budget += 10
			}
			v := run(budget, 0)
			counts := map[string]int{}
			for _, ev := range v.Events {
				if ev.Damage == nil || ev.Damage.Target != "extended" {
					continue
				}
				d := ev.Damage
				counts[ev.Kind+"_"+d.DamageType]++
				power := op.ATK * 1.2
				scale := 1.0
				if slot == 2 {
					power = op.ATK * 1.95
					if ev.Kind == "catap2_finish" {
						power = op.ATK * 2.05
						scale = 2.8
						if d.DamageType == "MAGIC" {
							scale = 1.1
						}
						if ev.T != 12 {
							t.Fatalf("unexpected retrigger at %v", ev.T)
						}
					}
				} else if d.DamageType == "MAGIC" {
					scale = .26
				}
				want := power*scale - 100
				if d.DamageType == "MAGIC" {
					want = power * scale * .75
				}
				if math.Abs(d.Dealt-want) > 1e-6 {
					t.Fatalf("%s %s damage=%v want=%v", ev.Kind, d.DamageType, d.Dealt, want)
				}
			}
			if slot == 1 {
				// 8s duration permits three swings (5,10,5) at 2.5s intervals.
				for _, kind := range []string{"MAGIC", "PHYSICAL"} {
					if counts["catap2_morph_"+kind] != 5 || counts["catap2_combo_"+kind] != 20 {
						t.Fatalf("S1 extended hits: %v", counts)
					}
				}
			} else if counts["catap2_morph_PHYSICAL"] != 1 || counts["catap2_finish_PHYSICAL"] != 1 || counts["catap2_finish_MAGIC"] != 2 {
				t.Fatalf("S2 extended hits: %v", counts)
			}
		})
	}
}

func TestCatap2ProductionS2GuardAndAutomaticFinish(t *testing.T) {
	spec := buildCatap2TestSpec(t, 2, catap2ModuleID, 1, 2, 5)
	spec.MaxTime, spec.CostTime = 7, 1e9
	spec.CostInit = float64(spec.Deploys[0].Cost) + 15
	spec.Deploys[0].AutoSkill = false
	spec.SkillUses = []SkillUseSpec{{Time: 6, Cell: spec.Operators[0].Cell}}
	// With 3210 HP, a 7000 ATK strike is lethal even at half damage
	// unless S2 also increases DEF from 447 to 826.95.
	spec.Spawns = []SpawnSpec{{
		Name: "attacker", EnemyID: "enemy_dummy", HP: 999999, ATK: 7000, MoveSpeed: .01,
		Weight: 1, LifeCost: 1, DamageType: "PHYSICAL",
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 2}, {5, 2}}, Length: 1}},
	}}
	for _, tc := range []struct {
		interval float64
		deaths   int
	}{{6.2, 0}, {6.4, 1}} {
		spec.Spawns[0].Interval = tc.interval
		v, err := runSim(&spec)
		if err != nil {
			t.Fatal(err)
		}
		if v.OperatorDeaths != tc.deaths {
			t.Fatalf("strike at %.1f: deaths=%d events=%+v", tc.interval, v.OperatorDeaths, v.Events)
		}
	}
	spec.MaxTime = 9
	spec.Spawns[0].Interval = 99
	spec.Deploys[0].AutoSkill = true
	spec.SkillUses = nil
	v, err := runSim(&spec)
	if err != nil {
		t.Fatal(err)
	}
	var opening, finish float64
	for _, ev := range v.Events {
		switch ev.Kind {
		case "catap2_morph":
			opening = ev.T
		case "catap2_finish":
			finish = ev.T
		}
	}
	if opening == 0 || math.Abs(finish-opening-(6-gameLogicDT)) > 1e-6 {
		t.Fatalf("expected automatic finisher on last frame of one-charge S2, opening=%v finish=%v", opening, finish)
	}
	// S2's ordinary attacks use the same ATK bonus as its opening.
	// Two before activation, four while active, one physical and one Arts burst.
	base := spec.Operators[0].ATK
	want := base * (2 + 5*1.95 + 2.05*(2.8+1.1))
	if math.Abs(v.DamageDealt-want) > 1e-6 {
		t.Fatalf("damage including S2 normal attacks=%v want=%v", v.DamageDealt, want)
	}
}
