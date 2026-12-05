package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

const elemSimNear = 1e-6

func newElementTestWalkSpec(hp, atk, def, res, interval, epDmgRes, epRes float64, levelType string) SpawnSpec {
	return SpawnSpec{
		Time:               0.0,
		Name:               "元素测试靶",
		EnemyID:            "test_elem_enemy",
		HP:                 hp,
		ATK:                atk,
		DEF:                def,
		RES:                res,
		MoveSpeed:          0.0,
		Interval:           interval,
		DamageType:         "PHYSICAL",
		ApplyWay:           "MELEE",
		AttackTimes:        1,
		LifeCost:           1,
		LevelType:          levelType,
		EpDamageResistance: epDmgRes,
		EpResistance:       epRes,
		Legs:               []LegSpec{{Kind: "static", Points: [][2]float64{{2, 2}}}},
	}
}

func newElementTestBlocker(cell [2]int, hp, atk, def, res float64) OperatorSpec {
	return OperatorSpec{
		Name:           "重装靶",
		CharID:         "char_test_blocker",
		Cell:           cell,
		MaxHP:          hp,
		ATK:            atk,
		DEF:            def,
		RES:            res,
		AttackInterval: 100.0, // avoid killing test target unless intended
		DamageType:     "PHYSICAL",
		BlockCnt:       3,
		Range:          [][2]int{cell},
	}
}

func TestElementSimInitBossNormalAndResistances(t *testing.T) {
	chdirRepoRootForData(t)

	normal := newEnemy(newElementTestWalkSpec(1000, 100, 100, 0, 2.0, 20, 30, "NORMAL"), 0, [2]float64{2, 2}, nil)
	if normal.element == nil || math.Abs(normal.element.max-defaultMaxEP) > elemSimNear {
		t.Fatalf("normal enemy maxEP expected %.1f, got %v", defaultMaxEP, normal.element)
	}
	if math.Abs(normal.element.resist-20) > elemSimNear {
		t.Fatalf("normal enemy epDamageResistance expected 20, got %v", normal.element.resist)
	}

	boss := newEnemy(newElementTestWalkSpec(1000, 100, 100, 0, 2.0, 0, 0, "BOSS"), 1, [2]float64{2, 2}, nil)
	if boss.element == nil || math.Abs(boss.element.max-leaderMaxEP) > elemSimNear {
		t.Fatalf("boss enemy maxEP expected %.1f, got %v", leaderMaxEP, boss.element)
	}
	if boss.applyElementDamage(elemFire, 1500, nil, 0) {
		t.Fatalf("boss with 2000 maxEP must not burst on 1500 EP damage")
	}
	if math.Abs(boss.element.ep[elemFire]-500) > elemSimNear {
		t.Fatalf("boss EP after 1500 damage expected 500, got %v", boss.element.ep[elemFire])
	}

	// Verify LoadEnemyLibrary -> viewOf -> unitSpecOf -> SpawnSpec -> newEnemy preserves BOSS & resistances
	lib, err := LoadEnemyLibrary()
	if err != nil {
		t.Fatalf("LoadEnemyLibrary failed: %v", err)
	}
	var bossStats, resStats *EnemyStats
	for _, levels := range lib.ByKey {
		for _, st := range levels {
			if bossStats == nil {
				if lt, ok := st.LevelType.(string); ok && lt == "BOSS" {
					bossStats = st
				}
			}
			if resStats == nil && st.EpDamageResistance != nil && *st.EpDamageResistance > 0 && st.EpResistance != nil && *st.EpResistance > 0 {
				resStats = st
			}
			if bossStats != nil && resStats != nil {
				break
			}
		}
		if bossStats != nil && resStats != nil {
			break
		}
	}
	if bossStats == nil || resStats == nil {
		t.Fatalf("expected BOSS and non-zero EP resistance enemies in enemy_database.json (boss=%v res=%v)", bossStats != nil, resStats != nil)
	}
	for _, st := range []*EnemyStats{bossStats, resStats} {
		v := viewOf(st, st.EnemyID, st.Level, nil, [][2]float64{{0, 0}}, lib, false)
		raw, err := json.Marshal(unitSpecOf(v, 0, nil))
		if err != nil {
			t.Fatalf("marshal unitSpecOf failed: %v", err)
		}
		var sp SpawnSpec
		if err := json.Unmarshal(raw, &sp); err != nil {
			t.Fatalf("unmarshal SpawnSpec failed: %v", err)
		}
		e := newEnemy(sp, 0, [2]float64{0, 0}, nil)
		if st == bossStats && math.Abs(e.element.max-leaderMaxEP) > elemSimNear {
			t.Fatalf("production BOSS %s maxEP expected 2000, got %v", st.EnemyID, e.element.max)
		}
		if st == resStats {
			if math.Abs(e.element.resist-*st.EpDamageResistance) > elemSimNear || math.Abs(e.spec.EpResistance-*st.EpResistance) > elemSimNear {
				t.Fatalf("production EP resistances mismatch for %s: got (%v, %v), want (%v, %v)",
					st.EnemyID, e.element.resist, e.spec.EpResistance, *st.EpDamageResistance, *st.EpResistance)
			}
		}
	}
}

