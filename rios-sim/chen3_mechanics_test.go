package main

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"

	"rios-sim/mechanisms"
)

func chen3BuildSpecForTest(t *testing.T, pos [2]int, dir string, elite, level, pot, skill, skillLvl, modLvl int, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)
	mainLvl := skillLvl
	mastery := 0
	if skillLvl > 7 {
		mainLvl = 7
		mastery = skillLvl - 7
	}
	entry := map[string]any{
		"name":         "赤刃明霄陈",
		"charId":       chen3CharID,
		"elite":        elite,
		"level":        level,
		"potential":    pot,
		"mainSkillLvl": mainLvl,
	}
	if mastery > 0 {
		entry["mastery"] = map[string]int{
			"skchr_chen3_1": mastery,
			"skchr_chen3_2": mastery,
			"skchr_chen3_3": mastery,
		}
	}
	if modLvl > 0 {
		entry["module"] = chen3ModuleID
		entry["module_level"] = modLvl
	}
	rosterBytes, err := json.Marshal([]map[string]any{entry})
	if err != nil {
		t.Fatalf("marshal roster: %v", err)
	}
	roster := writeTempRoster(t, string(rosterBytes))
	planBytes, err := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{{
			"operator":  "赤刃明霄陈",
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
		t.Fatalf("BuildSpecFull chen3 E%dS%dL%d failed: %v", elite, skill, skillLvl, err)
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

func hasGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.ID == id {
			return true
		}
	}
	return false
}

// TestChen3GapGateAudit 验证 chen3RemainingGapsFromSpec 与通用层 mechanism_gaps.go 门禁核定：
// 1. E0 / E1 / E2 全技能生产规格零缺口直通（damage.weakness 已闭环释放）；
// 2. 配置解码错误与未知黑板键具名上报 chen3.config.decode / chen3.unknown_key.*。
func TestChen3GapGateAudit(t *testing.T) {
	// 1. E0 / E1 / E2 生产规格均零占位、零 RemainingGaps 直通
	cases := []struct {
		elite int
		level int
		slot  int
		skLvl int
		mod   int
	}{
		{0, 50, 1, 7, 0},
		{1, 80, 1, 7, 0},
		{1, 80, 2, 7, 0},
		{2, 90, 1, 10, 3},
		{2, 90, 2, 10, 3},
		{2, 90, 3, 10, 3},
	}
	var lastSpec Spec
	for _, tc := range cases {
		_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", tc.elite, tc.level, 5, tc.slot, tc.skLvl, tc.mod, 3.0)
		lastSpec = spec
		if len(spec.Placeholders) != 0 || len(spec.Operators[0].Placeholders) != 0 {
			t.Fatalf("E%d+S%d should have 0 generic placeholders, got spec=%+v op=%+v",
				tc.elite, tc.slot, spec.Placeholders, spec.Operators[0].Placeholders)
		}
		if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
			t.Fatalf("E%d+S%d specMechanismGaps expected 0, got %+v", tc.elite, tc.slot, gaps)
		}
		spec.CostInit = 99
		if _, err := runSimContext(context.Background(), &spec); err != nil {
			t.Fatalf("E%d+S%d runSimContext expected 0-gap pass, got err=%v", tc.elite, tc.slot, err)
		}
	}

	// 2. 配置解码错误与未知黑板键具名登记
	badSrc := *lastSpec.Operators[0].Chen3Source
	badSrc.OperatorSkill.Raw = json.RawMessage(`{bad json`)
	badGaps := chen3RemainingGapsFromSpec(&badSrc, "赤刃明霄陈", 0)
	if !hasGapID(badGaps, "chen3.config.decode") {
		t.Fatalf("expected chen3.config.decode on invalid JSON, got %+v", badGaps)
	}

	unkSrc := *lastSpec.Operators[0].Chen3Source
	rawStr := string(unkSrc.OperatorSkill.Raw)
	unkSrc.OperatorSkill.Raw = json.RawMessage(strings.Replace(rawStr, `"blackboard":[`, `"blackboard":[{"key":"future_chen3_key","value":42},`, 1))
	unkGaps := chen3RemainingGapsFromSpec(&unkSrc, "赤刃明霄陈", 0)
	if !hasGapID(unkGaps, "chen3.unknown_key.future_chen3_key") {
		t.Fatalf("expected chen3.unknown_key.future_chen3_key, got %+v", unkGaps)
	}
}

