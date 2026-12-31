package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"rios-sim/core"
)

// --- Verdict Facts and Tactical Candidates ---

type tacticalCandidate struct {
	label string
	state []CandidateRow
	plan  core.PlayPlan
}

type verdictTimelineFacts struct {
	// Opening order uses the first stint. Death and return timing use the latest.
	lastDeployTime       map[string]float64
	firstDeployTime      map[string]float64
	deathTime            map[string]float64
	firstLeakTime        float64
	firstLimitRejectTime float64
	hasCostDenied        bool
}

func eventOperatorName(who string) string {
	if i := strings.Index(who, "（"); i >= 0 {
		who = who[:i]
	}
	if i := strings.IndexByte(who, '('); i >= 0 {
		who = who[:i]
	}
	return strings.TrimSpace(who)
}

func extractVerdictFacts(v *Verdict) verdictTimelineFacts {
	f := verdictTimelineFacts{
		lastDeployTime:  map[string]float64{},
		firstDeployTime: map[string]float64{},
		deathTime:       map[string]float64{},
	}
	if v == nil {
		return f
	}
	for _, ev := range v.Events {
		name := eventOperatorName(ev.Who)
		if name == "" {
			continue
		}
		switch ev.Kind {
		case "deploy":
			if _, seen := f.firstDeployTime[name]; !seen {
				f.firstDeployTime[name] = ev.T
			}
			f.lastDeployTime[name] = ev.T
			delete(f.deathTime, name)
		case "death":
			f.deathTime[name] = ev.T
		}
	}
	for _, lk := range v.LeakEvents {
		if len(lk) == 0 {
			continue
		}
		if t, ok := numOf(lk[0]); ok && t > 0 {
			if f.firstLeakTime == 0 || t < f.firstLeakTime {
				f.firstLeakTime = t
			}
		}
	}
	for _, rej := range v.DeployRejected {
		if len(rej) < 3 {
			continue
		}
		reason := fmt.Sprint(rej[2])
		if strings.Contains(reason, "上限") || strings.Contains(strings.ToLower(reason), "limit") {
			if t, ok := numOf(rej[0]); ok && t > 0 {
				if f.firstLimitRejectTime == 0 || t < f.firstLimitRejectTime {
					f.firstLimitRejectTime = t
				}
			}
		}
	}
	f.hasCostDenied = len(v.CostDenied) > 0
	return f
}

func deployOrderFromCand(c CandidateRow, byName map[string]core.RosterEntry, explicitTime *float64) core.DeployOrder {
	d := core.DeployOrder{
		Operator:  c.Operator,
		Position:  c.Position,
		Direction: c.Direction,
		Skill:     c.Skill,
		Mastery:   c.Mastery,
		Time:      explicitTime,
		AutoSkill: true,
	}
	if c.SkillLevel != 0 {
		v := c.SkillLevel
		d.SkillLevel = &v
		d.MasterySet = true
	}
	if e, ok := byName[c.Operator]; ok {
		if e.Elite != 0 || e.Level != 0 {
			elite, level := e.Elite, e.Level
			d.Elite, d.Level = &elite, &level
		}
		if e.Potential != 0 {
			v := e.Potential
			d.Potential = &v
		}
		d.Trust = e.Trust
		if e.Module != nil {
			d.Module = e.Module
		}
		if e.ModuleLevel != 0 {
			v := e.ModuleLevel
			d.ModuleLevel = &v
		}
	}
	return d
}

// buildTacticalRefinements 根据未达 3★ 的残局判决事件，生成有根据的条件撤退与再部署方案：
//   - 策略 A：先锋到点撤退（释放部署上限 / 回收费用），并在触及部署上限时补入高价值核心位；
//   - 策略 B：快活干员（再部署冷却 ≤ 25s）或已阵亡干员在漏怪窗口前撤退/再部署至空余拦截位。
func buildTacticalRefinements(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	maxPerSeed int,
) []tacticalCandidate {
	if seed.v == nil || len(seed.state) == 0 {
		return nil
	}
	if maxPerSeed <= 0 {
		maxPerSeed = 16
	}
	respawnByOp = seed.v.cooldowns(respawnByOp)
	facts := extractVerdictFacts(seed.v)
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}

	usedOp := make(map[string]bool, len(seed.state))
	usedPos := make(map[[2]int]bool, len(seed.state))
	for _, c := range seed.state {
		usedOp[c.Operator] = true
		usedPos[c.Position] = true
	}

	// 汇总每个干员在 base + fallback 中的备选格位（排除已占格）
	altPosByOp := map[string][]CandidateRow{}
	seenAlt := map[string]bool{}
	for _, pool := range [][]CandidateRow{baseCands, fallbackCands} {
		for _, c := range pool {
			if usedPos[c.Position] {
				continue
			}
			k := fmt.Sprintf("%s@%d,%d:%s", c.Operator, c.Position[0], c.Position[1], c.Direction)
			if seenAlt[k] {
				continue
			}
			seenAlt[k] = true
			altPosByOp[c.Operator] = append(altPosByOp[c.Operator], c)
		}
	}

	out := make([]tacticalCandidate, 0, maxPerSeed)
	seenSig := map[string]bool{}
	push := func(tc tacticalCandidate) {
		if len(out) >= maxPerSeed {
			return
		}
		if err := tc.plan.Validate(); err != nil {
			return
		}
		sigBytes, err := json.Marshal(struct {
			D []core.DeployOrder  `json:"d"`
			R []core.RetreatOrder `json:"r"`
		}{D: tc.plan.Deploys, R: tc.plan.Retreats})
		if err != nil {
			return
		}
		sig := string(sigBytes)
		if seenSig[sig] {
			return
		}
		seenSig[sig] = true
		out = append(out, tc)
	}

	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)
	charLimit := st.Options.CharacterLimit

	// ---- 策略 A：先锋撤退（腾部署位 / 回收费用）----
	atOrHitLimit := facts.firstLimitRejectTime > 0 || (charLimit > 0 && seed.v.peakSlots >= charLimit)
	if atOrHitLimit || facts.hasCostDenied {
		for _, placed := range seed.state {
			if !roles[placed.Operator].IsVanguard {
				continue
			}
			depT := facts.firstDeployTime[placed.Operator]
			retreatT := depT + 25.0
			if facts.firstLimitRejectTime > depT+5.0 {
				retreatT = facts.firstLimitRejectTime - 1.0
			} else if facts.firstLeakTime > depT+12.0 && retreatT > facts.firstLeakTime-2.0 {
				retreatT = facts.firstLeakTime - 2.0
			}
			retreatT = math.Round(retreatT*10) / 10
			if retreatT <= depT+2.0 {
				continue
			}

			// A1: 纯撤退先锋释放费用与部署上限
			p1 := basePlan
			p1.Deploys = append([]core.DeployOrder(nil), basePlan.Deploys...)
			p1.Retreats = append([]core.RetreatOrder(nil), basePlan.Retreats...)
			p1.Retreats = append(p1.Retreats, core.RetreatOrder{Operator: placed.Operator, Time: retreatT})
			p1.Title = fmt.Sprintf("%d 人（撤退 %s）", len(seed.state), placed.Operator)
			push(tacticalCandidate{
				label: fmt.Sprintf("撤退先锋 %s @%.1fs", placed.Operator, retreatT),
				state: seed.state,
				plan:  p1,
			})

			// A2: 若触及部署上限，撤退先锋后在空位补入高价值核心干员
			if atOrHitLimit {
				addedExtra := 0
				for _, cand := range baseCands {
					if usedOp[cand.Operator] || usedPos[cand.Position] || roles[cand.Operator].IsVanguard {
						continue
					}
					tDrop := math.Round((retreatT+0.5)*10) / 10
					p2 := basePlan
					p2.Deploys = append([]core.DeployOrder(nil), basePlan.Deploys...)
					p2.Deploys = append(p2.Deploys, deployOrderFromCand(cand, byName, &tDrop))
					p2.Retreats = append([]core.RetreatOrder(nil), basePlan.Retreats...)
					p2.Retreats = append(p2.Retreats, core.RetreatOrder{Operator: placed.Operator, Time: retreatT})
					nextState := append(append([]CandidateRow(nil), seed.state...), cand)
					p2.Title = fmt.Sprintf("%d 人（撤 %s 换 %s）", len(nextState), placed.Operator, cand.Operator)
					push(tacticalCandidate{
						label: fmt.Sprintf("撤退 %s @%.1fs 并补位 %s", placed.Operator, retreatT, cand.Operator),
						state: nextState,
						plan:  p2,
					})
					addedExtra++
					if addedExtra >= 3 {
						break
					}
				}
			}
		}
	}

	// ---- 策略 B：条件撤退 + 再部署 / 阵亡后再部署拦截漏怪 ----
	if facts.firstLeakTime > 0 {
		// 优先尝试快活干员（respawn <= 25s）或已经阵亡的干员
		type redeployCandOp struct {
			placed  CandidateRow
			respawn float64
			died    bool
		}
		ops := make([]redeployCandOp, 0, len(seed.state))
		for _, placed := range seed.state {
			rt := respawnByOp[placed.Operator]
			if rt <= 0 {
				rt = 70
			}
			_, died := facts.deathTime[placed.Operator]
			ops = append(ops, redeployCandOp{placed: placed, respawn: rt, died: died})
		}
		sort.SliceStable(ops, func(i, j int) bool {
			if ops[i].died != ops[j].died {
				return ops[i].died
			}
			return ops[i].respawn < ops[j].respawn
		})

		for _, item := range ops {
			alts := altPosByOp[item.placed.Operator]
			if len(alts) == 0 {
				continue
			}
			depT := facts.lastDeployTime[item.placed.Operator]
			if item.died {
				deathT := facts.deathTime[item.placed.Operator]
				earliest := deathT + item.respawn
				if earliest >= facts.firstLeakTime {
					continue
				}
				tRedeploy := math.Max(earliest, facts.firstLeakTime-8.0)
				tRedeploy = math.Round(tRedeploy*10) / 10
				for i := 0; i < len(alts) && i < 2; i++ {
					alt := alts[i]
					// 保持同一技能槽，避免 MAA 导出/规格出现同人不同技能冲突
					alt.Skill = item.placed.Skill
					alt.Mastery = item.placed.Mastery
					alt.SkillLevel = item.placed.SkillLevel
					p := basePlan
					p.Deploys = append([]core.DeployOrder(nil), basePlan.Deploys...)
					p.Deploys = append(p.Deploys, deployOrderFromCand(alt, byName, &tRedeploy))
					p.Retreats = append([]core.RetreatOrder(nil), basePlan.Retreats...)
					p.Title = fmt.Sprintf("%d 人（%s 再部署）", len(seed.state), item.placed.Operator)
					push(tacticalCandidate{
						label: fmt.Sprintf("%s 阵亡后再部署 @%.1fs -> %v", item.placed.Operator, tRedeploy, alt.Position),
						state: seed.state,
						plan:  p,
					})
				}
				continue
			}

			// 仍在场：仅当时间窗口足够（落地至少 10s + 冷却 < 漏怪时刻）时才尝试撤退再部署
			minRetreat := depT + 10.0
			if minRetreat+item.respawn+1.5 >= facts.firstLeakTime {
				continue
			}
			// 非快活干员仅在时间窗口非常充裕时尝试
			if item.respawn > 25.0 && depT+15.0+item.respawn+3.0 >= facts.firstLeakTime {
				continue
			}
			tRetreat := math.Max(minRetreat, facts.firstLeakTime-item.respawn-8.0)
			tRetreat = math.Round(tRetreat*10) / 10
			tRedeploy := math.Round((tRetreat+item.respawn+1.5)*10) / 10
			if tRedeploy >= facts.firstLeakTime {
				continue
			}
			for i := 0; i < len(alts) && i < 2; i++ {
				alt := alts[i]
				alt.Skill = item.placed.Skill
				alt.Mastery = item.placed.Mastery
				alt.SkillLevel = item.placed.SkillLevel
				p := basePlan
				p.Deploys = append([]core.DeployOrder(nil), basePlan.Deploys...)
				p.Deploys = append(p.Deploys, deployOrderFromCand(alt, byName, &tRedeploy))
				p.Retreats = append([]core.RetreatOrder(nil), basePlan.Retreats...)
				p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: item.placed.Operator, Time: tRetreat})
				p.Title = fmt.Sprintf("%d 人（%s 撤退再部署）", len(seed.state), item.placed.Operator)
				push(tacticalCandidate{
					label: fmt.Sprintf("%s 撤退 @%.1fs 再部署 @%.1fs -> %v", item.placed.Operator, tRetreat, tRedeploy, alt.Position),
					state: seed.state,
					plan:  p,
				})
			}
		}
	}

	return out
}

