package main

import (
	"math"
	"testing"
)

func TestAct1MainssMobs_StormLrmm(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	cs := ensureAct1MainMobsCtx(ctx)
	cs.PollutedCells[[2]int{0, 0}] = true
	cs.PollutedCells[[2]int{1, 0}] = true // 初始半径 0.8 无法清除 (1,0)，需要半径增幅后清除

	storm := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrmm, Name: "活性源石风暴", HP: 25000, ATK: 900, MoveSpeed: 0.4, Level: 0},
		hp:       25000,
		position: [2]float64{0.0, 0.0},
		sim:      ctx,
	}
	b1 := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrchld, Name: "信标1", HP: 25000},
		hp:       25000,
		position: [2]float64{0.0, 5.0},
		sim:      ctx,
	}
	b2 := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrchld, Name: "信标2", HP: 25000},
		hp:       25000,
		position: [2]float64{4.0, 0.0}, // 最晚登场的信标
		sim:      ctx,
	}
	op := &operator{
		spec: OperatorSpec{
			Name:  "先锋",
			MaxHP: 3000,
			Skill: &SkillSpec{SPType: spAuto, Increment: 1.0, SPCost: 10},
		},
		hp:   3000,
		sp:   5.0,
		cell: [2]float64{0.5, 0.0},
		sim:  ctx,
	}
	enemies := []*enemy{storm, b1, b2}
	ops := []*operator{op}
	ctx.enemies = &enemies
	ctx.ops = &ops

	hook.OnEnemyInit(storm)
	if !storm.invincible || !storm.spec.Unblockable || storm.spec.LifeCost != 0 {
		t.Fatalf("expected lrmm invincible/unblockable/lifeCost=0")
	}
	if hook.EnemyCanTargetOperator(storm, op) || !hook.OnEnemyAttack(storm, op, ops, enemies, ctx.verdict, 0) {
		t.Fatalf("expected lrmm not to attack")
	}
	if d := hook.FilterEnemyDamageTyped(storm, 9999, "TRUE", op); d != 0 {
		t.Fatalf("expected lrmm invincible damage 0, got %v", d)
	}

	// 1. 清除 (0,0) 污染格 -> stacks=1, targetRadius=1.0; 每秒真伤 50+25*1=75, SP -80%
	hook.TickEnemies(ctx, 1.0, 1.0)
	st := getOrInitAct1MainMobState(cs, storm)
	if st.StormStacks != 1 || math.Abs(st.StormTargetRadius-1.0) > 1e-6 {
		t.Fatalf("expected 1 stack & target radius 1.0, got stacks=%d target=%v", st.StormStacks, st.StormTargetRadius)
	}
	if cs.PollutedCells[[2]int{0, 0}] {
		t.Fatalf("expected polluted cell (0,0) cleared")
	}
	if math.Abs(op.hp-(3000.0-75.0)) > 1e-6 {
		t.Fatalf("expected 75 true dmg at Lv0 1 stack, got hp=%v", op.hp)
	}
	if math.Abs(op.sp-(5.0-0.8)) > 1e-6 {
		t.Fatalf("expected -80%% auto SP recovery (sp=4.2), got %v", op.sp)
	}

	// 2. 追踪最晚登场的信标 b2 (4,0)
	moved := hook.CustomEnemyMove(storm, 1.0)
	if !moved || math.Abs(storm.position[0]-0.4) > 1e-6 || math.Abs(storm.position[1]) > 1e-6 {
		t.Fatalf("expected storm to move +0.4 toward latest beacon b2, got moved=%v pos=%v", moved, storm.position)
	}

	// 3. 验证 Lv1 数值 (base=100, step=30, max=400)
	stormLv1 := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrmm, Name: "活性源石风暴Lv1", HP: 25000, MoveSpeed: 0.4, Level: 1},
		hp:       25000,
		position: [2]float64{10.0, 0.0},
		sim:      ctx,
	}
	hook.OnEnemyInit(stormLv1)
	stLv1 := getOrInitAct1MainMobState(cs, stormLv1)
	stLv1.StormStacks = 2
	if dps := act1MainMobStormDPS(stLv1); math.Abs(dps-160.0) > 1e-6 {
		t.Fatalf("expected Lv1 2-stack DPS=160, got %v", dps)
	}
	stLv1.StormStacks = 20
	if dps := act1MainMobStormDPS(stLv1); math.Abs(dps-400.0) > 1e-6 {
		t.Fatalf("expected Lv1 max DPS=400, got %v", dps)
	}
}

