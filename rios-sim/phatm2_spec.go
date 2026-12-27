package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	phatm2CharID    = "char_1042_phatm2"
	phatm2SourceKey = "phatm2_1042_source"
	phatm2ModuleXID = "uniequip_002_phatm2"
)

func init() {
	core.RegisterImplementedOperator(phatm2CharID, "酒神")
	registerOperatorHandler(phatm2Handler{})
}

var phatm2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		phatm2ModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{
		"attack@ep_damage_ratio": true,
		"attack_speed":           true,
		"ep_damage_ratio":        true,
		"range_radius":           true,
		"value":                  true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale":       true,
			"ep_damage_scale": true,
			"times":           true,
			"unmove":          true,
		},
		2: {
			"atk_scale":               true,
			"attack@projectile_range": true,
			"attack_speed":            true,
			"buff_time":               true,
			"cnt":                     true,
			"ep_damage_ratio_token":   true,
			"interval_damage":         true,
			"max_target":              true,
			"sluggish":                true,
			"talent@range_radius":     true,
		},
		3: {
			"atk":                                 true,
			"ep_damage_ratio":                     true,
			"interval":                            true,
			"phatm2_s_3[token_cooldown].interval": true,
			"talent@ep_break_recover_speed":       true,
		},
	},
}

type Phatm2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	ModEliteBossEPScale float64 // 1.0 (modX 1.18 vs ELITE/BOSS)

	T1DirectEPRatio float64 // 0.30 (P3+ 0.33)
	T1SplashEPRatio float64 // 0.20 (P3+ 0.23)
	T1SplashRadius  float64 // 1.3

	T2BurstASPDDelta  float64 // -12 (P5+ -16, modX -20/-24)
	T2AttackTriggerEP float64 // 70 (modX 90)

	S1AtkScale    float64 // 1.5
	S1HitTimes    int     // 2
	S1BindDur     float64 // 3.0
	S1BindEPScale float64 // 1.8

	S2ASPD          float64 // 35.0
	S2SplashRadius  float64 // 1.5
	S2LureAtkScale  float64 // 1.5
	S2LureEPRatio   float64 // 0.25
	S2LureInterval  float64 // 0.5
	S2LureMaxTarget int     // 4
	S2LureSluggish  float64 // 6.0
	S2LureBuffTime  float64 // 6.0

	S3AtkPct         float64 // 1.25
	S3DotEPRatio     float64 // 0.10
	S3DotInterval    float64 // 1.0
	S3BurstCoolSpeed float64 // 0.50 (+50% burst cooldown recovery)
}

type Phatm2Runtime struct {
	Config             Phatm2Config
	SkillRangeAbsCells [][2]int

	S1Armed      bool
	S1BindTimers map[*enemy]float64

	S2Lure  *phatm2Lure
	S2Ready float64
	S2Tiles [][2]int

	S3DotTargets map[*enemy]float64

	AppliedBurstAspd map[*enemy]float64
	EnemyHitCounts   map[*enemy]int
}

