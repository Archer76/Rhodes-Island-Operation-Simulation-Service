package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// LingRecycleReason 标记召唤物离场原因
type LingRecycleReason string

const (
	LingRecycleDefeated LingRecycleReason = "defeated" // 被击倒
	LingRecycleSkill2   LingRecycleReason = "skill2"   // 技2 结束半血回收
	LingRecycleFusion   LingRecycleReason = "fusion"   // 技3 合体吸收
	LingRecycleRetreat  LingRecycleReason = "retreat"  // 手动撤退
)

// LingCombatState 管理令本体及其全部召唤物的战斗循环、技能状态与第二天赋
type LingCombatState struct {
	Deployment LingDeploymentState
	OwnerAtk   float64 // 令本体的基础攻击力

	// 技能运行时状态
	SkillActive  bool
	SkillTimer   float64 // 技能剩余持续时间
	SkillCharges int     // 充能层数 (主要用于 S2)
	SkillSP      float64 // 当前 SP
	SkillMaxSP   float64 // 技力消耗

	// 第二天赋「随付笺咏醉屠苏」叠层状态
	Talent2Stacks    int     // 当前叠加层数 (0 ~ 5)
	PendingTalent2SP float64 // 待同步至主循环 op.sp 的技力增量
}

func newLingCombatState(owner string, cfg lingRuntimeConfig, ownerAtk, spCost, initSp float64) LingCombatState {
	charges := 0
	if cfg.Slot == 2 {
		charges = 1
	}
	return LingCombatState{
		Deployment:   newLingDeploymentState(owner, cfg),
		OwnerAtk:     ownerAtk,
		SkillSP:      initSp,
		SkillMaxSP:   spCost,
		SkillCharges: charges,
	}
}

// EffectiveOwnerAtk 返回令本体计入第二天赋与技能后的有效攻击力
func (c *LingCombatState) EffectiveOwnerAtk() float64 {
	scale := 1.0 + float64(c.Talent2Stacks)*c.Deployment.Config.Talent2AtkRatio
	if c.SkillActive {
		switch c.Deployment.Config.Slot {
		case 1:
			scale += c.Deployment.Config.S1AtkBuff
		case 3:
			scale += c.Deployment.Config.S3AtkBuff
		}
	}
	return c.OwnerAtk * scale
}

// EffectiveTokenStats 计算召唤物计入技能增益后的当前攻防与攻速
func (c *LingCombatState) EffectiveTokenStats(t *LingTokenEntity) (atk, def, aspd float64, isMagic bool) {
	atk = t.Atk
	def = t.Def
	aspd = 100.0

	// 基础伤害类型：清平/弦惊基础形态为物理；逍遥与弦惊高级形态为法术
	if t.TokenKey == lingTokenSoul2 || t.Form == LingFormFused {
		isMagic = true
	} else {
		isMagic = false
	}

	if c.SkillActive {
		switch c.Deployment.Config.Slot {
		case 1:
			atk *= (1.0 + c.Deployment.Config.S1AtkBuff)
			aspd += c.Deployment.Config.S1ASPD
			isMagic = true // 技1 开启清平变为法术伤害
		case 3:
			atk *= (1.0 + c.Deployment.Config.S3AtkBuff)
			def *= (1.0 + c.Deployment.Config.S3DefBuff)
		}
	}
	return atk, def, aspd, isMagic
}

func (c *LingCombatState) triggerTalent2() {
	c.PendingTalent2SP += c.Deployment.Config.Talent2SP
	c.SkillSP += c.Deployment.Config.Talent2SP
	if c.SkillSP > c.SkillMaxSP {
		c.SkillSP = c.SkillMaxSP
	}
	if c.Talent2Stacks < c.Deployment.Config.Talent2MaxStack {
		c.Talent2Stacks++
	}
}

// NotifyTokenRemoval 处理召唤物离场（被击倒/吸收/回收/撤退），触发第二天赋
func (c *LingCombatState) NotifyTokenRemoval(t *LingTokenEntity, reason LingRecycleReason, availableSquadDeploySlots *int) {
	if !t.Alive {
		return
	}
	t.Alive = false

	// 返还团队部署位（普通返还1，合体高级返还2）
	if availableSquadDeploySlots != nil {
		*availableSquadDeploySlots += t.DeploySlots
	}

	// 触发第二天赋「随付笺咏醉屠苏」：获得技力 + 攻击力叠层（最多5层）
	if reason == LingRecycleDefeated || reason == LingRecycleSkill2 || reason == LingRecycleFusion || reason == LingRecycleRetreat {
		c.triggerTalent2()
	}

	// 技2 回收还返还库存
	if reason == LingRecycleSkill2 {
		c.Deployment.AddInventory(1)
	}
}

