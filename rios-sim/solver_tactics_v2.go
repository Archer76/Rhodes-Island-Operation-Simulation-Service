package main

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

// solver_tactics_v2.go 实现算法项 2 的高难战术精修算子（LNS 阶段）：
//   1. buildCrisisRetreatSaveCandidates: 阵亡前主动撤退保活（回收费用+提前进冷却）+ 冷却后再部署到附近可用格；
//   2. buildLeakRouteFastDropCandidates: 快活/已完成产费的先锋撤退后空降首漏路线拦截格（含鉴谍/切精英）；
//   3. buildCoordinatedBurstAndHealSkillCandidates: 双核输出齐射爆发技能轴（对齐首漏前 8~12s）+ 医疗/奶盾提前开技保活（对齐首亡前 4~6s）。

// buildCoordinatedBurstAndHealSkillCandidates 针对高压波次生成：
//   - A) 双核输出同步齐射爆发（对齐首漏前 8s / 12s，专克高血 Boss/精英）；
//   - B) 医疗/奶盾提前开技保活（对齐首亡前 4s / 6s，专克火雨/群体爆发）。
func buildCoordinatedBurstAndHealSkillCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	if seed.v == nil || len(seed.state) < 2 || maxOut <= 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)
	var out []tacticalCandidate

	// A) 双核齐射爆发：挑出 2 名在首漏前已上场、带主动技能的核心输出
	if facts.firstLeakTime > 15.0 {
		type coreIdx struct {
			idx   int
			score float64
		}
		var cores []coreIdx
		for i, c := range seed.state {
			r := roles[c.Operator]
			if c.Skill <= 0 || r.IsVanguard || r.Profession == "MEDIC" {
				continue
			}
			depT, ok := facts.firstDeployTime[c.Operator]
			if !ok || depT > facts.firstLeakTime-6.0 {
				continue
			}
			sc := c.Dwell + float64(r.DeployCost)*0.25
			if !r.IsSupport {
				sc += 20.0
			}
			cores = append(cores, coreIdx{idx: i, score: sc})
		}
		sort.SliceStable(cores, func(i, j int) bool { return cores[i].score > cores[j].score })
		if len(cores) >= 2 {
			i1, i2 := cores[0].idx, cores[1].idx
			c1, c2 := seed.state[i1], seed.state[i2]
			d1, d2 := facts.firstDeployTime[c1.Operator], facts.firstDeployTime[c2.Operator]
			for _, lead := range []float64{8.0, 12.0} {
				if len(out) >= maxOut {
					break
				}
				fireT := math.Round((facts.firstLeakTime-lead)*10) / 10
				if fireT < math.Max(d1, d2)+4.0 {
					continue
				}
				p := clonePlan(basePlan)
				added1 := addManualSkill(&p, core.SkillOrder{Operator: c1.Operator, Time: fireT, Slot: c1.Skill})
				added2 := addManualSkill(&p, core.SkillOrder{Operator: c2.Operator, Time: fireT, Slot: c2.Skill})
				if !added1 && !added2 {
					continue
				}
				label := fmt.Sprintf("双核齐射 %s+%s@%.1fs", c1.Operator, c2.Operator, fireT)
				p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
				out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
			}
		}
	}

	// B) 医疗 / 奶盾提前开技保活：对齐首个干员阵亡前 4s / 6s
	earliestDeath := math.MaxFloat64
	for _, dt := range facts.deathTime {
		if dt > 12.0 && dt < earliestDeath {
			earliestDeath = dt
		}
	}
	if earliestDeath < math.MaxFloat64 && len(out) < maxOut {
		for _, c := range seed.state {
			if len(out) >= maxOut {
				break
			}
			r := roles[c.Operator]
			if c.Skill <= 0 || (r.Profession != "MEDIC" && r.Profession != "TANK") {
				continue
			}
			depT, ok := facts.firstDeployTime[c.Operator]
			if !ok || depT > earliestDeath-5.0 {
				continue
			}
			for _, lead := range []float64{4.0, 6.0} {
				if len(out) >= maxOut {
					break
				}
				fireT := math.Round((earliestDeath-lead)*10) / 10
				if fireT < depT+3.0 {
					continue
				}
				p := clonePlan(basePlan)
				if !addManualSkill(&p, core.SkillOrder{Operator: c.Operator, Time: fireT, Slot: c.Skill}) {
					continue
				}
				label := fmt.Sprintf("保活技能 %s@%.1fs", c.Operator, fireT)
				p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
				out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
			}
		}
	}
	return out
}

