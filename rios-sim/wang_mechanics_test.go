package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"rios-sim/mechanisms"
	"strings"
	"testing"
)

func wangBuildPlanSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, mod string, modLvl int, maxTime float64, pos [2]int, dir string, autoSkill bool, skillUses []float64, retreats []map[string]any, entityDeploys []map[string]any, skillStops []map[string]any) Spec {
	t.Helper()
	chdirRepoRootForData(t)
	entry := map[string]any{
		"charId":       wangCharID,
		"name":         "望",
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
	planObj := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":   "望",
				"position":   []int{pos[0], pos[1]},
				"direction":  dir,
				"skill":      slot,
				"auto_skill": autoSkill,
				"time":       0.0,
			},
		},
	}
	if len(skillUses) > 0 {
		var uses []map[string]any
		for _, tm := range skillUses {
			uses = append(uses, map[string]any{
				"operator": "望",
				"time":     tm,
			})
		}
		planObj["skills"] = uses
	}
	if len(retreats) > 0 {
		planObj["retreats"] = retreats
	}
	if len(entityDeploys) > 0 {
		planObj["entity_deploys"] = entityDeploys
	}
	if len(skillStops) > 0 {
		planObj["skill_stops"] = skillStops
	}
	planBlob, err := json.Marshal(planObj)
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

func wangBuildSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, mod string, modLvl int, maxTime float64, autoSkill bool, skillUses []float64, retreats []map[string]any) Spec {
	return wangBuildPlanSpecForTest(t, elite, level, pot, slot, mainSkillLvl, mastery, mod, modLvl, maxTime, [2]int{3, 5}, "Right", autoSkill, skillUses, retreats, nil, nil)
}

func hasWangGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.CharID == wangCharID && g.ID == id {
			return true
		}
	}
	return false
}

