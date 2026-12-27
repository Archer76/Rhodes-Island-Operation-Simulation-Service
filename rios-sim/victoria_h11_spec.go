package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// H11-4 overrides the database's level-1 Boost and rebirth speed. Use the
// stage's board, independent of the difficulty passed to the CLI.
const steamKnightID = "enemy_1533_stmkgt"
const larvaID = "trap_086_larva"

type steamKnightConfig struct {
	WeakSpeed, WeakASPD                                                                         float64
	BoostInitial, BoostCD, BoostDuration, BoostSpeed, BoostASPD, BoostResistance                float64
	RebornDuration, Invulnerable, RebornSpeed, RebornASPD, RebornResistance, DefDelta, ResDelta float64
	heroBombConfig
	Threshold                 [2]float64
	SlashSP, SlashHits        int
	SlashDuration, SlashScale float64
}

type heroBombConfig struct {
	Aim, BombScale [2]float64
	Hard           [2]bool
}

// The numeric field is zero for BOTH string booleans. Merge each phase
// key by key, retaining database defaults for partial stage overrides.
func (b *heroBombConfig) apply(s h11Skill) error {
	i := 0
	if s.PrefabKey == "HeroBomb[second_state]" {
		i = 1
	}
	for _, v := range s.Blackboard {
		switch v.Key {
		case "mark_duration":
			b.Aim[i] = v.Value
		case "atk_scale":
			b.BombScale[i] = v.Value
		case "is_hard_level":
			switch v.ValueStr {
			case "true":
				b.Hard[i] = true
			case "false":
				b.Hard[i] = false
			default:
				return fmt.Errorf("%s: invalid is_hard_level %q", s.PrefabKey, v.ValueStr)
			}
		default:
			return fmt.Errorf("%s: unknown key %s", s.PrefabKey, v.Key)
		}
	}
	return nil
}

type ch11Pollution struct {
	Low, High float64
}

type ch11Branch struct {
	Cell      [2]int
	Pollution ch11Pollution
	Child     SpawnSpec
}

type h11Config struct {
	Knight                 steamKnightConfig
	Branches               []ch11Branch
	Highlands              [][2]int
	Warrior, Tank, Apostle ch11Pollution
	TankInitial            int
}

type h11Value struct {
	Key      string
	Value    float64
	ValueStr string
}

type h11Skill struct {
	PrefabKey              string
	Cooldown, InitCooldown float64
	SpCost                 int
	Blackboard             []h11Value
}

func (s h11Skill) numbers() map[string]float64 {
	out := make(map[string]float64)
	for _, b := range s.Blackboard {
		out[b.Key] = b.Value
	}
	return out
}

func h11Skills(es *EnemyStats) ([]h11Skill, error) {
	var skills []h11Skill
	if err := json.Unmarshal(mustJSON(es.Skills), &skills); err != nil {
		return nil, err
	}
	return skills, nil
}

type victoriaRef struct {
	ID              string
	Level           int
	OverwrittenData struct {
		TalentBlackboard []h11Value
		Skills           []h11Skill
	}
}

