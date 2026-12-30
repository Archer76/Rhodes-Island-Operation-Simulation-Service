package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAct2MainssMobs_Mpprhd(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 10}
	hook.OnBattleStart(ctx, nil)

	// 准备主线 15 章弱化节点状态
	weakNode := &act2MainWeakNode{Cell: [2]int{2, 0}}
	setCtxActState(ctx, act2MainID, &act2MainCtxState{
		Enabled:     true,
		PrtsTimeout: 420.0,
		WeakNodes:   []*act2MainWeakNode{weakNode},
		OpDefDebuff: map[*operator]float64{},
		OpResDebuff: map[*operator]float64{},
	})

	hd := &enemy{
		spec:     SpawnSpec{EnemyID: act2MainMobMpprhd, Name: "侵入式调用", HP: 10000, MoveSpeed: 1.4},
		hp:       10000,
		position: [2]float64{0, 0},
		sim:      ctx,
	}
	hdDup := &enemy{
		spec:     SpawnSpec{EnemyID: act2MainMobMpprhd, Name: "重复侵入式调用", HP: 10000, MoveSpeed: 1.4},
		hp:       10000,
		position: [2]float64{1, 0},
		sim:      ctx,
	}
	enemies := []*enemy{hd}
	ops := []*operator{}
	ctx.enemies = &enemies
	ctx.ops = &ops

	hook.OnEnemyInit(hd)
	if !hd.invincible || !hd.spec.IsFlying || !hd.spec.Unblockable || hd.spec.LifeCost != 0 {
		t.Fatalf("expected mpprhd invincible/flying/unblockable/lifeCost=0")
	}
	if d := hook.FilterEnemyDamageTyped(hd, 5000, "TRUE", nil); d != 0 {
		t.Fatalf("expected mpprhd damage filtered to 0, got %v", d)
	}
	if hook.EnemyCanTargetOperator(hd, nil) || !hook.OnEnemyAttack(hd, nil, ops, enemies, ctx.verdict, 0) {
		t.Fatalf("expected mpprhd not to attack")
	}

	// 单例约束：第二个 mpprhd 初始化后立即退场
	enemies = append(enemies, hdDup)
	hook.OnEnemyInit(hdDup)
	if hdDup.alive() || !hdDup.offMap {
		t.Fatalf("expected duplicate mpprhd to despawn")
	}

	cs := ensureAct2MainMobsCtx(ctx)
	st := getOrInitAct2MainMobState(cs, hd)

	// 1. Click 指令：优先前往未激活的弱化节点 (2,0) 并激活 (PrtsRem=20s)
	hook.TickEnemies(ctx, 0.1, 0.1)
	if st.ActiveClick != weakNode {
		t.Fatalf("expected mpprhd to target ready weak node")
	}
	for step := 0; step < 20; step++ {
		hook.CustomEnemyMove(hd, 0.1)
		hook.TickEnemies(ctx, 0.1, 0.2+float64(step)*0.1)
	}
	if st.ClickCount != 1 || weakNode.PrtsRem <= 0 || st.LastSkillUsed != act2MainSkillClick {
		t.Fatalf("expected Click to activate weak node, clicks=%d prtsRem=%v last=%s", st.ClickCount, weakNode.PrtsRem, st.LastSkillUsed)
	}

	// 2. Click 失败 -> Angry（我方抢先激活该节点）
	weakNode.PrtsRem = 0
	weakNode.PlayerRem = 0
	hd.position = [2]float64{0, 0}
	hook.TickEnemies(ctx, 0.1, 3.0)
	weakNode.PlayerRem = 30.0 // 玩家抢先激活
	hd.position = [2]float64{2, 0}
	hook.TickEnemies(ctx, 0.1, 3.1)
	if st.AngryCount != 1 || st.AngryRem <= 0 || st.LastSkillUsed != act2MainSkillAngry {
		t.Fatalf("expected Angry on preempted weak node, angry=%d rem=%v last=%s", st.AngryCount, st.AngryRem, st.LastSkillUsed)
	}
	// 等待恼怒停顿结束
	hook.TickEnemies(ctx, 1.0, 4.1)

	// 3. GrabBegin -> GrabEnd 成功（高地部署术师结晶转为静态装置态）
	QueueAct2MainMpprhdGrab(ctx, act2MainGrabOrder{
		TargetCell: [2]int{4, 0},
		HighGround: true,
		Spawn:      SpawnSpec{EnemyID: act2MainMobMpmage, Name: "稳定态萨卡兹术师结晶", HP: 8000, MoveSpeed: 0.8, Weight: 3},
	})
	hook.TickEnemies(ctx, 0.1, 4.2)
	if st.GrabCount != 1 || st.LastSkillUsed != act2MainSkillGrabBegin {
		t.Fatalf("expected GrabBegin, grabs=%d last=%s", st.GrabCount, st.LastSkillUsed)
	}
	hd.position = [2]float64{4, 0}
	hook.TickEnemies(ctx, 0.1, 4.3)
	if st.DeployCount != 1 || st.LastSkillUsed != act2MainSkillGrabEnd {
		t.Fatalf("expected GrabEnd deploy success, deploys=%d last=%s", st.DeployCount, st.LastSkillUsed)
	}
	deployed := enemies[len(enemies)-1]
	if deployed.spec.EnemyID != act2MainMobMpmage || deployed.spec.TauntLevel != -1 || deployed.spec.Weight != 0 || deployed.spec.MoveSpeed != 0 {
		t.Fatalf("expected high-ground mpmage converted to static device, got id=%s taunt=%v w=%v spd=%v",
			deployed.spec.EnemyID, deployed.spec.TauntLevel, deployed.spec.Weight, deployed.spec.MoveSpeed)
	}

	// 4. GrabEnd 目标格被干员占据 -> 部署失败并触发 Angry
	ops = append(ops, &operator{
		spec: OperatorSpec{Name: "重装", MaxHP: 3000},
		hp:   3000,
		cell: [2]float64{5, 0},
	})
	QueueAct2MainMpprhdGrab(ctx, act2MainGrabOrder{
		TargetCell: [2]int{5, 0},
		Spawn:      SpawnSpec{EnemyID: act2MainMobMpcar, Name: "迷茫的修理小助手", HP: 2000},
	})
	hook.TickEnemies(ctx, 0.1, 4.4)
	hd.position = [2]float64{5, 0}
	prevCount := len(enemies)
	hook.TickEnemies(ctx, 0.1, 4.5)
	if len(enemies) != prevCount || st.AngryCount != 2 || st.LastSkillUsed != act2MainSkillAngry {
		t.Fatalf("expected occupied GrabEnd to fail with Angry, enemies=%d/%d angry=%d last=%s",
			len(enemies), prevCount, st.AngryCount, st.LastSkillUsed)
	}
}

