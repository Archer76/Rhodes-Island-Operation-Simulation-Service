package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	aphrisCharID    = "char_4229_aphris"
	aphrisModuleID  = "uniequip_002_aphris"
	aphrisToken     = "token_10070_aphris_pc"
	aphrisSourceKey = "aphris_4229_source"
)

type aphrisHandler struct{}

func init() {
	core.RegisterImplementedOperator(aphrisCharID, "谬因")
	registerOperatorHandler(aphrisHandler{})
}

func (aphrisHandler) CharID() string { return aphrisCharID }

var aphrisClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{aphrisModuleID: true},
	TalentKeys:     map[string]bool{"atk": true, "cnt": true, "magic_resist_penetrate_fixed": true},
	SkillKeys: map[int]map[string]bool{
		1: {"atk": true},
		2: {"atk_scale": true, "interval": true},
		3: {"atk": true, "attack@atk_scale": true, "attack@extra_atk_scale": true, "attack@extra_sluggish": true, "attack@max_times": true, "attack@origin_sluggish": true, "attack@trigger_time": true, "base_attack_time": true, "charge_time": true, "mode_default": true, "mode_down": true, "token_recharge_cnt": true},
	},
}

// The shared gate treats module talents as operator talents. Keep the token
// override and both attribute boards separate so keys cannot migrate between them.
var aphrisModuleKeys = map[string]bool{"atk": true, "cnt": true, "duration": true}

type aphrisConfig struct {
	slot, count, cost, reach                  int
	direction                                 string
	lifetime, cooldown, relayATK, penetration float64
	atk, scale, interval, charge, deltaTime   float64
	slow, extraSlow, extraScale               float64
	ammo, extraTokens, maxExtras              int
}

