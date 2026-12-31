package main

import (
	"math"
	"testing"
)

func TestVictoriaCh11_NhaposScalingAndPollutedAura(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	scaleCases := []struct {
		name      string
		total     int
		processed int
		wantScale float64
	}{
		{"early_clamped_20pct", 10, 1, 0.20},
		{"mid_exact_50pct", 10, 5, 0.50},
		{"late_clamped_80pct", 10, 9, 0.80},
		{"stage_end_100pct", 10, 10, 1.00},
	}

	for _, tc := range scaleCases {
		t.Run(tc.name, func(t *testing.T) {
			spawns := make([]SpawnSpec, tc.total)
			ctx := &simCtx{
				spec:    &Spec{Spawns: spawns},
				verdict: &Verdict{Kills: tc.processed},
			}
			e := &enemy{
				spec: SpawnSpec{EnemyID: victoriaCh11Nhapos, Name: "食腐使徒", HP: 40000, ATK: 2000, DEF: 1000},
				hp:   40000,
				sim:  ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, ctx.spec)
			hook.OnEnemyInit(e)

			if math.Abs(e.spec.HP-40000*tc.wantScale) > 1e-6 || math.Abs(e.hp-40000*tc.wantScale) > 1e-6 {
				t.Fatalf("expected HP=%.1f, got spec=%.1f hp=%.1f", 40000*tc.wantScale, e.spec.HP, e.hp)
			}
			if math.Abs(e.spec.ATK-2000*tc.wantScale) > 1e-6 || math.Abs(e.spec.DEF-1000*tc.wantScale) > 1e-6 {
				t.Fatalf("expected ATK=%.1f DEF=%.1f, got ATK=%.1f DEF=%.1f", 2000*tc.wantScale, 1000*tc.wantScale, e.spec.ATK, e.spec.DEF)
			}
		})
	}

	// 污染秽蚀光环（低地 50/s、高地 25/s、范围外 0、两个污染源不叠加）
	t.Run("polluted_aura_non_stacking", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		e1 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh11Nhapos, HP: 10000}, hp: 10000, position: [2]float64{2, 2}, sim: ctx}
		e2 := &enemy{spec: SpawnSpec{EnemyID: victoriaCh11Nhapos, HP: 10000}, hp: 10000, position: [2]float64{2, 2}, sim: ctx}
		lowOp := &operator{spec: OperatorSpec{Name: "low", MaxHP: 1000, BlockCnt: 2}, hp: 1000, cell: [2]float64{2.5, 2}, sim: ctx}
		hiOp := &operator{spec: OperatorSpec{Name: "hi", MaxHP: 1000, BlockCnt: 0}, hp: 1000, cell: [2]float64{2.5, 2}, sim: ctx}
		farOp := &operator{spec: OperatorSpec{Name: "far", MaxHP: 1000, BlockCnt: 2}, hp: 1000, cell: [2]float64{5, 5}, sim: ctx}
		enemies := []*enemy{e1, e2}
		ops := []*operator{lowOp, hiOp, farOp}
		ctx.enemies = &enemies
		ctx.ops = &ops

		hook.OnBattleStart(ctx, nil)
		hook.TickEnemies(ctx, 1.0, 1.0)

		if math.Abs((1000-lowOp.hp)-50.0) > 1e-6 {
			t.Fatalf("expected lowground op to take 50 true dmg (non-stacking), got %.2f", 1000-lowOp.hp)
		}
		if math.Abs((1000-hiOp.hp)-25.0) > 1e-6 {
			t.Fatalf("expected highground op to take 25 true dmg (non-stacking), got %.2f", 1000-hiOp.hp)
		}
		if farOp.hp != 1000 {
			t.Fatalf("expected far op untouched, got hp=%.2f", farOp.hp)
		}
	})
}

