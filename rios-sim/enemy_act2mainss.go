package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act2mainss.go 实现主线第十五章「离解复合」(act2mainss) 完整活动机制：
// - 弱化节点 (`trap_227_mpweak`): 手动技能(10 DP, 30s)对3×3敌人-50%防御与-50%法抗；PRTS激活(20s)对3×3干员-50%防御与-50%法抗
// - PRTS 源代码 (`enemy_1564_mpprts`): 拟态机械活跃时无敌；拟态机械重生期解除无敌+全局回费×3+每秒1SP+每次受击1SP；满50SP触发DizzyEnd(重新无敌+提前结束拟态机械重生+给拟态机械+100攻上限5层)；420s超时扣99生命；自身阵亡强杀拟态机械
// - 拟态机械 (`enemy_1565_mpprme`): PRTS存活时归零进入至多50s重生(可被DizzyEnd打断)回满血+100攻(上限5层)；FireBall(cd=12/init=12, 半径1.5 240%→100%衰减法伤溅射)；StartFlyP1(35/20)/P2(50/50) 25s浮空(2目标, BAT-0.5/-1.0, 失30%最大生命提前坠地)；StartFlyRay(30/10, 重生后20s每秒50%法伤光束)
// - `enemy_1566_mpascl`: 护盾击破后每次受击固定受到 11% 最大生命值伤害

const act2MainID = "act2mainss"

func init() {
	registerActivityMechSpecBuilder(act2MainID, buildAct2MainMechSpec)
	registerActivityBattleHook(act2MainBattleHook{})
}

type act2MainGrabTarget struct {
	EnemyID    string
	Cell       [2]int
	HighGround bool
}

type act2MainMechConfig struct {
	Grabs           map[int]act2MainGrabTarget `json:"grabs,omitempty"`
	Enabled         bool                       `json:"enabled"`
	StageCode       string                     `json:"stage_code,omitempty"`
	WeakNodes       [][2]int                   `json:"weak_nodes,omitempty"`
	DeployableCells [][2]int                   `json:"deployable_cells,omitempty"`
	PrtsTimeout     float64                    `json:"prts_timeout,omitempty"` // 默认 420s，测试可覆写
	AsclShieldHP    float64                    `json:"ascl_shield_hp,omitempty"`
}

