package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	pedroCharID    = "char_4234_pedro"
	pedroSourceKey = "pedro_source"
)

type pedroHandler struct{}

func init() {
	core.RegisterImplementedOperator(pedroCharID, "佩德洛")
	registerOperatorHandler(pedroHandler{})
}

func (pedroHandler) CharID() string { return pedroCharID }

var pedroClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"atk": true, // 天赋「掩护战术」: E1=0.05(P5:0.07), E2=0.10(P5:0.12)
		"cnt": true, // 天赋「掩护战术」: 攻击范围内至少有 2 名其他干员
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale":        true, // S1「标记射击」: 下次攻击倍率 (1.05~1.35)
			"debuff_atk_scale": true, // S1「标记射击」: 触发型效果额外法术伤害倍率 (1.35~2.20)
			"max_target":       true, // S1「标记射击」: 同时攻击目标数 (2)
		},
		2: {
			"atk_scale":   true, // S2「交替撤离」: 生命值低于阈值时立刻治疗倍率 (1.20~2.10)
			"duration":    true, // S2「交替撤离」: 不容易受到攻击持续时长 (8.0s)
			"hp_ratio":    true, // S2「交替撤离」: 生命值低于 50% 触发 (0.50)
			"max_target":  true, // S2「交替撤离」: 范围内目标数 (3)
			"taunt_level": true, // S2「交替撤离」: 嘲讽等级变化 (-1.0)
		},
	},
}

type pedroConfig struct {
	Elite       int
	Level       int
	Potential   int
	Slot        int
	SkillLevel  int
	ModuleID    string
	ModuleLevel int

	// 天赋「掩护战术」：攻击范围内至少有 TalentCnt 名其他干员时，自身攻击力 +TalentAtkPct
	TalentCnt    int
	TalentAtkPct float64

	// S1「标记射击」：下次攻击倍率 S1AtkScale，同时攻击 S1MaxTarget 个目标并施加触发型效果
	// （受到法术伤害时额外受到 S1DebuffAtkScale 攻击力的法术伤害）
	S1MaxTarget      int
	S1AtkScale       float64
	S1DebuffAtkScale float64

	// S2「交替撤离」：对范围内 S2MaxTarget 名干员施加触发型效果（可充能 2 次）
	// （生命值低于 S2HPRatio 时，立刻治疗 S2AtkScale 攻击力且 S2Duration 秒内嘲讽 S2TauntLevel）
	S2MaxTarget  int
	S2HPRatio    float64
	S2AtkScale   float64
	S2Duration   float64
	S2TauntLevel float64
}

type pedroAllyS2State struct {
	HasTrigger bool
	TauntLeft  float64
	TauntDelta float64
}

type pedroRuntime struct {
	cfg          pedroConfig
	talentActive bool
	s1Armed      bool
	inS1Trigger  bool
	s1Marks      map[*enemy]bool
	s2Marks      map[*operator]*pedroAllyS2State
}

