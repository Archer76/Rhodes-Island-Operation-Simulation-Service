package main

import (
	"math"
	"strings"
)

// enemy_act3mainss_mobs.go 实现主线第十六章「反常光谱」(act3mainss) 全部 18 名特有敌人（10 个家族）
// 的确定性运行时机制（零近似），并与矿工游击队 (enemy_3010_mcreep) 形成完整联动：
//
//  1. enemy_10120_uaghst / enemy_10120_uaghst_2 (集团军潜行兵 / 集团军幽灵兵)
//     — 无法被阻挡；不攻击我方干员，仅攻击范围内的矿工游击队；BlockMcreep(r=0.9/+0.1, cnt=1)。
//  2. enemy_10121_uasnip / enemy_10121_uasnip_2 (集团军机动弩手 / 集团军精锐弩手)
//     — 被阻挡时近战 100% 物伤；未被阻挡时远程 250% 物伤 (ExtraPowerListener.attack@atk_scale_2=2.5)；
//       每 0.1s 检测周围半径 1.5 (radius_1) 内是否存在我方单位或矿工游击队，存在时被干扰无法远程攻击；
//       受<指挥官指令>影响时干扰半径缩小为 0.5 (radius_2)。
//  3. enemy_10122_uacann / enemy_10122_uacann_2 (集团军轻型火炮 / 集团军重型火炮)
//     — 远程普攻命中主目标时对半径 1.0 (projectile_range) 内所有非飞行单位造成 100% ATK 物伤（无视迷彩），
//       并在主目标位置生成持续 3.0s (projectile_life_time)、半径 1.5 的【燃烧区域】，
//       每秒对区域内所有非飞行我方单位与矿工游击队造成 100 / 150 点预计算法术持续伤害（可叠加、无视迷彩）；
//       受<指挥官指令>影响时优先攻击矿工游击队。
//  4. enemy_10123_uareap / enemy_10123_uareap_2 (破城者 / 破城者·Ⅱ型)
//     — 占用 3 个阻挡数；BlockMcreep(r=0.9/+0.1, cnt=3)；
//       技能「轰炸」(SkyProjectile, init=5s, cd=10s, atk_scale=0.7)：攻击范围 1.7 内存在非飞行目标时，
//       发射 3 枚（受<指挥官指令>时 6 枚）导弹，优先选择不同目标，每枚碰撞半径 1.1 造成 70% ATK 物伤（无视迷彩）。
//       注：enemy_database.json 中 uareap_2 的 AttackParam/KillBonusAura 为未启用的模板残留键，按 PRTS 实装口径仅执行上述机制。
//  5. enemy_10124_uashld / enemy_10124_uashld_2 (集团军盾卫 / 集团军中坚盾卫)
//     — 嘲讽等级 +1；未被阻挡时仅攻击矿工游击队；BlockMcreep(r=0.9/+0.1, cnt=3)；
//       受<指挥官指令>影响时受到的物理与法术伤害 -40% (ExtraPower.damage_resistance=0.4)。
//  6. enemy_10125_uacomd / enemy_10125_uacomd_2 (集团军前线指挥员 / 集团军核心指挥官)
//     — 在场时为全场地面集团军敌人提供<指挥官指令>光环；未被阻挡时仅攻击矿工游击队；BlockMcreep(r=0.9/+0.1, cnt=1)。
//  7. enemy_10126_rkbomb / enemy_10126_rkbomb_2 (异质源石虫 / 异质源石虫·α)
//     — 出场获得 10% MaxHP 特殊屏障 (Shield.init_shield_hp_ratio=0.1)，仅吸收来自矿工游击队的物理伤害；
//       屏障存在期间：① 嘲讽等级 +1；② 受到非矿工游击队的物理/法术伤害 -50% (damage_resistance=0.5)；
//       ③ 受到有来源伤害时反伤来源 200 点法术伤害 (Shield.value=200，无视迷彩)，若反伤失败或未造成伤害则本次不减伤；
//       屏障击破后 (M1Start) 永久失去上述能力；BlockMcreep(r=0.9/+0.1, cnt=1)。
//  8. enemy_10127_rkmbst / enemy_10127_rkmbst_2 (异质裂兽 / 异质裂兽·α)
//     — 出场获得 5% MaxHP 特殊屏障 (M0Shield.init_shield_hp_ratio=0.05)，仅吸收来自矿工游击队的物理伤害；
//       屏障存在期间：① 嘲讽等级 +1、攻击速度 +100 (attack_speed=100)、免疫恐惧与沉睡；
//       ② 受到非矿工游击队的物理/法术伤害 -50% (damage_resistance=0.5)；
//       屏障击破后 (M1Start) 永久失去上述能力；BlockMcreep(r=0.9/+0.1, cnt=3)。
//  9. enemy_10128_fearpj (“惘核”)
//     — 飞行单位、不可阻挡、静态刚体；普通攻击弹道碰撞半径 1.0 对范围内非飞行我方单位与矿工游击队造成 100% ATK 法术伤害（无视迷彩），
//       并使命中的矿工游击队获得持续时间无限的恐惧（缴械、停止驱散污染、每秒 200 真实伤害，每 0.5s 检测满血解除）；
//       攻击完成后若自身未处于晕眩/冻结/浮空/沉睡状态则强制自毁。
//       注：enemy_database.json 中的 M0Shield/CrazyBonus/BlockMcreep 为未启用模板残留键，按 PRTS 实装口径不生效。
// 10. enemy_3011_dyegrd (“皇帝的利刃”，折戟者)
//     — 无法被阻挡，仅攻击范围内的矿工游击队；
//       DelayBloodDot：出场 75s 后获得永久自缚 (flagSelfBind)，此后每秒对自身造成 5% MaxHP 真实伤害；
//       技能「坍缩恐惧」(AOE, init=10s, cd=10s, range=2.0, damage_scale=2.0)：对攻击范围内 1 名矿工游击队及其半径 2.0 内所有非飞行我方单位造成 200% ATK 物理伤害。

