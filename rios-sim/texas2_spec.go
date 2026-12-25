package main

import (
	"fmt"
	"math"
	"strings"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	texas2CharID    = "char_1028_texas2"
	texas2SourceKey = "texas2_1028_source"
	texas2ModuleYID = "uniequip_002_texas2"
	texas2ModuleXID = "uniequip_003_texas2"
)

func init() {
	core.RegisterImplementedOperator(texas2CharID, "缄默德克萨斯")
	registerOperatorHandler(texas2Handler{})
}

var texas2ClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{
		texas2ModuleYID: true,
		texas2ModuleXID: true,
	},
	TraitKeys: map[string]bool{
		"atk":                         true,
		"withdraw_cost_recover_ratio": true,
	},
	TalentKeys: map[string]bool{
		"atk":               true,
		"attack_speed":      true,
		"damage_resistance": true,
		"hp_ratio":          true,
		"respawn_time":      true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":                                true,
			"attack@silence":                     true,
			"attack@texas2_s_1[dot].dot_damage":  true,
			"attack@texas2_s_1[dot].duration":    true,
			"attack@texas2_s_1[dot].interval":    true,
		},
		2: {
			"atk":              true,
			"atk_scale":        true,
			"debuff_duration":  true,
			"magic_resistance": true,
		},
		3: {
			"appear.atk_scale":           true,
			"appear.stun":                true,
			"atk_scale":                  true,
			"max_target":                 true,
			"stun":                       true,
			"texas2_s_3[sword].interval": true,
		},
	},
}

type Texas2Config struct {
	Elite      int
	Potential  int
	Slot       int
	SkillLevel int
	HasModuleY bool
	HasModuleX bool

	ModYAloneAtkPct float64 // 0.10

	T1AtkPct   float64 // 0.20 (modY 0.28)
	T1HPRatio  float64 // 1.0
	T2ASPD     float64 // 8 (P5+ 10, modX 15/17)
	T2DmgRes   float64 // 0.25 (P5+ 0.30, modX 0.30/0.35)

	S1AtkPct    float64 // 0.7
	S1Silence   float64 // 10.0
	S1DotDmg    float64 // 400
	S1DotDur    float64 // 10.0
	S1DotIntvl  float64 // 1.0

	S2AtkPct      float64 // 0.55
	S2AppearScale float64 // 2.4
	S2ResDown     float64 // -0.3
	S2DebuffDur   float64 // 10.0

	S3AppearScale float64 // 1.65
	S3AppearStun  float64 // 2.0
	S3SwordScale  float64 // 1.3
	S3SwordStun   float64 // 0.2
	S3MaxTarget   int     // 4
	S3Interval    float64 // 1.0
}

type texas2DoT struct {
	rem       float64
	dmg       float64
	interval  float64
	tickAccum float64
}

type Texas2Runtime struct {
	Config Texas2Config

	FirstKillUsed bool
	NeedS2Burst   bool
	NeedS3Burst   bool
	S3SwordAccum  float64

	S1DoTs     map[*enemy]*texas2DoT
	S2ResUntil map[int]float64 // enemyIndex -> remaining seconds
	AloneBonus bool            // modY: no allies in surrounding 8 tiles
}

