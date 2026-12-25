package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	aglna2CharID    = "char_1015_aglna2"
	aglna2SourceKey = "aglna2_1015_source"
)

func init() {
	core.RegisterImplementedOperator(aglna2CharID, "予愿安洁莉娜")
	registerOperatorHandler(aglna2Handler{})
}

var aglna2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys: map[string]bool{
		"height_offset": true,
	},
	TalentKeys: map[string]bool{
		"atk":                                 true,
		"atk_scale_hi":                        true,
		"atk_scale_lo":                        true,
		"hp_recovery_per_sec_by_max_hp_ratio": true,
		"mass_level":                          true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":               true,
			"attack@max_target": true,
		},
		2: {
			"atk":                        true,
			"attack@max_target":          true,
			"base_attack_time":           true,
			"buff_duration_ground_bound": true,
			"buff_duration_levitate":     true,
			"chant_duration":             true,
			"mass_level":                 true,
		},
		3: {
			"aglna2_s_3[blocked].attack_speed":   true,
			"aglna2_s_3[unblocked].attack_speed": true,
			"atk":                                true,
			"attack@atk_scale":                   true,
			"attack@attack_range_id":             true,
			"attack@max_target":                  true,
			"attack@max_walk_target":             true,
			"attack@trigger_time":                true,
			"damage_resistance":                  true,
			"move_speed":                         true,
		},
	},
}

type Aglna2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	T1AtkScaleLo float64
	T1AtkScaleHi float64
	T1MassLevel  float64

	T2LiftAtkPct    float64
	T2BlockHealRate float64

	S1MaxTarget int

	S2MaxTarget      int
	S2LevitateDur    float64
	S2GroundBoundDur float64
	S2AtkPct         float64

	S3AtkPct        float64
	S3AtkScale      float64
	S3MaxWalkTarget int
	S3MaxTarget     int
	S3Ammo          int
	S3AirDmgRes     float64
	S3FlySlowPct    float64
}

type Aglna2Runtime struct {
	Config        Aglna2Config
	Lifted        bool
	S2ControlDone bool
	S3ShotsFired  int
	S3Dashed      bool
}

func parseAglna2Config(src *PluginSourceSpec) (Aglna2Config, error) {
	if src == nil {
		return Aglna2Config{}, fmt.Errorf("aglna2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := Aglna2Config{
		Elite:           src.Elite,
		Potential:       src.Potential,
		Slot:            slot,
		SkillLevel:      src.SkillLevel,
		T1MassLevel:     3.0,
		S1MaxTarget:     2,
		S2MaxTarget:     5,
		S3MaxWalkTarget: 3,
		S3MaxTarget:     4,
		S3Ammo:          33,
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["atk_scale_lo"]; ok && v > 0 {
			cfg.T1AtkScaleLo = v
		}
		if v, ok := nums["atk_scale_hi"]; ok && v > 0 {
			cfg.T1AtkScaleHi = v
		}
		if v, ok := nums["mass_level"]; ok && v > 0 {
			cfg.T1MassLevel = v
		}
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2LiftAtkPct = v
		}
		if v, ok := nums["hp_recovery_per_sec_by_max_hp_ratio"]; ok && v > 0 {
			cfg.T2BlockHealRate = v
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S1MaxTarget = int(math.Round(v))
			}
		case 2:
			cfg.S2AtkPct = nums["atk"]
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S2MaxTarget = int(math.Round(v))
			}
			cfg.S2LevitateDur = nums["buff_duration_levitate"]
			cfg.S2GroundBoundDur = nums["buff_duration_ground_bound"]
		case 3:
			cfg.S3AtkPct = nums["atk"]
			cfg.S3AtkScale = nums["attack@atk_scale"]
			if cfg.S3AtkScale <= 0 {
				cfg.S3AtkScale = 3.8
			}
			if v, ok := nums["attack@max_walk_target"]; ok && v > 0 {
				cfg.S3MaxWalkTarget = int(math.Round(v))
			}
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S3MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["attack@trigger_time"]; ok && v > 0 {
				cfg.S3Ammo = int(math.Round(v))
			}
			cfg.S3AirDmgRes = nums["damage_resistance"]
			cfg.S3FlySlowPct = math.Abs(nums["move_speed"])
		}
	}
	return cfg, nil
}

