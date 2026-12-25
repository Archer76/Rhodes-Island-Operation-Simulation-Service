package main

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func buildHeadb2Op(t *testing.T, elite, level, pot, slot, skillLevel int, mod string, modLevel int, pos [2]int, dir string) *operator {
	t.Helper()
	mastery := 0
	if skillLevel > 7 {
		mastery = skillLevel - 7
	}
	row := DeployRow{
		Operator:   "怒潮凛冬",
		Skill:      slot,
		SkillLevel: skillLevel,
		Mastery:    mastery,
		Position:   pos,
		Direction:  dir,
		Entry: LoadoutEntry{
			CharID:    headb2CharID,
			Elite:     elite,
			Level:     level,
			Potential: pot,
		},
	}
	if mod != "" {
		row.Entry.Module = &mod
		row.Entry.ModuleLevel = &modLevel
	}
	out, err := buildOperatorOut(row, map[string]int{}, "")
	if err != nil {
		t.Fatalf("buildOperatorOut failed: %v", err)
	}
	if len(out.Placeholders) > 0 {
		t.Fatalf("unexpected placeholders: %+v", out.Placeholders)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal OperatorOut: %v", err)
	}
	op := &operator{}
	if err := json.Unmarshal(raw, &op.spec); err != nil {
		t.Fatalf("unmarshal OperatorSpec: %v", err)
	}
	if gaps := (headb2Handler{}).RemainingGaps(op.spec, 0); len(gaps) > 0 {
		t.Fatalf("unexpected RemainingGaps: %+v", gaps)
	}
	op.hp = op.spec.MaxHP
	op.cell = [2]float64{float64(pos[0]), float64(pos[1])}
	if err := (headb2Handler{}).OnDeploy(op, nil, 0, nil); err != nil {
		t.Fatalf("OnDeploy failed: %v", err)
	}
	return op
}

func newHeadb2TestEnemy(name string, hp, def float64, pos [2]float64, flying bool) *enemy {
	return &enemy{
		spec: SpawnSpec{
			Name:     name,
			HP:       hp,
			DEF:      def,
			IsFlying: flying,
		},
		hp:        hp,
		position:  pos,
		deathTime: -1,
		rebornAt:  -1,
	}
}

func headb2Near(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-5 {
		t.Fatalf("got %.6f, want %.6f (diff %.6f)", got, want, math.Abs(got-want))
	}
}

func TestHeadb2Audit(t *testing.T) {
	// E0 (S1 only, no talents, no module)
	e0 := buildHeadb2Op(t, 0, 50, 1, 1, 7, "", 0, [2]int{2, 3}, "Right")
	r0, _ := getOperatorState[headb2Runtime](e0)
	if r0.splashDmgScale != 1.0 || r0.highlandScale != 0 || r0.highlandSluggish != 0 {
		t.Fatalf("unexpected E0 runtime: %+v", r0)
	}

	// E1 (S1/S2, T1 without sluggish, no T2)
	e1 := buildHeadb2Op(t, 1, 80, 5, 2, 7, "", 0, [2]int{2, 3}, "Right")
	r1, _ := getOperatorState[headb2Runtime](e1)
	if r1.splashDmgScale != 1.24 || r1.highlandScale != 0.27 || r1.highlandSluggish != 0 || r1.t2Atk != 0 {
		t.Fatalf("unexpected E1 Pot5 runtime: %+v", r1)
	}

	// E2: all S1/S2/S3 x Lv1..10 x Module 0..3
	wantDmgScale := []float64{1.24, 1.24, 1.32, 1.40}
	for slot := 1; slot <= 3; slot++ {
		for lv := 1; lv <= 10; lv++ {
			for m := 0; m <= 3; m++ {
				mod := ""
				if m > 0 {
					mod = headb2Module
				}
				o := buildHeadb2Op(t, 2, 90, 5, slot, lv, mod, m, [2]int{2, 3}, "Right")
				r, _ := getOperatorState[headb2Runtime](o)
				if r.splashDmgScale != wantDmgScale[m] || r.highlandScale != 0.27 || r.highlandSluggish != 0.5 {
					t.Fatalf("slot=%d lv=%d mod=%d: unexpected T1 %+v", slot, lv, m, r)
				}
				if r.t2Atk != 0.18 || r.t2Def != 0.18 || r.t2ScaleBonus != 2.0 {
					t.Fatalf("slot=%d lv=%d mod=%d: unexpected T2 %+v", slot, lv, m, r)
				}
				if m > 0 && (r.modTraitScale != 1.15 || r.modTraitCnt != 3) {
					t.Fatalf("slot=%d lv=%d mod=%d: unexpected HAM-X trait %+v", slot, lv, m, r)
				}
				if m == 0 && (r.modTraitScale != 0 || r.modTraitCnt != 0) {
					t.Fatalf("slot=%d lv=%d mod=0: unexpected module trait %+v", slot, lv, r)
				}
			}
		}
	}

	// Negative control: invalid/missing source produces gap
	if gaps := (headb2Handler{}).RemainingGaps(OperatorSpec{Name: "怒潮凛冬", CharID: headb2CharID}, 0); len(gaps) == 0 {
		t.Fatal("expected gap for missing custom source")
	}
}

