package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	"rios-sim/num"
)

// displacement.go：M-X2 通用位移物理引擎与干员自身位移原语。
//
// ## 物理口径与来源
//
// 参考 PRTS《明日方舟》位移机制（推开／拉近／诱导）与重量-力度差阶梯：
//   - 有效力度 eff = forceLevel - weight（重量取 EnemyStats.Weight / massLevel，缺失默认 0）。
//   - eff <= -2：不产生任何位移，不打断阻挡。
//   - -2 < eff < 0（含 eff == -1）：极微弱晃动；不脱离阻挡（若已被阻挡则不动；未阻挡时给极短初速 v0=1.0 格/s）。
//   - eff >= 0：产生失衡位移，立即解除阻挡并在位移期间不可被阻挡；
//     采用匀减速摩擦模型（标准地面摩擦减速度 friction = 10.0 格/s²），初速度 v0 = 4.0 + 1.5*eff 格/s：
//       * eff=0 (力=重): v0=4.0 -> 位移 ~0.80 格, 历时 0.40s
//       * eff=1 (力-重=1): v0=5.5 -> 位移 ~1.51 格, 历时 0.55s
//       * eff=2 (力-重=2): v0=7.0 -> 位移 ~2.45 格, 历时 0.70s
//       * eff=3 (力-重=3): v0=8.5 -> 位移 ~3.61 格, 历时 0.85s
//     保证完全确定性、解析可验证与离散帧积分稳定性。

const (
	dispDefaultFriction = 10.0 // 格/秒²
	dispMinAttractSpeed = 1.0  // 默认诱导牵引速度（格/秒）
	dispSubStepMax      = 0.25 // 碰撞与坑洞检测子步长上限（格）
	dispWallMargin      = 0.49 // 不可通行格边界截停边距
	dispSnapTol         = 1e-3 // 重接路线免平滑直连阈值
)

type displacementState struct {
	// 推拉失衡位移状态
	unbalanced  bool
	breaksBlock bool
	vel         [2]float64
	friction    float64
	pullTarget  *[2]float64
	dispSource  *operator

	// 持续诱导牵引状态（如圣聆初雪 S3）
	attractActive bool
	attractTarget [2]float64
	attractSpeed  float64
	attractTimer  float64
	attractSource *operator

	// 横向位移结束后的平滑重接路线目标
	hasReconnect    bool
	reconnectTarget [2]float64
}

type dispEnv struct {
	walkable    map[[2]int]bool
	holes       map[[2]int]bool
	hasWalkable bool
	hasHoles    bool
}

func buildDispEnv(ctx *simCtx) *dispEnv {
	if ctx == nil || ctx.spec == nil {
		return nil
	}
	if ctx.dispGrid != nil {
		return ctx.dispGrid
	}
	env := &dispEnv{
		walkable: make(map[[2]int]bool),
		holes:    make(map[[2]int]bool),
	}
	for _, c := range ctx.spec.HoleCells {
		env.holes[c] = true
	}
	env.hasHoles = len(env.holes) > 0

	addWalkable := func(cells [][2]int) {
		for _, c := range cells {
			env.walkable[c] = true
		}
	}
	if len(ctx.spec.WalkableCells) > 0 {
		addWalkable(ctx.spec.WalkableCells)
	} else {
		for _, op := range ctx.spec.Operators {
			if op.Sbell2Source != nil && len(op.Sbell2Source.WalkableCells) > 0 {
				addWalkable(op.Sbell2Source.WalkableCells)
				break
			}
			if op.Chen3Source != nil && len(op.Chen3Source.WalkableCells) > 0 {
				addWalkable(op.Chen3Source.WalkableCells)
				break
			}
			if op.UlpiaSource != nil && len(op.UlpiaSource.WalkableCells) > 0 {
				addWalkable(op.UlpiaSource.WalkableCells)
				break
			}
		}
	}
	env.hasWalkable = len(env.walkable) > 0
	ctx.dispGrid = env
	return env
}

