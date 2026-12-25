package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act_wave2.go 实现 Wave-2 官方活动（零冲突活动插件）：
// 1. act50side (泡影苍霆, 27 关) — env_039_act50side / 雷电环境 / 异兽·雷之主
// 2. act51side (人们，我们, 25 关) — env_044_act51side / 警戒塔 / 禁闭所 / 枢密官巴普洛维奇
// 3. act20mini (十字路口, 18 关) — 弩炮 / 涨潮深水 / 复仇黑手 / 废热喷口

const (
	act50ID     = "act50side"
	act51ID     = "act51side"
	act20MiniID = "act20mini"
)

func init() {
	registerActivityMechSpecBuilder(act50ID, buildAct50MechSpec)
	registerActivityBattleHook(act50BattleHook{})

	registerActivityMechSpecBuilder(act51ID, buildAct51MechSpec)
	registerActivityBattleHook(act51BattleHook{})

	registerActivityMechSpecBuilder(act20MiniID, buildAct20MiniMechSpec)
	registerActivityBattleHook(act20MiniBattleHook{})
}

type wave2SimpleMechConfig struct {
	Enabled    bool     `json:"enabled"`
	StageCode  string   `json:"stage_code,omitempty"`
	HasBoss    bool     `json:"has_boss,omitempty"`
	DeepCells  [][2]int `json:"deep_cells,omitempty"`
	TowerCells [][2]int `json:"tower_cells,omitempty"`
}

func emitWave2Mech(id string, cfg wave2SimpleMechConfig, out *MechOut) error {
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, id)
	out.MechConfig[id] = blob
	return nil
}

// =========================================================================
// 1. act50side (泡影苍霆)
// =========================================================================

func buildAct50MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(st.LevelID), "act50side") && !strings.HasPrefix(strings.ToLower(st.Code), "py-") {
		return nil
	}
	return emitWave2Mech(act50ID, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
}

type act50CtxState struct{ Enabled bool }
type act50EnemyState struct {
	IsBoss     bool
	BossPhase  int
	Reborning  bool
	RebornRem  float64
	Charged    bool
}

type act50BattleHook struct{}

func (act50BattleHook) ActivityID() string { return act50ID }
func (act50BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	if _, ok := spec.MechConfig[act50ID]; ok {
		setCtxActState(ctx, act50ID, &act50CtxState{Enabled: true})
	}
}
func (act50BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	if cs, ok := getCtxActState[act50CtxState](e.sim, act50ID); !ok || !cs.Enabled {
		return
	}
	if strings.HasPrefix(e.spec.EnemyID, "enemy_1573_pyczog") || strings.HasPrefix(e.spec.EnemyID, "enemy_10137_pycvol") {
		setEnemyActState(e, act50ID, &act50EnemyState{IsBoss: true, BossPhase: 1})
	}
}
func (act50BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return amount
	}
	if st.Reborning {
		return 0
	}
	if st.IsBoss && st.BossPhase == 1 && amount >= e.hp {
		st.BossPhase = 2
		st.Reborning = true
		st.RebornRem = 5.0
		st.Charged = true
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}
func (act50BattleHook) EnemyAspdDelta(e *enemy) float64 {
	if st, ok := getEnemyActState[act50EnemyState](e, act50ID); ok && st.Charged {
		return 30.0
	}
	return 0
}
func (act50BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if cs, ok := getCtxActState[act50CtxState](ctx, act50ID); !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() {
			continue
		}
		if st, ok := getEnemyActState[act50EnemyState](e, act50ID); ok && st.Reborning {
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.Reborning = false
				e.invincible = false
				e.hp = e.spec.HP
			}
		}
	}
}

// =========================================================================
// 2. act51side (人们，我们)
// =========================================================================

func buildAct51MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(st.LevelID), "act51side") && !strings.HasPrefix(strings.ToLower(st.Code), "ub-") {
		return nil
	}
	return emitWave2Mech(act51ID, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
}

type act51CtxState struct {
	Enabled   bool
	AlertMode bool
}
type act51EnemyState struct {
	IsBoss    bool
	BossPhase int
	Reborning bool
	RebornRem float64
}

type act51BattleHook struct{}

func (act51BattleHook) ActivityID() string { return act51ID }
func (act51BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	if _, ok := spec.MechConfig[act51ID]; ok {
		setCtxActState(ctx, act51ID, &act51CtxState{Enabled: true})
	}
}
func (act51BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	if cs, ok := getCtxActState[act51CtxState](e.sim, act51ID); !ok || !cs.Enabled {
		return
	}
	if strings.HasPrefix(e.spec.EnemyID, "enemy_1587_ubbplwq") {
		setEnemyActState(e, act51ID, &act51EnemyState{IsBoss: true, BossPhase: 1})
	}
}
func (act51BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	st, ok := getEnemyActState[act51EnemyState](e, act51ID)
	if !ok {
		return amount
	}
	if st.Reborning {
		return 0
	}
	if st.IsBoss && st.BossPhase == 1 && amount >= e.hp {
		st.BossPhase = 2
		st.Reborning = true
		st.RebornRem = 8.0
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}
func (act51BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if cs, ok := getCtxActState[act51CtxState](ctx, act51ID); !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() {
			continue
		}
		if st, ok := getEnemyActState[act51EnemyState](e, act51ID); ok && st.Reborning {
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.Reborning = false
				e.invincible = false
				e.hp = e.spec.HP
			}
		}
	}
}

// =========================================================================
// 4. act20mini (十字路口)
// =========================================================================

func buildAct20MiniMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(st.LevelID), "act20mini") {
		return nil
	}
	var deep [][2]int
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			if st.Map.Tiles[y][x].Key == "tile_deepsea" {
				deep = append(deep, [2]int{x, y})
			}
		}
	}
	return emitWave2Mech(act20MiniID, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code, DeepCells: deep}, out)
}

type act20MiniCtxState struct {
	Enabled   bool
	DeepCells map[[2]int]bool
}

type act20MiniBattleHook struct{}

func (act20MiniBattleHook) ActivityID() string { return act20MiniID }
func (act20MiniBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act20MiniID]
	if !ok {
		return
	}
	var cfg wave2SimpleMechConfig
	if json.Unmarshal(raw, &cfg) != nil || !cfg.Enabled {
		return
	}
	dc := make(map[[2]int]bool, len(cfg.DeepCells))
	for _, c := range cfg.DeepCells {
		dc[c] = true
	}
	setCtxActState(ctx, act20MiniID, &act20MiniCtxState{Enabled: true, DeepCells: dc})
}
func (act20MiniBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[act20MiniCtxState](o.sim, act20MiniID)
	if !ok || !cs.Enabled || len(cs.DeepCells) == 0 {
		return 0
	}
	oc := [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))}
	if cs.DeepCells[oc] {
		return -30.0
	}
	return 0
}
