package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	monstrCharID    = "char_4179_monstr"
	monstrSourceKey = "monstr_4179_source"
	monstrModuleXID = "uniequip_002_monstr"
)

func init() {
	core.RegisterImplementedOperator(monstrCharID, "Mon3tr")
	registerOperatorHandler(monstrHandler{})
}

var monstrClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		monstrModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"attack@chain.atk_scale":  true,
		"attack@chain.max_target": true,
	},
	TalentKeys: map[string]bool{
		"atk":                     true,
		"attack@chain.atk_scale":  true,
		"attack@chain.extra_cnt":  true,
		"attack@chain.max_target": true,
		"attack_speed":            true,
		"buff_duration":           true,
		"cnt":                     true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"chain.max_target": true,
			"heal_scale":       true,
		},
		2: {
			"talent_scale": true,
		},
		3: {
			"atk":               true,
			"attack@heal_scale": true,
			"base_attack_time":  true,
			"block_cnt":         true,
			"damage_per_second": true,
			"max_hp":            true,
		},
	},
}

type MonstrConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	ChainMaxTarget int     // 3
	ChainDecay     float64 // 0.75 (modX 0.85)
	ChainExtraCnt  int     // 0 (modX 1)

	T1AtkPct       float64 // 0.15 (P3+ 0.20, modX 0.25/0.30)
	T1NoDecayJumps int     // 1 (T1 extra non-decaying jump)

	T2ASPD    float64 // 20 (P6 22)
	T2BuffDur float64 // 10.0

	S1HealScale  float64 // 2.0
	S1MaxTargets int     // 4

	S2TalentScale float64 // 2.8

	S3AtkPct        float64 // 3.3
	S3MaxHPAdd      float64 // 5000
	S3BlockAdd      int     // 2
	S3BaseAtkTime   float64 // -1.5
	S3DrainPerSec   float64 // 80
	S3SelfHealScale float64 // 0.5
}

type MonstrRuntime struct {
	Config MonstrConfig

	SelfT2Timer     float64
	AllyT2Timers    map[*operator]float64
	AppliedAllyAspd map[*operator]float64

	S1Armed       bool
	S3FatalSaved  bool
}

func parseMonstrConfig(src *PluginSourceSpec) (MonstrConfig, error) {
	if src == nil {
		return MonstrConfig{}, fmt.Errorf("monstr: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	cfg := MonstrConfig{
		Elite:           src.Elite,
		Potential:       src.Potential,
		Slot:            slot,
		SkillLevel:      src.SkillLevel,
		HasModuleX:      strings.TrimSpace(src.ModuleID) == monstrModuleXID,
		ChainMaxTarget:  3,
		ChainDecay:      0.75,
		T1AtkPct:        0.15,
		T1NoDecayJumps:  1,
		T2ASPD:          20.0,
		T2BuffDur:       10.0,
		S1HealScale:     2.0,
		S1MaxTargets:    4,
		S2TalentScale:   2.8,
		S3AtkPct:        3.3,
		S3MaxHPAdd:      5000.0,
		S3BlockAdd:      2,
		S3BaseAtkTime:   -1.5,
		S3DrainPerSec:   80.0,
		S3SelfHealScale: 0.5,
	}
	applyChain := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@chain.max_target"]; ok && v > 0 {
			cfg.ChainMaxTarget = int(math.Round(v))
		}
		if v, ok := nums["attack@chain.atk_scale"]; ok && v > 0 {
			cfg.ChainDecay = v
		}
		if v, ok := nums["attack@chain.extra_cnt"]; ok && v > 0 {
			cfg.ChainExtraCnt = int(math.Round(v))
		}
	}
	if len(src.TraitCandidate) > 0 {
		applyChain(src.TraitCandidate)
	}
	if len(src.ModuleTraitOverride) > 0 {
		applyChain(src.ModuleTraitOverride)
	}
	applyTal := func(raw []byte) {
		applyChain(raw)
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T1AtkPct = v
		}
		if v, ok := nums["cnt"]; ok && v > 0 {
			cfg.T1NoDecayJumps = int(math.Round(v))
		}
		if v, ok := nums["attack_speed"]; ok && v > 0 {
			cfg.T2ASPD = v
		}
		if v, ok := nums["buff_duration"]; ok && v > 0 {
			cfg.T2BuffDur = v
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
			if v, ok := nums["heal_scale"]; ok && v > 0 {
				cfg.S1HealScale = v
			}
			if v, ok := nums["chain.max_target"]; ok && v > 0 {
				cfg.S1MaxTargets = int(math.Round(v))
			}
		case 2:
			if v, ok := nums["talent_scale"]; ok && v > 0 {
				cfg.S2TalentScale = v
			}
		case 3:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["max_hp"]; ok && v > 0 {
				cfg.S3MaxHPAdd = v
			}
			if v, ok := nums["block_cnt"]; ok && v > 0 {
				cfg.S3BlockAdd = int(math.Round(v))
			}
			if v, ok := nums["base_attack_time"]; ok && v != 0 {
				cfg.S3BaseAtkTime = v
			}
			if v, ok := nums["damage_per_second"]; ok && v > 0 {
				cfg.S3DrainPerSec = v
			}
			if v, ok := nums["attack@heal_scale"]; ok && v > 0 {
				cfg.S3SelfHealScale = v
			}
		}
	}
	return cfg, nil
}