type hydratedEnemyMeta struct {
	hasWeight bool
	weight    float64
	imm       map[string]bool
}

var hydratedEnemyMetaCache sync.Map // key: string(concatenated RawSources) -> *hydratedEnemyMeta

// hydrateEnemyWeightAndImmunities 在生产规格仅透传 RawSources、未显式携带 Weight/Immunities 时，
// 按 enemy.go 同源逐层合并口径补全重量（massLevel）与位移免疫字段。
func hydrateEnemyWeightAndImmunities(spec *SpawnSpec) {
	if spec == nil || len(spec.RawSources) == 0 {
		return
	}
	needWeight := spec.Weight == 0
	needImm := spec.Immunities == nil
	if !needWeight && !needImm {
		return
	}
	var kb strings.Builder
	totalLen := len(spec.RawSources)
	for _, layer := range spec.RawSources {
		totalLen += len(layer.Raw)
	}
	kb.Grow(totalLen)
	for _, layer := range spec.RawSources {
		kb.Write(layer.Raw)
		kb.WriteByte(0)
	}
	cacheKey := kb.String()

	var meta *hydratedEnemyMeta
	if cached, ok := hydratedEnemyMetaCache.Load(cacheKey); ok {
		meta = cached.(*hydratedEnemyMeta)
	} else {
		mergedWeight := (*float64)(nil)
		mergedImm := map[string]bool{}
		immKeys := append(append([]string{}, immuneFields...), "shiftImmune", "unbalanced", "unbalancedImmune")
		for _, layer := range spec.RawSources {
			if len(layer.Raw) == 0 {
				continue
			}
			var ed map[string]json.RawMessage
			if err := json.Unmarshal(layer.Raw, &ed); err != nil {
				continue
			}
			var attrs map[string]json.RawMessage
			if a, ok := ed["attributes"]; ok && len(a) > 0 {
				_ = json.Unmarshal(a, &attrs)
			}
			if len(attrs) == 0 {
				continue
			}
			if v, ok := unwrapCell(attrs["massLevel"]); ok {
				if f := asFloat(v); f != nil {
					mergedWeight = f
				}
			}
			for _, k := range immKeys {
				if v, ok := unwrapCell(attrs[k]); ok {
					if b, ok := asBool(v); ok {
						mergedImm[k] = b
					}
				}
			}
		}
		meta = &hydratedEnemyMeta{}
		if mergedWeight != nil {
			meta.hasWeight = true
			meta.weight = *mergedWeight
		}
		if len(mergedImm) > 0 {
			meta.imm = mergedImm
		}
		hydratedEnemyMetaCache.Store(cacheKey, meta)
	}
	if needWeight && meta.hasWeight {
		spec.Weight = meta.weight
	}
	if needImm && len(meta.imm) > 0 {
		copied := make(map[string]bool, len(meta.imm))
		for k, v := range meta.imm {
			copied[k] = v
		}
		spec.Immunities = copied
	}
}

func (e *enemy) ensureDisp() *displacementState {
	if e.disp == nil {
		e.disp = &displacementState{}
	}
	return e.disp
}

func (e *enemy) isShiftImmune() bool {
	if e == nil || e.spec.Immunities == nil {
		return false
	}
	return e.spec.Immunities["shiftImmune"] ||
		e.spec.Immunities["unbalanced"] ||
		e.spec.Immunities["unbalancedImmune"]
}

func (e *enemy) isAttractImmune() bool {
	if e == nil {
		return true
	}
	if e.isShiftImmune() {
		return true
	}
	return e.spec.Immunities != nil && e.spec.Immunities["attractImmune"]
}

func (e *enemy) isUnbalanced() bool {
	return e != nil && e.disp != nil && e.disp.unbalanced && e.disp.breaksBlock
}

