package main

import (
	"math"

	"rios-sim/num"
)

// wisdelSimTick 驱动维什戴尔及场上魂灵之影在主战斗循环中的逐帧状态同步与协同
func wisdelSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != wisdelCharID || op.wisdelState == nil {
			continue
		}
		st := op.wisdelState

		if !op.alive() {
			st.EndSkill()
			st.Wards = nil
			clear(st.MarkedEnemies)
			continue
		}

		st.Pos = Cell{int(op.cell[0]), int(op.cell[1])}

		// 清理已死亡/漏怪/离场敌人的残影标记
		for e := range st.MarkedEnemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				delete(st.MarkedEnemies, e)
			}
		}

		// 同步技能开启状态与 S2 过载相位
		if op.spec.Skill != nil {
			if op.skillActive {
				st.SkillActive = true
				switch st.Config.Slot {
				case 2:
					if op.spec.Skill.Duration > 0 {
						st.SkillDuration = op.spec.Skill.Duration
						elapsed := st.SkillDuration - op.skillTimer
						if elapsed < 0 {
							elapsed = 0
						}
						st.SkillTimer = elapsed
						st.OverdrivePhase = elapsed >= st.SkillDuration/2.0
					} else {
						st.Tick(dt)
					}
				case 3:
					if op.ammoLeft > 0 {
						st.SkillAmmo = op.ammoLeft
					}
				}
			} else if st.SkillActive {
				st.EndSkill()
			}
		} else if st.SkillActive {
			st.Tick(dt)
			op.skillActive = st.SkillActive
		}

		// 若测试夹具或运行期存在魂灵之影，推进其协同攻击、停顿、附着与 V-2 确定性回技力
		if len(st.Wards) > 0 {
			rangeCells := op.targetRange()
			inRange := func(pos Cell) bool {
				return inCells(rangeCells, [2]int{pos[0], pos[1]})
			}
			for _, w := range st.Wards {
				if w == nil || !w.Alive || w.HP <= 0 {
					continue
				}
				events, err := w.Tick(dt, inRange, enemies)
				if err != nil {
					continue
				}
				for _, ev := range events {
					tgt := ev.TargetEnemy
					if tgt == nil || !tgt.alive() || tgt.leaked || tgt.offMap {
						continue
					}
					dmg := resolveDamage(ev.Damage, "MAGIC", 1.0, tgt.spec.DEF, tgt.res(), tgt.dodgeVs("MAGIC"))
					dealt := tgt.take(dmg, op)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
						if !tgt.alive() && !tgt.pendingReborn() {
							tgt.deathTime = t
							verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: tgt.spec.Name})
						}
					}
					if tgt.alive() && ev.SluggishTime > 0 {
						tgt.sluggishTimer = math.Max(tgt.sluggishTimer, ev.SluggishTime)
					}
					if tgt.alive() && ev.AttachMark && (st.Config.HasTalent1 || st.Config.TalentBombAtkScale > 0) {
						st.MarkedEnemies[tgt] = true
					}
					if !op.skillActive && op.spec.Skill != nil && !op.spec.Skill.Passive && op.spec.Skill.SPCost > 0 {
						spGain := ev.SPGranted
						if w.SpMax > w.SpMin {
							span := int(math.Floor(w.SpMax - w.SpMin))
							if span > 0 {
								spGain = w.SpMin + float64(op.ensureProbRNG().pick(span))
							}
						}
						if spGain > 0 {
							cap := op.spec.Skill.SPCost * math.Max(1, float64(op.spec.Skill.MaxCharge))
							op.sp = op.spClock.AddNumeric(op.sp, spGain, cap)
						}
					}
				}
			}
		}
	}
}

// wisdelExecuteAttack 在主循环出手阶段结算维什戴尔的普攻、余震、残影爆破与技能弹药消耗
func wisdelExecuteAttack(op *operator, targets []*enemy, enemies []*enemy, t float64, verdict *Verdict) {
	st := op.wisdelState
	if st == nil || len(targets) == 0 {
		return
	}
	effAtk := op.atk()
	applyInstance := func(inst WisdelDamageInstance) {
		tgt := inst.TargetEnemy
		if tgt == nil || !tgt.alive() || tgt.leaked || tgt.offMap {
			return
		}
		dmg := resolveDamage(inst.Damage, "PHYSICAL", 1.0, tgt.spec.DEF, tgt.res(), tgt.dodgeVs("PHYSICAL"))
		dealt := tgt.take(dmg, op)
		if dealt > 0 && verdict != nil {
			verdict.DamageDealt += dealt
			if !tgt.alive() && !tgt.pendingReborn() {
				tgt.deathTime = t
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "kill", Who: tgt.spec.Name,
				})
			}
		}
		if inst.StunDuration > 0 && tgt.alive() {
			tgt.applyStun(inst.StunDuration)
		}
	}

	// S2 过载阶段：随机攻击范围内地面目标的 4 连发
	if (op.skillActive || st.SkillActive) && st.Config.Slot == 2 && st.OverdrivePhase {
		seen := make(map[*enemy]bool, len(op.blocking)+len(targets))
		var candidates []*enemy
		for _, e := range op.blocking {
			if e != nil && e.alive() && !e.leaked && !e.offMap && !e.spec.IsFlying && !seen[e] {
				seen[e] = true
				candidates = append(candidates, e)
			}
		}
		rangeCells := op.targetRange()
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying || seen[e] {
				continue
			}
			ecell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
			if inCells(rangeCells, ecell) {
				seen[e] = true
				candidates = append(candidates, e)
			}
		}
		if len(candidates) == 0 {
			candidates = targets
		}
		instances := st.AttackOverdrive(effAtk, candidates, func(n int) int {
			return op.ensureProbRNG().pick(n)
		})
		for _, inst := range instances {
			applyInstance(inst)
		}
		spOnAttack(op)
		return
	}

	splashRadius := st.Config.TalentBombRadius
	if splashRadius <= 0 {
		splashRadius = 1.1
	}

	for _, primary := range targets {
		if primary == nil || !primary.alive() || primary.leaked || primary.offMap {
			continue
		}
		var nearby []*enemy
		for _, e := range enemies {
			if e == nil || e == primary || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
				continue
			}
			if num.Hypot(e.position[0]-primary.position[0], e.position[1]-primary.position[1]) <= splashRadius {
				nearby = append(nearby, e)
			}
		}
		instances, err := st.AttackWith(effAtk, primary, nearby, func(prob float64) bool {
			return op.probChance(prob, "talent_proc", t, verdict)
		})
		if err != nil {
			continue
		}
		for _, inst := range instances {
			applyInstance(inst)
		}
	}

	spOnAttack(op)
	if op.skillActive && st.Config.Slot == 1 {
		deactivate(op)
	}
	if op.skillActive && st.Config.Slot == 3 {
		if op.ammoLeft > 0 {
			op.ammoLeft--
			st.SkillAmmo = op.ammoLeft
		}
		if (op.spec.Skill != nil && op.ammoLeft <= 0) || !st.SkillActive {
			deactivate(op)
		}
	}
}
