package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act4mainss.go 实现主线第十七章「相变临界」(act4mainss) 完整活动机制：
// - AMa-10 (`enemy_1590_muama`): SameTargetAtkUp(+100×4) / 防火墙 90% 物法减伤 / Blink(60/30, H17-4 40/40) / 横纵线攻(100%物伤+8s/10s晕眩+120真伤/s)
// - AMa-10异构体 (`enemy_1591_mutwin` / `_2`): SameTargetAtkUp / 防火墙 / 线攻(200真伤/s+5s晕眩) / 双子假死(0.1s重生至2%HP→无敌不可阻挡不动回血4%/s至100%，双子同进假死立即同亡)
// - 终始 (`enemy_1593_musnake`): 防火墙 90% DR / 自缚 / 999s超时扣50生命 / StepKill(每失20%HP触发10s破盾判定→破盾5%最大生命真伤+7s晕眩，未破回血20%) / GlobalLineAttack(cd=25/init=15, 10s晕眩+300真伤/s)
// - 泄漏源 (`enemy_10211_murad`) & 裂隙 (`trap_329_rift`): 隐匿无敌→干员进入曼哈顿距离<=2显形并晕眩+120真伤/s→连续引导4s全场回8SP+开启5s首领防火墙缺口+自毁

const act4MainID = "act4mainss"

func init() {
	registerActivityMechSpecBuilder(act4MainID, buildAct4MainMechSpec)
	registerActivityBattleHook(act4MainBattleHook{})
}

type act4MainMechConfig struct {
	Enabled      bool     `json:"enabled"`
	StageCode    string   `json:"stage_code,omitempty"`
	IsH174       bool     `json:"is_h174,omitempty"`
	RiftCells    [][2]int `json:"rift_cells,omitempty"`
	SnakeTimeout float64  `json:"snake_timeout,omitempty"` // 默认 999s，测试可覆写
	FirewallDR   float64  `json:"firewall_dr,omitempty"`   // 默认 0.9
}

