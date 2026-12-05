package main

import (
	"encoding/json"
	"fmt"

	"rios-sim/mechanisms"
)

const (
	sakikoCharID   = "char_4182_oblvns"
	sakikoModuleID = "uniequip_002_oblvns"
)

// SakikoSourceSpec 声明丰川祥子（char_4182_oblvns）的机制来源证据与主战斗循环消费状态。
type SakikoSourceSpec struct {
	ConsumerImplemented       bool               `json:"consumer_implemented"`
	Elite                     int                `json:"elite"`
	Level                     int                `json:"level"`
	Potential                 int                `json:"potential"`
	ModuleID                  string             `json:"module_id,omitempty"`
	ModuleLevel               int                `json:"module_level"`
	Slot                      int                `json:"slot,omitempty"`
	SkillLevel                int                `json:"skill_level,omitempty"`
	SkillID                   string             `json:"skill_id,omitempty"`
	SkillName                 string             `json:"skill_name,omitempty"`
	SkillRangeID              string             `json:"skill_range_id,omitempty"`
	SkillRangeAbsCells        [][2]int           `json:"skill_range_abs_cells,omitempty"`
	SkillDuration             float64            `json:"skill_duration,omitempty"`
	SkillSPCost               float64            `json:"skill_sp_cost,omitempty"`
	SkillInitSP               float64            `json:"skill_init_sp,omitempty"`
	SkillMaxCharge            int                `json:"skill_max_charge,omitempty"`
	SkillBlackboard           map[string]float64 `json:"skill_blackboard,omitempty"`
	MaxNoteCount              int                `json:"max_note_count"`
	DefPenetrateRatio         float64            `json:"def_penetrate_ratio"`
	MagicResistPenetrateRatio float64            `json:"magic_resist_penetrate_ratio"`
	NoteDelay                 float64            `json:"note_delay"`
	AttackAngle               float64            `json:"attack_angle"`
	RangedDamageNoPenalty     bool               `json:"ranged_damage_no_penalty"`
	HasExactModuleNotes       bool               `json:"has_exact_module_notes,omitempty"`
	Talent2FeverCount         float64            `json:"talent_2_fever_count,omitempty"`
	Talent2AttackSpeed        float64            `json:"talent_2_attack_speed,omitempty"`
}

func defaultSakikoSource() *SakikoSourceSpec {
	return &SakikoSourceSpec{
		ConsumerImplemented:       true,
		Elite:                     2,
		Level:                     60,
		Potential:                 1,
		ModuleID:                  sakikoModuleID,
		ModuleLevel:               3,
		MaxNoteCount:              12,
		DefPenetrateRatio:         0.05,
		MagicResistPenetrateRatio: 0.025,
		NoteDelay:                 1.0,
		AttackAngle:               20.0,
		RangedDamageNoPenalty:     true,
		HasExactModuleNotes:       true,
	}
}