type monstrHandler struct{}

func (monstrHandler) CharID() string { return monstrCharID }

func (monstrHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseMonstrConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, monstrSourceKey, src)
}

func (monstrHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, monstrSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseMonstrConfig(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if sk != nil {
			sk.AutoTrigger = true
			sk.Infinite = false
			sk.Duration = 0
		}
	case 3:
		if act != nil {
			act.DamageType = "TRUE"
		}
	}
	return nil
}

func (monstrHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, monstrSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, monstrClaimSpec), true
}

func (monstrHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, monstrSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, monstrClaimSpec)
}

func (monstrHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, monstrSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, monstrClaimSpec)
}

func (monstrHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, monstrSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("monstr: missing %s", monstrSourceKey)
	}
	cfg, err := parseMonstrConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &MonstrRuntime{
		Config:          cfg,
		AllyT2Timers:    map[*operator]float64{},
		AppliedAllyAspd: map[*operator]float64{},
	})
	return nil
}

func (monstrHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[MonstrRuntime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		rt.S1Armed = true
	case 3:
		rt.S3FatalSaved = false
		if rt.Config.S3MaxHPAdd > 0 {
			op.hp = math.Min(op.maxHP(), op.hp+rt.Config.S3MaxHPAdd)
		}
	}
}

func (monstrHandler) OnSkillDeactivate(op *operator) {}

func (monstrHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[MonstrRuntime](op)
	if !ok {
		return
	}
	for ally, delta := range rt.AppliedAllyAspd {
		if ally != nil {
			ally.shuAspd -= delta
		}
	}
	rt.AppliedAllyAspd = map[*operator]float64{}
	rt.AllyT2Timers = map[*operator]float64{}
	rt.SelfT2Timer = 0
}

// T1「自我修复」：重构体光环使周围友方攻击力 +15%/+20%（模组 X +25%/+30%）。
func (monstrHandler) AllyATKPctFor(provider *operator, target *operator) float64 {
	if provider == nil || target == nil || !provider.alive() || !target.alive() {
		return 0
	}
	rt, ok := getOperatorState[MonstrRuntime](provider)
	if !ok || rt.Config.T1AtkPct <= 0 {
		return 0
	}
	px := math.RoundToEven(provider.cell[0])
	py := math.RoundToEven(provider.cell[1])
	tx := math.RoundToEven(target.cell[0])
	ty := math.RoundToEven(target.cell[1])
	if math.Abs(tx-px) <= 1 && math.Abs(ty-py) <= 1 {
		return rt.Config.T1AtkPct
	}
	return 0
}

func (rt *MonstrRuntime) effectiveT2ASPD(op *operator) float64 {
	if op == nil || rt.Config.Elite < 2 || rt.Config.T2ASPD <= 0 {
		return 0
	}
	aspd := rt.Config.T2ASPD
	if op.skillActive && rt.Config.Slot == 2 && rt.Config.S2TalentScale > 0 {
		aspd *= rt.Config.S2TalentScale
	}
	return aspd
}

// T2「战术协同」：治疗后自身攻速提升（S2 期间 2.8 倍）。
func (monstrHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.SelfT2Timer <= 0 {
		return cur
	}
	aspd := rt.effectiveT2ASPD(o)
	if aspd <= 0 {
		return cur
	}
	return cur * 100.0 / math.Max(aspdMin, 100.0+aspd)
}

// S3：基础攻击间隔 -1.5s。
func (monstrHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return base
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3BaseAtkTime == 0 {
		return base
	}
	return math.Max(0.2, base+rt.Config.S3BaseAtkTime)
}

// S3：生命上限 +5000。
func (monstrHandler) ModifyMaxHP(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3MaxHPAdd <= 0 {
		return cur
	}
	return cur + rt.Config.S3MaxHPAdd
}

// S3：阻挡数 +2。
func (monstrHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.Config.Slot != 3 {
		return cur
	}
	return cur + rt.Config.S3BlockAdd
}

// S3：攻击变为真实伤害。
func (monstrHandler) DamageType(o *operator) (string, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return "", false
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.Config.Slot != 3 {
		return "", false
	}
	return "TRUE", true
}

// S3 免死：受到致命伤害时提前结束技能并存活。
func (monstrHandler) OnPreFatalDamage(o *operator, amount float64, dmgType string, srcOp *operator, fromSkillSlot int) bool {
	if o == nil || !o.alive() || !o.skillActive {
		return false
	}
	rt, ok := getOperatorState[MonstrRuntime](o)
	if !ok || rt.Config.Slot != 3 {
		return false
	}
	rt.S3FatalSaved = true
	deactivate(o)
	o.hp = math.Max(1.0, math.Min(o.spec.MaxHP, o.hp))
	if o.hp < 1.0 {
		o.hp = 1.0
	}
	return true
}

