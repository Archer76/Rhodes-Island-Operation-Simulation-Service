package main

import (
	"encoding/json"
	"fmt"
	"math"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	rolandCharID    = "char_4240_roland"
	rolandTokenID   = "token_10072_roland_rabbtr"
	rolandSourceKey = "roland_source"
)

func init() {
	core.RegisterImplementedOperator(rolandCharID, "罗兰")
	registerOperatorHandler(rolandHandler{})
	registerOperatorHandler(rolandTokenHandler{})
}

var rolandClaimSpec = PluginClaimSpec{
	AllowedModules: map[string]bool{},
	TalentKeys: map[string]bool{
		"cnt":       true,
		"atk_scale": true,
		"tokenKey":  true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk": true,
		},
		2: {
			"atk":                  true,
			"attack_speed":         true,
			"attack@max_target":    true,
			"attack@def":           true,
			"attack@buff_duration": true,
		},
	},
}

type RolandTokenStats struct {
	MaxHP          float64 `json:"max_hp"`
	ATK            float64 `json:"atk"`
	DEF            float64 `json:"def"`
	RES            float64 `json:"res"`
	BlockCnt       int     `json:"block_cnt"`
	BaseAttackTime float64 `json:"base_attack_time"`
	Cost           int     `json:"cost"`
	RespawnTime    float64 `json:"respawn_time"`
}

type RolandSourceSpec struct {
	Plugin *PluginSourceSpec `json:"plugin"`
	Token  RolandTokenStats  `json:"token"`
}

type RolandConfig struct {
	Elite       int
	Potential   int
	Slot        int
	SkillLevel  int
	T1MaxCnt    int
	T1AtkScale  float64
	S1AtkPct    float64
	S2AtkPct    float64
	S2Aspd      float64
	S2MaxTarget int
	S2DefMul    float64
	S2DefDur    float64
}

type RolandRuntime struct {
	Config         RolandConfig
	Source         *RolandSourceSpec
	ActiveToken    *operator
	TokenRange     [][2]int
	TokenReadyAt   float64
	DefDebuffUntil map[int]float64
	NextTokenSeq   int
}

