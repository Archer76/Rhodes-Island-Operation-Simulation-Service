package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	morphsCharID    = "char_4152_morphs"
	morphsTokenID   = "token_10073_morphs_ghost"
	morphsModInitID = "uniequip_001_morphs"
	morphsModXID    = "uniequip_002_morphs"
	morphsSourceKey = "morphs_source"
)

func init() {
	core.RegisterImplementedOperator(morphsCharID, "莫菲丝")
	registerOperatorHandler(morphsHandler{})
	registerOperatorHandler(morphsTokenHandler{})
}

// MorphsTokenStats 保存从 character_table.json 实时插值得到的卡尔顿（token_10073_morphs_ghost）面板。
type MorphsTokenStats struct {
	MaxHP          float64         `json:"max_hp"`
	ATK            float64         `json:"atk"`
	DEF            float64         `json:"def"`
	RES            float64         `json:"res"`
	BlockCnt       int             `json:"block_cnt"`
	BaseAttackTime float64         `json:"base_attack_time"`
	Cost           int             `json:"cost"`
	RespawnTime    float64         `json:"respawn_time"`
	TauntLevel     float64         `json:"taunt_level"`
	Raw            json.RawMessage `json:"raw,omitempty"`
}

// MorphsSourceSpec 保存莫菲丝（char_4152_morphs）及其召唤物卡尔顿的完整原始证据载荷。
type MorphsSourceSpec struct {
	Plugin *PluginSourceSpec `json:"plugin"`
	Token  MorphsTokenStats  `json:"token"`
}

// MorphsRuntimeConfig 是从 MorphsSourceSpec 严格解码得到的强类型战斗配置。
type MorphsRuntimeConfig struct {
	Elite       int
	Level       int
	Potential   int
	Slot        int
	SkillLevel  int
	ModuleID    string
	ModuleLevel int

	// SOC-X 模组特性（攻击自身召唤物阻挡的敌人时攻击力提升至 115%）
	ModTraitAtkScale float64

	// 第一天赋「卡尔顿一箩筐」
	HasTalent1        bool
	T1MaxTokenCnt     int
	T1BlockCnt        int
	T1SpawnProb       float64
	T1SpawnProbMorphs float64

	// 第二天赋「碰碰撞圆舞曲」（E2 解锁，SOC-X Lv2/3 覆写）
	HasTalent2       bool
	T2DamageScale    float64
	T2PenPerStack    float64
	T2MaxStackCnt    int
	T2RangeRadius    float64
	T2DamageDuration float64
	T2Interval       float64

	// 一技能「群星高高挂」
	S1BaseAtkScale  float64
	S1ExtraAtkScale float64
	S1MaxStackCnt   int

	// 二技能「闹钟静悄悄」
	S2AtkPct        float64
	S2AttackSpeed   float64
	S2SleepProb     float64
	S2SleepDuration float64
	S2WakeAtkScale  float64
	S2MaxTarget     int
	S2TokenCntAdd   int

	// 三技能「美梦无尽时」
	S3AtkPct             float64
	S3AtkScale           float64
	S3SplashAtkScale     float64
	S3MaxTarget          int
	S3SpawnCntStart      int
	S3TokenCntAdd        int
	S3SkillSpawnProb     float64
	S3DamageMorphsResist float64
	S3DamageGhostScale   float64
}

func morphsClaimSpec() PluginClaimSpec {
	return PluginClaimSpec{
		AllowedModules: map[string]bool{
			morphsModInitID: true,
			morphsModXID:    true,
		},
		TraitKeys: map[string]bool{
			"atk_scale": true,
		},
		TalentKeys: map[string]bool{
			"max_token_cnt":                       true,
			"block_cnt":                           true,
			"spawn_prob":                          true,
			"spawn_prob_morphs":                   true,
			"damage_scale":                        true,
			"pen_per_stack":                       true,
			"morphs_t_2[penetrate].max_stack_cnt": true,
			"range_radius":                        true,
			"damage_duration":                     true,
			"interval":                            true,
		},
		SkillKeys: map[int]map[string]bool{
			1: {
				"base_atk_scale":  true,
				"extra_atk_scale": true,
				"max_stack_cnt":   true,
			},
			2: {
				"atk":                        true,
				"attack_speed":               true,
				"attack@sleep_prob":          true,
				"attack@sleep":               true,
				"attack@wake_atk_scale":      true,
				"attack@max_target":          true,
				"talent@skill_token_cnt_add": true,
			},
			3: {
				"atk":                        true,
				"attack@atk_scale":           true,
				"attack@splash_atk_scale":    true,
				"attack@max_target":          true,
				"spawn_cnt_start":            true,
				"talent@skill_token_cnt_add": true,
				"talent@skill_spawn_prob":    true,
				"damage_morphs_resistance":   true,
				"damage_ghost_scale":         true,
			},
		},
	}
}

