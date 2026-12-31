package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"rios-sim/core"
)

func TestMedicRescueFullSquad(t *testing.T) {
	roles := map[string]opRoleInfo{
		"vg": {IsVanguard: true}, "core": {WaveClear: true}, "heal": {Profession: "MEDIC"},
	}
	var state []CandidateRow
	for i, op := range []string{"vg", "core", "rapid", "blocked", "tail"} {
		state = append(state, CandidateRow{Operator: op, Position: [2]int{i, 0}})
	}
	pool := &allyCoveragePool{entries: []allyCoverageEntry{{
		isMedic: true, cand: CandidateRow{Operator: "heal", Position: [2]int{1, 1}},
		coverSet: map[[2]int]bool{{1, 0}: true},
	}}}
	sd := scoredState{state: state, v: &Verdict{Leaks: 1, OperatorDeaths: 3,
		DeployRejected: [][3]any{{30.0, "blocked", "部署位已满"}},
		Events: []Event{{Kind: "deploy", Who: "core", T: 5}, {Kind: "deploy", Who: "rapid", T: 10},
			{Kind: "death", Who: "core", T: 15}, {Kind: "death", Who: "rapid", T: 25}},
	}}
	build := func(limit int) []tacticalCandidate {
		return buildMedicRescueCandidates(&Stage{}, sd, pool, roles, nil, limit)
	}
	got := build(5)
	if len(got) != 4 {
		t.Fatalf("got %d swaps", len(got))
	}
	for i, c := range got {
		drop := []string{"blocked", "rapid"}[i/2]
		if len(c.state) != 5 || c.state[0].Operator != "vg" || c.state[1+i%2].Operator != "heal" ||
			c.label != "满编急救换入 heal" || slices.ContainsFunc(c.state, func(r CandidateRow) bool { return r.Operator == drop }) {
			t.Fatalf("swap %d should drop %s: %+v", i, drop, c)
		}
	}
	if got := build(6); len(got) != 2 || len(got[0].state) != 6 || got[0].state[1].Operator != "heal" {
		t.Fatalf("spare slot: %+v", got)
	}
	sd.v.DeployRejected = nil
	sd.v.Leaks, sd.v.OperatorDeaths, sd.v.TimedOut = 0, 4, true
	if got := build(5); len(got) != 4 || got[2].state[4].Operator != "blocked" {
		t.Fatalf("expected rapid then tail replacement on wipe: %+v", got)
	}
}

func TestRejectedDeployLimitRetreat(t *testing.T) {
	roles := map[string]opRoleInfo{}
	sd := scoredState{v: &Verdict{DeployRejected: [][3]any{{114.0, "blocked", "部署位已满（同时上限 8）"}}}}
	for i, op := range []string{"dead", "gone", "scheduled", "regular", "extra", "flag", "blocked"} {
		sd.state = append(sd.state, CandidateRow{Operator: op, Position: [2]int{i, 0}})
		if op != "blocked" {
			roles[op] = opRoleInfo{IsVanguard: true, IsFlagBearer: op == "flag"}
			sd.v.Events = append(sd.v.Events, Event{Kind: "deploy", Who: op, T: 1})
		}
	}
	sd.v.Events = append(sd.v.Events, Event{Kind: "death", Who: "dead", T: 10}, Event{Kind: "retreat", Who: "gone", T: 20},
		Event{Kind: "deploy", Who: "dead", T: 114}, Event{Kind: "death", Who: "flag", T: 120})
	p := planFromState("test", sd.state, nil)
	p.Retreats = []core.RetreatOrder{{Operator: "scheduled", Time: 114.5}}
	sd.plan = &p
	base := []CandidateRow{{Operator: "blocked", Position: [2]int{9, 0}}}
	got := buildRejectedDeployRepairCandidates(&Stage{}, sd, base, nil, nil, roles, nil)
	if len(got) != 2 || len(p.Retreats) != 1 {
		t.Fatalf("unexpected repairs: %+v", got)
	}
	for i, op := range []string{"flag", "regular"} {
		c := got[i]
		if len(c.plan.Retreats) != 2 || c.plan.Retreats[1] != (core.RetreatOrder{Operator: op, Time: 113.5}) ||
			c.label != "撤先锋"+op+"腾位部署 blocked" || c.plan.Deploys[6].Time != nil || exactOrderSig(c.state) != exactOrderSig(sd.state) {
			t.Fatalf("unexpected repair: %+v", c)
		}
	}
}

func TestBuildOneOptDeployLimit(t *testing.T) {
	sd := scoredState{state: []CandidateRow{{Operator: "lead", Skill: 1}, {Operator: "blocked", Position: [2]int{1, 0}, Skill: 1}},
		v: &Verdict{DeployRejected: [][3]any{{114.0, "blocked", "部署位已满（同时上限 8）"}}}}
	alts := map[string][]altSkillChoice{"lead": {{Skill: 2}}, "blocked": {{Skill: 2}}}
	base := []CandidateRow{{Operator: "blocked", Position: [2]int{2, 0}}}
	got := buildOneOptLNSCandidates(&Stage{}, sd, base, nil, nil, alts, nil, nil, nil, 2)
	if len(got) != 2 || got[0].state[0].Skill != 2 || got[1].state[1].Skill != 2 {
		t.Fatalf("expected normal priority and same-cell skill changes: %+v", got)
	}
}

func TestSelectDiverseBeamV5_PreservesVanguardAndSurvival(t *testing.T) {
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"星熊":  {Profession: "TANK", IsSupport: true, IsMelee: true, DeployCost: 23},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	mk := func(op string, kills, deaths int, elapsed float64) scoredState {
		v := &Verdict{Won: false, Life: 0, Leaks: 3, Kills: kills, OperatorDeaths: deaths, Elapsed: elapsed}
		return scoredState{
			key:   rankOf(v),
			state: []CandidateRow{{Operator: op, Position: [2]int{1, 1}, Direction: "Right", Skill: 1}},
			v:     v,
		}
	}
	uniq := []scoredState{
		mk("逻各斯", 15, 2, 30),
		mk("星熊", 12, 2, 35),
		{key: rankOf(&Verdict{Life: 0, Leaks: 3, Kills: 11, OperatorDeaths: 2, Elapsed: 32}),
			state: []CandidateRow{{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Left", Skill: 1}},
			v:     &Verdict{Life: 0, Leaks: 3, Kills: 11, OperatorDeaths: 2, Elapsed: 32}},
		{key: rankOf(&Verdict{Life: 0, Leaks: 3, Kills: 10, OperatorDeaths: 2, Elapsed: 31}),
			state: []CandidateRow{{Operator: "星熊", Position: [2]int{3, 3}, Direction: "Up", Skill: 1}},
			v:     &Verdict{Life: 0, Leaks: 3, Kills: 10, OperatorDeaths: 2, Elapsed: 31}},
		mk("调香师", 8, 0, 55), // 低阵亡且长存
		mk("桃金娘", 2, 0, 40), // 先锋开局
	}
	got := selectDiverseBeamV5(uniq, 4, roles, nil)
	if len(got) != 4 {
		t.Fatalf("want 4 beam states, got %d", len(got))
	}
	hasVG := false
	hasLowDeath := false
	for _, s := range got {
		if roles[s.state[0].Operator].IsVanguard {
			hasVG = true
		}
		if s.v.OperatorDeaths == 0 && s.v.Elapsed >= 50 {
			hasLowDeath = true
		}
	}
	if !hasVG {
		t.Fatalf("expected vanguard opener preserved in shallow beam")
	}
	if !hasLowDeath {
		t.Fatalf("expected low-death long-survival branch preserved in beam")
	}
}

func TestExpandDepthStatesV5_FrontInsertsHealerBeforeDeath(t *testing.T) {
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true},
		"逻各斯": {Profession: "CASTER"},
		"调香师": {Profession: "MEDIC", IsSupport: true},
	}
	seedV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          2,
		OperatorDeaths: 1,
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "桃金娘"},
			{T: 15.0, Kind: "deploy", Who: "逻各斯"},
			{T: 28.0, Kind: "death", Who: "逻各斯"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}
	allyPool := &allyCoveragePool{
		entries: []allyCoverageEntry{
			{
				cand:      CandidateRow{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
				coverSet:  map[[2]int]bool{{2, 2}: true, {1, 1}: true},
				allyTiles: 6,
				isMedic:   true,
			},
		},
	}
	states, _ := expandDepthStatesV5([]scoredState{seed}, nil, nil, roles, nil, allyPool, nil)
	foundFrontInsert := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "桃金娘" && st[1].Operator == "调香师" && st[2].Operator == "逻各斯" {
			foundFrontInsert = true
			break
		}
	}
	if !foundFrontInsert {
		t.Fatalf("expected healer 调香师 front-inserted before dying operator 逻各斯; got %d states", len(states))
	}
}

func TestEventOperatorNameStripsDamageSuffix(t *testing.T) {
	if got := eventOperatorName("桃金娘（承受 2284 伤害）"); got != "桃金娘" {
		t.Fatalf("want 桃金娘, got %q", got)
	}
	if got := eventOperatorName("星熊(承受 3513 伤害)"); got != "星熊" {
		t.Fatalf("want 星熊, got %q", got)
	}
	v := &Verdict{Events: []Event{{T: 22.8, Kind: "death", Who: "桃金娘（承受 2284 伤害）"}}}
	facts := extractVerdictFacts(v)
	if facts.deathTime["桃金娘"] != 22.8 {
		t.Fatalf("expected deathTime[桃金娘]=22.8, got %+v", facts.deathTime)
	}
}

