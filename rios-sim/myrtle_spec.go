package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	myrtleCharID    = "char_151_myrtle"
	myrtleSourceKey = "myrtle_151_source"
	myrtleModuleXID = "uniequip_002_myrtle"
)

func init() {
	core.RegisterImplementedOperator(myrtleCharID, "桃金娘")
	registerOperatorHandler(myrtleHandler{})
}

var myrtleClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		myrtleModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"block_cnt": true,
	},
	TalentKeys: map[string]bool{
		"hp_recovery_per_sec": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"cost":     true,
			"interval": true,
			"value":    true,
		},
		2: {
			"attack@heal_scale": true,
			"cost":              true,
			"interval":          true,
			"value":             true,
		},
	},
}

type MyrtleConfig struct {
	Elite              int
	Potential          int
	Slot               int
	SkillLevel         int
	HasModuleX         bool
	T1HPRecoveryPerSec float64

	TotalCost   float64
	Interval    float64
	CostPerTick float64
	S2HealScale float64
}

type MyrtleRuntime struct {
	Config           MyrtleConfig
	CostAccum        float64
	CostEmitted      float64
	PendingRemainder float64
	HealAccum        float64
}

func parseMyrtleConfig(src *PluginSourceSpec) (MyrtleConfig, error) {
	if src == nil {
		return MyrtleConfig{}, fmt.Errorf("myrtle: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 1
	}
	cfg := MyrtleConfig{
		Elite:       src.Elite,
		Potential:   src.Potential,
		Slot:        slot,
		SkillLevel:  src.SkillLevel,
		HasModuleX:  strings.TrimSpace(src.ModuleID) == myrtleModuleXID,
		CostPerTick: 1.0,
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["hp_recovery_per_sec"]; ok && v > 0 {
			cfg.T1HPRecoveryPerSec = v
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
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.TotalCost = v
		}
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.Interval = v
		}
		if v, ok := nums["cost"]; ok && v > 0 {
			cfg.CostPerTick = v
		}
		if slot == 2 {
			if v, ok := nums["attack@heal_scale"]; ok && v > 0 {
				cfg.S2HealScale = v
			}
		}
	}
	if cfg.TotalCost <= 0 {
		if slot == 2 {
			cfg.TotalCost = 16
		} else {
			cfg.TotalCost = 14
		}
	}
	if cfg.Interval <= 0 {
		if slot == 2 {
			cfg.Interval = 1.0
		} else {
			cfg.Interval = 0.57
		}
	}
	return cfg, nil
}

type myrtleHandler struct{}

func (myrtleHandler) CharID() string { return myrtleCharID }

func (myrtleHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseMyrtleConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, myrtleSourceKey, src)
}

func (myrtleHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, myrtleSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, myrtleClaimSpec), true
}

func (myrtleHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, myrtleSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, myrtleClaimSpec)
}

func (myrtleHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, myrtleSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, myrtleClaimSpec)
}

func (myrtleHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, myrtleSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("myrtle: missing %s", myrtleSourceKey)
	}
	cfg, err := parseMyrtleConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &MyrtleRuntime{Config: cfg})
	return nil
}

func (myrtleHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if rt, ok := getOperatorState[MyrtleRuntime](op); ok {
		rt.CostAccum = 0
		rt.CostEmitted = 0
		rt.HealAccum = 0
	}
}

func (myrtleHandler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[MyrtleRuntime](op); ok {
		if rem := rt.Config.TotalCost - rt.CostEmitted; rem > 1e-6 {
			rt.PendingRemainder += rem
			rt.CostEmitted = rt.Config.TotalCost
		}
		rt.CostAccum = 0
		rt.HealAccum = 0
	}
}

// 特性：技能发动期间阻挡数变为 0。
func (myrtleHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || o.spec.CharID != myrtleCharID {
		return cur
	}
	if o.skillActive {
		return 0
	}
	return cur
}

// 模组 BEA-X：技能发动期间使身前一名干员阻挡数 +1。
func (myrtleHandler) AllyBlockDeltaFor(provider *operator, target *operator) int {
	if provider == nil || target == nil || provider == target || !provider.alive() || !target.alive() {
		return 0
	}
	if !provider.skillActive {
		return 0
	}
	rt, ok := getOperatorState[MyrtleRuntime](provider)
	if !ok || !rt.Config.HasModuleX {
		return 0
	}
	pCell := [2]int{int(math.RoundToEven(provider.cell[0])), int(math.RoundToEven(provider.cell[1]))}
	tCell := [2]int{int(math.RoundToEven(target.cell[0])), int(math.RoundToEven(target.cell[1]))}
	if pCell == tCell {
		return 0
	}
	if inCells(provider.spec.Range, tCell) {
		return 1
	}
	return 0
}

// 技能发动期间停止攻击（S1/S2 均如此）。
func (myrtleHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	return true
}

func (myrtleHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != myrtleCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[MyrtleRuntime](op)
		if !ok {
			continue
		}
		// 天赋「浮光跃金」：在场时，所有【先锋】干员每秒回复 hp_recovery_per_sec 点生命。
		if rt.Config.T1HPRecoveryPerSec > 0 {
			amount := rt.Config.T1HPRecoveryPerSec * dt
			for _, ally := range ops {
				if ally == nil || !ally.alive() {
					continue
				}
				if strings.EqualFold(ally.spec.Profession, "PIONEER") {
					ally.heal(amount)
				}
			}
		}
		// S2「治愈之翼」：每秒治疗周围 3×3 内一名受伤友方相当于攻击力 heal_scale 的生命。
		if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2HealScale > 0 && rt.Config.Interval > 0 {
			rt.HealAccum += dt
			for rt.HealAccum+1e-9 >= rt.Config.Interval {
				rt.HealAccum -= rt.Config.Interval
				var best *operator
				bestRatio := 1.0
				px := math.RoundToEven(op.cell[0])
				py := math.RoundToEven(op.cell[1])
				for _, ally := range ops {
					if ally == nil || !ally.alive() || ally.spec.MaxHP <= 0 || ally.hp >= ally.spec.MaxHP {
						continue
					}
					ax := math.RoundToEven(ally.cell[0])
					ay := math.RoundToEven(ally.cell[1])
					if math.Abs(ax-px) > 1 || math.Abs(ay-py) > 1 {
						continue
					}
					ratio := ally.hp / ally.spec.MaxHP
					if best == nil || ratio < bestRatio {
						best = ally
						bestRatio = ratio
					}
				}
				if best != nil {
					best.heal(op.atk() * rt.Config.S2HealScale)
				}
			}
		}
	}
}

func (myrtleHandler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	totalDelta := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != myrtleCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[MyrtleRuntime](op)
		if !ok {
			continue
		}
		if rt.PendingRemainder > 0 {
			totalDelta += rt.PendingRemainder
			rt.PendingRemainder = 0
		}
		if !op.skillActive || rt.Config.Interval <= 0 || rt.CostEmitted >= rt.Config.TotalCost {
			continue
		}
		rt.CostAccum += dt
		for rt.CostAccum+1e-9 >= rt.Config.Interval && rt.CostEmitted < rt.Config.TotalCost {
			rt.CostAccum -= rt.Config.Interval
			step := rt.Config.CostPerTick
			if step <= 0 {
				step = 1.0
			}
			if rt.CostEmitted+step > rt.Config.TotalCost {
				step = rt.Config.TotalCost - rt.CostEmitted
			}
			rt.CostEmitted += step
			totalDelta += step
		}
	}
	return totalDelta
}
