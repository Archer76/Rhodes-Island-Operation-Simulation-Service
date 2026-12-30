package main

import (
	"fmt"
	"math"

	"rios-sim/mechanisms"
	"rios-sim/num"
)

func init() {
	// 按主循环 5.6 既有帧内顺序注册：先注册已接主循环的 Ticker，再注册其余仅规格干员。
	registerOperatorHandler(entelechiaHandler{})
	registerOperatorHandler(sakikoHandler{})
	registerOperatorHandler(shuHandler{})
	registerOperatorHandler(logosHandler{})
	registerOperatorHandler(ulpiaHandler{})
	registerOperatorHandler(asclnHandler{})
	registerOperatorHandler(typhonHandler{})
	registerOperatorHandler(oxiHandler{})
	registerOperatorHandler(tockaHandler{})
	registerOperatorHandler(dminonHandler{})
	registerOperatorHandler(sbell2Handler{})
	registerOperatorHandler(mcnistHandler{})
	registerOperatorHandler(mcnistTokenHandler{})
	registerOperatorHandler(wangHandler{})
	registerOperatorHandler(chen3Handler{})
	registerOperatorHandler(lingHandler{})
	registerOperatorHandler(lingTokenHandler{charID: lingTokenSoul1})
	registerOperatorHandler(lingTokenHandler{charID: lingTokenSoul2})
	registerOperatorHandler(lingTokenHandler{charID: lingTokenSoul3})
	registerOperatorHandler(wisdelHandler{})
	registerOperatorHandler(wisdelTokenHandler{})
	registerOperatorHandler(radianHandler{})
}

type entelechiaHandler struct{}

func (entelechiaHandler) CharID() string { return "char_4010_etlchi" }
func (entelechiaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildEntelechiaSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		if err := attachEntelechiaSkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.EntelechiaSource = src
	return nil
}
func (entelechiaHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.EntelechiaSource != nil && len(o.spec.EntelechiaSource.SkillRangeAbsCells) > 0 {
		return o.spec.EntelechiaSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (entelechiaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.EntelechiaSource != nil && out.EntelechiaSource.ConsumerImplemented {
		return entelechiaRemainingGapsFromSpec(out.EntelechiaSource, out.Name, row.PlanIdx, skillActivates), true
	}
	return nil, false
}
func (entelechiaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.EntelechiaSource != nil && op.EntelechiaSource.ConsumerImplemented {
		gaps := entelechiaRemainingGapsFromSpec(op.EntelechiaSource, op.Name, instance, op.Skill != nil)
		if op.EntelechiaSource.HasExactModuleTalent && op.ExactModuleTalent == nil {
			gaps = append(gaps, mechanisms.Gap{
				ID: "runtime.entelechia.exact_module_talent", Status: "unimplemented", Source: "operator_spec",
				CharID: op.CharID, Operator: op.Name, Key: "exact_module_talent", Instance: instance,
				Reason: "隐德来希消费主循环缺少精确模组天赋来源（ExactModuleTalent）",
			})
		}
		return gaps
	}
	return nil
}
func (entelechiaHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	if op.EntelechiaSource != nil && op.EntelechiaSource.ConsumerImplemented {
		gaps := entelechiaRemainingGapsFromSpec(op.EntelechiaSource, op.Name, instance, operatorSkillCanActivate(spec, op, instance))
		if op.EntelechiaSource.HasExactModuleTalent && op.ExactModuleTalent == nil {
			gaps = append(gaps, mechanisms.Gap{
				ID: "runtime.entelechia.exact_module_talent", Status: "unimplemented", Source: "operator_spec",
				CharID: op.CharID, Operator: op.Name, Key: "exact_module_talent", Instance: instance,
				Reason: "隐德来希消费主循环缺少精确模组天赋来源（ExactModuleTalent）",
			})
		}
		return gaps
	}
	return nil
}
func (entelechiaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	entelechiaTickAll(ops, enemies, dt, t, spec, verdict)
}
func (entelechiaHandler) MaxTarget(o *operator) (int, bool) {
	return 99, true
}
func (entelechiaHandler) AtkScale(o *operator) (float64, bool) {
	if o.entelechiaRuntime != nil && o.entelechiaRuntime.Slot == 1 && o.entelechiaRuntime.S1EmpoweredSwing && o.entelechiaRuntime.S1AtkScale > 0 {
		return o.entelechiaRuntime.S1AtkScale, true
	}
	return 0, false
}
func (entelechiaHandler) HitCount(o *operator) (int, bool) {
	if o.entelechiaRuntime != nil && o.entelechiaRuntime.Slot == 1 && o.entelechiaRuntime.S1EmpoweredSwing {
		return 2, true
	}
	return 0, false
}
func (entelechiaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.entelechiaRuntime != nil {
		op.entelechiaRuntime.OnSkillActivate(op, t, passive, verdict)
	}
}
func (entelechiaHandler) OnSkillDeactivate(op *operator) {
	if op.entelechiaRuntime != nil {
		op.entelechiaRuntime.OnSkillDeactivate(op)
	}
}
func (entelechiaHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op.entelechiaRuntime != nil {
		op.entelechiaRuntime.OnExit()
	}
}

type sakikoHandler struct{}

func (sakikoHandler) CharID() string { return "char_4182_oblvns" }
func (sakikoHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildSakikoSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil && src.SkillRangeID != "" {
		if err := attachSakikoSkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.SakikoSource = src
	return nil
}
func (sakikoHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.SakikoSource != nil && out.SakikoSource.ConsumerImplemented {
		return sakikoRemainingGapsFromSpec(out.SakikoSource, out.Name, row.PlanIdx, skillActivates), true
	}
	return nil, false
}
func (sakikoHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.SakikoSource != nil && op.SakikoSource.ConsumerImplemented {
		return sakikoRemainingGapsFromSpec(op.SakikoSource, op.Name, instance, op.Skill != nil)
	}
	return nil
}
func (sakikoHandler) RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap {
	if op.SakikoSource != nil && op.SakikoSource.ConsumerImplemented {
		return sakikoRemainingGapsFromSpec(op.SakikoSource, op.Name, instance, operatorSkillCanActivate(spec, op, instance))
	}
	return nil
}
func (sakikoHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.SakikoSource != nil && o.spec.SakikoSource.Slot == 3 && len(o.spec.SakikoSource.SkillRangeAbsCells) > 0 {
		return o.spec.SakikoSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (sakikoHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	sakikoTick(ops, enemies, dt, t, verdict)
	sakikoRuntimeTick(ops, enemies, dt, t, spec, verdict)
}
func (sakikoHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	op.sakikoOnSkillActivate(t, verdict)
}
func (sakikoHandler) OnSkillDeactivate(op *operator) {
	op.sakikoOnSkillDeactivate()
}
func (sakikoHandler) ModifyATK(o *operator, cur float64) float64 {
	if o.sakikoState != nil && o.sakikoState.Slot == 2 && o.sakikoState.Timbre == sakikoTimbrePiano && o.sakikoState.S2PianoATKBuff != 0 {
		return cur * (1 + o.sakikoState.S2PianoATKBuff)
	}
	return cur
}
func (sakikoHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o.sakikoState != nil {
		if extra := o.sakikoState.extraASPD(); extra != 0 {
			return cur * (100.0 / clampASPD(100.0+extra))
		}
	}
	return cur
}

type wangHandler struct{}

func (wangHandler) CharID() string { return wangCharID }
func (wangHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildWangSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		src.MapKnown = row.MapKnown
		src.DeployableMeleeCells = append([][2]int(nil), row.DeployableMeleeCells...)
		src.DeployableRangedCells = append([][2]int(nil), row.DeployableRangedCells...)
		src.NonDeployGroundCells = append([][2]int(nil), row.NonDeployGroundCells...)
		if src.Slot == 3 {
			if err := attachWangSkillRange(src, row.Direction, row.Position); err != nil {
				return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
			}
		}
	}
	out.WangSource = src
	return nil
}
func (wangHandler) FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	consumedIDs := map[string]bool{
		"trait.trap_placement":                                      true,
		"talent.summon_entity":                                      true,
		"skill.summon_entity":                                       true,
		"talent.blackboard.cnt":                                     true,
		"talent.blackboard.attack@max_spawn_cnt":                    true,
		"talent.blackboard.max_cnt":                                 true,
		"talent.blackboard.interval":                                true,
		"talent.blackboard.attack@per_atk_scale":                    true,
		"talent.blackboard.attack@per_magic_resist_penetrate_fixed": true,
		"talent.blackboard.attack@max_trigger_cnt":                  true,
		"skill.blackboard.cnt":                                      true,
		"skill.blackboard.attack@atk_scale":                         true,
		"skill.blackboard.attack@sluggish":                          true,
		"skill.blackboard.attack@move_speed":                        true,
		"skill.blackboard.attack@duration":                          true,
		"skill.blackboard.display_move_speed":                       true,
		"skill.blackboard.trigger_time":                             true,
		"skill.blackboard.atk_scale":                                true,
		"skill.blackboard.ammo_discard_limit_count":                 true,
	}
	if slot == 3 {
		consumedIDs["skill.range_override"] = true
	}
	if module == wangModuleID {
		consumedIDs["module.token_attribute.cost"] = true
		consumedIDs["module.token_attribute.max_deploy_count"] = true
		consumedIDs["module.wang_non_panel"] = true
	}
	out := gaps[:0]
	for _, g := range gaps {
		if consumedIDs[g.ID] {
			continue
		}
		out = append(out, g)
	}
	return out
}
func (wangHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.WangSource != nil && op.WangSource.ConsumerImplemented {
		return wangRemainingGapsFromSpec(op.WangSource, op.Name, instance)
	}
	return nil
}
func (wangHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.wangState != nil && o.wangState.Skill.Inventory.SkillThree && o.spec.WangSource != nil && len(o.spec.WangSource.SkillRangeAbsCells) > 0 {
		return o.spec.WangSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (wangHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.WangSource == nil {
		return fmt.Errorf("wang deploy: WangSource is nil")
	}
	cfg, err := decodeWangRuntimeConfig(op.spec.WangSource)
	if err != nil {
		return fmt.Errorf("wang deploy decode config: %w", err)
	}
	owner := fmt.Sprintf("%s#%p", op.spec.Name, op)
	st, err := newWangBattleState(owner, cfg)
	if err != nil {
		return fmt.Errorf("wang deploy state: %w", err)
	}
	op.wangState = st
	op.sp = st.Skill.SP
	op.skillActive = false
	op.ammoLeft = 0
	return nil
}
func (wangHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	wangSimTick(ops, enemies, dt, t, spec, verdict)
}
func (wangHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.wangState == nil {
		return
	}
	if op.wangState.Skill.Config.Slot == 3 && !op.wangState.Skill.Inventory.SkillThree {
		_ = op.wangState.ActivateSkill(op, t, verdict)
	}
}
func (wangHandler) OnSkillDeactivate(op *operator) {
	if op.wangState == nil {
		return
	}
	op.wangState.StopSkill(op)
}
func (wangHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if owner == nil || owner.wangState == nil {
		return false, nil
	}
	return owner.wangState.DeployStoneBatch(ctx, owner, req)
}

type chen3Handler struct{}

func (chen3Handler) CharID() string { return chen3CharID }
func (chen3Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildChen3SourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		src.Direction = row.Direction
		attachChen3StageWalkable(src, row.WalkableCells)
		attachChen3StageDeployable(src, row.DeployableMeleeCells)
		if err := attachChen3SkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.Chen3Source = src
	return nil
}
func (chen3Handler) FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	out := gaps[:0]
	for _, g := range gaps {
		if g.ID == "damage.weakness" {
			continue
		}
		out = append(out, g)
	}
	return out
}
func (chen3Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.Chen3Source != nil && op.Chen3Source.ConsumerImplemented {
		return chen3RemainingGapsFromSpec(op.Chen3Source, op.Name, instance)
	}
	return nil
}
func (chen3Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.Chen3Source != nil && len(o.spec.Chen3Source.SkillRangeAbsCells) > 0 {
		return o.spec.Chen3Source.SkillRangeAbsCells, true
	}
	return nil, false
}
func (chen3Handler) MaxTarget(o *operator) (int, bool) {
	if o.skillActive && o.chen3State != nil && o.chen3State.Config.Slot == 3 && o.chen3State.Config.S3MaxTarget > 0 {
		return o.chen3State.Config.S3MaxTarget, true
	}
	return 0, false
}
func (chen3Handler) AtkScale(o *operator) (float64, bool) {
	if o.skillActive && o.chen3State != nil && o.chen3State.Config.Slot == 3 && o.chen3State.Config.S3AtkScale > 0 {
		return o.chen3State.Config.S3AtkScale, true
	}
	return 0, false
}
func (chen3Handler) HitCount(o *operator) (int, bool) {
	if o.skillActive && o.chen3State != nil {
		if o.chen3State.Config.Slot == 1 {
			return 2, true
		}
		if o.chen3State.Config.Slot == 3 {
			return 3, true
		}
	}
	return 0, false
}
func (chen3Handler) ModifyATK(o *operator, cur float64) float64 {
	if o.chen3State == nil {
		return cur
	}
	// 生产 BuildSpecFull 已通过 talentpanel.go 将 T1 atk 折入 spec.ATK，
	// 并通过 skilleffects.go 将 S1 atk 折入 spec.Active.ATK；不重复叠加。
	if o.spec.Active == nil && o.skillActive && o.chen3State.Config.Slot == 1 && o.chen3State.Config.S1AtkScale != 0 {
		cur += o.spec.ATK * o.chen3State.Config.S1AtkScale
	}
	if o.chen3State.S2RespawnBuff && o.chen3State.Config.S2RespawnAtk != 0 {
		cur += o.spec.ATK * o.chen3State.Config.S2RespawnAtk
	}
	return cur
}
func (chen3Handler) DodgeVs(o *operator, damageType string) (float64, bool) {
	if (damageType == "PHYSICAL" || damageType == "MAGIC") && o.chen3State != nil && o.chen3State.HasDodgeCharge {
		return 1.0, true
	}
	return 0, false
}
func (chen3Handler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.chen3State != nil {
		op.chen3State.ClearSilencedTargets()
	}
	if op.spec.Chen3Source == nil {
		return fmt.Errorf("chen3 deploy: Chen3Source is nil")
	}
	cfg, err := decodeChen3RuntimeConfig(op.spec.Chen3Source)
	if err != nil {
		return fmt.Errorf("chen3 deploy decode config: %w", err)
	}
	dir := op.spec.Chen3Source.Direction
	if dir == "" {
		dir = deriveDirectionFromRange(op.spec.Cell, op.spec.Range)
	}
	pos := Cell{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	st := newChen3CombatState(op.spec.Name, pos, dir, cfg)
	if len(op.spec.Chen3Source.WalkableCells) > 0 {
		walkSet := make(map[[2]int]bool, len(op.spec.Chen3Source.WalkableCells))
		for _, wc := range op.spec.Chen3Source.WalkableCells {
			walkSet[wc] = true
		}
		st.Walkable = func(x, y int) bool {
			return walkSet[[2]int{x, y}]
		}
	}
	op.chen3State = st
	if (cfg.Talent2Interval > 0 || (cfg.Slot == 2 && cfg.S2RespawnProb > 0)) && verdict != nil {
		seed := operatorProbSeed(op.spec)
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "chen3_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, seed),
		})
	}
	return nil
}
func (chen3Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.chen3State == nil {
		return
	}
	op.chen3State.Position = Cell{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	if op.chen3State.Config.Slot == 2 {
		saveRelocateOrigin(op)
	}
	_ = op.chen3State.ActivateSkill(op.atk())
	if op.chen3State.Config.Slot == 3 && op.chen3State.Qi != nil && verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "chen3_s3_qi_launch", Who: op.spec.Name,
		})
	}
}
func chen3CanDeployAt(op *operator, cell [2]int) bool {
	if op == nil || !op.alive() {
		return false
	}
	if isCellOccupiedByOtherOp(op, cell) {
		return false
	}
	if src := op.spec.Chen3Source; src != nil {
		if len(src.DeployableCells) > 0 {
			return inCells(src.DeployableCells, cell)
		}
		if len(src.WalkableCells) > 0 {
			return inCells(src.WalkableCells, cell)
		}
	}
	if op.chen3State != nil && op.chen3State.Walkable != nil {
		return op.chen3State.Walkable(cell[0], cell[1])
	}
	return true
}
func (chen3Handler) OnSkillDeactivate(op *operator) {
	if op.chen3State == nil {
		return
	}
	st := op.chen3State
	var t float64
	var verdict *Verdict
	if op.sim != nil {
		if op.sim.time != nil {
			t = *op.sim.time
		}
		verdict = op.sim.verdict
	}
	if st.Config.Slot == 2 {
		targetDeployable := false
		var targetCell [2]int
		if st.S2Target != nil && st.S2Target.alive() && !st.S2Target.leaked && !st.S2Target.offMap {
			tx, ty := st.S2Target.cell()
			targetCell = [2]int{tx, ty}
			targetDeployable = chen3CanDeployAt(op, targetCell)
		}
		st.EndSkill(targetDeployable)
		if targetDeployable && relocateOperator(op, targetCell, t, verdict) {
			op.hasRelocateOrigin = false
		} else {
			returnOperatorToOrigin(op, t, verdict)
		}
		st.Position = Cell{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		return
	}
	st.EndSkill(false)
}
func (chen3Handler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.chen3State == nil || !op.skillActive || op.chen3State.Config.Slot != 1 {
		return
	}
	op.chen3State.SilenceTarget(target)
}
func (chen3Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	var enemyByIndex map[int]*enemy
	for _, op := range ops {
		if op == nil || op.spec.CharID != chen3CharID || op.chen3State == nil {
			continue
		}
		st := op.chen3State
		if !op.alive() {
			st.SkillActive = false
			st.Qi = nil
			st.S2Slashing = false
			st.ClearSilencedTargets()
			continue
		}
		st.SkillActive = op.skillActive
		st.Position = Cell{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		if st.S2RespawnBuff {
			st.S2BuffTimer -= dt
			if st.S2BuffTimer <= 0 {
				st.S2RespawnBuff = false
				st.S2BuffTimer = 0
			}
		}
		healed, gotDodge := st.TickTalent2WithRNG(dt, op.atk(), op.ensureProbRNG())
		if healed > 0 {
			got := op.heal(healed)
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "chen3_talent2_heal", Who: op.spec.Name,
					Heal: &HealEventDetail{Want: healed, Got: got, HPAfter: op.hp, MaxHP: op.maxHP()},
				})
			}
		}
		if gotDodge && verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "chen3_talent2_dodge_ready", Who: op.spec.Name,
			})
		}
		if op.skillActive && st.Config.Slot == 2 && st.S2Slashing {
			st.TickS2(dt, op, enemies, op.targetRange(), t, verdict)
		}
		if op.skillActive && st.Config.Slot == 3 && st.Qi != nil {
			events, err := st.Qi.Tick(dt, st.Walkable, enemies, t)
			if err == nil && len(events) > 0 {
				if enemyByIndex == nil {
					enemyByIndex = make(map[int]*enemy, len(enemies))
					for _, e := range enemies {
						if e != nil {
							enemyByIndex[e.index] = e
						}
					}
				}
				for _, ev := range events {
					e := enemyByIndex[ev.EnemyIndex]
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					dmgType := "MAGIC"
					var dmg float64
					if st.Config.Talent1Weak {
						dmg, dmgType = chen3ResolveWeaknessDamage(ev.Damage, 1.0, 1.0, e, e.def(), e.res(), e.dodgeVs("PHYSICAL"), e.dodgeVs("MAGIC"))
					} else {
						dmg = resolveDamage(ev.Damage, "MAGIC", 1.0, e.def(), e.res(), e.dodgeVs("MAGIC"))
						dmg += e.logosMagicFlat()
						dmg = applyEnemyMagicFragile(e, "MAGIC", dmg)
					}
					dealt := e.takeTyped(dmg, dmgType, op, false)
					if dealt > 0 && verdict != nil {
						verdict.DamageDealt += dealt
						verdict.Events = append(verdict.Events, Event{
							T: t, Kind: "chen3_s3_qi_hit", Who: fmt.Sprintf("%s -> %s", op.spec.Name, e.spec.Name),
						})
						if !e.alive() && !e.pendingReborn() {
							e.deathTime = t
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "kill", Who: e.spec.Name,
							})
						}
					}
				}
			}
		}
	}
}

