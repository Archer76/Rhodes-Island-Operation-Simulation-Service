package main

import (
	"math"
	"testing"
)

func newCh09TestCtx(ops []*operator, enemies []*enemy) (*simCtx, *Verdict) {
	now := 0.0
	verdict := &Verdict{}
	ctx := &simCtx{
		spec:           &Spec{RangedEnemies: true},
		ops:            &ops,
		enemies:        &enemies,
		time:           &now,
		verdict:        verdict,
		nextEnemyIndex: len(enemies),
	}
	for _, op := range ops {
		if op != nil {
			op.sim = ctx
		}
	}
	for _, e := range enemies {
		if e != nil {
			e.sim = ctx
		}
	}
	ensureVictoriaCh09Ctx(ctx)
	return ctx, verdict
}

func makeCh09TestOp(name string, cell [2]float64, hp, def, res float64, block int) *operator {
	return &operator{
		spec: OperatorSpec{
			Name:     name,
			MaxHP:    hp,
			DEF:      def,
			RES:      res,
			BlockCnt: block,
		},
		hp:        hp,
		cell:      cell,
		deathTime: -1,
	}
}

// 1. 深池方阵步兵 / 指挥官：折射 +70 RES（可沉默）+ 半径 1.5 内其他方阵 +200 DEF（无限叠加、不可沉默）
func TestVictoriaCh09_DuphlxAuraAndRefracting(t *testing.T) {
	ctx, _ := newCh09TestCtx(nil, nil)
	e1 := newEnemy(SpawnSpec{EnemyID: victoriaCh09Duphlx, Name: "方阵步兵", HP: 4000, DEF: 300, RES: 0, RefractingResDelta: 70}, 0, [2]float64{2, 2}, ctx)
	e2 := newEnemy(SpawnSpec{EnemyID: victoriaCh09Duphlx2, Name: "方阵指挥官", HP: 6000, DEF: 400, RES: 0, RefractingResDelta: 70}, 1, [2]float64{3.2, 2}, ctx)
	e3 := newEnemy(SpawnSpec{EnemyID: victoriaCh09Duphlx, Name: "方阵步兵B", HP: 4000, DEF: 300, RES: 0}, 2, [2]float64{2, 3.4}, ctx)
	far := newEnemy(SpawnSpec{EnemyID: victoriaCh09Duphlx, Name: "远处方阵", HP: 4000, DEF: 300, RES: 0}, 3, [2]float64{6, 2}, ctx)
	*ctx.enemies = []*enemy{e1, e2, e3, far}

	// e1 半径 1.5 内有 e2 (1.2) 和 e3 (1.4)，合计 +400 DEF；far 不在范围内
	if got := e1.def(); math.Abs(got-700) > 1e-6 {
		t.Fatalf("expected duphlx DEF=700 (300+200*2), got %.2f", got)
	}
	if got := far.def(); math.Abs(got-300) > 1e-6 {
		t.Fatalf("expected far duphlx DEF=300, got %.2f", got)
	}
	// 折射 +70 RES
	if got := e1.res(); math.Abs(got-70) > 1e-6 {
		t.Fatalf("expected duphlx refracting RES=70, got %.2f", got)
	}
	// 沉默后：折射关闭（RES=0），但方阵防御光环不可沉默（DEF 仍为 700）
	e1.silenceTimer = 5.0
	e1.refraction.Silence(true)
	e2.silenceTimer = 5.0
	e3.silenceTimer = 5.0
	if got := e1.res(); math.Abs(got-0) > 1e-6 {
		t.Fatalf("expected silenced duphlx RES=0, got %.2f", got)
	}
	if got := e1.def(); math.Abs(got-700) > 1e-6 {
		t.Fatalf("expected duphlx auraDefup unsilenceable DEF=700, got %.2f", got)
	}
}

