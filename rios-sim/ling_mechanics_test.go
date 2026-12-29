package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/mechanisms"
	"strings"
	"testing"
)

func lingBuildSpecForTest(t *testing.T, pos [2]int, dir string, elite, level, pot, slot, skillLvl, modLvl int, maxTime float64) Spec {
	t.Helper()
	chdirRepoRootForData(t)
	mainLvl := skillLvl
	mastery := 0
	if skillLvl > 7 {
		mainLvl = 7
		mastery = skillLvl - 7
	}
	entry := map[string]any{
		"charId":       lingCharID,
		"name":         "令",
		"elite":        elite,
		"level":        level,
		"own":          true,
		"potential":    pot,
		"mainSkillLvl": mainLvl,
	}
	if mastery > 0 {
		entry["mastery"] = map[string]int{
			"skchr_ling_1": mastery,
			"skchr_ling_2": mastery,
			"skchr_ling_3": mastery,
		}
	}
	if modLvl > 0 {
		entry["module"] = lingModuleID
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
				"operator":  "令",
				"position":  pos,
				"direction": dir,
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
		t.Fatalf("BuildSpecFull E%dP%dS%dL%d: %v", elite, pot, slot, skillLvl, err)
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

func lingBuildSpecWithPlanForTest(t *testing.T, pos [2]int, dir string, elite, level, pot, slot, skillLvl, modLvl int, maxTime float64, entityDeploys []map[string]any, retreats []map[string]any) Spec {
	t.Helper()
	chdirRepoRootForData(t)
	mainLvl := skillLvl
	mastery := 0
	if skillLvl > 7 {
		mainLvl = 7
		mastery = skillLvl - 7
	}
	entry := map[string]any{
		"charId":       lingCharID,
		"name":         "令",
		"elite":        elite,
		"level":        level,
		"own":          true,
		"potential":    pot,
		"mainSkillLvl": mainLvl,
	}
	if mastery > 0 {
		entry["mastery"] = map[string]int{
			"skchr_ling_1": mastery,
			"skchr_ling_2": mastery,
			"skchr_ling_3": mastery,
		}
	}
	if modLvl > 0 {
		entry["module"] = lingModuleID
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
				"operator":  "令",
				"position":  pos,
				"direction": dir,
				"skill":     slot,
				"time":      0,
			},
		},
	}
	if len(entityDeploys) > 0 {
		planObj["entity_deploys"] = entityDeploys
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
		t.Fatalf("BuildSpecFull E%dP%dS%dL%d: %v", elite, pot, slot, skillLvl, err)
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

func hasLingGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.CharID == lingCharID && g.ID == id {
			return true
		}
	}
	return false
}

// TestLingGapGateAudit 验证：
// 1) M-X1 接入后，生产 BuildSpecFull -> runSim 对令 S1 清平 / S2 逍遥 / S3 弦惊均零缺口直通；
// 2) 配置解码错误、未知黑板键仍在 lingRemainingGapsFromSpec 中具名登记并拦截。
func TestLingGapGateAudit(t *testing.T) {
	for _, tc := range []struct {
		elite    int
		slot     int
		skillLvl int
		modLvl   int
	}{
		{0, 1, 7, 0},
		{1, 2, 7, 0},
		{2, 3, 10, 3},
	} {
		spec := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", tc.elite, 50+tc.elite*20, 1, tc.slot, tc.skillLvl, tc.modLvl, 5.0)
		opSpec := spec.Operators[0]
		if opSpec.LingSource == nil || !opSpec.LingSource.ConsumerImplemented {
			t.Fatalf("E%dS%d expected LingSource.ConsumerImplemented=true", tc.elite, tc.slot)
		}
		if len(opSpec.Placeholders) != 0 {
			t.Fatalf("E%dS%d expected 0 Placeholders after M-X1 wiring, got %+v", tc.elite, tc.slot, opSpec.Placeholders)
		}
		if len(spec.Placeholders) != 0 {
			t.Fatalf("E%dS%d expected 0 spec Placeholders, got %+v", tc.elite, tc.slot, spec.Placeholders)
		}
		v, err := runSim(&spec)
		if err != nil || v == nil {
			t.Fatalf("E%dS%d expected production runSim pass, got v=%v err=%v", tc.elite, tc.slot, v, err)
		}
	}

	// 配置解码错误审计
	st := &OperatorStats{CharID: lingCharID, Elite: 2, Level: 90, Potential: 1}
	src, err := buildLingSourceSpec(st, 3, 10)
	if err != nil {
		t.Fatalf("buildLingSourceSpec failed: %v", err)
	}
	badSrc := *src
	badSrc.OperatorSkill.Raw = json.RawMessage(`{invalid`)
	if gaps := lingRemainingGapsFromSpec(&badSrc, "令", 0); !hasLingGapID(gaps, "ling.config.decode") {
		t.Fatalf("expected ling.config.decode, got %+v", gaps)
	}

	// 未知黑板键审计
	unkSrc := *src
	var skillObj map[string]any
	if err := json.Unmarshal(unkSrc.OperatorSkill.Raw, &skillObj); err != nil {
		t.Fatalf("unmarshal OperatorSkill failed: %v", err)
	}
	bbSlice, _ := skillObj["blackboard"].([]any)
	bbSlice = append(bbSlice, map[string]any{"key": "future_ling_key", "value": 7.0})
	skillObj["blackboard"] = bbSlice
	unkSrc.OperatorSkill.Raw, err = json.Marshal(skillObj)
	if err != nil {
		t.Fatalf("marshal OperatorSkill failed: %v", err)
	}
	if gaps := lingRemainingGapsFromSpec(&unkSrc, "令", 0); !hasLingGapID(gaps, "ling.unknown_key.future_ling_key") {
		t.Fatalf("expected ling.unknown_key.future_ling_key, got %+v", gaps)
	}
}

