package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildHboundOp(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string, walkable [][2]int) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:      "旅骨",
		Skill:         slot,
		SkillLevel:    skillLevel,
		Mastery:       mastery,
		Position:      pos,
		Direction:     dir,
		WalkableCells: walkable,
		Entry: LoadoutEntry{
			CharID:    hboundCharID,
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
	if gaps := (hboundHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (hboundHandler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func TestHboundSpecAndGaps(t *testing.T) {
	// 1. E0/E1/E2 + 潜能 + 模组 Lv1-3 全覆盖验证
	cases := []struct {
		name           string
		elite          int
		level          int
		pot            int
		slot           int
		skillLvl       int
		mod            string
		modLvl         int
		wantHasTalent  bool
		wantHitRate    float64
		wantHeavyRate  float64
		wantModSP      float64
		wantMaxCharge  int
		wantUnitDur    float64
		wantUnitRadius float64
	}{
		{"E0_S1_Lv1", 0, 50, 1, 1, 1, "", 0, false, 0, 0, 0, 1, 8.0, 1.5},
		{"E0_S1_Lv7", 0, 50, 1, 1, 7, "", 0, false, 0, 0, 0, 2, 9.0, 1.5},
		{"E1_P1_S1_Lv6", 1, 70, 1, 1, 6, "", 0, true, -0.05, -0.09, 0, 1, 8.0, 1.5},
		{"E1_P5_S2_Lv7", 1, 70, 5, 2, 7, "", 0, true, -0.06, -0.11, 0, 1, 32.0, 2.0},
		{"E2_P1_S1_Lv10", 2, 80, 1, 1, 10, "", 0, true, -0.09, -0.13, 0, 2, 10.0, 1.5},
		{"E2_P5_S2_Lv10", 2, 80, 5, 2, 10, "", 0, true, -0.10, -0.15, 0, 1, 35.0, 2.0},
		{"E2_P1_Mod1_S1", 2, 80, 1, 1, 10, hboundModuleID, 1, true, -0.09, -0.13, 0.1, 2, 10.0, 1.5},
		{"E2_P1_Mod2_S2", 2, 80, 1, 2, 10, hboundModuleID, 2, true, -0.12, -0.16, 0.1, 1, 35.0, 2.0},
		{"E2_P5_Mod2_S2", 2, 80, 5, 2, 10, hboundModuleID, 2, true, -0.13, -0.18, 0.1, 1, 35.0, 2.0},
		{"E2_P1_Mod3_S1", 2, 80, 1, 1, 10, hboundModuleID, 3, true, -0.14, -0.18, 0.1, 2, 10.0, 1.5},
		{"E2_P5_Mod3_S2", 2, 80, 5, 2, 10, hboundModuleID, 3, true, -0.15, -0.20, 0.1, 1, 35.0, 2.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op := buildHboundOp(t, tc.elite, tc.level, tc.pot, tc.slot, tc.skillLvl, tc.mod, tc.modLvl, [2]int{2, 2}, "Right", nil)
			rt, ok := getOperatorState[hboundRuntime](op)
			if !ok {
				t.Fatalf("missing hboundRuntime")
			}
			if rt.cfg.HasTalent != tc.wantHasTalent {
				t.Fatalf("HasTalent=%v, want %v", rt.cfg.HasTalent, tc.wantHasTalent)
			}
			if math.Abs(rt.cfg.TalentHitRate-tc.wantHitRate) > 1e-6 {
				t.Fatalf("TalentHitRate=%v, want %v", rt.cfg.TalentHitRate, tc.wantHitRate)
			}
			if math.Abs(rt.cfg.TalentHeavyHitRate-tc.wantHeavyRate) > 1e-6 {
				t.Fatalf("TalentHeavyHitRate=%v, want %v", rt.cfg.TalentHeavyHitRate, tc.wantHeavyRate)
			}
			if math.Abs(rt.cfg.ModSPPerSec-tc.wantModSP) > 1e-6 {
				t.Fatalf("ModSPPerSec=%v, want %v", rt.cfg.ModSPPerSec, tc.wantModSP)
			}
			if op.spec.Skill == nil {
				t.Fatalf("expected non-nil SkillSpec")
			}
			if op.spec.Skill.Infinite || op.spec.Skill.Duration != 0 {
				t.Fatalf("expected instant skill (Infinite=false, Duration=0), got Infinite=%v Duration=%v",
					op.spec.Skill.Infinite, op.spec.Skill.Duration)
			}
			if op.spec.Skill.MaxCharge != tc.wantMaxCharge {
				t.Fatalf("MaxCharge=%d, want %d", op.spec.Skill.MaxCharge, tc.wantMaxCharge)
			}
			if math.Abs(rt.cfg.UnitDuration-tc.wantUnitDur) > 1e-6 {
				t.Fatalf("UnitDuration=%v, want %v", rt.cfg.UnitDuration, tc.wantUnitDur)
			}
			if math.Abs(rt.cfg.UnitRadius-tc.wantUnitRadius) > 1e-6 {
				t.Fatalf("UnitRadius=%v, want %v", rt.cfg.UnitRadius, tc.wantUnitRadius)
			}
		})
	}

	// 2. S1/S2 全等级 Lv1-10 零缺口校验
	for _, slot := range []int{1, 2} {
		for lvl := 1; lvl <= 10; lvl++ {
			elite := 2
			if lvl <= 7 && slot == 1 {
				elite = 0
			} else if lvl <= 7 && slot == 2 {
				elite = 1
			}
			op := buildHboundOp(t, elite, 50, 1, slot, lvl, "", 0, [2]int{2, 2}, "Right", nil)
			if gaps := (hboundHandler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
				t.Fatalf("slot=%d lvl=%d unexpected gaps: %+v", slot, lvl, gaps)
			}
		}
	}

	// 3. 负面用例：缺失源、未认领模组、ConsumerImplemented=false
	if gaps := (hboundHandler{}).RemainingGaps(OperatorSpec{CharID: hboundCharID, Name: "旅骨"}, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for missing source")
	}
	op := buildHboundOp(t, 2, 80, 5, 2, 10, hboundModuleID, 3, [2]int{2, 2}, "Right", nil)
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, hboundSourceKey)
	if err != nil || !ok || src == nil {
		t.Fatalf("missing custom source")
	}
	badSrc := *src
	badSrc.ModuleID = "uniequip_999_fake"
	rawBad, _ := json.Marshal(&badSrc)
	badOp := op.spec
	badOp.CustomSources = map[string]json.RawMessage{hboundSourceKey: rawBad}
	if gaps := (hboundHandler{}).RemainingGaps(badOp, 0); len(gaps) == 0 {
		t.Fatalf("expected gap for unrecognized module")
	}
	badSrc2 := *src
	badSrc2.ConsumerImplemented = false
	rawBad2, _ := json.Marshal(&badSrc2)
	badOp2 := op.spec
	badOp2.CustomSources = map[string]json.RawMessage{hboundSourceKey: rawBad2}
	if gaps := (hboundHandler{}).RemainingGaps(badOp2, 0); len(gaps) == 0 {
		t.Fatalf("expected gap when ConsumerImplemented=false")
	}
}

func TestHboundS1AlchemyUnitSlowDoTAndExit(t *testing.T) {
	hbound := buildHboundOp(t, 2, 80, 5, 1, 10, hboundModuleID, 3, [2]int{2, 2}, "Right", nil)
	now := 0.0
	groundIn := newEnemy(SpawnSpec{
		Name: "地面轻甲", HP: 10000, RES: 20, Weight: 1, MoveSpeed: 1.0,
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1}},
	}, 0, [2]float64{3, 2}, nil)
	groundOut := newEnemy(SpawnSpec{
		Name: "范围外地面", HP: 10000, RES: 20, Weight: 1, MoveSpeed: 1.0,
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{7, 2}, {6, 2}}, Length: 1}},
	}, 1, [2]float64{7, 2}, nil)
	flyingIn := newEnemy(SpawnSpec{
		Name: "无人机", HP: 10000, RES: 20, Weight: 1, MoveSpeed: 1.0, IsFlying: true,
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 2}, {2, 2}}, Length: 1}},
	}, 2, [2]float64{3, 2}, nil)

	ops := []*operator{hbound}
	enemies := []*enemy{groundIn, groundOut, flyingIn}
	ctx := &simCtx{
		spec:    &Spec{SpeedScale: 1.0},
		objs:    &ops,
		ops:     &ops,
		enemies: &enemies,
		time:    &now,
	}
	hbound.sim = ctx
	for _, e := range enemies {
		e.sim = ctx
	}

	// 开启 S1：投掷炼金单元至地面敌人 (3,2)，半径 1.5，持续 10s，减速 -50%，每秒 80% ATK 法术伤害
	(hboundHandler{}).OnSkillActivate(hbound, now, false, nil)
	rt, _ := getOperatorState[hboundRuntime](hbound)
	if len(rt.units) != 1 {
		t.Fatalf("expected 1 alchemy unit, got %d", len(rt.units))
	}

	// 验证减速：地面范围内敌人移速 0.5，范围外与空中敌人仍为 1.0
	if got := ctx.EnemyMoveSpeed(0); math.Abs(got-0.5) > 1e-6 {
		t.Fatalf("groundIn speed=%v, want 0.5", got)
	}
	if got := ctx.EnemyMoveSpeed(1); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("groundOut speed=%v, want 1.0", got)
	}
	if got := ctx.EnemyMoveSpeed(2); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("flyingIn speed=%v, want 1.0", got)
	}

	// 验证 advance 真实按 0.5 格/秒推进 1 秒
	startX := groundIn.position[0]
	advance(groundIn, 1.0, 1.0, 1.0)
	if moved := startX - groundIn.position[0]; math.Abs(moved-0.5) > 1e-6 {
		t.Fatalf("groundIn moved %v in 1s, want 0.5", moved)
	}
	groundIn.position = [2]float64{3, 2}

	// 推进整整 10s（300 帧），验证恰好 10 次法伤且 10s 到期清理
	verdict := &Verdict{}
	for step := 1; step <= 300; step++ {
		now = float64(step) * gameLogicDT
		(hboundHandler{}).Tick(ops, enemies, gameLogicDT, now, nil, verdict)
	}
	wantTickDmg := resolveDamage(hbound.atk(), "MAGIC", 0.80, 0, 20, 0)
	wantTotal := wantTickDmg * 10.0
	if got := 10000 - groundIn.hp; math.Abs(got-wantTotal) > 1e-3 {
		t.Fatalf("groundIn total DoT=%v, want %v (10 ticks of %v)", got, wantTotal, wantTickDmg)
	}
	if groundOut.hp != 10000 || flyingIn.hp != 10000 {
		t.Fatalf("expected groundOut/flyingIn undamaged, got %v / %v", groundOut.hp, flyingIn.hp)
	}
	if len(rt.units) != 0 {
		t.Fatalf("expected alchemy unit expired after 10s, got %d remaining", len(rt.units))
	}
	if got := ctx.EnemyMoveSpeed(0); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("expected groundIn speed restored to 1.0 after expiry, got %v", got)
	}

	// 离场清理验证
	(hboundHandler{}).OnSkillActivate(hbound, now, false, nil)
	if len(rt.units) != 1 {
		t.Fatalf("expected 1 active unit before exit")
	}
	(hboundHandler{}).OnExit(hbound, now, verdict)
	if got := ctx.EnemyMoveSpeed(0); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("expected speed restored after OnExit, got %v", got)
	}
}

