package main

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	clemntID  = "char_4231_clemnt"
	clemntKey = "clemnt_4231_source"
)

type clemntHandler struct{}

func init() {
	core.RegisterImplementedOperator(clemntID, "克莱门莎")
	registerOperatorHandler(clemntHandler{})
}

func (clemntHandler) CharID() string { return clemntID }

var clemntClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys:     map[string]bool{"damage_resistance_normal": true, "damage_resistance_seamonster": true, "prob_normal": true, "prob_special": true, "t1_atk_scale": true, "tag": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk_scale": true, "ep_damage_ratio": true},
		2: {"attack@aoe_atk_scale": true, "attack@max_passenger_cnt": true, "attack@max_passenger_mass": true, "attack@max_target": true, "attack@move_speed": true, "attack@physical_atk_scale": true, "attack@water_element": true, "attack_speed": true},
		3: {"attack@atk_scale": true, "attack@ep_break_duration": true, "attack@ep_damage_ratio": true, "attack@max_target": true, "audio_trigger_cnt": true, "ep_break_duration": true, "ep_damage_scale": true, "projectile_life_time": true, "s3_atk_scale": true, "trigger_time": true},
	},
}

func (clemntHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, clemntKey, s)
}

func clemntGaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, i, true, clemntClaim)
	}
	if _, err := clemntDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "clemnt.invalid_source", CharID: clemntID, Operator: name, Instance: i, Status: "unimplemented", Source: "operator_spec", Reason: err.Error()})
	}
	return gaps
}

func (clemntHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, clemntKey)
	return clemntGaps(s, out.Name, row.PlanIdx), true
}

func (clemntHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, clemntKey)
	return clemntGaps(s, op.Name, i)
}

func (h clemntHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(op, i)
}

type clemntShot struct {
	cell  [2]int
	start float64
	hits  int
}
type clemntRuntime struct {
	slot                               int
	facing                             [2]int
	walk, holes                        [][2]int
	b                                  map[string]float64
	crit, normal, special, resist, sea float64
	tag                                string
	start, distance, mass              float64
	moving                             bool
	passengers, slowed                 []*enemy
	pulses                             int
	marks                              map[*enemy]float64
	shots                              []clemntShot
}

// Check selected rows against the embedded table evidence even on replay.
func clemntDecode(s *PluginSourceSpec) (*clemntRuntime, error) {
	invalid := fmt.Errorf("invalid Clemence skill, talent or module evidence")
	if s == nil || s.CharID != clemntID || !s.ConsumerImplemented || s.Elite < 0 || s.Elite > 2 || s.Potential < 1 || s.Potential > 6 || s.Level < 1 || s.Slot < 1 || s.Slot > s.Elite+1 || s.ModuleID != "" || s.ModuleLevel != 0 || s.Module != nil || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || len(s.TraitCandidate) > 0 || len(s.Talents) != s.Elite {
		return nil, invalid
	}
	sk := s.OperatorSkill
	var skills struct{ Levels []json.RawMessage }
	var char struct {
		Talents         []struct{ Candidates []json.RawMessage }
		SubProfessionID string
	}
	if sk == nil || sk.ID != fmt.Sprintf("skchr_clemnt_%d", s.Slot) || sk.ID != s.SkillID || sk.Level != s.SkillLevel || sk.Level < 1 || json.Unmarshal(s.Evidence["skill"], &skills) != nil || sk.Level > len(skills.Levels) || !reflect.DeepEqual(asAny(sk.Raw), asAny(skills.Levels[sk.Level-1])) || json.Unmarshal(s.Evidence["character"], &char) != nil || char.SubProfessionID != "primguard" || len(char.Talents) != 2 {
		return nil, invalid
	}
	var meta struct {
		RangeID, DurationType, SkillType string
		Duration                         float64
		SPData                           struct {
			SPType            string
			SPCost, Increment float64
		}
	}
	if json.Unmarshal(sk.Raw, &meta) != nil || meta.RangeID != s.SkillRangeID || (s.Slot > 1 && len(s.SkillRangeAbsCells) == 0) || meta.SPData.SPCost <= 0 || meta.SPData.Increment <= 0 || (meta.SPData.SPType == "INCREASE_WHEN_ATTACK") != (s.Slot == 1) || (meta.SkillType == "AUTO") != (s.Slot == 1) || (meta.DurationType == "AMMO") != (s.Slot == 3) || (meta.Duration > 0) != (s.Slot == 2) {
		return nil, invalid
	}
	b, _, _ := extractRawBlackboardMap(sk.Raw)
	if len(b) != len(clemntClaim.SkillKeys[s.Slot]) {
		return nil, invalid
	}
	for k := range clemntClaim.SkillKeys[s.Slot] {
		if k == "attack@move_speed" {
			if b[k] >= 0 || b[k] < -1 {
				return nil, invalid
			}
		} else if b[k] <= 0 {
			return nil, invalid
		}
	}
	r := &clemntRuntime{slot: s.Slot, facing: facingVector(s.Direction), walk: s.WalkableCells, b: b}
	for i, t := range s.Talents {
		idx := -1
		for j, raw := range char.Talents[i].Candidates {
			var c struct {
				RequiredPotentialRank int
				UnlockCondition       struct {
					Phase string
					Level int
				}
			}
			if json.Unmarshal(raw, &c) != nil {
				return nil, invalid
			}
			if c.RequiredPotentialRank < s.Potential && c.UnlockCondition.Phase <= fmt.Sprintf("PHASE_%d", s.Elite) && c.UnlockCondition.Level <= s.Level {
				idx = j
			}
		}
		if idx < 0 || t.Group != i || t.Candidate != idx || !reflect.DeepEqual(asAny(t.Raw), asAny(char.Talents[i].Candidates[idx])) {
			return nil, invalid
		}
		m, _, _ := extractRawBlackboardMap(t.Raw)
		if len(m) != 3 {
			return nil, invalid
		}
		if i == 0 {
			r.crit, r.normal, r.special = m["t1_atk_scale"], m["prob_normal"], m["prob_special"]
			if r.crit <= 0 || r.normal <= 0 || r.special <= 0 || r.normal > 1 || r.special > 1 {
				return nil, invalid
			}
		} else {
			r.resist, r.sea = m["damage_resistance_normal"], m["damage_resistance_seamonster"]
			var row struct {
				Blackboard []struct{ Key, ValueStr string }
			}
			if json.Unmarshal(t.Raw, &row) != nil {
				return nil, invalid
			}
			for _, v := range row.Blackboard {
				if v.Key == "tag" {
					r.tag = v.ValueStr
				}
			}
			if r.tag != "seamonster" || r.resist <= 0 || r.sea <= 0 || r.sea > 1 || r.resist > 1 {
				return nil, invalid
			}
		}
	}
	return r, nil
}

