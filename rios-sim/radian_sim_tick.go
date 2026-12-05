package main

import (
	"fmt"
	"math"
)

// RadianSimTickResult 记录一个 sim tick 内电弧体系产生的动作与事件
type RadianSimTickResult struct {
	DamageEvents []RadianDamageEvent
	TokensKilled []uint64
	SkillEnded   bool
}

type RadianDamageEvent struct {
	SourceID        string  // "radian" 或 token key
	TargetID        string  // 敌人 ID
	Damage          float64 // 伤害量
	IsMagic         bool    // 是否法术伤害
	ApplySluggish   float64 // 施加停顿持续时间 (0.0 表示无)
	ApplyFragile    float64 // 施加法术脆弱持续时间 (0.0 表示无)
	FragileScale    float64 // 脆弱倍率加成 (1.1 ~ 1.35)
}

// TickRadian 执行电弧及其召唤物的一个逻辑帧更新 (dt 通常为 1.0/30.0 秒)
func (c *RadianCombatState) TickRadian(dt float64, now float64, availableSquadDeploySlots *int) RadianSimTickResult {
	res := RadianSimTickResult{}

	// 1. 技能持续与 SP 回复推进
	if c.SkillActive {
		c.SkillTimer -= dt
		if c.SkillTimer <= 1e-6 {
			c.FinishSkill(now)
			res.SkillEnded = true
		}
	} else {
		// 常态自动自然回复 SP (1.0 SP/s)
		if c.SkillSP < c.SkillMaxSP {
			c.SkillSP = math.Min(c.SkillMaxSP, c.SkillSP+dt*1.0)
		}
	}

	// 2. 召唤物攻击与计时推进
	for _, t := range c.Deployment.ActiveTokens() {
		if !t.Alive {
			continue
		}
		if t.AttackTimer > 0 {
			t.AttackTimer -= dt
		}
	}

	return res
}

// RadianHitTarget 统一计算对目标的攻击伤害与弱化效果
func (c *RadianCombatState) RadianHitTarget(t *RadianTokenEntity, targetID string, enemyRes float64) RadianDamageEvent {
	var atk, def, aspd float64
	var isMagic bool
	sourceID := "radian"

	if t != nil {
		atk, def, aspd, isMagic = c.EffectiveTokenStats(t)
		sourceID = fmt.Sprintf("radian_token_%d", t.ID)
		_ = def
		_ = aspd
	} else {
		effAtk, _ := c.EffectiveOwnerStats()
		atk = effAtk
		isMagic = true // 电弧特性：攻击造成法术伤害
	}

	// 计算基础伤害
	dmg := atk
	if isMagic {
		// 法术减伤公式: dmg * (100 - res) / 100，最低 5% 伤害保底
		resRatio := math.Max(0.0, (100.0-enemyRes)/100.0)
		dmg = math.Max(atk*0.05, atk*resRatio)
	}

	evt := RadianDamageEvent{
		SourceID: sourceID,
		TargetID: targetID,
		Damage:   dmg,
		IsMagic:  isMagic,
	}

	// 技能三【手牵手】效果：对敌人造成法术伤害时，施加停顿与法术脆弱
	if c.SkillActive && c.Deployment.Config.Slot == 3 && isMagic {
		evt.ApplySluggish = c.Deployment.Config.S3SluggishDuration
		evt.ApplyFragile = c.Deployment.Config.S3MagicFragileDuration
		evt.FragileScale = c.Deployment.Config.S3DamageScale
		// 受到法术脆弱倍率加成
		evt.Damage *= evt.FragileScale
	}

	return evt
}

func applyRadianS3Debuffs(target *enemy, cfg radianRuntimeConfig) {
	if target == nil || !target.alive() {
		return
	}
	if cfg.S3SluggishDuration > 0 {
		target.sluggishTimer = math.Max(target.sluggishTimer, cfg.S3SluggishDuration)
	}
	if ratio := cfg.S3DamageScale - 1.0; ratio > 0 && cfg.S3MagicFragileDuration > 0 {
		target.magicFragile.Add("radian_s3_magic_fragile", ratio, cfg.S3MagicFragileDuration)
	}
}