func TestVictoriaCh11_NhpbrPollutedDie(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Nhpbr, victoriaCh11Nhpbr2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			e := &enemy{spec: SpawnSpec{EnemyID: eid, Name: eid, HP: 4500}, hp: 0, position: [2]float64{3, 3}, sim: ctx}
			lowOp := &operator{spec: OperatorSpec{Name: "low", MaxHP: 1000, BlockCnt: 1}, hp: 1000, cell: [2]float64{4.5, 3}, sim: ctx}
			hiOp := &operator{spec: OperatorSpec{Name: "hi", MaxHP: 1000, BlockCnt: 0}, hp: 1000, cell: [2]float64{4.5, 3}, sim: ctx}
			ops := []*operator{lowOp, hiOp}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyDeath(e, ctx, nil, 1.0)

			// 持续 8s，每秒 50/25 真伤；推进 10s 后第 9~10s 不再扣血
			for i := 1; i <= 10; i++ {
				hook.TickEnemies(ctx, 1.0, 1.0+float64(i))
			}
			if math.Abs((1000-lowOp.hp)-400.0) > 1e-6 {
				t.Fatalf("expected 8s*50=400 lowground dmg, got %.2f", 1000-lowOp.hp)
			}
			if math.Abs((1000-hiOp.hp)-200.0) > 1e-6 {
				t.Fatalf("expected 8s*25=200 highground dmg, got %.2f", 1000-hiOp.hp)
			}
		})
	}

	// 漏怪不触发死亡污染区
	t.Run("leaked_no_zone", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		e := &enemy{spec: SpawnSpec{EnemyID: victoriaCh11Nhpbr, HP: 4500}, hp: 0, leaked: true, position: [2]float64{3, 3}, sim: ctx}
		lowOp := &operator{spec: OperatorSpec{Name: "low", MaxHP: 1000, BlockCnt: 1}, hp: 1000, cell: [2]float64{3, 3}, sim: ctx}
		ops := []*operator{lowOp}
		ctx.ops = &ops
		hook.OnBattleStart(ctx, nil)
		hook.OnEnemyDeath(e, ctx, nil, 1.0)
		hook.TickEnemies(ctx, 1.0, 2.0)
		if lowOp.hp != 1000 {
			t.Fatalf("expected leaked nhpbr not to spawn polluted zone, got op hp=%.2f", lowOp.hp)
		}
	})
}

func TestVictoriaCh11_NhnrsHeallarvaAndSilenceInterrupt(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Nhnrs, victoriaCh11Nhnrs2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			caster := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid, HP: 6500, AttackRange: 2.2},
				hp:       6500,
				position: [2]float64{2, 2},
				sim:      ctx,
			}
			larvaLow := &enemy{
				spec:     SpawnSpec{EnemyID: "trap_086_larva", Name: "汲营枯枝A", HP: 10000},
				hp:       4000,
				position: [2]float64{3, 2},
				index:    1,
				sim:      ctx,
			}
			larvaHi := &enemy{
				spec:     SpawnSpec{EnemyID: "trap_086_larva", Name: "汲营枯枝B", HP: 10000},
				hp:       8000,
				position: [2]float64{2, 3},
				index:    2,
				sim:      ctx,
			}
			enemies := []*enemy{caster, larvaLow, larvaHi}
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyInit(caster)

			// 4.5s 时未触发（初动 5s）
			hook.TickEnemies(ctx, 4.5, 4.5)
			if hook.CustomEnemyMove(caster, 0.1) {
				t.Fatalf("expected nhnrs not channeling before 5s")
			}

			// 5.0s 触发，锁定生命比例最低的 larvaLow
			hook.TickEnemies(ctx, 0.5, 5.0)
			if !hook.CustomEnemyMove(caster, 0.1) || !hook.OnEnemyAttack(caster, nil, nil, enemies, ctx.verdict, 5.0) {
				t.Fatalf("expected nhnrs channeling Heallarva at 5s")
			}

			// 推进 3s：恢复 3 * 2% * 10000 = 600 HP
			for i := 1; i <= 3; i++ {
				hook.TickEnemies(ctx, 1.0, 5.0+float64(i))
			}
			if math.Abs(larvaLow.hp-4600.0) > 1e-6 {
				t.Fatalf("expected larvaLow healed to 4600, got %.2f", larvaLow.hp)
			}
			if larvaHi.hp != 8000 {
				t.Fatalf("expected larvaHi untouched, got %.2f", larvaHi.hp)
			}

			// 沉默立刻打断施法
			caster.silenceTimer = 3.0
			hook.TickEnemies(ctx, 1.0, 9.0)
			if hook.CustomEnemyMove(caster, 0.1) {
				t.Fatalf("expected silence to interrupt Heallarva")
			}
			if math.Abs(larvaLow.hp-4600.0) > 1e-6 {
				t.Fatalf("expected no further healing after silence, got %.2f", larvaLow.hp)
			}
		})
	}
}

