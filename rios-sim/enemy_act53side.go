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
	Enabled         bool     `json:"enabled"`
	MailboxCell     *[2]int  `json:"mailbox_cell,omitempty"`
	MailboxMaxSP    int      `json:"mailbox_max_sp,omitempty"`
	MailboxLevel    int      `json:"mailbox_level,omitempty"`
	RabbitInCells   [][2]int `json:"rabbit_in_cells,omitempty"`
	RabbitOutCells  [][2]int `json:"rabbit_out_cells,omitempty"`
	ActrDefAuraAdd  float64  `json:"actr_def_aura_add,omitempty"`
	ActrWeightAdd   float64  `json:"actr_weight_add,omitempty"`
	PackDamageCnt   int      `json:"pack_damage_cnt,omitempty"`
	BossLevel       int      `json:"boss_level,omitempty"`
}

func buildAct53MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct53 := strings.HasPrefix(strings.ToLower(st.Code), "to-") || strings.Contains(strings.ToLower(st.LevelID), "act53side")
	if !isAct53 {
		return nil
	}
	cfg := act53MechConfig{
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
		var pre struct {
			TokenInsts []struct {
				Position struct {
					Row int `json:"row"`
					Col int `json:"col"`
				} `json:"position"`
				Inst struct {
					CharacterKey string `json:"characterKey"`
					Level        int    `json:"level"`
				} `json:"inst"`
			} `json:"tokenInsts"`
		}
		if json.Unmarshal(raw["predefines"], &pre) == nil {
			for _, tk := range pre.TokenInsts {
				if tk.Inst.CharacterKey == "trap_334_agmbox" {
					c := [2]int{tk.Position.Col, tk.Position.Row}
					cfg.MailboxCell = &c
					if tk.Inst.Level > 0 {
						cfg.MailboxLevel = tk.Inst.Level
					}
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
	setCtxActState(ctx, act53ID, &act53CtxState{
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
				defD += float64(st.CarryStacks) * 100
				resD += float64(st.CarryStacks) * 3.0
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
	if st.BallStunRem > 0 || st.BossReborn {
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
		if st.BossPhase == 1 && amount >= e.hp {
			st.BossPhase = 2
			st.BossReborn = true
			st.RebornRem = 10.7
			e.hp = 1
			e.invincible = true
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
		if st.BossReborn {
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.BossReborn = false
				e.invincible = false
				e.hp = e.spec.HP
			}
			continue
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
