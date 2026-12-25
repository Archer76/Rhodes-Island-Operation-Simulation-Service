package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	inesCharID    = "char_4087_ines"
	inesSourceKey = "ines_4087_source"
	inesModuleXID = "uniequip_002_ines"
)

func init() {
	core.RegisterImplementedOperator(inesCharID, "伊内丝")
	registerOperatorHandler(inesHandler{})
}

var inesClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		inesModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"respawn_time": true,
		"runtime_cost": true,
	},
	TalentKeys: map[string]bool{
		"duration":      true,
		"move_speed":    true,
		"runtime_cost":  true,
		"steal_atk":     true,
		"steal_atk_max": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"bleed_atk_scale": true,
			"bleed_duration":  true,
			"cost":            true,
		},
		2: {
			"atk":                        true,
			"attack@steal_atk_speed":     true,
			"attack@steal_atk_speed_max": true,
			"cost":                       true,
		},
		3: {
			"atk":              true,
			"atk_scale":        true,
			"cost":             true,
			"max_target":       true,
			"projectile_range": true,
		},
	},
}

type InesConfig struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleX bool

	T1StealAtk    float64 // 90 (P5+ 100, mod 110/120)
	T1StealAtkMax float64 // 18000 / 20000
	T1BindDur     float64 // 5.0
	T2MoveSpeed   float64 // -0.3

	S1BleedScale float64 // 0.8
	S1BleedDur   float64 // 3.0
	S1Cost       float64 // 2.0

	S2AtkPct      float64 // 1.1
	S2Cost        float64 // 1.0
	S2StealASPD   float64 // 7.0
	S2StealASPDMx float64 // 70.0

	S3AtkPct     float64 // 1.6
	S3AtkScale   float64 // 2.0
	S3Cost       float64 // 1.0
	S3MaxTarget  int     // 6
	S3ProjRange  float64 // 1.4
}

type inesDoT struct {
	rem       float64
	dps       float64
	tickAccum float64
}

type InesRuntime struct {
	Config InesConfig

	// T1: enemy -> stolen ATK amount
	StolenFrom    map[*enemy]float64
	StolenByIndex map[int]float64
	EnemyBaseATK  map[int]float64

	// T2: enemy -> applied move speed delta (negative)
	T2Slowed map[*enemy]float64

	// S1: armed on skill trigger, DoTs active on enemies
	S1Armed bool
	S1DoTs  map[*enemy]*inesDoT

	// S2: stolen ASPD during skill
	S2StolenASPD float64

	// S3: shadow recall pending on deploy / passive activate
	NeedS3Recall bool

	// DP pending to emit via OperatorCostGenerator
	PendingCost float64
}

func parseInesConfig(src *PluginSourceSpec) (InesConfig, error) {
	if src == nil {
		return InesConfig{}, fmt.Errorf("ines: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	cfg := InesConfig{
		Elite:         src.Elite,
		Potential:     src.Potential,
		Slot:          slot,
		SkillLevel:    src.SkillLevel,
		HasModuleX:    strings.TrimSpace(src.ModuleID) == inesModuleXID,
		T1StealAtk:    90,
		T1StealAtkMax: 18000,
		T1BindDur:     5.0,
		T2MoveSpeed:   -0.3,
		S1BleedScale:  0.8,
		S1BleedDur:    3.0,
		S1Cost:        2.0,
		S2AtkPct:      1.1,
		S2Cost:        1.0,
		S2StealASPD:   7.0,
		S2StealASPDMx: 70.0,
		S3AtkPct:      1.6,
		S3AtkScale:    2.0,
		S3Cost:        1.0,
		S3MaxTarget:   6,
		S3ProjRange:   1.4,
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["steal_atk"]; ok && v > 0 {
			cfg.T1StealAtk = v
		}
		if v, ok := nums["steal_atk_max"]; ok && v > 0 {
			cfg.T1StealAtkMax = v
		}
		if v, ok := nums["duration"]; ok && v > 0 {
			cfg.T1BindDur = v
		}
		if v, ok := nums["move_speed"]; ok && v != 0 {
			cfg.T2MoveSpeed = v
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
			if v, ok := nums["bleed_atk_scale"]; ok && v > 0 {
				cfg.S1BleedScale = v
			}
			if v, ok := nums["bleed_duration"]; ok && v > 0 {
				cfg.S1BleedDur = v
			}
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S1Cost = v
			}
		case 2:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S2AtkPct = v
			}
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S2Cost = v
			}
			if v, ok := nums["attack@steal_atk_speed"]; ok && v > 0 {
				cfg.S2StealASPD = v
			}
			if v, ok := nums["attack@steal_atk_speed_max"]; ok && v > 0 {
				cfg.S2StealASPDMx = v
			}
		case 3:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S3AtkPct = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3AtkScale = v
			}
			if v, ok := nums["cost"]; ok && v > 0 {
				cfg.S3Cost = v
			}
			if v, ok := nums["max_target"]; ok && v > 0 {
				cfg.S3MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["projectile_range"]; ok && v > 0 {
				cfg.S3ProjRange = v
			}
		}
	}
	return cfg, nil
}