func TestBuildOrderSwapCandidates_MovesVanguardAndHealer(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	seedV := &Verdict{
		OperatorDeaths: 1,
		Events:         []Event{{T: 25.0, Kind: "death", Who: "逻各斯"}},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
		},
		v: seedV,
	}
	cands := buildOrderSwapCandidates(st, seed, roles, nil, 10)
	hasVGFirst := false
	hasHealerFirst := false
	for _, c := range cands {
		if len(c.state) == 3 && c.state[0].Operator == "桃金娘" {
			hasVGFirst = true
		}
		if len(c.state) == 3 && c.state[0].Operator == "调香师" {
			hasHealerFirst = true
		}
	}
	if !hasVGFirst || !hasHealerFirst {
		t.Fatalf("expected vanguard-first (%v) and healer-before-death (%v)", hasVGFirst, hasHealerFirst)
	}
}

func TestBuildOrderSwapCandidates_PromotesLateVanguardToFront(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"op0": {Profession: "WARRIOR", IsMelee: true, DeployCost: 19},
		"op1": {Profession: "CASTER", DeployCost: 22},
		"op2": {Profession: "SNIPER", DeployCost: 16},
		"op3": {Profession: "MEDIC", IsSupport: true, DeployCost: 18},
		"op4": {Profession: "TANK", IsMelee: true, DeployCost: 23},
		"vg5": {Profession: "PIONEER", IsVanguard: true, IsFlagBearer: true, IsMelee: true, DeployCost: 10},
	}
	seedV := &Verdict{
		Life:       0,
		Leaks:      2,
		LeakEvents: [][3]any{{45.0, "enemy_a", 1}},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "op0", Position: [2]int{1, 1}, Direction: "Right", Skill: 2},
			{Operator: "op1", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
			{Operator: "op2", Position: [2]int{3, 2}, Direction: "Right", Skill: 3},
			{Operator: "op3", Position: [2]int{4, 2}, Direction: "Left", Skill: 2},
			{Operator: "op4", Position: [2]int{5, 1}, Direction: "Left", Skill: 2},
			{Operator: "vg5", Position: [2]int{6, 1}, Direction: "Left", Skill: 1},
		},
		v: seedV,
	}
	cands := buildOrderSwapCandidates(st, seed, roles, nil, 10)
	if len(cands) == 0 || cands[0].state[0].Operator != "vg5" {
		t.Fatalf("expected late DP vanguard vg5 promoted to index 0 first, got %+v", cands)
	}
}

func TestBuildManualSkillTimingCandidates_AlignsCrisisWindow(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
	}
	seedV := &Verdict{
		Leaks:      1,
		LeakEvents: [][3]any{{40.0, "enemy_boss", 1}},
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "桃金娘"},
			{T: 14.0, Kind: "deploy", Who: "逻各斯"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}
	cands := buildManualSkillTimingCandidates(st, seed, roles, nil, 8)
	if len(cands) == 0 {
		t.Fatalf("expected manual skill timing candidates aligned to crisis @40.0s")
	}
	for _, c := range cands {
		if len(c.plan.Skills) != 1 || c.plan.Skills[0].Operator != "逻各斯" {
			t.Fatalf("unexpected skill order: %+v", c.plan.Skills)
		}
		if c.plan.Deploys[1].AutoSkill {
			t.Fatalf("expected AutoSkill=false on manually timed operator")
		}
	}
}

func TestBuildManualSkillTimingCandidates_AlignsBarrageStart(t *testing.T) {
	st := &Stage{LevelID: "test_barrage"}
	seed := scoredState{
		state: []CandidateRow{
			{Operator: "逻各斯", Position: [2]int{5, 0}, Direction: "Down", Skill: 3},
		},
		v: &Verdict{
			Events: []Event{
				{T: 20.0, Kind: "deploy", Who: "逻各斯"},
				{T: 180.0, Kind: "main_reunion_bsnake_screen_start", Who: "“不死的黑蛇”"},
			},
		},
	}
	roles := map[string]opRoleInfo{
		"逻各斯": {DeployCost: 21},
	}
	cands := buildManualSkillTimingCandidates(st, seed, roles, nil, 4)
	foundExact := false
	for _, tc := range cands {
		for _, so := range tc.plan.Skills {
			if so.Operator == "逻各斯" && so.Slot == 3 && so.Time >= 179.8 && so.Time <= 180.2 {
				foundExact = true
			}
		}
	}
	if !foundExact {
		t.Fatalf("expected manual skill timing aligned at barrage start 180.0s, got %+v", cands)
	}
}

func TestRefineWithV5LNS_WaveRepairLimits(t *testing.T) {
	for _, tc := range []struct {
		elapsed               float64
		leaks, survival, wave int
	}{
		{299.9, 2, 32, 120},
		{300, 1, 8, 24},
		{300, 2, 12, 24},
		{420, 3, 12, 24},
	} {
		s, w := lnsWaveRepairLimits(&Verdict{Elapsed: tc.elapsed, Leaks: tc.leaks})
		if s != tc.survival || w != tc.wave {
			t.Errorf("elapsed %.1f, leaks %d: got %d/%d, want %d/%d", tc.elapsed, tc.leaks, s, w, tc.survival, tc.wave)
		}
	}
}

// Each 1-opt step can switch one more skill. The next prefix is reachable
// only if the previous round's improvement becomes a seed.
func runLNSBudgetChain(parent context.Context, budget time.Duration, step func(context.Context, int) *Verdict) *scoredState {
	st := &Stage{LevelID: "test"}
	var state []CandidateRow
	alts := map[string][]altSkillChoice{}
	for i, name := range []string{"a", "b", "c"} {
		state = append(state, CandidateRow{Operator: name, Position: [2]int{i, 0}, Direction: "Right", Skill: 1})
		alts[name] = []altSkillChoice{{Skill: 2}}
	}
	p := planFromState(st.LevelID, state, nil)
	v := &Verdict{Elapsed: 60, Kills: 40, Leaks: 3}
	seed := scoredState{state: state, plan: &p, v: v, key: rankOf(v)}
	eval := func(ctx context.Context, plan core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
		n := 0
		for i, d := range plan.Deploys {
			if d.Operator != state[i].Operator || (d.Skill == 2 && i != n) {
				return &plan, v, "", nil
			}
			if d.Skill == 2 {
				n++
			}
		}
		if n == 0 {
			return &plan, v, "", nil
		}
		return &plan, step(ctx, n), "", nil
	}
	got, _, _ := refineWithV5LNSWithBudget(parent, st, []scoredState{seed}, nil, nil, nil, alts, nil, nil, nil, nil, 3, 3, budget, eval)
	return got
}

func TestRefineWithV5LNS_MajorBreakthroughExtendsWallBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		got := runLNSBudgetChain(context.Background(), 80*time.Millisecond, func(ctx context.Context, n int) *Verdict {
			if n == 1 {
				time.Sleep(90 * time.Millisecond)
				if ctx.Err() != context.DeadlineExceeded {
					t.Error("first round should have expired")
				}
				return &Verdict{Elapsed: 420, Kills: 86, Leaks: 2}
			}
			deadline, _ := ctx.Deadline()
			if n != 2 || ctx.Err() != nil || deadline.Sub(start) != 160*time.Millisecond {
				t.Errorf("step %d deadline %v, err %v", n, deadline.Sub(start), ctx.Err())
			}
			return &Verdict{Won: true, Life: 3, Kills: 90}
		})
		if got == nil || starsOf(got.v) != 3 {
			t.Fatalf("missing three-star follow-up: %+v", got)
		}
	})
}

func TestRefineWithV5LNS_BreakthroughExtensionRespectsOuterDeadlineAndCap(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		budget, outer, delay, limit time.Duration
	}{
		{"outer", 80 * time.Millisecond, 130 * time.Millisecond, 60 * time.Millisecond, 130 * time.Millisecond},
		{"small cap", 80 * time.Millisecond, time.Second, 60 * time.Millisecond, 160 * time.Millisecond},
		{"large cap", 45 * time.Second, 2 * time.Minute, 40 * time.Second, 105 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				parent, cancel := context.WithTimeout(context.Background(), tc.outer)
				defer cancel()
				cleanup := make(chan struct{})
				defer close(cleanup)
				got := runLNSBudgetChain(parent, tc.budget, func(ctx context.Context, n int) *Verdict {
					if n < 3 {
						time.Sleep(tc.delay)
						return &Verdict{Elapsed: 420, Kills: 80 + n, Leaks: 3 - n}
					}
					deadline, _ := ctx.Deadline()
					if deadline.Sub(start) != tc.limit {
						t.Errorf("deadline %v, want %v", deadline.Sub(start), tc.limit)
					}
					<-ctx.Done()
					if tc.limit == tc.outer {
						// An in-flight evaluation may need extra cleanup time.
						<-cleanup
					}
					return &Verdict{Elapsed: 420, Kills: 80, Leaks: 2}
				})
				if got == nil || got.v.Leaks != 1 || time.Since(start) != tc.limit {
					t.Fatalf("best %+v, elapsed %v, want %v", got, time.Since(start), tc.limit)
				}
			})
		})
	}
}