func buildAct4MainMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	lid := strings.ToLower(st.LevelID)
	code := strings.ToLower(st.Code)
	matched := strings.Contains(lid, "17-") || strings.Contains(lid, "main_17") || strings.Contains(lid, "hard_17") ||
		strings.HasPrefix(code, "17-") || strings.HasPrefix(code, "h17-")
	if !matched && !stageHasBoss(st, "enemy_1591_mutwin", "enemy_1593_musnake") {
		return nil
	}
	cfg := act4MainMechConfig{
		Enabled:      true,
		StageCode:    st.Code,
		IsH174:       strings.Contains(lid, "hard_17-04") || strings.EqualFold(st.Code, "H17-4"),
		SnakeTimeout: 999.0,
		FirewallDR:   0.9,
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		for _, tk := range pre.Tokens {
			if tk.Key == "trap_329_rift" {
				cfg.RiftCells = append(cfg.RiftCells, tk.Cell)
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
	out.Mechanisms = append(out.Mechanisms, act4MainID)
	out.MechConfig[act4MainID] = blob
	return nil
}

type act4MainOpDot struct {
	Op        *operator
	DPS       float64
	Rem       float64
	TickAccum float64
}

type act4MainCtxState struct {
	Enabled           bool
	IsH174            bool
	RiftCells         [][2]int
	SnakeTimeout      float64
	FirewallDR        float64
	FirewallBreachRem float64
	OpDots            []*act4MainOpDot
	BreachCount       int
}

type act4MainEnemyState struct {
	Kind string // "muama" | "mutwin" | "musnake" | "murad"

	// SameTargetAtkUp (+100 ATK per stack, cap 4)
	LastTarget       *operator
	SameTargetStacks int

	// 防火墙 (0.9 DR)
	HasFirewall       bool
	FirewallBreachRem float64

	// Blink (muama)
	BlinkCD  float64
	BlinkRem float64

	// Line attacks (muama / mutwin / musnake)
	HorizCD  float64
	HorizRem float64
	VertCD   float64
	VertRem  float64

	// Twin FakeDeath (mutwin)
	RebornDelayRem float64
	InFakeDeath    bool

	// 终始 (musnake)
	AliveTime                              float64
	TimeoutLimit                           float64
	TimeoutPenalty                         int
	TimeoutTriggered                       bool
	StepKillNext                           float64 // 0.8, 0.6, 0.4, 0.2
	StepKillActive                         bool
	StepRatio, InjuredRatio                float64
	PhaseClicks, NormalClicks, FinalClicks int
	NormalRem, FinalDelay                  float64
	FinalWait                              bool
	StepKillRem                            float64
	InjuredCount                           int
	HealCount                              int

	// 泄漏源 (murad)
	MuradRevealed    bool
	MuradChannelTime float64
	MuradTickAccum   float64
	MuradCompleted   bool
	MuradChannelOp   *operator
}

type act4MainBattleHook struct{}

func (act4MainBattleHook) ActivityID() string { return act4MainID }

func (act4MainBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act4MainID]
	if !ok {
		return
	}
	var cfg act4MainMechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	if cfg.SnakeTimeout <= 0 {
		cfg.SnakeTimeout = 999.0
	}
	if cfg.FirewallDR <= 0 {
		cfg.FirewallDR = 0.9
	}
	setCtxActState(ctx, act4MainID, &act4MainCtxState{
		Enabled:      true,
		IsH174:       cfg.IsH174,
		RiftCells:    cfg.RiftCells,
		SnakeTimeout: cfg.SnakeTimeout,
		FirewallDR:   cfg.FirewallDR,
	})
}

func (act4MainBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act4MainCtxState](e.sim, act4MainID)
	if !ok || !cs.Enabled {
		return
	}
	id := e.spec.EnemyID
	switch {
	case strings.HasPrefix(id, "enemy_1590_muama"):
		blinkCD, blinkInit := 60.0, 30.0
		if cs.IsH174 {
			blinkCD, blinkInit = 40.0, 40.0
		}
		setEnemyActState(e, act4MainID, &act4MainEnemyState{
			Kind:        "muama",
			HasFirewall: true,
			BlinkCD:     blinkCD,
			BlinkRem:    blinkInit,
			HorizCD:     40.0,
			HorizRem:    40.0,
			VertCD:      40.0,
			VertRem:     20.0,
		})
	case strings.HasPrefix(id, "enemy_1591_mutwin"):
		setEnemyActState(e, act4MainID, &act4MainEnemyState{
			Kind:        "mutwin",
			HasFirewall: true,
			HorizCD:     40.0,
			HorizRem:    40.0,
			VertCD:      40.0,
			VertRem:     20.0,
		})
	case strings.HasPrefix(id, "enemy_1593_musnake"):
		nums, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
		step := bossNum(nums, "StepKill.hp_ratio", 0.2)
		injured := parseAct56SkillsFromRaw(e.spec.RawSources)["Injured"]
		e.spec.Unblockable = true
		setEnemyActState(e, act4MainID, &act4MainEnemyState{
			Kind:           "musnake",
			StepRatio:      step,
			InjuredRatio:   bossNum(injured.Nums, "hp_ratio", 0.05),
			NormalRem:      5,
			HasFirewall:    true,
			TimeoutLimit:   cs.SnakeTimeout,
			TimeoutPenalty: 50,
			StepKillNext:   1 - step,
			HorizCD:        25.0,
			HorizRem:       15.0,
		})
	case strings.HasPrefix(id, "enemy_10211_murad"):
		e.targetFree |= tfHidden
		e.invincible = true
		e.spec.Unblockable = true
		setEnemyActState(e, act4MainID, &act4MainEnemyState{
			Kind: "murad",
		})
	}
}

func (act4MainBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return 0, 0, 0, 0
	}
	if (st.Kind == "muama" || st.Kind == "mutwin") && st.SameTargetStacks > 0 {
		atkDelta += float64(st.SameTargetStacks) * 100.0
	}
	return atkDelta, 0, 0, 0
}

func (act4MainBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return 1.0
	}
	if st.Kind == "musnake" || st.Kind == "murad" {
		return 0.0
	}
	if st.Kind == "mutwin" && (st.InFakeDeath || st.RebornDelayRem > 0) {
		return 0.0
	}
	return 1.0
}

func (act4MainBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return false
	}
	if st.Kind == "murad" {
		return true
	}
	if st.Kind == "mutwin" && (st.InFakeDeath || st.RebornDelayRem > 0) {
		return true
	}
	if (st.Kind == "muama" || st.Kind == "mutwin") && op != nil {
		if st.LastTarget == op {
			if st.SameTargetStacks < 4 {
				st.SameTargetStacks++
			}
		} else {
			st.LastTarget = op
			st.SameTargetStacks = 1
		}
	}
	return false
}