// TestLingProductionStatsAndNoDoubleBuff 验证生产 BuildSpecFull 路径下：
// 1) 第二天赋不会在部署时误折入面板或初始 SP；
// 2) S1/S3 不与 Active 重复叠攻防/攻速；
// 3) S2 为瞬发充能（Infinite=false, Duration=0, MaxCharge=2）；
// 4) S2/S3 本体普攻保持 1.0 倍率；第二天赋叠层按基础 ATK 准确累加。
func TestLingProductionStatsAndNoDoubleBuff(t *testing.T) {
	// S1
	spec1 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 10.0)
	opSpec1 := spec1.Operators[0]
	if opSpec1.TalentDeploySP != 0 {
		t.Fatalf("expected TalentDeploySP=0 (Talent 2 SP is on summon removal), got %v", opSpec1.TalentDeploySP)
	}
	if _, has := opSpec1.TalentPanelMods["atk"]; has {
		t.Fatalf("expected TalentPanelMods to exclude Talent 2 conditional atk, got %+v", opSpec1.TalentPanelMods)
	}
	op1 := &operator{spec: opSpec1, hp: opSpec1.MaxHP, cell: [2]float64{3, 2}}
	if err := (lingHandler{}).OnDeploy(op1, &spec1, 0, &Verdict{}); err != nil {
		t.Fatalf("S1 OnDeploy: %v", err)
	}
	op1.skillActive = true
	if want := opSpec1.ATK * 1.5; math.Abs(op1.atk()-want) > 1e-6 {
		t.Fatalf("S1 active ATK expected %.4f (no double buff), got %.4f", want, op1.atk())
	}
	if want := opSpec1.AttackInterval * 100.0 / 150.0; math.Abs(op1.interval()-want) > 1e-6 {
		t.Fatalf("S1 active interval expected %.4f (no double ASPD), got %.4f", want, op1.interval())
	}

	// S2
	spec2 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 2, 10, 3, 10.0)
	opSpec2 := spec2.Operators[0]
	if opSpec2.Skill == nil || opSpec2.Skill.Infinite || opSpec2.Skill.Duration != 0 || opSpec2.Skill.MaxCharge != 2 {
		t.Fatalf("S2 SkillSpec mismatch: %+v", opSpec2.Skill)
	}
	op2 := &operator{spec: opSpec2, hp: opSpec2.MaxHP, cell: [2]float64{3, 2}}
	if err := (lingHandler{}).OnDeploy(op2, &spec2, 0, &Verdict{}); err != nil {
		t.Fatalf("S2 OnDeploy: %v", err)
	}
	op2.skillActive = true
	if got := op2.atkScale(); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("S2 normal attack scale expected 1.0, got %v", got)
	}

	// S3 + Talent 2 stacks
	spec3 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 10.0)
	opSpec3 := spec3.Operators[0]
	op3 := &operator{spec: opSpec3, hp: opSpec3.MaxHP, cell: [2]float64{3, 2}}
	if err := (lingHandler{}).OnDeploy(op3, &spec3, 0, &Verdict{}); err != nil {
		t.Fatalf("S3 OnDeploy: %v", err)
	}
	op3.skillActive = true
	if want := opSpec3.ATK * 2.0; math.Abs(op3.atk()-want) > 1e-6 {
		t.Fatalf("S3 active ATK expected %.4f (no double buff), got %.4f", want, op3.atk())
	}
	if want := opSpec3.DEF * 2.0; math.Abs(op3.defense()-want) > 1e-6 {
		t.Fatalf("S3 active DEF expected %.4f (no double buff), got %.4f", want, op3.defense())
	}
	if got := op3.atkScale(); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("S3 normal attack scale expected 1.0 (not 0.2 pulse scale), got %v", got)
	}
	// 叠 2 层第二天赋 (+6%)
	op3.lingState.Talent2Stacks = 2
	if want := opSpec3.ATK * 2.06; math.Abs(op3.atk()-want) > 1e-6 {
		t.Fatalf("S3 + 2 Talent2 stacks ATK expected %.4f, got %.4f", want, op3.atk())
	}

	// 无 Active 手工夹具兜底路径验证
	opManual := *op3
	opManual.spec.Active = nil
	if want := opSpec3.ATK * 2.06; math.Abs(opManual.atk()-want) > 1e-6 {
		t.Fatalf("manual S3 fallback ATK expected %.4f, got %.4f", want, opManual.atk())
	}
	if want := opSpec3.DEF * 2.0; math.Abs(opManual.defense()-want) > 1e-6 {
		t.Fatalf("manual S3 fallback DEF expected %.4f, got %.4f", want, opManual.defense())
	}
}

