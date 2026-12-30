package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act21mini.go 实现故事集「丛林症结」(act21mini / BD) 全部三大复用子系统：
// - 子系统 A（水晶箭）：作战专用掩体/直击/暴露（1.2× 易伤）/源石爆炸物
// - 子系统 B（绿野幻梦）：R-31/R-11 动力装甲、Dor 实验体、首领「唤醒」(`enemy_1531_bbrain`) 50% 分摊与二阶段
// - 子系统 C（孤星）：重力感应机关 (`tile_grvtybtn`)、全局重力攻速/移速修正 (`trap_121_gractrl`)、行星碎屑 (`enemy_1334_ristar`) 与全 27 种敌人

const act21ID = "act21mini"

func init() {
	registerActivityMechSpecBuilder(act21ID, buildAct21MechSpec)
	registerActivityBattleHook(act21BattleHook{})
}

type act21MechConfig struct {
	Enabled     bool     `json:"enabled"`
	HasGravity  bool     `json:"has_gravity"`
	GravityBtns [][2]int `json:"gravity_btns,omitempty"`
	BlockAdd    int      `json:"block_add,omitempty"` // BD-6 4* char_blockcnt_add=-1
	GunshoCDMul float64  `json:"gunsho_cd_mul,omitempty"`
}

func buildAct21MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct21 := strings.HasPrefix(strings.ToLower(st.Code), "bd-") || strings.Contains(strings.ToLower(st.LevelID), "act21mini")
	if !isAct21 {
		return nil
	}
	cfg := act21MechConfig{
		Enabled:     true,
		GunshoCDMul: 1.0,
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			if st.Map.Tiles[y][x].Key == "tile_grvtybtn" {
				cfg.GravityBtns = append(cfg.GravityBtns, [2]int{x, y})
				cfg.HasGravity = true
			}
		}
	}
	for _, r := range st.Runes {
		if !maskApplies(r.DifficultyMask, difficulty) {
			continue
		}
		switch r.Key {
		case "char_blockcnt_add":
			if v := bbNumber(r.Blackboard, "value"); v != nil {
				cfg.BlockAdd += int(math.Round(*v))
			}
		case "enemy_skill_cd_mul":
			if v := bbNumber(r.Blackboard, "scale"); v != nil && *v > 0 {
				cfg.GunshoCDMul = *v
			}
		}
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, act21ID)
	out.MechConfig[act21ID] = blob
	return nil
}

type act21CtxState struct {
	Enabled         bool
	HasGravity      bool
	GravityDir      int // +1 = Down/Right default, -1 = reversed
	GravityBtns     map[[2]int]bool
	BlockAdd        int
	GunshoCDMul     float64
	RistarDeadBoost float64

	OpExposedUntil map[*operator]float64
	OpBlockDebuff  map[*operator]struct {
		Until float64
		Zero  bool
	}
}

type act21EnemyState struct {
	BaseKind    string
	ShieldLeft  int     // lysdb 1 层护盾
	StarMarks   int     // cbshld / ristar 受击叠层（最高 80）
	PowerReady  bool    // chghmr 强击就绪
	Boomed      bool    // boomer 首次未阻挡受击
	SkillCD     float64 // gunsho / lybgpa / bbrain
	IsBoss      bool    // bbrain
	BossPhase   int
	BossReborn  bool
	RebornRem   float64
	LastPos     [2]float64
	HasLastPos  bool
	MoveDirSign int
}

func act21BaseKind(id string) string {
	return strings.TrimSuffix(strings.TrimSpace(id), "_2")
}

type act21BattleHook struct{}

func (act21BattleHook) ActivityID() string { return act21ID }

func (act21BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act21ID]
	if !ok || len(raw) == 0 {
		return
	}
	var cfg act21MechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	btns := make(map[[2]int]bool, len(cfg.GravityBtns))
	for _, b := range cfg.GravityBtns {
		btns[b] = true
	}
	setCtxActState(ctx, act21ID, &act21CtxState{
		Enabled:        true,
		HasGravity:     cfg.HasGravity,
		GravityDir:     1,
		GravityBtns:    btns,
		BlockAdd:       cfg.BlockAdd,
		GunshoCDMul:    cfg.GunshoCDMul,
		OpExposedUntil: map[*operator]float64{},
		OpBlockDebuff: map[*operator]struct {
			Until float64
			Zero  bool
		}{},
	})
}

