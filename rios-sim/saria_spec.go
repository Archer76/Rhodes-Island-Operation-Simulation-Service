package main

import (
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/core"
	"rios-sim/mechanisms"
	"strings"
)

const (
	sariaID  = "char_202_demkni"
	sariaKey = "demkni_202_source"
	sariaX   = "uniequip_002_demkni"
	sariaY   = "uniequip_003_demkni"
)

type sariaHandler struct{}

func init() {
	core.RegisterImplementedOperator(sariaID, "塞雷娅")
	registerOperatorHandler(sariaHandler{})
}

func (sariaHandler) CharID() string { return sariaID }

func (sariaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}

	return setOperatorOutCustomSource(out, sariaKey, s)
}

func sariaGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	gaps := pluginAuditGaps(s, name, i, true, sariaClaim)
	if _, err := sariaDecode(s); err != nil && s != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "saria.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (sariaHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, sariaKey)
	return sariaGaps(s, out.Name, row.PlanIdx), true
}

func (sariaHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, sariaKey)
	return sariaGaps(s, op.Name, i)
}

func (h sariaHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

var sariaClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{sariaX: true, sariaY: true},
	TraitKeys:      map[string]bool{"heal_scale": true, "hp_ratio": true, "damage_resistance": true},
	TalentKeys:     map[string]bool{"atk": true, "def": true, "interval": true, "max_stack_cnt": true, "sp": true, "demkni_e_sp.sp": true, "demkni_e_sp[rhine].sp": true},
	SkillKeys: map[int]map[string]bool{
		1: {"heal_scale": true, "ct": true},
		2: {"heal_scale": true},
		3: {"attack@heal_scale": true, "demkni_s_3.damage_scale": true, "demkni_s_3.move_speed": true, "fake.b": true},
	},
}

type sariaRuntime struct {
	slot                                        int
	cells                                       [][2]int
	deployed, interval, limit, stacks, atk, def float64
	sp, rhine, lowRatio, lowScale, resistance   float64
	heal, slow, fragile, duration               float64
	charges                                     int
	marked                                      []*enemy
}

