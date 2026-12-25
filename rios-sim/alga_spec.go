package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	algaCharID    = "char_4245_alga"
	algaSourceKey = "alga_source"
	algaModuleXID = "uniequip_002_alga"
)

func init() {
	core.RegisterImplementedOperator(algaCharID, "奥尔佳")
	registerOperatorHandler(algaHandler{})
}

var algaClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		algaModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"atk_scale": true,
	},
	TalentKeys: map[string]bool{
		"alga[atk_up].atk":      true,
		"alga[check_enemy].atk": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale": true,
		},
		2: {
			"atk":                    true,
			"talent_scale":           true,
			"attack@debuff_duration": true,
			"attack@taunt_level":     true,
		},
	},
}

type AlgaConfig struct {
	Elite               int
	Potential           int
	Slot                int
	SkillLevel          int
	TraitUnblockedScale float64

	T1BaseAtkPct  float64
	T1BonusAtkPct float64

	S1AtkScale    float64
	S2AtkPct      float64
	S2TalentScale float64
	S2DebuffDur   float64
	S2TauntLevel  float64
}

type AlgaRuntime struct {
	Config           AlgaConfig
	HasEliteInRange  bool
	CheckAccum       float64
	S1EmpoweredSwing bool
	TauntTargetIdx   int
	TauntUntil       float64
}

func parseAlgaConfig(src *PluginSourceSpec) (AlgaConfig, error) {
	if src == nil {
		return AlgaConfig{}, fmt.Errorf("alga: nil PluginSourceSpec")
	}
	cfg := AlgaConfig{
		Elite:               src.Elite,
		Potential:           src.Potential,
		Slot:                src.Slot,
		SkillLevel:          src.SkillLevel,
		TraitUnblockedScale: 1.2,
	}
	traitRaw := src.TraitCandidate
	if len(src.ModuleTraitOverride) > 0 {
		traitRaw = src.ModuleTraitOverride
	}
	if len(traitRaw) > 0 {
		nums, _, _ := extractRawBlackboardMap(traitRaw)
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.TraitUnblockedScale = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["alga[atk_up].atk"]; ok {
			cfg.T1BaseAtkPct = v
		}
		if v, ok := nums["alga[check_enemy].atk"]; ok {
			cfg.T1BonusAtkPct = v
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
		switch src.Slot {
		case 1:
			cfg.S1AtkScale = nums["atk_scale"]
			if cfg.S1AtkScale <= 0 {
				return AlgaConfig{}, fmt.Errorf("alga: S1 missing atk_scale")
			}
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2TalentScale = nums["talent_scale"]
			cfg.S2DebuffDur = nums["attack@debuff_duration"]
			cfg.S2TauntLevel = nums["attack@taunt_level"]
		}
	}
	return cfg, nil
}

func isEliteOrBoss(e *enemy) bool {
	if e == nil {
		return false
	}
	lt := strings.ToUpper(strings.TrimSpace(e.spec.LevelType))
	return lt == "ELITE" || lt == "BOSS"
}

type algaHandler struct{}

func (algaHandler) CharID() string { return algaCharID }

func (algaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseAlgaConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, algaSourceKey, src)
}

func (algaHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if sk != nil && row.Skill == 1 {
		sk.Infinite = false
		sk.Duration = 0
	}
	if act != nil {
		act.DamageType = "PHYSICAL"
	}
	return nil
}

func (algaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, algaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, algaClaimSpec), true
}

func (algaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, algaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, algaClaimSpec)
}

func (algaHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, algaSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, algaClaimSpec)
}

func (algaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, algaSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("alga: missing %s", algaSourceKey)
	}
	cfg, err := parseAlgaConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &AlgaRuntime{
		Config:         cfg,
		TauntTargetIdx: -1,
	})
	return nil
}

func (algaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if rt, ok := getOperatorState[AlgaRuntime](op); ok && rt.Config.Slot == 1 {
		rt.S1EmpoweredSwing = true
	}
}

func (algaHandler) OnSkillDeactivate(op *operator) {}

