package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestTalentDodgeReplay(t *testing.T) {
	replay := func(seed uint64) uint32 {
		v := &Verdict{}
		o := &operator{spec: OperatorSpec{Name: "test", MaxHP: 1000, TalentDodgePhys: .5, RNGSeed: seed}, hp: 1000, sim: &simCtx{verdict: v}}
		rng := newProbRNG(seed)
		var hits uint32
		dodged := 0
		for i := 0; i < 32; i++ {
			before := o.hp
			resolveEnemyAttackHits(nil, o, nil, nil, 10, 1, "PHYSICAL", 0, 0, v)
			want := 10.0
			if rng.chance(.5) {
				want = 0
				dodged++
			} else {
				hits |= 1 << i
			}
			if got := before - o.hp; got != want {
				t.Fatalf("seed %d hit %d damage %g want %g", seed, i, got, want)
			}
		}
		if o.probRNG.draws != 32 || o.healRolls != 0 || len(v.Events) != dodged+1 || v.Events[0].Kind != "prob_rng_seed" || v.Events[1].Kind != "talent_dodge" {
			t.Fatalf("unexpected rolls/events %+v", v.Events)
		}
		return hits
	}
	if a := replay(0); a != replay(defaultProbRNGSeed) || a != replay(0) || a == replay(42) {
		t.Fatal("seed replay mismatch")
	}
}

func TestTalentDodgeTypes(t *testing.T) {
	for _, kind := range []string{"PHYSICAL", "MAGIC", "ARTS", "TRUE", "ELEMENT"} {
		for _, talent := range []string{"PHYSICAL", "MAGIC", "none"} {
			o := &operator{hp: 100}
			switch talent {
			case "PHYSICAL":
				o.spec.TalentDodgePhys = 1
			case "MAGIC":
				o.spec.TalentDodgeArts = 1
			}
			want := 10.0
			if kind == talent || kind == "ARTS" && talent == "MAGIC" {
				want = 0
			}
			if got := o.takeWithMeta(10, kind, nil, 0); got != want || o.damageTaken != want || o.hp != 100-want {
				t.Errorf("%s vs %s got %g", talent, kind, got)
			}
			if talent == "none" && o.probRNG != nil {
				t.Error("zero dodge initialized RNG")
			}
		}
	}
	o := &operator{hp: 100, dozeTimer: 1, shieldLayers: 1, spec: OperatorSpec{TalentDodgePhys: .8}}
	o.takeWithMeta(10, "PHYSICAL", nil, 0)
	if o.probRNG != nil {
		t.Fatal("sleep consumed RNG")
	}
	o.dozeTimer = 0
	o.takeWithMeta(0, "PHYSICAL", nil, 0)
	o.takeWithMeta(10, "PHYSICAL", nil, 0)
	if o.shieldLayers != 1 || o.probRNG.draws != 1 {
		t.Fatal("dodged hit consumed shield or zero damage rolled")
	}
}

func TestTalentDodgeHeal(t *testing.T) {
	h := &operator{hp: 50, spec: OperatorSpec{MaxHP: 100, TalentDodgeOnHeal: 1, TalentDodgeSeconds: 3}}
	o := &operator{hp: 50, spec: OperatorSpec{MaxHP: 100}}
	o.unhealable = true
	o.healFromCharacter(h, 10, nil)
	if o.dodgeGrantLeft != 0 {
		t.Fatal("rejected heal granted dodge")
	}
	o.unhealable = false
	o.healFromCharacter(h, 10, nil)
	talentTick([]*operator{o}, 2)
	o.healFromCharacter(h, 10, nil)
	talentTick([]*operator{o}, 2)
	for _, kind := range []string{"PHYSICAL", "MAGIC"} {
		if o.takeWithMeta(10, kind, nil, 0) != 0 {
			t.Fatalf("refresh failed for %s", kind)
		}
	}
	talentTick([]*operator{o}, 1)
	if o.takeWithMeta(10, "PHYSICAL", nil, 0) != 10 || o.takeWithMeta(10, "MAGIC", nil, 0) != 10 {
		t.Fatal("grant did not expire")
	}
	h.spec.TalentDodgeOnHeal = .5
	h.spec.TalentDodgePhys = .5
	h.healFromCharacter(h, 10, nil)
	rng := newProbRNG(0)
	for i := 0; i < 32; i++ {
		if (h.takeWithMeta(1, "PHYSICAL", nil, 0) == 0) != rng.chance(.75) {
			t.Fatalf("combined dodge mismatch at %d", i)
		}
	}
}

