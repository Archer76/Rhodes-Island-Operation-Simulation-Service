package main

import (
	"encoding/json"
	"testing"

	"rios-sim/core"
)

func TestThreatDwell(t *testing.T) {
	h := threatHeat{}
	pass, hold, elite, boss := [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}, [2]int{3, 0}
	h.add(EnemyArrival{Speed: 1, Visits: []Visit{{Cell: pass, Exit: 1}}}, RoutePlan{}, &EnemyStats{}, 30)
	h.add(EnemyArrival{Speed: 1, Visits: []Visit{{Cell: hold, Enter: 9, Exit: 10}}}, RoutePlan{Legs: []RouteLeg{{Kind: "wait", Seconds: 9}}}, &EnemyStats{}, 30)
	h.add(EnemyArrival{Speed: 1, Visits: []Visit{{Cell: elite, Exit: 10}}}, RoutePlan{}, &EnemyStats{LevelType: "ELITE"}, 30)
	h.add(EnemyArrival{}, RoutePlan{Points: [][2]float64{{3, 0}}}, &EnemyStats{LevelType: "BOSS"}, 30)
	if h[hold] != 10 || h[hold] <= h[pass] || h[elite] <= h[hold] || h[boss] <= h[elite] || h.score(nil, [][2]int{elite, hold}) <= h.score(nil, [][2]int{pass, hold}) {
		t.Fatal(h)
	}
}

func TestHubPlacement(t *testing.T) {
	a, b, c := [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}
	seed := scoredState{state: []CandidateRow{{Operator: "carry", Position: a}, {Operator: "block", Position: b}, {Operator: "other", Position: c}}, v: &Verdict{pressure: map[string]float64{"block": 2.5}}}
	pool := &allyCoveragePool{roles: map[string]opRoleInfo{"carry": {WaveClear: true}, "block": {Block: 3}, "other": {IsVanguard: true}}}
	for i, cover := range []map[[2]int]bool{{c: true}, {a: true, c: true}, {a: true, b: true}} {
		pool.entries = append(pool.entries, allyCoverageEntry{isMedic: true, cand: CandidateRow{Operator: "support", Position: [2]int{i, 1}}, coverSet: cover})
	}
	rows := expandDeathDrivenHealers(seed, pool, nil, nil, 1, 1)
	if len(rows) != 1 || rows[0].Position[0] != 2 {
		t.Fatal(rows)
	}
}

func TestVulnerabilityAnchor(t *testing.T) {
	e := newEnemy(SpawnSpec{HP: 10, LevelType: "BOSS"}, 0, [2]float64{}, nil)
	if !e.trackWindow {
		t.Fatal("untracked boss")
	}
	v := &Verdict{Events: []Event{{Kind: "deploy", Who: "burst", T: 1}}}
	observeWindow(e, 1, v)
	e.invincible = true
	observeWindow(e, 10, v)
	e.invincible = false
	e.targetFree = tfUntargetable
	observeWindow(e, 11, v)
	e.targetFree = 0
	observeWindow(e, 12, v)
	observeWindow(e, 13, v)
	e.invincibleUntil = 15
	observeWindow(e, 14, v)
	observeWindow(e, 15, v)
	if len(v.VulnerableAt) != 2 || v.VulnerableAt[0] != 12 || v.VulnerableAt[1] != 15 {
		t.Fatal(v.VulnerableAt)
	}
	seed := scoredState{state: []CandidateRow{{Operator: "burst", Skill: 2, Direction: "Right"}}, v: v}
	got := buildManualSkillTimingCandidates(&Stage{}, seed, nil, nil, 2)
	if len(got) == 0 || got[0].plan.Skills[0].Time != 12 || got[0].plan.Deploys[0].AutoSkill {
		t.Fatal(got)
	}
}

func TestSquadAuraMarginal(t *testing.T) {
	var provider scoredRosterOp
	if err := json.Unmarshal([]byte(`{"groupId":"group","talents":[{"candidates":[{"description":"编队中有四名【同盟】干员时所有干员攻击力+12%","blackboard":[{"key":"atk","value":0.12}]}]},{"candidates":[{"description":"在场时，所有【同盟】干员每秒回复生命","blackboard":[{"key":"hp_recovery_per_sec_by_max_hp_ratio","value":0.02}]}]}]}`), &provider.meta); err != nil {
		t.Fatal(err)
	}
	provider.auras = passiveAuras(provider)
	ally := scoredRosterOp{meta: matcherCharMeta{GroupID: "group"}}
	team := []scoredRosterOp{provider, ally, ally}
	p := StageProfile{}
	first := synergyBonus(team[:1], ally, p)
	if len(provider.auras) != 2 || first <= 0 || synergyBonus(team, ally, p) <= first || synergyBonus(team, scoredRosterOp{}, p) != 0 {
		t.Fatal(provider.auras)
	}
	for _, tag := range []string{"true_dmg", "elemental", "summon_blocker"} {
		c := scoredRosterOp{tags: map[string]bool{tag: true}}
		if synergyBonus(nil, c, StageProfile{DualHighResCount: 1}) <= synergyBonus(nil, c, p) {
			t.Fatal(tag)
		}
	}
}

