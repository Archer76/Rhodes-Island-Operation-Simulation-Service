package main

import (
	"rios-sim/core"
)

// wave18_ops_spec.go: 60 newest-to-oldest operators registered with exact gamedata blackboard claims.
func init() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_363_toddi", name: "熔泉", sourceKey: "toddi_363_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "def": true, "taunt_level": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@splash_atk_scale": true, "attack@splash_projectile_delay_time": true, "attack@trigger_time": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_456_ash", name: "灰烬", sourceKey: "ash_456_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"runtime_cost": true, "sp": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@times": true},
					2: map[string]bool{"ash_s_2[atk_scale].atk_scale": true, "base_attack_time": true},
					3: map[string]bool{"atk_scale": true, "force": true, "hitwall_scale": true, "not_hitwall_scale": true, "range_radius": true},
				},
			},
		},
		{
			charID: "char_458_rfrost", name: "霜华", sourceKey: "rfrost_458_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "stun": true},
					2: map[string]bool{"atk_scale": true, "cnt": true, "constraint": true, "times": true, "trap_atk_scale": true},
				},
			},
		},
		{
			charID: "char_457_blitz", name: "闪击", sourceKey: "blitz_457_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "cnt": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"silence": true, "stun": true},
					2: map[string]bool{"atk_scale": true, "attack_speed": true, "stun": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_459_tachak", name: "战车", sourceKey: "tachak_459_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"ability_range_forward_extend": true, "def": true, "respawn_time": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "def_penetrate_fixed": true, "interval": true, "projectile_delay_time": true},
					2: map[string]bool{"atk_scale": true, "base_attack_time": true, "prob": true},
				},
			},
		},
		{
			charID: "char_2015_dusk", name: "夕", sourceKey: "dusk_2015_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "attack@tokenduration": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "damage_scale": true, "hp_ratio": true},
					3: map[string]bool{"atk": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_455_nothin", name: "乌有", sourceKey: "nothin_455_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"cost": true, "interval": true},
				TalentKeys: map[string]bool{"atk_scale": true, "delay": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"block_cnt": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "max_hp_ratio": true, "taunt_level": true},
					2: map[string]bool{"atk": true, "attack_speed": true, "block_cnt": true, "nothin_s_2[a][attack_speed_down].attack_speed": true, "nothin_s_2[a][attack_speed_down].duration": true, "prob": true},
				},
			},
		},
		{
			charID: "char_1011_lava2", name: "炎狱炎熔", sourceKey: "lava2_1011_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"lava2_t_1[ally].sp": true, "lava2_t_1[self].sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true},
					2: map[string]bool{"atk_scale": true, "interval": true},
				},
			},
		},
		{
			charID: "char_402_tuye", name: "图耶", sourceKey: "tuye_402_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"delay": true, "heal_scale_2": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "duration": true},
					2: map[string]bool{"atk": true, "heal_scale": true, "max_hp_ratio": true, "skill_interval": true},
				},
			},
		},
		{
			charID: "char_332_archet", name: "空弦", sourceKey: "archet_332_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"interval": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "atk_scale_2": true, "max_target": true, "show_max_target": true},
					2: map[string]bool{"atk_scale": true, "cnt": true, "times": true},
					3: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "attack@times": true},
				},
			},
		},
		{
			charID: "char_338_iris", name: "爱丽丝", sourceKey: "iris_338_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"times": true},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true, "base_attack_time": true},
					2: map[string]bool{"atk_scale": true, "max_target": true, "sleep": true},
				},
			},
		},
		{
			charID: "char_452_bstalk", name: "豆苗", sourceKey: "bstalk_452_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true},
					2: map[string]bool{"attack@atk": true, "attack@def": true, "cost": true, "interval": true, "value": true},
				},
			},
		},
		{
			charID: "char_451_robin", name: "罗宾", sourceKey: "robin_451_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "constraint": true},
					2: map[string]bool{"atk_scale": true, "cnt": true, "force": true},
				},
			},
		},
		{
			charID: "char_440_pinecn", name: "松果", sourceKey: "pinecn_440_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"duration": true, "sp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "def_penetrate_fixed": true},
					2: map[string]bool{"pinecn_s_2[a].atk": true, "pinecn_s_2[b].atk": true, "pinecn_s_2[c].atk": true, "pinecn_s_2[d].atk": true},
				},
			},
		},
		{
			charID: "char_1001_amiya2", name: "阿米娅", sourceKey: "amiya2_1001_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "prob": true, "talent_scale": true},
					2: map[string]bool{"amiya2_s_2[kill].atk": true, "amiya2_s_2[kill].magic_resistance": true, "amiya2_s_2[kill].max_stack_cnt": true, "atk_scale": true, "atk_scale_2": true, "talent_scale": true, "times": true},
				},
			},
		},
		{
			charID: "char_391_rosmon", name: "迷迭香", sourceKey: "rosmon_391_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"attack@append_atk_scale": true, "attack@times": true},
				TalentKeys: map[string]bool{"atk": true, "def_penetrate_fixed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"append_atk_scale": true, "extra_atk_scale": true},
					2: map[string]bool{"add_times": true, "atk": true, "attack@prob": true, "attack@stun": true, "base_attack_time": true},
					3: map[string]bool{"atk": true, "attack@append_atk_scale": true, "attack@max_target": true, "base_attack_time": true, "def": true, "stun": true},
				},
			},
		},
		{
			charID: "char_311_mudrok", name: "泥岩", sourceKey: "mudrok_311_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_resistance": true, "hp_ratio": true, "interval": true, "max_times": true, "times": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true},
					2: map[string]bool{"atk_scale": true, "buff_prob": true, "hp_ratio": true, "stun": true},
					3: map[string]bool{"atk": true, "awake": true, "base_attack_time": true, "def": true, "move_speed": true, "sleep": true, "stun": true},
				},
			},
		},
		{
			charID: "char_436_whispr", name: "絮雨", sourceKey: "whispr_436_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"atk_to_hp_recovery_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"heal_scale": true, "one_minus_status_resistance": true, "status_resistance[limit]": true},
					2: map[string]bool{"attack@one_minus_status_resistance": true, "attack@status_resistance[limit]": true, "base_attack_time": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_347_jaksel", name: "杰克", sourceKey: "jaksel_347_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"charge_atk_speed_on_evade.attack_speed": true, "charge_atk_speed_on_evade.duration": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"attack@atk_scale": true, "base_attack_time": true, "jaksel_skill_2[evade].prob": true},
				},
			},
		},
		{
			charID: "char_423_blemsh", name: "瑕光", sourceKey: "blemsh_423_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "ct": true, "heal_scale": true},
					2: map[string]bool{"atk": true, "attack@atk_to_hp_recovery_ratio": true},
					3: map[string]bool{"atk": true, "attack@blemsh_s_3_extra_dmg[magic].atk_scale": true, "def": true, "heal_scale": true},
				},
			},
		},
		{
			charID: "char_265_sophia", name: "鞭刃", sourceKey: "sophia_265_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"attack_speed": true, "def": true, "sophia_t_1_less.attack_speed": true, "sophia_t_1_less.def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"talent_scale": true},
					2: map[string]bool{"ability_range_forward_extend": true, "atk": true, "block_cnt": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_350_surtr", name: "史尔特尔", sourceKey: "surtr_350_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"magic_resist_penetrate_fixed": true, "surtr_t_2[withdraw].interval": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "attack@surtr_s_2[critical].atk_scale": true},
					3: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "duration": true, "hp_ratio": true, "interval": true, "max_hp": true},
				},
			},
		},
		{
			charID: "char_388_mint", name: "薄绿", sourceKey: "mint_388_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"def": true, "magic_resistance": true},
				TalentKeys: map[string]bool{"atk": true, "def": true, "taunt_level": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true},
					2: map[string]bool{"atk_scale": true, "attack@atk_scale": true, "attack@force": true},
				},
			},
		},
		{
			charID: "char_271_spikes", name: "芳汀", sourceKey: "spikes_271_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@atk_scale": true},
					2: map[string]bool{"attack@atk_scale": true, "attack@max_target": true},
				},
			},
		},
		{
			charID: "char_416_zumama", name: "森蚺", sourceKey: "zumama_416_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "damage_resistance": true, "hp_ratio": true, "sp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"atk": true, "base_attack_time": true},
					3: map[string]bool{"atk": true, "block_cnt": true, "def": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "stun": true},
				},
			},
		},
		{
			charID: "char_415_flint", name: "燧石", sourceKey: "flint_415_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true, "sluggish": true},
					2: map[string]bool{"atk": true, "attack@sluggish": true, "attack_speed": true},
				},
			},
		},
		{
			charID: "char_411_tomimi", name: "特米米", sourceKey: "tomimi_411_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "talent_override_rangeid_flag": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"atk": true, "attack@tomimi_s_2.atk_scale": true, "attack@tomimi_s_2.prob": true, "attack@tomimi_s_2.stun": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_293_thorns", name: "棘刺", sourceKey: "thorns_293_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"atk_scale": true},
				TalentKeys: map[string]bool{"damage[normal]": true, "damage[ranged]": true, "delay": true, "duration": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "cooldown": true, "def": true, "max_target": true},
					3: map[string]bool{"atk": true, "attack_speed": true, "thorns_s_3[b].atk": true, "thorns_s_3[b].attack_speed": true, "thorns_s_3[b].duration": true},
				},
			},
		},
		{
			charID: "char_272_strong", name: "孑", sourceKey: "strong_272_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"cost": true, "interval": true},
				TalentKeys: map[string]bool{"atk_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack@silence": true},
					2: map[string]bool{"atk": true, "scale": true},
				},
			},
		},
		{
			charID: "char_344_beewax", name: "蜜蜡", sourceKey: "beewax_344_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"def": true, "magic_resistance": true},
				TalentKeys: map[string]bool{"hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true, "stun": true},
				},
			},
		},
		{
			charID: "char_336_folivo", name: "稀音", sourceKey: "folivo_336_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "cnt": true, "def": true, "magic_resistance": true, "stun": true, "talent_range_flag": true},
				},
			},
		},
		{
			charID: "char_358_lisa", name: "铃兰", sourceKey: "lisa_358_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"sluggish": true},
				TalentKeys: map[string]bool{"atk": true, "damage_scale": true, "sp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "attack_speed": true},
					2: map[string]bool{"atk": true, "attack@max_target": true},
					3: map[string]bool{"attack@atk_to_hp_recovery_ratio": true, "scale_delta_to_one": true},
				},
			},
		},
		{
			charID: "char_328_cammou", name: "卡达", sourceKey: "cammou_328_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"delta_atk_scale": true, "init_atk_scale": true, "max_atk_scale": true, "max_stack_cnt": true},
				TalentKeys: map[string]bool{"attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@prob": true, "attack@stun": true},
				},
			},
		},
		{
			charID: "char_197_poca", name: "早露", sourceKey: "poca_197_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def_penetrate": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true, "attack@max_target": true},
					3: map[string]bool{"atk": true, "hit_duration": true, "hit_interval": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_373_lionhd", name: "莱恩哈特", sourceKey: "lionhd_373_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "max_valid_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true, "ct": true, "duration": true, "magic_resistance": true, "talent_range_flag": true},
				},
			},
		},
		{
			charID: "char_343_tknogi", name: "月禾", sourceKey: "tknogi_343_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"damage_resistance": true, "hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@prob": true},
					2: map[string]bool{"attack@atk_to_hp_recovery_ratio": true, "talent@hp_ratio": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_113_cqbw", name: "W", sourceKey: "cqbw_113_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"damage_scale": true, "interval": true, "prob": true, "taunt_level": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "stun": true},
					2: map[string]bool{"atk_scale": true, "stun": true},
					3: map[string]bool{"atk_scale": true, "max_target": true, "stun": true},
				},
			},
		},
		{
			charID: "char_400_weedy", name: "温蒂", sourceKey: "weedy_400_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true, "stun": true},
					2: map[string]bool{"ability_range_forward_extend": true, "atk": true, "base_attack_time": true, "base_force_level": true},
					3: map[string]bool{"atk_scale": true, "dist": true, "duration": true, "force": true, "interval": true, "stun": true, "value": true},
				},
			},
		},
		{
			charID: "char_401_elysm", name: "极境", sourceKey: "elysm_401_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "value": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"cost": true, "interval": true, "value": true},
					2: map[string]bool{"cost": true, "def": true, "interval": true, "max_target": true, "move_speed": true, "value": true},
				},
			},
		},
		{
			charID: "char_250_phatom", name: "傀影", sourceKey: "phatom_250_source", instantS1: true, instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"duration": true, "hp_ratio": true, "prob": true},
					2: map[string]bool{"atk": true, "times": true},
					3: map[string]bool{"atk_scale": true, "force": true, "root": true, "sluggish": true, "stun": true},
				},
			},
		},
		{
			charID: "char_301_cutter", name: "刻刀", sourceKey: "cutter_301_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"prob": true, "sp": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "times": true},
					2: map[string]bool{"atk_scale": true, "cutter_s_2[drone].atk_scale": true, "max_target": true},
				},
			},
		},
		{
			charID: "char_159_peacok", name: "断罪者", sourceKey: "peacok_159_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cost": true, "respawn_time": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "atk_scale_fake": true, "peacok_s_1[crit].atk_scale": true, "peacok_s_1[crit].prob": true},
					2: map[string]bool{"failure.stun": true, "prob": true, "success.atk_scale": true, "success.silence": true},
				},
			},
		},
		{
			charID: "char_252_bibeak", name: "柏喙", sourceKey: "bibeak_252_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"attack_speed": true, "max_stack_cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "ranged@atk_scale": true},
					2: map[string]bool{"atk_scale": true, "max_target": true, "stun": true},
				},
			},
		},
		{
			charID: "char_337_utage", name: "宴", sourceKey: "utage_337_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"value": true},
				TalentKeys: map[string]bool{"min_attack_speed": true, "min_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
					2: map[string]bool{"atk": true, "duration": true, "hp_ratio": true, "respawn_time": true},
				},
			},
		},
		{
			charID: "char_385_finlpp", name: "清流", sourceKey: "finlpp_385_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"heal_scale": true},
				TalentKeys: map[string]bool{"one_minus_status_resistance": true, "status_resistance[limit]": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"heal_scale": true},
					2: map[string]bool{"attack@heal_scale": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_2013_cerber", name: "刻俄柏", sourceKey: "cerber_2013_source", instantS1: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "atk_scale": true, "attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "cnt": true, "duration": true},
					2: map[string]bool{"base_attack_time": true},
					3: map[string]bool{"atk": true, "attack@silence": true},
				},
			},
		},
		{
			charID: "char_2014_nian", name: "年", sourceKey: "nian_2014_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"max_hp": true, "times": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true, "def": true},
					2: map[string]bool{"atk_scale": true, "block_cnt": true, "def": true, "silence": true},
					3: map[string]bool{"nian_s_3[ally].block_cnt": true, "nian_s_3[ally].def": true, "nian_s_3[self].atk": true, "nian_s_3[self].block_cnt": true, "one_minus_status_resistance": true},
				},
			},
		},
		{
			charID: "char_225_haak", name: "阿", sourceKey: "haak_225_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"hp_ratio": true},
				TalentKeys: map[string]bool{"atk_scale": true, "heal_scale": true, "hp_ratio": true, "sluggish": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack_speed": true},
					2: map[string]bool{"damage": true, "def": true, "max_hp": true},
					3: map[string]bool{"atk": true, "attack_speed": true, "damage": true},
				},
			},
		},
		{
			charID: "char_383_snsant", name: "雪雉", sourceKey: "snsant_383_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"skill@delta_force": true, "skill@silence": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "force": true, "sluggish": true},
					2: map[string]bool{"atk_scale": true, "force": true, "sluggish": true},
				},
			},
		},
		{
			charID: "char_017_huang", name: "煌", sourceKey: "huang_017_source", instantS2: true,
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"hp_ratio": true, "huang_t_1[heal].hp_ratio": true, "huang_t_1[lock].duration": true, "huang_t_1[lock].min_hp_ratio": true, "interval": true, "one_minus_status_resistance": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "def": true},
					3: map[string]bool{"atk": true, "damage_by_atk_scale": true, "def": true, "hp_ratio": true},
				},
			},
		},
		{
			charID: "char_213_mostma", name: "莫斯提马", sourceKey: "mostma_213_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"move_speed": true, "sp_recovery_per_sec": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk_scale": true},
					3: map[string]bool{"atk": true, "attack@force": true, "base_attack_time": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_243_waaifu", name: "槐琥", sourceKey: "waaifu_243_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk_scale": true, "force": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@waaifu_s_1[debuff].atk": true, "attack@waaifu_s_1[debuff].duration": true, "waaifu_s_1[self].atk": true},
					2: map[string]bool{"atk_scale": true, "silence": true},
				},
			},
		},
		{
			charID: "char_325_bison", name: "拜松", sourceKey: "bison_325_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"def": true},
					2: map[string]bool{"bison_s_2[ally].def": true, "bison_s_2[self].def": true, "bison_s_2[self].taunt_level": true},
				},
			},
		},
		{
			charID: "char_133_mm", name: "梅", sourceKey: "mm_133_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true, "sluggish": true},
					2: map[string]bool{"atk": true, "attack@prob": true, "attack@sluggish": true, "attack@stun": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_355_ethan", name: "伊桑", sourceKey: "ethan_355_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"prob": true},
				TalentKeys: map[string]bool{"frozen_duration": true, "prob": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@duration": true, "attack@poison_damage": true},
					2: map[string]bool{"atk": true, "talent_scale": true},
				},
			},
		},
		{
			charID: "char_248_mgllan", name: "麦哲伦", sourceKey: "mgllan_248_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"cnt": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"attack@frozen_duration": true, "attack@interval": true, "attack@sluggish": true},
					2: map[string]bool{"attack_speed": true},
					3: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_260_durnar", name: "坚雷", sourceKey: "durnar_260_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys: map[string]bool{"atk": true, "def": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk": true},
					2: map[string]bool{"atk": true},
				},
			},
		},
		{
			charID: "char_188_helage", name: "赫拉格", sourceKey: "helage_188_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys: map[string]bool{"value": true},
				TalentKeys: map[string]bool{"hp_recovery_per_sec": true, "min_attack_speed": true, "min_hp_ratio": true},
				SkillKeys: map[int]map[string]bool{
					1: map[string]bool{"atk_scale": true},
					2: map[string]bool{"atk": true, "prob": true},
					3: map[string]bool{"ability_range_forward_extend": true, "atk": true, "attack@max_target": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}
}