func (act4MainBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return amount
	}
	cs, hasCs := getCtxActState[act4MainCtxState](e.sim, act4MainID)
	if st.Kind == "mutwin" && (st.InFakeDeath || st.RebornDelayRem > 0) {
		return 0
	}
	if st.Kind == "murad" && !st.MuradRevealed {
		return 0
	}

	// 防火墙：物法伤害 90% 减伤（真实伤害穿透；开启缺口时减伤归零）
	if st.HasFirewall && isPhysOrArtsDamage(strings.ToUpper(dmgType)) {
		breached := st.FirewallBreachRem > 0 || (st.Kind != "musnake" && hasCs && cs.FirewallBreachRem > 0)
		if !breached {
			dr := 0.9
			if hasCs && cs.FirewallDR > 0 {
				dr = cs.FirewallDR
			}
			amount *= (1.0 - dr)
		}
	}

	return amount
}

func (act4MainBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return amount
	}
	if st.Kind == "musnake" && !st.TimeoutTriggered {
		if !st.FinalWait && !st.StepKillActive {
			st.FinalWait = true
			st.FinalDelay = 0.5
			st.FinalClicks = 0
			e.hp = 1
			setBossImmunity(e, true)
			e.spec.SkillAtkNoNormal = true
		}
		return 0
	}
	// AMa-10异构体 双子假死判定
	if st.Kind == "mutwin" && e.sim != nil && e.sim.enemies != nil {
		var other *enemy
		var otherSt *act4MainEnemyState
		for _, cand := range *e.sim.enemies {
			if cand == nil || cand == e || !cand.alive() || cand.leaked || cand.offMap {
				continue
			}
			if cst, ok2 := getEnemyActState[act4MainEnemyState](cand, act4MainID); ok2 && cst.Kind == "mutwin" {
				other = cand
				otherSt = cst
				break
			}
		}
		if other != nil && otherSt != nil {
			if otherSt.InFakeDeath || otherSt.RebornDelayRem > 0 {
				// 双方同时进入假死：立即共同死亡
				otherSt.InFakeDeath = false
				otherSt.RebornDelayRem = 0
				other.invincible = false
				other.targetFree &^= tfInvincible
				other.hp = 0
				return amount
			}
			// 另一只存活且未假死：进入 0.1s 重生 → 2% HP 假死态（不可被选中/无敌/不可阻挡/不动）
			st.RebornDelayRem = 0.1
			st.InFakeDeath = true
			e.hp = math.Max(1.0, e.spec.HP*0.02)
			e.invincible = true
			e.targetFree |= tfInvincible
			e.spec.Unblockable = true
			releaseEnemyBlock(e)
			return 0
		}
	}
	return amount
}

func (act4MainBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 {
		return
	}
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok || st.Kind != "musnake" {
		return
	}
	if e.spec.HP > 0 && !st.FinalWait && !st.StepKillActive && st.StepKillNext > 0.05 {
		ratio := e.hp / e.spec.HP
		if ratio <= st.StepKillNext {
			st.StepKillNext = 1 - (math.Floor((1-ratio)/st.StepRatio+1e-9)+1)*st.StepRatio
			st.PhaseClicks = 0
			setBossImmunity(e, true)
			e.spec.SkillAtkNoNormal = true
			st.StepKillActive = true
			st.StepKillRem = 10.0
		}
	}
}

func (act4MainBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
	if !ok {
		return
	}
	cs, hasCs := getCtxActState[act4MainCtxState](ctx, act4MainID)
	if st.Kind == "mutwin" && len(e.spec.BossBranches["boss"]) > 0 {
		ctx.releaseBossWave(t)
		ctx.summonBranch(e, "boss", t)
	}
	if st.Kind == "musnake" && st.TimeoutTriggered && life != nil {
		*life -= st.TimeoutPenalty
	}
	if st.Kind == "murad" && !st.MuradCompleted && hasCs {
		act4MainOpenFirewallBreach(ctx, cs, 5.0)
	}
}

func act4MainOpenFirewallBreach(ctx *simCtx, cs *act4MainCtxState, dur float64) {
	if cs == nil || dur <= 0 {
		return
	}
	cs.FirewallBreachRem = math.Max(cs.FirewallBreachRem, dur)
	cs.BreachCount++
	if ctx == nil || ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() {
			continue
		}
		if st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID); ok && st.HasFirewall {
			if st.Kind == "musnake" {
				st.NormalRem = dur
				st.NormalClicks = 0
				continue
			}
			st.FirewallBreachRem = math.Max(st.FirewallBreachRem, dur)
		}
	}
}

