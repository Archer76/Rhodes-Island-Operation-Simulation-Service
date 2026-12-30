package main

// mech_block_camo.go: Self-contained combat consumers and exact gamedata parsers
// for three mechanism families:
//   1. block_override     — conditional/skill dynamic block count & block radius overrides
//                           (e.g. 凯尔希·思衡托 遗尘守望, 赤冬 S1, 卡夫卡 天赋)
//   2. camouflage         — camouflage targeting exemption & full status lifecycle
//                           (deploy/skill/passive/unblocked/timed grants, anti-stealth, detectability)
//   3. conditional_panel  — conditional panel & stacking trigger consumers
//                           (unblocked/blocking, skill/passive active, allies/enemies in range,
//                            HP thresholds, on-attack/on-kill/on-damaged/periodic stacks)
//
// ============================================================================
// WIRING HOOKS (for coordinator integration into existing files)
// ============================================================================
//
// 1. wire.go (`OperatorSpec`):
//      BlockCamo *MechBlockCamoConfig `json:"block_camo,omitempty"`
//
// 2. sim.go (`operator` struct):
//      blockCamo *MechBlockCamoState
//    On deploy (`runSimContext` deploy block):
//      op.blockCamo = NewMechBlockCamoState(op.spec.BlockCamo)
//      op.blockCamo.OnDeploy(op, t)
//    On exit/retreat/death:
//      op.blockCamo.OnExit()
//    In `operator.canBlock(e *enemy)`:
//      limit = EffectiveBlockLimit(o, limit, o.blockCamo)
//    In `updateBlocking(ops, enemies)`:
//      Enforce dynamic shrink release + expanded block radius via:
//        UpdateDynamicBlocking(ops, enemies, func(o *operator) *MechBlockCamoState { return o.blockCamo })
//      (or inside existing loop: call EnforceDynamicBlockLimit(op, limit) and compare
//       dx*dx+dy*dy <= EffectiveBlockRadiusSq(op, positionTol, op.blockCamo)).
//    In `operator.hasCamouflage()`:
//      if StateHasHeldCamouflage(o, o.blockCamo) { return true }
//    In `enemyTarget(e, ops, ranged)`:
//      Use CanEnemySelectOperator(e, op, selProjectile, op.blockCamo, t)
//      (or replace body with SelectEnemyTargetWithCamouflage(...)).
//    In tick loop (phase 5.6 alongside `talentTick`):
//      for _, op := range ops { op.blockCamo.Tick(op, dt, t) }
//    In attack / kill / damage hooks:
//      op.blockCamo.OnAttack(op)
//      killer.blockCamo.OnKill(killer)
//      op.blockCamo.OnDamaged(op)
//
// 3. skill.go:
//    In `activate` / `deactivate`:
//      op.blockCamo.OnSkillActivate(op, passive, t)
//      op.blockCamo.OnSkillDeactivate(op)
//    In `atk()`, `defense()`, `maxHP()`, `interval()`:
//      mods := EvalConditionalPanels(o, simOps, simEnemies, o.blockCamo)
//      res = ApplyConditionalATK(o, res, mods)      // etc.
//
// 4. mechanism_semantics.go (`semanticMechanismGaps`):
//    - block_override:
//        if blockText.MatchString(text) && !SemanticBlockOverrideClaimed(source, desc, bb) {
//            add("block_override", ...)
//        }
//    - camouflage:
//        if strings.Contains(text, "迷彩") && !SemanticCamouflageClaimed(source, desc, bb) {
//            add("camouflage", ...)
//        }
//    - conditional_panel:
//        if conditional {
//            for _, key := range []string{"atk", "def", "max_hp", "attack_speed", "respawn_time"} {
//                if bbHas(bb, key) && !SemanticConditionalPanelClaimedKey(desc, bb, key) {
//                    add("conditional_panel", key, ...)
//                }
//            }
//        }
// ============================================================================

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ----------------------------------------------------------------------------
// Shared config & runtime state container
// ----------------------------------------------------------------------------

// MechBlockCamoConfig holds parsed, zero-approximation rules for an operator's
// block overrides, camouflage sources, and conditional/stacking panel modifiers.
type MechBlockCamoConfig struct {
	BlockOverrides    []BlockOverrideRule    `json:"block_overrides,omitempty"`
	CamouflageRules   []CamouflageRule       `json:"camouflage_rules,omitempty"`
	ConditionalPanels []ConditionalPanelRule `json:"conditional_panels,omitempty"`
}

// MechBlockCamoState holds per-deployment runtime state for block_override,
// camouflage lifecycle, and conditional_panel stack trackers.
type MechBlockCamoState struct {
	Config MechBlockCamoConfig

	// Camouflage lifecycle state
	deployCamoTimers map[string]float64 // ruleID -> remaining seconds (<0 means permanent until exit)
	skillCamoActive  map[string]bool    // ruleID -> active while skill is active
	timedCamoGrants  map[string]float64 // external sourceID -> remaining seconds

	// Anti-stealth (隐匿免疫) on this operator
	antiStealthPermanent bool
	antiStealthTimer     float64

	// Conditional panel stacking runtime state
	stacks         map[string]int
	periodicTimers map[string]float64
	decayTimers    map[string]float64
}

// NewMechBlockCamoState initializes a fresh per-deployment state from config.
// Returns nil if cfg is nil and has no rules, keeping zero-overhead fast paths.
func NewMechBlockCamoState(cfg *MechBlockCamoConfig) *MechBlockCamoState {
	if cfg == nil {
		return &MechBlockCamoState{}
	}
	return &MechBlockCamoState{
		Config: *cfg,
	}
}

// OnDeploy initializes deploy-triggered camouflage and resets stack counters.
func (s *MechBlockCamoState) OnDeploy(op *operator, t float64) {
	if s == nil {
		return
	}
	s.deployCamoTimers = nil
	s.skillCamoActive = nil
	s.timedCamoGrants = nil
	s.antiStealthPermanent = false
	s.antiStealthTimer = 0
	s.stacks = nil
	s.periodicTimers = nil
	s.decayTimers = nil

	for i, r := range s.Config.CamouflageRules {
		if r.Source != CamoSourceDeploy {
			continue
		}
		if s.deployCamoTimers == nil {
			s.deployCamoTimers = make(map[string]float64)
		}
		id := r.ruleKey(i)
		if r.Duration > 0 {
			s.deployCamoTimers[id] = r.Duration
		} else {
			// Negative sentinel indicates permanent until exit/revocation.
			s.deployCamoTimers[id] = -1
		}
	}
}

// OnSkillActivate updates skill-scoped camouflage rules when a skill activates.
func (s *MechBlockCamoState) OnSkillActivate(op *operator, passive bool, t float64) {
	if s == nil {
		return
	}
	for i, r := range s.Config.CamouflageRules {
		match := r.Source == CamoSourceSkill || (r.Source == CamoSourcePassiveSkill && passive)
		if !match {
			continue
		}
		if s.skillCamoActive == nil {
			s.skillCamoActive = make(map[string]bool)
		}
		s.skillCamoActive[r.ruleKey(i)] = true
	}
}

