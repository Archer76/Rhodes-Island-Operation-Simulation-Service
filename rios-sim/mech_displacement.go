package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"rios-sim/mechanisms"
	"rios-sim/num"
)

// mech_displacement.go: Generic displacement mechanism family consumer (推拉与自身位移).
//
// Builds on the M-X2 physics primitives in displacement.go (applyPush, applyPull,
// applyAttract, stepEnemyDisplacement, reconnectRoute, saveRelocateOrigin,
// relocateOperator, returnOperatorToOrigin) and provides:
//   1. Source-aware zero-approximation parser (ParseMechDisplacementSpec) for
//      force / base_force_level / force_level blackboard keys and displacement
//      description semantics (push, pull, self-move, return-to-initial-position).
//   2. PRTS force-tier vs enemy-weight resolution, direction vector calculation,
//      terrain/pit/hole boundary helpers, and enemy push/pull/attract consumers.
//   3. Terrain-bounded operator self-movement and return-to-initial-position
//      consumers with occupied-cell, hole-cell, and death safety.
//   4. Battle-loop hook functions ready to be wired into skill.go, sim.go,
//      buildspec.go, and mechanism_gaps.go / mechanism_semantics.go.
//
// WIRING HOOKS (for integration step after parallel workers finish):
//   - wire.go (SkillSpec / OperatorSpec):
//       Add `Displacement *MechDisplacementSpec` to SkillSpec (or OperatorSpec).
//   - buildspec.go:
//       Populate `SkillSpec.Displacement` via ParseMechDisplacementSpec when
//       building an operator skill.
//   - mechanism_gaps.go (skillMechanismGaps / talentMechanismGaps):
//       Call `spec, keys, semOK := ParseMechDisplacementSpec(...)`.
//       Mark each key in `keys` as consumed when `spec.HasEnemyDisp()`.
//       Filter semantic gaps using `MechDisplacementClaimsGap(g, spec, keys, semOK)`.
//   - skill.go (activate):
//       If `sk.Displacement != nil`, call:
//         `MechDispOnSkillActivate(op, sk.Displacement, dir, enemies, op.sim, deployable, t, verdict)`
//   - skill.go (deactivate):
//       If `op.spec.Skill != nil && op.spec.Skill.Displacement != nil`, call:
//         `MechDispOnSkillDeactivate(op, op.spec.Skill.Displacement, t, verdict)`
//   - sim.go (operatorsAttackMode, on hit enemy):
//       If `op.skillActive && op.spec.Skill != nil && op.spec.Skill.Displacement != nil`, call:
//         `MechDispOnHitEnemy(op, op.spec.Skill.Displacement, dir, target, t, verdict)`
//   - sim.go / status_kernels_sim.go (frame 3 enemy movement):
//       Already wired via `stepEnemyMotion -> stepEnemyDisplacement`; callers may
//       also invoke `StepMechDisplacement(e, dt, t, ctx, verdict)` directly.

// MechDispKind classifies the enemy displacement action.
type MechDispKind string

const (
	MechDispNone    MechDispKind = ""
	MechDispPush    MechDispKind = "push"
	MechDispPull    MechDispKind = "pull"
	MechDispAttract MechDispKind = "attract"
)

// MechDispDirMode specifies how the displacement direction vector is computed.
type MechDispDirMode string

const (
	// MechDispDirFacing pushes along the operator's facing vector.
	MechDispDirFacing MechDispDirMode = "facing"
	// MechDispDirRadial pushes radially away from the operator's cell (origin -> enemy).
	MechDispDirRadial MechDispDirMode = "radial"
	// MechDispDirPullToSelf pulls enemies toward the operator's current cell.
	MechDispDirPullToSelf MechDispDirMode = "pull_to_self"
	// MechDispDirPullToTarget pulls enemies toward an explicit anchor coordinate.
	MechDispDirPullToTarget MechDispDirMode = "pull_to_target"
)

// MechDispTrigger specifies when enemy displacement fires in the battle loop.
type MechDispTrigger string

const (
	MechDispTriggerNone            MechDispTrigger = ""
	MechDispTriggerOnHit           MechDispTrigger = "on_hit"
	MechDispTriggerOnSkillActivate MechDispTrigger = "on_skill_activate"
)

