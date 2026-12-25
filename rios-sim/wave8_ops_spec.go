package main

import (
	"rios-sim/core"
)

// wave8_ops_spec.go 实现 12 名低缺口干员（含 6★ 星熊、闪灵、能天使）的零冲突插件：
// char_282_catap (空爆), char_136_hsguma (星熊), char_147_shining (闪灵),
// char_103_angel (能天使), char_195_glassb (真理), char_158_milu (守林人),
// char_145_prove (普罗旺斯), char_108_silent (赫默), char_166_skfire (天火),
// char_219_meteo (陨星), char_143_ghost (幽灵鲨), char_140_whitew (拉普兰德)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_282_catap", name: "空爆", sourceKey: "catap_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack@range_scale": true}},
			},
		},
		{
			charID: "char_147_shining", name: "闪灵", sourceKey: "shining_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def": true, "attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true, "attack_speed": true},
					2: {"def": true, "atk_scale": true, "duration": true, "ct": true},
					3: {"def": true, "atk": true},
				},
			},
		},
		{
			charID: "char_103_angel", name: "能天使", sourceKey: "angel_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "max_hp": true, "atk": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true, "times": true},
					2: {"attack@atk_scale": true, "attack@times": true},
					3: {"attack@atk_scale": true, "attack@times": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_195_glassb", name: "真理", sourceKey: "glassb_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"def": true, "attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"base_attack_time": true}, 2: {"atk": true, "attack@max_target": true}},
			},
		},
		{
			charID: "char_158_milu", name: "守林人", sourceKey: "milu_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"max_cnt": true, "atk_scale": true}},
			},
		},
		{
			charID: "char_145_prove", name: "普罗旺斯", sourceKey: "prove_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true, "prob2": true, "atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"hp_ratio_drop": true, "atk_scale_up": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_108_silent", name: "赫默", sourceKey: "silent_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"cnt": true}},
			},
		},
		{
			charID: "char_166_skfire", name: "天火", sourceKey: "skfire_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"base_attack_time": true, "attack@atk_scale": true, "attack@stun": true}},
			},
		},
		{
			charID: "char_219_meteo", name: "陨星", sourceKey: "meteo_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk_scale": true, "def": true, "duration": true}},
			},
		},
		{
			charID: "char_143_ghost", name: "幽灵鲨", sourceKey: "ghost_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_hp": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "stun": true}},
			},
		},
		{
			charID: "char_140_whitew", name: "拉普兰德", sourceKey: "whitew_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"duration": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "prob": true}, 2: {"atk": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
