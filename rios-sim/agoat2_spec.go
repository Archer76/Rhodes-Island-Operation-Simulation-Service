package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	agoat2CharID    = "char_1016_agoat2"
	agoat2SourceKey = "agoat2_1016_source"
	agoat2ModuleXID = "uniequip_002_agoat2"
	agoat2ModuleYID = "uniequip_003_agoat2"
)

func init() {
	core.RegisterImplementedOperator(agoat2CharID, "纯烬艾雅法拉")
	registerOperatorHandler(agoat2Handler{})
}

var agoat2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		agoat2ModuleXID: true,
		agoat2ModuleYID: true,
	},
	TraitKeys: map[string]bool{
		"attack_speed":  true,
		"ep_heal_ratio": true,
	},
	TalentKeys: map[string]bool{
		"duration":             true,
		"ep_damage_resistance": true,
		"heal_scale":           true,
		"max_hp":               true,
		"max_stack_cnt":        true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"agoat2_s_1[aura].ep_heal_ratio": true,
			"atk":                            true,
		},
		2: {
			"agoat2_s_2[shield].atk_scale": true,
			"duration":                     true,
		},
		3: {
			"attack@heal_scale": true,
			"talent_scale":      true,
		},
	},
}

type Agoat2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool
	HasModuleY bool

	TraitEPHealRatio float64 // 0.5 (modX 0.6)
	ModYASPD         float64 // 8

	T1HealScale float64 // 0.10 (modY 0.13)
	T1Duration  float64 // 6.0 (modY 8.0)
	T1MaxStacks int     // 3

	T2MaxHPPct  float64 // 0.06 (P5+ 0.08, modX 0.08/0.10)
	T2EPDmgRes  float64 // 0.12 (modX 0.14) -> +12 / +14 in elementState.resist

	S1AtkPct      float64 // 0.4
	S1AuraEPRatio float64 // 0.08

	S2ShieldScale float64 // 9.0
	S2ShieldDur   float64 // 20.0

	S3HealScale   float64 // 0.6
	S3TalentScale float64 // 5.0
}

type agoat2HoTStack struct {
	rem  float64
	rate float64
}

type Agoat2Runtime struct {
	Config Agoat2Config

	// T1 HoT stacks per ally
	HoTs map[*operator][]agoat2HoTStack

	// T2 applied aura deltas per ally (reverted on leave range / exit)
	AppliedMaxHPDelta    map[*operator]float64
	AppliedEPResistDelta map[*operator]float64

	// S2 instant cast + EP shield
	NeedS2Cast    bool
	S2ShieldHP    float64
	S2ShieldTimer float64
	LastAllyEP    map[*operator][numElements + 1]float64
}

func parseAgoat2Config(src *PluginSourceSpec) (Agoat2Config, error) {
	if src == nil {
		return Agoat2Config{}, fmt.Errorf("agoat2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 1
	}
	modID := strings.TrimSpace(src.ModuleID)
	cfg := Agoat2Config{
		Elite:            src.Elite,
		Potential:        src.Potential,
		Slot:             slot,
		SkillLevel:       src.SkillLevel,
		HasModuleX:       modID == agoat2ModuleXID,
		HasModuleY:       modID == agoat2ModuleYID,
		TraitEPHealRatio: 0.5,
		T1HealScale:      0.10,
		T1Duration:       6.0,
		T1MaxStacks:      3,
		T2MaxHPPct:       0.06,
		T2EPDmgRes:       0.12,
		S1AtkPct:         0.4,
		S1AuraEPRatio:    0.08,
		S2ShieldScale:    9.0,
		S2ShieldDur:      20.0,
		S3HealScale:      0.6,
		S3TalentScale:    5.0,
	}
	applyTrait := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["ep_heal_ratio"]; ok && v > 0 {
			cfg.TraitEPHealRatio = v
		}
		if v, ok := nums["attack_speed"]; ok && v > 0 {
			cfg.ModYASPD = v
		}
	}
	if len(src.TraitCandidate) > 0 {
		applyTrait(src.TraitCandidate)
	}
	if len(src.ModuleTraitOverride) > 0 {
		applyTrait(src.ModuleTraitOverride)
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["heal_scale"]; ok && v > 0 {
			cfg.T1HealScale = v
		}
		if v, ok := nums["duration"]; ok && v > 0 {
			cfg.T1Duration = v
		}
		if v, ok := nums["max_stack_cnt"]; ok && v > 0 {
			cfg.T1MaxStacks = int(math.Round(v))
		}
		if v, ok := nums["max_hp"]; ok && v > 0 {
			cfg.T2MaxHPPct = v
		}
		if v, ok := nums["ep_damage_resistance"]; ok && v > 0 {
			cfg.T2EPDmgRes = v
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
		switch slot {
		case 1:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S1AtkPct = v
			}
			if v, ok := nums["agoat2_s_1[aura].ep_heal_ratio"]; ok && v > 0 {
				cfg.S1AuraEPRatio = v
			}
		case 2:
			if v, ok := nums["agoat2_s_2[shield].atk_scale"]; ok && v > 0 {
				cfg.S2ShieldScale = v
			}
			if v, ok := nums["duration"]; ok && v > 0 {
				cfg.S2ShieldDur = v
			}
		case 3:
			if v, ok := nums["attack@heal_scale"]; ok && v > 0 {
				cfg.S3HealScale = v
			}
			if v, ok := nums["talent_scale"]; ok && v > 0 {
				cfg.S3TalentScale = v
			}
		}
	}
	return cfg, nil
}

