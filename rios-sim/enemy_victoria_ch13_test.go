package main

import (
	"math"
	"testing"
)

func TestVictoriaCh13_DfelloDamageUpVampireAndSeedSummon(t *testing.T) {
	hook := victoriaCh13BattleHook{}
	genericHook := genericEnemyMechBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	dfello := &enemy{
		spec: SpawnSpec{
			EnemyID:          victoriaCh13Dfello,
			Name:             "新生血裔",
			HP:               4000,
			ATK:              100,
			DEF:              200,
			RES:              20,
			DamageType:       "ARTS",
			VampireHealScale: 2.2,
		},
		hp:       2000,
		position: [2]float64{2.0, 0.0},
		sim:      ctx,
	}
	other1 := &enemy{spec: SpawnSpec{EnemyID: "enemy_dummy_1", HP: 1000}, hp: 1000, sim: ctx}
	other2 := &enemy{spec: SpawnSpec{EnemyID: "enemy_dummy_2", HP: 1000}, hp: 1000, sim: ctx}
	enemies := []*enemy{dfello, other1, other2}
	ctx.enemies = &enemies
	hook.OnEnemyInit(dfello)

	op := &operator{
		spec: OperatorSpec{Name: "重装", MaxHP: 3000, DEF: 0, RES: 0},
		hp:   3000,
		cell: [2]float64{2.0, 0.0},
		sim:  ctx,
	}
	ops := []*operator{op}
	ctx.ops = &ops

	// 阻挡 0 个敌人 -> 1.0x (ATK=100)
	if got := hook.EnemyDamageScaleToTarget(dfello, op); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("expected 1.0x when op blocks 0 enemies, got %v", got)
	}
	// 阻挡 3 个敌人 -> 通过 EnemyStatDeltas 提升至 100 * (1.0 + 0.2*3) = 160（且不重复乘算）
	op.blocking = []*enemy{dfello, other1, other2}
	dfello.blockedBy = op
	if got := dfello.atk(); math.Abs(got-160.0) > 1e-6 {
		t.Fatalf("expected dfello ATK 160 when op blocks 3 enemies, got %v", got)
	}
	if got := hook.EnemyDamageScaleToTarget(dfello, op); math.Abs(got-1.0) > 1e-6 {
		t.Fatalf("expected 1.0x scale when blocked (already applied in EnemyStatDeltas), got %v", got)
	}

	// OnEnemyAttack 不拦截新生血裔普攻，保持与 generic vampire 钩子兼容
	if hook.OnEnemyAttack(dfello, op, ops, enemies, ctx.verdict, 1.0) {
		t.Fatalf("expected victoriaCh13BattleHook.OnEnemyAttack to return false for dfello so generic vampire hook runs")
	}
	if !genericHook.OnEnemyAttack(dfello, op, ops, enemies, ctx.verdict, 1.0) {
		t.Fatalf("expected generic vampire hook to handle dfello attack")
	}
	// 100 * 1.6 = 160 法伤 -> 吸血 160 * 2.2 = 352 -> hp = 2352
	if math.Abs(op.hp-(3000-160)) > 1e-6 {
		t.Fatalf("expected op hp 2840 after 1.6x arts hit, got %v", op.hp)
	}
	if math.Abs(dfello.hp-(2000+160*2.2)) > 1e-6 {
		t.Fatalf("expected dfello vampire heal to 2352, got %v", dfello.hp)
	}

	// 死亡召唤 1 个血珀
	dfello.hp = 0
	hook.OnEnemyDeath(dfello, ctx, nil, 2.0)
	seedCnt := 0
	for _, e := range *ctx.enemies {
		if e.spec.EnemyID == victoriaCh13Dseed && e.alive() {
			seedCnt++
		}
	}
	if seedCnt != 1 {
		t.Fatalf("expected 1 dseed summoned on dfello death, got %d", seedCnt)
	}
}