func TestRefineWithV5LNS_MultiRoundImprovementAndEarlyStop(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	initV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          2,
		Kills:          10,
		OperatorDeaths: 1,
		Events:         []Event{{T: 22.0, Kind: "death", Who: "逻各斯"}},
	}
	initState := []CandidateRow{
		{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
		{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
	}
	initPlan := planFromState(st.LevelID, initState, nil)
	seed := scoredState{key: rankOf(initV), state: initState, plan: &initPlan, v: initV}

	// 模拟两轮递增：第 1 轮把桃金娘前置到首位（25 杀），第 2 轮再把调香师前移到逻各斯前达成 3★！
	eval := func(_ context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
		pCopy := p
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" && p.Deploys[1].Operator == "调香师" {
			return &pCopy, &Verdict{Won: true, Life: 3, Leaks: 0, Kills: 40}, "", nil
		}
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" {
			return &pCopy, &Verdict{
				Won: false, Life: 0, Leaks: 1, Kills: 25, OperatorDeaths: 1,
				Events: []Event{{T: 30.0, Kind: "death", Who: "逻各斯"}},
			}, "", nil
		}
		return &pCopy, &Verdict{Won: false, Life: 0, Leaks: 2, Kills: 10, OperatorDeaths: 1}, "", nil
	}

	got, evals, label := refineWithV5LNS(context.Background(), st, []scoredState{seed}, nil, nil, roles, nil, nil, nil, nil, nil, 1, 4, eval)
	if evals == 0 || got == nil {
		t.Fatalf("expected refinement result, got nil (evals=%d)", evals)
	}
	if starsOf(got.v) != 3 {
		t.Fatalf("expected 3-star via 2-round LNS, got stars=%d label=%q", starsOf(got.v), label)
	}
}

func TestRefineWithV5LNS_BreakthroughSeedContinuation(t *testing.T) {
	st := &Stage{LevelID: "test_stage"}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsFlagBearer: true, DeployCost: 10},
		"调香师": {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	initV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          3,
		Kills:          50,
		OperatorDeaths: 1,
		Events:         []Event{{T: 22.0, Kind: "death", Who: "逻各斯"}},
		LeakEvents:     [][3]any{{40.0, "enemy_a", 3}},
	}
	initState := []CandidateRow{
		{Operator: "逻各斯", Position: [2]int{2, 2}, Direction: "Right", Skill: 3},
		{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
		{Operator: "调香师", Position: [2]int{3, 2}, Direction: "Left", Skill: 2},
	}
	initPlan := planFromState(st.LevelID, initState, nil)
	seed := scoredState{key: rankOf(initV), state: initState, plan: &initPlan, v: initV}

	// Round 0: [桃金娘, 逻各斯, 调香师] has fewer kills (30 < 50, so does NOT beat best.key),
	// but reduces leaks (2 < 3) and delays first leak (+10s). LNS must retain it as a
	// breakthrough seed so round 1 can derive [桃金娘, 调香师, 逻各斯] -> 3-star.
	eval := func(_ context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
		pCopy := p
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" && p.Deploys[1].Operator == "调香师" {
			return &pCopy, &Verdict{Won: true, Life: 3, Leaks: 0, Kills: 60}, "", nil
		}
		if len(p.Deploys) == 3 && p.Deploys[0].Operator == "桃金娘" {
			return &pCopy, &Verdict{
				Won: false, Life: 0, Leaks: 2, Kills: 30, OperatorDeaths: 1,
				Events:     []Event{{T: 30.0, Kind: "death", Who: "逻各斯"}},
				LeakEvents: [][3]any{{50.0, "enemy_a", 2}},
			}, "", nil
		}
		return &pCopy, &Verdict{
			Won: false, Life: 0, Leaks: 3, Kills: 40, OperatorDeaths: 1,
			LeakEvents: [][3]any{{40.0, "enemy_a", 3}},
		}, "", nil
	}

	got, evals, label := refineWithV5LNS(context.Background(), st, []scoredState{seed}, nil, nil, roles, nil, nil, nil, nil, nil, 1, 4, eval)
	if evals == 0 || got == nil {
		t.Fatalf("expected breakthrough continuation to find improvement, got nil (evals=%d)", evals)
	}
	if starsOf(got.v) != 3 {
		t.Fatalf("expected 3-star via LNS breakthrough continuation, got stars=%d label=%q", starsOf(got.v), label)
	}
}

func TestLeakRouteIndexDirectBlockAndFlyingDistinction(t *testing.T) {
	idx := &leakRouteIndex{
		initialCost:      10,
		costIncreaseTime: 1.0,
		byName: map[string][]leakEnemyRoute{
			"狂暴宿主投掷手": {
				{
					enemyName:  "狂暴宿主投掷手",
					enemyID:    "enemy_1034_lunsbr",
					route:      0,
					isFlying:   false,
					spawnTime:  5.0,
					arriveTime: 28.0,
					cellDwell:  map[[2]int]float64{{4, 1}: 1.2, {5, 1}: 1.2, {6, 1}: 1.2},
				},
			},
			"无人机": {
				{
					enemyName:  "无人机",
					enemyID:    "enemy_1005_yokai",
					route:      1,
					isFlying:   true,
					spawnTime:  10.0,
					arriveTime: 30.0,
					cellDwell:  map[[2]int]float64{{4, 2}: 1.0, {5, 2}: 1.0},
				},
			},
		},
		entries: []opLeakCoverEntry{
			{
				cand:       CandidateRow{Operator: "星熊", Position: [2]int{5, 1}, Direction: "Left", Skill: 2},
				coverSet:   map[[2]int]bool{{5, 1}: true, {4, 1}: true},
				isMelee:    true,
				deployCost: 23,
			},
			{
				air:        airModes{basic: true, active: true},
				cand:       CandidateRow{Operator: "逻各斯", Position: [2]int{5, 0}, Direction: "Down", Skill: 3},
				coverSet:   map[[2]int]bool{{4, 1}: true, {5, 1}: true, {6, 1}: true, {4, 2}: true, {5, 2}: true},
				isMelee:    false,
				deployCost: 21,
			},
		},
	}
	roles := map[string]opRoleInfo{
		"星熊":  {Profession: "TANK", IsMelee: true, DeployCost: 23},
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
	}

	// 地面漏怪：直接站在路径上的近战阻挡（星熊）应排首位
	groundSeed := scoredState{
		v: &Verdict{Leaks: 1, LeakEvents: [][3]any{{28.1, "狂暴宿主投掷手", 1}}},
	}
	gotGround := idx.findInterceptCandidates(groundSeed, roles, map[string]bool{}, map[[2]int]bool{}, "", 2, 4)
	if len(gotGround) < 2 || gotGround[0].Operator != "星熊" {
		t.Fatalf("expected melee direct blocker 星熊 first for ground leak, got %+v", gotGround)
	}

	// 飞行漏怪：近战不触发直接阻挡，覆盖路径的高台输出（逻各斯）应排首位
	flySeed := scoredState{
		v: &Verdict{Leaks: 1, LeakEvents: [][3]any{{30.0, "无人机", 1}}},
	}
	gotFly := idx.findInterceptCandidates(flySeed, roles, map[string]bool{}, map[[2]int]bool{}, "", 2, 4)
	if len(gotFly) == 0 || gotFly[0].Operator != "逻各斯" {
		t.Fatalf("expected ranged interceptor 逻各斯 first for flying leak, got %+v", gotFly)
	}
}

func TestExpandDepthStatesV5_EarlyLeakFrontInsertAndOneOptIntercept(t *testing.T) {
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true, DeployCost: 10},
		"逻各斯": {Profession: "CASTER", DeployCost: 21},
		"星熊":  {Profession: "TANK", IsMelee: true, DeployCost: 23},
	}
	idx := &leakRouteIndex{
		initialCost:      10,
		costIncreaseTime: 1.0,
		byName: map[string][]leakEnemyRoute{
			"疯狂的逐腐兽": {
				{
					enemyName:  "疯狂的逐腐兽",
					route:      0,
					isFlying:   false,
					spawnTime:  2.0,
					arriveTime: 20.8,
					cellDwell:  map[[2]int]float64{{2, 4}: 1.5, {3, 4}: 1.5},
				},
			},
		},
		entries: []opLeakCoverEntry{
			{
				cand:       CandidateRow{Operator: "星熊", Position: [2]int{3, 4}, Direction: "Left", Skill: 2},
				coverSet:   map[[2]int]bool{{3, 4}: true, {2, 4}: true},
				isMelee:    true,
				deployCost: 23,
			},
			{
				cand:       CandidateRow{Operator: "逻各斯", Position: [2]int{3, 3}, Direction: "Down", Skill: 3},
				coverSet:   map[[2]int]bool{{2, 4}: true, {3, 4}: true},
				isMelee:    false,
				deployCost: 21,
			},
		},
	}
	seedV := &Verdict{
		Won:        false,
		Life:       0,
		Leaks:      1,
		LeakEvents: [][3]any{{20.8, "疯狂的逐腐兽", 1}},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Right", Skill: 1},
			{Operator: "逻各斯", Position: [2]int{8, 8}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}

	// 1) Beam 扩展：早期漏怪应将星熊既追加队尾，又前插至桃金娘之后（索引 1）
	states, _ := expandDepthStatesV5([]scoredState{seed}, nil, nil, roles, nil, nil, idx)
	foundFront := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "桃金娘" && st[1].Operator == "星熊" && st[1].Position == [2]int{3, 4} {
			foundFront = true
			break
		}
	}
	if !foundFront {
		t.Fatalf("expected early-leak interceptor 星熊 front-inserted after vanguard, got %d states", len(states))
	}

	// 2) LNS 1-opt：即使 baseCands/fallbackCands 为空，也应为逻各斯生成漏怪路径拦截换位 [3,3]Down
	st := &Stage{LevelID: "test_h11_4"}
	oneOpt := buildOneOptLNSCandidates(st, seed, nil, nil, roles, nil, nil, idx, nil, 8)
	foundOneOpt := false
	for _, c := range oneOpt {
		if len(c.state) == 2 && c.state[1].Operator == "逻各斯" && c.state[1].Position == [2]int{3, 3} && c.state[1].Direction == "Down" {
			foundOneOpt = true
			break
		}
	}
	if !foundOneOpt {
		t.Fatalf("expected 1-opt leak intercept for 逻各斯 -> [3,3]Down, got %+v", oneOpt)
	}
}