func pedroDecode(s *PluginSourceSpec) (*pedroConfig, error) {
	invalid := fmt.Errorf("invalid Pedro skill, talent or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != pedroCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil {
		return nil, invalid
	}
	if s.OperatorSkill.ID != fmt.Sprintf("skchr_pedro_%d", s.Slot) || s.SkillID != s.OperatorSkill.ID {
		return nil, invalid
	}
	if s.ModuleID != "" || s.ModuleLevel != 0 {
		return nil, invalid
	}

	cfg := &pedroConfig{
		Elite:       s.Elite,
		Level:       s.Level,
		Potential:   s.Potential,
		Slot:        s.Slot,
		SkillLevel:  s.SkillLevel,
		ModuleID:    s.ModuleID,
		ModuleLevel: s.ModuleLevel,
	}

	// 基础天赋「掩护战术」
	for _, tal := range s.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["cnt"]; ok && v > 0 {
			cfg.TalentCnt = int(math.RoundToEven(v))
		}
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.TalentAtkPct = v
		}
	}
	if s.Elite >= 1 && (cfg.TalentCnt <= 0 || cfg.TalentAtkPct <= 0) {
		return nil, invalid
	}

	skNums, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch s.Slot {
	case 1:
		cfg.S1MaxTarget = int(math.RoundToEven(skNums["max_target"]))
		cfg.S1AtkScale = skNums["atk_scale"]
		cfg.S1DebuffAtkScale = skNums["debuff_atk_scale"]
		if cfg.S1MaxTarget <= 0 || cfg.S1AtkScale <= 0 || cfg.S1DebuffAtkScale <= 0 {
			return nil, invalid
		}
	case 2:
		cfg.S2MaxTarget = int(math.RoundToEven(skNums["max_target"]))
		cfg.S2HPRatio = skNums["hp_ratio"]
		cfg.S2AtkScale = skNums["atk_scale"]
		cfg.S2Duration = skNums["duration"]
		cfg.S2TauntLevel = skNums["taunt_level"]
		if cfg.S2MaxTarget <= 0 || cfg.S2HPRatio <= 0 || cfg.S2AtkScale <= 0 || cfg.S2Duration <= 0 || cfg.S2TauntLevel >= 0 {
			return nil, invalid
		}
	}

	return cfg, nil
}

func (pedroHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := pedroDecode(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, pedroSourceKey, src)
}

func (pedroHandler) AdjustBoundSkill(_ *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, _ *Profile) error {
	// S1「标记射击」与 S2「交替撤离」均为 dur=-1.0 的瞬发技能
	if sk != nil {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}

func pedroGaps(s *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, instance, skillActivates, pedroClaim)
	}
	if _, err := pedroDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "pedro.invalid_source",
			CharID:   pedroCharID,
			Operator: name,
			Instance: instance,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (pedroHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, pedroSourceKey)
	return pedroGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (pedroHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, pedroSourceKey)
	return pedroGaps(src, op.Name, instance, op.Skill != nil)
}

func (h pedroHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (pedroHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, pedroSourceKey)
	if err != nil {
		return err
	}
	cfg, err := pedroDecode(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &pedroRuntime{
		cfg:     *cfg,
		s1Marks: make(map[*enemy]bool),
		s2Marks: make(map[*operator]*pedroAllyS2State),
	})
	return nil
}

func pedroHasEnoughOtherAlliesInRange(op *operator, ops []*operator, minCnt int) bool {
	if op == nil || !op.alive() || minCnt <= 0 {
		return false
	}
	rng := op.targetRange()
	count := 0
	for _, u := range ops {
		if u == nil || !u.alive() || u == op || u.isSummon {
			continue
		}
		if inCells(rng, cellOf(u.cell)) {
			count++
			if count >= minCnt {
				return true
			}
		}
	}
	return false
}

func (pedroHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[pedroRuntime](o)
	if !ok || rt.cfg.TalentAtkPct <= 0 || rt.cfg.TalentCnt <= 0 {
		return cur
	}
	active := rt.talentActive
	if o.sim != nil && o.sim.ops != nil {
		active = pedroHasEnoughOtherAlliesInRange(o, *o.sim.ops, rt.cfg.TalentCnt)
		rt.talentActive = active
	}
	if active {
		return cur + o.spec.ATK*rt.cfg.TalentAtkPct
	}
	return cur
}

func pedroRecordKill(e *enemy, t float64, verdict *Verdict) {
	if e != nil && !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

func pedroPickS1Targets(op *operator, rt *pedroRuntime, enemies []*enemy) []*enemy {
	if op == nil || rt == nil || rt.cfg.S1MaxTarget <= 0 {
		return nil
	}
	rng := op.targetRange()
	var cands []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		if !enemySelectableByOperator(e, selAbility) {
			continue
		}
		if e.isSleeping() {
			continue
		}
		if !inCells(rng, cellOf(e.position)) {
			continue
		}
		cands = append(cands, e)
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		am, bm := rt.s1Marks[a], rt.s1Marks[b]
		if am != bm {
			return !am // 优先选择未持有该触发型效果的目标
		}
		at, bt := a.tauntLevel(), b.tauntLevel()
		if at != bt {
			return at > bt
		}
		if a.progress != b.progress {
			return a.progress > b.progress
		}
		return a.index < b.index
	})
	limit := rt.cfg.S1MaxTarget
	if len(cands) < limit {
		limit = len(cands)
	}
	return cands[:limit]
}