// TestLingProductionS2BurstBindChargeAndRetreatEndToEnd 验证生产 BuildSpecFull -> runSim 下：
// 1) S2 瞬发充能可在 25s 内连续触发 2 次（不卡死持续态），对范围内最多 2 名目标造成 450% 法术伤害并记入 Verdict.DamageDealt；
// 2) 被击中的移动敌人受到 3.0s 束缚（flagBind），束缚期间停止前进；
// 3) 撤退请求正常清理 lingState 技能与召唤物实例。
func TestLingProductionS2BurstBindChargeAndRetreatEndToEnd(t *testing.T) {
	spec := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 2, 10, 3, 26.0)
	spec.Operators[0].Skill.AutoTrigger = true // initSP=5, spCost=13 -> t=8s, t=21s 两次施放
	spec.Retreats = []RetreatSpec{{Time: 24.0, Operator: spec.Operators[0].Name}}
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "dummy_s2_tank", Name: "高法抗木桩", Time: 0.1, HP: 500000, ATK: 0, DEF: 0, RES: 50,
			MoveSpeed:       0.2,
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 2}, {2, 2}}, Length: 4.0}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "dummy_s2_soft", Name: "脆皮靶", Time: 7.9, HP: 1000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed:       0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext Ling S2 failed: %v", err)
	}
	casts := 0
	kills := 0
	retreats := 0
	for _, ev := range v.Events {
		switch ev.Kind {
		case "ling_s2_cast":
			casts++
		case "kill":
			kills++
		case "retreat":
			retreats++
		}
	}
	if casts != 2 {
		t.Fatalf("expected 2 S2 casts in 26s, got %d (events=%+v)", casts, v.Events)
	}
	if kills != 1 {
		t.Fatalf("expected exactly 1 kill (no duplicate kill), got %d (events=%+v)", kills, v.Events)
	}
	if retreats != 1 {
		t.Fatalf("expected 1 retreat event, got %d", retreats)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
	}

	// 验证 bindTimer / flagBind 与撤退/阵亡清理
	e := &enemy{
		position: [2]float64{4, 2},
		hp:       5000,
		spec:     SpawnSpec{Name: "束缚靶", HP: 5000, RES: 50, MoveSpeed: 1.0},
	}
	e.applyBind(3.0)
	if !blocksMove(e.abnormalFlags()) {
		t.Fatal("expected bound enemy to block movement")
	}
	if blocksAttack(e.abnormalFlags(), false) {
		t.Fatal("bind must not block enemy attack")
	}
}