// OnSkillDeactivate clears skill-scoped camouflage and any skill-scoped stacks.
func (s *MechBlockCamoState) OnSkillDeactivate(op *operator) {
	if s == nil {
		return
	}
	for k := range s.skillCamoActive {
		delete(s.skillCamoActive, k)
	}
	for i, r := range s.Config.ConditionalPanels {
		if r.ResetOnSkillEnd && s.stacks != nil {
			delete(s.stacks, r.ruleKey(i))
		}
	}
}

// OnExit clears all live camouflage, anti-stealth, and stack state on retreat or death.
func (s *MechBlockCamoState) OnExit() {
	if s == nil {
		return
	}
	s.deployCamoTimers = nil
	s.skillCamoActive = nil
	s.timedCamoGrants = nil
	s.antiStealthPermanent = false
	s.antiStealthTimer = 0
	s.stacks = nil
	s.periodicTimers = nil
	s.decayTimers = nil
}

// Tick advances timed camouflage, anti-stealth timers, and periodic/decaying stacks.
func (s *MechBlockCamoState) Tick(op *operator, dt, t float64) {
	if s == nil || dt <= 0 {
		return
	}
	if op != nil && !op.alive() {
		s.OnExit()
		return
	}
	// 1. Deploy-triggered camouflage timers
	for k, rem := range s.deployCamoTimers {
		if rem < 0 {
			continue // permanent deploy camo
		}
		rem -= dt
		if rem <= 1e-12 {
			delete(s.deployCamoTimers, k)
		} else {
			s.deployCamoTimers[k] = rem
		}
	}
	// 2. External timed camouflage grants
	for k, rem := range s.timedCamoGrants {
		rem -= dt
		if rem <= 1e-12 {
			delete(s.timedCamoGrants, k)
		} else {
			s.timedCamoGrants[k] = rem
		}
	}
	// 3. Anti-stealth timer
	if s.antiStealthTimer > 0 {
		s.antiStealthTimer -= dt
		if s.antiStealthTimer <= 1e-12 {
			s.antiStealthTimer = 0
		}
	}
	// 4. Periodic stack acquisition & stack decay
	for i, r := range s.Config.ConditionalPanels {
		if r.Condition != PanelCondStacks {
			continue
		}
		id := r.ruleKey(i)
		if r.StackTrigger == StackTriggerPeriodic && r.StackInterval > 0 {
			if r.RequireSkillActive && (op == nil || !op.skillActive) {
				continue
			}
			if s.periodicTimers == nil {
				s.periodicTimers = make(map[string]float64)
			}
			s.periodicTimers[id] += dt
			for s.periodicTimers[id]+1e-12 >= r.StackInterval {
				s.periodicTimers[id] -= r.StackInterval
				s.addStack(id, r.MaxStacks)
			}
		}
		if r.StackDecaySec > 0 && s.StackCount(id) > 0 {
			if s.decayTimers == nil {
				s.decayTimers = make(map[string]float64)
			}
			s.decayTimers[id] -= dt
			if s.decayTimers[id] <= 1e-12 {
				delete(s.stacks, id)
				delete(s.decayTimers, id)
			}
		}
	}
}

// ============================================================================
// FAMILY 1: block_override (动态阻挡数改写与阻挡范围扩大)
// ============================================================================

// BlockOverrideMode specifies whether a rule adds to or overrides the block limit.
type BlockOverrideMode string

const (
	BlockOverrideDelta BlockOverrideMode = "delta" // e.g. 阻挡数+1, 阻挡数-1
	BlockOverrideSet   BlockOverrideMode = "set"   // e.g. 阻挡数变为0, 阻挡数降至0
)

// BlockOverrideCondition specifies when a block override rule is active.
type BlockOverrideCondition string

const (
	BlockCondAlways             BlockOverrideCondition = "always"
	BlockCondSkillActive        BlockOverrideCondition = "skill_active"
	BlockCondPassiveSkillActive BlockOverrideCondition = "passive_skill_active"
	BlockCondSkillInactive      BlockOverrideCondition = "skill_inactive"
	BlockCondHPAbove            BlockOverrideCondition = "hp_above"
	BlockCondHPBelow            BlockOverrideCondition = "hp_below"
	BlockCondStackMin           BlockOverrideCondition = "stack_min"
)

// BlockOverrideRule defines one exact dynamic block count / radius rule.
type BlockOverrideRule struct {
	ID               string                 `json:"id,omitempty"`
	Mode             BlockOverrideMode      `json:"mode"`
	Value            int                    `json:"value"`
	BlockRadiusScale float64                `json:"block_radius_scale,omitempty"` // e.g. 0.23 for 凯尔希·思衡托 遗尘守望
	Condition        BlockOverrideCondition `json:"condition"`
	HPThreshold      float64                `json:"hp_threshold,omitempty"`
	StackRuleID      string                 `json:"stack_rule_id,omitempty"`
	MinStacks        int                    `json:"min_stacks,omitempty"`
}

var (
	blockSetPattern   = regexp.MustCompile(`阻挡数(?:降至|变为|为)([0-9]+)`)
	blockDeltaPattern = regexp.MustCompile(`阻挡数([+＋\-－])([0-9]+)`)
)

// ParseBlockOverrideRules parses exact block_override rules from a gamedata
// description and blackboard. Returns (rules, true) ONLY when every matched
// block_override semantics in the text is unambiguously represented; otherwise
// returns (nil, false) so mechanism_semantics.go preserves the gap.
func ParseBlockOverrideRules(source, desc string, bb map[string]any) ([]BlockOverrideRule, bool) {
	protected := strings.ReplaceAll(desc, "<替身>", "MECHANISM_SUBSTITUTE")
	text := mechanismText(strings.ReplaceAll(RenderDescription(protected, bb), "MECHANISM_SUBSTITUTE", "<替身>"))
	if !blockText.MatchString(text) {
		return nil, false
	}

	// Reject unsupported complex/external conditions to preserve zero-approximation.
	if strings.Contains(text, "友方") && strings.Contains(text, "阻挡数") && !strings.Contains(text, "自身") {
		// Could be granting block count to allies rather than self; do not misclaim.
		return nil, false
	}

	cond, hpThresh, ok := inferBlockCondition(source, text)
	if !ok {
		return nil, false
	}

	radiusScale := bbValue(bb, "block_radius_scale", 0)
	if radiusScale == 0 {
		radiusScale = bbValue(bb, "attack@block_radius_scale", 0)
	}

	var rules []BlockOverrideRule
	if m := blockSetPattern.FindStringSubmatch(text); len(m) == 2 {
		val, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, false
		}
		rules = append(rules, BlockOverrideRule{
			ID:               source + ".block_set",
			Mode:             BlockOverrideSet,
			Value:            val,
			BlockRadiusScale: radiusScale,
			Condition:        cond,
			HPThreshold:      hpThresh,
		})
	} else if m := blockDeltaPattern.FindStringSubmatch(text); len(m) == 3 {
		val, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, false
		}
		if m[1] == "-" || m[1] == "－" {
			val = -val
		}
		// Cross-check against blackboard block_cnt if present.
		if bbHas(bb, "block_cnt") {
			bbVal := int(math.Round(bbValue(bb, "block_cnt", float64(val))))
			if bbVal != 0 {
				val = bbVal
			}
		}
		rules = append(rules, BlockOverrideRule{
			ID:               source + ".block_delta",
			Mode:             BlockOverrideDelta,
			Value:            val,
			BlockRadiusScale: radiusScale,
			Condition:        cond,
			HPThreshold:      hpThresh,
		})
	} else {
		return nil, false
	}

	return rules, len(rules) > 0
}