func act4MainAddOpDot(cs *act4MainCtxState, op *operator, dps, dur float64) {
	if cs == nil || op == nil || !op.alive() || dps <= 0 || dur <= 0 {
		return
	}
	cs.OpDots = append(cs.OpDots, &act4MainOpDot{
		Op:  op,
		DPS: dps,
		Rem: dur,
	})
}

func act4MainFireLineAttack(ctx *simCtx, cs *act4MainCtxState, e *enemy, horizontal bool, physScale, stunDur, trueDPS, dotDur float64) bool {
	if ctx == nil || ctx.ops == nil || e == nil {
		return false
	}
	// Information Flood selects one direction in a three-lane band. Each
	// lane then collides independently, ignoring targetability (enemy_skill).
	axis := 1
	if horizontal {
		axis = 0
	}
	origin := cellOf(e.position)
	var target *operator
	for _, op := range *ctx.ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, ctx.Now()) {
			continue
		}
		if math.Abs(op.cell[1-axis]-float64(origin[1-axis])) > 1 {
			continue
		}
		if target == nil || higherEnemyPriority(op, target) {
			target = op
		}
	}
	if target == nil {
		return false
	}
	applyLineHit := func(op *operator, atkVal float64) {
		if op == nil || !op.alive() {
			return
		}
		if physScale > 0 {
			dmg := resolveDamage(atkVal*physScale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
			op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
		}
		if op.alive() {
			if stunDur > 0 {
				op.applyStun(stunDur)
			}
			if trueDPS > 0 && dotDur > 0 {
				act4MainAddOpDot(cs, op, trueDPS, dotDur)
			}
		}
	}
	atkVal := e.atk()
	hint := "VerticalLine"
	fallbackKey := "projectile_enemy_muama_line_v"
	if horizontal {
		hint = "HorizontalLineAttack"
		fallbackKey = "projectile_enemy_muama_line_h"
	}
	if strings.Contains(e.spec.EnemyID, "mutwin") {
		if horizontal {
			fallbackKey = "projectile_enemy_mutwin_line_h"
		} else {
			fallbackKey = "projectile_enemy_mutwin_line_v"
		}
	}
	ps, _ := resolveEnemyAbilityProjectile(e.spec.EnemyID, hint, fallbackKey)
	dir := [2]float64{}
	dir[axis] = math.Copysign(1, target.cell[axis]-e.position[axis])
	for offset := -1; offset <= 1; offset++ {
		pos := e.position
		pos[1-axis] = float64(origin[1-axis] + offset)
		p := enemyShot(ps, pos, hint, ctx.Now())
		p.Mode, p.Dir = ProjMoveLinear, dir
		p.OnHitOp = func(_ *BattleProjectile, op *operator, _ float64, _ *Verdict) { applyLineHit(op, atkVal) }
		ctx.enemyProjectiles.Spawn(p)
	}
	return true
}

