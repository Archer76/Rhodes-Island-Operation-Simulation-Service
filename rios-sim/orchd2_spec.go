package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	orchd2CharID    = "char_1048_orchd2"
	orchd2SourceKey = "orchd2_1048_source"
)

func init() {
	core.RegisterImplementedOperator(orchd2CharID, "焰狐龙梓兰")
	registerOperatorHandler(orchd2Handler{})
}

var orchd2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{"uniequip_002_orchd2": true},
	TraitKeys:      map[string]bool{},
	TalentKeys: map[string]bool{
		"atk":                            true,
		"atk_duration":                   true,
		"attack@atk_scale":               true,
		"attack@damage_scale":            true,
		"ignore_build_type_target":       true,
		"ignore_build_type_target_dir":   true,
		"ignore_build_type_target_range": true,
		"not_add_respawn_cost_cnt":       true,
		"power_attack_count":             true,
		"power_attack_scale":             true,
		"projectile":                     true,
		"respawn_time":                   true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale_1": true,
			"atk_scale_2": true,
			"stun":        true,
			"stun_prob":   true,
		},
		2: {
			"attack@atk_scale_end":    true,
			"attack@atk_scale_loop":   true,
			"attack@fly_duration":     true,
			"attack@fly_end_duration": true,
			"attack@fly_height":       true,
		},
		3: {
			"atk_scale":          true,
			"atk_scale_magic":    true,
			"dist_interval":      true,
			"force":              true,
			"knockback_duration": true,
			"max_dist":           true,
			"wait_duration":      true,
		},
	},
}

type Orchd2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	T1PowerCount int     // 50
	T1PowerScale float64 // 1.15 / 1.20

	T2WirebugAtkPct float64 // 0.15 (模组 Lv2-3: 0.20)
	T2WirebugDur    float64 // 30.0
	T2WirebugRange  string  // "x-1" (默认，曼哈顿距离 ≤ 2) / "x-2" (模组 Lv3，5×5 去四角)

	S1Scale1 float64 // 1.6
	S1Scale2 float64 // 2.0

	S2LoopScale float64 // 1.8
	S2EndScale  float64 // 3.0

	S3PhysScale  float64 // 3.6
	S3MagicScale float64 // 0.6
	S3WaitDur    float64 // 1.5
}

type Orchd2Runtime struct {
	Config           Orchd2Config
	FirstSkillUsed   bool
	PowerAttacksLeft int
	WirebugLeft      float64
	LastDeployCell   *[2]int

	S1PendingBurst bool
	S2VolleyIdx    int
	S2VolleyAccum  float64
	S2EndPending   bool
	S3ChargeLeft   float64
	S3ChargeActive bool
}

func parseOrchd2Config(src *PluginSourceSpec) (Orchd2Config, error) {
	if src == nil {
		return Orchd2Config{}, fmt.Errorf("orchd2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	cfg := Orchd2Config{
		Elite:          src.Elite,
		Potential:      src.Potential,
		Slot:           slot,
		SkillLevel:     src.SkillLevel,
		T1PowerCount:   50,
		T1PowerScale:   1.15,
		T2WirebugDur:   30.0,
		T2WirebugRange: "x-1",
		S1Scale1:       1.6,
		S1Scale2:       2.0,
		S2LoopScale:    1.8,
		S2EndScale:     3.0,
		S3PhysScale:    3.6,
		S3MagicScale:   0.6,
		S3WaitDur:      1.5,
	}
	for _, tal := range src.Talents {
		nums, strs, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["power_attack_count"]; ok && v > 0 {
			cfg.T1PowerCount = int(math.Round(v))
		}
		if v, ok := nums["power_attack_scale"]; ok && v > 0 {
			cfg.T1PowerScale = v
		}
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2WirebugAtkPct = v
		}
		if v, ok := nums["atk_duration"]; ok && v > 0 {
			cfg.T2WirebugDur = v
		}
		if s, ok := strs["ignore_build_type_target_range"]; ok && s != "" {
			cfg.T2WirebugRange = s
		}
	}
	for _, mt := range src.ModuleTalentOverrides {
		nums, strs, _ := extractRawBlackboardMap(mt)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2WirebugAtkPct = v
		}
		if v, ok := nums["atk_duration"]; ok && v > 0 {
			cfg.T2WirebugDur = v
		}
		if s, ok := strs["ignore_build_type_target_range"]; ok && s != "" {
			cfg.T2WirebugRange = s
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			if v, ok := nums["atk_scale_1"]; ok && v > 0 {
				cfg.S1Scale1 = v
			}
			if v, ok := nums["atk_scale_2"]; ok && v > 0 {
				cfg.S1Scale2 = v
			}
		case 2:
			if v, ok := nums["attack@atk_scale_loop"]; ok && v > 0 {
				cfg.S2LoopScale = v
			}
			if v, ok := nums["attack@atk_scale_end"]; ok && v > 0 {
				cfg.S2EndScale = v
			}
		case 3:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3PhysScale = v
			}
			if v, ok := nums["atk_scale_magic"]; ok && v > 0 {
				cfg.S3MagicScale = v
			}
			if v, ok := nums["wait_duration"]; ok && v > 0 {
				cfg.S3WaitDur = v
			}
		}
	}
	return cfg, nil
}

