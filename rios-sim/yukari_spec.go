package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	yukariCharID       = "char_4219_yukari"
	yukariSourceKey    = "yukari_source"
	yukariModuleID     = "uniequip_002_yukari"
	yukariS1ArrowCount = 3
)

type yukariHandler struct{}

func init() {
	core.RegisterImplementedOperator(yukariCharID, "岳羽由加莉")
	registerOperatorHandler(yukariHandler{})
}

func (yukariHandler) CharID() string { return yukariCharID }

var yukariClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{
		yukariModuleID: true,
	},
	TraitKeys: map[string]bool{
		"atk": true, // uniequip_002_yukari Lv1-3: 攻击范围内有干员处于技能持续期间时，自身攻击力 +8%
	},
	TalentKeys: map[string]bool{
		"atk":        true, // uniequip_002_yukari Lv1-3 hidden talentIndex -2 mirrors +8% ATK
		"heal_scale": true, // 天赋「治愈之风」: E1=0.5, E2=1.0, Mod2=1.1, Mod3=1.2
		"max_target": true, // 天赋「治愈之风」: E1=2, E2/Mod=3
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"multi_atk_scale": true, // S1「龙卷箭」三发箭矢单发法术倍率 (0.50~0.80)
			"final_atk_scale": true, // S1「龙卷箭」追加范围法术倍率 (2.00~4.00)
			"levitate":        true, // S1「龙卷箭」浮空时长 (1.5s)
		},
		2: {
			"max_target": true, // S2「明镜止水」触发型效果最大目标数 (3~4)
			"duration":   true, // S2「明镜止水」术法充盈持续时长 (15.0s)
			"damage_up":  true, // S2「明镜止水」术法充盈增伤比例 (0.10~0.30)
		},
	},
}

type yukariConfig struct {
	Elite       int
	Level       int
	Potential   int
	Slot        int
	SkillLevel  int
	ModuleID    string
	ModuleLevel int

	// 天赋「治愈之风」：技能结束后，治疗自身和攻击范围内最多 TalentMaxTarget 名干员
	TalentMaxTarget int
	TalentHealScale float64

	// 模组 uniequip_002_yukari（RAN-X）：攻击范围内有干员处于技能持续期间时，自身攻击力 +ModTraitAtkPct
	ModTraitAtkPct float64

	// S1「龙卷箭」：瞬发，三发法术箭矢 + 一次范围法术伤害并浮空
	S1MultiAtkScale float64
	S1FinalAtkScale float64
	S1Levitate      float64

	// S2「明镜止水」：瞬发，为范围内最多 S2MaxTarget 名我方干员（优先结城理、术师）施加触发型效果
	S2MaxTarget int
	S2Duration  float64
	S2DamageUp  float64
}

type yukariAllyTriggerState struct {
	HasTrigger      bool
	LastSPCharges   int
	LastSkillActive bool
	ArcaneLeft      float64
	ArcaneRatio     float64
}

type yukariRuntime struct {
	cfg                       yukariConfig
	hasActiveSkillAllyInRange bool
	pendingTalentHeal         bool
	s2Marks                   map[*operator]*yukariAllyTriggerState
}

