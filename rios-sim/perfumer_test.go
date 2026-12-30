package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func TestPerfumerProductionHealing(t *testing.T) {
	roster, err := json.Marshal(writeTempRoster(t, `[{"charId":"char_181_flower","name":"调香师","elite":2,"level":70,"potential":1,"mainSkillLvl":7}]`))
	if err != nil {
		t.Fatal(err)
	}
	plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"调香师","position":[4,2],"direction":"Left","time":20,"skill":2}]}`)
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: plan, Roster: roster, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err := json.Unmarshal(mustJSON(built.Spec), &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Operators) != 1 {
		t.Fatalf("operators %d", len(spec.Operators))
	}
	p := spec.Operators[0]
	if !p.Heals || p.HealTargets != 3 || p.GlobalRegenATKRatio != .05 || p.ATK <= 0 {
		t.Fatalf("healer=%v targets=%d regen=%v atk=%v", p.Heals, p.HealTargets, p.GlobalRegenATKRatio, p.ATK)
	}
	if v, err := runSim(&spec); err != nil || v.Deployed != 1 || v.DamageDealt != 0 {
		t.Fatalf("runSim err=%v verdict=%+v", err, v)
	}

	// Use the same built operator and its actual range in a controlled encounter.
	owner := &operator{spec: p, hp: p.MaxHP, cell: [2]float64{float64(p.Cell[0]), float64(p.Cell[1])}, attackTimer: p.AttackInterval}
	ops := []*operator{owner}
	for _, cell := range p.Range {
		if cell == p.Cell {
			continue
		}
		ops = append(ops, &operator{spec: OperatorSpec{MaxHP: 5000, AttackInterval: 100}, hp: 1000, cell: [2]float64{float64(cell[0]), float64(cell[1])}})
		if len(ops) == 4 {
			break
		}
	}
	if len(ops) != 4 {
		t.Fatalf("insufficient range %v", p.Range)
	}
	distant := &operator{spec: OperatorSpec{MaxHP: 5000, AttackInterval: 100}, hp: 1000, cell: [2]float64{99, 99}}
	ops = append(ops, distant)
	e := &enemy{hp: 5000, position: ops[1].cell}
	v := &Verdict{}
	if err := operatorsAttackFrame(ops, []*enemy{e}, 0, &spec, v); err != nil {
		t.Fatal(err)
	}
	for _, ally := range ops[1:4] {
		if math.Abs(ally.hp-1000-p.ATK) > 1e-8 {
			t.Fatalf("direct heal hp=%v atk=%v", ally.hp, p.ATK)
		}
	}
	if distant.hp != 1000 || e.hp != 5000 || v.DamageDealt != 0 {
		t.Fatalf("distant hp=%v enemy hp=%v damage=%v", distant.hp, e.hp, v.DamageDealt)
	}
	for i := 0; i < gameLogicFPS; i++ {
		regenAuraTick(ops, gameLogicDT)
	}
	for _, ally := range ops[1:] {
		want := 1000 + .05*p.ATK
		if ally != distant {
			want += p.ATK
		}
		if math.Abs(ally.hp-want) > 1e-8 {
			t.Fatalf("regen hp=%v want %v", ally.hp, want)
		}
	}
	owner.retreated = true
	before := distant.hp
	regenAuraTick(ops, 1)
	if distant.hp != before {
		t.Fatal("regen persisted after retreat")
	}
}

func TestPerfumerModuleY3Healing(t *testing.T) {
	cases := []struct {
		name      string
		modLv     int
		pot       int
		wantRatio float64
	}{
		{name: "mod1_pot1", modLv: 1, pot: 1, wantRatio: 0.05},
		{name: "mod1_pot6", modLv: 1, pot: 6, wantRatio: 0.055},
		{name: "mod2_pot1", modLv: 2, pot: 1, wantRatio: 0.06},
		{name: "mod2_pot6", modLv: 2, pot: 6, wantRatio: 0.065},
		{name: "mod3_pot1", modLv: 3, pot: 1, wantRatio: 0.065},
		{name: "mod3_pot6", modLv: 3, pot: 6, wantRatio: 0.07},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := fmt.Sprintf(`[{"charId":"char_181_flower","name":"调香师","elite":2,"level":40,"potential":%d,"trust":100,"module":"uniequip_002_flower","module_level":%d,"mainSkillLvl":7}]`, tc.pot, tc.modLv)
			roster, err := json.Marshal(writeTempRoster(t, entry))
			if err != nil {
				t.Fatal(err)
			}
			plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"调香师","position":[4,2],"direction":"Left","time":20,"skill":2}]}`)
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: plan, Roster: roster, AllowSkills: true})
			if err != nil {
				t.Fatal(err)
			}
			var spec Spec
			if err := json.Unmarshal(mustJSON(built.Spec), &spec); err != nil {
				t.Fatal(err)
			}
			p := spec.Operators[0]
			if !p.Heals || p.HealTargets != 4 || math.Abs(p.GlobalRegenATKRatio-tc.wantRatio) > 1e-9 {
				t.Fatalf("got heals=%v targets=%d regen=%v want 4 / %v", p.Heals, p.HealTargets, p.GlobalRegenATKRatio, tc.wantRatio)
			}
			if tc.modLv != 3 || tc.pot != 6 {
				return
			}
			// E2 Lv40 Pot6 Y3: verify 4-target direct heal (5th wounded ally in range skipped) + 7% ATK/s global regen.
			owner := &operator{spec: p, hp: p.MaxHP, cell: [2]float64{float64(p.Cell[0]), float64(p.Cell[1])}, attackTimer: p.AttackInterval}
			ops := []*operator{owner}
			for idx, cell := range p.Range {
				if cell == p.Cell {
					continue
				}
				// Make 5th ally slightly healthier so lowest-HP-ratio picks the first 4.
				hp := 1000.0
				if len(ops) == 5 {
					hp = 2000.0
				}
				ops = append(ops, &operator{spec: OperatorSpec{MaxHP: 5000, AttackInterval: 100}, hp: hp, cell: [2]float64{float64(cell[0]), float64(cell[1])}})
				if idx >= 0 && len(ops) == 6 {
					break
				}
			}
			if len(ops) != 6 {
				t.Fatalf("need 5 in-range allies, got %d", len(ops)-1)
			}
			distant := &operator{spec: OperatorSpec{MaxHP: 5000, AttackInterval: 100}, hp: 1000, cell: [2]float64{99, 99}}
			ops = append(ops, distant)
			e := &enemy{hp: 5000, position: ops[1].cell}
			v := &Verdict{}
			if err := operatorsAttackFrame(ops, []*enemy{e}, 0, &spec, v); err != nil {
				t.Fatal(err)
			}
			for i, ally := range ops[1:5] {
				if math.Abs(ally.hp-1000-p.ATK) > 1e-8 {
					t.Fatalf("ally %d direct heal hp=%v want %v", i, ally.hp, 1000+p.ATK)
				}
			}
			if ops[5].hp != 2000 || distant.hp != 1000 || e.hp != 5000 || v.DamageDealt != 0 {
				t.Fatalf("5th=%v distant=%v enemy=%v dmg=%v", ops[5].hp, distant.hp, e.hp, v.DamageDealt)
			}
			for i := 0; i < gameLogicFPS; i++ {
				regenAuraTick(ops, gameLogicDT)
			}
			if math.Abs(distant.hp-(1000+0.07*p.ATK)) > 1e-8 {
				t.Fatalf("distant regen hp=%v want %v", distant.hp, 1000+0.07*p.ATK)
			}
		})
	}
}