// buildCrisisRetreatSaveCandidates 对阵亡干员在阵亡前 2.0s 主动撤退保活，并在冷却结束后重新部署。
func buildCrisisRetreatSaveCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	allyPool *allyCoveragePool,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	if seed.v == nil || len(seed.state) == 0 || maxOut <= 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	if len(facts.deathTime) == 0 {
		return nil
	}
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)
	var out []tacticalCandidate

	topology := newStageTopology(st)
	occupied := make(map[[2]int]bool, len(basePlan.Deploys))
	for _, d := range basePlan.Deploys {
		occupied[d.Position] = true
	}
	// 按阵亡时间从早到晚处理
	type victim struct {
		idx    int
		deathT float64
	}
	var victims []victim
	for i, c := range seed.state {
		if dt, died := facts.deathTime[c.Operator]; died && dt > 6.0 {
			depT := facts.lastDeployTime[c.Operator]
			if dt > depT+4.0 {
				victims = append(victims, victim{idx: i, deathT: dt})
			}
		}
	}
	sort.SliceStable(victims, func(i, j int) bool { return victims[i].deathT < victims[j].deathT })

	lastBarrageStart := -1.0
	if len(seed.v.CivilianLosses) > 0 && barrageProgress(seed.v).waves > 0 {
		for _, ev := range seed.v.Events {
			if barrageStartsAt(ev) && ev.T <= seed.v.CivilianLosses[0].Time {
				lastBarrageStart = ev.T
			}
		}
	}

	for _, vc := range victims {
		if len(out) >= maxOut {
			break
		}
		c := seed.state[vc.idx]
		retreatT := math.Round((vc.deathT-2.0)*10) / 10
		if retreatT <= facts.lastDeployTime[c.Operator]+1.0 {
			continue
		}
		respawn := respawnByOp[c.Operator]
		if respawn <= 0 {
			respawn = 70.0
		}
		redeployT := math.Round((retreatT+respawn+1.0)*10) / 10
		// Once a failing civilian-escort barrage has started, retreating an
		// operator who is actively absorbing/healing fireballs and cannot return
		// before the run ends only farms -1 death while breaking the defense line.
		if lastBarrageStart >= 0 && retreatT >= lastBarrageStart && seed.v.Elapsed > 0 && redeployT > seed.v.Elapsed &&
			(roles[c.Operator].Profession == "MEDIC" || slices.ContainsFunc(seed.v.CivilianLosses, func(loss CivilianLoss) bool {
				return c.Position[1] == loss.Cell[1]
			})) {
			continue
		}

		// Cross-time reuse is legal. This repair conservatively prefers unused cells.
		spots := topology.rangedSpots
		if roles[c.Operator].IsMelee {
			spots = topology.meleeSpots
		}
		bestDist := math.MaxInt
		var pos [2]int
		for _, spot := range spots {
			if occupied[spot] {
				continue
			}
			if dist := manhattan(c.Position, spot); dist < bestDist {
				bestDist, pos = dist, spot
			}
		}
		if bestDist == math.MaxInt {
			continue
		}
		p := clonePlan(basePlan)
		p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: c.Operator, Time: retreatT})
		c.Position = pos
		p.Deploys = append(p.Deploys, deployOrderFromCand(c, byName, &redeployT))
		if p.Validate() != nil {
			continue
		}
		label := fmt.Sprintf("预撤退保活 %s@%.1fs->%.1fs", c.Operator, retreatT, redeployT)
		p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
		out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
	}
	return out
}

// Target the first observed ground route even when an air leak came first.
func earlyGroundLeak(v *Verdict) *LeakPathRecord {
	var early *LeakPathRecord
	for i := range v.LeakPaths {
		lp := &v.LeakPaths[i]
		if !lp.IsFlying && len(lp.Visits) > 0 && lp.Time > 0 && lp.Time <= 40 && (early == nil || lp.Time < early.Time) {
			early = lp
		}
	}
	return early
}

