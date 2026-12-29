package main

// asclnSimTick 驱动阿斯卡纶在主战斗循环 sim.go 中的全局逻辑（按 ops 扫描）
func asclnSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != asclnCharID || op.asclnRuntime == nil {
			continue
		}
		rt := op.asclnRuntime
		cfg := rt.Config

		// 若干员已倒下/撤退，清空所有施加的 debuff
		if !op.alive() {
			if len(rt.Debuffs) > 0 {
				rt.ClearAllDebuffs()
			}
			continue
		}

		// 推进干员自身技能持续时间与 S1 充能同步
		if cfg.Slot == 1 {
			rt.SyncS1Charges(op)
		}
		if op.skillActive {
			rt.SkillActive = true
		} else {
			rt.SkillActive = false
		}

		// 第二天赋高台攻速加成由 asclnHandler.ModifyInterval 接入攻击间隔计算。

		// 第一天赋 debuff 推进与 DoT 伤害跳字
		currentAtk := op.atk()
		for _, e := range enemies {
			if e == nil || !e.alive() {
				continue
			}
			st, exists := rt.Debuffs[e.index]
			if !exists || st == nil {
				continue
			}

			// 持续时间递减
			st.RemainingTime -= dt
			if st.RemainingTime <= 0 {
				delete(rt.Debuffs, e.index)
				continue
			}

			// DoT 计时
			st.IntervalTimer += dt
			interval := cfg.T1Interval
			if interval <= 0 {
				interval = 1.0
			}
			for st.IntervalTimer >= interval {
				st.IntervalTimer -= interval
				dotDmg := currentAtk * cfg.T1AtkRatio * float64(st.Stacks)
				res := e.res()
				if res < 0 {
					res = 0
				}
				if res > 100 {
					res = 100
				}
				actualDmg := dotDmg * (1.0 - res/100.0)
				if actualDmg < 0.05*dotDmg {
					actualDmg = 0.05 * dotDmg
				}
				dealt := e.takeTyped(actualDmg, "MAGIC", op, false)
				rt.TotalDoTDamage += dealt
				if verdict != nil {
					verdict.DamageDealt += dealt
				}

				if !e.alive() {
					// Y 模组击倒回复
					if cfg.T1OnKillHpRatio > 0 {
						heal := op.maxHP() * cfg.T1OnKillHpRatio
						op.hp += heal
						if op.hp > op.maxHP() {
							op.hp = op.maxHP()
						}
						rt.TotalHeal += heal
					}
					delete(rt.Debuffs, e.index)
					break
				}
			}
		}
	}
}

// asclnResolveDeaths 在每帧结算期统一处理敌人击倒后的阿斯卡纶专属触发：
// 1. 模组 Y Lv2/3 击倒带有第一天赋效果的敌人时回复生命；
// 2. 技能二「恩赐」开启期间，攻击范围内地面敌人被击倒时向周围传播第一天赋效果。
// 通过 HandledDeaths 保证同一名已死敌人在后续帧不会被重复结算，复活后重新开放。
func asclnResolveDeaths(ops []*operator, enemies []*enemy, t float64, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != asclnCharID || op.asclnRuntime == nil {
			continue
		}
		if !op.alive() {
			continue
		}
		rt := op.asclnRuntime
		cfg := rt.Config
		if rt.HandledDeaths == nil {
			rt.HandledDeaths = make(map[int]bool)
		}
		opRange := op.targetRange()
		for _, e := range enemies {
			if e == nil {
				continue
			}
			if e.alive() {
				delete(rt.HandledDeaths, e.index)
				continue
			}
			if e.leaked || e.offMap {
				rt.HandledDeaths[e.index] = true
				continue
			}
			if rt.HandledDeaths[e.index] {
				continue
			}
			rt.HandledDeaths[e.index] = true

			if heal := rt.OnEnemyKilledByT1(e.index, op.maxHP()); heal > 0 {
				op.heal(heal)
			}
			if op.skillActive && rt.SkillActive && cfg != nil && cfg.Slot == 2 && !e.spec.IsFlying {
				cx, cy := e.cell()
				if inCells(opRange, [2]int{cx, cy}) {
					rt.TriggerS2CorpseExplosion(enemies, e.position)
					if verdict != nil {
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "ascln_s2_corpse_explosion", Who: op.spec.Name,
						})
					}
				}
			}
		}
	}
}