func TestVictoriaCh13_DthrowDelayedBombAndSummon(t *testing.T) {
	cases := []struct {
		id         string
		atk        float64
		wantSummon string
	}{
		{victoriaCh13Dthrow, 450, victoriaCh13Dzoms},
		{victoriaCh13Dthrow2, 550, victoriaCh13Dzoms2},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 6000, ATK: tc.atk, DamageType: "PHYSICAL"},
				hp:       6000,
				position: [2]float64{3.0, 0.0},
				sim:      ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			opIn := &operator{spec: OperatorSpec{Name: "近卫", MaxHP: 3000}, hp: 3000, cell: [2]float64{1.0, 0.0}, sim: ctx}
			opSplash := &operator{spec: OperatorSpec{Name: "狙击", MaxHP: 2000}, hp: 2000, cell: [2]float64{2.0, 0.0}, sim: ctx} // 距 opIn 1.0 <= 1.1
			opOut := &operator{spec: OperatorSpec{Name: "医疗", MaxHP: 2000}, hp: 2000, cell: [2]float64{4.0, 0.0}, sim: ctx}    // 距 opIn 3.0 > 1.1
			ops := []*operator{opIn, opSplash, opOut}
			ctx.ops = &ops

			// 发射高爆弹：立即不造成伤害
			if !hook.OnEnemyAttack(e, opIn, ops, enemies, ctx.verdict, 1.0) {
				t.Fatalf("expected dthrow OnEnemyAttack to queue delayed bomb")
			}
			if opIn.hp != 3000 || opSplash.hp != 2000 {
				t.Fatalf("expected zero immediate damage before 4s fuse")
			}

			// Two tiles at 8 tiles/s, then the four-second fuse starts.
			tickEnemyShots(t, ctx, ops, enemies, .25, 1.25, ctx.verdict)
			hook.TickEnemies(ctx, 3.5, 4.75)
			if opIn.hp != 3000 {
				t.Fatalf("expected bomb not yet exploded at 3.5s")
			}
			// 再推进 0.5s（共 4.0s）引爆：r=1.1 内造成 100% ATK 物理伤害
			hook.TickEnemies(ctx, 0.5, 5.25)
			if math.Abs(opIn.hp-(3000-tc.atk)) > 1e-6 || math.Abs(opSplash.hp-(2000-tc.atk)) > 1e-6 {
				t.Fatalf("expected %.0f splash physical damage within r=1.1, got opIn=%v opSplash=%v", tc.atk, opIn.hp, opSplash.hp)
			}
			if opOut.hp != 2000 {
				t.Fatalf("expected opOut outside r=1.1 untouched, got %v", opOut.hp)
			}

			// 死亡 1s 后召唤大君之触 / 仁慈之触
			e.hp = 0
			hook.OnEnemyDeath(e, ctx, nil, 6.0)
			hook.TickEnemies(ctx, 0.5, 6.5)
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == tc.wantSummon {
					t.Fatalf("expected summon delayed by 1s, not spawned at 0.5s")
				}
			}
			hook.TickEnemies(ctx, 0.5, 7.0)
			found := false
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == tc.wantSummon && cand.alive() {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected %s summoned 1s after %s death", tc.wantSummon, tc.id)
			}
		})
	}
}