// CleanupOnExit 在令撤退或阵亡离场时清理技能状态与在场召唤物实例。
func (c *LingCombatState) CleanupOnExit() {
	if c == nil {
		return
	}
	c.SkillActive = false
	c.SkillTimer = 0
	for _, tok := range c.Deployment.Tokens {
		if tok != nil {
			tok.Alive = false
			tok.SimOp = nil
		}
	}
	c.Deployment.Tokens = nil
}

// TriggerSkill 激活技能
func (c *LingCombatState) TriggerSkill(now float64, enemies []*enemy, verdict *Verdict) error {
	if c.SkillActive && c.Deployment.Config.Slot != 2 {
		return fmt.Errorf("ling skill already active")
	}

	switch c.Deployment.Config.Slot {
	case 1:
		c.SkillActive = true
		c.SkillTimer = c.Deployment.Config.S1Duration
		c.Deployment.AddInventory(c.Deployment.Config.S1SupplyCnt) // 开启获得 1 个库存
	case 2:
		// 技2 瞬发充能技能
		if c.SkillCharges <= 0 && c.SkillSP < c.SkillMaxSP {
			return fmt.Errorf("ling skill 2 not ready")
		}
		if c.SkillCharges > 0 {
			c.SkillCharges--
		} else {
			c.SkillSP = 0
		}
		// 执行对范围内最多2名敌人的法术打击与束缚，并在结束时回收生命值低于一半的逍遥
		if err := c.executeSkill2(now, enemies, verdict); err != nil {
			return err
		}
	case 3:
		c.SkillActive = true
		c.SkillTimer = c.Deployment.Config.S3Duration
		// 重置所有存活弦惊的周围脉冲计时器
		for _, t := range c.Deployment.ActiveTokens() {
			t.PulseTimer = 0
		}
	}
	return nil
}

// executeSkill2 执行技2法伤、束缚与半血回收
func (c *LingCombatState) executeSkill2(now float64, enemies []*enemy, verdict *Verdict) error {
	atkScale := c.Deployment.Config.S2AtkScale
	duration := c.Deployment.Config.S2Duration

	// 令本体与所有在场的逍遥分别索敌
	unitsToStrike := []*LingTokenEntity(nil)
	for _, t := range c.Deployment.ActiveTokens() {
		if t.TokenKey == lingTokenSoul2 {
			unitsToStrike = append(unitsToStrike, t)
		}
	}

	// 令本体攻击（最多2名）
	c.strikeTargetsInCellRange(c.EffectiveOwnerAtk(), atkScale, duration, 2, enemies, now, verdict)

	// 各逍遥发动攻击
	for _, tok := range unitsToStrike {
		c.strikeTargetsInCellRange(tok.Atk, atkScale, duration, 2, enemies, now, verdict)
	}

	// 技能结算时回收生命值低于一半的逍遥
	for _, tok := range unitsToStrike {
		if tok.CurrentHp < tok.MaxHp*c.Deployment.Config.S2RecycleHPRatio {
			c.NotifyTokenRemoval(tok, LingRecycleSkill2, nil)
		}
	}

	return nil
}

func lingApplyMagicDamage(op *operator, baseATK, atkScale float64, e *enemy, now float64, verdict *Verdict) float64 {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return 0
	}
	dmg := resolveDamage(baseATK, "MAGIC", atkScale, e.def(), e.res(), e.dodgeVs("MAGIC"))
	dmg += e.logosMagicFlat()
	dealt := e.takeTyped(dmg, "MAGIC", op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
		if !e.alive() && !e.pendingReborn() {
			e.deathTime = now
			verdict.Events = append(verdict.Events, Event{T: now, Kind: "kill", Who: e.spec.Name})
		}
	}
	return dealt
}