func aphrisDecode(src *PluginSourceSpec) (aphrisConfig, error) {
	c := aphrisConfig{scale: 1}
	invalid := fmt.Errorf("aphris: invalid operator, skill or relay evidence")
	if src == nil || !src.ConsumerImplemented || src.CharID != aphrisCharID || src.Elite < 0 || src.Elite > 2 ||
		src.Slot < 1 || src.Slot > 3 || src.OperatorSkill == nil || src.SkillID != fmt.Sprintf("skchr_aphris_%d", src.Slot) || src.OperatorSkill.ID != src.SkillID || src.OperatorSkill.Level != src.SkillLevel {
		return c, invalid
	}
	c.slot, c.direction = src.Slot, src.Direction
	c.reach = 4
	if src.Elite > 0 {
		c.reach++
	}
	var token struct {
		Phases []struct {
			AttributesKeyFrames []struct {
				Data struct {
					Cost        int
					RespawnTime float64
				}
			}
		}
		Talents []struct{ Candidates []json.RawMessage }
	}
	if json.Unmarshal(src.Evidence[aphrisToken], &token) != nil || len(token.Phases) <= src.Elite || len(token.Talents) != 1 || len(token.Talents[0].Candidates) <= src.Elite {
		return c, invalid
	}
	frames := token.Phases[src.Elite].AttributesKeyFrames
	if len(frames) == 0 {
		return c, invalid
	}
	c.cost, c.cooldown = frames[0].Data.Cost, frames[0].Data.RespawnTime
	relay, _, _ := extractRawBlackboardMap(token.Talents[0].Candidates[src.Elite])
	if len(relay) != 1 || relay["duration"] <= 0 {
		return c, fmt.Errorf("aphris: unexpected relay talent %v", relay)
	}
	c.lifetime = relay["duration"]
	for _, tal := range src.Talents {
		b, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			c.count, c.relayATK = int(b["cnt"]), b["atk"]
		case 1:
			c.penetration = b["magic_resist_penetrate_fixed"]
		default:
			return c, invalid
		}
	}
	if c.count != 1 || c.cost <= 0 || c.cooldown <= 0 || (src.Elite > 0 && c.relayATK <= 0) || (src.Elite == 2 && c.penetration <= 0) {
		return c, invalid
	}

	if src.ModuleID != "" {
		if src.ModuleID != aphrisModuleID || src.Module == nil || src.Module.ID != src.ModuleID || src.ModuleLevel < 1 || src.ModuleLevel > 3 || src.ModuleLevel != src.Module.Level || len(src.ModuleTraitOverride) == 0 {
			return c, invalid
		}
		type attr struct {
			Key   string
			Value float64
		}
		var mod struct {
			AttributeBlackboard      []attr
			TokenAttributeBlackboard map[string][]attr
		}
		if json.Unmarshal(src.Module.Raw, &mod) != nil || len(mod.AttributeBlackboard) != 3 {
			return c, invalid
		}
		// cost, max_hp and atk are already applied by CalculateOperator.
		for _, v := range mod.AttributeBlackboard {
			switch v.Key {
			case "cost", "max_hp", "atk":
			default:
				return c, fmt.Errorf("aphris: unknown module attribute %s", v.Key)
			}
		}
		for id, attrs := range mod.TokenAttributeBlackboard {
			if id != aphrisToken || len(attrs) != 1 || attrs[0].Key != "respawn_time" {
				return c, fmt.Errorf("aphris: unexpected token attributes %s %v", id, attrs)
			}
			c.cooldown += attrs[0].Value
		}
		if (src.ModuleLevel == 3) != (len(mod.TokenAttributeBlackboard) > 0) {
			return c, invalid
		}
		var ownerUpgrade, tokenUpgrade bool
		for _, mt := range src.ModuleTalentOverrides {
			b, _, _ := extractRawBlackboardMap(mt)
			switch {
			case len(b) == 2 && b["cnt"] == 1 && b["atk"] > 0:
				c.count, c.relayATK = int(b["cnt"]), b["atk"]
				ownerUpgrade = true
			case len(b) == 1 && b["duration"] > 0:
				c.lifetime = b["duration"]
				tokenUpgrade = true
			default:
				return c, invalid
			}
		}
		if ownerUpgrade != (src.ModuleLevel >= 2) || tokenUpgrade != ownerUpgrade {
			return c, invalid
		}
	} else if src.Module != nil || len(src.ModuleTalentOverrides) != 0 || src.ModuleLevel != 0 {
		return c, invalid
	}

	b, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
	for k := range aphrisClaim.SkillKeys[c.slot] {
		if _, ok := b[k]; !ok {
			return c, fmt.Errorf("aphris: missing %s", k)
		}
	}
	c.atk = b["atk"]
	switch c.slot {
	case 1:
		if c.atk <= 0 {
			return c, invalid
		}
	case 2:
		c.interval, c.scale = b["interval"], b["atk_scale"]
		if c.interval*gameLogicFPS < 1 || c.scale <= 0 {
			return c, invalid
		}
	case 3:
		// Only this prefab mode pair is supported by the S3 runtime.
		if b["mode_default"] != 2 || b["mode_down"] != 3 {
			return c, invalid
		}
		c.charge, c.deltaTime = b["charge_time"], b["base_attack_time"]
		c.extraTokens, c.ammo, c.maxExtras = int(b["token_recharge_cnt"]), int(b["attack@trigger_time"]), int(b["attack@max_times"])
		c.scale, c.extraScale = b["attack@atk_scale"], b["attack@extra_atk_scale"]
		c.slow, c.extraSlow = b["attack@origin_sluggish"], b["attack@extra_sluggish"]
		if c.maxExtras != 1 || c.ammo <= 0 || c.charge <= 0 || c.extraTokens <= 0 || c.scale <= 0 || c.extraScale <= 0 || c.slow <= 0 || c.extraSlow <= 0 || c.deltaTime >= 0 || c.atk <= 0 {
			return c, invalid
		}
	}
	return c, nil
}

func (aphrisHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	src, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	chars, err := cachedExcelRawRecords("aphris", "character_table", aphrisToken)
	if err != nil {
		return err
	}
	src.Evidence[aphrisToken] = chars[aphrisToken]
	// The panel calculator unconditionally folds talent ATK into Total. Recover
	// the pre-talent panel from its components before binding the active profile.
	out.ATK = 0
	for _, part := range []map[string]any{st.Base, st.TrustBonus, st.PotentialBonus, st.ModuleBonus} {
		n, _ := toFloat(part["atk"])
		out.ATK += n
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, aphrisSourceKey, src)
}

