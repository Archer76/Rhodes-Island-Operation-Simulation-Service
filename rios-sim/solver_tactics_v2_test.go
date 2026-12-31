package main

import (
	"testing"

	"rios-sim/core"
)

func TestCoordinatedBurstAndHealSkills(t *testing.T) {
	st := &Stage{LevelID: "hard_14-04"}
	roles := map[string]opRoleInfo{
		"望":    {Profession: "CASTER", DeployCost: 22},
		"圣聆初雪": {Profession: "CASTER", DeployCost: 24},
		"调香师":  {Profession: "MEDIC", IsSupport: true, DeployCost: 16},
	}
	seedV := &Verdict{
		Leaks:          1,
		OperatorDeaths: 1,
		LeakEvents:     [][3]any{{80.0, "爱国者", 1}},
		Events: []Event{
			{T: 5.0, Kind: "deploy", Who: "望"},
			{T: 15.0, Kind: "deploy", Who: "圣聆初雪"},
			{T: 25.0, Kind: "deploy", Who: "调香师"},
			{T: 50.0, Kind: "death", Who: "圣聆初雪"},
		},
	}
	seed := scoredState{
		key: rankOf(seedV),
		state: []CandidateRow{
			{Operator: "望", Position: [2]int{8, 6}, Direction: "Left", Skill: 3, Dwell: 20},
			{Operator: "圣聆初雪", Position: [2]int{5, 3}, Direction: "Right", Skill: 3, Dwell: 18},
			{Operator: "调香师", Position: [2]int{6, 3}, Direction: "Left", Skill: 2, Dwell: 5},
		},
		v: seedV,
	}

	cands := buildCoordinatedBurstAndHealSkillCandidates(st, seed, roles, nil, 6)
	hasDualBurst := false
	hasHealSave := false
	for _, tc := range cands {
		if len(tc.plan.Skills) == 2 && tc.plan.Skills[0].Time == tc.plan.Skills[1].Time {
			hasDualBurst = true
		}
		if len(tc.plan.Skills) == 1 && tc.plan.Skills[0].Operator == "调香师" && tc.plan.Skills[0].Time < 50.0 {
			hasHealSave = true
		}
	}
	if !hasDualBurst {
		t.Fatalf("expected coordinated dual-core burst skill candidate before leak @80s")
	}
	if !hasHealSave {
		t.Fatalf("expected medic save skill candidate before death @50s")
	}
}

func TestCrisisRetreatSaveCandidates(t *testing.T) {
	st := &Stage{LevelID: "hard_08-04"}
	st.Map = StageMap{Width: 7, Height: 4, Tiles: make([][]Tile, 4)}
	st.Map.Tiles[3] = make([]Tile, 7)
	for _, x := range []int{0, 5, 6} {
		st.Map.Tiles[3][x].Buildable = "MELEE"
	}
	st.Map.Tiles[3][4].Buildable = "RANGED"
	roles := map[string]opRoleInfo{
		"星熊": {Profession: "TANK", IsMelee: true, DeployCost: 23},
	}
	seedV := &Verdict{
		OperatorDeaths: 1,
		Events: []Event{
			{T: 10.0, Kind: "deploy", Who: "星熊"},
			{T: 42.0, Kind: "death", Who: "星熊（承受 3500 伤害）"},
		},
	}
	seed := scoredState{
		key:   rankOf(seedV),
		state: []CandidateRow{{Operator: "星熊", Position: [2]int{5, 3}, Direction: "Left", Skill: 2}},
		v:     seedV,
	}
	cands := buildCrisisRetreatSaveCandidates(st, seed, roles, nil, map[string]float64{"星熊": 70}, nil, 4)
	if len(cands) == 0 {
		t.Fatalf("expected pre-death retreat save candidate")
	}
	p := cands[0].plan
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(p.Deploys) != 2 || p.Deploys[1].Position != [2]int{6, 3} {
		t.Fatalf("expected nearest unoccupied melee tile: %v", p.Deploys)
	}
	if len(p.Retreats) != 1 || p.Retreats[0].Time != 40.0 {
		t.Fatalf("expected retreat at 40.0s (2s before 42.0s death), got %+v", p.Retreats)
	}
	if len(p.Deploys) != 2 || p.Deploys[1].Time == nil || *p.Deploys[1].Time != 111.0 {
		t.Fatalf("expected redeploy at 111.0s (40+70+1), got %+v", p.Deploys)
	}
}

