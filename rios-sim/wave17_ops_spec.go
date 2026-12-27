package main

import (
	"rios-sim/core"
)

// wave17_ops_spec.go: 60 newest-to-oldest operators registered with exact gamedata blackboard claims.
func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_493_firwhl", name: "火哨", sourceKey: "firwhl_493_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "burn.atk_scale": true, "burn_duration": true},
					2: map[string]bool{"attack@burn.atk_scale": true, "attack@projectile_delay_time": true, "burn.atk_scale": true, "projectile_life_time": true},
				},
			},
		},
		{
			charID: "char_4078_bdhkgt", name: "截云", sourceKey: "bdhkgt_4078_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "runtime_cost": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk_scale": true, "interval": true, "move_speed": true, "projectile_delay_time": true, "projectile_range": true, "slow_down_duration": true},
				},
			},
		},
		{
			charID: "char_297_hamoni", name: "和弦", sourceKey: "hamoni_297_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"times": true},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "base_attack_time": true},
					2: map[string]bool{"base_attack_time": true, "damage_value": true, "move_speed": true},
				},
			},
		},
		{
			charID: "char_4017_puzzle", name: "谜图", sourceKey: "puzzle_4017_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "hp_ratio": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cost": true},
					2: map[string]bool{"attack@addtion_cnt": true, "attack@atk_scale_2": true, "attack@duration_2": true, "attack@max_cnt": true, "attack_speed": true, "cost": true},
				},
			},
		},
		{
			charID: "char_4065_judge", name: "斥罪", sourceKey: "judge_4065_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "born_hp_ratio": true, "higher_effect_hp_ratio": true, "kill_hp_ratio": true, "max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale_2": true, "judge_s_1_enhance_checker.atk_scale": true, "stun": true},
					2: map[string]bool{"atk_scale": true, "damage_resistance": true, "shield_scale": true},
					3: map[string]bool{"atk": true, "base_attack_time": true, "hp_ratio": true, "taunt_level": true},
				},
			},
		},
		{
			charID: "char_427_vigil", name: "伺夜", sourceKey: "vigil_427_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"cnt": true, "def_penetrate_fixed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"cost": true, "vigil_wolf_s_2.atk_scale": true, "vigil_wolf_s_2.cost": true, "vigil_wolf_s_2.hp_ratio": true},
					3: map[string]bool{"attack@vigil_s_3.atk_scale": true, "cost": true, "interval": true, "value": true},
				},
			},
		},
		{
			charID: "char_4014_lunacu", name: "子月", sourceKey: "lunacu_4014_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"base_attack_time": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"attack_speed": true, "lunacu_s_2[cam].cam_duration": true, "lunacu_s_2[start_cam].start_cam_duration": true},
				},
			},
		},
		{
			charID: "char_466_qanik", name: "雪绒", sourceKey: "qanik_466_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true, "mode": true},
					2: map[string]bool{"critical_damage_scale": true, "interval": true, "levitate_duration": true, "max_target": true, "trigger_atk_scale": true},
				},
			},
		},
		{
			charID: "char_4072_ironmn", name: "白铁", sourceKey: "ironmn_4072_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "fake_scale": true},
					2: map[string]bool{"atk": true, "def": true, "fake_interval": true},
					3: map[string]bool{"atk": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_4071_peper", name: "明椒", sourceKey: "peper_4071_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@chain.atk_scale": true, "attack@chain.max_target": true},
				TalentKeys:     map[string]bool{"hp_ratio": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "attack@chain.extra_value": true, "talent@hp_ratio": true},
				},
			},
		},
		{
			charID: "char_157_dagda", name: "达格达", sourceKey: "dagda_157_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "atk_up_each_time": true, "atk_up_max_value": true, "heal_scale": true, "max_hp": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@defensive_atk_scale": true, "damage_resistance": true},
					2: map[string]bool{"atk": true, "talent@prob": true},
				},
			},
		},
		{
			charID: "char_4066_highmo", name: "海沫", sourceKey: "highmo_4066_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "block_cnt": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "hp_ratio": true, "prob": true},
				},
			},
		},
		{
			charID: "char_4067_lolxh", name: "罗小黑", sourceKey: "lolxh_4067_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"interval": true, "move_speed": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true, "prob": true},
					2: map[string]bool{"atk": true, "attack@def_penetrate_fixed": true, "attack@hp_ratio": true},
				},
			},
		},
		{
			charID: "char_1026_gvial2", name: "百炼嘉维尔", sourceKey: "gvial2_1026_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "atk_add": true, "def": true, "def_add": true, "heal_scale_1": true, "heal_scale_2": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "attack@force": true, "block_cnt": true, "def": true},
					3: map[string]bool{"atk": true, "attack_speed": true, "block_cnt": true, "damage_resistance": true, "final_duration": true, "interval": true, "priority": true},
				},
			},
		},
		{
			charID: "char_4055_bgsnow", name: "鸿雪", sourceKey: "bgsnow_4055_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "atk_scale": true, "prob": true},
					2: map[string]bool{"atk_scale": true, "respawn_time": true},
					3: map[string]bool{"atk_scale": true, "base_attack_time": true, "bgsnow_s_3[atk_up].atk_scale": true},
				},
			},
		},
		{
			charID: "char_4048_doroth", name: "多萝西", sourceKey: "doroth_4048_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "attack@max_cnt": true, "cnt": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "def": true, "duration": true},
					2: map[string]bool{"atk_scale": true, "cnt": true, "cnt_2": true, "duration": true, "duration_2": true},
					3: map[string]bool{"atk_scale": true, "cnt": true, "interval": true, "sluggish": true},
				},
			},
		},
		{
			charID: "char_1027_greyy2", name: "承曦格雷伊", sourceKey: "greyy2_1027_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@append_atk_scale": true},
				TalentKeys:     map[string]bool{"attack@prob": true, "attack@sluggish": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk_scale": true, "ct": true, "interval": true, "prob": true, "projectile_delay_time": true, "sluggish": true},
				},
			},
		},
		{
			charID: "char_135_halo", name: "星源", sourceKey: "halo_135_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@chain.max_target": true, "attack@sluggish": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "interval": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "chain.max_target": true, "ct": true, "max_target": true, "sluggish": true},
					2: map[string]bool{"atk": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_4046_ebnhlz", name: "黑键", sourceKey: "ebnhlz_4046_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"times": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "cnt": true, "range_radius": true, "times_2": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "attack@cnt": true, "base_attack_time": true},
					2: map[string]bool{"atk_scale": true, "force": true},
					3: map[string]bool{"atk": true, "attack_speed": true, "talent_scale_multiplier": true},
				},
			},
		},
		{
			charID: "char_1024_hbisc2", name: "濯尘芙蓉", sourceKey: "hbisc2_1024_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"scale": true},
				TalentKeys:     map[string]bool{"damage_scale": true, "weak[magic][limit]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true, "hit_duration": true, "max_target": true, "move_speed": true},
				},
			},
		},
		{
			charID: "char_4047_pianst", name: "车尔尼", sourceKey: "pianst_4047_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "magic_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "magic_resistance": true},
					2: map[string]bool{"atk": true, "atk_scale": true, "interval": true, "max_hp": true, "max_stack_cnt": true, "pianst_s_2_fxbound_1": true, "pianst_s_2_fxbound_2": true, "taunt_level": true},
				},
			},
		},
		{
			charID: "char_1023_ghost2", name: "归溟幽灵鲨", sourceKey: "ghost2_1023_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true},
				TalentKeys:     map[string]bool{"atk_scale": true, "max_hp": true, "move_speed": true, "talent_override_rangeid_flag": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack_speed": true},
					3: map[string]bool{"atk": true, "attack@atk_scale_ex": true, "attack@hp_ratio": true, "base_attack_time": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_4009_irene", name: "艾丽妮", sourceKey: "irene_4009_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "attack_speed": true, "def_penetrate": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "levitate": true},
					2: map[string]bool{"atk_scale": true, "levitate": true, "max_target": true, "value": true},
					3: map[string]bool{"atk_scale": true, "levitate": true, "multi_atk_scale": true, "multi_hit_interval": true, "multi_times": true},
				},
			},
		},
		{
			charID: "char_4042_lumen", name: "流明", sourceKey: "lumen_4042_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"duration": true, "heal_scale": true, "hp_ratio": true, "lumen_t_1[special].one_minus_status_resistance": true, "lumen_t_1[special].status_resistance[limit]": true, "one_minus_status_resistance": true, "status_resistance[limit]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"aura.heal_scale": true, "aura.interval": true, "aura.projectile_life_time": true},
					2: map[string]bool{"heal_scale": true, "max_target": true},
					3: map[string]bool{"atk": true, "attack@trigger_time": true, "attack_speed": true, "heal_scale": true},
				},
			},
		},
		{
			charID: "char_433_windft", name: "掠风", sourceKey: "windft_433_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "cnt": true, "duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "attack@sp": true, "ct": true},
					2: map[string]bool{"atk": true, "base_attack_time": true, "talent_scale": true, "windft_s_2_recharge.cnt": true},
				},
			},
		},
		{
			charID: "char_4039_horn", name: "号角", sourceKey: "horn_4039_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "attack_speed": true, "def": true, "hp_ratio": true, "max_hp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "projectile_delay_time": true, "projectile_range": true},
					2: map[string]bool{"attack@s2.atk_scale": true, "attack@s2.hp_ratio": true, "attack@s2.magic_atk_scale": true, "attack@s2.trigger_time": true, "hp_ratio": true},
					3: map[string]bool{"atk": true, "base_attack_time": true, "horn_s_3[overload_start].atk": true, "horn_s_3[overload_start].damage_duration": true, "horn_s_3[overload_start].hp_ratio": true, "horn_s_3[overload_start].interval": true},
				},
			},
		},
		{
			charID: "char_4040_rockr", name: "洛洛", sourceKey: "rockr_4040_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"delta_atk_scale": true, "init_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys:     map[string]bool{"atk": true, "interval": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "attack@cnt": true, "attack_speed": true, "scale": true},
				},
			},
		},
		{
			charID: "char_4041_chnut", name: "褐果", sourceKey: "chnut_4041_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"ep_heal_ratio": true},
				TalentKeys:     map[string]bool{"ep_heal_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cnt": true, "trait_scale": true},
					2: map[string]bool{"attack@heal_continuously_scale": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_300_phenxi", name: "菲亚梅塔", sourceKey: "phenxi_300_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "hp_ratio": true, "interval": true, "phenxi_t_1[peak_1].peak_performance.atk": true, "phenxi_t_1[peak_1].peak_performance.hp_ratio": true, "phenxi_t_1[peak_2].peak_performance.atk": true, "phenxi_t_1[peak_2].peak_performance.hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ability_range_forward_extend": true, "atk": true},
					2: map[string]bool{"atk_scale": true, "atk_scale_2": true, "dist": true},
					3: map[string]bool{"attack@atk_scale": true, "attack@atk_scale_2": true, "attack@dist": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4016_kazema", name: "风丸", sourceKey: "kazema_4016_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true, "talent_override_rangeid_flag": true},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "hp_ratio": true},
					2: map[string]bool{"atk": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_4036_forcer", name: "见行者", sourceKey: "forcer_4036_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def_penetrate_fixed": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"force": true, "stun": true},
					2: map[string]bool{"force": true, "forcer_s_2[brush].stun": true, "forcer_s_2[hit_directly].stun": true, "projectile_range": true, "stun": true},
				},
			},
		},
		{
			charID: "char_377_gdglow", name: "澄闪", sourceKey: "gdglow_377_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"delta_atk_scale": true, "init_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys:     map[string]bool{"attack@atk_scale_2": true, "attack@max_stack_cnt": true, "attack@prob": true, "magic_resist_penetrate_fixed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@cnt": true, "attack_speed": true},
					2: map[string]bool{"atk": true, "attack@cnt": true},
					3: map[string]bool{"atk": true, "attack@cnt": true, "attack@sluggish": true},
				},
			},
		},
		{
			charID: "char_322_lmlee", name: "老鲤", sourceKey: "lmlee_322_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true, "interval": true},
				TalentKeys:     map[string]bool{"cnt": true, "extra_cost": true, "lmlee_t_1[enemy].attack_speed": true, "lmlee_t_1[self].attack_speed": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "prob": true},
					2: map[string]bool{"attack_speed": true, "default_atk_scale": true, "factor_atk_scale": true, "max_stack_cnt": true, "paper_duration": true, "taunt_level": true},
					3: map[string]bool{"atk": true, "attack@force": true, "attack@prob_knockback": true, "def": true, "prob": true, "taunt_level": true},
				},
			},
		},
		{
			charID: "char_476_blkngt", name: "夜半", sourceKey: "blkngt_476_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"blkngt_hypnos_s_1[rage].atk": true, "blkngt_hypnos_s_1[rage].attack_speed": true, "blkngt_hypnos_s_1[rage].duration": true, "cost": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
					2: map[string]bool{"blkngt_s_2.atk_scale": true, "blkngt_s_2.duration": true, "cost": true},
				},
			},
		},
		{
			charID: "char_206_gnosis", name: "灵知", sourceKey: "gnosis_206_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cold": true, "damage_scale_cold": true, "damage_scale_freeze": true, "interval": true, "one_minus_status_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk_scale": true, "cold": true},
					3: map[string]bool{"atk_scale": true, "attack_speed": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_422_aurora", name: "极光", sourceKey: "aurora_422_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true, "sp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"block_cnt": true, "def": true, "one_minus_status_resistance": true, "stun": true},
					2: map[string]bool{"atk": true, "atk_scale": true, "attack@cold": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_4013_kjera", name: "耶拉", sourceKey: "kjera_4013_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"delta_atk_scale": true, "init_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys:     map[string]bool{"atk": true, "cnt": true, "kjera_t_1[high].atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@cnt": true, "attack@cold": true, "attack@prob": true},
				},
			},
		},
		{
			charID: "char_1014_nearl2", name: "耀骑士临光", sourceKey: "nearl2_1014_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true, "def_penetrate": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk": true, "nearl2_s_2[withdraw][combo].respawn_time": true, "respawn_time": true, "times": true, "value": true},
					3: map[string]bool{"atk": true, "def": true, "value": true, "value2": true},
				},
			},
		},
		{
			charID: "char_420_flamtl", name: "焰尾", sourceKey: "flamtl_420_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"atk_scale": true, "cost": true, "flamtl_s_2.duration": true, "flamtl_s_2.prob": true, "max_target": true, "stun": true},
					3: map[string]bool{"atk": true, "base_attack_time": true, "block_cnt": true, "cost": true, "prob": true, "value": true},
				},
			},
		},
		{
			charID: "char_496_wildmn", name: "野鬃", sourceKey: "wildmn_496_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"flag": true, "max_stack_cnt": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "attack@force": true},
				},
			},
		},
		{
			charID: "char_479_sleach", name: "琴柳", sourceKey: "sleach_479_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"sleach_t_1[ally].attack_speed": true, "sleach_t_1[enemy].attack_speed": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true, "interval": true, "value": true},
					2: map[string]bool{"atk_to_hp_recovery_ratio": true, "def": true, "sleach_s_2[cost].cost": true, "sleach_s_2[cost].interval": true, "value": true},
					3: map[string]bool{"atk_scale": true, "cost": true, "damage_scale": true, "debuff.damage_scale": true, "stun": true},
				},
			},
		},
		{
			charID: "char_484_robrta", name: "罗比菈塔", sourceKey: "robrta_484_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"block_cnt": true, "def": true, "robrta_s_2[recharge].cnt": true},
				},
			},
		},
		{
			charID: "char_1013_chen2", name: "假日威龙陈", sourceKey: "chen2_1013_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"chen2_t_2[common].attack_speed": true, "chen2_t_2[map].attack_speed": true, "prob": true, "spareshot_chen.prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@trigger_time": true},
					2: map[string]bool{"atk": true, "attack@another_trigger_time": true, "attack@def": true, "attack@move_speed": true, "attack@projectile_life_time": true, "attack@trigger_time": true},
					3: map[string]bool{"atk": true, "attack@def": true, "attack@move_speed": true, "attack@projectile_life_time": true, "attack@trigger_time": true},
				},
			},
		},
		{
			charID: "char_437_mizuki", name: "水月", sourceKey: "mizuki_437_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"prob": true},
				TalentKeys:     map[string]bool{"atk": true, "attack@max_target": true, "attack@mizuki_t_1.atk_scale": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "talent_scale": true},
					2: map[string]bool{"atk": true, "attack@max_target": true, "attack@unmovable": true, "base_attack_time": true},
					3: map[string]bool{"atk": true, "attack@hp_ratio": true, "attack@max_target": true, "attack@stun": true},
				},
			},
		},
		{
			charID: "char_421_crow", name: "羽毛笔", sourceKey: "crow_421_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "base_attack_time": true, "crow_s_2[atk].atk": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_486_takila", name: "龙舌兰", sourceKey: "takila_486_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "max_stack_cnt": true, "mid_stack_cnt": true},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "attack_speed": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@plus_atk_scale": true, "attack@plus_max_target": true, "duration_plus": true, "enhance_duration": true},
				},
			},
		},
		{
			charID: "char_485_pallas", name: "帕拉斯", sourceKey: "pallas_485_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"peak_performance.atk": true, "peak_performance.hp_ratio": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@buff_prob": true, "attack@stun": true},
					3: map[string]bool{"atk": true, "attack@block_cnt": true, "attack@def": true, "attack@max_target": true, "attack@peak_performance.atk": true, "attack@peak_performance.hp_ratio": true},
				},
			},
		},
		{
			charID: "char_426_billro", name: "卡涅利安", sourceKey: "billro_426_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"def": true, "magic_resistance": true},
				TalentKeys:     map[string]bool{"billro_t_1[enhance].heal_scale": true, "heal_scale": true, "sp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"atk": true, "attack@root": true, "attack@sluggish": true, "base_attack_time": true},
					3: map[string]bool{"atk": true, "attack@damage_scale": true},
				},
			},
		},
		{
			charID: "char_478_kirara", name: "绮良", sourceKey: "kirara_478_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"prob": true},
				TalentKeys:     map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true, "kirara_t_2.hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"kirara_s_1.atk_scale": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@duration": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_369_bena", name: "贝娜", sourceKey: "bena_369_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk": true, "duration": true, "max_hp": true},
				TalentKeys:     map[string]bool{"damage_resistance": true, "talent_override_rangeid_flag": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def_penetrate": true, "max_hp": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: skadi2ID, name: "浊心斯卡蒂", sourceKey: "skadi2_1012_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"cnt": true, "skadi2_t_2[atk][1].atk": true, "skadi2_t_2[atk][2].atk": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_to_hp_recovery_ratio": true, "damage_resistance": true, "max_hp": true},
					2: map[string]bool{"atk": true, "attack@atk_to_hp_recovery_ratio": true, "def": true},
					3: map[string]bool{"atk": true, "atk_scale": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_003_kalts", name: "凯尔希", sourceKey: "kalts_003_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"char_id": true},
				TalentKeys:     map[string]bool{"attack_speed": true, "cnt": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@def": true, "def": true, "prob": true},
					2: map[string]bool{"attack@atk": true, "attack_speed": true},
					3: map[string]bool{"attack@atk": true, "attack@def": true, "attack@hp_ratio": true},
				},
			},
		},
		{
			charID: "char_475_akafyu", name: "赤冬", sourceKey: "akafyu_475_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"value": true},
				TalentKeys:     map[string]bool{"min_attack_speed": true, "min_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "def": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_472_pasngr", name: "异客", sourceKey: "pasngr_472_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@max_target": true, "attack@sluggish": true},
				TalentKeys:     map[string]bool{"atk": true, "hp_ratio": true, "pasngr_t_1[enhance].damage_scale": true, "pasngr_t_1[enhance].duration": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"pasngr_s_1.atk_scale": true, "pasngr_s_1.max_target": true, "pasngr_s_1.sluggish": true},
					2: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "base_attack_time": true},
					3: map[string]bool{"atk_scale": true, "chain.max_target": true, "ct": true, "duration": true, "interval": true, "projectile_delay_time": true, "sluggish": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		if d.charID == skadi2ID {
			registerOperatorHandler(skadi2Handler{d})
		} else {
			registerOperatorHandler(d)
		}
	}
}
