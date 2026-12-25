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
	toledoCharID     = "char_393_toledo"
	toledoSourceKey  = "toledo_source"
	toledoModuleID   = "uniequip_002_toledo"
	toledoTokenID    = "token_10067_toledo_tldptm"
	toledoFragileKey = "toledo_aristocratic_bloodline_fragile"
)

type toledoHandler struct{}

func init() {
	core.RegisterImplementedOperator(toledoCharID, "德·托莱多")
	registerOperatorHandler(toledoHandler{})
}

func (toledoHandler) CharID() string { return toledoCharID }

var toledoClaim = PluginClaimSpec{
	AllowedModules: map[string]bool{
		toledoModuleID: true,
	},
	TraitKeys: map[string]bool{},
	TalentKeys: map[string]bool{
		"damage_scale":        true,
		"sp_recovery_per_sec": true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":        true,
			"attack@atk": true,
		},
		2: {
			"talent@s2_talent_scale": true,
			"not_combat":             true,
		},
	},
}

type toledoConfig struct {
	Elite         int
	Level         int
	Potential     int
	Slot          int
	SkillLevel    int
	ModuleID      string
	ModuleLevel   int
	DamageScale   float64 // 天赋脆弱总倍率 (1.0 表示无天赋，1.08~1.21 表示 8%~21% 脆弱)
	ModSPPerSec   float64 // 模组「贵族义务」范围内存在精英/领袖时技力自然恢复速度加成 (+0.25/s)
	S1AtkPct      float64 // S1 攻击力加成比例
	S1WeakPct     float64 // S1 虚弱攻击力修正 (负数，如 -0.15 ~ -0.25)
	S2TalentScale float64 // S2 天赋效果放大倍率 (1.1 ~ 2.0)
	S2TrembleDur  float64 // S2 征服者传说登场战栗持续时间 (2.0 ~ 7.0s)

	TokenName     string
	TokenHP       float64
	TokenDEF      float64
	TokenRES      float64
	TokenBlockCnt int
	TokenDuration float64

	DeployableMeleeCells [][2]int
	WalkableCells        [][2]int
}

type toledoRuntime struct {
	cfg             toledoConfig
	hasEliteInRange bool
	fragileMarked   []*enemy
	weakened        map[int]bool
	trembling       map[*enemy]float64
	tokenOp         *operator
	tokenExpireAt   float64
}

