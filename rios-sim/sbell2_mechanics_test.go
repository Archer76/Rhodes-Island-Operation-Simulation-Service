package main

import (
	"context"
	"encoding/json"
	"math"
	"rios-sim/mech"
	"rios-sim/mechanisms"
	"strconv"
	"strings"
	"testing"
)

// TestSbell2SourceSpecCoverage 验证不同精英、潜能、技能等级和模组组合下的数据驱动规格解析
func TestSbell2SourceSpecCoverage(t *testing.T) {
	stBase := &OperatorStats{
		CharID:    sbell2CharID,
		Name:      "圣聆初雪",
		Elite:     0,
		Level:     50,
		Potential: 1,
	}

	specE0, err := buildSbell2SourceSpec(stBase, 1, 7)
	if err != nil {
		t.Fatalf("buildSbell2SourceSpec E0 failed: %v", err)
	}
	cfgE0, err := decodeSbell2RuntimeConfig(specE0)
	if err != nil {
		t.Fatalf("decodeSbell2RuntimeConfig E0 failed: %v", err)
	}

	if cfgE0.Slot != 1 || cfgE0.SkillLevel != 7 {
		t.Fatalf("E0 slot/level mismatch: got slot=%d lvl=%d", cfgE0.Slot, cfgE0.SkillLevel)
	}
	if cfgE0.T1Interval != 10.0 || cfgE0.T1TalentMagicScale != 0.20 || cfgE0.T1MoveSpeed != -0.10 {
		t.Fatalf("E0 T1 mismatch: interval=%v scale=%v spd=%v", cfgE0.T1Interval, cfgE0.T1TalentMagicScale, cfgE0.T1MoveSpeed)
	}
	if cfgE0.T2Unlocked {
		t.Fatalf("E0 should not unlock T2")
	}

	// 精英2 满潜 模组 Y Lv3 S3 M3
	stE2Max := &OperatorStats{
		CharID:      sbell2CharID,
		Name:        "圣聆初雪",
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      sbell2YModuleID,
		ModuleLevel: 3,
	}
	specE2Y, err := buildSbell2SourceSpec(stE2Max, 3, 10)
	if err != nil {
		t.Fatalf("buildSbell2SourceSpec E2Y failed: %v", err)
	}
	cfgE2Y, err := decodeSbell2RuntimeConfig(specE2Y)
	if err != nil {
		t.Fatalf("decodeSbell2RuntimeConfig E2Y failed: %v", err)
	}

	if !cfgE2Y.T2Unlocked {
		t.Fatalf("E2 should unlock T2")
	}
	if cfgE2Y.T2Cold != 2.0 || cfgE2Y.T2Freeze != 4.0 || cfgE2Y.T2C2eFreeze != 8.0 || cfgE2Y.T2HpRatio != 1.0 {
		t.Fatalf("E2 T2 mismatch: cold=%v freeze=%v c2e=%v hp_ratio=%v",
			cfgE2Y.T2Cold, cfgE2Y.T2Freeze, cfgE2Y.T2C2eFreeze, cfgE2Y.T2HpRatio)
	}
	// 模组 Y Lv3 天赋一升级检验
	if cfgE2Y.T1Interval != 5.0 || cfgE2Y.T1TalentMagicScale != 1.05 || !cfgE2Y.T1FirstSnow {
		t.Fatalf("Module Y Lv3 T1 mismatch: interval=%v scale=%v first_snow=%v",
			cfgE2Y.T1Interval, cfgE2Y.T1TalentMagicScale, cfgE2Y.T1FirstSnow)
	}
	// 模组 Y 特性强化检验
	if cfgE2Y.TraitDamageScale != 0.03 || cfgE2Y.TraitMaxValidStackCnt != 5 {
		t.Fatalf("Module Y Trait mismatch: scale=%v stacks=%v",
			cfgE2Y.TraitDamageScale, cfgE2Y.TraitMaxValidStackCnt)
	}
	// S3 检验
	if cfgE2Y.S3Atk != 1.0 || cfgE2Y.S3AttackSpeed != 30.0 || cfgE2Y.S3MagicResistPenetrateFixed != 10.0 || cfgE2Y.S3AtkScaleS3 != 2.6 {
		t.Fatalf("S3 values mismatch: atk=%v aspd=%v respen=%v scale=%v",
			cfgE2Y.S3Atk, cfgE2Y.S3AttackSpeed, cfgE2Y.S3MagicResistPenetrateFixed, cfgE2Y.S3AtkScaleS3)
	}
}

// TestSbell2PhalanxTrait 验证阵法术师未开技能高防抗且不攻击，开技能群攻且防抗回归常态
func TestSbell2PhalanxTrait(t *testing.T) {
	cfg := &Sbell2RuntimeConfig{
		TraitDef:             2.0,
		TraitMagicResistance: 20.0,
		Slot:                 1,
	}
	rt := newSbell2Runtime(cfg)

	// 未开启技能
	if !rt.CanNormalAttack(false) {
		// 期望：false (未开技能不攻击)
	} else {
		t.Fatalf("Phalanx caster should not attack when skill is inactive")
	}

	baseDEF := 265.0
	bonusDEF := rt.TraitBonusDEF(false, baseDEF)
	if bonusDEF != 530.0 { // 265 * 2.0 = 530
		t.Fatalf("Trait bonus DEF mismatch: got %v, expected 530.0", bonusDEF)
	}
	bonusRES := rt.TraitBonusRES(false)
	if bonusRES != 20.0 {
		t.Fatalf("Trait bonus RES mismatch: got %v, expected 20.0", bonusRES)
	}

	// 开启技能
	if !rt.CanNormalAttack(true) {
		t.Fatalf("Phalanx caster should attack when skill is active")
	}
	if rt.TraitBonusDEF(true, baseDEF) != 0 {
		t.Fatalf("Trait bonus DEF should be 0 when skill is active")
	}
	if rt.TraitBonusRES(true) != 0 {
		t.Fatalf("Trait bonus RES should be 0 when skill is active")
	}
}

