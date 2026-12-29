package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	bpipeCharID    = "char_222_bpipe"
	bpipeSourceKey = "bpipe_222_source"
	bpipeModuleXID = "uniequip_002_bpipe"
	bpipeModuleYID = "uniequip_003_bpipe"
)

func init() {
	core.RegisterImplementedOperator(bpipeCharID, "风笛")
	registerOperatorHandler(bpipeHandler{})
}

var bpipeClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		bpipeModuleXID: true,
		bpipeModuleYID: true,
	},
	TraitKeys: map[string]bool{
		"atk_scale": true,
		"cost":      true,
		"hp_ratio":  true,
	},
	TalentKeys: map[string]bool{
		"atk_scale":                   true,
		"bpipe_e_2[locate].sp":        true,
		"hp_ratio":                    true,
		"prob":                        true,
		"sp":                          true,
		"withdraw_cost_recover_ratio": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":          true,
			"attack_speed": true,
		},
		2: {
			"atk_scale": true,
			"cnt":       true,
		},
		3: {
			"atk":              true,
			"base_attack_time": true,
			"block_cnt":        true,
			"def":              true,
		},
	},
}

type BpipeConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool
	HasModuleY bool

	// Trait
	KillCost       float64 // 1.0 (modX 2.0)
	ModXFullRefund bool    // modX: 100% deploy cost refund on retreat
	ModYLowHPRatio float64 // modY: 0.40
	ModYLowHPScale float64 // modY: 1.15

	// T1 精密填弹
	T1Prob     float64 // 0.25 (P3+ 0.28; modY 0.33/0.36)
	T1AtkScale float64 // 1.30 (E1 1.10; modY 1.40)

	// T2 军事传统
	T2VanguardSP float64 // 6.0 (P5+ 8.0)
	T2ModXSelfSP float64 // 0 (modX 4.0 on deploy)

	// S1
	S1AtkPct float64 // 0.45
	S1ASPD   float64 // 45.0

	// S2
	S2AtkScale  float64 // 2.0
	S2MaxCharge int     // 3

	// S3
	S3AtkPct    float64 // 1.2
	S3DefPct    float64 // 1.2
	S3BATDelta  float64 // 0.7
	S3BlockPlus int     // 1
}

type BpipeRuntime struct {
	Config BpipeConfig

	// T1 deterministic proc accumulator & per-swing state
	T1ProbAccum    float64
	T1LastSwingT   float64
	T1SwingProcced bool

	// S2 armed 2-hit strike
	S2Armed     bool
	S2SwingHits int

	// T2 Vanguard allies granted initial SP
	GrantedVanguards map[*operator]bool
}

func parseBpipeConfig(src *PluginSourceSpec) (BpipeConfig, error) {
	if src == nil {
		return BpipeConfig{}, fmt.Errorf("bpipe: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	modID := strings.TrimSpace(src.ModuleID)
	cfg := BpipeConfig{
		Elite:        src.Elite,
		Potential:    src.Potential,
		Slot:         slot,
		SkillLevel:   src.SkillLevel,
		HasModuleX:   modID == bpipeModuleXID,
		HasModuleY:   modID == bpipeModuleYID,
		KillCost:     1.0,
		T1Prob:       0.25,
		T1AtkScale:   1.30,
		T2VanguardSP: 6.0,
		S1AtkPct:     0.45,
		S1ASPD:       45.0,
		S2AtkScale:   2.0,
		S2MaxCharge:  3,
		S3AtkPct:     1.2,
		S3DefPct:     1.2,
		S3BATDelta:   0.7,
		S3BlockPlus:  1,
	}
	if len(src.TraitCandidate) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.TraitCandidate)
		if v, ok := nums["cost"]; ok && v > 0 {
			cfg.KillCost = v
		}
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["cost"]; ok && v > 0 {
			cfg.KillCost = v
		}
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.ModYLowHPRatio = v
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.ModYLowHPScale = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["prob"]; ok && v > 0 {
			cfg.T1Prob = v
			if s, hasScale := nums["atk_scale"]; hasScale && s > 0 {
				cfg.T1AtkScale = s
			}
		}
		if v, ok := nums["sp"]; ok && v > 0 {
			cfg.T2VanguardSP = v
		}
		if v, ok := nums["bpipe_e_2[locate].sp"]; ok && v > 0 {
			cfg.T2ModXSelfSP = v
		}
		if v, ok := nums["withdraw_cost_recover_ratio"]; ok && v >= 1.0 {
			cfg.ModXFullRefund = true
		}
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.ModYLowHPRatio = v
			if s, hasScale := nums["atk_scale"]; hasScale && s > 0 {
				cfg.ModYLowHPScale = s
			}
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
			if v, ok := nums["attack_speed"]; ok && v > 0 {
				cfg.S1ASPD = v
			}
		case 2:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["cnt"]; ok && v > 0 {
				cfg.S2MaxCharge = int(math.Round(v))
			}
		case 3:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["def"]; ok && v > 0 {
				cfg.S3DefPct = v
			}
			if v, ok := nums["base_attack_time"]; ok && v != 0 {
				cfg.S3BATDelta = v
			}
			if v, ok := nums["block_cnt"]; ok && v != 0 {
				cfg.S3BlockPlus = int(math.Round(v))
			}
		}
	}
	return cfg, nil
}