func releaseEnemyBlock(e *enemy) {
	if e == nil || e.blockedBy == nil {
		return
	}
	op := e.blockedBy
	e.blockedBy = nil
	if len(op.blocking) > 0 {
		kept := op.blocking[:0]
		for _, b := range op.blocking {
			if b != e {
				kept = append(kept, b)
			}
		}
		op.blocking = kept
	}
}

// displacementKinematics 按 PRTS 力度-重量差阶梯返回初速度（格/秒）、摩擦减速度（格/秒²）及是否打断阻挡。
func displacementKinematics(eff float64) (v0, friction float64, breaksBlock bool, ok bool) {
	if eff <= -2.0 {
		return 0, 0, false, false
	}
	friction = dispDefaultFriction
	if eff < 0.0 {
		// eff ∈ (-2, 0)：包含标准 eff == -1 极微弱晃动（不脱离阻挡）
		if eff <= -1.0 {
			v0 = 1.0 * (eff + 2.0) // eff=-1 时 v0=1.0 -> 0.05 格极短晃动
		} else {
			v0 = 1.0 + 3.0*(eff+1.0)
		}
		return v0, friction, false, v0 > 0
	}
	// eff >= 0：标准失衡推拉（解除阻挡）
	v0 = 4.0 + 1.5*eff
	return v0, friction, true, true
}

// applyPush 施加推力：若 dir 非零则沿 dir 方向推动，否则沿 origin -> e.position 方向推开。
func applyPush(e *enemy, origin, dir [2]float64, forceLevel float64, src ...*operator) {
	if e == nil || !e.alive() || e.leaked || e.offMap || e.isShiftImmune() {
		return
	}
	eff := forceLevel - e.weight()
	v0, friction, breaksBlock, ok := displacementKinematics(eff)
	if !ok {
		return
	}
	if !breaksBlock && e.blockedBy != nil {
		// eff == -1 等微弱推力不能使已被阻挡的敌人脱离阻挡
		return
	}
	dx, dy := dir[0], dir[1]
	if dx == 0 && dy == 0 {
		dx = e.position[0] - origin[0]
		dy = e.position[1] - origin[1]
	}
	mag := num.Hypot(dx, dy)
	if mag <= 1e-9 {
		dx, dy, mag = 1.0, 0.0, 1.0
	}
	ux, uy := dx/mag, dy/mag
	if breaksBlock {
		releaseEnemyBlock(e)
	}
	d := e.ensureDisp()
	d.unbalanced = true
	d.breaksBlock = breaksBlock
	d.vel = [2]float64{ux * v0, uy * v0}
	d.friction = friction
	d.pullTarget = nil
	d.hasReconnect = false
	if len(src) > 0 && src[0] != nil {
		d.dispSource = src[0]
	}
}

// applyPull 施加拉力：向 targetPos 牵引，抵达 targetPos 附近停止避免过冲。
func applyPull(e *enemy, targetPos [2]float64, forceLevel float64, src ...*operator) {
	if e == nil || !e.alive() || e.leaked || e.offMap || e.isShiftImmune() {
		return
	}
	dx := targetPos[0] - e.position[0]
	dy := targetPos[1] - e.position[1]
	dist := num.Hypot(dx, dy)
	if dist <= 1e-6 {
		return
	}
	eff := forceLevel - e.weight()
	v0, friction, breaksBlock, ok := displacementKinematics(eff)
	if !ok {
		return
	}
	if !breaksBlock && e.blockedBy != nil {
		return
	}
	ux, uy := dx/dist, dy/dist
	if breaksBlock {
		releaseEnemyBlock(e)
	}
	tp := targetPos
	d := e.ensureDisp()
	d.unbalanced = true
	d.breaksBlock = breaksBlock
	d.vel = [2]float64{ux * v0, uy * v0}
	d.friction = friction
	d.pullTarget = &tp
	d.hasReconnect = false
	if len(src) > 0 && src[0] != nil {
		d.dispSource = src[0]
	}
}

