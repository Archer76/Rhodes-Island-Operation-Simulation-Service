package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	whitw2CharID    = "char_1038_whitw2"
	whitw2SourceKey = "whitw2_1038_source"
	whitw2ModuleXID = "uniequip_002_whitw2"
)

func init() {
	core.RegisterImplementedOperator(whitw2CharID, "荒芜拉普兰德")
	registerOperatorHandler(whitw2Handler{})
}

var whitw2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		whitw2ModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"delta_atk_scale": true,
		"init_atk_scale":  true,
		"max_atk_scale":   true,
		"max_stack_cnt":   true,
	},
	TalentKeys: map[string]bool{
		"attack@cnt":              true,
		"attack@silence_duration": true,
		"attack_speed":            true,
		"interval":                true,
		"scale":                   true,
		"sp":                      true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":        true,
			"attack@cnt": true,
		},
		2: {
			"atk":         true,
			"attack@cnt":  true,
			"attack@fear": true,
			"attack@prob": true,
		},
		3: {
			"atk":                          true,
			"attack@cnt":                   true,
			"attack@fear":                  true,
			"attack@magic_atk_scale":       true,
			"attack@move_speed":            true,
			"attack@projectile_move_speed": true,
			"attack@projectile_turn_speed": true,
			"attack@range_radius":          true,
			"attack@times":                 true,
		},
	},
}

type Whitw2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	// Trait: funnel drone ramp
	InitAtkScale  float64 // 0.20 (modX 0.35)
	DeltaAtkScale float64 // 0.15
	MaxAtkScale   float64 // 1.10
	MaxStackCnt   int     // 6 (modX 5)

	// T1 头狼: every Interval s unlocks: (1) max ramp * Scale, (2) silence, (3) drone +1
	T1Interval   float64 // 20.0 (P6 16.0)
	T1ScaleMul   float64 // 1.10 (E1 1.06)
	T1SilenceDur float64 // 2.0 (E1 1.0)

	// T2 叙拉古的荣幸
	T2SiracusaSP float64 // 5.0 (P3+ 6.0)
	T2ModXASPD   float64 // 0 (modX 10.0 after first skill activation)

	// S1
	S1AtkPct float64 // 0.35

	// S2
	S2AtkPct      float64 // 1.20
	S2ExtraDrones int     // 3
	S2FearProb    float64 // 0.10
	S2FearDur     float64 // 1.0

	// S3
	S3AtkPct      float64 // 0.80
	S3ExtraDrones int     // 2
	S3FearDur     float64 // 3.0
	S3DotScale    float64 // 1.20
	S3MoveSpeed   float64 // -0.50
	S3Radius      float64 // 0.90
	S3Times       float64 // 1.30

	SkillRangeAbsCells [][2]int
}

type whitw2Drone struct {
	target *enemy
	stacks int
	pos    [2]float64
}

type Whitw2Runtime struct {
	Config Whitw2Config

	OnFieldTime         float64
	FirstSkillActivated bool

	DroneAttackAccum float64
	Drones           []whitw2Drone
	S2FearAccum      float64

	// S3 chasing drones: non-stacking aura slow & DoT
	S3Slowed    map[*enemy]float64
	S3DotAccum  float64
	S3FearedSet map[*enemy]bool

	// T2: Siracusa allies granted initial SP
	GrantedSiracusa map[*operator]bool
}

