package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	yato2CharID    = "char_1029_yato2"
	yato2SourceKey = "yato2_1029_source"
	yato2ModuleXID = "uniequip_002_yato2"
	yato2ModuleYID = "uniequip_003_yato2"
)

func init() {
	core.RegisterImplementedOperator(yato2CharID, "麒麟R夜刀")
	registerOperatorHandler(yato2Handler{})
}

var yato2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		yato2ModuleXID: true,
		yato2ModuleYID: true,
	},
	TraitKeys: map[string]bool{
		"atk":                         true,
		"withdraw_cost_recover_ratio": true,
	},
	TalentKeys: map[string]bool{
		"atk":                  true,
		"attack@atk_scale_1":   true,
		"damage_up":            true,
		"duration":             true,
		"max_stack_cnt":        true,
		"respawn_time":         true,
		"yato2_e_002[atk].atk": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"attack_speed": true,
		},
		2: {
			"atk_scale":            true,
			"talent_scale":         true,
			"talent_scale_display": true,
			"taunt_level":          true,
		},
		3: {
			"atk_scale":     true,
			"dist_interval": true,
			"dist_unit":     true,
			"max_dist":      true,
			"min_dist":      true,
		},
	},
}

type Yato2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	Direction  string
	HasModuleX bool
	HasModuleY bool

	// Trait module overrides
	ModYAloneAtkPct float64 // 0.10

	// T1 双雷剑麒麟
	T1ArtsScale      float64 // 0.20 (modY 0.25)
	T1ModYRampStep   float64 // 0.05
	T1ModYMaxStack   int     // 10
	T1ModYFirstZeroR bool    // first retreat respawn time = 0

	// T2 鬼人强化状态
	T2AtkPct             float64 // 0.13 (P5+ 0.16, modX 0.15/0.18)
	T2AfterSkillDur      float64 // 10.0
	T2ModXExtraSkillAtkP float64 // 0.05 during skill

	// S1
	S1ASPD float64 // 100.0

	// S2
	S2AtkScale           float64 // 1.5
	S2TalentScaleDisplay float64 // 2.5
	S2TalentScale        float64 // 3.75
	S2TauntLevel         float64 // 1.0

	// S3
	S3AtkScale     float64 // 3.0
	S3MinDist      float64 // 2.0
	S3MaxDist      float64 // 5.0
	S3DistUnit     float64 // 0.3
	S3DistInterval float64 // 0.2
}

type Yato2Runtime struct {
	Config Yato2Config

	AloneBonus bool

	// T1 modY ramp & first-retreat 0s respawn
	T1ArtsStacks        int
	OrigRedeployTime    float64
	FirstRetreatUsed    bool

	// T2 post-skill 10s ATK window
	T2PostSkillRem float64

	// S1: track same-target swing count (every 3rd swing -> 6-hit)
	S1LastTarget     *enemy
	S1SameTargetSwng int
	S1LastSwingT     float64

	// S2 / S3 instant passive execution flags
	NeedS2Slashes bool
	NeedS3Dash    bool
}