func TestVictoriaCh11_NhstlkBleedNonLethalAndHealCleanse(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	cases := []struct {
		eid     string
		wantDPS float64
	}{
		{victoriaCh11Nhstlk, 100.0},
		{victoriaCh11Nhstlk2, 150.0},
	}

	for _, tc := range cases {
		t.Run(tc.eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			e := &enemy{spec: SpawnSpec{EnemyID: tc.eid, HP: 12000, ATK: 550}, hp: 12000, sim: ctx}
			op := &operator{spec: OperatorSpec{Name: "op", MaxHP: 1000, RES: 0, BlockCnt: 1}, hp: 1000, sim: ctx}
			ops := []*operator{op}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyAttackHit(e, op, ops, ctx.verdict, 1.0)

			// 1s 后掉血 = wantDPS
			hook.TickEnemies(ctx, 1.0, 2.0)
			if math.Abs((1000-op.hp)-tc.wantDPS) > 1e-6 {
				t.Fatalf("expected 1s bleed dmg %.1f, got %.2f", tc.wantDPS, 1000-op.hp)
			}

			// 模拟治疗：回血 50 后立刻解除流血，后续不再掉血
			op.heal(50)
			hpAfterHeal := op.hp
			hook.TickEnemies(ctx, 1.0, 3.0)
			hook.TickEnemies(ctx, 1.0, 4.0)
			if math.Abs(op.hp-hpAfterHeal) > 1e-6 {
				t.Fatalf("expected bleed cleansed on heal, hp changed from %.2f to %.2f", hpAfterHeal, op.hp)
			}

			// 非致命校验：压低 HP 至 20 再挂流血，推进 10s 最低停在 1 HP
			op.hp = 20
			hook.OnEnemyAttackHit(e, op, ops, ctx.verdict, 5.0)
			for i := 1; i <= 10; i++ {
				hook.TickEnemies(ctx, 1.0, 5.0+float64(i))
			}
			if !op.alive() || math.Abs(op.hp-1.0) > 1e-6 {
				t.Fatalf("expected bleed to be non-lethal (stop at 1 HP), got hp=%.2f alive=%v", op.hp, op.alive())
			}
		})
	}
}

func TestVictoriaCh11_NhkodoDevourSatedAndRelease(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Nhkodo, victoriaCh11Nhkodo2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}, onField: map[string]*operator{}}
			op := &operator{
				spec: OperatorSpec{CharID: "char_test_def", Name: "重装", MaxHP: 3000, BlockCnt: 3},
				hp:   2400,
				cell: [2]float64{3, 2},
				sim:  ctx,
			}
			ctx.onField[op.spec.CharID] = op
			e := &enemy{
				spec:      SpawnSpec{EnemyID: eid, Name: eid, HP: 30000, DEF: 0, MoveSpeed: 0.6},
				hp:        30000,
				position:  [2]float64{3.2, 2},
				blockedBy: op,
				sim:       ctx,
			}
			op.blocking = []*enemy{e}
			ops := []*operator{op}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			// 24 帧内（< 25/30 s）尚处于 Attack_A 吞噬前摇，不应提前吞噬，且停步并抑制普攻
			for f := 1; f <= 24; f++ {
				hook.TickEnemies(ctx, gameLogicDT, float64(f)*gameLogicDT)
			}
			if !op.alive() || e.blockedBy != op {
				t.Fatalf("expected operator NOT devoured before 25F windup")
			}
			if !hook.CustomEnemyMove(e, gameLogicDT) {
				t.Fatalf("expected Nhkodo to pause movement during devour windup")
			}
			if !hook.OnEnemyAttack(e, op, ops, enemies, ctx.verdict, 24*gameLogicDT) {
				t.Fatalf("expected normal melee attack suppressed during devour windup")
			}

			// 第 25 帧（25/30 s）到达 OnAttack 触发吞噬并切入饱腹形态
			hook.TickEnemies(ctx, gameLogicDT, 25*gameLogicDT)
			if op.alive() {
				t.Fatalf("expected blocking operator to be devoured at 25F")
			}
			if e.blockedBy != nil {
				t.Fatalf("expected block released after devour")
			}
			_, defDelta, _, _ := hook.EnemyStatDeltas(e)
			if math.Abs(defDelta-700.0) > 1e-6 {
				t.Fatalf("expected sated DEF +700, got %.2f", defDelta)
			}
			if math.Abs(hook.EnemyMoveSpeedMul(e)-0.70) > 1e-6 {
				t.Fatalf("expected sated move speed mul 0.70, got %.3f", hook.EnemyMoveSpeedMul(e))
			}

			// 击倒吞噬者后返还干员
			e.hp = 0
			hook.OnEnemyDeath(e, ctx, nil, 5.0)
			if !op.alive() || math.Abs(op.hp-2400.0) > 1e-6 || op.cell != ([2]float64{3, 2}) {
				t.Fatalf("expected devoured operator returned on kill with HP=2400, got alive=%v hp=%.2f cell=%v", op.alive(), op.hp, op.cell)
			}
		})
	}
}