type orchd2Handler struct{}

func (orchd2Handler) CharID() string { return orchd2CharID }

func (orchd2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseOrchd2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, orchd2SourceKey, src)
}

func (orchd2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil {
		switch row.Skill {
		case 1:
			sk.Infinite = false
			sk.Duration = 0
			if sk.MaxCharge < 4 {
				sk.MaxCharge = 4
			}
		case 2:
			if sk.MaxCharge < 3 {
				sk.MaxCharge = 3
			}
		case 3:
			sk.Infinite = false
			sk.Duration = 0
			if sk.MaxCharge < 2 {
				sk.MaxCharge = 2
			}
		}
	}
	return nil
}

func (orchd2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, orchd2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, orchd2ClaimSpec), true
}

func (orchd2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, orchd2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, orchd2ClaimSpec)
}

func (orchd2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, orchd2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, orchd2ClaimSpec)
}

func (orchd2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, orchd2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("orchd2: missing %s", orchd2SourceKey)
	}
	cfg, err := parseOrchd2Config(src)
	if err != nil {
		return err
	}
	curCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	var prevCell *[2]int
	if old, ok := getOperatorState[Orchd2Runtime](op); ok && old.LastDeployCell != nil {
		prevCell = old.LastDeployCell
	}
	rt := &Orchd2Runtime{
		Config:         cfg,
		LastDeployCell: &curCell,
	}
	// T2「翔虫机动」：部署至上次部署位置周围（x-1: 曼哈顿距离 ≤ 2；模组 Lv3 x-2: |dx|≤2,|dy|≤2,|dx|+|dy|≤3）时，30s 攻击力 +15%/+20%
	if prevCell != nil {
		dx := int(math.Abs(float64(curCell[0] - prevCell[0])))
		dy := int(math.Abs(float64(curCell[1] - prevCell[1])))
		inWirebugRange := false
		if cfg.T2WirebugRange == "x-2" {
			inWirebugRange = dx <= 2 && dy <= 2 && dx+dy <= 3
		} else {
			inWirebugRange = dx+dy <= 2
		}
		if inWirebugRange {
			rt.WirebugLeft = cfg.T2WirebugDur
		}
	}
	setOperatorState(op, rt)
	return nil
}

func (orchd2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Orchd2Runtime](op)
	if !ok {
		return
	}
	// T1「强击瓶专家」：部署后首次开启技能时，接下来 50 次攻击攻击力提升至 115%/120%
	if !rt.FirstSkillUsed {
		rt.FirstSkillUsed = true
		rt.PowerAttacksLeft = rt.Config.T1PowerCount
	}
	switch rt.Config.Slot {
	case 1:
		rt.S1PendingBurst = true
	case 2:
		rt.S2VolleyIdx = 0
		rt.S2VolleyAccum = 0
		rt.S2EndPending = true
	case 3:
		rt.S3ChargeActive = true
		rt.S3ChargeLeft = rt.Config.S3WaitDur
	}
}

func (orchd2Handler) OnSkillDeactivate(op *operator) {}

func (orchd2Handler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || provider != target || !provider.alive() {
		return 0
	}
	rt, ok := getOperatorState[Orchd2Runtime](provider)
	if !ok || rt.WirebugLeft <= 0 {
		return 0
	}
	return rt.Config.T2WirebugAtkPct
}

func orchd2ConsumePowerBottle(rt *Orchd2Runtime) float64 {
	if rt.PowerAttacksLeft > 0 {
		rt.PowerAttacksLeft--
		return rt.Config.T1PowerScale
	}
	return 1.0
}

func orchd2DealDamage(op *operator, e *enemy, rawATK float64, scale float64, dmgType string, t float64, verdict *Verdict) {
	if e == nil || !e.alive() {
		return
	}
	dmg := resolveDamage(rawATK, dmgType, scale, e.def(), e.res(), 0)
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
}