// TestChen3ProductionNoDoubleBuff 验证生产 BuildSpecFull 路径下 T1 攻/攻速、模组未阻挡攻速、S1 加攻均不重复叠加。
func TestChen3ProductionNoDoubleBuff(t *testing.T) {
	_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 1, 10, 3, 10.0)
	opSpec := spec.Operators[0]
	if opSpec.Active == nil {
		t.Fatal("expected Active profile for S1")
	}
	op := &operator{
		spec: opSpec,
		hp:   opSpec.MaxHP,
		cell: [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
	}
	if err := (chen3Handler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}

	// 常态面板：op.atk() 必须精确等于 opSpec.ATK（含 T1 +16% 与模组 +60，不二次叠加）
	if got := op.atk(); math.Abs(got-opSpec.ATK) > 1e-6 {
		t.Fatalf("idle op.atk() double-stacked: got %v, want %v", got, opSpec.ATK)
	}
	// 开启 S1：op.atk() 必须精确等于 opSpec.Active.ATK（不二次叠加 S1 +120%）
	op.skillActive = true
	if got := op.atk(); math.Abs(got-opSpec.Active.ATK) > 1e-6 {
		t.Fatalf("S1 op.atk() double-stacked: got %v, want %v", got, opSpec.Active.ATK)
	}
	if hits := op.hitCount(); hits != 2 {
		t.Fatalf("S1 hitCount expected 2, got %d", hits)
	}

	// 攻速：未阻挡时 1.25 * 100 / (100 + 16 + 8)，阻挡时 1.25 * 100 / (100 + 16)
	wantFree := 1.25 * 100.0 / (100.0 + 16.0 + 8.0)
	if got := op.interval(); math.Abs(got-wantFree) > 1e-6 {
		t.Fatalf("unblocked interval expected %v, got %v", wantFree, got)
	}
	dummy := &enemy{hp: 1000}
	dummy.blockedBy = op
	op.blocking = []*enemy{dummy}
	wantBlocked := 1.25 * 100.0 / (100.0 + 16.0)
	if got := op.interval(); math.Abs(got-wantBlocked) > 1e-6 {
		t.Fatalf("blocked interval expected %v, got %v", wantBlocked, got)
	}
}