// buildLeakRouteFastDropCandidates 利用队内快活（再部署 <= 25s）或产费完毕的先锋，
// 撤退后定向空降至首漏路径拦截格，专克极早期偷家、鉴谍与漏怪补洞。
func buildLeakRouteFastDropCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	maxOps int,
	maxOut int,
) []tacticalCandidate {
	if seed.v == nil || seed.v.Leaks == 0 || leakIdx == nil || len(seed.state) == 0 || maxOut <= 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	leakTime, _ := firstLeakInfo(seed.v)
	early := earlyGroundLeak(seed.v)
	if early != nil && (leakTime == 0 || leakTime > early.Time) {
		leakTime = early.Time
	}
	if leakTime <= 8.0 {
		return nil
	}
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)
	usedPos := make(map[[2]int]bool, len(basePlan.Deploys))
	for _, d := range basePlan.Deploys {
		usedPos[d.Position] = true
	}
	var out []tacticalCandidate

	earlySeed := seed
	earlyUsedPos := map[[2]int]bool{}
	if early != nil {
		v := *seed.v
		path := *early
		if path.Name == "" {
			_, path.Name = firstLeakInfo(seed.v)
		}
		if len(path.Cells) == 0 {
			for _, visit := range path.Visits {
				path.Cells = append(path.Cells, visit.Cell)
			}
		}
		v.LeakEvents = [][3]any{{path.Time, path.Name, 1}}
		v.LeakPaths = []LeakPathRecord{path}
		earlySeed.v = &v
		for _, d := range basePlan.Deploys {
			if at, ok := facts.firstDeployTime[d.Operator]; ok && at < early.Time {
				earlyUsedPos[d.Position] = true
			}
		}
	}

	// A timed drop bypasses the automatic queue. Pair it with a retreat
	// so the simulator can refund DP and reuse the slot for later orders.
	temporaryDrop := func(op string, index int) {
		r := roles[op]
		if early == nil || !r.IsMelee || r.NoGroundBlockOnSkill || len(out) >= maxOut {
			return
		}
		for _, drop := range leakIdx.findInterceptCandidates(earlySeed, roles, nil, earlyUsedPos, op, 2, 2) {
			if len(out) >= maxOut {
				break
			}
			dropT := early.Time - 3.5
			for _, visit := range early.Visits {
				if visit.Cell == drop.Position {
					dropT = visit.At - 0.5
					break
				}
			}
			dropT = max(4, min(math.Floor((early.Time-1.5)*10)/10, math.Round(dropT*10)/10))
			for {
				before := dropT
				for _, seal := range seed.v.CardSealWindows {
					if seal.Operator == op && dropT >= seal.Start && dropT < seal.End {
						dropT = math.Ceil((seal.End+0.1)*10) / 10
					}
				}
				if dropT == before {
					break
				}
			}
			if dropT > early.Time-1 {
				continue
			}
			retT := math.Round(min(early.Time+5, dropT+8)*10) / 10
			if retT < dropT+3 {
				continue
			}
			p, remaining := removeOpFromPlanAndState(basePlan, seed.state, op)
			state := slices.Clone(seed.state)
			if index >= 0 {
				c := state[index]
				drop.Skill, drop.Mastery, drop.SkillLevel = c.Skill, c.Mastery, c.SkillLevel
				state[index] = drop
			} else {
				state = append(state, drop)
			}
			emit := func(plan core.PlayPlan, next []CandidateRow, label string) {
				plan.Retreats = append(plan.Retreats, core.RetreatOrder{Operator: op, Time: retT})
				if plan.Validate() == nil {
					plan.Title = fmt.Sprintf("%d 人（%s）", len(next), label)
					out = append(out, tacticalCandidate{label: label, state: next, plan: plan})
				}
			}
			timed := clonePlan(p)
			timed.Deploys = insertTimedDeployOrdered(timed.Deploys, deployOrderFromCand(drop, byName, &dropT))
			label := fmt.Sprintf("快活临时拦截 %s@%.1fs->%v 撤退%.1fs", op, dropT, drop.Position, retT)
			emit(timed, state, label)
			if len(out) >= maxOut {
				break
			}
			// Let the queue wait for DP after the opener. Timed orders do
			// not consume queue slots but can be interleaved in the state.
			insertIdx := 0
			for i, d := range p.Deploys {
				if at, ok := facts.firstDeployTime[d.Operator]; d.Time == nil && ok && at < early.Time-1 {
					insertIdx = i + 1
				}
			}
			if insertIdx > 0 && insertIdx <= len(remaining) {
				next := slices.Insert(remaining, insertIdx, drop)
				p.Deploys = slices.Insert(p.Deploys, insertIdx, deployOrderFromCand(drop, byName, nil))
				emit(p, next, fmt.Sprintf("快活排队拦截 %s->%v 撤退%.1fs", op, drop.Position, retT))
			}
		}
	}
	if early != nil {
		for i, c := range seed.state {
			at, ok := facts.firstDeployTime[c.Operator]
			if fastRedeploy(respawnByOp[c.Operator]) && (!ok || at >= early.Time-1) {
				temporaryDrop(c.Operator, i)
			}
		}
	}

	for _, c := range seed.state {
		if len(out) >= maxOut {
			break
		}
		respawn := respawnByOp[c.Operator]
		isFast := fastRedeploy(respawn)
		isVG := roles[c.Operator].IsVanguard
		if !isFast && !isVG {
			continue
		}
		if respawn <= 0 {
			respawn = 70.0
		}
		depT, ok := facts.lastDeployTime[c.Operator]
		if !ok {
			continue
		}
		// 仅在撤退 + 冷却后仍来得及赶上首漏前空降时生成
		retreatT := depT + 8.0
		if isVG && !isFast {
			retreatT = depT + 18.0
		}
		redeployT := retreatT + respawn + 0.5
		if redeployT > leakTime-2.0 {
			continue
		}
		// 目标空降时刻贴近首漏前 6s
		if leakTime-6.0 > redeployT {
			redeployT = leakTime - 6.0
		}
		retreatT = math.Round(retreatT*10) / 10
		redeployT = math.Round(redeployT*10) / 10

		drops := leakIdx.findInterceptCandidates(seed, roles, nil, usedPos, c.Operator, 2, 2)
		for _, drop := range drops {
			if len(out) >= maxOut {
				break
			}
			p := clonePlan(basePlan)
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: c.Operator, Time: retreatT})
			tCopy := redeployT
			drop.Skill, drop.Mastery, drop.SkillLevel = c.Skill, c.Mastery, c.SkillLevel
			p.Deploys = append(p.Deploys, deployOrderFromCand(drop, byName, &tCopy))
			label := fmt.Sprintf("空降拦截 %s@%.1fs->%v", c.Operator, redeployT, drop.Position)
			p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
			out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
		}
	}
	// 2) 若仍有空编且替补席存在未上场快活（再部署 <= 25s），直接生成绕过费用队列卡顿的定时空降拦截候选
	if len(out) < maxOut && len(seed.state) < maxOps {
		usedOp := make(map[string]bool, len(seed.state))
		for _, c := range seed.state {
			usedOp[c.Operator] = true
		}
		var bench []string
		for name, rt := range respawnByOp {
			if !usedOp[name] && fastRedeploy(rt) {
				bench = append(bench, name)
			}
		}
		sort.Slice(bench, func(i, j int) bool {
			a, b := bench[i], bench[j]
			if respawnByOp[a] != respawnByOp[b] {
				return respawnByOp[a] < respawnByOp[b]
			}
			return a < b
		})
		for _, opName := range bench {
			if len(out) >= maxOut {
				break
			}

			temporaryDrop(opName, -1)
			drops := leakIdx.findInterceptCandidates(seed, roles, nil, usedPos, opName, 2, 2)
			for _, drop := range drops {
				if len(out) >= maxOut {
					break
				}
				for _, offset := range []float64{16.0, 9.0} {
					if len(out) >= maxOut {
						break
					}
					dropT := leakTime - offset
					if dropT < 4.0 {
						continue
					}
					dropT = math.Round(dropT*10) / 10
					p := clonePlan(basePlan)
					tCopy := dropT
					p.Deploys = append(p.Deploys, deployOrderFromCand(drop, byName, &tCopy))
					nextState := make([]CandidateRow, 0, len(seed.state)+1)
					nextState = append(nextState, seed.state...)
					nextState = append(nextState, drop)
					label := fmt.Sprintf("替补快活空降 %s@%.1fs->%v", opName, dropT, drop.Position)
					p.Title = fmt.Sprintf("%d 人（%s）", len(nextState), label)
					out = append(out, tacticalCandidate{label: label, state: nextState, plan: p})
				}
			}
		}
	}
	return out
}

