package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	yuCharID    = "char_2026_yu"
	yuSourceKey = "yu_2026_source"
	yuModuleXID = "uniequip_002_yu"
)

func init() {
	core.RegisterImplementedOperator(yuCharID, "余")
	registerOperatorHandler(yuHandler{})
}

var yuClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		yuModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"ep_damage_scale": true,
	},
	TalentKeys: map[string]bool{
		"cnt":                                  true,
		"damage_resistance":                    true,
		"damage_scale":                         true,
		"ep_heal_ratio":                        true,
		"hp_recovery_per_sec_by_max_hp_ratio":  true,
		"interval":                             true,
		"yu_t_1[enemy].atk_scale":              true,
		"yu_t_1[enemy].ep_damage_ratio":        true,
		"yu_t_1[enemy].interval":               true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"def":             true,
			"ep_damage_ratio": true,
			"max_hp":          true,
			"taunt_level":     true,
		},
		2: {
			"atk":       true,
			"atk_scale": true,
			"block_cnt": true,
			"max_hp":    true,
		},
		3: {
			"atk":             true,
			"def":             true,
			"ep_damage_ratio": true,
			"max_hp":          true,
			"prob":            true,
		},
	},
}

type YuConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	EPDamageScale    float64 // 1.0 (modX 1.15)
	ModBurnDmgScale  float64 // 1.0 (modX 1.14 vs Burn-burst)

	T1DmgRes      float64 // 0.25 (P3+ 0.30)
	T1AtkScale    float64 // 0.4
	T1BurnEPRatio float64 // 0.12
	T1Interval    float64 // 1.0

	T2OpCount     int     // 4 (modX 2)
	T2HPRegenRate float64 // 0.015 (P5+ 0.02)
	T2EPRegenRate float64 // 0.015 (P5+ 0.02)
	T2Interval    float64 // 1.0

	S1TauntLevel  float64 // 1.0
	S1BurnEPRatio float64 // 0.5

	S2AtkScale float64 // 1.0
	S2BlockCnt int     // 2

	S3BurnEPRatio float64 // 0.1
	S3Prob        float64 // 0.2
}

type YuRuntime struct {
	Config      YuConfig
	T1TickAccum float64
	T2TickAccum float64
	NeedS2Cast  bool
}

func parseYuConfig(src *PluginSourceSpec) (YuConfig, error) {
	if src == nil {
		return YuConfig{}, fmt.Errorf("yu: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	hasModX := strings.TrimSpace(src.ModuleID) == yuModuleXID
	cfg := YuConfig{
		Elite:           src.Elite,
		Potential:       src.Potential,
		Slot:            slot,
		SkillLevel:      src.SkillLevel,
		HasModuleX:      hasModX,
		EPDamageScale:   1.0,
		ModBurnDmgScale: 1.0,
		T1DmgRes:        0.25,
		T1AtkScale:      0.4,
		T1BurnEPRatio:   0.12,
		T1Interval:      1.0,
		T2OpCount:       4,
		T2HPRegenRate:   0.015,
		T2EPRegenRate:   0.015,
		T2Interval:      1.0,
		S1TauntLevel:    1.0,
		S1BurnEPRatio:   0.5,
		S2AtkScale:      1.0,
		S2BlockCnt:      2,
		S3BurnEPRatio:   0.1,
		S3Prob:          0.2,
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["ep_damage_scale"]; ok && v > 0 {
			cfg.EPDamageScale = v
		}
	}
	applyTal := func(raw []byte, isMod bool) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T1DmgRes = v
		}
		if v, ok := nums["yu_t_1[enemy].atk_scale"]; ok && v > 0 {
			cfg.T1AtkScale = v
		}
		if v, ok := nums["yu_t_1[enemy].ep_damage_ratio"]; ok && v > 0 {
			cfg.T1BurnEPRatio = v
		}
		if v, ok := nums["yu_t_1[enemy].interval"]; ok && v > 0 {
			cfg.T1Interval = v
		}
		if v, ok := nums["hp_recovery_per_sec_by_max_hp_ratio"]; ok && v > 0 {
			cfg.T2HPRegenRate = v
			if c, hasC := nums["cnt"]; hasC && c > 0 {
				cfg.T2OpCount = int(math.Round(c))
			}
		}
		if v, ok := nums["ep_heal_ratio"]; ok && v > 0 {
			cfg.T2EPRegenRate = v
		}
		if v, ok := nums["interval"]; ok && v > 0 {
			cfg.T2Interval = v
		}
		if isMod {
			if v, ok := nums["damage_scale"]; ok && v > 0 {
				cfg.ModBurnDmgScale = v
			}
		}
	}
	for _, tal := range src.Talents {
		applyTal(tal.Raw, false)
	}
	for _, mTal := range src.ModuleTalentOverrides {
		applyTal(mTal, true)
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 1:
			if v, ok := nums["taunt_level"]; ok && v != 0 {
				cfg.S1TauntLevel = v
			}
			if v, ok := nums["ep_damage_ratio"]; ok && v > 0 {
				cfg.S1BurnEPRatio = v
			}
		case 2:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["block_cnt"]; ok && v > 0 {
				cfg.S2BlockCnt = int(math.Round(v))
			}
		case 3:
			if v, ok := nums["ep_damage_ratio"]; ok && v > 0 {
				cfg.S3BurnEPRatio = v
			}
			if v, ok := nums["prob"]; ok && v > 0 {
				cfg.S3Prob = v
			}
		}
	}
	return cfg, nil
}