// applyAttract 施加持续诱导牵引：在 duration 秒内向 targetPos 平滑移动。
func applyAttract(e *enemy, targetPos [2]float64, speedOrForce, duration float64, src ...*operator) {
	if e == nil || !e.alive() || e.leaked || e.offMap || duration <= 0 || e.isAttractImmune() {
		return
	}
	spd := speedOrForce
	if spd <= 0 {
		spd = dispMinAttractSpeed
	}
	d := e.ensureDisp()
	d.attractActive = true
	d.attractTarget = targetPos
	d.attractSpeed = spd
	d.attractTimer = math.Max(d.attractTimer, duration)
	d.hasReconnect = false
	if len(src) > 0 && src[0] != nil {
		d.attractSource = src[0]
	}
}

func cancelAttractFrom(src *operator, enemies []*enemy) {
	if src == nil {
		return
	}
	for _, e := range enemies {
		if e == nil || e.disp == nil {
			continue
		}
		if e.disp.attractActive && e.disp.attractSource == src {
			e.disp.attractActive = false
			e.disp.attractTimer = 0
			e.disp.attractSource = nil
			if e.alive() && !e.leaked && !e.offMap && !e.disp.unbalanced {
				reconnectRoute(e)
			}
		}
	}
}

func killEnemyInHole(e *enemy, src *operator, t float64, verdict *Verdict) {
	if e == nil || !e.alive() {
		return
	}
	releaseEnemyBlock(e)
	if e.disp != nil {
		e.disp.unbalanced = false
		e.disp.breaksBlock = false
		e.disp.vel = [2]float64{}
		e.disp.pullTarget = nil
		e.disp.attractActive = false
		e.disp.attractTimer = 0
		e.disp.hasReconnect = false
	}
	if src != nil {
		e.lastHitBy = src
	}
	e.hp = 0
	e.rebornLeft = 0
	e.rebornAt = -1
	e.deathTime = t
	if verdict != nil {
		verdict.Events = append(verdict.Events,
			Event{T: t, Kind: "hole_kill", Who: e.spec.Name},
			Event{T: t, Kind: "kill", Who: e.spec.Name},
		)
	}
}

func (env *dispEnv) isHole(cell [2]int) bool {
	return env != nil && env.hasHoles && env.holes[cell]
}

func (env *dispEnv) isGroundPassable(cell [2]int) bool {
	if env == nil || !env.hasWalkable {
		return true
	}
	return env.walkable[cell] || env.isHole(cell)
}

func clampAxisToCellEdge(oldVal, targetVal float64, oldCell int) float64 {
	if targetVal > oldVal {
		edge := float64(oldCell) + dispWallMargin
		if oldVal <= edge {
			return edge
		}
		return oldVal
	}
	edge := float64(oldCell) - dispWallMargin
	if oldVal >= edge {
		return edge
	}
	return oldVal
}