func radianTokenRangeCells(tok *RadianTokenEntity) [][2]int {
	if tok == nil {
		return nil
	}
	var offsets []Cell
	switch tok.TokenKey {
	case radianTokenTower1:
		offsets = []Cell{{0, 0}}
	case radianTokenTower2:
		offsets = []Cell{{0, 0}, {1, 0}, {2, 0}, {3, 0}}
	case radianTokenTower3:
		offsets = []Cell{
			{0, -1}, {1, -1}, {2, -1},
			{0, 0}, {1, 0}, {2, 0}, {3, 0},
			{0, 1}, {1, 1}, {2, 1},
		}
	default:
		offsets = []Cell{{0, 0}}
	}
	dir := string(tok.Direction)
	if dir == "" {
		dir = string(RadianDirRight)
	}
	fp, err := Footprint(offsets, dir, tok.Cell[0], tok.Cell[1])
	if err != nil {
		return [][2]int{{tok.Cell[0], tok.Cell[1]}}
	}
	out := make([][2]int, len(fp))
	for i, c := range fp {
		out[i] = [2]int{c[0], c[1]}
	}
	return out
}

func pickRadianTokenTarget(tok *RadianTokenEntity, enemies []*enemy) *enemy {
	cells := radianTokenRangeCells(tok)
	if len(cells) == 0 {
		return nil
	}
	var best *enemy
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(cells, ec) {
			continue
		}
		if best == nil ||
			e.spec.TauntLevel > best.spec.TauntLevel ||
			(e.spec.TauntLevel == best.spec.TauntLevel && e.progress > best.progress) {
			best = e
		}
	}
	return best
}

// radianSimTick 在主循环阶段 5.6 驱动电弧及已有召唤塔实例的逐帧推进与伤害结算。
func radianSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != radianCharID || op.radianState == nil {
			continue
		}
		st := op.radianState
		if !op.alive() {
			st.CleanupOnExit(nil)
			continue
		}
		st.OwnerHp = op.hp

		if op.spec.Skill != nil {
			// 生产 SkillSpec 路径由 skillTickFrame 推进 op.sp 与 op.skillTimer；
			// 这里同步状态后调用 TickRadian 推进塔攻击计时，避免双重计时或双重回 SP。
			st.SkillMaxSP = op.spec.Skill.SPCost
			if op.skillActive {
				st.SkillActive = true
				// 确保 TickRadian 不会在 op.skillActive 仍为真时提前调用 FinishSkill；
				// 生产路径的收技统一由 skillTickFrame -> deactivate -> OnSkillDeactivate 触发。
				rem := op.skillTimer
				if rem <= 1e-6 {
					rem = 1.0
				}
				st.SkillTimer = rem + dt
			} else {
				if st.SkillActive {
					st.FinishSkill(t)
				}
				st.SkillActive = false
				st.SkillTimer = 0
			}
			_ = st.TickRadian(dt, t, nil)
			st.SkillSP = op.sp
		} else {
			_ = st.TickRadian(dt, t, nil)
			op.skillActive = st.SkillActive
		}

		for _, tok := range st.Deployment.ActiveTokens() {
			if tok == nil || !tok.Alive {
				continue
			}
			if tok.CurrentHp <= 0 {
				st.NotifyTokenRemoval(tok, nil)
				continue
			}
			if tok.AttackTimer > 1e-9 {
				continue
			}
			tgt := pickRadianTokenTarget(tok, enemies)
			if tgt == nil {
				continue
			}
			atk, _, aspd, isMagic := st.EffectiveTokenStats(tok)
			baseAtkTime := tok.BaseAttackTime
			if baseAtkTime <= 0 {
				baseAtkTime = 1.0
			}
			tok.AttackTimer = math.Max(opsMinInterval, baseAtkTime*100.0/math.Max(aspdMin, aspd))

			dmgType := "PHYSICAL"
			if isMagic {
				dmgType = "MAGIC"
			}
			dmg := resolveDamage(atk, dmgType, 1.0, tgt.spec.DEF, tgt.res(), tgt.dodgeVs(dmgType))
			if dmgType == "MAGIC" {
				dmg += tgt.logosMagicFlat()
				if tgt.magicFragile.Active() {
					dmg = tgt.magicFragile.Apply(dmg)
				}
			}
			dealt := tgt.take(dmg, op)
			if dealt > 0 {
				if verdict != nil {
					verdict.DamageDealt += dealt
					if !tgt.alive() && !tgt.pendingReborn() {
						tgt.deathTime = t
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "kill", Who: tgt.spec.Name,
						})
					}
				}
				if tgt.alive() && (op.skillActive || st.SkillActive) && st.Deployment.Config.Slot == 3 && isMagic {
					applyRadianS3Debuffs(tgt, st.Deployment.Config)
				}
			}
		}
	}
}
