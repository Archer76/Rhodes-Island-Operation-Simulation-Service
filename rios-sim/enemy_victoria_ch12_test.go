package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestVictoriaCh12_DusklsReviveEmberAndBurnAura(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	now := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &now}
	hook.OnBattleStart(ctx, nil)

	cs := ensureVictoriaCh12Ctx(ctx)
	cs.BurningReeds = [][2]float64{{2.0, 0.0}}

	e := &enemy{
		spec:     SpawnSpec{EnemyID: victoriaCh12Duskls, Name: "深池逐火战士", HP: 5000, ATK: 150, DEF: 50, RES: 50},
		hp:       5000,
		position: [2]float64{1.0, 0.0}, // 距燃烧芦苇 1.0 <= 1.5
		sim:      ctx,
	}
	enemies := []*enemy{e}
	ctx.enemies = &enemies
	hook.OnEnemyInit(e)

	op := &operator{spec: OperatorSpec{Name: "先锋", MaxHP: 3000}, hp: 3000, cell: [2]float64{1.0, 0.0}, sim: ctx}

	// 1. 燃烧芦苇范围内普攻命中附加 100% ATK 灼燃损伤
	hook.OnEnemyAttackHit(e, op, []*operator{op}, ctx.verdict, 1.0)
	if op.element == nil {
		t.Fatalf("expected burning elemental injury applied to operator")
	}
	burnAccum := op.element.max - op.element.ep[elemFire]
	if math.Abs(burnAccum-150.0) > 1e-6 {
		t.Fatalf("expected 150 burn EP within burning reed radius, got %v", burnAccum)
	}
	// 移出燃烧芦苇范围(>1.5)则不再附加灼燃损伤
	e.position = [2]float64{5.0, 0.0}
	hook.OnEnemyAttackHit(e, op, []*operator{op}, ctx.verdict, 2.0)
	burnAccum2 := op.element.max - op.element.ep[elemFire]
	if math.Abs(burnAccum2-150.0) > 1e-6 {
		t.Fatalf("expected no extra burn EP outside reed radius, got %v", burnAccum2)
	}

	// 2. 战士形态致命伤拦截 -> 1s 重生期（无敌/不可阻挡/停止移动与攻击）
	dealt := hook.FilterEnemyDamage(e, 6000, op)
	if dealt != 0 {
		t.Fatalf("expected lethal damage intercepted in warrior form, got %v", dealt)
	}
	if !e.invincible || !e.spec.Unblockable || !hook.CustomEnemyMove(e, 0.1) || hook.EnemyCanTargetOperator(e, op) {
		t.Fatalf("expected invincible/unblockable/immobile/disarmed during 1s revive")
	}

	// 3. 1s 后进入「怨恨的余烬」：HP=5 计次受击、隐匿、不可攻击、不可移动
	hook.TickEnemies(ctx, 1.0, 3.0)
	if e.invincible || e.spec.HP != 5 || e.hp != 5 || (e.targetFree&tfHidden) == 0 {
		t.Fatalf("expected ember form HP=5 & hidden, got inv=%v maxHP=%v hp=%v tf=%v", e.invincible, e.spec.HP, e.hp, e.targetFree)
	}
	if !hook.CustomEnemyMove(e, 0.1) || !hook.OnEnemyAttack(e, op, []*operator{op}, enemies, ctx.verdict, 3.0) {
		t.Fatalf("expected ember form immobile and unable to attack")
	}
	// 计次受击：单次大额伤害仅扣 1 点血
	if d := hook.FilterEnemyDamage(e, 9999, op); d != 1.0 {
		t.Fatalf("expected ember damage clamped to 1.0, got %v", d)
	}
	e.hp -= 1.0

	// 4. 10s 内未被击倒 -> 主动重生回战士形态并满血，移除隐匿
	hook.TickEnemies(ctx, 10.0, 13.0)
	if e.spec.HP != 5000 || e.hp != 5000 || (e.targetFree&tfHidden) != 0 {
		t.Fatalf("expected revive back to warrior HP=5000 & visible, got maxHP=%v hp=%v tf=%v", e.spec.HP, e.hp, e.targetFree)
	}

	// 5. 再次击倒进余烬 -> 承受 5 次伤害后真正击杀
	hook.FilterEnemyDamage(e, 6000, op)
	hook.TickEnemies(ctx, 1.0, 14.0)
	for i := 0; i < 5; i++ {
		d := hook.FilterEnemyDamage(e, 500, op)
		e.hp -= d
	}
	if e.alive() {
		t.Fatalf("expected ember to die after 5 hits, remaining hp=%v", e.hp)
	}
}

