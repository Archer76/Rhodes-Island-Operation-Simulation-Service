package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func runFramesForDispTest(t *testing.T, ctx *simCtx, seconds float64) {
	t.Helper()
	dt := gameLogicDT
	cost := 0.0
	life := 99
	steps := int(math.Round(seconds / dt))
	for i := 0; i < steps; i++ {
		*ctx.frame++
		tNow := float64(*ctx.frame) * dt
		*ctx.time = tNow
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			if stepEnemyDisplacement(e, dt, tNow, ctx, ctx.verdict) {
				continue
			}
			if e.blockedBy == nil && e.attackPause <= 0 && !e.frozenLatched && e.stunTimer <= 0 && !blocksMove(e.abnormalFlags()) {
				advance(e, dt, ctx.spec.SpeedScale, ctx.speedFor(e.index))
			}
		}
		updateBlocking(*ctx.objs, *ctx.enemies)
		resolve(*ctx.enemies, &cost, &life, tNow, ctx.verdict)
	}
}

func makeDispTestCtx(spec *Spec, objs []*operator, enemies []*enemy) (*simCtx, *Verdict) {
	verdict := &Verdict{}
	simTime := 0.0
	simFrame := 0
	if spec.FPS == 0 {
		spec.FPS = gameLogicFPS
	}
	if spec.SpeedScale == 0 {
		spec.SpeedScale = 1.0
	}
	ctx := &simCtx{
		spec:    spec,
		objs:    &objs,
		enemies: &enemies,
		verdict: verdict,
		time:    &simTime,
		frame:   &simFrame,
	}
	for _, op := range objs {
		if op != nil {
			op.sim = ctx
		}
	}
	for _, e := range enemies {
		if e != nil {
			e.sim = ctx
		}
	}
	return ctx, verdict
}

