package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	hboundCharID    = "char_4232_hbound"
	hboundSourceKey = "hbound_4232_source"
	hboundModuleID  = "uniequip_002_hbound"
)

type hboundHandler struct{}

func init() {
	core.RegisterImplementedOperator(hboundCharID, "旅骨")
	registerOperatorHandler(hboundHandler{})
}

func (hboundHandler) CharID() string { return hboundCharID }

var hboundClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{
		hboundModuleID: true,
	},
	TraitKeys: map[string]bool{},
	TalentKeys: map[string]bool{
		"hitrate":             true,
		"heavy_hitrate":       true,
		"value":               true,
		"sp_recovery_per_sec": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk_scale":             true,
			"interval":              true,
			"move_speed":            true,
			"projectile_delay_time": true,
			"projectile_range":      true,
		},
		2: {
			"atk_scale":             true,
			"heavy_atk_scale":       true,
			"interval":              true,
			"move_speed":            true,
			"projectile_delay_time": true,
			"projectile_range":      true,
			"value":                 true,
		},
	},
}

type hboundConfig struct {
	Elite       int
	Level       int
	Potential   int
	Slot        int
	SkillLevel  int
	ModuleID    string
	ModuleLevel int

	// 天赋「潜水作业」：使自身炼金单元影响范围内地面敌人的物理和法术命中率降低；重量 >= value 时改为 heavy_hitrate
	HasTalent          bool
	TalentHitRate      float64 // 负数，如 -0.05 ~ -0.15
	TalentHeavyHitRate float64 // 负数，如 -0.09 ~ -0.20
	TalentWeightThresh float64 // 3.0

	// 模组「看不见的大海」(uniequip_002_hbound)：场上存在炼金单元时，技力自然恢复速度 +0.1/秒
	ModSPPerSec float64

	// S1「触礁」/ S2「座浅」炼金单元参数
	UnitDuration      float64 // projectile_delay_time (S1: 8~10s, S2: 30~35s)
	UnitRadius        float64 // projectile_range (S1: 1.5, S2: 2.0)
	UnitInterval      float64 // interval (1.0s)
	UnitAtkScale      float64 // atk_scale
	UnitHeavyAtkScale float64 // heavy_atk_scale (S2 额外法伤倍率)
	UnitMoveSpeed     float64 // move_speed (负数，S1 全地面敌人，S2 仅重量 >= value 敌人)
	UnitWeightThresh  float64 // value (S2: 3.0)

	WalkableCells        [][2]int
	DeployableMeleeCells [][2]int
}

type hboundAlchemyUnit struct {
	slot          int
	pos           [2]float64
	radius        float64
	remaining     float64
	interval      float64
	tickTimer     float64
	atkScale      float64
	heavyAtkScale float64
	moveSpeed     float64
	weightThresh  float64
}

type hboundRuntime struct {
	cfg   hboundConfig
	units []*hboundAlchemyUnit
}

func hboundDecode(s *PluginSourceSpec) (*hboundConfig, error) {
	invalid := fmt.Errorf("invalid Hbound skill, talent, or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != hboundCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil {
		return nil, invalid
	}
	if s.OperatorSkill.ID != fmt.Sprintf("skchr_hbound_%d", s.Slot) || s.SkillID != s.OperatorSkill.ID {
		return nil, invalid
	}
	if s.ModuleID != "" {
		if s.ModuleID != hboundModuleID || s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 {
			return nil, invalid
		}
	} else if s.ModuleLevel != 0 {
		return nil, invalid
	}

	cfg := &hboundConfig{
		Elite:                s.Elite,
		Level:                s.Level,
		Potential:            s.Potential,
		Slot:                 s.Slot,
		SkillLevel:           s.SkillLevel,
		ModuleID:             s.ModuleID,
		ModuleLevel:          s.ModuleLevel,
		WalkableCells:        append([][2]int(nil), s.WalkableCells...),
		DeployableMeleeCells: append([][2]int(nil), s.DeployableMeleeCells...),
	}

	// 1. 基础天赋「潜水作业」（精一解锁）
	for _, tal := range s.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["hitrate"]; ok {
			cfg.HasTalent = true
			cfg.TalentHitRate = v
		}
		if v, ok := nums["heavy_hitrate"]; ok {
			cfg.HasTalent = true
			cfg.TalentHeavyHitRate = v
		}
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.TalentWeightThresh = v
		}
	}
	// 2. 模组覆写（Lv1-3 追加 sp_recovery_per_sec；Lv2-3 强化 hitrate / heavy_hitrate）
	for _, mTal := range s.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mTal)
		if v, ok := nums["sp_recovery_per_sec"]; ok && v > 0 {
			cfg.ModSPPerSec = v
		}
		if v, ok := nums["hitrate"]; ok {
			cfg.HasTalent = true
			cfg.TalentHitRate = v
		}
		if v, ok := nums["heavy_hitrate"]; ok {
			cfg.HasTalent = true
			cfg.TalentHeavyHitRate = v
		}
		if v, ok := nums["value"]; ok && v > 0 {
			cfg.TalentWeightThresh = v
		}
	}

	if s.Elite >= 1 {
		if !cfg.HasTalent || cfg.TalentHitRate >= 0 || cfg.TalentHeavyHitRate >= 0 || cfg.TalentWeightThresh <= 0 {
			return nil, invalid
		}
	}
	if s.ModuleID != "" && cfg.ModSPPerSec <= 0 {
		return nil, invalid
	}

	// 3. 技能黑板（S1 / S2 全等级 Lv1-10）
	skNums, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	cfg.UnitDuration = skNums["projectile_delay_time"]
	cfg.UnitRadius = skNums["projectile_range"]
	cfg.UnitInterval = skNums["interval"]
	cfg.UnitAtkScale = skNums["atk_scale"]
	cfg.UnitMoveSpeed = skNums["move_speed"]
	if cfg.UnitDuration <= 0 || cfg.UnitRadius <= 0 || cfg.UnitInterval <= 0 || cfg.UnitAtkScale <= 0 || cfg.UnitMoveSpeed >= 0 {
		return nil, invalid
	}
	if s.Slot == 2 {
		cfg.UnitHeavyAtkScale = skNums["heavy_atk_scale"]
		cfg.UnitWeightThresh = skNums["value"]
		if cfg.UnitHeavyAtkScale <= 0 || cfg.UnitWeightThresh <= 0 {
			return nil, invalid
		}
	}
	return cfg, nil
}