// TestWangAmmoAccountingUnified 验证 wang_inventory.go 与 wang_skill_runtime.go 弹药账目完全统一：
// 1) 手动落子只扣棋子库存（不扣弹药），4 枚跟子全扣弹药（4 发/次，20 发支持 5 次）；
// 2) 弹药不足 4 发时批量提交拒判且不篡改状态；
// 3) 提前关技时剩余弹药折算补回库存并夹在最大存量上限。
func TestWangAmmoAccountingUnified(t *testing.T) {
	// 1. 逐笔原语与批量事务口径一致：1 手动 + 4 跟子 => Count-1, Ammo-4
	invSeq := wangInventory{Count: 7, Maximum: 8, Ammo: 20, SkillThree: true}
	if err := invSeq.commitManualPlacement(true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := invSeq.commitExtraPlacement(true); err != nil {
			t.Fatal(err)
		}
	}

	invBatch := wangInventory{Count: 7, Maximum: 8, Ammo: 20, SkillThree: true}
	if err := invBatch.commitPlacementBatch(true, 4); err != nil {
		t.Fatal(err)
	}
	if invSeq != invBatch || invBatch.Count != 6 || invBatch.Ammo != 16 || !invBatch.SkillThree {
		t.Fatalf("inventory mismatch seq=%+v batch=%+v", invSeq, invBatch)
	}

	// 2. 连续 5 次 1+4 落子耗尽 20 发弹药并自动收技
	for round := 2; round <= 5; round++ {
		if err := invBatch.commitPlacementBatch(true, 4); err != nil {
			t.Fatalf("round %d failed: %v", round, err)
		}
	}
	if invBatch.SkillThree || invBatch.Ammo != 0 || invBatch.Count != 2 {
		t.Fatalf("expected S3 ended at 0 ammo with 2 inventory left, got %+v", invBatch)
	}

	// 3. 3 发弹药不能强行生成 4 枚跟子
	short := wangInventory{Count: 5, Maximum: 8, Ammo: 3, SkillThree: true}
	before := short
	if err := short.commitPlacementBatch(true, 4); err == nil || short != before {
		t.Fatalf("expected error on 3 ammo for 4 extras, got err=%v state=%+v", err, short)
	}

	// 4. 提前停止返回弹药至库存并封顶 Maximum
	cfg := wangRuntimeConfig{Slot: 3, SPCost: 50, SPIncrement: 1, InitialInventory: 0, InventoryMaximum: 8, Replenish: 8, Ammo: 20}
	rt, err := newWangSkillRuntime(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rt.SP = 50
	if err := rt.activate(); err != nil {
		t.Fatal(err)
	}
	if err := rt.Inventory.commitPlacementBatch(true, 4); err != nil {
		t.Fatal(err)
	}
	if err := rt.stop(); err != nil {
		t.Fatal(err)
	}
	if rt.Inventory.SkillThree || rt.Inventory.Ammo != 0 || rt.Inventory.Count != 8 {
		t.Fatalf("expected capped return to 8, got %+v", rt.Inventory)
	}
}

// TestWangGapGateZeroPassThroughAndUnknownKeyAudit 验证 wangHandler.RemainingGaps 与生产门禁：
// 1) BuildSpecFull -> runSim 对所有槽位（含 E2+Mod3）零缺口直通，不返回 IncompleteError；
// 2) 未放宽其他未审干员（如令）的 summon_entity 门禁；
// 3) 配置解码错误（wang.config.decode）与未知黑板键（wang.unknown_key.*）精确登记并阻断 runSim。
func TestWangGapGateZeroPassThroughAndUnknownKeyAudit(t *testing.T) {
	for _, tc := range []struct {
		elite, level, pot, slot int
		mod                     string
		modLvl                  int
	}{
		{0, 50, 1, 1, "", 0},
		{1, 60, 1, 2, "", 0},
		{2, 60, 1, 3, "", 0},
		{2, 90, 5, 3, wangModuleID, 3},
	} {
		spec := wangBuildSpecForTest(t, tc.elite, tc.level, tc.pot, tc.slot, 7, nil, tc.mod, tc.modLvl, 5.0, false, nil, nil)
		if spec.Operators[0].WangSource == nil || !spec.Operators[0].WangSource.ConsumerImplemented || !spec.Operators[0].WangSource.MapKnown {
			t.Fatalf("E%dS%d expected WangSource ConsumerImplemented & MapKnown", tc.elite, tc.slot)
		}
		if len(spec.Operators[0].Placeholders) != 0 || len(spec.Placeholders) != 0 {
			t.Fatalf("E%dS%d expected 0 Placeholders after M-X1 close, got op=%+v spec=%+v", tc.elite, tc.slot, spec.Operators[0].Placeholders, spec.Placeholders)
		}
		if v, err := runSim(&spec); err != nil || v == nil {
			t.Fatalf("E%dS%d expected zero-gap runSim pass, got verdict=%+v err=%v", tc.elite, tc.slot, v, err)
		}
	}

	// 解码错误与未知黑板键校验
	spec := wangBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 5.0, false, nil, nil)
	badSrc := *spec.Operators[0].WangSource
	badSrc.OperatorSkill.Raw = json.RawMessage(`{invalid`)
	if gaps := wangRemainingGapsFromSpec(&badSrc, "望", 0); !hasWangGapID(gaps, "wang.config.decode") {
		t.Fatalf("expected wang.config.decode, got %+v", gaps)
	}

	unkSrc := *spec.Operators[0].WangSource
	rawStr := string(unkSrc.OperatorSkill.Raw)
	unkSrc.OperatorSkill.Raw = json.RawMessage(strings.Replace(rawStr, `"blackboard":[`, `"blackboard":[{"key":"mystery_wang_key","value":42},`, 1))
	if gaps := wangRemainingGapsFromSpec(&unkSrc, "望", 0); !hasWangGapID(gaps, "wang.unknown_key.mystery_wang_key") {
		t.Fatalf("expected wang.unknown_key.mystery_wang_key, got %+v", gaps)
	}
	specUnk := spec
	specUnk.Operators[0].WangSource = &unkSrc
	if v, err := runSim(&specUnk); v != nil {
		t.Fatalf("expected runSim to reject wang.unknown_key.mystery_wang_key, got v=%+v err=%v", v, err)
	} else {
		var inc *mechanisms.IncompleteError
		if !errors.As(err, &inc) || !hasWangGapID(inc.Placeholders, "wang.unknown_key.mystery_wang_key") {
			t.Fatalf("expected IncompleteError with wang.unknown_key.mystery_wang_key, got %v", err)
		}
	}
}

