package main

import (
	"rios-sim/core"
)

// wave13_ops_spec.go 实现 12 名 5-gap 干员（含最新 #11 德·托莱多）的零冲突插件：
// char_393_toledo (德·托莱多), char_4166_varkis (摆渡人), char_4171_wulfen (钼铅),
// char_4142_laios (莱欧斯), char_1036_fang2 (历阵锐枪芬), char_446_aroma (阿罗玛),
// char_4122_grabds (小满), char_4102_threye (凛视), char_341_sntlla (寒檀),
// char_498_inside (隐现), char_464_cement (洋灰), char_4063_quartz (石英)

func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_393_toledo", name: "德·托莱多", sourceKey: "toledo_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack@atk": true}, 2: {"talent@s2_talent_scale": true, "not_combat": true}},
			},
		},
		{
			charID: "char_4166_varkis", name: "摆渡人", sourceKey: "varkis_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"talent_atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"attack@s2_atk_scale": true, "attack@hp_ratio": true, "max_hp_ratio": true, "dynamic_dec_per_sec": true}},
			},
		},
		{
			charID: "char_4171_wulfen", name: "钼铅", sourceKey: "wulfen_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys:      map[int]map[string]bool{1: {"cnt": true, "atk_scale": true, "stun": true}, 2: {"cnt": true, "atk_scale": true, "def": true, "duration": true}},
			},
		},
		{
			charID: "char_4142_laios", name: "莱欧斯", sourceKey: "laios_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def_penetrate": true},
				SkillKeys:      map[int]map[string]bool{1: {"peak_performance.hp_ratio": true, "peak_performance.atk": true}, 2: {"atk_scale": true, "not_combat": true}},
			},
		},
		{
			charID: "char_1036_fang2", name: "历阵锐枪芬", sourceKey: "fang2_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"runtime_cost": true, "value": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "cnt": true, "cost": true}, 2: {"atk": true, "def": true, "block_cnt": true}},
			},
		},
		{
			charID: "char_446_aroma", name: "阿罗玛", sourceKey: "aroma_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"levitate_duration": true, "damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "atk_scale_to_fly": true}, 2: {"atk": true, "attack@atk_scale_when_fly_finish": true, "attack@duration": true}},
			},
		},
		{
			charID: "char_4122_grabds", name: "小满", sourceKey: "grabds_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "sluggish_addition": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "ct": true}, 2: {"max_target": true, "sleep": true, "attack_speed": true}},
			},
		},
		{
			charID: "char_4102_threye", name: "凛视", sourceKey: "threye_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"ep_damage_ratio": true, "atk": true, "attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "ep_damage_ratio": true, "cnt": true}, 2: {"attack_speed": true, "attack@ep_damage_ratio": true}},
			},
		},
		{
			charID: "char_341_sntlla", name: "寒檀", sourceKey: "sntlla_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "interval": true, "one_minus_status_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack_speed": true}, 2: {"base_attack_time": true, "attack@cold": true, "attack@atk_scale": true}},
			},
		},
		{
			charID: "char_498_inside", name: "隐现", sourceKey: "inside_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"self_ammo": true, "duration": true, "ally_ammo": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack@atk_scale": true, "attack@trigger_time": true}, 2: {"atk": true, "base_attack_time": true, "attack@trigger_time": true}},
			},
		},
		{
			charID: "char_464_cement", name: "洋灰", sourceKey: "cement_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_resistance": true, "interval": true, "damage_resistance_addtion": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "cnt": true}, 2: {"def": true, "cnt": true, "finish_effect": true}},
			},
		},
		{
			charID: "char_4063_quartz", name: "石英", sourceKey: "quartz_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_hp": true, "atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"damage_scale": true, "attack_speed": true, "attack@s2_atk_scale": true, "attack@s2_buff_prob": true, "attack@s2_stun": true, "fake_damage": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
