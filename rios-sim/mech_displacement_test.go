package main

import (
	"math"
	"testing"
)

func TestMechDisplacementParserAndZeroApprox(t *testing.T) {
	zero := 0.0
	dur := 15.0

	// 1. Push skill with base_force_level = 0 (zero strength is a real PRTS force tier).
	spec, keys, claimed := ParseMechDisplacementSpec("skill", "将前方敌人小力推开", map[string]any{"base_force_level": 0.0}, &dur)
	if !claimed || !spec.HasEnemyDisp() || spec.Kind != MechDispPush || spec.DirMode != MechDispDirFacing || spec.ForceLevel != 0 || spec.Trigger != MechDispTriggerOnHit {
		t.Fatalf("expected valid zero-force push spec, got spec=%+v keys=%v claimed=%v", spec, keys, claimed)
	}
	if len(keys) != 1 || keys[0] != "base_force_level" {
		t.Fatalf("expected claimed key [base_force_level], got %v", keys)
	}

	// 2. Pull skill with instant duration == 0 triggers on skill activate.
	spec, keys, claimed = ParseMechDisplacementSpec("skill", "将目标拉向自己", map[string]any{"force": 2.0}, &zero)
	if !claimed || spec.Kind != MechDispPull || spec.DirMode != MechDispDirPullToSelf || spec.ForceLevel != 2.0 || spec.Trigger != MechDispTriggerOnSkillActivate {
		t.Fatalf("expected instant pull spec, got spec=%+v keys=%v claimed=%v", spec, keys, claimed)
	}
	if len(keys) != 1 || keys[0] != "force" {
		t.Fatalf("expected claimed key [force], got %v", keys)
	}

	// 3. Negative force level (-1) is preserved, never treated as missing.
	spec, keys, claimed = ParseMechDisplacementSpec("skill", "将周围敌人击退", map[string]any{"attack@force": -1.0}, &dur)
	if !claimed || spec.Kind != MechDispPush || spec.DirMode != MechDispDirRadial || spec.ForceLevel != -1.0 || !spec.HasForce {
		t.Fatalf("expected radial negative-force push spec, got spec=%+v keys=%v claimed=%v", spec, keys, claimed)
	}

	// 4. Combined base_force_level + force_level stacking.
	spec, keys, claimed = ParseMechDisplacementSpec("skill", "以较大推力推开目标", map[string]any{"base_force_level": 1.0, "force_level": 2.0}, &zero)
	if !claimed || spec.EffectiveForceLevel() != 3.0 || len(keys) != 2 {
		t.Fatalf("expected combined force 3.0 with 2 keys, got spec=%+v keys=%v claimed=%v", spec, keys, claimed)
	}

	// 5. Self-movement + return-to-initial-position without force keys.
	spec, keys, claimed = ParseMechDisplacementSpec("skill", "向前方移动到目标格，技能结束时返回到初始位置", nil, &dur)
	if !claimed || !spec.HasSelfDisp() || !spec.Self.MoveOnActivate || !spec.Self.ReturnOnEnd || len(keys) != 0 {
		t.Fatalf("expected self-move + return spec, got spec=%+v keys=%v claimed=%v", spec, keys, claimed)
	}

	// 6. Zero-approximation guards: ambiguous or incomplete sources must NOT be claimed.
	// 6a. Push text without any force key.
	_, _, claimedNoForce := ParseMechDisplacementSpec("skill", "将敌人推开", map[string]any{"atk": 0.5}, &dur)
	if claimedNoForce {
		t.Fatalf("push description without force key must not be claimed")
	}
	// 6b. Force key without push/pull direction text.
	_, _, claimedNoDir := ParseMechDisplacementSpec("skill", "造成伤害", map[string]any{"force": 1.0}, &dur)
	if claimedNoDir {
		t.Fatalf("force key without push/pull direction text must not be claimed")
	}
	// 6c. Contradictory push + pull in same description.
	_, _, claimedBoth := ParseMechDisplacementSpec("skill", "先推开再拉向自己", map[string]any{"force": 2.0}, &dur)
	if claimedBoth {
		t.Fatalf("contradictory push+pull text must not be claimed by simple single-vector consumer")
	}

	// 7. Gap filtering helper respects semanticClaimed and key ownership.
	gaps := semanticMechanismGaps("skill", "sk_test", "测试推力", "char_test", "测试", "将敌人推开", map[string]any{"force": 1.0}, nil, nil, "", "", 1, 7)
	specOK, keysOK, semOK := ParseMechDisplacementSpec("skill", "将敌人推开", map[string]any{"force": 1.0}, &dur)
	for _, g := range gaps {
		if !MechDisplacementClaimsGap(g, specOK, keysOK, semOK) {
			t.Fatalf("expected MechDisplacementClaimsGap=true for %+v", g)
		}
	}
	gapsNoForce := semanticMechanismGaps("skill", "sk_bad", "缺力度", "char_test", "测试", "将敌人推开", nil, nil, nil, "", "", 1, 7)
	specBad, keysBad, semBad := ParseMechDisplacementSpec("skill", "将敌人推开", nil, &dur)
	for _, g := range gapsNoForce {
		if MechDisplacementClaimsGap(g, specBad, keysBad, semBad) {
			t.Fatalf("unclaimed gap must not be filtered out: %+v", g)
		}
	}

	// 8. Real gamedata spot-check: skchr_weedy_2 (base_force_level=0), skchr_rope_1 (force), skchr_ulpia_3 (self-move+return).
	chdirRepoRootForData(t)
	for _, tc := range []struct {
		skillID  string
		wantKind MechDispKind
		wantSelf bool
	}{
		{"skchr_weedy_2", MechDispPush, false},
		{"skchr_rope_1", MechDispPull, false},
		{"skchr_ulpia_3", MechDispNone, true},
	} {
		meta, err := SkillMetaFor(tc.skillID, 7)
		if err != nil {
			t.Fatalf("SkillMetaFor(%s): %v", tc.skillID, err)
		}
		got, _, ok := ParseMechDisplacementSpec("skill", meta.RawDescription, meta.Blackboard, meta.Duration)
		if !ok {
			t.Fatalf("%s: expected semanticClaimed=true, got spec=%+v desc=%q bb=%v", tc.skillID, got, meta.Description, meta.Blackboard)
		}
		if got.Kind != tc.wantKind || got.HasSelfDisp() != tc.wantSelf {
			t.Fatalf("%s: got kind=%q self=%v, want kind=%q self=%v (spec=%+v)", tc.skillID, got.Kind, got.HasSelfDisp(), tc.wantKind, tc.wantSelf, got)
		}
	}
}

