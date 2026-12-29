package main

import (
	"encoding/json"
	"fmt"

	"rios-sim/mechanisms"
)

const (
	entelechiaCharID   = "char_4010_etlchi"
	entelechiaModuleID = "uniequip_003_etlchi"
)

// EntelechiaSourceSpec 声明隐德来希（char_4010_etlchi）的机制来源证据与主战斗循环消费状态。
type EntelechiaSourceSpec struct {
	ConsumerImplemented  bool               `json:"consumer_implemented"`
	Elite                int                `json:"elite"`
	Level                int                `json:"level"`
	Potential            int                `json:"potential"`
	ModuleID             string             `json:"module_id,omitempty"`
	ModuleLevel          int                `json:"module_level"`
	Slot                 int                `json:"slot,omitempty"`
	SkillLevel           int                `json:"skill_level,omitempty"`
	SkillID              string             `json:"skill_id,omitempty"`
	SkillName            string             `json:"skill_name,omitempty"`
	SkillRangeID         string             `json:"skill_range_id,omitempty"`
	SkillRangeAbsCells   [][2]int           `json:"skill_range_abs_cells,omitempty"`
	SkillBlackboard      map[string]float64 `json:"skill_blackboard,omitempty"`
	Talent1StealHP       float64            `json:"talent_1_steal_hp"`
	Talent1StealHPMax    float64            `json:"talent_1_steal_hp_max"`
	Talent1DOTValue      float64            `json:"talent_1_dot_value"`
	Talent1DOTDuration   float64            `json:"talent_1_dot_duration"`
	Talent1RecoveryRatio float64            `json:"talent_1_recovery_ratio,omitempty"`
	Talent1Interval      float64            `json:"talent_1_interval,omitempty"`
	Talent2HealRatio     float64            `json:"talent_2_heal_ratio"`
	Talent2DamageResist  float64            `json:"talent_2_damage_resist"`
	Talent2HPRatio       float64            `json:"talent_2_hp_ratio,omitempty"`
	TraitValue           float64            `json:"trait_value,omitempty"`
	HasExactModuleTalent bool               `json:"has_exact_module_talent,omitempty"`
}

func defaultEntelechiaSource() *EntelechiaSourceSpec {
	return &EntelechiaSourceSpec{
		ConsumerImplemented:  true,
		Elite:                2,
		Level:                60,
		Potential:            1,
		ModuleID:             entelechiaModuleID,
		ModuleLevel:          3,
		Talent1StealHP:       75.0,
		Talent1StealHPMax:    1350.0,
		Talent1DOTValue:      200.0,
		Talent1DOTDuration:   5.0,
		Talent1RecoveryRatio: 0.035,
		Talent1Interval:      1.0,
		Talent2HealRatio:     0.5,
		Talent2DamageResist:  0.1,
		Talent2HPRatio:       0.25,
		TraitValue:           50.0,
		HasExactModuleTalent: true,
	}
}