const act3MainMobsID = "act3mainss_mobs"

const (
	// 主线第 16 章全部 18 名目标敌人 ID（10 个家族）
	act3MainMobUaghst  = "enemy_10120_uaghst"   // 集团军潜行兵
	act3MainMobUaghst2 = "enemy_10120_uaghst_2" // 集团军幽灵兵
	act3MainMobUasnip  = "enemy_10121_uasnip"   // 集团军机动弩手
	act3MainMobUasnip2 = "enemy_10121_uasnip_2" // 集团军精锐弩手
	act3MainMobUacann  = "enemy_10122_uacann"   // 集团军轻型火炮
	act3MainMobUacann2 = "enemy_10122_uacann_2" // 集团军重型火炮
	act3MainMobUareap  = "enemy_10123_uareap"   // 破城者
	act3MainMobUareap2 = "enemy_10123_uareap_2" // 破城者·Ⅱ型
	act3MainMobUashld  = "enemy_10124_uashld"   // 集团军盾卫
	act3MainMobUashld2 = "enemy_10124_uashld_2" // 集团军中坚盾卫
	act3MainMobUacomd  = "enemy_10125_uacomd"   // 集团军前线指挥员
	act3MainMobUacomd2 = "enemy_10125_uacomd_2" // 集团军核心指挥官
	act3MainMobRkbomb  = "enemy_10126_rkbomb"   // 异质源石虫
	act3MainMobRkbomb2 = "enemy_10126_rkbomb_2" // 异质源石虫·α
	act3MainMobRkmbst  = "enemy_10127_rkmbst"   // 异质裂兽
	act3MainMobRkmbst2 = "enemy_10127_rkmbst_2" // 异质裂兽·α
	act3MainMobFearpj  = "enemy_10128_fearpj"   // “惘核”
	act3MainMobDyegrd  = "enemy_3011_dyegrd"    // “皇帝的利刃”，折戟者

	// 联动友方中立单位：矿工游击队
	act3MainMobMcreep = "enemy_3010_mcreep"
)

func init() {
	registerActivityBattleHook(act3MainMobsBattleHook{})
}

func isAct3MainMobUaghst(id string) bool {
	return id == act3MainMobUaghst || id == act3MainMobUaghst2
}

func isAct3MainMobUasnip(id string) bool {
	return id == act3MainMobUasnip || id == act3MainMobUasnip2
}

func isAct3MainMobUacann(id string) bool {
	return id == act3MainMobUacann || id == act3MainMobUacann2
}

func isAct3MainMobUareap(id string) bool {
	return id == act3MainMobUareap || id == act3MainMobUareap2
}

func isAct3MainMobUashld(id string) bool {
	return id == act3MainMobUashld || id == act3MainMobUashld2
}

func isAct3MainMobUacomd(id string) bool {
	return id == act3MainMobUacomd || id == act3MainMobUacomd2
}

func isAct3MainMobRkbomb(id string) bool {
	return id == act3MainMobRkbomb || id == act3MainMobRkbomb2
}

func isAct3MainMobRkmbst(id string) bool {
	return id == act3MainMobRkmbst || id == act3MainMobRkmbst2
}

func isAct3MainMobFearpj(id string) bool {
	return id == act3MainMobFearpj
}

func isAct3MainMobDyegrd(id string) bool {
	return id == act3MainMobDyegrd
}

func isAct3MainMobMcreep(id string) bool {
	return id == act3MainMobMcreep
}

func isAct3MainMobUrsusArmy(id string) bool {
	return isAct3MainMobUaghst(id) ||
		isAct3MainMobUasnip(id) ||
		isAct3MainMobUacann(id) ||
		isAct3MainMobUareap(id) ||
		isAct3MainMobUashld(id)
}

func isAct3MainMobTracked(id string) bool {
	return isAct3MainMobUaghst(id) ||
		isAct3MainMobUasnip(id) ||
		isAct3MainMobUacann(id) ||
		isAct3MainMobUareap(id) ||
		isAct3MainMobUashld(id) ||
		isAct3MainMobUacomd(id) ||
		isAct3MainMobRkbomb(id) ||
		isAct3MainMobRkmbst(id) ||
		isAct3MainMobFearpj(id) ||
		isAct3MainMobDyegrd(id) ||
		isAct3MainMobMcreep(id)
}

func act3MainBlockMcreepCap(id string) int {
	switch {
	case isAct3MainMobUaghst(id), isAct3MainMobUacomd(id), isAct3MainMobRkbomb(id):
		return 1
	case isAct3MainMobUareap(id), isAct3MainMobUashld(id), isAct3MainMobRkmbst(id):
		return 3
	default:
		return 0
	}
}

type act3MainBurnZone struct {
	Pos       [2]float64
	Radius    float64 // 1.5
	Remaining float64 // 3.0s
	DPS       float64 // 100 or 150
	TickAccum float64
}

type act3MainMobState struct {
	// BlockMcreep 交战状态
	EngagedMcreep []*enemy // 敌方单位当前交战中的矿工游击队
	McreepTarget  *enemy   // 矿工游击队当前交战中的敌方单位
	McreepAtkCD   float64  // 矿工游击队普攻计时器
	EnemyMcreepCD float64  // 敌方单位对矿工游击队独立普攻计时器

	// 矿工游击队 (enemy_3010_mcreep) 恐惧与治疗状态
	McreepInfiniteFear bool
	McreepFearDmgAccum float64
	McreepFearChkAccum float64
	McreepHealAccum    float64

	// 集团军机动/精锐弩手 (10121) 干扰状态
	SnipInterfered  bool
	SnipCheckAccum  float64
	SnipInterfereCD float64

	// 集团军轻型/重型火炮 (10122) 指挥官指令优先打矿工计时器
	CannonMcreepCD float64

	// 破城者 / 破城者·Ⅱ型 (10123) 轰炸技能
	ReapSkillCD float64

	// 异质源石虫 (10126) / 异质裂兽 (10127) 特殊屏障状态
	HasSpecialShield   bool
	SpecialShieldHP    float64
	SpecialShieldMaxHP float64
	ShieldTauntApplied bool
	ShieldImmApplied   bool
	PrevSleepImmune    bool
	PrevFearedImmune   bool

	// 惘核 (10128) 自毁计时/标记
	FearpjSelfDestructed bool
	FearpjMcreepCD       float64

	// 折戟者 (3011) DelayBloodDot 与 坍缩恐惧
	DyegrdElapsed   float64
	DyegrdSelfBound bool
	DyegrdDotAccum  float64
	DyegrdAoeCD     float64
	DyegrdMcreepAtk float64
}