func TestVictoriaCh13_DfatStunAttackAndSummon(t *testing.T) {
	cases := []struct {
		id         string
		atk        float64
		wantSummon string
	}{
		{victoriaCh13Dfat, 1200, victoriaCh13Dzomg},
		{victoriaCh13Dfat2, 1500, victoriaCh13Dzomg2},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 25000, ATK: tc.atk, DamageType: "PHYSICAL"},
				hp:       25000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			opNear := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 5000}, hp: 5000, cell: [2]float64{2.0, 0.0}, sim: ctx}
			opAdj := &operator{spec: OperatorSpec{Name: "近卫", MaxHP: 4000}, hp: 4000, cell: [2]float64{3.0, 0.0}, sim: ctx} // dist 1.0
			opFar := &operator{spec: OperatorSpec{Name: "狙击", MaxHP: 3000}, hp: 3000, cell: [2]float64{4.0, 0.0}, sim: ctx} // dist 2.0
			ops := []*operator{opNear, opAdj, opFar}
			ctx.ops = &ops

			// 前 3 次普攻积攒 SP=3
			for i := 0; i < 3; i++ {
				if hook.OnEnemyAttack(e, opNear, ops, enemies, ctx.verdict, float64(i+1)) {
					t.Fatalf("expected normal attack on hit %d", i+1)
				}
			}
			// 第 4 次触发 StunAttack：r=1.0 内所有我方单位受 100% ATK 物理伤害 + 4s 晕眩
			if !hook.OnEnemyAttack(e, opNear, ops, enemies, ctx.verdict, 4.0) {
				t.Fatalf("expected StunAttack override on 4th attack")
			}
			if math.Abs(opNear.hp-(5000-tc.atk)) > 1e-6 || math.Abs(opAdj.hp-(4000-tc.atk)) > 1e-6 {
				t.Fatalf("expected %.0f damage within r=1.0, got opNear=%v opAdj=%v", tc.atk, opNear.hp, opAdj.hp)
			}
			if opNear.stunTimer < 3.99 || opAdj.stunTimer < 3.99 {
				t.Fatalf("expected 4s stun on ops within r=1.0, got near=%v adj=%v", opNear.stunTimer, opAdj.stunTimer)
			}
			if opFar.hp != 3000 || opFar.stunTimer > 0 {
				t.Fatalf("expected opFar outside r=1.0 untouched")
			}

			// 死亡立即召唤大君之赐 / 慷慨之赐
			e.hp = 0
			hook.OnEnemyDeath(e, ctx, nil, 5.0)
			found := false
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == tc.wantSummon && cand.alive() {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected %s summoned on %s death", tc.wantSummon, tc.id)
			}
		})
	}
}

func TestVictoriaCh13_SpnshdAspdSlowBmbcarBindAndSeeds(t *testing.T) {
	for _, id := range []string{victoriaCh13Spnshd, victoriaCh13Spnshd2} {
		t.Run(id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			shd := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 12000, ATK: 900, DEF: 1200},
				hp:       12000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			bmb := &enemy{
				spec:     SpawnSpec{EnemyID: victoriaCh13Bmbcar1, Name: "反巫术变位炸弹", HP: 10000, ATK: 500},
				hp:       10000,
				position: [2]float64{2.8, 0.0}, // dist 0.8 <= 1.0
				sim:      ctx,
			}
			enemies := []*enemy{shd, bmb}
			ctx.enemies = &enemies
			hook.OnEnemyInit(shd)
			hook.OnEnemyInit(bmb)

			cs := ensureVictoriaCh13Ctx(ctx)
			getOrInitVictoriaCh13State(cs, bmb).BmbSP = 5.0

			// r=1.0 内束缚反巫术变位炸弹
			if !hook.CustomEnemyMove(bmb, 0.1) {
				t.Fatalf("expected bmbcar1 bound within r=1.0 of %s", id)
			}
			// 移出 r=1.0 解除束缚
			bmb.position = [2]float64{4.0, 0.0}
			if hook.CustomEnemyMove(bmb, 0.1) {
				t.Fatalf("expected bmbcar1 unbound outside r=1.0 of %s", id)
			}

			// 受我方攻击后令攻击者 5s 内 -40 ASPD（重复时不叠加、不重置时间）
			op := &operator{spec: OperatorSpec{Name: "快狙", MaxHP: 2000}, hp: 2000, sim: ctx}
			hook.OnEnemyDamagedTyped(shd, 500, "PHYSICAL", op, 1.0)
			if got := hook.OperatorAspdDelta(op); got != -40.0 {
				t.Fatalf("expected -40 ASPD slow, got %v", got)
			}
			hook.TickEnemies(ctx, 3.0, 4.0)
			// 3s 后再次命中不重置持续时间（剩余仍为 2s）
			hook.OnEnemyDamagedTyped(shd, 500, "PHYSICAL", op, 4.0)
			if got := hook.OperatorAspdDelta(op); got != -40.0 {
				t.Fatalf("expected non-stacking -40 ASPD slow, got %v", got)
			}
			hook.TickEnemies(ctx, 2.1, 6.1)
			if got := hook.OperatorAspdDelta(op); got != 0 {
				t.Fatalf("expected ASPD slow expired after 5s without refresh, got %v", got)
			}

			// 死亡召唤 2 个血珀
			shd.hp = 0
			hook.OnEnemyDeath(shd, ctx, nil, 7.0)
			seedCnt := 0
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == victoriaCh13Dseed && cand.alive() {
					seedCnt++
				}
			}
			if seedCnt != 2 {
				t.Fatalf("expected 2 dseeds summoned on %s death, got %d", id, seedCnt)
			}
		})
	}
}

