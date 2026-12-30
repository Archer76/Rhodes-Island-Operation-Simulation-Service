package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act54side.go 实现 SideStory「月行水上」(act54side / P3R 联动) 全量活动机制：
// - P3R 伤害相性（弱点/正常/免疫/反射）与【倒地】状态机
// - 预置装置 `trap_335_totalattack`（全场总攻击 0.1s 轮询 / +0.1s 算攻 / +0.8s 结算 / 8s CD）
// - 特殊地形「交接！」(`tile_replace_road` / `tile_replace_wall`) 重叠部署与 0.2× 再部署冷却
// - 全 21 种活动敌人及首领「“死志的凝结”」(`enemy_1589_pppdth`) 完整机制

const (
	act54ID = "act54side"

	act54AffinityWeak    = 0
	act54AffinityNormal  = 1
	act54AffinityImmune  = 2
	act54AffinityReflect = 3
)

func init() {
	registerActivityMechSpecBuilder(act54ID, buildAct54MechSpec)
	registerActivityBattleHook(act54BattleHook{})
}

type act54MechConfig struct {
	Enabled        bool     `json:"enabled"`
	HasTotalAttack bool     `json:"has_total_attack"`
	ReplaceCells   [][2]int `json:"replace_cells,omitempty"`
	BossLevel      int      `json:"boss_level,omitempty"`
	RprRadiusScale float64  `json:"rpr_radius_scale,omitempty"`
}