func resolveMorphsTokenStats(elite, level int) (MorphsTokenStats, error) {
	charTbl, err := cachedExcelRawRecords("morphs", "character_table", morphsTokenID)
	if err != nil {
		return MorphsTokenStats{}, err
	}
	rawTok, ok := charTbl[morphsTokenID]
	if !ok || len(rawTok) == 0 {
		return MorphsTokenStats{}, fmt.Errorf("morphs source: %s missing in character_table", morphsTokenID)
	}
	var tok struct {
		Phases []struct {
			MaxLevel            int `json:"maxLevel"`
			AttributesKeyFrames []struct {
				Level int `json:"level"`
				Data  struct {
					MaxHP           float64 `json:"maxHp"`
					ATK             float64 `json:"atk"`
					DEF             float64 `json:"def"`
					MagicResistance float64 `json:"magicResistance"`
					Cost            int     `json:"cost"`
					BlockCnt        int     `json:"blockCnt"`
					BaseAttackTime  float64 `json:"baseAttackTime"`
					RespawnTime     float64 `json:"respawnTime"`
					TauntLevel      float64 `json:"tauntLevel"`
				} `json:"data"`
			} `json:"attributesKeyFrames"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(rawTok, &tok); err != nil {
		return MorphsTokenStats{}, fmt.Errorf("morphs source: unmarshal %s: %w", morphsTokenID, err)
	}
	if elite < 0 || elite >= len(tok.Phases) {
		return MorphsTokenStats{}, fmt.Errorf("morphs source: token elite %d out of range", elite)
	}
	ph := tok.Phases[elite]
	if len(ph.AttributesKeyFrames) == 0 {
		return MorphsTokenStats{}, fmt.Errorf("morphs source: token phase %d has no keyframes", elite)
	}
	kf0 := ph.AttributesKeyFrames[0]
	kf1 := ph.AttributesKeyFrames[len(ph.AttributesKeyFrames)-1]
	lv := level
	if lv < kf0.Level {
		lv = kf0.Level
	}
	if lv > kf1.Level {
		lv = kf1.Level
	}
	interp := func(v0, v1 float64) float64 {
		if kf1.Level == kf0.Level {
			return v0
		}
		return math.Round(v0 + (v1-v0)*float64(lv-kf0.Level)/float64(kf1.Level-kf0.Level))
	}
	return MorphsTokenStats{
		MaxHP:          interp(kf0.Data.MaxHP, kf1.Data.MaxHP),
		ATK:            interp(kf0.Data.ATK, kf1.Data.ATK),
		DEF:            interp(kf0.Data.DEF, kf1.Data.DEF),
		RES:            kf0.Data.MagicResistance,
		BlockCnt:       kf0.Data.BlockCnt,
		BaseAttackTime: kf0.Data.BaseAttackTime,
		Cost:           kf0.Data.Cost,
		RespawnTime:    kf0.Data.RespawnTime,
		TauntLevel:     kf0.Data.TauntLevel,
		Raw:            append(json.RawMessage(nil), rawTok...),
	}, nil
}

func buildMorphsSourceSpec(st *OperatorStats, row DeployRow, skillLevel int) (*MorphsSourceSpec, error) {
	ps, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return nil, err
	}
	tokStats, err := resolveMorphsTokenStats(st.Elite, st.Level)
	if err != nil {
		return nil, err
	}
	return &MorphsSourceSpec{
		Plugin: ps,
		Token:  tokStats,
	}, nil
}

func decodeMorphsRuntimeConfig(src *MorphsSourceSpec) (MorphsRuntimeConfig, error) {
	if src == nil || src.Plugin == nil {
		return MorphsRuntimeConfig{}, fmt.Errorf("morphs config: nil source")
	}
	ps := src.Plugin
	cfg := MorphsRuntimeConfig{
		Elite:            ps.Elite,
		Level:            ps.Level,
		Potential:        ps.Potential,
		Slot:             ps.Slot,
		SkillLevel:       ps.SkillLevel,
		ModuleID:         ps.ModuleID,
		ModuleLevel:      ps.ModuleLevel,
		ModTraitAtkScale: 1.0,
	}

	// 模组特性覆写（SOC-X Lv1–3: atk_scale = 1.15）
	if len(ps.ModuleTraitOverride) > 0 {
		nums, _, _ := extractRawBlackboardMap(ps.ModuleTraitOverride)
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.ModTraitAtkScale = v
		}
	}

	// 本体天赋解析
	for _, tal := range ps.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			cfg.HasTalent1 = true
			cfg.T1MaxTokenCnt = int(math.Round(nums["max_token_cnt"]))
			cfg.T1BlockCnt = int(math.Round(nums["block_cnt"]))
			cfg.T1SpawnProb = nums["spawn_prob"]
			cfg.T1SpawnProbMorphs = nums["spawn_prob_morphs"]
		case 1:
			cfg.HasTalent2 = true
			cfg.T2DamageScale = nums["damage_scale"]
			cfg.T2PenPerStack = nums["pen_per_stack"]
			cfg.T2MaxStackCnt = int(math.Round(nums["morphs_t_2[penetrate].max_stack_cnt"]))
			cfg.T2RangeRadius = nums["range_radius"]
			cfg.T2DamageDuration = nums["damage_duration"]
			cfg.T2Interval = nums["interval"]
		}
	}

	// 模组第二天赋覆写（SOC-X Lv2–3）
	for _, mTal := range ps.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mTal)
		if len(nums) == 0 {
			continue
		}
		cfg.HasTalent2 = true
		if v, ok := nums["damage_scale"]; ok {
			cfg.T2DamageScale = v
		}
		if v, ok := nums["pen_per_stack"]; ok {
			cfg.T2PenPerStack = v
		}
		if v, ok := nums["morphs_t_2[penetrate].max_stack_cnt"]; ok {
			cfg.T2MaxStackCnt = int(math.Round(v))
		}
		if v, ok := nums["range_radius"]; ok {
			cfg.T2RangeRadius = v
		}
		if v, ok := nums["damage_duration"]; ok {
			cfg.T2DamageDuration = v
		}
		if v, ok := nums["interval"]; ok {
			cfg.T2Interval = v
		}
	}

	// 技能黑板解析
	if ps.OperatorSkill != nil {
		nums, _, _ := extractRawBlackboardMap(ps.OperatorSkill.Raw)
		switch ps.Slot {
		case 1:
			cfg.S1BaseAtkScale = nums["base_atk_scale"]
			cfg.S1ExtraAtkScale = nums["extra_atk_scale"]
			cfg.S1MaxStackCnt = int(math.Round(nums["max_stack_cnt"]))
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2AttackSpeed = nums["attack_speed"]
			cfg.S2SleepProb = nums["attack@sleep_prob"]
			cfg.S2SleepDuration = nums["attack@sleep"]
			cfg.S2WakeAtkScale = nums["attack@wake_atk_scale"]
			cfg.S2MaxTarget = int(math.Round(nums["attack@max_target"]))
			cfg.S2TokenCntAdd = int(math.Round(nums["talent@skill_token_cnt_add"]))
		case 3:
			cfg.S3AtkPct = nums["atk"]
			cfg.S3AtkScale = nums["attack@atk_scale"]
			cfg.S3SplashAtkScale = nums["attack@splash_atk_scale"]
			cfg.S3MaxTarget = int(math.Round(nums["attack@max_target"]))
			cfg.S3SpawnCntStart = int(math.Round(nums["spawn_cnt_start"]))
			cfg.S3TokenCntAdd = int(math.Round(nums["talent@skill_token_cnt_add"]))
			cfg.S3SkillSpawnProb = nums["talent@skill_spawn_prob"]
			cfg.S3DamageMorphsResist = nums["damage_morphs_resistance"]
			cfg.S3DamageGhostScale = nums["damage_ghost_scale"]
		}
	}

	return cfg, nil
}

// ---- 运行态数据结构 ----

type morphsCollisionProjectile struct {
	pos    [2]float64
	target *enemy
	speed  float64 // PRTS Note 2: 3.0 格/秒
}

type morphsCollisionDoT struct {
	target    *enemy
	remaining float64
	tickAccum float64
}

type morphsRuntimeState struct {
	Config             MorphsRuntimeConfig
	Source             *MorphsSourceSpec
	S1DefeatedStacks   int
	WaltzStacks        map[int]int // enemy.index -> 永久【圆舞曲】层数
	Projectiles        []*morphsCollisionProjectile
	DoTs               map[int]*morphsCollisionDoT
	NextTokenSeq       int
	SpawnedCount       int
	StackedCount       int
	RebirthCount       int
	CollisionCount     int
	NightmareWakeCount int
	TransferredDamage  float64
}

type morphsTokenState struct {
	Stacked      bool
	ForcedDefeat bool
}

func morphsStateOf(op *operator) *morphsRuntimeState {
	st, _ := getOperatorState[morphsRuntimeState](op)
	return st
}

func morphsTokenStateOf(tok *operator) *morphsTokenState {
	st, _ := getOperatorState[morphsTokenState](tok)
	return st
}

// ---- 莫菲丝主处理器（char_4152_morphs） ----

type morphsHandler struct{}

func (morphsHandler) CharID() string { return morphsCharID }

func (morphsHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildMorphsSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, morphsSourceKey, src)
}

func (morphsHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[MorphsSourceSpec](out, morphsSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return nil, false
	}
	gaps := pluginAuditGaps(src.Plugin, out.Name, row.PlanIdx, skillActivates, morphsClaimSpec())
	if _, derr := decodeMorphsRuntimeConfig(src); derr != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID: "morphs.config.decode", Status: "incomplete", Source: "operator_spec",
			CharID: morphsCharID, Operator: out.Name, Instance: row.PlanIdx,
			Reason: derr.Error(),
		})
	}
	return gaps, true
}

func (morphsHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[MorphsSourceSpec](op, morphsSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return []mechanisms.Gap{{
			ID: "morphs.missing_source", Status: "unimplemented", Source: "operator_spec",
			CharID: morphsCharID, Operator: op.Name, Key: morphsSourceKey, Instance: instance,
			Reason: "缺少莫菲丝专属 MorphsSourceSpec 证据载荷",
		}}
	}
	return pluginAuditGaps(src.Plugin, op.Name, instance, op.Skill != nil, morphsClaimSpec())
}

func (morphsHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[MorphsSourceSpec](op, morphsSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return []mechanisms.Gap{{
			ID: "morphs.missing_source", Status: "unimplemented", Source: "operator_spec",
			CharID: morphsCharID, Operator: op.Name, Key: morphsSourceKey, Instance: instance,
			Reason: "缺少莫菲丝专属 MorphsSourceSpec 证据载荷",
		}}
	}
	return pluginAuditGaps(src.Plugin, op.Name, instance, operatorSkillCanActivate(spec, op, instance), morphsClaimSpec())
}

func (morphsHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	src, ok, err := getOperatorOutCustomSource[MorphsSourceSpec](out, morphsSourceKey)
	if err != nil || !ok || src == nil {
		return err
	}
	cfg, err := decodeMorphsRuntimeConfig(src)
	if err != nil {
		return err
	}
	if sk == nil || act == nil {
		return nil
	}
	switch cfg.Slot {
	case 1:
		// 瞬发手动充能技：不留持续窗口，倍率由 OnSkillActivate 精确结算
		sk.Infinite = false
		sk.Duration = 0
		act.ATK = out.ATK
		act.AtkScale = 1.0
	case 2:
		act.ATK = out.ATK * (1.0 + cfg.S2AtkPct)
		act.AtkScale = 1.0
		act.MaxTarget = cfg.S2MaxTarget
	case 3:
		act.ATK = out.ATK * (1.0 + cfg.S3AtkPct)
		act.AtkScale = 1.0
		act.MaxTarget = cfg.S3MaxTarget
	}
	return nil
}

func (morphsHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[MorphsSourceSpec](op.spec, morphsSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("morphs deploy: missing %s", morphsSourceKey)
	}
	cfg, err := decodeMorphsRuntimeConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &morphsRuntimeState{
		Config:      cfg,
		Source:      src,
		WaltzStacks: map[int]int{},
		DoTs:        map[int]*morphsCollisionDoT{},
	})
	return nil
}

func (morphsHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op == nil || op.sim == nil || op.sim.ops == nil {
		return
	}
	// 塑灵术师特性：干员离场时，其附属的卡尔顿随之退场
	for _, u := range *op.sim.ops {
		if u != nil && u.isSummon && u.owner == op && u.spec.CharID == morphsTokenID && u.alive() {
			u.retreat()
		}
	}
}

func (morphsHandler) TargetRange(o *operator) ([][2]int, bool) {
	st := morphsStateOf(o)
	if st == nil || st.Source == nil || st.Source.Plugin == nil {
		return nil, false
	}
	if o.skillActive && st.Config.Slot == 3 && len(st.Source.Plugin.SkillRangeAbsCells) > 0 {
		return st.Source.Plugin.SkillRangeAbsCells, true
	}
	return nil, false
}

func (morphsHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}

func (morphsHandler) CanDamageSleeping(op *operator) bool {
	if op == nil {
		return false
	}
	if op.spec.CharID == morphsTokenID {
		return true
	}
	st := morphsStateOf(op)
	if st == nil {
		return false
	}
	// S1 携带时技能伤害可伤害沉睡；S2/S3 技能期间所有伤害可伤害沉睡
	if st.Config.Slot == 1 {
		return true
	}
	return op.skillActive && (st.Config.Slot == 2 || st.Config.Slot == 3)
}

func (morphsHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	st := morphsStateOf(op)
	if st == nil {
		return
	}
	switch st.Config.Slot {
	case 1:
		// S1「群星高高挂」：消耗全部【击倒的卡尔顿】，对攻击范围内敌方单位与任意卡尔顿造成法术伤害
		stacks := st.S1DefeatedStacks
		st.S1DefeatedStacks = 0
		totalScale := st.Config.S1BaseAtkScale * (1.0 + st.Config.S1ExtraAtkScale*float64(stacks))
		atk := op.atk()
		cells := op.targetRange()

		if op.sim != nil && op.sim.enemies != nil {
			for _, e := range *op.sim.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if !inCells(cells, ec) {
					continue
				}
				effAtk := atk
				if morphsEnemyBlockedByOwnKalton(op, e) && st.Config.ModTraitAtkScale > 1.0 {
					effAtk *= st.Config.ModTraitAtkScale
				}
				effRES := morphsEffectiveRES(st, e)
				dmg := resolveDamage(effAtk, "MAGIC", totalScale, e.spec.DEF, effRES, 0)
				dealt := e.takeTyped(dmg, "MAGIC", op, true)
				morphsRecordDamage(e, dealt, t, verdict)
			}
		}
		// 选择攻击范围内的卡尔顿（PRTS Note 3：不检查所属；无法无视小睡 DOZE 无敌）
		if op.sim != nil && op.sim.ops != nil {
			for _, u := range *op.sim.ops {
				if u == nil || !u.alive() || u.spec.CharID != morphsTokenID {
					continue
				}
				uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
				if !inCells(cells, uc) {
					continue
				}
				dmg := resolveDamage(atk, "MAGIC", totalScale, u.spec.DEF, u.spec.RES, 0)
				u.takeWithMeta(dmg, "MAGIC", op, 1)
			}
		}
	case 3:
		// S3「美梦无尽时」：开启时立即召唤 spawn_cnt_start (4) 只卡尔顿
		for i := 0; i < st.Config.S3SpawnCntStart; i++ {
			morphsSpawnOrStackKalton(op, nil, false, t, verdict)
		}
	}
}

func (morphsHandler) OnSkillDeactivate(op *operator) {
	// 技能结束后召回上限自然回落（已存在的卡尔顿不会因上限回落被强清，仅后续不能继续新增）
}

func (morphsHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	st := morphsStateOf(op)
	if st == nil {
		return false
	}
	cells := op.targetRange()
	ignoresSleep := op.skillActive && (st.Config.Slot == 2 || st.Config.Slot == 3)

	maxTargets := 1
	atkScale := 1.0
	if op.skillActive {
		switch st.Config.Slot {
		case 2:
			if st.Config.S2MaxTarget > 0 {
				maxTargets = st.Config.S2MaxTarget
			}
		case 3:
			if st.Config.S3MaxTarget > 0 {
				maxTargets = st.Config.S3MaxTarget
			}
			if st.Config.S3AtkScale > 0 {
				atkScale = st.Config.S3AtkScale
			}
		}
	}

	// 收集候选目标：攻击范围内敌人 + 自身卡尔顿阻挡的敌人（塑灵术师特性）
	var cands []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
			continue
		}
		if e.isSleeping() && !ignoresSleep {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		inRange := inCells(cells, ec)
		blockedByOwn := morphsEnemyBlockedByOwnKalton(op, e)
		if !inRange && !blockedByOwn {
			continue
		}
		cands = append(cands, e)
	}
	if len(cands) == 0 {
		return false
	}

	// 索敌排序：S2 期间优先噩梦中的敌人，其余按嘲讽等级 + 路线进度
	prioritizeNightmare := op.skillActive && st.Config.Slot == 2
	sort.Slice(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if prioritizeNightmare {
			an, bn := a.isNightmare(), b.isNightmare()
			if an != bn {
				return an
			}
		}
		if a.spec.TauntLevel != b.spec.TauntLevel {
			return a.spec.TauntLevel > b.spec.TauntLevel
		}
		return a.progress > b.progress
	})
	if len(cands) > maxTargets {
		cands = cands[:maxTargets]
	}

	for _, target := range cands {
		effAtk := power
		if morphsEnemyBlockedByOwnKalton(op, target) && st.Config.ModTraitAtkScale > 1.0 {
			effAtk *= st.Config.ModTraitAtkScale
		}
		effRES := morphsEffectiveRES(st, target)
		dmg := resolveDamage(effAtk, "MAGIC", atkScale, target.spec.DEF, effRES, 0)
		dealt := target.takeTyped(dmg, "MAGIC", op, ignoresSleep)
		morphsRecordDamage(target, dealt, t, verdict)

		// S2：莫菲丝伤害有 20% 概率使目标沉睡（期间由 OnEnemyApplySleep 转为 6s 噩梦）
		if op.skillActive && st.Config.Slot == 2 && dealt > 0 && st.Config.S2SleepProb > 0 {
			if op.probChance(st.Config.S2SleepProb, "talent_proc", t, verdict) {
				target.applySleep(st.Config.S2SleepDuration, op, t, verdict)
			}
		}

		// S3：主目标周围 1.5 格对其他敌人溅射 + 独立 1.5 格对任意卡尔顿溅射（无视迷彩，不无视小睡）
		if op.skillActive && st.Config.Slot == 3 && st.Config.S3SplashAtkScale > 0 {
			const splashRadius = 1.5
			for _, other := range enemies {
				if other == nil || other == target || !other.alive() || other.leaked || other.offMap || other.isNeutralAlly() || other.disguisedNeutral {
					continue
				}
				if morphsDist(target.position, other.position) > splashRadius {
					continue
				}
				sAtk := power
				if morphsEnemyBlockedByOwnKalton(op, other) && st.Config.ModTraitAtkScale > 1.0 {
					sAtk *= st.Config.ModTraitAtkScale
				}
				sRES := morphsEffectiveRES(st, other)
				sDmg := resolveDamage(sAtk, "MAGIC", st.Config.S3SplashAtkScale, other.spec.DEF, sRES, 0)
				sDealt := other.takeTyped(sDmg, "MAGIC", op, true)
				morphsRecordDamage(other, sDealt, t, verdict)
			}
			for _, u := range ops {
				if u == nil || !u.alive() || u.spec.CharID != morphsTokenID {
					continue
				}
				if morphsDist(target.position, u.cell) > splashRadius {
					continue
				}
				kDmg := resolveDamage(power, "MAGIC", st.Config.S3SplashAtkScale, u.spec.DEF, u.spec.RES, 0)
				u.takeWithMeta(kDmg, "MAGIC", op, 3)
			}
		}
	}
	return true
}

func (morphsHandler) OnEnemyKilled(listener *operator, killer *operator, victim *enemy, cost *float64, t float64, verdict *Verdict) {
	st := morphsStateOf(listener)
	if st == nil || !st.Config.HasTalent1 || victim == nil {
		return
	}
	// 第一天赋：攻击范围内敌人被击倒时召唤（或堆叠）卡尔顿
	vc := [2]int{int(math.RoundToEven(victim.position[0])), int(math.RoundToEven(victim.position[1]))}
	if !inCells(listener.targetRange(), vc) {
		return
	}
	morphsSpawnOrStackKalton(listener, &vc, false, t, verdict)
}

func (morphsHandler) OnEnemyApplySleep(listener *operator, e *enemy, duration float64, src *operator, t float64, verdict *Verdict) bool {
	st := morphsStateOf(listener)
	if st == nil || !listener.alive() || !listener.skillActive || st.Config.Slot != 2 {
		return false
	}
	if e == nil || !e.alive() || e.isNightmare() {
		return false
	}
	if e.spec.Immunities != nil && e.spec.Immunities["nightmareImmune"] {
		return false
	}
	// S2 备注（Note 4）：沉睡变为固定 6 秒噩梦，惊醒阈值 40% 最大生命值，记录此时莫菲丝攻击力
	if !e.applyNightmare(6.0, 0.40, listener, listener.atk()) {
		return false
	}
	// 优先于该敌人所在位置额外召唤一只卡尔顿（允许召唤在自身攻击范围外）
	ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
	morphsSpawnOrStackKalton(listener, &ec, true, t, verdict)
	return true
}

func (morphsHandler) OnEnemyNightmareWake(owner *operator, e *enemy, atkSnap float64, wakeByDamage bool, t float64, verdict *Verdict) {
	st := morphsStateOf(owner)
	if st == nil || e == nil || !wakeByDamage {
		return
	}
	if st.Config.S2WakeAtkScale <= 0 {
		return
	}
	st.NightmareWakeCount++
	// PRTS Note 4：惊醒时使用当前攻击力 × (300% × atk_snap / atk_now)，等效基准 = atkSnap × 300%，半径 1.0，可伤害沉睡
	atkNow := owner.atk()
	scale := st.Config.S2WakeAtkScale
	if atkNow > 1e-9 && atkSnap > 0 {
		scale = st.Config.S2WakeAtkScale * (atkSnap / atkNow)
	} else {
		atkNow = atkSnap
	}
	const wakeRadius = 1.0
	if owner.sim != nil && owner.sim.enemies != nil {
		for _, other := range *owner.sim.enemies {
			if other == nil || !other.alive() || other.leaked || other.offMap || other.isNeutralAlly() || other.disguisedNeutral {
				continue
			}
			if morphsDist(e.position, other.position) > wakeRadius {
				continue
			}
			effRES := morphsEffectiveRES(st, other)
			dmg := resolveDamage(atkNow, "MAGIC", scale, other.spec.DEF, effRES, 0)
			wDealt := other.takeTyped(dmg, "MAGIC", owner, true)
			morphsRecordDamage(other, wDealt, t, verdict)
		}
	}
}

func (morphsHandler) ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64 {
	st := morphsStateOf(op)
	if st == nil || !op.skillActive || st.Config.Slot != 3 || amount <= 0 {
		return amount
	}
	// S3 仅转移物理和法术伤害（不转移真实/元素/生命流失）
	if dmgType != "PHYSICAL" && dmgType != "MAGIC" {
		return amount
	}
	// 选择生命值最低的卡尔顿（不检查所属；同血量优先仇恨值更高者）
	var target *operator
	for _, u := range ops {
		if u == nil || !u.alive() || u.spec.CharID != morphsTokenID {
			continue
		}
		if target == nil || u.hp < target.hp || (u.hp == target.hp && u.tauntLevel() > target.tauntLevel()) {
			target = u
		}
	}
	if target == nil {
		return amount
	}
	transfer := amount * st.Config.S3DamageGhostScale
	st.TransferredDamage += transfer
	// PRTS Note 5 & Note 1：以无来源生命流失（三技能传导）施加给对应卡尔顿，莫菲丝自身降至 10%
	target.takeWithMeta(transfer, "LIFE_LOSS", op, 3)
	return amount * math.Max(0, 1.0-st.Config.S3DamageMorphsResist)
}

func (morphsHandler) OnTileOperatorDeployed(listener *operator, cell [2]int, deployed *operator, ops []*operator, t float64, verdict *Verdict) {
	if listener == nil || !listener.alive() || deployed == nil || deployed == listener || deployed.isSummon {
		return
	}
	// S3 说明：干员部署在卡尔顿所在位置时会将其击倒（强制击倒）
	for _, u := range ops {
		if u == nil || !u.alive() || u.spec.CharID != morphsTokenID || u.owner != listener {
			continue
		}
		uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
		if uc != cell {
			continue
		}
		if ts := morphsTokenStateOf(u); ts != nil {
			ts.ForcedDefeat = true
		}
		u.takeWithMeta(u.hp+u.maxHP()+1, "TRUE", deployed, 0)
	}
}

func (morphsHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != morphsCharID {
			continue
		}
		st := morphsStateOf(op)
		if st == nil {
			continue
		}
		if !op.alive() {
			st.Projectiles = nil
			clear(st.DoTs)
			continue
		}
		// 1. 推进第二天赋撞击弹道（速度 3.0 格/秒）
		if len(st.Projectiles) > 0 {
			kept := st.Projectiles[:0]
			for _, pr := range st.Projectiles {
				if pr == nil || pr.target == nil || !pr.target.alive() || pr.target.leaked || pr.target.offMap {
					continue
				}
				dx := pr.target.position[0] - pr.pos[0]
				dy := pr.target.position[1] - pr.pos[1]
				dist := math.Hypot(dx, dy)
				step := pr.speed * dt
				if dist <= step || dist <= 1e-6 {
					// 命中：挂/刷新 0.5s DoT（不可叠加）
					st.DoTs[pr.target.index] = &morphsCollisionDoT{
						target:    pr.target,
						remaining: st.Config.T2DamageDuration,
						tickAccum: 0,
					}
					continue
				}
				pr.pos[0] += dx / dist * step
				pr.pos[1] += dy / dist * step
				kept = append(kept, pr)
			}
			st.Projectiles = kept
		}

		// 2. 推进第二天赋撞击 DoT（每 0.1s 造成莫菲丝攻击力 damage_scale 的法术伤害，持续 0.5s，可伤害沉睡，每次成功伤害叠 1 层【圆舞曲】）
		if len(st.DoTs) > 0 && st.Config.HasTalent2 && st.Config.T2Interval > 0 {
			atk := op.atk()
			for idx, dot := range st.DoTs {
				if dot == nil || dot.target == nil || !dot.target.alive() || dot.target.leaked || dot.target.offMap {
					delete(st.DoTs, idx)
					continue
				}
				dot.remaining -= dt
				dot.tickAccum += dt
				for dot.tickAccum+1e-9 >= st.Config.T2Interval {
					dot.tickAccum -= st.Config.T2Interval
					if !dot.target.alive() {
						break
					}
					effRES := morphsEffectiveRES(st, dot.target)
					dmg := resolveDamage(atk, "MAGIC", st.Config.T2DamageScale, dot.target.spec.DEF, effRES, 0)
					if dealt := dot.target.takeTyped(dmg, "MAGIC", op, true); dealt > 0 {
						morphsRecordDamage(dot.target, dealt, t, verdict)
						morphsAddWaltzStack(st, dot.target.index)
					}
				}
				if dot.remaining <= 1e-9 || !dot.target.alive() {
					delete(st.DoTs, idx)
				}
			}
		}
	}
}

// ---- 卡尔顿处理器（token_10073_morphs_ghost） ----

type morphsTokenHandler struct{}

func (morphsTokenHandler) CharID() string { return morphsTokenID }

func (morphsTokenHandler) AcceptsFriendlyHealing(o *operator) bool {
	// PRTS 卡尔顿备注：持有禁疗
	return false
}

func (morphsTokenHandler) CanDamageSleeping(o *operator) bool {
	// PRTS 卡尔顿备注：可以攻击沉睡单位，自己的伤害亦可伤害沉睡单位
	return true
}

func (morphsTokenHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}

func (morphsTokenHandler) ModifyBlockCount(o *operator, cur int) int {
	ts := morphsTokenStateOf(o)
	if ts == nil || !ts.Stacked {
		return cur
	}
	add := 1
	if o.owner != nil {
		if st := morphsStateOf(o.owner); st != nil && st.Config.T1BlockCnt > 0 {
			add = st.Config.T1BlockCnt
		}
	}
	return cur + add
}

func (morphsTokenHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	// 卡尔顿攻击范围 0-1（仅自身格），法术伤害，可伤害沉睡；堆叠时额外造成 1 次近战法术伤害（共 2 段）
	tc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	var target *enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral || e.spec.IsFlying {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if ec != tc && e.blockedBy != op {
			continue
		}
		if target == nil || e.spec.TauntLevel > target.spec.TauntLevel || (e.spec.TauntLevel == target.spec.TauntLevel && e.progress > target.progress) {
			target = e
		}
	}
	if target == nil {
		return false
	}
	hits := 1
	if ts := morphsTokenStateOf(op); ts != nil && ts.Stacked {
		hits = 2
	}
	ownerSt := morphsStateOf(op.owner)
	for h := 0; h < hits; h++ {
		if !target.alive() {
			break
		}
		dmg := resolveDamage(power, "MAGIC", 1.0, target.spec.DEF, target.effectiveRes(0), 0)
		dealt := target.takeTyped(dmg, "MAGIC", op, true)
		morphsRecordDamage(target, dealt, t, verdict)
		if dealt > 0 && ownerSt != nil {
			// 第二天赋：卡尔顿对敌人造成伤害时，为其施加 1 层永久【圆舞曲】
			if ownerSt.Config.HasTalent2 {
				morphsAddWaltzStack(ownerSt, target.index)
			}
			// S2：卡尔顿的伤害也有 20% 概率使目标沉睡
			if op.owner != nil && op.owner.skillActive && ownerSt.Config.Slot == 2 && ownerSt.Config.S2SleepProb > 0 {
				if op.owner.probChance(ownerSt.Config.S2SleepProb, "talent_proc", t, verdict) {
					target.applySleep(ownerSt.Config.S2SleepDuration, op, t, verdict)
				}
			}
		}
	}
	return true
}

func (morphsTokenHandler) OnPreFatalDamage(o *operator, amount float64, dmgType string, srcOp *operator, fromSkillSlot int) bool {
	if o == nil || o.spec.CharID != morphsTokenID {
		return false
	}
	owner := o.owner
	ownerSt := morphsStateOf(owner)
	ts := morphsTokenStateOf(o)
	if owner == nil || ownerSt == nil || ts == nil {
		return false
	}
	var t float64
	var verdict *Verdict
	if o.sim != nil {
		if o.sim.time != nil {
			t = *o.sim.time
		}
		verdict = o.sim.verdict
	}

	// 强制击倒（如干员部署踩踏）：不触发重生/降级，堆叠时触发 2 次随机撞击
	if ts.ForcedDefeat {
		hits := 1
		if ts.Stacked {
			hits = 2
		}
		morphsOnKaltonTriggered(owner, ownerSt, o, hits, true, t, verdict)
		return false
	}

	// PRTS Note 1 必定重生精确判据：
	// ① 堆叠的卡尔顿被莫菲丝 S1 或 S3 的攻击伤害导致「变回普通卡尔顿」（不含 S3 传导生命流失）
	// ② 普通卡尔顿被击倒且击杀来源为莫菲丝（含 S3 传导生命流失）
	isMorphsSrc := srcOp != nil && srcOp.spec.CharID == morphsCharID
	guaranteed := false
	if ts.Stacked {
		if isMorphsSrc && (fromSkillSlot == 1 || fromSkillSlot == 3) && dmgType != "LIFE_LOSS" {
			guaranteed = true
		}
	} else {
		if isMorphsSrc {
			guaranteed = true
		}
	}

	rebirth := guaranteed
	if !rebirth && ownerSt.Config.T1SpawnProb > 0 {
		rebirth = owner.probChance(ownerSt.Config.T1SpawnProb, "talent_proc", t, verdict)
	}

	if rebirth {
		// 重生：取消致命伤害，满血回复；堆叠态重生时保持堆叠不变回普通
		o.hp = o.maxHP()
		ownerSt.RebirthCount++
		morphsOnKaltonTriggered(owner, ownerSt, o, 1, false, t, verdict)
		return true
	}

	if ts.Stacked {
		// 堆叠卡尔顿未触发重生 -> 变回普通卡尔顿并回复全部生命值
		ts.Stacked = false
		o.hp = o.maxHP()
		morphsOnKaltonTriggered(owner, ownerSt, o, 1, false, t, verdict)
		return true
	}

	// 真正被击倒
	morphsOnKaltonTriggered(owner, ownerSt, o, 1, true, t, verdict)
	return false
}

// ---- 内部辅助逻辑 ----

func morphsEffectiveRES(st *morphsRuntimeState, e *enemy) float64 {
	res := e.effectiveRes(0)
	if st == nil || !st.Config.HasTalent2 || st.Config.T2PenPerStack <= 0 {
		return res
	}
	stacks := st.WaltzStacks[e.index]
	if stacks <= 0 {
		return res
	}
	return math.Max(0, res-float64(stacks)*st.Config.T2PenPerStack)
}

func morphsAddWaltzStack(st *morphsRuntimeState, enemyIdx int) {
	if st == nil || st.Config.T2MaxStackCnt <= 0 {
		return
	}
	cur := st.WaltzStacks[enemyIdx]
	if cur < st.Config.T2MaxStackCnt {
		st.WaltzStacks[enemyIdx] = cur + 1
	}
}

func morphsEnemyBlockedByOwnKalton(owner *operator, e *enemy) bool {
	if owner == nil || e == nil || e.blockedBy == nil {
		return false
	}
	b := e.blockedBy
	return b.alive() && b.isSummon && b.owner == owner && b.spec.CharID == morphsTokenID
}

func morphsDist(a, b [2]float64) float64 {
	return math.Hypot(a[0]-b[0], a[1]-b[1])
}

func morphsCurrentTokenCap(op *operator, st *morphsRuntimeState) int {
	capCnt := st.Config.T1MaxTokenCnt
	if op.skillActive {
		switch st.Config.Slot {
		case 2:
			capCnt += st.Config.S2TokenCntAdd
		case 3:
			capCnt += st.Config.S3TokenCntAdd
		}
	}
	return capCnt
}

func morphsActiveOwnKaltons(op *operator) []*operator {
	if op == nil || op.sim == nil || op.sim.ops == nil {
		return nil
	}
	var res []*operator
	for _, u := range *op.sim.ops {
		if u != nil && u.alive() && u.isSummon && u.owner == op && u.spec.CharID == morphsTokenID {
			res = append(res, u)
		}
	}
	return res
}

func morphsOnKaltonTriggered(owner *operator, st *morphsRuntimeState, kalton *operator, collisionCount int, trueDeath bool, t float64, verdict *Verdict) {
	// 1. S1【击倒的卡尔顿】叠层（每次击倒/重生/堆叠降级 +1，至多 5 层）
	if st.Config.Slot == 1 && st.Config.S1MaxStackCnt > 0 && st.S1DefeatedStacks < st.Config.S1MaxStackCnt {
		st.S1DefeatedStacks++
	}
	// 2. 第二天赋随机撞击（周围十二格 / 曼哈顿距离 <= 2 且非自身，或半径 <= max(range_radius, 2.0)）
	if st.Config.HasTalent2 && owner.sim != nil && owner.sim.enemies != nil {
		kc := [2]int{int(math.RoundToEven(kalton.cell[0])), int(math.RoundToEven(kalton.cell[1]))}
		var targets []*enemy
		for _, e := range *owner.sim.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
				continue
			}
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			md := int(math.Abs(float64(ec[0]-kc[0])) + math.Abs(float64(ec[1]-kc[1])))
			if md <= 2 {
				targets = append(targets, e)
			}
		}
		if len(targets) > 0 {
			for c := 0; c < collisionCount; c++ {
				idx := 0
				if len(targets) > 1 {
					idx = owner.ensureProbRNG().pick(len(targets))
				}
				st.Projectiles = append(st.Projectiles, &morphsCollisionProjectile{
					pos:    kalton.cell,
					target: targets[idx],
					speed:  3.0,
				})
				st.CollisionCount++
			}
		}
	}
	// 3. S3 期间卡尔顿真正被击倒时有 25% 概率在其他位置额外生成 1 只卡尔顿
	if trueDeath && owner.skillActive && st.Config.Slot == 3 && st.Config.S3SkillSpawnProb > 0 {
		if owner.probChance(st.Config.S3SkillSpawnProb, "talent_proc", t, verdict) {
			kc := [2]int{int(math.RoundToEven(kalton.cell[0])), int(math.RoundToEven(kalton.cell[1]))}
			morphsSpawnOrStackKaltonExclude(owner, nil, &kc, false, t, verdict)
		}
	}
}

func morphsSpawnOrStackKalton(owner *operator, preferCell *[2]int, allowOutsideRange bool, t float64, verdict *Verdict) bool {
	return morphsSpawnOrStackKaltonExclude(owner, preferCell, nil, allowOutsideRange, t, verdict)
}

func morphsSpawnOrStackKaltonExclude(owner *operator, preferCell *[2]int, excludeCell *[2]int, allowOutsideRange bool, t float64, verdict *Verdict) bool {
	st := morphsStateOf(owner)
	if st == nil || owner == nil || !owner.alive() || owner.sim == nil || owner.sim.ops == nil {
		return false
	}
	active := morphsActiveOwnKaltons(owner)
	capCnt := morphsCurrentTokenCap(owner, st)

	if len(active) < capCnt {
		if cell, ok := morphsPickSpawnCell(owner, st, preferCell, excludeCell, allowOutsideRange); ok {
			if morphsSpawnKaltonAt(owner, st, cell, t, verdict) {
				st.SpawnedCount++
				return true
			}
		}
	}
	// 无法再次召唤 -> 使一只未堆叠的卡尔顿额外堆叠一只，并立刻回复其全部生命值
	for _, k := range active {
		ts := morphsTokenStateOf(k)
		if ts != nil && !ts.Stacked {
			ts.Stacked = true
			k.hp = k.maxHP()
			st.StackedCount++
			return true
		}
	}
	return false
}

func morphsPickSpawnCell(owner *operator, st *morphsRuntimeState, preferCell *[2]int, excludeCell *[2]int, allowOutsideRange bool) ([2]int, bool) {
	occupied := map[[2]int]bool{}
	if owner.sim != nil && owner.sim.ops != nil {
		for _, u := range *owner.sim.ops {
			if u != nil && u.alive() {
				uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
				occupied[uc] = true
			}
		}
	}
	isMeleeValid := func(c [2]int) bool {
		if occupied[c] {
			return false
		}
		if excludeCell != nil && c == *excludeCell {
			return false
		}
		if st.Source != nil && st.Source.Plugin != nil && len(st.Source.Plugin.DeployableMeleeCells) > 0 {
			return inCells(st.Source.Plugin.DeployableMeleeCells, c)
		}
		if st.Source != nil && st.Source.Plugin != nil && len(st.Source.Plugin.WalkableCells) > 0 {
			return inCells(st.Source.Plugin.WalkableCells, c)
		}
		return true
	}

	if preferCell != nil && isMeleeValid(*preferCell) {
		if allowOutsideRange || inCells(owner.targetRange(), *preferCell) {
			return *preferCell, true
		}
	}

	// 优先在莫菲丝攻击范围内挑选可用近战格
	rangeCells := owner.targetRange()
	var cands [][2]int
	for _, c := range rangeCells {
		if isMeleeValid(c) {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 && allowOutsideRange && st.Source != nil && st.Source.Plugin != nil {
		for _, c := range st.Source.Plugin.DeployableMeleeCells {
			if isMeleeValid(c) {
				cands = append(cands, c)
			}
		}
	}
	if len(cands) == 0 {
		return [2]int{}, false
	}
	ref := owner.cell
	if preferCell != nil {
		ref = [2]float64{float64(preferCell[0]), float64(preferCell[1])}
	}
	sort.Slice(cands, func(i, j int) bool {
		di := math.Hypot(float64(cands[i][0])-ref[0], float64(cands[i][1])-ref[1])
		dj := math.Hypot(float64(cands[j][0])-ref[0], float64(cands[j][1])-ref[1])
		if di != dj {
			return di < dj
		}
		if cands[i][0] != cands[j][0] {
			return cands[i][0] < cands[j][0]
		}
		return cands[i][1] < cands[j][1]
	})
	return cands[0], true
}

func morphsSpawnKaltonAt(owner *operator, st *morphsRuntimeState, cell [2]int, t float64, verdict *Verdict) bool {
	if owner == nil || owner.sim == nil || owner.sim.ops == nil || st == nil || st.Source == nil {
		return false
	}
	st.NextTokenSeq++
	tok := st.Source.Token
	tokSpec := OperatorSpec{
		CharID:         morphsTokenID,
		Name:           fmt.Sprintf("卡尔顿#%d", st.NextTokenSeq),
		Cell:           cell,
		Range:          [][2]int{cell},
		MaxHP:          tok.MaxHP,
		ATK:            tok.ATK,
		DEF:            tok.DEF,
		RES:            tok.RES,
		BlockCnt:       tok.BlockCnt,
		AttackInterval: tok.BaseAttackTime,
		DamageType:     "MAGIC",
		DeployCost:     0,
		RedeployTime:   tok.RespawnTime,
		RNGSeed:        operatorProbSeed(owner.spec) ^ uint64(st.NextTokenSeq*1315423911),
	}
	ctx := &EntityDeployContext{
		Spec:    owner.sim.spec,
		T:       t,
		Cost:    owner.sim.cost,
		Ops:     owner.sim.ops,
		Enemies: owner.sim.enemies,
		OnField: owner.sim.onField,
		Verdict: verdict,
		Sim:     owner.sim,
	}
	if owner.sim.frame != nil {
		ctx.Frame = *owner.sim.frame
	}
	summon, err := ctx.SpawnSummon(owner, tokSpec, 0, 0)
	if err != nil || summon == nil {
		return false
	}
	summon.unhealable = true
	setOperatorState(summon, &morphsTokenState{})
	return true
}

func morphsRecordDamage(target *enemy, dealt float64, t float64, verdict *Verdict) {
	if target == nil || dealt <= 0 {
		return
	}
	if verdict != nil {
		verdict.DamageDealt += dealt
	}
	if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
		target.deathTime = t
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "kill", Who: target.spec.Name,
			})
		}
	}
}