// buildRemnantFinisherCandidates 当方案已经 0 漏怪但因残余高血/站桩 Boss（如 H14-4 特蕾西娅）
// 导致超时时，自动从未上场的高输出干员中挑选补刀位直接追加到队尾。
func buildRemnantFinisherCandidates(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	if st == nil || seed.v == nil || len(baseCands) == 0 || maxOut <= 0 {
		return nil
	}
	usedOp := make(map[string]bool, len(seed.state))
	usedPos := make(map[[2]int]bool, len(seed.state))
	for _, c := range seed.state {
		usedOp[c.Operator] = true
		usedPos[c.Position] = true
	}
	path := remnantPath(seed.v.RemnantPositions)
	type rangeKey struct {
		name string
		slot int
	}
	ranges := map[rangeKey][]Cell{}
	cellsFor := func(c CandidateRow) []Cell {
		key := rangeKey{c.Operator, c.Skill}
		if rel, ok := ranges[key]; ok {
			return rel
		}
		rel := solverSkillCells(c, roster)
		ranges[key] = rel
		return rel
	}
	aimBlock := func(c CandidateRow, pos [2]int) CandidateRow {
		c.Position = pos
		if dir, hits := bestPathFacing(cellsFor(c), pos, path); hits > 0 {
			c.Direction = dir
		}
		return c
	}
	type scoredAdd struct {
		cand  CandidateRow
		score float64
	}
	var pool []scoredAdd
	perOp := map[string]int{}
	needHealer := seed.v.OperatorDeaths >= 4
	for _, c := range baseCands {
		if usedOp[c.Operator] || usedPos[c.Position] {
			continue
		}
		r := roles[c.Operator]
		if r.IsVanguard {
			continue
		}
		if r.Profession == "MEDIC" && !needHealer {
			continue
		}
		sc := c.Dwell + float64(r.DeployCost)*0.2
		if !r.IsSupport && r.Profession != "MEDIC" {
			sc += 25.0
		} else if r.Profession == "MEDIC" {
			sc += 15.0
		}
		// Only unrestricted skills may bypass the path-facing check.
		if c.GlobalSkill > 0 && c.Skill == c.GlobalSkill && !r.IsVanguard && r.Profession != "MEDIC" {
			sc += 80.0
		}
		if len(path) > 0 && r.Profession != "MEDIC" && !(c.GlobalSkill > 0 && c.Skill == c.GlobalSkill) {
			dir, hits := bestPathFacing(cellsFor(c), c.Position, path)
			if hits == 0 {
				continue
			}
			c.Direction = dir
		}
		pool = append(pool, scoredAdd{cand: c, score: sc})
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].score > pool[j].score })
	var out []tacticalCandidate
	seenAdd := map[string]bool{}
	pushAdd := func(cand CandidateRow, label string) {
		if len(out) >= maxOut {
			return
		}
		k := fmt.Sprintf("%s@%d,%d:%s:s%d", cand.Operator, cand.Position[0], cand.Position[1], cand.Direction, cand.Skill)
		if seenAdd[k] {
			return
		}
		seenAdd[k] = true
		next := make([]CandidateRow, 0, len(seed.state)+1)
		next = append(next, seed.state...)
		next = append(next, cand)
		p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
		p.Title = fmt.Sprintf("%d 人（%s）", len(next), label)
		out = append(out, tacticalCandidate{label: label, state: next, plan: p})
	}

	// Each cluster gets a first choice before a second cell or blocker.
	topology := newStageTopology(st)
	legal := map[[2]int]bool{}
	for _, p := range topology.meleeSpots {
		legal[p] = !usedPos[p]
	}
	spots := remnantBlockSpots(seed.v.RemnantPositions, legal)
	var blockers []CandidateRow
	seenBlock := map[string]bool{}
	for _, c := range baseCands {
		r := roles[c.Operator]
		if usedOp[c.Operator] || seenBlock[c.Operator] || !r.IsMelee || r.IsFlagBearer || r.Block <= 0 {
			continue
		}
		seenBlock[c.Operator] = true
		blockers = append(blockers, c)
	}
	sort.SliceStable(blockers, func(i, j int) bool { return roles[blockers[i].Operator].Block > roles[blockers[j].Operator].Block })
	// A stationary target can need sustained normal attacks between global
	// skill activations. Try a ranged tile facing it outside melee reach.
	if len(spots) == 0 {
		for _, it := range pool {
			if it.cand.GlobalSkill > 0 && it.cand.Skill == it.cand.GlobalSkill {
				pushAdd(it.cand, "全图补刀")
				if len(out) >= min(2, maxOut) {
					break
				}
			}
		}
	}
	ranged := topology.rangedSpots
	for _, rp := range seed.v.RemnantPositions {
		if len(rp.Recent)+len(rp.Upcoming) > 0 || !rp.Invincible {
			continue
		}
		for _, it := range pool {
			c := it.cand
			if c.GlobalSkill <= 0 || c.GlobalSkill != c.Skill || roles[c.Operator].IsMelee {
				continue
			}
			basic := c
			basic.Skill = 0
			rel := cellsFor(basic)
			for _, pos := range ranged {
				if usedPos[pos] {
					continue
				}
				dir, hits := bestPathFacing(rel, pos, [][2]int{rp.Cell})
				if hits == 0 {
					continue
				}
				c.Position, c.Direction = pos, dir
				pushAdd(c, "残局定向火力")
			}
			break
		}
		break
	}
	// A single additional block cannot cover simultaneous stalled lanes.
	// Vary which lane gets the first deployment while keeping the strongest blocker first.
	if n := min(len(blockers), len(spots), 3); n >= 2 {
		for variant := 0; variant < n; variant++ {
			next := append([]CandidateRow(nil), seed.state...)
			for i, c := range blockers[:n] {
				j := i
				if i <= variant {
					j = variant - i
				}
				c = aimBlock(c, spots[j])
				next = append(next, c)
			}
			p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
			if len(out) < maxOut {
				out = append(out, tacticalCandidate{label: "多线阻挡", state: next, plan: p})
			}
		}
	}
	for _, c := range blockers {
		for _, pos := range spots {
			if len(out) >= maxOut {
				return out
			}
			c = aimBlock(c, pos)
			pushAdd(c, fmt.Sprintf("残局阻挡 +%s@%v", c.Operator, pos))
		}
	}

	for _, it := range pool {
		if len(out) >= maxOut {
			break
		}
		if perOp[it.cand.Operator] >= 2 {
			continue
		}
		perOp[it.cand.Operator]++
		pushAdd(it.cand, fmt.Sprintf("残局补刀 +%s@%v%s", it.cand.Operator, it.cand.Position, it.cand.Direction))
	}
	return out
}

