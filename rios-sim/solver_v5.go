package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"

	"rios-sim/core"
)

// solver_v5.go：面向现代高难关（高压暴毙 / 延迟交互 / 技能轴对齐）的解算器 v5 增强。
//
// 核心机制（基于 10 关分层锁阵容基线的真实失败归因）：
//   1. selectDiverseBeamV5：浅层（depth <= 2）独立保护先锋开局槽与低阵亡长存槽，
//      防止产费/治疗先手因前期 0 击杀被短视剪枝洗光；
//   2. expandDepthStatesV5：当残局出现干员阵亡时，阵亡驱动补入的医疗/重装位不仅追加队尾，
//      还前插到首位阵亡干员之前，打破「追加顺序＝部署顺序」死锁；
//   3. refineWithV5LNS：在静态 Beam 未达 3★ 时执行最多 3 轮递增局部邻域搜索（并行 + 首个 3★ 早停）：
//        - 邻域 A：部署顺序重排（先锋前置、医疗/重装前移到首亡前、相邻交换）
//        - 邻域 B：故障驱动 1-opt 换位 / 换朝向 / 换技能（覆盖阵亡格位与高危漏怪线）
//        - 邻域 C：事件驱动手动技能轴对齐（将大招对齐到首漏 / 首亡前高压窗口）
//        - 邻域 D：保留 v3 条件撤退与再部署拦截

// selectDiverseBeamV5 在 selectSurvivalDiverseBeam 基础上增加浅层独立先锋开局槽与长存稳健槽。
func selectDiverseBeamV5(uniq []scoredState, beam int, roles map[string]opRoleInfo) []scoredState {
	selected := selectSurvivalDiverseBeam(uniq, beam, roles)
	if len(selected) == 0 || len(uniq) <= len(selected) || beam < 3 {
		return selected
	}
	inSelected := make(map[string]bool, len(selected))
	for _, s := range selected {
		inSelected[stateOrderAwareDedupeKey(s.state)] = true
	}

	// 1) 浅层（depth <= 2）独立先锋开局保护：若候选里有先锋但 Beam 里无先锋开局，保留最佳先锋开局
	depth := len(selected[0].state)
	if depth <= 2 && beam >= 4 {
		hasVanguardHead := false
		for _, s := range selected {
			if len(s.state) > 0 && roles[s.state[0].Operator].IsVanguard {
				hasVanguardHead = true
				break
			}
		}
		if !hasVanguardHead {
			slotIdx := beam - 1
			if selected[beam-1].v != nil && selected[0].v != nil && selected[beam-1].v.OperatorDeaths < selected[0].v.OperatorDeaths {
				slotIdx = beam - 2
			}
			if starsOf(selected[slotIdx].v) < 3 {
				for _, cand := range uniq[beam:] {
					if len(cand.state) > 0 && roles[cand.state[0].Operator].IsVanguard {
						k := stateOrderAwareDedupeKey(cand.state)
						if !inSelected[k] {
							selected[slotIdx] = cand
							inSelected[k] = true
							break
						}
					}
				}
			}
		}
	}

	// 2) 长存稳健槽：当头部全部 0 星且生命归零并伴有阵亡时，保留一个「阵亡更少且撑得更久」的分支
	allCollapsed := true
	bestElapsed := 0.0
	minDeaths := math.MaxInt32
	for _, s := range selected {
		if s.v == nil || starsOf(s.v) > 0 || s.v.Life > 0 {
			allCollapsed = false
			break
		}
		if s.v.Elapsed > bestElapsed {
			bestElapsed = s.v.Elapsed
		}
		if s.v.OperatorDeaths < minDeaths {
			minDeaths = s.v.OperatorDeaths
		}
	}
	if allCollapsed && minDeaths > 0 && beam >= 4 {
		bestIdx := -1
		bestSurvScore := -1.0
		for i := beam; i < len(uniq); i++ {
			cand := uniq[i]
			if cand.v == nil || inSelected[stateOrderAwareDedupeKey(cand.state)] {
				continue
			}
			if cand.v.OperatorDeaths < minDeaths && cand.v.Elapsed >= bestElapsed*0.85 {
				score := cand.v.Elapsed - float64(cand.v.OperatorDeaths)*15.0 + float64(cand.v.Kills)*1.5
				if score > bestSurvScore {
					bestSurvScore = score
					bestIdx = i
				}
			}
		}
		if bestIdx >= 0 && starsOf(selected[beam-2].v) < 3 {
			selected[beam-2] = uniq[bestIdx]
		}
	}

	return selected
}

