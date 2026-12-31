package main

import (
	"fmt"
	"math"
	"sort"
)

// --- Wang Combat ---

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

// --- Wang Deployment ---

// Explicit deployment transaction. Map and effective ground-enemy occupancy are
// supplied by the runtime; absent evidence is not treated as an empty cell.
type wangDeploymentState struct {
	Owner      string
	Config     wangRuntimeConfig
	Inventory  wangInventory
	Field      wangStoneField
	NextDeploy float64
}
type wangDeploymentCell struct {
	Position           Cell
	MapKnown           bool
	Deployable         bool
	OccupancyKnown     bool
	GroundEnemy        bool
	RoleOccupied       bool
	InOwnerActiveRange bool
}

func (w *wangDeploymentState) deployManual(now float64, cell wangDeploymentCell, cost *float64) (uint64, error) {
	if w.Owner == "" || cost == nil || math.IsNaN(now) || math.IsInf(now, 0) || now < 0 {
		return 0, fmt.Errorf("invalid wang deployment identity/time/cost")
	}
	if !cell.MapKnown || !cell.OccupancyKnown {
		return 0, fmt.Errorf("wang map or occupancy source missing")
	}
	if !cell.Deployable || cell.RoleOccupied {
		return 0, fmt.Errorf("wang manual landing not deployable")
	}
	if cell.GroundEnemy && !(w.Inventory.SkillThree && cell.InOwnerActiveRange) {
		return 0, fmt.Errorf("wang trap placement forbids occupied enemy tile")
	}
	if now < w.NextDeploy {
		return 0, fmt.Errorf("wang token deployment cooldown")
	}
	if w.Inventory.Count <= 0 {
		return 0, fmt.Errorf("wang inventory empty")
	}
	if w.Inventory.SkillThree && w.Inventory.Ammo <= 0 {
		return 0, fmt.Errorf("wang ammo empty")
	}
	if math.IsNaN(*cost) || math.IsInf(*cost, 0) || *cost < w.Config.DeployCost {
		return 0, fmt.Errorf("wang insufficient deployment cost")
	}
	deployed := 0
	for _, s := range w.Field.stones {
		if s.Owner == w.Owner && !s.Projectile {
			deployed++
		}
	}
	if deployed >= w.Config.DeployMaximum {
		return 0, fmt.Errorf("wang token deployment maximum")
	}
	// If replacing an existing projectile stone, remove it first.
	for _, s := range w.Field.stones {
		if s.Position == cell.Position {
			if s.Projectile {
				w.Field.remove(s.ID)
				break
			}
			return 0, fmt.Errorf("cell already occupied by deployed token")
		}
	}
	id, err := w.Field.add(w.Owner, cell.Position, false, w.Config.Slot)
	if err != nil {
		return 0, err
	}
	// All refusals occur before the transaction; only success changes resources.
	if err := w.Inventory.commitManualPlacement(true); err != nil {
		w.Field.remove(id)
		w.Field.refresh(w.Owner, w.Config.Slot)
		return 0, err
	}
	*cost -= w.Config.DeployCost
	w.NextDeploy = now + w.Config.DeployCooldown
	return id, nil
}

// --- Wang DoT ---

// Each S1 application owns a snapshotted amount and independent schedule.
// FIRST TICK IS PROVISIONAL: Doctor requested immediate on 2026-10-08 pending
// measurement. This flag is evidence metadata, not a claim of verified timing.
type wangDOT struct {
	TargetID           int
	Start              float64
	Duration           float64
	Damage             float64
	NextTick           int
	ImmediateFirstTick bool
}

func newWangDOT(target int, start, duration, damage float64) (wangDOT, error) {
	if duration <= 0 || damage < 0 {
		return wangDOT{}, fmt.Errorf("invalid wang DOT payload")
	}
	return wangDOT{TargetID: target, Start: start, Duration: duration, Damage: damage, ImmediateFirstTick: true}, nil
}

// Consume integer-second events, not DPS*dt. Catch-up emits every elapsed event
// exactly once. End is exclusive: 6.5 seconds with an immediate first tick has
// ticks at 0,1,2,3,4,5,6; no invented half tick at expiration.
func (d *wangDOT) due(now float64) []float64 {
	var ticks []float64
	for {
		offset := float64(d.NextTick)
		if !d.ImmediateFirstTick {
			offset++
		}
		if offset >= d.Duration || d.Start+offset > now {
			break
		}
		ticks = append(ticks, d.Start+offset)
		d.NextTick++
	}
	return ticks
}

