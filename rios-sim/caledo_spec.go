package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	caledoCharID    = "char_4169_caledo"
	caledoSourceKey = "caledo_source"
	caledoModuleXID = "uniequip_002_caledo"
)

func init() {
	core.RegisterImplementedOperator(caledoCharID, "镜匠")
	registerOperatorHandler(caledoHandler{})
}

var caledoClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		caledoModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{
		"max_hp":     true,
		"hp_ratio_1": true,
		"hp_ratio_2": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale":       true,
			"ep_damage_ratio": true,
		},
		2: {
			"atk":                    true,
			"max_hp":                 true,
			"damage_resistance":      true,
			"ep_damage_ratio":        true,
			"attack@ep_damage_ratio": true,
		},
	},
}

type CaledoConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	ModEpDamageScale float64
	HasTalent1       bool
	T1MaxHPPct       float64
	T1HPRatioAny     float64
	T1HPRatioAnger   float64

	S1AtkScale      float64
	S1EpDamageRatio float64

	S2AtkPct            float64
	S2MaxHPPct          float64
	S2DamageResistance  float64
	S2SelfEpRatio       float64
	S2AttackEpRatio     float64
}

type CaledoRuntime struct {
	Config           CaledoConfig
	S1EmpoweredSwing bool
	RegenRate        float64
	CheckAccum       float64
}

func parseCaledoConfig(src *PluginSourceSpec) (CaledoConfig, error) {
	if src == nil {
		return CaledoConfig{}, fmt.Errorf("caledo: nil PluginSourceSpec")
	}
	cfg := CaledoConfig{
		Elite:            src.Elite,
		Potential:        src.Potential,
		Slot:             src.Slot,
		SkillLevel:       src.SkillLevel,
		ModEpDamageScale: 1.0,
	}
	traitRaw := src.TraitCandidate
	if len(src.ModuleTraitOverride) > 0 {
		traitRaw = src.ModuleTraitOverride
	}
	if len(traitRaw) > 0 {
		nums, _, _ := extractRawBlackboardMap(traitRaw)
		if v, ok := nums["ep_damage_scale"]; ok && v > 0 {
			cfg.ModEpDamageScale = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if len(nums) == 0 {
			return
		}
		cfg.HasTalent1 = true
		if v, ok := nums["max_hp"]; ok {
			cfg.T1MaxHPPct = v
		}
		if v, ok := nums["hp_ratio_1"]; ok {
			cfg.T1HPRatioAny = v
		}
		if v, ok := nums["hp_ratio_2"]; ok {
			cfg.T1HPRatioAnger = v
		}
	}
	for _, tal := range src.Talents {
		applyTal(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyTal(mTal)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch src.Slot {
		case 1:
			cfg.S1AtkScale = nums["atk_scale"]
			cfg.S1EpDamageRatio = nums["ep_damage_ratio"]
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2MaxHPPct = nums["max_hp"]
			cfg.S2DamageResistance = nums["damage_resistance"]
			cfg.S2SelfEpRatio = nums["ep_damage_ratio"]
			cfg.S2AttackEpRatio = nums["attack@ep_damage_ratio"]
		}
	}
	return cfg, nil
}

type caledoHandler struct{}

func (caledoHandler) CharID() string { return caledoCharID }

func (caledoHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseCaledoConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, caledoSourceKey, src)
}

func (caledoHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if sk != nil && row.Skill == 1 {
		sk.Infinite = false
		sk.Duration = 0
	}
	if act != nil {
		act.DamageType = "PHYSICAL"
	}
	return nil
}

func (caledoHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, caledoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, caledoClaimSpec), true
}

func (caledoHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, caledoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, caledoClaimSpec)
}

func (caledoHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, caledoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, caledoClaimSpec)
}

func (caledoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, caledoSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("caledo: missing %s", caledoSourceKey)
	}
	cfg, err := parseCaledoConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &CaledoRuntime{Config: cfg})
	// 若模组 Lv2/3 提供常驻 max_hp%，部署时同步拉满当前血量
	if cfg.T1MaxHPPct > 0 {
		op.hp = op.maxHP()
	}
	return nil
}

func (caledoHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if rt, ok := getOperatorState[CaledoRuntime](op); ok && rt.Config.Slot == 1 {
		rt.S1EmpoweredSwing = true
	}
}

