package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	lieselCharID    = "char_4031_liesel"
	lieselSourceKey = "liesel_4031_source"
	lieselBadge     = "uniequip_001_liesel"
	lieselModule    = "uniequip_002_liesel"
)

type lieselHandler struct{}

func init() {
	core.RegisterImplementedOperator(lieselCharID, "复奏")
	registerOperatorHandler(lieselHandler{})
}

func (lieselHandler) CharID() string { return lieselCharID }

var lieselClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{lieselModule: true, lieselBadge: true},
	TalentKeys:     map[string]bool{"damage_scale": true, "min_target_cnt": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true},
		2: {"atk_scale": true, "liesel_s_2[dot].atk_scale": true, "liesel_s_2[dot].duration": true, "max_target_cnt": true},
	},
}

type lieselRuntime struct {
	slot, threshold, count, ticks int
	talent, scale, dot            float64
	auto                          bool
	locked                        map[*enemy]float64
	dots                          map[*enemy]lieselDot
}
type lieselDot struct {
	next, raw float64
	left      int
}

func lieselDecode(s *PluginSourceSpec) (*lieselRuntime, error) {
	bad := fmt.Errorf("invalid Liesel trait, talents, skill or module")
	if s == nil || !s.ConsumerImplemented || s.CharID != lieselCharID || s.Elite < 0 || s.Elite > 2 ||
		s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > min(2, s.Elite+1) || s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.OperatorSkill == nil || s.SkillID != fmt.Sprintf("skchr_liesel_%d", s.Slot) ||
		s.OperatorSkill.Level != s.SkillLevel || s.OperatorSkill.ID != s.SkillID || len(s.Talents) != min(s.Elite, 1) {
		return nil, bad

	}
	r := &lieselRuntime{slot: s.Slot, dots: make(map[*enemy]lieselDot)}
	for _, tal := range s.Talents {
		m, _, _ := extractRawBlackboardMap(tal.Raw)
		r.talent = m["damage_scale"]
		r.threshold = int(m["min_target_cnt"])
		if tal.Group != 0 || len(m) != 2 || r.talent <= 1 || r.threshold != 3 {
			return nil, bad
		}

	}
	switch s.ModuleID {
	case "", lieselBadge:
		if s.ModuleLevel != 0 || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || s.Module != nil {
			return nil, bad
		}
	case lieselModule:
		if s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 ||
			s.Module == nil || s.Module.ID != lieselModule || s.Module.Level != s.ModuleLevel ||
			len(s.ModuleTalentOverrides) != max(0, min(1, s.ModuleLevel-1)) {
			return nil, bad
		}
		if m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride); len(m) > 0 {
			return nil, bad
		}
		for _, mt := range s.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)

			if len(m) != 2 || m["min_target_cnt"] != 3 || m["damage_scale"] <= r.talent {
				return nil, bad
			}
			r.talent = m["damage_scale"]
		}
	default:
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	r.scale = b["atk_scale"]
	r.count = int(b["max_target_cnt"])
	r.ticks = int(b["liesel_s_2[dot].duration"])
	r.dot = b["liesel_s_2[dot].atk_scale"]
	if r.scale <= 0 || r.slot == 2 && (r.count != 3 || r.ticks != 6 || r.dot <= 0) {
		return nil, bad
	}
	return r, nil
}
func (lieselHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err = lieselDecode(s); err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, lieselSourceKey, s)
}

func (lieselHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {

	if sk != nil {
		sk.AutoTrigger = false
		sk.Infinite = false
		sk.Duration = 0
	}
	if a != nil {
		a.ATK = out.ATK
	}
	return nil
}
func lieselGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, lieselClaim)
	if _, err := lieselDecode(s); err != nil {
		g = append(g, mechanisms.Gap{ID: "liesel.invalid_source", CharID: lieselCharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return g
}

func (lieselHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, lieselSourceKey)
	return lieselGaps(s, out.Name, row.PlanIdx), true
}

func (lieselHandler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, lieselSourceKey)
	return lieselGaps(s, o.Name, i)
}