func TestAct2MainssMobs_Mpwrj(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	for _, tc := range []struct {
		id  string
		atk float64
	}{
		{act2MainMobMpwrj, 1000},
		{act2MainMobMpwrj2, 1100},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)

			drone := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 2500, ATK: tc.atk, AttackRange: 1.5},
				hp:       2500,
				position: [2]float64{2.0, 0.0},
				sim:      ctx,
			}
			opIn := &operator{
				spec: OperatorSpec{Name: "近卫", MaxHP: 3000, RES: 20},
				hp:   3000,
				cell: [2]float64{3.0, 0.0}, // dist=1.0 <= 1.5
			}
			opOut := &operator{
				spec: OperatorSpec{Name: "狙击", MaxHP: 2000, RES: 0},
				hp:   2000,
				cell: [2]float64{5.0, 0.0}, // dist=3.0 > 1.5
			}
			enemies := []*enemy{drone}
			ops := []*operator{opIn, opOut}
			ctx.enemies = &enemies
			ctx.ops = &ops

			hook.OnEnemyInit(drone)
			if !drone.spec.IsFlying {
				t.Fatalf("expected %s to be flying", tc.id)
			}
			if hook.EnemyCanTargetOperator(drone, opIn) || !hook.OnEnemyAttack(drone, opIn, ops, enemies, ctx.verdict, 0) {
				t.Fatalf("expected %s not to normal-attack", tc.id)
			}

			hook.TickEnemies(ctx, 0.1, 0.1)
			wantDmg := tc.atk * (1.0 - 0.20)
			if math.Abs((3000.0-opIn.hp)-wantDmg) > 1e-6 {
				t.Fatalf("expected Boom magic dmg=%v, got %v", wantDmg, 3000.0-opIn.hp)
			}
			if opOut.hp != 2000.0 {
				t.Fatalf("expected out-of-range operator unharmed, got hp=%v", opOut.hp)
			}
			if drone.alive() {
				t.Fatalf("expected %s to die immediately after Boom", tc.id)
			}
		})
	}
}

