package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	makotoCharID    = "char_4217_makoto"
	makotoSourceKey = "makoto_4217_source"
	makotoModuleID  = "uniequip_002_makoto"
)

func init() {
	core.RegisterImplementedOperator(makotoCharID, "结城理")
	registerOperatorHandler(makotoHandler{})
}

var makotoClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		makotoModuleID: true,
	},
	TraitKeys: map[string]bool{
		"duration": true,
		"max_hp":   true,
	},
	TalentKeys: map[string]bool{
		"atk":                          true,
		"atk_scale":                    true,
		"base_attack_time":             true,
		"final_damage_different_ratio": true,
		"max_hp_t1":                    true,
		"multi_attack_total_cnt":       true,
		"range_id":                     true,
		"sluggish":                     true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack@atk_scale":  true,
			"attack@heal_scale": true,
		},
		2: {
			"attack@atk_scale":      true,
			"attack@fear":           true,
			"attack@kill_atk_scale": true,
			"attack@kill_damage":    true,
			"attack@max_target":     true,
			"attack@prob":           true,
		},
		3: {
			"attack@atk_scale":       true,
			"attack@block_cnt":       true,
			"attack@heal_scale":      true,
			"attack@interval":        true,
			"attack@max_target":      true,
			"attack@max_target_heal": true,
			"attack@prob":            true,
			"talent@attack_speed":    true,
		},
	},
}

type MakotoConfig struct {
	Elite             int
	Potential         int
	Slot              int
	SkillLevel        int
	DollDuration      float64
	TraitDollMaxHPPct float64

	T1DollAtkPct      float64
	T1DollMaxHPPct    float64
	T1DollSluggishSec float64
	T1DollBaseAtkAdd  float64

	T2TotalAtkScale float64

	S1AtkScale  float64
	S1HealScale float64

	S2MaxTarget    int
	S2AtkScale     float64
	S2KillAtkScale float64
	S2FearSec      float64

	S3MaxTarget     int
	S3AtkScale      float64
	S3HealScale     float64
	S3HealInterval  float64
	S3MaxHealTarget int
	S3OrpheusBlock  int
	S3AspdBonus     float64
}

const (
	makotoFormSelf     = 0
	makotoFormThanatos = 1
	makotoFormOrpheus  = 2
)

type MakotoRuntime struct {
	Config           MakotoConfig
	Form             int
	DollLeft         float64
	PendingSluggish  bool
	OrpheusHealAccum float64
	TotalAttackCount int
}

func isSEESMember(charID string) bool {
	switch charID {
	case makotoCharID, "char_4218_aigis", "char_4219_yukari", "char_4220_kormr":
		return true
	}
	return false
}

func parseMakotoConfig(src *PluginSourceSpec) (MakotoConfig, error) {
	if src == nil {
		return MakotoConfig{}, fmt.Errorf("makoto: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := MakotoConfig{
		Elite:           src.Elite,
		Potential:       src.Potential,
		Slot:            slot,
		SkillLevel:      src.SkillLevel,
		DollDuration:    20.0,
		S2MaxTarget:     4,
		S3MaxTarget:     4,
		S3HealInterval:  1.0,
		S3MaxHealTarget: 4,
		S3OrpheusBlock:  2,
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["duration"]; ok && v > 0 {
			cfg.DollDuration = v
		}
		if v, ok := nums["max_hp"]; ok && v > 0 {
			cfg.TraitDollMaxHPPct = v
		}
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["duration"]; ok && v > 0 {
			cfg.DollDuration = v
		}
		if v, ok := nums["max_hp"]; ok && v > 0 {
			cfg.TraitDollMaxHPPct = v
		}
	}
	applyMakotoTalentBB := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T1DollAtkPct = v
		}
		if v, ok := nums["max_hp_t1"]; ok && v > 0 {
			cfg.T1DollMaxHPPct = v
		}
		if v, ok := nums["sluggish"]; ok && v > 0 {
			cfg.T1DollSluggishSec = v
		}
		if v, ok := nums["base_attack_time"]; ok && v != 0 {
			cfg.T1DollBaseAtkAdd = v
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.T2TotalAtkScale = v
		}
	}
	for _, tal := range src.Talents {
		applyMakotoTalentBB(tal.Raw)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyMakotoTalentBB(mTal)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			cfg.S1AtkScale = nums["attack@atk_scale"]
			cfg.S1HealScale = nums["attack@heal_scale"]
		case 2:
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S2MaxTarget = int(math.Round(v))
			}
			cfg.S2AtkScale = nums["attack@atk_scale"]
			cfg.S2KillAtkScale = nums["attack@kill_atk_scale"]
			cfg.S2FearSec = nums["attack@fear"]
		case 3:
			if v, ok := nums["attack@max_target"]; ok && v > 0 {
				cfg.S3MaxTarget = int(math.Round(v))
			}
			cfg.S3AtkScale = nums["attack@atk_scale"]
			cfg.S3HealScale = nums["attack@heal_scale"]
			if v, ok := nums["attack@interval"]; ok && v > 0 {
				cfg.S3HealInterval = v
			}
			if v, ok := nums["attack@max_target_heal"]; ok && v > 0 {
				cfg.S3MaxHealTarget = int(math.Round(v))
			}
			if v, ok := nums["attack@block_cnt"]; ok && v > 0 {
				cfg.S3OrpheusBlock = int(math.Round(v))
			}
			cfg.S3AspdBonus = nums["talent@attack_speed"]
		}
	}
	return cfg, nil
}