// MechSelfDispSpec configures operator self-movement and return-to-initial-position.
type MechSelfDispSpec struct {
	MoveOnActivate    bool `json:"move_on_activate,omitempty"`
	ReturnOnEnd       bool `json:"return_on_end,omitempty"`
	MaxForwardSteps   int  `json:"max_forward_steps,omitempty"`
	StopAtEnemy       bool `json:"stop_at_enemy,omitempty"`
	RequireDeployable bool `json:"require_deployable,omitempty"`
}

// MechDisplacementSpec is the battle-ready displacement payload parsed from
// skill/talent/trait blackboard keys and description text.
type MechDisplacementSpec struct {
	Kind       MechDispKind     `json:"kind,omitempty"`
	DirMode    MechDispDirMode  `json:"dir_mode,omitempty"`
	Trigger    MechDispTrigger  `json:"trigger,omitempty"`
	ForceKey   string           `json:"force_key,omitempty"`
	ForceLevel float64          `json:"force_level"`
	HasForce   bool             `json:"has_force,omitempty"`
	ForceBonus float64          `json:"force_bonus,omitempty"`
	Self       MechSelfDispSpec `json:"self,omitempty"`
}

// HasEnemyDisp reports whether this spec has an active enemy push/pull/attract consumer.
func (s MechDisplacementSpec) HasEnemyDisp() bool {
	return s.Kind != MechDispNone && (s.HasForce || s.Kind == MechDispAttract)
}

// HasSelfDisp reports whether this spec has an active self-move or return-to-origin consumer.
func (s MechDisplacementSpec) HasSelfDisp() bool {
	return s.Self.MoveOnActivate || s.Self.ReturnOnEnd
}

// EffectiveForceLevel returns the total force level before subtracting enemy weight.
func (s MechDisplacementSpec) EffectiveForceLevel() float64 {
	return s.ForceLevel + s.ForceBonus
}

// MechDispForceResult summarizes the PRTS force-vs-weight calculation for inspection/testing.
type MechDispForceResult struct {
	ForceLevel  float64
	EnemyWeight float64
	Effective   float64 // forceLevel - enemyWeight
	V0          float64 // initial speed (cells/s)
	Friction    float64 // deceleration (cells/s^2)
	Distance    float64 // analytical unhindered travel distance v0^2/(2*friction)
	Duration    float64 // analytical travel duration v0/friction
	BreaksBlock bool
	Moves       bool
}

var (
	mechDispPushRe   = regexp.MustCompile(`推开|击退|推动|推力`)
	mechDispPullRe   = regexp.MustCompile(`拖拽|拉至|拉向|拉到|拉近|牵引`)
	mechDispSelfMove = regexp.MustCompile(`移动到`)
	mechDispReturnRe = regexp.MustCompile(`返回到初始|返回原(?:来)?位置`)
)

// isForceBlackboardKey reports whether a blackboard key represents a PRTS force level
// (matching mechanism_semantics.go:63-70: tail is "force", "base_force_level", or "force_level").
func isForceBlackboardKey(key string) bool {
	plain := strings.TrimPrefix(key, "$")
	tail := plain
	if i := strings.LastIndex(tail, "@"); i >= 0 {
		tail = tail[i+1:]
	}
	return tail == "force" || tail == "base_force_level" || tail == "force_level"
}