func buildAct2MainMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	lid := strings.ToLower(st.LevelID)
	code := strings.ToLower(st.Code)
	matched := strings.Contains(lid, "15-") || strings.Contains(lid, "main_15") || strings.Contains(lid, "hard_15") ||
		strings.HasPrefix(code, "15-") || strings.HasPrefix(code, "h15-")
	if !matched {
		return nil
	}
	cfg := act2MainMechConfig{
		Enabled:     true,
		StageCode:   st.Code,
		PrtsTimeout: 420.0,
	}
	// GrabBegin/GrabEnd have zero cooldown. The wave author pairs a hand
	// command with the next payload action; its route start is the drop cell.
	commands := map[[3]int]bool{}
	for _, s := range st.Spawns {
		if isAct2MainMobMpprhd(s.EnemyID) {
			commands[[3]int{s.WaveIndex, s.FragmentIndex, s.ActionIndex + 1}] = true
		}
		if s.EnemyID == "enemy_1566_mpascl" {
			lib, err := LoadEnemyLibrary()
			if err != nil {
				return err
			}
			es, err := StatsForSpawn(lib, st, s.EnemyID, s.Level)
			if err != nil {
				return err
			}
			muls := ParseRuneMuls(st.Runes, difficulty)
			es, _ = ApplyBBMuls(ApplyAttrMuls(es, muls), muls)
			if es.MaxHP != nil {
				cfg.AsclShieldHP = *es.MaxHP * bbFloat(es.TalentBlackboard, "Shield.hp_ratio")
			}
		}
	}
	for index, ev := range st.Timeline() {
		s := ev.Spawn
		if !commands[[3]int{s.WaveIndex, s.FragmentIndex, s.ActionIndex}] || isAct2MainMobMpprhd(s.EnemyID) || !strings.HasPrefix(s.EnemyID, "enemy_100") || s.RouteIndex < 0 || s.RouteIndex >= len(st.Routes) {
			continue
		}
		cell := st.Routes[s.RouteIndex].Start
		if cfg.Grabs == nil {
			cfg.Grabs = map[int]act2MainGrabTarget{}
		}
		high := cell[1] >= 0 && cell[1] < len(st.Map.Tiles) && cell[0] >= 0 && cell[0] < len(st.Map.Tiles[cell[1]]) && st.Map.Tiles[cell[1]][cell[0]].Height == "HIGHLAND"
		cfg.Grabs[index] = act2MainGrabTarget{s.EnemyID, cell, high}
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tile := st.Map.Tiles[y][x]
			if tile.Buildable != "" && !strings.EqualFold(tile.Buildable, "NONE") {
				cfg.DeployableCells = append(cfg.DeployableCells, [2]int{x, y})
			}
		}
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}

		for _, tk := range pre.Tokens {
			if tk.Key == "trap_227_mpweak" {
				cfg.WeakNodes = append(cfg.WeakNodes, tk.Cell)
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
	out.Mechanisms = append(out.Mechanisms, act2MainID)
	out.MechConfig[act2MainID] = blob
	return nil
}

type act2MainWeakNode struct {
	Cell      [2]int
	PlayerRem float64 // 玩家手动激活 30s（弱化敌人）
	PrtsRem   float64 // PRTS 激活 20s（弱化干员）
}

type act2MainCtxState struct {
	Grabs           map[int]act2MainGrabTarget
	Enabled         bool
	PrtsTimeout     float64
	AsclShieldHP    float64
	WeakNodes       []*act2MainWeakNode
	DeployableCells map[[2]int]bool
	// 记录已通过 elemDefDown / elemResDown 施加给干员的弱化差值，以便精确还原
	OpDefDebuff map[*operator]float64
	OpResDebuff map[*operator]float64
}

type act2MainEnemyState struct {
	Kind string // "mpprts" | "mpprme" | "mpascl" | "normal"

	// mpprts
	AliveTime        float64
	TimeoutLimit     float64
	TimeoutTriggered bool
	PrtsSP           float64
	DizzyEndCount    int
	PrtsNodeCD       float64

	// mpprme
	BaseInterval      float64
	Reborning         bool
	RebornRem         float64
	RebornCount       int
	AtkStacks         int // +100 ATK per stack, max 5
	CardBoomRem       float64
	CardBoomFlying    bool
	CardBoomFlightRem float64
	FireBallCD        float64
	FireBallRem       float64
	FlyCD             float64
	FlyRem            float64
	Hovering          bool
	HoverRem          float64
	HoverStartHP      float64
	FlyRayCD          float64
	FlyRayRem         float64
	RayActiveRem      float64
	RayTickAccum      float64

	// mpascl
	ShieldHP     float64
	ShieldBroken bool
}

type act2MainBattleHook struct{}

var _ ActivityEnemyTypedDamageHook = act2MainBattleHook{}

func (act2MainBattleHook) ActivityID() string { return act2MainID }

func (act2MainBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil {
		return
	}
	var cfg act2MainMechConfig
	if raw, ok := spec.MechConfig[act2MainID]; ok {
		if json.Unmarshal(raw, &cfg) != nil || !cfg.Enabled {
			return
		}
	} else {
		for i := range spec.Spawns {
			if spec.Spawns[i].EnemyID == "enemy_1566_mpascl" {
				cfg.Enabled = true
				break
			}
		}
		if !cfg.Enabled {
			return
		}
	}
	if cfg.PrtsTimeout <= 0 {
		cfg.PrtsTimeout = 420.0
	}
	nodes := make([]*act2MainWeakNode, 0, len(cfg.WeakNodes))
	for _, c := range cfg.WeakNodes {
		nodes = append(nodes, &act2MainWeakNode{Cell: c})
	}
	depCells := make(map[[2]int]bool, len(cfg.DeployableCells))
	for _, c := range cfg.DeployableCells {
		depCells[c] = true
	}
	setCtxActState(ctx, act2MainID, &act2MainCtxState{
		Enabled:         true,
		PrtsTimeout:     cfg.PrtsTimeout,
		AsclShieldHP:    cfg.AsclShieldHP,
		Grabs:           cfg.Grabs,
		WeakNodes:       nodes,
		DeployableCells: depCells,
		OpDefDebuff:     map[*operator]float64{},
		OpResDebuff:     map[*operator]float64{},
	})
}

func (act2MainBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act2MainCtxState](e.sim, act2MainID)
	if !ok || !cs.Enabled {
		return
	}
	id := e.spec.EnemyID
	switch {
	case strings.HasPrefix(id, "enemy_1564_mpprts"):
		e.sim.markBossOnHitCounter(e)
		e.spec.Unblockable = true
		// 巨型单位：受击判定区域为长 2.95 高 4.95 的长方形，游戏内向上偏移 2.0（MAA Y 向下口径为 -2.0）
		e.hitboxHalfW = 2.95 / 2.0
		e.hitboxHalfH = 4.95 / 2.0
		e.hitboxOffsetY = -2.0
		setEnemyActState(e, act2MainID, &act2MainEnemyState{
			Kind:         "mpprts",
			TimeoutLimit: cs.PrtsTimeout,
			PrtsNodeCD:   25.0,
		})
	case strings.HasPrefix(id, "enemy_1565_mpprme"):
		e.sim.markBossConditionalRebirth(e)
		e.spec.DamageType = "MAGIC"
		baseInt := e.spec.Interval
		if baseInt <= 0 {
			baseInt = 3.0
		}
		setEnemyActState(e, act2MainID, &act2MainEnemyState{
			Kind:         "mpprme",
			BaseInterval: baseInt,
			CardBoomRem:  5.0,
			FireBallCD:   12.0,
			FireBallRem:  12.0,
			FlyCD:        35.0,
			FlyRem:       20.0,
			FlyRayCD:     30.0,
			FlyRayRem:    10.0,
		})
	case strings.HasPrefix(id, "enemy_1566_mpascl"):
		shield := cs.AsclShieldHP
		if shield <= 0 {
			// Synthetic spawns can still carry ordered database and stage overrides.
			ratio := 0.7 // enemy_database level 0
			for _, src := range e.spec.RawSources {
				var raw struct{ TalentBlackboard []BlackboardEntry }
				if json.Unmarshal(src.Raw, &raw) == nil {
					if v := bbNumber(raw.TalentBlackboard, "Shield.hp_ratio"); v != nil && *v > 0 {
						ratio = *v
					}
				}
			}
			shield = e.spec.HP * ratio
		}
		setEnemyActState(e, act2MainID, &act2MainEnemyState{
			Kind:         "mpascl",
			ShieldHP:     shield,
			ShieldBroken: shield <= 0,
		})
	default:
		setEnemyActState(e, act2MainID, &act2MainEnemyState{Kind: "normal"})
	}
}