func buildHeroBombConfig(ref victoriaRef, lib *EnemyLibrary) (*heroBombConfig, error) {
	var cfg heroBombConfig
	for _, level := range []int{0, ref.Level} {
		es, err := lib.At(ref.ID, level)
		if err != nil {
			return nil, err
		}
		skills, err := h11Skills(es)
		if err != nil {
			return nil, err
		}
		for _, s := range skills {
			if s.PrefabKey == "HeroBomb[first_state]" || s.PrefabKey == "HeroBomb[second_state]" {
				if err := cfg.apply(s); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, s := range ref.OverwrittenData.Skills {
		if s.PrefabKey == "HeroBomb[first_state]" || s.PrefabKey == "HeroBomb[second_state]" {
			if err := cfg.apply(s); err != nil {
				return nil, err
			}
		}
	}
	return &cfg, nil
}

func buildH11Config(st *Stage, raw map[string]json.RawMessage) (*h11Config, error) {
	lib, err := LoadEnemyLibrary()
	if err != nil {
		return nil, err
	}
	cfg := &h11Config{}
	var refs []victoriaRef
	if err = json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		return nil, err
	}
	muls := ParseRuneMuls(st.Runes, st.Difficulty)
	var child *EnemyStats
	for _, ref := range refs {
		if ref.ID != steamKnightID && ref.ID != victoriaCh11Nhapos && ref.ID != victoriaCh11Nhtank2 && ref.ID != victoriaCh11Nhpbr2 {
			continue
		}
		es, err := lib.At(ref.ID, ref.Level)
		if err != nil {
			return nil, err
		}
		es, _ = ApplyBBMuls(ApplyAttrMuls(es, muls), muls)
		b := es.TalentBlackboard
		switch ref.ID {
		case victoriaCh11Nhapos:
			child = es
			cfg.Apostle = ch11Pollution{bbFloat(b, "PollutedArea.Polluted_damage_low"), bbFloat(b, "PollutedArea.Polluted_damage_high")}
		case victoriaCh11Nhpbr2:
			cfg.Warrior = ch11Pollution{bbFloat(b, "PollutedDie.polluted_damage_low"), bbFloat(b, "PollutedDie.polluted_damage_high")}
		case victoriaCh11Nhtank2:
			cfg.TankInitial = int(bbFloat(b, "Empty.sp"))
			skills, err := h11Skills(es)
			if err != nil {
				return nil, err
			}
			for _, s := range skills {
				if s.PrefabKey == "PollutedRangedAtk" {
					n := s.numbers()
					cfg.Tank = ch11Pollution{n["polluted_damage_low"], n["polluted_damage_high"]}
				}
			}
		case steamKnightID:
			// Level 1 only lists Boost. Retain the other skills from level 0.
			base, err := lib.At(ref.ID, 0)
			if err != nil {
				return nil, err
			}
			skills, err := h11Skills(base)
			if err != nil {
				return nil, err
			}
			lvl, err := h11Skills(es)
			if err != nil {
				return nil, err
			}
			k := &cfg.Knight
			k.WeakSpeed = bbFloat(b, "BornWeak.move_speed")
			k.WeakASPD = bbFloat(b, "BornWeak.attack_speed")
			k.RebornDuration = bbFloat(b, "reborn.duration")
			k.Invulnerable = bbFloat(b, "reborn.stmkgt_t_state_2[reborn_invincible].duration")
			k.RebornSpeed = bbFloat(b, "reborn.move_speed")
			k.RebornASPD = bbFloat(b, "reborn.attack_speed")
			k.RebornResistance = bbFloat(b, "reborn.damage_resistance")
			k.DefDelta = bbFloat(b, "reborn.def")
			k.ResDelta = bbFloat(b, "reborn.magic_resistance")
			k.Threshold = [2]float64{bbFloat(b, "TriggerHeroBomb.hp_ratio"), bbFloat(b, "TriggerHeroBomb_2.hp_ratio")}
			for _, v := range ref.OverwrittenData.TalentBlackboard {
				if v.Key != "reborn.move_speed" {
					return nil, fmt.Errorf("H11-4: unknown steam knight override %s", v.Key)
				}
				k.RebornSpeed = v.Value
			}
			for _, s := range append(append(skills, lvl...), ref.OverwrittenData.Skills...) {
				n := s.numbers()
				switch s.PrefabKey {
				case "Boost":
					k.BoostInitial = s.InitCooldown
					k.BoostCD = s.Cooldown
					k.BoostDuration = n["boost_duration"]
					k.BoostSpeed = n["move_speed"]
					k.BoostASPD = n["attack_speed"]
					k.BoostResistance = n["damage_resistance"]
				case "HeroBomb[first_state]", "HeroBomb[second_state]":
					if err := k.apply(s); err != nil {
						return nil, err
					}
				case "Zantetsuken":
					k.SlashSP = s.SpCost
					k.SlashHits = int(n["times"])
					k.SlashDuration = n["duration"]
					k.SlashScale = n["atk_scale"]
				default:
					return nil, fmt.Errorf("H11-4: unknown steam knight skill %s", s.PrefabKey)
				}
			}
		}
	}
	if child == nil {
		return nil, fmt.Errorf("H11-4: missing %s", victoriaCh11Nhapos)
	}
	for y, row := range st.Map.Tiles {
		for x, tile := range row {
			if tile.Height == "HIGHLAND" {
				cfg.Highlands = append(cfg.Highlands, [2]int{x, y})
			}
		}
	}
	var pre struct {
		TokenInsts []struct {
			Position                struct{ Col, Row int }
			Inst                    struct{ CharacterKey string }
			OverrideSkillBlackboard []h11Value
		}
	}
	if err = json.Unmarshal(raw["predefines"], &pre); err != nil {
		return nil, err
	}
	for _, inst := range pre.TokenInsts {
		if inst.Inst.CharacterKey != larvaID {
			continue
		}
		br := ch11Branch{Cell: [2]int{inst.Position.Col, st.Map.Height - 1 - inst.Position.Row}}
		var branch string
		var ai int
		for _, bb := range inst.OverrideSkillBlackboard {
			switch bb.Key {
			case "branch_id":
				branch = bb.ValueStr
			case "action_index":
				ai = int(bb.Value)
			case "polluted_damage_low":
				br.Pollution.Low = bb.Value
			case "polluted_damage_high":
				br.Pollution.High = bb.Value
			default:
				return nil, fmt.Errorf("H11-4: unknown larva override %s", bb.Key)
			}
		}
		acts := st.Branches[branch]
		if ai < 0 || ai >= len(acts) {
			return nil, fmt.Errorf("H11-4: missing action %s[%d]", branch, ai)
		}
		act := acts[ai]
		if act.EnemyKey != child.EnemyID || act.Count != 1 || act.PreDelay != 0 || act.RouteIndex < 0 || act.RouteIndex >= len(st.ExtraRoutes) {
			return nil, fmt.Errorf("H11-4: unsupported branch %v", act)
		}
		r := st.ExtraRoutes[act.RouteIndex]
		if r.Start != br.Cell {
			return nil, fmt.Errorf("H11-4: %s starts at %v, expected %v", branch, r.Start, br.Cell)
		}
		v := viewOf(child, child.EnemyID, child.Level, st.LegsOf(r), nil, lib, false)
		if err = json.Unmarshal(mustJSON(unitSpecOf(v, 0, nil)), &br.Child); err != nil {
			return nil, err
		}
		cfg.Branches = append(cfg.Branches, br)
	}
	return cfg, nil
}

func (cfg *h11Config) missing() string {
	if cfg == nil {
		return "level config"
	}
	if len(cfg.Branches) != 4 || len(cfg.Highlands) == 0 {
		return "larva branches or highland tiles"
	}
	for _, br := range cfg.Branches {
		if br.Child.EnemyID != victoriaCh11Nhapos || br.Child.HP <= 0 || len(br.Child.Legs) == 0 || br.Pollution.Low <= 0 || br.Pollution.High <= 0 {
			return "larva branch"
		}
	}
	for _, p := range []ch11Pollution{cfg.Apostle, cfg.Warrior, cfg.Tank} {
		if p.Low <= 0 || p.High <= 0 {
			return "pollution"
		}
	}
	k := cfg.Knight
	if k.SlashSP <= 0 || k.SlashHits <= 0 || cfg.TankInitial <= 0 {
		return "skill charges"
	}
	for _, v := range []float64{-k.WeakSpeed, -k.WeakASPD, k.BoostInitial, k.BoostCD, k.BoostDuration, k.BoostSpeed, k.BoostASPD, k.BoostResistance, k.RebornDuration, k.Invulnerable, k.RebornSpeed, k.RebornASPD, k.RebornResistance, -k.DefDelta, -k.ResDelta, k.Threshold[0], k.Threshold[1], k.Aim[0], k.Aim[1], k.BombScale[0], k.BombScale[1], k.SlashDuration, k.SlashScale} {
		if v <= 0 || math.IsNaN(v) {
			return "knight blackboard"
		}
	}
	return ""
}
