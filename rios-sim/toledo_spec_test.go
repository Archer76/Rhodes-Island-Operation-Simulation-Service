package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildToledoOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string, meleeCells [][2]int) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:             "德·托莱多",
		Skill:                slot,
		SkillLevel:           skillLevel,
		Mastery:              mastery,
		Position:             pos,
		Direction:            dir,
		DeployableMeleeCells: meleeCells,
		Entry: LoadoutEntry{
			CharID:    toledoCharID,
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
	if gaps := (toledoHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (toledoHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestToledoSpecAndGaps(t *testing.T) {
	cases := []struct {
		name      string
		elite     int
		level     int
		pot       int
		slot      int
		skillLvl  int
		mod       string
		modLvl    int
		wantScale float64
		wantModSP float64
	}{
		{"E0_S1", 0, 50, 1, 1, 7, "", 0, 1.0, 0},
		{"E1_P1_S1", 1, 70, 1, 1, 7, "", 0, 1.08, 0},
		{"E1_P5_S2", 1, 70, 5, 2, 7, "", 0, 1.10, 0},
		{"E2_P1_S1", 2, 80, 1, 1, 10, "", 0, 1.16, 0},
		{"E2_P5_S2", 2, 80, 5, 2, 10, "", 0, 1.18, 0},
		{"E2_P1_Mod1_S1", 2, 80, 1, 1, 10, toledoModuleID, 1, 1.16, 0.25},
		{"E2_P1_Mod2_S2", 2, 80, 1, 2, 10, toledoModuleID, 2, 1.18, 0.25},
		{"E2_P5_Mod2_S2", 2, 80, 5, 2, 10, toledoModuleID, 2, 1.20, 0.25},
		{"E2_P1_Mod3_S1", 2, 80, 1, 1, 10, toledoModuleID, 3, 1.19, 0.25},
		{"E2_P5_Mod3_S2", 2, 80, 5, 2, 10, toledoModuleID, 3, 1.21, 0.25},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op := buildToledoOp(t, tc.elite, tc.level, tc.pot, tc.slot, tc.skillLvl, tc.mod, tc.modLvl, [2]int{2, 2}, "Right", nil)
			rt, ok := getOperatorState[toledoRuntime](op)
			if !ok {
				t.Fatalf("missing toledoRuntime")
			}
			if math.Abs(rt.cfg.DamageScale-tc.wantScale) > 1e-6 {
				t.Fatalf("DamageScale=%v, want %v", rt.cfg.DamageScale, tc.wantScale)
			}
			if math.Abs(rt.cfg.ModSPPerSec-tc.wantModSP) > 1e-6 {
				t.Fatalf("ModSPPerSec=%v, want %v", rt.cfg.ModSPPerSec, tc.wantModSP)
			}
			if op.spec.DamageType != "MAGIC" {
				t.Fatalf("DamageType=%q, want MAGIC", op.spec.DamageType)
			}
		})
	}

	// 负面用例 1：缺少 custom_sources
	if gaps := (toledoHandler{}).RemainingGaps(OperatorSpec{CharID: toledoCharID, Name: "德·托莱多"}, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for missing source")
	}

	// 负面用例 2：篡改模组 ID 与关闭 ConsumerImplemented
	op := buildToledoOp(t, 2, 80, 5, 2, 10, toledoModuleID, 3, [2]int{2, 2}, "Right", nil)
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, toledoSourceKey)
	if err != nil || !ok || src == nil {
		t.Fatalf("missing custom source")
	}
	badSrc := *src
	badSrc.ModuleID = "uniequip_999_fake"
	rawBad, _ := json.Marshal(&badSrc)
	badOp := op.spec
	badOp.CustomSources = map[string]json.RawMessage{toledoSourceKey: rawBad}
	if gaps := (toledoHandler{}).RemainingGaps(badOp, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for unrecognized module")
	}

	badSrc2 := *src
	badSrc2.ConsumerImplemented = false
	rawBad2, _ := json.Marshal(&badSrc2)
	badOp2 := op.spec
	badOp2.CustomSources = map[string]json.RawMessage{toledoSourceKey: rawBad2}
	if gaps := (toledoHandler{}).RemainingGaps(badOp2, 0); len(gaps) == 0 {
		t.Fatalf("expected gap when ConsumerImplemented=false")
	}
}