type inesHandler struct{}

func (inesHandler) CharID() string { return inesCharID }

func (inesHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseInesConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, inesSourceKey, src)
}

func (inesHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, inesSourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseInesConfig(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 1:
		if sk != nil {
			sk.AutoTrigger = true
			sk.Duration = 0
		}
	case 3:
		if sk != nil {
			sk.Passive = true
			if sk.Duration <= 0 {
				sk.Duration = 16.0
			}
		}
	}
	return nil
}

func (inesHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, inesSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, inesClaimSpec), true
}

func (inesHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, inesSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, inesClaimSpec)
}

func (inesHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, inesSourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, inesClaimSpec)
}

func (inesHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, inesSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("ines: missing %s", inesSourceKey)
	}
	cfg, err := parseInesConfig(src)
	if err != nil {
		return err
	}
	rt := &InesRuntime{
		Config:        cfg,
		StolenFrom:    map[*enemy]float64{},
		StolenByIndex: map[int]float64{},
		EnemyBaseATK:  map[int]float64{},
		T2Slowed:      map[*enemy]float64{},
		S1DoTs:        map[*enemy]*inesDoT{},
	}
	if cfg.Slot == 3 {
		rt.NeedS3Recall = true
	}
	setOperatorState(op, rt)
	return nil
}

func (inesHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[InesRuntime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 1:
		rt.S1Armed = true
	case 2:
		rt.S2StolenASPD = 0
	case 3:
		rt.NeedS3Recall = true
	}
}

func (inesHandler) OnSkillDeactivate(op *operator) {
	rt, ok := getOperatorState[InesRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.S2StolenASPD = 0
	}
}

func (inesHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[InesRuntime](op)
	if !ok {
		return
	}
	for e, delta := range rt.T2Slowed {
		if e != nil {
			e.logosMoveDown -= delta
		}
	}
	rt.T2Slowed = map[*enemy]float64{}
	rt.StolenFrom = map[*enemy]float64{}
	rt.StolenByIndex = map[int]float64{}
	rt.EnemyBaseATK = map[int]float64{}
	rt.S2StolenASPD = 0
}

func (rt *InesRuntime) totalStolenATK() float64 {
	sum := 0.0
	for e, v := range rt.StolenFrom {
		if e != nil && e.alive() && !e.leaked && !e.offMap {
			sum += v
		}
	}
	if rt.Config.T1StealAtkMax > 0 && sum > rt.Config.T1StealAtkMax {
		return rt.Config.T1StealAtkMax
	}
	return sum
}

func (rt *InesRuntime) applyT1FirstHit(target *enemy) {
	if target == nil || !target.alive() {
		return
	}
	if _, already := rt.StolenFrom[target]; already {
		return
	}
	if rt.Config.T1BindDur > 0 {
		target.applyBind(rt.Config.T1BindDur)
	}
	steal := rt.Config.T1StealAtk
	if steal > 0 {
		curTotal := rt.totalStolenATK()
		if rt.Config.T1StealAtkMax > 0 && curTotal+steal > rt.Config.T1StealAtkMax {
			steal = math.Max(0, rt.Config.T1StealAtkMax-curTotal)
		}
		if steal > 0 {
			rt.StolenFrom[target] = steal
			rt.StolenByIndex[target.index] = steal
			rt.EnemyBaseATK[target.index] = target.spec.ATK
		}
	}
}

// T1「影织」：从命中敌人处偷取的攻击力加成。
func (inesHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[InesRuntime](o)
	if !ok {
		return cur
	}
	return cur + rt.totalStolenATK()
}

// T1「影织」：被偷取攻击力的敌人攻击力降低。
func (inesHandler) EnemyAtkModifierFor(op *operator, enemyIndex int) float64 {
	if op == nil || !op.alive() {
		return 0
	}
	rt, ok := getOperatorState[InesRuntime](op)
	if !ok {
		return 0
	}
	stolen, ok := rt.StolenByIndex[enemyIndex]
	if !ok || stolen <= 0 {
		return 0
	}
	baseATK := rt.EnemyBaseATK[enemyIndex]
	if baseATK <= 0 {
		return 0
	}
	ratio := -stolen / baseATK
	if ratio < -0.95 {
		ratio = -0.95
	}
	return ratio
}

// S2「暗夜无明」：技能期间获得隐匿（迷彩）效果。
func (inesHandler) HasCamouflage(o *operator) bool {
	if o == nil || !o.alive() || !o.skillActive {
		return false
	}
	rt, ok := getOperatorState[InesRuntime](o)
	if !ok {
		return false
	}
	return rt.Config.Slot == 2
}

// S2「暗夜无明」：每次攻击偷取攻速折算到攻击间隔。
func (inesHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() || !o.skillActive {
		return cur
	}
	rt, ok := getOperatorState[InesRuntime](o)
	if !ok || rt.Config.Slot != 2 || rt.S2StolenASPD <= 0 {
		return cur
	}
	return cur * 100.0 / math.Max(aspdMin, 100.0+rt.S2StolenASPD)
}

