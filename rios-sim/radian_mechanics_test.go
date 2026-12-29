package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"rios-sim/mechanisms"
	"testing"
)

func radianBuildPlanSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, maxTime float64, autoSkill bool, entityDeploys []map[string]any, retreats []map[string]any) Spec {
	t.Helper()
	chdirRepoRootForData(t)
	entry := map[string]any{
		"charId":       radianCharID,
		"name":         "电弧",
		"elite":        elite,
		"level":        level,
		"own":          true,
		"potential":    pot,
		"mainSkillLvl": mainSkillLvl,
	}
	if len(mastery) > 0 {
		entry["mastery"] = mastery
	}
	rosterBlob, err := json.Marshal([]map[string]any{entry})
	if err != nil {
		t.Fatalf("marshal roster: %v", err)
	}
	planObj := map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{
				"operator":   "电弧",
				"position":   []int{3, 2},
				"direction":  "Right",
				"skill":      slot,
				"auto_skill": autoSkill,
				"time":       0,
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
		t.Fatalf("BuildSpecFull radian E%dP%dS%d: %v", elite, pot, slot, err)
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

func radianBuildSpecForTest(t *testing.T, elite, level, pot, slot, mainSkillLvl int, mastery map[string]int, maxTime float64) Spec {
	return radianBuildPlanSpecForTest(t, elite, level, pot, slot, mainSkillLvl, mastery, maxTime, true, nil, nil)
}

func hasRadianGapID(gaps []mechanisms.Gap, id string) bool {
	for _, g := range gaps {
		if g.CharID == radianCharID && g.ID == id {
			return true
		}
	}
	return false
}

// TestRadianGapGateAndUnknownKeyAudit 验证：
// 1) BuildSpecFull 装配 RadianSource.ConsumerImplemented=true，且 E0~E2 S1~S3 零缺口直通 runSim；
// 2) 未放宽通用 summoner（如令）的 summon_entity 门禁；
// 3) 配置解码失败与技能/天赋/召唤物技能未知黑板键全部具名登记并阻断 runSim。
func TestRadianGapGateAndUnknownKeyAudit(t *testing.T) {
	chdirRepoRootForData(t)

	for _, tc := range []struct {
		elite, level, pot, slot, skillLvl int
		mastery                           map[string]int
	}{
		{0, 50, 1, 1, 7, nil},
		{1, 80, 1, 2, 7, nil},
		{2, 90, 5, 3, 7, map[string]int{"skchr_radian_3": 3}},
	} {
		spec := radianBuildSpecForTest(t, tc.elite, tc.level, tc.pot, tc.slot, tc.skillLvl, tc.mastery, 5.0)
		opSpec := spec.Operators[0]
		if opSpec.RadianSource == nil || !opSpec.RadianSource.ConsumerImplemented || !opSpec.RadianSource.MapKnown {
			t.Fatalf("E%dS%d expected RadianSource ConsumerImplemented & MapKnown, got %+v", tc.elite, tc.slot, opSpec.RadianSource)
		}
		if len(opSpec.Placeholders) != 0 || len(spec.Placeholders) != 0 {
			t.Fatalf("E%dS%d expected 0 Placeholders after M-X1 close, got op=%+v spec=%+v", tc.elite, tc.slot, opSpec.Placeholders, spec.Placeholders)
		}

		v, err := runSim(&spec)
		if err != nil || v == nil {
			t.Fatalf("E%dS%d expected zero-gap runSim pass, got v=%v err=%v", tc.elite, tc.slot, v, err)
		}
	}

	// 负对照：未接入 M-X1 的其他召唤师（如麦哲伦）仍必须被 summon_entity 拒判
	useGenericMechanismAudit(t, "char_248_mgllan")
	mgllanRoster, _ := json.Marshal([]map[string]any{{"charId": "char_248_mgllan", "name": "麦哲伦", "elite": 2, "level": 90, "own": true, "potential": 1, "mainSkillLvl": 7}})
	mgllanPlan, _ := json.Marshal(map[string]any{"stage": "main_01-07", "deploys": []map[string]any{{"operator": "麦哲伦", "position": []int{3, 2}, "direction": "Right", "skill": 3, "time": 0}}})
	mgllanBuilt, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Difficulty: "NORMAL", MaxTime: 5.0, Plan: mgllanPlan, Roster: mgllanRoster, AllowSkills: true})
	if err != nil {
		t.Fatalf("BuildSpecFull mgllan failed: %v", err)
	}
	mgllanRaw, _ := json.Marshal(mgllanBuilt.Spec)
	var mgllanSpec Spec
	_ = json.Unmarshal(mgllanRaw, &mgllanSpec)
	for i := range mgllanSpec.Spawns {
		if mgllanSpec.Spawns[i].CountVisibility == nil {
			mgllanSpec.Spawns[i].CountVisibility = &CountVisibility{Hidden: false, Camouflage: false}
		}
	}
	if _, err := runSim(&mgllanSpec); err == nil {
		t.Fatalf("expected non-M-X1 summoner char_248_mgllan to remain rejected")
	} else {
		var inc *mechanisms.IncompleteError
		if !errors.As(err, &inc) {
			t.Fatalf("expected IncompleteError for mgllan, got %v", err)
		}
	}

	// 配置解码错误与三处黑板未知键审计
	st := &OperatorStats{CharID: radianCharID, Elite: 2, Level: 90, Potential: 5}
	srcBase, err := buildRadianSourceSpec(st, 3, 10)
	if err != nil {
		t.Fatalf("buildRadianSourceSpec S3 failed: %v", err)
	}

	badSkill := *srcBase
	badSkill.OperatorSkill.Raw = json.RawMessage(`{invalid`)
	if gaps := radianRemainingGapsFromSpec(&badSkill, "电弧", 0); !hasRadianGapID(gaps, "radian.config.decode") {
		t.Fatalf("expected radian.config.decode on bad skill json, got %+v", gaps)
	}

	unkSkill := *srcBase
	var skillObj map[string]any
	if err := json.Unmarshal(srcBase.OperatorSkill.Raw, &skillObj); err != nil {
		t.Fatalf("unmarshal skill raw: %v", err)
	}
	bbSlice, _ := skillObj["blackboard"].([]any)
	bbSlice = append(bbSlice, map[string]any{"key": "mystery_skill_key", "value": 7.0})
	skillObj["blackboard"] = bbSlice
	unkSkill.OperatorSkill.Raw, _ = json.Marshal(skillObj)
	if gaps := radianRemainingGapsFromSpec(&unkSkill, "电弧", 0); !hasRadianGapID(gaps, "radian.unknown_key.mystery_skill_key") {
		t.Fatalf("expected radian.unknown_key.mystery_skill_key, got %+v", gaps)
	}
	specUnk := radianBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_radian_3": 3}, 5.0)
	specUnk.Operators[0].RadianSource = &unkSkill
	if _, err := runSim(&specUnk); err == nil {
		t.Fatal("expected runSim to reject radian.unknown_key.mystery_skill_key")
	}

	unkTalent := *srcBase
	unkTalent.Talents = append([]RadianTalentSource(nil), srcBase.Talents...)
	unkTalent.Talents[0].Raw = json.RawMessage(`{"blackboard":[{"key":"cnt","value":5},{"key":"mystery_talent_key","value":2}]}`)
	if gaps := radianRemainingGapsFromSpec(&unkTalent, "电弧", 0); !hasRadianGapID(gaps, "radian.unknown_key.mystery_talent_key") {
		t.Fatalf("expected radian.unknown_key.mystery_talent_key, got %+v", gaps)
	}

	unkTok := *srcBase
	unkTok.TokenSkill.Raw = json.RawMessage(`{"blackboard":[{"key":"mystery_tok_key","value":3}]}`)
	if gaps := radianRemainingGapsFromSpec(&unkTok, "电弧", 0); !hasRadianGapID(gaps, "radian.unknown_key.mystery_tok_key") {
		t.Fatalf("expected radian.unknown_key.mystery_tok_key, got %+v", gaps)
	}
}