func TestVictoriaCh11_NhkodoDevourWindupInterruptedByControlOrRetreat(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	t.Run("stun_resets_windup", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}, onField: map[string]*operator{}}
		op := &operator{
			spec: OperatorSpec{CharID: "char_test_def", Name: "重装", MaxHP: 3000, BlockCnt: 3},
			hp:   3000,
			cell: [2]float64{3, 2},
			sim:  ctx,
		}
		ctx.onField[op.spec.CharID] = op
		e := &enemy{
			spec:      SpawnSpec{EnemyID: victoriaCh11Nhkodo2, Name: "吸纳者", HP: 30000},
			hp:        30000,
			position:  [2]float64{3.2, 2},
			blockedBy: op,
			sim:       ctx,
		}
		op.blocking = []*enemy{e}
		ops, enemies := []*operator{op}, []*enemy{e}
		ctx.ops, ctx.enemies = &ops, &enemies

		hook.OnBattleStart(ctx, nil)
		// 推进 15 帧后眩晕打断
		for f := 1; f <= 15; f++ {
			hook.TickEnemies(ctx, gameLogicDT, float64(f)*gameLogicDT)
		}
		e.stunTimer = 0.5
		hook.TickEnemies(ctx, gameLogicDT, 16*gameLogicDT)
		e.stunTimer = 0

		// 解除眩晕后需重新完整读条 25 帧：24 帧时不应吞噬，第 25 帧吞噬
		for f := 1; f <= 24; f++ {
			hook.TickEnemies(ctx, gameLogicDT, (16+float64(f))*gameLogicDT)
		}
		if !op.alive() {
			t.Fatalf("expected stun to reset devour windup (should not devour after 24 fresh frames)")
		}
		hook.TickEnemies(ctx, gameLogicDT, 41*gameLogicDT)
		if op.alive() {
			t.Fatalf("expected devour to complete after 25 fresh frames post-stun")
		}
	})

	t.Run("retreat_cancels_windup", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}, onField: map[string]*operator{}}
		op := &operator{
			spec: OperatorSpec{CharID: "char_test_def", Name: "重装", MaxHP: 3000, BlockCnt: 3},
			hp:   3000,
			cell: [2]float64{3, 2},
			sim:  ctx,
		}
		ctx.onField[op.spec.CharID] = op
		e := &enemy{
			spec:      SpawnSpec{EnemyID: victoriaCh11Nhkodo, Name: "吞噬者", HP: 30000},
			hp:        30000,
			position:  [2]float64{3.2, 2},
			blockedBy: op,
			sim:       ctx,
		}
		op.blocking = []*enemy{e}
		ops, enemies := []*operator{op}, []*enemy{e}
		ctx.ops, ctx.enemies = &ops, &enemies

		hook.OnBattleStart(ctx, nil)
		for f := 1; f <= 20; f++ {
			hook.TickEnemies(ctx, gameLogicDT, float64(f)*gameLogicDT)
		}
		releaseEnemyBlock(e)
		op.retreat()
		hook.TickEnemies(ctx, gameLogicDT, 21*gameLogicDT)
		_, defDelta, _, _ := hook.EnemyStatDeltas(e)
		if defDelta != 0 || hook.CustomEnemyMove(e, gameLogicDT) {
			t.Fatalf("expected retreat to cancel devour without sating enemy (defDelta=%.1f)", defDelta)
		}
	})
}