// --- Deployment Order, Placement and Skill Timing ---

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
		p := planFromStatePreservingTactics(st.LevelID, perm, seed.plan, roster)
		p.Title = fmt.Sprintf("%d 人（%s）", len(perm), label)
		out = append(out, tacticalCandidate{label: label, state: perm, plan: p})
	}
	seen[exactOrderSig(seed.state)] = true

	// 1) 将队内先锋前移至第 0 位（存在漏怪或阵亡时优先把投锋等爆费先锋前置以提速多路展开）
	for pass := 0; pass < 2; pass++ {
		for i := 1; i < n; i++ {
			r := roles[seed.state[i].Operator]
			if !r.IsVanguard {
				continue
			}
			if pass == 0 && !r.IsFlagBearer {
				continue
			}
			if pass == 1 && r.IsFlagBearer {
				continue
			}
			perm := make([]CandidateRow, 0, n)
			perm = append(perm, seed.state[i])
			perm = append(perm, seed.state[:i]...)
			perm = append(perm, seed.state[i+1:]...)
			pushPerm(fmt.Sprintf("先锋 %s 前置首位", seed.state[i].Operator), perm)
		}
	}

	// 1.5) 解除高费队列头阻塞（Head-of-Line Unblocking）：
	// 若某高费干员因费用上限或卡费延迟部署（比前一位晚 >=20s 或本身未落地），
	// 优先将排在其后的低费近战阻挡/医疗提前至其之前（不破坏更早的开局顺位），防止整条部署队列被堵死。
	if seed.v != nil && len(out) < maxOut {
		facts := extractVerdictFacts(seed.v)
		costCap := stageInitialCostCap(st)
		prevT := 0.0
		for blockIdx := 0; blockIdx < n && len(out) < maxOut; blockIdx++ {
			bOp := seed.state[blockIdx].Operator
			bCost := roles[bOp].DeployCost
			bT, bDep := facts.firstDeployTime[bOp]
			isBlocker := (!bDep && bCost > 0) || (bDep && bT-prevT >= 20.0 && float64(bCost) > costCap)
			if bDep {
				prevT = bT
			}
			if !isBlocker {
				continue
			}
			for pass := 0; pass < 2 && len(out) < maxOut; pass++ {
				for j := blockIdx + 1; j < n && len(out) < maxOut; j++ {
					jOp := seed.state[j].Operator
					jCost := roles[jOp].DeployCost
					if jCost <= 0 || jCost >= bCost {
						continue
					}
					r := roles[jOp]
					isPriority := (r.IsMelee && !r.IsFlagBearer && !r.NoGroundBlockOnSkill) || r.Profession == "MEDIC"
					if pass == 0 && !isPriority {
						continue
					}
					if pass == 1 && isPriority {
						continue
					}
					perm := make([]CandidateRow, 0, n)
					perm = append(perm, seed.state[:blockIdx]...)
					perm = append(perm, seed.state[j])
					perm = append(perm, seed.state[blockIdx:j]...)
					perm = append(perm, seed.state[j+1:]...)
					pushPerm(fmt.Sprintf("去卡队 %s(%d费) 前置于 %s(%d费)", jOp, jCost, bOp, bCost), perm)
				}
			}
			break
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

	// 2.5) 若存在漏怪，将落地晚于首漏（或未上场）的阻挡/输出干员前移至首漏前落位
	if seed.v != nil && seed.v.Leaks > 0 && len(out) < maxOut {
		leakTime, _ := firstLeakInfo(seed.v)
		if leakTime > 0 {
			facts := extractVerdictFacts(seed.v)
			targetPos := 0
			if roles[seed.state[0].Operator].IsVanguard {
				if dt0, ok := facts.firstDeployTime[seed.state[0].Operator]; ok && dt0 < leakTime-2.0 {
					targetPos = 1
				}
			}
			// 第一轮优先近战阻挡位，第二轮允许远程输出位
			for pass := 0; pass < 2 && len(out) < maxOut; pass++ {
				for i := targetPos + 1; i < n && len(out) < maxOut; i++ {
					opName := seed.state[i].Operator
					r := roles[opName]
					if r.Profession == "MEDIC" || r.IsVanguard {
						continue
					}
					if pass == 0 && !r.IsMelee {
						continue
					}
					if pass == 1 && r.IsMelee {
						continue
					}
					dt, deployed := facts.firstDeployTime[opName]
					if deployed && dt <= leakTime-2.0 {
						continue
					}
					perm := make([]CandidateRow, 0, n)
					perm = append(perm, seed.state[:targetPos]...)
					perm = append(perm, seed.state[i])
					perm = append(perm, seed.state[targetPos:i]...)
					perm = append(perm, seed.state[i+1:]...)
					pushPerm(fmt.Sprintf("防漏位 %s 前移至 #%d", opName, targetPos+1), perm)
				}
			}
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
// 优先替换阵亡干员、医疗保活位（从 allyPool 选覆盖最多队友的朝向）、以及高费核心输出位；
// 若存在漏怪，同时注入基于漏怪路径反查的定向拦截位（绕开全局 dwell 剪枝）。
func buildOneOptLNSCandidates(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	n := len(seed.state)
	if n == 0 || seed.v == nil {
		return nil
	}
	facts := extractVerdictFacts(seed.v)

	// 识别落地 15s 内暴毙的干员（多为落位脱离医疗覆盖区），优先迁移至队内医疗覆盖格
	rapidDeath := make(map[string]bool)
	for op, dt := range facts.deathTime {
		if depT, ok := facts.lastDeployTime[op]; ok && dt-depT <= 15.0 {
			rapidDeath[op] = true
		}
	}

	rejectedOps := map[string]bool{}
	for _, rej := range seed.v.DeployRejected {
		reason, _ := rej[2].(string)
		if isDeployLimitRejection(reason) {
			continue
		}
		if op, ok := rej[1].(string); ok && op != "" {
			rejectedOps[op] = true
		}
	}
	// 部署失败 > 速亡干员 > 普通阵亡干员 > 医疗/重装 > 其余干员
	idxs := make([]int, n)
	for i := range idxs {
		idxs[i] = i
	}
	sort.SliceStable(idxs, func(a, b int) bool {
		ia, ib := idxs[a], idxs[b]
		opA, opB := seed.state[ia].Operator, seed.state[ib].Operator
		if rejectedOps[opA] != rejectedOps[opB] {
			return rejectedOps[opA]
		}
		rdA, rdB := rapidDeath[opA], rapidDeath[opB]
		if rdA != rdB {
			return rdA
		}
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
					score: cov*100 + e.allyTiles + int(100*hubScore(seed, e.coverSet, allyPool.roles, nil)),
				})
			}
		}
		for _, op := range slices.Sorted(maps.Keys(allyByOp)) {
			list := allyByOp[op]
			sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
			for i := 0; i < len(list) && i < 4; i++ {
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

		if rejectedOps[cur.Operator] {
			usedPos[cur.Position] = true
		}
		// A) 切换技能槽（同位换技能）
		for _, alt := range altSkills[cur.Operator] {
			if rejectedOps[cur.Operator] || len(out) >= maxOut {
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
			p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
			label := fmt.Sprintf("1-opt %s 切技能 S%d", cur.Operator, alt.Skill)
			p.Title = fmt.Sprintf("%d 人（%s）", n, label)
			out = append(out, tacticalCandidate{label: label, state: next, plan: p})
		}

		// B) 切换站位/朝向：
		//   B1) 若该干员在医疗覆盖外阵亡（尤其落地 <=15s 速亡），优先将其迁移到已部署医疗的真实覆盖格内
		triedPos := 0
		death, diedCur := facts.deathTime[cur.Operator]
		var activeMedicCover map[[2]int]bool
		if diedCur {
			activeMedicCover = liveHealingCover(seed, allyPool, cur.Operator, death)
		}
		if diedCur && roles[cur.Operator].Profession != "MEDIC" && len(activeMedicCover) > 0 && !activeMedicCover[cur.Position] {
			safeLimit := 2
			if rapidDeath[cur.Operator] {
				safeLimit = 3
			}
			safeCands := make([]CandidateRow, 0, 8)
			seenSafe := make(map[string]bool)
			pushSafe := func(c CandidateRow) {
				if usedPos[c.Position] || !activeMedicCover[c.Position] {
					return
				}
				if c.Position == cur.Position && c.Direction == cur.Direction && c.Skill == cur.Skill {
					return
				}
				pk := fmt.Sprintf("%d,%d:%s:s%d", c.Position[0], c.Position[1], c.Direction, c.Skill)
				if seenSafe[pk] {
					return
				}
				seenSafe[pk] = true
				safeCands = append(safeCands, c)
			}
			for _, cand := range byOp[cur.Operator] {
				pushSafe(cand)
			}
			if leakIdx != nil {
				for _, e := range leakIdx.entries {
					if e.cand.Operator == cur.Operator {
						cCopy := e.cand
						if cCopy.Skill == 0 {
							cCopy.Skill = cur.Skill
							cCopy.Mastery = cur.Mastery
							cCopy.SkillLevel = cur.SkillLevel
						}
						pushSafe(cCopy)
					}
				}
			}
			sort.SliceStable(safeCands, func(i, j int) bool {
				if safeCands[i].Dwell != safeCands[j].Dwell {
					return safeCands[i].Dwell > safeCands[j].Dwell
				}
				return len(safeCands[i].Cells) > len(safeCands[j].Cells)
			})
			for _, cand := range safeCands {
				if len(out) >= maxOut || triedPos >= safeLimit {
					break
				}
				next := append([]CandidateRow(nil), seed.state...)
				next[idx] = cand
				k := exactOrderSig(next)
				if seenState[k] {
					continue
				}
				seenState[k] = true
				p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
				label := fmt.Sprintf("1-opt保活 %s -> %v%s", cur.Operator, cand.Position, cand.Direction)
				p.Title = fmt.Sprintf("%d 人（%s）", n, label)
				out = append(out, tacticalCandidate{label: label, state: next, plan: p})
				triedPos++
			}
		}
		//   B2) 若有漏怪，优先试漏怪路径反查拦截位（最多 2 个），再试常规池（合计最多 4 个）
		if leakIdx != nil && seed.v.Leaks > 0 {
			interceptTried := 0
			for _, cand := range leakIdx.findInterceptCandidates(seed, roles, nil, usedPos, cur.Operator, 2, 2) {
				if len(out) >= maxOut || interceptTried >= 2 || triedPos >= 4 {
					break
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
				p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
				label := fmt.Sprintf("1-opt拦截 %s -> %v%s", cur.Operator, cand.Position, cand.Direction)
				p.Title = fmt.Sprintf("%d 人（%s）", n, label)
				out = append(out, tacticalCandidate{label: label, state: next, plan: p})
				interceptTried++
				triedPos++
			}
		}
		for _, cand := range byOp[cur.Operator] {
			if len(out) >= maxOut || triedPos >= 4 {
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
			p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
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
	for _, name := range slices.Sorted(maps.Keys(facts.deathTime)) {
		dt := facts.deathTime[name]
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
	var barrageStarts []float64
	for _, ev := range seed.v.Events {
		if barrageStartsAt(ev) && ev.T > 12.0 {
			dup := false
			for _, prev := range barrageStarts {
				if math.Abs(prev-ev.T) < 4.0 {
					dup = true
					break
				}
			}
			if !dup {
				barrageStarts = append(barrageStarts, ev.T)
			}
		}
	}
	if len(crisisTimes) == 0 && len(barrageStarts) == 0 && len(seed.v.openingTimes()) == 0 {
		return nil
	}

	basePlan := planFromStatePreservingTactics(st.LevelID, seed.state, seed.plan, roster)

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
	addTiming := func(c CandidateRow, depT, tFire float64) {
		if len(out) >= maxOut {
			return
		}
		tFire = math.Round(tFire*10) / 10
		if tFire < depT+6.0 {
			return
		}
		if dt, died := facts.deathTime[c.Operator]; died && tFire >= dt-0.5 {
			return
		}
		p := clonePlan(basePlan)
		if !addManualSkill(&p, core.SkillOrder{Operator: c.Operator, Time: tFire, Slot: c.Skill}) {
			return
		}
		label := fmt.Sprintf("手动开技 %s S%d @%.1fs", c.Operator, c.Skill, tFire)
		p.Title = fmt.Sprintf("%d 人（%s）", len(seed.state), label)
		out = append(out, tacticalCandidate{label: label, state: seed.state, plan: p})
	}
	// Try each distinct onset before filling the
	// remaining quota with crisis and intercept timings.
	windowOps := slices.Clone(candOps)
	sort.SliceStable(windowOps, func(i, j int) bool {
		return roles[seed.state[windowOps[i]].Operator].Burst && !roles[seed.state[windowOps[j]].Operator].Burst
	})
	for _, idx := range windowOps {
		c := seed.state[idx]
		if _, ok := facts.firstDeployTime[c.Operator]; !ok || roles[c.Operator].Profession == "MEDIC" {
			continue
		}
		for _, t := range seed.v.openingTimes() {
			addTiming(c, facts.firstDeployTime[c.Operator], math.Ceil(t*10)/10)
		}
	}
	leads := []float64{4.0, 9.0}
	for _, opIdx := range candOps {
		if len(out) >= maxOut {
			break
		}
		c := seed.state[opIdx]
		depT := facts.firstDeployTime[c.Operator]
		for _, bt := range barrageStarts {
			for _, lead := range []float64{0.0, 2.0} {
				addTiming(c, depT, bt-lead)
			}
		}
		for _, ct := range crisisTimes {
			for _, lead := range leads {
				addTiming(c, depT, ct-lead)
			}
		}
	}
	return out
}

// --- Operator Swaps, Leak Interception and Healing ---

// buildOpAndSkillSwapCandidates 补齐 LNS 跨干员与技能槽邻域：
//  1. 速亡废位删除（Drop Rapid-Death）与安全重定位：移除落地 12s 内暴毙且卡费的干员，或换至其更安全的候选位/技能槽；
//  2. 同位换技能槽（Skill-Slot Swap）：原地将场上核心干员切换至 altSkills 备选高练技能（如 S1 -> S3）；
//  3. 跨干员替补换人（Bench-In Op-Swap）：将速亡/阵亡干员替换为 12 人队中尚未上场的医疗、重装或核心输出。
func buildOpAndSkillSwapCandidates(
	st *Stage,
	seed scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	roster *core.RosterRead,
	maxOut int,
) []tacticalCandidate {
	n := len(seed.state)
	if st == nil || n == 0 || seed.v == nil || maxOut <= 0 {
		return nil
	}
	facts := extractVerdictFacts(seed.v)
	var out []tacticalCandidate
	seenSig := map[string]bool{}
	push := func(next []CandidateRow, label string) {
		if len(out) >= maxOut || len(next) == 0 {
			return
		}
		p := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
		p.Title = fmt.Sprintf("%d 人（%s）", len(next), label)
		if err := p.Validate(); err != nil {
			return
		}
		sig := planCacheSignature(p)
		if sig == "" || seenSig[sig] {
			return
		}
		seenSig[sig] = true
		out = append(out, tacticalCandidate{label: label, state: next, plan: p})
	}

	usedPosAll := make(map[[2]int]bool, n)
	for _, c := range seed.state {
		usedPosAll[c.Position] = true
	}

	// 1) 速亡废位直接删除（落地 <= 12s 暴毙，且队内至少还有 4 人）+ 同干员换安全位/换技
	rapidIdxs := make([]int, 0, 3)
	for i, c := range seed.state {
		if dt, died := facts.deathTime[c.Operator]; died {
			if depT, ok := facts.lastDeployTime[c.Operator]; ok && dt-depT <= 12.0 {
				rapidIdxs = append(rapidIdxs, i)
				if n >= 4 {
					next := make([]CandidateRow, 0, n-1)
					next = append(next, seed.state[:i]...)
					next = append(next, seed.state[i+1:]...)
					push(next, fmt.Sprintf("删速亡废位 -%s", c.Operator))
				}
				// 同步尝试把该速亡干员换到 baseCands 中其他安全站位/技能槽（例如 望 [11,3]S1 -> [6,2]S3）
				relocated := 0
				for _, bc := range baseCands {
					if bc.Operator != c.Operator || bc.Position == c.Position || usedPosAll[bc.Position] {
						continue
					}
					next := make([]CandidateRow, n)
					copy(next, seed.state)
					next[i] = bc
					push(next, fmt.Sprintf("速亡换位 %s->%vS%d", c.Operator, bc.Position, bc.Skill))
					relocated++
					if relocated >= 2 {
						break
					}
				}
			}
		}
	}

	// 2) 同位换技能槽（原地将场上干员切换至 altSkills 备选高练技能）
	for i, c := range seed.state {
		if len(out) >= maxOut/2+2 {
			break
		}
		alts := altSkills[c.Operator]
		for _, alt := range alts {
			if alt.Skill == c.Skill || alt.Skill <= 0 {
				continue
			}
			next := make([]CandidateRow, n)
			copy(next, seed.state)
			next[i].Skill = alt.Skill
			next[i].Mastery = alt.Mastery
			next[i].SkillLevel = alt.SkillLevel
			push(next, fmt.Sprintf("原地换技 %s S%d->S%d", c.Operator, c.Skill, alt.Skill))
		}
	}

	// 3) 跨干员替补换人（把速亡/阵亡干员替换为尚未上场的医疗、拦截位或高输出）
	usedOp := make(map[string]bool, n)
	for _, c := range seed.state {
		usedOp[c.Operator] = true
	}
	targetIdxs := append([]int(nil), rapidIdxs...)
	if len(targetIdxs) == 0 {
		for i, c := range seed.state {
			if _, died := facts.deathTime[c.Operator]; died {
				targetIdxs = append(targetIdxs, i)
				if len(targetIdxs) >= 2 {
					break
				}
			}
		}
	}
	if len(targetIdxs) == 0 && n > 0 {
		targetIdxs = []int{n - 1}
	}

	for _, ti := range targetIdxs {
		if len(out) >= maxOut {
			break
		}
		oldOp := seed.state[ti].Operator
		remaining := seed
		remaining.state = append([]CandidateRow(nil), seed.state[:ti]...)
		remaining.state = append(remaining.state, seed.state[ti+1:]...)
		usedPos := make(map[[2]int]bool, n)
		for _, c := range remaining.state {
			usedPos[c.Position] = true
		}
		var benchCands []CandidateRow
		benchSeen := map[string]bool{}
		addBench := func(c CandidateRow) {
			if usedOp[c.Operator] || usedPos[c.Position] {
				return
			}
			k := fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
			if benchSeen[k] {
				return
			}
			benchSeen[k] = true
			benchCands = append(benchCands, c)
		}
		if seed.v.OperatorDeaths >= 2 && allyPool != nil {
			for _, h := range expandDeathDrivenHealers(remaining, allyPool, usedOp, usedPos, 1, 3) {
				addBench(h)
			}
		}
		if seed.v.Leaks > 0 && leakIdx != nil {
			for _, ic := range leakIdx.findInterceptCandidates(remaining, roles, usedOp, usedPos, "", 1, 4) {
				addBench(ic)
			}
		}
		for _, c := range baseCands {
			if len(benchCands) >= 10 {
				break
			}
			if !usedOp[c.Operator] && !roles[c.Operator].IsVanguard {
				addBench(c)
			}
		}

		for _, bc := range benchCands {
			if len(out) >= maxOut {
				break
			}
			next := make([]CandidateRow, n)
			copy(next, seed.state)
			next[ti] = bc
			push(next, fmt.Sprintf("换人 %s->%s@%v", oldOp, bc.Operator, bc.Position))
			// 若存在漏怪且被替换槽位部署晚于首漏，尝试将替补拦截位同步前移至首漏前
			if seed.v.Leaks > 0 && len(out) < maxOut {
				leakTime, _ := firstLeakInfo(seed.v)
				oldT, oldDep := facts.firstDeployTime[oldOp]
				if leakTime > 0 && (!oldDep || oldT >= leakTime-10.0) {
					frontAt := 0
					if n > 1 && roles[seed.state[0].Operator].IsVanguard {
						frontAt = 1
					}
					if ti > frontAt {
						frontNext := make([]CandidateRow, 0, n)
						frontNext = append(frontNext, seed.state[:frontAt]...)
						frontNext = append(frontNext, bc)
						for j := frontAt; j < n; j++ {
							if j == ti {
								continue
							}
							frontNext = append(frontNext, seed.state[j])
						}
						push(frontNext, fmt.Sprintf("换人前插 %s->%s@%v", oldOp, bc.Operator, bc.Position))
					}
				}
			}
		}
	}
	return out
}

// findCoveringHealersForCell 从 allyPool 中筛选覆盖目标格 targetCell 的未上场医疗/奶盾站位。
// 用于在漏怪路拦截位落地时成对补入覆盖该格的治疗位，跨越「单插阻挡位暴毙、单插医疗无人挡」的适应度低谷。
func findCoveringHealersForCell(
	pool *allyCoveragePool,
	roles map[string]opRoleInfo,
	targetCell [2]int,
	existing []CandidateRow,
	usedOp map[string]bool,
	usedPos map[[2]int]bool,
	initialMaxCost float64,
	maxTotal int,
) []CandidateRow {
	if pool == nil || len(pool.entries) == 0 || maxTotal <= 0 {
		return nil
	}
	type scoredHealer struct {
		cand  CandidateRow
		score float64
	}
	hits := make([]scoredHealer, 0, 16)
	for _, e := range pool.entries {
		if !e.canHeal() {
			continue
		}
		if usedOp[e.cand.Operator] || usedPos[e.cand.Position] {
			continue
		}
		if e.cand.Position == targetCell || !e.coverSet[targetCell] {
			continue
		}
		score := 0.0
		if e.isMedic {
			score += 200.0
		} else {
			score += 80.0
		}
		coveredAllies := 0
		for _, ally := range existing {
			if !pool.rejectHealing[ally.Operator] && e.coverSet[ally.Position] {
				coveredAllies++
			}
		}
		score += float64(coveredAllies)*45.0 + float64(e.allyTiles)*3.0
		if initialMaxCost > 0 && initialMaxCost <= 35 && roles != nil {
			if dc := roles[e.cand.Operator].DeployCost; dc > 0 {
				if float64(dc) <= initialMaxCost {
					score += 40.0
				} else {
					score -= 60.0
				}
			}
		}
		hits = append(hits, scoredHealer{cand: e.cand, score: score})
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].cand.Operator < hits[j].cand.Operator
	})
	out := make([]CandidateRow, 0, maxTotal)
	seenOp := make(map[string]bool, maxTotal)
	for _, h := range hits {
		if seenOp[h.cand.Operator] {
			continue
		}
		seenOp[h.cand.Operator] = true
		out = append(out, h.cand)
		if len(out) >= maxTotal {
			break
		}
	}
	return out
}

// buildLeakInterceptAndMedicCandidates 在残局仍有空位（len(seed.state) < maxOps）且存在漏怪时，
// 生成「2-op 耦合漏怪拦截位 + 覆盖该格的医疗位」与「1-op 单漏怪拦截位」插入候选。
func buildLeakInterceptAndMedicCandidates(
	st *Stage,
	seed scoredState,
	roles map[string]opRoleInfo,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	roster *core.RosterRead,
	maxOps int,
	maxOut int,
) []tacticalCandidate {
	if st == nil || seed.v == nil || seed.v.Leaks == 0 || leakIdx == nil || maxOps <= 0 {
		return nil
	}
	if maxOut <= 0 {
		maxOut = 12
	}
	usedOp := make(map[string]bool, len(seed.state))
	usedPos := make(map[[2]int]bool, len(seed.state))
	for _, c := range seed.state {
		usedOp[c.Operator] = true
		usedPos[c.Position] = true
	}

	interceptors := leakIdx.findInterceptCandidates(seed, roles, usedOp, usedPos, "", 2, 6)
	if len(interceptors) == 0 {
		return nil
	}

	// 计算合理的插入槽位：跳过第 0 位先锋，优先尝试在首个晚于首漏的槽位之前与队尾插入。
	leakTime, _ := firstLeakInfo(seed.v)
	insertSlots := make([]int, 0, 2)
	addSlot := func(idx int) {
		if idx < 0 || idx > len(seed.state) {
			return
		}
		for _, prev := range insertSlots {
			if prev == idx {
				return
			}
		}
		insertSlots = append(insertSlots, idx)
	}
	if len(seed.state) > 0 && leakTime > 0 {
		startIdx := 0
		if roles[seed.state[0].Operator].IsVanguard {
			startIdx = 1
		}
		if leakTime < 50.0 {
			addSlot(startIdx)
		} else {
			facts := extractVerdictFacts(seed.v)
			for i := startIdx; i < len(seed.state); i++ {
				dt, dep := facts.firstDeployTime[seed.state[i].Operator]
				if !dep || dt >= leakTime-12.0 {
					addSlot(i)
					break
				}
			}
		}
	}
	addSlot(len(seed.state))

	out := make([]tacticalCandidate, 0, maxOut)
	seen := make(map[string]bool, maxOut*2)
	push := func(next []CandidateRow, label string) {
		if len(out) >= maxOut || len(next) > maxOps {
			return
		}
		k := exactOrderSig(next)
		if seen[k] {
			return
		}
		seen[k] = true
		plan := planFromStatePreservingTactics(st.LevelID, next, seed.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: plan, label: label})
	}

	// 1) 优先生成 2-op 耦合「近战拦截位 + 覆盖该格医疗」插入，一步跨越单插阻挡位暴毙的适应度低谷
	if len(seed.state)+2 <= maxOps && allyPool != nil {
		for _, ic := range interceptors {
			if len(out) >= maxOut {
				break
			}
			if !roles[ic.Operator].IsMelee {
				continue
			}
			usedOp2 := make(map[string]bool, len(usedOp)+1)
			for k, v := range usedOp {
				usedOp2[k] = v
			}
			usedOp2[ic.Operator] = true
			usedPos2 := make(map[[2]int]bool, len(usedPos)+1)
			for k, v := range usedPos {
				usedPos2[k] = v
			}
			usedPos2[ic.Position] = true
			if allyPool.rejectHealing[ic.Operator] {
				continue
			}
			healers := findCoveringHealersForCell(allyPool, roles, ic.Position, seed.state, usedOp2, usedPos2, leakIdx.initialMaxCost, 2)
			for _, h := range healers {
				for _, at := range insertSlots {
					next := make([]CandidateRow, 0, len(seed.state)+2)
					next = append(next, seed.state[:at]...)
					next = append(next, ic, h)
					next = append(next, seed.state[at:]...)
					push(next, fmt.Sprintf("耦合拦截保活 %s@%v+%s@%v", ic.Operator, ic.Position, h.Operator, h.Position))
				}
			}
		}
	}

	// 2) 生成 1-op 单漏怪拦截位插入（覆盖高台击杀或自回血单守拦截）
	if len(seed.state)+1 <= maxOps {
		for _, ic := range interceptors {
			if len(out) >= maxOut {
				break
			}
			for _, at := range insertSlots {
				next := make([]CandidateRow, 0, len(seed.state)+1)
				next = append(next, seed.state[:at]...)
				next = append(next, ic)
				next = append(next, seed.state[at:]...)
				push(next, fmt.Sprintf("补位拦截 %s@%v", ic.Operator, ic.Position))
			}
		}
	} else if len(seed.state) >= maxOps && len(seed.state) >= 2 {
		// 3) 满编时的置换前插（Swap-and-Front-Insert）：
		//    淘汰 1 名早死废位（落地 <=25s 阵亡）或排在首漏后的最末非先锋位，将拦截位插到首漏前槽位。
		facts := extractVerdictFacts(seed.v)
		victimIdxs := make([]int, 0, 2)
		for i, c := range seed.state {
			if roles[c.Operator].IsVanguard {
				continue
			}
			if dt, died := facts.deathTime[c.Operator]; died {
				if depT, ok := facts.lastDeployTime[c.Operator]; ok && dt-depT <= 25.0 {
					victimIdxs = append(victimIdxs, i)
					break
				}
			}
		}
		for i := len(seed.state) - 1; i >= 1; i-- {
			if roles[seed.state[i].Operator].IsVanguard {
				continue
			}
			dt, dep := facts.firstDeployTime[seed.state[i].Operator]
			if !dep || leakTime <= 0 || dt >= leakTime-5.0 {
				dup := false
				for _, v := range victimIdxs {
					if v == i {
						dup = true
						break
					}
				}
				if !dup {
					victimIdxs = append(victimIdxs, i)
					break
				}
			}
		}
		for _, vi := range victimIdxs {
			if len(out) >= maxOut {
				break
			}
			reduced := make([]CandidateRow, 0, len(seed.state)-1)
			reduced = append(reduced, seed.state[:vi]...)
			reduced = append(reduced, seed.state[vi+1:]...)
			at := 0
			if len(insertSlots) > 0 {
				at = insertSlots[0]
				if vi < at {
					at--
				}
				if at > len(reduced) {
					at = len(reduced)
				}
			}
			for _, ic := range interceptors {
				if len(out) >= maxOut {
					break
				}
				next := make([]CandidateRow, 0, len(seed.state))
				next = append(next, reduced[:at]...)
				next = append(next, ic)
				next = append(next, reduced[at:]...)
				push(next, fmt.Sprintf("满编置换拦截 -%s +%s@%v", seed.state[vi].Operator, ic.Operator, ic.Position))
			}
		}
	}
	return out
}

// --- Rejected Deployments ---

func isTempCardSealRejection(reason string) bool {
	return strings.Contains(reason, "封印") && !strings.Contains(reason, "地面")
}

func isDeployLimitRejection(reason string) bool {
	return strings.Contains(reason, "部署位已满")
}

func isTileDeployRejection(reason string) bool {
	if isDeployLimitRejection(reason) {
		return false
	}
	if !isTempCardSealRejection(reason) {
		return true
	}
	// Explicit terrain hints take precedence over ambiguous seal wording.
	for _, hint := range []string{"不可部署", "禁用", "占用", "封锁", "地形", "tile"} {
		if strings.Contains(strings.ToLower(reason), hint) {
			return true
		}
	}
	return false
}

func freeVanguardSlots(sd scoredState, roles map[string]opRoleInfo, op string, rejT float64) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil {
		return nil
	}
	// Replay only the prefix. A later redeploy can hide an earlier exit.
	live := map[string]float64{}
	for _, ev := range sd.v.Events {
		if ev.T >= rejT {
			continue
		}
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			live[name] = ev.T
		case "death", "retreat":
			delete(live, name)
		}
	}
	retT := math.Floor(max(0.1, rejT-0.5)*10) / 10
	var out []tacticalCandidate
	// Only remove the timed occurrence occupying the slot at rejection.
	for _, a := range sd.v.stints {
		if a.start < rejT && a.end >= rejT {
			live[a.name] = a.start
		}
	}
	for i, d := range sd.plan.Deploys {
		at, ok := live[d.Operator]
		if !ok || !roles[d.Operator].IsVanguard || d.Time == nil || *d.Time >= rejT || actionFrame(at) != actionFrame(*d.Time) {
			continue
		}
		p := clonePlan(*sd.plan)
		p.Deploys = slices.Delete(p.Deploys, i, i+1)
		p.Retreats = slices.DeleteFunc(p.Retreats, func(r core.RetreatOrder) bool {
			return r.Operator == d.Operator && r.Time > *d.Time
		})
		state := sd.state
		if !slices.ContainsFunc(p.Deploys, func(other core.DeployOrder) bool { return other.Operator == d.Operator }) {
			state = slices.DeleteFunc(slices.Clone(state), func(c CandidateRow) bool { return c.Operator == d.Operator })
		}
		if p.Validate() == nil {
			out = append(out, tacticalCandidate{state: state, plan: p, label: fmt.Sprintf("取消先锋%s定时部署腾位给%s", d.Operator, op)})
		}
	}
	pruned := len(out)
	for _, flag := range []bool{true, false} {
		for _, row := range sd.state {
			vg := row.Operator
			r := roles[vg]
			dep, ok := live[vg]
			if !ok || dep > retT || !r.IsVanguard || r.IsFlagBearer != flag {
				continue
			}
			if slices.ContainsFunc(sd.plan.Retreats, func(order core.RetreatOrder) bool {
				return order.Operator == vg && order.Time >= dep && order.Time <= retT+1
			}) {
				continue
			}
			p := clonePlan(*sd.plan)
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: vg, Time: retT})
			out = append(out, tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("撤先锋%s腾位部署 %s", vg, op)})
			if len(out) == pruned+2 {
				return out
			}
		}
	}
	return out
}

func buildRejectedDeployRepairCandidates(st *Stage, sd scoredState, baseCands, fallbackCands []CandidateRow, allyPool *allyCoveragePool, roles map[string]opRoleInfo, roster *core.RosterRead) []tacticalCandidate {
	out := buildRejectedDeployDelayCandidates(sd)
	if st == nil || sd.v == nil || len(sd.v.DeployRejected) == 0 || len(sd.state) == 0 {
		return out
	}
	occupied := map[[2]int]bool{}
	slots := map[string]int{}
	for i, c := range sd.state {
		occupied[c.Position] = true // includes the rejected cell
		slots[c.Operator] = i
	}
	seen := map[string]bool{}
	emit := func(next []CandidateRow, label string) bool {
		key := exactOrderSig(next)
		if seen[key] {
			return false
		}
		seen[key] = true
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: p, label: label})
		return true
	}
	for _, rej := range sd.v.DeployRejected {
		op, _ := rej[1].(string)
		idx, ok := slots[op]
		if !ok || op == "" {
			continue
		}
		delete(slots, op) // repair each operator once
		if reason, _ := rej[2].(string); isDeployLimitRejection(reason) {
			if rejT, ok := numOf(rej[0]); ok {
				out = append(out, freeVanguardSlots(sd, roles, op, rejT)...)
			}
			continue
		}
		moved := 0
		relocate := func(c CandidateRow) {
			if c.Operator != op || occupied[c.Position] {
				return
			}
			next := slices.Clone(sd.state)
			next[idx] = c
			if emit(next, fmt.Sprintf("部署失败换位 %s -> %v", op, c.Position)) {
				moved++
			}
		}
		for _, pool := range [][]CandidateRow{baseCands, fallbackCands} {
			for _, c := range pool {
				if moved >= 6 {
					break
				}
				relocate(c)
			}
		}
		if allyPool != nil {
			for _, entry := range allyPool.entries {
				if moved >= 6 {
					break
				}
				relocate(entry.cand)
			}
		}
		if idx >= 2 {
			first := 0
			if roles[sd.state[0].Operator].IsVanguard {
				first = 1
			}
			for _, dest := range []int{first, idx / 2} {
				next := slices.Clone(sd.state)
				copy(next[dest+1:idx+1], next[dest:idx])
				next[dest] = sd.state[idx]
				emit(next, fmt.Sprintf("提前部署 %s -> #%d", op, dest+1))
			}
		}
	}
	return out
}