func (hboundHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := hboundDecode(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, hboundSourceKey, src)
}

func (hboundHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, _ *Profile) error {
	src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, hboundSourceKey)
	if err != nil {
		return err
	}
	if _, err := hboundDecode(src); err != nil {
		return err
	}
	// 旅骨 S1 / S2 均为瞬发投掷炼金单元（gamedata duration=-1.0），非无限持续技能
	if sk != nil {
		sk.Infinite = false
		sk.Duration = 0
	}
	return nil
}

func hboundGaps(s *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, instance, skillActivates, hboundClaim)
	}
	if _, err := hboundDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "hbound.invalid_source",
			CharID:   hboundCharID,
			Operator: name,
			Instance: instance,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (hboundHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, hboundSourceKey)
	return hboundGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (hboundHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, hboundSourceKey)
	return hboundGaps(src, op.Name, instance, op.Skill != nil)
}

func (h hboundHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (hboundHandler) OnDeploy(op *operator, spec *Spec, _ float64, _ *Verdict) error {
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, hboundSourceKey)
	if err != nil {
		return err
	}
	cfg, err := hboundDecode(src)
	if err != nil {
		return err
	}
	if spec != nil && len(spec.WalkableCells) > 0 && len(cfg.WalkableCells) == 0 {
		cfg.WalkableCells = append([][2]int(nil), spec.WalkableCells...)
	}
	setOperatorState(op, &hboundRuntime{
		cfg: *cfg,
	})
	return nil
}

func hboundEnemyLiveGround(e *enemy) bool {
	return e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() && !e.spec.IsFlying
}

func (u *hboundAlchemyUnit) contains(e *enemy) bool {
	if u == nil || !hboundEnemyLiveGround(e) {
		return false
	}
	dist := math.Hypot(e.position[0]-u.pos[0], e.position[1]-u.pos[1])
	return dist <= u.radius+1e-9
}

func hboundPickLandingPos(op *operator, rt *hboundRuntime, t float64) [2]float64 {
	// 1. 优先向攻击范围内符合优先级的地面敌人所在位置投掷炼金单元
	if op.sim != nil && op.sim.enemies != nil {
		var groundEnemies []*enemy
		for _, e := range *op.sim.enemies {
			if hboundEnemyLiveGround(e) {
				groundEnemies = append(groundEnemies, e)
			}
		}
		if len(groundEnemies) > 0 {
			if picked := pickTargets(op, groundEnemies, 1, t); len(picked) > 0 {
				return picked[0].position
			}
		}
	}

	// 2. 若范围内暂无地面敌人，择优落于攻击范围内的可通行地面格
	rng := op.targetRange()
	selfCell := cellOf(op.cell)
	var cands [][2]int
	for _, c := range rng {
		if len(rt.cfg.WalkableCells) > 0 {
			if inCells(rt.cfg.WalkableCells, c) {
				cands = append(cands, c)
			}
		} else if len(rt.cfg.DeployableMeleeCells) > 0 {
			if inCells(rt.cfg.DeployableMeleeCells, c) {
				cands = append(cands, c)
			}
		} else if c != selfCell {
			cands = append(cands, c)
		}
	}
	if len(cands) > 0 {
		sort.Slice(cands, func(i, j int) bool {
			di := math.Hypot(float64(cands[i][0])-op.cell[0], float64(cands[i][1])-op.cell[1])
			dj := math.Hypot(float64(cands[j][0])-op.cell[0], float64(cands[j][1])-op.cell[1])
			if di != dj {
				return di < dj
			}
			if cands[i][0] != cands[j][0] {
				return cands[i][0] < cands[j][0]
			}
			return cands[i][1] < cands[j][1]
		})
		return [2]float64{float64(cands[0][0]), float64(cands[0][1])}
	}
	if len(rng) > 0 {
		return [2]float64{float64(rng[0][0]), float64(rng[0][1])}
	}
	return op.cell
}