func (act4MainBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act4MainCtxState](ctx, act4MainID)
	if !ok || !cs.Enabled {
		return
	}
	if cs.FirewallBreachRem > 0 {
		cs.FirewallBreachRem = math.Max(0, cs.FirewallBreachRem-dt)
	}

	// 1. 干员真实伤害 DoT 结算
	if len(cs.OpDots) > 0 {
		kept := cs.OpDots[:0]
		for _, d := range cs.OpDots {
			if d.Op == nil || !d.Op.alive() {
				continue
			}
			d.Rem -= dt
			d.TickAccum += dt
			for d.TickAccum >= 1.0 {
				d.TickAccum -= 1.0
				if d.Op.alive() {
					d.Op.takeWithMeta(d.DPS, "TRUE", nil, 0)
				}
			}
			if d.Rem > 0 && d.Op.alive() {
				kept = append(kept, d)
			}
		}
		cs.OpDots = kept
	}

	if ctx.enemies == nil {
		return
	}

	// 2. 逐敌逻辑推进
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act4MainEnemyState](e, act4MainID)
		if !has {
			continue
		}
		if st.FirewallBreachRem > 0 {
			st.FirewallBreachRem = math.Max(0, st.FirewallBreachRem-dt)
		}

		switch st.Kind {
		case "muama":
			// Blink：向前传送并重置防火墙
			st.BlinkRem -= dt
			if st.BlinkRem <= 0 {
				st.BlinkRem = st.BlinkCD
				st.FirewallBreachRem = 0
				cs.FirewallBreachRem = 0
				releaseEnemyBlock(e)
				e.advanceAlongRoute(2.0)
			}
			// HorizontalLineAttack (100% ATK phys + 8s Stun + 120 True/s 8s)
			st.HorizRem -= dt
			if st.HorizRem <= 0 && act4MainFireLineAttack(ctx, cs, e, true, 1.0, 8.0, 120.0, 8.0) {
				st.HorizRem = st.HorizCD
			}
			// VerticalLine (100% ATK phys + 10s Stun + 120 True/s 10s)
			st.VertRem -= dt
			if st.VertRem <= 0 && act4MainFireLineAttack(ctx, cs, e, false, 1.0, 10.0, 120.0, 10.0) {
				st.VertRem = st.VertCD
			}

		case "mutwin":
			if st.InFakeDeath {
				if st.RebornDelayRem > 0 {
					st.RebornDelayRem = math.Max(0, st.RebornDelayRem-dt)
					continue
				}
				e.hp = math.Min(e.spec.HP, e.hp+e.spec.HP*0.04*dt)
				if e.hp >= e.spec.HP-1e-6 {
					e.hp = e.spec.HP
					st.InFakeDeath = false
					e.invincible = false
					e.targetFree &^= tfInvincible
					e.spec.Unblockable = false
				}
				continue
			}
			st.HorizRem -= dt
			if st.HorizRem <= 0 && act4MainFireLineAttack(ctx, cs, e, true, 1.0, 5.0, 200.0, 5.0) {
				st.HorizRem = st.HorizCD
			}
			st.VertRem -= dt
			if st.VertRem <= 0 && act4MainFireLineAttack(ctx, cs, e, false, 1.0, 5.0, 200.0, 5.0) {
				st.VertRem = st.VertCD
			}

		case "musnake":
			st.AliveTime += dt
			if st.TimeoutLimit > 0 && st.AliveTime >= st.TimeoutLimit && !st.TimeoutTriggered {
				st.TimeoutTriggered = true
				setBossImmunity(e, false)
				ctx.DamageEnemyTrue(e, e.hp+1, t)
				continue
			}
			if st.NormalRem > 0 {
				st.NormalRem -= dt
			}
			if st.FinalWait {
				st.FinalDelay = math.Max(0, st.FinalDelay-dt)
				continue
			}
			if st.StepKillActive {
				st.StepKillRem -= dt
				if st.StepKillRem <= 1e-9 {
					st.StepKillActive = false
					setBossImmunity(e, false)
					e.spec.SkillAtkNoNormal = false
					st.HealCount++
					e.hp = math.Min(e.spec.HP, e.hp+e.spec.HP*st.StepRatio)
				}
				continue
			}
			// GlobalLineAttack (cd=25/init=15, 10s Stun + 300 True/s 10s)
			if !e.isDowned() {
				st.HorizRem -= dt
				if st.HorizRem <= 0 {
					st.HorizRem = st.HorizCD
					if ctx.ops != nil {
						for _, op := range *ctx.ops {
							if op == nil || !op.alive() {
								continue
							}
							op.applyStun(10.0)
							act4MainAddOpDot(cs, op, 300.0, 10.0)
						}
					}
				}
			}

		case "murad":
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			var nearOp *operator
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
					md := int(math.Abs(float64(oc[0]-ec[0])) + math.Abs(float64(oc[1]-ec[1])))
					if md <= 2 {
						nearOp = op
						break
					}
				}
			}
			if nearOp != nil {
				if !st.MuradRevealed {
					st.MuradRevealed = true
					e.targetFree &^= tfHidden
					e.invincible = false
				}
				st.MuradChannelOp = nearOp
				nearOp.applyStun(1.0)
				st.MuradChannelTime += dt
				st.MuradTickAccum += dt
				for st.MuradTickAccum >= 1.0 {
					st.MuradTickAccum -= 1.0
					if nearOp.alive() {
						nearOp.takeWithMeta(120.0, "TRUE", nil, 0)
					}
				}
				if st.MuradChannelTime >= 4.0 && !st.MuradCompleted {
					st.MuradCompleted = true
					// 全场干员回复 +8 SP
					if ctx.ops != nil {
						for _, op := range *ctx.ops {
							if op == nil || !op.alive() || op.spec.Skill == nil {
								continue
							}
							maxSP := op.spec.Skill.SPCost * float64(max(1, op.spec.Skill.MaxCharge))
							op.sp = math.Min(maxSP, op.sp+8.0)
						}
					}
					// 开启 5s 防火墙缺口并自毁
					act4MainOpenFirewallBreach(ctx, cs, 5.0)
					e.invincible = false
					ctx.DamageEnemyTrue(e, e.hp+1, t)
				}
			} else {
				st.MuradChannelOp = nil
				st.MuradChannelTime = 0
				st.MuradTickAccum = 0
			}
		}
	}
}