func (orchd2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != orchd2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Orchd2Runtime](op)
		if !ok {
			continue
		}
		if rt.WirebugLeft > 0 {
			rt.WirebugLeft = math.Max(0, rt.WirebugLeft-dt)
		}

		// S1「刚射」瞬发：4 支 160% 箭矢；若还有充能则消耗 1 层再射 5 支 200% 箭矢
		if rt.S1PendingBurst {
			rt.S1PendingBurst = false
			rng := op.targetRange()
			var target *enemy
			bestProg := -1.0
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) && (target == nil || e.progress > bestProg) {
					target = e
					bestProg = e.progress
				}
			}
			if target != nil {
				curATK := op.atk()
				for i := 0; i < 4 && target.alive(); i++ {
					pm := orchd2ConsumePowerBottle(rt)
					orchd2DealDamage(op, target, curATK, rt.Config.S1Scale1*pm, "PHYSICAL", t, verdict)
				}
				if op.spec.Skill != nil && op.spec.Skill.SPCost > 0 && op.sp >= op.spec.Skill.SPCost && target.alive() {
					op.sp -= op.spec.Skill.SPCost
					for i := 0; i < 5 && target.alive(); i++ {
						pm := orchd2ConsumePowerBottle(rt)
						orchd2DealDamage(op, target, curATK, rt.Config.S1Scale2*pm, "PHYSICAL", t, verdict)
					}
				}
			}
		}

		// S2「飞翔瞪射」：4.2s 内分 3 轮射出 3、4、5 支 180% 物理箭矢，结束时落地 300% 范围物理伤害
		if op.skillActive && rt.Config.Slot == 2 {
			rt.S2VolleyAccum += dt
			arrows := [3]int{3, 4, 5}
			for rt.S2VolleyIdx < 3 && rt.S2VolleyAccum+1e-9 >= float64(rt.S2VolleyIdx+1)*1.0 {
				cnt := arrows[rt.S2VolleyIdx]
				rt.S2VolleyIdx++
				rng := op.targetRange()
				curATK := op.atk()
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
				for i := 0; i < cnt && len(inRange) > 0; i++ {
					e := inRange[i%len(inRange)]
					if !e.alive() {
						continue
					}
					pm := orchd2ConsumePowerBottle(rt)
					orchd2DealDamage(op, e, curATK, rt.Config.S2LoopScale*pm, "PHYSICAL", t, verdict)
				}
			}
		} else if rt.S2EndPending {
			// S2 降落终结技：对攻击范围内所有敌人造成 300% 物理伤害
			rt.S2EndPending = false
			rng := op.targetRange()
			curATK := op.atk()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					pm := orchd2ConsumePowerBottle(rt)
					orchd2DealDamage(op, e, curATK, rt.Config.S2EndScale*pm, "PHYSICAL", t, verdict)
				}
			}
		}

		// S3「龙之箭」：蓄力结束后射出全图直线贯穿箭矢（360% 物理 + 60% 法术）
		if rt.S3ChargeActive {
			rt.S3ChargeLeft -= dt
			if rt.S3ChargeLeft <= 1e-9 {
				rt.S3ChargeActive = false
				curATK := op.atk()
				oy := math.RoundToEven(op.cell[1])
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
						continue
					}
					if math.Abs(e.position[1]-oy) <= 1.0 {
						pm := orchd2ConsumePowerBottle(rt)
						orchd2DealDamage(op, e, curATK, rt.Config.S3PhysScale*pm, "PHYSICAL", t, verdict)
						orchd2DealDamage(op, e, curATK, rt.Config.S3MagicScale*pm, "MAGIC", t, verdict)
					}
				}
			}
		}
	}
}

// 普攻消费强击瓶 115%/120% 乘区；S2 飞行期间由 Tick 统一射出 3/4/5 轮箭矢。
func (orchd2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[Orchd2Runtime](op)
	if !ok {
		return false
	}
	if op.skillActive && rt.Config.Slot == 2 {
		return true
	}
	if rt.PowerAttacksLeft <= 0 {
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
		if inCells(rng, ec) && (target == nil || e.progress > bestProg) {
			target = e
			bestProg = e.progress
		}
	}
	if target == nil {
		return true
	}
	pm := orchd2ConsumePowerBottle(rt)
	orchd2DealDamage(op, target, op.atk(), pm, "PHYSICAL", t, verdict)
	return true
}