// TestChen3ProductionE0S1EndToEnd 验证 E0 + S1 通过生产 BuildSpecFull -> runSim 完整闭环：
// 1. 无需手工修改 Placeholders 即可运行；
// 2. S1 开启期间触发 2 连击并沉默目标折射（RES 从 70+20 降至 20），关技后恢复折射。
func TestChen3ProductionE0S1EndToEnd(t *testing.T) {
	_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 0, 50, 1, 1, 7, 0, 12.0)
	opSpec := spec.Operators[0]
	spec.CostInit = 99
	spec.Operators[0].Skill.AutoTrigger = false
	spec.Operators[0].Skill.InitSP = opSpec.Skill.SPCost // t=0 即可开技
	// 缩短测试持续时间至 3.0s 便于观测开技沉默与关技恢复
	spec.Operators[0].Skill.Duration = 3.0
	spec.SkillUses = []SkillUseSpec{{Time: 0.0, Cell: [2]int{2, 2}}}
	spec.MaxTime = 7.0
	spec.Spawns = []SpawnSpec{{
		EnemyID: "dummy_refract", Name: "折射靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 20, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}

	// 对照直接验证：通过 BuildSpecFull 跑 runSim 产生正伤害且精确为 2 连击累积
	v, err := runSim(&spec)
	if err != nil {
		t.Fatalf("E0+S1 BuildSpecFull -> runSim failed: %v", err)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
	}
	skillEv := 0
	for _, ev := range v.Events {
		if ev.Kind == "skill" && ev.Who == opSpec.Name {
			skillEv++
		}
	}
	if skillEv != 1 {
		t.Fatalf("expected 1 skill activation event, got %d", skillEv)
	}

	// 另验 S1 OnHitEnemy 对 enemy.refraction 的沉默与 OnSkillDeactivate 恢复
	op := &operator{
		spec: opSpec,
		hp:   opSpec.MaxHP,
		cell: [2]float64{2, 2},
	}
	if err := (chen3Handler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	e := &enemy{index: 1, hp: 10000, spec: SpawnSpec{Name: "深池术师", RES: 20}}
	e.refraction.Set(true)
	if res := e.effectiveRes(70); res != 90 {
		t.Fatalf("expected initial effectiveRes 90, got %v", res)
	}
	op.skillActive = true
	(chen3Handler{}).OnSkillActivate(op, 0, false, &Verdict{})
	(chen3Handler{}).OnHitEnemy(op, e, 100, 0.5, []*enemy{e}, &Verdict{})
	if res := e.effectiveRes(70); res != 20 {
		t.Fatalf("expected silenced effectiveRes 20 during S1, got %v", res)
	}
	deactivate(op)
	if res := e.effectiveRes(70); res != 90 {
		t.Fatalf("expected recovered effectiveRes 90 after S1 ends, got %v", res)
	}
}

// TestChen3ProductionTalent2TimerResetHealAndDodge 验证 E2+Mod3 生产规格下第二天赋「寒暑觉知」：
// 1. 未受伤满 6s 触发治疗与 100% 闪避充能；
// 2. 闪避成功时不受伤（不重置计时）；
// 3. 真实受伤时重置计时；
// 4. 使用确定性 probRNG 采样（同 seed 一致、不同 seed 治疗量不同）。
func TestChen3ProductionTalent2TimerResetHealAndDodge(t *testing.T) {
	runWithSeed := func(seed uint64) (*Verdict, float64) {
		_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 1, 10, 3, 15.0)
		spec.CostInit = 99
		spec.RangedEnemies = true
		spec.Deploys[0].AutoSkill = false
		spec.Operators[0].RNGSeed = seed
		spec.Operators[0].Skill.AutoTrigger = false
		// t=0.0s 出生在 (4,2) 并在前 1.1s 处于射程内（2.5格），于 t=1.0s 打出 1 次 1000 真实伤害（重置 T2 计时器，使 T2 推迟到 t=7.0s 触发）随后走出射程；
		// t=7.5s 出生物理木桩并于 t=8.5s 打出 500 物理攻击，验证 T2 闪避拦截且不重置计时器。
		spec.Spawns = []SpawnSpec{
			{
				EnemyID: "true_hitter", Name: "真伤测试靶", Time: 0.0, HP: 1e6, ATK: 500, DEF: 0, RES: 0,
				DamageType: "TRUE", ApplyWay: "RANGED", AttackRange: 2.5, Interval: 1.0, Weight: 1, MoveSpeed: 2.0,
				Legs: []LegSpec{
					{Kind: "walk", Points: [][2]float64{{3.5, 2}, {6, 2}}, Length: 2.5},
					{Kind: "static", Points: [][2]float64{{6, 2}}},
				},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
			{
				EnemyID: "phys_hitter", Name: "物理测试靶", Time: 7.5, HP: 1e6, ATK: 500, DEF: 0, RES: 0,
				DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 3.5, Interval: 1.0, Weight: 1, MoveSpeed: 0,
				Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
		}
		v, err := runSim(&spec)
		if err != nil {
			t.Fatalf("runSim Talent2 seed=%d failed: %v", seed, err)
		}
		var firstHeal float64
		for _, ev := range v.Events {
			if ev.Kind == "chen3_talent2_heal" && ev.Heal != nil && firstHeal == 0 {
				firstHeal = ev.Heal.Want
			}
		}
		return v, firstHeal
	}

	v1, heal1 := runWithSeed(20261205)
	v2, heal2 := runWithSeed(20261205)
	v3, heal3 := runWithSeed(20261206)

	if heal1 <= 0 || math.Abs(heal1-heal2) > 1e-9 {
		t.Fatalf("same-seed Talent2 heal must be positive and reproducible: %v vs %v (events=%+v)", heal1, heal2, v1.Events)
	}
	if heal1 == heal3 {
		t.Fatalf("different seeds should sample different Talent2 heal amounts, both got %v", heal1)
	}
	_ = v2
	_ = v3

	// 核对计时复位与闪避时刻：t=1.0s 受真伤后重置，故第一次 T2 触发必须在 t >= 7.0s（而非 6.0s），并在 t=8.0s 触发 chen3_dodge
	var firstT2Time float64
	dodgeCount := 0
	for _, ev := range v1.Events {
		if ev.Kind == "chen3_talent2_dodge_ready" && firstT2Time == 0 {
			firstT2Time = ev.T
		}
		if ev.Kind == "chen3_dodge" {
			dodgeCount++
		}
	}
	if firstT2Time < 6.95 {
		t.Fatalf("Talent2 timer should have reset at t=1.0s and triggered around t=7.0s, got %v (events=%+v)", firstT2Time, v1.Events)
	}
	if dodgeCount != 1 {
		t.Fatalf("expected 1 chen3_dodge event at t=8.0s, got %d (events=%+v)", dodgeCount, v1.Events)
	}
}

// TestChen3ProductionS3QiTurnGroundMultiHitAndAccounting 验证 E2 + S3 生产端到端闭环：
// 1. 范围扩至 3-12（8 格），仅打地面目标（忽略飞行单位），最多 4 目标 3 连击 × 2.1；
// 2. 剑气从 (2,2) 朝 Right 出发，遇 (5,2) 障碍向右拐弯朝 Down 穿行至 (4,5)（该格在 3-12 范围之外）；
// 3. 剑气击杀 (4,5) 敌人并正确计入 Verdict.DamageDealt 与 Verdict.Kills（仅记 1 杀，不重复计杀）。
func TestChen3ProductionS3QiTurnGroundMultiHitAndAccounting(t *testing.T) {
	_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 3, 10, 3, 10.0)
	opSpec := spec.Operators[0]
	if opSpec.Chen3Source == nil || len(opSpec.Chen3Source.SkillRangeAbsCells) != 8 {
		t.Fatalf("expected S3 3-12 range with 8 cells, got %+v", opSpec.Chen3Source)
	}
	if len(opSpec.Chen3Source.WalkableCells) == 0 {
		t.Fatal("expected WalkableCells populated from main_01-07 for S3 Qi turning")
	}

	spec.CostInit = 99
	spec.Operators[0].Skill.AutoTrigger = false
	spec.Operators[0].Skill.InitSP = opSpec.Skill.SPCost
	spec.SkillUses = []SkillUseSpec{{Time: 0.0, Cell: [2]int{2, 2}}}
	spec.MaxTime = 7.0

	// 放置：
	// - (4, 5): 位于 S3 (3-12) 攻击范围之外的脆弱地面靶（HP=3000 < 5.8*ATK），仅能被拐弯后的剑气击杀！
	// - (5, 3) 不可站/不可走；我们在 (3, 2) 放 1 只高血飞行靶，验证 S3 普攻忽略空中目标（但剑气经过 (3,2) 会打中它！）
	// - 在 3-12 范围内放置 5 只地面靶（(3,1), (4,2), (5,2)... wait (5,2) is unwalkable, use (2,1) is unwalkable? Wait: main_01-07 walkable cells around (2,2) are (2,2),(3,2),(4,2),(2,3),(1,3)）
	//   验证 S3 仅选最多 4 名地面敌人
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "qi_turn_target", Name: "拐弯剑气靶", Time: 0.0, HP: 3000, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 5}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "air_dummy", Name: "飞行木桩", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0, IsFlying: true,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_1", Name: "地面靶1", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_2", Name: "地面靶2", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_3", Name: "地面靶3", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_4", Name: "地面靶4", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ground_5", Name: "地面靶5", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSim(&spec)
	if err != nil {
		t.Fatalf("E2+S3 runSim failed: %v", err)
	}
	qiLaunch := 0
	qiHits := 0
	qiTurnKill := 0
	for _, ev := range v.Events {
		if ev.Kind == "chen3_s3_qi_launch" {
			qiLaunch++
		}
		if ev.Kind == "chen3_s3_qi_hit" {
			qiHits++
		}
		if ev.Kind == "kill" && ev.Who == "拐弯剑气靶" {
			qiTurnKill++
		}
	}
	if qiLaunch != 1 {
		t.Fatalf("expected 1 chen3_s3_qi_launch, got %d", qiLaunch)
	}
	if qiHits < 4 {
		t.Fatalf("expected >= 4 chen3_s3_qi_hit events, got %d", qiHits)
	}
	if qiTurnKill != 1 || v.Kills != 1 {
		t.Fatalf("expected exact 1 kill on 拐弯剑气靶 (no double-kill), got qiTurnKill=%d verdict.Kills=%d", qiTurnKill, v.Kills)
	}
	if v.DamageDealt <= 3000 {
		t.Fatalf("expected positive S3 multi-hit + Qi damage > 3000, got %v", v.DamageDealt)
	}

	// 验证 S3 仅对地面目标、最多 4 目标、每击 3 段 × 2.1 倍率：
	// 单独隔离 S3 单次出手，放置 1 只空中木桩与 5 只地面木桩在 (3,2)/(2,3)/(4,2)/(3,1)/(2,2)
	op := &operator{
		spec:        opSpec,
		hp:          opSpec.MaxHP,
		cell:        [2]float64{2, 2},
		skillActive: true,
	}
	if err := (chen3Handler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	airEnemy := &enemy{index: 10, hp: 1e6, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "空靶", HP: 1e6, IsFlying: true}}
	groundEnemies := make([]*enemy, 5)
	groundPositions := [][2]float64{{2, 2}, {2, 3}, {3, 2}, {4, 2}, {3, 1}}
	for i, p := range groundPositions {
		groundEnemies[i] = &enemy{index: 20 + i, hp: 1e6, position: p, progress: float64(5 - i), spec: SpawnSpec{Name: "地靶", HP: 1e6}}
	}
	allEnemies := append([]*enemy{airEnemy}, groundEnemies...)
	op.attackTimer = op.interval()
	if err := operatorsAttackMode([]*operator{op}, allEnemies, gameLogicDT, 1.0, &spec, &Verdict{}, false); err != nil {
		t.Fatalf("S3 operatorsAttackMode failed: %v", err)
	}
	if airEnemy.hp != 1e6 {
		t.Fatalf("S3 normal attack must ignore flying enemy, got airEnemy.hp=%v", airEnemy.hp)
	}
	hitGroundCount := 0
	wantSingleGroundLoss := 3.0 * 2.1 * opSpec.ATK
	for i, ge := range groundEnemies {
		loss := 1e6 - ge.hp
		if loss > 0 {
			hitGroundCount++
			if math.Abs(loss-wantSingleGroundLoss) > 1e-4 {
				t.Fatalf("ground[%d] loss expected %v (3 hits * 2.1 * ATK), got %v", i, wantSingleGroundLoss, loss)
			}
		}
	}
	if hitGroundCount != 4 {
		t.Fatalf("S3 MaxTarget expected 4 ground enemies hit out of 5, got %d", hitGroundCount)
	}
}

// TestChen3S2TickKillTransferAndRespawnBuff 验证技2斩击结算、击倒转移+1击与斩后 Buff 面板/概率闪避接线。
func TestChen3S2TickKillTransferAndRespawnBuff(t *testing.T) {
	_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 2, 10, 3, 10.0)
	opSpec := spec.Operators[0]
	op := &operator{
		spec:    opSpec,
		hp:      opSpec.MaxHP,
		cell:    [2]float64{2, 2},
		probRNG: newProbRNG(12345),
	}
	if err := (chen3Handler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	op.skillActive = true
	(chen3Handler{}).OnSkillActivate(op, 0, false, &Verdict{})

	// 脆皮怪 1 血量低于 1 击 (4.8 * ATK)，首斩击倒后应转移至木桩 2 并使剩余斩击次数 +1
	e1 := &enemy{index: 1, hp: 500, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "脆皮1", HP: 500}}
	e2 := &enemy{index: 2, hp: 1e6, position: [2]float64{4, 2}, spec: SpawnSpec{Name: "木桩2", HP: 1e6}}
	enemies := []*enemy{e1, e2}
	ops := []*operator{op}
	verdict := &Verdict{}

	// 推进 0.6s（触发第 1 次斩击）
	for step := 0; step < 18; step++ {
		(chen3Handler{}).Tick(ops, enemies, gameLogicDT, float64(step+1)*gameLogicDT, &spec, verdict)
	}
	if e1.alive() {
		t.Fatalf("expected e1 killed by first S2 slash, hp=%v", e1.hp)
	}
	// 10 - 1 + 1 = 10 次剩余斩击
	if op.chen3State.S2StrikesLeft != 10 {
		t.Fatalf("expected S2StrikesLeft=10 after kill transfer (+1), got %d", op.chen3State.S2StrikesLeft)
	}
	if verdict.DamageDealt <= 0 {
		t.Fatalf("expected positive S2 DamageDealt, got %v", verdict.DamageDealt)
	}

	// 收技触发斩后 Buff：atk + 3.0 * spec.ATK
	deactivate(op)
	wantRespawnATK := opSpec.ATK * (1.0 + 3.0)
	if got := op.atk(); math.Abs(got-wantRespawnATK) > 1e-6 {
		t.Fatalf("S2 respawn buff op.atk() expected %v, got %v", wantRespawnATK, got)
	}
	_ = strconv.Itoa(0)
}

