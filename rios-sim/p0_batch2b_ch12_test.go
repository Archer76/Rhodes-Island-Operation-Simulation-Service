package main

import (
	"encoding/json"
	"testing"
)

func batch2BWorld(t *testing.T, id string) (*simCtx, *victoriaCtxState, *enemy, *victoriaEnemyState) {
	t.Helper()
	spec := &Spec{CostMax: 20, MechConfig: map[string]json.RawMessage{mainVictoriaID: mustMarshalVictoriaCfg(t, mainVictoriaConfig{Chapter: 12, Enabled: true, InitMaxCost: 20})}}
	ctx := &simCtx{spec: spec, ops: &[]*operator{}, enemies: &[]*enemy{}, time: new(float64), verdict: &Verdict{}, nextEnemyIndex: 1}
	dispatchActivityBattleStart(ctx, spec)
	cs, _ := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	e := newEnemy(SpawnSpec{EnemyID: id, HP: 10000, Legs: []LegSpec{{Kind: "walk", Length: 8, Points: [][2]float64{{0, 0}, {8, 0}}}}}, 0, [2]float64{}, ctx)
	*ctx.enemies = append(*ctx.enemies, e)
	st, _ := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	return ctx, cs, e, st
}

func batch2BOp(ctx *simCtx, id string, x, y float64) *operator {
	op := &operator{sim: ctx, spec: OperatorSpec{CharID: id, Name: id, BlockCnt: 2, MaxHP: 5000}, hp: 5000, cell: [2]float64{x, y}, deploySeq: len(*ctx.ops) + 1}
	*ctx.ops = append(*ctx.ops, op)
	return op
}

func TestBatch2BDetection(t *testing.T) {
	for _, id := range []string{victoriaCh12Wdnjd, victoriaCh12Wdnjd2, victoriaCh12Wdyjd, victoriaCh12Wdyjd2, victoriaCh12Wdpjd, victoriaCh12Wdpjd2, wdslmID} {
		t.Run(id, func(t *testing.T) {
			ctx, _, e, st := batch2BWorld(t, id)
			device := batch2BOp(ctx, "trap", 3, 0)
			device.isSummon = true
			device.spec.Range = [][2]int{{0, 0}}
			check := func(dt float64, want int) {
				*ctx.time += dt
				dispatchActivityTickEnemies(ctx, dt, *ctx.time)
				if st.Sight.progress != want || e.invincible != (want < 600) || e.disguisedNeutral != (want < 600) || st.Unrevealed != (want < 600) {
					t.Fatalf("at %v progress %d want %d invincible %v", *ctx.time, st.Sight.progress, want, e.invincible)
				}
			}
			check(.099, 0)
			check(.001, 2)
			check(14.9, 300)
			device.hp = 0
			check(.1, 299)
			check(.1, 298)
			e.blockedBy = batch2BOp(ctx, "guard", 0, 0)
			check(.1, 300)
			check(14.9, 598)
			check(.1, 600)
			e.blockedBy = nil
			check(1, 600)
			if isVictoriaCh12Spy(id) {
				spy := ensureVictoriaCh12Ctx(ctx).Enemies[e]
				if !spy.SpyRevealed || spy.EnhancedAttackReady != isVictoriaCh12Wdnjd(id) || (e.targetFree&tfHidden != 0) != isVictoriaCh12Wdyjd(id) {
					t.Fatal("wrong post-reveal state")
				}
			}
		})
	}
}

func TestBatch2BCivilians(t *testing.T) {
	for _, tc := range []struct {
		id    string
		bonus float64
	}{{"enemy_1313_wdfmr", 2}, {"enemy_1313_wdfmr_2", 5}} {
		t.Run(tc.id, func(t *testing.T) {
			for _, detected := range []bool{false, true} {
				ctx, _, e, _ := batch2BWorld(t, tc.id)
				guard := batch2BOp(ctx, "guard", 0, 0)
				updateBlocking(*ctx.ops, *ctx.enemies)
				if e.blockedBy != guard || e.spec.Unblockable || !e.isNeutralAlly() || e.takeTyped(100, "TRUE", guard, false) != 0 {
					t.Fatal("escort block or allegiance")
				}
				want := 20.0
				if detected {
					dispatchActivityTickEnemies(ctx, 30, 30)
					if !e.spec.Unblockable || e.blockedBy != nil || len(guard.blocking) != 0 {
						t.Fatal("escort was not released")
					}
					want += tc.bonus
				}
				e.leaked = true
				dispatchActivityTickEnemies(ctx, .1, 31)
				dispatchActivityTickEnemies(ctx, .1, 32)
				if ctx.spec.CostMax != want {
					t.Fatalf("cap %v want %v", ctx.spec.CostMax, want)
				}
			}
		})
	}
}

