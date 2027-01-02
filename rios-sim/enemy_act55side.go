package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"rios-sim/mech"
)

// enemy_act55side.go 实现 SideStory「时间啊，向前！」(act55side / TL) 全部 30 个敌人与双首领机制。

const (
	act55EnemyDsjxb  = "enemy_10253_dsjxb"
	act55EnemyDsjarc = "enemy_10254_dsjarc"
	act55EnemyDsjmgc = "enemy_10255_dsjmgc"
	act55EnemyDsjsld = "enemy_10256_dsjsld"
	act55EnemyDsjtsz = "enemy_10257_dsjtsz"
	act55EnemyDsjccs = "enemy_10258_dsjccs"
	act55EnemyDsjpgg = "enemy_10259_dsjpgg"
	act55EnemyDsjzds = "enemy_10260_dsjzds"
	act55EnemyDsjcmd = "enemy_10261_dsjcmd"
	act55EnemyDsjred = "enemy_10262_dsjred"
	act55EnemyDsjblk = "enemy_10263_dsjblk"
	act55EnemyBlksnk = "enemy_1602_blksnk"
	act55EnemyHlystp = "enemy_1603_hlystp"
	act55EnemyEmppnt = "enemy_1112_emppnt"
	act55EnemyUpeopl = "enemy_3001_upeopl"
)

type act55Fireball struct {
	Pos           [2]float64
	DirX          float64 // -1 or +1
	Delay         float64 // 1.0s before moving
	Speed         float64 // 2.0 cells/s
	Radius        float64 // 0.2
	Damage        float64
	EdgeDamage    float64
	HasEdgeDamage bool
	SpawnCol      int
}

type act55EmpStrike struct {
	Pos       [2]float64
	Delay     float64 // 3.0s
	Radius    float64 // 1.2
	CachedATK float64
}

type act55BattleState struct {
	fireballs  []*act55Fireball
	empStrikes []*act55EmpStrike
}

type act55SkillSpec struct {
	PrefabKey    string
	Cooldown     float64
	InitCooldown float64
	SPCost       float64
	Nums         map[string]float64
	Strs         map[string]string
}

type act55EnemyState struct {
	kind                string
	elite               bool
	isBoss              bool
	isPhase2            bool
	isReinforc          bool // _1 suffix (e.g. blksnk2_1, hlystp2_1)
	deathFired          bool
	civilianFatalSource string

	// dsjxb 【驱使】
	drivenTimer float64

	// dsjarc 每 0.2s 检测是否在 Mode 0 <战壕>
	arcCheckTimer float64
	arcInTrench   bool

	// dsjmgc MultiAttack (0/2 SP)
	mgcMultiSP int

	// dsjsld 【拆除】
	sldPrevCell        [2]int
	sldHasPrevCell     bool
	sldDismantleCell   [2]int
	sldDismantleActive bool
	sldDismantleTimer  float64

	// dsjtsz ThrowSoil
	tszHasSkill  bool
	tszTimer     float64
	tszInitCD    float64
	tszCD        float64
	tszAtkScale  float64
	tszStun      float64
	tszRadius    float64
	tszTokenKey  string
	tszUsedFirst bool

	// dsjccs 胡蜂冲锋 & CheckStun
	waspRushing       bool
	waspRushHit       bool
	waspDisabled      bool
	waspRushHasTarget bool
	waspRushTarget    [2]float64

	// dsjpgg 近地悬浮 -> 步行
	pggHovering bool
	pggGrounded bool

	// dsjzds 钻地 / 出地
	zdsBurrowed   bool
	zdsCheckTimer float64
	zdsInCD       float64

	// dsjcmd 蜘蛛召唤与【驱使】
	cmdHasSkill     bool
	cmdTimer        float64
	cmdInitCD       float64
	cmdCD           float64
	cmdUsedFirst    bool
	cmdChanneling   bool
	cmdChannelTimer float64
	cmdSummoned     bool
	cmdPulseTimer   float64
	cmdLoopDur      float64
	cmdBuffDur      float64
	cmdEnemyKey     string
	cmdCnt          int

	// 首领 (blksnk / blksnk2 / blksnk2_1 / hlystp / hlystp2 / hlystp2_1)
	bossSkillTimer     float64
	bossSkillInitCD    float64
	bossSkillCD        float64
	bossSkillUsedFirst bool
	bossAtkScale       float64
	bossHPRatio        float64
	bossEdgeDamage     float64
	bossSummonCnt      int
	bossZoneCnt        int
	bossRangeRadius    float64
	hasSkillHp75       bool
	hasSkillHp50       bool
	hasSkillHp25       bool
	hasSkillHp0        bool
	firedHp75          bool
	firedHp50          bool
	firedHp25          bool
	firedHp0           bool
	thresholdCD        float64
	blksnkP1Dying      bool
	blksnkP1Delay      float64
	enraged            bool
	enrageAuraTimer    float64
	skill3Radius       float64
	skill3ZoneCnt      int
	kingdomSourceID    string
}

func act55BaseKind(enemyID string) (base string, elite bool, isPhase2 bool, isReinforc bool) {
	switch enemyID {
	case "enemy_1602_blksnk":
		return act55EnemyBlksnk, false, false, false
	case "enemy_1602_blksnk2":
		return act55EnemyBlksnk, false, true, false
	case "enemy_1602_blksnk2_1":
		return act55EnemyBlksnk, true, true, true
	case "enemy_1603_hlystp":
		return act55EnemyHlystp, false, false, false
	case "enemy_1603_hlystp2":
		return act55EnemyHlystp, false, true, false
	case "enemy_1603_hlystp2_1":
		return act55EnemyHlystp, true, true, true
	case "enemy_1112_emppnt_2":
		return act55EnemyEmppnt, true, false, false
	case "enemy_3001_upeopl":
		return act55EnemyUpeopl, false, false, false
	}
	if strings.HasSuffix(enemyID, "_2") {
		return strings.TrimSuffix(enemyID, "_2"), true, false, false
	}
	return enemyID, false, false, false
}

func isAct55EnemyID(enemyID string) bool {
	base, _, _, _ := act55BaseKind(enemyID)
	switch base {
	case act55EnemyDsjxb, act55EnemyDsjarc, act55EnemyDsjmgc, act55EnemyDsjsld,
		act55EnemyDsjtsz, act55EnemyDsjccs, act55EnemyDsjpgg, act55EnemyDsjzds,
		act55EnemyDsjcmd, act55EnemyDsjred, act55EnemyDsjblk,
		act55EnemyBlksnk, act55EnemyHlystp, act55EnemyEmppnt, act55EnemyUpeopl:
		return true
	}
	return false
}

func isAct55BossID(enemyID string) bool {
	base, _, _, _ := act55BaseKind(enemyID)
	return base == act55EnemyBlksnk || base == act55EnemyHlystp
}

