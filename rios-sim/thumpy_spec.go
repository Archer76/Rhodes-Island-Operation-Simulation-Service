package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/core"
	"rios-sim/mechanisms"
	"slices"
	"sync"
)

const (
	thumpyID     = "char_4235_thumpy"
	thumpyKey    = "thumpy_4235_source"
	thumpyModule = "uniequip_002_thumpy"
)

type thumpyHandler struct{}

func init() {
	core.RegisterImplementedOperator(thumpyID, "珊比")
	registerOperatorHandler(thumpyHandler{})
}

func (thumpyHandler) CharID() string { return thumpyID }

var thumpyClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{thumpyModule: true}, TraitKeys: map[string]bool{"ep_damage_scale": true},
	TalentKeys: map[string]bool{"atk": true, "def": true, "duration_dec": true, "ep_damage_ratio[trigger]": true, "ep_damage_scale": true, "max_stack_cnt": true, "scale": true, "shield_value": true},
	SkillKeys: map[int]map[string]bool{
		1: map[string]bool{"atk": true, "attack@force": true, "def": true},
		2: map[string]bool{"atk": true, "atk_scale": true, "def": true, "ep_damage_ratio[damage]": true, "ep_damage_ratio[trigger]": true, "interval": true, "max_cnt": true, "sluggish": true},
		3: map[string]bool{"atk": true, "atk_scale": true, "block_cnt": true, "conveyor_speed": true, "def": true, "ep_damage_ratio[trigger]": true, "interval": true, "mass_level": true, "max_cnt": true, "thumpy[ep_break_water].def": true},
	},
}

func (thumpyHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	// T2 flat stats accrue only on erosion bursts.
	out.ATK, out.DEF = 0, 0
	for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
		a, _ := toFloat(part["atk"])
		d, _ := toFloat(part["def"])
		out.ATK += a
		out.DEF += d
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, thumpyKey, s)
}

func thumpyGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, i, true, thumpyClaim)
	}
	if _, err := thumpyDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "thumpy.invalid_source", Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (thumpyHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, thumpyKey)
	return thumpyGaps(s, out.Name, row.PlanIdx), true
}

func (thumpyHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, thumpyKey)
	return thumpyGaps(s, op.Name, i)
}

