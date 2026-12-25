package main

import (
	"math"
	"testing"
)

func TestVictoriaCh10_DeathrattleSpawns(t *testing.T) {
	cases := []struct {
		name      string
		enemyID   string
		wantSpawn string
		wantHP    float64
		wantATK   float64
	}{
		{"dpvt->dzoms", victoriaCh10Dpvt, victoriaCh10Dzoms, 1500, 280},
		{"dpvt_2->dzoms_2", victoriaCh10Dpvt2, victoriaCh10Dzoms2, 1500, 380},
		{"dmech->dzoms", victoriaCh10Dmech, victoriaCh10Dzoms, 1500, 280},
		{"dmech_2->dzoms_2", victoriaCh10Dmech2, victoriaCh10Dzoms2, 1500, 380},
		{"dkmage->dzomg", victoriaCh10Dkmage, victoriaCh10Dzomg, 3000, 680},
		{"dkmage_2->dzomg_2", victoriaCh10Dkmage2, victoriaCh10Dzomg2, 3000, 800},
		{"dklord->dzomg", victoriaCh10Dklord, victoriaCh10Dzomg, 3000, 680},
		{"dklord_2->dzomg_2", victoriaCh10Dklord2, victoriaCh10Dzomg2, 3000, 800},
	}

	hook := victoriaCh10BattleHook{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 1}
			legs := []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 0}, {5, 0}}, Length: 5}}
			src := &enemy{
				spec:     SpawnSpec{EnemyID: tc.enemyID, Name: tc.enemyID, HP: 3000, Legs: legs},
				hp:       0,
				position: [2]float64{2.5, 1.0},
				progress: 2.5,
				legIndex: 0,
				legU:     0.5,
				sim:      ctx,
			}
			enemies := []*enemy{src}
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyDeath(src, ctx, nil, 1.0)
			// 0.5s 后尚未召唤
			hook.TickEnemies(ctx, 0.5, 1.5)
			if len(*ctx.enemies) != 1 {
				t.Fatalf("expected no spawn before 1.0s delay, got %d enemies", len(*ctx.enemies))
			}
			// 再过 0.5s（总计 1.0s）完成召唤
			hook.TickEnemies(ctx, 0.5, 2.0)
			if len(*ctx.enemies) != 2 {
				t.Fatalf("expected 1 spawned reborn creation after 1.0s, got %d enemies", len(*ctx.enemies))
			}
			sp := (*ctx.enemies)[1]
			if sp.spec.EnemyID != tc.wantSpawn {
				t.Fatalf("expected spawn %s, got %s", tc.wantSpawn, sp.spec.EnemyID)
			}
			if sp.spec.HP != tc.wantHP || sp.spec.ATK != tc.wantATK {
				t.Fatalf("expected HP=%.0f ATK=%.0f, got HP=%.0f ATK=%.0f", tc.wantHP, tc.wantATK, sp.spec.HP, sp.spec.ATK)
			}
			if sp.spec.DmgResRatio != 0.9 || sp.spec.BlockerBlockBonus != 1 || sp.spec.BlockerBlockMaxStack != 6 {
				t.Fatalf("expected reborn creation generic dmg_res/block fields, got %+v", sp.spec)
			}
			if sp.position != src.position || sp.progress != src.progress || len(sp.spec.Legs) != 1 {
				t.Fatalf("expected spawned unit to inherit pos/progress/legs")
			}
		})
	}

	// 漏怪不触发亡语
	t.Run("leaked_no_spawn", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}, nextEnemyIndex: 1}
		src := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dpvt, HP: 3000}, hp: 0, leaked: true, sim: ctx}
		enemies := []*enemy{src}
		ctx.enemies = &enemies
		hook.OnBattleStart(ctx, nil)
		hook.OnEnemyDeath(src, ctx, nil, 1.0)
		hook.TickEnemies(ctx, 2.0, 3.0)
		if len(*ctx.enemies) != 1 {
			t.Fatalf("expected leaked enemy not to spawn reborn creation, got %d", len(*ctx.enemies))
		}
	})
}

