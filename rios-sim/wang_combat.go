package main

import (
	"fmt"
	"math"
)

// Executable bridge for one explicitly selected S2/S3 trigger. Qualified targets
// and their cell membership are verified BEFORE stone consumption. Missing
// simulation-frame selection is still an incomplete production capability.
type wangCombatState struct {
	Deployment wangDeploymentState
	Slows      map[*enemy]*wangSlowEffects
	DOTs       []wangTargetDOT
}

func (w *wangCombatState) triggerAOE(stoneID uint64, entering *enemy, targets []*enemy, atk, now float64, verdict *Verdict) ([]wangHitWitness, error) {
	cfg := w.Deployment.Config
	if math.IsNaN(now) || math.IsInf(now, 0) || now < 0 {
		return nil, fmt.Errorf("invalid wang event time")
	}
	if cfg.Slot != 2 && cfg.Slot != 3 {
		return nil, fmt.Errorf("wang AOE requires slot2 or3")
	}
	if entering == nil || !entering.alive() || entering.leaked || verdict == nil {
		return nil, fmt.Errorf("wang entering target or verdict missing")
	}
	// Copy the field: preflight must not mutate production state on any refusal.
	field := w.Deployment.Field
	field.stones = append([]wangStone(nil), field.stones...)
	x, y := entering.cell()
	event, err := field.trigger(stoneID, Cell{x, y}, cfg.Slot)
	if err != nil {
		return nil, err
	}
	area := map[Cell]bool{}
	for _, c := range event.DamageCells {
		area[c] = true
	}
	for _, e := range targets {
		if e == nil {
			return nil, fmt.Errorf("wang nil target")
		}
		x, y := e.cell()
		if !area[Cell{x, y}] {
			return nil, fmt.Errorf("wang target outside damage cells")
		}
	}
	amounts, err := wangPrepareMagicHits(targets, atk, cfg, event.Stacks)
	if err != nil {
		return nil, err
	}
	if cfg.Slot == 2 && (cfg.EffectDuration <= 0 || math.IsNaN(cfg.EffectDuration) || math.IsInf(cfg.EffectDuration, 0) || math.IsNaN(cfg.SlowFactor) || math.IsInf(cfg.SlowFactor, 0) || cfg.SlowFactor < 0 || cfg.SlowFactor > 1) {
		return nil, fmt.Errorf("wang slow parameters missing")
	}
	w.Deployment.Field = field
	var hits []wangHitWitness
	for i, e := range targets {
		hit, err := wangApplyMagicHit(e, nil, amounts[i], now, verdict)
		if err != nil {
			return hits, err
		}
		hits = append(hits, hit)
		if cfg.Slot == 2 {
			if w.Slows == nil {
				w.Slows = map[*enemy]*wangSlowEffects{}
			}
			if e.wangSlows == nil {
				e.wangSlows = &wangSlowEffects{}
			}
			w.Slows[e] = e.wangSlows
			if err := w.Slows[e].add(now, cfg.EffectDuration, cfg.SlowFactor); err != nil {
				return hits, err
			}
		}
	}
	return hits, nil
}

// wangBattleState owns Wang's synchronized SP/inventory runtime and stone combat
// state inside sim.go's main loop.
type wangBattleState struct {
	Owner  string
	Skill  *wangSkillRuntime
	Combat wangCombatState
}

func newWangBattleState(owner string, cfg wangRuntimeConfig) (*wangBattleState, error) {
	if owner == "" {
		return nil, fmt.Errorf("wang battle state requires owner identity")
	}
	skillRt, err := newWangSkillRuntime(cfg)
	if err != nil {
		return nil, err
	}
	return &wangBattleState{
		Owner: owner,
		Skill: skillRt,
		Combat: wangCombatState{
			Deployment: wangDeploymentState{
				Owner:     owner,
				Config:    cfg,
				Inventory: skillRt.Inventory,
			},
		},
	}, nil
}

func (w *wangBattleState) syncInventory() {
	w.Combat.Deployment.Inventory = w.Skill.Inventory
}

func (w *wangBattleState) DeployManualStone(now float64, cell wangDeploymentCell, cost *float64) (uint64, error) {
	w.syncInventory()
	id, err := w.Combat.Deployment.deployManual(now, cell, cost)
	if err != nil {
		return 0, err
	}
	w.Skill.Inventory = w.Combat.Deployment.Inventory
	return id, nil
}

func (w *wangBattleState) DeployExtraStone(pos Cell) (uint64, error) {
	if w.Skill.Inventory.SkillThree && w.Skill.Inventory.Ammo <= 0 {
		return 0, fmt.Errorf("wang ammo empty")
	}
	id, err := w.Combat.Deployment.Field.add(w.Owner, pos, true, w.Skill.Config.Slot)
	if err != nil {
		return 0, err
	}
	if err := w.Skill.Inventory.commitExtraPlacement(true); err != nil {
		w.Combat.Deployment.Field.remove(id)
		w.Combat.Deployment.Field.refresh(w.Owner, w.Skill.Config.Slot)
		return 0, err
	}
	w.syncInventory()
	return id, nil
}

