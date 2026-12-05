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

func wangBuildSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, mod string, modLvl int, maxTime float64, autoSkill bool, skillUses []float64, retreats []map[string]any) Spec {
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
				"position":   []int{3, 5},
				"direction":  "Right",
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

// wangStripMX1ForIsolatedSim 仅用于测试副本隔离验证本体攻防与运行期闭环，
// 不得用于生产门禁绕过（生产下 M-X1 棋子/陷阱落位由 wangRemainingGapsFromSpec 强制拦截）。
func wangStripMX1ForIsolatedSim(t *testing.T, spec *Spec) {
	t.Helper()
	if spec == nil || len(spec.Operators) == 0 || spec.Operators[0].WangSource == nil {
		t.Fatal("invalid wang spec")
	}
	spec.Placeholders = nil
	spec.Operators[0].Placeholders = nil
	spec.Operators[0].WangSource.ConsumerImplemented = false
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

// TestWangGapGateAndMX1Rejection 验证 wangHandler.RemainingGaps 与生产门禁：
// 1) BuildSpecFull -> runSim 对所有槽位均按 M-X1 具名拒判（即便清空通用 Placeholders 亦不放行）；
// 2) 配置解码错误（wang.config.decode）与未知黑板键（wang.unknown_key.*）精确登记。
func TestWangGapGateAndMX1Rejection(t *testing.T) {
	for _, tc := range []struct {
		elite, level, slot int
		wantS3Gap          bool
	}{
		{0, 50, 1, false},
		{1, 60, 2, false},
		{2, 60, 3, true},
	} {
		spec := wangBuildSpecForTest(t, tc.elite, tc.level, 1, tc.slot, 7, nil, "", 0, 5.0, false, nil, nil)
		if spec.Operators[0].WangSource == nil || !spec.Operators[0].WangSource.ConsumerImplemented {
			t.Fatalf("E%dS%d expected WangSource.ConsumerImplemented=true", tc.elite, tc.slot)
		}
		if v, err := runSim(&spec); v != nil {
			t.Fatalf("E%dS%d expected IncompleteError, got verdict=%+v err=%v", tc.elite, tc.slot, v, err)
		} else {
			var inc *mechanisms.IncompleteError
			if !errors.As(err, &inc) || !hasWangGapID(inc.Placeholders, "wang.trap.deploy") {
				t.Fatalf("E%dS%d expected wang.trap.deploy in %v", tc.elite, tc.slot, err)
			}
			if tc.wantS3Gap && !hasWangGapID(inc.Placeholders, "wang.skill3.token_deploy") {
				t.Fatalf("E2S3 expected wang.skill3.token_deploy in %+v", inc.Placeholders)
			}
		}

		// 清空通用 Placeholders 后仍必须由 wangHandler.RemainingGaps 拦截
		spec.Placeholders = nil
		spec.Operators[0].Placeholders = nil
		if _, err := runSim(&spec); err == nil {
			t.Fatalf("E%dS%d bypassed RemainingGaps after clearing Placeholders", tc.elite, tc.slot)
		} else {
			var inc *mechanisms.IncompleteError
			if !errors.As(err, &inc) || !hasWangGapID(inc.Placeholders, "wang.trap.deploy") {
				t.Fatalf("E%dS%d expected wang.trap.deploy after clearing Placeholders, got %v", tc.elite, tc.slot, err)
			}
			if tc.wantS3Gap && !hasWangGapID(inc.Placeholders, "wang.skill3.token_deploy") {
				t.Fatalf("E2S3 expected wang.skill3.token_deploy after clearing Placeholders, got %+v", inc.Placeholders)
			}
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

	wangStripMX1ForIsolatedSim(t, &specMod3)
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
		enemies2 := []*enemy{center, wing}
		sc2 := &simCtx{objs: &[]*operator{op2}, enemies: &enemies2, time: &t2, verdict: v2}
		op2.sim = sc2
		center.sim = sc2
		wing.sim = sc2

		wangSimTick([]*operator{op2}, enemies2, 0.1, t2, &spec2, v2)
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
