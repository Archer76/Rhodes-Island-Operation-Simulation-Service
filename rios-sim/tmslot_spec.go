package main

import (
	"encoding/json"
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	tmslotCharID    = "char_4236_tmslot"
	tmslotSourceKey = "tmslot_4236_source"
	tmslotModuleID  = "uniequip_002_tmslot"
	tmslotS1SkillID = "skcom_atk_up[3]"
	tmslotS2SkillID = "skchr_tmslot_2"
)

type tmslotHandler struct{}

func init() {
	core.RegisterImplementedOperator(tmslotCharID, "时隙")
	registerOperatorHandler(tmslotHandler{})
}

func (tmslotHandler) CharID() string { return tmslotCharID }

var tmslotClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		tmslotModuleID: true,
	},
	TraitKeys: map[string]bool{
		"delta_atk_scale": true,
		"init_atk_scale":  true,
		"max_atk_scale":   true,
		"max_stack_cnt":   true,
	},
	TalentKeys: map[string]bool{
		"atk":      true,
		"prob":     true,
		"sluggish": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk": true,
		},
		2: {
			"atk":          true,
			"attack@cnt":   true,
			"attack_speed": true,
		},
	},
}

type tmslotConfig struct {
	Elite       int
	Level       int
	Potential   int
	Slot        int
	SkillLevel  int
	ModuleID    string
	ModuleLevel int

	// 特性「驭械术师」：浮游单元法术伤害与连续攻击同一目标增伤
	// 基础：init=0.20, delta=0.15, max=1.10, max_stack=6
	// 专属模组 uniequip_002_tmslot Lv1-3：init=0.35, delta=0.15, max=1.10, max_stack=5
	InitAtkScale  float64
	DeltaAtkScale float64
	MaxAtkScale   float64
	MaxStackCnt   int

	// 天赋「新产品测评」(E1+)：攻击力提升，浮游单元攻击时有 15% 概率使目标停顿 1.5s
	// E1: 4% (P5+ 7%); E2: 8% (P5+ 11%); Mod2: 11% (P5+ 14%); Mod3: 13% (P5+ 16%)
	TalentAtkPct   float64
	TalentProb     float64
	TalentSluggish float64

	// S1「攻击力强化·γ型」(skcom_atk_up[3])：攻击力 +30%~+100%
	S1AtkPct float64

	// S2「科技与传统仪式」(skchr_tmslot_2)：
	// 浮游单元 +attack@cnt (1)，锁定目标直至击杀或技能结束；
	// 过载（持续时间过半 >= 20s，或浮游单元锁定的敌人离开自身攻击范围时立刻触发）：
	// 自身停止攻击，攻击力 +atk (+17%~+50%)，攻击速度 +attack_speed (+20~+65)。
	S2AtkPct      float64
	S2ExtraDrones int
	S2ASPD        float64
	S2Duration    float64
}

type tmslotDrone struct {
	target *enemy
	stacks int
}

type tmslotRuntime struct {
	cfg tmslotConfig

	drones           []tmslotDrone
	droneAttackAccum float64
	skillElapsed     float64
	overdrive        bool
}

