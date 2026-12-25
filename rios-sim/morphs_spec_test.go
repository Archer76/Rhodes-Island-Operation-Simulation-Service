package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

func TestMorphsConfigAndTokenDecode(t *testing.T) {
	st := &OperatorStats{
		CharID:      morphsCharID,
		Elite:       2,
		Level:       90,
		Potential:   6,
		Module:      morphsModXID,
		ModuleLevel: 3,
	}
	plugin, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	tok, err := resolveMorphsTokenStats(st.Elite, st.Level)
	if err != nil {
		t.Fatalf("resolveMorphsTokenStats: %v", err)
	}
	if tok.MaxHP <= 0 || tok.ATK <= 0 || tok.BlockCnt != 1 {
		t.Fatalf("unexpected Kalton token stats: %+v", tok)
	}

	cfg, err := decodeMorphsRuntimeConfig(&MorphsSourceSpec{Plugin: plugin, Token: tok})
	if err != nil {
		t.Fatalf("decodeMorphsRuntimeConfig: %v", err)
	}
	if math.Abs(cfg.ModTraitAtkScale-1.15) > 1e-6 {
		t.Errorf("ModTraitAtkScale = %.4f, want 1.15", cfg.ModTraitAtkScale)
	}
	if !cfg.HasTalent1 || cfg.T1MaxTokenCnt < 2 || cfg.T1SpawnProb <= 0 {
		t.Errorf("unexpected T1 config: max=%d prob=%.4f", cfg.T1MaxTokenCnt, cfg.T1SpawnProb)
	}
	if !cfg.HasTalent2 || cfg.T2MaxStackCnt < 3 || cfg.T2PenPerStack <= 0 {
		t.Errorf("unexpected T2 config: stacks=%d pen=%.4f", cfg.T2MaxStackCnt, cfg.T2PenPerStack)
	}
	if cfg.S3SpawnCntStart != 4 || cfg.S3MaxTarget < 2 || cfg.S3AtkPct <= 0 {
		t.Errorf("unexpected S3 config: spawnStart=%d maxTarget=%d atkPct=%.4f", cfg.S3SpawnCntStart, cfg.S3MaxTarget, cfg.S3AtkPct)
	}
}

func TestMorphsZeroPlaceholdersWithModuleX(t *testing.T) {
	for _, slot := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("ModX_Lv3_S%d", slot), func(t *testing.T) {
			entry := map[string]any{
				"charId":       morphsCharID,
				"name":         "莫菲丝",
				"elite":        2,
				"level":        90,
				"potential":    6,
				"mainSkillLvl": 7,
				"module":       morphsModXID,
				"moduleLevel":  3,
			}
			rosterBytes, _ := json.Marshal([]any{entry})
			rosterPath := writeTempRoster(t, string(rosterBytes))
			planBytes, _ := json.Marshal(map[string]any{
				"stage": "main_01-07",
				"deploys": []map[string]any{{
					"operator": "莫菲丝", "position": []int{2, 1}, "direction": "Up", "time": 0, "skill": slot,
				}},
			})
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        planBytes,
				Roster:      json.RawMessage(fmt.Sprintf("%q", rosterPath)),
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull S%d: %v", slot, err)
			}
			raw, _ := json.Marshal(built.Spec)
			var spec Spec
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatalf("unmarshal spec: %v", err)
			}
			if gaps := spec.Operators[0].Placeholders; len(gaps) != 0 {
				t.Fatalf("S%d build placeholders: %+v", slot, gaps)
			}
			if gaps := specMechanismGaps(&spec); len(gaps) != 0 {
				t.Fatalf("S%d specMechanismGaps: %+v", slot, gaps)
			}
		})
	}
}

func TestMorphsRuntimeS3SpawnAndCombat(t *testing.T) {
	entry := map[string]any{
		"charId":       morphsCharID,
		"name":         "莫菲丝",
		"elite":        2,
		"level":        90,
		"potential":    6,
		"mainSkillLvl": 7,
		"module":       morphsModXID,
		"moduleLevel":  3,
	}
	rosterBytes, _ := json.Marshal([]any{entry})
	rosterPath := writeTempRoster(t, string(rosterBytes))
	planBytes, _ := json.Marshal(map[string]any{
		"stage": "main_01-07",
		"deploys": []map[string]any{{
			"operator": "莫菲丝", "position": []int{2, 1}, "direction": "Right", "time": 0, "skill": 3,
		}},
		"skill_uses": []map[string]any{{
			"time": 25.0, "cell": []int{2, 1},
		}},
	})
	built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan:        planBytes,
		Roster:      json.RawMessage(fmt.Sprintf("%q", rosterPath)),
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull: %v", err)
	}
	raw, _ := json.Marshal(built.Spec)
	var spec Spec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	spec.CostInit = 99
	spec.MaxTime = 45.0
	v, err := runSimContext(context.Background(), &spec)
	if err != nil {
		t.Fatalf("simulate: %v", err)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected Morphs to deal positive damage in main_01-07, got %.2f", v.DamageDealt)
	}
}

func TestMorphsRuntimeS1AndS2(t *testing.T) {
	for _, slot := range []int{1, 2} {
		t.Run(fmt.Sprintf("Slot%d", slot), func(t *testing.T) {
			entry := map[string]any{
				"charId":       morphsCharID,
				"name":         "莫菲丝",
				"elite":        2,
				"level":        90,
				"potential":    6,
				"mainSkillLvl": 7,
			}
			rosterBytes, _ := json.Marshal([]any{entry})
			rosterPath := writeTempRoster(t, string(rosterBytes))
			planBytes, _ := json.Marshal(map[string]any{
				"stage": "main_01-07",
				"deploys": []map[string]any{{
					"operator": "莫菲丝", "position": []int{2, 1}, "direction": "Right", "time": 0, "skill": slot,
				}},
				"skill_uses": []map[string]any{{
					"time": 12.0, "cell": []int{2, 1},
				}},
			})
			built, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
				Plan:        planBytes,
				Roster:      json.RawMessage(fmt.Sprintf("%q", rosterPath)),
				AllowSkills: true,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull S%d: %v", slot, err)
			}
			raw, _ := json.Marshal(built.Spec)
			var spec Spec
			if err := json.Unmarshal(raw, &spec); err != nil {
				t.Fatalf("unmarshal spec: %v", err)
			}
			spec.CostInit = 99
			spec.MaxTime = 35.0
			v, err := runSimContext(context.Background(), &spec)
			if err != nil {
				t.Fatalf("simulate S%d: %v", slot, err)
			}
			if v.DamageDealt <= 0 {
				t.Fatalf("expected positive damage for Morphs S%d, got %.2f", slot, v.DamageDealt)
			}
		})
	}
}