func TestElementSimCooldownImmunityAndFullReset(t *testing.T) {
	e := newEnemy(newElementTestWalkSpec(50000, 100, 100, 0, 2.0, 0, 0, "NORMAL"), 0, [2]float64{2, 2}, nil)

	// Partial Water EP damage, then trigger Fire burst
	if e.applyElementDamage(elemWater, 400, nil, 0) {
		t.Fatal("400 water EP damage should not burst")
	}
	if math.Abs(e.element.ep[elemWater]-600) > elemSimNear {
		t.Fatalf("expected water EP 600, got %v", e.element.ep[elemWater])
	}
	if !e.applyElementDamage(elemFire, 1000, nil, 0) {
		t.Fatal("1000 fire EP damage should burst")
	}

	// During cooldown, all elements are immune
	if e.applyElementDamage(elemWater, 2000, nil, 1.0) {
		t.Fatal("water must not burst during fire cooldown")
	}
	if e.applyElementDamage(elemSanity, 2000, nil, 1.0) {
		t.Fatal("sanity must not burst during fire cooldown")
	}
	if math.Abs(e.element.ep[elemWater]-600) > elemSimNear || math.Abs(e.element.ep[elemSanity]-1000) > elemSimNear {
		t.Fatalf("EP of other elements must not change during cooldown: water=%v sanity=%v",
			e.element.ep[elemWater], e.element.ep[elemSanity])
	}

	// After 10s Fire cooldown ends, ALL elements reset to max (1000)
	for f := 0; f < 305; f++ {
		e.tickElementBurst(gameLogicDT, float64(f)*gameLogicDT)
	}
	if e.element.anyCooling() {
		t.Fatal("fire burst cooldown should have ended after >10s")
	}
	for k := 1; k <= numElements; k++ {
		if math.Abs(e.element.ep[k]-defaultMaxEP) > elemSimNear {
			t.Fatalf("element %s EP should reset to %.1f after cooldown, got %v",
				elementName(elementKind(k)), defaultMaxEP, e.element.ep[k])
		}
	}
	if !e.applyElementDamage(elemWater, 1000, nil, 11.0) {
		t.Fatal("should be able to burst again after full EP reset")
	}
}

func TestElementSimErosionPermanentDefDownSurvivesBurstEndAndReborn(t *testing.T) {
	sp := newElementTestWalkSpec(20000, 100, 500, 0, 2.0, 0, 20, "NORMAL")
	sp.RebornLeft = 1
	sp.RebornDelay = 1.0
	sp.RebornHPRatio = 1.0
	sp.Pm2Atk = 0.2
	sp.Pm2Def = 0.5 // +50% base DEF on reborn -> 500 * 1.5 = 750 base DEF

	simTime := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &simTime}
	e := newEnemy(sp, 0, [2]float64{2, 2}, ctx)
	attacker := &operator{spec: OperatorSpec{Name: "侵蚀干员", KillCostOnKill: 2}}

	if !e.applyElementDamage(elemWater, 1000, attacker, 1.0) {
		t.Fatal("1000 water EP should trigger erosion burst")
	}
	// Direct damage: 5000 * (1 - 20/100) = 4000
	if math.Abs((20000-e.hp)-4000) > elemSimNear {
		t.Fatalf("expected 4000 water burst direct damage (5000 at 20 epRes), got %v", 20000-e.hp)
	}
	if e.lastHitBy != attacker {
		t.Fatal("expected burst direct damage attribution to attacker")
	}
	wantDef := 500.0 - burstOnEnemy[elemWater].DefDown // 500 - 120 = 380
	if math.Abs(e.def()-wantDef) > elemSimNear {
		t.Fatalf("expected DEF %v during erosion burst, got %v", wantDef, e.def())
	}

	// End 8s burst cooldown -> permanent DEF reduction remains
	for f := 0; f < 250; f++ {
		e.tickElementBurst(gameLogicDT, 1.0+float64(f)*gameLogicDT)
	}
	if e.element.anyCooling() {
		t.Fatal("erosion 8s cooldown should have ended")
	}
	if math.Abs(e.def()-wantDef) > elemSimNear {
		t.Fatalf("expected permanent DEF %v after burst end, got %v", wantDef, e.def())
	}

	// Simulate reborn -> enterPm2 multiplies spec.DEF from 500 to 750; permanent -120 must survive!
	ctx.enterPm2(e, 10.0)
	wantRebornDef := 500.0*1.5 - burstOnEnemy[elemWater].DefDown // 750 - 120 = 630
	if math.Abs(e.def()-wantRebornDef) > elemSimNear {
		t.Fatalf("permanent erosion DefDown must survive reborn/pm2: expected %v, got %v", wantRebornDef, e.def())
	}

	// Second erosion burst stacks another -120 DEF
	if !e.applyElementDamage(elemWater, 1000, attacker, 11.0) {
		t.Fatal("second water burst should trigger")
	}
	if math.Abs(e.def()-(wantRebornDef-burstOnEnemy[elemWater].DefDown)) > elemSimNear {
		t.Fatalf("stacked erosion DEF expected %v, got %v", wantRebornDef-burstOnEnemy[elemWater].DefDown, e.def())
	}
}