func TestAct2MainssMobs_Mpbarr(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	for _, tc := range []struct {
		id       string
		wantCar  string
		wantCarH float64
	}{
		{act2MainMobMpbarr, act2MainMobMpcar, 2000},
		{act2MainMobMpbarr2, act2MainMobMpcar2, 2500},
	} {
		t.Run(tc.id, func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now, nextEnemyIndex: 100}
			hook.OnBattleStart(ctx, nil)

			barr := &enemy{
				spec: SpawnSpec{
					EnemyID: tc.id,
					Name:    tc.id,
					HP:      6000,
					Legs: []LegSpec{
						{Kind: "wait", Seconds: 5.0},
						{Kind: "walk", Points: [][2]float64{{1, 2}, {5, 2}}, Length: 4},
					},
				},
				hp:       6000,
				position: [2]float64{1.2, 2.1},
				sim:      ctx,
			}
			enemies := []*enemy{barr}
			ctx.enemies = &enemies
			hook.OnEnemyInit(barr)

			// t=2.9s 尚未召唤
			hook.TickEnemies(ctx, 2.9, 2.9)
			if len(enemies) != 1 {
				t.Fatalf("expected no spawn before 3.0s, got %d enemies", len(enemies))
			}

			// t=3.0s 首次召唤
			hook.TickEnemies(ctx, 0.1, 3.0)
			if len(enemies) != 2 {
				t.Fatalf("expected 1 spawned car at t=3.0s, got %d enemies", len(enemies))
			}
			car := enemies[1]
			if car.spec.EnemyID != tc.wantCar || car.spec.HP != tc.wantCarH {
				t.Fatalf("expected spawned %s (hp=%v), got %s (hp=%v)", tc.wantCar, tc.wantCarH, car.spec.EnemyID, car.spec.HP)
			}
			if math.Abs(car.position[0]-1.0) > 1e-6 || math.Abs(car.position[1]-1.95) > 1e-6 {
				t.Fatalf("expected spawn pos (1.0, 1.95), got %v", car.position)
			}
			// 确认继承路径忽略了 wait 检查点
			for _, leg := range car.spec.Legs {
				if leg.Kind == "wait" {
					t.Fatalf("expected spawned car to ignore wait checkpoints")
				}
			}

			// 再过 5.0s (t=8.0s) 第二次召唤
			hook.TickEnemies(ctx, 5.0, 8.0)
			if len(enemies) != 3 {
				t.Fatalf("expected 2nd spawn at t=8.0s, got %d enemies", len(enemies))
			}
		})
	}
}

func TestAct2MainssMobs_Mpmage(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	for _, eid := range []string{act2MainMobMpmage, act2MainMobMpmage2} {
		t.Run(eid, func(t *testing.T) {
			now := 0.0
			cost := 10.0
			spec := &Spec{CostTime: 1.0, CostMax: 99}
			ctx := &simCtx{spec: spec, cost: &cost, verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, spec)

			mage := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid, HP: 8000, ATK: 500},
				hp:       8000,
				position: [2]float64{3, 0},
				sim:      ctx,
			}
			enemies := []*enemy{mage}
			ctx.enemies = &enemies
			hook.OnEnemyInit(mage)

			cs := ensureAct2MainMobsCtx(ctx)
			st := getOrInitAct2MainMobState(cs, mage)

			// 5.0s 发射锁链 + 0.8s 弹道抵达
			hook.TickEnemies(ctx, 5.0, 5.0)
			if !st.StopCostFired || !st.StopCostFlying || st.StopCostActive {
				t.Fatalf("expected StopCost flying at t=5.0s")
			}
			hook.TickEnemies(ctx, 0.8, 5.8)
			if !st.StopCostActive {
				t.Fatalf("expected StopCost active after 0.8s flight")
			}

			// 持续封锁期间：模拟主循环每秒 +1.0 自然回费，应被精确抵消为净 0 增长
			costBefore := cost
			for sec := 0; sec < 5; sec++ {
				cost += 1.0
				hook.TickEnemies(ctx, 1.0, 6.8+float64(sec))
			}
			if math.Abs(cost-costBefore) > 1e-6 {
				t.Fatalf("expected natural DP frozen at %v, got %v", costBefore, cost)
			}

			// 施法期间受沉默影响 -> 立即结束技能并解锁（立即 +1 DP）
			mage.silenceTimer = 3.0
			hook.TickEnemies(ctx, 0.1, 12.0)
			if st.StopCostActive || !st.StopCostSilenced || cs.CostLockActive {
				t.Fatalf("expected silence to immediately cancel StopCost")
			}
			if math.Abs(cost-(costBefore+1.0)) > 1e-6 {
				t.Fatalf("expected +1 DP unlock reset after silence, got %v (want %v)", cost, costBefore+1.0)
			}

			// 仅触发一次：沉默结束后不会再次触发
			mage.silenceTimer = 0
			hook.TickEnemies(ctx, 10.0, 22.0)
			if st.StopCostActive || st.StopCostFlying {
				t.Fatalf("expected StopCost to trigger only once")
			}
		})
	}
}