func (aphrisHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, p *Profile) error {
	src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, aphrisSourceKey)
	if err != nil {
		return err
	}
	c, err := aphrisDecode(src)
	if err != nil {
		// Preserve the raw evidence so BuildGaps can report it.
		return nil
	}
	sk.Infinite, sk.Ammo = c.slot != 2, c.ammo
	p.ATK, p.AtkScale, p.DamageType = out.ATK*(1+c.atk), c.scale, "MAGIC"
	p.HitCount, p.FinalHitScale, p.TargetRange = 1, nil, nil
	p.Interval = out.AttackInterval + c.deltaTime
	if out.AttackTiming != nil {
		a := *out.AttackTiming
		a.BaseAttackTime += c.deltaTime
		p.AttackTiming = &a
		p.Interval = timingInterval(&a, 0)
	}
	if c.slot == 2 {
		p.Interval = c.interval
		p.AttackTiming = nil
	}
	return nil
}

func aphrisGaps(src *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	if src == nil {
		return pluginAuditGaps(nil, name, i, true, aphrisClaim)
	}
	base := *src
	base.ModuleTalentOverrides = nil
	gaps := pluginAuditGaps(&base, name, i, true, aphrisClaim)
	if len(src.ModuleTalentOverrides) > 0 {
		module := PluginSourceSpec{CharID: src.CharID, ModuleID: src.ModuleID, ModuleTalentOverrides: src.ModuleTalentOverrides}
		claim := aphrisClaim
		claim.TalentKeys = aphrisModuleKeys
		gaps = append(gaps, pluginAuditGaps(&module, name, i, false, claim)...)
	}
	if _, err := aphrisDecode(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{ID: "aphris.invalid_source", CharID: aphrisCharID, Operator: name, Instance: i, Source: "operator_spec", Status: "unimplemented", Reason: err.Error()})
	}
	return gaps
}

func (aphrisHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, aphrisSourceKey)
	return aphrisGaps(src, out.Name, row.PlanIdx), true
}
func (aphrisHandler) RemainingGaps(op OperatorSpec, i int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, aphrisSourceKey)
	return aphrisGaps(src, op.Name, i)
}

// Relays occupy a tile but are isolated, invulnerable, non-blocking and
// untargetable. Keep them off the combatant list and local to one deployment.
type aphrisRelay struct {
	cell, step [2]int
	expires    float64
}
type aphrisRuntime struct {
	cfg                     aphrisConfig
	owner                   *operator
	relays                  []aphrisRelay
	ready                   []float64 // serial recharge queue
	started, nextPulse, now float64
	path                    [][2]int
	firstTurn               int
	deployable              [][2]int
	bounds                  [2]int
	facing                  map[*operator][2]int
}

func (aphrisHandler) OnDeploy(op *operator, spec *Spec, t float64, _ *Verdict) error {
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, aphrisSourceKey)
	if err != nil {
		return err
	}
	c, err := aphrisDecode(src)
	if err != nil {
		return err
	}
	r := &aphrisRuntime{cfg: c, owner: op, now: t, deployable: src.DeployableAllCells}
	if spec != nil && spec.Stage != "" {
		if stage, err := LoadStage(spec.Stage); err == nil && len(stage.Map.Tiles) > 0 {
			r.bounds = [2]int{stage.Map.Width, stage.Map.Height}
			r.deployable = append(stage.Map.MeleeSpots(), stage.Map.RangedSpots()...)
		}
	}
	setOperatorState(op, r)
	r.trace(nil, nil)
	return nil
}

func (r *aphrisRuntime) active(slot int) bool { return r.owner.skillActive && r.cfg.slot == slot }
func (r *aphrisRuntime) relayAt(cell [2]int) int {
	for i, v := range r.relays {
		if v.cell == cell {
			return i
		}
	}
	return -1
}