func TestBatch2BInstigator(t *testing.T) {
	for _, id := range []string{"enemy_1319_wdfmpm", "enemy_1319_wdfmpm_2"} {
		t.Run(id, func(t *testing.T) {
			ctx, _, e, _ := batch2BWorld(t, wdslmID)
			guard := batch2BOp(ctx, "guard", 0, 0)
			updateBlocking(*ctx.ops, *ctx.enemies)
			inst := &enemy{hp: 1, spec: SpawnSpec{EnemyID: id}}
			other := &enemy{hp: 1, spec: SpawnSpec{EnemyID: id}}
			*ctx.enemies = append(*ctx.enemies, inst, other)
			check := func(active bool) {
				dispatchActivityTickEnemies(ctx, .1, 1)
				if e.spec.Unblockable != active || active && e.blockedBy != nil {
					t.Fatal("incorrect aura", active)
				}
			}
			check(true)
			inst.blockedBy = guard
			check(true)
			other.leaked = true
			check(false)
			inst.blockedBy = nil
			check(true)
			inst.hp = 0
			check(false)
		})
	}
}

func TestBatch2BMark(t *testing.T) {
	for _, mode := range []string{"forced", "manual", "death"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cs, boss, st := batch2BWorld(t, wdslmID)
			st.Phase = 2
			st.Unrevealed = false
			boss.invincible = false
			boss.disguisedNeutral = false
			st.SyncSummonAtkCD = 100
			first := batch2BOp(ctx, "first", 1, 1)
			last := batch2BOp(ctx, "last", 4, 1)
			cs.spawnWdslm(ctx, boss, wdslmID+"_3", nil, 0)
			boss.hp = 4900
			mainVictoriaBattleHook{}.OnEnemyDamagedTyped(boss, 5100, "TRUE", nil, 1)
			if !cs.opEff(last).RetreatMarked || cs.opEff(first).RetreatMarked || boss.invincibleUntil != 21 || (*ctx.enemies)[1].invincibleUntil != 21 {
				t.Fatal("mark or immunity")
			}
			*ctx.time = 4
			switch mode {
			case "forced":
				*ctx.time = 15.99
				dispatchActivityTickEnemies(ctx, .01, *ctx.time)
				if !last.alive() {
					t.Fatal("early retreat")
				}
				*ctx.time = 16
				dispatchActivityTickEnemies(ctx, .01, 16)
			case "manual":
				last.retreat()
			case "death":
				last.take(9999)
			}
			if last.alive() || len(*ctx.enemies) != 3 || dispatchActivityValidateOperatorDeploy(ctx, &operator{spec: last.spec}, last.spec.Cell, 90).RejectReason == "" || dispatchActivityValidateOperatorDeploy(ctx, first, first.spec.Cell, 90).RejectReason != "" {
				t.Fatal("exit or lockout")
			}
			f := (*ctx.enemies)[2]
			if f.spec.EnemyID != wdslmID+"_4" || f.position != last.cell || f.spec.Time != *ctx.time || f.invincibleUntil != 21 {
				t.Fatal("mark summon")
			}
		})
	}
}

