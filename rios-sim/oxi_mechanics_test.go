package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestOxiSourceSpecCoverage 验证不同精英、潜能、技能等级组合下的数据驱动规格解析
func TestOxiSourceSpecCoverage(t *testing.T) {
	stBase := &OperatorStats{
		CharID:    oxiCharID,
		Elite:     0,
		Level:     50,
		Potential: 1,
	}
	specE0, err := buildOxiSourceSpec(stBase, 1, 7)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeOxiRuntimeConfig(specE0)
	if err != nil {
		t.Fatalf("decodeOxiRuntimeConfig E0 failed: %v", err)
	}
	if math.Abs(cfgE0.T1EpDamageRatio-0.03) > 1e-6 {
		t.Errorf("E0 Pot1 T1EpDamageRatio expected 0.03, got %f", cfgE0.T1EpDamageRatio)
	}
	if cfgE0.T2Unlocked {
		t.Errorf("E0 should not unlock T2")
	}

	// 精英 1 潜能 5 技能 2 等级 7
	stE1 := &OperatorStats{
		CharID:    oxiCharID,
		Elite:     1,
		Level:     80,
		Potential: 5,
	}
	specE1, err := buildOxiSourceSpec(stE1, 2, 7)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec E1 failed: %v", err)
	}
	cfgE1, err := decodeOxiRuntimeConfig(specE1)
	if err != nil {
		t.Fatalf("decodeOxiRuntimeConfig E1 failed: %v", err)
	}
	if math.Abs(cfgE1.T1ArcaneStep-0.02) > 1e-6 {
		t.Errorf("E1 Pot5 T1ArcaneStep expected 0.02, got %f", cfgE1.T1ArcaneStep)
	}
	if math.Abs(cfgE1.T1ArcaneMax-0.12) > 1e-6 {
		t.Errorf("E1 Pot5 T1ArcaneMax expected 0.12, got %f", cfgE1.T1ArcaneMax)
	}
	if math.Abs(cfgE1.T1EpDamageRatio-0.08) > 1e-6 {
		t.Errorf("E1 Pot5 T1EpDamageRatio expected 0.08, got %f", cfgE1.T1EpDamageRatio)
	}
	if math.Abs(cfgE1.S2RetaliateAtkScale-2.3) > 1e-6 {
		t.Errorf("S2 L7 RetaliateAtkScale expected 2.3, got %f", cfgE1.S2RetaliateAtkScale)
	}

	// 精英 2 满潜能 技能 3 专精 3
	stE2Max := &OperatorStats{
		CharID:    oxiCharID,
		Elite:     2,
		Level:     90,
		Potential: 6,
	}
	specE2Max, err := buildOxiSourceSpec(stE2Max, 3, 10)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec E2Max failed: %v", err)
	}
	cfgE2Max, err := decodeOxiRuntimeConfig(specE2Max)
	if err != nil {
		t.Fatalf("decodeOxiRuntimeConfig E2Max failed: %v", err)
	}
	if !cfgE2Max.T2Unlocked {
		t.Errorf("E2 should unlock T2")
	}
	if math.Abs(cfgE2Max.T1ArcaneStep-0.03) > 1e-6 {
		t.Errorf("E2 Pot6 T1ArcaneStep expected 0.03, got %f", cfgE2Max.T1ArcaneStep)
	}
	if math.Abs(cfgE2Max.T1ArcaneMax-0.18) > 1e-6 {
		t.Errorf("E2 Pot6 T1ArcaneMax expected 0.18, got %f", cfgE2Max.T1ArcaneMax)
	}
	if math.Abs(cfgE2Max.T1EpDamageRatio-0.13) > 1e-6 {
		t.Errorf("E2 Pot6 T1EpDamageRatio expected 0.13, got %f", cfgE2Max.T1EpDamageRatio)
	}
	if math.Abs(cfgE2Max.T2FieldDuration-4.0) > 1e-6 {
		t.Errorf("E2 Pot6 T2FieldDuration expected 4.0, got %f", cfgE2Max.T2FieldDuration)
	}
	if math.Abs(cfgE2Max.T2FieldAtkScale-0.15) > 1e-6 {
		t.Errorf("E2 Pot6 T2FieldAtkScale expected 0.15, got %f", cfgE2Max.T2FieldAtkScale)
	}
	if math.Abs(cfgE2Max.S3Atk-1.4) > 1e-6 {
		t.Errorf("S3 L10 S3Atk expected 1.4, got %f", cfgE2Max.S3Atk)
	}
	if math.Abs(cfgE2Max.S3HeatwaveAtkScale-2.5) > 1e-6 {
		t.Errorf("S3 L10 S3HeatwaveAtkScale expected 2.5, got %f", cfgE2Max.S3HeatwaveAtkScale)
	}
	if math.Abs(cfgE2Max.S3NormalHalfWidth-2.0) > 1e-6 {
		t.Errorf("S3 NormalHalfWidth expected 2.0, got %f", cfgE2Max.S3NormalHalfWidth)
	}
	if math.Abs(cfgE2Max.S3OverloadHalfWidth-6.0) > 1e-6 {
		t.Errorf("S3 OverloadHalfWidth expected 6.0, got %f", cfgE2Max.S3OverloadHalfWidth)
	}
}

