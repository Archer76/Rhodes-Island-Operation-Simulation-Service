package main

import (
	"encoding/json"
	"fmt"
	"sort"
)

// OxiRuntimeConfig 将塔露拉的所有机制黑板键映射为强类型配置。
// 数值全部提取自 spec 中的原始 RawMessage，严禁硬编码。
type OxiRuntimeConfig struct {
	// 第一天赋「绝不妥协」
	T1ArcaneIdleDelay    float64 `json:"t1_arcane_idle_delay"`
	T1ArcaneStepInterval float64 `json:"t1_arcane_step_interval"`
	T1ArcaneStep         float64 `json:"t1_arcane_step"`
	T1ArcaneMax          float64 `json:"t1_arcane_max"`
	T1EpDamageRatio      float64 `json:"t1_ep_damage_ratio"`

	// 第二天赋「我即火焰」
	T2Unlocked      bool    `json:"t2_unlocked"`
	T2FieldDuration float64 `json:"t2_field_duration"`
	T2FieldInterval float64 `json:"t2_field_interval"`
	T2FieldAtkScale float64 `json:"t2_field_atk_scale"`
	T2MaxCount      int     `json:"t2_max_count"`

	// 技能槽与通用属性
	Slot         int     `json:"slot"`
	SkillLevel   int     `json:"skill_level"`
	SPType       string  `json:"sp_type"`
	SPCost       int     `json:"sp_cost"`
	InitSP       int     `json:"init_sp"`
	MaxCharge    int     `json:"max_charge"`
	Duration     float64 `json:"duration"`
	SkillRangeID string  `json:"skill_range_id"`

	// 技能 1「照霎白夜」
	S1AtkScale float64 `json:"s1_atk_scale"`
	S1Fear     float64 `json:"s1_fear"`

	// 技能 2「阂断骤雪」
	S2SkillDuration      float64 `json:"s2_skill_duration"`
	S2DamageRemaining    float64 `json:"s2_damage_remaining_scale"`
	S2DamageResistance   float64 `json:"s2_damage_resistance"`
	S2ShelterHoldDur     float64 `json:"s2_shelter_hold_duration"`
	S2RetaliateAtkScale  float64 `json:"s2_retaliate_atk_scale"`
	S2HealRatio          float64 `json:"s2_heal_ratio"`
	S2Atk                float64 `json:"s2_atk"`
	S2Def                float64 `json:"s2_def"`
	S2MaxStackCnt        int     `json:"s2_max_stack_cnt"`
	S2StackDuration      float64 `json:"s2_stack_duration"`
	S2AbilityRangeRadius float64 `json:"s2_ability_range_radius"`
	S2BuffedAtkScale     float64 `json:"s2_buffed_attack_atk_scale"`

	// 技能 3「日冕重烈」
	S3Atk                 float64 `json:"s3_atk"`
	S3HeatwaveAtkScale    float64 `json:"s3_heatwave_atk_scale"`
	S3NormalInterval      float64 `json:"s3_normal_interval"`
	S3OverloadInterval    float64 `json:"s3_overload_interval"`
	S3WaveSpeed           float64 `json:"s3_wave_speed"`
	S3NormalHalfWidth     float64 `json:"s3_normal_half_width"`
	S3OverloadHalfWidth   float64 `json:"s3_overload_half_width"`
	S3ProjectileRange     float64 `json:"s3_projectile_range"`
	S3RangeRadius         float64 `json:"s3_range_radius"`
	S3RandomBirthDelay    float64 `json:"s3_random_birth_delay"`
	S3WaveExitDistance    float64 `json:"s3_wave_exit_distance"`
	S3SameWaveRepeatScale float64 `json:"s3_same_wave_repeat_damage_scale"`

	// 确定性随机数 Seed
	RNGSeed uint64 `json:"rng_seed"`

	// 键审计
	ConsumedKeys []string `json:"consumed_keys"`
	UnusedKeys   []string `json:"unused_keys"`
	Unresolved   []string `json:"unresolved"`
}