// TestWangProductionBodyCombatNoDoubleBuffAndKillAccounting 验证生产 BuildSpecFull -> runSim：
// 1) 本体面板含潜能/模组属性且无重复叠攻/叠攻速；
// 2) 常规普攻走物理抗性结算，正确计入 Verdict.DamageDealt 与 Verdict.Kills（不重复计杀）；
// 3) S1/S2 满库存锁 SP、缺库存自动补子；S3 停攻与 4-12 范围覆盖。
func TestWangProductionBodyCombatNoDoubleBuffAndKillAccounting(t *testing.T) {
	specNoMod := wangBuildSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_wang_1": 3}, "", 0, 10.0, true, nil, nil)
	specMod3 := wangBuildSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_wang_1": 3}, wangModuleID, 3, 10.0, true, nil, nil)

	if specMod3.Operators[0].Skill != nil || specMod3.Operators[0].Active != nil {
		t.Fatalf("expected Skill/Active nil for Wang, got Skill=%+v Active=%+v", specMod3.Operators[0].Skill, specMod3.Operators[0].Active)
	}
	if math.Abs((specMod3.Operators[0].ATK-specNoMod.Operators[0].ATK)-60.0) > 1e-6 {
		t.Fatalf("expected Mod3 +60 ATK over Mod0, got mod0=%v mod3=%v", specNoMod.Operators[0].ATK, specMod3.Operators[0].ATK)
	}
	if math.Abs((specMod3.Operators[0].MaxHP-specNoMod.Operators[0].MaxHP)-150.0) > 1e-6 {
		t.Fatalf("expected Mod3 +150 MaxHP over Mod0, got mod0=%v mod3=%v", specNoMod.Operators[0].MaxHP, specMod3.Operators[0].MaxHP)
	}

	opSpec := specMod3.Operators[0]
	enemyDEF := 100.0
	perHit := resolveDamage(opSpec.ATK, "PHYSICAL", 1.0, enemyDEF, 0, 0)
	enemyHP := perHit * 2.5 // 3 次普攻精确击杀，无过量不计

	specMod3.MaxTime = 6.0
	specMod3.Spawns = []SpawnSpec{
		{
			EnemyID: "body_target", Name: "木桩", Time: 0.0, HP: enemyHP, ATK: 0, DEF: enemyDEF, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 5}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &specMod3)
	if err != nil {
		t.Fatalf("isolated runSim failed: %v", err)
	}
	if math.Abs(v.DamageDealt-enemyHP) > 1e-6 {
		t.Fatalf("DamageDealt mismatch: got %.4f, want %.4f", v.DamageDealt, enemyHP)
	}
	if v.Kills != 1 {
		t.Fatalf("expected exactly 1 kill, got %d", v.Kills)
	}
	killEvents := 0
	for _, ev := range v.Events {
		if ev.Kind == "kill" {
			killEvents++
		}
	}
	if killEvents != 1 {
		t.Fatalf("expected 1 kill event, got %d (%+v)", killEvents, v.Events)
	}

	// 验证 S3 开启后停攻、TargetRange 扩展至 4-12（25 格）、关技后恢复普攻与返还弹药
	specS3 := wangBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 10.0, false, nil, nil)
	opS3 := &operator{
		spec: specS3.Operators[0],
		hp:   specS3.Operators[0].MaxHP,
		cell: [2]float64{3, 5},
	}
	if err := (wangHandler{}).OnDeploy(opS3, &specS3, 0, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	// 清出 7 个库存位以便 +8 不触发开技溢出拒判
	opS3.wangState.Skill.Inventory.Count = 0
	opS3.wangState.Skill.SP = opS3.wangState.Skill.Config.SPCost
	(wangHandler{}).OnSkillActivate(opS3, 1.0, false, &Verdict{})
	if !opS3.skillActive || opS3.ammoLeft != 20 || opS3.wangState.Skill.canOrdinaryAttack() {
		t.Fatalf("S3 activate state invalid: active=%v ammo=%d canAtk=%v", opS3.skillActive, opS3.ammoLeft, opS3.wangState.Skill.canOrdinaryAttack())
	}
	if rng := opS3.targetRange(); len(rng) != 25 {
		t.Fatalf("expected 25 cells for S3 4-12 range, got %d", len(rng))
	}
	// S3 期间普攻必须被跳过（对敌人造成 0 伤害）
	foe := &enemy{index: 1, hp: 10000, position: [2]float64{4, 5}, rebornAt: -1, spec: SpawnSpec{Name: "靶", HP: 10000}}
	enemies := []*enemy{foe}
	vS3 := &Verdict{}
	ops := []*operator{opS3}
	opS3.attackTimer = opS3.interval()
	if err := operatorsAttackFrame(ops, enemies, 2.0, &specS3, vS3); err != nil {
		t.Fatal(err)
	}
	if foe.hp != 10000 || vS3.DamageDealt != 0 {
		t.Fatalf("S3 failed to stop ordinary attack: hp=%v dmg=%v", foe.hp, vS3.DamageDealt)
	}
	(wangHandler{}).OnSkillDeactivate(opS3)
	if opS3.skillActive || !opS3.wangState.Skill.canOrdinaryAttack() || opS3.wangState.Skill.Inventory.Count != 8 {
		t.Fatalf("S3 deactivate state invalid: active=%v inv=%+v", opS3.skillActive, opS3.wangState.Skill.Inventory)
	}
}

