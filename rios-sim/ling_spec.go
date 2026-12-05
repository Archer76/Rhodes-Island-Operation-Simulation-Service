package main

import (
	"encoding/json"
	"fmt"
	"rios-sim/mechanisms"
)

const lingCharID = "char_2023_ling"
const lingModuleID = "uniequip_002_ling"

const (
	lingTokenSoul1 = "token_10020_ling_soul1" // “清平” (S1)
	lingTokenSoul2 = "token_10020_ling_soul2" // “逍遥” (S2)
	lingTokenSoul3 = "token_10020_ling_soul3" // “弦惊” (S3)
)

type LingSourceLevel struct {
	ID    string          `json:"id"`
	Level int             `json:"level"`
	Raw   json.RawMessage `json:"raw"`
}

type LingTalentSource struct {
	Group     int             `json:"group"`
	Candidate int             `json:"candidate"`
	Raw       json.RawMessage `json:"raw"`
}

type LingSourceSpec struct {
	ConsumerImplemented bool                       `json:"consumer_implemented"`
	Elite               int                        `json:"elite"`
	Level               int                        `json:"level"`
	Potential           int                        `json:"potential"`
	Slot                int                        `json:"slot"`
	SkillLevel          int                        `json:"skill_level"`
	Talents             []LingTalentSource         `json:"talents"`
	OperatorSkill       LingSourceLevel            `json:"operator_skill"`
	TokenKey            string                     `json:"token_key"`
	TokenSkill          LingSourceLevel            `json:"token_skill"`
	RawSlot             json.RawMessage            `json:"raw_slot"`
	Module              *LingSourceLevel           `json:"module,omitempty"`
	Evidence            map[string]json.RawMessage `json:"evidence"`
	UserRulings         map[string]string          `json:"user_rulings"`
	Unresolved          []string                   `json:"unresolved"`
}

func lingRawRecords(table string, ids ...string) (map[string]json.RawMessage, error) {
	return cachedExcelRawRecords("ling source", table, ids...)
}

func lingSourceLevel(id string, level int, raw json.RawMessage, field string) (LingSourceLevel, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return LingSourceLevel{}, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(fields[field], &rows); err != nil {
		return LingSourceLevel{}, err
	}
	if level < 1 || level > len(rows) {
		return LingSourceLevel{}, fmt.Errorf("ling source: %s %s level %d unavailable", id, field, level)
	}
	return LingSourceLevel{ID: id, Level: level, Raw: append(json.RawMessage(nil), rows[level-1]...)}, nil
}