func (clemntHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, a *Profile) error {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, clemntKey)
	r, err := clemntDecode(s)
	if err != nil {
		return err
	}
	a.DamageType = "PHYSICAL"
	a.MaxTarget = 1
	sk.Infinite = r.slot != 2
	if r.slot > 1 {
		a.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
	}
	switch r.slot {
	case 1:
		a.AtkScale = r.b["atk_scale"]
	case 2:
		a.AtkScale = r.b["attack@aoe_atk_scale"]
	case 3:
		a.MaxTarget = int(r.b["attack@max_target"])
		a.AtkScale = r.b["attack@atk_scale"]
		sk.Ammo = int(r.b["trigger_time"])
	}
	return nil
}
func (clemntHandler) OnDeploy(o *operator, spec *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, clemntKey)
	r, err := clemntDecode(s)
	if err != nil {
		return err
	}
	if spec != nil {
		if len(spec.WalkableCells) > 0 {
			r.walk = spec.WalkableCells
		}
		r.holes = spec.HoleCells
	}
	setOperatorState(o, r)
	return nil
}

func (clemntHandler) OnEnemyAttackSegment(o *operator, e *enemy, kind string, d float64, _ []*operator, _ []*enemy, _ float64, _ *Verdict) (float64, bool) {
	r, ok := getOperatorState[clemntRuntime](o)
	if !ok || r.resist == 0 || e == nil || (kind != "PHYSICAL" && kind != "MAGIC") {
		return d, false
	}
	c, origin := cellOf(e.position), cellOf(o.cell)
	if (c[0]-origin[0])*r.facing[0]+(c[1]-origin[1])*r.facing[1] < 0 {
		return d, false
	}
	var tags []string
	for _, src := range e.spec.RawSources {
		var data struct{ EnemyTags json.RawMessage }
		if json.Unmarshal(src.Raw, &data) == nil {
			if raw, ok := unwrapCell(data.EnemyTags); ok {
				_ = json.Unmarshal(raw, &tags)
			}
		}
	}
	if slices.Contains(tags, r.tag) {
		return d * (1 - r.sea), false
	}
	return d * (1 - r.resist), false
}

func (r *clemntRuntime) physical(o *operator, e *enemy, power, scale float64) float64 {
	def := e.def()
	p := r.normal
	if math.Max(0, def) < e.spec.DEF {
		p = r.special
	}
	if p > 0 && o.ensureProbRNG().chance(p) {
		scale *= r.crit
	}
	if dodge := e.dodgeVs("PHYSICAL"); dodge > 0 && o.ensureProbRNG().chance(dodge) {
		return 0
	}
	return e.takeTyped(resolveDamage(power, "PHYSICAL", scale, def, e.res(), 0), "PHYSICAL", o, false)
}
func clemntLive(e *enemy) bool {
	return e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() && !e.pendingReborn()
}

