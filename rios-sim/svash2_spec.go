package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	svash2CharID    = "char_1045_svash2"
	svash2SourceKey = "svash2_1045_source"
	svash2ModuleXID = "uniequip_002_svash2"
)

func init() {
	core.RegisterImplementedOperator(svash2CharID, "凛御银灰")
	registerOperatorHandler(svash2Handler{})
}

var svash2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		svash2ModuleXID: true,
	},
	TraitKeys: map[string]bool{},
	TalentKeys: map[string]bool{
		"atk":                                 true,
		"cnt":                                 true,
		"def":                                 true,
		"hp_recovery_per_sec_by_max_hp_ratio": true,
		"interval":                            true,
		"multiplier_max_offset":               true,
		"respawn_time":                        true,
		"sp":                                  true,
		"value":                               true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"cost":                    true,
			"svash2_s_1[deck].cost":   true,
			"svash2_s_1[deck].shield": true,
			"token_cost_modify":       true,
		},
		2: {
			"atk_scale":          true,
			"cnt":                true,
			"cold":               true,
			"cost":               true,
			"cost_scale_display": true,
			"max_stack_cnt":      true,
			"max_target":         true,
			"range_id":           true,
			"token_cost_modify":  true,
		},
		3: {
			"bird_atk_scale":              true,
			"change_cnt":                  true,
			"cnt":                         true,
			"cost_reduce_max":             true,
			"damage_scale":                true,
			"damage_scale_display":        true,
			"range_id":                    true,
			"svash2_s_3[cost].cost":       true,
			"svash2_s_3[cost].interval":   true,
			"svash2_s_3[start_cost].cost": true,
			"weak[limit]":                 true,
		},
	},
}

type Svash2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	T1InitSP              float64 // 4.0
	T1RespawnScale        float64 // 0.80 (modX 0.75)
	T1ModAtkPct           float64 // 0 (modX 0.10)
	T1ModFirstCostReduce  float64 // 0 (modX -4.0)
	T1ModRetreatCapOffset float64 // 0 (modX -0.25)

	T2DefAdd      float64 // 60 (P5+ 80)
	T2RegenRate   float64 // 0.015 (P5+ 0.02)
	T2DoubleAfter float64 // 15.0

	S1CostGain        float64 // 10.0
	S1DeckCostReduce  float64 // 5.0
	S1DeckShieldRatio float64 // 0.50

	S2AtkScale  float64 // 3.8
	S2MaxTarget int     // 6
	S2ColdDur   float64 // 6.0

	S3StartCost    float64 // 9.0
	S3TickCost     float64 // 1.0
	S3TickInterval float64 // 2.0
	S3BirdAtkScale float64 // 2.0
	S3DamageScale  float64 // 1.3 (30% Fragile)
}

type svash2AllyShield struct {
	HP     float64
	LastHP float64
}

type Svash2Runtime struct {
	Config             Svash2Config
	SkillRangeAbsCells [][2]int

	OnFieldTime float64
	PendingCost float64

	S1NextAllyCostReduce float64
	S1NextAllyShield     float64
	AllyShields          map[*operator]*svash2AllyShield

	NeedS2Cast bool

	S3CostAccum   float64
	S3CostEmitted float64
	S3CostTarget  float64

	AppliedKjeragDef map[*operator]float64
	LeftDeckAllies   map[*operator]bool
}