func TestComputeEnemyThreatAndAntiLeakSlot(t *testing.T) {
	f64 := func(v float64) *float64 { return &v }
	normal := &EnemyStats{LevelType: "NORMAL", MaxHP: f64(1500), Atk: f64(200), LifePointReduce: f64(1)}
	elite := &EnemyStats{LevelType: "ELITE", MaxHP: f64(12000), Atk: f64(900), LifePointReduce: f64(1), ApplyWay: "RANGED"}
	boss := &EnemyStats{LevelType: "BOSS", MaxHP: f64(80000), Atk: f64(1200), LifePointReduce: f64(2), RebornCount: 1}
	tNorm, tElite, tBoss := computeEnemyThreat(normal), computeEnemyThreat(elite), computeEnemyThreat(boss)
	if !(tBoss > tElite && tElite > tNorm) {
		t.Fatalf("expected boss(%.2f) > elite(%.2f) > normal(%.2f)", tBoss, tElite, tNorm)
	}

	idx := &leakRouteIndex{
		threatByName: map[string]float64{
			"狂暴宿主投掷手": tElite,
			"普通源石虫":   tNorm,
		},
	}
	roles := map[string]opRoleInfo{
		"逻各斯": {Profession: "CASTER"},
		"泥岩":  {Profession: "TANK"},
		"星熊":  {Profession: "TANK"},
	}
	// 前 4 个全堆下路刷 17 杀，但 28.1s 就漏高威胁投掷手；第 5 个分兵守上路，首漏推迟到 88.6s
	mk := func(pos int, kills int, firstLeak float64) scoredState {
		v := &Verdict{
			Won: false, Life: 0, Leaks: 3, Kills: kills, Elapsed: 120,
			LeakEvents: [][3]any{{firstLeak, "狂暴宿主投掷手", 1}},
		}
		return scoredState{
			key:   rankOf(v),
			state: []CandidateRow{{Operator: "逻各斯", Position: [2]int{pos, 4}, Direction: "Left", Skill: 3}},
			v:     v,
		}
	}
	uniq := []scoredState{
		mk(1, 17, 28.1),
		mk(2, 16, 28.1),
		mk(3, 16, 28.1),
		mk(4, 15, 28.1),
		mk(5, 13, 88.6), // 分兵拦截，首漏推迟 60s
	}
	got := selectDiverseBeamV5(uniq, 4, roles, idx)
	keptAntiLeak := false
	for _, s := range got {
		if ft, _ := firstLeakInfo(s.v); ft >= 80.0 {
			keptAntiLeak = true
			break
		}
	}
	if !keptAntiLeak {
		t.Fatalf("expected anti-leak slot to preserve branch delaying first leak to 88.6s")
	}
}

func TestSelectDiverseBeamV5_PreservesVanguardAtDepth4(t *testing.T) {
	roles := map[string]opRoleInfo{
		"圣聆初雪": {Profession: "CASTER", DeployCost: 22},
		"星熊":   {Profession: "TANK", IsSupport: true, IsMelee: true, DeployCost: 23},
		"乌啾":   {Profession: "MEDIC", IsSupport: true, DeployCost: 18},
		"泥岩":   {Profession: "TANK", IsMelee: true, DeployCost: 36},
		"桃金娘":  {Profession: "PIONEER", IsVanguard: true, IsMelee: true, DeployCost: 10},
	}
	mkDepth4 := func(head string, posX int, kills int) scoredState {
		v := &Verdict{Won: false, Life: 0, Leaks: 3, Kills: kills, OperatorDeaths: 1, Elapsed: 120}
		return scoredState{
			key: rankOf(v),
			state: []CandidateRow{
				{Operator: head, Position: [2]int{posX, 1}, Direction: "Left", Skill: 1},
				{Operator: "星熊", Position: [2]int{9, 1}, Direction: "Left", Skill: 2},
				{Operator: "乌啾", Position: [2]int{7, 2}, Direction: "Right", Skill: 1},
				{Operator: "泥岩", Position: [2]int{8, 1}, Direction: "Left", Skill: 3},
			},
			v: v,
		}
	}
	uniq := []scoredState{
		mkDepth4("圣聆初雪", 5, 30),
		mkDepth4("圣聆初雪", 4, 29),
		mkDepth4("圣聆初雪", 3, 28),
		mkDepth4("圣聆初雪", 2, 27),
		mkDepth4("桃金娘", 10, 22), // 深度 4 的先锋开局分支
	}
	got := selectDiverseBeamV5(uniq, 4, roles, nil)
	hasVG := false
	for _, s := range got {
		if len(s.state) == 4 && roles[s.state[0].Operator].IsVanguard {
			hasVG = true
			break
		}
	}
	if !hasVG {
		t.Fatalf("expected vanguard opener preserved at depth 4")
	}
}

func TestOneOptLNSCandidates_RelocatesRapidDeathIntoMedicCover(t *testing.T) {
	st := &Stage{LevelID: "test_h14_4"}
	roles := map[string]opRoleInfo{
		"乌啾": {Profession: "MEDIC", IsSupport: true, DeployCost: 18},
		"望":  {Profession: "CASTER", DeployCost: 23},
	}
	seedV := &Verdict{
		Won:            false,
		Life:           0,
		Leaks:          1,
		OperatorDeaths: 1,
		Events: []Event{
			{T: 54.0, Kind: "deploy", Who: "乌啾"},
			{T: 121.0, Kind: "deploy", Who: "望"},
			{T: 125.0, Kind: "death", Who: "望（承受 1630 伤害）"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "乌啾", Position: [2]int{7, 2}, Direction: "Right", Skill: 1},
			{Operator: "望", Position: [2]int{7, 4}, Direction: "Right", Skill: 3},
		},
		v: seedV,
	}
	allyPool := &allyCoveragePool{
		entries: []allyCoverageEntry{
			{
				cand:      CandidateRow{Operator: "乌啾", Position: [2]int{7, 2}, Direction: "Right", Skill: 1},
				coverSet:  map[[2]int]bool{{7, 2}: true, {8, 2}: true, {9, 2}: true, {8, 1}: true},
				allyTiles: 4,
				isMedic:   true,
			},
		},
	}
	baseCands := []CandidateRow{
		{Operator: "望", Position: [2]int{5, 5}, Direction: "Right", Skill: 3, Dwell: 9.0},
		{Operator: "望", Position: [2]int{8, 2}, Direction: "Right", Skill: 3, Dwell: 5.0},
	}
	cands := buildOneOptLNSCandidates(st, seed, baseCands, nil, roles, nil, allyPool, nil, nil, 6)
	if len(cands) == 0 {
		t.Fatalf("expected 1-opt relocation candidates")
	}
	if cands[0].state[1].Operator != "望" || cands[0].state[1].Position != [2]int{8, 2} {
		t.Fatalf("expected rapid-death op 望 relocated first into active medic cover [8,2], got %+v (label=%q)", cands[0].state[1].Position, cands[0].label)
	}
}

func TestBuildOrderSwapCandidates_MovesLateDefenderBeforeFirstLeak(t *testing.T) {
	st := &Stage{LevelID: "main_06-05"}
	roles := map[string]opRoleInfo{
		"桃金娘": {Profession: "PIONEER", IsVanguard: true, IsMelee: true, DeployCost: 10},
		"提丰":  {Profession: "SNIPER", IsMelee: false, DeployCost: 24},
		"星熊":  {Profession: "TANK", IsMelee: true, DeployCost: 23},
	}
	seedV := &Verdict{
		Leaks:      1,
		LeakEvents: [][3]any{{32.1, "狂暴宿主投掷手", 1}},
		Events: []Event{
			{T: 3.0, Kind: "deploy", Who: "桃金娘"},
			{T: 17.0, Kind: "deploy", Who: "提丰"},
			{T: 34.0, Kind: "deploy", Who: "星熊"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "桃金娘", Position: [2]int{5, 3}, Direction: "Right", Skill: 1},
			{Operator: "提丰", Position: [2]int{8, 2}, Direction: "Left", Skill: 2},
			{Operator: "星熊", Position: [2]int{7, 3}, Direction: "Left", Skill: 2},
		},
		v: seedV,
	}
	cands := buildOrderSwapCandidates(st, seed, roles, nil, 8)
	found := false
	for _, c := range cands {
		if len(c.state) == 3 && c.state[0].Operator == "桃金娘" && c.state[1].Operator == "星熊" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected late melee defender 星熊 shifted before first leak @32.1s right after vanguard")
	}
}

func TestLookupLeakRoute_DynamicSummonFallback(t *testing.T) {
	idx := &leakRouteIndex{
		byName: map[string][]leakEnemyRoute{
			"自助出餐终端原型机": {
				{
					route:      5,
					spawnTime:  3.0,
					arriveTime: 60.0,
					isFlying:   false,
					cellDwell:  map[[2]int]float64{{10, 4}: 2.0, {11, 4}: 1.0},
				},
			},
		},
		byID: map[string][]leakEnemyRoute{},
	}
	cells, isFlying := idx.lookupLeakRoute(17.6, "失控的修理小助手")
	if isFlying {
		t.Fatalf("expected dynamic summon fallback isFlying=false")
	}
	if len(cells) != 1 || cells[[2]int{10, 4}] != 2.0 {
		t.Fatalf("expected compact fallback to top spawner choke cell [10,4], got %+v", cells)
	}
}

