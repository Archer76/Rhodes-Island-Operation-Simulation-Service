package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"rios-sim/core"
)

func TestOperatorHandlerRegistry(t *testing.T) {
	var ids []string
	for k := range core.ImplementedOperators {
		if strings.HasPrefix(k, "char_") {
			ids = append(ids, k)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		t.Fatal("core.ImplementedOperators has no char_* entries")
	}
	for _, id := range ids {
		h := operatorHandlerFor(id)
		if h == nil {
			t.Fatalf("missing OperatorHandler for %s (%s)", id, core.ImplementedOperators[id])
		}
		if _, ok := h.(SpecBuilder); !ok {
			t.Fatalf("handler for %s does not implement SpecBuilder", id)
		}
		_, hasGap := h.(GapCollector)
		_, hasSpecGap := h.(SpecGapCollector)
		if !hasGap && !hasSpecGap {
			t.Fatalf("handler for %s does not implement GapCollector or SpecGapCollector", id)
		}
		_, hasBuildGap := h.(BuildGapCollector)
		_, hasFilter := h.(ConsumedGapFilter)
		if !hasBuildGap && !hasFilter {
			t.Fatalf("handler for %s does not implement BuildGapCollector or ConsumedGapFilter", id)
		}
	}
	if operatorHandlerFor("char_nonexistent_test") != nil {
		t.Fatalf("expected nil for unregistered charID")
	}
}

func TestImplementedOperatorsBuildZeroPlaceholders(t *testing.T) {
	if os.Getenv("RIOS_DATA") == "" || os.Getenv("RIOS_DB") == "" {
		t.Skip("RIOS_DATA / RIOS_DB not set")
	}
	type pair struct {
		charID string
		name   string
	}
	var ops []pair
	for k, v := range core.ImplementedOperators {
		if strings.HasPrefix(k, "char_") {
			ops = append(ops, pair{charID: k, name: v})
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].charID < ops[j].charID })

	charTbl, err := loadCharTable()
	if err != nil {
		t.Fatalf("loadCharTable: %v", err)
	}
	patchChars := map[string]json.RawMessage{}
	if patchTbl, perr := loadExcelTableCached("char_patch_table"); perr == nil {
		if rawPatchChars, ok := patchTbl["patchChars"]; ok {
			_ = json.Unmarshal(rawPatchChars, &patchChars)
		}
	}

	type rawCharMeta struct {
		Position string `json:"position"`
		Phases   []struct {
			MaxLevel int `json:"maxLevel"`
		} `json:"phases"`
		Skills []struct {
			SkillID string `json:"skillId"`
		} `json:"skills"`
	}

	// Reuse the immutable stage and enemy data across operator loadouts.
	inputs := newBuildInputs("main_01-07", "", "")
	for _, op := range ops {
		rawChar, ok := charTbl[op.charID]
		if !ok || len(rawChar) == 0 {
			rawChar, ok = patchChars[op.charID]
		}
		if !ok || len(rawChar) == 0 {
			t.Fatalf("%s (%s) not found in character_table or char_patch_table", op.name, op.charID)
		}
		var meta rawCharMeta
		if err := json.Unmarshal(rawChar, &meta); err != nil {
			t.Fatalf("unmarshal %s: %v", op.charID, err)
		}
		if len(meta.Phases) == 0 {
			t.Fatalf("%s (%s) has no phases", op.name, op.charID)
		}
		maxElite := len(meta.Phases) - 1
		maxLevel := meta.Phases[maxElite].MaxLevel
		skillCnt := len(meta.Skills)
		slots := []int{0}
		if skillCnt > 0 {
			slots = make([]int, skillCnt)
			for i := 0; i < skillCnt; i++ {
				slots[i] = i + 1
			}
		}
		mainSkillLvl := 7
		if skillCnt == 0 {
			mainSkillLvl = 1
		} else if maxElite < 1 {
			mainSkillLvl = 4
		}
		pos := []int{3, 5}
		if meta.Position == "RANGED" {
			pos = []int{2, 1}
		}

		for _, slot := range slots {
			t.Run(fmt.Sprintf("%s_S%d", op.charID, slot), func(t *testing.T) {
				entry := map[string]any{
					"charId":       op.charID,
					"name":         op.name,
					"elite":        maxElite,
					"level":        maxLevel,
					"potential":    6,
					"mainSkillLvl": mainSkillLvl,
				}
				rosterBytes, _ := json.Marshal([]any{entry})
				rosterPath := writeTempRoster(t, string(rosterBytes))
				deploy := map[string]any{
					"operator": op.name, "position": pos, "direction": "Up", "time": 0,
				}
				if slot > 0 {
					deploy["skill"] = slot
				}
				planBytes, _ := json.Marshal(map[string]any{
					"stage":   "main_01-07",
					"deploys": []map[string]any{deploy},
				})
				built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
					inputs:      inputs,
					Plan:        planBytes,
					Roster:      json.RawMessage(fmt.Sprintf("%q", rosterPath)),
					AllowSkills: slot > 0,
				})
				if err != nil {
					t.Fatalf("BuildSpecFull %s S%d failed: %v", op.name, slot, err)
				}
				raw, err := json.Marshal(built.Spec)
				if err != nil {
					t.Fatalf("marshal Spec: %v", err)
				}
				var spec Spec
				if err := json.Unmarshal(raw, &spec); err != nil {
					t.Fatalf("unmarshal Spec: %v", err)
				}
				if len(spec.Operators) != 1 {
					t.Fatalf("expected 1 operator, got %d", len(spec.Operators))
				}
				if gaps := spec.Operators[0].Placeholders; len(gaps) != 0 {
					t.Fatalf("%s (%s) S%d produced %d build-time placeholders: %+v", op.name, op.charID, slot, len(gaps), gaps)
				}
				if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
					t.Fatalf("%s (%s) S%d produced %d specMechanismGaps: %+v", op.name, op.charID, slot, len(gaps), gaps)
				}
			})
		}
	}
}