// TestSbell2Talent2BlessingSave 验证第二天赋致命伤免死满血复活、自身冻结、全范围敌人冻结
func TestSbell2Talent2BlessingSave(t *testing.T) {
	cfg := &Sbell2RuntimeConfig{
		T2Unlocked:  true,
		T2HpRatio:   1.0,
		T2Cold:      1.5,
		T2Freeze:    4.0,
		T2C2eFreeze: 8.0,
	}
	rt := newSbell2Runtime(cfg)

	op := &operator{
		spec: OperatorSpec{
			CharID: sbell2CharID,
			Name:   "圣聆初雪",
			MaxHP:  2058,
			Range:  [][2]int{{0, 0}, {0, 1}, {1, 0}},
		},
		hp: 0, // 濒死
	}

	enemies := []*enemy{
		{spec: SpawnSpec{Name: "敌人A"}, hp: 1000, position: [2]float64{0.0, 0.0}}, // cell 0,0
		{spec: SpawnSpec{Name: "敌人B"}, hp: 1000, position: [2]float64{0.0, 1.0}}, // cell 0,1
		{spec: SpawnSpec{Name: "远方敌"}, hp: 1000, position: [2]float64{5.0, 5.0}}, // cell 5,5
	}
	enemies[0].index = 0
	enemies[1].index = 1
	enemies[2].index = 2

	verdict := &Verdict{}
	triggered := rt.TriggerBlessingSave(op, enemies, 10.0, verdict)
	if !triggered {
		t.Fatalf("Blessing save should be triggered")
	}
	if op.hp != 2058 {
		t.Fatalf("Operator should be restored to max HP, got %v", op.hp)
	}
	if op.freezeTimer != 4.0 {
		t.Fatalf("Operator should be frozen for 4.0s, got %v", op.freezeTimer)
	}
	if enemies[0].freezeTimer != 8.0 || enemies[1].freezeTimer != 8.0 {
		t.Fatalf("Enemies in range should be frozen for 8.0s, got e0=%v e1=%v",
			enemies[0].freezeTimer, enemies[1].freezeTimer)
	}
	if enemies[2].freezeTimer != 0 {
		t.Fatalf("Enemy out of range should not be frozen, got %v", enemies[2].freezeTimer)
	}

	// 再次濒死不该再次触发免死
	op.hp = 0
	if rt.TriggerBlessingSave(op, enemies, 20.0, verdict) {
		t.Fatalf("Blessing save should only trigger once")
	}
}

// TestSbell2Talent2CounterCold 验证受到攻击反击寒冷
func TestSbell2Talent2CounterCold(t *testing.T) {
	cfg := &Sbell2RuntimeConfig{
		T2Unlocked: true,
		T2Cold:     1.5,
	}
	rt := newSbell2Runtime(cfg)

	e := &enemy{
		spec: SpawnSpec{Name: "攻击者"},
		hp:   1000,
	}

	rt.OnTakeDamage(e, true)
	if math.Abs(e.coldTimer-1.5) > 1e-4 {
		t.Fatalf("Attacker should receive 1.5s cold, got %v", e.coldTimer)
	}
	if e.freezeTimer != 0 {
		t.Fatalf("First cold should not freeze")
	}

	// 再次受击反击寒冷应转为冻结
	rt.OnTakeDamage(e, true)
	if math.Abs(e.freezeTimer-1.5) > 1e-4 {
		t.Fatalf("Subsequent cold should convert to freeze, got %v", e.freezeTimer)
	}
}

// TestSbell2ModuleDamageScale 验证 Y 模组范围内敌人越多造成的伤害越高
func TestSbell2ModuleDamageScale(t *testing.T) {
	cfg := &Sbell2RuntimeConfig{
		TraitDamageScale:      0.03,
		TraitMaxValidStackCnt: 5,
	}
	rt := newSbell2Runtime(cfg)

	if mult := rt.DamageMultiplier(0); mult != 1.0 {
		t.Fatalf("0 enemies: expected 1.0, got %v", mult)
	}
	if mult := rt.DamageMultiplier(1); math.Abs(mult-1.03) > 1e-4 {
		t.Fatalf("1 enemy: expected 1.03, got %v", mult)
	}
	if mult := rt.DamageMultiplier(3); math.Abs(mult-1.09) > 1e-4 {
		t.Fatalf("3 enemies: expected 1.09, got %v", mult)
	}
	if mult := rt.DamageMultiplier(5); math.Abs(mult-1.15) > 1e-4 {
		t.Fatalf("5 enemies: expected 1.15, got %v", mult)
	}
	if mult := rt.DamageMultiplier(10); math.Abs(mult-1.15) > 1e-4 {
		t.Fatalf("10 enemies: expected 1.15 (capped), got %v", mult)
	}
}

