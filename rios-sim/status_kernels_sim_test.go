package main

import (
	"encoding/json"
	"math"
	"testing"

	"rios-sim/mech"
)

func TestStatusKernels_FragileAndMagicFragileInSim(t *testing.T) {
	makeOp := func(dmgType string, atk float64) *operator {
		return &operator{
			spec: OperatorSpec{
				CharID:         "test_" + dmgType,
				Name:           "op_" + dmgType,
				MaxHP:          2000,
				ATK:            atk,
				AttackInterval: 1.0,
				DamageType:     dmgType,
				Range:          [][2]int{{4, 2}},
			},
			hp:          2000,
			cell:        [2]float64{3, 2},
			attackTimer: 1.0,
		}
	}

	// 1. 通用脆弱：对物理、法术、真实干员伤害均生效；机制直伤（src==nil）不吃脆弱
	e := newEnemy(SpawnSpec{EnemyID: "e1", Name: "靶", HP: 10000, DEF: 0, RES: 0}, 1, [2]float64{4, 2}, nil)
	e.fragile.Add("general", 0.25, 5.0)

	for _, tc := range []struct {
		dmgType string
		want    float64
	}{
		{"PHYSICAL", 125},
		{"MAGIC", 125},
		{"TRUE", 125},
	} {
		beforeHP := e.hp
		op := makeOp(tc.dmgType, 100)
		op.attackTimer = 1.0
		v := &Verdict{}
		if err := operatorsAttackFrame([]*operator{op}, []*enemy{e}, 1.0, &Spec{}, v); err != nil {
			t.Fatalf("%s attack failed: %v", tc.dmgType, err)
		}
		got := beforeHP - e.hp
		if math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("general fragile %s: got %.4f, want %.4f", tc.dmgType, got, tc.want)
		}
	}

	// 2. 法术脆弱：仅放大法术伤害（operatorsAttackFrame 与 HitEnemy），物理与真伤不放大
	e2 := newEnemy(SpawnSpec{EnemyID: "e2", Name: "法靶", HP: 10000, DEF: 0, RES: 0}, 2, [2]float64{4, 2}, nil)
	e2.magicFragile.Add("magic_only", 0.50, 5.0)
	e2.fragile.Add("general", 0.20, 5.0) // 同时存在通用 20% + 法术 50%

	for _, tc := range []struct {
		dmgType string
		want    float64
	}{
		{"PHYSICAL", 120},          // 100 * 1.20
		{"TRUE", 120},              // 100 * 1.20
		{"MAGIC", 100 * 1.5 * 1.2}, // 100 * 1.50 * 1.20 = 180
	} {
		beforeHP := e2.hp
		op := makeOp(tc.dmgType, 100)
		op.attackTimer = 1.0
		if err := operatorsAttackFrame([]*operator{op}, []*enemy{e2}, 1.0, &Spec{}, &Verdict{}); err != nil {
			t.Fatalf("combined fragile %s failed: %v", tc.dmgType, err)
		}
		got := beforeHP - e2.hp
		if math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("combined fragile %s: got %.4f, want %.4f", tc.dmgType, got, tc.want)
		}
	}

	// HitEnemy 路径：有干员来源吃脆弱，无干员来源（src=-1）不吃脆弱
	now := 1.0
	ops := []*operator{makeOp("MAGIC", 100)}
	enemies := []*enemy{e2}
	ctx := &simCtx{objs: &ops, enemies: &enemies, time: &now, verdict: &Verdict{}}
	e2.sim = ctx
	if dealt := ctx.HitEnemy(e2.index, 100, "MAGIC", 0); math.Abs(dealt-180) > 1e-6 {
		t.Fatalf("HitEnemy with src magic+general fragile: got %.4f, want 180", dealt)
	}
	if dealt := ctx.HitEnemy(e2.index, 100, "MAGIC", -1); math.Abs(dealt-100) > 1e-6 {
		t.Fatalf("HitEnemy mechanism (src=-1) should ignore fragile: got %.4f, want 100", dealt)
	}
}

