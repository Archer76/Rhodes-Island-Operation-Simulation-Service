package main

import (
	"math"
	"testing"
)

func TestAct4MainssMobs_Muinf(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, tc := range []struct {
		id string
		hp float64
	}{
		{act4MainMobMuinf, 4000},
		{act4MainMobMuinf2, 5000},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 10}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: tc.hp, ATK: 250},
				hp:       tc.hp * 0.5,
				position: [2]float64{2, 0},
				sim:      ctx,
			}
			murad := &enemy{
				spec:     SpawnSpec{EnemyID: act4MainMobMuradID, Name: "泄漏源", HP: 1000},
				hp:       1000,
				position: [2]float64{3, 0},
				sim:      ctx,
			}
			enemies := []*enemy{mob, murad}
			ops := []*operator{}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			// 进入<泄漏源>脉冲范围 -> 立即触发 MuradPollut.hp_ratio=0.2 回复 20% 最大生命
			hook.TickEnemies(ctx, 0.1, 0.1)
			wantHP := tc.hp * 0.7
			if math.Abs(mob.hp-wantHP) > 1e-6 {
				t.Fatalf("expected hp=%.1f after 20%% heal, got %.1f", wantHP, mob.hp)
			}
			// 显式再触发一次，回复至 90%，第三次上限封顶 100%
			TriggerAct4MainMuradPollut(ctx, mob, 0.5)
			TriggerAct4MainMuradPollut(ctx, mob, 1.0)
			if math.Abs(mob.hp-tc.hp) > 1e-6 {
				t.Fatalf("expected hp capped at %.1f, got %.1f", tc.hp, mob.hp)
			}
		})
	}
}

func TestAct4MainssMobs_Mumag(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, id := range []string{act4MainMobMumag, act4MainMobMumag2} {
		t.Run(id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 20}
			hook.OnBattleStart(ctx, nil)

			rift := RegisterAct4MainRift(ctx, [2]int{2, 0}, 27.0, 30.0, 1)
			mob := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 5000, ATK: 110, DEF: 700, AttackRange: 2.3},
				hp:       5000,
				position: [2]float64{0, 0},
				sim:      ctx,
			}
			enemies := []*enemy{mob}
			ops := []*operator{}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			// 初始冷却 5s 前不施法
			hook.TickEnemies(ctx, 4.0, 4.0)
			if _, defD, _, _ := hook.EnemyStatDeltas(mob); defD != 0 {
				t.Fatalf("expected no DEF bonus before init CD, got %.1f", defD)
			}
			// 5s 到达，开始 ChargeRift，DEF +200% (+1400) 且移动速度归零
			hook.TickEnemies(ctx, 1.0, 5.0)
			if _, defD, _, _ := hook.EnemyStatDeltas(mob); math.Abs(defD-1400.0) > 1e-6 {
				t.Fatalf("expected +1400 DEF (+200%%) during ChargeRift, got %.1f", defD)
			}
			if mul := hook.EnemyMoveSpeedMul(mob); mul != 0 {
				t.Fatalf("expected move speed 0 while channeling ChargeRift, got %.2f", mul)
			}
			// 连续充能 3s (27 -> 30 SP) -> 满 SP 生成 1 个<泄漏源>并结束引导
			for s := 1; s <= 3; s++ {
				hook.TickEnemies(ctx, 1.0, 5.0+float64(s))
			}
			if rift.SP != 30.0 || rift.SpawnedCount != 1 {
				t.Fatalf("expected rift SP=30 and spawned=1, got SP=%.1f spawned=%d", rift.SP, rift.SpawnedCount)
			}
			if len(enemies) != 2 || enemies[1].spec.EnemyID != act4MainMobMuradID {
				t.Fatalf("expected 1 spawned murad, got len=%d", len(enemies))
			}
			if _, defD, _, _ := hook.EnemyStatDeltas(mob); defD != 0 {
				t.Fatalf("expected DEF bonus cleared after ChargeRift, got %.1f", defD)
			}
		})
	}
}