// moveEnemyWithCollision 以子步进推进位移并执行墙壁截停与坑洞即死判定。
// 返回 (hitHole, stoppedByWall)。
func moveEnemyWithCollision(e *enemy, dx, dy float64, env *dispEnv, src *operator, t float64, verdict *Verdict) (bool, bool) {
	dist := num.Hypot(dx, dy)
	if dist <= 1e-12 {
		if !e.spec.IsFlying {
			cx, cy := e.cell()
			if env.isHole([2]int{cx, cy}) {
				killEnemyInHole(e, src, t, verdict)
				return true, false
			}
		}
		return false, false
	}
	steps := int(math.Ceil(dist / dispSubStepMax))
	if steps < 1 {
		steps = 1
	}
	stepX := dx / float64(steps)
	stepY := dy / float64(steps)
	hitWall := false

	for i := 0; i < steps; i++ {
		if e.spec.IsFlying {
			e.position[0] += stepX
			e.position[1] += stepY
			continue
		}
		curX, curY := e.position[0], e.position[1]
		oldCX := int(math.RoundToEven(curX))
		oldCY := int(math.RoundToEven(curY))

		// X 轴碰撞检验
		nextX := curX + stepX
		newCX := int(math.RoundToEven(nextX))
		if newCX != oldCX && !env.isGroundPassable([2]int{newCX, oldCY}) {
			nextX = clampAxisToCellEdge(curX, nextX, oldCX)
			if e.disp != nil {
				e.disp.vel[0] = 0
			}
			hitWall = true
		}
		e.position[0] = nextX
		curCX := int(math.RoundToEven(e.position[0]))
		if env.isHole([2]int{curCX, oldCY}) {
			killEnemyInHole(e, src, t, verdict)
			return true, hitWall
		}

		// Y 轴碰撞检验
		nextY := curY + stepY
		newCY := int(math.RoundToEven(nextY))
		if newCY != oldCY && !env.isGroundPassable([2]int{curCX, newCY}) {
			nextY = clampAxisToCellEdge(curY, nextY, oldCY)
			if e.disp != nil {
				e.disp.vel[1] = 0
			}
			hitWall = true
		}
		e.position[1] = nextY
		curCY := int(math.RoundToEven(e.position[1]))
		if env.isHole([2]int{curCX, curCY}) {
			killEnemyInHole(e, src, t, verdict)
			return true, hitWall
		}
	}
	return false, hitWall
}