func TestBuildCrisisRetreatSkipsUnlandableBarrageRetreat(t *testing.T) {
	st := &Stage{
		LevelID: "test_barrage_retreat",
		Map:     StageMap{Width: 8, Height: 4, Tiles: make([][]Tile, 4)},
	}
	for y := 0; y < 4; y++ {
		st.Map.Tiles[y] = make([]Tile, 8)
		for x := 0; x < 8; x++ {
			st.Map.Tiles[y][x] = Tile{Buildable: "MELEE"}
		}
	}
	roles := map[string]opRoleInfo{
		"星熊": {Profession: "TANK", IsMelee: true, DeployCost: 23},
	}
	seedV := &Verdict{
		Elapsed:        415.0,
		OperatorDeaths: 1,
		CivilianLosses: []CivilianLoss{{Time: 415.0, Cell: [2]int{7, 1}}},
		Events: []Event{
			{T: 10.0, Kind: "deploy", Who: "星熊"},
			{T: 400.0, Kind: "main_reunion_bsnake_screen_start", Who: "boss"},
			{T: 402.0, Kind: "main_reunion_bsnake_screen_wave", Who: "boss"},
			{T: 410.0, Kind: "death", Who: "星熊（承受 3500 伤害）"},
		},
	}
	seed := scoredState{
		key:   rankOf(seedV),
		state: []CandidateRow{{Operator: "星熊", Position: [2]int{5, 1}, Direction: "Left", Skill: 2}},
		v:     seedV,
	}
	// Redeploy at 408+70+1=479 > Elapsed(415) must be skipped during failing barrage.
	if cands := buildCrisisRetreatSaveCandidates(st, seed, roles, nil, map[string]float64{"星熊": 70}, nil, 4); len(cands) != 0 {
		t.Fatalf("expected unlandable barrage retreat to be skipped, got %d", len(cands))
	}
	c := &seed.state[0]
	c.Position[1]++
	if len(buildCrisisRetreatSaveCandidates(st, seed, roles, nil, nil, nil, 4)) == 0 {
		t.Fatal("off-row non-medic should be free to retreat")
	}
	original := roles[c.Operator]
	roles[c.Operator] = opRoleInfo{Profession: "MEDIC", IsMelee: true}
	if len(buildCrisisRetreatSaveCandidates(st, seed, roles, nil, nil, nil, 4)) != 0 {
		t.Fatal("off-row medic should stay")
	}
	roles[c.Operator] = original
	c.Position[1]--
	// Earlier death whose redeploy (308+70+1=379 <= 415) can return before barrage end stays allowed.
	seedV.Events[3].T = 310.0
	if cands := buildCrisisRetreatSaveCandidates(st, seed, roles, nil, map[string]float64{"星熊": 70}, nil, 4); len(cands) == 0 {
		t.Fatalf("expected landable pre-barrage retreat to remain allowed")
	}
}

func TestFreeVanguardSlotsPrunesTimedRedeploy(t *testing.T) {
	state := []CandidateRow{{Operator: "vg"}, {Operator: "core", Position: [2]int{1, 0}}}
	p := planFromState("fixture", state, nil)
	at := 80.0
	redeploy := p.Deploys[0]
	redeploy.Time = &at
	p.Deploys = append(p.Deploys, redeploy)
	p.Retreats = []core.RetreatOrder{{Operator: "vg", Time: 8}, {Operator: "vg", Time: 95}}
	v := &Verdict{Events: []Event{{Kind: "deploy", Who: "vg", T: 2}, {Kind: "retreat", Who: "vg", T: 8}, {Kind: "deploy", Who: "vg", T: at}, {Kind: "retreat", Who: "vg", T: 95}}}
	sd := scoredState{state: state, plan: &p, v: v}
	roles := map[string]opRoleInfo{"vg": {IsVanguard: true}}
	got := freeVanguardSlots(sd, roles, "core", 90)
	if len(got) != 2 {
		t.Fatalf("expected pruning and retreat, got %d", len(got))
	}
	clean := got[0].plan
	if clean.Validate() != nil || len(clean.Deploys) != 2 || clean.Deploys[0].Time != nil || clean.Deploys[1].Operator != "core" || len(clean.Retreats) != 1 || clean.Retreats[0].Time != 8 {
		t.Fatalf("bad prune %+v", clean)
	}
	if len(p.Deploys) != 3 || len(p.Retreats) != 2 || len(freeVanguardSlots(sd, roles, "core", 96)) != 0 {
		t.Fatal("mutated plan or pruned exited vanguard")
	}
}

