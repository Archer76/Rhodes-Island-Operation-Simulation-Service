package main

import (
	"math"

	"rios-sim/timing"
)

// enemy_act2mainss_mobs.go 实现主线第十五章「离解复合」(act2mainss) 其余 12 名特有敌人（7 个家族）
// 的完整确定性运行时机制（零近似）：
//   1. enemy_10072_mpprhd (侵入式调用)
//      — 非首要目标(LifeCost=0)、静态刚体、无敌/不死/不可阻挡/不普攻；全图最多存在 1 个；
//        支持四项指令：
//        · GrabBegin (指令：抓取)：抓取预设待部署敌人进入携行态并向目标格移动
//        · GrabEnd   (指令：部署)：抵达目标格时若目标格已被占且待部署敌人非飞行单位则部署失败并触发 Angry；
//          否则部署敌人（弱化节点直接注册为弱化节点装置；术师结晶落高地转为静态装置态）
//        · Click     (指令：激活)：场上存在未激活的弱化节点(trap_227_mpweak)时优先前往激活(PrtsRem=20s)；
//          若抵达前已被我方抢先激活(PlayerRem>0)则激活失败并触发 Angry
//        · Angry     (指令？恼怒)：GrabEnd 或 Click 失败时触发，记录恼怒计数并停顿 1.0s
//   2. enemy_10075_mpwrj / enemy_10075_mpwrj_2 (无忧货运帮手 / 防爆货运帮手)
//      — 飞行、静态刚体、不普攻；
//        技能 Boom (init=0, cd=0)：攻击范围(r=1.5)内存在非飞行我方单位时触发，对半径 1.5 内所有非飞行我方单位
//        造成 100% ATK 近战途径法术伤害，随后强制击杀自身。
//   3. enemy_10077_mpbarr / enemy_10077_mpbarr_2 (内测版自助出餐终端 / 自助出餐终端原型机)
//      — 地面近战物理；
//        技能 Spawn (init=3.0, cd=5.0)：在自身所在地块中心向下偏移 0.05 处，以自身后续步行路径（忽略停驻点）
//        召唤 1 个 enemy_10073_mpcar (迷茫的修理小助手) 或 enemy_10073_mpcar_2 (失控的修理小助手)。
//   4. enemy_10079_mpmage / enemy_10079_mpmage_2 (稳定态萨卡兹术师结晶 / 活性态萨卡兹术师结晶)
//      — 地面远程法术（不对空）；
//        技能 StopCost (init=5.0, cd=5.0, 仅触发一次)：发射 0.8s 后抵达的锁链弹道，持续 30s (projectile_life_time)
//        封锁我方部署费用自然回复(回复速度变为 0)；施法/持续期间被沉默或死亡退场则立即解除，解锁时费用冷却归零(+1 DP)。
//   5. enemy_10080_mpiced / enemy_10080_mpiced_2 (静滞虚幻·α / 静滞虚幻·β)
//      — 飞行、静态刚体、不普攻；
//        技能 CardBoom (init=5.0, cd=5.0, 发射后不再触发)：向待部署区投弹，抵达后以源石封印
//        当前不在场、未被封印且未处于再部署冷却中的「部署费用最高 > 最右侧」1 名干员 20s (duration=20)，
//        封印期间经 ActivityDeployValidator 禁止部署。
//   6. enemy_10081_mpplai / enemy_10081_mpplai_2 (转译基底·α / 转译基底·β)
//      — 原始形态：不攻击、取消受到的伤害、失衡及晕眩/沉睡/冻结/浮空/恐惧免疫；
//        满足首个条件时耗 2.0s 不可逆变身（仅一次）：
//        · 累计受 4 次物理伤害 (Passive.phy_max_count=4) -> ChangeToB (寻仇者/复仇者形态):
//          MaxHP+4000, ATK+500, DEF+250, RES+20, SPD-0.55, BAT+1.3, Weight+1, 近战物理；
//          HP<50% 时 ATK +100% (_α) / +180% (_β) (Mode_Fuchou_Anger.atk)
//        · 累计受 4 次法术伤害 (Passive.magic_max_count=4) -> ChangeToC (特战术师/组长形态):
//          MaxHP+2000, ATK+300, DEF+200, RES+30, SPD-0.4, BAT+3.0, Weight+1, 远程法术同时攻击 2 目标
//        · 被阻挡 -> ChangeToD (幽灵形态): 无属性变化、无法被阻挡、不攻击
//   7. enemy_3009_mpprss (EYESOFPRIESTESS)
//      — 演出用飞行单位、非首要目标(LifeCost=0)、无敌/不可阻挡/不攻击；
//        按 Effect.first_trigger_interval=48s 与 Effect.interval=60s 周期性触发演出特效。

const act2MainMobsID = "act2mainss_mobs"