// firstDeathOpIndex 返回 seed.state 中最早阵亡的干员下标；无阵亡返回 -1。
func firstDeathOpIndex(seed scoredState) int {
	if seed.v == nil || seed.v.OperatorDeaths == 0 {
		return -1
	}
	facts := extractVerdictFacts(seed.v)
	earliestIdx := -1
	earliestT := math.MaxFloat64
	for i, c := range seed.state {
		if dt, ok := facts.deathTime[c.Operator]; ok && dt < earliestT {
			earliestT = dt
			earliestIdx = i
		}
	}
	return earliestIdx
}

// expandDepthStatesV5 在 expandDepthStatesWithHealers 基础上，对阵亡驱动补入的医疗/保活位
// 额外尝试前插到首位阵亡干员之前，确保治疗/盾牌能在脆皮阵亡前落地。
func expandDepthStatesV5(
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
) ([][]CandidateRow, int) {
	states, tried := expandDepthStatesWithHealers(seeds, baseCands, fallbackCands, roles, altSkills, allyPool)
	if allyPool == nil || len(seeds) == 0 {
		return states, tried
	}
	seenExact := make(map[string]bool, len(states))
	sigOf := func(seq []CandidateRow) string {
		var sb strings.Builder
		for i, c := range seq {
			if i > 0 {
				sb.WriteByte('|')
			}
			fmt.Fprintf(&sb, "%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		}
		return sb.String()
	}
	for _, st := range states {
		seenExact[sigOf(st)] = true
	}

	for _, seedWrap := range seeds {
		deathIdx := firstDeathOpIndex(seedWrap)
		if deathIdx < 0 {
			continue
		}
		seed := seedWrap.state
		usedOp := make(map[string]bool, len(seed))
		usedPos := make(map[[2]int]bool, len(seed))
		for _, c := range seed {
			usedOp[c.Operator] = true
			usedPos[c.Position] = true
		}
		healers := expandDeathDrivenHealers(seedWrap, allyPool, usedOp, usedPos, 2, 4)
		for _, h := range healers {
			// 插入在首位阵亡干员之前（或第 1 位，若已有先锋在第 0 位则保留先锋在第 0 位）
			insertAt := deathIdx
			if insertAt == 0 && len(seed) > 0 && roles[seed[0].Operator].IsVanguard {
				insertAt = 1
			}
			if insertAt >= len(seed) {
				continue
			}
			next := make([]CandidateRow, 0, len(seed)+1)
			next = append(next, seed[:insertAt]...)
			next = append(next, h)
			next = append(next, seed[insertAt:]...)
			k := sigOf(next)
			if seenExact[k] {
				continue
			}
			seenExact[k] = true
			tried++
			states = append(states, next)
		}
	}
	return states, tried
}

func exactOrderSig(seq []CandidateRow) string {
	var sb strings.Builder
	for i, c := range seq {
		if i > 0 {
			sb.WriteByte('|')
		}
		fmt.Fprintf(&sb, "%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
	}
	return sb.String()
}

// buildOrderSwapCandidates 针对单个残局种子生成部署顺序重排候选（不改变阵容与站位）。
func buildOrderSwapCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	n := len(seed.state)
	if n < 2 {
		return nil
	}
	var out []tacticalCandidate
	seen := map[string]bool{}
	pushPerm := func(label string, perm []CandidateRow) {
		if len(out) >= maxOut {
			return
		}
		sig := exactOrderSig(perm)
		if seen[sig] {
			return
		}
		seen[sig] = true
		p := planFromState(st.LevelID, perm, roster)
		p.Title = fmt.Sprintf("%d 人（%s）", len(perm), label)
		out = append(out, tacticalCandidate{label: label, state: perm, plan: p})
	}
	seen[exactOrderSig(seed.state)] = true

	// 1) 将队内先锋前移至第 0 位
	for i := 1; i < n; i++ {
		if roles[seed.state[i].Operator].IsVanguard {
			perm := make([]CandidateRow, 0, n)
			perm = append(perm, seed.state[i])
			perm = append(perm, seed.state[:i]...)
			perm = append(perm, seed.state[i+1:]...)
			pushPerm(fmt.Sprintf("先锋 %s 前置首位", seed.state[i].Operator), perm)
		}
	}

	// 2) 若存在干员阵亡，将排在首亡之后的医疗/重装前移至首亡之前
	deathIdx := firstDeathOpIndex(seed)
	if deathIdx >= 0 {
		for i := deathIdx + 1; i < n; i++ {
			r := roles[seed.state[i].Operator]
			if r.Profession == "MEDIC" || r.Profession == "TANK" || r.IsSupport {
				targetPos := deathIdx
				if targetPos == 0 && roles[seed.state[0].Operator].IsVanguard {
					targetPos = 1
				}
				if i > targetPos {
					perm := make([]CandidateRow, 0, n)
					perm = append(perm, seed.state[:targetPos]...)
					perm = append(perm, seed.state[i])
					perm = append(perm, seed.state[targetPos:i]...)
					perm = append(perm, seed.state[i+1:]...)
					pushPerm(fmt.Sprintf("保活位 %s 前移至 #%d", seed.state[i].Operator, targetPos+1), perm)
				}
			}
		}
		// 若首亡干员本身排得太靠前（还没盾/奶就下），尝试将其后移 1~2 位
		if deathIdx+1 < n {
			perm := append([]CandidateRow(nil), seed.state...)
			perm[deathIdx], perm[deathIdx+1] = perm[deathIdx+1], perm[deathIdx]
			pushPerm(fmt.Sprintf("阵亡位 %s 后移", seed.state[deathIdx].Operator), perm)
		}
	}

	// 3) 通用相邻交换（2-swap），释放费用节奏与仇恨吸收顺序
	for i := 0; i+1 < n && len(out) < maxOut; i++ {
		perm := append([]CandidateRow(nil), seed.state...)
		perm[i], perm[i+1] = perm[i+1], perm[i]
		pushPerm(fmt.Sprintf("交换 %s↔%s", seed.state[i].Operator, seed.state[i+1].Operator), perm)
	}
	return out
}

// buildOneOptLNSCandidates 固定其余队友，替换单名干员的站位/朝向/技能槽。
// 优先替换阵亡干员、医疗保活位（从 allyPool 选覆盖最多队友的朝向）、以及高费核心输出位。
func buildOneOptLNSCandidates(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	n := len(seed.state)
	if n == 0 || seed.v == nil {
		return nil
	}
	facts := extractVerdictFacts(seed.v)

	// 按优先级排定待替换的干员下标：阵亡干员 > 医疗/重装 > 其余干员
	idxs := make([]int, n)
	for i := range idxs {
		idxs[i] = i
	}
	sort.SliceStable(idxs, func(a, b int) bool {
		ia, ib := idxs[a], idxs[b]
		opA, opB := seed.state[ia].Operator, seed.state[ib].Operator
		_, diedA := facts.deathTime[opA]
		_, diedB := facts.deathTime[opB]
		if diedA != diedB {
			return diedA
		}
		supA := roles[opA].Profession == "MEDIC" || roles[opA].Profession == "TANK"
		supB := roles[opB].Profession == "MEDIC" || roles[opB].Profession == "TANK"
		if supA != supB {
			return supA
		}
		return roles[opA].DeployCost > roles[opB].DeployCost
	})

	// 汇总每名干员的备选站位/朝向（base + fallback + allyPool）
	byOp := map[string][]CandidateRow{}
	seenCand := map[string]bool{}
	addCand := func(c CandidateRow) {
		k := fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		if seenCand[k] {
			return
		}
		seenCand[k] = true
		byOp[c.Operator] = append(byOp[c.Operator], c)
	}
	for _, c := range baseCands {
		addCand(c)
	}
	for _, c := range fallbackCands {
		addCand(c)
	}
	if allyPool != nil {
		// 对每个干员在 allyPool 中按覆盖当前队友数排序，取 Top-4
		teamPos := make([][2]int, 0, n)
		for _, c := range seed.state {
			teamPos = append(teamPos, c.Position)
		}
		type scoredAlly struct {
			cand  CandidateRow
			score int
		}
		allyByOp := map[string][]scoredAlly{}
		for _, e := range allyPool.entries {
			cov := 0
			for _, tp := range teamPos {
				if e.coverSet[tp] {
					cov++
				}
			}
			if cov > 0 {
				allyByOp[e.cand.Operator] = append(allyByOp[e.cand.Operator], scoredAlly{
					cand:  e.cand,
					score: cov*100 + e.allyTiles,
				})
			}
		}
		for op, list := range allyByOp {
			sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
			for i := 0; i < len(list) && i < 4; i++ {
				_ = op
				addCand(list[i].cand)
			}
		}
	}

	var out []tacticalCandidate
	seenState := map[string]bool{exactOrderSig(seed.state): true}
	for _, idx := range idxs {
		if len(out) >= maxOut {
			break
		}
		cur := seed.state[idx]
		usedPos := make(map[[2]int]bool, n-1)
		for j, c := range seed.state {
			if j != idx {
				usedPos[c.Position] = true
			}
		}

		// A) 切换技能槽（同位换技能）
		for _, alt := range altSkills[cur.Operator] {
			if len(out) >= maxOut {
				break
			}
			if alt.Skill == cur.Skill {
				continue
			}
			next := append([]CandidateRow(nil), seed.state...)
			next[idx].Skill = alt.Skill
			next[idx].Mastery = alt.Mastery
			next[idx].SkillLevel = alt.SkillLevel
			k := exactOrderSig(next)
			if seenState[k] {
				continue
			}
			seenState[k] = true
			p := planFromState(st.LevelID, next, roster)
			label := fmt.Sprintf("1-opt %s 切技能 S%d", cur.Operator, alt.Skill)
			p.Title = fmt.Sprintf("%d 人（%s）", n, label)
			out = append(out, tacticalCandidate{label: label, state: next, plan: p})
		}

		// B) 切换站位/朝向（每位干员最多试 3 个备选位）
		triedPos := 0
		for _, cand := range byOp[cur.Operator] {
			if len(out) >= maxOut || triedPos >= 3 {
				break
			}
			if usedPos[cand.Position] {
				continue
			}
			if cand.Position == cur.Position && cand.Direction == cur.Direction && cand.Skill == cur.Skill {
				continue
			}
			next := append([]CandidateRow(nil), seed.state...)
			next[idx] = cand
			k := exactOrderSig(next)
			if seenState[k] {
				continue
			}
			seenState[k] = true
			p := planFromState(st.LevelID, next, roster)
			label := fmt.Sprintf("1-opt %s -> %v%s", cur.Operator, cand.Position, cand.Direction)
			p.Title = fmt.Sprintf("%d 人（%s）", n, label)
			out = append(out, tacticalCandidate{label: label, state: next, plan: p})
			triedPos++
		}
	}
	return out
}

// buildManualSkillTimingCandidates 基于首漏/首亡危机时刻，尝试将核心干员改为手动开技并对齐爆发窗口。
func buildManualSkillTimingCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	if seed.v == nil || len(seed.state) == 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	crisisTimes := make([]float64, 0, 3)
	if facts.firstLeakTime > 12.0 {
		crisisTimes = append(crisisTimes, facts.firstLeakTime)
	}
	earliestDeath := math.MaxFloat64
	for _, dt := range facts.deathTime {
		if dt > 12.0 && dt < earliestDeath {
			earliestDeath = dt
		}
	}
	if earliestDeath < math.MaxFloat64 {
		dup := false
		for _, ct := range crisisTimes {
			if math.Abs(ct-earliestDeath) < 4.0 {
				dup = true
				break
			}
		}
		if !dup {
			crisisTimes = append(crisisTimes, earliestDeath)
		}
	}
	if len(crisisTimes) == 0 {
		return nil
	}

	basePlan := planFromState(st.LevelID, seed.state, roster)
	if seed.plan != nil {
		basePlan = *seed.plan
	}

	// 优先选择核心输出/控制/治疗干员（跳过产费先锋，先锋保持自动回费）
	var candOps []int
	for i, c := range seed.state {
		if c.Skill <= 0 || roles[c.Operator].IsVanguard {
			continue
		}
		candOps = append(candOps, i)
	}
	// 高费核心通常携带关键爆发技能，优先尝试
	sort.SliceStable(candOps, func(a, b int) bool {
		return roles[seed.state[candOps[a]].Operator].DeployCost > roles[seed.state[candOps[b]].Operator].DeployCost
	})

	var out []tacticalCandidate
	leads := []float64{4.0, 9.0}
	for _, opIdx := range candOps {
		if len(out) >= maxOut {
			break
		}
		c := seed.state[opIdx]
		depT := facts.deployTime[c.Operator]
		for _, ct := range crisisTimes {
			for _, lead := range leads {
				if len(out) >= maxOut {
					break
				}
				tFire := math.Round((ct-lead)*10) / 10
				if tFire < depT+6.0 {
					continue
				}
				if dt, died := facts.deathTime[c.Operator]; died && tFire >= dt-0.5 {
					continue
				}
				p := basePlan
				p.Deploys = append([]core.DeployOrder(nil), basePlan.Deploys...)
				if opIdx < len(p.Deploys) {
					p.Deploys[opIdx].AutoSkill = false
				}
				p.Skills = append([]core.SkillOrder(nil), basePlan.Skills...)
				p.Skills = append(p.Skills, core.SkillOrder{
					Operator: c.Operator,
					Time:     tFire,
					Slot:     c.Skill,
				})
				label := fmt.Sprintf("手动开技 %s S%d @%.1fs", c.Operator, c.Skill, tFire)
				p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
				out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
			}
		}
	}
	return out
}

func planCacheSignature(p core.PlayPlan) string {
	b, err := json.Marshal(struct {
		D []core.DeployOrder  `json:"d"`
		R []core.RetreatOrder `json:"r"`
		S []core.SkillOrder   `json:"s"`
	}{D: p.Deploys, R: p.Retreats, S: p.Skills})
	if err != nil {
		return ""
	}
	return string(b)
}

// refineWithV5LNS 执行最多 3 轮递增局部邻域搜索（顺序重排 + 1-opt 换位/换技 + 手动技能轴 + 撤退再部署）。
// 每轮并行求值并复用去重缓存，首个 3★ 立即早停，无严格提升即提前收敛。
func refineWithV5LNS(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
) (*scoredState, int, string) {
	if len(seeds) == 0 {
		return nil, 0, ""
	}
	best := seeds[0]
	bestLabel := ""
	totalEvals := 0
	seenPlans := make(map[string]bool, 128)
	for _, s := range seeds {
		if s.plan != nil {
			seenPlans[planCacheSignature(*s.plan)] = true
		}
	}

	const maxRounds = 3
	const maxPerRound = 44

	curSeeds := seeds
	if len(curSeeds) > 2 {
		curSeeds = curSeeds[:2]
	}

	for round := 0; round < maxRounds; round++ {
		if parent.Err() != nil {
			break
		}
		var batch []tacticalCandidate
		addBatch := func(items []tacticalCandidate) {
			for _, it := range items {
				if len(batch) >= maxPerRound {
					return
				}
				sig := planCacheSignature(it.plan)
				if sig != "" && seenPlans[sig] {
					continue
				}
				if sig != "" {
					seenPlans[sig] = true
				}
				batch = append(batch, it)
			}
		}

		for idx, sd := range curSeeds {
			orderQuota, optQuota, skillQuota, tactQuota := 12, 14, 10, 8
			if idx > 0 {
				orderQuota, optQuota, skillQuota, tactQuota = 4, 6, 4, 4
			}
			addBatch(buildOrderSwapCandidates(st, sd, roles, roster, orderQuota))
			addBatch(buildOneOptLNSCandidates(st, sd, baseCands, fallbackCands, roles, altSkills, allyPool, roster, optQuota))
			addBatch(buildManualSkillTimingCandidates(st, sd, roles, roster, skillQuota))
			addBatch(buildTacticalRefinements(st, sd, baseCands, fallbackCands, roles, respawnByOp, roster, tactQuota))
		}
		if len(batch) == 0 {
			break
		}

		ctx, cancel := context.WithCancel(parent)
		type resItem struct {
			cand tacticalCandidate
			plan *core.PlayPlan
			v    *Verdict
			err  error
		}
		outc := make(chan resItem, len(batch))
		jobs := make(chan int, len(batch))
		workers := runtime.NumCPU()
		if workers < 1 {
			workers = 1
		}
		if workers > len(batch) {
			workers = len(batch)
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					if ctx.Err() != nil {
						return
					}
					c := batch[i]
					p, v, _, err := evalPlan(ctx, c.plan)
					outc <- resItem{cand: c, plan: p, v: v, err: err}
				}
			}()
		}
		go func() {
			defer close(jobs)
			for i := range batch {
				select {
				case <-ctx.Done():
					return
				case jobs <- i:
				}
			}
		}()
		go func() {
			wg.Wait()
			close(outc)
		}()

		improved := false
		for r := range outc {
			if r.err != nil || r.v == nil {
				continue
			}
			totalEvals++
			sc := scoredState{
				key:   rankOf(r.v),
				state: r.cand.state,
				plan:  r.plan,
				v:     r.v,
			}
			if sc.key.better(best.key) {
				best = sc
				bestLabel = r.cand.label
				improved = true
				if starsOf(r.v) == 3 {
					cancel()
				}
			}
		}
		cancel()

		if starsOf(best.v) == 3 {
			return &best, totalEvals, bestLabel
		}
		if !improved {
			break
		}
		curSeeds = []scoredState{best}
	}

	if bestLabel == "" {
		return nil, totalEvals, ""
	}
	return &best, totalEvals, bestLabel
}