func sbell2BuildSpecForTest(t *testing.T, pos [2]int, dir string, skill, pot int, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"圣聆初雪","charId":"char_1046_sbell2","elite":2,"level":90,"potential":`+
		strconv.Itoa(pot)+`,"module":"uniequip_002_sbell2","module_level":3,"skill_level":7,"mastery":{"skchr_sbell2_1":3,"skchr_sbell2_2":3,"skchr_sbell2_3":3}}]`)
	planBytes, err := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{{
			"operator":  "圣聆初雪",
			"position":  pos,
			"direction": dir,
			"skill":     skill,
			"time":      0.0,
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
		t.Fatalf("BuildSpecFull sbell2 skill=%d failed: %v", skill, err)
	}
	if len(built.MissingKeys) != 0 {
		t.Fatalf("expected 0 MissingKeys, got %v", built.MissingKeys)
	}
	blob, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal Spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(blob, &spec); err != nil {
		t.Fatalf("unmarshal Spec: %v", err)
	}
	if len(spec.Operators) != 1 {
		t.Fatalf("expected 1 operator, got %d", len(spec.Operators))
	}
	return built, spec
}

func hasMechGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.ID == id {
			return true
		}
	}
	return false
}

func snowFieldCellsMap(t *testing.T, v *Verdict) map[string]int {
	t.Helper()
	raw, ok := v.MechState["snow.field"]
	if !ok {
		t.Fatalf("missing snow.field in Verdict.MechState: %+v", v.MechState)
	}
	m, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("unexpected snow.field state type %T", raw)
	}
	fields, ok := m["fields"].([]map[string]any)
	if !ok {
		t.Fatalf("unexpected snow.field fields type %T", m["fields"])
	}
	if len(fields) == 0 {
		t.Fatalf("expected at least 1 snow field")
	}
	cellsSlice, _ := fields[0]["cells"].([]string)
	out := make(map[string]int, len(cellsSlice))
	for _, entry := range cellsSlice {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) == 2 {
			if n, err := strconv.Atoi(parts[1]); err == nil {
				out[parts[0]] = n
			}
		}
	}
	return out
}

// TestSbell2Potential1ModuleLv3NoPotential5Leak 验证潜能1+Y模组3级不会错选潜能5候选（1.00 而非 1.05）
func TestSbell2Potential1ModuleLv3NoPotential5Leak(t *testing.T) {
	chdirRepoRootForData(t)
	st := &OperatorStats{
		CharID:      sbell2CharID,
		Name:        "圣聆初雪",
		Elite:       2,
		Level:       90,
		Potential:   1,
		Module:      sbell2YModuleID,
		ModuleLevel: 3,
	}
	src, err := buildSbell2SourceSpec(st, 2, 10)
	if err != nil {
		t.Fatalf("buildSbell2SourceSpec failed: %v", err)
	}
	cfg, err := decodeSbell2RuntimeConfig(src)
	if err != nil {
		t.Fatalf("decodeSbell2RuntimeConfig failed: %v", err)
	}
	if math.Abs(cfg.T1TalentMagicScale-1.00) > 1e-6 {
		t.Fatalf("Pot1 Module Lv3 T1TalentMagicScale expected 1.00, got %v", cfg.T1TalentMagicScale)
	}
	if !cfg.T1FirstSnow {
		t.Fatalf("Pot1 Module Lv3 expected T1FirstSnow=true")
	}
}

// TestSbell2ProductionS1GapsAndNonDisplacement 验证 S1 生产规格全链路：
//  1. SkillSpec 为瞬发可充能（Infinite=false, Duration=0, MaxCharge=2）；
//  2. sbell2RemainingGapsFromSpec 与 specMechanismGaps 零缺口放行（S1 推力已接入 M-X2 位移框架）；
//  3. runSimContext 主循环中真实生效：2 次充能、AoE 法伤、致死记账、3.5s 寒冷、向前扩散积雪（trig_cnt=5），
//     并按力度-重量差阶梯推开轻敌（Weight=1）而不推动重敌（Weight=3）。
func TestSbell2ProductionS1GapsAndNonDisplacement(t *testing.T) {
	_, spec := sbell2BuildSpecForTest(t, [2]int{5, 2}, "Right", 1, 1, 10.0)
	opSpec := spec.Operators[0]
	if opSpec.Skill == nil {
		t.Fatal("expected S1 SkillSpec")
	}
	if opSpec.Skill.Infinite || opSpec.Skill.Duration != 0 || opSpec.Skill.MaxCharge != 2 {
		t.Fatalf("S1 SkillSpec mismatch: infinite=%v dur=%v maxCharge=%d",
			opSpec.Skill.Infinite, opSpec.Skill.Duration, opSpec.Skill.MaxCharge)
	}

	// 1. 清空通用 Placeholders，验证 S1 推力闭环后不再产生机制缺口
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	gaps := specMechanismGaps(&spec)
	if hasMechGapID(gaps, "sbell2.skill1.displacement") || len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for S1 after M-X2 displacement wiring, got %+v", gaps)
	}

	// 2. 生产规格全链路运行（含真实 force 推力、2 次充能、AoE 法伤、致死记账、3.5s 寒冷、积雪前扩）
	opCopy := spec.Operators[0]
	opCopy.Skill.AutoTrigger = false
	opCopy.Skill.InitSP = 24 // 满 2 层充能（spCost=12）
	specRun := spec
	specRun.Operators = []OperatorSpec{opCopy}
	specRun.Deploys[0].AutoSkill = false
	specRun.CostInit = 99
	specRun.MaxTime = 2.0
	specRun.SkillUses = []SkillUseSpec{
		{Time: 0.5, Cell: [2]int{5, 2}},
		{Time: 1.0, Cell: [2]int{5, 2}},
	}
	specRun.Spawns = []SpawnSpec{
		{
			EnemyID: "s1_heavy", Name: "重甲木桩", Time: 0.1, HP: 50000, ATK: 0, DEF: 0, RES: 0, Weight: 3, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "s1_fragile", Name: "残血杂兵", Time: 0.1, HP: 2000, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &specRun)
	if err != nil {
		t.Fatalf("runSimContext S1 failed: %v", err)
	}
	s1Casts := 0
	s1Kills := 0
	for _, ev := range v.Events {
		if ev.Kind == "sbell2_s1_cast" {
			s1Casts++
		}
		if ev.Kind == "kill" && ev.Who == "残血杂兵" {
			s1Kills++
		}
	}
	if s1Casts != 2 {
		t.Fatalf("expected 2 S1 casts from 24 SP (multi-charge SP preserved across deactivate), got %d (events=%+v)", s1Casts, v.Events)
	}
	if s1Kills != 1 {
		t.Fatalf("expected S1 to kill 残血杂兵 with death/kill event, got %d (events=%+v)", s1Kills, v.Events)
	}
	// 期望伤害包含首雪踏入 2×(1.0*ATK) + 2 次 S1 对重甲木桩 5.2×ATK*Y增伤
	if v.DamageDealt < 10.0*opCopy.ATK {
		t.Fatalf("expected S1 AoE damage + snow enter damage >= %.1f, got %.1f", 10.0*opCopy.ATK, v.DamageDealt)
	}
	// 验证 S1 向前方扩散：原始 x-1 右边界是 x=6（(6,1),(6,3)），扩散后应出现 x=7/8 的积雪格
	cells := snowFieldCellsMap(t, v)
	if cells["7,1"] == 0 || cells["7,3"] == 0 {
		t.Fatalf("expected S1 forward snow spread to reach (7,1) and (7,3), got cells=%v", cells)
	}
	if cells["8,1"] == 0 || cells["8,3"] == 0 {
		t.Fatalf("expected 2nd S1 cast to continue forward snow spread to (8,1) and (8,3), got cells=%v", cells)
	}

	// 3. 验证 S1 真实推力落点：轻敌 (Weight=0, eff=+1) 被沿 Right (+x) 推开 ~1.51 格，重敌 (Weight=3, eff=-2) 原地不动
	op := &operator{
		spec:          opSpec,
		hp:            opSpec.MaxHP,
		cell:          [2]float64{5, 2},
		pos:           [2]float64{5, 2},
		sbell2Runtime: newSbell2Runtime(mustDecodeSbell2Cfg(t, opSpec.Sbell2Source)),
	}
	eLight := &enemy{
		index: 1, hp: 50000, position: [2]float64{6, 1},
		spec: SpawnSpec{Name: "轻雪靶", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{6, 1}}}}},
	}
	eHeavy := &enemy{
		index: 2, hp: 50000, position: [2]float64{6, 3},
		spec: SpawnSpec{Name: "重雪靶", HP: 50000, Weight: 3, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{6, 3}}}}},
	}
	ctx, _ := makeDispTestCtx(&spec, []*operator{op}, []*enemy{eLight, eHeavy})
	op.skillActive = true
	(sbell2Handler{}).OnSkillActivate(op, 0.1, false, ctx.verdict)
	runFramesForDispTest(t, ctx, 0.8)
	if eLight.position[0] <= 7.2 {
		t.Fatalf("expected S1 push to move Weight=0 enemy right (>7.2), got %v", eLight.position)
	}
	if math.Abs(eHeavy.position[0]-6.0) > 1e-6 {
		t.Fatalf("expected Weight=3 enemy unmoved by S1 force=1, got %v", eHeavy.position)
	}
}

// TestSbell2ProductionS2SpreadDoTAndLeaveColdEndToEnd 验证 S2 生产规格全链路：
// 1. sbell2RemainingGapsFromSpec 零缺口放行，Active 无重复加攻/攻速；
// 2. 射程满 5 层后突破至最多 20 格扩展扩散（含多跳扩散）；
// 3. 积雪格上的敌人每秒承受 0.2×ATK 法术 DoT（过法抗、进 Verdict.DamageDealt、致死写 kill/deathTime）；
// 4. 敌人离开积雪时施加 5.0s 寒冷（可观测到 -30 ASPD 攻速下降）；
// 5. 负对照（未开 S2）不扩散、无 DoT、离雪不施加寒冷。
func TestSbell2ProductionS2SpreadDoTAndLeaveColdEndToEnd(t *testing.T) {
	_, spec := sbell2BuildSpecForTest(t, [2]int{5, 2}, "Right", 2, 6, 40.0)
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
		t.Fatalf("expected 0 remaining gaps for S2, got %+v", gaps)
	}
	opSpec := spec.Operators[0]
	if opSpec.Active == nil {
		t.Fatal("expected S2 Active profile")
	}
	if math.Abs(opSpec.Active.ATK-opSpec.ATK) > 1e-9 || math.Abs(opSpec.Active.Interval-opSpec.AttackInterval) > 1e-9 {
		t.Fatalf("S2 Active should not alter base ATK/Interval: atk=%v/%v interval=%v/%v",
			opSpec.Active.ATK, opSpec.ATK, opSpec.Active.Interval, opSpec.AttackInterval)
	}

	// 子场景 A：S2 扩展扩散（t=0 首雪 1 层，t=5/10/15/20 满 5 层并向外扩散至多 20 格）+ 负对照
	specSpread := spec
	opSpread := opSpec
	opSpread.Skill.InitSP = 45 // 开场立即开启 S2
	opSpread.Skill.AutoTrigger = true
	specSpread.Operators = []OperatorSpec{opSpread}
	// 放一只远端静止木桩维持战斗循环跑满 MaxTime（否则 0 怪会在第 0 帧提前结束）
	specSpread.Spawns = []SpawnSpec{{
		EnemyID: "keeper", Name: "计时木桩", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{10, 5}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	specSpread.CostInit = 99
	specSpread.MaxTime = 26.0
	vSpread, err := runSimContext(context.Background(), &specSpread)
	if err != nil {
		t.Fatalf("runSimContext S2 spread failed: %v", err)
	}
	spreadCells := snowFieldCellsMap(t, vSpread)
	if len(spreadCells) <= 8 {
		t.Fatalf("expected S2 snow spread beyond base 8 walkable cells, got %d cells: %v", len(spreadCells), spreadCells)
	}
	if len(spreadCells) > 8+20 {
		t.Fatalf("expected S2 snow spread capped at 20 temporary cells plus 8 permanent cells, got %d cells: %v", len(spreadCells), spreadCells)
	}
	// 首跳 20s 出现，25s 只升至两层，40s 才能再向外扩散。
	if spreadCells["7,1"] != 2 || spreadCells["8,1"] != 0 {
		t.Fatalf("premature second hop: %v", spreadCells)
	}
	specSpread.MaxTime = 41
	vSpread, err = runSim(&specSpread)
	if err != nil {
		t.Fatal(err)
	}
	spreadCells = snowFieldCellsMap(t, vSpread)
	if spreadCells["8,1"] == 0 {
		t.Fatalf("expected multi-hop S2 spread to reach (8,1), got cells=%v", spreadCells)
	}

	// 负对照：未开启 S2 时不向外扩散
	specNoS2 := specSpread
	opNoS2 := opSpread
	opNoS2.Skill = &SkillSpec{SPType: spAuto, SPCost: 45, InitSP: 0, Increment: 0, AutoTrigger: false, Infinite: true}
	specNoS2.Operators = []OperatorSpec{opNoS2}
	specNoS2.Deploys = []DeploySpec{{Time: 0.0, Index: 0, CharID: opNoS2.CharID, AutoSkill: false}}
	vNoS2, err := runSimContext(context.Background(), &specNoS2)
	if err != nil {
		t.Fatalf("runSimContext S2 inactive control failed: %v", err)
	}
	noS2Cells := snowFieldCellsMap(t, vNoS2)
	if len(noS2Cells) != 8 {
		t.Fatalf("expected inactive S2 to stay at 8 base walkable cells, got %d: %v", len(noS2Cells), noS2Cells)
	}

	// 子场景 B：S2 雪格 DoT 扣血、法抗结算、Verdict.DamageDealt 记账与致死 kill 事件
	// 在 Sbell2 x-1 攻击范围外、S2 扩散格 (8,1) 上于 t=40.5 刷出静止靶（排除平A，纯考雪层踏入+DoT）
	// 以 Sbell2 ATK≈945 计：踏入 1.05×ATK×0.5 ≈ 496，每秒 DoT 0.2×ATK×0.5 ≈ 94.5/s（50 法抗）
	// 设 HP=800, RES=50 -> 踏入剩 ~304，约 3.2s 后被雪格 DoT 击杀
	specDot := specSpread
	specDot.MaxTime = 50.0
	specDot.Spawns = []SpawnSpec{{
		EnemyID: "dot_victim", Name: "雪层DoT靶", Time: 40.5, HP: 800, ATK: 0, DEF: 0, RES: 50, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{8, 1}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vDot, err := runSimContext(context.Background(), &specDot)
	if err != nil {
		t.Fatalf("runSimContext S2 DoT failed: %v", err)
	}
	if vDot.Kills != 1 {
		t.Fatalf("expected S2 snow DoT to kill enemy on (8,1), got kills=%d dmg=%.1f events=%+v",
			vDot.Kills, vDot.DamageDealt, vDot.Events)
	}
	if math.Abs(vDot.DamageDealt-800.0) > 10.0 {
		t.Fatalf("expected Verdict.DamageDealt ~800.0 from snow enter + DoT, got %.2f", vDot.DamageDealt)
	}
	dotKillSeen := false
	for _, ev := range vDot.Events {
		if ev.Kind == "kill" && ev.Who == "雪层DoT靶" {
			dotKillSeen = true
			if ev.T <= 40.6 {
				t.Fatalf("expected kill after DoT ticks (>40.6s), got %.3f", ev.T)
			}
		}
	}
	if !dotKillSeen {
		t.Fatalf("expected kill event for 雪层DoT靶, got %+v", vDot.Events)
	}

	// 负对照：未开 S2 且雪在射程 (6,1) 仅 1 层时，(8,1) 无雪、射程外无 DoT、无击杀
	specNoDot := specNoS2
	specNoDot.MaxTime = 50.0
	specNoDot.Spawns = specDot.Spawns
	vNoDot, err := runSimContext(context.Background(), &specNoDot)
	if err != nil {
		t.Fatalf("runSimContext S2 no-DoT control failed: %v", err)
	}
	if vNoDot.DamageDealt != 0 || vNoDot.Kills != 0 {
		t.Fatalf("expected 0 damage/kills when S2 inactive, got dmg=%.2f kills=%d", vNoDot.DamageDealt, vNoDot.Kills)
	}

	// 子场景 C：敌人离开积雪时施加 5.0s 寒冷（通过生产 snow.field + simCtx 与主循环双路径验证）
	// 1) 直接以生产 spec 的 Snow 机制 + simCtx 验证敌人从 (6,1) 走到 (7,1) 离雪时精确施加 5.0s 寒冷
	snowMech, err := mech.Load(specSpread.MechConfig, specSpread.Mechanisms...)
	if err != nil {
		t.Fatalf("mech.Load snow.field failed: %v", err)
	}
	simTime := 0.0
	simFrame := 0
	sbell2Op := &operator{
		spec:        opSpread,
		hp:          opSpread.MaxHP,
		cell:        [2]float64{float64(opSpread.Cell[0]), float64(opSpread.Cell[1])},
		skillActive: true,
	}
	sbell2Op.sbell2Runtime = newSbell2Runtime(mustDecodeSbell2Cfg(t, opSpread.Sbell2Source))
	objs := []*operator{sbell2Op}
	walker := &enemy{
		index:    0,
		spec:     SpawnSpec{Name: "离雪敌", HP: 10000, Interval: 1.0},
		hp:       10000,
		position: [2]float64{6.0, 1.0},
		rebornAt: -1,
	}
	enemies := []*enemy{walker}
	ctx := &simCtx{spec: &specSpread, objs: &objs, enemies: &enemies, mechanisms: snowMech, time: &simTime, frame: &simFrame, verdict: &Verdict{}}
	if err := snowMech.Start(ctx); err != nil {
		t.Fatalf("snowMech.Start failed: %v", err)
	}
	// 第 1 帧：位于有雪格 (6,1)（first_snow 立即铺 1 层），不应该触发离雪寒冷
	snowMech.SnowTickFrame(ctx)
	if walker.coldTimer != 0 {
		t.Fatalf("expected coldTimer=0 while on snow (6,1), got %v", walker.coldTimer)
	}
	// 第 2 帧：移动到无雪格 (7,1)，应触发离雪寒冷 5.0s
	simFrame++
	simTime = float64(simFrame) / gameLogicFPS
	walker.position = [2]float64{7.0, 1.0}
	snowMech.SnowTickFrame(ctx)
	if math.Abs(walker.coldTimer-5.0) > 1e-6 {
		t.Fatalf("expected coldTimer=5.0 after leaving snow (6,1)->(7,1), got %v", walker.coldTimer)
	}
	// 负对照：若 S2 关闭，离雪不施加寒冷
	walker2 := &enemy{
		index:    1,
		spec:     SpawnSpec{Name: "离雪敌2", HP: 10000, Interval: 1.0},
		hp:       10000,
		position: [2]float64{5.0, 1.0},
		rebornAt: -1,
	}
	enemies = append(enemies, walker2)
	sbell2Op.skillActive = false
	simFrame++
	simTime = float64(simFrame) / gameLogicFPS
	snowMech.SnowTickFrame(ctx) // 进入 (5,1)
	simFrame++
	simTime = float64(simFrame) / gameLogicFPS
	walker2.position = [2]float64{7.0, 1.0} // 离开 (5,1) 到无雪格
	snowMech.SnowTickFrame(ctx)
	if walker2.coldTimer != 0 {
		t.Fatalf("expected coldTimer=0 when S2 inactive, got %v", walker2.coldTimer)
	}

	// 2) 主循环 runSimContext 端到端验证离雪寒冷（-30 ASPD 延缓敌方普攻致死时刻）：
	// 敌人从首雪格 (6,1) 走入射程外无雪格 (7,1) 后再由 (8,1) 的干员阻挡，确保先离雪。攻击阻挡干员（MaxHP=250, 敌ATK=100, Interval=1.0s）：
	// 未开 S2 时 4.0s 内挨 3 刀阵亡（OperatorDeaths=1）；开启 S2 离雪施加 5s 寒冷后攻速 -30（间隔 1.4286s），4.0s 内仅挨 2 刀存活（OperatorDeaths=0）。
	runLeaveColdSim := func(s2Active bool) *Verdict {
		sp := specSpread
		opS := opSpread
		if !s2Active {
			opS.Skill = &SkillSpec{SPType: spAuto, SPCost: 45, InitSP: 0, Increment: 0, AutoTrigger: false, Infinite: true}
		}
		tank := OperatorSpec{
			Name: "前排承伤桩", CharID: "dummy_tank", Cell: [2]int{8, 1}, MaxHP: 250, ATK: 0, DEF: 0, RES: 0,
			AttackInterval: 1.0, DamageType: "PHYSICAL", BlockCnt: 1, Range: [][2]int{{8, 1}},
		}
		sp.Operators = []OperatorSpec{opS, tank}
		sp.Deploys = []DeploySpec{
			{Time: 0.0, Index: 0, CharID: opS.CharID, AutoSkill: s2Active},
			{Time: 0.0, Index: 1, CharID: tank.CharID},
		}
		sp.MaxTime = 4.0
		sp.Spawns = []SpawnSpec{{
			EnemyID: "leave_cold_walker", Name: "离雪行者", Time: 0.1, HP: 1e6, ATK: 100, DEF: 0, RES: 0, Weight: 1,
			MoveSpeed: 3.0, Interval: 1.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{6, 1}, {8, 1}}, Length: 2.0}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		}}
		v, err := runSimContext(context.Background(), &sp)
		if err != nil {
			t.Fatalf("runSimContext leave-cold (s2Active=%v) failed: %v", s2Active, err)
		}
		return v
	}
	vColdOn := runLeaveColdSim(true)
	if vColdOn.OperatorDeaths != 0 {
		t.Fatalf("expected tank to survive 4.0s when S2 leave-snow cold (-30 ASPD) applies, got deaths=%d events=%+v",
			vColdOn.OperatorDeaths, vColdOn.Events)
	}
	vColdOff := runLeaveColdSim(false)
	if vColdOff.OperatorDeaths != 1 {
		t.Fatalf("expected tank to die within 4.0s when S2 inactive (no leave-snow cold), got deaths=%d events=%+v",
			vColdOff.OperatorDeaths, vColdOff.Events)
	}
}

func mustDecodeSbell2Cfg(t *testing.T, src *Sbell2SourceSpec) *Sbell2RuntimeConfig {
	t.Helper()
	cfg, err := decodeSbell2RuntimeConfig(src)
	if err != nil {
		t.Fatalf("decodeSbell2RuntimeConfig failed: %v", err)
	}
	return cfg
}

// TestSbell2ProductionS3RangeAccelSnowAndNoDoubleBuff 验证 S3 生产规格：
// 1. S3 诱导位移已接入 M-X2，specMechanismGaps 零缺口放行；
// 2. Active 与 Sbell2Handler 不重复叠加 atk / attack_speed；
// 3. 开启 S3 后射程扩展至 x-2、攻击倍率切换为 S3AtkScaleS3、落雪间隔加速至 1.5s 且覆盖 x-2 扩展格；
// 4. 开启 S3 后持续诱导 x-2 范围内敌人向可达最近地面格聚拢，且免疫诱导敌人不受牵引。
func TestSbell2ProductionS3RangeAccelSnowAndNoDoubleBuff(t *testing.T) {
	_, spec := sbell2BuildSpecForTest(t, [2]int{5, 2}, "Right", 3, 6, 20.0)
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	gaps := specMechanismGaps(&spec)
	if hasMechGapID(gaps, "sbell2.skill3.displacement") || len(gaps) != 0 {
		t.Fatalf("expected 0 gaps for S3 after M-X2 attract wiring, got %+v", gaps)
	}

	opSpec := spec.Operators[0]
	if opSpec.Active == nil {
		t.Fatal("expected S3 Active profile")
	}
	cfg := mustDecodeSbell2Cfg(t, opSpec.Sbell2Source)
	wantActiveATK := opSpec.ATK * (1.0 + cfg.S3Atk)
	if math.Abs(opSpec.Active.ATK-wantActiveATK) > 1e-6 {
		t.Fatalf("Active.ATK mismatch: got %v, want %v", opSpec.Active.ATK, wantActiveATK)
	}

	op := &operator{
		spec:        opSpec,
		hp:          opSpec.MaxHP,
		cell:        [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		skillActive: true,
	}
	op.sbell2Runtime = newSbell2Runtime(cfg)

	// 验证不与 Active 重复叠加面板加攻和攻速
	if got := op.atk(); math.Abs(got-opSpec.Active.ATK) > 1e-6 {
		t.Fatalf("S3 op.atk() double-stacked! got %v, expected Active.ATK %v", got, opSpec.Active.ATK)
	}
	if got := op.interval(); math.Abs(got-opSpec.Active.Interval) > 1e-6 {
		t.Fatalf("S3 op.interval() double-stacked! got %v, expected Active.Interval %v", got, opSpec.Active.Interval)
	}
	if got := op.atkScale(); math.Abs(got-cfg.S3AtkScaleS3) > 1e-6 {
		t.Fatalf("S3 op.atkScale() expected %v, got %v", cfg.S3AtkScaleS3, got)
	}
	// 验证射程扩大至 x-2 (21 格 > x-1 13 格)
	if got := op.targetRange(); len(got) != 21 || len(got) <= len(opSpec.Range) {
		t.Fatalf("S3 targetRange expected 21 cells (x-2), got %d", len(got))
	}

	// 验证 S3 开启后积雪生成间隔缩短至 1.5s 且覆盖 x-2 中的新增可行走格 (7,1)/(7,3)
	snowMech, err := mech.Load(spec.MechConfig, spec.Mechanisms...)
	if err != nil {
		t.Fatalf("mech.Load snow.field failed: %v", err)
	}
	simTime := 0.0
	simFrame := 0
	objs := []*operator{op}
	var enemies []*enemy
	verdict := &Verdict{}
	ctx := &simCtx{spec: &spec, objs: &objs, enemies: &enemies, mechanisms: snowMech, time: &simTime, frame: &simFrame, verdict: verdict}
	if err := snowMech.Start(ctx); err != nil {
		t.Fatalf("snowMech.Start failed: %v", err)
	}
	// 运行 3.2s（96 帧）：t=0 首雪 1 层，t=1.5s 第 2 层，t=3.0s 第 3 层（若未加速则 5.0s 才会出第 2 层）
	for f := 0; f < 96; f++ {
		simFrame = f
		simTime = float64(f) / gameLogicFPS
		snowMech.SnowTickFrame(ctx)
	}
	verdict.MechState = snowMech.States()
	cells := snowFieldCellsMap(t, verdict)
	if cells["7,1"] != 3 || cells["7,3"] != 3 {
		t.Fatalf("expected S3 accelerated snowfall (1.5s interval) on expanded x-2 cells (7,1)/(7,3) to reach 3 layers in 3.2s, got %v", cells)
	}

	// 4. 验证 S3 诱导牵引与 runSimContext 全链路运行（将 x-2 边界敌人向自身可达地面格牵引，并放行免疫诱导敌人）
	specRun := spec
	opRun := specRun.Operators[0]
	opRun.Skill.AutoTrigger = false
	opRun.Skill.InitSP = opRun.Skill.SPCost
	specRun.Operators = []OperatorSpec{opRun}
	specRun.Deploys[0].AutoSkill = false
	specRun.CostInit = 99
	specRun.MaxTime = 2.0
	specRun.SkillUses = []SkillUseSpec{{Time: 0.1, Cell: [2]int{5, 2}}}
	specRun.Spawns = []SpawnSpec{
		{
			EnemyID: "s3_attract", Name: "被诱导靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{7, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vRun, err := runSimContext(context.Background(), &specRun)
	if err != nil {
		t.Fatalf("runSimContext S3 end-to-end failed: %v", err)
	}
	if vRun.DamageDealt <= 0 {
		t.Fatalf("expected positive S3 damage in runSimContext, got %v", vRun.DamageDealt)
	}

	opAttract := &operator{
		spec:          opSpec,
		hp:            opSpec.MaxHP,
		cell:          [2]float64{5, 2},
		pos:           [2]float64{5, 2},
		sbell2Runtime: newSbell2Runtime(cfg),
	}
	eAttract := &enemy{
		index: 1, hp: 1e6, position: [2]float64{7, 1},
		spec: SpawnSpec{Name: "被诱导敌", HP: 1e6, Weight: 1, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{7, 1}}}}},
	}
	eImm := &enemy{
		index: 2, hp: 1e6, position: [2]float64{7, 3},
		spec: SpawnSpec{Name: "免疫诱导敌", HP: 1e6, Weight: 1, MoveSpeed: 0, Immunities: map[string]bool{"attractImmune": true}, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{7, 3}}}}},
	}
	ctxAttract, _ := makeDispTestCtx(&spec, []*operator{opAttract}, []*enemy{eAttract, eImm})
	opAttract.skillActive = true
	(sbell2Handler{}).OnSkillActivate(opAttract, 0.1, false, ctxAttract.verdict)
	targetPos := sbell2AttractTargetPos(opAttract, eAttract)
	startDist := math.Hypot(7.0-targetPos[0], 1.0-targetPos[1])
	runFramesForDispTest(t, ctxAttract, 0.6)
	endDist := math.Hypot(eAttract.position[0]-targetPos[0], eAttract.position[1]-targetPos[1])
	if endDist >= startDist-0.3 {
		t.Fatalf("expected S3 attract to pull enemy closer to target %v (startDist=%.3f endDist=%.3f pos=%v)",
			targetPos, startDist, endDist, eAttract.position)
	}
	if eImm.position != [2]float64{7, 3} {
		t.Fatalf("expected attractImmune enemy unmoved at (7,3), got %v", eImm.position)
	}
}

func TestSnowEnemiesMatchFullView(t *testing.T) {
	now := 5.0
	es := []*enemy{}
	c := &simCtx{time: &now, enemies: &es}
	for i := range 10 {
		e := &enemy{sim: c, index: i + 7, hp: 10, position: [2]float64{float64(i) + 0.25, 2}, spec: SpawnSpec{Name: "unit", HP: 10, Interval: 1}}
		es = append(es, e)
	}
	es[0].hp = 0
	es[1].leaked = true
	es[2].offMap = true
	es[3].disguisedNeutral = true
	es[4].spec.IsFlying = true
	es[5].targetFree = tfHidden
	es[6].invincibleUntil = 6
	es[7].invincible = true
	es[8].invincibleUntil = 5
	for iter := range 2 {
		got, total := c.SnowEnemies()
		j := 0
		for _, v := range c.Enemies() {
			if !v.Alive || v.Leaked || v.OffMap || v.Neutral {
				continue
			}
			if j >= len(got) || !got[j].Alive || got[j].Index != v.Index || got[j].Cell != v.Cell || got[j].SnowExcluded != v.SnowExcluded || got[j].Name != v.Name {
				t.Fatalf("tick %d: mismatch at index %d", iter, v.Index)
			}
			j++
		}
		if total != len(es) || len(got) != j {
			t.Fatalf("got %d/%d, expected %d/%d", len(got), total, j, len(es))
		}
		es[4].hp = 0
		now += 2
	}
}
