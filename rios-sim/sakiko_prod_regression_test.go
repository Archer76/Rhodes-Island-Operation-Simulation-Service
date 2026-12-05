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

func buildSakikoProdSpecForTest(t *testing.T, pos [2]int, dir string, skill int, autoSkill bool, modLevel int, skillTimes []float64, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)

	modField := ""
	if modLevel > 0 {
		modField = `,"module":"uniequip_002_oblvns","module_level":` + string(rune('0'+modLevel))
	}
	rosterJSON := `[{"name":"丰川祥子","charId":"char_4182_oblvns","elite":2,"level":60,"potential":5,"mainSkillLvl":7,"mastery":{"skchr_oblvns_1":3,"skchr_oblvns_2":3,"skchr_oblvns_3":3}` + modField + `}]`
	rosterPath := writeTempRoster(t, rosterJSON)

	plan := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":   "丰川祥子",
				"position":   []int{pos[0], pos[1]},
				"direction":  dir,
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
	return built, spec
}

func TestSakikoProductionSourceAssemblyAndSkillGaps(t *testing.T) {
	// 1. Mod 2 与 Mod 3 动态装配数值校验（不手填 defaultSakikoSource）
	_, spec2 := buildSakikoProdSpecForTest(t, [2]int{3, 2}, "Right", 1, false, 2, nil, 10.0)
	s2 := spec2.Operators[0].SakikoSource
	if s2 == nil || !s2.ConsumerImplemented || !s2.HasExactModuleNotes || !s2.RangedDamageNoPenalty {
		t.Fatalf("expected Mod 2 SakikoSource ConsumerImplemented=true, got %+v", s2)
	}
	if s2.MaxNoteCount != 12 || s2.DefPenetrateRatio != 0.04 || s2.MagicResistPenetrateRatio != 0.02 {
		t.Fatalf("Mod 2 SakikoSource values mismatch: %+v", s2)
	}

	built3, spec3 := buildSakikoProdSpecForTest(t, [2]int{3, 2}, "Right", 1, false, 3, nil, 10.0)
	s3 := spec3.Operators[0].SakikoSource
	if s3 == nil || !s3.ConsumerImplemented || s3.DefPenetrateRatio != 0.05 || s3.MagicResistPenetrateRatio != 0.025 {
		t.Fatalf("Mod 3 SakikoSource values mismatch: %+v", s3)
	}
	if len(built3.Spec.Placeholders) != 0 || len(spec3.Operators[0].Placeholders) != 0 {
		t.Fatalf("expected 0 placeholders for Mod 3 non-skill basic/note config, got spec=%+v op=%+v",
			built3.Spec.Placeholders, spec3.Operators[0].Placeholders)
	}

	// 2. Mod 1 未解锁音符升级来源时：使用基础天赋一音符与远程 80% 惩罚，ConsumerImplemented=true 且 0 缺口
	built1, spec1 := buildSakikoProdSpecForTest(t, [2]int{3, 2}, "Right", 1, false, 1, nil, 10.0)
	s1 := spec1.Operators[0].SakikoSource
	if s1 == nil || !s1.ConsumerImplemented || s1.HasExactModuleNotes || s1.RangedDamageNoPenalty {
		t.Fatalf("Mod 1 expected ConsumerImplemented=true HasExactModuleNotes=false RangedDamageNoPenalty=false, got %+v", s1)
	}
	if s1.MaxNoteCount != 10 || s1.DefPenetrateRatio != 0.03 || s1.MagicResistPenetrateRatio != 0.02 {
		t.Fatalf("Mod 1 base Talent1 values mismatch: %+v", s1)
	}
	if len(built1.Spec.Placeholders) != 0 || len(spec1.Operators[0].Placeholders) != 0 {
		t.Fatalf("expected 0 placeholders for Mod 1, got spec=%+v op=%+v", built1.Spec.Placeholders, spec1.Operators[0].Placeholders)
	}
	if _, err := runSimContext(context.Background(), &spec1); err != nil {
		t.Fatalf("expected Mod 1 to run cleanly, got %v", err)
	}

	// 3. S1/S2/S3 触发时全部 0 缺口通过端到端运行
	for _, tc := range []struct {
		slot       int
		auto       bool
		skillTimes []float64
	}{
		{slot: 1, auto: true},
		{slot: 2, auto: false, skillTimes: []float64{3.0}},
		{slot: 3, auto: true},
	} {
		built, s := buildSakikoProdSpecForTest(t, [2]int{3, 2}, "Right", tc.slot, tc.auto, 3, tc.skillTimes, 10.0)
		if len(built.Spec.Placeholders) != 0 || len(s.Operators[0].Placeholders) != 0 {
			t.Fatalf("slot %d expected 0 placeholders, got spec=%+v op=%+v", tc.slot, built.Spec.Placeholders, s.Operators[0].Placeholders)
		}
		if _, err := runSimContext(context.Background(), &s); err != nil {
			t.Fatalf("slot %d expected clean run, got %v", tc.slot, err)
		}
	}

	// 4. 负对照：未知技能黑板键仍触发未登记键审计缺口
	unknownSrc := defaultSakikoSource()
	unknownSrc.Slot = 1
	unknownSrc.SkillID = "skchr_oblvns_1"
	unknownSrc.SkillBlackboard = map[string]float64{"atk_scale": 1.0, "mystery_untracked_key": 42}
	unknownGaps := sakikoRemainingGapsFromSpec(unknownSrc, "丰川祥子", 0, true)
	if len(unknownGaps) != 1 || unknownGaps[0].ID != "sakiko.skill.unknown_key.mystery_untracked_key" {
		t.Fatalf("expected unknown blackboard key gap, got %+v", unknownGaps)
	}
	_ = errors.New("")
	_ = mechanisms.Gap{}
}