func TestVictoriaCh10_DmechChargeGunCtrlAndInterrupt(t *testing.T) {
	hook := victoriaCh10BattleHook{}

	// 1. 正常 20s 完整充能：5s 初动 + 20s 每秒 +1 SP = +20 SP，期间停止移动与普攻
	t.Run("full_20s_channel", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		gc := &victoriaGunCtrlState{Cell: [2]int{0, 0}, SP: 10, SPCost: 120}
		setCtxActState(ctx, mainVictoriaID, &victoriaCtxState{
			Cfg:      mainVictoriaConfig{Enabled: true, Chapter: 10},
			GunCtrls: []*victoriaGunCtrlState{gc},
		})
		dmech := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dmech, Name: "萨卡兹子裔工匠", HP: 6000}, hp: 6000, sim: ctx}
		enemies := []*enemy{dmech}
		ctx.enemies = &enemies

		hook.OnBattleStart(ctx, nil)
		// 4.5s 时未开始施法
		hook.TickEnemies(ctx, 4.5, 4.5)
		if hook.CustomEnemyMove(dmech, 0.1) || hook.OnEnemyAttack(dmech, nil, nil, enemies, ctx.verdict, 4.5) {
			t.Fatalf("expected dmech not channeling before 5s")
		}
		// 5.0s 开始施法
		hook.TickEnemies(ctx, 0.5, 5.0)
		if !hook.CustomEnemyMove(dmech, 0.1) || !hook.OnEnemyAttack(dmech, nil, nil, enemies, ctx.verdict, 5.0) {
			t.Fatalf("expected dmech to hold position and pause attacks while channeling")
		}
		// 推进 20s（逐秒）
		for i := 1; i <= 20; i++ {
			hook.TickEnemies(ctx, 1.0, 5.0+float64(i))
		}
		if math.Abs(gc.SP-30.0) > 1e-6 {
			t.Fatalf("expected gunctrl SP 10+20=30 after full 20s channel, got %v", gc.SP)
		}
		// 结束后恢复移动且不再二次触发
		if hook.CustomEnemyMove(dmech, 0.1) {
			t.Fatalf("expected dmech to stop channeling after 20s")
		}
		hook.TickEnemies(ctx, 10.0, 35.0)
		if math.Abs(gc.SP-30.0) > 1e-6 {
			t.Fatalf("expected dmech charge_gunctrl to trigger only once, got SP=%v", gc.SP)
		}
	})

	// 2. 施法中被沉默/眩晕打断：立即结束并令城防副炮损失 15 SP
	t.Run("interrupted_by_silence_loses_15_sp", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		gc := &victoriaGunCtrlState{Cell: [2]int{0, 0}, SP: 20, SPCost: 120}
		setCtxActState(ctx, mainVictoriaID, &victoriaCtxState{
			Cfg:      mainVictoriaConfig{Enabled: true, Chapter: 10},
			GunCtrls: []*victoriaGunCtrlState{gc},
		})
		dmech2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dmech2, Name: "萨卡兹子裔工匠组长", HP: 8000}, hp: 8000, sim: ctx}
		enemies := []*enemy{dmech2}
		ctx.enemies = &enemies

		hook.OnBattleStart(ctx, nil)
		hook.TickEnemies(ctx, 5.0, 5.0) // 开始施法
		hook.TickEnemies(ctx, 3.0, 8.0) // 充了 3 SP -> 23 SP
		if math.Abs(gc.SP-23.0) > 1e-6 {
			t.Fatalf("expected SP 23 after 3s channel, got %v", gc.SP)
		}
		// 施加沉默打断
		dmech2.silenceTimer = 5.0
		hook.TickEnemies(ctx, 0.1, 8.1)
		if math.Abs(gc.SP-8.0) > 1e-6 {
			t.Fatalf("expected SP 23-15=8 after silence interrupt, got %v", gc.SP)
		}
		if hook.CustomEnemyMove(dmech2, 0.1) {
			t.Fatalf("expected channel ended after interrupt")
		}
	})

	// 3. 施法中阵亡：扣除 15 SP（下限 0），不重复扣减，且 1s 后仍召唤仁慈之触
	t.Run("interrupted_by_death_clamps_zero", func(t *testing.T) {
		now := 0.0
		ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 1}
		gc := &victoriaGunCtrlState{Cell: [2]int{0, 0}, SP: 5, SPCost: 120}
		setCtxActState(ctx, mainVictoriaID, &victoriaCtxState{
			Cfg:      mainVictoriaConfig{Enabled: true, Chapter: 10},
			GunCtrls: []*victoriaGunCtrlState{gc},
		})
		dmech2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dmech2, Name: "萨卡兹子裔工匠组长", HP: 8000}, hp: 8000, sim: ctx}
		enemies := []*enemy{dmech2}
		ctx.enemies = &enemies

		hook.OnBattleStart(ctx, nil)
		hook.TickEnemies(ctx, 5.0, 5.0)
		dmech2.hp = 0
		hook.OnEnemyDeath(dmech2, ctx, nil, 5.1)
		if gc.SP != 0 {
			t.Fatalf("expected gunctrl SP clamped to 0 on death interrupt, got %v", gc.SP)
		}
		hook.TickEnemies(ctx, 1.0, 6.1)
		if len(*ctx.enemies) != 2 || (*ctx.enemies)[1].spec.EnemyID != victoriaCh10Dzoms2 {
			t.Fatalf("expected dmech_2 to spawn enemy_1220_dzoms_2 after 1s")
		}
	})
}

