package main

import (
	"fmt"
	"math"
	"slices"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	cairnCharID    = "char_4214_cairn"
	cairnSourceKey = "cairn_4214_source"
	cairnBadgeID   = "uniequip_001_cairn"
	cairnModuleXID = "uniequip_002_cairn"
)

func init() {
	core.RegisterImplementedOperator(cairnCharID, "响石")
	registerOperatorHandler(cairnHandler{})
}

var cairnClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		cairnBadgeID:   true,
		cairnModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{
		"ep_damage_ratio": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"max_hp": true,
		},
		2: {
			"atk_scale":           true,
			"buff_duration":       true,
			"ep_damage_ratio":     true,
			"shield_hp_ratio":     true,
			"shield_max_hp_ratio": true,
		},
	},
}

var cairnModuleTraitKeys = map[string]bool{
	"ep_damage_scale": true,
}

var cairnModuleTalentKeys = map[string]bool{
	"ep_damage_ratio": true,
}

type CairnConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	ModEpDamageScale float64
	HasTalent1       bool
	T1EpDamageRatio  float64

	S1MaxHPPct float64

	S2BuffDuration     float64
	S2ShieldHPRatio    float64
	S2ShieldMaxHPRatio float64
	S2AtkScale         float64
	S2EpDamageRatio    float64
	S2RangeCells       [][2]int
}

type CairnRuntime struct {
	Config      CairnConfig
	BarrierHP   float64
	BarrierLeft float64
	S2AuraLeft  float64
}

func parseCairnConfig(src *PluginSourceSpec) (CairnConfig, error) {
	if src == nil || !src.ConsumerImplemented || src.CharID != cairnCharID {
		return CairnConfig{}, fmt.Errorf("cairn: invalid PluginSourceSpec")
	}
	cfg := CairnConfig{
		Elite:            src.Elite,
		Potential:        src.Potential,
		Slot:             src.Slot,
		SkillLevel:       src.SkillLevel,
		ModEpDamageScale: 1.0,
	}

	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if len(nums) == 0 {
			return
		}
		cfg.HasTalent1 = true
		if v, ok := nums["ep_damage_ratio"]; ok {
			cfg.T1EpDamageRatio = v
		}
	}
	for _, tal := range src.Talents {
		applyTal(tal.Raw)
	}

	switch src.ModuleID {
	case "", cairnBadgeID:
		if src.ModuleLevel != 0 || src.Module != nil ||
			len(src.ModuleTraitOverride) > 0 || len(src.ModuleTalentOverrides) > 0 {
			return CairnConfig{}, fmt.Errorf("cairn: invalid badge/no-module payload for %q lv%d", src.ModuleID, src.ModuleLevel)
		}
	case cairnModuleXID:
		if src.Elite != 2 || src.Level < 50 || src.ModuleLevel < 1 || src.ModuleLevel > 3 ||
			src.Module == nil || src.Module.ID != cairnModuleXID || src.Module.Level != src.ModuleLevel {
			return CairnConfig{}, fmt.Errorf("cairn: invalid module %s level %d", src.ModuleID, src.ModuleLevel)
		}
		if len(src.ModuleTraitOverride) == 0 {
			return CairnConfig{}, fmt.Errorf("cairn: missing module trait override")
		}
		tm, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		for k := range tm {
			if !cairnModuleTraitKeys[k] {
				return CairnConfig{}, fmt.Errorf("cairn: unknown module trait key %q", k)
			}
		}
		if v, ok := tm["ep_damage_scale"]; ok && v > 0 {
			cfg.ModEpDamageScale = v
		} else {
			return CairnConfig{}, fmt.Errorf("cairn: missing ep_damage_scale in module trait")
		}
		wantTalOverrides := 0
		if src.ModuleLevel >= 2 {
			wantTalOverrides = 1
		}
		if len(src.ModuleTalentOverrides) != wantTalOverrides {
			return CairnConfig{}, fmt.Errorf("cairn: expected %d module talent overrides, got %d", wantTalOverrides, len(src.ModuleTalentOverrides))
		}
		for _, mt := range src.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)
			for k := range m {
				if !cairnModuleTalentKeys[k] {
					return CairnConfig{}, fmt.Errorf("cairn: unknown module talent key %q", k)
				}
			}
			applyTal(mt)
		}
	default:
		return CairnConfig{}, fmt.Errorf("cairn: unsupported module %q", src.ModuleID)
	}

	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch src.Slot {
		case 1:
			cfg.S1MaxHPPct = nums["max_hp"]
			if cfg.S1MaxHPPct <= 0 {
				return CairnConfig{}, fmt.Errorf("cairn: invalid S1 max_hp")
			}
		case 2:
			cfg.S2BuffDuration = nums["buff_duration"]
			cfg.S2ShieldHPRatio = nums["shield_hp_ratio"]
			cfg.S2ShieldMaxHPRatio = nums["shield_max_hp_ratio"]
			cfg.S2AtkScale = nums["atk_scale"]
			cfg.S2EpDamageRatio = nums["ep_damage_ratio"]
			if cfg.S2BuffDuration <= 0 || cfg.S2ShieldHPRatio <= 0 || cfg.S2ShieldMaxHPRatio <= 0 ||
				cfg.S2AtkScale <= 0 || cfg.S2EpDamageRatio <= 0 {
				return CairnConfig{}, fmt.Errorf("cairn: invalid S2 blackboard")
			}
			if len(src.SkillRangeAbsCells) > 0 {
				cfg.S2RangeCells = append([][2]int(nil), src.SkillRangeAbsCells...)
			}
		}
	}
	return cfg, nil
}