func TestVictoriaCh13_SpnaxeRangedScaleFrenzyStacksAndSeeds(t *testing.T) {
	for _, id := range []string{victoriaCh13Spnaxe, victoriaCh13Spnaxe2} {
		t.Run(id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			axe := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 20000, ATK: 1000, DEF: 900},
				hp:       10000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			nearEnemy := &enemy{spec: SpawnSpec{EnemyID: "enemy_dummy", HP: 1000}, hp: 0, position: [2]float64{2.5, 0.0}, sim: ctx}
			seed := &enemy{spec: SpawnSpec{EnemyID: victoriaCh13Dseed, HP: 3000}, hp: 0, position: [2]float64{2.2, 0.0}, sim: ctx}
			sub := &enemy{spec: SpawnSpec{EnemyID: victoriaCh13Bmbcar2, HP: 10000}, hp: 0, position: [2]float64{2.2, 0.0}, sim: ctx}
			farEnemy := &enemy{spec: SpawnSpec{EnemyID: "enemy_far", HP: 1000}, hp: 0, position: [2]float64{5.0, 0.0}, sim: ctx}
			enemies := []*enemy{axe, nearEnemy, seed, sub, farEnemy}
			ctx.enemies = &enemies
			hook.OnEnemyInit(axe)

			op := &operator{spec: OperatorSpec{Name: "先锋", MaxHP: 2000}, hp: 2000, cell: [2]float64{2.5, 0.0}, sim: ctx}

			// 未阻挡 0.5x，被阻挡 1.0x
			if got := hook.EnemyDamageScaleToTarget(axe, op); math.Abs(got-0.5) > 1e-6 {
				t.Fatalf("expected 0.5x when unblocked, got %v", got)
			}
			axe.blockedBy = op
			if got := hook.EnemyDamageScaleToTarget(axe, op); math.Abs(got-1.0) > 1e-6 {
				t.Fatalf("expected 1.0x when blocked, got %v", got)
			}

			// 附近普通敌人死亡 -> 回复 15% 最大生命值 (+3000) + 1 层 +10% ATK
			hook.OnEnemyDeath(nearEnemy, ctx, nil, 1.0)
			if math.Abs(axe.hp-13000) > 1e-6 {
				t.Fatalf("expected +15%% max HP heal to 13000, got %v", axe.hp)
			}
			atkDelta, _, _, _ := hook.EnemyStatDeltas(axe)
			if math.Abs(atkDelta-100.0) > 1e-6 {
				t.Fatalf("expected +100 ATK (+10%%) after 1 stack, got %v", atkDelta)
			}

			// 血珀、炸弹副体、远处敌人死亡不触发叠层
			hook.OnEnemyDeath(seed, ctx, nil, 1.5)
			hook.OnEnemyDeath(sub, ctx, nil, 1.6)
			hook.OnEnemyDeath(farEnemy, ctx, nil, 1.7)
			atkDelta, _, _, _ = hook.EnemyStatDeltas(axe)
			if math.Abs(atkDelta-100.0) > 1e-6 {
				t.Fatalf("expected no extra stack from dseed/bmbcar2/far enemy, got %v", atkDelta)
			}

			// 附近干员退场触发叠层，且上限为 15 层
			for i := 0; i < 20; i++ {
				hook.OnOperatorExit(op, "retreat", ctx, float64(2+i))
			}
			atkDelta, _, _, _ = hook.EnemyStatDeltas(axe)
			if math.Abs(atkDelta-1500.0) > 1e-6 {
				t.Fatalf("expected ATK bonus capped at 15 stacks (+1500), got %v", atkDelta)
			}

			// 死亡召唤 2 个血珀
			axe.hp = 0
			hook.OnEnemyDeath(axe, ctx, nil, 30.0)
			seedCnt := 0
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == victoriaCh13Dseed && cand.alive() {
					seedCnt++
				}
			}
			if seedCnt != 2 {
				t.Fatalf("expected 2 dseeds summoned on %s death, got %d", id, seedCnt)
			}
		})
	}
}