func yukariDecode(s *PluginSourceSpec) (*yukariConfig, error) {
	invalid := fmt.Errorf("invalid Yukari skill, talent or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != yukariCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil {
		return nil, invalid
	}
	if s.OperatorSkill.ID != fmt.Sprintf("skchr_yukari_%d", s.Slot) || s.SkillID != s.OperatorSkill.ID {
		return nil, invalid
	}
	if s.ModuleID != "" {
		if s.ModuleID != yukariModuleID || s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 {
			return nil, invalid
		}
	} else if s.ModuleLevel != 0 {
		return nil, invalid
	}

	cfg := &yukariConfig{
		Elite:       s.Elite,
		Level:       s.Level,
		Potential:   s.Potential,
		Slot:        s.Slot,
		SkillLevel:  s.SkillLevel,
		ModuleID:    s.ModuleID,
		ModuleLevel: s.ModuleLevel,
	}

	// 基础天赋「治愈之风」
	for _, tal := range s.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["max_target"]; ok && v > 0 {
			cfg.TalentMaxTarget = int(math.RoundToEven(v))
		}
		if v, ok := nums["heal_scale"]; ok && v > 0 {
			cfg.TalentHealScale = v
		}
	}

	// 模组特性覆写（攻击范围内有干员处于技能持续期间时，自身攻击力 +8%）
	if len(s.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.ModTraitAtkPct = v
		}
	}

	// 模组天赋覆写（含 hidden talentIndex -2 的 atk 与 Lv2/Lv3 的治愈之风 heal_scale 升级）
	for _, mTal := range s.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mTal)
		if v, ok := nums["atk"]; ok && v > 0 && cfg.ModTraitAtkPct <= 0 {
			cfg.ModTraitAtkPct = v
		}
		if v, ok := nums["max_target"]; ok && v > 0 {
			cfg.TalentMaxTarget = int(math.RoundToEven(v))
		}
		if v, ok := nums["heal_scale"]; ok && v > 0 {
			cfg.TalentHealScale = v
		}
	}

	if s.Elite >= 1 && (cfg.TalentMaxTarget <= 0 || cfg.TalentHealScale <= 0) {
		return nil, invalid
	}
	if s.ModuleID != "" && cfg.ModTraitAtkPct <= 0 {
		return nil, invalid
	}

	skNums, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch s.Slot {
	case 1:
		cfg.S1MultiAtkScale = skNums["multi_atk_scale"]
		cfg.S1FinalAtkScale = skNums["final_atk_scale"]
		cfg.S1Levitate = skNums["levitate"]
		if cfg.S1MultiAtkScale <= 0 || cfg.S1FinalAtkScale <= 0 || cfg.S1Levitate <= 0 {
			return nil, invalid
		}
	case 2:
		cfg.S2MaxTarget = int(math.RoundToEven(skNums["max_target"]))
		cfg.S2Duration = skNums["duration"]
		cfg.S2DamageUp = skNums["damage_up"]
		if cfg.S2MaxTarget <= 0 || cfg.S2Duration <= 0 || cfg.S2DamageUp <= 0 {
			return nil, invalid
		}
	}

	return cfg, nil
}

func (yukariHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := yukariDecode(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, yukariSourceKey, src)
}

func (yukariHandler) AdjustBoundSkill(_ *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, _ *Profile) error {
	// S1「龙卷箭」与 S2「明镜止水」均为 dur=-1.0 的瞬发手动技能
	if sk != nil {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}

func yukariGaps(s *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, instance, skillActivates, yukariClaim)
	}
	if _, err := yukariDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "yukari.invalid_source",
			CharID:   yukariCharID,
			Operator: name,
			Instance: instance,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (yukariHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, yukariSourceKey)
	return yukariGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (yukariHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, yukariSourceKey)
	return yukariGaps(src, op.Name, instance, op.Skill != nil)
}

func (h yukariHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (yukariHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, yukariSourceKey)
	if err != nil {
		return err
	}
	cfg, err := yukariDecode(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &yukariRuntime{
		cfg:     *cfg,
		s2Marks: make(map[*operator]*yukariAllyTriggerState),
	})
	return nil
}

func yukariHasActiveSkillAllyInRange(op *operator, ops []*operator) bool {
	if op == nil || !op.alive() {
		return false
	}
	rng := op.targetRange()
	for _, u := range ops {
		if u == nil || !u.alive() || !u.skillActive {
			continue
		}
		if inCells(rng, cellOf(u.cell)) {
			return true
		}
	}
	return false
}

func (yukariHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[yukariRuntime](o)
	if !ok || rt.cfg.ModTraitAtkPct <= 0 {
		return cur
	}
	active := rt.hasActiveSkillAllyInRange
	if o.sim != nil && o.sim.ops != nil {
		active = yukariHasActiveSkillAllyInRange(o, *o.sim.ops)
		rt.hasActiveSkillAllyInRange = active
	}
	if active {
		return cur + o.spec.ATK*rt.cfg.ModTraitAtkPct
	}
	return cur
}

func yukariDealMagicHit(op *operator, target *enemy, scale float64, t float64, verdict *Verdict) float64 {
	if op == nil || target == nil || !target.alive() || scale <= 0 {
		return 0
	}
	dmg := resolveDamage(op.atk(), "MAGIC", scale, target.def(), target.res(), target.dodgeVs("MAGIC"))
	dmg += target.logosMagicFlat()
	dmg = applyEnemyMagicFragile(target, "MAGIC", dmg)
	dealt := target.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 {
		if verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() && !target.pendingReborn() && target.deathTime <= 0 {
			target.deathTime = t
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
		}
	}
	return dealt
}