// buildRejectedDeployDelayCandidates retries deployments that were temporarily blocked
// (e.g. by a 20s deploy-card seal) by scheduling them shortly after the seal expires.
func buildRejectedDeployDelayCandidates(sd scoredState) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || len(sd.v.DeployRejected) == 0 {
		return nil
	}
	var out []tacticalCandidate
	seen := map[string]bool{}
	for _, rej := range sd.v.DeployRejected {
		rejT, ok := numOf(rej[0])
		if !ok {
			continue
		}
		opName, _ := rej[1].(string)
		reason, _ := rej[2].(string)
		if opName == "" || seen[opName] || isDeployLimitRejection(reason) || isTileDeployRejection(reason) {
			continue
		}
		seen[opName] = true
		p := clonePlan(*sd.plan)
		changed := false
		for i := range p.Deploys {
			if p.Deploys[i].Operator == opName && (p.Deploys[i].Time == nil || *p.Deploys[i].Time <= rejT+0.5) {
				delayT := math.Ceil((rejT+21.0)*10) / 10
				p.Deploys[i].Time = &delayT
				changed = true
				break
			}
		}
		if changed {
			out = append(out, tacticalCandidate{
				state: sd.state,
				plan:  p,
				label: fmt.Sprintf("延迟绕开封印部署 %s@%.1fs", opName, rejT+21.0),
			})
		}
	}
	return out
}

// insertTimedDeployOrdered inserts a timed DeployOrder while preserving ascending
// Time order among timed deploys (keeping untimed prefix deploys intact).
func insertTimedDeployOrdered(deploys []core.DeployOrder, ord core.DeployOrder) []core.DeployOrder {
	if ord.Time == nil {
		return append(deploys, ord)
	}
	at := *ord.Time
	idx := len(deploys)
	for i, d := range deploys {
		if d.Time != nil && *d.Time > at {
			idx = i
			break
		}
	}
	out := make([]core.DeployOrder, 0, len(deploys)+1)
	out = append(out, deploys[:idx]...)
	out = append(out, ord)
	out = append(out, deploys[idx:]...)
	return out
}

// --- Device Skills ---

