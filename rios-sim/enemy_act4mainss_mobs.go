package main

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"rios-sim/mechanisms"
)

// enemy_act4mainss_mobs.go 实现主线第十七章「相变临界」(act4mainss) 其余 16 名特有敌人（8 对）
// 的完整确定性运行时机制（零近似）：
//   1. enemy_10201_muinf / enemy_10201_muinf_2 (实验样本F-009 / 失控的F-009)
//      — 地面近战物理；受<泄漏源>影响时回复自身最大生命值 20% (MuradPollut.hp_ratio=0.2)。
//   2. enemy_10203_mumag / enemy_10203_mumag_2 (异种菌 / 血色异种菌)
//      — 地面远程法术（不对空，r=2.3）；技能 ChargeRift (init=5, cd=10, duration=15, sp=1, def=+200%)：
//        仅攻击范围内存在 SP 未满的<泄漏标记>(trap_329_rift)时触发，锁定仇恨最高目标持续施法最多 15s，
//        每秒使其 +1 SP，施法期间自身防御力 +200% 且索敌不受阻挡影响。
//   3. enemy_10204_mudia / enemy_10204_mudia_2 (破石草 / 血色破石草)
//      — 地面近战物理；受<泄漏源>影响且未持有分裂标记时强制触发技能 SummonSelf (分裂)：
//        以自身路径召唤 1 个持有分裂标记的同款破石草，成功召唤后自身亦获得分裂标记（双方不再分裂）。
//   4. enemy_10205_mufly / enemy_10205_mufly_2 (实验样本A-000 / 失控的A-000)
//      — 飞行、静态刚体、不普攻；初始/第二形态不断追踪全场最近且未被自身标记的<泄漏源>，
//        进入半径 0.25 时标记该泄漏源并触发 Charge (体型变大，不可沉默，至多 2 次进入第三形态)；
//        死亡后延迟 1.0s 对半径 1.25 内所有我方单位造成 100%/200%/300% ATK 物理伤害
//        (DefaultBoom.atk_scale=1, S1Boom.atk_scale=2, S2Boom.atk_scale=3，无视迷彩)。
//   5. enemy_10206_muveg / enemy_10206_muveg_2 (三生花 / 血色三生花)
//      — 地面近战物理；普攻本身不立即造成伤害，延迟 0.7s 造成 100% ATK 物理伤害；
//        受<泄漏源>影响获得 5s 强化标记 (MuradPollut.duration=5，重复刷新)；
//        受伤害时：①未强化则对伤害来源造成 350/450 预计算物理反伤 (ReverseDamage.atk_value)；
//        ②强化态则对伤害来源半径 1.0 内至多 5 名我方单位造成 550/650 预计算物理伤害
//        (ReverseDamage.high_atk_value, max_target=5, range_radius=1，无视迷彩)。
//   6. enemy_10208_mucow / enemy_10208_mucow_2 (“里霍” / 游荡的“里霍”)
//      — 地面近战物理、更容易受到攻击 (tauntDelta+1)；
//        被击倒后在自身及周围 8 格可用地面可部署空地中召唤 1 个<泄漏源>(enemy_10211_murad, DeadSummon.max_cnt=1)。
//   7. enemy_10209_mubag / enemy_10209_mubag_2 (“鲁塞尔卡” / 起舞的“鲁塞尔卡”)
//      — 飞行、静态刚体、不普攻；每 1.0s 对半径 1.6 内所有我方单位造成 100% ATK 法术伤害
//        (AoeDamage.interval=1, range_radius=1.6, atk_scale=1，无视迷彩)；
//        不断追踪全场最近<泄漏源>，进入半径 0.25 时触发技能 AtkUp (汲取, init=0, cd=15, duration=11s)：
//        停留期间前 10.5s 内每秒检测一次，目标仍在场则永久获得 +7% ATK (最多 40 层)，
//        目标提前退场则立即打断；第 10.5s 强制击杀该<泄漏源>(ReachedAura.duration=10)。
//   8. enemy_10210_muwiz / enemy_10210_muwiz_2 (乌萨斯战争术师)
//      — 地面远程法术 (r=2.8)，普攻对目标及半径 1.0 内溅射 100% ATK 法术伤害（无视迷彩）；
//        拥有【战争护盾】：格挡单次 <1200 的物法伤害，单次 >=1200 物法伤害击破护盾；
//        护盾生效时 DEF+20%、RES-20 (Shiled.hp_ratio=1, def=0.2, magic_resistance=-20, max_damage=1200)；
//        受<泄漏源>影响且无护盾时强制触发 GetShield 重新激活护盾；
//        技能 LockDamage (聚焦, init=15, cd=15, duration=7s, atk_scale=0.4)：锁定范围内非飞行我方单位，
//        每秒造成 40% ATK 法术伤害并偷取至多 50 ATK (总上限 2050，为目标保留至少 1 ATK)；
//        enemy_10210_muwiz_2 额外持有技能 Leave (撤退, init=120, cd=5)：在场 120s 后强制自毁退场不扣生命。

const act4MainMobsID = "act4mainss_mobs"