func resolveRolandTokenStats(elite, level int) (RolandTokenStats, error) {
	tbl, err := cachedExcelRawRecords("roland", "character_table", rolandTokenID)
	if err != nil {
		return RolandTokenStats{}, err
	}
	raw, ok := tbl[rolandTokenID]
	if !ok || len(raw) == 0 {
		return RolandTokenStats{}, fmt.Errorf("roland source: %s missing in character_table", rolandTokenID)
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
				} `json:"data"`
			} `json:"attributesKeyFrames"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil {
		return RolandTokenStats{}, err
	}
	if len(tok.Phases) == 0 {
		return RolandTokenStats{}, fmt.Errorf("roland source: %s has no phases", rolandTokenID)
	}
	pIdx := elite
	if pIdx < 0 {
		pIdx = 0
	}
	if pIdx >= len(tok.Phases) {
		pIdx = len(tok.Phases) - 1
	}
	kfs := tok.Phases[pIdx].AttributesKeyFrames
	if len(kfs) == 0 {
		return RolandTokenStats{}, fmt.Errorf("roland source: %s phase %d has no keyframes", rolandTokenID, pIdx)
	}
	a, b := kfs[0], kfs[len(kfs)-1]
	ratio := 0.0
	if b.Level > a.Level {
		ratio = math.Max(0, math.Min(1, float64(level-a.Level)/float64(b.Level-a.Level)))
	}
	lerp := func(x, y float64) float64 { return x + (y-x)*ratio }
	return RolandTokenStats{
		MaxHP:          math.Round(lerp(a.Data.MaxHP, b.Data.MaxHP)),
		ATK:            math.Round(lerp(a.Data.ATK, b.Data.ATK)),
		DEF:            math.Round(lerp(a.Data.DEF, b.Data.DEF)),
		RES:            lerp(a.Data.MagicResistance, b.Data.MagicResistance),
		BlockCnt:       a.Data.BlockCnt,
		BaseAttackTime: a.Data.BaseAttackTime,
		Cost:           a.Data.Cost,
		RespawnTime:    a.Data.RespawnTime,
	}, nil
}

func parseRolandConfig(src *RolandSourceSpec) (RolandConfig, error) {
	if src == nil || src.Plugin == nil {
		return RolandConfig{}, fmt.Errorf("roland: nil source")
	}
	p := src.Plugin
	cfg := RolandConfig{
		Elite:      p.Elite,
		Potential:  p.Potential,
		Slot:       p.Slot,
		SkillLevel: p.SkillLevel,
		T1MaxCnt:   1,
	}
	for _, tal := range p.Talents {
		nums, _, _ := extractRawBlackboardMap(tal.Raw)
		if v, ok := nums["cnt"]; ok && v > 0 {
			cfg.T1MaxCnt = int(math.Round(v))
		}
		if v, ok := nums["atk_scale"]; ok && v > 0 {
			cfg.T1AtkScale = v
		}
	}
	if cfg.T1AtkScale <= 0 {
		return RolandConfig{}, fmt.Errorf("roland: missing T1 atk_scale")
	}
	if p.OperatorSkill != nil && len(p.OperatorSkill.Raw) > 0 {
		nums, _, _ := extractRawBlackboardMap(p.OperatorSkill.Raw)
		switch p.Slot {
		case 1:
			cfg.S1AtkPct = nums["atk"]
		case 2:
			cfg.S2AtkPct = nums["atk"]
			cfg.S2Aspd = nums["attack_speed"]
			cfg.S2MaxTarget = int(math.Round(nums["attack@max_target"]))
			if cfg.S2MaxTarget < 1 {
				cfg.S2MaxTarget = 2
			}
			cfg.S2DefMul = nums["attack@def"]
			cfg.S2DefDur = nums["attack@buff_duration"]
		}
	}
	return cfg, nil
}

func rolandMaryAnnRange(pos [2]int, dir string) [][2]int {
	// 3-3: 3x4 (自身格 + 前方 3 列)
	out := make([][2]int, 0, 12)
	for dx := 0; dx <= 3; dx++ {
		for dy := -1; dy <= 1; dy++ {
			var ox, oy int
			switch dir {
			case "Left", "LEFT":
				ox, oy = -dx, -dy
			case "Up", "UP":
				ox, oy = dy, dx
			case "Down", "DOWN":
				ox, oy = -dy, -dx
			default: // Right
				ox, oy = dx, dy
			}
			out = append(out, [2]int{pos[0] + ox, pos[1] + oy})
		}
	}
	return out
}

type rolandHandler struct{}

func (rolandHandler) CharID() string { return rolandCharID }

func (rolandHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	p, err := buildPluginSourceSpec(st, row, skillLevel)
	if err != nil {
		return err
	}
	tok, err := resolveRolandTokenStats(st.Elite, st.Level)
	if err != nil {
		return err
	}
	src := &RolandSourceSpec{Plugin: p, Token: tok}
	if _, err := parseRolandConfig(src); err != nil {
		return err
	}
	return setOperatorOutCustomSource(out, rolandSourceKey, src)
}

func (rolandHandler) AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error {
	out.DamageType = "PHYSICAL"
	if act != nil {
		act.DamageType = "PHYSICAL"
		if row.Skill == 2 {
			act.MaxTarget = 2
		}
	}
	return nil
}

func (rolandHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	src, ok, err := getOperatorOutCustomSource[RolandSourceSpec](out, rolandSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return nil, false
	}
	return pluginAuditGaps(src.Plugin, out.Name, row.PlanIdx, skillActivates, rolandClaimSpec), true
}

func (rolandHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[RolandSourceSpec](op, rolandSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return nil
	}
	return pluginAuditGaps(src.Plugin, op.Name, instance, op.Skill != nil, rolandClaimSpec)
}

func (rolandHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	src, ok, err := getOperatorSpecCustomSource[RolandSourceSpec](op, rolandSourceKey)
	if err != nil || !ok || src == nil || src.Plugin == nil {
		return nil
	}
	return pluginAuditGaps(src.Plugin, op.Name, instance, op.Skill != nil, rolandClaimSpec)
}

func (rolandHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[RolandSourceSpec](op.spec, rolandSourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("roland: missing %s", rolandSourceKey)
	}
	cfg, err := parseRolandConfig(src)
	if err != nil {
		return err
	}
	setOperatorState(op, &RolandRuntime{
		Config:         cfg,
		Source:         src,
		DefDebuffUntil: map[int]float64{},
	})
	return nil
}

func (rolandHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	rt, ok := getOperatorState[RolandRuntime](op)
	if !ok {
		return
	}
	if rt.ActiveToken != nil && rt.ActiveToken.alive() {
		rt.ActiveToken.retreat()
	}
	rt.ActiveToken = nil
	rt.TokenRange = nil
	clear(rt.DefDebuffUntil)
}

func (rolandHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	rt, ok := getOperatorState[RolandRuntime](op)
	if !ok {
		return
	}
	if rt.Config.Slot == 1 {
		// S1 开启瞬间：回收在场的玛丽·安并归零再部署冷却
		if rt.ActiveToken != nil && rt.ActiveToken.alive() {
			rt.ActiveToken.retreat()
		}
		rt.ActiveToken = nil
		rt.TokenRange = nil
		rt.TokenReadyAt = t
	}
}

func (rolandHandler) OnSkillDeactivate(op *operator) {}

func (rolandHandler) TargetRange(o *operator) ([][2]int, bool) {
	rt, ok := getOperatorState[RolandRuntime](o)
	if !ok || rt.ActiveToken == nil || !rt.ActiveToken.alive() || len(rt.TokenRange) == 0 {
		return nil, false
	}
	// 存在玛丽·安时，基本范围覆写为玛丽·安 3-3 ∪ 罗兰自身格
	own := [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))}
	hasOwn := false
	for _, c := range rt.TokenRange {
		if c == own {
			hasOwn = true
			break
		}
	}
	if hasOwn {
		return rt.TokenRange, true
	}
	out := make([][2]int, len(rt.TokenRange)+1)
	copy(out, rt.TokenRange)
	out[len(rt.TokenRange)] = own
	return out, true
}

func (rolandHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	rt, ok := getOperatorState[RolandRuntime](owner)
	if !ok || rt.Source == nil {
		return false, fmt.Errorf("roland: runtime not initialized")
	}
	if req.TokenKey != "" && req.TokenKey != rolandTokenID {
		return false, fmt.Errorf("roland: unexpected token %s", req.TokenKey)
	}
	if rt.ActiveToken != nil && rt.ActiveToken.alive() {
		return false, nil
	}
	if ctx.T+1e-9 < rt.TokenReadyAt {
		return false, nil
	}
	own := [2]int{int(math.RoundToEven(owner.cell[0])), int(math.RoundToEven(owner.cell[1]))}
	md := int(math.Abs(float64(req.Position[0]-own[0])) + math.Abs(float64(req.Position[1]-own[1])))
	if md != 1 {
		return false, nil
	}
	tok := rt.Source.Token
	cost := tok.Cost
	if req.Cost > 0 {
		cost = req.Cost
	}
	rt.NextTokenSeq++
	dir := req.Direction
	if dir == "" {
		dx, dy := req.Position[0]-own[0], req.Position[1]-own[1]
		switch {
		case dx < 0:
			dir = "Left"
		case dy > 0:
			dir = "Up"
		case dy < 0:
			dir = "Down"
		default:
			dir = "Right"
		}
	}
	tokRng := rolandMaryAnnRange(req.Position, dir)
	tokSpec := OperatorSpec{
		CharID:         rolandTokenID,
		Name:           fmt.Sprintf("玛丽·安#%d", rt.NextTokenSeq),
		Cell:           req.Position,
		Range:          tokRng,
		MaxHP:          tok.MaxHP,
		ATK:            tok.ATK,
		DEF:            tok.DEF,
		RES:            tok.RES,
		BlockCnt:       tok.BlockCnt,
		AttackInterval: 99,
		DamageType:     "PHYSICAL",
		DeployCost:     cost,
		RedeployTime:   tok.RespawnTime,
	}
	summon, err := ctx.SpawnSummon(owner, tokSpec, cost, 0)
	if err != nil || summon == nil {
		return false, err
	}
	rt.ActiveToken = summon
	rt.TokenRange = tokRng
	rt.TokenReadyAt = ctx.T + tok.RespawnTime
	return true, nil
}

func (rolandHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != rolandCharID || !op.alive() {
			continue
		}
		rt, ok := getOperatorState[RolandRuntime](op)
		if !ok {
			continue
		}
		if rt.ActiveToken != nil && !rt.ActiveToken.alive() {
			rt.ActiveToken = nil
			rt.TokenRange = nil
		}
		for idx, until := range rt.DefDebuffUntil {
			if t >= until {
				delete(rt.DefDebuffUntil, idx)
			}
		}
	}
}

func (rolandHandler) EnemyDefModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64) {
	rt, ok := getOperatorState[RolandRuntime](op)
	if !ok || rt.Config.S2DefMul == 0 {
		return 0, 0
	}
	if until, has := rt.DefDebuffUntil[enemyIndex]; has {
		if op.sim == nil || op.sim.time == nil || *op.sim.time < until {
			return rt.Config.S2DefMul, 0
		}
	}
	return 0, 0
}

func (rolandHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	rt, ok := getOperatorState[RolandRuntime](op)
	if !ok {
		return false
	}
	maxT := 1
	if rt.Config.Slot == 2 && op.skillActive && rt.Config.S2MaxTarget > 1 {
		maxT = rt.Config.S2MaxTarget
	}
	targets := pickTargets(op, enemies, maxT, t)
	if len(targets) == 0 {
		return false
	}
	tokenAlive := rt.ActiveToken != nil && rt.ActiveToken.alive()
	for _, target := range targets {
		if target == nil || !target.alive() {
			continue
		}
		dmg := resolveDamage(power, "PHYSICAL", 1.0, target.def(), target.res(), target.dodgeVs("PHYSICAL"))
		dealt := target.takeTyped(dmg, "PHYSICAL", op, false)
		if dealt > 0 {
			if verdict != nil {
				verdict.DamageDealt += dealt
			}
			// S2 + 玛丽·安在场：命中施加 5.0s 百分比减防（先挂减防，再结算第一天赋追加伤害）
			if tokenAlive && rt.Config.Slot == 2 && op.skillActive && rt.Config.S2DefMul != 0 && rt.Config.S2DefDur > 0 {
				rt.DefDebuffUntil[target.index] = t + rt.Config.S2DefDur
			}
			// 第一天赋「迷途的引路人」：玛丽·安在场时，成功造成伤害后追加一次 atk_scale*ATK 物理伤害（不递归）
			if tokenAlive && target.alive() && rt.Config.T1AtkScale > 0 {
				extraDmg := resolveDamage(power, "PHYSICAL", rt.Config.T1AtkScale, target.def(), target.res(), target.dodgeVs("PHYSICAL"))
				extraDealt := target.takeTyped(extraDmg, "PHYSICAL", op, false)
				if extraDealt > 0 && verdict != nil {
					verdict.DamageDealt += extraDealt
				}
			}
			if !target.alive() && !target.pendingReborn() && target.deathTime == 0 {
				target.deathTime = t
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
				}
			}
		}
	}
	return true
}

// rolandTokenHandler 保证玛丽·安自身不主动攻击。
type rolandTokenHandler struct{}

func (rolandTokenHandler) CharID() string { return rolandTokenID }
func (rolandTokenHandler) PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool {
	return false
}