func buildAct54MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct54 := strings.HasPrefix(strings.ToLower(st.Code), "sr-") || strings.Contains(strings.ToLower(st.LevelID), "act54side")
	hasTotalAttack := false
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		for _, tk := range pre.Tokens {
			if tk.Key == "trap_335_totalattack" {
				hasTotalAttack = true
				isAct54 = true
			}
		}
	}
	var replaceCells [][2]int
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tk := st.Map.Tiles[y][x].Key
			if tk == "tile_replace_road" || tk == "tile_replace_wall" {
				replaceCells = append(replaceCells, [2]int{x, y})
				isAct54 = true
			}
		}
	}
	if !isAct54 {
		return nil
	}
	cfg := act54MechConfig{
		Enabled:        true,
		HasTotalAttack: hasTotalAttack,
		ReplaceCells:   replaceCells,
		RprRadiusScale: 1.0,
	}
	if strings.Contains(strings.ToLower(st.LevelID), "ex08") || strings.EqualFold(st.Code, "SR-EX-8") {
		cfg.BossLevel = 1
	}
	for _, r := range st.Runes {
		if r.Key == "enemy_attackradius_mul" && maskApplies(r.DifficultyMask, difficulty) {
			if sc := bbNumber(r.Blackboard, "scale"); sc != nil && *sc > 0 {
				cfg.RprRadiusScale = *sc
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
	out.Mechanisms = append(out.Mechanisms, act54ID)
	out.MechConfig[act54ID] = blob
	return nil
}

type act54CtxState struct {
	Enabled        bool
	HasTotalAttack bool
	ReplaceCells   map[[2]int]bool
	BossLevel      int
	RprRadiusScale float64

	PollAccum          float64
	TotalAttackCDUntil float64
	TotalAttackPending bool
	TotalAttackSnapAt  float64
	TotalAttackSnapped bool
	TotalAttackHitAt   float64
	TotalAttackPower   float64
	TotalAttackCount   int
}

type act54EnemyState struct {
	HasP3R    bool
	BaseKind  string
	Phys      int
	Magic     int
	Elem      int
	WeakMax   float64
	FallDur   float64
	WeakAccum float64

	// pppdp 炸膛增益
	BackfireCD   float64
	BackfireBuff bool
	FrenzyLeft   float64

	// pppmag 25% 最大生命屏障
	BarrierHP float64

	// pppham 攻击计数
	AtkCount int

	// pppdth 首领状态
	IsBoss         bool
	BossLevel      int
	BossMode       string // "A" | "B"
	BossRebornDone bool
	BossRecovering bool
	BossRecoverRem float64
	BossRegenAccum float64
	BossRebornHits int
	RevCD          float64
	RevChanneling  bool
	RevChannelRem  float64
	DisarmedRem    float64
}

func act54BaseEnemyKind(id string) string {
	id = strings.TrimSpace(id)
	for _, suf := range []string{"_2", "_3", "_4", "_5"} {
		if strings.HasSuffix(id, suf) {
			return strings.TrimSuffix(id, suf)
		}
	}
	return id
}

func act54LookupProfile(id string) (phys, magic, elem int, weakMax, fallDur float64, ok bool) {
	base := act54BaseEnemyKind(id)
	switch base {
	case "enemy_10184_pppsbr":
		return 0, 0, 0, 2000, 15, true
	case "enemy_10185_pppshd":
		return 1, 0, 0, 2000, 15, true
	case "enemy_10186_ppparc":
		return 0, 1, 1, 2000, 15, true
	case "enemy_10187_pppwiz":
		return 0, 1, 2, 2000, 15, true
	case "enemy_10188_pppdp":
		return 1, 1, 0, 4000, 10, true
	case "enemy_10189_pppmag":
		return 0, 2, 0, 4000, 10, true
	case "enemy_10190_pppham":
		return 2, 0, 0, 4000, 10, true
	case "enemy_10191_pppgst":
		return 1, 0, 1, 2000, 15, true
	case "enemy_10192_ppprpr":
		return 1, 1, 1, 4000, 10, true
	case "enemy_1589_pppdth":
		return 0, 2, 1, 6000, 5, true
	default:
		return 1, 1, 1, 0, 0, false
	}
}

func (st *act54EnemyState) effectiveAffinity(slot string) int {
	var raw int
	switch slot {
	case "PHYSICAL":
		raw = st.Phys
	case "MAGIC":
		raw = st.Magic
	case "ELEMENT":
		raw = st.Elem
	default:
		return act54AffinityNormal
	}
	if st.IsBoss {
		if st.BossMode == "B" {
			switch slot {
			case "PHYSICAL":
				raw = act54AffinityImmune
			case "MAGIC":
				raw = act54AffinityWeak
			default:
				raw = act54AffinityNormal
			}
		} else {
			switch slot {
			case "PHYSICAL":
				raw = act54AffinityWeak
			case "MAGIC":
				raw = act54AffinityImmune
			default:
				raw = act54AffinityNormal
			}
		}
		if st.BossRebornDone && raw == act54AffinityImmune {
			raw = act54AffinityReflect
		}
	}
	if st.BackfireBuff && raw == act54AffinityNormal {
		raw = act54AffinityImmune
	}
	return raw
}

func act54WeakSuppressed(e *enemy, st *act54EnemyState) bool {
	if st == nil || !st.HasP3R {
		return true
	}
	if st.FrenzyLeft > 0 || st.BossRecovering {
		return true
	}
	if st.BaseKind == "enemy_10190_pppham" && e.blockedBy == nil {
		return true
	}
	// 伤眼路灯/吓人路灯 屏障存在时，半径 2.5 格内所有敌方弱点失效
	if e.sim != nil && e.sim.enemies != nil {
		for _, other := range *e.sim.enemies {
			if other == nil || !other.alive() || other.leaked || other.offMap {
				continue
			}
			ost, ok := getEnemyActState[act54EnemyState](other, act54ID)
			if !ok || ost.BaseKind != "enemy_10189_pppmag" || ost.BarrierHP <= 0 {
				continue
			}
			dx := other.position[0] - e.position[0]
			dy := other.position[1] - e.position[1]
			if dx*dx+dy*dy <= 2.5*2.5+1e-9 {
				return true
			}
		}
	}
	return false
}

func act54TriggerDowned(e *enemy, st *act54EnemyState) {
	if e == nil || st == nil || e.isDowned() || st.FallDur <= 0 {
		return
	}
	st.WeakAccum = 0
	st.BackfireBuff = false
	st.FrenzyLeft = 0
	if st.RevChanneling {
		st.RevChanneling = false
		st.RevChannelRem = 0
	}
	e.applyDowned(st.FallDur)
}

type act54BattleHook struct{}

func (act54BattleHook) ActivityID() string { return act54ID }

func (act54BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act54ID]
	if !ok || len(raw) == 0 {
		return
	}
	var cfg act54MechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	rc := make(map[[2]int]bool, len(cfg.ReplaceCells))
	for _, c := range cfg.ReplaceCells {
		rc[c] = true
	}
	setCtxActState(ctx, act54ID, &act54CtxState{
		Enabled:        true,
		HasTotalAttack: cfg.HasTotalAttack,
		ReplaceCells:   rc,
		BossLevel:      cfg.BossLevel,
		RprRadiusScale: cfg.RprRadiusScale,
	})
}

func (act54BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act54CtxState](e.sim, act54ID)
	if !ok || !cs.Enabled {
		return
	}
	phys, magic, elem, wmax, fdur, hasP3R := act54LookupProfile(e.spec.EnemyID)
	if !hasP3R {
		return
	}
	base := act54BaseEnemyKind(e.spec.EnemyID)
	st := &act54EnemyState{
		HasP3R:   true,
		BaseKind: base,
		Phys:     phys,
		Magic:    magic,
		Elem:     elem,
		WeakMax:  wmax,
		FallDur:  fdur,
	}
	switch base {
	case "enemy_10188_pppdp":
		st.BackfireCD = 5.0
	case "enemy_10189_pppmag":
		st.BarrierHP = e.spec.HP * 0.25
	case "enemy_10191_pppgst":
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
	case "enemy_10192_ppprpr":
		if cs.RprRadiusScale > 0 && cs.RprRadiusScale != 1.0 {
			e.spec.AttackRange *= cs.RprRadiusScale
		}
	case "enemy_1589_pppdth":
		st.IsBoss = true
		st.BossLevel = cs.BossLevel
		st.BossMode = "A"
		st.RevCD = 25.0
	}
	setEnemyActState(e, act54ID, st)
}