func lingApplyTokenAttackDamage(op *operator, baseATK float64, isMagic bool, e *enemy, now float64, verdict *Verdict) float64 {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return 0
	}
	dmgType := "PHYSICAL"
	if isMagic {
		dmgType = "MAGIC"
	}
	dmg := resolveDamage(baseATK, dmgType, 1.0, e.def(), e.res(), e.dodgeVs(dmgType))
	if isMagic {
		dmg += e.logosMagicFlat()
	}
	dealt := e.takeTyped(dmg, dmgType, op, false)
	if dealt > 0 && verdict != nil {
		verdict.DamageDealt += dealt
		if !e.alive() && !e.pendingReborn() {
			e.deathTime = now
			verdict.Events = append(verdict.Events, Event{T: now, Kind: "kill", Who: e.spec.Name})
		}
	}
	return dealt
}

func lingTokenRangeCells(t *LingTokenEntity) [][2]int {
	if t == nil {
		return nil
	}
	dir := string(t.Direction)
	if dir == "" {
		dir = string(LingDirRight)
	}
	var rel []Cell
	if t.TokenKey == lingTokenSoul2 {
		if tbl, err := LoadRangeTable(); err == nil && len(tbl["3-1"]) > 0 {
			rel = tbl["3-1"]
		} else {
			rel = []Cell{{0, -1}, {1, -1}, {2, -1}, {0, 0}, {1, 0}, {2, 0}, {3, 0}, {0, 1}, {1, 1}, {2, 1}}
		}
	} else {
		if tbl, err := LoadRangeTable(); err == nil && len(tbl["1-1"]) > 0 {
			rel = tbl["1-1"]
		} else {
			rel = []Cell{{0, 0}, {1, 0}}
		}
	}
	fp, err := Footprint(rel, dir, t.Cell[0], t.Cell[1])
	if err != nil {
		return [][2]int{{t.Cell[0], t.Cell[1]}}
	}
	out := make([][2]int, 0, len(fp))
	for _, c := range fp {
		out = append(out, [2]int{c[0], c[1]})
	}
	return out
}

func lingPickTargetsInRange(rangeCells [][2]int, priorityBlocking []*enemy, enemies []*enemy, maxTargets int) []*enemy {
	if maxTargets <= 0 {
		return nil
	}
	out := make([]*enemy, 0, maxTargets)
	seen := make(map[*enemy]bool, maxTargets)
	for _, e := range priorityBlocking {
		if e != nil && e.alive() && !e.leaked && !e.offMap && !e.isNeutralAlly() {
			out = append(out, e)
			seen[e] = true
			if len(out) >= maxTargets {
				return out
			}
		}
	}
	var inRange []*enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || seen[e] {
			continue
		}
		cx, cy := e.cell()
		if inCells(rangeCells, [2]int{cx, cy}) {
			inRange = append(inRange, e)
		}
	}
	sort.SliceStable(inRange, func(i, j int) bool {
		a, b := inRange[i], inRange[j]
		if a.spec.TauntLevel != b.spec.TauntLevel {
			return a.spec.TauntLevel > b.spec.TauntLevel
		}
		return a.progress > b.progress
	})
	for _, e := range inRange {
		out = append(out, e)
		if len(out) >= maxTargets {
			break
		}
	}
	return out
}

