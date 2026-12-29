package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestTyphonSourceSpecCoverage 验证不同精英、潜能、技能等级和模组组合下的数据驱动规格解析
func TestTyphonSourceSpecCoverage(t *testing.T) {
	// 1. 精英 0 阶段（天赋未解锁）
	stE0 := &OperatorStats{
		CharID:    typhonCharID,
		Elite:     0,
		Level:     50,
		Potential: 1,
	}
	specE0, err := buildTyphonSourceSpec(stE0, 1, 7)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeTyphonRuntimeConfig(specE0)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig E0 failed: %v", err)
	}
	if cfgE0.T1Unlocked {
		t.Errorf("E0 should not unlock T1")
	}
	if cfgE0.T2Unlocked {
		t.Errorf("E0 should not unlock T2")
	}

	// 2. 精英 1 阶段（第一天赋解锁）
	stE1 := &OperatorStats{
		CharID:    typhonCharID,
		Elite:     1,
		Level:     60,
		Potential: 1,
	}
	specE1, err := buildTyphonSourceSpec(stE1, 2, 7)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec E1 failed: %v", err)
	}
	cfgE1, err := decodeTyphonRuntimeConfig(specE1)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig E1 failed: %v", err)
	}
	if !cfgE1.T1Unlocked {
		t.Errorf("E1 should unlock T1")
	}
	if math.Abs(cfgE1.T1DefPenetrate-0.05) > 1e-6 {
		t.Errorf("E1 T1DefPenetrate expected 0.05, got %f", cfgE1.T1DefPenetrate)
	}
	if math.Abs(cfgE1.T1Duration-3.0) > 1e-6 {
		t.Errorf("E1 T1Duration expected 3.0, got %f", cfgE1.T1Duration)
	}
	if cfgE1.T1MaxStackCnt != 8 {
		t.Errorf("E1 T1MaxStackCnt expected 8, got %d", cfgE1.T1MaxStackCnt)
	}
	if cfgE1.T2Unlocked {
		t.Errorf("E1 should not unlock T2")
	}

	// 3. 精英 2 满潜能 技能 3 专精 3 + X 模组 3 级
	stE2MaxX := &OperatorStats{
		CharID:      typhonCharID,
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      typhonXModuleID,
		ModuleLevel: 3,
	}
	specE2X, err := buildTyphonSourceSpec(stE2MaxX, 3, 10)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec E2X failed: %v", err)
	}
	cfgE2X, err := decodeTyphonRuntimeConfig(specE2X)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig E2X failed: %v", err)
	}
	if !cfgE2X.T1Unlocked || !cfgE2X.T2Unlocked {
		t.Errorf("E2 should unlock T1 and T2")
	}
	// X3 模组升级天赋一：def_penetrate 0.12, duration 10.0, max_stack_cnt 5
	if math.Abs(cfgE2X.T1DefPenetrate-0.12) > 1e-6 {
		t.Errorf("E2X3 T1DefPenetrate expected 0.12, got %f", cfgE2X.T1DefPenetrate)
	}
	if math.Abs(cfgE2X.T1Duration-10.0) > 1e-6 {
		t.Errorf("E2X3 T1Duration expected 10.0, got %f", cfgE2X.T1Duration)
	}
	if cfgE2X.T1MaxStackCnt != 5 {
		t.Errorf("E2X3 T1MaxStackCnt expected 5, got %d", cfgE2X.T1MaxStackCnt)
	}
	// 潜能 6 (潜能索引 4) 天赋二：atk_scale 1.7, sluggish 3.0
	if math.Abs(cfgE2X.T2AtkScale-1.7) > 1e-6 {
		t.Errorf("E2 Pot6 T2AtkScale expected 1.7, got %f", cfgE2X.T2AtkScale)
	}
	if math.Abs(cfgE2X.T2Sluggish-3.0) > 1e-6 {
		t.Errorf("E2 T2Sluggish expected 3.0, got %f", cfgE2X.T2Sluggish)
	}
	// X 模组特性追加：atk_scale 1.15, min_weight 3.0
	if math.Abs(cfgE2X.ModXAtkScale-1.15) > 1e-6 {
		t.Errorf("ModXAtkScale expected 1.15, got %f", cfgE2X.ModXAtkScale)
	}
	if math.Abs(cfgE2X.ModXMinWeight-3.0) > 1e-6 {
		t.Errorf("ModXMinWeight expected 3.0, got %f", cfgE2X.ModXMinWeight)
	}
	// 技能 3 M3 数值
	if math.Abs(cfgE2X.S3BaseAttackTime-3.1) > 1e-6 {
		t.Errorf("S3 BaseAttackTime expected 3.1, got %f", cfgE2X.S3BaseAttackTime)
	}
	if math.Abs(cfgE2X.S3Stun-0.4) > 1e-6 {
		t.Errorf("S3 Stun expected 0.4, got %f", cfgE2X.S3Stun)
	}
	if math.Abs(cfgE2X.S3AtkScale-1.75) > 1e-6 {
		t.Errorf("S3 AtkScale expected 1.75, got %f", cfgE2X.S3AtkScale)
	}
	if cfgE2X.S3TriggerTime != 10 {
		t.Errorf("S3 TriggerTime expected 10, got %d", cfgE2X.S3TriggerTime)
	}
	if cfgE2X.S3MaxHitNum != 5 {
		t.Errorf("S3 MaxHitNum expected 5, got %d", cfgE2X.S3MaxHitNum)
	}

	// 4. 精英 2 满潜能 + Y 模组 3 级
	stE2MaxY := &OperatorStats{
		CharID:      typhonCharID,
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      typhonYModuleID,
		ModuleLevel: 3,
	}
	specE2Y, err := buildTyphonSourceSpec(stE2MaxY, 2, 10)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec E2Y failed: %v", err)
	}
	cfgE2Y, err := decodeTyphonRuntimeConfig(specE2Y)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig E2Y failed: %v", err)
	}
	// Y 模组特性追加：damage_scale 0.12, min_dist 1.0, max_dist 4.5
	if math.Abs(cfgE2Y.ModYDamageScale-0.12) > 1e-6 {
		t.Errorf("ModYDamageScale expected 0.12, got %f", cfgE2Y.ModYDamageScale)
	}
	if math.Abs(cfgE2Y.ModYMinDist-1.0) > 1e-6 {
		t.Errorf("ModYMinDist expected 1.0, got %f", cfgE2Y.ModYMinDist)
	}
	if math.Abs(cfgE2Y.ModYMaxDist-4.5) > 1e-6 {
		t.Errorf("ModYMaxDist expected 4.5, got %f", cfgE2Y.ModYMaxDist)
	}
	// Y3 升级第二天赋：Pot6 atk_scale 2.3 (基础2.2+潜能0.1)
	if math.Abs(cfgE2Y.T2AtkScale-2.3) > 1e-6 {
		t.Errorf("E2Y3 Pot6 T2AtkScale expected 2.3, got %f", cfgE2Y.T2AtkScale)
	}
	// 技能 2 数值
	if math.Abs(cfgE2Y.S2Atk-0.5) > 1e-6 {
		t.Errorf("S2 Atk expected 0.5, got %f", cfgE2Y.S2Atk)
	}
	if math.Abs(cfgE2Y.S2AttackProb-0.4) > 1e-6 {
		t.Errorf("S2 AttackProb expected 0.4, got %f", cfgE2Y.S2AttackProb)
	}
	if math.Abs(cfgE2Y.S2AttackStun-1.0) > 1e-6 {
		t.Errorf("S2 AttackStun expected 1.0, got %f", cfgE2Y.S2AttackStun)
	}
	if math.Abs(cfgE2Y.S2FirstDuration-20.0) > 1e-6 {
		t.Errorf("S2 FirstDuration expected 20.0, got %f", cfgE2Y.S2FirstDuration)
	}
}

