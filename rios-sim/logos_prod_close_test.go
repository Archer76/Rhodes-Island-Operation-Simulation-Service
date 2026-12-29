package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func logosProdEnemyIn(name string, cell [2]float64, hp float64, clock *float64) *enemy {
	e := logosEnemyIn(name, cell, hp, clock)
	e.rebornAt = -1
	e.rebornChargeAt = -1
	return e
}

func logosProdTestOp(t *testing.T, slot int, module string, modLevel int, cell [2]int, rng [][2]int, dir string) *operator {
	t.Helper()
	st := &OperatorStats{
		CharID:      logosCharID,
		Elite:       2,
		Level:       60,
		Potential:   1,
		Module:      module,
		ModuleLevel: modLevel,
	}
	src, err := buildLogosSourceSpec(st, slot, 10)
	if err != nil {
		t.Fatalf("buildLogosSourceSpec slot=%d mod=%s: %v", slot, module, err)
	}
	if err := attachLogosSkillRange(src, dir, cell); err != nil {
		t.Fatalf("attachLogosSkillRange slot=%d: %v", slot, err)
	}
	cfg := mustLogosCfg(t, src)
	return &operator{
		hp:   2400,
		cell: [2]float64{float64(cell[0]), float64(cell[1])},
		spec: OperatorSpec{
			Name:           "逻各斯",
			CharID:         logosCharID,
			Cell:           cell,
			MaxHP:          2400,
			ATK:            800,
			DEF:            120,
			RES:            10,
			BlockCnt:       1,
			AttackInterval: 1.6,
			DamageType:     "MAGIC",
			LogosSource:    src,
			Range:          rng,
		},
		logosState: newLogosBattleState(cfg, defaultProbRNGSeed),
	}
}