// ParseMechDisplacementSpec parses a skill/talent/trait's description and blackboard
// into a typed MechDisplacementSpec without approximations.
//
// Zero-approximation rules:
//   - Key existence is the evidence: force == 0 and force < 0 are valid PRTS force tiers.
//   - Push/pull is only claimed when an explicit force key exists AND the direction
//     (push vs pull) is unambiguous (not both push and pull in the same text, and not
//     displacement text with missing force key).
//   - Self-movement / return-to-origin is claimed when explicitly stated in description
//     without conflicting unparsed force keys.
func ParseMechDisplacementSpec(source, rawDesc string, bb map[string]any, duration *float64) (spec MechDisplacementSpec, claimedKeys []string, semanticClaimed bool) {
	protected := strings.ReplaceAll(rawDesc, "<替身>", "MECHANISM_SUBSTITUTE")
	text := mechanismText(strings.ReplaceAll(RenderDescription(protected, bb), "MECHANISM_SUBSTITUTE", "<替身>"))

	hasPush := mechDispPushRe.MatchString(text)
	hasPull := mechDispPullRe.MatchString(text)
	hasSelfMove := mechDispSelfMove.MatchString(text)
	hasReturn := mechDispReturnRe.MatchString(text)

	// Extract all numeric force keys in deterministic sorted order.
	var forceKeys []string
	for _, k := range mechanisms.Keys(bb) {
		if strings.HasPrefix(k, "$") {
			continue
		}
		if isForceBlackboardKey(k) {
			if _, ok := toFloat(bb[k]); ok {
				forceKeys = append(forceKeys, k)
			}
		}
	}

	// Resolve primary force key. Zero and negative values are real PRTS strengths.
	if len(forceKeys) == 1 {
		fk := forceKeys[0]
		fv, _ := toFloat(bb[fk])
		spec.ForceKey = fk
		spec.ForceLevel = fv
		spec.HasForce = true
	} else if len(forceKeys) > 1 {
		// Multiple force keys (e.g. base_force_level + force_level): only combine if
		// one is base_force_level and the other is a pure bonus/level, otherwise refuse
		// to guess.
		baseKey, bonusKey := "", ""
		for _, k := range forceKeys {
			plain := k
			if i := strings.LastIndex(plain, "@"); i >= 0 {
				plain = plain[i+1:]
			}
			if plain == "base_force_level" && baseKey == "" {
				baseKey = k
			} else if (plain == "force_level" || plain == "force") && bonusKey == "" {
				bonusKey = k
			}
		}
		if baseKey != "" && bonusKey != "" && len(forceKeys) == 2 {
			baseV, _ := toFloat(bb[baseKey])
			bonusV, _ := toFloat(bb[bonusKey])
			spec.ForceKey = baseKey
			spec.ForceLevel = baseV
			spec.ForceBonus = bonusV
			spec.HasForce = true
		}
	}

	enemyClaimed := false
	if hasPush && !hasPull && spec.HasForce {
		spec.Kind = MechDispPush
		spec.DirMode = MechDispDirFacing
		if strings.Contains(text, "周围") || strings.Contains(text, "向外") {
			spec.DirMode = MechDispDirRadial
		}
		enemyClaimed = true
	} else if hasPull && !hasPush && spec.HasForce {
		spec.Kind = MechDispPull
		spec.DirMode = MechDispDirPullToSelf
		enemyClaimed = true
	}

	if enemyClaimed {
		if duration != nil && *duration == 0 {
			spec.Trigger = MechDispTriggerOnSkillActivate
		} else {
			spec.Trigger = MechDispTriggerOnHit
		}
		claimedKeys = append(claimedKeys, forceKeys...)
	}

	selfClaimed := false
	if hasSelfMove || hasReturn {
		spec.Self.MoveOnActivate = hasSelfMove
		spec.Self.ReturnOnEnd = hasReturn
		spec.Self.RequireDeployable = true
		if hasSelfMove {
			spec.Self.StopAtEnemy = true
		}
		selfClaimed = true
	}

	// Determine whether the semantic displacement gap as a whole is completely covered.
	needsEnemy := hasPush || hasPull || len(forceKeys) > 0
	needsSelf := hasSelfMove || hasReturn
	if (needsEnemy || needsSelf) && (!needsEnemy || enemyClaimed) && (!needsSelf || selfClaimed) {
		semanticClaimed = true
	}

	return spec, claimedKeys, semanticClaimed
}

// MechDisplacementClaimsGap reports whether a displacement gap produced by
// semanticMechanismGaps is backed by a live MechDisplacementSpec consumer.
func MechDisplacementClaimsGap(g mechanisms.Gap, spec MechDisplacementSpec, claimedKeys []string, semanticClaimed bool) bool {
	if !strings.HasSuffix(g.ID, ".displacement") {
		return false
	}
	if !semanticClaimed {
		return false
	}
	if g.Key == "description" {
		return spec.HasEnemyDisp() || spec.HasSelfDisp()
	}
	for _, ck := range claimedKeys {
		if g.Key == ck {
			return spec.HasEnemyDisp()
		}
	}
	return false
}