func parseSvash2Config(src *PluginSourceSpec) (Svash2Config, error) {
	if src == nil {
		return Svash2Config{}, fmt.Errorf("svash2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := Svash2Config{
		Elite:             src.Elite,
		Potential:         src.Potential,
		Slot:              slot,
		SkillLevel:        src.SkillLevel,
		HasModuleX:        strings.TrimSpace(src.ModuleID) == svash2ModuleXID,
		T1InitSP:          4.0,
		T1RespawnScale:    0.80,
		T2DefAdd:          60.0,
		T2RegenRate:       0.015,
		T2DoubleAfter:     15.0,
		S1CostGain:        10.0,
		S1DeckCostReduce:  5.0,
		S1DeckShieldRatio: 0.50,
		S2AtkScale:        3.8,
		S2MaxTarget:       6,
		S2ColdDur:         6.0,
		S3StartCost:       9.0,
		S3TickCost:        1.0,
		S3TickInterval:    2.0,
		S3BirdAtkScale:    2.0,
		S3DamageScale:     1.3,
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["sp"]; ok && v > 0 {
			cfg.T1InitSP = v
		}
		if v, ok := nums["respawn_time"]; ok && v > 0 {
			cfg.T1RespawnScale = v
		}
		if v, ok := nums["atk"]; ok && v != 0 {
			cfg.T1ModAtkPct = v
		}
		if v, ok := nums["value"]; ok && v != 0 {
			cfg.T1ModFirstCostReduce = v
		}
		if v, ok := nums["multiplier_max_offset"]; ok && v != 0 {
			cfg.T1ModRetreatCapOffset = v
		}
		if v, ok := nums["def"]; ok && v > 0 {
			cfg.T2DefAdd = v
		}
		if v, ok := nums["hp_recovery_per_sec_by_max_hp_ratio"]; ok && v > 0 {
			cfg.T2RegenRate = v
		}
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.T2DoubleAfter = v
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
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S1CostGain = v
			}
			if v, ok := nums["svash2_s_1[deck].cost"]; ok && v > 0 {
				cfg.S1DeckCostReduce = v
			}
			if v, ok := nums["svash2_s_1[deck].shield"]; ok && v > 0 {
				cfg.S1DeckShieldRatio = v
			}
		case 2:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["max_target"]; ok && v > 0 {
				cfg.S2MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["cold"]; ok && v > 0 {
				cfg.S2ColdDur = v
			}
		case 3:
			if v, ok := nums["svash2_s_3[start_cost].cost"]; ok && v > 0 {
				cfg.S3StartCost = v
			}
			if v, ok := nums["svash2_s_3[cost].cost"]; ok && v > 0 {
				cfg.S3TickCost = v
			}
			if v, ok := nums["svash2_s_3[cost].interval"]; ok && v > 0 {
				cfg.S3TickInterval = v
			}
			if v, ok := nums["bird_atk_scale"]; ok && v > 0 {
				cfg.S3BirdAtkScale = v
			}
			if v, ok := nums["damage_scale"]; ok && v > 0 {
				cfg.S3DamageScale = v
			}
		}
	}
	return cfg, nil
}

type svash2Handler struct{}

func (svash2Handler) CharID() string { return svash2CharID }

func (svash2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseSvash2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, svash2SourceKey, src)
}

func (svash2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, svash2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseSvash2Config(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if sk != nil {
			sk.AutoTrigger = true
			sk.Infinite = false
			sk.Duration = 0
		}
	case 2:
		if sk != nil {
			sk.Infinite = false
			sk.Duration = 0
		}
	}
	return nil
}

func (svash2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, svash2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, svash2ClaimSpec), true
}

func (svash2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, svash2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, svash2ClaimSpec)
}

func (svash2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, svash2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, svash2ClaimSpec)
}

func (svash2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, svash2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("svash2: missing %s", svash2SourceKey)
	}
	cfg, err := parseSvash2Config(src)
	if err != nil {
		return err
	}
	rt := &Svash2Runtime{
		Config:             cfg,
		SkillRangeAbsCells: src.SkillRangeAbsCells,
		AllyShields:        map[*operator]*svash2AllyShield{},
		AppliedKjeragDef:   map[*operator]float64{},
		LeftDeckAllies:     map[*operator]bool{},
	}
	setOperatorState(op, rt)

	// T1 开放性开局: grants self +4 initial SP & -20% (modX -25%) redeploy time.
	if cfg.T1InitSP > 0 {
		op.sp += cfg.T1InitSP
	}
	if cfg.T1RespawnScale > 0 && cfg.T1RespawnScale < 1.0 && op.spec.RedeployTime > 0 {
		op.spec.RedeployTime *= cfg.T1RespawnScale
	}
	return nil
}

func (svash2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Svash2Runtime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		rt.PendingCost += rt.Config.S1CostGain
		rt.S1NextAllyCostReduce = rt.Config.S1DeckCostReduce
		rt.S1NextAllyShield = op.maxHP() * rt.Config.S1DeckShieldRatio
	case 2:
		rt.NeedS2Cast = true
	case 3:
		rt.PendingCost += rt.Config.S3StartCost
		rt.S3CostAccum = 0
		rt.S3CostEmitted = 0
		rt.S3CostTarget = 24.0
		if rt.Config.S3TickInterval > 0 && rt.Config.S3TickCost > 0 {
			rt.S3CostTarget = math.Floor(48.0/rt.Config.S3TickInterval) * rt.Config.S3TickCost
		}
	}
}

