package main

import (
	"rios-sim/core"
)

// wave9_ops_spec.go 实现 12 名低缺口经典干员的零冲突插件：
// char_106_franka (芙兰卡), char_102_texas (德克萨斯), char_115_headbr (凛冬),
// char_128_plosis (白面鸮), char_183_skgoat (地灵), char_150_snakek (蛇屠箱),
// char_199_yak (角峰), char_181_flower (调香师), char_117_myrrh (末药),
// char_127_estell (艾丝黛尔), char_289_gyuki (缠丸), char_130_doberm (杜宾)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_106_franka", name: "芙兰卡", sourceKey: "franka_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true}, 2: {"atk": true, "talent_scale": true}},
			},
		},
		{
			charID: "char_102_texas", name: "德克萨斯", sourceKey: "texas_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true},
				SkillKeys:      map[int]map[string]bool{1: {"cost": true}, 2: {"cost": true, "atk_scale": true, "stun": true}},
			},
		},
		{
			charID: "char_115_headbr", name: "凛冬", sourceKey: "headbr_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true},
				SkillKeys:      map[int]map[string]bool{1: {"cost": true}, 2: {"value": true, "atk": true, "def": true, "interval": true, "cost": true}},
			},
		},
		{
			charID: "char_128_plosis", name: "白面鸮", sourceKey: "plosis_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"sp_recovery_per_sec": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"base_attack_time": true}},
			},
		},
		{
			charID: "char_183_skgoat", name: "地灵", sourceKey: "skgoat_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"sluggish": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"interval": true, "sluggish": true}},
			},
		},
		{
			charID: "char_150_snakek", name: "蛇屠箱", sourceKey: "snakek_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def": true},
				SkillKeys:      map[int]map[string]bool{1: {"def": true}, 2: {"def": true, "block_cnt": true, "hp_recovery_per_sec_by_max_hp_ratio": true}},
			},
		},
		{
			charID: "char_199_yak", name: "角峰", sourceKey: "yak_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"magic_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"max_hp": true, "hp_recovery_per_sec": true}, 2: {"max_hp": true, "def": true, "magic_resistance": true}},
			},
		},
		{
			charID: "char_181_flower", name: "调香师", sourceKey: "flower_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{"uniequip_002_flower": true},
				TalentKeys:     map[string]bool{"atk_to_hp_recovery_ratio": true, "attack@max_target": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack_speed": true}},
			},
		},
		{
			charID: "char_117_myrrh", name: "末药", sourceKey: "myrrh_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"heal_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true, "ct": true}, 2: {"atk": true, "attack_speed": true}},
			},
		},
		{
			charID: "char_127_estell", name: "艾丝黛尔", sourceKey: "estell_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "block_cnt": true}},
			},
		},
		{
			charID: "char_289_gyuki", name: "缠丸", sourceKey: "gyuki_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def": true, "max_hp": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_130_doberm", name: "杜宾", sourceKey: "doberm_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk": true, "talent_scale": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
