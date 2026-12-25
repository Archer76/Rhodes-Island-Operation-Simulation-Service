package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildTmslotOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "时隙",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    tmslotCharID,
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
	if gaps := (tmslotHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (tmslotHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func newTmslotTestEnemy(name string, hp, res float64, pos [2]float64) *enemy {
	return &enemy{
		spec: SpawnSpec{
			Name: name,
			HP:   hp,
			RES:  res,
		},
		hp:        hp,
		position:  pos,
		deathTime: -1,
		rebornAt:  -1,
	}
}

func TestTmslotSpecAndStrictAuditAcrossAllTiers(t *testing.T) {
	// 1. E0/E1/E2 × S1/S2 Lv1-10 全覆盖严格零缺口审计
	for sl := 1; sl <= 10; sl++ {
		if sl <= 7 {
			opE0 := buildTmslotOp(t, 0, 50, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt, ok := getOperatorState[tmslotRuntime](opE0)
			if !ok || rt.cfg.TalentAtkPct != 0 || rt.cfg.TalentProb != 0 || rt.cfg.TalentSluggish != 0 {
				t.Fatalf("E0 S1 Lv%d unexpected talent cfg: %+v", sl, rt.cfg)
			}
			if math.Abs(rt.cfg.InitAtkScale-0.20) > 1e-6 || rt.cfg.MaxStackCnt != 6 {
				t.Fatalf("E0 S1 Lv%d unexpected trait cfg: %+v", sl, rt.cfg)
			}

			opE1S1 := buildTmslotOp(t, 1, 70, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt1, _ := getOperatorState[tmslotRuntime](opE1S1)
			if math.Abs(rt1.cfg.TalentAtkPct-0.04) > 1e-6 || math.Abs(rt1.cfg.TalentProb-0.15) > 1e-6 || math.Abs(rt1.cfg.TalentSluggish-1.5) > 1e-6 {
				t.Fatalf("E1 P1 S1 Lv%d unexpected talent cfg: %+v", sl, rt1.cfg)
			}

			opE1S2 := buildTmslotOp(t, 1, 70, 5, 2, sl, "", 0, [2]int{2, 2}, "Right")
			rt1s2, _ := getOperatorState[tmslotRuntime](opE1S2)
			if math.Abs(rt1s2.cfg.TalentAtkPct-0.07) > 1e-6 || rt1s2.cfg.S2ExtraDrones != 1 || rt1s2.cfg.S2ASPD <= 0 {
				t.Fatalf("E1 P5 S2 Lv%d unexpected cfg: %+v", sl, rt1s2.cfg)
			}
		}

		opE2S1 := buildTmslotOp(t, 2, 80, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
		rt2s1, _ := getOperatorState[tmslotRuntime](opE2S1)
		if math.Abs(rt2s1.cfg.TalentAtkPct-0.08) > 1e-6 {
			t.Fatalf("E2 P1 S1 Lv%d TalentAtkPct=%v, want 0.08", sl, rt2s1.cfg.TalentAtkPct)
		}

		opE2S2 := buildTmslotOp(t, 2, 80, 6, 2, sl, "", 0, [2]int{2, 2}, "Right")
		rt2s2, _ := getOperatorState[tmslotRuntime](opE2S2)
		if math.Abs(rt2s2.cfg.TalentAtkPct-0.11) > 1e-6 || rt2s2.cfg.S2ExtraDrones != 1 {
			t.Fatalf("E2 P6 S2 Lv%d unexpected cfg: %+v", sl, rt2s2.cfg)
		}
	}

	// 2. 专属模组 uniequip_002_tmslot Lv1-3 × P1/P6 × S1/S2 逐档数值验证
	modCases := []struct {
		modLvl  int
		pot     int
		wantAtk float64
	}{
		{1, 1, 0.08},
		{1, 6, 0.11},
		{2, 1, 0.11},
		{2, 6, 0.14},
		{3, 1, 0.13},
		{3, 6, 0.16},
	}
	for _, mc := range modCases {
		for _, slot := range []int{1, 2} {
			op := buildTmslotOp(t, 2, 80, mc.pot, slot, 10, tmslotModuleID, mc.modLvl, [2]int{2, 2}, "Right")
			rt, ok := getOperatorState[tmslotRuntime](op)
			if !ok {
				t.Fatalf("missing tmslotRuntime for modLv%d pot%d slot%d", mc.modLvl, mc.pot, slot)
			}
			if math.Abs(rt.cfg.InitAtkScale-0.35) > 1e-6 || math.Abs(rt.cfg.DeltaAtkScale-0.15) > 1e-6 ||
				math.Abs(rt.cfg.MaxAtkScale-1.10) > 1e-6 || rt.cfg.MaxStackCnt != 5 {
				t.Fatalf("modLv%d trait mismatch: %+v", mc.modLvl, rt.cfg)
			}
			if math.Abs(rt.cfg.TalentAtkPct-mc.wantAtk) > 1e-6 {
				t.Fatalf("modLv%d pot%d TalentAtkPct=%v, want %v", mc.modLvl, mc.pot, rt.cfg.TalentAtkPct, mc.wantAtk)
			}
		}
	}

	// 3. 负向对照：损坏/无效源必须吐出 tmslot.invalid_source 缺口
	badGaps := tmslotGaps(&PluginSourceSpec{CharID: tmslotCharID, ConsumerImplemented: true}, "时隙", 0, true)
	foundInvalid := false
	for _, g := range badGaps {
		if g.ID == "tmslot.invalid_source" {
			foundInvalid = true
			break
		}
	}
	if !foundInvalid {
		t.Fatalf("expected tmslot.invalid_source gap for invalid source, got %+v", badGaps)
	}
}

func TestTmslotDroneRampAndModuleTraitUpgrade(t *testing.T) {
	// 对比无模组（0.20 起步，6 叠达 1.10）与模组 Lv1（0.35 起步，5 叠达 1.10）的逐击法术伤害
	h := tmslotHandler{}
	opBase := buildTmslotOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opMod1 := buildTmslotOp(t, 2, 80, 1, 1, 10, tmslotModuleID, 1, [2]int{2, 2}, "Right")

	eBase := newTmslotTestEnemy("DummyBase", 100000, 0, [2]float64{3, 2})
	eMod := newTmslotTestEnemy("DummyMod", 100000, 0, [2]float64{3, 2})

	intvl := opBase.interval()
	baseATK := opBase.atk()
	modATK := opMod1.atk()

	// 验证模组 Lv1 的基础攻击面板提升（+25 面板经 1.08x 天赋折算）
	if modATK <= baseATK+20 {
		t.Fatalf("expected Mod1 ATK > base ATK + 20, base=%.2f mod1=%.2f", baseATK, modATK)
	}

	wantBaseScales := []float64{0.20, 0.35, 0.50, 0.65, 0.80, 0.95, 1.10, 1.10}
	wantModScales := []float64{0.35, 0.50, 0.65, 0.80, 0.95, 1.10, 1.10, 1.10}

	for hit := 0; hit < len(wantBaseScales); hit++ {
		hpBeforeBase := eBase.hp
		hpBeforeMod := eMod.hp
		h.Tick([]*operator{opBase}, []*enemy{eBase}, intvl, float64(hit+1)*intvl, nil, &Verdict{})
		h.Tick([]*operator{opMod1}, []*enemy{eMod}, intvl, float64(hit+1)*intvl, nil, &Verdict{})

		gotBase := hpBeforeBase - eBase.hp
		gotMod := hpBeforeMod - eMod.hp
		expBase := baseATK * wantBaseScales[hit]
		expMod := modATK * wantModScales[hit]
		if math.Abs(gotBase-expBase) > 1e-4 {
			t.Fatalf("hit %d base drone dmg=%.4f, want %.4f (scale=%.2f)", hit, gotBase, expBase, wantBaseScales[hit])
		}
		if math.Abs(gotMod-expMod) > 1e-4 {
			t.Fatalf("hit %d mod1 drone dmg=%.4f, want %.4f (scale=%.2f)", hit, gotMod, expMod, wantModScales[hit])
		}
	}

	// 验证切换目标后叠层重置，且击杀正确写入 deathTime
	eWeak := newTmslotTestEnemy("Weak", 10, 0, [2]float64{3, 2})
	eBase.hp = 0
	eBase.deathTime = 10.0
	v := &Verdict{}
	h.Tick([]*operator{opBase}, []*enemy{eBase, eWeak}, intvl, 20.0, nil, v)
	if eWeak.alive() || eWeak.deathTime != 20.0 {
		t.Fatalf("expected eWeak killed at t=20.0, alive=%v deathTime=%v", eWeak.alive(), eWeak.deathTime)
	}
	rtBase, _ := getOperatorState[tmslotRuntime](opBase)
	if rtBase.drones[0].stacks != 1 {
		t.Fatalf("expected stacks reset to 0 then incremented to 1 on new target, got %d", rtBase.drones[0].stacks)
	}
}

func TestTmslotTalentProbRNGAndModuleLv2Lv3ATK(t *testing.T) {
	h := tmslotHandler{}

	// 1. E0 无天赋：攻击时不消耗 probRNG，不施加停顿
	opE0 := buildTmslotOp(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 2}, "Right")
	e0 := newTmslotTestEnemy("E0Dummy", 100000, 0, [2]float64{3, 2})
	intvl := opE0.interval()
	for i := 0; i < 20; i++ {
		h.Tick([]*operator{opE0}, []*enemy{e0}, intvl, float64(i+1)*intvl, nil, &Verdict{})
	}
	if opE0.probRNG != nil && opE0.probRNG.draws != 0 {
		t.Fatalf("expected 0 probRNG draws at E0, got %d", opE0.probRNG.draws)
	}
	if e0.sluggishTimer != 0 {
		t.Fatalf("expected 0 sluggishTimer at E0, got %v", e0.sluggishTimer)
	}

	// 2. E2 天赋：使用确定性 probRNG 采样 15% 触发 1.5s 停顿，逐次与参考 RNG 完全一致
	opE2 := buildTmslotOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	opE2.probRNG = newProbRNG(4242)
	ref := newProbRNG(4242)
	e2 := newTmslotTestEnemy("E2Dummy", 100000, 0, [2]float64{3, 2})
	procs := 0
	for i := 0; i < 60; i++ {
		e2.sluggishTimer = 0
		h.Tick([]*operator{opE2}, []*enemy{e2}, intvl, float64(i+1)*intvl, nil, &Verdict{})
		wantProc := ref.chance(0.15)
		if wantProc {
			procs++
			if math.Abs(e2.sluggishTimer-1.5) > 1e-6 {
				t.Fatalf("hit %d expected sluggish=1.5, got %v", i, e2.sluggishTimer)
			}
		} else if e2.sluggishTimer != 0 {
			t.Fatalf("hit %d expected no sluggish, got %v", i, e2.sluggishTimer)
		}
	}
	if opE2.probRNG.draws != 60 || procs == 0 || procs == 60 {
		t.Fatalf("unexpected probRNG draws=%d procs=%d", opE2.probRNG.draws, procs)
	}

	// 3. 专属模组 Lv1/Lv2/Lv3 攻击力严格递增，且不重复叠加基础天赋
	opMod1 := buildTmslotOp(t, 2, 80, 1, 1, 10, tmslotModuleID, 1, [2]int{2, 2}, "Right")
	opMod2 := buildTmslotOp(t, 2, 80, 1, 1, 10, tmslotModuleID, 2, [2]int{2, 2}, "Right")
	opMod3 := buildTmslotOp(t, 2, 80, 1, 1, 10, tmslotModuleID, 3, [2]int{2, 2}, "Right")

	// 无模组/Lv1 的 ModifyATK 应与 spec.ATK 一致（无双重叠乘）
	if math.Abs(opMod1.atk()-opMod1.spec.ATK) > 1e-6 {
		t.Fatalf("Mod1 should not double-apply base talent ATK: atk=%.4f spec.ATK=%.4f", opMod1.atk(), opMod1.spec.ATK)
	}
	// Lv2: 1.11 / 1.08; Lv3: 1.13 / 1.08
	expMod2 := opMod2.spec.ATK * (1.11 / 1.08)
	expMod3 := opMod3.spec.ATK * (1.13 / 1.08)
	if math.Abs(opMod2.atk()-expMod2) > 1e-4 {
		t.Fatalf("Mod2 ATK=%.4f, want %.4f", opMod2.atk(), expMod2)
	}
	if math.Abs(opMod3.atk()-expMod3) > 1e-4 {
		t.Fatalf("Mod3 ATK=%.4f, want %.4f", opMod3.atk(), expMod3)
	}
	if !(opMod1.atk() < opMod2.atk() && opMod2.atk() < opMod3.atk()) {
		t.Fatalf("expected Mod1 < Mod2 < Mod3 ATK, got %.2f / %.2f / %.2f", opMod1.atk(), opMod2.atk(), opMod3.atk())
	}

	// S1 开启期间，Mod3 的攻击力加成同时作用在 S1 技能倍率之上
	opMod3.skillActive = true
	expMod3S1 := opMod3.spec.ATK * 2.0 * (1.13 / 1.08) // S1 M3 = +100% ATK
	if math.Abs(opMod3.atk()-expMod3S1) > 1e-4 {
		t.Fatalf("Mod3 S1 ATK=%.4f, want %.4f", opMod3.atk(), expMod3S1)
	}
}

func TestTmslotS2OverdriveByTimeAndRangeExit(t *testing.T) {
	h := tmslotHandler{}

	// 场景 A：按时间（>=20s）进入过载
	opA := buildTmslotOp(t, 2, 80, 1, 2, 10, tmslotModuleID, 3, [2]int{2, 2}, "Right")
	rtA, _ := getOperatorState[tmslotRuntime](opA)
	baseATK := opA.atk()
	baseIntvl := opA.interval()

	opA.skillActive = true
	h.OnSkillActivate(opA, 10.0, false, nil)

	// 过载前：ATK 与攻击间隔均保持基础值（AdjustBoundSkill 已剥离全时段增益），且本体允许普攻
	if math.Abs(opA.atk()-baseATK) > 1e-6 {
		t.Fatalf("S2 pre-overdrive ATK=%.4f, want base %.4f", opA.atk(), baseATK)
	}
	if math.Abs(opA.interval()-baseIntvl) > 1e-6 {
		t.Fatalf("S2 pre-overdrive interval=%.4f, want base %.4f", opA.interval(), baseIntvl)
	}
	if h.PerformAttack(opA, []*operator{opA}, nil, opA.atk(), 11.0, nil) {
		t.Fatalf("S2 pre-overdrive should allow operator body attack")
	}

	eA1 := newTmslotTestEnemy("A1", 100000, 0, [2]float64{3, 2})
	eA2 := newTmslotTestEnemy("A2", 100000, 0, [2]float64{4, 2})
	h.Tick([]*operator{opA}, []*enemy{eA1, eA2}, 10.0, 20.0, nil, &Verdict{})
	if rtA.overdrive || len(rtA.drones) != 2 {
		t.Fatalf("at 10s elapsed expected overdrive=false drones=2, got overdrive=%v drones=%d", rtA.overdrive, len(rtA.drones))
	}
	if rtA.drones[0].target == nil || rtA.drones[1].target == nil || rtA.drones[0].target == rtA.drones[1].target {
		t.Fatalf("expected 2 drones locked onto 2 distinct enemies")
	}

	// 推进到 20s -> 触发过载：本体停攻，ATK +50%，ASPD +65
	h.Tick([]*operator{opA}, []*enemy{eA1, eA2}, 10.0, 30.0, nil, &Verdict{})
	if !rtA.overdrive {
		t.Fatalf("expected overdrive=true at 20s elapsed")
	}
	if !h.PerformAttack(opA, []*operator{opA}, []*enemy{eA1, eA2}, opA.atk(), 30.0, nil) {
		t.Fatalf("expected PerformAttack to suppress body attack during S2 overdrive")
	}
	wantODATK := baseATK * 1.50
	wantODIntvl := baseIntvl * 100.0 / 165.0
	if math.Abs(opA.atk()-wantODATK) > 1e-4 {
		t.Fatalf("S2 overdrive ATK=%.4f, want %.4f", opA.atk(), wantODATK)
	}
	if math.Abs(opA.interval()-wantODIntvl) > 1e-4 {
		t.Fatalf("S2 overdrive interval=%.4f, want %.4f", opA.interval(), wantODIntvl)
	}

	// 场景 B：锁定的敌人离开自身攻击范围 -> 立刻过载，且浮游单元保持锁敌继续追击
	opB := buildTmslotOp(t, 2, 80, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")
	rtB, _ := getOperatorState[tmslotRuntime](opB)
	opB.skillActive = true
	h.OnSkillActivate(opB, 0, false, nil)
	eB := newTmslotTestEnemy("Runner", 100000, 0, [2]float64{3, 2})
	h.Tick([]*operator{opB}, []*enemy{eB}, 0.5, 0.5, nil, &Verdict{})
	if rtB.overdrive {
		t.Fatalf("expected not overdrive while target in range at 0.5s")
	}
	// 敌人走出攻击范围 [10, 2]
	eB.position = [2]float64{10, 2}
	hpBefore := eB.hp
	h.Tick([]*operator{opB}, []*enemy{eB}, 1.0, 1.5, nil, &Verdict{})
	if !rtB.overdrive {
		t.Fatalf("expected immediate overdrive when locked target leaves operator range")
	}
	if eB.hp >= hpBefore {
		t.Fatalf("expected locked drones to keep damaging out-of-range target during S2, hpBefore=%.1f hp=%.1f", hpBefore, eB.hp)
	}

	// 技能结束：过载复位，浮游单元回收为 1，范围外锁敌解除
	opB.skillActive = false
	h.OnSkillDeactivate(opB)
	if rtB.overdrive || len(rtB.drones) != 1 || rtB.drones[0].target != nil {
		t.Fatalf("expected clean deactivate: overdrive=%v drones=%d target=%v", rtB.overdrive, len(rtB.drones), rtB.drones[0].target)
	}
}

func TestTmslotProductionBuildSpecFullAndRunSimE2E(t *testing.T) {
	cases := []struct {
		name      string
		elite     int
		level     int
		slot      int
		skillLv   int
		mastery   int
		mod       string
		modLvl    int
		wantSkill bool
	}{
		{name: "E0_S1_NoMod", elite: 0, level: 50, slot: 1, skillLv: 7, mastery: 0, wantSkill: true},
		{name: "E2_S1_Mod3", elite: 2, level: 80, slot: 1, skillLv: 10, mastery: 3, mod: tmslotModuleID, modLvl: 3, wantSkill: true},
		{name: "E2_S2_NoMod", elite: 2, level: 80, slot: 2, skillLv: 10, mastery: 3, wantSkill: true},
		{name: "E2_S2_Mod1", elite: 2, level: 80, slot: 2, skillLv: 10, mastery: 3, mod: tmslotModuleID, modLvl: 1, wantSkill: true},
		{name: "E2_S2_Mod2", elite: 2, level: 80, slot: 2, skillLv: 10, mastery: 3, mod: tmslotModuleID, modLvl: 2, wantSkill: true},
		{name: "E2_S2_Mod3", elite: 2, level: 80, slot: 2, skillLv: 10, mastery: 3, mod: tmslotModuleID, modLvl: 3, wantSkill: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":     tmslotCharID,
				"name":       "时隙",
				"elite":      tc.elite,
				"level":      tc.level,
				"potential":  1,
				"trust":      100,
				"skillLevel": tc.skillLv,
				"mastery": map[string]int{
					tmslotS1SkillID: tc.mastery,
					tmslotS2SkillID: tc.mastery,
				},
			}
			if tc.mod != "" {
				entry["module"] = tc.mod
				entry["moduleLevel"] = tc.modLvl
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			// main_01-07 高台格 [3,3] 朝下覆盖地面路径（E2 费用 23，t=15 时 DP 充足）
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"时隙","position":[3,3],"direction":"Down","time":15,"skill":%d,"auto_skill":true}]}`, tc.slot)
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
			if v.DamageDealt <= 0 {
				t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
			}
			skillUsed := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "时隙" {
					skillUsed = true
					break
				}
			}
			if tc.wantSkill && !skillUsed {
				t.Fatalf("expected skill activation event for 时隙, events=%+v", v.Events)
			}
		})
	}
}