func (act54BattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	cs, ok := getCtxActState[act54CtxState](ctx, act54ID)
	if !ok || !cs.Enabled || !cs.ReplaceCells[cell] || ctx.ops == nil {
		return ActivityDeployDecision{}
	}
	for _, existing := range *ctx.ops {
		if existing == nil || !existing.alive() || existing == op || existing.isSummon {
			continue
		}
		ec := [2]int{int(math.RoundToEven(existing.cell[0])), int(math.RoundToEven(existing.cell[1]))}
		if ec == cell {
			return ActivityDeployDecision{
				ReplaceOp:   existing,
				RedeployMul: 0.2,
			}
		}
	}
	return ActivityDeployDecision{}
}

func (act54BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok {
		return 1.0
	}
	if st.BossRecovering || st.RevChanneling || st.DisarmedRem > 0 {
		return 0.0
	}
	mul := 1.0
	if st.FrenzyLeft > 0 {
		mul *= 2.0
	}
	if st.IsBoss && st.BossMode == "B" {
		mul *= 2.0
	}
	return mul
}

func (act54BattleHook) EnemyAspdDelta(e *enemy) float64 {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok {
		return 0
	}
	d := 0.0
	if st.FrenzyLeft > 0 {
		d += 100.0
	}
	if st.IsBoss && st.BossMode == "A" {
		d += 50.0
	}
	return d
}

func (act54BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || !st.HasP3R {
		return amount
	}
	if st.BossRecovering {
		return 0
	}
	slot := canonicalDamageType(strings.ToUpper(dmgType))
	if slot == "PHYSICAL" || slot == "MAGIC" || slot == "ELEMENT" {
		aff := st.effectiveAffinity(slot)
		if aff == act54AffinityImmune || aff == act54AffinityReflect {
			if aff == act54AffinityReflect && src != nil && src.alive() {
				src.takeWithMeta(amount*0.10, "TRUE", nil, 0)
			}
			if st.BackfireBuff && st.FrenzyLeft <= 0 {
				st.FrenzyLeft = 10.0
			}
			return 0
		}
	}
	// pppmag 25% 屏障吸收物/法伤害
	if st.BarrierHP > 0 && isPhysOrArtsDamage(slot) {
		if amount <= st.BarrierHP {
			st.BarrierHP -= amount
			return 0
		}
		amount -= st.BarrierHP
		st.BarrierHP = 0
	}
	return amount
}

