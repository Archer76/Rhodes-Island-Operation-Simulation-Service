package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	flwr2CharID    = "char_1022_flwr2"
	flwr2SourceKey = "flwr2_1022_source"
	flwr2Badge     = "uniequip_001_flwr2"
	flwr2Module    = "uniequip_002_flwr2"
)

type flwr2Handler struct{}

func init() {
	core.RegisterImplementedOperator(flwr2CharID, "撷英调香师")
	registerOperatorHandler(flwr2Handler{})
}

func (flwr2Handler) CharID() string { return flwr2CharID }

var flwr2Claim = PluginClaimSpec{
	AllowedModules: map[string]bool{flwr2Module: true, flwr2Badge: true},
	TraitKeys:      map[string]bool{"heal_scale": true, "attack@max_target": true, "attack@max_target_heal": true},
	TalentKeys:     map[string]bool{"damage_resistance": true, "max_target_heal": true},
	SkillKeys: map[int]map[string]bool{
		1: {"cnt": true, "def": true, "duration": true, "heal_scale": true},
		2: {"attack@atk": true, "attack@buff_duration": true, "attack@hp_ratio": true, "attack_speed": true, "talent_scale": true},
	},
}

type flwr2Runtime struct {
	slot, targets, heals        int
	scale, protect, talentScale float64
	buff                        flwr2Buff
}
type flwr2Buff struct{ remaining, atk, def, drain float64 }

func flwr2Decode(s *PluginSourceSpec) (*flwr2Runtime, error) {
	bad := fmt.Errorf("invalid Flwr2 trait, talents, skill or module")
	if s == nil || !s.ConsumerImplemented || s.CharID != flwr2CharID || s.Elite < 0 || s.Elite > 2 ||
		s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > min(2, s.Elite+1) || s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.OperatorSkill == nil || s.SkillID != fmt.Sprintf("skchr_flwr2_%d", s.Slot) ||
		s.OperatorSkill.Level != s.SkillLevel || s.OperatorSkill.ID != s.SkillID || len(s.Talents) != min(s.Elite, 1) {
		return nil, bad
	}

	trait, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r := &flwr2Runtime{slot: s.Slot, targets: 1, heals: 1, scale: trait["heal_scale"]}
	if len(trait) != 1 || r.scale != .75 {
		return nil, bad
	}
	for _, tal := range s.Talents {
		m, _, _ := extractRawBlackboardMap(tal.Raw)
		r.protect = m["damage_resistance"]
		if tal.Group != 0 || len(m) != 1 || r.protect <= 0 || r.protect >= 1 {
			return nil, bad
		}
	}
	switch s.ModuleID {
	case "", flwr2Badge:
		if s.ModuleLevel != 0 || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || s.Module != nil {
			return nil, bad
		}
	case flwr2Module:
		if s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 ||
			s.Module == nil || s.Module.ID != flwr2Module || s.Module.Level != s.ModuleLevel ||
			len(s.ModuleTalentOverrides) != min(2, s.ModuleLevel) {
			return nil, bad
		}
		m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		if len(m) != 3 || m["attack@max_target"] != 2 || m["attack@max_target_heal"] != 2 || m["heal_scale"] != r.scale {
			return nil, bad
		}
		r.targets = int(m["attack@max_target"])
		for _, raw := range s.ModuleTalentOverrides {
			b, _, _ := extractRawBlackboardMap(raw)
			if len(b) != 1 {
				return nil, bad
			}
			switch {
			case b["max_target_heal"] == m["attack@max_target_heal"]:
				r.heals = int(b["max_target_heal"])
			case s.ModuleLevel > 1 && b["damage_resistance"] > r.protect && b["damage_resistance"] < 1:
				r.protect = b["damage_resistance"]
			default:
				return nil, bad
			}
		}
		want := []float64{0, 0, .18, .20}[s.ModuleLevel]
		if s.Potential >= 5 {
			want += .02
		}
		if r.heals != 2 || s.ModuleLevel > 1 && math.Abs(want-r.protect) > 1e-6 {
			return nil, bad
		}
	default:
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	if s.Slot == 1 {
		r.scale = b["heal_scale"]
		r.buff = flwr2Buff{def: b["def"], remaining: b["duration"]}
		if len(b) != 4 || r.scale <= 0 || r.buff.def <= 0 || r.buff.remaining != 10 || (b["cnt"] != 1 && b["cnt"] != 2) {
			return nil, bad
		}
	} else {
		r.talentScale = b["talent_scale"]
		r.buff = flwr2Buff{atk: b["attack@atk"], remaining: b["attack@buff_duration"], drain: b["attack@hp_ratio"]}
		if len(b) != 5 || r.talentScale <= 1 || r.buff.atk <= 0 || r.buff.remaining != 3 || r.buff.drain != .01 || b["attack_speed"] <= 0 {
			return nil, bad
		}
	}
	return r, nil
}

func (flwr2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err = flwr2Decode(s); err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, flwr2SourceKey, s)
}

