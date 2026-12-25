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
	f12yinX   = "uniequip_003_f12yin"
	f12yinID  = "char_264_f12yin"
	f12yinKey = "f12yin_264_source"
	f12yinY   = "uniequip_002_f12yin"
)

type f12yinHandler struct{}

func init() {
	core.RegisterImplementedOperator(f12yinID, "山")
	registerOperatorHandler(f12yinHandler{})
}

func (f12yinHandler) CharID() string { return f12yinID }

var f12yinClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{f12yinY: true, f12yinX: true},
	TraitKeys:      map[string]bool{"attack_speed": true, "prob": true},
	TalentKeys:     map[string]bool{"prob": true, "atk_scale": true, "atk": true, "duration": true, "def": true, "not_combat": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true, "max_target": true},
		2: {"atk": true, "def": true, "block_cnt": true, "hp_recovery_per_sec_by_max_hp_ratio": true},
		3: {"atk": true, "base_attack_time": true, "talent@prob": true, "attack@force": true, "attack@max_target": true},
	},
}

func (f12yinHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	r, err := f12yinDecode(s)
	if err != nil {
		return err
	}
	// Reconstruct the panel before passive percentages. Strong Body and stance DEF add.
	out.ATK, out.DEF = 0, 0
	for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
		a, _ := toFloat(part["atk"])
		d, _ := toFloat(part["def"])
		out.ATK += a
		out.DEF += d
	}
	if s.ModuleID == f12yinY {
		// This single-key trait states the strict 50% threshold in its description.
		// Preserve panel ASPD and let the native HP rule supply the conditional bonus.
		out.AttackTiming.ASPD, err = totalOrDef(st.Total, "attackSpeed", 100)
		if err != nil {
			return err
		}
		out.AttackInterval = timingInterval(out.AttackTiming, 0)
		out.HPAttackSpeed = &HPAttackSpeedSpec{AboveRatio: .5, Bonus: r.speed}
	}
	out.TalentDodgePhys = &r.dodge
	out.TalentDodgeArts = nil
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, f12yinKey, s)
}

func f12yinGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	gaps := pluginAuditGaps(s, name, i, true, f12yinClaim)
	if _, err := f12yinDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "f12yin.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (f12yinHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, f12yinKey)
	return f12yinGaps(s, out.Name, row.PlanIdx), true
}

func (f12yinHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, f12yinKey)
	return f12yinGaps(s, op.Name, i)
}

