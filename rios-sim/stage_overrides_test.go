package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChapterPredefines(t *testing.T) {
	for _, tc := range []struct {
		code, key, id, field string
		build                func(*Stage, map[string]json.RawMessage, string, *MechOut) error
	}{
		{"14-1", "trap_159_lrcore", act1MainID, "core_cells", buildAct1MainMechSpec},
		{"15-1", "trap_227_mpweak", act2MainID, "weak_nodes", buildAct2MainMechSpec},
		{"16-1", "trap_271_fowstn", act3MainID, "fowstn_cells", buildAct3MainMechSpec},
		{"17-1", "trap_329_rift", act4MainID, "rift_cells", buildAct4MainMechSpec},
		{"TD-1", "trap_012_mine", act50ID, "mines", buildAct50MechSpec},
		{"YW-1", "trap_331_spksum", act52ID, "synthesizers", buildAct52MechSpec},
		{"TO-1", "trap_334_agmbox", act53ID, "mailbox_cell", buildAct53MechSpec},
		{"9-1", "trap_125_bonore", mainVictoriaID, "altars", buildMainVictoriaMechSpec},
		{"JT8-2", "trap_007_ballis", mainReunionID, "traps", buildMainReunionMechSpec},
	} {
		t.Run(tc.code, func(t *testing.T) {
			st := &Stage{Code: tc.code, Map: StageMap{Width: 8, Height: 7}}
			raw := map[string]json.RawMessage{"predefines": json.RawMessage(fmt.Sprintf(`{"tokenInsts":[{"inst":{"characterKey":%q},"position":{"col":2,"row":1}}]}`, tc.key))}
			out := &MechOut{}
			if err := tc.build(st, raw, "", out); err != nil {
				t.Fatal(err)
			}
			var cfg map[string]json.RawMessage
			if err := json.Unmarshal(out.MechConfig[tc.id], &cfg); err != nil {
				t.Fatal(err)
			}
			got := string(cfg[tc.field])
			want := "[[2,5]]"
			if tc.field == "mailbox_cell" {
				want = "[2,5]"
			}
			if tc.field == "traps" {
				var traps []mainReunionTrapSpec
				if err := json.Unmarshal(cfg[tc.field], &traps); err != nil || len(traps) != 1 || traps[0].Cell != [2]int{2, 5} {
					t.Fatalf("traps %s", got)
				}
			} else if got != want {
				t.Errorf("%s got %s want %s", tc.field, got, want)
			}
		})
	}
}

func TestChapterPredefinesSingleDecoder(t *testing.T) {
	files, err := filepath.Glob("enemy_*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("chapter scan %v", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") && strings.Contains(strings.ToLower(line), "tokeninsts") {
				t.Errorf("%s must use parseChapterPredefines", f)
				break
			}
		}
	}
}

func TestStageEnemyOverride(t *testing.T) {
	hp, atk := 100.0, 20.0
	base := &EnemyStats{EnemyID: "test", MaxHP: &hp, Atk: &atk, TalentBlackboard: map[string]any{"factor": 1.0}}
	lib := &EnemyLibrary{ByKey: map[string]map[int]*EnemyStats{"test": {0: base}}}
	defs, err := parseLocalEnemyDefs(map[string]json.RawMessage{"enemyDbRefs": json.RawMessage(`[{"id":"test","level":0,"useDb":true,"overwrittenData":{"attributes":{"maxHp":{"m_defined":true,"m_value":250},"atk":{"m_defined":true,"m_value":40},"attackSpeed":{"m_defined":true,"m_value":750}},"talentBlackboard":[{"key":"factor","value":3}]}}]`)})
	if err != nil {
		t.Fatal(err)
	}
	locals := localEnemies(defs)
	got, err := enemyStatsFor(lib, locals, "test", 0, &spawnCounter{Covered: map[string]int{}, Scanned: map[string]int{}})
	if err != nil {
		t.Fatal(err)
	}
	if *got.MaxHP != 250 || *got.Atk != 40 || bbValue(got.TalentBlackboard, "factor", 0) != 3 {
		t.Fatalf("hp %v atk %v bb %v", *got.MaxHP, *got.Atk, got.TalentBlackboard)
	}
	v := viewOf(got, "test", 0, nil, nil, lib, false)
	var spawn SpawnSpec
	if err := json.Unmarshal(mustJSON(unitSpecOf(v, 0, nil)), &spawn); err != nil {
		t.Fatal(err)
	}
	foe := &enemy{spec: spawn}
	if foe.interval() != 1.0/6 {
		t.Fatalf("stage ASPD cap %v", foe.interval())
	}
	foe.dminonAspdDown = 250
	if foe.interval() != .2 {
		t.Fatalf("clamped before debuff %v", foe.interval())
	}
	if *base.MaxHP != 100 || *base.Atk != 20 || base.TalentBlackboard["factor"] != 1.0 || len(base.RawSources) != 0 {
		t.Fatal("mutated cached stats")
	}
}

func TestStageEnemyOverrideH53(t *testing.T) {
	st, err := LoadStage("hard_05-03")
	if err != nil {
		t.Skipf("gamedata unavailable: %v", err)
	}
	lib, err := LoadEnemyLibrary()
	if err != nil {
		t.Fatal(err)
	}
	stats, err := StatsForSpawn(lib, st, "enemy_1044_zomstr_2", 0)
	if err != nil {
		t.Fatal(err)
	}
	if *stats.Atk != 550 || *stats.Defense != 150 {
		t.Fatalf("H5-3 atk %v def %v", *stats.Atk, *stats.Defense)
	}
}