// Every relay and skill offset is an integral number of logic frames.
// Add on that grid to avoid a one-frame delay at fractional deployment times.
func aphrisAfter(t, seconds float64) float64 {
	return (math.Round(t*gameLogicFPS) + math.Round(seconds*gameLogicFPS)) / gameLogicFPS
}

func (r *aphrisRuntime) remove(i int, t float64, v *Verdict) {
	r.relays = slices.Delete(r.relays, i, i+1)
	start := t
	if n := len(r.ready); n > 0 {
		start = math.Max(start, r.ready[n-1])
	}
	r.ready = append(r.ready, aphrisAfter(start, r.cfg.cooldown))
	if v != nil {
		v.Events = append(v.Events, Event{T: t, Kind: "entity_retreat", Who: "中继器"})
	}
}
func (r *aphrisRuntime) advance(t float64, v *Verdict) {
	r.now = t
	if !r.active(1) && !r.active(3) {
		for i := 0; i < len(r.relays); {
			if t >= r.relays[i].expires {
				r.remove(i, r.relays[i].expires, v)
			} else {
				i++
			}
		}
	}
	for len(r.ready) > 0 && t >= r.ready[0] {
		r.ready = r.ready[1:]
	}
}

func (aphrisHandler) OnEntityDeploy(ctx *EntityDeployContext, op *operator, d EntityDeploySpec) (bool, error) {
	r, ok := getOperatorState[aphrisRuntime](op)
	if !ok || !op.alive() {
		return true, fmt.Errorf("aphris: relay without owner")
	}
	r.advance(ctx.T, ctx.Verdict)
	limit := r.cfg.count
	if r.active(3) {
		limit += r.cfg.extraTokens
	}
	if len(r.relays)+len(r.ready) >= limit {
		ctx.RecordRejection("中继器", "无可用中继器")
		return true, nil
	}
	cell := d.Position
	occupied := cell == cellOf(op.cell) || r.relayAt(cell) >= 0
	if ctx.Ops != nil {
		for _, ally := range *ctx.Ops {
			if ally != nil && ally.alive() && cellOf(ally.cell) == cell {
				occupied = true
				break
			}
		}
	}
	if occupied || cell[0] < 0 || cell[1] < 0 || (len(r.deployable) > 0 && !inCells(r.deployable, cell)) || (d.TokenKey != "" && d.TokenKey != aphrisToken) || !slices.Contains([]string{"Left", "Right", "Down", "Up"}, d.Direction) {
		ctx.RecordRejection("中继器", "部署位置、方向或召唤物无效")
		return true, nil
	}
	if !ctx.SpendCost(r.cfg.cost) {
		ctx.RecordCostDenied("中继器", r.cfg.cost)
		return true, nil
	}
	r.relays = append(r.relays, aphrisRelay{cell, facingVector(d.Direction), aphrisAfter(ctx.T, r.cfg.lifetime)})
	ctx.RecordEvent("entity_deploy", "中继器")
	if !r.active(2) {
		r.trace(nil, nil)
	}
	return true, nil
}

func (aphrisHandler) OnSkillActivate(op *operator, t float64, _ bool, v *Verdict) {
	r, ok := getOperatorState[aphrisRuntime](op)
	if !ok {
		return
	}
	r.started, r.nextPulse, r.now = t, t, t
	if r.active(3) {
		for len(r.relays) > 0 {
			r.remove(0, t, v)
		}
		r.ready = nil
		r.trace(nil, nil)
	}
}
func (aphrisHandler) OnSkillDeactivate(op *operator) {
	r, ok := getOperatorState[aphrisRuntime](op)
	if !ok {
		return
	}
	if r.cfg.slot == 3 {
		var v *Verdict
		if op.sim != nil {
			v = op.sim.verdict
			if op.sim.time != nil {
				r.now = *op.sim.time
			}
		}
		for len(r.relays) > 0 {
			r.remove(0, r.now, v)
		}
		if len(r.ready) > r.cfg.count {
			r.ready = r.ready[:r.cfg.count]
		}
	}
	r.trace(nil, nil)
}