func (h f12yinHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

func (f12yinHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, f12yinKey)
	if err != nil {
		return err
	}
	if s == nil || s.OperatorSkill == nil {
		return fmt.Errorf("missing Mountain skill")
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	a.DamageType = "PHYSICAL"
	a.ATK = out.ATK * (1 + b["atk"])
	a.DEF = out.DEF * (1 + b["def"])
	sk.Infinite = s.Slot != 3
	timing := *out.AttackTiming
	timing.BaseAttackTime += b["base_attack_time"]
	a.AttackTiming = &timing
	a.Interval = timingInterval(&timing, 0)
	if s.Slot != 1 {
		a.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
	}
	switch s.Slot {
	case 1:
		a.AtkScale = b["atk_scale"]
		a.MaxTarget = int(b["max_target"])
	case 2:
		a.MaxTarget = out.BlockCnt + int(b["block_cnt"])
	case 3:
		// Earthshatter's description specifies two hits, with no times key.
		a.HitCount = 2
		a.MaxTarget = int(b["attack@max_target"])
		sk.Displacement = nil // apply radial push once per swing below
	}
	return nil
}

type f12yinRuntime struct {
	speed                       float64
	slot, block                 int
	prob, scale, weak, duration float64
	def, dodge, tremble         float64
	regen, force, skillProb     float64
	armed                       bool
	weakened                    map[int]float64
	trembling                   map[*enemy]float64
}

func f12yinDecode(s *PluginSourceSpec) (*f12yinRuntime, error) {
	bad := fmt.Errorf("invalid Mountain source")
	if s == nil || s.CharID != f12yinID || !s.ConsumerImplemented || s.OperatorSkill == nil || f12yinClaim.SkillKeys[s.Slot] == nil || s.OperatorSkill.ID != fmt.Sprintf("skchr_f12yin_%d", s.Slot) {
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	if s.Slot == 3 {
		var skill struct {
			Description string `json:"description"`
		}
		if json.Unmarshal(s.OperatorSkill.Raw, &skill) != nil || !strings.Contains(mechanismText(skill.Description), "攻击变为2连击") {
			return nil, bad
		}
	}
	r := &f12yinRuntime{slot: s.Slot, block: int(b["block_cnt"]), regen: b["hp_recovery_per_sec_by_max_hp_ratio"], force: b["attack@force"], skillProb: b["talent@prob"], weakened: map[int]float64{}, trembling: map[*enemy]float64{}}
	if len(b) != len(f12yinClaim.SkillKeys[s.Slot]) ||
		(s.Slot == 1 && (b["atk_scale"] <= 0 || b["max_target"] <= 0)) ||
		(s.Slot > 1 && (b["atk"] <= 0 || len(s.SkillRangeAbsCells) == 0 || s.SkillRangeID == "")) ||
		(s.Slot == 2 && (r.block <= 0 || r.regen <= 0 || b["def"] >= 0)) ||
		(s.Slot == 3 && (r.force <= 0 || r.skillProb <= 0 || r.skillProb > 1 || b["base_attack_time"] <= 0 || b["attack@max_target"] <= 0)) {
		return nil, bad
	}
	hook := func(t map[string]float64) bool {
		r.prob, r.scale, r.weak, r.duration = t["prob"], t["atk_scale"], t["atk"], t["duration"]
		return len(t) == 4 && r.prob > 0 && r.prob <= 1 && r.scale > 1 && r.weak < 0 && r.duration > 0
	}
	body := func(t map[string]float64) bool {
		r.def, r.dodge = t["def"], t["prob"]
		return len(t) == 2 && r.def > 0 && r.dodge > 0 && r.dodge <= 1
	}
	for _, tal := range s.Talents {
		t, _, _ := extractRawBlackboardMap(tal.Raw)
		if !(tal.Group == 0 && r.prob == 0 && hook(t) || tal.Group == 1 && r.def == 0 && body(t)) {
			return nil, bad
		}
	}
	if (s.Elite >= 1) != (r.prob > 0) || (s.Elite == 2) != (r.def > 0) {
		return nil, bad
	}
	m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
	n := len(s.ModuleTalentOverrides)
	if s.ModuleID == "" {
		if len(m) != 0 || n != 0 {
			return nil, bad
		}
		return r, nil
	}
	if len(m) != 1 || s.ModuleLevel < 1 || s.ModuleLevel > 3 || s.Elite != 2 {
		return nil, bad
	}
	up := s.ModuleLevel >= 2
	switch s.ModuleID {
	case f12yinY:
		var trait struct {
			Text string `json:"overrideDescripton"`
		}
		if json.Unmarshal(s.ModuleTraitOverride, &trait) != nil || !strings.Contains(mechanismText(trait.Text), "生命值高于50%时攻击速度") {
			return nil, bad
		}
		r.speed = m["attack_speed"]
		if m["attack_speed"] <= 0 || n > 1 || up != (n == 1) {
			return nil, bad
		}
		if up {
			t, _, _ := extractRawBlackboardMap(s.ModuleTalentOverrides[0])
			if !hook(t) {
				return nil, bad
			}
		}
	case f12yinX:
		if m["prob"] <= 0 || m["prob"] > 1 || (!up && n != 0) || (up && n != 3) {
			return nil, bad
		}
		if up {
			label, _, _ := extractRawBlackboardMap(s.ModuleTalentOverrides[0])
			t, _, _ := extractRawBlackboardMap(s.ModuleTalentOverrides[1])
			cc, _, _ := extractRawBlackboardMap(s.ModuleTalentOverrides[2])
			r.tremble = cc["not_combat"]
			if len(label) != 0 || !body(t) || len(cc) != 1 || r.tremble <= 0 {
				return nil, bad
			}
		}
		// Combine independent dodge sources into one native roll.
		r.dodge += (1 - r.dodge) * m["prob"]
	default:
		return nil, bad
	}
	return r, nil
}

func (f12yinHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, f12yinKey)
	if err != nil {
		return err
	}
	r, err := f12yinDecode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (f12yinHandler) ModifyDEF(o *operator, d float64) float64 {
	if r, ok := getOperatorState[f12yinRuntime](o); ok {
		return d + o.spec.DEF*r.def
	}
	return d
}

func (f12yinHandler) ModifyBlockCount(o *operator, n int) int {
	if r, ok := getOperatorState[f12yinRuntime](o); ok && o.skillActive {
		return n + r.block
	}
	return n
}

func (f12yinHandler) EnemyAtkModifierFor(o *operator, i int) float64 {
	if r, ok := getOperatorState[f12yinRuntime](o); ok && r.weakened[i] > 0 {
		return r.weak
	}
	return 0
}

func f12yinAttack(o *operator, targets []*enemy, power, t float64, v *Verdict) float64 {
	r, ok := getOperatorState[f12yinRuntime](o)
	if !ok || len(targets) == 0 {
		return power
	}
	p := r.prob
	if o.skillActive && r.slot == 3 {
		p = r.skillProb
	}
	if p > 0 && o.probChance(p, "talent_proc", t, v) {
		power *= r.scale
		for _, e := range targets {
			r.weakened[e.index] = r.duration
		}
	}
	if r.armed {
		for _, e := range targets {
			r.trembling[e] = r.tremble
		}
		r.armed = false
	}
	return power
}

func f12yinFinish(o *operator, targets []*enemy) {
	if r, ok := getOperatorState[f12yinRuntime](o); ok {
		switch r.slot {
		case 1:
			deactivate(o)
		case 3:
			for _, e := range targets {
				applyPush(e, o.cell, [2]float64{}, r.force, o)
			}
		}
	}
}

// Auto-skill holds the stance. Only a new manual request can switch back.
// Charge while active and consume the request before skillTick clears it.
func f12yinChargeStance(o *operator) bool {
	r, ok := getOperatorState[f12yinRuntime](o)
	if !ok || r.slot != 2 || !o.skillActive || !o.alive() {
		return false
	}
	sk := o.spec.Skill
	o.sp = o.spClock.StepRate(o.sp, sk.Increment, sk.SPCost)
	return o.skillReq && o.dozeTimer <= 0 && o.stunTimer <= 0 && o.spClock.ReadyNumeric(o.sp, sk.SPCost)
}

func (f12yinHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != f12yinID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[f12yinRuntime](o)
		if !ok {
			continue
		}
		for i, left := range r.weakened {
			if left <= dt+1e-9 {
				delete(r.weakened, i)
			} else {
				r.weakened[i] = left - dt
			}
		}
		for e, left := range r.trembling {
			if !e.alive() || left <= dt+1e-9 {
				delete(r.trembling, e)
			} else {
				r.trembling[e] = left - dt
			}
		}
		if o.skillActive && r.regen > 0 {
			o.hp = math.Min(o.maxHP(), o.hp+o.maxHP()*r.regen*dt)
		}
	}
}

func (f12yinHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if o.skillActive {
		deactivate(o)
	}
	setOperatorState(o, nil)
}

func f12yinTrembleBlocked(e *enemy, ops []*operator) bool {
	if e.blockedBy == nil || !e.blockedBy.alive() {
		return false
	}
	for _, o := range ops {
		if o != nil && o.spec.CharID == f12yinID && o.alive() {
			if r, ok := getOperatorState[f12yinRuntime](o); ok && r.trembling[e] > 0 {
				return true
			}
		}
	}
	return false
}

func (f12yinHandler) OnSkillDeactivate(o *operator) {
	if r, ok := getOperatorState[f12yinRuntime](o); ok && r.slot == 2 {
		EnforceDynamicBlockLimit(o, o.effectiveBlockLimit())
	}
}