type bpipeHandler struct{}

func (bpipeHandler) CharID() string { return bpipeCharID }

func (bpipeHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseBpipeConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, bpipeSourceKey, src)
}

func (bpipeHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, bpipeSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseBpipeConfig(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 2:
		if sk != nil {
			sk.AutoTrigger = true
			sk.Duration = 0
			if cfg.S2MaxCharge > sk.MaxCharge {
				sk.MaxCharge = cfg.S2MaxCharge
			}
		}
		if act != nil {
			act.HitCount = 2
		}
	case 3:
		if act != nil {
			act.HitCount = 3
		}
	}
	return nil
}

func (bpipeHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, bpipeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, bpipeClaimSpec), true
}

func (bpipeHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, bpipeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, bpipeClaimSpec)
}

func (bpipeHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, bpipeSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, bpipeClaimSpec)
}

func (bpipeHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, bpipeSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("bpipe: missing %s", bpipeSourceKey)
	}
	cfg, err := parseBpipeConfig(src)
	if err != nil {
		return err
	}
	// Trait: +1 DP (modX +2 DP) on kill; modX 100% deploy cost refund on retreat
	if killCost := int(math.Round(cfg.KillCost)); killCost > 0 {
		op.spec.KillCostOnKill = killCost
	}
	if cfg.HasModuleX && cfg.ModXFullRefund {
		op.spec.RetreatRefund = true
	}
	// ModX T2: +4 self SP on deploy
	if cfg.HasModuleX && cfg.T2ModXSelfSP > 0 && op.spec.Skill != nil && !op.spec.Skill.Passive && op.spec.Skill.SPCost > 0 {
		maxChg := op.spec.Skill.MaxCharge
		if maxChg < 1 {
			maxChg = 1
		}
		capSP := op.spec.Skill.SPCost * float64(maxChg)
		op.sp = math.Min(capSP, op.sp+cfg.T2ModXSelfSP)
	}
	rt := &BpipeRuntime{
		Config:           cfg,
		T1LastSwingT:     -1,
		GrantedVanguards: map[*operator]bool{},
	}
	setOperatorState(op, rt)
	return nil
}

func (bpipeHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[BpipeRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.S2Armed = true
		rt.S2SwingHits = 0
	}
}

func (bpipeHandler) OnSkillDeactivate(op *operator) {}

func (bpipeHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[BpipeRuntime](op)
	if !ok {
		return
	}
	rt.S2Armed = false
	rt.S2SwingHits = 0
	rt.T1ProbAccum = 0
	rt.T1SwingProcced = false
}

// S2「高效冲击」200% 倍率；S3「闭膛连发」3 连击，S2 2 连击。
func (bpipeHandler) AtkScale(o *operator) (float64, bool) {
	if o == nil || !o.alive() {
		return 0, false
	}
	rt, ok := getOperatorState[BpipeRuntime](o)
	if !ok {
		return 0, false
	}
	if rt.Config.Slot == 2 && rt.S2Armed && rt.Config.S2AtkScale > 0 {
		return rt.Config.S2AtkScale, true
	}
	return 0, false
}

func (bpipeHandler) HitCount(o *operator) (int, bool) {
	if o == nil || !o.alive() {
		return 0, false
	}
	rt, ok := getOperatorState[BpipeRuntime](o)
	if !ok {
		return 0, false
	}
	if rt.Config.Slot == 2 && rt.S2Armed {
		return 2, true
	}
	if o.skillActive && rt.Config.Slot == 3 {
		return 3, true
	}
	return 0, false
}

// 模组 Y 特性：攻击生命值低于 40% 的敌人时攻击力提升至 115%。
func (bpipeHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	if op == nil || target == nil || !op.alive() || dmg <= 0 {
		return dmg
	}
	rt, ok := getOperatorState[BpipeRuntime](op)
	if !ok {
		return dmg
	}
	if rt.Config.HasModuleY && rt.Config.ModYLowHPRatio > 0 && rt.Config.ModYLowHPScale > 1.0 &&
		target.spec.HP > 0 && target.hp/target.spec.HP < rt.Config.ModYLowHPRatio {
		return dmg * rt.Config.ModYLowHPScale
	}
	return dmg
}