func parseYato2Config(src *PluginSourceSpec) (Yato2Config, error) {
	if src == nil {
		return Yato2Config{}, fmt.Errorf("yato2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	modID := strings.TrimSpace(src.ModuleID)
	dir := src.Direction
	if dir == "" {
		dir = "Right"
	}
	cfg := Yato2Config{
		Elite:                src.Elite,
		Potential:            src.Potential,
		Slot:                 slot,
		SkillLevel:           src.SkillLevel,
		Direction:            dir,
		HasModuleX:           modID == yato2ModuleXID,
		HasModuleY:           modID == yato2ModuleYID,
		T1ArtsScale:          0.20,
		T2AtkPct:             0.13,
		T2AfterSkillDur:      10.0,
		S1ASPD:               100.0,
		S2AtkScale:           1.5,
		S2TalentScaleDisplay: 2.5,
		S2TalentScale:        3.75,
		S2TauntLevel:         1.0,
		S3AtkScale:           3.0,
		S3MinDist:            2.0,
		S3MaxDist:            5.0,
		S3DistUnit:           0.3,
		S3DistInterval:       0.2,
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.ModYAloneAtkPct = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["attack@atk_scale_1"]; ok && v > 0 {
			cfg.T1ArtsScale = v
		}
		if v, ok := nums["damage_up"]; ok && v > 0 {
			cfg.T1ModYRampStep = v
		}
		if v, ok := nums["max_stack_cnt"]; ok && v > 0 {
			cfg.T1ModYMaxStack = int(math.Round(v))
		}
		if v, ok := nums["respawn_time"]; ok && v == 0 {
			cfg.T1ModYFirstZeroR = true
		}
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T2AtkPct = v
		}
		if v, ok := nums["duration"]; ok && v > 0 {
			cfg.T2AfterSkillDur = v
		}
		if v, ok := nums["yato2_e_002[atk].atk"]; ok && v > 0 {
			cfg.T2ModXExtraSkillAtkP = v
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
			if v, ok := nums["attack_speed"]; ok && v > 0 {
				cfg.S1ASPD = v
			}
		case 2:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2AtkScale = v
			}
			if v, ok := nums["talent_scale_display"]; ok && v > 0 {
				cfg.S2TalentScaleDisplay = v
			}
			if v, ok := nums["talent_scale"]; ok && v > 0 {
				cfg.S2TalentScale = v
			}
			if v, ok := nums["taunt_level"]; ok && v != 0 {
				cfg.S2TauntLevel = v
			}
		case 3:
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3AtkScale = v
			}
			if v, ok := nums["min_dist"]; ok && v > 0 {
				cfg.S3MinDist = v
			}
			if v, ok := nums["max_dist"]; ok && v > 0 {
				cfg.S3MaxDist = v
			}
			if v, ok := nums["dist_unit"]; ok && v > 0 {
				cfg.S3DistUnit = v
			}
			if v, ok := nums["dist_interval"]; ok && v > 0 {
				cfg.S3DistInterval = v
			}
		}
	}
	return cfg, nil
}

type yato2Handler struct{}

func (yato2Handler) CharID() string { return yato2CharID }

func (yato2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseYato2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, yato2SourceKey, src)
}

func (yato2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, yato2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseYato2Config(src)
	if err != nil {
		return err
	}
	if sk != nil {
		sk.Passive = true
		if sk.Duration <= 0 {
			switch cfg.Slot {
			case 1:
				sk.Duration = 20.0
			case 2:
				sk.Duration = 3.2
			case 3:
				sk.Duration = 2.5
			}
		}
	}
	return nil
}

func (yato2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, yato2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, yato2ClaimSpec), true
}

func (yato2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, yato2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, yato2ClaimSpec)
}

func (yato2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, yato2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, yato2ClaimSpec)
}

func (yato2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, yato2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("yato2: missing %s", yato2SourceKey)
	}
	cfg, err := parseYato2Config(src)
	if err != nil {
		return err
	}
	prevRT, hadPrev := getOperatorState[Yato2Runtime](op)
	rt := &Yato2Runtime{
		Config:           cfg,
		OrigRedeployTime: op.spec.RedeployTime,
		S1LastSwingT:     -1,
	}
	if hadPrev && prevRT != nil {
		rt.FirstRetreatUsed = prevRT.FirstRetreatUsed
		if prevRT.OrigRedeployTime > 0 && op.spec.RedeployTime == 0 {
			op.spec.RedeployTime = prevRT.OrigRedeployTime
			rt.OrigRedeployTime = prevRT.OrigRedeployTime
		}
	}
	if cfg.Slot == 2 {
		rt.NeedS2Slashes = true
	} else if cfg.Slot == 3 {
		rt.NeedS3Dash = true
	}
	setOperatorState(op, rt)
	return nil
}

func (yato2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Yato2Runtime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 2:
		rt.NeedS2Slashes = true
	case 3:
		rt.NeedS3Dash = true
	}
}

func (yato2Handler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[Yato2Runtime](op)
	if !ok {
		return
	}
	if rt.Config.Elite >= 2 && rt.Config.T2AfterSkillDur > 0 {
		rt.T2PostSkillRem = rt.Config.T2AfterSkillDur
	}
}

