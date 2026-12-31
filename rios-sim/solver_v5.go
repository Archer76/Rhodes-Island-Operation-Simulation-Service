package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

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

// selectDiverseBeamV5 在 selectSurvivalDiverseBeam 基础上增加：
//  1. 浅中层（depth <= 4）独立先锋开局槽（防止产费先手在中层被短视剪枝洗光）；
//  2. 首漏推迟 / 低漏怪威胁槽（专治多路图「全堆小怪路刷击杀、放任漏怪路扣光生命」的短视骗分）；
//  3. 低阵亡长存槽（在高压全崩时保留撑得久且少漏高威胁敌人的分支）。
func selectDiverseBeamV5(uniq []scoredState, beam int, roles map[string]opRoleInfo, leakIdx *leakRouteIndex) []scoredState {
	return selectDiverseBeamV5WithOpener(uniq, beam, roles, leakIdx, OpenerVanguardRush)
}

// Prefer actual deployments. Older verdicts without deployment evidence can
// only tell us which operators were planned.
func hasDeployedMedic(s scoredState, roles map[string]opRoleInfo) bool {
	if s.v != nil {
		for _, ev := range s.v.Events {
			if ev.Kind == "deploy" && roles[eventOperatorName(ev.Who)].Profession == "MEDIC" {
				return true
			}
		}
		if len(s.v.Events) > 0 || len(s.v.DeployRejected) > 0 || s.v.Deployed > 0 && s.v.Deployed < len(s.state) {
			return false
		}
	}
	for _, c := range s.state {
		if roles[c.Operator].Profession == "MEDIC" {
			return true
		}
	}
	return false
}