// ExecuteSkill2WithOwner 在主循环中执行令 S2「笑鸣瑟」瞬发法伤、束缚与半血回收结算。
func (c *LingCombatState) ExecuteSkill2WithOwner(op *operator, now float64, enemies []*enemy, verdict *Verdict) {
	if c == nil || op == nil {
		return
	}
	atkScale := c.Deployment.Config.S2AtkScale
	duration := c.Deployment.Config.S2Duration
	ownerAtk := op.atk()

	// 1. 令本体对攻击范围内最多 2 名敌人造成法伤并束缚
	ownerTargets := lingPickTargetsInRange(op.targetRange(), op.blocking, enemies, 2)
	for _, tgt := range ownerTargets {
		lingApplyMagicDamage(op, ownerAtk, atkScale, tgt, now, verdict)
		if tgt.alive() && duration > 0 {
			tgt.applyBind(duration)
		}
	}

	// 2. 在场逍遥协同打击并结算半血回收
	var souls []*LingTokenEntity
	for _, tok := range c.Deployment.ActiveTokens() {
		if tok.TokenKey == lingTokenSoul2 {
			if tok.SimOp != nil {
				if !tok.SimOp.alive() {
					continue
				}
				tok.CurrentHp = tok.SimOp.hp
				tok.MaxHp = tok.SimOp.maxHP()
			}
			souls = append(souls, tok)
		}
	}
	for _, tok := range souls {
		tokAtk, _, _, _ := c.EffectiveTokenStats(tok)
		tokRange := lingTokenRangeCells(tok)
		var tokBlocking []*enemy
		srcOp := op
		if tok.SimOp != nil {
			tokAtk = tok.SimOp.atk()
			tokRange = tok.SimOp.targetRange()
			tokBlocking = tok.SimOp.blocking
			srcOp = tok.SimOp
		}
		tokTargets := lingPickTargetsInRange(tokRange, tokBlocking, enemies, 2)
		for _, tgt := range tokTargets {
			lingApplyMagicDamage(srcOp, tokAtk, atkScale, tgt, now, verdict)
			if tgt.alive() && duration > 0 {
				tgt.applyBind(duration)
			}
		}
	}
	for _, tok := range souls {
		if tok.CurrentHp < tok.MaxHp*c.Deployment.Config.S2RecycleHPRatio {
			c.NotifyTokenRemoval(tok, LingRecycleSkill2, nil)
			if tok.SimOp != nil && tok.SimOp.alive() {
				tok.SimOp.exitHookFired = true
				tok.SimOp.dismissSummonOnOwnerExit(now, verdict)
			}
			if verdict != nil {
				name := tok.Name
				if tok.SimOp != nil && tok.SimOp.spec.Name != "" {
					name = tok.SimOp.spec.Name
				} else if name == "" {
					name = tok.TokenKey
				}
				verdict.Events = append(verdict.Events, Event{T: now, Kind: "ling_s2_recycle", Who: name})
			}
		}
	}
}

func (c *LingCombatState) strikeTargetsInCellRange(baseATK, atkScale, rootDuration float64, maxTargets int, enemies []*enemy, now float64, verdict *Verdict) {
	hitCount := 0
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		lingApplyMagicDamage(nil, baseATK, atkScale, e, now, verdict)
		if e.alive() && rootDuration > 0 {
			e.applyBind(rootDuration)
		}
		hitCount++
		if hitCount >= maxTargets {
			break
		}
	}
}

// TickCombatFrame 每帧推进状态机（SP 回复、技能持续、技3弦惊十字脉冲）
func (c *LingCombatState) TickCombatFrame(dt, now float64, enemies []*enemy, availableSquadDeploySlots *int, verdict *Verdict) {
	if dt <= 0 {
		return
	}

	// 1. SP 自然充能
	if !c.SkillActive {
		c.SkillSP += dt
		if c.Deployment.Config.Slot == 2 {
			// 充能型技能
			if c.SkillSP >= c.SkillMaxSP {
				if c.SkillCharges < c.Deployment.Config.S2MaxCharges {
					c.SkillCharges++
					c.SkillSP -= c.SkillMaxSP
				} else {
					c.SkillSP = c.SkillMaxSP
				}
			}
		} else {
			if c.SkillSP >= c.SkillMaxSP {
				c.SkillSP = c.SkillMaxSP
			}
		}
	} else {
		// 技能持续时间递减
		c.SkillTimer -= dt
		if c.SkillTimer <= 0 {
			c.SkillActive = false
			c.SkillTimer = 0
			// 技3 结束时令获得 1 个召唤物
			if c.Deployment.Config.Slot == 3 {
				c.Deployment.AddInventory(c.Deployment.Config.S3SupplyCnt)
			}
		}
	}

	// 2. 技3 激活态下弦惊的周期性四格法术脉冲
	if c.SkillActive && c.Deployment.Config.Slot == 3 {
		pulseInterval := c.Deployment.Config.S3PulseInterval // 0.5s
		baseATK := c.EffectiveOwnerAtk()
		pulseScale := c.Deployment.Config.S3PulseScale // 20% 令攻击力

		for _, t := range c.Deployment.ActiveTokens() {
			if t.TokenKey != lingTokenSoul3 {
				continue
			}
			t.PulseTimer += dt
			for pulseInterval > 0 && t.PulseTimer >= pulseInterval {
				t.PulseTimer -= pulseInterval
				// 对周围十字四格敌人造成伤害
				c.pulseAOE(nil, t.Cell, baseATK, pulseScale, enemies, now, verdict)
			}
		}
	}
}

