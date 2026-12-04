package main

import (
	"encoding/json"
	"errors"
	"math"
	"rios-sim/mechanisms"
	"strings"
	"testing"
)

// TestMcnistSourceSpecCoverage 验证不同精英、潜能、技能等级下的数据驱动规格解析与黑板键消费
func TestMcnistSourceSpecCoverage(t *testing.T) {
	// 1. 精0 1级 潜能1 技1 1级
	stE0 := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     0,
		Level:     1,
		Potential: 1,
	}
	specE0, err := buildMcnistSourceSpec(stE0, 1, 1)
	if err != nil {
		t.Fatalf("buildMcnistSourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeMcnistRuntimeConfig(specE0)
	if err != nil {
		t.Fatalf("decodeMcnistRuntimeConfig E0 failed: %v", err)
	}
	if cfgE0.S1Times != 5 || math.Abs(cfgE0.S1AtkScale-0.8) > 1e-6 || cfgE0.S1TriggerTime != 3 {
		t.Errorf("E0 S1 config mismatch: %+v", cfgE0)
	}
	if cfgE0.TokenDuration != 0 {
		t.Errorf("E0 should have no token duration: got %f", cfgE0.TokenDuration)
	}

	// 2. 精1 80级 潜能1 技2 7级
	stE1 := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     1,
		Level:     80,
		Potential: 1,
	}
	specE1, err := buildMcnistSourceSpec(stE1, 2, 7)
	if err != nil {
		t.Fatalf("buildMcnistSourceSpec E1 failed: %v", err)
	}
	cfgE1, err := decodeMcnistRuntimeConfig(specE1)
	if err != nil {
		t.Fatalf("decodeMcnistRuntimeConfig E1 failed: %v", err)
	}
	if cfgE1.TokenDuration != 20.0 {
		t.Errorf("E1 TokenDuration expected 20.0, got %f", cfgE1.TokenDuration)
	}
	if math.Abs(cfgE1.S2Atk-1.2) > 1e-6 || cfgE1.S2TriggerTime != 7 || math.Abs(cfgE1.S2AtkScale-2.0) > 1e-6 {
		t.Errorf("E1 S2 L7 config mismatch: %+v", cfgE1)
	}

	// 3. 精2 90级 潜能5 技3 专三，带模组 SO-α 3级
	mod := mcnistModule2ID
	stE2Pot5 := &OperatorStats{
		CharID:      mcnistCharID,
		Elite:       2,
		Level:       90,
		Potential:   5,
		Module:      mod,
		ModuleLevel: 3,
	}
	specE2Pot5, err := buildMcnistSourceSpec(stE2Pot5, 3, 10)
	if err != nil {
		t.Fatalf("buildMcnistSourceSpec E2Pot5 failed: %v", err)
	}
	cfgE2Pot5, err := decodeMcnistRuntimeConfig(specE2Pot5)
	if err != nil {
		t.Fatalf("decodeMcnistRuntimeConfig E2Pot5 failed: %v", err)
	}
	if cfgE2Pot5.TokenDuration != 30.0 {
		t.Errorf("E2 TokenDuration expected 30.0, got %f", cfgE2Pot5.TokenDuration)
	}
	if math.Abs(cfgE2Pot5.LifeEquationHPRatio-0.4) > 1e-6 {
		t.Errorf("E2 Pot5 LifeEquationHPRatio expected 0.4, got %f", cfgE2Pot5.LifeEquationHPRatio)
	}
	if math.Abs(cfgE2Pot5.S3Atk-2.8) > 1e-6 || math.Abs(cfgE2Pot5.S3CrossAtkScale-2.6) > 1e-6 || math.Abs(cfgE2Pot5.S3DashAtkScale-3.0) > 1e-6 {
		t.Errorf("E2 S3 M3 config mismatch: %+v", cfgE2Pot5)
	}
	if math.Abs(cfgE2Pot5.ModuleAtk-100.0) > 1e-6 || math.Abs(cfgE2Pot5.ModuleDef-80.0) > 1e-6 {
		t.Errorf("Module Lv3 stats mismatch: Atk=%f, Def=%f", cfgE2Pot5.ModuleAtk, cfgE2Pot5.ModuleDef)
	}
}