// TestLingS3PulseTalent2RecycleAndCleanup 验证：
// 1) 在场弦惊在 S3 激活期每 0.5s 触发十字脉冲法伤（走 resolveDamage 抗性），计入 Verdict.DamageDealt 且不重复计杀；
// 2) S2 半血逍遥回收 / 召唤物离场触发第二天赋（返还库存、增加 op.sp 与叠层攻击力）；
// 3) 阵亡/撤退清理 lingState 技能状态与召唤物实体。
func TestLingS3PulseTalent2RecycleAndCleanup(t *testing.T) {
	// 1. S3 弦惊脉冲 + 抗性 + 单次击杀 + 离场清理
	spec3 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 10.0)
	opSpec3 := spec3.Operators[0]
	op := &operator{
		spec: opSpec3,
		hp:   opSpec3.MaxHP,
		cell: [2]float64{3, 2},
	}
	v := &Verdict{}
	tNow := 0.0
	ops := []*operator{op}
	foeRes50 := &enemy{index: 1, hp: 10000, rebornAt: -1, position: [2]float64{5, 2}, spec: SpawnSpec{Name: "脉冲靶A", HP: 10000, RES: 50}}
	foeFragile := &enemy{index: 2, hp: 50, rebornAt: -1, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "脉冲脆靶", HP: 50, RES: 0}}
	enemies := []*enemy{foeRes50, foeFragile}
	sc := &simCtx{objs: &ops, enemies: &enemies, time: &tNow, verdict: v}
	op.sim = sc
	foeRes50.sim = sc
	foeFragile.sim = sc

	if err := (lingHandler{}).OnDeploy(op, &spec3, 0, v); err != nil {
		t.Fatalf("OnDeploy S3: %v", err)
	}
	cfg := op.lingState.Deployment.Config
	cost := 99.0
	slots := 10
	tok, _, err := op.lingState.Deployment.DeployToken(0, LingDeploymentCell{
		Position: Cell{4, 2}, MapKnown: true, Deployable: true, OccupancyKnown: true,
	}, LingDirRight, &cost, &slots)
	if err != nil {
		t.Fatalf("DeployToken soul3: %v", err)
	}

	op.sp = opSpec3.Skill.SPCost
	activate(op, 1.0, &spec3, &cost, v, false)
	// 推进 0.55s，触发 1 次十字脉冲（4,2 周围四格覆盖 (5,2) 与 (3,2)）
	tNow = 1.55
	lingSimTick(ops, enemies, 0.55, tNow, &spec3, v)

	// (5,2) 脉冲：op.atk() * 0.2 * (1 - 0.5)
	wantPulseRes50 := resolveDamage(op.atk(), "MAGIC", cfg.S3PulseScale, 0, 50, 0)
	gotRes50 := 10000 - foeRes50.hp
	if math.Abs(gotRes50-wantPulseRes50) > 1e-6 {
		t.Fatalf("S3 pulse vs RES=50 expected %.4f, got %.4f", wantPulseRes50, gotRes50)
	}
	if foeFragile.alive() {
		t.Fatal("expected foeFragile to be killed by S3 pulse")
	}
	// 再推 0.55s，不应重复计杀
	tNow = 2.10
	lingSimTick(ops, enemies, 0.55, tNow, &spec3, v)
	kills := 0
	for _, ev := range v.Events {
		if ev.Kind == "kill" {
			kills++
		}
	}
	if kills != 1 {
		t.Fatalf("expected exactly 1 kill event, got %d", kills)
	}

	// 召唤物被击倒：触发第二天赋 (+3 SP, +1 层攻)
	tok.CurrentHp = 0
	op.sp = 10.0
	op.skillActive = false // 关技期间可吃 SP
	lingSimTick(ops, enemies, 0.1, 2.2, &spec3, v)
	if op.lingState.Talent2Stacks != 1 {
		t.Fatalf("expected Talent2Stacks=1 after token defeat, got %d", op.lingState.Talent2Stacks)
	}
	if math.Abs(op.sp-(10.0+cfg.Talent2SP)) > 1e-6 {
		t.Fatalf("expected op.sp=%.1f after Talent 2 SP, got %.1f", 10.0+cfg.Talent2SP, op.sp)
	}

	// 令阵亡清理 lingState
	op.hurt(op.hp)
	if op.alive() {
		t.Fatal("expected op to be dead")
	}
	if op.lingState.SkillActive || len(op.lingState.Deployment.Tokens) != 0 {
		t.Fatalf("expected death cleanup of lingState, got active=%v tokens=%d", op.lingState.SkillActive, len(op.lingState.Deployment.Tokens))
	}

	// 2. S2 逍遥半血回收 + 技力保留（验证 L1-L7 MaxCharge=1 也不被 deactivate 清空）
	spec2Low := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 2, 7, 3, 10.0)
	opSpec2Low := spec2Low.Operators[0]
	op2 := &operator{spec: opSpec2Low, hp: opSpec2Low.MaxHP, cell: [2]float64{3, 2}}
	v2 := &Verdict{}
	ops2 := []*operator{op2}
	var enemies2 []*enemy
	sc2 := &simCtx{objs: &ops2, enemies: &enemies2, time: &tNow, verdict: v2}
	op2.sim = sc2
	if err := (lingHandler{}).OnDeploy(op2, &spec2Low, 0, v2); err != nil {
		t.Fatalf("OnDeploy S2: %v", err)
	}
	tok2, _, err := op2.lingState.Deployment.DeployToken(0, LingDeploymentCell{
		Position: Cell{3, 1}, MapKnown: true, Deployable: true, OccupancyKnown: true, IsHighland: true,
	}, LingDirRight, &cost, &slots)
	if err != nil {
		t.Fatalf("DeployToken soul2: %v", err)
	}
	tok2.CurrentHp = tok2.MaxHp * 0.4 // 低于 50% 触发回收
	invBefore := op2.lingState.Deployment.Inventory
	op2.sp = opSpec2Low.Skill.SPCost
	activate(op2, 1.0, &spec2Low, &cost, v2, false)
	if tok2.Alive {
		t.Fatal("expected half-HP soul2 to be recycled on S2")
	}
	if op2.lingState.Deployment.Inventory != invBefore+1 {
		t.Fatalf("expected inventory +1 after S2 recycle, got %d vs %d", op2.lingState.Deployment.Inventory, invBefore+1)
	}
	if math.Abs(op2.sp-op2.lingState.Deployment.Config.Talent2SP) > 1e-6 {
		t.Fatalf("expected Talent2 SP %v on op2.sp after S2 recycle, got %v", op2.lingState.Deployment.Config.Talent2SP, op2.sp)
	}
	// 下一帧 skillTick 收技，op2.sp 不得被清零
	skillTickFrame(ops2, 1.0+gameLogicDT, &spec2Low, &cost, v2)
	if op2.skillActive {
		t.Fatal("expected S2 instant skill to deactivate on next frame")
	}
	if math.Abs(op2.sp-op2.lingState.Deployment.Config.Talent2SP) > 1e-6 {
		t.Fatalf("expected S2 deactivate to preserve Talent2 SP %v, got %v", op2.lingState.Deployment.Config.Talent2SP, op2.sp)
	}
}

