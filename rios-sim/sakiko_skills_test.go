package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func buildSakikoCustomSpecForTest(t *testing.T, elite, level, pot, skill, skillLvl, modLevel int, autoSkill bool, skillTimes []float64, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)

	modField := ""
	if modLevel > 0 {
		modField = fmt.Sprintf(`,"module":"uniequip_002_oblvns","module_level":%d`, modLevel)
	}
	mainSkill := skillLvl
	mastery := 0
	if skillLvl > 7 {
		mainSkill = 7
		mastery = skillLvl - 7
	}
	rosterJSON := fmt.Sprintf(
		`[{"name":"丰川祥子","charId":"char_4182_oblvns","elite":%d,"level":%d,"potential":%d,"mainSkillLvl":%d,"mastery":{"skchr_oblvns_1":%d,"skchr_oblvns_2":%d,"skchr_oblvns_3":%d}%s}]`,
		elite, level, pot, mainSkill, mastery, mastery, mastery, modField,
	)
	rosterPath := writeTempRoster(t, rosterJSON)

	plan := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":   "丰川祥子",
				"position":   []int{2, 2},
				"direction":  "Right",
				"skill":      skill,
				"auto_skill": autoSkill,
				"time":       0.0,
			},
		},
	}
	if len(skillTimes) > 0 {
		var uses []map[string]any
		for _, tm := range skillTimes {
			uses = append(uses, map[string]any{
				"operator": "丰川祥子",
				"time":     tm,
			})
		}
		plan["skills"] = uses
	}
	planBlob, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}

	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Difficulty:  "NORMAL",
		MaxTime:     maxTime,
		Plan:        planBlob,
		Roster:      json.RawMessage(`"` + strings.ReplaceAll(rosterPath, `\`, `\\`) + `"`),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull sakiko failed: %v", err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal built spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal built spec: %v", err)
	}
	for i := range spec.Spawns {
		if spec.Spawns[i].CountVisibility == nil {
			spec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
		}
	}
	spec.CostInit = 99
	return built, spec
}

func TestSakikoBaseNotesWithoutModuleAllElites(t *testing.T) {
	cases := []struct {
		elite      int
		level      int
		wantMaxCnt int
		wantDefPen float64
		wantResPen float64
		wantFever  float64
	}{
		{elite: 0, level: 50, wantMaxCnt: 10, wantDefPen: 0.0, wantResPen: 0.0, wantFever: 1},
		{elite: 1, level: 60, wantMaxCnt: 10, wantDefPen: 0.025, wantResPen: 0.015, wantFever: 2},
		{elite: 2, level: 60, wantMaxCnt: 10, wantDefPen: 0.03, wantResPen: 0.02, wantFever: 3},
	}

	for _, tc := range cases {
		built, spec := buildSakikoCustomSpecForTest(t, tc.elite, tc.level, 1, 1, 7, 0, false, nil, 12.0)
		if len(built.Spec.Placeholders) != 0 || len(spec.Operators[0].Placeholders) != 0 {
			t.Fatalf("E%d no-module expected 0 placeholders, got spec=%+v op=%+v", tc.elite, built.Spec.Placeholders, spec.Operators[0].Placeholders)
		}
		src := spec.Operators[0].SakikoSource
		if src == nil || !src.ConsumerImplemented || src.HasExactModuleNotes || src.RangedDamageNoPenalty {
			t.Fatalf("E%d no-module source flags mismatch: %+v", tc.elite, src)
		}
		if src.MaxNoteCount != tc.wantMaxCnt || src.DefPenetrateRatio != tc.wantDefPen || src.MagicResistPenetrateRatio != tc.wantResPen || src.Talent2FeverCount != tc.wantFever {
			t.Fatalf("E%d no-module talent values mismatch: got %+v", tc.elite, src)
		}

		// 验证远程 80% 惩罚生效（RangedDamageNoPenalty == false）
		op := &operator{spec: spec.Operators[0], hp: spec.Operators[0].MaxHP, cell: [2]float64{2, 2}}
		_ = (sakikoHandler{}).OnDeploy(op, &spec, 0, &Verdict{})
		rangedTarget := &enemy{index: 1, spec: SpawnSpec{Name: "远程靶", DEF: 100, RES: 0}, hp: 5000, position: [2]float64{4, 2}}
		if got := op.sakikoRangedScaleFor(rangedTarget, false, nil); math.Abs(got-0.8) > 1e-9 {
			t.Fatalf("E%d no-module expected ranged scale 0.8, got %f", tc.elite, got)
		}
		if got := op.sakikoRangedScaleFor(rangedTarget, true, nil); math.Abs(got-0.8) > 1e-9 {
			t.Fatalf("E%d no-module expected skill ranged scale 0.8 without Mod 2/3, got %f", tc.elite, got)
		}

		// 端到端运行击杀目标
		spec.Spawns = []SpawnSpec{
			{
				EnemyID: "dummy", Name: "木桩", Time: 0.1, HP: 600, ATK: 0, DEF: 100, RES: 0,
				MoveSpeed: 0.5, Interval: 2.0, DamageType: "PHYSICAL",
				Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{3.5, 2.0}, {2.5, 2.0}}, Length: 1.0}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
		}
		verdict, err := runSimContext(context.Background(), &spec)
		if err != nil {
			t.Fatalf("E%d no-module runSim failed: %v", tc.elite, err)
		}
		if verdict.DamageDealt <= 0 {
			t.Fatalf("E%d no-module expected positive damage dealt", tc.elite)
		}
	}
}