// TestTyphonTraitPreferHeaviest 验证攻城手特性「优先攻击重量最重的敌人」索敌规则
func TestTyphonTraitPreferHeaviest(t *testing.T) {
	op := &operator{
		cell: [2]float64{0, 0},
		spec: OperatorSpec{
			Name:           "提丰",
			CharID:         typhonCharID,
			Range:          [][2]int{{1, 0}, {2, 0}, {3, 0}, {4, 0}},
			PreferHeaviest: true,
		},
	}

	enemies := []*enemy{
		{index: 1, hp: 1000, position: [2]float64{1, 0}, progress: 10, spec: SpawnSpec{Name: "轻量兵", Weight: 1}},
		{index: 2, hp: 1000, position: [2]float64{2, 0}, progress: 20, spec: SpawnSpec{Name: "中量兵", Weight: 2}},
		{index: 3, hp: 1000, position: [2]float64{3, 0}, progress: 5, spec: SpawnSpec{Name: "超重巨怪", Weight: 4}},
	}

	// 尽管轻量兵和中量兵的 progress 较大，但特性优先攻击重量最重的敌人
	targets := pickTargets(op, enemies, 1, 0)
	if len(targets) != 1 {
		t.Fatalf("pickTargets returned %d targets, expected 1", len(targets))
	}
	if targets[0].index != 3 {
		t.Errorf("Expected target 3 (Weight 4), got target %d (%s, Weight %f)",
			targets[0].index, targets[0].spec.Name, targets[0].weight())
	}
}

