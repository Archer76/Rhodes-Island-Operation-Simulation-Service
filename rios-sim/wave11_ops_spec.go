package main

import (
	"fmt"

	"rios-sim/core"
)

// wave11_ops_spec.go 实现 12 名 4-gap 干员（含 6★ 远牙）的零冲突插件：
// char_4213_skybx (天空盒), char_4207_branch (折桠), char_4191_tippi (蒂比),
// char_4052_surfer (寻澜), char_4106_bryota (苍苔), char_4032_provs (但书),
// char_492_quercu (夏栎), char_489_serum (蚀清), char_430_fartth (远牙),
// char_405_absin (苦艾), char_378_asbest (石棉), char_376_therex (THRM-EX)

func init() {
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
		{
			charID: "char_430_fartth", name: "远牙", sourceKey: "fartth_source",
			claim: PluginClaimSpec{
				AllowedModules: map[string]bool{},
				TalentKeys:     map[string]bool{"atk": true, "delay": true, "taunt_level": true},
				SkillKeys: map[int]map[string]bool{
					1: {"atk": true, "attack_speed": true},
					2: {"attack_speed": true},
					3: {"atk": true, "damage_scale": true},
				},
			},
		},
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
			registerOperatorHandler(fartthHandler{d})
			continue
		}
		registerOperatorHandler(d)
	}
}

const fartthID = "char_430_fartth"

type fartthHandler struct{ declarativePluginOp }
type fartthRuntime struct{ atk, delay, remaining float64 }

func (h fartthHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, h.sourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("fartth: missing %s", h.sourceKey)
	}
	for _, tal := range src.Talents {
		n, _, _ := extractRawBlackboardMap(tal.Raw)
		if n["delay"] > 0 && n["atk"] > 0 {
			setOperatorState(o, &fartthRuntime{atk: n["atk"], delay: n["delay"]})
			return nil
		}
	}
	if src.Elite > 0 {
		return fmt.Errorf("fartth: missing focus blackboard")
	}
	return nil
}

func (fartthHandler) ModifyATK(o *operator, cur float64) float64 {
	if rt, ok := getOperatorState[fartthRuntime](o); ok && rt.remaining <= 1e-9 {
		return cur + o.spec.ATK*rt.atk
	}
	return cur
}

func (fartthHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if rt, ok := getOperatorState[fartthRuntime](o); ok && rt.remaining > 0 && o.alive() {
			rt.remaining -= dt
		}
	}
}
