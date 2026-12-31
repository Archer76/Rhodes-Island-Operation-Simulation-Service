package main

import (
	"rios-sim/core"
)

func init() { registerRosterA() }

func registerRosterA() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_4056_titi", name: "缇缇", sourceKey: "titi_4056_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"scale": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "damage_atk_scale": true, "extra_atk_scale": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@prob": true, "attack@sleep": true},
					2: map[string]bool{"atk": true, "talent_scale": true},
					3: map[string]bool{"atk": true, "attack@max_target": true, "attack@sleep": true, "max_atk_scale": true, "max_target": true, "min_atk_scale": true, "range_radius": true, "sleep": true},
				},
			},
		},
		{
			charID: "char_4212_nasti", name: "娜斯提", sourceKey: "nasti_4212_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true, "nasti_t2[add_sp].interval": true, "nasti_t2[res].damage_resistance": true, "nasti_t2[res_plus].damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true, "talent@def": true},
					2: map[string]bool{"attack@nasti_s2[update_shield].interval": true, "attack@nasti_s2[update_shield].shield_each_hp_rate": true, "attack@nasti_s2[update_shield].shield_max_hp_rate": true, "talent@shield_each_hp_rate": true, "talent@shield_max_hp_rate": true},
					3: map[string]bool{"atk": true, "def": true},
				},
			},
		},
		{
			charID: "char_1047_halo2", name: "溯光星源", sourceKey: "halo2_1047_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "halo2_t_1[weak].damage_scale": true, "halo2_t_1[weak].damage_scale_add": true, "halo2_t_1[weak].damage_scale_max": true, "halo2_t_1[weak].interval": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@chain.max_target": true, "attack@projectile_range": true},
					2: map[string]bool{"ability_range_radius": true, "atk_scale": true, "atk_scale_link": true, "force": true, "max_target": true, "max_target_attack": true, "sluggish": true},
					3: map[string]bool{"atk": true, "attack@atk_share": true, "attack@max_target": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_394_hadiya", name: "哈蒂娅", sourceKey: "hadiya_394_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "max_stack_cnt": true, "stun": true},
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
				TalentKeys:     map[string]bool{"atk_scale": true, "prob": true},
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
				TraitKeys:      map[string]bool{"atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "attack@heal_cd": true, "attack@heal_scale": true, "normal_cnt": true},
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
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true, "talent_override_rangeid_flag": true},
				TalentKeys:     map[string]bool{"cnt": true, "damage_resistance": true, "dark_damage_mul_factor": true, "def": true, "delta_time": true, "max_hp": true, "prob": true},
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
				TraitKeys:      map[string]bool{"prob": true},
				TalentKeys:     map[string]bool{"cnt": true, "damage_scale": true, "mark": true, "prob": true, "sluggish": true},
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
				TraitKeys:      map[string]bool{"attack@ability_range_radius": true, "attack@atk_scale_2": true},
				TalentKeys:     map[string]bool{"atk": true, "attack@atk_scale_2": true, "cnt": true, "damage_scale": true, "interval": true, "prob": true, "weak[limit]": true},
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
				TalentKeys:     map[string]bool{"hsgma2_t_1[heal].hp_recovery_per_sec_by_max_hp_ratio": true, "hsgma2_t_1[heal].interval": true, "interval": true, "max_atk": true, "max_hp_ratio": true, "max_magic_resistance": true, "max_minus_hp_ratio": true, "min_atk": true, "min_hp_ratio": true, "min_magic_resistance": true},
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
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"damage_scale": true, "max_stack_cnt": true},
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
				TalentKeys:     map[string]bool{"atk": true, "interval": true},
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
				TraitKeys:      map[string]bool{"atk": true, "max_stack_cnt": true, "mid_stack_cnt": true},
				TalentKeys:     map[string]bool{"atk_scale[skill_up]": true, "atk_scale_t": true, "atk_scale_t2": true, "interval": true, "not_combat": true, "times": true},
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
				TalentKeys:     map[string]bool{"attack_speed": true, "duration": true, "max_stack_cnt": true, "prob": true, "sp": true},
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
				TalentKeys:     map[string]bool{"atk_scale": true},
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
				TalentKeys:     map[string]bool{"add_count": true, "atk": true, "damage_scale": true, "ex_add_count": true, "interval": true},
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
				TalentKeys:     map[string]bool{"attack_speed": true, "def": true, "duration": true, "interval": true, "max_stack_cnt": true, "shield": true},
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
				TalentKeys:     map[string]bool{"atk": true, "atk_bonus": true},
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
				TalentKeys:     map[string]bool{"cnt": true, "def_penetrate_fixed_bb": true},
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
				TraitKeys:      map[string]bool{"atk": true, "half_cnt_for_fx": true, "max_stack_cnt": true},
				TalentKeys:     map[string]bool{"atk_scale": true},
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
				TalentKeys:     map[string]bool{"atk": true, "base_attack_time": true, "block_cnt": true, "damage_scale": true, "def": true, "hp_ratio": true, "magic_resistance": true, "max_hp": true, "max_token_cnt": true},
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
				TalentKeys:     map[string]bool{"prob": true, "trigger_damage_count": true},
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
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"heal_scale_up": true},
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
				TalentKeys:     map[string]bool{"dynamic": true, "ep_damage_scale": true, "hp_ratio": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "stun": true},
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
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"damage_resistance": true},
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
				TalentKeys:     map[string]bool{"atk": true, "attack_speed_ally": true, "attack_speed_ally_extra": true, "attack_speed_enemy": true, "attack_speed_enemy_extra": true, "cnt": true, "projectile_extend": true, "projectile_extend_max": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "hp_recovery_per_sec_ratio": true, "projectile_delay_time": true, "projectile_range": true},
					2: map[string]bool{"atk_scale": true, "heal_scale": true, "hp_recovery_per_sec": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "hp_recovery_per_sec_ratio_chr": true, "projectile_delay_time": true, "projectile_move_speed": true, "projectile_range": true, "remaining_time": true, "value": true},
					3: map[string]bool{"atk": true, "atk_per_interval": true, "atk_scale": true, "atk_scale_per_interval": true, "def": true, "def_per_interval": true, "interval": true, "magic_resistance": true, "magic_resistance_per_interval": true, "max_atk": true, "max_atk_scale": true, "max_def": true, "max_magic_resistance": true, "max_stack_cnt": true, "max_target_token": true, "projectile_delay_time": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		if d.charID == dolrisID {
			registerOperatorHandler(dolrisHandler{d})
			continue
		}
		registerOperatorHandler(d)
	}

	for _, d := range []declarativePluginOp{
		{
			charID: "char_4164_tecno", name: "特克诺", sourceKey: "tecno_4164_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_token_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "block_cnt": true, "def": true, "max_hp": true},
					2: map[string]bool{"attack_speed": true, "tecno_s_2[token][mode].attack_speed": true},
				},
			},
		},
		{
			charID: "char_4163_rosesa", name: "瑰盐", sourceKey: "rosesa_4163_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "heal_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "heal_scale": true},
					2: map[string]bool{"attack@damage_scale": true, "attack@final_duration": true, "attack@interval": true, "base_attack_time": true, "damage_reduce_scale_display": true},
				},
			},
		},
		{
			charID: "char_4026_vulpis", name: "忍冬", sourceKey: "vulpis_4026_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "delta_cost_increase_time": true, "interval": true, "vulpis_t_2[heal][interval].hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true, "ct": true, "extra_damage_ratio": true},
					2: map[string]bool{"atk_scale": true, "cost": true, "ct": true, "max_target": true, "sluggish": true, "stun": true},
					3: map[string]bool{"atk": true, "attack@stun": true, "attack_speed": true, "cost": true},
				},
			},
		},
		{
			charID: "char_1502_crosly", name: "弑君者", sourceKey: "crosly_1502_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_hitrate_magical": true, "damage_hitrate_physical": true, "damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "prob": true},
					2: map[string]bool{"attack@atk_scale_s2": true, "duration": true, "talent_scale": true, "taunt_level": true},
					3: map[string]bool{"attack@atk_scale_s3": true, "attack@hit_interval": true, "attack@s3_cd": true, "attack@stun": true, "attack@times": true, "mark_duration": true},
				},
			},
		},
		{
			charID: "char_4155_talr", name: "裁度", sourceKey: "talr_4155_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true, "interval": true},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ability_range_forward_extend": true, "atk": true},
					2: map[string]bool{"atk_scale": true, "cost_display": true, "max_target": true, "talr_s_2[cost].cost": true, "talr_s_2[cost].interval": true},
				},
			},
		},
		{
			charID: "char_4165_ctrail", name: "云迹", sourceKey: "ctrail_4165_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@height_offset": true, "duration": true, "prob": true},
					2: map[string]bool{"atk": true, "attack@height_offset": true, "attack@max_target": true, "attack@max_walk_target": true, "attack@sluggish": true},
				},
			},
		},
		{
			charID: "char_1019_siege2", name: "维娜·维多利亚", sourceKey: "siege2_1019_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "damage_resistance": true, "not_combat": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "buff_stack_cnt": true, "sp_recovery_per_sec": true},
					3: map[string]bool{"atk": true, "attack@max_target": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_487_bobb", name: "波卜", sourceKey: "bobb_487_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack@dmg_duration": true, "attack@ep_damage_ratio_talent": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "ep_damage_ratio": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@ep_damage_ratio": true, "attack@projectile_life_time": true},
				},
			},
		},
		{
			charID: "char_4162_cathy", name: "凯瑟琳", sourceKey: "cathy_4162_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"s1_atk": true, "s1_def": true},
					2: map[string]bool{"def": true, "interval": true, "max_hp": true, "overwrite_ratio": true},
				},
			},
		},
		{
			charID: "char_4141_marcil", name: "玛露西尔", sourceKey: "marcil_4141_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "attack_speed": true, "def": true, "interval": true, "mana_add": true, "mana_init": true, "mana_max": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "chant_duration": true, "mana_init": true, "mana_max": true, "skill_cost_min_sp": true, "sp_cost": true},
					2: map[string]bool{"atk": true, "attack@sluggish": true, "attack@stun": true, "attack_speed": true, "chant_duration": true, "mana_init": true, "mana_max": true, "skill_cost_min_sp": true, "sp_cost": true},
					3: map[string]bool{"atk_scale": true, "chant_duration": true, "extra_chant_duration": true, "interval": true, "mana_init": true, "mana_max": true, "skill_cost_min_sp": true, "sp_cost_extra": true, "stun": true, "trig_cnt": true},
				},
			},
		},
		{
			charID: "char_4144_chilc", name: "齐尔查克", sourceKey: "chilc_4144_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"immune_duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"floor": true, "ground": true, "mid_cost": true, "prob_add": true, "prob_minus": true, "prob_stay": true, "step": true},
					2: map[string]bool{"attack_speed": true, "cost": true, "prob": true},
				},
			},
		},
		{
			charID: "char_4143_sensi", name: "森西", sourceKey: "sensi_4143_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def": true, "heal_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true, "heal_scale": true, "max_hp": true, "up_duration": true},
					2: map[string]bool{"heal_scale": true, "magic_sp": true, "tick_heal_scale": true},
				},
			},
		},
		{
			charID: "char_4058_pepe", name: "佩佩", sourceKey: "pepe_4058_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@ability_range_radius": true, "attack@atk_scale_2": true},
				TalentKeys:     map[string]bool{"atk": true, "max_sp": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "attack_speed_extra": true, "max_stack_cnt": true},
					3: map[string]bool{"atk": true, "attack@ability_range_forward_extend": true, "attack@atk": true, "attack@max_stack_cnt": true, "attack@stun": true, "attack@stun_main": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4138_narant", name: "娜仁图亚", sourceKey: "narant_4138_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack@steal_atk": true, "attack@steal_atk_max": true, "attack@steal_def": true, "attack@steal_def_max": true, "damage_hitrate_magical": true, "damage_hitrate_physical": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ability_range_forward_extend": true, "attack@atk_scale": true, "attack@times": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@atk_scale_comeback": true, "attack@move_ahead_time": true, "attack@projectile_range": true, "attack@sluggish": true},
					3: map[string]bool{"atk_scale_aoe": true, "attack@aoe.max_target": true, "attack@atk_scale": true, "cnt": true, "sluggish": true},
				},
			},
		},
		{
			charID: "char_4140_lasher", name: "衡沙", sourceKey: "lasher_4140_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true, "damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "cnt": true, "sluggish": true},
				},
			},
		},
		{
			charID: "char_4139_papyrs", name: "莎草", sourceKey: "papyrs_4139_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@chain.atk_scale": true, "attack@chain.max_target": true},
				TalentKeys:     map[string]bool{"attack@scale": true, "attack@shield_duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"heal_scale": true, "shield_scale_skill": true},
					2: map[string]bool{"atk": true, "attack@chain.extra_value": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4146_nymph", name: "妮芙", sourceKey: "nymph_4146_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "element_atk_scale": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@ep_damage_ratio": true, "attack@extra_ep_damage_scale": true},
					2: map[string]bool{"atk_scale": true, "ct": true, "element_atk_scale": true, "ep_damage_ratio": true, "fear": true, "projectile_range": true},
					3: map[string]bool{"atk": true, "attack@magic_atk_scale": true, "attack@max_target": true, "attack@split_atk_scale": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_4147_mitm", name: "渡桥", sourceKey: "mitm_4147_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"aoe_damage_scale": true, "cost": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "block_cnt_display": true, "mitm_s_2[cost].cost": true, "mitm_s_2[cost].display": true, "mitm_s_2[cost].interval": true, "mitm_s_2[to_token].block_cnt": true, "mitm_s_2[to_token].def": true, "mitm_s_2[to_token].hp": true, "mode": true},
				},
			},
		},
		{
			charID: "char_4079_haini", name: "海霓", sourceKey: "haini_4079_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "max_target": true},
					2: map[string]bool{"atk": true, "attack@max_talent_up": true, "attack@max_target": true, "attack@move_speed": true, "attack@talent_up": true},
				},
			},
		},
		{
			charID: "char_4137_udflow", name: "深巡", sourceKey: "udflow_4137_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage": true, "damage_seamonster": true, "duration": true, "interval": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "attack@sluggish": true, "attack_speed": true, "mode": true},
				},
			},
		},
		{
			charID: "char_1037_amiya3", name: "阿米娅", sourceKey: "amiya3_1037_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"scale": true},
				TalentKeys:     map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true, "max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true, "heal_scale": true},
					2: map[string]bool{"amiya3_s_2[debuff].attack_speed": true, "amiya3_s_2[debuff].duration": true, "amiya3_s_2[debuff].move_speed": true, "atk": true, "atk_scale": true, "max_stack_cnt": true, "skill_max_trigger_time": true},
				},
			},
		},
		{
			charID: "char_4134_cetsyr", name: "魔王", sourceKey: "cetsyr_4134_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"attack@trait_mul": true, "cnt": true, "cooldown": true, "damage_resistance": true, "dynamic_spd": true, "range_radius": true, "talent_duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_to_hp_recovery_ratio": true, "talent_cool_down": true},
					2: map[string]bool{"atk_scale": true, "attack@atk": true, "dynamic_spd": true, "extra_cnt": true, "outside_radius": true, "unmoveable_duration": true},
					3: map[string]bool{"attack@atk_to_hp_recovery_ratio": true, "attack@cetsyr_s_3[cal_hp_ratio].interval": true, "attack@cetsyr_s_3[collect_hp_ratio].interval": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4130_luton", name: "露托", sourceKey: "luton_4130_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"def": true, "interval": true, "magic_atk_scale": true, "mode": true, "p_force": true},
				},
			},
		},
		{
			charID: "char_4123_ela", name: "艾拉", sourceKey: "ela_4123_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "cnt": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"damage_hitrate_magical": true, "damage_hitrate_physical": true, "duration": true, "projectile_range": true, "sluggish": true},
					2: map[string]bool{"attack@projectile_range": true, "def": true, "def_penetrate_fixed": true, "projectile_range": true, "stun": true},
					3: map[string]bool{"atk": true, "attack@trigger_time": true, "base_attack_time": true, "cnt": true, "damage_scale": true, "fake_damage_scale": true, "projectile_range": true, "sluggish": true, "weak[limit]": true},
				},
			},
		},
		{
			charID: "char_4125_rdoc", name: "医生", sourceKey: "rdoc_4125_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"dec_rate": true, "def_penetrate_fixed": true, "max_hp": true, "scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@trigger_time": true, "base_attack_time": true, "heal_scale": true, "skill_max_trigger_time": true},
					2: map[string]bool{"heal_scale": true, "skill_max_trigger_time": true},
				},
			},
		},
		{
			charID: "char_4124_iana", name: "双月", sourceKey: "iana_4124_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true, "talent_override_rangeid_flag": true},
				TalentKeys:     map[string]bool{"block_cnt": true, "damage_scale": true, "duration": true, "weak[limit]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"anti_invisible_duration": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_4023_rfalcn", name: "红隼", sourceKey: "rfalcn_4023_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "rfalcn_s_2[cost].cost": true, "rfalcn_s_2[cost].interval": true, "talent@prob_scaler": true, "value": true},
				},
			},
		},
		{
			charID: "char_4121_zuole", name: "左乐", sourceKey: "zuole_4121_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"hp_ratio": true, "min_attack_speed": true, "min_hp_ratio": true, "min_sp_recovery_per_sec": true, "prob_1": true, "prob_2": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "hp_ratio_double": true, "hp_ratio_tripple": true},
					2: map[string]bool{"atk": true, "block_cnt": true, "hp_ratio": true, "max_scale": true, "scale": true, "shield_decrease": true},
					3: map[string]bool{"atk_scale": true, "last_atk_bonus": true, "max_scale": true, "shield_duration": true, "shield_scale": true, "stun": true, "times": true},
				},
			},
		},
		{
			charID: "char_4119_wanqin", name: "万顷", sourceKey: "wanqin_4119_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"wanqin_t_1[hp_common].max_hp": true, "wanqin_t_1[hp_common].wanqin_t_1[hp_extra].max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true, "interval": true, "value": true},
					2: map[string]bool{"attack@attack_speed": true, "attack@heal_scale": true, "value": true, "wanqin_s_2[cost].cost": true, "wanqin_s_2[cost].interval": true},
				},
			},
		},
		{
			charID: "char_4117_ray", name: "莱伊", sourceKey: "ray_4117_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true, "value": true},
				TalentKeys:     map[string]bool{"atk": true, "damage_scale": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "force": true},
					2: map[string]bool{"atk": true, "respawn_time": true},
					3: map[string]bool{"attack@atk_scale": true, "attack@unmove_duration": true, "reload_interval": true, "sp": true},
				},
			},
		},
		{
			charID: "char_4116_blkkgt", name: "锏", sourceKey: "blkkgt_4116_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "def_penetrate": true, "not_combat": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale_s1": true, "max_target": true},
					2: map[string]bool{"blkkgt_s_2[blocked].trig_cnt": true, "blkkgt_s_2[not_blocked].trig_cnt": true, "dot_scale": true, "max_target": true, "prob": true},
					3: map[string]bool{"d_atk_scale": true, "d_hit_interval": true, "e_atk_scale_end": true, "e_force": true, "max_target": true, "p_force": true, "p_hit_interval": true, "prob": true},
				},
			},
		},
		{
			charID: "char_245_cello", name: "塑心", sourceKey: "cello_245_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"ep_damage_ratio": true, "ep_damage_scale": true, "sluggish": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "ep_damage_ratio": true},
					2: map[string]bool{"attack_speed": true, "ep_damage_ratio": true},
					3: map[string]bool{"atk": true, "cello_s_3[atk].atk": true, "cello_s_3[def].def": true, "cello_s_3[max_hp].max_hp": true, "scale_delta_to_one": true},
				},
			},
		},
		{
			charID: "char_4098_vvana", name: "薇薇安娜", sourceKey: "vvana_4098_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_resistance_pm": true, "damage_scale_m": true, "ep_damage_ratio_m": true, "prob": true, "super_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "attack@atk_scale_twice": true, "attack@prob_once": true, "attack@prob_twice": true, "attack@steal_atk_speed": true, "attack@steal_atk_speed_max": true, "block_cnt": true, "def": true},
					3: map[string]bool{"atk": true, "base_attack_time": true, "def": true, "duration_plus": true, "enhance_duration": true, "magic_resistance": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_4011_lessng", name: "止颂", sourceKey: "lessng_4011_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"add_atk_duration": true, "atk": true, "damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "talent_scale": true},
					3: map[string]bool{"lessng_s3[atk_scale].atk_scale": true, "magical_value": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4109_baslin", name: "深律", sourceKey: "baslin_4109_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"baslin_t[ally].magic_resistance": true, "baslin_t[self].magic_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ct": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "attack@scale": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4088_hodrer", name: "赫德雷", sourceKey: "hodrer_4088_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "atk_scale_2": true, "damage_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "hp_ratio": true},
					2: map[string]bool{"atk": true, "attack@stun": true, "base_attack_time": true, "block_cnt": true},
					3: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@buff_prob": true, "attack@damage": true, "attack@hp_ratio": true, "attack@stun": true, "attack@value": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4110_delphn", name: "戴菲恩", sourceKey: "delphn_4110_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"times": true, "times_2": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "damage_scale": true, "hp_ratio": true, "times_2": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "base_attack_time": true},
					2: map[string]bool{"atk": true, "attack@damage_addition": true, "attack@max_cnt": true, "damage_addition": true, "max_cnt": true},
				},
			},
		},
		{
			charID: "char_4107_vrdant", name: "维荻", sourceKey: "vrdant_4107_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true, "talent_override_rangeid_flag": true},
				TalentKeys:     map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"magic_resistance": true, "max_hp": true},
					2: map[string]bool{"attack_speed": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_1034_jesca2", name: "涤火杰西卡", sourceKey: "jesca2_1034_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true, "def": true, "prob": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true, "duration": true},
					2: map[string]bool{"atk": true, "base_attack_time": true, "prob": true},
					3: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@extrabomb.atk_scale": true, "attack@extrabomb.projectile_range": true, "attack@extrabomb.stun": true, "attack@trigger_time": true, "base_attack_time": true, "jesca2_s_3[def].def": true, "jesca2_s_3_token[def].def": true},
				},
			},
		},
		{
			charID: "char_4105_almond", name: "杏仁", sourceKey: "almond_4105_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "force": true},
					2: map[string]bool{"atk_scale": true, "force": true, "hit_duration": true, "hit_interval": true},
				},
			},
		},
		{
			charID: "char_4104_coldst", name: "冰酿", sourceKey: "coldst_4104_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true, "value": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "attack@delay": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@sluggish": true, "reload_interval": true},
				},
			},
		},
		{
			charID: "char_1033_swire2", name: "琳琅诗怀雅", sourceKey: "swire2_1033_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true, "interval": true},
				TalentKeys:     map[string]bool{"atk": true, "cost": true, "cost_multi": true, "hp_ratio": true, "max_stack_cnt": true, "sp": true, "trait_sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@heal_scale": true, "attack@sp": true, "sp": true},
					2: map[string]bool{"atk_scale": true, "attack@sp": true, "sluggish": true, "sp": true},
					3: map[string]bool{"atk_scale": true, "force": true, "sp": true},
				},
			},
		},
		{
			charID: "char_488_buildr", name: "青枳", sourceKey: "buildr_488_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"interval": true, "max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"atk": true, "buildr_s_2[b].atk": true, "buildr_s_2[b].cost": true, "buildr_s_2[b].def": true, "buildr_s_2[b].duration": true, "buildr_s_2[b].interval": true, "cost": true, "def": true, "duration": true},
				},
			},
		},
		{
			charID: "char_1032_excu2", name: "圣约送葬人", sourceKey: "excu2_1032_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"add_count": true, "add_count_max_stack": true, "prob": true, "prob_add": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@trigger_time": true, "def_penetrate_fixed": true},
					2: map[string]bool{"atk": true, "attack@trigger_time": true, "block_cnt": true, "def": true, "prob": true, "recover_cnt": true},
					3: map[string]bool{"atk": true, "attack@atk": true, "attack@final_atk_scale": true, "attack@max_stack_cnt": true, "attack@trigger_time": true, "base_attack_time": true, "trait_ratio": true},
				},
			},
		},
		{
			charID: "char_4015_spuria", name: "空构", sourceKey: "spuria_4015_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"hp_ratio": true},
				TalentKeys:     map[string]bool{"def_penetrate": true, "prob": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "prob": true, "stun_time": true},
				},
			},
		},
		{
			charID: "char_249_mlyss", name: "缪尔赛思", sourceKey: "mlyss_249_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"cnt": true, "cost": true, "runtime_cost": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true, "fake_cost": true, "mlyss_s_1[cost].cost": true, "mlyss_s_1[cost].interval": true},
					2: map[string]bool{"atk": true, "cost": true, "damage_resistance": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
					3: map[string]bool{"atk": true, "cost": true, "mlyss_s_3[token_melee_trigger].interval": true, "mlyss_s_3[unmoveable].duration": true},
				},
			},
		},
		{
			charID: "char_4027_heyak", name: "霍尔海雅", sourceKey: "heyak_4027_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "hp_ratio": true, "silence": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "levitate": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@levitate": true, "attack@prob": true},
					3: map[string]bool{"attack@levitate": true, "attack@max_atk_scale": true, "attack@min_atk_scale": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_1031_slent2", name: "淬羽赫默", sourceKey: "slent2_1031_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"atk_to_hp_recovery_ratio": true, "damage_resistance_base": true, "hp_ratio": true, "min_hp_ratio": true, "resistance_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"attack_speed": true, "damage_resistance_scale": true},
					3: map[string]bool{"atk": true, "grave_duration": true, "skill_max_trigger_time": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_154_morgan", name: "摩根", sourceKey: "morgan_154_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"min_atk": true, "min_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "attack@hp_ratio": true},
					2: map[string]bool{"attack@atk_scale": true, "hp_ratio": true, "morgan_s_2.hp_ratio": true, "shield_duration": true},
				},
			},
		},
		{
			charID: "char_491_humus", name: "休谟斯", sourceKey: "humus_491_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"def": true, "max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "value": true},
					2: map[string]bool{"block_cnt": true, "humus_s_2[peak_1].peak_performance.atk": true, "humus_s_2[peak_1].peak_performance.hp_ratio": true, "humus_s_2[peak_2].peak_performance.atk": true, "humus_s_2[peak_2].peak_performance.hp_ratio": true},
				},
			},
		},
		{
			charID: "char_1030_noirc2", name: "火龙S黑角", sourceKey: "noirc2_1030_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"atk": true, "attack@clear_attackcount_time": true, "hit_num": true, "min_attack_speed": true, "min_def": true, "min_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"multi_atk_scale": true, "multi_hit_interval": true, "multi_times": true, "nadao_duration": true, "nadaodonghua_duration": true},
					2: map[string]bool{"cnt": true, "multi_atk_scale": true, "multi_times": true},
				},
			},
		},
		{
			charID: "char_4077_palico", name: "泰拉大陆调查团", sourceKey: "palico_4077_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@append_atk_scale": true},
				TalentKeys:     map[string]bool{"attack@bomb_scale": true, "attack@prob1": true, "attack@prob2": true, "attack@prob3": true, "attack@prob4": true, "attack@sleep": true, "attack@stun": true},
			},
		},
		{
			charID: "char_4083_chimes", name: "铎铃", sourceKey: "chimes_4083_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@atk_scale": true, "attack@stun": true, "damage_resistance": true, "maxcnt": true},
				},
			},
		},
		{
			charID: "char_2024_chyue", name: "重岳", sourceKey: "chyue_2024_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true, "prob": true, "sp": true, "up_duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "times": true},
					2: map[string]bool{"atk_scale": true, "atk_scale_down": true, "max_target": true},
					3: map[string]bool{"atk_scale": true, "cast_cnt": true},
				},
			},
		},
		{
			charID: "char_4080_lin", name: "林", sourceKey: "lin_4080_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"def": true, "magic_resistance": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "interval": true, "prob": true, "sp": true, "stun": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@sluggish": true, "base_attack_time": true},
					2: map[string]bool{"attack_speed": true, "taunt_level": true},
					3: map[string]bool{"atk": true, "talent_scale": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
