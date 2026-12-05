package main

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// TestAsclnSourceSpecCoverage 验证不同精英、潜能、技能等级和模组组合下的数据驱动规格解析
func TestAsclnSourceSpecCoverage(t *testing.T) {
	stBase := &OperatorStats{
		CharID:     asclnCharID,
		Elite:      0,
		Level:      50,
		Potential:  1,
	}
	specE0, err := buildAsclnSourceSpec(stBase, 1, 7)
	if err != nil {
		t.Fatalf("buildAsclnSourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeAsclnRuntimeConfig(specE0)
	if err != nil {
		t.Fatalf("decodeAsclnRuntimeConfig E0 failed: %v", err)
	}
	if math.Abs(cfgE0.T1MoveSpeed-(-0.12)) > 1e-6 {
		t.Errorf("E0 T1MoveSpeed expected -0.12, got %f", cfgE0.T1MoveSpeed)
	}
	if math.Abs(cfgE0.T1AtkRatio-0.06) > 1e-6 {
		t.Errorf("E0 T1AtkRatio expected 0.06, got %f", cfgE0.T1AtkRatio)
	}
	if cfgE0.T2Unlocked {
		t.Errorf("E0 should not unlock T2")
	}

	// 精英 2 满潜能 技能 3 专精 3 + X 模组 3 级
	stE2Max := &OperatorStats{
		CharID:      asclnCharID,
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      asclnXModuleID,
		ModuleLevel: 3,
	}
	specE2X, err := buildAsclnSourceSpec(stE2Max, 3, 10)
	if err != nil {
		t.Fatalf("buildAsclnSourceSpec E2X failed: %v", err)
	}
	cfgE2X, err := decodeAsclnRuntimeConfig(specE2X)
	if err != nil {
		t.Fatalf("decodeAsclnRuntimeConfig E2X failed: %v", err)
	}
	if !cfgE2X.T2Unlocked {
		t.Errorf("E2 should unlock T2")
	}
	if math.Abs(cfgE2X.T2AttackSpeed-10.0) > 1e-6 {
		t.Errorf("E2 Pot6 T2AttackSpeed expected 10, got %f", cfgE2X.T2AttackSpeed)
	}
	if math.Abs(cfgE2X.T2AttackSpeedAdd-6.0) > 1e-6 {
		t.Errorf("E2 T2AttackSpeedAdd expected 6, got %f", cfgE2X.T2AttackSpeedAdd)
	}
	// X 模组 3 级天赋一升级覆盖：atk_ratio 0.11, debuff_duration 30.0, trait 移速 -0.2
	if math.Abs(cfgE2X.T1AtkRatio-0.11) > 1e-6 {
		t.Errorf("E2X3 T1AtkRatio expected 0.11, got %f", cfgE2X.T1AtkRatio)
	}
	if math.Abs(cfgE2X.T1DebuffDuration-30.0) > 1e-6 {
		t.Errorf("E2X3 T1DebuffDuration expected 30.0, got %f", cfgE2X.T1DebuffDuration)
	}
	if math.Abs(cfgE2X.TraitMoveSpeed-(-0.2)) > 1e-6 {
		t.Errorf("E2X3 TraitMoveSpeed expected -0.2, got %f", cfgE2X.TraitMoveSpeed)
	}
	// 技能 3 数值
	if math.Abs(cfgE2X.S3Atk-0.5) > 1e-6 {
		t.Errorf("S3 Atk expected 0.5, got %f", cfgE2X.S3Atk)
	}
	if math.Abs(cfgE2X.S3BaseAttackTime-(-1.5)) > 1e-6 {
		t.Errorf("S3 BaseAttackTime expected -1.5, got %f", cfgE2X.S3BaseAttackTime)
	}
	if math.Abs(cfgE2X.S3TauntLevel-2.0) > 1e-6 {
		t.Errorf("S3 TauntLevel expected 2.0, got %f", cfgE2X.S3TauntLevel)
	}
	if math.Abs(cfgE2X.S3DamageHitratePhys-(-0.5)) > 1e-6 {
		t.Errorf("S3 DamageHitratePhys expected -0.5, got %f", cfgE2X.S3DamageHitratePhys)
	}
	if math.Abs(cfgE2X.S3AttackHpRatio-0.08) > 1e-6 {
		t.Errorf("S3 AttackHpRatio expected 0.08, got %f", cfgE2X.S3AttackHpRatio)
	}
}

// TestAsclnT1StackingAndDoT 验证第一天赋层数叠加、持续时间重置与 DoT 跳字伤害
func TestAsclnT1StackingAndDoT(t *testing.T) {
	cfg := &AsclnRuntimeConfig{
		T1MoveSpeed:      -0.18,
		T1AtkRatio:       0.10,
		T1MaxStackCnt:    3,
		T1DebuffDuration: 25.0,
		T1Interval:       1.0,
		RNGSeed:          12345,
	}
	rt := newAsclnRuntime(cfg)
	enemyIdx := 1

	// 命中第 1 次
	rt.ApplyT1Debuff(enemyIdx)
	st := rt.Debuffs[enemyIdx]
	if st.Stacks != 1 || st.RemainingTime != 25.0 {
		t.Fatalf("1st hit: stacks=%d, time=%f", st.Stacks, st.RemainingTime)
	}
	if mod := rt.EnemyMoveSpeedModifier(enemyIdx, false); math.Abs(mod-(-0.18)) > 1e-6 {
		t.Errorf("1 stack mod expected -0.18, got %f", mod)
	}

	// 命中第 2 次
	st.RemainingTime = 10.0 // 模拟时间过去
	rt.ApplyT1Debuff(enemyIdx)
	if st.Stacks != 2 || st.RemainingTime != 25.0 {
		t.Fatalf("2nd hit: stacks=%d, time=%f", st.Stacks, st.RemainingTime)
	}
	if mod := rt.EnemyMoveSpeedModifier(enemyIdx, false); math.Abs(mod-(-0.36)) > 1e-6 {
		t.Errorf("2 stacks mod expected -0.36, got %f", mod)
	}

	// 命中第 3 次（满层）
	rt.ApplyT1Debuff(enemyIdx)
	if st.Stacks != 3 {
		t.Fatalf("3rd hit: stacks=%d", st.Stacks)
	}
	if mod := rt.EnemyMoveSpeedModifier(enemyIdx, false); math.Abs(mod-(-0.54)) > 1e-6 {
		t.Errorf("3 stacks mod expected -0.54, got %f", mod)
	}

	// 命中第 4 次（超过上限，层数保持 3，时间刷新）
	st.RemainingTime = 5.0
	rt.ApplyT1Debuff(enemyIdx)
	if st.Stacks != 3 || st.RemainingTime != 25.0 {
		t.Fatalf("4th hit: stacks=%d, time=%f", st.Stacks, st.RemainingTime)
	}
}

// TestAsclnS3HitrateSamplingDeterministic 验证技能三确定性伪随机抽样（V-2 规范）
func TestAsclnS3HitrateSamplingDeterministic(t *testing.T) {
	cfg := &AsclnRuntimeConfig{
		Slot:                3,
		S3DamageHitratePhys: -0.50,
		S3DamageHitrateMag:  -0.50,
		S3AttackHpRatio:     0.08,
		TraitDodgeProb:      0.50,
		RNGSeed:             42,
	}

	// 运行两轮相同的 RNG 序列，断言完全可复现、逐位一致
	rt1 := newAsclnRuntime(cfg)
	rt1.SkillActive = true
	var res1 []bool
	for i := 0; i < 100; i++ {
		hit, _ := rt1.SampleHitChance(true, true, true)
		res1 = append(res1, hit)
	}

	rt2 := newAsclnRuntime(cfg)
	rt2.SkillActive = true
	for i := 0; i < 100; i++ {
		hit, _ := rt2.SampleHitChance(true, true, true)
		if hit != res1[i] {
			t.Fatalf("draw %d mismatch between run1 and run2: %v vs %v", i, res1[i], hit)
		}
	}

	// 严禁折抵为期望：验证确有 miss 和 dodge 产生
	if rt1.MissTriggers == 0 {
		t.Errorf("expected miss triggers > 0, got %d", rt1.MissTriggers)
	}
	if rt1.DodgeTriggers == 0 {
		t.Errorf("expected dodge triggers > 0, got %d", rt1.DodgeTriggers)
	}
}

// TestAsclnS2CorpseExplosion 验证技能二击倒尸爆传播
func TestAsclnS2CorpseExplosion(t *testing.T) {
	cfg := &AsclnRuntimeConfig{
		Slot:             2,
		S2RangeRadius:    1.3,
		T1DebuffDuration: 25.0,
		T1MaxStackCnt:    3,
	}
	rt := newAsclnRuntime(cfg)
	rt.SkillActive = true

	enemies := []*enemy{
		{index: 0, hp: 0, position: [2]float64{2.0, 2.0}, spec: SpawnSpec{IsFlying: false}}, // 死亡源点
		{index: 1, hp: 100, position: [2]float64{2.5, 2.0}, spec: SpawnSpec{IsFlying: false}}, // 距离 0.5 <= 1.3，受波及
		{index: 2, hp: 100, position: [2]float64{2.2, 2.0}, spec: SpawnSpec{IsFlying: true}},  // 飞行敌人，不受波及
		{index: 3, hp: 100, position: [2]float64{4.0, 4.0}, spec: SpawnSpec{IsFlying: false}}, // 距离 > 1.3，不受波及
	}

	rt.TriggerS2CorpseExplosion(enemies, [2]float64{2.0, 2.0})

	if _, ok := rt.Debuffs[1]; !ok {
		t.Errorf("enemy 1 in range should receive T1 debuff")
	}
	if _, ok := rt.Debuffs[2]; ok {
		t.Errorf("flight enemy 2 should not receive T1 debuff")
	}
	if _, ok := rt.Debuffs[3]; ok {
		t.Errorf("distant enemy 3 should not receive T1 debuff")
	}
}

func asclnBuildSpecForTest(t *testing.T, pos [2]int, dir string, skill int, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"阿斯卡纶","charId":"char_4132_ascln","elite":2,"level":90,"potential":6,"mainSkillLvl":7,"mastery":{"skchr_ascln_1":3,"skchr_ascln_2":3,"skchr_ascln_3":3}}]`)
	planBytes, err := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{{
			"operator":  "阿斯卡纶",
			"position":  pos,
			"direction": dir,
			"skill":     skill,
		}},
	})
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Difficulty:  "NORMAL",
		MaxTime:     maxTime,
		Plan:        planBytes,
		Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull ascln skill=%d pos=%v failed: %v", skill, pos, err)
	}
	if len(built.MissingKeys) != 0 {
		t.Fatalf("expected 0 MissingKeys, got %v", built.MissingKeys)
	}
	blob, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal Spec failed: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(blob, &spec); err != nil {
		t.Fatalf("unmarshal Spec failed: %v", err)
	}
	if len(spec.Operators) != 1 {
		t.Fatalf("expected 1 operator, got %d", len(spec.Operators))
	}
	return built, spec
}

// TestAsclnProductionT2HighgroundPrecomputeAndInterval 验证生产 BuildSpecFull 路径下：
// 1. 四邻高台判定在构建阶段预计算进 AsclnSource，OnDeploy 不依赖 spec.Stage 读盘；
// 2. T2 常驻攻速不重复计算，四邻有高台时准确叠加 +6 攻速；
// 3. S3 的 -1.5s 基础攻击间隔与 y-10 范围生效，且 taunt_level 闭环释放后不再上报 ascln.skill3.taunt_level。
func TestAsclnProductionT2HighgroundPrecomputeAndInterval(t *testing.T) {
	// [2,2] 在 main_01-07 上相邻 [2,1] 与 [1,2] 均为 HIGHLAND
	_, specHigh := asclnBuildSpecForTest(t, [2]int{2, 2}, "Right", 3, 60.0)
	opHighSpec := specHigh.Operators[0]
	if opHighSpec.AsclnSource == nil || !opHighSpec.AsclnSource.AdjacentHighground {
		t.Fatalf("expected AdjacentHighground=true at [2,2], got %+v", opHighSpec.AsclnSource)
	}

	// 验证 S3 taunt_level 已闭环释放，不再上报 ascln.skill3.taunt_level
	opHighSpecNoPlaceholders := opHighSpec
	opHighSpecNoPlaceholders.Placeholders = nil
	s3Spec := Spec{Operators: []OperatorSpec{opHighSpecNoPlaceholders}}
	s3Gaps := specMechanismGaps(&s3Spec)
	for _, g := range s3Gaps {
		if g.ID == "ascln.skill3.taunt_level" {
			t.Fatalf("expected ascln.skill3.taunt_level gap to be released, got %+v", s3Gaps)
		}
	}

	// 清空 specHigh.Stage 验证 OnDeploy 零读盘也能还原 AdjacentHighground
	specHigh.Stage = ""
	opHigh := &operator{
		spec: opHighSpec,
		hp:   opHighSpec.MaxHP,
		cell: [2]float64{float64(opHighSpec.Cell[0]), float64(opHighSpec.Cell[1])},
	}
	if err := (asclnHandler{}).OnDeploy(opHigh, &specHigh, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy high failed: %v", err)
	}
	if !opHigh.asclnRuntime.AdjacentHighground {
		t.Fatalf("expected runtime AdjacentHighground=true without spec.Stage")
	}
	// 常态间隔：3.5 * 100 / (100 + 10 + 6)
	wantHighIdle := 3.5 * 100.0 / 116.0
	if got := opHigh.interval(); math.Abs(got-wantHighIdle) > 1e-6 {
		t.Fatalf("highground idle interval expected %f, got %f", wantHighIdle, got)
	}
	// S3 开启后间隔：(3.5 - 1.5) * 100 / 116 且目标范围切换为 y-10
	opHigh.skillActive = true
	wantHighS3 := 2.0 * 100.0 / 116.0
	if got := opHigh.interval(); math.Abs(got-wantHighS3) > 1e-6 {
		t.Fatalf("highground S3 interval expected %f, got %f", wantHighS3, got)
	}
	if len(opHigh.targetRange()) <= len(opHighSpec.Range) {
		t.Fatalf("S3 targetRange expected expanded y-10 (> %d cells), got %d", len(opHighSpec.Range), len(opHigh.targetRange()))
	}

	// [4,3] 在 main_01-07 上四邻均为 LOWLAND（无高台）
	_, specLow := asclnBuildSpecForTest(t, [2]int{4, 3}, "Right", 3, 60.0)
	opLowSpec := specLow.Operators[0]
	if opLowSpec.AsclnSource == nil || opLowSpec.AsclnSource.AdjacentHighground {
		t.Fatalf("expected AdjacentHighground=false at [4,3], got %+v", opLowSpec.AsclnSource)
	}
	specLow.Stage = ""
	opLow := &operator{
		spec: opLowSpec,
		hp:   opLowSpec.MaxHP,
		cell: [2]float64{float64(opLowSpec.Cell[0]), float64(opLowSpec.Cell[1])},
	}
	if err := (asclnHandler{}).OnDeploy(opLow, &specLow, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy low failed: %v", err)
	}
	wantLowIdle := 3.5 * 100.0 / 110.0
	if got := opLow.interval(); math.Abs(got-wantLowIdle) > 1e-6 {
		t.Fatalf("non-highground idle interval expected %f, got %f", wantLowIdle, got)
	}
	opLow.skillActive = true
	wantLowS3 := 2.0 * 100.0 / 110.0
	if got := opLow.interval(); math.Abs(got-wantLowS3) > 1e-6 {
		t.Fatalf("non-highground S3 interval expected %f, got %f", wantLowS3, got)
	}
}

// TestAsclnProductionS1ChargeAndDoubleHitEndToEnd 验证生产 BuildSpecFull -> runSimContext 路径下
// S1「追袭」可充能 3 次且每次强击按 2 连击 × atk_scale 结算（不再误判为 Infinite 永久开启）。
func TestAsclnProductionS1ChargeAndDoubleHitEndToEnd(t *testing.T) {
	_, spec := asclnBuildSpecForTest(t, [2]int{4, 3}, "Right", 1, 25.0)
	opSpec := spec.Operators[0]
	if opSpec.Skill == nil {
		t.Fatal("expected S1 SkillSpec")
	}
	if opSpec.Skill.Infinite {
		t.Fatalf("Ascln S1 must not be Infinite")
	}
	if opSpec.Skill.MaxCharge != 3 {
		t.Fatalf("Ascln S1 MaxCharge expected 3, got %d", opSpec.Skill.MaxCharge)
	}
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
		t.Fatalf("expected 0 remaining gaps for Ascln S1, got %+v", gaps)
	}
	spec.CostInit = 99
	// t=0 部署后空转至 t=18s 攒满 3 层充能（initSP=4, spCost=7 -> 17s 达 21 SP）
	// 随后在 [18.0, 25.0] 内按 3.18s 间隔连续打出 3 次强化 2 连击（t=18.0, 21.2, 24.4），消耗完 3 层充能
	spec.MaxTime = 25.0
	spec.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s1", Name: "木桩S1", Time: 18.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext S1 failed: %v", err)
	}
	skillEvents := 0
	for _, ev := range v.Events {
		if ev.Kind == "skill" && ev.Who == opSpec.Name {
			skillEvents++
		}
	}
	if skillEvents != 3 {
		t.Fatalf("expected 3 S1 empowered swings in [18.0, 25.0] from 3 banked charges, got %d (events=%+v)", skillEvents, v.Events)
	}
	// 3 次 S1 出手：每次 2 击 × 2.1 × ATK = 12.6 × ATK（外加 T1 DoT）
	minExpected := 3.0 * 2.0 * 2.1 * opSpec.ATK
	if v.DamageDealt < minExpected {
		t.Fatalf("expected DamageDealt >= %f (3 empowered 2-hit swings of 2.1x ATK), got %f", minExpected, v.DamageDealt)
	}

	// 零充能对照：InitSP=0、t=0 出怪、MaxTime=6.5s 内仅普攻 2 次（不触发强化）
	specNoCharge := spec
	opNoCharge := specNoCharge.Operators[0]
	skNoCharge := *opNoCharge.Skill
	skNoCharge.InitSP = 0
	opNoCharge.Skill = &skNoCharge
	specNoCharge.Operators = []OperatorSpec{opNoCharge}
	specNoCharge.MaxTime = 6.5
	specNoCharge.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s1_plain", Name: "木桩普攻", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vPlain, err := runSimContext(context.Background(), &specNoCharge)
	if err != nil {
		t.Fatalf("runSimContext S1 plain failed: %v", err)
	}
	for _, ev := range vPlain.Events {
		if ev.Kind == "skill" {
			t.Fatalf("expected 0 S1 skill triggers with InitSP=0 in 6.5s (<7s), got %+v", vPlain.Events)
		}
	}
}

// TestAsclnProductionS2CorpseExplosionEndToEnd 验证生产 BuildSpecFull -> runSimContext 路径下
// S2「恩赐」击倒地面敌人触发尸爆且同一死敌不重复触发、S2 开启前已死敌人不补爆。
func TestAsclnProductionS2CorpseExplosionEndToEnd(t *testing.T) {
	_, spec := asclnBuildSpecForTest(t, [2]int{4, 3}, "Right", 2, 16.0)
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
		t.Fatalf("expected 0 remaining gaps for Ascln S2, got %+v", gaps)
	}
	spec.CostInit = 99
	// initSP=15, spCost=20 -> 自动开技（设 AutoTrigger=true 以便在 t=5s 开启 S2）
	spec.Operators[0].Skill.AutoTrigger = true
	// t=0.5 刷一只残血地面怪（S2 开启前已死亡，不得在 t=5s 补爆）
	// t=6.0 刷一只残血地面怪（S2 开启后在范围内死亡，应精确触发 1 次尸爆）
	// t=6.0 同坐标附近 1.0 格刷一只满血地面靶（不进入阿斯卡纶攻击范围，仅靠尸爆吃到 T1 DoT）
	// 阿斯卡纶在 [4,3] 朝 Right：范围最远到 x=6；把旁观木桩放在 (5.5, 4.0) 不？不对，(5,4) 在范围内。
	// 把爆源放 (5,3)，把旁观木桩放 (5.0, 2.0) —— x=5, y=2 在 main_01-07 高台(5,2)上？地面怪站 (4, 2) 距 (5,3) 为 sqrt(2)=1.414 > 1.3；
	// 放爆源在 (4.0, 2.5) 实格 (4,3)/(4,2)? 放爆源在 (5.0, 3.0)，旁观木桩在 (5.8, 3.0) 对应 cell (6,3) 距 0.8 <= 1.3，
	// 仅在 6.1s 刷新、于 t=6.1..9.0 之间在阿斯卡纶出手间隙被尸爆波及：
	// 阿斯卡纶在 t=0 落地，3.18s/次：0, 3.18, 6.36...
	// 实际上让爆源在 t=5.5 出现且 HP=10（在 t=6.36 被阿斯卡纶第一下击杀），旁观怪于 t=6.5 出现? 不行，t=6.5 才出现尸爆发生在 6.36！
	// 让旁观怪在 t=5.5 出现且置于 (5.0, 2.1) -> 距 (5.0, 3.0) 为 0.9 <= 1.3，但 cell(5,2) 不在阿斯卡纶基础范围(y=3 row)内！
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "pre_dead", Name: "早死怪", Time: 0.5, HP: 1, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "s2_victim", Name: "尸爆源", Time: 5.5, HP: 100, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "bystander", Name: "旁观靶", Time: 5.5, HP: 5000, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6.0, 4.1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext S2 failed: %v", err)
	}
	explosions := 0
	for _, ev := range v.Events {
		if ev.Kind == "ascln_s2_corpse_explosion" {
			explosions++
		}
	}
	if explosions != 1 {
		t.Fatalf("expected exactly 1 ascln_s2_corpse_explosion (no pre-S2 or duplicate trigger), got %d (events=%+v)", explosions, v.Events)
	}
	// 阿斯卡纶在 [4,3] 朝 Right 的 y-1 范围不含 (6,4)，旁观靶只能通过 (6,3) 尸爆吃到 T1 减益与 DoT 伤害
	if v.Kills != 2 {
		t.Fatalf("expected 2 kills (pre_dead + s2_victim), got %d", v.Kills)
	}
	// 阿斯卡纶自己普攻仅造成 1 + 100 = 101 实扣伤害；
	// 旁观靶距 (6,3) 为 1.1 <= 1.3，尸爆给它挂上 1 层 T1 DoT (10% * 2.3*ATK ≈ 230+/s * 9s ≈ 2000+)
	if v.DamageDealt < 1500.0 {
		t.Fatalf("expected bystander outside attack range to take T1 DoT from S2 corpse explosion (DamageDealt=%f)", v.DamageDealt)
	}
}

// TestAsclnS3TauntPriorityEndToEnd 验证阿斯卡纶 S3「降临」嘲讽等级选靶优先级与退技恢复：
// 1. 常态下伏击客基础嘲讽值为 -1，远程敌人优先攻击射程内 0 嘲讽友方（即便友方早于或晚于阿斯卡纶部署）；
// 2. 开启 S3 后嘲讽值变为 -1 + 2 = +1，远程敌人改打阿斯卡纶，保护后部署的残血友方不被集火；
// 3. S3 主动关闭或结束后嘲讽值恢复为 -1，远程敌人重新选靶攻击 0 嘲讽友方。
func TestAsclnS3TauntPriorityEndToEnd(t *testing.T) {
	_, spec := asclnBuildSpecForTest(t, [2]int{4, 3}, "Right", 3, 15.0)
	asclnSpec := spec.Operators[0]
	asclnSpec.Placeholders = nil
	asclnSpec.Skill.AutoTrigger = false
	asclnSpec.Skill.InitSP = asclnSpec.Skill.SPCost

	// 1. 直接核对 enemyTarget 选靶优先级（阿斯卡纶早于友方部署）
	asclnOp := &operator{spec: asclnSpec, hp: asclnSpec.MaxHP, cell: [2]float64{4, 3}}
	if err := (asclnHandler{}).OnDeploy(asclnOp, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	allyOp := &operator{
		spec: OperatorSpec{Name: "普通干员", CharID: "dummy_ally", Cell: [2]int{3, 3}, MaxHP: 550, ATK: 0, BlockCnt: 1, DamageType: "PHYSICAL"},
		hp:   550, cell: [2]float64{3, 3},
	}
	ranged := &enemy{
		index: 1, hp: 1e6, position: [2]float64{6, 3},
		spec: SpawnSpec{Name: "远程狙击", ApplyWay: "RANGED", AttackRange: 5.0, ATK: 100},
	}
	ops := []*operator{asclnOp, allyOp}
	if got := asclnOp.tauntLevel(); got != -1 {
		t.Fatalf("idle Ascalon tauntLevel expected -1, got %v", got)
	}
	if tgt := enemyTarget(ranged, ops, true); tgt != allyOp {
		t.Fatalf("idle enemyTarget expected allyOp (taunt 0 > -1), got %v", tgt)
	}
	asclnOp.skillActive = true
	if got := asclnOp.tauntLevel(); got != 1 {
		t.Fatalf("S3 active Ascalon tauntLevel expected 1 (-1+2), got %v", got)
	}
	if tgt := enemyTarget(ranged, ops, true); tgt != asclnOp {
		t.Fatalf("S3 active enemyTarget expected asclnOp (taunt 1 > 0 over later-deployed ally), got %v", tgt)
	}
	asclnOp.skillActive = false
	if tgt := enemyTarget(ranged, ops, true); tgt != allyOp {
		t.Fatalf("post-S3 enemyTarget expected revert to allyOp, got %v", tgt)
	}

	// 2. 端到端主循环验证：
	//    t=0.0 部署阿斯卡纶，t=0.5 部署残血友方（MaxHP=550，DEF=0）；
	//    远程怪（ATK=100，Interval=1.0）于 t=0.0 出现在 (6,3)，t=1,2,3,4 共打中友方 4 下（剩 150 HP）；
	//    t=4.5 开启阿斯卡纶 S3 至 t=9.5 关技：期间远程怪全部改打阿斯卡纶，友方存活；
	//    t=9.5 关技恢复后，远程怪改回打友方并在 t>=10.0 击杀友方。
	e2eSpec := Spec{
		FPS:           30,
		MaxTime:       15.0,
		Life:          3,
		CostInit:      99,
		RangedEnemies: true,
		Operators:     []OperatorSpec{asclnSpec, allyOp.spec},
		Deploys: []DeploySpec{
			{Time: 0.0, CharID: asclnCharID, Index: 0, AutoSkill: false},
			{Time: 0.5, CharID: "dummy_ally", Index: 1, AutoSkill: false},
		},
		SkillUses:  []SkillUseSpec{{Time: 4.5, Cell: [2]int{4, 3}}},
		SkillStops: []SkillStopSpec{{Time: 9.5, Operator: asclnSpec.Name}},
		Spawns: []SpawnSpec{{
			EnemyID: "ranged_sniper", Name: "远程测试手", Time: 0.0, HP: 1e6, ATK: 100, DEF: 0, RES: 0,
			DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 5.0, Interval: 1.0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		}},
	}
	v, err := runSimContext(context.Background(), &e2eSpec)
	if err != nil {
		t.Fatalf("runSimContext Ascalon S3 taunt E2E failed: %v", err)
	}
	allyDeathTime := -1.0
	for _, ev := range v.Events {
		if ev.Kind == "death" && ev.Who == "普通干员" {
			allyDeathTime = ev.T
		}
	}
	if allyDeathTime < 9.5 {
		t.Fatalf("expected 普通干员 protected during S3 [4.5, 9.5] and dying only after S3 ends (>=9.5s), got deathTime=%.3f events=%+v", allyDeathTime, v.Events)
	}
}