const (
	// 主线第 15 章目标敌人 ID
	act2MainMobMpprhd  = "enemy_10072_mpprhd"
	act2MainMobMpcata  = "enemy_10074_mpcata"
	act2MainMobMpcata2 = "enemy_10074_mpcata_2"
	act2MainMobMpwrj   = "enemy_10075_mpwrj"
	act2MainMobMpwrj2  = "enemy_10075_mpwrj_2"
	act2MainMobMpgrou  = "enemy_10076_mpgrou"
	act2MainMobMpgrou2 = "enemy_10076_mpgrou_2"
	act2MainMobMpbarr  = "enemy_10077_mpbarr"
	act2MainMobMpbarr2 = "enemy_10077_mpbarr_2"
	act2MainMobMprein  = "enemy_10078_mprein"
	act2MainMobMprein2 = "enemy_10078_mprein_2"
	act2MainMobMpmage  = "enemy_10079_mpmage"
	act2MainMobMpmage2 = "enemy_10079_mpmage_2"
	act2MainMobMpiced  = "enemy_10080_mpiced"
	act2MainMobMpiced2 = "enemy_10080_mpiced_2"
	act2MainMobMpplai  = "enemy_10081_mpplai"
	act2MainMobMpplai2 = "enemy_10081_mpplai_2"
	act2MainMobMpprss  = "enemy_3009_mpprss"

	// 联动召唤物 ID
	act2MainMobMpcar  = "enemy_10073_mpcar"
	act2MainMobMpcar2 = "enemy_10073_mpcar_2"

	// 技能与黑板键常量（对齐 enemy_database.json）
	act2MainSkillGrabBegin = "GrabBegin"
	act2MainSkillGrabEnd   = "GrabEnd"
	act2MainSkillClick     = "Click"
	act2MainSkillAngry     = "Angry"
	act2MainSkillBoom      = "Boom"
	act2MainSkillSpawn     = "Spawn"
	act2MainSkillStopCost  = "StopCost"
	act2MainSkillCardBoom  = "CardBoom"
	act2MainSkillChangeToB = "ChangeToB"
	act2MainSkillChangeToC = "ChangeToC"
	act2MainSkillChangeToD = "ChangeToD"

	act2MainBBPhyMaxCount       = "Passive.phy_max_count"
	act2MainBBMagicMaxCount     = "Passive.magic_max_count"
	act2MainBBFuchouAngerAtk    = "Mode_Fuchou_Anger.atk"
	act2MainBBEffectFirstInt    = "Effect.first_trigger_interval"
	act2MainBBEffectInterval    = "Effect.interval"
	act2MainStopCostFlightSec   = 0.8
	act2MainStopCostLifeSec     = 30.0
	act2MainCardBoomFlightSec   = 1.0
	act2MainCardBoomDurationSec = 20.0
	act2MainMpplaiMorphSec      = 2.0
)

type act2MainMpplaiForm int

const (
	mpplaiFormOriginal act2MainMpplaiForm = iota
	mpplaiFormFuchou                      // ChangeToB: 寻仇者 / 复仇者
	mpplaiFormShushi                      // ChangeToC: 特战术师 / 特战术师组长
	mpplaiFormYouling                     // ChangeToD: 幽灵
)

func init() {
	registerActivityBattleHook(act2MainMobsBattleHook{})
}

func isAct2MainMobMpprhd(id string) bool { return id == act2MainMobMpprhd }
func isAct2MainMobMpcata(id string) bool {
	return id == act2MainMobMpcata || id == act2MainMobMpcata2
}
func isAct2MainMobMpwrj(id string) bool { return id == act2MainMobMpwrj || id == act2MainMobMpwrj2 }
func isAct2MainMobMpgrou(id string) bool {
	return id == act2MainMobMpgrou || id == act2MainMobMpgrou2
}
func isAct2MainMobMpbarr(id string) bool {
	return id == act2MainMobMpbarr || id == act2MainMobMpbarr2
}
func isAct2MainMobMprein(id string) bool {
	return id == act2MainMobMprein || id == act2MainMobMprein2
}
func isAct2MainMobMpmage(id string) bool {
	return id == act2MainMobMpmage || id == act2MainMobMpmage2
}
func isAct2MainMobMpiced(id string) bool {
	return id == act2MainMobMpiced || id == act2MainMobMpiced2
}
func isAct2MainMobMpplai(id string) bool {
	return id == act2MainMobMpplai || id == act2MainMobMpplai2
}
func isAct2MainMobMpprss(id string) bool { return id == act2MainMobMpprss }

func isAct2MainMobTarget(id string) bool {
	return isAct2MainMobMpprhd(id) ||
		isAct2MainMobMpwrj(id) ||
		isAct2MainMobMpgrou(id) ||
		isAct2MainMobMpbarr(id) ||
		isAct2MainMobMprein(id) ||
		isAct2MainMobMpmage(id) ||
		isAct2MainMobMpiced(id) ||
		isAct2MainMobMpplai(id) ||
		isAct2MainMobMpprss(id)
}

// act2MainGrabOrder 表示侵入式调用 (enemy_10072_mpprhd) 的一次抓取-部署指令。
type act2MainGrabOrder struct {
	passenger  *enemy
	TargetCell [2]int
	HighGround bool
	IsWeakNode bool
	Spawn      SpawnSpec
}

type act2MainMobState struct {
	// 1. 侵入式调用 (10072_mpprhd)
	ActiveGrab    *act2MainGrabOrder
	ActiveClick   *act2MainWeakNode
	GrabCount     int
	DeployCount   int
	ClickCount    int
	AngryCount    int
	AngryRem      float64
	LastSkillUsed string

	// 2. 无忧/防爆货运帮手 (10075_mpwrj / _2)
	BoomTriggered bool

	// 3. 自助出餐终端 (10077_mpbarr / _2)
	SpawnCD    float64
	SpawnCount int

	// 4. 萨卡兹术师结晶 (10079_mpmage / _2)
	StopCostCD        float64
	StopCostFired     bool
	StopCostFlying    bool
	StopCostFlightRem float64
	StopCostActive    bool
	StopCostActiveRem float64
	StopCostSilenced  bool

	// 5. 静滞虚幻 (10080_mpiced / _2)
	CardBoomCD        float64
	CardBoomFired     bool
	CardBoomFlying    bool
	CardBoomFlightRem float64
	CardBoomExploded  bool
	SealedCharID      string

	// 6. 转译基底 (10081_mpplai / _2)
	Form          act2MainMpplaiForm
	PendingForm   act2MainMpplaiForm
	Morphing      bool
	MorphRem      float64
	PhyHitCount   int
	MagicHitCount int
	SavedImm      map[string]bool

	// 7. EYESOFPRIESTESS (3009_mpprss)
	EffectNextRem      float64
	EffectInterval     float64
	EffectTriggerCount int
	LastEffectTime     float64
}