func inferBlockCondition(source, text string) (BlockOverrideCondition, float64, bool) {
	switch {
	case strings.Contains(text, "被动技能触发期间"):
		return BlockCondPassiveSkillActive, 0, true
	case strings.Contains(text, "技能未开启时") || strings.Contains(text, "未开启技能时"):
		return BlockCondSkillInactive, 0, true
	case strings.Contains(text, "技能开启") || strings.Contains(text, "技能期间"):
		return BlockCondSkillActive, 0, true
	case source == "skill":
		return BlockCondSkillActive, 0, true
	}
	if thresh, above, matched := parseHPThreshold(text); matched {
		if above {
			return BlockCondHPAbove, thresh, true
		}
		return BlockCondHPBelow, thresh, true
	}
	if source == "talent" || source == "trait" {
		// Reject unrecognized conditional phrases on talents/traits.
		if strings.Contains(text, "周围") || strings.Contains(text, "每") || strings.Contains(text, "攻击范围内至少") {
			return "", 0, false
		}
		return BlockCondAlways, 0, true
	}
	return "", 0, false
}

// SemanticBlockOverrideClaimed reports whether a block_override semantic gap
// is fully covered by ParseBlockOverrideRules + runtime consumers.
func SemanticBlockOverrideClaimed(source, desc string, bb map[string]any) bool {
	_, ok := ParseBlockOverrideRules(source, desc, bb)
	return ok
}

func (r BlockOverrideRule) isActive(op *operator, state *MechBlockCamoState) bool {
	if op == nil || !op.alive() {
		return false
	}
	switch r.Condition {
	case BlockCondAlways:
		return true
	case BlockCondSkillActive:
		return op.skillActive
	case BlockCondPassiveSkillActive:
		return op.skillActive && (op.spec.Skill == nil || op.spec.Skill.Passive)
	case BlockCondSkillInactive:
		return !op.skillActive
	case BlockCondHPAbove:
		maxHP := nonRecursiveBaseMaxHP(op)
		return maxHP > 0 && op.hp/maxHP >= r.HPThreshold
	case BlockCondHPBelow:
		maxHP := nonRecursiveBaseMaxHP(op)
		return maxHP > 0 && op.hp/maxHP <= r.HPThreshold
	case BlockCondStackMin:
		return state != nil && state.StackCount(r.StackRuleID) >= r.MinStacks
	default:
		return false
	}
}

// EffectiveBlockLimit computes the operator's live block count after applying
// all active BlockOverrideRules. Delta rules are summed onto baseLimit first;
// active Set rules override the result (lowest Set wins when multiple apply,
// e.g. 阻挡数降至0 overrides +1). Result is floored at 0.
func EffectiveBlockLimit(op *operator, baseLimit int, state *MechBlockCamoState) int {
	limit := baseLimit
	if op == nil || state == nil || len(state.Config.BlockOverrides) == 0 {
		if limit < 0 {
			return 0
		}
		return limit
	}
	hasSet := false
	setVal := 0
	for _, r := range state.Config.BlockOverrides {
		if !r.isActive(op, state) {
			continue
		}
		switch r.Mode {
		case BlockOverrideDelta:
			limit += r.Value
		case BlockOverrideSet:
			if !hasSet || r.Value < setVal {
				setVal = r.Value
				hasSet = true
			}
		}
	}
	if hasSet {
		limit = setVal
	}
	if limit < 0 {
		return 0
	}
	return limit
}

// EffectiveBlockRadiusSq returns the squared capture radius for blocking,
// incorporating active BlockRadiusScale rules (e.g. 凯尔希·思衡托 遗尘守望
// block_radius_scale=0.23 => positionTol * 1.23).
func EffectiveBlockRadiusSq(op *operator, baseTol float64, state *MechBlockCamoState) float64 {
	scale := 1.0
	if op != nil && state != nil {
		for _, r := range state.Config.BlockOverrides {
			if r.BlockRadiusScale != 0 && r.isActive(op, state) {
				scale += r.BlockRadiusScale
			}
		}
	}
	if scale < 0 {
		scale = 0
	}
	rad := baseTol * scale
	return rad * rad
}

// EnforceDynamicBlockLimit releases excess blocked enemies when an operator's
// effective block limit drops below their current blockedWeight() (e.g., when
// activating skchr_akafyu_1 "阻挡数变为0" or when a +1 block buff expires).
// Releases most-recently-blocked enemies first (LIFO), matching Arknights behavior.
// Returns the slice of released enemies.
func EnforceDynamicBlockLimit(op *operator, limit int) []*enemy {
	if op == nil || len(op.blocking) == 0 {
		return nil
	}
	if limit <= 0 {
		released := make([]*enemy, 0, len(op.blocking))
		for _, e := range op.blocking {
			if e != nil && e.blockedBy == op {
				e.blockedBy = nil
				released = append(released, e)
			}
		}
		op.blocking = op.blocking[:0]
		return released
	}
	var released []*enemy
	for len(op.blocking) > 0 && op.blockedWeight() > limit {
		last := op.blocking[len(op.blocking)-1]
		op.blocking = op.blocking[:len(op.blocking)-1]
		if last != nil && last.blockedBy == op {
			last.blockedBy = nil
			released = append(released, last)
		}
	}
	return released
}

