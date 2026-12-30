package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act53side.go 实现 SideStory「直到大地变成一颗酸橙」(act53side / TO) 全部活动机制：
// - 兔子洞入/出口 (`tile_rabbithole_in_1`/`out_1`/`out_2`)
// - 邮箱 (`trap_334_agmbox`)、浮空信件 (`enemy_10231_agpack`) 与中立友好信使安洁莉娜 (`enemy_10232_aglina`)
// - 戴面具孩童 (`agporc`)、美食球 (`agball` 浮空/失衡摔倒 1000 友伤真伤)、厨师光环 (`agactr`)、
//   矿工矿车 (`agtski`/`agtrac`)、惊喜信件 (`agbomb`)、首领「酣睡飞行员」(`enemy_1595_agbmes`)

const act53ID = "act53side"

func init() {
	registerActivityMechSpecBuilder(act53ID, buildAct53MechSpec)
	registerActivityBattleHook(act53BattleHook{})
}

type act53MechConfig struct {
	Width          int      `json:"width,omitempty"`
	Enabled        bool     `json:"enabled"`
	MailboxCell    *[2]int  `json:"mailbox_cell,omitempty"`
	MailboxMaxSP   int      `json:"mailbox_max_sp,omitempty"`
	MailboxLevel   int      `json:"mailbox_level,omitempty"`
	RabbitInCells  [][2]int `json:"rabbit_in_cells,omitempty"`
	RabbitOutCells [][2]int `json:"rabbit_out_cells,omitempty"`
	ActrDefAuraAdd float64  `json:"actr_def_aura_add,omitempty"`
	ActrWeightAdd  float64  `json:"actr_weight_add,omitempty"`
	PackDamageCnt  int      `json:"pack_damage_cnt,omitempty"`
	BossLevel      int      `json:"boss_level,omitempty"`
}

func buildAct53MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct53 := strings.HasPrefix(strings.ToLower(st.Code), "to-") || strings.Contains(strings.ToLower(st.LevelID), "act53side")
	if !isAct53 && !stageHasBoss(st, "enemy_1595_agbmes") {
		return nil
	}
	cfg := act53MechConfig{Width: st.Map.Width,
		Enabled:       true,
		MailboxMaxSP:  3,
		MailboxLevel:  1,
		PackDamageCnt: 5,
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			switch st.Map.Tiles[y][x].Key {
			case "tile_rabbithole_in_1":
				cfg.RabbitInCells = append(cfg.RabbitInCells, [2]int{x, y})
			case "tile_rabbithole_out_1", "tile_rabbithole_out_2":
				cfg.RabbitOutCells = append(cfg.RabbitOutCells, [2]int{x, y})
			}
		}
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		for _, tk := range pre.Tokens {
			if tk.Key == "trap_334_agmbox" {
				c := tk.Cell
				cfg.MailboxCell = &c
				if tk.Level > 0 {
					cfg.MailboxLevel = tk.Level
				}
			}
		}
	}
	for _, r := range st.Runes {
		if !maskApplies(r.DifficultyMask, difficulty) {
			continue
		}
		switch r.Key {
		case "char_skill_cd_add":
			if v := bbNumber(r.Blackboard, "value"); v != nil {
				cfg.MailboxMaxSP += int(math.Round(*v))
			}
		case "enemy_weight_add":
			if v := bbNumber(r.Blackboard, "value"); v != nil {
				cfg.ActrWeightAdd += *v
			}
		case "enemy_talent_blackb_add":
			if v := bbNumber(r.Blackboard, "def"); v != nil {
				cfg.ActrDefAuraAdd += *v
			}
		case "enemy_talent_blackb_max":
			if v := bbNumber(r.Blackboard, "1.damage_cnt"); v != nil && *v > 0 {
				cfg.PackDamageCnt = int(math.Round(*v))
			}
		}
	}
	if cfg.MailboxMaxSP < 1 {
		cfg.MailboxMaxSP = 1
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, act53ID)
	out.MechConfig[act53ID] = blob
	return nil
}