func sariaDecode(s *PluginSourceSpec) (*sariaRuntime, error) {
	if s == nil || !s.ConsumerImplemented || s.CharID != sariaID || s.OperatorSkill == nil || sariaClaim.SkillKeys[s.Slot] == nil || s.Potential < 1 || s.Potential > 6 || s.Level < 1 || s.Elite < 0 || s.Elite > 2 || s.Slot > s.Elite+1 || len(s.Talents) != s.Elite {
		return nil, fmt.Errorf("invalid Saria source")
	}
	r := &sariaRuntime{slot: s.Slot, cells: s.SkillRangeAbsCells}
	var skill struct {
		RangeID, Description, SkillType string
		Duration                        float64
		SPData                          struct{ MaxChargeTime int }
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	if json.Unmarshal(s.OperatorSkill.Raw, &skill) != nil || s.OperatorSkill.Level != s.SkillLevel || s.SkillID != s.OperatorSkill.ID || s.OperatorSkill.ID != fmt.Sprintf("skchr_demkni_%d", s.Slot) || skill.RangeID == "" || skill.RangeID != s.SkillRangeID || len(r.cells) == 0 || len(b) != len(sariaClaim.SkillKeys[s.Slot]) {
		return nil, fmt.Errorf("invalid Saria skill or range")
	}
	r.charges = skill.SPData.MaxChargeTime
	r.duration = skill.Duration
	r.heal = b["heal_scale"]
	if r.slot == 3 {
		r.heal = b["attack@heal_scale"]
		r.slow = b["demkni_s_3.move_speed"]
		r.fragile = b["demkni_s_3.damage_scale"] - 1
		if skill.SkillType != "MANUAL" || !strings.Contains(skill.Description, "每秒回复") || r.duration <= 0 || r.slow >= 0 || r.fragile <= 0 || math.Abs(r.fragile-b["fake.b"]) > 1e-9 {
			return nil, fmt.Errorf("invalid Calcification")
		}
	} else if skill.SkillType != "AUTO" || r.duration != 0 || (r.slot == 1 && (!strings.Contains(skill.Description, "血量不足一半") || b["ct"] != float64(r.charges))) {
		return nil, fmt.Errorf("invalid automatic heal")
	}
	if r.heal <= 0 || r.charges < 1 {
		return nil, fmt.Errorf("missing heal or charges")
	}
	suit := func(b map[string]float64) bool {
		r.atk, r.def, r.interval, r.limit = b["atk"], b["def"], b["interval"], b["max_stack_cnt"]
		return len(b) == 4 && r.atk > 0 && r.def > 0 && r.interval > 0 && r.limit > 0
	}
	for _, tal := range s.Talents {
		b, _, _ := extractRawBlackboardMap(tal.Raw)
		if tal.Group == 1 && len(b) == 1 && b["sp"] > 0 {
			r.sp = b["sp"]
		} else if tal.Group != 0 || !suit(b) {
			return nil, fmt.Errorf("invalid Saria talent")
		}
	}
	if s.Elite >= 1 && r.limit == 0 || s.Elite == 2 && r.sp == 0 {
		return nil, fmt.Errorf("missing Saria talent")
	}
	if s.ModuleID == "" {
		if s.Module != nil || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 {
			return nil, fmt.Errorf("unexpected Saria module")
		}
		return r, nil
	}
	if s.Module == nil || s.Module.ID != s.ModuleID || s.Module.Level != s.ModuleLevel || s.ModuleLevel < 1 || s.ModuleLevel > 3 || s.Elite != 2 || s.Level < 60 || len(s.ModuleTalentOverrides) != min(1, s.ModuleLevel-1) {
		return nil, fmt.Errorf("invalid Saria module phase")
	}
	trait, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
	var upgrade map[string]float64
	if s.ModuleLevel > 1 {
		var override struct{ TalentIndex *int }
		if json.Unmarshal(s.ModuleTalentOverrides[0], &override) != nil || override.TalentIndex == nil || *override.TalentIndex != map[string]int{sariaX: 1, sariaY: 0}[s.ModuleID] {
			return nil, fmt.Errorf("invalid Saria module talent index")
		}
		upgrade, _, _ = extractRawBlackboardMap(s.ModuleTalentOverrides[0])
	}
	switch s.ModuleID {
	case sariaX:
		r.lowRatio, r.lowScale = trait["hp_ratio"], trait["heal_scale"]
		if len(trait) != 2 || r.lowRatio <= 0 || r.lowScale <= 1 {
			return nil, fmt.Errorf("invalid Saria X trait")
		}
		switch s.ModuleLevel {
		case 2:
			r.sp = upgrade["sp"]
			if len(upgrade) != 1 || r.sp <= 0 {
				return nil, fmt.Errorf("invalid X2 recovery")
			}
		case 3:
			r.sp, r.rhine = upgrade["demkni_e_sp.sp"], upgrade["demkni_e_sp[rhine].sp"]
			if len(upgrade) != 2 || r.sp <= 0 || r.rhine <= 0 {
				return nil, fmt.Errorf("invalid X3 recovery")
			}
		}
	case sariaY:
		r.resistance = trait["damage_resistance"]
		if len(trait) != 1 || r.resistance <= 0 || (s.ModuleLevel > 1 && !suit(upgrade)) {
			return nil, fmt.Errorf("invalid Saria Y")
		}
	default:
		return nil, fmt.Errorf("unknown Saria module")
	}
	return r, nil
}

func (sariaHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, _ *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, sariaKey)
	if err != nil {
		return err
	}
	r, err := sariaDecode(s)
	if err != nil {
		return err
	}
	sk.Infinite, sk.Duration, sk.MaxCharge = false, r.duration, r.charges
	return nil
}

func (sariaHandler) OnDeploy(o *operator, _ *Spec, t float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, sariaKey)
	if err != nil {
		return err
	}
	r, err := sariaDecode(s)
	if err != nil {
		return err
	}
	r.deployed = t
	setOperatorState(o, r)
	// Conditional auto skills hold their SP until an eligible target exists.
	if r.slot < 3 && o.spec.Skill != nil {
		sk := *o.spec.Skill
		sk.AutoTrigger = false
		o.spec.Skill = &sk
		o.autoSkill = false
	}
	return nil
}

func sariaAutomatic(o *operator) bool {
	r, ok := getOperatorState[sariaRuntime](o)
	return ok && r.slot < 3
}

func (sariaHandler) ModifyATK(o *operator, v float64) float64 {
	if r, ok := getOperatorState[sariaRuntime](o); ok {
		return v + o.spec.ATK*r.atk*r.stacks
	}
	return v
}

func (sariaHandler) ModifyDEF(o *operator, v float64) float64 {
	if r, ok := getOperatorState[sariaRuntime](o); ok {
		return v + o.spec.DEF*r.def*r.stacks
	}
	return v
}

func (sariaHandler) ModifyIncomingDamage(o *operator, v float64) float64 {
	if r, ok := getOperatorState[sariaRuntime](o); ok {
		return v * (1 - r.resistance)
	}
	return v
}

func (r *sariaRuntime) eligible(a *operator) bool {
	return a != nil && a.alive() && a.hp < a.maxHP() && inCells(r.cells, cellOf(a.cell)) && a.acceptsFriendlyHealing()
}