// UpdateDynamicBlocking performs a full blocking update pass supporting dynamic
// block count overrides, LIFO release on limit shrink, and expanded block radius.
func UpdateDynamicBlocking(ops []*operator, enemies []*enemy, stateOf func(*operator) *MechBlockCamoState) {
	getState := func(op *operator) *MechBlockCamoState {
		if stateOf == nil {
			return nil
		}
		return stateOf(op)
	}
	effectiveLimit := func(op *operator) int {
		limit := op.spec.BlockCnt + op.allyBlockBonus
		return EffectiveBlockLimit(op, limit, getState(op))
	}

	// 1. Prune invalid / stunned / sleeping / excess blocked enemies
	for _, op := range ops {
		if op == nil || len(op.blocking) == 0 {
			continue
		}
		if !op.alive() || op.stunTimer > 0 || op.dozeTimer > 0 {
			EnforceDynamicBlockLimit(op, 0)
			continue
		}
		keep := op.blocking[:0]
		for _, e := range op.blocking {
			if e != nil && e.hp > 0 && e.blockedBy == op && !e.civilian && !e.isSleepingOrNightmare() {
				keep = append(keep, e)
			} else if e != nil && e.blockedBy == op && (e.civilian || e.isSleepingOrNightmare()) {
				e.blockedBy = nil
			}
		}
		op.blocking = keep
		EnforceDynamicBlockLimit(op, effectiveLimit(op))
	}

	// 2. Acquire unblocked ground enemies within each operator's effective block radius
	for _, e := range enemies {
		if e == nil || e.hp <= 0 || e.leaked || e.offMap || e.blockedBy != nil ||
			e.civilian || e.spec.IsFlying || e.spec.Unblockable || e.isUnbalanced() || e.isSleepingOrNightmare() {
			continue
		}
		for _, op := range ops {
			if op == nil || !op.alive() || op.stunTimer > 0 || op.dozeTimer > 0 {
				continue
			}
			if e.isDowned() || e.isLevitated() {
				continue
			}
			limit := effectiveLimit(op)
			if limit <= 0 || op.blockedWeight()+e.blockCost() > limit {
				continue
			}
			dx := e.position[0] - op.cell[0]
			dy := e.position[1] - op.cell[1]
			radSq := EffectiveBlockRadiusSq(op, positionTol, getState(op))
			if dx*dx+dy*dy <= radSq {
				e.blockedBy = op
				op.blocking = append(op.blocking, e)
				break
			}
		}
	}

	// 3. Final consistency sweep
	for _, e := range enemies {
		if e == nil {
			continue
		}
		if b := e.blockedBy; b != nil && (!b.alive() || b.stunTimer > 0 || b.dozeTimer > 0) {
			e.blockedBy = nil
		}
	}
}

// ============================================================================
// FAMILY 2: camouflage (迷彩选靶豁免与状态生命周期)
// ============================================================================

// CamouflageSourceKind classifies the lifecycle of a camouflage source.
type CamouflageSourceKind string

const (
	CamoSourcePermanent     CamouflageSourceKind = "permanent"
	CamoSourceDeploy        CamouflageSourceKind = "deploy"
	CamoSourceSkill         CamouflageSourceKind = "skill"
	CamoSourcePassiveSkill  CamouflageSourceKind = "passive_skill"
	CamoSourceWhenUnblocked CamouflageSourceKind = "when_unblocked"
	CamoSourceTimedGrant    CamouflageSourceKind = "timed_grant"
)

// CamouflageRule defines a single camouflage source attached to an operator.
type CamouflageRule struct {
	ID       string               `json:"id,omitempty"`
	Source   CamouflageSourceKind `json:"source"`
	Duration float64              `json:"duration,omitempty"` // >0 for timed deploy/grant; <=0 for source-scoped
}

func (r CamouflageRule) ruleKey(idx int) string {
	if r.ID != "" {
		return r.ID
	}
	return fmt.Sprintf("camo:%s:%d", r.Source, idx)
}

var (
	camoAllyGrantText = regexp.MustCompile(`(?:使|令)[^，。\n]*(?:友方|周围|其他)[^，。\n]*迷彩`)
	camoSelfGrantText = regexp.MustCompile(`获得迷彩|处于迷彩`)
)

// ParseCamouflageRules parses exact self-camouflage rules from gamedata.
// Returns (rules, true) ONLY when the camouflage lifecycle is unambiguous and
// self-targeted; ally-granting or complex spatial camouflage stays unclaimed
// (returns false) to uphold zero-approximation.
func ParseCamouflageRules(source, desc string, bb map[string]any) ([]CamouflageRule, bool) {
	protected := strings.ReplaceAll(desc, "<替身>", "MECHANISM_SUBSTITUTE")
	text := mechanismText(strings.ReplaceAll(RenderDescription(protected, bb), "MECHANISM_SUBSTITUTE", "<替身>"))
	if !strings.Contains(text, "迷彩") {
		return nil, false
	}
	// Do not misclaim ally-granting camouflage (e.g. Heavyrain granting camo to another ally)
	// or spatial/summon-adjacent camouflage (e.g. Wisdel near ward) without dedicated geometry consumer.
	if camoAllyGrantText.MatchString(text) || strings.Contains(text, "周围") || strings.Contains(text, "召唤物") {
		return nil, false
	}
	if !camoSelfGrantText.MatchString(text) {
		return nil, false
	}

	dur := bbValue(bb, "duration", 0)
	switch {
	case strings.Contains(text, "被动技能触发期间"):
		return []CamouflageRule{{ID: source + ".camo_passive_skill", Source: CamoSourcePassiveSkill}}, true
	case strings.Contains(text, "未阻挡") || strings.Contains(text, "不阻挡"):
		return []CamouflageRule{{ID: source + ".camo_unblocked", Source: CamoSourceWhenUnblocked}}, true
	case source == "skill":
		return []CamouflageRule{{ID: source + ".camo_skill", Source: CamoSourceSkill, Duration: dur}}, true
	case strings.Contains(text, "部署后"):
		return []CamouflageRule{{ID: source + ".camo_deploy", Source: CamoSourceDeploy, Duration: dur}}, true
	case strings.Contains(text, "技能开启") || strings.Contains(text, "技能期间"):
		return []CamouflageRule{{ID: source + ".camo_skill", Source: CamoSourceSkill, Duration: dur}}, true
	default:
		return nil, false
	}
}

// SemanticCamouflageClaimed reports whether a camouflage semantic gap is fully
// handled by ParseCamouflageRules + runtime lifecycle & targeting consumers.
func SemanticCamouflageClaimed(source, desc string, bb map[string]any) bool {
	_, ok := ParseCamouflageRules(source, desc, bb)
	return ok
}

// GrantTimedCamouflage applies or refreshes an external timed camouflage buff
// (e.g., from an ally skill such as Heavyrain) for duration seconds.
func (s *MechBlockCamoState) GrantTimedCamouflage(sourceID string, duration float64) {
	if s == nil || duration <= 0 {
		return
	}
	if sourceID == "" {
		sourceID = "external"
	}
	if s.timedCamoGrants == nil {
		s.timedCamoGrants = make(map[string]float64)
	}
	if cur, ok := s.timedCamoGrants[sourceID]; !ok || duration > cur {
		s.timedCamoGrants[sourceID] = duration
	}
}