func parseTexas2Config(src *PluginSourceSpec) (Texas2Config, error) {
	if src == nil {
		return Texas2Config{}, fmt.Errorf("texas2: nil PluginSourceSpec")
	}
	slot := src.Slot
	if slot == 0 {
		slot = 3
	}
	modID := strings.TrimSpace(src.ModuleID)
	cfg := Texas2Config{
		Elite:         src.Elite,
		Potential:     src.Potential,
		Slot:          slot,
		SkillLevel:    src.SkillLevel,
		HasModuleY:    modID == texas2ModuleYID,
		HasModuleX:    modID == texas2ModuleXID,
		T1AtkPct:      0.20,
		T1HPRatio:     1.0,
		T2ASPD:        8.0,
		T2DmgRes:      0.25,
		S1AtkPct:      0.70,
		S1Silence:     10.0,
		S1DotDmg:      400.0,
		S1DotDur:      10.0,
		S1DotIntvl:    1.0,
		S2AtkPct:      0.55,
		S2AppearScale: 2.4,
		S2ResDown:     -0.3,
		S2DebuffDur:   10.0,
		S3AppearScale: 1.65,
		S3AppearStun:  2.0,
		S3SwordScale:  1.3,
		S3SwordStun:   0.2,
		S3MaxTarget:   4,
		S3Interval:    1.0,
	}
	if len(src.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(src.ModuleTraitOverride)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.ModYAloneAtkPct = v
		}
	}
	applyTal := func(raw []byte) {
		nums, _, _ := extractRawBlackboardMap(raw)
		if v, ok := nums["atk"]; ok && v > 0 {
			cfg.T1AtkPct = v
		}
		if v, ok := nums["hp_ratio"]; ok && v > 0 {
			cfg.T1HPRatio = v
		}
		if v, ok := nums["attack_speed"]; ok && v > 0 {
			cfg.T2ASPD = v
		}
		if v, ok := nums["damage_resistance"]; ok && v > 0 {
			cfg.T2DmgRes = v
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
			if v, ok := nums["attack@silence"]; ok && v > 0 {
				cfg.S1Silence = v
			}
			if v, ok := nums["attack@texas2_s_1[dot].dot_damage"]; ok && v > 0 {
				cfg.S1DotDmg = v
			}
			if v, ok := nums["attack@texas2_s_1[dot].duration"]; ok && v > 0 {
				cfg.S1DotDur = v
			}
			if v, ok := nums["attack@texas2_s_1[dot].interval"]; ok && v > 0 {
				cfg.S1DotIntvl = v
			}
		case 2:
			if v, ok := nums["atk"]; ok && v > 0 {
				cfg.S2AtkPct = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S2AppearScale = v
			}
			if v, ok := nums["magic_resistance"]; ok && v != 0 {
				cfg.S2ResDown = v
			}
			if v, ok := nums["debuff_duration"]; ok && v > 0 {
				cfg.S2DebuffDur = v
			}
		case 3:
			if v, ok := nums["appear.atk_scale"]; ok && v > 0 {
				cfg.S3AppearScale = v
			}
			if v, ok := nums["appear.stun"]; ok && v > 0 {
				cfg.S3AppearStun = v
			}
			if v, ok := nums["atk_scale"]; ok && v > 0 {
				cfg.S3SwordScale = v
			}
			if v, ok := nums["stun"]; ok && v > 0 {
				cfg.S3SwordStun = v
			}
			if v, ok := nums["max_target"]; ok && v > 0 {
				cfg.S3MaxTarget = int(math.Round(v))
			}
			if v, ok := nums["texas2_s_3[sword].interval"]; ok && v > 0 {
				cfg.S3Interval = v
			}
		}
	}
	return cfg, nil
}

type texas2Handler struct{}

func (texas2Handler) CharID() string { return texas2CharID }

func (texas2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	if _, err := parseTexas2Config(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, texas2SourceKey, src)
}

func (texas2Handler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, texas2SourceKey)
	if err != nil || !ok || src == nil {
		return nil
	}
	cfg, err := parseTexas2Config(src)
	if err != nil {
		return err
	}
	if sk != nil {
		sk.Passive = true
		if sk.Duration <= 0 {
			switch cfg.Slot {
			case 1:
				sk.Duration = 12.0
			case 2:
				sk.Duration = 10.0
			case 3:
				sk.Duration = 8.0
			}
		}
	}
	if cfg.Slot == 2 && act != nil {
		act.DamageType = "MAGIC"
		act.HitCount = 2
	}
	return nil
}

func (texas2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[PluginSourceSpec](out, texas2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil, false
	}
	return pluginAuditGaps(src, out.Name, row.PlanIdx, skillActivates, texas2ClaimSpec), true
}

func (texas2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, texas2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, texas2ClaimSpec)
}

func (texas2Handler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op, texas2SourceKey)
	if err != nil || !ok || src == nil || !src.ConsumerImplemented {
		return nil
	}
	return pluginAuditGaps(src, op.Name, instance, op.Skill != nil, texas2ClaimSpec)
}

func (texas2Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, texas2SourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("texas2: missing %s", texas2SourceKey)
	}
	cfg, err := parseTexas2Config(src)
	if err != nil {
		return err
	}
	rt := &Texas2Runtime{
		Config:     cfg,
		S1DoTs:     map[*enemy]*texas2DoT{},
		S2ResUntil: map[int]float64{},
	}
	if cfg.Slot == 2 {
		rt.NeedS2Burst = true
	} else if cfg.Slot == 3 {
		rt.NeedS3Burst = true
	}
	setOperatorState(op, rt)
	return nil
}

func (texas2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[Texas2Runtime](op)
	if !ok {
		return
	}
	switch rt.Config.Slot {
	case 2:
		rt.NeedS2Burst = true
	case 3:
		rt.NeedS3Burst = true
		rt.S3SwordAccum = 0
	}
}

func (texas2Handler) OnSkillDeactivate(op *operator) {}

func (texas2Handler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[Texas2Runtime](op)
	if !ok {
		return
	}
	rt.S2ResUntil = map[int]float64{}
	rt.S1DoTs = map[*enemy]*texas2DoT{}
}