func TestAct2MainssMobs_Mpiced(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	for _, eid := range []string{act2MainMobMpiced, act2MainMobMpiced2} {
		t.Run(eid, func(t *testing.T) {
			now := 0.0
			frame := 300 // t=10s
			opLow := &operator{spec: OperatorSpec{CharID: "char_low", Name: "低费", DeployCost: 12}}
			opHighLeft := &operator{spec: OperatorSpec{CharID: "char_high_l", Name: "高费左", DeployCost: 30}}
			opHighRight := &operator{spec: OperatorSpec{CharID: "char_high_r", Name: "高费右", DeployCost: 30}}
			opCooldown := &operator{spec: OperatorSpec{CharID: "char_cd", Name: "冷却中超高费", DeployCost: 35, RedeployTime: 70}}
			objs := []*operator{opLow, opHighLeft, opHighRight, opCooldown}
			ops := []*operator{}

			ctx := &simCtx{
				verdict:  &Verdict{},
				time:     &now,
				frame:    &frame,
				objs:     &objs,
				ops:      &ops,
				onField:  map[string]*operator{},
				lastLeft: map[string]int64{"char_cd": 200}, // 冷却中，不可被选为目标
			}
			hook.OnBattleStart(ctx, nil)

			iced := &enemy{
				spec:     SpawnSpec{EnemyID: eid, Name: eid, HP: 3500},
				hp:       3500,
				position: [2]float64{2, 0},
				sim:      ctx,
			}
			enemies := []*enemy{iced}
			ctx.enemies = &enemies
			hook.OnEnemyInit(iced)

			if !iced.spec.IsFlying || hook.EnemyCanTargetOperator(iced, opLow) {
				t.Fatalf("expected %s flying and non-attacking", eid)
			}

			// t=5.0s 投弹 + 1.0s 抵达顶边爆炸 -> 封印最高费且最右侧的 char_high_r 20s
			hook.TickEnemies(ctx, 5.0, 5.0)
			hook.TickEnemies(ctx, 1.0, 6.0)

			cs := ensureAct2MainMobsCtx(ctx)
			st := getOrInitAct2MainMobState(cs, iced)
			if !st.CardBoomExploded || st.SealedCharID != "char_high_r" {
				t.Fatalf("expected char_high_r sealed, got exploded=%v sealed=%s", st.CardBoomExploded, st.SealedCharID)
			}
			if dec := hook.ValidateOperatorDeploy(ctx, opHighRight, [2]int{0, 0}, 6.0); dec.RejectReason == "" {
				t.Fatalf("expected sealed operator deploy to be rejected")
			}
			if dec := hook.ValidateOperatorDeploy(ctx, opHighLeft, [2]int{0, 0}, 6.0); dec.RejectReason != "" {
				t.Fatalf("expected unsealed operator deploy allowed, got %s", dec.RejectReason)
			}

			// 20s 后封印解除
			hook.TickEnemies(ctx, 20.0, 26.0)
			if dec := hook.ValidateOperatorDeploy(ctx, opHighRight, [2]int{0, 0}, 26.0); dec.RejectReason != "" {
				t.Fatalf("expected seal expired after 20s, got %s", dec.RejectReason)
			}
		})
	}
}