func TestVictoriaCh12_SpyRevealAndPostRevealBonuses(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	cases := []struct {
		id         string
		baseSpd    float64
		wantMul    float64
		wantHidden bool
		wantEnh    bool
	}{
		{victoriaCh12Wdnjd, 0.65, (0.65 + 0.05) / 0.65, false, true},
		{victoriaCh12Wdnjd2, 0.65, (0.65 + 0.05) / 0.65, false, true},
		{victoriaCh12Wdyjd, 0.65, (0.65 + 0.20) / 0.65, true, false},
		{victoriaCh12Wdyjd2, 0.65, (0.65 + 0.20) / 0.65, true, false},
		{victoriaCh12Wdpjd, 0.35, 1.0, false, false},
		{victoriaCh12Wdpjd2, 0.35, 1.0, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			hook.OnBattleStart(ctx, nil)
			e := &enemy{
				spec: SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 6500, ATK: 500, MoveSpeed: tc.baseSpd},
				hp:   6500,
				sim:  ctx,
			}
			op := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 4000}, hp: 4000, sim: ctx}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			// 鉴定时未显形：无敌、不攻击、无移速加成
			if !e.invincible || hook.EnemyCanTargetOperator(e, op) || hook.EnemyMoveSpeedMul(e) != 1.0 {
				t.Fatalf("expected unrevealed spy invincible/non-attacking/base speed")
			}

			// 被阻挡并完成两阶段鉴定后显形（每 0.1s +2，共需 30s）
			e.blockedBy = op
			hook.TickEnemies(ctx, 30.0, 31.0)
			if e.invincible || !hook.EnemyCanTargetOperator(e, op) {
				t.Fatalf("expected spy revealed after two-stage detection")
			}
			if mul := hook.EnemyMoveSpeedMul(e); math.Abs(mul-tc.wantMul) > 1e-6 {
				t.Fatalf("expected speed mul %v, got %v", tc.wantMul, mul)
			}
			gotHidden := (e.targetFree & tfHidden) != 0
			if gotHidden != tc.wantHidden {
				t.Fatalf("expected hidden=%v, got %v", tc.wantHidden, gotHidden)
			}
			if tc.wantEnh {
				if sc := hook.EnemyDamageScaleToTarget(e, op); sc != 2.0 {
					t.Fatalf("expected 2.0 enhanced first attack scale, got %v", sc)
				}
				hook.OnEnemyAttackHit(e, op, []*operator{op}, ctx.verdict, 1.5)
				if sc := hook.EnemyDamageScaleToTarget(e, op); sc != 1.0 {
					t.Fatalf("expected enhanced attack consumed after hit, got %v", sc)
				}
			}
		})
	}
}

func TestVictoriaCh12_UnrevealedSpyImmuneToColdFreezeAndTargeting(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	ctx := &simCtx{verdict: &Verdict{}}
	hook.OnBattleStart(ctx, nil)
	e := &enemy{
		spec: SpawnSpec{EnemyID: victoriaCh12Wdnjd2, Name: "寻路密探长", HP: 6500, ATK: 500, MoveSpeed: 0.65},
		hp:   6500,
		sim:  ctx,
	}
	op := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 4000}, hp: 4000, sim: ctx}
	enemies := []*enemy{e}
	ctx.enemies = &enemies
	hook.OnEnemyInit(e)

	if !e.disguisedNeutral {
		t.Fatalf("expected unrevealed spy to have disguisedNeutral=true")
	}
	if enemySelectableByOperator(e, selAbility) {
		t.Fatalf("expected unrevealed spy not selectable by operator")
	}
	e.applyCold(5.0, true)
	e.applyFreeze(5.0, true)
	ctx.SetEnemyFrozen(0, true)
	if e.coldTimer > 0 || e.freezeTimer > 0 || e.frozenSnow {
		t.Fatalf("expected unrevealed spy immune to cold/freeze/snow freeze, got cold=%v freeze=%v snow=%v",
			e.coldTimer, e.freezeTimer, e.frozenSnow)
	}

	// Reveal via blocking + two-stage detection (30s)
	e.blockedBy = op
	hook.TickEnemies(ctx, 30.0, 31.0)
	if e.disguisedNeutral {
		t.Fatalf("expected revealed spy to clear disguisedNeutral")
	}
	if !enemySelectableByOperator(e, selAbility) {
		t.Fatalf("expected revealed blocked spy selectable")
	}
	e.applyCold(3.0, true)
	ctx.SetEnemyFrozen(0, true)
	if e.coldTimer <= 0 || !e.frozenSnow {
		t.Fatalf("expected revealed spy susceptible to cold/snow freeze")
	}
}

