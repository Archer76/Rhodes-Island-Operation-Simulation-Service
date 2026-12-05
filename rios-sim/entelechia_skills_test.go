package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
)

func buildEntelechiaTrainingSpecForTest(t *testing.T, elite, level, pot, skill, skillLvl int, autoSkill bool, modLevel int, skillTimes []float64, extraDeploys []map[string]any, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)

	modField := ""
	if modLevel > 0 {
		modField = fmt.Sprintf(`,"module":"uniequip_003_etlchi","module_level":%d`, modLevel)
	}
	mastery := ""
	if skillLvl > 7 {
		m := skillLvl - 7
		mastery = fmt.Sprintf(`,"mastery":{"skchr_etlchi_1":%d,"skchr_etlchi_2":%d,"skchr_etlchi_3":%d}`, m, m, m)
	}
	mainLvl := skillLvl
	if mainLvl > 7 {
		mainLvl = 7
	}
	rosterEntries := []string{
		fmt.Sprintf(`{"name":"隐德来希","charId":"char_4010_etlchi","elite":%d,"level":%d,"potential":%d,"mainSkillLvl":%d%s%s}`,
			elite, level, pot, mainLvl, mastery, modField),
	}
	if len(extraDeploys) > 0 {
		rosterEntries = append(rosterEntries,
			`{"name":"米格鲁","charId":"char_122_beagle","elite":1,"level":55,"potential":6,"mainSkillLvl":7}`)
	}
	rosterPath := writeTempRoster(t, "["+strings.Join(rosterEntries, ",")+"]")

	deploys := []map[string]any{
		{
			"operator":   "隐德来希",
			"position":   []int{2, 2},
			"direction":  "Right",
			"skill":      skill,
			"auto_skill": autoSkill,
			"time":       0.0,
		},
	}
	deploys = append(deploys, extraDeploys...)

	plan := map[string]any{
		"stage":   "main_01-07",
		"deploys": deploys,
	}
	if len(skillTimes) > 0 {
		var uses []map[string]any
		for _, tm := range skillTimes {
			uses = append(uses, map[string]any{
				"operator": "隐德来希",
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
		t.Fatalf("BuildSpecFull failed: %v", err)
	}
	raw, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal built spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal built spec: %v", err)
	}
	spec.CostInit = 99
	for i := range spec.Spawns {
		if spec.Spawns[i].CountVisibility == nil {
			spec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
		}
	}
	return built, spec
}

func TestEntelechiaBaseTalentsE0E1E2WithoutModule(t *testing.T) {
	// 1. E0: 无第一天赋与第二天赋，0 缺口，普攻无 DoT/自愈脉冲
	built0, spec0 := buildEntelechiaTrainingSpecForTest(t, 0, 50, 1, 1, 1, false, 0, nil, nil, 8.0)
	if len(built0.Spec.Placeholders) != 0 {
		t.Fatalf("E0 expected 0 placeholders, got %+v", built0.Spec.Placeholders)
	}
	e0 := spec0.Operators[0].EntelechiaSource
	if e0 == nil || !e0.ConsumerImplemented || e0.HasExactModuleTalent || e0.Talent1StealHP != 0 || e0.Talent1DOTValue != 0 || e0.Talent2HealRatio != 0 {
		t.Fatalf("E0 EntelechiaSource mismatch: %+v", e0)
	}
	spec0.Spawns = []SpawnSpec{{
		EnemyID: "e0_dummy", Name: "E0靶", Time: 0.1, HP: 5000, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v0, err := runSimContext(context.Background(), &spec0)
	if err != nil {
		t.Fatalf("E0 runSim failed: %v", err)
	}
	if v0.DamageDealt <= 0 {
		t.Fatalf("E0 expected damage > 0, got %f", v0.DamageDealt)
	}
	for _, ev := range v0.Events {
		if ev.Kind == "entelechia_dot_pulse" || ev.Kind == "entelechia_recovery_pulse" {
			t.Fatalf("E0 should not emit DoT or recovery pulses, got %+v", ev)
		}
	}

	// 2. E1 Pot 1 & Pot 5: 基础萃血（50/900, 100/150 DoT, 5s），无 1s 自愈脉冲，无 T2
	_, spec1p1 := buildEntelechiaTrainingSpecForTest(t, 1, 50, 1, 2, 7, false, 0, nil, nil, 8.0)
	e1p1 := spec1p1.Operators[0].EntelechiaSource
	if e1p1.Talent1StealHP != 50 || e1p1.Talent1StealHPMax != 900 || e1p1.Talent1DOTValue != 100 || e1p1.Talent1DOTDuration != 5 || e1p1.Talent2HealRatio != 0 {
		t.Fatalf("E1 Pot 1 mismatch: %+v", e1p1)
	}
	_, spec1p5 := buildEntelechiaTrainingSpecForTest(t, 1, 50, 5, 2, 7, false, 0, nil, nil, 8.0)
	e1p5 := spec1p5.Operators[0].EntelechiaSource
	if e1p5.Talent1StealHP != 50 || e1p5.Talent1StealHPMax != 900 || e1p5.Talent1DOTValue != 150 || e1p5.Talent1DOTDuration != 5 {
		t.Fatalf("E1 Pot 5 mismatch: %+v", e1p5)
	}
	spec1p5.Spawns = []SpawnSpec{{
		EnemyID: "e1_dummy", Name: "E1靶", Time: 0.1, HP: 20000, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v1, err := runSimContext(context.Background(), &spec1p5)
	if err != nil {
		t.Fatalf("E1 runSim failed: %v", err)
	}
	dotCount1, recCount1 := 0, 0
	for _, ev := range v1.Events {
		if ev.Kind == "entelechia_dot_pulse" {
			dotCount1++
			if ev.Damage == nil || ev.Damage.Raw != 150 {
				t.Fatalf("E1 Pot 5 DoT raw expected 150, got %+v", ev.Damage)
			}
		}
		if ev.Kind == "entelechia_recovery_pulse" {
			recCount1++
		}
	}
	if dotCount1 == 0 || recCount1 != 0 {
		t.Fatalf("E1 expected >0 DoT pulses and 0 recovery pulses, got dot=%d rec=%d", dotCount1, recCount1)
	}

	// 3. E2 无模组 Pot 1 & Pot 5: 基础萃血（75/1350, 200/250 DoT, 5s），有 T2，无 1s 自愈脉冲
	_, spec2p1 := buildEntelechiaTrainingSpecForTest(t, 2, 60, 1, 2, 7, false, 0, nil, nil, 8.0)
	e2p1 := spec2p1.Operators[0].EntelechiaSource
	if e2p1.Talent1StealHP != 75 || e2p1.Talent1StealHPMax != 1350 || e2p1.Talent1DOTValue != 200 || e2p1.Talent2HealRatio != 0.5 || e2p1.Talent2DamageResist != 0.1 {
		t.Fatalf("E2 no-mod Pot 1 mismatch: %+v", e2p1)
	}
	_, spec2p5 := buildEntelechiaTrainingSpecForTest(t, 2, 60, 5, 2, 7, false, 0, nil, nil, 8.0)
	e2p5 := spec2p5.Operators[0].EntelechiaSource
	if e2p5.Talent1DOTValue != 250 || e2p5.Talent2HealRatio != 0.55 || e2p5.Talent2DamageResist != 0.15 {
		t.Fatalf("E2 no-mod Pot 5 mismatch: %+v", e2p5)
	}
	spec2p1.Spawns = []SpawnSpec{{
		EnemyID: "e2_dummy", Name: "E2靶", Time: 0.1, HP: 20000, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}}
	v2, err := runSimContext(context.Background(), &spec2p1)
	if err != nil {
		t.Fatalf("E2 no-mod runSim failed: %v", err)
	}
	dotCount2, recCount2 := 0, 0
	for _, ev := range v2.Events {
		if ev.Kind == "entelechia_dot_pulse" {
			dotCount2++
			if ev.Damage == nil || ev.Damage.Raw != 200 {
				t.Fatalf("E2 Pot 1 DoT raw expected 200, got %+v", ev.Damage)
			}
		}
		if ev.Kind == "entelechia_recovery_pulse" {
			recCount2++
		}
	}
	if dotCount2 == 0 || recCount2 != 0 {
		t.Fatalf("E2 no-mod expected >0 DoT pulses and 0 recovery pulses, got dot=%d rec=%d", dotCount2, recCount2)
	}
}

func TestEntelechiaS1PowerStrikeDoubleHit(t *testing.T) {
	// S1 M3: spCost=2, atk_scale=1.75, 连续攻击两次；验证完整 BuildSpecFull -> runSimContext 0 缺口且伤害显著高于无技能平A
	builtS1, specS1 := buildEntelechiaTrainingSpecForTest(t, 2, 60, 1, 1, 10, true, 3, nil, nil, 15.0)
	if len(builtS1.Spec.Placeholders) != 0 {
		t.Fatalf("S1 expected 0 placeholders, got %+v", builtS1.Spec.Placeholders)
	}
	dummy := SpawnSpec{
		EnemyID: "s1_dummy", Name: "S1靶", Time: 0.1, HP: 100000, ATK: 0, DEF: 0, RES: 0,
		MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
		Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}
	specS1.Spawns = []SpawnSpec{dummy}
	vS1, err := runSimContext(context.Background(), &specS1)
	if err != nil {
		t.Fatalf("S1 runSim failed: %v", err)
	}
	skillProcs := 0
	for _, ev := range vS1.Events {
		if ev.Kind == "skill" && ev.Who == "隐德来希" {
			skillProcs++
		}
	}
	if skillProcs < 2 {
		t.Fatalf("S1 M3 over 15s expected >=2 power-strike triggers, got %d", skillProcs)
	}

	// 对照：S2 不开技（纯平A）
	_, specBase := buildEntelechiaTrainingSpecForTest(t, 2, 60, 1, 2, 10, false, 3, nil, nil, 15.0)
	specBase.Spawns = []SpawnSpec{dummy}
	vBase, err := runSimContext(context.Background(), &specBase)
	if err != nil {
		t.Fatalf("baseline runSim failed: %v", err)
	}
	if vS1.DamageDealt <= vBase.DamageDealt*1.25 {
		t.Fatalf("S1 M3 2-hit 175%% should substantially outdamage plain attacks: s1=%.1f base=%.1f", vS1.DamageDealt, vBase.DamageDealt)
	}
}

func TestEntelechiaS2BloodScythesAndAllyOverlap(t *testing.T) {
	// S2 M3: dur=12s, interval=0.5s (约 24 次切割), atk_scale=1.95, 自身 + 1 名地面友方（米格鲁）
	allyDeploy := []map[string]any{
		{
			"operator":  "米格鲁",
			"position":  []int{4, 2},
			"direction": "Right",
			"skill":     1,
			"time":      0.0,
		},
	}
	builtS2, specS2 := buildEntelechiaTrainingSpecForTest(t, 2, 60, 1, 2, 10, false, 3, []float64{6.0}, allyDeploy, 20.0)
	if len(builtS2.Spec.Placeholders) != 0 {
		t.Fatalf("S2 expected 0 placeholders, got %+v", builtS2.Spec.Placeholders)
	}
	// 放一只在 (3,2) 同时位于隐德来希 (2,2) 与米格鲁 (4,2) 周围 3×3 重叠区，以及一只在 (5,2) 仅在米格鲁周围 3×3（不在隐德来希普攻范围内）
	specS2.Spawns = []SpawnSpec{
		{
			EnemyID: "overlap_enemy", Name: "重叠靶", Time: 0.1, HP: 200000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "ally_only_enemy", Name: "友方侧靶", Time: 0.1, HP: 5000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS2, err := runSimContext(context.Background(), &specS2)
	if err != nil {
		t.Fatalf("S2 runSim failed: %v", err)
	}
	slices := 0
	allyTargetKilled := false
	for _, ev := range vS2.Events {
		if ev.Kind == "entelechia_s2_slice" {
			slices++
		}
		if ev.Kind == "kill" && ev.Who == "友方侧靶" {
			allyTargetKilled = true
		}
	}
	if slices < 20 || slices > 26 {
		t.Fatalf("S2 12s / 0.5s expected ~24 slices, got %d", slices)
	}
	if !allyTargetKilled {
		t.Fatalf("expected second blood scythe on ally at (4,2) to kill 友方侧靶 at (5,2)")
	}
}

func TestEntelechiaS3HeartCandlesAndFloorDamage(t *testing.T) {
	// S3 M3: range=2-5, atk=+135%, aspd=+100, dur=20s, 召唤最多 3 枚心烛，继承 60% 当前生命值，
	// 每次攻击至少造成 35% 攻击力伤害并令原敌人流失同等生命值
	builtS3, specS3 := buildEntelechiaTrainingSpecForTest(t, 2, 60, 1, 3, 10, false, 3, []float64{9.0}, nil, 22.0)
	if len(builtS3.Spec.Placeholders) != 0 {
		t.Fatalf("S3 expected 0 placeholders, got %+v", builtS3.Spec.Placeholders)
	}
	// 放 4 只地面高防敌人（DEF=5000 触发 35% ATK 保底）在 S3 扩大范围 2-5 的 (4,2) 格（隐德来希在 (2,2) 朝右，普攻够不到 (4,2)，只有 S3 够得到！）
	specS3.Spawns = []SpawnSpec{
		{
			EnemyID: "heavy_1", Name: "重甲1", Time: 0.1, HP: 4000, ATK: 0, DEF: 5000, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "heavy_2", Name: "重甲2", Time: 0.1, HP: 5000, ATK: 0, DEF: 5000, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "heavy_3", Name: "重甲3", Time: 0.1, HP: 6000, ATK: 0, DEF: 5000, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "heavy_4", Name: "重甲4", Time: 0.1, HP: 3000, ATK: 0, DEF: 5000, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS3, err := runSimContext(context.Background(), &specS3)
	if err != nil {
		t.Fatalf("S3 runSim failed: %v", err)
	}
	summoned, destroyed := 0, 0
	for _, ev := range vS3.Events {
		if ev.Kind == "entelechia_s3_candle_summon" {
			summoned++
		}
		if ev.Kind == "entelechia_s3_candle_destroy" {
			destroyed++
		}
	}
	if summoned != 3 {
		t.Fatalf("S3 expected max 3 heart candles summoned out of 4 enemies, got %d", summoned)
	}
	if destroyed != 3 {
		t.Fatalf("S3 expected all 3 heart candles destroyed via 35%% ATK floor, got %d", destroyed)
	}
	// 35% ATK floor + 60% HP candle transfer should deal massive damage even against 5000 DEF
	// (each of the 3 top enemies loses at least 60% HP = 2400+3000+3600 = 9000 from candles alone!)
	if vS3.DamageDealt < 9000 || math.IsNaN(vS3.DamageDealt) {
		t.Fatalf("S3 expected >=9000 total damage from candle HP loss + attacks against 5000 DEF, got %.1f", vS3.DamageDealt)
	}
}
