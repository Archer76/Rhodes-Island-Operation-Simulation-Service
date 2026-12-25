package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	juCharID    = "char_4221_ju"
	juSourceKey = "ju_4221_source"
	juBadge     = "uniequip_001_ju"
	juModule    = "uniequip_002_ju"
)

type juHandler struct{}

func init() {
	core.RegisterImplementedOperator(juCharID, "矩")
	registerOperatorHandler(juHandler{})
}

func (juHandler) CharID() string { return juCharID }

var juClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{juModule: true, juBadge: true},
	TalentKeys:     map[string]bool{"atk_scale": true, "value": true, "hp_ratio": true, "damage_scale": true, "interval": true, "move_speed": true, "sp": true},
	SkillKeys: map[int]map[string]bool{
		1: map[string]bool{"atk_scale_s1": true},
		2: map[string]bool{"atk": true, "atk_scale_s2_extra": true, "attack@max_target_s2": true, "hp_ratio": true},
	},
}

func (juHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err = juDecode(s); err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, juSourceKey, s)
}

func (juHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {

	if sk != nil && sk.MaxCharge == 2 {
		sk.AutoTrigger = false
		sk.Infinite = false
		sk.Duration = 0
	}
	if a != nil {
		a.ATK = out.ATK
	}
	return nil
}
func juGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, juClaim)
	if _, err := juDecode(s); err != nil {
		g = append(g, mechanisms.Gap{ID: "ju.invalid_source", CharID: juCharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return g
}

func (juHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, juSourceKey)
	return juGaps(s, out.Name, row.PlanIdx), true
}

func (juHandler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, juSourceKey)
	return juGaps(s, o.Name, i)
}

func (h juHandler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (juHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, juSourceKey)
	r, err := juDecode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (juHandler) OnExit(o *operator, _ float64, _ *Verdict) { setOperatorState(o, nil) }

type juWound struct{ until, speed, sp float64 }
type juImpact struct {
	e   *enemy
	due float64
}
type juRuntime struct {
	slot, count                                                                int
	interval, speed, sp, scale, atk, hp, weight, heavy, low, bonus, scan, next float64
	queue                                                                      []juImpact
}

func juDecode(s *PluginSourceSpec) (*juRuntime, error) {
	bad := fmt.Errorf("invalid Ju source")
	if s == nil || !s.ConsumerImplemented || s.CharID != juCharID || s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil || s.SkillID != fmt.Sprintf("skchr_ju_%d", s.Slot) || s.OperatorSkill.ID != s.SkillID || s.OperatorSkill.Level != s.SkillLevel || len(s.Talents) != 1 {
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.Talents[0].Raw)
	r := &juRuntime{slot: s.Slot, interval: b["interval"], speed: 1 + b["move_speed"], sp: b["sp"]}
	if len(b) != 3 || r.interval <= 0 || r.speed <= 0 || r.speed >= 1 || r.sp <= 0 {
		return nil, bad
	}
	switch s.ModuleID {
	case "", juBadge:
		if s.Module != nil || s.ModuleLevel != 0 || len(s.ModuleTalentOverrides)+len(s.ModuleTraitOverride) != 0 {
			return nil, bad
		}
	case juModule:
		if s.Module == nil || s.Module.ID != juModule || s.Module.Level != s.ModuleLevel || s.ModuleLevel < 1 || s.ModuleLevel > 3 || len(s.ModuleTalentOverrides) != min(2, s.ModuleLevel) {
			return nil, bad
		}
		if m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride); len(m) > 0 {
			return nil, bad
		}
		for _, raw := range s.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(raw)
			if len(m) != 2 {
				return nil, bad
			}
			if m["value"] > 0 && m["atk_scale"] > 1 {
				r.weight, r.heavy = m["value"], m["atk_scale"]
			} else if m["hp_ratio"] > 0 && m["damage_scale"] > 1 {
				r.low, r.bonus = m["hp_ratio"], m["damage_scale"]
			} else {
				return nil, bad
			}
		}
		if r.heavy == 0 || s.ModuleLevel > 1 && r.bonus == 0 {
			return nil, bad
		}
	default:
		return nil, bad
	}
	b, _, _ = extractRawBlackboardMap(s.OperatorSkill.Raw)
	if r.slot == 1 {
		r.scale = b["atk_scale_s1"]
		if len(b) != 1 || r.scale <= 0 {
			return nil, bad
		}
	} else {
		r.scale, r.atk, r.hp, r.count = b["atk_scale_s2_extra"], b["atk"], b["hp_ratio"], int(b["attack@max_target_s2"])
		if len(b) != 4 || r.scale <= 0 || r.atk <= 0 || r.hp <= 0 || r.count != 2 {
			return nil, bad
		}
	}
	return r, nil
}