func TestMechDisplacementForceTiersAndWeightResistance(t *testing.T) {
	// 1. Verify PRTS force-vs-weight kinematics ladder analytically.
	cases := []struct {
		force       float64
		weight      float64
		wantMoves   bool
		wantBreak   bool
		wantDistMin float64
		wantDistMax float64
	}{
		{force: -1, weight: 1, wantMoves: false, wantBreak: false},                                      // eff = -2: immobile
		{force: 0, weight: 2, wantMoves: false, wantBreak: false},                                       // eff = -2: immobile
		{force: -1, weight: 0, wantMoves: true, wantBreak: false, wantDistMin: 0.04, wantDistMax: 0.06}, // eff = -1: twitch (~0.05)
		{force: 0, weight: 0, wantMoves: true, wantBreak: true, wantDistMin: 0.78, wantDistMax: 0.82},   // eff = 0: ~0.80
		{force: 1, weight: 0, wantMoves: true, wantBreak: true, wantDistMin: 1.48, wantDistMax: 1.54},   // eff = 1: ~1.5125
		{force: 2, weight: 0, wantMoves: true, wantBreak: true, wantDistMin: 2.42, wantDistMax: 2.48},   // eff = 2: ~2.45
		{force: 3, weight: 0, wantMoves: true, wantBreak: true, wantDistMin: 3.58, wantDistMax: 3.65},   // eff = 3: ~3.6125
		{force: 3, weight: 2, wantMoves: true, wantBreak: true, wantDistMin: 1.48, wantDistMax: 1.54},   // eff = 1: weight 2 resists force 3
	}
	for _, tc := range cases {
		res := EvaluateMechDispForce(tc.force, tc.weight)
		if res.Moves != tc.wantMoves || res.BreaksBlock != tc.wantBreak {
			t.Fatalf("force=%.1f weight=%.1f: got moves=%v break=%v, want moves=%v break=%v",
				tc.force, tc.weight, res.Moves, res.BreaksBlock, tc.wantMoves, tc.wantBreak)
		}
		if tc.wantMoves && (res.Distance < tc.wantDistMin || res.Distance > tc.wantDistMax) {
			t.Fatalf("force=%.1f weight=%.1f: distance=%.4f outside [%.2f, %.2f]",
				tc.force, tc.weight, res.Distance, tc.wantDistMin, tc.wantDistMax)
		}
	}

	// 2. Verify simulated travel matches analytical distance & weightDelta reduces effective weight.
	walkable := [][2]int{{0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}, {7, 2}}
	spec := &Spec{WalkableCells: walkable, SpeedScale: 1.0}
	op := &operator{spec: OperatorSpec{Name: "推手", MaxHP: 2000, BlockCnt: 2}, hp: 2000, cell: [2]float64{1, 2}}
	heavy := &enemy{
		index: 1, hp: 10000, position: [2]float64{2, 2},
		spec: SpawnSpec{Name: "重甲兵", HP: 10000, Weight: 3, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}}},
	}
	heavy.blockedBy = op
	op.blocking = []*enemy{heavy}
	ctx, _ := makeDispTestCtx(spec, []*operator{op}, []*enemy{heavy})

	pushSpec := MechDisplacementSpec{Kind: MechDispPush, DirMode: MechDispDirFacing, ForceLevel: 1.0, HasForce: true}
	// force=1 vs weight=3 (eff=-2): must not move or break block.
	if ApplyMechEnemyDisplacement(op, heavy, pushSpec, "Right", nil, 0) {
		t.Fatalf("expected eff=-2 push to fail")
	}
	if heavy.blockedBy != op {
		t.Fatalf("eff=-2 must preserve block")
	}

	// With weightDelta = -2 (e.g. Angelina weight reduction: weight 3 -> effective weight 1, eff = 0): breaks block and moves ~0.80.
	if !ApplyMechEnemyDisplacement(op, heavy, pushSpec, "Right", nil, -2.0) {
		t.Fatalf("expected weight-reduced eff=0 push to succeed")
	}
	if heavy.blockedBy != nil || len(op.blocking) != 0 {
		t.Fatalf("eff=0 must break block immediately")
	}
	runFramesForDispTest(t, ctx, 0.8)
	dist := heavy.position[0] - 2.0
	if math.Abs(dist-0.80) > 0.05 {
		t.Fatalf("expected simulated eff=0 push distance ~0.80, got %.4f", dist)
	}
}

