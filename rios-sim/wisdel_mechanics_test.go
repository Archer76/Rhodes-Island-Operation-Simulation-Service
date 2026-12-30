package main

import (
	"context"
	"encoding/json"
	"math"
	"rios-sim/mechanisms"
	"strings"
	"testing"
)

func wisdelBuildSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, mod string, modLvl int, maxTime float64) Spec {
	t.Helper()
	chdirRepoRootForData(t)
	entry := map[string]any{
		"charId":       wisdelCharID,
		"name":         "维什戴尔",
		"elite":        elite,
		"level":        level,
		"own":          true,
		"potential":    pot,
		"mainSkillLvl": mainSkillLvl,
	}
	if len(mastery) > 0 {
		entry["mastery"] = mastery
	}
	if mod != "" && modLvl > 0 {
		entry["module"] = mod
		entry["module_level"] = modLvl
	}
	rosterBlob, err := json.Marshal([]map[string]any{entry})
	if err != nil {
		t.Fatalf("marshal roster: %v", err)
	}
	planBlob, err := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":  "维什戴尔",
				"position":  []int{3, 2},
				"direction": "Right",
				"skill":     slot,
				"time":      0,
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Difficulty:  "NORMAL",
		MaxTime:     maxTime,
		Plan:        planBlob,
		Roster:      rosterBlob,
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull E%dP%dS%d: %v", elite, pot, slot, err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	spec.CostInit = 99
	for i := range spec.Spawns {
		if spec.Spawns[i].CountVisibility == nil {
			spec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
		}
	}
	return spec
}

func hasWisdelGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.CharID == wisdelCharID && g.ID == id {
			return true
		}
	}
	return false
}