func (rt *MonstrRuntime) grantT2Buff(op *operator, target *operator) {
	if op == nil || rt.Config.Elite < 2 || rt.Config.T2BuffDur <= 0 {
		return
	}
	rt.SelfT2Timer = rt.Config.T2BuffDur
	if target != nil && target != op && target.alive() {
		rt.AllyT2Timers[target] = rt.Config.T2BuffDur
	}
}

func monstrPerformChainHeal(op *operator, rt *MonstrRuntime, ops []*operator, healScale float64, maxTargets int) bool {
	rng := op.targetRange()
	var candidates []*operator
	for _, ally := range ops {
		if ally == nil || !ally.alive() || ally.unhealable {
			continue
		}
		if fh, hasFH := operatorHandlerFor(ally.spec.CharID).(FriendlyHealFilter); hasFH && !fh.AcceptsFriendlyHealing(ally) {
			continue
		}
		ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
		if !inCells(rng, ac) {
			continue
		}
		if ally.hp < ally.maxHP()-1e-9 {
			candidates = append(candidates, ally)
		}
	}
	if len(candidates) == 0 {
		return false
	}
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			ri := candidates[i].hp / math.Max(1, candidates[i].maxHP())
			rj := candidates[j].hp / math.Max(1, candidates[j].maxHP())
			if rj < ri {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
	if maxTargets > 0 && len(candidates) > maxTargets {
		candidates = candidates[:maxTargets]
	}

	baseHeal := op.atk() * healScale
	decay := rt.Config.ChainDecay
	if decay <= 0 {
		decay = 0.75
	}
	noDecayJumps := rt.Config.T1NoDecayJumps
	curHeal := baseHeal
	for idx, ally := range candidates {
		if idx > 0 && idx > noDecayJumps {
			curHeal *= decay
		}
		ally.heal(curHeal)
		rt.grantT2Buff(op, ally)
	}
	return true
}

func (monstrHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	rt, ok := getOperatorState[MonstrRuntime](op)
	if !ok {
		return false
	}

	// S3：攻击所有阻挡的敌人造成真实伤害，并回复自身 50% ATK 生命
	if op.skillActive && rt.Config.Slot == 3 {
		var targets []*enemy
		for _, e := range op.blocking {
			if e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() {
				targets = append(targets, e)
			}
		}
		if len(targets) == 0 {
			rng := op.targetRange()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					targets = append(targets, e)
					break
				}
			}
		}
		if len(targets) == 0 {
			return true
		}
		curATK := op.atk()
		for _, e := range targets {
			dmg := resolveDamage(curATK, "TRUE", 1.0, e.def(), e.res(), 0)
			dealt := e.takeTyped(dmg, "TRUE", op, false)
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
		if rt.Config.S3SelfHealScale > 0 {
			op.heal(curATK * rt.Config.S3SelfHealScale)
			rt.grantT2Buff(op, op)
		}
		return true
	}

	// 链式治疗（普攻 / S1 强化 / S2 额外脉冲）
	healScale := 1.0
	maxTargets := rt.Config.ChainMaxTarget + rt.Config.ChainExtraCnt
	if rt.Config.Slot == 1 && rt.S1Armed {
		rt.S1Armed = false
		healScale = rt.Config.S1HealScale
		maxTargets = rt.Config.S1MaxTargets + rt.Config.ChainExtraCnt
	}
	healed := monstrPerformChainHeal(op, rt, ops, healScale, maxTargets)
	if healed && op.skillActive && rt.Config.Slot == 2 {
		// S2 额外链式治疗脉冲
		monstrPerformChainHeal(op, rt, ops, 1.0, maxTargets)
	}
	if healed {
		spOnAttack(op)
	}
	return true
}

func (monstrHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != monstrCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[MonstrRuntime](op)
		if !ok {
			continue
		}

		// 推进自身 T2 攻速计时
		if rt.SelfT2Timer > 0 {
			rt.SelfT2Timer = math.Max(0, rt.SelfT2Timer-dt)
		}

		// 推进友方 T2 攻速增益（S2 期间 2.8 倍）
		wantAspd := rt.effectiveT2ASPD(op)
		for ally, rem := range rt.AllyT2Timers {
			rem -= dt
			if ally == nil || !ally.alive() || rem <= 0 {
				if prev, has := rt.AppliedAllyAspd[ally]; has && ally != nil {
					ally.shuAspd -= prev
				}
				delete(rt.AppliedAllyAspd, ally)
				delete(rt.AllyT2Timers, ally)
				continue
			}
			rt.AllyT2Timers[ally] = rem
			prev := rt.AppliedAllyAspd[ally]
			if math.Abs(wantAspd-prev) > 1e-6 {
				ally.shuAspd += wantAspd - prev
				rt.AppliedAllyAspd[ally] = wantAspd
			}
		}

		// S3 持续流失生命（80 HP/s），若致死走 OnPreFatalDamage 提前结束技能并存活
		if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3DrainPerSec > 0 {
			drain := rt.Config.S3DrainPerSec * dt
			if op.hp-drain <= 0 {
				(monstrHandler{}).OnPreFatalDamage(op, drain, "LIFE_LOSS", op, 3)
			} else {
				op.hp -= drain
			}
		}
	}
}