func TestAct2MainssMobs_Mpplai(t *testing.T) {
	hook := act2MainMobsBattleHook{}

	// 1. ChangeToB (4 次物理伤害 -> 寻仇者/复仇者形态 + 半血狂暴 +100% / +180%)
	for _, tc := range []struct {
		id         string
		baseHP     float64
		baseATK    float64
		angerRatio float64
	}{
		{act2MainMobMpplai, 2500, 100, 1.0},
		{act2MainMobMpplai2, 4000, 200, 1.8},
	} {
		t.Run(tc.id+"_ChangeToB", func(t *testing.T) {
			now := 0.0
			ctx := &simCtx{verdict: &Verdict{}, time: &now}
			hook.OnBattleStart(ctx, nil)
			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: tc.baseHP, ATK: tc.baseATK, DEF: 450, RES: 40, MoveSpeed: 1.0, Interval: 1.0, Weight: 1},
				hp:       tc.baseHP,
				position: [2]float64{2, 0},
				sim:      ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			if !e.spec.Immunities["stunImmune"] || !e.spec.Immunities["frozenImmune"] {
				t.Fatalf("expected original form control immunities")
			}
			if hook.EnemyCanTargetOperator(e, nil) {
				t.Fatalf("expected original form not to attack")
			}

			// 连续 4 次物理伤害均被取消，第 4 次触发 2s 变身
			for i := 0; i < 4; i++ {
				if d := hook.FilterEnemyDamageTyped(e, 500, "PHYSICAL", nil); d != 0 {
					t.Fatalf("hit %d: expected original form to cancel damage, got %v", i+1, d)
				}
			}
			if mul := hook.EnemyMoveSpeedMul(e); mul != 0 {
				t.Fatalf("expected speed mul 0 during morph, got %v", mul)
			}

			// 2.0s 变身完成
			hook.TickEnemies(ctx, 2.0, 2.0)
			if e.spec.HP != tc.baseHP+4000 || e.hp != tc.baseHP+4000 {
				t.Fatalf("expected Fuchou MaxHP+4000, got spec=%v hp=%v", e.spec.HP, e.hp)
			}
			if math.Abs(e.spec.MoveSpeed-0.45) > 1e-6 || math.Abs(e.spec.Interval-2.3) > 1e-6 {
				t.Fatalf("expected Fuchou spd=0.45 bat=2.3, got spd=%v bat=%v", e.spec.MoveSpeed, e.spec.Interval)
			}
			atkD, defD, resD, wD := hook.EnemyStatDeltas(e)
			if atkD != 500 || defD != 250 || resD != 20 || wD != 1 {
				t.Fatalf("unexpected Fuchou full-HP deltas: %v %v %v %v", atkD, defD, resD, wD)
			}
			// 半血以下触发狂暴 (+100% / +180%)
			e.hp = e.spec.HP*0.5 - 1.0
			atkD2, _, _, _ := hook.EnemyStatDeltas(e)
			wantAtkD := 500.0 + (tc.baseATK+500.0)*tc.angerRatio
			if math.Abs(atkD2-wantAtkD) > 1e-6 {
				t.Fatalf("expected Fuchou anger atkDelta=%v, got %v", wantAtkD, atkD2)
			}
		})
	}

	// 2. ChangeToC (4 次法术伤害 -> 特战术师形态，远程同时打 2 目标)
	t.Run("ChangeToC_Shushi", func(t *testing.T) {
		now := 0.0
		ctx := &simCtx{verdict: &Verdict{}, time: &now}
		hook.OnBattleStart(ctx, nil)
		e := &enemy{
			spec:     SpawnSpec{EnemyID: act2MainMobMpplai, Name: "转译基底·α", HP: 2500, ATK: 100, DEF: 450, RES: 40, MoveSpeed: 1.0, Interval: 1.0, AttackRange: 2.4},
			hp:       2500,
			position: [2]float64{2, 0},
			sim:      ctx,
		}
		op1 := &operator{spec: OperatorSpec{Name: "A", MaxHP: 2000, RES: 0}, hp: 2000, cell: [2]float64{3, 0}}
		op2 := &operator{spec: OperatorSpec{Name: "B", MaxHP: 2000, RES: 0}, hp: 2000, cell: [2]float64{4, 0}}
		op3 := &operator{spec: OperatorSpec{Name: "C", MaxHP: 2000, RES: 0}, hp: 2000, cell: [2]float64{4.2, 0}}
		enemies := []*enemy{e}
		ops := []*operator{op1, op2, op3}
		ctx.enemies = &enemies
		ctx.ops = &ops
		hook.OnEnemyInit(e)

		for i := 0; i < 4; i++ {
			hook.FilterEnemyDamageTyped(e, 300, "MAGIC", op1)
		}
		hook.TickEnemies(ctx, 2.0, 2.0)

		if e.spec.HP != 4500 || math.Abs(e.spec.MoveSpeed-0.6) > 1e-6 || math.Abs(e.spec.Interval-4.0) > 1e-6 {
			t.Fatalf("unexpected Shushi stats: hp=%v spd=%v bat=%v", e.spec.HP, e.spec.MoveSpeed, e.spec.Interval)
		}
		atkD, defD, resD, wD := hook.EnemyStatDeltas(e)
		if atkD != 300 || defD != 200 || resD != 30 || wD != 1 {
			t.Fatalf("unexpected Shushi deltas: %v %v %v %v", atkD, defD, resD, wD)
		}
		if !hook.OnEnemyAttack(e, op1, ops, enemies, ctx.verdict, 2.0) {
			t.Fatalf("expected Shushi custom 2-target attack")
		}
		// e.atk() = 100 + 300 = 400 magic dmg to op1 and op2; op3 untouched
		if math.Abs(op1.hp-1600) > 1e-6 || math.Abs(op2.hp-1600) > 1e-6 || op3.hp != 2000 {
			t.Fatalf("expected 2-target 400 magic dmg, got hp=(%v, %v, %v)", op1.hp, op2.hp, op3.hp)
		}
	})

	// 3. ChangeToD (被阻挡 -> 幽灵形态：无属性变化，不可阻挡，不攻击)
	t.Run("ChangeToD_Youling", func(t *testing.T) {
		now := 0.0
		ctx := &simCtx{verdict: &Verdict{}, time: &now}
		hook.OnBattleStart(ctx, nil)
		blocker := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 3000, BlockCnt: 3}, hp: 3000}
		e := &enemy{
			spec:      SpawnSpec{EnemyID: act2MainMobMpplai2, Name: "转译基底·β", HP: 4000, ATK: 200, MoveSpeed: 1.0},
			hp:        4000,
			position:  [2]float64{2, 0},
			blockedBy: blocker,
			sim:       ctx,
		}
		blocker.blocking = []*enemy{e}
		enemies := []*enemy{e}
		ctx.enemies = &enemies
		hook.OnEnemyInit(e)

		hook.TickEnemies(ctx, 0.1, 0.1)
		hook.TickEnemies(ctx, 2.0, 2.1)
		if !e.spec.Unblockable || e.blockedBy != nil {
			t.Fatalf("expected Youling unblockable and block released")
		}
		if e.spec.HP != 4000 || hook.EnemyCanTargetOperator(e, blocker) {
			t.Fatalf("expected Youling unchanged HP and non-attacking")
		}
	})
}

