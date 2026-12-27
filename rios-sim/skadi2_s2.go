package main

import (
	"fmt"
	"math"
)

const skadi2ID = "char_1012_skadi2"

type skadi2Handler struct{ declarativePluginOp }
type bardS2 struct {
	regen, activeRegen, atkRatio, defRatio float64
	allyBonus, hunterBonus, currentBonus   float64
}

func (h skadi2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if row.Skill != 2 {
		return h.declarativePluginOp.AdjustBoundSkill(out, st, row, meta, sk, act)
	}
	if sk != nil {
		sk.Infinite = true
		sk.Duration = 0
	}
	// The skill's ATK and DEF coefficients belong to recipients, not Skadi.
	if act != nil {
		act.ATK = out.ATK
		act.DEF = out.DEF
	}
	return nil
}

func (h skadi2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, h.sourceKey)
	if err != nil || !ok || src == nil || src.Slot != 2 {
		return err
	}
	if src.OperatorSkill == nil {
		return fmt.Errorf("skadi2: missing S2 source")
	}
	trait, _, _ := extractRawBlackboardMap(src.TraitCandidate)
	sk, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
	const regen = "attack@atk_to_hp_recovery_ratio"
	rt := &bardS2{regen: trait[regen], activeRegen: sk[regen], atkRatio: sk["atk"], defRatio: sk["def"]}
	for _, tal := range src.Talents {
		n, _, _ := extractRawBlackboardMap(tal.Raw)
		if b, ok := n["skadi2_t_2[atk][1].atk"]; ok {
			rt.allyBonus = b
			rt.hunterBonus = n["skadi2_t_2[atk][2].atk"]
		}
	}
	if rt.regen <= 0 || rt.activeRegen <= 0 || rt.atkRatio <= 0 || rt.defRatio <= 0 {
		return fmt.Errorf("skadi2: missing S2 inspiration or regeneration")
	}
	setOperatorState(op, rt)
	return nil
}

func (h skadi2Handler) ModifyATK(o *operator, cur float64) float64 {
	if rt, ok := getOperatorState[bardS2](o); ok {
		return cur + o.spec.ATK*rt.currentBonus
	}
	return cur
}

// Inspiration is a final flat stat addition. Regeneration is not a heal
// event and does not cleanse the attack debuff from a Rotchaser.
func (h skadi2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, v *Verdict) {
	for _, owner := range ops {
		if owner == nil || !owner.alive() || owner.spec.CharID != skadi2ID {
			continue
		}
		rt, ok := getOperatorState[bardS2](owner)
		if !ok {
			continue
		}
		cells := owner.targetRange()
		rt.currentBonus = 0
		for _, ally := range ops {
			if ally == nil || !ally.alive() || ally == owner || ally.isSummon || !inCells(cells, cellOf(ally.cell)) {
				continue
			}
			rt.currentBonus = rt.allyBonus
			if isAbyssalHunter(ally) {
				rt.currentBonus = rt.hunterBonus
				break
			}
		}
		rate := rt.regen
		if owner.skillActive {
			rate = rt.activeRegen
		}
		atk, def := owner.atk(), owner.defense()
		for _, ally := range ops {
			if ally == nil || !ally.alive() || !inCells(cells, cellOf(ally.cell)) {
				continue
			}
			ally.hp = math.Min(ally.maxHP(), ally.hp+atk*rate*dt)
			if owner.skillActive && ally != owner {
				ally.inspiredATK = math.Max(ally.inspiredATK, rt.atkRatio*atk)
				ally.inspiredDEF = math.Max(ally.inspiredDEF, rt.defRatio*def)
			}
		}
	}
}