// pulseAOE 对指定坐标周围四格进行法术伤害判定
func (c *LingCombatState) pulseAOE(op *operator, center Cell, baseATK, scale float64, enemies []*enemy, now float64, verdict *Verdict) {
	crossOffsets := [][2]int{{0, 1}, {0, -1}, {1, 0}, {-1, 0}}
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		// 检查是否在周围四格
		dx, dy := e.cell()
		dx -= center[0]
		dy -= center[1]
		for _, off := range crossOffsets {
			if dx == off[0] && dy == off[1] {
				lingApplyMagicDamage(op, baseATK, scale, e, now, verdict)
				break
			}
		}
	}
}

func syncLingSPToOperator(op *operator) {
	if op == nil || op.lingState == nil {
		return
	}
	st := op.lingState
	if st.PendingTalent2SP > 0 {
		gain := st.PendingTalent2SP
		st.PendingTalent2SP = 0
		if sk := op.spec.Skill; sk != nil && !sk.Passive && sk.SPCost > 0 {
			if !op.skillActive || sk.MaxCharge > 1 || st.Deployment.Config.Slot == 2 {
				cap := sk.SPCost * math.Max(1, float64(sk.MaxCharge))
				op.sp = op.spClock.AddNumeric(op.sp, gain, cap)
			}
		}
	}
	if sk := op.spec.Skill; sk != nil {
		st.SkillMaxSP = sk.SPCost
		st.SkillSP = op.sp
		if st.Deployment.Config.Slot == 2 && sk.SPCost > 0 {
			maxCharge := sk.MaxCharge
			if maxCharge < 1 {
				maxCharge = 1
			}
			charges := 0
			for charges < maxCharge && op.spClock.ReadyNumeric(op.sp, float64(charges+1)*sk.SPCost) {
				charges++
			}
			st.SkillCharges = charges
		}
	}
}

// lingSimTick 驱动令（char_2023_ling）及已部署召唤物实例在主循环阶段 5.6 的逐帧状态同步与推进。
func lingSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != lingCharID || op.lingState == nil {
			continue
		}
		st := op.lingState
		if !op.alive() {
			st.CleanupOnExit()
			continue
		}

		// 1. 清理血量归零或已撤退的召唤物并结算第二天赋
		for _, tok := range st.Deployment.Tokens {
			if tok == nil || !tok.Alive {
				continue
			}
			if tok.SimOp != nil {
				tok.CurrentHp = tok.SimOp.hp
				tok.MaxHp = tok.SimOp.maxHP()
				if !tok.SimOp.alive() {
					reason := LingRecycleDefeated
					if tok.SimOp.retreated {
						reason = LingRecycleRetreat
					}
					st.NotifyTokenRemoval(tok, reason, nil)
				}
			} else if tok.CurrentHp <= 0 {
				st.NotifyTokenRemoval(tok, LingRecycleDefeated, nil)
			}
		}
		syncLingSPToOperator(op)

		// 2. 同步技能状态（生产 Spec 由 skillTick 驱动，无 SkillSpec 夹具则推进本地状态机）
		if op.spec.Skill != nil {
			st.SkillActive = op.skillActive
			st.SkillTimer = op.skillTimer
		} else {
			prevActive := st.SkillActive
			if st.SkillActive {
				st.SkillTimer -= dt
				if st.SkillTimer <= 0 {
					st.SkillActive = false
					st.SkillTimer = 0
					if st.Deployment.Config.Slot == 3 {
						st.Deployment.AddInventory(st.Deployment.Config.S3SupplyCnt)
					}
				}
			}
			op.skillActive = st.SkillActive
			_ = prevActive
		}

		// 3. 推进在场召唤物普攻（仅无 SimOp 夹具路径）与技 3 弦惊四格脉冲
		pulseInterval := st.Deployment.Config.S3PulseInterval
		pulseScale := st.Deployment.Config.S3PulseScale
		ownerAtk := op.atk()
		for _, tok := range st.Deployment.ActiveTokens() {
			if tok.SimOp == nil {
				tokAtk, _, tokAspd, isMagic := st.EffectiveTokenStats(tok)
				if tok.BaseAttackTime > 0 {
					tokInterval := tok.BaseAttackTime * (100.0 / clampASPD(tokAspd))
					tok.AttackTimer += dt
					if tok.AttackTimer >= tokInterval {
						tgts := lingPickTargetsInRange(lingTokenRangeCells(tok), nil, enemies, 1)
						if len(tgts) > 0 {
							tok.AttackTimer -= tokInterval
							lingApplyTokenAttackDamage(op, tokAtk, isMagic, tgts[0], t, verdict)
						} else {
							tok.AttackTimer = tokInterval
						}
					}
				}
			}
			if op.skillActive && st.Deployment.Config.Slot == 3 && tok.TokenKey == lingTokenSoul3 && pulseInterval > 0 {
				tok.PulseTimer += dt
				for tok.PulseTimer >= pulseInterval {
					tok.PulseTimer -= pulseInterval
					st.pulseAOE(op, tok.Cell, ownerAtk, pulseScale, enemies, t, verdict)
				}
			}
		}
	}
}