func TestLookupLeakRouteForVerdict_DynamicSummonExactPath(t *testing.T) {
	idx := &leakRouteIndex{
		byName: map[string][]leakEnemyRoute{
			"站桩无敌怪": {
				{
					route:      0,
					spawnTime:  0.0,
					arriveTime: 999.0,
					isFlying:   false,
					cellDwell:  map[[2]int]float64{{1, 5}: 999.0},
				},
			},
		},
		byID: map[string][]leakEnemyRoute{},
	}
	v := &Verdict{
		Leaks:      1,
		LeakEvents: [][3]any{{17.6, "失控的修理小助手", 1}},
		LeakPaths: []LeakPathRecord{
			{
				Time:     17.6,
				Name:     "失控的修理小助手",
				IsFlying: false,
				Cells:    [][2]int{{3, 7}, {8, 7}, {10, 7}, {10, 4}, {11, 4}},
			},
		},
	}
	cells, isFlying := idx.lookupLeakRouteForVerdict(v, 17.6, "失控的修理小助手")
	if isFlying {
		t.Fatalf("expected isFlying=false")
	}
	if _, polluted := cells[[2]int{1, 5}]; polluted {
		t.Fatalf("expected exact LeakPaths to avoid static wait-unit pollution, got %+v", cells)
	}
	if cells[[2]int{10, 7}] <= 0 || cells[[2]int{10, 4}] <= 0 {
		t.Fatalf("expected exact route cells [10,7] and [10,4], got %+v", cells)
	}
}

func TestPlanFromStatePreservingTactics(t *testing.T) {
	basePlan := &core.PlayPlan{
		Stage: "hard_15-04",
		Deploys: []core.DeployOrder{
			{Operator: "圣聆初雪", Position: [2]int{8, 6}, Direction: "Right", Skill: 3, AutoSkill: false},
			{Operator: "望", Position: [2]int{11, 3}, Direction: "Left", Skill: 1, AutoSkill: false},
			{Operator: "桃金娘", Position: [2]int{10, 6}, Direction: "Up", Skill: 1, AutoSkill: true},
		},
		Skills: []core.SkillOrder{
			{Operator: "圣聆初雪", Time: 28.0, Slot: 3},
			{Operator: "望", Time: 30.0, Slot: 1},
		},
		Retreats: []core.RetreatOrder{
			{Operator: "桃金娘", Time: 45.0},
		},
	}
	next := []CandidateRow{
		{Operator: "圣聆初雪", Position: [2]int{8, 6}, Direction: "Right", Skill: 3},
		{Operator: "望", Position: [2]int{6, 2}, Direction: "Right", Skill: 3},
	}
	p := planFromStatePreservingTactics("hard_15-04", next, basePlan, nil)
	if len(p.Skills) != 1 || p.Skills[0].Operator != "圣聆初雪" || p.Skills[0].Time != 28.0 {
		t.Fatalf("expected only 圣聆初雪 S3 manual skill preserved, got %+v", p.Skills)
	}
	if p.Deploys[0].AutoSkill {
		t.Fatalf("expected 圣聆初雪 AutoSkill=false when manual skill preserved")
	}
	if !p.Deploys[1].AutoSkill {
		t.Fatalf("expected 望 AutoSkill=true after switching skill slot 1->3")
	}
	if len(p.Retreats) != 0 {
		t.Fatalf("expected removed operator retreat dropped, got %+v", p.Retreats)
	}
}

func TestRankOf_TimedOutPrefersFewerRemnants(t *testing.T) {
	moreRem := rankOf(&Verdict{
		Won:      false,
		TimedOut: true,
		Life:     3,
		Kills:    124,
		Remnants: make([][2]any, 12),
	})
	fewerRem := rankOf(&Verdict{
		Won:      false,
		TimedOut: true,
		Life:     3,
		Kills:    100,
		Remnants: make([][2]any, 6),
	})
	if !fewerRem.better(moreRem) {
		t.Fatalf("expected fewer remnants (6, kills=100) to outrank more remnants (12, kills=124) in timed-out positive-life state")
	}
	// 常规 life=0 失败局仍按 kills 排序
	deadMoreKills := rankOf(&Verdict{Won: false, TimedOut: false, Life: 0, Kills: 66, Remnants: make([][2]any, 15)})
	deadFewerKills := rankOf(&Verdict{Won: false, TimedOut: false, Life: 0, Kills: 50, Remnants: make([][2]any, 8)})
	if !deadMoreKills.better(deadFewerKills) {
		t.Fatalf("expected life=0 non-timed-out states to remain ordered by kills")
	}
}

func TestRankStrictWeakOrdering(t *testing.T) {
	var keys []rankKey
	for _, stars := range []int{0, 2, 3} {
		for _, life := range []int{0, 1} {
			for _, timeout := range []bool{false, true} {
				for rem := 0; rem <= 2; rem++ {
					for kills := 0; kills <= 1; kills++ {
						for lost := 0; lost <= 1; lost++ {
							for dmg := 0; dmg <= 1; dmg++ {
								v := Verdict{Won: stars > 0, Life: life, TimedOut: timeout, Remnants: make([][2]any, rem), Kills: kills,
									LeakEvents: [][3]any{{0, "enemy", lost}}, DamageDealt: float64(dmg)}
								if stars == 2 {
									v.Leaks = 1
								}
								keys = append(keys, rankOf(&v))
							}
						}
					}
				}
			}
		}
	}
	// Cache pair results to check every triple without repeating comparisons.
	better := make([][]bool, len(keys))
	for i, a := range keys {
		better[i] = make([]bool, len(keys))
		for j, b := range keys {
			better[i][j] = a.better(b)
		}
	}
	for i, a := range keys {
		if better[i][i] {
			t.Fatalf("reflexive: %+v", a)
		}
		for j, b := range keys {
			if better[i][j] && better[j][i] {
				t.Fatalf("symmetric: %+v %+v", a, b)
			}
			for k, c := range keys {
				if better[i][j] && better[j][k] && !better[i][k] {
					t.Fatalf("intransitive: %+v %+v %+v", a, b, c)
				}
				if !better[i][j] && !better[j][i] && !better[j][k] && !better[k][j] && (better[i][k] || better[k][i]) {
					t.Fatalf("intransitive ties: %+v %+v %+v", a, b, c)
				}
			}
		}
	}
}

func TestRankIgnoresStaticObjects(t *testing.T) {
	v := Verdict{TimedOut: true, Life: 1, Remnants: [][2]any{{"static", true}, {"static", true}}}
	zero := rankOf(&v)
	v.Remnants = [][2]any{{"enemy", false}}
	v.Kills = 100
	if !zero.better(rankOf(&v)) {
		t.Fatal("static objects outweighed a clearable enemy")
	}
}

func TestPlanFromStatePreservesTimedReturns(t *testing.T) {
	first, back := 5.0, 50.0
	base := &core.PlayPlan{
		Deploys: []core.DeployOrder{
			{Operator: "fast", Skill: 2, Time: &first},
			{Operator: "fast", Skill: 2, Time: &back, Position: [2]int{2, 0}, Direction: "Up"},
		},
		Retreats: []core.RetreatOrder{{Operator: "fast", Time: 15}},
		Skills: []core.SkillOrder{
			{Operator: "fast", Slot: 1, Time: 10},
			{Operator: "fast", Slot: 2, Time: 10},
			{Operator: "fast", Slot: 2, Time: 10},
			{Operator: "fast", Slot: 2, Time: 30},
			{Operator: "fast", Slot: 2, Time: 55},
		},
	}
	next := []CandidateRow{{Operator: "fast", Skill: 2}, {Operator: "ally", Position: [2]int{1, 0}}}
	p := planFromStatePreservingTactics("test", next, base, nil)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Deploys) != 3 || p.Deploys[0].Time == nil || *p.Deploys[0].Time != 5 || p.Deploys[2].Time == nil || *p.Deploys[2].Time != 50 || p.Deploys[2].Position != [2]int{2, 0} || p.Deploys[2].Direction != "Up" || len(p.Retreats) != 1 {
		t.Fatalf("timed return lost: %+v", p)
	}
	if len(p.Skills) != 2 || p.Skills[0].Slot != 2 || p.Skills[0].Time != 10 || p.Skills[1].Time != 55 || p.Deploys[0].AutoSkill || p.Deploys[2].AutoSkill {
		t.Fatalf("invalid skill timeline: %+v", p)
	}
	uses := BuildSkillUses(p)
	if len(uses) != 2 || uses[0].Cell != p.Deploys[0].Position || uses[1].Cell != p.Deploys[2].Position {
		t.Fatalf("manual skills targeted wrong cells: %v", uses)
	}
	next[0].Skill = 3
	p = planFromStatePreservingTactics("test", next, base, nil)
	if len(p.Skills) != 0 || !p.Deploys[0].AutoSkill || !p.Deploys[2].AutoSkill || p.Deploys[2].Skill != 3 {
		t.Fatalf("stale skills: %+v", p)
	}
	p = planFromStatePreservingTactics("test", next[1:], base, nil)
	if len(p.Deploys) != 1 || len(p.Retreats)+len(p.Skills) != 0 {
		t.Fatalf("removed operator retained: %+v", p)
	}
}