type act2MainMobsCtxState struct {
	Enemies        map[*enemy]*act2MainMobState
	PendingGrabs   []act2MainGrabOrder
	SealedCards    map[string]float64 // char_id -> remaining seal duration (s)
	SealedCells    map[[2]int]bool    // 被“寒灾回响”/“风雪中的影子”亡语封印的地块
	CostLockActive bool
}

func ensureAct2MainMobsCtx(ctx *simCtx) *act2MainMobsCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[act2MainMobsCtxState](ctx, act2MainMobsID); ok && cs != nil {
		if cs.SealedCells == nil {
			cs.SealedCells = map[[2]int]bool{}
		}
		return cs
	}
	cs := &act2MainMobsCtxState{
		Enemies:     map[*enemy]*act2MainMobState{},
		SealedCards: map[string]float64{},
		SealedCells: map[[2]int]bool{},
	}
	setCtxActState(ctx, act2MainMobsID, cs)
	return cs
}

// sealAct2MainCards 一次性源石封印待部署区中部署费用最高 > 最右侧的至多 count 名干员 duration 秒，
// 并同步将锁卡窗口写入 Verdict.CardSealWindows 供 BossStrategy 算子消费。
func sealAct2MainCards(ctx *simCtx, count int, duration float64) []string {
	if ctx == nil || count <= 0 || duration <= 0 {
		return nil
	}
	cs := ensureAct2MainMobsCtx(ctx)
	var sealed []string
	now := 0.0
	if ctx.time != nil {
		now = *ctx.time
	}
	for i := 0; i < count; i++ {
		cid := act2MainMobPickCardBoomTarget(ctx, cs)
		if cid == "" {
			break
		}
		cs.SealedCards[cid] = duration
		sealed = append(sealed, cid)
		if ctx.verdict != nil && ctx.objs != nil {
			opName := cid
			for _, op := range *ctx.objs {
				if op != nil && op.spec.CharID == cid && op.spec.Name != "" {
					opName = op.spec.Name
					break
				}
			}
			ctx.verdict.CardSealWindows = append(ctx.verdict.CardSealWindows, CardSealWindow{
				Operator: opName,
				Start:    now,
				End:      now + duration,
			})
		}
	}
	return sealed
}

// QueueAct2MainMpprhdGrab 向侵入式调用队列追加一条抓取部署指令（GrabBegin -> GrabEnd）。
func QueueAct2MainMpprhdGrab(ctx *simCtx, order act2MainGrabOrder) {
	cs := ensureAct2MainMobsCtx(ctx)
	if cs == nil {
		return
	}
	cs.PendingGrabs = append(cs.PendingGrabs, order)
}

func getOrInitAct2MainMobState(cs *act2MainMobsCtxState, e *enemy) *act2MainMobState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &act2MainMobState{}
	id := e.spec.EnemyID
	switch {
	case isAct2MainMobMpbarr(id):
		st.SpawnCD = 3.0 // initCooldown=3, cooldown=5
	case isAct2MainMobMpmage(id):
		st.StopCostCD = 5.0 // initCooldown=5
	case isAct2MainMobMpiced(id):
		st.CardBoomCD = 5.0 // initCooldown=5
	case isAct2MainMobMpplai(id):
		st.Form = mpplaiFormOriginal
	case isAct2MainMobMpprss(id):
		st.EffectNextRem = 48.0 // Effect.first_trigger_interval
		st.EffectInterval = 60.0
	}
	cs.Enemies[e] = st
	return st
}

// act2MainMobIsStaticDeviceCandidate 判断侵入式调用将其部署到高地时是否转为静态装置态。
// PRTS 完整名单：冰镇/加热饮料机、“寒灾回响”/“风雪中的影子”、稳定/活性态萨卡兹术师结晶。
func act2MainMobIsStaticDeviceCandidate(enemyID string) bool {
	return isAct2MainMobMpmage(enemyID) || isAct2MainMobMpcata(enemyID) || isAct2MainMobMpgrou(enemyID)
}

// act2MainMobCellOccupied 检查目标格是否已被存活我方干员占据。
func act2MainMobCellOccupied(ctx *simCtx, cell [2]int) bool {
	if ctx == nil || ctx.ops == nil {
		return false
	}
	for _, op := range *ctx.ops {
		if op == nil || !op.alive() {
			continue
		}
		oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		if oc == cell {
			return true
		}
	}
	return false
}

// act2MainMobCanCast 判断常规地面敌人是否因硬控无法施法。
func act2MainMobCanCast(e *enemy) bool {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	if e.stunTimer > 0 || e.downedTimer > 0 || e.frozen() || e.sleepTimer > 0 || e.levitateTimer > 0 {
		return false
	}
	return true
}

