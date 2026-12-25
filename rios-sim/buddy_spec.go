package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	buddyCharID    = "char_4215_buddy"
	buddySourceKey = "buddy_4215_source"
)

func init() {
	core.RegisterImplementedOperator(buddyCharID, "罗德岛隐秘队")
	registerOperatorHandler(buddyHandler{})
}

var buddyClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys: map[string]bool{
		"atk_scale": true,
	},
	TalentKeys: map[string]bool{
		"attack@atk_scale_boom": true,
		"attack@boom_duration":  true,
		"attack@cost":           true,
		"attack@max_boom_cnt":   true,
		"attack@stun_duration":  true,
		"max_cnt":               true,
	},
	SkillKeys: map[int]map[string]bool{},
}

type BuddyConfig struct {
	Elite          int
	Potential      int
	TraitBlockMult float64 // 1.5
	MaxBoomCnt     int     // 3
	BoomAtkScale   float64 // 1.5 ~ 5.0 (pot 0..5)
	BoomDuration   float64 // 30.0
	BoomStunDur    float64 // 2.0 ~ 3.0
	BoomCost       float64 // 1.0
}

type buddyBomb struct {
	ExpireAt float64
	LastHP   float64
}

type BuddyRuntime struct {
	Config      BuddyConfig
	TaggedCount int
	TaggedEver  map[*enemy]bool
	ActiveBombs map[*enemy]*buddyBomb
	PendingCost float64
}

func parseBuddyConfig(src *PluginSourceSpec) (BuddyConfig, error) {
	if src == nil {
		return BuddyConfig{}, fmt.Errorf("buddy: nil PluginSourceSpec")
	}
	cfg := BuddyConfig{
		Elite:          src.Elite,
		Potential:      src.Potential,
		TraitBlockMult: 1.5,
		MaxBoomCnt:     3,
		BoomAtkScale:   1.5,
		BoomDuration:   30.0,
		BoomStunDur:    2.0,
		BoomCost:       1.0,
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.TraitBlockMult = v
		}
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["attack@atk_scale_boom"]; ok && v > 0 {
			cfg.BoomAtkScale = v
		}
		if v, ok := nums["attack@boom_duration"]; ok && v > 0 {
			cfg.BoomDuration = v
		}
		if v, ok := nums["attack@cost"]; ok && v > 0 {
			cfg.BoomCost = v
		}
		if v, ok := nums["attack@max_boom_cnt"]; ok && v > 0 {
			cfg.MaxBoomCnt = int(math.Round(v))
		} else if v, ok := nums["max_cnt"]; ok && v > 0 {
			cfg.MaxBoomCnt = int(math.Round(v))
		}
		if v, ok := nums["attack@stun_duration"]; ok && v > 0 {
			cfg.BoomStunDur = v
		}
	}
	return cfg, nil
}

type buddyHandler struct{}

func (buddyHandler) CharID() string { return buddyCharID }

func (buddyHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseBuddyConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, buddySourceKey, src)
}

func (buddyHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, buddySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, buddyClaimSpec), true
}

func (buddyHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, buddySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, buddyClaimSpec)
}

func (buddyHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, buddySourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, buddyClaimSpec)
}

func (buddyHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, buddySourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("buddy: missing %s", buddySourceKey)
	}
	cfg, err := parseBuddyConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &BuddyRuntime{
		Config:      cfg,
		TaggedEver:  map[*enemy]bool{},
		ActiveBombs: map[*enemy]*buddyBomb{},
	})
	return nil
}

// 特性：攻击援军（攻击范围内友方）阻挡的敌人时攻击力提升至 150%。
func (buddyHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	if op == nil || target == nil || target.blockedBy == nil || !op.alive() {
		return dmg
	}
	rt, ok := getOperatorState[BuddyRuntime](op)
	if !ok {
		return dmg
	}
	bc := [2]int{int(math.RoundToEven(target.blockedBy.cell[0])), int(math.RoundToEven(target.blockedBy.cell[1]))}
	if inCells(op.targetRange(), bc) {
		return dmg * rt.Config.TraitBlockMult
	}
	return dmg
}

// 天赋「猫式起爆龙弹」：对前 3 个敌人首次进行攻击时改为附着起爆龙弹（不造成普攻伤害）；
// 若目标已被附着过或已达上限，则走正常普攻（同时记录普攻后血量避免自身伤害误引爆）。
func (buddyHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[BuddyRuntime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()
	var target *enemy
	bestProg := -1.0
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(rng, ec) {
			continue
		}
		if target == nil || e.progress > bestProg {
			target = e
			bestProg = e.progress
		}
	}
	if target == nil {
		return false
	}
	// 对前 MaxBoomCnt 个敌人首次攻击：附着猫式起爆龙弹
	if rt.TaggedCount < rt.Config.MaxBoomCnt && !rt.TaggedEver[target] {
		rt.TaggedEver[target] = true
		rt.TaggedCount++
		rt.ActiveBombs[target] = &buddyBomb{
			ExpireAt: t + rt.Config.BoomDuration,
			LastHP:   target.hp,
		}
		return true
	}
	// 普通攻击（自身伤害不引爆龙弹，同步更新 LastHP）
	scale := 1.0
	if target.blockedBy != nil {
		bc := [2]int{int(math.RoundToEven(target.blockedBy.cell[0])), int(math.RoundToEven(target.blockedBy.cell[1]))}
		if inCells(rng, bc) {
			scale = rt.Config.TraitBlockMult
		}
	}
	dmg := resolveDamage(op.atk(), "PHYSICAL", scale, target.def(), target.res(), 0)
	dealt := target.takeTyped(dmg, "PHYSICAL", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
	}
	if b, has := rt.ActiveBombs[target]; has {
		b.LastHP = target.hp
	}
	if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
		target.deathTime = t
		delete(rt.ActiveBombs, target)
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
	return true
}

// 检测被附着“猫式起爆龙弹”的敌人是否受到来自我方其他单位的伤害，若是则引爆：
// 造成 150%~500% 物理伤害、2~3s 晕眩，并回复 1 点部署费用。
func (buddyHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != buddyCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[BuddyRuntime](op)
		if !ok || len(rt.ActiveBombs) == 0 {
			continue
		}
		for e, b := range rt.ActiveBombs {
			if e == nil || !e.alive() || e.leaked || t >= b.ExpireAt {
				delete(rt.ActiveBombs, e)
				continue
			}
			if e.hp < b.LastHP-1e-6 {
				// 受到来自其他友方单位的伤害 -> 引爆！
				delete(rt.ActiveBombs, e)
				dmg := resolveDamage(op.atk(), "PHYSICAL", rt.Config.BoomAtkScale, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				if e.alive() && rt.Config.BoomStunDur > 0 {
					e.applyStun(rt.Config.BoomStunDur)
				}
				rt.PendingCost += rt.Config.BoomCost
				if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
					e.deathTime = t
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
					}
				}
			} else if e.hp > b.LastHP {
				b.LastHP = e.hp
			}
		}
	}
}

func (buddyHandler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	total := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != buddyCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[BuddyRuntime](op)
		if !ok || rt.PendingCost <= 0 {
			continue
		}
		total += rt.PendingCost
		rt.PendingCost = 0
	}
	return total
}