type lingHandler struct{}

func (lingHandler) CharID() string { return lingCharID }
func (lingHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildLingSourceSpec(st, row.Skill, skillLevel)
	if src != nil && row.Direction != "" {
		src.Direction = row.Direction
	}
	out.LingSource = src
	return err
}
func (lingHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.LingSource != nil && out.LingSource.ConsumerImplemented {
		return lingRemainingGapsFromSpec(out.LingSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (lingHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.LingSource != nil && op.LingSource.ConsumerImplemented {
		return lingRemainingGapsFromSpec(op.LingSource, op.Name, instance)
	}
	return nil
}
func (lingHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.LingSource == nil {
		return fmt.Errorf("ling deploy: LingSource is nil")
	}
	cfg, err := decodeLingRuntimeConfig(op.spec.LingSource)
	if err != nil {
		return fmt.Errorf("ling deploy decode config: %w", err)
	}
	var spCost float64
	if op.spec.Skill != nil {
		spCost = op.spec.Skill.SPCost
	}
	st := newLingCombatState(op.spec.Name, cfg, op.spec.ATK, spCost, op.sp)
	op.lingState = &st
	syncLingSPToOperator(op)
	return nil
}
func (lingHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	lingSimTick(ops, enemies, dt, t, spec, verdict)
}
func (lingHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.lingState == nil {
		return
	}
	st := op.lingState
	cfg := st.Deployment.Config
	switch cfg.Slot {
	case 1:
		st.SkillActive = true
		st.SkillTimer = cfg.S1Duration
		st.Deployment.AddInventory(cfg.S1SupplyCnt)
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "ling_s1_activate", Who: op.spec.Name,
			})
		}
	case 2:
		var enemies []*enemy
		if op.sim != nil && op.sim.enemies != nil {
			enemies = op.sim.operatorEnemies()
		}
		st.ExecuteSkill2WithOwner(op, t, enemies, verdict)
		syncLingSPToOperator(op)
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "ling_s2_cast", Who: op.spec.Name,
			})
		}
	case 3:
		st.SkillActive = true
		st.SkillTimer = cfg.S3Duration
		for _, tok := range st.Deployment.ActiveTokens() {
			tok.PulseTimer = 0
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "ling_s3_activate", Who: op.spec.Name,
			})
		}
	}
}
func (lingHandler) OnSkillDeactivate(op *operator) {
	if op.lingState == nil {
		return
	}
	st := op.lingState
	if st.Deployment.Config.Slot == 3 && st.SkillActive {
		st.Deployment.AddInventory(st.Deployment.Config.S3SupplyCnt)
	}
	st.SkillActive = false
	st.SkillTimer = 0
}
func (lingHandler) ModifyATK(o *operator, cur float64) float64 {
	if o.lingState == nil {
		return cur
	}
	st := o.lingState
	cfg := st.Deployment.Config
	// 第二天赋「随付笺咏醉屠苏」：召唤物离场叠层攻击力（最多5层），通用层未折入。
	if st.Talent2Stacks > 0 && cfg.Talent2AtkRatio != 0 {
		cur += o.spec.ATK * float64(st.Talent2Stacks) * cfg.Talent2AtkRatio
	}
	// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S1/S3 加攻；
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，严禁与 Active 重复叠加。
	if o.spec.Active == nil && o.skillActive {
		switch cfg.Slot {
		case 1:
			cur += o.spec.ATK * cfg.S1AtkBuff
		case 3:
			cur += o.spec.ATK * cfg.S3AtkBuff
		}
	}
	return cur
}
func (lingHandler) ModifyDEF(o *operator, cur float64) float64 {
	if o.lingState == nil {
		return cur
	}
	// 生产 BuildSpecFull 路径已通过通用键表 def 在 spec.Active.DEF 中计入 S3 加防；
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，严禁与 Active 重复叠加。
	if o.spec.Active == nil && o.skillActive && o.lingState.Deployment.Config.Slot == 3 {
		cur += o.spec.DEF * o.lingState.Deployment.Config.S3DefBuff
	}
	return cur
}
func (lingHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o.lingState == nil {
		return cur
	}
	// 生产 BuildSpecFull 路径已通过通用键表 attack_speed 在 spec.Active.Interval 中计入 S1 攻速；
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，严禁重复缩短。
	if o.spec.Active == nil && o.skillActive && o.lingState.Deployment.Config.Slot == 1 && o.lingState.Deployment.Config.S1ASPD != 0 {
		cur *= 100.0 / clampASPD(100.0+o.lingState.Deployment.Config.S1ASPD)
	}
	return cur
}
func (lingHandler) AtkScale(o *operator) (float64, bool) {
	if o.lingState != nil && o.skillActive {
		slot := o.lingState.Deployment.Config.Slot
		if slot == 2 || slot == 3 {
			// S2 黑板 atk_scale 为瞬发法伤倍率，S3 黑板 atk_scale 为召唤物四格脉冲倍率；
			// 令本体常规普攻保持 1.0 倍率。
			return 1.0, true
		}
	}
	return 0, false
}
func (lingHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}
func (lingHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	return lingDeployEntity(ctx, owner, req)
}