// TestDisplacementWeightLadderAndBlockBreak 验证 PRTS 力度-重量差阶梯、阻挡打断与位移距离单调性。
func TestDisplacementWeightLadderAndBlockBreak(t *testing.T) {
	walkable := [][2]int{{0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}}
	spec := &Spec{WalkableCells: walkable, SpeedScale: 1.0}

	// 1. eff <= -2（力=1, 重=3）：完全不位移，保持阻挡
	blocker1 := &operator{
		spec: OperatorSpec{Name: "盾1", MaxHP: 10000, BlockCnt: 3},
		hp:   10000,
		cell: [2]float64{2, 2},
	}
	heavy := &enemy{
		index: 1, hp: 10000, position: [2]float64{2, 2},
		spec: SpawnSpec{Name: "重甲", HP: 10000, Weight: 3, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}},
	}
	heavy.blockedBy = blocker1
	blocker1.blocking = []*enemy{heavy}
	ctx1, _ := makeDispTestCtx(spec, []*operator{blocker1}, []*enemy{heavy})

	applyPush(heavy, [2]float64{1, 2}, [2]float64{1, 0}, 1.0, blocker1)
	if heavy.isUnbalanced() || heavy.blockedBy != blocker1 || len(blocker1.blocking) != 1 {
		t.Fatalf("eff=-2 must not break block or become unbalanced")
	}
	runFramesForDispTest(t, ctx1, 0.5)
	if math.Abs(heavy.position[0]-2.0) > 1e-6 {
		t.Fatalf("eff=-2 expected zero displacement, got x=%.6f", heavy.position[0])
	}

	// 2. eff == -1（力=1, 重=2）：被阻挡时不动；未被阻挡时极微弱晃动（~0.05格）且不打断阻挡
	blockedMid := &enemy{
		index: 2, hp: 10000, position: [2]float64{2, 2},
		spec: SpawnSpec{Name: "被阻中甲", HP: 10000, Weight: 2, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}},
	}
	blockedMid.blockedBy = blocker1
	blocker1.blocking = []*enemy{blockedMid}
	applyPush(blockedMid, [2]float64{1, 2}, [2]float64{1, 0}, 1.0, blocker1)
	if blockedMid.blockedBy != blocker1 || blockedMid.isUnbalanced() {
		t.Fatalf("eff=-1 must not break existing block")
	}

	freeMid := &enemy{
		index: 3, hp: 10000, position: [2]float64{2, 2},
		spec: SpawnSpec{Name: "自由中甲", HP: 10000, Weight: 2, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}},
	}
	ctx2, _ := makeDispTestCtx(spec, nil, []*enemy{freeMid})
	applyPush(freeMid, [2]float64{1, 2}, [2]float64{1, 0}, 1.0)
	if freeMid.isUnbalanced() {
		t.Fatalf("eff=-1 should have breaksBlock=false (isUnbalanced=false)")
	}
	runFramesForDispTest(t, ctx2, 0.3)
	dxTwitch := freeMid.position[0] - 2.0
	if dxTwitch <= 0.01 || dxTwitch >= 0.15 {
		t.Fatalf("eff=-1 expected slight twitch in (0.01, 0.15), got %.6f", dxTwitch)
	}

	// 3. eff == 0（力=2, 重=2）vs eff == 2（力=3, 重=1）：解除阻挡，且轻敌推进更远
	blocker3 := &operator{
		spec: OperatorSpec{Name: "盾3", MaxHP: 10000, BlockCnt: 3},
		hp:   10000,
		cell: [2]float64{1, 2},
	}
	eEq := &enemy{
		index: 4, hp: 10000, position: [2]float64{1, 2},
		spec: SpawnSpec{Name: "等重敌", HP: 10000, Weight: 2, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1, 2}}}}},
	}
	eLight := &enemy{
		index: 5, hp: 10000, position: [2]float64{1, 2},
		spec: SpawnSpec{Name: "轻敌", HP: 10000, Weight: 1, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1, 2}}}}},
	}
	eEq.blockedBy = blocker3
	eLight.blockedBy = blocker3
	blocker3.blocking = []*enemy{eEq, eLight}
	ctx3, _ := makeDispTestCtx(spec, []*operator{blocker3}, []*enemy{eEq, eLight})

	applyPush(eEq, [2]float64{0, 2}, [2]float64{1, 0}, 2.0, blocker3)
	applyPush(eLight, [2]float64{0, 2}, [2]float64{1, 0}, 3.0, blocker3)
	if eEq.blockedBy != nil || eLight.blockedBy != nil || len(blocker3.blocking) != 0 {
		t.Fatalf("eff>=0 expected immediate block release, got remaining=%d", len(blocker3.blocking))
	}
	runFramesForDispTest(t, ctx3, 1.0)
	distEq := eEq.position[0] - 1.0
	distLight := eLight.position[0] - 1.0
	if math.Abs(distEq-0.80) > 0.05 {
		t.Fatalf("eff=0 expected displacement ~0.80 cells, got %.4f", distEq)
	}
	if math.Abs(distLight-2.45) > 0.05 {
		t.Fatalf("eff=2 expected displacement ~2.45 cells, got %.4f", distLight)
	}
	if distLight <= distEq {
		t.Fatalf("lighter enemy (eff=2) should move further than heavier enemy (eff=0): %.4f vs %.4f", distLight, distEq)
	}
}

// TestDisplacementImmunitiesAndHydration 验证 shiftImmune / unbalanced / attractImmune 与 RawSources 权重补全。
func TestDisplacementImmunitiesAndHydration(t *testing.T) {
	// 1. 验证 hydrateEnemyWeightAndImmunities 从 RawSources 提取 massLevel 与 shiftImmune
	raw := json.RawMessage(`{"attributes":{"massLevel":{"m_defined":true,"m_value":4},"shiftImmune":{"m_defined":true,"m_value":true}}}`)
	sp := SpawnSpec{
		Name:       "重Boss",
		HP:         50000,
		RawSources: []EnemyRawSource{{Raw: raw}},
	}
	e := newEnemy(sp, 0, [2]float64{2, 2}, nil)
	if e.weight() != 4 {
		t.Fatalf("expected hydrated weight 4, got %v", e.weight())
	}
	if !e.isShiftImmune() {
		t.Fatalf("expected hydrated shiftImmune=true")
	}

	// 2. shiftImmune / unbalanced / unbalancedImmune 免疫推拉与诱导；attractImmune 仅免疫诱导但不免疫强推
	eShift := &enemy{index: 1, hp: 1000, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "免疫推", HP: 1000, Immunities: map[string]bool{"shiftImmune": true}, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}}}
	eUnbal := &enemy{index: 2, hp: 1000, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "免疫失衡", HP: 1000, Immunities: map[string]bool{"unbalanced": true}, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}}}
	eAttractOnly := &enemy{index: 3, hp: 1000, rebornAt: -1, position: [2]float64{2, 2}, spec: SpawnSpec{Name: "仅免疫诱导", HP: 1000, Immunities: map[string]bool{"attractImmune": true}, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}}}
	ctx, _ := makeDispTestCtx(&Spec{SpeedScale: 1.0}, nil, []*enemy{eShift, eUnbal, eAttractOnly})

	applyPush(eShift, [2]float64{1, 2}, [2]float64{1, 0}, 5.0)
	applyPull(eUnbal, [2]float64{0, 2}, 5.0)
	applyAttract(eAttractOnly, [2]float64{0, 2}, 3.0, 2.0)
	runFramesForDispTest(t, ctx, 0.5)
	if eShift.position[0] != 2.0 || eUnbal.position[0] != 2.0 || eAttractOnly.position[0] != 2.0 {
		t.Fatalf("immune enemies moved unexpectedly: shift=%v unbal=%v attract=%v", eShift.position, eUnbal.position, eAttractOnly.position)
	}
	// 但 attractImmune 不免疫普通强推
	applyPush(eAttractOnly, [2]float64{1, 2}, [2]float64{1, 0}, 2.0)
	runFramesForDispTest(t, ctx, 0.5)
	if eAttractOnly.position[0] <= 2.5 {
		t.Fatalf("attractImmune enemy should still respond to applyPush, got x=%.4f", eAttractOnly.position[0])
	}
}