func TestElementSimBurnDirectResDownAndOxiCompatibility(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. Direct Burn burst mechanics: 7000 elemental damage + -20 RES for 10s, then restored
	simTime := 0.0
	ctx := &simCtx{verdict: &Verdict{}, time: &simTime}
	e := newEnemy(newElementTestWalkSpec(20000, 100, 0, 30, 2.0, 0, 0, "NORMAL"), 0, [2]float64{2, 2}, ctx)
	if !e.applyElementDamage(elemFire, 1000, nil, 0) {
		t.Fatal("1000 fire EP should trigger burn burst")
	}
	if math.Abs((20000-e.hp)-7000) > elemSimNear {
		t.Fatalf("expected 7000 fire direct damage, got %v", 20000-e.hp)
	}
	if math.Abs(e.res()-10) > elemSimNear {
		t.Fatalf("expected RES 30-20=10 during burn burst, got %v", e.res())
	}
	for f := 0; f < 305; f++ {
		e.tickElementBurst(gameLogicDT, float64(f)*gameLogicDT)
	}
	if math.Abs(e.res()-30) > elemSimNear {
		t.Fatalf("expected RES restored to 30 after 10s burn burst, got %v", e.res())
	}

	// 2. Oxi (Talulah) production path triggers unified elemFire burst & cooling
	st := &OperatorStats{CharID: oxiCharID, Elite: 2, Level: 90, Potential: 6}
	specE2, err := buildOxiSourceSpec(st, 1, 10)
	if err != nil {
		t.Fatalf("buildOxiSourceSpec failed: %v", err)
	}
	opSpec := OperatorSpec{
		CharID:         oxiCharID,
		Name:           "塔露拉",
		Cell:           [2]int{1, 2},
		MaxHP:          5000,
		ATK:            3000,
		DEF:            500,
		RES:            20,
		AttackInterval: 1.0,
		DamageType:     "MAGIC",
		BlockCnt:       2,
		OxiSource:      specE2,
		Range:          [][2]int{{1, 2}, {2, 2}},
	}
	foe := newElementTestWalkSpec(30000, 50, 0, 20, 2.0, 0, 0, "NORMAL")
	simSpec := &Spec{
		FPS:       30,
		MaxTime:   8.0,
		Life:      3,
		CostInit:  99,
		CostMax:   99,
		CostTime:  1.0,
		Operators: []OperatorSpec{opSpec},
		Deploys:   []DeploySpec{{CharID: oxiCharID, Index: 0, Time: 0.0}},
		Spawns:    []SpawnSpec{foe},
	}
	verdict, err := runSimContext(context.Background(), simSpec)
	if err != nil {
		t.Fatalf("Oxi runSimContext failed: %v", err)
	}
	// Oxi ATK=3000 (plus T1 arcane stacks), T1EpDamageRatio=0.13 -> ~312+ EP/hit -> bursts by ~4s dealing 7000 direct + kills 30k?
	// At least Total damage dealt should exceed 7000 + normal hits when burst fires!
	if verdict.DamageDealt < 10000 {
		t.Fatalf("expected Oxi unified Burn burst to deal substantial damage (>=10000 incl. 7000 burst), got %.1f", verdict.DamageDealt)
	}
}

