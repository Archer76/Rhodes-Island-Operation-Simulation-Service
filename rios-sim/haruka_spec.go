package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	harukaCharID    = "char_4202_haruka"
	harukaSourceKey = "haruka_4202_source"
	harukaModuleYID = "uniequip_002_haruka"
)

func init() {
	core.RegisterImplementedOperator(harukaCharID, "遥")
	registerOperatorHandler(harukaHandler{})
}

var harukaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		harukaModuleYID: true,
	},
	TraitKeys: map[string]bool{
		"attack@max_target":      true,
		"attack@max_target_heal": true,
		"heal_scale":             true,
	},
	TalentKeys: map[string]bool{
		"damage_resistance": true,
		"heal_scale":        true,
		"interval":          true,
		"max_target_shield": true,
		"prob":              true,
		"sp":                true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack_speed": true,
		},
		2: {
			"ability_range_radius":     true,
			"atk":                      true,
			"atk_scale_extra":          true,
			"attack@max_target_heal_add": true,
			"haruka_s_2[first].atk":    true,
			"max_target_extra":         true,
			"max_target_shield_add":    true,
		},
		3: {
			"atk":                     true,
			"atk_scale":               true,
			"base_attack_time":        true,
			"damage_resistance_scale": true,
			"interval":                true,
			"levitate_duration":       true,
		},
	},
}

type HarukaConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleY bool

	TraitMaxTarget     int     // 1 (modY 2)
	TraitMaxTargetHeal int     // 1 (modY 2)
	TraitHealScale     float64 // 0.75

	T1DmgRes          float64 // 0.30
	T1PopDelay        float64 // 0.50
	T1MaxBubbleTarget int     // 1

	T2HealScale float64 // 0.25 (P5+ 0.28)
	T2ModSPProb float64 // 0 (modY 0.20)
	T2ModSPGain float64 // 0 (modY 1.0)

	S1ASPD float64 // 60.0

	S2AtkPct             float64 // 0.40 (2nd+ cast)
	S2FirstAtkPct        float64 // 0.0
	S2HealTargetAdd      int     // 1
	S2BubbleTargetAdd    int     // 1
	S2SplashRadius       float64 // 1.7
	S2SplashMaxTargets   int     // 3
	S2SplashHealDmgScale float64 // 2.0

	S3AtkPct       float64 // 0.55
	S3BaseAtkTime  float64 // -0.6
	S3ShelterScale float64 // 2.0
	S3LevitateDur  float64 // 4.0
	S3DotInterval  float64 // 1.0
	S3DotAtkScale  float64 // 0.8
}

type harukaBubbleState struct {
	Popping   bool
	PopRemain float64
	LastHP    float64
}

type harukaS3DotState struct {
	Remain    float64
	TickAccum float64
}

type HarukaRuntime struct {
	Config             HarukaConfig
	SkillRangeAbsCells [][2]int
	S2CastCount        int
	BubbleGrantAccum   float64
	Bubbles            map[*operator]*harukaBubbleState
	S3Dots             map[*enemy]*harukaS3DotState
}