// buildDeviceSkillCandidates generates zero-hardcoding stage device activation candidates
// from Verdict.deviceCells aligned with crisis times or boss vulnerability windows.
func buildDeviceSkillCandidates(st *Stage, sd scoredState, limit int) []tacticalCandidate {
	if st == nil || sd.plan == nil || sd.v == nil || len(sd.v.deviceCells) == 0 || limit <= 0 {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	var times []float64
	addTime := func(t float64) {
		if t < 0 || (sd.v.Elapsed > 0 && t >= sd.v.Elapsed) {
			return
		}
		for _, prev := range times {
			if prev == t {
				return
			}
		}
		times = append(times, t)
	}
	if facts.firstLeakTime > 0 {
		addTime(max(0, facts.firstLeakTime-6))
		addTime(max(0, facts.firstLeakTime-1))
	}
	earliestDeath := math.MaxFloat64
	for _, op := range slices.Sorted(maps.Keys(facts.deathTime)) {
		if dt := facts.deathTime[op]; dt > 0 && dt < earliestDeath {
			earliestDeath = dt
		}
	}
	if earliestDeath < math.MaxFloat64 {
		addTime(max(0, earliestDeath-6))
		addTime(max(0, earliestDeath-1))
	}
	for _, vt := range sd.v.openingTimes() {
		if vt >= 2 {
			addTime(vt - 2)
		}
	}
	for _, loss := range sd.v.CivilianLosses {
		addTime(max(0, loss.Time-2))
	}
	for _, cell := range sd.v.deviceCells {
		if rule, ok := sd.v.deviceRules[cell]; ok {
			addTime(rule.first)
		}
	}
	if len(times) == 0 {
		addTime(0)
		addTime(sd.v.Elapsed / 2)
	}
	var out []tacticalCandidate
	for _, t := range times {
		for _, cell := range sd.v.deviceCells {
			rule := sd.v.deviceRules[cell]
			if sd.v.deviceRules != nil {
				if _, ok := sd.v.deviceRules[cell]; !ok || t < rule.first {
					continue
				}
			}
			dup := false
			for _, ex := range sd.plan.DeviceSkills {
				if ex.Cell == cell && (ex.Time == t || math.Abs(ex.Time-t) < rule.charge) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			p := clonePlan(*sd.plan)
			p.DeviceSkills = append(p.DeviceSkills, core.DeviceSkillOrder{Cell: cell, Time: t})
			sort.SliceStable(p.DeviceSkills, func(i, j int) bool {
				return p.DeviceSkills[i].Time < p.DeviceSkills[j].Time
			})
			label := fmt.Sprintf("装置技能 %v@%.1fs", cell, t)
			p.Title = fmt.Sprintf("%d 人（%s）", len(sd.state), label)
			out = append(out, tacticalCandidate{state: sd.state, plan: p, label: label})
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// --- Remnant Redeployment ---

// buildZeroLeakRemnantRedeployCandidates redeploys dead DPS/wave-clear operators onto
// unused or vacated tiles when all waves were cleared with zero leaks but a boss/remnant
// survived until timeout or boss self-destruct. When vulnerable/remnant boss coordinates
// are known, tiles and facings aimed at those coordinates are prioritized, and paired
// medic cover is added under heavy casualties.
func buildZeroLeakRemnantRedeployCandidates(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	maxOps int,
	limit int,
	support ...string,
) []tacticalCandidate {
	if limit <= 0 || st == nil || sd.plan == nil || sd.v == nil {
		return nil
	}
	var out []tacticalCandidate
	if sd.v.Won || sd.v.Leaks > 1 || len(sd.v.CivilianLosses) > 0 {
		return out
	}
	facts := extractVerdictFacts(sd.v)
	history := deploymentHistory(*sd.plan, sd.v)
	pending := map[string]int{}
	lastOrder := map[string]core.DeployOrder{}
	for _, d := range sd.plan.Deploys {
		pending[d.Operator]++
		lastOrder[d.Operator] = d
	}
	for _, ev := range sd.v.Events {
		if ev.Kind == "deploy" {
			pending[eventOperatorName(ev.Who)]--
		}
	}
	occ := newOccupancyIndex(history, sd.v.replaceCells)

	// Keep each observed opening paired with its own target, even when
	// two bosses become vulnerable in the same frame.
	type aim struct {
		at    float64
		path  [][2]int
		Close *float64
	}
	var openings, secondary []aim
	for _, w := range sd.v.VulnerabilityWindows {
		at := math.Ceil(w.Open*10) / 10
		if at > 20 && at < sd.v.Elapsed-15 && (w.Close == nil || at < *w.Close) {
			target := aim{at, [][2]int{w.Cell}, w.Close}
			if b := sd.v.bossTargets[w.EnemyIndex]; b != nil && b.conditionalRebirth {
				secondary = append(secondary, target)
			} else {
				openings = append(openings, target)
			}
		}
	}
	sort.SliceStable(openings, func(i, j int) bool { return openings[i].at < openings[j].at })
	primary := openings
	if len(openings) == 0 {
		openings = secondary
	}
	// Prefer windows after the automatic opener queue finishes landing so bench
	// carries are not wasted on early cost-denied windows.
	var lastAuto float64
	for _, a := range history {
		if a.landed && sd.plan.Deploys[a.index].Time == nil {
			lastAuto = max(lastAuto, a.start)
		}
	}
	benchOpenings := slices.Clone(openings)
	if lastAuto > 0 && len(benchOpenings) > 1 {
		sort.SliceStable(benchOpenings, func(i, j int) bool {
			ai := benchOpenings[i].at >= lastAuto
			aj := benchOpenings[j].at >= lastAuto
			if ai != aj {
				return ai
			}
			return benchOpenings[i].at < benchOpenings[j].at
		})
	}
	var remaining [][2]int
	for _, rp := range sd.v.RemnantPositions {
		if !rp.Invincible {
			remaining = append(remaining, remnantPath([]RemnantPosRecord{rp})...)
		}
	}

	type spotChoice struct {
		pos         [2]int
		dir         string
		score       float64
		mustRetreat bool
		retreatAt   float64
	}
	minDistToPath := func(pos [2]int, path [][2]int) float64 {
		best := math.Inf(1)
		for _, pt := range path {
			d := math.Hypot(float64(pos[0]-pt[0]), float64(pos[1]-pt[1]))
			if d < best {
				best = d
			}
		}
		return best
	}
	// rankSpotsMerged evaluates permanent and finite-handoff (retreat-bounded)
	// placements together so an inferior permanently free tile (e.g. off-axis
	// skill-only corner) can never exclude a high-value direct-fire tile that
	// only needs a clean retreat before a later occupant arrives.
	rankSpotsMerged := func(activeRel, baseRel []Cell, spots [][2]int, target aim) []spotChoice {
		var retreatBound float64
		hasFinite := false
		if target.Close != nil && *target.Close > target.at+4 {
			if r := min(*target.Close+0.5, target.at+28); r < sd.v.Elapsed-10 {
				retreatBound = r
				hasFinite = true
			}
		}
		var choices []spotChoice
		for _, pos := range spots {
			perm := occ.IsFreeWindow(pos, target.at, math.Inf(1))
			finite := false
			if !perm && hasFinite {
				finite = occ.IsFreeWindow(pos, target.at, retreatBound)
			}
			if !perm && !finite {
				continue
			}
			dir, hits := bestPathFacing(activeRel, pos, target.path)
			if hits <= 0 {
				continue
			}
			baseHits := 0
			if len(baseRel) > 0 {
				if fp, err := Footprint(baseRel, dir, pos[0], pos[1]); err == nil {
					fpSet := make(map[[2]int]bool, len(fp))
					for _, c := range fp {
						fpSet[c] = true
					}
					for _, pt := range target.path {
						if fpSet[pt] {
							baseHits++
						}
					}
				}
			}
			dist := minDistToPath(pos, target.path)
			// Score prioritizes direct base-range reach (fires immediately without
			// waiting for skill), then active coverage, then proximity, with a
			// small tiebreak for permanent tiles.
			score := float64(hits)*10.0 + float64(baseHits)*15.0 - dist*1.5
			if perm {
				score += 0.5
			}
			ch := spotChoice{
				pos:         pos,
				dir:         dir,
				score:       score,
				mustRetreat: !perm,
			}
			if !perm {
				ch.retreatAt = retreatBound
			}
			choices = append(choices, ch)
		}
		sort.SliceStable(choices, func(i, j int) bool { return choices[i].score > choices[j].score })
		return choices
	}
	topology := newStageTopology(st)
	rangedSpots := topology.rangedSpots
	meleeSpots := topology.meleeSpots

	// A cycle consumes an existing alternative slot, never an extra batch slot.
	// Supports interior-window re-entry when cooldown finishes mid-window.
	cycle := func(base tacticalCandidate, ord core.DeployOrder, target aim, activeRel, baseRel []Cell, spots [][2]int) (tacticalCandidate, bool) {
		if len(primary) == 0 || target.Close == nil || *target.Close <= target.at+4 {
			return tacticalCandidate{}, false
		}
		retreat := *target.Close + 0.5
		if retreat > target.at+45 {
			retreat = target.at + 45
		}
		if retreat >= sd.v.Elapsed-10 {
			return tacticalCandidate{}, false
		}
		cd := respawnByOp[ord.Operator]
		if cd <= 0 {
			cd = 70
		}
		p := clonePlan(base.plan)
		p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: ord.Operator, Time: retreat})
		readyAt := math.Ceil((retreat+cd+0.5)*10) / 10
		for _, w := range primary {
			deployAt := w.at
			if deployAt < readyAt {
				if w.Close != nil && readyAt < *w.Close-6.0 {
					deployAt = readyAt
				} else {
					continue
				}
			}
			wAim := aim{at: deployAt, path: w.path, Close: w.Close}
			choices := rankSpotsMerged(activeRel, baseRel, spots, wAim)
			if len(choices) == 0 {
				continue
			}
			ch := choices[0]
			at := deployAt
			ord.Position, ord.Direction, ord.Time = ch.pos, ch.dir, &at
			p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)
			if ch.mustRetreat && ch.retreatAt > at+4 {
				p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: ord.Operator, Time: ch.retreatAt})
			}
			break
		}
		if p.Validate() != nil {
			return tacticalCandidate{}, false
		}
		base.plan = p
		base.label += fmt.Sprintf(" 撤退@%.1fs", retreat)
		return base, true
	}

	// 1. If we know vulnerable boss coordinates and have unused bench DPS operators,
	// try deploying a bench DPS onto the top target-aimed tile (including vacated
	// high-value cells) aligned with vulnerable windows (within distinct operator cap).
	if len(openings) > 0 && len(baseCands) > 0 {
		usedOps := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			usedOps[d.Operator] = true
		}
		if len(usedOps) < maxOps {
			benchSeen := map[string]bool{}
			var benchOps []CandidateRow
			for _, c := range baseCands {
				if usedOps[c.Operator] || benchSeen[c.Operator] {
					continue
				}
				r := roles[c.Operator]
				if r.IsVanguard || r.Profession == "MEDIC" {
					continue
				}
				benchSeen[c.Operator] = true
				benchOps = append(benchOps, c)
			}
			// Give every carry a first shot before revisiting any operator.
			sort.SliceStable(benchOps, func(i, j int) bool {
				a, b := benchOps[i], benchOps[j]
				if len(support) > 0 && (a.Operator == support[0]) != (b.Operator == support[0]) {
					return a.Operator == support[0]
				}
				ra, rb := roles[a.Operator], roles[b.Operator]
				if a.Value != b.Value {
					return a.Value > b.Value
				}
				if ra.Burst != rb.Burst {
					return ra.Burst
				}
				return ra.DeployCost > rb.DeployCost
			})
			benchLimit := max(1, limit/2)
			passes := min(max(3, len(benchOpenings)), 5)
			// An empty plan has no redeployment section. Enumerate initial
			// placements across windows, still rotating through all operators.
			if len(sd.plan.Deploys) == 0 {
				benchLimit = limit
				passes = max(2, len(benchOpenings))
			}
			next := make([]int, len(benchOps))
			cycles := make(map[int]tacticalCandidate)
			for pass := 0; pass < passes && len(out) < benchLimit; pass++ {
				for i, bc := range benchOps {
					if len(out) >= benchLimit {
						break
					}
					if cyc, ok := cycles[i]; ok {
						out = append(out, cyc)
						delete(cycles, i)
						continue
					}
					if next[i] >= len(benchOpenings) {
						continue
					}
					spots := rangedSpots
					if roles[bc.Operator].IsMelee {
						spots = meleeSpots
					}
					rr := resolvedRanges(bc, roster)
					rel, baseRel := rr.active, rr.basic
					for next[i] < len(benchOpenings) {
						target := benchOpenings[next[i]]
						next[i]++
						choices := rankSpotsMerged(rel, baseRel, spots, target)
						if len(choices) == 0 {
							continue
						}
						// Emit up to 2 spatially distinct top choices (e.g. best
						// direct-fire bounded tile + best permanent tile).
						emitted := 0
						for ci, ch := range choices {
							if ci >= 2 || len(out) >= benchLimit {
								break
							}
							at := target.at
							bcCopy := bc
							bcCopy.Position, bcCopy.Direction = ch.pos, ch.dir
							ord := planFromState(sd.plan.Stage, []CandidateRow{bcCopy}, roster).Deploys[0]
							ord.Time = &at
							p := clonePlan(*sd.plan)
							p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)
							baseCand := tacticalCandidate{
								state: append(slices.Clone(sd.state), bcCopy),
								plan:  p,
								label: fmt.Sprintf("板凳定点斩首 %s@%v@%.1fs", bcCopy.Operator, ch.pos, at),
							}
							if ch.mustRetreat {
								if cyc, ok := cycle(baseCand, ord, target, rel, baseRel, spots); ok {
									out = append(out, cyc)
									emitted++
								}
								continue
							}
							out = append(out, baseCand)
							emitted++
							if ci == 0 && pass+1 < passes && len(out) < benchLimit {
								if cyc, ok := cycle(baseCand, ord, target, rel, baseRel, spots); ok {
									cycles[i] = cyc
								}
							}
						}
						if emitted > 0 {
							break
						}
					}
				}
			}
		}
	}

	if len(out) >= limit {
		return out
	}
	var deadMedics []string
	for _, op := range slices.Sorted(maps.Keys(facts.deathTime)) {
		if pending[op] > 0 || respawnByOp[op] <= 0 {
			continue
		}
		if roles[op].Profession == "MEDIC" {
			if facts.deathTime[op]+respawnByOp[op]+1.0 < sd.v.Elapsed-15.0 {
				deadMedics = append(deadMedics, op)
			}
		}
	}

	for _, op := range slices.Sorted(maps.Keys(facts.deathTime)) {
		deathT := facts.deathTime[op]
		if pending[op] > 0 {
			continue
		}
		cd := respawnByOp[op]
		if cd <= 0 {
			continue
		}
		redepT := math.Ceil((deathT+cd+1.0)*10) / 10
		if redepT >= sd.v.Elapsed-15.0 {
			continue
		}
		r := roles[op]
		if r.Profession == "MEDIC" || r.IsVanguard {
			continue
		}
		spots := rangedSpots
		if r.IsMelee {
			spots = meleeSpots
		}
		baseOrd, ok := lastOrder[op]
		if !ok {
			continue
		}
		rr := resolvedRanges(CandidateRow{Operator: op, CharID: r.CharID, Skill: baseOrd.Skill}, roster)
		rel, baseRel := rr.active, rr.basic
		var aims []aim
		for _, target := range openings {
			if target.at >= redepT {
				aims = append(aims, target)
			} else if target.Close != nil && redepT < *target.Close-6.0 {
				// Cooldown finishes mid-window: allow interior-window re-entry.
				aims = append(aims, aim{at: redepT, path: target.path, Close: target.Close})
			}
		}
		if len(remaining) > 0 {
			aims = append(aims, aim{at: redepT, path: remaining})
		}
		added := 0
		for _, target := range aims {
			atTime := target.at
			choices := rankSpotsMerged(rel, baseRel, spots, target)
			for ci, ch := range choices {
				if ci >= 2 || (ci > 0 && len(aims) > 1) {
					break
				}
				at := atTime
				ret := baseOrd
				ret.Time = &at
				ret.Position = ch.pos
				ret.Direction = ch.dir
				p := clonePlan(*sd.plan)
				p.Deploys = insertTimedDeployOrdered(p.Deploys, ret)
				baseCand := tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("残局再部署补刀 %s@%v@%.1fs", op, ch.pos, at),
				}
				if ch.mustRetreat {
					if cyc, ok := cycle(baseCand, ret, target, rel, baseRel, spots); ok {
						out = append(out, cyc)
					}
					continue
				}
				out = append(out, baseCand)
				if ci == 0 && len(out) < limit {
					if cyc, ok := cycle(out[len(out)-1], ret, target, rel, baseRel, spots); ok {
						out = append(out, cyc)
					}
				}
				// Under heavy casualties, also pair top target-aimed ranged carry with a covering medic.
				if added == 0 && len(deadMedics) > 0 && sd.v.OperatorDeaths >= 4 && len(out) < limit {
					medOp := deadMedics[0]
					if medOrd, okM := lastOrder[medOp]; okM {
						medReady := facts.deathTime[medOp] + respawnByOp[medOp] + 1.0
						pairT := math.Ceil(math.Max(at, medReady)*10) / 10
						if pairT < sd.v.Elapsed-15.0 {
							medRange := solverSkillCells(CandidateRow{Operator: medOp, CharID: roles[medOp].CharID, Skill: medOrd.Skill}, roster)
							for _, mPos := range rangedSpots {
								if !occ.IsFreeWindow(mPos, pairT, math.Inf(1)) || mPos == ch.pos {
									continue
								}
								mDir, mSc := bestPathFacing(medRange, mPos, [][2]int{ch.pos})
								if mSc == 0 {
									continue
								}
								mt := pairT
								dt := pairT + 1.0
								mOrd := medOrd
								mOrd.Time = &mt
								mOrd.Position = mPos
								mOrd.Direction = mDir
								dOrd := baseOrd
								dOrd.Time = &dt
								dOrd.Position = ch.pos
								dOrd.Direction = ch.dir
								p2 := clonePlan(*sd.plan)
								p2.Deploys = insertTimedDeployOrdered(p2.Deploys, mOrd)
								p2.Deploys = insertTimedDeployOrdered(p2.Deploys, dOrd)
								out = append(out, tacticalCandidate{
									state: sd.state,
									plan:  p2,
									label: fmt.Sprintf("残局配奶补刀 %s+%s@%.1fs", medOp, op, mt),
								})
								break
							}
						}
					}
				}
				added++
				if len(out) >= limit {
					break
				}
			}
			if len(out) >= limit {
				break
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// --- Coordinated Skills, Retreats and Fast Drops ---

// 高难战术精修算子（LNS 阶段）：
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

// --- Deployment Repair ---

// Keep a successful opener running while its next expensive deployment waits.
// Search the actual path in travel order. Even a flag bearer can hold briefly
// before skill activation. Only a full replay decides whether it holds long enough.
func openingGap(sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex) []CandidateRow {
	if idx == nil || sd.v == nil || sd.v.Leaks < 1 || len(sd.v.LeakPaths) == 0 || len(sd.state) < 2 {
		return nil
	}
	path := sd.v.LeakPaths[0]
	for _, other := range sd.v.LeakPaths[1:] {
		if other.Time < path.Time {
			path = other
		}
	}
	if path.IsFlying || len(path.Visits) < 2 {
		return nil
	}
	deployed := extractVerdictFacts(sd.v).firstDeployTime
	first, ok := deployed[sd.state[0].Operator]
	if !ok || first >= path.Time {
		return nil
	}
	if second, ok := deployed[sd.state[1].Operator]; ok && second < path.Time {
		return nil
	}
	opSlot := map[string]int{}
	occupied := map[[2]int]bool{}
	for i, c := range sd.state {
		opSlot[c.Operator] = i
		occupied[c.Position] = true
	}
	// A deployment at t=0 can leave some initial DP unspent.
	spare := 0.0
	if cost := roles[sd.state[0].Operator].DeployCost; first == 0 && cost > 0 {
		spare = max(0, idx.initialCost-float64(cost))
	}
	step := idx.costIncreaseTime
	if len(sd.v.stints) > 0 {
		spare = idx.availableDP(sd.v, first)
		step = sd.v.dpStep
	}
	type choice struct {
		row   CandidateRow
		delta float64
	}
	var candidates []choice
	for _, e := range idx.entries {
		c := e.cand
		r := roles[c.Operator]
		if !r.IsMelee || r.Block <= 0 || r.DeployCost <= 0 || (r.NoGroundBlockOnSkill && !r.IsFlagBearer) {
			continue
		}
		// Allow unused bench operators OR operators queued after the first leak
		// (so a late-queued vanguard/blocker can be promoted & relocated to slot 1).
		if slot, exists := opSlot[c.Operator]; exists {
			if slot < 2 {
				continue
			}
			if depT, wasDep := deployed[c.Operator]; wasDep && depT < path.Time {
				continue
			}
			if occupied[c.Position] && c.Position != sd.state[slot].Position {
				continue
			}
		} else if occupied[c.Position] {
			continue
		}
		if len(sd.v.stints) == 0 && idx.initialMaxCost > 0 && float64(r.DeployCost) > idx.initialMaxCost {
			continue
		}
		eta := first + max(0, float64(r.DeployCost)-spare)*step
		for i, u := range path.Visits {
			if u.Cell != c.Position {
				continue
			}
			end := path.Time
			if i+1 < len(path.Visits) {
				end = path.Visits[i+1].At
			}
			// Rank plausible arrivals first, retain uncertain ones for replay.
			delta := end - eta
			if delta < 0 {
				delta = path.Time - delta
			}
			candidates = append(candidates, choice{c, delta})
			break
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if roles[a.row.Operator].IsVanguard != roles[b.row.Operator].IsVanguard {
			return roles[a.row.Operator].IsVanguard
		}
		return a.delta < b.delta
	})
	limit := 6
	if sd.v.Won && sd.v.Leaks == 1 {
		limit = 12
	}
	var out []CandidateRow
	for _, a := range candidates {
		out = append(out, a.row)
		if len(out) == limit {
			break
		}
	}
	return out
}

func buildOpeningGapCandidates(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	var gap []tacticalCandidate
	for _, c := range openingGap(sd, roles, idx) {
		existing := -1
		for i, prev := range sd.state {
			if prev.Operator == c.Operator {
				existing = i
				break
			}
		}
		var next []CandidateRow
		if existing >= 2 {
			next = make([]CandidateRow, 0, len(sd.state))
			next = append(next, sd.state[0], c)
			next = append(next, sd.state[1:existing]...)
			next = append(next, sd.state[existing+1:]...)
		} else if existing < 0 && len(sd.state) < maxOps {
			next = append([]CandidateRow{sd.state[0], c}, sd.state[1:]...)
		} else {
			continue
		}
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		gap = append(gap, tacticalCandidate{state: next, plan: p, label: "开局间隙拦截 " + c.Operator})
	}
	return gap
}

// When a wave overwhelms several lanes, a strong unit may be facing the
// wrong lane or be waiting behind a long deployment queue. Reconsider each
// core independently, including placements outside the static dwell shortlist.
func waveRepairs(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || sd.v.Won || sd.v.TimedOut || len(sd.v.LeakPaths) < 2 || sd.v.Deployed < 5 {
		return nil
	}
	leak, _ := firstLeakInfo(sd.v)
	if leak <= 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		occupied[c.Position] = true
	}
	facts := extractVerdictFacts(sd.v)
	var out []tacticalCandidate
	push := func(seq []CandidateRow, c CandidateRow) {
		p := planFromStatePreservingTactics(st.LevelID, seq, sd.plan, roster)
		out = append(out, tacticalCandidate{state: seq, plan: p, label: fmt.Sprintf("波次防守 %s@%v", c.Operator, c.Position)})
	}
	prefix := 0
	for prefix < len(sd.state) && roles[sd.state[prefix].Operator].IsVanguard {
		prefix++
	}
	for i, c := range sd.state {
		r := roles[c.Operator]
		if !r.WaveClear && r.Profession != "TANK" {
			continue
		}
		if at, ok := facts.firstDeployTime[c.Operator]; ok && at < leak-8 {
			continue
		}
		for j := i - 1; j >= prefix; j-- {
			at, ok := facts.firstDeployTime[sd.state[j].Operator]
			if !ok || at > leak {
				continue
			}
			next := append([]CandidateRow(nil), sd.state...)
			copy(next[j+1:i+1], sd.state[j:i])
			next[j] = c
			push(next, c)
		}
	}
	// Round-robin across deployed damage dealers so a large footprint or
	// one operator's many legal tiles cannot exhaust the neighborhood.
	var groups [][]CandidateRow
	var slots []int
	for i, c := range sd.state {
		if !roles[c.Operator].WaveClear {
			continue
		}
		at, ok := facts.firstDeployTime[c.Operator]
		if !ok {
			continue
		}
		var options []CandidateRow
		for _, e := range idx.entries {
			a := e.cand
			if a.Operator != c.Operator || a.Skill != c.Skill || (occupied[a.Position] && a.Position != c.Position) || (a.Position == c.Position && a.Direction == c.Direction) {
				continue
			}
			score := 0
			for _, path := range sd.v.LeakPaths {
				for _, u := range path.Visits {
					if u.At >= at && (e.coverSet[u.Cell] || (e.isMelee && !path.IsFlying && a.Position == u.Cell)) {
						score++
					}
				}
			}
			if score > 0 {
				a.Value = float64(score)
				options = append(options, a)
			}
		}
		sort.SliceStable(options, func(a, b int) bool { return options[a].Value > options[b].Value })
		groups = append(groups, options)
		slots = append(slots, i)
	}
	for j := 0; ; j++ {
		before := len(out)
		for k, g := range groups {
			if j >= len(g) {
				continue
			}
			next := append([]CandidateRow(nil), sd.state...)
			next[slots[k]] = g[j]
			push(next, g[j])
		}
		if len(out) == before {
			break
		}
	}
	return out
}

// When a multi-lane wave collapses with heavy operator casualties, swap a
// rapid-death or tail non-core slot for an unused bench medic or main tank
// and insert it ahead of the first casualty wave.
func waveBenchSurvivalRepairs(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	allyPool *allyCoveragePool,
	roster *core.RosterRead,
) []tacticalCandidate {
	if st == nil || sd.v == nil || sd.v.Won || sd.v.TimedOut || sd.v.OperatorDeaths < 4 || len(sd.state) < 5 {
		return nil
	}
	if sd.v.Leaks < 2 && len(sd.v.LeakPaths) < 2 && hasDeployedMedic(sd, roles) {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	usedOp := make(map[string]bool, len(sd.state))
	for _, c := range sd.state {
		usedOp[c.Operator] = true
	}
	// Pick up to 2 replaceable slots: rapid deaths or non-core tail slots.
	var dropSlots []int
	for i, c := range sd.state {
		if dt, died := facts.deathTime[c.Operator]; died {
			if depT, ok := facts.lastDeployTime[c.Operator]; ok && dt-depT <= 15.0 && !roles[c.Operator].WaveClear && roles[c.Operator].Profession != "MEDIC" {
				dropSlots = append(dropSlots, i)
			}
		}
	}
	for i := len(sd.state) - 1; i >= 0 && len(dropSlots) < 2; i-- {
		c := sd.state[i]
		r := roles[c.Operator]
		if r.WaveClear || r.Profession == "MEDIC" || r.IsVanguard {
			continue
		}
		dup := false
		for _, prev := range dropSlots {
			if prev == i {
				dup = true
				break
			}
		}
		if !dup {
			dropSlots = append(dropSlots, i)
		}
	}
	if len(dropSlots) == 0 {
		return nil
	}

	prefix := 0
	for prefix < len(sd.state) && roles[sd.state[prefix].Operator].IsVanguard {
		prefix++
	}
	var out []tacticalCandidate
	for _, drop := range dropSlots {
		rem := make([]CandidateRow, 0, len(sd.state)-1)
		rem = append(rem, sd.state[:drop]...)
		rem = append(rem, sd.state[drop+1:]...)
		usedPos := make(map[[2]int]bool, len(rem))
		for _, c := range rem {
			usedPos[c.Position] = true
		}
		remSeed := sd
		remSeed.state = rem
		var bench []CandidateRow
		seenBench := map[string]bool{}
		add := func(c CandidateRow) {
			if usedOp[c.Operator] || usedPos[c.Position] {
				return
			}
			k := fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
			if seenBench[k] {
				return
			}
			seenBench[k] = true
			bench = append(bench, c)
		}
		if allyPool != nil {
			for _, h := range expandDeathDrivenHealers(remSeed, allyPool, usedOp, usedPos, 2, 4) {
				add(h)
			}
		}
		for _, c := range baseCands {
			if len(bench) >= 10 {
				break
			}
			r := roles[c.Operator]
			if !usedOp[c.Operator] && (r.Profession == "MEDIC" || r.Profession == "TANK" || r.WaveClear) {
				add(c)
			}
		}
		insertPositions := []int{}
		seenPos := map[int]bool{}
		for _, pos := range []int{min(prefix+3, len(rem)), drop, min(prefix+2, len(rem)), prefix} {
			if pos < 0 || pos > len(rem) || seenPos[pos] {
				continue
			}
			seenPos[pos] = true
			insertPositions = append(insertPositions, pos)
		}
		for _, bc := range bench {
			for _, pos := range insertPositions {
				next := make([]CandidateRow, 0, len(rem)+1)
				next = append(next, rem[:pos]...)
				next = append(next, bc)
				next = append(next, rem[pos:]...)
				p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
				out = append(out, tacticalCandidate{
					state: next,
					plan:  p,
					label: fmt.Sprintf("高压替补保活 %s@%v", bc.Operator, bc.Position),
				})
				if len(out) >= 36 {
					return out
				}
			}
		}
	}
	return out
}

// A hidden enemy can walk past a blocker before it deploys. Move the
// blocker downstream without changing the queue, or time a reserve by
// inserting it as late as possible before the first reachable crossing.
func hiddenCrossings(st *Stage, sd scoredState, roles map[string]opRoleInfo, skills map[string][]altSkillChoice, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || !sd.v.Won || len(sd.v.LeakPaths) == 0 {
		return nil
	}
	path := sd.v.LeakPaths[0]
	if !path.Hidden || path.IsFlying || len(path.Visits) < 2 {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	used := map[string]bool{}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		used[c.Operator] = true
		occupied[c.Position] = true
	}
	legal := map[[2]int]bool{}
	for _, pos := range st.Map.MeleeSpots() {
		legal[pos] = true
	}
	var out []tacticalCandidate
	push := func(next []CandidateRow, c CandidateRow) {
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: p, label: fmt.Sprintf("过格阻挡 %s@%v", c.Operator, c.Position)})
	}
	for i, c := range sd.state {
		r := roles[c.Operator]
		at, ok := facts.firstDeployTime[c.Operator]
		if !ok || !r.IsMelee || r.NoGroundBlockOnSkill || r.Block <= 0 {
			continue
		}
		missed := false
		for j, u := range path.Visits {
			if u.Cell == c.Position && j+1 < len(path.Visits) && path.Visits[j+1].At <= at {
				missed = true
			}
			if !missed || !legal[u.Cell] || occupied[u.Cell] || (j+1 < len(path.Visits) && path.Visits[j+1].At <= at) {
				continue
			}
			c.Position = u.Cell
			next := append([]CandidateRow(nil), sd.state...)
			next[i] = c
			push(next, c)
			for _, s := range skills[c.Operator] {
				if s.Skill == c.Skill {
					continue
				}
				alt := append([]CandidateRow(nil), next...)
				alt[i].Skill, alt[i].SkillLevel, alt[i].Mastery = s.Skill, s.SkillLevel, s.Mastery
				push(alt, alt[i])
			}
			break
		}
	}
	if len(sd.state) >= maxOps || idx.costIncreaseTime <= 0 {
		return out
	}
	for _, u := range path.Visits {
		if !legal[u.Cell] || occupied[u.Cell] {
			continue
		}
		for _, e := range idx.entries {
			c := e.cand
			r := roles[c.Operator]
			if c.Position != u.Cell || used[c.Operator] || !r.IsMelee || !r.IsVanguard || r.Block <= 0 || r.DeployCost <= 0 {
				continue
			}
			// One DP tick allows for cost reductions from potential.
			for i := len(sd.state); i > 0; i-- {
				at, ok := facts.firstDeployTime[sd.state[i-1].Operator]
				if !ok || at+float64(r.DeployCost-1)*idx.costIncreaseTime > u.At {
					continue
				}
				next := append([]CandidateRow(nil), sd.state[:i]...)
				next = append(next, c)
				push(append(next, sd.state[i:]...), c)
				used[c.Operator] = true
				break
			}
		}
	}
	return out
}

