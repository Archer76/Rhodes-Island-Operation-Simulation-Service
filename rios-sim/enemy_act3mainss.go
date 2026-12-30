package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act3mainss.go 实现主线第十六章「反常光谱」(act3mainss) 完整活动机制：
// - 高危污染 (`tile_pollution_roadf` + `trap_271_fowstn` x-2 + `folchr` 光环): 禁部署 + 污染格敌人隐匿/迷彩，可被 `enemy_3010_mcreep` 周围 3x3 驱散 3s（未被恐惧时）
// - 狂躁异质裂兽 (`enemy_1571_mirbst`): 易伤标记(+100%受该怪伤害 20s) / P1 2连击 + 20%锁血 + 狂暴(+200攻速/50%物法减伤) / <=50%血或120s触发10s保留血量转P2 / P2 3目标 + 60s狂暴(+100%攻/60%物法减伤) + ThrowStone(cd=20/init=10, 150%物伤+10s晕眩)
// - 圣愚 (`enemy_1572_folchr`): 不可阻挡 + 扩散污染 + 【国度】干员-70攻速 / P1 攻击+1SP / RangeAttack(cd=20/init=10, 50%法伤半径1.7+恐惧mcreep) / PowerAttack(3SP, 200%法伤+造国度/已在国度直接处决) / P1->P2(1s无敌重生+处决在场干员且再部署时间-80%) / P2 BAT+4.0s + 5连击70%法伤 + 每失20%HP施放M2AOE(150%法伤半径1.7)

const act3MainID = "act3mainss"

func init() {
	registerActivityMechSpecBuilder(act3MainID, buildAct3MainMechSpec)
	registerActivityBattleHook(act3MainBattleHook{})
}

type act3MainMechConfig struct {
	Enabled         bool     `json:"enabled"`
	StageCode       string   `json:"stage_code,omitempty"`
	PollutedCells   [][2]int `json:"polluted_cells,omitempty"`
	FowstnCells     [][2]int `json:"fowstn_cells,omitempty"`
	InitialKingdoms [][2]int `json:"initial_kingdoms,omitempty"`
}

