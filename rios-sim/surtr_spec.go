package main

import (
	"fmt"
	"math"
	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	surtrID  = "char_350_surtr"
	surtrKey = "surtr_350_source"
	surtrX   = "uniequip_002_surtr"
	surtrY   = "uniequip_003_surtr"
)

type surtrHandler struct{}

func init() {
	core.RegisterImplementedOperator(surtrID, "史尔特尔")
	registerOperatorHandler(surtrHandler{})
}

func (surtrHandler) CharID() string { return surtrID }

var surtrClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{surtrX: true, surtrY: true},
	TraitKeys:      map[string]bool{"attack_speed": true, "damage_scale": true},
	TalentKeys:     map[string]bool{"surtr_t_2[withdraw].attack_speed": true, "magic_resist_penetrate_fixed": true, "surtr_t_2[withdraw].interval": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true},
		2: {"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "attack@surtr_s_2[critical].atk_scale": true},
		3: {"ability_range_forward_extend": true, "atk": true, "attack@max_target": true, "duration": true, "hp_ratio": true, "interval": true, "max_hp": true},
	},
}

type surtrRuntime struct {
	slot                                       int
	pen, ash, speed, fragile, single           float64
	interval, ramp, ratio, start, expires, now float64
	ticks                                      int
	marked                                     []*enemy
	baseTiming, activeTiming                   *AttackTimingSpec
}

func surtrDecode(s *PluginSourceSpec) (*surtrRuntime, error) {
	if s == nil || s.CharID != surtrID || !s.ConsumerImplemented || s.OperatorSkill == nil || surtrClaim.SkillKeys[s.Slot] == nil {
		return nil, fmt.Errorf("invalid Surtr source")
	}
	r := &surtrRuntime{slot: s.Slot}
	for _, tal := range s.Talents {
		b, _, _ := extractRawBlackboardMap(tal.Raw)
		r.pen += b["magic_resist_penetrate_fixed"]
		r.ash += b["surtr_t_2[withdraw].interval"]
	}
	for _, raw := range s.ModuleTalentOverrides {
		b, _, _ := extractRawBlackboardMap(raw)
		if v, ok := b["magic_resist_penetrate_fixed"]; ok {
			r.pen = v
		}
		if v, ok := b["surtr_t_2[withdraw].interval"]; ok {
			r.ash = v
			r.speed = b["surtr_t_2[withdraw].attack_speed"]
		}
	}
	if s.Elite >= 1 && (r.pen <= 0 || r.ash <= 0) {
		return nil, fmt.Errorf("missing Surtr talents")
	}
	if s.ModuleID != "" {
		b, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		switch s.ModuleID {
		case surtrX:
			if b["attack_speed"] <= 0 || (s.ModuleLevel >= 2 && len(s.ModuleTalentOverrides) == 0) {
				return nil, fmt.Errorf("missing Surtr module X effects")
			}
		case surtrY:
			r.fragile = b["damage_scale"] - 1
			if r.fragile <= 0 || (s.ModuleLevel >= 2 && r.speed <= 0) {
				return nil, fmt.Errorf("missing Surtr module effects")
			}
		default:
			return nil, fmt.Errorf("unknown Surtr module %s", s.ModuleID)
		}
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	for key := range surtrClaim.SkillKeys[s.Slot] {
		if b[key] <= 0 {
			return nil, fmt.Errorf("missing Surtr skill key %s", key)
		}
	}
	r.single = b["attack@surtr_s_2[critical].atk_scale"]
	r.interval, r.ramp, r.ratio = b["interval"], b["duration"], b["hp_ratio"]
	return r, nil
}

func (surtrHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, surtrKey, s)
}

func surtrGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	gaps := pluginAuditGaps(s, name, i, true, surtrClaim)
	if _, err := surtrDecode(s); err != nil && s != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "surtr.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (surtrHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, surtrKey)
	return surtrGaps(s, out.Name, row.PlanIdx), true
}

func (surtrHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, surtrKey)
	return surtrGaps(s, op.Name, i)
}

func (h surtrHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

func (surtrHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, surtrKey)
	if err != nil {
		return err
	}
	if s == nil || s.OperatorSkill == nil {
		return fmt.Errorf("missing Surtr skill")
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	a.DamageType = "MAGIC"
	if s.Slot == 1 {
		a.AtkScale = b["atk_scale"]
		// Hold the charged strike until a swing, even if no enemy is in range.
		sk.Infinite = true
		return nil
	}
	a.MaxTarget = int(b["attack@max_target"])
	f := facingVector(row.Direction)
	cells := append([][2]int(nil), out.Range...)
	for i := 0; i < int(b["ability_range_forward_extend"]); i++ {
		n := len(cells)
		cells = append(cells, [2]int{out.Cell[0] + n*f[0], out.Cell[1] + n*f[1]})
	}
	a.TargetRange = &TargetRangeSpec{Cells: cells}
	if s.Slot == 3 {
		hp := out.MaxHP + b["max_hp"]
		a.MaxHP = &hp
		sk.SelfHealMaxHPRatio = 1
	}
	return nil
}

func (surtrHandler) OnDeploy(o *operator, _ *Spec, t float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, surtrKey)
	if err != nil {
		return err
	}
	r, err := surtrDecode(s)
	if err != nil {
		return err
	}
	r.now = t
	setOperatorState(o, r)
	return nil
}