// TestMcnistTalent1StructuralPrinciple 验证第一天赋【结构性原理】召唤物生命周期与独立属性
func TestMcnistTalent1StructuralPrinciple(t *testing.T) {
	st := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     2,
		Level:     90,
		Potential: 1,
	}
	spec, _ := buildMcnistSourceSpec(st, 1, 10)
	cfg, _ := decodeMcnistRuntimeConfig(spec)
	rt := newMcnistRuntime(cfg)

	owner := &operator{
		spec: OperatorSpec{
			CharID:   mcnistCharID,
			Name:     "机械师",
			MaxHP:    3631.0,
			ATK:      513.0,
			DEF:      705.0,
			BlockCnt: 3,
		},
		hp:   3631.0,
		cell: [2]float64{2, 2},
	}
	rt.InitOnDeploy(owner)

	// 部署召唤物结构性原理 (token_10069_mcnist_mcgraf)
	token := &operator{
		spec: OperatorSpec{
			CharID:   mcnistTokenID,
			Name:     "结构性原理",
			MaxHP:    3500.0,
			ATK:      600.0,
			DEF:      550.0,
			BlockCnt: 3,
			Range:    [][2]int{{0, 0}},
		},
		hp:   3500.0,
		cell: [2]float64{3, 2},
	}
	rt.DeployToken(token)

	if !rt.TokenDeployed || rt.TokenOp != token {
		t.Fatalf("Token failed to deploy")
	}
	if rt.TokenLifetime != 30.0 {
		t.Errorf("TokenLifetime expected 30.0s, got %f", rt.TokenLifetime)
	}

	// 模拟运行 10 秒
	owner.mcnistRuntime = rt
	ops := []*operator{owner, token}
	mcnistSimTick(ops, nil, 10.0, 10.0, nil, nil)

	if math.Abs(rt.TokenLifetime-20.0) > 1e-6 {
		t.Errorf("TokenLifetime after 10s expected 20.0, got %f", rt.TokenLifetime)
	}
	if !token.alive() {
		t.Errorf("Token should still be alive")
	}

	// 再次推进 21 秒，使生命周期耗尽
	mcnistSimTick(ops, nil, 21.0, 31.0, nil, nil)
	if token.alive() || rt.TokenDeployed {
		t.Errorf("Token should have expired and retreated")
	}
	if rt.TokenCooldown != 40.0 {
		t.Errorf("TokenCooldown expected 40.0, got %f", rt.TokenCooldown)
	}
}

// TestMcnistTalent2LifeEquationOverkillProtection 验证第二天赋【生命方程】屏障与超额防护机制
func TestMcnistTalent2LifeEquationOverkillProtection(t *testing.T) {
	st := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     2,
		Level:     90,
		Potential: 1, // 30% 屏障
	}
	spec, _ := buildMcnistSourceSpec(st, 1, 10)
	cfg, _ := decodeMcnistRuntimeConfig(spec)
	rt := newMcnistRuntime(cfg)

	owner := &operator{
		spec: OperatorSpec{
			CharID:   mcnistCharID,
			Name:     "机械师",
			MaxHP:    3000.0,
			ATK:      500.0,
			DEF:      600.0,
			BlockCnt: 3,
		},
		hp:   3000.0,
		cell: [2]float64{2, 2},
	}
	rt.InitOnDeploy(owner)

	// 部署时获得 30% 屏障 = 900.0
	expectedBarrier := 3000.0 * 0.3
	if math.Abs(rt.OwnerBarrier.Barrier-expectedBarrier) > 1e-6 {
		t.Fatalf("OwnerBarrier expected %f, got %f", expectedBarrier, rt.OwnerBarrier.Barrier)
	}
	if !rt.OwnerBarrier.OverkillProtect {
		t.Fatalf("OverkillProtect should be true")
	}

	// 1. 吸收一次小于屏障值的伤害：400 伤害
	rem1 := rt.AbsorbDamageWithBarrier(owner, 400.0)
	if rem1 != 0.0 {
		t.Errorf("Expected 0 remaining damage, got %f", rem1)
	}
	if math.Abs(rt.OwnerBarrier.Barrier-500.0) > 1e-6 {
		t.Errorf("Remaining barrier expected 500.0, got %f", rt.OwnerBarrier.Barrier)
	}

	// 2. 超额伤害：剩余屏障 500，受到 5000 致命攻击！
	// 超额防护机制：吸收 500 屏障，屏障归零，剩余 4500 超额伤害完全抵挡，返回 0 剩余伤害！
	rem2 := rt.AbsorbDamageWithBarrier(owner, 5000.0)
	if rem2 != 0.0 {
		t.Errorf("Overkill protection failed: expected 0 remaining damage, got %f", rem2)
	}
	if rt.OwnerBarrier.Barrier != 0.0 {
		t.Errorf("Barrier should be 0 after overkill hit, got %f", rt.OwnerBarrier.Barrier)
	}
	if rt.TotalOverkillBlocks != 1 {
		t.Errorf("TotalOverkillBlocks expected 1, got %d", rt.TotalOverkillBlocks)
	}

	// 3. 屏障已破裂，后续攻击正常造成全额伤害
	rem3 := rt.AbsorbDamageWithBarrier(owner, 200.0)
	if rem3 != 200.0 {
		t.Errorf("Without barrier damage should pass through, got %f", rem3)
	}
}