func (h thumpyHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

type thumpyRuntime struct {
	slot                  int
	t1, t2, skill         map[string]float64
	mod, barrier, elapsed float64
	stacks                int
	marked                map[*enemy]bool
	cells, belt           [][2]int
	dir                   [2]int
}

// Cache only immutable gamedata selections. Never trust the caller's evidence
// to authenticate its own talent candidates, module phase or skill level.
var thumpySources sync.Map

func thumpySelection(s *PluginSourceSpec) ([]byte, error) {
	return json.Marshal([]any{s.SkillID, s.OperatorSkill, s.Talents, s.TraitCandidate, s.Module, s.ModuleTraitOverride, s.ModuleTalentOverrides, s.SkillRangeID, s.SkillRangeAbsCells})
}
func thumpyDecode(s *PluginSourceSpec) (*thumpyRuntime, error) {
	bad := fmt.Errorf("invalid Thumpy skill, talent or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != thumpyID || s.OperatorSkill == nil || s.Slot < 1 || s.Slot > 3 || s.Slot > s.Elite+1 || s.Level < 1 || s.Level > 90 || (s.ModuleID != "" && (s.ModuleID != thumpyModule || s.Elite != 2 || s.Level < 60 || s.ModuleLevel < 1 || s.ModuleLevel > 3)) || (s.ModuleID == "" && s.ModuleLevel != 0) {
		return nil, bad
	}
	key := [6]int{s.Elite, s.Level, s.Potential, s.Slot, s.SkillLevel, s.ModuleLevel}
	expected, ok := thumpySources.Load(key)
	if !ok {
		ref, err := buildPluginSourceSpec(&OperatorStats{CharID: thumpyID, Elite: s.Elite, Level: s.Level, Potential: s.Potential, Module: s.ModuleID, ModuleLevel: s.ModuleLevel}, DeployRow{Skill: s.Slot}, s.SkillLevel)
		if err != nil {
			return nil, err
		}
		raw, err := thumpySelection(ref)
		if err != nil {
			return nil, err
		}
		expected, _ = thumpySources.LoadOrStore(key, raw)
	}
	raw, err := thumpySelection(s)
	if err != nil || !bytes.Equal(raw, expected.([]byte)) {
		return nil, bad
	}
	r := &thumpyRuntime{slot: s.Slot, mod: 1, marked: make(map[*enemy]bool), dir: facingVector(s.Direction)}
	r.skill, _, _ = extractRawBlackboardMap(s.OperatorSkill.Raw)
	for _, tal := range s.Talents {
		switch tal.Group {
		case 0:
			r.t1, _, _ = extractRawBlackboardMap(tal.Raw)
		case 1:
			r.t2, _, _ = extractRawBlackboardMap(tal.Raw)
		}
	}
	if s.ModuleID != "" {
		trait, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		r.mod = trait["ep_damage_scale"]
		for _, tal := range s.ModuleTalentOverrides {
			r.t2, _, _ = extractRawBlackboardMap(tal)
		}
	}
	if len(r.skill) != len(thumpyClaim.SkillKeys[r.slot]) || r.skill["ep_damage_ratio[trigger]"] != 0 || r.mod <= 0 || (s.Elite >= 1 && len(r.t1) != 3) || (s.Elite == 2 && len(r.t2) != 5) || (r.slot != 1 && r.skill["interval"] <= 0) {
		return nil, bad
	}
	return r, nil
}

func (thumpyHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, thumpyKey)
	if err != nil {
		return err
	}
	r, err := thumpyDecode(s)
	if err != nil {
		return err
	}
	a.DamageType = "PHYSICAL"
	a.ATK = out.ATK * (1 + r.skill["atk"])
	a.DEF = out.DEF * (1 + r.skill["def"])
	a.AtkScale, a.MaxTarget, a.HitCount = 1, 1, 1
	sk.Displacement = nil
	return nil
}
func (thumpyHandler) OnDeploy(o *operator, spec *Spec, _ float64, _ *Verdict) error {
	s, _, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, thumpyKey)
	if err != nil {
		return err
	}
	r, err := thumpyDecode(s)
	if err != nil {
		return err
	}
	walk := s.WalkableCells
	if spec != nil && len(spec.WalkableCells) > 0 {
		walk = spec.WalkableCells
	}
	var holes [][2]int
	if spec != nil {
		holes = spec.HoleCells
	}
	r.field([2]int{int(o.cell[0]), int(o.cell[1])}, walk, holes)
	setOperatorState(o, r)
	if o.sim != nil {
		o.sim.thumpy = o
	}
	return nil
}
func (thumpyHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if o.sim != nil && o.sim.thumpy == o {
		o.sim.thumpy = nil
	}
	setOperatorState(o, nil)
}
func (thumpyHandler) OnSkillDeactivate(o *operator) {
	if r, ok := getOperatorState[thumpyRuntime](o); ok {
		r.elapsed = 0
	}
}
func (thumpyHandler) ModifyATK(o *operator, x float64) float64 {
	if r, ok := getOperatorState[thumpyRuntime](o); ok {
		x += float64(r.stacks) * r.t2["atk"]
	}
	return x
}
func (thumpyHandler) ModifyDEF(o *operator, x float64) float64 {
	if r, ok := getOperatorState[thumpyRuntime](o); ok {
		x += float64(r.stacks) * r.t2["def"]
	}
	return x
}
func (thumpyHandler) ModifyIncomingDamageTyped(o *operator, x float64, _ string, _ []*operator, _ float64, _ *Verdict) float64 {
	if r, ok := getOperatorState[thumpyRuntime](o); ok {
		used := math.Min(x, r.barrier)
		r.barrier -= used
		x -= used
	}
	return x
}
func (thumpyHandler) ModifyBlockCount(o *operator, x int) int {
	if r, ok := getOperatorState[thumpyRuntime](o); ok && o.skillActive {
		x += int(r.skill["block_cnt"])
	}
	return x
}
func (thumpyHandler) MaxTarget(o *operator) (int, bool) {
	if r, ok := getOperatorState[thumpyRuntime](o); ok && o.skillActive && r.slot != 2 {
		return max(1, len(o.blocking)), true
	}
	return 0, false
}
func (thumpyHandler) OnHitEnemy(o *operator, e *enemy, _, _ float64, _ []*enemy, _ *Verdict) {
	if r, ok := getOperatorState[thumpyRuntime](o); ok && o.skillActive && r.slot == 1 {
		applyPush(e, o.cell, [2]float64{}, r.skill["attack@force"], o)
	}
}
func (r *thumpyRuntime) contains(o *operator, e *enemy) bool {
	if r.slot == 3 && e.blockedBy == o {
		return true
	}
	return !e.spec.IsFlying && !e.offMap && !e.leaked && !e.isNeutralAlly() && slices.Contains(r.cells, thumpyCell(e))
}
func thumpyBurst(o *operator, e *enemy) {
	r, ok := getOperatorState[thumpyRuntime](o)
	if !ok || !o.alive() {
		return
	}
	if o.skillActive && r.slot == 3 && r.contains(o, e) {
		e.elemDefDown -= r.skill["thumpy[ep_break_water].def"]
	}
	if r.marked[e] && r.t2 != nil {
		r.stacks = min(r.stacks+1, int(r.t2["max_stack_cnt"]))
		r.barrier = math.Min(o.maxHP()*r.t2["scale"], r.barrier+r.t2["shield_value"])
	}
}
func thumpyPhysical(o, src *operator, e *enemy) {
	r, ok := getOperatorState[thumpyRuntime](o)
	if !ok || !o.alive() || !e.alive() {
		return
	}
	ratio := r.t1["ep_damage_ratio[trigger]"]
	if src == o {
		r.marked[e] = true
		if el := e.element; el != nil && el.cool[elemWater] > 0 {
			el.cool[elemWater] = math.Max(0, el.cool[elemWater]-r.t1["duration_dec"])
			if el.cool[elemWater] == 0 {
				el.ep[elemWater] = el.max
				e.elemBursts[elemWater] = elemBurstRuntime{}
			}
			return
		}
	} else {
		if !o.skillActive || r.slot != 2 || src.isSummon || !r.contains(o, e) {
			return
		}
		ratio = r.skill["ep_damage_ratio[damage]"]
	}
	if len(o.blocking) > 0 {
		ratio *= r.mod
	}
	var now float64
	if e.sim.time != nil {
		now = *e.sim.time
	}
	e.applyElementDamage(elemWater, o.atk()*ratio, o, now)
}
func (thumpyHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, v *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != thumpyID || !o.alive() || !o.skillActive {
			continue
		}
		r, ok := getOperatorState[thumpyRuntime](o)
		if !ok || r.slot == 1 {
			continue
		}
		r.elapsed += dt
		interval := r.skill["interval"]
		for ; r.elapsed+1e-9 >= interval; r.elapsed -= interval {
			for _, e := range enemies {
				if e == nil || !e.alive() || !r.contains(o, e) {
					continue
				}
				if r.slot == 2 {
					if e.invincible || t < e.invincibleUntil || e.targetFree&tfInvincible != 0 || (e.targetFree&tfHidden != 0 && !e.hasAntiStealth()) {
						continue
					}
					e.sluggishTimer = math.Max(e.sluggishTimer, r.skill["sluggish"])
				}
				dmg := resolveDamage(o.atk(), "PHYSICAL", r.skill["atk_scale"], e.def(), e.res(), e.dodgeVs("PHYSICAL"))
				dealt := e.takeTyped(dmg, "PHYSICAL", o, false)
				if v != nil {
					v.DamageDealt += dealt
				}
				if dealt > 0 && !e.alive() && !e.pendingReborn() {
					e.deathTime = t
					if v != nil {
						v.Events = append(v.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
					}
				}
			}
		}
		if r.slot == 3 {
			for _, e := range enemies {
				if e == nil || !e.alive() || !r.contains(o, e) || e.blockedBy != nil || e.weight() > r.skill["mass_level"] || e.spec.Immunities["teleportImmune"] || !slices.Contains(r.belt, thumpyCell(e)) || (e.legIndex < len(e.spec.Legs) && e.spec.Legs[e.legIndex].Kind == "static") {
					continue
				}
				for i, d := range r.dir {
					distance := (e.position[i] - o.cell[i]) * float64(d)
					if distance > 0 {
						e.position[i] -= float64(d) * math.Min(distance, dt*r.skill["conveyor_speed"])
						reconnectRoute(e)
					}
				}
			}
		}
	}
}