func decodeOxiRuntimeConfig(s *OxiSourceSpec) (*OxiRuntimeConfig, error) {
	if s == nil {
		return nil, fmt.Errorf("oxi config: source spec is nil")
	}

	cfg := &OxiRuntimeConfig{
		Slot:         s.Slot,
		SkillLevel:   s.SkillLevel,
		RNGSeed:      s.RNGSeed,
		ConsumedKeys: make([]string, 0),
		UnusedKeys:   make([]string, 0),
	}
	if cfg.RNGSeed == 0 {
		cfg.RNGSeed = defaultProbRNGSeed
	}

	consumed := make(map[string]bool)

	// 1. 解析天赋
	for _, t := range s.Talents {
		var cand struct {
			Blackboard json.RawMessage `json:"blackboard"`
		}
		if err := json.Unmarshal(t.Raw, &cand); err != nil {
			return nil, fmt.Errorf("oxi config: failed to unmarshal talent group %d: %w", t.Group, err)
		}
		nums, strs, err := parseRawBlackboard(cand.Blackboard)
		if err != nil {
			return nil, fmt.Errorf("oxi config: failed to parse talent group %d blackboard: %w", t.Group, err)
		}
		if t.Group == 0 {
			for k, v := range nums {
				switch k {
				case "arcane_idle_delay":
					cfg.T1ArcaneIdleDelay = v
					consumed["talent.0.arcane_idle_delay"] = true
				case "arcane_step_interval":
					cfg.T1ArcaneStepInterval = v
					consumed["talent.0.arcane_step_interval"] = true
				case "arcane_step":
					cfg.T1ArcaneStep = v
					consumed["talent.0.arcane_step"] = true
				case "arcane_max":
					cfg.T1ArcaneMax = v
					consumed["talent.0.arcane_max"] = true
				case "ep_damage_ratio":
					cfg.T1EpDamageRatio = v
					consumed["talent.0.ep_damage_ratio"] = true
				default:
					cfg.UnusedKeys = append(cfg.UnusedKeys, "talent.0."+k)
				}
			}
			for k := range strs {
				cfg.UnusedKeys = append(cfg.UnusedKeys, "talent.0."+k)
			}
		} else if t.Group == 1 {
			cfg.T2Unlocked = true
			for k, v := range nums {
				switch k {
				case "field_duration":
					cfg.T2FieldDuration = v
					consumed["talent.1.field_duration"] = true
				case "field_interval":
					cfg.T2FieldInterval = v
					consumed["talent.1.field_interval"] = true
				case "field_atk_scale":
					cfg.T2FieldAtkScale = v
					consumed["talent.1.field_atk_scale"] = true
				case "max_count":
					cfg.T2MaxCount = int(v)
					consumed["talent.1.max_count"] = true
				default:
					cfg.UnusedKeys = append(cfg.UnusedKeys, "talent.1."+k)
				}
			}
			for k := range strs {
				cfg.UnusedKeys = append(cfg.UnusedKeys, "talent.1."+k)
			}
		} else {
			for k := range nums {
				cfg.UnusedKeys = append(cfg.UnusedKeys, fmt.Sprintf("talent.%d.%s", t.Group, k))
			}
			for k := range strs {
				cfg.UnusedKeys = append(cfg.UnusedKeys, fmt.Sprintf("talent.%d.%s", t.Group, k))
			}
		}
	}

	// 1b. 模组占位审计（塔露拉当前无模组，若注入未知模组键则具名上报）
	if len(s.TraitOverride) > 0 {
		var tr struct {
			Blackboard json.RawMessage `json:"blackboard"`
		}
		if err := json.Unmarshal(s.TraitOverride, &tr); err != nil {
			return nil, fmt.Errorf("oxi config: failed to unmarshal trait override: %w", err)
		}
		nums, strs, err := parseRawBlackboard(tr.Blackboard)
		if err != nil {
			return nil, fmt.Errorf("oxi config: failed to parse trait override blackboard: %w", err)
		}
		for k := range nums {
			cfg.UnusedKeys = append(cfg.UnusedKeys, "module.trait."+k)
		}
		for k := range strs {
			cfg.UnusedKeys = append(cfg.UnusedKeys, "module.trait."+k)
		}
	}
	for i, mCandRaw := range s.ModuleCandidates {
		var mc struct {
			Blackboard json.RawMessage `json:"blackboard"`
		}
		if err := json.Unmarshal(mCandRaw, &mc); err != nil {
			return nil, fmt.Errorf("oxi config: failed to unmarshal module candidate %d: %w", i, err)
		}
		nums, strs, err := parseRawBlackboard(mc.Blackboard)
		if err != nil {
			return nil, fmt.Errorf("oxi config: failed to parse module candidate %d blackboard: %w", i, err)
		}
		for k := range nums {
			cfg.UnusedKeys = append(cfg.UnusedKeys, "module.talent."+k)
		}
		for k := range strs {
			cfg.UnusedKeys = append(cfg.UnusedKeys, "module.talent."+k)
		}
	}

	// 2. 解析技能
	if len(s.OperatorSkill.Raw) == 0 {
		return nil, fmt.Errorf("oxi config: operator skill raw is empty")
	}
	var skFields struct {
		SPData struct {
			SPType        string `json:"spType"`
			SPCost        int    `json:"spCost"`
			InitSP        int    `json:"initSp"`
			MaxChargeTime int    `json:"maxChargeTime"`
		} `json:"spData"`
		Duration   float64         `json:"duration"`
		RangeID    string          `json:"rangeId"`
		Blackboard json.RawMessage `json:"blackboard"`
	}
	if err := json.Unmarshal(s.OperatorSkill.Raw, &skFields); err != nil {
		return nil, fmt.Errorf("oxi config: failed to unmarshal skill raw: %w", err)
	}
	cfg.SPType = skFields.SPData.SPType
	cfg.SPCost = skFields.SPData.SPCost
	cfg.InitSP = skFields.SPData.InitSP
	cfg.MaxCharge = skFields.SPData.MaxChargeTime
	cfg.Duration = skFields.Duration
	cfg.SkillRangeID = skFields.RangeID

	nums, strs, err := parseRawBlackboard(skFields.Blackboard)
	if err != nil {
		return nil, fmt.Errorf("oxi config: failed to parse skill blackboard: %w", err)
	}
	for k, v := range nums {
		matched := false
		switch s.Slot {
		case 1:
			// 技能 1「照霎白夜」
			switch k {
			case "atk_scale":
				cfg.S1AtkScale = v
				consumed["skill.1.atk_scale"] = true
				matched = true
			case "fear":
				cfg.S1Fear = v
				consumed["skill.1.fear"] = true
				matched = true
			}
		case 2:
			// 技能 2「阂断骤雪」
			switch k {
			case "skill_duration":
				cfg.S2SkillDuration = v
				consumed["skill.2.skill_duration"] = true
				matched = true
			case "damage_remaining_scale":
				cfg.S2DamageRemaining = v
				consumed["skill.2.damage_remaining_scale"] = true
				matched = true
			case "damage_resistance":
				cfg.S2DamageResistance = v
				consumed["skill.2.damage_resistance"] = true
				matched = true
			case "shelter_hold_duration":
				cfg.S2ShelterHoldDur = v
				consumed["skill.2.shelter_hold_duration"] = true
				matched = true
			case "retaliate_atk_scale":
				cfg.S2RetaliateAtkScale = v
				consumed["skill.2.retaliate_atk_scale"] = true
				matched = true
			case "heal_ratio":
				cfg.S2HealRatio = v
				consumed["skill.2.heal_ratio"] = true
				matched = true
			case "atk":
				cfg.S2Atk = v
				consumed["skill.2.atk"] = true
				matched = true
			case "def":
				cfg.S2Def = v
				consumed["skill.2.def"] = true
				matched = true
			case "max_stack_cnt":
				cfg.S2MaxStackCnt = int(v)
				consumed["skill.2.max_stack_cnt"] = true
				matched = true
			case "stack_duration":
				cfg.S2StackDuration = v
				consumed["skill.2.stack_duration"] = true
				matched = true
			case "ability_range_radius":
				cfg.S2AbilityRangeRadius = v
				consumed["skill.2.ability_range_radius"] = true
				matched = true
			case "attack@buffed_attack_atk_scale":
				cfg.S2BuffedAtkScale = v
				consumed["skill.2.attack@buffed_attack_atk_scale"] = true
				matched = true
			}
		case 3:
			// 技能 3「日冕重烈」
			switch k {
			case "atk":
				cfg.S3Atk = v
				consumed["skill.3.atk"] = true
				matched = true
			case "heatwave_atk_scale":
				cfg.S3HeatwaveAtkScale = v
				consumed["skill.3.heatwave_atk_scale"] = true
				matched = true
			case "normal_interval":
				cfg.S3NormalInterval = v
				consumed["skill.3.normal_interval"] = true
				matched = true
			case "overload_interval":
				cfg.S3OverloadInterval = v
				consumed["skill.3.overload_interval"] = true
				matched = true
			case "wave_speed":
				cfg.S3WaveSpeed = v
				consumed["skill.3.wave_speed"] = true
				matched = true
			case "normal_half_width":
				cfg.S3NormalHalfWidth = v
				consumed["skill.3.normal_half_width"] = true
				matched = true
			case "overload_half_width":
				cfg.S3OverloadHalfWidth = v
				consumed["skill.3.overload_half_width"] = true
				matched = true
			case "projectile_range":
				cfg.S3ProjectileRange = v
				consumed["skill.3.projectile_range"] = true
				matched = true
			case "range_radius":
				cfg.S3RangeRadius = v
				consumed["skill.3.range_radius"] = true
				matched = true
			case "random_birth_delay":
				cfg.S3RandomBirthDelay = v
				consumed["skill.3.random_birth_delay"] = true
				matched = true
			case "wave_exit_distance":
				cfg.S3WaveExitDistance = v
				consumed["skill.3.wave_exit_distance"] = true
				matched = true
			case "same_wave_repeat_damage_scale":
				cfg.S3SameWaveRepeatScale = v
				consumed["skill.3.same_wave_repeat_damage_scale"] = true
				matched = true
			}
		}
		if !matched {
			cfg.UnusedKeys = append(cfg.UnusedKeys, fmt.Sprintf("skill.%d.%s", s.Slot, k))
		}
	}
	for k := range strs {
		cfg.UnusedKeys = append(cfg.UnusedKeys, fmt.Sprintf("skill.%d.%s", s.Slot, k))
	}

	for k := range consumed {
		cfg.ConsumedKeys = append(cfg.ConsumedKeys, k)
	}
	sort.Strings(cfg.ConsumedKeys)
	sort.Strings(cfg.UnusedKeys)

	return cfg, nil
}
