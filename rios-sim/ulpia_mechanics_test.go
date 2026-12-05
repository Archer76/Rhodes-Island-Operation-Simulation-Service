package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func ulpiaUnit(name string, cell [2]float64, maxHP, atk float64, blockCnt int) *operator {
	return &operator{
		cell: cell,
		hp:   maxHP,
		spec: OperatorSpec{
			Name:       name,
			CharID:     ulpiaCharID,
			MaxHP:      maxHP,
			ATK:        atk,
			BlockCnt:   blockCnt,
			DamageType: "PHYSICAL",
			Range:      [][2]int{{0, 0}, {1, 0}},
		},
	}
}

func ulpiaEnemy(name string, cell [2]float64, hp float64) *enemy {
	return &enemy{
		position: cell,
		hp:       hp,
		spec: SpawnSpec{
			Name:        name,
			HP:          hp,
			AttackRange: 1.0,
		},
	}
}

// 1. 验证天赋一在常规血量与低于阈值（50% / 模组 60%）时的自愈数值
func TestUlpiaTalent1SelfHealThresholds(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	cfg := ulpiaCfgForTest(t, st, 1, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)

	// 高于 50%：受到 100 伤害（剩 5900），自愈 100 点
	op.hp = 6000
	op.hurt(100)
	if op.hp != 6000 {
		t.Fatalf("expected hp healed back to 6000, got %.1f", op.hp)
	}
	if op.ulpiaState.T1HealTriggers != 1 || op.ulpiaState.T1HealAmount != 100 {
		t.Fatalf("expected 1 trigger and 100 healed, got %d / %.1f", op.ulpiaState.T1HealTriggers, op.ulpiaState.T1HealAmount)
	}

	// 低于 50%：受大伤降到 2000（2000/6000 = 33.3% < 50%），受击自愈应为 160 点
	op.hp = 2000
	op.hurt(10) // 受到 10 点伤害降到 1990，低于 50% 触发自愈 160 -> 2150
	if op.hp != 2150 {
		t.Fatalf("expected hp healed to 2150, got %.1f", op.hp)
	}
	if op.ulpiaState.T1HealTriggers != 2 || op.ulpiaState.T1HealAmount != 260 {
		t.Fatalf("expected 2 triggers and 260 healed, got %d / %.1f", op.ulpiaState.T1HealTriggers, op.ulpiaState.T1HealAmount)
	}
}

// 2. 验证技能二开启时天赋一自愈翻倍（2.0倍）
func TestUlpiaTalent1Skill2Scale(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	cfg := ulpiaCfgForTest(t, st, 2, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)
	op.skillActive = true

	// 技能二开启时，低于 50% 自愈点数应为 160 * 2.0 = 320
	op.hp = 2000
	op.hurt(10) // 1990 + 320 = 2310
	if op.hp != 2310 {
		t.Fatalf("expected hp healed to 2310 under skill 2, got %.1f", op.hp)
	}
}

// 3. 验证模组X特性（受治疗效果提升 1.2倍）与天赋一数值强化（130/175/60%）
func TestUlpiaModuleXHealEnhance(t *testing.T) {
	st := &OperatorStats{
		CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1,
		Module: ulpiaModule1ID, ModuleLevel: 3,
	}
	cfg := ulpiaCfgForTest(t, st, 1, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)

	// 高于 60%：常态 130 * 1.2 = 156
	op.hp = 5000 // 5000/6000 = 83.3% > 60%
	op.hurt(10)  // 4990 + 156 = 5146
	if math.Abs(op.hp-5146) > 1e-6 {
		t.Fatalf("expected hp 5146, got %.1f", op.hp)
	}

	// 低于 60%：常态 175 * 1.2 = 210
	op.hp = 3000 // 3000/6000 = 50% < 60%
	op.hurt(10)  // 2990 + 210 = 3200
	if math.Abs(op.hp-3200) > 1e-6 {
		t.Fatalf("expected hp 3200, got %.1f", op.hp)
	}
}