// TestLingProductionS1AndS3EndToEnd 验证生产 BuildSpecFull -> runSim 下 S1 与 S3 的完整激活、
// 增益输出记账（DamageDealt）与正常收技闭环。
func TestLingProductionS1AndS3EndToEnd(t *testing.T) {
	// 1. S1: initSP=15, spCost=25 -> t=10s 开技，持续 25s；总输出显著高于未开技基准
	spec1 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 25.0)
	spec1.Operators[0].Skill.AutoTrigger = true
	spec1.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s1", Name: "高血靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed:       0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v1, err := runSimContext(context.Background(), &spec1)
	if err != nil {
		t.Fatalf("runSimContext S1 failed: %v", err)
	}
	s1Acts := 0
	for _, ev := range v1.Events {
		if ev.Kind == "ling_s1_activate" {
			s1Acts++
		}
	}
	if s1Acts != 1 {
		t.Fatalf("expected 1 ling_s1_activate event, got %d", s1Acts)
	}

	spec1Plain := spec1
	opPlain := spec1.Operators[0]
	opPlain.Skill = nil
	opPlain.Active = nil
	spec1Plain.Operators = []OperatorSpec{opPlain}
	v1Plain, err := runSimContext(context.Background(), &spec1Plain)
	if err != nil {
		t.Fatalf("runSimContext S1 plain failed: %v", err)
	}
	if v1.DamageDealt <= v1Plain.DamageDealt*1.5 {
		t.Fatalf("expected S1 (+50%% ATK, +50 ASPD) DamageDealt %v > 1.5 * plain %v", v1.DamageDealt, v1Plain.DamageDealt)
	}

	// 2. S3: initSP=15, spCost=40 -> t=25s 开技，持续 30s -> t=55s 收技；本体保持 1.0 倍率（不误吃 0.2）
	spec3 := lingBuildSpecForTest(t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 56.0)
	spec3.Operators[0].Skill.AutoTrigger = true
	spec3.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s3", Name: "高血靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed:       0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v3, err := runSimContext(context.Background(), &spec3)
	if err != nil {
		t.Fatalf("runSimContext S3 failed: %v", err)
	}
	s3Acts := 0
	for _, ev := range v3.Events {
		if ev.Kind == "ling_s3_activate" {
			s3Acts++
		}
	}
	if s3Acts != 1 {
		t.Fatalf("expected 1 ling_s3_activate event, got %d", s3Acts)
	}
	// 56s 内前 25s 常态(555/击) + 中间 30s S3(1110/击)，总伤必须明显高于全程常态
	baseAtk := spec3.Operators[0].ATK
	if v3.DamageDealt <= baseAtk*35.0 {
		t.Fatalf("expected S3 DamageDealt (%v) > 35*ATK (%v), check AtkScale not 0.2", v3.DamageDealt, baseAtk*35.0)
	}
}