func parseAct55SkillsFromRaw(rawSources []EnemyRawSource) map[string]act55SkillSpec {
	out := map[string]act55SkillSpec{}
	for _, src := range rawSources {
		if len(src.Raw) == 0 {
			continue
		}
		var payload struct {
			Skills []struct {
				PrefabKey    string  `json:"prefabKey"`
				Cooldown     float64 `json:"cooldown"`
				InitCooldown float64 `json:"initCooldown"`
				SPCost       float64 `json:"spCost"`
				Blackboard   []struct {
					Key      string  `json:"key"`
					Value    float64 `json:"value"`
					ValueStr *string `json:"valueStr"`
				} `json:"blackboard"`
			} `json:"skills"`
		}
		if err := json.Unmarshal(src.Raw, &payload); err != nil || len(payload.Skills) == 0 {
			continue
		}
		// Each layer's non-empty skills replaces previous layer (matches enemy.go WithOverwrite)
		clear(out)
		for _, sk := range payload.Skills {
			if sk.PrefabKey == "" {
				continue
			}
			parsed := act55SkillSpec{
				PrefabKey:    sk.PrefabKey,
				Cooldown:     sk.Cooldown,
				InitCooldown: sk.InitCooldown,
				SPCost:       sk.SPCost,
				Nums:         map[string]float64{},
				Strs:         map[string]string{},
			}
			for _, bb := range sk.Blackboard {
				if bb.Key == "" {
					continue
				}
				parsed.Nums[bb.Key] = bb.Value
				if bb.ValueStr != nil && strings.TrimSpace(*bb.ValueStr) != "" {
					parsed.Strs[bb.Key] = strings.TrimSpace(*bb.ValueStr)
				}
			}
			out[sk.PrefabKey] = parsed
		}
	}
	return out
}

func ensureAct55Immunities(e *enemy, base string, elite bool) {
	if e.spec.Immunities == nil {
		e.spec.Immunities = map[string]bool{}
	}
	setImm := func(keys ...string) {
		for _, k := range keys {
			if _, exists := e.spec.Immunities[k]; !exists {
				e.spec.Immunities[k] = true
			}
		}
	}
	switch base {
	case act55EnemyDsjmgc:
		setImm("silenceImmune")
	case act55EnemyDsjsld:
		setImm("levitateImmune")
	case act55EnemyDsjtsz:
		setImm("silenceImmune", "levitateImmune")
	case act55EnemyDsjccs:
		setImm("silenceImmune", "sleepImmune", "disarmedCombatImmune", "fearedImmune", "attractImmune")
	case act55EnemyDsjpgg:
		setImm("silenceImmune", "sleepImmune", "frozenImmune", "levitateImmune")
		if elite {
			setImm("groundBoundImmune")
		}
	case act55EnemyDsjzds:
		setImm("levitateImmune")
	case act55EnemyUpeopl:
		setImm("sleepImmune")
	case act55EnemyBlksnk, act55EnemyHlystp:
		setImm("stunImmune", "silenceImmune", "sleepImmune", "frozenImmune",
			"levitateImmune", "fearedImmune", "palsyImmune", "attractImmune")
		e.palsy.immune = true
	}
}

