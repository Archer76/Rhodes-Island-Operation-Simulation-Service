package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type chen3RuntimeConfig struct {
	Slot         int
	SkillLevel   int
	SkillRangeID string

	// Skill 1
	S1Duration float64 // 18.0
	S1AtkScale float64 // atk buff (e.g. 1.2 at M3)

	// Skill 2
	S2AtkScale    float64 // atk_scale per strike (e.g. 4.8 at M3)
	S2Strikes     int     // 10
	S2Duration    float64 // 6.0
	S2RespawnAtk  float64 // chen3_s2[respawn_buff].atk (e.g. 3.0 at M3)
	S2RespawnProb float64 // chen3_s2[respawn_buff].prob (e.g. 0.6 at M3)

	// Skill 3
	S3Duration              float64 // 20.0
	S3AtkScale              float64 // attack@atk_scale (e.g. 2.1 at M3)
	S3MaxTarget             int     // attack@max_target (e.g. 4 at M3)
	S3HPRatio               float64 // hp_ratio (0.06)
	S3ProjectileMinAtkScale float64 // projectile_min_atk_scale (e.g. 5.8 at M3)
	S3QiSpeed               float64 // 1.2 grids/s

	// Talent 1 (形意洞照)
	Talent1Atk  float64 // atk%
	Talent1ASPD float64 // attack_speed
	Talent1Weak bool    // 弱点伤害

	// Talent 2 (寒暑觉知)
	Talent2Interval   float64 // stack_time (7.0 or 6.0 with module)
	Talent2HealMinAtk float64 // heal_atk_scale_min (30.0 ~ 55.0)
	Talent2HealMaxAtk float64 // heal_atk_scale_max (161.0 ~ 206.0)

	// Module Trait (未阻挡攻速)
	ModuleUnblockedASPD float64 // 8.0

	// 审计追踪：未消费黑板键（排序去重）
	UnusedKeys []string
}

func chen3StrictBB(raw json.RawMessage) (map[string]float64, error) {
	var row struct {
		Blackboard []struct {
			Key      string   `json:"key"`
			Value    *float64 `json:"value"`
			ValueStr *string  `json:"valueStr"`
		} `json:"blackboard"`
	}
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(row.Blackboard))
	for _, r := range row.Blackboard {
		if r.Key == "" || r.Value == nil {
			return nil, fmt.Errorf("invalid chen3 blackboard entry")
		}
		if _, ok := out[r.Key]; ok {
			return nil, fmt.Errorf("duplicate chen3 key %s", r.Key)
		}
		out[r.Key] = *r.Value
	}
	return out, nil
}

func chen3CollectUnusedKeys(bb map[string]float64, allowed map[string]bool, seen map[string]bool, out *[]string) {
	for k := range bb {
		if allowed[k] || seen[k] {
			continue
		}
		seen[k] = true
		*out = append(*out, k)
	}
}

