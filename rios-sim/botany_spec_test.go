package main

import (
	"encoding/json"
	"fmt"

	"testing"
)

func botanyFixture(t *testing.T, elite, level, pot, slot, skillLvl int, mod string, modLvl int) (*operator, *BotanyRuntime, *simCtx) {
	t.Helper()
	st := &OperatorStats{
		CharID:      botanyCharID,
		Elite:       elite,
		Level:       level,
		Potential:   pot,
		Module:      mod,
		ModuleLevel: modLvl,
	}
	row := DeployRow{
		Skill:     slot,
		Position:  [2]int{2, 2},
		Direction: "Right",
	}
	src, err := buildPluginSourceSpec(st, row, skillLvl)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	raw, err := json.Marshal(src)
	if err != nil {
		t.Fatalf("marshal src: %v", err)
	}
	ctx := &simCtx{time: new(float64), verdict: &Verdict{}, spec: &Spec{}}
	op := &operator{
		hp:   3000,
		cell: [2]float64{2, 2},
		sim:  ctx,
		spec: OperatorSpec{
			CharID:        botanyCharID,
			Name:          "伯塔尼",
			ATK:           600,
			DEF:           500,
			MaxHP:         3000,
			BlockCnt:      3,
			DamageType:    "MAGIC",
			CustomSources: map[string]json.RawMessage{botanySourceKey: raw},
		},
	}
	if err := (botanyHandler{}).OnDeploy(op, ctx.spec, 0, ctx.verdict); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	rt, ok := getOperatorState[BotanyRuntime](op)
	if !ok {
		t.Fatalf("missing BotanyRuntime after OnDeploy")
	}
	return op, rt, ctx
}

func TestBotanyProductionAllCombos(t *testing.T) {
	for _, mod := range []string{"", botanyModuleXID} {
		for ml := 1; ml <= 3; ml++ {
			if mod == "" && ml > 1 {
				break
			}
			for slot := 1; slot <= 2; slot++ {
				name := fmt.Sprintf("nomod_S%d", slot)
				if mod != "" {
					name = fmt.Sprintf("%s_lv%d_S%d", mod, ml, slot)
				}
				t.Run(name, func(t *testing.T) {
					entry := map[string]any{
						"charId":       botanyCharID,
						"name":         "伯塔尼",
						"elite":        2,
						"level":        80,
						"potential":    6,
						"mainSkillLvl": 7,
					}
					if mod != "" {
						entry["module"] = mod
						entry["moduleLevel"] = ml
					}
					data, _ := json.Marshal([]any{entry})
					roster, _ := json.Marshal(writeTempRoster(t, string(data)))
					plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"伯塔尼","position":[3,1],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
					built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Plan: json.RawMessage(plan), Roster: roster, AllowSkills: true})
					if err != nil {
						t.Fatalf("BuildSpecFull: %v", err)
					}
					raw, err := json.Marshal(built.Spec)
					if err != nil {
						t.Fatalf("marshal spec: %v", err)
					}
					var spec Spec
					if err := json.Unmarshal(raw, &spec); err != nil {
						t.Fatalf("unmarshal spec: %v", err)
					}
					if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
						t.Fatalf("unexpected gaps: %+v", gaps)
					}
					if len(spec.Operators[0].Placeholders) != 0 {
						t.Fatalf("unexpected placeholders: %+v", spec.Operators[0].Placeholders)
					}
					v, err := runSim(&spec)
					if err != nil || v == nil {
						t.Fatalf("runSim failed: %v", err)
					}
					if v.DamageDealt <= 0 {
						t.Fatal("no combat damage")
					}
					used := false
					for _, ev := range v.Events {
						if ev.Kind == "skill" && ev.Who == "伯塔尼" {
							used = true
							break
						}
					}
					if !used {
						t.Fatalf("expected skill activation event, rejected=%v", v.DeployRejected)
					}
				})
			}
		}
	}
}