func TestToledoTalentFragile(t *testing.T) {
	toledo := buildToledoOp(t, 2, 80, 5, 1, 10, toledoModuleID, 3, [2]int{2, 2}, "Right", nil)
	blocker := &operator{
		spec: OperatorSpec{CharID: "blocker", Name: "阻挡者", MaxHP: 5000, BlockCnt: 3},
		hp:   5000,
		cell: [2]float64{3, 2},
	}
	farBlocker := &operator{
		spec: OperatorSpec{CharID: "far_blocker", Name: "远处阻挡者", MaxHP: 5000, BlockCnt: 3},
		hp:   5000,
		cell: [2]float64{9, 2},
	}

	inRangeBlocked := newEnemy(SpawnSpec{Name: "范围内被阻挡", HP: 10000}, 0, [2]float64{3, 2}, nil)
	inRangeBlocked.blockedBy = blocker
	inRangeUnblocked := newEnemy(SpawnSpec{Name: "范围内未阻挡", HP: 10000}, 1, [2]float64{3, 2}, nil)
	outRangeBlocked := newEnemy(SpawnSpec{Name: "范围外被阻挡", HP: 10000}, 2, [2]float64{9, 2}, nil)
	outRangeBlocked.blockedBy = farBlocker

	ops := []*operator{toledo, blocker, farBlocker}
	enemies := []*enemy{inRangeBlocked, inRangeUnblocked, outRangeBlocked}

	(toledoHandler{}).Tick(ops, enemies, gameLogicDT, 1.0, nil, nil)

	// 模组 3 级潜 5 脆弱 = 21% -> 1000 * 1.21 = 1210
	d1 := inRangeBlocked.takeTyped(1000, "TRUE", toledo, false)
	d2 := inRangeUnblocked.takeTyped(1000, "TRUE", toledo, false)
	d3 := outRangeBlocked.takeTyped(1000, "TRUE", toledo, false)
	if math.Abs(d1-1210) > 1e-6 {
		t.Fatalf("in-range blocked enemy damage=%v, want 1210", d1)
	}
	if math.Abs(d2-1000) > 1e-6 {
		t.Fatalf("in-range unblocked enemy damage=%v, want 1000", d2)
	}
	if math.Abs(d3-1000) > 1e-6 {
		t.Fatalf("out-of-range blocked enemy damage=%v, want 1000", d3)
	}

	// 德·托莱多撤退后，脆弱必须立即清除
	(toledoHandler{}).OnExit(toledo, 2.0, nil)
	dAfterExit := inRangeBlocked.takeTyped(1000, "TRUE", blocker, false)
	if math.Abs(dAfterExit-1000) > 1e-6 {
		t.Fatalf("damage after Toledo exit=%v, want 1000 (fragile leaked)", dAfterExit)
	}
}