// TestLogosModXNecrosisEPBuildupAndBurst 验证模组X「来自河谷的笔盒」的凋亡损伤累积与爆发：
// 1) 普攻（OnHitEnemy）、T1 额外命中、S2 锁定跳伤、S1 转移伤害均按 dealt * ep_damage_ratio 施加 elemDark；
// 2) 累计达到 MAX_EP（1000）时触发凋亡爆发（50% 虚弱、800/s 元素 DoT）；
// 3) 负对照：未装备模组X 时不会产生元素损伤。
func TestLogosModXNecrosisEPBuildupAndBurst(t *testing.T) {
	chdirRepoRootForData(t)

	// Subtest A: 普攻（经过 operatorsAttackMode -> OnHitEnemy）累积并触发凋亡爆发
	clock := 0.0
	op := logosProdTestOp(t, 3, logosModule1ID, 3, [2]int{0, 2}, [][2]int{{1, 2}, {2, 2}}, "Right")
	op.spec.ATK = 2500
	cfg := op.logosState.Config
	if cfg.ModTraitEPDamageRatio <= 0 {
		t.Fatalf("expected ModTraitEPDamageRatio > 0 for mod X, got %v", cfg.ModTraitEPDamageRatio)
	}

	target := logosProdEnemyIn("重甲靶", [2]float64{2, 2}, 500000, &clock)
	// 单次普攻 2500 法伤 -> 200 EP，之后吃 T2 (-10 法抗, +150 固伤) 每击约 232 EP；
	// 前 4 击合计 896 < 1000（不爆条），第 5 击达 1128 >= 1000 触发凋亡爆发；禁用 T1 以精确验证普攻 EP 累加
	op.logosState.Config.Talent1Enabled = false
	for i := 0; i < 4; i++ {
		op.attackTimer = op.interval()
		op.attackClock.Reset()
		if err := operatorsAttackMode([]*operator{op}, []*enemy{target}, gameLogicDT, float64(i)*2.0, &Spec{FPS: 30}, &Verdict{}, false); err != nil {
			t.Fatalf("swing %d: %v", i, err)
		}
		if logosInNecrosisBurst(target) {
			t.Fatalf("should not burst after %d swings (EP=%v)", i+1, target.element.ep[elemDark])
		}
	}
	if target.element == nil || target.element.ep[elemDark] >= defaultMaxEP {
		t.Fatalf("expected elemDark EP buildup < %v, got %+v", defaultMaxEP, target.element)
	}
	// 第 5 次普攻应触发凋亡爆发
	op.attackTimer = op.interval()
	op.attackClock.Reset()
	if err := operatorsAttackMode([]*operator{op}, []*enemy{target}, gameLogicDT, 8.0, &Spec{FPS: 30}, &Verdict{}, false); err != nil {
		t.Fatalf("swing 5: %v", err)
	}
	if !logosInNecrosisBurst(target) {
		t.Fatalf("expected necrosis burst after 5th swing, ep=%v cool=%v", target.element.ep[elemDark], target.element.cool[elemDark])
	}

	// Subtest B: T1 额外命中、S2 跳伤、S1 转移均施加凋亡损伤
	t1Op := logosProdTestOp(t, 1, logosModule1ID, 3, [2]int{0, 2}, [][2]int{{1, 2}}, "Right")
	t1Op.spec.ATK = 5000
	t1Op.logosState.Config.Talent1Prob = 1.0
	t1Target := logosProdEnemyIn("T1靶", [2]float64{1, 2}, 100000, &clock)
	logosTalent1OnAttack(t1Op, []*enemy{t1Target}, t1Op.spec.ATK, 1.0, &Verdict{})
	wantT1EP := defaultMaxEP - (t1Op.spec.ATK*t1Op.logosState.Config.Talent1AtkScale)*t1Op.logosState.Config.ModTraitEPDamageRatio
	if t1Target.element == nil || math.Abs(t1Target.element.ep[elemDark]-wantT1EP) > 1e-6 {
		t.Fatalf("expected T1 elemDark EP=%v, got %v", wantT1EP, t1Target.element.ep[elemDark])
	}

	s2Op := logosProdTestOp(t, 2, logosModule1ID, 3, [2]int{0, 2}, [][2]int{{1, 2}}, "Right")
	s2Op.spec.ATK = 2000
	s2Op.skillActive = true
	s2Target := logosProdEnemyIn("S2靶", [2]float64{1, 2}, 100000, &clock)
	logosS2Tick(s2Op, s2Op.logosState, []*enemy{s2Target}, s2Op.logosState.Config.S2Cooldown, 0.5, &Verdict{})
	if s2Target.element == nil || s2Target.element.ep[elemDark] >= defaultMaxEP {
		t.Fatalf("expected S2 tick to deal elemDark EP damage, got %+v", s2Target.element)
	}

	s1Op := logosProdTestOp(t, 1, logosModule1ID, 3, [2]int{0, 2}, [][2]int{{1, 2}, {2, 2}}, "Right")
	s1Op.spec.ATK = 1000
	s1Op.skillActive = true
	doomed := logosProdEnemyIn("残血", [2]float64{1, 2}, 500, &clock)
	s1Victim := logosProdEnemyIn("S1转移靶", [2]float64{2, 2}, 100000, &clock)
	logosS1Execute(s1Op, s1Op.logosState, []*enemy{doomed, s1Victim}, 1.0, &Verdict{})
	if s1Victim.element == nil || s1Victim.element.ep[elemDark] >= defaultMaxEP {
		t.Fatalf("expected S1 transfer arts damage to deal elemDark EP damage, got %+v", s1Victim.element)
	}

	// 负对照：未装备模组X 时无凋亡损伤
	noModOp := logosProdTestOp(t, 3, "", 0, [2]int{0, 2}, [][2]int{{1, 2}}, "Right")
	noModOp.spec.ATK = 3000
	noModTarget := logosProdEnemyIn("无模组靶", [2]float64{1, 2}, 100000, &clock)
	noModOp.attackTimer = noModOp.interval()
	if err := operatorsAttackMode([]*operator{noModOp}, []*enemy{noModTarget}, gameLogicDT, 1.0, &Spec{FPS: 30}, &Verdict{}, false); err != nil {
		t.Fatalf("no-mod attack: %v", err)
	}
	if noModTarget.element != nil {
		t.Fatalf("without mod X, enemy element pool should remain nil, got %+v", noModTarget.element)
	}
}