func buildLingSourceSpec(st *OperatorStats, slot, skillLevel int) (*LingSourceSpec, error) {
	if st.CharID != lingCharID {
		return nil, nil
	}
	if slot == 0 {
		slot = 1
	}
	if slot < 1 || slot > 3 || st.Elite < 0 || st.Elite > 2 || st.Level < 1 || st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("ling source: invalid training or slot")
	}
	if slot > st.Elite+1 {
		return nil, fmt.Errorf("ling source: slot %d locked at E%d", slot, st.Elite)
	}

	chars, err := lingRawRecords("character_table", lingCharID, lingTokenSoul1, lingTokenSoul2, lingTokenSoul3)
	if err != nil {
		return nil, err
	}
	skills, err := lingRawRecords("skill_table", "skchr_ling_1", "skchr_ling_2", "skchr_ling_3", "sktok_ling_soul1", "sktok_ling_soul2", "sktok_ling_soul3")
	if err != nil {
		return nil, err
	}

	var char struct {
		Skills []json.RawMessage `json:"skills"`
		Talents []struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"talents"`
	}
	if err := json.Unmarshal(chars[lingCharID], &char); err != nil {
		return nil, err
	}
	if slot > len(char.Skills) {
		return nil, fmt.Errorf("ling source: slot %d unavailable", slot)
	}

	var skillRef struct {
		SkillID          string `json:"skillId"`
		OverrideTokenKey string `json:"overrideTokenKey"`
	}
	if err := json.Unmarshal(char.Skills[slot-1], &skillRef); err != nil {
		return nil, err
	}
	rawSkill, ok := skills[skillRef.SkillID]
	if !ok {
		return nil, fmt.Errorf("ling source: missing skill %s", skillRef.SkillID)
	}
	selectedSkill, err := lingSourceLevel(skillRef.SkillID, skillLevel, rawSkill, "levels")
	if err != nil {
		return nil, err
	}

	// 对应召唤物专属技能
	tokenSkillID := fmt.Sprintf("sktok_ling_soul%d", slot)
	rawTokenSkill, ok := skills[tokenSkillID]
	if !ok {
		return nil, fmt.Errorf("ling source: missing token skill %s", tokenSkillID)
	}
	selectedTokenSkill, err := lingSourceLevel(tokenSkillID, skillLevel, rawTokenSkill, "levels")
	if err != nil {
		return nil, err
	}

	out := &LingSourceSpec{
		Elite:               st.Elite,
		Level:               st.Level,
		Potential:           st.Potential,
		Slot:                slot,
		SkillLevel:          skillLevel,
		TokenKey:            skillRef.OverrideTokenKey,
		RawSlot:             char.Skills[slot-1],
		Evidence:            map[string]json.RawMessage{},
		UserRulings:         map[string]string{},
		ConsumerImplemented: true,
	}
	out.Evidence[lingCharID] = chars[lingCharID]
	out.Evidence[lingTokenSoul1] = chars[lingTokenSoul1]
	out.Evidence[lingTokenSoul2] = chars[lingTokenSoul2]
	out.Evidence[lingTokenSoul3] = chars[lingTokenSoul3]
	for k, v := range skills {
		out.Evidence[k] = v
	}
	out.OperatorSkill = selectedSkill
	out.TokenSkill = selectedTokenSkill

	// 天赋解析
	for gIdx, group := range char.Talents {
		var selectedCand int = -1
		var selectedRaw json.RawMessage
		for cIdx, candRaw := range group.Candidates {
			var cand struct {
				UnlockCondition struct {
					Phase string `json:"phase"`
					Level int    `json:"level"`
				} `json:"unlockCondition"`
				RequiredPotentialRank int `json:"requiredPotentialRank"`
			}
			if err := json.Unmarshal(candRaw, &cand); err != nil {
				return nil, err
			}
			pReq := 0
			switch cand.UnlockCondition.Phase {
			case "PHASE_1":
				pReq = 1
			case "PHASE_2":
				pReq = 2
			}
			if st.Elite >= pReq && st.Level >= cand.UnlockCondition.Level && (st.Potential-1) >= cand.RequiredPotentialRank {
				selectedCand = cIdx
				selectedRaw = candRaw
			}
		}
		if selectedCand >= 0 {
			out.Talents = append(out.Talents, LingTalentSource{
				Group:     gIdx,
				Candidate: selectedCand,
				Raw:       selectedRaw,
			})
		}
	}

	// 模组解析
	if st.Module == lingModuleID && st.ModuleLevel > 0 {
		battleEquip, err := lingRawRecords("battle_equip_table", lingModuleID)
		if err != nil {
			return nil, err
		}
		out.Evidence[lingModuleID] = battleEquip[lingModuleID]
		modLvl, err := lingSourceLevel(lingModuleID, st.ModuleLevel, battleEquip[lingModuleID], "phases")
		if err != nil {
			return nil, err
		}
		out.Module = &modLvl
	}

	return out, nil
}

// lingRemainingGapsFromSpec 核定令（char_2023_ling）的配置解码、未知黑板键与 M-X1 召唤物落位缺口。
func lingRemainingGapsFromSpec(source *LingSourceSpec, opName string, instance int) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	cfg, err := decodeLingRuntimeConfig(source)
	if err != nil {
		return []mechanisms.Gap{{
			ID:       "ling.config.decode",
			Status:   "incomplete",
			Source:   "skill",
			Operator: opName,
			CharID:   lingCharID,
			Key:      "error",
			Slot:     source.Slot,
			Level:    source.SkillLevel,
			Instance: instance,
			Reason:   fmt.Sprintf("令的配置解码失败：%v", err),
		}}
	}
	var gaps []mechanisms.Gap
	for _, key := range cfg.UnusedKeys {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "ling.unknown_key." + key,
			Status:   "unidentified",
			Source:   "skill",
			Operator: opName,
			CharID:   lingCharID,
			SourceID: source.OperatorSkill.ID,
			Key:      key,
			Slot:     cfg.Slot,
			Level:    cfg.SkillLevel,
			Instance: instance,
			Reason:   "令的该黑板键没有运行期消费者；未消费即具名登记，不作静默忽略",
		})
	}

	talentSourceID := "talent:0:0"
	for _, t := range source.Talents {
		if t.Group == 0 {
			talentSourceID = fmt.Sprintf("talent:%d:%d", t.Group, t.Candidate)
			break
		}
	}
	gaps = append(gaps, mechanisms.Gap{
		ID:         "ling.token.deploy",
		Status:     "unimplemented",
		Source:     "talent",
		Operator:   opName,
		CharID:     lingCharID,
		SourceID:   talentSourceID,
		SourceName: "挑灯问梦",
		Key:        "tokenKey",
		RawValue:   cfg.TokenKey,
		Slot:       cfg.Slot,
		Level:      cfg.SkillLevel,
		Instance:   instance,
		Reason:     fmt.Sprintf("第一天赋「挑灯问梦」与召唤师特性依赖通用召唤物框架（M-X1）在 PlayPlan 外执行召唤物（%s）独立选位部署、阻挡与承伤实体生命周期；当前生产路径尚无 M-X1 召唤物落位入口，按零近似原则具名拒判", cfg.TokenKey),
	})

	switch cfg.Slot {
	case 1:
		gaps = append(gaps, mechanisms.Gap{
			ID:         "ling.skill1.token_deploy",
			Status:     "unimplemented",
			Source:     "skill",
			Operator:   opName,
			CharID:     lingCharID,
			SourceID:   source.OperatorSkill.ID,
			SourceName: "重进酒",
			Key:        "overrideTokenKey",
			RawValue:   cfg.TokenKey,
			Slot:       1,
			Level:      cfg.SkillLevel,
			Instance:   instance,
			Reason:     "技能一「重进酒」依赖通用召唤物框架（M-X1）部署近战召唤物清平（token_10020_ling_soul1）并应用场上召唤物攻速/法伤协同；当前生产路径尚无 M-X1 召唤物落位入口，按零近似原则具名拒判",
		})
	case 2:
		gaps = append(gaps, mechanisms.Gap{
			ID:         "ling.skill2.token_deploy",
			Status:     "unimplemented",
			Source:     "skill",
			Operator:   opName,
			CharID:     lingCharID,
			SourceID:   source.OperatorSkill.ID,
			SourceName: "笑鸣瑟",
			Key:        "overrideTokenKey",
			RawValue:   cfg.TokenKey,
			Slot:       2,
			Level:      cfg.SkillLevel,
			Instance:   instance,
			Reason:     "技能二「笑鸣瑟」依赖通用召唤物框架（M-X1）部署远程召唤物逍遥（token_10020_ling_soul2）参与协同打击及半血回收结算；当前生产路径尚无 M-X1 召唤物落位入口，按零近似原则具名拒判",
		})
	case 3:
		gaps = append(gaps, mechanisms.Gap{
			ID:         "ling.skill3.token_deploy",
			Status:     "unimplemented",
			Source:     "skill",
			Operator:   opName,
			CharID:     lingCharID,
			SourceID:   source.OperatorSkill.ID,
			SourceName: "宁作吾",
			Key:        "overrideTokenKey",
			RawValue:   cfg.TokenKey,
			Slot:       3,
			Level:      cfg.SkillLevel,
			Instance:   instance,
			Reason:     "技能三「宁作吾」依赖通用召唤物框架（M-X1）部署近战召唤物弦惊（token_10020_ling_soul3）、按攻击范围相交触发高级形态合体并执行周围四格脉冲；当前生产路径尚无 M-X1 召唤物落位入口，按零近似原则具名拒判",
		})
	}
	return gaps
}