func parseHarukaConfig(src *PluginSourceSpec) (HarukaConfig, error) {
	if src == nil {
		return HarukaConfig{}, fmt.Errorf("haruka: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := HarukaConfig{
		Elite:                src.Elite,
		Potential:            src.Potential,
		Slot:                 slot,
		SkillLevel:           src.SkillLevel,
		HasModuleY:           strings.TrimSpace(src.ModuleID) == harukaModuleYID,
		TraitMaxTarget:       1,
		TraitMaxTargetHeal:   1,
		TraitHealScale:       0.75,
		T1DmgRes:             0.30,
		T1PopDelay:           0.50,
		T1MaxBubbleTarget:    1,
		T2HealScale:          0.25,
		S1ASPD:               60.0,
		S2AtkPct:             0.40,
		S2FirstAtkPct:        0.0,
		S2HealTargetAdd:      1,
		S2BubbleTargetAdd:    1,
		S2SplashRadius:       1.7,
		S2SplashMaxTargets:   3,
		S2SplashHealDmgScale: 2.0,
		S3AtkPct:             0.55,
		S3BaseAtkTime:        -0.6,
		S3ShelterScale:       2.0,
		S3LevitateDur:        4.0,
		S3DotInterval:        1.0,
		S3DotAtkScale:        0.8,
	}
	applyTrait := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@max_target"]; ok && v > 0 {
			cfg.TraitMaxTarget = int(math.Round(v))
		}
		if v, ok := nums["attack@max_target_heal"]; ok && v > 0 {
			cfg.TraitMaxTargetHeal = int(math.Round(v))
		}
		if v, ok := nums["heal_scale"]; ok && v > 0 {
			cfg.TraitHealScale = v
		}
	}
	if len(src.TraitCandidate) > 0 {
		applyTrait(src.TraitCandidate)
	}
	if len(src.ModuleTraitOverride) > 0 {
		applyTrait(src.ModuleTraitOverride)
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1DmgRes = v
		}
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.T1PopDelay = v
		}
		if v, ok := nums["max_target_shield"]; ok && v > 0 {
			cfg.T1MaxBubbleTarget = int(math.Round(v))
		}
		if v, ok := nums["heal_scale"]; ok && v > 0 {
			cfg.T2HealScale = v
		}
		if v, ok := nums["prob"]; ok && v > 0 {
			cfg.T2ModSPProb = v
		}
		if v, ok := nums["sp"]; ok && v > 0 {
			cfg.T2ModSPGain = v
		}
	}
	for _, tal := range src.Talents {
		applyTal(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyTal(mTal)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			if v, ok := nums["attack_speed"]; ok && v != 0 {
				cfg.S1ASPD = v
			}
		case 2:
			if v, ok := nums["atk"]; ok && v != 0 {
				cfg.S2AtkPct = v
			}
			if v, ok := nums["haruka_s_2[first].atk"]; ok {
				cfg.S2FirstAtkPct = v
			}
			if v, ok := nums["attack@max_target_heal_add"]; ok && v > 0 {
				cfg.S2HealTargetAdd = int(math.Round(v))
			}
			if v, ok := nums["max_target_shield_add"]; ok && v > 0 {
				cfg.S2BubbleTargetAdd = int(math.Round(v))
			}
			if v, ok := nums["ability_range_radius"]; ok && v > 0 {
				cfg.S2SplashRadius = v
			}
			if v, ok := nums["max_target_extra"]; ok && v > 0 {
				cfg.S2SplashMaxTargets = int(math.Round(v))
			}
			if v, ok := nums["atk_scale_extra"]; ok && v > 0 {
				cfg.S2SplashHealDmgScale = v
			}
		case 3:
			if v, ok := nums["atk"]; ok && v != 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["base_attack_time"]; ok && v != 0 {
				cfg.S3BaseAtkTime = v
			}
			if v, ok := nums["damage_resistance_scale"]; ok && v > 0 {
				cfg.S3ShelterScale = v
			}
			if v, ok := nums["levitate_duration"]; ok && v > 0 {
				cfg.S3LevitateDur = v
			}
			if v, ok := nums["interval"]; ok && v > 0 {
				cfg.S3DotInterval = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3DotAtkScale = v
			}
		}
	}
	return cfg, nil
}

type harukaHandler struct{}

func (harukaHandler) CharID() string { return harukaCharID }

func (harukaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseHarukaConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, harukaSourceKey, src)
}

func (harukaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, harukaSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseHarukaConfig(src)
	if err != nil {
		return err
	}
	// S2 first cast has +0% ATK (2nd+ cast grants +40% ATK & infinite duration via runtime hooks).
	if cfg.Slot == 2 && act != nil && out != nil {
		act.ATK = out.ATK
	}
	return nil
}

func (harukaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, harukaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, harukaClaimSpec), true
}

func (harukaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, harukaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, harukaClaimSpec)
}

func (harukaHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, harukaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, harukaClaimSpec)
}

func (harukaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, harukaSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("haruka: missing %s", harukaSourceKey)
	}
	cfg, err := parseHarukaConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &HarukaRuntime{
		Config:             cfg,
		SkillRangeAbsCells: src.SkillRangeAbsCells,
		Bubbles:            map[*operator]*harukaBubbleState{},
		S3Dots:             map[*enemy]*harukaS3DotState{},
	})
	return nil
}

func (harukaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[HarukaRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.S2CastCount++
		if rt.S2CastCount >= 2 {
			op.skillTimer = 1e9
		}
	}
}

func (harukaHandler) OnSkillDeactivate(op *operator) {}

func (harukaHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[HarukaRuntime](op)
	if !ok {
		return
	}
	rt.Bubbles = map[*operator]*harukaBubbleState{}
	rt.S3Dots = map[*enemy]*harukaS3DotState{}
}

