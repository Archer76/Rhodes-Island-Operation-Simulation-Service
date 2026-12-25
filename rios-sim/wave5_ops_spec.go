package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

// wave5_ops_spec.go 实现 8 名低缺口干员的零冲突插件：
// char_494_vendla (刺玫), char_4093_frston (Friston-3), char_4006_melnte (玫拉),
// char_4091_ulika (U-Official), char_4062_totter (铅踝), char_4043_erato (埃拉托),
// char_1021_kroos2 (寒芒克洛丝), char_4004_pudd (布丁)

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

// ---- 1. char_494_vendla (刺玫, 咒愈师) ----

type vendlaHandler struct{ declarativePluginOp }

func (h vendlaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.Heals = nil
	out.DamageType = "MAGIC"
	if act != nil {
		act.DamageType = "MAGIC"
	}
	return nil
}

func (h vendlaHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	targets := pickTargets(op, enemies, 1, t)
	if len(targets) == 0 {
		return false
	}
	target := targets[0]
	dmg := resolveDamage(power, "MAGIC", 1.0, target.def(), target.res(), target.dodgeVs("MAGIC"))
	dealt := target.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 {
		if verdict != nil {
			verdict.DamageDealt += dealt
		}
		allies := pickHeals(op, ops, 1)
		for _, a := range allies {
			a.healFromCharacter(op, dmg*0.5, verdict)
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
	return true
}

// ---- 2. char_4043_erato (埃拉托, 沉睡穿透 + S1 沉睡) ----

type eratoRuntime struct {
	Slot         int
	DefPenetrate float64
	S1SleepDur   float64
}

type eratoHandler struct{ declarativePluginOp }

func (h eratoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, h.sourceKey)
	if err != nil || !ok || src == nil {
		return fmt.Errorf("erato: missing source")
	}
	rt := &eratoRuntime{Slot: src.Slot, DefPenetrate: 0.5, S1SleepDur: 5.0}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["def_penetrate"]; ok && v > 0 {
			rt.DefPenetrate = v
		}
	}
	if src.OperatorSkill != nil && src.Slot == 1 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		if v, ok := nums["sleep"]; ok && v > 0 {
			rt.S1SleepDur = v
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (h eratoHandler) CanDamageSleeping(op *operator) bool { return true }

func (h eratoHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	rt, ok := getOperatorState[eratoRuntime](op)
	if !ok || rt.Slot != 1 || !op.skillActive || target == nil || !target.alive() {
		return
	}
	target.applySleep(rt.S1SleepDur, op, t, verdict)
}

// ---- 3. char_4004_pudd (布丁, 链术师 4 目标 + 停顿) ----

type puddHandler struct{ declarativePluginOp }

func (h puddHandler) MaxTarget(o *operator) (int, bool) { return 4, true }

func (h puddHandler) OnHitEnemy(op *operator, target *enemy, dealt float64, t float64, enemies []*enemy, verdict *Verdict) {
	if target != nil && target.alive() {
		target.sluggishTimer = math.Max(target.sluggishTimer, 0.5)
	}
}

func init() {
	v := vendlaHandler{declarativePluginOp{
		charID: "char_494_vendla", name: "刺玫", sourceKey: "vendla_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TraitKeys:      map[string]bool{"scale": true},
			TalentKeys:     map[string]bool{"heal_scale": true},
			SkillKeys: map[int]map[string]bool{
				1: {"attack_speed": true},
				2: {"atk_scale": true, "taunt_level": true, "atk": true},
			},
		},
	}}
	core.RegisterImplementedOperator(v.charID, v.name)
	registerOperatorHandler(v)

	er := eratoHandler{declarativePluginOp{
		charID: "char_4043_erato", name: "埃拉托", sourceKey: "erato_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TalentKeys:     map[string]bool{"def_penetrate": true},
			SkillKeys: map[int]map[string]bool{
				1: {"atk_scale": true, "sleep": true},
				2: {"atk": true, "attack_speed": true},
			},
		},
	}}
	core.RegisterImplementedOperator(er.charID, er.name)
	registerOperatorHandler(er)

	pd := puddHandler{declarativePluginOp{
		charID: "char_4004_pudd", name: "布丁", sourceKey: "pudd_source",
		claim: PluginClaimSpec{
			AllowedModules: map[string]bool{},
			TraitKeys:      map[string]bool{"attack@max_target": true, "attack@sluggish": true},
			TalentKeys:     map[string]bool{"atk": true},
			SkillKeys: map[int]map[string]bool{
				1: {"attack_speed": true},
				2: {"atk": true, "attack@max_target": true},
			},
		},
	}}
	core.RegisterImplementedOperator(pd.charID, pd.name)
	registerOperatorHandler(pd)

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
}
