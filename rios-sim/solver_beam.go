package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"rios-sim/core"
)

// --- Initial Deployment and Beam Diversity ---

// expandDepthStatesV2 构造本层候选状态：
//  1. 常规尾部追加（base 候选）；
//  2. 故障驱动扩展：当 seed 存在漏怪时，补充全量池中排在 per_op 之后的额外格位/朝向，
//     并对已在场的六星干员生成「原地切换备选技能」动作（线性成本 +k，避免 3^N 爆炸）；
//  3. 先锋前置插入：当 seed 非空且尚未包含先锋时，尝试把先锋插入队首以提前整队费用落地轴。
func expandDepthStatesV2(
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
) ([][]CandidateRow, int) {
	states := make([][]CandidateRow, 0, maxInt(1, len(seeds))*len(baseCands))
	seenExact := map[string]bool{}
	tried := 0

	addState := func(seq []CandidateRow) {
		var b strings.Builder
		for i, c := range seq {
			if i > 0 {
				b.WriteByte('|')
			}
			fmt.Fprintf(&b, "%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		}
		k := b.String()
		if seenExact[k] {
			return
		}
		seenExact[k] = true
		tried++
		states = append(states, seq)
	}

	if len(seeds) == 0 {
		for _, cand := range baseCands {
			addState([]CandidateRow{cand})
		}
		return states, tried
	}

	for _, seedWrap := range seeds {
		seed := seedWrap.state
		usedOp := make(map[string]bool, len(seed))
		usedPos := make(map[[2]int]bool, len(seed))
		hasVanguard := false
		for _, c := range seed {
			usedOp[c.Operator] = true
			usedPos[c.Position] = true
			if roles[c.Operator].IsVanguard {
				hasVanguard = true
			}
		}

		hasLeak := seedWrap.v != nil && len(seedWrap.v.LeakEvents) > 0
		unDeployed := seedWrap.v != nil && seedWrap.v.Deployed < len(seed)
		earlyLeak := false
		if hasLeak {
			firstLeak := seedWrap.v.Elapsed
			for _, le := range seedWrap.v.LeakEvents {
				if t, ok := le[0].(float64); ok && t > 0 && (firstLeak <= 0 || t < firstLeak) {
					firstLeak = t
				}
			}
			earlyLeak = firstLeak > 0 && firstLeak < 75.0
		}
		headCost := 0
		if len(seed) > 0 {
			headCost = roles[seed[0].Operator].DeployCost
		}
		needFrontInsert := hasLeak && (unDeployed || earlyLeak)
		frontInsertedOp := map[string]bool{}

		// 1. 常规尾部追加
		for _, cand := range baseCands {
			if usedOp[cand.Operator] || usedPos[cand.Position] {
				continue
			}
			next := make([]CandidateRow, 0, len(seed)+1)
			next = append(next, seed...)
			next = append(next, cand)
			addState(next)

			candRole := roles[cand.Operator]
			// 3. 先锋前置插入：让低费回费先锋提前整队费用曲线
			if !hasVanguard && candRole.IsVanguard {
				prep := make([]CandidateRow, 0, len(seed)+1)
				prep = append(prep, cand)
				prep = append(prep, seed...)
				addState(prep)
				frontInsertedOp[cand.Operator] = true
				continue
			}
			// 4. 早漏 / 队尾未部署前插：打破高费高台锁死队首导致的卡费与早漏死锁（每干员仅取最优 1 格）
			if !frontInsertedOp[cand.Operator] {
				cheaperThanHead := candRole.DeployCost > 0 && headCost > 0 && candRole.DeployCost < headCost
				if needFrontInsert && (candRole.IsMelee || cheaperThanHead || candRole.IsAutoSkillEnabler) {
					prep := make([]CandidateRow, 0, len(seed)+1)
					prep = append(prep, cand)
					prep = append(prep, seed...)
					addState(prep)
					frontInsertedOp[cand.Operator] = true
				} else if hasLeak && candRole.IsAutoSkillEnabler {
					// 赋能核心（如冻河 S2）即使在中后期漏怪也不应排到 7~9 位来不及落地，尝试插到靠前位置
					insertAt := 1
					if len(seed) < 2 {
						insertAt = 0
					}
					prep := make([]CandidateRow, 0, len(seed)+1)
					prep = append(prep, seed[:insertAt]...)
					prep = append(prep, cand)
					prep = append(prep, seed[insertAt:]...)
					addState(prep)
					frontInsertedOp[cand.Operator] = true
				}
			}
		}

		// 5. 若当前队列队尾干员在失败前甚至未能落地（费用/顺序阻塞），尝试把队内更便宜或近战干员提拔到队首
		if unDeployed && len(seed) >= 2 {
			for idx := 1; idx < len(seed); idx++ {
				r := roles[seed[idx].Operator]
				if r.IsVanguard || r.IsMelee || (r.DeployCost > 0 && headCost > 0 && r.DeployCost < headCost) {
					reordered := make([]CandidateRow, 0, len(seed))
					reordered = append(reordered, seed[idx])
					reordered = append(reordered, seed[:idx]...)
					reordered = append(reordered, seed[idx+1:]...)
					addState(reordered)
				}
			}
		}

		// 2. 故障驱动补充：当前分支存在漏怪时，拉入 per_op 之外的高价值补充位，并尝试原地切换在场六星的备选技能
		if seedWrap.v != nil && len(seedWrap.v.LeakEvents) > 0 {
			for _, cand := range fallbackCands {
				if usedOp[cand.Operator] || usedPos[cand.Position] {
					continue
				}
				next := make([]CandidateRow, 0, len(seed)+1)
				next = append(next, seed...)
				next = append(next, cand)
				addState(next)
			}
			for idx, placed := range seed {
				alts := altSkills[placed.Operator]
				for _, alt := range alts {
					if alt.Skill == placed.Skill {
						continue
					}
					swapped := append([]CandidateRow(nil), seed...)
					swapped[idx].Skill = alt.Skill
					swapped[idx].Mastery = alt.Mastery
					swapped[idx].SkillLevel = alt.SkillLevel
					addState(swapped)
				}
			}
		}
	}
	return states, tried
}

// selectDiverseBeamV2 在排序去重后的候选中选取 beam 条，
// 当 beam >= 3 时为「先锋经济开局」或「保活辅助」保留 1 个多样性席位，避免第 1~2 层被纯输出清光。
func selectDiverseBeamV2(uniq []scoredState, beam int, roles map[string]opRoleInfo) []scoredState {
	if len(uniq) <= beam {
		return uniq
	}
	selected := append([]scoredState(nil), uniq[:beam]...)
	if beam < 3 {
		return selected
	}
	hasUtility := func(st []CandidateRow) bool {
		for _, c := range st {
			r := roles[c.Operator]
			if r.IsVanguard || r.IsSupport {
				return true
			}
		}
		return false
	}
	for _, s := range selected {
		if hasUtility(s.state) {
			return selected
		}
	}
	// 绝不替换已经拿到 3★ 的分支
	if starsOf(selected[beam-1].v) == 3 {
		return selected
	}
	for _, cand := range uniq[beam:] {
		if hasUtility(cand.state) {
			selected[beam-1] = cand
			break
		}
	}
	return selected
}

// --- Survival and Healing ---

// expandDeathDrivenHealers 针对出现干员阵亡的残局，精准生成覆盖阵亡干员坐标（且覆盖最多在场队友）的
// 医疗/保活位部署候选，不再依赖敌人路径 dwell。
func expandDeathDrivenHealers(
	seed scoredState,
	pool *allyCoveragePool,
	usedOp map[string]bool,
	usedPos map[[2]int]bool,
	maxPerOp int,
	maxTotal int,
) []CandidateRow {
	if pool == nil || len(pool.entries) == 0 || seed.v == nil || (seed.v.OperatorDeaths == 0 && (pool.roles == nil || len(seed.state) < 2)) {
		return nil
	}
	if maxPerOp <= 0 {
		maxPerOp = 2
	}
	if maxTotal <= 0 {
		maxTotal = 8
	}

	// 找出阵亡干员的站位坐标
	posByOp := make(map[string][2]int, len(seed.state))
	placedPositions := make([][2]int, 0, len(seed.state))
	for _, c := range seed.state {
		posByOp[c.Operator] = c.Position
		placedPositions = append(placedPositions, c.Position)
	}
	dyingPositions := map[[2]int]bool{}
	uncovered := map[[2]int]bool{}
	for _, ev := range seed.v.Events {
		if ev.Kind == "death" {
			name := eventOperatorName(ev.Who)
			if p, ok := posByOp[name]; ok && !pool.rejectHealing[name] {
				cover := liveHealingCover(seed, pool, name, ev.T)
				if cover == nil {
					continue
				}
				if !cover[p] {
					uncovered[p] = true
				}
				dyingPositions[p] = true
			}
		}
	}
	// 若判决记录了阵亡数但事件未含具体名字，则视全部在场干员为需保护目标
	if len(dyingPositions) == 0 {
		for _, ev := range seed.v.Events {
			if ev.Kind == "death" {
				return nil
			}
		}
		for _, c := range seed.state {
			if !pool.rejectHealing[c.Operator] {
				dyingPositions[c.Position] = true
			}
		}
	}

	type scoredHealer struct {
		cand       CandidateRow
		hub        float64
		uncovered  int
		dyingCover int
		allyCover  int
		allyTiles  int
		isMedic    bool
	}
	hits := make([]scoredHealer, 0, 16)
	for _, e := range pool.entries {
		if !e.canHeal() || usedOp[e.cand.Operator] || usedPos[e.cand.Position] {
			continue
		}
		dyingCover, missing := 0, 0
		for _, dp := range placedPositions {
			if dyingPositions[dp] && e.coverSet[dp] {
				dyingCover++
				if uncovered[dp] {
					missing++
				}
			}
		}
		if dyingCover == 0 {
			continue
		}
		allyCover := 0
		for _, ap := range placedPositions {
			if e.coverSet[ap] {
				allyCover++
			}
		}
		hits = append(hits, scoredHealer{
			hub:        hubScore(seed, e.coverSet, pool.roles, dyingPositions),
			cand:       e.cand,
			uncovered:  missing,
			dyingCover: dyingCover,
			allyCover:  allyCover,
			allyTiles:  e.allyTiles,
			isMedic:    e.isMedic,
		})
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].uncovered != hits[j].uncovered {
			return hits[i].uncovered > hits[j].uncovered
		}
		if hits[i].hub != hits[j].hub {
			return hits[i].hub > hits[j].hub
		}
		if hits[i].dyingCover != hits[j].dyingCover {
			return hits[i].dyingCover > hits[j].dyingCover
		}
		if hits[i].isMedic != hits[j].isMedic {
			return hits[i].isMedic
		}
		if hits[i].allyCover != hits[j].allyCover {
			return hits[i].allyCover > hits[j].allyCover
		}
		return hits[i].allyTiles > hits[j].allyTiles
	})

	out := make([]CandidateRow, 0, maxTotal)
	perOp := map[string]int{}
	for _, h := range hits {
		if perOp[h.cand.Operator] >= maxPerOp {
			continue
		}
		perOp[h.cand.Operator]++
		out = append(out, h.cand)
		if len(out) >= maxTotal {
			break
		}
	}
	return out
}