func TestHeadb2Production(t *testing.T) {
	for slot := 1; slot <= 3; slot++ {
		for level := 0; level <= 3; level++ {
			t.Run(fmt.Sprintf("S%d/module%d", slot, level), func(t *testing.T) {
				entry := map[string]any{
					"charId":     headb2CharID,
					"name":       "怒潮凛冬",
					"elite":      2,
					"level":      90,
					"potential":  1,
					"trust":      100,
					"skillLevel": 7,
					"mastery": map[string]int{
						"skchr_headb2_1": 3,
						"skchr_headb2_2": 3,
						"skchr_headb2_3": 3,
					},
				}
				entry["module"] = headb2Badge
				if level > 0 {
					entry["module"] = headb2Module
				}
				entry["moduleLevel"] = level
				data, _ := json.Marshal([]any{entry})
				roster, _ := json.Marshal(writeTempRoster(t, string(data)))

				plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":"怒潮凛冬","position":[2,3],"direction":"Right","time":20,"skill":%d,"auto_skill":true}]}`, slot)
				built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
					Plan:        json.RawMessage(plan),
					Roster:      roster,
					AllowSkills: true,
				})
				if err != nil {
					t.Fatalf("BuildSpecFull failed: %v", err)
				}
				raw, err := json.Marshal(built.Spec)
				if err != nil {
					t.Fatalf("marshal spec: %v", err)
				}
				var spec Spec
				if err := json.Unmarshal(raw, &spec); err != nil {
					t.Fatalf("unmarshal spec: %v", err)
				}
				if gaps := specMechanismGaps(&spec); len(gaps) > 0 {
					t.Fatalf("unexpected specMechanismGaps: %+v", gaps)
				}
				if len(spec.Operators) == 0 || len(spec.Operators[0].Placeholders) != 0 {
					t.Fatalf("unexpected operator placeholders: %+v", spec.Operators)
				}
				if len(spec.HighlandCells) == 0 {
					t.Fatalf("expected non-empty HighlandCells for E2 headb2")
				}
				v, err := runSim(&spec)
				if err != nil || v == nil {
					t.Fatalf("runSim failed: err=%v verdict=%v", err, v)
				}
				if v.DamageDealt <= 0 {
					t.Fatalf("expected positive DamageDealt, got %v", v.DamageDealt)
				}
				skillUsed := false
				for _, ev := range v.Events {
					if ev.Kind == "skill" && ev.Who == "怒潮凛冬" {
						skillUsed = true
						break
					}
				}
				if !skillUsed {
					t.Fatalf("expected skill activation event for 怒潮凛冬, events=%+v", v.Events)
				}
			})
		}
	}
}