func TestBenchSwapVacatedCell(t *testing.T) {
	seed := scoredState{state: []CandidateRow{{Operator: "weak"}, {Operator: "ally", Position: [2]int{1, 0}}},
		v: &Verdict{OperatorDeaths: 2, Events: []Event{{Kind: "deploy", Who: "weak"}, {Kind: "death", Who: "weak", T: 8}, {Kind: "death", Who: "ally", T: 20}}}}
	pool := &allyCoveragePool{entries: []allyCoverageEntry{
		{isMedic: true, cand: CandidateRow{Operator: "medic", Position: [2]int{3, 0}}, coverSet: map[[2]int]bool{{0, 0}: true}, allyTiles: 10},
		{isMedic: true, cand: CandidateRow{Operator: "medic", Position: [2]int{4, 0}}, coverSet: map[[2]int]bool{{1, 0}: true}},
	}}
	cands := buildOpAndSkillSwapCandidates(&Stage{LevelID: "test"}, seed, []CandidateRow{{Operator: "tank"}}, nil, nil, pool, nil, nil, 10)
	tank, medic := false, false
	for _, tc := range cands {
		c := tc.state[0]
		switch c.Operator {
		case "tank":
			tank = c.Position == [2]int{0, 0}
		case "medic":
			medic = c.Position == [2]int{4, 0}
		}
	}
	if !tank || !medic {
		t.Fatalf("vacated tank=%v, medic covers remaining ally=%v", tank, medic)
	}
}

func TestLNSSlowRoundQuotasAndBounds(t *testing.T) {
	st := &Stage{LevelID: "test"}
	state := []CandidateRow{{Operator: "fast", Skill: 1}, {Operator: "b", Skill: 2, Position: [2]int{1, 0}}, {Operator: "c", Skill: 3, Position: [2]int{2, 0}}, {Operator: "d", Skill: 1, Position: [2]int{3, 0}}}
	v := &Verdict{TimedOut: true, Life: 1, Remnants: [][2]any{{"enemy", false}}, Leaks: 1, LeakEvents: [][3]any{{100.0, "enemy", 1}}, OperatorDeaths: 1,
		Events: []Event{{Kind: "deploy", Who: "fast"}, {Kind: "deploy", Who: "b"}, {Kind: "deploy", Who: "c"}, {Kind: "deploy", Who: "d"}, {Kind: "death", Who: "d", T: 10}}}
	seed := scoredState{state: state, v: v, key: rankOf(v)}
	drop := CandidateRow{Operator: "fast", Skill: 1, Position: [2]int{4, 0}}
	idx := &leakRouteIndex{byName: map[string][]leakEnemyRoute{"enemy": {{arriveTime: 100, cellDwell: map[[2]int]float64{drop.Position: 1}}}}, entries: []opLeakCoverEntry{{cand: drop, isMelee: true}}}
	base := []CandidateRow{drop, {Operator: "b", Skill: 2, Position: [2]int{5, 0}}}
	for i := 0; i < 20; i++ {
		base = append(base, CandidateRow{Operator: string(rune('A' + i)), Skill: 1, Position: [2]int{6 + i, 0}})
	}
	for _, maxOps := range []int{4, 5} {
		pool := lnsBatch{limit: 22, minOps: 4, maxOps: maxOps, seen: map[string]bool{}}
		repeat := buildRemnantFinisherCandidates(st, seed, base, nil, nil, 1)[0]
		pool.seen[planCacheSignature(repeat.plan)] = true
		pool.addSeed(st, seed, base, nil, nil, nil, nil, idx, map[string]float64{"fast": 18}, nil, true)
		found := map[string]int{}
		for _, tc := range pool.items {
			if len(tc.state) < 4 || len(tc.state) > maxOps {
				t.Fatalf("out of bounds: %s", tc.label)
			}
			if len(tc.state) == 5 {
				found["finisher"]++
			}
			for _, prefix := range []string{"1-opt", "双核齐射", "空降拦截"} {
				if strings.HasPrefix(tc.label, prefix) {
					found[prefix]++
				}
			}
		}
		if found["finisher"] != 3*(maxOps-4) || found["1-opt"] == 0 || found["双核齐射"] == 0 || found["空降拦截"] == 0 {
			t.Fatalf("maxOps=%d quotas=%v", maxOps, found)
		}
	}
}

func TestSelectDiverseBeamMedicPressure(t *testing.T) {
	roles := map[string]opRoleInfo{"medic": {Profession: "MEDIC"}, "tank": {IsSupport: true}}
	for _, tc := range []struct {
		depth    int
		deployed bool
		elapsed  float64
		want     string
	}{
		{2, true, 90, "other"}, {3, false, 90, "other"}, {3, true, 70, "medic"}, {3, true, 60, "other"},
	} {
		makeState := func(name string, deaths int, elapsed float64) scoredState {
			state := []CandidateRow{{Operator: name}, {Operator: "tank"}, {Operator: "third"}}
			v := &Verdict{OperatorDeaths: deaths, Elapsed: elapsed, Events: []Event{{Kind: "deploy", Who: "tank"}}}
			if name == "medic" && tc.deployed {
				v.Events = append(v.Events, Event{Kind: "deploy", Who: name})
			}
			return scoredState{state: state[:tc.depth], v: v}
		}
		uniq := []scoredState{makeState("a", 3, 100), makeState("b", 3, 100), makeState("c", 3, 100), makeState("d", 3, 100), makeState("reserve", 2, 100), makeState("other", 1, 99), makeState("medic", 1, tc.elapsed)}
		got := selectDiverseBeamV5WithOpener(uniq, 4, roles, nil, OpenerDPSBlitz)
		if name := got[2].state[0].Operator; name != tc.want {
			t.Fatalf("case %+v got %s", tc, name)
		}
	}
}

func TestExpandDepthStatesV5_LateLeakFrontInsertBeforeLateSlot(t *testing.T) {
	vg := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	highCost := CandidateRow{Operator: "圣聆初雪", Position: [2]int{8, 4}, Direction: "Right", Skill: 3}
	blocker := CandidateRow{Operator: "风笛", Position: [2]int{7, 2}, Direction: "Left", Skill: 3}

	idx := &leakRouteIndex{
		initialCost:      10,
		initialMaxCost:   20,
		costIncreaseTime: 1,
		byName: map[string][]leakEnemyRoute{
			"寻路密探长": {{
				enemyName:  "寻路密探长",
				arriveTime: 61.0,
				threat:     2.0,
				cellDwell:  map[[2]int]float64{{7, 2}: 4.0},
			}},
		},
		threatByName: map[string]float64{"寻路密探长": 2.0},
		entries: []opLeakCoverEntry{
			{cand: blocker, coverSet: map[[2]int]bool{{7, 2}: true}, isMelee: true, deployCost: 13},
		},
	}
	roles := map[string]opRoleInfo{
		"桃金娘":  {IsVanguard: true, IsFlagBearer: true, IsMelee: true, DeployCost: 10},
		"圣聆初雪": {Profession: "CASTER", DeployCost: 24},
		"风笛":   {Profession: "PIONEER", IsMelee: true, DeployCost: 13},
	}
	seed := scoredState{
		state: []CandidateRow{vg, highCost},
		v: &Verdict{
			Leaks:      1,
			LeakEvents: [][3]any{{61.0, "寻路密探长", 1}},
			Events: []Event{
				{T: 0.0, Kind: "deploy", Who: "桃金娘"},
				{T: 57.0, Kind: "deploy", Who: "圣聆初雪"},
			},
		},
	}
	states, _ := expandDepthStatesV5([]scoredState{seed}, nil, nil, roles, nil, nil, idx)
	foundFront := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "桃金娘" && st[1].Operator == "风笛" && st[2].Operator == "圣聆初雪" {
			foundFront = true
			break
		}
	}
	if !foundFront {
		t.Fatalf("expected late-leak interceptor 风笛 front-inserted before late slot 圣聆初雪, got %d states", len(states))
	}
}

func TestBuildOrderSwapCandidates_UnblocksHighCostHeadOfLine(t *testing.T) {
	st := &Stage{LevelID: "hard_12-04", Options: StageOptions{MaxCost: 20, InitialCost: 10, CostIncreaseTime: 1}}
	s1 := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	s2 := CandidateRow{Operator: "星熊", Position: [2]int{6, 1}, Direction: "Left", Skill: 2}
	s3 := CandidateRow{Operator: "乌啾", Position: [2]int{8, 2}, Direction: "Left", Skill: 2}
	roles := map[string]opRoleInfo{
		"桃金娘": {IsVanguard: true, DeployCost: 10},
		"星熊":  {Profession: "TANK", IsMelee: true, DeployCost: 23},
		"乌啾":  {Profession: "MEDIC", DeployCost: 18},
	}
	seed := scoredState{
		state: []CandidateRow{s1, s2, s3},
		v: &Verdict{
			Events: []Event{
				{T: 0.0, Kind: "deploy", Who: "桃金娘"},
				{T: 56.0, Kind: "deploy", Who: "星熊"},
			},
		},
	}
	cands := buildOrderSwapCandidates(st, seed, roles, nil, 12)
	found := false
	for _, c := range cands {
		if len(c.state) == 3 && c.state[0].Operator == "桃金娘" && c.state[1].Operator == "乌啾" && c.state[2].Operator == "星熊" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected head-of-line unblock moving 乌啾(18) ahead of 星熊(23), got %d candidates", len(cands))
	}
}