func TestVictoriaCh13_SpnwizRebornDriftAndAltarPulseRevive(t *testing.T) {
	for _, id := range []string{victoriaCh13Spnwiz, victoriaCh13Spnwiz2} {
		t.Run(id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)
			altar := victoriaCh13AddAltar(ctx, [2]int{5, 0})

			wiz := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 5000, ATK: 350},
				hp:       5000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			enemies := []*enemy{wiz}
			ctx.enemies = &enemies
			hook.OnEnemyInit(wiz)
			op := &operator{spec: OperatorSpec{Name: "近卫", MaxHP: 2000}, hp: 2000, sim: ctx}

			// 存在唤血祭坛时致命伤被拦截 -> 2s 重生
			if d := hook.FilterEnemyDamage(wiz, 6000, op); d != 0 {
				t.Fatalf("expected lethal damage intercepted with active altar, got %v", d)
			}
			if !wiz.invincible || !hook.CustomEnemyMove(wiz, 0.1) || hook.EnemyCanTargetOperator(wiz, op) {
				t.Fatalf("expected invincible/immobile/disarmed during 2s reborn")
			}

			// 2s 后进入漂流形态（满血、无敌、不可阻挡、不攻击）
			hook.TickEnemies(ctx, 2.0, 2.0)
			if !wiz.invincible || !wiz.spec.Unblockable || wiz.hp != 5000 || hook.EnemyCanTargetOperator(wiz, op) {
				t.Fatalf("expected drifting form invincible/unblockable/fullHP/disarmed, got inv=%v unblk=%v hp=%v", wiz.invincible, wiz.spec.Unblockable, wiz.hp)
			}

			// 祭坛 20s 脉冲波触发主动重生回归术师形态
			hook.TickEnemies(ctx, 18.0, 20.0)
			if wiz.invincible || wiz.spec.Unblockable || hook.CustomEnemyMove(wiz, 0.1) || !hook.EnemyCanTargetOperator(wiz, op) {
				t.Fatalf("expected caster form restored after altar pulse")
			}

			// 再次击倒进入漂流形态，若摧毁全部祭坛则漂流形态立即退场
			hook.FilterEnemyDamage(wiz, 6000, op)
			hook.TickEnemies(ctx, 2.0, 22.0)
			victoriaCh13DestroyAltar(ctx, altar)
			hook.TickEnemies(ctx, 0.1, 22.1)
			if wiz.alive() {
				t.Fatalf("expected drifting %s to vanish when no active altar remains", id)
			}
		})
	}
}