func buildSakikoSourceSpec(st *OperatorStats, slot, skillLevel int) (*SakikoSourceSpec, error) {
	if st == nil || st.CharID != sakikoCharID {
		return nil, nil
	}
	if slot == 0 {
		slot = 1
	}
	if slot < 1 || slot > 3 || st.Elite < 0 || st.Elite > 2 || st.Level < 1 || st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("sakiko source: invalid training or slot (elite=%d level=%d pot=%d slot=%d)", st.Elite, st.Level, st.Potential, slot)
	}
	if slot > st.Elite+1 {
		return nil, fmt.Errorf("sakiko source: slot %d locked at E%d", slot, st.Elite)
	}

	chars, err := cachedExcelRawRecords("sakiko source", "character_table", sakikoCharID)
	if err != nil {
		return nil, err
	}
	var char struct {
		Talents []json.RawMessage `json:"talents"`
		Skills  []struct {
			SkillID string `json:"skillId"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(chars[sakikoCharID], &char); err != nil {
		return nil, fmt.Errorf("sakiko source: unmarshal character: %w", err)
	}
	if slot > len(char.Skills) || char.Skills[slot-1].SkillID == "" {
		return nil, fmt.Errorf("sakiko source: skill slot %d unavailable", slot)
	}
	skillID := char.Skills[slot-1].SkillID
	skills, err := cachedExcelRawRecords("sakiko source", "skill_table", skillID)
	if err != nil {
		return nil, err
	}
	var skillData struct {
		Levels []struct {
			Name       string            `json:"name"`
			RangeID    *string           `json:"rangeId"`
			Duration   float64           `json:"duration"`
			SPData     struct {
				SPCost        int `json:"spCost"`
				InitSP        int `json:"initSp"`
				MaxChargeTime int `json:"maxChargeTime"`
			} `json:"spData"`
			Blackboard []json.RawMessage `json:"blackboard"`
		} `json:"levels"`
	}
	if err := json.Unmarshal(skills[skillID], &skillData); err != nil {
		return nil, fmt.Errorf("sakiko source: unmarshal skill %s: %w", skillID, err)
	}
	if skillLevel < 1 || skillLevel > len(skillData.Levels) {
		return nil, fmt.Errorf("sakiko source: skill %s level %d unavailable", skillID, skillLevel)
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

	out := &SakikoSourceSpec{
		ConsumerImplemented: true,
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
		SkillDuration:       lvl.Duration,
		SkillSPCost:         float64(lvl.SPData.SPCost),
		SkillInitSP:         float64(lvl.SPData.InitSP),
		SkillMaxCharge:      lvl.SPData.MaxChargeTime,
		SkillBlackboard:     skillBB,
	}

	for _, t := range resolveTalents(char.Talents, st.Elite, st.Level, st.Potential) {
		switch t.GroupIndex {
		case 0:
			out.MaxNoteCount = int(bbValue(t.Blackboard, "max_cnt", 0))
			out.DefPenetrateRatio = bbValue(t.Blackboard, "def_penetrate_ratio", 0)
			out.MagicResistPenetrateRatio = bbValue(t.Blackboard, "magic_resist_penetrate_ratio", 0)
			out.NoteDelay = bbValue(t.Blackboard, "delay", 0)
			out.AttackAngle = bbValue(t.Blackboard, "attack@angle", 0)
		case 1:
			out.Talent2FeverCount = bbValue(t.Blackboard, "cnt", 0)
			out.Talent2AttackSpeed = bbValue(t.Blackboard, "attack_speed", 0)
		}
	}

	if st.Module == sakikoModuleID && st.ModuleLevel > 0 {
		if _, err := cachedExcelRawRecords("sakiko source", "battle_equip_table", sakikoModuleID); err != nil {
			return nil, err
		}
		if exact, err := resolveExactCountModuleTalent(st); err != nil {
			return nil, err
		} else if exact != nil {
			out.HasExactModuleNotes = true
			out.MaxNoteCount = int(bbValue(exact.Blackboard, "max_cnt", float64(out.MaxNoteCount)))
			out.DefPenetrateRatio = bbValue(exact.Blackboard, "def_penetrate_ratio", out.DefPenetrateRatio)
			out.MagicResistPenetrateRatio = bbValue(exact.Blackboard, "magic_resist_penetrate_ratio", out.MagicResistPenetrateRatio)
			out.NoteDelay = bbValue(exact.Blackboard, "delay", out.NoteDelay)
			out.AttackAngle = bbValue(exact.Blackboard, "attack@angle", out.AttackAngle)
		}
		if exemption, err := sakikoSkillRangedExemption(st); err != nil {
			return nil, err
		} else if exemption != nil {
			out.RangedDamageNoPenalty = true
		}
	}
	out.ConsumerImplemented = true

	return out, nil
}

// attachSakikoSkillRange 将祥子技能 rangeId（如 S3 3-21）折算为绝对格并缓存。
func attachSakikoSkillRange(spec *SakikoSourceSpec, direction string, pos [2]int) error {
	if spec == nil || spec.SkillRangeID == "" {
		return nil
	}
	tbl, err := LoadRangeTable()
	if err != nil {
		return err
	}
	rel, ok := tbl[spec.SkillRangeID]
	if !ok {
		return fmt.Errorf("sakiko spec: unknown skill range %s", spec.SkillRangeID)
	}
	fp, err := Footprint(rel, direction, pos[0], pos[1])
	if err != nil {
		return fmt.Errorf("sakiko spec: skill range %s: %w", spec.SkillRangeID, err)
	}
	out := make([][2]int, 0, len(fp))
	seen := map[[2]int]bool{}
	for _, c := range fp {
		v := [2]int{c[0], c[1]}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sortRangeCells(out)
	spec.SkillRangeAbsCells = out
	return nil
}

func sakikoKnownSkillBlackboardKeys(slot int) map[string]bool {
	switch slot {
	case 1:
		return map[string]bool{
			"atk_scale": true, "atk_scale_2": true, "atk_scale_3": true, "atk_scale_4": true,
			"atk_scale_5": true, "atk_scale_6": true, "atk_scale_7": true, "atk_scale_8": true,
			"angle": true,
		}
	case 2:
		return map[string]bool{
			"attack@atk": true, "attack@attack_speed": true, "attack@passby_delay": true,
		}
	case 3:
		return map[string]bool{
			"attack@atk_scale": true, "attack@attack_speed": true,
		}
	default:
		return nil
	}
}

func sakikoRemainingGapsFromSpec(source *SakikoSourceSpec, opName string, instance int, skillCanActivate bool) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	var gaps []mechanisms.Gap
	if source.Slot >= 1 && source.Slot <= 3 && len(source.SkillBlackboard) > 0 {
		known := sakikoKnownSkillBlackboardKeys(source.Slot)
		for k, v := range source.SkillBlackboard {
			if known[k] {
				continue
			}
			gaps = append(gaps, mechanisms.Gap{
				ID:         "sakiko.skill.unknown_key." + k,
				Status:     "unidentified",
				Source:     "skill",
				CharID:     sakikoCharID,
				Operator:   opName,
				SourceID:   source.SkillID,
				SourceName: source.SkillName,
				Key:        k,
				RawValue:   v,
				Slot:       source.Slot,
				Level:      source.SkillLevel,
				Instance:   instance,
				Reason:     "丰川祥子技能黑板出现未登记键，须人工核查后接入主循环",
			})
		}
	}
	return gaps
}
