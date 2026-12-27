package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rios-sim/core"
)

type operatorAuditItem struct {
	CharID         string              `json:"char_id"`
	Name           string              `json:"name"`
	Rarity         string              `json:"rarity"`
	Profession     string              `json:"profession"`
	SubProfession  string              `json:"sub_profession"`
	Position       string              `json:"position"`
	MaxElite       int                 `json:"max_elite"`
	MaxLevel       int                 `json:"max_level"`
	SkillCount     int                 `json:"skill_count"`
	ModuleIDs      []string            `json:"module_ids"`
	ImplementedReg bool                `json:"implemented_registered"`
	TotalGaps      int                 `json:"total_gaps"`
	GapIDs         []string            `json:"gap_ids"`
	GapsBySlotMod  map[string][]string `json:"gaps_by_slot_mod,omitempty"`
}

func TestAuditAllObtainableOperators(t *testing.T) {
	outPath := os.Getenv("RIOS_AUDIT_OUT")
	if outPath == "" {
		t.Skip("set RIOS_AUDIT_OUT to run full 443-operator mechanism gap audit")
	}
	if os.Getenv("RIOS_DATA") == "" {
		t.Fatal("RIOS_DATA must be set")
	}

	tbl, err := loadCharTable()
	if err != nil {
		t.Fatalf("loadCharTable: %v", err)
	}
	inputs := newBuildInputs("main_01-07", "", "")

	type rawChar struct {
		Name            string `json:"name"`
		Rarity          any    `json:"rarity"`
		Profession      string `json:"profession"`
		SubProfessionID string `json:"subProfessionId"`
		Position        string `json:"position"`
		IsNotObtainable bool   `json:"isNotObtainable"`
		Phases          []struct {
			MaxLevel int `json:"maxLevel"`
		} `json:"phases"`
		Skills []struct {
			SkillID string `json:"skillId"`
		} `json:"skills"`
	}

	charMods := map[string][]string{}
	equipPath := filepath.Join(DataRoot(), "raw.githubusercontent.com", "excel", "uniequip_table.json")
	if rawEquipBytes, rerr := os.ReadFile(equipPath); rerr == nil {
		var udoc struct {
			EquipDict map[string]struct {
				CharID string `json:"charId"`
				Type   string `json:"type"`
			} `json:"equipDict"`
		}
		if json.Unmarshal(rawEquipBytes, &udoc) == nil {
			for modID, m := range udoc.EquipDict {
				if m.CharID != "" && m.Type != "INITIAL" && strings.HasPrefix(modID, "uniequip_00") {
					charMods[m.CharID] = append(charMods[m.CharID], modID)
				}
			}
			for k := range charMods {
				sort.Strings(charMods[k])
			}
		}
	}

	modMaxLevel := map[string]int{}
	battleEquipPath := filepath.Join(DataRoot(), "raw.githubusercontent.com", "excel", "battle_equip_table.json")
	if rawBEBytes, berr := os.ReadFile(battleEquipPath); berr == nil {
		var beDoc map[string]struct {
			Phases []json.RawMessage `json:"phases"`
		}
		if json.Unmarshal(rawBEBytes, &beDoc) == nil {
			for modID, m := range beDoc {
				if len(m.Phases) > 0 {
					modMaxLevel[modID] = len(m.Phases)
				}
			}
		}
	}

	ids, err := loadCharOrder()
	if err != nil {
		t.Fatalf("loadCharOrder: %v", err)
	}

	var results []operatorAuditItem
	zeroGapUnregistered := 0
	registeredZeroGap := 0

	for _, cid := range ids {
		rawBytes, ok := tbl[cid]
		if !ok {
			continue
		}
		var rc rawChar
		if err := json.Unmarshal(rawBytes, &rc); err != nil {
			continue
		}
		if rc.Profession == "TOKEN" || rc.Profession == "TRAP" || rc.IsNotObtainable {
			continue
		}
		if len(rc.Phases) == 0 {
			continue
		}
		maxElite := len(rc.Phases) - 1
		maxLevel := rc.Phases[maxElite].MaxLevel
		skillCnt := len(rc.Skills)
		slots := []int{0}
		if skillCnt > 0 {
			slots = make([]int, skillCnt)
			for i := 0; i < skillCnt; i++ {
				slots[i] = i + 1
			}
		}
		mods := append([]string{""}, charMods[cid]...)

		gapSet := map[string]bool{}
		bySlotMod := map[string][]string{}
		trust100 := 100.0

		for _, modID := range mods {
			modLvl := 0
			var modPtr *string
			var modLvlPtr *int
			if modID != "" {
				m := modID
				ml := modMaxLevel[modID]
				if ml <= 0 {
					if len(modMaxLevel) == 0 {
						ml = 3
					} else {
						continue
					}
				}
				modPtr = &m
				modLvlPtr = &ml
				modLvl = ml
			}
			_ = modLvl
			for _, slot := range slots {
				skLvl := 7
				mastery := 0
				if skillCnt == 0 {
					skLvl = 0
				} else if maxElite < 1 {
					skLvl = 4
				} else if maxElite == 2 {
					skLvl = 10
					mastery = 3
				}
				row := DeployRow{
					Operator:   rc.Name,
					Position:   [2]int{3, 5},
					Direction:  "Right",
					Skill:      slot,
					Mastery:    mastery,
					SkillLevel: skLvl,
					AutoSkill:  slot > 0,
					Entry: LoadoutEntry{
						CharID:      cid,
						Elite:       maxElite,
						Level:       maxLevel,
						Potential:   6,
						Trust:       &trust100,
						Module:      modPtr,
						ModuleLevel: modLvlPtr,
					},
				}
				opOut, berr := buildOperatorOutWithInputs(row, map[string]int{}, "range", inputs)
				key := "S" + string(rune('0'+slot))
				if modID != "" {
					key += "@" + modID
				}
				if berr != nil {
					gid := "BUILD_ERR:" + berr.Error()
					gapSet[gid] = true
					bySlotMod[key] = append(bySlotMod[key], gid)
					continue
				}
				for _, g := range opOut.Placeholders {
					gid := g.ID + "(" + g.Key + ")"
					gapSet[gid] = true
					bySlotMod[key] = append(bySlotMod[key], gid)
				}
			}
		}

		var gapIDs []string
		for g := range gapSet {
			gapIDs = append(gapIDs, g)
		}
		sort.Strings(gapIDs)

		isReg := core.IsOperatorImplemented(cid)
		if len(gapIDs) == 0 {
			if isReg {
				registeredZeroGap++
			} else {
				zeroGapUnregistered++
			}
		}

		rarStr := ""
		switch v := rc.Rarity.(type) {
		case string:
			rarStr = v
		case float64:
			rarStr = string(rune('0' + int(v)))
		}

		results = append(results, operatorAuditItem{
			CharID:         cid,
			Name:           rc.Name,
			Rarity:         rarStr,
			Profession:     rc.Profession,
			SubProfession:  rc.SubProfessionID,
			Position:       rc.Position,
			MaxElite:       maxElite,
			MaxLevel:       maxLevel,
			SkillCount:     skillCnt,
			ModuleIDs:      charMods[cid],
			ImplementedReg: isReg,
			TotalGaps:      len(gapIDs),
			GapIDs:         gapIDs,
			GapsBySlotMod:  bySlotMod,
		})
	}

	t.Logf("Audited %d obtainable operators: registeredZeroGap=%d, zeroGapUnregistered=%d, withGaps=%d",
		len(results), registeredZeroGap, zeroGapUnregistered, len(results)-registeredZeroGap-zeroGapUnregistered)

	raw, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		t.Fatalf("marshal results: %v", err)
	}
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		t.Fatalf("write %s: %v", outPath, err)
	}
}
