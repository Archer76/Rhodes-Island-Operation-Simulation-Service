package main

import (
	"encoding/json"
	"math"
	"testing"
)

// Public MAA 102141, as resolved by import_maa_static.py. The source
// specifies the module slots but leaves their levels and trust implicit.
func TestH11Replay102141Production(t *testing.T) {
	var deps []map[string]any
	for _, d := range []struct {
		name, mod, dir string
		x, y, slot, sl int
	}{
		{"歌蕾蒂娅", "glady", "Right", 2, 4, 1, 7},
		{"遥", "haruka", "Right", 3, 5, 2, 10},
		{"乌尔比安", "ulpia", "Left", 8, 4, 2, 7},
		{"圣聆初雪", "sbell2", "Right", 4, 5, 2, 10},
		{"阿斯卡纶", "", "Right", 5, 4, 1, 7},
		{"浊心斯卡蒂", "", "Left", 2, 5, 2, 7},
	} {
		dep := map[string]any{"operator": d.name, "position": [2]int{d.x, d.y}, "direction": d.dir, "skill": d.slot, "skill_level": d.sl, "mastery": d.sl - 7, "auto_skill": d.name == "遥", "potential": 1, "elite": 2, "level": 60, "trust": 100}
		if d.mod != "" {
			dep["module"] = "uniequip_002_" + d.mod
			dep["module_level"] = 3
		}
		deps = append(deps, dep)
	}
	raw := mustJSON(map[string]any{"stage": "H11-4", "deploys": deps})
	b, err := BuildSpecFull("H11-4", "", BuildSpecQuery{Plan: raw, AllowDevices: true, AllowSkills: true})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err = json.Unmarshal(mustJSON(b.Spec), &s); err != nil {
		t.Fatal(err)
	}
	src := s.Operators[3].Sbell2Source
	cfg := mustDecodeSbell2Cfg(t, src)
	if cfg.S2MaxCastTileCount != 20 || cfg.T1MaxCastCnt != 5 || cfg.T1Interval != 5 || src.IceGoal == nil || src.IceGoal.MaxHP != 3500 || src.IceGoal.BlockCnt != 3 || src.IceGoal.TauntLevel != -1 {
		t.Fatalf("bad S2 data %+v %+v", cfg, src.IceGoal)
	}
	v, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Won || v.Kills != 42 || v.Life != 3 || v.Leaks != 0 || v.Deployed != 6 || len(v.DeployRejected)+len(v.CostDenied) != 0 || mrCountEvents(v, "ch11_nhkodo_devour") != 0 || mrCountEvents(v, "sbell2_ice_goal") == 0 {
		t.Fatalf("kills=%d life=%d leaks=%v deployments=%d", v.Kills, v.Life, v.LeakEvents, v.Deployed)
	}
	casts, deployed := 0, 0
	for _, e := range v.Events {
		if e.Kind == "skill" && e.Who == "遥" {
			casts++
		}
		if e.Kind == "deploy" {
			if deployed >= len(deps) || e.Who != deps[deployed]["operator"] {
				t.Fatal("deployment order", e)
			}
			deployed++
		}
	}
	if casts != 2 || deployed != 6 || mrCountEvents(v, "ulpia_talent1_heal") == 0 {
		t.Fatal(casts, deployed)
	}
	// Immediately after the first S2 pulse, some permanent cells are below
	// five. The mature ones must already have reached the next row.
	s.MaxTime = 111
	short, err := runSim(&s)
	if err != nil {
		t.Fatal(err)
	}
	cells := snowFieldCellsMap(t, short)
	if cells["6,4"] != 1 || cells["7,5"] != 1 || cells["4,4"] >= 5 || cells["7,4"] != 0 {
		t.Fatal(cells)
	}
	walk := src.WalkableCells
	src.WalkableCells = nil
	if !hasMechGapID(specMechanismGaps(&s), "sbell2.s2.walkable") {
		t.Fatal("accepted missing walkable terrain")
	}
	src.WalkableCells = walk
	src.IceGoal = nil
	if !hasMechGapID(specMechanismGaps(&s), "sbell2.s2.ice_goal") {
		t.Fatal("accepted missing ice token")
	}
	if _, err := runSim(&s); err == nil {
		t.Fatal("ran without ice token")
	}
}

func TestUlpiaPreHitAndDistinctTargets(t *testing.T) {
	o := ulpiaLifecycleOp(t, 2, [2]int{0, 0}, "Right", ulpiaModule1ID, 3)
	o.hp = 100
	if dmg := o.takeWithMeta(200, "PHYSICAL", nil, 0); dmg != 200 || o.hp != 110 {
		t.Fatal("heal must precede lethal clamp", dmg, o.hp)
	}
	o.hp = 4000
	o.takeWithMeta(600, "MAGIC", nil, 0)
	if o.hp != 3556 {
		t.Fatal("threshold must use pre-hit HP", o.hp)
	}
	o.shieldLayers = 1
	o.takeWithMeta(200, "PHYSICAL", nil, 0)
	if o.hp != 3766 {
		t.Fatal("shielded hit missed talent", o.hp)
	}
	o.takeWithMeta(50, "LIFE_LOSS", nil, 0)
	if o.hp != 3716 {
		t.Fatal("HP loss is not a hit", o.hp)
	}
	first := ulpiaEnemy("blocked", [2]float64{}, 1000)
	first.blockedBy = o
	o.blocking = []*enemy{first}
	second := ulpiaEnemy("other", [2]float64{1, 0}, 1000)
	picks := pickTargets(o, []*enemy{first, second}, 3, 0)
	if len(picks) != 2 || picks[0] != first || picks[1] != second {
		t.Fatal("duplicate blocked target", picks)
	}
}

func TestHarukaBubbleResolution(t *testing.T) {
	h := &operator{spec: OperatorSpec{CharID: harukaCharID, MaxHP: 2000, ATK: 1000, Range: [][2]int{{0, 0}}}, hp: 800}
	rt := &HarukaRuntime{Config: HarukaConfig{T1DmgRes: .3, T1PopDelay: .5, T2HealScale: .25}, Bubbles: map[*operator]*harukaBubbleState{}}
	setOperatorState(h, rt)
	harukaGrantBubbles(h, rt, []*operator{h}, 1)
	h.shieldLayers = 1
	h.takeWithMeta(1000, "MAGIC", nil, 0)
	if rt.Bubbles[h].Popping || h.hp != 800 {
		t.Fatal("absorbed hit popped bubble")
	}
	h.takeWithMeta(1000, "MAGIC", nil, 0)
	if !rt.Bubbles[h].Popping || h.hp != 100 {
		t.Fatal("shelter after lethal clamp", h.hp)
	}
	h.spec.ATK = 2000
	harukaPopBubble(h, rt, h, nil, nil, .5, nil)
	if math.Abs(h.hp-350) > 1e-9 {
		t.Fatal("pop must use grant-time ATK", h.hp)
	}
	harukaGrantBubbles(h, rt, []*operator{h}, 1)
	h.takeWithMeta(10, "TRUE", h, 0)
	if rt.Bubbles[h].Popping || h.hp != 340 {
		t.Fatal("allied damage popped bubble")
	}
	h.takeWithMeta(10, "TRUE", nil, 0)
	if !rt.Bubbles[h].Popping || h.hp != 330 {
		t.Fatal("enemy true damage must bypass shelter and pop", h.hp)
	}
}
