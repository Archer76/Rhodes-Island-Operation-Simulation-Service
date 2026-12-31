package main

import (
	"encoding/json"
	"rios-sim/core"
	"testing"
)

func TestBossProgressPrimaryAndBuckets(t *testing.T) {
	key := func(primary, secondary float64, deaths int) rankKey {
		v := &Verdict{OperatorDeaths: deaths, DamageDealt: primary + secondary}
		ctx := &simCtx{verdict: v}
		spec := SpawnSpec{LevelType: "BOSS", HP: 100000}
		a := newEnemy(spec, 0, [2]float64{}, ctx)
		b := newEnemy(spec, 1, [2]float64{}, ctx)
		ctx.markBossConditionalRebirth(b)
		a.takeTyped(primary, "TRUE", &operator{}, false)
		b.takeTyped(secondary, "TRUE", &operator{}, false)
		return rankOf(v)
	}
	if !key(50000, 0, 0).better(key(0, 80000, 0)) {
		t.Fatal("secondary damage outranked primary")
	}
	keys := []rankKey{key(1000, 0, 1), key(0, 0, 0), key(.1, 0, 1)}
	for i, a := range keys {
		for j, b := range keys {
			if a.better(b) != (i < j) {
				t.Fatalf("rank %d vs %d: %+v %+v", i, j, a, b)
			}
		}
	}
}

func TestBossExecutionFreeze(t *testing.T) {
	for _, hit := range []float64{0, 250} {
		v := &Verdict{}
		ctx := &simCtx{verdict: v}
		spec := SpawnSpec{LevelType: "BOSS", HP: 1000}
		e := newEnemy(spec, 1, [2]float64{}, ctx)
		other := newEnemy(spec, 2, [2]float64{}, ctx)
		other.takeTyped(1000, "TRUE", &operator{}, false)
		e.takeTyped(hit, "TRUE", &operator{}, false)
		ctx.freezeBossProgressBeforeExecution(e, true)
		ctx.DamageEnemyTrue(e, e.hp+1, 1)
		b := v.bossTargets[1]
		if e.hp != 0 || !b.frozen || b.effectiveHP != 1000-hit || b.killedByPlayer || v.bossNetProgress() != hit/1000 {
			t.Fatalf("execution: %+v progress %v", b, v.bossNetProgress())
		}
	}
}

func TestBossRepeatedRevival(t *testing.T) {
	ctx := &simCtx{verdict: &Verdict{}}
	e := newEnemy(SpawnSpec{LevelType: "BOSS", HP: 100}, 1, [2]float64{}, ctx)
	for i := 1; i <= 2; i++ {
		e.takeTyped(100, "TRUE", &operator{}, false)
		e.hp = 100
		ctx.recordBossRebirth(e)
		b := ctx.verdict.bossTargets[1]
		if b.rebirthCount != i || b.conditionalRebirth != (i == 2) || b.killedByPlayer || b.effectiveHP != 100 {
			t.Fatalf("revival %d: %+v", i, b)
		}
	}
}

func TestBossEliteSeeds(t *testing.T) {
	mk := func(sig string, hp float64, leaks int) scoredState {
		v := &Verdict{Elapsed: 350, Leaks: leaks, bossTargets: map[int]*bossTargetProgress{0: {effectiveHP: hp, maxHP: 100}}}
		return scoredState{state: []CandidateRow{{Operator: sig}}, v: v, key: rankOf(v)}
	}
	best, alt := mk("best", 80, 0), mk("alt", 15, 1)
	plateau := mk("leaky", 5, 2)
	batch := []scoredState{mk("best", 1, 0), mk("other", 30, 1), alt, plateau}
	got := bossEliteSeeds(best, batch, map[string]bool{})
	if len(got) != 2 || got[0].v != best.v || got[1].v != plateau.v {
		t.Fatal("expected two-leak progress seed beside clean winner")
	}
	plateau.v.Elapsed = 299
	batch[3].key = rankOf(plateau.v)
	got = bossEliteSeeds(best, batch, map[string]bool{})
	if len(got) != 2 || got[0].v != best.v || got[1].v != alt.v {
		t.Fatal("expected distinct boss-progress elite beside leak winner")
	}
	best.v.Elapsed = 299
	if len(bossEliteSeeds(best, batch, map[string]bool{})) != 1 {
		t.Fatal("early run retained boss seed")
	}
}