// TestLogosTalent1ElementConditionalOnlyDuringBurst 验证模组X 第一天赋「若处于凋亡损伤爆发期间追加元素伤害」：
// 1) 未爆条（含部分损伤但未满爆条、且 element.current() == elemDark 的场景）不触发元素伤害；
// 2) 仅在处于凋亡爆发期间触发，且按 target.spec.EpResistance 走 resolveElementDamage 结算；
// 3) 爆发结束恢复后不再触发；
// 4) 元素伤害击杀计入 verdict.DamageDealt 与 kill 事件。
func TestLogosTalent1ElementConditionalOnlyDuringBurst(t *testing.T) {
	chdirRepoRootForData(t)

	clock := 0.0
	op := logosProdTestOp(t, 3, logosModule1ID, 3, [2]int{0, 2}, [][2]int{{1, 2}}, "Right")
	op.spec.ATK = 1000
	cfg := op.logosState.Config
	if cfg.Talent1ElementScale <= 0 {
		t.Fatalf("expected Talent1ElementScale > 0 for mod X, got %v", cfg.Talent1ElementScale)
	}
	// 固定 100% 触发以精确校验每次 T1 的条件分支伤害
	cfg.Talent1Prob = 1.0
	// 关闭模组 EP 累积以便单独控制爆发状态
	cfg.ModTraitEPDamageRatio = 0

	// 1. 仅有部分凋亡损伤（800/1000，未爆条）：element.current() == elemDark 但 NOT in burst!
	partial := logosProdEnemyIn("未爆条靶", [2]float64{1, 2}, 100000, &clock)
	if partial.applyElementDamage(elemDark, 200, op, 0) {
		t.Fatal("200 EP should not trigger burst")
	}
	if partial.element.current() != elemDark {
		t.Fatalf("expected element.current() == elemDark while partially damaged, got %v", partial.element.current())
	}
	vNoBurst := &Verdict{}
	beforeNoBurst := partial.hp
	logosTalent1OnAttack(op, []*enemy{partial}, op.spec.ATK, 1.0, vNoBurst)
	wantMagicOnly := resolveDamage(op.spec.ATK, "MAGIC", cfg.Talent1AtkScale, 0, 0, 0)
	if got := beforeNoBurst - partial.hp; math.Abs(got-wantMagicOnly) > 1e-6 {
		t.Fatalf("outside necrosis burst, T1 must deal magic only (%.2f), got %.2f", wantMagicOnly, got)
	}

	// 2. 处于凋亡爆发期间（含 50% 元素抗性）：额外造成 resolveElementDamage(atk * element_atk_scale, 50)
	inBurst := logosProdEnemyIn("爆发靶", [2]float64{1, 2}, 100000, &clock)
	inBurst.spec.EpResistance = 50
	if !inBurst.applyElementDamage(elemDark, 1000, op, 0) {
		t.Fatal("1000 EP should trigger necrosis burst")
	}
	vBurst := &Verdict{}
	beforeBurst := inBurst.hp
	logosTalent1OnAttack(op, []*enemy{inBurst}, op.spec.ATK, 1.0, vBurst)
	wantElem := resolveElementDamage(op.spec.ATK*cfg.Talent1ElementScale, 50)
	wantTotal := wantMagicOnly + wantElem
	if got := beforeBurst - inBurst.hp; math.Abs(got-wantTotal) > 1e-6 {
		t.Fatalf("during necrosis burst, T1 should deal %.2f (magic %.2f + elem %.2f), got %.2f",
			wantTotal, wantMagicOnly, wantElem, got)
	}
	if math.Abs(vBurst.DamageDealt-wantTotal) > 1e-6 {
		t.Fatalf("verdict.DamageDealt mismatch: want %.2f, got %.2f", wantTotal, vBurst.DamageDealt)
	}

	// 3. 爆发结束后恢复常态：不再触发元素伤害
	inBurst.tickElementBurst(15.5, 16.5)
	if logosInNecrosisBurst(inBurst) {
		t.Fatal("burst should have ended after 15.5s")
	}
	afterEndBefore := inBurst.hp
	logosTalent1OnAttack(op, []*enemy{inBurst}, op.spec.ATK, 17.0, &Verdict{})
	if got := afterEndBefore - inBurst.hp; math.Abs(got-wantMagicOnly) > 1e-6 {
		t.Fatalf("after burst ends, T1 must revert to magic only (%.2f), got %.2f", wantMagicOnly, got)
	}

	// 4. 元素伤害补刀击杀归属验证
	fragile := logosProdEnemyIn("残血爆发靶", [2]float64{1, 2}, wantMagicOnly+wantElem*0.5, &clock)
	fragile.spec.EpResistance = 50
	if !fragile.applyElementDamage(elemDark, 1000, op, 0) {
		t.Fatal("1000 EP should trigger necrosis burst")
	}
	vKill := &Verdict{}
	logosTalent1OnAttack(op, []*enemy{fragile}, op.spec.ATK, 2.0, vKill)
	if fragile.alive() {
		t.Fatalf("expected elemental conditional damage to finish fragile target, hp=%v", fragile.hp)
	}
	if fragile.lastHitBy != op {
		t.Fatalf("expected kill credit on Logos, got %v", fragile.lastHitBy)
	}
	if countEvents(vKill, "kill") != 1 {
		t.Fatalf("expected 1 kill event, got %v", kinds(vKill))
	}
}