func (yato2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Yato2Runtime](op)
	if !ok {
		return
	}
	// ModY: first retreat respawn time set to 0
	if rt.Config.HasModuleY && rt.Config.T1ModYFirstZeroR && !rt.FirstRetreatUsed {
		rt.FirstRetreatUsed = true
		op.spec.RedeployTime = 0
	}
	rt.T1ArtsStacks = 0
	rt.T2PostSkillRem = 0
	rt.S1LastTarget = nil
	rt.S1SameTargetSwng = 0
}

// T2「鬼人强化状态」：技能期间及结束后 10s 攻击力 +13%/16%（modX +15%/18%，技能期间额外 +5%）；modY 周围无友方 +10%。
func (yato2Handler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Yato2Runtime](o)
	if !ok {
		return cur
	}
	extra := 0.0
	if rt.Config.Elite >= 2 && (o.skillActive || rt.T2PostSkillRem > 0) {
		pct := rt.Config.T2AtkPct
		if o.skillActive && rt.Config.HasModuleX && rt.Config.T2ModXExtraSkillAtkP > 0 {
			pct += rt.Config.T2ModXExtraSkillAtkP
		}
		extra += o.spec.ATK * pct
	}
	if rt.Config.HasModuleY && rt.AloneBonus && rt.Config.ModYAloneAtkPct > 0 {
		extra += o.spec.ATK * rt.Config.ModYAloneAtkPct
	}
	return cur + extra
}

// S2「乱舞」：技能期间嘲讽等级 +1。
func (yato2Handler) ModifyTauntLevel(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[Yato2Runtime](o)
	if !ok || rt.Config.Slot != 2 {
		return cur
	}
	return cur + rt.Config.S2TauntLevel
}

// S1「鬼人化」：攻击变为 2 连击，对同一目标每第 3 次攻击变为 6 连击。
func (yato2Handler) HitCount(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[Yato2Runtime](o)
	if !ok || rt.Config.Slot != 1 {
		return 0, false
	}
	if rt.S1LastTarget != nil && rt.S1LastTarget.alive() && (rt.S1SameTargetSwng+1)%3 == 0 {
		return 6, true
	}
	return 2, true
}

func yato2RecordKill(e *enemy, t float64, verdict *Verdict) {
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
}

func (rt *Yato2Runtime) applyT1ArtsHit(op *operator, target *enemy, talentScale, t float64, verdict *Verdict) float64 {
	if op == nil || target == nil || !target.alive() || rt.Config.T1ArtsScale <= 0 {
		return 0
	}
	rampMul := 1.0
	if rt.Config.HasModuleY && rt.Config.T1ModYRampStep > 0 && rt.T1ArtsStacks > 0 {
		rampMul += float64(rt.T1ArtsStacks) * rt.Config.T1ModYRampStep
	}
	artsScale := rt.Config.T1ArtsScale * talentScale * rampMul
	dmg := resolveDamage(op.atk(), "MAGIC", artsScale, target.def(), target.res(), 0)
	dealt := target.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
	}
	if rt.Config.HasModuleY && rt.Config.T1ModYMaxStack > 0 && rt.T1ArtsStacks < rt.Config.T1ModYMaxStack {
		rt.T1ArtsStacks++
	}
	yato2RecordKill(target, t, verdict)
	return dealt
}

// T1「双雷剑麒麟」：每次攻击附加 20%（modY 25%，叠层最高 +50%）ATK 法术伤害；并追踪 S1 同目标连击计数。
func (yato2Handler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() {
		return
	}
	rt, ok := getOperatorState[Yato2Runtime](op)
	if !ok {
		return
	}
	rt.applyT1ArtsHit(op, target, 1.0, t, verdict)

	if op.skillActive && rt.Config.Slot == 1 && math.Abs(t-rt.S1LastSwingT) > 1e-9 {
		rt.S1LastSwingT = t
		if rt.S1LastTarget == target {
			rt.S1SameTargetSwng++
		} else {
			rt.S1LastTarget = target
			rt.S1SameTargetSwng = 1
		}
	}
}