func (act21BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act21CtxState](e.sim, act21ID)
	if !ok || !cs.Enabled {
		return
	}
	base := act21BaseKind(e.spec.EnemyID)
	st := &act21EnemyState{BaseKind: base, MoveDirSign: 1}
	switch base {
	case "enemy_1249_lysdb":
		st.ShieldLeft = 1
	case "enemy_1406_chghmr":
		st.PowerReady = true
	case "enemy_1330_cbrush":
		e.blockConsume = 3
	case "enemy_1531_bbrain":
		st.IsBoss = true
		st.BossPhase = 1
		st.SkillCD = 5.0
		e.spec.Unblockable = true
	case "enemy_1334_ristar":
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
	}
	setEnemyActState(e, act21ID, st)
}

func (act21BattleHook) OnOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	cs, ok := getCtxActState[act21CtxState](ctx, act21ID)
	if !ok || !cs.Enabled || !cs.HasGravity || op == nil || op.spec.BlockCnt < 1 {
		return
	}
	oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	if cs.GravityBtns[oc] {
		cs.GravityDir = -cs.GravityDir
	}
}

func (act21BattleHook) ModifyOperatorBlockCount(o *operator, cur int) int {
	if o == nil || o.sim == nil {
		return cur
	}
	cs, ok := getCtxActState[act21CtxState](o.sim, act21ID)
	if !ok || !cs.Enabled {
		return cur
	}
	res := cur + cs.BlockAdd
	if db, has := cs.OpBlockDebuff[o]; has {
		if o.sim.time == nil || *o.sim.time < db.Until {
			if db.Zero {
				return 0
			}
			res--
		}
	}
	if res < 0 {
		return 0
	}
	return res
}

func (act21BattleHook) EnemyBlockCost(e *enemy) int {
	st, ok := getEnemyActState[act21EnemyState](e, act21ID)
	if !ok {
		return 0
	}
	if st.BaseKind == "enemy_1330_cbrush" {
		return 3
	}
	return 0
}

func (act21BattleHook) EnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	st, ok := getEnemyActState[act21EnemyState](e, act21ID)
	if !ok {
		return 0, 0, 0, 0
	}
	switch st.BaseKind {
	case "enemy_1329_cbshld":
		if st.StarMarks >= 2 {
			defD -= float64(st.StarMarks) * 50.0
			resD -= float64(st.StarMarks) * 2.0
		}
	case "enemy_1334_ristar":
		if st.StarMarks > 0 {
			defD -= float64(st.StarMarks) * 50.0
			resD -= float64(st.StarMarks) * 1.0
		}
	case "enemy_1531_bbrain":
		if st.BossPhase >= 2 {
			atkD += e.spec.ATK * 0.25
		}
	}
	return atkD, defD, resD, 0
}

func (act21BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 1.0
	}
	cs, ok := getCtxActState[act21CtxState](e.sim, act21ID)
	if !ok || !cs.Enabled {
		return 1.0
	}
	mul := 1.0 + cs.RistarDeadBoost
	if cs.HasGravity {
		st, has := getEnemyActState[act21EnemyState](e, act21ID)
		if has {
			if st.MoveDirSign == cs.GravityDir {
				mul *= 1.2
			} else {
				mul *= 0.6
			}
		}
	}
	return mul
}

func (act21BattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[act21CtxState](o.sim, act21ID)
	if !ok || !cs.Enabled {
		return 0
	}
	d := 0.0
	if cs.HasGravity {
		if cs.GravityDir > 0 {
			d += 25.0
		} else {
			d -= 25.0
		}
	}
	return d
}

func (act21BattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || e.sim == nil || op == nil {
		return 1.0
	}
	cs, ok := getCtxActState[act21CtxState](e.sim, act21ID)
	if !ok || !cs.Enabled {
		return 1.0
	}
	if until, has := cs.OpExposedUntil[op]; has {
		if e.sim.time == nil || *e.sim.time < until {
			return 1.2
		}
	}
	return 1.0
}

func (act21BattleHook) OnEnemyDamagedTyped(*enemy, float64, string, *operator, float64) {}