func TestVictoriaCh10_DsuplyAuraAndApoptosis(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	dzoms := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzoms, Name: "大君之触", HP: 1500, ATK: 300}, hp: 1500, sim: ctx}
	dpvt := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dpvt, Name: "萨卡兹子裔战士", HP: 3600, ATK: 340}, hp: 3600, sim: ctx}

	enemies := []*enemy{dzoms, dpvt}
	// 放 6 辆普通补给车（上限 5 层）+ 2 辆改装补给车（独立计数 2 层）= 共 7 层 (+70% ATK)
	for i := 0; i < 6; i++ {
		enemies = append(enemies, &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dsuply, HP: 7000}, hp: 7000, sim: ctx})
	}
	for i := 0; i < 2; i++ {
		enemies = append(enemies, &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dsuply2, HP: 9000}, hp: 9000, sim: ctx})
	}
	ctx.enemies = &enemies

	hook := victoriaCh10BattleHook{}
	atkD, _, _, _ := hook.EnemyStatDeltas(dzoms)
	// 300 * 0.10 * (5 + 2) = 210
	if math.Abs(atkD-210.0) > 1e-6 {
		t.Fatalf("expected dzoms +210 ATK (5 normal + 2 elite stacks), got %v", atkD)
	}
	// 非重生造物不受补给车加成
	if nonRebornAtk, _, _, _ := hook.EnemyStatDeltas(dpvt); nonRebornAtk != 0 {
		t.Fatalf("expected non-reborn dpvt to get 0 ATK from dsuply, got %v", nonRebornAtk)
	}

	// 重生造物普攻附加凋亡损伤（补给车与改装补给车分别计算：各 10% ATK）
	op := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 5000, DEF: 500}, hp: 5000, sim: ctx}
	hook.OnEnemyAttackHit(dzoms, op, []*operator{op}, ctx.verdict, 1.0)
	// dzoms.atk() = 300 + 210 = 510 -> 两次 10% = 102 凋亡损伤（defaultMaxEP 1000 -> 剩 898）
	if op.element == nil {
		t.Fatalf("expected operator to receive apoptosis element damage")
	}
	wantEP := defaultMaxEP - dzoms.atk()*0.20
	if math.Abs(op.element.ep[elemDark]-wantEP) > 1e-6 {
		t.Fatalf("expected remaining dark EP %.2f, got %.2f", wantEP, op.element.ep[elemDark])
	}

	// 沉默全部改装补给车后：仅剩普通补给车 5 层 (+50% ATK) 与 1 份 10% 凋亡
	for _, e := range enemies {
		if e.spec.EnemyID == victoriaCh10Dsuply2 {
			e.silenceTimer = 10.0
		}
	}
	atkD2, _, _, _ := hook.EnemyStatDeltas(dzoms)
	if math.Abs(atkD2-150.0) > 1e-6 {
		t.Fatalf("expected dzoms +150 ATK after silencing dsuply_2, got %v", atkD2)
	}
	op2 := &operator{spec: OperatorSpec{Name: "重装2", MaxHP: 5000, DEF: 500}, hp: 5000, sim: ctx}
	hook.OnEnemyAttackHit(dzoms, op2, []*operator{op2}, ctx.verdict, 2.0)
	wantEP2 := defaultMaxEP - dzoms.atk()*0.10
	if math.Abs(op2.element.ep[elemDark]-wantEP2) > 1e-6 {
		t.Fatalf("expected remaining dark EP %.2f with only normal dsuply, got %.2f", wantEP2, op2.element.ep[elemDark])
	}
}

