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
	if w.Skill.Config.Slot == 3 && !w.Skill.Inventory.SkillThree && w.Skill.SP >= w.Skill.Config.SPCost && w.Skill.Config.Ammo > 0 {
		overflow := w.Skill.Inventory.Count + w.Skill.Config.Replenish - w.Skill.Inventory.Maximum
		if overflow > 0 && op != nil && op.spec.WangSource != nil && op.spec.WangSource.MapKnown && len(op.spec.WangSource.SkillRangeAbsCells) > 0 {
			var ops []*operator
			var enemies []*enemy
			if op.sim != nil {
				if op.sim.ops != nil {
					ops = *op.sim.ops
				}
				if op.sim.enemies != nil {
					enemies = *op.sim.enemies
				}
			}
			cands := wangS3OpeningCandidates(op.spec.WangSource, ops, enemies, &w.Combat.Deployment.Field)
			scatter := wangSelectOpeningScatter(cands, overflow)
			w.Skill.Inventory.Count = w.Skill.Inventory.Maximum
			w.Skill.Inventory.Ammo = w.Skill.Config.Ammo
			w.Skill.Inventory.SkillThree = true
			w.Skill.SP -= w.Skill.Config.SPCost
			w.Skill.Activations++
			for _, sc := range scatter {
				if _, err := w.Combat.Deployment.Field.add(w.Owner, sc, true, w.Skill.Config.Slot); err == nil && verdict != nil {
					verdict.Events = append(verdict.Events, Event{T: t, Kind: "wang_s3_overflow", Who: op.spec.Name})
				}
			}
			w.syncInventory()
			op.sp = w.Skill.SP
			op.spCharges++
			op.skillActive = w.Skill.Inventory.SkillThree
			op.ammoLeft = w.Skill.Inventory.Ammo
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill", Who: op.spec.Name})
			}
			return nil
		}
	}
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

func roleOccupiedAt(ops []*operator, pos [2]int) bool {
	for _, o := range ops {
		if o == nil || !o.alive() {
			continue
		}
		if [2]int{int(math.RoundToEven(o.cell[0])), int(math.RoundToEven(o.cell[1]))} == pos {
			return true
		}
	}
	return false
}

func hasLiveEnemyAt(enemies []*enemy, pos [2]int, groundOnly bool) bool {
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
			continue
		}
		if groundOnly && e.spec.IsFlying {
			continue
		}
		ex, ey := e.cell()
		if ex == pos[0] && ey == pos[1] {
			return true
		}
	}
	return false
}

func hasWangStoneAt(field *wangStoneField, pos Cell) bool {
	if field == nil {
		return false
	}
	for _, s := range field.stones {
		if s.Position == pos {
			return true
		}
	}
	return false
}

func countWangProjectiles(field *wangStoneField, owner string) int {
	if field == nil {
		return 0
	}
	n := 0
	for _, s := range field.stones {
		if s.Owner == owner && s.Projectile {
			n++
		}
	}
	return n
}

func dismissWangProjectileAt(ops []*operator, pos [2]int) {
	c := Cell{pos[0], pos[1]}
	for _, op := range ops {
		if op == nil || !op.alive() || op.spec.CharID != wangCharID || op.wangState == nil {
			continue
		}
		st := op.wangState
		for _, s := range st.Combat.Deployment.Field.stones {
			if s.Projectile && s.Position == c {
				st.Combat.Deployment.Field.remove(s.ID)
				st.Combat.Deployment.Field.refresh(st.Owner, st.Skill.Config.Slot)
				break
			}
		}
	}
}