func TestMechDisplacementDirectionAndTerrainBounds(t *testing.T) {
	// Grid: x in [1..5], y in [1..4] walkable, except (0,2) is a hole and x=6 is a wall.
	var walkable [][2]int
	for x := 1; x <= 5; x++ {
		for y := 1; y <= 4; y++ {
			walkable = append(walkable, [2]int{x, y})
		}
	}
	holes := [][2]int{{0, 2}}
	spec := &Spec{WalkableCells: walkable, HoleCells: holes, SpeedScale: 1.0}
	op := &operator{
		spec: OperatorSpec{Name: "特种", MaxHP: 2000, Cell: [2]int{3, 2}, Range: [][2]int{{3, 2}, {2, 2}, {1, 2}}},
		hp:   2000,
		cell: [2]float64{3, 2},
	}

	// 1. Facing fallback derives "Left" from Range extending to smaller X, pushing enemy into hole (0,2).
	ePit := &enemy{
		index: 1, hp: 50000, rebornLeft: 1, rebornAt: -1, position: [2]float64{1.2, 2.0},
		spec: SpawnSpec{Name: "入坑敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.2, 2.0}}}}},
	}
	// 2. Radial push pushes enemy at (4,3) diagonally toward (+x, +y), clamped by wall at y=4.49 / x=5.49.
	eRadial := &enemy{
		index: 2, hp: 50000, position: [2]float64{4.0, 3.0},
		spec: SpawnSpec{Name: "径向敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{4.0, 3.0}}}}},
	}
	// 3. Pull to explicit target (3,2) stops without overshoot.
	ePull := &enemy{
		index: 3, hp: 50000, position: [2]float64{5.0, 2.0},
		spec: SpawnSpec{Name: "拉近敌", HP: 50000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{5.0, 2.0}}}}},
	}
	// 4. Flying enemy pushed left over hole (0,2) survives unharmed.
	eFly := &enemy{
		index: 4, hp: 50000, position: [2]float64{1.2, 2.0},
		spec: SpawnSpec{Name: "无人机", HP: 50000, Weight: 0, IsFlying: true, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.2, 2.0}}}}},
	}
	ctx, verdict := makeDispTestCtx(spec, []*operator{op}, []*enemy{ePit, eRadial, ePull, eFly})

	if !MechDispIsHoleCell(ctx, [2]int{0, 2}) || MechDispCanWalkCell(ctx, [2]int{6, 2}) {
		t.Fatalf("terrain helper mismatch: hole=%v wallPassable=%v", MechDispIsHoleCell(ctx, [2]int{0, 2}), MechDispCanWalkCell(ctx, [2]int{6, 2}))
	}

	facingPush := MechDisplacementSpec{Kind: MechDispPush, DirMode: MechDispDirFacing, ForceLevel: 2.0, HasForce: true}
	radialPush := MechDisplacementSpec{Kind: MechDispPush, DirMode: MechDispDirRadial, ForceLevel: 3.0, HasForce: true}
	pullToSelf := MechDisplacementSpec{Kind: MechDispPull, DirMode: MechDispDirPullToSelf, ForceLevel: 3.0, HasForce: true}

	if !ApplyMechEnemyDisplacement(op, ePit, facingPush, "", nil, 0) {
		t.Fatalf("expected facing push on ePit to apply")
	}
	if !ApplyMechEnemyDisplacement(op, eRadial, radialPush, "", nil, 0) {
		t.Fatalf("expected radial push on eRadial to apply")
	}
	if !ApplyMechEnemyDisplacement(op, ePull, pullToSelf, "", nil, 0) {
		t.Fatalf("expected pull on ePull to apply")
	}
	if !ApplyMechEnemyDisplacement(op, eFly, facingPush, "", nil, 0) {
		t.Fatalf("expected facing push on eFly to apply")
	}

	runFramesForDispTest(t, ctx, 1.0)

	if ePit.alive() || ePit.rebornLeft != 0 || ePit.lastHitBy != op {
		t.Fatalf("expected ePit instant permanent hole kill attributed to op, alive=%v rebornLeft=%d lastHitBy=%v", ePit.alive(), ePit.rebornLeft, ePit.lastHitBy)
	}
	if !eFly.alive() || eFly.position[0] >= 0.0 {
		t.Fatalf("expected flying enemy to fly past hole unharmed, alive=%v x=%.3f", eFly.alive(), eFly.position[0])
	}
	if eRadial.position[0] <= 4.5 || eRadial.position[0] > 5.50 || eRadial.position[1] <= 3.5 || eRadial.position[1] > 4.50 {
		t.Fatalf("expected radial enemy pushed diagonally and clamped inside wall bounds (<=5.49, <=4.49), got %v", eRadial.position)
	}
	if math.Abs(ePull.position[0]-3.0) > 1e-3 || math.Abs(ePull.position[1]-2.0) > 1e-3 {
		t.Fatalf("expected pulled enemy to stop cleanly at op.cell (3,2) without overshoot, got %v", ePull.position)
	}
	holeKillFound := false
	for _, ev := range verdict.Events {
		if ev.Kind == "hole_kill" && ev.Who == "入坑敌" {
			holeKillFound = true
		}
	}
	if !holeKillFound {
		t.Fatalf("expected hole_kill event in verdict, got %+v", verdict.Events)
	}

	// 5. Path re-anchoring: walking enemy pushed off its route smoothly walks back without teleporting.
	walker := newEnemy(SpawnSpec{
		EnemyID: "w1", Name: "行军敌", HP: 10000, MoveSpeed: 2.0, Weight: 0,
		Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{1, 2}, {5, 2}}, Length: 4.0}},
	}, 10, [2]float64{2.5, 2.0}, nil)
	walker.legIndex = 0
	walker.legU = 1.5
	walker.progress = 1.5
	ctxWalk, _ := makeDispTestCtx(spec, []*operator{op}, []*enemy{walker})

	pushDown := MechDisplacementSpec{Kind: MechDispPush, DirMode: MechDispDirFacing, ForceLevel: 1.0, HasForce: true}
	ApplyMechEnemyDisplacement(op, walker, pushDown, "Down", nil, 0)
	runFramesForDispTest(t, ctxWalk, 0.7)
	if walker.position[1] <= 2.5 {
		t.Fatalf("expected walker pushed south (y > 2.5), got %v", walker.position)
	}
	// Advance until it reconnects and finishes the route.
	runFramesForDispTest(t, ctxWalk, 3.0)
	if !walker.leaked {
		t.Fatalf("expected walker to smoothly reconnect to route and finish, pos=%v legU=%.3f", walker.position, walker.legU)
	}
}