func TestBuildLeakRouteFastDropAutoQueueInsert(t *testing.T) {
	st := &Stage{LevelID: "fixture"}
	cell := [2]int{2, 1}
	drop := CandidateRow{Operator: "fast", Position: cell, Direction: "Left", Skill: 1}
	idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: drop, isMelee: true}}}
	state := []CandidateRow{
		{Operator: "carry", Position: [2]int{0, 1}},
		{Operator: "later", Position: cell},
		{Operator: "fast", Position: [2]int{1, 1}, Skill: 2, Mastery: 3, SkillLevel: 7},
	}
	p := planFromState(st.LevelID, state, nil)
	at := 30.0
	p.Deploys[2].Time = &at
	p.Retreats = []core.RetreatOrder{{Operator: "fast", Time: 40}, {Operator: "carry", Time: 50}}
	redeploy := p.Deploys[0]
	back := 125.0
	redeploy.Time = &back
	p.Deploys = append(p.Deploys, redeploy)
	v := &Verdict{Leaks: 1, LeakEvents: [][3]any{{18.0, "runner", 1}},
		LeakPaths: []LeakPathRecord{{Name: "runner", Time: 18, Cells: [][2]int{cell}, Visits: []routeVisit{{Cell: cell, At: 15}}}},
		Events:    []Event{{Kind: "deploy", Who: "carry", T: 14}, {Kind: "deploy", Who: "later", T: 25}, {Kind: "deploy", Who: "fast", T: 30}}}
	got := buildLeakRouteFastDropCandidates(st, scoredState{state: state, plan: &p, v: v}, map[string]opRoleInfo{"fast": {IsMelee: true}}, idx, map[string]float64{"fast": 18}, nil, 3, 2)
	if len(got) != 2 {
		t.Fatalf("expected timed and queued candidates, got %d", len(got))
	}
	q := got[1].plan
	if q.Validate() != nil || len(q.Deploys) != 4 || q.Deploys[0].Operator != "carry" || q.Deploys[2].Operator != "later" || q.Deploys[3].Time == nil || *q.Deploys[3].Time != back || got[1].state[1].Operator != "fast" {
		t.Fatalf("queue or timed return changed %+v", q)
	}
	d := q.Deploys[1]
	if d.Operator != "fast" || d.Time != nil || d.Position != cell || d.Direction != drop.Direction || d.Skill != 2 || d.Mastery != 3 || d.SkillLevel == nil || *d.SkillLevel != 7 {
		t.Fatalf("bad queued intercept %+v", d)
	}
	if len(q.Retreats) != 2 || q.Retreats[0] != p.Retreats[1] || q.Retreats[1].Operator != "fast" || q.Retreats[1].Time != 22.5 {
		t.Fatalf("unexpected retreats %+v", q.Retreats)
	}
}

func TestBuildLeakRouteFastDropTemporaryIntercept(t *testing.T) {
	for _, tc := range []struct {
		name          string
		bench, flying bool
		at            float64
	}{
		{"queued", false, false, 17.8}, {"bench", true, false, 17.8}, {"air", false, true, 17.8}, {"late", false, false, 41},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &Stage{LevelID: "fixture"}
			cell := [2]int{2, 1}
			drop := CandidateRow{Operator: "fast", Position: cell, Direction: "Left", Skill: 1}
			idx := &leakRouteIndex{entries: []opLeakCoverEntry{{cand: drop, isMelee: true}}}
			state := []CandidateRow{{Operator: "later", Position: cell, Direction: "Right", Skill: 1}}
			if !tc.bench {
				state = append(state, CandidateRow{Operator: "fast", Position: [2]int{1, 1}, Direction: "Right", Skill: 2})
			}
			v := &Verdict{Leaks: 1, LeakEvents: [][3]any{{tc.at, "runner", 1}}, LeakPaths: []LeakPathRecord{{Name: "runner", Time: tc.at, IsFlying: tc.flying, Cells: [][2]int{cell}, Visits: []routeVisit{{Cell: cell, At: 12}}}},
				Events:          []Event{{Kind: "deploy", Who: "later", T: 25}},
				CardSealWindows: []CardSealWindow{{Operator: "fast", Start: 12, End: 13}, {Operator: "fast", Start: 11, End: 12}}}
			if !tc.bench {
				v.Events = append(v.Events, Event{Kind: "deploy", Who: "fast", T: 30})
			}
			got := buildLeakRouteFastDropCandidates(st, scoredState{state: state, v: v}, map[string]opRoleInfo{"fast": {IsMelee: true}}, idx, map[string]float64{"fast": 18}, nil, 2, 1)
			if tc.flying || tc.at > 40 {
				if len(got) != 0 {
					t.Fatal("unexpected intercept")
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %d intercepts", len(got))
			}
			p := got[0].plan
			if err := p.Validate(); err != nil || len(p.Deploys) != 2 || len(p.Retreats) != 1 || len(got[0].state) != 2 {
				t.Fatalf("invalid plan %+v %v", p, err)
			}
			n := 0
			for _, d := range p.Deploys {
				if d.Operator != "fast" {
					continue
				}
				n++
				if d.Time == nil || *d.Time != 13.1 || *d.Time >= tc.at || d.Position != cell || (!tc.bench && d.Skill != 2) {
					t.Fatalf("bad drop %+v", d)
				}
				if r := p.Retreats[0]; r.Operator != d.Operator || r.Time != 21.1 {
					t.Fatalf("bad refund %+v", r)
				}
			}
			if n != 1 {
				t.Fatalf("got %d fast deployments", n)
			}
		})
	}
}