func TestVictoriaCh13_DcolleCollectPulseReleaseAndDeathDrop(t *testing.T) {
	for _, id := range []string{victoriaCh13Dcolle, victoriaCh13Dcolle2} {
		t.Run(id, func(t *testing.T) {
			hook := victoriaCh13BattleHook{}
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)
			altar := victoriaCh13AddAltar(ctx, [2]int{6, 0})

			col := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 10000, ATK: 100},
				hp:       10000,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			enemies := []*enemy{col}
			// 放置 6 个半径 0.5 内的血珀（最多吸收 5 个）
			for i := 0; i < 6; i++ {
				enemies = append(enemies, &enemy{
					spec:     SpawnSpec{EnemyID: victoriaCh13Dseed, Name: "血珀", HP: 3000},
					hp:       3000,
					position: [2]float64{2.2, 0.0},
					sim:      ctx,
				})
			}
			ctx.enemies = &enemies
			hook.OnEnemyInit(col)

			op := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 3000}, hp: 3000, sim: ctx}
			if !col.spec.Unblockable || hook.EnemyCanTargetOperator(col, op) {
				t.Fatalf("expected %s unblockable and non-attacking", id)
			}

			hook.TickEnemies(ctx, 0.1, 0.1)
			cs := ensureVictoriaCh13Ctx(ctx)
			st := getOrInitVictoriaCh13State(cs, col)
			if st.CollectedSeeds != 5 {
				t.Fatalf("expected 5 seeds collected (cap=5), got %d", st.CollectedSeeds)
			}
			aliveSeeds := 0
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == victoriaCh13Dseed && cand.alive() {
					aliveSeeds++
				}
			}
			if aliveSeeds != 1 {
				t.Fatalf("expected 1 uncollected seed remaining, got %d", aliveSeeds)
			}

			// 祭坛脉冲释放 5 个储存血珀 -> 生成 5 只新生血裔（加上场上剩余 1 个血珀本身触发 1 只 = 共 6 只）
			victoriaCh13TriggerAltarPulse(ctx, cs, altar, 5.0)
			if st.CollectedSeeds != 0 {
				t.Fatalf("expected stored seeds cleared after altar pulse, got %d", st.CollectedSeeds)
			}
			dfelloCnt := 0
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == victoriaCh13Dfello && cand.alive() {
					dfelloCnt++
				}
			}
			if dfelloCnt != 6 {
				t.Fatalf("expected 6 dfello summoned (5 from dcolle + 1 loose dseed), got %d", dfelloCnt)
			}

			// 储存 3 个血珀后死亡 -> 掉落 3 个血珀
			st.CollectedSeeds = 3
			col.hp = 0
			hook.OnEnemyDeath(col, ctx, nil, 6.0)
			droppedSeeds := 0
			for _, cand := range *ctx.enemies {
				if cand.spec.EnemyID == victoriaCh13Dseed && cand.alive() {
					droppedSeeds++
				}
			}
			if droppedSeeds != 3 {
				t.Fatalf("expected 3 dseeds dropped on %s death, got %d", id, droppedSeeds)
			}
		})
	}
}