func (flwr2Handler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, row DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {

	if sk != nil && row.Skill == 1 {
		s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, flwr2SourceKey)
		b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
		sk.AutoTrigger = false
		sk.MaxCharge = int(b["cnt"])
		sk.Infinite = false
		sk.Duration = 0
	}
	// The generic passive path never expires. Use the zero-SP timed path
	// for this deploy-triggered skill, once per deployment.
	if sk != nil && row.Skill == 2 {
		sk.Passive = false
		sk.AutoTrigger = true
		sk.OncePerBattle = true
		sk.Infinite = false
	}
	if a != nil {
		a.ATK = out.ATK
		if row.Skill == 2 && a.AttackTiming != nil {
			a.Interval = timingInterval(a.AttackTiming, 0)
		}
	}
	return nil
}

func flwr2Gaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, flwr2Claim)
	if _, err := flwr2Decode(s); err != nil {
		g = append(g, mechanisms.Gap{ID: "flwr2.invalid_source", CharID: flwr2CharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return g
}

func (flwr2Handler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, flwr2SourceKey)
	return flwr2Gaps(s, out.Name, row.PlanIdx), true
}

func (flwr2Handler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, flwr2SourceKey)
	return flwr2Gaps(s, o.Name, i)
}

func (h flwr2Handler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (flwr2Handler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, flwr2SourceKey)
	r, err := flwr2Decode(s)
	if err == nil {
		setOperatorState(o, r)
		if o.sim != nil {
			o.sim.hasFlwr2 = true
		}
	}
	return err
}

func (flwr2Handler) OnExit(o *operator, _ float64, _ *Verdict) { setOperatorState(o, nil) }

func (flwr2Handler) MaxTarget(o *operator) (int, bool) {
	r, ok := getOperatorState[flwr2Runtime](o)
	if !ok {
		return 0, false
	}
	return r.targets, true
}

func flwr2Protection(o *operator) float64 {
	if o.sim == nil || o.sim.ops == nil {
		return 0
	}
	best := 0.
	for _, p := range *o.sim.ops {
		if p == nil || p == o || p.spec.CharID != flwr2CharID || !p.alive() {
			continue
		}
		r, ok := getOperatorState[flwr2Runtime](p)
		if !ok || o.hp*p.maxHP() > p.hp*o.maxHP() || !inCells(p.targetRange(), [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))}) {
			continue
		}
		x := r.protect
		if p.skillActive && r.slot == 2 {
			x *= r.talentScale
		}
		best = max(best, x)
	}
	return best
}

func (flwr2Handler) OnSkillActivate(o *operator, t float64, _ bool, v *Verdict) {
	if r, ok := getOperatorState[flwr2Runtime](o); ok && r.slot == 1 && o.sim != nil && o.sim.ops != nil {
		r.heal(o, pickHeals(o, *o.sim.ops, r.heals), t, v)
	}
}

func (r *flwr2Runtime) heal(o *operator, targets []*operator, t float64, v *Verdict) {
	amount := o.atk() * r.scale
	for _, a := range targets {
		got := a.heal(amount)
		if a.flwr2Buff == nil {
			a.flwr2Buff = &flwr2Buff{}
		}
		*a.flwr2Buff = r.buff
		if v != nil {
			v.Events = append(v.Events, Event{T: t, Kind: "flwr2_heal", Who: a.spec.Name, Heal: &HealEventDetail{Want: amount, Got: got, HPAfter: a.hp, MaxHP: a.maxHP()}})
		}
	}
}

func flwr2HealAttack(o *operator, ops []*operator, t float64, v *Verdict) bool {
	r, ok := getOperatorState[flwr2Runtime](o)
	if !ok || r.slot != 2 {
		return false
	}
	targets := pickHeals(o, ops, r.heals)
	if len(targets) > 0 {
		r.heal(o, targets, t, v)
		o.attackTimer = 0
		o.attackClock.Reset()
		o.actedThisFrame = true
	}
	return true
}

func (b *flwr2Buff) tick(o *operator, dt float64) {
	if b.drain > 0 && o.alive() {
		o.hp = max(0, o.hp-o.maxHP()*b.drain*min(dt, b.remaining))
	}
	b.remaining -= dt
	if b.remaining <= 1e-9 {
		o.flwr2Buff = nil
	}
}

// S1 stores charges until a wounded target is available.
func flwr2Prepare(o *operator, ops []*operator) {
	if r, ok := getOperatorState[flwr2Runtime](o); ok && r.slot == 1 && o.alive() {
		o.autoSkill = false
		o.skillReq = len(pickHeals(o, ops, 1)) > 0
	}
}