func initAct55Enemy(e *enemy) {
	if e == nil || !isAct55EnemyID(e.spec.EnemyID) {
		return
	}
	base, elite, isPhase2, isReinforc := act55BaseKind(e.spec.EnemyID)
	ensureAct55Immunities(e, base, elite)
	skills := parseAct55SkillsFromRaw(e.spec.RawSources)

	st := &act55EnemyState{
		kind:       base,
		elite:      elite,
		isBoss:     base == act55EnemyBlksnk || base == act55EnemyHlystp,
		isPhase2:   isPhase2,
		isReinforc: isReinforc,
	}

	switch base {
	case act55EnemyDsjarc:
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "physical"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 5.0
		}
	case act55EnemyDsjmgc:
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "magic"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.0
		}
	case act55EnemyDsjsld:
		e.spec.ApplyWay = "MELEE"
		e.spec.DamageType = "magic"
	case act55EnemyDsjtsz:
		e.spec.ApplyWay = "MELEE"
		e.spec.DamageType = "physical"
		st.tszHasSkill = true
		st.tszInitCD = 3.0
		st.tszCD = 10.0
		st.tszAtkScale = 2.0
		st.tszStun = 5.0
		st.tszRadius = 2.0
		st.tszTokenKey = mech.TrapFlipboardH
		if sk, ok := skills["ThrowSoil"]; ok {
			st.tszInitCD = sk.InitCooldown
			st.tszCD = sk.Cooldown
			if v, ok := sk.Nums["atk_scale"]; ok && v > 0 {
				st.tszAtkScale = v
			}
			if v, ok := sk.Nums["stun"]; ok && v > 0 {
				st.tszStun = v
			}
			if v, ok := sk.Nums["range_radius"]; ok && v > 0 {
				st.tszRadius = v
			}
			if tk, ok := sk.Strs["token_key"]; ok && tk != "" {
				st.tszTokenKey = tk
			}
		}
	case act55EnemyDsjccs:
		e.spec.ApplyWay = "MELEE"
		e.spec.DamageType = "physical"
	case act55EnemyDsjpgg:
		e.spec.IsFlying = true
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "magic"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.5
		}
		st.pggHovering = true
	case act55EnemyDsjzds:
		e.spec.ApplyWay = "MELEE"
		e.spec.DamageType = "physical"
		st.zdsBurrowed = true
		e.spec.Unblockable = true
		e.targetFree |= tfHidden
	case act55EnemyDsjcmd:
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "physical"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.5
		}
		st.cmdHasSkill = true
		st.cmdInitCD = 5.0
		st.cmdCD = 999.0
		st.cmdLoopDur = 2.1
		st.cmdBuffDur = 30.0
		st.cmdCnt = 2
		st.cmdEnemyKey = act55EnemyDsjxb
		if elite {
			st.cmdEnemyKey = act55EnemyDsjxb + "_2"
		}
		if sk, ok := skills["Summon"]; ok {
			st.cmdInitCD = sk.InitCooldown
			st.cmdCD = sk.Cooldown
			if v, ok := sk.Nums["loop_duration"]; ok && v > 0 {
				st.cmdLoopDur = v
			}
			if v, ok := sk.Nums["buff_duration"]; ok && v > 0 {
				st.cmdBuffDur = v
			}
			if v, ok := sk.Nums["cnt"]; ok {
				st.cmdCnt = int(v)
			}
			if ek, ok := sk.Strs["enemy_key"]; ok && ek != "" {
				st.cmdEnemyKey = ek
			}
		}
	case act55EnemyDsjred, act55EnemyDsjblk:
		e.spec.IsFlying = true
		e.spec.SkillAtkNoNormal = true
	case act55EnemyEmppnt:
		e.spec.IsFlying = true
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "physical"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.0
		}
	case act55EnemyUpeopl:
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
		e.spec.SkillAtkNoNormal = true
	case act55EnemyBlksnk:
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "physical"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.0
		}
		if !isPhase2 {
			st.bossSkillInitCD = 15.0
			st.bossSkillCD = 35.0
			st.bossAtkScale = 1.2
			st.bossHPRatio = 0.5
			st.bossEdgeDamage = 1000.0
			st.bossRangeRadius = 1.5
			st.hasSkillHp0 = true
			if sk, ok := skills["IgniteHand"]; ok {
				st.bossSkillInitCD = sk.InitCooldown
				st.bossSkillCD = sk.Cooldown
				if v, ok := sk.Nums["atk_scale"]; ok && v > 0 {
					st.bossAtkScale = v
				}
				if v, ok := sk.Nums["hp_ratio"]; ok && v > 0 {
					st.bossHPRatio = v
				}
				if v, ok := sk.Nums["edge_damage"]; ok && v > 0 {
					st.bossEdgeDamage = v
				}
			}
		} else {
			st.bossSkillInitCD = 15.0
			st.bossSkillCD = 30.0
			st.bossAtkScale = 1.2
			st.bossHPRatio = 0.5
			st.bossEdgeDamage = 750.0
			st.bossSummonCnt = 5
			st.bossRangeRadius = 1.5
			st.skill3Radius = 2.5
			if sk, ok := skills["blkhlySharedSkill"]; ok {
				st.bossSkillInitCD = sk.InitCooldown
				st.bossSkillCD = sk.Cooldown
				if v, ok := sk.Nums["atk_scale"]; ok && v > 0 {
					st.bossAtkScale = v
				}
				if v, ok := sk.Nums["hp_ratio"]; ok && v > 0 {
					st.bossHPRatio = v
				}
				if v, ok := sk.Nums["edge_damage"]; ok && v > 0 {
					st.bossEdgeDamage = v
				}
				if v, ok := sk.Nums["cnt"]; ok {
					st.bossSummonCnt = int(v)
				}
			}
			if sk3, ok := skills["Skill3"]; ok {
				if v, ok := sk3.Nums["range_radius"]; ok && v > 0 {
					st.skill3Radius = v
				}
			}
			if _, ok := skills["Skill2Hp75"]; ok {
				st.hasSkillHp75 = true
			}
			if _, ok := skills["Skill2Hp50"]; ok {
				st.hasSkillHp50 = true
			}
			if _, ok := skills["Skill2Hp25"]; ok {
				st.hasSkillHp25 = true
			}
			if _, ok := skills["Skill2OnlyHp50"]; ok || (!st.hasSkillHp75 && !st.hasSkillHp50 && !st.hasSkillHp25) {
				st.hasSkillHp50 = true
			}
		}
	case act55EnemyHlystp:
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "magic"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 12.0
		}
		st.kingdomSourceID = fmt.Sprintf("hlystp_%d", e.index)
		if !isPhase2 {
			st.bossSkillInitCD = 15.0
			st.bossSkillCD = 30.0
			st.bossAtkScale = 1.2
			st.bossRangeRadius = 1.5
			st.bossSummonCnt = 1
			st.bossZoneCnt = 1
			st.hasSkillHp0 = true
			if sk, ok := skills["SummonKingdom"]; ok {
				st.bossSkillInitCD = sk.InitCooldown
				st.bossSkillCD = sk.Cooldown
				if v, ok := sk.Nums["atk_scale"]; ok && v > 0 {
					st.bossAtkScale = v
				}
				if v, ok := sk.Nums["range_radius"]; ok && v > 0 {
					st.bossRangeRadius = v
				}
				if v, ok := sk.Nums["zone_cnt"]; ok && v > 0 {
					st.bossZoneCnt = int(v)
				}
			}
		} else {
			st.bossSkillInitCD = 15.0
			st.bossSkillCD = 30.0
			st.bossAtkScale = 1.2
			st.bossRangeRadius = 1.5
			st.bossSummonCnt = 5
			st.bossZoneCnt = 2
			st.skill3Radius = 2.5
			st.skill3ZoneCnt = 6
			if sk, ok := skills["blkhlySharedSkill"]; ok {
				st.bossSkillInitCD = sk.InitCooldown
				st.bossSkillCD = sk.Cooldown
				if v, ok := sk.Nums["atk_scale"]; ok && v > 0 {
					st.bossAtkScale = v
				}
				if v, ok := sk.Nums["range_radius"]; ok && v > 0 {
					st.bossRangeRadius = v
				}
				if v, ok := sk.Nums["cnt"]; ok {
					st.bossSummonCnt = int(v)
				}
				if v, ok := sk.Nums["zone_cnt"]; ok && v > 0 {
					st.bossZoneCnt = int(v)
				}
			}
			if sk3, ok := skills["Skill3"]; ok {
				if v, ok := sk3.Nums["range_radius"]; ok && v > 0 {
					st.skill3Radius = v
				}
				if v, ok := sk3.Nums["zone_cnt"]; ok && v > 0 {
					st.skill3ZoneCnt = int(v)
				}
			}
			if _, ok := skills["Skill2Hp75"]; ok {
				st.hasSkillHp75 = true
			}
			if _, ok := skills["Skill2Hp50"]; ok {
				st.hasSkillHp50 = true
			}
			if _, ok := skills["Skill2Hp25"]; ok {
				st.hasSkillHp25 = true
			}
			if _, ok := skills["Skill2OnlyHp50"]; ok || (!st.hasSkillHp75 && !st.hasSkillHp50 && !st.hasSkillHp25) {
				st.hasSkillHp50 = true
			}
		}
	}
	e.act55 = st
}

func (e *enemy) isNeutralAlly() bool {
	return e != nil && (e.friendlyNeutral || e.spec.EnemyID == act55EnemyUpeopl)
}

func (e *enemy) act55AtkMul() float64 {
	if e == nil || e.act55 == nil {
		return 1.0
	}
	mul := 1.0
	if e.act55.kind == act55EnemyDsjccs && e.act55.waspDisabled {
		mul *= 0.5
	}
	if e.act55.isBoss && e.act55.enraged {
		mul *= 2.0
	}
	return mul
}

func (e *enemy) act55AspdDelta() float64 {
	delta := 0.0
	if e == nil {
		return 0
	}
	if e.act55 != nil && e.act55.kind == act55EnemyDsjxb && e.act55.drivenTimer > 0 {
		delta += 100.0
	}
	if e.sim != nil && e.sim.mechanisms != nil && (e.act55 == nil || e.act55.kind != act55EnemyHlystp) {
		cx, cy := e.cell()
		if e.sim.mechanisms.Act55IsInKingdom([2]int{cx, cy}) {
			delta -= 70.0
		}
	}
	return delta
}