func TestVictoriaCh10_DkmageChainAndApoptosis(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	dkmage := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dkmage, Name: "萨卡兹子裔链术师", HP: 12000, ATK: 400}, hp: 12000, sim: ctx}
	dkmage2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dkmage2, Name: "萨卡兹子裔链术师组长", HP: 16000, ATK: 500}, hp: 16000, sim: ctx}

	// 5 名我方干员沿 x 轴间隔 1.0 排列（<= 1.6 跳跃半径），第 5 名不应被跳到（最多 4 目标）
	// 另放 1 名距离过远（x=10）的干员也不应被跳到
	op1 := &operator{spec: OperatorSpec{Name: "Op1", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{0, 0}, slot: 1, sim: ctx}
	op2 := &operator{spec: OperatorSpec{Name: "Op2", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{1, 0}, slot: 2, sim: ctx}
	op3 := &operator{spec: OperatorSpec{Name: "Op3", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{2, 0}, slot: 3, sim: ctx}
	op4 := &operator{spec: OperatorSpec{Name: "Op4", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{3, 0}, slot: 4, sim: ctx}
	op5 := &operator{spec: OperatorSpec{Name: "Op5", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{4, 0}, slot: 5, sim: ctx}
	opFar := &operator{spec: OperatorSpec{Name: "OpFar", MaxHP: 5000, RES: 0}, hp: 5000, cell: [2]float64{10, 0}, slot: 6, sim: ctx}
	ops := []*operator{op1, op2, op3, op4, op5, opFar}

	hook := victoriaCh10BattleHook{}
	hook.OnEnemyAttackHit(dkmage, op1, ops, ctx.verdict, 1.0)

	// 主目标 op1 由 sim.go 结算普攻伤害，hook 只附加 30% ATK 凋亡损伤 (400 * 0.30 = 120)
	if math.Abs((defaultMaxEP-op1.element.ep[elemDark])-120.0) > 1e-6 {
		t.Fatalf("expected op1 apoptosis 120, got %v", defaultMaxEP-op1.element.ep[elemDark])
	}
	// op2: 400 * 0.85 = 340 法伤 + 102 凋亡
	if math.Abs((5000.0-op2.hp)-340.0) > 1e-6 || math.Abs((defaultMaxEP-op2.element.ep[elemDark])-102.0) > 1e-6 {
		t.Fatalf("expected op2 dmg=340 ep=102, got dmg=%v ep=%v", 5000.0-op2.hp, defaultMaxEP-op2.element.ep[elemDark])
	}
	// op3: 400 * 0.85^2 = 289 法伤 + 86.7 凋亡
	if math.Abs((5000.0-op3.hp)-289.0) > 1e-6 || math.Abs((defaultMaxEP-op3.element.ep[elemDark])-86.7) > 1e-6 {
		t.Fatalf("expected op3 dmg=289 ep=86.7, got dmg=%v ep=%v", 5000.0-op3.hp, defaultMaxEP-op3.element.ep[elemDark])
	}
	// op4: 400 * 0.85^3 = 245.65 法伤 + 73.695 凋亡
	if math.Abs((5000.0-op4.hp)-245.65) > 1e-6 || math.Abs((defaultMaxEP-op4.element.ep[elemDark])-73.695) > 1e-6 {
		t.Fatalf("expected op4 dmg=245.65 ep=73.695, got dmg=%v ep=%v", 5000.0-op4.hp, defaultMaxEP-op4.element.ep[elemDark])
	}
	// op5 与 opFar 不受影响
	if op5.hp != 5000.0 || op5.element != nil {
		t.Fatalf("expected 5th target not hit by 4-target chain")
	}
	if opFar.hp != 5000.0 || opFar.element != nil {
		t.Fatalf("expected out-of-range target not hit by chain")
	}

	// 验证组长 dkmage_2 同样生效（500 * 0.30 = 150 凋亡）
	opSolo := &operator{spec: OperatorSpec{Name: "Solo", MaxHP: 5000}, hp: 5000, cell: [2]float64{20, 0}, slot: 7, sim: ctx}
	hook.OnEnemyAttackHit(dkmage2, opSolo, []*operator{opSolo}, ctx.verdict, 2.0)
	if math.Abs((defaultMaxEP-opSolo.element.ep[elemDark])-150.0) > 1e-6 {
		t.Fatalf("expected dkmage_2 apoptosis 150, got %v", defaultMaxEP-opSolo.element.ep[elemDark])
	}
}

func TestVictoriaCh10_DklordRebornScaling(t *testing.T) {
	ctx := &simCtx{}
	lord1 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dklord, Name: "萨卡兹子裔集恨者", HP: 14000, ATK: 1000}, hp: 14000, sim: ctx}
	lord2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dklord2, Name: "萨卡兹子裔集怒者", HP: 20000, ATK: 1200}, hp: 20000, sim: ctx}
	enemies := []*enemy{lord1, lord2}
	ctx.enemies = &enemies

	hook := victoriaCh10BattleHook{}
	// 0 个重生造物：0 加成
	if a1, _, _, _ := hook.EnemyStatDeltas(lord1); a1 != 0 {
		t.Fatalf("expected 0 ATK delta with 0 reborn creations, got %v", a1)
	}
	// 3 个存活重生造物（+ 1 个已死亡不计入）
	enemies = append(enemies,
		&enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzoms, HP: 1500}, hp: 1500, sim: ctx},
		&enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzoms2, HP: 1500}, hp: 1500, sim: ctx},
		&enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzomg, HP: 3000}, hp: 3000, sim: ctx},
		&enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzomg2, HP: 3000}, hp: 0, sim: ctx}, // dead
	)
	if a1, _, _, _ := hook.EnemyStatDeltas(lord1); math.Abs(a1-450.0) > 1e-6 {
		t.Fatalf("expected dklord +450 ATK (3*15%% of 1000), got %v", a1)
	}
	if a2, _, _, _ := hook.EnemyStatDeltas(lord2); math.Abs(a2-900.0) > 1e-6 {
		t.Fatalf("expected dklord_2 +900 ATK (3*25%% of 1200), got %v", a2)
	}
	// 增至 8 个存活重生造物：上限 6 层
	for i := 0; i < 5; i++ {
		enemies = append(enemies, &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dzomg2, HP: 3000}, hp: 3000, sim: ctx})
	}
	if a1, _, _, _ := hook.EnemyStatDeltas(lord1); math.Abs(a1-900.0) > 1e-6 {
		t.Fatalf("expected dklord capped at +900 ATK (6*15%%), got %v", a1)
	}
	if a2, _, _, _ := hook.EnemyStatDeltas(lord2); math.Abs(a2-1800.0) > 1e-6 {
		t.Fatalf("expected dklord_2 capped at +1800 ATK (6*25%%), got %v", a2)
	}
}