func yukariAllyS2Priority(ally *operator) int {
	if ally == nil {
		return 3
	}
	if ally.spec.CharID == makotoCharID {
		return 0 // 优先选择结城理
	}
	if ally.spec.Profession == "CASTER" {
		return 1 // 其次选择术师干员
	}
	return 2
}

func yukariApplyS2TriggerMarks(op *operator, rt *yukariRuntime, ops []*operator) int {
	if op == nil || rt == nil || rt.cfg.S2MaxTarget <= 0 {
		return 0
	}
	rng := op.targetRange()
	type cand struct {
		ally *operator
		prio int
		ord  int
	}
	var cands []cand
	for idx, ally := range ops {
		if ally == nil || !ally.alive() || ally == op || ally.isSummon {
			continue
		}
		if !inCells(rng, cellOf(ally.cell)) {
			continue
		}
		if st, exists := rt.s2Marks[ally]; exists && st.HasTrigger {
			continue
		}
		cands = append(cands, cand{
			ally: ally,
			prio: yukariAllyS2Priority(ally),
			ord:  idx,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].prio != cands[j].prio {
			return cands[i].prio < cands[j].prio
		}
		if cands[i].ally.slot != cands[j].ally.slot {
			return cands[i].ally.slot < cands[j].ally.slot
		}
		return cands[i].ord < cands[j].ord
	})

	limit := rt.cfg.S2MaxTarget
	if len(cands) < limit {
		limit = len(cands)
	}
	for i := 0; i < limit; i++ {
		ally := cands[i].ally
		st, exists := rt.s2Marks[ally]
		if !exists {
			st = &yukariAllyTriggerState{}
			rt.s2Marks[ally] = st
		}
		st.HasTrigger = true
		st.LastSPCharges = ally.spCharges
		st.LastSkillActive = ally.skillActive
	}
	return limit
}

func yukariTriggerTalentHeal(op *operator, rt *yukariRuntime, ops []*operator, verdict *Verdict) {
	if op == nil || !op.alive() || rt == nil || rt.cfg.TalentHealScale <= 0 || rt.cfg.TalentMaxTarget <= 0 {
		return
	}
	healAmt := op.atk() * rt.cfg.TalentHealScale
	// 1. 治疗自身
	if op.acceptsFriendlyHealing() {
		op.healFromCharacter(op, healAmt, verdict)
	}
	// 2. 治疗攻击范围内最多 TalentMaxTarget 名其他干员（按生命比例升序优先）
	rng := op.targetRange()
	type cand struct {
		ally  *operator
		ratio float64
		ord   int
	}
	var cands []cand
	for idx, ally := range ops {
		if ally == nil || !ally.alive() || ally == op || !ally.acceptsFriendlyHealing() {
			continue
		}
		if !inCells(rng, cellOf(ally.cell)) {
			continue
		}
		maxHP := ally.maxHP()
		if maxHP <= 0 || ally.hp >= maxHP {
			continue
		}
		cands = append(cands, cand{
			ally:  ally,
			ratio: ally.hp / maxHP,
			ord:   idx,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].ratio != cands[j].ratio {
			return cands[i].ratio < cands[j].ratio
		}
		if cands[i].ally.slot != cands[j].ally.slot {
			return cands[i].ally.slot < cands[j].ally.slot
		}
		return cands[i].ord < cands[j].ord
	})
	limit := rt.cfg.TalentMaxTarget
	if len(cands) < limit {
		limit = len(cands)
	}
	for i := 0; i < limit; i++ {
		cands[i].ally.healFromCharacter(op, healAmt, verdict)
	}
}

func (yukariHandler) OnSkillActivate(op *operator, t float64, _ bool, verdict *Verdict) {
	rt, ok := getOperatorState[yukariRuntime](op)
	if !ok || !op.alive() {
		return
	}
	rt.pendingTalentHeal = true

	switch rt.cfg.Slot {
	case 1:
		var enemies []*enemy
		if op.sim != nil && op.sim.enemies != nil {
			enemies = *op.sim.enemies
		}
		if len(enemies) == 0 {
			return
		}
		// 1. 立即发射三发箭矢，每发造成 multi_atk_scale 法术伤害
		for i := 0; i < yukariS1ArrowCount; i++ {
			tgts := pickTargets(op, enemies, 1, t)
			if len(tgts) == 0 {
				break
			}
			yukariDealMagicHit(op, tgts[0], rt.cfg.S1MultiAtkScale, t, verdict)
		}
		// 2. 追加一次范围法术伤害（攻击范围内所有存活敌人）并浮空 levitate 秒
		rng := op.targetRange()
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
				continue
			}
			if !inCells(rng, cellOf(e.position)) {
				continue
			}
			yukariDealMagicHit(op, e, rt.cfg.S1FinalAtkScale, t, verdict)
			if e.alive() && !e.spec.IsFlying && rt.cfg.S1Levitate > 0 {
				dur := heavyDuration(rt.cfg.S1Levitate, e.spec.Weight, true, false)
				e.applyLevitate(dur)
			}
		}

	case 2:
		var ops []*operator
		if op.sim != nil && op.sim.ops != nil {
			ops = *op.sim.ops
		}
		if len(ops) == 0 {
			return
		}
		yukariApplyS2TriggerMarks(op, rt, ops)
	}
}

