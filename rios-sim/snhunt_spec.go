package main

import (
	"fmt"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	snhuntCharID    = "char_4211_snhunt"
	snhuntSourceKey = "snhunt_4211_source"
	snhuntBadge     = "uniequip_001_snhunt"
	snhuntModule    = "uniequip_002_snhunt"
)

type snhuntHandler struct{}

func init() {
	core.RegisterImplementedOperator(snhuntCharID, "雪猎")
	registerOperatorHandler(snhuntHandler{})
}

func (snhuntHandler) CharID() string { return snhuntCharID }

var snhuntClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{snhuntModule: true, snhuntBadge: true},
	TraitKeys:      map[string]bool{"value": true, "atk_scale": true, "extra_add": true},
	TalentKeys:     map[string]bool{"atk_scale": true, "cold": true},
	SkillKeys:      map[int]map[string]bool{1: {"atk_scale": true}, 2: {"atk_scale_1": true, "atk_scale_2": true, "ct": true}},
}

func (snhuntHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err = snhuntDecode(s); err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, snhuntSourceKey, s)
}

func (snhuntHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {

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
func snhuntGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, snhuntClaim)
	if _, err := snhuntDecode(s); err != nil {
		g = append(g, mechanisms.Gap{ID: "snhunt.invalid_source", CharID: snhuntCharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return g
}

func (snhuntHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, snhuntSourceKey)
	return snhuntGaps(s, out.Name, row.PlanIdx), true
}

func (snhuntHandler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, snhuntSourceKey)
	return snhuntGaps(s, o.Name, i)
}

func (h snhuntHandler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (snhuntHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, snhuntSourceKey)
	r, err := snhuntDecode(s)
	if err == nil {
		r.auto = o.autoSkill
		setOperatorState(o, r)
	}
	return err
}

func (snhuntHandler) OnExit(o *operator, _ float64, _ *Verdict) { setOperatorState(o, nil) }

func (r *snhuntRuntime) hit(o *operator, e *enemy, raw, t float64, v *Verdict) {
	dmg := resolveDamage(raw, "PHYSICAL", 1, e.def(), e.res(), 0)
	dealt := e.takeTyped(dmg, "PHYSICAL", o, false)
	v.DamageDealt += dealt
	v.Events = append(v.Events, Event{T: t, Who: o.spec.Name, Kind: "damage", Damage: &DamageEventDetail{Target: e.spec.Name, TargetIndex: e.index, DamageType: "PHYSICAL", Raw: raw, Resolved: dmg, Dealt: dealt, HPAfter: e.hp}})
}

// Hunter loading is an action with the unmodified character baseAttackTime.
const snhuntReloadInterval = 1.6

type snhuntRuntime struct {
	slot, ammo, capacity, extra           int
	trait, burst, cold, scale, stationary float64
	auto, loading                         bool
}

func snhuntDecode(s *PluginSourceSpec) (*snhuntRuntime, error) {
	bad := fmt.Errorf("invalid Snow Hunter source")
	if s == nil || !s.ConsumerImplemented || s.CharID != snhuntCharID || s.Elite < 0 || s.Elite > 2 || s.Slot < 1 || s.Slot > min(2, s.Elite+1) || s.OperatorSkill == nil || s.SkillID != fmt.Sprintf("skchr_snhunt_%d", s.Slot) || s.OperatorSkill.ID != s.SkillID || s.OperatorSkill.Level != s.SkillLevel || len(s.Talents) != min(1, s.Elite) {
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r := &snhuntRuntime{slot: s.Slot, capacity: 4 + 2*s.Elite, trait: b["atk_scale"]}
	if len(b) != 2 || b["value"] != float64(r.capacity) || r.trait != 1.2 {
		return nil, bad
	}
	r.ammo = r.capacity
	switch s.ModuleID {
	case "", snhuntBadge:
		if s.Module != nil || s.ModuleLevel != 0 || len(s.ModuleTraitOverride)+len(s.ModuleTalentOverrides) != 0 {
			return nil, bad
		}
	case snhuntModule:
		if s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 || s.Module == nil || s.Module.ID != s.ModuleID || s.Module.Level != s.ModuleLevel || len(s.ModuleTalentOverrides) != min(1, s.ModuleLevel-1) {
			return nil, bad
		}
		m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		if len(m) != 3 || m["value"] != b["value"] || m["atk_scale"] != r.trait || m["extra_add"] != 1 {
			return nil, bad
		}
		r.extra = int(m["extra_add"])
	default:
		return nil, bad
	}
	if s.Elite > 0 {
		for _, raw := range append([][]byte{s.Talents[0].Raw}, snhuntTalentOverride(s)...) {
			m, _, _ := extractRawBlackboardMap(raw)
			if len(m) != 2 || m["atk_scale"] <= 0 || m["cold"] <= 0 {
				return nil, bad
			}
			r.burst, r.cold = m["atk_scale"], m["cold"]
		}
	}
	b, _, _ = extractRawBlackboardMap(s.OperatorSkill.Raw)
	if r.slot == 1 {
		r.scale = b["atk_scale"]
		if len(b) != 1 || r.scale <= 0 {
			return nil, bad
		}
	} else {
		r.scale, r.stationary = b["atk_scale_1"], b["atk_scale_2"]
		if len(b) != 3 || r.scale <= 0 || r.stationary <= r.scale || (b["ct"] != 1 && b["ct"] != 2) {
			return nil, bad
		}
	}
	return r, nil
}
func snhuntTalentOverride(s *PluginSourceSpec) [][]byte {
	if len(s.ModuleTalentOverrides) > 0 {
		return [][]byte{s.ModuleTalentOverrides[0]}
	}
	return nil
}

// Keep S1 charged until an actual shot. S2 requires a selectable target.
func snhuntPrepare(o *operator, es []*enemy, t float64) {
	r, ok := getOperatorState[snhuntRuntime](o)
	if !ok || !o.alive() {
		return
	}
	o.autoSkill = false
	if r.slot == 1 || len(pickTargets(o, es, 1, t)) == 0 {
		o.skillReq = false
	} else {
		o.autoSkill = r.auto
	}
}
func snhuntReloading(o *operator) bool {
	r, ok := getOperatorState[snhuntRuntime](o)
	return ok && r.loading
}
func (r *snhuntRuntime) talent(o *operator, e *enemy, atk, t float64, v *Verdict) {
	if r.burst > 0 {
		e.applyCold(r.cold, true)
		r.hit(o, e, atk*r.burst, t, v)
	}
}
func (snhuntHandler) OnSkillActivate(o *operator, t float64, _ bool, v *Verdict) {
	r, ok := getOperatorState[snhuntRuntime](o)
	if !ok || r.slot != 2 {
		return
	}
	targets := pickTargets(o, *o.sim.enemies, 1, t)
	if len(targets) == 0 {
		return
	}
	e := targets[0]
	atk := o.atk()
	r.talent(o, e, atk, t, v)
	scale := r.scale
	if e.blockedBy != nil || e.attackPause > 0 || e.isSleepingOrNightmare() || blocksMove(e.abnormalFlags()) || e.legIndex >= len(e.spec.Legs) || e.spec.Legs[e.legIndex].Kind != "walk" || o.sim.EnemyMoveSpeed(e.index) <= 0 {
		scale = r.stationary
	}
	for i := 0; i < 2 && e.alive(); i++ {
		r.hit(o, e, atk*scale, t, v)
	}
}
func (snhuntHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, atk, t float64, v *Verdict) bool {
	r, ok := getOperatorState[snhuntRuntime](o)
	if !ok {
		return false
	}
	r.loading = false
	targets := pickTargets(o, es, 1, t)
	if r.ammo == 0 || len(targets) == 0 {
		if r.ammo == r.capacity {
			return false
		}
		if r.ammo == 0 {
			r.ammo += r.extra
		}
		r.ammo++
		r.loading = true
		v.Events = append(v.Events, Event{T: t, Kind: "reload", Who: o.spec.Name})
		return true
	}
	r.ammo--
	e := targets[0]
	scale := r.trait
	if sk := o.spec.Skill; r.slot == 1 && sk != nil && o.spClock.ReadyNumeric(o.sp, sk.SPCost) {
		o.sp = o.spClock.SpendNumeric(o.sp, sk.SPCost)
		o.spCharges++
		v.Events = append(v.Events, Event{T: t, Kind: "skill", Who: o.spec.Name})
		r.talent(o, e, atk, t, v)
		scale *= r.scale
	} else {
		spOnAttack(o)
	}
	if e.alive() {
		r.hit(o, e, atk*scale, t, v)
	}
	return true
}