// 4. 验证天赋二击倒敌人叠加层数、生命上限与攻击力提升、以及上限封顶
func TestUlpiaTalent2KillStackRamp(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	cfg := ulpiaCfgForTest(t, st, 1, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)

	// 初始状态
	if op.maxHP() != 6000 || op.atk() != 1500 {
		t.Fatalf("initial stats mismatch: hp=%.1f, atk=%.1f", op.maxHP(), op.atk())
	}

	// 击杀敌人叠加
	e := ulpiaEnemy("小怪", [2]float64{0, 0}, 100)
	for i := 1; i <= 15; i++ {
		ulpiaTalent2OnKill(op, e, float64(i), nil)
	}

	// 潜能 1 上限应为 9 层：每层 +120 HP, +30 ATK
	// 9层: +1080 HP, +270 ATK => maxHP=7080, atk=1770
	if op.ulpiaState.KillStack != 9 {
		t.Fatalf("expected stack capped at 9, got %d", op.ulpiaState.KillStack)
	}
	if op.maxHP() != 7080 {
		t.Fatalf("expected maxHP 7080, got %.1f", op.maxHP())
	}
	if op.atk() != 1770 {
		t.Fatalf("expected atk 1770, got %.1f", op.atk())
	}
}

// 5. 验证模组Y 达到 9 层击杀后阻挡数 +1，以及对被自身阻挡敌人的 1.1倍伤害
func TestUlpiaModuleYBlockAndDamageScale(t *testing.T) {
	st := &OperatorStats{
		CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1,
		Module: ulpiaModule2ID, ModuleLevel: 3,
	}
	cfg := ulpiaCfgForTest(t, st, 1, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)

	// 8 层时无阻挡加成
	op.ulpiaState.KillStack = 8
	if op.ulpiaBlockCntBonus() != 0 {
		t.Fatalf("expected 0 block bonus at 8 stacks, got %d", op.ulpiaBlockCntBonus())
	}

	// 9 层时阻挡数 +1
	op.ulpiaState.KillStack = 9
	if op.ulpiaBlockCntBonus() != 1 {
		t.Fatalf("expected 1 block bonus at 9 stacks, got %d", op.ulpiaBlockCntBonus())
	}

	// 模组特性对阻挡目标伤害提升
	targetA := ulpiaEnemy("被阻挡者", [2]float64{0, 0}, 1000)
	targetB := ulpiaEnemy("未被阻挡者", [2]float64{1, 0}, 1000)
	op.blocking = []*enemy{targetA}

	if scale := op.ulpiaDamageScale(targetA); scale != 1.1 {
		t.Fatalf("expected 1.1 damage scale for blocked target, got %v", scale)
	}
	if scale := op.ulpiaDamageScale(targetB); scale != 1.0 {
		t.Fatalf("expected 1.0 damage scale for unblocked target, got %v", scale)
	}
}

// 6. 验证技能二开启时阻挡数 +1
func TestUlpiaSkill2BlockBonus(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	cfg := ulpiaCfgForTest(t, st, 2, 10)
	op := ulpiaUnit("乌尔比安", [2]float64{0, 0}, 6000, 1500, 2)
	op.ulpiaState = newUlpiaBattleState(cfg)

	if op.ulpiaBlockCntBonus() != 0 {
		t.Fatalf("expected 0 bonus before active")
	}
	op.skillActive = true
	if op.ulpiaBlockCntBonus() != 1 {
		t.Fatalf("expected 1 bonus after skill 2 active, got %d", op.ulpiaBlockCntBonus())
	}
}