// 2. 深池飞行兵 / 飞行大队队长：初始近地悬浮+失衡免疫 -> 受控后永久切步行模式(仅近战)+0.5s晕眩
func TestVictoriaCh09_DuroktHoverAndLand(t *testing.T) {
	op := makeCh09TestOp("干员", [2]float64{3, 2}, 3000, 300, 0, 2)
	ctx, _ := newCh09TestCtx([]*operator{op}, nil)
	e := newEnemy(SpawnSpec{
		EnemyID: victoriaCh09Durokt2, Name: "飞行大队队长", HP: 8000, ATK: 550, DEF: 450,
		ApplyWay: "ALL", AttackRange: 1.3,
	}, 0, [2]float64{2, 2}, ctx)
	*ctx.enemies = []*enemy{e}

	if !e.spec.IsFlying {
		t.Fatalf("expected durokt to start hovering (IsFlying=true)")
	}
	if !e.isShiftImmune() {
		t.Fatalf("expected hovering durokt to be unbalanced-immune")
	}
	if got := e.res(); math.Abs(got-70) > 1e-6 {
		t.Fatalf("expected durokt refracting RES=70, got %.2f", got)
	}

	// 施加束缚触发落地
	e.bindTimer = 1.0
	dispatchActivityTickEnemies(ctx, 0.1, 0.1)

	if e.spec.IsFlying {
		t.Fatalf("expected durokt to switch permanently to walking mode (IsFlying=false)")
	}
	if e.spec.ApplyWay != "MELEE" {
		t.Fatalf("expected landed durokt ApplyWay=MELEE, got %s", e.spec.ApplyWay)
	}
	if e.isShiftImmune() {
		t.Fatalf("expected landed durokt to lose unbalanced immunity")
	}
	if e.stunTimer < 0.5-1e-6 {
		t.Fatalf("expected landed durokt to receive >=0.5s stun, got %.3f", e.stunTimer)
	}
	// 步行模式未阻挡时不可远程索敌
	if dispatchActivityEnemyCanTargetOperator(e, op) {
		t.Fatalf("expected landed durokt not to target unblocked operator")
	}
	// 被阻挡后可攻击阻挡者
	e.blockedBy = op
	if !dispatchActivityEnemyCanTargetOperator(e, op) {
		t.Fatalf("expected landed durokt to target its blocker")
	}
}

// 3. 深池焚毁者 / 队长：焚毁引导(0.5s 12%法伤+6%灼燃, 可沉默打断) + 可沉默不死爆炸(100%法伤+10000%真伤连锁)
func TestVictoriaCh09_DuspfrFlameAndDeadBoom(t *testing.T) {
	op := makeCh09TestOp("重装", [2]float64{3, 2}, 5000, 500, 0, 3)
	ctx, _ := newCh09TestCtx([]*operator{op}, nil)
	e1 := newEnemy(SpawnSpec{
		EnemyID: victoriaCh09Duspfr, Name: "焚毁者A", HP: 8000, ATK: 500, DEF: 400,
		ApplyWay: "RANGED", AttackRange: 1.5,
	}, 0, [2]float64{2, 2}, ctx)
	e2 := newEnemy(SpawnSpec{
		EnemyID: victoriaCh09Duspfr2, Name: "焚毁者队长B", HP: 10000, ATK: 600, DEF: 550,
		ApplyWay: "RANGED", AttackRange: 1.5,
	}, 1, [2]float64{2.5, 2}, ctx)
	*ctx.enemies = []*enemy{e1, e2}

	// 推进 0.6s：e1 与 e2 各自开始引导 Flame 并完成 1 次 0.5s 伤害跳（500*0.12=60, 600*0.12=72 => 总 132 法伤）
	for i := 1; i <= 6; i++ {
		dispatchActivityTickEnemies(ctx, 0.1, float64(i)*0.1)
	}
	dealt := 5000 - op.hp
	if math.Abs(dealt-132) > 1e-4 {
		t.Fatalf("expected 132 arts damage from one 0.5s Flame tick of both duspfr, got %.2f", dealt)
	}
	if op.element == nil {
		t.Fatalf("expected burning elemental injury applied to operator")
	}
	// 灼燃损伤：500*0.06 + 600*0.06 = 30 + 36 = 66
	burnAccum := op.element.max - op.element.ep[elemFire]
	if math.Abs(burnAccum-66) > 1e-4 {
		t.Fatalf("expected 66 burning EP injury, got %.2f", burnAccum)
	}

	// 沉默 e1 应立即打断其 Flame 引导并进入 10s CD
	e1.silenceTimer = 2.0
	dispatchActivityTickEnemies(ctx, 0.1, 0.7)
	cs, _ := getCtxActState[victoriaCh09CtxState](ctx, victoriaCh09ID)
	if cs.Enemies[e1].FlameActive {
		t.Fatalf("expected silenced duspfr Flame channel to break immediately")
	}

	// 解除 e1 沉默并给予致命伤害：触发不死并爆炸，对 op 造成 500 法伤，并对 e2 造成 10000% ATK (50000) 真伤
	e1.silenceTimer = 0
	hpBeforeBoom := op.hp
	e1.takeTyped(99999, "TRUE", op, true)
	if !e1.alive() || !cs.Enemies[e1].DeadBoomActive {
		t.Fatalf("expected duspfr to enter DeadBoom undying state on lethal damage")
	}
	// 下一帧结算 e1 的爆炸(500法伤)并向 e2 施加 10000% 真伤，触发 e2 连锁爆炸(600法伤)，合计 1100 法伤且两者皆死
	dispatchActivityTickEnemies(ctx, 0.1, 0.8)
	if e1.alive() || e2.alive() {
		t.Fatalf("expected both e1 and chained e2 to die after DeadBoom, alive: e1=%v e2=%v", e1.alive(), e2.alive())
	}
	if math.Abs((hpBeforeBoom-op.hp)-1100) > 1e-4 {
		t.Fatalf("expected chained e1+e2 DeadBoom to deal 1100 arts to op, got %.2f", hpBeforeBoom-op.hp)
	}

	// 验证沉默时不会触发不死爆炸
	e3 := newEnemy(SpawnSpec{
		EnemyID: victoriaCh09Duspfr, Name: "被沉默焚毁者", HP: 1000, ATK: 500, AttackRange: 1.5,
	}, 2, [2]float64{2, 2}, ctx)
	*ctx.enemies = append(*ctx.enemies, e3)
	e3.silenceTimer = 3.0
	e3.takeTyped(5000, "TRUE", op, true)
	if e3.alive() {
		t.Fatalf("expected silenced duspfr to die normally without DeadBoom undying")
	}
}

