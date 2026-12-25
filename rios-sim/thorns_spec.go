package main

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	thornsID    = "char_293_thorns"
	thornsKey   = "thorns_293_source"
	thornsX     = "uniequip_002_thorns"
	thornsDelta = "uniequip_003_thorns"
)

type thornsHandler struct{}

func init() {
	core.RegisterImplementedOperator(thornsID, "棘刺")
	registerOperatorHandler(thornsHandler{})
}

func (thornsHandler) CharID() string { return thornsID }

func (thornsHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, thornsKey, s)
}

func thornsGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	gaps := pluginAuditGaps(s, name, i, true, thornsClaim)
	if _, err := thornsDecode(s); err != nil && s != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "thorns.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (thornsHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, thornsKey)
	return thornsGaps(s, out.Name, row.PlanIdx), true
}

func (thornsHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, thornsKey)
	return thornsGaps(s, op.Name, i)
}

func (h thornsHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

func (thornsHandler) OnDeploy(o *operator, _ *Spec, t float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, thornsKey)
	if err != nil {
		return err
	}
	r, err := thornsDecode(s)
	if err != nil {
		return err
	}
	r.idleSince = t
	r.first = o.spec.Active
	setOperatorState(o, r)
	return nil
}

var thornsClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{thornsX: true, thornsDelta: true},
	TraitKeys:      map[string]bool{"atk_scale": true, "atk_scale_m": true, "ep_damage_ratio": true},
	TalentKeys:     map[string]bool{"damage[normal]": true, "damage[ranged]": true, "duration": true, "delay": true, "hp_recovery_per_sec_by_max_hp_ratio": true, "max_cnt": true, "ep_damage_ratio": true, "ep_break_multi": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk": true},
		2: {"atk": true, "def": true, "cooldown": true, "max_target": true},
		3: {"atk": true, "attack_speed": true, "thorns_s_3[b].atk": true, "thorns_s_3[b].attack_speed": true, "thorns_s_3[b].duration": true},
	},
}

type thornsRuntime struct {
	slot, limit, targets, uses                                      int
	normal, ranged, duration, delay, regen, idleSince               float64
	scale, arts, ep, burst, cooldown, ready, secondAtk, secondSpeed float64
	first                                                           *Profile
}