func (harukaHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[HarukaRuntime](o)
	if !ok || rt.Config.Slot != 3 || len(rt.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.SkillRangeAbsCells, true
}

// S2 2nd+ cast: +40% ATK.
func (harukaHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[HarukaRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.S2CastCount < 2 || rt.Config.S2AtkPct == 0 {
		return cur
	}
	return cur + o.spec.ATK*rt.Config.S2AtkPct
}

// S3: BAT -0.6s.
func (harukaHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return base
	}
	rt, ok := getOperatorState[HarukaRuntime](o)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3BaseAtkTime == 0 {
		return base
	}
	return math.Max(0.2, base+rt.Config.S3BaseAtkTime)
}

func (rt *HarukaRuntime) effectiveShelter(op *operator) float64 {
	s := rt.Config.T1DmgRes
	if op != nil && op.skillActive && rt.Config.Slot == 3 && rt.Config.S3ShelterScale > 0 {
		s *= rt.Config.S3ShelterScale
	}
	return math.Min(0.95, math.Max(0, s))
}

// T1 浮光泡影: Shelter on Haruka when she holds a bubble, and arm pop timer on damage.
func (harukaHandler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[HarukaRuntime](op)
	if !ok {
		return amount
	}
	b, has := rt.Bubbles[op]
	if !has || b == nil {
		return amount
	}
	if !b.Popping {
		b.Popping = true
		b.PopRemain = rt.Config.T1PopDelay
	}
	return amount * (1.0 - rt.effectiveShelter(op))
}

// S3: enemies attacking bubbled Haruka are Levitated 4s + 80% ATK/s Arts DoT.
func (harukaHandler) OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (float64, bool) {
	if op == nil || !op.alive() || attacker == nil || !attacker.alive() {
		return rawDmg, false
	}
	rt, ok := getOperatorState[HarukaRuntime](op)
	if !ok {
		return rawDmg, false
	}
	if b, has := rt.Bubbles[op]; has && b != nil {
		if !b.Popping {
			b.Popping = true
			b.PopRemain = rt.Config.T1PopDelay
		}
		if op.skillActive && rt.Config.Slot == 3 {
			harukaTriggerS3Counter(op, rt, attacker)
		}
	}
	return rawDmg, false
}

// HarukaOnAllyAttacked handles an enemy attacking a bubbled ally (applies Shelter, starts pop timer, and triggers S3 Levitate+DoT).
func HarukaOnAllyAttacked(harukaOp *operator, ally *operator, attacker *enemy, rawDmg float64) float64 {
	if harukaOp == nil || !harukaOp.alive() || ally == nil || !ally.alive() {
		return rawDmg
	}
	rt, ok := getOperatorState[HarukaRuntime](harukaOp)
	if !ok {
		return rawDmg
	}
	b, has := rt.Bubbles[ally]
	if !has || b == nil {
		return rawDmg
	}
	if !b.Popping {
		b.Popping = true
		b.PopRemain = rt.Config.T1PopDelay
	}
	if harukaOp.skillActive && rt.Config.Slot == 3 && attacker != nil && attacker.alive() {
		harukaTriggerS3Counter(harukaOp, rt, attacker)
	}
	return rawDmg * (1.0 - rt.effectiveShelter(harukaOp))
}

func harukaTriggerS3Counter(op *operator, rt *HarukaRuntime, attacker *enemy) {
	if attacker == nil || !attacker.alive() {
		return
	}
	attacker.applyLevitate(rt.Config.S3LevitateDur)
	rt.S3Dots[attacker] = &harukaS3DotState{
		Remain:    rt.Config.S3LevitateDur,
		TickAccum: 0,
	}
}

func harukaApplyS2HealSplash(op *operator, rt *HarukaRuntime, healedAlly *operator, healAmt float64, enemies []*enemy, t float64, verdict *Verdict) {
	if op == nil || !op.skillActive || rt.Config.Slot != 2 || healAmt <= 0 || healedAlly == nil {
		return
	}
	radius := rt.Config.S2SplashRadius
	maxTargets := rt.Config.S2SplashMaxTargets
	dmgRaw := healAmt * rt.Config.S2SplashHealDmgScale
	if radius <= 0 || maxTargets <= 0 || dmgRaw <= 0 {
		return
	}
	type cand struct {
		e *enemy
		d float64
	}
	var cands []cand
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		dx := e.position[0] - healedAlly.cell[0]
		dy := e.position[1] - healedAlly.cell[1]
		dist := math.Hypot(dx, dy)
		if dist <= radius+1e-9 {
			cands = append(cands, cand{e: e, d: dist})
		}
	}
	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			if cands[j].d < cands[i].d {
				cands[i], cands[j] = cands[j], cands[i]
			}
		}
	}
	if len(cands) > maxTargets {
		cands = cands[:maxTargets]
	}
	for _, c := range cands {
		dmg := resolveDamage(dmgRaw, "MAGIC", 1.0, c.e.def(), c.e.res(), 0)
		dealt := c.e.takeTyped(dmg, "MAGIC", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !c.e.alive() && !c.e.pendingReborn() && c.e.deathTime < 0 {
			c.e.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: c.e.spec.Name})
			}
		}
	}
}

