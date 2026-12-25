package main

import (
	"fmt"
	"math"
	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	svrashID  = "char_172_svrash"
	svrashKey = "svrash_172_source"
	svrashX   = "uniequip_002_svrash"
)

type svrashHandler struct{}

func init() {
	core.RegisterImplementedOperator(svrashID, "银灰")
	registerOperatorHandler(svrashHandler{})
}

func (svrashHandler) CharID() string { return svrashID }

var svrashClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{svrashX: true},
	TraitKeys:      map[string]bool{"atk_scale": true, "atk_scale_m": true},
	TalentKeys:     map[string]bool{"atk": true, "respawn_time": true, "atk_scale": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true},
		2: {"def": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
		3: {"def": true, "atk": true, "attack@max_target": true},
	},
}

func (svrashHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	// Leader is additive with skill ATK. Remove any generic panel fold first.
	out.ATK = 0
	for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
		v, _ := toFloat(part["atk"])
		out.ATK += v
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, svrashKey, s)
}

func svrashGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	gaps := pluginAuditGaps(s, name, i, true, svrashClaim)
	if _, err := svrashDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "svrash.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (svrashHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, svrashKey)
	return svrashGaps(s, out.Name, row.PlanIdx), true
}

func (svrashHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, svrashKey)
	return svrashGaps(s, op.Name, i)
}

func (h svrashHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

func (svrashHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, svrashKey)
	if err != nil {
		return err
	}
	if s == nil || s.OperatorSkill == nil {
		return fmt.Errorf("missing SilverAsh skill")
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	a.DamageType = "PHYSICAL"
	a.ATK = out.ATK
	switch s.Slot {
	case 1:
		sk.Infinite = true
		a.AtkScale = b["atk_scale"]
	case 2, 3:
		a.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
		a.DEF = out.DEF * (1 + b["def"])
		a.ATK = out.ATK * (1 + b["atk"])
		sk.Infinite = s.Slot == 2
		if s.Slot == 3 {
			a.MaxTarget = int(b["attack@max_target"])
		}
	}
	return nil
}

type svrashRuntime struct {
	slot                                             int
	eyes                                             bool
	atk, respawn, nearby, elite, ranged, arts, regen float64
	revealed                                         []*enemy
}

func svrashDecode(s *PluginSourceSpec) (*svrashRuntime, error) {
	if s == nil || s.CharID != svrashID || !s.ConsumerImplemented || s.OperatorSkill == nil || svrashClaim.SkillKeys[s.Slot] == nil || s.OperatorSkill.ID != fmt.Sprintf("skchr_svrash_%d", s.Slot) {
		return nil, fmt.Errorf("invalid SilverAsh source")
	}
	r := &svrashRuntime{slot: s.Slot}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	r.regen = b["hp_recovery_per_sec_by_max_hp_ratio"]
	if len(b) != len(svrashClaim.SkillKeys[s.Slot]) ||
		(s.Slot == 1 && b["atk_scale"] <= 0) ||
		(s.Slot > 1 && (s.SkillRangeID == "" || len(s.SkillRangeAbsCells) == 0)) ||
		(s.Slot == 2 && (r.regen <= 0 || b["def"] <= 0)) ||
		(s.Slot == 3 && (b["def"] >= 0 || b["atk"] <= 0 || b["attack@max_target"] <= 0)) {
		return nil, fmt.Errorf("invalid SilverAsh skill or range")
	}
	trait, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r.ranged = trait["atk_scale"]
	if len(trait) != 1 || r.ranged <= 0 {
		return nil, fmt.Errorf("missing Lord trait")
	}
	for _, tal := range s.Talents {
		t, _, _ := extractRawBlackboardMap(tal.Raw)
		switch {
		case tal.Group == 0 && len(t) == 2:
			r.atk, r.respawn = t["atk"], t["respawn_time"]
		case tal.Group == 1 && len(t) == 0:
			r.eyes = true
		default:
			return nil, fmt.Errorf("unknown SilverAsh talent")
		}
	}
	if (s.Elite >= 1 && (r.atk <= 0 || r.respawn >= 0)) || r.eyes != (s.Elite == 2) {
		return nil, fmt.Errorf("missing SilverAsh talent")
	}
	if s.ModuleID == "" && (len(s.ModuleTraitOverride) > 0 || len(s.ModuleTalentOverrides) > 0) {
		return nil, fmt.Errorf("unexpected SilverAsh module data")
	}
	if s.ModuleID != "" {
		m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		r.arts = m["atk_scale_m"]
		if s.ModuleID != svrashX || s.ModuleLevel < 1 || s.ModuleLevel > 3 || len(m) != 2 || m["atk_scale"] != r.ranged || r.arts <= 0 {
			return nil, fmt.Errorf("invalid Lord module")
		}
		upgraded := false
		for _, raw := range s.ModuleTalentOverrides {
			t, _, _ := extractRawBlackboardMap(raw)
			switch {
			case !upgraded && len(t) == 2 && t["atk"] > 0 && t["respawn_time"] < 0:
				r.atk, r.respawn = t["atk"], t["respawn_time"]
				upgraded = true
			case r.elite == 0 && len(t) == 1 && t["atk_scale"] > 1:
				r.elite = t["atk_scale"]
			case r.nearby == 0 && len(t) == 1 && t["respawn_time"] < 0:
				r.nearby = t["respawn_time"]
			default:
				return nil, fmt.Errorf("unknown Leader override")
			}
		}
		if upgraded != (s.ModuleLevel >= 2) ||
			(r.elite > 0) != (s.ModuleLevel >= 2) ||
			(r.nearby < 0) != (s.ModuleLevel == 3) {
			return nil, fmt.Errorf("missing Leader override")
		}
	}
	return r, nil
}

func (svrashHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, svrashKey)
	if err != nil {
		return err
	}
	r, err := svrashDecode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (svrashHandler) ModifyATK(o *operator, atk float64) float64 {
	if r, ok := getOperatorState[svrashRuntime](o); ok {
		return atk + o.spec.ATK*r.atk
	}
	return atk
}

func svrashScale(o *operator, e *enemy, scale float64) float64 {
	if r, ok := getOperatorState[svrashRuntime](o); ok {
		if o.skillActive && r.slot == 3 {
			scale = 1
		}
		if r.elite > 0 && isEliteOrBoss(e) {
			scale *= r.elite
		}
	}
	return scale
}

func svrashArts(o *operator, e *enemy, power, res float64) {
	if r, ok := getOperatorState[svrashRuntime](o); ok && r.arts > 0 {
		dmg := resolveDamage(power, "MAGIC", r.arts, 0, res, e.dodgeVs("MAGIC"))
		e.takeTyped(applyEnemyMagicFragile(e, "MAGIC", dmg+e.logosMagicFlat()), "MAGIC", o, false)
	}
}

func svrashFinishStrike(o *operator) {
	if r, ok := getOperatorState[svrashRuntime](o); ok && r.slot == 1 {
		deactivate(o)
	}
}

// Use the timed channel for a single selection pass. Never cancel a longer
// reveal or overwrite the independent permanent anti-stealth flag.
func (r *svrashRuntime) clearEyes() {
	for _, e := range r.revealed {
		if e.antiStealthTimer == math.SmallestNonzeroFloat64 {
			e.antiStealthTimer = 0
		}
	}
	r.revealed = r.revealed[:0]
}

func (svrashHandler) Tick(ops []*operator, enemies []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != svrashID {
			continue
		}
		r, ok := getOperatorState[svrashRuntime](o)
		if !ok {
			continue
		}
		r.clearEyes()
		if !o.alive() {
			continue
		}
		if r.eyes {
			for _, e := range inRangeOf(o, enemies) {
				if e.antiStealthTimer == 0 {
					e.antiStealthTimer = math.SmallestNonzeroFloat64
					r.revealed = append(r.revealed, e)
				}
			}
		}
		if o.skillActive && r.slot == 2 {
			o.hp = math.Min(o.maxHP(), o.hp+o.maxHP()*r.regen*dt)
		}
	}
}

