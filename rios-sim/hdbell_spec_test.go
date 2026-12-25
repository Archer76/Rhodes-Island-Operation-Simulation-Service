package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func hdbellFixture(t *testing.T, elite, level, pot, slot, skillLv int, dir string) (*operator, *hdbellRuntime, *simCtx) {
	t.Helper()
	st := &OperatorStats{
		CharID:    hdbellID,
		Elite:     elite,
		Level:     level,
		Potential: pot,
	}
	row := DeployRow{Skill: slot, Direction: dir, Position: [2]int{1, 2}}
	s, err := buildPluginSourceSpec(st, row, skillLv)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	r, err := hdbellDecode(s)
	if err != nil {
		t.Fatal(err)
	}

	const baseATK = 1000.0
	activeATK := baseATK
	activeBAT := 3.5
	if slot == 2 {
		activeATK = baseATK * (1 + r.s2Atk)
		activeBAT = 3.5 + r.s2BaseAttackTime
	}

	spec := &Spec{
		WalkableCells: [][2]int{
			{0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}, {7, 2},
			{1, 3}, {2, 3}, {3, 3},
		},
	}
	ctx := &simCtx{time: new(float64), verdict: &Verdict{}, spec: spec}
	o := &operator{
		hp:   2000,
		cell: [2]float64{1, 2},
		sim:  ctx,
		spec: OperatorSpec{
			CharID:         hdbellID,
			Name:           "行铃",
			ATK:            baseATK,
			DEF:            300,
			MaxHP:          2000,
			BlockCnt:       2,
			AttackInterval: 3.5,
			AttackTiming:   &AttackTimingSpec{BaseAttackTime: 3.5, ASPD: 100},
			DamageType:     "PHYSICAL",
			Range:          [][2]int{{1, 2}, {2, 2}},
			Skill: &SkillSpec{
				SPCost:      9,
				AutoTrigger: slot == 1,
				Infinite:    slot == 1,
				Duration:    36,
			},
			Active: &Profile{
				ATK:          activeATK,
				DamageType:   "PHYSICAL",
				Interval:     activeBAT,
				AttackTiming: &AttackTimingSpec{BaseAttackTime: activeBAT, ASPD: 100},
				TargetRange:  &TargetRangeSpec{Cells: s.SkillRangeAbsCells},
			},
			CustomSources: map[string]json.RawMessage{hdbellKey: raw},
		},
	}
	ctx.ops = &[]*operator{o}
	ctx.objs = ctx.ops
	if err := (hdbellHandler{}).OnDeploy(o, spec, 0, ctx.verdict); err != nil {
		t.Fatal(err)
	}
	rt, ok := getOperatorState[hdbellRuntime](o)
	if !ok {
		t.Fatal("missing hdbellRuntime after OnDeploy")
	}
	return o, rt, ctx
}