func yato2DirVec(dir string) (float64, float64) {
	switch strings.ToLower(strings.TrimSpace(dir)) {
	case "left":
		return -1, 0
	case "up":
		return 0, 1
	case "down":
		return 0, -1
	default:
		return 1, 0
	}
}

func (yato2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != yato2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Yato2Runtime](op)
		if !ok {
			continue
		}

		// 模组 Y：检查周围 8 格是否无其他友方干员
		if rt.Config.HasModuleY {
			alone := true
			px := math.RoundToEven(op.cell[0])
			py := math.RoundToEven(op.cell[1])
			for _, ally := range ops {
				if ally == nil || ally == op || !ally.alive() {
					continue
				}
				if math.Abs(math.RoundToEven(ally.cell[0])-px) <= 1 && math.Abs(math.RoundToEven(ally.cell[1])-py) <= 1 {
					alone = false
					break
				}
			}
			rt.AloneBonus = alone
		}

		// 推进 T2 技能结束后 10s 强化窗口
		if !op.skillActive && rt.T2PostSkillRem > 0 {
			rt.T2PostSkillRem = math.Max(0, rt.T2PostSkillRem-dt)
		}

		// S2「乱舞」：对身前 1 格内所有敌人连续造成 16 次 150% ATK 物理斩击，且 T1 提升至 2.5 倍
		if rt.NeedS2Slashes && rt.Config.Slot == 2 {
			rt.NeedS2Slashes = false
			dx, dy := yato2DirVec(rt.Config.Direction)
			frontCell := [2]int{int(math.RoundToEven(op.cell[0] + dx)), int(math.RoundToEven(op.cell[1] + dy))}
			selfCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
			var targets []*enemy
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.spec.IsFlying {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if ec == frontCell || ec == selfCell || inCells(op.targetRange(), ec) {
					targets = append(targets, e)
				}
			}
			curATK := op.atk()
			tScale := rt.Config.S2TalentScaleDisplay
			if tScale <= 0 {
				tScale = 2.5
			}
			for slash := 0; slash < 16; slash++ {
				for _, e := range targets {
					if !e.alive() {
						continue
					}
					dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.S2AtkScale, e.def(), e.res(), 0)
					dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					yato2RecordKill(e, t, verdict)
					if e.alive() {
						rt.applyT1ArtsHit(op, e, tScale, t, verdict)
					}
				}
			}
		}

		// S3「空中回旋乱舞」：向前突进 2..5 格（每命中 1 名敌人延伸 +0.3 格），对沿途所有敌人（含空中）造成 300% ATK 物理群伤 + T1 法伤
		if rt.NeedS3Dash && rt.Config.Slot == 3 {
			rt.NeedS3Dash = false
			dx, dy := yato2DirVec(rt.Config.Direction)
			dist := rt.Config.S3MinDist
			if dist <= 0 {
				dist = 2.0
			}
			maxDist := rt.Config.S3MaxDist
			if maxDist < dist {
				maxDist = 5.0
			}
			hitSet := map[*enemy]bool{}
			curATK := op.atk()
			for {
				hitNew := false
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || hitSet[e] {
						continue
					}
					rx := e.position[0] - op.cell[0]
					ry := e.position[1] - op.cell[1]
					proj := rx*dx + ry*dy
					perp := math.Abs(rx*(-dy) + ry*dx)
					if proj >= -0.5 && proj <= dist+0.5 && perp <= 1.1 {
						hitSet[e] = true
						hitNew = true
						if rt.Config.S3DistUnit > 0 {
							dist = math.Min(maxDist, dist+rt.Config.S3DistUnit)
						}
						dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.S3AtkScale, e.def(), e.res(), 0)
						dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
						if dealt > 0 && verdict != nil {
							verdict.DamageDealt += dealt
						}
						yato2RecordKill(e, t, verdict)
						if e.alive() {
							rt.applyT1ArtsHit(op, e, 1.0, t, verdict)
						}
					}
				}
				if !hitNew {
					break
				}
			}
		}
	}
}
