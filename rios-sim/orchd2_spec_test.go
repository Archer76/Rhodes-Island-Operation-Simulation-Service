package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestOrchd2S2VolleyEndBurstT1PowerBottleAndS3Pierce(t *testing.T) {
	st := &OperatorStats{CharID: orchd2CharID, Elite: 2, Level: 60, Potential: 1}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg, err := parseOrchd2Config(src)
	if err != nil {
		t.Fatalf("parseOrchd2Config(S2): %v", err)
	}
	if cfg.T1PowerCount != 50 || math.Abs(cfg.T1PowerScale-1.15) > 1e-6 || math.Abs(cfg.S2LoopScale-1.8) > 1e-6 || math.Abs(cfg.S2EndScale-3.0) > 1e-6 {
		t.Fatalf("unexpected orchd2 S2 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	op := &operator{
		spec: OperatorSpec{
			Name: "焰狐龙梓兰", CharID: orchd2CharID, ATK: 1000, MaxHP: 1800,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{orchd2SourceKey: rawSrc},
		},
		cell: [2]float64{1, 1}, hp: 1800,
	}
	if err := (orchd2Handler{}).OnDeploy(op, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}
	op.skillActive = true
	(orchd2Handler{}).OnSkillActivate(op, 0.5, false, nil)
	rt, _ := getOperatorState[Orchd2Runtime](op)
	if rt.PowerAttacksLeft != 50 {
		t.Fatalf("expected T1 50 power bottle stacks on first skill, got %d", rt.PowerAttacksLeft)
	}

	// 推进 3 轮飞行射击（3+4+5=12 支箭，每支 1000*1.8*1.15 = 2070）
	e := &enemy{spec: SpawnSpec{Name: "Boss", HP: 50000, DEF: 0, RES: 0}, hp: 50000, position: [2]float64{2, 1}, deathTime: -1}
	v := &Verdict{}
	(orchd2Handler{}).Tick([]*operator{op}, []*enemy{e}, 3.1, 3.6, &Spec{}, v)
	expectedVolley := 12.0 * (1000.0 * 1.8 * 1.15)
	if math.Abs(v.DamageDealt-expectedVolley) > 5.0 {
		t.Fatalf("expected S2 12-arrow volley dmg %.1f, got %.1f", expectedVolley, v.DamageDealt)
	}
	// 技能结束落地 300% * 1.15 = 3450
	op.skillActive = false
	(orchd2Handler{}).Tick([]*operator{op}, []*enemy{e}, 0.1, 4.7, &Spec{}, v)
	expectedTotal := expectedVolley + 1000.0*3.0*1.15
	if math.Abs(v.DamageDealt-expectedTotal) > 5.0 {
		t.Fatalf("expected S2 total dmg %.1f after landing burst, got %.1f", expectedTotal, v.DamageDealt)
	}
	if rt.PowerAttacksLeft != 37 {
		t.Fatalf("expected 50-13=37 power bottle stacks remaining, got %d", rt.PowerAttacksLeft)
	}
}