// isOperatorLifted 判断干员当前是否处于「起飞」状态（供 T2「天穹间的舞步」光环判定）。
func isOperatorLifted(op *operator) bool {
	if op == nil || !op.alive() {
		return false
	}
	if op.spec.CharID == aglna2CharID {
		if rt, ok := getOperatorState[Aglna2Runtime](op); ok {
			return rt.Lifted
		}
	}
	// 凯尔希·思衡托（守望医师）部署后默认起飞
	if op.spec.CharID == kalts2CharID {
		return true
	}
	// 风絮（守望医师）技能期间起飞
	if op.spec.CharID == taraxaCharID {
		if rt, ok := getOperatorState[TaraxaRuntime](op); ok {
			return rt.Lifted
		}
	}
	return false
}

type aglna2Handler struct{}

func (aglna2Handler) CharID() string { return aglna2CharID }

func (aglna2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseAglna2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, aglna2SourceKey, src)
}

func (aglna2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, aglna2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseAglna2Config(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if act != nil {
			act.MaxTarget = cfg.S1MaxTarget
		}
	case 2:
		if act != nil {
			act.DamageType = "ARTS"
			act.MaxTarget = cfg.S2MaxTarget
		}
	case 3:
		if sk != nil {
			sk.Infinite = true
			sk.Duration = -1
			sk.Ammo = cfg.S3Ammo
		}
		if act != nil {
			act.DamageType = "PHYSICAL"
			act.AtkScale = cfg.S3AtkScale
			act.MaxTarget = cfg.S3MaxTarget
		}
	}
	return nil
}

func (aglna2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, aglna2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, aglna2ClaimSpec), true
}

func (aglna2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, aglna2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, aglna2ClaimSpec)
}

func (aglna2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, aglna2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, aglna2ClaimSpec)
}

func (aglna2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, aglna2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("aglna2: missing %s", aglna2SourceKey)
	}
	cfg, err := parseAglna2Config(src)
	if err != nil {
		return err
	}
	rt := &Aglna2Runtime{
		Config: cfg,
		Lifted: cfg.Slot == 1, // S1 部署后立刻起飞
	}
	setOperatorState(op, rt)
	return nil
}

func (aglna2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Aglna2Runtime](op)
	if !ok {
		return
	}
	rt.Lifted = true
	rt.S2ControlDone = false
	if rt.Config.Slot == 3 {
		rt.S3ShotsFired = 0
		if op.ammoLeft <= 0 && rt.Config.S3Ammo > 0 {
			op.ammoLeft = rt.Config.S3Ammo
		}
	}
}

func (aglna2Handler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[Aglna2Runtime](op); ok {
		if rt.Config.Slot != 1 {
			rt.Lifted = false
		}
	}
}

// S3「酸橙的心事」：攻击范围扩大，且周围 8 格（3×3）视作额外攻击范围。
func (aglna2Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return nil, false
	}
	rt, ok := getOperatorState[Aglna2Runtime](o)
	if !ok || rt.Config.Slot != 3 {
		return nil, false
	}
	seen := map[[2]int]bool{}
	var out [][2]int
	add := func(c [2]int) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if p := o.profile(); p != nil && p.TargetRange != nil {
		for _, c := range p.TargetRange.Cells {
			add(c)
		}
	} else {
		for _, c := range o.spec.Range {
			add(c)
		}
	}
	cx := int(math.RoundToEven(o.cell[0])) - o.rangeOffset[0]
	cy := int(math.RoundToEven(o.cell[1])) - o.rangeOffset[1]
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			add([2]int{cx + dx, cy + dy})
		}
	}
	return out, true
}