// TestLogosModYEliteBossSPRecovery 验证模组Y「《语义范式百科》」的精英/领袖普攻回技力：
// 1) 普通攻击命中 ELITE / BOSS 回复 +ModTraitSP；
// 2) 命中 NORMAL 不回复；
// 3) 技能开启期间（active-skill SP lock）不回复；
// 4) 遵守技能技力上限（SPCost）。
func TestLogosModYEliteBossSPRecovery(t *testing.T) {
	chdirRepoRootForData(t)

	op := logosProdTestOp(t, 3, logosModule2ID, 3, [2]int{0, 2}, [][2]int{{1, 2}}, "Right")
	if op.logosState.Config.ModTraitSP != 1 {
		t.Fatalf("expected ModTraitSP=1 for mod Y Lv3, got %d", op.logosState.Config.ModTraitSP)
	}
	op.logosState.Config.Talent1Enabled = false
	op.spec.Skill = &SkillSpec{
		SPType:    spAuto,
		SPCost:    45,
		MaxCharge: 1,
		Increment: 1,
		Duration:  30,
	}

	swing := func(foe *enemy) {
		op.attackTimer = op.interval()
		op.attackClock.Reset()
		if err := operatorsAttackMode([]*operator{op}, []*enemy{foe}, gameLogicDT, 1.0, &Spec{FPS: 30}, &Verdict{}, false); err != nil {
			t.Fatalf("operatorsAttackMode: %v", err)
		}
	}

	// 1. NORMAL 敌人：不回 SP
	normal := logosProdEnemyIn("小兵", [2]float64{1, 2}, 10000, nil)
	normal.spec.LevelType = "NORMAL"
	op.sp = 0
	swing(normal)
	if op.sp != 0 {
		t.Fatalf("NORMAL enemy hit should grant 0 SP, got %v", op.sp)
	}

	// 2. ELITE 敌人：+1 SP
	elite := logosProdEnemyIn("精英", [2]float64{1, 2}, 10000, nil)
	elite.spec.LevelType = "ELITE"
	op.sp = 10
	swing(elite)
	if math.Abs(op.sp-11) > 1e-9 {
		t.Fatalf("ELITE enemy hit should grant +1 SP (10->11), got %v", op.sp)
	}

	// 3. BOSS 敌人：+1 SP
	boss := logosProdEnemyIn("领袖", [2]float64{1, 2}, 10000, nil)
	boss.spec.LevelType = "BOSS"
	op.sp = 20
	swing(boss)
	if math.Abs(op.sp-21) > 1e-9 {
		t.Fatalf("BOSS enemy hit should grant +1 SP (20->21), got %v", op.sp)
	}

	// 4. 技力上限夹紧（44.5 + 1 -> 45）
	op.sp = 44.5
	swing(elite)
	if math.Abs(op.sp-45) > 1e-9 {
		t.Fatalf("SP should clamp at SPCost=45, got %v", op.sp)
	}

	// 5. 技能开启期间不回技力（active-skill SP lock）
	op.skillActive = true
	op.sp = 0
	swing(elite)
	if op.sp != 0 {
		t.Fatalf("active skill must lock Mod Y SP recovery, got %v", op.sp)
	}
}

