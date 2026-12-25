package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	taraxaCharID    = "char_4222_taraxa"
	taraxaSourceKey = "taraxa_4222_source"
)

func init() {
	core.RegisterImplementedOperator(taraxaCharID, "风絮")
	registerOperatorHandler(taraxaHandler{})
}

var taraxaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys:      map[string]bool{},
	TalentKeys: map[string]bool{
		"block_cnt":         true,
		"damage_resistance": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack@base_attack_time": true,
			"attack@fly_duration":     true,
			"attack@fly_end_duration": true,
			"attack@fly_height":       true,
			"attack@heal_scale":       true,
		},
		2: {
			"attack@atk":              true,
			"attack@fly_duration":     true,
			"attack@fly_end_duration": true,
			"attack@fly_height":       true,
			"attack@heal_scale":       true,
			"attack@heal_scale_2":     true,
			"attack@splash_num":       true,
		},
	},
}

type TaraxaConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	T1DamageResistance float64
	T1BlockCnt         int

	S1BaseAtkTime  float64
	S1HealScale    float64
	S2AtkPct       float64
	S2HealScale    float64
	S2SplashHeal   float64
	S2SplashNum    int
	FlyHeight      float64
	FlyDuration    float64
	FlyEndDuration float64
}

type TaraxaRuntime struct {
	Config TaraxaConfig
	Lifted bool
}

func parseTaraxaConfig(src *PluginSourceSpec) (TaraxaConfig, error) {
	if src == nil || !src.ConsumerImplemented || src.CharID != taraxaCharID {
		return TaraxaConfig{}, fmt.Errorf("taraxa: invalid PluginSourceSpec")
	}
	if src.ModuleID != "" || src.ModuleLevel != 0 || src.Module != nil ||
		len(src.ModuleTraitOverride) > 0 || len(src.ModuleTalentOverrides) > 0 {
		return TaraxaConfig{}, fmt.Errorf("taraxa: unsupported module %q level %d", src.ModuleID, src.ModuleLevel)
	}
	cfg := TaraxaConfig{
		Elite:      src.Elite,
		Potential:  src.Potential,
		Slot:       src.Slot,
		SkillLevel: src.SkillLevel,
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1DamageResistance = v
		}
		if v, ok := nums["block_cnt"]; ok && v > 0 {
			cfg.T1BlockCnt = int(math.Round(v))
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		cfg.FlyHeight = nums["attack@fly_height"]
		cfg.FlyDuration = nums["attack@fly_duration"]
		cfg.FlyEndDuration = nums["attack@fly_end_duration"]
		switch src.Slot {
		case 1:
			cfg.S1BaseAtkTime = nums["attack@base_attack_time"]
			cfg.S1HealScale = nums["attack@heal_scale"]
			if cfg.S1BaseAtkTime <= 0 || cfg.S1HealScale <= 0 {
				return TaraxaConfig{}, fmt.Errorf("taraxa: invalid S1 blackboard")
			}
		case 2:
			cfg.S2AtkPct = nums["attack@atk"]
			cfg.S2HealScale = nums["attack@heal_scale"]
			cfg.S2SplashHeal = nums["attack@heal_scale_2"]
			cfg.S2SplashNum = int(math.Round(nums["attack@splash_num"]))
			if cfg.S2AtkPct <= 0 || cfg.S2HealScale <= 0 || cfg.S2SplashHeal <= 0 || cfg.S2SplashNum <= 0 {
				return TaraxaConfig{}, fmt.Errorf("taraxa: invalid S2 blackboard")
			}
		}
	}
	return cfg, nil
}

type taraxaHandler struct{}

func (taraxaHandler) CharID() string { return taraxaCharID }

func (taraxaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseTaraxaConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, taraxaSourceKey, src)
}

func (taraxaHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, row DeployRow, _ *SkillMeta, _ *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, taraxaSourceKey)
	if err != nil || !ok || src == nil {
		return err
	}
	cfg, err := parseTaraxaConfig(src)
	if err != nil {
		return err
	}
	if act != nil {
		switch row.Skill {
		case 1:
			// S1 attack@base_attack_time is applied dynamically via ModifyBaseAttackTime.
			act.Interval = out.AttackInterval
			act.AttackTiming = out.AttackTiming
		case 2:
			// S2 attack@atk is not parsed by generic ApplyBlackboard; bind cleanly here.
			act.ATK = out.ATK * (1.0 + cfg.S2AtkPct)
		}
	}
	return nil
}