func juLethal(e *enemy, o *operator, d float64) float64 {
	if w := e.juWound; w != nil {
		if o != nil && o.alive() && !o.skillActive && o.spec.Skill != nil && !o.spec.Skill.Passive {
			sk := o.spec.Skill
			o.sp = o.spClock.AddNumeric(o.sp, w.sp, sk.SPCost*math.Max(1, float64(sk.MaxCharge)))
		}
		e.juWound = nil
	} else if r, ok := getOperatorState[juRuntime](o); ok {
		e.juWound = &juWound{*e.sim.time + r.interval, r.speed, r.sp}
		e.blockedBy = nil
		return math.Max(0, d-1)
	}
	return d
}

func (r *juRuntime) hit(o *operator, e *enemy, raw, t float64, v *Verdict) {
	if r.heavy > 0 && e.weight() >= r.weight {
		raw *= r.heavy
	}
	dmg := resolveDamage(raw, "PHYSICAL", 1, e.def(), e.res(), 0)
	if e.hp < e.spec.HP*r.low {
		dmg *= r.bonus
	}
	dealt := e.takeTyped(dmg, "PHYSICAL", o, false)
	v.DamageDealt += dealt
	v.Events = append(v.Events, Event{T: t, Who: o.spec.Name, Kind: "damage", Damage: &DamageEventDetail{Target: e.spec.Name, TargetIndex: e.index, DamageType: "PHYSICAL", Raw: raw, Resolved: dmg, Dealt: dealt, HPAfter: e.hp}})
}
func (juHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, atk, t float64, v *Verdict) bool {
	r, ok := getOperatorState[juRuntime](o)
	if !ok {
		return false
	}
	targets := pickTargets(o, es, len(es)+1, t)
	if len(targets) == 0 {
		return false
	}
	sk := o.spec.Skill
	if r.slot == 1 && o.spClock.ReadyNumeric(o.sp, sk.SPCost) {
		for _, e := range targets {
			if e.juWound == nil && e.hp <= e.spec.HP/2 {
				o.sp = o.spClock.SpendNumeric(o.sp, sk.SPCost)
				o.spCharges++
				v.Events = append(v.Events, Event{T: t, Kind: "skill", Who: o.spec.Name})
				r.hit(o, e, atk*r.scale, t, v)
				return true
			}
		}
	}
	n := 1
	if o.skillActive && r.slot == 2 {
		n = r.count
		atk *= 1 + r.atk
	}
	for _, e := range targets {
		if e.juWound == nil {
			r.hit(o, e, atk, t, v)
			n--
			if n == 0 {
				break
			}
		}
	}
	return true
}

// PRTS 矩, 良翼难乘: independent aura, shared lifetime mark until rebirth.
func (juHandler) Tick(ops []*operator, es []*enemy, _, t float64, _ *Spec, v *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != juCharID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[juRuntime](o)
		if !ok || r.slot != 2 {
			continue
		}
		if o.skillActive && t+1e-9 >= r.scan {
			r.scan = t + .2
			for _, e := range pickTargets(o, es, len(es)+1, t) {
				if !e.juMarked && e.juWound == nil && e.hp < e.spec.HP*r.hp {
					e.juMarked = true
					due := math.Max(t+.9, r.next)
					r.next = due + .3
					r.queue = append(r.queue, juImpact{e, due})
				}
			}
		}
		for len(r.queue) > 0 && r.queue[0].due <= t+1e-9 {
			e := r.queue[0].e
			r.queue = r.queue[1:]
			if e.juMarked && e.alive() && !e.leaked && !e.offMap && e.juWound == nil && enemySelectableByOperator(e, selAbility) {
				atk := o.atk()
				if o.skillActive {
					atk *= 1 + r.atk
				}
				r.hit(o, e, atk*r.scale, t, v)
			}
		}
	}
}