func (inesHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() {
		return
	}
	rt, ok := getOperatorState[InesRuntime](op)
	if !ok {
		return
	}
	// T1 首次命中束缚 + 偷攻
	rt.applyT1FirstHit(target)

	// S1 淬影：强力击附带 3s 80% ATK/s 法术持续伤害 + 2 DP
	if rt.Config.Slot == 1 && rt.S1Armed {
		rt.S1Armed = false
		rt.PendingCost += rt.Config.S1Cost
		if target.alive() && rt.Config.S1BleedDur > 0 && rt.Config.S1BleedScale > 0 {
			rt.S1DoTs[target] = &inesDoT{
				rem:       rt.Config.S1BleedDur,
				dps:       op.atk() * rt.Config.S1BleedScale,
				tickAccum: 0,
			}
		}
	}

	// S2 暗夜无明：每次攻击 +1 DP 并偷取 +7 ASPD（上限 70）
	if op.skillActive && rt.Config.Slot == 2 {
		rt.PendingCost += rt.Config.S2Cost
		if rt.S2StolenASPD < rt.Config.S2StealASPDMx {
			rt.S2StolenASPD = math.Min(rt.Config.S2StealASPDMx, rt.S2StolenASPD+rt.Config.S2StealASPD)
		}
	}

	// S3 孤影归途：技能期间每次命中敌人 +1 DP
	if op.skillActive && rt.Config.Slot == 3 {
		rt.PendingCost += rt.Config.S3Cost
	}
}

func (inesHandler) GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64 {
	total := 0.0
	for _, op := range ops {
		if op == nil || op.spec.CharID != inesCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[InesRuntime](op)
		if !ok {
			continue
		}
		if rt.PendingCost > 0 {
			total += rt.PendingCost
			rt.PendingCost = 0
		}
	}
	return total
}

func (inesHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != inesCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[InesRuntime](op)
		if !ok {
			continue
		}

		// 清理已死亡敌人的偷攻记录
		for e := range rt.StolenFrom {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(rt.StolenFrom, e)
				if e != nil {
					delete(rt.StolenByIndex, e.index)
					delete(rt.EnemyBaseATK, e.index)
				}
			}
		}

		// T2「影哨」：攻击范围内敌人失去隐匿且移速 -30%
		if rt.Config.Elite >= 2 {
			rng := op.targetRange()
			inRangeSet := map[*enemy]bool{}
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) {
					inRangeSet[e] = true
					e.antiStealth = true
					if e.antiStealthTimer < 0.25 {
						e.antiStealthTimer = 0.25
					}
					if _, slowed := rt.T2Slowed[e]; !slowed && rt.Config.T2MoveSpeed != 0 {
						e.logosMoveDown += rt.Config.T2MoveSpeed
						rt.T2Slowed[e] = rt.Config.T2MoveSpeed
					}
				}
			}
			for e, delta := range rt.T2Slowed {
				if !inRangeSet[e] {
					if e != nil {
						e.logosMoveDown -= delta
					}
					delete(rt.T2Slowed, e)
				}
			}
		}

		// S3 部署收回影哨：对最多 6 名敌人造成 200% ATK 物理伤害，每命中 1 名 +1 DP 并触发 T1
		if rt.NeedS3Recall && rt.Config.Slot == 3 {
			rt.NeedS3Recall = false
			var candidates []*enemy
			rng := op.targetRange()
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(rng, ec) || math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= 3.5 {
					candidates = append(candidates, e)
				}
			}
			// 按进度降序取最多 max_target 个目标
			for i := 0; i < len(candidates); i++ {
				for j := i + 1; j < len(candidates); j++ {
					if candidates[j].progress > candidates[i].progress {
						candidates[i], candidates[j] = candidates[j], candidates[i]
					}
				}
			}
			maxT := rt.Config.S3MaxTarget
			if maxT <= 0 {
				maxT = 6
			}
			if len(candidates) > maxT {
				candidates = candidates[:maxT]
			}
			curATK := op.atk()
			for _, e := range candidates {
				dmg := resolveDamage(curATK, "PHYSICAL", rt.Config.S3AtkScale, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "PHYSICAL", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				rt.applyT1FirstHit(e)
				rt.PendingCost += rt.Config.S3Cost
				if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
					e.deathTime = t
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
					}
				}
			}
		}

		// S1 持续法术伤害推进（每秒结算一次）
		for e, dot := range rt.S1DoTs {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(rt.S1DoTs, e)
				continue
			}
			step := math.Min(dt, dot.rem)
			dot.rem -= step
			dot.tickAccum += step
			for dot.tickAccum+1e-9 >= 1.0 {
				dot.tickAccum -= 1.0
				dmg := resolveDamage(dot.dps, "MAGIC", 1.0, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "MAGIC", op, false)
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
			if dot.rem <= 1e-9 {
				delete(rt.S1DoTs, e)
			}
		}
	}
}