func recoverOperatorEP(ally *operator, amount float64) float64 {
	if ally == nil || !ally.alive() || amount <= 0 || ally.element == nil {
		return 0
	}
	el := ally.element
	if el.anyCooling() {
		return 0
	}
	recovered := 0.0
	for k := 1; k <= numElements; k++ {
		if el.ep[k] < el.max {
			before := el.ep[k]
			el.ep[k] = math.Min(el.max, el.ep[k]+amount)
			if d := el.ep[k] - before; d > recovered {
				recovered = d
			}
		}
	}
	return recovered
}

func operatorMissingEP(ally *operator) float64 {
	if ally == nil || ally.element == nil || ally.element.anyCooling() {
		return 0
	}
	el := ally.element
	maxMissing := 0.0
	for k := 1; k <= numElements; k++ {
		if m := el.max - el.ep[k]; m > maxMissing {
			maxMissing = m
		}
	}
	return maxMissing
}

type agoat2Handler struct{}

func (agoat2Handler) CharID() string { return agoat2CharID }

func (agoat2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseAgoat2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, agoat2SourceKey, src)
}

func (agoat2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, agoat2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseAgoat2Config(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if sk != nil {
			sk.Infinite = true
			sk.Duration = -1
		}
	case 2:
		if sk != nil {
			sk.Infinite = false
			sk.Duration = 0
		}
	}
	return nil
}

func (agoat2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, agoat2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, agoat2ClaimSpec), true
}

func (agoat2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, agoat2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, agoat2ClaimSpec)
}

func (agoat2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, agoat2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, agoat2ClaimSpec)
}

func (agoat2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, agoat2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("agoat2: missing %s", agoat2SourceKey)
	}
	cfg, err := parseAgoat2Config(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &Agoat2Runtime{
		Config:               cfg,
		HoTs:                 map[*operator][]agoat2HoTStack{},
		AppliedMaxHPDelta:    map[*operator]float64{},
		AppliedEPResistDelta: map[*operator]float64{},
		LastAllyEP:           map[*operator][numElements + 1]float64{},
	})
	return nil
}

func (agoat2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Agoat2Runtime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.NeedS2Cast = true
	}
}

func (agoat2Handler) OnSkillDeactivate(op *operator) {}

func (agoat2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Agoat2Runtime](op)
	if !ok {
		return
	}
	for ally, delta := range rt.AppliedMaxHPDelta {
		if ally != nil {
			ally.ulpiaAuraMaxHP -= delta
			ally.hp = math.Min(ally.hp, ally.maxHP())
		}
	}
	for ally, delta := range rt.AppliedEPResistDelta {
		if ally != nil && ally.element != nil {
			ally.element.resist -= delta
		}
	}
	rt.AppliedMaxHPDelta = map[*operator]float64{}
	rt.AppliedEPResistDelta = map[*operator]float64{}
	rt.HoTs = map[*operator][]agoat2HoTStack{}
	rt.S2ShieldHP = 0
	rt.S2ShieldTimer = 0
}

func (agoat2Handler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Agoat2Runtime](o)
	if !ok || rt.Config.ModYASPD <= 0 {
		return cur
	}
	return cur * 100.0 / math.Max(aspdMin, 100.0+rt.Config.ModYASPD)
}