func TestToledoModuleEliteSPRecovery(t *testing.T) {
	runSPGain := func(mod string, modLvl int, enemyLevelType string, enemyPos [2]float64) float64 {
		toledo := buildToledoOp(t, 2, 80, 1, 1, 10, mod, modLvl, [2]int{2, 2}, "Right", nil)
		toledo.sp = 0
		e := newEnemy(SpawnSpec{Name: "测试敌", HP: 10000, LevelType: enemyLevelType}, 0, enemyPos, nil)
		ops := []*operator{toledo}
		enemies := []*enemy{e}
		now := 0.0
		toledo.sim = &simCtx{ops: &ops, enemies: &enemies, time: &now}
		// 推进 4 秒（120 帧）
		for f := 0; f < 120; f++ {
			now = float64(f) * gameLogicDT
			skillTickFrame(ops, now, &Spec{}, nil, nil)
			(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, nil, nil)
		}
		return toledo.sp
	}

	// 模组 + 范围内 ELITE -> +0.25/s => 4s 共 5.0 SP
	spElite := runSPGain(toledoModuleID, 1, "ELITE", [2]float64{3, 2})
	if math.Abs(spElite-5.0) > 1e-5 {
		t.Fatalf("module + ELITE in range SP=%v, want 5.0", spElite)
	}
	// 模组 + 范围内 BOSS -> +0.25/s => 4s 共 5.0 SP
	spBoss := runSPGain(toledoModuleID, 3, "BOSS", [2]float64{4, 2})
	if math.Abs(spBoss-5.0) > 1e-5 {
		t.Fatalf("module + BOSS in range SP=%v, want 5.0", spBoss)
	}
	// 模组 + 范围内 NORMAL -> 不加速 => 4.0 SP
	spNormal := runSPGain(toledoModuleID, 3, "NORMAL", [2]float64{3, 2})
	if math.Abs(spNormal-4.0) > 1e-5 {
		t.Fatalf("module + NORMAL in range SP=%v, want 4.0", spNormal)
	}
	// 模组 + 范围外 ELITE -> 不加速 => 4.0 SP
	spOut := runSPGain(toledoModuleID, 3, "ELITE", [2]float64{9, 2})
	if math.Abs(spOut-4.0) > 1e-5 {
		t.Fatalf("module + ELITE out of range SP=%v, want 4.0", spOut)
	}
	// 无模组 + 范围内 BOSS -> 不加速 => 4.0 SP
	spNoMod := runSPGain("", 0, "BOSS", [2]float64{3, 2})
	if math.Abs(spNoMod-4.0) > 1e-5 {
		t.Fatalf("no module + BOSS in range SP=%v, want 4.0", spNoMod)
	}
}

func TestToledoS1AtkAndWeaken(t *testing.T) {
	toledo := buildToledoOp(t, 2, 80, 1, 1, 10, "", 0, [2]int{2, 2}, "Right", nil)
	baseATK := toledo.atk()

	blocker := &operator{
		spec: OperatorSpec{CharID: "blocker", Name: "阻挡者", MaxHP: 5000, BlockCnt: 3},
		hp:   5000,
		cell: [2]float64{3, 2},
	}
	inRangeBlocked := newEnemy(SpawnSpec{Name: "被阻挡", HP: 10000, ATK: 1000}, 0, [2]float64{3, 2}, nil)
	inRangeBlocked.blockedBy = blocker
	inRangeUnblocked := newEnemy(SpawnSpec{Name: "未阻挡", HP: 10000, ATK: 1000}, 1, [2]float64{3, 2}, nil)
	outRangeBlocked := newEnemy(SpawnSpec{Name: "范围外", HP: 10000, ATK: 1000}, 2, [2]float64{9, 2}, nil)
	outRangeBlocked.blockedBy = blocker

	ops := []*operator{toledo, blocker}
	enemies := []*enemy{inRangeBlocked, inRangeUnblocked, outRangeBlocked}
	now := 1.0
	toledo.sim = &simCtx{ops: &ops, enemies: &enemies, time: &now}

	// 开启 S1（专3: +100% 攻击力，-25% 敌方攻击力）
	toledo.sp = toledo.spec.Skill.SPCost
	activate(toledo, now, nil, nil, &Verdict{}, false)
	(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, nil, nil)

	if math.Abs(toledo.atk()-baseATK*2.0) > 1e-5 {
		t.Fatalf("S1 active ATK=%v, want %v", toledo.atk(), baseATK*2.0)
	}
	if got := computeEnemyAttackATK(inRangeBlocked, ops); math.Abs(got-750) > 1e-5 {
		t.Fatalf("in-range blocked enemy ATK=%v, want 750", got)
	}
	if got := computeEnemyAttackATK(inRangeUnblocked, ops); math.Abs(got-1000) > 1e-5 {
		t.Fatalf("in-range unblocked enemy ATK=%v, want 1000", got)
	}
	if got := computeEnemyAttackATK(outRangeBlocked, ops); math.Abs(got-1000) > 1e-5 {
		t.Fatalf("out-of-range blocked enemy ATK=%v, want 1000", got)
	}

	// 收技后虚弱立即消失
	deactivate(toledo)
	(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now+1, nil, nil)
	if got := computeEnemyAttackATK(inRangeBlocked, ops); math.Abs(got-1000) > 1e-5 {
		t.Fatalf("enemy ATK after S1 end=%v, want 1000", got)
	}
}