func TestVictoriaCh11_NhtankMeleeRangedAndPollutedAtk(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Nhtank, victoriaCh11Nhtank2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			lowOp := &operator{spec: OperatorSpec{Name: "low", MaxHP: 5000, DEF: 0, BlockCnt: 2}, hp: 5000, cell: [2]float64{3, 2}, sim: ctx}
			hiOp := &operator{spec: OperatorSpec{Name: "hi", MaxHP: 5000, DEF: 0, BlockCnt: 0}, hp: 5000, cell: [2]float64{3, 3}, sim: ctx}
			e := &enemy{spec: SpawnSpec{EnemyID: eid, Name: eid, HP: 12000, ATK: 750, AttackRange: 2.2}, hp: 12000, position: [2]float64{2, 2}, sim: ctx}
			ops := []*operator{lowOp, hiOp}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)

			// 未阻挡时只攻击低地单位，不攻击高台
			if !hook.EnemyCanTargetOperator(e, lowOp) || hook.EnemyCanTargetOperator(e, hiOp) {
				t.Fatalf("expected unblocked nhtank to target lowground only")
			}
			if math.Abs(hook.EnemyDamageScaleToTarget(e, lowOp)-1.0) > 1e-6 {
				t.Fatalf("expected unblocked dmg scale 1.0")
			}

			// 被阻挡时近战倍率 2.0
			e.blockedBy = lowOp
			if math.Abs(hook.EnemyDamageScaleToTarget(e, lowOp)-2.0) > 1e-6 {
				t.Fatalf("expected blocked melee dmg scale 2.0, got %.2f", hook.EnemyDamageScaleToTarget(e, lowOp))
			}

			// 前 2 次普攻攒满 SP=2（不拦普攻）
			if hook.OnEnemyAttack(e, lowOp, ops, enemies, ctx.verdict, 1.0) {
				t.Fatalf("expected 1st attack to be normal")
			}
			if hook.OnEnemyAttack(e, lowOp, ops, enemies, ctx.verdict, 2.0) {
				t.Fatalf("expected 2nd attack to be normal")
			}

			// 第 3 次攻击触发秽蚀轰击：100% ATK 物理伤害 + 生成 r=1.7, 10s 污染区
			hpBefore := lowOp.hp
			if !hook.OnEnemyAttack(e, lowOp, ops, enemies, ctx.verdict, 3.0) {
				t.Fatalf("expected 3rd attack to trigger PollutedRangedAtk")
			}
			tickEnemyShots(t, ctx, ops, enemies, .25, 3.25, ctx.verdict)
			if math.Abs((hpBefore-lowOp.hp)-750.0) > 1e-6 {
				t.Fatalf("expected PollutedRangedAtk 100%% ATK (750) physical dmg, got %.2f", hpBefore-lowOp.hp)
			}

			// 推进 1s：lowOp（距离 0 <= 1.7）受 50 真伤，hiOp（距离 1 <= 1.7）受 25 真伤
			lowBeforeZone := lowOp.hp
			hiBeforeZone := hiOp.hp
			hook.TickEnemies(ctx, 1.0, 4.0)
			if math.Abs((lowBeforeZone-lowOp.hp)-50.0) > 1e-6 || math.Abs((hiBeforeZone-hiOp.hp)-25.0) > 1e-6 {
				t.Fatalf("expected polluted zone 50/25 true dmg, got low=%.2f hi=%.2f", lowBeforeZone-lowOp.hp, hiBeforeZone-hiOp.hp)
			}
		})
	}
}