func parsePhatm2Config(src *PluginSourceSpec) (Phatm2Config, error) {
	if src == nil {
		return Phatm2Config{}, fmt.Errorf("phatm2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := Phatm2Config{
		Elite:               src.Elite,
		Potential:           src.Potential,
		Slot:                slot,
		SkillLevel:          src.SkillLevel,
		HasModuleX:          strings.TrimSpace(src.ModuleID) == phatm2ModuleXID,
		ModEliteBossEPScale: 1.0,
		T1DirectEPRatio:     0.30,
		T1SplashEPRatio:     0.20,
		T1SplashRadius:      1.3,
		T2BurstASPDDelta:    -12.0,
		T2AttackTriggerEP:   70.0,
		S1AtkScale:          1.5,
		S1HitTimes:          2,
		S1BindDur:           3.0,
		S1BindEPScale:       1.8,
		S2ASPD:              35.0,
		S2SplashRadius:      1.5,
		S2LureAtkScale:      1.5,
		S2LureEPRatio:       0.25,
		S2LureInterval:      0.5,
		S2LureMaxTarget:     4,
		S2LureSluggish:      6.0,
		S2LureBuffTime:      6.0,
		S3AtkPct:            1.25,
		S3DotEPRatio:        0.10,
		S3DotInterval:       1.0,
		S3BurstCoolSpeed:    0.50,
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["ep_damage_scale"]; ok && v > 0 {
			cfg.ModEliteBossEPScale = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@ep_damage_ratio"]; ok && v > 0 {
			cfg.T1DirectEPRatio = v
		}
		if v, ok := nums["ep_damage_ratio"]; ok && v > 0 {
			cfg.T1SplashEPRatio = v
		}
		if v, ok := nums["range_radius"]; ok && v > 0 {
			cfg.T1SplashRadius = v
		}
		if v, ok := nums["attack_speed"]; ok && v != 0 {
			cfg.T2BurstASPDDelta = v
		}
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.T2AttackTriggerEP = v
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
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S1AtkScale = v
			}
			if v, ok := nums["times"]; ok && v > 0 {
				cfg.S1HitTimes = int(math.Round(v))
			}
			if v, ok := nums["unmove"]; ok && v > 0 {
				cfg.S1BindDur = v
			}
			if v, ok := nums["ep_damage_scale"]; ok && v > 0 {
				cfg.S1BindEPScale = v
			}
		case 2:
			if v, ok := nums["attack_speed"]; ok && v != 0 {
				cfg.S2ASPD = v
			}
			if v, ok := nums["talent@range_radius"]; ok && v > 0 {
				cfg.S2SplashRadius = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2LureAtkScale = v
			}
			if v, ok := nums["ep_damage_ratio_token"]; ok && v > 0 {
				cfg.S2LureEPRatio = v
			}
			if v, ok := nums["interval_damage"]; ok && v > 0 {
				cfg.S2LureInterval = v
			}
			if v, ok := nums["max_target"]; ok && v > 0 {
				cfg.S2LureMaxTarget = int(math.Round(v))
			}
			if v, ok := nums["sluggish"]; ok && v > 0 {
				cfg.S2LureSluggish = v
			}
			if v, ok := nums["buff_time"]; ok && v > 0 {
				cfg.S2LureBuffTime = v
			}
		case 3:
			if v, ok := nums["atk"]; ok && v != 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["ep_damage_ratio"]; ok && v > 0 {
				cfg.S3DotEPRatio = v
			}
			if v, ok := nums["interval"]; ok && v > 0 {
				cfg.S3DotInterval = v
			}
			if v, ok := nums["talent@ep_break_recover_speed"]; ok && v > 0 {
				cfg.S3BurstCoolSpeed = v
			}
		}
	}
	return cfg, nil
}

type phatm2Handler struct{}

func (phatm2Handler) CharID() string { return phatm2CharID }

func (phatm2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parsePhatm2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, phatm2SourceKey, src)
}

func (phatm2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, phatm2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parsePhatm2Config(src)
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
			sk.Infinite = true
		}
	}
	return nil
}

func (phatm2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, phatm2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, phatm2ClaimSpec), true
}

func (phatm2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, phatm2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, phatm2ClaimSpec)
}

func (phatm2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, phatm2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, phatm2ClaimSpec)
}

func (phatm2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, phatm2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("phatm2: missing %s", phatm2SourceKey)
	}
	cfg, err := parsePhatm2Config(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &Phatm2Runtime{
		Config:             cfg,
		S2Tiles:            src.DeployableMeleeCells,
		SkillRangeAbsCells: src.SkillRangeAbsCells,
		S1BindTimers:       map[*enemy]float64{},
		S3DotTargets:       map[*enemy]float64{},
		AppliedBurstAspd:   map[*enemy]float64{},
		EnemyHitCounts:     map[*enemy]int{},
	})
	return nil
}

func (phatm2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		rt.S1Armed = true

	}
}

func (phatm2Handler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 3 {
		rt.S3DotTargets = map[*enemy]float64{}
	}
}

func (phatm2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok {
		return
	}
	for e, delta := range rt.AppliedBurstAspd {
		if e != nil {
			e.dminonAspdDown = math.Max(0, e.dminonAspdDown-delta)
		}
	}
	rt.AppliedBurstAspd = map[*enemy]float64{}
	rt.S1BindTimers = map[*enemy]float64{}
	rt.S3DotTargets = map[*enemy]float64{}
	rt.EnemyHitCounts = map[*enemy]int{}
	if rt.S2Lure != nil && op.sim != nil {
		cancelAttractFrom(op, op.sim.operatorEnemies())
	}
	rt.S2Lure = nil
}