// TestMcnistSkill1ClusterAnalysis 验证技能一【聚类分析】五连击与弹药耗尽结束机制
func TestMcnistSkill1ClusterAnalysis(t *testing.T) {
	st := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     2,
		Level:     90,
		Potential: 1,
	}
	spec, _ := buildMcnistSourceSpec(st, 1, 10)
	cfg, _ := decodeMcnistRuntimeConfig(spec)
	rt := newMcnistRuntime(cfg)

	owner := &operator{
		spec: OperatorSpec{
			CharID:   mcnistCharID,
			Name:     "机械师",
			MaxHP:    3631.0,
			ATK:      513.0,
			BlockCnt: 3,
			Range:    [][2]int{{0, 0}, {1, 0}, {2, 0}},
		},
		hp:            3631.0,
		cell:          [2]float64{1, 1},
		mcnistRuntime: rt,
		skillActive:   true,
	}
	rt.InitOnDeploy(owner)

	// 激活 S1
	mcnistSimTick([]*operator{owner}, nil, 0.1, 0.1, nil, nil)
	if rt.AmmoRemaining != 3 {
		t.Fatalf("AmmoRemaining expected 3, got %d", rt.AmmoRemaining)
	}

	// hitCount 应为 5
	if owner.hitCount() != 5 {
		t.Errorf("S1 hitCount expected 5, got %d", owner.hitCount())
	}
	// atkScale 应为 1.55
	if math.Abs(owner.atkScale()-1.55) > 1e-6 {
		t.Errorf("S1 atkScale expected 1.55, got %f", owner.atkScale())
	}
	// 目标数应为 99（群体攻击）
	if owner.maxTarget() != 99 {
		t.Errorf("S1 maxTarget expected 99, got %d", owner.maxTarget())
	}
}

// TestMcnistSkill2CoordinatedDefense 验证技能二【协防术式】获得屏障、爆破反击法伤、战栗与重装填
func TestMcnistSkill2CoordinatedDefense(t *testing.T) {
	st := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     2,
		Level:     90,
		Potential: 1,
	}
	spec, _ := buildMcnistSourceSpec(st, 2, 10)
	cfg, _ := decodeMcnistRuntimeConfig(spec)
	rt := newMcnistRuntime(cfg)

	owner := &operator{
		spec: OperatorSpec{
			CharID:   mcnistCharID,
			Name:     "机械师",
			MaxHP:    3000.0,
			ATK:      1000.0,
			BlockCnt: 3,
		},
		hp:            3000.0,
		cell:          [2]float64{2, 2},
		mcnistRuntime: rt,
		skillActive:   true,
	}
	rt.InitOnDeploy(owner)

	// 敌方单位在周围 1 格处
	foe := &enemy{
		index:    1,
		hp:       5000.0,
		position: [2]float64{2.5, 2.0},
		spec: SpawnSpec{
			Name: "测试敌兵",
			HP:   5000.0,
			ATK:  500.0,
			DEF:  0.0,
		},
	}
	enemies := []*enemy{foe}

	curTime := 0.1
	simCtx := &simCtx{
		objs:    &[]*operator{owner},
		enemies: &enemies,
		time:    &curTime,
	}
	owner.sim = simCtx
	foe.sim = simCtx

	// 开启技能
	mcnistSimTick([]*operator{owner}, enemies, 0.1, 0.1, nil, nil)

	if rt.AmmoRemaining != 8 {
		t.Fatalf("S2 AmmoRemaining expected 8, got %d", rt.AmmoRemaining)
	}
	// 攻击力 +150% = 2500
	if math.Abs(owner.atk()-2500.0) > 1e-6 {
		t.Errorf("S2 ATK expected 2500, got %f", owner.atk())
	}

	// 击碎屏障
	owner.take(5000.0)
	// 触发爆破
	rt.CheckAndHandleS2BarrierBurst(true, owner, enemies)

	// 敌方应受到 200% 法术反击伤害 = 2500 * 2.0 = 5000
	if foe.hp > 0 {
		t.Errorf("Enemy should have taken 5000 damage and died, remaining: %f", foe.hp)
	}
	// 检查战栗状态施加
	if !rt.EnemyIsTrembling(foe.index) {
		t.Errorf("Enemy should have tremble debuff applied")
	}
	// 检查消耗 1 发弹药重新获得屏障
	if rt.AmmoRemaining != 7 {
		t.Errorf("AmmoRemaining expected 7 after burst, got %d", rt.AmmoRemaining)
	}
	expectedReloadBarrier := 3000.0 * 0.1
	if math.Abs(rt.OwnerBarrier.Barrier-expectedReloadBarrier) > 1e-6 {
		t.Errorf("Reloaded barrier expected %f, got %f", expectedReloadBarrier, rt.OwnerBarrier.Barrier)
	}
}