func wangS3OpeningCandidates(src *WangSourceSpec, ops []*operator, enemies []*enemy, field *wangStoneField) []wangOpeningCandidate {
	if src == nil || !src.MapKnown {
		return nil
	}
	out := make([]wangOpeningCandidate, 0, len(src.SkillRangeAbsCells))
	for _, cell := range src.SkillRangeAbsCells {
		c := Cell{cell[0], cell[1]}
		if roleOccupiedAt(ops, cell) || hasWangStoneAt(field, c) {
			continue
		}
		nonDeployGround := inCells(src.NonDeployGroundCells, cell)
		deployable := inCells(src.DeployableMeleeCells, cell) || inCells(src.DeployableRangedCells, cell)
		if !nonDeployGround && !deployable {
			continue
		}
		out = append(out, wangOpeningCandidate{
			Cell:            c,
			HasEnemy:        hasLiveEnemyAt(enemies, cell, false),
			NonDeployGround: nonDeployGround,
			Deployable:      deployable,
		})
	}
	return out
}

func wangAdjacentLandingCandidates(src *WangSourceSpec, ops []*operator, enemies []*enemy, field *wangStoneField, origin Cell) []wangLandingCandidate {
	if src == nil || !src.MapKnown {
		return nil
	}
	dirs := [4]Cell{
		{origin[0], origin[1] - 1},
		{origin[0] + 1, origin[1]},
		{origin[0], origin[1] + 1},
		{origin[0] - 1, origin[1]},
	}
	out := make([]wangLandingCandidate, 0, 4)
	for _, pos := range dirs {
		xy := [2]int{pos[0], pos[1]}
		cand := wangLandingCandidate{Cell: pos}
		if roleOccupiedAt(ops, xy) || hasWangStoneAt(field, pos) {
			out = append(out, cand)
			continue
		}
		switch {
		case inCells(src.NonDeployGroundCells, xy):
			cand.Valid = true
			cand.Terrain = 0
		case inCells(src.DeployableMeleeCells, xy):
			cand.Valid = true
			cand.Terrain = 1
		case inCells(src.DeployableRangedCells, xy):
			cand.Valid = true
			cand.Terrain = 2
		default:
			cand.Valid = false
		}
		if cand.Valid {
			cand.GroundEnemy = hasLiveEnemyAt(enemies, xy, true)
		}
		out = append(out, cand)
	}
	return out
}