type act3MainMobsCtxState struct {
	Enemies   map[*enemy]*act3MainMobState
	BurnZones []*act3MainBurnZone
}

func ensureAct3MainMobsCtx(ctx *simCtx) *act3MainMobsCtxState {
	if ctx == nil {
		return nil
	}
	if cs, ok := getCtxActState[act3MainMobsCtxState](ctx, act3MainMobsID); ok && cs != nil {
		return cs
	}
	cs := &act3MainMobsCtxState{
		Enemies: map[*enemy]*act3MainMobState{},
	}
	setCtxActState(ctx, act3MainMobsID, cs)
	return cs
}

func getOrInitAct3MainMobState(cs *act3MainMobsCtxState, e *enemy) *act3MainMobState {
	if cs == nil || e == nil {
		return nil
	}
	if st, ok := cs.Enemies[e]; ok && st != nil {
		return st
	}
	st := &act3MainMobState{}
	id := e.spec.EnemyID
	switch {
	case isAct3MainMobUaghst(id):
		e.spec.Unblockable = true
	case isAct3MainMobUareap(id):
		st.ReapSkillCD = 5.0 // initCooldown = 5
	case isAct3MainMobUashld(id):
		e.tauntDelta += 1.0
	case isAct3MainMobRkbomb(id):
		maxShield := e.spec.HP * 0.10
		if maxShield <= 0 {
			maxShield = 1
		}
		st.HasSpecialShield = true
		st.SpecialShieldHP = maxShield
		st.SpecialShieldMaxHP = maxShield
		e.tauntDelta += 1.0
		st.ShieldTauntApplied = true
	case isAct3MainMobRkmbst(id):
		maxShield := e.spec.HP * 0.05
		if maxShield <= 0 {
			maxShield = 1
		}
		st.HasSpecialShield = true
		st.SpecialShieldHP = maxShield
		st.SpecialShieldMaxHP = maxShield
		e.tauntDelta += 1.0
		st.ShieldTauntApplied = true
		if e.spec.Immunities == nil {
			e.spec.Immunities = map[string]bool{}
		}
		st.PrevSleepImmune = e.spec.Immunities["sleepImmune"]
		st.PrevFearedImmune = e.spec.Immunities["fearedImmune"]
		e.spec.Immunities["sleepImmune"] = true
		e.spec.Immunities["fearedImmune"] = true
		st.ShieldImmApplied = true
	case isAct3MainMobFearpj(id):
		e.spec.IsFlying = true
		e.spec.Unblockable = true
	case isAct3MainMobDyegrd(id):
		e.spec.Unblockable = true
		st.DyegrdAoeCD = 10.0 // initCooldown = 10
	case isAct3MainMobMcreep(id):
		e.friendlyNeutral = true
		e.spec.Unblockable = true
		e.tauntDelta -= 1.0
	}
	cs.Enemies[e] = st
	return st
}

// act3MainHasCommanderOrder 返回当前战场是否存在存活在场的集团军指挥官 (10125/_2)。
func act3MainHasCommanderOrder(ctx *simCtx) bool {
	if ctx == nil || ctx.enemies == nil {
		return false
	}
	for _, cand := range *ctx.enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if isAct3MainMobUacomd(cand.spec.EnemyID) {
			return true
		}
	}
	return false
}

// act3MainBreakSpecialShield 击破异质源石虫/异质裂兽的特殊屏障并剥离屏障附带能力。
func act3MainBreakSpecialShield(e *enemy, st *act3MainMobState) {
	if e == nil || st == nil || !st.HasSpecialShield {
		return
	}
	st.HasSpecialShield = false
	st.SpecialShieldHP = 0
	if st.ShieldTauntApplied {
		e.tauntDelta -= 1.0
		st.ShieldTauntApplied = false
	}
	if st.ShieldImmApplied && e.spec.Immunities != nil {
		e.spec.Immunities["sleepImmune"] = st.PrevSleepImmune
		e.spec.Immunities["fearedImmune"] = st.PrevFearedImmune
		st.ShieldImmApplied = false
	}
}

// act3MainDamageEnemyFromMcreep 结算来自矿工游击队的物理攻击（可消耗异质敌人特殊屏障）。
func act3MainDamageEnemyFromMcreep(cs *act3MainMobsCtxState, mcreep, target *enemy, t float64) {
	if cs == nil || mcreep == nil || target == nil || !target.alive() {
		return
	}
	tst := getOrInitAct3MainMobState(cs, target)
	rawAtk := mcreep.atk()
	if rawAtk <= 0 {
		rawAtk = 500
	}
	physDmg := resolveDamage(rawAtk, "PHYSICAL", 1.0, target.def(), target.res(), 0)

	// 异质源石虫 / 异质裂兽：特殊屏障仅吸收来自矿工游击队的物理伤害
	if tst != nil && tst.HasSpecialShield && (isAct3MainMobRkbomb(target.spec.EnemyID) || isAct3MainMobRkmbst(target.spec.EnemyID)) {
		// 异质源石虫屏障存在时反伤来源 200 法术伤害
		if isAct3MainMobRkbomb(target.spec.EnemyID) {
			reflectDmg := resolveDamage(200.0, "MAGIC", 1.0, mcreep.def(), mcreep.res(), 0)
			if reflectDmg > 0 {
				mcreep.hp -= reflectDmg
				if mcreep.hp <= 0 {
					mcreep.hp = 0
					mcreep.deathTime = t
				}
			}
		}
		if physDmg >= tst.SpecialShieldHP {
			overflow := physDmg - tst.SpecialShieldHP
			act3MainBreakSpecialShield(target, tst)
			if overflow > 0 {
				target.hp -= overflow
				if target.hp <= 0 {
					target.hp = 0
					target.deathTime = t
				}
			}
		} else {
			tst.SpecialShieldHP -= physDmg
		}
		return
	}

	// 普通敌人直接承伤
	if physDmg > 0 {
		target.hp -= physDmg
		if target.hp <= 0 {
			target.hp = 0
			target.deathTime = t
		}
	}
}