func TestSelectDiverseBeamV5_PreservesFewerLeaksBranchWhenAllCollapsed(t *testing.T) {
	roles := map[string]opRoleInfo{
		"a": {Profession: "CASTER"},
		"b": {Profession: "CASTER"},
		"c": {Profession: "CASTER"},
		"d": {Profession: "CASTER"},
		"e": {Profession: "GUARD", IsMelee: true},
	}
	makeState := func(op string, kills, leaks int, firstLeak float64) scoredState {
		v := &Verdict{
			Kills:      kills,
			Leaks:      leaks,
			Life:       0,
			Elapsed:    100,
			LeakEvents: [][3]any{{firstLeak, "enemy", 1}},
		}
		return scoredState{
			state: []CandidateRow{{Operator: op, Position: [2]int{1, 1}, Direction: "Left", Skill: 1}},
			v:     v,
			key:   rankOf(v),
		}
	}
	// All top 4 have 3 leaks (first leak 57s), while candidate "e" has 2 leaks (first leak 58s: < +6s) and lower kills.
	uniq := []scoredState{
		makeState("a", 70, 3, 57.0),
		makeState("b", 69, 3, 57.0),
		makeState("c", 68, 3, 57.0),
		makeState("d", 67, 3, 57.0),
		makeState("e", 55, 2, 58.0),
	}
	got := selectDiverseBeamV5WithOpener(uniq, 4, roles, nil, OpenerDPSBlitz)
	preserved := false
	for _, s := range got {
		if len(s.state) > 0 && s.state[0].Operator == "e" {
			preserved = true
			break
		}
	}
	if !preserved {
		t.Fatalf("expected fewer-leaks candidate e to be preserved in antiLeakSlot, got %+v", got)
	}
}

func TestBuildLeakInterceptAndMedicCandidates_CouplesBlockerAndCoveringMedic(t *testing.T) {
	st := &Stage{LevelID: "hard_12-04", Options: StageOptions{MaxCost: 20, InitialCost: 10, CostIncreaseTime: 1}}
	s1 := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	s2 := CandidateRow{Operator: "圣聆初雪", Position: [2]int{8, 4}, Direction: "Right", Skill: 3}
	blocker := CandidateRow{Operator: "怒潮凛冬", Position: [2]int{6, 1}, Direction: "Left", Skill: 2}
	medicCover := CandidateRow{Operator: "乌啾", Position: [2]int{8, 2}, Direction: "Left", Skill: 2}
	medicFar := CandidateRow{Operator: "闪灵", Position: [2]int{1, 5}, Direction: "Right", Skill: 2}

	roles := map[string]opRoleInfo{
		"桃金娘":  {IsVanguard: true, IsFlagBearer: true, IsMelee: true, DeployCost: 10},
		"圣聆初雪": {Profession: "CASTER", DeployCost: 24},
		"怒潮凛冬": {Profession: "GUARD", IsMelee: true, DeployCost: 20},
		"乌啾":   {Profession: "MEDIC", DeployCost: 18},
		"闪灵":   {Profession: "MEDIC", DeployCost: 20},
	}
	leakIdx := &leakRouteIndex{
		initialCost:      10,
		initialMaxCost:   20,
		costIncreaseTime: 1,
		byName: map[string][]leakEnemyRoute{
			"寻路密探长": {{
				enemyName:  "寻路密探长",
				arriveTime: 57.4,
				threat:     2.0,
				cellDwell:  map[[2]int]float64{{6, 1}: 5.0},
			}},
		},
		threatByName: map[string]float64{"寻路密探长": 2.0},
		entries: []opLeakCoverEntry{
			{cand: blocker, coverSet: map[[2]int]bool{{6, 1}: true}, isMelee: true, deployCost: 20},
		},
	}
	allyPool := &allyCoveragePool{
		entries: []allyCoverageEntry{
			{cand: medicCover, coverSet: map[[2]int]bool{{6, 1}: true, {8, 4}: true}, allyTiles: 12, isMedic: true},
			{cand: medicFar, coverSet: map[[2]int]bool{{2, 5}: true}, allyTiles: 10, isMedic: true},
		},
	}
	seed := scoredState{
		state: []CandidateRow{s1, s2},
		v: &Verdict{
			Leaks:      1,
			LeakEvents: [][3]any{{57.4, "寻路密探长", 1}},
			Events: []Event{
				{T: 0.0, Kind: "deploy", Who: "桃金娘"},
				{T: 55.0, Kind: "deploy", Who: "圣聆初雪"},
			},
		},
	}
	cands := buildLeakInterceptAndMedicCandidates(st, seed, roles, allyPool, leakIdx, nil, 6, 12)
	foundCoupled := false
	for _, c := range cands {
		if err := c.plan.Validate(); err != nil {
			t.Fatalf("invalid plan for %s: %v", c.label, err)
		}
		if len(c.state) == 4 && c.state[0].Operator == "桃金娘" && c.state[1].Operator == "怒潮凛冬" && c.state[2].Operator == "乌啾" && c.state[3].Operator == "圣聆初雪" {
			foundCoupled = true
			break
		}
	}
	if !foundCoupled {
		t.Fatalf("expected coupled blocker+covering medic candidate [桃金娘, 怒潮凛冬, 乌啾, 圣聆初雪], got %d candidates", len(cands))
	}
}

func TestExpandDepthStatesV5_FrontInsertsBeforeUndeployedTail(t *testing.T) {
	s1 := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	s2 := CandidateRow{Operator: "未落地高费", Position: [2]int{8, 4}, Direction: "Right", Skill: 3}
	lowCand := CandidateRow{Operator: "歌蕾蒂娅", Position: [2]int{6, 1}, Direction: "Left", Skill: 2}
	roles := map[string]opRoleInfo{
		"桃金娘":   {IsVanguard: true, IsFlagBearer: true, DeployCost: 10},
		"未落地高费": {Profession: "CASTER", DeployCost: 30},
		"歌蕾蒂娅":  {Profession: "SPECIAL", IsMelee: true, DeployCost: 16},
	}
	seed := scoredState{
		state: []CandidateRow{s1, s2},
		v: &Verdict{
			Leaks: 1,
			Events: []Event{
				{T: 0.0, Kind: "deploy", Who: "桃金娘"},
			},
		},
	}
	idx := &leakRouteIndex{initialMaxCost: 20}
	states, _ := expandDepthStatesV5([]scoredState{seed}, []CandidateRow{lowCand}, nil, roles, nil, nil, idx)
	found := false
	for _, st := range states {
		if len(st) == 3 && st[0].Operator == "桃金娘" && st[1].Operator == "歌蕾蒂娅" && st[2].Operator == "未落地高费" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected low-cost candidate front-inserted before undeployed tail, got %d states", len(states))
	}
}

func TestBuildLeakIntercept_FullRosterSwapFrontInsert(t *testing.T) {
	st := &Stage{LevelID: "test_full_swap", Options: StageOptions{MaxLifePoint: 3}}
	vg := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	earlyDead := CandidateRow{Operator: "早死位", Position: [2]int{3, 4}, Direction: "Left", Skill: 2}
	lateOp := CandidateRow{Operator: "晚落地", Position: [2]int{8, 4}, Direction: "Right", Skill: 3}
	blocker := CandidateRow{Operator: "风笛", Position: [2]int{3, 3}, Direction: "Left", Skill: 2}
	roles := map[string]opRoleInfo{
		"桃金娘": {IsVanguard: true, IsFlagBearer: true, DeployCost: 10},
		"早死位": {Profession: "MEDIC", DeployCost: 19},
		"晚落地": {Profession: "CASTER", DeployCost: 24},
		"风笛":  {Profession: "PIONEER", IsMelee: true, DeployCost: 13},
	}
	idx := &leakRouteIndex{
		initialCost:      10,
		initialMaxCost:   20,
		costIncreaseTime: 1,
		byName: map[string][]leakEnemyRoute{
			"寻路密探长": {{
				enemyName:  "寻路密探长",
				arriveTime: 57.0,
				threat:     2.0,
				cellDwell:  map[[2]int]float64{{3, 3}: 4.0},
			}},
		},
		threatByName: map[string]float64{"寻路密探长": 2.0},
		entries: []opLeakCoverEntry{
			{cand: blocker, coverSet: map[[2]int]bool{{3, 3}: true}, isMelee: true, deployCost: 13},
		},
	}
	seed := scoredState{
		state: []CandidateRow{vg, earlyDead, lateOp},
		v: &Verdict{
			Life:       2,
			Leaks:      1,
			LeakEvents: [][3]any{{57.0, "寻路密探长", 1}},
			Events: []Event{
				{T: 0.0, Kind: "deploy", Who: "桃金娘"},
				{T: 12.0, Kind: "deploy", Who: "早死位"},
				{T: 30.0, Kind: "death", Who: "早死位"},
				{T: 58.0, Kind: "deploy", Who: "晚落地"},
			},
		},
	}
	cands := buildLeakInterceptAndMedicCandidates(st, seed, roles, nil, idx, nil, 3, 8)
	found := false
	for _, c := range cands {
		if len(c.state) == 3 && c.state[0].Operator == "桃金娘" && c.state[1].Operator == "风笛" && c.state[2].Operator == "晚落地" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected full-roster swap-and-front-insert replacing earlyDead with 风笛, got %d candidates", len(cands))
	}
}

