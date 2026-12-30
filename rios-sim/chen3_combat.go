package main

import (
	"fmt"
	"math"
	"rios-sim/num"
)

type chen3CombatState struct {
	Config chen3RuntimeConfig

	// 部署与本体状态
	Owner          string
	Position       Cell
	Direction      string
	OriginalPos    Cell
	SkillActive    bool
	SkillTimer     float64
	AttackCooldown float64
	Walkable       func(x, y int) bool

	// 天赋2 寒暑觉知
	TimeSinceLastDamage float64
	HasDodgeCharge      bool // 闪避下次物理/法术攻击

	// 技1 沉默记录（持续至技能结束）
	SilencedTargets map[int]*enemy

	// 技2 绝影状态机
	S2Slashing    bool
	S2StrikesLeft int
	S2SlashTimer  float64
	S2Target      *enemy
	S2RespawnBuff bool
	S2BuffTimer   float64

	// 技3 剑气
	Qi *chen3Qi
}

func newChen3CombatState(owner string, pos Cell, dir string, cfg chen3RuntimeConfig) *chen3CombatState {
	return &chen3CombatState{
		Config:          cfg,
		Owner:           owner,
		Position:        pos,
		Direction:       dir,
		OriginalPos:     pos,
		SilencedTargets: make(map[int]*enemy),
	}
}

// OnDamageTaken 当陈受到伤害时调用（用于天赋2重置计时）
func (c *chen3CombatState) OnDamageTaken() {
	c.TimeSinceLastDamage = 0
}

// TickTalent2 推进天赋2计时器并返回是否产生治疗/闪避充能
func (c *chen3CombatState) TickTalent2(dt float64, atk float64) (healed float64, gotDodge bool) {
	return c.TickTalent2WithRNG(dt, atk, nil)
}

// TickTalent2WithRNG 使用确定性 RNG 采样推进天赋2计时器并返回治疗量与闪避充能状态
func (c *chen3CombatState) TickTalent2WithRNG(dt float64, atk float64, rng *probRNG) (healed float64, gotDodge bool) {
	if c.Config.Talent2Interval <= 0 {
		return 0, false
	}
	c.TimeSinceLastDamage += dt
	if c.TimeSinceLastDamage >= c.Config.Talent2Interval {
		c.TimeSinceLastDamage -= c.Config.Talent2Interval
		c.HasDodgeCharge = true
		minInt := int(math.Round(c.Config.Talent2HealMinAtk))
		maxInt := int(math.Round(c.Config.Talent2HealMaxAtk))
		var healScale float64
		if maxInt > minInt {
			if rng != nil {
				picked := minInt + rng.pick(maxInt-minInt)
				healScale = float64(picked) / 100.0
			} else {
				healScale = (c.Config.Talent2HealMinAtk + c.Config.Talent2HealMaxAtk) / 2.0 / 100.0
			}
		} else {
			healScale = c.Config.Talent2HealMinAtk / 100.0
		}
		healAmount := atk * healScale
		return healAmount, true
	}
	return 0, false
}

// CheckAndConsumeDodge 检查并消耗天赋2或技2的闪避
func (c *chen3CombatState) CheckAndConsumeDodge(isPhysicalOrMagic bool) bool {
	return c.CheckAndConsumeDodgeWithRNG(isPhysicalOrMagic, nil)
}

// CheckAndConsumeDodgeWithRNG 使用确定性 RNG 检查并消耗天赋2或技2的闪避
func (c *chen3CombatState) CheckAndConsumeDodgeWithRNG(isPhysicalOrMagic bool, rng *probRNG) bool {
	if !isPhysicalOrMagic {
		return false
	}
	// 技2斩后闪避概率
	if c.S2RespawnBuff && c.Config.S2RespawnProb > 0 {
		if rng != nil {
			if rng.chance(c.Config.S2RespawnProb) {
				return true
			}
		} else if c.Config.S2RespawnProb >= 1.0 {
			return true
		}
	}
	// 天赋2必闪1次
	if c.HasDodgeCharge {
		c.HasDodgeCharge = false
		return true
	}
	return false
}