func (aphrisHandler) OnExit(op *operator, t float64, v *Verdict) {
	if r, ok := getOperatorState[aphrisRuntime](op); ok {
		for len(r.relays) > 0 {
			r.remove(0, t, v)
		}
		setOperatorState(op, nil)
	}
}

func (aphrisHandler) ModifyATK(op *operator, cur float64) float64 {
	if r, ok := getOperatorState[aphrisRuntime](op); ok && op.alive() && len(r.relays) > 0 {
		return cur + op.spec.ATK*r.cfg.relayATK
	}
	return cur
}

func aphrisFacingGap(op *operator) error {
	return &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{{ID: "aphris.beam.ally_direction", CharID: aphrisCharID, Operator: op.spec.Name, Status: "unimplemented", Source: "operator_spec", Reason: "S2 beam reached an ally without an unambiguous deployment direction"}}}
}

// Older wire specs may only carry an oriented attack footprint. Use it
// only if its axis is unambiguous. Never guess a turn for a symmetric range.
func (r *aphrisRuntime) allyStep(op *operator) ([2]int, error) {
	if step, ok := r.facing[op]; ok {
		return step, nil
	}
	var step [2]int
	switch s := &op.spec; {
	case s.Chen3Source != nil && s.Chen3Source.Direction != "":
		step = facingVector(s.Chen3Source.Direction)
	case s.LingSource != nil && s.LingSource.Direction != "":
		step = facingVector(s.LingSource.Direction)
	case s.Sbell2Source != nil && s.Sbell2Source.Direction != "":
		step = facingVector(s.Sbell2Source.Direction)
	case s.UlpiaSource != nil && s.UlpiaSource.Direction != "":
		step = facingVector(s.UlpiaSource.Direction)
	}
	for _, raw := range op.spec.CustomSources {
		var src struct{ Direction string }
		if json.Unmarshal(raw, &src) == nil && src.Direction != "" {
			if step != [2]int{} && step != facingVector(src.Direction) {
				return step, aphrisFacingGap(op)
			}
			step = facingVector(src.Direction)
		}
	}
	if step == [2]int{} {
		var x, y int
		for _, cell := range op.spec.Range {
			x += cell[0] - op.spec.Cell[0]
			y += cell[1] - op.spec.Cell[1]
		}
		switch {
		case y == 0 && x > 0:
			step = [2]int{1, 0}
		case y == 0 && x < 0:
			step = [2]int{-1, 0}
		case x == 0 && y > 0:
			step = [2]int{0, 1}
		case x == 0 && y < 0:
			step = [2]int{0, -1}
		default:
			return step, aphrisFacingGap(op)
		}
	}
	if r.facing == nil {
		r.facing = make(map[*operator][2]int)
	}
	r.facing[op] = step
	return step, nil
}