func (svash2Handler) OnSkillDeactivate(op *operator) {}

func (svash2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Svash2Runtime](op)
	if !ok {
		return
	}
	for ally, delta := range rt.AppliedKjeragDef {
		if ally != nil {
			ally.spec.DEF -= delta
		}
	}
	rt.AppliedKjeragDef = map[*operator]float64{}
	rt.AllyShields = map[*operator]*svash2AllyShield{}
	rt.LeftDeckAllies = map[*operator]bool{}
}

func (svash2Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[Svash2Runtime](o)
	if !ok || (rt.Config.Slot != 2 && rt.Config.Slot != 3) || len(rt.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.SkillRangeAbsCells, true
}

// T1 (modX): +10% ATK for self.
func (svash2Handler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Svash2Runtime](o)
	if !ok || !rt.Config.HasModuleX || rt.Config.T1ModAtkPct <= 0 {
		return cur
	}
	return cur + o.spec.ATK*rt.Config.T1ModAtkPct
}

// T1 (modX): +10% ATK for left-deck allies deployed while Svash2 is on field.
func (svash2Handler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || target == nil || target == provider || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[Svash2Runtime](provider)
	if !ok || !rt.Config.HasModuleX || rt.Config.T1ModAtkPct <= 0 {
		return 0
	}
	if rt.LeftDeckAllies[target] {
		return rt.Config.T1ModAtkPct
	}
	return 0
}

func (rt *Svash2Runtime) t2Multiplier() float64 {
	if rt.Config.T2DoubleAfter > 0 && rt.OnFieldTime+1e-9 >= rt.Config.T2DoubleAfter {
		return 2.0
	}
	return 1.0
}

// T2 雪境先驱: +60 (P6 +80) DEF to self (Kjerag), doubled after 15s on field.
func (svash2Handler) ModifyDEF(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Svash2Runtime](o)
	if !ok || rt.Config.T2DefAdd <= 0 {
		return cur
	}
	return cur + rt.Config.T2DefAdd*rt.t2Multiplier()
}

// T1 & S1 deck effects on newly deployed ally.
func (svash2Handler) OnTileOperatorDeployed(listener *operator, cell [2]int, deployed *operator, ops []*operator, t float64, verdict *Verdict) {
	if listener == nil || !listener.alive() || deployed == nil || deployed == listener || !deployed.alive() {
		return
	}
	rt, ok := getOperatorState[Svash2Runtime](listener)
	if !ok {
		return
	}
	// T1: left-deck allies gain +4 initial SP & -20% (modX -25%) redeploy time (+10% ATK via AllyATKPctFor).
	rt.LeftDeckAllies[deployed] = true
	if rt.Config.T1InitSP > 0 {
		deployed.sp += rt.Config.T1InitSP
	}
	if rt.Config.T1RespawnScale > 0 && rt.Config.T1RespawnScale < 1.0 && deployed.spec.RedeployTime > 0 {
		deployed.spec.RedeployTime *= rt.Config.T1RespawnScale
	}
	// S1: next ally -5 cost (refunded as DP) & 50% Svash2 maxHP shield on deploy.
	if rt.S1NextAllyCostReduce > 0 || rt.S1NextAllyShield > 0 {
		if rt.S1NextAllyCostReduce > 0 {
			rt.PendingCost += rt.S1NextAllyCostReduce
			rt.S1NextAllyCostReduce = 0
		}
		if rt.S1NextAllyShield > 0 {
			rt.AllyShields[deployed] = &svash2AllyShield{
				HP:     rt.S1NextAllyShield,
				LastHP: deployed.hp,
			}
			rt.S1NextAllyShield = 0
		}
	}
}

func (svash2Handler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	total := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != svash2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Svash2Runtime](op)
		if !ok {
			continue
		}
		if rt.PendingCost > 0 {
			total += rt.PendingCost
			rt.PendingCost = 0
		}
		// S3: +1 DP every 2s (24 DP over 48s).
		if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3TickInterval > 0 && rt.Config.S3TickCost > 0 && rt.S3CostEmitted < rt.S3CostTarget {
			rt.S3CostAccum += dt
			for rt.S3CostAccum+1e-9 >= rt.Config.S3TickInterval && rt.S3CostEmitted < rt.S3CostTarget {
				rt.S3CostAccum -= rt.Config.S3TickInterval
				step := rt.Config.S3TickCost
				if rt.S3CostEmitted+step > rt.S3CostTarget {
					step = rt.S3CostTarget - rt.S3CostEmitted
				}
				rt.S3CostEmitted += step
				total += step
			}
		}
	}
	return total
}