func decodeChen3RuntimeConfig(s *Chen3SourceSpec) (chen3RuntimeConfig, error) {
	if s == nil || s.Slot < 1 || s.Slot > 3 {
		return chen3RuntimeConfig{}, fmt.Errorf("invalid chen3 source spec")
	}
	cfg := chen3RuntimeConfig{
		Slot:       s.Slot,
		SkillLevel: s.SkillLevel,
		S1Duration: 18.0,
		S3QiSpeed:  1.2,
		S2Strikes:  10,
	}
	unusedSeen := map[string]bool{}

	// 解析技能元数据与黑板
	var skillMeta struct {
		RangeID  string  `json:"rangeId"`
		Duration float64 `json:"duration"`
	}
	if err := json.Unmarshal(s.OperatorSkill.Raw, &skillMeta); err != nil {
		return cfg, err
	}
	cfg.SkillRangeID = skillMeta.RangeID

	bb, err := chen3StrictBB(s.OperatorSkill.Raw)
	if err != nil {
		return cfg, err
	}

	var allowedSkillKeys map[string]bool
	switch s.Slot {
	case 1:
		val, ok := bb["atk"]
		if !ok {
			return cfg, fmt.Errorf("missing atk in chen3 s1")
		}
		cfg.S1AtkScale = val
		if skillMeta.Duration > 0 {
			cfg.S1Duration = skillMeta.Duration
		}
		allowedSkillKeys = map[string]bool{"atk": true}
	case 2:
		atkScale, ok := bb["atk_scale"]
		if !ok {
			return cfg, fmt.Errorf("missing atk_scale in chen3 s2")
		}
		respawnAtk, ok := bb["chen3_s2[respawn_buff].atk"]
		if !ok {
			return cfg, fmt.Errorf("missing chen3_s2[respawn_buff].atk in chen3 s2")
		}
		respawnProb, ok := bb["chen3_s2[respawn_buff].prob"]
		if !ok {
			return cfg, fmt.Errorf("missing chen3_s2[respawn_buff].prob in chen3 s2")
		}
		cfg.S2AtkScale = atkScale
		cfg.S2RespawnAtk = respawnAtk
		cfg.S2RespawnProb = respawnProb
		cfg.S2Duration = 6.0
		if skillMeta.Duration > 0 {
			cfg.S2Duration = skillMeta.Duration
		}
		allowedSkillKeys = map[string]bool{
			"atk_scale":                   true,
			"chen3_s2[respawn_buff].atk":  true,
			"chen3_s2[respawn_buff].prob": true,
		}
	case 3:
		atkScale, ok := bb["attack@atk_scale"]
		if !ok {
			return cfg, fmt.Errorf("missing attack@atk_scale in chen3 s3")
		}
		maxTarget, ok := bb["attack@max_target"]
		if !ok {
			return cfg, fmt.Errorf("missing attack@max_target in chen3 s3")
		}
		hpRatio, ok := bb["hp_ratio"]
		if !ok {
			return cfg, fmt.Errorf("missing hp_ratio in chen3 s3")
		}
		minAtkScale, ok := bb["projectile_min_atk_scale"]
		if !ok {
			return cfg, fmt.Errorf("missing projectile_min_atk_scale in chen3 s3")
		}
		cfg.S3AtkScale = atkScale
		cfg.S3MaxTarget = int(maxTarget)
		cfg.S3HPRatio = hpRatio
		cfg.S3ProjectileMinAtkScale = minAtkScale
		cfg.S3Duration = 20.0
		if skillMeta.Duration > 0 {
			cfg.S3Duration = skillMeta.Duration
		}
		allowedSkillKeys = map[string]bool{
			"attack@atk_scale":         true,
			"attack@max_target":        true,
			"hp_ratio":                 true,
			"projectile_min_atk_scale": true,
		}
	}
	chen3CollectUnusedKeys(bb, allowedSkillKeys, unusedSeen, &cfg.UnusedKeys)

	// 解析天赋
	for _, t := range s.Talents {
		tbb, err := chen3StrictBB(t.Raw)
		if err != nil {
			return cfg, err
		}
		var tMeta struct {
			Description string `json:"description"`
		}
		if err := json.Unmarshal(t.Raw, &tMeta); err != nil {
			return cfg, err
		}
		switch t.Group {
		case 0:
			// 第一天赋 形意洞照
			if v, ok := tbb["atk"]; ok {
				cfg.Talent1Atk = v
			}
			if v, ok := tbb["attack_speed"]; ok {
				cfg.Talent1ASPD = v
			}
			cfg.Talent1Weak = strings.Contains(tMeta.Description, "弱点伤害")
			chen3CollectUnusedKeys(tbb, map[string]bool{"atk": true, "attack_speed": true}, unusedSeen, &cfg.UnusedKeys)
		case 1:
			// 第二天赋 寒暑觉知
			if v, ok := tbb["stack_time"]; ok {
				cfg.Talent2Interval = v
			}
			if v, ok := tbb["heal_atk_scale_min"]; ok {
				cfg.Talent2HealMinAtk = v
			}
			if v, ok := tbb["heal_atk_scale_max"]; ok {
				// excel 中可能是 161.0 表示随机上界 [min, max)
				cfg.Talent2HealMaxAtk = v
			}
			chen3CollectUnusedKeys(tbb, map[string]bool{
				"stack_time":         true,
				"heal_atk_scale_min": true,
				"heal_atk_scale_max": true,
			}, unusedSeen, &cfg.UnusedKeys)
		default:
			chen3CollectUnusedKeys(tbb, map[string]bool{}, unusedSeen, &cfg.UnusedKeys)
		}
	}

	// 模组覆写解析
	if s.Module != nil {
		type modCand struct {
			UnlockCondition struct {
				Phase string `json:"phase"`
				Level int    `json:"level"`
			} `json:"unlockCondition"`
			RequiredPotentialRank int `json:"requiredPotentialRank"`
			Blackboard            []struct {
				Key      string   `json:"key"`
				Value    *float64 `json:"value"`
				ValueStr *string  `json:"valueStr"`
			} `json:"blackboard"`
		}
		var phase struct {
			Parts []struct {
				Target                  string `json:"target"`
				OverrideTraitDataBundle struct {
					Candidates []modCand `json:"candidates"`
				} `json:"overrideTraitDataBundle"`
				AddOrOverrideTalentDataBundle struct {
					Candidates []modCand `json:"candidates"`
				} `json:"addOrOverrideTalentDataBundle"`
			} `json:"parts"`
		}
		if err := json.Unmarshal(s.Module.Raw, &phase); err != nil {
			return cfg, err
		}
		pRank := s.Potential - 1
		pickBest := func(cands []modCand) *modCand {
			var best *modCand
			bestRank := -1
			for i := range cands {
				c := &cands[i]
				if phaseOf(c.UnlockCondition.Phase) > s.Elite || c.UnlockCondition.Level > s.Level {
					continue
				}
				if c.RequiredPotentialRank > pRank {
					continue
				}
				if best == nil || c.RequiredPotentialRank >= bestRank {
					best = c
					bestRank = c.RequiredPotentialRank
				}
			}
			return best
		}
		for _, part := range phase.Parts {
			switch part.Target {
			case "TRAIT":
				if c := pickBest(part.OverrideTraitDataBundle.Candidates); c != nil {
					for _, b := range c.Blackboard {
						if b.Key == "" || b.Value == nil {
							return cfg, fmt.Errorf("invalid chen3 module trait blackboard entry")
						}
						if b.Key == "attack_speed" {
							cfg.ModuleUnblockedASPD = *b.Value
						} else if !unusedSeen[b.Key] {
							unusedSeen[b.Key] = true
							cfg.UnusedKeys = append(cfg.UnusedKeys, b.Key)
						}
					}
				}
			case "TALENT_DATA_ONLY":
				if c := pickBest(part.AddOrOverrideTalentDataBundle.Candidates); c != nil {
					for _, b := range c.Blackboard {
						if b.Key == "" || b.Value == nil {
							return cfg, fmt.Errorf("invalid chen3 module talent blackboard entry")
						}
						switch b.Key {
						case "stack_time":
							cfg.Talent2Interval = *b.Value
						case "heal_atk_scale_min":
							cfg.Talent2HealMinAtk = *b.Value
						case "heal_atk_scale_max":
							cfg.Talent2HealMaxAtk = *b.Value
						default:
							if !unusedSeen[b.Key] {
								unusedSeen[b.Key] = true
								cfg.UnusedKeys = append(cfg.UnusedKeys, b.Key)
							}
						}
					}
				}
			default:
				for _, c := range part.OverrideTraitDataBundle.Candidates {
					for _, b := range c.Blackboard {
						if b.Key != "" && !unusedSeen[b.Key] {
							unusedSeen[b.Key] = true
							cfg.UnusedKeys = append(cfg.UnusedKeys, b.Key)
						}
					}
				}
				for _, c := range part.AddOrOverrideTalentDataBundle.Candidates {
					for _, b := range c.Blackboard {
						if b.Key != "" && !unusedSeen[b.Key] {
							unusedSeen[b.Key] = true
							cfg.UnusedKeys = append(cfg.UnusedKeys, b.Key)
						}
					}
				}
			}
		}
	}

	sort.Strings(cfg.UnusedKeys)
	return cfg, nil
}