// T1「德克萨斯传统」：被动技能期间攻击力 +20%（模组 Y +28%）；模组 Y 周围 8 格无友方时额外 +10%。
func (texas2Handler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Texas2Runtime](o)
	if !ok {
		return cur
	}
	extra := 0.0
	if o.skillActive && rt.Config.T1AtkPct > 0 {
		extra += o.spec.ATK * rt.Config.T1AtkPct
	}
	if rt.Config.HasModuleY && rt.AloneBonus && rt.Config.ModYAloneAtkPct > 0 {
		extra += o.spec.ATK * rt.Config.ModYAloneAtkPct
	}
	return cur + extra
}

// T2「德克萨斯剑术」：部署后首次击杀敌人前，攻速 +8/+10（模组 X +15/+17）。
func (texas2Handler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || !o.alive() {
		return cur
	}
	rt, ok := getOperatorState[Texas2Runtime](o)
	if !ok || rt.Config.Elite < 2 || rt.FirstKillUsed || rt.Config.T2ASPD <= 0 {
		return cur
	}
	return cur * 100.0 / math.Max(aspdMin, 100.0+rt.Config.T2ASPD)
}

// T2「德克萨斯剑术」：部署后首次击杀敌人前，受到的伤害降低 25%/30%（模组 X 30%/35%）。
func (texas2Handler) ModifyIncomingDamage(op *operator, amount float64) float64 {
	if op == nil || !op.alive() || amount <= 0 {
		return amount
	}
	rt, ok := getOperatorState[Texas2Runtime](op)
	if !ok || rt.Config.Elite < 2 || rt.FirstKillUsed || rt.Config.T2DmgRes <= 0 {
		return amount
	}
	return amount * math.Max(0, 1.0-rt.Config.T2DmgRes)
}

// S2「阵雨」：技能期间攻击变为法术 2 连击。
func (texas2Handler) DamageType(o *operator) (string, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return "", false
	}
	rt, ok := getOperatorState[Texas2Runtime](o)
	if !ok || rt.Config.Slot != 2 {
		return "", false
	}
	return "MAGIC", true
}

func (texas2Handler) HitCount(o *operator) (int, bool) {
	if o == nil || !o.alive() || !o.skillActive {
		return 0, false
	}
	rt, ok := getOperatorState[Texas2Runtime](o)
	if !ok || rt.Config.Slot != 2 {
		return 0, false
	}
	return 2, true
}

// S2「阵雨」：命中敌人法术抗性 -30%，持续 10s。
func (texas2Handler) EnemyResModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64) {
	if op == nil || !op.alive() {
		return 0, 0
	}
	rt, ok := getOperatorState[Texas2Runtime](op)
	if !ok {
		return 0, 0
	}
	if rem, exists := rt.S2ResUntil[enemyIndex]; exists && rem > 0 {
		return rt.Config.S2ResDown, 0
	}
	return 0, 0
}

// T1「德克萨斯传统」：首次击倒敌人时回复全部生命并立即再次触发被动技能。
func (texas2Handler) OnEnemyKilled(listener *operator, killer *operator, victim *enemy, cost *float64, t float64, verdict *Verdict) {
	if listener == nil || killer == nil || listener != killer || !listener.alive() {
		return
	}
	rt, ok := getOperatorState[Texas2Runtime](listener)
	if !ok || rt.FirstKillUsed {
		return
	}
	rt.FirstKillUsed = true
	if rt.Config.T1HPRatio > 0 {
		listener.heal(listener.maxHP() * rt.Config.T1HPRatio)
	}
	if listener.spec.Skill != nil && listener.spec.Skill.Passive {
		listener.skillClock.Reset()
		listener.skillActive = true
		listener.skillTimer = listener.spec.Skill.Duration
		(texas2Handler{}).OnSkillActivate(listener, t, true, verdict)
	}
}

// S1「细雨」：技能期间攻击附带 10s 沉默 + 400 法术 DoT/s（持续 10s）。
func (texas2Handler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op == nil || target == nil || !op.alive() || !op.skillActive {
		return
	}
	rt, ok := getOperatorState[Texas2Runtime](op)
	if !ok || rt.Config.Slot != 1 {
		return
	}
	if target.alive() {
		if rt.Config.S1Silence > 0 {
			target.silenceTimer = math.Max(target.silenceTimer, rt.Config.S1Silence)
		}
		if rt.Config.S1DotDmg > 0 && rt.Config.S1DotDur > 0 {
			intvl := rt.Config.S1DotIntvl
			if intvl <= 0 {
				intvl = 1.0
			}
			rt.S1DoTs[target] = &texas2DoT{
				rem:       rt.Config.S1DotDur,
				dmg:       rt.Config.S1DotDmg,
				interval:  intvl,
				tickAccum: 0,
			}
		}
	}
}