func harukaGrantBubbles(op *operator, rt *HarukaRuntime, ops []*operator, count int) {
	if op == nil || !op.alive() || count <= 0 {
		return
	}
	rng := op.targetRange()
	var cands []*operator
	for _, ally := range ops {
		if ally == nil || !ally.alive() {
			continue
		}
		if _, has := rt.Bubbles[ally]; has {
			continue
		}
		ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
		if inCells(rng, ac) {
			cands = append(cands, ally)
		}
	}
	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			ri := cands[i].hp / math.Max(1, cands[i].maxHP())
			rj := cands[j].hp / math.Max(1, cands[j].maxHP())
			if rj < ri {
				cands[i], cands[j] = cands[j], cands[i]
			}
		}
	}
	if len(cands) > count {
		cands = cands[:count]
	}
	for _, ally := range cands {
		rt.Bubbles[ally] = &harukaBubbleState{LastHP: ally.hp}
	}
}

func harukaPopBubble(op *operator, rt *HarukaRuntime, ally *operator, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) {
	delete(rt.Bubbles, ally)
	if ally == nil || !ally.alive() {
		return
	}
	// T2 扶摇花火: heal ally for 25% (P6 28%) ATK; modY 20% chance +1 SP.
	healAmt := op.atk() * rt.Config.T2HealScale
	if healAmt > 0 && !ally.unhealable {
		canHeal := true
		if fh, hasFH := operatorHandlerFor(ally.spec.CharID).(FriendlyHealFilter); hasFH && !fh.AcceptsFriendlyHealing(ally) {
			canHeal = false
		}
		if canHeal {
			ally.heal(healAmt)
			harukaApplyS2HealSplash(op, rt, ally, healAmt, enemies, t, verdict)
		}
	}
	if rt.Config.HasModuleY && rt.Config.T2ModSPProb > 0 && rt.Config.T2ModSPGain > 0 {
		if op.probChance(rt.Config.T2ModSPProb, "haruka_t2_sp", t, verdict) && !ally.skillActive {
			ally.sp += rt.Config.T2ModSPGain
		}
	}
	// S1: bubble pop immediately transfers bubble to a nearby un-bubbled ally.
	if op.skillActive && rt.Config.Slot == 1 {
		rng := op.targetRange()
		var best *operator
		bestDist := math.Inf(1)
		for _, other := range ops {
			if other == nil || other == ally || !other.alive() {
				continue
			}
			if _, has := rt.Bubbles[other]; has {
				continue
			}
			oc := [2]int{int(math.RoundToEven(other.cell[0])), int(math.RoundToEven(other.cell[1]))}
			if !inCells(rng, oc) {
				continue
			}
			d := math.Hypot(other.cell[0]-ally.cell[0], other.cell[1]-ally.cell[1])
			if d < bestDist {
				bestDist = d
				best = other
			}
		}
		if best != nil {
			rt.Bubbles[best] = &harukaBubbleState{LastHP: best.hp}
		}
	}
}