func (clemntHandler) PerformAttack(o *operator, _ []*operator, es []*enemy, power, t float64, _ *Verdict) bool {
	r, ok := getOperatorState[clemntRuntime](o)
	if !ok {
		return false
	}
	if r.moving {
		return true
	}
	targets := pickTargets(o, es, o.maxTarget(), t)
	if len(targets) == 0 {
		return false
	}
	ratio := 0.0
	if o.skillActive {
		switch r.slot {
		case 1:
			ratio = r.b["ep_damage_ratio"]
		case 2:
			center := targets[0].position
			for _, e := range es {
				if len(targets) >= int(r.b["attack@max_target"]) {
					break
				}
				if clemntLive(e) && !e.spec.IsFlying && e != targets[0] && math.Hypot(e.position[0]-center[0], e.position[1]-center[1]) <= 1.1 {
					targets = append(targets, e)
				}
			}
		case 3:
			ratio = r.b["attack@ep_damage_ratio"]
		}
	}
	for _, e := range targets {
		dealt := r.physical(o, e, power, o.atkScale())
		if ratio > 0 && dealt > 0 {
			e.applyElementDamage(elemWater, dealt*ratio, o, t)
		}
	}
	if o.skillActive && r.slot == 1 {
		deactivate(o)
	} else {
		spOnAttack(o)
	}
	return true
}

// PRTS 克莱门莎 / 风暴眼 and 与海为敌 notes supply projectile geometry
// and cadence absent from skill_table. The S2 scale comes from the selected
// skill level. audio_trigger_cnt is audio metadata, not the number of hits.
func (clemntHandler) OnSkillActivate(o *operator, t float64, _ bool, _ *Verdict) {
	r, ok := getOperatorState[clemntRuntime](o)
	if !ok {
		return
	}
	r.start = t
	switch r.slot {
	case 2:
		r.mass = r.b["attack@max_passenger_mass"]
		r.moving = true
		r.distance = 3
		r.pulses = 0
		origin := cellOf(o.cell)
		for i := 1; i <= 3; i++ {
			c := [2]int{origin[0] + i*r.facing[0], origin[1] + i*r.facing[1]}
			if inCells(r.holes, c) || len(r.walk) > 0 && !inCells(r.walk, c) {
				r.distance = float64(i) - .5 - .4
				break
			}
		}
	case 3:
		r.marks = make(map[*enemy]float64)
	}
}
func (r *clemntRuntime) release() {
	for _, e := range r.passengers {
		reconnectRoute(e)
		e.clemntCarried = false
		e.offMap = false
	}
	r.passengers = nil
	r.moving = false
}
func (r *clemntRuntime) clearSlow() {
	for _, e := range r.slowed {
		e.clemntSlow = 0
	}
	r.slowed = r.slowed[:0]
}
func (clemntHandler) OnSkillDeactivate(o *operator) {
	if r, ok := getOperatorState[clemntRuntime](o); ok {
		r.release()
		r.clearSlow()
		r.marks = nil
		// Bombardments already launched finish after the last round.
	}
}
func (clemntHandler) OnExit(o *operator, _ float64, _ *Verdict) {
	if o.skillActive {
		deactivate(o)
	}
	if r, ok := getOperatorState[clemntRuntime](o); ok {
		r.release()
		r.clearSlow()
		r.shots = nil
		r.marks = nil
	}
	setOperatorState(o, nil)
}