// S3: line attacks deal 200% ATK phys + 30% Fragile (damage_scale=1.3) + anti-stealth.
func (svash2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	rt, ok := getOperatorState[Svash2Runtime](op)
	if !ok || rt.Config.Slot != 3 {
		return false
	}
	rng := op.targetRange()
	var targets []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			targets = append(targets, e)
		}
	}
	if len(targets) == 0 {
		return true
	}
	curATK := op.atk()
	fragileRatio := math.Max(0, rt.Config.S3DamageScale-1.0)
	for _, e := range targets {
		e.antiStealth = true
		if e.antiStealthTimer < 0.5 {
			e.antiStealthTimer = 0.5
		}
		if fragileRatio > 0 {
			e.fragile.Add("svash2_s3", fragileRatio, 5.0)
		}
		dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.S3BirdAtkScale, e.def(), e.res(), 0)
		dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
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

func (svash2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != svash2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Svash2Runtime](op)
		if !ok {
			continue
		}
		rt.OnFieldTime += dt
		t2Mult := rt.t2Multiplier()

		// T2 雪境先驱: Kjerag allies immune to Frozen, +60 (P6 +80) DEF & 1.5% (P6 2%) maxHP/s regen; doubles after 15s.
		for _, ally := range ops {
			if ally == nil || !ally.alive() {
				continue
			}
			isKjerag := ally == op || strings.EqualFold(strings.TrimSpace(ally.spec.NationID), "kjerag")
			if !isKjerag {
				continue
			}
			if ally.freezeTimer > 0 {
				ally.freezeTimer = 0
			}
			if ally != op && rt.Config.T2DefAdd > 0 {
				want := rt.Config.T2DefAdd * t2Mult
				prev := rt.AppliedKjeragDef[ally]
				if math.Abs(want-prev) > 1e-9 {
					ally.spec.DEF += want - prev
					rt.AppliedKjeragDef[ally] = want
				}
			}
			if rt.Config.T2RegenRate > 0 && dt > 0 {
				ally.heal(ally.maxHP() * rt.Config.T2RegenRate * t2Mult * dt)
			}
		}

		// S1 ally deploy shield absorption.
		for ally, sh := range rt.AllyShields {
			if ally == nil || !ally.alive() || sh == nil || sh.HP <= 0 {
				delete(rt.AllyShields, ally)
				continue
			}
			if ally.hp < sh.LastHP-1e-6 {
				loss := sh.LastHP - ally.hp
				absorb := math.Min(loss, sh.HP)
				ally.hp = math.Min(ally.maxHP(), ally.hp+absorb)
				sh.HP -= absorb
			}
			sh.LastHP = ally.hp
			if sh.HP <= 1e-9 {
				delete(rt.AllyShields, ally)
			}
		}

		// S2 instant cast: 380% ATK phys to up to 6 enemies in range (3-7) + 6s Cold + anti-stealth.
		if rt.NeedS2Cast {
			rt.NeedS2Cast = false
			rng := rt.SkillRangeAbsCells
			if len(rng) == 0 {
				rng = op.targetRange()
			}
			var targets []*enemy
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					targets = append(targets, e)
					if rt.Config.S2MaxTarget > 0 && len(targets) >= rt.Config.S2MaxTarget {
						break
					}
				}
			}
			curATK := op.atk()
			for _, e := range targets {
				e.antiStealth = true
				if e.antiStealthTimer < rt.Config.S2ColdDur {
					e.antiStealthTimer = rt.Config.S2ColdDur
				}
				dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.S2AtkScale, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
					e.deathTime = t
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
					}
					continue
				}
				if e.alive() && rt.Config.S2ColdDur > 0 {
					e.applyCold(rt.Config.S2ColdDur, true)
				}
			}
		}

		// S3 active: continuous anti-stealth inside range.
		if op.skillActive && rt.Config.Slot == 3 {
			rng := op.targetRange()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					e.antiStealth = true
					if e.antiStealthTimer < 0.25 {
						e.antiStealthTimer = 0.25
					}
				}
			}
		}
	}
}