func (rt *Agoat2Runtime) applyT1HoT(ally *operator, curATK float64) {
	if ally == nil || !ally.alive() || rt.Config.T1HealScale <= 0 || rt.Config.T1Duration <= 0 {
		return
	}
	rate := curATK * rt.Config.T1HealScale
	stacks := rt.HoTs[ally]
	maxS := rt.Config.T1MaxStacks
	if maxS <= 0 {
		maxS = 3
	}
	if len(stacks) < maxS {
		stacks = append(stacks, agoat2HoTStack{rem: rt.Config.T1Duration, rate: rate})
	} else {
		minIdx := 0
		for i := 1; i < len(stacks); i++ {
			if stacks[i].rem < stacks[minIdx].rem {
				minIdx = i
			}
		}
		stacks[minIdx] = agoat2HoTStack{rem: rt.Config.T1Duration, rate: rate}
	}
	rt.HoTs[ally] = stacks
}

func agoat2AllyInRange(op *operator, rt *Agoat2Runtime, ally *operator) bool {
	if op == nil || ally == nil || !ally.alive() {
		return false
	}
	if op.skillActive && rt.Config.Slot == 3 {
		return true // S3 全场范围
	}
	ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
	return inCells(op.targetRange(), ac)
}

func agoat2HealScore(ally *operator) (needsHeal bool, score float64) {
	if ally == nil || !ally.alive() {
		return false, 2.0
	}
	mhp := ally.maxHP()
	hpRatio := 1.0
	if mhp > 0 {
		hpRatio = ally.hp / mhp
	}
	epRatio := 1.0
	if ally.element != nil && !ally.element.anyCooling() && ally.element.max > 0 {
		miss := operatorMissingEP(ally)
		if miss > 0 {
			epRatio = 1.0 - miss/ally.element.max
		}
	}
	if hpRatio >= 1.0-1e-9 && epRatio >= 1.0-1e-9 {
		return false, 2.0
	}
	return true, math.Min(hpRatio, epRatio)
}

func (agoat2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[Agoat2Runtime](op)
	if !ok {
		return false
	}
	curATK := op.atk()
	epRatio := rt.Config.TraitEPHealRatio

	// 收集范围内（S3 为全场）友方干员
	var injured []*operator
	var allInRange []*operator
	for _, ally := range ops {
		if !agoat2AllyInRange(op, rt, ally) {
			continue
		}
		if fh, hasFH := operatorHandlerFor(ally.spec.CharID).(FriendlyHealFilter); hasFH && !fh.AcceptsFriendlyHealing(ally) {
			continue
		}
		if ally.unhealable {
			continue
		}
		allInRange = append(allInRange, ally)
		if need, _ := agoat2HealScore(ally); need {
			injured = append(injured, ally)
		}
	}

	// 按最低血量/元素条比例排序
	sortByScore := func(list []*operator) {
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				_, si := agoat2HealScore(list[i])
				_, sj := agoat2HealScore(list[j])
				if sj < si {
					list[i], list[j] = list[j], list[i]
				}
			}
		}
	}

	// S3「火山狂想」：全场 5 连发，每发 60% ATK HP & EP 治疗，优先不同友方
	if op.skillActive && rt.Config.Slot == 3 {
		pool := injured
		if len(pool) == 0 {
			return true
		}
		sortByScore(pool)
		hits := 5
		healAmt := curATK * rt.Config.S3HealScale
		epAmt := healAmt * epRatio
		for h := 0; h < hits; h++ {
			target := pool[h%len(pool)]
			target.heal(healAmt)
			recoverOperatorEP(target, epAmt)
			rt.applyT1HoT(target, curATK)
		}
		return true
	}

	if len(injured) == 0 {
		return true
	}
	sortByScore(injured)
	maxT := 1
	if op.skillActive && rt.Config.Slot == 1 {
		maxT = 2 // S1 额外治疗 1 名友方
	}
	if len(injured) > maxT {
		injured = injured[:maxT]
	}
	for _, target := range injured {
		target.heal(curATK)
		recoverOperatorEP(target, curATK*epRatio)
		rt.applyT1HoT(target, curATK)
	}
	spOnAttack(op)
	return true
}