func (r *clemntRuntime) storm(o *operator, es []*enemy, t float64) {
	elapsed := t - r.start
	travel := math.Min(r.distance, 2*elapsed)
	dx, dy := float64(r.facing[0]), float64(r.facing[1])
	x, y := o.cell[0]+travel*dx, o.cell[1]+travel*dy
	if r.moving {
		for _, e := range es {
			if len(r.passengers) >= int(r.b["attack@max_passenger_cnt"]) {
				break
			}
			if !clemntLive(e) || e.spec.IsFlying || e.weight() > r.mass || math.Abs(e.position[0]-x) > .55 || math.Abs(e.position[1]-y) > .55 {
				continue
			}
			if clemntImmune(e) {
				continue
			}
			r.mass -= e.weight()
			if b := e.blockedBy; b != nil {
				b.blocking = slices.DeleteFunc(b.blocking, func(other *enemy) bool { return other == e })
				e.blockedBy = nil
			}
			e.offMap = true
			e.clemntCarried = true
			r.passengers = append(r.passengers, e)
		}
		for _, e := range r.passengers {
			if (e.position[0]-x)*dx+(e.position[1]-y)*dy < 0 {
				e.position = [2]float64{x, y}
			}
		}
		if travel < r.distance {
			return
		}
		r.release()
	}
	r.clearSlow()
	for _, e := range es {
		if clemntLive(e) && math.Hypot(e.position[0]-x, e.position[1]-y) <= 1.5 {
			e.clemntSlow = r.b["attack@move_speed"]
			r.slowed = append(r.slowed, e)
		}
	}
	for elapsed-r.distance/2+1e-9 >= float64(r.pulses+1) {
		r.pulses++
		for _, e := range r.slowed {
			if clemntLive(e) {
				r.physical(o, e, o.atk(), r.b["attack@physical_atk_scale"])
				e.applyElementDamage(elemWater, r.b["attack@water_element"], o, t)
			}
		}
	}
}

func clemntMark(o *operator, e *enemy, t float64) {
	if r, ok := getOperatorState[clemntRuntime](o); ok && r.marks != nil && clemntLive(e) && !e.spec.IsFlying && enemySelectableByOperator(e, selAbility) {
		duration := r.b["ep_break_duration"]
		if e.elemBursts[elemWater].attacker == o {
			duration = r.b["attack@ep_break_duration"]
		}
		r.marks[e] = t + duration
	}
}

func (r *clemntRuntime) bombard(o *operator, es []*enemy, t float64) {
	keep := r.shots[:0]
	for _, shot := range r.shots {
		age := t - shot.start
		for shot.hits < 3 && age+1e-9 >= float64(shot.hits+1) {
			shot.hits++
			for _, e := range es {
				if !clemntLive(e) || e.spec.IsFlying {
					continue
				}
				c := cellOf(e.position)
				if math.Abs(float64(c[0]-shot.cell[0]))+math.Abs(float64(c[1]-shot.cell[1])) > 1 {
					continue
				}
				power := o.atk()
				r.physical(o, e, power, r.b["s3_atk_scale"])
				if e.alive() {
					e.takeTyped(resolveElementDamage(power*r.b["ep_damage_scale"], e.spec.EpResistance), "ELEMENT", o, false)
				}
			}
		}
		if age < r.b["projectile_life_time"] {
			keep = append(keep, shot)
		}
	}
	r.shots = keep
	if !o.skillActive || o.ammoLeft <= 0 || len(r.marks) == 0 {
		return
	}
	// Iterate spawn order, never map order, to break equal-distance ties.
	best := math.Inf(1)
	var center [2]int
	for _, e := range es {
		until, ok := r.marks[e]
		if !ok {
			continue
		}
		if !clemntLive(e) || t >= until {
			delete(r.marks, e)
			continue
		}
		c := cellOf(e.position)
		if slices.ContainsFunc(r.shots, func(s clemntShot) bool { return s.cell == c }) {
			continue
		}
		d := math.Hypot(float64(c[0])-o.cell[0], float64(c[1])-o.cell[1])
		if d < best {
			best = d
			center = c
		}
	}
	if math.IsInf(best, 1) {
		return
	}
	for e := range r.marks {
		if cellOf(e.position) == center {
			delete(r.marks, e)
		}
	}
	r.shots = append(r.shots, clemntShot{cell: center, start: t})
	o.ammoLeft--
	if o.ammoLeft == 0 {
		deactivate(o)
	}
}
func (clemntHandler) Tick(ops []*operator, es []*enemy, _, t float64, _ *Spec, _ *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != clemntID || !o.alive() {
			continue
		}
		r, ok := getOperatorState[clemntRuntime](o)
		if !ok {
			continue
		}
		if r.slot == 2 && o.skillActive {
			r.storm(o, es, t)
		}
		if r.slot == 3 {
			r.bombard(o, es, t)
		}
	}
}

// isolateImmune is retained in raw enemy layers even where the generic
// immunity map only materializes teleportImmune.
func clemntImmune(e *enemy) bool {
	if e.abnormalFlags()&flagSelfBind != 0 || e.spec.Immunities["teleportImmune"] || e.spec.Immunities["isolateImmune"] {
		return true
	}
	immune := false
	for _, src := range e.spec.RawSources {
		var layer struct {
			Attributes struct{ IsolateImmune json.RawMessage }
		}
		if json.Unmarshal(src.Raw, &layer) == nil {
			if raw, ok := unwrapCell(layer.Attributes.IsolateImmune); ok {
				_ = json.Unmarshal(raw, &immune)
			}
		}
	}
	return immune
}