func TestToledoS2AmplifySummonAndTremble(t *testing.T) {
	meleeCells := [][2]int{{3, 2}, {4, 2}, {3, 3}}
	toledo := buildToledoOp(t, 2, 80, 5, 2, 10, toledoModuleID, 3, [2]int{2, 2}, "Right", meleeCells)

	// 4 个在 (3,2) 的地面敌人，以及 1 个在 (3,2) 免疫战栗的敌人，1 个在 (7,2) 九宫格外的敌人
	e1 := newEnemy(SpawnSpec{Name: "敌1", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL"}, 0, [2]float64{3, 2}, nil)
	e2 := newEnemy(SpawnSpec{Name: "敌2", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL"}, 1, [2]float64{3, 2}, nil)
	e3 := newEnemy(SpawnSpec{Name: "敌3", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL"}, 2, [2]float64{3, 2}, nil)
	e4 := newEnemy(SpawnSpec{Name: "敌4", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL"}, 3, [2]float64{3, 2}, nil)
	eFar := newEnemy(SpawnSpec{Name: "远敌", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL"}, 4, [2]float64{7, 2}, nil)
	eImmune := newEnemy(SpawnSpec{Name: "免战栗", HP: 10000, ATK: 600, Interval: 1.0, DamageType: "PHYSICAL", Immunities: map[string]bool{"disarmedCombatImmune": true}}, 5, [2]float64{4, 2}, nil)

	ops := []*operator{toledo}
	enemies := []*enemy{e1, e2, e3, e4, eFar, eImmune}
	onField := map[string]*operator{toledoCharID: toledo}
	now := 10.0
	frame := 300
	cost := 50.0
	verdict := &Verdict{}
	spec := &Spec{DeployLimit: 8}
	sc := &simCtx{
		spec:    spec,
		ops:     &ops,
		enemies: &enemies,
		onField: onField,
		time:    &now,
		frame:   &frame,
		cost:    &cost,
		verdict: verdict,
	}
	toledo.sim = sc

	// 开启 S2（专3: 天赋倍率 x2.0，召唤征服者传说阻挡3持续20s，登场战栗7s）
	toledo.sp = toledo.spec.Skill.SPCost
	activate(toledo, now, spec, &cost, verdict, false)

	rt, _ := getOperatorState[toledoRuntime](toledo)
	if rt.tokenOp == nil || !rt.tokenOp.alive() {
		t.Fatalf("expected S2 to summon token_10067_toledo_tldptm")
	}
	tok := rt.tokenOp
	if tok.spec.CharID != toledoTokenID || tok.spec.MaxHP != 6000 || tok.spec.DEF != 500 || tok.spec.RES != 20 || tok.spec.BlockCnt != 3 {
		t.Fatalf("unexpected token stats: %+v", tok.spec)
	}
	if cellOf(tok.cell) != [2]int{3, 2} {
		t.Fatalf("expected token at [3,2] (enemy melee cell), got %v", tok.cell)
	}

	// 验证阻挡：征服者传说阻挡 3 个敌人（e1, e2, e3），第 4 个（e4）无法被阻挡
	updateBlocking(ops, enemies)
	if len(tok.blocking) != 3 {
		t.Fatalf("token blocking count=%d, want 3", len(tok.blocking))
	}
	if e1.blockedBy != tok || e2.blockedBy != tok || e3.blockedBy != tok || e4.blockedBy != nil {
		t.Fatalf("unexpected blocking assignment: e1=%v e2=%v e3=%v e4=%v", e1.blockedBy, e2.blockedBy, e3.blockedBy, e4.blockedBy)
	}

	// 刷新光环并验证 S2 脆弱倍率放大：0.21 * 2.0 = 0.42 -> 1000 * 1.42 = 1420
	(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, spec, verdict)
	dmg := e1.takeTyped(1000, "TRUE", toledo, false)
	if math.Abs(dmg-1420) > 1e-6 {
		t.Fatalf("S2 amplified fragile damage=%v, want 1420", dmg)
	}

	// 验证战栗：e1 在九宫格内且被阻挡 -> 战栗生效无法普通攻击
	if !toledoTrembleBlocked(e1, ops) {
		t.Fatalf("expected e1 to be tremble-blocked")
	}
	if toledoTrembleBlocked(eFar, ops) {
		t.Fatalf("expected far enemy not to be tremble-blocked")
	}
	// 免疫战栗的敌人即使被阻挡也不受影响
	eImmune.blockedBy = tok
	if toledoTrembleBlocked(eImmune, ops) {
		t.Fatalf("expected disarmedCombatImmune enemy not to be tremble-blocked")
	}
	eImmune.blockedBy = nil

	// 跑 2 秒敌方攻击帧：战栗期间 e1/e2/e3 不得攻击征服者传说，召唤物满血
	hpBefore := tok.hp
	for i := 0; i < 60; i++ {
		now += gameLogicDT
		(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, spec, verdict)
		enemiesAttackFrame(ops, enemies, now, spec, verdict)
	}
	if tok.hp != hpBefore {
		t.Fatalf("token took damage during tremble: before=%v after=%v", hpBefore, tok.hp)
	}

	// 推进超过 7 秒战栗时间：战栗结束，敌人可以攻击征服者传说
	for i := 0; i < 180; i++ {
		now += gameLogicDT
		(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, spec, verdict)
	}
	if toledoTrembleBlocked(e1, ops) {
		t.Fatalf("expected tremble to expire after 7s")
	}
	for i := 0; i < 45; i++ {
		now += gameLogicDT
		enemiesAttackFrame(ops, enemies, now, spec, verdict)
	}
	if tok.hp >= hpBefore {
		t.Fatalf("expected token to take damage after tremble expired: before=%v after=%v", hpBefore, tok.hp)
	}

	// 推进至召唤物 20s 到期（t >= 30.0）：征服者传说自动消失并释放阻挡
	now = 30.05
	(toledoHandler{}).Tick(ops, enemies, gameLogicDT, now, spec, verdict)
	if tok.alive() || rt.tokenOp != nil {
		t.Fatalf("expected token to expire at t=30s (alive=%v, tokenOp=%v)", tok.alive(), rt.tokenOp)
	}
	if e1.blockedBy != nil || e2.blockedBy != nil || e3.blockedBy != nil {
		t.Fatalf("expected token exit to release blocking")
	}
}

func TestToledoProductionBuildSpecAndRunSim(t *testing.T) {
	cases := []struct {
		name   string
		mod    string
		modLvl int
		slot   int
	}{
		{"NoMod_S1", "", 0, 1},
		{"NoMod_S2", "", 0, 2},
		{"Mod3_S1", toledoModuleID, 3, 1},
		{"Mod3_S2", toledoModuleID, 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":       toledoCharID,
				"name":         "德·托莱多",
				"elite":        2,
				"level":        80,
				"potential":    5,
				"mainSkillLvl": 7,
			}
			if tc.mod != "" {
				entry["module"] = tc.mod
				entry["moduleLevel"] = tc.modLvl
			}
			data, _ := json.Marshal([]any{entry})
			roster, _ := json.Marshal(writeTempRoster(t, string(data)))
			// main_01-07 高台格 [3,3] 朝下覆盖地面路径 [3,2]/[3,1] 等近战位
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"德·托莱多","position":[3,3],"direction":"Down","time":12,"skill":%d,"auto_skill":true}]}`, tc.slot)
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
			entityDeployed := false
			for _, ev := range v.Events {
				if ev.Kind == "skill" && ev.Who == "德·托莱多" {
					skillUsed = true
				}
				if ev.Kind == "entity_deploy" && ev.Who == "征服者传说" {
					entityDeployed = true
				}
			}
			if !skillUsed {
				t.Fatalf("expected Toledo skill activation in production sim; rejected=%v events=%+v", v.DeployRejected, v.Events)
			}
			if tc.slot == 2 && !entityDeployed {
				t.Fatalf("expected S2 to deploy 征服者传说 in production sim; events=%+v", v.Events)
			}
		})
	}
}