func (phatm2Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[Phatm2Runtime](o)
	if !ok || rt.Config.Slot != 3 || len(rt.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.SkillRangeAbsCells, true
}

func (rt *Phatm2Runtime) epScaleFor(target *enemy) float64 {
	scale := 1.0
	if target == nil {
		return scale
	}
	if rt.Config.HasModuleX && rt.Config.ModEliteBossEPScale > 1.0 {
		lt := strings.ToUpper(strings.TrimSpace(target.spec.LevelType))
		if lt == "ELITE" || lt == "BOSS" {
			scale *= rt.Config.ModEliteBossEPScale
		}
	}
	if rem, has := rt.S1BindTimers[target]; has && rem > 0 && rt.Config.S1BindEPScale > 0 {
		scale *= rt.Config.S1BindEPScale
	}
	return scale
}

func (rt *Phatm2Runtime) applySanityEP(op *operator, target *enemy, baseAmt, t float64) bool {
	if op == nil || target == nil || !target.alive() || baseAmt <= 0 {
		return false
	}
	amt := baseAmt * rt.epScaleFor(target)
	burst := target.applyElementDamage(elemSanity, amt, op, t)
	if op.skillActive && rt.Config.Slot == 3 && !burst && !target.elemBursts[elemSanity].active {
		if _, exists := rt.S3DotTargets[target]; !exists {
			rt.S3DotTargets[target] = 0
		}
	}
	return burst
}

func (rt *Phatm2Runtime) applyT1AttackEP(op *operator, target *enemy, enemies []*enemy, t float64) {
	if op == nil || target == nil {
		return
	}
	curATK := op.atk()
	if target.alive() && rt.Config.T1DirectEPRatio > 0 {
		rt.applySanityEP(op, target, curATK*rt.Config.T1DirectEPRatio, t)
	}
	splashR := rt.Config.T1SplashRadius
	if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2SplashRadius > 0 {
		splashR = rt.Config.S2SplashRadius
	}
	if rt.Config.T1SplashEPRatio > 0 && splashR > 0 {
		splashBase := curATK * rt.Config.T1SplashEPRatio
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
				continue
			}
			d := math.Hypot(e.position[0]-target.position[0], e.position[1]-target.position[1])
			if d <= splashR+1e-9 {
				rt.applySanityEP(op, e, splashBase, t)
			}
		}
	}
}

// T1 形为心役 on normal hits.
func (phatm2Handler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() {
		return
	}
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok {
		return
	}
	rt.applyT1AttackEP(op, target, enemies, t)
}

// S1: 2-hit 150% ATK Arts + 3s Bind, target takes 1.8x Nervous Impairment during Bind.
func (phatm2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok || !rt.S1Armed {
		return false
	}
	rng := op.targetRange()
	var target *enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			target = e
			break
		}
	}
	if target == nil {
		return true
	}
	rt.S1Armed = false
	if rt.Config.S1BindDur > 0 {
		target.applyBind(rt.Config.S1BindDur)
		rt.S1BindTimers[target] = rt.Config.S1BindDur
	}
	hits := rt.Config.S1HitTimes
	if hits <= 0 {
		hits = 2
	}
	curATK := op.atk()
	for i := 0; i < hits; i++ {
		if !target.alive() {
			break
		}
		dmg := resolveDamage(curATK, "MAGIC", rt.Config.S1AtkScale, target.def(), target.res(), 0)
		dealt := target.takeTyped(dmg, "MAGIC", op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
			break
		}
	}
	rt.applyT1AttackEP(op, target, enemies, t)
	return true
}