// Both modifiers precede mitigation, including the minimum damage floor.
func surtrAttackParams(o *operator, res, scale float64, count int) (float64, float64) {
	if r, ok := getOperatorState[surtrRuntime](o); ok {
		if res > 0 {
			res = math.Max(0, res-r.pen)
		}
		if o.skillActive && r.slot == 2 && count == 1 {
			scale *= r.single
		}
	}
	return res, scale
}

// Resolve after attack recovery, so a miss spends the strike without granting SP.
func surtrFinishStrike(o *operator, targets []*enemy) {
	if r, ok := getOperatorState[surtrRuntime](o); ok && r.slot == 1 && len(targets) > 0 {
		deactivate(o)
		if !targets[0].alive() && targets[0].lastHitBy == o {
			o.sp = o.spClock.AddNumeric(0, o.spec.Skill.SPCost, o.spec.Skill.SPCost)
		}
	}
}

func (surtrHandler) OnSkillActivate(o *operator, t float64, _ bool, _ *Verdict) {
	if r, ok := getOperatorState[surtrRuntime](o); ok {
		r.start = t
		r.ticks = 0
	}
}

func (surtrHandler) OnPreFatalDamage(o *operator, _ float64, _ string, _ *operator, _ int) bool {
	r, ok := getOperatorState[surtrRuntime](o)
	if !ok || r.ash <= 0 || !o.alive() {
		return false
	}
	if o.sim != nil && o.sim.time != nil {
		r.now = *o.sim.time
	}
	o.damageTaken += math.Max(0, o.hp-1)
	r.lock(o)
	return true
}

func (r *surtrRuntime) lock(o *operator) {
	o.hp = 1
	if r.expires != 0 {
		return
	}
	r.expires = r.now + r.ash
	if r.speed > 0 {
		// Keep the shared wire profiles immutable across redeployments.
		boost := func(a *AttackTimingSpec) *AttackTimingSpec {
			if a == nil {
				return nil
			}
			b := *a
			b.ASPD += r.speed
			return &b
		}
		r.baseTiming = o.spec.AttackTiming
		o.spec.AttackTiming = boost(r.baseTiming)
		if o.spec.Active != nil {
			a := *o.spec.Active
			r.activeTiming = a.AttackTiming
			a.AttackTiming = boost(a.AttackTiming)
			o.spec.Active = &a
		}
	}
}

// Use the timing path even without other conditional speed modifiers.
func (surtrHandler) ModifyBaseAttackTime(_ *operator, base float64) float64 { return base }

// Refresh only this module's contribution. Block-count buffs can add targets.
func (r *surtrRuntime) clearMarks() {
	for _, e := range r.marked {
		f := &e.magicFragile
		for i, b := range f.Buffs {
			if b.Name == surtrY {
				f.Buffs = append(f.Buffs[:i], f.Buffs[i+1:]...)
				break
			}
		}
	}
	r.marked = r.marked[:0]
}

func (surtrHandler) Tick(ops []*operator, _ []*enemy, _, t float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		r, ok := getOperatorState[surtrRuntime](o)
		if !ok || !o.alive() {
			continue
		}
		r.now = t
		if r.expires > 0 && t+1e-9 >= r.expires {
			o.clearBlockingTargets()
			o.retreat()
			continue
		}
		if r.fragile > 0 {
			r.clearMarks()
			for _, e := range o.blocking {
				if e != nil && e.blockedBy == o && e.alive() && !e.leaked && !e.offMap {
					e.magicFragile.Add(surtrY, r.fragile, math.Inf(1))
					r.marked = append(r.marked, e)
				}
			}

		}
		if !o.skillActive || r.slot != 3 {
			continue
		}
		// PRTS 黄昏: discrete linear HP loss, independent of damage mitigation.
		for float64(r.ticks+1)*r.interval <= t-r.start+1e-9 {
			r.ticks++
			elapsed := float64(r.ticks) * r.interval
			loss := o.maxHP() * r.ratio * r.interval * math.Min(1, elapsed/r.ramp)
			if loss >= o.hp {
				r.lock(o)
			} else {
				o.hp -= loss
			}
		}
	}
}

func (surtrHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if r, ok := getOperatorState[surtrRuntime](o); ok {
		r.clearMarks()
		if r.expires > 0 && r.speed > 0 {
			o.spec.AttackTiming = r.baseTiming
			if o.spec.Active != nil {
				o.spec.Active.AttackTiming = r.activeTiming
			}
		}
		if o.skillActive {
			deactivate(o)
		}
		setOperatorState(o, nil)
	}
}