// TestLogosS3ProjectileSlowAndClear 验证技能三「延异视阈」的敌方弹道减速与结束清除：
// 1) 未开技能三时，远程敌人出手当帧立即结算伤害（与既有行为完全一致）；
// 2) 开启技能三时，穿过范围的敌方子弹被减速（0.05 倍速 -> 0.4 tiles/s），飞行期间目标不受伤，飞抵后结算；
// 3) 技能三结束（deactivate）或逻各斯离场/阵亡时，仍在范围内的子弹立即清除且造成 0 伤害；
// 4) 飞出技能三范围的残留子弹不被清除，按原速飞抵并命中目标。
func TestLogosS3ProjectileSlowAndClear(t *testing.T) {
	chdirRepoRootForData(t)

	var liveOps []*operator
	var enemies []*enemy
	ctx := &simCtx{ops: &liveOps, enemies: &enemies}
	makeRanged := func(x, y float64) *enemy {
		return &enemy{sim: ctx,
			spec: SpawnSpec{
				EnemyID: "test_ranged", Name: "弩手",
				HP: 10000, ATK: 200, DamageType: "PHYSICAL",
				ApplyWay: "RANGED", AttackRange: 10, Interval: 1.0,
			},
			hp:             10000,
			rebornAt:       -1,
			rebornChargeAt: -1,
			position:       [2]float64{x, y},
		}
	}

	// 1. 负对照：无逻各斯 S3 时仍有飞行时间
	targetBase := &operator{
		hp: 2000, cell: [2]float64{1, 2},
		spec: OperatorSpec{Name: "重装", CharID: "char_dummy", MaxHP: 2000},
	}
	rangedBase := makeRanged(4, 2)
	rangedBase.attackTimer = 1.0
	enemiesAttackMode([]*operator{targetBase}, []*enemy{rangedBase}, gameLogicDT, 1.0, &Spec{FPS: 30, RangedEnemies: true}, &Verdict{}, false)
	if targetBase.hp != 2000 {
		t.Fatal("same-frame ranged damage")
	}
	liveOps = []*operator{targetBase}
	tickEnemyShots(t, ctx, liveOps, nil, 0.375, 1.375, nil)
	if targetBase.hp != 1800 {
		t.Fatalf("unimpeded shot hp=%v", targetBase.hp)
	}

	// 2. 开启 Logos S3（3-4 范围覆盖 x=0..3）：2.0 格距离以 0.4 tiles/s 飞行，2s 内不受伤，6s 后命中
	logos := logosProdTestOp(t, 3, "", 0, [2]int{0, 2}, [][2]int{{1, 2}, {2, 2}, {3, 2}}, "Right")
	logos.logosState.Config.Talent1Enabled = false
	logos.spec.Skill = logosSkillSpec(t, 3)
	logos.skillActive = true
	logos.skillTimer = 30
	logos.logosState.S3WasActive = true

	targetSlow := &operator{
		hp: 2000, cell: [2]float64{1, 2},
		spec: OperatorSpec{Name: "靶干员", CharID: "char_dummy", MaxHP: 2000},
	}
	rangedSlow := makeRanged(3, 2)
	rangedSlow.attackTimer = 1.0
	opsSlow := []*operator{logos, targetSlow}
	logos.sim = ctx
	liveOps = opsSlow
	specRanged := &Spec{FPS: 30, RangedEnemies: true}
	vSlow := &Verdict{}

	// 第 0 帧：敌人出手并生成追踪子弹（仅让其出手一次，随后把攻速锁住以便精准观测单发子弹）
	enemiesAttackMode(opsSlow, []*enemy{rangedSlow}, gameLogicDT, 1.0, specRanged, vSlow, false)
	if targetSlow.hp != 2000 {
		t.Fatalf("projectile should not hit on spawn frame, hp=%v", targetSlow.hp)
	}
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("expected 1 tracked projectile, got %d", len(ctx.enemyProjectiles.Projectiles))
	}
	rangedSlow.spec.Interval = 999 // 禁止再次出手

	// 推进 2.0s（60 帧）：0.4 * 2.0 = 0.8 格 < 2.0 格，仍在飞行中
	for f := 0; f < 60; f++ {
		tickEnemyShots(t, ctx, opsSlow, []*enemy{rangedSlow}, gameLogicDT, 1.0+float64(f)*gameLogicDT, vSlow)
	}
	if targetSlow.hp != 2000 {
		t.Fatalf("after 2s slow flight (0.8/2.0 tiles), target must still be at 2000 HP, got %v", targetSlow.hp)
	}
	// 再推进 4.0s（共 6.0s > 5.0s）：子弹抵达命中
	for f := 0; f < 120; f++ {
		tickEnemyShots(t, ctx, opsSlow, []*enemy{rangedSlow}, gameLogicDT, 3.0+float64(f)*gameLogicDT, vSlow)
	}
	if targetSlow.hp != 1800 {
		t.Fatalf("after 6s (>5.0s flight), slowed projectile should land 200 dmg, hp=%v", targetSlow.hp)
	}

	// 3. S3 结束清除范围内子弹（0 伤害）
	targetClear := &operator{
		hp: 2000, cell: [2]float64{1, 2},
		spec: OperatorSpec{Name: "被掩护干员", CharID: "char_dummy", MaxHP: 2000},
	}
	rangedClear := makeRanged(3, 2)
	rangedClear.attackTimer = 1.0
	opsClear := []*operator{logos, targetClear}
	liveOps = opsClear
	vClear := &Verdict{}
	enemiesAttackMode(opsClear, []*enemy{rangedClear}, gameLogicDT, 1.0, specRanged, vClear, false)
	rangedClear.spec.Interval = 999
	for f := 0; f < 30; f++ {
		tickEnemyShots(t, ctx, opsClear, []*enemy{rangedClear}, gameLogicDT, 1.0+float64(f)*gameLogicDT, vClear)
	}
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("expected 1 projectile in flight before S3 end, got %d", len(ctx.enemyProjectiles.Projectiles))
	}
	// S3 结束（通过 deactivate 链路）
	deactivate(logos)
	tickEnemyShots(t, ctx, opsClear, []*enemy{rangedClear}, gameLogicDT, 2.0, vClear)
	if len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatalf("expected all in-range projectiles cleared on S3 end, remaining=%d", len(ctx.enemyProjectiles.Projectiles))
	}
	// 再推进 10s：目标完好无损
	for f := 0; f < 300; f++ {
		tickEnemyShots(t, ctx, opsClear, []*enemy{rangedClear}, gameLogicDT, 2.0+float64(f)*gameLogicDT, vClear)
	}
	if targetClear.hp != 2000 {
		t.Fatalf("cleared projectile must deal 0 damage, got hp=%v", targetClear.hp)
	}

	// 4. 逻各斯撤退/阵亡（OnExit）同样清除范围内子弹
	logos.skillActive = true
	logos.logosState.S3WasActive = true
	rangedExit := makeRanged(3, 2)
	rangedExit.attackTimer = 1.0
	vExit := &Verdict{}
	enemiesAttackMode(opsClear, []*enemy{rangedExit}, gameLogicDT, 1.0, specRanged, vExit, false)
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("expected 1 projectile before exit, got %d", len(ctx.enemyProjectiles.Projectiles))
	}
	(logosHandler{}).OnExit(logos, 1.5, vExit)
	if len(ctx.enemyProjectiles.Projectiles) != 0 {
		t.Fatalf("expected projectile cleared on Logos exit, remaining=%d", len(ctx.enemyProjectiles.Projectiles))
	}

	// 5. 已飞出 S3 范围的子弹在 S3 结束时不被销毁，继续按原速命中目标
	logosNarrow := logosProdTestOp(t, 3, "", 0, [2]int{0, 2}, [][2]int{{2, 2}, {3, 2}}, "Right")
	logosNarrow.spec.LogosSource.SkillRangeAbsCells = [][2]int{{2, 2}, {3, 2}}
	logosNarrow.skillActive = true
	logosNarrow.logosState.S3WasActive = true
	targetOut := &operator{
		hp: 2000, cell: [2]float64{0, 2},
		spec: OperatorSpec{Name: "后排", CharID: "char_dummy", MaxHP: 2000},
	}
	logosNarrow.sim = ctx
	liveOps = []*operator{logosNarrow, targetOut}
	if !spawnEnemyAttack(makeRanged(0.8, 2), targetOut, liveOps, 200, 1, 1.9) {
		t.Fatal("no shot")
	}
	vOut := &Verdict{}
	clearLogosS3ProjectilesInRange(logosNarrow, logosNarrow.logosState, 2.0, vOut)
	if len(ctx.enemyProjectiles.Projectiles) != 1 {
		t.Fatalf("out-of-range projectile should not be cleared, remaining=%d", len(ctx.enemyProjectiles.Projectiles))
	}
	logosNarrow.skillActive = false
	for f := 0; f < 10; f++ {
		tickEnemyShots(t, ctx, []*operator{logosNarrow, targetOut}, nil, gameLogicDT, 2.0+float64(f)*gameLogicDT, vOut)
	}
	if targetOut.hp != 1800 {
		t.Fatalf("out-of-range surviving projectile should hit target for 200 dmg, hp=%v", targetOut.hp)
	}
}