func (agoat2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != agoat2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Agoat2Runtime](op)
		if !ok {
			continue
		}
		curATK := op.atk()

		// T2「火山灰疗愈」：范围内友方生命上限提升 + 元素损伤抵抗提升（S3 期间 5 倍）
		if rt.Config.Elite >= 2 {
			mult := 1.0
			if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3TalentScale > 0 {
				mult = rt.Config.S3TalentScale
			}
			inRange := map[*operator]bool{}
			for _, ally := range ops {
				if !agoat2AllyInRange(op, rt, ally) {
					continue
				}
				inRange[ally] = true
				wantHP := ally.spec.MaxHP * rt.Config.T2MaxHPPct * mult
				prevHP := rt.AppliedMaxHPDelta[ally]
				if math.Abs(wantHP-prevHP) > 1e-6 {
					diff := wantHP - prevHP
					ally.ulpiaAuraMaxHP += diff
					if diff > 0 {
						ally.hp = math.Min(ally.maxHP(), ally.hp+diff)
					} else {
						ally.hp = math.Min(ally.hp, ally.maxHP())
					}
					rt.AppliedMaxHPDelta[ally] = wantHP
				}
				wantRes := rt.Config.T2EPDmgRes * 100.0 * mult
				prevRes := rt.AppliedEPResistDelta[ally]
				if math.Abs(wantRes-prevRes) > 1e-6 {
					el := ally.ensureElement()
					el.resist += wantRes - prevRes
					rt.AppliedEPResistDelta[ally] = wantRes
				}
			}
			for ally, prevHP := range rt.AppliedMaxHPDelta {
				if !inRange[ally] {
					if ally != nil {
						ally.ulpiaAuraMaxHP -= prevHP
						ally.hp = math.Min(ally.hp, ally.maxHP())
					}
					delete(rt.AppliedMaxHPDelta, ally)
				}
			}
			for ally, prevRes := range rt.AppliedEPResistDelta {
				if !inRange[ally] {
					if ally != nil && ally.element != nil {
						ally.element.resist -= prevRes
					}
					delete(rt.AppliedEPResistDelta, ally)
				}
			}
		}

		// S1「无垠回荡」：攻击范围内友方每秒回复 8% ATK 元素损伤
		if op.skillActive && rt.Config.Slot == 1 && rt.Config.S1AuraEPRatio > 0 {
			epTick := curATK * rt.Config.S1AuraEPRatio * dt
			for _, ally := range ops {
				if agoat2AllyInRange(op, rt, ally) {
					recoverOperatorEP(ally, epTick)
				}
			}
		}

		// S2「云霭庇护」：瞬发全范围治疗 + 20s 吸收 900% ATK 元素损伤护盾
		if rt.NeedS2Cast {
			rt.NeedS2Cast = false
			for _, ally := range ops {
				if !agoat2AllyInRange(op, rt, ally) {
					continue
				}
				ally.heal(curATK)
				recoverOperatorEP(ally, curATK*rt.Config.TraitEPHealRatio)
				rt.applyT1HoT(ally, curATK)
				if ally.element != nil {
					rt.LastAllyEP[ally] = ally.element.ep
				}
			}
			rt.S2ShieldHP = curATK * rt.Config.S2ShieldScale
			rt.S2ShieldTimer = rt.Config.S2ShieldDur
		}

		// S2 元素损伤护盾吸收推进
		if rt.S2ShieldTimer > 0 && rt.S2ShieldHP > 0 {
			rt.S2ShieldTimer -= dt
			if rt.S2ShieldTimer <= 0 {
				rt.S2ShieldTimer = 0
				rt.S2ShieldHP = 0
			} else {
				for _, ally := range ops {
					if !agoat2AllyInRange(op, rt, ally) || ally.element == nil {
						continue
					}
					el := ally.element
					prev, hasPrev := rt.LastAllyEP[ally]
					if hasPrev && !el.anyCooling() {
						for k := 1; k <= numElements; k++ {
							if el.ep[k] < prev[k] && rt.S2ShieldHP > 0 {
								loss := prev[k] - el.ep[k]
								absorb := math.Min(loss, rt.S2ShieldHP)
								el.ep[k] = math.Min(el.max, el.ep[k]+absorb)
								rt.S2ShieldHP -= absorb
							}
						}
					}
					rt.LastAllyEP[ally] = el.ep
				}
			}
		}

		// T1「氤氲」HoT 推进（每秒回复 10%/13% ATK 生命和元素损伤，最多叠 3 层）
		for ally, stacks := range rt.HoTs {
			if ally == nil || !ally.alive() {
				delete(rt.HoTs, ally)
				continue
			}
			totalAmt := 0.0
			kept := stacks[:0]
			for _, s := range stacks {
				step := math.Min(dt, s.rem)
				totalAmt += s.rate * step
				s.rem -= step
				if s.rem > 1e-9 {
					kept = append(kept, s)
				}
			}
			if totalAmt > 0 {
				ally.heal(totalAmt)
				recoverOperatorEP(ally, totalAmt)
			}
			if len(kept) == 0 {
				delete(rt.HoTs, ally)
			} else {
				rt.HoTs[ally] = kept
			}
		}
	}
}