func TestAct2MainssMobs_Mpprss(t *testing.T) {
	hook := act2MainMobsBattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	eye := &enemy{
		spec:     SpawnSpec{EnemyID: act2MainMobMpprss, Name: "EYESOFPRIESTESS", HP: 10000, MoveSpeed: 1.0},
		hp:       10000,
		position: [2]float64{0, 0},
		sim:      ctx,
	}
	enemies := []*enemy{eye}
	ctx.enemies = &enemies
	hook.OnEnemyInit(eye)

	if !eye.invincible || !eye.spec.IsFlying || !eye.spec.Unblockable || eye.spec.LifeCost != 0 {
		t.Fatalf("expected mpprss invincible/flying/unblockable/lifeCost=0")
	}
	if d := hook.FilterEnemyDamageTyped(eye, 1000, "TRUE", nil); d != 0 {
		t.Fatalf("expected mpprss invincible damage 0, got %v", d)
	}
	if hook.EnemyCanTargetOperator(eye, nil) || !hook.OnEnemyAttack(eye, nil, nil, enemies, ctx.verdict, 0) {
		t.Fatalf("expected mpprss not to attack")
	}

	cs := ensureAct2MainMobsCtx(ctx)
	st := getOrInitAct2MainMobState(cs, eye)

	// 47.9s 尚未首次触发
	hook.TickEnemies(ctx, 47.9, 47.9)
	if st.EffectTriggerCount != 0 {
		t.Fatalf("expected 0 triggers before 48s, got %d", st.EffectTriggerCount)
	}
	// 48.0s 首次触发 (Effect.first_trigger_interval=48)
	hook.TickEnemies(ctx, 0.1, 48.0)
	if st.EffectTriggerCount != 1 || math.Abs(st.LastEffectTime-48.0) > 1e-6 {
		t.Fatalf("expected 1st trigger at 48s, got count=%d t=%v", st.EffectTriggerCount, st.LastEffectTime)
	}
	// +60s (108.0s) 第二次触发 (Effect.interval=60)
	hook.TickEnemies(ctx, 60.0, 108.0)
	if st.EffectTriggerCount != 2 || math.Abs(st.LastEffectTime-108.0) > 1e-6 {
		t.Fatalf("expected 2nd trigger at 108s, got count=%d t=%v", st.EffectTriggerCount, st.LastEffectTime)
	}
}

