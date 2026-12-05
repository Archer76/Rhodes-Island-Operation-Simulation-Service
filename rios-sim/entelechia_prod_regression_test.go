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

func buildEntelechiaProdSpecForTest(t *testing.T, pos [2]int, dir string, skill int, autoSkill bool, modLevel, pot int, skillTimes []float64, maxTime float64) (BuildSpecOut, Spec) {
	t.Helper()
	chdirRepoRootForData(t)

	modField := ""
	if modLevel > 0 {
		modField = `,"module":"uniequip_003_etlchi","module_level":` + string(rune('0'+modLevel))
	}
	rosterJSON := `[{"name":"隐德来希","charId":"char_4010_etlchi","elite":2,"level":60,"potential":` + string(rune('0'+pot)) + `,"mainSkillLvl":7,"mastery":{"skchr_etlchi_1":3,"skchr_etlchi_2":3,"skchr_etlchi_3":3}` + modField + `}]`
	rosterPath := writeTempRoster(t, rosterJSON)

	plan := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":   "隐德来希",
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
		t.Fatalf("BuildSpecFull entelechia failed: %v", err)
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

func TestEntelechiaProductionSourceAssemblyAndSkillGaps(t *testing.T) {
	// 1. Mod 2/3 & Pot 1/5 动态装配数值校验（不手填 defaultEntelechiaSource）
	_, spec2 := buildEntelechiaProdSpecForTest(t, [2]int{3, 2}, "Right", 2, false, 2, 1, nil, 10.0)
	e2 := spec2.Operators[0].EntelechiaSource
	if e2 == nil || !e2.ConsumerImplemented || !e2.HasExactModuleTalent {
		t.Fatalf("expected Mod 2 EntelechiaSource ConsumerImplemented=true, got %+v", e2)
	}
	if e2.Talent1StealHP != 100 || e2.Talent1StealHPMax != 1800 || e2.Talent1DOTValue != 350 || e2.Talent1DOTDuration != 5 || e2.Talent2HealRatio != 0.5 || e2.Talent2DamageResist != 0.1 {
		t.Fatalf("Mod 2 Pot 1 EntelechiaSource mismatch: %+v", e2)
	}

	built3, spec3 := buildEntelechiaProdSpecForTest(t, [2]int{3, 2}, "Right", 2, false, 3, 5, nil, 10.0)
	e3 := spec3.Operators[0].EntelechiaSource
	if e3 == nil || !e3.ConsumerImplemented || e3.Talent1StealHP != 120 || e3.Talent1StealHPMax != 2160 || e3.Talent1DOTValue != 500 || e3.Talent1DOTDuration != 6 || e3.Talent2HealRatio != 0.55 || e3.Talent2DamageResist != 0.15 {
		t.Fatalf("Mod 3 Pot 5 EntelechiaSource mismatch: %+v", e3)
	}
	if len(built3.Spec.Placeholders) != 0 || len(spec3.Operators[0].Placeholders) != 0 {
		t.Fatalf("expected 0 placeholders for Mod 3 S2(auto=false) config, got spec=%+v op=%+v",
			built3.Spec.Placeholders, spec3.Operators[0].Placeholders)
	}

	// 2. Mod 1 基础萃血（无精确模组天赋升级，ConsumerImplemented=true 且 0 缺口放行）
	built1, spec1 := buildEntelechiaProdSpecForTest(t, [2]int{3, 2}, "Right", 2, false, 1, 1, nil, 10.0)
	e1 := spec1.Operators[0].EntelechiaSource
	if e1 == nil || !e1.ConsumerImplemented || e1.HasExactModuleTalent {
		t.Fatalf("Mod 1 expected ConsumerImplemented=true & HasExactModuleTalent=false, got %+v", e1)
	}
	if e1.Talent1StealHP != 75 || e1.Talent1StealHPMax != 1350 || e1.Talent1DOTValue != 200 || e1.Talent1DOTDuration != 5 || e1.Talent1RecoveryRatio != 0 {
		t.Fatalf("Mod 1 Pot 1 base talent mismatch: %+v", e1)
	}
	if len(built1.Spec.Placeholders) != 0 || len(spec1.Operators[0].Placeholders) != 0 {
		t.Fatalf("Mod 1 expected 0 placeholders, got spec=%+v op=%+v", built1.Spec.Placeholders, spec1.Operators[0].Placeholders)
	}
	if _, err := runSimContext(context.Background(), &spec1); err != nil {
		t.Fatalf("expected Mod 1 to run with 0 gaps, got %v", err)
	}

	// 3. S1(AUTO自动触发)、S2(auto_skill=true)、S3(SkillUses) 均已收口，0 缺口跑通
	for _, tc := range []struct {
		slot       int
		auto       bool
		skillTimes []float64
	}{
		{slot: 1, auto: false},
		{slot: 2, auto: true},
		{slot: 3, auto: false, skillTimes: []float64{4.0}},
	} {
		builtS, s := buildEntelechiaProdSpecForTest(t, [2]int{3, 2}, "Right", tc.slot, tc.auto, 3, 1, tc.skillTimes, 10.0)
		if len(builtS.Spec.Placeholders) != 0 || len(s.Operators[0].Placeholders) != 0 {
			t.Fatalf("slot %d expected 0 placeholders, got spec=%+v op=%+v", tc.slot, builtS.Spec.Placeholders, s.Operators[0].Placeholders)
		}
		if _, err := runSimContext(context.Background(), &s); err != nil {
			t.Fatalf("slot %d expected clean runSim, got %v", tc.slot, err)
		}
	}

	// 4. 负对照：若 SkillBlackboard 注入未登记黑板键，仍须具名 IncompleteError 拒判
	_, specUnknown := buildEntelechiaProdSpecForTest(t, [2]int{3, 2}, "Right", 3, false, 3, 1, []float64{4.0}, 10.0)
	specUnknown.Operators[0].EntelechiaSource.SkillBlackboard["mystery_key"] = 42
	_, errUnknown := runSimContext(context.Background(), &specUnknown)
	var inc *mechanisms.IncompleteError
	if !errors.As(errUnknown, &inc) {
		t.Fatalf("unknown skill blackboard key expected IncompleteError, got %v", errUnknown)
	}
	foundUnknown := false
	for _, g := range inc.Placeholders {
		if g.ID == "entelechia.skill3.unknown_key.mystery_key" {
			foundUnknown = true
			break
		}
	}
	if !foundUnknown {
		t.Fatalf("expected entelechia.skill3.unknown_key.mystery_key, got %+v", inc.Placeholders)
	}
}

func TestEntelechiaProductionNoSelfRecoveryWithoutLivingTarget(t *testing.T) {
	// 通过 BuildSpecFull -> runSim 验证：无存活萃血 DoT 目标时，不会触发 1s 自愈脉冲
	_, spec := buildEntelechiaProdSpecForTest(t, [2]int{2, 2}, "Right", 2, false, 3, 1, nil, 6.0)
	spec.CostInit = 99
	// 放一只完全在攻击范围之外的静止木桩，保证战斗跑满 6s 但隐德来希从未命中任何目标
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "far_dummy", Name: "远方木桩", Time: 0.0, HP: 10000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{9, 5}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	verdict, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSim failed: %v", err)
	}
	for _, ev := range verdict.Events {
		if ev.Kind == "entelechia_recovery_pulse" || ev.Kind == "entelechia_dot_pulse" {
			t.Fatalf("expected 0 recovery/DoT pulses without living target, got %+v", ev)
		}
	}

	// 正对照：目标进入射程被打中后存活期间触发自愈；目标死亡后后续秒不再触发自愈
	_, specHit := buildEntelechiaProdSpecForTest(t, [2]int{2, 2}, "Right", 2, false, 3, 1, nil, 10.0)
	specHit.CostInit = 99
	specHit.Spawns = []SpawnSpec{
		{
			EnemyID: "short_lived", Name: "短暂靶", Time: 0.1, HP: 1800, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "far_keeper", Name: "计时木桩", Time: 0.0, HP: 100000, ATK: 0, DEF: 0, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{9, 5}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	verdictHit, err := runSimContext(context.Background(), &specHit)
	if err != nil {
		t.Fatalf("runSim positive control failed: %v", err)
	}
	var killTime float64
	pulsesBeforeKill, pulsesAfterKill := 0, 0
	for _, ev := range verdictHit.Events {
		if ev.Kind == "kill" && ev.Who == "短暂靶" {
			killTime = ev.T
		}
	}
	if killTime <= 0 {
		t.Fatalf("expected 短暂靶 to be killed, events=%+v", verdictHit.Events)
	}
	for _, ev := range verdictHit.Events {
		if ev.Kind == "entelechia_recovery_pulse" {
			if ev.T <= killTime+1e-9 {
				pulsesBeforeKill++
			} else {
				pulsesAfterKill++
			}
		}
	}
	if pulsesBeforeKill == 0 {
		t.Fatalf("expected >=1 recovery pulse while 短暂靶 alive with DoT, got 0")
	}
	if pulsesAfterKill != 0 {
		t.Fatalf("expected 0 recovery pulses after 短暂靶 died at t=%.2f, got %d", killTime, pulsesAfterKill)
	}
}

func TestEntelechiaProductionInvincibleNotStolenAndGroupAttackEndToEnd(t *testing.T) {
	// 1. 无敌敌人不得被偷取 HP 上限，也不触发 DoT / 自愈
	_, specInv := buildEntelechiaProdSpecForTest(t, [2]int{2, 2}, "Right", 2, false, 3, 1, nil, 6.0)
	specInv.CostInit = 99

	// 使用独立 runtime 校验无敌敌人 spec.HP / op.spec.MaxHP 零突变 + 端到端零伤害零自愈
	opSpec := specInv.Operators[0]
	op := &operator{
		spec: opSpec,
		hp:   opSpec.MaxHP,
		cell: [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
	}
	if err := (entelechiaHandler{}).OnDeploy(op, &specInv, 0, &Verdict{}); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	invEnemy := &enemy{
		index: 1,
		spec: SpawnSpec{
			Name: "无敌甲", HP: 5000, DEF: 0, RES: 0, Invincible: true,
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		hp:         5000,
		invincible: true,
		position:   [2]float64{3, 2},
	}
	origOpMaxHP := op.spec.MaxHP
	origEnemyMaxHP := invEnemy.spec.HP
	iv, err := op.intervalForEnemies([]*enemy{invEnemy})
	if err != nil {
		t.Fatalf("intervalForEnemies failed: %v", err)
	}
	op.attackTimer = iv
	vUnit := &Verdict{}
	if err := operatorsAttack([]*operator{op}, []*enemy{invEnemy}, 0.1, 1.5, &specInv, vUnit); err != nil {
		t.Fatalf("operatorsAttack invincible failed: %v", err)
	}
	if op.spec.MaxHP != origOpMaxHP || op.hp != origOpMaxHP {
		t.Fatalf("invincible target mutated Entelechia MaxHP/HP: max=%.2f->%.2f hp=%.2f", origOpMaxHP, op.spec.MaxHP, op.hp)
	}
	if invEnemy.spec.HP != origEnemyMaxHP || invEnemy.hp != origEnemyMaxHP || len(op.entelechiaDOTTargets) != 0 {
		t.Fatalf("invincible target was stolen or dotted: enemyMax=%.2f hp=%.2f dots=%d", invEnemy.spec.HP, invEnemy.hp, len(op.entelechiaDOTTargets))
	}
	// 同时验证限时无敌窗口 invincibleUntil > t 也不被偷取
	simTime := 2.0
	timedInvEnemy := &enemy{
		index: 2,
		spec: SpawnSpec{
			Name: "限时无敌靶", HP: 5000, DEF: 0, RES: 0,
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		hp:              5000,
		invincibleUntil: 5.0,
		sim:             &simCtx{time: &simTime},
		position:        [2]float64{3, 2},
	}
	iv2, err := op.intervalForEnemies([]*enemy{timedInvEnemy})
	if err != nil {
		t.Fatalf("intervalForEnemies timed failed: %v", err)
	}
	op.attackTimer = iv2
	if err := operatorsAttack([]*operator{op}, []*enemy{timedInvEnemy}, 0.1, 2.0, &specInv, vUnit); err != nil {
		t.Fatalf("operatorsAttack timed invincible failed: %v", err)
	}
	if op.spec.MaxHP != origOpMaxHP || timedInvEnemy.spec.HP != 5000 {
		t.Fatalf("timed invincible target mutated MaxHP: op=%.2f enemy=%.2f", op.spec.MaxHP, timedInvEnemy.spec.HP)
	}

	// 端到端 BuildSpecFull -> runSim 无敌敌人场景
	specInv.Spawns = []SpawnSpec{
		{
			EnemyID: "inv_armor", Name: "无敌甲", Time: 0.1, HP: 5000, ATK: 0, DEF: 0, RES: 0,
			Invincible: true, MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vInv, err := runSimContext(context.Background(), &specInv)
	if err != nil {
		t.Fatalf("runSim invincible failed: %v", err)
	}
	if vInv.DamageDealt != 0 {
		t.Fatalf("expected 0 DamageDealt against invincible enemy, got %f", vInv.DamageDealt)
	}
	for _, ev := range vInv.Events {
		if ev.Kind == "entelechia_recovery_pulse" || ev.Kind == "entelechia_dot_pulse" {
			t.Fatalf("expected no recovery/DoT pulses for invincible enemy, got %+v", ev)
		}
	}

	// 2. 常规多目标配置端到端跑通（收割者群攻 + 偷取 + 6s DoT + 1s 自愈脉冲）
	_, specMulti := buildEntelechiaProdSpecForTest(t, [2]int{2, 2}, "Right", 2, false, 3, 5, nil, 15.0)
	specMulti.CostInit = 99
	specMulti.Spawns = []SpawnSpec{
		{
			EnemyID: "reaper_a", Name: "近敌A", Time: 0.1, HP: 2000, ATK: 0, DEF: 50, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3.0, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "reaper_b", Name: "近敌B", Time: 0.1, HP: 2000, ATK: 0, DEF: 50, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3.0, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "reaper_c", Name: "近敌C", Time: 0.1, HP: 2000, ATK: 0, DEF: 50, RES: 0,
			MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{3.0, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vMulti, err := runSimContext(context.Background(), &specMulti)
	if err != nil {
		t.Fatalf("runSim multi-target failed: %v", err)
	}
	recPulses, dotPulses, kills := 0, 0, 0
	for _, ev := range vMulti.Events {
		switch ev.Kind {
		case "entelechia_recovery_pulse":
			recPulses++
		case "entelechia_dot_pulse":
			dotPulses++
		case "kill":
			kills++
		}
	}
	if recPulses == 0 || dotPulses == 0 || kills != 3 || math.IsNaN(vMulti.DamageDealt) || vMulti.DamageDealt <= 0 {
		t.Fatalf("expected reaper group kill + pulses + dot, got rec=%d dot=%d kills=%d dmg=%.1f",
			recPulses, dotPulses, kills, vMulti.DamageDealt)
	}
}