func (caledoHandler) OnSkillDeactivate(op *operator) {}

func (caledoHandler) ModifyMaxHP(o *operator, cur float64) float64 {
	rt, ok := getOperatorState[CaledoRuntime](o)
	if !ok || rt.Config.T1MaxHPPct == 0 {
		return cur
	}
	return cur + o.spec.MaxHP*rt.Config.T1MaxHPPct
}

func (caledoHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64 {
	rt, ok := getOperatorState[CaledoRuntime](op)
	if !ok || !op.skillActive || rt.Config.Slot != 2 || amount <= 0 {
		return amount
	}
	if dmgType != "PHYSICAL" && dmgType != "MAGIC" {
		return amount
	}
	// PRTS 备注 2：先受到该伤害 15% 的狂躁损伤（阻挡且有模组时 ×1.15），再令本次伤害降低 30%
	if rt.Config.S2SelfEpRatio > 0 {
		ep := amount * rt.Config.S2SelfEpRatio
		if len(op.blocking) > 0 && rt.Config.ModEpDamageScale > 1.0 {
			ep *= rt.Config.ModEpDamageScale
		}
		op.applyElementDamage(elemAnger, ep, t)
	}
	if rt.Config.S2DamageResistance > 0 {
		amount *= math.Max(0, 1.0-rt.Config.S2DamageResistance)
	}
	return amount
}

func (caledoHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != caledoCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[CaledoRuntime](op)
		if !ok || !rt.Config.HasTalent1 {
			continue
		}
		rt.CheckAccum += dt
		if rt.CheckAccum+1e-9 >= 0.1 || t == 0 {
			rt.CheckAccum = 0
			switch {
			case op.hasElementBurstKind(elemAnger):
				rt.RegenRate = rt.Config.T1HPRatioAnger
			case op.hasElementBurst():
				rt.RegenRate = rt.Config.T1HPRatioAny
			default:
				rt.RegenRate = 0
			}
		}
		if rt.RegenRate > 0 {
			// PRTS 备注 1：生命回复速度百分比，不受治疗加成与禁疗影响
			healAmt := op.maxHP() * rt.RegenRate * dt
			if healAmt > 0 {
				op.heal(healAmt)
			}
		}
	}
}

func (caledoHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[CaledoRuntime](op)
	if !ok {
		return false
	}

	s1Swing := false
	if rt.Config.Slot == 1 {
		if rt.S1EmpoweredSwing {
			s1Swing = true
			rt.S1EmpoweredSwing = false
		} else if op.spec.Skill != nil && op.spec.Skill.SPCost > 0 && op.sp >= op.spec.Skill.SPCost {
			s1Swing = true
			op.sp -= op.spec.Skill.SPCost
			if op.sp < 0 {
				op.sp = 0
			}
		}
	}

	var targets []*enemy
	if s1Swing || (rt.Config.Slot == 2 && op.skillActive) {
		// S1 / S2：同时攻击阻挡的所有敌人（若无阻挡则退回射程内单目标）
		for _, b := range op.blocking {
			if b != nil && b.alive() && !b.leaked {
				targets = append(targets, b)
			}
		}
		if len(targets) == 0 {
			targets = pickTargets(op, enemies, 1, t)
		}
	} else {
		targets = pickTargets(op, enemies, 1, t)
	}
	if len(targets) == 0 {
		return false
	}

	scale := 1.0
	epRatio := 0.0
	if s1Swing {
		scale = rt.Config.S1AtkScale
		epRatio = rt.Config.S1EpDamageRatio
	} else if rt.Config.Slot == 2 && op.skillActive {
		epRatio = rt.Config.S2AttackEpRatio
	}
	epMul := 1.0
	if len(op.blocking) > 0 && rt.Config.ModEpDamageScale > 1.0 {
		epMul = rt.Config.ModEpDamageScale
	}

	for _, target := range targets {
		if target == nil || !target.alive() {
			continue
		}
		dmg := resolveDamage(power, "PHYSICAL", scale, target.def(), target.res(), target.dodgeVs("PHYSICAL"))
		dealt := target.takeTyped(dmg, "PHYSICAL", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if epRatio > 0 && target.alive() {
			target.applyElementDamage(elemAnger, power*epRatio*epMul, op, t)
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
	op.onOperatorElementAttack()
	return true
}
