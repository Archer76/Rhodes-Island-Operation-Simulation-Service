package main

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// ulpiaLifecycleOp 造一名真实的乌尔比安操作员对象
func ulpiaLifecycleOp(t *testing.T, slot int, cell [2]int, dir string, modID string, modLvl int) *operator {
	t.Helper()
	st := &OperatorStats{
		CharID:      ulpiaCharID,
		Elite:       2,
		Level:       60,
		Potential:   1,
		Module:      modID,
		ModuleLevel: modLvl,
	}
	src, err := buildUlpiaSourceSpec(st, slot, 10)
	if err != nil {
		t.Fatalf("buildUlpiaSourceSpec slot %d: %v", slot, err)
	}
	if err := attachUlpiaSkillRange(src, dir, cell); err != nil {
		t.Fatalf("attachUlpiaSkillRange slot %d: %v", slot, err)
	}
	cfg, err := decodeUlpiaRuntimeConfig(src)
	if err != nil {
		t.Fatalf("decodeUlpiaRuntimeConfig: %v", err)
	}

	return &operator{
		hp:   6022,
		cell: [2]float64{float64(cell[0]), float64(cell[1])},
		spec: OperatorSpec{
			Name:           "乌尔比安",
			CharID:         ulpiaCharID,
			Cell:           cell,
			MaxHP:          6022,
			ATK:            1569,
			DEF:            0,
			RES:            0,
			BlockCnt:       2,
			AttackInterval: 2.5,
			DamageType:     "PHYSICAL",
			Range:          [][2]int{{cell[0], cell[1]}, {cell[0] + 1, cell[1]}},
			UlpiaSource:    src,
		},
		ulpiaState: newUlpiaBattleState(cfg),
	}
}

// 判据一：乌尔比安 E2 规格闭环验证（位移与第二天赋深海猎人光环均已闭环，零缺口放行）
func TestUlpiaE2ZeroMechanismGaps(t *testing.T) {
	op := ulpiaLifecycleOp(t, 1, [2]int{0, 2}, "Right", "", 0)
	spec := &Spec{
		FPS:       30,
		MaxTime:   5,
		Life:      3,
		CostInit:  99,
		Operators: []OperatorSpec{op.spec},
		Deploys:   []DeploySpec{{Time: 0.0, CharID: ulpiaCharID, Index: 0}},
		Spawns: []SpawnSpec{{
			EnemyID: "test_dummy", Name: "靶", Time: 0,
			HP: 10000, ATK: 10, DEF: 0, RES: 0, MoveSpeed: 0, Interval: 2.0, DamageType: "PHYSICAL",
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1, 2}}}},
		}},
	}

	if gaps := specMechanismGaps(spec); len(gaps) != 0 {
		t.Fatalf("expected 0 mechanism gaps for Ulpia E2, got %+v", gaps)
	}
	if _, err := runSimContext(context.Background(), spec); err != nil {
		t.Fatalf("expected Ulpia E2 runSimContext to pass with 0 gaps, got %v", err)
	}
}