// act2MainMobInheritWalkLegs 从母体当前路径构造忽略停驻点（wait）的步行路径。
func act2MainMobInheritWalkLegs(e *enemy, spawnPos [2]float64) []LegSpec {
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

// act2MainMobSpawnRepairCar 在自助出餐终端脚下偏移 (0, -0.05) 召唤修理小助手。
func act2MainMobSpawnRepairCar(ctx *simCtx, parent *enemy) *enemy {
	if ctx == nil || ctx.enemies == nil || parent == nil {
		return nil
	}
	spawnPos := [2]float64{math.Round(parent.position[0]), math.Round(parent.position[1]) - 0.05}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++

	var sp SpawnSpec
	if parent.spec.EnemyID == act2MainMobMpbarr2 {
		sp = SpawnSpec{
			Name:       "失控的修理小助手",
			EnemyID:    act2MainMobMpcar2,
			HP:         2500,
			ATK:        360,
			DEF:        200,
			RES:        25,
			MoveSpeed:  1.9,
			Interval:   2.0,
			DamageType: "PHYSICAL",
			Weight:     1,
			LifeCost:   1,
			Legs:       act2MainMobInheritWalkLegs(parent, spawnPos),
		}
	} else {
		sp = SpawnSpec{
			Name:       "迷茫的修理小助手",
			EnemyID:    act2MainMobMpcar,
			HP:         2000,
			ATK:        300,
			DEF:        200,
			RES:        25,
			MoveSpeed:  1.9,
			Interval:   2.0,
			DamageType: "PHYSICAL",
			Weight:     1,
			LifeCost:   1,
			Legs:       act2MainMobInheritWalkLegs(parent, spawnPos),
		}
	}
	ne := newEnemy(sp, idx, spawnPos, ctx)
	*ctx.enemies = append(*ctx.enemies, ne)
	return ne
}

// act2MainMobPickCardBoomTarget 选出当前待部署区（不在场、未封印、未在再部署冷却中）
// 部署费用最高、同费最右侧（objs 中下标最大）的干员 CharID。
func act2MainMobPickCardBoomTarget(ctx *simCtx, cs *act2MainMobsCtxState) string {
	if ctx == nil || ctx.objs == nil || cs == nil {
		return ""
	}
	bestChar := ""
	bestCost := -1
	bestIdx := -1
	for i, op := range *ctx.objs {
		if op == nil || op.spec.CharID == "" {
			continue
		}
		cid := op.spec.CharID
		// 已在场则跳过
		if ctx.onField != nil {
			if cur, ok := ctx.onField[cid]; ok && cur != nil && cur.alive() {
				continue
			}
		} else if op.alive() {
			continue
		}
		// 已被封印则跳过
		if rem, sealed := cs.SealedCards[cid]; sealed && rem > 0 {
			continue
		}
		// 处于再部署冷却中则跳过
		if ctx.lastLeft != nil && ctx.frame != nil {
			if last, left := ctx.lastLeft[cid]; left && op.spec.RedeployTime > 0 {
				var cd timing.Deadline
				cd.Set(last, op.spec.RedeployTime)
				if !cd.Due(int64(*ctx.frame)) {
					continue
				}
			}
		}
		cost := op.spec.DeployCost
		if cost > bestCost || (cost == bestCost && i > bestIdx) {
			bestCost = cost
			bestIdx = i
			bestChar = cid
		}
	}
	return bestChar
}

// act2MainMobApplyMpplaiForm 在 2.0s 变身结束时正式应用目标形态属性与机制。
func act2MainMobApplyMpplaiForm(e *enemy, st *act2MainMobState) {
	if e == nil || st == nil {
		return
	}
	// 恢复原始形态临时写入的异常免疫
	if st.SavedImm != nil {
		e.spec.Immunities = st.SavedImm
		st.SavedImm = nil
	} else {
		e.spec.Immunities = nil
	}
	st.Morphing = false
	st.MorphRem = 0
	st.Form = st.PendingForm

	switch st.Form {
	case mpplaiFormFuchou:
		// ChangeToB: Mode_Fuchou_Passive
		// max_hp +4000, atk +500, def +250, res +20, move_speed -0.55, base_attack_time +1.3, mass_level +1
		e.spec.HP += 4000.0
		e.hp += 4000.0
		if e.spec.MoveSpeed <= 0 {
			e.spec.MoveSpeed = 1.0
		}
		e.spec.MoveSpeed = math.Max(0.1, e.spec.MoveSpeed-0.55)
		if e.spec.Interval <= 0 {
			e.spec.Interval = 1.0
		}
		e.spec.Interval += 1.3
		e.spec.AttackRange = 0
		e.spec.ApplyWay = "MELEE"
		e.spec.DamageType = "PHYSICAL"
		st.LastSkillUsed = act2MainSkillChangeToB

	case mpplaiFormShushi:
		// ChangeToC: Mode_Shushi_Passive
		// max_hp +2000, atk +300, def +200, res +30, move_speed -0.4, base_attack_time +3.0, mass_level +1
		e.spec.HP += 2000.0
		e.hp += 2000.0
		if e.spec.MoveSpeed <= 0 {
			e.spec.MoveSpeed = 1.0
		}
		e.spec.MoveSpeed = math.Max(0.1, e.spec.MoveSpeed-0.4)
		if e.spec.Interval <= 0 {
			e.spec.Interval = 1.0
		}
		e.spec.Interval += 3.0
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.4
		}
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "MAGIC"
		st.LastSkillUsed = act2MainSkillChangeToC

	case mpplaiFormYouling:
		// ChangeToD: Mode_Youling_Passive (无属性变化；无法被阻挡)
		e.spec.Unblockable = true
		releaseEnemyBlock(e)
		st.LastSkillUsed = act2MainSkillChangeToD
	}
}

func act2MainMobStartMpplaiMorph(e *enemy, st *act2MainMobState, target act2MainMpplaiForm) {
	if e == nil || st == nil || st.Form != mpplaiFormOriginal || st.Morphing {
		return
	}
	st.Morphing = true
	st.PendingForm = target
	st.MorphRem = act2MainMpplaiMorphSec
}

type act2MainMobsBattleHook struct{}

func (act2MainMobsBattleHook) ActivityID() string { return act2MainMobsID }

func (act2MainMobsBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	ensureAct2MainMobsCtx(ctx)
}