func TestAct4MainssMobs_Mudia(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, id := range []string{act4MainMobMudia, act4MainMobMudia2} {
		t.Run(id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 30}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 4500, ATK: 500, DEF: 1500, RES: 60},
				hp:       4500,
				position: [2]float64{1, 1},
				sim:      ctx,
			}
			enemies := []*enemy{mob}
			ops := []*operator{}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			// 首次受<泄漏源>影响 -> 强制触发 SummonSelf 分裂出 1 个同款破石草
			if !TriggerAct4MainMuradPollut(ctx, mob, 1.0) {
				t.Fatalf("expected first MuradPollut to trigger SummonSelf")
			}
			if len(enemies) != 2 || enemies[1].spec.EnemyID != id {
				t.Fatalf("expected 1 cloned %s, got len=%d", id, len(enemies))
			}
			// 母体和克隆体均持有分裂标记，再次受影响不再分裂
			if TriggerAct4MainMuradPollut(ctx, mob, 2.0) {
				t.Fatalf("expected parent not to split twice")
			}
			if TriggerAct4MainMuradPollut(ctx, enemies[1], 2.0) {
				t.Fatalf("expected clone not to split")
			}
			if len(enemies) != 2 {
				t.Fatalf("expected total enemies still 2, got %d", len(enemies))
			}
		})
	}
}

func TestAct4MainssMobs_Mufly(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, tc := range []struct {
		id  string
		atk float64
	}{
		{act4MainMobMufly, 350},
		{act4MainMobMufly2, 400},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 40}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 4800, ATK: tc.atk, MoveSpeed: 1.0},
				hp:       4800,
				position: [2]float64{0, 0},
				sim:      ctx,
			}
			murad1 := &enemy{
				spec:     SpawnSpec{EnemyID: act4MainMobMuradID, Name: "泄漏源1", HP: 1000},
				hp:       1000,
				position: [2]float64{1, 0},
				index:    1,
				sim:      ctx,
			}
			murad2 := &enemy{
				spec:     SpawnSpec{EnemyID: act4MainMobMuradID, Name: "泄漏源2", HP: 1000},
				hp:       1000,
				position: [2]float64{2, 0},
				index:    2,
				sim:      ctx,
			}
			op := &operator{
				spec: OperatorSpec{Name: "测试干员", CharID: "char_test_op", MaxHP: 5000, DEF: 0, RES: 0},
				hp:   5000,
				cell: [2]float64{2.5, 0},
				sim:  ctx,
			}
			enemies := []*enemy{mob, murad1, murad2}
			ops := []*operator{op}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			if !mob.spec.IsFlying || !hook.OnEnemyAttack(mob, op, ops, enemies, ctx.verdict, 0) {
				t.Fatalf("expected mufly flying and suppressing basic attack")
			}

			// 追踪并经过两个泄漏源，升级至第三形态 (FlyStage=2 -> S2Boom 300% ATK)
			for i := 0; i < 25; i++ {
				hook.CustomEnemyMove(mob, 0.1)
				hook.TickEnemies(ctx, 0.1, float64(i+1)*0.1)
			}
			cs := ensureAct4MainMobsCtx(ctx)
			st := getOrInitAct4MainMobState(cs, mob)
			if st.FlyStage != 2 || st.ChargeCastCnt != 2 {
				t.Fatalf("expected FlyStage=2 and ChargeCastCnt=2, got stage=%d casts=%d", st.FlyStage, st.ChargeCastCnt)
			}
			// 第三形态不再追踪泄漏源
			if hook.CustomEnemyMove(mob, 0.1) {
				t.Fatalf("expected stage 2 mufly to resume normal route")
			}

			// 死亡触发延迟 1.0s 爆炸，半径 1.25 内干员吃 300% ATK 物理伤害
			mob.hp = 0
			life := 3
			hook.OnEnemyDeath(mob, ctx, &life, 3.0)
			hook.TickEnemies(ctx, 0.5, 3.5)
			if op.hp != 5000 {
				t.Fatalf("expected boom delayed by 1.0s, hp changed early to %.1f", op.hp)
			}
			hook.TickEnemies(ctx, 0.5, 4.0)
			wantHP := 5000.0 - tc.atk*3.0
			if math.Abs(op.hp-wantHP) > 1e-6 {
				t.Fatalf("expected op hp=%.1f after S2Boom (300%% ATK), got %.1f", wantHP, op.hp)
			}
		})
	}
}