func tmslotDecode(s *PluginSourceSpec) (*tmslotConfig, error) {
	invalid := fmt.Errorf("invalid Tmslot skill, talent or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != tmslotCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil {
		return nil, invalid
	}
	wantSkillID := tmslotS1SkillID
	if s.Slot == 2 {
		wantSkillID = tmslotS2SkillID
	}
	if s.OperatorSkill.ID != wantSkillID || s.SkillID != wantSkillID {
		return nil, invalid
	}
	if s.ModuleID != "" {
		if s.ModuleID != tmslotModuleID || s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 {
			return nil, invalid
		}
	} else if s.ModuleLevel != 0 {
		return nil, invalid
	}

	cfg := &tmslotConfig{
		Elite:       s.Elite,
		Level:       s.Level,
		Potential:   s.Potential,
		Slot:        s.Slot,
		SkillLevel:  s.SkillLevel,
		ModuleID:    s.ModuleID,
		ModuleLevel: s.ModuleLevel,
	}

	applyTrait := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["init_atk_scale"]; ok && v > 0 {
			cfg.InitAtkScale = v
		}
		if v, ok := nums["delta_atk_scale"]; ok && v > 0 {
			cfg.DeltaAtkScale = v
		}
		if v, ok := nums["max_atk_scale"]; ok && v > 0 {
			cfg.MaxAtkScale = v
		}
		if v, ok := nums["max_stack_cnt"]; ok && v > 0 {
			cfg.MaxStackCnt = int(math.RoundToEven(v))
		}
	}
	if len(s.TraitCandidate) > 0 {
		applyTrait(s.TraitCandidate)
	}
	if len(s.ModuleTraitOverride) > 0 {
		applyTrait(s.ModuleTraitOverride)
	}
	if cfg.InitAtkScale <= 0 || cfg.DeltaAtkScale <= 0 || cfg.MaxAtkScale <= 0 || cfg.MaxStackCnt <= 0 {
		return nil, invalid
	}

	applyTalent := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.TalentAtkPct = v
		}
		if v, ok := nums["prob"]; ok && v > 0 {
			cfg.TalentProb = v
		}
		if v, ok := nums["sluggish"]; ok && v > 0 {
			cfg.TalentSluggish = v
		}
	}
	for _, tal := range s.Talents {
		applyTalent(tal.Raw)
	}
	for _, mTal := range s.ModuleTalentOverrides {
		applyTalent(mTal)
	}
	if s.Elite >= 1 {
		if cfg.TalentAtkPct <= 0 || cfg.TalentProb <= 0 || cfg.TalentSluggish <= 0 {
			return nil, invalid
		}
	} else {
		cfg.TalentAtkPct = 0
		cfg.TalentProb = 0
		cfg.TalentSluggish = 0
	}

	skNums, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch s.Slot {
	case 1:
		cfg.S1AtkPct = skNums["atk"]
		if cfg.S1AtkPct <= 0 {
			return nil, invalid
		}
	case 2:
		cfg.S2AtkPct = skNums["atk"]
		cfg.S2ExtraDrones = int(math.RoundToEven(skNums["attack@cnt"]))
		cfg.S2ASPD = skNums["attack_speed"]
		var rawSk struct {
			Duration float64 `json:"duration"`
		}
		if json.Unmarshal(s.OperatorSkill.Raw, &rawSk) == nil && rawSk.Duration > 0 {
			cfg.S2Duration = rawSk.Duration
		} else {
			cfg.S2Duration = 40.0
		}
		if cfg.S2AtkPct <= 0 || cfg.S2ExtraDrones <= 0 || cfg.S2ASPD <= 0 {
			return nil, invalid
		}
	}

	return cfg, nil
}

func (tmslotHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := tmslotDecode(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, tmslotSourceKey, src)
}

func (tmslotHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, tmslotSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := tmslotDecode(src)
	if err != nil {
		return err
	}
	// S2「科技与传统仪式」的攻击力与攻速加成仅在过载阶段生效，
	// 需还原通用技能绑定写入全时段的 act.ATK / act.Interval / act.AttackTiming，
	// 改由 ModifyATK / ModifyInterval 在过载阶段精确挂载。
	if cfg.Slot == 2 && act != nil {
		act.ATK = out.ATK
		act.Interval = out.AttackInterval
		if out.AttackTiming != nil {
			act.AttackTiming = &AttackTimingSpec{
				BaseAttackTime: out.AttackTiming.BaseAttackTime,
				ASPD:           out.AttackTiming.ASPD,
			}
		}
	}
	if cfg.Slot == 2 && sk != nil && sk.Duration <= 0 {
		sk.Duration = cfg.S2Duration
	}
	return nil
}