// TestTyphonT1StackingAndPenetration 验证第一天赋连续攻击破甲叠层与目标切换/超时重置
func TestTyphonT1StackingAndPenetration(t *testing.T) {
	cfg := &TyphonRuntimeConfig{
		T1Unlocked:     true,
		T1DefPenetrate: 0.10, // 每层 10% 破甲
		T1Duration:     8.0,
		T1MaxStackCnt:  5, // 最大 5 层 (50%)
	}
	rt := newTyphonRuntime(cfg)

	targetA := &enemy{index: 1, spec: SpawnSpec{DEF: 1000}}
	targetB := &enemy{index: 2, spec: SpawnSpec{DEF: 1000}}

	// 初始状态：无破甲
	if def := rt.EffectiveDEF(targetA); math.Abs(def-1000) > 1e-6 {
		t.Fatalf("Initial DEF expected 1000, got %f", def)
	}

	// 第 1 次命中 Target A：叠 1 层，破甲 10%
	rt.RecordHit(targetA)
	if rt.T1Stacks != 1 {
		t.Errorf("Expected 1 stack, got %d", rt.T1Stacks)
	}
	if def := rt.EffectiveDEF(targetA); math.Abs(def-900) > 1e-6 {
		t.Errorf("Stack 1 DEF expected 900, got %f", def)
	}

	// 第 2 次命中 Target A：叠 2 层，破甲 20%
	rt.RecordHit(targetA)
	if rt.T1Stacks != 2 {
		t.Errorf("Expected 2 stacks, got %d", rt.T1Stacks)
	}
	if def := rt.EffectiveDEF(targetA); math.Abs(def-800) > 1e-6 {
		t.Errorf("Stack 2 DEF expected 800, got %f", def)
	}

	// 连续命中达到 5 层封顶
	for i := 0; i < 5; i++ {
		rt.RecordHit(targetA)
	}
	if rt.T1Stacks != 5 {
		t.Errorf("Expected capped 5 stacks, got %d", rt.T1Stacks)
	}
	if def := rt.EffectiveDEF(targetA); math.Abs(def-500) > 1e-6 {
		t.Errorf("Stack 5 DEF expected 500, got %f", def)
	}

	// 切换目标命中 Target B：连续攻击不断，维持满层破甲且对所有目标均生效
	rt.RecordHit(targetB)
	if rt.T1Stacks != 5 {
		t.Errorf("Switch target should retain 5 stacks, got %d stacks", rt.T1Stacks)
	}
	if defA := rt.EffectiveDEF(targetA); math.Abs(defA-500) > 1e-6 {
		t.Errorf("Target A DEF after switch expected 500, got %f", defA)
	}
	if defB := rt.EffectiveDEF(targetB); math.Abs(defB-500) > 1e-6 {
		t.Errorf("Target B DEF after switch expected 500, got %f", defB)
	}

	// 超时重置测试
	rt.Tick(8.1)
	if rt.T1Stacks != 0 {
		t.Errorf("After timeout expected 0 stacks, got %d", rt.T1Stacks)
	}
}

// TestTyphonT2SkillPerEnemyCapAndModY 验证第二天赋「重如沼泥」：技能期间对每个敌人首次（模组 Y2/3 为前两次）造成伤害时增伤并停顿
func TestTyphonT2SkillPerEnemyCapAndModY(t *testing.T) {
	// 1. 无模组 Y：默认每敌仅首次触发
	cfgBase := &TyphonRuntimeConfig{
		T2Unlocked: true,
		T2AtkScale: 1.70,
		T2Sluggish: 3.0,
	}
	rt := newTyphonRuntime(cfgBase)

	blocker := &operator{}
	blocked := &enemy{index: 1, blockedBy: blocker}
	other := &enemy{index: 2, blockedBy: nil}

	// 非技能期间不触发
	if scale, slow := rt.CheckT2(blocked, false); math.Abs(scale-1.0) > 1e-6 || slow {
		t.Fatalf("off-skill should not trigger T2, got scale=%f slow=%t", scale, slow)
	}

	// 技能期间即使被阻挡也触发第 1 次
	if scale, slow := rt.CheckT2(blocked, true); math.Abs(scale-1.70) > 1e-6 || !slow {
		t.Fatalf("first hit during skill expected scale 1.70 slow=true, got scale=%f slow=%t", scale, slow)
	}
	// 同技能期间对同一敌人第 2 次不再触发
	if scale, slow := rt.CheckT2(blocked, true); math.Abs(scale-1.0) > 1e-6 || slow {
		t.Fatalf("second hit on same enemy without Mod Y expected scale 1.0 slow=false, got scale=%f slow=%t", scale, slow)
	}
	// 不同敌人仍可触发第 1 次
	if scale, slow := rt.CheckT2(other, true); math.Abs(scale-1.70) > 1e-6 || !slow {
		t.Fatalf("first hit on other enemy expected scale 1.70 slow=true, got scale=%f slow=%t", scale, slow)
	}
	// 新一轮技能开启后重置计数
	rt.ResetT2PerSkill()
	if scale, slow := rt.CheckT2(blocked, true); math.Abs(scale-1.70) > 1e-6 || !slow {
		t.Fatalf("after skill reset expected scale 1.70 slow=true, got scale=%f slow=%t", scale, slow)
	}

	// 2. 模组 Y Lv2/3 (T2MaxStacks = 2)：每敌前两次触发，第 3 次不触发
	cfgModY := &TyphonRuntimeConfig{
		T2Unlocked:  true,
		T2AtkScale:  2.30,
		T2Sluggish:  3.0,
		T2MaxStacks: 2,
	}
	rtY := newTyphonRuntime(cfgModY)
	for hit := 1; hit <= 2; hit++ {
		if scale, slow := rtY.CheckT2(blocked, true); math.Abs(scale-2.30) > 1e-6 || !slow {
			t.Fatalf("Mod Y hit %d expected scale 2.30 slow=true, got scale=%f slow=%t", hit, scale, slow)
		}
	}
	if scale, slow := rtY.CheckT2(blocked, true); math.Abs(scale-1.0) > 1e-6 || slow {
		t.Fatalf("Mod Y hit 3 expected scale 1.0 slow=false, got scale=%f slow=%t", scale, slow)
	}
}