// TestDisplacementPullNoOvershootAndAttractCancel 验证拉近防过冲与持续诱导取消后恢复。
func TestDisplacementPullNoOvershootAndAttractCancel(t *testing.T) {
	walkable := [][2]int{{0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}}
	spec := &Spec{WalkableCells: walkable, SpeedScale: 1.0}
	src := &operator{spec: OperatorSpec{Name: "源", MaxHP: 1000}, hp: 1000, cell: [2]float64{2, 2}}

	ePull := &enemy{
		index: 1, hp: 10000, position: [2]float64{4.5, 2.0},
		spec: SpawnSpec{Name: "被拉敌", HP: 10000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{4.5, 2.0}}}}},
	}
	eAttract := &enemy{
		index: 2, hp: 10000, position: [2]float64{6.0, 2.0},
		spec: SpawnSpec{Name: "被诱导敌", HP: 10000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{6.0, 2.0}}}}},
	}
	ctx, _ := makeDispTestCtx(spec, []*operator{src}, []*enemy{ePull, eAttract})

	applyPull(ePull, [2]float64{2.0, 2.0}, 4.0, src)
	applyAttract(eAttract, [2]float64{2.0, 2.0}, 2.0, 3.0, src)

	runFramesForDispTest(t, ctx, 0.5)
	// 验证拉近刚好停在 targetPos 附近且绝不过冲到 < 2.0
	if ePull.position[0] < 2.0-1e-6 || math.Abs(ePull.position[0]-2.0) > 1e-3 {
		t.Fatalf("applyPull overshot or failed to reach target 2.0: got x=%.6f", ePull.position[0])
	}
	// 诱导 0.5s 后应该向 2.0 前进约 1.0 格至 5.0
	if math.Abs(eAttract.position[0]-5.0) > 0.08 {
		t.Fatalf("applyAttract at 0.5s expected x~5.0, got %.4f", eAttract.position[0])
	}
	// 撤除诱导后应立刻停止继续牵引
	cancelAttractFrom(src, []*enemy{eAttract})
	posAtCancel := eAttract.position[0]
	runFramesForDispTest(t, ctx, 0.5)
	if math.Abs(eAttract.position[0]-posAtCancel) > 1e-6 {
		t.Fatalf("expected attract to stop after cancelAttractFrom: was %.4f now %.4f", posAtCancel, eAttract.position[0])
	}
}

