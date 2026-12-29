package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	veenCharID    = "char_4226_veen"
	veenSourceKey = "veen_4226_source"
	veenBadge     = "uniequip_001_veen"
	veenModule    = "uniequip_002_veen"
)

type veenHandler struct{}

func init() {
	core.RegisterImplementedOperator(veenCharID, "维伊")
	registerOperatorHandler(veenHandler{})
}

func (veenHandler) CharID() string { return veenCharID }

var veenClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{veenBadge: true, veenModule: true},
	TraitKeys:      map[string]bool{"merge_cnt": true, "times": true},
	TalentKeys:     map[string]bool{"atk": true, "attack@duration": true, "attack@max_stack_cnt": true, "attack@value": true, "attack_speed": true},
	SkillKeys: map[int]map[string]bool{
		1: {"attack_speed": true},
		2: {"attack@veen_s_2_buff[stack].atk": true, "attack@veen_s_2_buff[stack].attack_speed": true, "attack@veen_s_2_buff[stack].max_stack_cnt": true, "base_attack_time": true},
		3: {"attack@base_atk_scale": true, "attack@bounce_atk_scale": true, "attack@delay": true, "attack@trigger_time": true, "attack_speed": true, "merge_hit_cnt": true},
	},
}

// PluginClaimSpec normally shares talent keys with modules. Audit module
// candidates separately so e.g. a module granting flat atk cannot slip through.
var veenModuleKeys = map[string]bool{"attack_speed": true, "attack@duration": true, "attack@value": true, "attack@max_stack_cnt": true}

type veenRuntime struct {
	slot, limit, merge      int
	atk, speed, moduleSpeed float64
	value, duration         float64
	cap                     int

	skillSpeed, baseDelta float64
	buffAtk, buffSpeed    float64
	maxBuff               int
	scale, bounce, delay  float64
	ammo, hops            int

	// Store equivalent units. Quotient and remainder give transposed and plain shots.
	stored, stacks int
	dots           map[*enemy]*veenDot
	chains         []veenChain
}
type veenDot struct {
	stacks    int
	next, end float64
}
type veenChain struct {
	from      *enemy
	next, atk float64
	left      int
}

func veenDecode(s *PluginSourceSpec) (*veenRuntime, error) {
	bad := fmt.Errorf("invalid Veen trait, talents, skill or module")
	if s == nil || !s.ConsumerImplemented || s.CharID != veenCharID || s.Elite < 0 || s.Elite > 2 ||
		s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > s.Elite+1 || s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.OperatorSkill == nil || s.SkillID != fmt.Sprintf("skchr_veen_%d", s.Slot) ||
		s.OperatorSkill.Level != s.SkillLevel || s.OperatorSkill.ID != s.SkillID || len(s.Talents) == 0 {
		return nil, bad
	}
	b, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r := &veenRuntime{slot: s.Slot, limit: int(b["times"]), merge: int(b["merge_cnt"]), dots: make(map[*enemy]*veenDot)}
	if r.merge != 3 || r.limit != 9 {
		return nil, bad
	}
	dot := func(m map[string]float64) {
		r.duration = m["attack@duration"]
		r.value = m["attack@value"]
		r.cap = int(m["attack@max_stack_cnt"])
	}
	for _, tal := range s.Talents {
		m, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			r.atk = m["atk"]
			r.speed = m["attack_speed"]
		case 1:
			dot(m)
		default:
			return nil, bad
		}
	}
	if r.atk <= 0 || r.speed <= 0 || (s.Elite == 2 && (r.value <= 0 || r.duration <= 0 || r.cap != 3)) || (s.Elite < 2 && r.cap != 0) {
		return nil, bad
	}
	switch s.ModuleID {
	case "", veenBadge:
		if s.ModuleLevel != 0 || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || s.Module != nil {
			return nil, bad
		}
	case veenModule:
		if s.Elite != 2 || s.Level < 60 || s.ModuleLevel < 1 || s.ModuleLevel > 3 ||
			s.Module == nil || s.Module.ID != veenModule || s.Module.Level != s.ModuleLevel ||
			len(s.ModuleTalentOverrides) != min(s.ModuleLevel, 2) {
			return nil, bad
		}
		if m, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride); len(m) > 0 {
			return nil, bad
		}
		for _, mt := range s.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)
			for k := range m {
				if !veenModuleKeys[k] {
					return nil, bad
				}
			}
			if m["attack_speed"] > 0 && len(m) == 1 {
				r.moduleSpeed = m["attack_speed"]
			} else {
				dot(m)
			}
		}
		if r.moduleSpeed <= 0 || s.ModuleLevel > 1 && (r.cap != 4 || r.duration <= 0 || r.value <= 0) {
			return nil, bad
		}
	default:
		return nil, bad
	}
	b, _, _ = extractRawBlackboardMap(s.OperatorSkill.Raw)
	r.skillSpeed = b["attack_speed"]
	switch r.slot {
	case 1:
		if r.skillSpeed <= 0 {
			return nil, bad
		}
	case 2:
		const key = "attack@veen_s_2_buff[stack]."
		r.baseDelta = b["base_attack_time"]
		r.buffAtk = b[key+"atk"]
		r.buffSpeed = b[key+"attack_speed"]
		r.maxBuff = int(b[key+"max_stack_cnt"])
		if r.baseDelta >= 0 || r.buffAtk <= 0 || r.buffSpeed <= 0 || r.maxBuff <= 0 {
			return nil, bad
		}
	case 3:
		r.scale = b["attack@base_atk_scale"]
		r.bounce = b["attack@bounce_atk_scale"]
		r.delay = b["attack@delay"]
		r.ammo = int(b["attack@trigger_time"])
		r.hops = int(b["merge_hit_cnt"])
		if r.skillSpeed <= 0 || r.scale <= 0 || r.bounce <= 0 || r.delay <= 0 || r.ammo <= 0 || r.hops <= 0 {
			return nil, bad
		}
	}
	return r, nil
}