func (act21BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act21EnemyState](e, act21ID)
	if !ok {
		return amount
	}
	if st.BossReborn {
		return 0
	}
	if st.ShieldLeft > 0 && isPhysOrArtsDamage(dmgType) {
		st.ShieldLeft--
		return 0
	}
	switch st.BaseKind {
	case "enemy_1402_tgshd":
		if src != nil && src.alive() && e.sim != nil {
			if cs, has := getCtxActState[act21CtxState](e.sim, act21ID); has {
				tm := 0.0
				if e.sim.time != nil {
					tm = *e.sim.time
				}
				cs.OpExposedUntil[src] = math.Max(cs.OpExposedUntil[src], tm+5.0)
			}
		}
	case "enemy_1253_lysytc":
		if e.blockedBy == nil && isPhysOrArtsDamage(dmgType) {
			amount *= 0.5
		}
	case "enemy_1329_cbshld", "enemy_1334_ristar":
		if st.StarMarks < 80 {
			st.StarMarks++
		}
		if st.BaseKind == "enemy_1334_ristar" && st.StarMarks >= 80 {
			amount *= 0.7
		}
	case "enemy_1531_bbrain":
		// 50% 伤害分摊给在场 Dor-1/2/3 实验体
		if e.sim != nil && e.sim.enemies != nil {
			var dors []*enemy
			for _, other := range *e.sim.enemies {
				if other == nil || !other.alive() || other.leaked || other.offMap {
					continue
				}
				bk := act21BaseKind(other.spec.EnemyID)
				if bk == "enemy_1251_lysyta" || bk == "enemy_1252_lysytb" || bk == "enemy_1253_lysytc" {
					dors = append(dors, other)
				}
			}
			if len(dors) > 0 {
				share := (amount * 0.5) / float64(len(dors))
				tm := 0.0
				if e.sim.time != nil {
					tm = *e.sim.time
				}
				for _, d := range dors {
					e.sim.DamageEnemyTrue(d, share, tm)
				}
				amount *= 0.5
			}
		}
	}
	return amount
}

func (act21BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act21EnemyState](e, act21ID)
	if !ok || st.BaseKind != "enemy_1531_bbrain" {
		return amount
	}
	if st.BossPhase == 1 {
		st.BossPhase = 2
		st.BossReborn = true
		st.RebornRem = 10.0
		e.hp = 1
		e.invincible = true
		return 0
	}
	return amount
}

func (act21BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.sim == nil || op == nil {
		return
	}
	cs, ok := getCtxActState[act21CtxState](e.sim, act21ID)
	if !ok || !cs.Enabled {
		return
	}
	st, has := getEnemyActState[act21EnemyState](e, act21ID)
	if !has {
		return
	}
	if st.BaseKind == "enemy_1326_cbagen" {
		oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		cs.OpBlockDebuff[op] = struct {
			Until float64
			Zero  bool
		}{Until: t + 3.0, Zero: cs.GravityBtns[oc]}
	}
}

func (act21BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	cs, ok := getCtxActState[act21CtxState](ctx, act21ID)
	if !ok || !cs.Enabled || e == nil {
		return
	}
	st, has := getEnemyActState[act21EnemyState](e, act21ID)
	if !has {
		return
	}
	switch st.BaseKind {
	case "enemy_1407_hummbd":
		if ctx.ops != nil {
			for _, u := range *ctx.ops {
				if u == nil || !u.alive() {
					continue
				}
				dx, dy := u.cell[0]-e.position[0], u.cell[1]-e.position[1]
				if dx*dx+dy*dy <= 1.7*1.7+1e-9 {
					cs.OpExposedUntil[u] = math.Max(cs.OpExposedUntil[u], t+8.0)
				}
			}
		}
	case "enemy_1334_ristar":
		cs.RistarDeadBoost += 0.1
	}
}

func (act21BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act21CtxState](ctx, act21ID)
	if !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act21EnemyState](e, act21ID)
		if !has {
			continue
		}
		if st.HasLastPos {
			dx := e.position[0] - st.LastPos[0]
			dy := e.position[1] - st.LastPos[1]
			if math.Abs(dx)+math.Abs(dy) > 1e-6 {
				if dx+dy >= 0 {
					st.MoveDirSign = 1
				} else {
					st.MoveDirSign = -1
				}
			}
		}
		st.LastPos = e.position
		st.HasLastPos = true

		if st.BossReborn {
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.BossReborn = false
				e.invincible = false
				e.hp = e.spec.HP
			}
		}
	}
}