// Trace ordered, absolute tiles. A relay spends the distance to its tile,
// then extends the remaining distance by two. Revisiting a tile ends the ray.
func (r *aphrisRuntime) trace(ops []*operator, enemies []*enemy) error {
	cell := cellOf(r.owner.cell)
	step := facingVector(r.cfg.direction)
	r.path = append(r.path[:0], cell)
	r.firstTurn = -1
	beam := r.active(2)
	bounds := r.bounds
	if beam && bounds == [2]int{} {
		// Mapless specs have no targets or turns beyond their occupied rectangle.
		expand := func(p [2]int) { bounds[0] = max(bounds[0], p[0]+1); bounds[1] = max(bounds[1], p[1]+1) }
		expand(cell)
		for _, v := range r.relays {
			expand(v.cell)
		}
		for _, o := range ops {
			if o != nil {
				expand(cellOf(o.cell))
			}
		}
		for _, e := range enemies {
			if e != nil {
				expand(cellOf(e.position))
			}
		}
	}
	for left := r.cfg.reach; beam || left > 0; left-- {
		cell = [2]int{cell[0] + step[0], cell[1] + step[1]}
		if cell[0] < 0 || cell[1] < 0 || (bounds[0] > 0 && (cell[0] >= bounds[0] || cell[1] >= bounds[1])) || inCells(r.path, cell) {
			break
		}
		r.path = append(r.path, cell)
		if i := r.relayAt(cell); i >= 0 {
			step = r.relays[i].step
			left += 2
			if r.firstTurn < 0 {
				r.firstTurn = len(r.path) - 1
			}
		} else if beam {
			for _, a := range ops {
				if a == nil || !a.alive() || a.isSummon || a == r.owner || cellOf(a.cell) != cell {
					continue
				}
				var err error
				step, err = r.allyStep(a)
				if err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func (aphrisHandler) TargetRange(op *operator) ([][2]int, bool) {
	if r, ok := getOperatorState[aphrisRuntime](op); ok {
		// targetRange applies the displacement offset itself.
		if op.rangeOffset != [2]int{} {
			cells := slices.Clone(r.path)
			for i := range cells {
				cells[i][0] -= op.rangeOffset[0]
				cells[i][1] -= op.rangeOffset[1]
			}
			return cells, true
		}
		return r.path, true
	}
	return nil, false
}

func (r *aphrisRuntime) penetration(op *operator) float64 {
	if r.cfg.penetration > 0 && r.owner.alive() && !op.isSummon && inCells(r.path, cellOf(op.cell)) {
		return r.cfg.penetration
	}
	return 0
}

func (r *aphrisRuntime) due(t float64, normal bool) bool {
	if r.active(2) {
		if t < r.nextPulse {
			return false
		}
		for r.nextPulse <= t {
			r.nextPulse = aphrisAfter(r.nextPulse, r.cfg.interval)
		}
		return true
	}
	return normal && !(r.active(3) && t < aphrisAfter(r.started, r.cfg.charge))
}

func (r *aphrisRuntime) redirected(e *enemy) bool {
	return r.firstTurn >= 0 && slices.Index(r.path, cellOf(e.position)) > r.firstTurn
}
func (aphrisHandler) OnHitEnemy(op *operator, e *enemy, _ float64, _ float64, _ []*enemy, _ *Verdict) {
	if r, ok := getOperatorState[aphrisRuntime](op); ok && r.active(3) {
		slow := r.cfg.slow
		if r.redirected(e) {
			slow += r.cfg.extraSlow
		}
		e.sluggishTimer = math.Max(e.sluggishTimer, slow)
	}
}

func aphrisPrepare(ops []*operator, enemies []*enemy, t float64, v *Verdict) (*aphrisRuntime, error) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != aphrisCharID || !op.alive() {
			continue
		}
		if r, ok := getOperatorState[aphrisRuntime](op); ok {
			r.advance(t, v)
			return r, r.trace(ops, enemies)
		}
	}
	return nil, nil
}

func aphrisFilterStops(op *operator, q []SkillStopSpec, t float64) []SkillStopSpec {
	if r, ok := getOperatorState[aphrisRuntime](op); ok && op.alive() && (!r.active(3) || t < aphrisAfter(r.started, r.cfg.charge)) {
		return slices.DeleteFunc(q, func(s SkillStopSpec) bool { return s.Time <= t && s.Operator == op.spec.Name })
	}
	return q
}

func aphrisOccupied(op *operator, cell [2]int, t float64, v *Verdict) bool {
	if r, ok := getOperatorState[aphrisRuntime](op); ok && op.alive() {
		r.advance(t, v)
		return r.relayAt(cell) >= 0
	}
	return false
}

func aphrisRecall(op *operator, t float64, v *Verdict) bool {
	if r, ok := getOperatorState[aphrisRuntime](op); ok && op.alive() && len(r.relays) > 0 {
		r.remove(0, t, v)
		return true
	}
	return false
}

// AttackActionOverride handlers compute damage with enemy.res() themselves.
// Scope penetration to that action and suspend it during damage callbacks,
// which may start a different operator's attack.
type aphrisAllyAttack struct {
	AttackActionOverride
	pen float64
}

func (a aphrisAllyAttack) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power, t float64, v *Verdict) bool {
	ctx := op.sim
	previous := ctx.aphrisAttackPen
	ctx.aphrisAttackPen = a.pen
	defer func() { ctx.aphrisAttackPen = previous }()
	return a.AttackActionOverride.PerformAttack(op, ops, enemies, power, t, v)
}