func (act2MainMobsBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	// Keep the scheduled unit and its index. While carried it cannot move,
	// attack or be selected. GrabEnd resumes its original route exactly once.
	if main, ok := getCtxActState[act2MainCtxState](e.sim, act2MainID); ok && main != nil {
		if target, found := main.Grabs[e.index]; found && target.EnemyID == e.spec.EnemyID {
			e.offMap, e.routePaused = true, true
			QueueAct2MainMpprhdGrab(e.sim, act2MainGrabOrder{TargetCell: target.Cell, HighGround: target.HighGround, IsWeakNode: target.EnemyID == "enemy_10082_mpweak", Spawn: e.spec, passenger: e})
		}
	}
	if !isAct2MainMobTarget(e.spec.EnemyID) {
		return
	}
	cs := ensureAct2MainMobsCtx(e.sim)
	st := getOrInitAct2MainMobState(cs, e)
	switch {
	case isAct2MainMobMpprhd(e.spec.EnemyID):
		e.invincible = true
		e.spec.IsFlying = true
		e.spec.Unblockable = true
		if len(e.spec.RawSources) == 0 && e.spec.LifeCost == 0 {
			e.spec.NotCountInTotal = true
		}
		// 场上最多仅存在 1 个侵入式调用：重复召唤体立即退场
		if e.sim.enemies != nil {
			for _, other := range *e.sim.enemies {
				if other != nil && other != e && other.alive() && !other.offMap && isAct2MainMobMpprhd(other.spec.EnemyID) {
					e.hp = 0
					e.offMap = true
					break
				}
			}
		}

	case isAct2MainMobMpwrj(e.spec.EnemyID):
		e.spec.IsFlying = true
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.5
		}

	case isAct2MainMobMpgrou(e.spec.EnemyID), isAct2MainMobMpmage(e.spec.EnemyID):
		e.spec.DamageType = "MAGIC"

	case isAct2MainMobMpiced(e.spec.EnemyID):
		e.spec.IsFlying = true

	case isAct2MainMobMpplai(e.spec.EnemyID):
		// 原始形态：失衡免疫，免疫晕眩/沉睡/寒冷/冻结/浮空/恐惧
		saved := make(map[string]bool, len(e.spec.Immunities))
		for k, v := range e.spec.Immunities {
			saved[k] = v
		}
		st.SavedImm = saved
		if e.spec.Immunities == nil {
			e.spec.Immunities = map[string]bool{}
		}
		e.spec.Immunities["stunImmune"] = true
		e.spec.Immunities["sleepImmune"] = true
		e.spec.Immunities["frozenImmune"] = true
		e.spec.Immunities["levitateImmune"] = true
		e.spec.Immunities["fearedImmune"] = true
		e.spec.Immunities["unmovableImmune"] = true

	case isAct2MainMobMpprss(e.spec.EnemyID):
		e.invincible = true
		e.spec.IsFlying = true
		e.spec.Unblockable = true
		if len(e.spec.RawSources) == 0 && e.spec.LifeCost == 0 {
			e.spec.NotCountInTotal = true
		}
	}
}

func (act2MainMobsBattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	if ctx == nil || op == nil || op.spec.CharID == "" {
		return ActivityDeployDecision{}
	}
	cs, ok := getCtxActState[act2MainMobsCtxState](ctx, act2MainMobsID)
	if !ok || cs == nil {
		return ActivityDeployDecision{}
	}
	if rem, sealed := cs.SealedCards[op.spec.CharID]; sealed && rem > 0 {
		return ActivityDeployDecision{
			RejectReason:    "源石封印(静滞虚幻/拟态机械)",
			DeferAutoDeploy: true,
		}
	}
	if cs.SealedCells[cell] {
		return ActivityDeployDecision{RejectReason: "封印的地面(风雪中的影子)"}
	}
	return ActivityDeployDecision{}
}

func (act2MainMobsBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil || e.sim == nil || !isAct2MainMobMpprhd(e.spec.EnemyID) {
		return false
	}
	cs := ensureAct2MainMobsCtx(e.sim)
	st := getOrInitAct2MainMobState(cs, e)
	if st.AngryRem > 0 {
		return true
	}
	var target [2]float64
	hasTarget := false
	if st.ActiveClick != nil {
		target = [2]float64{float64(st.ActiveClick.Cell[0]), float64(st.ActiveClick.Cell[1])}
		hasTarget = true
	} else if st.ActiveGrab != nil {
		target = [2]float64{float64(st.ActiveGrab.TargetCell[0]), float64(st.ActiveGrab.TargetCell[1])}
		hasTarget = true
	}
	if !hasTarget {
		return false
	}
	spd := e.spec.MoveSpeed
	if spd <= 0 {
		spd = 1.4
	}
	dx := target[0] - e.position[0]
	dy := target[1] - e.position[1]
	dist := math.Hypot(dx, dy)
	step := spd * dt
	if dist <= step || dist <= 1e-9 {
		e.position = target
	} else {
		e.position[0] += (dx / dist) * step
		e.position[1] += (dy / dist) * step
	}
	return true
}

func (act2MainMobsBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isAct2MainMobTarget(e.spec.EnemyID) {
		return 1.0
	}
	cs := ensureAct2MainMobsCtx(e.sim)
	st := getOrInitAct2MainMobState(cs, e)
	if isAct2MainMobMpplai(e.spec.EnemyID) && st.Morphing {
		return 0.0
	}
	if isAct2MainMobMpprhd(e.spec.EnemyID) && st.AngryRem > 0 {
		return 0.0
	}
	return 1.0
}