// --- Wang DoT Consumer ---

type wangTargetDOT struct {
	Target   *enemy
	Schedule wangDOT
}

// Target is explicit: unresolved same-cell target ties are not guessed here.
// Snapshot resolved damage at application, then tick source-less through the
// actual sink. The first tick remains Doctor-authorized provisional timing.
func (w *wangCombatState) triggerDOT(stoneID uint64, target *enemy, atk, now float64, verdict *Verdict) ([]wangHitWitness, error) {
	cfg := w.Deployment.Config
	if cfg.Slot != 1 || target == nil || !target.alive() || target.leaked || verdict == nil {
		return nil, fmt.Errorf("invalid wang S1 trigger")
	}
	if math.IsNaN(now) || math.IsInf(now, 0) || now < 0 {
		return nil, fmt.Errorf("invalid wang S1 time")
	}
	field := w.Deployment.Field
	field.stones = append([]wangStone(nil), field.stones...)
	x, y := target.cell()
	event, err := field.trigger(stoneID, Cell{x, y}, 1)
	if err != nil {
		return nil, err
	}
	amounts, err := wangPrepareMagicHits([]*enemy{target}, atk, cfg, event.Stacks)
	if err != nil {
		return nil, err
	}
	schedule, err := newWangDOT(target.index, now, cfg.EffectDuration, amounts[0])
	if err != nil {
		return nil, err
	}
	w.Deployment.Field = field
	w.DOTs = append(w.DOTs, wangTargetDOT{Target: target, Schedule: schedule})
	target.sluggishTimer = math.Max(target.sluggishTimer, cfg.EffectDuration)
	return w.tickDOTs(now, verdict)
}
func (w *wangCombatState) tickDOTs(now float64, verdict *Verdict) ([]wangHitWitness, error) {
	if verdict == nil || math.IsNaN(now) || math.IsInf(now, 0) || now < 0 {
		return nil, fmt.Errorf("invalid wang DOT frame")
	}
	var hits []wangHitWitness
	keep := w.DOTs[:0]
	for _, effect := range w.DOTs {
		if effect.Target == nil || !effect.Target.alive() || effect.Target.leaked {
			continue
		}
		for _, at := range effect.Schedule.due(now) {
			if !effect.Target.alive() || effect.Target.leaked {
				break
			}
			hit, err := wangApplyMagicHit(effect.Target, nil, effect.Schedule.Damage, at, verdict)
			if err != nil {
				return hits, err
			}
			hits = append(hits, hit)
		}
		if now < effect.Schedule.Start+effect.Schedule.Duration && effect.Target.alive() && !effect.Target.leaked {
			keep = append(keep, effect)
		}
	}
	w.DOTs = keep
	return hits, nil
}

// --- Wang Effects ---

type wangSlowLayer struct {
	Until  float64
	Factor float64
}
type wangSlowEffects struct{ Layers []wangSlowLayer }

func (s *wangSlowEffects) add(now, duration, factor float64) error {
	if math.IsNaN(now) || math.IsInf(now, 0) || now < 0 || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
		return fmt.Errorf("invalid wang slow event")
	}
	s.Layers = append(s.Layers, wangSlowLayer{Until: now + duration, Factor: factor})
	return nil
}
func (s *wangSlowEffects) factor(now float64) float64 {
	product := 1.
	keep := s.Layers[:0]
	for _, l := range s.Layers {
		if now < l.Until {
			product *= l.Factor
			keep = append(keep, l)
		}
	}
	s.Layers = keep
	return product
}

// Apply the 0.1 speed floor only while an actual Wang slow is effective. Calling
// this on an unaffected enemy preserves its speed, including intentional zero.
func (s *wangSlowEffects) speed(base, now float64) float64 {
	factor := s.factor(now)
	if len(s.Layers) == 0 {
		return base
	}
	return math.Max(.1, base*factor)
}

// Damage source calculation, with transient FIXED penetration. Existing generic
// damage's expectation-value dodge is explicitly not used for uncertain events.
func wangResolveMagicDamage(ownerATK, tokenScale float64, stacks int, perDamage, perPen, enemyRES, dodge float64) (float64, error) {
	for _, v := range []float64{ownerATK, tokenScale, perDamage, perPen, enemyRES, dodge} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("nonfinite wang damage source")
		}
	}
	if ownerATK < 0 || tokenScale <= 0 || stacks < 1 || stacks > 3 || perDamage < 0 || perPen < 0 || dodge < 0 || dodge > 1 {
		return 0, fmt.Errorf("invalid wang damage source")
	}
	if dodge > 0 && dodge < 1 {
		return 0, fmt.Errorf("wang magic dodge requires exact event consumer")
	}
	scale, pen := wangTalentModifiers(stacks, perDamage, perPen)
	return resolveDamage(ownerATK, "MAGIC", tokenScale*scale, 0, enemyRES-pen, dodge), nil
}