// PerformAttack 实现 S1「标记射击」的强击出手：
// 下次攻击的攻击力提升至 S1AtkScale，同时攻击 S1MaxTarget 个目标（优先未持有标记的目标），
// 并为命中目标施加触发型效果（不叠加）：受到法术伤害时额外受到 S1DebuffAtkScale 法术伤害。
func (pedroHandler) PerformAttack(op *operator, _ []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[pedroRuntime](op)
	if !ok || rt.cfg.Slot != 1 || !rt.s1Armed {
		return false
	}
	targets := pedroPickS1Targets(op, rt, enemies)
	if len(targets) == 0 {
		return false
	}
	rt.s1Armed = false
	dmgType := op.damageType()
	for _, target := range targets {
		dmg := resolveDamage(power, dmgType, rt.cfg.S1AtkScale, target.def(), target.res(), target.dodgeVs(dmgType))
		if dmgType == "MAGIC" {
			dmg += target.logosMagicFlat()
			dmg = applyEnemyMagicFragile(target, dmgType, dmg)
		}
		dealt := target.takeTyped(dmg, dmgType, op, false)
		if dealt > 0 {
			if verdict != nil {
				verdict.DamageDealt += dealt
			}
			pedroRecordKill(target, t, verdict)
		}
		if target.alive() {
			rt.s1Marks[target] = true
		}
	}
	return true
}

// OnEnemyDamaged 兑现 S1「标记射击」的触发型效果：
// 持有标记的敌人受到任意来源的法术伤害（dealt > 0）时，消耗标记并额外受到相当于佩德洛 S1DebuffAtkScale 攻击力的法术伤害。
func (pedroHandler) OnEnemyDamaged(listener *operator, e *enemy, dealt float64, dmgType string, _ *operator, t float64, verdict *Verdict) {
	if listener == nil || !listener.alive() || e == nil || dealt <= 0 || canonicalDamageType(dmgType) != "MAGIC" {
		return
	}
	rt, ok := getOperatorState[pedroRuntime](listener)
	if !ok || rt.cfg.Slot != 1 || rt.cfg.S1DebuffAtkScale <= 0 || rt.inS1Trigger {
		return
	}
	if !rt.s1Marks[e] {
		return
	}
	delete(rt.s1Marks, e)
	if !e.alive() {
		return
	}
	rt.inS1Trigger = true
	defer func() { rt.inS1Trigger = false }()

	dmg := resolveDamage(listener.atk(), "MAGIC", rt.cfg.S1DebuffAtkScale, e.def(), e.res(), e.dodgeVs("MAGIC"))
	dmg += e.logosMagicFlat()
	dmg = applyEnemyMagicFragile(e, "MAGIC", dmg)
	extraDealt := e.takeTyped(dmg, "MAGIC", listener, false)
	if extraDealt > 0 {
		if verdict != nil {
			verdict.DamageDealt += extraDealt
		}
		pedroRecordKill(e, t, verdict)
	}
}

func pedroApplyS2TriggerMarks(op *operator, rt *pedroRuntime, ops []*operator) int {
	if op == nil || rt == nil || rt.cfg.S2MaxTarget <= 0 {
		return 0
	}
	rng := op.targetRange()
	type cand struct {
		ally *operator
		ord  int
	}
	var cands []cand
	for idx, ally := range ops {
		if ally == nil || !ally.alive() || ally.isSummon {
			continue
		}
		if !inCells(rng, cellOf(ally.cell)) {
			continue
		}
		// 不叠加，优先选择未持有该效果的目标
		if st, exists := rt.s2Marks[ally]; exists && st.HasTrigger {
			continue
		}
		cands = append(cands, cand{ally: ally, ord: idx})
	}
	sort.SliceStable(cands, func(i, j int) bool {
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
			st = &pedroAllyS2State{}
			rt.s2Marks[ally] = st
		}
		st.HasTrigger = true
	}
	return limit
}