const (
	// 主线第 17 章 16 名目标敌人 ID（8 对）
	act4MainMobMuinf  = "enemy_10201_muinf"
	act4MainMobMuinf2 = "enemy_10201_muinf_2"
	act4MainMobMumag  = "enemy_10203_mumag"
	act4MainMobMumag2 = "enemy_10203_mumag_2"
	act4MainMobMudia  = "enemy_10204_mudia"
	act4MainMobMudia2 = "enemy_10204_mudia_2"
	act4MainMobMufly  = "enemy_10205_mufly"
	act4MainMobMufly2 = "enemy_10205_mufly_2"
	act4MainMobMuveg  = "enemy_10206_muveg"
	act4MainMobMuveg2 = "enemy_10206_muveg_2"
	act4MainMobMucow  = "enemy_10208_mucow"
	act4MainMobMucow2 = "enemy_10208_mucow_2"
	act4MainMobMubag  = "enemy_10209_mubag"
	act4MainMobMubag2 = "enemy_10209_mubag_2"
	act4MainMobMuwiz  = "enemy_10210_muwiz"
	act4MainMobMuwiz2 = "enemy_10210_muwiz_2"

	// 联动实体 ID
	act4MainMobMuradID = "enemy_10211_murad"
	act4MainRiftKey    = "trap_329_rift"

	// 技能名常量（对齐 enemy_database.json）
	act4MainSkillChargeRift = "ChargeRift"
	act4MainSkillSummonSelf = "SummonSelf"
	act4MainSkillCharge     = "Charge"
	act4MainSkillAtkUp      = "AtkUp"
	act4MainSkillGetShield  = "GetShield"
	act4MainSkillLockDamage = "LockDamage"
	act4MainSkillLeave      = "Leave"

	// 黑板键常量（对齐 enemy_database.json）
	act4MainBBMuradPollutHPRatio  = "MuradPollut.hp_ratio"
	act4MainBBDefaultBoomAtkScale = "DefaultBoom.atk_scale"
	act4MainBBS1BoomAtkScale      = "S1Boom.atk_scale"
	act4MainBBS2BoomAtkScale      = "S2Boom.atk_scale"
	act4MainBBMuradPollutDuration = "MuradPollut.duration"
	act4MainBBRevDmgAtkValue      = "ReverseDamage.atk_value"
	act4MainBBRevDmgHighAtkValue  = "ReverseDamage.high_atk_value"
	act4MainBBRevDmgMaxTarget     = "ReverseDamage.max_target"
	act4MainBBRevDmgRangeRadius   = "ReverseDamage.range_radius"
	act4MainBBDeadSummonMaxCnt    = "DeadSummon.max_cnt"
	act4MainBBAoeDmgInterval      = "AoeDamage.interval"
	act4MainBBAoeDmgRangeRadius   = "AoeDamage.range_radius"
	act4MainBBAoeDmgAtkScale      = "AoeDamage.atk_scale"
	act4MainBBReachedAuraDuration = "ReachedAura.duration"
	act4MainBBShiledHPRatio       = "Shiled.hp_ratio"
	act4MainBBShiledDef           = "Shiled.def"
	act4MainBBShiledMagicRes      = "Shiled.magic_resistance"
	act4MainBBShiledMaxDamage     = "Shiled.max_damage"
	act4MainBBStealAtk            = "StealAtk.steal_atk"
	act4MainBBStealAtkMax         = "StealAtk.steal_atk_max"

	// 数值常量
	act4MainMuinfHealRatio        = 0.2
	act4MainMumagRange            = 2.3
	act4MainMumagInitCD           = 5.0
	act4MainMumagCD               = 10.0
	act4MainMumagDuration         = 15.0
	act4MainMumagDefBonus         = 2.0
	act4MainMumagSPPerSec         = 1.0
	act4MainMuflyReachRadius      = 0.25
	act4MainMuflyBoomDelay        = 1.0
	act4MainMuflyBoomRadius       = 1.25
	act4MainMuvegAtkDelay         = 0.7
	act4MainMuvegPollutDur        = 5.0
	act4MainMuvegRevAtk           = 350.0
	act4MainMuvegRevHighAtk       = 550.0
	act4MainMuveg2RevAtk          = 450.0
	act4MainMuveg2RevHighAtk      = 650.0
	act4MainMuvegRevMaxTarget     = 5
	act4MainMuvegRevRange         = 1.0
	act4MainMucowDeadSummonMax    = 1
	act4MainMubagAoeInterval      = 1.0
	act4MainMubagAoeRadius        = 1.6
	act4MainMubagAoeAtkScale      = 1.0
	act4MainMubagReachRadius      = 0.25
	act4MainMubagAtkUpCD          = 15.0
	act4MainMubagAtkUpDuration    = 11.0
	act4MainMubagAtkUpKillTime    = 10.5
	act4MainMubagAtkUpPerStack    = 0.07
	act4MainMubagAtkUpMaxStacks   = 40
	act4MainMuwizRange            = 2.8
	act4MainMuwizSplashRadius     = 1.0
	act4MainMuwizShieldDefRatio   = 0.2
	act4MainMuwizShieldResDelta   = -20.0
	act4MainMuwizShieldMaxDmg     = 1200.0
	act4MainMuwizLockInitCD       = 15.0
	act4MainMuwizLockCD           = 15.0
	act4MainMuwizLockDuration     = 7.0
	act4MainMuwizLockAtkScale     = 0.4
	act4MainMuwizStealPerHit      = 50.0
	act4MainMuwizStealMax         = 2050.0
	act4MainMuwiz2LeaveInitCD     = 120.0
	act4MainMuradDefaultRiftMaxSP = 30.0
	act4MainMuradPollutRange      = 2.5
	act4MainMuradPollutCadence    = 3.0
)

const muradAttackGapID = "enemy.muradNextAttack"

func buildMuradAttackGaps(st *Stage, raw map[string]json.RawMessage, _ string, out *MechOut) error {
	if st == nil || out == nil || len(raw["enemyDbRefs"]) == 0 {
		return nil
	}
	var refs []struct {
		ID    string `json:"id"`
		Level int    `json:"level"`
	}
	if err := json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		return err
	}
	var gaps []mechanisms.Gap
	for _, r := range refs {
		var reason string
		switch r.ID {
		case "enemy_10207_mubrut", "enemy_10207_mubrut_2":
			reason = "leak exposure triggers a three-hit next attack"
		case "enemy_10202_mubow", "enemy_10202_mubow_2":
			reason = "leak exposure converts the next attack to Arts"
		default:
			continue
		}
		gaps = append(gaps, mechanisms.Gap{ID: muradAttackGapID + "." + r.ID, Status: "unimplemented", Source: "enemyDbRefs", SourceID: r.ID, SourceName: st.Code, Level: r.Level, Key: "next_attack", Reason: reason})
	}
	return emitEnemyGaps(out, muradAttackGapID, gaps)
}

func init() {
	registerEnemyGapFactory(muradAttackGapID)
	registerActivityMechSpecBuilder(muradAttackGapID, buildMuradAttackGaps)
	registerActivityBattleHook(act4MainMobsBattleHook{})
}

func isAct4MainMobMuinf(id string) bool { return id == act4MainMobMuinf || id == act4MainMobMuinf2 }
func isAct4MainMobMumag(id string) bool { return id == act4MainMobMumag || id == act4MainMobMumag2 }
func isAct4MainMobMudia(id string) bool { return id == act4MainMobMudia || id == act4MainMobMudia2 }
func isAct4MainMobMufly(id string) bool { return id == act4MainMobMufly || id == act4MainMobMufly2 }
func isAct4MainMobMuveg(id string) bool { return id == act4MainMobMuveg || id == act4MainMobMuveg2 }
func isAct4MainMobMucow(id string) bool { return id == act4MainMobMucow || id == act4MainMobMucow2 }
func isAct4MainMobMubag(id string) bool { return id == act4MainMobMubag || id == act4MainMobMubag2 }
func isAct4MainMobMuwiz(id string) bool { return id == act4MainMobMuwiz || id == act4MainMobMuwiz2 }

func isAct4MainMobTarget(id string) bool {
	return isAct4MainMobMuinf(id) ||
		isAct4MainMobMumag(id) ||
		isAct4MainMobMudia(id) ||
		isAct4MainMobMufly(id) ||
		isAct4MainMobMuveg(id) ||
		isAct4MainMobMucow(id) ||
		isAct4MainMobMubag(id) ||
		isAct4MainMobMuwiz(id)
}