type yuHandler struct{}

func (yuHandler) CharID() string { return yuCharID }

func (yuHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseYuConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, yuSourceKey, src)
}

func (yuHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, yuSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseYuConfig(src)
	if err != nil {
		return err
	}
	if cfg.Slot == 2 && act != nil {
		act.DamageType = "MAGIC"
	}
	return nil
}

func (yuHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, yuSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, yuClaimSpec), true
}

func (yuHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, yuSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, yuClaimSpec)
}

func (yuHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, yuSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, yuClaimSpec)
}

func (yuHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, yuSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("yu: missing %s", yuSourceKey)
	}
	cfg, err := parseYuConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &YuRuntime{Config: cfg})
	return nil
}

func (yuHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[YuRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.NeedS2Cast = true
	}
}

func (yuHandler) OnSkillDeactivate(op *operator) {}

// S1 被动：更容易受到敌人攻击（嘲讽等级 +1）。
func (yuHandler) ModifyTauntLevel(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[YuRuntime](o)
	if !ok || rt.Config.Slot != 1 {
		return cur
	}
	return cur + rt.Config.S1TauntLevel
}

// S2：阻挡数 +2。
func (yuHandler) ModifyBlockCount(o *operator, cur int) int {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[YuRuntime](o)
	if !ok || rt.Config.Slot != 2 {
		return cur
	}
	return cur + rt.Config.S2BlockCnt
}

// S2：攻击变为法术伤害。
func (yuHandler) DamageType(o *operator) (string, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return "", false
	}
	rt, ok := getOperatorState[YuRuntime](o)
	if !ok || rt.Config.Slot != 2 {
		return "", false
	}
	return "MAGIC", true
}

// T1「礼尚往来」：阻挡敌人时获得 25%（P3+ 30%）庇护减伤。
func (yuHandler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || amount <= 0 || len(op.blocking) == 0 {
		return amount
	}
	rt, ok := getOperatorState[YuRuntime](op)
	if !ok || rt.Config.T1DmgRes <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.Config.T1DmgRes)
}

// 模组 X：对处于灼燃爆发状态的敌人造成伤害提升至 114%。
func (yuHandler) ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64 {
	if op == nil || target == nil || !op.alive() {
		return dmg
	}
	rt, ok := getOperatorState[YuRuntime](op)
	if !ok || !rt.Config.HasModuleX || rt.Config.ModBurnDmgScale <= 1.0 {
		return dmg
	}
	if target.elemBursts[elemFire].active {
		return dmg * rt.Config.ModBurnDmgScale
	}
	return dmg
}

// S1 主动受击反灼燃：受到攻击时对攻击者施加 50% ATK 灼燃损伤。
func (yuHandler) OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (float64, bool) {
	if op == nil || !op.alive() || attacker == nil || !attacker.alive() {
		return rawDmg, false
	}
	rt, ok := getOperatorState[YuRuntime](op)
	if !ok || !op.skillActive || rt.Config.Slot != 1 {
		return rawDmg, false
	}
	burnAmt := op.atk() * rt.Config.S1BurnEPRatio * rt.Config.EPDamageScale
	if burnAmt > 0 {
		attacker.applyElementDamage(elemFire, burnAmt, op, t)
	}
	return rawDmg, false
}

// S3 火墙：余自身或友方造成法术伤害时附加 10% ATK 灼燃损伤。
func (yuHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() || !op.skillActive {
		return
	}
	rt, ok := getOperatorState[YuRuntime](op)
	if !ok || rt.Config.Slot != 3 {
		return
	}
	if target.alive() && rt.Config.S3BurnEPRatio > 0 {
		burnAmt := op.atk() * rt.Config.S3BurnEPRatio * rt.Config.EPDamageScale
		target.applyElementDamage(elemFire, burnAmt, op, t)
	}
}