func (act2MainMobsBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || e.sim == nil || !isAct2MainMobMpplai(e.spec.EnemyID) {
		return 0, 0, 0, 0
	}
	cs := ensureAct2MainMobsCtx(e.sim)
	st := getOrInitAct2MainMobState(cs, e)
	switch st.Form {
	case mpplaiFormFuchou:
		// Mode_Fuchou_Passive: atk +500, def +250, res +20, mass_level +1
		atkDelta += 500.0
		defDelta += 250.0
		resDelta += 20.0
		weightDelta += 1.0
		// Mode_Fuchou_Anger.atk: HP < 50% 时攻击力 +100% (_α) / +180% (_β)
		if e.spec.HP > 0 && e.hp < e.spec.HP*0.5 {
			angerMul := 1.0
			if e.spec.EnemyID == act2MainMobMpplai2 {
				angerMul = 1.8
			}
			atkDelta += (e.spec.ATK + 500.0) * angerMul
		}
	case mpplaiFormShushi:
		// Mode_Shushi_Passive: atk +300, def +200, res +30, mass_level +1
		atkDelta += 300.0
		defDelta += 200.0
		resDelta += 30.0
		weightDelta += 1.0
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (act2MainMobsBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || !isAct2MainMobTarget(e.spec.EnemyID) {
		return true
	}
	switch {
	case isAct2MainMobMpprhd(e.spec.EnemyID),
		isAct2MainMobMpwrj(e.spec.EnemyID),
		isAct2MainMobMpiced(e.spec.EnemyID),
		isAct2MainMobMpprss(e.spec.EnemyID):
		return false
	case isAct2MainMobMpplai(e.spec.EnemyID):
		if e.sim != nil {
			cs := ensureAct2MainMobsCtx(e.sim)
			st := getOrInitAct2MainMobState(cs, e)
			if st.Morphing || st.Form == mpplaiFormOriginal || st.Form == mpplaiFormYouling {
				return false
			}
		}
	}
	return true
}

func (act2MainMobsBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || !isAct2MainMobTarget(e.spec.EnemyID) {
		return false
	}
	switch {
	case isAct2MainMobMpprhd(e.spec.EnemyID),
		isAct2MainMobMpwrj(e.spec.EnemyID),
		isAct2MainMobMpiced(e.spec.EnemyID),
		isAct2MainMobMpprss(e.spec.EnemyID):
		return true

	case isAct2MainMobMprein(e.spec.EnemyID):
		// 固化/活性源石巨像：普攻对主目标及目标半径 1.5 范围内所有存活我方单位造成 100% ATK 物理溅射伤害
		if op == nil {
			return true
		}
		center := op.cell
		atkVal := e.atk()
		for _, tgt := range ops {
			if tgt == nil || !tgt.alive() {
				continue
			}
			if tgt == op || math.Hypot(tgt.cell[0]-center[0], tgt.cell[1]-center[1]) <= 1.5+1e-9 {
				dmg := resolveDamage(atkVal, "PHYSICAL", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("PHYSICAL"))
				tgt.takeWithMeta(dmg, "PHYSICAL", nil, 0)
			}
		}
		return true

	case isAct2MainMobMpplai(e.spec.EnemyID):
		if e.sim == nil {
			return true
		}
		cs := ensureAct2MainMobsCtx(e.sim)
		st := getOrInitAct2MainMobState(cs, e)
		if st.Morphing || st.Form == mpplaiFormOriginal || st.Form == mpplaiFormYouling {
			return true
		}
		if st.Form == mpplaiFormShushi {
			// 特战术师形态：远程法术攻击，同时攻击至多 2 个射程内我方目标
			if op == nil {
				return true
			}
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 2.4
			}
			targets := []*operator{op}
			for _, cand := range ops {
				if len(targets) >= 2 {
					break
				}
				if cand == nil || !cand.alive() || cand == op {
					continue
				}
				if math.Hypot(cand.cell[0]-e.position[0], cand.cell[1]-e.position[1]) <= rng+1e-9 {
					targets = append(targets, cand)
				}
			}
			for _, tgt := range targets {
				dmg := resolveDamage(e.atk(), "MAGIC", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("MAGIC"))
				tgt.takeWithMeta(dmg, "MAGIC", nil, 0)
			}
			return true
		}
	}
	return false
}

func (act2MainMobsBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	switch {
	case isAct2MainMobMpprhd(e.spec.EnemyID), isAct2MainMobMpprss(e.spec.EnemyID):
		return 0

	case isAct2MainMobMpplai(e.spec.EnemyID):
		if e.sim == nil {
			return amount
		}
		cs := ensureAct2MainMobsCtx(e.sim)
		st := getOrInitAct2MainMobState(cs, e)
		if st.Form == mpplaiFormOriginal {
			// 原始形态：取消伤害并记录物理/法术受击次数
			if !st.Morphing {
				switch canonicalDamageType(dmgType) {
				case "PHYSICAL":
					st.PhyHitCount++
					if st.PhyHitCount >= 4 {
						act2MainMobStartMpplaiMorph(e, st, mpplaiFormFuchou)
					}
				case "MAGIC":
					st.MagicHitCount++
					if st.MagicHitCount >= 4 {
						act2MainMobStartMpplaiMorph(e, st, mpplaiFormShushi)
					}
				}
			}
			return 0
		}
	}
	return amount
}

func (act2MainMobsBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	// 无额外扣血后回调；所有受击触发均在 FilterEnemyDamageTyped 精确结算。
}

func (act2MainMobsBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	if isAct2MainMobMpmage(e.spec.EnemyID) {
		cs := ensureAct2MainMobsCtx(ctx)
		st := getOrInitAct2MainMobState(cs, e)
		st.StopCostFlying = false
		st.StopCostFlightRem = 0
		st.StopCostActive = false
		st.StopCostActiveRem = 0
		return
	}
	if isAct2MainMobMpgrou(e.spec.EnemyID) && e.silenceTimer <= 0 {
		// “寒灾回响”/“风雪中的影子”未被沉默时死亡：若所在地块可部署，清除格上所有我方单位并永久封印该地块
		cell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		deployable := true
		if mainCS, ok := getCtxActState[act2MainCtxState](ctx, act2MainID); ok && mainCS != nil && len(mainCS.DeployableCells) > 0 {
			deployable = mainCS.DeployableCells[cell]
		}
		if deployable {
			cs := ensureAct2MainMobsCtx(ctx)
			cs.SealedCells[cell] = true
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
					if oc == cell {
						op.take(op.hp + 999999.0)
					}
				}
			}
		}
	}
}

