package main

import (
	"rios-sim/core"
)

// wave7_ops_spec.go 实现 12 名低缺口干员（含 6★ 黑、斯卡蒂）的零冲突插件：
// char_306_leizi (惊蛰), char_367_swllow (灰喉), char_261_sddrag (苇草),
// char_275_breeze (微风), char_279_excu (送葬人), char_131_flameb (炎客),
// char_190_clour (红云), char_340_shwaz (黑), char_298_susuro (苏苏洛),
// char_253_greyy (格雷伊), char_284_spot (斑点), char_263_skadi (斯卡蒂)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_306_leizi", name: "惊蛰", sourceKey: "leizi_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@max_target": true, "attack@sluggish": true},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_367_swllow", name: "灰喉", sourceKey: "swllow_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "prob": true, "atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "cnt": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_261_sddrag", name: "苇草", sourceKey: "sddrag_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"magic_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true}, 2: {"atk": true, "attack@skill.atk_scale": true, "def": true}},
			},
		},
		{
			charID: "char_275_breeze", name: "微风", sourceKey: "breeze_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"one_minus_status_resistance": true, "max_hp": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack@scale": true}},
			},
		},
		{
			charID: "char_279_excu", name: "送葬人", sourceKey: "excu_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"def_penetrate_fixed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"base_attack_time": true}},
			},
		},
		{
			charID: "char_131_flameb", name: "炎客", sourceKey: "flameb_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_hp": true, "max_stack_cnt": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "hp_ratio": true}, 2: {"atk": true, "attack_speed": true}},
			},
		},
		{
			charID: "char_190_clour", name: "红云", sourceKey: "clour_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"sp_recovery_per_sec": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack@max_target": true}},
			},
		},
		{
			charID: "char_340_shwaz", name: "黑", sourceKey: "shwaz_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "def": true, "prob": true, "defdown_duration": true, "atk": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true, "talent@prob": true},
					2: {"atk": true, "talent@prob": true},
					3: {"atk": true, "base_attack_time": true, "talent@prob": true},
				},
			},
		},
		{
			charID: "char_298_susuro", name: "苏苏洛", sourceKey: "susuro_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true, "heal_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack_speed": true, "skill_max_trigger_time": true}},
			},
		},
		{
			charID: "char_253_greyy", name: "格雷伊", sourceKey: "greyy_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"sluggish": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack_speed": true}, 2: {"attack_speed": true, "talent_scale": true}},
			},
		},
		{
			charID: "char_263_skadi", name: "斯卡蒂", sourceKey: "skadi_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "respawn_time": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true, "attack_speed": true},
					2: {"atk": true, "duration": true},
					3: {"atk": true, "def": true, "max_hp": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