type cairnHandler struct{}

func (cairnHandler) CharID() string { return cairnCharID }

func (cairnHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseCairnConfig(src); err != nil {
		return err
	}
	out.DamageType = "PHYSICAL"
	return setOperatorOutCustomSource(out, cairnSourceKey, src)
}

func (cairnHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, row DeployRow, _ *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if act != nil {
		act.DamageType = "PHYSICAL"
	}
	if row.Skill == 2 {
		if sk != nil {
			// S2「震撼型指路」在 gamedata 中 duration=-1.0，实际为瞬发技能，
			// 屏障与周围地面敌人持续伤害/神经损伤由运行态独立维护 buff_duration（10s）。
			sk.Infinite = false
			sk.Duration = 0
		}
		if act != nil {
			act.AtkScale = 1.0
		}
	}
	return nil
}

func cairnAuditGaps(src *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	gaps := pluginAuditGaps(src, name, instance, skillActivates, cairnClaimSpec)
	if _, err := parseCairnConfig(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "cairn.invalid_source",
			CharID:   cairnCharID,
			Operator: name,
			Instance: instance,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (cairnHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, cairnSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return cairnAuditGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (cairnHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, cairnSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return cairnAuditGaps(src, op.Name, instance, op.Skill != nil)
}

func (h cairnHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (cairnHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, cairnSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("cairn: missing %s", cairnSourceKey)
	}
	cfg, err := parseCairnConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &CairnRuntime{Config: cfg})
	return nil
}

func (cairnHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	setOperatorState(op, nil)
}

func (cairnHandler) OnSkillActivate(op *operator, _ float64, _ bool, _ *Verdict) {
	rt, ok := getOperatorState[CairnRuntime](op)
	if !ok || rt.Config.Slot != 2 {
		return
	}
	// S2「震撼型指路」：立即获得屏障（上限 shield_max_hp_ratio * maxHP），并开启 10s 周围地面敌人法伤 + 神经损伤光环。
	maxHP := op.maxHP()
	if rt.Config.S2ShieldHPRatio > 0 && maxHP > 0 {
		add := maxHP * rt.Config.S2ShieldHPRatio
		capVal := maxHP * rt.Config.S2ShieldMaxHPRatio
		rt.BarrierHP = math.Min(capVal, rt.BarrierHP+add)
		rt.BarrierLeft = rt.Config.S2BuffDuration
	}
	rt.S2AuraLeft = rt.Config.S2BuffDuration
}

func (cairnHandler) OnSkillDeactivate(_ *operator) {}

func (cairnHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, _ []*operator, _ float64, _ *Verdict) float64 {
	if op == nil || !op.alive() || amount <= 0 || dmgType == "LIFE_LOSS" {
		return amount
	}
	rt, ok := getOperatorState[CairnRuntime](op)
	if !ok || rt.BarrierLeft <= 0 || rt.BarrierHP <= 0 {
		return amount
	}
	absorbed := math.Min(rt.BarrierHP, amount)
	rt.BarrierHP -= absorbed
	if rt.BarrierHP <= 1e-9 {
		rt.BarrierHP = 0
	}
	return amount - absorbed
}

func cairnS2InRange(op *operator, rt *CairnRuntime, e *enemy) bool {
	if e.blockedBy == op {
		return true
	}
	ec := cellOf(e.position)
	if len(rt.Config.S2RangeCells) > 0 {
		return slices.Contains(rt.Config.S2RangeCells, ec)
	}
	oc := cellOf(op.cell)
	dx := ec[0] - oc[0]
	if dx < 0 {
		dx = -dx
	}
	dy := ec[1] - oc[1]
	if dy < 0 {
		dy = -dy
	}
	return dx <= 1 && dy <= 1
}

func (cairnHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, verdict *Verdict) {
	if dt <= 0 {
		return
	}
	for _, op := range ops {
		if op == nil || op.spec.CharID != cairnCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[CairnRuntime](op)
		if !ok {
			continue
		}

		if rt.BarrierLeft > 0 {
			rt.BarrierLeft -= dt
			if rt.BarrierLeft <= 1e-9 {
				rt.BarrierLeft = 0
				rt.BarrierHP = 0
			}
		}

		atk := op.atk()
		epScale := 1.0
		if len(op.blocking) > 0 && rt.Config.ModEpDamageScale > 1.0 {
			epScale = rt.Config.ModEpDamageScale
		}

		// T1「过饱和讲解」：对自身阻挡的敌人每秒造成相当于攻击力 ep_damage_ratio 的神经损伤。
		if rt.Config.HasTalent1 && rt.Config.T1EpDamageRatio > 0 && len(op.blocking) > 0 {
			epAmt := atk * rt.Config.T1EpDamageRatio * dt * epScale
			if epAmt > 0 {
				for _, e := range op.blocking {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.pendingReborn() || e.isNeutralAlly() {
						continue
					}
					e.applyElementDamage(elemSanity, epAmt, op, t)
				}
			}
		}

		// S2「震撼型指路」：自身周围地面敌人 buff_duration 秒内每秒受到法术伤害和神经损伤。
		if rt.S2AuraLeft > 0 {
			step := math.Min(dt, rt.S2AuraLeft)
			rt.S2AuraLeft -= dt
			if rt.S2AuraLeft <= 1e-9 {
				rt.S2AuraLeft = 0
			}
			if step > 0 {
				epAmt := atk * rt.Config.S2EpDamageRatio * step * epScale
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.pendingReborn() || e.spec.IsFlying || e.isNeutralAlly() {
						continue
					}
					if !cairnS2InRange(op, rt, e) {
						continue
					}
					if rt.Config.S2AtkScale > 0 {
						dmg := resolveDamage(atk*step, "MAGIC", rt.Config.S2AtkScale, e.def(), e.res(), 0)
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
					if epAmt > 0 && e.alive() && !e.pendingReborn() {
						e.applyElementDamage(elemSanity, epAmt, op, t)
					}
				}
			}
		}
	}
}