type act53CtxState struct {
	Width          int
	Bombs          []pilotBomb
	Enabled        bool
	MailboxCell    *[2]int
	MailboxSP      int
	MailboxMaxSP   int
	MailboxLevel   int
	LinaLevel      int
	ActrDefAuraAdd float64
	ActrWeightAdd  float64
	PackDamageCnt  int

	OpAspdBuff map[*operator]struct {
		Until float64
		Delta float64
	}
}

type act53EnemyState struct {
	*pilotState
	Pulled      bool
	PlaneTimer  float64
	BaseKind    string
	IsVar2      bool
	MaskBroken  bool    // agporc 面具是否已碎
	BallBuffed  bool    // agball 初始高抗/高移速是否保留
	BallStunRem float64 // agball 摔倒瘫痪
	PackHits    int     // agpack 受击次数
	BombTimer   float64 // agbomb 5s 倒计时
	LinaCD      float64 // aglina 技能 CD
	LinaCarry   bool
	CarryStacks int // Boss agbmes 信件层数
	IsBoss      bool
	BossPhase   int
	BossReborn  bool
	RebornRem   float64
}

func act53BaseKind(id string) (string, bool) {
	s := strings.TrimSpace(id)
	if strings.HasSuffix(s, "_2") {
		return strings.TrimSuffix(s, "_2"), true
	}
	return s, false
}

type act53BattleHook struct{}

func (act53BattleHook) ActivityID() string { return act53ID }

func (act53BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act53ID]
	if !ok || len(raw) == 0 {
		return
	}
	var cfg act53MechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	if cfg.PackDamageCnt <= 0 {
		cfg.PackDamageCnt = 5
	}
	setCtxActState(ctx, act53ID, &act53CtxState{Width: cfg.Width,
		Enabled:        true,
		MailboxCell:    cfg.MailboxCell,
		MailboxMaxSP:   cfg.MailboxMaxSP,
		MailboxLevel:   cfg.MailboxLevel,
		ActrDefAuraAdd: cfg.ActrDefAuraAdd,
		ActrWeightAdd:  cfg.ActrWeightAdd,
		PackDamageCnt:  cfg.PackDamageCnt,
		OpAspdBuff: map[*operator]struct {
			Until float64
			Delta float64
		}{},
	})
}

func (act53BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act53CtxState](e.sim, act53ID)
	if !ok || !cs.Enabled {
		return
	}
	base, isVar2 := act53BaseKind(e.spec.EnemyID)
	st := &act53EnemyState{BaseKind: base, IsVar2: isVar2}
	switch base {
	case "enemy_10232_aglina":
		e.friendlyNeutral = true
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
		st.LinaCD = 5.0
	case "enemy_10231_agpack":
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
	case "enemy_10223_agtrac":
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
	case "enemy_10227_agbomb", "enemy_1596_agbmal":
		st.BombTimer = 5.0
	case "enemy_10228_agball":
		st.BallBuffed = true
	case "enemy_1595_agbmes":
		st.IsBoss = true
		st.BossPhase = 1
		st.initPilot(e)
	case "enemy_1597_agbbms":
		setBossImmunity(e, true)
		e.spec.Unblockable = true
		e.spec.SkillAtkNoNormal = true
		e.spec.NotCountInTotal = true
		e.spec.LifeCost = 0
	}
	setEnemyActState(e, act53ID, st)
}