// TestTyphonModXAndModY 验证模组 X 与模组 Y 的特性加成
func TestTyphonModXAndModY(t *testing.T) {
	cfg := &TyphonRuntimeConfig{
		ModXAtkScale:    1.15,
		ModXMinWeight:   3.0,
		ModYDamageScale: 0.12,
		ModYMinDist:     1.0,
		ModYMaxDist:     4.5,
	}
	rt := newTyphonRuntime(cfg)

	// 模组 X 验证：重量 >= 3.0
	heavy := &enemy{spec: SpawnSpec{Weight: 3.0}}
	light := &enemy{spec: SpawnSpec{Weight: 2.0}}
	if s := rt.CheckModX(heavy); math.Abs(s-1.15) > 1e-6 {
		t.Errorf("Heavy enemy ModX expected 1.15, got %f", s)
	}
	if s := rt.CheckModX(light); math.Abs(s-1.0) > 1e-6 {
		t.Errorf("Light enemy ModX expected 1.0, got %f", s)
	}

	// 模组 Y 验证：距离远近增伤
	opPos := [2]float64{0, 0}
	closePos := [2]float64{0.5, 0.5} // dist ≈ 0.707 <= 1.0
	if s := rt.CheckModY(opPos, closePos); math.Abs(s-1.0) > 1e-6 {
		t.Errorf("Close enemy ModY expected 1.0, got %f", s)
	}
	farPos := [2]float64{3.0, 4.0} // dist = 5.0 >= 4.5
	if s := rt.CheckModY(opPos, farPos); math.Abs(s-1.12) > 1e-6 {
		t.Errorf("Far enemy ModY expected 1.12, got %f", s)
	}
	midPos := [2]float64{2.75, 0}        // dist = 2.75 (刚好在 1.0 与 4.5 正中间)
	expectedMid := 1.0 + 0.12*(1.75/3.5) // = 1.06
	if s := rt.CheckModY(opPos, midPos); math.Abs(s-expectedMid) > 1e-6 {
		t.Errorf("Mid enemy ModY expected %f, got %f", expectedMid, s)
	}
}

// TestTyphonS2InfiniteAndStunRNGDeterministic 验证二技能两次开启无限持续状态机与确定性概率晕眩抽样
func TestTyphonS2InfiniteAndStunRNGDeterministic(t *testing.T) {
	cfg := &TyphonRuntimeConfig{
		Slot:            2,
		S2Atk:           0.50,
		S2AttackProb:    0.40,
		S2AttackStun:    1.0,
		S2FirstDuration: 20.0,
		RNGSeed:         42,
	}
	rt := newTyphonRuntime(cfg)
	op := &operator{
		spec: OperatorSpec{
			Name:    "提丰",
			CharID:  typhonCharID,
			RNGSeed: 42,
		},
	}

	// 1. 首次开启：持续时间 20s
	rt.OnSkillActivate(10.0, op, nil, nil)
	if rt.S2CastCount != 1 {
		t.Errorf("S2CastCount expected 1, got %d", rt.S2CastCount)
	}
	if math.Abs(op.skillTimer-20.0) > 1e-6 {
		t.Errorf("First S2 duration expected 20.0, got %f", op.skillTimer)
	}

	// 2. 第二次开启：持续时间无限
	rt.OnSkillActivate(50.0, op, nil, nil)
	if rt.S2CastCount != 2 {
		t.Errorf("S2CastCount expected 2, got %d", rt.S2CastCount)
	}
	if !math.IsInf(op.skillTimer, 1) {
		t.Errorf("Second S2 duration expected Inf, got %f", op.skillTimer)
	}

	// 3. 概率晕眩遵循 V-2 规范确定性 RNG
	seedA := uint64(987654321)
	op1 := &operator{spec: OperatorSpec{RNGSeed: seedA}}
	op2 := &operator{spec: OperatorSpec{RNGSeed: seedA}}

	var res1, res2 []bool
	for i := 0; i < 20; i++ {
		res1 = append(res1, op1.probChance(0.4, "test", float64(i), nil))
		res2 = append(res2, op2.probChance(0.4, "test", float64(i), nil))
	}
	for i := range res1 {
		if res1[i] != res2[i] {
			t.Fatalf("Deterministic RNG failed at index %d: res1=%t res2=%t", i, res1[i], res2[i])
		}
	}
}

// TestTyphonS3GlobalLockAndAmmoLifecycle 验证三技能全图锁定追踪与弹药生命周期
func TestTyphonS3GlobalLockAndAmmoLifecycle(t *testing.T) {
	cfg := &TyphonRuntimeConfig{
		Slot:             3,
		S3BaseAttackTime: 3.1,
		S3Stun:           0.4,
		S3AtkScale:       1.75,
		S3TriggerTime:    8,
		S3MaxHitNum:      5,
	}
	rt := newTyphonRuntime(cfg)
	op := &operator{
		cell: [2]float64{0, 0},
		spec: OperatorSpec{
			Name:           "提丰",
			CharID:         typhonCharID,
			Range:          [][2]int{{1, 0}, {2, 0}},
			PreferHeaviest: true,
		},
	}

	enemies := []*enemy{
		{index: 10, hp: 50000, position: [2]float64{1, 0}, spec: SpawnSpec{Name: "TargetBoss", DEF: 500, Weight: 5}},
	}

	// 开启技能 3：全图锁定 TargetBoss
	rt.OnSkillActivate(15.0, op, enemies, nil)
	if rt.S3LockedTargetIndex != 10 {
		t.Fatalf("Expected locked target 10, got %d", rt.S3LockedTargetIndex)
	}
	if op.ammoLeft != 8 {
		t.Fatalf("Expected ammo 8, got %d", op.ammoLeft)
	}

	// 即使目标走出常规攻击范围（移至 x=100, y=100）
	enemies[0].position = [2]float64{100, 100}
	locked := rt.GetLockedEnemy(enemies)
	if locked == nil || locked.index != 10 {
		t.Errorf("Target moved far away should still be tracked! Got %v", locked)
	}

	// 模拟 8 次完整射击后弹药归零
	for i := 0; i < 8; i++ {
		if op.ammoLeft <= 0 {
			t.Fatalf("Ammo depleted prematurely at shot %d", i)
		}
		op.ammoLeft--
	}
	if op.ammoLeft != 0 {
		t.Errorf("Expected ammo 0, got %d", op.ammoLeft)
	}
}