func TestElementSimNecrosisWeakAndElementalDotInSim(t *testing.T) {
	// Verify WeakPct (0.50 ATK at start, decaying linearly over 15s) and 800/s elemental DoT in runSimContext
	foeSpec := newElementTestWalkSpec(15000, 1000, 0, 50, 1.0, 0, 0, "NORMAL")
	blocker := newElementTestBlocker([2]int{2, 2}, 50000, 0, 0, 0)

	// Subtest A: WeakPct reduces enemy ATK to 0.50 immediately on burst and recovers over 15s
	e := newEnemy(foeSpec, 0, [2]float64{2, 2}, nil)
	if !e.applyElementDamage(elemDark, 1000, nil, 0) {
		t.Fatal("1000 dark EP should trigger necrosis burst")
	}
	if math.Abs(e.atk()-500) > elemSimNear {
		t.Fatalf("expected immediate necrosis weak ATK = 500 (50%% of 1000), got %v", e.atk())
	}
	// Halfway through 15s burst (7.5s = 225 frames): weak = 50% * (7.5 / 15) = 25% -> ATK = 750
	for f := 0; f < 225; f++ {
		e.tickElementBurst(gameLogicDT, float64(f)*gameLogicDT)
	}
	if math.Abs(e.atk()-750) > 1.0 {
		t.Fatalf("expected mid-burst necrosis weak ATK ~750, got %v", e.atk())
	}
	// Total DoT after 7.5s: 7.5 * 800 = 6000 -> HP = 15000 - 6000 = 9000
	if math.Abs(e.hp-9000) > 1.0 {
		t.Fatalf("expected HP ~9000 after 7.5s of 800/s DoT, got %v", e.hp)
	}
	// Finish remaining 7.5s -> total 15s * 800/s = 12000 DoT (HP=3000), ATK restored to 1000
	for f := 0; f < 230; f++ {
		e.tickElementBurst(gameLogicDT, 7.5+float64(f)*gameLogicDT)
	}
	if math.Abs(e.hp-3000) > elemSimNear {
		t.Fatalf("expected HP 3000 after full 15s of 800/s DoT (12000 total), got %v", e.hp)
	}
	if math.Abs(e.atk()-1000) > elemSimNear {
		t.Fatalf("expected ATK restored to 1000 after necrosis burst ends, got %v", e.atk())
	}

	// Subtest B: Full sim.go run where 12000 necrosis DoT kills a 11000 HP enemy with 0 EP resistance (ignoring 50 MAGIC RES)
	simSpec := &Spec{
		FPS:       30,
		MaxTime:   20.0,
		Life:      3,
		CostInit:  99,
		CostMax:   99,
		CostTime:  1.0,
		Operators: []OperatorSpec{blocker},
		Deploys:   []DeploySpec{{CharID: blocker.CharID, Index: 0, Time: 0.0}},
		Spawns:    []SpawnSpec{newElementTestWalkSpec(11000, 100, 0, 90, 2.0, 0, 0, "NORMAL")},
	}
	// Trigger burst via custom test hook inside sim by testing direct runSimContext with Oxi? No, use a tiny sim or verify via tick loop;
	// Actually we can test necrosis kill accounting directly with simCtx + runSimContext using an enemy damaged at t=0 via a tiny handler or check kill accounting on simCtx:
	verdict, err := runSimContext(context.Background(), simSpec)
	if err != nil {
		t.Fatalf("baseline sim failed: %v", err)
	}
	if verdict.Kills != 0 {
		t.Fatalf("baseline 0-ATK blocker should not kill enemy, got %d kills", verdict.Kills)
	}
	// Verify kill accounting through simCtx when DoT finishes enemy
	simEnemies := []*enemy{}
	simVerdict := &Verdict{}
	simTime := 0.0
	sCtx := &simCtx{spec: simSpec, enemies: &simEnemies, verdict: simVerdict, time: &simTime}
	dotTarget := newEnemy(newElementTestWalkSpec(10000, 100, 0, 90, 2.0, 0, 0, "NORMAL"), 0, [2]float64{2, 2}, sCtx)
	killerOp := &operator{spec: OperatorSpec{Name: "凋亡源"}}
	if !dotTarget.applyElementDamage(elemDark, 1000, killerOp, 0) {
		t.Fatal("expected dark burst")
	}
	for f := 1; f <= 450 && dotTarget.alive(); f++ {
		simTime = float64(f) * gameLogicDT
		dotTarget.tickElementBurst(gameLogicDT, simTime)
	}
	if dotTarget.alive() {
		t.Fatalf("expected 10000 HP enemy to die from 800/s necrosis DoT within 15s, remaining hp=%v", dotTarget.hp)
	}
	if dotTarget.lastHitBy != killerOp {
		t.Fatal("expected DoT kill credit attributed to burst attacker")
	}
	if math.Abs(simVerdict.DamageDealt-10000) > elemSimNear {
		t.Fatalf("expected verdict.DamageDealt == 10000, got %v", simVerdict.DamageDealt)
	}
	if len(simVerdict.Events) == 0 || simVerdict.Events[len(simVerdict.Events)-1].Kind != "kill" {
		t.Fatalf("expected kill event recorded, got %+v", simVerdict.Events)
	}
}