func (act54BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok {
		return amount
	}
	// 首领首次致命伤拦截进入 10.33s 恢复模式
	if st.IsBoss && !st.BossRebornDone {
		st.BossRebornDone = true
		st.BossRecovering = true
		st.BossRecoverRem = 10.33
		st.BossRegenAccum = 0
		st.BossRebornHits = 0
		st.WeakAccum = 0
		e.hp = math.Max(1, e.spec.HP*0.01)
		e.invincible = true
		e.spec.Unblockable = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func (act54BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if dealt <= 0 || e == nil || !e.alive() || e.isDowned() {
		return
	}
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || !st.HasP3R || act54WeakSuppressed(e, st) {
		return
	}
	slot := canonicalDamageType(strings.ToUpper(dmgType))
	if slot != "PHYSICAL" && slot != "MAGIC" {
		return
	}
	if st.effectiveAffinity(slot) != act54AffinityWeak {
		return
	}
	st.WeakAccum += dealt
	if st.WeakMax > 0 && st.WeakAccum >= st.WeakMax {
		act54TriggerDowned(e, st)
	}
}

func (act54BattleHook) FilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64 {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || !st.HasP3R {
		return amount
	}
	aff := st.effectiveAffinity("ELEMENT")
	if aff == act54AffinityImmune || aff == act54AffinityReflect {
		if aff == act54AffinityReflect && attacker != nil && attacker.alive() {
			attacker.takeWithMeta(amount*0.10, "TRUE", nil, 0)
		}
		if st.BackfireBuff && st.FrenzyLeft <= 0 {
			st.FrenzyLeft = 10.0
		}
		return 0
	}
	return amount
}

func (act54BattleHook) OnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64) {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || !st.HasP3R || e.isDowned() || act54WeakSuppressed(e, st) {
		return
	}
	if st.effectiveAffinity("ELEMENT") == act54AffinityWeak {
		act54TriggerDowned(e, st)
	}
}

func (act54BattleHook) OnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64) {
	if kind != "downed" {
		return
	}
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || !st.IsBoss || st.BossRecovering {
		return
	}
	// 首领【倒地】结束时切换形态 + 清空击破值 + 5s 无敌
	if st.BossMode == "A" {
		st.BossMode = "B"
		e.spec.Unblockable = true
		releaseEnemyBlock(e)
	} else {
		st.BossMode = "A"
		e.spec.Unblockable = false
	}
	st.AtkCount = 0
	st.WeakAccum = 0
	e.invincibleUntil = math.Max(e.invincibleUntil, t+5.0)
}