func TestVictoriaCh12_WdexgAmmoAndCostDrain(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	for _, tc := range []struct {
		id    string
		drain float64
	}{
		{victoriaCh12Wdexg, 2.0},
		{victoriaCh12Wdexg2, 3.0},
	} {
		t.Run(tc.id, func(t *testing.T) {
			cost := 20.0
			ctx := &simCtx{verdict: &Verdict{}, cost: &cost}
			hook.OnBattleStart(ctx, nil)
			e := &enemy{
				spec: SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 6000, ATK: 600},
				hp:   6000,
				sim:  ctx,
			}
			opFar := &operator{spec: OperatorSpec{Name: "狙击", MaxHP: 2000}, hp: 2000, sim: ctx}
			opBlock := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 4000}, hp: 4000, sim: ctx}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			// 弹药 >= 1 时可远程索敌
			if !hook.EnemyCanTargetOperator(e, opFar) {
				t.Fatalf("expected ranged targeting allowed while ammo > 0")
			}
			// 第 1 发未命中：消耗 1 弹药并累计待扣费用，当前费用不变
			hook.OnEnemyAttack(e, opFar, []*operator{opFar}, enemies, ctx.verdict, 1.0)
			if cost != 20.0 {
				t.Fatalf("expected no cost drain before hit, got %v", cost)
			}
			// 第 2 发命中：消耗第 2 发弹药并一次性扣除累计 2*drain 费用
			hook.OnEnemyAttack(e, opFar, []*operator{opFar}, enemies, ctx.verdict, 2.0)
			hook.OnEnemyAttackHit(e, opFar, []*operator{opFar}, ctx.verdict, 2.0)
			if math.Abs(cost-(20.0-2*tc.drain)) > 1e-6 {
				t.Fatalf("expected stacked cost drain %v, got cost=%v", 2*tc.drain, cost)
			}
			// 第 3 发命中：弹药归 0，扣除 1*drain
			hook.OnEnemyAttack(e, opFar, []*operator{opFar}, enemies, ctx.verdict, 3.0)
			hook.OnEnemyAttackHit(e, opFar, []*operator{opFar}, ctx.verdict, 3.0)
			if math.Abs(cost-(20.0-3*tc.drain)) > 1e-6 {
				t.Fatalf("expected total cost drain %v, got cost=%v", 3*tc.drain, cost)
			}
			// 弹药耗尽后仅可攻击阻挡者
			e.blockedBy = opBlock
			if hook.EnemyCanTargetOperator(e, opFar) {
				t.Fatalf("expected ranged targeting disabled when ammo == 0")
			}
			if !hook.EnemyCanTargetOperator(e, opBlock) {
				t.Fatalf("expected melee targeting of blocker allowed when ammo == 0")
			}
		})
	}
}