func TestAct2MainAuditSixEnemiesFixes(t *testing.T) {
	t.Run("mpprme_cardboom_seals_top4_and_magic_dmg", func(t *testing.T) {
		mainHook := act2MainBattleHook{}
		mobsHook := act2MainMobsBattleHook{}
		now := 0.0
		cost := 50.0
		cfgBlob, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 420})
		spec := &Spec{MechConfig: map[string]json.RawMessage{act2MainID: cfgBlob}, CostTime: 1, CostMax: 99}
		ops := []*operator{
			{spec: OperatorSpec{CharID: "op_low", DeployCost: 8}},
			{spec: OperatorSpec{CharID: "op_c1", DeployCost: 20}},
			{spec: OperatorSpec{CharID: "op_c2", DeployCost: 21}},
			{spec: OperatorSpec{CharID: "op_c3", DeployCost: 22}},
			{spec: OperatorSpec{CharID: "op_c4", DeployCost: 24}},
		}
		ctx := &simCtx{verdict: &Verdict{}, time: &now, cost: &cost, spec: spec, objs: &ops, onField: map[string]*operator{}}
		mainHook.OnBattleStart(ctx, spec)
		mobsHook.OnBattleStart(ctx, spec)

		me := &enemy{spec: SpawnSpec{EnemyID: "enemy_1565_mpprme", Name: "拟态机械", HP: 25000, ATK: 600, Interval: 4.0}, hp: 25000, sim: ctx}
		enemies := []*enemy{me}
		ctx.enemies = &enemies
		mainHook.OnEnemyInit(me)

		if me.spec.DamageType != "MAGIC" {
			t.Fatalf("expected mpprme DamageType=MAGIC, got %q", me.spec.DamageType)
		}
		// 5s cast + 1s flight = 6s explodes and seals top 4 highest-cost cards for 20s
		mainHook.TickEnemies(ctx, 5.0, 5.0)
		mainHook.TickEnemies(ctx, 1.0, 6.0)
		for _, cid := range []string{"op_c1", "op_c2", "op_c3", "op_c4"} {
			dec := mobsHook.ValidateOperatorDeploy(ctx, &operator{spec: OperatorSpec{CharID: cid}}, [2]int{1, 1}, 6.0)
			if dec.RejectReason == "" {
				t.Fatalf("expected %s to be sealed by mpprme CardBoom", cid)
			}
		}
		if dec := mobsHook.ValidateOperatorDeploy(ctx, &operator{spec: OperatorSpec{CharID: "op_low"}}, [2]int{1, 1}, 6.0); dec.RejectReason != "" {
			t.Fatalf("expected lowest-cost op_low NOT sealed, got %q", dec.RejectReason)
		}
		// After 20s expires, all 4 unseal
		mobsHook.TickEnemies(ctx, 20.1, 26.1)
		if dec := mobsHook.ValidateOperatorDeploy(ctx, &operator{spec: OperatorSpec{CharID: "op_c4"}}, [2]int{1, 1}, 26.1); dec.RejectReason != "" {
			t.Fatalf("expected op_c4 unsealed after 20s, got %q", dec.RejectReason)
		}
	})

	t.Run("mpgrou_magic_and_death_clears_seals_cell", func(t *testing.T) {
		hook := act2MainMobsBattleHook{}
		now := 0.0
		victim := &operator{spec: OperatorSpec{CharID: "op_v", MaxHP: 3000}, hp: 3000, cell: [2]float64{4, 3}}
		ops := []*operator{victim}
		ctx := &simCtx{verdict: &Verdict{}, time: &now, ops: &ops}
		hook.OnBattleStart(ctx, nil)

		g := &enemy{spec: SpawnSpec{EnemyID: act2MainMobMpgrou2, Name: "“风雪中的影子”", HP: 9000, ATK: 450}, hp: 9000, position: [2]float64{4, 3}, sim: ctx}
		hook.OnEnemyInit(g)
		if g.spec.DamageType != "MAGIC" {
			t.Fatalf("expected mpgrou_2 DamageType=MAGIC, got %q", g.spec.DamageType)
		}
		hook.OnEnemyDeath(g, ctx, nil, 10.0)
		if victim.alive() {
			t.Fatalf("expected operator standing on mpgrou_2 death cell to be cleared")
		}
		dec := hook.ValidateOperatorDeploy(ctx, &operator{spec: OperatorSpec{CharID: "op_new"}}, [2]int{4, 3}, 11.0)
		if dec.RejectReason == "" {
			t.Fatalf("expected death cell (4,3) to be permanently sealed")
		}
		// Silenced mpgrou_2 should NOT seal cell on death
		gSilenced := &enemy{spec: SpawnSpec{EnemyID: act2MainMobMpgrou2, HP: 9000}, hp: 9000, position: [2]float64{5, 3}, silenceTimer: 5.0, sim: ctx}
		hook.OnEnemyDeath(gSilenced, ctx, nil, 12.0)
		if dec2 := hook.ValidateOperatorDeploy(ctx, &operator{spec: OperatorSpec{CharID: "op_new"}}, [2]int{5, 3}, 12.5); dec2.RejectReason != "" {
			t.Fatalf("silenced mpgrou_2 should not seal cell, got %q", dec2.RejectReason)
		}
	})

	t.Run("mprein_physical_splash_and_mpmage_magic", func(t *testing.T) {
		hook := act2MainMobsBattleHook{}
		now := 0.0
		ctx := &simCtx{verdict: &Verdict{}, time: &now}
		hook.OnBattleStart(ctx, nil)

		mage := &enemy{spec: SpawnSpec{EnemyID: act2MainMobMpmage2, HP: 10000}, hp: 10000, sim: ctx}
		hook.OnEnemyInit(mage)
		if mage.spec.DamageType != "MAGIC" {
			t.Fatalf("expected mpmage_2 DamageType=MAGIC, got %q", mage.spec.DamageType)
		}

		mainTgt := &operator{spec: OperatorSpec{CharID: "op_a", MaxHP: 5000, DEF: 500}, hp: 5000, cell: [2]float64{5, 5}}
		nearTgt := &operator{spec: OperatorSpec{CharID: "op_b", MaxHP: 5000, DEF: 500}, hp: 5000, cell: [2]float64{6, 5}}
		farTgt := &operator{spec: OperatorSpec{CharID: "op_c", MaxHP: 5000, DEF: 500}, hp: 5000, cell: [2]float64{8, 5}}
		ops := []*operator{mainTgt, nearTgt, farTgt}
		golem := &enemy{spec: SpawnSpec{EnemyID: act2MainMobMprein2, ATK: 1500, HP: 16000}, hp: 16000, sim: ctx}
		if !hook.OnEnemyAttack(golem, mainTgt, ops, []*enemy{golem}, ctx.verdict, 1.0) {
			t.Fatalf("expected mprein_2 OnEnemyAttack handled")
		}
		if mainTgt.hp != 4000 || nearTgt.hp != 4000 || farTgt.hp != 5000 {
			t.Fatalf("expected 1000 splash dmg to main+near only, got hp=(%v, %v, %v)", mainTgt.hp, nearTgt.hp, farTgt.hp)
		}
	})

	t.Run("mpprts_giant_hitbox_and_mpprhd_candidates", func(t *testing.T) {
		mainHook := act2MainBattleHook{}
		cfgBlob, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 420})
		spec := &Spec{MechConfig: map[string]json.RawMessage{act2MainID: cfgBlob}}
		ctx := &simCtx{spec: spec}
		mainHook.OnBattleStart(ctx, spec)

		prts := &enemy{spec: SpawnSpec{EnemyID: "enemy_1564_mpprts", HP: 50000}, hp: 50000, position: [2]float64{1, 7}, sim: ctx}
		mainHook.OnEnemyInit(prts)
		// Operator whose range only covers (2, 5) — 1 tile right & 2 tiles up (within 2.95x4.95 box offset y-2.0)
		op := &operator{spec: OperatorSpec{Range: [][2]int{{2, 5}}}}
		hits := inRangeOf(op, []*enemy{prts})
		if len(hits) != 1 {
			t.Fatalf("expected mpprts giant hitbox hit by (2,5), got %d hits", len(hits))
		}
		for _, id := range []string{act2MainMobMpcata, act2MainMobMpcata2, act2MainMobMpgrou, act2MainMobMpgrou2, act2MainMobMpmage, act2MainMobMpmage2} {
			if !act2MainMobIsStaticDeviceCandidate(id) {
				t.Fatalf("expected %s to be static device candidate", id)
			}
		}
	})
}