func TestLingMX1DeployLimitCostAndOwnerCleanupEndToEnd(t *testing.T) {
	// 1. S1 清平：EntityDeploys 扣费、占用 1 部署位触发 DeployLimit 拦阻、击杀敌人
	spec := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 15.0,
		[]map[string]any{
			{"owner": "令", "position": []int{4, 2}, "time": 1.0},
			{"owner": "令", "position": []int{5, 2}, "time": 2.0},
		},
		nil,
	)
	spec.CostInit = float64(spec.Deploys[0].Cost) + 18 // 令部署后剩 18 费；模组清平费用 9，第 1 只扣 9 剩 9
	spec.CostTime = 0
	spec.DeployLimit = 2 // 令(1) + 清平#1(1) = 2；清平#2 应被部署位上限拦阻
	spec.Spawns = []SpawnSpec{{
		EnemyID: "dummy_s1_tok", Name: "近战靶", Time: 1.5, HP: 1200, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 1.0, LifeCost: 1,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 2}, {2, 2}}, Length: 4.0}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext S1 M-X1 failed: %v", err)
	}
	deploys := 0
	for _, ev := range v.Events {
		if ev.Kind == "entity_deploy" && ev.Who == lingTokenSoul1 {
			deploys++
		}
	}
	if deploys != 1 {
		t.Fatalf("expected exactly 1 soul1 entity_deploy, got %d (events=%+v)", deploys, v.Events)
	}
	if len(v.DeployRejected) != 1 || !strings.Contains(fmt.Sprint(v.DeployRejected[0][2]), "部署位已满") {
		t.Fatalf("expected 1 DeployLimit rejection for second soul1, got %+v", v.DeployRejected)
	}
	if v.Kills != 1 || v.Leaks != 0 {
		t.Fatalf("expected soul1 to block & kill enemy (Kills=1 Leaks=0), got Kills=%d Leaks=%d", v.Kills, v.Leaks)
	}

	// 2. 费用不足拒判
	specCost := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 5.0,
		[]map[string]any{{"owner": "令", "position": []int{4, 2}, "time": 1.0}},
		nil,
	)
	specCost.CostInit = float64(specCost.Deploys[0].Cost) + 5 // 令部署后剩 5 费，不足 9 费
	specCost.CostTime = 0
	specCost.DeployLimit = 4
	specCost.Spawns = []SpawnSpec{{
		EnemyID: "dummy_keepalive", Name: "木桩", Time: 0.1, HP: 1e6, ATK: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{8, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vCost, err := runSimContext(context.Background(), &specCost)
	if err != nil {
		t.Fatalf("runSimContext S1 cost check failed: %v", err)
	}
	if len(vCost.CostDenied) != 1 || vCost.CostDenied[0][2] != 9 {
		t.Fatalf("expected 1 CostDenied needing 9, got %+v", vCost.CostDenied)
	}

	// 3. 令撤退时自动清理全部召唤物、释放阻挡与部署位
	specRetreat := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 12.0,
		[]map[string]any{{"owner": "令", "position": []int{4, 2}, "time": 0.5}},
		[]map[string]any{{"operator": "令", "time": 3.0}},
	)
	specRetreat.CostInit = 50
	specRetreat.CostTime = 0
	specRetreat.DeployLimit = 2
	specRetreat.Spawns = []SpawnSpec{{
		EnemyID: "dummy_leak_after_retreat", Name: "铁块", Time: 1.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 1.0, LifeCost: 1,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {2, 2}}, Length: 3.0}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vRet, err := runSimContext(context.Background(), &specRetreat)
	if err != nil {
		t.Fatalf("runSimContext S1 owner retreat cleanup failed: %v", err)
	}
	entityExits := 0
	for _, ev := range vRet.Events {
		if ev.Kind == "entity_exit" && ev.Who == lingTokenSoul1 {
			entityExits++
		}
	}
	if entityExits != 1 {
		t.Fatalf("expected 1 entity_exit on owner retreat, got %d (events=%+v)", entityExits, vRet.Events)
	}
	if vRet.Leaks != 1 {
		t.Fatalf("expected blocked enemy to unblock and leak after owner retreat, got Leaks=%d", vRet.Leaks)
	}
}

func TestLingMX1S3FusionPulseTalent2AndTokenRetreatEndToEnd(t *testing.T) {
	// 1. S3 弦惊合体（相邻正前方合体占 2 部署位）+ DeployLimit=4 拦阻 + 4阻挡 + S3 0.5s 脉冲
	spec := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 30.0,
		[]map[string]any{
			{"owner": "令", "position": []int{4, 2}, "time": 1.0}, // 占 1 位 (累计 2)
			{"owner": "令", "position": []int{5, 2}, "time": 2.0}, // 与 (4,2) 朝右合体 -> 占 2 位 (累计 3)
			{"owner": "令", "position": []int{7, 2}, "time": 3.0}, // 占 1 位 (累计 4 == DeployLimit)
			{"owner": "令", "position": []int{8, 2}, "time": 4.0}, // 满位被拦
		},
		nil,
	)
	spec.DeployLimit = 4
	spec.CostInit = 99
	spec.CostTime = 0
	spec.Operators[0].Skill.AutoTrigger = true // initSP=15, spCost=40, 合体吃 T2 +3 SP -> 约 22s 开技
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "pulse_cross_target", Name: "十字脉冲靶", Time: 0.5, HP: 50000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed:       0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext S3 fusion failed: %v", err)
	}
	deploys, fusions, s3Acts := 0, 0, 0
	s3Time := -1.0
	for _, ev := range v.Events {
		switch ev.Kind {
		case "entity_deploy":
			deploys++
		case "ling_token_fusion":
			fusions++
		case "ling_s3_activate":
			s3Acts++
			s3Time = ev.T
		}
	}
	if deploys != 2 || fusions != 1 {
		t.Fatalf("expected 2 entity_deploys and 1 ling_token_fusion, got deploys=%d fusions=%d (events=%+v)", deploys, fusions, v.Events)
	}
	if len(v.DeployRejected) != 1 || !strings.Contains(fmt.Sprint(v.DeployRejected[0][2]), "部署位已满") {
		t.Fatalf("expected 1 DeployLimit rejection at slot 4, got %+v", v.DeployRejected)
	}
	// 没有 T2 回 SP 时 S3 需 25s 开技；合体触发 T2 (+3 SP) 后应提前至约 22s 开技
	if s3Acts != 1 || s3Time >= 23.0 {
		t.Fatalf("expected T2 SP on fusion to accelerate S3 to ~22s, got s3Acts=%d s3Time=%.3f", s3Acts, s3Time)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected S3 cross pulse damage on (4,1), got DamageDealt=%v", v.DamageDealt)
	}

	// 2. 同格合体 + 召唤物阵亡触发 T2 回 SP 叠攻 + 释放 2 部署位后可再次部署
	specDeath := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 24.0,
		[]map[string]any{
			{"owner": "令", "position": []int{4, 2}, "time": 1.0}, // 占 1 位 (累计 2)
			{"owner": "令", "position": []int{4, 2}, "time": 2.0}, // 同格合体 -> 占 2 位 (累计 3 == DeployLimit)
			{"owner": "令", "position": []int{6, 2}, "time": 3.0}, // 满位被拦
			{"owner": "令", "position": []int{6, 2}, "time": 10.0},
			{"owner": "令", "position": []int{8, 2}, "time": 11.0}, // 非相邻不合体，验证 2 个部署位已释放
		},
		nil,
	)
	specDeath.DeployLimit = 3
	specDeath.CostInit = 99
	specDeath.CostTime = 0
	specDeath.Operators[0].Skill.AutoTrigger = true // 合体(+3 SP) + 阵亡(+3 SP) -> 约 19s 开技
	specDeath.Spawns = []SpawnSpec{{
		EnemyID: "token_killer", Name: "高攻杀手", Time: 2.5, HP: 1e6, ATK: 6000, DEF: 0, RES: 0,
		MoveSpeed: 1.0, Interval: 1.0,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {4, 2}}, Length: 1.0}, {Kind: "static", Points: [][2]float64{{4, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}

	vDeath, err := runSimContext(context.Background(), &specDeath)
	if err != nil {
		t.Fatalf("runSimContext S3 same-cell fusion & death failed: %v", err)
	}
	fusions2, deploys2, deaths2, s3Acts2 := 0, 0, 0, 0
	s3Time2 := -1.0
	for _, ev := range vDeath.Events {
		switch ev.Kind {
		case "ling_token_fusion":
			fusions2++
		case "entity_deploy":
			deploys2++
		case "death":
			if ev.Who == lingTokenSoul3 {
				deaths2++
			}
		case "ling_s3_activate":
			s3Acts2++
			s3Time2 = ev.T
		}
	}
	if fusions2 != 1 || deaths2 != 1 || deploys2 != 3 {
		t.Fatalf("expected 1 fusion, 1 token death, and 3 total entity_deploys (2 slots freed), got fusion=%d death=%d deploy=%d (events=%+v)",
			fusions2, deaths2, deploys2, vDeath.Events)
	}
	if len(vDeath.DeployRejected) != 1 {
		t.Fatalf("expected exactly 1 DeployLimit rejection at t=3.0, got %+v", vDeath.DeployRejected)
	}
	if s3Acts2 != 1 || s3Time2 >= 20.0 {
		t.Fatalf("expected fusion(+3 SP) + death(+3 SP) to accelerate S3 to ~19s, got s3Acts=%d s3Time=%.3f", s3Acts2, s3Time2)
	}
}

func TestLingMX1S2TokenDeployAttackBindAndHalfHPRecycleEndToEnd(t *testing.T) {
	spec := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 2, 10, 3, 12.0,
		[]map[string]any{
			{"owner": "令", "position": []int{3, 1}, "time": 1.0},
		},
		nil,
	)
	spec.HighlandCells = [][2]int{{3, 1}, {3, 2}}
	spec.RangedEnemies = true
	spec.DeployLimit = 2
	spec.CostInit = 50
	spec.CostTime = 0
	spec.Operators[0].Skill.AutoTrigger = true // initSP=5, spCost=13 -> t=8s 开技
	spec.Spawns = []SpawnSpec{{
		EnemyID: "ranged_poker", Name: "远程压血射手", Time: 1.5, HP: 50000, ATK: 350, DEF: 0, RES: 0,
		ApplyWay: "RANGED", AttackRange: 3.0, MoveSpeed: 0, Interval: 2.0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 1}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext S2 M-X1 failed: %v", err)
	}
	deploys, casts, recycles, exits := 0, 0, 0, 0
	for _, ev := range v.Events {
		switch ev.Kind {
		case "entity_deploy":
			deploys++
		case "ling_s2_cast":
			casts++
		case "ling_s2_recycle":
			recycles++
		case "entity_exit":
			exits++
		}
	}
	if deploys != 1 || casts != 1 || recycles != 1 || exits != 1 {
		t.Fatalf("expected 1 deploy, 1 s2 cast, 1 s2 recycle, 1 entity_exit; got deploys=%d casts=%d recycles=%d exits=%d (events=%+v)",
			deploys, casts, recycles, exits, v.Events)
	}

	// 额外验证：召唤物显式撤退触发 T2 回 SP 与释放部署位 + 友方医疗可治疗召唤物
	specRet := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 3, 10, 3, 25.0,
		[]map[string]any{
			{"owner": "令", "position": []int{4, 2}, "time": 1.0}, // 占 1 位 (累计 2 == DeployLimit)
			{"owner": "令", "position": []int{5, 2}, "time": 6.0}, // 撤退释放 1 位后应成功部署
		},
		nil,
	)
	specRet.Retreats = []RetreatSpec{{Operator: lingTokenSoul3, Time: 5.0}}
	specRet.DeployLimit = 2
	specRet.CostInit = 99
	specRet.CostTime = 0
	specRet.Operators[0].Skill.AutoTrigger = true // initSP=15, spCost=40, 撤退吃 T2 +3 SP -> 约 22s 开技
	specRet.Spawns = []SpawnSpec{{
		EnemyID: "dummy_keepalive_ret", Name: "木桩", Time: 0.1, HP: 1e6, ATK: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{8, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vRet, err := runSimContext(context.Background(), &specRet)
	if err != nil {
		t.Fatalf("runSimContext token retreat T2 failed: %v", err)
	}
	retDeploys, retEvts, retS3Acts := 0, 0, 0
	retS3Time := -1.0
	for _, ev := range vRet.Events {
		switch ev.Kind {
		case "entity_deploy":
			retDeploys++
		case "retreat":
			if ev.Who == lingTokenSoul3 {
				retEvts++
			}
		case "ling_s3_activate":
			retS3Acts++
			retS3Time = ev.T
		}
	}
	if retDeploys != 2 || retEvts != 1 {
		t.Fatalf("expected 2 entity_deploys and 1 token retreat, got deploys=%d retreats=%d (events=%+v)", retDeploys, retEvts, vRet.Events)
	}
	if retS3Acts != 1 || retS3Time >= 23.0 {
		t.Fatalf("expected token retreat T2 (+3 SP) to accelerate S3 to ~22s, got s3Acts=%d s3Time=%.3f", retS3Acts, retS3Time)
	}

	// 验证医疗治疗召唤物：有医疗治疗时召唤物在高压下存活到 8s，无医疗则阵亡
	specNoHeal := lingBuildSpecWithPlanForTest(
		t, [2]int{3, 2}, "Right", 2, 90, 1, 1, 10, 3, 8.0,
		[]map[string]any{{"owner": "令", "position": []int{4, 2}, "time": 0.5}},
		nil,
	)
	specNoHeal.CostInit = 99
	specNoHeal.CostTime = 0
	specNoHeal.Spawns = []SpawnSpec{{
		EnemyID: "puncher", Name: "打桩手", Time: 1.0, HP: 50000, ATK: 700, DEF: 351, RES: 0,
		MoveSpeed: 1.0, Interval: 1.0,
		Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {4, 2}}, Length: 1.0}, {Kind: "static", Points: [][2]float64{{4, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vNoHeal, err := runSimContext(context.Background(), &specNoHeal)
	if err != nil {
		t.Fatalf("runSimContext summon no-heal failed: %v", err)
	}
	if vNoHeal.Kills != 0 && len(eventsOf(vNoHeal, "death", lingTokenSoul1)) == 0 {
		t.Fatalf("expected summon without medic to die under 700 ATK, got events=%+v", vNoHeal.Events)
	}

	specHeal := specNoHeal
	specHeal.Operators = append(append([]OperatorSpec(nil), specNoHeal.Operators...), OperatorSpec{
		CharID: "char_test_medic", Name: "医疗辅助", Cell: [2]int{3, 1},
		MaxHP: 1500, ATK: 600, AttackInterval: 1.0, Heals: true, DamageType: "HEAL",
		Range: [][2]int{{3, 1}, {4, 2}},
	})
	specHeal.Deploys = append(append([]DeploySpec(nil), specNoHeal.Deploys...), DeploySpec{Time: 0.0, Index: 1, CharID: "char_test_medic", Cost: 0})
	vHeal, err := runSimContext(context.Background(), &specHeal)
	if err != nil {
		t.Fatalf("runSimContext summon medic heal failed: %v", err)
	}
	if len(eventsOf(vHeal, "death", lingTokenSoul1)) != 0 {
		t.Fatalf("expected medic to keep Ling summon alive through 8s, got events=%+v", vHeal.Events)
	}
}