func thumpyCell(e *enemy) [2]int {
	return [2]int{int(math.Round(e.position[0])), int(math.Round(e.position[1]))}
}

// PRTS 珊比, skill notes. S3 damage includes the origin, movement does not.
// S2 sprays the origin separately, then expands newest-first around obstacles.
func (r *thumpyRuntime) field(origin [2]int, walk, holes [][2]int) {
	limit := int(r.skill["max_cnt"])
	if limit == 0 {
		return
	}
	offset := func(p [2]int, forward, right int) [2]int {
		return [2]int{p[0] + forward*r.dir[0] - right*r.dir[1], p[1] + forward*r.dir[1] + right*r.dir[0]}
	}
	if r.slot == 3 {
		for i := 0; i < limit; i++ {
			c := offset(origin, i, 0)
			r.cells = append(r.cells, c)
			if i > 0 && slices.Contains(walk, c) {
				r.belt = append(r.belt, c)
			}
		}
		return
	}
	if slices.Contains(walk, origin) && !slices.Contains(holes, origin) {
		r.cells = append(r.cells, origin)
	}
	remaining := limit - 1
	var stack [][2]int
	spray := func(c [2]int) bool {
		if remaining == 0 || !slices.Contains(walk, c) || slices.Contains(holes, c) || slices.Contains(r.cells, c) {
			return false
		}
		remaining--
		r.cells = append(r.cells, c)
		stack = append(stack, c)
		return true
	}
	spread := func(c [2]int) {
		spray(offset(c, 0, 1))
		spray(offset(c, 0, -1))
		spray(offset(c, 1, 0))
	}
	front := offset(origin, 1, 0)
	if spray(front) {
		spread(front)
	} else {
		spray(offset(origin, 0, -1))
		spray(offset(origin, 0, 1))
	}
	for remaining > 0 && len(stack) > 0 {
		last := len(stack) - 1
		c := stack[last]
		stack = stack[:last]
		spread(c)
	}
}