func TestVictoriaCh12_WdsmgcHalfHPShadowAndDismiss(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	for _, tc := range []struct {
		id         string
		hp         float64
		wantShadow string
		wantShadHP float64
	}{
		{victoriaCh12Wdsmgc, 9000, victoriaCh12Wdsdw, 9000},
		{victoriaCh12Wdsmgc2, 12000, victoriaCh12Wdsdw2, 12000},
	} {
		t.Run(tc.id, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}, nextEnemyIndex: 1}
			hook.OnBattleStart(ctx, nil)
			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: tc.hp},
				hp:       tc.hp,
				position: [2]float64{3.0, 2.0},
				progress: 4.5,
				sim:      ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			// 血量仍 >50% 不触发
			e.hp = tc.hp * 0.60
			hook.OnEnemyDamagedTyped(e, tc.hp*0.40, "PHYSICAL", nil, 1.0)
			if len(*ctx.enemies) != 1 {
				t.Fatalf("expected no shadow above 50%% HP")
			}

			// 首次 <=50% 召唤 1 只自缚嘲讽虚像
			e.hp = tc.hp * 0.45
			hook.OnEnemyDamagedTyped(e, tc.hp*0.15, "PHYSICAL", nil, 2.0)
			if len(*ctx.enemies) != 2 {
				t.Fatalf("expected 1 shadow summoned at <=50%% HP, got %d enemies", len(*ctx.enemies))
			}
			sh := (*ctx.enemies)[1]
			if sh.spec.EnemyID != tc.wantShadow || sh.spec.HP != tc.wantShadHP || !sh.spec.Unblockable || sh.spec.TauntLevel != 1 {
				t.Fatalf("unexpected shadow spec: %+v", sh.spec)
			}
			// 再次受击不重复召唤
			e.hp = tc.hp * 0.20
			hook.OnEnemyDamagedTyped(e, tc.hp*0.25, "PHYSICAL", nil, 3.0)
			if len(*ctx.enemies) != 2 {
				t.Fatalf("expected shadow summon only once, got %d enemies", len(*ctx.enemies))
			}
			// 本体死亡时虚像同步退场
			e.hp = 0
			hook.OnEnemyDeath(e, ctx, nil, 4.0)
			if sh.alive() {
				t.Fatalf("expected shadow dismissed when caster dies")
			}
		})
	}

	// 沉默时首次跨 50% 尝试失败且不再重试
	t.Run("silenced_fails_once", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}, nextEnemyIndex: 1}
		hook.OnBattleStart(ctx, nil)
		e := &enemy{
			spec:         SpawnSpec{EnemyID: victoriaCh12Wdsmgc, Name: "裂变学徒", HP: 9000},
			hp:           4000,
			silenceTimer: 5.0,
			sim:          ctx,
		}
		enemies := []*enemy{e}
		ctx.enemies = &enemies
		hook.OnEnemyInit(e)
		hook.OnEnemyDamagedTyped(e, 5000, "MAGIC", nil, 1.0)
		e.silenceTimer = 0
		e.hp = 2000
		hook.OnEnemyDamagedTyped(e, 2000, "MAGIC", nil, 7.0)
		if len(*ctx.enemies) != 1 {
			t.Fatalf("expected silenced summon attempt to fail permanently, got %d enemies", len(*ctx.enemies))
		}
	})
}

func TestVictoriaCh12_WdrrlBlockCostAndFirstHitAOE(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	for _, tc := range []struct {
		id  string
		atk float64
	}{
		{victoriaCh12Wdrrl, 800},
		{victoriaCh12Wdrrl2, 1200},
	} {
		t.Run(tc.id, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			hook.OnBattleStart(ctx, nil)
			e := &enemy{
				spec: SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 20000, ATK: tc.atk},
				hp:   20000,
				sim:  ctx,
			}
			hook.OnEnemyInit(e)
			if bc := hook.EnemyBlockCost(e); bc != 3 {
				t.Fatalf("expected block cost 3, got %d", bc)
			}

			opCenter := &operator{spec: OperatorSpec{Name: "中", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{2, 2}, sim: ctx}
			opCross := &operator{spec: OperatorSpec{Name: "右", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{3, 2}, sim: ctx}
			opDiag := &operator{spec: OperatorSpec{Name: "斜", MaxHP: 5000, DEF: 0}, hp: 5000, cell: [2]float64{3, 3}, sim: ctx}
			ops := []*operator{opCenter, opCross, opDiag}

			// 首次攻击触发十字 5 格 150% ATK 物理溅射
			if !hook.OnEnemyAttack(e, opCenter, ops, []*enemy{e}, ctx.verdict, 1.0) {
				t.Fatalf("expected first attack intercepted by AOEAttack")
			}
			wantDmg := tc.atk * 1.5
			if math.Abs((5000-opCenter.hp)-wantDmg) > 1e-6 || math.Abs((5000-opCross.hp)-wantDmg) > 1e-6 {
				t.Fatalf("expected center & cross to take %.0f dmg, got %.1f / %.1f", wantDmg, 5000-opCenter.hp, 5000-opCross.hp)
			}
			if opDiag.hp != 5000 {
				t.Fatalf("expected diagonal unit outside cross-5 unaffected, got hp=%v", opDiag.hp)
			}
			// 第二次攻击恢复普通单体攻击
			if hook.OnEnemyAttack(e, opCenter, ops, []*enemy{e}, ctx.verdict, 4.0) {
				t.Fatalf("expected AOEAttack to trigger only once")
			}
		})
	}
}