func clonePlan(src core.PlayPlan) core.PlayPlan {
	p := src
	p.Deploys = append([]core.DeployOrder(nil), src.Deploys...)
	p.Retreats = append([]core.RetreatOrder(nil), src.Retreats...)
	p.Skills = append([]core.SkillOrder(nil), src.Skills...)
	p.DeviceSkills = append([]core.DeviceSkillOrder(nil), src.DeviceSkills...)
	p.EntityDeploys = append([]core.EntityDeployOrder(nil), src.EntityDeploys...)
	p.SkillStops = append([]core.SkillStopOrder(nil), src.SkillStops...)
	return p
}

func remnantBlockSpots(records []RemnantPosRecord, legal map[[2]int]bool) (out [][2]int) {
	var groups [][][2]int
	for _, r := range records {
		if !r.Invincible || r.IsFlying || r.Unblockable {
			continue
		}
		var choices [][2]int
		if legal[r.Cell] && math.Hypot(r.X-float64(r.Cell[0]), r.Y-float64(r.Cell[1])) <= positionTol {
			choices = append(choices, r.Cell)
		}
		// Intercept before entering persistent control. For mobile enemies
		// prefer the next crossing. A retreat can also free a frozen target.
		first, second := r.Upcoming, r.Recent
		if r.Frozen {
			first, second = second, first
		}
		for _, path := range [][][2]int{first, second} {
			for _, c := range path {
				if legal[c] && !slices.Contains(choices, c) {
					choices = append(choices, c)
					break
				}
			}
		}
		groups = append(groups, choices)
	}
	for rank := 0; rank < 3; rank++ {
		for _, g := range groups {
			if rank < len(g) && !slices.Contains(out, g[rank]) {
				out = append(out, g[rank])
			}
		}
	}
	return out
}