func TestSakikoSkill1ChargesAutoTriggerAndTieredArtsDamage(t *testing.T) {
	built, spec := buildSakikoCustomSpecForTest(t, 2, 60, 5, 1, 10, 3, false, nil, 18.0)
	if len(built.Spec.Placeholders) != 0 {
		t.Fatalf("S1 expected 0 placeholders, got %+v", built.Spec.Placeholders)
	}
	src := spec.Operators[0].SakikoSource
	if src.SkillSPCost != 3 || src.SkillMaxCharge != 2 {
		t.Fatalf("S1 M3 expected spCost=3 maxCharge=2, got cost=%.1f charge=%d", src.SkillSPCost, src.SkillMaxCharge)
	}
	wantScales := [8]float64{1.0, 0.92, 0.75, 0.58, 0.42, 0.33, 0.17, 0.05}
	st := newSakikoRuntimeState(src)
	for i, w := range wantScales {
		if math.Abs(st.S1Scales[i]-w) > 1e-9 {
			t.Fatalf("S1 M3 scale[%d] expected %.2f, got %.2f", i, w, st.S1Scales[i])
		}
	}

	// auto_skill=false 且无手动 skills：依赖 2 层充能满（6 SP）自动释放一次，剩余 1 层（3 SP）
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "s1_target", Name: "高甲低抗靶", Time: 0.1, HP: 8000, ATK: 0, DEF: 2000, RES: 0,
			MoveSpeed: 0.05, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{3.0, 2.0}, {2.5, 2.0}}, Length: 0.5}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	verdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("S1 runSim failed: %v", err)
	}
	s1Casts := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "sakiko_s1_cast" {
			s1Casts++
		}
	}
	if s1Casts < 2 {
		t.Fatalf("expected S1 auto-trigger at max charges (>=2 casts in 18s), got %d", s1Casts)
	}
	if verdict.DamageDealt < 2000 {
		t.Fatalf("expected S1 tiered arts damage to bypass 2000 DEF and deal >2000 dmg, got %.1f", verdict.DamageDealt)
	}
}