// 7. 验证机制缺口具名上报（S1/S3 位移已由 M-X2 闭环释放，仅精准保留第二天赋深海猎人跨干员光环）
func TestUlpiaGapsReported(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}

	// 技能一应不再上报 displacement_force，仍保留深海猎人光环
	specS1, err := buildUlpiaSourceSpec(st, 1, 10)
	if err != nil {
		t.Fatalf("build S1 spec: %v", err)
	}
	gapsS1 := ulpiaRemainingGapsFromSpec(specS1, "乌尔比安", 0)
	hasForce := false
	hasAura := false
	for _, g := range gapsS1 {
		if g.ID == "ulpia.skill1.displacement_force" {
			hasForce = true
		}
		if g.ID == "ulpia.talent2.abyssal_aura" {
			hasAura = true
		}
	}
	if hasForce {
		t.Fatalf("S1 displacement_force gap should be closed by M-X2, got %v", gapsS1)
	}
	if !hasAura {
		t.Fatalf("expected abyssal_aura gap, got %v", gapsS1)
	}

	// 技能三应不再上报 projectile_displacement，仍保留深海猎人光环
	specS3, err := buildUlpiaSourceSpec(st, 3, 10)
	if err != nil {
		t.Fatalf("build S3 spec: %v", err)
	}
	gapsS3 := ulpiaRemainingGapsFromSpec(specS3, "乌尔比安", 0)
	hasS3Disp := false
	hasS3Aura := false
	for _, g := range gapsS3 {
		if g.ID == "ulpia.skill3.projectile_displacement" {
			hasS3Disp = true
		}
		if g.ID == "ulpia.talent2.abyssal_aura" {
			hasS3Aura = true
		}
	}
	if hasS3Disp {
		t.Fatalf("S3 projectile_displacement gap should be closed by M-X2, got %v", gapsS3)
	}
	if !hasS3Aura {
		t.Fatalf("expected abyssal_aura gap in S3, got %v", gapsS3)
	}

	// 通用门禁 mechanism_gaps.go 同步验证：E1 + S1（未解锁天赋二）应实现零缺口放行
	stE1 := &OperatorStats{CharID: ulpiaCharID, Elite: 1, Level: 60, Potential: 1}
	srcE1, err := buildUlpiaSourceSpec(stE1, 1, 7)
	if err != nil {
		t.Fatalf("build E1 S1 spec: %v", err)
	}
	if err := attachUlpiaSkillRange(srcE1, "Right", [2]int{2, 2}); err != nil {
		t.Fatalf("attachUlpiaSkillRange E1 S1: %v", err)
	}
	if gaps := ulpiaRemainingGapsFromSpec(srcE1, "乌尔比安", 0); len(gaps) != 0 {
		t.Fatalf("E1+S1 expected 0 ulpiaRemainingGaps, got %+v", gaps)
	}
}

func ulpiaStripAbyssalAuraForTest(t *testing.T, opSpec *OperatorSpec) {
	t.Helper()
	if opSpec == nil || opSpec.UlpiaSource == nil {
		t.Fatal("invalid ulpia spec")
	}
	for i := range opSpec.UlpiaSource.Talents {
		var obj map[string]any
		if err := json.Unmarshal(opSpec.UlpiaSource.Talents[i].Raw, &obj); err != nil {
			continue
		}
		bb, ok := obj["blackboard"].([]any)
		if !ok {
			continue
		}
		changed := false
		for _, item := range bb {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if m["key"] == "ulpia_t_1[abyssal].max_hp" {
				m["value"] = 0.0
				changed = true
			}
		}
		if changed {
			raw, err := json.Marshal(obj)
			if err != nil {
				t.Fatalf("re-marshal talent: %v", err)
			}
			opSpec.UlpiaSource.Talents[i].Raw = raw
		}
	}
	opSpec.Placeholders = nil
}