func parseWhitw2Config(src *PluginSourceSpec) (Whitw2Config, error) {
	if src == nil {
		return Whitw2Config{}, fmt.Errorf("whitw2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := Whitw2Config{
		Elite:              src.Elite,
		Potential:          src.Potential,
		Slot:               slot,
		SkillLevel:         src.SkillLevel,
		HasModuleX:         strings.TrimSpace(src.ModuleID) == whitw2ModuleXID,
		InitAtkScale:       0.20,
		DeltaAtkScale:      0.15,
		MaxAtkScale:        1.10,
		MaxStackCnt:        6,
		T1Interval:         20.0,
		T1ScaleMul:         1.10,
		T1SilenceDur:       2.0,
		T2SiracusaSP:       5.0,
		T2ModXASPD:         0,
		S1AtkPct:           0.35,
		S2AtkPct:           1.20,
		S2ExtraDrones:      3,
		S2FearProb:         0.10,
		S2FearDur:          1.0,
		S3AtkPct:           0.80,
		S3ExtraDrones:      2,
		S3FearDur:          3.0,
		S3DotScale:         1.20,
		S3MoveSpeed:        -0.50,
		S3Radius:           0.90,
		S3Times:            1.30,
		SkillRangeAbsCells: src.SkillRangeAbsCells,
	}
	applyTrait := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["init_atk_scale"]; ok && v > 0 {
			cfg.InitAtkScale = v
		}
		if v, ok := nums["delta_atk_scale"]; ok && v > 0 {
			cfg.DeltaAtkScale = v
		}
		if v, ok := nums["max_atk_scale"]; ok && v > 0 {
			cfg.MaxAtkScale = v
		}
		if v, ok := nums["max_stack_cnt"]; ok && v > 0 {
			cfg.MaxStackCnt = int(math.Round(v))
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
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.T1Interval = v
		}
		if v, ok := nums["scale"]; ok && v > 0 {
			cfg.T1ScaleMul = v
		}
		if v, ok := nums["attack@silence_duration"]; ok && v > 0 {
			cfg.T1SilenceDur = v
		}
		if v, ok := nums["sp"]; ok && v > 0 {
			cfg.T2SiracusaSP = v
		}
		if v, ok := nums["attack_speed"]; ok && v > 0 {
			cfg.T2ModXASPD = v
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
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S1AtkPct = v
			}
		case 2:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S2AtkPct = v
			}
			if v, ok := nums["attack@cnt"]; ok && v > 0 {
				cfg.S2ExtraDrones = int(math.Round(v))
			}
			if v, ok := nums["attack@prob"]; ok && v > 0 {
				cfg.S2FearProb = v
			}
			if v, ok := nums["attack@fear"]; ok && v > 0 {
				cfg.S2FearDur = v
			}
		case 3:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["attack@cnt"]; ok && v > 0 {
				cfg.S3ExtraDrones = int(math.Round(v))
			}
			if v, ok := nums["attack@fear"]; ok && v > 0 {
				cfg.S3FearDur = v
			}
			if v, ok := nums["attack@magic_atk_scale"]; ok && v > 0 {
				cfg.S3DotScale = v
			}
			if v, ok := nums["attack@move_speed"]; ok && v != 0 {
				cfg.S3MoveSpeed = v
			}
			if v, ok := nums["attack@range_radius"]; ok && v > 0 {
				cfg.S3Radius = v
			}
			if v, ok := nums["attack@times"]; ok && v > 0 {
				cfg.S3Times = v
			}
		}
	}
	return cfg, nil
}

func (rt *Whitw2Runtime) t1Stage() int {
	if rt.Config.Elite < 1 || rt.Config.T1Interval <= 0 {
		return 0
	}
	stage := int(math.Floor((rt.OnFieldTime + 1e-9) / rt.Config.T1Interval))
	if stage > 3 {
		stage = 3
	}
	return stage
}

func (rt *Whitw2Runtime) effectiveMaxScale() float64 {
	m := rt.Config.MaxAtkScale
	if rt.t1Stage() >= 1 && rt.Config.T1ScaleMul > 0 {
		m *= rt.Config.T1ScaleMul
	}
	return m
}

func (rt *Whitw2Runtime) droneCount(op *operator) int {
	cnt := 1
	if rt.Config.Slot == 1 {
		cnt++ // S1 passive drone +1
	}
	if rt.t1Stage() >= 3 {
		cnt++ // T1 stage 3 drone +1
	}
	if op != nil && op.skillActive {
		switch rt.Config.Slot {
		case 2:
			cnt += rt.Config.S2ExtraDrones
		case 3:
			cnt += rt.Config.S3ExtraDrones
		}
	}
	return cnt
}

type whitw2Handler struct{}

func (whitw2Handler) CharID() string { return whitw2CharID }

func (whitw2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseWhitw2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, whitw2SourceKey, src)
}

func (whitw2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, whitw2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseWhitw2Config(src)
	if err != nil {
		return err
	}
	if sk != nil && cfg.Slot == 1 {
		if sk.Duration < 0 {
			sk.Infinite = true
		}
	}
	return nil
}

func (whitw2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, whitw2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, whitw2ClaimSpec), true
}

func (whitw2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, whitw2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, whitw2ClaimSpec)
}

func (whitw2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, whitw2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, whitw2ClaimSpec)
}

func (whitw2Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[Whitw2Runtime](o)
	if !ok || rt.Config.Slot != 2 || len(rt.Config.SkillRangeAbsCells) == 0 {
		return nil, false
	}
	return rt.Config.SkillRangeAbsCells, true
}

func (whitw2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, whitw2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("whitw2: missing %s", whitw2SourceKey)
	}
	cfg, err := parseWhitw2Config(src)
	if err != nil {
		return err
	}
	rt := &Whitw2Runtime{
		Config:          cfg,
		S3Slowed:        map[*enemy]float64{},
		S3FearedSet:     map[*enemy]bool{},
		GrantedSiracusa: map[*operator]bool{},
	}
	setOperatorState(op, rt)
	return nil
}