// stepEnemyDisplacement 在主循环帧序 3 中推进敌人位移（推拉 / 诱导 / 重接平滑移动）。
// 返回 true 表示本帧跳过常规 advance()。
func stepEnemyDisplacement(e *enemy, dt, t float64, ctx *simCtx, verdict *Verdict) bool {
	if e == nil || e.disp == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	d := e.disp
	env := buildDispEnv(ctx)

	// 1. 推拉失衡位移分支（优先级高于诱导与常规移动）
	if d.unbalanced {
		if d.breaksBlock && e.blockedBy != nil {
			releaseEnemyBlock(e)
		}
		speed := num.Hypot(d.vel[0], d.vel[1])
		if speed <= 1e-9 {
			d.unbalanced = false
			d.breaksBlock = false
			d.vel = [2]float64{}
			d.pullTarget = nil
			reconnectRoute(e)
			dispatchActivityOnEnemyControlExit(e, "unbalanced", ctx, t)
			return false
		}
		ux, uy := d.vel[0]/speed, d.vel[1]/speed
		fric := d.friction
		if fric <= 0 {
			fric = dispDefaultFriction
		}
		tMove := dt
		newSpeed := speed - fric*dt
		finished := false
		if newSpeed <= 0 {
			tMove = speed / fric
			newSpeed = 0
			finished = true
		}
		stepDist := 0.5 * (speed + newSpeed) * tMove
		dx, dy := ux*stepDist, uy*stepDist

		// 拉近防过冲截断
		reachedPull := false
		if d.pullTarget != nil {
			tx, ty := d.pullTarget[0], d.pullTarget[1]
			toTargetX := tx - e.position[0]
			toTargetY := ty - e.position[1]
			remDist := num.Hypot(toTargetX, toTargetY)
			if remDist <= stepDist+1e-6 || (toTargetX*ux+toTargetY*uy) <= 0 {
				dx, dy = toTargetX, toTargetY
				reachedPull = true
				finished = true
			}
		}

		d.vel[0] = ux * newSpeed
		d.vel[1] = uy * newSpeed

		hitHole, _ := moveEnemyWithCollision(e, dx, dy, env, d.dispSource, t, verdict)
		if hitHole {
			return true
		}
		if reachedPull || finished || num.Hypot(d.vel[0], d.vel[1]) <= 1e-9 {
			d.unbalanced = false
			d.breaksBlock = false
			d.vel = [2]float64{}
			d.pullTarget = nil
			reconnectRoute(e)
			dispatchActivityOnEnemyControlExit(e, "unbalanced", ctx, t)
		}
		return true
	}

	// 2. 持续诱导牵引分支
	if d.attractActive {
		d.attractTimer -= dt
		expired := d.attractTimer <= 0
		if expired {
			d.attractTimer = 0
			d.attractActive = false
		}
		if e.blockedBy == nil && e.attackPause <= 0 && !e.frozenLatched && e.stunTimer <= 0 && !blocksMove(e.abnormalFlags()) {
			toX := d.attractTarget[0] - e.position[0]
			toY := d.attractTarget[1] - e.position[1]
			dist := num.Hypot(toX, toY)
			if dist > 1e-6 {
				step := math.Min(dist, d.attractSpeed*dt)
				hitHole, _ := moveEnemyWithCollision(e, (toX/dist)*step, (toY/dist)*step, env, d.attractSource, t, verdict)
				if hitHole {
					return true
				}
			}
		}
		if expired {
			d.attractSource = nil
			reconnectRoute(e)
		}
		return true
	}

	// 3. 横向位移结束后的平滑走回原路线投影点（避免瞬移）
	if d.hasReconnect {
		if e.blockedBy != nil || e.attackPause > 0 || e.frozenLatched || e.stunTimer > 0 || blocksMove(e.abnormalFlags()) {
			return true
		}
		speedScale := 1.0
		speedMult := 1.0
		if ctx != nil && ctx.spec != nil {
			speedScale = ctx.spec.SpeedScale
			speedMult = ctx.speedFor(e.index)
		}
		spd := enemyEffectiveSpeed(e, speedScale, speedMult)
		if spd <= 0 {
			return true
		}
		toX := d.reconnectTarget[0] - e.position[0]
		toY := d.reconnectTarget[1] - e.position[1]
		dist := num.Hypot(toX, toY)
		step := spd * dt
		if dist <= step+1e-9 {
			e.position = d.reconnectTarget
			d.hasReconnect = false
			if env.isHole([2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}) && !e.spec.IsFlying {
				killEnemyInHole(e, d.dispSource, t, verdict)
				return true
			}
			remDT := 0.0
			if step > 0 {
				remDT = dt * (1.0 - dist/step)
			}
			if remDT > 1e-9 && e.legIndex < len(e.spec.Legs) {
				advance(e, remDT, speedScale, speedMult)
			}
		} else {
			hitHole, hitWall := moveEnemyWithCollision(e, (toX/dist)*step, (toY/dist)*step, env, d.dispSource, t, verdict)
			if hitHole {
				return true
			}
			if hitWall {
				// 若因墙体阻挡无法直线走回，放弃平滑等待，防止卡死
				d.hasReconnect = false
			}
		}
		return true
	}

	return false
}

// enemyEffectiveSpeed 计算敌人当前实时移动速度（与 advance 同源公式）。
func enemyEffectiveSpeed(e *enemy, speedScale, speedMult float64) float64 {
	speed := e.spec.MoveSpeed * speedScale * speedMult * e.haste * e.sluggishFactor()
	if e.wangSlows != nil && e.sim != nil && e.sim.time != nil {
		speed = e.wangSlows.speed(speed, *e.sim.time)
	}
	if e.logosMoveDown != 0 {
		speed *= e.logosMoveScale()
	}
	if e.sim != nil && e.sim.objs != nil {
		for _, op := range *e.sim.objs {
			if op != nil && op.spec.CharID == asclnCharID && op.asclnRuntime != nil && op.alive() {
				cx, cy := e.cell()
				inRange := inCells(op.targetRange(), [2]int{cx, cy})
				asclnMod := op.asclnRuntime.EnemyMoveSpeedModifier(e.index, inRange)
				if asclnMod != 0 {
					factor := 1.0 + asclnMod
					if factor < 0.1 {
						factor = 0.1
					}
					speed *= factor
				}
			}
			if op != nil && op.spec.CharID == dminonCharID && op.dminonRuntime != nil && op.alive() {
				cx, cy := e.cell()
				inRange := inCells(op.targetRange(), [2]int{cx, cy})
				dminonMod := op.dminonRuntime.EnemyMoveSpeedModifier(inRange)
				if dminonMod != 0 {
					factor := 1.0 + dminonMod
					if factor < 0.1 {
						factor = 0.1
					}
					speed *= factor
				}
			}
		}
	}
	return speed
}