// --- Wang Entities ---

// Run-local stone collection. No guessed frame timing or target eligibility is
// embedded here; simulation must provide qualified enemies and event ordering.
type wangStone struct {
	ID         uint64
	Owner      string
	Position   Cell
	Projectile bool // extra stone; not a deployed character/token unit
	Axes       wangAxes
	Activated  bool
}
type wangStoneField struct {
	stones []wangStone
	nextID uint64
}

func (f *wangStoneField) add(owner string, pos Cell, projectile bool, slot int) (uint64, error) {
	if owner == "" {
		return 0, fmt.Errorf("wang stone requires owner deployment identity")
	}
	for _, s := range f.stones {
		if s.Position == pos {
			return 0, fmt.Errorf("wang stone position occupied; overlap rule unverified")
		}
	}
	f.nextID++
	f.stones = append(f.stones, wangStone{ID: f.nextID, Owner: owner, Position: pos, Projectile: projectile})
	f.refresh(owner, slot)
	return f.nextID, nil
}
func (f *wangStoneField) refresh(owner string, slot int) {
	var peers []Cell
	for _, s := range f.stones {
		if s.Owner == owner {
			peers = append(peers, s.Position)
		}
	}
	for i := range f.stones {
		s := &f.stones[i]
		if s.Owner != owner {
			continue
		}
		previous := wangAxes(0)
		if slot == 2 {
			previous = s.Axes
		}
		s.Axes = wangActivateAxes(s.Position, peers, previous)
		s.Activated = s.Axes != 0
	}
}
func (f *wangStoneField) remove(id uint64) bool {
	for i, s := range f.stones {
		if s.ID == id {
			f.stones = append(f.stones[:i], f.stones[i+1:]...)
			return true
		}
	}
	return false
}
func (f *wangStoneField) removeOwner(owner string) {
	keep := f.stones[:0]
	for _, s := range f.stones {
		if s.Owner != owner {
			keep = append(keep, s)
		}
	}
	f.stones = keep
}

type wangTrigger struct {
	Stone       wangStone
	Stacks      int
	DamageCells []Cell
}

// The caller explicitly chooses ONE stone and target per event. It must not
// silently resolve simultaneous candidate ties via slice order.
func (f *wangStoneField) trigger(id uint64, enemyCell Cell, slot int) (wangTrigger, error) {
	for _, s := range f.stones {
		if s.ID != id {
			continue
		}
		if !s.Activated {
			return wangTrigger{}, fmt.Errorf("wang stone not activated")
		}
		eligible := s.Position == enemyCell
		cells := wangDamageCells(s.Position, slot, s.Axes)
		if slot == 3 {
			eligible = false
			for _, c := range cells {
				if c == enemyCell {
					eligible = true
					break
				}
			}
		}
		if !eligible {
			return wangTrigger{}, fmt.Errorf("enemy outside wang trigger geometry")
		}
		var peers []Cell
		for _, p := range f.stones {
			if p.Owner == s.Owner {
				peers = append(peers, p.Position)
			}
		}
		result := wangTrigger{Stone: s, Stacks: wangTalentStacks(s.Position, peers), DamageCells: cells}
		f.remove(id) // sample talent BEFORE removal; subsequent event samples remaining field
		f.refresh(s.Owner, slot)
		return result, nil
	}
	return wangTrigger{}, fmt.Errorf("unknown or already consumed wang stone %d", id)
}

// --- Wang Geometry ---

// Wang geometry is independent of operator targeting. Rules confirmed by the
// Doctor on 2026-10-08: orthogonal adjacent connections only; S2 +/-3 along
// activated axes; S3 Manhattan radius 2. Geometry alone is not a battle consumer.

type wangAxes uint8

const (
	wangHorizontal wangAxes = 1 << iota
	wangVertical
)

func wangAdjacentAxes(a, b Cell) wangAxes {
	dx, dy := a[0]-b[0], a[1]-b[1]
	if dy == 0 && (dx == 1 || dx == -1) {
		return wangHorizontal
	}
	if dx == 0 && (dy == 1 || dy == -1) {
		return wangVertical
	}
	return 0
}