// act3MainDamageMcreep 结算敌方对矿工游击队的伤害。
func act3MainDamageMcreep(mcreep *enemy, raw float64, dmgType string, t float64) float64 {
	if mcreep == nil || !mcreep.alive() || raw <= 0 {
		return 0
	}
	dmg := resolveDamage(raw, dmgType, 1.0, mcreep.def(), mcreep.res(), 0)
	if dmg <= 0 {
		return 0
	}
	mcreep.hp -= dmg
	if mcreep.hp <= 0 {
		mcreep.hp = 0
		mcreep.deathTime = t
	}
	return dmg
}

// act3MainInflictMcreepInfiniteFear 对矿工游击队施加持续时间无限的恐惧（满血时每 0.5s 检测解除）。
func act3MainInflictMcreepInfiniteFear(cs *act3MainMobsCtxState, mcreep *enemy) {
	if cs == nil || mcreep == nil || !mcreep.alive() {
		return
	}
	mst := getOrInitAct3MainMobState(cs, mcreep)
	mst.McreepInfiniteFear = true
	// 解除其当前交战
	if mst.McreepTarget != nil {
		if tst, ok := cs.Enemies[mst.McreepTarget]; ok && tst != nil {
			tst.EngagedMcreep = act3MainRemoveEnemy(tst.EngagedMcreep, mcreep)
		}
		mst.McreepTarget = nil
	}
	// 同步到 act3MainEnemyState.FearRem，确保停止驱散高危污染
	if mainSt, ok := getEnemyActState[act3MainEnemyState](mcreep, act3MainID); ok && mainSt != nil {
		mainSt.FearRem = math.Max(mainSt.FearRem, 999999.0)
	}
}

func act3MainRemoveEnemy(list []*enemy, target *enemy) []*enemy {
	out := list[:0]
	for _, x := range list {
		if x != target {
			out = append(out, x)
		}
	}
	return out
}

func act3MainFindNearestMcreep(ctx *simCtx, pos [2]float64, maxRadius float64) *enemy {
	if ctx == nil || ctx.enemies == nil {
		return nil
	}
	var best *enemy
	bestD := maxRadius + 1e-9
	for _, cand := range *ctx.enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
			continue
		}
		if !isAct3MainMobMcreep(cand.spec.EnemyID) {
			continue
		}
		d := math.Hypot(cand.position[0]-pos[0], cand.position[1]-pos[1])
		if d <= bestD {
			bestD = d
			best = cand
		}
	}
	return best
}

func act3MainHasUnitInRadius(ctx *simCtx, pos [2]float64, radius float64) bool {
	if ctx == nil {
		return false
	}
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-pos[0], op.cell[1]-pos[1]) <= radius+1e-9 {
				return true
			}
		}
	}
	if ctx.enemies != nil {
		for _, cand := range *ctx.enemies {
			if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
				continue
			}
			if !isAct3MainMobMcreep(cand.spec.EnemyID) {
				continue
			}
			if math.Hypot(cand.position[0]-pos[0], cand.position[1]-pos[1]) <= radius+1e-9 {
				return true
			}
		}
	}
	return false
}

// act3MainFireCannonAttack 执行集团军轻型/重型火炮的溅射普攻并留下燃烧区域。
func act3MainFireCannonAttack(cs *act3MainMobsCtxState, e *enemy, center [2]float64, ops []*operator, enemies []*enemy, t float64) {
	if cs == nil || e == nil {
		return
	}
	// 1. 半径 1.0 物理溅射（无视迷彩，不可对空）
	for _, op := range ops {
		if op == nil || !op.alive() {
			continue
		}
		if math.Hypot(op.cell[0]-center[0], op.cell[1]-center[1]) <= 1.0+1e-9 {
			dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
			op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
		}
	}
	for _, cand := range enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap || !isAct3MainMobMcreep(cand.spec.EnemyID) {
			continue
		}
		if math.Hypot(cand.position[0]-center[0], cand.position[1]-center[1]) <= 1.0+1e-9 {
			act3MainDamageMcreep(cand, e.atk(), "PHYSICAL", t)
		}
	}
	// 2. 在主目标位置留下持续 3.0s、半径 1.5 的【燃烧区域】
	dps := 100.0
	if e.spec.EnemyID == act3MainMobUacann2 {
		dps = 150.0
	}
	cs.BurnZones = append(cs.BurnZones, &act3MainBurnZone{
		Pos:       center,
		Radius:    1.5,
		Remaining: 3.0,
		DPS:       dps,
	})
}

// act3MainFearpjExplode 执行“惘核”普攻法术 AOE + 矿工无限恐惧 + 条件自毁。
func act3MainFearpjExplode(cs *act3MainMobsCtxState, e *enemy, center [2]float64, ops []*operator, enemies []*enemy, t float64) {
	if cs == nil || e == nil || !e.alive() {
		return
	}
	st := getOrInitAct3MainMobState(cs, e)
	// 半径 1.0 法术 AOE（无视迷彩，不可对空）
	for _, op := range ops {
		if op == nil || !op.alive() {
			continue
		}
		if math.Hypot(op.cell[0]-center[0], op.cell[1]-center[1]) <= 1.0+1e-9 {
			dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
		}
	}
	for _, cand := range enemies {
		if cand == nil || !cand.alive() || cand.leaked || cand.offMap || !isAct3MainMobMcreep(cand.spec.EnemyID) {
			continue
		}
		if math.Hypot(cand.position[0]-center[0], cand.position[1]-center[1]) <= 1.0+1e-9 {
			act3MainDamageMcreep(cand, e.atk(), "MAGIC", t)
			if cand.alive() {
				act3MainInflictMcreepInfiniteFear(cs, cand)
			}
		}
	}
	// 若自身未持有晕眩/冻结/浮空/沉睡，强制击杀自身
	flags := e.abnormalFlags()
	controlled := e.stunTimer > 0 ||
		e.frozen() ||
		e.sleepTimer > 0 ||
		flags&(flagStun|flagFrozen|flagLevitate|flagAsleep|flagSleeping) != 0
	if !controlled {
		st.FearpjSelfDestructed = true
		e.hp = 0
		e.deathTime = t
	}
}