type lingTokenHandler struct {
	charID string
}

func (h lingTokenHandler) CharID() string { return h.charID }
func (lingTokenHandler) ModifyATK(o *operator, cur float64) float64 {
	if o == nil || o.owner == nil || !o.owner.alive() || o.owner.lingState == nil || !o.owner.skillActive {
		return cur
	}
	cfg := o.owner.lingState.Deployment.Config
	switch cfg.Slot {
	case 1:
		cur += o.spec.ATK * cfg.S1AtkBuff
	case 3:
		cur += o.spec.ATK * cfg.S3AtkBuff
	}
	return cur
}
func (lingTokenHandler) ModifyDEF(o *operator, cur float64) float64 {
	if o == nil || o.owner == nil || !o.owner.alive() || o.owner.lingState == nil || !o.owner.skillActive {
		return cur
	}
	cfg := o.owner.lingState.Deployment.Config
	if cfg.Slot == 3 {
		cur += o.spec.DEF * cfg.S3DefBuff
	}
	return cur
}
func (lingTokenHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o == nil || o.owner == nil || !o.owner.alive() || o.owner.lingState == nil || !o.owner.skillActive {
		return cur
	}
	cfg := o.owner.lingState.Deployment.Config
	if cfg.Slot == 1 && cfg.S1ASPD != 0 {
		cur *= 100.0 / clampASPD(100.0+cfg.S1ASPD)
	}
	return cur
}
func (lingTokenHandler) DamageType(o *operator) (string, bool) {
	if o == nil || o.lingToken == nil {
		return "", false
	}
	if o.lingToken.TokenKey == lingTokenSoul2 || o.lingToken.Form == LingFormFused {
		return "MAGIC", true
	}
	if o.owner != nil && o.owner.alive() && o.owner.lingState != nil && o.owner.skillActive &&
		o.owner.lingState.Deployment.Config.Slot == 1 {
		return "MAGIC", true
	}
	return "PHYSICAL", true
}
func (lingTokenHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op == nil || op.owner == nil || !op.owner.alive() || op.owner.lingState == nil ||
		op.lingToken == nil || !op.lingToken.Alive {
		return
	}
	reason := LingRecycleDefeated
	if op.retreated {
		reason = LingRecycleRetreat
	}
	op.owner.lingState.NotifyTokenRemoval(op.lingToken, reason, nil)
	syncLingSPToOperator(op.owner)
}

type wisdelHandler struct{}