// TestLogosProductionBuildSpecFullModXModYS3ZeroGaps 验证生产 BuildSpecFull -> runSimContext 闭环：
// 逻各斯 E2 + 模组X / 模组Y + 技能三，不手动清空 Placeholders，直接零缺口通过并运行整场仿真。
func TestLogosProductionBuildSpecFullModXModYS3ZeroGaps(t *testing.T) {
	chdirRepoRootForData(t)

	for _, tc := range []struct {
		name   string
		module string
	}{
		{name: "ModX_S3", module: logosModule1ID},
		{name: "ModY_S3", module: logosModule2ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := map[string]any{
				"stage": "main_01-07",
				"deploys": []map[string]any{
					{
						"operator":  "逻各斯",
						"position":  []int{3, 2},
						"direction": "Right",
						"skill":     3,
						"time":      0,
					},
				},
			}
			roster := []map[string]any{
				{
					"charId":       logosCharID,
					"name":         "逻各斯",
					"elite":        2,
					"level":        60,
					"own":          true,
					"potential":    1,
					"mainSkillLvl": 7,
					"mastery": map[string]int{
						"skchr_logos_3": 3,
					},
					"module":       tc.module,
					"module_level": 3,
				},
			}
			planBlob, err := json.Marshal(plan)
			if err != nil {
				t.Fatalf("marshal plan: %v", err)
			}
			rosterBlob, err := json.Marshal(roster)
			if err != nil {
				t.Fatalf("marshal roster: %v", err)
			}

			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Difficulty:  "NORMAL",
				MaxTime:     45.0,
				Plan:        planBlob,
				Roster:      rosterBlob,
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull(%s): %v", tc.name, err)
			}
			if len(built.Spec.Placeholders) != 0 {
				t.Fatalf("expected 0 Spec.Placeholders for %s, got %+v", tc.name, built.Spec.Placeholders)
			}
			if len(built.Spec.Operators) != 1 || len(built.Spec.Operators[0].Placeholders) != 0 {
				t.Fatalf("expected 0 Operator.Placeholders for %s, got %+v", tc.name, built.Spec.Operators[0].Placeholders)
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
			spec.RangedEnemies = true
			if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
				t.Fatalf("expected 0 specMechanismGaps for %s, got %+v", tc.name, gaps)
			}

			// 注入一名在 S3 范围内的精英远程敌人（触发 S3 弹道拦截、Mod X 凋亡/元素、Mod Y 技力）
			spec.Spawns = []SpawnSpec{
				{
					EnemyID: "test_elite_ranged", Name: "精英远程靶", Time: 0,
					HP: 80000, ATK: 150, DEF: 0, RES: 0,
					LevelType: "ELITE", MoveSpeed: 0, Interval: 2.0,
					DamageType: "PHYSICAL", ApplyWay: "RANGED", AttackRange: 8.0,
					Legs:            []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 2}, {5.001, 2}}, Length: 0.001}},
					CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
				},
			}
			verdict, err := runSimContext(context.Background(), &spec)
			if err != nil {
				t.Fatalf("runSimContext(%s): %v", tc.name, err)
			}
			if verdict == nil || verdict.DamageDealt <= 0 {
				t.Fatalf("expected positive damage dealt for %s, got %+v", tc.name, verdict)
			}
			if countEvents(verdict, "skill") == 0 {
				t.Fatalf("expected Logos S3 activation in %s, events=%v", tc.name, kinds(verdict))
			}
		})
	}
}
