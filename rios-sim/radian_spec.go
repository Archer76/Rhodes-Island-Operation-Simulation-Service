package main

import (
	"encoding/json"
	"fmt"
	"rios-sim/mechanisms"
)

const radianCharID = "char_4195_radian"

const (
	radianTokenTower1 = "token_10051_radian_tower1" // 戴乌 (S1)
	radianTokenTower2 = "token_10052_radian_tower2" // 鳞地 (S2)
	radianTokenTower3 = "token_10053_radian_tower3" // 棱镜塔 (S3)
)

type RadianSourceLevel struct {
	ID    string          `json:"id"`
	Level int             `json:"level"`
	Raw   json.RawMessage `json:"raw"`
}

type RadianTalentSource struct {
	Group     int             `json:"group"`
	Candidate int             `json:"candidate"`
	Raw       json.RawMessage `json:"raw"`
}

type RadianSourceSpec struct {
	ConsumerImplemented bool                       `json:"consumer_implemented"`
	Elite               int                        `json:"elite"`
	Level               int                        `json:"level"`
	Potential           int                        `json:"potential"`
	Slot                int                        `json:"slot"`
	SkillLevel          int                        `json:"skill_level"`
	Talents             []RadianTalentSource       `json:"talents"`
	OperatorSkill       RadianSourceLevel          `json:"operator_skill"`
	TokenKey            string                     `json:"token_key"`
	TokenSkill          RadianSourceLevel          `json:"token_skill"`
	RawSlot             json.RawMessage            `json:"raw_slot"`
	Module              *RadianSourceLevel         `json:"module,omitempty"`
	Evidence            map[string]json.RawMessage `json:"evidence"`
	UserRulings         map[string]string          `json:"user_rulings"`
	Unresolved          []string                   `json:"unresolved"`
}

func radianRawRecords(table string, ids ...string) (map[string]json.RawMessage, error) {
	return cachedExcelRawRecords("radian source", table, ids...)
}

func radianSourceLevel(id string, level int, raw json.RawMessage, field string) (RadianSourceLevel, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return RadianSourceLevel{}, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(fields[field], &rows); err != nil {
		return RadianSourceLevel{}, err
	}
	if level < 1 || level > len(rows) {
		return RadianSourceLevel{}, fmt.Errorf("radian source: %s %s level %d unavailable", id, field, level)
	}
	return RadianSourceLevel{ID: id, Level: level, Raw: append(json.RawMessage(nil), rows[level-1]...)}, nil
}