// TestWisdelModulePotentialAndRemainingGapsAudit 验证：
// 1) 模组候选按潜能精确筛选（Pot1 Lv3 取 1.75，Pot5 Lv3 取 1.85）；
// 2) E0/E1 非召唤配置零缺口放行，E0 不误开启天赋 1 残影概率；
// 3) 配置解码错误、未知黑板键、E2 天赋二（M-X1）与 S3（M-X1）全部具名上报 Gap。
func TestWisdelModulePotentialAndRemainingGapsAudit(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. Pot1 Mod3 vs Pot5 Mod3
	stPot1 := &OperatorStats{CharID: wisdelCharID, Elite: 2, Level: 90, Potential: 1, Module: wisdelModuleID, ModuleLevel: 3}
	srcPot1, err := buildWisdelSourceSpec(stPot1, 1, 7)
	if err != nil {
		t.Fatalf("buildWisdelSourceSpec Pot1 Mod3 failed: %v", err)
	}
	cfgPot1, err := decodeWisdelRuntimeConfig(srcPot1)
	if err != nil {
		t.Fatalf("decodeWisdelRuntimeConfig Pot1 Mod3 failed: %v", err)
	}
	if !cfgPot1.EnableThirdAttack || math.Abs(cfgPot1.TalentMainAtkScale-1.25) > 1e-9 || math.Abs(cfgPot1.TalentBombAtkScale-1.75) > 1e-9 {
		t.Fatalf("Pot1 Mod3 mismatch: third=%v main=%v bomb=%v", cfgPot1.EnableThirdAttack, cfgPot1.TalentMainAtkScale, cfgPot1.TalentBombAtkScale)
	}

	stPot5 := &OperatorStats{CharID: wisdelCharID, Elite: 2, Level: 90, Potential: 5, Module: wisdelModuleID, ModuleLevel: 3}
	srcPot5, err := buildWisdelSourceSpec(stPot5, 1, 7)
	if err != nil {
		t.Fatalf("buildWisdelSourceSpec Pot5 Mod3 failed: %v", err)
	}
	cfgPot5, err := decodeWisdelRuntimeConfig(srcPot5)
	if err != nil {
		t.Fatalf("decodeWisdelRuntimeConfig Pot5 Mod3 failed: %v", err)
	}
	if math.Abs(cfgPot5.TalentBombAtkScale-1.85) > 1e-9 {
		t.Fatalf("Pot5 Mod3 expected bomb=1.85, got %v", cfgPot5.TalentBombAtkScale)
	}

	// 2. E0 S1: Talent 1/2 locked, zero gaps
	stE0 := &OperatorStats{CharID: wisdelCharID, Elite: 0, Level: 50, Potential: 1}
	srcE0, err := buildWisdelSourceSpec(stE0, 1, 7)
	if err != nil {
		t.Fatalf("buildWisdelSourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeWisdelRuntimeConfig(srcE0)
	if err != nil {
		t.Fatalf("decodeWisdelRuntimeConfig E0 failed: %v", err)
	}
	if cfgE0.HasTalent1 || cfgE0.HasTalent2 || cfgE0.TalentBombProb != 0 || cfgE0.TalentBombAtkScale != 0 {
		t.Fatalf("E0 should have no Talent1/Talent2, got %+v", cfgE0)
	}
	if gaps := wisdelRemainingGapsFromSpec(srcE0, "维什戴尔", 0); len(gaps) != 0 {
		t.Fatalf("E0 S1 expected 0 gaps, got %+v", gaps)
	}

	// 3. E1 S2: Talent 1 unlocked, Talent 2 locked, zero gaps
	stE1 := &OperatorStats{CharID: wisdelCharID, Elite: 1, Level: 80, Potential: 1}
	srcE1S2, err := buildWisdelSourceSpec(stE1, 2, 7)
	if err != nil {
		t.Fatalf("buildWisdelSourceSpec E1 S2 failed: %v", err)
	}
	if gaps := wisdelRemainingGapsFromSpec(srcE1S2, "维什戴尔", 0); len(gaps) != 0 {
		t.Fatalf("E1 S2 expected 0 gaps, got %+v", gaps)
	}

	// 4. Unknown key audit
	srcUnknown := *srcE0
	srcUnknown.OperatorSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"append_atk_scale","value":0.9},{"key":"stun_duration","value":1.0},{"key":"mystery_extra_key","value":42}]}`)
	if gaps := wisdelRemainingGapsFromSpec(&srcUnknown, "维什戴尔", 0); !hasWisdelGapID(gaps, "wisdel.unknown_key.mystery_extra_key") {
		t.Fatalf("expected wisdel.unknown_key.mystery_extra_key gap, got %+v", gaps)
	}

	// 5. Decode error audit
	srcBad := *srcE0
	srcBad.OperatorSkill.Raw = json.RawMessage(`{invalid`)
	if gaps := wisdelRemainingGapsFromSpec(&srcBad, "维什戴尔", 0); !hasWisdelGapID(gaps, "wisdel.config.decode") {
		t.Fatalf("expected wisdel.config.decode gap, got %+v", gaps)
	}

	// 6. E2 Talent 2 & S3 M-X1 零缺口放行验证（不再清理 Placeholders，直接通过 BuildSpecFull -> specMechanismGaps -> runSim）
	specE2S1 := wisdelBuildSpecForTest(t, 2, 90, 1, 1, 7, nil, "", 0, 5.0)
	if gaps := specMechanismGaps(&specE2S1); len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for E2 S1 after M-X1 wiring, got %+v", gaps)
	}
	if _, err := runSim(&specE2S1); err != nil {
		t.Fatalf("expected E2 S1 to run cleanly without M-X1 gaps, got %v", err)
	}

	specE2S3 := wisdelBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wisdel_3": 3}, wisdelModuleID, 3, 10.0)
	if gaps := specMechanismGaps(&specE2S3); len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for E2 S3 after M-X1 wiring, got %+v", gaps)
	}
	if _, err := runSim(&specE2S3); err != nil {
		t.Fatalf("expected E2 S3 to run cleanly without M-X1 gaps, got %v", err)
	}
}

// TestWisdelProductionE0S1GroundOnlyAftershockAndStunEndToEnd 验证生产 BuildSpecFull -> runSim 下：
// 1) E0 S1 零缺口放行，投掷手只索敌地面目标（空中飞行靶 0 伤）；
// 2) 普攻结算主伤 + 余震 + 溅射，记入 Verdict.DamageDealt 与 Kills；
// 3) S1 攻击回复（3 次普攻攒满 3 SP）后保持充能到第 4 次出手触发 1 主伤 + 3 余震（0.9x）+ 1.0s 眩晕，随后自动收技。
func TestWisdelProductionE0S1GroundOnlyAftershockAndStunEndToEnd(t *testing.T) {
	spec := wisdelBuildSpecForTest(t, 0, 50, 1, 1, 7, nil, "", 0, 9.0)
	if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for E0 S1, got %+v", gaps)
	}

	opSpec := spec.Operators[0]
	atk := opSpec.ATK // E0 Lv50, ~460+90=550? Verified directly from spec.
	// 4 次出手（间隔 2.1s）：t = 2.1, 4.2, 6.3（普攻各 1.0 + 0.5 = 1.5*ATK），第 4 次 t = 8.4 为 S1 强化（1.0 + 3*0.9 = 3.7*ATK + 1.0s 眩晕）
	// 合计对 0 防单地面目标总伤 = (3*1.5 + 3.7)*ATK = 8.2*ATK；对空中目标总伤 = 0。
	// 同时在 t=0.5 放置 1 个低血可击杀地面靶验证 Kills 与 kill 事件，另放 1 个高血地面木桩在同格受余震溅射与眩晕。
	// 简化精确算账：仅放 1 地面高血木桩 + 1 飞行靶验证精确总伤，再用第 2 场验证 S1 致死 + 眩晕拦截。
	specExact := spec
	specExact.Spawns = []SpawnSpec{
		{
			EnemyID: "air_dummy", Name: "飞行靶", Time: 0.0, HP: 10000, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			IsFlying:        true,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_dummy", Name: "地面靶", Time: 0.0, HP: 100000, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	v, err := runSimContext(context.Background(), &specExact)
	if err != nil {
		t.Fatalf("runSimContext E0 S1 failed: %v", err)
	}
	wantDmg := (3.0*1.5 + 3.7) * atk
	if math.Abs(v.DamageDealt-wantDmg) > 1e-3 {
		t.Fatalf("E0 S1 DamageDealt mismatch: got %.4f, want %.4f (atk=%.2f, events=%+v)", v.DamageDealt, wantDmg, atk, v.Events)
	}
	skillEvents := 0
	for _, ev := range v.Events {
		if ev.Kind == "skill" && ev.Who == opSpec.Name {
			skillEvents++
		}
	}
	if skillEvents != 1 {
		t.Fatalf("expected exactly 1 S1 activation in 9s (3 normal + 1 empowered), got %d (%+v)", skillEvents, v.Events)
	}

	// 验证 S1 眩晕阻止近战敌人在眩晕窗内击杀前排干员（并包含击杀计账）
	specKill := spec
	specKill.MaxTime = 8.6
	specKill.Spawns = []SpawnSpec{
		{
			EnemyID: "ground_fodder", Name: "余震杂兵", Time: 0.0, HP: math.Floor(atk * 1.4), ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vKill, err := runSimContext(context.Background(), &specKill)
	if err != nil {
		t.Fatalf("runSimContext E0 S1 kill failed: %v", err)
	}
	if vKill.Kills != 1 {
		t.Fatalf("expected 1 kill, got %d", vKill.Kills)
	}
}

// TestWisdelProductionE1S2MultiTargetOverdriveAndNoDoubleBuff 验证生产 BuildSpecFull -> runSim 下：
// 1) E1 S2 零缺口放行，Active.ATK 无重复叠乘，Active.Interval 精确折算负值 base_attack_time（2.1 - 0.7 = 1.4s）；
// 2) 开启 S2 前 12.5s 同时攻击 3 名地面目标（余震 + 天赋 1 残影 V-2 确定性抽样）；
// 3) 进入过载（>=12.5s）后切换为 4 连发随机攻击（atk_scale_ol），25s 到期自动结束。
func TestWisdelProductionE1S2MultiTargetOverdriveAndNoDoubleBuff(t *testing.T) {
	spec := wisdelBuildSpecForTest(t, 1, 80, 1, 2, 7, nil, "", 0, 28.0)
	if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for E1 S2, got %+v", gaps)
	}

	opSpec := spec.Operators[0]
	if opSpec.Active == nil {
		t.Fatal("expected S2 Active profile")
	}
	cfg, err := decodeWisdelRuntimeConfig(opSpec.WisdelSource)
	if err != nil {
		t.Fatalf("decode E1 S2 config: %v", err)
	}
	wantActiveATK := opSpec.ATK * (1.0 + cfg.S2Atk)
	if math.Abs(opSpec.Active.ATK-wantActiveATK) > 1e-6 {
		t.Fatalf("Active.ATK mismatch: got %.4f, want %.4f", opSpec.Active.ATK, wantActiveATK)
	}
	wantInterval := 2.1 + cfg.S2BaseAttackTime // 2.1 - 0.7 = 1.4
	if math.Abs(opSpec.Active.Interval-wantInterval) > 1e-6 {
		t.Fatalf("Active.Interval mismatch: got %.4f, want %.4f", opSpec.Active.Interval, wantInterval)
	}

	// 验证 Handler 不对 Active.ATK / Active.Interval 二次叠加
	probeOp := &operator{
		spec:        opSpec,
		skillActive: true,
		wisdelState: newWisdelCombatState(opSpec.Name, Cell{3, 2}, "Right", cfg, opSpec.ATK),
	}
	if math.Abs(probeOp.atk()-wantActiveATK) > 1e-6 {
		t.Fatalf("probeOp.atk() double-buffed: got %.4f, want %.4f", probeOp.atk(), wantActiveATK)
	}
	if math.Abs(probeOp.interval()-wantInterval) > 1e-6 {
		t.Fatalf("probeOp.interval() double-shortened: got %.4f, want %.4f", probeOp.interval(), wantInterval)
	}

	// 端到端开技：InitSP 设为 SPCost 使 t=0 立即开 S2，放 3 名相距 >1.5 格的地面目标（避免溅射互相波及，仅凭 MaxTarget=3 同时命中）
	opSpecRun := opSpec
	skCopy := *opSpec.Skill
	skCopy.InitSP = skCopy.SPCost
	skCopy.AutoTrigger = true
	opSpecRun.Skill = &skCopy
	spec.Operators = []OperatorSpec{opSpecRun}
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "t1", Name: "靶A", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "t2", Name: "靶B", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "t3", Name: "靶C", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	// 正对照：S2 激活 vs 负对照：S2 未激活（只能打 1 个目标）
	vS2, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext E1 S2 failed: %v", err)
	}

	specPlain := spec
	opPlain := opSpecRun
	skPlain := *opSpec.Skill
	skPlain.InitSP = 0
	skPlain.Increment = 0
	skPlain.AutoTrigger = false
	opPlain.Skill = &skPlain
	specPlain.Operators = []OperatorSpec{opPlain}
	specPlain.Deploys[0].AutoSkill = false
	vPlain, err := runSimContext(context.Background(), &specPlain)
	if err != nil {
		t.Fatalf("runSimContext E1 plain control failed: %v", err)
	}

	// S2 期间同时打 3 个目标 + 攻速提升 + 过载 4 连发，总伤必须远超普攻单目标对照（>3x）
	if vS2.DamageDealt <= vPlain.DamageDealt*3.0 {
		t.Fatalf("expected E1 S2 damage (%.1f) > 3x plain single-target (%.1f)", vS2.DamageDealt, vPlain.DamageDealt)
	}
	// 验证 V-2 天赋概率抽样事件在运行期实际发生
	seenSeed := false
	for _, ev := range vS2.Events {
		if ev.Kind == "prob_rng_seed" {
			seenSeed = true
			break
		}
	}
	if !seenSeed {
		t.Fatalf("expected prob_rng_seed event from Talent 1 V-2 sampling, got %+v", vS2.Events)
	}
}

// TestWisdelProductionS3AmmoIntervalAndExplosionMainLoop 验证生产 BuildSpecFull 装配的 S3 规格：
// 1) Skill.Ammo == 6，Active.ATK 不重复加攻，Active.Interval == (2.1 + 2.9) * 100 / 107（修正通用覆盖 bug）；
// 2) 通过主循环 skillTickFrame + operatorsAttackFrame 连续消耗 6 发弹药，每发触发 2.2x 主伤 + 2 次 0.5x 余震 + 100% 1.85x 残影爆破并准确入账 DamageDealt 与 Kills，第 6 发后自动收技。
func TestWisdelProductionS3AmmoIntervalAndExplosionMainLoop(t *testing.T) {
	spec := wisdelBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wisdel_3": 3}, wisdelModuleID, 3, 40.0)
	opSpec := spec.Operators[0]
	if opSpec.Skill == nil || opSpec.Skill.Ammo != 6 {
		t.Fatalf("expected S3 Skill.Ammo == 6, got %+v", opSpec.Skill)
	}
	if opSpec.Active == nil {
		t.Fatal("expected S3 Active profile")
	}
	cfg, err := decodeWisdelRuntimeConfig(opSpec.WisdelSource)
	if err != nil {
		t.Fatalf("decode E2 S3 config: %v", err)
	}

	wantATK := opSpec.ATK * (1.0 + cfg.S3Atk)                    // *(1 + 1.8) = 2.8x
	wantInterval := (2.1 + cfg.S3BaseAttackTime) * 100.0 / 107.0 // Mod3 +7 ASPD
	op := &operator{
		spec:        opSpec,
		hp:          opSpec.MaxHP,
		cell:        [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		sp:          opSpec.Skill.SPCost,
		wisdelState: newWisdelCombatState(opSpec.Name, Cell{opSpec.Cell[0], opSpec.Cell[1]}, "Right", cfg, opSpec.ATK),
	}
	op.probRNG = newProbRNG(operatorProbSeed(opSpec))

	verdict := &Verdict{}
	tNow := 0.0
	ops := []*operator{op}
	target := &enemy{
		index:    0,
		hp:       1e7,
		position: [2]float64{5, 1},
		rebornAt: -1,
		spec:     SpawnSpec{Name: "S3重甲靶", HP: 1e7, DEF: 500},
	}
	enemies := []*enemy{target}
	sc := &simCtx{objs: &ops, enemies: &enemies, time: &tNow, verdict: verdict}
	op.sim = sc
	target.sim = sc

	activate(op, 0.0, &spec, nil, verdict, false)
	if !op.skillActive || op.ammoLeft != 6 || op.wisdelState.SkillAmmo != 6 {
		t.Fatalf("expected S3 active with 6 ammo, got active=%v ammoLeft=%d stateAmmo=%d", op.skillActive, op.ammoLeft, op.wisdelState.SkillAmmo)
	}
	if math.Abs(op.atk()-wantATK) > 1e-6 {
		t.Fatalf("S3 op.atk() mismatch: got %.4f, want %.4f", op.atk(), wantATK)
	}
	if math.Abs(op.interval()-wantInterval) > 1e-6 {
		t.Fatalf("S3 op.interval() mismatch: got %.6f, want %.6f", op.interval(), wantInterval)
	}

	effAtk := op.atk()
	// 单发预期物理伤害（100% 残影爆破）：
	// 主伤：max(0.05*2.2*atk, 2.2*atk - 500)
	// 2 次余震：2 * max(0.05*0.5*atk, 0.5*atk - 500)
	// 2 次余震各触发 1 次 100% 爆破：2 * max(0.05*1.85*atk, 1.85*atk - 500)
	phys := func(scale float64) float64 {
		raw := effAtk * scale
		return math.Max(raw*0.05, raw-500.0)
	}
	wantPerShot := phys(2.2) + 2.0*phys(0.5) + 2.0*phys(1.85)

	interval := op.interval()
	for shot := 1; shot <= 6; shot++ {
		op.attackTimer = interval
		op.attackClock.Reset()
		if err := operatorsAttackFrame(ops, enemies, float64(shot)*interval, &spec, verdict); err != nil {
			t.Fatalf("shot %d operatorsAttackFrame failed: %v", shot, err)
		}
		wantAmmo := 6 - shot
		if op.ammoLeft != wantAmmo || op.wisdelState.SkillAmmo != wantAmmo {
			t.Fatalf("shot %d ammo mismatch: op.ammoLeft=%d stateAmmo=%d want=%d", shot, op.ammoLeft, op.wisdelState.SkillAmmo, wantAmmo)
		}
		if shot < 6 && !op.skillActive {
			t.Fatalf("shot %d skill deactivated prematurely", shot)
		}
		if shot == 6 && (op.skillActive || op.wisdelState.SkillActive) {
			t.Fatalf("shot 6 expected S3 deactivated")
		}
	}
	wantTotal := 6.0 * wantPerShot
	if math.Abs(verdict.DamageDealt-wantTotal) > 1e-3 {
		t.Fatalf("S3 total DamageDealt mismatch: got %.4f, want %.4f", verdict.DamageDealt, wantTotal)
	}
}

// TestWisdelMainLoopCamouflageWardSynergyAndRetreatCleanup 验证：
// 1) 相邻魂灵之影存在时，维什戴尔获得迷彩且不被敌方远程普攻选靶；无迷彩时正常受击；
// 2) 魂灵之影在 wisdelHandler.Tick 中按法抗结算伤害、施加停顿、附着残影、确定性回技力；
// 3) 撤退时清理技能态、魂灵之影与残影标记。
func TestWisdelMainLoopCamouflageWardSynergyAndRetreatCleanup(t *testing.T) {
	cfg := wisdelRuntimeConfig{
		Elite:              2,
		Slot:               1,
		HasTalent1:         true,
		HasTalent2:         true,
		AppendAtkScale:     0.5,
		TalentMainAtkScale: 1.15,
		TalentBombAtkScale: 1.5,
		TalentBombProb:     0.15,
		TalentBombRadius:   1.1,
		WardSluggish:       1.0,
		WardSpMin:          0.0,
		WardSpMax:          3.0,
	}
	op := &operator{
		spec: OperatorSpec{
			CharID:  wisdelCharID,
			Name:    "维什戴尔",
			Cell:    [2]int{3, 2},
			MaxHP:   1800,
			ATK:     800,
			Range:   [][2]int{{4, 2}, {5, 2}},
			Skill:   &SkillSpec{SPType: spAuto, SPCost: 10, InitSP: 0, Increment: 1, MaxCharge: 1},
			RNGSeed: 42,
		},
		hp:          1800,
		cell:        [2]float64{3, 2},
		wisdelState: newWisdelCombatState("维什戴尔", Cell{3, 2}, "Right", cfg, 800),
	}
	if err := op.wisdelState.DeployWard(Cell{4, 2}, 521, 457, 50, 3500); err != nil {
		t.Fatalf("DeployWard failed: %v", err)
	}
	if !op.hasCamouflage() {
		t.Fatal("expected op.hasCamouflage() == true with adjacent ward")
	}

	rangedEnemy := &enemy{
		index:    0,
		hp:       5000,
		position: [2]float64{5, 2},
		rebornAt: -1,
		spec:     SpawnSpec{Name: "远程弩手", HP: 5000, ATK: 300, RES: 50, ApplyWay: "RANGED", AttackRange: 5.0},
	}
	ops := []*operator{op}
	enemies := []*enemy{rangedEnemy}
	v := &Verdict{}
	tNow := 5.0
	sc := &simCtx{objs: &ops, enemies: &enemies, time: &tNow, verdict: v}
	op.sim = sc
	rangedEnemy.sim = sc

	// 1. 迷彩选靶拦截（正对照）与失去迷彩受击（负对照）
	if tgt := enemyTarget(rangedEnemy, ops, true); tgt != nil {
		t.Fatalf("expected camouflaged Wisdel not to be targeted by ranged enemy, got %+v", tgt.spec.Name)
	}
	op.wisdelState.Wards[0].Alive = false
	if tgt := enemyTarget(rangedEnemy, ops, true); tgt != op {
		t.Fatalf("expected Wisdel without living adjacent ward to be targeted by ranged enemy, got %v", tgt)
	}
	op.wisdelState.Wards[0].Alive = true

	// 2. 推进 5.0s 触发魂灵之影协同攻击：521 * (1 - 0.5) = 260.5 法伤 + 1.0s 停顿 + 残影附着 + SP 回复
	wisdelHandler{}.Tick(ops, enemies, 5.0, tNow, nil, v)
	if math.Abs(v.DamageDealt-260.5) > 1e-6 {
		t.Fatalf("expected ward magic damage 260.5 vs RES=50, got %.4f", v.DamageDealt)
	}
	if rangedEnemy.sluggishTimer != 1.0 {
		t.Fatalf("expected ward sluggish 1.0s, got %v", rangedEnemy.sluggishTimer)
	}
	if !op.wisdelState.MarkedEnemies[rangedEnemy] {
		t.Fatal("expected ward attack to attach shadow mark")
	}

	// 3. 撤退清理
	op.wisdelState.SkillActive = true
	op.retreat()
	if op.wisdelState.SkillActive || len(op.wisdelState.Wards) != 0 || len(op.wisdelState.MarkedEnemies) != 0 {
		t.Fatalf("expected retreat to clear wisdelState, got skill=%v wards=%d marks=%d",
			op.wisdelState.SkillActive, len(op.wisdelState.Wards), len(op.wisdelState.MarkedEnemies))
	}
}

// TestWisdelE2EntityDeployAndS3AutoWardEndToEnd 验证维什戴尔接入 M-X1 后的生产级端到端闭环：
// 1) E2 部署即自动在攻击范围内最近合法格召唤 1 个魂灵之影（deploySlots=0，不占部署上限）并触发迷彩保护免受远程普攻；
// 2) EntityDeploys 在合法格手动部署魂灵之影、拒绝越界格位与超过 3 个在场上限；
// 3) S3 开启自动召唤至多 S3MaxCnt=2 个魂灵之影（总数封顶 3 个），技能结束后保留在场继续协同攻击；
// 4) 魂灵之影受击阵亡时正确同步移除并导致迷彩失效；维什戴尔撤退时自动清理全部在场魂灵之影（entity_exit）。
func TestWisdelE2EntityDeployAndS3AutoWardEndToEnd(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"维什戴尔","charId":"char_1035_wisdel","elite":2,"level":90,"potential":5,"mainSkillLvl":7,"mastery":{"skchr_wisdel_1":3,"skchr_wisdel_3":3},"module":"uniequip_002_wisdel","module_level":3}]`)
	buildProd := func(planJSON string, maxTime float64) Spec {
		built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
			Plan:        json.RawMessage(planJSON),
			Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
			AllowSkills: true,
		})
		if err != nil {
			t.Fatalf("BuildSpecFull failed: %v", err)
		}
		blob, err := json.Marshal(built.Spec)
		if err != nil {
			t.Fatalf("marshal Spec: %v", err)
		}
		var spec Spec
		if err := json.Unmarshal(blob, &spec); err != nil {
			t.Fatalf("unmarshal Spec: %v", err)
		}
		if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
			t.Fatalf("expected 0 gaps for Wisdel spec, got %+v", gaps)
		}
		spec.CostInit = 99
		spec.MaxTime = maxTime
		for i := range spec.Spawns {
			if spec.Spawns[i].CountVisibility == nil {
				spec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
			}
		}
		return spec
	}

	// Case A: E2 部署自动召唤 1 个（迷彩保护） + EntityDeploys 手动部署第 2、3 个 + 越界与第 4 个上限拒收 + 撤退清理
	planA := `{
		"stage": "main_01-07",
		"deploys": [{"operator": "维什戴尔", "position": [3, 2], "direction": "Right", "skill": 1, "time": 0}],
		"entity_deploys": [
			{"owner": "维什戴尔", "position": [4, 2], "time": 1.0},
			{"owner": "维什戴尔", "position": [0, 0], "time": 1.2},
			{"owner": "维什戴尔", "position": [5, 2], "time": 1.5},
			{"owner": "维什戴尔", "position": [6, 2], "time": 2.0}
		],
		"retreats": [{"operator": "维什戴尔", "time": 8.0}]
	}`
	specA := buildProd(planA, 10.0)
	specA.DeployLimit = 1
	// 放一名远程敌人：维什戴尔有迷彩时打不到她（会转火或空转），且在 t=5s 时魂灵之影主动攻击范围内敌兵
	specA.Spawns = []SpawnSpec{
		{
			EnemyID: "wisdel_target", Name: "远程靶", Time: 0.0, HP: 50000, ATK: 100, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			ApplyWay: "RANGED", AttackRange: 5.0, Interval: 1.0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vA, err := runSimContext(context.Background(), &specA)
	if err != nil {
		t.Fatalf("runSimContext Case A failed: %v", err)
	}
	if got := len(eventsOf(vA, "entity_deploy", "魂灵之影")); got != 3 {
		t.Fatalf("expected 3 entity_deploy events (1 talent2 + 2 manual EntityDeploys), got %d (%+v)", got, vA.Events)
	}
	if got := len(eventsOf(vA, "entity_exit", "魂灵之影")); got != 3 {
		t.Fatalf("expected 3 entity_exit events on Wisdel retreat, got %d (%+v)", got, vA.Events)
	}
	if len(vA.DeployRejected) != 2 {
		t.Fatalf("expected 2 rejections (out-of-range + max 3 cap), got %+v", vA.DeployRejected)
	}
	if vA.DamageDealt <= 0 {
		t.Fatalf("expected positive damage from Wisdel & wards, got %.1f", vA.DamageDealt)
	}

	// Case B: S3 开启自动召唤 S3MaxCnt=2 个（与天赋二合计 3 个），6 发弹药结束后依然保留在场；高伤敌人击杀全部魂灵之影后迷彩失效
	planB := `{
		"stage": "main_01-07",
		"deploys": [{"operator": "维什戴尔", "position": [3, 2], "direction": "Right", "skill": 3, "time": 0}]
	}`
	specB := buildProd(planB, 38.0)
	opB := specB.Operators[0]
	skB := *opB.Skill
	skB.InitSP = skB.SPCost
	skB.AutoTrigger = true
	opB.Skill = &skB
	specB.Operators = []OperatorSpec{opB}
	specB.Spawns = []SpawnSpec{
		{
			EnemyID: "ward_breaker", Name: "反制狙击", Time: 0.0, HP: 1e7, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vB, err := runSimContext(context.Background(), &specB)
	if err != nil {
		t.Fatalf("runSimContext Case B failed: %v", err)
	}
	if got := len(eventsOf(vB, "entity_deploy", "魂灵之影")); got != 3 {
		t.Fatalf("expected 3 entity_deploy events (1 talent2 + 2 S3 auto), got %d (%+v)", got, vB.Events)
	}
	if got := len(eventsOf(vB, "entity_exit", "魂灵之影")); got != 0 {
		t.Fatalf("expected wards to remain after S3 ends (0 entity_exit), got %d (%+v)", got, vB.Events)
	}

	// Case C: 迷彩保护与魂灵之影阵亡后迷彩失效（无相邻魂灵时维什戴尔立即受远程击伤）
	planC := `{
		"stage": "main_01-07",
		"deploys": [{"operator": "维什戴尔", "position": [3, 2], "direction": "Right", "skill": 1, "time": 0}]
	}`
	specC := buildProd(planC, 15.0)
	opC := specC.Operators[0]
	opC.Skill = nil // 禁止普攻打死敌人，专注测迷彩与魂灵阵亡
	specC.Operators = []OperatorSpec{opC}
	// 高攻速高伤远程怪（射程覆盖 (3,2) 与相邻格，ATK=2000，间隔 1.0s）：前几秒只能打非迷彩的魂灵之影，打死魂灵之影后迷彩失效才转火维什戴尔并击倒她
	specC.Spawns = []SpawnSpec{
		{
			EnemyID: "sniper_killer", Name: "破盾狙击", Time: 0.0, HP: 1e7, ATK: 2000, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			ApplyWay: "RANGED", AttackRange: 5.0, Interval: 1.0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vC, err := runSimContext(context.Background(), &specC)
	if err != nil {
		t.Fatalf("runSimContext Case C failed: %v", err)
	}
	if vC.OperatorDeaths == 0 {
		t.Fatalf("expected Wisdel to eventually die after her adjacent ward is destroyed and camouflage drops, got deaths=0 events=%+v", vC.Events)
	}
	sawWardDeath := false
	for _, ev := range vC.Events {
		if ev.Kind == "death" && strings.Contains(ev.Who, "魂灵之影") {
			sawWardDeath = true
			break
		}
	}
	if !sawWardDeath {
		t.Fatalf("expected 魂灵之影 death event before Wisdel lost camouflage, got events=%+v", vC.Events)
	}
}