func tmslotGaps(src *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if src != nil && src.ConsumerImplemented {
		gaps = pluginAuditGaps(src, name, instance, skillActivates, tmslotClaimSpec)
	}
	if _, err := tmslotDecode(src); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "tmslot.invalid_source",
			CharID:   tmslotCharID,
			Operator: name,
			Instance: instance,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (tmslotHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, tmslotSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return tmslotGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (tmslotHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, tmslotSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return tmslotGaps(src, op.Name, instance, op.Skill != nil)
}

func (tmslotHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, tmslotSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return tmslotGaps(src, op.Name, instance, op.Skill != nil)
}

func (tmslotHandler) OnDeploy(op *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, tmslotSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("tmslot: missing %s", tmslotSourceKey)
	}
	cfg, err := tmslotDecode(src)
	if err != nil {
		return err
	}
	rt := &tmslotRuntime{
		cfg:    *cfg,
		drones: make([]tmslotDrone, 1),
	}
	setOperatorState(op, rt)
	return nil
}

func (tmslotHandler) OnSkillActivate(op *operator, _ float64, _ bool, _ *Verdict) {
	rt, ok := getOperatorState[tmslotRuntime](op)
	if !ok {
		return
	}
	rt.skillElapsed = 0
	rt.overdrive = false
}

func (tmslotHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[tmslotRuntime](op)
	if !ok {
		return
	}
	rt.skillElapsed = 0
	rt.overdrive = false
	if len(rt.drones) > 1 {
		rt.drones = rt.drones[:1]
	}
	if op != nil && len(rt.drones) == 1 && rt.drones[0].target != nil {
		tgt := rt.drones[0].target
		ec := [2]int{int(math.RoundToEven(tgt.position[0])), int(math.RoundToEven(tgt.position[1]))}
		if !tgt.alive() || tgt.leaked || tgt.offMap || !inCells(op.targetRange(), ec) {
			rt.drones[0].target = nil
			rt.drones[0].stacks = 0
		}
	}
}

func (tmslotHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	if rt, ok := getOperatorState[tmslotRuntime](op); ok {
		rt.drones = nil
		rt.skillElapsed = 0
		rt.overdrive = false
	}
	setOperatorState(op, nil)
}

// ModifyATK 处理两项加成：
// 1. 专属模组 Lv2/Lv3 对天赋「新产品测评」攻击力比例的升级增量（相对于已折入 spec.ATK 的基础天赋）；
// 2. S2「科技与传统仪式」过载阶段的攻击力百分比加成。
func (tmslotHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[tmslotRuntime](o)
	if !ok {
		return cur
	}
	baked := o.spec.TalentPanelMods["atk"]
	effScale := 1.0
	if rt.cfg.TalentAtkPct > baked {
		effScale = (1.0 + rt.cfg.TalentAtkPct) / (1.0 + baked)
		baseWithSkill := o.spec.ATK
		if p := o.profile(); p != nil {
			baseWithSkill = p.ATK
		}
		cur += baseWithSkill * (effScale - 1.0)
	}
	if o.skillActive && rt.cfg.Slot == 2 && rt.overdrive && rt.cfg.S2AtkPct > 0 {
		cur += o.spec.ATK * effScale * rt.cfg.S2AtkPct
	}
	return cur
}

// ModifyInterval 在 S2 过载阶段施加攻速加成（+20 ~ +65）。
func (tmslotHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[tmslotRuntime](o)
	if !ok || rt.cfg.Slot != 2 || !rt.overdrive || rt.cfg.S2ASPD <= 0 {
		return cur
	}
	return math.Max(opsMinInterval, cur*100.0/math.Max(aspdMin, 100.0+rt.cfg.S2ASPD))
}

// PerformAttack 在 S2 过载阶段停止本体攻击，仅由浮游单元持续输出。
func (tmslotHandler) PerformAttack(op *operator, _ []*operator, _ []*enemy, _ float64, _ float64, _ *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	rt, ok := getOperatorState[tmslotRuntime](op)
	if !ok {
		return false
	}
	return rt.cfg.Slot == 2 && rt.overdrive
}

func (rt *tmslotRuntime) droneCount(op *operator) int {
	cnt := 1
	if op != nil && op.skillActive && rt.cfg.Slot == 2 {
		cnt += rt.cfg.S2ExtraDrones
	}
	return cnt
}

func tmslotPickTarget(op *operator, enemies []*enemy, taken map[*enemy]int) *enemy {
	rng := op.targetRange()
	var best *enemy
	bestScore := -1e18
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(rng, ec) {
			continue
		}
		// 优先分散锁定不同敌人，再按路径进度从高到低选敌。
		score := -float64(taken[e])*100.0 + e.progress
		if score > bestScore {
			bestScore = score
			best = e
		}
	}
	return best
}