// TestMcnistSkill3EngineeringCross 验证技能三【工程学十字星】攻击范围、结构性原理冲锋与虚弱光环
func TestMcnistSkill3EngineeringCross(t *testing.T) {
	st := &OperatorStats{
		CharID:    mcnistCharID,
		Elite:     2,
		Level:     90,
		Potential: 1,
	}
	spec, _ := buildMcnistSourceSpec(st, 3, 10)
	cfg, _ := decodeMcnistRuntimeConfig(spec)
	rt := newMcnistRuntime(cfg)

	owner := &operator{
		spec: OperatorSpec{
			CharID:   mcnistCharID,
			Name:     "机械师",
			MaxHP:    3631.0,
			ATK:      1000.0,
			BlockCnt: 3,
			Range:    [][2]int{{0, 0}, {1, 0}, {2, 0}},
		},
		hp:            3631.0,
		cell:          [2]float64{2, 2},
		mcnistRuntime: rt,
		skillActive:   true,
	}
	rt.InitOnDeploy(owner)

	token := &operator{
		spec: OperatorSpec{
			CharID:   mcnistTokenID,
			Name:     "结构性原理",
			MaxHP:    3500.0,
			ATK:      600.0,
			BlockCnt: 3,
			Range:    [][2]int{{0, 0}, {1, 0}}, // 朝右
		},
		hp:   3500.0,
		cell: [2]float64{3, 2},
	}
	rt.DeployToken(token)

	foe := &enemy{
		index:    1,
		hp:       5000.0,
		position: [2]float64{6.0, 2.0},
		spec: SpawnSpec{
			Name: "前方敌兵",
			HP:   5000.0,
			ATK:  1000.0,
			DEF:  0.0,
		},
	}

	enemies := []*enemy{foe}

	// 触发 S3 冲锋
	mcnistSimTick([]*operator{owner, token}, enemies, 0.1, 0.1, nil, nil)

	// 冲锋停在 (6, 2)
	if token.cell[0] != 6.0 || token.cell[1] != 2.0 {
		t.Errorf("Token dash target expected (6, 2), got (%f, %f)", token.cell[0], token.cell[1])
	}
	// 造成 300% 物理伤害 = 3800 * 3.0 = 11400 (owner.atk() = 1000 * (1 + 2.8) = 3800)
	if foe.hp > 0 {
		t.Errorf("Enemy should have been crushed by dash, hp: %f", foe.hp)
	}

	// 虚弱光环激活，初始 50%
	if !rt.WeakenAuraActive || math.Abs(rt.WeakenAuraRatio-0.50) > 1e-4 {
		t.Errorf("WeakenAura expected active at 0.50, got active=%v ratio=%f", rt.WeakenAuraActive, rt.WeakenAuraRatio)
	}

	// 验证 S3 攻击范围改写为十字 9 格
	rng := owner.targetRange()
	if len(rng) != 9 {
		t.Errorf("S3 cross range cells count expected 9, got %d", len(rng))
	}
}