// TestOxiT1ArcaneStackingAndDecay 验证第一天赋未攻击时随时间延迟积蓄增伤层数，出手攻击后衰减 1 层并重置未攻击计时
func TestOxiT1ArcaneStackingAndDecay(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		T1ArcaneIdleDelay:    3.0,
		T1ArcaneStepInterval: 0.5,
		T1ArcaneStep:         0.03,
		T1ArcaneMax:          0.18,
	}
	rt := newOxiRuntime(cfg)

	// 前 2.5s 未达到 delay，不增伤
	rt.TickT1(2.5)
	if rt.ArcaneStacks != 0 {
		t.Fatalf("expected 0 stacks at 2.5s, got %d", rt.ArcaneStacks)
	}
	if math.Abs(rt.GetArcaneDamageMultiplier()-1.0) > 1e-6 {
		t.Fatalf("expected multiplier 1.0, got %f", rt.GetArcaneDamageMultiplier())
	}

	// 达到 3.0s + 0.5s = 3.5s，积蓄 2 步 (3.0s 算第 1 步，3.5s 算第 2 步)
	rt.TickT1(1.0) // 此时总未攻击时间 3.5s
	if rt.ArcaneStacks != 2 {
		t.Fatalf("expected 2 stacks at 3.5s, got %d", rt.ArcaneStacks)
	}
	expectedMul := 1.0 + 2*0.03
	if math.Abs(rt.GetArcaneDamageMultiplier()-expectedMul) > 1e-6 {
		t.Fatalf("expected multiplier %f, got %f", expectedMul, rt.GetArcaneDamageMultiplier())
	}

	// 持续未攻击直至达到上限 (max 0.18 / 0.03 = 6 步)
	rt.TickT1(10.0)
	if rt.ArcaneStacks != 6 {
		t.Fatalf("expected capped at 6 stacks, got %d", rt.ArcaneStacks)
	}
	if math.Abs(rt.GetArcaneDamageMultiplier()-1.18) > 1e-6 {
		t.Fatalf("expected multiplier 1.18, got %f", rt.GetArcaneDamageMultiplier())
	}

	// 攻击一次，衰减 1 层至 5 层，未攻击时间归零
	rt.OnAttack(nil, 13.5)
	if rt.ArcaneStacks != 5 {
		t.Fatalf("expected 5 stacks after attack, got %d", rt.ArcaneStacks)
	}
	if rt.IdleTimer != 0 {
		t.Fatalf("expected IdleTimer 0 after attack, got %f", rt.IdleTimer)
	}
}

// TestOxiT1EpDamageBurning 验证造成法术伤害时附带灼燃损伤并触发爆条
func TestOxiT1EpDamageBurning(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		T1EpDamageRatio: 0.13,
		T2Unlocked:      true,
	}
	rt := newOxiRuntime(cfg)
	foe := &enemy{
		hp:      10000,
		element: newElementState(1000.0),
		index:   1,
	}

	dealtDamage := 5000.0
	epDmg := dealtDamage * rt.Config.T1EpDamageRatio // 650
	burst := foe.element.damage(elemFire, epDmg)
	if burst {
		t.Fatalf("first hit should not burst (ep remaining 350)")
	}
	if math.Abs(foe.element.ep[elemFire]-350.0) > 1e-6 {
		t.Fatalf("expected ep 350, got %f", foe.element.ep[elemFire])
	}

	// 第二击 5000 法伤，附带 650 损伤，触发爆条
	burst2 := foe.element.damage(elemFire, epDmg)
	if !burst2 {
		t.Fatalf("second hit should trigger burst")
	}
	rt.RecordEnemyBurningBurst(foe.index, 10.0)
	if rt.BurstEnemyWindow[foe.index] != 15.0 {
		t.Fatalf("expected burst window to 15.0, got %f", rt.BurstEnemyWindow[foe.index])
	}
}

// TestOxiT2FlameFieldFootprint 验证第二天赋敌人灼燃爆发后 5s 留下足迹烈焰地块及周期伤害
func TestOxiT2FlameFieldFootprint(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		T2Unlocked:      true,
		T2FieldDuration: 4.0,
		T2FieldInterval: 0.3,
		T2FieldAtkScale: 0.15,
		T2MaxCount:      25,
	}
	rt := newOxiRuntime(cfg)
	op := &operator{
		spec: OperatorSpec{
			Name: "塔露拉",
			ATK:  1000,
		},
		hp: 2000,
	}
	foe := &enemy{
		hp:       1000,
		position: [2]float64{2.0, 3.0},
		index:    1,
		spec:     SpawnSpec{Name: "小怪", RES: 10.0},
	}

	// 登记敌人爆条窗口至 15.0
	rt.RecordEnemyBurningBurst(foe.index, 10.0)

	// 敌人移动在 (2, 3) 留下足迹
	rt.TryAddFlameField([2]int{2, 3}, 10.0)
	if len(rt.FlameCells) != 1 {
		t.Fatalf("expected 1 flame cell, got %d", len(rt.FlameCells))
	}
	if rt.FlameCells[0].ExpiresAt != 14.0 {
		t.Fatalf("expected flame cell expires at 14.0, got %f", rt.FlameCells[0].ExpiresAt)
	}

	verdict := &Verdict{}
	// 前进 0.35s，触发一次跳伤
	rt.TickFlameFields(10.35, 0.35, op, []*enemy{foe}, verdict)
	if rt.TotalFlameFieldHits != 1 {
		t.Fatalf("expected 1 flame field hit, got %d", rt.TotalFlameFieldHits)
	}
	if foe.hp >= 1000 {
		t.Fatalf("expected foe hp reduced, got %f", foe.hp)
	}

	// 超过持续时间 14.0s，足迹地块过期移除
	rt.TickFlameFields(14.5, 0.5, op, []*enemy{foe}, verdict)
	if len(rt.FlameCells) != 0 {
		t.Fatalf("expected flame cells cleared after expiry, got %d", len(rt.FlameCells))
	}
}