// TestRadianProductionNoDoubleBuff 验证生产 BuildSpecFull 路径下：
// 1) E2 Pot5 第二天赋面板加成与 S1 DEF / S2 ATK / S3 ATK 均不重复叠加；
// 2) 未装配 Active 的手工测试夹具下 ModifyATK / ModifyDEF 仍能正确兜底补偿。
func TestRadianProductionNoDoubleBuff(t *testing.T) {
	chdirRepoRootForData(t)
	h := radianHandler{}
	mastery := map[string]int{"skchr_radian_1": 3, "skchr_radian_2": 3, "skchr_radian_3": 3}

	for _, slot := range []int{1, 2, 3} {
		spec := radianBuildSpecForTest(t, 2, 90, 5, slot, 7, mastery, 10.0)
		opSpec := spec.Operators[0]
		if opSpec.Active == nil {
			t.Fatalf("slot %d expected Active profile", slot)
		}
		op := &operator{
			spec: opSpec,
			hp:   opSpec.MaxHP,
			cell: [2]float64{float64(opSpec.Cell[0]), float64(opSpec.Cell[1])},
		}
		if err := h.OnDeploy(op, &spec, 0, &Verdict{}); err != nil {
			t.Fatalf("slot %d OnDeploy failed: %v", slot, err)
		}
		if math.Abs(op.radianState.OwnerAtk-opSpec.ATK) > 1e-6 ||
			math.Abs(op.radianState.OwnerDef-opSpec.DEF) > 1e-6 ||
			math.Abs(op.radianState.OwnerMaxHp-opSpec.MaxHP) > 1e-6 {
			t.Fatalf("slot %d OnDeploy double-applied Talent2: state=(%.2f,%.2f,%.2f) spec=(%.2f,%.2f,%.2f)",
				slot, op.radianState.OwnerAtk, op.radianState.OwnerDef, op.radianState.OwnerMaxHp,
				opSpec.ATK, opSpec.DEF, opSpec.MaxHP)
		}
		if dt := op.damageType(); dt != "MAGIC" {
			t.Fatalf("slot %d expected damageType MAGIC, got %s", slot, dt)
		}

		// 常态不重复叠加
		if math.Abs(op.atk()-opSpec.ATK) > 1e-6 || math.Abs(op.defense()-opSpec.DEF) > 1e-6 {
			t.Fatalf("slot %d idle stats mismatch: atk=(%.2f vs %.2f) def=(%.2f vs %.2f)",
				slot, op.atk(), opSpec.ATK, op.defense(), opSpec.DEF)
		}

		// 生产 Active 存在时不重复叠加
		op.skillActive = true
		if math.Abs(op.atk()-opSpec.Active.ATK) > 1e-6 {
			t.Fatalf("slot %d S%d op.atk() double-stacked: got %.2f, want %.2f", slot, slot, op.atk(), opSpec.Active.ATK)
		}
		if math.Abs(op.defense()-opSpec.Active.DEF) > 1e-6 {
			t.Fatalf("slot %d S%d op.defense() double-stacked: got %.2f, want %.2f", slot, slot, op.defense(), opSpec.Active.DEF)
		}

		// 手工夹具（Active == nil）兜底补偿
		opManual := *op
		opManual.spec.Active = nil
		cfg, err := decodeRadianRuntimeConfig(opSpec.RadianSource)
		if err != nil {
			t.Fatalf("decode config slot %d: %v", slot, err)
		}
		switch slot {
		case 1:
			want := opSpec.DEF * (1.0 + cfg.S1DefBuff)
			if math.Abs(opManual.defense()-want) > 1e-6 {
				t.Fatalf("manual S1 def mismatch: got %.2f, want %.2f", opManual.defense(), want)
			}
		case 2:
			want := opSpec.ATK * (1.0 + cfg.S2AtkBuff)
			if math.Abs(opManual.atk()-want) > 1e-6 {
				t.Fatalf("manual S2 atk mismatch: got %.2f, want %.2f", opManual.atk(), want)
			}
		case 3:
			want := opSpec.ATK * (1.0 + cfg.S3AtkBuff)
			if math.Abs(opManual.atk()-want) > 1e-6 {
				t.Fatalf("manual S3 atk mismatch: got %.2f, want %.2f", opManual.atk(), want)
			}
		}
	}
}