// TestMcnistDamageResistanceAndVerdictAccounting 验证 S2 破盾法伤走法抗结算、S3 冲锋物伤走防御结算，并准确计入 Verdict.DamageDealt
func TestMcnistDamageResistanceAndVerdictAccounting(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. S2 破盾爆破法术伤害走法抗 (RES=50 -> 减半) 与免疫 (RES=100 -> 0)，计入 Verdict.DamageDealt
	spec2, err := buildMcnistSourceSpec(&OperatorStats{CharID: mcnistCharID, Elite: 2, Level: 90, Potential: 1}, 2, 10)
	if err != nil {
		t.Fatalf("buildMcnistSourceSpec S2: %v", err)
	}
	cfg2, err := decodeMcnistRuntimeConfig(spec2)
	if err != nil {
		t.Fatalf("decodeMcnistRuntimeConfig S2: %v", err)
	}
	rt2 := newMcnistRuntime(cfg2)
	op2 := &operator{
		spec:          OperatorSpec{CharID: mcnistCharID, Name: "机械师", MaxHP: 3000, ATK: 1000, BlockCnt: 3},
		hp:            3000,
		cell:          [2]float64{2, 2},
		mcnistRuntime: rt2,
		skillActive:   true,
	}
	rt2.InitOnDeploy(op2)
	foeRes50 := &enemy{index: 1, hp: 10000, position: [2]float64{2.5, 2.0}, spec: SpawnSpec{Name: "高法抗", HP: 10000, RES: 50}}
	foeRes100 := &enemy{index: 2, hp: 10000, position: [2]float64{2.5, 2.0}, spec: SpawnSpec{Name: "法术免疫", HP: 10000, RES: 100}}
	enemies2 := []*enemy{foeRes50, foeRes100}
	v2 := &Verdict{}
	tNow := 0.1
	sc2 := &simCtx{objs: &[]*operator{op2}, enemies: &enemies2, time: &tNow, verdict: v2}
	op2.sim = sc2
	foeRes50.sim = sc2
	foeRes100.sim = sc2

	mcnistSimTick([]*operator{op2}, enemies2, 0.1, 0.1, nil, v2)
	op2.take(5000)
	rt2.CheckAndHandleS2BarrierBurst(true, op2, enemies2)

	// owner.atk() = 1000 * (1 + 1.5) = 2500; 200% = 5000; RES 50 -> 2500
	wantBurst := 2500.0
	if math.Abs((10000-foeRes50.hp)-wantBurst) > 1e-6 {
		t.Fatalf("S2 burst vs RES=50 dealt %.2f, expected %.2f", 10000-foeRes50.hp, wantBurst)
	}
	if foeRes100.hp != 10000 {
		t.Fatalf("S2 burst vs RES=100 expected 0 dealt, got %.2f", 10000-foeRes100.hp)
	}
	if math.Abs(v2.DamageDealt-wantBurst) > 1e-6 {
		t.Fatalf("S2 Verdict.DamageDealt expected %.2f, got %.2f", wantBurst, v2.DamageDealt)
	}

	// 2. S3 冲锋物理伤害走防御 (DEF=1000)，计入 Verdict.DamageDealt
	spec3, err := buildMcnistSourceSpec(&OperatorStats{CharID: mcnistCharID, Elite: 2, Level: 90, Potential: 1}, 3, 10)
	if err != nil {
		t.Fatalf("buildMcnistSourceSpec S3: %v", err)
	}
	cfg3, err := decodeMcnistRuntimeConfig(spec3)
	if err != nil {
		t.Fatalf("decodeMcnistRuntimeConfig S3: %v", err)
	}
	rt3 := newMcnistRuntime(cfg3)
	op3 := &operator{
		spec:          OperatorSpec{CharID: mcnistCharID, Name: "机械师", MaxHP: 3000, ATK: 1000, BlockCnt: 3},
		hp:            3000,
		cell:          [2]float64{2, 2},
		mcnistRuntime: rt3,
		skillActive:   true,
	}
	rt3.InitOnDeploy(op3)
	tok := &operator{
		spec: OperatorSpec{CharID: mcnistTokenID, Name: "结构性原理", MaxHP: 3500, BlockCnt: 3, Range: [][2]int{{0, 0}, {1, 0}}},
		hp:   3500,
		cell: [2]float64{3, 2},
	}
	rt3.DeployToken(tok)
	foeDef1000 := &enemy{index: 3, hp: 20000, position: [2]float64{6.0, 2.0}, spec: SpawnSpec{Name: "重甲", HP: 20000, DEF: 1000}}
	enemies3 := []*enemy{foeDef1000}
	v3 := &Verdict{}
	sc3 := &simCtx{objs: &[]*operator{op3, tok}, enemies: &enemies3, time: &tNow, verdict: v3}
	op3.sim = sc3
	tok.sim = sc3
	foeDef1000.sim = sc3

	mcnistSimTick([]*operator{op3, tok}, enemies3, 0.1, 0.1, nil, v3)
	// owner.atk() = 1000 * (1 + 2.8) = 3800; 300% = 11400; DEF 1000 -> 10400
	wantDash := 10400.0
	if math.Abs((20000-foeDef1000.hp)-wantDash) > 1e-6 {
		t.Fatalf("S3 dash vs DEF=1000 dealt %.2f, expected %.2f", 20000-foeDef1000.hp, wantDash)
	}
	if math.Abs(v3.DamageDealt-wantDash) > 1e-6 {
		t.Fatalf("S3 Verdict.DamageDealt expected %.2f, got %.2f", wantDash, v3.DamageDealt)
	}
}