// projectOntoPolyline 计算点 p 到折线 points 的最近投影点与沿线距离 u。
func projectOntoPolyline(points [][2]float64, p [2]float64) (proj [2]float64, u float64, dist2 float64) {
	if len(points) == 0 {
		return p, 0, math.Inf(1)
	}
	if len(points) == 1 {
		dx, dy := p[0]-points[0][0], p[1]-points[0][1]
		return points[0], 0, dx*dx + dy*dy
	}
	bestD2 := math.Inf(1)
	bestProj := points[0]
	bestU := 0.0
	acc := 0.0
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		vx, vy := b[0]-a[0], b[1]-a[1]
		seg2 := vx*vx + vy*vy
		if seg2 <= 1e-18 {
			continue
		}
		seg := math.Sqrt(seg2)
		t := ((p[0]-a[0])*vx + (p[1]-a[1])*vy) / seg2
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		cand := [2]float64{a[0] + vx*t, a[1] + vy*t}
		dx, dy := p[0]-cand[0], p[1]-cand[1]
		d2 := dx*dx + dy*dy
		if d2 < bestD2 {
			bestD2 = d2
			bestProj = cand
			bestU = acc + seg*t
		}
		acc += seg
	}
	return bestProj, bestU, bestD2
}

// reconnectRoute 在位移结束后将敌人重新衔接回原路线最近的有效前进点，
// 保持 legIndex / legU 与 progress 合法非负且不产生坐标瞬移。
func reconnectRoute(e *enemy) {
	if e == nil || len(e.spec.Legs) == 0 || e.legIndex >= len(e.spec.Legs) {
		return
	}
	curLeg := e.spec.Legs[e.legIndex]
	if curLeg.Kind == "static" {
		// 静态木桩保持在当前位移落点，不回拉至起点
		return
	}

	bestIdx := -1
	bestProj := e.position
	bestU := 0.0
	bestD2 := math.Inf(1)
	prefixWalk := 0.0
	bestPrefix := 0.0

	for idx, leg := range e.spec.Legs {
		if leg.Kind == "walk" && len(leg.Points) > 0 {
			proj, u, d2 := projectOntoPolyline(leg.Points, e.position)
			// 同等最近距离时优先选择不低于当前 legIndex 的前进段
			if d2 < bestD2-1e-9 || (math.Abs(d2-bestD2) <= 1e-9 && idx >= e.legIndex && bestIdx < e.legIndex) {
				bestD2 = d2
				bestProj = proj
				bestU = u
				bestIdx = idx
				bestPrefix = prefixWalk
			}
			prefixWalk += leg.Length
		}
	}
	if bestIdx < 0 {
		return
	}
	// 若当前处于待命/隐匿段且最近行走段在其后，保留待命段或仅在已过待命段时切换
	if bestIdx < e.legIndex && e.spec.Legs[e.legIndex].Kind != "walk" {
		// 仍沿用后续最近行走段，避免回跳进已完成的 wait 段
		bestIdx = -1
		bestD2 = math.Inf(1)
		prefixWalk = 0
		for idx, leg := range e.spec.Legs {
			if leg.Kind == "walk" && len(leg.Points) > 0 {
				if idx >= e.legIndex {
					proj, u, d2 := projectOntoPolyline(leg.Points, e.position)
					if d2 < bestD2 {
						bestD2 = d2
						bestProj = proj
						bestU = u
						bestIdx = idx
						bestPrefix = prefixWalk
					}
				}
				prefixWalk += leg.Length
			}
		}
		if bestIdx < 0 {
			return
		}
	}

	if bestU < 0 {
		bestU = 0
	}
	if legLen := e.spec.Legs[bestIdx].Length; legLen > 0 && bestU > legLen {
		bestU = legLen
	}
	e.legIndex = bestIdx
	e.legU = bestU
	e.progress = math.Max(0.0, bestPrefix+bestU)

	// 若位移终点偏离路线折线超过阈值，则在下帧用自身移速平滑走回投影点，避免瞬移
	if math.Sqrt(bestD2) > dispSnapTol {
		d := e.ensureDisp()
		d.hasReconnect = true
		d.reconnectTarget = bestProj
	} else if e.disp != nil {
		e.disp.hasReconnect = false
	}

	// 若恰好已抵达当前行走段末尾且后续还有段，顺滑推进至下一段
	if e.spec.Legs[e.legIndex].Kind == "walk" && e.legU >= e.spec.Legs[e.legIndex].Length-1e-9 && e.legIndex+1 < len(e.spec.Legs) {
		e.nextLeg()
	}
}

