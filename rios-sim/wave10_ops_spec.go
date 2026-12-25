package main

import (
	"rios-sim/core"
)

// wave10_ops_spec.go 实现最后 12 名 1..3 缺口经典干员的零冲突插件：
// char_290_vigna (红豆), char_149_scave (清道夫), char_126_shotst (流星),
// char_235_jesica (杰西卡), char_109_fmout (远山), char_141_nights (夜烟),
// char_212_ansel (安赛尔), char_009_12fce (12F), char_501_durin (杜林),
// char_503_rang (巡林者), char_286_cast3 (Castle-3), char_285_medic2 (Lancet-2)

func init() {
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
}