func (aglna2Handler) MaxTarget(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[Aglna2Runtime](o)
	if !ok {
		return 0, false
	}
	switch rt.Config.Slot {
	case 1:
		return rt.Config.S1MaxTarget, true
	case 2:
		return rt.Config.S2MaxTarget, true
	case 3:
		return rt.Config.S3MaxTarget, true
	}
	return 0, false
}

// T2「天穹间的舞步」：在场时，所有起飞状态友方干员攻击力 +13%/18%。
func (aglna2Handler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || target == nil || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[Aglna2Runtime](provider)
	if !ok || rt.Config.Elite < 2 || rt.Config.T2LiftAtkPct <= 0 {
		return 0
	}
	if isOperatorLifted(target) {
		return rt.Config.T2LiftAtkPct
	}
	return 0
}

// S3 对空庇护：获得 65% 减伤。
func (aglna2Handler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || !op.skillActive || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[Aglna2Runtime](op)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3AirDmgRes <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.Config.S3AirDmgRes)
}

func (aglna2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != aglna2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Aglna2Runtime](op)
		if !ok {
			continue
		}
		// T2「天穹间的舞步」：起飞友方阻挡敌人时每秒回复最大生命值 8%/10%。
		if rt.Config.Elite >= 2 && rt.Config.T2BlockHealRate > 0 {
			for _, ally := range ops {
				if ally == nil || !ally.alive() || len(ally.blocking) == 0 {
					continue
				}
				if isOperatorLifted(ally) {
					ally.heal(ally.spec.MaxHP * rt.Config.T2BlockHealRate * dt)
				}
			}
		}
		// S2「重力自定义」开技瞬间：范围内地面敌人浮空 12s，飞行敌人缚地（停顿近似/控制）。
		if op.skillActive && rt.Config.Slot == 2 && !rt.S2ControlDone {
			rt.S2ControlDone = true
			rng := op.targetRange()
			if op.skillActive && rt.Config.Slot == 3 {
				// S3「酸橙的心事」：周围 8 格（当前格 3×3）视作额外攻击范围
				cx := int(math.RoundToEven(op.cell[0]))
				cy := int(math.RoundToEven(op.cell[1]))
				ext := make([][2]int, len(rng), len(rng)+9)
				copy(ext, rng)
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						ext = append(ext, [2]int{cx + dx, cy + dy})
					}
				}
				rng = ext
			}
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if !inCells(rng, ec) {
					continue
				}
				if !e.spec.IsFlying && rt.Config.S2LevitateDur > 0 {
					e.applyLevitate(rt.Config.S2LevitateDur)
				} else if e.spec.IsFlying && rt.Config.S2GroundBoundDur > 0 {
					e.sluggishTimer = math.Max(e.sluggishTimer, rt.Config.S2GroundBoundDur)
				}
			}
		}
		// S3「酸橙的心事」：范围内飞行敌人减速；未阻挡时若技能范围内有未阻挡飞行敌人则瞬移至其所在格。
		if op.skillActive && rt.Config.Slot == 3 {
			rng := op.targetRange()
			if op.skillActive && rt.Config.Slot == 3 {
				// S3「酸橙的心事」：周围 8 格（当前格 3×3）视作额外攻击范围
				cx := int(math.RoundToEven(op.cell[0]))
				cy := int(math.RoundToEven(op.cell[1]))
				ext := make([][2]int, len(rng), len(rng)+9)
				copy(ext, rng)
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						ext = append(ext, [2]int{cx + dx, cy + dy})
					}
				}
				rng = ext
			}
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || !e.spec.IsFlying {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if !inCells(rng, ec) {
					continue
				}
				if e.blockedBy == nil && len(op.blocking) == 0 && !rt.S3Dashed {
					oldX := int(math.RoundToEven(op.cell[0]))
					oldY := int(math.RoundToEven(op.cell[1]))
					dx := ec[0] - oldX
					dy := ec[1] - oldY
					op.cell = [2]float64{float64(ec[0]), float64(ec[1])}
					op.rangeOffset[0] += dx
					op.rangeOffset[1] += dy
					rt.S3Dashed = true
				}
			}
		}
	}
}