func (yukariHandler) OnSkillDeactivate(op *operator) {
	if op == nil || !op.alive() {
		return
	}
	rt, ok := getOperatorState[yukariRuntime](op)
	if !ok || !rt.pendingTalentHeal {
		return
	}
	rt.pendingTalentHeal = false
	var ops []*operator
	var verdict *Verdict
	if op.sim != nil {
		if op.sim.ops != nil {
			ops = *op.sim.ops
		}
		verdict = op.sim.verdict
	}
	yukariTriggerTalentHeal(op, rt, ops, verdict)
}

func (yukariHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	if rt, ok := getOperatorState[yukariRuntime](op); ok {
		// 撤退/阵亡时清除 pendingTalentHeal，防止离场触发治愈之风
		rt.pendingTalentHeal = false
		rt.hasActiveSkillAllyInRange = false
		for k := range rt.s2Marks {
			delete(rt.s2Marks, k)
		}
	}
	if op != nil && op.skillActive {
		deactivate(op)
	}
	setOperatorState(op, nil)
}

func (yukariHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, _ *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != yukariCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[yukariRuntime](op)
		if !ok {
			continue
		}

		// 1. 模组特性：检测攻击范围内是否存在处于技能持续期间的干员
		if rt.cfg.ModTraitAtkPct > 0 {
			rt.hasActiveSkillAllyInRange = yukariHasActiveSkillAllyInRange(op, ops)
		} else {
			rt.hasActiveSkillAllyInRange = false
		}

		// 2. 推进 S2 触发型效果监听与术法充盈计时
		for ally, st := range rt.s2Marks {
			if ally == nil || !ally.alive() {
				delete(rt.s2Marks, ally)
				continue
			}
			if st.HasTrigger {
				if ally.spCharges > st.LastSPCharges || (ally.skillActive && !st.LastSkillActive) {
					st.HasTrigger = false
					st.ArcaneLeft = math.Max(st.ArcaneLeft, rt.cfg.S2Duration)
					st.ArcaneRatio = math.Max(st.ArcaneRatio, rt.cfg.S2DamageUp)
				}
			}
			st.LastSPCharges = ally.spCharges
			st.LastSkillActive = ally.skillActive

			if st.ArcaneLeft > 0 {
				if st.ArcaneLeft <= dt+1e-9 {
					st.ArcaneLeft = 0
					st.ArcaneRatio = 0
				} else {
					st.ArcaneLeft -= dt
				}
			}
			if !st.HasTrigger && st.ArcaneLeft <= 0 {
				delete(rt.s2Marks, ally)
			}
		}
	}
}

// AllyATKPctFor 兑现 S2「明镜止水」的「术法充盈」：
// 持有术法充盈且当前造成法术伤害的友方干员（含结城理替身法伤），
// 换算精确等价的乘法比例使 resolveDamage(..., "MAGIC", ...) 恰好放大 (1 + ArcaneRatio)。
func (yukariHandler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || !provider.alive() || target == nil || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[yukariRuntime](provider)
	if !ok {
		return 0
	}
	st, exists := rt.s2Marks[target]
	if !exists || st.ArcaneLeft <= 0 || st.ArcaneRatio <= 0 {
		return 0
	}
	if target.damageType() != "MAGIC" && target.spec.CharID != makotoCharID {
		return 0
	}
	if target.spec.ATK <= 0 {
		return 0
	}
	base := target.spec.ATK
	if p := target.profile(); p != nil && p.ATK > 0 {
		base = p.ATK
	}
	return st.ArcaneRatio * (base / target.spec.ATK)
}