func (act2MainMobsBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs := ensureAct2MainMobsCtx(ctx)

	// 1. 递减待部署区源石封印计时（静滞虚幻 CardBoom）
	for cid, rem := range cs.SealedCards {
		rem -= dt
		if rem <= 0 {
			delete(cs.SealedCards, cid)
		} else {
			cs.SealedCards[cid] = rem
		}
	}

	if ctx.enemies == nil {
		return
	}

	anyStopCostActive := false

	// 2. 逐敌推进（使用当前切片长度快照，避免本帧新召唤体被同帧重复 tick）
	n := len(*ctx.enemies)
	for i := 0; i < n; i++ {
		e := (*ctx.enemies)[i]
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if !isAct2MainMobTarget(e.spec.EnemyID) {
			continue
		}
		st := getOrInitAct2MainMobState(cs, e)

		switch {
		case isAct2MainMobMpprhd(e.spec.EnemyID):
			// 1. 侵入式调用：Angry -> Click -> GrabBegin / GrabEnd
			if st.AngryRem > 0 {
				st.AngryRem = math.Max(0, st.AngryRem-dt)
				continue
			}
			// 优先检查场上是否存在可激活的弱化节点 (trap_227_mpweak) -> 插入 Click 指令
			if st.ActiveClick == nil {
				if mainCS, ok := getCtxActState[act2MainCtxState](ctx, act2MainID); ok && mainCS != nil {
					for _, node := range mainCS.WeakNodes {
						if node != nil && node.PlayerRem <= 0 && node.PrtsRem <= 0 {
							st.ActiveClick = node
							break
						}
					}
				}
			}
			if st.ActiveClick != nil {
				tx, ty := float64(st.ActiveClick.Cell[0]), float64(st.ActiveClick.Cell[1])
				if math.Hypot(e.position[0]-tx, e.position[1]-ty) <= 0.15 {
					if st.ActiveClick.PlayerRem > 0 {
						// 被我方抢先激活 -> Angry
						st.AngryCount++
						st.AngryRem = 1.0
						st.LastSkillUsed = act2MainSkillAngry
					} else {
						// Click 激活弱化节点 (PRTS 20s)
						st.ActiveClick.PrtsRem = 20.0
						st.ClickCount++
						st.LastSkillUsed = act2MainSkillClick
					}
					st.ActiveClick = nil
				}
				continue
			}
			// 若无 Click 任务且存在待抓取指令 -> GrabBegin
			if st.ActiveGrab == nil && len(cs.PendingGrabs) > 0 {
				ord := cs.PendingGrabs[0]
				cs.PendingGrabs = cs.PendingGrabs[1:]
				st.ActiveGrab = &ord
				st.GrabCount++
				st.LastSkillUsed = act2MainSkillGrabBegin
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "mpprhd_grab", Who: ord.Spawn.EnemyID})
				}
			}
			if st.ActiveGrab != nil {
				tx, ty := float64(st.ActiveGrab.TargetCell[0]), float64(st.ActiveGrab.TargetCell[1])
				if math.Hypot(e.position[0]-tx, e.position[1]-ty) <= 0.15 {
					ord := *st.ActiveGrab
					st.ActiveGrab = nil
					// GrabEnd: 若目标格被占据且待部署敌人非飞行单位 -> 部署失败并 Angry
					failed := !ord.Spawn.IsFlying && act2MainMobCellOccupied(ctx, ord.TargetCell)
					if p := ord.passenger; p != nil && (failed || ord.IsWeakNode) {
						p.hp = 0
						p.costAwarded = true
						p.routePaused = false
					}
					if ctx.verdict != nil {
						kind := "mpprhd_drop"
						if failed {
							kind = "mpprhd_angry"
						}
						ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: kind, Who: ord.Spawn.EnemyID})
					}
					if failed {
						st.AngryCount++
						st.AngryRem = 1.0
						st.LastSkillUsed = act2MainSkillAngry
					} else if ord.IsWeakNode {
						mainCS, ok := getCtxActState[act2MainCtxState](ctx, act2MainID)
						if !ok || mainCS == nil {
							mainCS = &act2MainCtxState{
								Enabled:     true,
								PrtsTimeout: 420.0,
								OpDefDebuff: map[*operator]float64{},
								OpResDebuff: map[*operator]float64{},
							}
							setCtxActState(ctx, act2MainID, mainCS)
						}
						mainCS.WeakNodes = append(mainCS.WeakNodes, &act2MainWeakNode{Cell: ord.TargetCell})
						st.DeployCount++
						st.LastSkillUsed = act2MainSkillGrabEnd
					} else {
						sp := ord.Spawn
						pos := [2]float64{float64(ord.TargetCell[0]), float64(ord.TargetCell[1])}
						if ord.HighGround && act2MainMobIsStaticDeviceCandidate(sp.EnemyID) {
							// 高地静态装置形态：嘲讽 -1、重量 0、不可移动
							sp.TauntLevel = -1
							sp.Weight = 0
							sp.MoveSpeed = 0
						}
						if len(sp.Legs) == 0 || sp.MoveSpeed == 0 {
							sp.MoveSpeed = 0
							sp.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}
						}
						if p := ord.passenger; p != nil {
							p.position = pos
							p.offMap, p.routePaused = false, false
							p.spec.TauntLevel, p.spec.Weight, p.spec.MoveSpeed, p.spec.Legs = sp.TauntLevel, sp.Weight, sp.MoveSpeed, sp.Legs
						} else {
							ne := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
							ctx.nextEnemyIndex++
							*ctx.enemies = append(*ctx.enemies, ne)
						}
						st.DeployCount++
						st.LastSkillUsed = act2MainSkillGrabEnd
					}
				}
			}

		case isAct2MainMobMpwrj(e.spec.EnemyID):
			// 2. 无忧/防爆货运帮手：Boom (init=0, cd=0)
			if st.BoomTriggered || ctx.ops == nil {
				continue
			}
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 1.5
			}
			var targets []*operator
			for _, op := range *ctx.ops {
				if op == nil || !op.alive() {
					continue
				}
				if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rng+1e-9 {
					targets = append(targets, op)
				}
			}
			if len(targets) > 0 {
				st.BoomTriggered = true
				st.LastSkillUsed = act2MainSkillBoom
				for _, tgt := range targets {
					dmg := resolveDamage(e.atk(), "MAGIC", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("MAGIC"))
					tgt.takeWithMeta(dmg, "MAGIC", nil, 0)
				}
				// 成功攻击后强制击杀自身
				e.hp = 0
				e.deathTime = t
			}

		case isAct2MainMobMpbarr(e.spec.EnemyID):
			// 3. 自助出餐终端：Spawn (init=3.0, cd=5.0)
			if !act2MainMobCanCast(e) {
				continue
			}
			st.SpawnCD -= dt
			if st.SpawnCD <= 1e-9 {
				st.SpawnCD += 5.0
				if st.SpawnCD < 0 {
					st.SpawnCD = 5.0
				}
				act2MainMobSpawnRepairCar(ctx, e)
				st.SpawnCount++
				st.LastSkillUsed = act2MainSkillSpawn
			}

		case isAct2MainMobMpmage(e.spec.EnemyID):
			// 4. 萨卡兹术师结晶：StopCost (init=5.0, 仅触发一次, 飞行 0.8s, 持续 30s, 可沉默打断)
			if e.silenceTimer > 0 {
				if st.StopCostFlying || st.StopCostActive {
					st.StopCostFlying = false
					st.StopCostFlightRem = 0
					st.StopCostActive = false
					st.StopCostActiveRem = 0
					st.StopCostSilenced = true
				}
				continue
			}
			if !st.StopCostFired {
				if act2MainMobCanCast(e) {
					st.StopCostCD -= dt
					if st.StopCostCD <= 1e-9 {
						st.StopCostFired = true
						st.StopCostFlying = true
						st.StopCostFlightRem = act2MainStopCostFlightSec
						st.LastSkillUsed = act2MainSkillStopCost
					}
				}
			} else if st.StopCostFlying {
				st.StopCostFlightRem -= dt
				if st.StopCostFlightRem <= 1e-9 {
					st.StopCostFlying = false
					st.StopCostActive = true
					st.StopCostActiveRem = act2MainStopCostLifeSec
				}
			} else if st.StopCostActive {
				st.StopCostActiveRem -= dt
				if st.StopCostActiveRem <= 1e-9 {
					st.StopCostActive = false
					st.StopCostActiveRem = 0
				}
			}
			if st.StopCostActive {
				anyStopCostActive = true
			}

		case isAct2MainMobMpiced(e.spec.EnemyID):
			// 5. 静滞虚幻：CardBoom (init=5.0, 仅触发一次, 飞行后封印待部署区最高费>最右侧干员 20s)
			if !st.CardBoomFired {
				if act2MainMobCanCast(e) {
					st.CardBoomCD -= dt
					if st.CardBoomCD <= 1e-9 {
						st.CardBoomFired = true
						st.CardBoomFlying = true
						st.CardBoomFlightRem = act2MainCardBoomFlightSec
						st.LastSkillUsed = act2MainSkillCardBoom
					}
				}
			} else if st.CardBoomFlying {
				st.CardBoomFlightRem -= dt
				if st.CardBoomFlightRem <= 1e-9 {
					st.CardBoomFlying = false
					st.CardBoomExploded = true
					if sealed := sealAct2MainCards(ctx, 1, act2MainCardBoomDurationSec); len(sealed) > 0 {
						st.SealedCharID = sealed[0]
					}
				}
			}

		case isAct2MainMobMpplai(e.spec.EnemyID):
			// 6. 转译基底：被阻挡触发 ChangeToD；2.0s 变身倒计时
			if st.Form == mpplaiFormOriginal && !st.Morphing && e.blockedBy != nil {
				act2MainMobStartMpplaiMorph(e, st, mpplaiFormYouling)
			}
			if st.Morphing {
				st.MorphRem -= dt
				if st.MorphRem <= 1e-9 {
					act2MainMobApplyMpplaiForm(e, st)
				}
			}

		case isAct2MainMobMpprss(e.spec.EnemyID):
			// 7. EYESOFPRIESTESS：Effect.first_trigger_interval=48s, Effect.interval=60s
			st.EffectNextRem -= dt
			for st.EffectNextRem <= 1e-9 {
				st.EffectTriggerCount++
				st.LastEffectTime = t
				st.EffectNextRem += st.EffectInterval
			}
		}
	}

	// 3. 结算 StopCost 费用自然回复封锁
	if anyStopCostActive {
		cs.CostLockActive = true
		if ctx.cost != nil {
			costTime := 1.0
			if ctx.spec != nil && ctx.spec.CostTime > 0 {
				costTime = ctx.spec.CostTime
			}
			*ctx.cost = math.Max(0, *ctx.cost-(dt/costTime))
		}
	} else if cs.CostLockActive {
		// 锁链解除：当前费用点冷却归零，立即增加 1 点部署费用
		cs.CostLockActive = false
		if ctx.cost != nil {
			nextCost := *ctx.cost + 1.0
			if ctx.spec != nil && ctx.spec.CostMax > 0 {
				nextCost = math.Min(ctx.spec.CostMax, nextCost)
			}
			*ctx.cost = nextCost
		}
	}
}