// SilenceTarget 在技1期间对非沉默免疫目标施加沉默，并登记以便技能结束时恢复
func (c *chen3CombatState) SilenceTarget(e *enemy) {
	if e == nil || e.spec.Immunities["silenceImmune"] {
		return
	}
	e.refraction.Silence(true)
	if c.SilencedTargets == nil {
		c.SilencedTargets = make(map[int]*enemy)
	}
	c.SilencedTargets[e.index] = e
}

// ClearSilencedTargets 解除本技能期间施加的沉默状态
func (c *chen3CombatState) ClearSilencedTargets() {
	for idx, e := range c.SilencedTargets {
		if e != nil {
			e.refraction.Silence(false)
		}
		delete(c.SilencedTargets, idx)
	}
}

// CleanupOnExit 在干员离场（阵亡或撤退）时立即清理剑气、技能状态与沉默减益
func (c *chen3CombatState) CleanupOnExit() {
	c.SkillActive = false
	c.SkillTimer = 0
	c.S2Slashing = false
	c.S2SlashTimer = 0
	c.S2RespawnBuff = false
	c.S2BuffTimer = 0
	c.Qi = nil
	c.ClearSilencedTargets()
}

// ActivateSkill 开启技能
func (c *chen3CombatState) ActivateSkill(atk float64) error {
	if c.SkillActive {
		return fmt.Errorf("chen3 skill already active")
	}
	c.SkillActive = true
	switch c.Config.Slot {
	case 1:
		if c.Config.S1Duration > 0 {
			c.SkillTimer = c.Config.S1Duration
		} else {
			c.SkillTimer = 18.0
		}
	case 2:
		c.SkillTimer = c.Config.S2Duration
		c.S2Slashing = true
		c.S2StrikesLeft = c.Config.S2Strikes
		c.S2SlashTimer = 0
		c.S2Target = nil
		c.OriginalPos = c.Position
	case 3:
		c.SkillTimer = c.Config.S3Duration
		// 释放剑气
		c.Qi = newChen3Qi(c.Owner, c.Position, c.Direction, atk, c.Config.S3ProjectileMinAtkScale, c.Config.S3HPRatio, c.Config.S3QiSpeed)
	}
	return nil
}

// EndSkill 技能结束处理
func (c *chen3CombatState) EndSkill(targetDeployable bool) {
	c.SkillActive = false
	c.SkillTimer = 0
	c.ClearSilencedTargets()
	if c.Config.Slot == 2 {
		c.S2Slashing = false
		c.S2SlashTimer = 0
		if c.S2Target != nil && c.S2Target.hp > 0 && targetDeployable {
			tx, ty := c.S2Target.cell()
			c.Position = Cell{tx, ty}
		} else {
			c.Position = c.OriginalPos
		}
		// 触发斩后增益
		c.S2RespawnBuff = true
		c.S2BuffTimer = 10.0 // 持续增益
	} else if c.Config.Slot == 3 {
		c.Qi = nil
	}
}

// TickSkill 技能时间推进
func (c *chen3CombatState) TickSkill(dt float64, targetDeployable bool) {
	if c.SkillActive {
		c.SkillTimer -= dt
		if c.SkillTimer <= 0 {
			c.EndSkill(targetDeployable)
		}
	}
	if c.S2RespawnBuff {
		c.S2BuffTimer -= dt
		if c.S2BuffTimer <= 0 {
			c.S2RespawnBuff = false
		}
	}
}

func chen3NearestEnemyInRange(origin [2]float64, enemies []*enemy, rangeCells [][2]int, exclude *enemy) *enemy {
	var best *enemy
	bestDist := math.Inf(1)
	for _, e := range enemies {
		if e == nil || e == exclude || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if len(rangeCells) > 0 {
			ex, ey := e.cell()
			if !inCells(rangeCells, [2]int{ex, ey}) {
				continue
			}
		}
		d := num.Hypot(e.position[0]-origin[0], e.position[1]-origin[1])
		if d < bestDist {
			bestDist = d
			best = e
		}
	}
	return best
}