// --- Tactical Windows ---

type barrageWindow struct{ start, end float64 }

func completedBarrages(events []Event) []barrageWindow {
	type source struct {
		index int
		name  string
	}
	starts := map[source]float64{}
	var windows []barrageWindow
	for _, ev := range events {
		key := source{ev.enemyIndex, ev.Who}
		switch ev.Kind {
		case "main_reunion_bsnake_screen_start":
			starts[key] = ev.T
		case "main_reunion_bsnake_screen_end", "main_reunion_bsnake_final_death":
			if start, ok := starts[key]; ok {
				windows = append(windows, barrageWindow{start, ev.T})
				delete(starts, key)
			}
		}
	}
	return windows
}

type routeVisit struct {
	Cell [2]int
	At   float64
}

// Use only departures observed after the last planned deployment. Reject
// outstanding orders: a later deployment can invalidate the cooldown window.
func routeReturns(sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, cooldown map[string]float64, limit int) []tacticalCandidate {
	return routeReturnsWithMedic(nil, sd, roles, nil, idx, cooldown, limit)
}

func routeReturnsWithMedic(st *Stage, sd scoredState, roles map[string]opRoleInfo, allyPool *allyCoveragePool, idx *leakRouteIndex, cooldown map[string]float64, limit int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || limit <= 0 {
		return nil
	}
	pending := map[string]int{}
	left := map[string]float64{}

	topology := newStageTopology(st)
	for _, d := range sd.plan.Deploys {
		pending[d.Operator]++
	}
	barrageWindows := completedBarrages(sd.v.Events)
	for _, ev := range sd.v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			pending[name]--
			delete(left, name)
		case "death", "retreat":
			left[name] = ev.T
		}
	}
	inBarrage := func(t float64) bool {
		for _, w := range barrageWindows {
			if t >= w.start-1.0 && t <= w.end {
				return true
			}
		}
		return false
	}
	// Track when each previously used tile became free (+Inf if still occupied or pending).
	// Route returns retain their timing margins even on replaceable tiles.
	occ := newOccupancyIndexWithOptions(deploymentHistory(*sd.plan, sd.v), nil, occupancyOptions{lastOrderOnly: true})
	allowVacated := st != nil
	type option struct {
		d        core.DeployOrder
		extra    *core.DeployOrder
		score    int
		visitIdx int
	}
	// Collect ready dead/retreated medics for pairing with melee blockers.
	type deadMedic struct {
		ord   core.DeployOrder
		ready float64
	}
	var deadMedics []deadMedic
	if allyPool != nil {
		seenMed := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			if seenMed[name] || roles[name].Profession != "MEDIC" || pending[name] != 0 || cooldown[name] <= 0 {
				continue
			}
			exit, ok := left[name]
			if !ok {
				continue
			}
			seenMed[name] = true
			deadMedics = append(deadMedics, deadMedic{ord: d, ready: exit + cooldown[name] + 0.5})
		}
		sort.SliceStable(deadMedics, func(i, j int) bool {
			if deadMedics[i].ready != deadMedics[j].ready {
				return deadMedics[i].ready < deadMedics[j].ready
			}
			return deadMedics[i].ord.Operator < deadMedics[j].ord.Operator
		})
	}
	var groups [][]option
	for _, leak := range sd.v.LeakPaths {
		if leak.IsFlying {
			continue
		}
		var opts, fire []option
		seen := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			exit, ok := left[name]
			r := roles[name]
			if !ok || pending[name] != 0 || cooldown[name] <= 0 || seen[name] {
				continue
			}
			seen[name] = true
			if !r.IsMelee {
				if leak.Hidden {
					continue
				}
				for _, e := range idx.entries {
					c := e.cand
					if c.Operator != name || c.Skill != d.Skill {
						continue
					}
					minReady := exit + cooldown[name]
					if freeAt, used := occ.BusyUntil(c.Position); used {
						if !allowVacated {
							continue
						}
						if math.IsInf(freeAt, 1) {
							continue
						}
						if freeAt+0.5 > minReady {
							minReady = freeAt + 0.5
						}
					}
					hits := 0
					at := 0.0
					for _, u := range leak.Visits {
						if u.At < leak.RevealAt || u.At < minReady || !e.coverSet[u.Cell] {
							continue
						}
						if hits == 0 {
							at = max(minReady, u.At-3)
						}
						hits++
					}
					if hits == 0 || at >= leak.Time {
						continue
					}
					ret := d
					ret.Position = c.Position
					ret.Direction = c.Direction
					ret.Time = &at
					fire = append(fire, option{d: ret, score: hits})
				}
				continue
			}
			if r.IsFlagBearer || r.NoGroundBlockOnSkill {
				continue
			}
			for j, v := range leak.Visits {
				at := v.At - 0.5
				segEnd := leak.Time
				if j+1 < len(leak.Visits) {
					segEnd = leak.Visits[j+1].At
				}
				readyAt := exit + cooldown[name]
				if freeAt, used := occ.BusyUntil(v.Cell); used {
					if !allowVacated {
						continue
					}
					if math.IsInf(freeAt, 1) {
						continue
					}
					earliest := max(at, nextDeploymentTime(freeAt), readyAt)
					if earliest >= segEnd-0.5 || earliest >= leak.Time-0.5 {
						continue
					}
					at = earliest
				} else if allowVacated && at < readyAt && readyAt <= segEnd-2.0 && readyAt < leak.Time-0.5 {
					// Enemy lingered on an unoccupied tile (e.g. blocked by a summon or waiting)
					// until the operator finished cooldown; deploy right as they become ready.
					at = readyAt
				}
				if at < exit+cooldown[name] || v.At < leak.RevealAt || inBarrage(at) {
					continue
				}
				best := -1
				var dir string
				for _, e := range idx.entries {
					if e.cand.Operator != name || e.cand.Position != v.Cell || e.cand.Skill != d.Skill {
						continue
					}
					score := 0
					for k, u := range leak.Visits {
						if e.coverSet[u.Cell] {
							score++
							if k == j-1 {
								score += 3
							}
						}
					}
					if score > best {
						best, dir = score, e.cand.Direction
					}
				}
				if best < 0 {
					if topology.CanDeployMelee(v.Cell) {
						best = 1
						if r.Block >= 2 {
							best += 2
						}
						dir = "Left"
						if j > 0 {
							dx := leak.Visits[j-1].Cell[0] - v.Cell[0]
							dy := leak.Visits[j-1].Cell[1] - v.Cell[1]
							if dx > 0 {
								dir = "Right"
							} else if dx < 0 {
								dir = "Left"
							} else if dy > 0 {
								dir = "Down"
							} else if dy < 0 {
								dir = "Up"
							}
						}
					} else {
						continue
					}
				}
				if fastRedeploy(cooldown[name]) {
					best += 10
				}
				ret := d
				ret.Position = v.Cell
				ret.Direction = dir
				ret.Time = &at
				opts = append(opts, option{d: ret, score: best, visitIdx: j})
			}
		}
		sort.SliceStable(opts, func(i, j int) bool { return opts[i].score > opts[j].score })
		// Diversify melee options by operator (round-robin) so one fast-redeploy
		// operator cannot monopolize all slots ahead of heavy blockers/DPS.
		if len(opts) > 1 {
			byOp := map[string][]option{}
			var opOrder []string
			for _, o := range opts {
				if _, ok := byOp[o.d.Operator]; !ok {
					opOrder = append(opOrder, o.d.Operator)
				}
				byOp[o.d.Operator] = append(byOp[o.d.Operator], o)
			}
			diversified := make([]option, 0, len(opts))
			for idxOp := 0; len(diversified) < len(opts); idxOp++ {
				progressed := false
				for _, op := range opOrder {
					if idxOp < len(byOp[op]) {
						diversified = append(diversified, byOp[op][idxOp])
						progressed = true
					}
				}
				if !progressed {
					break
				}
			}
			opts = diversified
		}
		sort.SliceStable(fire, func(i, j int) bool { return fire[i].score > fire[j].score })
		var paired []option
		if len(deadMedics) > 0 && len(opts) > 0 {
			for bi := 0; bi < len(opts) && bi < 4 && len(paired) < 8; bi++ {
				bo := opts[bi]
				if allyPool.rejectHealing[bo.d.Operator] || liveHealingCover(sd, allyPool, bo.d.Operator, *bo.d.Time)[bo.d.Position] {
					continue
				}
				medsForBlocker := 0
				for _, dm := range deadMedics {
					if medsForBlocker >= 2 || len(paired) >= 8 {
						break
					}
					if dm.ready >= leak.Time-2.0 {
						continue
					}
					var bestEntry *allyCoverageEntry
					bestReused := false
					bestFreeAt := 0.0
					for ei := range allyPool.entries {
						e := &allyPool.entries[ei]
						if !e.isMedic || e.cand.Operator != dm.ord.Operator || e.cand.Skill != dm.ord.Skill {
							continue
						}
						if e.cand.Position == bo.d.Position || !e.coverSet[bo.d.Position] {
							continue
						}
						reusedMed := false
						freeAt := 0.0
						if fa, used := occ.BusyUntil(e.cand.Position); used {
							if !allowVacated {
								continue
							}
							if math.IsInf(fa, 1) || fa+0.5 >= leak.Time-1.5 {
								continue
							}
							reusedMed = true
							freeAt = fa
						}
						if bestEntry == nil || e.allyTiles > bestEntry.allyTiles {
							bestEntry = e
							bestReused = reusedMed
							bestFreeAt = freeAt
						}
					}
					if bestEntry == nil {
						continue
					}
					mt := dm.ready
					if bestReused && bestFreeAt+0.5 > mt {
						mt = bestFreeAt + 0.5
					}
					if bo.d.Time != nil && *bo.d.Time > mt {
						mt = *bo.d.Time
					}
					if mt >= leak.Time-1.5 {
						continue
					}
					medOrd := dm.ord
					medOrd.Position = bestEntry.cand.Position
					medOrd.Direction = bestEntry.cand.Direction
					medOrd.Time = &mt
					paired = append(paired, option{d: bo.d, extra: &medOrd, score: bo.score + 5})
					medsForBlocker++
				}
			}
		}
		if len(paired) > 0 {
			groups = append(groups, paired)
		}
		if len(opts) > 0 {
			groups = append(groups, opts)
		}
		if len(fire) > 0 {
			groups = append(groups, fire)
		}
	}
	var out []tacticalCandidate
	for i := 0; len(out) < limit; i++ {
		added := false
		for _, g := range groups {
			if i >= len(g) {
				continue
			}
			added = true
			d := g[i].d
			p := clonePlan(*sd.plan)
			p.Deploys = append(p.Deploys, d)
			if g[i].extra != nil {
				p.Deploys = append(p.Deploys, *g[i].extra)
				p.Title = fmt.Sprintf("过格配奶拦截 %s+%s@%.2fs %v", d.Operator, g[i].extra.Operator, *d.Time, d.Position)
			} else {
				p.Title = fmt.Sprintf("过格拦截 %s@%.2fs %v", d.Operator, *d.Time, d.Position)
			}
			out = append(out, tacticalCandidate{label: p.Title, plan: p, state: sd.state})
			if len(out) == limit {
				break
			}
		}
		if !added {
			break
		}
	}
	return out
}