func TestVictoriaCh11_StmgunCannon(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Stmgun, victoriaCh11Stmgun2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			tank := &operator{spec: OperatorSpec{Name: "tank", MaxHP: 4000, RES: 0, BlockCnt: 3}, hp: 4000, cell: [2]float64{3, 2}, slot: 1, sim: ctx}
			ally := &operator{spec: OperatorSpec{Name: "ally", MaxHP: 2000, RES: 0, BlockCnt: 1}, hp: 2000, cell: [2]float64{3, 3}, slot: 2, sim: ctx}
			far := &operator{spec: OperatorSpec{Name: "far", MaxHP: 5000, RES: 0, BlockCnt: 3}, hp: 5000, cell: [2]float64{8, 8}, slot: 3, sim: ctx}
			e := &enemy{spec: SpawnSpec{EnemyID: eid, Name: eid, HP: 15000, ATK: 600, AttackRange: 3.0}, hp: 15000, position: [2]float64{1, 2}, sim: ctx}
			ops := []*operator{tank, ally, far}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyInit(e)

			// 10s 初动触发轰炸，锁定 3.0 范围内最大生命最高的 tank（far 超距不选）
			hook.TickEnemies(ctx, 10.0, 10.0)
			if !hook.CustomEnemyMove(e, 0.1) || !e.spec.Immunities["stunImmune"] || !e.spec.Immunities["unbalancedImmune"] {
				t.Fatalf("expected stmgun channeling Cannon with temporary immunities at t=10s")
			}

			// 推进 6s（12 个 0.5s 步长），共命中 10 次 × 55% * 600 = 3300 总法伤落在 tank+ally 上
			for i := 1; i <= 12; i++ {
				hook.TickEnemies(ctx, 0.5, 10.0+0.5*float64(i))
			}
			totalDealt := (4000 - tank.hp) + (2000 - ally.hp)
			if math.Abs(totalDealt-3300.0) > 1e-6 {
				t.Fatalf("expected 10 hits * 330 = 3300 total Arts dmg, got %.2f (tank=%.1f ally=%.1f)", totalDealt, 4000-tank.hp, 2000-ally.hp)
			}
			if far.hp != 5000 {
				t.Fatalf("expected far op untouched, got hp=%.2f", far.hp)
			}
			if hook.CustomEnemyMove(e, 0.1) || e.spec.Immunities["stunImmune"] {
				t.Fatalf("expected stmgun Cannon ended and temp immunities restored after 6s")
			}
		})
	}
}

func TestVictoriaCh11_StmramRage(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	for _, eid := range []string{victoriaCh11Stmram, victoriaCh11Stmram2} {
		t.Run(eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			e := &enemy{spec: SpawnSpec{EnemyID: eid, Name: eid, HP: 10000, MoveSpeed: 0.7}, hp: 6000, stunTimer: 3.0, sim: ctx}
			enemies := []*enemy{e}
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			if hook.EnemyMoveSpeedMul(e) != 1.0 || hook.EnemyAspdDelta(e) != 0 {
				t.Fatalf("expected no rage above 50%% HP")
			}

			// 血量降至 4999 (< 50%) 触发永久狂暴
			e.hp = 4999
			hook.OnEnemyDamagedTyped(e, 1001, "PHYSICAL", nil, 2.0)

			if math.Abs(hook.EnemyMoveSpeedMul(e)-2.0) > 1e-6 {
				t.Fatalf("expected Rage move speed mul 2.0, got %.2f", hook.EnemyMoveSpeedMul(e))
			}
			if math.Abs(hook.EnemyAspdDelta(e)-100.0) > 1e-6 {
				t.Fatalf("expected Rage ASPD +100, got %.2f", hook.EnemyAspdDelta(e))
			}
			if !e.spec.Immunities["stunImmune"] || !e.spec.Immunities["frozenImmune"] ||
				!e.spec.Immunities["levitateImmune"] || !e.spec.Immunities["sleepImmune"] {
				t.Fatalf("expected Rage control immunities granted, got %+v", e.spec.Immunities)
			}
			if e.stunTimer != 0 {
				t.Fatalf("expected active stun cleared on Rage, got %.2f", e.stunTimer)
			}
		})
	}
}