func TestSakikoProductionNoteTurnAndMixedLaunchIndexEndToEnd(t *testing.T) {
	// 通过 BuildSpecFull -> runSim 端到端验证（不手填 SakikoSource，不清空 Placeholders）：
	// 1. 先有目标 launch 再无目标 launchSine 混合发射时，sakikoSineBindings 下标严格对齐 note id；
	// 2. 追踪态使用 sakiko_note_turn 转向与碰撞核，远距目标不会在 t-born>=0.2s 时瞬移命中，而是在飞行到达碰撞半径后命中。
	_, spec := buildSakikoProdSpecForTest(t, [2]int{2, 2}, "Right", 1, false, 3, nil, 15.0)
	spec.CostInit = 99

	// 校验单独转向耗时：向偏轴移动敌人发射，前 0.3s（> 0.2s 旧阈值）不得命中，随转向逼近后命中
	opSpec := spec.Operators[0]
	op := &operator{
		spec: opSpec,
		hp:   opSpec.MaxHP,
		cell: [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
	}
	if err := (sakikoHandler{}).OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	// 先发 1 枚有目标音符 (id=0)，再发 1 枚无目标正弦音符 (id=1)，再发 1 枚有目标音符 (id=2)，再发 1 枚无目标正弦音符 (id=3)
	targetedEnemy := &enemy{
		index:    100,
		spec:     SpawnSpec{Name: "偏轴靶", DEF: 50, RES: 0},
		hp:       2000,
		position: [2]float64{4.0, 3.0},
	}
	id0, err := op.sakikoStore.launch(0.0, targetedEnemy.index, 700, 1.0)
	if err != nil || id0 != 0 {
		t.Fatalf("launch 0 failed: id=%d err=%v", id0, err)
	}
	op.setSakikoSineBinding(id0, nil)
	op.initSakikoNoteMotion(id0, true, op.cell, targetedEnemy.position, false)

	b1, err := op.sakikoStore.launchSine(0.0, op.cell, [2]float64{1, 0}, true, 700, 1.0)
	if err != nil || b1.id != 1 {
		t.Fatalf("launchSine 1 failed: %v", err)
	}
	op.setSakikoSineBinding(b1.id, b1)
	op.initSakikoNoteMotion(b1.id, false, op.cell, [2]float64{op.cell[0] + 1, op.cell[1]}, true)

	id2, err := op.sakikoStore.launch(0.0, targetedEnemy.index, 700, 1.0)
	if err != nil || id2 != 2 {
		t.Fatalf("launch 2 failed: id=%d err=%v", id2, err)
	}
	op.setSakikoSineBinding(id2, nil)
	op.initSakikoNoteMotion(id2, true, op.cell, targetedEnemy.position, false)

	b3, err := op.sakikoStore.launchSine(0.0, op.cell, [2]float64{1, 0}, false, 700, 1.0)
	if err != nil || b3.id != 3 {
		t.Fatalf("launchSine 3 failed: %v", err)
	}
	op.setSakikoSineBinding(b3.id, b3)
	op.initSakikoNoteMotion(b3.id, false, op.cell, [2]float64{op.cell[0] + 1, op.cell[1]}, false)

	if len(op.sakikoSineBindings) != 4 || op.getSakikoSineBinding(0) != nil || op.getSakikoSineBinding(1) != b1 || op.getSakikoSineBinding(2) != nil || op.getSakikoSineBinding(3) != b3 {
		t.Fatalf("sakikoSineBindings index alignment broken: %+v", op.sakikoSineBindings)
	}

	// 推进到 t=0.25s（已超过旧 0.2s 阈值）：由于 targetedEnemy 距离 > 2 格，转向飞行中不应提前命中
	vUnit := &Verdict{}
	enemiesUnit := []*enemy{targetedEnemy}
	dt := 1.0 / 30.0
	tNow := 0.0
	for frame := 0; frame < 8; frame++ {
		tNow += dt
		sakikoTick([]*operator{op}, enemiesUnit, dt, tNow, vUnit)
	}
	if op.sakikoStore.notes[0].state.phase != sakikoNoteTracking {
		t.Fatalf("expected note 0 still tracking at t=%.2f, got phase=%d", tNow, op.sakikoStore.notes[0].state.phase)
	}
	if targetedEnemy.hp != 2000 {
		t.Fatalf("note should not hit at t=%.2f before reaching collision radius, hp=%f", tNow, targetedEnemy.hp)
	}
	// 继续推进直到转向飞抵命中，同时放置远端目标在 id=3 正弦路径附近以验证混合索引的正弦绑定正常索敌命中
	sineCatchEnemy := &enemy{
		index:    101,
		spec:     SpawnSpec{Name: "正弦接住靶", DEF: 0, RES: 0},
		hp:       2000,
		position: [2]float64{3.3, 1.85},
	}
	enemiesUnit = append(enemiesUnit, sineCatchEnemy)
	for frame := 0; frame < 120 && (op.sakikoStore.notes[0].state.phase != sakikoNoteRemoved || op.sakikoStore.notes[3].state.phase != sakikoNoteRemoved); frame++ {
		tNow += dt
		sakikoTick([]*operator{op}, enemiesUnit, dt, tNow, vUnit)
	}
	if op.sakikoStore.notes[0].state.phase != sakikoNoteRemoved || op.sakikoStore.notes[3].state.phase != sakikoNoteRemoved {
		t.Fatalf("expected both targeted note 0 and mixed sine note 3 to hit and remove, phases=(%d,%d)",
			op.sakikoStore.notes[0].state.phase, op.sakikoStore.notes[3].state.phase)
	}
	if targetedEnemy.hp >= 2000 || sineCatchEnemy.hp >= 2000 {
		t.Fatalf("expected both targets damaged, got hp=(%f, %f)", targetedEnemy.hp, sineCatchEnemy.hp)
	}

	// 端到端 BuildSpecFull -> runSim：先有目标攻击、再空场触发正弦持续攻击、再有目标入场混合交战
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "sakiko_early", Name: "先遣靶", Time: 0.1, HP: 900, ATK: 0, DEF: 50, RES: 0,
			MoveSpeed: 1.0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{4.0, 2.0}, {2.5, 2.0}}, Length: 1.5}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "sakiko_late", Name: "侧移靶", Time: 5.0, HP: 1200, ATK: 0, DEF: 50, RES: 0,
			MoveSpeed: 1.0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{4.0, 2.4}, {4.0, 2.0}, {2.5, 2.0}}, Length: 1.9}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	verdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("BuildSpecFull -> runSim failed: %v", err)
	}
	launches, acquires, hits, kills := 0, 0, 0, 0
	for _, ev := range verdict.Events {
		switch ev.Kind {
		case "sakiko_note_launch":
			launches++
		case "sakiko_note_acquire":
			acquires++
		case "sakiko_note_hit":
			hits++
		case "kill":
			kills++
		}
	}
	if launches < 4 || acquires < 2 || hits < 2 || kills != 2 || math.IsNaN(verdict.DamageDealt) || verdict.DamageDealt <= 0 {
		t.Fatalf("unexpected E2E Sakiko battle summary: launches=%d acquires=%d hits=%d kills=%d dmg=%.1f",
			launches, acquires, hits, kills, verdict.DamageDealt)
	}
}