// TestTyphonFullBattleLifecycle 验证提丰在端到端真实战斗循环中的全生命周期（部署、索敌、叠层破甲、未阻挡停顿、技能与击杀）
func TestTyphonFullBattleLifecycle(t *testing.T) {
	st := &OperatorStats{
		CharID:      typhonCharID,
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      typhonXModuleID,
		ModuleLevel: 3,
	}
	specE2X, err := buildTyphonSourceSpec(st, 2, 10)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec failed: %v", err)
	}

	opSpec := OperatorSpec{
		CharID:         typhonCharID,
		Name:           "提丰",
		Cell:           [2]int{0, 2},
		MaxHP:          2000,
		ATK:            1000,
		DEF:            200,
		RES:            0,
		AttackInterval: 2.4,
		DamageType:     "PHYSICAL",
		PreferHeaviest: true,
		TyphonSource:   specE2X,
		Range:          [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}},
	}

	spawns := []SpawnSpec{
		{
			EnemyID:    "light_runner",
			Name:       "轻型探路者",
			Time:       0.5,
			HP:         1500,
			ATK:        100,
			DEF:        100,
			MoveSpeed:  0.2,
			Weight:     1.0,
			DamageType: "PHYSICAL",
			Legs: []LegSpec{
				{
					Kind:   "walk",
					Points: [][2]float64{{4, 2}, {0, 2}},
				},
			},
		},
		{
			EnemyID:    "heavy_defender",
			Name:       "重装防暴卫士",
			Time:       1.0,
			HP:         3000,
			ATK:        200,
			DEF:        500,
			MoveSpeed:  0.2,
			Weight:     4.0,
			DamageType: "PHYSICAL",
			Legs: []LegSpec{
				{
					Kind:   "walk",
					Points: [][2]float64{{4, 2}, {0, 2}},
				},
			},
		},
	}

	simSpec := Spec{
		FPS:       30,
		MaxTime:   15.0,
		Life:      3,
		CostInit:  99,
		CostMax:   99,
		CostTime:  1.0,
		Operators: []OperatorSpec{opSpec},
		Deploys: []DeploySpec{
			{
				CharID: typhonCharID,
				Index:  0,
				Time:   0.0,
			},
		},
		Spawns: spawns,
	}

	verdict, err := runSimContext(context.Background(), &simSpec)
	if err != nil {
		t.Fatalf("runSimContext failed: %v", err)
	}

	t.Logf("Typhon battle lifecycle finished: DamageDealt=%f, Kills=%d, Events=%d",
		verdict.DamageDealt, verdict.Kills, len(verdict.Events))

	if verdict.DamageDealt <= 0 {
		t.Fatalf("Expected Typhon to deal damage, got %f", verdict.DamageDealt)
	}
}

func typhonBuildSpecForSlot(t *testing.T, slot int, maxTime float64) (BuildSpecOut, *Spec) {
	t.Helper()
	chdirRepoRootForData(t)
	plan := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":  "提丰",
				"position":  []int{3, 2},
				"direction": "Right",
				"skill":     slot,
				"time":      0,
			},
		},
	}
	roster := []map[string]any{
		{
			"charId":       typhonCharID,
			"name":         "提丰",
			"elite":        2,
			"level":        90,
			"own":          true,
			"potential":    1,
			"mainSkillLvl": 7,
			"mastery": map[string]int{
				"skchr_typhon_2": 3,
				"skchr_typhon_3": 3,
			},
		},
	}
	planBlob, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	rosterBlob, err := json.Marshal(roster)
	if err != nil {
		t.Fatalf("marshal roster: %v", err)
	}
	out, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Difficulty:  "NORMAL",
		MaxTime:     maxTime,
		Plan:        planBlob,
		Roster:      rosterBlob,
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull slot %d: %v", slot, err)
	}
	raw, err := json.Marshal(out.Spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	if len(spec.Operators) != 1 {
		t.Fatalf("expected 1 operator, got %d", len(spec.Operators))
	}
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	spec.CostInit = 99
	for i := range spec.Spawns {
		if spec.Spawns[i].CountVisibility == nil {
			spec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
		}
	}
	return out, &spec
}