func medicRescueDrops(seed scoredState, roles map[string]opRoleInfo) []int {
	facts := extractVerdictFacts(seed.v)
	var drops []int
	add := func(i int) {
		if len(drops) < 2 && !slices.Contains(drops, i) {
			drops = append(drops, i)
		}
	}
	for _, rej := range seed.v.DeployRejected {
		op, _ := rej[1].(string)
		for i, c := range seed.state {
			if c.Operator == op {
				add(i)
			}
		}
	}
	for i, c := range seed.state {
		r := roles[c.Operator]
		dep, deployed := facts.lastDeployTime[c.Operator]
		death, died := facts.deathTime[c.Operator]
		if !r.IsVanguard && !r.WaveClear && deployed && died && death-dep <= 15 {
			add(i)
		}
	}
	fallback := -1
	for i := len(seed.state) - 1; i >= 0 && len(drops) < 2; i-- {
		r := roles[seed.state[i].Operator]
		if r.IsVanguard {
			continue
		}
		if fallback < 0 {
			fallback = i
		}
		if !r.WaveClear {
			add(i)
		}
	}
	if len(drops) == 0 && fallback >= 0 {
		add(fallback)
	}
	return drops
}

// An omitted squad limit keeps the original insertion-only behavior.
func buildMedicRescueCandidates(st *Stage, seed scoredState, pool *allyCoveragePool, roles map[string]opRoleInfo, roster *core.RosterRead, maxOps ...int) []tacticalCandidate {
	if st == nil || seed.v == nil || seed.v.OperatorDeaths < 3 || len(seed.state) < 2 || pool == nil || hasDeployedMedic(seed, roles) {
		return nil
	}
	if seed.v.Leaks == 0 && (seed.v.Won || seed.v.OperatorDeaths < 4) {
		return nil
	}
	drops := []int{-1} // spare squad slot
	if len(maxOps) > 0 && maxOps[0] > 0 && len(seed.state) >= maxOps[0] {
		drops = medicRescueDrops(seed, roles)
	}
	seen := map[string]bool{}
	var out []tacticalCandidate
	for _, drop := range drops {
		rem := seed
		if drop >= 0 {
			rem.state = slices.Delete(slices.Clone(seed.state), drop, drop+1)
		}
		usedOp := map[string]bool{}
		usedPos := map[[2]int]bool{}
		prefix := 0
		for i, c := range rem.state {
			usedOp[c.Operator] = true
			usedPos[c.Position] = true
			if i == prefix && roles[c.Operator].IsVanguard {
				prefix++
			}
		}
		at := 1
		if drop >= 0 {
			at = len(rem.state)
			for _, ev := range seed.v.Events {
				if ev.Kind == "death" && usedOp[eventOperatorName(ev.Who)] {
					at = slices.IndexFunc(rem.state, func(c CandidateRow) bool { return c.Operator == eventOperatorName(ev.Who) })
					break
				}
			}
			at = min(max(prefix, at), 3)
		}
		count := 0
		for _, h := range expandDeathDrivenHealers(rem, pool, usedOp, usedPos, 1, len(roles)) {
			if roles[h.Operator].Profession != "MEDIC" {
				continue
			}
			label := "前排急救"
			if drop >= 0 {
				label = "满编急救换入 " + h.Operator
			}
			for _, pos := range []int{at, min(2, len(rem.state))} {
				next := slices.Insert(slices.Clone(rem.state), pos, h)
				key := exactOrderSig(next)
				if seen[key] {
					continue
				}
				seen[key] = true
				plan := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
				out = append(out, tacticalCandidate{state: next, plan: plan, label: label})
			}
			count++
			if drop >= 0 && count == 2 {
				break
			}
		}
	}
	return out
}
