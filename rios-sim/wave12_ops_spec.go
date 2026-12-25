package main

import (
	"rios-sim/core"
)

// wave12_ops_spec.go 实现 12 名 4-gap 干员（含 6★ 风笛、银灰）的零冲突插件：
// char_254_vodfox (巫恋), char_222_bpipe (风笛), char_379_sesa (慑砂),
// char_226_hmau (吽), char_302_glaze (安比尔), char_356_broca (布洛卡),
// char_308_swire (诗怀雅), char_220_grani (格拉尼), char_137_brownb (猎蜂),
// char_172_svrash (银灰), char_101_sora (空), char_144_red (红)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_254_vodfox", name: "巫恋", sourceKey: "vodfox_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true, "damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"scale_delta_to_one": true, "atk": true}, 2: {"atk": true, "def": true}},
			},
		},
		{
			charID: "char_379_sesa", name: "慑砂", sourceKey: "sesa_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack@atk_scale": true, "attack@attack_speed": true, "attack@duration": true}},
			},
		},
		{
			charID: "char_226_hmau", name: "吽", sourceKey: "hmau_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"heal_scale": true, "def": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true}, 2: {"atk": true, "def": true, "base_attack_time": true, "sp": true}},
			},
		},
		{
			charID: "char_302_glaze", name: "安比尔", sourceKey: "glaze_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"buff_prob": true, "stun": true},
				SkillKeys:      map[int]map[string]bool{1: {"ability_range_forward_extend": true, "attack@sluggish": true}, 2: {"atk": true, "base_attack_time": true}},
			},
		},
		{
			charID: "char_356_broca", name: "布洛卡", sourceKey: "broca_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "def": true, "cnt": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack@sluggish": true, "base_attack_time": true, "stun": true}},
			},
		},
		{
			charID: "char_308_swire", name: "诗怀雅", sourceKey: "swire_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"talent_scale": true, "talent_range_flag": true}, 2: {"talent_scale": true, "atk": true}},
			},
		},
		{
			charID: "char_220_grani", name: "格拉尼", sourceKey: "grani_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"def": true}, 2: {"atk": true, "def": true, "block_cnt": true}},
			},
		},
		{
			charID: "char_137_brownb", name: "猎蜂", sourceKey: "brownb_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_stack_cnt": true, "atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"prob": true}, 2: {"base_attack_time": true}},
			},
		},
		{
			charID: "char_172_svrash", name: "银灰", sourceKey: "svrash_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"atk": true, "respawn_time": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true},
					2: {"def": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
					3: {"def": true, "atk": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_101_sora", name: "空", sourceKey: "sora_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"prob": true, "sp": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack@atk_to_hp_recovery_ratio": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_144_red", name: "红", sourceKey: "red_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "prob": true}, 2: {"atk_scale": true, "stun": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