func TestSakikoSkill2TimbreTogglePassThroughAndFeverDoubleHit(t *testing.T) {
	built, spec := buildSakikoCustomSpecForTest(t, 2, 60, 5, 2, 10, 3, false, []float64{8.0}, 20.0)
	if len(built.Spec.Placeholders) != 0 {
		t.Fatalf("S2 expected 0 placeholders, got %+v", built.Spec.Placeholders)
	}
	src := spec.Operators[0].SakikoSource
	if math.Abs(src.SkillBlackboard["attack@atk"]-1.1) > 1e-9 || math.Abs(src.SkillBlackboard["attack@attack_speed"]-140) > 1e-9 {
		t.Fatalf("S2 M3 blackboard mismatch: %+v", src.SkillBlackboard)
	}

	// 单元测试：钢琴 +110% ATK，切换风琴 +140 ASPD，Fever 二连击发射 2 枚音符
	op := &operator{spec: spec.Operators[0], hp: spec.Operators[0].MaxHP, cell: [2]float64{2, 2}}
	_ = (sakikoHandler{}).OnDeploy(op, &spec, 0, &Verdict{})
	baseATK := op.spec.ATK
	pianoATK := op.atk()
	if math.Abs(pianoATK-baseATK*2.1) > 1e-6 {
		t.Fatalf("S2 Piano expected ATK=%.2f (2.1x), got %.2f", baseATK*2.1, pianoATK)
	}
	pianoIv, err := op.intervalForEnemies(nil)
	if err != nil {
		t.Fatalf("piano intervalForEnemies failed: %v", err)
	}

	// 切换至风琴音色
	vUnit := &Verdict{}
	op.sakikoOnSkillActivate(1.0, vUnit)
	if op.sakikoState.Timbre != sakikoTimbreOrgan {
		t.Fatalf("expected Organ timbre after toggle, got %v", op.sakikoState.Timbre)
	}
	organATK := op.atk()
	if math.Abs(organATK-baseATK) > 1e-6 {
		t.Fatalf("S2 Organ expected base ATK=%.2f, got %.2f", baseATK, organATK)
	}
	organIv, err := op.intervalForEnemies(nil)
	if err != nil {
		t.Fatalf("organ intervalForEnemies failed: %v", err)
	}
	if organIv >= pianoIv*0.5 {
		t.Fatalf("S2 Organ (+140 ASPD) expected much faster interval than Piano: organ=%.4f piano=%.4f", organIv, pianoIv)
	}

	// Fever 期间二连击验证
	op.sakikoState.FeverActive = true
	op.sakikoState.FeverTimer = sakikoFeverDuration
	eTarget := &enemy{index: 1, spec: SpawnSpec{Name: "靶", DEF: 0, RES: 0}, hp: 5000, position: [2]float64{3.0, 2.0}}
	before := len(op.sakikoState.Notes)
	sakikoExecuteAttack(op, []*enemy{eTarget}, []*enemy{eTarget}, 2.0, vUnit)
	if len(op.sakikoState.Notes)-before != 2 {
		t.Fatalf("S2 during Fever expected 2 notes (double hit), got %d", len(op.sakikoState.Notes)-before)
	}

	// 端到端运行：S2 钢琴穿过两个敌人 + t=8s 切换风琴
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "front", Name: "前排靶", Time: 0.1, HP: 30000, ATK: 0, DEF: 100, RES: 0,
			MoveSpeed: 0.05, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{3.0, 2.0}, {2.6, 2.0}}, Length: 0.4}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "back", Name: "后排靶", Time: 0.1, HP: 30000, ATK: 0, DEF: 100, RES: 0,
			MoveSpeed: 0.05, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{3.6, 2.0}, {3.2, 2.0}}, Length: 0.4}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	verdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("S2 runSim failed: %v", err)
	}
	toggles := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "sakiko_s2_toggle" {
			toggles++
		}
	}
	if toggles < 1 || verdict.DamageDealt <= 0 {
		t.Fatalf("expected S2 toggle>=1 and positive damage, got toggles=%d dmg=%.1f", toggles, verdict.DamageDealt)
	}
}