func (w *wangBattleState) ActivateSkill(op *operator, t float64, verdict *Verdict) error {
	if err := w.Skill.activate(); err != nil {
		return err
	}
	w.syncInventory()
	if op != nil {
		op.sp = w.Skill.SP
		op.spCharges++
		op.skillActive = w.Skill.Inventory.SkillThree
		op.ammoLeft = w.Skill.Inventory.Ammo
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill", Who: op.spec.Name})
		}
	}
	return nil
}

func (w *wangBattleState) StopSkill(op *operator) {
	if w.Skill.Inventory.SkillThree {
		_ = w.Skill.stop()
		w.syncInventory()
	}
	if op != nil {
		op.sp = w.Skill.SP
		op.skillActive = false
		op.ammoLeft = 0
	}
}

// CleanupOnExit removes Wang's stones, active DOTs, active S3 state, and S2 slow
// layers attached to surviving enemies when Wang retreats or dies.
func (w *wangBattleState) CleanupOnExit() {
	w.Combat.Deployment.Field.removeOwner(w.Owner)
	w.Combat.DOTs = nil
	for e, slows := range w.Combat.Slows {
		if slows != nil {
			slows.Layers = nil
		}
		if e != nil && e.wangSlows == slows {
			e.wangSlows = nil
		}
	}
	clear(w.Combat.Slows)
	w.Skill.Inventory.endSkillThree()
	w.syncInventory()
}

func wangSimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != wangCharID || op.wangState == nil {
			continue
		}
		st := op.wangState
		if !op.alive() {
			st.CleanupOnExit()
			op.skillActive = false
			op.ammoLeft = 0
			continue
		}
		_ = st.Skill.tickSP(dt)
		if st.Skill.Config.Slot <= 2 {
			if st.Skill.SP >= st.Skill.Config.SPCost && st.Skill.Inventory.Count < st.Skill.Inventory.Maximum {
				_ = st.ActivateSkill(op, t, verdict)
			}
		} else if !st.Skill.Inventory.SkillThree && st.Skill.SP >= st.Skill.Config.SPCost && (op.skillReq || op.autoSkill) {
			_ = st.ActivateSkill(op, t, verdict)
		}
		op.skillReq = false
		op.sp = st.Skill.SP
		op.skillActive = st.Skill.Inventory.SkillThree
		op.ammoLeft = st.Skill.Inventory.Ammo
		st.syncInventory()

		useVerdict := verdict
		if useVerdict == nil {
			useVerdict = &Verdict{}
		}
		var stoneIDs []uint64
		for _, s := range st.Combat.Deployment.Field.stones {
			if s.Owner == st.Owner && s.Activated {
				stoneIDs = append(stoneIDs, s.ID)
			}
		}
		slot := st.Skill.Config.Slot
		for _, id := range stoneIDs {
			var cur *wangStone
			for i := range st.Combat.Deployment.Field.stones {
				cand := &st.Combat.Deployment.Field.stones[i]
				if cand.ID == id && cand.Owner == st.Owner {
					cur = cand
					break
				}
			}
			if cur == nil || !cur.Activated {
				continue
			}
			var trigSet map[Cell]bool
			if slot == 3 {
				cells := wangDamageCells(cur.Position, 3, cur.Axes)
				trigSet = make(map[Cell]bool, len(cells))
				for _, c := range cells {
					trigSet[c] = true
				}
			}
			var entering *enemy
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				ex, ey := e.cell()
				ec := Cell{ex, ey}
				if slot <= 2 {
					if ec == cur.Position {
						entering = e
						break
					}
				} else if trigSet[ec] {
					entering = e
					break
				}
			}
			if entering == nil {
				continue
			}
			if slot == 1 {
				_, _ = st.Combat.triggerDOT(cur.ID, entering, op.atk(), t, useVerdict)
			} else {
				areaCells := wangDamageCells(cur.Position, slot, cur.Axes)
				areaSet := make(map[Cell]bool, len(areaCells))
				for _, c := range areaCells {
					areaSet[c] = true
				}
				var targets []*enemy
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					ex, ey := e.cell()
					if areaSet[Cell{ex, ey}] {
						targets = append(targets, e)
					}
				}
				_, _ = st.Combat.triggerAOE(cur.ID, entering, targets, op.atk(), t, useVerdict)
			}
		}
		if slot == 1 && len(st.Combat.DOTs) > 0 {
			_, _ = st.Combat.tickDOTs(t, useVerdict)
		}
		for e, slows := range st.Combat.Slows {
			if e == nil || !e.alive() || e.leaked {
				if slows != nil {
					slows.Layers = nil
				}
				if e != nil && e.wangSlows == slows {
					e.wangSlows = nil
				}
				delete(st.Combat.Slows, e)
				continue
			}
			_ = slows.factor(t)
			if len(slows.Layers) == 0 {
				if e.wangSlows == slows {
					e.wangSlows = nil
				}
				delete(st.Combat.Slows, e)
			}
		}
	}
}