func (act53BattleHook) EnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	if e == nil || e.sim == nil {
		return 0, 0, 0, 0
	}
	cs, ok := getCtxActState[act53CtxState](e.sim, act53ID)
	if !ok || !cs.Enabled {
		return 0, 0, 0, 0
	}
	st, has := getEnemyActState[act53EnemyState](e, act53ID)
	if has {
		switch st.BaseKind {
		case "enemy_10221_agporc":
			if !st.MaskBroken {
				if st.IsVar2 {
					defD += 600
				} else {
					defD += 500
				}
			}
		case "enemy_10228_agball":
			if st.BallBuffed {
				defD += 1200
				resD += 40
			}
		case "enemy_10229_agactr":
			weightD += cs.ActrWeightAdd
		case "enemy_1595_agbmes":
			if st.CarryStacks > 0 {
				defD += float64(st.CarryStacks) * st.stackDef
				resD += float64(st.CarryStacks) * st.stackRes
			}
		}
	}
	// 厨师 agactr 2.5 格地面光环
	if !e.spec.IsFlying && !e.friendlyNeutral && e.sim.enemies != nil {
		for _, other := range *e.sim.enemies {
			if other == nil || !other.alive() || other.leaked || other.offMap {
				continue
			}
			ost, ohas := getEnemyActState[act53EnemyState](other, act53ID)
			if !ohas || ost.BaseKind != "enemy_10229_agactr" {
				continue
			}
			dx, dy := other.position[0]-e.position[0], other.position[1]-e.position[1]
			if dx*dx+dy*dy <= 2.5*2.5+1e-9 {
				if ost.IsVar2 {
					resD += 25
				} else {
					resD += 20
				}
				defD += cs.ActrDefAuraAdd
			}
		}
	}
	return atkD, defD, resD, weightD
}

func (act53BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act53EnemyState](e, act53ID)
	if !ok {
		return 1.0
	}
	if st.BallStunRem > 0 || st.BossReborn || st.IsBoss && (st.mode == pilotRecovery || st.mode == pilotParalysis || st.swallow > 0) {
		return 0.0
	}
	if st.BaseKind == "enemy_10228_agball" && st.BallBuffed {
		return 2.0
	}
	return 1.0
}

func (act53BattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[act53CtxState](o.sim, act53ID)
	if !ok || !cs.Enabled {
		return 0
	}
	if b, has := cs.OpAspdBuff[o]; has {
		if o.sim.time == nil || *o.sim.time < b.Until {
			return b.Delta
		}
	}
	return 0
}

func (act53BattleHook) OnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64) {
	if kind != "levitate" && kind != "unbalanced" {
		return
	}
	st, ok := getEnemyActState[act53EnemyState](e, act53ID)
	if !ok {
		return
	}
	switch st.BaseKind {
	case "enemy_10221_agporc":
		st.MaskBroken = true
	case "enemy_10228_agball":
		st.BallBuffed = false
		st.BallStunRem = 6.0
		// 对 r=1.75 内所有其他敌方单位造成 1000 真实伤害并砸碎孩童面具
		if ctx != nil && ctx.enemies != nil {
			for _, other := range *ctx.enemies {
				if other == nil || other == e || !other.alive() || other.leaked || other.offMap || other.friendlyNeutral {
					continue
				}
				dx, dy := other.position[0]-e.position[0], other.position[1]-e.position[1]
				if dx*dx+dy*dy <= 1.75*1.75+1e-9 {
					ctx.DamageEnemyTrue(other, 1000, t)
					if ost, has := getEnemyActState[act53EnemyState](other, act53ID); has && ost.BaseKind == "enemy_10221_agporc" {
						ost.MaskBroken = true
					}
				}
			}
		}
	}
}