func selectDiverseBeamV5WithOpener(uniq []scoredState, beam int, roles map[string]opRoleInfo, leakIdx *leakRouteIndex, opener OpenerPolicy) []scoredState {
	selected := selectSurvivalDiverseBeam(uniq, beam, roles)
	if len(selected) == 0 || len(uniq) <= len(selected) || beam < 2 || (beam == 2 && opener != OpenerDoubleVanguard) {
		return selected
	}
	inSelected := make(map[string]bool, len(selected))
	for _, s := range selected {
		inSelected[stateOrderAwareDedupeKey(s.state)] = true
	}

	// 1) 浅中深层（depth <= 6）按 OpenerPolicy 执行开局形态保护：
	//    - OpenerDPSBlitz: 不强绑先锋槽，允许超大杯/全图干员直接首位碾压
	//    - OpenerTankFirst: 优先保护「地面重装/盾首位」分支
	//    - OpenerVanguardRush / OpenerDoubleVanguard: 保留最佳先锋首位开局分支
	depth := len(selected[0].state)
	vanguardSlot := -1
	if opener != OpenerDPSBlitz && depth <= 6 && beam >= 4 {
		matchOpener := func(s scoredState) bool {
			if len(s.state) == 0 {
				return false
			}
			r := roles[s.state[0].Operator]
			if opener == OpenerTankFirst {
				return r.Profession == "TANK"
			}
			return r.IsVanguard
		}
		vgCount := 0
		vgIdx := -1
		for i, s := range selected {
			if matchOpener(s) {
				vgCount++
				if vgIdx < 0 {
					vgIdx = i
				}
			}
		}
		if vgCount == 1 && vgIdx > 0 {
			vanguardSlot = vgIdx
		}
		if vgCount == 0 {
			slotIdx := beam - 1
			if selected[beam-1].v != nil && selected[0].v != nil && selected[beam-1].v.OperatorDeaths < selected[0].v.OperatorDeaths {
				slotIdx = beam - 2
			}
			if starsOf(selected[slotIdx].v) < 3 {
				for _, cand := range uniq[beam:] {
					if matchOpener(cand) {
						k := stateOrderAwareDedupeKey(cand.state)
						if !inSelected[k] {
							selected[slotIdx] = cand
							inSelected[k] = true
							vanguardSlot = slotIdx
							break
						}
					}
				}
			}
		}
	}

	// 2) 当头部全部 0 星且生命归零时，开启残局多样性保护（首漏推迟/低漏怪威胁槽 + 低阵亡长存槽）
	allCollapsed := true
	bestElapsed := 0.0
	bestFirstLeak := 0.0
	minDeaths := math.MaxInt32
	minLeaks := math.MaxInt32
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
		if s.v.Leaks < minLeaks {
			minLeaks = s.v.Leaks
		}
		ft, _ := firstLeakInfo(s.v)
		if s.v.Leaks == 0 && len(s.v.CivilianLosses) == 0 {
			ft = s.v.Elapsed + 999.0
		}
		if ft > bestFirstLeak {
			bestFirstLeak = ft
		}
	}
	usedAntiLeakSlot := -1
	usedSurvSlot := -1
	if allCollapsed && beam >= 4 {
		// 2a) 首漏推迟 / 少漏防漏槽：优先保护减少漏怪数或把首漏时间显著推后的分支
		antiLeakSlot := beam - 1
		if antiLeakSlot == vanguardSlot {
			antiLeakSlot = beam - 2
		}
		bestLeakIdx := -1
		bestLeakScore := -1e9
		for i := beam; i < len(uniq); i++ {
			cand := uniq[i]
			if cand.v == nil || inSelected[stateOrderAwareDedupeKey(cand.state)] {
				continue
			}
			ft, _ := firstLeakInfo(cand.v)
			if cand.v.Leaks == 0 && len(cand.v.CivilianLosses) == 0 {
				ft = cand.v.Elapsed + 999.0
			}
			fewerLeaks := cand.v.Leaks < minLeaks
			// 仅当漏怪数严格减少或首漏时间明显推迟（>= +6s）时才值得保留
			if !fewerLeaks && ft < bestFirstLeak+6.0 {
				continue
			}
			leakedThreat := leakIdx.verdictLeakedThreat(cand.v)
			score := float64(minLeaks-cand.v.Leaks)*45.0 + ft*2.0 - leakedThreat*12.0 + float64(cand.v.Kills)*1.5 - float64(cand.v.OperatorDeaths)*10.0
			if score > bestLeakScore {
				bestLeakScore = score
				bestLeakIdx = i
			}
		}
		if bestLeakIdx >= 0 && starsOf(selected[antiLeakSlot].v) < 3 {
			selected[antiLeakSlot] = uniq[bestLeakIdx]
			inSelected[stateOrderAwareDedupeKey(uniq[bestLeakIdx].state)] = true
			usedAntiLeakSlot = antiLeakSlot
		}

		// 2b) 低阵亡长存槽（选不与 vanguardSlot / usedAntiLeakSlot 冲突的槽位，至少保留 selected[0] 不动）
		if minDeaths > 0 {
			survSlot := beam - 2
			if survSlot == usedAntiLeakSlot || survSlot == vanguardSlot {
				survSlot = beam - 1
				if survSlot == usedAntiLeakSlot || survSlot == vanguardSlot {
					survSlot = beam - 3
				}
			}
			if survSlot >= 1 && starsOf(selected[survSlot].v) < 3 {
				hasMedicSelected := false
				for _, s := range selected {
					if hasDeployedMedic(s, roles) {
						hasMedicSelected = true
						break
					}
				}
				highPressureMedic := depth >= 3 && minDeaths >= 2 && !hasMedicSelected
				bestIdx := -1
				bestSurvScore := -1e9
				for i := beam; i < len(uniq); i++ {
					cand := uniq[i]
					if cand.v == nil || inSelected[stateOrderAwareDedupeKey(cand.state)] {
						continue
					}
					protectMedic := highPressureMedic && hasDeployedMedic(cand, roles)
					minElapsedRatio := 0.85
					if protectMedic {
						minElapsedRatio = 0.65
					}
					if cand.v.OperatorDeaths < minDeaths && cand.v.Elapsed >= bestElapsed*minElapsedRatio {
						leakedThreat := leakIdx.verdictLeakedThreat(cand.v)
						score := cand.v.Elapsed - float64(cand.v.OperatorDeaths)*15.0 - leakedThreat*4.0 + float64(cand.v.Kills)*1.5
						if protectMedic {
							score += 40.0
						}
						if score > bestSurvScore {
							bestSurvScore = score
							bestIdx = i
						}
					}
				}
				if bestIdx >= 0 {
					selected[survSlot] = uniq[bestIdx]
					usedSurvSlot = survSlot
				}
			}
		}
	}

	// Reserve one slot for an early DP opener without displacing the top state,
	// vanguard opener slot, or collapsed-stage anti-leak/survival diversity slots.
	if opener == OpenerDoubleVanguard && depth >= 2 && depth <= 6 {
		isDP := func(c CandidateRow) bool {
			r := roles[c.Operator]
			return r.IsFlagBearer || r.IsVanguard && r.DeployCost <= 12
		}
		hasDPOpener := func(s scoredState) bool {
			return slices.ContainsFunc(s.state[:min(3, len(s.state))], isDP)
		}
		reserve := func(matches func(scoredState) bool, protected int) int {
			if slices.ContainsFunc(selected, matches) {
				return -1
			}
			slot := len(selected) - 1
			for ; slot >= 1; slot-- {
				if slot == vanguardSlot || slot == usedAntiLeakSlot || slot == usedSurvSlot || slot == protected {
					continue
				}
				if selected[slot].v == nil || starsOf(selected[slot].v) < 3 {
					break
				}
			}
			if slot < 1 {
				return -1
			}
			for _, cand := range uniq {
				if !matches(cand) || allCollapsed && (cand.v == nil || cand.v.Leaks > minLeaks || cand.v.Elapsed < bestElapsed-10.0) {
					continue
				}
				key := stateOrderAwareDedupeKey(cand.state)
				if slices.ContainsFunc(selected, func(kept scoredState) bool {
					return stateOrderAwareDedupeKey(kept.state) == key
				}) {
					continue
				}
				selected[slot] = cand
				return slot
			}
			return -1
		}
		dpOpenerSlot := reserve(hasDPOpener, -1)
		if beam >= 4 {
			// A cheap vanguard can fill either role, but cannot fill both alone.
			reserve(func(s scoredState) bool {
				early := s.state[:min(3, len(s.state))]
				for _, dp := range early {
					if !isDP(dp) {
						continue
					}
					for _, c := range early {
						r := roles[c.Operator]
						if c.Operator != dp.Operator && !r.IsFlagBearer && (r.IsVanguard || r.IsMelee && r.Block > 0 && !r.NoGroundBlockOnSkill && r.DeployCost <= 16) {
							return true
						}
					}
				}
				return false
			}, dpOpenerSlot)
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

// leakEnemyRoute 记录单次出怪的真实路径格、到达时间与客观威胁度，供漏怪反查与高威胁拦截使用。
type leakEnemyRoute struct {
	enemyName  string
	enemyID    string
	route      int
	isFlying   bool
	spawnTime  float64
	arriveTime float64
	threat     float64
	cellDwell  map[[2]int]float64
}

// opLeakCoverEntry 记录一名干员在某合法部署格×朝向上的真实攻击/技能覆盖格集合。
type opLeakCoverEntry struct {
	air        airModes
	cand       CandidateRow
	coverSet   map[[2]int]bool
	isMelee    bool
	isMedic    bool
	isVanguard bool
	deployCost int
}

// leakRouteIndex 聚合全关出怪路径、客观敌人威胁度与全干员覆盖池，用于突破静态全局 dwell Top-3 的视野盲区。
type leakRouteIndex struct {
	support          string
	byName           map[string][]leakEnemyRoute
	byID             map[string][]leakEnemyRoute
	threatByName     map[string]float64
	threatByID       map[string]float64
	entries          []opLeakCoverEntry
	initialCost      float64
	initialMaxCost   float64
	costIncreaseTime float64
}

// Forecast only for ranking. Squad talents, runes, refunds and live
// expenditure are included in observed balances. A changed order can earn
// different DP, so the simulation remains authoritative for affordability.
func (idx *leakRouteIndex) availableDP(v *Verdict, at float64) float64 {
	balance, step, capDP := idx.initialCost, idx.costIncreaseTime, idx.initialMaxCost
	since := 0.0
	if v != nil && len(v.stints) > 0 {
		balance, step, capDP = v.initialDP, v.dpStep, v.dpCap
		for _, a := range v.stints {
			if a.start <= at && a.start >= since {
				since, balance = a.start, a.balance
			}
			if a.end < at && a.end >= since {
				since, balance = a.end, a.exitBalance
			}
		}
	}
	if step > 0 {
		balance += math.Floor(at/step) - math.Floor(since/step)
	}
	if capDP > 0 {
		balance = min(capDP, balance)
	}
	return balance
}

func stageInitialCostCap(st *Stage) float64 {
	if st == nil {
		return 99
	}
	mc := st.Options.MaxCost
	if mc <= 0 {
		mc = 99
	}
	return mc
}

// computeEnemyThreat 基于敌人官方真实属性计算客观威胁度（不硬编码具体敌人名）。
// 维度：目标生命扣减 × 阶级倍率（BOSS/ELITE/NORMAL）× 面板与机制压力（HP/ATK/远程/飞行/重生）。
func computeEnemyThreat(es *EnemyStats) float64 {
	if es == nil {
		return 1.0
	}
	lifeReduce := 1.0
	if es.LifePointReduce != nil {
		if *es.LifePointReduce <= 0 {
			lifeReduce = 0.2
		} else {
			lifeReduce = *es.LifePointReduce
		}
	}
	levelMult := 1.0
	switch v := es.LevelType.(type) {
	case string:
		u := strings.ToUpper(strings.TrimSpace(v))
		if u == "BOSS" || u == "2" {
			levelMult = 3.5
		} else if u == "ELITE" || u == "1" {
			levelMult = 2.0
		}
	case float64:
		if v >= 2 {
			levelMult = 3.5
		} else if v >= 1 {
			levelMult = 2.0
		}
	case int:
		if v >= 2 {
			levelMult = 3.5
		} else if v >= 1 {
			levelMult = 2.0
		}
	}
	hp := 0.0
	if es.MaxHP != nil && *es.MaxHP > 0 {
		hp = *es.MaxHP
	}
	atk := 0.0
	if es.Atk != nil && *es.Atk > 0 {
		atk = *es.Atk
	}
	statFactor := 1.0 + math.Log10(math.Max(100.0, hp)/100.0)*0.45 + math.Min(3.0, atk/1000.0)
	if es.ApplyWay == "RANGED" || es.ApplyWay == "ALL" {
		statFactor += 0.3
	}
	if es.IsFlying {
		statFactor += 0.25
	}
	if es.RebornCount > 0 {
		statFactor += 0.4
	}
	return lifeReduce * levelMult * statFactor
}

// threatOf 返回指定敌人名或 ID 的客观威胁度（缺省 1.0）。
func (idx *leakRouteIndex) threatOf(name string) float64 {
	if idx == nil || name == "" {
		return 1.0
	}
	if t, ok := idx.threatByName[name]; ok && t > 0 {
		return t
	}
	if t, ok := idx.threatByID[name]; ok && t > 0 {
		return t
	}
	return 1.0
}

// verdictLeakedThreat 统计判决中所有漏怪的威胁总和（用于残局筛选时优先惩罚漏掉高威胁精英/Boss）。
func (idx *leakRouteIndex) verdictLeakedThreat(v *Verdict) float64 {
	if v == nil || len(v.LeakEvents) == 0 {
		return 0
	}
	total := 0.0
	for _, lk := range v.LeakEvents {
		if len(lk) < 2 {
			continue
		}
		name := strings.TrimSpace(fmt.Sprint(lk[1]))
		th := idx.threatOf(name)
		if len(lk) >= 3 {
			if lc, ok := numOf(lk[2]); ok && lc <= 0 {
				th *= 0.2
			}
		}
		total += th
	}
	return total
}

// firstLeakInfo 从判决的 LeakEvents 中提取最早一次漏怪的 (时刻, 敌人名)。
func firstLeakInfo(v *Verdict) (float64, string) {
	if v == nil || len(v.LeakEvents) == 0 {
		return 0, ""
	}
	bestT := math.MaxFloat64
	bestName := ""
	for _, lk := range v.LeakEvents {
		if len(lk) < 2 {
			continue
		}
		t, ok := numOf(lk[0])
		if !ok || t <= 0 {
			continue
		}
		if t < bestT {
			bestT = t
			bestName = strings.TrimSpace(fmt.Sprint(lk[1]))
		}
	}
	if bestT == math.MaxFloat64 {
		return 0, ""
	}
	return bestT, bestName
}

// buildLeakRouteIndex 构建全关漏怪路径索引与全干员四朝向覆盖池。
func buildLeakRouteIndex(
	st *Stage,
	inputs *buildInputs,
	q SolveQuery,
	roster *core.RosterRead,
	roles map[string]opRoleInfo,
	baseCands []CandidateRow,
) *leakRouteIndex {
	if st == nil || roster == nil || len(q.Operators) == 0 {
		return nil
	}
	var lib *EnemyLibrary
	var err error
	if inputs != nil {
		lib, err = inputs.enemies()
	} else {
		lib, err = LoadEnemyLibrary()
	}
	if err != nil || lib == nil {
		return nil
	}
	arrivals, _, err := EnemyArrivals(st, lib, q.SpeedScale, nil)
	if err != nil {
		return nil
	}
	chars, err := loadCharTable()
	if err != nil {
		return nil
	}
	if q.loadouts == nil {
		q.loadouts = searchLoadouts(q, roster)
	}
	idx := &leakRouteIndex{
		support:          strings.TrimSpace(q.Support),
		byName:           make(map[string][]leakEnemyRoute, 32),
		byID:             make(map[string][]leakEnemyRoute, 32),
		threatByName:     make(map[string]float64, 32),
		threatByID:       make(map[string]float64, 32),
		initialCost:      st.Options.InitialCost,
		initialMaxCost:   stageInitialCostCap(st),
		costIncreaseTime: st.Options.CostIncreaseTime,
	}
	if idx.costIncreaseTime <= 0 {
		idx.costIncreaseTime = 1.0
	}

	routeFlying := make(map[int]bool, len(st.Routes))
	for _, rt := range st.Routes {
		if strings.EqualFold(rt.Mode, "FLY") {
			routeFlying[rt.Index] = true
		}
	}

	type threatCacheKey struct {
		id    string
		level int
	}
	threatCache := make(map[threatCacheKey]struct {
		threat float64
		flying bool
	}, 32)

	for _, arr := range arrivals {
		if len(arr.Visits) == 0 {
			continue
		}
		tk := threatCacheKey{id: arr.EnemyID, level: arr.Level}
		tc, ok := threatCache[tk]
		if !ok {
			tc.threat = 1.0
			if es, serr := StatsForSpawn(lib, st, arr.EnemyID, arr.Level); serr == nil && es != nil {
				tc.threat = computeEnemyThreat(es)
				tc.flying = es.IsFlying
			}
			threatCache[tk] = tc
		}
		cd := make(map[[2]int]float64, len(arr.Visits))
		for _, vis := range arr.Visits {
			dw := vis.Dwell()
			if dw < 0.05 {
				dw = 0.05
			}
			cd[vis.Cell] += dw
		}
		rec := leakEnemyRoute{
			enemyName:  strings.TrimSpace(arr.Name),
			enemyID:    strings.TrimSpace(arr.EnemyID),
			route:      arr.Route,
			isFlying:   routeFlying[arr.Route] || tc.flying,
			spawnTime:  arr.Spawn,
			arriveTime: arr.ArrivesAt,
			threat:     tc.threat,
			cellDwell:  cd,
		}
		if rec.enemyName != "" {
			idx.byName[rec.enemyName] = append(idx.byName[rec.enemyName], rec)
			if rec.threat > idx.threatByName[rec.enemyName] {
				idx.threatByName[rec.enemyName] = rec.threat
			}
		}
		if rec.enemyID != "" {
			idx.byID[rec.enemyID] = append(idx.byID[rec.enemyID], rec)
			if rec.threat > idx.threatByID[rec.enemyID] {
				idx.threatByID[rec.enemyID] = rec.threat
			}
		}
	}

	byName := make(map[string]core.RosterEntry, len(roster.Entries))
	for _, e := range roster.Entries {
		byName[e.Name] = e
	}
	sampleByOp := make(map[string]CandidateRow, len(baseCands))
	for _, c := range baseCands {
		if _, ok := sampleByOp[c.Operator]; !ok {
			sampleByOp[c.Operator] = c
		}
	}

	meleeSpots := st.Map.MeleeSpots()
	rangedSpots := st.Map.RangedSpots()
	dirs := SearchDirections

	for _, name := range q.Operators {
		entry, ok := byName[name]
		if !ok {
			continue
		}
		cid := entry.CharID
		if cid == "" {
			if sc, ok := sampleByOp[name]; ok {
				cid = sc.CharID
			} else if v, ok := byNameCharID(name); ok {
				cid = v
			}
		}
		if cid == "" {
			continue
		}
		meta, ok := loadSolverCharMeta(chars, cid)
		if !ok {
			continue
		}
		// 纯医疗不用于漏怪路径输出拦截（医疗保活走 allyCoveragePool）
		if meta.Profession == "MEDIC" {
			continue
		}
		melee, err := isMeleeChar(cid)
		if err != nil {
			continue
		}
		spotList := rangedSpots
		if melee {
			spotList = meleeSpots
		}
		deployCost, _ := rosterEconomics(entry)
		if r, ok := roles[name]; ok && r.DeployCost > 0 {
			deployCost = r.DeployCost
		}
		isVan := meta.Profession == "PIONEER"

		for _, loadout := range q.loadouts[name] {
			ranges := resolvedRanges(loadout, roster)
			air := airEligibility(entry, loadout.Skill)
			for _, sp := range spotList {
				for _, dir := range dirs {
					c := loadout
					c.Position, c.Direction = sp, dir
					c.baseCells = absoluteCells(ranges.basic, c)
					c.activeCells = absoluteCells(ranges.active, c)
					c.Cells = c.activeCells
					cover := map[[2]int]bool{}
					for _, p := range c.Cells {
						cover[p] = true
					}
					idx.entries = append(idx.entries, opLeakCoverEntry{cand: c, coverSet: cover, isMelee: melee, isVanguard: isVan, deployCost: deployCost, air: air})
				}
			}
		}
	}
	return idx
}

// lookupLeakRouteForVerdict 优先使用仿真期记录的真实漏怪行进格（精确覆盖动态召唤物、分裂怪与变身改线怪），
// 若无运行期记录则回退至静态 Spawns 路线索引。
func (idx *leakRouteIndex) lookupLeakRouteForVerdict(v *Verdict, leakTime float64, enemyName string) (map[[2]int]float64, bool) {
	if v != nil && len(v.LeakPaths) > 0 && enemyName != "" {
		bestIdx := -1
		bestDiff := math.MaxFloat64
		for i, rec := range v.LeakPaths {
			if rec.Name != enemyName || len(rec.Cells) == 0 {
				continue
			}
			diff := math.Abs(rec.Time - leakTime)
			if diff < bestDiff {
				bestDiff = diff
				bestIdx = i
			}
		}
		if bestIdx >= 0 && bestDiff <= 2.0 {
			rec := v.LeakPaths[bestIdx]
			cells := make(map[[2]int]float64, len(rec.Cells))
			n := float64(len(rec.Cells))
			for i, c := range rec.Cells {
				// 路径中后段（更靠近蓝门与干员布防区）权重略高，便于优先选出有效守门格
				w := 2.0 + 1.5*float64(i+1)/n
				if w > cells[c] {
					cells[c] = w
				}
			}
			return cells, rec.IsFlying
		}
	}
	return idx.lookupLeakRoute(leakTime, enemyName)
}

// lookupLeakRoute 根据首漏敌人名与漏怪时刻反查该敌人的真实行进格与是否飞行。
func (idx *leakRouteIndex) lookupLeakRoute(leakTime float64, enemyName string) (map[[2]int]float64, bool) {
	if idx == nil || enemyName == "" {
		return nil, false
	}
	routes := idx.byName[enemyName]
	if len(routes) == 0 {
		routes = idx.byID[enemyName]
	}
	if len(routes) == 0 {
		// 动态召唤物/分裂怪不在静态 Spawns 中：
		// 仅回退到 leakTime 前已出场非飞行路线中 dwell 最高的少量关键守门格（最多 4 格），避免引入全图噪声。
		type keyCell struct {
			cell  [2]int
			dwell float64
		}
		bestByCell := map[[2]int]float64{}
		for _, rList := range idx.byName {
			for _, r := range rList {
				if r.isFlying || r.spawnTime > leakTime+1.5 {
					continue
				}
				var bestC [2]int
				bestD := -1.0
				for cell, dw := range r.cellDwell {
					if dw > bestD {
						bestD = dw
						bestC = cell
					}
				}
				if bestD > 0 && bestD > bestByCell[bestC] {
					bestByCell[bestC] = bestD
				}
			}
		}
		if len(bestByCell) == 0 {
			return nil, false
		}
		ranked := make([]keyCell, 0, len(bestByCell))
		for c, d := range bestByCell {
			ranked = append(ranked, keyCell{cell: c, dwell: d})
		}
		sort.Slice(ranked, func(i, j int) bool { return ranked[i].dwell > ranked[j].dwell })
		if len(ranked) > 4 {
			ranked = ranked[:4]
		}
		fallback := make(map[[2]int]float64, len(ranked))
		for _, kc := range ranked {
			fallback[kc.cell] = kc.dwell
		}
		return fallback, false
	}

	// 优先匹配理论到达时刻最接近 leakTime 的路线（容差 ±18s，兼容减速/短阻挡延迟）
	var matched []leakEnemyRoute
	bestDiff := math.MaxFloat64
	bestRouteIdx := -1
	for _, r := range routes {
		if r.spawnTime > leakTime+1.5 {
			continue
		}
		if !math.IsInf(r.arriveTime, 0) && !math.IsNaN(r.arriveTime) {
			diff := math.Abs(r.arriveTime - leakTime)
			if diff < bestDiff {
				bestDiff = diff
				bestRouteIdx = r.route
			}
		}
	}
	if bestRouteIdx >= 0 && bestDiff <= 18.0 {
		for _, r := range routes {
			if r.route == bestRouteIdx && r.spawnTime <= leakTime+1.5 {
				matched = append(matched, r)
			}
		}
	}
	// 回退：合并该敌人在 leakTime 前已出场的全部路线
	if len(matched) == 0 {
		for _, r := range routes {
			if r.spawnTime <= leakTime+1.5 {
				matched = append(matched, r)
			}
		}
	}
	if len(matched) == 0 {
		matched = routes
	}

	cells := make(map[[2]int]float64, 16)
	allFlying := true
	for _, r := range matched {
		if !r.isFlying {
			allFlying = false
		}
		for c, dw := range r.cellDwell {
			if dw > cells[c] {
				cells[c] = dw
			}
		}
	}
	return cells, allFlying
}

// findInterceptCandidates 基于首漏敌人路径格，筛选直接地面阻挡与高覆盖攻击拦截落位。
// allowOp == "" 时仅筛选未上场干员（Beam 扩展）；非空时仅筛选该指定干员（LNS 1-opt 换位）。
func (idx *leakRouteIndex) findInterceptCandidates(
	seed scoredState,
	roles map[string]opRoleInfo,
	usedOp map[string]bool,
	usedPos map[[2]int]bool,
	allowOp string,
	maxPerOp int,
	maxTotal int,
) []CandidateRow {
	if idx == nil || len(idx.entries) == 0 || seed.v == nil || seed.v.Leaks == 0 {
		return nil
	}
	leakTime, enemyName := firstLeakInfo(seed.v)
	if leakTime <= 0 || enemyName == "" {
		return nil
	}
	routeCells, isFlying := idx.lookupLeakRouteForVerdict(seed.v, leakTime, enemyName)
	if len(routeCells) == 0 {
		return nil
	}
	// 同时检查是否存在更高威胁的漏怪（主路线保底 + 高威胁敌人优先击杀）
	primaryThreat := idx.threatOf(enemyName)
	var hiCells map[[2]int]float64
	hiThreat := 0.0
	for _, lk := range seed.v.LeakEvents {
		if len(lk) < 2 {
			continue
		}
		lt, ok := numOf(lk[0])
		if !ok || lt <= 0 {
			continue
		}
		ln := strings.TrimSpace(fmt.Sprint(lk[1]))
		if ln == "" || ln == enemyName {
			continue
		}
		th := idx.threatOf(ln)
		if th > primaryThreat*1.25 && th > hiThreat {
			if cMap, _ := idx.lookupLeakRouteForVerdict(seed.v, lt, ln); len(cMap) > 0 {
				hiThreat = th
				hiCells = cMap
			}
		}
	}
	if maxPerOp <= 0 {
		maxPerOp = 2
	}
	if maxTotal <= 0 {
		maxTotal = 4
	}

	costBudget := idx.availableDP(seed.v, leakTime)
	type scoredIntercept struct {
		cand        CandidateRow
		directBlock bool
		score       float64
	}
	// Sum in a fixed order. A map's iteration order can otherwise
	// change the last bit of equal coverage scores and break beam ties.
	cells := make([][2]int, 0, len(routeCells))
	for cell := range routeCells {
		cells = append(cells, cell)
	}
	cells = SortedSpots(cells)
	threatScale := math.Min(2.5, math.Max(1.0, primaryThreat/2.0))
	hits := make([]scoredIntercept, 0, 32)
	for _, e := range idx.entries {
		if allowOp != "" {
			if e.cand.Operator != allowOp {
				continue
			}
		} else if usedOp[e.cand.Operator] {
			continue
		}
		if usedPos[e.cand.Position] {
			continue
		}
		// 执旗手/巡空者/傀儡师/伏击客等在技能/特性期间失去地面阻挡，不作为地面直接阻挡拦截位
		if isFlying && !e.air.basic && !e.air.active {
			continue
		}
		rOp := roles[e.cand.Operator]
		directBlock := !isFlying && e.isMelee && !rOp.IsFlagBearer && !rOp.NoGroundBlockOnSkill && routeCells[e.cand.Position] > 0
		coveredCells := 0
		coveredDwell := 0.0
		// Compare each attack mode separately. Never credit a ground-only
		// mode for coverage supplied by the other mode.
		modes := [][][2]int{e.cand.baseCells, e.cand.activeCells}
		if len(modes[0])+len(modes[1]) == 0 {
			modes = [][][2]int{nil}
		}
		for mode, footprint := range modes {
			if isFlying && ((mode == 0 && !e.air.basic) || (mode == 1 && !e.air.active)) {
				continue
			}
			n := 0
			dwell := 0.0
			for _, cell := range cells {
				if (len(modes) == 1 && e.coverSet[cell]) || slices.Contains(footprint, cell) {
					n++
					dwell += routeCells[cell]
				}
			}
			if dwell > coveredDwell || (dwell == coveredDwell && n > coveredCells) {
				coveredCells, coveredDwell = n, dwell
			}
		}
		if isFlying && coveredCells == 0 {
			continue
		}
		hiCovered := 0
		for c := range hiCells {
			if e.coverSet[c] {
				hiCovered++
			}
		}
		if !directBlock && coveredCells == 0 && hiCovered == 0 {
			continue
		}
		score := (coveredDwell*25.0 + float64(coveredCells)*12.0) * threatScale
		if hiCovered > 0 {
			score += float64(hiCovered) * 14.0 * math.Min(2.5, hiThreat/2.0)
		}
		if directBlock {
			score += 500.0
		}
		if e.deployCost > 0 {
			if idx.initialMaxCost > 0 && idx.initialMaxCost <= 35 && leakTime < 75.0 {
				if float64(e.deployCost) <= idx.initialMaxCost {
					score += 140.0
				} else {
					score -= 110.0
				}
			}
			if float64(e.deployCost) <= costBudget+2.0 {
				score += 120.0
				// 早期漏怪时更偏爱低费可快速落地的拦截位
				if leakTime < 45.0 {
					score += math.Max(0, 30.0-float64(e.deployCost))
				}
			} else if leakTime < 45.0 && float64(e.deployCost) > costBudget+8.0 {
				score -= 150.0
			}
		}
		cCopy := e.cand
		cCopy.Dwell = coveredDwell
		cCopy.Value = score
		hits = append(hits, scoredIntercept{
			cand:        cCopy,
			directBlock: directBlock,
			score:       score,
		})
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].directBlock && !hits[j].directBlock
	})

	out := make([]CandidateRow, 0, maxTotal)
	perOp := make(map[string]int)
	seenPosDir := make(map[string]bool)
	tryPush := func(h scoredIntercept, capPerOp int) bool {
		if len(out) >= maxTotal || perOp[h.cand.Operator] >= capPerOp {
			return false
		}
		pk := fmt.Sprintf("%s@%d,%d:%s", h.cand.Operator, h.cand.Position[0], h.cand.Position[1], h.cand.Direction)
		if seenPosDir[pk] {
			return false
		}
		seenPosDir[pk] = true
		perOp[h.cand.Operator]++
		out = append(out, h.cand)
		return true
	}

	// 第一轮：优先覆盖更多不同干员（每干员先取 1 个最优拦截位），
	// 并为持久堵门的重装/近卫预留至少 1 个直挡槽，避免被脆皮快活或高台占满配额。
	hasDurableBlocker := false
	durableReserve := 0
	reservedOp := ""
	if !isFlying && allowOp == "" && maxTotal >= 3 {
		for _, h := range hits {
			p := roles[h.cand.Operator].Profession
			if h.directBlock && (p == "TANK" || p == "WARRIOR") {
				durableReserve = 1
				reservedOp = h.cand.Operator
				break
			}
		}
	}
	for _, h := range hits {
		if len(out) >= maxTotal-durableReserve {
			break
		}
		if durableReserve > 0 && h.cand.Operator == reservedOp && !h.directBlock {
			continue
		}
		if tryPush(h, 1) {
			p := roles[h.cand.Operator].Profession
			if h.directBlock && (p == "TANK" || p == "WARRIOR") {
				hasDurableBlocker = true
				durableReserve = 0
			}
		}
	}
	if durableReserve > 0 && !hasDurableBlocker {
		for _, h := range hits {
			p := roles[h.cand.Operator].Profession
			if h.directBlock && (p == "TANK" || p == "WARRIOR") {
				if tryPush(h, 1) {
					break
				}
			}
		}
	}
	// 第二轮：仍有剩余配额时，放宽至 maxPerOp 补齐
	for _, h := range hits {
		if len(out) >= maxTotal {
			break
		}
		tryPush(h, maxPerOp)
	}
	return out
}