func TestVictoriaCh13_SpilotChargeUpgradeAndAltarReborn(t *testing.T) {
	hook := victoriaCh13BattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)
	altar1 := victoriaCh13AddAltar(ctx, [2]int{3, 0})
	altar2 := victoriaCh13AddAltar(ctx, [2]int{8, 0})

	spilot := &enemy{
		spec:     SpawnSpec{EnemyID: victoriaCh13Spilot, Name: "指挥官厄尔苏拉", HP: 30000, ATK: 800},
		hp:       30000,
		position: [2]float64{2.0, 0.0},
		sim:      ctx,
	}
	enemies := []*enemy{spilot}
	ctx.enemies = &enemies
	hook.OnEnemyInit(spilot)

	opNear := &operator{spec: OperatorSpec{Name: "近卫", MaxHP: 3000}, hp: 3000, cell: [2]float64{3.0, 0.0}, sim: ctx} // dist 1.0 <= 1.7
	opFar := &operator{spec: OperatorSpec{Name: "狙击", MaxHP: 2000}, hp: 2000, cell: [2]float64{5.0, 0.0}, sim: ctx}  // dist 3.0 > 1.7
	ops := []*operator{opNear, opFar}
	ctx.ops = &ops

	// initCooldown = 10s -> 启动「凝髓隙环」施法 (10s)
	hook.TickEnemies(ctx, 10.0, 10.0)
	hook.TickEnemies(ctx, 0.1, 10.1)
	if got := hook.OperatorAspdDelta(opNear); got != -80.0 {
		t.Fatalf("expected -80 ASPD on opNear during spilot Charge, got %v", got)
	}
	if got := hook.OperatorAspdDelta(opFar); got != 0 {
		t.Fatalf("expected 0 ASPD delta on opFar, got %v", got)
	}
	if !hook.CustomEnemyMove(spilot, 0.1) {
		t.Fatalf("expected spilot immobile while channeling Charge")
	}

	// 施法完成（再推进 9.9s）-> altar1 升级
	hook.TickEnemies(ctx, 9.9, 20.0)
	if !altar1.Upgraded {
		t.Fatalf("expected altar1 upgraded after 10s Charge")
	}
	if altar2.Upgraded {
		t.Fatalf("expected farther altar2 not yet upgraded")
	}

	// 被击倒 -> 标记随机活跃祭坛 进入 20s 重生
	if d := hook.FilterEnemyDamage(spilot, 40000, opNear); d != 0 {
		t.Fatalf("expected spilot lethal damage intercepted for altar reborn, got %v", d)
	}
	if !spilot.invincible || !hook.CustomEnemyMove(spilot, 0.1) {
		t.Fatalf("expected spilot invincible and immobile during altar reborn")
	}

	st := getOrInitVictoriaCh13State(ensureVictoriaCh13Ctx(ctx), spilot)
	other := altar1
	if st.SpilotRebornAltar == altar1 {
		other = altar2
	}
	hook.TickEnemies(ctx, 10, 30)
	victoriaCh13DestroyAltar(ctx, st.SpilotRebornAltar)
	hook.TickEnemies(ctx, 0.1, 30.1)
	if st.SpilotRebornAltar != other || st.SpilotRebornRem != 20 {
		t.Fatal("transfer did not reset timer")
	}
	hook.TickEnemies(ctx, 20, 50.1)
	fresh := enemies[len(enemies)-1]
	if spilot.alive() || fresh.spec.EnemyID != victoriaCh13Spilot || fresh.hp != 30000 || fresh.position != ([2]float64{float64(other.Cell[0]), 0}) {
		t.Fatal("expected fresh commander at surviving altar")
	}
}