func (veenHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	if _, err = veenDecode(s); err != nil {
		return err
	}
	// The panel builder treats T1 as permanent. Restore the unbuffed
	// panel before applying either conditional branch at attack time.
	out.AttackTiming.ASPD -= st.AttackSpeedBonus.Flat
	out.AttackInterval = timingInterval(out.AttackTiming, 0)
	if st.TalentPanelMods["atk"] != 0 {
		out.ATK = 0
		for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
			a, _ := toFloat(part["atk"])
			out.ATK += a
		}
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, veenSourceKey, s)
}

func (veenHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, veenSourceKey)
	if err != nil {
		return err
	}
	r, err := veenDecode(s)
	if err != nil {
		return err
	}
	if a != nil {
		a.ATK = out.ATK
		a.Interval = out.AttackInterval
		a.AttackTiming = out.AttackTiming
	}
	if sk != nil && r.slot == 3 {
		sk.Infinite = true
		sk.Ammo = r.ammo
	}
	return nil
}

func veenGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, veenClaim)
	if _, err := veenDecode(s); err != nil {
		g = append(g, mechanisms.Gap{ID: "veen.invalid_source", CharID: veenCharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return g
}

func (veenHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, veenSourceKey)
	return veenGaps(s, out.Name, row.PlanIdx), true
}

func (veenHandler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, veenSourceKey)
	return veenGaps(s, o.Name, i)
}