func TestMechDisplacementSelfMoveAndReturn(t *testing.T) {
	walkable := [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}}
	holes := [][2]int{{6, 2}}
	spec := &Spec{WalkableCells: walkable, HoleCells: holes, SpeedScale: 1.0}

	op := &operator{
		spec: OperatorSpec{
			Name: "位移近卫", MaxHP: 4000, BlockCnt: 2,
			Cell:  [2]int{1, 2},
			Range: [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 2}, {6, 2}},
		},
		hp:   4000,
		cell: [2]float64{1, 2},
		pos:  [2]float64{1, 2},
	}
	ally := &operator{
		spec: OperatorSpec{Name: "占位友军", MaxHP: 3000, BlockCnt: 1},
		hp:   3000,
		cell: [2]float64{4, 2},
		pos:  [2]float64{4, 2},
	}
	blocked := &enemy{
		index: 1, hp: 5000, position: [2]float64{1, 2}, blockedBy: op,
		spec: SpawnSpec{Name: "被挡敌", HP: 5000},
	}
	op.blocking = []*enemy{blocked}
	enemyAhead := &enemy{
		index: 2, hp: 5000, position: [2]float64{3, 2},
		spec: SpawnSpec{Name: "前方敌", HP: 5000},
	}
	ctx, verdict := makeDispTestCtx(spec, []*operator{op, ally}, []*enemy{blocked, enemyAhead})

	// 1. Hole cell and occupied cell are rejected by MechSelfDispCanLand.
	if MechSelfDispCanLand(op, [2]int{6, 2}, ctx, nil) {
		t.Fatalf("operator must never land on a hole cell (6,2)")
	}
	if MechSelfDispCanLand(op, [2]int{4, 2}, ctx, nil) {
		t.Fatalf("operator must never land on an occupied cell (4,2)")
	}
	if !MechSelfDispCanLand(op, [2]int{3, 2}, ctx, nil) {
		t.Fatalf("expected (3,2) to be landable")
	}

	// 2. Forward ray scan with StopAtEnemy stops at enemyAhead (3,2), releases block, shifts range, and saves origin (1,2).
	selfSpec := MechSelfDispSpec{
		MoveOnActivate:    true,
		ReturnOnEnd:       true,
		MaxForwardSteps:   5,
		StopAtEnemy:       true,
		RequireDeployable: true,
	}
	if !MechSelfDispOnSkillActivate(op, selfSpec, "Right", nil, []*enemy{blocked, enemyAhead}, ctx, nil, 1.0, verdict) {
		t.Fatalf("expected self-move on skill activate to succeed")
	}
	if op.cell != [2]float64{3, 2} || op.pos != [2]float64{3, 2} {
		t.Fatalf("expected op moved to (3,2), got cell=%v pos=%v", op.cell, op.pos)
	}
	if blocked.blockedBy != nil || len(op.blocking) != 0 {
		t.Fatalf("self-move must release previously blocked enemies")
	}
	if op.targetRange()[0] != [2]int{3, 2} {
		t.Fatalf("expected targetRange shifted by +2 X, got %v", op.targetRange())
	}

	// 3. Return to initial position restores (1,2) and original range.
	if !MechSelfDispOnSkillEnd(op, selfSpec, 10.0, verdict) {
		t.Fatalf("expected return to origin (1,2) to succeed")
	}
	if op.cell != [2]float64{1, 2} || op.targetRange()[0] != [2]int{1, 2} {
		t.Fatalf("expected op returned to (1,2) with restored range, got cell=%v range=%v", op.cell, op.targetRange())
	}

	// 4. If origin is occupied when skill ends, return safely refuses without overlap.
	enemyAhead.hp = 0 // dead enemy no longer stops ray; ally at (4,2) is occupied so ray lands at (5,2)
	if !MechSelfDispOnSkillActivate(op, selfSpec, "Right", nil, []*enemy{enemyAhead}, ctx, nil, 12.0, verdict) {
		t.Fatalf("expected second self-move to succeed")
	}
	if op.cell != [2]float64{5, 2} {
		t.Fatalf("expected ray scan to skip occupied (4,2) and stop before hole (6,2) at (5,2), got %v", op.cell)
	}
	ally.cell = [2]float64{1, 2}
	ally.pos = [2]float64{1, 2}
	if MechSelfDispOnSkillEnd(op, selfSpec, 20.0, verdict) {
		t.Fatalf("expected return to refuse occupied origin (1,2)")
	}
	if op.cell != [2]float64{5, 2} {
		t.Fatalf("op should stay at (5,2) when origin is occupied, got %v", op.cell)
	}

	// 5. Dead operator never returns or moves.
	ally.hp = 0
	op.hasRelocateOrigin = true
	op.relocateOrigin = [2]int{1, 2}
	op.hp = 0
	if MechSelfDispOnSkillEnd(op, selfSpec, 21.0, verdict) {
		t.Fatalf("dead operator must not return to origin")
	}
}