func (whitw2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Whitw2Runtime](op)
	if !ok {
		return
	}
	rt.FirstSkillActivated = true
	if rt.Config.Slot == 3 {
		rt.S3FearedSet = map[*enemy]bool{}
		rt.S3DotAccum = 0
	}
}

func (whitw2Handler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[Whitw2Runtime](op)
	if !ok {
		return
	}
	whitw2ClearS3Slows(rt)
	rt.S3FearedSet = map[*enemy]bool{}
}

func (whitw2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Whitw2Runtime](op)
	if !ok {
		return
	}
	whitw2ClearS3Slows(rt)
	rt.Drones = nil
	rt.S3FearedSet = map[*enemy]bool{}
}

func whitw2ClearS3Slows(rt *Whitw2Runtime) {
	for e, delta := range rt.S3Slowed {
		if e != nil {
			e.logosMoveDown -= delta
		}
	}
	rt.S3Slowed = map[*enemy]float64{}
}

// T2 模组 X：首次开启技能后自身攻速 +10。
func (whitw2Handler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Whitw2Runtime](o)
	if !ok || !rt.Config.HasModuleX || !rt.FirstSkillActivated || rt.Config.T2ModXASPD <= 0 {
		return cur
	}
	return cur * 100.0 / math.Max(aspdMin, 100.0+rt.Config.T2ModXASPD)
}

// T1 阶段 2：命中敌人附加 2s 沉默。
func (whitw2Handler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() || !target.alive() {
		return
	}
	rt, ok := getOperatorState[Whitw2Runtime](op)
	if !ok {
		return
	}
	if rt.t1Stage() >= 2 && rt.Config.T1SilenceDur > 0 {
		target.silenceTimer = math.Max(target.silenceTimer, rt.Config.T1SilenceDur)
	}
}

func whitw2RecordKill(e *enemy, t float64, verdict *Verdict) {
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

func whitw2PickTarget(op *operator, rt *Whitw2Runtime, enemies []*enemy, taken map[*enemy]int) *enemy {
	rng := op.targetRange()
	var best *enemy
	bestScore := -1e18
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		eligible := false
		priority := 0.0
		if op.skillActive && rt.Config.Slot == 3 {
			// S3: global chasing drones
			eligible = true
		} else if op.skillActive && rt.Config.Slot == 1 {
			// S1 active: global stationary enemies (or in-range fallback)
			isWaiting := e.legIndex >= 0 && e.legIndex < len(e.spec.Legs) && e.spec.Legs[e.legIndex].Kind == "wait"
			isStationary := isWaiting || e.blockedBy != nil || e.bindTimer > 0 || e.stunTimer > 0 || e.spec.MoveSpeed <= 0
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if isStationary {
				eligible = true
				priority = 1000.0
			} else if inCells(rng, ec) {
				eligible = true
			}
		} else {
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			eligible = inCells(rng, ec)
		}
		if !eligible {
			continue
		}
		// Spread drones across distinct targets first, then prefer highest progress.
		score := priority - float64(taken[e])*100.0 + e.progress
		if score > bestScore {
			bestScore = score
			best = e
		}
	}
	return best
}