// Keep traffic and newly covered boss or stationary cells on separate budgets.
func buildMultiDirFallbackPool(
	st *Stage,
	inputs *buildInputs,
	speedScale float64,
	baseCands []CandidateRow,
	maxAltPerOp int,
) []CandidateRow {
	if st == nil || len(baseCands) == 0 || maxAltPerOp <= 0 {
		return nil
	}
	var lib *EnemyLibrary
	if inputs != nil {
		if l, err := inputs.enemies(); err == nil {
			lib = l
		}
	}
	if lib == nil {
		if l, err := LoadEnemyLibrary(); err == nil {
			lib = l
		}
	}
	if lib == nil {
		return nil
	}
	if speedScale == 0 {
		speedScale = 1.0
	}
	plans, _, _ := st.RoutePlans()
	arrivals, _, aerr := EnemyArrivals(st, lib, speedScale, plans)
	if aerr != nil {
		return nil
	}
	targetCells := map[[2]int]bool{}
	for _, a := range arrivals {
		if friendlyNeutralSpawn(a.EnemyID) {
			continue
		}
		if a.Speed > 0 || a.Vanished {
			es, err := StatsForSpawn(lib, st, a.EnemyID, a.Level)
			if err != nil || !isEnemyBossLevelType(es.LevelType) {
				continue
			}
		}
		if points := plans[a.Route].Points; len(points) > 0 {
			targetCells[cellOf(points[0])] = true
		}
		for _, visit := range a.Visits {
			targetCells[visit.Cell] = true
		}
	}
	index := NewArrivalIndex(arrivals)
	var roster *core.RosterRead
	if inputs != nil {
		roster = inputs.roster
	}
	heat := solverHeat(inputs, st, lib, arrivals)
	existing := map[string]bool{}
	for _, c := range baseCands {
		existing[candKey(c)] = true
	}
	perOp := map[string]int{}
	targetPerOp := map[string]int{}
	var out []CandidateRow
	for _, c := range baseCands {
		wantTarget := len(targetCells) > 0 && targetPerOp[c.Operator] < maxAltPerOp
		if (!wantTarget && perOp[c.Operator] >= maxAltPerOp) || c.GlobalSkill > 0 || c.Dwell <= 0 {
			continue
		}
		ranges := resolvedRanges(c, roster)
		var best, target CandidateRow
		bestCount := 0
		for _, dir := range cardinalDirections {
			alt := c
			alt.Direction = dir
			if existing[candKey(alt)] {
				continue
			}
			ranges.score(&alt, index, heat, c.Value/c.Dwell)
			if alt.Dwell > best.Dwell {
				best = alt
			}
			if !wantTarget {
				continue
			}
			// Stationary spawns may have no visits. Use geometry even at zero dwell.
			count := 0
			for _, cell := range alt.Cells {
				if targetCells[cell] && !slices.Contains(c.Cells, cell) {
					count++
				}
			}
			// Equal scores and counts retain cardinalDirections order.
			if count > 0 && (bestCount == 0 || alt.Value > target.Value || (alt.Value == target.Value && count > bestCount)) {
				target, bestCount = alt, count
			}
		}
		if perOp[c.Operator] < maxAltPerOp && best.Dwell > 0 && best.Dwell >= c.Dwell*0.55 {
			out = append(out, best)
			existing[candKey(best)] = true
			perOp[c.Operator]++
		}
		if bestCount > 0 && !existing[candKey(target)] {
			out = append(out, target)
			existing[candKey(target)] = true
			targetPerOp[c.Operator]++
		}
	}
	return out
}