func (act2MainBattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	if spec == nil || spec.MechConfig == nil {
		return nil
	}
	raw, ok := spec.MechConfig[act2MainID]
	if !ok {
		return nil
	}
	var cfg act2MainMechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled || len(cfg.WeakNodes) == 0 {
		return nil
	}
	out := make([][2]int, len(cfg.WeakNodes))
	copy(out, cfg.WeakNodes)
	return out
}

func (act2MainBattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	cs, ok := getCtxActState[act2MainCtxState](ctx, act2MainID)
	if !ok || !cs.Enabled || ctx.cost == nil {
		return false
	}
	for _, n := range cs.WeakNodes {
		if n.Cell == cell {
			if *ctx.cost < 10.0 {
				return true
			}
			*ctx.cost -= 10.0
			n.PlayerRem = 30.0
			return true
		}
	}
	return false
}

func act2MainIn3x3(a, b [2]int) bool {
	return math.Abs(float64(a[0]-b[0])) <= 1 && math.Abs(float64(a[1]-b[1])) <= 1
}

func (act2MainBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || e.sim == nil {
		return 0, 0, 0, 0
	}
	cs, ok := getCtxActState[act2MainCtxState](e.sim, act2MainID)
	if !ok || !cs.Enabled {
		return 0, 0, 0, 0
	}
	if st, has := getEnemyActState[act2MainEnemyState](e, act2MainID); has {
		if st.Kind == "mpprme" && st.AtkStacks > 0 {
			atkDelta += float64(st.AtkStacks) * 100.0
		}
	}
	// 玩家激活的弱化节点：3x3 内敌人 -50% DEF, -50% RES
	ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
	for _, n := range cs.WeakNodes {
		if n.PlayerRem > 0 && act2MainIn3x3(ec, n.Cell) {
			defDelta -= e.spec.DEF * 0.50
			resDelta -= e.spec.RES * 0.50
			break
		}
	}
	return atkDelta, defDelta, resDelta, 0
}