func (act54BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok {
		return false
	}
	if st.RevChanneling || st.DisarmedRem > 0 {
		return true
	}
	if st.BossRecovering {
		// 恢复模式：最多 6 次全场 0.5×ATK 法伤
		if st.BossRebornHits < 6 {
			st.BossRebornHits++
			for _, u := range ops {
				if u != nil && u.alive() {
					dmg := resolveDamage(e.atk()*0.5, "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
					u.takeWithMeta(dmg, "MAGIC", nil, 0)
				}
			}
		}
		return true
	}
	if st.IsBoss {
		st.AtkCount++
		if st.BossMode == "A" && st.AtkCount >= 3 {
			st.AtkCount = 0
			scale := 2.5
			if st.BossLevel > 0 {
				scale = 3.5
			}
			dmg := resolveDamage(e.atk()*scale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
			op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
			return true
		}
		if st.BossMode == "B" && st.AtkCount >= 3 {
			st.AtkCount = 0
			for _, u := range ops {
				if u == nil || !u.alive() {
					continue
				}
				dx := u.cell[0] - e.position[0]
				dy := u.cell[1] - e.position[1]
				if dx*dx+dy*dy <= 2.6*2.6+1e-9 {
					for h := 0; h < 6; h++ {
						if !u.alive() {
							break
						}
						dmg := resolveDamage(e.atk()*0.6, "PHYSICAL", 1.0, u.defense(), u.res(), u.dodgeVs("PHYSICAL"))
						u.takeWithMeta(dmg, "PHYSICAL", nil, 0)
					}
				}
			}
			return true
		}
	}
	return false
}

func (act54BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	st, ok := getEnemyActState[act54EnemyState](e, act54ID)
	if !ok || op == nil {
		return
	}
	switch st.BaseKind {
	case "enemy_10189_pppmag":
		// 十字 4 格（除中心）法术溅射
		tc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		for _, u := range ops {
			if u == nil || !u.alive() || u == op {
				continue
			}
			uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
			md := int(math.Abs(float64(uc[0]-tc[0])) + math.Abs(float64(uc[1]-tc[1])))
			if md == 1 {
				dmg := resolveDamage(e.atk(), "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
				u.takeWithMeta(dmg, "MAGIC", nil, 0)
			}
		}
	case "enemy_10190_pppham":
		st.AtkCount++
		if st.AtkCount >= 3 {
			st.AtkCount = 0
			op.applyStun(7.0)
		}
	}
}

func (act54BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act54CtxState](ctx, act54ID)
	if !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}

	// 1. 逐敌推进技能与状态计时器
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, ok := getEnemyActState[act54EnemyState](e, act54ID)
		if !ok {
			continue
		}
		if st.FrenzyLeft > 0 {
			st.FrenzyLeft = math.Max(0, st.FrenzyLeft-dt)
		}
		if st.DisarmedRem > 0 {
			st.DisarmedRem = math.Max(0, st.DisarmedRem-dt)
		}
		// 结巴铳/咆哮铳【炸膛】技能（5s CD）
		if st.BaseKind == "enemy_10188_pppdp" && !e.isDowned() {
			st.BackfireCD -= dt
			if st.BackfireCD <= 0 {
				st.BackfireCD = 5.0
				for _, other := range *ctx.enemies {
					if other == nil || other == e || !other.alive() || other.leaked || other.offMap || other.isDowned() {
						continue
					}
					if ost, has := getEnemyActState[act54EnemyState](other, act54ID); has && ost.HasP3R {
						ost.BackfireBuff = true
					}
				}
				ctx.DamageEnemyTrue(e, 100, t)
			}
		}
		// 首领恢复模式与【最后的奖赏】
		if st.IsBoss {
			if st.BossRecovering {
				st.BossRecoverRem -= dt
				st.BossRegenAccum += dt
				for st.BossRegenAccum >= 0.1 {
					st.BossRegenAccum -= 0.1
					e.hp = math.Min(e.spec.HP, e.hp+e.spec.HP*0.01)
				}
				if st.BossRecoverRem <= 0 {
					st.BossRecovering = false
					e.invincible = false
					e.hp = e.spec.HP
					st.RevCD = 25.0
					if st.BossMode == "A" {
						st.BossMode = "B"
						e.spec.Unblockable = true
					} else {
						st.BossMode = "A"
						e.spec.Unblockable = false
					}
					e.invincibleUntil = math.Max(e.invincibleUntil, t+5.0)
				}
			} else if st.BossRebornDone && !e.isDowned() {
				if st.RevChanneling {
					st.RevChannelRem -= dt
					if st.RevChannelRem <= 0 {
						st.RevChanneling = false
						st.DisarmedRem = 7.0
						st.RevCD = 30.0
						if ctx.ops != nil {
							for _, u := range *ctx.ops {
								if u != nil && u.alive() {
									dmg := u.maxHP() * 0.99
									if dmg >= u.hp {
										dmg = math.Max(0, u.hp-1.0)
									}
									if dmg > 0 {
										u.takeWithMeta(dmg, "TRUE", nil, 0)
									}
								}
							}
						}
					}
				} else {
					st.RevCD -= dt
					if st.RevCD <= 0 {
						st.RevChanneling = true
						st.RevChannelRem = 5.33
					}
				}
			}
		}
	}

	// 2. 全场总攻击状态机
	if !cs.HasTotalAttack {
		return
	}
	if cs.TotalAttackPending {
		if !cs.TotalAttackSnapped && t+1e-9 >= cs.TotalAttackSnapAt {
			cs.TotalAttackSnapped = true
			sumAtk := 15000.0
			if ctx.ops != nil {
				for _, u := range *ctx.ops {
					if u != nil && u.alive() && !u.isSummon {
						sumAtk += u.atk()
					}
				}
			}
			cs.TotalAttackPower = sumAtk
		}
		if t+1e-9 >= cs.TotalAttackHitAt {
			cs.TotalAttackPending = false
			cs.TotalAttackCount++
			for _, e := range *ctx.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				ctx.DamageEnemyTrue(e, cs.TotalAttackPower, t)
				if e.isDowned() {
					e.downedTimer = 0
					dispatchActivityOnEnemyControlExit(e, "downed", ctx, t)
				}
			}
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "act54_total_attack", Who: "全场总攻击",
				})
			}
		}
		return
	}

	cs.PollAccum += dt
	if cs.PollAccum+1e-9 >= 0.1 {
		cs.PollAccum = 0
		if t+1e-9 < cs.TotalAttackCDUntil {
			return
		}
		p3rCount := 0
		allDowned := true
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			st, has := getEnemyActState[act54EnemyState](e, act54ID)
			if !has || !st.HasP3R {
				continue
			}
			p3rCount++
			if !e.isDowned() {
				allDowned = false
				break
			}
		}
		if p3rCount > 0 && allDowned {
			cs.TotalAttackPending = true
			cs.TotalAttackSnapped = false
			cs.TotalAttackSnapAt = t + 0.1
			cs.TotalAttackHitAt = t + 0.8
			cs.TotalAttackCDUntil = t + 8.0
		}
	}
}