func TestHeadb2TraitSplashAndHAMXModule(t *testing.T) {
	h := headb2Handler{}

	// 1. E2 without module: primary 100%, splash 50%*1.24 = 62%
	o0 := buildHeadb2Op(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	eMain := newHeadb2TestEnemy("main", 1e6, 0, [2]float64{3, 2}, false)
	eSide := newHeadb2TestEnemy("side", 1e6, 0, [2]float64{4, 2}, false)
	eFar := newHeadb2TestEnemy("far", 1e6, 0, [2]float64{6, 2}, false)
	v := &Verdict{}
	if !h.PerformAttack(o0, nil, []*enemy{eMain, eSide, eFar}, o0.atk(), 1.0, v) {
		t.Fatal("PerformAttack should return true")
	}
	base := o0.atk()
	headb2Near(t, 1e6-eMain.hp, base)
	headb2Near(t, 1e6-eSide.hp, base*0.5*1.24)
	headb2Near(t, 1e6-eFar.hp, 0)

	// 2. E2 + HAM-X Lv1: negative control with 2 enemies in splash (NO 1.15x)
	o1 := buildHeadb2Op(t, 2, 90, 1, 1, 10, headb2Module, 1, [2]int{2, 2}, "Right")
	m1 := newHeadb2TestEnemy("m1", 1e6, 0, [2]float64{3, 2}, false)
	s1 := newHeadb2TestEnemy("s1", 1e6, 0, [2]float64{4, 2}, false)
	h.PerformAttack(o1, nil, []*enemy{m1, s1}, o1.atk(), 1.0, &Verdict{})
	headb2Near(t, 1e6-m1.hp, o1.atk())
	headb2Near(t, 1e6-s1.hp, o1.atk()*0.5*1.24)

	// 3. E2 + HAM-X Lv3: 3 enemies in splash -> 1.15x ATK & 1.40x splash damage scale
	o3 := buildHeadb2Op(t, 2, 90, 1, 1, 10, headb2Module, 3, [2]int{2, 2}, "Right")
	m3 := newHeadb2TestEnemy("m3", 1e6, 0, [2]float64{3, 2}, false)
	s3a := newHeadb2TestEnemy("s3a", 1e6, 0, [2]float64{4, 2}, false)
	s3b := newHeadb2TestEnemy("s3b", 1e6, 0, [2]float64{3, 3}, false)
	h.PerformAttack(o3, nil, []*enemy{m3, s3a, s3b}, o3.atk(), 1.0, &Verdict{})
	boosted := o3.atk() * 1.15
	headb2Near(t, 1e6-m3.hp, boosted)
	headb2Near(t, 1e6-s3a.hp, boosted*0.5*1.40)
	headb2Near(t, 1e6-s3b.hp, boosted*0.5*1.40)
}

func TestHeadb2T1HighlandAndS2PassiveSP(t *testing.T) {
	h := headb2Handler{}
	spec := &Spec{
		HighlandCells: [][2]int{{3, 1}, {4, 1}}, // Both within 1.0 radius of (3,2)
	}

	// E2 S2: highland triggers shockwave (24% ATK) + 0.5s sluggish on ground enemies only,
	// and grants +1 SP per triggered highland tile while skill is inactive.
	o := buildHeadb2Op(t, 2, 90, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")
	o.sim = &simCtx{spec: spec}
	o.sp = 0

	// Ground enemy at (3,2) is adjacent to highland (3,1) -> hit by primary + 1 highland shockwave.
	// Ground enemy at (4,2) is adjacent to highland (4,1) -> hit by splash + 1 highland shockwave.
	// Flying enemy at (4,1) is on highland (4,1) -> hit by splash only (NOT highland shockwave, NOT sluggish!).
	eGroundMain := newHeadb2TestEnemy("gMain", 1e6, 0, [2]float64{3, 2}, false)
	eGroundSide := newHeadb2TestEnemy("gSide", 1e6, 0, [2]float64{4, 2}, false)
	eFly := newHeadb2TestEnemy("fly", 1e6, 0, [2]float64{4, 1}, true)

	h.PerformAttack(o, nil, []*enemy{eGroundMain, eGroundSide, eFly}, o.atk(), 1.0, &Verdict{})
	atk := o.atk()
	headb2Near(t, 1e6-eGroundMain.hp, atk+atk*0.24)
	headb2Near(t, 1e6-eGroundSide.hp, atk*0.5*1.24+atk*0.24)
	headb2Near(t, 1e6-eFly.hp, atk*0.5*1.24)
	headb2Near(t, eGroundMain.sluggishTimer, 0.5)
	headb2Near(t, eGroundSide.sluggishTimer, 0.5)
	headb2Near(t, eFly.sluggishTimer, 0)
	headb2Near(t, o.sp, 2.0) // 2 highland tiles triggered -> +2 SP

	// Negative control: while S2 is active, highland triggers do NOT grant SP
	o.skillActive = true
	o.sp = 0
	h.PerformAttack(o, nil, []*enemy{eGroundMain}, o.atk(), 2.0, &Verdict{})
	headb2Near(t, o.sp, 0)

	// Negative control: E1 T1 has highland damage but NO sluggish
	oE1 := buildHeadb2Op(t, 1, 80, 1, 1, 7, "", 0, [2]int{2, 2}, "Right")
	oE1.sim = &simCtx{spec: spec}
	eE1 := newHeadb2TestEnemy("e1", 1e6, 0, [2]float64{3, 2}, false)
	h.PerformAttack(oE1, nil, []*enemy{eE1}, oE1.atk(), 1.0, &Verdict{})
	headb2Near(t, 1e6-eE1.hp, oE1.atk()+oE1.atk()*0.24)
	headb2Near(t, eE1.sluggishTimer, 0)
}

func TestHeadb2T2FactionAura(t *testing.T) {
	// Pot 3 gives +18% ATK/DEF to all allies during skill, doubled (+36%) for Ursus Student Group.
	zima := buildHeadb2Op(t, 2, 90, 3, 1, 10, "", 0, [2]int{2, 2}, "Right")
	studentAlly := &operator{
		spec: OperatorSpec{Name: "古米", CharID: "char_196_sunbr", MaxHP: 2000, ATK: 500, DEF: 500},
		hp:   2000,
	}
	otherAlly := &operator{
		spec: OperatorSpec{Name: "银灰", CharID: "char_172_svrash", MaxHP: 2000, ATK: 1000, DEF: 400},
		hp:   2000,
	}
	ops := []*operator{zima, studentAlly, otherAlly}

	// Inactive: 0 aura
	teamAuraTick(ops)
	headb2Near(t, zima.auraAtkPct, 0)
	headb2Near(t, studentAlly.auraAtkPct, 0)
	headb2Near(t, otherAlly.auraAtkPct, 0)

	// Skill active: +36% for Zima & Gummy, +18% for SilverAsh
	zima.skillActive = true
	teamAuraTick(ops)
	headb2Near(t, zima.auraAtkPct, 0.36)
	headb2Near(t, zima.auraDefPct, 0.36)
	headb2Near(t, studentAlly.auraAtkPct, 0.36)
	headb2Near(t, studentAlly.auraDefPct, 0.36)
	headb2Near(t, otherAlly.auraAtkPct, 0.18)
	headb2Near(t, otherAlly.auraDefPct, 0.18)

	// Skill deactivated: reverts to 0
	zima.skillActive = false
	teamAuraTick(ops)
	headb2Near(t, studentAlly.auraAtkPct, 0)
	headb2Near(t, otherAlly.auraAtkPct, 0)
}

func TestHeadb2S1AndS2TwoStage(t *testing.T) {
	// S1 M3: +50% ATK, +50 ASPD (1.8 / 1.5 = 1.2s), 30s
	s1 := buildHeadb2Op(t, 2, 90, 1, 1, 10, "", 0, [2]int{2, 2}, "Right")
	headb2Near(t, s1.interval(), 1.8)
	s1.skillActive = true
	headb2Near(t, s1.atk(), s1.spec.ATK*1.5)
	headb2Near(t, s1.interval(), 1.2)

	// S2 M3: 1st use = 16s (+90% ATK, +60% DEF), 2nd use = infinite (+180% ATK, +120% DEF)
	s2 := buildHeadb2Op(t, 2, 90, 1, 2, 10, "", 0, [2]int{2, 2}, "Right")
	if s2.spec.Skill.Infinite || s2.spec.Skill.Duration != 16.0 {
		t.Fatalf("S2 initial SkillSpec should be 16s non-infinite, got infinite=%v dur=%v", s2.spec.Skill.Infinite, s2.spec.Skill.Duration)
	}
	s2.sp = s2.spec.Skill.SPCost
	activate(s2, 10.0, nil, nil, &Verdict{}, false)
	if math.IsInf(s2.skillTimer, 1) || s2.skillTimer != 16.0 {
		t.Fatalf("S2 1st activation should have 16s timer, got %v", s2.skillTimer)
	}
	headb2Near(t, s2.atk(), s2.spec.ATK*1.90)
	headb2Near(t, s2.defense(), s2.spec.DEF*1.60)

	deactivate(s2)
	s2.sp = s2.spec.Skill.SPCost
	activate(s2, 40.0, nil, nil, &Verdict{}, false)
	if !math.IsInf(s2.skillTimer, 1) {
		t.Fatalf("S2 2nd activation should be infinite, got %v", s2.skillTimer)
	}
	headb2Near(t, s2.atk(), s2.spec.ATK*2.80)
	headb2Near(t, s2.defense(), s2.spec.DEF*2.20)
}

func TestHeadb2S3FiveSlamsAndDiffusion(t *testing.T) {
	h := headb2Handler{}
	// Chain of 5 adjacent highland tiles along y=1: (4,1), (5,1), (6,1), (7,1), (8,1).
	// Zima at (2,2) facing Right -> S3 strike center is (3,2), radius 1.5 covers (4,1) (dx=1,dy=-1 -> closest dist sqrt(0.5^2+0.5^2)=0.707 <= 1.5),
	// does NOT cover (5,1) (dx=2,dy=-1 -> closest dist sqrt(1.5^2+0.5^2)=1.581 > 1.5).
	spec := &Spec{
		HighlandCells: [][2]int{{4, 1}, {5, 1}, {6, 1}, {7, 1}, {8, 1}},
	}
	o := buildHeadb2Op(t, 2, 90, 1, 3, 10, "", 0, [2]int{2, 2}, "Right")
	o.sim = &simCtx{spec: spec}
	ops := []*operator{o}

	// Main target directly in front at (3,2); splash-only target at (3,0) (dist 2 -> closest 1.5 <= 1.5).
	// Chain ground enemies above each diffused highland tile at (5,0), (6,0), (7,0), (8,0),
	// all strictly outside the 1.5-radius splash circle centered at (3,2).
	eMain := newHeadb2TestEnemy("main", 1e7, 0, [2]float64{3, 2}, false)
	eSplash := newHeadb2TestEnemy("splash", 1e7, 0, [2]float64{3, 0}, false)
	eHop1 := newHeadb2TestEnemy("hop1", 1e7, 0, [2]float64{5, 0}, false)
	eHop2 := newHeadb2TestEnemy("hop2", 1e7, 0, [2]float64{6, 0}, false)
	eHop3 := newHeadb2TestEnemy("hop3", 1e7, 0, [2]float64{7, 0}, false)
	eHop4 := newHeadb2TestEnemy("hop4", 1e7, 0, [2]float64{8, 0}, false)
	es := []*enemy{eMain, eSplash, eHop1, eHop2, eHop3, eHop4}

	o.sp = o.spec.Skill.SPCost
	v := &Verdict{}
	activate(o, 10.0, spec, nil, v, false)
	teamAuraTick(ops) // Zima gets +28% T2 aura on activation frame

	// Normal PerformAttack is suppressed during S3 channel
	if !h.PerformAttack(o, ops, es, o.atk(), 10.0, v) {
		t.Fatal("expected PerformAttack to be suppressed (return true) during S3")
	}
	headb2Near(t, 1e7-eMain.hp, 0)

	base := o.spec.ATK
	expectPower := func(step int) float64 {
		return base * (1.0 + 1.0 + 0.3*float64(step) + 0.28)
	}

	// Strike 0 at t=10.0 (0 hops -> only (4,1) triggers; hop1..hop4 untouched)
	h.Tick(ops, es, 0.1, 10.0, spec, v)
	p0 := expectPower(0)
	headb2Near(t, 1e7-eMain.hp, p0*2.4)
	headb2Near(t, 1e7-eSplash.hp, p0*0.5*1.24)
	headb2Near(t, 1e7-eHop1.hp, 0)

	// Strike 1 at t=11.8 (1 hop -> (5,1) triggers -> hop1 hit with 0.24*3.5 = 0.84x and 2.0s root, 0 sluggish)
	h.Tick(ops, es, 0.1, 11.7, spec, v) // Not due yet
	headb2Near(t, 1e7-eHop1.hp, 0)
	h.Tick(ops, es, 0.1, 11.8, spec, v)
	p1 := expectPower(1)
	headb2Near(t, 1e7-eHop1.hp, p1*0.24*3.5)
	headb2Near(t, eHop1.bindTimer, 2.0)
	headb2Near(t, eHop1.sluggishTimer, 0)
	headb2Near(t, 1e7-eHop2.hp, 0)

	// Strike 2 at t=13.6 (2 hops -> (6,1) triggers -> hop2 hit, hop3 untouched)
	h.Tick(ops, es, 0.1, 13.6, spec, v)
	p2 := expectPower(2)
	headb2Near(t, 1e7-eHop2.hp, p2*0.24*3.5)
	headb2Near(t, 1e7-eHop3.hp, 0)

	// Strike 3 at t=15.4 (3 hops -> (7,1) triggers -> hop3 hit, hop4 untouched)
	h.Tick(ops, es, 0.1, 15.4, spec, v)
	p3 := expectPower(3)
	headb2Near(t, 1e7-eHop3.hp, p3*0.24*3.5)
	headb2Near(t, 1e7-eHop4.hp, 0)

	// Strike 4 at t=17.2 (4 hops -> (8,1) triggers -> hop4 hit, and skill deactivates!)
	h.Tick(ops, es, 0.1, 17.2, spec, v)
	p4 := expectPower(4)
	headb2Near(t, 1e7-eHop4.hp, p4*0.24*3.5)
	if o.skillActive {
		t.Fatal("expected S3 to deactivate after 5th strike")
	}

	// Clean OnExit
	h.OnExit(o, 20.0, v)
	if o.handlerState != nil {
		t.Fatal("expected handlerState nil after OnExit")
	}
}