func toledoExtractTokenDuration(rawToken json.RawMessage) float64 {
	var tok struct {
		Talents []struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"talents"`
	}
	if json.Unmarshal(rawToken, &tok) != nil {
		return 0
	}
	for _, tg := range tok.Talents {
		for _, cRaw := range tg.Candidates {
			nums, _, _ := extractRawBlackboardMap(cRaw)
			if v, ok := nums["duration"]; ok && v > 0 {
				return v
			}
		}
	}
	return 0
}

func toledoDecode(s *PluginSourceSpec) (*toledoConfig, error) {
	invalid := fmt.Errorf("invalid Toledo skill, talent, token or module source")
	if s == nil || !s.ConsumerImplemented || s.CharID != toledoCharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 || s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > 2 || s.Slot > s.Elite+1 || s.OperatorSkill == nil {
		return nil, invalid
	}
	if s.OperatorSkill.ID != fmt.Sprintf("skchr_toledo_%d", s.Slot) || s.SkillID != s.OperatorSkill.ID {
		return nil, invalid
	}
	if s.ModuleID != "" {
		if s.ModuleID != toledoModuleID || s.Elite != 2 || s.Level < 50 || s.ModuleLevel < 1 || s.ModuleLevel > 3 {
			return nil, invalid
		}
	} else if s.ModuleLevel != 0 {
		return nil, invalid
	}

	cfg := &toledoConfig{
		Elite:                s.Elite,
		Level:                s.Level,
		Potential:            s.Potential,
		Slot:                 s.Slot,
		SkillLevel:           s.SkillLevel,
		ModuleID:             s.ModuleID,
		ModuleLevel:          s.ModuleLevel,
		DamageScale:          1.0,
		DeployableMeleeCells: append([][2]int(nil), s.DeployableMeleeCells...),
		WalkableCells:        append([][2]int(nil), s.WalkableCells...),
	}

	for _, tal := range s.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["damage_scale"]; ok && v > 0 {
			cfg.DamageScale = v
		}
	}
	for _, mTal := range s.ModuleTalentOverrides {
		nums, _, _ := extractRawBlackboardMap(mTal)
		if v, ok := nums["sp_recovery_per_sec"]; ok && v > 0 {
			cfg.ModSPPerSec = v
		}
		if v, ok := nums["damage_scale"]; ok && v > 0 {
			cfg.DamageScale = v
		}
	}
	if s.Elite >= 1 && cfg.DamageScale <= 1.0 {
		return nil, invalid
	}
	if s.ModuleID != "" && cfg.ModSPPerSec <= 0 {
		return nil, invalid
	}

	skNums, _, _ := extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch s.Slot {
	case 1:
		cfg.S1AtkPct = skNums["atk"]
		cfg.S1WeakPct = skNums["attack@atk"]
		if cfg.S1AtkPct <= 0 || cfg.S1WeakPct >= 0 {
			return nil, invalid
		}
	case 2:
		cfg.S2TalentScale = skNums["talent@s2_talent_scale"]
		cfg.S2TrembleDur = skNums["not_combat"]
		if cfg.S2TalentScale <= 1.0 || cfg.S2TrembleDur <= 0 {
			return nil, invalid
		}
	}

	rawToken := s.Evidence["token"]
	if len(rawToken) > 0 {
		if ts, ok := interpolateTokenCharStats(rawToken, s.Elite, s.Level); ok {
			cfg.TokenName = ts.Name
			cfg.TokenHP = ts.MaxHP
			cfg.TokenDEF = ts.DEF
			cfg.TokenRES = ts.RES
			cfg.TokenBlockCnt = ts.BlockCnt
		}
		cfg.TokenDuration = toledoExtractTokenDuration(rawToken)
	}
	if s.Slot == 2 {
		if cfg.TokenHP <= 0 || cfg.TokenBlockCnt <= 0 || cfg.TokenDuration <= 0 {
			return nil, invalid
		}
		if cfg.TokenName == "" {
			cfg.TokenName = "征服者传说"
		}
	}
	return cfg, nil
}

func (toledoHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	charRecords, err := loadExcelTableRecords("character_table")
	if err != nil {
		return err
	}
	if rawTok, ok := charRecords[toledoTokenID]; ok && len(rawTok) > 0 {
		if src.Evidence == nil {
			src.Evidence = map[string]json.RawMessage{}
		}
		src.Evidence["token"] = append(json.RawMessage(nil), rawTok...)
	}
	if _, err := toledoDecode(src); err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	return setOperatorOutCustomSource(out, toledoSourceKey, src)
}

func (toledoHandler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, _ *SkillSpec, act *Profile) error {
	src, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, toledoSourceKey)
	if err != nil {
		return err
	}
	cfg, err := toledoDecode(src)
	if err != nil {
		return err
	}
	out.DamageType = "MAGIC"
	if act != nil {
		act.DamageType = "MAGIC"
		if cfg.Slot == 1 {
			act.ATK = out.ATK * (1.0 + cfg.S1AtkPct)
		}
	}
	return nil
}

func toledoGaps(s *PluginSourceSpec, name string, instance int, skillActivates bool) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	if s != nil {
		gaps = pluginAuditGaps(s, name, instance, skillActivates, toledoClaim)
	}
	if _, err := toledoDecode(s); err != nil {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "toledo.invalid_source",
			CharID:   toledoCharID,
			Operator: name,
			Instance: instance,
			Status:   "unimplemented",
			Source:   "operator_spec",
			Reason:   err.Error(),
		})
	}
	return gaps
}

func (toledoHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, toledoSourceKey)
	return toledoGaps(src, out.Name, row.PlanIdx, skillActivates), true
}

func (toledoHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](op, toledoSourceKey)
	return toledoGaps(src, op.Name, instance, op.Skill != nil)
}

func (h toledoHandler) RemainingGapsForSpec(_ *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	return h.RemainingGaps(op, instance)
}

func (toledoHandler) OnDeploy(op *operator, spec *Spec, _ float64, _ *Verdict) error {
	src, _, err := getOperatorSpecCustomSource[PluginSourceSpec](op.spec, toledoSourceKey)
	if err != nil {
		return err
	}
	cfg, err := toledoDecode(src)
	if err != nil {
		return err
	}
	if spec != nil && len(spec.WalkableCells) > 0 && len(cfg.WalkableCells) == 0 {
		cfg.WalkableCells = append([][2]int(nil), spec.WalkableCells...)
	}
	setOperatorState(op, &toledoRuntime{
		cfg:       *cfg,
		weakened:  make(map[int]bool),
		trembling: make(map[*enemy]float64),
	})
	return nil
}

func (rt *toledoRuntime) clearFragile() {
	for _, e := range rt.fragileMarked {
		if e == nil {
			continue
		}
		live := e.fragile.Buffs[:0]
		for _, b := range e.fragile.Buffs {
			if b.Name == toledoFragileKey {
				continue
			}
			live = append(live, b)
		}
		e.fragile.Buffs = live
	}
	rt.fragileMarked = rt.fragileMarked[:0]
}

func (rt *toledoRuntime) clearWeakened() {
	for k := range rt.weakened {
		delete(rt.weakened, k)
	}
}

func (rt *toledoRuntime) currentFragileRatio(skillActive bool) float64 {
	base := rt.cfg.DamageScale - 1.0
	if base <= 0 {
		return 0
	}
	if skillActive && rt.cfg.Slot == 2 && rt.cfg.S2TalentScale > 0 {
		return base * rt.cfg.S2TalentScale
	}
	return base
}

func toledoEnemyLive(e *enemy) bool {
	return e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly()
}

func toledoEnemyInRangeAndBlocked(op *operator, rng [][2]int, e *enemy) bool {
	if !toledoEnemyLive(e) || e.blockedBy == nil || !e.blockedBy.alive() {
		return false
	}
	return inCells(rng, cellOf(e.position))
}

func toledoHasEliteInRange(op *operator, enemies []*enemy) bool {
	if op == nil || !op.alive() {
		return false
	}
	rng := op.targetRange()
	for _, e := range enemies {
		if !toledoEnemyLive(e) || !isEliteOrBoss(e) {
			continue
		}
		if inCells(rng, cellOf(e.position)) {
			return true
		}
	}
	return false
}

func (toledoHandler) ModifySPRate(op *operator, curRate float64) float64 {
	if op == nil || !op.alive() {
		return curRate
	}
	rt, ok := getOperatorState[toledoRuntime](op)
	if !ok || rt.cfg.ModSPPerSec <= 0 {
		return curRate
	}
	hasElite := rt.hasEliteInRange
	if op.sim != nil && op.sim.enemies != nil {
		hasElite = toledoHasEliteInRange(op, *op.sim.enemies)
		rt.hasEliteInRange = hasElite
	}
	if hasElite {
		return curRate + rt.cfg.ModSPPerSec
	}
	return curRate
}

func (toledoHandler) EnemyAtkModifierFor(op *operator, enemyIndex int) float64 {
	if op == nil || !op.alive() || !op.skillActive {
		return 0
	}
	rt, ok := getOperatorState[toledoRuntime](op)
	if !ok || rt.cfg.Slot != 1 || rt.cfg.S1WeakPct == 0 {
		return 0
	}
	if op.sim != nil && op.sim.enemies != nil {
		rng := op.targetRange()
		for _, e := range *op.sim.enemies {
			if e != nil && e.index == enemyIndex {
				if toledoEnemyInRangeAndBlocked(op, rng, e) {
					return rt.cfg.S1WeakPct
				}
				return 0
			}
		}
	}
	if rt.weakened[enemyIndex] {
		return rt.cfg.S1WeakPct
	}
	return 0
}

func toledoPickTokenCell(op *operator, rt *toledoRuntime) ([2]int, bool) {
	rng := op.targetRange()
	if len(rng) == 0 {
		return [2]int{}, false
	}
	occupied := map[[2]int]bool{}
	if op.sim != nil && op.sim.ops != nil {
		for _, u := range *op.sim.ops {
			if u != nil && u.alive() {
				occupied[cellOf(u.cell)] = true
			}
		}
	}
	selfCell := cellOf(op.cell)
	isMeleeValid := func(c [2]int) bool {
		if occupied[c] {
			return false
		}
		if len(rt.cfg.DeployableMeleeCells) > 0 {
			return inCells(rt.cfg.DeployableMeleeCells, c)
		}
		if len(rt.cfg.WalkableCells) > 0 {
			return inCells(rt.cfg.WalkableCells, c)
		}
		return c != selfCell
	}
	var cands [][2]int
	for _, c := range rng {
		if isMeleeValid(c) {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		return [2]int{}, false
	}
	enemyCells := map[[2]int]bool{}
	if op.sim != nil && op.sim.enemies != nil {
		for _, e := range *op.sim.enemies {
			if toledoEnemyLive(e) && !e.spec.IsFlying {
				enemyCells[cellOf(e.position)] = true
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		ei, ej := enemyCells[cands[i]], enemyCells[cands[j]]
		if ei != ej {
			return ei
		}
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
	return cands[0], true
}

func (toledoHandler) OnSkillActivate(op *operator, t float64, _ bool, verdict *Verdict) {
	rt, ok := getOperatorState[toledoRuntime](op)
	if !ok || rt.cfg.Slot != 2 {
		return
	}
	// 若前一个征服者传说仍在场，先离场清理再召唤新的
	if rt.tokenOp != nil && rt.tokenOp.alive() {
		rt.tokenOp.dismissSummonOnOwnerExit(t, verdict)
		rt.tokenOp = nil
	}
	edCtx := op.entityDeployContext()
	if edCtx == nil {
		return
	}
	cell, found := toledoPickTokenCell(op, rt)
	if !found {
		return
	}
	tokSpec := OperatorSpec{
		CharID:         toledoTokenID,
		Name:           rt.cfg.TokenName,
		Cell:           cell,
		Range:          [][2]int{cell},
		MaxHP:          rt.cfg.TokenHP,
		ATK:            0,
		DEF:            rt.cfg.TokenDEF,
		RES:            rt.cfg.TokenRES,
		BlockCnt:       rt.cfg.TokenBlockCnt,
		AttackInterval: 0,
		DamageType:     "PHYSICAL",
		DeployCost:     0,
		RNGSeed:        operatorProbSeed(op.spec) ^ 0x701ed0,
	}
	summon, err := edCtx.SpawnSummon(op, tokSpec, 0, 0)
	if err != nil || summon == nil {
		return
	}
	rt.tokenOp = summon
	rt.tokenExpireAt = t + rt.cfg.TokenDuration
	edCtx.RecordEvent("entity_deploy", summon.spec.Name)
	trace("ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d slots=0 cost=0",
		t, op.spec.Name, summon.spec.Name, cell[0], cell[1])

	// 征服者传说出现时，使附近（x-4，即 3x3 九宫格）敌人战栗 not_combat 秒
	if rt.cfg.S2TrembleDur > 0 && op.sim != nil && op.sim.enemies != nil {
		for _, e := range *op.sim.enemies {
			if !toledoEnemyLive(e) {
				continue
			}
			if e.spec.Immunities != nil && e.spec.Immunities["disarmedCombatImmune"] {
				continue
			}
			ec := cellOf(e.position)
			dx := ec[0] - cell[0]
			if dx < 0 {
				dx = -dx
			}
			dy := ec[1] - cell[1]
			if dy < 0 {
				dy = -dy
			}
			if dx <= 1 && dy <= 1 {
				if rt.trembling[e] < rt.cfg.S2TrembleDur {
					rt.trembling[e] = rt.cfg.S2TrembleDur
				}
			}
		}
	}
}

func (toledoHandler) OnSkillDeactivate(op *operator) {
	if rt, ok := getOperatorState[toledoRuntime](op); ok {
		rt.clearWeakened()
	}
}

func (toledoHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op.skillActive {
		deactivate(op)
	}
	if rt, ok := getOperatorState[toledoRuntime](op); ok {
		rt.clearFragile()
		rt.clearWeakened()
		for k := range rt.trembling {
			delete(rt.trembling, k)
		}
		if rt.tokenOp != nil && rt.tokenOp.alive() {
			rt.tokenOp.dismissSummonOnOwnerExit(t, verdict)
		}
		rt.tokenOp = nil
	}
	setOperatorState(op, nil)
}

func (toledoHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, _ *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != toledoCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[toledoRuntime](op)
		if !ok {
			continue
		}
		// 1. 模组「贵族义务」检测范围内是否存在精英或领袖敌人
		if rt.cfg.ModSPPerSec > 0 {
			rt.hasEliteInRange = toledoHasEliteInRange(op, enemies)
		} else {
			rt.hasEliteInRange = false
		}

		// 2. 征服者传说持续时间到期清理
		if rt.tokenOp != nil {
			if !rt.tokenOp.alive() {
				rt.tokenOp = nil
			} else if t >= rt.tokenExpireAt-1e-9 {
				rt.tokenOp.dismissSummonOnOwnerExit(t, verdict)
				rt.tokenOp = nil
			}
		}

		// 3. 推进战栗计时器
		for e, left := range rt.trembling {
			if !toledoEnemyLive(e) || left <= dt+1e-9 {
				delete(rt.trembling, e)
			} else {
				rt.trembling[e] = left - dt
			}
		}

		// 4. 刷新天赋脆弱与 S1 虚弱（均仅对攻击范围内被阻挡的敌人生效）
		rt.clearFragile()
		rt.clearWeakened()
		rng := op.targetRange()
		fragileRatio := rt.currentFragileRatio(op.skillActive)
		applyWeak := op.skillActive && rt.cfg.Slot == 1 && rt.cfg.S1WeakPct != 0
		if fragileRatio > 0 || applyWeak {
			for _, e := range enemies {
				if !toledoEnemyInRangeAndBlocked(op, rng, e) {
					continue
				}
				if fragileRatio > 0 {
					e.fragile.Add(toledoFragileKey, fragileRatio, math.Inf(1))
					rt.fragileMarked = append(rt.fragileMarked, e)
				}
				if applyWeak {
					rt.weakened[e.index] = true
				}
			}
		}
	}
}

func toledoTrembleBlocked(e *enemy, ops []*operator) bool {
	if e == nil || e.blockedBy == nil || !e.blockedBy.alive() {
		return false
	}
	for _, op := range ops {
		if op != nil && op.spec.CharID == toledoCharID && op.alive() {
			if rt, ok := getOperatorState[toledoRuntime](op); ok && rt.trembling[e] > 0 {
				return true
			}
		}
	}
	return false
}