func TestAct1MainssMobs_ChimeraLrcmra(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	for _, eid := range []string{act1MainMobLrcmra, act1MainMobLrcmra2} {
		t.Run(eid, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)
			cs := ensureAct1MainMobsCtx(ctx)
			cs.PollutedCells[[2]int{2, 0}] = true

			chimera := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid, HP: 20000, ATK: 800, DamageType: "PHYSICAL"},
				hp:       20000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			opNear := &operator{
				spec: OperatorSpec{
					Name:  "重装",
					MaxHP: 4000,
					Skill: &SkillSpec{SPType: spAuto, Increment: 1.0, SPCost: 10},
				},
				hp:   4000,
				sp:   5.0,
				cell: [2]float64{3.0, 0.0}, // 距离 1.0 <= 1.2
				sim:  ctx,
			}
			opFar := &operator{
				spec: OperatorSpec{Name: "狙击", MaxHP: 2000},
				hp:   2000,
				cell: [2]float64{5.0, 0.0}, // 距离 3.0 > 1.2
				sim:  ctx,
			}
			enemies := []*enemy{chimera}
			ops := []*operator{opNear, opFar}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(chimera)
			// 推进 0.5s：进入污染模式 -> 普攻转为 MAGIC，半径 1.2 内干员受 50 真伤且 SP -80%
			hook.TickEnemies(ctx, 0.5, 0.5)
			st := getOrInitAct1MainMobState(cs, chimera)
			if !st.PollutedMode || chimera.spec.DamageType != "MAGIC" {
				t.Fatalf("expected chimera in polluted mode with MAGIC damage, got polluted=%v type=%s", st.PollutedMode, chimera.spec.DamageType)
			}
			if math.Abs(opNear.hp-(4000.0-50.0)) > 1e-6 {
				t.Fatalf("expected 50 true dmg per 0.5s in chimera aura, got hp=%v", opNear.hp)
			}
			if math.Abs(opNear.sp-(5.0-0.4)) > 1e-6 {
				t.Fatalf("expected -80%% SP over 0.5s (sp=4.6), got %v", opNear.sp)
			}
			if opFar.hp != 2000.0 {
				t.Fatalf("expected far operator unaffected, got hp=%v", opFar.hp)
			}
		})
	}
}

