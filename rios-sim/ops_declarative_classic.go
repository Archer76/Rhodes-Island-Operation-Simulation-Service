package main

import (
	"rios-sim/core"
	"rios-sim/mechanisms"
)

func init() {
	registerClassicPlugins()
	registerRemainingClassicPlugins()
}

type declarativePluginOp struct {
	charID    string
	name      string
	sourceKey string
	claim     PluginClaimSpec
	instantS1 bool
	instantS2 bool
}

func (d declarativePluginOp) CharID() string { return d.charID }

func (d declarativePluginOp) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, d.sourceKey, src)
}

func (d declarativePluginOp) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil {
		if (row.Skill == 1 && d.instantS1) || (row.Skill == 2 && d.instantS2) {
			sk.Infinite = false
			sk.Duration = 0
		}
	}
	return nil
}

func (d declarativePluginOp) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, d.sourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, d.claim), true
}

func (d declarativePluginOp) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, d.sourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, d.claim)
}

func (d declarativePluginOp) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, d.sourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, d.claim)
}

func registerClassicPlugins() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_290_vigna", name: "红豆", sourceKey: "vigna_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"atk": true, "prob1": true, "prob2": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "base_attack_time": true}},
			},
		},
		{
			charID: "char_149_scave", name: "清道夫", sourceKey: "scave_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "def": true},
				SkillKeys:      map[int]map[string]bool{1: {"cost": true}, 2: {"atk": true, "cost": true}},
			},
		},
		{
			charID: "char_126_shotst", name: "流星", sourceKey: "shotst_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "def": true, "duration": true}, 2: {"atk_scale": true, "def": true, "duration": true}},
			},
		},
		{
			charID: "char_235_jesica", name: "杰西卡", sourceKey: "jesica_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk": true, "prob": true}},
			},
		},
		{
			charID: "char_109_fmout", name: "远山", sourceKey: "fmout_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "atk": true, "max_hp": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack_speed": true}, 2: {"atk": true, "time": true}},
			},
		},
		{
			charID: "char_141_nights", name: "夜烟", sourceKey: "nights_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"duration": true, "magic_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack_speed": true, "atk": true, "max_hp": true}},
			},
		},
		{
			charID: "char_212_ansel", name: "安赛尔", sourceKey: "ansel_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack@prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "ability_range_forward_extend": true}},
			},
		},
		{
			charID: "char_009_12fce", name: "12F", sourceKey: "12fce_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true},
			},
		},
		{
			charID: "char_501_durin", name: "杜林", sourceKey: "durin_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true},
			},
		},
		{
			charID: "char_503_rang", name: "巡林者", sourceKey: "rang_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
			},
		},
		{
			charID: "char_286_cast3", name: "Castle-3", sourceKey: "cast3_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"duration": true, "atk": true, "def": true},
			},
		},
		{
			charID: "char_285_medic2", name: "Lancet-2", sourceKey: "medic2_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"value": true},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}

	for _, d := range []declarativePluginOp{
		{
			charID: "char_4213_skybx", name: "天空盒", sourceKey: "skybx_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"silence": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"attack@atk_scale": true, "attack@trigger_time": true}},
			},
		},
		{
			charID: "char_4207_branch", name: "折桠", sourceKey: "branch_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true},
				SkillKeys:      map[int]map[string]bool{1: {"def": true, "one_minus_status_resistance": true}, 2: {"atk": true, "not_combat": true, "def": true}},
			},
		},
		{
			charID: "char_4191_tippi", name: "蒂比", sourceKey: "tippi_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"stack_time": true, "prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "attack@height_offset": true}, 2: {"atk": true, "attack@height_offset": true}},
			},
		},
		{
			charID: "char_4052_surfer", name: "寻澜", sourceKey: "surfer_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "cost": true}, 2: {"attack_speed": true, "cost": true, "def_steal": true, "def_steal_max": true, "mode": true}},
			},
		},
		{
			charID: "char_4106_bryota", name: "苍苔", sourceKey: "bryota_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"bryota_t_ally.def": true, "bryota_t_self.def": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk": true, "def": true, "stun": true}},
			},
		},
		{
			charID: "char_4032_provs", name: "但书", sourceKey: "provs_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true, "sluggish": true, "ct": true}, 2: {"atk_scale": true, "sluggish": true, "silence": true, "base_attack_time": true}},
			},
		},
		{
			charID: "char_492_quercu", name: "夏栎", sourceKey: "quercu_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"heal_scale": true},
				TalentKeys:     map[string]bool{"hp_ratio": true, "damage_resistance": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack_speed": true, "sp": true}},
			},
		},
		{
			charID: "char_489_serum", name: "蚀清", sourceKey: "serum_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"delay": true, "sp_recovery_per_sec": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "stun": true}, 2: {"atk": true, "attack@silence": true}},
			},
		},
		fartthPlugin(),
		{
			charID: "char_405_absin", name: "苦艾", sourceKey: "absin_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true, "damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack@times": true, "attack@atk_scale": true}},
			},
		},
		{
			charID: "char_378_asbest", name: "石棉", sourceKey: "asbest_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"magic_resistance": true, "sp": true},
				SkillKeys:      map[int]map[string]bool{1: {"damage_scale": true, "fake": true}, 2: {"atk": true, "def": true, "base_attack_time": true}},
			},
		},
		{
			charID: "char_376_therex", name: "THRM-EX", sourceKey: "therex_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"interval": true, "damage_by_atk_scale": true, "weak[limit]": true, "damage_scale": true},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		if d.charID == fartthID {
			registerFartth(d)
			continue
		}
		registerOperatorHandler(d)
	}

	for _, d := range []declarativePluginOp{
		{
			charID: "char_254_vodfox", name: "巫恋", sourceKey: "vodfox_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"hp_ratio": true, "damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"scale_delta_to_one": true, "atk": true}, 2: {"atk": true, "def": true}},
			},
		},
		{
			charID: "char_379_sesa", name: "慑砂", sourceKey: "sesa_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"attack@atk_scale": true, "attack@attack_speed": true, "attack@duration": true}},
			},
		},
		{
			charID: "char_226_hmau", name: "吽", sourceKey: "hmau_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"heal_scale": true, "def": true},
				SkillKeys:      map[int]map[string]bool{1: {"heal_scale": true}, 2: {"atk": true, "def": true, "base_attack_time": true, "sp": true}},
			},
		},
		{
			charID: "char_302_glaze", name: "安比尔", sourceKey: "glaze_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"buff_prob": true, "stun": true},
				SkillKeys:      map[int]map[string]bool{1: {"ability_range_forward_extend": true, "attack@sluggish": true}, 2: {"atk": true, "base_attack_time": true}},
			},
		},
		{
			charID: "char_356_broca", name: "布洛卡", sourceKey: "broca_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "def": true, "cnt": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "attack@sluggish": true, "base_attack_time": true, "stun": true}},
			},
		},
		{
			charID: "char_308_swire", name: "诗怀雅", sourceKey: "swire_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"talent_scale": true, "talent_range_flag": true}, 2: {"talent_scale": true, "atk": true}},
			},
		},
		{
			charID: "char_220_grani", name: "格拉尼", sourceKey: "grani_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"cost": true},
				TalentKeys:     map[string]bool{"prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"def": true}, 2: {"atk": true, "def": true, "block_cnt": true}},
			},
		},
		{
			charID: "char_137_brownb", name: "猎蜂", sourceKey: "brownb_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_stack_cnt": true, "atk": true},
				SkillKeys:      map[int]map[string]bool{1: {"prob": true}, 2: {"base_attack_time": true}},
			},
		},
		{
			charID: "char_101_sora", name: "空", sourceKey: "sora_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"attack@atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"prob": true, "sp": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack@atk_to_hp_recovery_ratio": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_144_red", name: "红", sourceKey: "red_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "prob": true}, 2: {"atk_scale": true, "stun": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}

	for _, d := range []declarativePluginOp{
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

func registerRemainingClassicPlugins() {
	for _, d := range []declarativePluginOp{
		{
			charID: "char_4093_frston", name: "Friston-3", sourceKey: "frston_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"duration": true, "damage_resistance": true},
			},
		},
		{
			charID: "char_4006_melnte", name: "玫拉", sourceKey: "melnte_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true, "base_attack_time": true},
					2: {"atk_scale": true, "scale": true},
				},
			},
		},
		{
			charID: "char_4091_ulika", name: "U-Official", sourceKey: "ulika_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_to_hp_recovery_ratio": true},
				TalentKeys:     map[string]bool{"attack@stun_duration": true, "attack@stun_anim_duration": true},
			},
		},
		{
			charID: "char_4062_totter", name: "铅踝", sourceKey: "totter_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true, "max_target": true},
					2: {"attack_speed": true, "attack@s2c.atk_scale": true, "attack@s2n.max_target": true},
				},
			},
		},
		{
			charID: "char_1021_kroos2", name: "寒芒克洛丝", sourceKey: "kroos2_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true, "atk_scale": true, "stun": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true},
					2: {"base_attack_time": true, "attack@max_stack_count": true},
				},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}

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

	for _, d := range []declarativePluginOp{
		{
			charID: "char_282_catap", name: "空爆", sourceKey: "catap_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"cost": true},
				SkillKeys:      map[int]map[string]bool{1: {"attack@range_scale": true}},
			},
		},
		{
			charID: "char_147_shining", name: "闪灵", sourceKey: "shining_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"def": true, "attack_speed": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true, "attack_speed": true},
					2: {"def": true, "atk_scale": true, "duration": true, "ct": true},
					3: {"def": true, "atk": true},
				},
			},
		},
		{
			charID: "char_103_angel", name: "能天使", sourceKey: "angel_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true, "max_hp": true, "atk": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk_scale": true, "times": true},
					2: {"attack@atk_scale": true, "attack@times": true},
					3: {"attack@atk_scale": true, "attack@times": true, "base_attack_time": true},
				},
			},
		},
		{
			charID: "char_195_glassb", name: "真理", sourceKey: "glassb_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"sluggish": true},
				TalentKeys:     map[string]bool{"def": true, "attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"base_attack_time": true}, 2: {"atk": true, "attack@max_target": true}},
			},
		},
		{
			charID: "char_158_milu", name: "守林人", sourceKey: "milu_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"max_cnt": true, "atk_scale": true}},
			},
		},
		{
			charID: "char_145_prove", name: "普罗旺斯", sourceKey: "prove_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"prob": true, "prob2": true, "atk_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"hp_ratio_drop": true, "atk_scale_up": true}, 2: {"atk": true}},
			},
		},
		{
			charID: "char_108_silent", name: "赫默", sourceKey: "silent_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"attack_speed": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"cnt": true}},
			},
		},
		{
			charID: "char_166_skfire", name: "天火", sourceKey: "skfire_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"damage_scale": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"base_attack_time": true, "attack@atk_scale": true, "attack@stun": true}},
			},
		},
		{
			charID: "char_219_meteo", name: "陨星", sourceKey: "meteo_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "prob": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk_scale": true, "def": true, "duration": true}},
			},
		},
		{
			charID: "char_143_ghost", name: "幽灵鲨", sourceKey: "ghost_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"max_hp": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true}, 2: {"atk": true, "stun": true}},
			},
		},
		{
			charID: "char_140_whitew", name: "拉普兰德", sourceKey: "whitew_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TraitKeys:      map[string]bool{"atk_scale": true},
				TalentKeys:     map[string]bool{"duration": true},
				SkillKeys:      map[int]map[string]bool{1: {"atk": true, "prob": true}, 2: {"atk": true}},
			},
		},
	} {
		core.RegisterImplementedOperator(d.charID, d.name)
		registerOperatorHandler(d)
	}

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