// Axis activation persists for S2 even after its connecting counterpart is
// removed (PRTS Wang skill notes). The caller owns lifetime/reset semantics.
func wangActivateAxes(origin Cell, peers []Cell, previous wangAxes) wangAxes {
	axes := previous
	for _, c := range peers {
		axes |= wangAdjacentAxes(origin, c)
	}
	return axes
}

func wangDamageCells(origin Cell, slot int, axes wangAxes) []Cell {
	switch slot {
	case 1:
		return []Cell{origin}
	case 2:
		cells := []Cell{origin}
		for d := -3; d <= 3; d++ {
			if d == 0 {
				continue
			}
			if axes&wangHorizontal != 0 {
				cells = append(cells, Cell{origin[0] + d, origin[1]})
			}
			if axes&wangVertical != 0 {
				cells = append(cells, Cell{origin[0], origin[1] + d})
			}
		}
		return cells
	case 3:
		var cells []Cell
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				ax, ay := dx, dy
				if ax < 0 {
					ax = -ax
				}
				if ay < 0 {
					ay = -ay
				}
				if ax+ay <= 2 {
					cells = append(cells, Cell{origin[0] + dx, origin[1] + dy})
				}
			}
		}
		return cells
	}
	return nil
}

// Count only contiguous straight lines; never flood-fill an L-shaped component.
// The origin is included once per line. Both lengths are returned because the
// cross-axis talent combination still requires an explicit rule, not a guess.
func wangStraightLineCounts(origin Cell, peers []Cell) (horizontal, vertical int) {
	occupied := make(map[Cell]bool, len(peers)+1)
	occupied[origin] = true
	for _, c := range peers {
		occupied[c] = true
	}
	horizontal, vertical = 1, 1
	for _, sign := range []int{-1, 1} {
		for d := 1; occupied[Cell{origin[0] + sign*d, origin[1]}]; d++ {
			horizontal++
		}
		for d := 1; occupied[Cell{origin[0], origin[1] + sign*d}]; d++ {
			vertical++
		}
	}
	return
}

// Extra stones are projectiles, not trap entities. This selects the first valid
// adjacent landing cell, with enemy presence, terrain class, then U/R/D/L ties.
// Missing map or enemy qualification data must be refused by the caller.
type wangLandingCandidate struct {
	Cell        Cell
	Valid       bool
	GroundEnemy bool
	Terrain     int
}

func wangChooseExtraLanding(origin Cell, candidates []wangLandingCandidate) (Cell, bool) {
	directions := []Cell{{origin[0], origin[1] - 1}, {origin[0] + 1, origin[1]}, {origin[0], origin[1] + 1}, {origin[0] - 1, origin[1]}}
	bestRank := 100
	var best Cell
	found := false
	for _, pos := range directions {
		for _, c := range candidates {
			if !c.Valid || c.Cell != pos || c.Terrain < 0 || c.Terrain > 2 {
				continue
			}
			rank := c.Terrain
			if !c.GroundEnemy {
				rank += 3
			}
			if rank < bestRank {
				bestRank, best, found = rank, pos, true
			}
		}
	}
	return best, found
}

// --- Wang Hits ---

// Explicit-target bridge to the real enemy damage sink. Candidate selection and
// event ordering remain the simulator's responsibility; callers may not infer
// target qualification from enemy-count visibility.
type wangHitWitness struct {
	EnemyIndex       int
	Requested, Dealt float64
	Rejected         bool
}

func wangApplyMagicHit(target *enemy, source *operator, amount float64, now float64, verdict *Verdict) (wangHitWitness, error) {
	if target == nil || verdict == nil {
		return wangHitWitness{}, fmt.Errorf("wang damage sink missing")
	}
	witness := wangHitWitness{EnemyIndex: target.index, Requested: amount}
	if !target.alive() || target.leaked {
		witness.Rejected = true
		return witness, fmt.Errorf("wang damage target dead or leaked")
	}
	if amount < 0 {
		return witness, fmt.Errorf("negative wang damage")
	}
	wasAlive := target.alive()
	witness.Dealt = target.takeTyped(amount, "MAGIC", source, false)
	verdict.DamageDealt += witness.Dealt
	if wasAlive && !target.alive() && !target.pendingReborn() {
		target.deathTime = now
		verdict.Events = append(verdict.Events, Event{T: now, Kind: "kill", Who: target.spec.Name})
	}
	return witness, nil
}