func TestBuildLeakRouteFastDrop_BenchFastRedeploy(t *testing.T) {
	st := &Stage{LevelID: "test_bench_drop", Options: StageOptions{MaxLifePoint: 3}}
	vg := CandidateRow{Operator: "桃金娘", Position: [2]int{1, 1}, Direction: "Left", Skill: 1}
	yato := CandidateRow{Operator: "麒麟R夜刀", Position: [2]int{3, 3}, Direction: "Left", Skill: 2}
	roles := map[string]opRoleInfo{
		"桃金娘":   {IsVanguard: true, IsFlagBearer: true, DeployCost: 10},
		"麒麟R夜刀": {Profession: "SPECIAL", IsMelee: true, DeployCost: 10},
	}
	idx := &leakRouteIndex{
		initialCost:      10,
		initialMaxCost:   20,
		costIncreaseTime: 1,
		byName: map[string][]leakEnemyRoute{
			"寻路密探长": {{
				enemyName:  "寻路密探长",
				arriveTime: 57.0,
				threat:     2.0,
				cellDwell:  map[[2]int]float64{{3, 3}: 4.0},
			}},
		},
		threatByName: map[string]float64{"寻路密探长": 2.0},
		entries: []opLeakCoverEntry{
			{cand: yato, coverSet: map[[2]int]bool{{3, 3}: true}, isMelee: true, deployCost: 10},
		},
	}
	seed := scoredState{
		state: []CandidateRow{vg},
		v: &Verdict{
			Life:       2,
			Leaks:      1,
			LeakEvents: [][3]any{{57.0, "寻路密探长", 1}},
			Events:     []Event{{T: 0.0, Kind: "deploy", Who: "桃金娘"}},
		},
	}
	cands := buildLeakRouteFastDropCandidates(st, seed, roles, idx, map[string]float64{"桃金娘": 70, "麒麟R夜刀": 18}, nil, 4, 8)
	found := false
	for _, c := range cands {
		for _, d := range c.plan.Deploys {
			if d.Operator == "麒麟R夜刀" && d.Time != nil && *d.Time > 35.0 && *d.Time < 55.0 {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("expected timed bench fast-redeploy drop for 麒麟R夜刀, got %d candidates", len(cands))
	}
}

func TestDoubleVanguardDistinctBlocker(t *testing.T) {
	roles := map[string]opRoleInfo{
		"flag":   {IsFlagBearer: true, IsVanguard: true},
		"carry":  {IsMelee: true, Block: 2, DeployCost: 24},
		"combat": {IsVanguard: true, DeployCost: 15},
		"cheap":  {IsVanguard: true, DeployCost: 12},
		"guard":  {IsMelee: true, Block: 1, DeployCost: 16},
	}
	mk := func(first, second string, y int) scoredState {
		return scoredState{state: []CandidateRow{{Operator: first, Position: [2]int{0, y}}, {Operator: second, Position: [2]int{1, y}}}, v: &Verdict{Life: 1}}
	}
	for _, blocker := range []string{"combat", "guard"} {
		uniq := []scoredState{mk("flag", "carry", 0), mk("cheap", "carry", 1), mk("flag", "carry", 2), mk("flag", "carry", 3), mk("flag", blocker, 4)}
		uniq[3].v.Won = true
		got := selectDiverseBeamV5WithOpener(uniq, 4, roles, nil, OpenerDoubleVanguard)
		if got[0].v != uniq[0].v || got[2].v != uniq[4].v || got[3].v != uniq[3].v {
			t.Fatalf("failed to protect leader, %s and three-star branch: %+v", blocker, got)
		}
	}
	uniq := []scoredState{mk("combat", "carry", 0), mk("combat", "carry", 1), mk("combat", "carry", 2), mk("combat", "carry", 3), mk("flag", "carry", 4), mk("flag", "guard", 5)}
	got := selectDiverseBeamV5WithOpener(uniq, 4, roles, nil, OpenerDoubleVanguard)
	if got[3].v != uniq[4].v || got[2].v != uniq[5].v {
		t.Fatal("dual opener displaced the reserved DP opener")
	}
}

func TestRejectedDeployRepairs(t *testing.T) {
	st := &Stage{LevelID: "test"}
	row := func(op string, x int) CandidateRow {
		return CandidateRow{Operator: op, Position: [2]int{x, 0}, Direction: "Right"}
	}
	state := []CandidateRow{row("lead", 0), row("carry", 1), row("blocked", 2)}
	p := planFromState(st.LevelID, state, nil)
	sd := scoredState{state: state, plan: &p, v: &Verdict{DeployRejected: [][3]any{{30.0, "blocked", "封印的地面(2,0)"}}}}
	roles := map[string]opRoleInfo{"lead": {IsVanguard: true}}
	base := []CandidateRow{state[2], row("blocked", 1), row("blocked", 3)}
	fallback := []CandidateRow{row("blocked", 3), row("blocked", 4)}
	ally := &allyCoveragePool{entries: []allyCoverageEntry{{cand: row("blocked", 5)}}}
	got := buildRejectedDeployRepairCandidates(st, sd, base, fallback, ally, roles, nil)
	moves := map[int]bool{}
	promoted := false
	for _, c := range got {
		d := c.plan.Deploys
		if d[1].Operator == "blocked" && d[0].Operator == "lead" && d[2].Operator == "carry" {
			promoted = true
		} else if d[2].Operator == "blocked" && d[2].Position != state[2].Position {
			moves[d[2].Position[0]] = true
		} else {
			t.Fatalf("unexpected same-cell retry: %+v", d)
		}
	}
	if len(got) != 4 || !promoted || !moves[3] || !moves[4] || !moves[5] {
		t.Fatalf("promoted=%v moves=%v count=%d", promoted, moves, len(got))
	}
	sd.v.DeployRejected[0][2] = "源石封印(20s)"
	for _, c := range buildRejectedDeployRepairCandidates(st, sd, nil, nil, nil, roles, nil) {
		d := c.plan.Deploys[2]
		if d.Operator == "blocked" && d.Position == state[2].Position && d.Time != nil && *d.Time == 51 {
			return
		}
	}
	t.Fatal("missing delayed retry for temporary card seal")
}

func TestBuildOneOptRejectedBeforeRapidDeath(t *testing.T) {
	state := []CandidateRow{{Operator: "fragile"}, {Operator: "blocked", Position: [2]int{1, 0}, Direction: "Left"}}
	sd := scoredState{state: state, v: &Verdict{
		DeployRejected: [][3]any{{8.0, "blocked", "占用"}},
		Events:         []Event{{Kind: "deploy", Who: "fragile", T: 1}, {Kind: "death", Who: "fragile", T: 4}},
	}}
	base := []CandidateRow{{Operator: "fragile", Position: [2]int{2, 0}}, {Operator: "blocked", Position: [2]int{1, 0}, Direction: "Right"}, {Operator: "blocked", Position: [2]int{3, 0}}}
	got := buildOneOptLNSCandidates(&Stage{}, sd, base, nil, nil, nil, nil, nil, nil, 1)
	if len(got) != 1 || got[0].state[1].Position != base[2].Position {
		t.Fatalf("expected first move to relocate rejected operator: %+v", got)
	}
}

func TestDoubleVanguardTopThree(t *testing.T) {
	roles := map[string]opRoleInfo{"cheap": {IsVanguard: true, DeployCost: 12}, "flag": {IsFlagBearer: true}, "costly": {IsVanguard: true, DeployCost: 13}}
	mk := func(first, third, last string) scoredState {
		return scoredState{v: &Verdict{Life: 1}, state: []CandidateRow{{Operator: first}, {Operator: "middle"}, {Operator: third}, {Operator: last}}}
	}
	for _, op := range []string{"cheap", "flag"} {
		uniq := []scoredState{mk("costly", "other", op), mk("other", "costly", op), mk("other", op, "costly")}
		got := selectDiverseBeamV5WithOpener(uniq, 2, roles, nil, OpenerDoubleVanguard)
		if len(got) != 2 || got[1].v != uniq[2].v {
			t.Fatalf("missing %s in third slot", op)
		}
	}
}

func TestDoubleVanguardPreservesAntiLeakSlot(t *testing.T) {
	roles := map[string]opRoleInfo{
		"flag":   {IsVanguard: true, IsFlagBearer: true, DeployCost: 8},
		"combat": {IsVanguard: true, DeployCost: 15},
		"dps":    {Profession: "CASTER", DeployCost: 20},
	}
	mk := func(ops []string, rowY int, leaks int, firstLeak float64, elapsed float64) scoredState {
		rows := make([]CandidateRow, len(ops))
		for i, op := range ops {
			rows[i] = CandidateRow{Operator: op, Position: [2]int{i, rowY}, Direction: "Right"}
		}
		v := &Verdict{Life: 0, Leaks: leaks, Elapsed: elapsed}
		if leaks > 0 {
			v.LeakEvents = [][3]any{{firstLeak, "e", 1}}
		}
		return scoredState{v: v, state: rows}
	}
	antiLeak := mk([]string{"combat", "dps", "dps"}, 1, 1, 65.0, 90.0)
	dpOpener := mk([]string{"flag", "dps", "dps"}, 2, 3, 18.0, 60.0)
	uniq := []scoredState{
		mk([]string{"combat", "dps", "dps"}, 0, 3, 40.0, 65.0),
		mk([]string{"dps", "combat", "dps"}, 0, 3, 38.0, 64.0),
		mk([]string{"dps", "dps", "combat"}, 0, 3, 36.0, 63.0),
		mk([]string{"dps", "dps", "dps"}, 0, 3, 35.0, 62.0),
		antiLeak,
		dpOpener,
	}
	got := selectDiverseBeamV5WithOpener(uniq, 4, roles, nil, OpenerDoubleVanguard)
	foundAntiLeak := false
	for _, s := range got {
		if s.v == antiLeak.v {
			foundAntiLeak = true
		}
	}
	if !foundAntiLeak {
		t.Fatalf("expected OpenerDoubleVanguard to preserve anti-leak diversity slot")
	}
}
