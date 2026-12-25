package main

import (
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	kalts2CharID    = "char_1052_kalts2"
	kalts2SourceKey = "kalts2_1052_source"
)

func init() {
	core.RegisterImplementedOperator(kalts2CharID, "凯尔希·思衡托")
	registerOperatorHandler(kalts2Handler{})
}

var kalts2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TraitKeys:      map[string]bool{},
	TalentKeys: map[string]bool{
		"attack@buff_duration":       true,
		"attack@hp_recovery_per_sec": true,
		"attack@rhodes_bonus":        true,
		"block_cnt":                  true,
		"block_radius_scale":         true,
		"buff_duration":              true,
		"def":                        true,
		"hp_recovery_per_sec":        true,
		"max_hp":                     true,
		"rhodes_bonus":               true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":                       true,
			"attack@block_radius_scale": true,
			"attack_speed":              true,
		},
		2: {
			"atk":                  true,
			"attack@atk_scale":     true,
			"attack@heal_scale":    true,
			"attack@sluggish":      true,
			"attack@trigger_time":  true,
		},
		3: {
			"atk":              true,
			"base_attack_time": true,
		},
	},
}

type Kalts2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int

	T1MaxHPPct float64
	T1DefPct   float64
	T1BlockCnt int

	T2RegenPerSec float64
	T2BuffDur     float64
	T2RhodesBonus float64

	S2AtkPct    float64
	S2AtkScale  float64
	S2HealScale float64
	S2Sluggish  float64
	S2Ammo      int

	S3AtkPct         float64
	S3BaseAtkTimeAdd float64
	// 可选：S3 战术锚点目标格（若通过配置指定，则在 S3 开启时瞬移至该格并平移攻击范围）
	S3AnchorCell *[2]int
}

type Kalts2Runtime struct {
	Config             Kalts2Config
	ShieldedDeploySeqs map[int]bool
	S2ShotsFired       int
	S3MovedToAnchor    bool
}

func parseKalts2Config(src *PluginSourceSpec) (Kalts2Config, error) {
	if src == nil {
		return Kalts2Config{}, fmt.Errorf("kalts2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 2
	}
	cfg := Kalts2Config{
		Elite:         src.Elite,
		Potential:     src.Potential,
		Slot:          slot,
		SkillLevel:    src.SkillLevel,
		T1BlockCnt:    1,
		T2RhodesBonus: 2.0,
		S2Ammo:        10,
	}
	for _, tal := range src.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["max_hp"]; ok && v > 0 {
			cfg.T1MaxHPPct = v
		}
		if v, ok := nums["def"]; ok && v > 0 {
			cfg.T1DefPct = v
		}
		if v, ok := nums["block_cnt"]; ok && v > 0 {
			cfg.T1BlockCnt = int(math.Round(v))
		}
		if v, ok := nums["hp_recovery_per_sec"]; ok && v > 0 {
			cfg.T2RegenPerSec = v
		}
		if v, ok := nums["buff_duration"]; ok && v > 0 {
			cfg.T2BuffDur = v
		}
		if v, ok := nums["rhodes_bonus"]; ok && v > 0 {
			cfg.T2RhodesBonus = v
		}
	}
	if src.OperatorSkill != nil && len(src.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
		switch slot {
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2AtkScale = nums["attack@atk_scale"]
			cfg.S2HealScale = nums["attack@heal_scale"]
			cfg.S2Sluggish = nums["attack@sluggish"]
			if v, ok := nums["attack@trigger_time"]; ok && v > 0 {
				cfg.S2Ammo = int(math.Round(v))
			}
			if cfg.S2AtkScale <= 0 {
				cfg.S2AtkScale = 3.8
			}
			if cfg.S2HealScale <= 0 {
				cfg.S2HealScale = 2.0
			}
		case 3:
			cfg.S3AtkPct = nums["atk"]
			cfg.S3BaseAtkTimeAdd = nums["base_attack_time"]
		}
	}
	return cfg, nil
}

type kalts2Handler struct{}

func (kalts2Handler) CharID() string { return kalts2CharID }

func (kalts2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseKalts2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, kalts2SourceKey, src)
}

func (kalts2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, kalts2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseKalts2Config(src)
	if err != nil {
		return err
	}
	switch cfg.Slot {
	case 2:
		if sk != nil {
			sk.Infinite = true
			sk.Duration = -1
			if cfg.S2Ammo > 0 {
				sk.Ammo = cfg.S2Ammo
			}
		}
		if act != nil {
			act.DamageType = "TRUE"
			if cfg.S2AtkScale > 0 {
				act.AtkScale = cfg.S2AtkScale
			}
		}
	case 3:
		if act != nil && act.MaxTarget < 2 {
			act.MaxTarget = 2
		}
	}
	return nil
}

func (kalts2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, kalts2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, kalts2ClaimSpec), true
}

func (kalts2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, kalts2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, kalts2ClaimSpec)
}

func (kalts2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, kalts2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, kalts2ClaimSpec)
}

func (kalts2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, kalts2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("kalts2: missing %s", kalts2SourceKey)
	}
	cfg, err := parseKalts2Config(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &Kalts2Runtime{
		Config:             cfg,
		ShieldedDeploySeqs: map[int]bool{},
	})
	return nil
}

func (kalts2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Kalts2Runtime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 2 {
		rt.S2ShotsFired = 0
		if op.ammoLeft <= 0 && rt.Config.S2Ammo > 0 {
			op.ammoLeft = rt.Config.S2Ammo
		}
	}
	if rt.Config.Slot == 3 && rt.Config.S3AnchorCell != nil {
		kalts2MoveToAnchor(op, rt, *rt.Config.S3AnchorCell)
	}
}