// selectSurvivalDiverseBeam 升级版多样性 Beam：
//   - 当 beam >= 3 时，独立保留 1 个「更低干员阵亡数」生存席位（若当前头部存在干员阵亡）；
//   - 独立保留 1 个「医疗/保活位」席位（不再被单先锋占满而放弃治疗位）；
//   - 绝不替换已经拿到 3★ 的分支。
func selectSurvivalDiverseBeam(uniq []scoredState, beam int, roles map[string]opRoleInfo) []scoredState {
	if len(uniq) <= beam {
		return uniq
	}
	selected := append([]scoredState(nil), uniq[:beam]...)
	if beam < 3 {
		return selected
	}
	hasHealerOrTank := func(st []CandidateRow) bool {
		for _, c := range st {
			if roles[c.Operator].IsSupport {
				return true
			}
		}
		return false
	}
	hasAnyUtility := func(st []CandidateRow) bool {
		for _, c := range st {
			r := roles[c.Operator]
			if r.IsVanguard || r.IsSupport {
				return true
			}
		}
		return false
	}
	deathsOf := func(s scoredState) int {
		if s.v == nil {
			return 0
		}
		return s.v.OperatorDeaths
	}

	// 槽位 1（最末位）：若全员都有阵亡，保留一个阵亡数严格更低的生存分支
	minDeaths := deathsOf(selected[0])
	for _, s := range selected[1:] {
		if d := deathsOf(s); d < minDeaths {
			minDeaths = d
		}
	}
	replacedLast := false
	if minDeaths > 0 && starsOf(selected[beam-1].v) < 3 {
		for _, cand := range uniq[beam:] {
			if deathsOf(cand) < minDeaths {
				selected[beam-1] = cand
				replacedLast = true
				break
			}
		}
	}

	// 槽位 2：若当前 Beam 中没有任何治疗/保活位（IsSupport），保留一个含治疗/保活位的分支
	hasSupport := false
	for _, s := range selected {
		if hasHealerOrTank(s.state) {
			hasSupport = true
			break
		}
	}
	if !hasSupport {
		slotIdx := beam - 1
		if replacedLast && beam >= 4 {
			slotIdx = beam - 2
		}
		if starsOf(selected[slotIdx].v) < 3 {
			for _, cand := range uniq[beam:] {
				if hasHealerOrTank(cand.state) {
					selected[slotIdx] = cand
					hasSupport = true
					break
				}
			}
		}
	}

	// 兜底：若仍无任何功能位（含先锋），沿用原多样性保护
	if !hasSupport {
		anyUtil := false
		for _, s := range selected {
			if hasAnyUtility(s.state) {
				anyUtil = true
				break
			}
		}
		if !anyUtil && starsOf(selected[beam-1].v) < 3 {
			for _, cand := range uniq[beam:] {
				if hasAnyUtility(cand.state) {
					selected[beam-1] = cand
					break
				}
			}
		}
	}
	// 浅层（第 1~2 层）近战/低费开局多样性保护：
	// 当头部全部为高台开局且存在漏怪时，保留 1 个近战/先锋开局分支，避免早期即锁死高费高台队列
	if beam >= 4 && len(selected) > 0 && len(selected[0].state) <= 2 &&
		selected[0].v != nil && len(selected[0].v.LeakEvents) > 0 {
		hasGroundHead := func(st []CandidateRow) bool {
			if len(st) == 0 {
				return false
			}
			r := roles[st[0].Operator]
			return r.IsMelee || r.IsVanguard
		}
		anyGroundHead := false
		for _, s := range selected {
			if hasGroundHead(s.state) {
				anyGroundHead = true
				break
			}
		}
		if !anyGroundHead {
			slotIdx := beam - 2
			if starsOf(selected[slotIdx].v) < 3 {
				for _, cand := range uniq[beam:] {
					if hasGroundHead(cand.state) {
						selected[slotIdx] = cand
						break
					}
				}
			}
		}
	}
	return selected
}

