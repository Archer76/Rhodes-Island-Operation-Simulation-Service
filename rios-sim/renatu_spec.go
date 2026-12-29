package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	renatuCharID          = "char_4241_renatu"
	renatuCustomSourceKey = "renatu_source"
	renatuModuleXID       = "uniequip_002_renatu"
)

func init() {
	core.RegisterImplementedOperator(renatuCharID, "初旬")
	registerOperatorHandler(renatuHandler{})
}

var renatuClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		renatuModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"scale": true,
	},
	TalentKeys: map[string]bool{
		"trigger_delay": true,
		"damage_scale":  true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale": true,
		},
		2: {
			"atk":           true,
			"trigger_limit": true,
			"bind_duration": true,
		},
	},
}

// RenatuConfig 是初旬（char_4241_renatu）从真实 gamedata 证据提取的强类型战斗配置。
type RenatuConfig struct {
	Elite          int
	Potential      int
	Slot           int
	SkillLevel     int
	ModuleID       string
	ModuleLevel    int
	TraitHealScale float64

	HasTalent1     bool
	T1TriggerDelay float64
	T1DamageScale  float64

	S1AtkScale     float64
	S2AtkPct       float64
	S2TriggerLimit int
	S2BindDuration float64
}

// RenatuRuntime 保存初旬在单场战斗中的运行态。
type RenatuRuntime struct {
	Config           RenatuConfig
	Dwell            map[*enemy]float64
	S2Bound          map[*enemy]bool
	S1EmpoweredSwing bool

	// 可观测统计（供单测与排障核验）
	TotalT1Triggered int
	TotalS1Triggers  int
	TotalS2Binds     int
	TotalHealCount   int
	TotalHealed      float64
}

func parseRenatuConfig(src *PluginSourceSpec) (RenatuConfig, error) {
	if src == nil {
		return RenatuConfig{}, fmt.Errorf("renatu: nil PluginSourceSpec")
	}
	if src.CharID != renatuCharID {
		return RenatuConfig{}, fmt.Errorf("renatu: unexpected char_id %q", src.CharID)
	}
	cfg := RenatuConfig{
		Elite:          src.Elite,
		Potential:      src.Potential,
		Slot:           src.Slot,
		SkillLevel:     src.SkillLevel,
		ModuleID:       src.ModuleID,
		ModuleLevel:    src.ModuleLevel,
		TraitHealScale: 0.5,
	}

	// 1. 特性（及模组特性覆写）
	traitRaw := src.TraitCandidate
	if len(src.ModuleTraitOverride) > 0 {
		traitRaw = src.ModuleTraitOverride
	}
	if len(traitRaw) > 0 {
		nums, _, _ := extractRawBlackboardMap(traitRaw)
		if v, ok := nums["scale"]; ok && v > 0 {
			cfg.TraitHealScale = v
		}
	}

	// 2. 第一天赋「新编大百科全书」（及模组 Lv2/3 天赋覆写）
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if len(nums) == 0 {
			continue
		}
		cfg.HasTalent1 = true
		if v, ok := nums["trigger_delay"]; ok {
			cfg.T1TriggerDelay = v
		}
		if v, ok := nums["damage_scale"]; ok {
			cfg.T1DamageScale = v
		}
	}
	for _, mTal := range src.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mTal)
		if len(nums) == 0 {
			continue
		}
		cfg.HasTalent1 = true
		if v, ok := nums["trigger_delay"]; ok {
			cfg.T1TriggerDelay = v
		}
		if v, ok := nums["damage_scale"]; ok {
			cfg.T1DamageScale = v
		}
	}
	if cfg.HasTalent1 && (cfg.T1TriggerDelay <= 0 || cfg.T1DamageScale <= 0) {
		return RenatuConfig{}, fmt.Errorf("renatu: invalid T1 blackboard delay=%.4f scale=%.4f", cfg.T1TriggerDelay, cfg.T1DamageScale)
	}

	// 3. 技能黑板
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch src.Slot {
		case 1:
			cfg.S1AtkScale = nums["atk_scale"]
			if cfg.S1AtkScale <= 0 {
				return RenatuConfig{}, fmt.Errorf("renatu: S1 missing atk_scale")
			}
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2TriggerLimit = int(math.Round(nums["trigger_limit"]))
			cfg.S2BindDuration = nums["bind_duration"]
			if cfg.S2TriggerLimit <= 0 || cfg.S2BindDuration <= 0 {
				return RenatuConfig{}, fmt.Errorf("renatu: S2 invalid trigger_limit=%d bind_duration=%.4f", cfg.S2TriggerLimit, cfg.S2BindDuration)
			}
		}
	}

	return cfg, nil
}

type renatuHandler struct{}

func (renatuHandler) CharID() string { return renatuCharID }

func (renatuHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseRenatuConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, renatuCustomSourceKey, src)
}

func (renatuHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	// 咒愈师平A与技能均为法术攻击敌人并按造成伤害治疗友方，不属于常规「恢复友方单位生命」的纯治疗医疗。
	out.Heals = nil
	out.DamageType = "MAGIC"
	if act != nil {
		act.DamageType = "MAGIC"
		if row.Skill == 2 {
			act.MaxTarget = 2
		}
	}
	return nil
}

func (renatuHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, renatuCustomSourceKey)
	if err != nil {
		return []mechanisms.Gap{{
			ID: "renatu.source.unmarshal_error", Status: "unimplemented", Source: "operator_spec",
			CharID: renatuCharID, Operator: out.Name, Key: renatuCustomSourceKey, Instance: row.PlanIdx,
			Reason: err.Error(),
		}}, true
	}
	if !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, renatuClaimSpec), true
}