func TestVictoriaCh13_Bmbcar1AndBmbcar2SpCtrlAndExplosion(t *testing.T) {
	hook := victoriaCh13BattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)
	altar := victoriaCh13AddAltar(ctx, [2]int{5, 0})

	bmb1 := &enemy{
		spec:     SpawnSpec{EnemyID: victoriaCh13Bmbcar1, Name: "反巫术变位炸弹", HP: 10000, ATK: 500, AttackRange: 1.7},
		hp:       10000,
		position: [2]float64{1.0, 0.0},
		sim:      ctx,
	}
	targetEnemy := &enemy{
		spec:     SpawnSpec{EnemyID: "enemy_dummy", Name: "靶子", HP: 8000},
		hp:       8000,
		position: [2]float64{5.2, 0.0}, // 距 (5,0) 0.2 <= 1.7
		sim:      ctx,
	}
	enemies := []*enemy{bmb1, targetEnemy}
	ctx.enemies = &enemies
	hook.OnEnemyInit(bmb1)

	cs := ensureVictoriaCh13Ctx(ctx)
	st1 := getOrInitVictoriaCh13State(cs, bmb1)
	if st1.BmbSub == nil || st1.BmbSub.spec.EnemyID != victoriaCh13Bmbcar2 {
		t.Fatalf("expected bmbcar1 to auto-spawn and link bmbcar2")
	}
	bmb2 := st1.BmbSub

	// 初始 SP=0 -> 自缚且移速倍率 0
	if !hook.CustomEnemyMove(bmb1, 0.1) || hook.EnemyMoveSpeedMul(bmb1) != 0 {
		t.Fatalf("expected bmbcar1 immobilized with 0 speed mul at SP=0")
	}

	// 我方攻击副体 -> 取消伤害(0) + 主体 +1 SP，元素损伤免疫
	op := &operator{spec: OperatorSpec{Name: "快狙", MaxHP: 2000}, hp: 2000, sim: ctx}
	if inj := hook.FilterEnemyElementInjury(bmb2, elemFire, 500, op, 1.0); inj != 0 {
		t.Fatalf("expected bmbcar2 immune to elemental injury, got %v", inj)
	}
	for i := 0; i < 6; i++ {
		if d := hook.FilterEnemyDamage(bmb2, 500, op); d != 0 {
			t.Fatalf("expected bmbcar2 damage cancelled to 0, got %v", d)
		}
	}
	hook.TickEnemies(ctx, 0.1, 0.1)
	if math.Abs(st1.BmbSP-6.0) > 1e-6 || math.Abs(hook.EnemyMoveSpeedMul(bmb1)-0.6) > 1e-6 {
		t.Fatalf("expected bmbcar1 SP=6 and speedMul=0.6, got sp=%v mul=%v", st1.BmbSP, hook.EnemyMoveSpeedMul(bmb1))
	}

	// 主体受伤害 -> -1 SP (6 -> 5)
	hook.OnEnemyDamagedTyped(bmb1, 100, "PHYSICAL", nil, 1.0)
	if math.Abs(st1.BmbSP-5.0) > 1e-6 {
		t.Fatalf("expected bmbcar1 SP=5 after taking damage, got %v", st1.BmbSP)
	}

	// 副体 3s 以上未受击：每秒 -1 SP；6s 以上未受击：每秒 -2 SP
	hook.TickEnemies(ctx, 2.0, 3.0) // noHit=2.0 -> 不衰减
	if math.Abs(st1.BmbSP-5.0) > 1e-6 {
		t.Fatalf("expected no SP decay before 3s, got %v", st1.BmbSP)
	}
	hook.TickEnemies(ctx, 1.0, 4.0) // noHit=3.0 -> -1 SP -> 4.0
	if math.Abs(st1.BmbSP-4.0) > 1e-6 {
		t.Fatalf("expected -1 SP/s at 3s no-hit, got %v", st1.BmbSP)
	}
	hook.TickEnemies(ctx, 3.0, 7.0) // noHit=6.0 -> -2*3 = -6 -> clamped to 0 (test step 1s at 6s: first push to 5.5 then 6.5)
	st1.BmbSP = 5.0
	st1.BmbNoHitTime = 6.0
	hook.TickEnemies(ctx, 1.0, 8.0) // noHit=7.0 >= 6.0 -> -2 SP -> 3.0
	if math.Abs(st1.BmbSP-3.0) > 1e-6 {
		t.Fatalf("expected -2 SP/s at >=6s no-hit, got %v", st1.BmbSP)
	}

	// 抵达祭坛 r=1.0 触发爆炸：5000 真实伤害、摧毁祭坛、主体与副体均退场
	bmb1.position = [2]float64{4.5, 0.0} // dist 0.5 <= 1.0
	hook.TickEnemies(ctx, 0.1, 8.1)
	if bmb1.alive() || bmb2.alive() {
		t.Fatalf("expected both bmbcar1 and bmbcar2 removed after explosion")
	}
	if altar.Alive {
		t.Fatalf("expected altar destroyed by bmbcar explosion")
	}
	if math.Abs(targetEnemy.hp-3000) > 1e-6 {
		t.Fatalf("expected 5000 TRUE damage to targetEnemy (8000->3000), got %v", targetEnemy.hp)
	}

	// 独立 bmbcar2 抵达祭坛同样支持触发 Explosion
	altar2 := victoriaCh13AddAltar(ctx, [2]int{9, 0})
	soloSub := &enemy{
		spec:     SpawnSpec{EnemyID: victoriaCh13Bmbcar2, Name: "反巫术变位炸弹(副体)", HP: 10000, ATK: 500, AttackRange: 1.7},
		hp:       10000,
		position: [2]float64{8.5, 0.0},
		sim:      ctx,
	}
	*ctx.enemies = append(*ctx.enemies, soloSub)
	hook.OnEnemyInit(soloSub)
	hook.TickEnemies(ctx, 0.1, 8.2)
	if soloSub.alive() || altar2.Alive {
		t.Fatalf("expected standalone bmbcar2 to explode and destroy altar2")
	}
}