// TestDisplacementCollisionAndHoleKill 验证不可通行边界截停、飞行单位无视地形/坑洞、地面落坑即死与战绩归属。
func TestDisplacementCollisionAndHoleKill(t *testing.T) {
	// 可走格 (0,2),(1,2),(2,2)，坑洞在 (0,2)，右墙在 x>=3（不可通行）
	walkable := [][2]int{{1, 2}, {2, 2}}
	holes := [][2]int{{0, 2}}
	spec := &Spec{
		WalkableCells: walkable,
		HoleCells:     holes,
		SpeedScale:    1.0,
	}
	pusher := &operator{
		spec: OperatorSpec{Name: "推手", MaxHP: 1000, CharID: ulpiaCharID},
		hp:   1000,
		cell: [2]float64{1, 2},
	}

	// 1. 地面敌往右撞墙截停在 2.49
	eWall := &enemy{
		index: 1, hp: 10000, position: [2]float64{1.8, 2.0},
		spec: SpawnSpec{Name: "撞墙敌", HP: 10000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.8, 2.0}}}}},
	}
	// 2. 飞行敌往右飞过墙壁，往左飞过坑洞均不拦截、不死亡
	eFly := &enemy{
		index: 2, hp: 10000, position: [2]float64{1.8, 2.0},
		spec: SpawnSpec{Name: "飞行敌", HP: 10000, Weight: 0, IsFlying: true, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.8, 2.0}}}}},
	}
	// 3. 地面敌带有 rebornLeft 仍应被坑洞直接抹杀，且击杀归属 pusher
	eHole := &enemy{
		index: 3, hp: 10000, rebornLeft: 1, rebornAt: -1, position: [2]float64{1.1, 2.0},
		spec: SpawnSpec{
			Name: "落坑重生怪", HP: 10000, Weight: 0, MoveSpeed: 0,
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.1, 2.0}}}},
		},
	}
	ctx, verdict := makeDispTestCtx(spec, []*operator{pusher}, []*enemy{eWall, eFly, eHole})

	applyPush(eWall, [2]float64{0, 2}, [2]float64{1, 0}, 3.0, pusher)
	applyPush(eFly, [2]float64{0, 2}, [2]float64{1, 0}, 3.0, pusher)
	applyPush(eHole, [2]float64{2, 2}, [2]float64{-1, 0}, 2.0, pusher)

	runFramesForDispTest(t, ctx, 1.0)

	if eWall.position[0] > 2.5 || math.Abs(eWall.position[0]-2.49) > 0.02 {
		t.Fatalf("ground enemy expected wall stop near x=2.49, got x=%.4f", eWall.position[0])
	}
	if eFly.position[0] <= 3.0 {
		t.Fatalf("flying enemy expected to ignore ground wall and reach x>3.0, got x=%.4f", eFly.position[0])
	}
	if eHole.alive() || eHole.rebornLeft != 0 || eHole.pendingReborn() || eHole.leaked || eHole.lastHitBy != pusher {
		t.Fatalf("hole enemy expected instant permanent kill attributed to pusher, alive=%v rebornLeft=%d pendingReborn=%v lastHitBy=%v",
			eHole.alive(), eHole.rebornLeft, eHole.pendingReborn(), eHole.lastHitBy)
	}
	holeEvents, killEvents := 0, 0
	for _, ev := range verdict.Events {
		if ev.Kind == "hole_kill" && ev.Who == "落坑重生怪" {
			holeEvents++
		}
		if ev.Kind == "kill" && ev.Who == "落坑重生怪" {
			killEvents++
		}
	}
	if holeEvents != 1 || killEvents != 1 {
		t.Fatalf("expected 1 hole_kill and 1 kill event, got hole=%d kill=%d (events=%+v)", holeEvents, killEvents, verdict.Events)
	}

	// 4. 飞行敌飞越坑洞亦不死亡
	eFlyHole := &enemy{
		index: 4, hp: 10000, position: [2]float64{1.0, 2.0},
		spec: SpawnSpec{Name: "飞越坑洞", HP: 10000, Weight: 0, IsFlying: true, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.0, 2.0}}}}},
	}
	ctxFly, verdictFly := makeDispTestCtx(spec, nil, []*enemy{eFlyHole})
	applyPush(eFlyHole, [2]float64{2, 2}, [2]float64{-1, 0}, 1.0)
	runFramesForDispTest(t, ctxFly, 0.8)
	if !eFlyHole.alive() || eFlyHole.position[0] >= 0.0 || verdictFly.Kills != 0 {
		t.Fatalf("flying enemy should pass over HoleCells unharmed, alive=%v x=%.4f kills=%d", eFlyHole.alive(), eFlyHole.position[0], verdictFly.Kills)
	}
}