func (e *enemy) act55MoveSpeedMul() float64 {
	if e == nil || e.act55 == nil {
		return 1.0
	}
	st := e.act55
	if st.kind == act55EnemyDsjxb && st.drivenTimer > 0 {
		return 2.0
	}
	if st.kind == act55EnemyDsjccs && st.waspRushing {
		return 1.2
	}
	return 1.0
}

func (e *enemy) act55ImmuneToTrenchStun() bool {
	return e != nil && e.act55 != nil && e.act55.kind == act55EnemyDsjzds
}

func (e *enemy) act55DamageScaleToTarget(op *operator) float64 {
	if e == nil || e.act55 == nil || op == nil || e.sim == nil || e.sim.mechanisms == nil {
		return 1.0
	}
	if e.act55.kind == act55EnemyDsjmgc {
		opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		if e.sim.mechanisms.Act55IsTrenchMode0(opCell) {
			return 0.5
		}
	}
	return 1.0
}

func act55CanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || e.act55 == nil || op == nil || e.sim == nil || e.sim.mechanisms == nil {
		return true
	}
	if e.act55.kind == act55EnemyDsjarc {
		opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		opInTrench := e.sim.mechanisms.Act55IsTrenchMode0(opCell)
		return e.act55.arcInTrench == opInTrench
	}
	return true
}

func act55HasSummonArmorAlive(enemies []*enemy) bool {
	for _, other := range enemies {
		if other == nil || !other.alive() || other.leaked || other.offMap {
			continue
		}
		if other.spec.EnemyID == act55EnemyDsjred || other.spec.EnemyID == act55EnemyDsjblk {
			return true
		}
	}
	return false
}

// act55FilterDamage handles Boss 70% DR when 殆因/惘核 is present.
func act55FilterDamage(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || e.act55 == nil || amount <= 0 {
		return amount
	}
	st := e.act55
	if isPhysOrArtsDamage(dmgType) && st.isBoss && e.sim != nil && e.sim.enemies != nil && act55HasSummonArmorAlive(*e.sim.enemies) {
		amount *= 0.30
	}
	return amount
}

func act55InterceptLethal(e *enemy, amount float64) float64 {
	st := e.act55
	if st != nil && amount > 0 && st.kind == act55EnemyBlksnk && !st.isPhase2 && st.hasSkillHp0 && !st.firedHp0 {
		if e.hp-amount <= 0 {
			st.firedHp0 = true
			st.blksnkP1Dying = true
			st.blksnkP1Delay = 1.0
			e.invincible = true
			e.blockedBy = nil
			return math.Max(0, e.hp-1.0)
		}
	}
	return amount
}

func (c *simCtx) ensureAct55State() *act55BattleState {
	if c.act55State == nil {
		c.act55State = &act55BattleState{}
	}
	return c.act55State
}

func (c *simCtx) spawnAct55EnemyAt(enemyID string, pos [2]float64, legs []LegSpec, legIdx int) *enemy {
	if c == nil || c.enemies == nil {
		return nil
	}
	base, elite, _, _ := act55BaseKind(enemyID)
	sp := SpawnSpec{
		Name:       enemyID,
		EnemyID:    enemyID,
		DamageType: "physical",
		ApplyWay:   "MELEE",
		LifeCost:   1,
		Legs:       legs,
	}
	switch base {
	case act55EnemyDsjxb:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 5000, 500, 200, 0, 0.9, 3.2, 1
		if elite {
			sp.HP, sp.ATK, sp.DEF = 6800, 600, 300
		}
	case act55EnemyDsjred, act55EnemyDsjblk:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 1, 500, 50, 20, 0.5, 1.0, 1
		sp.IsFlying = true
		sp.AttackRange = 3.0
	default:
		sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 5000, 500, 200, 0, 0.9, 3.2, 1
	}
	idx := c.nextEnemyIndex
	c.nextEnemyIndex++
	ne := newEnemy(sp, idx, pos, c)
	ne.legIndex = legIdx
	initAct55Enemy(ne)
	*c.enemies = append(*c.enemies, ne)
	return ne
}

// act55CustomMove drives dsjxb 【驱使】 chasing nearest alive operator within radius 3.5.
func (e *enemy) act55CustomMove(dt float64) bool {
	if e == nil || e.act55 == nil || e.sim == nil || e.sim.ops == nil {
		return false
	}
	st := e.act55
	if st.kind != act55EnemyDsjxb || st.drivenTimer <= 0 || e.blockedBy != nil {
		return false
	}
	var nearest *operator
	bestDist := 3.5 + 1e-9
	for _, op := range *e.sim.ops {
		if op == nil || !op.alive() || op.dozeTimer > 0 {
			continue
		}
		d := math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1])
		if d <= bestDist {
			bestDist = d
			nearest = op
		}
	}
	if nearest == nil {
		return false
	}
	speed := e.spec.MoveSpeed * e.sim.spec.SpeedScale * e.haste * e.sluggishFactor() * e.act55MoveSpeedMul()
	if speed <= 0 {
		return true
	}
	dx := nearest.cell[0] - e.position[0]
	dy := nearest.cell[1] - e.position[1]
	dist := math.Hypot(dx, dy)
	if dist <= 1e-9 {
		return true
	}
	step := math.Min(dist, speed*dt)
	e.position[0] += (dx / dist) * step
	e.position[1] += (dy / dist) * step
	e.progress += step
	return true
}

func act55EmpPickTarget(e *enemy, ops []*operator, enemies []*enemy) (pos [2]float64, ok bool) {
	if e.blockedBy != nil && e.blockedBy.alive() {
		return e.blockedBy.cell, true
	}
	bestTaunt := math.Inf(-1)
	bestPriority := -1 // 1 = upeopl, 0 = operator
	bestDeploySeq := -1
	for _, other := range enemies {
		if other == nil || !other.alive() || other.leaked || other.offMap || !other.isNeutralAlly() {
			continue
		}
		if math.Hypot(e.position[0]-other.position[0], e.position[1]-other.position[1]) <= e.spec.AttackRange+enemyHitRadius {
			tl := float64(other.spec.TauntLevel)
			if !ok || tl > bestTaunt || (tl == bestTaunt && 1 > bestPriority) {
				pos = other.position
				bestTaunt = tl
				bestPriority = 1
				ok = true
			}
		}
	}
	for _, op := range ops {
		if op == nil || !op.alive() || op.imprisoned() || op.dozeTimer > 0 || (op.hasCamouflage() && camouflageBlocks(selProjectile, false)) {
			continue
		}
		if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= e.spec.AttackRange+operatorHitRadius {
			tl := op.tauntLevel() + op.trenchTauntDelta
			if !ok || tl > bestTaunt || (tl == bestTaunt && bestPriority == 0 && op.deploySeq >= bestDeploySeq) {
				pos = op.cell
				bestTaunt = tl
				bestPriority = 0
				bestDeploySeq = op.deploySeq
				ok = true
			}
		}
	}
	return pos, ok
}