func TestBotanyStrictClaimSpecRejectsUnknownKeys(t *testing.T) {
	src := &PluginSourceSpec{
		CharID:              botanyCharID,
		ConsumerImplemented: true,
		Slot:                2,
		SkillID:             "skchr_botany_2",
		ModuleID:            "uniequip_999_fake",
		ModuleTraitOverride: json.RawMessage(`{"blackboard":[{"key":"unknown_trait_key","value":1}]}`),
		OperatorSkill: &PluginSourceLevel{
			ID:    "skchr_botany_2",
			Level: 10,
			Raw:   json.RawMessage(`{"blackboard":[{"key":"attack@max_target","value":5},{"key":"unexpected_key","value":2}]}`),
		},
	}
	gaps := pluginAuditGaps(src, "伯塔尼", 0, true, botanyClaimSpec)
	if len(gaps) != 3 {
		t.Fatalf("expected 3 gaps (unknown trait key, unrecognized module, unexpected skill key), got %d: %+v", len(gaps), gaps)
	}
}
func TestBotanyBurst(t *testing.T) {
	for ml := 0; ml <= 3; ml++ {
		mod := ""
		if ml > 0 {
			mod = botanyModuleXID
		}
		o, r, ctx := botanyFixture(t, 2, 80, 1, 2, 10, mod, ml)
		ctx.ops = &[]*operator{o}
		o.spec.Range = [][2]int{{3, 2}}
		o.skillActive = true
		burst := func(x float64) *enemy {
			e := &enemy{hp: 50000, rebornAt: -1, deathTime: -1, sim: ctx, position: [2]float64{x, 2}}
			if !e.applyElementDamage(elemWater, 1000, nil, 0) {
				t.Fatal("no burst")
			}
			e.tickElementBurst(1, 1)
			return e
		}
		if burst(9).element.cool[elemWater] != 7 || r.Stacks != 0 {
			t.Fatal("outside range")
		}
		for i := 0; i < 5; i++ {
			if burst(3).element.cool[elemWater] != 6.75 {
				t.Fatal("cooldown")
			}
		}
		if r.Stacks != []int{3, 3, 3, 4}[ml] || r.Config.Speed != []float64{6, 6, 7, 7}[ml] {
			t.Fatalf("module %d: %+v", ml, r)
		}
		(botanyHandler{}).OnExit(o, 2, ctx.verdict)
		if _, ok := getOperatorState[BotanyRuntime](o); ok {
			t.Fatal("state survived exit")
		}
	}
}
func TestBotanyPackets(t *testing.T) {
	for _, slot := range []int{1, 2} {
		o, _, ctx := botanyFixture(t, 2, 80, 6, slot, 10, botanyModuleXID, 3)
		o.spec.Range = [][2]int{{3, 2}}
		es := []*enemy{}
		for i := 0; i < 3; i++ {
			es = append(es, &enemy{hp: 50000, rebornAt: -1, deathTime: -1, sim: ctx, position: [2]float64{3, 2}, spec: SpawnSpec{LevelType: "ELITE"}})
		}
		attack := func() {
			o.skillActive = true
			if !(botanyHandler{}).PerformAttack(o, nil, es, 200, 0, ctx.verdict) {
				t.Fatal("no attack")
			}
		}
		attack()
		if slot == 1 {
			if es[0].hp != 49680 || es[0].element.ep[elemWater] != 681.4 || o.skillActive {
				t.Fatalf("S1 hp=%v gauge=%+v", es[0].hp, es[0].element)
			}
			attack()
			if es[0].hp != 49460 {
				t.Fatal("repeated fresh bonus")
			}
		} else {
			for _, e := range es[:2] {
				if e.hp != 49500 || e.element.ep[elemWater] != 846.6 {
					t.Fatalf("S2 hp=%v gauge=%+v", e.hp, e.element)
				}
			}
			if es[2].hp != 50000 {
				t.Fatal("third target hit")
			}
		}
	}
}