func buildEntelechiaSourceSpec(st *OperatorStats, slot, skillLevel int) (*EntelechiaSourceSpec, error) {
	if st == nil || st.CharID != entelechiaCharID {
		return nil, nil
	}
	if slot == 0 {
		slot = 1
	}
	if slot < 1 || slot > 3 || st.Elite < 0 || st.Elite > 2 || st.Level < 1 || st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("entelechia source: invalid training or slot (elite=%d level=%d pot=%d slot=%d)", st.Elite, st.Level, st.Potential, slot)
	}
	if slot > st.Elite+1 {
		return nil, fmt.Errorf("entelechia source: slot %d locked at E%d", slot, st.Elite)
	}

	chars, err := cachedExcelRawRecords("entelechia source", "character_table", entelechiaCharID)
	if err != nil {
		return nil, err
	}
	var char struct {
		Trait struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"trait"`
		Talents []json.RawMessage `json:"talents"`
		Skills  []struct {
			SkillID string `json:"skillId"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(chars[entelechiaCharID], &char); err != nil {
		return nil, fmt.Errorf("entelechia source: unmarshal character: %w", err)
	}
	if slot > len(char.Skills) || char.Skills[slot-1].SkillID == "" {
		return nil, fmt.Errorf("entelechia source: skill slot %d unavailable", slot)
	}
	skillID := char.Skills[slot-1].SkillID
	skills, err := cachedExcelRawRecords("entelechia source", "skill_table", skillID)
	if err != nil {
		return nil, err
	}
	var skillData struct {
		Levels []struct {
			Name       string            `json:"name"`
			RangeID    *string           `json:"rangeId"`
			Blackboard []json.RawMessage `json:"blackboard"`
		} `json:"levels"`
	}
	if err := json.Unmarshal(skills[skillID], &skillData); err != nil {
		return nil, fmt.Errorf("entelechia source: unmarshal skill %s: %w", skillID, err)
	}
	if skillLevel < 1 || skillLevel > len(skillData.Levels) {
		return nil, fmt.Errorf("entelechia source: skill %s level %d unavailable", skillID, skillLevel)
	}
	lvl := skillData.Levels[skillLevel-1]
	skillBB := map[string]float64{}
	for k, v := range blackboardOf(lvl.Blackboard) {
		if f, ok := toFloat(v); ok {
			skillBB[k] = f
		}
	}
	rangeID := ""
	if lvl.RangeID != nil {
		rangeID = *lvl.RangeID
	}

	traitValue := 50.0
	if len(char.Trait.Candidates) > 0 {
		var tc struct {
			Blackboard []json.RawMessage `json:"blackboard"`
		}
		if err := json.Unmarshal(char.Trait.Candidates[0], &tc); err == nil {
			traitValue = bbValue(blackboardOf(tc.Blackboard), "value", 50.0)
		}
	}

	out := &EntelechiaSourceSpec{
		ConsumerImplemented: false,
		Elite:               st.Elite,
		Level:               st.Level,
		Potential:           st.Potential,
		ModuleID:            st.Module,
		ModuleLevel:         st.ModuleLevel,
		Slot:                slot,
		SkillLevel:          skillLevel,
		SkillID:             skillID,
		SkillName:           lvl.Name,
		SkillRangeID:        rangeID,
		SkillBlackboard:     skillBB,
		TraitValue:          traitValue,
	}

	for _, t := range resolveTalents(char.Talents, st.Elite, st.Level, st.Potential) {
		switch t.GroupIndex {
		case 0:
			out.Talent1StealHP = bbValue(t.Blackboard, "attack@steal_hp", 0)
			out.Talent1StealHPMax = bbValue(t.Blackboard, "attack@steal_hp_max", 0)
			out.Talent1DOTValue = bbValue(t.Blackboard, "magic_value", 0)
			out.Talent1DOTDuration = bbValue(t.Blackboard, "dot_duration", 0)
			out.Talent1Interval = bbValue(t.Blackboard, "interval", 1.0)
		case 1:
			out.Talent2HPRatio = bbValue(t.Blackboard, "hp_ratio", 0.25)
			out.Talent2HealRatio = bbValue(t.Blackboard, "etlchi_t_2[heal].hp_ratio", 0)
			out.Talent2DamageResist = bbValue(t.Blackboard, "damage_resistance", 0)
		}
	}

	if st.Module == entelechiaModuleID && st.ModuleLevel > 0 {
		if _, err := cachedExcelRawRecords("entelechia source", "battle_equip_table", entelechiaModuleID); err != nil {
			return nil, err
		}
		if exact, err := resolveExactCountModuleTalent(st); err != nil {
			return nil, err
		} else if exact != nil {
			out.HasExactModuleTalent = true
			out.Talent1StealHP = bbValue(exact.Blackboard, "attack@steal_hp", out.Talent1StealHP)
			out.Talent1StealHPMax = bbValue(exact.Blackboard, "attack@steal_hp_max", out.Talent1StealHPMax)
			out.Talent1DOTValue = bbValue(exact.Blackboard, "magic_value", out.Talent1DOTValue)
			out.Talent1DOTDuration = bbValue(exact.Blackboard, "dot_duration", out.Talent1DOTDuration)
			out.Talent1RecoveryRatio = bbValue(exact.Blackboard, "hp_recovery_per_sec_by_max_hp_ratio", out.Talent1RecoveryRatio)
			out.Talent1Interval = bbValue(exact.Blackboard, "interval", out.Talent1Interval)
		}
	}
	out.ConsumerImplemented = true

	return out, nil
}