func (h veenHandler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (veenHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, veenSourceKey)
	r, err := veenDecode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (veenHandler) OnExit(o *operator, _ float64, _ *Verdict) { setOperatorState(o, nil) }

func (veenHandler) OnSkillDeactivate(o *operator) {
	if r, ok := getOperatorState[veenRuntime](o); ok {
		r.stacks = 0
	}
}

func (veenHandler) ModifyATK(o *operator, cur float64) float64 {
	r, ok := getOperatorState[veenRuntime](o)
	if !ok {
		return cur
	}
	var bonus float64
	if r.stored >= r.merge {
		bonus = r.atk
	}
	if o.skillActive {
		bonus += float64(r.stacks) * r.buffAtk
	}
	return cur + o.spec.ATK*bonus
}

func (veenHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if r, ok := getOperatorState[veenRuntime](o); ok && o.skillActive {
		base += r.baseDelta
	}
	return base
}

func (veenHandler) ModifyInterval(o *operator, cur float64) float64 {
	r, ok := getOperatorState[veenRuntime](o)
	if !ok {
		return cur
	}
	var speed float64
	if r.stored < r.merge {
		speed = r.speed
	}
	if r.stored > 0 {
		speed += r.moduleSpeed
	}
	if o.skillActive {
		speed += r.skillSpeed + float64(r.stacks)*r.buffSpeed
	}
	if speed == 0 {
		return cur
	}
	// Add ASPD to the effective rate including allied speed buffs.
	base := o.spec.AttackInterval
	if timing := o.spec.AttackTiming; timing != nil {
		base = timing.BaseAttackTime
	}
	if o.skillActive {
		base += r.baseDelta
	}
	return math.Max(opsMinInterval, base*100/clampASPD(base*100/cur+speed))
}

func veenStopRequested(ops []*operator) {
	for _, o := range ops {
		if o != nil && o.spec.CharID == veenCharID && o.skillReq && o.skillActive {
			if r, ok := getOperatorState[veenRuntime](o); ok && r.slot == 3 {
				o.skillReq = false
				deactivate(o)
			}
		}
	}
}

func (r *veenRuntime) target(o *operator, es []*enemy, t float64) *enemy {
	if len(r.dots) > 0 {
		pool := make([]*enemy, 0, len(es))
		for _, e := range es {
			if r.dots[e] == nil {
				pool = append(pool, e)
			}
		}
		es = pool
	}
	if ts := pickTargets(o, es, 1, t); len(ts) > 0 {
		return ts[0]
	}
	return nil
}

// At capacity keep the ready attack clock until a valid target appears.
func veenFullIdle(o *operator, es []*enemy, t float64) bool {
	r, ok := getOperatorState[veenRuntime](o)
	return ok && r.stored == r.limit && r.target(o, es, t) == nil
}

func (veenHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, atk, t float64, v *Verdict) bool {
	r, ok := getOperatorState[veenRuntime](o)
	if !ok {
		return false
	}
	e := r.target(o, es, t)
	if e == nil {
		r.stored = min(r.limit, r.stored+1)
		return true
	}
	merged, plain := r.stored/r.merge, r.stored%r.merge
	if o.skillActive && r.slot == 3 {
		// Stored shots become jumps of a single chain, even if the magazine is short.
		r.hit(o, e, atk*r.scale, 1, t, v)
		if r.stored > 0 {
			r.chains = append(r.chains, veenChain{e, t + r.delay, atk * r.bounce, merged*r.hops + plain})
			o.ammoLeft -= r.stored
			if o.ammoLeft <= 0 {
				deactivate(o)
			}
		}
	} else {
		// Launch order matters for S2. Each projectile snapshots its own ATK
		// before awarding stacks to later projectiles in the same volley.
		for i := 0; i < merged+1+plain; i++ {
			n := 1
			if i < merged {
				n = r.merge
			}
			r.hit(o, e, atk*float64(n), n, t, v)
			if o.skillActive && r.slot == 2 {
				r.stacks = min(r.maxBuff, r.stacks+n)
				atk = o.atk()
			}
		}
	}
	r.stored = 0
	return true
}

func (r *veenRuntime) hit(o *operator, e *enemy, raw float64, n int, t float64, v *Verdict) {
	if !e.alive() || e.leaked || e.offMap {
		return
	}
	if n > 0 {
		if p := e.dodgeVs("MAGIC"); p > 0 && o.ensureProbRNG().chance(p) {
			return
		}
	}
	dmg := resolveDamage(raw, "MAGIC", 1, e.def(), e.res(), 0)
	dealt := e.takeTyped(applyEnemyMagicFragile(e, "MAGIC", dmg), "MAGIC", o, false)
	if v != nil {
		v.DamageDealt += dealt
	}
	if !e.alive() {
		delete(r.dots, e)
		if !e.pendingReborn() && e.deathTime < 0 {
			e.deathTime = t
			if v != nil {
				v.Events = append(v.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
		}
		return
	}
	if n > 0 && r.cap > 0 {
		d := r.dots[e]
		if d == nil {
			d = &veenDot{next: t + 1}
			r.dots[e] = d
		}
		d.stacks = min(r.cap, d.stacks+n)
		d.end = t + r.duration
	}
}

func (c *veenChain) target(es []*enemy) *enemy {
	var best *enemy
	// PRTS (维伊, 用赤铁铭记) documents the search radius. Delay comes from attack@delay.
	dist := 1.7
	for _, e := range es {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.isSleeping() || !enemySelectableByOperator(e, selAbility) {
			continue
		}
		if e == c.from {
			if best == nil {
				best = e
			}
			continue
		}
		d := math.Hypot(e.position[0]-c.from.position[0], e.position[1]-c.from.position[1])
		if d <= dist && (best == nil || best == c.from || d < dist) {
			best = e
			dist = d
		}
	}
	return best
}

func (veenHandler) Tick(ops []*operator, es []*enemy, _, t float64, _ *Spec, v *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != veenCharID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[veenRuntime](o)
		if !ok {
			continue
		}
		// Use simulation order for simultaneous ticks, including kill events.
		if len(r.dots) > 0 {
			for _, e := range es {
				d := r.dots[e]
				if d == nil {
					continue
				}
				for d.next <= t+1e-9 && d.next <= d.end+1e-9 {
					r.hit(o, e, r.value*float64(d.stacks), 0, t, v)
					d.next++
				}
				if !e.alive() || e.leaked || t+1e-9 >= d.end {
					delete(r.dots, e)
				}
			}
		}
		keep := r.chains[:0]
		for _, c := range r.chains {
			for c.left > 0 && c.next <= t+1e-9 {
				e := c.target(es)
				if e == nil {
					c.left = 0
					break
				}
				r.hit(o, e, c.atk, 1, t, v)
				c.from = e
				c.next += r.delay
				c.left--
			}
			if c.left > 0 {
				keep = append(keep, c)
			}
		}
		r.chains = keep
	}
}