func (act2MainBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok {
		return 1.0
	}
	if st.Kind == "mpprts" {
		return 0.0
	}
	if st.Kind == "mpprme" && st.Reborning {
		return 0.0
	}
	return 1.0
}

func (act2MainBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok {
		return false
	}
	if st.Kind == "mpprts" {
		return true
	}
	if st.Kind == "mpprme" {
		if st.Reborning || op == nil {
			return true
		}
		if st.Hovering {
			// 浮空态：同时攻击攻击半径内至多 2 名目标（重生前 3.5，重生后 4.5）
			flyRadius := 3.5
			if st.RebornCount > 0 {
				flyRadius = 4.5
			}
			targets := []*operator{op}
			for _, cand := range ops {
				if len(targets) >= 2 {
					break
				}
				if cand == nil || !cand.alive() || cand == op {
					continue
				}
				if math.Hypot(cand.cell[0]-e.position[0], cand.cell[1]-e.position[1]) > flyRadius {
					continue
				}
				targets = append(targets, cand)
			}
			dt := e.spec.DamageType
			if dt == "" {
				dt = "PHYSICAL"
			}
			for _, tgt := range targets {
				dmg := resolveDamage(e.atk(), dt, 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs(dt))
				tgt.takeWithMeta(dmg, dt, nil, 0)
			}
			return true
		}
	}
	return false
}

func act2MainFindEnemy(ctx *simCtx, kind string) (*enemy, *act2MainEnemyState) {
	if ctx == nil || ctx.enemies == nil {
		return nil, nil
	}
	for _, cand := range *ctx.enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if st, ok := getEnemyActState[act2MainEnemyState](cand, act2MainID); ok && st.Kind == kind {
			return cand, st
		}
	}
	return nil, nil
}

func act2MainEndMpprmeReborn(me *enemy, mest *act2MainEnemyState) {
	if me == nil || mest == nil || !mest.Reborning {
		return
	}
	mest.Reborning = false
	mest.RebornRem = 0
	mest.RebornCount++
	if mest.AtkStacks < 5 {
		mest.AtkStacks++
	}
	mest.FlyCD = 50.0
	mest.FlyRem = 50.0
	mest.CardBoomRem = 5.0
	mest.CardBoomFlying = false
	mest.CardBoomFlightRem = 0
	me.invincible = false
	me.hp = me.spec.HP
	me.sim.markBossConditionalRebirth(me)
	me.sim.recordBossRebirth(me)
}