// RevokeCamouflage removes a specific camouflage source by ID.
func (s *MechBlockCamoState) RevokeCamouflage(sourceID string) {
	if s == nil {
		return
	}
	delete(s.deployCamoTimers, sourceID)
	delete(s.skillCamoActive, sourceID)
	delete(s.timedCamoGrants, sourceID)
}

// ApplyAntiStealth applies timed anti-stealth (隐匿免疫) to this operator.
// Per PRTS rules (stealth.go), anti-stealth suppresses camouflage targeting
// exemption without erasing the held camouflage flag (detectability remains true).
func (s *MechBlockCamoState) ApplyAntiStealth(duration float64) {
	if s == nil || duration <= 0 {
		return
	}
	if duration > s.antiStealthTimer {
		s.antiStealthTimer = duration
	}
}

// SetPermanentAntiStealth toggles permanent anti-stealth aura on this operator.
func (s *MechBlockCamoState) SetPermanentAntiStealth(on bool) {
	if s == nil {
		return
	}
	s.antiStealthPermanent = on
}

// HasAntiStealth reports whether this operator is currently under anti-stealth.
func (s *MechBlockCamoState) HasAntiStealth() bool {
	if s == nil {
		return false
	}
	return s.antiStealthPermanent || s.antiStealthTimer > 0
}

// StateHasHeldCamouflage checks ONLY MechBlockCamoState sources without calling
// op.hasCamouflage(). Wire THIS function inside operator.hasCamouflage() to
// avoid mutual recursion.
func StateHasHeldCamouflage(op *operator, state *MechBlockCamoState) bool {
	if op == nil || !op.alive() || state == nil {
		return false
	}
	if len(state.deployCamoTimers) > 0 || len(state.timedCamoGrants) > 0 {
		return true
	}
	for i, r := range state.Config.CamouflageRules {
		switch r.Source {
		case CamoSourcePermanent:
			return true
		case CamoSourceSkill:
			if op.skillActive || state.skillCamoActive[r.ruleKey(i)] {
				return true
			}
		case CamoSourcePassiveSkill:
			if op.skillActive && (op.spec.Skill == nil || op.spec.Skill.Passive) {
				return true
			}
			if state.skillCamoActive[r.ruleKey(i)] {
				return true
			}
		case CamoSourceWhenUnblocked:
			if !opHasBlockedEnemy(op) {
				return true
			}
		}
	}
	return false
}

// HasHeldCamouflage reports whether the operator currently holds a camouflage
// status from either MechBlockCamoState or legacy operator.hasCamouflage()
// providers (independent of anti-stealth suppression).
// Do NOT call this from inside operator.hasCamouflage(); use StateHasHeldCamouflage there.
func HasHeldCamouflage(op *operator, state *MechBlockCamoState) bool {
	if op == nil || !op.alive() {
		return false
	}
	if StateHasHeldCamouflage(op, state) {
		return true
	}
	return op.hasCamouflage()
}

// IsCamouflageDetectable answers whether non-targeting mechanics detect
// camouflage on the operator. Per PRTS & stealth.go, anti-stealth does NOT
// erase camouflage detectability.
func IsCamouflageDetectable(op *operator, state *MechBlockCamoState) bool {
	return camouflageDetectable(HasHeldCamouflage(op, state))
}

// HasEffectiveCamouflage reports whether camouflage currently blocks standard
// enemy targeting (held AND not suppressed by anti-stealth).
func HasEffectiveCamouflage(op *operator, state *MechBlockCamoState) bool {
	if !HasHeldCamouflage(op, state) {
		return false
	}
	return !state.HasAntiStealth()
}

// CanEnemySelectOperator evaluates whether enemy e can select operator op under
// selectorKind kind, integrating stealth.go rules:
//  1. Blocked enemies ALWAYS force-attack their blocker (blockingOverridesSelection).
//  2. Camouflage exempts op from selAbility / selProjectile unless suppressed by
//     anti-stealth; selAura / selCell / selMidpoint bypass camouflage.
//  3. Logs SEL trace via TraceSelection when selection is blocked or forced.
func CanEnemySelectOperator(e *enemy, op *operator, kind selectorKind, state *MechBlockCamoState, t float64) bool {
	if op == nil || !op.alive() || op.imprisoned() || op.dozeTimer > 0 {
		return false
	}
	who := "enemy"
	if e != nil && e.spec.Name != "" {
		who = e.spec.Name
	}
	blocked := e != nil && e.blockedBy == op
	if blockingOverridesSelection(blocked) {
		TraceSelection(t, who, op.spec.Name, 0, kind, state.HasAntiStealth(), true, true)
		return true
	}
	held := HasHeldCamouflage(op, state)
	anti := state.HasAntiStealth()
	if held && camouflageBlocks(kind, anti) {
		TraceSelection(t, who, op.spec.Name, 0, kind, anti, false, false)
		return false
	}
	return true
}

// SelectEnemyTargetWithCamouflage selects the operator targeted by enemy e,
// honoring blocking override, camouflage exemption, taunt priority, and
// last-deployed tie-breaking (matching sim.go::enemyTarget).
func SelectEnemyTargetWithCamouflage(e *enemy, ops []*operator, ranged bool, kind selectorKind, stateOf func(*operator) *MechBlockCamoState, t float64) *operator {
	if e == nil {
		return nil
	}
	if e.blockedBy != nil && e.blockedBy.alive() {
		return e.blockedBy
	}
	if !ranged || e.spec.ApplyWay != "RANGED" || e.spec.AttackRange <= 0 || e.spec.ATK <= 0 {
		return nil
	}
	var picked *operator
	bestTaunt := math.Inf(-1)
	for _, op := range ops {
		var st *MechBlockCamoState
		if stateOf != nil {
			st = stateOf(op)
		}
		if !CanEnemySelectOperator(e, op, kind, st, t) {
			continue
		}
		dx := e.position[0] - op.cell[0]
		dy := e.position[1] - op.cell[1]
		if math.Hypot(dx, dy) <= e.spec.AttackRange {
			tl := op.tauntLevel() + op.trenchTauntDelta
			if picked == nil || tl > bestTaunt || (tl == bestTaunt && op.deploySeq >= picked.deploySeq) {
				picked = op
				bestTaunt = tl
			}
		}
	}
	return picked
}

// CanOperatorSelectEnemyWithCamouflage evaluates whether operator op can select
// enemy e under selectorKind kind, honoring targetFree, anti-stealth, camouflage,
// and blocked-enemy visibility.
func CanOperatorSelectEnemyWithCamouflage(op *operator, e *enemy, kind selectorKind, t float64) bool {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	who := "operator"
	if op != nil && op.spec.Name != "" {
		who = op.spec.Name
	}
	blocked := e.blockedBy != nil && e.blockedBy.alive()
	anti := e.hasAntiStealth()
	tf := e.targetFree
	if anti {
		tf = antiStealthSuppresses(tf)
	}
	if blocked {
		// Blocking reveals hidden/camouflage, but tfInvincible still blocks selection.
		tf &^= tfHidden
	}
	if notSelectable(tf, true) {
		TraceSelection(t, who, e.spec.Name, tf, kind, anti, blocked, false)
		return false
	}
	if !blocked && e.camouflage && camouflageBlocks(kind, anti) {
		TraceSelection(t, who, e.spec.Name, tf, kind, anti, false, false)
		return false
	}
	return true
}

