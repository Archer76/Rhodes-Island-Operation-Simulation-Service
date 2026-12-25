package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildPedroOp(t *testing.T, elite, level, pot, slot, skillLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "佩德洛",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    pedroCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatalf("buildOperatorOut failed: %v", err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("unexpected placeholders: %+v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal OperatorOut: %v", err)
	}
	op := &operator{}
	if err := json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (pedroHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (pedroHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestPedroSpecAndStrictAuditAcrossAllTiers(t *testing.T) {
	// 1. 覆盖 E0/E1/E2、P1/P5、S1/S2 Lv1-10 全组合严格零缺口审计
	for sl := 1; sl <= 10; sl++ {
		if sl <= 7 {
			opE0 := buildPedroOp(t, 0, 50, 1, 1, sl, [2]int{2, 2}, "Right")
			rt0, ok := getOperatorState[pedroRuntime](opE0)
			if !ok || rt0.cfg.TalentAtkPct != 0 || rt0.cfg.TalentCnt != 0 {
				t.Fatalf("E0 S1 Lv%d unexpected talent config: %+v", sl, rt0.cfg)
			}

			opE1P1 := buildPedroOp(t, 1, 70, 1, 1, sl, [2]int{2, 2}, "Right")
			rt1p1, _ := getOperatorState[pedroRuntime](opE1P1)
			if rt1p1.cfg.TalentCnt != 2 || math.Abs(rt1p1.cfg.TalentAtkPct-0.05) > 1e-6 {
				t.Fatalf("E1 P1 S1 Lv%d unexpected talent: %+v", sl, rt1p1.cfg)
			}

			opE1P5 := buildPedroOp(t, 1, 70, 5, 2, sl, [2]int{2, 2}, "Right")
			rt1p5, _ := getOperatorState[pedroRuntime](opE1P5)
			if rt1p5.cfg.TalentCnt != 2 || math.Abs(rt1p5.cfg.TalentAtkPct-0.07) > 1e-6 {
				t.Fatalf("E1 P5 S2 Lv%d unexpected talent: %+v", sl, rt1p5.cfg)
			}
			if rt1p5.cfg.S2MaxTarget != 3 || math.Abs(rt1p5.cfg.S2HPRatio-0.5) > 1e-6 ||
				math.Abs(rt1p5.cfg.S2Duration-8.0) > 1e-6 || math.Abs(rt1p5.cfg.S2TauntLevel-(-1.0)) > 1e-6 {
				t.Fatalf("E1 P5 S2 Lv%d unexpected s2 config: %+v", sl, rt1p5.cfg)
			}
		}

		opE2P1 := buildPedroOp(t, 2, 80, 1, 1, sl, [2]int{2, 2}, "Right")
		rt2p1, _ := getOperatorState[pedroRuntime](opE2P1)
		if rt2p1.cfg.TalentCnt != 2 || math.Abs(rt2p1.cfg.TalentAtkPct-0.10) > 1e-6 {
			t.Fatalf("E2 P1 S1 Lv%d unexpected talent: %+v", sl, rt2p1.cfg)
		}
		if rt2p1.cfg.S1MaxTarget != 2 || rt2p1.cfg.S1AtkScale <= 0 || rt2p1.cfg.S1DebuffAtkScale <= 0 {
			t.Fatalf("E2 P1 S1 Lv%d unexpected s1 config: %+v", sl, rt2p1.cfg)
		}
		if opE2P1.spec.Skill.Duration != 0 || opE2P1.spec.Skill.Infinite {
			t.Fatalf("E2 S1 Lv%d expected instant skill, got dur=%v inf=%v", sl, opE2P1.spec.Skill.Duration, opE2P1.spec.Skill.Infinite)
		}

		opE2P5 := buildPedroOp(t, 2, 80, 5, 2, sl, [2]int{2, 2}, "Right")
		rt2p5, _ := getOperatorState[pedroRuntime](opE2P5)
		if rt2p5.cfg.TalentCnt != 2 || math.Abs(rt2p5.cfg.TalentAtkPct-0.12) > 1e-6 {
			t.Fatalf("E2 P5 S2 Lv%d unexpected talent: %+v", sl, rt2p5.cfg)
		}
		if opE2P5.spec.Skill.Duration != 0 || opE2P5.spec.Skill.Infinite || opE2P5.spec.Skill.MaxCharge != 2 {
			t.Fatalf("E2 S2 Lv%d expected instant skill with maxCharge=2, got dur=%v inf=%v charge=%d",
				sl, opE2P5.spec.Skill.Duration, opE2P5.spec.Skill.Infinite, opE2P5.spec.Skill.MaxCharge)
		}
	}

	// 2. 负面用例：缺失 custom_sources / 未知模组 / ConsumerImplemented=false 必须报缺口
	if gaps := (pedroHandler{}).RemainingGaps(OperatorSpec{CharID: pedroCharID, Name: "佩德洛"}, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for missing source")
	}
	op := buildPedroOp(t, 2, 80, 6, 2, 10, [2]int{2, 2}, "Right")
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, pedroSourceKey)
	if err != nil || !ok || src == nil {
		t.Fatalf("missing custom source")
	}
	badModSrc := *src
	badModSrc.ModuleID = "uniequip_999_pedro"
	badModSrc.ModuleLevel = 1
	rawBadMod, _ := json.Marshal(&badModSrc)
	badOp := op.spec
	badOp.CustomSources = map[string]json.RawMessage{pedroSourceKey: rawBadMod}
	if gaps := (pedroHandler{}).RemainingGaps(badOp, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for unrecognized module")
	}
	badConsSrc := *src
	badConsSrc.ConsumerImplemented = false
	rawBadCons, _ := json.Marshal(&badConsSrc)
	badOp2 := op.spec
	badOp2.CustomSources = map[string]json.RawMessage{pedroSourceKey: rawBadCons}
	if gaps := (pedroHandler{}).RemainingGaps(badOp2, 0); len(gaps) == 0 {
		t.Fatalf("expected gap when ConsumerImplemented=false")
	}
}

func TestPedroTalentAllyCountThreshold(t *testing.T) {
	// E2 P5 天赋「掩护战术」：攻击范围内至少有 2 名其他干员时，自身攻击力 +12%
	pedro := buildPedroOp(t, 2, 80, 5, 1, 10, [2]int{2, 2}, "Right")
	baseATK := pedro.spec.ATK

	ally1 := &operator{
		spec: OperatorSpec{CharID: "ally_1", Name: "友方1", MaxHP: 2000},
		hp:   2000, cell: [2]float64{3, 2}, slot: 1,
	}
	ally2 := &operator{
		spec: OperatorSpec{CharID: "ally_2", Name: "友方2", MaxHP: 2000},
		hp:   2000, cell: [2]float64{4, 2}, slot: 2,
	}
	summon := &operator{
		spec:     OperatorSpec{CharID: "token_1", Name: "召唤物", MaxHP: 1000},
		hp:       1000,
		cell:     [2]float64{3, 2},
		isSummon: true,
		slot:     3,
	}
	allyOut := &operator{
		spec: OperatorSpec{CharID: "ally_out", Name: "范围外", MaxHP: 2000},
		hp:   2000, cell: [2]float64{9, 2}, slot: 4,
	}

	now := 1.0
	verdict := &Verdict{}

	// 仅 1 名其他干员 + 1 名召唤物 + 1 名范围外干员 -> 不触发（召唤物和自身不计入）
	ops1 := []*operator{pedro, ally1, summon, allyOut}
	pedro.sim = &simCtx{ops: &ops1, time: &now, verdict: verdict}
	if math.Abs(pedro.atk()-baseATK) > 1e-5 {
		t.Fatalf("Pedro ATK with only 1 other ally in range=%v, want %v", pedro.atk(), baseATK)
	}

	// 2 名其他干员在攻击范围内 -> 触发 +12% ATK
	ops2 := []*operator{pedro, ally1, ally2, summon, allyOut}
	pedro.sim = &simCtx{ops: &ops2, time: &now, verdict: verdict}
	wantBoosted := baseATK * 1.12
	if math.Abs(pedro.atk()-wantBoosted) > 1e-5 {
		t.Fatalf("Pedro ATK with 2 other allies in range=%v, want %v", pedro.atk(), wantBoosted)
	}

	// 其中 1 名干员阵亡 -> 跌回 1 名，加成立即消失
	ally2.hp = 0
	(pedroHandler{}).Tick(ops2, nil, gameLogicDT, now+1, nil, verdict)
	if math.Abs(pedro.atk()-baseATK) > 1e-5 {
		t.Fatalf("Pedro ATK after ally2 died=%v, want %v", pedro.atk(), baseATK)
	}
}

func TestPedroS1MultiTargetPriorityAndMagicTrigger(t *testing.T) {
	// S1 Lv10: atk_scale=1.35, debuff_atk_scale=2.20, max_target=2
	pedro := buildPedroOp(t, 2, 80, 1, 1, 10, [2]int{2, 2}, "Right")
	atk := pedro.atk()

	caster := &operator{
		spec: OperatorSpec{CharID: "caster_1", Name: "术师友方", Profession: "CASTER", DamageType: "MAGIC", ATK: 500, MaxHP: 1500},
		hp:   1500, cell: [2]float64{2, 1}, slot: 1,
	}

	// 3 名范围内敌人（progress: e1 > e2 > e3，DEF=0，RES=0/50）
	e1 := newEnemy(SpawnSpec{Name: "敌1", HP: 20000, DEF: 0, RES: 0}, 0, [2]float64{3, 2}, nil)
	e1.progress = 3.0
	e2 := newEnemy(SpawnSpec{Name: "敌2", HP: 20000, DEF: 0, RES: 50}, 1, [2]float64{4, 2}, nil)
	e2.progress = 2.0
	e3 := newEnemy(SpawnSpec{Name: "敌3", HP: 20000, DEF: 0, RES: 0}, 2, [2]float64{4, 2}, nil)
	e3.progress = 1.0

	ops := []*operator{pedro, caster}
	enemies := []*enemy{e1, e2, e3}
	now := 5.0
	verdict := &Verdict{}
	ctx := &simCtx{ops: &ops, enemies: &enemies, time: &now, verdict: verdict}
	pedro.sim = ctx
	caster.sim = ctx
	e1.sim, e2.sim, e3.sim = ctx, ctx, ctx

	// 1. 第一次 S1 激活并出手：命中 e1、e2（135% 物理伤害）并施加触发型效果
	pedro.sp = pedro.spec.Skill.SPCost
	activate(pedro, now, &Spec{}, nil, verdict, false)
	if !((pedroHandler{}).PerformAttack(pedro, ops, enemies, pedro.atk(), now, verdict)) {
		t.Fatalf("expected S1 PerformAttack to handle armed shot")
	}

	wantShot := atk * 1.35
	if math.Abs((20000-e1.hp)-wantShot) > 1e-4 {
		t.Fatalf("e1 S1 shot dmg=%v, want %v", 20000-e1.hp, wantShot)
	}
	if math.Abs((20000-e2.hp)-wantShot) > 1e-4 {
		t.Fatalf("e2 S1 shot dmg=%v, want %v", 20000-e2.hp, wantShot)
	}
	if e3.hp != 20000 {
		t.Fatalf("e3 should not be hit by first S1 shot, hp=%v", e3.hp)
	}

	// 2. 第二次 S1 出手：优先选择未持有标记的 e3，再选已持有标记的 e1（不叠加）
	pedro.sp = pedro.spec.Skill.SPCost
	activate(pedro, now+2, &Spec{}, nil, verdict, false)
	if !((pedroHandler{}).PerformAttack(pedro, ops, enemies, pedro.atk(), now+2, verdict)) {
		t.Fatalf("expected second S1 PerformAttack to handle armed shot")
	}
	if math.Abs((20000-e3.hp)-wantShot) > 1e-4 {
		t.Fatalf("e3 should be prioritized by second S1 shot, dmg=%v want %v", 20000-e3.hp, wantShot)
	}

	// 3. 物理伤害不应触发 S1 标记
	hpBeforePhys := e1.hp
	e1.takeTyped(100, "PHYSICAL", pedro, false)
	if math.Abs((hpBeforePhys-e1.hp)-100) > 1e-4 {
		t.Fatalf("physical damage should NOT trigger S1 magic mark, lost=%v", hpBeforePhys-e1.hp)
	}

	// 4. 术师对 e1 造成法术伤害 -> 触发并消耗标记，额外造成 220% ATK 法术伤害（RES=0）
	hpBeforeMagic1 := e1.hp
	e1.takeTyped(500, "MAGIC", caster, false)
	wantExtra1 := atk * 2.20
	if math.Abs((hpBeforeMagic1-e1.hp)-(500+wantExtra1)) > 1e-4 {
		t.Fatalf("e1 magic trigger total lost=%v, want %v (500 + %v)", hpBeforeMagic1-e1.hp, 500+wantExtra1, wantExtra1)
	}
	// 再次法术伤害不应重复触发（已消耗）
	hpAfterTrigger1 := e1.hp
	e1.takeTyped(500, "MAGIC", caster, false)
	if math.Abs((hpAfterTrigger1-e1.hp)-500) > 1e-4 {
		t.Fatalf("e1 second magic hit should NOT re-trigger consumed mark, lost=%v", hpAfterTrigger1-e1.hp)
	}

	// 5. 术师对 e2 (RES=50) 造成法术伤害 -> 额外法术伤害受 50 法抗减免
	hpBeforeMagic2 := e2.hp
	e2.takeTyped(250, "MAGIC", caster, false)
	wantExtra2 := atk * 2.20 * 0.5
	if math.Abs((hpBeforeMagic2-e2.hp)-(250+wantExtra2)) > 1e-4 {
		t.Fatalf("e2 (RES=50) magic trigger total lost=%v, want %v (250 + %v)", hpBeforeMagic2-e2.hp, 250+wantExtra2, wantExtra2)
	}
}

func TestPedroS2TriggerHealTauntAndDuration(t *testing.T) {
	// S2 Lv10: max_target=3, hp_ratio=0.5, atk_scale=2.10, duration=8.0s, taunt_level=-1.0
	pedro := buildPedroOp(t, 2, 80, 1, 2, 10, [2]int{2, 2}, "Right")
	pedro.slot = 10 // 让 3 名友方优先拿到标记，测试第 4 名不重叠逻辑

	ally1 := &operator{
		spec: OperatorSpec{CharID: "ally_1", Name: "干员1", MaxHP: 4000},
		hp:   3000, cell: [2]float64{3, 2}, slot: 1, // 75% HP，先不触发
	}
	ally2 := &operator{
		spec: OperatorSpec{CharID: "ally_2", Name: "干员2", MaxHP: 4000},
		hp:   1500, cell: [2]float64{3, 2}, slot: 2, // 37.5% HP (<50%)，施放时立刻触发
	}
	ally3 := &operator{
		spec: OperatorSpec{CharID: "ally_3", Name: "干员3", MaxHP: 4000},
		hp:   4000, cell: [2]float64{4, 2}, slot: 3, // 100% HP
	}
	ally4 := &operator{
		spec: OperatorSpec{CharID: "ally_4", Name: "干员4", MaxHP: 4000},
		hp:   4000, cell: [2]float64{4, 2}, slot: 4, // 第 4 顺位，第一次 S2 未拿到
	}

	ops := []*operator{pedro, ally1, ally2, ally3, ally4}
	now := 2.0
	verdict := &Verdict{}
	ctx := &simCtx{ops: &ops, time: &now, verdict: verdict}
	for _, u := range ops {
		u.sim = ctx
	}

	// 注意：范围里有 4 名其他干员，天赋「掩护战术」+10% ATK 生效！
	atk := pedro.atk()
	wantHeal := atk * 2.10

	// 1. 第一次施放 S2：给 ally1, ally2, ally3 上标记；ally2 低于 50% 立即治疗并获得 8s -1 嘲讽
	pedro.sp = pedro.spec.Skill.SPCost * 2
	activate(pedro, now, &Spec{}, nil, verdict, false)

	if math.Abs((ally2.hp-1500)-wantHeal) > 1e-4 {
		t.Fatalf("ally2 immediate S2 heal=%v, want %v", ally2.hp-1500, wantHeal)
	}
	if math.Abs(ally2.tauntLevel()-(-1.0)) > 1e-6 {
		t.Fatalf("ally2 tauntLevel after S2 trigger=%v, want -1.0", ally2.tauntLevel())
	}
	if ally1.hp != 3000 || ally1.tauntLevel() != 0 {
		t.Fatalf("ally1 (>50%% HP) should wait for trigger: hp=%v taunt=%v", ally1.hp, ally1.tauntLevel())
	}

	// 2. 第二次施放 S2（2 次充能）：ally1、ally3 仍持有标记，优先选择未持有的 ally2、ally4、pedro
	activate(pedro, now+0.5, &Spec{}, nil, verdict, false)
	rt, _ := getOperatorState[pedroRuntime](pedro)
	if !rt.s2Marks[ally4].HasTrigger {
		t.Fatalf("expected ally4 (unmarked) to receive trigger on second S2 cast")
	}

	// 3. ally1 血量跌破 50% -> Tick 立即触发治疗 + 8s -1 嘲讽
	ally1.hp = 1900 // 47.5%
	(pedroHandler{}).Tick(ops, nil, gameLogicDT, now+1.0, nil, verdict)
	if math.Abs((ally1.hp-1900)-wantHeal) > 1e-4 {
		t.Fatalf("ally1 delayed S2 heal=%v, want %v", ally1.hp-1900, wantHeal)
	}
	if math.Abs(ally1.tauntLevel()-(-1.0)) > 1e-6 {
		t.Fatalf("ally1 tauntLevel after S2 trigger=%v, want -1.0", ally1.tauntLevel())
	}

	// 4. 推进 8.1s -> 嘲讽降低效果自然到期归零
	(pedroHandler{}).Tick(ops, nil, 8.1, now+9.1, nil, verdict)
	if ally1.tauntLevel() != 0 || ally2.tauntLevel() != 0 {
		t.Fatalf("expected S2 taunt reduction to expire after 8s, got ally1=%v ally2=%v", ally1.tauntLevel(), ally2.tauntLevel())
	}

	// 5. 佩德洛撤退时清理所有状态
	(pedroHandler{}).OnExit(pedro, now+10.0, verdict)
	if _, ok := getOperatorState[pedroRuntime](pedro); ok {
		t.Fatalf("expected pedroRuntime cleared on exit")
	}
}

func TestPedroProductionBuildSpecAndRunSim(t *testing.T) {
	cases := []struct {
		name string
		slot int
	}{
		{"S1_Production", 1},
		{"S2_Production", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":       pedroCharID,
				"name":         "佩德洛",
				"elite":        2,
				"level":        80,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"佩德洛","position":[3,3],"direction":"Down","time":12,"skill":%d,"auto_skill":true}]}`, tc.slot)
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        json.RawMessage(plan),
				Roster:      roster,
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull failed: %v", err)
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
				t.Fatalf("unexpected specMechanismGaps: %+v", gaps)
			}
			if len(spec.Operators) == 0 || len(spec.Operators[0].Placeholders) != 0 {
				t.Fatalf("unexpected operator placeholders: %+v", spec.Operators)
			}
			v, err := runSim(&spec)
			if err != nil || v == nil {
				t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
			}
			skillUsed := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "佩德洛" {
					skillUsed = true
					break
				}
			}
			if !skillUsed {
				t.Fatalf("expected Pedro skill activation in production sim; rejected=%v events=%+v", v.DeployRejected, v.Events)
			}
		})
	}
}