func buildAct3MainMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	lid := strings.ToLower(st.LevelID)
	code := strings.ToLower(st.Code)
	matched := strings.Contains(lid, "16-") || strings.Contains(lid, "main_16") || strings.Contains(lid, "hard_16") ||
		strings.HasPrefix(code, "16-") || strings.HasPrefix(code, "h16-")
	if !matched && !stageHasBoss(st, "enemy_1572_folchr") {
		return nil
	}
	cfg := act3MainMechConfig{
		Enabled:   true,
		StageCode: st.Code,
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			if st.Map.Tiles[y][x].Key == "tile_pollution_roadf" {
				cfg.PollutedCells = append(cfg.PollutedCells, [2]int{x, y})
			}
		}
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		for _, tk := range pre.Tokens {
			if tk.Key == "trap_271_fowstn" {
				cfg.FowstnCells = append(cfg.FowstnCells, tk.Cell)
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
	out.Mechanisms = append(out.Mechanisms, act3MainID)
	out.MechConfig[act3MainID] = blob
	return nil
}

type act3MainCtxState struct {
	Enabled        bool
	BasePolluted   map[[2]int]bool
	DynamicPollute map[[2]int]bool // folchr 光环动态污染
	DispelUntil    map[[2]int]float64
	KingdomCells   map[[2]int]bool
	SavedRedeploy  map[string]float64 // 圣愚 P1->P2 -80% 再部署冷却恢复表
	Now            float64
}

func (cs *act3MainCtxState) isCellPolluted(cell [2]int, t float64) bool {
	if cs == nil {
		return false
	}
	if until, ok := cs.DispelUntil[cell]; ok && t < until {
		return false
	}
	return cs.BasePolluted[cell] || cs.DynamicPollute[cell]
}

type act3MainEnemyState struct {
	FearCasts                      int
	SwitchAfter, FearTimer, FearCD float64
	RouteBranch, FearBranch        string
	Switched                       bool
	Kind                           string // "mirbst" | "folchr" | "mcreep" | "normal"

	// 污染隐匿追踪（避免覆盖敌人自身隐匿）
	PolluteStealthApplied bool

	// enemy_3010_mcreep 恐惧
	FearRem float64

	// enemy_1571_mirbst 狂躁异质裂兽
	Phase             int
	AliveTime         float64
	Transitioning     bool
	TransitionRem     float64
	FrenzyRem         float64
	ThrowStoneCD      float64
	ThrowStoneRem     float64
	IncreasedDmgUntil map[*operator]float64

	// enemy_1572_folchr 圣愚
	BaseInterval   float64
	SP             int
	RangeAtkCD     float64
	RangeAtkRem    float64
	Reborning      bool
	RebornRem      float64
	M2AoeNextRatio float64
	M2AoeCount     int
}

type act3MainBattleHook struct{}

func (act3MainBattleHook) ActivityID() string { return act3MainID }

func (act3MainBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act3MainID]
	if !ok {
		return
	}
	var cfg act3MainMechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	basePol := map[[2]int]bool{}
	for _, c := range cfg.PollutedCells {
		basePol[c] = true
	}
	// trap_271_fowstn 污染 x-2（自身+四邻）
	dirs := [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for _, fc := range cfg.FowstnCells {
		for _, d := range dirs {
			basePol[[2]int{fc[0] + d[0], fc[1] + d[1]}] = true
		}
	}
	kingdoms := map[[2]int]bool{}
	for _, kc := range cfg.InitialKingdoms {
		kingdoms[kc] = true
	}
	setCtxActState(ctx, act3MainID, &act3MainCtxState{
		Enabled:        true,
		BasePolluted:   basePol,
		DynamicPollute: map[[2]int]bool{},
		DispelUntil:    map[[2]int]float64{},
		KingdomCells:   kingdoms,
		SavedRedeploy:  map[string]float64{},
	})
}

func (act3MainBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act3MainCtxState](e.sim, act3MainID)
	if !ok || !cs.Enabled {
		return
	}
	id := e.spec.EnemyID
	switch {
	case strings.HasPrefix(id, "enemy_1571_mirbst"):
		setEnemyActState(e, act3MainID, &act3MainEnemyState{
			Kind:              "mirbst",
			Phase:             1,
			ThrowStoneCD:      20.0,
			ThrowStoneRem:     10.0,
			IncreasedDmgUntil: map[*operator]float64{},
		})
	case strings.HasPrefix(id, "enemy_1572_folchr"):
		e.spec.Unblockable = true
		nums, strs := parseAct56TalentBBFromRaw(e.spec.RawSources)
		fear, ok := parseAct56SkillsFromRaw(e.spec.RawSources)["SummonFearpj"]
		if !ok {
			fear.InitCooldown = 15
			fear.Cooldown = 30
		}
		route, branch := strs["M1Passive.branch_id"], fear.Strs["branch_id"]
		if route == "" {
			route = "folchr_m2_route"
		}
		if branch == "" {
			branch = "folchr_fearpj_route"
		}
		baseInt := e.spec.Interval
		if baseInt <= 0 {
			baseInt = 4.0
		}
		setEnemyActState(e, act3MainID, &act3MainEnemyState{
			Kind:           "folchr",
			SwitchAfter:    bossNum(nums, "M1Passive.interval", 0.99),
			RebornRem:      bossNum(nums, "M1Passive.m1_revive_duration", 1),
			RouteBranch:    route,
			FearBranch:     branch,
			FearTimer:      fear.InitCooldown,
			FearCD:         fear.Cooldown,
			Phase:          1,
			BaseInterval:   baseInt,
			RangeAtkCD:     20.0,
			RangeAtkRem:    10.0,
			M2AoeNextRatio: 0.8,
		})
	case strings.HasPrefix(id, "enemy_3010_mcreep"):
		setEnemyActState(e, act3MainID, &act3MainEnemyState{
			Kind: "mcreep",
		})
	default:
		setEnemyActState(e, act3MainID, &act3MainEnemyState{
			Kind: "normal",
		})
	}
}