// ============================================================================
// FAMILY 3: conditional_panel (条件面板/叠层触发消费者)
// ============================================================================

// PanelConditionKind identifies the live runtime predicate for a panel modifier.
type PanelConditionKind string

const (
	PanelCondWhenUnblocked      PanelConditionKind = "when_unblocked"
	PanelCondWhenBlocking       PanelConditionKind = "when_blocking"
	PanelCondSkillActive        PanelConditionKind = "skill_active"
	PanelCondPassiveSkillActive PanelConditionKind = "passive_skill_active"
	PanelCondAlliesInRange      PanelConditionKind = "allies_in_range"
	PanelCondEnemiesInRange     PanelConditionKind = "enemies_in_range"
	PanelCondHPAboveRatio       PanelConditionKind = "hp_above_ratio"
	PanelCondHPBelowRatio       PanelConditionKind = "hp_below_ratio"
	PanelCondStacks             PanelConditionKind = "stacks"
)

// PanelStatKind identifies which operator stat a conditional panel rule modifies.
type PanelStatKind string

const (
	PanelStatATK         PanelStatKind = "atk"
	PanelStatDEF         PanelStatKind = "def"
	PanelStatMaxHP       PanelStatKind = "max_hp"
	PanelStatASPD        PanelStatKind = "attack_speed"
	PanelStatRespawnTime PanelStatKind = "respawn_time"
)

// StackTriggerKind specifies which combat event increments a stacking rule.
type StackTriggerKind string

const (
	StackTriggerNone      StackTriggerKind = ""
	StackTriggerOnAttack  StackTriggerKind = "on_attack"
	StackTriggerOnKill    StackTriggerKind = "on_kill"
	StackTriggerOnDamaged StackTriggerKind = "on_damaged"
	StackTriggerPeriodic  StackTriggerKind = "periodic"
)

// ConditionalPanelRule defines a single conditional or stacking stat modifier.
type ConditionalPanelRule struct {
	ID                 string             `json:"id,omitempty"`
	Condition          PanelConditionKind `json:"condition"`
	Stat               PanelStatKind      `json:"stat"`
	Value              float64            `json:"value"` // pct for atk/def/max_hp; flat for aspd/respawn_time
	MinCount           int                `json:"min_count,omitempty"`
	HPThreshold        float64            `json:"hp_threshold,omitempty"`
	StackTrigger       StackTriggerKind   `json:"stack_trigger,omitempty"`
	MaxStacks          int                `json:"max_stacks,omitempty"`
	StackInterval      float64            `json:"stack_interval,omitempty"`
	StackDecaySec      float64            `json:"stack_decay_sec,omitempty"`
	RequireSkillActive bool               `json:"require_skill_active,omitempty"`
	ResetOnSkillEnd    bool               `json:"reset_on_skill_end,omitempty"`
}

func (r ConditionalPanelRule) ruleKey(idx int) string {
	if r.ID != "" {
		return r.ID
	}
	return fmt.Sprintf("panel:%s:%s:%d", r.Condition, r.Stat, idx)
}

// PanelModifiers is the aggregated live modifier output of EvalConditionalPanels.
type PanelModifiers struct {
	ATKPct           float64
	DEFPct           float64
	MaxHPPct         float64
	ASPDFlat         float64
	RespawnTimeDelta float64
}

var (
	clauseSplitter       = regexp.MustCompile(`[，。；,;]+`)
	alliesInRangePattern = regexp.MustCompile(`攻击范围内至少有?([0-9一二三四五六七八九十]+)名?(?:其他)?友方`)
	enemiesInRangePat    = regexp.MustCompile(`攻击范围内至少有?([0-9一二三四五六七八九十]+)名?敌人`)
	hpAbovePattern       = regexp.MustCompile(`生命(?:值)?高于([0-9]+(?:\.[0-9]+)?)%`)
	hpBelowPattern       = regexp.MustCompile(`生命(?:值)?低于([0-9]+(?:\.[0-9]+)?)%`)
	maxStackPattern      = regexp.MustCompile(`(?:最多|上限)(?:叠加)?(?:至)?([0-9]+)层`)
)

// ParseConditionalPanelRules parses clause-level conditional panel rules from a
// talent description and blackboard. Returns (rules, claimedKeys) where ONLY
// keys with an unambiguously parsed condition + stat binding are claimed.
func ParseConditionalPanelRules(desc string, bb map[string]any) ([]ConditionalPanelRule, map[string]bool) {
	if len(bb) == 0 {
		return nil, nil
	}
	protected := strings.ReplaceAll(desc, "<替身>", "MECHANISM_SUBSTITUTE")
	text := mechanismText(strings.ReplaceAll(RenderDescription(protected, bb), "MECHANISM_SUBSTITUTE", "<替身>"))
	if !conditionalPanelText.MatchString(text) {
		return nil, nil
	}

	clauses := clauseSplitter.Split(text, -1)
	var rules []ConditionalPanelRule
	claimed := make(map[string]bool)

	// Track active condition across tightly coupled clauses when a clause lists
	// stats without repeating the condition (e.g. "攻击范围内至少有1名其他友方干员时，攻击力+17%").
	var carryCond PanelConditionKind
	var carryMinCount int
	var carryHP float64
	var carryStackTrig StackTriggerKind
	var carryMaxStacks int

	for idx, rawClause := range clauses {
		clause := strings.TrimSpace(rawClause)
		if clause == "" {
			continue
		}
		cond, minCnt, hpThresh, stackTrig, maxStacks, hasCond := parsePanelClauseCondition(clause, bb)
		if hasCond {
			carryCond = cond
			carryMinCount = minCnt
			carryHP = hpThresh
			carryStackTrig = stackTrig
			carryMaxStacks = maxStacks
		} else {
			cond = carryCond
			minCnt = carryMinCount
			hpThresh = carryHP
			stackTrig = carryStackTrig
			maxStacks = carryMaxStacks
		}
		if cond == "" {
			continue
		}

		// Reject unmodeled surrounding-cell conditions (e.g. "周围8格有...")
		if strings.Contains(clause, "周围") {
			carryCond = ""
			continue
		}

		stats := detectClauseStats(clause)
		for _, stat := range stats {
			key := string(stat)
			if !bbHas(bb, key) {
				continue
			}
			val := bbValue(bb, key, 0)
			rule := ConditionalPanelRule{
				ID:           fmt.Sprintf("clause:%d:%s", idx, key),
				Condition:    cond,
				Stat:         stat,
				Value:        val,
				MinCount:     minCnt,
				HPThreshold:  hpThresh,
				StackTrigger: stackTrig,
				MaxStacks:    maxStacks,
			}
			if cond == PanelCondStacks && maxStacks <= 0 {
				// Without a known max stack cap, do not fabricate one (zero-approximation).
				continue
			}
			rules = append(rules, rule)
			claimed[key] = true
		}
	}

	if len(rules) == 0 {
		return nil, nil
	}
	return rules, claimed
}