func thornsDecode(s *PluginSourceSpec) (*thornsRuntime, error) {
	if s == nil || s.CharID != thornsID || !s.ConsumerImplemented || s.OperatorSkill == nil || thornsClaim.SkillKeys[s.Slot] == nil {
		return nil, fmt.Errorf("invalid Thorns source")
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	for _, k := range slices.Sorted(maps.Keys(thornsClaim.SkillKeys[s.Slot])) {
		if k == "thorns_s_3[b].duration" {
			if b[k] != -1 {
				return nil, fmt.Errorf("invalid permanent duration")
			}
		} else if b[k] <= 0 {
			return nil, fmt.Errorf("missing skill key %s", k)
		}
	}
	if s.Slot > 1 && (s.SkillRangeID == "" || len(s.SkillRangeAbsCells) == 0) {
		return nil, fmt.Errorf("missing skill range")
	}
	trait, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r := &thornsRuntime{slot: s.Slot, scale: trait["atk_scale"], limit: 1, cooldown: b["cooldown"], targets: int(b["max_target"]), secondAtk: b["thorns_s_3[b].atk"], secondSpeed: b["thorns_s_3[b].attack_speed"]}
	if s.Slot == 2 && (r.targets <= 0 || float64(r.targets) != b["max_target"]) {
		return nil, fmt.Errorf("invalid spike target count")
	}
	if r.scale <= 0 || len(trait) != 1 {
		return nil, fmt.Errorf("invalid Lord trait")
	}
	setPoison := func(bb map[string]float64) bool {
		r.normal, r.ranged, r.duration = bb["damage[normal]"], bb["damage[ranged]"], bb["duration"]
		return r.normal > 0 && r.ranged > 0 && r.duration > 0
	}
	for _, tal := range s.Talents {
		bb, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			if !setPoison(bb) || len(bb) != 3 {
				return nil, fmt.Errorf("invalid poison")
			}
		case 1:
			r.delay, r.regen = bb["delay"], bb["hp_recovery_per_sec_by_max_hp_ratio"]
			if len(bb) != 2 {
				return nil, fmt.Errorf("invalid regeneration")
			}
		default:
			return nil, fmt.Errorf("unknown talent")
		}
	}
	if s.Elite >= 1 && r.normal <= 0 || s.Elite >= 2 && (r.delay <= 0 || r.regen <= 0) {
		return nil, fmt.Errorf("missing Thorns talent")
	}
	m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
	expected := 0
	switch s.ModuleID {
	case "":
		if len(m) > 0 {
			return nil, fmt.Errorf("unexpected module trait")
		}
	case thornsX:
		r.arts = m["atk_scale_m"]
		if r.arts <= 0 || m["atk_scale"] != r.scale || len(m) != 2 {
			return nil, fmt.Errorf("invalid X trait")
		}
	case thornsDelta:
		r.ep = m["ep_damage_ratio"]
		if r.ep <= 0 || len(m) != 1 {
			return nil, fmt.Errorf("invalid Delta trait")
		}
		expected++
	default:
		return nil, fmt.Errorf("unknown Thorns module")
	}
	if s.ModuleID != "" {
		if s.Module == nil || s.ModuleLevel < 1 || s.ModuleLevel > 3 {
			return nil, fmt.Errorf("invalid module level")
		}
		if s.ModuleLevel >= 2 {
			expected++
		}
	}
	if len(s.ModuleTalentOverrides) != expected {
		return nil, fmt.Errorf("missing module evidence")
	}
	hidden := false
	for _, raw := range s.ModuleTalentOverrides {
		bb, _, _ := extractRawBlackboardMap(raw)
		if r.ep > 0 && len(bb) == 1 && bb["ep_damage_ratio"] == r.ep && !hidden {
			hidden = true
			continue
		}
		if len(bb) != 4 || !setPoison(bb) {
			return nil, fmt.Errorf("invalid module poison")
		}
		if r.ep > 0 {
			r.burst = bb["ep_break_multi"]
		} else {
			r.limit = int(bb["max_cnt"])
			if float64(r.limit) != bb["max_cnt"] {
				return nil, fmt.Errorf("invalid poison stack count")
			}
		}
	}
	if r.ep > 0 && !hidden {
		return nil, fmt.Errorf("missing Delta damage ratio")
	}
	if s.ModuleLevel >= 2 && (r.ep > 0 && r.burst <= 0 || r.arts > 0 && r.limit <= 1) {
		return nil, fmt.Errorf("missing module upgrade")
	}
	return r, nil
}

func (thornsHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, _ *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, thornsKey)
	if err != nil {
		return err
	}
	if s != nil && s.Slot > 1 {
		a.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
	}
	return nil
}

func (thornsHandler) OnSkillActivate(o *operator, t float64, _ bool, _ *Verdict) {
	r, ok := getOperatorState[thornsRuntime](o)
	if !ok {
		return
	}
	r.ready = t
	r.uses++
	if r.slot == 3 && r.uses >= 2 {
		a := *r.first
		a.ATK = o.spec.ATK * (1 + r.secondAtk)
		timing := *o.spec.AttackTiming
		timing.ASPD += r.secondSpeed
		a.AttackTiming = &timing
		a.Interval = timingInterval(&timing, 0)
		o.spec.Active = &a
		o.skillTimer = math.Inf(1)
	}
}

func (thornsHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if r, ok := getOperatorState[thornsRuntime](o); ok {
		if o.skillActive {
			deactivate(o)
		}
		o.spec.Active = r.first
		setOperatorState(o, nil)
	}
}

// An attempted normal attack interrupts regeneration even if the target dodges.
func thornsSwingScale(o *operator, t, scale float64) float64 {
	if r, ok := getOperatorState[thornsRuntime](o); ok {
		r.idleSince = t
		if o.skillActive && r.slot == 3 {
			return 1
		}
	}
	return scale
}

func (thornsHandler) Tick(ops []*operator, _ []*enemy, dt, t float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if r, ok := getOperatorState[thornsRuntime](o); ok && o.alive() && r.regen > 0 && t+1e-9 >= r.idleSince+r.delay {
			o.hp = math.Min(o.maxHP(), o.hp+dt*r.regen*o.maxHP())
		}
	}
}