// expandDepthStatesWithHealers 在 expandDepthStatesV2 基础上叠加「阵亡驱动定向补奶」扩展，
// 当残局出现干员阵亡时，精准把覆盖阵亡格位的医疗/奶盾部署位纳入本层求值。
func expandDepthStatesWithHealers(
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
) ([][]CandidateRow, int) {
	states, tried := expandDepthStatesV2(seeds, baseCands, fallbackCands, roles, altSkills)
	if allyPool == nil || len(seeds) == 0 {
		return states, tried
	}
	seenExact := make(map[string]bool, len(states))
	sigOf := func(seq []CandidateRow) string {
		out := ""
		for i, c := range seq {
			if i > 0 {
				out += "|"
			}
			out += fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		}
		return out
	}
	for _, st := range states {
		seenExact[sigOf(st)] = true
	}

	for _, seedWrap := range seeds {
		if seedWrap.v == nil || (seedWrap.v.OperatorDeaths == 0 && (allyPool == nil || allyPool.roles == nil)) {
			continue
		}
		seed := seedWrap.state
		usedOp := make(map[string]bool, len(seed))
		usedPos := make(map[[2]int]bool, len(seed))
		for _, c := range seed {
			usedOp[c.Operator] = true
			usedPos[c.Position] = true
		}
		healers := expandDeathDrivenHealers(seedWrap, allyPool, usedOp, usedPos, 2, 8)
		for _, h := range healers {
			next := make([]CandidateRow, 0, len(seed)+1)
			next = append(next, seed...)
			next = append(next, h)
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

// --- Opener Diversity and First Death ---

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

// splitLaneOpeners handles two early ground routes that pass adjacent
// tiles and then diverge. Put a damage dealer on the crossing facing
// the other lane, and a combat vanguard on the last free approach tile.
// Replacing one row with two keeps this a single beam-depth expansion.
func splitLaneOpeners(sd scoredState, idx *leakRouteIndex, roles map[string]opRoleInfo) [][]CandidateRow {
	if idx == nil || sd.v == nil || !sd.v.Won || len(sd.v.LeakPaths) != 2 || len(sd.state) < 2 {
		return nil
	}
	paths := sd.v.LeakPaths
	for _, p := range paths {
		if p.IsFlying || p.Hidden || p.Time <= 0 || p.Time > 35 || len(p.Visits) < 2 {
			return nil
		}
	}
	if paths[0].Visits[len(paths[0].Visits)-1].Cell == paths[1].Visits[len(paths[1].Visits)-1].Cell {
		return nil
	}
	busy := map[[2]int]bool{}
	used := map[string]bool{}
	for _, c := range sd.state {
		busy[c.Position] = true
		used[c.Operator] = true
	}
	var out [][]CandidateRow
	for pi, p := range paths {
		other := paths[1-pi]
		for i, old := range sd.state {
			if old.Operator == idx.support || !roles[old.Operator].IsMelee {
				continue
			}
			j := slices.IndexFunc(p.Visits, func(v routeVisit) bool { return v.Cell == old.Position })
			if j < 0 {
				continue
			}
			for _, a := range idx.entries {
				c := a.cand
				if !a.isMelee || a.isVanguard || c.Position != old.Position || (used[c.Operator] && c.Operator != old.Operator) {
					continue
				}
				step := facingVector(c.Direction)
				front := [2]int{c.Position[0] + step[0], c.Position[1] + step[1]}
				if !slices.ContainsFunc(other.Visits, func(v routeVisit) bool { return v.Cell == front }) {
					continue
				}
				if idx.costIncreaseTime > 0 && float64(a.deployCost) > idx.initialCost+p.Visits[j].At/idx.costIncreaseTime+1 {
					continue
				}
				for k := len(other.Visits) - 1; k > 0; k-- {
					pos := other.Visits[k].Cell
					if busy[pos] {
						continue
					}
					found := false
					for _, b := range idx.entries {
						d := b.cand
						if !b.isVanguard || !b.isMelee || d.Position != pos || used[d.Operator] || roles[d.Operator].NoGroundBlockOnSkill || roles[d.Operator].Block <= 0 {
							continue
						}
						face := facingVector(d.Direction)
						prev := other.Visits[k-1].Cell
						if face[0]*(prev[0]-pos[0])+face[1]*(prev[1]-pos[1]) <= 0 {
							continue
						}
						if idx.costIncreaseTime > 0 && float64(a.deployCost+b.deployCost) > idx.initialCost+other.Time/idx.costIncreaseTime+1 {
							continue
						}
						next := make([]CandidateRow, 0, len(sd.state)+1)
						next = append(next, c, d)
						next = append(next, sd.state[:i]...)
						next = append(next, sd.state[i+1:]...)
						out = append(out, next)
						if len(out) >= 24 {
							return out
						}
						found = true
					}
					if found {
						break
					}
				}
			}
		}
	}
	return out
}

// --- Death-Driven Deployment Expansion ---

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
		if si == 0 {
			for _, next := range splitLaneOpeners(seedWrap, leakIdx, roles) {
				pushState(next)
			}
		}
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

// A linked boss needs both a viable opener and a later damage window.
// Interleave siblings before truncation so one seed cannot consume every slot.
func expandBalancedBeam(seeds []scoredState, expand func([]scoredState) ([][]CandidateRow, int), limit int) ([][]CandidateRow, int) {
	groups := make([][][]CandidateRow, len(seeds))
	tried := 0
	for i := range seeds {
		rows, n := expand(seeds[i : i+1])
		groups[i] = rows
		tried += n
	}
	seen := map[string]bool{}
	var result [][]CandidateRow
	for len(result) < limit {
		before := len(result)
		for i := range groups {
			for len(groups[i]) > 0 {
				row := groups[i][0]
				groups[i] = groups[i][1:]
				key := exactOrderSig(row)
				if seen[key] {
					continue
				}
				seen[key] = true
				result = append(result, row)
				break
			}
			if len(result) == limit {
				break
			}
		}
		if before == len(result) {
			break
		}
	}
	return result, tried
}
