package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"rios-sim/mech"
	"rios-sim/mechanisms"
)

// These stage packs support metadata loading. Their battle hooks remain incomplete.

var remainingOfficialActivities = []wave3ActivityDef{
	{id: "act37sre", stageHints: []string{"act37side", "act37sre"}, bossPrefix: []string{"enemy_1559_vtlionk", "enemy_1533_stmkgt"}, rebornDur: 8.0},
	{id: "act36side", stageHints: []string{"act36side"}, bossPrefix: []string{"enemy_1512_mcmstr", "enemy_1557_trcerb"}, rebornDur: 8.0},
	{id: "act35sre", stageHints: []string{"act35side", "act35sre"}, bossPrefix: []string{"enemy_1558_sgactr"}, rebornDur: 8.0},
	{id: "act17mini", stageHints: []string{"act17mini"}, bossPrefix: []string{"enemy_1522_captan"}, rebornDur: 8.0},
	{id: "act34sre", stageHints: []string{"act34side", "act34sre"}, bossPrefix: []string{"enemy_1556_dsbish"}, rebornDur: 8.0},
	{id: "act33sre", stageHints: []string{"act33side", "act33sre"}, bossPrefix: []string{"enemy_1552_mmamiy"}, rebornDur: 8.0},
	{id: "act32side", stageHints: []string{"act32side"}, bossPrefix: []string{"enemy_1551_bolicp"}, rebornDur: 8.0},
	{id: "act16mini", stageHints: []string{"act16mini"}, bossPrefix: []string{"enemy_1502_crowns"}, rebornDur: 8.0},
	{id: "act30sre", stageHints: []string{"act30side", "act30sre"}, bossPrefix: []string{"enemy_1549_windoc"}, rebornDur: 8.0},
	{id: "act29sre", stageHints: []string{"act29side", "act29sre"}, bossPrefix: []string{"enemy_1548_ltniak"}, rebornDur: 8.0},
	{id: "act28sre", stageHints: []string{"act28side", "act28sre"}, bossPrefix: []string{"enemy_1546_cliff"}, rebornDur: 8.0},
	{id: "act27sre", stageHints: []string{"act27side", "act27sre"}, bossPrefix: []string{"enemy_1545_shpkg"}, rebornDur: 8.0},
	{id: "act15mini", stageHints: []string{"act15mini"}, bossPrefix: []string{"enemy_1527_martyr"}, rebornDur: 8.0},
	{id: "act26sre", stageHints: []string{"act26side", "act26sre"}, bossPrefix: []string{"enemy_1544_cledub"}, rebornDur: 8.0},
	{id: "act25sre", stageHints: []string{"act25side", "act25sre"}, bossPrefix: []string{"enemy_1543_cstlrs"}, rebornDur: 8.0},
	{id: "act24sre", stageHints: []string{"act24side", "act24sre"}, bossPrefix: []string{"enemy_1537_mhrors"}, rebornDur: 8.0},
	{id: "act14mini", stageHints: []string{"act14mini"}, bossPrefix: []string{"enemy_1520_empgrd"}, rebornDur: 8.0},
	{id: "act23sre", stageHints: []string{"act23side", "act23sre"}, bossPrefix: []string{"enemy_1538_ymmons"}, rebornDur: 8.0},
	{id: "act22sre", stageHints: []string{"act22side", "act22sre"}, bossPrefix: []string{"enemy_1536_ncrmcr"}, rebornDur: 8.0},
	{id: "act21sre", stageHints: []string{"act21side", "act21sre"}, bossPrefix: []string{"enemy_1535_wlfmster"}, rebornDur: 8.0},
	{id: "act13mini", stageHints: []string{"act13mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act12mini", stageHints: []string{"act12mini"}, bossPrefix: []string{"enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act20sre", stageHints: []string{"act20side", "act20sre"}, bossPrefix: []string{"enemy_1532_minima"}, rebornDur: 8.0},
	{id: "act11mini", stageHints: []string{"act11mini"}, bossPrefix: []string{"enemy_1516_jakill"}, rebornDur: 8.0},
	{id: "act19sre", stageHints: []string{"act19side", "act19sre"}, bossPrefix: []string{"enemy_1531_bbrain"}, rebornDur: 8.0},
	{id: "act18sre", stageHints: []string{"act18side", "act18sre"}, bossPrefix: []string{"enemy_1530_white"}, rebornDur: 8.0},
	{id: "act17sre", stageHints: []string{"act17side", "act17sre"}, bossPrefix: []string{"enemy_1529_dsdevr"}, rebornDur: 8.0},
	{id: "act16sre", stageHints: []string{"act16side", "act16sre"}, bossPrefix: []string{"enemy_1527_martyr"}, rebornDur: 8.0},
	{id: "act10mini", stageHints: []string{"act10mini"}, bossPrefix: []string{"enemy_1502_crowns", "enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act15sre", stageHints: []string{"act15side", "act15sre"}, bossPrefix: []string{"enemy_1526_sfsui"}, rebornDur: 8.0},
	{id: "act14sre", stageHints: []string{"act14side", "act14sre"}, bossPrefix: []string{"enemy_1525_blkswb"}, rebornDur: 8.0},
	{id: "act13sre", stageHints: []string{"act13side", "act13sre"}, bossPrefix: []string{"enemy_1524_bldkgt"}, rebornDur: 8.0},
	{id: "act9mini", stageHints: []string{"act9mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act12sre", stageHints: []string{"act12side", "act12sre"}, bossPrefix: []string{"enemy_1522_captan"}, rebornDur: 8.0},
	{id: "act8mini", stageHints: []string{"act8mini"}, bossPrefix: []string{"enemy_1507_mephi", "enemy_1508_faust", "enemy_1510_frstar2", "enemy_1512_mcmstr"}, rebornDur: 8.0},
	{id: "act7mini", stageHints: []string{"act7mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act11sre", stageHints: []string{"act18d3"}, bossPrefix: []string{"enemy_1521_dslily"}, rebornDur: 8.0},
	{id: "act10sre", stageHints: []string{"act18d0"}, bossPrefix: []string{"enemy_1520_empgrd"}, rebornDur: 8.0},
	{id: "act9sre", stageHints: []string{"act16d5"}, bossPrefix: []string{"enemy_1518_dusk", "enemy_1517_xi"}, rebornDur: 8.0},
	{id: "act1r6sre", stageHints: []string{"act17d0"}, bossPrefix: []string{"enemy_1519_bgball"}, rebornDur: 8.0},
	{id: "act15d5", stageHints: []string{"act15d5"}, bossPrefix: []string{"enemy_1502_crowns", "enemy_1500_skulsr", "enemy_1509_mousek"}, rebornDur: 8.0},
	{id: "act8sre", stageHints: []string{"act15d0"}, bossPrefix: []string{"enemy_1516_jakill"}, rebornDur: 8.0},
	{id: "act7sre", stageHints: []string{"act13d5"}, bossPrefix: []string{"enemy_1513_dekght"}, rebornDur: 8.0},
	{id: "act13d0", stageHints: []string{"act13d0"}, bossPrefix: []string{"enemy_1500_skulsr", "enemy_1508_faust", "enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act6sre", stageHints: []string{"act12d0"}, bossPrefix: []string{"enemy_1512_mcmstr"}, rebornDur: 8.0},
	{id: "act5sre", stageHints: []string{"act11d0"}, bossPrefix: []string{"enemy_1511_mdrock"}, rebornDur: 8.0},
	{id: "act10d5", stageHints: []string{"act10d5"}, bossPrefix: []string{"enemy_1500_skulsr"}, rebornDur: 8.0},
	{id: "act17d5", stageHints: []string{"act9d0"}, bossPrefix: []string{"enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act14d7", stageHints: []string{"act5d0"}, bossPrefix: []string{"enemy_1509_mousek"}, rebornDur: 8.0},
	{id: "act11d7", stageHints: []string{"a003"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act13d2", stageHints: []string{"a001"}, bossPrefix: nil, rebornDur: 8.0},
}

func init() {
	for _, defs := range [][]wave3ActivityDef{remainingOfficialActivities, wave3Activities} {
		for _, def := range defs {
			d := def
			registerActivityMechSpecBuilder(d.id, func(st *Stage, raw map[string]json.RawMessage, _ string, out *MechOut) error {
				if st == nil || out == nil {
					return nil
				}
				lid := strings.ToLower(st.LevelID)
				activity, _, _ := strings.Cut(lid, "_")
				if activity == d.id || strings.Contains(lid, "/"+d.id+"/") {
					return emitWave2Mech(st, raw, d.id, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
				}
				for _, hint := range d.stageHints {
					if activity == hint || strings.Contains(lid, "/"+hint+"/") {
						return emitWave2Mech(st, raw, d.id, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
					}
				}
				return nil
			})
			registerActivityBattleHook(wave3BattleHook{def: d})
		}
	}
}

// 实现 Wave-2 官方活动（零冲突活动插件）：
// 1. act51side (人们，我们, 25 关) — env_044_act51side / 警戒塔 / 禁闭所 / 枢密官巴普洛维奇
// 2. act20mini (十字路口, 18 关) — 弩炮 / 涨潮深水 / 复仇黑手 / 废热喷口

const (
	act51ID     = "act51side"
	act20MiniID = "act20mini"
)

func init() {
	registerActivityMechSpecBuilder(act51ID, buildAct51MechSpec)
	registerActivityBattleHook(act51BattleHook{})

	registerActivityMechSpecBuilder(act20MiniID, buildAct20MiniMechSpec)
	registerActivityBattleHook(act20MiniBattleHook{})
}

type wave2SimpleMechConfig struct {
	FirstRebirth *activityFirstRebirth `json:"first_rebirth,omitempty"`
	Enabled      bool                  `json:"enabled"`
	StageCode    string                `json:"stage_code,omitempty"`
	HasBoss      bool                  `json:"has_boss,omitempty"`
	DeepCells    [][2]int              `json:"deep_cells,omitempty"`
	TowerCells   [][2]int              `json:"tower_cells,omitempty"`
}

const genericGapID = "enemy.genericActivity"

func registerEnemyGapFactory(id string) {
	mech.RegisterFactory(mech.ID(id), func(raw json.RawMessage) (mech.Mechanism, error) {
		var gaps []mechanisms.Gap
		if err := json.Unmarshal(raw, &gaps); err != nil {
			return nil, err
		}
		if len(gaps) == 0 {
			return nil, fmt.Errorf("empty %s gap list", id)
		}
		return nil, &mechanisms.IncompleteError{Placeholders: gaps}
	})
}

func emitEnemyGaps(out *MechOut, id string, gaps []mechanisms.Gap) error {
	if len(gaps) == 0 {
		return nil
	}
	blob, err := json.Marshal(gaps)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.MechConfig[id] = blob
	out.Mechanisms = append(out.Mechanisms, id)
	return nil
}

func init() { registerEnemyGapFactory(genericGapID) }

func emitWave2Mech(st *Stage, raw map[string]json.RawMessage, id string, cfg wave2SimpleMechConfig, out *MechOut) error {
	rebirth, err := buildActivityFirstRebirth(st, raw, id)
	if err != nil {
		return err
	}
	cfg.FirstRebirth = rebirth
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, id)
	out.MechConfig[id] = blob
	// Preserve the more specific overwrite diagnostics when both gates apply.
	var specific MechOut
	if err := buildBossOverwriteGaps(st, raw, "", &specific); err != nil {
		return err
	}
	if len(specific.Mechanisms) > 0 {
		return nil
	}
	return emitEnemyGaps(out, genericGapID, []mechanisms.Gap{{
		ID: genericGapID + "." + id, Status: "unimplemented", Source: "activity", SourceID: id, SourceName: st.Code, Key: st.LevelID,
		Reason: "activity battle mechanics are incomplete",
	}})
}

// =========================================================================
// 1. act51side (人们，我们)
// =========================================================================

func buildAct51MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(st.LevelID), "act51side") && !strings.HasPrefix(strings.ToLower(st.Code), "ub-") {
		return nil
	}
	return emitWave2Mech(st, raw, act51ID, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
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
	return emitWave2Mech(st, raw, act20MiniID, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code, DeepCells: deep}, out)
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

// 实现 Wave-3 六个官方活动（#11-#16，共 174 个战斗档位）的零冲突活动插件：
// - act49side (辞岁行, 37 关): 岁影/执白者/岁·左爪等首领转阶段与形态切换
// - act48side (雅赛努斯复仇记, 25 关): 赞索斯/无数的伊萨科斯
// - act47sre  (未许之地, 25 关): 女妖河谷的拂哀菈
// - act46sre  (雪山降临1101, 37 关): 披挂冰雪的少女/耶拉冈德
// - act3mainss (第十六章 反常光谱, 37 关): 狂躁异质裂兽/圣愚
// - act45side (无忧梦呓, 25 关): 莫菲丝（首领）

type wave3ActivityDef struct {
	id         string
	stageHints []string
	bossPrefix []string
	rebornDur  float64
}

var wave3Activities = []wave3ActivityDef{
	{
		id:         "act49side",
		stageHints: []string{"act49side"},
		bossPrefix: []string{"enemy_1586_suiy", "enemy_1583_suizzh", "enemy_1584_suiyzh", "enemy_1585_suiwei", "enemy_1582_suisho"},
		rebornDur:  8.0,
	},
	{
		id:         "act48side",
		stageHints: []string{"act48side"},
		bossPrefix: []string{"enemy_1580_mnchrn"},
		rebornDur:  8.0,
	},
	{
		id:         "act47sre",
		stageHints: []string{"act47side", "act47sre"},
		bossPrefix: []string{"enemy_1579_nstmom"},
		rebornDur:  8.0,
	},
	{
		id:         "act46sre",
		stageHints: []string{"act46side", "act46sre"},
		bossPrefix: []string{"enemy_1574_xdagt", "enemy_1575_xdmon", "enemy_1576_spbell"},
		rebornDur:  8.0,
	},
	{
		id:         "act45side",
		stageHints: []string{"act45side"},
		bossPrefix: []string{"enemy_1569_ldevil"},
		rebornDur:  8.0,
	},
	{
		id:         "act44sre",
		stageHints: []string{"act44side", "act44sre"},
		bossPrefix: []string{"enemy_1570_ymgscm"},
		rebornDur:  8.0,
	},
	{
		id:         "act19mini",
		stageHints: []string{"act19mini"},
		bossPrefix: []string{"enemy_1517_xi"},
		rebornDur:  8.0,
	},
	{
		id:         "act43sre",
		stageHints: []string{"act43side", "act43sre"},
		bossPrefix: []string{"enemy_1568_dirctr"},
		rebornDur:  8.0,
	},
	{
		id:         "act42sre",
		stageHints: []string{"act42side", "act42sre"},
		bossPrefix: []string{"enemy_1567_pope"},
		rebornDur:  8.0,
	},
	{
		id:         "act41sre",
		stageHints: []string{"act41side", "act41sre"},
		bossPrefix: []string{"enemy_1563_fthlgj"},
		rebornDur:  8.0,
	},
	{
		id:         "act18mini",
		stageHints: []string{"act18mini"},
		bossPrefix: nil,
		rebornDur:  8.0,
	},
	{
		id:         "act40sre",
		stageHints: []string{"act40side", "act40sre"},
		bossPrefix: []string{"enemy_1562_cjtaot"},
		rebornDur:  8.0,
	},
	{
		id:         "act39sre",
		stageHints: []string{"act39side", "act39sre"},
		bossPrefix: []string{"enemy_1561_crzjdg"},
		rebornDur:  8.0,
	},
	{
		id:         "act38sre",
		stageHints: []string{"act38side", "act38sre"},
		bossPrefix: []string{"enemy_1560_cnvlap"},
		rebornDur:  8.0,
	},
}

type wave3CtxState struct {
	Enabled      bool
	FirstRebirth *activityFirstRebirth
}
type wave3BossState struct {
	FirstRebirth              *activityFirstRebirth
	ArrivalRem                float64
	WasUnblockable, WasPaused bool
	BossPhase                 int
	Reborning                 bool
	RebornRem                 float64
	RebornDur                 float64
}

type wave3BattleHook struct {
	def wave3ActivityDef
}

func (h wave3BattleHook) ActivityID() string { return h.def.id }

func (h wave3BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	if raw, ok := spec.MechConfig[h.def.id]; ok {
		var cfg wave2SimpleMechConfig
		if json.Unmarshal(raw, &cfg) != nil {
			return
		}
		setCtxActState(ctx, h.def.id, &wave3CtxState{Enabled: cfg.Enabled, FirstRebirth: cfg.FirstRebirth})
	}
}

func (h wave3BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[wave3CtxState](e.sim, h.def.id)
	if !ok || !cs.Enabled {
		return
	}
	for _, pfx := range h.def.bossPrefix {
		if strings.HasPrefix(e.spec.EnemyID, pfx) {
			state := &wave3BossState{BossPhase: 1, RebornDur: h.def.rebornDur}
			if r := cs.FirstRebirth; r != nil && r.ID == e.spec.EnemyID {
				state.FirstRebirth = r
				state.RebornDur = r.Duration
				if r.ID == popeEnemy {
					r.popeFirstForm(e, 1)
				}
			}
			setEnemyActState(e, h.def.id, state)
			return
		}
	}
}

func (h wave3BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	st, ok := getEnemyActState[wave3BossState](e, h.def.id)
	if !ok {
		return amount
	}
	if st.Reborning {
		return 0
	}
	if st.BossPhase == 1 && amount >= e.hp {
		if st.FirstRebirth != nil {
			st.WasPaused, st.WasUnblockable = e.routePaused, e.spec.Unblockable
			e.routePaused, e.spec.Unblockable = true, true
		} else {
			st.BossPhase = 2
		}
		st.Reborning = true
		st.RebornRem = st.RebornDur
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func (h wave3BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if cs, ok := getCtxActState[wave3CtxState](ctx, h.def.id); !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() {
			continue
		}
		if st, ok := getEnemyActState[wave3BossState](e, h.def.id); ok && st.Reborning {
			if st.FirstRebirth != nil {
				st.tickFirstRebirth(e, dt)
				continue
			}
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.Reborning = false
				e.invincible = false
				e.hp = e.spec.HP
			}
		}
	}
}