func buildRadianSourceSpec(st *OperatorStats, slot, skillLevel int) (*RadianSourceSpec, error) {
	if st == nil || st.CharID != radianCharID {
		return nil, nil
	}
	if slot == 0 {
		slot = 1
	}
	if slot < 1 || slot > 3 || st.Elite < 0 || st.Elite > 2 || st.Level < 1 || st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("radian source: invalid training or slot")
	}
	if slot > st.Elite+1 {
		return nil, fmt.Errorf("radian source: slot %d locked at E%d", slot, st.Elite)
	}

	chars, err := radianRawRecords("character_table", radianCharID, radianTokenTower1, radianTokenTower2, radianTokenTower3)
	if err != nil {
		return nil, err
	}
	skills, err := radianRawRecords("skill_table", "skchr_radian_1", "skchr_radian_2", "skchr_radian_3", "sktok_radian_1", "sktok_radian_2", "sktok_radian_3")
	if err != nil {
		return nil, err
	}

	var char struct {
		Skills []json.RawMessage `json:"skills"`
		Talents []struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"talents"`
	}
	if err := json.Unmarshal(chars[radianCharID], &char); err != nil {
		return nil, err
	}
	if slot > len(char.Skills) {
		return nil, fmt.Errorf("radian source: slot %d unavailable", slot)
	}

	var skillRef struct {
		SkillID          string `json:"skillId"`
		OverrideTokenKey string `json:"overrideTokenKey"`
	}
	if err := json.Unmarshal(char.Skills[slot-1], &skillRef); err != nil {
		return nil, err
	}
	// overrideTokenKey 对应技能装配的召唤物
	tokenKey := skillRef.OverrideTokenKey
	if tokenKey == "" {
		switch slot {
		case 1:
			tokenKey = radianTokenTower1
		case 2:
			tokenKey = radianTokenTower2
		case 3:
			tokenKey = radianTokenTower3
		}
	}

	rawSkill, ok := skills[skillRef.SkillID]
	if !ok {
		return nil, fmt.Errorf("radian source: missing skill %s", skillRef.SkillID)
	}
	selectedSkill, err := radianSourceLevel(skillRef.SkillID, skillLevel, rawSkill, "levels")
	if err != nil {
		return nil, err
	}

	// 对应召唤物技能 sktok_radian_1 / 2 / 3
	tokenSkillID := fmt.Sprintf("sktok_radian_%d", slot)
	rawTokenSkill, ok := skills[tokenSkillID]
	if !ok {
		return nil, fmt.Errorf("radian source: missing token skill %s", tokenSkillID)
	}
	selectedTokenSkill, err := radianSourceLevel(tokenSkillID, skillLevel, rawTokenSkill, "levels")
	if err != nil {
		return nil, err
	}

	out := &RadianSourceSpec{
		Elite:               st.Elite,
		Level:               st.Level,
		Potential:           st.Potential,
		Slot:                slot,
		SkillLevel:          skillLevel,
		TokenKey:            tokenKey,
		RawSlot:             char.Skills[slot-1],
		Evidence:            map[string]json.RawMessage{},
		UserRulings:         map[string]string{},
		ConsumerImplemented: true,
	}
	out.Evidence[radianCharID] = chars[radianCharID]
	out.Evidence[radianTokenTower1] = chars[radianTokenTower1]
	out.Evidence[radianTokenTower2] = chars[radianTokenTower2]
	out.Evidence[radianTokenTower3] = chars[radianTokenTower3]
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
			out.Talents = append(out.Talents, RadianTalentSource{
				Group:     gIdx,
				Candidate: selectedCand,
				Raw:       selectedRaw,
			})
		}
	}

	return out, nil
}

// radianRemainingGapsFromSpec 校验电弧配置解码、未知黑板键以及受 M-X1 阻塞的召唤塔落位子机制。
func radianRemainingGapsFromSpec(source *RadianSourceSpec, opName string, instance int) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	cfg, err := decodeRadianRuntimeConfig(source)
	if err != nil {
		return []mechanisms.Gap{{
			ID:       "radian.config.decode",
			Status:   "incomplete",
			Source:   "skill",
			CharID:   radianCharID,
			Operator: opName,
			Key:      "error",
			Instance: instance,
			Reason:   fmt.Sprintf("电弧的配置解码失败：%v", err),
		}}
	}
	var gaps []mechanisms.Gap
	add := func(id, src, sourceID, key string, rawVal any, status, reason string) {
		gaps = append(gaps, mechanisms.Gap{
			ID:       id,
			Status:   status,
			Source:   src,
			CharID:   radianCharID,
			Operator: opName,
			SourceID: sourceID,
			Key:      key,
			RawValue: rawVal,
			Slot:     cfg.Slot,
			Level:    cfg.SkillLevel,
			Instance: instance,
			Reason:   reason,
		})
	}
	for _, key := range cfg.UnusedKeys {
		add("radian.unknown_key."+key, "skill", source.OperatorSkill.ID, key, nil, "unidentified",
			"电弧的该黑板键没有运行期消费者；未消费即具名登记，不作静默忽略")
	}

	t1SourceID := "talent:0:0"
	for _, t := range source.Talents {
		if t.Group == 0 {
			t1SourceID = fmt.Sprintf("talent:%d:%d", t.Group, t.Candidate)
			break
		}
	}
	add("radian.talent1.token_deploy", "talent", t1SourceID, "cnt", cfg.InventoryMax, "unimplemented",
		"第一天赋「卡带里的灵感」依赖通用召唤物框架（M-X1）在 PlayPlan 指定格位与朝向部署电弧召唤塔并承担独立生命、受击与阻挡实体；当前生产路径尚无 M-X1 召唤物落位入口，按零近似原则具名拒判")

	switch cfg.Slot {
	case 1:
		add("radian.skill1.token_deploy", "skill", source.OperatorSkill.ID, "overrideTokenKey", cfg.TokenKey, "unimplemented",
			"技能一「律动线」依赖通用召唤物框架（M-X1）在近战位部署戴乌（token_10051_radian_tower1）并承担独立阻挡、受击与屏障协同，当前生产路径尚无 M-X1 召唤物落位入口；按零近似原则具名拒判，绝不静默近似")
	case 2:
		add("radian.skill2.token_deploy", "skill", source.OperatorSkill.ID, "overrideTokenKey", cfg.TokenKey, "unimplemented",
			"技能二「环形鳞地」依赖通用召唤物框架（M-X1）在近战位部署鳞地（token_10052_radian_tower2）并发射多发/延长飞行距离子弹，当前生产路径尚无 M-X1 召唤物落位入口；按零近似原则具名拒判，绝不静默近似")
	case 3:
		add("radian.skill3.token_deploy", "skill", source.OperatorSkill.ID, "overrideTokenKey", cfg.TokenKey, "unimplemented",
			"技能三「手牵手」依赖通用召唤物框架（M-X1）在高台部署棱镜塔（token_10053_radian_tower3）并执行范围内塔间协同攻击，当前生产路径尚无 M-X1 召唤物落位入口；按零近似原则具名拒判，绝不静默近似")
	}
	return gaps
}
