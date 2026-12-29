package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/num"
)

func buildWisdelWardTokenSpec(owner *operator, pos [2]int, template *OperatorSpec) OperatorSpec {
	var spec OperatorSpec
	if template != nil {
		spec = *template
	}
	if spec.CharID == "" {
		spec.CharID = wisdelTokenID
	}
	if spec.Name == "" {
		spec.Name = "魂灵之影"
	}
	elite, level := 2, 90
	if owner != nil && owner.wisdelState != nil {
		elite = owner.wisdelState.Config.Elite
		level = owner.wisdelState.Config.Level
	} else if owner != nil && owner.spec.WisdelSource != nil {
		elite = owner.spec.WisdelSource.Elite
		level = owner.spec.WisdelSource.Level
	}
	if owner != nil && owner.spec.WisdelSource != nil {
		if stats, ok := interpolateTokenCharStats(owner.spec.WisdelSource.Evidence[wisdelTokenID], elite, level); ok {
			if spec.MaxHP <= 0 {
				spec.MaxHP = stats.MaxHP
			}
			if spec.ATK <= 0 {
				spec.ATK = stats.ATK
			}
			if spec.DEF <= 0 {
				spec.DEF = stats.DEF
			}
			if spec.RES == 0 {
				spec.RES = stats.RES
			}
			if stats.Name != "" && template == nil {
				spec.Name = stats.Name
			}
		}
	}
	if spec.MaxHP <= 0 {
		spec.MaxHP = 3500
	}
	if spec.ATK <= 0 {
		spec.ATK = 777
	}
	if spec.DEF <= 0 {
		spec.DEF = 650
	}
	if spec.RES == 0 {
		spec.RES = 50
	}
	spec.BlockCnt = 0
	spec.AttackInterval = 0
	spec.DamageType = "MAGIC"
	spec.Cell = pos
	spec.Range = [][2]int{pos}
	return spec
}

func isWisdelCellOccupied(ops []*operator, wards []*wisdelWard, cell [2]int) bool {
	for _, op := range ops {
		if op == nil || !op.alive() {
			continue
		}
		if int(math.Round(op.cell[0])) == cell[0] && int(math.Round(op.cell[1])) == cell[1] {
			return true
		}
	}
	for _, w := range wards {
		if w == nil || !w.Alive || w.HP <= 0 {
			continue
		}
		if w.Pos[0] == cell[0] && w.Pos[1] == cell[1] {
			return true
		}
	}
	return false
}

func wisdelIsLegalWardCell(owner *operator, ops []*operator, cell [2]int) bool {
	if owner == nil || owner.wisdelState == nil {
		return false
	}
	if cell[0] == int(math.Round(owner.cell[0])) && cell[1] == int(math.Round(owner.cell[1])) {
		return false
	}
	if !inCells(owner.targetRange(), cell) {
		return false
	}
	if owner.spec.WisdelSource != nil && len(owner.spec.WisdelSource.DeployableCells) > 0 {
		if !inCells(owner.spec.WisdelSource.DeployableCells, cell) {
			return false
		}
	}
	return !isWisdelCellOccupied(ops, owner.wisdelState.Wards, cell)
}

func wisdelPickWardCells(owner *operator, ops []*operator, count int) []Cell {
	if owner == nil || owner.wisdelState == nil || count <= 0 {
		return nil
	}
	rangeCells := owner.targetRange()
	ox, oy := int(math.Round(owner.cell[0])), int(math.Round(owner.cell[1]))
	cands := make([][2]int, 0, len(rangeCells))
	for _, c := range rangeCells {
		if wisdelIsLegalWardCell(owner, ops, c) {
			cands = append(cands, c)
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		di := (cands[i][0]-ox)*(cands[i][0]-ox) + (cands[i][1]-oy)*(cands[i][1]-oy)
		dj := (cands[j][0]-ox)*(cands[j][0]-ox) + (cands[j][1]-oy)*(cands[j][1]-oy)
		if di != dj {
			return di < dj
		}
		mi := int(math.Abs(float64(cands[i][0]-ox)) + math.Abs(float64(cands[i][1]-oy)))
		mj := int(math.Abs(float64(cands[j][0]-ox)) + math.Abs(float64(cands[j][1]-oy)))
		if mi != mj {
			return mi < mj
		}
		if cands[i][0] != cands[j][0] {
			return cands[i][0] < cands[j][0]
		}
		return cands[i][1] < cands[j][1]
	})
	if len(cands) > count {
		cands = cands[:count]
	}
	out := make([]Cell, len(cands))
	for i, c := range cands {
		out[i] = Cell{c[0], c[1]}
	}
	return out
}

func wisdelSpawnWard(ctx *EntityDeployContext, owner *operator, pos [2]int, template *OperatorSpec, paidCost int) (*operator, error) {
	if ctx == nil || owner == nil || owner.wisdelState == nil {
		return nil, fmt.Errorf("wisdel spawn ward: invalid context")
	}
	tokSpec := buildWisdelWardTokenSpec(owner, pos, template)
	summon, err := ctx.SpawnSummon(owner, tokSpec, 0, paidCost)
	if err != nil {
		return nil, err
	}
	ward, err := owner.wisdelState.DeployWardWithOp(Cell{pos[0], pos[1]}, tokSpec.ATK, tokSpec.DEF, tokSpec.RES, tokSpec.MaxHP, summon)
	if err != nil {
		summon.retreat()
		return nil, err
	}
	summon.wisdelWard = ward
	ctx.RecordEvent("entity_deploy", summon.spec.Name)
	trace("ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d slots=0 cost=%d",
		ctx.T, owner.spec.Name, summon.spec.Name, pos[0], pos[1], paidCost)
	return summon, nil
}

// wisdelSimTick 驱动维什戴尔及场上魂灵之影在主战斗循环中的逐帧状态同步与协同
func wisdelSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != wisdelCharID || op.wisdelState == nil {
			continue
		}
		st := op.wisdelState

		if !op.alive() {
			for _, w := range st.Wards {
				if w != nil && w.Op != nil && w.Op.alive() {
					w.Op.dismissSummonOnOwnerExit(t, verdict)
				}
			}
			st.EndSkill()
			st.Wards = nil
			clear(st.MarkedEnemies)
			continue
		}

		st.Pos = Cell{int(op.cell[0]), int(op.cell[1])}

		// 同步魂灵之影实体状态并清理已阵亡/离场个体
		if len(st.Wards) > 0 {
			live := st.Wards[:0]
			for _, w := range st.Wards {
				if w == nil {
					continue
				}
				if w.Op != nil {
					if !w.Op.alive() {
						w.Alive = false
						w.HP = 0
						continue
					}
					w.HP = w.Op.hp
					w.Pos = Cell{int(math.Round(w.Op.cell[0])), int(math.Round(w.Op.cell[1]))}
				}
				live = append(live, w)
			}
			st.Wards = live
		}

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
					dmg := resolveDamage(ev.Damage, "MAGIC", 1.0, tgt.def(), tgt.res(), tgt.dodgeVs("MAGIC"))
					dealt := tgt.takeTyped(dmg, "MAGIC", op, false)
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
		dmg := resolveDamage(inst.Damage, "PHYSICAL", 1.0, tgt.def(), tgt.res(), tgt.dodgeVs("PHYSICAL"))
		dealt := tgt.takeTyped(dmg, "PHYSICAL", op, false)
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