func (harukaHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[HarukaRuntime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()

	// During skill: blessing trait heals allies for 75% ATK (1 target, modY 2, S2 +1).
	if op.skillActive {
		maxHeal := rt.Config.TraitMaxTargetHeal
		if rt.Config.Slot == 2 {
			maxHeal += rt.Config.S2HealTargetAdd
		}
		var cands []*operator
		for _, ally := range ops {
			if ally == nil || !ally.alive() || ally.unhealable {
				continue
			}
			if fh, hasFH := operatorHandlerFor(ally.spec.CharID).(FriendlyHealFilter); hasFH && !fh.AcceptsFriendlyHealing(ally) {
				continue
			}
			ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
			if inCells(rng, ac) && ally.hp < ally.maxHP()-1e-9 {
				cands = append(cands, ally)
			}
		}
		if len(cands) == 0 {
			return true
		}
		for i := 0; i < len(cands); i++ {
			for j := i + 1; j < len(cands); j++ {
				ri := cands[i].hp / math.Max(1, cands[i].maxHP())
				rj := cands[j].hp / math.Max(1, cands[j].maxHP())
				if rj < ri {
					cands[i], cands[j] = cands[j], cands[i]
				}
			}
		}
		if maxHeal > 0 && len(cands) > maxHeal {
			cands = cands[:maxHeal]
		}
		healAmt := op.atk() * rt.Config.TraitHealScale
		for _, ally := range cands {
			ally.heal(healAmt)
			harukaApplyS2HealSplash(op, rt, ally, healAmt, enemies, t, verdict)
		}
		return true
	}

	// Outside skill: attack up to TraitMaxTarget (1, modY 2) enemies with Arts damage.
	maxT := rt.Config.TraitMaxTarget
	if maxT <= 1 {
		return false
	}
	var targets []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			targets = append(targets, e)
			if len(targets) >= maxT {
				break
			}
		}
	}
	if len(targets) == 0 {
		return true
	}
	curATK := op.atk()
	for _, e := range targets {
		dmg := resolveDamage(curATK, "MAGIC", 1.0, e.def(), e.res(), 0)
		dealt := e.takeTyped(dmg, "MAGIC", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
			e.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
		}
	}
	return true
}

func (harukaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != harukaCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[HarukaRuntime](op)
		if !ok {
			continue
		}
		if op.skillActive && rt.Config.Slot == 2 && rt.S2CastCount >= 2 && op.skillTimer < 100 {
			op.skillTimer = 1e9
		}

		// T1: every attack interval grants 1 ally in range (S2 +1) a bubble.
		iv := op.interval()
		if iv <= 0 {
			iv = 1.6
		}
		rt.BubbleGrantAccum += dt
		if rt.BubbleGrantAccum+1e-9 >= iv {
			rt.BubbleGrantAccum -= iv
			cnt := rt.Config.T1MaxBubbleTarget
			if op.skillActive && rt.Config.Slot == 2 {
				cnt += rt.Config.S2BubbleTargetAdd
			}
			harukaGrantBubbles(op, rt, ops, cnt)
		}

		// Update bubbles: detect ally damage for Shelter refund + pop countdown.
		shelter := rt.effectiveShelter(op)
		var toPop []*operator
		for ally, b := range rt.Bubbles {
			if ally == nil || !ally.alive() {
				delete(rt.Bubbles, ally)
				continue
			}
			if ally != op && ally.hp < b.LastHP-1e-6 {
				loss := b.LastHP - ally.hp
				if shelter > 0 {
					ally.hp = math.Min(ally.maxHP(), ally.hp+loss*shelter)
				}
				if !b.Popping {
					b.Popping = true
					b.PopRemain = rt.Config.T1PopDelay
				}
				if op.skillActive && rt.Config.Slot == 3 {
					var attacker *enemy
					if len(ally.blocking) > 0 && ally.blocking[0] != nil && ally.blocking[0].alive() {
						attacker = ally.blocking[0]
					} else {
						bestD := math.Inf(1)
						for _, e := range enemies {
							if e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() {
								d := math.Hypot(e.position[0]-ally.cell[0], e.position[1]-ally.cell[1])
								if d < bestD {
									bestD = d
									attacker = e
								}
							}
						}
					}
					if attacker != nil {
						harukaTriggerS3Counter(op, rt, attacker)
					}
				}
			}
			b.LastHP = ally.hp
			if b.Popping {
				b.PopRemain -= dt
				if b.PopRemain <= 1e-9 {
					toPop = append(toPop, ally)
				}
			}
		}
		for _, ally := range toPop {
			harukaPopBubble(op, rt, ally, ops, enemies, t, verdict)
		}

		// S3 Levitate Arts DoT: 80% ATK/s Arts damage over 4s.
		dotIv := rt.Config.S3DotInterval
		if dotIv <= 0 {
			dotIv = 1.0
		}
		for e, st := range rt.S3Dots {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(rt.S3Dots, e)
				continue
			}
			st.Remain -= dt
			st.TickAccum += dt
			for st.TickAccum+1e-9 >= dotIv {
				st.TickAccum -= dotIv
				dmg := resolveDamage(op.atk(), "MAGIC", rt.Config.S3DotAtkScale, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
					e.deathTime = t
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
					}
					break
				}
			}
			if st.Remain <= 1e-9 || !e.alive() {
				delete(rt.S3Dots, e)
			}
		}
	}
}