func texas2InRange(op *operator, e *enemy) bool {
	if op == nil || e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
		return false
	}
	ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
	if inCells(op.targetRange(), ec) {
		return true
	}
	// S2/S3 范围 x-4 为菱形半径 2（曼哈顿距离 <= 2）
	dx := math.Abs(e.position[0] - op.cell[0])
	dy := math.Abs(e.position[1] - op.cell[1])
	return dx+dy <= 2.1
}

func texas2RecordKill(op *operator, e *enemy, t float64, verdict *Verdict) {
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
		(texas2Handler{}).OnEnemyKilled(op, op, e, nil, t, verdict)
	}
}

func (texas2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != texas2CharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[Texas2Runtime](op)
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

		// 推进 S2 法抗削弱计时
		for idx, rem := range rt.S2ResUntil {
			rem -= dt
			if rem <= 0 {
				delete(rt.S2ResUntil, idx)
			} else {
				rt.S2ResUntil[idx] = rem
			}
		}

		// S2 部署/再触发瞬发：240% ATK 法术群伤 + 10s -30% 法抗
		if rt.NeedS2Burst && rt.Config.Slot == 2 {
			rt.NeedS2Burst = false
			curATK := op.atk()
			for _, e := range enemies {
				if !texas2InRange(op, e) {
					continue
				}
				rt.S2ResUntil[e.index] = rt.Config.S2DebuffDur
				dmg := resolveDamage(curATK, "MAGIC", rt.Config.S2AppearScale, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				texas2RecordKill(op, e, t, verdict)
			}
		}

		// S3 部署/再触发瞬发：2x 165% ATK 法术群伤 + 2s 晕眩
		if rt.NeedS3Burst && rt.Config.Slot == 3 {
			rt.NeedS3Burst = false
			curATK := op.atk()
			for _, e := range enemies {
				if !texas2InRange(op, e) {
					continue
				}
				for hit := 0; hit < 2; hit++ {
					if !e.alive() {
						break
					}
					dmg := resolveDamage(curATK, "MAGIC", rt.Config.S3AppearScale, e.def(), e.res(), 0)
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					texas2RecordKill(op, e, t, verdict)
				}
				if e.alive() && rt.Config.S3AppearStun > 0 {
					e.applyStun(rt.Config.S3AppearStun)
				}
			}
		}

		// S3 持续剑雨：每 1s 对范围内最多 4 名不同敌人造成 130% ATK 法术伤害 + 0.2s 晕眩
		if op.skillActive && rt.Config.Slot == 3 && rt.Config.S3Interval > 0 {
			rt.S3SwordAccum += dt
			for rt.S3SwordAccum+1e-9 >= rt.Config.S3Interval {
				rt.S3SwordAccum -= rt.Config.S3Interval
				var cands []*enemy
				for _, e := range enemies {
					if texas2InRange(op, e) {
						cands = append(cands, e)
					}
				}
				for i := 0; i < len(cands); i++ {
					for j := i + 1; j < len(cands); j++ {
						if cands[j].progress > cands[i].progress {
							cands[i], cands[j] = cands[j], cands[i]
						}
					}
				}
				maxT := rt.Config.S3MaxTarget
				if maxT <= 0 {
					maxT = 4
				}
				if len(cands) > maxT {
					cands = cands[:maxT]
				}
				curATK := op.atk()
				for _, e := range cands {
					dmg := resolveDamage(curATK, "MAGIC", rt.Config.S3SwordScale, e.def(), e.res(), 0)
					dealt := e.takeTyped(dmg, "MAGIC", op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
					}
					if e.alive() && rt.Config.S3SwordStun > 0 {
						e.applyStun(rt.Config.S3SwordStun)
					}
					texas2RecordKill(op, e, t, verdict)
				}
			}
		}

		// S1 持续法术 DoT 推进
		for e, dot := range rt.S1DoTs {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(rt.S1DoTs, e)
				continue
			}
			step := math.Min(dt, dot.rem)
			dot.rem -= step
			dot.tickAccum += step
			for dot.tickAccum+1e-9 >= dot.interval {
				dot.tickAccum -= dot.interval
				dmg := resolveDamage(dot.dmg, "MAGIC", 1.0, e.def(), e.res(), 0)
				dealt := e.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 && verdict != nil {
					verdict.DamageDealt += dealt
				}
				texas2RecordKill(op, e, t, verdict)
			}
			if dot.rem <= 1e-9 {
				delete(rt.S1DoTs, e)
			}
		}
	}
}