func parsePanelClauseCondition(clause string, bb map[string]any) (PanelConditionKind, int, float64, StackTriggerKind, int, bool) {
	if strings.Contains(clause, "周围") {
		return "", 0, 0, StackTriggerNone, 0, false
	}
	if strings.Contains(clause, "被动技能触发期间") {
		return PanelCondPassiveSkillActive, 0, 0, StackTriggerNone, 0, true
	}
	if strings.Contains(clause, "未阻挡") || strings.Contains(clause, "未被阻挡") || strings.Contains(clause, "不阻挡") {
		return PanelCondWhenUnblocked, 0, 0, StackTriggerNone, 0, true
	}
	if strings.Contains(clause, "阻挡敌人时") || strings.Contains(clause, "阻挡时") {
		return PanelCondWhenBlocking, 0, 0, StackTriggerNone, 0, true
	}
	if m := alliesInRangePattern.FindStringSubmatch(clause); len(m) == 2 {
		return PanelCondAlliesInRange, parseSmallInt(m[1], 1), 0, StackTriggerNone, 0, true
	}
	if m := enemiesInRangePat.FindStringSubmatch(clause); len(m) == 2 {
		return PanelCondEnemiesInRange, parseSmallInt(m[1], 1), 0, StackTriggerNone, 0, true
	}
	if thresh, above, ok := parseHPThreshold(clause); ok {
		if above {
			return PanelCondHPAboveRatio, 0, thresh, StackTriggerNone, 0, true
		}
		return PanelCondHPBelowRatio, 0, thresh, StackTriggerNone, 0, true
	}
	if strings.Contains(clause, "每次") && strings.Contains(clause, "叠加") {
		trig := StackTriggerNone
		switch {
		case strings.Contains(clause, "击杀") || strings.Contains(clause, "击倒"):
			trig = StackTriggerOnKill
		case strings.Contains(clause, "受到攻击") || strings.Contains(clause, "受到伤害"):
			trig = StackTriggerOnDamaged
		case strings.Contains(clause, "攻击"):
			trig = StackTriggerOnAttack
		}
		if trig == StackTriggerNone {
			return "", 0, 0, StackTriggerNone, 0, false
		}
		maxStacks := int(math.Round(bbValue(bb, "max_stack_cnt", 0)))
		if maxStacks <= 0 {
			maxStacks = int(math.Round(bbValue(bb, "max_times", 0)))
		}
		if maxStacks <= 0 {
			if m := maxStackPattern.FindStringSubmatch(clause); len(m) == 2 {
				maxStacks, _ = strconv.Atoi(m[1])
			}
		}
		return PanelCondStacks, 0, 0, trig, maxStacks, true
	}
	if strings.Contains(clause, "技能开启") || strings.Contains(clause, "技能期间") || strings.Contains(clause, "技能触发") {
		return PanelCondSkillActive, 0, 0, StackTriggerNone, 0, true
	}
	return "", 0, 0, StackTriggerNone, 0, false
}

func detectClauseStats(clause string) []PanelStatKind {
	var out []PanelStatKind
	if strings.Contains(clause, "攻击力") {
		out = append(out, PanelStatATK)
	}
	if strings.Contains(clause, "防御力") {
		out = append(out, PanelStatDEF)
	}
	if strings.Contains(clause, "生命上限") || strings.Contains(clause, "最大生命") {
		out = append(out, PanelStatMaxHP)
	}
	if strings.Contains(clause, "攻击速度") || strings.Contains(clause, "攻速") {
		out = append(out, PanelStatASPD)
	}
	if strings.Contains(clause, "再部署时间") {
		out = append(out, PanelStatRespawnTime)
	}
	return out
}

func parseHPThreshold(text string) (ratio float64, above bool, ok bool) {
	if m := hpAbovePattern.FindStringSubmatch(text); len(m) == 2 {
		v, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			return v / 100.0, true, true
		}
	}
	if m := hpBelowPattern.FindStringSubmatch(text); len(m) == 2 {
		v, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			return v / 100.0, false, true
		}
	}
	return 0, false, false
}

func parseSmallInt(s string, fallback int) int {
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	cn := map[string]int{
		"一": 1, "二": 2, "两": 2, "三": 3, "四": 4, "五": 5,
		"六": 6, "七": 7, "八": 8, "九": 9, "十": 10,
	}
	if v, ok := cn[s]; ok {
		return v
	}
	return fallback
}

// SemanticConditionalPanelClaimedKey reports whether a specific conditional_panel
// blackboard key is exactly parsed and claimed by ParseConditionalPanelRules.
func SemanticConditionalPanelClaimedKey(desc string, bb map[string]any, key string) bool {
	_, claimed := ParseConditionalPanelRules(desc, bb)
	return claimed[key]
}

// ---- Stack event triggers ----

func (s *MechBlockCamoState) addStack(ruleID string, maxStacks int) {
	if s == nil {
		return
	}
	if s.stacks == nil {
		s.stacks = make(map[string]int)
	}
	cur := s.stacks[ruleID] + 1
	if maxStacks > 0 && cur > maxStacks {
		cur = maxStacks
	}
	s.stacks[ruleID] = cur
}

func (s *MechBlockCamoState) triggerStackEvent(trig StackTriggerKind, op *operator) {
	if s == nil {
		return
	}
	for i, r := range s.Config.ConditionalPanels {
		if r.Condition != PanelCondStacks || r.StackTrigger != trig {
			continue
		}
		if r.RequireSkillActive && (op == nil || !op.skillActive) {
			continue
		}
		id := r.ruleKey(i)
		s.addStack(id, r.MaxStacks)
		if r.StackDecaySec > 0 {
			if s.decayTimers == nil {
				s.decayTimers = make(map[string]float64)
			}
			s.decayTimers[id] = r.StackDecaySec
		}
	}
}

// OnAttack increments all on-attack stacking conditional panel rules.
func (s *MechBlockCamoState) OnAttack(op *operator) {
	s.triggerStackEvent(StackTriggerOnAttack, op)
}

// OnKill increments all on-kill stacking conditional panel rules.
func (s *MechBlockCamoState) OnKill(op *operator) {
	s.triggerStackEvent(StackTriggerOnKill, op)
}

// OnDamaged increments all on-damaged stacking conditional panel rules.
func (s *MechBlockCamoState) OnDamaged(op *operator) {
	s.triggerStackEvent(StackTriggerOnDamaged, op)
}