type makotoHandler struct{}

func (makotoHandler) CharID() string { return makotoCharID }

func (makotoHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseMakotoConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, makotoSourceKey, src)
}

func (makotoHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	if sk != nil {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}

func (makotoHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, makotoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, makotoClaimSpec), true
}

func (makotoHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, makotoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, makotoClaimSpec)
}

func (makotoHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, makotoSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, makotoClaimSpec)
}

func (makotoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, makotoSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("makoto: missing %s", makotoSourceKey)
	}
	cfg, err := parseMakotoConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &MakotoRuntime{
		Config: cfg,
		Form:   makotoFormSelf,
	})
	return nil
}

func makotoEnterDoll(op *operator, rt *MakotoRuntime) {
	switch rt.Config.Slot {
	case 1:
		rt.Form = makotoFormOrpheus
	case 2:
		rt.Form = makotoFormThanatos
	case 3:
		if rt.Form == makotoFormThanatos {
			// S3：塔纳托斯在场时再次开技或受致命伤，改为召唤俄耳甫斯（沿用剩余替身时长）
			rt.Form = makotoFormOrpheus
			rt.OrpheusHealAccum = 0
			op.hp = op.spec.MaxHP * (1.0 + rt.Config.T1DollMaxHPPct + rt.Config.TraitDollMaxHPPct)
			return
		}
		rt.Form = makotoFormThanatos
	default:
		rt.Form = makotoFormThanatos
	}
	rt.DollLeft = rt.Config.DollDuration
	rt.PendingSluggish = true
	rt.OrpheusHealAccum = 0
	op.hp = op.spec.MaxHP * (1.0 + rt.Config.T1DollMaxHPPct + rt.Config.TraitDollMaxHPPct)
}

// 主动技能（dur=0）：立即切换为 <替身> 状态作战（S3 塔纳托斯在场时切俄耳甫斯）。
func (makotoHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[MakotoRuntime](op)
	if !ok {
		return
	}
	makotoEnterDoll(op, rt)
}

func (makotoHandler) OnSkillDeactivate(op *operator) {}

// 傀儡师特性：受到致命伤时不撤退，切换成 <替身> 作战（S3 塔纳托斯受致命伤切俄耳甫斯）。
func (makotoHandler) OnPreFatalDamage(o *operator, amount float64, dmgType string, srcOp *operator, fromSkillSlot int) bool {
	if o == nil || o.spec.CharID != makotoCharID {
		return false
	}
	rt, ok := getOperatorState[MakotoRuntime](o)
	if !ok {
		return false
	}
	if rt.Form == makotoFormSelf {
		makotoEnterDoll(o, rt)
		return true
	}
	if rt.Config.Slot == 3 && rt.Form == makotoFormThanatos {
		makotoEnterDoll(o, rt)
		return true
	}
	return false
}

// 替身阻挡数为 0；S3 俄耳甫斯形态阻挡数 +2。
func (makotoHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || o.spec.CharID != makotoCharID {
		return cur
	}
	rt, ok := getOperatorState[MakotoRuntime](o)
	if !ok || rt.Form == makotoFormSelf {
		return cur
	}
	if rt.Config.Slot == 3 && rt.Form == makotoFormOrpheus {
		return rt.Config.S3OrpheusBlock
	}
	return 0
}

// T1 替身形态攻击力 +80%/85%。
func (makotoHandler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || provider != target || !provider.alive() {
		return 0
	}
	rt, ok := getOperatorState[MakotoRuntime](provider)
	if !ok || rt.Form == makotoFormSelf {
		return 0
	}
	return rt.Config.T1DollAtkPct
}

// 替身状态（含 S1/S2/S3）攻击范围扩为周围 3×3（x-1）。
func makotoDollRange(op *operator) [][2]int {
	cx := int(math.RoundToEven(op.cell[0]))
	cy := int(math.RoundToEven(op.cell[1]))
	out := make([][2]int, 0, 9)
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			out = append(out, [2]int{cx + dx, cy + dy})
		}
	}
	return out
}

