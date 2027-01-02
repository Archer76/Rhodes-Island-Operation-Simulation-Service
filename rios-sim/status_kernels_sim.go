package main

import (
	"math"
	"sort"

	"rios-sim/num"
)

// effectiveResistFactor 将 enemy.resist 归一化为 resist.go 口径的倍率。
// 默认零值 0 与 >= 1.0 均视作无抵抗（resistNone = 1.0），保证既有关卡逐位不变。
func effectiveResistFactor(r float64) float64 {
	if r <= 0 {
		return resistNone
	}
	return r
}

// applyEnemyFragile 对干员来源伤害结算通用脆弱（物理/法术/真实均生效，机制直伤 src==nil 不吃）。
func applyEnemyFragile(e *enemy, amount float64, src *operator) float64 {
	if e == nil || src == nil || !e.fragile.Active() {
		return amount
	}
	return e.fragile.Apply(amount)
}

// applyEnemyMagicFragile 对法术伤害结算【法术脆弱】。
func applyEnemyMagicFragile(e *enemy, dmgType string, dmg float64) float64 {
	if e == nil || canonicalDamageType(dmgType) != "MAGIC" || !e.magicFragile.Active() {
		return dmg
	}
	return e.magicFragile.Apply(dmg)
}

// applySilence 对未免疫沉默的敌人施加沉默计时并同步折射状态。
func (e *enemy) applySilence(duration float64) {
	if e == nil || duration <= 0 {
		return
	}
	if e.spec.Immunities != nil && e.spec.Immunities["silenceImmune"] {
		return
	}
	e.silenceTimer = math.Max(e.silenceTimer, duration)
	e.refraction.Silence(true)
}

// tickSilence 推进沉默计时；仅在本次由正归零时解除折射沉默，不覆盖外部直控（如赤刃陈 S1）。
func (e *enemy) tickSilence(dt float64) {
	if e == nil || e.silenceTimer <= 0 {
		return
	}
	e.silenceTimer = advanceStatus(e.silenceTimer, dt, effectiveResistFactor(e.resist))
	if e.silenceTimer <= 0 {
		e.silenceTimer = 0
		e.refraction.Silence(false)
	}
}

// applyAntiStealth 对敌人施加反隐（隐匿免疫）持续时间。
func (e *enemy) applyAntiStealth(duration float64) {
	if e == nil || duration <= 0 {
		return
	}
	e.antiStealthTimer = math.Max(e.antiStealthTimer, duration)
}

// hasAntiStealth 报告该敌人此刻是否处于反隐（隐匿免疫）影响下。
func (e *enemy) hasAntiStealth() bool {
	if e == nil {
		return false
	}
	return e.antiStealth || e.antiStealthTimer > 0 ||
		(e.spec.CountVisibility != nil && e.spec.CountVisibility.InvisibleImmune)
}

// enemySelectableByOperator 判我方干员此刻能否选中该敌人（stealth.go 接线入口）。
// 我方索敌者恒为地面行动方式（stealth.go:57）。被阻挡时无视隐匿/迷彩等限制。
func enemySelectableByOperator(e *enemy, kind selectorKind) bool {
	if e == nil || e.isNeutralAlly() || e.disguisedNeutral {
		return false
	}
	blocked := e.blockedBy != nil && e.blockedBy.alive()
	if blockingOverridesSelection(blocked) {
		return true
	}
	anti := e.hasAntiStealth()
	tf := e.targetFree
	if anti {
		tf = antiStealthSuppresses(tf)
	}
	if notSelectable(tf, true) {
		return false
	}
	if e.camouflage && camouflageBlocks(kind, anti) {
		return false
	}
	return true
}

// checkEnemyPalsyInterrupt 在敌方普攻达到前摇阈值或即将出手瞬间检查麻痹打断。
// 命中时消耗 1 层麻痹并赋予 0.5s 麻痹震颤，同时重置攻击计时器取消本次攻击。
func checkEnemyPalsyInterrupt(e *enemy, due bool) bool {
	if e == nil {
		return false
	}
	if !due && !e.palsy.windupReached(e.attackTimer) {
		return false
	}
	if !e.palsy.interrupt() {
		return false
	}
	e.attackTimer = 0
	e.attackClock.Reset()
	return true
}

// canUseAbility 报告敌人此刻能否使用能力/技能（control.go）。
func (e *enemy) canUseAbility() bool {
	if e == nil {
		return false
	}
	return !blocksAbility(e.abnormalFlags())
}

// isEnemyTrembleBlocked 检查敌人是否因战栗且处于被阻挡状态而无法普通攻击。
func isEnemyTrembleBlocked(e *enemy, ops []*operator) bool {
	if e == nil {
		return false
	}
	trembling := e.trembling
	if !trembling {
		for _, other := range ops {
			if other != nil && other.spec.CharID == mcnistCharID && other.mcnistRuntime != nil {
				if other.mcnistRuntime.EnemyIsTrembling(e.index) {
					trembling = true
				}
				break
			}
		}
	}
	blocking := e.blockedBy != nil && e.blockedBy.alive()
	return trembleBlocksAttack(trembling, blocking)
}