// 4 & 5. 深池伙友卫队/精英 & 深池伙友影刃/精英：双向协同（卫队 -30 攻速力场 + 折射 + 嘲讽；影刃隐匿 + 攻击间隔 -1.2/-1.3s）
func TestVictoriaCh09_DuholyAndDushdoSynergy(t *testing.T) {
	opNear := makeCh09TestOp("近身干员", [2]float64{2.8, 2}, 3000, 300, 0, 2)
	opFar := makeCh09TestOp("远端干员", [2]float64{5.0, 2}, 3000, 300, 0, 2)
	ctx, _ := newCh09TestCtx([]*operator{opNear, opFar}, nil)

	guard := newEnemy(SpawnSpec{EnemyID: victoriaCh09Duholy, Name: "伙友卫队", HP: 15000, ATK: 900, DEF: 900}, 0, [2]float64{2, 2}, ctx)
	blade := newEnemy(SpawnSpec{EnemyID: victoriaCh09Dushdo, Name: "伙友影刃", HP: 12000, ATK: 400, Interval: 2.1}, 1, [2]float64{3.0, 2}, ctx)
	bladeElite := newEnemy(SpawnSpec{EnemyID: victoriaCh09Dushdo2, Name: "伙友影刃精英", HP: 15000, ATK: 580, Interval: 2.1}, 2, [2]float64{2, 3.0}, ctx)
	*ctx.enemies = []*enemy{guard, blade, bladeElite}

	// 卫队：折射 +70 RES，基础嘲讽 +1
	if got := guard.res(); math.Abs(got-70) > 1e-6 {
		t.Fatalf("expected duholy refracting RES=70, got %.2f", got)
	}
	if guard.tauntDelta < 1.0 {
		t.Fatalf("expected duholy tauntDelta>=1, got %.2f", guard.tauntDelta)
	}
	// 影刃：隐匿
	if blade.targetFree&tfHidden == 0 || bladeElite.targetFree&tfHidden == 0 {
		t.Fatalf("expected dushdo/dushdo_2 to have tfHidden stealth")
	}

	// 协同生效（距离 1.0 <= 1.4）
	dispatchActivityTickEnemies(ctx, 0.1, 0.1)
	if got := dispatchActivityOperatorAspdDelta(opNear); math.Abs(got-(-30)) > 1e-6 {
		t.Fatalf("expected opNear ASPD delta=-30 from duholy aura, got %.2f", got)
	}
	if got := dispatchActivityOperatorAspdDelta(opFar); got != 0 {
		t.Fatalf("expected opFar ASPD delta=0 outside 1.1 radius, got %.2f", got)
	}
	if math.Abs(blade.interval()-0.9) > 1e-6 {
		t.Fatalf("expected dushdo interval=0.9 (2.1-1.2), got %.4f", blade.interval())
	}
	if math.Abs(bladeElite.interval()-0.8) > 1e-6 {
		t.Fatalf("expected dushdo_2 interval=0.8 (2.1-1.3), got %.4f", bladeElite.interval())
	}

	// 移走卫队后协同失效，影刃恢复 2.1s 间隔
	guard.position = [2]float64{10, 10}
	dispatchActivityTickEnemies(ctx, 0.1, 0.2)
	if math.Abs(blade.interval()-2.1) > 1e-6 {
		t.Fatalf("expected dushdo interval restored to 2.1, got %.4f", blade.interval())
	}
	if got := dispatchActivityOperatorAspdDelta(opNear); got != 0 {
		t.Fatalf("expected opNear ASPD delta=0 when duholy moved away, got %.2f", got)
	}
}