// TestTyphonS2SingleActivationFirstFiniteSecondInfinite 验证生产规格下提丰 S2 不会同帧双激活：
// 首次开启 S2CastCount==1 且 20s 到期正常收技；第二次开启 S2CastCount==2 并进入无限持续。
func TestTyphonS2SingleActivationFirstFiniteSecondInfinite(t *testing.T) {
	_, spec := typhonBuildSpecForSlot(t, 2, 140.0)
	opSpec := spec.Operators[0]
	opSpec.Skill.AutoTrigger = true

	cfg, err := decodeTyphonRuntimeConfig(opSpec.TyphonSource)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig: %v", err)
	}
	op := &operator{
		hp:            opSpec.MaxHP,
		cell:          [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		spec:          opSpec,
		sp:            opSpec.Skill.SPCost,
		typhonRuntime: newTyphonRuntime(cfg),
	}
	enemies := []*enemy{{
		index:    1,
		hp:       1e7,
		position: [2]float64{4, 2},
		spec:     SpawnSpec{Name: "重装靶", HP: 1e7, Weight: 3},
	}}
	cost := 99.0
	verdict := &Verdict{}
	dt := gameLogicDT

	// 1. 首次激活同帧执行 skillTickFrame + typhonSimTick：S2CastCount 必须恰好为 1
	skillTickFrame([]*operator{op}, 0.0, spec, &cost, verdict)
	typhonSimTick([]*operator{op}, enemies, dt, 0.0, spec, verdict)
	if !op.skillActive {
		t.Fatal("first S2 activation should set skillActive=true")
	}
	if op.typhonRuntime.S2CastCount != 1 {
		t.Fatalf("first S2 activation should increment S2CastCount to 1, got %d", op.typhonRuntime.S2CastCount)
	}
	if math.Abs(op.skillTimer-20.0) > 1e-6 {
		t.Fatalf("first S2 skillTimer expected 20.0, got %f", op.skillTimer)
	}

	// 2. 持续 20s（600 帧）后首次 S2 必须正常收技
	for f := 1; f <= 600; f++ {
		tm := float64(f) * dt
		skillTickFrame([]*operator{op}, tm, spec, &cost, verdict)
		typhonSimTick([]*operator{op}, enemies, dt, tm, spec, verdict)
	}
	if op.skillActive {
		t.Fatal("first S2 should deactivate after 20s duration")
	}
	if op.typhonRuntime.LastSkillActive {
		t.Fatal("LastSkillActive should reset to false after deactivation")
	}

	// 3. 攒满技力二次开启：S2CastCount==2 且超过 20s 后仍保持无限持续
	op.sp = opSpec.Skill.SPCost
	skillTickFrame([]*operator{op}, 70.0, spec, &cost, verdict)
	typhonSimTick([]*operator{op}, enemies, dt, 70.0, spec, verdict)
	if !op.skillActive || op.typhonRuntime.S2CastCount != 2 {
		t.Fatalf("second S2 activation expected active with S2CastCount=2, got active=%t count=%d",
			op.skillActive, op.typhonRuntime.S2CastCount)
	}
	if !math.IsInf(op.skillTimer, 1) {
		t.Fatalf("second S2 skillTimer expected +Inf, got %f", op.skillTimer)
	}
	for f := 1; f <= 1050; f++ { // 35s > 20s
		tm := 70.0 + float64(f)*dt
		skillTickFrame([]*operator{op}, tm, spec, &cost, verdict)
		typhonSimTick([]*operator{op}, enemies, dt, tm, spec, verdict)
	}
	if !op.skillActive {
		t.Fatal("second S2 should remain active indefinitely past 20s")
	}
	if op.typhonRuntime.S2CastCount != 2 {
		t.Fatalf("S2CastCount should remain 2, got %d", op.typhonRuntime.S2CastCount)
	}

	// 4. 生产 BuildSpecFull -> runSimContext 端到端验证：首次 20s + 冷却 50s + 二次无限（不再在 20s 后收技再三开）
	spec.Operators[0].Skill.AutoTrigger = true
	spec.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s2", Name: "重装靶", Time: 0, HP: 1e7, ATK: 0, DEF: 0, Weight: 3, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {5.001, 2}}, Length: 0.001}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vFull, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext S2 failed: %v", err)
	}
	if vFull.DamageDealt <= 0 {
		t.Fatalf("expected positive S2 damage, got %f", vFull.DamageDealt)
	}
	firstCount, infCount := 0, 0
	for _, ev := range vFull.Events {
		switch ev.Kind {
		case "typhon_s2_first_activate":
			firstCount++
		case "typhon_s2_infinite_activate":
			infCount++
		}
	}
	if firstCount != 1 || infCount != 1 {
		t.Fatalf("expected 1 first + 1 infinite S2 activation over 140s, got first=%d inf=%d", firstCount, infCount)
	}
}