// tickEnemyStatusTimers 统一推进敌人身上的控制与异常状态计时器。
// 当 e.resist == 0 时与原逐帧扣减及 30Hz freezeClock 保持逐位一致。
func tickEnemyStatusTimers(e *enemy, dt float64) {
	if e == nil {
		return
	}
	factor := effectiveResistFactor(e.resist)
	e.frozenLatched = e.freezeTimer > 0 || e.frozenSnow
	if e.attackPause > 0 {
		e.attackPause = math.Max(0.0, e.attackPause-dt)
		// A sub-frame subtraction residue must not add a movement frame.
		if e.sim != nil && e.sim.animations != nil && e.attackPause < 1e-12 {
			e.attackPause = 0
		}
	}
	if e.sluggishTimer > 0 {
		e.sluggishTimer = math.Max(0.0, e.sluggishTimer-dt)
	}
	if e.stunTimer > 0 {
		e.stunTimer = advanceStatus(e.stunTimer, dt, factor)
	}
	if e.bindTimer > 0 {
		e.bindTimer = advanceStatus(e.bindTimer, dt, factor)
	}
	e.fragile.Tick(dt)
	e.magicFragile.Tick(dt)
	e.palsy.tick(dt, factor)
	wasFeared := e.fearTimer > 0
	if e.fearTimer > 0 {
		e.fearTimer = advanceStatus(e.fearTimer, dt, factor)
	}
	if wasFeared && e.fearTimer <= 0 {
		finishEnemyFear(e)
	}
	e.tickSilence(dt)
	if e.freezeTimer > 0 {
		if factor < resistNone {
			e.freezeTimer = advanceStatus(e.freezeTimer, dt, factor)
			e.freezeClock.Reset()
		} else {
			e.freezeTimer = e.freezeClock.StepTime(e.freezeTimer, -1)
			if e.freezeClock.TimeAtMost(0) {
				e.freezeTimer = 0
				e.freezeClock.Reset()
			}
		}
		if e.freezeTimer == 0 {
			e.freezeFriendly = false
		}
	}
	if e.coldTimer > 0 {
		e.coldTimer = advanceStatus(e.coldTimer, dt, factor)
	}
	if e.antiStealthTimer > 0 {
		e.antiStealthTimer = math.Max(0.0, e.antiStealthTimer-dt)
	}
}

// stepEnemyMotion 统一调度失衡推拉、诱发移动（恐惧 > 诱导）与重接路线移动。
// 返回 true 表示本帧已接管移动（跳过常规 advance）。
func stepEnemyMotion(e *enemy, dt, t float64, spec *Spec, ctx *simCtx, verdict *Verdict) bool {
	if e == nil || !e.alive() || e.leaked || e.offMap {
		return false
	}
	if e.disp != nil && e.disp.unbalanced {
		return stepEnemyDisplacement(e, dt, t, ctx, verdict)
	}
	hasAttract := e.disp != nil && e.disp.attractActive
	switch activeLure(e.fearTimer > 0, hasAttract) {
	case lureFear:
		if hasAttract {
			e.disp.attractTimer -= dt
			if e.disp.attractTimer <= 0 {
				e.disp.attractTimer = 0
				e.disp.attractActive = false
				e.disp.attractSource = nil
			}
		}
		return stepEnemyFearMove(e, dt, t, spec, ctx, verdict)
	case lureAttract:
		return stepEnemyDisplacement(e, dt, t, ctx, verdict)
	default:
		return stepEnemyDisplacement(e, dt, t, ctx, verdict)
	}
}

func (e *enemy) nextFearUnit() float64 {
	if e.fearRNGState == 0 {
		e.fearRNGState = uint64(e.index+1)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9
	}
	// splitmix64 步进，生成确定性 [0, 1) 伪随机数
	e.fearRNGState += 0x9e3779b97f4a7c15
	z := e.fearRNGState
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(uint64(1)<<53)
}

func fearGoalOrPit(c [2]int, ctx *simCtx, env *dispEnv) bool {
	if ctx != nil && ctx.IsGoalCell(c) {
		return true
	}
	return env != nil && env.isHole(c)
}

func fearGridBFS(start [2]int, env *dispEnv, ctx *simCtx) map[[2]int]int {
	dists := map[[2]int]int{start: 0}
	queue := [][2]int{start}
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		d := dists[cur]
		for _, dir := range dirs {
			nxt := [2]int{cur[0] + dir[0], cur[1] + dir[1]}
			if _, seen := dists[nxt]; seen {
				continue
			}
			if env != nil && env.hasWalkable && !env.walkable[nxt] {
				continue
			}
			if fearGoalOrPit(nxt, ctx, env) {
				continue
			}
			dists[nxt] = d + 1
			queue = append(queue, nxt)
		}
	}
	return dists
}