func tmslotRecordKill(e *enemy, t float64, verdict *Verdict) {
	if e != nil && !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

func (tmslotHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != tmslotCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[tmslotRuntime](op)
		if !ok {
			continue
		}

		// 1. S2 过载时间相位推进（持续时间过半进入过载）
		isS2Active := op.skillActive && rt.cfg.Slot == 2
		if isS2Active {
			rt.skillElapsed += dt
			dur := rt.cfg.S2Duration
			if op.spec.Skill != nil && op.spec.Skill.Duration > 0 {
				dur = op.spec.Skill.Duration
			}
			if !rt.overdrive && dur > 0 && rt.skillElapsed+1e-9 >= dur/2.0 {
				rt.overdrive = true
			}
		}

		// 2. 维护浮游单元数量
		wantDrones := rt.droneCount(op)
		for len(rt.drones) < wantDrones {
			rt.drones = append(rt.drones, tmslotDrone{})
		}
		if len(rt.drones) > wantDrones {
			rt.drones = rt.drones[:wantDrones]
		}

		// 3. 浮游单元目标维护、S2 脱出攻击范围立即过载
		rng := op.targetRange()
		taken := map[*enemy]int{}
		for i := range rt.drones {
			d := &rt.drones[i]
			if d.target != nil {
				if !d.target.alive() || d.target.leaked || d.target.offMap {
					d.target = nil
					d.stacks = 0
				} else {
					ec := [2]int{int(math.RoundToEven(d.target.position[0])), int(math.RoundToEven(d.target.position[1]))}
					inRng := inCells(rng, ec)
					if isS2Active {
						// S2：锁敌后持续追击直至击杀或技能结束；目标离开自身攻击范围时立刻过载
						if !inRng && !rt.overdrive {
							rt.overdrive = true
						}
					} else if !inRng {
						d.target = nil
						d.stacks = 0
					}
				}
			}
			if d.target != nil {
				taken[d.target]++
			}
		}
		for i := range rt.drones {
			d := &rt.drones[i]
			if d.target == nil {
				d.target = tmslotPickTarget(op, enemies, taken)
				d.stacks = 0
				if d.target != nil {
					taken[d.target]++
				}
			}
		}

		// 4. 干员被眩晕/冰冻/昏睡时浮游单元暂停攻击
		if op.freezeTimer > 0 || op.dozeTimer > 0 || op.stunTimer > 0 {
			continue
		}

		// 5. 浮游单元按干员当前攻击间隔协同攻击
		intvl := op.interval()
		if intvl <= 0 {
			intvl = 1.3
		}
		rt.droneAttackAccum += dt
		for rt.droneAttackAccum+1e-9 >= intvl {
			rt.droneAttackAccum -= intvl
			curATK := op.atk()
			for i := range rt.drones {
				d := &rt.drones[i]
				if d.target == nil || !d.target.alive() {
					continue
				}
				scale := rt.cfg.InitAtkScale + float64(d.stacks)*rt.cfg.DeltaAtkScale
				if scale > rt.cfg.MaxAtkScale {
					scale = rt.cfg.MaxAtkScale
				}
				dmg := resolveDamage(curATK, "MAGIC", scale, d.target.def(), d.target.res(), d.target.dodgeVs("MAGIC"))
				dealt := d.target.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				if d.stacks < rt.cfg.MaxStackCnt {
					d.stacks++
				}
				// 天赋「新产品测评」：浮游单元攻击时有 15% 概率使目标停顿 1.5s（确定性 probRNG）
				if d.target.alive() && rt.cfg.TalentProb > 0 && rt.cfg.TalentSluggish > 0 {
					if op.ensureProbRNG().chance(rt.cfg.TalentProb) {
						d.target.sluggishTimer = math.Max(d.target.sluggishTimer, rt.cfg.TalentSluggish)
					}
				}
				tmslotRecordKill(d.target, t, verdict)
			}
		}
	}
}
