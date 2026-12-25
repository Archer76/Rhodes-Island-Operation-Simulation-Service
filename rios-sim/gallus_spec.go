package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	gallusCharID    = "char_4227_gallus"
	gallusSourceKey = "gallus_4227_source"
)

type gallusHandler struct{}

func init() {
	core.RegisterImplementedOperator(gallusCharID, "GALLUS²")
	registerOperatorHandler(gallusHandler{})
}

func (gallusHandler) CharID() string { return gallusCharID }

var gallusClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"duration":         true,
		"buff_duration":    true,
		"magic_resistance": true,
	},
}

type gallusRuntime struct {
	WindowDur   float64
	ActiveUntil float64
	BuffDur     float64
	ResMulDelta float64
	DebuffUntil map[int]float64
}

func gallusDecode(src *PluginSourceSpec) (*gallusRuntime, error) {
	bad := fmt.Errorf("invalid GALLUS² source, talent, skill or module")
	if src == nil || !src.ConsumerImplemented || src.CharID != gallusCharID ||
		src.Elite != 0 || src.Level < 1 || src.Level > 30 ||
		src.Potential < 1 || src.Potential > 6 ||
		src.Slot != 0 || src.SkillID != "" || src.OperatorSkill != nil ||
		src.ModuleID != "" || src.ModuleLevel != 0 || src.Module != nil ||
		len(src.ModuleTraitOverride) > 0 || len(src.ModuleTalentOverrides) > 0 ||
		len(src.Talents) != 1 {
		return nil, bad
	}
	if m, _, _ := extractRawBlackboardMap(src.TraitCandidate); len(m) > 0 {
		return nil, bad
	}
	nums, _, _ := extractRawBlackboardMap(src.Talents[0].Raw)
	dur := nums["duration"]
	buffDur := nums["buff_duration"]
	resMul := nums["magic_resistance"]
	if dur <= 0 || buffDur <= 0 || resMul >= 0 || resMul < -1.0 {
		return nil, bad
	}
	return &gallusRuntime{
		WindowDur:   dur,
		BuffDur:     buffDur,
		ResMulDelta: resMul,
		DebuffUntil: make(map[int]float64),
	}, nil
}

func (gallusHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := gallusDecode(src); err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, gallusSourceKey, src)
}

func gallusGaps(src *PluginSourceSpec, name string, instance int) []mechanisms.Gap {
	gaps := pluginAuditGaps(src, name, instance, false, gallusClaim)
	if _, err := gallusDecode(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "gallus.invalid_source",
			CharID:   gallusCharID,
			Operator: name,
			Instance: instance,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (gallusHandler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, gallusSourceKey)
	return gallusGaps(src, out.Name, row.PlanIdx), true
}

func (gallusHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, gallusSourceKey)
	return gallusGaps(src, op.Name, instance)
}

func (h gallusHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (gallusHandler) OnDeploy(op *operator, _ *Spec, t float64, _ *Verdict) error {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, gallusSourceKey)
	rt, err := gallusDecode(src)
	if err != nil {
		return err
	}
	rt.ActiveUntil = t + rt.WindowDur
	setOperatorState(op, rt)
	return nil
}

func (gallusHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	setOperatorState(op, nil)
}

func (gallusHandler) EnemyResModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64) {
	rt, ok := getOperatorState[gallusRuntime](op)
	if !ok {
		return 0, 0
	}
	until, has := rt.DebuffUntil[enemyIndex]
	if !has {
		return 0, 0
	}
	if op.sim == nil || op.sim.time == nil || *op.sim.time < until-1e-9 {
		return rt.ResMulDelta, 0
	}
	return 0, 0
}

func (gallusHandler) PerformAttack(op *operator, _ []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[gallusRuntime](op)
	if !ok {
		return false
	}
	rng := op.targetRange()
	cands := make([]*enemy, 0, 8)
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.isSleeping() {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(rng, ec) {
			cands = append(cands, e)
		}
	}
	if len(cands) == 0 {
		return false
	}
	activeWindow := t <= rt.ActiveUntil+1e-9
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if activeWindow {
			ad := rt.DebuffUntil[a.index] > t+1e-9
			bd := rt.DebuffUntil[b.index] > t+1e-9
			if ad != bd {
				return !ad // prioritize enemies without this RES debuff
			}
		}
		if a.tauntLevel() != b.tauntLevel() {
			return a.tauntLevel() > b.tauntLevel()
		}
		return a.progress > b.progress
	})
	target := cands[0]
	if p := target.dodgeVs("MAGIC"); p > 0 && op.ensureProbRNG().chance(p) {
		return true
	}
	if activeWindow {
		rt.DebuffUntil[target.index] = t + rt.BuffDur
	}
	dmg := resolveDamage(power, "MAGIC", 1.0, target.def(), target.res(), 0)
	dealt := target.takeTyped(applyEnemyMagicFragile(target, "MAGIC", dmg), "MAGIC", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
	}
	if !target.alive() && !target.pendingReborn() && target.deathTime < 0 {
		target.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
		}
	}
	return true
}