func TestStatusKernels_PalsyInterruptAndDecayInSim(t *testing.T) {
	op := &operator{
		spec: OperatorSpec{CharID: "def", Name: "重装", MaxHP: 5000, BlockCnt: 3},
		hp:   5000,
		cell: [2]float64{4, 2},
	}
	e := newEnemy(SpawnSpec{
		EnemyID:    "palsy_foe",
		Name:       "麻痹靶",
		HP:         5000,
		ATK:        200,
		DamageType: "PHYSICAL",
		Interval:   1.0,
		ApplyWay:   "MELEE",
	}, 1, [2]float64{4, 2}, nil)
	e.blockedBy = op
	e.palsy.add(2)

	// 推进 6s（e.resist == 0 无抵抗）：层数不应自动流失
	for i := 0; i < 180; i++ {
		tickEnemyStatusTimers(e, gameLogicDT)
	}
	if e.palsy.stacks != 2 {
		t.Fatalf("unresisted enemy should not lose palsy stacks over time, got %d", e.palsy.stacks)
	}

	// 第 1 次出手（1.0s）：被第 1 层麻痹打断，给 0.5s 震颤，0 伤害
	spec := &Spec{EnemyWindup: 0.5}
	ops := []*operator{op}
	enemies := []*enemy{e}
	for i := 0; i < 30; i++ {
		tickEnemyStatusTimers(e, gameLogicDT)
		enemiesAttackFrame(ops, enemies, float64(i+1)*gameLogicDT, spec, &Verdict{})
	}
	if op.hp != 5000 || e.palsy.stacks != 1 || e.palsy.shake <= 0 {
		t.Fatalf("first attack should be interrupted by palsy: hp=%.1f stacks=%d shake=%.3f",
			op.hp, e.palsy.stacks, e.palsy.shake)
	}

	// 震颤 0.5s 后恢复计时，再经过 1.0s 触发第 2 次出手：消耗最后 1 层，仍 0 伤害
	for i := 0; i < 45; i++ {
		tickEnemyStatusTimers(e, gameLogicDT)
		enemiesAttackFrame(ops, enemies, 1.0+float64(i+1)*gameLogicDT, spec, &Verdict{})
	}
	if op.hp != 5000 || e.palsy.stacks != 0 {
		t.Fatalf("second attack should be interrupted by 2nd palsy stack: hp=%.1f stacks=%d",
			op.hp, e.palsy.stacks)
	}

	// 震颤结束后再经过 1.0s：无麻痹层数，第 3 次出手正式命中
	for i := 0; i < 45; i++ {
		tickEnemyStatusTimers(e, gameLogicDT)
		enemiesAttackFrame(ops, enemies, 2.5+float64(i+1)*gameLogicDT, spec, &Verdict{})
	}
	if op.hp != 4800 {
		t.Fatalf("third attack after palsy stacks exhausted should deal 200: got hp=%.1f", op.hp)
	}

	// 长前摇（Interval=3.0s >= 2.0s）：在 2.0s windupReached 时即提前打断
	slow := newEnemy(SpawnSpec{
		EnemyID: "slow_foe", Name: "慢抬手", HP: 5000, ATK: 300, DamageType: "PHYSICAL", Interval: 3.0,
	}, 2, [2]float64{4, 2}, nil)
	slow.blockedBy = op
	slow.palsy.add(1)
	for i := 0; i < 60; i++ {
		tickEnemyStatusTimers(slow, gameLogicDT)
		enemiesAttackFrame(ops, []*enemy{slow}, float64(i+1)*gameLogicDT, spec, &Verdict{})
	}
	if slow.palsy.stacks != 0 || slow.palsy.shake <= 0 || op.hp != 4800 {
		t.Fatalf("long interval should interrupt at windupReached(2.0s): stacks=%d shake=%.3f hp=%.1f",
			slow.palsy.stacks, slow.palsy.shake, op.hp)
	}

	// 麻痹免疫（palsyImmune）：不打断、不耗层
	imm := newEnemy(SpawnSpec{
		EnemyID: "imm_foe", Name: "免麻", HP: 5000, ATK: 100, DamageType: "PHYSICAL", Interval: 0.5,
		Immunities: map[string]bool{"palsyImmune": true},
	}, 3, [2]float64{4, 2}, nil)
	imm.blockedBy = op
	imm.palsy.add(2)
	for i := 0; i < 16; i++ {
		tickEnemyStatusTimers(imm, gameLogicDT)
		enemiesAttackFrame(ops, []*enemy{imm}, float64(i+1)*gameLogicDT, spec, &Verdict{})
	}
	if op.hp != 4700 || imm.palsy.stacks != 2 {
		t.Fatalf("palsyImmune should attack normally without losing stacks: hp=%.1f stacks=%d",
			op.hp, imm.palsy.stacks)
	}
}