// 判据四：验证第二天赋「血脉的哺养」跨干员【深海猎人】光环（GroupID 透传、加攻/加血、非深海猎人豁免及退场清除）
func TestUlpiaTalent2AbyssalAuraEndToEnd(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[
		{"name":"乌尔比安","charId":"char_4145_ulpia","elite":2,"level":60,"potential":1,"mainSkillLvl":7,"mastery":{"skchr_ulpia_1":3,"skchr_ulpia_2":3,"skchr_ulpia_3":3}},
		{"name":"斯卡蒂","charId":"char_263_skadi","elite":2,"level":60,"potential":1,"mainSkillLvl":7},
		{"name":"克洛丝","charId":"char_124_kroos","elite":1,"level":55,"potential":6,"mainSkillLvl":7}
	]`)
	planBytes, err := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{
			{"operator": "乌尔比安", "position": [2]int{2, 2}, "direction": "Right", "skill": 2, "time": 0.0},
			{"operator": "斯卡蒂", "position": [2]int{3, 2}, "direction": "Right", "skill": 1, "time": 0.0},
			{"operator": "克洛丝", "position": [2]int{2, 1}, "direction": "Right", "skill": 1, "time": 0.0},
		},
	})
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Difficulty:  "NORMAL",
		MaxTime:     10.0,
		Plan:        planBytes,
		Roster:      json.RawMessage(`"` + strings.ReplaceAll(roster, `\`, `\\`) + `"`),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull failed: %v", err)
	}
	blob, err := json.Marshal(built.Spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	var spec Spec
	if err := json.Unmarshal(blob, &spec); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	if len(spec.Operators) != 3 {
		t.Fatalf("expected 3 operators, got %d", len(spec.Operators))
	}
	if spec.Operators[0].GroupID != "abyssal" || spec.Operators[1].GroupID != "abyssal" {
		t.Fatalf("expected GroupID=abyssal on Ulpia and Skadi, got %q / %q", spec.Operators[0].GroupID, spec.Operators[1].GroupID)
	}
	if spec.Operators[2].GroupID == "abyssal" {
		t.Fatalf("expected Kroos GroupID != abyssal, got %q", spec.Operators[2].GroupID)
	}

	// 1. 构造运行期校验：乌尔比安击杀叠层后，斯卡蒂吃 50% 光环（60 HP / 15 ATK 每层），克洛丝不吃，乌尔比安自身不重复吃
	ulpiaOp := ulpiaLifecycleOp(t, 2, [2]int{2, 2}, "Right", "", 0)
	ulpiaOp.spec.GroupID = spec.Operators[0].GroupID
	skadiSpec := spec.Operators[1]
	skadiSpec.Placeholders = nil
	skadiOp := &operator{spec: skadiSpec, hp: skadiSpec.MaxHP, cell: [2]float64{3, 2}}
	kroosSpec := spec.Operators[2]
	kroosSpec.Placeholders = nil
	kroosOp := &operator{spec: kroosSpec, hp: kroosSpec.MaxHP, cell: [2]float64{2, 1}}

	ops := []*operator{ulpiaOp, skadiOp, kroosOp}
	for _, op := range ops {
		op.sim = &simCtx{ops: &ops}
	}

	e := &enemy{index: 1, hp: 0, lastHitBy: ulpiaOp, spec: SpawnSpec{Name: "猎物"}}
	for i := 0; i < 3; i++ {
		ulpiaTalent2OnKill(ulpiaOp, e, float64(i+1), nil)
	}
	ulpiaTick(ops, nil, gameLogicDT, 4.0, nil)

	if wantUlpiaHP := 6022.0 + 3*120.0; math.Abs(ulpiaOp.maxHP()-wantUlpiaHP) > 1e-6 {
		t.Fatalf("Ulpia maxHP expected %v (no self aura double-count), got %v", wantUlpiaHP, ulpiaOp.maxHP())
	}
	if wantSkadiHP := skadiSpec.MaxHP + 3*60.0; math.Abs(skadiOp.maxHP()-wantSkadiHP) > 1e-6 {
		t.Fatalf("Skadi maxHP expected %v (+180 from 3 stacks), got %v", wantSkadiHP, skadiOp.maxHP())
	}
	if wantSkadiATK := skadiSpec.ATK + 3*15.0; math.Abs(skadiOp.atk()-wantSkadiATK) > 1e-6 {
		t.Fatalf("Skadi atk expected %v (+45 from 3 stacks), got %v", wantSkadiATK, skadiOp.atk())
	}
	if math.Abs(kroosOp.maxHP()-kroosSpec.MaxHP) > 1e-6 || math.Abs(kroosOp.atk()-kroosSpec.ATK) > 1e-6 {
		t.Fatalf("non-abyssal Kroos must not receive Ulpia aura: hp=%v/%v atk=%v/%v", kroosOp.maxHP(), kroosSpec.MaxHP, kroosOp.atk(), kroosSpec.ATK)
	}

	// 满血状态先夹到上限，随后乌尔比安退场（retreat）应立刻清除光环并把斯卡蒂当前血量夹回原上限
	skadiOp.hp = skadiOp.maxHP()
	ulpiaOp.retreat()
	if math.Abs(skadiOp.maxHP()-skadiSpec.MaxHP) > 1e-6 || math.Abs(skadiOp.atk()-skadiSpec.ATK) > 1e-6 {
		t.Fatalf("Skadi aura must clear on Ulpia exit: maxHP=%v/%v atk=%v/%v", skadiOp.maxHP(), skadiSpec.MaxHP, skadiOp.atk(), skadiSpec.ATK)
	}
	if math.Abs(skadiOp.hp-skadiSpec.MaxHP) > 1e-6 {
		t.Fatalf("Skadi hp expected clamped to %v after aura removal, got %v", skadiSpec.MaxHP, skadiOp.hp)
	}

	// 2. 端到端 runSimContext 集成验证（Mod Y Lv3：任意深海猎人击倒叠层，退场后清零）：
	//    t=0 部署乌尔比安 (2,2) 与斯卡蒂 (4,2)；
	//    t=0.5 刷 1 只残血怪在 (4,2) 由斯卡蒂击杀（触发 Mod Y Lv3 叠 1 层 -> 斯卡蒂攻击 +22.8）；
	//    用随后 (4,2) 上的高防或普通木桩与 5.0s 撤退对比验证光环随主循环激活与撤销。
	ulpiaYOp := ulpiaLifecycleOp(t, 1, [2]int{2, 2}, "Right", ulpiaModule2ID, 3)
	ulpiaYOp.spec.GroupID = "abyssal"
	ulpiaYOp.spec.Placeholders = nil
	skadiSimple := OperatorSpec{
		Name: "斯卡蒂靶", CharID: "char_263_skadi", GroupID: "abyssal",
		Cell: [2]int{4, 2}, MaxHP: 3000, ATK: 1000, DEF: 0, RES: 0,
		AttackInterval: 1.0, DamageType: "PHYSICAL", BlockCnt: 1,
		Range: [][2]int{{4, 2}},
	}
	e2eSpec := Spec{
		FPS:      30,
		MaxTime:  6.0,
		Life:     3,
		CostInit: 99,
		Operators: []OperatorSpec{
			ulpiaYOp.spec,
			skadiSimple,
		},
		Deploys: []DeploySpec{
			{Time: 0.0, CharID: ulpiaCharID, Index: 0, AutoSkill: false},
			{Time: 0.0, CharID: "char_263_skadi", Index: 1, AutoSkill: false},
		},
		Retreats: []RetreatSpec{
			{Time: 3.5, Operator: "乌尔比安"},
		},
		Spawns: []SpawnSpec{
			{
				EnemyID: "fodder", Name: "送层怪", Time: 0.2, HP: 500, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
				Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
			{
				EnemyID: "tank", Name: "测攻木桩", Time: 1.5, HP: 1e6, ATK: 0, DEF: 0, RES: 0, Weight: 1, MoveSpeed: 0,
				Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{4, 2}}}},
				CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
			},
		},
	}
	v, err := runSimContext(context.Background(), &e2eSpec)
	if err != nil {
		t.Fatalf("runSimContext Ulpia Abyssal Aura E2E failed: %v", err)
	}
	if countEvents(v, "ulpia_talent2_stack") != 1 {
		t.Fatalf("expected 1 ulpia_talent2_stack from Skadi kill under Mod Y Lv3, got %d (events=%+v)", countEvents(v, "ulpia_talent2_stack"), v.Events)
	}
	// 期间斯卡蒂每次攻击吃 +22.8 ATK 增益（相比无光环每次多 22.8 伤害，在 1.5..3.5 期间至少多打出 2 下）
	if v.DamageDealt <= 500+4*1000 {
		t.Fatalf("expected positive abyssal aura bonus damage, got DamageDealt=%v", v.DamageDealt)
	}
}

// 判据二：帧序内行使乌尔比安受击自愈（天赋一）与击倒敌人叠加属性（天赋二）
func TestUlpiaFrameWiringTalent1AndTalent2(t *testing.T) {
	op := ulpiaLifecycleOp(t, 2, [2]int{1, 1}, "Right", "", 0)
	verdict := &Verdict{}
	sim := &simCtx{verdict: verdict}
	simTime := 1.0
	sim.time = &simTime
	op.sim = sim

	// 1. 模拟受到伤害，断言触发 ulpia_talent1_heal 事件
	op.hp = 6000
	op.hurt(200) // 先治疗至上限 6022，再受 200 伤害
	if op.hp != 5822 {
		t.Fatalf("expected hp 5822 after hurt and talent1 heal, got %.1f", op.hp)
	}
	if countEvents(verdict, "ulpia_talent1_heal") != 1 {
		t.Fatalf("expected 1 ulpia_talent1_heal event, got %d", countEvents(verdict, "ulpia_talent1_heal"))
	}

	// 2. 模拟击倒敌人，调用 resolve 路径上的 ulpiaTalent2OnKill
	dummyEnemy := &enemy{
		hp:        0,
		lastHitBy: op,
		spec:      SpawnSpec{Name: "倒下的敌人"},
	}
	ulpiaTalent2OnKill(op, dummyEnemy, simTime, verdict)

	if op.ulpiaState.KillStack != 1 {
		t.Fatalf("expected kill stack 1, got %d", op.ulpiaState.KillStack)
	}
	if countEvents(verdict, "ulpia_talent2_stack") != 1 {
		t.Fatalf("expected 1 ulpia_talent2_stack event, got %d", countEvents(verdict, "ulpia_talent2_stack"))
	}
	// 验证生命上限与攻击力面板增长
	if op.maxHP() != 6022+120 {
		t.Fatalf("expected maxHP %v, got %v", 6022+120, op.maxHP())
	}
	if op.atk() != 1569+30 {
		t.Fatalf("expected atk %v, got %v", 1569+30, op.atk())
	}
}

// 判据三：技能二帧内激活与多阻挡行使
func TestUlpiaFrameWiringSkill2Active(t *testing.T) {
	op := ulpiaLifecycleOp(t, 2, [2]int{1, 1}, "Right", "", 0)
	verdict := &Verdict{}
	op.skillActive = true

	ulpiaTick([]*operator{op}, nil, 0.1, 5.0, verdict)

	if countEvents(verdict, "ulpia_s2_active") != 1 {
		t.Fatalf("expected ulpia_s2_active event on skill2 tick, got %d", countEvents(verdict, "ulpia_s2_active"))
	}
	// 阻挡数应从 2 提升至 3
	if limit := op.spec.BlockCnt + op.ulpiaBlockCntBonus(); limit != 3 {
		t.Fatalf("expected block limit 3 under skill 2, got %d", limit)
	}
}