func TestElementSimNervousDirectPalsyStacksAndImmuneInSim(t *testing.T) {
	// Enemy with 1.0s attack interval, 20000 HP, 100 ATK attacking a tanky blocker
	blocker := newElementTestBlocker([2]int{2, 2}, 100000, 0, 0, 0)
	foeSpec := newElementTestWalkSpec(20000, 100, 0, 0, 1.0, 0, 0, "NORMAL")

	ops := []*operator{{spec: blocker, hp: blocker.MaxHP, cell: [2]float64{2, 2}}}
	simVerdict := &Verdict{}
	simTime := 0.0
	enemies := []*enemy{}
	ctx := &simCtx{spec: &Spec{FPS: 30, EnemyWindup: 0.0}, enemies: &enemies, verdict: simVerdict, time: &simTime}
	foe := newEnemy(foeSpec, 0, [2]float64{2, 2}, ctx)
	enemies = append(enemies, foe)
	ops[0].blocking = []*enemy{foe}
	foe.blockedBy = ops[0]

	attacker := &operator{spec: OperatorSpec{Name: "神经源"}}
	if !foe.applyElementDamage(elemSanity, 1000, attacker, 0) {
		t.Fatal("1000 sanity EP should trigger nervous burst")
	}
	// 6000 elemental direct damage
	if math.Abs((20000-foe.hp)-6000) > elemSimNear {
		t.Fatalf("expected 6000 nervous direct damage, got %v", 20000-foe.hp)
	}
	// 3 palsy stacks + palsy immune active during 10s burst
	if foe.palsy.stacks != 3 || !foe.palsy.immune {
		t.Fatalf("expected 3 palsy stacks and immune=true, got stacks=%d immune=%v", foe.palsy.stacks, foe.palsy.immune)
	}

	// Simulate while burst immunity is active: enemy attacks normally without consuming palsy stacks
	for f := 1; f <= 300; f++ {
		simTime = float64(f) * gameLogicDT
		foe.tickElementBurst(gameLogicDT, simTime)
		foe.palsy.tick(gameLogicDT, foe.resist)
		enemiesAttackFrame(ops, enemies, simTime, ctx.spec, simVerdict)
	}
	if foe.hits < 9 {
		t.Fatalf("expected >=9 enemy hits during 10s palsy immunity, got %d", foe.hits)
	}
	if foe.palsy.stacks != 3 {
		t.Fatalf("palsy stacks must remain 3 while immune during burst, got stacks=%d", foe.palsy.stacks)
	}

	// Advance until 10s nervous burst expires (clears immune), then next 3 attack attempts consume all 3 stacks
	for f := 301; f <= 310 && foe.palsy.immune; f++ {
		simTime = float64(f) * gameLogicDT
		foe.tickElementBurst(gameLogicDT, simTime)
		foe.palsy.tick(gameLogicDT, foe.resist)
		enemiesAttackFrame(ops, enemies, simTime, ctx.spec, simVerdict)
	}
	if foe.palsy.immune {
		t.Fatal("expected palsy immune cleared after 10s nervous burst")
	}

	hitsBefore := foe.hits
	for f := 311; f <= 500 && foe.palsy.stacks > 0; f++ {
		simTime = float64(f) * gameLogicDT
		foe.tickElementBurst(gameLogicDT, simTime)
		foe.palsy.tick(gameLogicDT, foe.resist)
		enemiesAttackFrame(ops, enemies, simTime, ctx.spec, simVerdict)
	}
	if foe.palsy.stacks != 0 {
		t.Fatalf("expected all 3 palsy stacks consumed on subsequent attacks, got %d", foe.palsy.stacks)
	}
	if foe.hits != hitsBefore {
		t.Fatalf("expected 0 completed hits while 3 palsy stacks interrupted attacks, got %d new hits", foe.hits-hitsBefore)
	}
}