// act55OnEnemyAttack intercepts dsjmgc MultiAttack and emppnt_2 delayed 3s AoE strike.
func act55OnEnemyAttack(e *enemy, primary *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.act55 == nil {
		return false
	}
	st := e.act55
	switch st.kind {
	case act55EnemyDsjmgc:
		if st.mgcMultiSP < 2 {
			st.mgcMultiSP++
			return false
		}
		st.mgcMultiSP = 0
		// MultiAttack: up to 3 targets in range
		var picked []*operator
		if e.blockedBy != nil && e.blockedBy.alive() {
			picked = append(picked, e.blockedBy)
		}
		for i := len(ops) - 1; i >= 0 && len(picked) < 3; i-- {
			op := ops[i]
			if op == nil || !op.alive() || op == e.blockedBy || op.dozeTimer > 0 {
				continue
			}
			if op.hasCamouflage() && camouflageBlocks(selProjectile, false) {
				continue
			}
			if math.Hypot(e.position[0]-op.cell[0], e.position[1]-op.cell[1]) <= e.spec.AttackRange {
				picked = append(picked, op)
			}
		}
		for _, tgt := range picked {
			atk := computeEnemyAttackATK(e, ops) * e.act55DamageScaleToTarget(tgt)
			resolveEnemyAttackHits(e, tgt, ops, enemies, atk, 1, e.spec.DamageType, e.rebornChargeBonus(), t, verdict)
		}
		return true

	case act55EnemyEmppnt:
		if e.sim == nil {
			return false
		}
		// A civilian may be in range even when no operator was selected.
		pos, ok := act55EmpPickTarget(e, ops, enemies)
		if !ok {
			if primary == nil {
				return false
			}
			pos = primary.cell
		}
		bs := e.sim.ensureAct55State()
		bs.empStrikes = append(bs.empStrikes, &act55EmpStrike{
			Pos:       pos,
			Delay:     3.0,
			Radius:    1.2,
			CachedATK: computeEnemyAttackATK(e, ops),
		})
		return true
	}
	return false
}

// act55OnOperatorDeploy handles 【郁结的发抒】 when an operator deploys.
func act55OnOperatorDeploy(op *operator, c *simCtx, t float64) {
	if op == nil || c == nil || !op.act55IgniteDebuff {
		return
	}
	op.act55IgniteDebuff = false

	// Check active blksnk / blksnk2 boss for fireball parameters
	var boss *enemy
	enraged := false
	fbScale := 1.8
	edgeDamage := 1000.0
	hasEdgeDamage := false
	if c.enemies != nil {
		for _, e := range *c.enemies {
			if e != nil && e.alive() && e.act55 != nil && e.act55.kind == act55EnemyBlksnk {
				boss = e
				enraged = e.act55.enraged
				if e.act55.isPhase2 {
					fbScale = e.act55.bossAtkScale
					if enraged {
						fbScale = math.Max(1.8, fbScale)
					}
					edgeDamage = e.act55.bossEdgeDamage
					if enraged {
						edgeDamage = math.Max(1500.0, edgeDamage)
					}
					hasEdgeDamage = true
				} else {
					fbScale = 1.8
					edgeDamage = e.act55.bossEdgeDamage
					if c.mechanisms != nil && !c.mechanisms.Act55HasCameraPlugin() {
						hasEdgeDamage = true
					}
				}
				break
			}
		}
	}

	// 1. Clear 【国度】 within 1.5 radius of deployed cell
	opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	if c.mechanisms != nil {
		c.mechanisms.Act55ClearKingdomsAround(opCell, 1.5)
	}

	// 2. Clear 【郁结的发抒】 from other waiting operators unless enraged
	if !enraged && c.objs != nil {
		for _, other := range *c.objs {
			if other != nil && other != op && !other.alive() {
				other.act55IgniteDebuff = false
			}
		}
	}

	// 3. Deal 50% maxHP precomputed sourceless true damage (non-lethal, no spOnHit)
	dmg := op.maxHP() * 0.5
	if dmg >= op.hp {
		dmg = math.Max(0, op.hp-1.0)
	}
	if dmg > 0 {
		op.take(dmg)
	}

	// 4. Launch left and right fireballs after 1.0s delay
	if boss != nil {
		fbDmg := boss.atk() * fbScale
		bs := c.ensureAct55State()
		for _, dir := range []float64{-1.0, 1.0} {
			bs.fireballs = append(bs.fireballs, &act55Fireball{
				Pos:           [2]float64{op.cell[0], op.cell[1]},
				DirX:          dir,
				Delay:         1.0,
				Speed:         2.0,
				Radius:        0.2,
				Damage:        fbDmg,
				EdgeDamage:    edgeDamage,
				HasEdgeDamage: hasEdgeDamage,
				SpawnCol:      opCell[0],
			})
		}
	}
	if c.verdict != nil {
		c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "act55_ignite_deploy", Who: op.spec.Name})
	}
}

func act55ForceRetreatOperator(op *operator, c *simCtx, t float64, reason string) {
	if op == nil || !op.alive() {
		return
	}
	op.retreat()
	if c != nil && c.verdict != nil {
		c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: reason, Who: op.spec.Name})
	}
}

func (c *simCtx) grantIgniteToWaitingOps() {
	if c == nil || c.objs == nil {
		return
	}
	for _, op := range *c.objs {
		if op == nil || op.alive() || op.isSummon {
			continue
		}
		if c.onField != nil {
			if cur, ok := c.onField[op.spec.CharID]; ok && cur != nil && cur.alive() {
				continue
			}
		}
		op.act55IgniteDebuff = true
	}
}

func (c *simCtx) clearAllWaitingIgnite() {
	if c == nil || c.objs == nil {
		return
	}
	for _, op := range *c.objs {
		if op != nil {
			op.act55IgniteDebuff = false
		}
	}
}

func (c *simCtx) act55PointInFireballBounds(x float64, spawnCol int) bool {
	if c.mechanisms == nil {
		return true
	}
	ranges := c.mechanisms.Act55FireballColRanges()
	if len(ranges) == 0 {
		return true
	}
	// If spawnCol lies inside one of the column ranges, check that range; else check any range.
	for _, r := range ranges {
		if spawnCol >= r[0] && spawnCol <= r[1] {
			return x >= float64(r[0])-0.5 && x <= float64(r[1])+0.5
		}
	}
	for _, r := range ranges {
		if x >= float64(r[0])-0.5 && x <= float64(r[1])+0.5 {
			return true
		}
	}
	return false
}