// 6 & 7. 深池塑能术师/队长 & 净浊之焰：阻挡/未阻挡召唤 + 10s 攻击力线性衰减至 30% + 遇低地干员爆炸(100%法伤+100%灼燃)
func TestVictoriaCh09_DusocrAndDufrbl(t *testing.T) {
	melee := makeCh09TestOp("近战干员", [2]float64{5, 2}, 4000, 400, 0, 2)
	ranged := makeCh09TestOp("高台干员", [2]float64{5, 3}, 2000, 100, 0, 0)
	ctx, _ := newCh09TestCtx([]*operator{melee, ranged}, nil)

	caster := newEnemy(SpawnSpec{
		EnemyID: victoriaCh09Dusocr2, Name: "塑能术师队长", HP: 20000, ATK: 0, DEF: 550, RES: 50,
		Legs: []LegSpec{
			{Kind: "wait", Seconds: 5.0},
			{Kind: "walk", Points: [][2]float64{{2, 2}, {6, 2}}, Length: 4},
		},
	}, 0, [2]float64{2, 2}, ctx)
	*ctx.enemies = []*enemy{caster}

	// 塑能术师不普攻
	if !dispatchActivityOnEnemyAttack(caster, melee, *ctx.ops, *ctx.enemies, ctx.verdict, 0) {
		t.Fatalf("expected dusocr to suppress normal attack")
	}

	// 未被阻挡时初动 5s 召唤 1 个净浊之焰（即使被沉默也不可沉默）
	caster.silenceTimer = 10.0
	for i := 1; i <= 50; i++ {
		dispatchActivityTickEnemies(ctx, 0.1, float64(i)*0.1)
	}
	if len(*ctx.enemies) != 2 {
		t.Fatalf("expected dusocr_2 to summon 1 dufrbl_2 at t=5.0s, got total enemies=%d", len(*ctx.enemies))
	}
	fb := (*ctx.enemies)[1]
	if fb.spec.EnemyID != victoriaCh09Dufrbl2 || !fb.invincible || fb.targetFree&tfUntargetable == 0 {
		t.Fatalf("unexpected summoned fireball state: id=%s inv=%v tf=%v", fb.spec.EnemyID, fb.invincible, fb.targetFree)
	}
	// 满状态 ATK = 600
	if math.Abs(fb.atk()-600) > 1e-6 {
		t.Fatalf("expected initial dufrbl_2 ATK=600, got %.2f", fb.atk())
	}

	// 经过 5.0s 后，攻击力应衰减 35%（600 * (1 - 0.7*0.5) = 390）
	for i := 1; i <= 50; i++ {
		dispatchActivityTickEnemies(ctx, 0.1, 5.0+float64(i)*0.1)
	}
	if math.Abs(fb.atk()-390) > 1e-4 {
		t.Fatalf("expected dufrbl_2 ATK=390 after 5.0s decay, got %.2f", fb.atk())
	}

	// 移动净浊之焰至近战干员所在格 (5,2) 触发爆炸：近战与距 1.0(<=1.8) 的高台干员均受 390 法伤 + 390 灼燃损伤
	fb.position = [2]float64{5, 2}
	dispatchActivityTickEnemies(ctx, 0.1, 10.1)
	if fb.alive() {
		t.Fatalf("expected dufrbl_2 to die immediately after exploding")
	}
	// 衰减到 5.1s：steps=51 -> 600*(1 - 0.7*0.51) = 385.8
	wantDmg := 600.0 * (1.0 - 0.7*0.51)
	if math.Abs((4000-melee.hp)-wantDmg) > 1e-3 {
		t.Fatalf("expected melee to take %.2f arts from dufrbl_2, got %.2f", wantDmg, 4000-melee.hp)
	}
	if math.Abs((2000-ranged.hp)-wantDmg) > 1e-3 {
		t.Fatalf("expected ranged within 1.8 to take %.2f arts from dufrbl_2, got %.2f", wantDmg, 2000-ranged.hp)
	}
	if melee.element == nil || math.Abs((melee.element.max-melee.element.ep[elemFire])-wantDmg) > 1e-3 {
		t.Fatalf("expected melee burning EP=%.2f, got %v", wantDmg, melee.element)
	}

	// 验证满 10s 未接触目标时自动消散
	fb2 := newEnemy(SpawnSpec{EnemyID: victoriaCh09Dufrbl, Name: "净浊之焰", HP: 100, ATK: 500}, 99, [2]float64{0, 0}, ctx)
	*ctx.enemies = append(*ctx.enemies, fb2)
	for i := 1; i <= 100; i++ {
		dispatchActivityTickEnemies(ctx, 0.1, 11.0+float64(i)*0.1)
	}
	if fb2.alive() {
		t.Fatalf("expected dufrbl to self-destruct after 10s")
	}
}