func TestVictoriaCh11_DwlockNormalAndDeathEye(t *testing.T) {
	hook := victoriaCh11BattleHook{}

	cases := []struct {
		eid       string
		atk       float64
		wantRatio float64
	}{
		{victoriaCh11Dwlock, 400, 2.2},
		{victoriaCh11Dwlock2, 400, 2.0},
	}

	for _, tc := range cases {
		t.Run(tc.eid, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			centerOp := &operator{spec: OperatorSpec{Name: "center", MaxHP: 5000, RES: 0, BlockCnt: 1}, hp: 5000, cell: [2]float64{2, 2}, slot: 1, sim: ctx}
			adjOp := &operator{spec: OperatorSpec{Name: "adj", MaxHP: 5000, RES: 0, BlockCnt: 1}, hp: 5000, cell: [2]float64{3, 2}, slot: 2, sim: ctx}
			diagOp := &operator{spec: OperatorSpec{Name: "diag", MaxHP: 5000, RES: 0, BlockCnt: 1}, hp: 5000, cell: [2]float64{3, 3}, slot: 3, sim: ctx}
			e := &enemy{spec: SpawnSpec{EnemyID: tc.eid, Name: tc.eid, HP: 12000, ATK: tc.atk, AttackRange: 2.5}, hp: 12000, position: [2]float64{1, 2}, sim: ctx}
			ops := []*operator{centerOp, adjOp, diagOp}
			enemies := []*enemy{e}
			ctx.ops = &ops
			ctx.enemies = &enemies

			hook.OnBattleStart(ctx, nil)
			hook.OnEnemyInit(e)

			// 普攻附加 25% ATK 凋亡损伤
			hook.OnEnemyAttackHit(e, centerOp, ops, ctx.verdict, 1.0)
			if centerOp.element == nil || math.Abs((defaultMaxEP-centerOp.element.ep[elemDark])-tc.atk*0.25) > 1e-6 {
				t.Fatalf("expected 25%% ATK necrosis injury on normal hit")
			}

			// 10s 初动触发死亡之眼
			hook.TickEnemies(ctx, 10.0, 10.0)
			if !hook.CustomEnemyMove(e, 0.1) {
				t.Fatalf("expected dwlock channeling DeathEye at t=10s")
			}

			// 施法期间持有沉默反制：挂沉默不打断
			e.silenceTimer = 5.0
			for i := 1; i <= 8; i++ {
				hook.TickEnemies(ctx, 1.0, 10.0+float64(i))
			}

			// 8s 每秒 40% ATK = 160 * 8 = 1280 法伤
			if math.Abs((5000-centerOp.hp)-1280.0) > 1e-6 {
				t.Fatalf("expected 8*40%% ATK = 1280 Arts dmg during DeathEye, got %.2f", 5000-centerOp.hp)
			}
			// 施法完成：centerOp 与十字相邻 adjOp 均获得 wantRatio * ATK 凋亡损伤，对角 diagOp 不受波及
			wantAdjEP := tc.atk * tc.wantRatio
			if adjOp.element == nil || math.Abs((defaultMaxEP-adjOp.element.ep[elemDark])-wantAdjEP) > 1e-6 {
				got := 0.0
				if adjOp.element != nil {
					got = defaultMaxEP - adjOp.element.ep[elemDark]
				}
				t.Fatalf("expected adjOp necrosis %.1f, got %.2f", wantAdjEP, got)
			}
			if diagOp.element != nil && (defaultMaxEP-diagOp.element.ep[elemDark]) > 0 {
				t.Fatalf("expected diagOp outside cross unaffected, got %.2f", defaultMaxEP-diagOp.element.ep[elemDark])
			}
		})
	}
}

