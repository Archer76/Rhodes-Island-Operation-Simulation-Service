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
	out.ConsumerImplemented = out.HasExactModuleNotes && out.RangedDamageNoPenalty

	return out, nil
}

func sakikoRemainingGapsFromSpec(source *SakikoSourceSpec, opName string, instance int, skillCanActivate bool) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	var gaps []mechanisms.Gap
	if !source.HasExactModuleNotes {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "sakiko.talent1.module_required",
			Status:   "unimplemented",
			Source:   "talent",
			CharID:   sakikoCharID,
			Operator: opName,
			SourceID: "talent:0",
			Key:      "module_level",
			RawValue: source.ModuleLevel,
			Instance: instance,
			Reason:   "丰川祥子普通音符与转向碰撞仅消费 2/3 级模组 uniequip_002_oblvns 精确来源；未装配或未解锁时主循环未消费基础音符",
		})
	}
	if skillCanActivate && source.Slot >= 1 && source.Slot <= 3 {
		reasons := map[int]string{
			1: "技能一「新月的苏醒」8 音符阶梯法术伤害与 2 层充能自动释放未在主循环实现",
			2: "技能二「满月的舞会」钢琴/风琴音色切换、穿透及 Fever 二连击未在主循环实现",
			3: "技能三「残月的余响」范围扩大、双音色极值索敌及 Fever 免死未在主循环实现",
		}
		gaps = append(gaps, mechanisms.Gap{
			ID:         fmt.Sprintf("sakiko.skill%d.unimplemented", source.Slot),
			Status:     "unimplemented",
			Source:     "skill",
			CharID:     sakikoCharID,
			Operator:   opName,
			SourceID:   source.SkillID,
			SourceName: source.SkillName,
			Key:        fmt.Sprintf("skill:%d", source.Slot),
			Slot:       source.Slot,
			Level:      source.SkillLevel,
			Instance:   instance,
			Reason:     reasons[source.Slot],
		})
	}
	return gaps
}