func TestAct1MainssMobs_AltarKeeperLrthef(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	keeper := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrthef, Name: "萨卡兹祭坛看护者", HP: 12000, MoveSpeed: 1.3},
		hp:       12000,
		position: [2]float64{2.1, 1.0},
		sim:      ctx,
	}
	beacon := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrchld, Name: "信标", HP: 25000},
		hp:       25000,
		position: [2]float64{2.0, 1.0}, // 距离 0.1 <= 0.25
		sim:      ctx,
	}
	enemies := []*enemy{keeper, beacon}
	ctx.enemies = &enemies
	hook.OnEnemyInit(keeper)

	if !keeper.spec.Unblockable || hook.EnemyCanTargetOperator(keeper, nil) {
		t.Fatalf("expected lrthef unblockable & non-attacking")
	}

	// 1. 拾取半径 0.25 内的信标
	hook.TickEnemies(ctx, 0.1, 0.1)
	if beacon.alive() || !beacon.offMap {
		t.Fatalf("expected beacon picked up and removed")
	}
	cs := ensureAct1MainMobsCtx(ctx)
	st := getOrInitAct1MainMobState(cs, keeper)
	if !st.CarryingChild {
		t.Fatalf("expected keeper to carry beacon")
	}

	// 2. 受击独立计时叠加移速 -0.15 (持续 1.5s)
	hook.OnEnemyDamagedTyped(keeper, 100, "PHYSICAL", nil, 0.5)
	if mul := hook.EnemyMoveSpeedMul(keeper); math.Abs(mul-(1.15/1.3)) > 1e-6 {
		t.Fatalf("expected 1 slow stack mul=%v, got %v", 1.15/1.3, mul)
	}
	hook.TickEnemies(ctx, 1.0, 1.5) // 第一层剩 0.5s
	hook.OnEnemyDamagedTyped(keeper, 100, "PHYSICAL", nil, 1.5)
	if mul := hook.EnemyMoveSpeedMul(keeper); math.Abs(mul-(1.0/1.3)) > 1e-6 {
		t.Fatalf("expected 2 slow stacks mul=%v, got %v", 1.0/1.3, mul)
	}
	hook.TickEnemies(ctx, 0.6, 2.1) // 第一层过期，第二层剩 0.9s
	if mul := hook.EnemyMoveSpeedMul(keeper); math.Abs(mul-(1.15/1.3)) > 1e-6 {
		t.Fatalf("expected 1 slow stack remaining after first expires, got %v", mul)
	}
	hook.TickEnemies(ctx, 1.0, 3.1) // 第二层也过期
	if mul := hook.EnemyMoveSpeedMul(keeper); math.Abs(mul-1.0) > 1e-6 {
		t.Fatalf("expected full speed after all slow stacks expire, got %v", mul)
	}

	// 3. 退场时在自身地块中心重新召唤信标
	keeper.position = [2]float64{3.2, 1.8}
	life := 3
	hook.OnEnemyDeath(keeper, ctx, &life, 4.0)
	if len(*ctx.enemies) != 3 {
		t.Fatalf("expected respawned beacon appended, total enemies=%d", len(*ctx.enemies))
	}
	respawned := (*ctx.enemies)[2]
	if respawned.spec.EnemyID != act1MainMobLrchld || respawned.position != [2]float64{3.0, 2.0} {
		t.Fatalf("expected respawned beacon at (3,2), got id=%s pos=%v", respawned.spec.EnemyID, respawned.position)
	}
}

func TestAct1MainssMobs_SoulWizardLrwzrd(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	cases := []struct {
		id           string
		atkScale     float64
		wantMaxBonus float64 // 2 层充能上限
	}{
		{act1MainMobLrwzrd, 0.4, 0.50},
		{act1MainMobLrwzrd2, 0.5, 0.80},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			wz := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 8000, ATK: 400},
				hp:       8000,
				position: [2]float64{1.0, 1.0},
				sim:      ctx,
			}
			s1 := &enemy{spec: SpawnSpec{EnemyID: act1MainMobLrsoul, HP: 3500}, hp: 3500, position: [2]float64{1.1, 1.0}, sim: ctx}
			s2 := &enemy{spec: SpawnSpec{EnemyID: act1MainMobLrsoul, HP: 3500}, hp: 3500, position: [2]float64{1.0, 1.2}, sim: ctx}
			opLine := &operator{spec: OperatorSpec{Name: "同行干员", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{4.0, 1.0}, sim: ctx}
			opOff := &operator{spec: OperatorSpec{Name: "偏离干员", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{4.0, 3.0}, sim: ctx}

			enemies := []*enemy{wz, s1, s2}
			ops := []*operator{opLine, opOff}
			ctx.enemies = &enemies
			ctx.ops = &ops
			hook.OnEnemyInit(wz)

			// 吸收 2 个魂灵涡流并立即触发激光（initCooldown=0）
			hook.TickEnemies(ctx, 1.0, 1.0)
			if s1.alive() || s2.alive() {
				t.Fatalf("expected both soul vortices absorbed")
			}
			cs := ensureAct1MainMobsCtx(ctx)
			st := getOrInitAct1MainMobState(cs, wz)
			if !st.LaserActive || st.Charges != 0 {
				t.Fatalf("expected laser active with all charges consumed, active=%v charges=%d", st.LaserActive, st.Charges)
			}
			if !hook.CustomEnemyMove(wz, 0.1) || hook.EnemyCanTargetOperator(wz, opLine) {
				t.Fatalf("expected wizard immobilized and non-auto-attacking during laser")
			}
			if opLine.hp >= 5000.0 {
				t.Fatalf("expected operator in laser beam to take magic damage, hp=%v", opLine.hp)
			}
			if opOff.hp != 5000.0 {
				t.Fatalf("expected operator outside beam width unaffected, hp=%v", opOff.hp)
			}

			// 推进到满层增攻并检查 EnemyStatDeltas
			hook.TickEnemies(ctx, 2.0, 3.0)
			atkDelta, _, _, _ := hook.EnemyStatDeltas(wz)
			wantDelta := 400.0 * tc.wantMaxBonus
			if math.Abs(atkDelta-wantDelta) > 1e-6 {
				t.Fatalf("expected capped laser atkDelta=%v, got %v", wantDelta, atkDelta)
			}

			// 超过 7.8s 后激光结束
			hook.TickEnemies(ctx, 5.0, 8.0)
			if st.LaserActive {
				t.Fatalf("expected laser finished after 7.8s")
			}
		})
	}
}