// StackCount returns the current stack count for a rule ID.
func (s *MechBlockCamoState) StackCount(ruleID string) int {
	if s == nil || s.stacks == nil {
		return 0
	}
	return s.stacks[ruleID]
}

// ---- Live panel evaluation & folding ----

func opHasBlockedEnemy(op *operator) bool {
	if op == nil {
		return false
	}
	for _, e := range op.blocking {
		if e != nil && e.hp > 0 && !e.leaked && !e.offMap && e.blockedBy == op {
			return true
		}
	}
	return false
}

func countOtherAlliesInRange(op *operator, ops []*operator) int {
	if op == nil || len(ops) == 0 {
		return 0
	}
	rng := op.targetRange()
	count := 0
	for _, ally := range ops {
		if ally == nil || ally == op || !ally.alive() {
			continue
		}
		ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
		if inCells(rng, ac) {
			count++
		}
	}
	return count
}

func countAliveEnemiesInRange(op *operator, enemies []*enemy) int {
	if op == nil || len(enemies) == 0 {
		return 0
	}
	rng := op.targetRange()
	count := 0
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			count++
		}
	}
	return count
}

// nonRecursiveBaseMaxHP computes the operator's baseline MaxHP without calling
// op.maxHP(), preventing infinite recursion when EvalConditionalPanels or
// BlockOverrideRule.isActive is invoked from inside operator.maxHP().
func nonRecursiveBaseMaxHP(op *operator) float64 {
	if op == nil {
		return 0
	}
	base := op.spec.MaxHP
	if p := op.profile(); p != nil && p.MaxHP != nil {
		base = *p.MaxHP
	}
	if op.shuMaxHpPct != 0 {
		base *= 1 + op.shuMaxHpPct
	}
	base += op.ulpiaAuraMaxHP
	return base
}

// EvalConditionalPanels evaluates all conditional and stacking panel rules on
// op against the live battle state (ops, enemies, state) and aggregates them.
// Percentage modifiers fold multiplicatively via mulPct (matching talentpanel.go);
// flat modifiers (ASPD, respawn_time) fold additively.
func EvalConditionalPanels(op *operator, ops []*operator, enemies []*enemy, state *MechBlockCamoState) PanelModifiers {
	var out PanelModifiers
	if op == nil || !op.alive() || state == nil || len(state.Config.ConditionalPanels) == 0 {
		return out
	}

	for i, r := range state.Config.ConditionalPanels {
		scale := 0.0
		switch r.Condition {
		case PanelCondWhenUnblocked:
			if !opHasBlockedEnemy(op) {
				scale = 1.0
			}
		case PanelCondWhenBlocking:
			if opHasBlockedEnemy(op) {
				scale = 1.0
			}
		case PanelCondSkillActive:
			if op.skillActive {
				scale = 1.0
			}
		case PanelCondPassiveSkillActive:
			if op.skillActive && (op.spec.Skill == nil || op.spec.Skill.Passive) {
				scale = 1.0
			}
		case PanelCondAlliesInRange:
			minCnt := r.MinCount
			if minCnt <= 0 {
				minCnt = 1
			}
			if countOtherAlliesInRange(op, ops) >= minCnt {
				scale = 1.0
			}
		case PanelCondEnemiesInRange:
			minCnt := r.MinCount
			if minCnt <= 0 {
				minCnt = 1
			}
			if countAliveEnemiesInRange(op, enemies) >= minCnt {
				scale = 1.0
			}
		case PanelCondHPAboveRatio:
			maxHP := nonRecursiveBaseMaxHP(op)
			if maxHP > 0 && op.hp/maxHP >= r.HPThreshold {
				scale = 1.0
			}
		case PanelCondHPBelowRatio:
			maxHP := nonRecursiveBaseMaxHP(op)
			if maxHP > 0 && op.hp/maxHP <= r.HPThreshold {
				scale = 1.0
			}
		case PanelCondStacks:
			stacks := state.StackCount(r.ruleKey(i))
			if r.MaxStacks > 0 && stacks > r.MaxStacks {
				stacks = r.MaxStacks
			}
			scale = float64(stacks)
		}

		if scale == 0 {
			continue
		}
		eff := r.Value * scale
		switch r.Stat {
		case PanelStatATK:
			out.ATKPct = mulPct(out.ATKPct, eff)
		case PanelStatDEF:
			out.DEFPct = mulPct(out.DEFPct, eff)
		case PanelStatMaxHP:
			out.MaxHPPct = mulPct(out.MaxHPPct, eff)
		case PanelStatASPD:
			out.ASPDFlat += eff
		case PanelStatRespawnTime:
			out.RespawnTimeDelta += eff
		}
	}
	return out
}

// ApplyConditionalATK applies conditional ATK% to curATK on base op.spec.ATK
// (matching skill.go::atk() additive-base-percentage semantics).
func ApplyConditionalATK(op *operator, curATK float64, mods PanelModifiers) float64 {
	if op == nil || mods.ATKPct == 0 {
		return curATK
	}
	return curATK + op.spec.ATK*mods.ATKPct
}

// ApplyConditionalDEF applies conditional DEF% to curDEF on base op.spec.DEF.
func ApplyConditionalDEF(op *operator, curDEF float64, mods PanelModifiers) float64 {
	if op == nil || mods.DEFPct == 0 {
		return curDEF
	}
	return math.Max(0, curDEF+op.spec.DEF*mods.DEFPct)
}

// ApplyConditionalMaxHP applies conditional MaxHP% to curMaxHP.
func ApplyConditionalMaxHP(op *operator, curMaxHP float64, mods PanelModifiers) float64 {
	if op == nil || mods.MaxHPPct == 0 {
		return curMaxHP
	}
	return math.Max(1, curMaxHP*(1+mods.MaxHPPct))
}

// ApplyConditionalInterval applies conditional flat ASPD to curInterval using
// the exact AttackTimingSpec formula when available (matching skill.go::interval()).
func ApplyConditionalInterval(op *operator, curInterval float64, mods PanelModifiers) float64 {
	if op == nil || mods.ASPDFlat == 0 {
		return curInterval
	}
	tSpec := op.spec.AttackTiming
	if p := op.profile(); p != nil && p.AttackTiming != nil {
		tSpec = p.AttackTiming
	}
	if validAttackTiming(tSpec) {
		return timingInterval(tSpec, op.freeAttackSpeed()+op.hpAttackSpeed()+mods.ASPDFlat)
	}
	return math.Max(opsMinInterval, curInterval*100.0/clampASPD(100.0+mods.ASPDFlat))
}

// ApplyConditionalRespawnTime applies conditional respawn time delta (floored at 0).
func ApplyConditionalRespawnTime(baseRespawn float64, mods PanelModifiers) float64 {
	return math.Max(0, baseRespawn+mods.RespawnTimeDelta)
}