// advanceAlongRoute 用于 Blink 沿路径前移指定距离（格）。
func (e *enemy) advanceAlongRoute(dist float64) {
	if e == nil || dist <= 0 || len(e.spec.Legs) == 0 {
		return
	}
	rem := dist
	for rem > 0 && e.legIndex < len(e.spec.Legs) {
		leg := e.spec.Legs[e.legIndex]
		if leg.Length <= 0 || len(leg.Points) < 2 {
			e.legIndex++
			e.legU = 0
			continue
		}
		leftInLeg := leg.Length * (1.0 - e.legU)
		if rem < leftInLeg {
			e.legU += rem / leg.Length
			e.progress += rem
			e.position = interpLegPoint(leg.Points, e.legU)
			return
		}
		rem -= leftInLeg
		e.progress += leftInLeg
		e.legIndex++
		e.legU = 0
		if e.legIndex < len(e.spec.Legs) && len(e.spec.Legs[e.legIndex].Points) > 0 {
			e.position = e.spec.Legs[e.legIndex].Points[0]
		} else {
			e.position = leg.Points[len(leg.Points)-1]
		}
	}
}

func interpLegPoint(pts [][2]float64, u float64) [2]float64 {
	if len(pts) == 0 {
		return [2]float64{}
	}
	if u <= 0 || len(pts) == 1 {
		return pts[0]
	}
	if u >= 1 {
		return pts[len(pts)-1]
	}
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
	}
	target := total * u
	acc := 0.0
	for i := 1; i < len(pts); i++ {
		seg := math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
		if acc+seg >= target && seg > 0 {
			f := (target - acc) / seg
			return [2]float64{
				pts[i-1][0] + (pts[i][0]-pts[i-1][0])*f,
				pts[i-1][1] + (pts[i][1]-pts[i-1][1])*f,
			}
		}
		acc += seg
	}
	return pts[len(pts)-1]
}

// Device actions address the boss tile. Only the uppermost active window
// accepts the click, and clicks never carry over to a different window.
func (act4MainBattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	var cells [][2]int
	if spec != nil {
		for _, sp := range spec.Spawns {
			if sp.EnemyID == "enemy_1593_musnake" {
				cells = append(cells, bossCell(bossStart(sp, [2]float64{})))
			}
			for _, child := range sp.BossBranches["boss"] {
				if child.EnemyID == "enemy_1593_musnake" {
					cells = append(cells, bossCell(bossStart(child, [2]float64{})))
				}
			}
		}
	}
	return cells
}

func (act4MainBattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	if ctx.enemies == nil {
		return false
	}
	for _, e := range *ctx.enemies {
		st, ok := getEnemyActState[act4MainEnemyState](e, act4MainID)
		if !ok || st.Kind != "musnake" || !e.alive() || e.offMap || e.leaked || bossCell(e.position) != cell {
			continue
		}
		switch {
		case st.FinalWait:
			if st.FinalDelay > 1e-9 {
				return false
			}
			st.FinalClicks++
			if st.FinalClicks == 15 {
				setBossImmunity(e, false)
				e.hp = 0
				releaseEnemyBlock(e)
				ctx.skipBossWave = true
				ctx.skippedWave = e.spec.BossWave
				ctx.releaseBossWave(t)
			}
		case st.StepKillActive:
			st.PhaseClicks++
			if st.PhaseClicks == 10 {
				st.StepKillActive = false
				st.InjuredCount++
				setBossImmunity(e, false)
				e.spec.SkillAtkNoNormal = false
				ctx.DamageEnemyTrue(e, e.spec.HP*st.InjuredRatio, t)
				if !st.FinalWait {
					e.applyDowned(7)
				}
			}
		case st.NormalRem > 0:
			st.NormalClicks++
			if st.NormalClicks == 10 {
				st.NormalRem = 0
				st.FirewallBreachRem = math.Inf(1)
			}
		default:
			return false
		}
		return true
	}
	return false
}