func isAct4MainMurad(e *enemy) bool {
	return e != nil && strings.HasPrefix(e.spec.EnemyID, act4MainMobMuradID)
}

// act4MainRiftMarker 表示场地上的一个<泄漏标记>(trap_329_rift)。
type act4MainRiftMarker struct {
	Cell         [2]int
	SP           float64
	MaxSP        float64
	Taunt        int
	SpawnedCount int
}

// act4MainDelayedBoom 表示实验样本A-000死亡后延迟 1.0s 的自爆结算。
type act4MainDelayedBoom struct {
	Pos    [2]float64
	Radius float64
	RawATK float64
	Rem    float64
	Stage  int
}

// act4MainDelayedAtk 表示三生花普攻延迟 0.7s 后的无途径物理伤害。
type act4MainDelayedAtk struct {
	Target *operator
	RawATK float64
	Rem    float64
}

type act4MainMobState struct {
	// 通用：受<泄漏源>影响脉冲冷却
	PollutCooldown float64
	PollutCount    int

	// 1. 实验样本F-009 (10201_muinf / _2)
	MuradHealCount int

	// 2. 异种菌 (10203_mumag / _2)
	ChargeRiftCD     float64
	ChargeRiftActive bool
	ChargeRiftRem    float64
	ChargeRiftTick   float64
	ChargeRiftTarget *act4MainRiftMarker
	ChargeRiftCasts  int

	// 3. 破石草 (10204_mudia / _2)
	HasSplitMark bool
	SplitCount   int

	// 4. 实验样本A-000 (10205_mufly / _2)
	FlyStage      int // 0=初始(1x), 1=第二形态(2x), 2=第三形态(3x)
	MarkedMurads  map[*enemy]bool
	ChargeCastCnt int
	BoomQueued    bool
	LastBoomScale float64

	// 5. 三生花 (10206_muveg / _2)
	EnhancedRem   float64
	ReverseHitCnt int
	ReverseAoeCnt int

	// 6. “里霍” (10208_mucow / _2)
	DeadSummonCount int

	// 7. “鲁塞尔卡” (10209_mubag / _2)
	AoeTickAccum     float64
	AoePulseCount    int
	AtkUpCD          float64
	AtkUpActive      bool
	AtkUpElapsed     float64
	AtkUpTickAccum   float64
	AtkUpKilledMurad bool
	AtkUpTarget      *enemy
	AtkUpStacks      int

	// 8. 乌萨斯战争术师 (10210_muwiz / _2)
	ShieldActive   bool
	GetShieldCount int
	LockCD         float64
	LockActive     bool
	LockRem        float64
	LockTickAccum  float64
	LockTarget     *operator
	TotalStolenATK float64
	StolenByOp     map[*operator]float64
	LeaveTimer     float64
	LeftBySkill    bool
}

type act4MainMobsCtxState struct {
	Enemies           map[*enemy]*act4MainMobState
	Rifts             []*act4MainRiftMarker
	RiftsSeeded       bool
	BlockedMuradCells map[[2]int]bool
	PendingBooms      []*act4MainDelayedBoom
	PendingAtks       []*act4MainDelayedAtk
	BoomResolvedCount int
	LastSkillUsed     map[*enemy]string
}

func ensureAct4MainMobsCtx(ctx *simCtx) *act4MainMobsCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[act4MainMobsCtxState](ctx, act4MainMobsID); ok && cs != nil {
		return cs
	}
	cs := &act4MainMobsCtxState{
		Enemies:           map[*enemy]*act4MainMobState{},
		BlockedMuradCells: map[[2]int]bool{},
		LastSkillUsed:     map[*enemy]string{},
	}
	setCtxActState(ctx, act4MainMobsID, cs)
	return cs
}

// RegisterAct4MainRift 注册一个<泄漏标记>(trap_329_rift)，供异种菌 ChargeRift 充能。
func RegisterAct4MainRift(ctx *simCtx, cell [2]int, sp, maxSP float64, taunt int) *act4MainRiftMarker {
	cs := ensureAct4MainMobsCtx(ctx)
	if cs == nil {
		return nil
	}
	if maxSP <= 0 {
		maxSP = act4MainMuradDefaultRiftMaxSP
	}
	rm := &act4MainRiftMarker{
		Cell:  cell,
		SP:    sp,
		MaxSP: maxSP,
		Taunt: taunt,
	}
	cs.Rifts = append(cs.Rifts, rm)
	return rm
}

// syncAct4MainRiftsFromMainCtx 从 act4MainCtxState.RiftCells 同步预设泄漏标记。
func syncAct4MainRiftsFromMainCtx(ctx *simCtx, cs *act4MainMobsCtxState) {
	if ctx == nil || cs == nil || cs.RiftsSeeded {
		return
	}
	cs.RiftsSeeded = true
	mainCs, ok := getCtxActState[act4MainCtxState](ctx, act4MainID)
	if !ok || mainCs == nil {
		return
	}
	for _, cell := range mainCs.RiftCells {
		exists := false
		for _, r := range cs.Rifts {
			if r.Cell == cell {
				exists = true
				break
			}
		}
		if !exists {
			cs.Rifts = append(cs.Rifts, &act4MainRiftMarker{
				Cell:  cell,
				SP:    0,
				MaxSP: act4MainMuradDefaultRiftMaxSP,
			})
		}
	}
}

func getOrInitAct4MainMobState(cs *act4MainMobsCtxState, e *enemy) *act4MainMobState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &act4MainMobState{}
	id := e.spec.EnemyID
	switch {
	case isAct4MainMobMumag(id):
		st.ChargeRiftCD = act4MainMumagInitCD
	case isAct4MainMobMufly(id):
		st.MarkedMurads = map[*enemy]bool{}
	case isAct4MainMobMuwiz(id):
		st.ShieldActive = true
		st.LockCD = act4MainMuwizLockInitCD
		st.StolenByOp = map[*operator]float64{}
		if id == act4MainMobMuwiz2 {
			st.LeaveTimer = act4MainMuwiz2LeaveInitCD
		}
	}
	cs.Enemies[e] = st
	return st
}

func act4MainMobCanCast(e *enemy) bool {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	if e.stunTimer > 0 || e.downedTimer > 0 || e.frozen() || e.sleepTimer > 0 || e.levitateTimer > 0 {
		return false
	}
	return true
}