func TestEscortWindowReplay(t *testing.T) {
	row := []Tile{{Buildable: "RANGED"}, {Buildable: "RANGED"}, {Buildable: "RANGED"}}
	st := &Stage{Map: StageMap{Height: 1, Width: len(row), Tiles: [][]Tile{row}}}
	p := core.PlayPlan{Stage: "test", Deploys: []core.DeployOrder{{Operator: "shield", Direction: "Right", Skill: 1}}}
	v := &Verdict{Deployed: 1, CivilianLosses: []CivilianLoss{{Cell: [2]int{2, 0}, Time: 110}}, Events: []Event{
		{Kind: "deploy", Who: "shield", T: 1},
		{Kind: "main_reunion_bsnake_screen_start", T: 30},
		{Kind: "death", Who: "shield", T: 60},
		{Kind: "main_reunion_bsnake_screen_start", T: 100},
		{Kind: "main_reunion_bsnake_screen_wave", T: 102},
	}}
	v.barragePaths = []*barragePath{{launch: 102, cells: [][2]int{{0, 0}, {1, 0}, {2, 0}}}}
	roles := map[string]opRoleInfo{"shield": {CharID: logosCharID, ProjectileIntercept: true, ProjectileInterceptSkill: 3, ProjectileInterceptChargeSec: 25}}
	cd := map[string]float64{"shield": 30}
	eval := func(candidate core.PlayPlan) *Verdict {
		if len(candidate.Retreats) != 1 {
			t.Fatal(candidate)
		}
		rt := candidate.Retreats[0].Time
		if rt >= 60 || rt <= 30 {
			t.Fatal(rt)
		}
		if len(candidate.Deploys) == 1 {
			probe := *v
			probe.Events = append([]Event(nil), v.Events...)
			probe.Events[2] = Event{T: rt, Kind: "retreat", Who: "shield"}
			return &probe
		}
		if *candidate.Deploys[1].Time < rt+30 || candidate.Skills[0].Time != 100 {
			t.Fatal(candidate)
		}
		return &Verdict{Deployed: 2, Won: true, Life: 2}
	}
	best, r, n := refineEscortWindow(st, &p, v, roles, cd, eval)
	if n != 2 || best == &p || starsOf(r) != 3 || len(p.Retreats) != 0 || len(p.Deploys) != 1 {
		t.Fatal(n, best, r)
	}
}

func TestDeniedReturnPreservesInitial(t *testing.T) {
	at := 40.
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "guard"}, {Operator: "guard", Time: &at}, {Operator: "other", Time: &at}}}
	v := &Verdict{CostDenied: [][4]any{{at, "guard", 5, 3}, {at, "other", 8, 3}}}
	next, ok := withoutDeniedReturns(p, v)
	if !ok || len(next.Deploys) != 2 || next.Deploys[1].Operator != "other" || len(p.Deploys) != 3 {
		t.Fatal(next)
	}
}

func TestSquadAuraUnlock(t *testing.T) {
	var c scoredRosterOp
	if err := json.Unmarshal([]byte(`{"talents":[{"candidates":[{"unlockCondition":{"phase":"PHASE_1","level":30},"requiredPotentialRank":2,"description":"在场时所有友方单位的技力自然回复速度提升","blackboard":[{"key":"sp_recovery_per_sec","value":0.3}]}]}]}`), &c.meta); err != nil {
		t.Fatal(err)
	}
	c.entry.Elite, c.entry.Level, c.entry.Potential = 1, 30, 2
	if len(passiveAuras(c)) != 0 {
		t.Fatal("locked potential")
	}
	c.entry.Potential = 3
	c.auras = passiveAuras(c)
	if synergyBonus([]scoredRosterOp{{}}, c, StageProfile{}) <= 0 {
		t.Fatal("missing global aura")
	}
	c.entry.Level = 29
	if len(passiveAuras(c)) != 0 {
		t.Fatal("locked level")
	}
}