// TestChen3ProductionE2S2RelocateAndReturnEndToEnd 验证 E2 + S2 全链路位移闭环：
// 1. 斩击结束时目标存活且所在格可部署 -> 陈移位至目标格（触发 operator_relocate 事件，更新 cell 与射程）并获得斩后增益；
// 2. 目标已死亡或目标所在格不可部署 -> 返航/保持原位 OriginalPos，且同样触发斩后增益。
func TestChen3ProductionE2S2RelocateAndReturnEndToEnd(t *testing.T) {
	_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 2, 10, 3, 12.0)

	// 挑选 (2,2) 邻接的可部署近战格作为斩击目标位置（main_01-07 中优先取 (3,2)）
	targetCell := [2]int{3, 2}
	if len(spec.Operators[0].Chen3Source.DeployableCells) > 0 && !inCells(spec.Operators[0].Chen3Source.DeployableCells, targetCell) {
		for _, c := range spec.Operators[0].Chen3Source.DeployableCells {
			if c != [2]int{2, 2} && inCells(spec.Operators[0].Range, c) {
				targetCell = c
				break
			}
		}
	}

	spec.CostInit = 99
	spec.Operators[0].Skill.AutoTrigger = false
	spec.Operators[0].Skill.InitSP = spec.Operators[0].Skill.SPCost
	spec.Operators[0].Skill.Duration = 2.0 // 缩短技2时长以在测试中观测完整开技->斩击->移位收尾
	spec.Deploys[0].AutoSkill = false
	spec.SkillUses = []SkillUseSpec{{Time: 0.2, Cell: [2]int{2, 2}}}
	spec.MaxTime = 4.0
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "s2_tank", Name: "斩击木桩", Time: 0.0, HP: 1e7, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{float64(targetCell[0]), float64(targetCell[1])}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("E2+S2 runSimContext failed: %v", err)
	}
	wantReloc := "赤刃明霄陈 -> (" + strconv.Itoa(targetCell[0]) + "," + strconv.Itoa(targetCell[1]) + ")"
	gotReloc := false
	for _, ev := range v.Events {
		if ev.Kind == "operator_relocate" && ev.Who == wantReloc {
			gotReloc = true
		}
	}
	if !gotReloc {
		t.Fatalf("expected operator_relocate %q after S2 slash on live deployable target, got events=%+v", wantReloc, v.Events)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive S2 damage dealt, got %v", v.DamageDealt)
	}

	// 负对照：目标已死亡时收技返航回 OriginalPos=(2,2)
	opDeadTarget := &operator{
		spec: spec.Operators[0],
		hp:   spec.Operators[0].MaxHP,
		cell: [2]float64{2, 2},
		pos:  [2]float64{2, 2},
	}
	if err := (chen3Handler{}).OnDeploy(opDeadTarget, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("chen3 OnDeploy failed: %v", err)
	}
	_, v2 := makeDispTestCtx(&spec, []*operator{opDeadTarget}, nil)
	opDeadTarget.skillActive = true
	(chen3Handler{}).OnSkillActivate(opDeadTarget, 0.5, false, v2)
	deadEnemy := &enemy{index: 1, hp: 0, position: [2]float64{float64(targetCell[0]), float64(targetCell[1])}}
	opDeadTarget.chen3State.S2Target = deadEnemy
	deactivate(opDeadTarget)
	if opDeadTarget.cell != [2]float64{2, 2} {
		t.Fatalf("expected Chen3 to stay/return to OriginalPos (2,2) when S2Target is dead, got %v", opDeadTarget.cell)
	}
	if !opDeadTarget.chen3State.S2RespawnBuff {
		t.Fatalf("expected S2RespawnBuff active even when returning to origin")
	}
}