func act4MainMobInheritWalkLegs(e *enemy, spawnPos [2]float64) []LegSpec {
	if e == nil || len(e.spec.Legs) == 0 {
		return []LegSpec{{Kind: "walk", Points: [][2]float64{spawnPos, spawnPos}, Length: 0}}
	}
	var out []LegSpec
	startIdx := e.legIndex
	if startIdx < 0 {
		startIdx = 0
	}
	for i := startIdx; i < len(e.spec.Legs); i++ {
		leg := e.spec.Legs[i]
		if leg.Kind != "" && leg.Kind != "walk" {
			continue
		}
		if len(leg.Points) == 0 {
			continue
		}
		pts := make([][2]float64, len(leg.Points))
		copy(pts, leg.Points)
		if len(out) == 0 {
			pts[0] = spawnPos
		}
		length := 0.0
		for k := 1; k < len(pts); k++ {
			length += math.Hypot(pts[k][0]-pts[k-1][0], pts[k][1]-pts[k-1][1])
		}
		out = append(out, LegSpec{Kind: "walk", Points: pts, Length: length})
	}
	if len(out) == 0 {
		return []LegSpec{{Kind: "walk", Points: [][2]float64{spawnPos, spawnPos}, Length: 0}}
	}
	return out
}

// act4MainMobSpawnMurad 在指定格召唤 1 个<泄漏源>(enemy_10211_murad)。
func act4MainMobSpawnMurad(ctx *simCtx, cell [2]int) *enemy {
	if ctx == nil || ctx.enemies == nil {
		return nil
	}
	pos := [2]float64{float64(cell[0]), float64(cell[1])}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name:        "泄漏源",
		EnemyID:     act4MainMobMuradID,
		HP:          1000,
		ATK:         15,
		DEF:         0,
		RES:         0,
		MoveSpeed:   0,
		Interval:    1.0,
		DamageType:  "TRUE",
		Weight:      0,
		LifeCost:    0,
		Unblockable: true,
		Legs:        []LegSpec{{Kind: "walk", Points: [][2]float64{pos, pos}, Length: 0}},
	}
	ne := newEnemy(sp, idx, pos, ctx)
	ne.targetFree |= tfHidden
	ne.invincible = true
	ne.spec.Unblockable = true
	setEnemyActState(ne, act4MainID, &act4MainEnemyState{Kind: "murad"})
	*ctx.enemies = append(*ctx.enemies, ne)
	return ne
}

// act4MainMobSpawnMudiaClone 破石草触发 SummonSelf 时召唤持有分裂标记的同款克隆体。
func act4MainMobSpawnMudiaClone(ctx *simCtx, cs *act4MainMobsCtxState, parent *enemy) *enemy {
	if ctx == nil || ctx.enemies == nil || cs == nil || parent == nil {
		return nil
	}
	spawnPos := parent.position
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name:       parent.spec.Name,
		EnemyID:    parent.spec.EnemyID,
		HP:         parent.spec.HP,
		ATK:        parent.spec.ATK,
		DEF:        parent.spec.DEF,
		RES:        parent.spec.RES,
		MoveSpeed:  parent.spec.MoveSpeed,
		Interval:   parent.spec.Interval,
		DamageType: parent.spec.DamageType,
		Weight:     parent.spec.Weight,
		LifeCost:   parent.spec.LifeCost,
		Legs:       act4MainMobInheritWalkLegs(parent, spawnPos),
	}
	if sp.HP <= 0 {
		if parent.spec.EnemyID == act4MainMobMudia2 {
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval = 5000, 500, 1700, 60, 0.75, 2.3
		} else {
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval = 4500, 500, 1500, 60, 0.75, 2.3
		}
		sp.DamageType = "PHYSICAL"
		sp.Weight = 1
		sp.LifeCost = 1
	}
	ne := newEnemy(sp, idx, spawnPos, ctx)
	cloneSt := getOrInitAct4MainMobState(cs, ne)
	cloneSt.HasSplitMark = true
	*ctx.enemies = append(*ctx.enemies, ne)
	return ne
}

// TriggerAct4MainMuradPollut 显式触发「受<泄漏源>影响」效果（供外部/测试与周期脉冲统一调用）。
func TriggerAct4MainMuradPollut(ctx *simCtx, e *enemy, t float64) bool {
	if ctx == nil || e == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	if !isAct4MainMobTarget(e.spec.EnemyID) {
		return false
	}
	cs := ensureAct4MainMobsCtx(ctx)
	st := getOrInitAct4MainMobState(cs, e)
	st.PollutCount++

	switch {
	case isAct4MainMobMuinf(e.spec.EnemyID):
		// MuradPollut.hp_ratio = 0.2
		heal := e.spec.HP * act4MainMuinfHealRatio
		if heal > 0 {
			e.hp = math.Min(e.spec.HP, e.hp+heal)
		}
		st.MuradHealCount++
		return true

	case isAct4MainMobMudia(e.spec.EnemyID):
		// 受<泄漏源>影响且未持有分裂标记 -> 强制触发 SummonSelf
		if !st.HasSplitMark && e.silenceTimer <= 0 && act4MainMobCanCast(e) {
			clone := act4MainMobSpawnMudiaClone(ctx, cs, e)
			if clone != nil {
				st.HasSplitMark = true
				st.SplitCount++
				cs.LastSkillUsed[e] = act4MainSkillSummonSelf
				return true
			}
		}
		return false

	case isAct4MainMobMuveg(e.spec.EnemyID):
		// MuradPollut.duration = 5（重复刷新）
		st.EnhancedRem = act4MainMuvegPollutDur
		return true

	case isAct4MainMobMuwiz(e.spec.EnemyID):
		// 若【战争护盾】未生效，强制触发 GetShield 重新激活护盾
		if !st.ShieldActive && e.silenceTimer <= 0 && act4MainMobCanCast(e) {
			st.ShieldActive = true
			st.GetShieldCount++
			cs.LastSkillUsed[e] = act4MainSkillGetShield
			return true
		}
		return false
	}
	return false
}

// act4MainMobFindNearestMurad 寻找全场距离 e 最近且满足可选过滤条件的存活<泄漏源>。
func act4MainMobFindNearestMurad(ctx *simCtx, e *enemy, exclude map[*enemy]bool) (*enemy, float64) {
	if ctx == nil || ctx.enemies == nil || e == nil {
		return nil, math.MaxFloat64
	}
	var best *enemy
	bestDist := math.MaxFloat64
	for _, cand := range *ctx.enemies {
		if !isAct4MainMurad(cand) || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if exclude != nil && exclude[cand] {
			continue
		}
		d := math.Hypot(cand.position[0]-e.position[0], cand.position[1]-e.position[1])
		if d < bestDist-1e-9 || (math.Abs(d-bestDist) <= 1e-9 && best != nil && cand.index < best.index) {
			bestDist = d
			best = cand
		}
	}
	return best, bestDist
}