func normalizeLingDirection(dir string, owner *operator) (LingDirection, error) {
	if strings.TrimSpace(dir) == "" {
		if owner != nil && owner.lingState != nil && owner.lingState.Deployment.Config.OwnerDirection != "" {
			return normalizeLingDirection(owner.lingState.Deployment.Config.OwnerDirection, nil)
		}
		return LingDirRight, nil
	}
	switch strings.ToLower(strings.TrimSpace(dir)) {
	case "right":
		return LingDirRight, nil
	case "left":
		return LingDirLeft, nil
	case "up":
		return LingDirUp, nil
	case "down":
		return LingDirDown, nil
	default:
		return "", fmt.Errorf("ling entity deploy: invalid direction %q", dir)
	}
}

func syncLingTokenToSimOp(tok *LingTokenEntity) {
	if tok == nil || tok.SimOp == nil {
		return
	}
	s := tok.SimOp
	s.deploySlots = tok.DeploySlots
	s.spec.MaxHP = tok.MaxHp
	s.hp = tok.CurrentHp
	s.spec.ATK = tok.Atk
	s.spec.DEF = tok.Def
	s.spec.RES = tok.MagicResistance
	s.spec.AttackInterval = tok.BaseAttackTime
	s.spec.BlockCnt = tok.BlockCnt
	if tok.TokenKey == lingTokenSoul2 || tok.Form == LingFormFused {
		s.spec.DamageType = "MAGIC"
	} else {
		s.spec.DamageType = "PHYSICAL"
	}
}