func (phatm2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != phatm2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Phatm2Runtime](op)
		if !ok {
			continue
		}

		// Tick S1 Bind EP amplification timers.
		for e, rem := range rt.S1BindTimers {
			rem -= dt
			if rem <= 1e-9 || e == nil || !e.alive() {
				delete(rt.S1BindTimers, e)
			} else {
				rt.S1BindTimers[e] = rem
			}
		}

		// T2 堕梦:
		// 1) Enemies in Nervous Impairment burst suffer -12/-16/-20/-24 ASPD.
		// 2) Enemies attacking inside range take 70 (modX 90) Nervous Impairment.
		aspdDown := math.Abs(rt.Config.T2BurstASPDDelta)
		rng := op.targetRange()
		for _, e := range enemies {
			if e == nil {
				continue
			}
			if e.alive() && e.elemBursts[elemSanity].active && aspdDown > 0 {
				if prev, applied := rt.AppliedBurstAspd[e]; !applied {
					e.dminonAspdDown += aspdDown
					rt.AppliedBurstAspd[e] = aspdDown
				} else if math.Abs(prev-aspdDown) > 1e-9 {
					e.dminonAspdDown += aspdDown - prev
					rt.AppliedBurstAspd[e] = aspdDown
				}
			} else if prev, applied := rt.AppliedBurstAspd[e]; applied {
				e.dminonAspdDown = math.Max(0, e.dminonAspdDown-prev)
				delete(rt.AppliedBurstAspd, e)
			}

			if e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() {
				prevHits, seen := rt.EnemyHitCounts[e]
				if !seen {
					rt.EnemyHitCounts[e] = e.hits
				} else if e.hits > prevHits {
					diff := e.hits - prevHits
					rt.EnemyHitCounts[e] = e.hits
					ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
					if inCells(rng, ec) && rt.Config.T2AttackTriggerEP > 0 {
						for k := 0; k < diff; k++ {
							rt.applySanityEP(op, e, rt.Config.T2AttackTriggerEP, t)
						}
					}
				}
			}
		}

		if rt.S2Lure != nil {
			rt.tickLure(op, enemies, t, verdict)
		}

		// S3: enemies hit by Nervous Impairment take 10% ATK/s Nervous Impairment until burst,
		// and Nervous Impairment burst cooldown recovery +50%.
		if op.skillActive && rt.Config.Slot == 3 {
			dotIv := rt.Config.S3DotInterval
			if dotIv <= 0 {
				dotIv = 1.0
			}
			for e, accum := range rt.S3DotTargets {
				if e == nil || !e.alive() || e.elemBursts[elemSanity].active {
					delete(rt.S3DotTargets, e)
					continue
				}
				accum += dt
				for accum+1e-9 >= dotIv {
					accum -= dotIv
					if rt.applySanityEP(op, e, op.atk()*rt.Config.S3DotEPRatio, t) {
						delete(rt.S3DotTargets, e)
						break
					}
				}
				if _, still := rt.S3DotTargets[e]; still {
					rt.S3DotTargets[e] = accum
				}
			}
			if rt.Config.S3BurstCoolSpeed > 0 {
				extraCool := dt * rt.Config.S3BurstCoolSpeed
				for _, e := range enemies {
					if e == nil || !e.alive() || e.element == nil {
						continue
					}
					if e.element.cool[elemSanity] > 0 {
						e.element.cool[elemSanity] -= extraCool
						if e.element.cool[elemSanity] <= 0 {
							e.element.cool[elemSanity] = 0
							e.element.ep[elemSanity] = e.element.max
							e.elemBursts[elemSanity].active = false
						}
					}
				}
			}
		}
	}
}

// The S2 token has its own deployment clock. Neither activating S2 nor
// ticking an already active skill grants a new ATK snapshot.
type phatm2Lure struct {
	atk, expires, radius, redeploy, nextScan, nextHit, end float64
	center                                                 [2]float64
	cells                                                  [][2]int
	targets                                                []*enemy
	released                                               bool
}