func taraxaAuditGaps(src *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	gaps := pluginAuditGaps(src, name, instance, skillActivates, taraxaClaimSpec)
	if _, err := parseTaraxaConfig(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "taraxa.invalid_source",
			CharID:   taraxaCharID,
			Operator: name,
			Instance: instance,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (taraxaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, taraxaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return taraxaAuditGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (taraxaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, taraxaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return taraxaAuditGaps(src, op.Name, instance, op.Skill != nil)
}

func (h taraxaHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (taraxaHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, taraxaSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("taraxa: missing %s", taraxaSourceKey)
	}
	cfg, err := parseTaraxaConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &TaraxaRuntime{Config: cfg})
	return nil
}

func (taraxaHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	setOperatorState(op, nil)
}

func (taraxaHandler) OnSkillActivate(op *operator, _ float64, _ bool, _ *Verdict) {
	if rt, ok := getOperatorState[TaraxaRuntime](op); ok {
		rt.Lifted = true
	}
}

func (taraxaHandler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[TaraxaRuntime](op); ok {
		rt.Lifted = false
	}
}

func (taraxaHandler) ModifyBaseAttackTime(o *operator, cur float64) float64 {
	rt, ok := getOperatorState[TaraxaRuntime](o)
	if !ok || !o.skillActive || rt.Config.Slot != 1 || rt.Config.S1BaseAtkTime <= 0 {
		return cur
	}
	return rt.Config.S1BaseAtkTime
}

// T1「定风絮」：攻击范围内飞行的友方单位阻挡数 +1。
func (taraxaHandler) AllyBlockDeltaFor(provider *operator, target *operator) int {
	if provider == nil || target == nil || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[TaraxaRuntime](provider)
	if !ok || rt.Config.T1BlockCnt <= 0 {
		return 0
	}
	if !isOperatorLifted(target) {
		return 0
	}
	if inCells(provider.targetRange(), cellOf(target.cell)) {
		return rt.Config.T1BlockCnt
	}
	return 0
}

// T1「定风絮」：攻击范围内飞行的友方单位获得庇护（物理/法术伤害减免）。
func (taraxaHandler) ModifyAllyDamageFromEnemy(provider *operator, target *operator, _ *enemy, dmgType string, dmg float64) float64 {
	if provider == nil || target == nil || !provider.alive() || !target.alive() || dmg <= 0 {
		return dmg
	}
	if dmgType != "PHYSICAL" && dmgType != "MAGIC" && dmgType != "ARTS" && dmgType != "" {
		return dmg
	}
	rt, ok := getOperatorState[TaraxaRuntime](provider)
	if !ok || rt.Config.T1DamageResistance <= 0 {
		return dmg
	}
	if !isOperatorLifted(target) {
		return dmg
	}
	if inCells(provider.targetRange(), cellOf(target.cell)) {
		return dmg * math.Max(0, 1.0-rt.Config.T1DamageResistance)
	}
	return dmg
}

func taraxaInjuredInRange(op *operator, ops []*operator) []*operator {
	rng := op.targetRange()
	cands := make([]*operator, 0, len(ops))
	for _, ally := range ops {
		if ally == nil || !ally.alive() || !ally.acceptsFriendlyHealing() {
			continue
		}
		if ally.hp >= ally.maxHP()-1e-9 {
			continue
		}
		if inCells(rng, cellOf(ally.cell)) {
			cands = append(cands, ally)
		}
	}
	return cands
}

func taraxaSortByHPRatio(cands []*operator) {
	sort.SliceStable(cands, func(i, j int) bool {
		ri := cands[i].hp / math.Max(1.0, cands[i].maxHP())
		rj := cands[j].hp / math.Max(1.0, cands[j].maxHP())
		if ri != rj {
			return ri < rj
		}
		return cands[i].hp < cands[j].hp
	})
}

func (taraxaHandler) PerformAttack(op *operator, ops []*operator, _ []*enemy, power float64, _ float64, _ *Verdict) bool {
	rt, ok := getOperatorState[TaraxaRuntime](op)
	if !ok || !op.skillActive {
		return false
	}
	cands := taraxaInjuredInRange(op, ops)
	if len(cands) == 0 {
		return false
	}

	switch rt.Config.Slot {
	case 1:
		// S1「何处着」：每次随机回复攻击范围内已受伤的一名单位相当于攻击力 heal_scale 的生命。
		idx := 0
		if len(cands) > 1 {
			idx = op.ensureProbRNG().pick(len(cands))
		}
		cands[idx].heal(power * rt.Config.S1HealScale)
		return true

	case 2:
		// S2「扶风起」：治疗主目标并可额外治疗一名起飞干员；每次治疗目标时对其周围8格至多 splash_num 名单位造成溅射治疗。
		taraxaSortByHPRatio(cands)
		primary := cands[0]
		var extra *operator
		for _, ally := range cands[1:] {
			if isOperatorLifted(ally) {
				extra = ally
				break
			}
		}
		mainTargets := make([]*operator, 0, 2)
		mainTargets = append(mainTargets, primary)
		if extra != nil {
			mainTargets = append(mainTargets, extra)
		}
		for _, tgt := range mainTargets {
			tgt.heal(power * rt.Config.S2HealScale)
			if rt.Config.S2SplashNum <= 0 || rt.Config.S2SplashHeal <= 0 {
				continue
			}
			tc := cellOf(tgt.cell)
			splashCands := make([]*operator, 0, len(ops))
			for _, ally := range ops {
				if ally == nil || ally == tgt || !ally.alive() || !ally.acceptsFriendlyHealing() {
					continue
				}
				if ally.hp >= ally.maxHP()-1e-9 {
					continue
				}
				ac := cellOf(ally.cell)
				dx := ac[0] - tc[0]
				if dx < 0 {
					dx = -dx
				}
				dy := ac[1] - tc[1]
				if dy < 0 {
					dy = -dy
				}
				if dx <= 1 && dy <= 1 {
					splashCands = append(splashCands, ally)
				}
			}
			taraxaSortByHPRatio(splashCands)
			limit := rt.Config.S2SplashNum
			if limit > len(splashCands) {
				limit = len(splashCands)
			}
			for i := 0; i < limit; i++ {
				splashCands[i].heal(power * rt.Config.S2SplashHeal)
			}
		}
		return true
	}
	return false
}
