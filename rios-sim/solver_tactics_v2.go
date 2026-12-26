package main

import (
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
)

// solver_tactics_v2.go 实现算法项 2 的高难战术精修算子（LNS 阶段）：
//   1. buildCrisisRetreatSaveCandidates: 阵亡前主动撤退保活（回收费用+提前进冷却）+ 冷却后再部署回原位或奶位；
//   2. buildLeakRouteFastDropCandidates: 快活/已完成产费的先锋撤退后空降首漏路线拦截格（含鉴谍/切精英）；
//   3. buildCoordinatedBurstAndHealSkillCandidates: 双核输出齐射爆发技能轴（对齐首漏前 8~12s）+ 医疗/奶盾提前开技保活（对齐首亡前 4~6s）。

func buildV2AdvancedTacticalCandidates(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	if st == nil || seed.v == nil || len(seed.state) == 0 || maxOut <= 0 {
		return nil
	}
	out := make([]tacticalCandidate, 0, maxOut)
	seen := make(map[string]bool, maxOut*2)
	push := func(tc tacticalCandidate) {
		if len(out) >= maxOut {
			return
		}
		if err := tc.plan.Validate(); err != nil {
			return
		}
		sig := planCacheSignature(tc.plan)
		if sig == "" || seen[sig] {
			return
		}
		seen[sig] = true
		out = append(out, tc)
	}

	// 0) 残局超时补刀/保活（满血或尚有余命但剩站桩/高血 Boss 拖到超时）：追加未上场高输出或医疗补位
	if seed.v.TimedOut && seed.v.Life > 0 && len(seed.v.Remnants) > 0 && len(baseCands) > 0 {
		for _, tc := range buildRemnantFinisherCandidates(st, seed, baseCands, roles, roster, 6) {
			push(tc)
		}
	}

	// 1) 双核联合爆发技能轴 + 医疗/奶盾提前开技保活
	qBurst := maxOut / 3
	if qBurst < 3 {
		qBurst = 3
	}
	for _, tc := range buildCoordinatedBurstAndHealSkillCandidates(st, seed, roles, roster, qBurst) {
		push(tc)
	}

	// 2) 危机前主动撤退保活 + 再部署
	qSave := maxOut / 3
	if qSave < 2 {
		qSave = 2
	}
	for _, tc := range buildCrisisRetreatSaveCandidates(st, seed, roles, allyPool, respawnByOp, roster, qSave) {
		push(tc)
	}

	// 3) 快活 / 先锋漏怪路线空降拦截
	rem := maxOut - len(out)
	if rem > 0 {
		for _, tc := range buildLeakRouteFastDropCandidates(st, seed, roles, leakIdx, respawnByOp, roster, rem) {
			push(tc)
		}
	}
	return out
}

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
			depT, ok := facts.deployTime[c.Operator]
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
			d1, d2 := facts.deployTime[c1.Operator], facts.deployTime[c2.Operator]
			for _, lead := range []float64{8.0, 12.0} {
				if len(out) >= maxOut {
					break
				}
				fireT := math.Round((facts.firstLeakTime-lead)*10) / 10
				if fireT < math.Max(d1, d2)+4.0 {
					continue
				}
				p := clonePlan(basePlan)
				p.Deploys[i1].AutoSkill = false
				p.Deploys[i2].AutoSkill = false
				p.Skills = append(p.Skills,
					core.SkillOrder{Operator: c1.Operator, Time: fireT, Slot: c1.Skill},
					core.SkillOrder{Operator: c2.Operator, Time: fireT, Slot: c2.Skill},
				)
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
		for i, c := range seed.state {
			if len(out) >= maxOut {
				break
			}
			r := roles[c.Operator]
			if c.Skill <= 0 || (r.Profession != "MEDIC" && r.Profession != "TANK") {
				continue
			}
			depT, ok := facts.deployTime[c.Operator]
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
				p.Deploys[i].AutoSkill = false
				p.Skills = append(p.Skills, core.SkillOrder{Operator: c.Operator, Time: fireT, Slot: c.Skill})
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

	// 按阵亡时间从早到晚处理
	type victim struct {
		idx    int
		deathT float64
	}
	var victims []victim
	for i, c := range seed.state {
		if dt, died := facts.deathTime[c.Operator]; died && dt > 6.0 {
			depT := facts.deployTime[c.Operator]
			if dt > depT+4.0 {
				victims = append(victims, victim{idx: i, deathT: dt})
			}
		}
	}
	sort.SliceStable(victims, func(i, j int) bool { return victims[i].deathT < victims[j].deathT })

	for _, vc := range victims {
		if len(out) >= maxOut {
			break
		}
		c := seed.state[vc.idx]
		retreatT := math.Round((vc.deathT-2.0)*10) / 10
		if retreatT <= facts.deployTime[c.Operator]+1.0 {
			continue
		}
		respawn := respawnByOp[c.Operator]
		if respawn <= 0 {
			respawn = 70.0
		}
		redeployT := math.Round((retreatT+respawn+1.0)*10) / 10

		// 方案 1：撤退保活 + 冷却后原位再部署
		p := clonePlan(basePlan)
		p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: c.Operator, Time: retreatT})
		tCopy := redeployT
		p.Deploys = append(p.Deploys, deployOrderFromCand(c, byName, &tCopy))
		label := fmt.Sprintf("预撤退保活 %s@%.1fs->%.1fs", c.Operator, retreatT, redeployT)
		p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
		out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
	}
	return out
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
	maxOut int,
) []tacticalCandidate {
	if seed.v == nil || seed.v.Leaks == 0 || leakIdx == nil || len(seed.state) == 0 || maxOut <= 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	leakTime, _ := firstLeakInfo(seed.v)
	if leakTime <= 8.0 {
		return nil
	}
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	usedPos := make(map[[2]int]bool, len(seed.state))
	for _, c := range seed.state {
		usedPos[c.Position] = true
	}
	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)
	var out []tacticalCandidate

	for _, c := range seed.state {
		if len(out) >= maxOut {
			break
		}
		respawn := respawnByOp[c.Operator]
		isFast := respawn > 0 && respawn <= 25.0
		isVG := roles[c.Operator].IsVanguard
		if !isFast && !isVG {
			continue
		}
		if respawn <= 0 {
			respawn = 70.0
		}
		depT, ok := facts.deployTime[c.Operator]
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
			p.Deploys = append(p.Deploys, deployOrderFromCand(drop, byName, &tCopy))
			label := fmt.Sprintf("空降拦截 %s@%.1fs->%v", c.Operator, redeployT, drop.Position)
			p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
			out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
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
		// 全图/超远技能核心（如望 S3 安全角落位，虽然普攻 Dwell 为 0）天生是站桩残局 Boss 的最优收尾手
		if c.Dwell == 0 && c.Skill == 3 && !r.IsVanguard && r.Profession != "MEDIC" {
			sc += 80.0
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

	// 优先处理停滞的无敌可阻挡残兵（如未显形密探）：在残兵停滞格或紧邻上游地面格投放未上场地面阻挡干员
	var invincCells [][2]int
	seenInvCell := map[[2]int]bool{}
	for _, rp := range seed.v.RemnantPositions {
		if rp.Invincible && !rp.Unblockable && !rp.IsFlying && !seenInvCell[rp.Cell] {
			seenInvCell[rp.Cell] = true
			invincCells = append(invincCells, rp.Cell)
		}
	}
	if len(invincCells) > 0 {
		meleeSpots := st.Map.MeleeSpots()
		type nearSpot struct {
			pos  [2]int
			dist int
		}
		var spots []nearSpot
		seenSpot := map[[2]int]bool{}
		for _, sp := range meleeSpots {
			pos := [2]int{sp[0], sp[1]}
			if usedPos[pos] || seenSpot[pos] {
				continue
			}
			bestDist := 999
			for _, ic := range invincCells {
				dx := pos[0] - ic[0]
				if dx < 0 {
					dx = -dx
				}
				dy := pos[1] - ic[1]
				if dy < 0 {
					dy = -dy
				}
				if d := dx + dy; d < bestDist {
					bestDist = d
				}
			}
			if bestDist <= 2 {
				seenSpot[pos] = true
				spots = append(spots, nearSpot{pos: pos, dist: bestDist})
			}
		}
		// 优先紧邻上游格（dist==1 避免边界 positionTol=0.35 挡空），其次本格（dist==0）与 2 格内
		sort.SliceStable(spots, func(i, j int) bool {
			rank := func(d int) int {
				if d == 1 {
					return 0
				}
				if d == 0 {
					return 1
				}
				return d
			}
			return rank(spots[i].dist) < rank(spots[j].dist)
		})
		// 挑选未上场的地面阻挡干员模板（重装 > 近卫 > 非执旗先锋/特种）
		var blockers []CandidateRow
		seenBlkOp := map[string]bool{}
		for _, c := range baseCands {
			if usedOp[c.Operator] || seenBlkOp[c.Operator] {
				continue
			}
			r := roles[c.Operator]
			if !r.IsMelee || r.IsFlagBearer {
				continue
			}
			seenBlkOp[c.Operator] = true
			blockers = append(blockers, c)
		}
		sort.SliceStable(blockers, func(i, j int) bool {
			pri := func(op string) int {
				switch roles[op].Profession {
				case "TANK":
					return 3
				case "WARRIOR":
					return 2
				default:
					return 1
				}
			}
			return pri(blockers[i].Operator) > pri(blockers[j].Operator)
		})
		// 按停滞簇的相邻格均匀遍历（先覆盖所有 dist==1 的紧邻格，避免只试到第一个格就跳过其他方向/簇）
		maxInvincOut := maxOut - 2
		if maxInvincOut < 4 {
			maxInvincOut = maxOut
		}
		for _, sp := range spots {
			if len(out) >= maxInvincOut {
				break
			}
			for bi, blk := range blockers {
				if len(out) >= maxInvincOut {
					break
				}
				// 每个停滞邻格优先用主力重装（前 2 名）试探，避免单一干员占满所有槽
				if bi >= 2 {
					break
				}
				cCopy := blk
				cCopy.Position = sp.pos
				cCopy.Direction = "Up"
				pushAdd(cCopy, fmt.Sprintf("残局鉴谍阻挡 +%s@%v", cCopy.Operator, cCopy.Position))
			}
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
	p.EntityDeploys = append([]core.EntityDeployOrder(nil), src.EntityDeploys...)
	p.SkillStops = append([]core.SkillStopOrder(nil), src.SkillStops...)
	return p
}