func TestTalentDodgeProduction(t *testing.T) {
	if os.Getenv("RIOS_DATA") == "" {
		t.Skip("requires RIOS_DATA")
	}
	for _, c := range []struct {
		name, id     string
		elite, level int
	}{{"星熊", "char_136_hsguma", 2, 90}, {"斑点", "char_284_spot", 1, 55}} {
		t.Run(c.name, func(t *testing.T) {
			roster := writeTempRoster(t, fmt.Sprintf(`[{"name":%q,"charId":%q,"elite":%d,"level":%d,"potential":6,"mainSkillLvl":7}]`, c.name, c.id, c.elite, c.level))
			path, err := json.Marshal(roster)
			if err != nil {
				t.Fatal(err)
			}
			plan := fmt.Sprintf(`{"stage":"main_01-07","deploys":[{"operator":%q,"position":[2,3],"direction":"Right","skill":1}]}`, c.name)
			b, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{Difficulty: "NORMAL", MaxTime: 120, Plan: json.RawMessage(plan), Roster: path, AllowSkills: true})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(b.Spec)
			if err != nil {
				t.Fatal(err)
			}
			var s Spec
			if err = json.Unmarshal(raw, &s); err != nil {
				t.Fatal(err)
			}
			if len(b.MissingKeys) != 0 || len(s.Operators) != 1 || len(specMechanismGaps(&s)) != 0 {
				t.Fatalf("missing %v ops %d gaps %v", b.MissingKeys, len(s.Operators), specMechanismGaps(&s))
			}
			o := s.Operators[0]
			if o.CharID != c.id || !(o.TalentDodgePhys > 0 && o.TalentDodgeArts > 0 || o.TalentDodgeOnHeal > 0 && o.TalentDodgeSeconds > 0) {
				t.Fatalf("missing talent %s", o.CharID)
			}
			v, err := runSim(&s)
			if err != nil {
				t.Fatal(err)
			}
			dodged := false
			for _, ev := range v.Events {
				if ev.Kind == "talent_dodge" && ev.Who == c.name {
					dodged = true
					break
				}
			}
			if !dodged {
				t.Fatal("expected a talent dodge in the production battle")
			}
			if v.Deployed != 1 || v.SpawnsPlaced == 0 || v.Elapsed <= 0 {
				t.Fatalf("battle did not run: deployed %d spawns %d", v.Deployed, v.SpawnsPlaced)
			}
		})
	}
}

func TestTalentDodgeUnrelatedDuration(t *testing.T) {
	bind := resolvedTalent{Name: "Bind", Description: "攻击时有概率束缚目标", Blackboard: map[string]any{"prob": .2, "duration": 4.0}}
	for _, g := range talentMechanismGaps([]resolvedTalent{bind}, "char_469_indigo", "深靛") {
		if g.ID == "talent.probability_event" {
			return
		}
	}
	t.Fatal("prob + duration alone cannot identify dodge")
}

func TestTalentDodgeSegments(t *testing.T) {
	o := &operator{hp: 100, spec: OperatorSpec{MaxHP: 100, TalentDodgePhys: .6, TalentDodgeArts: .6}}
	resolveEnemyAttackHits(nil, o, nil, nil, 10, 3, "PHYSICAL", 10, 0, nil)
	rng := newProbRNG(0)
	want := 100.0
	for i := 0; i < 4; i++ {
		if !rng.chance(.6) {
			want -= 10
		}
	}
	if o.hp != want || o.probRNG.draws != 4 {
		t.Fatalf("hp %g want %g, draws %d", o.hp, want, o.probRNG.draws)
	}
}

func TestTalentDodgeFrameExpiry(t *testing.T) {
	o := &operator{hp: 100}
	o.grantTalentDodge(1, 3)
	for i := 0; i < 90; i++ {
		if o.takeWithMeta(1, "PHYSICAL", nil, 0) != 0 {
			t.Fatalf("expired on frame %d", i)
		}
		talentTick([]*operator{o}, 1.0/30)
	}
	if o.takeWithMeta(1, "PHYSICAL", nil, 0) != 1 {
		t.Fatalf("grant survived 90 frames: %g seconds left", o.dodgeGrantLeft)
	}
}