func TestAct1MainssMobs_SoulGobletLrrook(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	for _, eid := range []string{act1MainMobLrrook, act1MainMobLrrook2} {
		t.Run(eid, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			rook1 := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid, HP: 100000},
				hp:       100000,
				position: [2]float64{2.0, 2.0},
				sim:      ctx,
			}
			rook2 := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid + "_dup", HP: 100000},
				hp:       100000,
				position: [2]float64{2.5, 2.0},
				sim:      ctx,
			}
			groundMob := &enemy{
				spec:     SpawnSpec{EnemyID: "enemy_test_ground", HP: 5000, IsFlying: false},
				hp:       5000,
				position: [2]float64{3.0, 2.0}, // 距 rook1 = 1.0 <= 1.7
				sim:      ctx,
			}
			flyingMob := &enemy{
				spec:     SpawnSpec{EnemyID: "enemy_test_fly", HP: 5000, IsFlying: true},
				hp:       5000,
				position: [2]float64{3.0, 2.0},
				sim:      ctx,
			}
			farMob := &enemy{
				spec:     SpawnSpec{EnemyID: "enemy_test_far", HP: 5000, IsFlying: false},
				hp:       5000,
				position: [2]float64{6.0, 2.0}, // 距 rook1 = 4.0 > 1.7
				sim:      ctx,
			}
			enemies := []*enemy{rook1, rook2, groundMob, flyingMob, farMob}
			ctx.enemies = &enemies
			hook.OnEnemyInit(rook1)
			hook.OnEnemyInit(rook2)

			if !rook1.spec.IsFlying || hook.EnemyCanTargetOperator(rook1, nil) {
				t.Fatalf("expected goblet flying & non-attacking")
			}

			// 地面敌人受 1000 伤害 -> 仅承伤 50 (5%)，rook1 承担 950 真实伤害，rook2 不重复分担
			kept := hook.FilterEnemyDamageTyped(groundMob, 1000.0, "PHYSICAL", nil)
			if math.Abs(kept-50.0) > 1e-6 {
				t.Fatalf("expected 5%% damage kept (50), got %v", kept)
			}
			if math.Abs(rook1.hp-(100000.0-950.0)) > 1e-6 {
				t.Fatalf("expected rook1 to absorb 950 true dmg, got hp=%v", rook1.hp)
			}
			if rook2.hp != 100000.0 {
				t.Fatalf("expected second goblet not to double-absorb, got hp=%v", rook2.hp)
			}

			// 飞行敌人与范围外敌人不受光环影响
			if d := hook.FilterEnemyDamageTyped(flyingMob, 1000.0, "PHYSICAL", nil); d != 1000.0 {
				t.Fatalf("expected flying enemy unaffected, got %v", d)
			}
			if d := hook.FilterEnemyDamageTyped(farMob, 1000.0, "PHYSICAL", nil); d != 1000.0 {
				t.Fatalf("expected out-of-range enemy unaffected, got %v", d)
			}
		})
	}
}

