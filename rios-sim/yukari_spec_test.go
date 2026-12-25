package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildYukariOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "岳羽由加莉",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    yukariCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &modLevel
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
	if gaps := (yukariHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (yukariHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestYukariSpecAndStrictAuditAcrossAllTiers(t *testing.T) {
	// 1. 覆盖 E0/E1/E2、S1/S2 Lv1-10、模组 Lv1-3 全组合严格零缺口审计
	for sl := 1; sl <= 10; sl++ {
		if sl <= 7 {
			opE0 := buildYukariOp(t, 0, 50, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt, ok := getOperatorState[yukariRuntime](opE0)
			if !ok || rt.cfg.TalentHealScale != 0 || rt.cfg.TalentMaxTarget != 0 || rt.cfg.ModTraitAtkPct != 0 {
				t.Fatalf("E0 S1 Lv%d unexpected config: %+v", sl, rt.cfg)
			}
			opE1S1 := buildYukariOp(t, 1, 70, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt1, _ := getOperatorState[yukariRuntime](opE1S1)
			if rt1.cfg.TalentMaxTarget != 2 || math.Abs(rt1.cfg.TalentHealScale-0.5) > 1e-6 {
				t.Fatalf("E1 S1 Lv%d unexpected talent: %+v", sl, rt1.cfg)
			}
			opE1S2 := buildYukariOp(t, 1, 70, 6, 2, sl, "", 0, [2]int{2, 2}, "Right")
			rt1s2, _ := getOperatorState[yukariRuntime](opE1S2)
			if rt1s2.cfg.S2Duration != 15.0 || rt1s2.cfg.S2DamageUp <= 0 || rt1s2.cfg.S2MaxTarget < 3 {
				t.Fatalf("E1 S2 Lv%d unexpected s2 config: %+v", sl, rt1s2.cfg)
			}
		}
		opE2S1 := buildYukariOp(t, 2, 80, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
		rt2s1, _ := getOperatorState[yukariRuntime](opE2S1)
		if rt2s1.cfg.TalentMaxTarget != 3 || math.Abs(rt2s1.cfg.TalentHealScale-1.0) > 1e-6 {
			t.Fatalf("E2 S1 Lv%d unexpected talent: %+v", sl, rt2s1.cfg)
		}
		opE2S2 := buildYukariOp(t, 2, 80, 6, 2, sl, "", 0, [2]int{2, 2}, "Right")
		rt2s2, _ := getOperatorState[yukariRuntime](opE2S2)
		wantTargets := 3
		if sl >= 5 {
			wantTargets = 4
		}
		if rt2s2.cfg.S2MaxTarget != wantTargets {
			t.Fatalf("E2 S2 Lv%d S2MaxTarget=%d, want %d", sl, rt2s2.cfg.S2MaxTarget, wantTargets)
		}
	}

	// 2. 模组 uniequip_002_yukari Lv1-3 数值逐档校验
	modCases := []struct {
		modLvl        int
		wantHealScale float64
		wantModAtkPct float64
	}{
		{1, 1.0, 0.08},
		{2, 1.1, 0.08},
		{3, 1.2, 0.08},
	}
	for _, mc := range modCases {
		for _, slot := range []int{1, 2} {
			op := buildYukariOp(t, 2, 80, 1, slot, 10, yukariModuleID, mc.modLvl, [2]int{2, 2}, "Right")
			rt, ok := getOperatorState[yukariRuntime](op)
			if !ok {
				t.Fatalf("missing yukariRuntime for modLv%d slot%d", mc.modLvl, slot)
			}
			if math.Abs(rt.cfg.TalentHealScale-mc.wantHealScale) > 1e-6 {
				t.Fatalf("modLv%d slot%d TalentHealScale=%v, want %v", mc.modLvl, slot, rt.cfg.TalentHealScale, mc.wantHealScale)
			}
			if math.Abs(rt.cfg.ModTraitAtkPct-mc.wantModAtkPct) > 1e-6 {
				t.Fatalf("modLv%d slot%d ModTraitAtkPct=%v, want %v", mc.modLvl, slot, rt.cfg.ModTraitAtkPct, mc.wantModAtkPct)
			}
			if op.spec.Skill.Duration != 0 || op.spec.Skill.Infinite {
				t.Fatalf("modLv%d slot%d expected instant skill (dur=0, inf=false), got dur=%v inf=%v",
					mc.modLvl, slot, op.spec.Skill.Duration, op.spec.Skill.Infinite)
			}
		}
	}

	// 3. 负面用例：缺失 custom_sources / 未知模组 / ConsumerImplemented=false 必须报缺口
	if gaps := (yukariHandler{}).RemainingGaps(OperatorSpec{CharID: yukariCharID, Name: "岳羽由加莉"}, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for missing source")
	}
	op := buildYukariOp(t, 2, 80, 1, 2, 10, yukariModuleID, 3, [2]int{2, 2}, "Right")
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, yukariSourceKey)
	if err != nil || !ok || src == nil {
		t.Fatalf("missing custom source")
	}
	badModSrc := *src
	badModSrc.ModuleID = "uniequip_999_fake"
	rawBadMod, _ := json.Marshal(&badModSrc)
	badOp := op.spec
	badOp.CustomSources = map[string]json.RawMessage{yukariSourceKey: rawBadMod}
	if gaps := (yukariHandler{}).RemainingGaps(badOp, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for unrecognized module")
	}
	badConsSrc := *src
	badConsSrc.ConsumerImplemented = false
	rawBadCons, _ := json.Marshal(&badConsSrc)
	badOp2 := op.spec
	badOp2.CustomSources = map[string]json.RawMessage{yukariSourceKey: rawBadCons}
	if gaps := (yukariHandler{}).RemainingGaps(badOp2, 0); len(gaps) == 0 {
		t.Fatalf("expected gap when ConsumerImplemented=false")
	}
}

func TestYukariS1TornadoArrowAndLevitate(t *testing.T) {
	// 检验 Lv1 (0.5x3 + 2.0) 与 Lv10 (0.8x3 + 4.0) 伤害倍率，以及地面/重型/飞行/免疫浮空分支
	for _, tc := range []struct {
		name           string
		skillLv        int
		wantMultiScale float64
		wantFinalScale float64
	}{
		{"S1_Lv1", 1, 0.5, 2.0},
		{"S1_Lv7", 7, 0.65, 3.0},
		{"S1_Lv10", 10, 0.8, 4.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			yukari := buildYukariOp(t, 2, 80, 1, 1, tc.skillLv, "", 0, [2]int{2, 2}, "Right")
			atk := yukari.atk()

			// 主目标：地面轻型（Weight=1，RES=0）
			eMain := newEnemy(SpawnSpec{Name: "主目标", HP: 20000, RES: 0, Weight: 1}, 0, [2]float64{3, 2}, nil)
			// 次目标：地面重型（Weight=4，浮空减半为 0.75s，RES=50）
			eHeavy := newEnemy(SpawnSpec{Name: "重型敌", HP: 20000, RES: 50, Weight: 4}, 1, [2]float64{4, 2}, nil)
			// 飞行目标：吃范围法伤，但不应被施加地面浮空
			eFlying := newEnemy(SpawnSpec{Name: "飞行敌", HP: 20000, RES: 0, IsFlying: true}, 2, [2]float64{4, 2}, nil)
			// 免疫浮空目标
			eImmune := newEnemy(SpawnSpec{Name: "免疫浮空", HP: 20000, RES: 0, Immunities: map[string]bool{"levitateImmune": true}}, 3, [2]float64{4, 2}, nil)
			// 范围外目标：不受任何伤害或浮空
			eOut := newEnemy(SpawnSpec{Name: "范围外", HP: 20000, RES: 0}, 4, [2]float64{9, 2}, nil)

			ops := []*operator{yukari}
			enemies := []*enemy{eMain, eHeavy, eFlying, eImmune, eOut}
			now := 5.0
			verdict := &Verdict{}
			yukari.sim = &simCtx{ops: &ops, enemies: &enemies, time: &now, verdict: verdict}

			yukari.sp = yukari.spec.Skill.SPCost
			activate(yukari, now, &Spec{}, nil, verdict, false)

			// 主目标承受 3 发箭矢 + 1 次范围法术伤害
			wantMainDmg := atk*tc.wantMultiScale*3 + atk*tc.wantFinalScale
			gotMainDmg := 20000 - eMain.hp
			if math.Abs(gotMainDmg-wantMainDmg) > 1e-4 {
				t.Fatalf("eMain dmg=%v, want %v", gotMainDmg, wantMainDmg)
			}
			// 重型目标承受 1 次范围法术伤害（50 法抗）
			wantHeavyDmg := atk * tc.wantFinalScale * 0.5
			gotHeavyDmg := 20000 - eHeavy.hp
			if math.Abs(gotHeavyDmg-wantHeavyDmg) > 1e-4 {
				t.Fatalf("eHeavy dmg=%v, want %v", gotHeavyDmg, wantHeavyDmg)
			}
			// 飞行目标承受 1 次范围法术伤害，且不吃浮空
			wantFlyDmg := atk * tc.wantFinalScale
			if math.Abs((20000-eFlying.hp)-wantFlyDmg) > 1e-4 {
				t.Fatalf("eFlying dmg=%v, want %v", 20000-eFlying.hp, wantFlyDmg)
			}
			// 范围外目标无伤无控
			if eOut.hp != 20000 || eOut.levitateTimer != 0 {
				t.Fatalf("eOut should be untouched: hp=%v lev=%v", eOut.hp, eOut.levitateTimer)
			}
			// 浮空时长校验：轻型 1.5s，重型(weight>3) 0.75s，飞行/免疫 0s
			if math.Abs(eMain.levitateTimer-1.5) > 1e-6 {
				t.Fatalf("eMain levitate=%v, want 1.5", eMain.levitateTimer)
			}
			if math.Abs(eHeavy.levitateTimer-0.75) > 1e-6 {
				t.Fatalf("eHeavy levitate=%v, want 0.75", eHeavy.levitateTimer)
			}
			if eFlying.levitateTimer != 0 {
				t.Fatalf("eFlying levitate=%v, want 0", eFlying.levitateTimer)
			}
			if eImmune.levitateTimer != 0 {
				t.Fatalf("eImmune levitate=%v, want 0", eImmune.levitateTimer)
			}
		})
	}
}

func TestYukariTalentHealAndModuleTraitBonus(t *testing.T) {
	// Mod3: 治愈之风治疗自身 + 攻击范围内最多 3 名友方 120% ATK；
	// 且攻击范围内有干员处于技能持续期间时，自身攻击力 +8%
	yukari := buildYukariOp(t, 2, 80, 1, 1, 10, yukariModuleID, 3, [2]int{2, 2}, "Right")
	baseATK := yukari.spec.ATK

	// 4 名范围内受伤友方（其中 allyActive 正在开技）+ 1 名范围外受伤友方
	allyActive := &operator{
		spec:        OperatorSpec{CharID: "ally_active", Name: "开技友方", MaxHP: 3000},
		hp:          1000, // 33.3%（留足缺口，避免治疗被血量上限截断）
		cell:        [2]float64{3, 2},
		skillActive: true,
		slot:        1,
	}
	allyLow1 := &operator{
		spec: OperatorSpec{CharID: "ally_low1", Name: "残血1", MaxHP: 2000},
		hp:   200, // 10%
		cell: [2]float64{3, 2},
		slot: 2,
	}
	allyLow2 := &operator{
		spec: OperatorSpec{CharID: "ally_low2", Name: "残血2", MaxHP: 2000},
		hp:   600, // 30%
		cell: [2]float64{4, 2},
		slot: 3,
	}
	allyHigh := &operator{
		spec: OperatorSpec{CharID: "ally_high", Name: "微伤4", MaxHP: 2000},
		hp:   1800, // 90%（第 4 顺位，超出 max_target=3）
		cell: [2]float64{4, 2},
		slot: 4,
	}
	allyOut := &operator{
		spec: OperatorSpec{CharID: "ally_out", Name: "范围外", MaxHP: 2000},
		hp:   100, // 5% 但在范围外
		cell: [2]float64{9, 2},
		slot: 5,
	}
	yukari.hp = 500 // 自身受伤

	ops := []*operator{yukari, allyActive, allyLow1, allyLow2, allyHigh, allyOut}
	now := 1.0
	verdict := &Verdict{}
	yukari.sim = &simCtx{ops: &ops, time: &now, verdict: verdict}

	// 验证模组特性：范围内有开技干员 -> +8% ATK
	wantModATK := baseATK * 1.08
	if math.Abs(yukari.atk()-wantModATK) > 1e-5 {
		t.Fatalf("Yukari ATK with active-skill ally in range=%v, want %v", yukari.atk(), wantModATK)
	}

	// 开技再收技 -> 触发治愈之风（治疗量 = 1.08*baseATK * 1.2）
	wantHeal := wantModATK * 1.2
	yukari.sp = yukari.spec.Skill.SPCost
	activate(yukari, now, &Spec{}, nil, verdict, false)
	deactivate(yukari)

	if math.Abs((yukari.hp-500)-wantHeal) > 1e-4 {
		t.Fatalf("Yukari self heal=%v, want %v", yukari.hp-500, wantHeal)
	}
	if math.Abs((allyLow1.hp-200)-wantHeal) > 1e-4 {
		t.Fatalf("allyLow1 heal=%v, want %v", allyLow1.hp-200, wantHeal)
	}
	if math.Abs((allyLow2.hp-600)-wantHeal) > 1e-4 {
		t.Fatalf("allyLow2 heal=%v, want %v", allyLow2.hp-600, wantHeal)
	}
	if math.Abs((allyActive.hp-1000)-wantHeal) > 1e-4 {
		t.Fatalf("allyActive heal=%v, want %v", allyActive.hp-1000, wantHeal)
	}
	if allyHigh.hp != 1800 {
		t.Fatalf("allyHigh (4th injured) should not be healed, got hp=%v", allyHigh.hp)
	}
	if allyOut.hp != 100 {
		t.Fatalf("allyOut should not be healed, got hp=%v", allyOut.hp)
	}

	// 当范围内不再有干员处于技能持续期间时，+8% ATK 立即消失
	allyActive.skillActive = false
	(yukariHandler{}).Tick(ops, nil, gameLogicDT, now+1, nil, nil)
	if math.Abs(yukari.atk()-baseATK) > 1e-5 {
		t.Fatalf("Yukari ATK after ally skill ends=%v, want %v", yukari.atk(), baseATK)
	}
}

func TestYukariS2PriorityTriggerAndMagicArcane(t *testing.T) {
	// S2 Lv1 (max_target=3, damage_up=0.10) 验证优先选择 结城理 > 术师 > 其他
	yukari := buildYukariOp(t, 2, 80, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")

	// 准备 5 名范围内友方：2 名非术师、2 名术师、1 名结城理（S2 Lv10 max_target=4，应选中 结城理 + 2 术师 + 1 名非术师）
	guard1 := &operator{
		spec: OperatorSpec{CharID: "guard1", Name: "近卫1", Profession: "WARRIOR", DamageType: "PHYSICAL", ATK: 1000, MaxHP: 2000},
		hp:   2000, cell: [2]float64{3, 2}, slot: 1,
	}
	guard2 := &operator{
		spec: OperatorSpec{CharID: "guard2", Name: "近卫2", Profession: "WARRIOR", DamageType: "PHYSICAL", ATK: 1000, MaxHP: 2000},
		hp:   2000, cell: [2]float64{3, 2}, slot: 2,
	}
	caster1 := &operator{
		spec: OperatorSpec{
			CharID: "caster1", Name: "术师1", Profession: "CASTER", DamageType: "MAGIC", ATK: 1000, MaxHP: 1500,
			Skill:  &SkillSpec{SPCost: 10, Duration: 10},
			Active: &Profile{ATK: 1500, DamageType: "MAGIC"},
		},
		hp: 1500, cell: [2]float64{3, 2}, slot: 3,
	}
	caster2 := &operator{
		spec: OperatorSpec{CharID: "caster2", Name: "术师2", Profession: "CASTER", DamageType: "MAGIC", ATK: 800, MaxHP: 1500},
		hp:   1500, cell: [2]float64{4, 2}, slot: 4,
	}
	makoto := &operator{
		spec: OperatorSpec{CharID: makotoCharID, Name: "结城理", Profession: "SPECIAL", DamageType: "PHYSICAL", ATK: 900, MaxHP: 2000},
		hp:   2000, cell: [2]float64{4, 2}, slot: 5,
	}

	ops := []*operator{yukari, guard1, guard2, caster1, caster2, makoto}
	now := 2.0
	verdict := &Verdict{}
	yukari.sim = &simCtx{ops: &ops, time: &now, verdict: verdict}

	yukari.sp = yukari.spec.Skill.SPCost
	activate(yukari, now, &Spec{}, nil, verdict, false)

	rt, _ := getOperatorState[yukariRuntime](yukari)
	if !rt.s2Marks[makoto].HasTrigger || !rt.s2Marks[caster1].HasTrigger || !rt.s2Marks[caster2].HasTrigger || !rt.s2Marks[guard1].HasTrigger {
		t.Fatalf("expected makoto, caster1, caster2, guard1 to receive S2 trigger mark")
	}
	if _, hasG2 := rt.s2Marks[guard2]; hasG2 {
		t.Fatalf("expected guard2 (5th priority) NOT to receive S2 trigger mark")
	}

	// 1. 术师1开技（含技能 ATK=1500）-> 触发 15s +30% 术法充盈
	caster1.sp = 10
	activate(caster1, now+1, &Spec{}, nil, verdict, false)
	(yukariHandler{}).Tick(ops, nil, gameLogicDT, now+1, nil, nil)
	teamAuraTick(ops)
	// 技能期间 base=1500，+30% 术法充盈应精准放大至 1500 * 1.3 = 1950
	if math.Abs(caster1.atk()-1950) > 1e-4 {
		t.Fatalf("caster1 ATK with 30%% magic arcane=%v, want 1950", caster1.atk())
	}

	// 2. 近卫1开技（物理伤害）-> 触发术法充盈，但对物理伤害不生效（AllyATKPctFor == 0）
	guard1.spCharges++
	(yukariHandler{}).Tick(ops, nil, gameLogicDT, now+1, nil, nil)
	teamAuraTick(ops)
	if math.Abs(guard1.atk()-1000) > 1e-4 {
		t.Fatalf("physical guard1 ATK should NOT be boosted by magic arcane, got %v", guard1.atk())
	}

	// 3. 结城理开技 -> 触发术法充盈（+30%），900 * 1.3 = 1170
	makoto.spCharges++
	(yukariHandler{}).Tick(ops, nil, gameLogicDT, now+1, nil, nil)
	teamAuraTick(ops)
	if math.Abs(makoto.atk()-1170) > 1e-4 {
		t.Fatalf("makoto ATK with 30%% magic arcane=%v, want 1170", makoto.atk())
	}

	// 4. 推进 15.1s -> 术法充盈自然过期
	(yukariHandler{}).Tick(ops, nil, 15.1, now+16.1, nil, nil)
	teamAuraTick(ops)
	if math.Abs(caster1.atk()-1500) > 1e-4 {
		t.Fatalf("caster1 ATK after 15s expiry=%v, want 1500", caster1.atk())
	}
	if math.Abs(makoto.atk()-900) > 1e-4 {
		t.Fatalf("makoto ATK after 15s expiry=%v, want 900", makoto.atk())
	}

	// 5. 岳羽由加莉撤退时清理所有状态
	(yukariHandler{}).OnExit(yukari, now+17, verdict)
	if _, ok := getOperatorState[yukariRuntime](yukari); ok {
		t.Fatalf("expected yukariRuntime cleared on exit")
	}
}

func TestYukariProductionBuildSpecAndRunSim(t *testing.T) {
	cases := []struct {
		name   string
		mod    string
		modLvl int
		slot   int
	}{
		{"NoMod_S1", "", 0, 1},
		{"NoMod_S2", "", 0, 2},
		{"Mod1_S1", yukariModuleID, 1, 1},
		{"Mod2_S2", yukariModuleID, 2, 2},
		{"Mod3_S1", yukariModuleID, 3, 1},
		{"Mod3_S2", yukariModuleID, 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":       yukariCharID,
				"name":         "岳羽由加莉",
				"elite":        2,
				"level":        80,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			if tc.mod != "" {
				entry["module"] = tc.mod
				entry["moduleLevel"] = tc.modLvl
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"岳羽由加莉","position":[3,3],"direction":"Down","time":12,"skill":%d,"auto_skill":true}]}`, tc.slot)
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
				if ev.Kind == "skill" && ev.Who == "岳羽由加莉" {
					skillUsed = true
					break
				}
			}
			if !skillUsed {
				t.Fatalf("expected Yukari skill activation in production sim; rejected=%v events=%+v", v.DeployRejected, v.Events)
			}
		})
	}
}
