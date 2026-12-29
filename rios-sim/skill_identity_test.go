package main

import (
	"encoding/json"
	"testing"

	"rios-sim/core"
)

func TestManualSkillDeploymentIdentity(t *testing.T) {
	cell := [2]int{1, 1}
	for _, tc := range []struct {
		name, first, second, requested string
		at                             float64
		occurrence                     int
		wantSkill                      bool
	}{
		{"dead occupant", "A", "B", "A", 2, 0, false},
		{"delayed deployment", "B", "A", "A", .2, 0, false},
		{"first stint expired", "A", "A", "A", 2, 1, false},
		{"reused object", "A", "A", "A", 2, 1, false},
		{"reused object second", "A", "A", "A", 2, 2, true},
		{"reused object sorted", "A", "A", "A", 2, 1, true},
		{"second stint by time", "A", "A", "A", 2, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := deploymentPrimitiveSpec(3)
			first, second := 0.0, 1.5
			addDeploymentPrimitive(s, tc.first, tc.first, cell, first, 0)
			addDeploymentPrimitive(s, tc.second, tc.second, cell, second, 0)
			if tc.name == "reused object" || tc.name == "reused object second" || tc.name == "reused object sorted" {
				s.Operators = s.Operators[:1]
				s.Deploys[1].Index = 0
			}
			for i := range s.Operators {
				s.Operators[i].Skill = &SkillSpec{SPType: spAuto, SPCost: 1, InitSP: 1, MaxCharge: 1, Duration: 10}
			}
			if tc.name == "dead occupant" {
				s.RangedEnemies = true
				s.Spawns = append([]SpawnSpec{{Time: 0, Name: "attacker", HP: 1000, ATK: 2000, ApplyWay: "RANGED", AttackRange: 2, Interval: 1, DamageType: "TRUE", MoveSpeed: 0, Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {3, 1}}, Length: 1}}}}, s.Spawns...)
			} else {
				s.Retreats = []RetreatSpec{{Operator: tc.first, Time: .5}}
			}
			plan := PlayPlan{Stage: s.Stage, Deploys: []DeployOrder{{Operator: tc.first, Time: &first, Position: cell}, {Operator: tc.second, Time: &second, Position: cell}}, Skills: []SkillOrder{{Operator: tc.requested, Occurrence: tc.occurrence, Time: tc.at}}}
			if tc.name == "reused object sorted" {
				s.Deploys[0], s.Deploys[1] = s.Deploys[1], s.Deploys[0]
				plan.Deploys[0], plan.Deploys[1] = plan.Deploys[1], plan.Deploys[0]
			}
			if err := plan.Validate(); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(mustJSON(BuildSkillUses(plan)), &s.SkillUses); err != nil {
				t.Fatal(err)
			}
			v, err := runSim(s)
			if err != nil {
				t.Fatal(err)
			}
			if mrCountEvents(v, "deploy") != 2 || (tc.name == "dead occupant" && !mrHasEvent(v, "death")) {
				t.Fatalf("fixture did not reuse cell: %+v %+v", v.Events, v.DeployRejected)
			}
			if mrHasEvent(v, "skill") != tc.wantSkill || mrHasEvent(v, "skill_missed") == tc.wantSkill {
				t.Fatalf("events=%+v", v.Events)
			}
		})
	}
}

func TestManualSkillDeviceIdentity(t *testing.T) {
	cell := [2]int{3, 2}
	plan := PlayPlan{Deploys: []DeployOrder{{Operator: "A", Position: cell}}, Skills: []SkillOrder{{Operator: "A", Time: 1}}, DeviceSkills: []core.DeviceSkillOrder{{Cell: cell, Time: 2}}}
	uses := BuildSkillUses(plan)
	op := &operator{deploymentRow: 1, spec: OperatorSpec{Name: "A"}, cell: [2]float64{3, 2}, hp: 100}
	ops := []*operator{op}
	cost := 30.0
	ctx := &simCtx{ops: &ops, objs: &ops, cost: &cost}
	if ctx.requestSkill(uses[1], 2) || op.skillReq {
		t.Fatal("missing device triggered operator")
	}
	cfg := act2MainMechConfig{Enabled: true, WeakNodes: [][2]int{cell}}
	(act2MainBattleHook{}).OnBattleStart(ctx, &Spec{MechConfig: map[string]json.RawMessage{act2MainID: mustJSON(cfg)}})
	if !ctx.requestSkill(uses[0], 1) || !op.skillReq || cost != 30 {
		t.Fatal("device consumed operator request")
	}
	op.skillReq = false
	if !ctx.requestSkill(uses[1], 2) || op.skillReq || cost != 20 {
		t.Fatal("device request did not activate device alone")
	}
	legacy := SkillUseSpec{Cell: cell, Time: 3}
	if !ctx.requestSkill(legacy, 3) || op.skillReq || cost != 10 {
		t.Fatal("legacy cell-only dispatch changed")
	}
}

func TestSkillOccurrencePlanJSON(t *testing.T) {
	plan := map[string]json.RawMessage{
		"stage": mustJSON("test"),
		"deploys": mustJSON([]map[string]any{
			{"operator": "A", "position": [2]int{1, 1}, "time": 0},
			{"operator": "A", "position": [2]int{2, 1}, "time": 5},
		}),
	}
	for _, occ := range []int{-1, 0, 1, 2, 3} {
		plan["skills"] = mustJSON([]map[string]any{{"operator": "A", "time": 9, "occurrence": occ}})
		parsed, err := ParsePlan(plan)
		if occ < 1 || occ > 2 {
			if err == nil {
				t.Fatalf("invalid occurrence %d accepted", occ)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		u := BuildSkillUses(parsed)[0]
		if u.DeployIndex == nil || *u.DeployIndex != occ-1 || u.Cell[0] != occ {
			t.Fatalf("lost occurrence: %+v", u)
		}
	}
}