func (act53BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act53EnemyState](e, act53ID)
	if !ok {
		return amount
	}
	if st.BossReborn {
		return 0
	}
	switch st.BaseKind {
	case "enemy_10231_agpack":
		// 浮空信件取消所有 HP 伤害，累计受击达标后传送至攻击者格
		if src != nil && e.sim != nil {
			cs, has := getCtxActState[act53CtxState](e.sim, act53ID)
			if has {
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				sc := [2]int{int(math.RoundToEven(src.cell[0])), int(math.RoundToEven(src.cell[1]))}
				if ec != sc {
					st.PackHits++
					if st.PackHits >= cs.PackDamageCnt {
						st.PackHits = 0
						e.position = src.cell
						if e.sim.time != nil {
							e.invincibleUntil = math.Max(e.invincibleUntil, *e.sim.time+1.0)
						}
					}
				}
			}
		}
		return 0
	case "enemy_1595_agbmes":
		if st.mode == pilotRecovery {
			return 0
		}
		if st.mode == pilotHover && amount >= e.hp {
			if st.BossPhase == 2 {
				return math.Max(0, e.hp-1)
			}
			if st.landing <= 0 {
				st.landing = 1
				setBossImmunity(e, true)
				return 0
			}
		}
		if st.BossPhase == 1 && amount >= e.hp {
			st.BossPhase = 2
			st.BossReborn = true
			e.spec.IsFlying = false
			st.landing = 0
			st.RebornRem = st.rebirth
			st.stopPull(e)
			e.spec.SkillAtkNoNormal = true
			e.spec.Unblockable = true
			e.hp = 1
			setBossImmunity(e, true)
			releaseEnemyBlock(e)
			return 0
		}
	}
	return amount
}

func (act53BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act53CtxState](ctx, act53ID)
	if !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	cs.tickBombs(ctx, t)
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act53EnemyState](e, act53ID)
		if !has {
			continue
		}
		if st.BallStunRem > 0 {
			st.BallStunRem = math.Max(0, st.BallStunRem-dt)
		}
		if st.IsBoss {
			st.tickPilot(ctx, cs, e, dt, t)
			continue
		}
		if st.BaseKind == "enemy_1597_agbbms" && e.legIndex < len(e.spec.Legs) && e.spec.Legs[e.legIndex].Kind == "walk" {
			st.PlaneTimer -= dt
			if st.PlaneTimer <= 1e-9 {
				st.PlaneTimer += 0.1
				cs.Bombs = append(cs.Bombs, pilotBomb{e.position, t + 0.8, e.atk()})
			}
		}
		// 惊喜信件 5s 倒计时爆炸
		if st.BaseKind == "enemy_10227_agbomb" || st.BaseKind == "enemy_1596_agbmal" {
			st.BombTimer -= dt
			if st.BombTimer <= 0 {
				if ctx.ops != nil {
					for _, u := range *ctx.ops {
						if u == nil || !u.alive() {
							continue
						}
						dx, dy := u.cell[0]-e.position[0], u.cell[1]-e.position[1]
						if dx*dx+dy*dy <= 1.3*1.3+1e-9 {
							dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, u.defense(), u.res(), u.dodgeVs("PHYSICAL"))
							u.takeWithMeta(dmg, "PHYSICAL", nil, 0)
							u.applyStun(5.0)
						}
					}
				}
				e.hp = 0
			}
		}
		// 中立友好信使安洁莉娜：周期为友方加攻速/回 SP，并对射程 2.5 内敌人施加 2s 浮空 + 停顿
		if st.BaseKind == "enemy_10232_aglina" {
			st.LinaCD -= dt
			if st.LinaCD <= 0 {
				st.LinaCD = 5.0
				// 友方增益
				if ctx.ops != nil {
					cnt := 0
					maxOps := 2 + cs.LinaLevel
					for _, u := range *ctx.ops {
						if u == nil || !u.alive() {
							continue
						}
						cs.OpAspdBuff[u] = struct {
							Until float64
							Delta float64
						}{Until: t + 10.0, Delta: float64(20 + 20*cs.LinaLevel)}
						if u.spec.Skill != nil {
							u.sp = math.Min(u.spec.Skill.SPCost*float64(max(1, u.spec.Skill.MaxCharge)), u.sp+float64(2+2*cs.LinaLevel))
						}
						cnt++
						if cnt >= maxOps {
							break
						}
					}
				}
				// 敌方浮空 + 停顿
				hit := 0
				maxEn := 2 + cs.LinaLevel
				for _, target := range *ctx.enemies {
					if target == nil || target == e || !target.alive() || target.leaked || target.offMap || target.friendlyNeutral {
						continue
					}
					tst, thas := getEnemyActState[act53EnemyState](target, act53ID)
					if thas && tst.BaseKind == "enemy_10231_agpack" {
						continue
					}
					dx, dy := target.position[0]-e.position[0], target.position[1]-e.position[1]
					if dx*dx+dy*dy <= 2.5*2.5+1e-9 {
						target.applyLevitate(2.0)
						target.sluggishTimer = math.Max(target.sluggishTimer, float64(4+cs.LinaLevel))
						hit++
						if hit >= maxEn {
							break
						}
					}
				}
			}
		}
	}
}