func TestBossBenchQuota(t *testing.T) {
	// Synthetic adjacent-cell range for all participants.
	oldChars, oldRanges := charTableCache, rangeTableCache
	defer func() { charTableCache, rangeTableCache = oldChars, oldRanges }()
	charTableCache = map[string]json.RawMessage{"fixture": json.RawMessage(`{"phases":[{"rangeId":"adjacent"}]}`)}
	rangeTableCache = map[string][]Cell{"adjacent": {{1, 0}}}
	st := &Stage{Map: StageMap{Width: 3, Height: 1, Tiles: [][]Tile{{{Buildable: "MELEE"}, {}, {Buildable: "RANGED"}}}}}
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "dead", Position: [2]int{2, 0}}}}
	v := &Verdict{Elapsed: 150, Events: []Event{{Kind: "deploy", Who: "dead", T: 1}, {Kind: "death", Who: "dead", T: 5}}, bossTargets: map[int]*bossTargetProgress{1: {conditionalRebirth: true}}}
	for i := 0; i < 9; i++ {
		v.VulnerabilityWindows = append(v.VulnerabilityWindows, VulnerabilityWindow{EnemyIndex: i + 1, Open: 30 + float64(i)*10, Cell: [2]int{1, 0}})
	}
	sd := scoredState{plan: &p, v: v, state: []CandidateRow{{Operator: "dead"}}}
	roles := map[string]opRoleInfo{"dead": {CharID: "fixture"}, "ground": {IsMelee: true}}
	bench := []CandidateRow{{Operator: "range", CharID: "fixture", Value: 10}, {Operator: "ground", CharID: "fixture"}}
	got := buildZeroLeakRemnantRedeployCandidates(st, sd, bench, roles, map[string]float64{"dead": 10}, nil, 3, 6, "ground")
	if len(got) < 4 || len(got) > 6 {
		t.Fatalf("candidate count %d", len(got))
	}
	for i, c := range got {
		d := c.plan.Deploys[1]
		if d.Time == nil || *d.Time < 40 {
			t.Fatalf("secondary window: %+v", d)
		}
		if i < 3 {
			if len(c.state) != 2 || c.state[1].Operator != d.Operator || d.Operator != []string{"ground", "range", "ground"}[i] || (d.Operator == "ground") != (d.Position[0] == 0) {
				t.Fatalf("bench %d: %+v", i, c)
			}
		} else if d.Operator != "dead" {
			t.Fatalf("no redeploy at %d: %+v", i, c)
		}
	}

	// First primary window closes before the default cooldown. Only the
	// last opening is late enough to deploy this bench operator again.
	closeAt := 45.0
	v.VulnerabilityWindows[1].Close = &closeAt
	last := v.VulnerabilityWindows[len(v.VulnerabilityWindows)-1]
	last.Open = 120
	v.VulnerabilityWindows = append(v.VulnerabilityWindows, last)
	got = buildZeroLeakRemnantRedeployCandidates(st, sd, bench, roles, nil, nil, 3, 6, "ground")
	if len(got) != 3 || len(got[0].plan.Retreats) != 0 {
		t.Fatal("lost stay variant or exceeded split quota")
	}
	cyc := got[2]
	if err := cyc.plan.Validate(); err != nil {
		t.Fatal(err)
	}
	ds, rs := cyc.plan.Deploys, cyc.plan.Retreats
	if !cyc.allowSameCell || len(ds) != 3 || len(rs) != 1 || rs[0].Time != closeAt+0.5 || rs[0].Operator != ds[1].Operator || ds[1].Operator != ds[2].Operator || *ds[1].Time != 40 || *ds[2].Time != last.Open || ds[1].Position != ds[2].Position {
		t.Fatalf("invalid cycle %+v", cyc.plan)
	}

	// A short first opening must not suppress a later valid cycle.
	short, later := 44.0, 55.0
	v.VulnerabilityWindows[1].Close = &short
	v.VulnerabilityWindows[2].Close = &later
	got = buildZeroLeakRemnantRedeployCandidates(st, sd, nil, roles, map[string]float64{"dead": 10}, nil, 3, 3)
	if len(got) != 3 || len(got[0].plan.Retreats) != 0 || len(got[2].plan.Retreats) != 1 || got[2].plan.Retreats[0].Time != later+0.5 || len(got[2].plan.Deploys) != 3 || *got[2].plan.Deploys[2].Time != 70 {
		t.Fatalf("missing later redeploy cycle %+v", got)
	}
}