// A surviving escort can keep a cleared map active. Try withdrawing its
// blockers, then all deployed operators if another block lies downstream.
func releaseEscorts(sd scoredState) []tacticalCandidate {
	v := sd.v
	if sd.plan == nil || v == nil || !v.TimedOut || len(v.escortBlockers) == 0 || v.clearableRemnants() != 0 || v.SpawnsPlaced != v.SpawnsTotal {
		return nil
	}
	live := map[string]float64{}
	for _, ev := range v.Events {
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			live[name] = ev.T
		case "retreat", "death":
			delete(live, name)
		}
	}
	var out []tacticalCandidate
	for _, all := range []bool{false, true} {
		p := clonePlan(*sd.plan)
		added := map[string]bool{}
		for _, d := range sd.plan.Deploys {
			name := d.Operator
			t, ok := live[name]
			if !ok || added[name] || (!all && !slices.Contains(v.escortBlockers, name)) {
				continue
			}
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: name, Time: max(v.lastHostile, t) + 1})
			added[name] = true
		}
		if len(added) > 0 {
			p.Title = "清场后撤退放行"
			out = append(out, tacticalCandidate{state: sd.state, plan: p, label: p.Title})
		}
		if len(added) == len(live) {
			break
		}
	}
	return out
}

// A late collapse may leave the best partial squad without a DP generator.
// Try adding a bench vanguard before the opener, preserving timed actions.
func frontVanguards(st *Stage, sd scoredState, base []CandidateRow, roles map[string]opRoleInfo, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if st == nil || len(sd.state) >= maxOps || len(sd.state) == 0 || sd.v == nil || sd.v.Life > 0 {
		return nil
	}
	occupied := map[[2]int]bool{}
	for _, c := range sd.state {
		if roles[c.Operator].IsVanguard {
			return nil
		}
		occupied[c.Position] = true
	}
	var out []tacticalCandidate
	count := map[string]int{}
	for _, c := range base {
		if !roles[c.Operator].IsVanguard || occupied[c.Position] || count[c.Operator] >= 2 {
			continue
		}
		count[c.Operator]++
		next := append([]CandidateRow{c}, sd.state...)
		p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
		out = append(out, tacticalCandidate{state: next, plan: p, label: "补入先锋 " + c.Operator})
	}
	return out
}

// Truncate only repeat deployments that fall after the terminal frame.
// Removing an initial deployment could change squad passives or minOps.
func withoutLateReturns(p core.PlayPlan, v *Verdict) (core.PlayPlan, bool) {
	if v == nil || v.Deployed >= len(p.Deploys) {
		return p, false
	}
	seen := map[string]bool{}
	var drop []int
	for i, d := range p.Deploys {
		if seen[d.Operator] && d.Time != nil && actionFrame(*d.Time) > actionFrame(v.Elapsed) {
			drop = append(drop, i)
		}
		seen[d.Operator] = true
	}
	out := p
	if len(drop) == 0 || len(p.Deploys)-len(drop) != v.Deployed || !pruneDeployIndices(&out, drop) {
		return p, false
	}
	out.Title = fmt.Sprintf("%d 人（按实战结束时间截取）", len(seen))
	return out, true
}

// Try an on-deploy attacker in a measured gap between deployments. A
// scheduled return occupying the intercept tile can be exchanged, but
// initial deployments and later orders stay intact for full simulation.
func gapDrops(sd scoredState, idx *leakRouteIndex, cd map[string]float64, roles map[string]opRoleInfo, limit int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || limit <= 0 {
		return nil
	}
	p := sd.plan
	used := map[[2]int]int{}
	first := map[string]int{}
	for i, d := range p.Deploys {
		used[d.Position] = i
		if _, ok := first[d.Operator]; !ok {
			first[d.Operator] = i
		}
	}
	var out []tacticalCandidate
	for i, d := range p.Deploys {
		name := d.Operator
		r := roles[name]
		if first[name] != i || !r.IsMelee || r.NoGroundBlockOnSkill || !fastRedeploy(cd[name]) {
			continue
		}
		type gap struct{ from, until float64 }
		var windows []gap
		count := 0
		last := -1.0
		for _, ev := range sd.v.Events {
			if eventOperatorName(ev.Who) != name {
				continue
			}
			switch ev.Kind {
			case "deploy":
				count++
				if last >= 0 {
					windows = append(windows, gap{last + cd[name], ev.T - cd[name]})
				}
				last = -1
			case "death", "retreat":
				last = ev.T
			}
		}
		for _, a := range p.Deploys {
			if a.Operator == name {
				count--
			}
		}
		if count != 0 {
			continue
		}
		if last >= 0 {
			windows = append(windows, gap{last + cd[name], sd.v.Elapsed})
		}
		for _, leak := range sd.v.LeakPaths {
			if leak.IsFlying {
				continue
			}
			for j := len(leak.Visits) - 1; j >= 0; j-- {
				u := leak.Visits[j]
				old, occupied := used[u.Cell]
				if occupied {
					prev := p.Deploys[old]
					if prev.Time == nil || old == first[prev.Operator] || prev.Operator == name || *prev.Time > leak.Time {
						continue
					}
				}
				dir := ""
				for _, e := range idx.entries {
					if e.cand.Operator == name && e.cand.Position == u.Cell && e.cand.Skill == d.Skill {
						if dir == "" {
							dir = e.cand.Direction
						}
						if j > 0 && e.coverSet[leak.Visits[j-1].Cell] {
							dir = e.cand.Direction
							break
						}
					}
				}
				if dir == "" {
					continue
				}
				end := leak.Time
				if j+1 < len(leak.Visits) {
					end = leak.Visits[j+1].At
				}
				for _, at := range []float64{u.At - 0.5, u.At + 0.5, end - 1} {
					if at >= end || at < leak.RevealAt {
						continue
					}
					for _, w := range windows {
						if at < w.from || at >= w.until {
							continue
						}
						next := clonePlan(*p)
						ret := d
						ret.Position = u.Cell
						ret.Direction = dir
						when := at
						ret.Time = &when
						if occupied {
							next.Deploys[old] = ret
						} else {
							next.Deploys = append(next.Deploys, ret)
						}
						next.Title = fmt.Sprintf("窗口空降 %s@%.2fs %v", name, at, u.Cell)
						out = append(out, tacticalCandidate{state: sd.state, plan: next, label: next.Title})
						if len(out) >= limit {
							return out
						}
					}
				}
			}
		}
	}
	return out
}