func TestVictoriaCh12_WdarftBornBugsAndSeedSelfDestruct(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	for _, tc := range []struct {
		id      string
		wantBug string
		wantHP  float64
		wantATK float64
	}{
		{victoriaCh12Wdarft, victoriaCh12Nhfly, 1200, 750},
		{victoriaCh12Wdarft2, victoriaCh12Nhfly2, 1550, 1250},
	} {
		t.Run(tc.id, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}, nextEnemyIndex: 1}
			hook.OnBattleStart(ctx, nil)
			legs := []LegSpec{{Kind: "walk", Points: [][2]float64{{2, 1}, {8, 1}}, Length: 6}}
			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 30000, Legs: legs},
				hp:       30000,
				position: [2]float64{3.0, 1.0},
				legU:     1.0,
				progress: 1.0,
				sim:      ctx,
			}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			if !e.spec.IsFlying || hook.EnemyCanTargetOperator(e, nil) || !hook.OnEnemyAttack(e, nil, nil, enemies, ctx.verdict, 0) {
				t.Fatalf("expected wdarft flying & non-attacking")
			}
			// 10s 触发 0.7s 延迟，10.5s 尚未出虫
			hook.TickEnemies(ctx, 10.0, 10.0)
			hook.TickEnemies(ctx, 0.5, 10.5)
			if len(*ctx.enemies) != 1 {
				t.Fatalf("expected no bugs before 0.7s delay")
			}
			// 再过 0.2s（10.7s）生成 3 只种子：自身、左 1.0、右 1.0
			hook.TickEnemies(ctx, 0.2, 10.7)
			if len(*ctx.enemies) != 4 {
				t.Fatalf("expected 3 bugs spawned, got total %d enemies", len(*ctx.enemies))
			}
			wantXs := []float64{3.0, 2.0, 4.0}
			for i, wx := range wantXs {
				bug := (*ctx.enemies)[1+i]
				if bug.spec.EnemyID != tc.wantBug || bug.spec.HP != tc.wantHP || bug.spec.ATK != tc.wantATK {
					t.Fatalf("unexpected bug[%d] spec: %+v", i, bug.spec)
				}
				if math.Abs(bug.position[0]-wx) > 1e-6 {
					t.Fatalf("expected bug[%d] x=%v, got %v", i, wx, bug.position[0])
				}
			}

			// 种子普攻结束：晕眩时不自毁；未受控时自毁
			bug := (*ctx.enemies)[1]
			bug.stunTimer = 1.0
			hook.OnEnemyAttackHit(bug, nil, nil, ctx.verdict, 11.0)
			if !bug.alive() {
				t.Fatalf("expected stunned seed not to self-destruct")
			}
			bug.stunTimer = 0
			hook.OnEnemyAttackHit(bug, nil, nil, ctx.verdict, 12.0)
			if bug.alive() || bug.spec.LifeCost != 0 {
				t.Fatalf("expected uncontrolled seed to self-destruct with LifeCost=0")
			}
		})
	}
}