func (algaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != algaCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[AlgaRuntime](op)
		if !ok {
			continue
		}
		if rt.TauntTargetIdx >= 0 && t >= rt.TauntUntil {
			rt.TauntTargetIdx = -1
		}
		rt.CheckAccum += dt
		if rt.CheckAccum+1e-9 >= 0.1 || t == 0 {
			rt.CheckAccum = 0
			found := false
			rng := op.targetRange()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				if !isEliteOrBoss(e) {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					found = true
					break
				}
			}
			rt.HasEliteInRange = found
		}
	}
}

func (algaHandler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || target == nil || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[AlgaRuntime](provider)
	if !ok {
		return 0
	}
	// 范围 x-4：3x3 九宫格（含自身）
	dx := math.Abs(math.RoundToEven(provider.cell[0]) - math.RoundToEven(target.cell[0]))
	dy := math.Abs(math.RoundToEven(provider.cell[1]) - math.RoundToEven(target.cell[1]))
	if dx > 1 || dy > 1 {
		return 0
	}
	pct := rt.Config.T1BaseAtkPct
	if rt.HasEliteInRange {
		pct += rt.Config.T1BonusAtkPct
	}
	if rt.Config.Slot == 2 && provider.skillActive && rt.Config.S2TalentScale > 0 {
		pct *= rt.Config.S2TalentScale
	}
	return pct
}

func (algaHandler) EnemyTauntDeltaFor(op *operator, e *enemy) float64 {
	if op == nil || e == nil || !op.alive() {
		return 0
	}
	rt, ok := getOperatorState[AlgaRuntime](op)
	if !ok || rt.TauntTargetIdx != e.index {
		return 0
	}
	if op.sim != nil && op.sim.time != nil && *op.sim.time >= rt.TauntUntil {
		return 0
	}
	return rt.Config.S2TauntLevel
}

func (algaHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[AlgaRuntime](op)
	if !ok {
		return false
	}
	// 奥尔佳第一天赋索敌：优先攻击「攻击力最高的精英及领袖敌人」（优先级高于自身阻挡）
	rng := op.targetRange()
	blockedSet := map[*enemy]bool{}
	for _, b := range op.blocking {
		if b != nil && b.alive() && !b.leaked {
			blockedSet[b] = true
		}
	}
	cands := make([]*enemy, 0, 8)
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.spec.IsFlying {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) || e.isSleeping() {
			continue
		}
		if !blockedSet[e] {
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if !inCells(rng, ec) {
				continue
			}
		}
		cands = append(cands, e)
	}
	if len(cands) == 0 {
		return false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		ae, be := isEliteOrBoss(a), isEliteOrBoss(b)
		if ae != be {
			return ae
		}
		if ae && be && a.atk() != b.atk() {
			return a.atk() > b.atk()
		}
		ab, bb := blockedSet[a], blockedSet[b]
		if ab != bb {
			return ab
		}
		at, bt := a.tauntLevel(), b.tauntLevel()
		if at != bt {
			return at > bt
		}
		return a.progress > b.progress
	})
	target := cands[0]

	// 判定 S1 攻击回复二连击
	hits := 1
	scale := 1.0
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
			hits = 2
			scale = rt.Config.S1AtkScale
		}
	}

	// 教官特性：攻击自身未阻挡敌人时攻击力提升至 120% / 模组 130%
	effPower := power
	if target.blockedBy != op {
		effPower *= rt.Config.TraitUnblockedScale
	}

	for h := 0; h < hits; h++ {
		if !target.alive() {
			break
		}
		dmg := resolveDamage(effPower, "PHYSICAL", scale, target.def(), target.res(), target.dodgeVs("PHYSICAL"))
		dealt := target.takeTyped(dmg, "PHYSICAL", op, false)
		if dealt > 0 {
			if verdict != nil {
				verdict.DamageDealt += dealt
			}
			// S2：成功造成物理伤害时，施加 2.0s 停顿 + 排他性嘲讽 +1
			if rt.Config.Slot == 2 && op.skillActive && rt.Config.S2DebuffDur > 0 {
				target.sluggishTimer = math.Max(target.sluggishTimer, rt.Config.S2DebuffDur)
				rt.TauntTargetIdx = target.index
				rt.TauntUntil = t + rt.Config.S2DebuffDur
			}
			if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
				target.deathTime = t
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
				}
			}
		}
	}

	if !s1Swing {
		spOnAttack(op)
	}
	return true
}