func TestAct4MainssMobs_Muveg(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, tc := range []struct {
		id      string
		revAtk  float64
		highAtk float64
	}{
		{act4MainMobMuveg, 350, 550},
		{act4MainMobMuveg2, 450, 650},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 50}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 22500, ATK: 500},
				hp:       22500,
				position: [2]float64{0, 0},
				sim:      ctx,
			}
			op1 := &operator{spec: OperatorSpec{Name: "主攻", CharID: "op1", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{1, 0}, sim: ctx}
			op2 := &operator{spec: OperatorSpec{Name: "邻格", CharID: "op2", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{1, 1}, sim: ctx}
			opFar := &operator{spec: OperatorSpec{Name: "远格", CharID: "op3", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{5, 0}, sim: ctx}
			enemies := []*enemy{mob}
			ops := []*operator{op1, op2, opFar}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)

			// 1. 普攻延迟 0.7s 造成 100% ATK 物理伤害
			if !hook.OnEnemyAttack(mob, op1, ops, enemies, ctx.verdict, 0) {
				t.Fatalf("expected muveg basic attack overridden for 0.7s delay")
			}
			hook.TickEnemies(ctx, 0.5, 0.5)
			if op1.hp != 5000 {
				t.Fatalf("expected delayed attack not landed at 0.5s")
			}
			hook.TickEnemies(ctx, 0.2, 0.7)
			if math.Abs(op1.hp-4500) > 1e-6 {
				t.Fatalf("expected op1 hp=4500 after 0.7s delayed attack, got %.1f", op1.hp)
			}

			// 2. 未强化态受击 -> 仅反伤来源 op1 (350/450)
			hook.OnEnemyDamagedTyped(mob, 100, "PHYSICAL", op1, 1.0)
			if math.Abs(op1.hp-(4500-tc.revAtk)) > 1e-6 || op2.hp != 5000 {
				t.Fatalf("expected unenhanced reverse dmg=%.1f on op1 only, got op1=%.1f op2=%.1f", tc.revAtk, op1.hp, op2.hp)
			}

			// 3. 受<泄漏源>影响 -> 5s 强化态；受击反伤来源周围 r=1.0 内干员 (550/650)
			TriggerAct4MainMuradPollut(ctx, mob, 1.5)
			op1Before := op1.hp
			hook.OnEnemyDamagedTyped(mob, 100, "PHYSICAL", op1, 2.0)
			if math.Abs(op1.hp-(op1Before-tc.highAtk)) > 1e-6 || math.Abs(op2.hp-(5000-tc.highAtk)) > 1e-6 || opFar.hp != 5000 {
				t.Fatalf("expected enhanced AoE reverse dmg=%.1f on op1 & op2 only, got op1=%.1f op2=%.1f far=%.1f", tc.highAtk, op1.hp, op2.hp, opFar.hp)
			}

			// 4. 5s 后强化态结束，恢复单体反伤
			hook.TickEnemies(ctx, 5.1, 7.1)
			op2Before := op2.hp
			hook.OnEnemyDamagedTyped(mob, 100, "PHYSICAL", op1, 7.2)
			if op2.hp != op2Before {
				t.Fatalf("expected enhanced state expired after 5s")
			}
		})
	}
}

func TestAct4MainssMobs_Mucow(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, id := range []string{act4MainMobMucow, act4MainMobMucow2} {
		t.Run(id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 60}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 75000, ATK: 1000},
				hp:       75000,
				position: [2]float64{2, 2},
				sim:      ctx,
			}
			// 占据中心格 (2,2)，验证自动回退到相邻可用格 (3,2)
			op := &operator{spec: OperatorSpec{Name: "阻挡者", CharID: "blk", MaxHP: 5000}, hp: 5000, cell: [2]float64{2, 2}, sim: ctx}
			enemies := []*enemy{mob}
			ops := []*operator{op}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			if mob.tauntLevel() < 1.0 {
				t.Fatalf("expected mucow tauntLevel >= 1, got %.1f", mob.tauntLevel())
			}

			mob.hp = 0
			life := 3
			hook.OnEnemyDeath(mob, ctx, &life, 1.0)
			if len(enemies) != 2 || enemies[1].spec.EnemyID != act4MainMobMuradID {
				t.Fatalf("expected mucow death to summon 1 murad, got len=%d", len(enemies))
			}
			if enemies[1].position != ([2]float64{3, 2}) {
				t.Fatalf("expected murad summoned at adjacent open cell (3,2), got %v", enemies[1].position)
			}
		})
	}
}