func TestHboundS2AlchemyUnitWeightBonusAndSlow(t *testing.T) {
	hbound := buildHboundOp(t, 2, 80, 5, 2, 10, "", 0, [2]int{2, 2}, "Right", nil)
	now := 0.0
	light := newEnemy(SpawnSpec{Name: "轻型地面", HP: 20000, RES: 0, Weight: 2, MoveSpeed: 1.0}, 0, [2]float64{3, 2}, nil)
	heavy := newEnemy(SpawnSpec{Name: "重型地面", HP: 20000, RES: 0, Weight: 3, MoveSpeed: 1.0}, 1, [2]float64{3, 2}, nil)
	flyingHeavy := newEnemy(SpawnSpec{Name: "重型空中", HP: 20000, RES: 0, Weight: 4, MoveSpeed: 1.0, IsFlying: true}, 2, [2]float64{3, 2}, nil)

	ops := []*operator{hbound}
	enemies := []*enemy{light, heavy, flyingHeavy}
	ctx := &simCtx{
		spec:    &Spec{SpeedScale: 1.0},
		objs:    &ops,
		ops:     &ops,
		enemies: &enemies,
		time:    &now,
	}
	hbound.sim = ctx
	for _, e := range enemies {
		e.sim = ctx
	}

	// 开启 S2 Lv10：dur=35s, radius=2.0, atk_scale=0.20, heavy_atk_scale=1.80, move_speed=-0.70 (仅重量>=3)
	(hboundHandler{}).OnSkillActivate(hbound, now, false, nil)

	// 验证减速：重量 < 3 不减速（1.0），重量 >= 3 减速 -70%（0.3），空中不减速（1.0）
	if got := ctx.EnemyMoveSpeed(0); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("light speed=%v, want 1.0", got)
	}
	if got := ctx.EnemyMoveSpeed(1); math.Abs(got-0.3) > 1e-6 {
		t.Fatalf("heavy speed=%v, want 0.3", got)
	}
	if got := ctx.EnemyMoveSpeed(2); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("flyingHeavy speed=%v, want 1.0", got)
	}

	// 推进 1 秒（30 帧），验证单跳伤害
	verdict := &Verdict{}
	for step := 1; step <= 30; step++ {
		now = float64(step) * gameLogicDT
		(hboundHandler{}).Tick(ops, enemies, gameLogicDT, now, nil, verdict)
	}
	wantLight := resolveDamage(hbound.atk(), "MAGIC", 0.20, 0, 0, 0)
	wantHeavy := wantLight + resolveDamage(hbound.atk(), "MAGIC", 1.80, 0, 0, 0)
	if got := 20000 - light.hp; math.Abs(got-wantLight) > 1e-3 {
		t.Fatalf("light 1s dmg=%v, want %v", got, wantLight)
	}
	if got := 20000 - heavy.hp; math.Abs(got-wantHeavy) > 1e-3 {
		t.Fatalf("heavy 1s dmg=%v, want %v", got, wantHeavy)
	}
	if flyingHeavy.hp != 20000 {
		t.Fatalf("flyingHeavy should take 0 dmg, hp=%v", flyingHeavy.hp)
	}
}