func (phatm2Handler) OnEntityDeploy(ctx *EntityDeployContext, op *operator, d EntityDeploySpec) (bool, error) {
	rt, ok := getOperatorState[Phatm2Runtime](op)
	if !ok || rt.Config.Slot != 2 {
		return false, nil
	}
	const token = "token_10054_phatm2_encdool"
	if !op.skillActive || !op.alive() || rt.S2Lure != nil || ctx.T+1e-9 < rt.S2Ready ||
		(d.TokenKey != "" && d.TokenKey != token) || len(rt.S2Tiles) > 0 && !inCells(rt.S2Tiles, d.Position) {
		ctx.RecordRejection(token, "S2 summon unavailable")
		return true, nil
	}
	if ctx.Ops != nil {
		for _, ally := range *ctx.Ops {
			if ally != nil && ally.alive() && mrOpCell(ally) == d.Position {
				ctx.RecordRejection(token, "occupied tile")
				return true, nil
			}
		}
	}
	tbl, err := loadExcelTableRecords("character_table")
	if err != nil {
		return true, err
	}
	var ch struct {
		Phases []struct {
			RangeID             string
			AttributesKeyFrames []struct {
				Data struct {
					Cost        int
					RespawnTime float64
				}
			}
		}
	}
	if err := json.Unmarshal(tbl[token], &ch); err != nil {
		return true, err
	}
	meta, err := SkillMetaFor("sktok_phatm2_encdool_2", rt.Config.SkillLevel)
	if err != nil {
		return true, err
	}
	radius, duration := bbFloat(meta.Blackboard, "ability_range_radius"), bbFloat(meta.Blackboard, "interval")
	if len(ch.Phases) == 0 || len(ch.Phases[0].AttributesKeyFrames) == 0 || duration <= 0 || radius <= 0 {
		return true, &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{{ID: "phatm2.s2.token", Status: "unimplemented", Source: token, Reason: "missing summon stats"}}}
	}
	phase := ch.Phases[0] // fixed token cost, range and redeployment time across promotions
	stats := phase.AttributesKeyFrames[0].Data
	cells, _, _, err := operatorRange(phase.RangeID, "Right", d.Position, true)
	if err != nil {
		return true, err
	}
	if !ctx.SpendCost(stats.Cost) {
		ctx.RecordCostDenied(token, stats.Cost)
		return true, nil
	}
	rt.S2Lure = &phatm2Lure{atk: op.atk(), center: [2]float64{float64(d.Position[0]), float64(d.Position[1])}, cells: cells,
		expires: ctx.T + duration, nextScan: ctx.T + 0.1, radius: radius, redeploy: stats.RespawnTime}
	ctx.RecordEvent("entity_deploy", token)
	return true, nil
}

func (l *phatm2Lure) contains(e *enemy) bool {
	if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
		return false
	}
	x, y := e.cell()
	return inCells(l.cells, [2]int{x, y})
}

func (rt *Phatm2Runtime) tickLure(op *operator, enemies []*enemy, t float64, verdict *Verdict) {
	l := rt.S2Lure
	if !l.released {
		if t+1e-9 >= l.nextScan && t < l.expires {
			l.nextScan = t + 0.1
			for _, priority := range []bool{true, false} {
				for _, e := range enemies {
					if len(l.targets) >= rt.Config.S2LureMaxTarget {
						break
					}
					if !l.contains(e) || e.isAttractImmune() || slices.Contains(l.targets, e) || (e.spec.LevelType == "BOSS" || e.spec.LevelType == "ELITE") != priority {
						continue
					}
					l.targets = append(l.targets, e)
					applyAttract(e, l.center, e.spec.MoveSpeed, l.expires-t, op)
				}
			}
		}
		arrived := slices.ContainsFunc(l.targets, func(e *enemy) bool { return l.contains(e) && victoriaDist(e.position, l.center) <= l.radius })
		if !arrived && t+1e-9 < l.expires {
			return
		}
		cancelAttractFrom(op, enemies)
		l.released = true
		l.targets = nil
		l.nextHit = t + rt.Config.S2LureInterval
		l.end = t + rt.Config.S2LureBuffTime
		rt.S2Ready = t + l.redeploy
		for _, e := range enemies {
			if l.contains(e) {
				e.sluggishTimer = math.Max(e.sluggishTimer, rt.Config.S2LureSluggish)
				l.targets = append(l.targets, e)
			}
		}
	}
	curATK := l.atk
	for l.nextHit <= math.Min(t, l.end)+1e-9 {
		l.nextHit += rt.Config.S2LureInterval
		for _, e := range l.targets {
			if !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
				continue
			}
			dmg := resolveDamage(curATK, "MAGIC", rt.Config.S2LureAtkScale, e.def(), e.res(), 0)
			dealt := e.takeTyped(dmg, "MAGIC", op, false)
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
			if e.alive() && rt.Config.S2LureEPRatio > 0 {
				rt.applySanityEP(op, e, curATK*rt.Config.S2LureEPRatio, t)
			}

		}
	}
	if t+1e-9 >= l.end {
		rt.S2Lure = nil
	}
}
