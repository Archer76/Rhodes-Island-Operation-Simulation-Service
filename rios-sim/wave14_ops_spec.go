package main

import (
	"rios-sim/core"
)

// wave14_ops_spec.go 实现 12 名 5-gap 干员的零冲突插件：
// char_497_ctable (晓歌), char_4054_malist (至简), char_4045_heidi (海蒂),
// char_4019_ncdeer (九色鹿), char_449_glider (蜜莓), char_473_mberry (桑葚),
// char_304_zebra (暴雨), char_214_kafka (卡夫卡), char_346_aosta (奥斯塔),
// char_294_ayer (断崖), char_345_folnic (亚叶), char_333_sidero (铸铁)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_497_ctable", name: "晓歌", sourceKey: "ctable_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true, "cost": true}, 2: {"atk": true, "attack_speed": true, "cost": true, "attack@trigger_time": true}},
			},
		},
		{
			charID: "char_4054_malist", name: "至简", sourceKey: "malist_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"init_atk_scale": true, "delta_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys:     map[string]bool{"prob": true, "atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true}, 2: {"atk_scale": true, "ct": true}},
			},
		},
		{
			charID: "char_4045_heidi", name: "海蒂", sourceKey: "heidi_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"atk": true, "def": true, "sp_recovery_per_sec": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "block_cnt": true, "attack@atk_to_hp_recovery_ratio": true}, 2: {"block_cnt": true, "def": true, "max_hp": true, "attack@atk_to_hp_recovery_ratio": true}},
			},
		},
		{
			charID: "char_4019_ncdeer", name: "九色鹿", sourceKey: "ncdeer_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"hp_ratio": true, "damage_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack_speed": true, "talent@hp_ratio": true, "prob": true}},
			},
		},
		{
			charID: "char_449_glider", name: "蜜莓", sourceKey: "glider_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"ep_heal_ratio": true},
				TalentKeys:     map[string]bool{"max_hp": true},
				SkillKeys:      map[int]map[string]bool{1: {"glider_s_1.duration": true, "glider_s_1.interval": true, "glider_s_1.ep_heal_ratio": true}, 2: {"atk": true, "attack@max_target": true}},
			},
		},
		{
			charID: "char_473_mberry", name: "桑葚", sourceKey: "mberry_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"ep_heal_ratio": true},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true, "ep_heal_ratio": true, "cnt": true}, 2: {"base_attack_time": true, "ep_damage_resistance": true}},
			},
		},
		{
			charID: "char_304_zebra", name: "暴雨", sourceKey: "zebra_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"hp_recovery_per_sec": true, "cnt": true}, 2: {"max_hp": true, "def": true}},
			},
		},
		{
			charID: "char_214_kafka", name: "卡夫卡", sourceKey: "kafka_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "duration": true}, 2: {"atk_scale": true, "duration": true}},
			},
		},
		{
			charID: "char_346_aosta", name: "奥斯塔", sourceKey: "aosta_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "duration": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true}, 2: {"base_attack_time": true, "atk": true, "attack@frozen_duration": true, "talent_scale": true}},
			},
		},
		{
			charID: "char_294_ayer", name: "断崖", sourceKey: "ayer_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "sluggish": true, "max_target": true}, 2: {"attack@atk_scale": true, "atk_scale": true}},
			},
		},
		{
			charID: "char_345_folnic", name: "亚叶", sourceKey: "folnic_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"one_minus_status_resistance": true, "damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "ability_range_forward_extend": true}, 2: {"attack@heal_scale": true, "attack@atk_scale": true}},
			},
		},
		{
			charID: "char_333_sidero", name: "铸铁", sourceKey: "sidero_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"times": true, "attack_speed": true, "one_minus_status_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true}, 2: {"atk": true, "hp_recovery_per_sec_by_max_hp_ratio": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