func (thornsHandler) PerformAttack(o *operator, _ []*operator, _ []*enemy, _, _ float64, _ *Verdict) bool {
	r, ok := getOperatorState[thornsRuntime](o)
	return ok && o.skillActive && r.slot == 2
}

// PRTS 棘刺 / 护身尖刺: the counter always incurs the Lord reduction,
// including against blocked targets. It is not an active attack for T2.
func (thornsHandler) OnEnemyAttackSegment(o *operator, _ *enemy, _ string, dmg float64, _ []*operator, enemies []*enemy, t float64, v *Verdict) (float64, bool) {
	r, ok := getOperatorState[thornsRuntime](o)
	if !ok || !o.skillActive || r.slot != 2 || dmg <= 0 || t+1e-9 < r.ready {
		return dmg, false
	}
	r.ready = t + r.cooldown
	for _, e := range pickTargets(o, enemies, r.targets, t) {
		hit := resolveDamage(o.atk(), "PHYSICAL", r.scale, e.def(), e.res(), e.dodgeVs("PHYSICAL"))
		dealt := thornsDamage(o, e, hit, "PHYSICAL", v)
		if dealt > 0 {
			r.hit(o, e, dealt, t, r.scale, true, v)
		}
	}
	return dmg, false
}

func thornsDamage(o *operator, e *enemy, dmg float64, kind string, v *Verdict) float64 {
	dealt := e.takeTyped(dmg, kind, o, false)
	if v != nil {
		v.DamageDealt += dealt
	}
	return dealt
}

func (thornsHandler) OnHitEnemy(o *operator, e *enemy, dealt, t float64, _ []*enemy, v *Verdict) {
	if r, ok := getOperatorState[thornsRuntime](o); ok {
		scale := o.rangedScaleFor(e)
		if o.skillActive && r.slot == 3 {
			scale = 1
		}
		r.hit(o, e, dealt, t, scale, false, v)
	}
}

type thornsPoison struct {
	owner                         *operator
	stacks                        int
	magic, element, ep, last, end float64
}

func (r *thornsRuntime) hit(o *operator, e *enemy, dealt, t, scale float64, counter bool, v *Verdict) {
	if r.arts > 0 && e.alive() {
		magic := resolveDamage(o.atk()*scale, "MAGIC", r.arts, e.def(), e.res(), e.dodgeVs("MAGIC"))
		thornsDamage(o, e, applyEnemyMagicFragile(e, "MAGIC", magic+e.logosMagicFlat()), "MAGIC", v)
	}
	if r.ep > 0 {
		e.applyElementDamage(elemSanity, dealt*r.ep, o, t)
	}
	// Delta's replacement talent only poisons on normal attacks.
	if !e.alive() || r.duration == 0 || counter && r.burst > 0 {
		return
	}
	p := e.thornsPoison
	if p == nil || p.owner != o || p.end <= t {
		base := r.normal
		if e.spec.ApplyWay == "RANGED" || e.spec.AttackRange > 0 {
			base = r.ranged
		}
		magic := resolveDamage(base, "MAGIC", 1, 0, e.res(), 0)
		p = &thornsPoison{owner: o, last: t, magic: applyEnemyMagicFragile(e, "MAGIC", magic+e.logosMagicFlat()), element: resolveElementDamage(base*r.burst, e.spec.EpResistance), ep: r.ep}
		e.thornsPoison = p
	}
	if p.stacks < r.limit {
		p.stacks++
	}
	p.end = t + r.duration
}

// Snapshot the first layer. The enemy owns the duration even after retreat.
func (p *thornsPoison) tick(e *enemy, t float64, v *Verdict) {
	dt := math.Min(t, p.end) - p.last
	if dt > 0 && e.alive() && !e.leaked && !e.offMap {
		kind, rate := "MAGIC", p.magic
		if p.element > 0 && e.elemBursts[elemSanity].active {
			kind, rate = "ELEMENT", p.element
		}
		dealt := thornsDamage(p.owner, e, rate*dt*float64(p.stacks), kind, v)
		if p.ep > 0 {
			e.applyElementDamage(elemSanity, dealt*p.ep, p.owner, t)
		}
	}
	p.last = t
	if t+1e-9 >= p.end || !e.alive() {
		e.thornsPoison = nil
	}
}