// TestMcnistProductionSpecsAndS1AmmoPerRound 验证生产 BuildSpecFull 路径下：
// 1) S1 装弹=3、五连射多目标按轮次扣弹（每轮5连击打全部目标只扣1发）；
// 2) S2/S3 不重复叠加 atk、S2 普攻倍率=1.0、S3 法术伤害类型；
// 3) S3 因缺少生产召唤物部署入口在 specMechanismGaps 具名上报 Gap。
func TestMcnistProductionSpecsAndS1AmmoPerRound(t *testing.T) {
	chdirRepoRootForData(t)

	buildMcnistProd := func(slot int) Spec {
		roster := writeTempRoster(t, `[{"name":"机械师","charId":"char_4230_mcnist","elite":2,"level":90,"potential":1,"mainSkillLvl":7,"mastery":{"skchr_mcnist_1":3,"skchr_mcnist_2":3,"skchr_mcnist_3":3}}]`)
		plan := json.RawMessage(`{"stage":"main_01-07","deploys":[{"operator":"机械师","position":[3,5],"direction":"Right","skill":` + string(rune('0'+slot)) + `}]}`)
		built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
			Plan:        plan,
			Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
			AllowSkills: true,
		})
		if err != nil {
			t.Fatalf("BuildSpecFull slot %d failed: %v", slot, err)
		}
		blob, err := json.Marshal(built.Spec)
		if err != nil {
			t.Fatalf("marshal Spec: %v", err)
		}
		var spec Spec
		if err := json.Unmarshal(blob, &spec); err != nil {
			t.Fatalf("unmarshal Spec: %v", err)
		}
		return spec
	}

	// 1. S1: 3 发弹药，每轮 5 连击打 2 个敌人，第 1 轮后剩 2 发、第 2 轮后剩 1 发、第 3 轮后归 0 收技
	spec1 := buildMcnistProd(1)
	opSpec1 := spec1.Operators[0]
	if opSpec1.Skill == nil || opSpec1.Skill.Ammo != 3 {
		t.Fatalf("production Mcnist S1 Skill.Ammo expected 3, got %+v", opSpec1.Skill)
	}
	cfg1, err := decodeMcnistRuntimeConfig(opSpec1.McnistSource)
	if err != nil {
		t.Fatalf("decode S1 config: %v", err)
	}
	op1 := &operator{
		spec:          opSpec1,
		hp:            opSpec1.MaxHP,
		cell:          [2]float64{float64(opSpec1.Cell[0]), float64(opSpec1.Cell[1])},
		sp:            opSpec1.Skill.SPCost,
		mcnistRuntime: newMcnistRuntime(cfg1),
	}
	enemies := []*enemy{
		{index: 1, hp: 50000, position: [2]float64{float64(opSpec1.Cell[0] + 1), float64(opSpec1.Cell[1])}, spec: SpawnSpec{Name: "靶1", HP: 50000}},
		{index: 2, hp: 50000, position: [2]float64{float64(opSpec1.Cell[0] + 1), float64(opSpec1.Cell[1])}, spec: SpawnSpec{Name: "靶2", HP: 50000}},
	}
	v1 := &Verdict{}
	tNow := 0.0
	ops1 := []*operator{op1}
	sc1 := &simCtx{objs: &ops1, enemies: &enemies, time: &tNow, verdict: v1}
	op1.sim = sc1
	for _, e := range enemies {
		e.sim = sc1
	}

	activate(op1, 0.0, &spec1, nil, v1, false)
	if !op1.skillActive || op1.ammoLeft != 3 || op1.mcnistRuntime.AmmoRemaining != 3 {
		t.Fatalf("S1 activate expected active with 3 ammo, got active=%v ammoLeft=%d rtAmmo=%d",
			op1.skillActive, op1.ammoLeft, op1.mcnistRuntime.AmmoRemaining)
	}

	interval := op1.interval()
	for round := 1; round <= 3; round++ {
		op1.attackTimer = interval
		if err := operatorsAttackFrame(ops1, enemies, float64(round)*interval, &spec1, v1); err != nil {
			t.Fatalf("round %d operatorsAttackFrame: %v", round, err)
		}
		wantAmmo := 3 - round
		if op1.mcnistRuntime.TotalClusterAttacks != round {
			t.Fatalf("round %d TotalClusterAttacks expected %d, got %d", round, round, op1.mcnistRuntime.TotalClusterAttacks)
		}
		if op1.mcnistRuntime.AmmoRemaining != wantAmmo || op1.ammoLeft != wantAmmo {
			t.Fatalf("round %d expected ammo %d, got rtAmmo=%d ammoLeft=%d",
				round, wantAmmo, op1.mcnistRuntime.AmmoRemaining, op1.ammoLeft)
		}
		if round < 3 && !op1.skillActive {
			t.Fatalf("round %d skill should stay active", round)
		}
		if round == 3 && op1.skillActive {
			t.Fatalf("round 3 skill should deactivate after last ammo")
		}
	}

	// 2. S2: 生产规格不重复加攻、普攻倍率保持 1.0
	spec2 := buildMcnistProd(2)
	opSpec2 := spec2.Operators[0]
	cfg2, _ := decodeMcnistRuntimeConfig(opSpec2.McnistSource)
	op2 := &operator{
		spec:          opSpec2,
		hp:            opSpec2.MaxHP,
		cell:          [2]float64{float64(opSpec2.Cell[0]), float64(opSpec2.Cell[1])},
		skillActive:   true,
		mcnistRuntime: newMcnistRuntime(cfg2),
	}
	wantS2ATK := opSpec2.ATK * 2.5
	if math.Abs(op2.atk()-wantS2ATK) > 1e-6 {
		t.Fatalf("production Mcnist S2 op.atk() expected %.2f, got %.2f", wantS2ATK, op2.atk())
	}
	if math.Abs(op2.atkScale()-1.0) > 1e-6 {
		t.Fatalf("production Mcnist S2 normal atkScale expected 1.0, got %.2f", op2.atkScale())
	}

	// 3. S3: 生产规格不重复加攻、普攻伤害类型为 MAGIC，且因缺失召唤物部署入口具名上报 Gap
	spec3 := buildMcnistProd(3)
	opSpec3 := spec3.Operators[0]
	cfg3, _ := decodeMcnistRuntimeConfig(opSpec3.McnistSource)
	op3 := &operator{
		spec:          opSpec3,
		hp:            opSpec3.MaxHP,
		cell:          [2]float64{float64(opSpec3.Cell[0]), float64(opSpec3.Cell[1])},
		skillActive:   true,
		mcnistRuntime: newMcnistRuntime(cfg3),
	}
	wantS3ATK := opSpec3.ATK * 3.8
	if math.Abs(op3.atk()-wantS3ATK) > 1e-6 {
		t.Fatalf("production Mcnist S3 op.atk() expected %.2f, got %.2f", wantS3ATK, op3.atk())
	}
	if gotType := op3.damageType(); gotType != "MAGIC" {
		t.Fatalf("production Mcnist S3 damageType expected MAGIC, got %s", gotType)
	}

	spec3.Operators[0].Placeholders = nil
	spec3.Placeholders = nil
	_, runErr := runSim(&spec3)
	var inc *mechanisms.IncompleteError
	if !errors.As(runErr, &inc) {
		t.Fatalf("Mcnist S3 without token deployment must fail with IncompleteError, got %v", runErr)
	}
	foundTokenGap := false
	for _, g := range inc.Placeholders {
		if g.ID == "mcnist.skill3.token_deploy" && g.CharID == mcnistCharID {
			foundTokenGap = true
			break
		}
	}
	if !foundTokenGap {
		t.Fatalf("expected mcnist.skill3.token_deploy gap, got %+v", inc.Placeholders)
	}
}