func bpipeRecordKill(e *enemy, t float64, verdict *Verdict) {
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

// T1「精密填弹」：按确定性周期模型触发，本次攻击倍率提升至 130%（modY 140%）并额外攻击 1 名目标；
// 并推进 S2 2 连击消弹。
func (bpipeHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() {
		return
	}
	rt, ok := getOperatorState[BpipeRuntime](op)
	if !ok {
		return
	}

	// 判定本次挥击是否触发 T1 精密填弹（同一帧多段攻击共享当次判定）
	newSwing := math.Abs(t-rt.T1LastSwingT) > 1e-9
	if newSwing {
		rt.T1LastSwingT = t
		rt.T1SwingProcced = false
		if rt.Config.Elite >= 1 && rt.Config.T1Prob > 0 {
			rt.T1ProbAccum += rt.Config.T1Prob
			if rt.T1ProbAccum+1e-9 >= 1.0 {
				rt.T1ProbAccum -= 1.0
				rt.T1SwingProcced = true
			}
		}
	}

	if rt.T1SwingProcced && rt.Config.T1AtkScale > 1.0 {
		curATK := op.atk()
		if rt.Config.HasModuleY && rt.Config.ModYLowHPRatio > 0 && rt.Config.ModYLowHPScale > 1.0 &&
			target.spec.HP > 0 && target.hp/target.spec.HP < rt.Config.ModYLowHPRatio {
			curATK *= rt.Config.ModYLowHPScale
		}
		// 主目标补足 (T1AtkScale - 1.0) 倍率差额
		if target.alive() {
			bonus := resolveDamage(curATK, "PHYSICAL", rt.Config.T1AtkScale-1.0, target.def(), target.res(), 0)
			if d := target.takeTyped(bonus, "PHYSICAL", op, false); d > 0 && verdict != nil {
				verdict.DamageDealt += d
			}
			bpipeRecordKill(target, t, verdict)
		}
		// 额外攻击范围内 1 名其他地面目标
		rng := op.targetRange()
		var extra *enemy
		for _, e := range enemies {
			if e == nil || e == target || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.spec.IsFlying {
				continue
			}
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if inCells(rng, ec) {
				if extra == nil || e.progress > extra.progress {
					extra = e
				}
			}
		}
		if extra != nil {
			extraATK := op.atk()
			if rt.Config.HasModuleY && rt.Config.ModYLowHPRatio > 0 && rt.Config.ModYLowHPScale > 1.0 &&
				extra.spec.HP > 0 && extra.hp/extra.spec.HP < rt.Config.ModYLowHPRatio {
				extraATK *= rt.Config.ModYLowHPScale
			}
			dmg := resolveDamage(extraATK, "PHYSICAL", rt.Config.T1AtkScale, extra.def(), extra.res(), 0)
			if d := extra.takeTyped(dmg, "PHYSICAL", op, false); d > 0 && verdict != nil {
				verdict.DamageDealt += d
			}
			bpipeRecordKill(extra, t, verdict)
		}
	}

	// S2 2 连击完成后消弹
	if rt.Config.Slot == 2 && rt.S2Armed {
		rt.S2SwingHits++
		if rt.S2SwingHits >= 2 {
			rt.S2Armed = false
			rt.S2SwingHits = 0
		}
	}
}

func (bpipeHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != bpipeCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[BpipeRuntime](op)
		if !ok {
			continue
		}

		// T2「军事传统」：全场先锋（PIONEER）干员获得 +6（P5+ +8）初始技力
		if rt.Config.Elite >= 2 && rt.Config.T2VanguardSP > 0 {
			for _, ally := range ops {
				if ally == nil || !ally.alive() || rt.GrantedVanguards[ally] {
					continue
				}
				if ally.spec.Profession != "PIONEER" {
					continue
				}
				rt.GrantedVanguards[ally] = true
				if ally.spec.Skill != nil && !ally.spec.Skill.Passive && ally.spec.Skill.SPCost > 0 {
					maxChg := ally.spec.Skill.MaxCharge
					if maxChg < 1 {
						maxChg = 1
					}
					capSP := ally.spec.Skill.SPCost * float64(maxChg)
					ally.sp = math.Min(capSP, ally.sp+rt.Config.T2VanguardSP)
				}
			}
		}
	}
}