func (svrashHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if r, ok := getOperatorState[svrashRuntime](o); ok {
		r.clearEyes()
		if o.skillActive {
			deactivate(o)
		}
		setOperatorState(o, nil)
	}
}

// Leader is a squad effect. Only the X3 card modifier needs a field owner.
type svrashLeader struct {
	respawn, nearby float64
	cards           map[string]*operator
}

func svrashSquad(spec *Spec) *svrashLeader {
	for i := range spec.Operators {
		op := &spec.Operators[i]
		if op.CharID != svrashID {
			continue
		}
		s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](*op, svrashKey)
		if r, err := svrashDecode(s); err == nil && r.respawn < 0 {
			return &svrashLeader{r.respawn, r.nearby, map[string]*operator{}}
		}
	}
	return nil
}

// X3 grants the card once on selection. Moving out of the eight adjacent
// tiles does not revoke it. Deployment consumes the card.
func (l *svrashLeader) markCards(ops []*operator) {
	for _, owner := range ops {
		if owner.spec.CharID != svrashID || !owner.alive() {
			continue
		}
		for _, o := range ops {
			if !o.alive() || o.isSummon {
				continue
			}
			if math.Abs(owner.cell[0]-o.cell[0]) <= 1 && math.Abs(owner.cell[1]-o.cell[1]) <= 1 {
				l.cards[o.spec.CharID] = owner
			}
		}
		return
	}
}

func (l *svrashLeader) cooldown(id string, base float64) float64 {
	rd := math.RoundToEven(base * (1 + l.respawn))
	if owner := l.cards[id]; owner != nil && (id == svrashID || owner.alive()) {
		rd *= 1 + l.nearby
	}
	return rd
}