// expandDepthStatesV5 在 expandDepthStatesWithHealers 基础上：
//  1. 对阵亡驱动补入的医疗/保活位额外尝试前插到首位阵亡干员之前；
//  2. 对出现漏怪的种子，通过 leakIdx 反查首漏敌人的真实路线，动态注入定向阻挡/覆盖拦截位
//     （早期漏怪 < 50s 时同步尝试前插至开局前排，绕开全局 dwell Top-3 剪枝盲区）。
func expandDepthStatesV5(
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
) ([][]CandidateRow, int) {
	baseStates, tried := expandDepthStatesWithHealers(seeds, baseCands, fallbackCands, roles, altSkills, allyPool)
	if len(seeds) == 0 || (allyPool == nil && leakIdx == nil) {
		return baseStates, tried
	}
	seenExact := make(map[string]bool, len(baseStates)+32)
	priorityStates := make([][]CandidateRow, 0, 32)
	pushState := func(next []CandidateRow) {
		k := exactOrderSig(next)
		if seenExact[k] {
			return
		}
		seenExact[k] = true
		tried++
		priorityStates = append(priorityStates, next)
	}

	for si, seedWrap := range seeds {
		seed := seedWrap.state
		usedOp := make(map[string]bool, len(seed))
		usedPos := make(map[[2]int]bool, len(seed))
		for _, c := range seed {
			usedOp[c.Operator] = true
			usedPos[c.Position] = true
		}

		// In low-cap stages the tail often lands after the first leak.
		// Preserve the opener but give a ranged carry a turn before that
		// tail. Only expand the leading seed to bound the extra branching.
		if si == 0 && leakIdx != nil && leakIdx.initialMaxCost > 0 && leakIdx.initialMaxCost <= 35 && len(seed) > 1 && seedWrap.v != nil {
			leak, _ := firstLeakInfo(seedWrap.v)
			last := seed[len(seed)-1]
			if leak > 0 && extractVerdictFacts(seedWrap.v).firstDeployTime[last.Operator] > leak && !roles[last.Operator].IsMelee {
				for _, c := range baseCands {
					if usedOp[c.Operator] || usedPos[c.Position] || roles[c.Operator].IsMelee {
						continue
					}
					next := append([]CandidateRow(nil), seed[:len(seed)-1]...)
					pushState(append(next, c, last))
				}
			}
		}
		// 1) 阵亡驱动医疗/保活位前插到首位阵亡干员之前
		if allyPool != nil {
			if deathIdx := firstDeathOpIndex(seedWrap); deathIdx >= 0 {
				healers := expandDeathDrivenHealers(seedWrap, allyPool, usedOp, usedPos, 2, 4)
				for _, h := range healers {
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
					pushState(next)
				}
			}
		}

		// 2) 漏怪路径反查定向拦截（追加 + 早期漏怪前插）
		if leakIdx != nil && seedWrap.v != nil && seedWrap.v.Leaks > 0 {
			leakTime, _ := firstLeakInfo(seedWrap.v)
			maxTotal := 4
			if leakTime > 0 && leakTime < 45.0 {
				maxTotal = 6
			}
			interceptors := leakIdx.findInterceptCandidates(seedWrap, roles, usedOp, usedPos, "", 2, maxTotal)
			for _, ic := range interceptors {
				// 队尾追加
				tail := make([]CandidateRow, 0, len(seed)+1)
				tail = append(tail, seed...)
				tail = append(tail, ic)
				pushState(tail)

				// 早期漏怪（< 50s）额外前插至开局前排（保留第 0 位先锋），确保来得及拦截
				if leakTime > 0 && leakTime < 50.0 && len(seed) > 0 {
					insertAt := 0
					if roles[seed[0].Operator].IsVanguard {
						insertAt = 1
					}
					if insertAt < len(seed) {
						front := make([]CandidateRow, 0, len(seed)+1)
						front = append(front, seed[:insertAt]...)
						front = append(front, ic)
						front = append(front, seed[insertAt:]...)
						pushState(front)
					}
					// 极早期快怪（< 35s）且第 0 位是先锋时，额外尝试直接插至第 0 位（先拦快怪再下先锋）
					if leakTime < 35.0 && insertAt == 1 {
						first := make([]CandidateRow, 0, len(seed)+1)
						first = append(first, ic)
						first = append(first, seed...)
						pushState(first)
					}
				} else if leakTime >= 50.0 && len(seed) > 0 {
					// 中后期漏怪：若队列中已有干员实际部署晚于 leakTime-12s 或未落地，
					// 将拦截位前插至首个晚落地/未落地槽位之前（跳过第 0 位先锋），避免队尾追加来不及拦截。
					facts := extractVerdictFacts(seedWrap.v)
					firstLateIdx := -1
					startIdx := 0
					if roles[seed[0].Operator].IsVanguard {
						startIdx = 1
					}
					for idxLate := startIdx; idxLate < len(seed); idxLate++ {
						dt, dep := facts.firstDeployTime[seed[idxLate].Operator]
						if !dep || dt >= leakTime-12.0 {
							firstLateIdx = idxLate
							break
						}
					}
					if firstLateIdx >= 0 && firstLateIdx < len(seed) {
						front := make([]CandidateRow, 0, len(seed)+1)
						front = append(front, seed[:firstLateIdx]...)
						front = append(front, ic)
						front = append(front, seed[firstLateIdx:]...)
						pushState(front)
					}
				}
			}
		}

		// 3) 队尾未落地饱和破局：若 seed 中已有未落地槽位，将未上场的低费干员或医疗前插至首个未落地槽位之前，
		// 避免往未落地队尾继续追加产生 0 效果的无效扩展。
		if seedWrap.v != nil && len(seed) > 0 {
			facts := extractVerdictFacts(seedWrap.v)
			firstUndeployed := -1
			for i := 0; i < len(seed); i++ {
				if _, dep := facts.firstDeployTime[seed[i].Operator]; !dep {
					firstUndeployed = i
					break
				}
			}
			if firstUndeployed >= 0 {
				added := 0
				for _, bc := range baseCands {
					if added >= 4 {
						break
					}
					if usedOp[bc.Operator] || usedPos[bc.Position] {
						continue
					}
					next := make([]CandidateRow, 0, len(seed)+1)
					next = append(next, seed[:firstUndeployed]...)
					next = append(next, bc)
					next = append(next, seed[firstUndeployed:]...)
					pushState(next)
					added++
				}
			}
		}
	}
	// 故障驱动状态（医疗前插 + 漏怪定向拦截）置顶，确保慢关/大编队截断时绝不被裁掉
	out := make([][]CandidateRow, 0, len(priorityStates)+len(baseStates))
	out = append(out, priorityStates...)
	for _, st := range baseStates {
		k := exactOrderSig(st)
		if seenExact[k] {
			continue
		}
		seenExact[k] = true
		out = append(out, st)
	}
	return out, tried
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

func planCacheSignature(p core.PlayPlan) string {
	b, err := json.Marshal(struct {
		D     []core.DeployOrder       `json:"d"`
		R     []core.RetreatOrder      `json:"r"`
		S     []core.SkillOrder        `json:"s"`
		E     []core.EntityDeployOrder `json:"e,omitempty"`
		Stops []core.SkillStopOrder    `json:"stops,omitempty"`
		DS    []core.DeviceSkillOrder  `json:"ds,omitempty"`
	}{D: p.Deploys, R: p.Retreats, S: p.Skills, DS: p.DeviceSkills, E: p.EntityDeploys, Stops: p.SkillStops})
	if err != nil {
		return ""
	}
	return string(b)
}

// planFromStatePreservingTactics 在重建部署序列时保留上一轮 LNS 已验证有效的手动技能轴与撤退轴，
// 防止多轮 LNS 中后续的换人/删废位/换位/残局补刀丢失前轮找到的手动开技或撤退动作。
func planFromStatePreservingTactics(stageID string, next []CandidateRow, basePlan *core.PlayPlan, roster *core.RosterRead) core.PlayPlan {
	p := planFromState(stageID, next, roster)
	if basePlan == nil {
		return p
	}
	primary := make(map[string]int, len(next))
	for i, d := range p.Deploys {
		primary[d.Operator] = i
	}
	for _, rt := range basePlan.Retreats {
		if _, ok := primary[rt.Operator]; ok {
			p.Retreats = append(p.Retreats, rt)
		}
	}
	// State contains one row per operator. Preserve initial deadlines and
	// additional timed returns (including returns after a death). A skill
	// swap applies to every deployment of the same operator.
	seen := map[string]bool{}
	for _, d := range basePlan.Deploys {
		i, ok := primary[d.Operator]
		if !ok {
			continue
		}
		if !seen[d.Operator] {
			seen[d.Operator] = true
			p.Deploys[i].Time = d.Time
			if d.Skill == p.Deploys[i].Skill {
				p.Deploys[i].AutoSkill = d.AutoSkill
			}
		} else {
			ret := p.Deploys[i]
			if ret.Skill == d.Skill {
				ret.AutoSkill = d.AutoSkill
			}
			ret.Position, ret.Direction, ret.Time = d.Position, d.Direction, d.Time
			p.Deploys = append(p.Deploys, ret)
		}
	}
	for _, sk := range basePlan.Skills {
		addManualSkill(&p, sk)
	}
	if len(basePlan.DeviceSkills) > 0 {
		p.DeviceSkills = append([]core.DeviceSkillOrder(nil), basePlan.DeviceSkills...)
	}
	return p
}

// A zero order slot means "use the equipped skill". Deployment slot zero
// resolves to S1, just as it does when binding a DeployRow.
func addManualSkill(p *core.PlayPlan, sk core.SkillOrder) bool {
	if sk.Time < 0 || math.IsNaN(sk.Time) || math.IsInf(sk.Time, 0) {
		return false
	}
	for _, other := range p.Skills {
		if sk.Operator == other.Operator && sk.Time == other.Time {
			return false
		}
	}
	idx := skillDeploymentIndex(p.Deploys, sk)
	if idx < 0 {
		return false
	}
	d := &p.Deploys[idx]
	if d.Time != nil && *d.Time > sk.Time {
		return false
	}
	slot := d.Skill
	if slot == 0 {
		slot = 1
	}
	if sk.Slot != 0 && sk.Slot != slot {
		return false
	}
	for _, rt := range p.Retreats {
		if rt.Operator == sk.Operator && rt.Time <= sk.Time && (d.Time == nil || rt.Time >= *d.Time) {
			return false
		}
	}
	d.AutoSkill = false
	p.Skills = append(p.Skills, sk)
	return true
}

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

type lnsQuotas struct {
	finisher, intercept, order, swap, opt, burst, fastDrop, save, skill, tactical int
}

type lnsBatch struct {
	limit, minOps, maxOps int
	seen                  map[string]bool
	items                 []tacticalCandidate
}

// hasAnyCellReuse reports whether any two deployments in p target the same cell.
func hasAnyCellReuse(p core.PlayPlan) bool {
	if len(p.Deploys) <= 1 {
		return false
	}
	seen := make(map[[2]int]bool, len(p.Deploys))
	for _, d := range p.Deploys {
		if seen[d.Position] {
			return true
		}
		seen[d.Position] = true
	}
	return false
}

func (b *lnsBatch) add(quota int, basePlan *core.PlayPlan, baseV *Verdict, candidates []tacticalCandidate) {

	for _, c := range candidates {
		if quota <= 0 || len(b.items) >= b.limit {
			break
		}
		// State holds one row per operator. A timed return adds a
		// deployment to the plan without consuming another squad slot.
		c.state = planState(c.plan, c.state)
		if len(c.state) < b.minOps || len(c.state) > b.maxOps || c.plan.Validate() != nil {
			continue
		}
		if hasLikelyCellOverlap(c.plan, baseV) {
			continue
		}
		seenRetreat := map[core.RetreatOrder]bool{}
		duplicate := false
		for _, rt := range c.plan.Retreats {
			if seenRetreat[rt] {
				duplicate = true
				break
			}
			seenRetreat[rt] = true
		}
		if duplicate {
			continue
		}
		sig := planCacheSignature(c.plan)
		if sig == "" || b.seen[sig] {
			continue
		}
		b.seen[sig] = true
		b.items = append(b.items, c)
		quota--
	}
}

func (pool *lnsBatch) addSeed(st *Stage, sd scoredState, baseCands, fallbackCands []CandidateRow,
	roles map[string]opRoleInfo, altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool, leakIdx *leakRouteIndex, respawnByOp map[string]float64,
	roster *core.RosterRead, small bool) {
	respawnByOp = sd.v.cooldowns(respawnByOp)
	q := lnsQuotas{finisher: 8, intercept: 10, order: 8, swap: 8, opt: 10, burst: 4, fastDrop: 4, save: 4, skill: 4, tactical: 4}
	if small {
		q = lnsQuotas{finisher: 3, intercept: 4, order: 2, swap: 4, opt: 4, burst: 2, fastDrop: 2, save: 1, skill: 2, tactical: 2}
	}
	// Give every applicable repair one validated plan before filling quotas.
	type group struct {
		quota int
		plans []tacticalCandidate
	}
	var groups []group
	queue := func(q int, plans []tacticalCandidate) {
		if len(plans) > 0 {
			groups = append(groups, group{q, plans})
		}
	}
	gap := buildOpeningGapCandidates(st, sd, roles, leakIdx, roster, pool.maxOps)
	queue(len(gap), gap)
	queue(10, hiddenCrossings(st, sd, roles, altSkills, leakIdx, roster, pool.maxOps))
	support := ""
	if leakIdx != nil {
		support = leakIdx.support
	}
	if sd.v != nil {
		enc := buildEncounterFromVerdict(sd.v)
		for _, b := range ResolveBossStrategies(enc) {
			budget := max(q.finisher*2, 12)
			if b.Family == FamilyBarrageEscort {
				budget = 36
			}
			var strategyMoves []tacticalCandidate
			b.Strategy.Propose(SearchView{
				Stage:       st,
				Seed:        sd,
				BaseCands:   baseCands,
				Roles:       roles,
				RespawnByOp: respawnByOp,
				AllyPool:    allyPool,
				Roster:      roster,
				MaxOps:      pool.maxOps,
				Support:     support,
				Targets:     b.Targets,
				Budget:      budget,
			}, func(m Move) bool {
				strategyMoves = append(strategyMoves, m.Candidate)
				return len(strategyMoves) < budget
			})
			queue(budget, strategyMoves)
		}
	}
	queue(2, releaseEscorts(sd))
	// Generate beyond each allocation so a previously evaluated prefix
	// doesn't spend the quota. Only validated, novel plans consume slots.
	timedOutRemnant := sd.v != nil && sd.v.TimedOut && sd.v.Life > 0 && sd.v.clearableRemnants() > 0
	zeroLeakBossTimeout := sd.v != nil && !sd.v.Won && sd.v.Leaks == 0 && len(sd.v.CivilianLosses) == 0 && sd.v.Elapsed >= 300 && (sd.v.clearableRemnants() > 0 || len(sd.v.VulnerabilityWindows) > 0)
	nearBossTimeout := sd.v != nil && !sd.v.Won && sd.v.Leaks <= 2 && len(sd.v.CivilianLosses) == 0 && sd.v.Elapsed >= 300 && (sd.v.clearableRemnants() > 0 || len(sd.v.VulnerabilityWindows) > 0)
	if (timedOutRemnant || zeroLeakBossTimeout || nearBossTimeout) && len(sd.state) < pool.maxOps {
		queue(q.finisher, buildRemnantFinisherCandidates(st, sd, baseCands, roles, roster, pool.limit))
	}
	if sd.v != nil && len(sd.v.DeployRejected) > 0 {
		queue(8, buildRejectedDeployRepairCandidates(st, sd, baseCands, fallbackCands, allyPool, roles, roster))
	}
	if sd.v != nil && len(sd.v.deviceCells) > 0 && starsOf(sd.v) < 3 {
		queue(4, buildDeviceSkillCandidates(st, sd, 8))
	}
	if zeroLeakBossTimeout || (nearBossTimeout && sd.v.Leaks <= 1) {
		queue(q.finisher*2, buildZeroLeakRemnantRedeployCandidates(st, sd, baseCands, roles, respawnByOp, roster, pool.maxOps, min(pool.limit, q.finisher*2), support))
	}
	queue(q.save, buildMedicRescueCandidates(st, sd, allyPool, roles, roster, pool.maxOps))
	queueFastDrops := func() {
		queue(q.fastDrop, buildLeakRouteFastDropCandidates(st, sd, roles, leakIdx, respawnByOp, roster, pool.maxOps, pool.limit))
	}
	earlyDrop := false
	if sd.v != nil && sd.v.Leaks > 0 {
		reserves := reserveFire(sd, leakIdx, roster, pool.maxOps)
		quota := q.intercept * 2
		prioritizeReserve(reserves, quota, support, roles)
		queue(quota, reserves)
		queue(q.order, frontVanguards(st, sd, baseCands, roles, roster, pool.maxOps))
		queue(q.fastDrop*2, gapDrops(sd, leakIdx, respawnByOp, roles, pool.limit))
		first, _ := firstLeakInfo(sd.v)
		earlyDrop = (first > 0 && first <= 40) || earlyGroundLeak(sd.v) != nil
		if earlyDrop {
			queueFastDrops()
		}
		queue(q.fastDrop*2, routeReturnsWithMedic(st, sd, roles, allyPool, leakIdx, respawnByOp, pool.limit))
		if len(sd.v.LeakPaths) > 0 {
			queue(q.burst, pairedFire(st, sd, roles, leakIdx, roster, pool.maxOps, pool.limit))
		}
		queue(q.intercept, buildLeakInterceptAndMedicCandidates(st, sd, roles, allyPool, leakIdx, roster, pool.maxOps, pool.limit))
	}
	queue(q.order, buildOrderSwapCandidates(st, sd, roles, roster, pool.limit))
	queue(q.swap, buildOpAndSkillSwapCandidates(st, sd, baseCands, roles, altSkills, allyPool, leakIdx, roster, pool.limit))
	queue(q.opt, buildOneOptLNSCandidates(st, sd, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, roster, pool.limit))
	queue(q.burst, buildCoordinatedBurstAndHealSkillCandidates(st, sd, roles, roster, pool.limit))
	if !earlyDrop {
		queueFastDrops()
	}
	queue(q.save, buildCrisisRetreatSaveCandidates(st, sd, roles, allyPool, respawnByOp, roster, pool.limit))
	queue(q.skill, buildManualSkillTimingCandidates(st, sd, roles, roster, pool.limit))
	queue(q.tactical, buildTacticalRefinements(st, sd, baseCands, fallbackCands, roles, respawnByOp, roster, pool.limit))

	for i, g := range groups {
		before := len(pool.items)
		pool.add(1, sd.plan, sd.v, g.plans)
		groups[i].quota -= len(pool.items) - before
	}
	for _, g := range groups {
		pool.add(g.quota, sd.plan, sd.v, g.plans)
	}

}

// refineWithV5LNS 执行最多 3 轮递增局部邻域搜索（顺序重排 + 1-opt 换位/拦截/换技 + 手动技能轴 + 撤退再部署）。
// 每轮并行求值并复用去重缓存，首个 3★ 立即早停，无严格提升即提前收敛；
// 同时内置慢关卡墙钟预算保护（总墙钟上限 14s，单轮超 4s 自动缩批），避免长时限关卡超时。
func refineWithV5LNS(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	minOps, maxOps int,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
) (*scoredState, int, string) {
	return refineWithV5LNSWithBudget(parent, st, seeds, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, minOps, maxOps, 0, evalPlan)
}

// The batch index breaks exact rank ties independently of worker scheduling.
// The incumbent wins ties against the batch (index -1).
type lnsReduction struct {
	baseline, winner scoredState
	index            int
}

func newLNSReduction(seed scoredState) lnsReduction {
	return lnsReduction{baseline: seed, winner: seed, index: -1}
}

func (r *lnsReduction) admissible(v *Verdict) bool {
	b := r.baseline.v
	return len(v.CostDenied) <= len(b.CostDenied) && len(v.DeployRejected) <= len(b.DeployRejected)
}

func (r *lnsReduction) consider(sc scoredState, index int) bool {
	if !r.admissible(sc.v) {
		return false
	}
	if sc.key.better(r.winner.key) || (!r.winner.key.better(sc.key) && index < r.index) {
		r.winner, r.index = sc, index
	}
	return true
}

func lnsSeedSignature(sc scoredState) string {
	if sc.plan != nil {
		if s := planCacheSignature(*sc.plan); s != "" {
			return s
		}
	}
	return exactOrderSig(sc.state)
}

// bossEliteSeeds maintains a protected multi-lane exploratory archive across
// LNS rounds (always anchored on best, independent of worker completion order):
//  1. Best overall legal incumbent (best)
//  2. Independent leak-repair lane (strictly fewer leaks or later first leak
//     than best, never evicted by a high-progress leaky plan)
//  3. Combined strategy progress lane (falls back to bossNetProgress)
//  4. Cycle-diversity lane (distinct retreat/redeploy cycle plan so a
//     first-window move that enables a later second window survives)
func bossEliteSeeds(best scoredState, batch []scoredState, used map[string]bool) []scoredState {
	seeds := []scoredState{best}
	if best.v == nil || best.v.Won || len(best.v.CivilianLosses) > 0 || best.v.Elapsed < 300 {
		return seeds
	}
	bestSig := lnsSeedSignature(best)
	picked := map[string]bool{bestSig: true}
	bestFirstLeak := extractVerdictFacts(best.v).firstLeakTime
	strategyProgress := func(v *Verdict) float64 {
		if v == nil {
			return 0
		}
		enc := buildEncounterFromVerdict(v)
		bindings := ResolveBossStrategies(enc)
		if len(bindings) > 0 {
			var total float64
			for _, b := range bindings {
				total += b.Strategy.Progress(Trace{Verdict: v}, b.Targets).PrimaryProgress
			}
			return total
		}
		return v.bossNetProgress()
	}

	var leakAlt, progAlt, cycleAlt scoredState
	var bestProg float64
	var bestLeakFirst float64 = -1
	bestLeakCount := best.v.Leaks + 1

	for _, sc := range batch {
		if sc.v == nil || len(sc.v.CivilianLosses) > 0 {
			continue
		}
		sig := lnsSeedSignature(sc)
		if picked[sig] || used[sig] {
			continue
		}
		// Lane 2: independent leak-repair lane
		if best.v.Leaks > 0 && sc.v.Leaks <= best.v.Leaks {
			fl := extractVerdictFacts(sc.v).firstLeakTime
			if sc.v.Leaks < bestLeakCount ||
				(sc.v.Leaks == bestLeakCount && fl > bestLeakFirst && (sc.v.Leaks < best.v.Leaks || fl > bestFirstLeak+0.5)) {
				leakAlt, bestLeakCount, bestLeakFirst = sc, sc.v.Leaks, fl
			}
		}
		// Lane 3: primary boss net-progress lane (consumes BossStrategy.Progress when matched)
		if !(sc.v.Leaks > best.v.Leaks+1 && sc.key.bossProgressBucket <= best.key.bossProgressBucket) {
			p := strategyProgress(sc.v)
			if p > bestProg {
				progAlt, bestProg = sc, p
			}
		}
		// Lane 4: cycle-diversity lane (plan with timed retreat/redeploy cycle)
		if sc.plan != nil && best.plan != nil && len(sc.plan.Retreats) > len(best.plan.Retreats) && sc.v.Leaks <= best.v.Leaks+1 {
			if cycleAlt.v == nil || strategyProgress(sc.v) > strategyProgress(cycleAlt.v) {
				cycleAlt = sc
			}
		}
	}
	for _, cand := range []scoredState{leakAlt, progAlt, cycleAlt} {
		if cand.v == nil {
			continue
		}
		sig := lnsSeedSignature(cand)
		if picked[sig] {
			continue
		}
		picked[sig] = true
		used[sig] = true
		seeds = append(seeds, cand)
	}
	return seeds
}

func lnsWaveRepairLimits(v *Verdict) (survival, wave int) {
	if v == nil || v.Elapsed < 300 {
		return 32, 120
	}
	// Long simulations must leave time for the rest of the neighborhood.
	if v.Leaks <= 1 {
		return 8, 24
	}
	return 12, 24
}

func refineWithV5LNSWithBudget(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	minOps, maxOps int,
	budgetOverride time.Duration,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
	accounting ...*SolveStats,
) (*scoredState, int, string) {
	if len(seeds) == 0 {
		return nil, 0, ""
	}
	best := seeds[0]
	localBest := best
	bestLabel := ""
	localLabel := ""
	totalEvals := 0
	seenPlans := make(map[string]bool, 128)
	for _, s := range seeds {
		if s.plan != nil {
			seenPlans[planCacheSignature(*s.plan)] = true
		}
	}

	maxRounds := 3
	if best.v != nil && best.v.TimedOut && best.v.Life > 0 {
		maxRounds = 5
	}
	const defaultPerRound = 56
	const slowPerRound = 22
	maxLNSWallTime := 14 * time.Second
	if len(best.state) >= 6 || best.v != nil && best.v.TimedOut {
		maxLNSWallTime = 22 * time.Second
	}
	if budgetOverride > 0 {
		maxLNSWallTime = budgetOverride
		if maxLNSWallTime >= 35*time.Second && maxRounds < 9 {
			maxRounds = 9
		}
	}
	slowRoundThreshold := 4 * time.Second
	if scaled := maxLNSWallTime / 6; scaled > slowRoundThreshold {
		slowRoundThreshold = scaled
	}

	rootCtx := parent
	baseWallTime := maxLNSWallTime
	const maxExtensions = 2
	extensionsUsed := 0
	extGrant, hardCap := baseWallTime, 2*baseWallTime
	if baseWallTime >= 30*time.Second {
		extGrant, hardCap = 45*time.Second, baseWallTime+60*time.Second
	}
	lnsStart := time.Now()
	stats := &SolveStats{}
	if len(accounting) > 0 {
		stats = accounting[0]
	}

	maxPerRound := defaultPerRound
	curSeeds := seeds
	if len(curSeeds) > 2 {
		curSeeds = curSeeds[:2]
	}

	maxBreakthroughHops := 2
	if maxLNSWallTime >= 45*time.Second {
		maxBreakthroughHops = 4
	}
	breakthroughUsed := 0
	nextUnusedSeedIdx := len(curSeeds)
	usedBossSeeds := map[string]bool{}
	usedBreakthroughSigs := make(map[string]bool, len(seeds)+4)
	for _, s := range seeds {
		usedBreakthroughSigs[lnsSeedSignature(s)] = true
	}

	finisherPending := false
	for round := 0; round < maxRounds || finisherPending; round++ {
		if rootCtx.Err() != nil {
			break
		}
		finishOnly := finisherPending
		finisherPending = false
		if !finishOnly && round > 0 && time.Since(lnsStart) >= maxLNSWallTime {
			break
		}
		roundStart := time.Now()
		roundCtx, stopRound := context.WithDeadline(rootCtx, lnsStart.Add(maxLNSWallTime))
		pool := lnsBatch{limit: maxPerRound, minOps: minOps, maxOps: maxOps, seen: seenPlans}
		skipWaveRepairs := round > 0 && curSeeds[0].v != nil && curSeeds[0].v.Leaks <= 1 && (barrageProgress(curSeeds[0].v).waves > 0 || (round > 1 && curSeeds[0].v.Elapsed >= 300))
		if !finishOnly && !skipWaveRepairs && maxLNSWallTime >= 30*time.Second && time.Since(lnsStart) < maxLNSWallTime*3/4 {
			// Run survival bench swaps ahead of wave repositioning and cap wave
			// batch size so multi-round LNS can iterate instead of burning the
			// entire wall budget in round 0.
			survLimit, waveLimit := lnsWaveRepairLimits(curSeeds[0].v)
			if surv := waveBenchSurvivalRepairs(st, curSeeds[0], baseCands, roles, allyPool, roster); len(surv) > 0 {
				pool.limit += survLimit
				pool.add(survLimit, curSeeds[0].plan, curSeeds[0].v, surv)
			}
			if wave := waveRepairs(st, curSeeds[0], roles, leakIdx, roster); len(wave) > 0 {
				pool.limit += waveLimit
				pool.add(waveLimit, curSeeds[0].plan, curSeeds[0].v, wave)
			}
		}
		roundLimit := maxPerRound + len(pool.items)
		pool.limit = roundLimit
		if finishOnly {
			// The final repair may have consumed the entire round. Give the
			// newly discovered endgame one bounded pass, independent of depth.
			pool.add(4, best.plan, best.v, buildRemnantFinisherCandidates(st, best, baseCands, roles, roster, pool.limit))
		} else {
			reserved := false
			for idx, sd := range curSeeds {
				if len(pool.items) >= roundLimit {
					break
				}
				// Reserve a few slots for the alternate seed. Return unused slots
				// to the primary seed without marking unevaluated plans as seen.
				if idx == 0 && len(curSeeds) > 1 {
					pool.limit = roundLimit - maxPerRound/8
				}
				pool.addSeed(st, sd, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, maxPerRound == slowPerRound || idx > 0)
				if idx == 0 && len(pool.items) == pool.limit {
					reserved = true
				}
				pool.limit = roundLimit
			}
			if reserved && len(pool.items) < roundLimit {
				pool.addSeed(st, curSeeds[0], baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, maxPerRound == slowPerRound)
			}
		}
		batch := pool.items
		if len(batch) == 0 || roundCtx.Err() != nil {
			stopRound()
			break
		}

		type resItem struct {
			why   string
			index int
			cand  tacticalCandidate
			plan  *core.PlayPlan
			v     *Verdict
			err   error
		}
		outc := make(chan resItem, len(batch))
		jobs := make(chan int, len(batch))
		workers := runtime.NumCPU()
		// Full-horizon simulations compete for memory bandwidth. Run the
		// targeted prefix with limited concurrency so it finishes before
		// the shared deadline instead of cancelling every long evaluation.
		if best.v != nil && best.v.TimedOut {
			workers = min(workers, 4)
		}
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
					if roundCtx.Err() != nil {
						return
					}
					c := batch[i]
					p, v, why, err := evalPlan(roundCtx, c.plan)
					outc <- resItem{why: why, index: i, cand: c, plan: p, v: v, err: err}
				}
			}()
		}
		go func() {
			defer close(jobs)
			for i := range batch {
				select {
				case <-roundCtx.Done():
					return
				case jobs <- i:
				}
			}
		}()
		go func() {
			wg.Wait()
			close(outc)
		}()

		prevBest := best
		wasLeaking := localBest.v != nil && localBest.v.Leaks > 0
		bestFirstLeak, _ := firstLeakInfo(localBest.v)
		reduction := newLNSReduction(localBest)
		eliteBatch := make([]scoredState, len(batch))
		btIndex := len(batch)
		hasBreakthrough := false
		var bestBreakthrough scoredState
		bestBTFirstLeak := 0.0
		// Drain late completions at the internal deadline, but never wait for
		// them past caller cancellation. outc can hold the entire batch.
	reduce:
		for {
			var r resItem
			var ok bool
			select {
			case <-rootCtx.Done():
				break reduce
			case r, ok = <-outc:
				if !ok {
					break reduce
				}
			}
			if !stats.record("lns/"+r.cand.label, r.why, r.v, r.err) {
				continue
			}
			totalEvals++
			// A failed timed order can incidentally improve the verdict.
			// Do not select a plan that introduces new cost/deploy rejections
			// beyond what the seed already had.
			sc := scoredState{
				key:   rankOf(r.v),
				state: r.cand.state,
				plan:  r.plan,
				v:     r.v,
			}
			if !reduction.consider(sc, r.index) {
				continue
			}
			eliteBatch[r.index] = sc
			if !finishOnly && localBest.v != nil && localBest.v.Leaks > 0 {
				candFirstLeak, _ := firstLeakInfo(sc.v)
				delayThresh := 8.0
				if localBest.v.Life > 0 {
					// 临门一脚（2★/1★ 仅差 1~2 漏）：推迟首漏 >=4s 或降漏（哪怕暂未获胜）也作为跳板种子
					delayThresh = 4.0
				}
				isBreakthrough := sc.v.Leaks < localBest.v.Leaks ||
					(bestFirstLeak > 0 && candFirstLeak >= bestFirstLeak+delayThresh &&
						(localBest.v.Life > 0 || sc.v.Leaks <= localBest.v.Leaks)) ||
					(localBest.v.Life == 0 && sc.v.Leaks <= localBest.v.Leaks && sc.v.Elapsed >= localBest.v.Elapsed+8.0)
				if isBreakthrough && !usedBreakthroughSigs[lnsSeedSignature(sc)] {
					if !hasBreakthrough ||
						sc.v.Leaks < bestBreakthrough.v.Leaks ||
						(sc.v.Leaks == bestBreakthrough.v.Leaks && candFirstLeak > bestBTFirstLeak) ||
						(sc.v.Leaks == bestBreakthrough.v.Leaks && candFirstLeak == bestBTFirstLeak && (sc.key.better(bestBreakthrough.key) || (!bestBreakthrough.key.better(sc.key) && r.index < btIndex))) {
						btIndex = r.index
						bestBreakthrough = sc
						bestBTFirstLeak = candFirstLeak
						hasBreakthrough = true
					}
				}
			}
		}
		stopRound()
		roundElapsed := time.Since(roundStart)
		improved := reduction.index >= 0
		bestUpdated := false
		if improved {
			localBest = reduction.winner
			localLabel = batch[reduction.index].label
			if localBest.key.better(best.key) {
				best = localBest
				bestUpdated = true
				bestLabel = localLabel
			}
		}
		if starsOf(best.v) == 3 {
			return &best, totalEvals, bestLabel
		}
		if finishOnly || rootCtx.Err() != nil {
			break
		}
		// A completed evaluation may arrive just after the round deadline.
		// Only global progress earns time, never an alternate seed's local gain.
		if improved && bestUpdated && prevBest.v != nil && extensionsUsed < maxExtensions && maxLNSWallTime < hardCap {
			prev, next := prevBest.v, best.v
			majorBreakthrough := (next.Elapsed >= 300 && next.Elapsed-prev.Elapsed >= 100) ||
				(len(next.VulnerabilityWindows) > 0 && len(prev.VulnerabilityWindows) == 0) ||
				(prev.Leaks > 0 && next.Leaks < prev.Leaks)
			remaining := time.Until(lnsStart.Add(maxLNSWallTime))
			minNeeded := max(2*roundElapsed, min(20*time.Second, baseWallTime/2))
			if majorBreakthrough && remaining < minNeeded {
				targetWall := min(hardCap, time.Since(lnsStart)+extGrant)
				if targetWall > maxLNSWallTime {
					maxLNSWallTime = targetWall
					extensionsUsed++
					if maxRounds < round+4 {
						maxRounds = min(18, round+4)
					}
				}
			}
		}
		curSeeds = bossEliteSeeds(localBest, eliteBatch, usedBossSeeds)
		if !improved && len(curSeeds) == 1 {
			if hasBreakthrough && breakthroughUsed < maxBreakthroughHops && localBest.v != nil && localBest.v.Leaks > 0 {
				breakthroughUsed++
				usedBreakthroughSigs[lnsSeedSignature(bestBreakthrough)] = true
				nearThreeStar := localBest.v.Life > 0 && localBest.v.Leaks <= 2
				if !nearThreeStar && time.Since(roundStart) >= slowRoundThreshold {
					maxPerRound = slowPerRound
				}
				curSeeds = []scoredState{bestBreakthrough, localBest}
				continue
			}
			// Independent multi-start restart on an untried Beam seed when stuck
			// in a losing local optimum with sufficient wall-clock budget left.
			if best.v != nil && !best.v.Won && best.v.Leaks >= 2 && nextUnusedSeedIdx < len(seeds) && time.Since(lnsStart)+15*time.Second < maxLNSWallTime {
				altSeed := seeds[nextUnusedSeedIdx]
				nextUnusedSeedIdx++
				localBest = altSeed
				localLabel = ""
				breakthroughUsed = 0
				curSeeds = []scoredState{altSeed}
				maxPerRound = defaultPerRound
				if round+4 > maxRounds && maxRounds < 18 {
					maxRounds = min(18, round+4)
				}
				continue
			}
			break
		}
		finisherPending = wasLeaking && needsFinisherPass(localBest, st.Options.MaxLifePoint, maxOps, maxRounds-round-1, maxLNSWallTime-time.Since(lnsStart))
		nearThreeStar := localBest.v != nil && localBest.v.Life > 0 && localBest.v.Leaks > 0 && localBest.v.Leaks <= 2
		activeBarrage := localBest.v != nil && barrageProgress(localBest.v).waves > 0
		bossTimeoutPush := localBest.v != nil && !localBest.v.Won && localBest.v.Leaks <= 2 && len(localBest.v.CivilianLosses) == 0 && localBest.v.Elapsed >= 300 && (localBest.v.clearableRemnants() > 0 || len(localBest.v.VulnerabilityWindows) > 0)
		if (nearThreeStar || activeBarrage || bossTimeoutPush) && time.Since(lnsStart)+8*time.Second < maxLNSWallTime {
			// 临门一脚（已过关仅差 1~2 漏）、全屏弹幕护卫或 300s+ Boss 超时斩首推进：保持完整批大小并预留后续接力轮次（受墙钟上限约束）
			maxPerRound = defaultPerRound
			roundCap := round + 3
			if (activeBarrage || bossTimeoutPush) && roundCap > 14 {
				roundCap = 14
			}
			if maxRounds < roundCap {
				maxRounds = roundCap
			}
		} else if improved && time.Since(lnsStart)+8*time.Second < maxLNSWallTime {
			// 仍在持续爬坡且墙钟预算充裕时，不在硬轮次上限处腰斩改进链
			roundCap := min(18, round+2)
			if maxRounds < roundCap {
				maxRounds = roundCap
			}
			if time.Since(roundStart) >= slowRoundThreshold {
				maxPerRound = slowPerRound
			}
		} else if time.Since(roundStart) >= slowRoundThreshold {
			maxPerRound = slowPerRound
		}
	}

	if bestLabel == "" {
		return nil, totalEvals, ""
	}
	return &best, totalEvals, bestLabel
}

