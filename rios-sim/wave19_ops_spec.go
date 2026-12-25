package main

import (
	"rios-sim/core"
)

// wave19_ops_spec.go: 53 newest-to-oldest operators registered with exact gamedata blackboard claims.
func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_274_astesi", name: "星极", sourceKey: "astesi_274_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "interval": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"atk": true, "block_cnt": true, "def": true},
				},
			},
		},
		{
			charID: "char_326_glacus", name: "格劳克斯", sourceKey: "glacus_326_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"sluggish": true},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@max_target": true},
					2: map[string]bool{"atk_scale[drone]": true, "atk_scale[normal]": true, "frozen": true, "stun": true},
				},
			},
		},
		{
			charID: "char_348_ceylon", name: "锡兰", sourceKey: "ceylon_348_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"celyon_t_1[map].atk": true, "ceylon_t_1[common].atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cnt": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "one_minus_status_resistance": true},
				},
			},
		},
		{
			charID: "char_010_chen", name: "陈", sourceKey: "chen_010_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true, "interval": true, "prob": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "stun": true},
					2: map[string]bool{"atk_scale": true, "max_target": true},
					3: map[string]bool{"atk_scale": true, "stun": true, "times": true},
				},
			},
		},
		{
			charID: "char_281_popka", name: "泡普卡", sourceKey: "popka_281_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_164_nightm", name: "夜魔", sourceKey: "nightm_164_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@heal_scale": true, "attack@max_target": true},
					2: map[string]bool{"duration": true, "interval": true, "max_target": true, "move_speed": true, "value": true},
				},
			},
		},
		{
			charID: "char_283_midn", name: "月见夜", sourceKey: "midn_283_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"atk_scale": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_230_savage", name: "暴行", sourceKey: "savage_230_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "cnt": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk_scale": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_202_demkni", name: "塞雷娅", sourceKey: "demkni_202_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true, "interval": true, "max_stack_cnt": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "heal_scale": true},
					2: map[string]bool{"heal_scale": true},
					3: map[string]bool{"attack@heal_scale": true, "demkni_s_3.damage_scale": true, "demkni_s_3.move_speed": true, "fake.b": true},
				},
			},
		},
		{
			charID: "char_179_cgbird", name: "夜莺", sourceKey: "cgbird_179_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true, "magic_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true, "ct": true, "duration": true, "magic_resistance": true},
					3: map[string]bool{"atk": true, "magic_resistance": true, "prob": true},
				},
			},
		},
		{
			charID: "char_291_aglina", name: "安洁莉娜", sourceKey: "aglina_291_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"sluggish": true},
				TalentKeys: map[string]bool{"attack_speed": true, "hp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"base_attack_time": true, "damage_scale": true},
					3: map[string]bool{"atk": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_180_amgoat", name: "艾雅法拉", sourceKey: "amgoat_180_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "sp_max": true, "sp_min": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"amgoat_s_1[a].attack_speed": true, "amgoat_s_1[b].atk": true, "amgoat_s_1[b].attack_speed": true},
					2: map[string]bool{"atk_scale": true, "atk_scale_2": true, "ct": true, "duration": true, "fk": true, "magic_resistance": true},
					3: map[string]bool{"atk": true, "attack@max_target": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_134_ifrit", name: "伊芙利特", sourceKey: "ifrit_134_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"interval": true, "magic_resistance": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk_scale": true, "burn.atk_scale": true, "ct": true, "def": true, "duration": true},
					3: map[string]bool{"atk_scale": true, "hp_ratio": true, "magic_resistance": true},
				},
			},
		},
		{
			charID: "char_112_siege", name: "推进之王", sourceKey: "siege_112_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"atk_scale": true, "cost": true, "ct": true},
					3: map[string]bool{"attack@atk_scale": true, "attack@buff_prob": true, "attack@stun": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_241_panda", name: "食铁兽", sourceKey: "panda_241_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"duration": true, "force": true, "move_speed": true},
					2: map[string]bool{"atk_scale": true, "duration": true, "force": true, "move_speed": true},
				},
			},
		},
		{
			charID: "char_215_mantic", name: "狮蝎", sourceKey: "mantic_215_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"prob": true},
				TalentKeys: map[string]bool{"atk": true, "delay": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"duration": true, "move_speed": true},
					2: map[string]bool{"atk": true, "attack@stun": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_174_slbell", name: "初雪", sourceKey: "slbell_174_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack@max_target": true, "damage_scale": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@max_target": true, "attack_speed": true},
					2: map[string]bool{"def": true, "magic_resistance": true},
				},
			},
		},
		{
			charID: "char_173_slchan", name: "崖心", sourceKey: "slchan_173_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true},
					2: map[string]bool{"atk_scale": true, "force": true, "max_target": true, "stun": true},
				},
			},
		},
		{
			charID: "char_163_hpsts", name: "火神", sourceKey: "hpsts_163_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"block_cnt": true, "def": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
					2: map[string]bool{"atk": true, "base_attack_time": true, "block_cnt": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_201_moeshd", name: "可颂", sourceKey: "moeshd_201_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"moeshd_t_1[aura].prob": true, "moeshd_t_1[self].prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "talent_scale": true},
					2: map[string]bool{"atk_scale": true, "force": true, "stun": true},
				},
			},
		},
		{
			charID: "char_107_liskam", name: "雷蛇", sourceKey: "liskam_107_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"magic_resistance": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "duration": true},
					2: map[string]bool{"atk": true, "attack@buff_prob": true, "attack@max_target": true, "attack@stun": true, "base_attack_time": true, "stun": true},
				},
			},
		},
		{
			charID: "char_148_nearl", name: "临光", sourceKey: "nearl_148_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"heal_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_171_bldsk", name: "华法琳", sourceKey: "bldsk_171_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"bldsk_t_1[rand].sp": true, "bldsk_t_1[self].sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "hp_ratio": true},
					2: map[string]bool{"atk": true, "duration": true, "hp_ratio": true, "interval": true},
				},
			},
		},
		{
			charID: "char_242_otter", name: "梅尔", sourceKey: "otter_242_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"prob": true},
					2: map[string]bool{"atk_scale": true, "stun": true},
				},
			},
		},
		{
			charID: "char_002_amiya", name: "阿米娅", sourceKey: "amiya_002_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"amiya_t_1[atk].sp": true, "amiya_t_1[kill].sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@times": true, "stun": true},
					3: map[string]bool{"atk": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_204_platnm", name: "白金", sourceKey: "platnm_204_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack@max_atk_scale": true, "attack@max_delta": true, "attack@min_atk_scale": true, "attack@min_delta": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_129_bluep", name: "蓝毒", sourceKey: "bluep_129_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"duration": true, "poison_damage": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "attack@times": true},
				},
			},
		},
		{
			charID: "char_155_tiger", name: "因陀罗", sourceKey: "tiger_155_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"charge_on_evade.atk": true, "tiger_t_1[evade].prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def_penetrate": true},
					2: map[string]bool{"atk": true, "heal_scale": true},
				},
			},
		},
		{
			charID: "char_277_sqrrel", name: "阿消", sourceKey: "sqrrel_277_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"magic_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true},
					2: map[string]bool{"atk_scale": true, "force": true},
				},
			},
		},
		{
			charID: "char_110_deepcl", name: "深海色", sourceKey: "deepcl_110_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true, "hp_recovery_per_sec": true},
					2: map[string]bool{"prob": true},
				},
			},
		},
		{
			charID: "char_196_sunbr", name: "古米", sourceKey: "sunbr_196_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "prob": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "base_attack_time": true, "def": true, "disarm": true},
				},
			},
		},
		{
			charID: "char_187_ccheal", name: "嘉维尔", sourceKey: "ccheal_187_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true, "duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "duration": true, "heal_scale": true, "heal_scale_2": true, "hp_ratio": true, "interval": true},
					2: map[string]bool{"duration": true, "heal_scale": true, "heal_scale_2": true, "hp_ratio": true, "interval": true},
				},
			},
		},
		{
			charID: "char_236_rope", name: "暗索", sourceKey: "rope_236_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true},
					2: map[string]bool{"atk_scale": true, "force": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_237_gravel", name: "砾", sourceKey: "gravel_237_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cond.cost": true, "cost": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "duration": true},
					2: map[string]bool{"duration": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_185_frncat", name: "慕斯", sourceKey: "frncat_185_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "frncat_s_1[debuff].atk": true, "frncat_s_1[debuff].duration": true},
					2: map[string]bool{"atk": true, "def": true},
				},
			},
		},
		{
			charID: "char_193_frostl", name: "霜叶", sourceKey: "frostl_193_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"base_attack_time": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "duration": true, "move_speed": true},
					2: map[string]bool{"attack_speed": true, "debuff": true, "move_speed": true, "prob": true},
				},
			},
		},
		{
			charID: "char_198_blackd", name: "讯使", sourceKey: "blackd_198_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"blackd_s_2[once].cost": true, "blackd_s_2[period].cost": true, "blackd_s_2[period].def": true, "blackd_s_2[period].interval": true, "blackd_s_2[period].trig_cnt": true},
				},
			},
		},
		{
			charID: "char_118_yuki", name: "白雪", sourceKey: "yuki_118_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "base_attack_time": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ability_range_forward_extend": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@duration": true, "attack@move_speed": true},
				},
			},
		},
		{
			charID: "char_278_orchid", name: "梓兰", sourceKey: "orchid_278_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"sluggish": true},
				TalentKeys: map[string]bool{"attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_210_stward", name: "史都华德", sourceKey: "stward_210_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
				},
			},
		},
		{
			charID: "char_120_hibisc", name: "芙蓉", sourceKey: "hibisc_120_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_121_lava", name: "炎熔", sourceKey: "lava_121_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
				},
			},
		},
		{
			charID: "char_211_adnach", name: "安德切尔", sourceKey: "adnach_211_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_124_kroos", name: "克洛丝", sourceKey: "kroos_124_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "times": true},
				},
			},
		},
		{
			charID: "char_122_beagle", name: "米格鲁", sourceKey: "beagle_122_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true},
				},
			},
		},
		{
			charID: "char_209_ardign", name: "卡缇", sourceKey: "ardign_209_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"heal_scale": true},
				},
			},
		},
		{
			charID: "char_208_melan", name: "玫兰莎", sourceKey: "melan_208_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_192_falco", name: "翎羽", sourceKey: "falco_192_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"cost": true},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_240_wyvern", name: "香草", sourceKey: "wyvern_240_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "cost": true},
				},
			},
		},
		{
			charID: "char_123_fang", name: "芬", sourceKey: "fang_123_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cost": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
				},
			},
		},
		{
			charID: "char_500_noirc", name: "黑角", sourceKey: "noirc_500_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"def": true, "max_hp": true},
			},
		},
		{
			charID: "char_502_nblade", name: "夜刀", sourceKey: "nblade_502_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"respawn_time": true},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
