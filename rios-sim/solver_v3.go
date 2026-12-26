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

// solver_v3.go：求解器 v2 三期增强（关卡装置清点 + 条件撤退/再部署故障驱动精修）。
//
// 设计原则：
//   1. 纯挂机静态方案（nil-time + 无撤退）始终优先，保证可无损导出 MAA 作业；
//   2. 仅当常规 Beam 搜索未拿到 3★ 时，针对最优残局分支按真实判决事件（漏怪时刻、
//      部署上限拒收、干员阵亡时刻、真实再部署冷却）构造有根据的撤退与再部署方案；
//   3. 关卡预置装置（tokenInsts）与可部署装置卡（tokenCards）直接从关卡原始 JSON
//      `predefines` 清点并回报元数据，绝不对引擎尚未建模的装置战斗效果做虚假近似。

type stageTokenCard struct {
	CharID      string  `json:"char_id"`
	InitialCnt  int     `json:"initial_cnt"`
	Cost        int     `json:"cost,omitempty"`
	RespawnTime float64 `json:"respawn_time,omitempty"`
}

type stageTokenInst struct {
	CharID    string `json:"char_id"`
	Position  [2]int `json:"position"`
	Direction string `json:"direction,omitempty"`
}

type stageDeviceInventory struct {
	TokenCards []stageTokenCard `json:"token_cards,omitempty"`
	TokenInsts []stageTokenInst `json:"token_insts,omitempty"`
}

// inspectStageDevices 从关卡原始 JSON 的 predefines 中提取预置装置与可部署装置卡清点。
func inspectStageDevices(raw map[string]json.RawMessage, mapHeight int) stageDeviceInventory {
	var inv stageDeviceInventory
	if len(raw) == 0 {
		return inv
	}
	preRaw, ok := raw["predefines"]
	if !ok || len(preRaw) == 0 {
		return inv
	}
	var pre struct {
		TokenCards []struct {
			InitialCnt int `json:"initialCnt"`
			Inst       struct {
				CharacterKey string `json:"characterKey"`
			} `json:"inst"`
		} `json:"tokenCards"`
		TokenInsts []struct {
			Position struct {
				Row int `json:"row"`
				Col int `json:"col"`
			} `json:"position"`
			Direction any `json:"direction"`
			Inst      struct {
				CharacterKey string `json:"characterKey"`
			} `json:"inst"`
		} `json:"tokenInsts"`
	}
	if err := json.Unmarshal(preRaw, &pre); err != nil {
		return inv
	}
	for _, tc := range pre.TokenCards {
		cid := strings.TrimSpace(tc.Inst.CharacterKey)
		if cid == "" {
			continue
		}
		inv.TokenCards = append(inv.TokenCards, stageTokenCard{
			CharID:     cid,
			InitialCnt: tc.InitialCnt,
		})
	}
	for _, ti := range pre.TokenInsts {
		cid := strings.TrimSpace(ti.Inst.CharacterKey)
		if cid == "" {
			continue
		}
		y := ti.Position.Row
		if mapHeight > 0 {
			y = mapHeight - 1 - ti.Position.Row
		}
		inv.TokenInsts = append(inv.TokenInsts, stageTokenInst{
			CharID:    cid,
			Position:  [2]int{ti.Position.Col, y},
			Direction: fmt.Sprint(ti.Direction),
		})
	}
	return inv
}

type solverCharRespawnMeta struct {
	Phases []struct {
		AttributesKeyFrames []struct {
			Data struct {
				RespawnTime float64 `json:"respawnTime"`
			} `json:"data"`
		} `json:"attributesKeyFrames"`
	} `json:"phases"`
}

// loadOpRespawnTimes 从 character_table 读取候选干员的真实再部署冷却时间（秒）。
func loadOpRespawnTimes(cands []CandidateRow) map[string]float64 {
	out := make(map[string]float64, len(cands))
	chars, err := loadCharTable()
	if err != nil {
		return out
	}
	for _, c := range cands {
		if _, exists := out[c.Operator]; exists {
			continue
		}
		raw, ok := chars[c.CharID]
		if !ok || len(raw) == 0 {
			out[c.Operator] = 70
			continue
		}
		var m solverCharRespawnMeta
		if err := json.Unmarshal(raw, &m); err != nil || len(m.Phases) == 0 {
			out[c.Operator] = 70
			continue
		}
		lastPhase := m.Phases[len(m.Phases)-1]
		if len(lastPhase.AttributesKeyFrames) == 0 {
			out[c.Operator] = 70
			continue
		}
		rt := lastPhase.AttributesKeyFrames[len(lastPhase.AttributesKeyFrames)-1].Data.RespawnTime
		if rt <= 0 {
			rt = 70
		}
		out[c.Operator] = rt
	}
	return out
}

type tacticalCandidate struct {
	label string
	state []CandidateRow
	plan  core.PlayPlan
}

type verdictTimelineFacts struct {
	deployTime           map[string]float64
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
		deployTime: map[string]float64{},
		deathTime:  map[string]float64{},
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
			if _, ok := f.deployTime[name]; !ok {
				f.deployTime[name] = ev.T
			}
		case "death":
			if _, ok := f.deathTime[name]; !ok {
				f.deathTime[name] = ev.T
			}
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
	atOrHitLimit := facts.firstLimitRejectTime > 0 || (charLimit > 0 && len(seed.state) >= charLimit)
	if atOrHitLimit || facts.hasCostDenied {
		for _, placed := range seed.state {
			if !roles[placed.Operator].IsVanguard {
				continue
			}
			depT := facts.deployTime[placed.Operator]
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
			depT := facts.deployTime[item.placed.Operator]
			if item.died {
				deathT := facts.deathTime[item.placed.Operator]
				earliest := deathT + item.respawn + 1.5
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

// refineWithTacticalActions 对未达 3★ 的头部残局并行尝试条件撤退/再部署，首个 3★ 立即早停。
func refineWithTacticalActions(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
) (*scoredState, int, string) {
	if len(seeds) == 0 {
		return nil, 0, ""
	}
	limit := len(seeds)
	if limit > 3 {
		limit = 3
	}
	var cands []tacticalCandidate
	for i := 0; i < limit; i++ {
		cands = append(cands, buildTacticalRefinements(st, seeds[i], baseCands, fallbackCands, roles, respawnByOp, roster, 12)...)
	}
	if len(cands) == 0 {
		return nil, 0, ""
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	type resItem struct {
		idx   int
		label string
		plan  *core.PlayPlan
		v     *Verdict
		err   error
	}
	workers := runtime.GOMAXPROCS(0) - 1
	if workers < 1 {
		workers = 1
	}
	if workers > len(cands) {
		workers = len(cands)
	}
	jobs := make(chan int)
	outc := make(chan resItem, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}
				p, v, _, err := evalPlan(ctx, cands[idx].plan)
				outc <- resItem{idx: idx, label: cands[idx].label, plan: p, v: v, err: err}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range cands {
			select {
			case <-ctx.Done():
				return
			case jobs <- i:
			}
		}
	}()
	go func() { wg.Wait(); close(outc) }()

	var best *scoredState
	bestLabel := ""
	evals := 0
	for item := range outc {
		if item.err != nil || item.v == nil {
			continue
		}
		evals++
		got := scoredState{
			key:   rankOf(item.v),
			state: cands[item.idx].state,
			plan:  item.plan,
			v:     item.v,
		}
		if best == nil || got.key.better(best.key) {
			b := got
			best = &b
			bestLabel = item.label
		}
		if starsOf(item.v) == 3 {
			cancel()
		}
	}
	return best, evals, bestLabel
}