const finisherBudget = 14 * time.Second

func needsFinisherPass(best scoredState, maxLife, maxOps, roundsLeft int, remaining time.Duration) bool {
	v := best.v
	if (roundsLeft != 0 && remaining >= finisherBudget) || len(best.state) >= maxOps || v == nil || v.clearableRemnants() <= 0 {
		return false
	}
	if v.TimedOut && v.Leaks == 0 && v.Life == maxLife {
		return true
	}
	return !v.Won && v.Leaks == 0 && len(v.CivilianLosses) == 0 && v.Elapsed >= 300
}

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
	cellFreeWindow := func(pos [2]int, start, end float64) bool {
		if sd.v.replaceCells[pos] {
			return true
		}
		sf := actionFrame(start)
		infEnd := math.IsInf(end, 1)
		var ef int64
		if !infEnd {
			ef = actionFrame(end)
		}
		for _, a := range history {
			if a.cell != pos || math.IsInf(a.start, 1) {
				continue
			}
			if (infEnd || actionFrame(a.start) <= ef) && (math.IsInf(a.end, 1) || actionFrame(a.end) >= sf) {
				return false
			}
		}
		return true
	}
	cellFreeBy := func(pos [2]int, at float64) bool {
		return cellFreeWindow(pos, at, math.Inf(1))
	}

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
			perm := cellFreeWindow(pos, target.at, math.Inf(1))
			finite := false
			if !perm && hasFinite {
				finite = cellFreeWindow(pos, target.at, retreatBound)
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
	rangedSpots := st.Map.RangedSpots()
	meleeSpots := st.Map.MeleeSpots()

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
		base.allowSameCell = true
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
								state:         append(slices.Clone(sd.state), bcCopy),
								plan:          p,
								label:         fmt.Sprintf("板凳定点斩首 %s@%v@%.1fs", bcCopy.Operator, ch.pos, at),
								allowSameCell: true,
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
					state:         sd.state,
					plan:          p,
					label:         fmt.Sprintf("残局再部署补刀 %s@%v@%.1fs", op, ch.pos, at),
					allowSameCell: true,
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
								if !cellFreeBy(mPos, pairT) || mPos == ch.pos {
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
									state:         sd.state,
									plan:          p2,
									label:         fmt.Sprintf("残局配奶补刀 %s+%s@%.1fs", medOp, op, mt),
									allowSameCell: true,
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