func TestVictoriaCh11_Stmkgt2RebornZantetsukenAndHeroBomb(t *testing.T) {
	hook := victoriaCh11BattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	op := &operator{spec: OperatorSpec{Name: "guard", MaxHP: 20000, DEF: 0, RES: 0, BlockCnt: 2}, hp: 20000, cell: [2]float64{2, 2}, slot: 1, sim: ctx}
	e := &enemy{
		spec:     SpawnSpec{EnemyID: victoriaCh11Stmkgt2, Name: "蒸汽骑士S", HP: 60000, ATK: 1600, DEF: 2000, RES: 40, MoveSpeed: 0.5},
		hp:       60000,
		position: [2]float64{2, 2},
		sim:      ctx,
	}
	ops := []*operator{op}
	enemies := []*enemy{e}
	ctx.ops = &ops
	ctx.enemies = &enemies

	hook.OnBattleStart(ctx, nil)
	hook.OnEnemyInit(e)

	// P1 入场立刻进入 8s 重生（无敌、停止移动）
	if !e.invincible || !hook.CustomEnemyMove(e, 0.1) {
		t.Fatalf("expected stmkgt2 to immediately enter 8s Reborn on init")
	}

	// 推进 8s 进入 P2（0s 无敌，DEF -1400, RES -40, ASPD +200, MoveSpeed ×1.3）
	for i := 1; i <= 8; i++ {
		now = float64(i)
		hook.TickEnemies(ctx, 1.0, now)
	}
	if e.invincible || math.Abs(e.hp-60000.0) > 1e-6 {
		t.Fatalf("expected stmkgt2 P2 after 8s reborn with 0s invincible and full HP, got inv=%v hp=%.1f", e.invincible, e.hp)
	}
	_, defDelta, resDelta, _ := hook.EnemyStatDeltas(e)
	if math.Abs(defDelta-(-1400.0)) > 1e-6 || math.Abs(resDelta-(-40.0)) > 1e-6 {
		t.Fatalf("expected P2 DEF-1400 RES-40, got def=%.1f res=%.1f", defDelta, resDelta)
	}
	if math.Abs(hook.EnemyAspdDelta(e)-200.0) > 1e-6 || math.Abs(hook.EnemyMoveSpeedMul(e)-1.30) > 1e-6 {
		t.Fatalf("expected P2 ASPD+200 MoveSpeed*1.3, got aspd=%.1f ms=%.2f", hook.EnemyAspdDelta(e), hook.EnemyMoveSpeedMul(e))
	}

	// 怒守 (Zantetsuken, spCost=3)：第 3 次攻击进入 8s 技能态
	if hook.OnEnemyAttack(e, op, ops, enemies, ctx.verdict, 9.0) {
		t.Fatalf("expected 1st attack normal")
	}
	if hook.OnEnemyAttack(e, op, ops, enemies, ctx.verdict, 10.0) {
		t.Fatalf("expected 2nd attack normal")
	}
	if !hook.OnEnemyAttack(e, op, ops, enemies, ctx.verdict, 11.0) {
		t.Fatalf("expected 3rd attack to trigger Zantetsuken")
	}

	// 在怒守施法期间把血量压至 50% (30000)，「誓死」应延迟到怒守结束再释放
	e.hp = 30000
	hook.OnEnemyDamagedTyped(e, 30000, "TRUE", op, 12.0)
	if e.spec.IsFlying {
		t.Fatalf("expected HeroBomb[failure] delayed while Zantetsuken is active")
	}

	// 推进 6.5s：怒守斩击 3 * 120% * 1600 = 5760 物理伤害
	hpBeforeZan := op.hp
	hook.TickEnemies(ctx, 6.5, 17.5)
	if math.Abs((hpBeforeZan-op.hp)-5760.0) > 1e-6 {
		t.Fatalf("expected Zantetsuken 3*120%% ATK = 5760 dmg, got %.2f", hpBeforeZan-op.hp)
	}

	// 再推进 1.5s（满 8s）：怒守结束并立刻触发积压的 HeroBomb[failure]（升空无敌瞄准 8s）
	hook.TickEnemies(ctx, 1.5, 19.0)
	if !e.invincible || !e.spec.IsFlying {
		t.Fatalf("expected delayed HeroBomb[failure] to ascend after Zantetsuken ends")
	}

	// 8s 瞄准完成
	hook.TickEnemies(ctx, 8.0, 27.0)
	// 随后 5.5s 内每 0.5s 轰炸 1 次（最多 8 次 × 20% * 1600 = 2560 法伤）
	hpBeforeBomb := op.hp
	for i := 1; i <= 11; i++ {
		hook.TickEnemies(ctx, 0.5, 27.0+0.5*float64(i))
	}
	if math.Abs((hpBeforeBomb-op.hp)-2560.0) > 1e-6 {
		t.Fatalf("expected HeroBomb[failure] 8*20%% ATK = 2560 Arts dmg, got %.2f", hpBeforeBomb-op.hp)
	}
	if e.invincible || e.spec.IsFlying {
		t.Fatalf("expected stmkgt2 landed and vulnerable after HeroBomb[failure]")
	}
}