func (act3MainBattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	cs, ok := getCtxActState[act3MainCtxState](ctx, act3MainID)
	if !ok || !cs.Enabled {
		return ActivityDeployDecision{}
	}
	if cs.isCellPolluted(cell, t) {
		return ActivityDeployDecision{RejectReason: "高危污染格不可部署"}
	}
	return ActivityDeployDecision{}
}

func (act3MainBattleHook) OnOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	if op == nil || ctx == nil {
		return
	}
	cs, ok := getCtxActState[act3MainCtxState](ctx, act3MainID)
	if !ok || !cs.Enabled {
		return
	}
	if orig, saved := cs.SavedRedeploy[op.spec.CharID]; saved {
		op.spec.RedeployTime = orig
		delete(cs.SavedRedeploy, op.spec.CharID)
	}
}

func (act3MainBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[act3MainCtxState](o.sim, act3MainID)
	if !ok || !cs.Enabled {
		return 0
	}
	oc := [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))}
	if cs.KingdomCells[oc] {
		return -70.0
	}
	return 0
}

func (act3MainBattleHook) EnemyAspdDelta(e *enemy) float64 {
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return 0
	}
	if st.Kind == "mirbst" && st.Phase == 1 && !st.Transitioning {
		return 200.0
	}
	return 0
}

func (act3MainBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return 0, 0, 0, 0
	}
	if st.Kind == "mirbst" && st.Phase == 2 && st.FrenzyRem > 0 {
		atkDelta += e.spec.ATK // +100% ATK
	}
	return atkDelta, 0, 0, 0
}

func (act3MainBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return 1.0
	}
	if (st.Kind == "mirbst" && st.Transitioning) || (st.Kind == "folchr" && st.Reborning) {
		return 0.0
	}
	return 1.0
}

func (act3MainBattleHook) EnemyDamageScaleToTarget(e *enemy, op *operator) float64 {
	if e == nil || op == nil || e.sim == nil {
		return 1.0
	}
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok || st.Kind != "mirbst" || st.IncreasedDmgUntil == nil {
		return 1.0
	}
	cs, okCs := getCtxActState[act3MainCtxState](e.sim, act3MainID)
	if !okCs {
		return 1.0
	}
	if until, ok2 := st.IncreasedDmgUntil[op]; ok2 && cs.Now < until {
		return 2.0
	}
	return 1.0
}