func TestBatch2BProduction(t *testing.T) {
	b, err := BuildSpecFull("H12-4", "", BuildSpecQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var spec Spec
	if err = json.Unmarshal(mustJSON(b.Spec), &spec); err != nil {
		t.Fatal(err)
	}
	ctx, cs, boss, st := batch2BWorld(t, wdslmID)
	if err = json.Unmarshal(spec.MechConfig[mainVictoriaID], &cs.Cfg); err != nil {
		t.Fatal(err)
	}
	c := cs.Cfg.Wdslm
	if c == nil || c.Hard == nil || c.Stand == nil || c.Suicide == nil || c.SyncSummonCooldown != 35 || c.Fixed != 375 || c.Aberration.EnemyID != victoriaCh12Wdbshd {
		t.Fatal("missing stage data")
	}
	if c.Stand.Start != ([2]int{0, 7}) || c.Suicide.Start != ([2]int{0, 3}) {
		t.Fatalf("wrong H12-4 routes %v %v", c.Stand.Start, c.Suicide.Start)
	}
	st.Unrevealed = false
	boss.invincible = false
	boss.disguisedNeutral = false
	cs.spawnWdslm(ctx, boss, wdslmID+"_3", nil, 0)
	boss.hp = 4900
	mainVictoriaBattleHook{}.OnEnemyDamagedTyped(boss, 5100, "MAGIC", nil, 1)
	if len(*ctx.enemies) != 3 {
		t.Fatal("wrong summon count")
	}
	checkBranch := func(f *enemy, b *wdslmBranch, id string) {
		if f.spec.EnemyID != id || f.position != ([2]float64{float64(b.Start[0]), float64(b.Start[1])}) || len(f.spec.Legs) == 0 || f.disguisedNeutral {
			t.Fatalf("wrong branch %s at %v", f.spec.EnemyID, f.position)
		}
	}
	checkBranch((*ctx.enemies)[2], c.Stand, wdslmID+"_2")
	for _, e := range *ctx.enemies {
		if e.invincibleUntil != 3 {
			t.Fatal("P1 immunity")
		}
	}
	boss.hp = 2400
	cs.wdslmThreshold(boss, st, 4)
	checkBranch((*ctx.enemies)[3], c.Hard, wdslmID+"_2")
	st.Phase = 2
	tile := [2]float64{3, 4}
	cs.spawnWdslm(ctx, boss, wdslmID+"_4", &tile, 6)
	f := (*ctx.enemies)[4]
	dispatchActivityTickEnemies(ctx, .1, 7.99)
	if !f.alive() {
		t.Fatal("premature suicide")
	}
	dispatchActivityTickEnemies(ctx, .01, 8)
	if f.alive() || f.leaked || f.spec.LifeCost != 0 || len(*ctx.enemies) != 6 {
		t.Fatal("fragment exit")
	}
	checkBranch((*ctx.enemies)[5], c.Suicide, wdslmID+"_3")
	spec.MaxTime = 2
	if _, err := runSim(&spec); err != nil {
		t.Fatal(err)
	}
}

func TestBatch2BSigils(t *testing.T) {
	ctx, cs, boss, st := batch2BWorld(t, wdslmID)
	st.Phase = 2
	st.Unrevealed = false
	a := batch2BOp(ctx, "a", 1, 1)
	b := batch2BOp(ctx, "b", 2, 1)
	b.isSummon = true
	a.spec.RES = 20
	tickVictoriaWdslm(ctx, cs, boss, st, .1, 1)
	if len(st.Sigils) != 2 || st.SyncSummonAtkCD != 50 {
		t.Fatal("lock or cooldown")
	}
	b.cell = [2]float64{7, 7}
	d := batch2BOp(ctx, "new", 2, 2)
	tickVictoriaWdslm(ctx, cs, boss, st, 5.99, 6.99)
	if len(*ctx.enemies) != 1 || a.hp != 5000 {
		t.Fatal("early detonation")
	}
	tickVictoriaWdslm(ctx, cs, boss, st, .01, 7)
	if len(*ctx.enemies) != 3 || a.hp != 4400 || b.hp != 5000 || d.hp != 4625 {
		t.Fatalf("cross damage %v %v %v", a.hp, b.hp, d.hp)
	}
	for i, e := range (*ctx.enemies)[1:] {
		if e.spec.EnemyID != victoriaCh12Wdbshd || e.position != ([2]float64{float64(i + 1), 1}) || e.spec.Legs[0].Points[0] != e.position || e.spec.Legs[0].Points[1] != ([2]float64{8, 0}) {
			t.Fatal("aberration route")
		}
	}
}

func TestBatch2BRedeployCooldown(t *testing.T) {
	ctx, _, boss, _ := batch2BWorld(t, wdslmID)
	spec := ctx.spec
	spec.FPS = 30
	spec.MaxTime = 120
	spec.Life = 5
	spec.SpeedScale = 1
	spec.CostTime = 1
	spec.Mechanisms = []string{mainVictoriaID}
	boss.spec.MoveSpeed = .5
	boss.spec.Interval = 3
	boss.spec.Weight = 3
	spec.Spawns = []SpawnSpec{boss.spec}
	op := OperatorSpec{CharID: "guard", Name: "guard", Range: [][2]int{{0, 0}}, MaxHP: 50000, BlockCnt: 3, ATK: 3000, AttackInterval: 1, DamageType: "PHYSICAL", RedeployTime: 3}
	spec.Operators = []OperatorSpec{op}
	spec.Deploys = []DeploySpec{{CharID: op.CharID}}
	v, err := runSim(spec)
	if err != nil {
		t.Fatal(err)
	}
	var exit float64
	for _, ev := range v.Events {
		if ev.Kind == "wdslm_force_retreat" {
			exit = ev.T
			break
		}
	}
	if exit == 0 {
		t.Fatal("no forced exit")
	}
	spec.Deploys = append(spec.Deploys, DeploySpec{Time: exit + 1, CharID: op.CharID}, DeploySpec{Time: exit + 4, CharID: op.CharID})
	v, err = runSim(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.DeployRejected) != 2 || v.DeployRejected[0][2] != "再部署冷却中" || v.DeployRejected[1][2] != "变形者集群禁止再部署" {
		t.Fatalf("redeploy outcomes %v", v.DeployRejected)
	}
}