// Every simultaneous target is preflighted before any hit. Pending unresolved
// dodge events cannot create a partially applied AOE or consume its stone.
func wangPrepareMagicHits(targets []*enemy, ownerATK float64, cfg wangRuntimeConfig, stacks int) ([]float64, error) {
	amounts := make([]float64, len(targets))
	seen := map[*enemy]bool{}
	for i, e := range targets {
		if e == nil || !e.alive() || e.leaked {
			return nil, fmt.Errorf("wang target not live")
		}
		if seen[e] {
			return nil, fmt.Errorf("wang same enemy supplied twice; cross center must hit once")
		}
		seen[e] = true
		amount, err := wangResolveMagicDamage(ownerATK, cfg.DamageScale, stacks, cfg.PerDamage, cfg.PerResistPenetration, e.res(), e.dodgeVs("MAGIC"))
		if err != nil {
			return nil, err
		}
		amounts[i] = amount
	}
	return amounts, nil
}

// --- Wang Inventory ---

// Transaction helper, separate from SP/runtime frame ordering. Caller must
// validate the map and entity limits before committing placement.
type wangInventory struct {
	Count      int
	Maximum    int
	Ammo       int
	SkillThree bool
}

func (w *wangInventory) replenish(n int) error {
	if n < 0 || w.Maximum < 0 || w.Count < 0 || w.Count > w.Maximum {
		return fmt.Errorf("invalid wang inventory")
	}
	w.Count += n
	if w.Count > w.Maximum {
		w.Count = w.Maximum
	}
	return nil
}
func (w *wangInventory) endSkillThree() {
	if !w.SkillThree {
		return
	}
	w.Count += w.Ammo
	if w.Count > w.Maximum {
		w.Count = w.Maximum
	}
	w.Ammo = 0
	w.SkillThree = false
}
func (w *wangInventory) commitManualPlacement(success bool) error {
	if !success {
		return nil
	}
	if w.Count <= 0 {
		return fmt.Errorf("wang inventory empty")
	}
	if w.SkillThree && w.Ammo <= 0 {
		return fmt.Errorf("wang ammo empty")
	}
	w.Count--
	if w.SkillThree {
		// Manual stone consumes inventory only (Doctor corrected 2026-10-09).
		if w.Count == 0 || w.Ammo == 0 {
			w.endSkillThree()
		}
	}
	return nil
}

// Skill-three extras: only actual successful generation consumes ammunition.
// The base talent projectile alone is not S3 ammo consumption outside S3.
func (w *wangInventory) commitExtraPlacement(success bool) error {
	if !success {
		return nil
	}
	if !w.SkillThree {
		return nil
	}
	if w.Ammo <= 0 {
		return fmt.Errorf("wang ammo empty")
	}
	w.Ammo--
	if w.Ammo == 0 {
		w.endSkillThree()
	}
	return nil
}

// --- Wang S3 Opening ---

// Opening deployment candidate for S3:
// Prioritizes: Enemy-occupied > Non-deployable ground > Non-deployable highland > Deployable
type wangOpeningCandidate struct {
	Cell              Cell
	HasEnemy          bool
	NonDeployGround   bool
	NonDeployHighland bool
	Deployable        bool
}

func (c wangOpeningCandidate) Priority() int {
	if c.HasEnemy {
		return 0
	}
	if c.NonDeployGround {
		return 1
	}
	if c.NonDeployHighland {
		return 2
	}
	if c.Deployable {
		return 3
	}
	return 4
}

// Select S3 opening scatter cells. Discards any stones that cannot be placed.
func wangSelectOpeningScatter(candidates []wangOpeningCandidate, count int) []Cell {
	valid := make([]wangOpeningCandidate, 0, len(candidates))
	for _, c := range candidates {
		if c.Priority() <= 3 {
			valid = append(valid, c)
		}
	}
	sort.SliceStable(valid, func(i, j int) bool {
		pi, pj := valid[i].Priority(), valid[j].Priority()
		if pi != pj {
			return pi < pj
		}
		// Tie-breaking by coordinate order
		if valid[i].Cell[1] != valid[j].Cell[1] {
			return valid[i].Cell[1] < valid[j].Cell[1]
		}
		return valid[i].Cell[0] < valid[j].Cell[0]
	})

	if len(valid) > count {
		valid = valid[:count]
	}
	res := make([]Cell, len(valid))
	for i, v := range valid {
		res[i] = v.Cell
	}
	return res
}