func TestVictoriaCh12_WdgyhtBlinkAndDelayedStrike(t *testing.T) {
	hook := victoriaCh12BattleHook{}
	for _, tc := range []struct {
		id  string
		atk float64
	}{
		{victoriaCh12Wdgyht, 2250},
		{victoriaCh12Wdgyht2, 1800},
	} {
		t.Run(tc.id, func(t *testing.T) {
			ctx := &simCtx{verdict: &Verdict{}}
			hook.OnBattleStart(ctx, nil)
			legs := []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 0}, {5, 0}}, Length: 5}}
			e := &enemy{
				spec:     SpawnSpec{EnemyID: tc.id, Name: tc.id, HP: 36000, ATK: tc.atk, Legs: legs},
				hp:       36000,
				position: [2]float64{1.0, 0.0},
				legU:     1.0,
				progress: 1.0,
				sim:      ctx,
			}
			op := &operator{spec: OperatorSpec{Name: "重装", MaxHP: 6000, DEF: 0}, hp: 6000, cell: [2]float64{1.0, 0.0}, sim: ctx}
			e.blockedBy = op
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			hook.OnEnemyInit(e)

			if !e.spec.Immunities["unbalancedImmune"] {
				t.Fatalf("expected unbalancedImmune on wdgyht")
			}
			// 前两次攻击蓄满 2 SP（走常规普攻）
			if hook.OnEnemyAttack(e, op, []*operator{op}, enemies, ctx.verdict, 1.0) {
				t.Fatalf("expected 1st attack normal")
			}
			if hook.OnEnemyAttack(e, op, []*operator{op}, enemies, ctx.verdict, 2.0) {
				t.Fatalf("expected 2nd attack normal")
			}
			// 第 3 次被阻挡攻击触发闪现
			if !hook.OnEnemyAttack(e, op, []*operator{op}, enemies, ctx.verdict, 3.0) {
				t.Fatalf("expected 3rd attack to trigger blink")
			}
			if e.blockedBy != nil || !e.spec.Unblockable || !e.invincible || !hook.CustomEnemyMove(e, 0.1) {
				t.Fatalf("expected blink to release block & grant unblockable/invincible")
			}
			// 0.3s 时对原阻挡者造成 100% ATK 物理伤害
			hook.TickEnemies(ctx, 0.3, 3.3)
			if math.Abs((6000-op.hp)-tc.atk) > 1e-6 {
				t.Fatalf("expected %.0f delayed blink strike at 0.3s, got %.1f", tc.atk, 6000-op.hp)
			}
			// 再推进 1.7s（共 2.0s）完成 1.5 格瞬移并恢复常态
			hook.TickEnemies(ctx, 1.7, 5.0)
			if math.Abs(e.position[0]-2.5) > 1e-6 || math.Abs(e.progress-2.5) > 1e-6 {
				t.Fatalf("expected blink displacement 1.5 tiles to x=2.5, got x=%v progress=%v", e.position[0], e.progress)
			}
			if e.spec.Unblockable || e.invincible || hook.CustomEnemyMove(e, 0.1) {
				t.Fatalf("expected unblockable/invincible cleared after 2s blink")
			}
		})
	}
}