func (renatuHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, renatuCustomSourceKey)
	if err != nil {
		return []mechanisms.Gap{{
			ID: "renatu.source.unmarshal_error", Status: "unimplemented", Source: "operator_spec",
			CharID: op.CharID, Operator: op.Name, Key: renatuCustomSourceKey, Instance: instance,
			Reason: err.Error(),
		}}
	}
	if !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, renatuClaimSpec)
}

func (renatuHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, renatuCustomSourceKey)
	if err != nil {
		return []mechanisms.Gap{{
			ID: "renatu.source.unmarshal_error", Status: "unimplemented", Source: "operator_spec",
			CharID: op.CharID, Operator: op.Name, Key: renatuCustomSourceKey, Instance: instance,
			Reason: err.Error(),
		}}
	}
	if !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	activates := op.Skill != nil
	return pluginAuditGaps(src, op.Name, instance, activates, renatuClaimSpec)
}

func (renatuHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}

func (renatuHandler) MaxTarget(o *operator) (int, bool) {
	if rt, ok := getOperatorState[RenatuRuntime](o); ok && rt.Config.Slot == 2 && o.skillActive {
		return 2, true
	}
	return 1, true
}

func (renatuHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, renatuCustomSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("renatu: missing %s custom source on deploy", renatuCustomSourceKey)
	}
	cfg, err := parseRenatuConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &RenatuRuntime{
		Config:  cfg,
		Dwell:   make(map[*enemy]float64),
		S2Bound: make(map[*enemy]bool),
	})
	return nil
}

func (renatuHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[RenatuRuntime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		rt.S1EmpoweredSwing = true
	case 2:
		rt.S2Bound = make(map[*enemy]bool)
	}
}

func (renatuHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[RenatuRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.S2Bound = make(map[*enemy]bool)
	}
}

func (renatuHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != renatuCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[RenatuRuntime](op)
		if !ok {
			continue
		}
		cells := op.targetRange()
		seenAlive := make(map[*enemy]bool, len(enemies))
		for _, e := range enemies {
			if e == nil || !e.alive() || e.offMap || e.leaked {
				continue
			}
			seenAlive[e] = true
			ecell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if inCells(cells, ecell) {
				// 第一天赋「新编大百科全书」：持续追踪敌人在攻击范围内的连续停留时间
				rt.Dwell[e] += dt
				// 技能二「标志重捕法」：技能期间使至多 trigger_limit (5) 个不同敌人进入范围后束缚
				if rt.Config.Slot == 2 && op.skillActive &&
					!rt.S2Bound[e] && len(rt.S2Bound) < rt.Config.S2TriggerLimit {
					e.applyBind(rt.Config.S2BindDuration)
					rt.S2Bound[e] = true
					rt.TotalS2Binds++
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "renatu_s2_bind", Who: op.spec.Name,
						})
					}
				}
			} else {
				// PRTS 备注：离开范围后立即失效，再次进入需重新计时
				delete(rt.Dwell, e)
			}
		}
		for e := range rt.Dwell {
			if !seenAlive[e] {
				delete(rt.Dwell, e)
			}
		}
	}
}

func (renatuHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[RenatuRuntime](op)
	if !ok {
		return false
	}
	maxT := 1
	if rt.Config.Slot == 2 && op.skillActive {
		maxT = 2
	}
	targets := pickTargets(op, enemies, maxT, t)
	if len(targets) == 0 {
		return false
	}

	// 判断本次出手是否为 S1「无接触救助」强化击
	scale := 1.0
	healTargetCnt := 1
	s1Swing := false
	if rt.Config.Slot == 1 {
		if rt.S1EmpoweredSwing {
			s1Swing = true
			rt.S1EmpoweredSwing = false
		} else if op.spec.Skill != nil && op.spec.Skill.SPCost > 0 && op.sp >= op.spec.Skill.SPCost {
			s1Swing = true
			op.sp -= op.spec.Skill.SPCost
			if op.sp < 0 {
				op.sp = 0
			}
		}
		if s1Swing {
			scale = rt.Config.S1AtkScale
			healTargetCnt = 2
			rt.TotalS1Triggers++
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "renatu_s1_strike", Who: op.spec.Name,
				})
			}
		}
	}

	for _, target := range targets {
		if target == nil || !target.alive() {
			continue
		}
		dmg := resolveDamage(power, "MAGIC", scale, target.def(), target.res(), target.dodgeVs("MAGIC"))
		dmg += target.logosMagicFlat()
		dmg = applyEnemyMagicFragile(target, "MAGIC", dmg)
		if rt.Config.HasTalent1 && rt.Dwell[target] >= rt.Config.T1TriggerDelay {
			dmg *= rt.Config.T1DamageScale
			rt.TotalT1Triggered++
		}
		if tm, ok := operatorHandlerFor(op.spec.CharID).(TargetDamageModifier); ok {
			dmg = tm.ModifyDamageToTarget(op, target, "MAGIC", dmg, len(targets))
		}
		dealt := target.takeTyped(dmg, "MAGIC", op, false)
		if dealt <= 0 {
			continue
		}
		if verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() && !target.pendingReborn() {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "kill", Who: target.spec.Name,
				})
			}
		}
		// 咒愈师特性：按造成伤害（正式应用扣血/锁血前的确定值 dmg）的 scale 治疗范围内友方干员
		healAmt := dmg * rt.Config.TraitHealScale
		if healAmt > 0 {
			allies := pickHeals(op, ops, healTargetCnt)
			for _, ally := range allies {
				healed := ally.healFromCharacter(op, healAmt, verdict)
				rt.TotalHealed += healed
				rt.TotalHealCount++
			}
		}
	}

	if !s1Swing {
		spOnAttack(op)
	}
	return true
}