// act4MainMobMoveToward 沿直线向目标坐标移动一步。
func act4MainMobMoveToward(e *enemy, target [2]float64, dt float64) {
	if e == nil || dt <= 0 {
		return
	}
	spd := e.spec.MoveSpeed
	if spd <= 0 {
		return
	}
	dx := target[0] - e.position[0]
	dy := target[1] - e.position[1]
	dist := math.Hypot(dx, dy)
	step := spd * dt
	if dist <= step || dist <= 1e-9 {
		e.position = target
		return
	}
	e.position[0] += dx / dist * step
	e.position[1] += dy / dist * step
}

// act4MainMobReleaseMuwizSteal 释放乌萨斯战争术师对指定干员（或所有干员）的攻击力偷取。
func act4MainMobReleaseMuwizSteal(st *act4MainMobState, target *operator) {
	if st == nil || len(st.StolenByOp) == 0 {
		return
	}
	restore := func(op *operator, amt float64) {
		if op == nil || amt <= 0 {
			return
		}
		if op.spec.ATK > 0 {
			pct := amt / op.spec.ATK
			op.infectionAtkPct += pct
			op.auraAtkPct += pct
		}
		st.TotalStolenATK = math.Max(0, st.TotalStolenATK-amt)
	}
	if target != nil {
		if amt, ok := st.StolenByOp[target]; ok {
			restore(target, amt)
			delete(st.StolenByOp, target)
		}
		return
	}
	for op, amt := range st.StolenByOp {
		restore(op, amt)
	}
	st.StolenByOp = map[*operator]float64{}
	st.TotalStolenATK = 0
}

// act4MainMobCellCanSpawnMurad 判断“里霍”死亡召唤<泄漏源>时该格是否可用。
func act4MainMobCellCanSpawnMurad(ctx *simCtx, cs *act4MainMobsCtxState, cell [2]int) bool {
	if cs != nil && cs.BlockedMuradCells[cell] {
		return false
	}
	if ctx != nil && ctx.spec != nil && len(ctx.spec.Mechanisms) > 0 {
		if !MechDispCanWalkCell(ctx, cell) {
			return false
		}
	}
	if ctx != nil && ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
			if oc == cell {
				return false
			}
		}
	}
	if ctx != nil && ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if !isAct4MainMurad(e) || !e.alive() || e.leaked || e.offMap {
				continue
			}
			ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if ec == cell {
				return false
			}
		}
	}
	return true
}

// act4MainMobsBattleHook 实现主线第 17 章 16 名特有敌人的活动钩子。
type act4MainMobsBattleHook struct{}

func (act4MainMobsBattleHook) ActivityID() string { return act4MainMobsID }

func (act4MainMobsBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	cs := ensureAct4MainMobsCtx(ctx)
	syncAct4MainRiftsFromMainCtx(ctx, cs)
}

func (act4MainMobsBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	getOrInitAct4MainMobState(cs, e)

	switch {
	case isAct4MainMobMufly(e.spec.EnemyID):
		e.spec.IsFlying = true
		e.spec.Unblockable = true
	case isAct4MainMobMucow(e.spec.EnemyID):
		// 更容易受到攻击
		e.tauntDelta += 1.0
	case isAct4MainMobMubag(e.spec.EnemyID):
		e.spec.IsFlying = true
		e.spec.Unblockable = true
	}
}

func (act4MainMobsBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return 1.0
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)
	if isAct4MainMobMumag(e.spec.EnemyID) && st.ChargeRiftActive {
		return 0.0
	}
	if isAct4MainMobMubag(e.spec.EnemyID) && st.AtkUpActive {
		return 0.0
	}
	if isAct4MainMobMuwiz(e.spec.EnemyID) && st.LockActive {
		return 0.0
	}
	return 1.0
}

func (act4MainMobsBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	id := e.spec.EnemyID
	if !isAct4MainMobMufly(id) && !isAct4MainMobMubag(id) {
		return false
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)

	switch {
	case isAct4MainMobMufly(id):
		if st.FlyStage >= 2 {
			return false
		}
		target, _ := act4MainMobFindNearestMurad(e.sim, e, st.MarkedMurads)
		if target == nil {
			return false
		}
		if act4MainMobCanCast(e) {
			act4MainMobMoveToward(e, target.position, dt)
		}
		return true

	case isAct4MainMobMubag(id):
		if st.AtkUpActive {
			return true
		}
		target, _ := act4MainMobFindNearestMurad(e.sim, e, nil)
		if target == nil {
			return false
		}
		if act4MainMobCanCast(e) {
			act4MainMobMoveToward(e, target.position, dt)
		}
		return true
	}
	return false
}

func (act4MainMobsBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return 0, 0, 0, 0
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)

	switch {
	case isAct4MainMobMumag(e.spec.EnemyID):
		if st.ChargeRiftActive {
			defDelta += e.spec.DEF * act4MainMumagDefBonus
		}
	case isAct4MainMobMubag(e.spec.EnemyID):
		if st.AtkUpStacks > 0 {
			atkDelta += e.spec.ATK * act4MainMubagAtkUpPerStack * float64(st.AtkUpStacks)
		}
	case isAct4MainMobMuwiz(e.spec.EnemyID):
		if st.ShieldActive {
			defDelta += e.spec.DEF * act4MainMuwizShieldDefRatio
			resDelta += act4MainMuwizShieldResDelta
		}
		if st.TotalStolenATK > 0 {
			atkDelta += st.TotalStolenATK
		}
	}
	return atkDelta, defDelta, resDelta, 0
}

func (act4MainMobsBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return true
	}
	id := e.spec.EnemyID
	if isAct4MainMobMufly(id) || isAct4MainMobMubag(id) {
		return false
	}
	return true
}

func (act4MainMobsBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return false
	}
	id := e.spec.EnemyID
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)

	switch {
	case isAct4MainMobMufly(id), isAct4MainMobMubag(id):
		// 不进行普通攻击
		return true

	case isAct4MainMobMumag(id):
		if st.ChargeRiftActive {
			return true
		}
		return false

	case isAct4MainMobMuveg(id):
		// 三生花：普攻本身不立即造成伤害，延迟 0.7s 后造成 100% ATK 物理伤害
		if op != nil && op.alive() {
			cs.PendingAtks = append(cs.PendingAtks, &act4MainDelayedAtk{
				Target: op,
				RawATK: e.atk(),
				Rem:    act4MainMuvegAtkDelay,
			})
		}
		return true

	case isAct4MainMobMuwiz(id):
		if st.LockActive {
			return true
		}
		// 乌萨斯战争术师：普攻对目标及半径 1.0 内所有我方单位造成 100% ATK 法术伤害（无视迷彩）
		if op == nil || !op.alive() {
			return true
		}
		raw := e.atk()
		deliver := func(float64, *Verdict) {
			for _, cand := range *e.sim.ops {
				if cand == nil || !cand.alive() {
					continue
				}
				if cand == op || math.Hypot(cand.cell[0]-op.cell[0], cand.cell[1]-op.cell[1]) <= act4MainMuwizSplashRadius+1e-9 {
					dmg := resolveDamage(raw, "MAGIC", 1.0, cand.defense(), cand.res(), cand.dodgeVs("MAGIC"))
					cand.takeWithMeta(dmg, "MAGIC", nil, 0)
				}
			}
		}
		if !spawnEnemySkillProjectile(e.sim, e, op, [2]float64{}, false, "", "projectile_enemy_muwiz", e.spec.Name, t, deliver) {
			deliver(t, verdict)
		}
		return true
	}
	return false
}