// TestRadianProductionS1BarrierResDamageAndRetreatEndToEnd 验证生产 BuildSpecFull -> runSim 端到端闭环：
// 1) 生产 BuildSpecFull 零缺口直通 runSim；
// 2) 本体普攻走法抗结算（RES=50 减半、RES=100 为 0），准确记入 DamageDealt 与 Kills（无重复计杀）；
// 3) S1【律动线】开启获得 100% MaxHP 屏障并完全吸收敌方攻击，技能结束后屏障清零、后续攻击正常掉血。
func TestRadianProductionS1BarrierResDamageAndRetreatEndToEnd(t *testing.T) {
	spec := radianBuildSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_radian_1": 3}, 10.0)
	opSpec := spec.Operators[0]
	atk := opSpec.ATK

	// 1) 法抗结算与精准击杀记账（RES=50 与 RES=100 对照，不自动开技）
	specDmg := spec
	specDmg.MaxTime = 3.5 // 攻击间隔 1.6s -> t=1.6, 3.2 各出手 1 次
	specDmg.Operators[0].Skill = nil
	specDmg.Deploys[0].AutoSkill = false
	res50HP := math.Floor(atk * 0.5 * 1.5) // 1 击打不死，第 2 击击杀
	specDmg.Spawns = []SpawnSpec{
		{
			EnemyID: "res50", Name: "法抗靶", Time: 0.0, HP: res50HP, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "res100", Name: "法免靶", Time: 0.0, HP: 1000, RES: 100, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vDmg, err := runSimContext(context.Background(), &specDmg)
	if err != nil {
		t.Fatalf("runSimContext S1 damage failed: %v", err)
	}
	if vDmg.Kills != 1 {
		t.Fatalf("expected exactly 1 kill (no duplicate kill counting), got %d", vDmg.Kills)
	}
	if math.Abs(vDmg.DamageDealt-res50HP) > 1e-4 {
		t.Fatalf("expected DamageDealt %.2f (RES=50 killed, RES=100 0 dmg), got %.4f", res50HP, vDmg.DamageDealt)
	}

	// 2) S1 屏障吸收与到期消散 + 撤退清理
	specBar := spec
	sk := *opSpec.Skill
	sk.InitSP = sk.SPCost
	sk.Duration = 2.0
	sk.AutoTrigger = true
	specBar.Operators[0].Skill = &sk
	specBar.MaxTime = 6.0
	// 远程敌人每秒造成 400 伤害（2s 内共受击 1~2 次，全部被 ~1100 屏障吸收；2s 到期屏障归零后再受击应掉血致死或扣血）
	specBar.Spawns = []SpawnSpec{
		{
			EnemyID: "sniper_test", Name: "试验弩手", Time: 0.0, HP: 100000, ATK: 400, Interval: 1.0,
			ApplyWay: "RANGED", AttackRange: 5.0, DamageType: "PHYSICAL", MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	// 先跑 1.5s（仍在 S1 持续 2.0s 内），应 0 掉血（屏障吸收）
	specInSkill := specBar
	specInSkill.MaxTime = 1.5
	vIn, err := runSimContext(context.Background(), &specInSkill)
	if err != nil {
		t.Fatalf("runSimContext S1 in-barrier failed: %v", err)
	}
	skillEv := 0
	for _, ev := range vIn.Events {
		if ev.Kind == "skill" && ev.Who == opSpec.Name {
			skillEv++
		}
	}
	if skillEv != 1 {
		t.Fatalf("expected 1 skill activation in 1.5s, got %d (%+v)", skillEv, vIn.Events)
	}
	// 确认期间干员满血存活（再加一轮高伤害 2000 法伤测试反证：电弧 25 法抗实伤 1500 > MaxHP，无屏障 1 下秒杀，有屏障（100% MaxHP）存活）
	specLethal := specBar
	specLethal.MaxTime = 1.5
	specLethal.Spawns[0].ATK = 2000 // MAGIC 伤害，25 RES -> 1500 实伤；无屏障 1 下致死，有 S1 屏障（100% MaxHP）总承伤上限翻倍存活
	specLethal.Spawns[0].DamageType = "MAGIC"
	specLethal.Spawns[0].Interval = 1.2
	vWithBarrier, err := runSimContext(context.Background(), &specLethal)
	if err != nil {
		t.Fatalf("runSimContext barrier survival failed: %v", err)
	}
	if vWithBarrier.OperatorDeaths != 0 {
		t.Fatalf("expected Radian with S1 barrier to survive 2000 magic hit, got deaths=%d", vWithBarrier.OperatorDeaths)
	}

	// 负对照：关闭 S1（无屏障），同样 2000 MAGIC hit 必倒
	specNoBarrier := specLethal
	specNoBarrier.Operators[0].Skill = nil
	specNoBarrier.Deploys[0].AutoSkill = false
	vNoBarrier, err := runSimContext(context.Background(), &specNoBarrier)
	if err != nil {
		t.Fatalf("runSimContext no-barrier control failed: %v", err)
	}
	if vNoBarrier.OperatorDeaths != 1 {
		t.Fatalf("expected Radian without S1 barrier to die from 2000 magic hit, got deaths=%d", vNoBarrier.OperatorDeaths)
	}

	// 3) 验证 S1 持续期结束后再受击（屏障已消失）会阵亡
	specAfterSkill := specBar
	specAfterSkill.MaxTime = 5.5
	skOnce := sk
	skOnce.OncePerBattle = true
	specAfterSkill.Operators[0].Skill = &skOnce
	specAfterSkill.Spawns[0].ATK = 2000
	specAfterSkill.Spawns[0].DamageType = "MAGIC"
	specAfterSkill.Spawns[0].Time = 2.5 // 在 S1 (2.0s) 结束后才出场攻击
	vAfter, err := runSimContext(context.Background(), &specAfterSkill)
	if err != nil {
		t.Fatalf("runSimContext after-barrier expiry failed: %v", err)
	}
	if vAfter.OperatorDeaths != 1 {
		t.Fatalf("expected Radian to die after S1 barrier expired at t=2.0s, got deaths=%d", vAfter.OperatorDeaths)
	}
}

// TestRadianProductionS3SluggishMagicFragileAndTokenTickEndToEnd 验证：
//  1. S3【手牵手】生产 BuildSpecFull -> runSim：命中施加 2.0s 停顿（减速 80%）与 35% 法术脆弱；
//     后续法术伤害按 1.35x 放大，而物理友方攻击不吃法术脆弱（负对照）；
//  2. 已有 RadianTokenEntity 实例（戴乌 / 棱镜塔）在 radianHandler.Tick -> radian_sim_tick.go 中推进，
//     经 resolveDamage 抗性结算、S1 屏障联动、S3 脆弱/停顿协同、正确累计 Verdict.DamageDealt 与击杀；
//  3. retreat() 与阵亡 hurt() 均即时清理 radianState（技能态、屏障与在场召唤塔）。
func TestRadianProductionS3SluggishMagicFragileAndTokenTickEndToEnd(t *testing.T) {
	spec := radianBuildSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_radian_3": 3}, 4.0)
	opSpec := spec.Operators[0]
	sk := *opSpec.Skill
	sk.InitSP = sk.SPCost
	sk.AutoTrigger = true
	spec.Operators[0].Skill = &sk

	// 1. 生产 runSim：S3 开启下两次法术命中（t=1.6 第 1 击无脆弱 1.0x + 挂 2.0s 停顿与 35% 法术脆弱；t=3.2 第 2 击吃 1.35x 法术脆弱）
	specS3 := spec
	specS3.MaxTime = 3.5
	s3Atk := opSpec.Active.ATK
	specS3.Spawns = []SpawnSpec{
		{
			EnemyID: "s3_target", Name: "测试木桩", Time: 0.0, HP: 100000, RES: 0, MoveSpeed: 1.0,
			Legs:            []LegSpec{{Kind: "walk", Length: 10.0, Points: [][2]float64{{4, 2}, {3, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS3, err := runSimContext(context.Background(), &specS3)
	if err != nil {
		t.Fatalf("runSimContext S3 failed: %v", err)
	}
	wantS3Dmg := s3Atk + s3Atk*1.35
	if math.Abs(vS3.DamageDealt-wantS3Dmg) > 1e-3 {
		t.Fatalf("S3 DamageDealt mismatch (hit1=1.0x + hit2=1.35x magic fragile): got %.4f, want %.4f (s3Atk=%.2f)",
			vS3.DamageDealt, wantS3Dmg, s3Atk)
	}

	// 2. 法术脆弱轴隔离（负对照：物理伤害不吃 magicFragile，法术伤害吃 magicFragile）
	foe := &enemy{
		index:    0,
		hp:       10000,
		position: [2]float64{4, 2},
		rebornAt: -1,
		spec:     SpawnSpec{Name: "轴隔离靶", HP: 10000, DEF: 0, RES: 0},
	}
	cfg3, err := decodeRadianRuntimeConfig(spec.Operators[0].RadianSource)
	if err != nil {
		t.Fatalf("decode S3 cfg: %v", err)
	}
	st3 := newRadianCombatState(opSpec.Name, cfg3, opSpec.ATK, opSpec.DEF, opSpec.MaxHP, 40, 40)
	st3.SkillActive = true
	radianOp := &operator{
		spec:        opSpec,
		hp:          opSpec.MaxHP,
		cell:        [2]float64{3, 2},
		skillActive: true,
		radianState: &st3,
	}
	physAlly := &operator{
		spec: OperatorSpec{
			CharID: "char_test_phys", Name: "物理靶手", Cell: [2]int{2, 2}, MaxHP: 2000, ATK: 100, AttackInterval: 1.0,
			DamageType: "PHYSICAL", Range: [][2]int{{4, 2}},
		},
		hp:   2000,
		cell: [2]float64{2, 2},
	}
	// 先由电弧 S3 命中挂上 35% 法术脆弱和 2.0s 停顿
	radianHandler{}.OnHitEnemy(radianOp, foe, 100, 1.0, []*enemy{foe}, &Verdict{})
	if foe.sluggishTimer != 2.0 || !foe.magicFragile.Active() {
		t.Fatalf("expected S3 OnHitEnemy to apply 2.0s sluggish & magicFragile, got sluggish=%.2f active=%v",
			foe.sluggishTimer, foe.magicFragile.Active())
	}
	// 通过 operatorsAttackFrame 检验物理干员攻击不受 magicFragile 放大（仍是 100）
	verdictPhys := &Verdict{}
	tNow := 1.0
	opsPhys := []*operator{physAlly}
	enemiesPhys := []*enemy{foe}
	scPhys := &simCtx{objs: &opsPhys, enemies: &enemiesPhys, time: &tNow, verdict: verdictPhys}
	physAlly.sim = scPhys
	foe.sim = scPhys
	physAlly.attackTimer = 1.0
	if err := operatorsAttackFrame(opsPhys, enemiesPhys, tNow, &Spec{}, verdictPhys); err != nil {
		t.Fatalf("phys attack failed: %v", err)
	}
	if math.Abs(verdictPhys.DamageDealt-100.0) > 1e-6 {
		t.Fatalf("PHYSICAL damage must NOT be amplified by magicFragile: got %.4f, want 100", verdictPhys.DamageDealt)
	}

	// 3. 已有召唤塔实例推进（radianHandler.Tick -> radian_sim_tick.go）与离场清理（retreat / 阵亡）
	squadSlots := 8
	tower3, err := st3.Deployment.DeployToken(0, RadianDeploymentCell{
		Position: [2]int{4, 2}, MapKnown: true, Deployable: true, OccupancyKnown: true, IsHighland: true,
	}, RadianDirRight, &squadSlots)
	if err != nil {
		t.Fatalf("DeployToken tower3 failed: %v", err)
	}
	resFoe := &enemy{
		index:    1,
		hp:       math.Floor(tower3.Atk*(1.0+cfg3.S3AtkBuff)*0.5*1.35) + 10.0, // 约一击残血，两击击杀
		position: [2]float64{5, 2},
		rebornAt: -1,
		spec:     SpawnSpec{Name: "棱镜靶", HP: 5000, RES: 50},
	}
	// 先由电弧本人清除 S3 攻击（仅测塔攻击）
	vTok := &Verdict{}
	opsTok := []*operator{radianOp}
	enemiesTok := []*enemy{resFoe}
	scTok := &simCtx{objs: &opsTok, enemies: &enemiesTok, time: &tNow, verdict: vTok}
	radianOp.sim = scTok
	resFoe.sim = scTok

	// 第 1 帧：AttackTimer=0，棱镜塔立刻打出 S3 法伤：atk*(1+1.5)*(1-0.5) 并挂停顿与法术脆弱
	radianHandler{}.Tick(opsTok, enemiesTok, gameLogicDT, tNow, nil, vTok)
	wantHit1 := tower3.Atk * (1.0 + cfg3.S3AtkBuff) * 0.5
	if math.Abs(vTok.DamageDealt-wantHit1) > 1e-4 {
		t.Fatalf("tower3 first hit DamageDealt mismatch: got %.4f, want %.4f", vTok.DamageDealt, wantHit1)
	}
	if resFoe.sluggishTimer != 2.0 || !resFoe.magicFragile.Active() {
		t.Fatalf("tower3 S3 hit failed to apply sluggish/magicFragile")
	}
	if vTok.Kills != 0 {
		t.Fatalf("token tick must not increment Verdict.Kills prematurely (resolve counts it), got %d", vTok.Kills)
	}

	// 推进超过 tower3.BaseAttackTime (1.3s)，打出第 2 击完成击杀（吃 1.35x 法术脆弱）
	for step := 0; step < 45; step++ {
		tNow += gameLogicDT
		resFoe.magicFragile.Tick(gameLogicDT)
		radianHandler{}.Tick(opsTok, enemiesTok, gameLogicDT, tNow, nil, vTok)
	}
	if resFoe.alive() {
		t.Fatalf("expected tower3 2nd hit to kill target, remaining hp=%.2f", resFoe.hp)
	}
	seenKill := false
	for _, ev := range vTok.Events {
		if ev.Kind == "kill" && ev.Who == "棱镜靶" {
			seenKill = true
			break
		}
	}
	if !seenKill {
		t.Fatalf("expected kill event for 棱镜靶, got %+v", vTok.Events)
	}
	if vTok.Kills != 0 {
		t.Fatalf("Verdict.Kills must still be 0 before resolve(), got %d", vTok.Kills)
	}

	// 验证 retreat() 清理技能态、屏障与在场召唤塔
	st3.BarrierHp = 500
	radianOp.retreat()
	if st3.SkillActive || st3.BarrierHp != 0 || tower3.Alive || len(st3.Deployment.ActiveTokens()) != 0 {
		t.Fatalf("retreat() failed to clean radianState: skill=%v barrier=%.1f tokAlive=%v active=%d",
			st3.SkillActive, st3.BarrierHp, tower3.Alive, len(st3.Deployment.ActiveTokens()))
	}

	// 验证阵亡 hurt() 同样触发清理
	specS1 := radianBuildSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_radian_1": 3}, 5.0)
	cfg1, _ := decodeRadianRuntimeConfig(specS1.Operators[0].RadianSource)
	st1 := newRadianCombatState("电弧", cfg1, 500, 150, 1000, 25, 25)
	tower1, err := st1.Deployment.DeployToken(0, RadianDeploymentCell{
		Position: [2]int{4, 2}, MapKnown: true, Deployable: true, OccupancyKnown: true, IsHighland: false,
	}, RadianDirRight, &squadSlots)
	if err != nil {
		t.Fatalf("DeployToken tower1 failed: %v", err)
	}
	radianDie := &operator{
		spec:        specS1.Operators[0],
		hp:          1000,
		cell:        [2]float64{3, 2},
		radianState: &st1,
	}
	radianHandler{}.OnSkillActivate(radianDie, 0, false, nil)
	if tower1.BarrierHp <= 0 || st1.BarrierHp <= 0 {
		t.Fatalf("expected S1 activation to grant barrier to owner & tower1")
	}
	radianDie.hurt(2000)
	if radianDie.alive() || st1.SkillActive || st1.BarrierHp != 0 || tower1.Alive || tower1.BarrierHp != 0 {
		t.Fatalf("lethal hurt() failed to clean radianState: alive=%v skill=%v barrier=%.1f tokAlive=%v tokBarrier=%.1f",
			radianDie.alive(), st1.SkillActive, st1.BarrierHp, tower1.Alive, tower1.BarrierHp)
	}
}

// TestRadianEntityDeploysS1S2S3FullLifecycleEndToEnd 通过 PlayPlan.EntityDeploys -> BuildSpecFull -> runSim
// 验证电弧三种召唤塔（S1 戴乌 / S2 鳞地 / S3 棱镜塔）的端到端部署、阻挡/屏障/伤害/脆弱/上限/扣费与离场回收闭环。
func TestRadianEntityDeploysS1S2S3FullLifecycleEndToEnd(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. S1 戴乌：近战阻挡 + 屏障抗致命伤 + 高台错位拒收 + 撤退统一回收
	s1Deploys := []map[string]any{
		{"owner": "电弧", "position": []int{2, 1}, "direction": "Right", "time": 0.2}, // 高台（S1 仅地面）-> 拒收
		{"owner": "电弧", "position": []int{4, 2}, "direction": "Right", "time": 0.5}, // 地面 -> 成功部署戴乌
	}
	s1Retreats := []map[string]any{
		{"operator": "电弧", "time": 4.0},
	}
	specS1 := radianBuildPlanSpecForTest(t, 2, 90, 5, 1, 7, map[string]int{"skchr_radian_1": 3}, 8.5, true, s1Deploys, s1Retreats)
	sk1 := *specS1.Operators[0].Skill
	sk1.InitSP = sk1.SPCost
	specS1.Operators[0].Skill = &sk1
	specS1.Spawns = []SpawnSpec{
		{
			EnemyID: "s1_walker", Name: "步兵靶", Time: 1.0, HP: 50000, ATK: 3000, Interval: 1.5,
			DamageType: "PHYSICAL", ApplyWay: "MELEE", MoveSpeed: 2.0,
			Legs:            []LegSpec{{Kind: "walk", Length: 4.0, Points: [][2]float64{{5, 2}, {1, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	// 先验证撤退前（MaxTime=3.9s，已过常规行走耗时）被戴乌死死挡住 0 漏怪
	specS1Blocked := specS1
	specS1Blocked.MaxTime = 3.9
	vBlocked, err := runSim(&specS1Blocked)
	if err != nil {
		t.Fatalf("runSim S1 pre-retreat block failed: %v", err)
	}
	if vBlocked.Leaks != 0 {
		t.Fatalf("expected 戴乌 to block 步兵靶 before t=4.0 retreat, got leaks=%d", vBlocked.Leaks)
	}
	// 再跑到 8.5s：t=4.0 撤退电弧后戴乌同步退场，解除阻挡后目标在 t~7s 漏出
	vS1, err := runSim(&specS1)
	if err != nil {
		t.Fatalf("runSim S1 EntityDeploys failed: %v", err)
	}
	if len(vS1.DeployRejected) != 1 {
		t.Fatalf("expected 1 highland rejection for S1 tower, got %+v", vS1.DeployRejected)
	}
	if len(eventsOf(vS1, "entity_deploy", "戴乌")) != 1 {
		t.Fatalf("expected 1 entity_deploy event for 戴乌, got %+v", vS1.Events)
	}
	if len(eventsOf(vS1, "entity_exit", "戴乌")) != 1 {
		t.Fatalf("expected 1 entity_exit event for 戴乌 on owner retreat, got %+v", vS1.Events)
	}
	if vS1.Leaks != 1 || vS1.DamageDealt <= 0 {
		t.Fatalf("expected S1 戴乌 block & survive until t=4.0 retreat then enemy leak: leaks=%d dealt=%.1f", vS1.Leaks, vS1.DamageDealt)
	}

	// 2. S2 鳞地：最多 3 台同时上限 + DeployLimit + 费用不足拒收 + 3-2 范围击杀
	s2Deploys := []map[string]any{
		{"owner": "电弧", "position": []int{2, 2}, "direction": "Right", "time": 0.5},
		{"owner": "电弧", "position": []int{3, 3}, "direction": "Right", "time": 0.6},
		{"owner": "电弧", "position": []int{4, 3}, "direction": "Right", "time": 0.7},
		{"owner": "电弧", "position": []int{2, 3}, "direction": "Right", "time": 0.8}, // 第 4 台超 FieldMax=3 -> 拒收
	}
	specS2 := radianBuildPlanSpecForTest(t, 2, 90, 5, 2, 7, map[string]int{"skchr_radian_2": 3}, 5.0, false, s2Deploys, nil)
	specS2.Spawns = []SpawnSpec{
		{
			EnemyID: "s2_target", Name: "鳞地靶", Time: 1.0, HP: 1200, DEF: 0, RES: 0, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 3}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS2, err := runSim(&specS2)
	if err != nil {
		t.Fatalf("runSim S2 EntityDeploys failed: %v", err)
	}
	if len(eventsOf(vS2, "entity_deploy", "鳞地")) != 3 || len(vS2.DeployRejected) != 1 {
		t.Fatalf("expected 3 鳞地 deployed and 1 FieldMax rejection, deploys=%d rejected=%+v",
			len(eventsOf(vS2, "entity_deploy", "鳞地")), vS2.DeployRejected)
	}
	if vS2.Kills != 1 {
		t.Fatalf("expected 鳞地 at (4,3) facing Right to kill target at (5,3), got Kills=%d DamageDealt=%.1f", vS2.Kills, vS2.DamageDealt)
	}

	// DeployLimit=2（电弧 1 + 第 1 台塔 1 = 2）：第 2 台塔必须被部署位拒收；CostInit 不足必须记录 CostDenied
	specS2Limit := radianBuildPlanSpecForTest(t, 2, 90, 5, 2, 7, map[string]int{"skchr_radian_2": 3}, 3.0, false, s2Deploys[:2], nil)
	specS2Limit.DeployLimit = 2
	vLimit, err := runSim(&specS2Limit)
	if err != nil {
		t.Fatalf("runSim S2 DeployLimit failed: %v", err)
	}
	if len(eventsOf(vLimit, "entity_deploy", "鳞地")) != 1 || len(vLimit.DeployRejected) != 1 {
		t.Fatalf("expected DeployLimit=2 to allow 1 tower and reject 2nd, got deploys=%d rejected=%+v",
			len(eventsOf(vLimit, "entity_deploy", "鳞地")), vLimit.DeployRejected)
	}

	specS2Cost := radianBuildPlanSpecForTest(t, 2, 90, 5, 2, 7, map[string]int{"skchr_radian_2": 3}, 3.0, false, s2Deploys[:1], nil)
	specS2Cost.CostInit = float64(specS2Cost.Deploys[0].Cost + 5) // 余 5 费 < 16 塔费
	specS2Cost.CostTime = 0
	vCost, err := runSim(&specS2Cost)
	if err != nil {
		t.Fatalf("runSim S2 CostDenied failed: %v", err)
	}
	if len(vCost.CostDenied) != 1 || len(eventsOf(vCost, "entity_deploy", "鳞地")) != 0 {
		t.Fatalf("expected 1 CostDenied and 0 鳞地 deploys, got costDenied=%+v events=%+v", vCost.CostDenied, vCost.Events)
	}

	// 3. S3 棱镜塔：高台部署 + 地面错位拒收 + 法术脆弱增伤击杀 + 电弧阵亡回收
	s3Deploys := []map[string]any{
		{"owner": "电弧", "position": []int{4, 2}, "direction": "Right", "time": 0.2}, // 地面（S3 仅高台）-> 拒收
		{"owner": "电弧", "position": []int{2, 1}, "direction": "Down", "time": 0.5},  // 高台 -> 成功部署棱镜塔
	}
	specS3 := radianBuildPlanSpecForTest(t, 2, 90, 5, 3, 7, map[string]int{"skchr_radian_3": 3}, 6.0, true, s3Deploys, nil)
	specS3.RangedEnemies = true
	sk3 := *specS3.Operators[0].Skill
	sk3.InitSP = sk3.SPCost
	specS3.Operators[0].Skill = &sk3
	specS3.Spawns = []SpawnSpec{
		{
			EnemyID: "s3_prism_target", Name: "棱镜端到端靶", Time: 0.6, HP: 2500, RES: 50, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
		{
			EnemyID: "radian_killer", Name: "狙击杀手", Time: 3.5, HP: 100000, ATK: 5000, Interval: 0.5,
			DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 2.0, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{5, 2}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}
	vS3, err := runSim(&specS3)
	if err != nil {
		t.Fatalf("runSim S3 EntityDeploys failed: %v", err)
	}
	if len(eventsOf(vS3, "entity_deploy", "棱镜塔")) != 1 || len(vS3.DeployRejected) != 1 {
		t.Fatalf("expected 1 棱镜塔 deployed and 1 melee rejection, got events=%+v rejected=%+v", vS3.Events, vS3.DeployRejected)
	}
	if vS3.Kills != 1 || vS3.OperatorDeaths != 1 {
		t.Fatalf("expected 1 kill by 棱镜塔 and 1 owner death, got kills=%d opDeaths=%d", vS3.Kills, vS3.OperatorDeaths)
	}
	if len(eventsOf(vS3, "entity_exit", "棱镜塔")) != 1 {
		t.Fatalf("expected 棱镜塔 entity_exit when 电弧 died, got %+v", vS3.Events)
	}
}