// --- Wang Skill Runtime ---

// Wang skill runtime is separate from ordinary attack profiles. Opening overflow
// placement still requires a supplied, validated transaction; it is not guessed.
type wangSkillRuntime struct {
	Config      wangRuntimeConfig
	Inventory   wangInventory
	SP          float64
	Activations int
}

func newWangSkillRuntime(cfg wangRuntimeConfig) (*wangSkillRuntime, error) {
	if cfg.Slot < 1 || cfg.Slot > 3 || cfg.SPCost <= 0 || cfg.SPIncrement <= 0 || cfg.InitialInventory < 0 || cfg.InventoryMaximum < cfg.InitialInventory {
		return nil, fmt.Errorf("invalid wang skill parameters")
	}
	return &wangSkillRuntime{Config: cfg, Inventory: wangInventory{Count: cfg.InitialInventory, Maximum: cfg.InventoryMaximum}, SP: cfg.InitialSP}, nil
}
func (w *wangSkillRuntime) tickSP(dt float64) error {
	if math.IsNaN(dt) || math.IsInf(dt, 0) || dt < 0 {
		return fmt.Errorf("invalid wang skill dt")
	}
	if w.Inventory.SkillThree {
		return nil
	}
	// Confirmed S1/S2 full-stock SP lock; do not extrapolate it to S3.
	if w.Config.Slot <= 2 && w.Inventory.Count >= w.Inventory.Maximum {
		return nil
	}
	w.SP = math.Min(w.Config.SPCost, w.SP+w.Config.SPIncrement*dt)
	return nil
}
func (w *wangSkillRuntime) activate() error {
	if w.Inventory.SkillThree {
		return fmt.Errorf("wang skill already active")
	}
	if w.SP < w.Config.SPCost {
		return fmt.Errorf("wang skill insufficient SP")
	}
	if w.Config.Slot <= 2 {
		if w.Inventory.Count >= w.Inventory.Maximum {
			return fmt.Errorf("wang inventory full; skill blocked")
		}
		if err := w.Inventory.replenish(w.Config.Replenish); err != nil {
			return err
		}
	} else {
		if w.Config.Ammo <= 0 {
			return fmt.Errorf("wang S3 ammo missing")
		}
		if w.Inventory.Count+w.Config.Replenish > w.Inventory.Maximum {
			return fmt.Errorf("wang S3 opening overflow placement unresolved")
		}
		w.Inventory.Count += w.Config.Replenish
		w.Inventory.Ammo = w.Config.Ammo
		w.Inventory.SkillThree = true
	}
	w.SP -= w.Config.SPCost
	w.Activations++
	return nil
}
func (w *wangSkillRuntime) stop() error {
	if w.Config.Slot != 3 || !w.Inventory.SkillThree {
		return fmt.Errorf("wang manual stop requires active S3")
	}
	w.Inventory.endSkillThree()
	return nil
}
func (w *wangSkillRuntime) canOrdinaryAttack() bool { return !w.Inventory.SkillThree }

// Boundary transaction for a whole successful manual+extra action. Unknown last
// inventory ordering refuses before any resource change, rather than returning
// ammo early and then spawning free extras outside S3.
func (w *wangInventory) commitPlacementBatch(manual bool, extras int) error {
	if extras < 0 || extras > 4 {
		return fmt.Errorf("invalid wang extra generation count")
	}
	if !w.SkillThree {
		if extras > 1 {
			return fmt.Errorf("extra skill stones require active S3")
		}
		if manual {
			return w.commitManualPlacement(true)
		}
		return nil
	}
	// In active S3, every generated extra stone (1 base talent + up to 3 skill extras)
	// consumes 1 ammo each (Ruling 16: 4 extras = 4 ammo; manual stone consumes inventory only).
	total := extras
	if manual && w.Count <= 0 {
		return fmt.Errorf("wang inventory empty")
	}
	if manual && w.Ammo <= 0 {
		return fmt.Errorf("wang ammo empty")
	}
	if total > w.Ammo {
		return fmt.Errorf("wang batch exceeds ammo; partial generation order unresolved")
	}
	if manual && w.Count == 1 && extras > 0 {
		return fmt.Errorf("wang final inventory batch end ordering unresolved")
	}
	if manual {
		w.Count--
	}
	w.Ammo -= total
	if w.Ammo == 0 || w.Count == 0 {
		w.endSkillThree()
	}
	return nil
}