func (h lieselHandler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (lieselHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, lieselSourceKey)
	r, err := lieselDecode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (lieselHandler) OnExit(o *operator, _ float64, _ *Verdict) { setOperatorState(o, nil) }

// S1 spends only on attack. S2 requires an eligible primary target.
func lieselPrepare(o *operator, es []*enemy, t float64) {
	r, ok := getOperatorState[lieselRuntime](o)
	if !ok || !o.alive() {
		return
	}
	r.auto = r.auto || o.autoSkill
	o.autoSkill = false
	o.skillReq = r.slot == 2 && (r.auto || o.skillReq) && len(pickTargets(o, es, 1, t)) > 0
}
func (lieselHandler) OnSkillActivate(o *operator, t float64, _ bool, v *Verdict) {
	r, ok := getOperatorState[lieselRuntime](o)
	if !ok || r.slot != 2 || o.sim == nil || o.sim.enemies == nil {
		return
	}
	es := *o.sim.enemies
	atk := o.atk()
	// Re-select after each impact. Primary locks do not exclude splash hits.
	r.locked = make(map[*enemy]float64, r.count)
	for i := 0; i < r.count; i++ {

		candidates := make([]*enemy, 0, len(es))
		for _, candidate := range es {
			if r.locked[candidate] > t {
				continue
			}
			locked := false
			if o.sim.ops != nil {
				for _, ally := range *o.sim.ops {
					if ally == nil || ally == o || ally.spec.CharID != lieselCharID {
						continue
					}
					if other, ok := getOperatorState[lieselRuntime](ally); ok && other.locked[candidate] > t {
						locked = true
						break
					}
				}
			}
			if !locked {
				candidates = append(candidates, candidate)
			}
		}
		targets := pickTargets(o, candidates, 1, t)
		if len(targets) == 0 {
			break
		}
		e := targets[0]
		r.locked[e] = t + 1.5
		r.splash(o, e, es, atk, true, t, v)
	}
}
func (lieselHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, atk, t float64, v *Verdict) bool {
	r, ok := getOperatorState[lieselRuntime](o)
	if !ok {
		return false
	}
	targets := pickTargets(o, es, 1, t)
	if len(targets) == 0 {
		return false
	}
	sk := o.spec.Skill
	boost := r.slot == 1 && sk != nil && o.spClock.ReadyNumeric(o.sp, sk.SPCost)
	if boost {
		o.sp = o.spClock.SpendNumeric(o.sp, sk.SPCost)
		o.spCharges++
		if v != nil {
			v.Events = append(v.Events, Event{T: t, Kind: "skill", Who: o.spec.Name})
		}
	}
	r.splash(o, targets[0], es, atk, boost, t, v)
	return true
}

// PRTS Ripresa: both skills expand the normal 1.1 tile radius to 1.7.
func (r *lieselRuntime) splash(o *operator, center *enemy, es []*enemy, atk float64, boost bool, t float64, v *Verdict) {
	radius, raw := 1.1, atk
	if boost {
		radius, raw = 1.7, atk*r.scale
	}
	var hits []*enemy
	for _, e := range es {
		if e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() && math.Hypot(e.position[0]-center.position[0], e.position[1]-center.position[1]) <= radius {
			hits = append(hits, e)
		}
	}
	if r.threshold > 0 && len(hits) >= r.threshold {
		raw *= r.talent
	}
	for _, e := range hits {
		if p := e.dodgeVs("MAGIC"); p > 0 && o.ensureProbRNG().chance(p) {
			continue
		}
		lieselDamage(o, e, raw, t, v)
		if boost && r.slot == 2 && e.alive() {
			r.dots[e] = lieselDot{t + 1, atk * r.dot, r.ticks}
		}
	}
}
func lieselDamage(o *operator, e *enemy, raw, t float64, v *Verdict) {
	dmg := resolveDamage(raw, "MAGIC", 1, e.def(), e.res(), 0)
	dealt := e.takeTyped(applyEnemyMagicFragile(e, "MAGIC", dmg), "MAGIC", o, false)
	if v != nil {
		v.DamageDealt += dealt
	}
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if v != nil {
			v.Events = append(v.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}
func (lieselHandler) Tick(ops []*operator, es []*enemy, _, t float64, _ *Spec, v *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != lieselCharID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[lieselRuntime](o)
		if !ok || len(r.dots) == 0 {
			continue
		}
		for _, e := range es {
			d, ok := r.dots[e]
			if !ok {
				continue
			}
			for d.left > 0 && e.alive() && !e.leaked && !e.offMap && t+1e-9 >= d.next {
				lieselDamage(nil, e, d.raw, d.next, v)
				d.left--
				d.next++
			}
			if d.left == 0 || !e.alive() || e.leaked || e.offMap {
				delete(r.dots, e)
			} else {
				r.dots[e] = d
			}
		}
	}
}