// Reserve damage for 1–2 medium/long leaks without delaying the opener. Rank
// tiles by actual time in range, testing early/late timed drops plus a queued
// tail drop (Time=nil) so DP-tight stages still land the extra carry cleanly.
func reserveFire(sd scoredState, idx *leakRouteIndex, roster *core.RosterRead, maxOps int) []tacticalCandidate {
	if sd.plan == nil || sd.v == nil || idx == nil || roster == nil || len(sd.state) >= maxOps || len(sd.v.LeakPaths) == 0 || len(sd.v.LeakPaths) > 2 {
		return nil
	}
	used := map[string]bool{}
	occupied := map[[2]int]bool{}
	for _, d := range sd.plan.Deploys {
		used[d.Operator] = true
		occupied[d.Position] = true
	}
	byName := map[string]core.RosterEntry{}
	for _, e := range roster.Entries {
		byName[e.Name] = e
	}
	// An appended automatic order cannot jump an observed queue predecessor.
	var lastAuto float64
	for _, a := range deploymentHistory(*sd.plan, sd.v) {
		if a.landed && sd.plan.Deploys[a.index].Time == nil {
			lastAuto = max(lastAuto, a.start)
		}
	}
	var out []tacticalCandidate
	seenTail := map[string]bool{}
	for _, leak := range sd.v.LeakPaths {
		if leak.Hidden || len(leak.Visits) < 2 || leak.Time-leak.Visits[0].At < 15 {
			continue
		}
		// The full path dominates every suffix for nonnegative dwell scores.
		type choice struct {
			row       CandidateRow
			at, score float64
		}
		best := map[string]choice{}
		var order []string
		for _, e := range idx.entries {
			c := e.cand
			if used[c.Operator] || occupied[c.Position] || e.isVanguard {
				continue
			}
			score, at := 0.0, 0.0
			for j, u := range leak.Visits {
				if !e.coverSet[u.Cell] && !(e.isMelee && u.Cell == c.Position) {
					continue
				}
				end := leak.Time
				if j+1 < len(leak.Visits) {
					end = leak.Visits[j+1].At
				}
				t := max(u.At, leak.RevealAt)
				if t >= end {
					continue
				}
				if score == 0 {
					at = max(0, t-5)
				}
				score += end - t
			}
			if score <= best[c.Operator].score {
				continue
			}
			if _, ok := best[c.Operator]; !ok {
				order = append(order, c.Operator)
			}
			best[c.Operator] = choice{c, at, score}
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := order[i], order[j]
			if best[a].score != best[b].score {
				return best[a].score > best[b].score
			}
			return a < b
		})
		// Emit timed drops first so a short quota can reach more operators.
		for _, name := range order {
			b := best[name]
			next := clonePlan(*sd.plan)
			next.Deploys = append(next.Deploys, deployOrderFromCand(b.row, byName, &b.at))
			next.Title = fmt.Sprintf("后备输出 %s@%.2fs %v", name, b.at, b.row.Position)
			out = append(out, tacticalCandidate{state: append(slices.Clone(sd.state), b.row), plan: next, label: next.Title})
		}
		if actionFrame(lastAuto) > actionFrame(leak.Time) {
			continue
		}
		for _, name := range order {
			b := best[name]
			tailKey := fmt.Sprintf("%s@%v:%s", name, b.row.Position, b.row.Direction)
			if !seenTail[tailKey] {
				seenTail[tailKey] = true
				next := clonePlan(*sd.plan)
				next.Deploys = append(next.Deploys, deployOrderFromCand(b.row, byName, nil))
				next.Title = fmt.Sprintf("后备输出(队尾) %s %v", name, b.row.Position)
				out = append(out, tacticalCandidate{state: append(slices.Clone(sd.state), b.row), plan: next, label: next.Title})
			}
		}
	}
	return out
}

// Keep the best drop for the requested support within the batch. If none
// is available, prefer the most expensive carry, breaking ties by value.
func prioritizeReserve(plans []tacticalCandidate, quota int, support string, roles map[string]opRoleInfo) {
	if quota <= 0 || len(plans) <= quota {
		return
	}
	best := 0
	for i, c := range plans {
		row := c.state[len(c.state)-1]
		if row.Operator == support {
			best = i
			break
		}
		prev := plans[best].state
		other := prev[len(prev)-1]
		cost, prevCost := roles[row.Operator].DeployCost, roles[other.Operator].DeployCost
		if cost > prevCost || cost == prevCost && row.Value > other.Value {
			best = i
		}
	}
	if best >= quota {
		c := plans[best]
		copy(plans[quota:best+1], plans[quota-1:best])
		plans[quota-1] = c
	}
}

// --- Paired Actions ---

// Never reward a failed run for leaving an enemy near death.
func singleLeakProgress(v *Verdict) float64 {
	if !v.Won || v.Leaks != 1 || len(v.LeakPaths) != 1 {
		return 0
	}
	p := v.LeakPaths[0]
	if p.BossID != "" {
		return 0
	}
	if !(p.MaxHP > 0 && p.HP > 0 && p.HP < p.MaxHP) {
		return 0
	}
	return 1 - p.HP/p.MaxHP
}

// A completed health bar always outweighs partial work on the previous bar.
func bossLeakChip(v *Verdict) float64 {
	if v.Leaks != 1 || len(v.CivilianLosses) != 0 || len(v.LeakPaths) != 1 {
		return 0
	}
	p := v.LeakPaths[0]
	if p.BossID == "" || p.BossPhase < 1 {
		return 0
	}
	work := float64(p.BossPhase - 1)
	if p.MaxHP > 0 && p.HP > 0 && p.HP < p.MaxHP {
		work += 1 - p.HP/p.MaxHP
	}
	return work
}

// Repair a leak by covering an existing or newly inserted blocker. Use
// the attacker's own indexed skill and facing, then simulate the whole plan.
func pairedFire(st *Stage, sd scoredState, roles map[string]opRoleInfo, idx *leakRouteIndex, roster *core.RosterRead, maxOps, limit int) []tacticalCandidate {
	if st == nil || idx == nil || sd.v == nil || limit < 1 {
		return nil
	}
	t, name := firstLeakInfo(sd.v)
	route, flying := idx.lookupLeakRouteForVerdict(sd.v, t, name)
	if flying || len(route) == 0 {
		return nil
	}
	facts := extractVerdictFacts(sd.v)
	var reveal LeakPathRecord
	for _, p := range sd.v.LeakPaths {
		if p.Name == name && p.Time == t && p.Blocker != "" {
			reveal = p
			break
		}
	}
	var roots [][]CandidateRow
	roots = append(roots, sd.state)
	for _, c := range buildLeakInterceptAndMedicCandidates(st, sd, roles, nil, idx, roster, maxOps, 6) {
		roots = append(roots, c.state)
	}
	var out []tacticalCandidate
	seen := map[string]bool{}
	for _, state := range roots {
		occupied := map[[2]int]string{}
		for _, c := range state {
			occupied[c.Position] = c.Operator
		}
		for bi, block := range state {
			identified := reveal.Blocker != "" && block.Operator == reveal.Blocker && block.Position == reveal.RevealCell
			if reveal.Blocker != "" && !identified {
				continue
			}
			r := roles[block.Operator]
			if !r.IsMelee || r.IsFlagBearer || r.NoGroundBlockOnSkill || route[block.Position] == 0 {
				continue
			}
			if dt, ok := facts.deathTime[block.Operator]; ok && !identified && dt < t-15 {
				continue
			}
			type option struct {
				i     int
				c     CandidateRow
				score float64
			}
			var options []option
			for i, old := range state {
				if i == bi {
					continue
				}
				role := roles[old.Operator]
				if role.IsSupport || (!identified && (role.IsVanguard || role.IsMelee)) {
					continue
				}
				for _, e := range idx.entries {
					c := e.cand
					if c.Operator != old.Operator || !e.coverSet[block.Position] || c.Skill != old.Skill {
						continue
					}
					if owner := occupied[c.Position]; owner != "" && owner != old.Operator {
						continue
					}
					score := 0.0
					for _, cell := range c.Cells {
						score += route[cell]
					}
					if identified && !reveal.Hidden {
						for _, cell := range reveal.Cells {
							if cell == block.Position {
								break
							}
							if e.coverSet[cell] {
								score -= route[cell]
							}
						}
					}
					if c.Position == old.Position {
						score += 2
					}
					if c.Position == old.Position && c.Direction == old.Direction && i < bi {
						continue
					}
					options = append(options, option{i, c, score})
				}
			}
			sort.SliceStable(options, func(i, j int) bool {
				a, b := options[i], options[j]
				if a.score != b.score {
					return a.score > b.score
				}
				if a.i != b.i {
					return a.i < b.i
				}
				if a.c.Position[0] != b.c.Position[0] {
					return a.c.Position[0] < b.c.Position[0]
				}
				if a.c.Position[1] != b.c.Position[1] {
					return a.c.Position[1] < b.c.Position[1]
				}
				return a.c.Direction < b.c.Direction
			})
			used := map[int]bool{}
			for _, o := range options {
				if used[o.i] {
					continue
				}
				next := append([]CandidateRow(nil), state...)
				next[o.i].Position = o.c.Position
				next[o.i].Direction = o.c.Direction
				next[o.i].Cells = o.c.Cells
				if o.i > bi && (!identified || o.i > bi+1) {
					shooter := next[o.i]
					copy(next[bi+1:o.i+1], next[bi:o.i])
					next[bi] = shooter
				}
				sig := exactOrderSig(next)
				if seen[sig] {
					continue
				}
				seen[sig] = true
				used[o.i] = true
				p := planFromStatePreservingTactics(st.LevelID, next, sd.plan, roster)
				out = append(out, tacticalCandidate{state: next, plan: p, label: fmt.Sprintf("拦截补刀 %s+%s", block.Operator, o.c.Operator)})
				if len(out) >= limit {
					return out
				}
			}
		}
	}
	return out
}

// --- Escort Tactics ---

func barrageStartsAt(e Event) bool { return e.Kind == "main_reunion_bsnake_screen_start" }

// Compare actual barrage progress, not elapsed time (which can simply mean
// the boss took longer to reach the same phase). Leave other fights unchanged.
type escortProgress struct {
	waves, safeWaves, negCivLosses, totalSafeWaves, survivors int
}

func barrageProgress(v *Verdict) escortProgress {
	var p escortProgress
	if v == nil {
		return p
	}
	retreats := 0
	var waveTimes []float64
	for _, e := range v.Events {
		if e.Kind == "retreat" {
			retreats++
		}
		if e.Kind == "main_reunion_bsnake_screen_wave" {
			p.waves++
			waveTimes = append(waveTimes, e.T)
			if len(v.CivilianLosses) == 0 || e.T < v.CivilianLosses[0].Time {
				p.safeWaves++
			}
		}
	}
	if p.waves > 0 {
		p.negCivLosses = -len(v.CivilianLosses)
		if len(v.CivilianLosses) == 0 {
			// Surviving all barrage waves with zero civilian losses must outrank
			// any plan that lost civilians during the barrage.
			p.totalSafeWaves = p.waves * 2
		} else {
			for _, loss := range v.CivilianLosses {
				for _, wt := range waveTimes {
					if wt < loss.Time {
						p.totalSafeWaves++
					}
				}
			}
		}
		p.survivors = max(0, v.Deployed-v.OperatorDeaths-retreats)
	}
	return p
}

// The screen attack travels horizontally. Prefer an unoccupied tile in
// front of the lost civilian, with a medic covering the interception point.
func escortReturns(st *Stage, sd scoredState, roles map[string]opRoleInfo, cd map[string]float64, ally *allyCoveragePool) []tacticalCandidate {
	return escortReturnsWithBench(st, sd, nil, roles, cd, ally, nil, 0)
}