// TestWangProductionS1DOTS2SlowS3AOEAndExitCleanup 验证生产构建下：
// 1) S1 DoT（立即首跳 + 1s 脉冲）与停顿、DamageDealt/Kills 记账；
// 2) S2 连线 7 格/十字 AOE 结算（中心仅命中 1 次）、e.wangSlows 真实减速推进、撤退与阵亡即时清理棋子与减速；
// 3) S3 菱形 AOE 伤害与弹药记账。
func TestWangProductionS1DOTS2SlowS3AOEAndExitCleanup(t *testing.T) {
	// ---- 1. S1: 2 连线棋子 -> 2 层料敌机先（+30% 伤，无视 26 法抗）+ 停顿 + DoT 记账 ----
	spec1 := wangBuildSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_wang_1": 3}, wangModuleID, 3, 20.0, true, nil, nil)
	op1 := &operator{spec: spec1.Operators[0], hp: spec1.Operators[0].MaxHP, cell: [2]float64{3, 5}}
	if err := (wangHandler{}).OnDeploy(op1, &spec1, 0, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	cost := 50.0
	if _, err := op1.wangState.DeployManualStone(0, wangDeploymentCell{Position: Cell{1, 1}, MapKnown: true, Deployable: true, OccupancyKnown: true}, &cost); err != nil {
		t.Fatal(err)
	}
	if _, err := op1.wangState.DeployExtraStone(Cell{2, 1}); err != nil {
		t.Fatal(err)
	}
	// 验证 S1 满存量锁 SP，缺存量后攒满 16s 自动补 +2 夹至上限 8
	wangSimTick([]*operator{op1}, nil, 16.0, 16.0, &spec1, &Verdict{})
	if op1.wangState.Skill.Inventory.Count != 8 || op1.sp != 0 {
		t.Fatalf("expected S1 auto replenish from 6 to 8 and spend SP, got inv=%+v sp=%v", op1.wangState.Skill.Inventory, op1.sp)
	}
	// 满库存时再跑 20s 必须锁 SP = 0
	wangSimTick([]*operator{op1}, nil, 20.0, 36.0, &spec1, &Verdict{})
	if op1.sp != 0 {
		t.Fatalf("expected S1 full-stock SP lock at 0, got %v", op1.sp)
	}

	e1 := &enemy{index: 1, hp: 100000, position: [2]float64{1, 1}, rebornAt: -1, spec: SpawnSpec{Name: "S1靶", HP: 100000, RES: 50}}
	v1 := &Verdict{}
	tNow := 36.0
	sc1 := &simCtx{objs: &[]*operator{op1}, enemies: &[]*enemy{e1}, time: &tNow, verdict: v1}
	op1.sim = sc1
	e1.sim = sc1
	wangSimTick([]*operator{op1}, []*enemy{e1}, 0.0, 36.0, &spec1, v1)
	perTick, err := wangResolveMagicDamage(op1.atk(), op1.wangState.Skill.Config.DamageScale, 2, 0.15, 13, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(v1.DamageDealt-perTick) > 1e-6 || e1.sluggishTimer != 6.5 {
		t.Fatalf("S1 immediate tick mismatch: got=%v want=%v sluggish=%v", v1.DamageDealt, perTick, e1.sluggishTimer)
	}
	tNow = 37.0
	wangSimTick([]*operator{op1}, []*enemy{e1}, 1.0, 37.0, &spec1, v1)
	if math.Abs(v1.DamageDealt-2*perTick) > 1e-6 {
		t.Fatalf("S1 1s tick mismatch: got=%v want=%v", v1.DamageDealt, 2*perTick)
	}

	// ---- 2. S2: 十字中心不重算 + e.wangSlows 真实减速 + 撤退与阵亡清理 ----
	for _, exitKind := range []string{"retreat", "death"} {
		spec2 := wangBuildSpecForTest(t, 2, 90, 5, 2, 7, map[string]int{"skchr_wang_2": 3}, wangModuleID, 3, 20.0, true, nil, nil)
		op2 := &operator{spec: spec2.Operators[0], hp: spec2.Operators[0].MaxHP, cell: [2]float64{3, 5}}
		if err := (wangHandler{}).OnDeploy(op2, &spec2, 0, &Verdict{}); err != nil {
			t.Fatal(err)
		}
		c2 := 50.0
		// 中心 (2,2) + 左 (1,2) + 上 (2,1) 构成 3 连线双向激活十字（水平3+垂直2 -> 最长直线 2，含中心 2 格）
		if _, err := op2.wangState.DeployManualStone(0, wangDeploymentCell{Position: Cell{2, 2}, MapKnown: true, Deployable: true, OccupancyKnown: true}, &c2); err != nil {
			t.Fatal(err)
		}
		if _, err := op2.wangState.DeployExtraStone(Cell{1, 2}); err != nil {
			t.Fatal(err)
		}
		if _, err := op2.wangState.DeployExtraStone(Cell{2, 1}); err != nil {
			t.Fatal(err)
		}

		center := &enemy{index: 1, hp: 50000, haste: 1.0, position: [2]float64{2, 2}, rebornAt: -1, spec: SpawnSpec{Name: "中心靶", HP: 50000, RES: 50, MoveSpeed: 1.0, Legs: []LegSpec{{Kind: "static"}}}}
		wing := &enemy{index: 2, hp: 50000, haste: 1.0, position: [2]float64{5, 2}, rebornAt: -1, spec: SpawnSpec{Name: "翼靶", HP: 50000, RES: 50, MoveSpeed: 1.0, Legs: []LegSpec{{Kind: "static"}}}}
		t2 := 1.0
		v2 := &Verdict{}
		civilian := &enemy{hp: 1000, position: center.position, spec: SpawnSpec{EnemyID: act55EnemyUpeopl}}
		spy := &enemy{hp: 1000, position: center.position, disguisedNeutral: true}
		protected := []*enemy{civilian, spy}
		wangSimTick([]*operator{op2}, protected, 0.1, t2, &spec2, v2)
		if v2.DamageDealt != 0 || hasLiveEnemyAt(protected, [2]int{2, 2}, false) {
			t.Fatal("neutral unit triggered or occupied a stone")
		}
		enemies2 := []*enemy{center, wing, civilian, spy}
		sc2 := &simCtx{objs: &[]*operator{op2}, enemies: &enemies2, time: &t2, verdict: v2}
		op2.sim = sc2
		center.sim = sc2
		wing.sim = sc2

		wangSimTick([]*operator{op2}, enemies2, 0.1, t2, &spec2, v2)
		if civilian.hp != 1000 || spy.hp != 1000 || civilian.wangSlows != nil || spy.wangSlows != nil {
			t.Fatal("friendly or disguised unit hit by stone AoE")
		}
		wantS2, err := wangResolveMagicDamage(op2.atk(), op2.wangState.Skill.Config.DamageScale, 2, 0.15, 13, 50, 0)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs((50000-center.hp)-wantS2) > 1e-6 || math.Abs((50000-wing.hp)-wantS2) > 1e-6 {
			t.Fatalf("%s S2 damage mismatch: center=%v wing=%v want=%v", exitKind, 50000-center.hp, 50000-wing.hp, wantS2)
		}
		if math.Abs(v2.DamageDealt-2*wantS2) > 1e-6 {
			t.Fatalf("%s S2 Verdict.DamageDealt=%v want=%v", exitKind, v2.DamageDealt, 2*wantS2)
		}

		// 验证 e.wangSlows 真实影响 advance() 移速（-50% -> 0.5 格/秒）
		beforeProg := wing.progress
		advance(wing, 1.0, 1.0, 1.0)
		if math.Abs((wing.progress-beforeProg)-0.5) > 1e-6 {
			t.Fatalf("%s expected 0.5 move progress under S2 slow, got %v", exitKind, wing.progress-beforeProg)
		}

		// 离场清理：撤退或阵亡后，棋子清场且幸存敌人 e.wangSlows 归零恢复 1.0 移速
		if exitKind == "retreat" {
			op2.retreat()
		} else {
			op2.take(op2.maxHP() * 2)
		}
		if len(op2.wangState.Combat.Deployment.Field.stones) != 0 {
			t.Fatalf("%s did not clear stones", exitKind)
		}
		if wing.wangSlows != nil || center.wangSlows != nil {
			t.Fatalf("%s did not clear e.wangSlows", exitKind)
		}
		afterProg := wing.progress
		advance(wing, 1.0, 1.0, 1.0)
		if math.Abs((wing.progress-afterProg)-1.0) > 1e-6 {
			t.Fatalf("%s expected restored 1.0 move progress after exit, got %v", exitKind, wing.progress-afterProg)
		}
	}

	// ---- 3. S3: 菱形 13 格触发与伤害结算 ----
	spec3 := wangBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 20.0, false, nil, nil)
	op3 := &operator{spec: spec3.Operators[0], hp: spec3.Operators[0].MaxHP, cell: [2]float64{3, 5}}
	if err := (wangHandler{}).OnDeploy(op3, &spec3, 0, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	op3.wangState.Skill.Inventory.Count = 0
	op3.wangState.Skill.SP = op3.wangState.Skill.Config.SPCost
	if err := op3.wangState.ActivateSkill(op3, 0, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	c3 := 50.0
	if _, err := op3.wangState.DeployManualStone(0, wangDeploymentCell{Position: Cell{2, 2}, MapKnown: true, Deployable: true, OccupancyKnown: true}, &c3); err != nil {
		t.Fatal(err)
	}
	if _, err := op3.wangState.DeployExtraStone(Cell{3, 2}); err != nil {
		t.Fatal(err)
	}
	diag := &enemy{index: 1, hp: 10000, position: [2]float64{3, 3}, rebornAt: -1, spec: SpawnSpec{Name: "菱形靶", HP: 10000, RES: 50}}
	v3 := &Verdict{}
	t3 := 1.0
	sc3 := &simCtx{objs: &[]*operator{op3}, enemies: &[]*enemy{diag}, time: &t3, verdict: v3}
	op3.sim = sc3
	diag.sim = sc3
	wangSimTick([]*operator{op3}, []*enemy{diag}, 0.1, t3, &spec3, v3)
	wantS3, err := wangResolveMagicDamage(op3.atk(), op3.wangState.Skill.Config.DamageScale, 2, 0.15, 13, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(v3.DamageDealt-wantS3) > 1e-6 || math.Abs((10000-diag.hp)-wantS3) > 1e-6 {
		t.Fatalf("S3 diamond AOE mismatch: dealt=%v want=%v", v3.DamageDealt, wantS3)
	}
}

// TestWangEntityDeploysS1S2S3AndAmmoLifecycleEndToEnd 通过 PlayPlan.EntityDeploys + PlayPlan.SkillStops ->
// BuildSpecFull -> runSim 验证望棋子/跟子（deploySlots=0）、S1 DoT/停顿、S2 减速与离场清理、
// S3 开技溢出部署、1+4 弹药扣减、弹药归零自动停技及 SkillStops 手动停技退还弹药闭环。
func TestWangEntityDeploysS1S2S3AndAmmoLifecycleEndToEnd(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. S1 取势：DeployLimit=1 下仍可落子（deploySlots=0）+ 敌格落子拒收 + 棋子与跟子连线触发 DoT 击杀
	s1Entities := []map[string]any{
		{"owner": "望", "position": []int{2, 2}, "time": 0.2}, // (2,2) 有地面靶 -> 常态拒收
		{"owner": "望", "position": []int{4, 2}, "time": 0.5}, // (4,2) 合法落子 + 相邻生成跟子成线
	}
	specS1 := wangBuildPlanSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_wang_1": 3}, wangModuleID, 3, 6.0, [2]int{3, 5}, "Right", true, nil, nil, s1Entities, nil)
	specS1.DeployLimit = 1 // 仅容望本人 1 部署位；棋子 deploySlots=0 不应被拦
	specS1.Spawns = []SpawnSpec{
		{
			EnemyID: "wang_s1_blocker", Name: "S1拒收靶", Time: 0.0, HP: 1e6, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "wang_s1_kill", Name: "S1踩子靶", Time: 1.0, HP: 500, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS1, err := runSim(&specS1)
	if err != nil {
		t.Fatalf("runSim Wang S1 EntityDeploys failed: %v", err)
	}
	if len(eventsOf(vS1, "entity_deploy", "棋子")) != 1 || len(vS1.DeployRejected) != 1 {
		t.Fatalf("expected 1 棋子 deployed (deploySlots=0 under DeployLimit=1) and 1 enemy-tile rejection, events=%+v rejected=%+v",
			vS1.Events, vS1.DeployRejected)
	}
	if vS1.Kills != 1 || vS1.DamageDealt <= 0 {
		t.Fatalf("expected S1 stone DoT kill, got kills=%d dealt=%.1f", vS1.Kills, vS1.DamageDealt)
	}

	// 2. S2 连星：通过 EntityDeploys 落子触发 AOE + 减速，撤退后清理
	s2Entities := []map[string]any{
		{"owner": "望", "position": []int{4, 2}, "time": 0.5},
	}
	s2Retreats := []map[string]any{
		{"operator": "望", "time": 3.0},
	}
	specS2 := wangBuildPlanSpecForTest(t, 2, 90, 5, 2, 7, map[string]int{"skchr_wang_2": 3}, wangModuleID, 3, 5.0, [2]int{3, 5}, "Right", true, nil, s2Retreats, s2Entities, nil)
	specS2.Spawns = []SpawnSpec{
		{
			EnemyID: "wang_s2_target", Name: "S2踩子靶", Time: 1.0, HP: 1200, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "wang_s2_keeper", Name: "S2留场靶", Time: 0.0, HP: 1e6, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{0, 0}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS2, err := runSim(&specS2)
	if err != nil {
		t.Fatalf("runSim Wang S2 EntityDeploys failed: %v", err)
	}
	if len(eventsOf(vS2, "entity_deploy", "棋子")) != 1 || vS2.Kills != 1 || len(eventsOf(vS2, "retreat", "望")) != 1 {
		t.Fatalf("expected S2 stone kill and owner retreat, kills=%d events=%+v", vS2.Kills, vS2.Events)
	}

	// 3. S3 天下劫：
	// 3a) 开技溢出自动部署（Count=6 + Replenish=8 - Max=8 => 溢出 6 枚）
	s3OverflowEntities := []map[string]any{
		{"owner": "望", "position": []int{4, 3}, "time": 1.0}, // 库存 7->6
	}
	specS3Overflow := wangBuildPlanSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 13.0, [2]int{3, 5}, "Up", true, nil, nil, s3OverflowEntities, nil)
	specS3Overflow.Spawns = []SpawnSpec{
		{
			EnemyID: "wang_s3_ov_target", Name: "溢出靶", Time: 0.0, HP: 1e6, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS3Ov, err := runSim(&specS3Overflow)
	if err != nil {
		t.Fatalf("runSim Wang S3 overflow failed: %v", err)
	}
	if len(eventsOf(vS3Ov, "wang_s3_overflow", "望")) != 6 {
		t.Fatalf("expected 6 S3 opening overflow placements (6+8-8=6), got events=%+v", vS3Ov.Events)
	}

	// 3b) S3 1+4 与实际落位跟子等量消耗 20 发弹药，耗尽自动停技（停技后敌格落子恢复拒收）
	s3FullEntities := []map[string]any{
		{"owner": "望", "position": []int{4, 2}, "time": 0.5},
		{"owner": "望", "position": []int{4, 3}, "time": 2.6},
		{"owner": "望", "position": []int{4, 2}, "time": 4.7},
		{"owner": "望", "position": []int{4, 3}, "time": 6.8},
		{"owner": "望", "position": []int{4, 2}, "time": 8.9},
		{"owner": "望", "position": []int{4, 3}, "time": 11.0}, // 开技前消耗 6 枚库存（余 1 枚，不占满跟子上限）
		{"owner": "望", "position": []int{2, 2}, "time": 13.0}, // S3 第 1 子（敌格 (2,2) 在 4-12 范围内，1+4 => Ammo 20->16）
		{"owner": "望", "position": []int{2, 3}, "time": 15.5}, // S3 第 2 子（Ammo 16->13）
		{"owner": "望", "position": []int{1, 3}, "time": 18.0}, // S3 第 3 子（Ammo 13->9）
		{"owner": "望", "position": []int{4, 2}, "time": 20.5}, // S3 第 4 子（Ammo 9->6）
		{"owner": "望", "position": []int{4, 3}, "time": 23.0}, // S3 第 5 子（Ammo 6->3）
		{"owner": "望", "position": []int{2, 2}, "time": 25.5}, // S3 第 6 子（Ammo 3->1）
		{"owner": "望", "position": []int{4, 2}, "time": 28.0}, // S3 第 7 子（Ammo 1->0，技3自动结束）
		{"owner": "望", "position": []int{2, 2}, "time": 30.5}, // 技3已结束，再尝试在敌格 (2,2) 落子必拒收！
	}
	specS3Full := wangBuildPlanSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 32.0, [2]int{3, 5}, "Up", true, nil, nil, s3FullEntities, nil)
	specS3Full.Spawns = []SpawnSpec{
		{
			EnemyID: "wang_s3_enemy_tile", Name: "敌格靶", Time: 0.0, HP: 1e6, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "wang_s3_enemy_clear", Name: "清格靶", Time: 0.0, HP: 1e6, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS3Full, err := runSim(&specS3Full)
	if err != nil {
		t.Fatalf("runSim Wang S3 full ammo lifecycle failed: %v", err)
	}
	if len(eventsOf(vS3Full, "entity_deploy", "棋子")) != 13 {
		t.Fatalf("expected 13 successful manual stone deploys (6 pre-S3 + 7 in-S3 consuming 20 ammo), got %d events=%+v rejected=%+v costDenied=%+v",
			len(eventsOf(vS3Full, "entity_deploy", "棋子")), vS3Full.Events, vS3Full.DeployRejected, vS3Full.CostDenied)
	}
	if len(vS3Full.DeployRejected) != 1 {
		t.Fatalf("expected post-S3 enemy-tile deploy at t=30.5 to be rejected after 20 ammo exhausted, got %+v", vS3Full.DeployRejected)
	}
	if vS3Full.DamageDealt <= 0 {
		t.Fatalf("expected S3 diamond AOE damage against 敌格靶, got %.1f", vS3Full.DamageDealt)
	}

	// 4. S3 提前手动停技（SkillStops）+ 费用不足记账（CostDenied）
	s3StopEntities := []map[string]any{
		{"owner": "望", "position": []int{4, 2}, "time": 13.0}, // Ammo 20->16
		{"owner": "望", "position": []int{2, 3}, "time": 15.5}, // Ammo 16->12
		{"owner": "望", "position": []int{2, 2}, "time": 18.0}, // SkillStops 已于 t=17.0 关闭 S3 -> 敌格拒收！
	}
	s3Stops := []map[string]any{
		{"operator": "望", "time": 17.0},
	}
	specS3Stop := wangBuildPlanSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_wang_3": 3}, wangModuleID, 3, 20.0, [2]int{3, 5}, "Up", true, nil, nil, s3StopEntities, s3Stops)
	specS3Stop.Spawns = specS3Full.Spawns[:1]
	vS3Stop, err := runSim(&specS3Stop)
	if err != nil {
		t.Fatalf("runSim Wang S3 SkillStops failed: %v", err)
	}
	if len(eventsOf(vS3Stop, "skill_stop", "望")) != 1 {
		t.Fatalf("expected 1 skill_stop event for 望, got %+v", vS3Stop.Events)
	}
	if len(vS3Stop.DeployRejected) != 1 {
		t.Fatalf("expected post-SkillStop enemy-tile deploy at t=18.0 rejected, got %+v", vS3Stop.DeployRejected)
	}

	// 费用不足记账（Mod3 棋子 2 费，给 1 费余量）
	specCost := wangBuildPlanSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_wang_1": 3}, wangModuleID, 3, 2.0, [2]int{3, 5}, "Right", false, nil, nil, s1Entities[1:], nil)
	specCost.CostInit = float64(specCost.Deploys[0].Cost + 1)
	specCost.CostTime = 0
	vCost, err := runSim(&specCost)
	if err != nil {
		t.Fatalf("runSim Wang CostDenied failed: %v", err)
	}
	if len(vCost.CostDenied) != 1 || len(eventsOf(vCost, "entity_deploy", "棋子")) != 0 {
		t.Fatalf("expected 1 CostDenied and 0 棋子 deploys, got costDenied=%+v events=%+v", vCost.CostDenied, vCost.Events)
	}
}
