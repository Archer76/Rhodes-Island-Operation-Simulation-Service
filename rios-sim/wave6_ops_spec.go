package main

import (
	"rios-sim/core"
)

// wave6_ops_spec.go 实现另外 8 名低缺口干员的零冲突插件：
// char_4000_jnight (正义骑士号), char_431_ashlok (灰毫), char_381_bubble (泡泡),
// char_365_aprl (四月), char_366_acdrop (酸糖), char_218_cuttle (安哲拉),
// char_349_chiave (贾维), char_258_podego (波登可)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_4000_jnight", name: "正义骑士号", sourceKey: "jnight_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"duration": true, "damage_scale": true, "jnight_t.taunt_level": true},
			},
		},
		{
			charID: "char_431_ashlok", name: "灰毫", sourceKey: "ashlok_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "ashlok_t_1.atk": true, "cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true},
					2: {"atk": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_381_bubble", name: "泡泡", sourceKey: "bubble_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "duration": true},
				SkillKeys: map[int]map[string]bool{
					1: {"def": true},
					2: {"def": true, "taunt_level": true, "atk_scale": true},
				},
			},
		},
		{
			charID: "char_365_aprl", name: "四月", sourceKey: "aprl_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"respawn_time": true, "cost": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true},
					2: {"atk": true},
				},
			},
		},
		{
			charID: "char_366_acdrop", name: "酸糖", sourceKey: "acdrop_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "atk_scale_2": true},
				SkillKeys: map[int]map[string]bool{
					1: {"attack_speed": true},
					2: {"atk": true},
				},
			},
		},
		{
			charID: "char_218_cuttle", name: "安哲拉", sourceKey: "cuttle_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true},
					2: {"atk": true, "attack@move_speed": true, "attack@duration": true},
				},
			},
		},
		{
			charID: "char_349_chiave", name: "贾维", sourceKey: "chiave_source",
			instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"respawn_time": true, "atk": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: {"cost": true},
					2: {"cost": true, "atk_scale": true, "magic_resistance": true, "duration": true},
				},
			},
		},
		{
			charID: "char_258_podego", name: "波登可", sourceKey: "podego_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true},
					2: {"projectile_delay_time": true, "atk_scale": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