func TestAutoDeployDefersWhileCardSealed(t *testing.T) {
	cfgBlob, _ := json.Marshal(act2MainMechConfig{Enabled: true, PrtsTimeout: 420})
	spec := &Spec{
		FPS: 30, MaxTime: 35, CostInit: 99, CostMax: 99, CostTime: 1, Life: 3, DeployLimit: 8,
		Mechanisms: []string{act2MainID},
		MechConfig: map[string]json.RawMessage{act2MainID: cfgBlob},
		Operators: []OperatorSpec{
			{CharID: "op_free", Name: "未封干员", Cell: [2]int{3, 2}, MaxHP: 5000, ATK: 500, Range: [][2]int{{3, 2}}},
			{CharID: "op_s1", Name: "被封1", Cell: [2]int{2, 2}, MaxHP: 5000, ATK: 500, Range: [][2]int{{2, 2}}},
			{CharID: "op_s2", Name: "被封2", Cell: [2]int{2, 3}, MaxHP: 5000, ATK: 500, Range: [][2]int{{2, 3}}},
			{CharID: "op_s3", Name: "被封3", Cell: [2]int{2, 4}, MaxHP: 5000, ATK: 500, Range: [][2]int{{2, 4}}},
			{CharID: "op_s4", Name: "被封4", Cell: [2]int{2, 5}, MaxHP: 5000, ATK: 500, Range: [][2]int{{2, 5}}},
		},
		Deploys: []DeploySpec{
			// 被封1 排在队列前面、未封干员 排在后面：被封期间应自动跳过被封1，先下未封干员，解封后再自动补下被封1
			{Index: 1, CharID: "op_s1", Cost: 34, Time: 10, WaitForCost: true},
			{Index: 0, CharID: "op_free", Cost: 10, Time: 10, WaitForCost: true},
		},
		Spawns: []SpawnSpec{
			{EnemyID: "enemy_1565_mpprme", Name: "拟态机械", Time: 0, HP: 30000, ATK: 10, Interval: 2.0, Legs: []LegSpec{{Kind: "wait", Seconds: 40, Points: [][2]float64{{0, 0}}}}},
		},
	}
	v, err := runSim(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.DeployRejected) != 0 {
		t.Fatalf("expected 0 rejected deploys when auto-deploy defers sealed cards, got %v", v.DeployRejected)
	}
	var tFree, tSealed float64 = -1, -1
	for _, ev := range v.Events {
		if ev.Kind == "deploy" && ev.Who == "未封干员" {
			tFree = ev.T
		}
		if ev.Kind == "deploy" && ev.Who == "被封1" {
			tSealed = ev.T
		}
	}
	if tFree < 0 || tSealed < 0 {
		t.Fatalf("expected both operators deployed, got tFree=%.2f tSealed=%.2f events=%v", tFree, tSealed, v.Events)
	}
	if !(tFree < 15 && tSealed >= 25) {
		t.Fatalf("expected unsealed op deployed early and sealed op deferred until unseal (~26s), got tFree=%.2f tSealed=%.2f", tFree, tSealed)
	}
}
