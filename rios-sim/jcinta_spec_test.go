package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildJcintaOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "嘉辛塔",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    jcintaCharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &modLevel
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatalf("buildOperatorOut failed: %v", err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("unexpected placeholders: %+v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal OperatorOut: %v", err)
	}
	op := &operator{}
	if err := json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (jcintaHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (jcintaHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestJcintaSpecAndStrictAuditAcrossAllTiers(t *testing.T) {
	// 1. E0 / E1 / E2 与潜能、S1/S2 Lv1-10 全组合零缺口审计
	for sl := 1; sl <= 10; sl++ {
		if sl <= 7 {
			opE0 := buildJcintaOp(t, 0, 50, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt0, ok := getOperatorState[JcintaRuntime](opE0)
			if !ok || rt0.Config.T1AirDmgRes != 0 || rt0.Config.TotalCost != 18 || rt0.Config.HasModuleX {
				t.Fatalf("E0 S1 Lv%d unexpected config: %+v", sl, rt0.Config)
			}
			opE1P1 := buildJcintaOp(t, 1, 70, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
			rt1p1, _ := getOperatorState[JcintaRuntime](opE1P1)
			if math.Abs(rt1p1.Config.T1AirDmgRes-0.08) > 1e-6 {
				t.Fatalf("E1 P1 T1AirDmgRes=%v, want 0.08", rt1p1.Config.T1AirDmgRes)
			}
			opE1P5 := buildJcintaOp(t, 1, 70, 5, 2, sl, "", 0, [2]int{2, 2}, "Right")
			rt1p5, _ := getOperatorState[JcintaRuntime](opE1P5)
			if math.Abs(rt1p5.Config.T1AirDmgRes-0.10) > 1e-6 || rt1p5.Config.TotalCost != 27 || rt1p5.Config.S2HealMaxTarget != 1 {
				t.Fatalf("E1 P5 S2 Lv%d unexpected config: %+v", sl, rt1p5.Config)
			}
		}
		opE2P1 := buildJcintaOp(t, 2, 80, 1, 1, sl, "", 0, [2]int{2, 2}, "Right")
		rt2p1, _ := getOperatorState[JcintaRuntime](opE2P1)
		if math.Abs(rt2p1.Config.T1AirDmgRes-0.13) > 1e-6 {
			t.Fatalf("E2 P1 T1AirDmgRes=%v, want 0.13", rt2p1.Config.T1AirDmgRes)
		}
		opE2P5 := buildJcintaOp(t, 2, 80, 5, 2, sl, "", 0, [2]int{2, 2}, "Right")
		rt2p5, _ := getOperatorState[JcintaRuntime](opE2P5)
		if math.Abs(rt2p5.Config.T1AirDmgRes-0.15) > 1e-6 || rt2p5.Config.TotalCost != 27 {
			t.Fatalf("E2 P5 S2 Lv%d unexpected config: %+v", sl, rt2p5.Config)
		}
		if sl == 10 {
			if math.Abs(rt2p5.Config.S2TalentScale-2.0) > 1e-6 || math.Abs(rt2p5.Config.S2HealScale-0.25) > 1e-6 {
				t.Fatalf("E2 S2M3 unexpected scale: talent=%v heal=%v", rt2p5.Config.S2TalentScale, rt2p5.Config.S2HealScale)
			}
		}
	}

	// 2. 专属模组 uniequip_002_jcinta Lv1-3 逐档数值验证（含潜能 1 vs 潜能 5+）
	modCases := []struct {
		modLvl  int
		pot     int
		wantRes float64
	}{
		{1, 1, 0.13},
		{1, 5, 0.15},
		{2, 1, 0.15},
		{2, 5, 0.17},
		{3, 1, 0.18},
		{3, 5, 0.20},
	}
	for _, mc := range modCases {
		for _, slot := range []int{1, 2} {
			op := buildJcintaOp(t, 2, 80, mc.pot, slot, 10, jcintaModuleXID, mc.modLvl, [2]int{2, 2}, "Right")
			rt, ok := getOperatorState[JcintaRuntime](op)
			if !ok {
				t.Fatalf("missing JcintaRuntime for modLv%d pot%d slot%d", mc.modLvl, mc.pot, slot)
			}
			if !rt.Config.HasModuleX || rt.Config.ModBlockCnt != 1 {
				t.Fatalf("modLv%d slot%d expected HasModuleX=true ModBlockCnt=1, got %+v", mc.modLvl, slot, rt.Config)
			}
			if math.Abs(rt.Config.T1AirDmgRes-mc.wantRes) > 1e-6 {
				t.Fatalf("modLv%d pot%d slot%d T1AirDmgRes=%v, want %v", mc.modLvl, mc.pot, slot, rt.Config.T1AirDmgRes, mc.wantRes)
			}
		}
	}
}

func TestJcintaTalentAirShelterAndS2ExpandAndHeal(t *testing.T) {
	// E2 80 Pot6 Mod3 S2M3: 基础对空庇护 20%，S2 期间 2.0x -> 40%，范围从 x-4(3x3) 扩至 x-1(曼哈顿<=2)，每秒治疗 25% ATK
	jcinta := buildJcintaOp(t, 2, 80, 6, 2, 10, jcintaModuleXID, 3, [2]int{3, 3}, "Right")
	jcinta.slot = 0

	allyNear := &operator{
		spec:      OperatorSpec{Name: "邻格友方", CharID: "test_near", MaxHP: 2000, BlockCnt: 1},
		cell:      [2]float64{4, 3}, // 身前格 (4,3)，距离 1，既在 x-4 也在身前
		hp:        2000,
		slot:      1,
		deploySeq: 1,
	}
	allyCardinal2 := &operator{
		spec:      OperatorSpec{Name: "二格友方", CharID: "test_card2", MaxHP: 2000, BlockCnt: 1},
		cell:      [2]float64{5, 3}, // 曼哈顿距离 2，仅在 S2 扩域 x-1 内，不在 x-4 内
		hp:        1500,
		slot:      2,
		deploySeq: 2,
	}
	allyFar := &operator{
		spec:      OperatorSpec{Name: "远方友方", CharID: "test_far", MaxHP: 2000, BlockCnt: 1},
		cell:      [2]float64{5, 5}, // 曼哈顿距离 4，不在任何范围
		hp:        1000,
		slot:      3,
		deploySeq: 3,
	}
	ops := []*operator{jcinta, allyNear, allyCardinal2, allyFar}

	flyingEnemy := &enemy{
		spec:      SpawnSpec{Name: "无人机", IsFlying: true, DamageType: "PHYSICAL", AttackRange: 2.5, HP: 5000},
		hp:        5000,
		position:  [2]float64{4, 3},
		deathTime: -1,
	}
	groundEnemy := &enemy{
		spec:      SpawnSpec{Name: "源石虫", IsFlying: false, DamageType: "PHYSICAL", AttackRange: 0, HP: 5000},
		hp:        5000,
		position:  [2]float64{4, 3},
		deathTime: -1,
	}

	// 1. 未开技时：自身对空中物理/法术伤害 20% 减伤，对地面/真实伤害无减伤
	if dmg, evaded := (jcintaHandler{}).OnEnemyAttackSegment(jcinta, flyingEnemy, "PHYSICAL", 1000, ops, []*enemy{flyingEnemy}, 1.0, nil); evaded || math.Abs(dmg-800) > 1e-4 {
		t.Fatalf("expected 20%% air shelter on self physical (800), got dmg=%.4f evaded=%v", dmg, evaded)
	}
	if dmg, _ := (jcintaHandler{}).OnEnemyAttackSegment(jcinta, flyingEnemy, "MAGIC", 1000, ops, []*enemy{flyingEnemy}, 1.0, nil); math.Abs(dmg-800) > 1e-4 {
		t.Fatalf("expected 20%% air shelter on self magic (800), got dmg=%.4f", dmg)
	}
	if dmg, _ := (jcintaHandler{}).OnEnemyAttackSegment(jcinta, flyingEnemy, "TRUE", 1000, ops, []*enemy{flyingEnemy}, 1.0, nil); math.Abs(dmg-1000) > 1e-4 {
		t.Fatalf("expected 0%% air shelter on TRUE damage (1000), got dmg=%.4f", dmg)
	}
	if dmg, _ := (jcintaHandler{}).OnEnemyAttackSegment(jcinta, groundEnemy, "PHYSICAL", 1000, ops, []*enemy{groundEnemy}, 1.0, nil); math.Abs(dmg-1000) > 1e-4 {
		t.Fatalf("expected 0%% air shelter on ground enemy (1000), got dmg=%.4f", dmg)
	}

	// 未开技：身前友方不获得模组阻挡 +1；二格友方不在天赋范围
	if delta := (jcintaHandler{}).AllyBlockDeltaFor(jcinta, allyNear); delta != 0 {
		t.Fatalf("expected AllyBlockDeltaFor=0 when skill inactive, got %d", delta)
	}
	if s := JcintaAllyAirShelterFor(ops, allyNear, flyingEnemy, "PHYSICAL"); math.Abs(s-0.20) > 1e-6 {
		t.Fatalf("expected allyNear shelter=0.20 before S2, got %v", s)
	}
	if s := JcintaAllyAirShelterFor(ops, allyCardinal2, flyingEnemy, "PHYSICAL"); s != 0 {
		t.Fatalf("expected allyCardinal2 shelter=0 before S2, got %v", s)
	}

	// 2. 开启 S2：自身 0 阻挡、身前干员 +1 阻挡、停止攻击、对空庇护翻倍至 40% 且扩域覆盖 allyCardinal2
	jcinta.skillActive = true
	(jcintaHandler{}).OnSkillActivate(jcinta, 2.0, false, nil)

	if blk := (jcintaHandler{}).ModifyBlockCount(jcinta, 1); blk != 0 {
		t.Fatalf("expected block=0 during S2, got %d", blk)
	}
	if delta := (jcintaHandler{}).AllyBlockDeltaFor(jcinta, allyNear); delta != 1 {
		t.Fatalf("expected BEA-X +1 block for front ally during S2, got %d", delta)
	}
	if delta := (jcintaHandler{}).AllyBlockDeltaFor(jcinta, allyCardinal2); delta != 0 {
		t.Fatalf("expected BEA-X +0 block for non-front ally, got %d", delta)
	}
	if handled := (jcintaHandler{}).PerformAttack(jcinta, ops, []*enemy{groundEnemy}, jcinta.atk(), 2.1, nil); !handled {
		t.Fatalf("expected Jcinta to stop attacking during S2")
	}
	if dmg, _ := (jcintaHandler{}).OnEnemyAttackSegment(jcinta, flyingEnemy, "PHYSICAL", 1000, ops, []*enemy{flyingEnemy}, 2.1, nil); math.Abs(dmg-600) > 1e-4 {
		t.Fatalf("expected 40%% air shelter on self during S2 (600), got %.4f", dmg)
	}
	if s := JcintaAllyAirShelterFor(ops, allyCardinal2, flyingEnemy, "MAGIC"); math.Abs(s-0.40) > 1e-6 {
		t.Fatalf("expected allyCardinal2 shelter=0.40 during S2, got %v", s)
	}
	if s := JcintaAllyAirShelterFor(ops, allyFar, flyingEnemy, "PHYSICAL"); s != 0 {
		t.Fatalf("expected allyFar shelter=0 during S2, got %v", s)
	}

	// 3. Tick 验证：空中敌人命中 allyNear 扣 500 血 -> 补偿 40% (200 HP)；同时 S2 每秒治疗范围内血量比例最低的 1 人（allyCardinal2）
	(jcintaHandler{}).Tick(ops, []*enemy{flyingEnemy}, 0.0, 2.1, nil, nil) // 初始化基线
	allyNear.hp -= 500
	allyNear.damageTaken += 500
	beforeCard2 := allyCardinal2.hp
	beforeFar := allyFar.hp
	expectedHeal := jcinta.atk() * 0.25

	(jcintaHandler{}).Tick(ops, []*enemy{flyingEnemy}, 1.0, 3.1, nil, nil)
	// allyNear 原本 1500/2000 (75%) -> 庇护补偿后 1700/2000 (85%)；allyCardinal2 为 1500/2000 (75%) 更低，故治疗落在 allyCardinal2
	if math.Abs(allyNear.hp-1700) > 1e-4 {
		t.Fatalf("expected allyNear HP=1700 after 40%% air shelter refund, got %.4f", allyNear.hp)
	}
	if math.Abs(allyCardinal2.hp-(beforeCard2+expectedHeal)) > 1e-4 {
		t.Fatalf("expected allyCardinal2 healed by %.4f to %.4f, got %.4f", expectedHeal, beforeCard2+expectedHeal, allyCardinal2.hp)
	}
	if allyFar.hp != beforeFar {
		t.Fatalf("expected out-of-range allyFar not healed, got %.4f", allyFar.hp)
	}

	// 4. 负例验证：仅有地面敌人时，不触发对空庇护补偿
	allyNear.hp -= 300
	allyNear.damageTaken += 300
	hpBeforeGroundTick := allyNear.hp
	(jcintaHandler{}).Tick(ops, []*enemy{groundEnemy}, 0.1, 3.2, nil, nil)
	if math.Abs(allyNear.hp-hpBeforeGroundTick) > 1e-4 {
		t.Fatalf("expected no air shelter refund against ground-only enemy, before=%.4f after=%.4f", hpBeforeGroundTick, allyNear.hp)
	}

	// 5. 撤退清理状态
	(jcintaHandler{}).OnExit(jcinta, 4.0, nil)
	if _, ok := getOperatorState[JcintaRuntime](jcinta); ok {
		t.Fatalf("expected JcintaRuntime cleared on exit")
	}
}

func TestJcintaS1AndS2DPGenerationE2E(t *testing.T) {
	runCase := func(name string, slot int, dur float64, wantCost float64) {
		t.Run(name, func(t *testing.T) {
			op := buildJcintaOp(t, 2, 80, 6, slot, 10, jcintaModuleXID, 3, [2]int{1, 1}, "Right")
			opSpec := op.spec
			opSpec.DeployCost = 0
			opSpec.Skill.InitSP = opSpec.Skill.SPCost

			lateOpSpec := OperatorSpec{
				Name:           "费用验收干员",
				CharID:         "test_late_dp_op",
				Profession:     "WARRIOR",
				Cell:           [2]int{0, 1},
				ATK:            400,
				DEF:            200,
				MaxHP:          1500,
				BlockCnt:       1,
				AttackInterval: 1.0,
				Range:          [][2]int{{0, 1}},
				DamageType:     "PHYSICAL",
				DeployCost:     int(wantCost),
				RedeployTime:   70,
			}

			spec := &Spec{
				Stage: "test_jcinta_dp_" + name, FPS: 30, MaxTime: dur + 4.0, Life: 5,
				CostInit: 0, CostMax: 99, CostTime: 1e9, SpeedScale: 1,
				Operators: []OperatorSpec{opSpec, lateOpSpec},
				Deploys: []DeploySpec{
					{Time: 0, Index: 0, CharID: jcintaCharID, Cost: 0},
					{Time: 0.5, Index: 1, CharID: "test_late_dp_op", Cost: int(wantCost), WaitForCost: true},
				},
				SkillUses: []SkillUseSpec{{Time: 0.2, Cell: [2]int{1, 1}}},
				Spawns: []SpawnSpec{{
					Time: 0, Name: "木桩", EnemyID: "enemy_dummy",
					HP: 99999, ATK: 0, DEF: 0, RES: 0, MoveSpeed: 0.02, Interval: 99,
					DamageType: "PHYSICAL", Weight: 1, LifeCost: 1,
					Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{9, 1}, {8, 1}}, Length: 1.0}},
				}},
			}

			v, err := runSimContext(context.Background(), spec)
			if err != nil {
				t.Fatalf("runSimContext failed: %v", err)
			}
			deployed := false
			for _, ev := range v.Events {
				if ev.Kind == "deploy" && ev.Who == "费用验收干员" {
					deployed = true
					if ev.T < dur-1.0 || ev.T > dur+2.0 {
						t.Fatalf("expected %v-cost op deploy near t=%.1fs, got t=%.2f", wantCost, dur+0.2, ev.T)
					}
				}
			}
			if !deployed {
				t.Fatalf("expected %v-cost operator to deploy using Jcinta S%d DP, events=%+v", wantCost, slot, v.Events)
			}
		})
	}
	runCase("S1_18DP", 1, 8.0, 18)
	runCase("S2_27DP", 2, 30.0, 27)
}

func TestJcintaProductionBuildSpecAndRunSim(t *testing.T) {
	cases := []struct {
		name   string
		mod    string
		modLvl int
		slot   int
	}{
		{"NoMod_S1", "", 0, 1},
		{"NoMod_S2", "", 0, 2},
		{"Mod1_S1", jcintaModuleXID, 1, 1},
		{"Mod1_S2", jcintaModuleXID, 1, 2},
		{"Mod2_S1", jcintaModuleXID, 2, 1},
		{"Mod2_S2", jcintaModuleXID, 2, 2},
		{"Mod3_S1", jcintaModuleXID, 3, 1},
		{"Mod3_S2", jcintaModuleXID, 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":       jcintaCharID,
				"name":         "嘉辛塔",
				"elite":        2,
				"level":        80,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			if tc.mod != "" {
				entry["module"] = tc.mod
				entry["moduleLevel"] = tc.modLvl
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			// main_01-07 地面近战位 [4,2]
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"嘉辛塔","position":[4,2],"direction":"Left","time":12,"skill":%d,"auto_skill":true}]}`, tc.slot)
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        json.RawMessage(plan),
				Roster:      roster,
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull failed: %v", err)
			}
			raw, err := json.Marshal(built.Spec)
			if err != nil {
				t.Fatalf("marshal spec: %v", err)
			}
			var spec Spec
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatalf("unmarshal spec: %v", err)
			}
			if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
				t.Fatalf("unexpected specMechanismGaps: %+v", gaps)
			}
			if len(spec.Operators) == 0 || len(spec.Operators[0].Placeholders) != 0 {
				t.Fatalf("unexpected operator placeholders: %+v", spec.Operators)
			}
			v, err := runSim(&spec)
			if err != nil || v == nil {
				t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
			}
			skillUsed := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "嘉辛塔" {
					skillUsed = true
					break
				}
			}
			if !skillUsed {
				t.Fatalf("expected Jcinta skill activation in production sim; rejected=%v events=%+v", v.DeployRejected, v.Events)
			}
		})
	}
}