func TestHdbellAuditAndNegativeSource(t *testing.T) {
	// 全精英/全潜能/全技能组合零缺口
	cases := []struct {
		elite, level, pot, slot, skillLv int
	}{
		{0, 45, 1, 1, 1},
		{0, 45, 1, 1, 3},
		{0, 45, 1, 1, 4},
		{1, 60, 1, 1, 7},
		{1, 60, 5, 2, 7},
		{2, 70, 1, 1, 10},
		{2, 70, 5, 1, 10},
		{2, 70, 6, 2, 10},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("E%d_P%d_S%d_Lv%d", tc.elite, tc.pot, tc.slot, tc.skillLv), func(t *testing.T) {
			s, err := buildPluginSourceSpec(&OperatorStats{
				CharID:    hdbellID,
				Elite:     tc.elite,
				Level:     tc.level,
				Potential: tc.pot,
			}, DeployRow{Skill: tc.slot, Direction: "Right", Position: [2]int{1, 2}}, tc.skillLv)
			if err != nil {
				t.Fatal(err)
			}
			if gaps := hdbellGaps(s, "行铃", 0); len(gaps) > 0 {
				t.Fatalf("unexpected gaps: %+v", gaps)
			}
		})
	}

	// 非法 source 负面用例
	t.Run("nil_source", func(t *testing.T) {
		gaps := hdbellGaps(nil, "行铃", 0)
		if len(gaps) == 0 || gaps[0].ID != "hdbell.invalid_source" {
			t.Fatalf("expected hdbell.invalid_source for nil source, got %+v", gaps)
		}
	})
	t.Run("consumer_not_implemented", func(t *testing.T) {
		s, err := buildPluginSourceSpec(&OperatorStats{CharID: hdbellID, Elite: 2, Level: 70, Potential: 6}, DeployRow{Skill: 1}, 10)
		if err != nil {
			t.Fatal(err)
		}
		s.ConsumerImplemented = false
		gaps := hdbellGaps(s, "行铃", 0)
		found := false
		for _, g := range gaps {
			if g.ID == "hdbell.invalid_source" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected hdbell.invalid_source when ConsumerImplemented=false, got %+v", gaps)
		}
	})
	t.Run("illegal_module", func(t *testing.T) {
		s, err := buildPluginSourceSpec(&OperatorStats{CharID: hdbellID, Elite: 2, Level: 70, Potential: 6}, DeployRow{Skill: 2}, 10)
		if err != nil {
			t.Fatal(err)
		}
		s.ModuleID = "uniequip_999_fake"
		s.ModuleLevel = 1
		gaps := hdbellGaps(s, "行铃", 0)
		if len(gaps) == 0 {
			t.Fatalf("expected gaps for illegal module")
		}
	})
	t.Run("tampered_blackboard", func(t *testing.T) {
		s, err := buildPluginSourceSpec(&OperatorStats{CharID: hdbellID, Elite: 2, Level: 70, Potential: 6}, DeployRow{Skill: 1}, 10)
		if err != nil {
			t.Fatal(err)
		}
		s.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"atk_scale","value":9.9},{"key":"force","value":1.0},{"key":"projectile_range","value":0.5}]}`)
		gaps := hdbellGaps(s, "行铃", 0)
		found := false
		for _, g := range gaps {
			if g.ID == "hdbell.invalid_source" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected hdbell.invalid_source for tampered blackboard, got %+v", gaps)
		}
	})
}

func TestHdbellTalentDynamicATK(t *testing.T) {
	tests := []struct {
		elite, level, pot int
		wantBonus         float64
	}{
		{0, 45, 1, 0.00},
		{1, 60, 1, 0.08},
		{1, 60, 5, 0.10},
		{2, 70, 1, 0.10},
		{2, 70, 5, 0.12},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("E%d_P%d", tc.elite, tc.pot), func(t *testing.T) {
			o, _, ctx := hdbellFixture(t, tc.elite, tc.level, tc.pot, 1, 7, "Right")
			wantUnblocked := 1000.0 * (1.0 + tc.wantBonus)
			if got := o.atk(); math.Abs(got-wantUnblocked) > 1e-6 {
				t.Fatalf("unblocked ATK = %.4f, want %.4f", got, wantUnblocked)
			}

			blockerTarget := &enemy{hp: 5000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{1, 2}, blockedBy: o, spec: SpawnSpec{HP: 5000}}
			o.blocking = []*enemy{blockerTarget}
			if got := o.atk(); math.Abs(got-1000.0) > 1e-6 {
				t.Fatalf("blocked ATK = %.4f, want 1000.0", got)
			}

			// 阻挡敌人阵亡后天赋加成恢复
			blockerTarget.hp = 0
			if got := o.atk(); math.Abs(got-wantUnblocked) > 1e-6 {
				t.Fatalf("after blocked enemy died ATK = %.4f, want %.4f", got, wantUnblocked)
			}
		})
	}

	// S2 激活期间与天赋叠加（未阻挡 vs 阻挡）
	o2, _, ctx2 := hdbellFixture(t, 2, 70, 6, 2, 10, "Right")
	o2.skillActive = true
	// Lv10 S2 atk = +0.60, E2 P6 talent = +0.12 => 1000*(1+0.60+0.12) = 1720
	if got := o2.atk(); math.Abs(got-1720.0) > 1e-6 {
		t.Fatalf("S2 active unblocked ATK = %.4f, want 1720.0", got)
	}
	eBlk := &enemy{hp: 5000, sim: ctx2, deathTime: -1, rebornAt: -1, position: [2]float64{1, 2}, blockedBy: o2, spec: SpawnSpec{HP: 5000}}
	o2.blocking = []*enemy{eBlk}
	if got := o2.atk(); math.Abs(got-1600.0) > 1e-6 {
		t.Fatalf("S2 active blocked ATK = %.4f, want 1600.0", got)
	}
}

func TestHdbellS1PackBeastPushAndDamage(t *testing.T) {
	o, _, ctx := hdbellFixture(t, 2, 70, 6, 1, 10, "Right")
	o.skillActive = true

	// 两条路径上的地面敌人（重量 1，中等推力 force=1.0 可推开）+ 一个飞行敌人 + 一个偏离路径敌人
	eNear := &enemy{index: 0, hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "近敌", HP: 10000, DEF: 100, Weight: 1}}
	eFar := &enemy{index: 1, hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{5, 2}, spec: SpawnSpec{Name: "远敌", HP: 10000, DEF: 200, Weight: 1}}
	eFly := &enemy{index: 2, hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "飞敌", HP: 10000, IsFlying: true}}
	eSide := &enemy{index: 3, hp: 10000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{3, 3}, spec: SpawnSpec{Name: "旁敌", HP: 10000, Weight: 1}}
	enemies := []*enemy{eNear, eFar, eFly, eSide}
	ctx.enemies = &enemies

	v := &Verdict{}
	power := o.atk() // 1000 * 1.12 = 1120
	if !((hdbellHandler{}).PerformAttack(o, []*operator{o}, enemies, power, 10.0, v)) {
		t.Fatal("expected S1 PerformAttack to handle pack-beast strike")
	}

	// S1 Lv10 atk_scale = 2.4 => raw = 1120 * 2.4 = 2688
	wantNearDmg := 1120.0*2.4 - 100.0
	wantFarDmg := 1120.0*2.4 - 200.0
	if got := 10000 - eNear.hp; math.Abs(got-wantNearDmg) > 1e-6 {
		t.Fatalf("eNear damage = %.4f, want %.4f", got, wantNearDmg)
	}
	if got := 10000 - eFar.hp; math.Abs(got-wantFarDmg) > 1e-6 {
		t.Fatalf("eFar damage = %.4f, want %.4f", got, wantFarDmg)
	}
	if eFly.hp != 10000 {
		t.Fatalf("flying enemy should not be hit, hp=%.2f", eFly.hp)
	}
	if eSide.hp != 10000 {
		t.Fatalf("off-lane enemy should not be hit, hp=%.2f", eSide.hp)
	}
	if math.Abs(v.DamageDealt-(wantNearDmg+wantFarDmg)) > 1e-6 {
		t.Fatalf("verdict.DamageDealt = %.4f, want %.4f", v.DamageDealt, wantNearDmg+wantFarDmg)
	}

	// 验证推力位移已施加（朝右 +X 方向失衡速度 > 0）
	for _, e := range []*enemy{eNear, eFar} {
		if e.disp == nil || !e.disp.unbalanced || e.disp.vel[0] <= 0 || math.Abs(e.disp.vel[1]) > 1e-6 {
			t.Fatalf("%s expected positive X push velocity, got disp=%+v", e.spec.Name, e.disp)
		}
	}

	// 推进物理位移步进，确认位置确实向 +X 移动
	xNear0, xFar0 := eNear.position[0], eFar.position[0]
	for i := 0; i < 10; i++ {
		stepEnemyDisplacement(eNear, 1.0/30.0, 10.0+float64(i)/30.0, ctx, v)
		stepEnemyDisplacement(eFar, 1.0/30.0, 10.0+float64(i)/30.0, ctx, v)
	}
	if eNear.position[0] <= xNear0+0.1 || eFar.position[0] <= xFar0+0.1 {
		t.Fatalf("expected enemies pushed forward in +X: near %.3f->%.3f, far %.3f->%.3f", xNear0, eNear.position[0], xFar0, eFar.position[0])
	}

	// S1 强力击出手后应自动关闭
	if o.skillActive {
		t.Fatal("expected S1 to deactivate after pack-beast attack")
	}
}

func TestHdbellS2DistanceScaledDamageAndInterval(t *testing.T) {
	o, _, ctx := hdbellFixture(t, 2, 70, 6, 2, 10, "Right")
	if got := o.interval(); math.Abs(got-3.5) > 1e-6 {
		t.Fatalf("inactive interval = %.4f, want 3.5", got)
	}
	o.skillActive = true
	if got := o.interval(); math.Abs(got-3.0) > 1e-6 {
		t.Fatalf("S2 active interval = %.4f, want 3.0", got)
	}

	// 距离行铃 0, 1, 2, 3, 4, 5 格的 6 个敌人，验证倍率 1.00, 1.12, 1.24, 1.36, 1.48, 1.48（封顶）
	expectedScales := []float64{1.00, 1.12, 1.24, 1.36, 1.48, 1.48}
	enemies := make([]*enemy, 0, len(expectedScales)+1)
	for d := range expectedScales {
		enemies = append(enemies, &enemy{
			index:     d,
			hp:        20000,
			sim:       ctx,
			deathTime: -1,
			rebornAt:  -1,
			position:  [2]float64{1 + float64(d), 2},
			spec:      SpawnSpec{Name: fmt.Sprintf("d%d", d), HP: 20000, DEF: 100},
		})
	}
	eSide := &enemy{index: 99, hp: 20000, sim: ctx, deathTime: -1, rebornAt: -1, position: [2]float64{3, 3}, spec: SpawnSpec{Name: "side", HP: 20000}}
	enemies = append(enemies, eSide)
	ctx.enemies = &enemies

	v := &Verdict{}
	power := o.atk() // 1720.0
	if !((hdbellHandler{}).PerformAttack(o, []*operator{o}, enemies, power, 15.0, v)) {
		t.Fatal("expected S2 PerformAttack to handle pack-beast strike")
	}

	for d, wantScale := range expectedScales {
		wantDmg := power*wantScale - 100.0
		gotDmg := 20000.0 - enemies[d].hp
		if math.Abs(gotDmg-wantDmg) > 1e-6 {
			t.Fatalf("dist=%d dmg=%.4f, want %.4f (scale=%.2f)", d, gotDmg, wantDmg, wantScale)
		}
	}
	if eSide.hp != 20000 {
		t.Fatalf("off-lane enemy should not be hit in S2, hp=%.2f", eSide.hp)
	}
	if !o.skillActive {
		t.Fatal("expected S2 to remain active after attack")
	}
}

func TestHdbellProductionBuildAndRunSim(t *testing.T) {
	for _, slot := range []int{1, 2} {
		t.Run(fmt.Sprintf("S%d", slot), func(t *testing.T) {
			entry := map[string]any{
				"charId":       hdbellID,
				"name":         "行铃",
				"elite":        2,
				"level":        70,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"行铃","position":[3,2],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        json.RawMessage(plan),
				Roster:      roster,
				AllowSkills: true,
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
			if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
				t.Fatalf("unexpected spec gaps: %+v", gaps)
			}
			if len(spec.Operators[0].Placeholders) != 0 {
				t.Fatalf("unexpected placeholders: %+v", spec.Operators[0].Placeholders)
			}
			// 检查 BuildSpecFull 装配后的 S2 攻击间隔与 S1 位移配置
			if slot == 2 {
				if spec.Operators[0].Active == nil || math.Abs(spec.Operators[0].Active.Interval-3.0) > 1e-6 {
					t.Fatalf("expected S2 Active.Interval=3.0, got %+v", spec.Operators[0].Active)
				}
			}
			if slot == 1 {
				if spec.Operators[0].Skill == nil || spec.Operators[0].Skill.Displacement != nil {
					t.Fatalf("expected S1 Skill.Displacement=nil, got %+v", spec.Operators[0].Skill)
				}
			}

			v, err := runSim(&spec)
			if err != nil || v == nil {
				t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
			}
			skillUsed := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "行铃" {
					skillUsed = true
					break
				}
			}
			if !skillUsed {
				t.Fatalf("expected skill activation event for 行铃 S%d, events=%+v", slot, v.Events)
			}
			if v.DamageDealt <= 0 {
				t.Fatalf("expected positive DamageDealt for 行铃 S%d, got %.2f", slot, v.DamageDealt)
			}
		})
	}
}