// TestDisplacementRouteReconnect 验证多段行走敌人被推离路线后不瞬移、合法衔接进度并最终走完路线漏怪。
func TestDisplacementRouteReconnect(t *testing.T) {
	var walkable [][2]int
	for x := 0; x <= 6; x++ {
		for y := 0; y <= 5; y++ {
			walkable = append(walkable, [2]int{x, y})
		}
	}
	legs := []LegSpec{
		{Kind: "walk", Points: [][2]float64{{0, 2}, {4, 2}}, Length: 4.0},
		{Kind: "walk", Points: [][2]float64{{4, 2}, {4, 4}}, Length: 2.0},
	}
	sp := SpawnSpec{
		EnemyID: "walker", Name: "路线兵", Time: 0, HP: 10000, MoveSpeed: 2.0, Weight: 0,
		Legs:            legs,
		CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
	}
	e := newEnemy(sp, 0, [2]float64{0, 2}, nil)
	ctx, _ := makeDispTestCtx(&Spec{WalkableCells: walkable, SpeedScale: 1.0}, nil, []*enemy{e})

	// 先沿第一段行走 1.0s 至 (2.0, 2.0)
	runFramesForDispTest(t, ctx, 1.0)
	if math.Abs(e.position[0]-2.0) > 0.1 {
		t.Fatalf("expected enemy near x=2.0 before push, got %v", e.position)
	}

	// 向南推离主路线（force=1 -> 约 1.51 格至 y≈0.49）
	applyPush(e, [2]float64{2.0, 3.0}, [2]float64{0, -1}, 1.0)
	runFramesForDispTest(t, ctx, 0.6)
	if e.position[1] >= 1.2 {
		t.Fatalf("expected enemy pushed south off route (y < 1.2), got y=%.4f", e.position[1])
	}
	if e.legU < 0 || e.progress < 0 {
		t.Fatalf("expected non-negative legU and progress after reconnect, got legU=%v progress=%v", e.legU, e.progress)
	}
	// 单帧步进不应出现瞬移回 (2,2)，应在多帧内按 MoveSpeed=2.0 平滑走回
	prevPos := e.position
	runFramesForDispTest(t, ctx, 0.1)
	stepDist := math.Hypot(e.position[0]-prevPos[0], e.position[1]-prevPos[1])
	if stepDist > 0.35 {
		t.Fatalf("reconnect movement should be smooth (<=0.35 in 0.1s), got %.4f", stepDist)
	}

	// 再推进足够时间，确认顺利回到路线并拐弯走完第二段漏怪
	runFramesForDispTest(t, ctx, 4.0)
	if !e.leaked {
		t.Fatalf("expected enemy to smoothly reconnect and reach goal (leaked=true), got pos=%v leg=%d/%d legU=%.3f",
			e.position, e.legIndex, len(e.spec.Legs), e.legU)
	}
}