func escortReturnsWithBench(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	cd map[string]float64,
	ally *allyCoveragePool,
	roster *core.RosterRead,
	maxOps int,
) []tacticalCandidate {
	if st == nil || sd.plan == nil || sd.v == nil || len(sd.v.CivilianLosses) == 0 || barrageProgress(sd.v).waves == 0 {
		return nil
	}
	last := map[string]float64{}

	// Track per-cell occupancy dynamically: a tile whose occupant died or
	// retreated before `lead` (with no later planned deploy there) is reusable.
	history := deploymentHistory(*sd.plan, sd.v)
	topology := newStageTopology(st)
	occ := newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{lastOrderOnly: true})
	landed := map[string]bool{}
	unlanded := map[string][]int{}
	for _, a := range history {
		if a.landed {
			landed[a.name] = true
		} else {
			unlanded[a.name] = append(unlanded[a.name], a.index)
		}
	}
	start := -1.0
	for _, ev := range sd.v.Events {
		if barrageStartsAt(ev) && ev.T <= sd.v.CivilianLosses[0].Time {
			start = ev.T
		}
	}
	if start < 0 {
		return nil
	}
	rowLastDeath := map[int]float64{}
	for _, a := range history {
		if !a.landed {
			continue
		}
		delete(last, a.name)
		if !math.IsInf(a.end, 1) && (sd.v.Elapsed <= 0 || actionFrame(a.end) <= actionFrame(sd.v.Elapsed)) {
			last[a.name] = a.end
			if a.end >= start {
				rowLastDeath[a.cell[1]] = max(rowLastDeath[a.cell[1]], a.end)
			}
		}
	}
	covered := liveHealingCover(sd, ally, "", start)
	// Collect unique operators eligible for redeployment (plus unused bench ops if under maxOps).
	type escortUnit struct {
		order   core.DeployOrder
		isBench bool
	}
	var units []escortUnit
	seenOp := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		if seenOp[d.Operator] {
			continue
		}
		seenOp[d.Operator] = true
		units = append(units, escortUnit{order: d, isBench: false})
	}
	// Also collect unused bench projectile-intercept operators even when at maxOps
	// if an existing deploy never landed (e.g. DeployRejected due to characterLimit),
	// so we can replace the dead-weight slot cleanly.
	var droppedOp string
	if maxOps > 0 && len(seenOp) >= maxOps {
		for i := len(sd.plan.Deploys) - 1; i >= 0; i-- {
			op := sd.plan.Deploys[i].Operator
			if len(unlanded[op]) > 0 && !landed[op] {
				droppedOp = op
				break
			}
		}
	}
	squadSize := len(seenOp)
	if maxOps > 0 && (len(seenOp) < maxOps || droppedOp != "") {
		for _, c := range baseCands {
			if seenOp[c.Operator] {
				continue
			}
			r := roles[c.Operator]
			if squadSize >= maxOps {
				if !r.ProjectileIntercept {
					continue
				}
			} else if r.Profession != "TANK" && r.Profession != "MEDIC" && !r.IsMelee && !r.ProjectileIntercept {
				continue
			}
			seenOp[c.Operator] = true
			units = append(units, escortUnit{
				order:   planFromState(st.LevelID, []CandidateRow{c}, roster).Deploys[0],
				isBench: true,
			})
		}
	}
	opDurabilityRank := func(op string) int {
		r := roles[op]
		if r.Profession == "TANK" {
			return 4
		}
		if r.IsMelee && !r.IsVanguard {
			return 3
		}
		if r.Profession == "MEDIC" {
			return 2
		}
		if r.IsMelee {
			return 1
		}
		return 0
	}
	sort.SliceStable(units, func(i, j int) bool {
		return opDurabilityRank(units[i].order.Operator) > opDurabilityRank(units[j].order.Operator)
	})

	occupancyFor := func(stale []int) *OccupancyIndex {
		if len(stale) == 0 {
			return occ
		}
		return newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{lastOrderOnly: true, excludeIndices: stale})
	}

	readyAt := func(u escortUnit, lead, lossTime float64) ([]int, bool) {
		if lead < 0 {
			return nil, false
		}
		if u.isBench {
			return nil, true
		}
		stale, ok := stalePendingIndices(*sd.plan, unlanded[u.order.Operator], lossTime, sd.v.Elapsed)
		if !ok {
			return nil, false
		}
		// An operator whose only planned deploy(s) never landed before the loss/end
		// has not entered the field yet and is immediately deployable once retargeted.
		if !landed[u.order.Operator] {
			return stale, true
		}
		exit, exited := last[u.order.Operator]
		if !exited || cd[u.order.Operator] <= 0 || actionFrame(exit+cd[u.order.Operator]) > actionFrame(lead) {
			return nil, false
		}
		return stale, true
	}

	pickCell := func(op string, loss CivilianLoss, lead float64, stale []int) ([2]int, bool) {
		index := occupancyFor(stale)
		spots := topology.rangedSpots
		if roles[op].IsMelee {
			spots = topology.meleeSpots
		}
		var cells [][2]int
		for _, pos := range spots {
			if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
				continue
			}
			if !index.IsFreeWindow(pos, lead, math.Inf(1)) {
				continue
			}
			cells = append(cells, pos)
		}
		if len(cells) == 0 {
			return [2]int{}, false
		}
		sort.SliceStable(cells, func(i, j int) bool {
			if covered[cells[i]] != covered[cells[j]] {
				return covered[cells[i]]
			}
			return cells[i][0] > cells[j][0]
		})
		return cells[0], true
	}

	// Find a ranged medic placement that covers targetCell while staying behind it
	// on the same row (shielded from horizontal barrage) or on a safe tile.
	pickBackingMedicCell := func(medicOp string, targetCell [2]int, civCell [2]int, lead float64, stale []int) ([2]int, string, bool) {
		index := occupancyFor(stale)
		if ally != nil {
			type choice struct {
				pos     [2]int
				dir     string
				sameRow bool
				dist    int
			}
			var best *choice
			for _, e := range ally.entries {
				if !e.isMedic || e.cand.Operator != medicOp {
					continue
				}
				if !e.coverSet[targetCell] || e.cand.Position == targetCell || !index.IsFreeWindow(e.cand.Position, lead, math.Inf(1)) {
					continue
				}
				sameRowBehind := e.cand.Position[1] == civCell[1] && e.cand.Position[0] > targetCell[0] && e.cand.Position[0] < civCell[0]
				// Avoid placing the medic in front of the blocker on the same barrage row.
				if e.cand.Position[1] == civCell[1] && e.cand.Position[0] <= targetCell[0] {
					continue
				}
				dx := e.cand.Position[0] - targetCell[0]
				if dx < 0 {
					dx = -dx
				}
				dy := e.cand.Position[1] - targetCell[1]
				if dy < 0 {
					dy = -dy
				}
				dist := dx + dy
				c := choice{pos: e.cand.Position, dir: e.cand.Direction, sameRow: sameRowBehind, dist: dist}
				if best == nil || (c.sameRow && !best.sameRow) || (c.sameRow == best.sameRow && c.dist < best.dist) {
					best = &c
				}
			}
			if best != nil {
				return best.pos, best.dir, true
			}
		}
		return [2]int{}, "", false
	}

	var out []tacticalCandidate
	var interceptCandidates []tacticalCandidate
	var blockerMedicPairs []tacticalCandidate

	// If a projectile-intercepting operator is available (on field, dead & ready, or
	// on bench), generate timed intercept deployments/activations aligned to `start`
	// so enemy barrage projectiles entering their range are slowed and erased.
	paths := map[int][][][2]int{}
	for _, loss := range sd.v.CivilianLosses {
		y := loss.Cell[1]
		for _, ray := range sd.v.barragePaths {
			if ray.launch >= start && ray.launch <= loss.Time && len(ray.cells) > 0 && ray.cells[0][1] == y {
				paths[y] = append(paths[y], ray.cells)
			}
		}
	}
	rows := slices.Sorted(maps.Keys(paths))
	for _, u := range units {
		r := roles[u.order.Operator]
		if !r.ProjectileIntercept || r.ProjectileInterceptSkill <= 0 {
			continue
		}
		rel := solverSkillCells(CandidateRow{Operator: u.order.Operator, CharID: r.CharID, Skill: r.ProjectileInterceptSkill}, roster)
		if len(rel) == 0 || len(rows) == 0 {
			continue
		}
		rowHits := func(pos [2]int, dir string, y int) int {
			hits := 0
			for _, path := range paths[y] {
				hits += pathHits(rel, pos, dir, path)
			}
			return hits
		}
		coverage := func(pos [2]int, dir string) (int, int) {
			count, hits := 0, 0
			for _, y := range rows {
				if n := rowHits(pos, dir, y); n > 0 {
					count++
					hits += n
				}
			}
			return count, hits
		}
		charge := r.ProjectileInterceptChargeSec
		readyForSkill := func(at float64) bool { return actionFrame(at)+actionFrame(charge) <= actionFrame(start) }
		// Case 1: Already deployed and alive at `start` — schedule manual activation at `start`.
		// Note: an operator killed AFTER `start` (e.g. by the barrage itself) was still alive at `start`.
		if !u.isBench && len(unlanded[u.order.Operator]) == 0 {
			if deathT, dead := last[u.order.Operator]; !dead || deathT > start {
				ready := false
				for _, a := range history {
					if a.name == u.order.Operator && a.start <= start && a.end >= start {
						u.order = sd.plan.Deploys[a.index]
						ready = readyForSkill(a.start)
						break
					}
				}
				if !ready {
					continue
				}
				if n, _ := coverage(u.order.Position, u.order.Direction); n == 0 {
					continue
				}
				p := clonePlan(*sd.plan)
				for i := range p.Deploys {
					if p.Deploys[i].Operator == u.order.Operator {
						r.equipInterceptor(&p.Deploys[i])
					}
				}
				p.Skills = append(p.Skills, core.SkillOrder{
					Operator: u.order.Operator,
					Time:     start,
					Slot:     r.ProjectileInterceptSkill,
				})
				interceptCandidates = append(interceptCandidates, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("弹道拦截开技 %s@%.1fs", u.order.Operator, start),
				})
				// When multiple civilian rows are threatened, an in-place interceptor
				// may only shield one side; pair it with a ready blocker on an uncovered row.
				if len(rows) >= 2 {
					lead := start - 1.0
					if lead < 12.0 {
						lead = 12.0
					}
					paired := 0
					for _, loss := range sd.v.CivilianLosses {
						if rowHits(u.order.Position, u.order.Direction, loss.Cell[1]) > 0 {
							continue
						}
						for _, bu := range units {
							if paired >= 4 {
								break
							}
							stale, ok := readyAt(bu, lead, loss.Time)
							if bu.order.Operator == u.order.Operator || !ok {
								continue
							}
							if bu.isBench && droppedOp != "" {
								continue
							}
							cell, ok := pickCell(bu.order.Operator, loss, lead, stale)
							if !ok {
								continue
							}
							at := lead
							ret := bu.order
							ret.Time = &at
							ret.Position = cell
							ret.Direction = "Left"
							p2 := clonePlan(p)
							if !pruneDeployIndices(&p2, stale) {
								continue
							}
							p2.Deploys = append(p2.Deploys, ret)
							interceptCandidates = append(interceptCandidates, tacticalCandidate{
								state: sd.state,
								plan:  p2,
								label: fmt.Sprintf("弹道拦截+另路掩护 %s+%s@%.1fs", u.order.Operator, bu.order.Operator, start),
							})
							paired++
						}
						if paired >= 4 {
							break
						}
					}
				}
				continue
			}
		}
		// Case 2: Bench or dead & ready — deploy ahead of `start` on a ranged tile covering
		// the threatened civilian row(s), with manual activation right at `start`.
		depT := max(0, start-charge-2)
		if !u.isBench {
			exit, ok := last[u.order.Operator]
			if !ok || len(unlanded[u.order.Operator]) != 0 || cd[u.order.Operator] <= 0 {
				continue
			}
			depT = max(depT, exit+cd[u.order.Operator])
		}
		if !readyForSkill(depT) {
			continue
		}
		type spotChoice struct {
			pos        [2]int
			dir        string
			rows, hits int
		}
		var drop []int
		if u.isBench {
			drop = unlanded[droppedOp]
		}
		index := occupancyFor(drop)
		var spots []spotChoice
		for _, pos := range topology.rangedSpots {
			if !index.IsFreeWindow(pos, depT, math.Inf(1)) {
				continue
			}
			for _, dir := range cardinalDirections {
				if count, hits := coverage(pos, dir); count > 0 {
					spots = append(spots, spotChoice{pos, dir, count, hits})
				}
			}
		}
		sort.SliceStable(spots, func(i, j int) bool {
			if spots[i].rows != spots[j].rows {
				return spots[i].rows > spots[j].rows
			}
			return spots[i].hits > spots[j].hits
		})
		for i, sp := range spots {
			if i >= 6 {
				break
			}
			at := depT
			ret := u.order
			ret.Time = &at
			ret.Position = sp.pos
			ret.Direction = sp.dir
			r.equipInterceptor(&ret)
			p := clonePlan(*sd.plan)
			if !pruneDeployIndices(&p, drop) {
				continue
			}
			for j := range p.Deploys {
				if p.Deploys[j].Operator == ret.Operator {
					r.equipInterceptor(&p.Deploys[j])
				}
			}
			p.Deploys = append(p.Deploys, ret)
			p.Skills = append(p.Skills, core.SkillOrder{
				Operator: u.order.Operator,
				Time:     start,
				Slot:     r.ProjectileInterceptSkill,
			})
			interceptCandidates = append(interceptCandidates, tacticalCandidate{
				state: sd.state,
				plan:  p,
				label: fmt.Sprintf("弹道拦截护卫 %s@%v:%s", u.order.Operator, sp.pos, sp.dir),
			})
		}
	}
	type singleChoice struct {
		row   int
		order core.DeployOrder
		lead  float64
		stale []int
	}
	var byRow [][]singleChoice
	seenRow := map[int]int{}
	for _, loss := range sd.v.CivilianLosses {
		rowIdx, exists := seenRow[loss.Cell[1]]
		if !exists {
			rowIdx = len(byRow)
			seenRow[loss.Cell[1]] = rowIdx
			byRow = append(byRow, nil)
		}
		var leads []float64
		if dT, ok := rowLastDeath[loss.Cell[1]]; ok && dT >= start && dT+0.5 < loss.Time-1.0 {
			leads = append(leads, dT+0.5)
		}
		leads = append(leads, loss.Time-1, start-1)

		for _, lead := range leads {
			addedForLead := 0
			var staleOut []tacticalCandidate
			for _, u := range units {
				stale, ok := readyAt(u, lead, loss.Time)
				if !ok {
					continue
				}
				cell, ok := pickCell(u.order.Operator, loss, lead, stale)
				if !ok {
					continue
				}
				at := lead
				ret := u.order
				ret.Time = &at
				ret.Position = cell
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				if !pruneDeployIndices(&p, stale) {
					continue
				}
				p.Deploys = append(p.Deploys, ret)
				tc := tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", u.order.Operator, at)}
				if len(stale) > 0 {
					staleOut = append(staleOut, tc)
				} else {
					out = append(out, tc)
				}
				if addedForLead < 3 && len(byRow[rowIdx]) < 6 {
					byRow[rowIdx] = append(byRow[rowIdx], singleChoice{row: loss.Cell[1], order: ret, lead: lead, stale: stale})
					addedForLead++
				}

				// For a melee blocker on a threatened row, also try pairing it with a
				// ready backing medic so the blocker sustains through the full barrage.
				if roles[u.order.Operator].IsMelee && len(blockerMedicPairs) < 8 {
					for _, mu := range units {
						if mu.order.Operator == u.order.Operator || roles[mu.order.Operator].Profession != "MEDIC" {
							continue
						}
						mStale, mokReady := readyAt(mu, lead, loss.Time)
						if !mokReady {
							continue
						}
						mCell, mDir, mok := pickBackingMedicCell(mu.order.Operator, cell, loss.Cell, lead, slices.Concat(stale, mStale))
						if !mok {
							continue
						}
						mAt := lead + 0.3
						mRet := mu.order
						mRet.Time = &mAt
						mRet.Position = mCell
						mRet.Direction = mDir
						mp := clonePlan(*sd.plan)
						if !pruneDeployIndices(&mp, slices.Concat(stale, mStale)) {
							continue
						}
						mp.Deploys = append(mp.Deploys, ret, mRet)
						blockerMedicPairs = append(blockerMedicPairs, tacticalCandidate{
							state: sd.state,
							plan:  mp,
							label: fmt.Sprintf("掩护配奶 %s+%s@%.1fs", u.order.Operator, mu.order.Operator, at),
						})
						break
					}
				}
			}
			out = append(out, staleOut...)
		}
	}

	// When two distinct civilian rows fail during the same barrage, prioritize
	// paired redeployments so both threatened rows receive simultaneous cover
	// before the LNS batch quota truncates the candidate list.
	var front []tacticalCandidate
	if len(byRow) >= 2 {
		for _, a := range byRow[0] {
			for _, b := range byRow[1] {
				if a.order.Operator == b.order.Operator || a.order.Position == b.order.Position {
					continue
				}
				p := clonePlan(*sd.plan)
				if !pruneDeployIndices(&p, slices.Concat(a.stale, b.stale)) {
					continue
				}
				p.Deploys = append(p.Deploys, a.order, b.order)
				front = append(front, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("双行平民掩护 %s+%s", a.order.Operator, b.order.Operator),
				})
				if len(front) >= 8 {
					break
				}
			}
			if len(front) >= 8 {
				break
			}
		}
	}
	if len(interceptCandidates) > 0 {
		front = append(interceptCandidates, front...)
	}
	if len(blockerMedicPairs) > 0 {
		front = append(front, blockerMedicPairs...)
	}
	if len(front) > 0 {
		out = append(front, out...)
	}
	valid := out[:0]
	for _, tc := range out {
		tc.state = planState(tc.plan, append(slices.Clone(baseCands), tc.state...))
		if maxOps > 0 && len(tc.state) > maxOps {
			continue
		}
		valid = append(valid, tc)
	}
	return valid
}

func stalePendingIndices(p core.PlayPlan, unlanded []int, lossTime, elapsed float64) ([]int, bool) {
	for _, i := range unlanded {
		d := p.Deploys[i]
		if d.Time == nil {
			return nil, false
		}
		f := actionFrame(*d.Time)
		if f <= actionFrame(lossTime) && (elapsed <= 0 || f <= actionFrame(elapsed)) {
			return nil, false
		}
	}
	return unlanded, true
}

// --- Escort Windows ---

// A second barrage can arrive before an interceptor killed in the first
// cycle recharges. Trade field time for readiness, then replay the actual
// timeline: earlier withdrawal can change the boss phase transition.
func refineEscortWindow(st *Stage, plan *core.PlayPlan, v *Verdict, roles map[string]opRoleInfo, cd map[string]float64, eval func(core.PlayPlan) *Verdict) (*core.PlayPlan, *Verdict, int) {
	if plan == nil || len(v.CivilianLosses) == 0 {
		return plan, v, 0
	}
	var starts []float64
	for _, e := range v.Events {
		if barrageStartsAt(e) {
			starts = append(starts, e.T)
		}
	}
	if len(starts) < 2 {
		return plan, v, 0
	}
	last := starts[len(starts)-1]
	best, bv := plan, v
	seen := map[string]bool{}
	n := 0
	try := func(p core.PlayPlan) *Verdict {
		if n >= 64 || p.Validate() != nil || hasLikelyCellOverlap(p, v) {
			return nil
		}
		key := planCacheSignature(p)
		if seen[key] {
			return nil
		}
		seen[key] = true
		n++
		r := eval(p)
		if r != nil && allDropsExecuted(&p, r) && rankOf(r).better(rankOf(bv)) {
			p.Title = "再部署拦截与协同掩护"
			best, bv = &p, r
		}
		return r
	}
	cd = v.cooldowns(cd)
	facts := extractVerdictFacts(v)
	for _, d := range plan.Deploys {
		name := d.Operator
		role := roles[name]
		death := facts.deathTime[name]
		if !role.ProjectileIntercept || cd[name] <= 0 || death <= starts[len(starts)-2] || death >= last {
			continue
		}
		gap := death + cd[name] + role.ProjectileInterceptChargeSec - last
		if gap <= 0 {
			continue
		}
		// Natural SP is a conservative bound when allies accelerate recovery.
		for _, lead := range []float64{gap + 2, math.Ceil(gap / 2)} {
			at := death - lead
			if at <= facts.lastDeployTime[name] {
				continue
			}
			p := clonePlan(*plan)
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: name, Time: at})
			probe := try(p)
			if starsOf(bv) == 3 {
				return best, bv, n
			}
			if probe == nil || probe.Leaks > 0 {
				continue
			}
			for _, tc := range escortReturns(st, scoredState{v: probe, plan: &p}, roles, cd, nil) {
				if n >= 64 || starsOf(bv) == 3 {
					return best, bv, n
				}
				if len(tc.plan.Skills) <= len(p.Skills) {
					continue
				}
				skill := tc.plan.Skills[len(tc.plan.Skills)-1]
				if skill.Operator != name || skill.Time <= at {
					continue
				}
				r := try(tc.plan)
				if r == nil || !r.Won {
					continue
				}
				next := tc.plan
				if trimmed, ok := withoutDeniedReturns(next, r); ok {
					next = trimmed
					r = try(next)
				}
				if r == nil || !r.Won || !allDropsExecuted(&next, r) {
					continue
				}
				for _, loss := range r.CivilianLosses {
					for i, order := range next.Deploys {
						if order.Time == nil || *order.Time < skill.Time || *order.Time >= loss.Time {
							continue
						}
						spots := st.Map.RangedSpots()
						if roles[order.Operator].IsMelee {
							spots = st.Map.MeleeSpots()
						}
						for _, pos := range spots {
							if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
								continue
							}
							variant := clonePlan(next)
							variant.Deploys[i].Position = pos
							try(variant)
							if n >= 64 || starsOf(bv) == 3 {
								return best, bv, n
							}
						}
					}
				}
			}
		}
	}
	return best, bv, n
}

// Only remove repeated orders explicitly denied at their scheduled time.
// The caller replays the shortened plan and checks every deployment.
func withoutDeniedReturns(p core.PlayPlan, v *Verdict) (core.PlayPlan, bool) {
	out := clonePlan(p)
	out.Deploys = out.Deploys[:0]
	seen := map[string]bool{}
	for _, d := range p.Deploys {
		denied := false
		if seen[d.Operator] && d.Time != nil {
			for _, ev := range v.CostDenied {
				if t, ok := numOf(ev[0]); ok && ev[1] == d.Operator && math.Abs(t-*d.Time) < 0.1 {
					denied = true
					break
				}
			}
		}
		seen[d.Operator] = true
		if !denied {
			out.Deploys = append(out.Deploys, d)
		}
	}
	return out, len(out.Deploys) < len(p.Deploys)
}