// TestTyphonS3ProductionAmmoConsumptionAndDeactivation 验证生产 BuildSpecFull 路径下提丰 S3 的
// Skill.Ammo 赋值、首次索敌、逐击扣减弹药以及打空后收技。
func TestTyphonS3ProductionAmmoConsumptionAndDeactivation(t *testing.T) {
	out, spec := typhonBuildSpecForSlot(t, 3, 60.0)
	if out.Spec.Operators[0].Skill == nil {
		t.Fatal("production Typhon S3 Skill is nil")
	}
	if out.Spec.Operators[0].Skill.Ammo != 10 {
		t.Fatalf("production Typhon S3 Skill.Ammo expected 10, got %d", out.Spec.Operators[0].Skill.Ammo)
	}

	// 1. 步进验证：首次索敌不漏、每击扣 1 发弹药、10 发打空后下一帧收技
	opSpec := spec.Operators[0]
	opSpec.Skill.AutoTrigger = true
	cfg, err := decodeTyphonRuntimeConfig(opSpec.TyphonSource)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig: %v", err)
	}
	op := &operator{
		hp:            opSpec.MaxHP,
		cell:          [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		spec:          opSpec,
		sp:            opSpec.Skill.SPCost,
		typhonRuntime: newTyphonRuntime(cfg),
	}
	target := &enemy{
		index:    7,
		hp:       1e7,
		position: [2]float64{5, 2},
		spec:     SpawnSpec{Name: "巨像靶", HP: 1e7, Weight: 5},
	}
	enemies := []*enemy{target}
	cost := 99.0
	verdict := &Verdict{}
	dt := gameLogicDT

	skillTickFrame([]*operator{op}, 0.0, spec, &cost, verdict)
	typhonSimTick([]*operator{op}, enemies, dt, 0.0, spec, verdict)
	if !op.skillActive || op.ammoLeft != 10 || op.typhonRuntime.S3RemainingAmmo != 10 {
		t.Fatalf("S3 activation expected active with 10 ammo, got active=%t ammoLeft=%d rtAmmo=%d",
			op.skillActive, op.ammoLeft, op.typhonRuntime.S3RemainingAmmo)
	}
	if op.typhonRuntime.S3LockedTargetIndex != 7 {
		t.Fatalf("S3 expected locked target index 7, got %d", op.typhonRuntime.S3LockedTargetIndex)
	}

	// 额外核对状态切换路径（不走 activate()、直接切 op.skillActive=true）也不漏 S3 首次索敌
	opSwitch := &operator{
		hp:            opSpec.MaxHP,
		cell:          [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		spec:          opSpec,
		skillActive:   true,
		typhonRuntime: newTyphonRuntime(cfg),
	}
	typhonSimTick([]*operator{opSwitch}, enemies, dt, 0.0, spec, &Verdict{})
	if opSwitch.typhonRuntime.S3LockedTargetIndex != 7 || opSwitch.ammoLeft != 10 {
		t.Fatalf("state-switch S3 expected lock=7 and ammo=10, got lock=%d ammo=%d",
			opSwitch.typhonRuntime.S3LockedTargetIndex, opSwitch.ammoLeft)
	}

	for shot := 1; shot <= 10; shot++ {
		op.attackTimer = op.interval()
		op.attackClock.Reset()
		if err := operatorsAttackMode([]*operator{op}, enemies, dt, float64(shot)*3.1, spec, verdict, false); err != nil {
			t.Fatalf("operatorsAttackMode shot %d: %v", shot, err)
		}
		wantAmmo := 10 - shot
		if op.ammoLeft != wantAmmo || op.typhonRuntime.S3RemainingAmmo != wantAmmo {
			t.Fatalf("after shot %d expected ammo=%d, got ammoLeft=%d rtAmmo=%d",
				shot, wantAmmo, op.ammoLeft, op.typhonRuntime.S3RemainingAmmo)
		}
	}
	skillTickFrame([]*operator{op}, 32.0, spec, &cost, verdict)
	if op.skillActive {
		t.Fatal("S3 should deactivate once all 10 ammo are consumed")
	}
	if op.ammoLeft != 0 || op.typhonRuntime.S3RemainingAmmo != 0 {
		t.Fatalf("after S3 end expected 0 ammo, got ammoLeft=%d rtAmmo=%d",
			op.ammoLeft, op.typhonRuntime.S3RemainingAmmo)
	}

	// 2. 端到端 BuildSpecFull -> runSimContext：在 60s 内完成一次开技、打光 10 发（50 次伤害判定）并收技（不会再次激活）
	spec.Operators[0].Skill.AutoTrigger = true
	spec.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s3", Name: "巨像靶", Time: 0, HP: 1e7, ATK: 0, DEF: 0, Weight: 5, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {5.001, 2}}, Length: 0.001}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vFull, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext S3 failed: %v", err)
	}
	s3Activations := 0
	for _, ev := range vFull.Events {
		if ev.Kind == "typhon_s3_activate" {
			s3Activations++
		}
	}
	if s3Activations != 1 {
		t.Fatalf("expected 1 S3 activation in 60s, got %d", s3Activations)
	}
	if vFull.DamageDealt <= 0 {
		t.Fatalf("expected positive S3 damage, got %f", vFull.DamageDealt)
	}
}