func (hboundHandler) OnSkillActivate(op *operator, t float64, _ bool, _ *Verdict) {
	rt, ok := getOperatorState[hboundRuntime](op)
	if !ok {
		return
	}
	pos := hboundPickLandingPos(op, rt, t)
	unit := &hboundAlchemyUnit{
		slot:          rt.cfg.Slot,
		pos:           pos,
		radius:        rt.cfg.UnitRadius,
		remaining:     rt.cfg.UnitDuration,
		interval:      rt.cfg.UnitInterval,
		tickTimer:     0,
		atkScale:      rt.cfg.UnitAtkScale,
		heavyAtkScale: rt.cfg.UnitHeavyAtkScale,
		moveSpeed:     rt.cfg.UnitMoveSpeed,
		weightThresh:  rt.cfg.UnitWeightThresh,
	}
	rt.units = append(rt.units, unit)
	if traceOn {
		trace("HBOUND-ALCHEMY t=%.4f op=%s slot=%d pos=%.2f,%.2f radius=%.2f dur=%.2f activeUnits=%d",
			t, op.spec.Name, unit.slot, pos[0], pos[1], unit.radius, unit.remaining, len(rt.units))
	}
}

func (hboundHandler) OnExit(op *operator, _ float64, _ *Verdict) {
	if op.skillActive {
		deactivate(op)
	}
	if rt, ok := getOperatorState[hboundRuntime](op); ok {
		rt.units = nil
	}
	setOperatorState(op, nil)
}

func (hboundHandler) ModifySPRate(op *operator, curRate float64) float64 {
	if op == nil || !op.alive() {
		return curRate
	}
	rt, ok := getOperatorState[hboundRuntime](op)
	if !ok || rt.cfg.ModSPPerSec <= 0 {
		return curRate
	}
	if len(rt.units) > 0 {
		return curRate + rt.cfg.ModSPPerSec
	}
	return curRate
}

func (hboundHandler) EnemyMoveSpeedDeltaFor(op *operator, e *enemy) float64 {
	if op == nil || !op.alive() || !hboundEnemyLiveGround(e) {
		return 0
	}
	rt, ok := getOperatorState[hboundRuntime](op)
	if !ok || len(rt.units) == 0 {
		return 0
	}
	best := 0.0
	for _, u := range rt.units {
		if !u.contains(e) {
			continue
		}
		if u.slot == 2 && e.weight() < u.weightThresh {
			continue
		}
		if u.moveSpeed < best {
			best = u.moveSpeed
		}
	}
	return best
}

func (hboundHandler) EnemyHitRateDeltaFor(op *operator, attacker *enemy, dmgType string) float64 {
	if op == nil || !op.alive() || !hboundEnemyLiveGround(attacker) {
		return 0
	}
	if dmgType != "PHYSICAL" && dmgType != "MAGIC" {
		return 0
	}
	rt, ok := getOperatorState[hboundRuntime](op)
	if !ok || !rt.cfg.HasTalent || len(rt.units) == 0 {
		return 0
	}
	inUnit := false
	for _, u := range rt.units {
		if u.contains(attacker) {
			inUnit = true
			break
		}
	}
	if !inUnit {
		return 0
	}
	if attacker.weight() >= rt.cfg.TalentWeightThresh {
		return rt.cfg.TalentHeavyHitRate
	}
	return rt.cfg.TalentHitRate
}

func (hboundHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != hboundCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[hboundRuntime](op)
		if !ok || len(rt.units) == 0 {
			continue
		}
		atk := op.atk()
		live := rt.units[:0]
		for _, u := range rt.units {
			u.remaining -= dt
			u.tickTimer += dt
			for u.tickTimer >= u.interval-1e-9 {
				u.tickTimer -= u.interval
				for _, e := range enemies {
					if !u.contains(e) {
						continue
					}
					// 基础法术伤害（S1 / S2 所有范围内地面敌人）
					dmg := resolveDamage(atk, "MAGIC", u.atkScale, e.def(), e.res(), e.dodgeVs("MAGIC"))
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					// S2 对重量 >= 3 的敌人额外造成 heavy_atk_scale 法术伤害
					if u.slot == 2 && u.heavyAtkScale > 0 && e.alive() && e.weight() >= u.weightThresh {
						heavyDmg := resolveDamage(atk, "MAGIC", u.heavyAtkScale, e.def(), e.res(), e.dodgeVs("MAGIC"))
						heavyDealt := e.takeTyped(heavyDmg, "MAGIC", op, false)
						if heavyDealt > 0 && verdict != nil {
							verdict.DamageDealt += heavyDealt
						}
					}
					if !e.alive() && !e.pendingReborn() && e.deathTime == 0 {
						e.deathTime = t
						if verdict != nil {
							verdict.Events = append(verdict.Events, Event{
								T:    t,
								Kind: "kill",
								Who:  e.spec.Name,
							})
						}
					}
				}
			}
			if u.remaining > 1e-9 {
				live = append(live, u)
			}
		}
		rt.units = live
	}
}