func TestAct4MainssMobs_Mubag(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, tc := range []struct {
		id  string
		atk float64
	}{
		{act4MainMobMubag, 150},
		{act4MainMobMubag2, 180},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 70}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 30000, ATK: tc.atk, MoveSpeed: 0.5},
				hp:       30000,
				position: [2]float64{0, 0},
				sim:      ctx,
			}
			murad := &enemy{
				spec:     SpawnSpec{EnemyID: act4MainMobMuradID, Name: "泄漏源", HP: 1000},
				hp:       1000,
				position: [2]float64{0.1, 0},
				sim:      ctx,
			}
			opNear := &operator{spec: OperatorSpec{Name: "近邻", CharID: "near", MaxHP: 10000, RES: 0}, hp: 10000, cell: [2]float64{1.5, 0}, sim: ctx}
			opFar := &operator{spec: OperatorSpec{Name: "远处", CharID: "far", MaxHP: 10000, RES: 0}, hp: 10000, cell: [2]float64{3.0, 0}, sim: ctx}
			enemies := []*enemy{mob, murad}
			ops := []*operator{opNear, opFar}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)
			// 推进 11s：进入半径 0.25 触发 AtkUp，10 次叠层 (+70% ATK)，第 10.5s 强杀泄漏源，且每秒 AoE 伤害近邻
			for i := 0; i < 110; i++ {
				hook.TickEnemies(ctx, 0.1, float64(i+1)*0.1)
			}
			cs := ensureAct4MainMobsCtx(ctx)
			st := getOrInitAct4MainMobState(cs, mob)
			if st.AtkUpStacks != 10 {
				t.Fatalf("expected 10 AtkUp stacks after full channel, got %d", st.AtkUpStacks)
			}
			atkD, _, _, _ := hook.EnemyStatDeltas(mob)
			wantAtkD := tc.atk * 0.07 * 10
			if math.Abs(atkD-wantAtkD) > 1e-6 {
				t.Fatalf("expected atkDelta=%.2f, got %.2f", wantAtkD, atkD)
			}
			if murad.alive() {
				t.Fatalf("expected murad force-killed at 10.5s of AtkUp")
			}
			if opNear.hp >= 10000 || opFar.hp != 10000 {
				t.Fatalf("expected AoE magic damage on opNear only, got near=%.1f far=%.1f", opNear.hp, opFar.hp)
			}
		})
	}
}