// TestOperatorRelocateAndReturnPrimitives 验证干员自身位移与返航原语（释放阻挡、更新射程、占格拒绝与阵亡安全）。
func TestOperatorRelocateAndReturnPrimitives(t *testing.T) {
	op := &operator{
		spec: OperatorSpec{
			Name: "位移干员", MaxHP: 3000, BlockCnt: 2,
			Range: [][2]int{{2, 2}, {3, 2}},
		},
		hp:   3000,
		cell: [2]float64{2, 2},
		pos:  [2]float64{2, 2},
	}
	other := &operator{
		spec: OperatorSpec{Name: "占位友军", MaxHP: 3000, BlockCnt: 1},
		hp:   3000,
		cell: [2]float64{4, 2},
		pos:  [2]float64{4, 2},
	}
	blocked := &enemy{
		index: 1, hp: 5000, position: [2]float64{2, 2}, blockedBy: op,
		spec: SpawnSpec{Name: "被挡敌", HP: 5000},
	}
	op.blocking = []*enemy{blocked}
	_, verdict := makeDispTestCtx(&Spec{}, []*operator{op, other}, []*enemy{blocked})

	// 1. 目标格被其他存活干员占据时拒绝移动
	if relocateOperator(op, [2]int{4, 2}, 1.0, verdict) {
		t.Fatalf("expected relocateOperator to reject occupied target (4,2)")
	}
	if op.cell != [2]float64{2, 2} || blocked.blockedBy != op {
		t.Fatalf("rejected relocate should not alter cell or blocking")
	}

	// 2. 目标格空闲时保存原位并移至 (5,2)：释放阻挡、更新位置与攻击范围偏移、记录事件
	saveRelocateOrigin(op)
	if !relocateOperator(op, [2]int{5, 2}, 1.5, verdict) {
		t.Fatalf("expected relocateOperator to succeed for empty cell (5,2)")
	}
	if op.cell != [2]float64{5, 2} || op.pos != [2]float64{5, 2} {
		t.Fatalf("expected op moved to (5,2), got cell=%v pos=%v", op.cell, op.pos)
	}
	if blocked.blockedBy != nil || len(op.blocking) != 0 {
		t.Fatalf("expected relocate to release blocked enemies")
	}
	rng := op.targetRange()
	if len(rng) != 2 || rng[0] != [2]int{5, 2} || rng[1] != [2]int{6, 2} {
		t.Fatalf("expected targetRange shifted to (5,2),(6,2), got %v", rng)
	}
	relocEvents := 0
	for _, ev := range verdict.Events {
		if ev.Kind == "operator_relocate" {
			relocEvents++
		}
	}
	if relocEvents != 1 {
		t.Fatalf("expected 1 operator_relocate event, got %d", relocEvents)
	}

	// 3. 若原位被新部署的友军占据，返航安全拒绝且不崩/不重叠
	other.cell = [2]float64{2, 2}
	other.pos = [2]float64{2, 2}
	if returnOperatorToOrigin(op, 2.0, verdict) {
		t.Fatalf("expected returnOperatorToOrigin to refuse occupied origin (2,2)")
	}
	if op.cell != [2]float64{5, 2} {
		t.Fatalf("operator should remain at (5,2) when origin is occupied, got %v", op.cell)
	}

	// 4. 释放原位后重新测试返航成功及阵亡安全
	other.hp = 0
	saveRelocateOrigin(op)
	if !relocateOperator(op, [2]int{4, 2}, 2.5, verdict) {
		t.Fatalf("expected relocate to (4,2) when other is dead")
	}
	if !returnOperatorToOrigin(op, 3.0, verdict) {
		t.Fatalf("expected returnOperatorToOrigin to return to (5,2)")
	}
	if op.cell != [2]float64{5, 2} || op.targetRange()[0] != [2]int{5, 2} {
		t.Fatalf("expected return to restore cell and targetRange, got cell=%v range=%v", op.cell, op.targetRange())
	}
}

// TestRunSimEndToEndHoleKillWithOperator 验证真实 Spec（含 HoleCells）+ 圣聆初雪 S1 + runSimContext 推敌入坑全链路。
func TestRunSimEndToEndHoleKillWithOperator(t *testing.T) {
	_, spec := sbell2BuildSpecForTest(t, [2]int{5, 2}, "Right", 1, 1, 3.0)
	spec.Operators[0].Placeholders = nil
	spec.Placeholders = nil
	op := spec.Operators[0]
	op.Skill.AutoTrigger = false
	op.Skill.InitSP = op.Skill.SPCost
	spec.Operators = []OperatorSpec{op}
	spec.Deploys[0].AutoSkill = false
	spec.CostInit = 99
	spec.Life = 3
	spec.MaxTime = 2.5
	spec.SkillUses = []SkillUseSpec{{Time: 0.3, Cell: [2]int{5, 2}}}
	spec.WalkableCells = [][2]int{{4, 1}, {5, 1}, {6, 1}}
	spec.HoleCells = [][2]int{{7, 1}}
	spec.Spawns = []SpawnSpec{
		{
			EnemyID: "pit_victim", Name: "坑洞高血靶", Time: 0.1, HP: 500000, ATK: 0, DEF: 0, RES: 0,
			Weight: 0, MoveSpeed: 0,
			Legs:            []LegSpec{{Kind: "static", Points: [][2]float64{{6, 1}}}},
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		},
	}

	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("runSimContext hole kill failed: %v", err)
	}
	if v.Kills != 1 {
		t.Fatalf("expected verdict.Kills=1 from S1 pushing high-HP target into HoleCells=(7,1), got kills=%d events=%+v",
			v.Kills, v.Events)
	}
	hasHoleKill := false
	for _, ev := range v.Events {
		if ev.Kind == "hole_kill" && ev.Who == "坑洞高血靶" {
			hasHoleKill = true
		}
	}
	if !hasHoleKill {
		t.Fatalf("expected hole_kill event in Verdict.Events, got %+v", v.Events)
	}
}