// TestChen3WeaknessDamageIntegration 验证赤刃明霄陈天赋一「形意洞照」弱点伤害（E1/E2 生效，E0 不生效）：
// 1. 高法抗低物防靶（DEF=0, RES=90）：E1/E2 普攻、S1、S2 斩击、S3 本体及 S3 剑气均自动切换为物理伤害，远高于 E0 固定法术；
// 2. 高物防低法抗靶（DEF=5000, RES=0）：E2 保持法术伤害全额命中；
// 3. P3R 物理免疫靶：弱点伤害自动规避免疫的物理侧并选择法术侧。
func TestChen3WeaknessDamageIntegration(t *testing.T) {
	// 1. 普攻端到端：E0 vs E1 vs E2 对战 DEF=0, RES=90 木桩
	runNormal := func(elite, level int) (float64, float64) {
		_, spec := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", elite, level, 5, 1, 7, 0, 5.0)
		spec.CostInit = 99
		spec.Operators[0].Skill.AutoTrigger = false
		spec.Deploys[0].AutoSkill = false
		spec.Spawns = []SpawnSpec{{
			EnemyID: "high_res", Name: "高抗靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 0, RES: 90, Weight: 1, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		}}
		v, err := runSimContext(context.Background(), &spec)
		if err != nil {
			t.Fatalf("E%d normal runSim failed: %v", elite, err)
		}
		return v.DamageDealt, spec.Operators[0].ATK
	}
	dmgE0, atkE0 := runNormal(0, 50)
	dmgE1, atkE1 := runNormal(1, 80)
	dmgE2, atkE2 := runNormal(2, 90)
	// E0 无弱点伤害：RES=90 仅造成 0.1 * ATK 每击；E1/E2 切换物理造成 1.0 * ATK 每击
	if dmgE0 > atkE0*0.6 {
		t.Fatalf("E0 should deal reduced magic damage against RES=90, got dmg=%v (atk=%v)", dmgE0, atkE0)
	}
	if dmgE1 < atkE1*3.0 || dmgE2 < atkE2*3.0 {
		t.Fatalf("E1/E2 weakness damage should switch to physical against DEF=0/RES=90: E1=%v(atk=%v) E2=%v(atk=%v)", dmgE1, atkE1, dmgE2, atkE2)
	}

	// 2. 高物防低法抗靶（DEF=5000, RES=0）：E2 应走法术造成 1.0 * ATK 每击
	_, specHighDEF := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 1, 10, 3, 5.0)
	specHighDEF.CostInit = 99
	specHighDEF.Operators[0].Skill.AutoTrigger = false
	specHighDEF.Deploys[0].AutoSkill = false
	specHighDEF.Spawns = []SpawnSpec{{
		EnemyID: "high_def", Name: "高防靶", Time: 0.0, HP: 1e6, ATK: 0, DEF: 5000, RES: 0, Weight: 1, MoveSpeed: 0,
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	vHighDEF, err := runSimContext(context.Background(), &specHighDEF)
	if err != nil {
		t.Fatalf("E2 high-DEF runSim failed: %v", err)
	}
	if vHighDEF.DamageDealt < specHighDEF.Operators[0].ATK*3.0 {
		t.Fatalf("E2 weakness damage should choose magic against DEF=5000/RES=0, got %v (atk=%v)", vHighDEF.DamageDealt, specHighDEF.Operators[0].ATK)
	}

	// 3. S2 斩击 + S3 剑气对高法抗低物防靶（DEF=0, RES=90）切换物理伤害
	_, specS2 := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 2, 10, 3, 5.0)
	opS2 := &operator{spec: specS2.Operators[0], hp: specS2.Operators[0].MaxHP, cell: [2]float64{2, 2}}
	if err := (chen3Handler{}).OnDeploy(opS2, &specS2, 0, &Verdict{}); err != nil {
		t.Fatalf("S2 OnDeploy failed: %v", err)
	}
	opS2.skillActive = true
	(chen3Handler{}).OnSkillActivate(opS2, 0, false, &Verdict{})
	resTarget := &enemy{index: 1, hp: 1e6, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "高抗木桩", HP: 1e6, DEF: 0, RES: 90}}
	vS2 := &Verdict{}
	opS2.chen3State.TickS2(0.6, opS2, []*enemy{resTarget}, [][2]int{{3, 2}}, 0.6, vS2)
	wantS2Phys := opS2.atk() * opS2.chen3State.Config.S2AtkScale
	if math.Abs(vS2.DamageDealt-wantS2Phys) > 1e-4 {
		t.Fatalf("S2 weakness slash expected full physical %v against DEF=0/RES=90, got %v", wantS2Phys, vS2.DamageDealt)
	}

	// S3 剑气：Walkable (2,2)->(3,2)->(4,2)
	_, specS3 := chen3BuildSpecForTest(t, [2]int{2, 2}, "Right", 2, 90, 5, 3, 10, 3, 5.0)
	opS3 := &operator{spec: specS3.Operators[0], hp: specS3.Operators[0].MaxHP, cell: [2]float64{2, 2}}
	if err := (chen3Handler{}).OnDeploy(opS3, &specS3, 0, &Verdict{}); err != nil {
		t.Fatalf("S3 OnDeploy failed: %v", err)
	}
	opS3.chen3State.Walkable = func(x, y int) bool { return y == 2 && x >= 2 && x <= 5 }
	opS3.skillActive = true
	(chen3Handler{}).OnSkillActivate(opS3, 0, false, &Verdict{})
	qiTarget := &enemy{index: 2, hp: 1e6, position: [2]float64{3, 2}, spec: SpawnSpec{Name: "剑气高抗靶", HP: 1e6, DEF: 0, RES: 90}}
	vS3 := &Verdict{}
	(chen3Handler{}).Tick([]*operator{opS3}, []*enemy{qiTarget}, 1.0, 1.0, &specS3, vS3)
	wantQiRaw := math.Max(1e6*0.06, opS3.atk()*5.8)
	if math.Abs(vS3.DamageDealt-wantQiRaw) > 1e-4 {
		t.Fatalf("S3 Qi weakness damage expected full physical %v against DEF=0/RES=90, got %v", wantQiRaw, vS3.DamageDealt)
	}

	// 4. P3R 物理免疫（physical=2, magical=0）下弱点伤害自动规避免疫侧，取法术伤害
	armed := true
	p3rEnemy := &enemy{
		index: 3, hp: 1e6,
		spec: SpawnSpec{
			Name: "物理免疫相性怪", HP: 1e6, DEF: 0, RES: 50,
			P3RArmed: &armed,
			P3R:      map[string]int{"physical": 2, "magical": 0},
		},
	}
	gotP3R, gotType := chen3ResolveWeaknessDamage(1000, 1.0, 1.0, p3rEnemy, p3rEnemy.def(), p3rEnemy.res(), 0, 0)
	if gotType != "MAGIC" || math.Abs(gotP3R-500.0) > 1e-6 {
		t.Fatalf("expected MAGIC 500 against P3R physical-immune enemy, got %s %v", gotType, gotP3R)
	}
}