func (wisdelHandler) CharID() string { return wisdelCharID }
func (wisdelHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildWisdelSourceSpec(st, row.Skill, skillLevel)
	if src != nil && len(row.DeployableAllCells) > 0 {
		src.DeployableCells = append([][2]int(nil), row.DeployableAllCells...)
	}
	out.WisdelSource = src
	return err
}
func (wisdelHandler) FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	out := gaps[:0]
	for _, g := range gaps {
		if wisdelConsumedGap(g) {
			continue
		}
		out = append(out, g)
	}
	return out
}
func (wisdelHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.WisdelSource != nil && op.WisdelSource.ConsumerImplemented {
		return wisdelRemainingGapsFromSpec(op.WisdelSource, op.Name, instance)
	}
	return nil
}
func (wisdelHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.WisdelSource == nil {
		return fmt.Errorf("wisdel deploy: WisdelSource is nil")
	}
	cfg, err := decodeWisdelRuntimeConfig(op.spec.WisdelSource)
	if err != nil {
		return fmt.Errorf("wisdel deploy decode config: %w", err)
	}
	pos := Cell{int(op.cell[0]), int(op.cell[1])}
	dir := deriveDirectionFromRange(op.spec.Cell, op.spec.Range)
	op.wisdelState = newWisdelCombatState(op.spec.Name, pos, dir, cfg, op.spec.ATK)
	if (cfg.HasTalent2 || cfg.Elite >= 2) && op.sim != nil && op.sim.ops != nil {
		if edCtx := op.entityDeployContext(); edCtx != nil {
			cells := wisdelPickWardCells(op, *op.sim.ops, 1)
			for _, cell := range cells {
				if _, err := wisdelSpawnWard(edCtx, op, [2]int{cell[0], cell[1]}, nil, 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (wisdelHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if req.TokenKey != "" && req.TokenKey != wisdelTokenID && req.TokenKey != "token_10035_wisdel_ward" {
		return false, nil
	}
	who := entityDisplayName(req)
	if req.TokenKey == "" {
		who = "魂灵之影"
	}
	if owner == nil || owner.wisdelState == nil {
		return true, fmt.Errorf("wisdel entity deploy: wisdelState is nil")
	}
	st := owner.wisdelState
	if !st.Config.HasTalent2 && st.Config.Elite < 2 && !(owner.skillActive && st.Config.Slot == 3) {
		ctx.RecordRejection(who, "精2解锁第二天赋「死魂灵的余息」后方可部署魂灵之影")
		return true, nil
	}
	st.PruneDeadWards()
	if len(st.Wards) >= 3 {
		ctx.RecordRejection(who, "魂灵之影在场上限为 3 个")
		return true, nil
	}
	var ops []*operator
	if ctx.Ops != nil {
		ops = *ctx.Ops
	}
	if !inCells(owner.targetRange(), req.Position) {
		ctx.RecordRejection(who, fmt.Sprintf("目标格 (%d,%d) 不在维什戴尔攻击范围内", req.Position[0], req.Position[1]))
		return true, nil
	}
	if owner.spec.WisdelSource != nil && len(owner.spec.WisdelSource.DeployableCells) > 0 &&
		!inCells(owner.spec.WisdelSource.DeployableCells, req.Position) {
		ctx.RecordRejection(who, fmt.Sprintf("目标格 (%d,%d) 不可部署魂灵之影", req.Position[0], req.Position[1]))
		return true, nil
	}
	if isWisdelCellOccupied(ops, st.Wards, req.Position) ||
		(req.Position[0] == int(math.Round(owner.cell[0])) && req.Position[1] == int(math.Round(owner.cell[1]))) {
		ctx.RecordRejection(who, fmt.Sprintf("目标格 (%d,%d) 已有单位占用", req.Position[0], req.Position[1]))
		return true, nil
	}
	if req.Cost > 0 && !ctx.SpendCost(req.Cost) {
		ctx.RecordCostDenied(who, req.Cost)
		return true, nil
	}
	if _, err := wisdelSpawnWard(ctx, owner, req.Position, req.Template, req.Cost); err != nil {
		return true, err
	}
	return true, nil
}
func (wisdelHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	wisdelSimTick(ops, enemies, dt, t, spec, verdict)
}
func (wisdelHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.wisdelState == nil {
		return
	}
	st := op.wisdelState
	st.SkillActive = true
	st.SkillTimer = 0
	st.OverdrivePhase = false
	switch st.Config.Slot {
	case 1:
		st.SkillDuration = 0
	case 2:
		dur := 25.0
		if op.spec.Skill != nil && op.spec.Skill.Duration > 0 {
			dur = op.spec.Skill.Duration
		}
		st.SkillDuration = dur
	case 3:
		st.SkillDuration = -1.0
		ammo := st.Config.S3TriggerTime
		if op.spec.Skill != nil && op.spec.Skill.Ammo > 0 {
			ammo = op.spec.Skill.Ammo
		}
		st.SkillAmmo = ammo
		if op.ammoLeft == 0 && ammo > 0 {
			op.ammoLeft = ammo
		}
		st.PruneDeadWards()
		need := st.Config.S3MaxCnt
		if avail := 3 - len(st.Wards); need > avail {
			need = avail
		}
		if need > 0 && op.sim != nil && op.sim.ops != nil {
			if edCtx := op.entityDeployContext(); edCtx != nil {
				cells := wisdelPickWardCells(op, *op.sim.ops, need)
				for _, cell := range cells {
					_, _ = wisdelSpawnWard(edCtx, op, [2]int{cell[0], cell[1]}, nil, 0)
				}
			}
		}
	}
}
func (wisdelHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op != nil && op.wisdelState != nil {
		op.wisdelState.EndSkill()
		op.wisdelState.Wards = nil
		clear(op.wisdelState.MarkedEnemies)
	}
}

type wisdelTokenHandler struct{}

func (wisdelTokenHandler) CharID() string { return wisdelTokenID }
func (wisdelTokenHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op == nil {
		return
	}
	if op.wisdelWard != nil {
		op.wisdelWard.Alive = false
		op.wisdelWard.HP = 0
	}
	if op.owner != nil && op.owner.wisdelState != nil {
		op.owner.wisdelState.PruneDeadWards()
	}
}
func (wisdelHandler) MaxTarget(o *operator) (int, bool) {
	if o.wisdelState != nil && (o.skillActive || o.wisdelState.SkillActive) &&
		o.wisdelState.Config.Slot == 2 && !o.wisdelState.OverdrivePhase {
		return 3, true
	}
	return 0, false
}
func (wisdelHandler) ModifyATK(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S2/S3 加攻，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，杜绝双重叠加。
	if o.spec.Active == nil && o.wisdelState != nil && (o.skillActive || o.wisdelState.SkillActive) {
		switch o.wisdelState.Config.Slot {
		case 2:
			cur += o.spec.ATK * o.wisdelState.Config.S2Atk
		case 3:
			cur += o.spec.ATK * o.wisdelState.Config.S3Atk
		}
	}
	return cur
}
func (wisdelHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	// 生产 BuildSpecFull 路径已在 operators.go 修正 Active.AttackTiming.BaseAttackTime 与 Active.Interval，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿。
	if o.spec.Active == nil && o.wisdelState != nil && (o.skillActive || o.wisdelState.SkillActive) {
		switch o.wisdelState.Config.Slot {
		case 2:
			if v := base + o.wisdelState.Config.S2BaseAttackTime; v >= 0.2 {
				return v
			}
			return 0.2
		case 3:
			if v := base + o.wisdelState.Config.S3BaseAttackTime; v >= 0.2 {
				return v
			}
		}
	}
	return base
}

type shuHandler struct{}

func (shuHandler) CharID() string { return "char_2025_shu" }
func (shuHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildShuSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if err := attachShuSkillRange(src, row.Direction, row.Position); err != nil {
		return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
	}
	out.ShuSource = src
	return nil
}
func (shuHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.ShuSource != nil && out.ShuSource.ConsumerImplemented {
		return shuRemainingGapsFromSpec(out.ShuSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (shuHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.ShuSource != nil && op.ShuSource.ConsumerImplemented {
		return shuRemainingGapsFromSpec(op.ShuSource, op.Name, instance)
	}
	return nil
}
func (shuHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.shuState != nil && (o.shuState.Config.Slot == 2 || o.shuState.Config.Slot == 3) {
		cells := shuSkillCells(o, o.shuState.Config)
		if len(cells) > 0 {
			return cells, true
		}
	}
	return nil, false
}
func (shuHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	shuTick(ops, enemies, dt, t, spec, verdict)
}
func (shuHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "shu_skill_start", Who: op.spec.Name,
		})
	}
	if op.shuState != nil && !passive && op.shuState.Config.Slot == 1 && op.shuState.Charges < op.shuState.Config.S1Charges {
		op.shuState.Charges++
	}
}
func (shuHandler) ModifyBaseAttackTime(o *operator, base float64) float64 {
	if o.shuState != nil && o.skillActive && o.shuState.Config.Slot == 2 {
		return base + shuS2SpecialIntervalBonus
	}
	return base
}

type asclnHandler struct{}

func (asclnHandler) CharID() string { return "char_4132_ascln" }
func (asclnHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildAsclnSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		src.AdjacentHighground = row.AdjacentHighground
		if err := attachAsclnSkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.AsclnSource = src
	return nil
}
func (asclnHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.AsclnSource != nil && out.AsclnSource.ConsumerImplemented {
		return asclnRemainingGapsFromSpec(out.AsclnSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (asclnHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.AsclnSource != nil && op.AsclnSource.ConsumerImplemented {
		return asclnRemainingGapsFromSpec(op.AsclnSource, op.Name, instance)
	}
	return nil
}
func (asclnHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.AsclnSource != nil && len(o.spec.AsclnSource.SkillRangeAbsCells) > 0 {
		return o.spec.AsclnSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (asclnHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	asclnSimTick(ops, enemies, dt, t, spec, verdict)
}
func (asclnHandler) MaxTarget(o *operator) (int, bool) {
	return 99, true
}
func (asclnHandler) AtkScale(o *operator) (float64, bool) {
	if o.asclnRuntime != nil && o.asclnRuntime.Config != nil && o.asclnRuntime.Config.Slot == 1 && o.asclnRuntime.S1EmpoweredSwing && o.asclnRuntime.Config.S1AtkScale > 0 {
		return o.asclnRuntime.Config.S1AtkScale, true
	}
	return 0, false
}
func (asclnHandler) HitCount(o *operator) (int, bool) {
	if o.asclnRuntime != nil && o.asclnRuntime.Config != nil && o.asclnRuntime.Config.Slot == 1 && o.asclnRuntime.S1EmpoweredSwing {
		return 2, true
	}
	return 0, false
}
func (asclnHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o.asclnRuntime == nil || o.asclnRuntime.Config == nil {
		return cur
	}
	rt := o.asclnRuntime
	cfg := rt.Config
	if o.skillActive && cfg.Slot == 3 && cfg.S3BaseAttackTime != 0 {
		baseTime := cfg.BaseAttackTime
		if baseTime <= 0 {
			baseTime = o.spec.AttackInterval
		}
		if baseTime > 0 && baseTime+cfg.S3BaseAttackTime > 0 {
			cur *= (baseTime + cfg.S3BaseAttackTime) / baseTime
		}
	}
	if cfg.T2Unlocked {
		if o.spec.AsclnSource != nil || o.spec.Active != nil {
			if rt.AdjacentHighground && cfg.T2AttackSpeedAdd != 0 {
				baseAspd := 100.0 + cfg.T2AttackSpeed
				cur *= clampASPD(baseAspd) / clampASPD(baseAspd+cfg.T2AttackSpeedAdd)
			}
		} else {
			aspdBonus := cfg.T2AttackSpeed
			if rt.AdjacentHighground {
				aspdBonus += cfg.T2AttackSpeedAdd
			}
			if aspdBonus != 0 {
				cur *= 100.0 / clampASPD(100.0+aspdBonus)
			}
		}
	}
	return math.Max(opsMinInterval, cur)
}
func (asclnHandler) ModifyTauntLevel(o *operator, cur float64) float64 {
	if o.asclnRuntime == nil || o.asclnRuntime.Config == nil {
		return cur
	}
	cfg := o.asclnRuntime.Config
	tl := cur + cfg.BaseTauntLevel
	if o.skillActive && cfg.Slot == 3 {
		tl += cfg.S3TauntLevel
	}
	return tl
}

type logosHandler struct{}

func (logosHandler) CharID() string { return "char_4133_logos" }
func (logosHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildLogosSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if err := attachLogosSkillRange(src, row.Direction, row.Position); err != nil {
		return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
	}
	out.LogosSource = src
	return nil
}
func (logosHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.LogosSource != nil && out.LogosSource.ConsumerImplemented {
		return logosRemainingGapsFromSpec(out.LogosSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (logosHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.LogosSource != nil && op.LogosSource.ConsumerImplemented {
		return logosRemainingGapsFromSpec(op.LogosSource, op.Name, instance)
	}
	return nil
}
func (logosHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.LogosSource != nil && len(o.spec.LogosSource.SkillRangeAbsCells) > 0 {
		return o.spec.LogosSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (logosHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	logosTick(ops, enemies, dt, t, verdict)
}
func (logosHandler) MaxTarget(o *operator) (int, bool) {
	if o.logosState != nil && o.skillActive && o.logosState.Config.Slot == 3 && o.logosState.Config.S3MaxTarget > 0 {
		return o.logosState.Config.S3MaxTarget, true
	}
	return 0, false
}
func (logosHandler) ModifyRES(o *operator, cur float64) float64 {
	if o.logosState != nil && o.skillActive && o.logosState.Config.Slot == 2 {
		return cur + o.logosState.Config.S2MagicRes
	}
	return cur
}
func (logosHandler) OnSkillDeactivate(op *operator) {
	if op == nil || op.logosState == nil {
		return
	}
	var t float64
	var verdict *Verdict
	if op.sim != nil {
		if op.sim.time != nil {
			t = *op.sim.time
		}
		verdict = op.sim.verdict
	}
	clearLogosS3ProjectilesInRange(op, op.logosState, t, verdict)
	op.logosState.S3WasActive = false
	op.logosState.reset()
}
func (logosHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op == nil || op.logosState == nil {
		return
	}
	clearLogosS3ProjectilesInRange(op, op.logosState, t, verdict)
	op.logosState.S3WasActive = false
	op.logosState.reset()
}

type typhonHandler struct{}

func (typhonHandler) CharID() string { return typhonCharID }
func (typhonHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildTyphonSourceSpec(st, row.Skill, skillLevel)
	out.TyphonSource = src
	return err
}
func (typhonHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.TyphonSource != nil && out.TyphonSource.ConsumerImplemented {
		return typhonRemainingGapsFromSpec(out.TyphonSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (typhonHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.TyphonSource != nil && op.TyphonSource.ConsumerImplemented {
		return typhonRemainingGapsFromSpec(op.TyphonSource, op.Name, instance)
	}
	return nil
}
func (typhonHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	typhonSimTick(ops, enemies, dt, t, spec, verdict)
}
func (typhonHandler) MaxTarget(o *operator) (int, bool) {
	if o.typhonRuntime != nil && o.skillActive && o.typhonRuntime.Config.Slot == 2 {
		return 2, true
	}
	return 0, false
}
func (typhonHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.typhonRuntime != nil {
		var enemies []*enemy
		if op.sim != nil && op.sim.enemies != nil {
			enemies = op.sim.operatorEnemies()
		}
		op.typhonRuntime.OnSkillActivate(t, op, enemies, verdict)
		op.typhonRuntime.LastSkillActive = true
	}
}
func (typhonHandler) ModifyInterval(o *operator, cur float64) float64 {
	// 提丰 S3「永恒狩猎」的 base_attack_time (3.1) 是加算增量（2.4 + 3.1 = 5.5s），
	// 而通用 skilleffects.applyMods 将正值 base_attack_time 视为覆写（算出 3.1s）。
	// 此处按原攻速倍率比例还原为 (baseInterval + S3BaseAttackTime) / aspdScale。
	if o.typhonRuntime != nil && o.skillActive && o.typhonRuntime.Config.Slot == 3 && o.typhonRuntime.Config.S3BaseAttackTime > 0 {
		delta := o.typhonRuntime.Config.S3BaseAttackTime
		baseIv := o.spec.AttackInterval
		if baseIv <= 0 {
			return cur + delta
		}
		if o.spec.Active != nil {
			return cur * (baseIv + delta) / delta
		}
		return cur * (baseIv + delta) / baseIv
	}
	return cur
}

type oxiHandler struct{}

func (oxiHandler) CharID() string { return oxiCharID }
func (oxiHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildOxiSourceSpec(st, row.Skill, skillLevel)
	out.OxiSource = src
	return err
}
func (oxiHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.OxiSource != nil && out.OxiSource.ConsumerImplemented {
		return oxiRemainingGapsFromSpec(out.OxiSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (oxiHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.OxiSource != nil && op.OxiSource.ConsumerImplemented {
		return oxiRemainingGapsFromSpec(op.OxiSource, op.Name, instance)
	}
	return nil
}
func (oxiHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	oxiSimTick(ops, enemies, dt, t, spec, verdict)
}
func (oxiHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}
func (oxiHandler) MaxTarget(o *operator) (int, bool) {
	if o.oxiRuntime != nil && o.oxiRuntime.BuffStacks > 0 {
		if n := len(o.blocking); n > 1 {
			return n, true
		}
	}
	return 0, false
}
func (oxiHandler) AtkScale(o *operator) (float64, bool) {
	if o.oxiRuntime != nil && o.oxiRuntime.Config != nil {
		if o.oxiRuntime.Config.Slot == 1 && (o.oxiRuntime.S1EmpoweredSwing || o.skillActive) && o.oxiRuntime.Config.S1AtkScale > 0 {
			return o.oxiRuntime.Config.S1AtkScale, true
		}
		if o.oxiRuntime.Config.Slot == 2 && o.oxiRuntime.BuffStacks > 0 && o.oxiRuntime.Config.S2BuffedAtkScale > 0 && o.oxiRuntime.Config.S2BuffedAtkScale != 1.0 {
			return o.oxiRuntime.Config.S2BuffedAtkScale, true
		}
	}
	return 0, false
}
func (oxiHandler) ModifyATK(o *operator, cur float64) float64 {
	if o.oxiRuntime != nil && o.oxiRuntime.Config != nil {
		if o.oxiRuntime.BuffStacks > 0 {
			cur += float64(o.oxiRuntime.BuffStacks) * o.oxiRuntime.Config.S2Atk * o.spec.ATK
		}
		// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S3 加攻，
		// 仅在未装配 Active 的手工测试夹具下兜底补偿。
		if o.spec.Active == nil && o.skillActive && o.oxiRuntime.Config.Slot == 3 {
			cur += o.oxiRuntime.Config.S3Atk * o.spec.ATK
		}
	}
	return cur
}
func (oxiHandler) ModifyDEF(o *operator, cur float64) float64 {
	if o.oxiRuntime != nil && o.oxiRuntime.Config != nil && o.oxiRuntime.BuffStacks > 0 {
		cur += float64(o.oxiRuntime.BuffStacks) * o.oxiRuntime.Config.S2Def * o.spec.DEF
	}
	return cur
}

type tockaHandler struct{}

func (tockaHandler) CharID() string { return tockaCharID }
func (tockaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildTockaSourceSpec(st, row.Skill, skillLevel)
	out.TockaSource = src
	return err
}
func (tockaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.TockaSource != nil && out.TockaSource.ConsumerImplemented {
		return tockaRemainingGapsFromSpec(out.TockaSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (tockaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.TockaSource != nil && op.TockaSource.ConsumerImplemented {
		return tockaRemainingGapsFromSpec(op.TockaSource, op.Name, instance)
	}
	return nil
}
func (tockaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	tockaSimTick(ops, enemies, dt, t, spec, verdict)
}
func (tockaHandler) MaxTarget(o *operator) (int, bool) {
	if o.tockaRuntime != nil && o.skillActive && o.tockaRuntime.Config.Slot == 3 && o.tockaRuntime.Config.S3AttackMaxTarget > 0 {
		return o.tockaRuntime.Config.S3AttackMaxTarget, true
	}
	return 0, false
}
func (tockaHandler) AtkScale(o *operator) (float64, bool) {
	if o.tockaRuntime != nil && o.skillActive && o.tockaRuntime.Config.Slot == 3 && o.tockaRuntime.Config.S3AttackAtkScale > 0 {
		return o.tockaRuntime.Config.S3AttackAtkScale, true
	}
	return 0, false
}
func (tockaHandler) ModifyATK(o *operator, cur float64) float64 {
	if o.tockaRuntime != nil {
		cur += o.spec.ATK * o.tockaRuntime.SelfAtkModifier()
	}
	return cur
}
func (tockaHandler) ModifyInterval(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 attack_speed 在 spec.Active.Interval 中缩短间隔，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿。
	if o.spec.Active == nil && o.tockaRuntime != nil && o.skillActive && o.tockaRuntime.Config.Slot == 3 {
		if aspd := o.tockaRuntime.Config.S3AttackSpeed; aspd != 0 {
			cur *= 100 / clampASPD(100+aspd)
		}
	}
	return cur
}

type mcnistHandler struct{}

func (mcnistHandler) CharID() string { return mcnistCharID }
func (mcnistHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildMcnistSourceSpec(st, row.Skill, skillLevel)
	if src != nil {
		if len(row.WalkableCells) > 0 {
			src.WalkableCells = append([][2]int(nil), row.WalkableCells...)
		}
		if len(row.DeployableMeleeCells) > 0 {
			src.DeployableMeleeCells = append([][2]int(nil), row.DeployableMeleeCells...)
		}
	}
	out.McnistSource = src
	return err
}
func (mcnistHandler) FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	out := gaps[:0]
	for _, g := range gaps {
		if mcnistConsumedGap(g) {
			continue
		}
		out = append(out, g)
	}
	return out
}
func (mcnistHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.McnistSource != nil && op.McnistSource.ConsumerImplemented {
		return mcnistRemainingGapsFromSpec(op.McnistSource, op.Name, instance)
	}
	return nil
}
func (mcnistHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.McnistSource == nil {
		return fmt.Errorf("mcnist deploy: McnistSource is nil")
	}
	cfg, err := decodeMcnistRuntimeConfig(op.spec.McnistSource)
	if err != nil {
		return fmt.Errorf("mcnist deploy decode config: %w", err)
	}
	op.mcnistRuntime = newMcnistRuntime(cfg)
	op.mcnistRuntime.InitOnDeploy(op)
	return nil
}
func (mcnistHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if req.TokenKey != "" && req.TokenKey != mcnistTokenID && req.TokenKey != "token_10063_mcnist_shield" {
		return false, nil
	}
	who := entityDisplayName(req)
	if req.TokenKey == "" {
		who = "结构性原理"
	}
	if owner == nil || owner.mcnistRuntime == nil {
		return true, fmt.Errorf("mcnist entity deploy: mcnistRuntime is nil")
	}
	rt := owner.mcnistRuntime
	if rt.Config.Elite < 1 || rt.Config.TokenDuration <= 0 {
		ctx.RecordRejection(who, "精1解锁第一天赋「结构性原理」后方可部署召唤物")
		return true, nil
	}
	if rt.TokenDeployed && rt.TokenOp != nil && rt.TokenOp.alive() {
		ctx.RecordRejection(who, "结构性原理已在场（同时上限 1）")
		return true, nil
	}
	if rt.TokenCooldown > 0 {
		ctx.RecordRejection(who, fmt.Sprintf("结构性原理再部署冷却中（剩余 %.1fs）", rt.TokenCooldown))
		return true, nil
	}
	if owner.spec.McnistSource != nil && len(owner.spec.McnistSource.DeployableMeleeCells) > 0 &&
		!inCells(owner.spec.McnistSource.DeployableMeleeCells, req.Position) {
		ctx.RecordRejection(who, fmt.Sprintf("目标格 (%d,%d) 非合法近战部署格", req.Position[0], req.Position[1]))
		return true, nil
	}
	if ctx.Ops != nil {
		for _, op := range *ctx.Ops {
			if op != nil && op.alive() &&
				int(math.Round(op.cell[0])) == req.Position[0] &&
				int(math.Round(op.cell[1])) == req.Position[1] {
				ctx.RecordRejection(who, fmt.Sprintf("目标格 (%d,%d) 已有单位占用", req.Position[0], req.Position[1]))
				return true, nil
			}
		}
	}
	dir := mcnistDirectionOf(owner, req.Direction)
	tokSpec := buildMcnistTokenSpec(owner, req.Position, dir, req.Template)
	cost := req.Cost
	if cost == 0 && req.Template == nil {
		cost = tokSpec.DeployCost
	}
	if cost > 0 && !ctx.SpendCost(cost) {
		ctx.RecordCostDenied(who, cost)
		return true, nil
	}
	summon, err := ctx.SpawnSummon(owner, tokSpec, 0, cost)
	if err != nil {
		return true, err
	}
	rt.DeployToken(summon)
	rt.TokenDirection = dir
	ctx.RecordEvent("entity_deploy", summon.spec.Name)
	trace("ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d slots=0 cost=%d",
		ctx.T, owner.spec.Name, summon.spec.Name, req.Position[0], req.Position[1], cost)
	return true, nil
}
func (mcnistHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.mcnistRuntime != nil && o.mcnistRuntime.Config.Slot == 3 {
		cfg := o.mcnistRuntime.Config
		cells := make([][2]int, 0, len(cfg.S3CrossRangeCells)+2)
		cx, cy := int(o.cell[0]), int(o.cell[1])
		for _, rel := range cfg.S3CrossRangeCells {
			cells = append(cells, [2]int{cx + rel[0], cy + rel[1]})
		}
		// 若结构性原理在场且阻挡敌人，将结构性原理阻挡的敌人地块也加入可攻击范围
		if o.mcnistRuntime.TokenDeployed && o.mcnistRuntime.TokenOp != nil && o.mcnistRuntime.TokenOp.alive() {
			for _, b := range o.mcnistRuntime.TokenOp.blocking {
				if b != nil && b.hp > 0 {
					cells = append(cells, [2]int{int(math.Round(b.position[0])), int(math.Round(b.position[1]))})
				}
			}
		}
		return cells, true
	}
	return nil, false
}
func (mcnistHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	mcnistSimTick(ops, enemies, dt, t, spec, verdict)
}
func (mcnistHandler) DamageType(o *operator) (string, bool) {
	if o.mcnistRuntime != nil && o.skillActive && o.mcnistRuntime.Config.Slot == 3 {
		return "MAGIC", true
	}
	return "", false
}
func (mcnistHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.mcnistRuntime == nil {
		return
	}
	rt := op.mcnistRuntime
	if rt.Config.Slot == 1 {
		rt.AmmoRemaining = rt.Config.S1TriggerTime
		if op.ammoLeft == 0 {
			op.ammoLeft = rt.Config.S1TriggerTime
		}
		return
	}
	if rt.Config.Slot == 3 {
		rt.S3DashTriggered = false
		if (!rt.TokenDeployed || rt.TokenOp == nil || !rt.TokenOp.alive()) &&
			rt.Config.Elite >= 1 && rt.Config.TokenDuration > 0 && rt.TokenCooldown <= 0 &&
			op.sim != nil && op.sim.ops != nil {
			if edCtx := op.entityDeployContext(); edCtx != nil {
				dir := mcnistDirectionOf(op, "")
				pos := [2]int{int(math.Round(op.cell[0])), int(math.Round(op.cell[1]))}
				tokSpec := buildMcnistTokenSpec(op, pos, dir, nil)
				if summon, err := edCtx.SpawnSummon(op, tokSpec, 0, 0); err == nil {
					rt.DeployToken(summon)
					rt.TokenDirection = dir
					edCtx.RecordEvent("entity_deploy", summon.spec.Name)
					trace("ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d slots=0 cost=0",
						edCtx.T, op.spec.Name, summon.spec.Name, pos[0], pos[1])
				}
			}
		}
	}
}
func (mcnistHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op != nil && op.mcnistRuntime != nil {
		op.mcnistRuntime.ClearAll()
	}
}

type mcnistTokenHandler struct{}

func (mcnistTokenHandler) CharID() string { return mcnistTokenID }
func (mcnistTokenHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op == nil || op.owner == nil || op.owner.mcnistRuntime == nil {
		return
	}
	rt := op.owner.mcnistRuntime
	if rt.TokenOp == op {
		rt.TokenDeployed = false
		rt.TokenOp = nil
		rt.TokenDirection = ""
		rt.TokenBarrier = McnistBarrierHolder{}
		rt.TokenCooldown = 40.0
	}
}
func (mcnistHandler) MaxTarget(o *operator) (int, bool) {
	if o.mcnistRuntime != nil && o.skillActive {
		cfg := o.mcnistRuntime.Config
		if cfg.Slot == 1 || cfg.Slot == 3 {
			return 99, true
		}
	}
	return 0, false
}
func (mcnistHandler) AtkScale(o *operator) (float64, bool) {
	if o.mcnistRuntime != nil && o.skillActive {
		cfg := o.mcnistRuntime.Config
		if cfg.Slot == 1 && cfg.S1AtkScale > 0 {
			return cfg.S1AtkScale, true
		} else if cfg.Slot == 2 {
			// S2 黑板 atk_scale 是屏障爆破倍率，常规普攻保持 1.0 倍率
			return 1.0, true
		} else if cfg.Slot == 3 && cfg.S3CrossAtkScale > 0 {
			return cfg.S3CrossAtkScale, true
		}
	}
	return 0, false
}
func (mcnistHandler) HitCount(o *operator) (int, bool) {
	if o.mcnistRuntime != nil && o.skillActive && o.mcnistRuntime.Config.Slot == 1 {
		return o.mcnistRuntime.Config.S1Times, true // 5连击
	}
	return 0, false
}
func (mcnistHandler) ModifyATK(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S2/S3 加攻，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿。
	if o.spec.Active == nil && o.mcnistRuntime != nil && o.skillActive {
		cfg := o.mcnistRuntime.Config
		if cfg.Slot == 2 && cfg.S2Atk > 0 {
			cur += o.spec.ATK * cfg.S2Atk
		} else if cfg.Slot == 3 && cfg.S3Atk > 0 {
			cur += o.spec.ATK * cfg.S3Atk
		}
	}
	return cur
}

type ulpiaHandler struct{}

func (ulpiaHandler) CharID() string { return "char_4145_ulpia" }
func (ulpiaHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildUlpiaSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		src.Direction = row.Direction
		attachUlpiaStageCells(src, row.WalkableCells, row.DeployableMeleeCells)
		if err := attachUlpiaSkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.UlpiaSource = src
	return nil
}
func (ulpiaHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.UlpiaSource != nil && out.UlpiaSource.ConsumerImplemented {
		return ulpiaRemainingGapsFromSpec(out.UlpiaSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (ulpiaHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.UlpiaSource != nil && op.UlpiaSource.ConsumerImplemented {
		return ulpiaRemainingGapsFromSpec(op.UlpiaSource, op.Name, instance)
	}
	return nil
}

// 强攻特性按当前阻挡上限取目标。S2 不应被通用技能面板的 MaxTarget=1 覆盖。
func (ulpiaHandler) MaxTarget(o *operator) (int, bool) {
	if o.ulpiaState == nil || o.ulpiaState.Config == nil || o.ulpiaState.Config.Slot != 2 {
		return 0, false
	}
	return max(1, o.effectiveBlockLimit()), true
}
func (ulpiaHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.UlpiaSource != nil && o.spec.UlpiaSource.Slot == 1 && len(o.spec.UlpiaSource.SkillRangeAbsCells) > 0 {
		return o.spec.UlpiaSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (ulpiaHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.ulpiaState == nil || op.ulpiaState.Config == nil {
		return
	}
	var enemies []*enemy
	if op.sim != nil && op.sim.enemies != nil {
		enemies = op.sim.operatorEnemies()
	}
	switch op.ulpiaState.Config.Slot {
	case 1:
		ulpiaActivateS1(op, enemies, t, verdict)
	case 3:
		ulpiaActivateS3(op, enemies, t, verdict)
	}
}
func (ulpiaHandler) OnSkillDeactivate(op *operator) {
	var t float64
	var verdict *Verdict
	if op.sim != nil {
		if op.sim.time != nil {
			t = *op.sim.time
		}
		verdict = op.sim.verdict
	}
	ulpiaDeactivate(op, t, verdict)
}
func (ulpiaHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	ulpiaTick(ops, enemies, dt, t, verdict)
}
func (ulpiaHandler) ModifyMaxHP(o *operator, cur float64) float64 {
	if o.ulpiaState != nil {
		hpBonus, _ := o.ulpiaState.ulpiaTalent2Bonus()
		return cur + hpBonus
	}
	return cur
}
func (ulpiaHandler) ModifyATK(o *operator, cur float64) float64 {
	if o.ulpiaState != nil {
		_, atkBonus := o.ulpiaState.ulpiaTalent2Bonus()
		return cur + atkBonus
	}
	return cur
}
func (ulpiaHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if op != nil && op.ulpiaState != nil {
		op.ulpiaState.KillStack = 0
		if op.sim != nil && op.sim.ops != nil {
			ulpiaRefreshAbyssalAura(*op.sim.ops)
		}
	}
}

type radianHandler struct{}

func (radianHandler) CharID() string { return radianCharID }
func (radianHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildRadianSourceSpec(st, row.Skill, skillLevel)
	if src != nil {
		src.MapKnown = row.MapKnown
		src.DeployableMeleeCells = append([][2]int(nil), row.DeployableMeleeCells...)
		src.DeployableRangedCells = append([][2]int(nil), row.DeployableRangedCells...)
	}
	out.RadianSource = src
	return err
}
func (radianHandler) FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	out := gaps[:0]
	for _, g := range gaps {
		if g.ID == "trait.summon_entity" || g.ID == "talent.summon_entity" || g.ID == "skill.summon_entity" {
			continue
		}
		out = append(out, g)
	}
	return out
}
func (radianHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.RadianSource != nil && op.RadianSource.ConsumerImplemented {
		return radianRemainingGapsFromSpec(op.RadianSource, op.Name, instance)
	}
	return nil
}
func (radianHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.RadianSource == nil {
		return fmt.Errorf("radian deploy: RadianSource is nil")
	}
	cfg, err := decodeRadianRuntimeConfig(op.spec.RadianSource)
	if err != nil {
		return fmt.Errorf("radian deploy decode config: %w", err)
	}
	var spCost, initSp float64
	if op.spec.Skill != nil {
		spCost = op.spec.Skill.SPCost
		initSp = op.spec.Skill.InitSP
	}
	st := newRadianCombatState(op.spec.Name, cfg, op.spec.ATK, op.spec.DEF, op.spec.MaxHP, spCost, initSp)
	// 生产 BuildSpecFull 路径已由 talentPanelMods 将第二天赋攻防血比例折入 op.spec，
	// 避免对本体数值重复乘算第二天赋比例；召唤塔仍按 cfg.Talent2*Ratio 独立计算。
	if len(op.spec.TalentPanelMods) > 0 {
		st.OwnerAtk = op.spec.ATK
		st.OwnerDef = op.spec.DEF
		st.OwnerMaxHp = op.spec.MaxHP
	}
	st.OwnerHp = op.hp
	op.radianState = &st
	return nil
}
func (radianHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	radianSimTick(ops, enemies, dt, t, spec, verdict)
}
func (radianHandler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}
func (radianHandler) ModifyATK(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S2/S3 加攻，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，杜绝双重叠加。
	if o.spec.Active == nil && o.radianState != nil && (o.skillActive || o.radianState.SkillActive) {
		switch o.radianState.Deployment.Config.Slot {
		case 2:
			cur += o.spec.ATK * o.radianState.Deployment.Config.S2AtkBuff
		case 3:
			cur += o.spec.ATK * o.radianState.Deployment.Config.S3AtkBuff
		}
	}
	return cur
}
func (radianHandler) ModifyDEF(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 def 在 spec.Active.DEF 中计入 S1 加防，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，杜绝双重叠加。
	if o.spec.Active == nil && o.radianState != nil && (o.skillActive || o.radianState.SkillActive) {
		if o.radianState.Deployment.Config.Slot == 1 {
			cur += o.spec.DEF * o.radianState.Deployment.Config.S1DefBuff
		}
	}
	return cur
}
func (radianHandler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.radianState == nil {
		return
	}
	st := op.radianState
	if st.SkillMaxSP <= 0 {
		st.SkillMaxSP = 1
	}
	st.SkillSP = st.SkillMaxSP
	st.SkillActive = false
	_ = st.TriggerSkill(t)
	if st.Deployment.Config.Slot == 1 {
		st.BarrierHp = op.maxHP() * st.Deployment.Config.S1BarrierRatio
	}
}
func (radianHandler) OnSkillDeactivate(op *operator) {
	if op.radianState == nil {
		return
	}
	op.radianState.FinishSkill(0)
}
func (radianHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.radianState == nil || dealt <= 0 || target == nil || !target.alive() {
		return
	}
	st := op.radianState
	cfg := st.Deployment.Config
	if (op.skillActive || st.SkillActive) && cfg.Slot == 3 {
		applyRadianS3Debuffs(target, cfg)
	}
}
func (radianHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if ctx == nil || owner == nil || owner.radianState == nil {
		return false, nil
	}
	st := owner.radianState
	cfg := st.Deployment.Config
	who := cfg.TokenKey
	switch cfg.Slot {
	case 1:
		who = "戴乌"
	case 2:
		who = "鳞地"
	case 3:
		who = "棱镜塔"
	}
	if req.TokenKey != "" && req.TokenKey != cfg.TokenKey {
		ctx.RecordRejection(req.TokenKey, fmt.Sprintf("电弧当前技能槽 %d 仅允许部署 %s", cfg.Slot, cfg.TokenKey))
		return true, nil
	}
	if ctx.T < st.Deployment.NextDeploy {
		ctx.RecordRejection(who, fmt.Sprintf("召唤塔部署冷却中（%.2fs）", st.Deployment.NextDeploy))
		return true, nil
	}
	if st.Deployment.Inventory <= 0 {
		ctx.RecordRejection(who, "召唤物库存不足")
		return true, nil
	}
	if len(st.Deployment.ActiveTokens()) >= cfg.FieldMax {
		ctx.RecordRejection(who, fmt.Sprintf("场上电弧召唤物已达同时上限（%d）", cfg.FieldMax))
		return true, nil
	}
	const tokenSlots = 1
	if !ctx.CanOccupySlots(tokenSlots) {
		ctx.RecordRejection(who, fmt.Sprintf("部署位已满（同时上限 %d，需要 %d）", ctx.Spec.DeployLimit, tokenSlots))
		return true, nil
	}
	src := owner.spec.RadianSource
	var ops []*operator
	if ctx.Ops != nil {
		ops = *ctx.Ops
	}
	isMelee := src != nil && inCells(src.DeployableMeleeCells, req.Position)
	isRanged := src != nil && inCells(src.DeployableRangedCells, req.Position)
	cell := RadianDeploymentCell{
		Position:       req.Position,
		MapKnown:       src != nil && src.MapKnown,
		Deployable:     isMelee || isRanged,
		OccupancyKnown: ctx.Ops != nil,
		RoleOccupied:   roleOccupiedAt(ops, req.Position),
		IsHighland:     isRanged && (cfg.Slot == 3 || !isMelee),
	}
	if err := st.Deployment.CheckDeployable(cell); err != nil {
		ctx.RecordRejection(who, err.Error())
		return true, nil
	}
	costNeed := int(math.Round(cfg.TokenCost))
	if costNeed <= 0 && req.Cost > 0 {
		costNeed = req.Cost
	}
	if costNeed > 0 && ctx.AvailableCost() < float64(costNeed) {
		ctx.RecordCostDenied(who, costNeed)
		return true, nil
	}
	dir := RadianDirection(req.Direction)
	if dir != RadianDirRight && dir != RadianDirLeft && dir != RadianDirUp && dir != RadianDirDown {
		dir = RadianDirRight
	}
	tok, err := st.Deployment.DeployToken(ctx.T, cell, dir, nil)
	if err != nil {
		ctx.RecordRejection(who, err.Error())
		return true, nil
	}
	if costNeed > 0 && !ctx.SpendCost(costNeed) {
		st.Deployment.Inventory++
		tok.Alive = false
		ctx.RecordCostDenied(who, costNeed)
		return true, nil
	}
	dmgType := "PHYSICAL"
	if cfg.Slot == 3 {
		dmgType = "MAGIC"
	}
	tokSpec := OperatorSpec{
		CharID:         cfg.TokenKey,
		Name:           tok.Name,
		Cell:           req.Position,
		MaxHP:          tok.MaxHp,
		ATK:            tok.Atk,
		DEF:            tok.Def,
		RES:            tok.MagicResistance,
		BlockCnt:       tok.BlockCnt,
		AttackInterval: 0, // 由 radianSimTick 统一驱动召唤塔攻击与技能联动
		DamageType:     dmgType,
		DeployCost:     costNeed,
		Range:          radianTokenRangeCells(tok),
	}
	summon, err := ctx.SpawnSummon(owner, tokSpec, tokenSlots, costNeed)
	if err != nil {
		return true, err
	}
	tok.Unit = summon
	summon.radianToken = tok
	if ctx.Ops != nil {
		dismissWangProjectileAt(*ctx.Ops, req.Position)
	}
	ctx.RecordEvent("entity_deploy", tok.Name)
	trace("RADIAN-ENTITY-DEPLOY t=%.4f owner=%s token=%s id=%d cell=%d,%d dir=%s cost=%d inv=%d",
		ctx.T, owner.spec.Name, cfg.TokenKey, tok.ID, req.Position[0], req.Position[1], dir, costNeed, st.Deployment.Inventory)
	return true, nil
}

type dminonHandler struct{}

func (dminonHandler) CharID() string { return dminonCharID }
func (dminonHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildDminonSourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if err := attachDminonSkillRange(src, row.Direction, row.Position); err != nil {
		return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
	}
	out.DminonSource = src
	return nil
}
func (dminonHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.DminonSource != nil && out.DminonSource.ConsumerImplemented {
		return dminonRemainingGapsFromSpec(out.DminonSource, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (dminonHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.DminonSource != nil && op.DminonSource.ConsumerImplemented {
		return dminonRemainingGapsFromSpec(op.DminonSource, op.Name, instance)
	}
	return nil
}
func (dminonHandler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	dminonSimTick(ops, enemies, dt, t, spec, verdict)
}
func (dminonHandler) MaxTarget(o *operator) (int, bool) {
	return 99, true
}
func (dminonHandler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.DminonSource != nil && len(o.spec.DminonSource.SkillRangeAbsCells) > 0 {
		return o.spec.DminonSource.SkillRangeAbsCells, true
	}
	return nil, false
}
func (dminonHandler) DodgeVs(o *operator, damageType string) (float64, bool) {
	return 0.50, true
}
func (dminonHandler) ModifyInterval(o *operator, cur float64) float64 {
	if o.dminonRuntime == nil || !o.skillActive {
		return cur
	}
	cfg := o.dminonRuntime.Config
	// 生产 BuildSpecFull 路径已通过通用键表 attack_speed 在 spec.Active.Interval 中计入技能攻速，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿；S2 首次开启尚未触发 +30 攻速时剔除提前计入的加成。
	if o.spec.Active != nil {
		if cfg.Slot == 2 && !o.dminonRuntime.IsPermanent && cfg.S2AttackSpeed != 0 {
			cur *= clampASPD(100+cfg.S2AttackSpeed) / 100.0
		}
		return cur
	}
	aspd := 0.0
	switch cfg.Slot {
	case 1:
		aspd = cfg.S1AttackSpeed
	case 2:
		if o.dminonRuntime.IsPermanent {
			aspd = cfg.S2AttackSpeed
		}
	case 3:
		aspd = cfg.S3AttackSpeed
	}
	if aspd != 0 {
		cur *= 100 / clampASPD(100+aspd)
	}
	return cur
}

type sbell2Handler struct{}

func (sbell2Handler) CharID() string { return sbell2CharID }
func (sbell2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	src, err := buildSbell2SourceSpec(st, row.Skill, skillLevel)
	if err != nil {
		return err
	}
	if src != nil {
		src.Direction = row.Direction
		attachSbell2StageWalkable(src, row.WalkableCells)
		if err := attachSbell2SkillRange(src, row.Direction, row.Position); err != nil {
			return fmt.Errorf("%s（%s）的技能范围：%v", row.Operator, row.Entry.CharID, err)
		}
	}
	out.Sbell2Source = src
	return nil
}
func (sbell2Handler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	if out.Sbell2Source != nil && out.Sbell2Source.ConsumerImplemented {
		return sbell2RemainingGapsFromSpec(out.Sbell2Source, out.Name, row.PlanIdx), true
	}
	return nil, false
}
func (sbell2Handler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	if op.Sbell2Source != nil && op.Sbell2Source.ConsumerImplemented {
		return sbell2RemainingGapsFromSpec(op.Sbell2Source, op.Name, instance)
	}
	return nil
}
func (sbell2Handler) TargetRange(o *operator) ([][2]int, bool) {
	if o.skillActive && o.spec.Sbell2Source != nil && len(o.spec.Sbell2Source.SkillRangeAbsCells) > 0 {
		return o.spec.Sbell2Source.SkillRangeAbsCells, true
	}
	return nil, false
}
func (sbell2Handler) Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	sbell2SimTick(ops, enemies, dt, t, spec, verdict)
}
func (sbell2Handler) DamageType(o *operator) (string, bool) {
	return "MAGIC", true
}
func (sbell2Handler) MaxTarget(o *operator) (int, bool) {
	if o.skillActive {
		return 99, true
	}
	return 0, false
}
func (sbell2Handler) AtkScale(o *operator) (float64, bool) {
	if o.sbell2Runtime == nil || o.sbell2Runtime.Config == nil || !o.skillActive {
		return 0, false
	}
	cfg := o.sbell2Runtime.Config
	if cfg.Slot == 2 && cfg.S2AtkScaleS2 > 0 {
		return cfg.S2AtkScaleS2, true
	}
	if cfg.Slot == 3 && cfg.S3AtkScaleS3 > 0 {
		return cfg.S3AtkScaleS3, true
	}
	return 0, false
}
func (sbell2Handler) ModifyATK(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 atk 在 spec.Active.ATK 中计入 S3 加攻，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，杜绝与 Active 重复叠加。
	if o.spec.Active == nil && o.skillActive && o.sbell2Runtime != nil && o.sbell2Runtime.Config != nil {
		if o.sbell2Runtime.Config.Slot == 3 && o.sbell2Runtime.Config.S3Atk != 0 {
			cur += o.spec.ATK * o.sbell2Runtime.Config.S3Atk
		}
	}
	return cur
}
func (sbell2Handler) ModifyInterval(o *operator, cur float64) float64 {
	// 生产 BuildSpecFull 路径已通过通用键表 attack_speed 在 spec.Active.Interval 中计入 S3 攻速，
	// 仅在未装配 Active 的手工测试夹具下兜底补偿，杜绝与 Active 重复叠加。
	if o.spec.Active == nil && o.skillActive && o.sbell2Runtime != nil && o.sbell2Runtime.Config != nil {
		if o.sbell2Runtime.Config.Slot == 3 && o.sbell2Runtime.Config.S3AttackSpeed != 0 {
			cur *= 100.0 / clampASPD(100.0+o.sbell2Runtime.Config.S3AttackSpeed)
		}
	}
	return cur
}
func (sbell2Handler) ModifyDEF(o *operator, cur float64) float64 {
	if o.sbell2Runtime != nil {
		cur += o.sbell2Runtime.TraitBonusDEF(o.skillActive, o.spec.DEF)
	}
	return cur
}
func (sbell2Handler) ModifyRES(o *operator, cur float64) float64 {
	if o.sbell2Runtime != nil {
		cur += o.sbell2Runtime.TraitBonusRES(o.skillActive)
	}
	return cur
}
func (sbell2Handler) OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict) {
	if op.sbell2Runtime == nil || op.sbell2Runtime.Config == nil {
		return
	}
	rt := op.sbell2Runtime
	cfg := rt.Config
	switch cfg.Slot {
	case 1:
		var enemies []*enemy
		if op.sim != nil && op.sim.enemies != nil {
			enemies = op.sim.operatorEnemies()
		}
		rangeSet := make(map[[2]int]bool, len(op.targetRange()))
		for _, c := range op.targetRange() {
			rangeSet[c] = true
		}
		var targets []*enemy
		for _, e := range enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			cx, cy := e.cell()
			if rangeSet[[2]int{cx, cy}] {
				targets = append(targets, e)
			}
		}
		dmgMult := rt.DamageMultiplier(len(targets))
		atkNow := op.atk()
		for _, target := range targets {
			if cfg.S1AtkScale > 0 {
				dmg := resolveDamage(atkNow, "MAGIC", cfg.S1AtkScale, target.spec.DEF, target.res(), target.dodgeVs("MAGIC"))
				dmg *= dmgMult
				dealt := target.takeTyped(dmg, "MAGIC", op, false)
				if dealt > 0 {
					rt.TotalMagicDamage += dealt
					if verdict != nil {
						verdict.DamageDealt += dealt
						if !target.alive() && !target.pendingReborn() {
							target.deathTime = t
							verdict.Events = append(verdict.Events, Event{T: t, Kind: "kill", Who: target.spec.Name})
						}
					}
				}
			}
			if target.alive() && cfg.S1Cold > 0 {
				target.applyCold(cfg.S1Cold, true)
				rt.ColdApplications++
			}
			if target.alive() && cfg.S1Force != 0 {
				dirStr := "Right"
				if op.spec.Sbell2Source != nil && op.spec.Sbell2Source.Direction != "" {
					dirStr = op.spec.Sbell2Source.Direction
				} else if len(op.spec.Range) > 0 {
					dirStr = deriveDirectionFromRange(op.spec.Cell, op.spec.Range)
				}
				fv := facingVector(dirStr)
				applyPush(target, op.cell, [2]float64{float64(fv[0]), float64(fv[1])}, cfg.S1Force, op)
			}
		}
		if cfg.S1TrigCnt > 0 && op.sim != nil && op.sim.mechanisms != nil {
			opIndex := -1
			if op.sim.objs != nil {
				for i, candidate := range *op.sim.objs {
					if candidate == op {
						opIndex = i
						break
					}
				}
			}
			if opIndex >= 0 {
				dirStr := "Right"
				var walkable [][2]int
				if op.spec.Sbell2Source != nil {
					if op.spec.Sbell2Source.Direction != "" {
						dirStr = op.spec.Sbell2Source.Direction
					}
					walkable = op.spec.Sbell2Source.WalkableCells
				}
				op.sim.mechanisms.SnowSpreadForward(opIndex, facingVector(dirStr), cfg.S1TrigCnt, walkable)
			}
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T:    t,
				Kind: "sbell2_s1_cast",
				Who:  op.spec.Name,
			})
		}
	case 3:
		rt.S3AttractRemaining = cfg.S3AttractTime
		if cfg.S3AttractTime > 0 && op.sim != nil && op.sim.enemies != nil {
			sbell2ApplyS3Attract(op, op.sim.operatorEnemies(), cfg.S3AttractTime)
		}
	}
}
func (sbell2Handler) OnSkillDeactivate(op *operator) {
	if op != nil && op.sim != nil && op.sim.enemies != nil {
		cancelAttractFrom(op, op.sim.operatorEnemies())
	}
}
func sbell2AttractTargetPos(op *operator, e *enemy) [2]float64 {
	if op == nil {
		return [2]float64{}
	}
	var walkable [][2]int
	if op.spec.Sbell2Source != nil && len(op.spec.Sbell2Source.WalkableCells) > 0 {
		walkable = op.spec.Sbell2Source.WalkableCells
	} else if op.sim != nil && op.sim.spec != nil && len(op.sim.spec.WalkableCells) > 0 {
		walkable = op.sim.spec.WalkableCells
	}
	if len(walkable) == 0 {
		return op.cell
	}
	ox := int(math.RoundToEven(op.cell[0]))
	oy := int(math.RoundToEven(op.cell[1]))
	if inCells(walkable, [2]int{ox, oy}) {
		return op.cell
	}
	// 高台部署时：取攻击范围/自身周围最近的可达地面格作为诱导聚怪落点
	bestCell := [2]int{}
	bestOpDist2 := math.Inf(1)
	bestEnemyDist2 := math.Inf(1)
	found := false
	for _, wc := range walkable {
		od2 := float64((wc[0]-ox)*(wc[0]-ox) + (wc[1]-oy)*(wc[1]-oy))
		ed2 := 0.0
		if e != nil {
			dx := float64(wc[0]) - e.position[0]
			dy := float64(wc[1]) - e.position[1]
			ed2 = dx*dx + dy*dy
		}
		if !found || od2 < bestOpDist2-1e-9 || (math.Abs(od2-bestOpDist2) <= 1e-9 && ed2 < bestEnemyDist2) {
			found = true
			bestCell = wc
			bestOpDist2 = od2
			bestEnemyDist2 = ed2
		}
	}
	if !found {
		return op.cell
	}
	return [2]float64{float64(bestCell[0]), float64(bestCell[1])}
}
func sbell2ApplyS3Attract(op *operator, enemies []*enemy, duration float64) {
	if op == nil || duration <= 0 {
		return
	}
	rangeSet := make(map[[2]int]bool, len(op.targetRange()))
	for _, c := range op.targetRange() {
		rangeSet[c] = true
	}
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		cx, cy := e.cell()
		if rangeSet[[2]int{cx, cy}] {
			spd := math.Max(dispMinAttractSpeed, e.spec.MoveSpeed)
			applyAttract(e, sbell2AttractTargetPos(op, e), spd, duration, op)
		}
	}
}

func (asclnHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.AsclnSource == nil {
		return fmt.Errorf("ascln deploy: AsclnSource is nil")
	}
	cfg, err := decodeAsclnRuntimeConfig(op.spec.AsclnSource)
	if err != nil {
		return fmt.Errorf("ascln deploy decode config: %w", err)
	}
	cfg.RNGSeed = operatorProbSeed(op.spec)
	op.asclnRuntime = newAsclnRuntime(cfg)
	op.asclnRuntime.AdjacentHighground = op.spec.AsclnSource.AdjacentHighground
	if !op.asclnRuntime.AdjacentHighground && spec != nil && len(spec.HighlandCells) > 0 {
		col, row := int(op.cell[0]), int(op.cell[1])
		for _, n := range [4][2]int{{col, row - 1}, {col, row + 1}, {col - 1, row}, {col + 1, row}} {
			if hasCell(spec.HighlandCells, n[0], n[1]) {
				op.asclnRuntime.AdjacentHighground = true
				break
			}
		}
	}
	op.asclnRuntime.SyncS1Charges(op)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "ascln_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, cfg.RNGSeed),
		})
	}
	return nil
}

func (typhonHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.TyphonSource == nil {
		return fmt.Errorf("typhon deploy: TyphonSource is nil")
	}
	cfg, err := decodeTyphonRuntimeConfig(op.spec.TyphonSource)
	if err != nil {
		return fmt.Errorf("typhon deploy decode config: %w", err)
	}
	cfg.RNGSeed = operatorProbSeed(op.spec)
	op.typhonRuntime = newTyphonRuntime(cfg)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "typhon_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, cfg.RNGSeed),
		})
	}
	return nil
}

func (oxiHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.OxiSource == nil {
		return fmt.Errorf("oxi deploy: OxiSource is nil")
	}
	cfg, err := decodeOxiRuntimeConfig(op.spec.OxiSource)
	if err != nil {
		return fmt.Errorf("oxi deploy decode config: %w", err)
	}
	cfg.RNGSeed = operatorProbSeed(op.spec)
	op.oxiRuntime = newOxiRuntime(cfg)
	op.oxiRuntime.SyncS2Charges(op)
	op.oxiRuntime.Position = [2]int{int(op.cell[0]), int(op.cell[1])}
	op.oxiRuntime.Dir = deriveDirectionFromRange(op.spec.Cell, op.spec.Range)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "oxi_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, cfg.RNGSeed),
		})
	}
	return nil
}

func (ulpiaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.UlpiaSource == nil {
		return fmt.Errorf("ulpia deploy: UlpiaSource is nil")
	}
	cfg, err := decodeUlpiaRuntimeConfig(op.spec.UlpiaSource)
	if err != nil {
		return fmt.Errorf("ulpia deploy decode config: %w", err)
	}
	op.ulpiaState = newUlpiaBattleState(cfg)
	return nil
}

func (tockaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.TockaSource == nil {
		return fmt.Errorf("tocka deploy: TockaSource is nil")
	}
	cfg, err := decodeTockaRuntimeConfig(op.spec.TockaSource)
	if err != nil {
		return fmt.Errorf("tocka deploy decode config: %w", err)
	}
	cfg.RNGSeed = operatorProbSeed(op.spec)
	op.tockaRuntime = newTockaRuntime(cfg)
	return nil
}

func (dminonHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.DminonSource == nil {
		return fmt.Errorf("dminon deploy: DminonSource is nil")
	}
	cfg, err := decodeDminonRuntimeConfig(op.spec.DminonSource)
	if err != nil {
		return fmt.Errorf("dminon deploy decode config: %w", err)
	}
	cfg.RNGSeed = operatorProbSeed(op.spec)
	op.dminonRuntime = newDminonRuntime(cfg)
	baseCells := op.spec.DminonSource.BaseRangeAbsCells
	if len(baseCells) == 0 {
		baseCells = op.targetRange()
	}
	skillCells := op.spec.DminonSource.SkillRangeAbsCells
	op.dminonRuntime.InitRealm(baseCells, skillCells)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "dminon_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, cfg.RNGSeed),
		})
	}
	return nil
}

func (logosHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.logosState != nil {
		logosTalent2OnHit(op, target, t, verdict)
		if dt := op.damageType(); dt == "" || dt == "MAGIC" {
			logosApplyModXEP(op, target, dealt, t)
		}
		logosGrantModYSP(op, target)
	}
}

func (asclnHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.asclnRuntime != nil {
		op.asclnRuntime.ApplyT1Debuff(target.index)
	}
}

func (oxiHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.oxiRuntime == nil {
		return
	}
	op.oxiRuntime.applyT1BurnEP(op, target, dealt, t)
	if (op.oxiRuntime.S1EmpoweredSwing || op.skillActive) && op.oxiRuntime.Config != nil && op.oxiRuntime.Config.Slot == 1 && op.oxiRuntime.Config.S1Fear > 0 && !target.spec.IsFlying {
		target.applyFear(op.oxiRuntime.Config.S1Fear, [2]int{int(op.cell[0]), int(op.cell[1])})
		op.oxiRuntime.TotalFearsApplied++
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T:    t,
				Kind: "oxi_s1_fear",
				Who:  op.spec.Name,
			})
		}
	}
}

func (typhonHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.typhonRuntime == nil {
		return
	}
	op.typhonRuntime.TotalAttacks++
	op.typhonRuntime.TotalDamageDealt += dealt
	op.typhonRuntime.RecordHit(target)
	if op.skillActive && op.typhonRuntime.Config.Slot == 2 {
		if op.probChance(op.typhonRuntime.Config.S2AttackProb, "typhon_s2_stun", t, verdict) {
			target.applyStun(op.typhonRuntime.Config.S2AttackStun)
			op.typhonRuntime.TotalStunsApplied++
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "typhon_s2_stun",
					Who: fmt.Sprintf("%s → %s", op.spec.Name, target.spec.Name),
				})
			}
		}
	}
	if op.skillActive && op.typhonRuntime.Config.Slot == 3 {
		target.applyStun(op.typhonRuntime.Config.S3Stun)
		op.typhonRuntime.TotalStunsApplied++
	}
}

func (tockaHandler) OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict) {
	if op.tockaRuntime == nil {
		return
	}
	if op.tockaRuntime.EmpoweredAttackReady {
		op.tockaRuntime.EmpoweredAttackReady = false
		op.tockaRuntime.TotalEmpoweredHits++
		rRadius := op.tockaRuntime.Config.T2ProjectileRange
		if rRadius <= 0 {
			rRadius = 1.5
		}
		dmgType := op.damageType()
		if dmgType == "" {
			dmgType = "PHYSICAL"
		}
		atkNow := op.atk()
		scaleNow := op.atkScale()
		for _, e := range enemies {
			if e == nil || !e.alive() || e.offMap || e.leaked {
				continue
			}
			dist := num.Hypot(e.position[0]-target.position[0], e.position[1]-target.position[1])
			if dist <= rRadius {
				if e != target {
					splashDmg := resolveDamage(atkNow, dmgType, scaleNow, e.def(), e.res(), e.dodgeVs(dmgType))
					dealtSplash := e.takeTyped(splashDmg, dmgType, op, false)
					if verdict != nil {
						verdict.DamageDealt += dealtSplash
						if !e.alive() {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "kill", Who: e.spec.Name + " (雪的印痕)",
							})
						}
					}
				}
				if e.alive() {
					op.tockaRuntime.ApplyT2Weaken(e)
				}
			}
		}
	}
	if op.skillActive && op.tockaRuntime.Config.Slot == 3 {
		if stunSec := op.tockaRuntime.Config.S3AttackStun; stunSec > 0 {
			target.applyStun(stunSec)
			op.tockaRuntime.TotalStunsApplied++
		}
	}
}

func (entelechiaHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if store, err := newEntelechiaStealStore(op); err == nil {
		op.entelechiaSteal = store
	}
	op.entelechiaRuntime = newEntelechiaRuntime(op)
	op.entelechiaDOTTargets = make(map[*enemy]float64)
	op.entelechiaPulseTimer = 0
	op.entelechiaLowHPTrigger = false
	return nil
}

func (sakikoHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	op.sakikoStore = &sakikoOrdinaryStore{owner: op}
	op.sakikoSineBindings = nil
	op.sakikoMotions = make(map[int]*sakikoNoteMotion)
	op.sakikoState = newSakikoRuntimeState(op.spec.SakikoSource)
	op.sakikoFeverDeathPrevented = false
	return nil
}

func (shuHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.ShuSource == nil {
		return fmt.Errorf("shu deploy: ShuSource is nil")
	}
	cfg, err := decodeShuRuntimeConfig(op.spec.ShuSource)
	if err != nil {
		return fmt.Errorf("shu deploy decode config: %w", err)
	}
	op.shuState = newShuBattleState(cfg)
	op.shuState.SowableCells = spec.SowableCells
	if cfg.BornSow {
		op.shuState.sowSelf(cellOf(op.cell), op.spec.Name)
	}
	return nil
}

func (logosHandler) OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error {
	if op.spec.LogosSource == nil {
		return fmt.Errorf("logos deploy: LogosSource is nil")
	}
	cfg, err := decodeLogosRuntimeConfig(op.spec.LogosSource)
	if err != nil {
		return fmt.Errorf("logos deploy decode config: %w", err)
	}
	seed := operatorProbSeed(op.spec)
	op.logosState = newLogosBattleState(cfg, seed)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "logos_rng_seed",
			Who: fmt.Sprintf("%s seed=%d", op.spec.Name, seed),
		})
	}
	return nil
}