// EvaluateMechDispForce computes the exact PRTS force-vs-weight kinematics using
// displacement.go's single-source-of-truth displacementKinematics.
func EvaluateMechDispForce(forceLevel, enemyWeight float64) MechDispForceResult {
	eff := forceLevel - enemyWeight
	v0, fric, breaksBlock, ok := displacementKinematics(eff)
	res := MechDispForceResult{
		ForceLevel:  forceLevel,
		EnemyWeight: enemyWeight,
		Effective:   eff,
		V0:          v0,
		Friction:    fric,
		BreaksBlock: breaksBlock,
		Moves:       ok,
	}
	if ok && fric > 0 {
		res.Distance = (v0 * v0) / (2.0 * fric)
		res.Duration = v0 / fric
	}
	return res
}

// MechDispResolveDirection resolves the operator's facing string, falling back
// to deriving facing from the operator's Range footprint when dir is empty.
func MechDispResolveDirection(op *operator, dir string) string {
	if dir != "" {
		return dir
	}
	if op == nil {
		return "Right"
	}
	return deriveDirectionFromRange(op.spec.Cell, op.spec.Range)
}

// MechDispDirectionFor computes the (origin, dir) vectors for pushing/pulling target
// from op under the specified direction mode.
func MechDispDirectionFor(op *operator, dir string, mode MechDispDirMode, target *enemy) (origin, vec [2]float64) {
	if op != nil {
		origin = op.cell
	}
	fv := facingVector(MechDispResolveDirection(op, dir))
	facingF := [2]float64{float64(fv[0]), float64(fv[1])}

	switch mode {
	case MechDispDirRadial:
		if target != nil {
			dx := target.position[0] - origin[0]
			dy := target.position[1] - origin[1]
			if num.Hypot(dx, dy) > 1e-9 {
				return origin, [2]float64{dx, dy}
			}
		}
		return origin, facingF
	case MechDispDirPullToSelf:
		if target != nil {
			return origin, [2]float64{origin[0] - target.position[0], origin[1] - target.position[1]}
		}
		return origin, [2]float64{-facingF[0], -facingF[1]}
	default:
		// MechDispDirFacing
		return origin, facingF
	}
}

// ApplyMechEnemyDisplacement applies a parsed MechDisplacementSpec (push/pull/attract)
// to a single enemy, respecting weight resistance, shift/attract immunities, and block break.
// Returns true if displacement velocity/state was actually imparted to the enemy.
func ApplyMechEnemyDisplacement(op *operator, target *enemy, spec MechDisplacementSpec, dir string, explicitTarget *[2]float64, weightDelta float64) bool {
	if target == nil || !target.alive() || target.leaked || target.offMap {
		return false
	}
	if !spec.HasEnemyDisp() {
		return false
	}
	force := spec.EffectiveForceLevel() - weightDelta

	switch spec.Kind {
	case MechDispPush:
		if target.isShiftImmune() {
			return false
		}
		res := EvaluateMechDispForce(force, target.weight())
		if !res.Moves || (!res.BreaksBlock && target.blockedBy != nil) {
			return false
		}
		origin, vec := MechDispDirectionFor(op, dir, spec.DirMode, target)
		applyPush(target, origin, vec, force, op)
		return target.disp != nil && target.disp.unbalanced

	case MechDispPull:
		if target.isShiftImmune() {
			return false
		}
		anchor := [2]float64{}
		if explicitTarget != nil {
			anchor = *explicitTarget
		} else if op != nil {
			anchor = op.cell
		}
		if num.Hypot(anchor[0]-target.position[0], anchor[1]-target.position[1]) <= 1e-6 {
			return false
		}
		res := EvaluateMechDispForce(force, target.weight())
		if !res.Moves || (!res.BreaksBlock && target.blockedBy != nil) {
			return false
		}
		applyPull(target, anchor, force, op)
		return target.disp != nil && target.disp.unbalanced

	case MechDispAttract:
		if target.isAttractImmune() {
			return false
		}
		anchor := [2]float64{}
		if explicitTarget != nil {
			anchor = *explicitTarget
		} else if op != nil {
			anchor = op.cell
		}
		spd := force
		if spd <= 0 {
			spd = dispMinAttractSpeed
		}
		applyAttract(target, anchor, spd, 1.0, op)
		return target.disp != nil && target.disp.attractActive
	}
	return false
}