func TestAct1MainssMobs_SoulMageLrmzrd(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	cases := []struct {
		id      string
		atk     float64
		wantDmg float64
	}{
		{act1MainMobLrmzrd, 900.0, 900.0},
		{act1MainMobLrmzrd2, 1200.0, 1440.0},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			mz := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 15000, ATK: tc.atk},
				hp:       15000,
				position: [2]float64{2.0, 2.0},
				sim:      ctx,
			}
			soul := &enemy{
				spec:     SpawnSpec{EnemyID: act1MainMobLrsoul, HP: 3500},
				hp:       3500,
				position: [2]float64{2.1, 2.0},
				sim:      ctx,
			}
			// 放在法球初始位置 (2.9, 2.0) 附近，旋转后命中
			op := &operator{
				spec: OperatorSpec{Name: "干员", MaxHP: 5000, RES: 0},
				hp:   5000,
				cell: [2]float64{2.9, 2.0},
				sim:  ctx,
			}
			enemies := []*enemy{mz, soul}
			ops := []*operator{op}
			ctx.enemies = &enemies
			ctx.ops = &ops
			hook.OnEnemyInit(mz)

			hook.TickEnemies(ctx, 0.1, 0.1)
			if soul.alive() {
				t.Fatalf("expected soul vortex absorbed by %s", tc.id)
			}
			if math.Abs((5000.0-op.hp)-tc.wantDmg) > 1e-6 {
				t.Fatalf("expected fireball hit for %v magic dmg, got %v", tc.wantDmg, 5000.0-op.hp)
			}
			cs := ensureAct1MainMobsCtx(ctx)
			st := getOrInitAct1MainMobState(cs, mz)
			if len(st.Fireballs) != 0 {
				t.Fatalf("expected fireball dissipated after hit, remaining=%d", len(st.Fireballs))
			}
		})
	}
}