func (act2MainBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok {
		return amount
	}
	switch st.Kind {
	case "mpprme":
		if st.Reborning {
			return 0
		}
	case "mpascl":
		if !st.ShieldBroken {
			if st.ShieldHP > amount {
				st.ShieldHP -= amount
				return 0
			}
			st.ShieldHP = 0
			st.ShieldBroken = true
			return 0
		}
		// 破盾后每次受击固定 11% 最大生命值
		if e.spec.HP > 0 {
			return e.spec.HP * 0.11
		}
	}
	return amount
}

func (act2MainBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok || st.Kind != "mpprme" {
		return amount
	}

	// PRTS 存活时进入至多 50s 重生
	if prts, _ := act2MainFindEnemy(e.sim, "mpprts"); prts != nil {
		st.Reborning = true
		st.RebornRem = 50.0
		st.Hovering = false
		st.HoverRem = 0
		e.spec.IsFlying = false
		e.spec.Interval = st.BaseInterval
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func (act2MainBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 {
		return
	}
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok {
		return
	}
	switch st.Kind {
	case "mpprts":
		// 重生脆弱期每次受击 +1 SP
		if !e.invincible {
			st.PrtsSP += 1.0
		}
	case "mpprme":
		// 浮空态损失 30% 最大生命提前坠地（同时终止链式反应光线）
		if st.Hovering && e.spec.HP > 0 && st.HoverStartHP-e.hp >= e.spec.HP*0.30 {
			st.Hovering = false
			st.HoverRem = 0
			st.RayActiveRem = 0
			e.spec.IsFlying = false
			e.spec.Interval = st.BaseInterval
		}
	}
}

func (act2MainBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	st, ok := getEnemyActState[act2MainEnemyState](e, act2MainID)
	if !ok || st.Kind != "mpprts" {
		return
	}
	if st.TimeoutTriggered && life != nil {
		*life -= 99
	}
	// PRTS 死亡时强制击杀拟态机械
	if me, mest := act2MainFindEnemy(ctx, "mpprme"); me != nil && mest != nil {
		mest.Reborning = false
		me.invincible = false
		ctx.freezeBossProgressBeforeExecution(me, false)
		ctx.DamageEnemyTrue(me, me.hp+1, t)
	}
}

func (act2MainBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act2MainCtxState](ctx, act2MainID)
	if !ok || !cs.Enabled {
		return
	}

	// 1. 弱化节点计时递减 & 同步 PRTS 弱化给干员 (-50% DEF, -50% RES)
	for _, n := range cs.WeakNodes {
		if n.PlayerRem > 0 {
			n.PlayerRem = math.Max(0, n.PlayerRem-dt)
		}
		if n.PrtsRem > 0 {
			n.PrtsRem = math.Max(0, n.PrtsRem-dt)
		}
	}
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op == nil {
				continue
			}
			inPrtsWeak := false
			if op.alive() {
				oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
				for _, n := range cs.WeakNodes {
					if n.PrtsRem > 0 && act2MainIn3x3(oc, n.Cell) {
						inPrtsWeak = true
						break
					}
				}
			}
			prevDef := cs.OpDefDebuff[op]
			prevRes := cs.OpResDebuff[op]
			wantDef := 0.0
			wantRes := 0.0
			if inPrtsWeak {
				wantDef = op.spec.DEF * 0.50
				wantRes = op.spec.RES * 0.50
			}
			if wantDef != prevDef {
				op.elemDefDown = math.Max(0, op.elemDefDown-prevDef+wantDef)
				cs.OpDefDebuff[op] = wantDef
			}
			if wantRes != prevRes {
				op.elemResDown = math.Max(0, op.elemResDown-prevRes+wantRes)
				cs.OpResDebuff[op] = wantRes
			}
		}
	}

	if ctx.enemies == nil {
		return
	}

	me, mest := act2MainFindEnemy(ctx, "mpprme")
	meActive := me != nil && mest != nil && !mest.Reborning
	meReborning := me != nil && mest != nil && mest.Reborning

	// 2. 拟态机械重生期全局回费 ×3（额外补 +2x 基础回费率）
	if meReborning && ctx.cost != nil && ctx.spec != nil {
		costTime := ctx.spec.CostTime
		if costTime <= 0 {
			costTime = 1.0
		}
		extra := (2.0 / costTime) * dt
		*ctx.cost = math.Min(float64(ctx.spec.CostMax), *ctx.cost+extra)
	}

	// 3. 逐敌推进
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act2MainEnemyState](e, act2MainID)
		if !has {
			continue
		}
		switch st.Kind {
		case "mpprts":
			st.AliveTime += dt
			if st.TimeoutLimit > 0 && st.AliveTime >= st.TimeoutLimit && !st.TimeoutTriggered {
				st.TimeoutTriggered = true
				e.invincible = false
				ctx.freezeBossProgressBeforeExecution(e, true)
				ctx.DamageEnemyTrue(e, e.hp+1, t)
				continue
			}
			// 拟态机械活跃时 PRTS 无敌；重生期解除无敌并每秒 +1 SP
			if meActive {
				e.invincible = true
			} else if meReborning {
				e.invincible = false
				st.PrtsSP += dt
				if st.PrtsSP >= 50.0 {
					// DizzyEnd：重获无敌 + 结束拟态机械重生 + 叠加 +100 攻
					st.PrtsSP = 0
					st.DizzyEndCount++
					e.invincible = true
					act2MainEndMpprmeReborn(me, mest)
				}
			} else {
				e.invincible = false
			}
			// 仅在场上无存活侵入式调用(mpprhd)时由 PRTS 兜底远程激活弱化节点，避免与 mpprhd.Click 双重激活
			if len(cs.WeakNodes) > 0 {
				hasMpprhd := false
				for _, cand := range *ctx.enemies {
					if cand != nil && cand.alive() && !cand.leaked && !cand.offMap && isAct2MainMobMpprhd(cand.spec.EnemyID) {
						hasMpprhd = true
						break
					}
				}
				if !hasMpprhd {
					st.PrtsNodeCD -= dt
					if st.PrtsNodeCD <= 0 {
						st.PrtsNodeCD = 35.0
						for _, n := range cs.WeakNodes {
							if n.PlayerRem <= 0 {
								n.PrtsRem = 20.0
								break
							}
						}
					}
				}
			}

		case "mpprme":
			if st.Reborning {
				st.RebornRem -= dt
				if st.RebornRem <= 0 {
					act2MainEndMpprmeReborn(e, st)
				}
				continue
			}
			// CardBoom (限制写入: init=5, cd=999, duration=20): 源石封印待部署区费用最高>最右侧的 4 名干员 20s
			if st.CardBoomFlying {
				st.CardBoomFlightRem -= dt
				if st.CardBoomFlightRem <= 1e-9 {
					st.CardBoomFlying = false
					st.CardBoomFlightRem = 0
					sealAct2MainCards(ctx, 4, act2MainCardBoomDurationSec)
				}
			} else {
				st.CardBoomRem -= dt
				if st.CardBoomRem <= 1e-9 {
					st.CardBoomRem = 999.0
					st.CardBoomFlying = true
					st.CardBoomFlightRem = act2MainCardBoomFlightSec
				}
			}
			// Hover 倒计时
			if st.Hovering {
				st.HoverRem -= dt
				if st.HoverRem <= 0 {
					st.Hovering = false
					e.spec.IsFlying = false
					e.spec.Interval = st.BaseInterval
				}
			}
			// StartFlyP1 / StartFlyP2
			if !st.Hovering {
				st.FlyRem -= dt
				if st.FlyRem <= 0 {
					st.Hovering = true
					st.HoverRem = 25.0
					st.HoverStartHP = e.hp
					e.spec.IsFlying = true
					releaseEnemyBlock(e)
					if st.RebornCount == 0 {
						e.spec.Interval = math.Max(0.2, st.BaseInterval-0.5)
						st.FlyRem = 35.0
					} else {
						e.spec.Interval = math.Max(0.2, st.BaseInterval-1.0)
						st.FlyRem = 50.0
					}
				}
			}
			// FireBall (cd=12/init=12): 光球每飞行 0.25s，影响半径 -0.075(至 0.45)，伤害倍率 -10%(至 100%)，最多衰减 14 次
			st.FireBallRem -= dt
			if st.FireBallRem <= 0 {
				st.FireBallRem = st.FireBallCD
				var center *operator
				if ctx.ops != nil {
					center = nearestChapterTarget(e, *ctx.ops, math.Inf(1), t)
				}
				if center != nil {
					dest := center.cell
					atkVal := e.atk()
					castT := t
					deliver := func(hitT float64, _ *Verdict) {
						if ctx.ops == nil {
							return
						}
						flight := hitT - castT
						if flight < 0 {
							flight = 0
						}
						steps := int(flight / 0.25)
						if steps > 14 {
							steps = 14
						}
						radius := math.Max(0.45, 1.5-0.075*float64(steps))
						scale := math.Max(1.0, 2.4-0.1*float64(steps))
						for _, op := range *ctx.ops {
							if op == nil || !op.alive() {
								continue
							}
							if math.Hypot(op.cell[0]-dest[0], op.cell[1]-dest[1]) <= radius+1e-9 {
								dmg := resolveDamage(atkVal*scale, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
								op.takeWithMeta(dmg, "MAGIC", nil, 0)
							}
						}
					}
					if !spawnEnemySkillProjectile(ctx, e, center, dest, true, "FireBall", "projectile_enemy_mpprme_ball", e.spec.Name+"→FireBall", t, deliver) {
						deliver(t, ctx.verdict)
					}
				}
			}
			// StartFlyRay (cd=30/init=10, 重生后): 场上存在未被我方激活的弱化节点时触发，
			// 向各未激活弱化节点发射 20s 光线，仅对光线路径上的我方单位每秒造成 50% ATK 法伤，
			// 且近地悬浮期间损失 >= 30% 最大生命会提前坠落并中断光线。
			if st.RebornCount > 0 {
				if st.RayActiveRem > 0 {
					st.RayActiveRem -= dt
					if st.RayActiveRem <= 0 {
						st.RayActiveRem = 0
					}
					st.RayTickAccum += dt
					for st.RayTickAccum >= 1.0 {
						st.RayTickAccum -= 1.0
						if ctx.ops != nil && len(cs.WeakNodes) > 0 {
							for _, op := range *ctx.ops {
								if op == nil || !op.alive() {
									continue
								}
								hit := false
								for _, n := range cs.WeakNodes {
									if n.PlayerRem > 0 {
										continue
									}
									if act2MainPointToSegmentDist(op.cell[0], op.cell[1], e.position[0], e.position[1], float64(n.Cell[0]), float64(n.Cell[1])) <= 0.6 {
										hit = true
										break
									}
								}
								if hit {
									// 法术生命流失：受法抗影响，无视闪避
									dmg := resolveDamage(e.atk()*0.50, "MAGIC", 1.0, op.defense(), op.res(), 0)
									op.takeWithMeta(dmg, "MAGIC", nil, 0)
								}
							}
						}
					}
				} else {
					st.FlyRayRem -= dt
					if st.FlyRayRem <= 0 {
						hasUnclaimedNode := false
						for _, n := range cs.WeakNodes {
							if n.PlayerRem <= 0 {
								hasUnclaimedNode = true
								break
							}
						}
						if hasUnclaimedNode {
							st.FlyRayRem = st.FlyRayCD
							st.RayActiveRem = 20.0
							st.RayTickAccum = 0
							if !st.Hovering {
								st.Hovering = true
								st.HoverRem = 25.0
								st.HoverStartHP = e.hp
								e.spec.IsFlying = true
								releaseEnemyBlock(e)
							}
						}
					}
				}
			}
		}
	}
}

func act2MainPointToSegmentDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	lenSq := dx*dx + dy*dy
	if lenSq <= 1e-9 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}