func (act4MainMobsBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 || !isAct4MainMobMuwiz(e.spec.EnemyID) {
		return amount
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)
	if !st.ShieldActive {
		return amount
	}
	// 【战争护盾】：仅作用于物理/法术伤害（真伤直接穿透不破盾）
	if isPhysOrArtsDamage(strings.ToUpper(dmgType)) {
		if amount < act4MainMuwizShieldMaxDmg {
			return 0
		}
		// 单次伤害 >= 1200：护盾破碎并结算本次伤害
		st.ShieldActive = false
	}
	return amount
}

func (act4MainMobsBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 || !isAct4MainMobMuveg(e.spec.EnemyID) {
		return
	}
	if src == nil || !src.alive() {
		return
	}
	cs := ensureAct4MainMobsCtx(e.sim)
	st := getOrInitAct4MainMobState(cs, e)

	baseVal := act4MainMuvegRevAtk
	highVal := act4MainMuvegRevHighAtk
	if e.spec.EnemyID == act4MainMobMuveg2 {
		baseVal = act4MainMuveg2RevAtk
		highVal = act4MainMuveg2RevHighAtk
	}

	if st.EnhancedRem <= 0 {
		// ① 未持有强化标记：直接对伤害来源造成 350/450 预计算物理反伤
		dmg := resolveDamage(baseVal, "PHYSICAL", 1.0, src.defense(), src.res(), src.dodgeVs("PHYSICAL"))
		src.takeWithMeta(dmg, "PHYSICAL", nil, 0)
		st.ReverseHitCnt++
		return
	}

	// ② 持有强化标记：选择以伤害来源为中心半径 1.0 内至多 5 名我方单位，造成 550/650 预计算物理伤害
	type candOp struct {
		op   *operator
		dist float64
		idx  int
	}
	var cands []candOp
	if e.sim != nil && e.sim.ops != nil {
		for idx, op := range *e.sim.ops {
			if op == nil || !op.alive() {
				continue
			}
			d := math.Hypot(op.cell[0]-src.cell[0], op.cell[1]-src.cell[1])
			if d <= act4MainMuvegRevRange+1e-9 {
				cands = append(cands, candOp{op: op, dist: d, idx: idx})
			}
		}
	} else {
		cands = append(cands, candOp{op: src, dist: 0, idx: 0})
	}
	sort.Slice(cands, func(i, j int) bool {
		if math.Abs(cands[i].dist-cands[j].dist) > 1e-9 {
			return cands[i].dist < cands[j].dist
		}
		return cands[i].idx < cands[j].idx
	})
	limit := act4MainMuvegRevMaxTarget
	if len(cands) < limit {
		limit = len(cands)
	}
	for i := 0; i < limit; i++ {
		op := cands[i].op
		dmg := resolveDamage(highVal, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
		op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
	}
	st.ReverseAoeCnt++
}

func (act4MainMobsBattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	if op == nil || ctx == nil {
		return
	}
	cs := ensureAct4MainMobsCtx(ctx)
	for e, st := range cs.Enemies {
		if e == nil || st == nil || !isAct4MainMobMuwiz(e.spec.EnemyID) {
			continue
		}
		if st.LockTarget == op {
			st.LockActive = false
			st.LockRem = 0
			st.LockTickAccum = 0
			st.LockTarget = nil
			st.LockCD = act4MainMuwizLockCD
		}
		act4MainMobReleaseMuwizSteal(st, op)
	}
}

func (act4MainMobsBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil || !isAct4MainMobTarget(e.spec.EnemyID) {
		return
	}
	cs := ensureAct4MainMobsCtx(ctx)
	st := getOrInitAct4MainMobState(cs, e)

	switch {
	case isAct4MainMobMufly(e.spec.EnemyID):
		// 死亡爆炸：延迟 1.0s 对半径 1.25 内所有我方单位造成 100%/200%/300% ATK 物理伤害
		if !e.leaked && !st.BoomQueued {
			scale := 1.0
			switch st.FlyStage {
			case 1:
				scale = 2.0
			case 2:
				scale = 3.0
			}
			st.BoomQueued = true
			st.LastBoomScale = scale
			cs.PendingBooms = append(cs.PendingBooms, &act4MainDelayedBoom{
				Pos:    e.position,
				Radius: act4MainMuflyBoomRadius,
				RawATK: e.atk() * scale,
				Rem:    act4MainMuflyBoomDelay,
				Stage:  st.FlyStage,
			})
		}

	case isAct4MainMobMucow(e.spec.EnemyID):
		// “里霍”：被击倒后在自身及周围 8 格可用地块中召唤 1 个<泄漏源>
		if !e.leaked && st.DeadSummonCount < act4MainMucowDeadSummonMax {
			center := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			offsets := [][2]int{
				{0, 0},
				{1, 0}, {-1, 0}, {0, 1}, {0, -1},
				{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
			}
			for _, off := range offsets {
				cand := [2]int{center[0] + off[0], center[1] + off[1]}
				if act4MainMobCellCanSpawnMurad(ctx, cs, cand) {
					if act4MainMobSpawnMurad(ctx, cand) != nil {
						st.DeadSummonCount++
					}
					break
				}
			}
		}

	case isAct4MainMobMuwiz(e.spec.EnemyID):
		// 乌萨斯战争术师死亡/撤退时释放所有已偷取的攻击力
		st.LockActive = false
		st.LockTarget = nil
		act4MainMobReleaseMuwizSteal(st, nil)
	}
}

func (act4MainMobsBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureAct4MainMobsCtx(ctx)
	syncAct4MainRiftsFromMainCtx(ctx, cs)

	// 1. 结算实验样本A-000 延迟自爆
	if len(cs.PendingBooms) > 0 {
		kept := cs.PendingBooms[:0]
		for _, b := range cs.PendingBooms {
			b.Rem -= dt
			if b.Rem <= 1e-9 {
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-b.Pos[0], op.cell[1]-b.Pos[1]) <= b.Radius+1e-9 {
							dmg := resolveDamage(b.RawATK, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
						}
					}
				}
				cs.BoomResolvedCount++
				continue
			}
			kept = append(kept, b)
		}
		cs.PendingBooms = kept
	}

	// 2. 结算三生花延迟普攻
	if len(cs.PendingAtks) > 0 {
		kept := cs.PendingAtks[:0]
		for _, a := range cs.PendingAtks {
			a.Rem -= dt
			if a.Rem <= 1e-9 {
				if a.Target != nil && a.Target.alive() {
					dmg := resolveDamage(a.RawATK, "PHYSICAL", 1.0, a.Target.defense(), a.Target.res(), a.Target.dodgeVs("PHYSICAL"))
					a.Target.takeWithMeta(dmg, "PHYSICAL", nil, 0)
				}
				continue
			}
			kept = append(kept, a)
		}
		cs.PendingAtks = kept
	}

	if ctx.enemies == nil {
		return
	}

	// 3. 逐敌推进（使用快照长度，避免召唤新敌时迭代越界）
	n := len(*ctx.enemies)
	for i := 0; i < n; i++ {
		e := (*ctx.enemies)[i]
		if e == nil || !e.alive() || e.leaked || e.offMap || !isAct4MainMobTarget(e.spec.EnemyID) {
			continue
		}
		st := getOrInitAct4MainMobState(cs, e)
		id := e.spec.EnemyID

		// 3a. 自动检测附近存活<泄漏源>的脉冲影响（适用于 F-009 / 破石草 / 三生花 / 乌萨斯战争术师）
		if isAct4MainMobMuinf(id) || isAct4MainMobMudia(id) || isAct4MainMobMuveg(id) || isAct4MainMobMuwiz(id) {
			if st.PollutCooldown > 0 {
				st.PollutCooldown = math.Max(0, st.PollutCooldown-dt)
			}
			if st.PollutCooldown <= 0 {
				if murad, dist := act4MainMobFindNearestMurad(ctx, e, nil); murad != nil && dist <= act4MainMuradPollutRange+1e-9 {
					TriggerAct4MainMuradPollut(ctx, e, t)
					st.PollutCooldown = act4MainMuradPollutCadence
				}
			}
		}

		// 3b. 按敌人族执行专项逻辑
		switch {
		case isAct4MainMobMumag(id):
			// 异种菌 / 血色异种菌：ChargeRift (init=5, cd=10, dur=15, sp=1/s, def=+200%)
			if st.ChargeRiftActive {
				if !act4MainMobCanCast(e) || e.silenceTimer > 0 || st.ChargeRiftTarget == nil || st.ChargeRiftTarget.SP >= st.ChargeRiftTarget.MaxSP {
					st.ChargeRiftActive = false
					st.ChargeRiftTarget = nil
					st.ChargeRiftRem = 0
					st.ChargeRiftTick = 0
					st.ChargeRiftCD = act4MainMumagCD
					break
				}
				st.ChargeRiftRem -= dt
				st.ChargeRiftTick += dt
				for st.ChargeRiftTick >= 1.0-1e-9 {
					st.ChargeRiftTick -= 1.0
					st.ChargeRiftTarget.SP = math.Min(st.ChargeRiftTarget.MaxSP, st.ChargeRiftTarget.SP+act4MainMumagSPPerSec)
					if st.ChargeRiftTarget.SP >= st.ChargeRiftTarget.MaxSP-1e-9 {
						st.ChargeRiftTarget.SP = st.ChargeRiftTarget.MaxSP
						st.ChargeRiftTarget.SpawnedCount++
						act4MainMobSpawnMurad(ctx, st.ChargeRiftTarget.Cell)
						st.ChargeRiftActive = false
						st.ChargeRiftTarget = nil
						st.ChargeRiftRem = 0
						st.ChargeRiftTick = 0
						st.ChargeRiftCD = act4MainMumagCD
						break
					}
				}
				if st.ChargeRiftActive && st.ChargeRiftRem <= 1e-9 {
					st.ChargeRiftActive = false
					st.ChargeRiftTarget = nil
					st.ChargeRiftRem = 0
					st.ChargeRiftTick = 0
					st.ChargeRiftCD = act4MainMumagCD
				}
			} else {
				if st.ChargeRiftCD > 0 {
					st.ChargeRiftCD = math.Max(0, st.ChargeRiftCD-dt)
				}
				if st.ChargeRiftCD <= 0 && act4MainMobCanCast(e) && e.silenceTimer <= 0 {
					rng := e.spec.AttackRange
					if rng <= 0 {
						rng = act4MainMumagRange
					}
					var bestRift *act4MainRiftMarker
					bestDist := math.MaxFloat64
					for _, rm := range cs.Rifts {
						if rm == nil || rm.SP >= rm.MaxSP-1e-9 {
							continue
						}
						d := math.Hypot(float64(rm.Cell[0])-e.position[0], float64(rm.Cell[1])-e.position[1])
						if d > rng+1e-9 {
							continue
						}
						if bestRift == nil || rm.Taunt > bestRift.Taunt || (rm.Taunt == bestRift.Taunt && d < bestDist-1e-9) {
							bestRift = rm
							bestDist = d
						}
					}
					if bestRift != nil {
						st.ChargeRiftActive = true
						st.ChargeRiftTarget = bestRift
						st.ChargeRiftRem = act4MainMumagDuration
						st.ChargeRiftTick = 0
						st.ChargeRiftCasts++
						cs.LastSkillUsed[e] = act4MainSkillChargeRift
					}
				}
			}

		case isAct4MainMobMufly(id):
			// 实验样本A-000：经过半径 0.25 内未标记的<泄漏源>时标记并触发 Charge（不可沉默，至多 2 次）
			if st.FlyStage < 2 && act4MainMobCanCast(e) {
				if murad, dist := act4MainMobFindNearestMurad(ctx, e, st.MarkedMurads); murad != nil && dist <= act4MainMuflyReachRadius+1e-9 {
					st.MarkedMurads[murad] = true
					st.FlyStage++
					st.ChargeCastCnt++
					cs.LastSkillUsed[e] = act4MainSkillCharge
				}
			}

		case isAct4MainMobMuveg(id):
			// 三生花：强化标记计时衰减
			if st.EnhancedRem > 0 {
				st.EnhancedRem = math.Max(0, st.EnhancedRem-dt)
			}

		case isAct4MainMobMubag(id):
			// “鲁塞尔卡”：每 1.0s 对半径 1.6 内我方单位造成 100% ATK 法术伤害（无视迷彩）
			st.AoeTickAccum += dt
			for st.AoeTickAccum >= act4MainMubagAoeInterval-1e-9 {
				st.AoeTickAccum -= act4MainMubagAoeInterval
				st.AoePulseCount++
				if ctx.ops != nil {
					raw := e.atk() * act4MainMubagAoeAtkScale
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= act4MainMubagAoeRadius+1e-9 {
							dmg := resolveDamage(raw, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
							op.takeWithMeta(dmg, "MAGIC", nil, 0)
						}
					}
				}
			}

			// “鲁塞尔卡”：技能 AtkUp (汲取, init=0, cd=15, duration=11s, 10.5s 强杀泄漏源)
			if st.AtkUpActive {
				if !act4MainMobCanCast(e) || st.AtkUpTarget == nil || !st.AtkUpTarget.alive() || st.AtkUpTarget.leaked || st.AtkUpTarget.offMap {
					// 目标提前退场或自身被硬控：立即打断技能
					st.AtkUpActive = false
					st.AtkUpTarget = nil
					st.AtkUpElapsed = 0
					st.AtkUpTickAccum = 0
					st.AtkUpKilledMurad = false
					st.AtkUpCD = act4MainMubagAtkUpCD
					break
				}
				st.AtkUpElapsed += dt
				if st.AtkUpElapsed <= act4MainMubagAtkUpKillTime+1e-9 {
					st.AtkUpTickAccum += dt
					for st.AtkUpTickAccum >= 1.0-1e-9 {
						st.AtkUpTickAccum -= 1.0
						if st.AtkUpTarget.alive() && st.AtkUpStacks < act4MainMubagAtkUpMaxStacks {
							st.AtkUpStacks++
						}
					}
				}
				if !st.AtkUpKilledMurad && st.AtkUpElapsed >= act4MainMubagAtkUpKillTime-1e-9 {
					st.AtkUpKilledMurad = true
					// 强制击杀该<泄漏源>（标记已完成，避免触发我方 SP 奖励/缺口）
					if mst, ok := getEnemyActState[act4MainEnemyState](st.AtkUpTarget, act4MainID); ok && mst != nil {
						mst.MuradCompleted = true
					}
					st.AtkUpTarget.invincible = false
					st.AtkUpTarget.hp = 0
				}
				if st.AtkUpElapsed >= act4MainMubagAtkUpDuration-1e-9 {
					st.AtkUpActive = false
					st.AtkUpTarget = nil
					st.AtkUpElapsed = 0
					st.AtkUpTickAccum = 0
					st.AtkUpKilledMurad = false
					st.AtkUpCD = act4MainMubagAtkUpCD
				}
			} else {
				if st.AtkUpCD > 0 {
					st.AtkUpCD = math.Max(0, st.AtkUpCD-dt)
				}
				if st.AtkUpCD <= 0 && act4MainMobCanCast(e) && e.silenceTimer <= 0 {
					if murad, dist := act4MainMobFindNearestMurad(ctx, e, nil); murad != nil && dist <= act4MainMubagReachRadius+1e-9 {
						st.AtkUpActive = true
						st.AtkUpTarget = murad
						st.AtkUpElapsed = 0
						st.AtkUpTickAccum = 0
						st.AtkUpKilledMurad = false
						cs.LastSkillUsed[e] = act4MainSkillAtkUp
					}
				}
			}

		case isAct4MainMobMuwiz(id):
			// 乌萨斯战争术师 _2 专属技能 Leave (撤退, init=120s)：到期强制退场且不扣生命
			if id == act4MainMobMuwiz2 && !st.LeftBySkill {
				st.LeaveTimer -= dt
				if st.LeaveTimer <= 1e-9 {
					st.LeftBySkill = true
					st.LockActive = false
					st.LockTarget = nil
					act4MainMobReleaseMuwizSteal(st, nil)
					e.spec.LifeCost = 0
					e.invincible = false
					e.hp = 0
					e.offMap = true
					cs.LastSkillUsed[e] = act4MainSkillLeave
					continue
				}
			}

			// 技能 LockDamage (聚焦, init=15, cd=15, duration=7s, 40% ATK 法伤/s + 偷取至多 50 ATK, 上限 2050, 保留 1 ATK)
			if st.LockActive {
				if !act4MainMobCanCast(e) || e.silenceTimer > 0 || st.LockTarget == nil || !st.LockTarget.alive() {
					st.LockActive = false
					st.LockRem = 0
					st.LockTickAccum = 0
					st.LockTarget = nil
					st.LockCD = act4MainMuwizLockCD
					break
				}
				st.LockRem -= dt
				st.LockTickAccum += dt
				for st.LockTickAccum >= 1.0-1e-9 {
					st.LockTickAccum -= 1.0
					target := st.LockTarget
					if target == nil || !target.alive() {
						break
					}
					raw := e.atk() * act4MainMuwizLockAtkScale
					dmg := resolveDamage(raw, "MAGIC", 1.0, target.defense(), target.res(), target.dodgeVs("MAGIC"))
					hpBefore := target.hp
					target.takeWithMeta(dmg, "MAGIC", nil, 0)
					if target.alive() && st.LockTarget == target && hpBefore-target.hp > 0 && st.TotalStolenATK < act4MainMuwizStealMax {
						curOpAtk := target.atk()
						maxFromOp := math.Max(0, curOpAtk-1.0)
						room := act4MainMuwizStealMax - st.TotalStolenATK
						steal := math.Min(act4MainMuwizStealPerHit, math.Min(maxFromOp, room))
						if steal > 0 && target.spec.ATK > 0 {
							pct := steal / target.spec.ATK
							target.infectionAtkPct -= pct
							target.auraAtkPct -= pct
							st.StolenByOp[target] += steal
							st.TotalStolenATK += steal
						}
					}
				}
				if st.LockRem <= 1e-9 {
					st.LockActive = false
					st.LockRem = 0
					st.LockTickAccum = 0
					st.LockTarget = nil
					st.LockCD = act4MainMuwizLockCD
				}
			} else {
				if st.LockCD > 0 {
					st.LockCD = math.Max(0, st.LockCD-dt)
				}
				if st.LockCD <= 0 && act4MainMobCanCast(e) && e.silenceTimer <= 0 && ctx.ops != nil {
					rng := e.spec.AttackRange
					if rng <= 0 {
						rng = act4MainMuwizRange
					}
					// LockDamage ignores blocking and applies normal priority in range.
					var bestOp *operator
					for _, op := range *ctx.ops {
						if op == nil || !CanEnemySelectOperator(nil, op, selAbility, op.blockCamo, t) {
							continue
						}
						if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rng && (bestOp == nil || higherEnemyPriority(op, bestOp)) {
							bestOp = op
						}
					}
					if bestOp != nil {
						st.LockActive = true
						st.LockTarget = bestOp
						st.LockRem = act4MainMuwizLockDuration
						st.LockTickAccum = 0
						cs.LastSkillUsed[e] = act4MainSkillLockDamage
					}
				}
			}
		}
	}
}