func TestAct1MainssMobs_ScriptedTheresaAndAmiya(t *testing.T) {
	hook := act1MainMobsBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	lrssia := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLrssia, Name: "特蕾西娅，“演出”", HP: 20000, ATK: 1500, DEF: 2000, RES: 80},
		hp:       20000,
		position: [2]float64{5.0, 2.0},
		sim:      ctx,
	}
	lramiy := &enemy{
		spec:     SpawnSpec{EnemyID: act1MainMobLramiy, Name: "演出阿米娅", HP: 20000, ATK: 1500, DEF: 2000, RES: 80, MoveSpeed: 0.3},
		hp:       18000,
		position: [2]float64{7.0, 2.0}, // 距 lrssia 2.0 > 1.2，暂不捕获
		sim:      ctx,
	}
	op := &operator{
		spec: OperatorSpec{Name: "助战", MaxHP: 3000, RES: 0},
		hp:   2000,
		cell: [2]float64{0.0, 0.0},
		sim:  ctx,
	}
	enemies := []*enemy{lrssia, lramiy}
	ops := []*operator{op}
	ctx.enemies = &enemies
	ctx.ops = &ops
	hook.OnEnemyInit(lrssia)
	hook.OnEnemyInit(lramiy)

	// 演出阿米娅受我方单位伤害降至 0
	if d := hook.FilterEnemyDamageTyped(lramiy, 5000, "TRUE", op); d != 0 {
		t.Fatalf("expected lramiy immune to operator damage, got %v", d)
	}

	cs := ensureAct1MainMobsCtx(ctx)
	tSt := getOrInitAct1MainMobState(cs, lrssia)
	aSt := getOrInitAct1MainMobState(cs, lramiy)

	// 1. t=5s: 特蕾西娅切入 P2
	hook.TickEnemies(ctx, 5.0, 5.0)
	if tSt.LrssiaPhase != 2 {
		t.Fatalf("expected lrssia phase 2 at t=5s, got %d", tSt.LrssiaPhase)
	}

	// 2. t=10s (P2 5s): 全屏 AOE (干员 -1000 TRUE, 阿米娅被推开并 1.5s 移速 -100%) + summonShield (20 颗尘埃)
	hook.TickEnemies(ctx, 5.0, 10.0)
	if !tSt.LrssiaAOEDone || !tSt.LrssiaShield1Done || len(tSt.DustOrbs) != 20 {
		t.Fatalf("expected AOE & 20 shield orbs at P2+5s, got aoe=%v sh1=%v orbs=%d", tSt.LrssiaAOEDone, tSt.LrssiaShield1Done, len(tSt.DustOrbs))
	}
	if math.Abs(op.hp-1000.0) > 1e-6 {
		t.Fatalf("expected op hp=1000 after 1000 TRUE AOE, got %v", op.hp)
	}
	if lramiy.position[0] <= 7.0 || hook.EnemyMoveSpeedMul(lramiy) != 0.0 {
		t.Fatalf("expected lramiy pushed away and slowed -100%%, pos=%v spdMul=%v", lramiy.position, hook.EnemyMoveSpeedMul(lramiy))
	}

	// 3. t=13s: 演出阿米娅释放「咒愈」(Heal)，攻击特蕾西娅并恢复自身与 1 名我方单位 500 血
	lrssiaBeforeHeal := lrssia.hp
	amiyaBeforeHeal := lramiy.hp
	hook.TickEnemies(ctx, 3.0, 13.0)
	if !aSt.AmiyaHealDone {
		t.Fatalf("expected lramiy Heal triggered at t=13s")
	}
	if lrssia.hp >= lrssiaBeforeHeal {
		t.Fatalf("expected lrssia damaged by lramiy Heal attack")
	}
	if math.Abs(lramiy.hp-(amiyaBeforeHeal+500.0)) > 1e-6 {
		t.Fatalf("expected lramiy healed +500, got %v -> %v", amiyaBeforeHeal, lramiy.hp)
	}
	if math.Abs(op.hp-1500.0) > 1e-6 {
		t.Fatalf("expected op healed +500 (1000->1500), got %v", op.hp)
	}

	// 4. t=22.5s (P2 17.5s): cancelShield 清除所有尘埃
	hook.TickEnemies(ctx, 9.5, 22.5)
	if !tSt.LrssiaCancelDone || len(tSt.DustOrbs) != 0 {
		t.Fatalf("expected all dust orbs cleared at P2+17.5s, got cancel=%v orbs=%d", tSt.LrssiaCancelDone, len(tSt.DustOrbs))
	}

	// 5. t=25s (P2 20s): summonShield_2 启动追踪尘埃
	hook.TickEnemies(ctx, 2.5, 25.0)
	if !tSt.LrssiaShield2Started || tSt.LrssiaShield2Waves < 1 {
		t.Fatalf("expected summonShield_2 started at P2+20s, waves=%d", tSt.LrssiaShield2Waves)
	}

	// 6. 阿米娅靠近特蕾西娅 (<=1.2) 触发 CaptureLrssia：10s 每秒 1000 真伤 + 3s 后演出胜利退场
	lramiy.position = [2]float64{5.5, 2.0}
	lrssia.hp = 15000
	hook.TickEnemies(ctx, 1.0, 26.0)
	if !aSt.CaptureActive || math.Abs(lrssia.hp-14000.0) > 1e-6 {
		t.Fatalf("expected CaptureLrssia active and dealing 1000 TRUE/s, active=%v hp=%v", aSt.CaptureActive, lrssia.hp)
	}
	for i := 0; i < 9; i++ {
		hook.TickEnemies(ctx, 1.0, 27.0+float64(i))
	}
	if aSt.CaptureActive || math.Abs(lrssia.hp-5000.0) > 1e-6 || math.Abs(aSt.CaptureWinRem-3.0) > 1e-6 {
		t.Fatalf("expected 10s channel complete with winRem=3s and hp=5000, active=%v hp=%v winRem=%v", aSt.CaptureActive, lrssia.hp, aSt.CaptureWinRem)
	}
	hook.TickEnemies(ctx, 3.0, 39.0)
	if !aSt.CaptureFinished || lrssia.alive() || lramiy.alive() {
		t.Fatalf("expected scripted battle finished after 3s win delay, finished=%v lrssiaAlive=%v lramiyAlive=%v", aSt.CaptureFinished, lrssia.alive(), lramiy.alive())
	}
}