// 8. 验证乌尔比安 S1 拖拽（max_target=2、防过冲至乌尔比安身前且附带 S1 物理伤害）
func TestUlpiaSkill1PullEndToEnd(t *testing.T) {
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	src, err := buildUlpiaSourceSpec(st, 1, 10)
	if err != nil {
		t.Fatalf("build S1 spec: %v", err)
	}
	if err := attachUlpiaSkillRange(src, "Right", [2]int{2, 2}); err != nil {
		t.Fatalf("attachUlpiaSkillRange: %v", err)
	}
	cfg, err := decodeUlpiaRuntimeConfig(src)
	if err != nil {
		t.Fatalf("decode cfg: %v", err)
	}

	walkable := [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}}
	attachUlpiaStageCells(src, walkable, walkable)

	op := &operator{
		hp:   6000,
		cell: [2]float64{2, 2},
		pos:  [2]float64{2, 2},
		spec: OperatorSpec{
			Name: "乌尔比安", CharID: ulpiaCharID, Cell: [2]int{2, 2},
			MaxHP: 6000, ATK: 1500, BlockCnt: 2, DamageType: "PHYSICAL",
			Range:       [][2]int{{2, 2}, {3, 2}},
			UlpiaSource: src,
		},
		ulpiaState: newUlpiaBattleState(cfg),
	}

	// 3 名敌人：progress 最高的两名 (5,2) 与 (4,2) 应被拉近，第 3 名 (3,2) 超出 max_target=2 不受牵引
	eFront := &enemy{
		index: 1, hp: 50000, progress: 3.0, position: [2]float64{5, 2},
		spec: SpawnSpec{Name: "前敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}}},
	}
	eMid := &enemy{
		index: 2, hp: 50000, progress: 2.0, position: [2]float64{4, 2},
		spec: SpawnSpec{Name: "中敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}}},
	}
	eBack := &enemy{
		index: 3, hp: 50000, progress: 1.0, position: [2]float64{3, 2},
		spec: SpawnSpec{Name: "后敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}}},
	}
	ctx, verdict := makeDispTestCtx(&Spec{WalkableCells: walkable, SpeedScale: 1.0}, []*operator{op}, []*enemy{eFront, eMid, eBack})

	op.skillActive = true
	(ulpiaHandler{}).OnSkillActivate(op, 0.1, false, verdict)
	runFramesForDispTest(t, ctx, 0.8)

	// 前敌、中敌应受到 S1 伤害并向左拉近至 >= 2.0（不过冲）
	if eFront.hp >= 50000 || eMid.hp >= 50000 {
		t.Fatalf("expected S1 physical damage on top-2 targets, got hp=%v/%v", eFront.hp, eMid.hp)
	}
	if eFront.position[0] >= 4.5 || eFront.position[0] < 2.0-1e-6 {
		t.Fatalf("expected eFront pulled left toward 2.0 without overshoot, got x=%.4f", eFront.position[0])
	}
	if eMid.position[0] >= 3.5 || eMid.position[0] < 2.0-1e-6 {
		t.Fatalf("expected eMid pulled left toward 2.0 without overshoot, got x=%.4f", eMid.position[0])
	}
	// 第 3 名未命中，既不受伤也不被拉动
	if eBack.hp != 50000 || eBack.position[0] != 3.0 {
		t.Fatalf("expected 3rd target unaffected due to max_target=2, hp=%v pos=%v", eBack.hp, eBack.position)
	}
}

// 9. 验证乌尔比安 S3 抛锚自身位移、范围内物理 AoE+晕眩、关技返航与不可部署负对照
func TestUlpiaSkill3AnchorRelocateAndReturn(t *testing.T) {
	walkable := [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}, {5, 3}}
	st := &OperatorStats{CharID: ulpiaCharID, Elite: 2, Level: 60, Potential: 1}
	src, err := buildUlpiaSourceSpec(st, 3, 10)
	if err != nil {
		t.Fatalf("build S3 spec: %v", err)
	}
	if err := attachUlpiaSkillRange(src, "Right", [2]int{2, 2}); err != nil {
		t.Fatalf("attachUlpiaSkillRange: %v", err)
	}
	attachUlpiaStageCells(src, walkable, walkable)

	// 1. 隔离去掉深海猎人跨干员光环后，S3 通过 runSimContext 主循环完整闭环：
	//    部署于 (2,2) -> t=0.2 开 S3 抛锚命中 (5,2) 敌人并自身移动至 (5,2) -> 技能结束自动返航 (2,2)
	opSpec := OperatorSpec{
		Name: "乌尔比安", CharID: ulpiaCharID, Cell: [2]int{2, 2},
		MaxHP: 6022, ATK: 1569, BlockCnt: 2, AttackInterval: 2.5, DamageType: "PHYSICAL",
		Range:       [][2]int{{2, 2}, {3, 2}},
		UlpiaSource: src,
		Skill: &SkillSpec{
			SPType: spAuto, SPCost: 10, InitSP: 10, Increment: 1, MaxCharge: 1, Duration: 2.0, AutoTrigger: false,
		},
		Active: &Profile{
			ATK: 1569 * 2.0, Interval: 2.5, DamageType: "PHYSICAL",
			MaxTarget: 1, AtkScale: 1.0, HitCount: 1,
		},
	}
	ulpiaStripAbyssalAuraForTest(t, &opSpec)

	spec := &Spec{
		FPS:           30,
		MaxTime:       4.0,
		Life:          3,
		CostInit:      99,
		WalkableCells: walkable,
		Operators:     []OperatorSpec{opSpec},
		Deploys:       []DeploySpec{{Time: 0.0, CharID: ulpiaCharID, Index: 0, AutoSkill: false}},
		SkillUses:     []SkillUseSpec{{Time: 0.2, Cell: [2]int{2, 2}}},
		Spawns: []SpawnSpec{
			{
				EnemyID: "anchor_target", Name: "锚点靶", Time: 0.0, HP: 100000, Weight: 1, MoveSpeed: 0,
				Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
			{
				EnemyID: "splash_target", Name: "溅射靶", Time: 0.0, HP: 100000, Weight: 1, MoveSpeed: 0,
				Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
		},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext S3 failed: %v", err)
	}
	hasCast, hasMoveToAnchor, hasReturnOrigin := false, false, false
	for _, ev := range v.Events {
		if ev.Kind == "ulpia_s3_cast" {
			hasCast = true
		}
		if ev.Kind == "operator_relocate" && ev.Who == "乌尔比安 -> (5,2)" {
			hasMoveToAnchor = true
		}
		if ev.Kind == "operator_relocate" && ev.Who == "乌尔比安 -> (2,2)" {
			hasReturnOrigin = true
		}
	}
	if !hasCast || !hasMoveToAnchor || !hasReturnOrigin {
		t.Fatalf("expected S3 cast, relocate->(5,2), and return->(2,2), got events=%+v", v.Events)
	}
	if v.DamageDealt <= 3000 {
		t.Fatalf("expected S3 anchor AoE + attacks damage > 3000, got %v", v.DamageDealt)
	}

	// 2. 负对照：锚点落点不可部署时，仍造成 AoE 伤害与晕眩，但乌尔比安原地不动
	srcBlocked := *src
	attachUlpiaStageCells(&srcBlocked, walkable, [][2]int{{2, 2}}) // 仅 (2,2) 可部署，(5,2) 不可部署
	cfg, _ := decodeUlpiaRuntimeConfig(&srcBlocked)
	opStay := &operator{
		hp: 6022, cell: [2]float64{2, 2}, pos: [2]float64{2, 2},
		spec: OperatorSpec{
			Name: "乌尔比安", CharID: ulpiaCharID, Cell: [2]int{2, 2},
			MaxHP: 6022, ATK: 1569, BlockCnt: 2, DamageType: "PHYSICAL",
			Range: [][2]int{{2, 2}, {3, 2}}, UlpiaSource: &srcBlocked,
		},
		ulpiaState: newUlpiaBattleState(cfg),
	}
	eNoDeploy := &enemy{
		index: 1, hp: 100000, position: [2]float64{5, 2},
		spec: SpawnSpec{Name: "禁落靶", HP: 100000},
	}
	_, verdictNoDeploy := makeDispTestCtx(&Spec{WalkableCells: walkable}, []*operator{opStay}, []*enemy{eNoDeploy})
	opStay.skillActive = true
	(ulpiaHandler{}).OnSkillActivate(opStay, 0.5, false, verdictNoDeploy)
	if opStay.cell != [2]float64{2, 2} {
		t.Fatalf("expected Ulpia to stay at (2,2) when anchor cell is non-deployable, got %v", opStay.cell)
	}
	if eNoDeploy.hp >= 100000 || eNoDeploy.stunTimer <= 0 {
		t.Fatalf("expected S3 anchor AoE dmg and stun even without relocate, hp=%v stun=%v", eNoDeploy.hp, eNoDeploy.stunTimer)
	}
}