// ApplyS3FirewallBurn 供火墙结算友方法术伤害附带灼燃损伤使用。
func ApplyS3FirewallBurn(yuOp *operator, target *enemy, t float64) bool {
	if yuOp == nil || target == nil || !yuOp.alive() || !yuOp.skillActive {
		return false
	}
	rt, ok := getOperatorState[YuRuntime](yuOp)
	if !ok || rt.Config.Slot != 3 || rt.Config.S3BurnEPRatio <= 0 {
		return false
	}
	burnAmt := yuOp.atk() * rt.Config.S3BurnEPRatio * rt.Config.EPDamageScale
	return target.applyElementDamage(elemFire, burnAmt, yuOp, t)
}

func (yuHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	aliveOps := 0
	for _, o := range ops {
		if o != nil && o.alive() {
			aliveOps++
		}
	}

	for _, op := range ops {
		if op == nil || op.spec.CharID != yuCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[YuRuntime](op)
		if !ok {
			continue
		}
		curATK := op.atk()

		// T1「礼尚往来」：每秒对阻挡的敌人造成 40% ATK 法术伤害 + 12% ATK 灼燃损伤
		if len(op.blocking) > 0 && rt.Config.T1Interval > 0 {
			rt.T1TickAccum += dt
			for rt.T1TickAccum+1e-9 >= rt.Config.T1Interval {
				rt.T1TickAccum -= rt.Config.T1Interval
				for _, e := range op.blocking {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					dmg := resolveDamage(curATK, "MAGIC", rt.Config.T1AtkScale, e.def(), e.res(), 0)
					if rt.Config.HasModuleX && rt.Config.ModBurnDmgScale > 1.0 && e.elemBursts[elemFire].active {
						dmg *= rt.Config.ModBurnDmgScale
					}
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					burnAmt := curATK * rt.Config.T1BurnEPRatio * rt.Config.EPDamageScale
					if burnAmt > 0 && e.alive() {
						e.applyElementDamage(elemFire, burnAmt, op, t)
					}
					if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
						e.deathTime = t
						if verdict != nil {
							verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
						}
					}
				}
			}
		} else {
			rt.T1TickAccum = 0
		}

		// T2「闲云隐市」：场上干员数 >= 4（模组 X >= 2）时每秒回复 1.5%/2% 最大生命与元素损伤；
		// S3 期间全场所有友方均享受该回复。
		if rt.Config.Elite >= 2 && aliveOps >= rt.Config.T2OpCount && rt.Config.T2Interval > 0 {
			rt.T2TickAccum += dt
			for rt.T2TickAccum+1e-9 >= rt.Config.T2Interval {
				rt.T2TickAccum -= rt.Config.T2Interval
				applyRegen := func(target *operator) {
					if target == nil || !target.alive() {
						return
					}
					if rt.Config.T2HPRegenRate > 0 {
						target.heal(target.maxHP() * rt.Config.T2HPRegenRate)
					}
					if rt.Config.T2EPRegenRate > 0 && target.element != nil && !target.element.anyCooling() {
						recoverOperatorEP(target, target.element.max*rt.Config.T2EPRegenRate)
					}
				}
				if op.skillActive && rt.Config.Slot == 3 {
					for _, ally := range ops {
						applyRegen(ally)
					}
				} else {
					applyRegen(op)
				}
			}
		}

		// S2 开启瞬发：对范围内敌人造成 100% ATK 法术群伤并将地面敌人拉至自身位置
		if rt.NeedS2Cast && rt.Config.Slot == 2 {
			rt.NeedS2Cast = false
			rng := op.targetRange()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				inRng := inCells(rng, ec) || (math.Abs(e.position[0]-op.cell[0]) <= 1.5 && math.Abs(e.position[1]-op.cell[1]) <= 1.5)
				if !inRng {
					continue
				}
				dmg := resolveDamage(curATK, "MAGIC", rt.Config.S2AtkScale, e.def(), e.res(), 0)
				if rt.Config.HasModuleX && rt.Config.ModBurnDmgScale > 1.0 && e.elemBursts[elemFire].active {
					dmg *= rt.Config.ModBurnDmgScale
				}
				dealt := e.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				// 将地面敌人牵引至自身位置
				if e.alive() && !e.spec.IsFlying {
					e.position = op.cell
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