// TickS2 推进技2斩击结算（供运行期调用）
func (c *chen3CombatState) TickS2(dt float64, op *operator, enemies []*enemy, rangeCells [][2]int, t float64, verdict *Verdict) {
	if !c.SkillActive || c.Config.Slot != 2 || !c.S2Slashing || c.S2StrikesLeft <= 0 || op == nil {
		return
	}
	strikes := c.Config.S2Strikes
	if strikes <= 0 {
		strikes = 10
	}
	dur := c.Config.S2Duration
	if dur <= 0 {
		dur = 6.0
	}
	cadence := dur / float64(strikes)
	c.S2SlashTimer += dt
	for c.S2SlashTimer+1e-9 >= cadence && c.S2StrikesLeft > 0 {
		c.S2SlashTimer -= cadence
		if c.S2SlashTimer < 0 {
			c.S2SlashTimer = 0
		}
		if c.S2Target == nil || !c.S2Target.alive() || c.S2Target.leaked || c.S2Target.offMap {
			c.S2Target = chen3NearestEnemyInRange([2]float64{float64(c.Position[0]), float64(c.Position[1])}, enemies, rangeCells, nil)
		}
		if c.S2Target == nil {
			continue
		}
		target := c.S2Target
		dmgType := "MAGIC"
		var dmg float64
		if c.Config.Talent1Weak {
			dmg, dmgType = chen3ResolveWeaknessDamage(op.atk(), c.Config.S2AtkScale, 1.0, target, target.def(), target.res(), target.dodgeVs("PHYSICAL"), target.dodgeVs("MAGIC"))
		} else {
			dmg = resolveDamage(op.atk(), "MAGIC", c.Config.S2AtkScale, target.def(), target.res(), target.dodgeVs("MAGIC"))
			dmg += target.logosMagicFlat()
			dmg = applyEnemyMagicFragile(target, "MAGIC", dmg)
		}
		dealt := target.takeTyped(dmg, dmgType, op, false)
		c.S2StrikesLeft--
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
		}
		if !target.alive() {
			if !target.pendingReborn() && verdict != nil {
				target.deathTime = t
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
			}
			// 击倒转移并使剩余斩击次数 +1
			nextTarget := chen3NearestEnemyInRange(target.position, enemies, nil, target)
			if nextTarget != nil {
				c.S2Target = nextTarget
			} else {
				c.S2Target = nil
			}
			c.S2StrikesLeft++
		}
	}
	if c.S2StrikesLeft <= 0 {
		c.S2Slashing = false
	}
}

// EffectiveATKMultiplier 计算陈当前的实际攻击力加成倍率
func (c *chen3CombatState) EffectiveATKMultiplier() float64 {
	mul := 1.0 + c.Config.Talent1Atk
	if c.SkillActive {
		if c.Config.Slot == 1 {
			mul += c.Config.S1AtkScale
		}
	}
	if c.S2RespawnBuff {
		mul += c.Config.S2RespawnAtk
	}
	return mul
}

// EffectiveASPD 计算攻击速度
func (c *chen3CombatState) EffectiveASPD(blockedCount int) float64 {
	aspd := 100.0 + c.Config.Talent1ASPD
	if blockedCount == 0 && c.Config.ModuleUnblockedASPD > 0 {
		aspd += c.Config.ModuleUnblockedASPD
	}
	return aspd
}

// chen3ResolveWeaknessDamage 按赤刃明霄陈天赋一「形意洞照」的弱点伤害口径结算：
// 物理与法术各算一遍（包含对应闪避、连击系数、法术附伤/脆弱与 P3R 相性免疫），取最终伤害更高的那一系。
func chen3ResolveWeaknessDamage(atkBase, hitScale, comboDmgScale float64, target *enemy, targetDEF, targetRES, dodgePhys, dodgeMagic float64) (float64, string) {
	phys := resolveDamage(atkBase, "PHYSICAL", hitScale, targetDEF, targetRES, dodgePhys) * comboDmgScale
	if target != nil && target.p3rImmune("physical") {
		phys = 0
	}
	magic := resolveDamage(atkBase, "MAGIC", hitScale, targetDEF, targetRES, dodgeMagic) * comboDmgScale
	if target != nil {
		magic += target.logosMagicFlat()
		magic = applyEnemyMagicFragile(target, "MAGIC", magic)
		if target.p3rImmune("magical") {
			magic = 0
		}
	}
	if magic > phys {
		return magic, "MAGIC"
	}
	return phys, "PHYSICAL"
}
