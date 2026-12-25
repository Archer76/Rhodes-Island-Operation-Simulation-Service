package main

import (
	"rios-sim/core"
)

// wave15_ops_spec.go: 60 newest-to-oldest operators registered with exact gamedata blackboard claims.
func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_4170_hdbell", name: "行铃", sourceKey: "hdbell_4170_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true, "projectile_range": true},
					2: map[string]bool{"atk": true, "attack@delta_atk_scale": true, "attack@max_atk_scale": true, "attack@projectile_range": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4231_clemnt", name: "克莱门莎", sourceKey: "clemnt_4231_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_resistance_normal": true, "damage_resistance_seamonster": true, "prob_normal": true, "prob_special": true, "t1_atk_scale": true, "tag": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "ep_damage_ratio": true},
					2: map[string]bool{"attack@aoe_atk_scale": true, "attack@max_passenger_cnt": true, "attack@max_passenger_mass": true, "attack@max_target": true, "attack@move_speed": true, "attack@physical_atk_scale": true, "attack@water_element": true, "attack_speed": true},
					3: map[string]bool{"attack@atk_scale": true, "attack@ep_break_duration": true, "attack@ep_damage_ratio": true, "attack@max_target": true, "audio_trigger_cnt": true, "ep_break_duration": true, "ep_damage_scale": true, "projectile_life_time": true, "s3_atk_scale": true, "trigger_time": true},
				},
			},
		},
		{
			charID: "char_4232_hbound", name: "旅骨", sourceKey: "hbound_4232_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"heavy_hitrate": true, "hitrate": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "interval": true, "move_speed": true, "projectile_delay_time": true, "projectile_range": true},
					2: map[string]bool{"atk_scale": true, "heavy_atk_scale": true, "interval": true, "move_speed": true, "projectile_delay_time": true, "projectile_range": true, "value": true},
				},
			},
		},
		{
			charID: "char_4219_yukari", name: "岳羽由加莉", sourceKey: "yukari_4219_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"heal_scale": true, "max_target": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"final_atk_scale": true, "levitate": true, "multi_atk_scale": true},
					2: map[string]bool{"damage_up": true, "duration": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_4235_thumpy", name: "珊比", sourceKey: "thumpy_4235_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true, "duration_dec": true, "ep_damage_ratio[trigger]": true, "ep_damage_scale": true, "max_stack_cnt": true, "scale": true, "shield_value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@force": true, "def": true},
					2: map[string]bool{"atk": true, "atk_scale": true, "def": true, "ep_damage_ratio[damage]": true, "ep_damage_ratio[trigger]": true, "interval": true, "max_cnt": true, "sluggish": true},
					3: map[string]bool{"atk": true, "atk_scale": true, "block_cnt": true, "conveyor_speed": true, "def": true, "ep_damage_ratio[trigger]": true, "interval": true, "mass_level": true, "max_cnt": true, "thumpy[ep_break_water].def": true},
				},
			},
		},
		{
			charID: "char_4237_jcinta", name: "嘉辛塔", sourceKey: "jcinta_4237_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true, "interval": true, "value": true},
					2: map[string]bool{"attack@heal_max_target": true, "attack@heal_scale": true, "cost": true, "interval": true, "talent_range_flag": true, "talent_scale": true, "value": true},
				},
			},
		},
		{
			charID: "char_4236_tmslot", name: "时隙", sourceKey: "tmslot_4236_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"delta_atk_scale": true, "init_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys: map[string]bool{"atk": true, "prob": true, "sluggish": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@cnt": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_4229_aphris", name: "谬因", sourceKey: "aphris_4229_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "cnt": true, "magic_resist_penetrate_fixed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true, "interval": true},
					3: map[string]bool{"atk": true, "attack@atk_scale": true, "attack@extra_atk_scale": true, "attack@extra_sluggish": true, "attack@max_times": true, "attack@origin_sluggish": true, "attack@trigger_time": true, "base_attack_time": true, "charge_time": true, "mode_default": true, "mode_down": true, "token_recharge_cnt": true},
				},
			},
		},
		{
			charID: "char_4234_pedro", name: "佩德洛", sourceKey: "pedro_4234_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "debuff_atk_scale": true, "max_target": true},
					2: map[string]bool{"atk_scale": true, "duration": true, "hp_ratio": true, "max_target": true, "taunt_level": true},
				},
			},
		},
		{
			charID: "char_1049_catap2", name: "雷狼龙S空爆", sourceKey: "catap2_1049_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"catap2_s[atk_equip].atk": true, "extend_duration_ratio_each": true, "s2_damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_magic": true, "attack@atk_magic": true, "base_attack_time": true, "cost": true},
					2: map[string]bool{"atk": true, "attack@atk": true, "attack@def": true, "attack@extra_magic_atk_scale": true, "attack@extra_physic_atk_scale": true, "cost": true, "def": true, "retrigger_cost": true},
				},
			},
		},
		{
			charID: "char_4215_buddy", name: "罗德岛隐秘队", sourceKey: "buddy_4215_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"attack@atk_scale_boom": true, "attack@boom_duration": true, "attack@cost": true, "attack@max_boom_cnt": true, "attack@stun_duration": true, "max_cnt": true},
			},
		},
		{
			charID: "char_4226_veen", name: "维伊", sourceKey: "veen_4226_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"merge_cnt": true, "times": true},
				TalentKeys: map[string]bool{"atk": true, "attack@duration": true, "attack@max_stack_cnt": true, "attack@value": true, "attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"attack@veen_s_2_buff[stack].atk": true, "attack@veen_s_2_buff[stack].attack_speed": true, "attack@veen_s_2_buff[stack].max_stack_cnt": true, "base_attack_time": true},
					3: map[string]bool{"attack@base_atk_scale": true, "attack@bounce_atk_scale": true, "attack@delay": true, "attack@trigger_time": true, "attack_speed": true, "merge_hit_cnt": true},
				},
			},
		},
		{
			charID: "char_4225_tanya", name: "裂响", sourceKey: "tanya_4225_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"ep_damage_resistance[other]": true, "ep_damage_resistance[water]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ep_heal": true, "max_hp": true},
					2: map[string]bool{"cnt": true, "def": true, "ep_damage_ratio": true, "max_stack_cnt": true},
				},
			},
		},
		{
			charID: "char_1051_headb2", name: "怒潮凛冬", sourceKey: "headb2_1051_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"attack@ability_range_radius": true, "attack@atk_scale_2": true},
				TalentKeys: map[string]bool{"atk": true, "attack@sluggish": true, "attack@splash_atk_scale": true, "damage_scale": true, "def": true, "scale_bonus": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk": true, "def": true, "headb2_s_2[second].atk": true, "headb2_s_2[second].def": true, "sp_per_highland": true},
					3: map[string]bool{"atk_base": true, "atk_scale": true, "atk_step": true, "splash_atk_scale_bonus": true, "unmovable": true},
				},
			},
		},
		{
			charID: "char_4224_turdus", name: "乌啾", sourceKey: "turdus_4224_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"attack@chain.atk_scale": true, "attack@chain.max_target": true, "chain.atk_scale": true, "chain.max_target": true},
				TalentKeys: map[string]bool{"attack@chain.atk_scale_2": true, "chain.atk_scale_2": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@chain.extra_value": true, "attack_speed": true},
					2: map[string]bool{"bonus_duration": true, "turdus_s2[continues_heal].heal_scale": true, "turdus_s2[self_damage].hp_ratio": true},
				},
			},
		},
		{
			charID: "char_4223_botany", name: "伯塔尼", sourceKey: "botany_4223_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "botany_s1_extra.atk_scale": true, "botany_s1_extra.ep_damage_ratio": true, "ep_damage_ratio": true},
					2: map[string]bool{"attack@ep_break_recover_speed": true, "attack@ep_damage_ratio": true, "attack@extra_atk_scale": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_4037_demetr", name: "贝洛内", sourceKey: "demetr_4037_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack@def": true, "attack@def_dec_duration": true, "attack@limited_stack_cnt": true, "attack@s2_limited_stack_cnt": true, "dec_prob": true, "init_prob": true, "max_add_on_scale": true, "max_hp_ratio": true, "min_add_on_scale": true, "min_hp_ratio": true, "trig_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@max_target": true, "attack_speed": true},
					3: map[string]bool{"attack@demetr_s3[bonus].atk": true, "attack@demetr_s3[bonus].attack_speed": true, "attack@demetr_s3[bonus].prob": true, "attack@demetr_s3[bonus].prob_atk_scale": true, "attack@demetr_s3[target_timer].interval": true, "attack@demetr_s3[target_timer].time_stack": true, "attack@finish_listener_duration": true},
				},
			},
		},
		{
			charID: "char_4031_liesel", name: "复奏", sourceKey: "liesel_4031_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_scale": true, "min_target_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk_scale": true, "liesel_s_2[dot].atk_scale": true, "liesel_s_2[dot].duration": true, "max_target_cnt": true},
				},
			},
		},
		{
			charID: "char_4222_taraxa", name: "风絮", sourceKey: "taraxa_4222_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"block_cnt": true, "damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@base_attack_time": true, "attack@fly_duration": true, "attack@fly_end_duration": true, "attack@fly_height": true, "attack@heal_scale": true},
					2: map[string]bool{"attack@atk": true, "attack@fly_duration": true, "attack@fly_end_duration": true, "attack@fly_height": true, "attack@heal_scale": true, "attack@heal_scale_2": true, "attack@splash_num": true},
				},
			},
		},
		{
			charID: "char_4221_ju", name: "矩", sourceKey: "ju_4221_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"interval": true, "move_speed": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale_s1": true},
					2: map[string]bool{"atk": true, "atk_scale_s2_extra": true, "attack@max_target_s2": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_4056_titi", name: "缇缇", sourceKey: "titi_4056_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"scale": true},
				TalentKeys: map[string]bool{"attack_speed": true, "damage_atk_scale": true, "extra_atk_scale": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@prob": true, "attack@sleep": true},
					2: map[string]bool{"atk": true, "talent_scale": true},
					3: map[string]bool{"atk": true, "attack@max_target": true, "attack@sleep": true, "max_atk_scale": true, "max_target": true, "min_atk_scale": true, "range_radius": true, "sleep": true},
				},
			},
		},
		{
			charID: "char_1022_flwr2", name: "撷英调香师", sourceKey: "flwr2_1022_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cnt": true, "def": true, "duration": true, "heal_scale": true},
					2: map[string]bool{"attack@atk": true, "attack@buff_duration": true, "attack@hp_ratio": true, "attack_speed": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_4212_nasti", name: "娜斯提", sourceKey: "nasti_4212_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true, "nasti_t2[add_sp].interval": true, "nasti_t2[res].damage_resistance": true, "nasti_t2[res_plus].damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true, "talent@def": true},
					2: map[string]bool{"attack@nasti_s2[update_shield].interval": true, "attack@nasti_s2[update_shield].shield_each_hp_rate": true, "attack@nasti_s2[update_shield].shield_max_hp_rate": true, "talent@shield_each_hp_rate": true, "talent@shield_max_hp_rate": true},
					3: map[string]bool{"atk": true, "def": true},
				},
			},
		},
		{
			charID: "char_4214_cairn", name: "响石", sourceKey: "cairn_4214_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"ep_damage_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"max_hp": true},
					2: map[string]bool{"atk_scale": true, "buff_duration": true, "ep_damage_ratio": true, "shield_hp_ratio": true, "shield_max_hp_ratio": true},
				},
			},
		},
		{
			charID: "char_1047_halo2", name: "溯光星源", sourceKey: "halo2_1047_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"sluggish": true},
				TalentKeys: map[string]bool{"attack_speed": true, "halo2_t_1[weak].damage_scale": true, "halo2_t_1[weak].damage_scale_add": true, "halo2_t_1[weak].damage_scale_max": true, "halo2_t_1[weak].interval": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@chain.max_target": true, "attack@projectile_range": true},
					2: map[string]bool{"ability_range_radius": true, "atk_scale": true, "atk_scale_link": true, "force": true, "max_target": true, "max_target_attack": true, "sluggish": true},
					3: map[string]bool{"atk": true, "attack@atk_share": true, "attack@max_target": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4211_snhunt", name: "雪猎", sourceKey: "snhunt_4211_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true, "value": true},
				TalentKeys: map[string]bool{"atk_scale": true, "cold": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk_scale_1": true, "atk_scale_2": true, "ct": true},
				},
			},
		},
		{
			charID: "char_394_hadiya", name: "哈蒂娅", sourceKey: "hadiya_394_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "max_stack_cnt": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "extra.atk": true, "retrigger_cost": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "cost": true, "extra.duration": true, "retrigger_cost": true},
				},
			},
		},
		{
			charID: "char_4204_mantra", name: "真言", sourceKey: "mantra_4204_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "element_atk_scale": true, "ep_damage_ratio": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@chain.atk_scale": true, "attack@element_atk_scale": true, "attack@ep_damage_ratio": true, "attack@times": true, "base_attack_time": true, "chain_times": true},
					3: map[string]bool{"atk": true, "atk_scale": true, "attack@max_target": true, "chain_times": true, "interval_projectile_trigger": true, "max_target": true, "max_trigger_cnt": true, "per_active": true},
				},
			},
		},
		{
			charID: "char_4184_dolris", name: "三角初华", sourceKey: "dolris_4184_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_to_hp_recovery_ratio": true},
				TalentKeys: map[string]bool{"atk_scale": true, "attack@heal_cd": true, "attack@heal_scale": true, "normal_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk": true, "attack@def": true, "attack@heal_value_s1": true},
					2: map[string]bool{"attack@atk": true, "attack@atk_scale": true, "attack@heal_scale": true, "interval": true},
				},
			},
		},
		{
			charID: "char_4183_mortis", name: "若叶睦", sourceKey: "mortis_4183_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk": true, "duration": true, "max_hp": true, "talent_override_rangeid_flag": true},
				TalentKeys: map[string]bool{"cnt": true, "damage_resistance": true, "dark_damage_mul_factor": true, "def": true, "delta_time": true, "max_hp": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"block_cnt": true, "def": true, "taunt_level": true},
					2: map[string]bool{"attack@atk_scale": true, "base_attack_time": true, "value": true},
				},
			},
		},
		{
			charID: "char_4186_tmoris", name: "八幡海铃", sourceKey: "tmoris_4186_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"prob": true},
				TalentKeys: map[string]bool{"cnt": true, "damage_scale": true, "mark": true, "prob": true, "sluggish": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "times": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@interval": true, "fear": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_4185_amoris", name: "祐天寺若麦", sourceKey: "amoris_4185_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"attack@ability_range_radius": true, "attack@atk_scale_2": true},
				TalentKeys: map[string]bool{"atk": true, "attack@atk_scale_2": true, "cnt": true, "damage_scale": true, "interval": true, "prob": true, "weak[limit]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale_heavy": true, "attack@atk_scale_light": true},
					2: map[string]bool{"attack@atk_scale_heavy": true, "attack@atk_scale_light": true},
				},
			},
		},
		{
			charID: "char_1044_hsgma2", name: "斩业星熊", sourceKey: "hsgma2_1044_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"hsgma2_t_1[heal].hp_recovery_per_sec_by_max_hp_ratio": true, "hsgma2_t_1[heal].interval": true, "interval": true, "max_atk": true, "max_hp_ratio": true, "max_magic_resistance": true, "max_minus_hp_ratio": true, "min_atk": true, "min_hp_ratio": true, "min_magic_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "atk_scale": true, "def": true},
					2: map[string]bool{"attack@atk_scale": true, "heal_ratio": true, "interval": true, "shield_atk_scale": true, "sluggish": true},
					3: map[string]bool{"atk": true, "attack@max_target": true, "before_dead_duration": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4203_kichi", name: "吉星", sourceKey: "kichi_4203_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"damage_scale": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "base_attack_time": true, "max_stack_cnt": true},
					2: map[string]bool{"atk": true, "attack@sluggish": true, "attack@stun": true, "attack@unmoveable": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4199_makiri", name: "松桐", sourceKey: "makiri_4199_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "interval": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cnt": true, "cost": true, "value": true},
					2: map[string]bool{"cost": true, "cost_decrease": true, "interval": true, "makiri_s_2[passive].atk": true, "makiri_s_2[passive].hp_recovery_per_sec_by_max_hp_ratio": true, "max_hp": true, "max_stack_cnt": true, "value": true},
				},
			},
		},
		{
			charID: "char_1043_leizi2", name: "司霆惊蛰", sourceKey: "leizi2_1043_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk": true, "max_stack_cnt": true, "mid_stack_cnt": true},
				TalentKeys: map[string]bool{"atk_scale[skill_up]": true, "atk_scale_t": true, "atk_scale_t2": true, "interval": true, "not_combat": true, "times": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale_s1": true},
					2: map[string]bool{"attack@atk_scale_s2": true, "attack@max_target_s2": true, "thunder_atk": true, "thunder_max_stack_cnt": true},
					3: map[string]bool{"attack@atk_scale_current": true, "attack@atk_scale_s3": true, "attack@range_radius": true, "base_attack_time": true, "not_combat": true, "prob": true},
				},
			},
		},
		{
			charID: "char_4196_reckpr", name: "录武官", sourceKey: "reckpr_4196_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "duration": true, "max_stack_cnt": true, "prob": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cnt": true, "heal_scale": true, "max_target": true},
					2: map[string]bool{"atk": true, "attack@buff_duration": true, "attack@fixed_heal_value": true},
				},
			},
		},
		{
			charID: "char_4198_christ", name: "Miss.Christine", sourceKey: "christ_4198_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@ep_damage_ratio": true, "attack@max_target": true},
					2: map[string]bool{"atk": true, "atk_scale": true, "atk_scale_ep": true, "interval": true, "projectile_delay_time": true, "projectile_range": true},
				},
			},
		},
		{
			charID: "char_4193_lemuen", name: "蕾缪安", sourceKey: "lemuen_4193_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"add_count": true, "atk": true, "damage_scale": true, "ex_add_count": true, "interval": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "attack@trigger_time": true},
					2: map[string]bool{"atk": true, "attack@aim_duration": true, "attack@ex_atk_scale": true, "attack@fin_atk_scale": true, "attack@interval": true, "attack@main_atk_scale": true, "attack@trig_cnt": true, "attack@trigger_time": true, "attack_speed": true},
					3: map[string]bool{"attack@aim_interval": true, "attack@dist_1": true, "attack@dist_2": true, "attack@emit_offset": true, "attack@limited_hit_time": true, "attack@proj_atk_scale_1": true, "attack@proj_atk_scale_2": true, "attack@projectile_range": true, "attack@trigger_time": true},
				},
			},
		},
		{
			charID: "char_4194_rmixer", name: "信仰搅拌机", sourceKey: "rmixer_4194_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "def": true, "duration": true, "interval": true, "max_stack_cnt": true, "shield": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "charge": true},
					2: map[string]bool{"ammo_cost": true, "atk": true, "attack@trigger_time": true, "def": true},
					3: map[string]bool{"ammo": true, "atk": true, "attack@max_target": true, "attack@trigger_time": true, "base_attack_time": true, "def": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4187_graceb", name: "聆音", sourceKey: "graceb_4187_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "atk_bonus": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "ep_damage_ratio": true, "mode": true},
					2: map[string]bool{"atk_scale": true, "ct": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_4178_alanna", name: "阿兰娜", sourceKey: "alanna_4178_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true, "def_penetrate_fixed_bb": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true, "extend_time": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "cnt": true, "multi": true},
				},
			},
		},
		{
			charID: "char_445_wscoot", name: "骋风", sourceKey: "wscoot_445_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk": true, "half_cnt_for_fx": true, "max_stack_cnt": true},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true, "def": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_450_necras", name: "死芒", sourceKey: "necras_450_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "base_attack_time": true, "block_cnt": true, "damage_scale": true, "def": true, "hp_ratio": true, "magic_resistance": true, "max_hp": true, "max_token_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "range_radius": true},
					2: map[string]bool{"additional_token_cnt": true, "atk_scale": true, "hit_duration": true, "interval": true, "max_target": true},
					3: map[string]bool{"attack@ability_range_forward_extend": true, "attack@atk": true, "attack@atk_scale": true, "attack@block_cnt": true, "attack@def": true, "attack@hp_ratio": true, "attack@magic_resistance": true, "attack@max_hp": true, "attack@max_stack_cnt": true, "attack@max_valid_stack_cnt": true, "attack@necras_s_3[attack_cnt].max_stack_cnt": true},
				},
			},
		},
		{
			charID: "char_4177_brigid", name: "水灯心", sourceKey: "brigid_4177_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"prob": true, "trigger_damage_count": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "times": true},
					2: map[string]bool{"atk": true, "attack@cut_duration": true, "attack@cut_scale": true, "attack@interval": true, "attack@projectile_delay_time": true, "attack@sluggish": true},
				},
			},
		},
		{
			charID: "char_4173_nowell", name: "诺威尔", sourceKey: "nowell_4173_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"heal_scale_up": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"heal_scale": true, "interval": true, "max_target": true, "nowell_s_2[immediately_heal].heal_scale": true, "one_minus_status_resistance": true, "status_resistance[limit]": true},
				},
			},
		},
		{
			charID: "char_1040_blaze2", name: "烛煌", sourceKey: "blaze2_1040_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"dynamic": true, "ep_damage_scale": true, "hp_ratio": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "element_multiplier": true, "interval": true, "max_duration": true, "range_radius": true},
					2: map[string]bool{"atk": true, "atk_scale": true, "attack@hp_ratio": true, "attack@max_target": true, "base_attack_time": true, "element_damage_scale": true, "move_speed": true},
					3: map[string]bool{"ammo_recover": true, "atk": true, "attack@atk_scale": true, "attack@trigger_time": true, "base_attack_time": true, "lose_hp_scale": true, "skill_max_trigger_time": true},
				},
			},
		},
		{
			charID: "char_4172_xingzh", name: "行箸", sourceKey: "xingzh_4172_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"heal_scale": true},
					2: map[string]bool{"attack@max_target": true, "attack@xingzh_s_2[heal].atk_to_hp_recovery_ratio": true, "attack@xingzh_s_2[heal].interval": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_1039_thorn2", name: "引星棘刺", sourceKey: "thorn2_1039_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "attack_speed_ally": true, "attack_speed_ally_extra": true, "attack_speed_enemy": true, "attack_speed_enemy_extra": true, "cnt": true, "projectile_extend": true, "projectile_extend_max": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "hp_recovery_per_sec_ratio": true, "projectile_delay_time": true, "projectile_range": true},
					2: map[string]bool{"atk_scale": true, "heal_scale": true, "hp_recovery_per_sec": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "hp_recovery_per_sec_ratio_chr": true, "projectile_delay_time": true, "projectile_move_speed": true, "projectile_range": true, "remaining_time": true, "value": true},
					3: map[string]bool{"atk": true, "atk_per_interval": true, "atk_scale": true, "atk_scale_per_interval": true, "def": true, "def_per_interval": true, "interval": true, "magic_resistance": true, "magic_resistance_per_interval": true, "max_atk": true, "max_atk_scale": true, "max_def": true, "max_magic_resistance": true, "max_stack_cnt": true, "max_target_token": true, "projectile_delay_time": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