func TestHboundTalentHitRateReductionDeterministic(t *testing.T) {
	// 1. E0 无天赋：即使炼金单元在场，也不消耗 probRNG 且不触发未命中
	hboundE0 := buildHboundOp(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 2}, "Right", nil)
	ally := &operator{
		spec: OperatorSpec{CharID: "ally_def", Name: "重装友方", MaxHP: 100000, DEF: 0, RES: 0, BlockCnt: 3},
		hp:   100000,
		cell: [2]float64{3, 2},
	}
	heavyEnemy := newEnemy(SpawnSpec{Name: "重装敌", HP: 10000, ATK: 100, Weight: 3, DamageType: "PHYSICAL"}, 0, [2]float64{3, 2}, nil)
	opsE0 := []*operator{hboundE0, ally}
	enemies := []*enemy{heavyEnemy}
	now := 0.0
	ctxE0 := &simCtx{spec: &Spec{}, objs: &opsE0, ops: &opsE0, enemies: &enemies, time: &now}
	hboundE0.sim = ctxE0
	(hboundHandler{}).OnSkillActivate(hboundE0, now, false, nil)
	resolveEnemyAttackHits(heavyEnemy, ally, opsE0, enemies, 100, 20, "PHYSICAL", 0, now, nil)
	if hboundE0.probRNG != nil && hboundE0.probRNG.draws != 0 {
		t.Fatalf("expected 0 probRNG draws at E0, got %d", hboundE0.probRNG.draws)
	}
	if ally.hp != 100000-2000 {
		t.Fatalf("expected all 20 hits to land at E0, ally.hp=%v", ally.hp)
	}

	// 2. E2 P5 Mod3：地面轻型 -15%，地面重型 -20%，对物理与法术生效，对真实伤害与空中敌人零消耗零未命中
	hboundMod3 := buildHboundOp(t, 2, 80, 5, 2, 10, hboundModuleID, 3, [2]int{2, 2}, "Right", nil)
	hboundMod3.spec.RNGSeed = 42
	ally2 := &operator{
		spec: OperatorSpec{CharID: "ally_def", Name: "重装友方", MaxHP: 1000000, DEF: 0, RES: 0, BlockCnt: 3},
		hp:   1000000,
		cell: [2]float64{3, 2},
	}
	lightEnemy := newEnemy(SpawnSpec{Name: "轻型敌", HP: 10000, ATK: 100, Weight: 2, DamageType: "PHYSICAL"}, 0, [2]float64{3, 2}, nil)
	heavyEnemy2 := newEnemy(SpawnSpec{Name: "重型敌", HP: 10000, ATK: 100, Weight: 3, DamageType: "MAGIC"}, 1, [2]float64{3, 2}, nil)
	flyingEnemy := newEnemy(SpawnSpec{Name: "空中敌", HP: 10000, ATK: 100, Weight: 3, IsFlying: true, DamageType: "PHYSICAL"}, 2, [2]float64{3, 2}, nil)
	ops2 := []*operator{hboundMod3, ally2}
	enemies2 := []*enemy{lightEnemy, heavyEnemy2, flyingEnemy}
	ctx2 := &simCtx{spec: &Spec{}, objs: &ops2, ops: &ops2, enemies: &enemies2, time: &now}
	hboundMod3.sim = ctx2

	// 未投掷炼金单元前：零抽样
	resolveEnemyAttackHits(heavyEnemy2, ally2, ops2, enemies2, 100, 10, "MAGIC", 0, now, nil)
	if hboundMod3.probRNG != nil && hboundMod3.probRNG.draws != 0 {
		t.Fatalf("expected 0 probRNG draws without alchemy unit, got %d", hboundMod3.probRNG.draws)
	}

	// 投掷炼金单元
	(hboundHandler{}).OnSkillActivate(hboundMod3, now, false, nil)

	// 空中敌人与真实伤害均不触发且不消耗 RNG
	hpBefore := ally2.hp
	resolveEnemyAttackHits(flyingEnemy, ally2, ops2, enemies2, 100, 10, "PHYSICAL", 0, now, nil)
	resolveEnemyAttackHits(heavyEnemy2, ally2, ops2, enemies2, 100, 10, "TRUE", 0, now, nil)
	if hboundMod3.probRNG != nil && hboundMod3.probRNG.draws != 0 {
		t.Fatalf("expected 0 probRNG draws for flying/TRUE attacks, got %d", hboundMod3.probRNG.draws)
	}
	if hpBefore-ally2.hp != 2000 {
		t.Fatalf("expected full damage for flying/TRUE attacks, took %v", hpBefore-ally2.hp)
	}

	// 轻型敌人（-15%）攻击 200 段物理，重型敌人（-20%）攻击 200 段法术
	hpBeforeLight := ally2.hp
	resolveEnemyAttackHits(lightEnemy, ally2, ops2, enemies2, 100, 200, "PHYSICAL", 0, now, nil)
	lightHits := int(math.Round((hpBeforeLight - ally2.hp) / 100.0))
	lightMisses := 200 - lightHits

	hpBeforeHeavy := ally2.hp
	resolveEnemyAttackHits(heavyEnemy2, ally2, ops2, enemies2, 100, 200, "MAGIC", 0, now, nil)
	heavyHits := int(math.Round((hpBeforeHeavy - ally2.hp) / 100.0))
	heavyMisses := 200 - heavyHits

	if lightMisses < 15 || lightMisses > 50 {
		t.Fatalf("unexpected lightMisses=%d out of 200 (expected ~30 for 15%%)", lightMisses)
	}
	if heavyMisses < 25 || heavyMisses > 60 {
		t.Fatalf("unexpected heavyMisses=%d out of 200 (expected ~40 for 20%%)", heavyMisses)
	}
	if hboundMod3.probRNG == nil || hboundMod3.probRNG.draws != 400 {
		t.Fatalf("expected exactly 400 probRNG draws, got %v", hboundMod3.probRNG)
	}
}