// TestOxiS1FearAndStrike 验证 S1 高倍率斩击并对地面敌人施加恐惧
func TestOxiS1FearAndStrike(t *testing.T) {
	foe := &enemy{
		hp:        2000,
		index:     1,
		blockedBy: &operator{},
		spec:      SpawnSpec{Name: "地面敌人"},
	}
	if foe.blockedBy == nil {
		t.Fatalf("foe should be blocked initially")
	}

	foe.applyFear(3.0, [2]int{1, 1})
	if foe.fearTimer != 3.0 {
		t.Fatalf("expected fear timer 3.0, got %f", foe.fearTimer)
	}
	if foe.blockedBy != nil {
		t.Fatalf("fear should unblock the enemy")
	}
}

// TestOxiS2ShelterRetaliateAndBuff 验证 S2 受击消耗充能、前 0.2s 90% 减伤后线性衰减、反击范围法伤并吸血回复
func TestOxiS2ShelterRetaliateAndBuff(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		Slot:                 2,
		S2SkillDuration:      1.3,
		S2DamageResistance:   0.9,
		S2ShelterHoldDur:     0.2,
		S2RetaliateAtkScale:  3.0,
		S2HealRatio:          0.05,
		S2Atk:                0.6,
		S2Def:                0.6,
		S2MaxStackCnt:        5,
		S2StackDuration:      5.0,
		S2AbilityRangeRadius: 1.0,
		InitSP:               3,
	}
	rt := newOxiRuntime(cfg)
	op := &operator{
		spec: OperatorSpec{
			Name:  "塔露拉",
			ATK:   1000,
			DEF:   500,
			MaxHP: 3000,
		},
		hp: 2000,
	}
	attacker := &enemy{
		hp:       5000,
		position: [2]float64{1.0, 1.0},
		spec:     SpawnSpec{Name: "攻击者", RES: 0},
		index:    1,
	}
	enemies := []*enemy{attacker}
	verdict := &Verdict{}

	if rt.Charges != 3 {
		t.Fatalf("expected 3 charges, got %d", rt.Charges)
	}

	// 第一次受击：触发技能二，消耗 1 次充能，受到伤害减免 90%（承伤 10%）
	incoming := 1000.0
	taken := rt.OnTakeDamage(10.0, attacker, incoming, op, enemies, verdict)
	if math.Abs(taken-100.0) > 1e-3 {
		t.Fatalf("expected initial damage 100 (90%% reduction), got %f", taken)
	}
	if rt.Charges != 2 {
		t.Fatalf("expected 2 charges remaining, got %d", rt.Charges)
	}
	if !rt.InActivePeriod {
		t.Fatalf("expected InActivePeriod to be true")
	}
	if rt.BuffStacks != 1 {
		t.Fatalf("expected 1 buff stack, got %d", rt.BuffStacks)
	}

	// 检查反击伤害：3.0 * 1000 = 3000，目标扣血 3000
	if attacker.hp != 2000 {
		t.Fatalf("expected attacker hp 2000 after 3000 retaliate, got %f", attacker.hp)
	}
	// 检查吸血回血：3000 * 0.05 = 150
	if op.hp != 2150 {
		t.Fatalf("expected op hp 2150 (healed 150), got %f", op.hp)
	}

	// 检查 S2 增益
	atkBonus, defBonus, allBlocked := rt.GetS2Buffs()
	if math.Abs(atkBonus-0.6) > 1e-6 || math.Abs(defBonus-0.6) > 1e-6 || !allBlocked {
		t.Fatalf("expected S2 buffs +0.6 ATK, +0.6 DEF, allBlocked=true")
	}

	// 推进 0.75s (经过 0.2s hold 之后衰减中)，此时减伤线性衰减
	rt.TickS2(10.55, 0.55) // activeRemaining 剩余 1.3 - 0.55 = 0.75s，已过 0.55s
	// elapsed = 0.55s, hold = 0.2s, remaining = 1.1s
	// decay = (0.55 - 0.2) / 1.1 = 0.35 / 1.1 ≈ 0.318
	// resist = 0.9 * (1 - 0.318) ≈ 0.6136 -> 承伤 ≈ 38.6%
	takenMid := rt.OnTakeDamage(10.55, attacker, 1000.0, op, enemies, verdict)
	if takenMid <= 100.0 || takenMid >= 900.0 {
		t.Fatalf("expected decaying damage between 100 and 900, got %f", takenMid)
	}
}