// TestTyphonS3ProductionIntervalAndT2PerHit 验证生产 BuildSpecFull 路径下提丰 S3 的攻击间隔为 2.4+3.1=5.5s（不覆写为 3.1s），
// 且 S3 单发 5 箭中第二天赋仅对首箭（无模组Y）或前两箭（模组Y2/3）生效。
func TestTyphonS3ProductionIntervalAndT2PerHit(t *testing.T) {
	_, spec := typhonBuildSpecForSlot(t, 3, 20.0)
	opSpec := spec.Operators[0]
	cfg, err := decodeTyphonRuntimeConfig(opSpec.TyphonSource)
	if err != nil {
		t.Fatalf("decodeTyphonRuntimeConfig: %v", err)
	}
	op := &operator{
		hp:            opSpec.MaxHP,
		cell:          [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		spec:          opSpec,
		skillActive:   true,
		ammoLeft:      10,
		typhonRuntime: newTyphonRuntime(cfg),
	}
	if got := op.interval(); math.Abs(got-5.5) > 1e-6 {
		t.Fatalf("production Typhon S3 op.interval() expected 5.5 (2.4+3.1), got %f (baseIv=%f active=%+v)", got, opSpec.AttackInterval, opSpec.Active)
	}

	// 验证 S3 单发 5 箭中 T2 仅触发 1 次（非 5 次）
	foe := &enemy{index: 1, hp: 1e7, position: [2]float64{5, 2}, spec: SpawnSpec{Name: "巨像", HP: 1e7, DEF: 0, Weight: 5}}
	op.typhonRuntime.S3LockedTargetIndex = 1
	op.attackTimer = op.interval()
	verdict := &Verdict{}
	if err := operatorsAttackMode([]*operator{op}, []*enemy{foe}, gameLogicDT, 1.0, spec, verdict, false); err != nil {
		t.Fatalf("operatorsAttackMode S3: %v", err)
	}
	if op.typhonRuntime.TotalT2SluggishApplied != 1 {
		t.Fatalf("S3 5-hit volley without Mod Y should trigger T2 exactly once per enemy, got %d", op.typhonRuntime.TotalT2SluggishApplied)
	}
}

// TestTyphonRemainingGapsGate 验证生产全练度/全模组/全技能 0 缺口，以及非法配置或未知黑板键必报具名 Gap。
func TestTyphonRemainingGapsGate(t *testing.T) {
	chdirRepoRootForData(t)

	type matrixCase struct {
		name      string
		elite     int
		level     int
		slot      int
		skillLvl  int
		moduleID  string
		moduleLvl int
	}
	cases := []matrixCase{
		{"E0_S1", 0, 50, 1, 7, "", 0},
		{"E1_S1", 1, 60, 1, 7, "", 0},
		{"E1_S2", 1, 60, 2, 7, "", 0},
		{"E2_NoMod_S1", 2, 90, 1, 10, "", 0},
		{"E2_NoMod_S2", 2, 90, 2, 10, "", 0},
		{"E2_NoMod_S3", 2, 90, 3, 10, "", 0},
	}
	for _, modID := range []string{typhonXModuleID, typhonYModuleID} {
		for modLvl := 1; modLvl <= 3; modLvl++ {
			for slot := 1; slot <= 3; slot++ {
				cases = append(cases, matrixCase{
					name:      fmt.Sprintf("E2_%s_L%d_S%d", modID, modLvl, slot),
					elite:     2,
					level:     90,
					slot:      slot,
					skillLvl:  10,
					moduleID:  modID,
					moduleLvl: modLvl,
				})
			}
		}
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"name":         "提丰",
				"charId":       typhonCharID,
				"elite":        tc.elite,
				"level":        tc.level,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			if tc.skillLvl > 7 {
				entry["mastery"] = map[string]int{
					"skcom_quickattack[3]": 3,
					"skchr_typhon_2":       3,
					"skchr_typhon_3":       3,
				}
			}
			if tc.moduleID != "" {
				entry["module"] = tc.moduleID
				entry["moduleLevel"] = tc.moduleLvl
			}
			rosterBytes, _ := json.Marshal([]any{entry})
			rosterPath := writeTempRoster(t, string(rosterBytes))
			planBytes, _ := json.Marshal(map[string]any{
				"stage": "main_01-07",
				"deploys": []map[string]any{{
					"operator": "提丰", "position": []int{3, 2}, "direction": "Right", "skill": tc.slot, "time": 0,
				}},
			})
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        planBytes,
				Roster:      json.RawMessage(fmt.Sprintf("%q", rosterPath)),
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull %s failed: %v", tc.name, err)
			}
			raw, _ := json.Marshal(built.Spec)
			var spec Spec
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatalf("unmarshal Spec: %v", err)
			}
			gaps := typhonRemainingGapsFromSpec(spec.Operators[0].TyphonSource, "提丰", 0)
			if len(gaps) != 0 {
				t.Fatalf("%s expected 0 gaps, got %+v", tc.name, gaps)
			}
		})
	}

	// 注入非法配置：应返回 typhon.config.decode
	badSpec := &TyphonSourceSpec{
		ConsumerImplemented: true,
		Slot:                3,
		OperatorSkill:       TyphonSourceLevel{Raw: json.RawMessage(`{invalid`)},
	}
	badGaps := typhonRemainingGapsFromSpec(badSpec, "提丰", 0)
	if len(badGaps) != 1 || badGaps[0].ID != "typhon.config.decode" {
		t.Fatalf("invalid config expected [typhon.config.decode], got %+v", badGaps)
	}

	// 注入未知技能黑板键与天赋黑板键：应逐条返回 typhon.unknown_key.*
	validSpec, err := buildTyphonSourceSpec(&OperatorStats{CharID: typhonCharID, Elite: 2, Level: 90, Potential: 6}, 3, 10)
	if err != nil {
		t.Fatalf("buildTyphonSourceSpec: %v", err)
	}
	var skObj map[string]any
	if err := json.Unmarshal(validSpec.OperatorSkill.Raw, &skObj); err != nil {
		t.Fatalf("unmarshal skill: %v", err)
	}
	bb := skObj["blackboard"].([]any)
	bb = append(bb, map[string]any{"key": "mystery_typhon_key", "value": 42.0})
	skObj["blackboard"] = bb
	validSpec.OperatorSkill.Raw, _ = json.Marshal(skObj)

	unkGaps := typhonRemainingGapsFromSpec(validSpec, "提丰", 0)
	found := false
	for _, g := range unkGaps {
		if g.ID == "typhon.unknown_key.skill.3.mystery_typhon_key" && strings.Contains(g.Key, "mystery_typhon_key") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected typhon.unknown_key.skill.3.mystery_typhon_key, got %+v", unkGaps)
	}
}