func (whitw2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != whitw2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Whitw2Runtime](op)
		if !ok {
			continue
		}

		// 1. T1 头狼在场计时推进
		rt.OnFieldTime += dt

		// 2. T2 叙拉古的荣幸：为全场叙拉古干员提供 +5/+6 初始技力
		if rt.Config.Elite >= 2 && rt.Config.T2SiracusaSP > 0 {
			for _, ally := range ops {
				if ally == nil || !ally.alive() || rt.GrantedSiracusa[ally] {
					continue
				}
				if ally.spec.NationID != "siracusa" {
					continue
				}
				rt.GrantedSiracusa[ally] = true
				if ally.spec.Skill != nil && !ally.spec.Skill.Passive && ally.spec.Skill.SPCost > 0 {
					maxChg := ally.spec.Skill.MaxCharge
					if maxChg < 1 {
						maxChg = 1
					}
					capSP := ally.spec.Skill.SPCost * float64(maxChg)
					ally.sp = math.Min(capSP, ally.sp+rt.Config.T2SiracusaSP)
				}
			}
		}

		// 3. 维护浮游单元数量
		wantDrones := rt.droneCount(op)
		for len(rt.Drones) < wantDrones {
			rt.Drones = append(rt.Drones, whitw2Drone{pos: op.cell})
		}
		if len(rt.Drones) > wantDrones {
			rt.Drones = rt.Drones[:wantDrones]
		}

		// 4. 浮游单元锁定目标与 S3 追踪恐惧/光环
		taken := map[*enemy]int{}
		for i := range rt.Drones {
			d := &rt.Drones[i]
			if d.target != nil && (!d.target.alive() || d.target.leaked || d.target.offMap) {
				d.target = nil
				d.stacks = 0
			}
			if d.target == nil {
				d.target = whitw2PickTarget(op, rt, enemies, taken)
				d.stacks = 0
			}
			if d.target != nil {
				taken[d.target]++
				d.pos = d.target.position
				// S3 锁定敌人时施加 3s 恐惧
				if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3FearDur > 0 && !rt.S3FearedSet[d.target] {
					rt.S3FearedSet[d.target] = true
					srcCell := [2]int{int(math.RoundToEven(d.pos[0])), int(math.RoundToEven(d.pos[1]))}
					d.target.applyFear(rt.Config.S3FearDur, srcCell)
				}
			}
		}

		// 5. 浮游单元协同攻击（按干员当前攻击间隔结算）
		intvl := op.spec.AttackInterval
		if intvl <= 0 {
			intvl = 1.3
		}
		if rt.Config.HasModuleX && rt.FirstSkillActivated && rt.Config.T2ModXASPD > 0 {
			intvl = intvl * 100.0 / math.Max(aspdMin, 100.0+rt.Config.T2ModXASPD)
		}
		rt.DroneAttackAccum += dt
		for rt.DroneAttackAccum+1e-9 >= intvl {
			rt.DroneAttackAccum -= intvl
			curATK := op.atk()
			maxScale := rt.effectiveMaxScale()
			for i := range rt.Drones {
				d := &rt.Drones[i]
				if d.target == nil || !d.target.alive() {
					continue
				}
				scale := rt.Config.InitAtkScale + float64(d.stacks)*rt.Config.DeltaAtkScale
				if scale > maxScale {
					scale = maxScale
				}
				dmg := resolveDamage(curATK, "MAGIC", scale, d.target.def(), d.target.res(), 0)
				dealt := d.target.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				if d.stacks < rt.Config.MaxStackCnt {
					d.stacks++
				}
				if d.target.alive() {
					// T1 stage 2 silence
					if rt.t1Stage() >= 2 && rt.Config.T1SilenceDur > 0 {
						d.target.silenceTimer = math.Max(d.target.silenceTimer, rt.Config.T1SilenceDur)
					}
					// S2 10% chance 1s Fear (deterministic accumulator)
					if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2FearProb > 0 && rt.Config.S2FearDur > 0 {
						rt.S2FearAccum += rt.Config.S2FearProb
						if rt.S2FearAccum+1e-9 >= 1.0 {
							rt.S2FearAccum -= 1.0
							srcCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
							d.target.applyFear(rt.Config.S2FearDur, srcCell)
						}
					}
				}
				whitw2RecordKill(d.target, t, verdict)
			}
		}

		// 6. S3 追踪浮游单元周围 r=0.9 非叠加减速 (-50%) 与法术 DoT (120% ATK/s)
		if op.skillActive && rt.Config.Slot == 3 {
			inAura := map[*enemy]bool{}
			r := rt.Config.S3Radius
			if r <= 0 {
				r = 0.9
			}
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				for _, d := range rt.Drones {
					if d.target == nil {
						continue
					}
					if math.Hypot(e.position[0]-d.pos[0], e.position[1]-d.pos[1]) <= r+1e-6 {
						inAura[e] = true
						break
					}
				}
			}
			for e := range inAura {
				if _, slowed := rt.S3Slowed[e]; !slowed && rt.Config.S3MoveSpeed != 0 {
					e.logosMoveDown += rt.Config.S3MoveSpeed
					rt.S3Slowed[e] = rt.Config.S3MoveSpeed
				}
			}
			for e, delta := range rt.S3Slowed {
				if !inAura[e] {
					if e != nil {
						e.logosMoveDown -= delta
					}
					delete(rt.S3Slowed, e)
				}
			}
			rt.S3DotAccum += dt
			for rt.S3DotAccum+1e-9 >= 1.0 {
				rt.S3DotAccum -= 1.0
				curATK := op.atk()
				for e := range inAura {
					if !e.alive() {
						continue
					}
					dmg := resolveDamage(curATK, "MAGIC", rt.Config.S3DotScale, e.def(), e.res(), 0)
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					whitw2RecordKill(e, t, verdict)
				}
			}
		} else if len(rt.S3Slowed) > 0 {
			whitw2ClearS3Slows(rt)
		}
	}
}