func TestSakikoSkill3ExpandedRangeDualTargetingAndFeverDeathPrevention(t *testing.T) {
	built, spec := buildSakikoCustomSpecForTest(t, 2, 60, 5, 3, 10, 3, true, nil, 30.0)
	if len(built.Spec.Placeholders) != 0 {
		t.Fatalf("S3 expected 0 placeholders, got %+v", built.Spec.Placeholders)
	}
	src := spec.Operators[0].SakikoSource
	if src.SkillRangeID != "3-21" || len(src.SkillRangeAbsCells) != 16 {
		t.Fatalf("S3 expected rangeId=3-21 with 16 abs cells (15+self), got id=%q len=%d", src.SkillRangeID, len(src.SkillRangeAbsCells))
	}
	if math.Abs(src.SkillBlackboard["attack@atk_scale"]-2.2) > 1e-9 {
		t.Fatalf("S3 M3 expected attack@atk_scale=2.2, got %+v", src.SkillBlackboard)
	}

	// 1. 范围扩大 + 双音色极值索敌验证（钢琴追法抗最高、风琴追防御最高）
	op := &operator{spec: spec.Operators[0], hp: spec.Operators[0].MaxHP, cell: [2]float64{2, 2}}
	_ = (sakikoHandler{}).OnDeploy(op, &spec, 0, &Verdict{})
	baseRangeLen := len(op.targetRange())
	op.skillActive = true
	op.skillTimer = 25.0
	s3RangeLen := len(op.targetRange())
	if s3RangeLen <= baseRangeLen {
		t.Fatalf("S3 expected expanded targetRange: base=%d s3=%d", baseRangeLen, s3RangeLen)
	}

	highResEnemy := &enemy{index: 10, spec: SpawnSpec{Name: "高法抗靶", DEF: 100, RES: 80}, hp: 5000, position: [2]float64{3.0, 4.0}}  // (3,4) 仅在 3-21 扩大范围内
	highDefEnemy := &enemy{index: 20, spec: SpawnSpec{Name: "高防御靶", DEF: 1500, RES: 10}, hp: 5000, position: [2]float64{3.0, 0.0}} // (3,0) 仅在 3-21 扩大范围内
	vUnit := &Verdict{}
	sakikoExecuteAttack(op, []*enemy{highResEnemy}, []*enemy{highResEnemy, highDefEnemy}, 1.0, vUnit)
	if len(op.sakikoState.Notes) != 4 {
		t.Fatalf("S3 expected 4 notes (2 Piano + 2 Organ), got %d", len(op.sakikoState.Notes))
	}
	pianoCount, organCount := 0, 0
	for _, n := range op.sakikoState.Notes {
		switch n.kind {
		case "s3_piano":
			pianoCount++
			if n.dmgType != "PHYSICAL" || n.target != highResEnemy.index {
				t.Fatalf("S3 piano note expected PHYSICAL targeting highest-RES enemy %d, got type=%s target=%d", highResEnemy.index, n.dmgType, n.target)
			}
		case "s3_organ":
			organCount++
			if n.dmgType != "MAGIC" || n.target != highDefEnemy.index {
				t.Fatalf("S3 organ note expected MAGIC targeting highest-DEF enemy %d, got type=%s target=%d", highDefEnemy.index, n.dmgType, n.target)
			}
		}
	}
	if pianoCount != 2 || organCount != 2 {
		t.Fatalf("S3 expected 2 piano + 2 organ notes, got piano=%d organ=%d", pianoCount, organCount)
	}

	// 2. Fever 期间 Ave Mujica 成员免死，Fever 结束后自动退场
	simTime := 5.0
	ops := []*operator{op}
	op.sim = &simCtx{time: &simTime, objs: &ops, verdict: vUnit}
	op.sakikoState.FeverActive = true
	op.sakikoState.FeverTimer = 0.5
	op.hurt(999999)
	if !op.alive() || op.hp != 1 || !op.sakikoFeverDeathPrevented || op.sakikoState.FeverDeathPreventions != 1 {
		t.Fatalf("S3 Fever death prevention failed: alive=%v hp=%.1f prevented=%v count=%d",
			op.alive(), op.hp, op.sakikoFeverDeathPrevented, op.sakikoState.FeverDeathPreventions)
	}
	// 推进 Fever 结束
	sakikoRuntimeTick(ops, nil, 0.6, 5.6, &spec, vUnit)
	if op.alive() || !op.retreated || op.sakikoState.FeverRetreats != 1 {
		t.Fatalf("S3 expected retreat after Fever ends: alive=%v retreated=%v retreats=%d",
			op.alive(), op.retreated, op.sakikoState.FeverRetreats)
	}

	// 3. 端到端 BuildSpecFull -> runSim 完整验证
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "boss_res", Name: "高抗靶", Time: 0.1, HP: 12000, ATK: 0, DEF: 200, RES: 70,
			MoveSpeed: 0.05, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{3.0, 2.0}, {2.6, 2.0}}, Length: 0.4}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	verdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("S3 E2E runSim failed: %v", err)
	}
	s3Starts := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "sakiko_s3_start" {
			s3Starts++
		}
	}
	if s3Starts < 1 || verdict.DamageDealt <= 0 {
		t.Fatalf("S3 E2E expected s3_start>=1 and positive damage, got starts=%d dmg=%.1f", s3Starts, verdict.DamageDealt)
	}
}