func pedroCheckS2Triggers(op *operator, rt *pedroRuntime, verdict *Verdict) {
	if op == nil || !op.alive() || rt == nil || rt.cfg.Slot != 2 {
		return
	}
	for ally, st := range rt.s2Marks {
		if ally == nil || !ally.alive() {
			delete(rt.s2Marks, ally)
			continue
		}
		if !st.HasTrigger {
			continue
		}
		maxHP := ally.maxHP()
		if maxHP > 0 && ally.hp/maxHP < rt.cfg.S2HPRatio {
			st.HasTrigger = false
			healAmt := op.atk() * rt.cfg.S2AtkScale
			if ally.acceptsFriendlyHealing() && healAmt > 0 {
				ally.healFromCharacter(op, healAmt, verdict)
			}
			st.TauntLeft = math.Max(st.TauntLeft, rt.cfg.S2Duration)
			st.TauntDelta = rt.cfg.S2TauntLevel
		}
	}
}

func (pedroHandler) OnSkillActivate(op *operator, _ float64, _ bool, verdict *Verdict) {
	rt, ok := getOperatorState[pedroRuntime](op)
	if !ok || !op.alive() {
		return
	}
	switch rt.cfg.Slot {
	case 1:
		rt.s1Armed = true
	case 2:
		var ops []*operator
		if op.sim != nil && op.sim.ops != nil {
			ops = *op.sim.ops
		}
		if len(ops) == 0 {
			return
		}
		pedroApplyS2TriggerMarks(op, rt, ops)
		pedroCheckS2Triggers(op, rt, verdict)
	}
}

func (pedroHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	if rt, ok := getOperatorState[pedroRuntime](op); ok {
		rt.talentActive = false
		rt.s1Armed = false
		rt.inS1Trigger = false
		for e := range rt.s1Marks {
			delete(rt.s1Marks, e)
		}
		for a := range rt.s2Marks {
			delete(rt.s2Marks, a)
		}
	}
	if op != nil && op.skillActive {
		deactivate(op)
	}
	setOperatorState(op, nil)
}

func (pedroHandler) Tick(ops []*operator, _ []*enemy, dt, _ float64, _ *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != pedroCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[pedroRuntime](op)
		if !ok {
			continue
		}

		// 1. 天赋「掩护战术」：检测攻击范围内是否存在至少 TalentCnt 名其他干员
		if rt.cfg.TalentAtkPct > 0 && rt.cfg.TalentCnt > 0 {
			rt.talentActive = pedroHasEnoughOtherAlliesInRange(op, ops, rt.cfg.TalentCnt)
		} else {
			rt.talentActive = false
		}

		// 2. 清理已阵亡/漏怪的 S1 标记
		for e := range rt.s1Marks {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(rt.s1Marks, e)
			}
		}

		// 3. 推进 S2 触发型效果监测与降低嘲讽计时
		pedroCheckS2Triggers(op, rt, verdict)
		for ally, st := range rt.s2Marks {
			if ally == nil || !ally.alive() {
				delete(rt.s2Marks, ally)
				continue
			}
			if st.TauntLeft > 0 {
				if st.TauntLeft <= dt+1e-9 {
					st.TauntLeft = 0
					st.TauntDelta = 0
				} else {
					st.TauntLeft -= dt
				}
			}
			if !st.HasTrigger && st.TauntLeft <= 0 {
				delete(rt.s2Marks, ally)
			}
		}
	}
}

// AllyTauntDeltaFor 兑现 S2「交替撤离」触发后在 S2Duration 秒内使目标干员不容易受到攻击（taunt_level = -1）。
func (pedroHandler) AllyTauntDeltaFor(provider *operator, target *operator) float64 {
	if provider == nil || !provider.alive() || target == nil || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[pedroRuntime](provider)
	if !ok {
		return 0
	}
	st, exists := rt.s2Marks[target]
	if !exists || st.TauntLeft <= 0 {
		return 0
	}
	return st.TauntDelta
}