func TestHboundModuleSPRecovery(t *testing.T) {
	hbound := buildHboundOp(t, 2, 80, 1, 1, 10, hboundModuleID, 1, [2]int{2, 2}, "Right", nil)
	// 无炼金单元时恢复速率不变（1.0/s）
	if rate := effectiveSPRate(hbound, 1.0); math.Abs(rate-1.0) > 1e-9 {
		t.Fatalf("SP rate without alchemy unit=%v, want 1.0", rate)
	}
	// 投掷炼金单元后恢复速率 +0.1/s（1.1/s）
	(hboundHandler{}).OnSkillActivate(hbound, 0, false, nil)
	if rate := effectiveSPRate(hbound, 1.0); math.Abs(rate-1.1) > 1e-9 {
		t.Fatalf("SP rate with alchemy unit=%v, want 1.1", rate)
	}
	// 推进 10s 炼金单元到期后恢复为 1.0/s
	ops := []*operator{hbound}
	for step := 1; step <= 300; step++ {
		(hboundHandler{}).Tick(ops, nil, gameLogicDT, float64(step)*gameLogicDT, nil, nil)
	}
	if rate := effectiveSPRate(hbound, 1.0); math.Abs(rate-1.0) > 1e-9 {
		t.Fatalf("SP rate after alchemy unit expiry=%v, want 1.0", rate)
	}
}

func TestHboundProductionBuildSpecAndRunSim(t *testing.T) {
	cases := []struct {
		name   string
		mod    string
		modLvl int
		slot   int
	}{
		{"NoMod_S1", "", 0, 1},
		{"NoMod_S2", "", 0, 2},
		{"Mod1_S1", hboundModuleID, 1, 1},
		{"Mod2_S2", hboundModuleID, 2, 2},
		{"Mod3_S1", hboundModuleID, 3, 1},
		{"Mod3_S2", hboundModuleID, 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{
				"charId":       hboundCharID,
				"name":         "旅骨",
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
			// main_01-07 高台格 [3,3] 朝下覆盖地面路径
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"旅骨","position":[3,3],"direction":"Down","time":12,"skill":%d,"auto_skill":true}]}`, tc.slot)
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
				if ev.Kind == "skill" && ev.Who == "旅骨" {
					skillUsed = true
					break
				}
			}
			if !skillUsed {
				t.Fatalf("expected Hbound skill activation in production sim; rejected=%v events=%+v", v.DeployRejected, v.Events)
			}
		})
	}
}