// act3MainOpHasCellInRange 检查医疗干员视野范围内是否包含指定位置。
func act3MainOpHasCellInRange(op *operator, pos [2]float64) bool {
	if op == nil {
		return false
	}
	tx := int(math.RoundToEven(pos[0]))
	ty := int(math.RoundToEven(pos[1]))
	ox := int(math.RoundToEven(op.cell[0]))
	oy := int(math.RoundToEven(op.cell[1]))
	rng := op.targetRange()
	if len(rng) == 0 {
		// 单元测试未显式配置范围格时，以常规医疗 3.5 半径兜底
		return math.Hypot(op.cell[0]-pos[0], op.cell[1]-pos[1]) <= 3.5+1e-9
	}
	for _, off := range rng {
		if ox+off[0] == tx && oy+off[1] == ty {
			return true
		}
	}
	return false
}

// ---- ActivityBattleHook 实现 ----

type act3MainMobsBattleHook struct{}

func (act3MainMobsBattleHook) ActivityID() string { return act3MainMobsID }

func (act3MainMobsBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil || !isAct3MainMobTracked(e.spec.EnemyID) {
		return
	}
	cs := ensureAct3MainMobsCtx(e.sim)
	getOrInitAct3MainMobState(cs, e)
}

func (act3MainMobsBattleHook) EnemyBlockCost(e *enemy) int {
	if e == nil {
		return 0
	}
	if isAct3MainMobUareap(e.spec.EnemyID) {
		return 3
	}
	return 0
}

func (act3MainMobsBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil || e.sim == nil || !isAct3MainMobTracked(e.spec.EnemyID) {
		return 1.0
	}
	cs := ensureAct3MainMobsCtx(e.sim)
	st := getOrInitAct3MainMobState(cs, e)
	if isAct3MainMobMcreep(e.spec.EnemyID) {
		if st.McreepTarget != nil && st.McreepTarget.alive() {
			return 0.0
		}
		return 1.0
	}
	if len(st.EngagedMcreep) > 0 {
		return 0.0
	}
	if isAct3MainMobDyegrd(e.spec.EnemyID) && st.DyegrdSelfBound {
		return 0.0
	}
	return 1.0
}

func (act3MainMobsBattleHook) EnemyAspdDelta(e *enemy) float64 {
	if e == nil || e.sim == nil || !isAct3MainMobRkmbst(e.spec.EnemyID) {
		return 0
	}
	cs := ensureAct3MainMobsCtx(e.sim)
	st := getOrInitAct3MainMobState(cs, e)
	if st.HasSpecialShield {
		return 100.0
	}
	return 0
}

func (act3MainMobsBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil || op == nil || !isAct3MainMobTracked(e.spec.EnemyID) {
		return true
	}
	id := e.spec.EnemyID
	// 潜行兵/幽灵兵、折戟者、矿工游击队均不以我方干员为普攻目标
	if isAct3MainMobUaghst(id) || isAct3MainMobDyegrd(id) || isAct3MainMobMcreep(id) {
		return false
	}
	// 盾卫、指挥官、异质源石虫、异质裂兽：未被阻挡时不以我方干员为普攻目标
	if isAct3MainMobUashld(id) || isAct3MainMobUacomd(id) || isAct3MainMobRkbomb(id) || isAct3MainMobRkmbst(id) {
		return e.blockedBy == op
	}
	// 机动/精锐弩手：未被阻挡且处于干扰状态时无法进行远程攻击
	if isAct3MainMobUasnip(id) && e.blockedBy == nil {
		if e.sim != nil {
			cs := ensureAct3MainMobsCtx(e.sim)
			st := getOrInitAct3MainMobState(cs, e)
			radius := 1.5
			if act3MainHasCommanderOrder(e.sim) {
				radius = 0.5
			}
			if st.SnipInterfered || act3MainHasUnitInRadius(e.sim, e.position, radius) {
				return false
			}
		}
	}
	return true
}