func (makotoHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != makotoCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[MakotoRuntime](op)
		if !ok || rt.Form == makotoFormSelf {
			continue
		}
		// T1：切换替身时停顿周围 3×3 敌人 8 秒
		if rt.PendingSluggish {
			rt.PendingSluggish = false
			if rt.Config.T1DollSluggishSec > 0 {
				rng := makotoDollRange(op)
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
						continue
					}
					ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
					if inCells(rng, ec) {
						e.sluggishTimer = math.Max(e.sluggishTimer, rt.Config.T1DollSluggishSec)
					}
				}
			}
		}

		// S3 俄耳甫斯形态：每秒治疗范围内最多 4 名友方 35% 攻击力生命
		if rt.Config.Slot == 3 && rt.Form == makotoFormOrpheus && rt.Config.S3HealScale > 0 {
			rt.OrpheusHealAccum += dt
			if rt.OrpheusHealAccum+1e-9 >= rt.Config.S3HealInterval {
				rt.OrpheusHealAccum -= rt.Config.S3HealInterval
				rng := makotoDollRange(op)
				healAmt := op.atk() * rt.Config.S3HealScale
				var injured []*operator
				for _, ally := range ops {
					if ally == nil || !ally.alive() || ally.spec.MaxHP <= 0 || ally.hp >= ally.spec.MaxHP {
						continue
					}
					ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
					if inCells(rng, ac) {
						injured = append(injured, ally)
					}
				}
				for i := 0; i < len(injured); i++ {
					for j := i + 1; j < len(injured); j++ {
						if injured[j].hp/injured[j].spec.MaxHP < injured[i].hp/injured[i].spec.MaxHP {
							injured[i], injured[j] = injured[j], injured[i]
						}
					}
				}
				limit := rt.Config.S3MaxHealTarget
				if len(injured) < limit {
					limit = len(injured)
				}
				for i := 0; i < limit; i++ {
					injured[i].heal(healAmt)
				}
			}
		}

		// 替身持续时间递减；结束时回归本体并触发 T2「S.E.E.S.队长」总攻击！
		rt.DollLeft -= dt
		if rt.DollLeft <= 1e-9 {
			rt.Form = makotoFormSelf
			rt.DollLeft = 0
			op.hp = op.spec.MaxHP
			if rt.Config.T2TotalAtkScale > 0 {
				rt.TotalAttackCount++
				trueDmg := op.atk() * rt.Config.T2TotalAtkScale
				// 每个在场 S.E.E.S. 小队成员周围 3×3 内所有敌人各受一次真实伤害（可叠加）
				for _, member := range ops {
					if member == nil || !member.alive() || !isSEESMember(member.spec.CharID) {
						continue
					}
					mrng := makotoDollRange(member)
					for _, e := range enemies {
						if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
							continue
						}
						ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
						if !inCells(mrng, ec) {
							continue
						}
						dealt := e.takeTyped(trueDmg, "TRUE", op, false)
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
				}
			}
		}
	}
}

func (makotoHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[MakotoRuntime](op)
	if !ok || rt.Form == makotoFormSelf {
		return false
	}
	// S3 俄耳甫斯形态为纯治疗/阻挡支援形态，不进行普攻
	if rt.Config.Slot == 3 && rt.Form == makotoFormOrpheus {
		return true
	}

	rng := makotoDollRange(op)
	curATK := op.atk()

	// S1 俄耳甫斯：范围内有 <50% 血友方则改为治疗 60% 攻击力，否则 280% 法伤
	if rt.Config.Slot == 1 {
		var lowAlly *operator
		bestRatio := 0.5
		for _, ally := range ops {
			if ally == nil || !ally.alive() || ally.spec.MaxHP <= 0 {
				continue
			}
			ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
			if !inCells(rng, ac) {
				continue
			}
			r := ally.hp / ally.spec.MaxHP
			if r < bestRatio {
				bestRatio = r
				lowAlly = ally
			}
		}
		if lowAlly != nil {
			lowAlly.heal(curATK * rt.Config.S1HealScale)
			return true
		}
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
	for i := 0; i < len(inRange); i++ {
		for j := i + 1; j < len(inRange); j++ {
			if inRange[j].progress > inRange[i].progress {
				inRange[i], inRange[j] = inRange[j], inRange[i]
			}
		}
	}

	maxT := 1
	scale := rt.Config.S1AtkScale
	if rt.Config.Slot == 2 {
		maxT = rt.Config.S2MaxTarget
		scale = rt.Config.S2AtkScale
	} else if rt.Config.Slot == 3 {
		maxT = rt.Config.S3MaxTarget
		scale = rt.Config.S3AtkScale
	}
	if len(inRange) > maxT {
		inRange = inRange[:maxT]
	}

	for _, e := range inRange {
		var dmg float64
		dmgType := "MAGIC"
		if rt.Config.Slot == 3 {
			// S3 弱点伤害：取物理与法术中对目标更有效的一侧
			phys := resolveDamage(curATK, "PHYSICAL", scale, e.def(), e.res(), 0)
			arts := resolveDamage(curATK, "MAGIC", scale, e.def(), e.res(), 0)
			if phys >= arts {
				dmg = phys
				dmgType = "PHYSICAL"
			} else {
				dmg = arts
				dmgType = "MAGIC"
			}
		} else {
			dmg = resolveDamage(curATK, "MAGIC", scale, e.def(), e.res(), 0)
		}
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
	return true
}