// StepMechDisplacement advances enemy displacement physics, terrain clamping,
// pit/hole instant-kill detection, and route re-anchoring for one simulation frame.
// Returns true if displacement/re-anchoring took ownership of movement this frame.
func StepMechDisplacement(e *enemy, dt, t float64, ctx *simCtx, verdict *Verdict) bool {
	return stepEnemyDisplacement(e, dt, t, ctx, verdict)
}

// MechDispCanWalkCell reports whether cell is passable for a ground enemy in ctx.
func MechDispCanWalkCell(ctx *simCtx, cell [2]int) bool {
	env := buildDispEnv(ctx)
	return env.isGroundPassable(cell)
}

// MechDispIsHoleCell reports whether cell is a pit/hole cell in ctx.
func MechDispIsHoleCell(ctx *simCtx, cell [2]int) bool {
	env := buildDispEnv(ctx)
	return env.isHole(cell)
}

// MechSelfDispCanLand validates whether op may relocate onto cell:
//   - op must be alive
//   - cell must not be occupied by another alive operator
//   - cell must not be a pit/hole cell
//   - if deployable cells are provided, cell must be in deployable;
//     otherwise if ctx.spec.WalkableCells is non-empty, cell must be walkable.
func MechSelfDispCanLand(op *operator, cell [2]int, ctx *simCtx, deployable [][2]int) bool {
	if op == nil || !op.alive() {
		return false
	}
	if isCellOccupiedByOtherOp(op, cell) {
		return false
	}
	env := buildDispEnv(ctx)
	if env.isHole(cell) {
		return false
	}
	if len(deployable) > 0 {
		return inCells(deployable, cell)
	}
	if env != nil && env.hasWalkable {
		return env.walkable[cell]
	}
	return true
}

// MechSelfDispResolveTarget resolves the destination cell for a self-movement skill:
//   - If explicitTarget != nil, validates that cell directly.
//   - Otherwise scans forward from op.cell along facingVector(dir) up to MaxForwardSteps
//     (defaulting to max forward reach in op.targetRange() if MaxForwardSteps <= 0),
//     stopping at terrain boundaries or the first enemy cell (when StopAtEnemy is true),
//     and returns the furthest valid landable cell.
func MechSelfDispResolveTarget(op *operator, dir string, selfSpec MechSelfDispSpec, explicitTarget *[2]int, enemies []*enemy, ctx *simCtx, deployable [][2]int) ([2]int, bool) {
	if op == nil || !op.alive() {
		return [2]int{}, false
	}
	cur := [2]int{
		int(math.RoundToEven(op.cell[0])),
		int(math.RoundToEven(op.cell[1])),
	}
	if explicitTarget != nil {
		if *explicitTarget == cur {
			return cur, false
		}
		if !selfSpec.RequireDeployable || MechSelfDispCanLand(op, *explicitTarget, ctx, deployable) {
			if !isCellOccupiedByOtherOp(op, *explicitTarget) {
				return *explicitTarget, true
			}
		}
		return [2]int{}, false
	}

	fv := facingVector(MechDispResolveDirection(op, dir))
	maxSteps := selfSpec.MaxForwardSteps
	if maxSteps <= 0 {
		for _, c := range op.targetRange() {
			proj := (c[0]-cur[0])*fv[0] + (c[1]-cur[1])*fv[1]
			if proj > maxSteps {
				maxSteps = proj
			}
		}
	}
	if maxSteps <= 0 {
		return [2]int{}, false
	}

	env := buildDispEnv(ctx)
	best := cur
	found := false
	for step := 1; step <= maxSteps; step++ {
		cand := [2]int{cur[0] + fv[0]*step, cur[1] + fv[1]*step}
		// Stop scanning if we hit an unwalkable wall or hole when terrain bounds exist.
		if env != nil && env.hasWalkable && !env.walkable[cand] && !env.isHole(cand) {
			break
		}
		canLand := !isCellOccupiedByOtherOp(op, cand)
		if selfSpec.RequireDeployable {
			canLand = MechSelfDispCanLand(op, cand, ctx, deployable)
		}
		if canLand {
			best = cand
			found = true
		}
		if selfSpec.StopAtEnemy {
			hitEnemy := false
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				ex, ey := e.cell()
				if ex == cand[0] && ey == cand[1] {
					hitEnemy = true
					break
				}
			}
			if hitEnemy {
				break
			}
		}
	}
	if !found || best == cur {
		return [2]int{}, false
	}
	return best, true
}