type pilotMode uint8

const (
	pilotGround pilotMode = iota
	pilotHover
	pilotParalysis
	pilotRecovery
)

type pilotBomb struct {
	pos     [2]float64
	at, atk float64
}
type pilotState struct {
	mode                                          pilotMode
	rebirth, ratio, stackDef, stackRes            float64
	flight, blocked, landing, paralysis, recovery float64
	flyTimer, swallowTimer, bombardTimer          float64
	swallow, check, bombTimer                     float64
	dropHits                                      int
	nums                                          map[string]float64
	skills                                        map[string]act56SkillSpec
}

func (st *act53EnemyState) initPilot(e *enemy) {
	nums, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
	skills := parseAct56SkillsFromRaw(e.spec.RawSources)
	for k, v := range map[string][2]float64{"T0Fly": {40, 30}, "T1Fly": {40, 20}, "T0Swallow": {60, 40}, "T1Swallow": {0, 99999}, "T1Bombard": {20, 15}} {
		if _, ok := skills[k]; !ok {
			skills[k] = act56SkillSpec{InitCooldown: v[0], Cooldown: v[1]}
		}
	}
	st.pilotState = &pilotState{
		nums:         nums,
		skills:       skills,
		rebirth:      bossNum(nums, "Reborn.duration", 1.87),
		ratio:        bossNum(nums, "Reborn.hp_ratio", 0.01),
		stackDef:     bossNum(nums, "AgpackCarry.def", 100),
		stackRes:     bossNum(nums, "AgpackCarry.magic_resistance", 3),
		flyTimer:     skills["T0Fly"].InitCooldown,
		swallowTimer: skills["T0Swallow"].InitCooldown}
	st.CarryStacks = int(nums["AgpackCarry.init_agpack_num"])
}
func (cs *act53CtxState) tickBombs(ctx *simCtx, t float64) {
	remaining := cs.Bombs[:0]
	for _, b := range cs.Bombs {
		if b.at > t+1e-9 {
			remaining = append(remaining, b)
			continue
		}
		if ctx.ops == nil {
			continue
		}
		for _, op := range *ctx.ops {
			if op != nil && op.alive() && math.Hypot(op.cell[0]-b.pos[0], op.cell[1]-b.pos[1]) <= 0.45 {
				op.takeWithMeta(resolveDamage(b.atk, "PHYSICAL", 1, op.defense(), op.res(), op.dodgeVs("PHYSICAL")), "PHYSICAL", nil, 0)
			}
		}
	}
	cs.Bombs = remaining
}

func (st *act53EnemyState) bombard(ctx *simCtx, cs *act53CtxState, e *enemy, n int) {
	planes := e.spec.BossBranches["enemy_1597_agbbms"]
	if ctx.ops == nil || len(planes) == 0 || cs.Width < 2 {
		return
	}
	now := 0.0
	if ctx.time != nil {
		now = *ctx.time
	}
	for _, op := range chapterTargets(e, *ctx.ops, math.Inf(1), now) {
		if n <= 0 {
			break
		}
		n--
		start, end := [2]float64{0, op.cell[1]}, [2]float64{float64(cs.Width - 1), op.cell[1]}
		plane := planes[0]
		plane.Legs = []LegSpec{{Kind: "wait", Seconds: 5}, {Kind: "walk", Points: [][2]float64{start, end}, Length: end[0]}}
		ctx.spawnBossUnit(plane, start)
	}
}

