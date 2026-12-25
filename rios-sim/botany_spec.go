package main

import (
	"fmt"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	botanyCharID    = "char_4223_botany"
	botanySourceKey = "botany_4223_source"
	botanyModuleXID = "uniequip_002_botany"
)

func init() {
	core.RegisterImplementedOperator(botanyCharID, "伯塔尼")
	registerOperatorHandler(botanyHandler{})
}

var botanyClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		botanyModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{"attack_speed": true, "max_stack_cnt": true},
	SkillKeys: map[int]map[string]bool{
		1: map[string]bool{"atk_scale": true, "botany_s1_extra.atk_scale": true, "botany_s1_extra.ep_damage_ratio": true, "ep_damage_ratio": true},
		2: map[string]bool{"attack@ep_break_recover_speed": true, "attack@ep_damage_ratio": true, "attack@extra_atk_scale": true, "attack@max_target": true},
	},
}

type BotanyConfig struct {
	Slot, Limit       int
	Speed, EliteScale float64
	Skill             map[string]float64
}
type BotanyRuntime struct {
	Config BotanyConfig
	Stacks int
}

func parseBotanyConfig(src *PluginSourceSpec) (BotanyConfig, error) {
	c := BotanyConfig{Slot: src.Slot, EliteScale: 1}
	if src.ModuleID != "" {
		m, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		c.EliteScale = m["ep_damage_scale"]
		if src.ModuleID != botanyModuleXID || src.ModuleLevel < 1 || src.ModuleLevel > 3 || c.EliteScale <= 0 || (src.ModuleLevel >= 2 && len(src.ModuleTalentOverrides) != 1) {
			return c, fmt.Errorf("invalid Botany module %s level %d", src.ModuleID, src.ModuleLevel)
		}
	}
	for _, tal := range src.Talents {
		b, _, _ := extractRawBlackboardMap(tal.Raw)
		c.Speed, c.Limit = b["attack_speed"], int(b["max_stack_cnt"])
	}
	for _, mt := range src.ModuleTalentOverrides {
		b, _, _ := extractRawBlackboardMap(mt)
		c.Speed, c.Limit = b["attack_speed"], int(b["max_stack_cnt"])
	}
	if src.OperatorSkill != nil {
		c.Skill, _, _ = extractRawBlackboardMap(src.OperatorSkill.Raw)
	}
	return c, nil
}

type botanyHandler struct{}

func (botanyHandler) CharID() string { return botanyCharID }

func (botanyHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseBotanyConfig(src); err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, botanySourceKey, src)
}

func (botanyHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "MAGIC"
	if act != nil {
		act.DamageType = "MAGIC"
	}

	if sk != nil && act != nil {
		src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, botanySourceKey)
		if err != nil {
			return err
		}
		c, err := parseBotanyConfig(src)
		if err != nil {
			return err
		}
		sk.Infinite = row.Skill == 1
		if row.Skill == 1 {
			act.AtkScale = c.Skill["atk_scale"]
		} else if row.Skill == 2 {
			act.MaxTarget = int(c.Skill["attack@max_target"])
			act.TargetRange = &TargetRangeSpec{Cells: src.SkillRangeAbsCells}
		}
	}
	return nil
}
func (botanyHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, botanySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, botanyClaimSpec), true
}

func (botanyHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, botanySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, botanyClaimSpec)
}

func (h botanyHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (botanyHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, botanySourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("botany: missing %s", botanySourceKey)
	}
	cfg, err := parseBotanyConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &BotanyRuntime{Config: cfg})
	return nil
}

func (botanyHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	setOperatorState(op, nil)
}

func (botanyHandler) OnSkillActivate(*operator, float64, bool, *Verdict) {}
func (botanyHandler) OnSkillDeactivate(*operator)                        {}
func botanyBurst(o *operator, e *enemy) {
	if r, ok := getOperatorState[BotanyRuntime](o); ok && r.Stacks < r.Config.Limit && inCells(o.targetRange(), cellOf(e.position)) {
		r.Stacks++
	}
}
func botanyRecovery(e *enemy) float64 {
	for _, o := range *e.sim.ops {
		if o != nil && o.spec.CharID == botanyCharID && o.skillActive && o.alive() {
			if r, ok := getOperatorState[BotanyRuntime](o); ok && r.Config.Slot == 2 && inCells(o.targetRange(), cellOf(e.position)) {
				return r.Config.Skill["attack@ep_break_recover_speed"]
			}
		}
	}
	return 0
}
func (botanyHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, power, t float64, _ *Verdict) bool {
	r, ok := getOperatorState[BotanyRuntime](o)
	if !ok || !o.skillActive {
		return false
	}
	b := r.Config.Skill
	n := 1
	if r.Config.Slot == 2 {
		n = int(b["attack@max_target"])
	}
	targets := pickTargets(o, es, n, t)
	if len(targets) == 0 {
		return false
	}
	for _, e := range targets {
		ep := power
		if isEliteOrBoss(e) {
			ep *= r.Config.EliteScale
		}
		hit := func(kind string, scale, ratio float64) {
			if !e.alive() || e.pendingReborn() {
				return
			}
			if p := e.dodgeVs(kind); p > 0 && o.ensureProbRNG().chance(p) {
				return
			}
			e.takeTyped(resolveDamage(power, kind, scale, e.def(), e.res(), 0), kind, o, false)
			if ratio > 0 {
				e.applyElementDamage(elemWater, ep*ratio, o, t)
			}
		}
		if r.Config.Slot == 1 {
			// Check before the first packet changes the erosion gauge.
			fresh := e.element == nil || e.element.ep[elemWater] == e.element.max
			hit("MAGIC", b["atk_scale"], b["ep_damage_ratio"])
			if fresh {
				hit("MAGIC", b["botany_s1_extra.atk_scale"], b["botany_s1_extra.ep_damage_ratio"])
			}
		} else {
			hit("MAGIC", o.atkScale(), b["attack@ep_damage_ratio"])
			hit("PHYSICAL", b["attack@extra_atk_scale"], 0)
		}
	}
	if r.Config.Slot == 1 {
		deactivate(o)
	} else {
		spOnAttack(o)
	}
	return true
}