func TestVictoriaCh10_DairStealthAndCannonCharge(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	gc := &victoriaGunCtrlState{Cell: [2]int{0, 0}, SP: 10, SPCost: 120}
	setCtxActState(ctx, mainVictoriaID, &victoriaCtxState{
		Cfg:      mainVictoriaConfig{Enabled: true, Chapter: 10},
		GunCtrls: []*victoriaGunCtrlState{gc},
	})
	dair1 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dair, Name: "萨卡兹征用工程无人机", HP: 6000, ATK: 500}, hp: 6000, sim: ctx}
	dair2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Dair2, Name: "萨卡兹征用尖端无人机", HP: 9000, ATK: 650}, hp: 9000, sim: ctx}
	op := &operator{spec: OperatorSpec{Name: "干员", MaxHP: 5000}, hp: 5000, sim: ctx}

	hook := victoriaCh10BattleHook{}
	hook.OnEnemyInit(dair1)
	hook.OnEnemyInit(dair2)
	if dair1.targetFree&tfHidden == 0 || dair2.targetFree&tfHidden == 0 {
		t.Fatalf("expected both dair variants to initialize with tfHidden stealth")
	}

	hook.OnEnemyAttackHit(dair1, op, []*operator{op}, ctx.verdict, 1.0)
	hook.OnEnemyAttackHit(dair2, op, []*operator{op}, ctx.verdict, 2.0)
	if math.Abs(gc.SP-12.0) > 1e-6 {
		t.Fatalf("expected gunctrl SP 10+2=12 after 2 drone attacks, got %v", gc.SP)
	}
}

func TestVictoriaCh10_DarmyApoptosis(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	darmy1 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Darmy, Name: "萨卡兹王庭军战士", HP: 4200, ATK: 240}, hp: 4200, sim: ctx}
	darmy2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh10Darmy2, Name: "萨卡兹王庭军精锐战士", HP: 5500, ATK: 380}, hp: 5500, sim: ctx}
	op1 := &operator{spec: OperatorSpec{Name: "先锋", MaxHP: 5000}, hp: 5000, sim: ctx}
	op2 := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 5000}, hp: 5000, sim: ctx}

	hook := victoriaCh10BattleHook{}
	hook.OnEnemyAttackHit(darmy1, op1, []*operator{op1}, ctx.verdict, 1.0)
	// 240 * 0.37 = 88.8
	if math.Abs((defaultMaxEP-op1.element.ep[elemDark])-88.8) > 1e-6 {
		t.Fatalf("expected darmy apoptosis 88.8, got %v", defaultMaxEP-op1.element.ep[elemDark])
	}

	// darmy_2 每次 380 * 0.37 = 140.6，8 次攻击达到 1124.8 >= 1000 触发凋亡爆发
	for i := 0; i < 8; i++ {
		hook.OnEnemyAttackHit(darmy2, op2, []*operator{op2}, ctx.verdict, float64(i+1))
	}
	if !op2.hasElementBurstKind(elemDark) {
		t.Fatalf("expected repeated darmy_2 attacks to trigger elemDark (Apoptosis) burst")
	}
}