func (act3MainMobsBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || e.sim == nil || !isAct3MainMobTracked(e.spec.EnemyID) {
		return false
	}
	cs := ensureAct3MainMobsCtx(e.sim)
	id := e.spec.EnemyID
	switch {
	case isAct3MainMobUaghst(id), isAct3MainMobDyegrd(id), isAct3MainMobMcreep(id):
		return true

	case isAct3MainMobUasnip(id):
		if op == nil || !op.alive() {
			return true
		}
		scale := 1.0
		if e.blockedBy == nil {
			scale = 2.5 // ExtraPowerListener.attack@atk_scale_2 = 2.5
		}
		dmg := resolveDamage(e.atk()*scale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
		op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
		return true

	case isAct3MainMobUacann(id):
		// 受<指挥官指令>影响时优先攻击射程内的矿工游击队
		if act3MainHasCommanderOrder(e.sim) {
			rng := e.spec.AttackRange
			if rng <= 0 {
				rng = 10.0
			}
			if mc := act3MainFindNearestMcreep(e.sim, e.position, rng); mc != nil {
				act3MainFireCannonAttack(cs, e, mc.position, ops, enemies, t)
				return true
			}
		}
		if op == nil || !op.alive() {
			return true
		}
		act3MainFireCannonAttack(cs, e, op.cell, ops, enemies, t)
		return true

	case isAct3MainMobFearpj(id):
		center := e.position
		if op != nil && op.alive() {
			center = op.cell
		}
		act3MainFearpjExplode(cs, e, center, ops, enemies, t)
		return true
	}
	return false
}

func (act3MainMobsBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 || e.sim == nil || !isAct3MainMobTracked(e.spec.EnemyID) {
		return amount
	}
	cs := ensureAct3MainMobsCtx(e.sim)
	st := getOrInitAct3MainMobState(cs, e)
	id := e.spec.EnemyID

	switch {
	case isAct3MainMobUashld(id):
		// 受<指挥官指令>影响时，物理与法术伤害 -40%
		if isPhysOrArtsDamage(strings.ToUpper(dmgType)) && act3MainHasCommanderOrder(e.sim) {
			return amount * 0.60
		}

	case isAct3MainMobRkbomb(id):
		// 异质源石虫特殊屏障存在期间：
		// 有来源伤害时尝试反伤 200 法术伤害；若反伤失败或未造成伤害，则屏障不减少本次伤害；否则物/法伤 -50%。
		if st.HasSpecialShield {
			if src != nil {
				if !src.alive() {
					return amount
				}
				reflectRaw := resolveDamage(200.0, "MAGIC", 1.0, src.defense(), src.res(), 0)
				dealt := src.takeWithMeta(reflectRaw, "MAGIC", nil, 0)
				if dealt <= 0 {
					return amount
				}
			}
			if isPhysOrArtsDamage(strings.ToUpper(dmgType)) {
				return amount * 0.50
			}
		}

	case isAct3MainMobRkmbst(id):
		// 异质裂兽特殊屏障存在期间：物/法伤 -50%
		if st.HasSpecialShield && isPhysOrArtsDamage(strings.ToUpper(dmgType)) {
			return amount * 0.50
		}
	}
	return amount
}

func (act3MainMobsBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	// 特殊屏障仅吸收矿工游击队物理伤害（已在 act3MainDamageEnemyFromMcreep 中处理），
	// 干员伤害直接扣减本体生命值。
}

func (act3MainMobsBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	cs := ensureAct3MainMobsCtx(ctx)
	hasTracked := false
	for _, e := range *ctx.enemies {
		if e != nil && isAct3MainMobTracked(e.spec.EnemyID) {
			hasTracked = true
			getOrInitAct3MainMobState(cs, e)
		}
	}
	if !hasTracked && len(cs.BurnZones) == 0 {
		return
	}

	commanderActive := act3MainHasCommanderOrder(ctx)
	var ops []*operator
	if ctx.ops != nil {
		ops = *ctx.ops
	}

	// 1. 结算【燃烧区域】(集团军轻型/重型火炮)
	if len(cs.BurnZones) > 0 {
		aliveZones := cs.BurnZones[:0]
		for _, z := range cs.BurnZones {
			z.Remaining -= dt
			z.TickAccum += dt
			for z.TickAccum >= 1.0-1e-9 {
				z.TickAccum -= 1.0
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Hypot(op.cell[0]-z.Pos[0], op.cell[1]-z.Pos[1]) <= z.Radius+1e-9 {
						dmg := resolveDamage(z.DPS, "MAGIC", 1.0, op.defense(), op.res(), 0)
						op.takeWithMeta(dmg, "MAGIC", nil, 0)
					}
				}
				for _, cand := range *ctx.enemies {
					if cand == nil || !cand.alive() || cand.leaked || cand.offMap || !isAct3MainMobMcreep(cand.spec.EnemyID) {
						continue
					}
					if math.Hypot(cand.position[0]-z.Pos[0], cand.position[1]-z.Pos[1]) <= z.Radius+1e-9 {
						act3MainDamageMcreep(cand, z.DPS, "MAGIC", t)
					}
				}
			}
			if z.Remaining > 1e-9 {
				aliveZones = append(aliveZones, z)
			}
		}
		cs.BurnZones = aliveZones
	}

	// 2. 更新矿工游击队恐惧掉血、满血解恐惧、医疗治疗
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || !isAct3MainMobMcreep(e.spec.EnemyID) {
			continue
		}
		mst := getOrInitAct3MainMobState(cs, e)
		// 医疗干员每秒独立治疗自身 50% ATK (GetHeal.heal_scale=0.5)
		mst.McreepHealAccum += dt
		for mst.McreepHealAccum >= 1.0-1e-9 {
			mst.McreepHealAccum -= 1.0
			if e.hp < e.spec.HP {
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if !strings.EqualFold(op.spec.Profession, "MEDIC") {
						continue
					}
					if act3MainOpHasCellInRange(op, e.position) {
						e.hp = math.Min(e.spec.HP, e.hp+op.atk()*0.5)
					}
				}
			}
		}
		if mst.McreepInfiniteFear {
			// 同步停止驱散污染
			if mainSt, ok := getEnemyActState[act3MainEnemyState](e, act3MainID); ok && mainSt != nil {
				mainSt.FearRem = math.Max(mainSt.FearRem, 1.0)
			}
			// 固定每 0.5s 检测满血解除恐惧
			mst.McreepFearChkAccum += dt
			for mst.McreepFearChkAccum >= 0.5-1e-9 {
				mst.McreepFearChkAccum -= 0.5
				if e.spec.HP > 0 && e.hp >= e.spec.HP-1e-6 {
					mst.McreepInfiniteFear = false
					mst.McreepFearDmgAccum = 0
					if mainSt, ok := getEnemyActState[act3MainEnemyState](e, act3MainID); ok && mainSt != nil {
						mainSt.FearRem = 0
					}
					break
				}
			}
			// 恐惧期间每秒 200 真实伤害 (FearLoseBlood.value=200)
			if mst.McreepInfiniteFear {
				mst.McreepFearDmgAccum += dt
				for mst.McreepFearDmgAccum >= 1.0-1e-9 {
					mst.McreepFearDmgAccum -= 1.0
					e.hp -= 200.0
					if e.hp <= 0 {
						e.hp = 0
						e.deathTime = t
						break
					}
				}
			}
		}
	}

	// 3. 维护 BlockMcreep 交战配对（r=0.9 接敌，r=1.0 脱战）
	// 3a. 清理已阵亡/恐惧/超距的交战关系
	for _, e := range *ctx.enemies {
		if e == nil {
			continue
		}
		capCnt := act3MainBlockMcreepCap(e.spec.EnemyID)
		if capCnt <= 0 {
			continue
		}
		st := getOrInitAct3MainMobState(cs, e)
		if !e.alive() || e.leaked || e.offMap {
			for _, mc := range st.EngagedMcreep {
				if mst, ok := cs.Enemies[mc]; ok && mst != nil && mst.McreepTarget == e {
					mst.McreepTarget = nil
				}
			}
			st.EngagedMcreep = nil
			continue
		}
		kept := st.EngagedMcreep[:0]
		for _, mc := range st.EngagedMcreep {
			if mc == nil || !mc.alive() || mc.leaked || mc.offMap {
				continue
			}
			mst := getOrInitAct3MainMobState(cs, mc)
			if mst.McreepInfiniteFear || math.Hypot(mc.position[0]-e.position[0], mc.position[1]-e.position[1]) > 1.0+1e-9 {
				if mst.McreepTarget == e {
					mst.McreepTarget = nil
				}
				continue
			}
			kept = append(kept, mc)
		}
		st.EngagedMcreep = kept
	}
	// 3b. 为空闲且未恐惧的矿工游击队匹配半径 0.9 内有空位的敌方单位
	for _, mc := range *ctx.enemies {
		if mc == nil || !mc.alive() || mc.leaked || mc.offMap || !isAct3MainMobMcreep(mc.spec.EnemyID) {
			continue
		}
		mst := getOrInitAct3MainMobState(cs, mc)
		if mst.McreepInfiniteFear || (mst.McreepTarget != nil && mst.McreepTarget.alive()) {
			continue
		}
		mst.McreepTarget = nil
		var best *enemy
		bestD := 0.9 + 1e-9
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
				continue
			}
			capCnt := act3MainBlockMcreepCap(e.spec.EnemyID)
			if capCnt <= 0 {
				continue
			}
			st := getOrInitAct3MainMobState(cs, e)
			if len(st.EngagedMcreep) >= capCnt {
				continue
			}
			d := math.Hypot(mc.position[0]-e.position[0], mc.position[1]-e.position[1])
			if d <= bestD {
				bestD = d
				best = e
			}
		}
		if best != nil {
			bst := getOrInitAct3MainMobState(cs, best)
			bst.EngagedMcreep = append(bst.EngagedMcreep, mc)
			mst.McreepTarget = best
		}
	}

	// 3c. 矿工游击队普攻交战目标（可削减异质特殊屏障）
	for _, mc := range *ctx.enemies {
		if mc == nil || !mc.alive() || mc.leaked || mc.offMap || !isAct3MainMobMcreep(mc.spec.EnemyID) {
			continue
		}
		mst := getOrInitAct3MainMobState(cs, mc)
		if mst.McreepInfiniteFear || mst.McreepTarget == nil || !mst.McreepTarget.alive() {
			continue
		}
		if mst.McreepAtkCD > 0 {
			mst.McreepAtkCD = math.Max(0, mst.McreepAtkCD-dt)
		}
		if mst.McreepAtkCD <= 1e-9 {
			iv := mc.spec.Interval
			if iv <= 0 {
				iv = 3.0
			}
			mst.McreepAtkCD = iv
			act3MainDamageEnemyFromMcreep(cs, mc, mst.McreepTarget, t)
		}
	}

	// 4. 逐敌执行各自周期机制与技能
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || !isAct3MainMobTracked(e.spec.EnemyID) {
			continue
		}
		st := getOrInitAct3MainMobState(cs, e)
		id := e.spec.EnemyID

		switch {
		case isAct3MainMobUaghst(id), isAct3MainMobUashld(id), isAct3MainMobUacomd(id), isAct3MainMobRkbomb(id), isAct3MainMobRkmbst(id):
			// 未被干员阻挡时，攻击范围内的矿工游击队
			if e.blockedBy == nil && !blocksAttack(e.abnormalFlags(), e.invincible) {
				if st.EnemyMcreepCD > 0 {
					st.EnemyMcreepCD = math.Max(0, st.EnemyMcreepCD-dt)
				}
				if st.EnemyMcreepCD <= 1e-9 {
					var target *enemy
					if len(st.EngagedMcreep) > 0 && st.EngagedMcreep[0].alive() {
						target = st.EngagedMcreep[0]
					} else {
						target = act3MainFindNearestMcreep(ctx, e.position, 1.0)
					}
					if target != nil {
						iv := e.interval()
						if iv <= 0 {
							iv = 2.0
						}
						st.EnemyMcreepCD = iv
						act3MainDamageMcreep(target, e.atk(), "PHYSICAL", t)
					}
				}
			}

		case isAct3MainMobUasnip(id):
			// 每 0.1s 检测干扰半径（常态 1.5 / 指挥官指令 0.5）
			st.SnipCheckAccum += dt
			if st.SnipInterfereCD > 0 {
				st.SnipInterfereCD = math.Max(0, st.SnipInterfereCD-dt)
				if st.SnipInterfereCD <= 1e-9 {
					st.SnipInterfered = false
				}
			}
			for st.SnipCheckAccum >= 0.1-1e-9 {
				st.SnipCheckAccum -= 0.1
				radius := 1.5
				if commanderActive {
					radius = 0.5
				}
				if act3MainHasUnitInRadius(ctx, e.position, radius) {
					st.SnipInterfered = true
					st.SnipInterfereCD = 0.1
				} else {
					st.SnipInterfered = false
					st.SnipInterfereCD = 0
				}
			}

		case isAct3MainMobUacann(id):
			// 受<指挥官指令>影响且无干员阻挡/攻击时，主动向矿工游击队开火
			if commanderActive && e.blockedBy == nil && !blocksAttack(e.abnormalFlags(), e.invincible) {
				if st.CannonMcreepCD > 0 {
					st.CannonMcreepCD = math.Max(0, st.CannonMcreepCD-dt)
				}
				if st.CannonMcreepCD <= 1e-9 {
					rng := e.spec.AttackRange
					if rng <= 0 {
						rng = 10.0
					}
					if mc := act3MainFindNearestMcreep(ctx, e.position, rng); mc != nil {
						iv := e.interval()
						if iv <= 0 {
							iv = 5.0
						}
						st.CannonMcreepCD = iv
						act3MainFireCannonAttack(cs, e, mc.position, ops, *ctx.enemies, t)
					}
				}
			}

		case isAct3MainMobUareap(id):
			// 技能「轰炸」(SkyProjectile): init=5s, cd=10s, 3枚(指挥官指令6枚), 70% ATK, r=1.1
			if st.ReapSkillCD > 0 {
				st.ReapSkillCD = math.Max(0, st.ReapSkillCD-dt)
			}
			if st.ReapSkillCD <= 1e-9 && !blocksAbility(e.abnormalFlags()) {
				rng := e.spec.AttackRange
				if rng <= 0 {
					rng = 1.7
				}
				var targets [][2]float64
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rng+1e-9 {
						targets = append(targets, op.cell)
					}
				}
				for _, cand := range *ctx.enemies {
					if cand == nil || !cand.alive() || cand.leaked || cand.offMap || !isAct3MainMobMcreep(cand.spec.EnemyID) {
						continue
					}
					if math.Hypot(cand.position[0]-e.position[0], cand.position[1]-e.position[1]) <= rng+1e-9 {
						targets = append(targets, cand.position)
					}
				}
				if len(targets) > 0 {
					st.ReapSkillCD = 10.0
					missiles := 3
					if commanderActive {
						missiles = 6
					}
					for i := 0; i < missiles; i++ {
						center := targets[i%len(targets)]
						for _, op := range ops {
							if op == nil || !op.alive() {
								continue
							}
							if math.Hypot(op.cell[0]-center[0], op.cell[1]-center[1]) <= 1.1+1e-9 {
								dmg := resolveDamage(e.atk()*0.70, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
								op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
							}
						}
						for _, cand := range *ctx.enemies {
							if cand == nil || !cand.alive() || cand.leaked || cand.offMap || !isAct3MainMobMcreep(cand.spec.EnemyID) {
								continue
							}
							if math.Hypot(cand.position[0]-center[0], cand.position[1]-center[1]) <= 1.1+1e-9 {
								act3MainDamageMcreep(cand, e.atk()*0.70, "PHYSICAL", t)
							}
						}
					}
				}
			}

		case isAct3MainMobFearpj(id):
			// 若附近无干员但接近矿工游击队（半径 1.0），触发自毁法术 AOE + 无限恐惧
			if !blocksAttack(e.abnormalFlags(), e.invincible) {
				if st.FearpjMcreepCD > 0 {
					st.FearpjMcreepCD = math.Max(0, st.FearpjMcreepCD-dt)
				}
				if st.FearpjMcreepCD <= 1e-9 {
					if mc := act3MainFindNearestMcreep(ctx, e.position, 1.0); mc != nil {
						st.FearpjMcreepCD = 1.0
						act3MainFearpjExplode(cs, e, mc.position, ops, *ctx.enemies, t)
					}
				}
			}

		case isAct3MainMobDyegrd(id):
			// 1. DelayBloodDot: 出场 75s 后获得无限自缚并每秒扣除 5% MaxHP 真实伤害
			st.DyegrdElapsed += dt
			if !st.DyegrdSelfBound && st.DyegrdElapsed >= 75.0-1e-9 {
				st.DyegrdSelfBound = true
				e.extraAbnormalFlags |= flagSelfBind
			}
			if st.DyegrdSelfBound {
				st.DyegrdDotAccum += dt
				for st.DyegrdDotAccum >= 1.0-1e-9 {
					st.DyegrdDotAccum -= 1.0
					dot := e.spec.HP * 0.05
					e.hp -= dot
					if e.hp <= 0 {
						e.hp = 0
						e.deathTime = t
						break
					}
				}
				if !e.alive() {
					continue
				}
			}
			// 2. 技能「坍缩恐惧」(AOE): init=10s, cd=10s, 攻击范围 2.0 内存在矿工游击队时，
			//    对该矿工及其半径 2.0 内所有非飞行我方单位造成 200% ATK 物理伤害
			if st.DyegrdAoeCD > 0 {
				st.DyegrdAoeCD = math.Max(0, st.DyegrdAoeCD-dt)
			}
			if st.DyegrdAoeCD <= 1e-9 && !blocksAbility(e.abnormalFlags()) {
				if mc := act3MainFindNearestMcreep(ctx, e.position, 2.0); mc != nil {
					st.DyegrdAoeCD = 10.0
					center := mc.position
					act3MainDamageMcreep(mc, e.atk()*2.0, "PHYSICAL", t)
					for _, op := range ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-center[0], op.cell[1]-center[1]) <= 2.0+1e-9 {
							dmg := resolveDamage(e.atk()*2.0, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
						}
					}
					continue
				}
			}
			// 3. 普通攻击：仅攻击范围 2.0 内的矿工游击队
			if !blocksAttack(e.abnormalFlags(), e.invincible) {
				if st.DyegrdMcreepAtk > 0 {
					st.DyegrdMcreepAtk = math.Max(0, st.DyegrdMcreepAtk-dt)
				}
				if st.DyegrdMcreepAtk <= 1e-9 {
					if mc := act3MainFindNearestMcreep(ctx, e.position, 2.0); mc != nil {
						iv := e.interval()
						if iv <= 0 {
							iv = 4.0
						}
						st.DyegrdMcreepAtk = iv
						act3MainDamageMcreep(mc, e.atk(), "PHYSICAL", t)
					}
				}
			}
		}
	}
}