func TestVictoriaCh12_WdbshdSelfLossHPAndElementImmunity(t *testing.T) {
	hook := victoriaCh12BattleHook{}

	// L0: 250 HP/s 自伤，14s 归零死亡
	t.Run("L0_loss_250_per_sec", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		hook.OnBattleStart(ctx, nil)
		e := &enemy{
			spec: SpawnSpec{EnemyID: victoriaCh12Wdbshd, Name: "解构畸变体", HP: 3500},
			hp:   3500,
			sim:  ctx,
		}
		enemies := []*enemy{e}
		ctx.enemies = &enemies
		hook.OnEnemyInit(e)

		if !e.spec.IsFlying {
			t.Fatalf("expected wdbshd flying")
		}
		hook.TickEnemies(ctx, 4.0, 4.0)
		if math.Abs(e.hp-2500.0) > 1e-6 {
			t.Fatalf("expected hp=2500 after 4s at 250/s, got %v", e.hp)
		}
		hook.TickEnemies(ctx, 10.0, 14.0)
		if e.alive() {
			t.Fatalf("expected wdbshd to die at 14s, remaining hp=%v", e.hp)
		}
	})

	// L1 / 磨难: 300 HP/s 自伤 + 取消外部敌方来源元素损伤
	t.Run("L1_loss_300_and_element_cancel", func(t *testing.T) {
		ctx := &simCtx{verdict: &Verdict{}}
		hook.OnBattleStart(ctx, nil)
		e := &enemy{
			spec: SpawnSpec{EnemyID: victoriaCh12Wdbshd, Name: "解构畸变体", HP: 5000},
			hp:   5000,
			sim:  ctx,
		}
		enemies := []*enemy{e}
		ctx.enemies = &enemies
		hook.OnEnemyInit(e)

		hook.TickEnemies(ctx, 5.0, 5.0)
		if math.Abs(e.hp-3500.0) > 1e-6 {
			t.Fatalf("expected hp=3500 after 5s at 300/s, got %v", e.hp)
		}
		if got := hook.FilterEnemyElementInjury(e, elemDark, 200, nil, 5.0); got != 0 {
			t.Fatalf("expected non-operator element injury cancelled to 0, got %v", got)
		}
		op := &operator{spec: OperatorSpec{Name: "术师"}}
		if got := hook.FilterEnemyElementInjury(e, elemDark, 200, op, 5.0); got != 200 {
			t.Fatalf("expected operator element injury preserved at 200, got %v", got)
		}
	})
}

func TestMainlineCivilians_FriendlyNeutralNoLeak(t *testing.T) {
	// 1. Ch.12 诺伯特平民（enemy_1313_wdfmr）：必须为 friendlyNeutral，走入蓝门不计漏怪，并触发护送 +2 CostMax
	spec12 := &Spec{
		Stage: "hard_12-04", FPS: 30, MaxTime: 30, Life: 3,
		CostInit: 10, CostMax: 20, CostTime: 1.0, SpeedScale: 1.0,
		Mechanisms: []string{mainVictoriaID},
		MechConfig: map[string]json.RawMessage{
			mainVictoriaID: json.RawMessage(`{"enabled":true,"chapter":12}`),
		},
		Spawns: []SpawnSpec{{
			Time: 0, Name: "诺伯特平民", EnemyID: "enemy_1313_wdfmr",
			HP: 3000, MoveSpeed: 1.0, LifeCost: 0,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {3, 1}}, Length: 3}},
		}},
	}
	v12, err := runSim(spec12)
	if err != nil {
		t.Fatalf("runSim Ch.12 civilian failed: %v", err)
	}
	if !v12.Won || v12.Leaks != 0 || len(v12.LeakEvents) != 0 || v12.Life != 3 {
		t.Fatalf("expected Ch.12 civilian escort win with 0 leaks, got won=%v leaks=%d leakEvents=%v life=%d",
			v12.Won, v12.Leaks, v12.LeakEvents, v12.Life)
	}

	// 2. Ch.08 乌萨斯平民（enemy_1114_ursciv）：必须为 friendlyNeutral，走入蓝门不计漏怪
	spec08 := &Spec{
		Stage: "hard_08-04", FPS: 30, MaxTime: 30, Life: 3,
		CostInit: 10, CostMax: 99, CostTime: 1.0, SpeedScale: 1.0,
		Mechanisms: []string{mainReunionID},
		MechConfig: map[string]json.RawMessage{
			mainReunionID: json.RawMessage(`{"enabled":true}`),
		},
		Spawns: []SpawnSpec{{
			Time: 0, Name: "乌萨斯平民", EnemyID: "enemy_1114_ursciv",
			HP: 3000, MoveSpeed: 1.0, LifeCost: 0,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{0, 1}, {3, 1}}, Length: 3}},
		}},
	}
	v08, err := runSim(spec08)
	if err != nil {
		t.Fatalf("runSim Ch.08 civilian failed: %v", err)
	}
	if !v08.Won || v08.Leaks != 0 || len(v08.LeakEvents) != 0 || v08.Life != 3 {
		t.Fatalf("expected Ch.08 civilian escort win with 0 leaks, got won=%v leaks=%d leakEvents=%v life=%d",
			v08.Won, v08.Leaks, v08.LeakEvents, v08.Life)
	}
}