func (r *sariaRuntime) restore(o, a *operator, power float64, v *Verdict) {
	amount := power * r.heal
	if a.hp < a.maxHP()*r.lowRatio {
		amount *= r.lowScale
	}
	if a.healFromCharacter(o, amount, v) <= 0 || r.sp == 0 || a.skillActive {
		return
	}
	sk := a.spec.Skill
	if sk == nil || sk.Passive || sk.SPCost <= 0 {
		return
	}
	sp := r.sp
	if r.rhine > 0 && a.spec.GroupID == "rhine" {
		sp = r.rhine
	}
	a.sp = a.spClock.AddNumeric(a.sp, sp, sk.SPCost*float64(max(1, sk.MaxCharge)))
}

func (r *sariaRuntime) healAll(o *operator, ops []*operator, power float64, v *Verdict) {
	for _, a := range ops {
		if r.eligible(a) {
			r.restore(o, a, power, v)
		}
	}
}

// Calcification replaces ordinary swings at a fixed one-second interval
// (每秒回复), after ASPD, while retaining the attack loop's disarm checks.
func sariaInterval(o *operator, base float64) float64 {
	if r, ok := getOperatorState[sariaRuntime](o); ok && r.slot == 3 {
		return 1
	}
	return base
}

func (sariaHandler) PerformAttack(o *operator, ops []*operator, _ []*enemy, power, t float64, v *Verdict) bool {
	r, ok := getOperatorState[sariaRuntime](o)
	if !ok || o.spec.Skill == nil {
		return false
	}
	if r.slot == 3 && o.skillActive {
		r.healAll(o, ops, power, v)
		return true
	}
	if r.slot != 1 || o.sp < o.spec.Skill.SPCost {
		return false
	}
	var target *operator
	// 急救: 血量不足一半. Preserve deployment order on ties.
	for _, a := range ops {
		if r.eligible(a) && 2*a.hp < a.maxHP() && (target == nil || a.hp*target.maxHP() < target.hp*a.maxHP()) {
			target = a
		}
	}
	if target == nil {
		return false
	}
	activate(o, t, nil, nil, v, false)
	r.restore(o, target, power, v)
	deactivate(o)
	return true
}

func (sariaHandler) Tick(ops []*operator, enemies []*enemy, _, t float64, _ *Spec, v *Verdict) {
	for _, o := range ops {
		r, ok := getOperatorState[sariaRuntime](o)
		if !ok || !o.alive() {
			continue
		}
		if r.interval > 0 {
			r.stacks = math.Min(r.limit, math.Floor((t-r.deployed+1e-9)/r.interval))
		}
		if r.slot == 2 && o.spec.Skill != nil && o.sp >= o.spec.Skill.SPCost && o.stunTimer <= 0 && o.freezeTimer <= 0 && o.dozeTimer <= 0 {
			for _, a := range ops {
				if r.eligible(a) {
					power := o.atk()
					activate(o, t, nil, nil, v, false)
					r.healAll(o, ops, power, v)
					deactivate(o)
					break
				}
			}
		}
		if r.slot != 3 {
			continue
		}
		r.clearMarks()
		if !o.skillActive {
			continue
		}
		for _, e := range enemies {
			if e != nil && e.alive() && !e.leaked && !e.offMap && inCells(r.cells, cellOf(e.position)) {
				e.magicFragile.Add(sariaKey, r.fragile, math.Inf(1))
				e.sariaSlow = r.slow
				r.marked = append(r.marked, e)
			}
		}
	}
}

func (r *sariaRuntime) clearMarks() {
	for _, e := range r.marked {
		e.sariaSlow = 0
		for i, b := range e.magicFragile.Buffs {
			if b.Name == sariaKey {
				e.magicFragile.Buffs = append(e.magicFragile.Buffs[:i], e.magicFragile.Buffs[i+1:]...)
				break
			}
		}
	}
	r.marked = r.marked[:0]
}

func (sariaHandler) OnSkillActivate(o *operator, _ float64, _ bool, _ *Verdict) {
	if r, ok := getOperatorState[sariaRuntime](o); ok && r.slot == 3 {
		o.attackTimer = 0
		o.attackClock.Reset()
	}
}

func (sariaHandler) OnSkillDeactivate(o *operator) {
	if r, ok := getOperatorState[sariaRuntime](o); ok {
		r.clearMarks()
	}
}

func (sariaHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if o.skillActive {
		deactivate(o)
	}
	if r, ok := getOperatorState[sariaRuntime](o); ok {
		r.clearMarks()
	}
	setOperatorState(o, nil)
}