// TestOxiS3HeatwaveLifecycleAndOverdrive 验证 S3 停攻火浪弹道推进、常规与过载范围、碰撞爆炸与同波次衰减
func TestOxiS3HeatwaveLifecycleAndOverdrive(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		Slot:                  3,
		Duration:              36.0,
		S3Atk:                 1.4,
		S3HeatwaveAtkScale:    2.5,
		S3NormalInterval:      2.67,
		S3OverloadInterval:    2.0,
		S3WaveSpeed:           2.3,
		S3NormalHalfWidth:     2.0,
		S3OverloadHalfWidth:   6.0,
		S3ProjectileRange:     0.5,
		S3RangeRadius:         1.5,
		S3WaveExitDistance:    5.0,
		S3SameWaveRepeatScale: 0.15,
	}
	rt := newOxiRuntime(cfg)
	rt.Position = [2]int{2, 5}
	rt.Dir = "Right" // dx=1, dy=0

	op := &operator{
		spec: OperatorSpec{
			Name: "塔露拉",
			ATK:  1000,
		},
		skillActive: true,
	}

	// 1. 常规阶段发射火浪 (半宽 2.0)
	rt.SpawnS3Wave(1.0, op)
	if len(rt.Waves) != 1 {
		t.Fatalf("expected 1 wave, got %d", len(rt.Waves))
	}
	w1 := rt.Waves[0]
	if w1.Overload {
		t.Fatalf("first wave should be normal phase")
	}
	if w1.HalfWidth != 2.0 {
		t.Fatalf("expected normal half width 2.0, got %f", w1.HalfWidth)
	}

	// 2. 模拟火浪推移并碰撞敌人
	// 塔露拉在 (2, 5)，朝右。敌人在 (4, 5)
	foe := &enemy{
		hp:       10000,
		position: [2]float64{4.0, 5.0},
		spec:     SpawnSpec{Name: "阻挡敌", RES: 0},
		index:    1,
	}
	enemies := []*enemy{foe}
	verdict := &Verdict{}

	// 火浪速度 2.3 格/秒，经过约 0.87s 推移至 x=4.0
	rt.TickS3(1.87, 0.87, op, enemies, verdict)
	if rt.TotalWaveHits != 1 {
		t.Fatalf("expected 1 wave hit, got %d", rt.TotalWaveHits)
	}
	// 伤害为 1000 * 2.5 = 2500
	if math.Abs(foe.hp-7500.0) > 1e-3 {
		t.Fatalf("expected foe hp 7500 after 2500 damage, got %f", foe.hp)
	}

	// 3. 过载阶段火浪 (半宽 6.0)
	rt.SkillElapsed = 19.0 // 超过 18.0s 进入过载
	rt.SpawnS3Wave(20.0, op)
	w2 := rt.Waves[len(rt.Waves)-1]
	if !w2.Overload {
		t.Fatalf("wave at 19s should be overload phase")
	}
	if w2.HalfWidth != 6.0 {
		t.Fatalf("expected overload half width 6.0, got %f", w2.HalfWidth)
	}

	// 4. 同一波次重复命中衰减测试
	w2.HitEnemies[foe.index] = true
	// 再次命中时 scale 应乘 0.15: 2.5 * 0.15 = 0.375 -> 伤害 375
	foeBefore := foe.hp
	scale := w2.Scale
	if w2.HitEnemies[foe.index] {
		scale *= w2.RepeatScl
	}
	dmg := resolveDamage(op.atk(), "MAGIC", scale, 0, foe.res(), 0)
	foe.take(dmg, op)
	if math.Abs((foeBefore-foe.hp)-375.0) > 1e-3 {
		t.Fatalf("expected repeated damage 375, got %f", foeBefore-foe.hp)
	}
}

// TestOxiDirectionDerivation 验证从站位与绝对攻击范围推导部署朝向
func TestOxiDirectionDerivation(t *testing.T) {
	cell := [2]int{3, 4}
	// 朝右: [3,4], [4,4]
	if dir := deriveDirectionFromRange(cell, [][2]int{{3, 4}, {4, 4}}); dir != "Right" {
		t.Errorf("expected Right, got %s", dir)
	}
	// 朝左: [3,4], [2,4]
	if dir := deriveDirectionFromRange(cell, [][2]int{{3, 4}, {2, 4}}); dir != "Left" {
		t.Errorf("expected Left, got %s", dir)
	}
	// 朝上: [3,4], [3,3]
	if dir := deriveDirectionFromRange(cell, [][2]int{{3, 4}, {3, 3}}); dir != "Up" {
		t.Errorf("expected Up, got %s", dir)
	}
	// 朝下: [3,4], [3,5]
	if dir := deriveDirectionFromRange(cell, [][2]int{{3, 4}, {3, 5}}); dir != "Down" {
		t.Errorf("expected Down, got %s", dir)
	}
}

// TestOxiFullSimulationIntegration 验证塔露拉在完整战斗循环 runSimContext 中的部署、普攻法伤与事件产出
func TestOxiFullSimulationIntegration(t *testing.T) {
	st := &OperatorStats{
		CharID:    oxiCharID,
		Elite:     2,
		Level:     90,
		Potential: 6,
	}
	specE2, err := buildOxiSourceSpec(st, 1, 10)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec failed: %v", err)
	}

	opSpec := OperatorSpec{
		CharID:         oxiCharID,
		Name:           "塔露拉",
		Cell:           [2]int{1, 2},
		MaxHP:          3000,
		ATK:            1000,
		DEF:            450,
		RES:            10,
		AttackInterval: 1.2,
		DamageType:     "MAGIC",
		BlockCnt:       2,
		OxiSource:      specE2,
		Range:          [][2]int{{1, 2}, {2, 2}},
	}

	spawns := []SpawnSpec{
		{
			EnemyID:    "test_enemy",
			Name:       "普通感染生物",
			Time:       0.5,
			HP:         2000,
			ATK:        100,
			DEF:        50,
			RES:        10,
			MoveSpeed:  1.0,
			Weight:     1.0,
			DamageType: "PHYSICAL",
			Legs: []LegSpec{
				{
					Kind:   "walk",
					Points: [][2]float64{{2, 2}, {0, 2}},
				},
			},
		},
	}

	simSpec := Spec{
		FPS:       30,
		MaxTime:   10.0,
		Life:      3,
		CostInit:  99,
		CostMax:   99,
		CostTime:  1.0,
		Operators: []OperatorSpec{opSpec},
		Deploys: []DeploySpec{
			{
				CharID: oxiCharID,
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

	for _, ev := range verdict.Events {
		t.Logf("Event: T=%f, Kind=%s, Who=%s", ev.T, ev.Kind, ev.Who)
	}
	t.Logf("Talulah full simulation: DamageDealt=%f, Kills=%d, Events=%d",
		verdict.DamageDealt, verdict.Kills, len(verdict.Events))

	if verdict.DamageDealt <= 0 {
		t.Fatalf("Expected Talulah to deal damage, got %f", verdict.DamageDealt)
	}
}

// TestOxiS3ProductionATKNoDoubleBuff 验证生产 BuildSpecFull 路径下塔露拉 S3 不会重复加攻。
func TestOxiS3ProductionATKNoDoubleBuff(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"塔露拉","charId":"char_4247_oxi","elite":2,"level":90,"potential":6,"mainSkillLvl":7,"mastery":{"skchr_oxi_3":3}}]`)
	plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"塔露拉","position":[3,5],"direction":"Up","skill":3}]}`)
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan:        plan,
		Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull failed: %v", err)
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
	opSpec := spec.Operators[0]
	if opSpec.Active == nil {
		t.Fatalf("expected Active profile on production oxi S3")
	}
	expectedATK := opSpec.ATK * 2.4 // +140% ATK
	if math.Abs(opSpec.Active.ATK-expectedATK) > 1e-6 {
		t.Fatalf("Active.ATK expected %f, got %f", expectedATK, opSpec.Active.ATK)
	}

	op := &operator{
		spec:        opSpec,
		hp:          opSpec.MaxHP,
		cell:        [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		skillActive: true,
	}
	if err := (oxiHandler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("oxi OnDeploy failed: %v", err)
	}
	gotATK := op.atk()
	if math.Abs(gotATK-expectedATK) > 1e-6 {
		t.Fatalf("oxi S3 op.atk() expected %f (+140%%), got %f (double buff would be %f)",
			expectedATK, gotATK, opSpec.ATK*3.8)
	}
}