func (st *act53EnemyState) stopPull(e *enemy) {
	if st.swallow <= 0 {
		return
	}
	st.swallow = 0
	for _, letter := range *e.sim.enemies {
		if ls, ok := getEnemyActState[act53EnemyState](letter, act53ID); ok && ls.Pulled {
			ls.Pulled = false
			if letter.alive() {
				setRoute(letter, [][2]float64{letter.position})
			}
		}
	}
}

func (st *act53EnemyState) pull(e *enemy, dt float64) {
	st.check -= dt
	if st.check <= 1e-9 {
		st.check = 0.3
		for _, letter := range *e.sim.enemies {
			ls, ok := getEnemyActState[act53EnemyState](letter, act53ID)
			if !ok || !letter.alive() || letter.offMap || letter.leaked {
				continue
			}
			switch ls.BaseKind {
			case "enemy_10231_agpack", "enemy_10227_agbomb", "enemy_1596_agbmal":
			default:
				continue
			}
			if bossCell(letter.position) == bossCell(e.position) {
				if ls.BaseKind == "enemy_10231_agpack" {
					st.CarryStacks++
				}
				letter.hp = 0
				releaseEnemyBlock(letter)
			} else if !ls.Pulled {
				ls.Pulled = true
				setRoute(letter, [][2]float64{letter.position, e.position})
				// Hold at the destination until the next 0.3 s consumption check.
				letter.spec.Legs = append(letter.spec.Legs, LegSpec{Kind: "static"})
			}
		}
	}
	if st.swallow <= dt+1e-9 {
		st.stopPull(e)
		e.spec.SkillAtkNoNormal = false
	} else {
		st.swallow -= dt
	}
}