func (kalts2Handler) OnSkillDeactivate(op *operator) {}

func kalts2MoveToAnchor(op *operator, rt *Kalts2Runtime, dst [2]int) {
	oldX := int(math.RoundToEven(op.cell[0]))
	oldY := int(math.RoundToEven(op.cell[1]))
	dx := dst[0] - oldX
	dy := dst[1] - oldY
	op.cell = [2]float64{float64(dst[0]), float64(dst[1])}
	op.rangeOffset[0] += dx
	op.rangeOffset[1] += dy
	rt.S3MovedToAnchor = true
	// 位移后新攻击范围内的其他友方首次进入时可再获 1 层护盾
	rt.ShieldedDeploySeqs = map[int]bool{}
}

// S3「破梏重生」：额外治疗 1 个目标（共 2 个目标）。
func (kalts2Handler) MaxTarget(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[Kalts2Runtime](o)
	if !ok || rt.Config.Slot != 3 {
		return 0, false
	}
	return 2, true
}

// 天赋二「医者丰碑」：其他友方干员首次进入自身攻击范围时，立刻获得 1 层护盾。
// （每秒 50/60 增益治疗及罗德岛翻倍已由引擎 RegenAura + regenAuraTick 原生兑现）
func (kalts2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != kalts2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Kalts2Runtime](op)
		if !ok {
			continue
		}
		if rt.Config.Elite < 2 {
			continue
		}
		if rt.ShieldedDeploySeqs == nil {
			rt.ShieldedDeploySeqs = map[int]bool{}
		}
		rng := op.targetRange()
		for _, ally := range ops {
			if ally == nil || ally == op || !ally.alive() {
				continue
			}
			seq := ally.deploySeq
			if rt.ShieldedDeploySeqs[seq] {
				continue
			}
			ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
			if !inCells(rng, ac) {
				continue
			}
			rt.ShieldedDeploySeqs[seq] = true
			ally.shieldLayers++
			if ally.shieldMaxLayers < ally.shieldLayers {
				ally.shieldMaxLayers = ally.shieldLayers
			}
		}
	}
}

// S2「保护性拒止」：射出医疗单元（优先选敌，无敌则选受伤友方），
// 击中目标格周围 3×3 内所有敌人造成 380% 攻击力真实伤害 + 5s 停顿，
// 同时回复目标周围 3×3 内所有友方干员 200% 攻击力生命，消耗 1 发弹药（共 10 发，打空自动收技）。
func (kalts2Handler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() || !op.skillActive {
		return false
	}
	rt, ok := getOperatorState[Kalts2Runtime](op)
	if !ok || rt.Config.Slot != 2 {
		return false
	}
	rng := op.targetRange()

	// 1. 优先选择攻击范围内最接近蓝门的敌人
	var targetEnemy *enemy
	bestProg := -1.0
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(rng, ec) {
			continue
		}
		if targetEnemy == nil || e.progress > bestProg {
			targetEnemy = e
			bestProg = e.progress
		}
	}

	var centerX, centerY float64
	hasTarget := false
	if targetEnemy != nil {
		centerX = targetEnemy.position[0]
		centerY = targetEnemy.position[1]
		hasTarget = true
	} else {
		// 2. 射程内无敌时，选择攻击范围内血量比例最低的受伤友方
		var targetAlly *operator
		bestRatio := 1.0
		for _, ally := range ops {
			if ally == nil || !ally.alive() || ally.spec.MaxHP <= 0 || ally.hp >= ally.spec.MaxHP {
				continue
			}
			ac := [2]int{int(math.RoundToEven(ally.cell[0])), int(math.RoundToEven(ally.cell[1]))}
			if !inCells(rng, ac) {
				continue
			}
			ratio := ally.hp / ally.spec.MaxHP
			if targetAlly == nil || ratio < bestRatio {
				targetAlly = ally
				bestRatio = ratio
			}
		}
		if targetAlly != nil {
			centerX = targetAlly.cell[0]
			centerY = targetAlly.cell[1]
			hasTarget = true
		}
	}

	if !hasTarget {
		// 射程内既无敌人也无受伤友方：不浪费弹药，跳过本次出手
		return true
	}

	curATK := op.atk()
	trueDmg := curATK * rt.Config.S2AtkScale
	healAmt := curATK * rt.Config.S2HealScale
	const splashRadius = 1.25

	// AOE 敌人：真实伤害 + 停顿
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		if math.Abs(e.position[0]-centerX) <= splashRadius && math.Abs(e.position[1]-centerY) <= splashRadius {
			dealt := e.takeTyped(trueDmg, "TRUE", op, false)
			if dealt > 0 && verdict != nil {
				verdict.DamageDealt += dealt
			}
			if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
				e.deathTime = t
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "kill", Who: e.spec.Name,
					})
				}
			}
			if e.alive() && rt.Config.S2Sluggish > 0 {
				e.sluggishTimer = math.Max(e.sluggishTimer, rt.Config.S2Sluggish)
			}
		}
	}

	// AOE 友方：群体治疗
	for _, ally := range ops {
		if ally == nil || !ally.alive() {
			continue
		}
		if math.Abs(ally.cell[0]-centerX) <= splashRadius && math.Abs(ally.cell[1]-centerY) <= splashRadius {
			ally.heal(healAmt)
		}
	}

	// 消耗弹药并在打空时自动收技
	rt.S2ShotsFired++
	if op.ammoLeft > 0 {
		op.ammoLeft--
	}
	if op.ammoLeft <= 0 {
		deactivate(op)
	}
	return true
}