func (c *simCtx) tickAct55Enemies(dt, t float64) {
	if c == nil || c.enemies == nil || c.ops == nil {
		return
	}
	enemies := *c.enemies
	ops := *c.ops

	// 1. Update delayed emppnt_2 strikes and fireballs
	if c.act55State != nil {
		if len(c.act55State.empStrikes) > 0 {
			kept := c.act55State.empStrikes[:0]
			for _, s := range c.act55State.empStrikes {
				s.Delay -= dt
				if s.Delay <= 1e-9 {
					for _, op := range ops {
						if op == nil || !op.alive() || op.dozeTimer > 0 {
							continue
						}
						if math.Hypot(op.cell[0]-s.Pos[0], op.cell[1]-s.Pos[1]) <= s.Radius {
							dmg := resolveDamage(s.CachedATK, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							dealt := op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
							spOnHit(op, dealt)
						}
					}
					for _, en := range enemies {
						if en == nil || !en.alive() || !en.isNeutralAlly() {
							continue
						}
						if math.Hypot(en.position[0]-s.Pos[0], en.position[1]-s.Pos[1]) <= s.Radius {
							dmg := resolveDamage(s.CachedATK, "PHYSICAL", 1.0, en.def(), en.res(), 0)
							en.takeTyped(dmg, "PHYSICAL", nil, false)
							if !en.alive() && en.act55 != nil {
								en.act55.civilianFatalSource = act55EnemyEmppnt
							}
						}
					}
				} else {
					kept = append(kept, s)
				}
			}
			c.act55State.empStrikes = kept
		}

		if len(c.act55State.fireballs) > 0 {
			kept := c.act55State.fireballs[:0]
			for _, fb := range c.act55State.fireballs {
				if fb.Delay > 0 {
					fb.Delay -= dt
					kept = append(kept, fb)
					continue
				}
				fb.Pos[0] += fb.DirX * fb.Speed * dt
				hit := false
				for _, op := range ops {
					if op == nil || !op.alive() || op.dozeTimer > 0 {
						continue
					}
					if math.Hypot(op.cell[0]-fb.Pos[0], op.cell[1]-fb.Pos[1]) <= fb.Radius+0.3 {
						dmg := resolveDamage(fb.Damage, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
						dealt := op.take(dmg)
						spOnHit(op, dealt)
						hit = true
						break
					}
				}
				if hit {
					continue
				}
				if !c.act55PointInFireballBounds(fb.Pos[0], fb.SpawnCol) {
					if fb.HasEdgeDamage && fb.EdgeDamage > 0 {
						for _, op := range ops {
							if op == nil || !op.alive() || op.dozeTimer > 0 {
								continue
							}
							dmg := resolveDamage(fb.EdgeDamage, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
							dealt := op.take(dmg)
							spOnHit(op, dealt)
						}
						if c.verdict != nil {
							c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "act55_fireball_edge", Who: "火球边界爆炸"})
						}
					}
					continue
				}
				kept = append(kept, fb)
			}
			c.act55State.fireballs = kept
		}
	}

	// 2. Per-enemy act55side ticks
	for _, e := range enemies {
		if e == nil || e.leaked || e.offMap {
			continue
		}
		st := e.act55
		if st == nil {
			continue
		}
		if !e.alive() {
			continue
		}

		cx, cy := e.cell()
		ecell := [2]int{cx, cy}

		switch st.kind {
		case act55EnemyDsjxb:
			if st.drivenTimer > 0 {
				st.drivenTimer = math.Max(0, st.drivenTimer-dt)
			}

		case act55EnemyDsjarc:
			st.arcCheckTimer += dt
			if st.arcCheckTimer >= 0.2 {
				st.arcCheckTimer -= 0.2
				if c.mechanisms != nil {
					st.arcInTrench = c.mechanisms.Act55IsTrenchMode0(ecell)
				}
			}

		case act55EnemyDsjsld:
			if !st.sldHasPrevCell || st.sldPrevCell != ecell {
				st.sldHasPrevCell = true
				st.sldPrevCell = ecell
				st.sldDismantleActive = false
				st.sldDismantleTimer = 0
				if c.mechanisms != nil {
					if fk, ok := c.mechanisms.Act55HasFlipboard(ecell); ok && mech.IsDestructibleFlipboard(fk) {
						st.sldDismantleActive = true
						st.sldDismantleCell = ecell
						st.sldDismantleTimer = 1.5
					}
				}
			} else if st.sldDismantleActive {
				st.sldDismantleTimer -= dt
				if st.sldDismantleTimer <= 0 {
					st.sldDismantleActive = false
					if c.mechanisms != nil {
						c.mechanisms.Act55DestroyFlipboard(st.sldDismantleCell, false)
					}
				}
			}

		case act55EnemyDsjtsz:
			if !st.tszHasSkill || e.stunTimer > 0 || e.frozen() {
				break
			}
			if e.silenceTimer > 0 && !(e.spec.Immunities != nil && e.spec.Immunities["silenceImmune"]) {
				break
			}
			st.tszTimer += dt
			req := st.tszCD
			if !st.tszUsedFirst {
				req = st.tszInitCD
			}
			if st.tszTimer >= req && c.mechanisms != nil {
				// Find a Mode 0 trench cell within radius
				var targetTrench [2]int
				found := false
				bestDist := st.tszRadius + 1e-9
				for dx := -2; dx <= 2; dx++ {
					for dy := -2; dy <= 2; dy++ {
						cand := [2]int{cx + dx, cy + dy}
						if !c.mechanisms.Act55IsTrenchMode0(cand) {
							continue
						}
						d := math.Hypot(float64(cand[0])-e.position[0], float64(cand[1])-e.position[1])
						if d <= bestDist {
							bestDist = d
							targetTrench = cand
							found = true
						}
					}
				}
				if found {
					st.tszTimer = 0
					st.tszUsedFirst = true
					occupied := false
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
						if opCell == targetTrench {
							occupied = true
							raw := e.atk() * st.tszAtkScale
							dmg := resolveDamage(raw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							dealt := op.take(dmg)
							spOnHit(op, dealt)
							op.applyStun(st.tszStun)
						}
					}
					if !occupied && st.tszTokenKey != "" {
						c.mechanisms.Act55PlaceFlipboard(targetTrench, st.tszTokenKey)
					}
				}
			}

		case act55EnemyDsjccs:
			if e.stunTimer > 0 && !st.waspDisabled {
				st.waspDisabled = true
				st.waspRushing = false
				st.waspRushHasTarget = false
			}
			if st.waspDisabled || e.stunTimer > 0 || e.frozen() {
				break
			}
			if !st.waspRushing && e.blockedBy == nil {
				for _, op := range ops {
					if op == nil || !op.alive() || op.dozeTimer > 0 {
						continue
					}
					sameRow := math.Abs(op.cell[1]-e.position[1]) <= 0.4
					sameCol := math.Abs(op.cell[0]-e.position[0]) <= 0.4
					if sameRow || sameCol {
						st.waspRushing = true
						st.waspRushHit = false
						st.waspRushHasTarget = true
						st.waspRushTarget = op.cell
						break
					}
				}
			}
			if st.waspRushing {
				if !st.waspRushHit {
					for _, op := range ops {
						if op == nil || !op.alive() || op.dozeTimer > 0 {
							continue
						}
						if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 0.5 {
							st.waspRushHit = true
							raw := e.atk() * 3.0
							dmg := resolveDamage(raw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							dealt := op.take(dmg)
							spOnHit(op, dealt)
							st.waspRushing = false
							st.waspRushHasTarget = false
							break
						}
					}
				}
				if st.waspRushing && st.waspRushHasTarget {
					if math.Hypot(st.waspRushTarget[0]-e.position[0], st.waspRushTarget[1]-e.position[1]) <= 0.15 {
						st.waspRushing = false
						st.waspRushHasTarget = false
					}
				}
			}

		case act55EnemyDsjpgg:
			if st.pggHovering && !st.pggGrounded && e.spec.HP > 0 && e.hp/e.spec.HP < 0.5 {
				st.pggHovering = false
				st.pggGrounded = true
				e.spec.IsFlying = false
				e.spec.ApplyWay = "MELEE"
				e.spec.Interval += 3.5
				e.blockedBy = nil
				if c.mechanisms != nil {
					c.mechanisms.Act55ScheduleDestroyFlipboard(ecell, 0.1, false)
				}
			}

		case act55EnemyDsjzds:
			if st.zdsInCD > 0 {
				st.zdsInCD = math.Max(0, st.zdsInCD-dt)
			}
			st.zdsCheckTimer += dt
			if st.zdsCheckTimer >= 0.05 {
				st.zdsCheckTimer -= 0.05
				inMode0 := false
				if c.mechanisms != nil {
					inMode0 = c.mechanisms.Act55IsTrenchMode0(ecell)
				}
				if st.zdsBurrowed {
					if inMode0 {
						st.zdsBurrowed = false
						e.spec.Unblockable = false
						e.targetFree &^= tfHidden
					}
				} else {
					if !inMode0 && st.zdsInCD <= 0 {
						st.zdsBurrowed = true
						st.zdsInCD = 5.0
						e.spec.Unblockable = true
						e.targetFree |= tfHidden
						if e.blockedBy != nil {
							e.blockedBy = nil
						}
					}
				}
			}

		case act55EnemyDsjcmd:
			if !st.cmdHasSkill || e.stunTimer > 0 || e.frozen() || e.silenceTimer > 0 {
				break
			}
			if st.cmdChanneling {
				st.cmdChannelTimer += dt
				st.cmdPulseTimer += dt
				if !st.cmdSummoned && st.cmdChannelTimer >= 1.0 {
					st.cmdSummoned = true
					for i := 0; i < st.cmdCnt; i++ {
						off := 0.25
						if i%2 == 1 {
							off = -0.25
						}
						pos := [2]float64{e.position[0] + off, e.position[1] + off}
						c.spawnAct55EnemyAt(st.cmdEnemyKey, pos, e.spec.Legs, e.legIndex)
					}
				}
				for st.cmdPulseTimer >= 0.2 {
					st.cmdPulseTimer -= 0.2
					for _, other := range enemies {
						if other != nil && other.alive() && other.act55 != nil && other.act55.kind == act55EnemyDsjxb {
							other.act55.drivenTimer = st.cmdBuffDur
						}
					}
				}
				if st.cmdChannelTimer >= st.cmdLoopDur {
					st.cmdChanneling = false
				}
			} else if e.blockedBy == nil {
				st.cmdTimer += dt
				req := st.cmdCD
				if !st.cmdUsedFirst {
					req = st.cmdInitCD
				}
				if st.cmdTimer >= req {
					st.cmdTimer = 0
					st.cmdUsedFirst = true
					st.cmdChanneling = true
					st.cmdChannelTimer = 0
					st.cmdSummoned = false
					st.cmdPulseTimer = 0.2 // pulse immediately on start
				}
			}

		case act55EnemyBlksnk:
			if st.blksnkP1Dying {
				st.blksnkP1Delay -= dt
				if st.blksnkP1Delay <= 0 {
					st.blksnkP1Dying = false
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
						if c.mechanisms == nil || !c.mechanisms.Act55IsTrenchMode0(opCell) {
							act55ForceRetreatOperator(op, c, t, "blksnk_p1_retreat")
						}
					}
					c.clearAllWaitingIgnite()
					e.invincible = false
					e.hp = 0
					e.deathTime = t
				}
				continue
			}

			// Enrage periodic 【郁结的发抒】 refresh every 0.5s
			if st.enraged {
				st.enrageAuraTimer += dt
				if st.enrageAuraTimer >= 0.5 {
					st.enrageAuraTimer -= 0.5
					c.grantIgniteToWaitingOps()
				}
			}

			// Threshold skills (HP < 75% / 50% / 25%)
			if st.thresholdCD > 0 {
				st.thresholdCD = math.Max(0, st.thresholdCD-dt)
			}
			if e.spec.HP > 0 && st.thresholdCD <= 0 {
				ratio := e.hp / e.spec.HP
				triggered := false
				if st.hasSkillHp75 && !st.firedHp75 && ratio < 0.75 {
					st.firedHp75 = true
					triggered = true
				} else if st.hasSkillHp50 && !st.firedHp50 && ratio < 0.50 {
					st.firedHp50 = true
					triggered = true
				} else if st.hasSkillHp25 && !st.firedHp25 && ratio < 0.25 {
					st.firedHp25 = true
					triggered = true
				}
				if triggered {
					st.thresholdCD = 3.0
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
						inTrench := c.mechanisms != nil && c.mechanisms.Act55IsTrenchMode0(opCell)
						inKingdom := c.mechanisms != nil && c.mechanisms.Act55IsInKingdom(opCell)
						if !inTrench && !inKingdom {
							act55ForceRetreatOperator(op, c, t, "blksnk_threshold_kill")
						}
					}
				}
			}

			// IgniteHand / blkhlySharedSkill
			st.bossSkillTimer += dt
			req := st.bossSkillCD
			if !st.bossSkillUsedFirst {
				req = st.bossSkillInitCD
			}
			if st.bossSkillTimer >= req {
				st.bossSkillTimer = 0
				st.bossSkillUsedFirst = true
				rad := st.bossRangeRadius
				if st.enraged && st.skill3Radius > rad {
					rad = st.skill3Radius
				}
				aoeRaw := e.atk() * 1.8
				for _, op := range ops {
					if op == nil || !op.alive() || op.dozeTimer > 0 {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rad {
						dmg := resolveDamage(aoeRaw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
						dealt := op.take(dmg)
						spOnHit(op, dealt)
					}
				}
				c.grantIgniteToWaitingOps()
				if st.isPhase2 && st.bossSummonCnt > 0 {
					for i := 0; i < st.bossSummonCnt; i++ {
						ang := float64(i) * (2 * math.Pi / float64(st.bossSummonCnt))
						pos := [2]float64{e.position[0] + 0.5*math.Cos(ang), e.position[1] + 0.5*math.Sin(ang)}
						c.spawnAct55EnemyAt(act55EnemyDsjblk, pos, e.spec.Legs, e.legIndex)
					}
				}
			}

		case act55EnemyHlystp:
			if st.thresholdCD > 0 {
				st.thresholdCD = math.Max(0, st.thresholdCD-dt)
			}
			if e.spec.HP > 0 && st.thresholdCD <= 0 {
				ratio := e.hp / e.spec.HP
				triggered := false
				if st.hasSkillHp75 && !st.firedHp75 && ratio < 0.75 {
					st.firedHp75 = true
					triggered = true
				} else if st.hasSkillHp50 && !st.firedHp50 && ratio < 0.50 {
					st.firedHp50 = true
					triggered = true
				} else if st.hasSkillHp25 && !st.firedHp25 && ratio < 0.25 {
					st.firedHp25 = true
					triggered = true
				}
				if triggered {
					st.thresholdCD = 3.0
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
						if c.mechanisms != nil && c.mechanisms.Act55IsInKingdom(opCell) {
							act55ForceRetreatOperator(op, c, t, "hlystp_threshold_kill")
						}
					}
				}
			}

			// SummonKingdom / blkhlySharedSkill
			st.bossSkillTimer += dt
			req := st.bossSkillCD
			if !st.bossSkillUsedFirst {
				req = st.bossSkillInitCD
			}
			if st.bossSkillTimer >= req {
				st.bossSkillTimer = 0
				st.bossSkillUsedFirst = true
				aoeRaw := e.atk() * st.bossAtkScale
				for _, op := range ops {
					if op == nil || !op.alive() || op.dozeTimer > 0 {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= st.bossRangeRadius {
						dmg := resolveDamage(aoeRaw, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
						dealt := op.take(dmg)
						spOnHit(op, dealt)
					}
				}
				if c.mechanisms != nil {
					grp := 2
					if !st.isPhase2 {
						grp = 1
					}
					c.mechanisms.Act55SpawnKingdoms(st.kingdomSourceID, grp, st.bossZoneCnt)
				}
				if st.isPhase2 && st.bossSummonCnt > 0 {
					for i := 0; i < st.bossSummonCnt; i++ {
						ang := float64(i) * (2 * math.Pi / float64(st.bossSummonCnt))
						pos := [2]float64{e.position[0] + 0.5*math.Cos(ang), e.position[1] + 0.5*math.Sin(ang)}
						c.spawnAct55EnemyAt(act55EnemyDsjred, pos, e.spec.Legs, e.legIndex)
					}
				}
			}
		}
	}
}

func act55OnEnemyDeath(e *enemy, c *simCtx, life *int, t float64) {
	if e == nil || e.act55 == nil || e.act55.deathFired {
		return
	}
	st := e.act55
	st.deathFired = true

	// 1. 乌萨斯平民死亡扣除 1 目标生命值 (dead.value = -1)
	if st.kind == act55EnemyUpeopl && life != nil {
		*life -= 1
		if c != nil && c.verdict != nil {
			loss := CivilianLoss{Time: t, Cell: mrEnemyCell(e), LastHit: st.civilianFatalSource}
			if e.lastHitBy != nil {
				loss.LastHit = e.lastHitBy.spec.Name
			}
			c.verdict.CivilianLosses = append(c.verdict.CivilianLosses, loss)
			c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "civilian_death", Who: e.spec.Name})
		}
		return
	}

	if c == nil {
		return
	}

	// 2. 最后的圣愚 P1 被击倒：强制击倒国度内干员 -> 强制退场全部在场干员、清国度、清空待部署再部署 CD
	if st.kind == act55EnemyHlystp && !st.isPhase2 {
		if c.ops != nil && c.mechanisms != nil {
			for _, op := range *c.ops {
				if op == nil || !op.alive() {
					continue
				}
				opCell := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
				if c.mechanisms.Act55IsInKingdom(opCell) {
					act55ForceRetreatOperator(op, c, t, "hlystp_threshold_kill")
				}
			}
			if c.mechanisms.Act55HasCameraPlugin() {
				for _, op := range *c.ops {
					if op != nil && op.alive() {
						act55ForceRetreatOperator(op, c, t, "hlystp_p1_transition")
					}
				}
				if c.lastLeft != nil {
					clear(c.lastLeft)
				}
			}
			c.mechanisms.Act55ClearAllKingdoms("")
		}
		return
	}

	// 3. 最后的圣愚 P2 死亡：清除自身全部国度，并使场上存活的黑蛇二形态狂暴
	if st.kind == act55EnemyHlystp && st.isPhase2 {
		if c.mechanisms != nil {
			c.mechanisms.Act55ClearAllKingdoms(st.kingdomSourceID)
		}
		if c.enemies != nil {
			for _, other := range *c.enemies {
				if other != nil && other.alive() && other.act55 != nil &&
					other.act55.kind == act55EnemyBlksnk && other.act55.isPhase2 && !other.act55.enraged {
					other.act55.enraged = true
					other.act55.enrageAuraTimer = 0
					c.grantIgniteToWaitingOps()
				}
			}
		}
		return
	}

	// 4. 不死的黑蛇 P2 死亡：使场上存活的圣愚二形态狂暴并立即释放【愚妄的布施】生成最多 zone_cnt (6) 个国度
	if st.kind == act55EnemyBlksnk && st.isPhase2 && c.enemies != nil {
		for _, other := range *c.enemies {
			if other != nil && other.alive() && other.act55 != nil &&
				other.act55.kind == act55EnemyHlystp && other.act55.isPhase2 && !other.act55.enraged {
				other.act55.enraged = true
				if c.mechanisms != nil {
					zcnt := other.act55.skill3ZoneCnt
					if zcnt <= 0 {
						zcnt = 6
					}
					c.mechanisms.Act55SpawnKingdoms(other.act55.kingdomSourceID, 2, zcnt)
				}
			}
		}
	}
}