func (st *act53EnemyState) tickPilot(ctx *simCtx, cs *act53CtxState, e *enemy, dt, t float64) {
	if st.BossReborn {
		st.RebornRem -= dt
		if st.RebornRem <= 1e-9 {
			st.BossReborn = false
			st.mode = pilotRecovery
			st.recovery = 0
			e.hp = math.Max(1, e.spec.HP*st.ratio)
			ctx.releaseBossWave(t)
			ctx.summonBranch(e, "agbmes_branch", t)
			st.bombard(ctx, cs, e, 3)
			st.bombardTimer = st.skills["T1Bombard"].InitCooldown
			st.flyTimer = st.skills["T1Fly"].InitCooldown
			st.swallowTimer = st.skills["T1Swallow"].InitCooldown
		}
		return
	}
	prefix, hover, down := "T0", "T0M1", "T0M2"
	if st.BossPhase == 2 {
		prefix, hover, down = "T1", "T1M5", "T1M6"
		st.bombardTimer -= dt
		if st.bombardTimer <= 1e-9 && (st.mode == pilotGround || st.mode == pilotRecovery) {
			sk := st.skills["T1Bombard"]
			st.bombard(ctx, cs, e, int(bossNum(sk.Nums, "max_target", 1)))
			st.bombardTimer = sk.Cooldown
		}
	}
	switch st.mode {
	case pilotRecovery:
		duration := bossNum(st.nums, "M3Passive.m3_revive_duration", 10)
		st.recovery += dt
		e.hp = math.Min(e.spec.HP, e.spec.HP*(st.ratio+math.Min(duration, st.recovery)*bossNum(st.nums, "M3Passive.hp_recovery_per_sec_by_max_hp_ratio", 0.1)))
		if st.recovery >= duration+0.7-1e-9 {
			st.mode = pilotGround
			setBossImmunity(e, false)
			e.spec.Unblockable = false
			e.spec.SkillAtkNoNormal = false
		}
	case pilotGround:
		st.flyTimer -= dt
		st.swallowTimer -= dt
		if st.swallow > 0 {
			st.pull(e, dt)
			return
		}
		if st.flyTimer <= 1e-9 {
			st.mode = pilotHover
			st.flight = bossNum(st.nums, hover+"Land.fly_duration", 30)
			st.blocked = 0
			st.bombTimer = bossNum(st.nums, hover+"Bomb.interval", 2)
			st.flyTimer = st.skills[prefix+"Fly"].Cooldown
			releaseEnemyBlock(e)
			e.spec.IsFlying = true
			e.spec.Unblockable = true
			e.spec.SkillAtkNoNormal = true
		} else if st.swallowTimer <= 1e-9 {
			sk := st.skills[prefix+"Swallow"]
			st.swallowTimer = sk.Cooldown
			st.swallow = bossNum(sk.Nums, "anim_duration", 10)
			st.check = 0
			e.spec.SkillAtkNoNormal = true
			st.pull(e, dt)
		}
	case pilotHover:
		if st.landing > 0 {
			st.landing -= dt
			if st.landing <= 1e-9 {
				st.landing = 0
				st.mode = pilotParalysis
				st.dropHits = 0
				st.paralysis = bossNum(st.nums, down+"Recover.paralysis_duration", 8) + 0.7
				setBossImmunity(e, false)
				e.spec.IsFlying = false
				e.spec.Unblockable = false
				releaseEnemyBlock(e)
			}
			return
		}
		st.flight -= dt
		st.bombTimer -= dt
		if st.bombTimer <= 1e-9 {
			st.bombTimer += bossNum(st.nums, hover+"Bomb.interval", 2)
			cs.Bombs = append(cs.Bombs, pilotBomb{e.position, t + 1, e.atk() * bossNum(st.nums, hover+"Bomb.atk_scale", 1)})
		}
		if e.blockedBy != nil {
			st.blocked += dt
		} else {
			st.blocked = 0
		}
		if st.flight <= 1e-9 || st.blocked >= bossNum(st.nums, hover+"Land.block_duration", 15) {
			st.landing = 1
		}
	case pilotParalysis:
		st.paralysis -= dt
		if st.paralysis <= 1e-9 {
			st.mode = pilotGround
			e.spec.SkillAtkNoNormal = false
		}
	}
}

// The typed hook observes only damage that survived all mitigation.
func (act53BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	return amount
}

func (act53BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	st, ok := getEnemyActState[act53EnemyState](e, act53ID)
	if !ok || !st.IsBoss || st.mode != pilotParalysis || dealt <= 0 || src == nil {
		return
	}
	st.dropHits++
	key := "T0M2DropAgpack.each_attack_cnt"
	if st.BossPhase == 2 {
		key = "T1M6DropAgpack.each_attack_cnt"
	}
	if st.dropHits < int(bossNum(st.nums, key, 5)) {
		return
	}
	st.dropHits = 0
	if st.CarryStacks <= 0 {
		return
	}
	st.CarryStacks--
	rng := src.ensureProbRNG()
	cell := bossCell(e.position)
	pos := [2]float64{float64(cell[0]) + 2*rng.float() - 1, float64(cell[1]) + 2*rng.float() - 1}
	sp := SpawnSpec{EnemyID: "enemy_10231_agpack", HP: 1000, MoveSpeed: 0.8, IsFlying: true, NotCountInTotal: true}
	if templates := e.spec.BossBranches["agbmes_branch"]; len(templates) > 0 {
		sp = templates[0]
		sp.Legs = nil
	}
	child := e.sim.spawnBossUnit(sp, pos)
	child.invincibleUntil = t + 1
}