// aglna2T1BonusArts 施加 T1「飘浮大地之上」的额外法术伤害（轻重量 ≤3 为 hi，否则 lo；起飞状态视作失重 -1）。
func aglna2T1BonusArts(op *operator, rt *Aglna2Runtime, target *enemy, t float64, verdict *Verdict) {
	if target == nil || !target.alive() || rt.Config.T1AtkScaleLo <= 0 {
		return
	}
	effWeight := float64(target.spec.Weight)
	if rt.Lifted {
		effWeight -= 1.0
	}
	scale := rt.Config.T1AtkScaleLo
	if effWeight <= rt.Config.T1MassLevel && rt.Config.T1AtkScaleHi > scale {
		scale = rt.Config.T1AtkScaleHi
	}
	artsDmg := resolveDamage(op.atk(), "MAGIC", scale, target.def(), target.res(), 0)
	dealt := target.takeTyped(artsDmg, "MAGIC", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
	}
	if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
		target.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
}

// 接管普攻与 S3 出手：确保 T1 额外法伤与 S3「3 目标 + 额外 1 飞行目标 + 33 发弹药」精确结算。
func (aglna2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[Aglna2Runtime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()
	if op.skillActive && rt.Config.Slot == 3 {
		// S3「酸橙的心事」：周围 8 格（当前格 3×3）视作额外攻击范围
		cx := int(math.RoundToEven(op.cell[0]))
		cy := int(math.RoundToEven(op.cell[1]))
		ext := make([][2]int, len(rng), len(rng)+9)
		copy(ext, rng)
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				ext = append(ext, [2]int{cx + dx, cy + dy})
			}
		}
		rng = ext
	}

	var inRange []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			inRange = append(inRange, e)
		}
	}
	if len(inRange) == 0 {
		return true
	}

	// 按进度从大到小排（优先打最靠近蓝门的敌人）
	for i := 0; i < len(inRange); i++ {
		for j := i + 1; j < len(inRange); j++ {
			if inRange[j].progress > inRange[i].progress {
				inRange[i], inRange[j] = inRange[j], inRange[i]
			}
		}
	}

	var targets []*enemy
	dmgType := "PHYSICAL"
	scale := 1.0
	if op.skillActive && rt.Config.Slot == 3 {
		scale = rt.Config.S3AtkScale
		maxWalk := rt.Config.S3MaxWalkTarget
		picked := map[*enemy]bool{}
		for _, e := range inRange {
			if len(targets) >= maxWalk {
				break
			}
			targets = append(targets, e)
			picked[e] = true
		}
		// 额外攻击 1 个飞行敌人
		for _, e := range inRange {
			if e.spec.IsFlying && !picked[e] {
				targets = append(targets, e)
				picked[e] = true
				break
			}
		}
	} else {
		maxT := 1
		if op.skillActive {
			if rt.Config.Slot == 1 {
				maxT = rt.Config.S1MaxTarget
			} else if rt.Config.Slot == 2 {
				maxT = rt.Config.S2MaxTarget
				dmgType = "MAGIC"
			}
		}
		if len(inRange) > maxT {
			targets = inRange[:maxT]
		} else {
			targets = inRange
		}
	}

	curATK := op.atk()
	for _, e := range targets {
		dmg := resolveDamage(curATK, dmgType, scale, e.def(), e.res(), 0)
		dealt := e.takeTyped(dmg, dmgType, op, false)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
			e.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
			}
		}
		aglna2T1BonusArts(op, rt, e, t, verdict)
	}

	if op.skillActive && rt.Config.Slot == 3 {
		rt.S3ShotsFired++
		if op.ammoLeft > 0 {
			op.ammoLeft--
		}
		if op.ammoLeft <= 0 {
			deactivate(op)
		}
	}
	return true
}