func attachEntelechiaSkillRange(spec *EntelechiaSourceSpec, direction string, pos [2]int) error {
	if spec == nil || spec.SkillRangeID == "" {
		return nil
	}
	ranges, err := cachedExcelRawRecords("entelechia source", "range_table", spec.SkillRangeID)
	if err != nil {
		return err
	}
	var rd struct {
		Grids []struct {
			Row int `json:"row"`
			Col int `json:"col"`
		} `json:"grids"`
	}
	if err := json.Unmarshal(ranges[spec.SkillRangeID], &rd); err != nil {
		return fmt.Errorf("entelechia source: unmarshal range %s: %w", spec.SkillRangeID, err)
	}
	rel := make([]Cell, 0, len(rd.Grids))
	for _, g := range rd.Grids {
		rel = append(rel, Cell{g.Col, g.Row})
	}
	fp, err := Footprint(rel, direction, pos[0], pos[1])
	if err != nil {
		return err
	}
	abs := make([][2]int, 0, len(fp))
	for _, c := range fp {
		abs = append(abs, [2]int{c[0], c[1]})
	}
	spec.SkillRangeAbsCells = abs
	return nil
}

func entelechiaKnownSkillKeys(slot int) map[string]bool {
	switch slot {
	case 1:
		return map[string]bool{
			"atk_scale": true,
		}
	case 2:
		return map[string]bool{
			"atk_scale": true,
			"interval":  true,
		}
	case 3:
		return map[string]bool{
			"atk":                           true,
			"attack_speed":                  true,
			"attack@max_target":             true,
			"attack@max_hp_scale":           true,
			"attack@def_scale":              true,
			"attack@magic_resistance_scale": true,
		}
	default:
		return nil
	}
}

func entelechiaRemainingGapsFromSpec(source *EntelechiaSourceSpec, opName string, instance int, skillCanActivate bool) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	var gaps []mechanisms.Gap
	if skillCanActivate && source.Slot != 0 {
		known := entelechiaKnownSkillKeys(source.Slot)
		if known == nil {
			gaps = append(gaps, mechanisms.Gap{
				ID:         "entelechia.skill.invalid_slot",
				Status:     "unimplemented",
				Source:     "skill",
				CharID:     entelechiaCharID,
				Operator:   opName,
				SourceID:   source.SkillID,
				SourceName: source.SkillName,
				Key:        fmt.Sprintf("skill:%d", source.Slot),
				Slot:       source.Slot,
				Level:      source.SkillLevel,
				Instance:   instance,
				Reason:     fmt.Sprintf("隐德来希未知技能槽位 %d", source.Slot),
			})
			return gaps
		}
		for k, v := range source.SkillBlackboard {
			if known[k] {
				continue
			}
			gaps = append(gaps, mechanisms.Gap{
				ID:         fmt.Sprintf("entelechia.skill%d.unknown_key.%s", source.Slot, k),
				Status:     "unimplemented",
				Source:     "skill",
				CharID:     entelechiaCharID,
				Operator:   opName,
				SourceID:   source.SkillID,
				SourceName: source.SkillName,
				Key:        k,
				RawValue:   v,
				Slot:       source.Slot,
				Level:      source.SkillLevel,
				Instance:   instance,
				Reason:     fmt.Sprintf("隐德来希技能 %d 存在未登记黑板键 %s", source.Slot, k),
			})
		}
	}
	return gaps
}