func TestMechDisplacementSkillLifecycleHooks(t *testing.T) {
	walkable := [][2]int{{1, 2}, {2, 2}, {3, 2}, {4, 2}}
	holes := [][2]int{{5, 2}}
	spec := &Spec{WalkableCells: walkable, HoleCells: holes, SpeedScale: 1.0}

	op := &operator{
		spec: OperatorSpec{
			Name: "特种推手", MaxHP: 2500, Cell: [2]int{2, 2},
			Range: [][2]int{{2, 2}, {3, 2}, {4, 2}},
		},
		hp:   2500,
		cell: [2]float64{2, 2},
		pos:  [2]float64{2, 2},
	}
	inRange := &enemy{
		index: 1, hp: 10000, position: [2]float64{4.0, 2.0},
		spec: SpawnSpec{Name: "射程内敌", HP: 10000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{4.0, 2.0}}}}},
	}
	outOfRange := &enemy{
		index: 2, hp: 10000, position: [2]float64{1.0, 2.0},
		spec: SpawnSpec{Name: "射程外敌", HP: 10000, Weight: 0, MoveSpeed: 0, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{1.0, 2.0}}}}},
	}
	ctx, verdict := makeDispTestCtx(spec, []*operator{op}, []*enemy{inRange, outOfRange})

	// 1. Instant push skill (Trigger == OnSkillActivate) only pushes enemies inside op.targetRange().
	zero := 0.0
	dispSpec, _, ok := ParseMechDisplacementSpec("skill", "将攻击范围内的敌人以较大力度推开", map[string]any{"force": 2.0}, &zero)
	if !ok {
		t.Fatalf("expected valid instant push spec")
	}
	_, pushed := MechDispOnSkillActivate(op, &dispSpec, "Right", nil, []*enemy{inRange, outOfRange}, ctx, nil, 0.5, verdict)
	if pushed != 1 {
		t.Fatalf("expected exactly 1 in-range enemy displaced, got %d", pushed)
	}
	runFramesForDispTest(t, ctx, 0.6)
	if inRange.alive() {
		t.Fatalf("expected inRange enemy pushed into hole (5,2) and killed, pos=%v", inRange.position)
	}
	if outOfRange.position[0] != 1.0 {
		t.Fatalf("expected outOfRange enemy untouched, got x=%.4f", outOfRange.position[0])
	}

	// 2. Duration on-hit push skill triggers via MechDispOnHitEnemy.
	dur := 10.0
	hitSpec, _, ok := ParseMechDisplacementSpec("skill", "每次攻击将目标小力推开", map[string]any{"base_force_level": 0.0}, &dur)
	if !ok {
		t.Fatalf("expected valid on-hit push spec")
	}
	if !MechDispOnHitEnemy(op, &hitSpec, "Right", outOfRange, 1.0, verdict) {
		t.Fatalf("expected MechDispOnHitEnemy to displace target")
	}
	runFramesForDispTest(t, ctx, 0.6)
	if outOfRange.position[0] <= 1.5 {
		t.Fatalf("expected outOfRange enemy pushed right by on-hit consumer, got x=%.4f", outOfRange.position[0])
	}

	// 3. Skill deactivate cancels attract sourced from op.
	applyAttract(outOfRange, op.cell, 2.0, 5.0, op)
	if !outOfRange.disp.attractActive {
		t.Fatalf("expected attractActive=true before deactivate")
	}
	MechDispOnSkillDeactivate(op, &hitSpec, 2.0, verdict)
	if outOfRange.disp.attractActive {
		t.Fatalf("expected MechDispOnSkillDeactivate to cancel attract from op")
	}
}