func isCellOccupiedByOtherOp(op *operator, target [2]int) bool {
	if op == nil || op.sim == nil || op.sim.objs == nil {
		return false
	}
	for _, other := range *op.sim.objs {
		if other == nil || other == op || !other.alive() {
			continue
		}
		ox := int(math.RoundToEven(other.cell[0]))
		oy := int(math.RoundToEven(other.cell[1]))
		if ox == target[0] && oy == target[1] {
			return true
		}
	}
	return false
}

// saveRelocateOrigin 保存干员当前所在整数格作为技能结束时的返航原位。
func saveRelocateOrigin(op *operator) {
	if op == nil {
		return
	}
	op.relocateOrigin = [2]int{
		int(math.RoundToEven(op.cell[0])),
		int(math.RoundToEven(op.cell[1])),
	}
	op.hasRelocateOrigin = true
}

// relocateOperator 干员自身位移原语：
// 检查目标格未被其他存活干员占据，释放当前阻挡的所有敌人，更新 op.pos / op.cell 与攻击范围偏移，并记录位移事件。
func relocateOperator(op *operator, target [2]int, t float64, verdict *Verdict) bool {
	if op == nil || !op.alive() {
		return false
	}
	oldX := int(math.RoundToEven(op.cell[0]))
	oldY := int(math.RoundToEven(op.cell[1]))
	if oldX == target[0] && oldY == target[1] {
		return true
	}
	if isCellOccupiedByOtherOp(op, target) {
		return false
	}
	// 移动前释放当前阻挡的所有敌人
	for _, b := range op.blocking {
		if b != nil && b.blockedBy == op {
			b.blockedBy = nil
		}
	}
	op.blocking = nil

	op.rangeOffset[0] += target[0] - oldX
	op.rangeOffset[1] += target[1] - oldY
	op.cell = [2]float64{float64(target[0]), float64(target[1])}
	op.pos = op.cell

	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T:    t,
			Kind: "operator_relocate",
			Who:  fmt.Sprintf("%s -> (%d,%d)", op.spec.Name, target[0], target[1]),
		})
	}
	return true
}

// returnOperatorToOrigin 干员技能结束返航原位；若已离场或原位被占据则安全不移动。
func returnOperatorToOrigin(op *operator, t float64, verdict *Verdict) bool {
	if op == nil || !op.hasRelocateOrigin {
		return false
	}
	origin := op.relocateOrigin
	op.hasRelocateOrigin = false
	if !op.alive() {
		return false
	}
	return relocateOperator(op, origin, t, verdict)
}