// lingDeployEntity 处理 M-X1 EntityDeploys 中归属令（char_2023_ling）的召唤物部署与 S3 弦惊合体。
func lingDeployEntity(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if owner == nil || owner.lingState == nil {
		return false, fmt.Errorf("ling entity deploy: owner missing lingState")
	}
	st := owner.lingState
	cfg := st.Deployment.Config
	tokenKey := req.TokenKey
	if tokenKey == "" {
		tokenKey = cfg.TokenKey
	}
	who := tokenKey
	if req.Template != nil && req.Template.Name != "" {
		who = req.Template.Name
	}
	if !owner.alive() {
		ctx.RecordRejection(who, fmt.Sprintf("归属干员未在场（%s）", owner.spec.Name))
		return true, nil
	}
	if req.TokenKey != "" && req.TokenKey != cfg.TokenKey {
		ctx.RecordRejection(who, fmt.Sprintf("令当前装备技能(%d)仅可部署 %s", cfg.Slot, cfg.TokenKey))
		return true, nil
	}
	dir, err := normalizeLingDirection(req.Direction, owner)
	if err != nil {
		return true, err
	}
	if ctx.Spec != nil && len(ctx.Spec.HighlandCells) > 0 {
		isHighland := inCells(ctx.Spec.HighlandCells, req.Position)
		if cfg.Slot == 2 && !isHighland {
			ctx.RecordRejection(who, "逍遥须部署在高台格")
			return true, nil
		}
		if cfg.Slot != 2 && isHighland {
			ctx.RecordRejection(who, "清平/弦惊须部署在地面格")
			return true, nil
		}
	}
	if st.Deployment.Inventory <= 0 {
		ctx.RecordRejection(who, "令召唤物库存不足")
		return true, nil
	}

	var fusionTarget *LingTokenEntity
	if ctx.Ops != nil {
		for _, o := range *ctx.Ops {
			if o == nil || !o.alive() {
				continue
			}
			if cellOf(o.cell) == req.Position {
				if cfg.Slot == 3 && o.isSummon && o.owner == owner && o.lingToken != nil &&
					o.lingToken.Form == LingFormNormal && o.lingToken.TokenKey == lingTokenSoul3 {
					fusionTarget = o.lingToken
					break
				}
				ctx.RecordRejection(who, "目标格位已被占用")
				return true, nil
			}
		}
	}
	if fusionTarget == nil && cfg.Slot == 3 {
		fusionTarget = st.Deployment.CheckFusionTarget(Cell(req.Position), dir)
	}

	if fusionTarget != nil {
		extraSlots := cfg.FusionDeploySlots - fusionTarget.DeploySlots
		if extraSlots < 0 {
			extraSlots = 0
		}
		if !ctx.CanOccupySlots(extraSlots) {
			ctx.RecordRejection(who, fmt.Sprintf("部署位已满（同时上限 %d，合体需额外 %d）", ctx.Spec.DeployLimit, extraSlots))
			return true, nil
		}
	} else {
		if st.Deployment.ActiveTokenCount() >= cfg.FieldMax {
			ctx.RecordRejection(who, fmt.Sprintf("令在场召唤物已达上限（%d）", cfg.FieldMax))
			return true, nil
		}
		if !ctx.CanOccupySlots(1) {
			ctx.RecordRejection(who, fmt.Sprintf("部署位已满（同时上限 %d，需要 1）", ctx.Spec.DeployLimit))
			return true, nil
		}
	}

	needCost := int(math.Round(cfg.TokenCost))
	if needCost <= 0 && req.Cost > 0 {
		needCost = req.Cost
	}
	if needCost > 0 && !ctx.SpendCost(needCost) {
		ctx.RecordCostDenied(who, needCost)
		return true, nil
	}

	if fusionTarget != nil {
		st.Deployment.Inventory--
		st.Deployment.ApplyFusionUpgrade(fusionTarget)
		syncLingTokenToSimOp(fusionTarget)
		st.triggerTalent2()
		syncLingSPToOperator(owner)
		targetName := who
		if fusionTarget.SimOp != nil && fusionTarget.SimOp.spec.Name != "" {
			targetName = fusionTarget.SimOp.spec.Name
		}
		ctx.RecordEvent("ling_token_fusion", targetName)
		trace("LING-FUSION t=%.4f owner=%s target=%s cell=%d,%d slots=%d cost=%d",
			ctx.T, owner.spec.Name, targetName, fusionTarget.Cell[0], fusionTarget.Cell[1], fusionTarget.DeploySlots, needCost)
		return true, nil
	}

	posType := LingPosMelee
	dmgType := "PHYSICAL"
	if cfg.Slot == 2 {
		posType = LingPosRanged
		dmgType = "MAGIC"
	}
	tok := &LingTokenEntity{
		ID:              st.Deployment.NextTokenID,
		Owner:           st.Deployment.Owner,
		TokenKey:        cfg.TokenKey,
		Name:            who,
		Cell:            Cell(req.Position),
		Direction:       dir,
		Position:        posType,
		Form:            LingFormNormal,
		MaxHp:           cfg.TokenMaxHp,
		CurrentHp:       cfg.TokenMaxHp,
		Atk:             cfg.TokenAtk,
		Def:             cfg.TokenDef,
		MagicResistance: cfg.TokenMagicResist,
		BlockCnt:        cfg.TokenBlockCnt,
		BaseAttackTime:  cfg.TokenBaseAtkTime,
		DeploySlots:     1,
		DeployTime:      ctx.T,
		Alive:           true,
	}
	tokenSpec := OperatorSpec{
		CharID:            cfg.TokenKey,
		Name:              who,
		Cell:              req.Position,
		MaxHP:             tok.MaxHp,
		ATK:               tok.Atk,
		DEF:               tok.Def,
		RES:               tok.MagicResistance,
		AttackInterval:    tok.BaseAttackTime,
		DamageType:        dmgType,
		BlockCnt:          tok.BlockCnt,
		DeployCost:        needCost,
		AttacksAllBlocked: cfg.Slot == 3,
		Range:             lingTokenRangeCells(tok),
	}
	summon, err := ctx.SpawnSummon(owner, tokenSpec, 1, needCost)
	if err != nil {
		return true, err
	}
	st.Deployment.Inventory--
	st.Deployment.NextTokenID++
	tok.SimOp = summon
	summon.lingToken = tok
	st.Deployment.Tokens = append(st.Deployment.Tokens, tok)
	ctx.RecordEvent("entity_deploy", summon.spec.Name)
	trace("LING-ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d dir=%s slots=1 cost=%d inv=%d",
		ctx.T, owner.spec.Name, summon.spec.Name, req.Position[0], req.Position[1], dir, needCost, st.Deployment.Inventory)
	return true, nil
}