func TestAct4MainssMobs_Muwiz(t *testing.T) {
	hook := act4MainMobsBattleHook{}
	for _, id := range []string{act4MainMobMuwiz, act4MainMobMuwiz2} {
		t.Run(id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 80}
			hook.OnBattleStart(ctx, nil)

			mob := &enemy{
				spec:     SpawnSpec{EnemyID: id, Name: id, HP: 38000, ATK: 750, DEF: 900, RES: 40, AttackRange: 2.8, LifeCost: 1},
				hp:       38000,
				position: [2]float64{0, 0},
				sim:      ctx,
			}
			op1 := &operator{spec: OperatorSpec{Name: "承伤", CharID: "op1", MaxHP: 10000, ATK: 600, RES: 0}, hp: 10000, cell: [2]float64{2, 0}, sim: ctx}
			op2 := &operator{spec: OperatorSpec{Name: "溅射", CharID: "op2", MaxHP: 10000, ATK: 600, RES: 0}, hp: 10000, cell: [2]float64{2.8, 0}, sim: ctx}
			enemies := []*enemy{mob}
			ops := []*operator{op1, op2}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(mob)

			// 1. 战争护盾初始生效：DEF+20% (+180), RES-20, 格挡 <1200 物法伤害，>=1200 击破
			_, defD, resD, _ := hook.EnemyStatDeltas(mob)
			if math.Abs(defD-180.0) > 1e-6 || math.Abs(resD-(-20.0)) > 1e-6 {
				t.Fatalf("expected shield DEF+180 RES-20, got def=%.1f res=%.1f", defD, resD)
			}
			if d := hook.FilterEnemyDamageTyped(mob, 1199, "PHYSICAL", op1); d != 0 {
				t.Fatalf("expected <1200 physical blocked, got %.1f", d)
			}
			if d := hook.FilterEnemyDamageTyped(mob, 500, "TRUE", op1); d != 500 {
				t.Fatalf("expected true damage to bypass shield, got %.1f", d)
			}
			if d := hook.FilterEnemyDamageTyped(mob, 1200, "MAGIC", op1); d != 1200 {
				t.Fatalf("expected >=1200 magic to break shield, got %.1f", d)
			}
			_, defD, resD, _ = hook.EnemyStatDeltas(mob)
			if defD != 0 || resD != 0 {
				t.Fatalf("expected shield bonuses cleared after break, got def=%.1f res=%.1f", defD, resD)
			}

			// 2. 受<泄漏源>影响 -> 强制触发 GetShield 重新激活护盾
			if !TriggerAct4MainMuradPollut(ctx, mob, 1.0) {
				t.Fatalf("expected MuradPollut to trigger GetShield")
			}
			if d := hook.FilterEnemyDamageTyped(mob, 800, "MAGIC", op1); d != 0 {
				t.Fatalf("expected regenerated shield to block 800 magic, got %.1f", d)
			}

			// 3. 普攻溅射半径 1.0 内我方单位
			hook.OnEnemyAttack(mob, op1, ops, enemies, ctx.verdict, 1.0)
			tickEnemyShots(t, ctx, ops, enemies, .25, 1.25, ctx.verdict)
			if math.Abs(op1.hp-(10000-750)) > 1e-6 || math.Abs(op2.hp-(10000-750)) > 1e-6 {
				t.Fatalf("expected basic attack splash 750 magic on op1 & op2, got op1=%.1f op2=%.1f", op1.hp, op2.hp)
			}

			// 4. 聚焦 (LockDamage, init=15s, 7s 持续)：每秒 40% ATK 法伤 + 偷取 50 ATK
			for s := 1; s <= 15; s++ {
				hook.TickEnemies(ctx, 1.0, float64(s))
			}
			// 施法 3s -> 偷取 3 * 50 = 150 ATK
			for s := 1; s <= 3; s++ {
				hook.TickEnemies(ctx, 1.0, 15.0+float64(s))
			}
			atkD, _, _, _ := hook.EnemyStatDeltas(mob)
			if math.Abs(atkD-150.0) > 1e-6 {
				t.Fatalf("expected +150 stolen ATK on muwiz, got %.1f", atkD)
			}
			if math.Abs(op1.atk()-(600.0-150.0)) > 1e-6 {
				t.Fatalf("expected op1 ATK reduced to 450, got %.1f", op1.atk())
			}

			// 5. 仅 muwiz_2 具有 Leave (120s 后自毁退场且 LifeCost=0 并归还偷取攻击力)
			if id == act4MainMobMuwiz2 {
				for s := 19; s <= 125; s++ {
					hook.TickEnemies(ctx, 1.0, float64(s))
				}
				if mob.alive() || mob.spec.LifeCost != 0 {
					t.Fatalf("expected muwiz_2 Leave at 120s with LifeCost=0, alive=%v lifeCost=%d", mob.alive(), mob.spec.LifeCost)
				}
				if math.Abs(op1.atk()-600.0) > 1e-6 {
					t.Fatalf("expected op1 ATK restored to 600 after muwiz_2 Leave, got %.1f", op1.atk())
				}
			} else {
				// muwiz 死亡归还偷取攻击力
				mob.hp = 0
				life := 3
				hook.OnEnemyDeath(mob, ctx, &life, 20.0)
				if math.Abs(op1.atk()-600.0) > 1e-6 {
					t.Fatalf("expected op1 ATK restored to 600 after muwiz death, got %.1f", op1.atk())
				}
			}
		})
	}
}