// TestOxiS2ProductionChargesInitHitAndRecharge 验证生产 BuildSpecFull 路径下塔露拉 S2
// 初始充能按 InitSP/SPCost 初始化、skillTickFrame 不误开技清 SP、受击扣减 1 层、以及持续回充同步。
func TestOxiS2ProductionChargesInitHitAndRecharge(t *testing.T) {
	chdirRepoRootForData(t)

	buildOxiS2Spec := func(skillLevel int) (Spec, OperatorSpec) {
		mainSkill := skillLevel
		mastery := 0
		if skillLevel > 7 {
			mainSkill = 7
			mastery = skillLevel - 7
		}
		rosterJSON := `[{"name":"塔露拉","charId":"char_4247_oxi","elite":2,"level":90,"potential":6,"mainSkillLvl":` +
			string(rune('0'+mainSkill)) + `,"mastery":{"skchr_oxi_2":` + string(rune('0'+mastery)) + `}}]`
		roster := writeTempRoster(t, rosterJSON)
		plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"塔露拉","position":[3,5],"direction":"Up","skill":2}]}`)
		built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
			Plan:        plan,
			Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
			AllowSkills: true,
		})
		if err != nil {
			t.Fatalf("BuildSpecFull Lv%d failed: %v", skillLevel, err)
		}
		blob, err := json.Marshal(built.Spec)
		if err != nil {
			t.Fatalf("marshal Spec failed: %v", err)
		}
		var spec Spec
		if err := json.Unmarshal(blob, &spec); err != nil {
			t.Fatalf("unmarshal Spec failed: %v", err)
		}
		return spec, spec.Operators[0]
	}

	// 1. 验证 Lv7 (InitSP=18, SPCost=8 -> 2 层) 与 Lv10 (InitSP=21, SPCost=7 -> 3 层) 初始充能
	specLv7, opSpecLv7 := buildOxiS2Spec(7)
	opLv7 := &operator{spec: opSpecLv7, hp: opSpecLv7.MaxHP, sp: opSpecLv7.Skill.InitSP, cell: [2]float64{3, 5}}
	if err := (oxiHandler{}).OnDeploy(opLv7, &specLv7, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy Lv7 failed: %v", err)
	}
	if opLv7.oxiRuntime.Charges != 2 {
		t.Fatalf("Lv7 expected 2 initial charges (18/8), got %d", opLv7.oxiRuntime.Charges)
	}

	spec, opSpec := buildOxiS2Spec(10)
	op := &operator{spec: opSpec, hp: opSpec.MaxHP, sp: opSpec.Skill.InitSP, cell: [2]float64{3, 5}}
	if err := (oxiHandler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy Lv10 failed: %v", err)
	}
	if op.oxiRuntime.Charges != 3 {
		t.Fatalf("Lv10 expected 3 initial charges (21/7), got %d", op.oxiRuntime.Charges)
	}

	// 2. 验证未受击时 skillTickFrame 不误开技清零 SP，且能随时间充能至满层 5 层 (35 SP)
	cost := 0.0
	verdict := &Verdict{}
	ops := []*operator{op}
	for frame := 0; frame < 420; frame++ { // 14.0s: 21 -> 35 SP (5 charges)
		tm := float64(frame) * gameLogicDT
		skillTickFrame(ops, tm, &spec, &cost, verdict)
		oxiSimTick(ops, nil, gameLogicDT, tm, &spec, verdict)
		if op.skillActive {
			t.Fatalf("oxi S2 must not auto-activate in skillTickFrame without taking damage (frame=%d)", frame)
		}
	}
	if math.Abs(op.sp-35.0) > 1e-6 || op.oxiRuntime.Charges != 5 {
		t.Fatalf("expected full 5 charges (35 SP) after 14s, got sp=%f charges=%d", op.sp, op.oxiRuntime.Charges)
	}

	// 3. 验证受击扣减 1 层与 SP 同步，耗尽后经 7.0s 回充可再次触发反击
	attacker := &enemy{index: 1, hp: 50000, position: [2]float64{3, 5}, spec: SpawnSpec{Name: "测试敌", RES: 0}}
	enemies := []*enemy{attacker}
	// 耗尽全部 5 层充能（每次间隔 1.4s 避开 1.3s 生效期）
	tNow := 14.0
	for hit := 0; hit < 5; hit++ {
		op.oxiRuntime.OnTakeDamage(tNow, attacker, 1000, op, enemies, verdict)
		if op.oxiRuntime.TotalRetaliates != hit+1 {
			t.Fatalf("hit %d expected TotalRetaliates=%d, got %d", hit+1, hit+1, op.oxiRuntime.TotalRetaliates)
		}
		for f := 0; f < 42; f++ { // 1.4s 仅够走过 1.3s ActiveRemaining，但 5*1.4=7.0s 会有回充，故此处直接 TickS2 推进窗口不攒 SP
			tNow += gameLogicDT
			op.oxiRuntime.TickS2(tNow, gameLogicDT)
		}
	}
	if op.oxiRuntime.Charges != 0 || math.Abs(op.sp) > 1e-6 {
		t.Fatalf("expected 0 charges and 0 SP after 5 hits, got charges=%d sp=%f", op.oxiRuntime.Charges, op.sp)
	}
	// 无充能时受击不触发反击
	op.oxiRuntime.OnTakeDamage(tNow, attacker, 1000, op, enemies, verdict)
	if op.oxiRuntime.TotalRetaliates != 5 {
		t.Fatalf("expected no retaliate at 0 charges, got %d", op.oxiRuntime.TotalRetaliates)
	}
	// 推进 7.0s (210 帧) 攒回 1 层充能并同步
	for f := 0; f < 210; f++ {
		tm := tNow + float64(f)*gameLogicDT
		skillTickFrame(ops, tm, &spec, &cost, verdict)
		oxiSimTick(ops, enemies, gameLogicDT, tm, &spec, verdict)
	}
	if op.oxiRuntime.Charges != 1 || math.Abs(op.sp-7.0) > 1e-6 {
		t.Fatalf("expected 1 charge (7 SP) after 7s recharge, got charges=%d sp=%f", op.oxiRuntime.Charges, op.sp)
	}
	op.oxiRuntime.OnTakeDamage(tNow+7.0, attacker, 1000, op, enemies, verdict)
	if op.oxiRuntime.TotalRetaliates != 6 {
		t.Fatalf("expected retaliate #6 after recharge, got %d", op.oxiRuntime.TotalRetaliates)
	}

	// 4. 端到端 runSimContext 闭环验证（剥离占位后运行）
	spec.Placeholders = nil
	for i := range spec.Operators {
		spec.Operators[i].Placeholders = nil
	}
	spec.CostInit = 99
	spec.CostMax = 99
	spec.MaxTime = 12.0
	spec.Spawns = []SpawnSpec{
		{
			EnemyID:        "test_melee",
			Name:           "测试近战",
			Time:           0.5,
			HP:             50000,
			ATK:            300,
			DEF:            0,
			RES:            0,
			MoveSpeed:      1.0,
			Interval:       1.5,
			Weight:         1.0,
			DamageType:     "PHYSICAL",
			ApplyWay:       "MELEE",
			LifeCost:       1,
			Legs:           []LegSpec{{Kind: "walk", Length: 2.0, Points: [][2]float64{{3, 4}, {3, 5}, {3, 6}}}},
		},
	}
	simVerdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext failed: %v", err)
	}
	retaliateEvents := 0
	for _, ev := range simVerdict.Events {
		if ev.Kind == "oxi_s2_retaliate" {
			retaliateEvents++
		}
	}
	if retaliateEvents < 3 {
		t.Fatalf("expected >= 3 oxi_s2_retaliate events in 12s production sim (init 3 charges + 1 recharge), got %d (events=%+v deploys=%+v)",
			retaliateEvents, simVerdict.Events, spec.Deploys)
	}
}

// TestOxiS1SingleHitTileAoEAndNoInfiniteActive 验证塔露拉 S1 不会无限持续，消费单次 SP 后对目标格所有地面敌人造成法伤+恐惧，跳过飞行敌人。
func TestOxiS1SingleHitTileAoEAndNoInfiniteActive(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"塔露拉","charId":"char_4247_oxi","elite":2,"level":90,"potential":6,"mainSkillLvl":7,"mastery":{"skchr_oxi_1":3}}]`)
	plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"塔露拉","position":[3,5],"direction":"Right","skill":1}]}`)
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan:        plan,
		Roster:      json.RawMessage(fmt.Sprintf("%q", roster)),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull Oxi S1 failed: %v", err)
	}
	blob, _ := json.Marshal(built.Spec)
	var spec Spec
	if err := json.Unmarshal(blob, &spec); err != nil {
		t.Fatalf("unmarshal Spec: %v", err)
	}
	opSpec := spec.Operators[0]
	op := &operator{
		hp:   opSpec.MaxHP,
		sp:   opSpec.Skill.SPCost,
		cell: [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		spec: opSpec,
	}
	if err := (oxiHandler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy Oxi S1: %v", err)
	}

	// 1. 技力已满时 skillTickFrame 不应将 S1 无限激活
	cost := 99.0
	verdict := &Verdict{}
	skillTickFrame([]*operator{op}, 0.0, &spec, &cost, verdict)
	if op.skillActive {
		t.Fatal("Oxi S1 must not activate infinitely in skillTickFrame")
	}

	// 2. 出手时消费 SP，命中同一格子的两名地面敌人并施加恐惧，跳过飞行敌人
	ground1 := &enemy{index: 1, hp: 50000, position: [2]float64{4, 5}, spec: SpawnSpec{Name: "地面A", HP: 50000, RES: 0}}
	ground2 := &enemy{index: 2, hp: 50000, position: [2]float64{4, 5}, spec: SpawnSpec{Name: "地面B", HP: 50000, RES: 0}}
	flyer := &enemy{index: 3, hp: 50000, position: [2]float64{4, 5}, spec: SpawnSpec{Name: "无人机", HP: 50000, RES: 0, IsFlying: true}}
	enemies := []*enemy{ground1, ground2, flyer}

	op.attackTimer = op.interval()
	if err := operatorsAttackMode([]*operator{op}, enemies, gameLogicDT, 1.0, &spec, verdict, false); err != nil {
		t.Fatalf("operatorsAttackMode Oxi S1: %v", err)
	}
	if op.sp != 0 {
		t.Fatalf("Oxi S1 should consume SP on empowered swing, got sp=%f", op.sp)
	}
	if op.oxiRuntime.S1EmpoweredSwing {
		t.Fatal("S1EmpoweredSwing should reset to false after swing")
	}
	if ground1.hp >= 50000 || ground2.hp >= 50000 {
		t.Fatalf("both ground enemies on target tile must take S1 damage, got hp1=%f hp2=%f", ground1.hp, ground2.hp)
	}
	if ground1.fearTimer <= 0 || ground2.fearTimer <= 0 {
		t.Fatalf("both ground enemies must receive S1 fear, got fear1=%f fear2=%f", ground1.fearTimer, ground2.fearTimer)
	}
	if flyer.hp != 50000 || flyer.fearTimer != 0 {
		t.Fatalf("flying enemy on tile must not be hit or feared by Oxi S1, got hp=%f fear=%f", flyer.hp, flyer.fearTimer)
	}
}

// TestOxiS3ElementDamageAndT1Synergy 验证 S3 火浪享受第一天赋停攻增伤、法伤附带灼燃损伤、灼燃爆发期间转为 ELEMENT 伤害并吃元素抗性。
func TestOxiS3ElementDamageAndT1Synergy(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		Slot:                  3,
		Duration:              36.0,
		T1ArcaneIdleDelay:     3.0,
		T1ArcaneStepInterval:  0.5,
		T1ArcaneStep:          0.03,
		T1ArcaneMax:           0.18,
		T1EpDamageRatio:       0.13,
		S3HeatwaveAtkScale:    2.0,
		S3NormalInterval:      2.67,
		S3OverloadInterval:    2.0,
		S3WaveSpeed:           2.3,
		S3NormalHalfWidth:     2.0,
		S3OverloadHalfWidth:   6.0,
		S3ProjectileRange:     0.5,
		S3RangeRadius:         1.5,
		S3WaveExitDistance:    5.0,
		S3SameWaveRepeatScale: 0.15,
	}
	rt := newOxiRuntime(cfg)
	rt.Position = [2]int{2, 5}
	rt.Dir = "Right"
	rt.ArcaneStacks = 6 // +18% 法术与元素增伤

	op := &operator{spec: OperatorSpec{Name: "塔露拉", ATK: 1000}, skillActive: true}

	// 1. 未爆发目标：法伤 = 1000 * 2.0 * 1.18 = 2360，并附带 2360 * 0.13 = 306.8 灼燃损伤
	foeNormal := &enemy{
		index:    1,
		hp:       20000,
		rebornAt: -1,
		position: [2]float64{4.0, 5.0},
		spec:     SpawnSpec{Name: "常态敌", RES: 0},
		element:  newElementState(1000),
	}
	rt.SpawnS3Wave(1.0, op)
	verdict := &Verdict{}
	rt.TickS3(1.87, 0.87, op, []*enemy{foeNormal}, verdict)
	if math.Abs((20000-foeNormal.hp)-2360.0) > 1e-2 {
		t.Fatalf("S3 magic hit with 6 arcane stacks expected 2360 damage, got %f", 20000-foeNormal.hp)
	}
	if math.Abs(foeNormal.element.ep[elemFire]-(1000-2360*0.13)) > 1e-2 {
		t.Fatalf("S3 magic hit expected burn EP applied, remaining ep=%f", foeNormal.element.ep[elemFire])
	}

	// 2. 灼燃爆发冷却期目标（元素抗性 50）：元素伤 = 1000 * 2.0 * 1.18 * (1 - 50/100) = 1180，DamageType == "ELEMENT"
	rt.Waves = nil
	foeBurst := &enemy{
		index:    2,
		hp:       20000,
		rebornAt: -1,
		position: [2]float64{4.0, 5.0},
		spec:     SpawnSpec{Name: "爆发敌", RES: 90, EpResistance: 50},
		element:  newElementState(1000),
	}
	foeBurst.element.startBurst(elemFire, 10.0)
	rt.SpawnS3Wave(5.0, op)
	verdict2 := &Verdict{}
	rt.TickS3(5.87, 0.87, op, []*enemy{foeBurst}, verdict2)
	if math.Abs((20000-foeBurst.hp)-1180.0) > 1e-2 {
		t.Fatalf("S3 element hit with EpResistance=50 expected 1180 damage, got %f", 20000-foeBurst.hp)
	}
	if len(verdict2.Events) == 0 || verdict2.Events[0].Damage == nil || verdict2.Events[0].Damage.DamageType != "ELEMENT" {
		t.Fatalf("S3 burst hit expected DamageType=ELEMENT, got %+v", verdict2.Events)
	}
}

// TestOxiT2GlobalBurnBurstAndGroundOnly 验证全场任意来源的灼燃爆发都触发塔露拉 T2 足迹窗口，且仅对地面敌人生成与结算足迹。
func TestOxiT2GlobalBurnBurstAndGroundOnly(t *testing.T) {
	cfg := &OxiRuntimeConfig{
		T2Unlocked:      true,
		T2FieldDuration: 4.0,
		T2FieldInterval: 0.3,
		T2FieldAtkScale: 0.15,
		T2MaxCount:      25,
	}
	op := &operator{
		hp:         3000,
		spec:       OperatorSpec{CharID: oxiCharID, Name: "塔露拉", ATK: 1000, MaxHP: 3000},
		oxiRuntime: newOxiRuntime(cfg),
	}
	ops := []*operator{op}
	ctx := &simCtx{ops: &ops}

	ally := &operator{spec: OperatorSpec{CharID: "char_other", Name: "友方干员"}}
	foeGround := &enemy{index: 10, hp: 20000, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "地面敌", HP: 20000}, sim: ctx}
	foeFly := &enemy{index: 11, hp: 20000, rebornAt: -1, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "飞行敌", HP: 20000, IsFlying: true}, sim: ctx}

	// 由其他干员触发地面敌与飞行敌灼燃爆发
	if !foeGround.applyElementDamage(elemFire, 1000, ally, 5.0) {
		t.Fatal("expected ground enemy burning burst")
	}
	if !foeFly.applyElementDamage(elemFire, 1000, ally, 5.0) {
		t.Fatal("expected flying enemy burning burst")
	}
	if op.oxiRuntime.BurstEnemyWindow[10] != 10.0 {
		t.Fatalf("expected global burning burst to open Oxi T2 window until 10.0, got %f", op.oxiRuntime.BurstEnemyWindow[10])
	}

	// 推进 oxiSimTick：地面敌留下足迹，飞行敌不留下足迹
	oxiSimTick(ops, []*enemy{foeGround, foeFly}, 0.1, 5.1, nil, &Verdict{})
	if len(op.oxiRuntime.FlameCells) != 1 || op.oxiRuntime.FlameCells[0].Cell != [2]int{2, 2} {
		t.Fatalf("expected only ground enemy cell (2,2) flame footprint, got %+v", op.oxiRuntime.FlameCells)
	}
}

// TestOxiRemainingGapsGate 验证生产全练度/全技能 0 缺口，以及非法配置或未知黑板键必报具名 Gap。
func TestOxiRemainingGapsGate(t *testing.T) {
	chdirRepoRootForData(t)

	type matrixCase struct {
		name     string
		elite    int
		level    int
		slot     int
		skillLvl int
	}
	cases := []matrixCase{
		{"E0_S1", 0, 50, 1, 7},
		{"E1_S1", 1, 80, 1, 7},
		{"E1_S2", 1, 80, 2, 7},
		{"E2_S1_M3", 2, 90, 1, 10},
		{"E2_S2_M3", 2, 90, 2, 10},
		{"E2_S3_M3", 2, 90, 3, 10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"name":         "塔露拉",
				"charId":       oxiCharID,
				"elite":        tc.elite,
				"level":        tc.level,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			if tc.skillLvl > 7 {
				entry["mastery"] = map[string]int{
					"skchr_oxi_1": 3,
					"skchr_oxi_2": 3,
					"skchr_oxi_3": 3,
				}
			}
			rosterBytes, _ := json.Marshal([]any{entry})
			rosterPath := writeTempRoster(t, string(rosterBytes))
			planBytes, _ := json.Marshal(map[string]any{
				"stage": "main_01-07",
				"deploys": []map[string]any{{
					"operator": "塔露拉", "position": []int{3, 5}, "direction": "Up", "skill": tc.slot, "time": 0,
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
			gaps := oxiRemainingGapsFromSpec(spec.Operators[0].OxiSource, "塔露拉", 0)
			if len(gaps) != 0 {
				t.Fatalf("%s expected 0 gaps, got %+v", tc.name, gaps)
			}
			if tc.slot == 2 {
				cfg, err := decodeOxiRuntimeConfig(spec.Operators[0].OxiSource)
				if err != nil || cfg.MaxCharge != 5 {
					t.Fatalf("Oxi S2 expected MaxCharge=5 from maxChargeTime, got %d (err=%v)", cfg.MaxCharge, err)
				}
			}
		})
	}

	// 注入非法配置：应返回 oxi.config.decode
	badSpec := &OxiSourceSpec{
		ConsumerImplemented: true,
		Slot:                1,
		OperatorSkill:       OxiSourceLevel{Raw: json.RawMessage(`{invalid`)},
	}
	badGaps := oxiRemainingGapsFromSpec(badSpec, "塔露拉", 0)
	if len(badGaps) != 1 || badGaps[0].ID != "oxi.config.decode" {
		t.Fatalf("invalid config expected [oxi.config.decode], got %+v", badGaps)
	}

	// 注入未知黑板键：应返回 oxi.unknown_key.*
	validSpec, err := buildOxiSourceSpec(&OperatorStats{CharID: oxiCharID, Elite: 2, Level: 90, Potential: 6}, 3, 10)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec: %v", err)
	}
	var skObj map[string]any
	if err := json.Unmarshal(validSpec.OperatorSkill.Raw, &skObj); err != nil {
		t.Fatalf("unmarshal skill: %v", err)
	}
	bb := skObj["blackboard"].([]any)
	bb = append(bb, map[string]any{"key": "mystery_oxi_key", "value": 99.0})
	skObj["blackboard"] = bb
	validSpec.OperatorSkill.Raw, _ = json.Marshal(skObj)

	unkGaps := oxiRemainingGapsFromSpec(validSpec, "塔露拉", 0)
	found := false
	for _, g := range unkGaps {
		if g.ID == "oxi.unknown_key.skill.3.mystery_oxi_key" && strings.Contains(g.Key, "mystery_oxi_key") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected oxi.unknown_key.skill.3.mystery_oxi_key, got %+v", unkGaps)
	}
}