func buildEnemyFearTargets(e *enemy, ctx *simCtx) (*fearTargets, map[[2]int]int) {
	env := buildDispEnv(ctx)
	hit := e.position
	source := hit
	if e.hasFearSource {
		source = [2]float64{float64(e.fearSourceCell[0]), float64(e.fearSourceCell[1])}
	}
	cx, cy := e.cell()
	selfCell := [2]int{cx, cy}

	var candidates [][2]int
	var dists map[[2]int]int
	if env != nil && env.hasWalkable && !e.spec.IsFlying {
		dists = fearGridBFS(selfCell, env, ctx)
		candidates = make([][2]int, 0, len(env.walkable))
		for c := range env.walkable {
			candidates = append(candidates, c)
		}
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i][0] != candidates[j][0] {
				return candidates[i][0] < candidates[j][0]
			}
			return candidates[i][1] < candidates[j][1]
		})
	} else {
		hx := int(math.RoundToEven(hit[0]))
		hy := int(math.RoundToEven(hit[1]))
		r := int(fearRadius)
		candidates = make([][2]int, 0, (2*r+1)*(2*r+1))
		for x := hx - r; x <= hx+r; x++ {
			for y := hy - r; y <= hy+r; y++ {
				candidates = append(candidates, [2]int{x, y})
			}
		}
	}

	ok := fearCellOK{
		Reachable: func(c [2]int) bool {
			if dists == nil {
				return true
			}
			_, reachable := dists[c]
			return reachable
		},
		Passable: func(c [2]int) bool {
			if env == nil || !env.hasWalkable || e.spec.IsFlying {
				return true
			}
			return env.walkable[c]
		},
		GoalOrPit: func(c [2]int) bool {
			return fearGoalOrPit(c, ctx, env)
		},
	}
	cells := fearCells(hit, source, candidates, ok)
	return newFearTargets(cells), dists
}

func stepEnemyFearMove(e *enemy, dt, t float64, spec *Spec, ctx *simCtx, verdict *Verdict) bool {
	if e.blockedBy != nil || e.attackPause > 0 || e.frozenLatched || e.stunTimer > 0 || blocksMove(e.abnormalFlags()) {
		return true
	}
	speedScale := 1.0
	speedMult := 1.0
	if spec != nil {
		speedScale = spec.SpeedScale
	}
	if ctx != nil {
		speedMult = ctx.speedFor(e.index)
	}
	spd := enemyEffectiveSpeed(e, speedScale, speedMult)
	if spd <= 0 {
		return true
	}

	env := buildDispEnv(ctx)
	var dists map[[2]int]int
	if e.fearTargets == nil {
		e.fearTargets, dists = buildEnemyFearTargets(e, ctx)
	} else if env != nil && env.hasWalkable && !e.spec.IsFlying {
		cx, cy := e.cell()
		dists = fearGridBFS([2]int{cx, cy}, env, ctx)
	}

	if !e.hasFearCheckpoint {
		cx, cy := e.cell()
		selfCell := [2]int{cx, cy}
		pathDist := func(a, b [2]int) int {
			if dists != nil && a == selfCell {
				if d, ok := dists[b]; ok {
					return d
				}
				return fearLocalPathDist + 1
			}
			dx := a[0] - b[0]
			if dx < 0 {
				dx = -dx
			}
			dy := a[1] - b[1]
			if dy < 0 {
				dy = -dy
			}
			return dx + dy
		}
		ckpt, _ := e.fearTargets.pick(selfCell, pathDist, e.nextFearUnit())
		off := fearOffset(e.nextFearUnit(), e.nextFearUnit())
		e.fearCheckpoint = [2]float64{float64(ckpt[0]) + off[0], float64(ckpt[1]) + off[1]}
		e.hasFearCheckpoint = true
	}

	toX := e.fearCheckpoint[0] - e.position[0]
	toY := e.fearCheckpoint[1] - e.position[1]
	dist := num.Hypot(toX, toY)
	step := spd * dt
	e.fearMoved = true
	if dist <= step+1e-9 {
		hitHole, _ := moveEnemyWithCollision(e, toX, toY, env, nil, t, verdict)
		e.hasFearCheckpoint = false
		if hitHole {
			return true
		}
	} else {
		hitHole, hitWall := moveEnemyWithCollision(e, (toX/dist)*step, (toY/dist)*step, env, nil, t, verdict)
		if hitHole {
			return true
		}
		if hitWall {
			e.hasFearCheckpoint = false
		}
	}
	return true
}

func finishEnemyFear(e *enemy) {
	if e == nil {
		return
	}
	e.fearTargets = nil
	e.hasFearCheckpoint = false
	e.hasFearSource = false
	if e.fearMoved {
		e.fearMoved = false
		if e.alive() && !e.leaked && !e.offMap &&
			(e.disp == nil || (!e.disp.unbalanced && !e.disp.attractActive)) {
			reconnectRoute(e)
		}
	}
}