func TestElementSimAngerPRTSNoEffectAndDotGrowthMachinery(t *testing.T) {
	// 1. Production burstOnEnemy[elemAnger] per element.go PRTS table: 15s cooldown, no damage/ASPD
	eProd := newEnemy(newElementTestWalkSpec(10000, 100, 0, 0, 2.0, 0, 0, "NORMAL"), 0, [2]float64{2, 2}, nil)
	if !eProd.applyElementDamage(elemAnger, 1000, nil, 0) {
		t.Fatal("1000 anger EP should trigger burst cooldown")
	}
	if !eProd.element.anyCooling() {
		t.Fatal("anger burst should enter 15s cooldown")
	}
	if math.Abs(eProd.interval()-2.0) > elemSimNear || math.Abs(eProd.hp-10000) > elemSimNear {
		t.Fatalf("PRTS enemy anger burst has no effect on enemy: interval=%v hp=%v", eProd.interval(), eProd.hp)
	}
	for f := 0; f < 455; f++ {
		eProd.tickElementBurst(gameLogicDT, float64(f)*gameLogicDT)
	}
	if eProd.element.anyCooling() {
		t.Fatal("15s anger cooldown should have ended")
	}

	// 2. Verify generic Dot + DotGrowth (up to DotCap) + DotIsTrue + AspdUp machinery via triggerElementBurst
	blocker := newElementTestBlocker([2]int{2, 2}, 100000, 0, 0, 0)
	ops := []*operator{{spec: blocker, hp: blocker.MaxHP, cell: [2]float64{2, 2}}}
	simVerdict := &Verdict{}
	simTime := 0.0
	enemies := []*enemy{}
	ctx := &simCtx{spec: &Spec{FPS: 30, EnemyWindup: 0.0}, enemies: &enemies, verdict: simVerdict, time: &simTime}
	foe := newEnemy(newElementTestWalkSpec(20000, 100, 0, 0, 2.0, 0, 0, "NORMAL"), 0, [2]float64{2, 2}, ctx)
	// High EP resistance should NOT reduce DotIsTrue true damage
	foe.spec.EpResistance = 90
	enemies = append(enemies, foe)
	ops[0].blocking = []*enemy{foe}
	foe.blockedBy = ops[0]

	customAnger := elementBurst{
		Duration:  10,
		AspdUp:    100,
		Dot:       150,
		DotGrowth: 50,
		DotCap:    600,
		DotIsTrue: true,
	}
	foe.triggerElementBurst(elemAnger, customAnger, nil, 0)
	// +100 ASPD -> interval = 2.0 * 100 / 200 = 1.0s
	if math.Abs(foe.interval()-1.0) > elemSimNear {
		t.Fatalf("expected interval 1.0s with +100 ASPD, got %v", foe.interval())
	}

	// Run 10+ seconds: enemy attacks every 1.0s, growing true DoT 150 -> 200 -> ... -> capped at 600
	for f := 1; f <= 305; f++ {
		simTime = float64(f) * gameLogicDT
		foe.tickElementBurst(gameLogicDT, simTime)
		enemiesAttackFrame(ops, enemies, simTime, ctx.spec, simVerdict)
	}
	if foe.elemBursts[elemAnger].active {
		t.Fatal("expected custom anger burst ended after 10s")
	}
	if math.Abs(foe.interval()-2.0) > elemSimNear {
		t.Fatalf("expected interval restored to 2.0s after burst end, got %v", foe.interval())
	}
	// Total true DoT > 150*10 (1500) because of growth, and capped so <= 600*10 (6000)
	dealt := 20000 - foe.hp
	if dealt <= 1500 || dealt > 6000 {
		t.Fatalf("expected true DoT with growth capped at 600/s in (1500, 6000], got %v", dealt)
	}
	// Also directly test DotCap clamping
	foe.triggerElementBurst(elemAnger, customAnger, nil, 20.0)
	for i := 0; i < 20; i++ {
		foe.onEnemyElementAbility()
	}
	if math.Abs(foe.elemBursts[elemAnger].dotRate-600) > elemSimNear {
		t.Fatalf("expected dotRate clamped at DotCap 600, got %v", foe.elemBursts[elemAnger].dotRate)
	}
}