func (act3MainBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.sim == nil {
		return false
	}
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return false
	}
	cs, okCs := getCtxActState[act3MainCtxState](e.sim, act3MainID)
	if !okCs || !cs.Enabled {
		return false
	}
	switch st.Kind {
	case "mirbst":
		if st.Transitioning || op == nil {
			return true
		}
		if st.Phase == 1 {
			// P1: 2连击 + 易伤标记(+100% 20s)
			for i := 0; i < 2; i++ {
				if !op.alive() {
					break
				}
				scale := 1.0
				if until, has := st.IncreasedDmgUntil[op]; has && t < until {
					scale = 2.0
				}
				dmg := resolveDamage(e.atk()*scale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
				op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
				st.IncreasedDmgUntil[op] = t + 20.0
			}
			return true
		}
		// P2: 最多同时攻击 3 名目标
		targets := []*operator{op}
		for _, cand := range ops {
			if len(targets) >= 3 {
				break
			}
			if cand == nil || !cand.alive() || cand == op {
				continue
			}
			targets = append(targets, cand)
		}
		for _, tgt := range targets {
			scale := 1.0
			if until, has := st.IncreasedDmgUntil[tgt]; has && t < until {
				scale = 2.0
			}
			dmg := resolveDamage(e.atk()*scale, "PHYSICAL", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("PHYSICAL"))
			tgt.takeWithMeta(dmg, "PHYSICAL", nil, 0)
			st.IncreasedDmgUntil[tgt] = t + 20.0
		}
		return true

	case "folchr":
		if st.Reborning || op == nil {
			return true
		}
		if st.Phase == 1 {
			st.SP++
			if st.SP >= 3 {
				// PowerAttack: 消耗 3 SP，200% 法伤；若目标已在国度上则直接处决，否则造国度（目标+4邻）
				st.SP = 0
				oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
				if cs.KingdomCells[oc] {
					op.takeWithMeta(op.hp+999999, "TRUE", nil, 0)
				} else {
					dmg := resolveDamage(e.atk()*2.0, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
					op.takeWithMeta(dmg, "MAGIC", nil, 0)
					for _, d := range [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
						cs.KingdomCells[[2]int{oc[0] + d[0], oc[1] + d[1]}] = true
					}
				}
				return true
			}
			// 普通法术攻击
			dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
			return true
		}
		// P2: 5连击 70% ATK 法术伤害
		for i := 0; i < 5; i++ {
			if !op.alive() {
				break
			}
			dmg := resolveDamage(e.atk()*0.70, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
		}
		return true
	}
	return false
}

func (act3MainBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return amount
	}
	switch st.Kind {
	case "mirbst":
		if st.Transitioning {
			return 0
		}
		// 狂暴物法减伤：P1 50%，P2 狂暴期内 60%
		if isPhysOrArtsDamage(strings.ToUpper(dmgType)) {
			if st.Phase == 1 {
				amount *= 0.50
			} else if st.Phase == 2 && st.FrenzyRem > 0 {
				amount *= 0.40
			}
		}
		// P1 20% HP 锁血：不会低于 20% 最大生命，直至转阶段完成
		if st.Phase == 1 && e.spec.HP > 0 {
			lockHP := e.spec.HP * 0.20
			if e.hp <= lockHP+1e-6 {
				return 0
			}
			if e.hp-amount < lockHP {
				amount = e.hp - lockHP
			}
		}
		return amount

	case "folchr":
		if st.Reborning {
			return 0
		}
	}
	return amount
}

func (act3MainBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok || st.Kind != "folchr" {
		return amount
	}
	// P1->P2 转阶段：1s 无敌重生 + 处决在场干员（再部署冷却 -80%）
	if st.Phase == 1 {
		st.Phase = 2
		st.Reborning = true
		now := 0.0
		if e.sim.time != nil {
			now = *e.sim.time
		}
		e.sim.releaseBossWave(now)
		if e.sim.enemies != nil {
			for _, other := range *e.sim.enemies {
				if other == nil || other == e || !other.alive() || other.leaked || other.offMap || strings.EqualFold(other.spec.LevelType, "BOSS") || strings.EqualFold(other.spec.LevelType, "LEADER") {
					continue
				}
				other.hp = 0
				other.rebornLeft = 0
				other.rebornAt = -1
				other.lastHitBy = nil
				releaseEnemyBlock(other)
			}
		}
		e.hp = 1
		setBossImmunity(e, true)
		releaseEnemyBlock(e)
		if e.sim != nil && e.sim.ops != nil {
			cs, hasCs := getCtxActState[act3MainCtxState](e.sim, act3MainID)
			for _, u := range *e.sim.ops {
				if u == nil || !u.alive() {
					continue
				}
				if hasCs {
					if _, exists := cs.SavedRedeploy[u.spec.CharID]; !exists {
						cs.SavedRedeploy[u.spec.CharID] = u.spec.RedeployTime
					}
					u.spec.RedeployTime = cs.SavedRedeploy[u.spec.CharID] * 0.20
				}
				u.hp = 0
				u.finishDeath()
			}
		}
		return 0
	}
	return amount
}

func (act3MainBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 {
		return
	}
	st, ok := getEnemyActState[act3MainEnemyState](e, act3MainID)
	if !ok {
		return
	}
	// 圣愚 P2：每损失 20% 生命施放 M2AOE（150% 法伤，半径 1.7）
	if st.Kind == "folchr" && st.Phase == 2 && !st.Reborning && e.spec.HP > 0 {
		for st.M2AoeNextRatio > 0.05 && e.hp/e.spec.HP <= st.M2AoeNextRatio {
			st.M2AoeNextRatio -= 0.20
			st.M2AoeCount++
			act3MainCastArtsAOE(e.sim, e.position, 1.7, e.atk()*1.50)
		}
	}
}

func act3MainCastArtsAOE(ctx *simCtx, center [2]float64, radius, rawArts float64) {
	if ctx == nil || ctx.ops == nil || rawArts <= 0 {
		return
	}
	for _, op := range *ctx.ops {
		if op == nil || !op.alive() {
			continue
		}
		if math.Hypot(op.cell[0]-center[0], op.cell[1]-center[1]) <= radius {
			dmg := resolveDamage(rawArts, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
		}
	}
}

func (act3MainBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act3MainCtxState](ctx, act3MainID)
	if !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	cs.Now = t
	clear(cs.DynamicPollute)

	// 1. 先扫描 mcreep 驱散（未恐惧时驱散 3x3 范围 3s）与 folchr 污染光环
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act3MainEnemyState](e, act3MainID)
		if !has {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		switch st.Kind {
		case "mcreep":
			if st.FearRem > 0 {
				st.FearRem = math.Max(0, st.FearRem-dt)
			}
			if st.FearRem <= 0 {
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						c := [2]int{ec[0] + dx, ec[1] + dy}
						if t+3.0 > cs.DispelUntil[c] {
							cs.DispelUntil[c] = t + 3.0
						}
					}
				}
			}
		case "folchr":
			for _, d := range [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				cs.DynamicPollute[[2]int{ec[0] + d[0], ec[1] + d[1]}] = true
			}
		}
	}

	// 2. 逐敌更新污染隐匿与首领技能状态机
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act3MainEnemyState](e, act3MainID)
		if !has {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		// 污染格赋予隐匿/迷彩（mcreep 自身不吃污染隐匿；folchr 不受自身动态污染光环永久隐匿）
		if st.Kind != "mcreep" {
			polluted := cs.isCellPolluted(ec, t)
			if st.Kind == "folchr" {
				polluted = cs.BasePolluted[ec] && !(cs.DispelUntil[ec] > t)
			}
			if polluted && !st.PolluteStealthApplied {
				st.PolluteStealthApplied = true
				e.targetFree |= tfHidden
				e.camouflage = true
			} else if !polluted && st.PolluteStealthApplied {
				st.PolluteStealthApplied = false
				e.targetFree &^= tfHidden
				e.camouflage = false
			}
		}

		switch st.Kind {
		case "mirbst":
			st.AliveTime += dt
			if st.Transitioning {
				st.TransitionRem -= dt
				if st.TransitionRem <= 0 {
					st.Transitioning = false
					st.Phase = 2
					st.FrenzyRem = 60.0
					e.invincible = false
					// 保留当前 HP（不回满）
				}
				continue
			}
			if st.Phase == 1 && e.spec.HP > 0 {
				if e.hp <= e.spec.HP*0.50 || st.AliveTime >= 120.0 {
					st.Transitioning = true
					st.TransitionRem = 10.0
					e.invincible = true
					releaseEnemyBlock(e)
					continue
				}
			}
			if st.Phase == 2 {
				if st.FrenzyRem > 0 {
					st.FrenzyRem = math.Max(0, st.FrenzyRem-dt)
				}
				st.ThrowStoneRem -= dt
				if st.ThrowStoneRem <= 0 {
					st.ThrowStoneRem = st.ThrowStoneCD
					// ThrowStone: 150% ATK 物伤 + 10s 晕眩（优先最近在场干员）
					var tgt *operator
					if ctx.ops != nil {
						tgt = nearestChapterTarget(e, *ctx.ops, math.Inf(1), t)
					}
					if tgt != nil {
						target := tgt
						atkVal := e.atk()
						deliver := func(hitT float64, _ *Verdict) {
							if target == nil || !target.alive() {
								return
							}
							scale := 1.0
							if until, has := st.IncreasedDmgUntil[target]; has && hitT < until {
								scale = 2.0
							}
							dmg := resolveDamage(atkVal*1.50*scale, "PHYSICAL", 1.0, target.defense(), target.res(), target.dodgeVs("PHYSICAL"))
							target.takeWithMeta(dmg, "PHYSICAL", nil, 0)
							if target.alive() {
								target.applyStun(10.0)
								st.IncreasedDmgUntil[target] = hitT + 20.0
							}
						}
						if !spawnEnemySkillProjectile(ctx, e, target, [2]float64{}, false, "ThrowStone", "projectile_enemy_mirbst_s", e.spec.Name+"→ThrowStone", t, deliver) {
							deliver(t, ctx.verdict)
						}
					}
				}
			}

		case "folchr":
			if st.Reborning {
				st.SwitchAfter -= dt
				if !st.Switched && st.SwitchAfter <= 1e-9 {
					st.Switched = true
					if routes := e.spec.BossBranches[st.RouteBranch]; len(routes) > 0 {
						switchBossRoute(e, routes[0])
						for y := 0; y < 8; y++ {
							for x := 15; x < 30; x++ {
								cs.BasePolluted[[2]int{x, y}] = true
							}
						}
					}
				}
				st.RebornRem -= dt
				if st.RebornRem <= 1e-9 {
					st.Reborning = false
					setBossImmunity(e, false)
					e.hp = e.spec.HP
					e.spec.Interval = st.BaseInterval + 4.0
				}
				continue
			}
			if st.Phase == 2 {
				st.FearTimer -= dt
				if st.FearTimer <= 1e-9 {
					ctx.summonBranchPhase(e, st.FearBranch, st.FearCasts, t)
					st.FearCasts++
					st.FearTimer += st.FearCD
				}
			}
			if st.Phase == 1 {
				st.RangeAtkRem -= dt
				if st.RangeAtkRem <= 0 {
					st.RangeAtkRem = st.RangeAtkCD
					center := e.position
					if ctx.ops != nil {
						if target := nearestChapterTarget(e, *ctx.ops, math.Inf(1), t); target != nil {
							center = target.cell
						}
					}
					dest := center
					atkVal := e.atk()
					deliver := func(_ float64, _ *Verdict) {
						act3MainCastArtsAOE(ctx, dest, 1.7, atkVal*0.50)
						// 恐惧半径 1.7 内的 mcreep
						if ctx.enemies == nil {
							return
						}
						for _, cand := range *ctx.enemies {
							if cand == nil || !cand.alive() {
								continue
							}
							if cst, ok2 := getEnemyActState[act3MainEnemyState](cand, act3MainID); ok2 && cst.Kind == "mcreep" {
								if math.Hypot(cand.position[0]-dest[0], cand.position[1]-dest[1]) <= 1.7 {
									cst.FearRem = math.Max(cst.FearRem, 8.0)
								}
							}
						}
					}
					if !spawnEnemySkillProjectile(ctx, e, nil, dest, true, "PowerAttack", "projectile_enemy_folchr_power", e.spec.Name+"→PowerAttack", t, deliver) {
						deliver(t, ctx.verdict)
					}
				}
			}
		}
	}
}