// DeployStoneBatch 处理来自 EntityDeploys 的望手动落子请求及天赋/技3 跟子联动落位。
func (w *wangBattleState) DeployStoneBatch(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if w == nil || owner == nil || ctx == nil {
		return false, nil
	}
	who := "棋子"
	if req.TokenKey != "" {
		who = req.TokenKey
	}
	if req.TokenKey != "" && req.TokenKey != wangTokenID {
		ctx.RecordRejection(who, fmt.Sprintf("望仅支持部署 %s，不支持 %s", wangTokenID, req.TokenKey))
		return true, nil
	}
	if !ctx.CanOccupySlots(0) {
		ctx.RecordRejection(who, "部署位校验未通过")
		return true, nil
	}
	src := owner.spec.WangSource
	var ops []*operator
	if ctx.Ops != nil {
		ops = *ctx.Ops
	}
	var enemies []*enemy
	if ctx.Enemies != nil {
		enemies = *ctx.Enemies
	}
	cell := wangDeploymentCell{
		Position:           Cell{req.Position[0], req.Position[1]},
		MapKnown:           src != nil && src.MapKnown,
		Deployable:         src != nil && inCells(src.DeployableMeleeCells, req.Position),
		OccupancyKnown:     ctx.Ops != nil && ctx.Enemies != nil,
		GroundEnemy:        hasLiveEnemyAt(enemies, req.Position, true),
		RoleOccupied:       roleOccupiedAt(ops, req.Position),
		InOwnerActiveRange: inCells(owner.targetRange(), req.Position),
	}
	if !cell.MapKnown || !cell.OccupancyKnown {
		ctx.RecordRejection(who, "望棋子落位缺少地图或占格信息")
		return true, nil
	}
	if !cell.Deployable || cell.RoleOccupied {
		ctx.RecordRejection(who, "目标格不可部署棋子或已被干员占用")
		return true, nil
	}
	if cell.GroundEnemy && !(w.Skill.Inventory.SkillThree && cell.InOwnerActiveRange) {
		ctx.RecordRejection(who, "当前禁止将棋子部署至地面敌人所在格")
		return true, nil
	}
	if ctx.T < w.Combat.Deployment.NextDeploy {
		ctx.RecordRejection(who, fmt.Sprintf("棋子部署冷却中（%.2fs）", w.Combat.Deployment.NextDeploy))
		return true, nil
	}
	if w.Skill.Inventory.Count <= 0 {
		ctx.RecordRejection(who, "棋子库存不足")
		return true, nil
	}
	if w.Skill.Inventory.SkillThree && w.Skill.Inventory.Ammo <= 0 {
		ctx.RecordRejection(who, "技3弹药耗尽")
		return true, nil
	}
	needCost := int(math.Round(w.Skill.Config.DeployCost))
	if ctx.AvailableCost() < w.Skill.Config.DeployCost {
		ctx.RecordCostDenied(who, needCost)
		return true, nil
	}
	deployed := 0
	for _, s := range w.Combat.Deployment.Field.stones {
		if s.Owner == w.Owner && !s.Projectile {
			deployed++
		}
	}
	if deployed >= w.Skill.Config.DeployMaximum {
		ctx.RecordRejection(who, fmt.Sprintf("场上手动棋子已达同时上限（%d）", w.Skill.Config.DeployMaximum))
		return true, nil
	}
	for _, s := range w.Combat.Deployment.Field.stones {
		if s.Position == cell.Position && !s.Projectile {
			ctx.RecordRejection(who, "目标格已有棋子")
			return true, nil
		}
	}

	// Copy field & inventory so any refusal leaves battle state untouched.
	field := w.Combat.Deployment.Field
	field.stones = append([]wangStone(nil), field.stones...)
	for _, s := range field.stones {
		if s.Position == cell.Position && s.Projectile {
			field.remove(s.ID)
			break
		}
	}
	if _, err := field.add(w.Owner, cell.Position, false, w.Skill.Config.Slot); err != nil {
		ctx.RecordRejection(who, err.Error())
		return true, nil
	}

	inv := w.Skill.Inventory
	wantExtras := 0
	if src.Elite >= 1 && w.Skill.Config.ExtraMaximum > 0 {
		wantExtras = 1
	}
	if inv.SkillThree {
		wantExtras = 4
	}
	room := w.Skill.Config.ExtraMaximum - countWangProjectiles(&field, w.Owner)
	if room < 0 {
		room = 0
	}
	if wantExtras > room {
		wantExtras = room
	}
	if inv.SkillThree && wantExtras > inv.Ammo {
		wantExtras = inv.Ammo
	}

	extrasSpawned := 0
	for i := 0; i < wantExtras; i++ {
		cands := wangAdjacentLandingCandidates(src, ops, enemies, &field, cell.Position)
		pos, ok := wangChooseExtraLanding(cell.Position, cands)
		if !ok {
			break
		}
		if _, err := field.add(w.Owner, pos, true, w.Skill.Config.Slot); err != nil {
			break
		}
		extrasSpawned++
	}

	if err := inv.commitPlacementBatch(true, extrasSpawned); err != nil {
		ctx.RecordRejection(who, err.Error())
		return true, nil
	}
	if ctx.Cost != nil && w.Skill.Config.DeployCost > 0 {
		*ctx.Cost = math.Max(0, *ctx.Cost-w.Skill.Config.DeployCost)
	}
	w.Combat.Deployment.Field = field
	w.Combat.Deployment.NextDeploy = ctx.T + w.Skill.Config.DeployCooldown
	w.Skill.Inventory = inv
	w.syncInventory()
	owner.skillActive = inv.SkillThree
	owner.ammoLeft = inv.Ammo
	owner.sp = w.Skill.SP
	ctx.RecordEvent("entity_deploy", who)
	trace("WANG-ENTITY-DEPLOY t=%.4f owner=%s cell=%d,%d extras=%d count=%d ammo=%d s3=%t",
		ctx.T, owner.spec.Name, req.Position[0], req.Position[1], extrasSpawned, inv.Count, inv.Ammo, inv.SkillThree)
	return true, nil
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
				if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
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
					if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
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