func TestStatusKernels_RefractionAndSilenceInSim(t *testing.T) {
	caster := newEnemy(SpawnSpec{EnemyID: "caster", Name: "深池术师", HP: 10000, RES: 10}, 1, [2]float64{4, 2}, nil)
	caster.refraction = refractionState{Active: true, Mode: refractionSilenceRecovers}
	caster.refractionResDelta = 70

	mage := &operator{
		spec: OperatorSpec{
			CharID: "mage", Name: "术师", MaxHP: 1500, ATK: 1000, AttackInterval: 1.0,
			DamageType: "MAGIC", Range: [][2]int{{4, 2}},
		},
		hp:   1500,
		cell: [2]float64{3, 2},
	}

	// 未沉默：10 + 70 = 80 法抗 → 1000 * 0.2 = 200 伤害
	mage.attackTimer = 1.0
	before := caster.hp
	if err := operatorsAttackFrame([]*operator{mage}, []*enemy{caster}, 1.0, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	if math.Abs((before-caster.hp)-200) > 1e-6 {
		t.Fatalf("expected 200 dmg with 80 RES refraction, got %.4f", before-caster.hp)
	}

	// 施加 1.0s 沉默：折射失效 → 10 法抗 → 1000 * 0.9 = 900 伤害
	caster.applySilence(1.0)
	mage.attackTimer = 1.0
	before = caster.hp
	if err := operatorsAttackFrame([]*operator{mage}, []*enemy{caster}, 1.1, &Spec{}, &Verdict{}); err != nil {
		t.Fatal(err)
	}
	if math.Abs((before-caster.hp)-900) > 1e-6 {
		t.Fatalf("expected 900 dmg while refraction silenced, got %.4f", before-caster.hp)
	}

	// 1.0s 后沉默到期，恢复 +70 法抗 → 200 伤害（31 帧跨越 30*(1/30) 浮点余量）
	for i := 0; i < 31; i++ {
		tickEnemyStatusTimers(caster, gameLogicDT)
	}
	if caster.silenceTimer != 0 || caster.res() != 80 {
		t.Fatalf("expected silence expired and RES recovered to 80, got silence=%.3f res=%.1f",
			caster.silenceTimer, caster.res())
	}

	// 镜膜模式（refractionSilenceLatches）：沉默后永久失效
	mirror := newEnemy(SpawnSpec{EnemyID: "mirror", Name: "镜膜", HP: 10000, RES: 10}, 2, [2]float64{4, 2}, nil)
	mirror.refraction = refractionState{Active: true, Mode: refractionSilenceLatches}
	mirror.refractionResDelta = 70
	mirror.applySilence(0.5)
	for i := 0; i < 30; i++ {
		tickEnemyStatusTimers(mirror, gameLogicDT)
	}
	if mirror.res() != 10 {
		t.Fatalf("latched refraction should stay disabled after silence ends, got RES=%.1f", mirror.res())
	}
}

func TestStatusKernels_ResistAcceleratesDecay(t *testing.T) {
	noRes := newEnemy(SpawnSpec{EnemyID: "no_res", Name: "无抗"}, 1, [2]float64{0, 0}, nil)
	halfRes := newEnemy(SpawnSpec{EnemyID: "half_res", Name: "抵抗"}, 2, [2]float64{0, 0}, nil)
	halfRes.resist = resistHalf

	for _, e := range []*enemy{noRes, halfRes} {
		e.applyStun(2.0)
		e.applyBind(2.0)
		e.applyCold(2.0, true)
		e.applyFear(2.0, [2]int{1, 0})
		e.applySilence(2.0)
		e.applyFreeze(2.0, true)
		e.palsy.add(2)
	}

	// 推进 1.0s（31 帧跨越 30*(1/30) 浮点余量）：有抵抗者（0.5x 时长）2s 控制应当全部结束，无抵抗者还剩约 1.0s
	for i := 0; i < 31; i++ {
		tickEnemyStatusTimers(noRes, gameLogicDT)
		tickEnemyStatusTimers(halfRes, gameLogicDT)
	}
	if halfRes.stunTimer != 0 || halfRes.bindTimer != 0 || halfRes.coldTimer != 0 ||
		halfRes.fearTimer != 0 || halfRes.silenceTimer != 0 || halfRes.freezeTimer != 0 {
		t.Fatalf("resistHalf should clear 2s statuses in 1s: stun=%.6g bind=%.6g cold=%.6g fear=%.6g sil=%.6g frz=%.6g",
			halfRes.stunTimer, halfRes.bindTimer, halfRes.coldTimer, halfRes.fearTimer, halfRes.silenceTimer, halfRes.freezeTimer)
	}
	wantLeft := 2.0 - 31*gameLogicDT
	if math.Abs(noRes.stunTimer-wantLeft) > 1e-9 || math.Abs(noRes.bindTimer-wantLeft) > 1e-9 ||
		math.Abs(noRes.coldTimer-wantLeft) > 1e-9 || math.Abs(noRes.fearTimer-wantLeft) > 1e-9 ||
		math.Abs(noRes.silenceTimer-wantLeft) > 1e-9 || math.Abs(noRes.freezeTimer-wantLeft) > 1e-9 {
		t.Fatalf("unresisted 2s statuses should have %.6fs left: stun=%.6f bind=%.6f cold=%.6f fear=%.6f sil=%.6f frz=%.6f",
			wantLeft, noRes.stunTimer, noRes.bindTimer, noRes.coldTimer, noRes.fearTimer, noRes.silenceTimer, noRes.freezeTimer)
	}

	// 再推进 1.5s（总计 2.5s+）：抵抗者每 2.5s 流失 1 层麻痹，无抵抗者仍为 2 层
	for i := 0; i < 45; i++ {
		tickEnemyStatusTimers(noRes, gameLogicDT)
		tickEnemyStatusTimers(halfRes, gameLogicDT)
	}
	if halfRes.palsy.stacks != 1 || noRes.palsy.stacks != 2 {
		t.Fatalf("expected halfRes palsy stacks=1, noRes=2 after 2.5s; got half=%d no=%d",
			halfRes.palsy.stacks, noRes.palsy.stacks)
	}
}

func TestStatusKernels_StealthCamouflageAntiStealthAndBlockOverride(t *testing.T) {
	sniper := &operator{
		spec: OperatorSpec{
			CharID: "sniper", Name: "狙击", MaxHP: 1500, ATK: 100, AttackInterval: 1.0,
			DamageType: "PHYSICAL", Range: [][2]int{{4, 2}},
		},
		hp:   1500,
		cell: [2]float64{2, 2},
	}
	blocker := &operator{
		spec: OperatorSpec{CharID: "def", Name: "重装", MaxHP: 3000, BlockCnt: 2},
		hp:   3000,
		cell: [2]float64{4, 2},
	}

	hidden := newEnemy(SpawnSpec{EnemyID: "h", Name: "隐匿怪", HP: 1000}, 1, [2]float64{4, 2}, nil)
	hidden.targetFree = tfHidden
	camo := newEnemy(SpawnSpec{EnemyID: "c", Name: "迷彩怪", HP: 1000}, 2, [2]float64{4, 2}, nil)
	camo.camouflage = true
	inv := newEnemy(SpawnSpec{EnemyID: "i", Name: "无敌怪", HP: 1000}, 3, [2]float64{4, 2}, nil)
	inv.targetFree = tfInvincible

	// 未阻挡、无反隐：三者皆不可被狙击选中
	if got := pickTargets(sniper, []*enemy{hidden, camo, inv}, 1, 0); len(got) != 0 {
		t.Fatalf("expected 0 targets when hidden/camo/invincible and unblocked, got %d", len(got))
	}

	// 反隐：隐匿与迷彩变得可选，但无敌仍不可选
	hidden.applyAntiStealth(2.0)
	camo.applyAntiStealth(2.0)
	inv.applyAntiStealth(2.0)
	if got := pickTargets(sniper, []*enemy{hidden}, 1, 0); len(got) != 1 || got[0] != hidden {
		t.Fatalf("anti-stealth should allow selecting hidden enemy")
	}
	if got := pickTargets(sniper, []*enemy{camo}, 1, 0); len(got) != 1 || got[0] != camo {
		t.Fatalf("anti-stealth should allow selecting camouflage enemy")
	}
	if got := pickTargets(sniper, []*enemy{inv}, 1, 0); len(got) != 0 {
		t.Fatalf("anti-stealth must NOT suppress tfInvincible selection block")
	}

	// 取消反隐，改为被阻挡：阻挡覆盖隐匿与迷彩，远程狙击手也能锁定被挡的敌人
	hidden.antiStealthTimer = 0
	camo.antiStealthTimer = 0
	hidden.blockedBy = blocker
	camo.blockedBy = blocker
	if got := pickTargets(sniper, []*enemy{hidden, camo}, 2, 0); len(got) != 2 {
		t.Fatalf("blocking should override stealth & camouflage for operator selection, got %d", len(got))
	}
}

func TestStatusKernels_FearMovementAndLurePriorityInSim(t *testing.T) {
	walkable := make([][2]int, 0, 11)
	for x := 0; x <= 10; x++ {
		walkable = append(walkable, [2]int{x, 2})
	}
	spec := &Spec{
		SpeedScale:    1.0,
		WalkableCells: walkable,
		GoalCells:     [][2]int{{0, 2}},
	}
	enemies := []*enemy{}
	now := 0.0
	ctx := &simCtx{spec: spec, enemies: &enemies, time: &now}

	// 敌人原本从 (8,2) 走向保护目标 (0,2)，当前在 (4,2)
	e := newEnemy(SpawnSpec{
		EnemyID:   "fear_runner",
		Name:      "逃跑怪",
		HP:        1000,
		MoveSpeed: 2.0,
		Legs:      []LegSpec{{Kind: "walk", Length: 8.0, Points: [][2]float64{{8, 2}, {0, 2}}}},
	}, 1, [2]float64{4, 2}, ctx)
	e.legU = 4.0
	e.progress = 4.0
	enemies = append(enemies, e)

	// 在 (3,2) 施加恐惧 → 远离方向为 +X（x > 4）
	e.applyFear(1.0, [2]int{3, 2})
	// 同时施加向 (1,2) 的诱导（恐惧优先级 > 诱导）
	applyAttract(e, [2]float64{1, 2}, 2.0, 2.0)

	verdict := &Verdict{}
	for i := 0; i < 31; i++ { // 完整走完 1.0s 恐惧期（恐惧优先级 > 诱导）
		now += gameLogicDT
		tickEnemyStatusTimers(e, gameLogicDT)
		if !stepEnemyMotion(e, gameLogicDT, now, spec, ctx, verdict) {
			advance(e, gameLogicDT, spec.SpeedScale, ctx.speedFor(e.index))
		}
	}
	if e.position[0] <= 4.1 {
		t.Fatalf("expected fear (overriding attract) to drive enemy away (+X > 4.1), got x=%.4f", e.position[0])
	}
	if e.fearTimer != 0 {
		t.Fatalf("expected fearTimer expired after 31 frames, got %.4f", e.fearTimer)
	}

	// 恐惧结束，此时诱导仍然有效，应切换回诱导朝 (1,2) 移动
	xAfterFear := e.position[0]
	for i := 0; i < 15; i++ {
		now += gameLogicDT
		tickEnemyStatusTimers(e, gameLogicDT)
		if !stepEnemyMotion(e, gameLogicDT, now, spec, ctx, verdict) {
			advance(e, gameLogicDT, spec.SpeedScale, ctx.speedFor(e.index))
		}
	}
	if e.position[0] >= xAfterFear-0.5 {
		t.Fatalf("expected attract to pull enemy toward x=1 after fear ended: before=%.4f now=%.4f",
			xAfterFear, e.position[0])
	}

	// 无诱导时的恐惧结束：平滑重接路线并继续走向终点 (0,2)
	e2 := newEnemy(SpawnSpec{
		EnemyID:   "fear_reconnect",
		Name:      "重接怪",
		HP:        1000,
		MoveSpeed: 2.0,
		Legs:      []LegSpec{{Kind: "walk", Length: 8.0, Points: [][2]float64{{8, 2}, {0, 2}}}},
	}, 2, [2]float64{4, 2}, ctx)
	e2.legU = 4.0
	e2.progress = 4.0
	e2.applyFear(0.5, [2]int{3, 2})
	for i := 0; i < 16; i++ {
		now += gameLogicDT
		tickEnemyStatusTimers(e2, gameLogicDT)
		if !stepEnemyMotion(e2, gameLogicDT, now, spec, ctx, verdict) {
			advance(e2, gameLogicDT, spec.SpeedScale, ctx.speedFor(e2.index))
		}
	}
	if e2.fearTimer != 0 {
		t.Fatalf("expected e2 fear ended, got %.4f", e2.fearTimer)
	}
	xAtEnd := e2.position[0]
	for i := 0; i < 30; i++ {
		now += gameLogicDT
		tickEnemyStatusTimers(e2, gameLogicDT)
		if !stepEnemyMotion(e2, gameLogicDT, now, spec, ctx, verdict) {
			advance(e2, gameLogicDT, spec.SpeedScale, ctx.speedFor(e2.index))
		}
	}
	if e2.position[0] >= xAtEnd-0.5 {
		t.Fatalf("expected e2 to resume walking toward goal (0,2) after fear ended: was=%.4f now=%.4f",
			xAtEnd, e2.position[0])
	}
}

func TestStatusKernels_ControlBlocksAbilityAndTrembleInSim(t *testing.T) {
	// 1. blocksAbility 接入 EnemyView 与 farmlandMech.AttackTickFrame
	m, err := mech.Load(
		map[string]json.RawMessage{"huai_shu_li.farmland": json.RawMessage(`{"fields":[{"cells":[[4,2]]}]}`)},
		"huai_shu_li.farmland",
	)
	if err != nil {
		t.Fatalf("load farmland mech: %v", err)
	}
	op := &operator{
		spec: OperatorSpec{CharID: "def", Name: "重装", MaxHP: 5000, BlockCnt: 1},
		hp:   5000,
		cell: [2]float64{4, 2},
	}
	caster := newEnemy(SpawnSpec{
		EnemyID:           "sk_foe",
		Name:              "技能怪",
		HP:                5000,
		ATK:               300,
		SkillAtkScalePhys: 1.0,
		SkillAtkInit:      0.5,
		SkillAtkInterval:  1.0,
	}, 1, [2]float64{5, 2}, nil)
	ops := []*operator{op}
	enemies := []*enemy{caster}
	now := 0.0
	ctx := &simCtx{spec: &Spec{}, objs: &ops, enemies: &enemies, time: &now, verdict: &Verdict{}}

	// 晕眩期间：blocksAbility 为 true，技能不释放
	caster.applyStun(1.0)
	for i := 0; i < 30; i++ {
		now += gameLogicDT
		if err := m.AttackTickFrame(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if op.hp != 5000 {
		t.Fatalf("stunned enemy must not cast skill via AttackTickFrame, hp=%.1f", op.hp)
	}

	// 仅束缚（flagBind）不阻止能力释放；解除晕眩挂束缚后技能应正常命中
	caster.stunTimer = 0
	caster.applyBind(2.0)
	if blocksAbility(caster.abnormalFlags()) {
		t.Fatal("bind alone must not trigger blocksAbility")
	}
	for i := 0; i < 30; i++ {
		now += gameLogicDT
		if err := m.AttackTickFrame(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if op.hp >= 5000 {
		t.Fatalf("bound (non-stunned) enemy should still cast skill, hp=%.1f", op.hp)
	}

	// 2. trembleBlocksAttack 接入 enemiesAttackFrame：仅被阻挡时阻止普攻，未阻挡时可远程出手
	ranged := newEnemy(SpawnSpec{
		EnemyID: "trem_ranged", Name: "战栗射手", HP: 1000, ATK: 150,
		DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 5.0, Interval: 0.5,
	}, 2, [2]float64{6, 2}, nil)
	ranged.trembling = true
	ranged.blockedBy = op // 被阻挡：战栗禁攻
	hpBefore := op.hp
	for i := 0; i < 20; i++ {
		enemiesAttackFrame(ops, []*enemy{ranged}, float64(i+1)*gameLogicDT, &Spec{RangedEnemies: true}, &Verdict{})
	}
	if op.hp != hpBefore {
		t.Fatalf("trembling+blocked enemy must not attack, hpBefore=%.1f now=%.1f", hpBefore, op.hp)
	}
	ranged.blockedBy = nil // 解除阻挡：战栗不拦未阻挡的远程普攻
	for i := 0; i < 20; i++ {
		enemiesAttackFrame(ops, []*enemy{ranged}, float64(i+1)*gameLogicDT, &Spec{RangedEnemies: true}, &Verdict{})
	}
	if op.hp >= hpBefore {
		t.Fatalf("trembling+unblocked ranged enemy should attack, hpBefore=%.1f now=%.1f", hpBefore, op.hp)
	}

	// 3. blocksAttack 无敌对缴械 vs 强制缴械的区分
	disarm := newEnemy(SpawnSpec{EnemyID: "d1", Name: "缴械"}, 3, [2]float64{4, 2}, nil)
	disarm.invincible = true
	disarm.extraAbnormalFlags = flagDisarm
	if blocksAttack(disarm.abnormalFlags(), disarm.invincible) {
		t.Fatal("invincible should ignore flagDisarm")
	}
	disarm.extraAbnormalFlags = flagForceDisarm
	if !blocksAttack(disarm.abnormalFlags(), disarm.invincible) {
		t.Fatal("invincible must NOT ignore flagForceDisarm")
	}
	_ = mech.EnemyView{}
}
