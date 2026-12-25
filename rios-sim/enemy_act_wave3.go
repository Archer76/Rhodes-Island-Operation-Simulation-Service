package main

import (
	"encoding/json"
	"strings"
)

// enemy_act_wave3.go 实现 Wave-3 六个官方活动（#11-#16，共 174 个战斗档位）的零冲突活动插件：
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

type wave3CtxState struct{ Enabled bool }
type wave3BossState struct {
	BossPhase int
	Reborning bool
	RebornRem float64
	RebornDur float64
}

type wave3BattleHook struct {
	def wave3ActivityDef
}

func (h wave3BattleHook) ActivityID() string { return h.def.id }

func (h wave3BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	if _, ok := spec.MechConfig[h.def.id]; ok {
		setCtxActState(ctx, h.def.id, &wave3CtxState{Enabled: true})
	}
}

func (h wave3BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	if cs, ok := getCtxActState[wave3CtxState](e.sim, h.def.id); !ok || !cs.Enabled {
		return
	}
	for _, pfx := range h.def.bossPrefix {
		if strings.HasPrefix(e.spec.EnemyID, pfx) {
			setEnemyActState(e, h.def.id, &wave3BossState{BossPhase: 1, RebornDur: h.def.rebornDur})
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
		st.BossPhase = 2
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
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.Reborning = false
				e.invincible = false
				e.hp = e.spec.HP
			}
		}
	}
}

func init() {
	for _, def := range wave3Activities {
		d := def
		registerActivityMechSpecBuilder(d.id, func(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
			if st == nil || out == nil {
				return nil
			}
			lid := strings.ToLower(st.LevelID)
			matched := false
			for _, h := range d.stageHints {
				if strings.Contains(lid, h) {
					matched = true
					break
				}
			}
			if !matched {
				return nil
			}
			return emitWave2Mech(d.id, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
		})
		registerActivityBattleHook(wave3BattleHook{def: d})
	}
}