// MechSelfDispOnSkillActivate executes operator self-movement on skill activation,
// saving the initial position if ReturnOnEnd is enabled.
func MechSelfDispOnSkillActivate(op *operator, selfSpec MechSelfDispSpec, dir string, explicitTarget *[2]int, enemies []*enemy, ctx *simCtx, deployable [][2]int, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !selfSpec.MoveOnActivate {
		return false
	}
	target, ok := MechSelfDispResolveTarget(op, dir, selfSpec, explicitTarget, enemies, ctx, deployable)
	if !ok {
		return false
	}
	if selfSpec.ReturnOnEnd {
		saveRelocateOrigin(op)
	}
	if !relocateOperator(op, target, t, verdict) {
		if selfSpec.ReturnOnEnd {
			op.hasRelocateOrigin = false
		}
		return false
	}
	return true
}

// MechSelfDispOnSkillEnd returns the operator to their saved initial position when
// the skill ends (if ReturnOnEnd is enabled and the operator is alive and origin is free).
func MechSelfDispOnSkillEnd(op *operator, selfSpec MechSelfDispSpec, t float64, verdict *Verdict) bool {
	if op == nil || !selfSpec.ReturnOnEnd {
		return false
	}
	return returnOperatorToOrigin(op, t, verdict)
}

// MechDispOnSkillActivate is the unified skill-activation hook for MechDisplacementSpec:
//   - Executes self-movement if configured (saving origin for return-on-end).
//   - Executes instant push/pull against enemies in op.targetRange() if Trigger == OnSkillActivate.
//
// Returns (selfMoved, enemiesDisplaced).
func MechDispOnSkillActivate(op *operator, spec *MechDisplacementSpec, dir string, explicitTarget *[2]int, enemies []*enemy, ctx *simCtx, deployable [][2]int, t float64, verdict *Verdict) (bool, int) {
	if op == nil || !op.alive() || spec == nil {
		return false, 0
	}
	selfMoved := false
	if spec.Self.MoveOnActivate {
		selfMoved = MechSelfDispOnSkillActivate(op, spec.Self, dir, explicitTarget, enemies, ctx, deployable, t, verdict)
	}
	displaced := 0
	if spec.HasEnemyDisp() && spec.Trigger == MechDispTriggerOnSkillActivate {
		var pullAnchor *[2]float64
		if explicitTarget != nil {
			a := [2]float64{float64(explicitTarget[0]), float64(explicitTarget[1])}
			pullAnchor = &a
		}
		rng := op.targetRange()
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			ex, ey := e.cell()
			if len(rng) > 0 && !inCells(rng, [2]int{ex, ey}) {
				continue
			}
			if ApplyMechEnemyDisplacement(op, e, *spec, dir, pullAnchor, 0) {
				displaced++
			}
		}
		if displaced > 0 && verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T:    t,
				Kind: "displacement_skill_cast",
				Who:  fmt.Sprintf("%s (%s x%d)", op.spec.Name, spec.Kind, displaced),
			})
		}
	}
	return selfMoved, displaced
}

// MechDispOnHitEnemy is the unified on-hit hook for MechDisplacementSpec.
// Applies enemy push/pull/attract when spec.Trigger == MechDispTriggerOnHit.
func MechDispOnHitEnemy(op *operator, spec *MechDisplacementSpec, dir string, target *enemy, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || spec == nil || target == nil {
		return false
	}
	if !spec.HasEnemyDisp() || spec.Trigger != MechDispTriggerOnHit {
		return false
	}
	return ApplyMechEnemyDisplacement(op, target, *spec, dir, nil, 0)
}

// MechDispOnSkillDeactivate is the unified skill-end hook for MechDisplacementSpec:
//   - Cancels any ongoing attract sourced from op.
//   - Returns op to their saved initial position if ReturnOnEnd is enabled.
func MechDispOnSkillDeactivate(op *operator, spec *MechDisplacementSpec, t float64, verdict *Verdict) bool {
	if op == nil || spec == nil {
		return false
	}
	if op.sim != nil && op.sim.enemies != nil {
		cancelAttractFrom(op, *op.sim.enemies)
	}
	if spec.Self.ReturnOnEnd {
		return MechSelfDispOnSkillEnd(op, spec.Self, t, verdict)
	}
	return false
}
