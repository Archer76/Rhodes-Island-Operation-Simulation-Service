package main

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

// solver_v4.go：面向高难图（H17-4 / JT8-3 / H8-4）的生存感知与定向覆盖求解增强。
//
// 从 prts.plus 实战作业中提炼出的四项关键能力：
//   1. 医疗/保活位脱离「敌人路径停留时间（dwell）」剪枝，改为按「可覆盖队友部署格数」全朝向建池，
//      解决 H8-4 / JT8-3 后排奶位（如流明[11,5]左、白面鸮[10,2]左、夜莺[10,6]左）被剪掉或朝向反向的问题；
//   2. 阵亡驱动定向补奶（expandDeathDrivenHealers）：当残局出现干员阵亡（OperatorDeaths > 0）时，
//      读取阵亡干员坐标，精准筛选治疗范围覆盖该格（且覆盖最多在场队友）的医疗/奶盾位；
//   3. 多朝向技能范围补充池（buildMultiDirFallbackPool）：解决 candidates.go 单格单朝向折叠导致
//      H17-4 圣聆初雪[8,3]左 / JT8-3 棘刺[5,2]下 等关键朝向丢失的问题；
//   4. 生存多样性 Beam（selectSurvivalDiverseBeam）：当头部残局存在干员阵亡时，
//      在 Beam 中独立保留「更低阵亡数 / 含治疗保活位」分支，防止火雨/高压图在浅层被纯输出洗光。

// allyCoveragePool 保存所有医疗/保活位在全图合法部署格 × 四朝向上的真实覆盖格（含技能范围并集）。
type allyCoveragePool struct {
	rejectHealing map[string]bool
	roles         map[string]opRoleInfo
	entries       []allyCoverageEntry
}

type allyCoverageEntry struct {
	cand       CandidateRow
	coverSet   map[[2]int]bool
	allyTiles  int // 覆盖到的全图可部署格总数
	isMedic    bool
	isTankHeal bool
	skillOnly  bool
	basicCover map[[2]int]bool
}

func (e allyCoverageEntry) canHeal() bool { return e.isMedic || e.isTankHeal || e.skillOnly }

type allyDeath struct {
	name string
	at   float64
}

// Record the live healing geometry at exit. This preserves active skill
// ranges, displacement and deployment identity without extrapolating timers.
func (v *Verdict) recordHealingAtDeath(target *operator, ops []*operator, at float64) {
	if v.healingAtDeath == nil {
		v.healingAtDeath = map[allyDeath]map[[2]int]bool{}
	}
	key := allyDeath{target.spec.Name, at}
	if !target.acceptsFriendlyHealing() {
		v.healingAtDeath[key] = nil
		return
	}
	cover := map[[2]int]bool{}
	for _, op := range ops {
		if op == target || !op.alive() {
			continue
		}
		if !(op.spec.HealsOnSkill && op.skillActive) && !(op.spec.Heals && math.Abs(op.atkScale()-1) <= 1e-9) {
			continue
		}
		for _, p := range op.targetRange() {
			cover[p] = true
		}
	}
	v.healingAtDeath[key] = cover
}

// For imported timelines without runtime snapshots, count only confirmed
// deployments and their ordinary healing range. Never infer an active skill.
func liveHealingCover(seed scoredState, pool *allyCoveragePool, target string, at float64) map[[2]int]bool {
	if cover, ok := seed.v.healingAtDeath[allyDeath{target, at}]; ok {
		return cover
	}
	if pool == nil || pool.rejectHealing[target] {
		return nil
	}
	orders := map[string][]CandidateRow{}
	if seed.plan != nil {
		for _, d := range seed.plan.Deploys {
			orders[d.Operator] = append(orders[d.Operator], CandidateRow{Operator: d.Operator, Position: d.Position, Direction: d.Direction, Skill: d.Skill})
		}
	} else {
		for _, c := range seed.state {
			orders[c.Operator] = append(orders[c.Operator], c)
		}
	}
	live := map[string]CandidateRow{}
	for _, ev := range seed.v.Events {
		if ev.T > at {
			continue
		}
		name := eventOperatorName(ev.Who)
		switch ev.Kind {
		case "deploy":
			if rows := orders[name]; len(rows) > 0 {
				live[name] = rows[0]
				orders[name] = rows[1:]
			}
		case "death", "retreat":
			delete(live, name)
		}
	}
	cover := map[[2]int]bool{}
	for _, e := range pool.entries {
		c, ok := live[e.cand.Operator]
		if !ok || !e.isMedic || e.skillOnly || c.Operator == target || c.Position != e.cand.Position || c.Direction != e.cand.Direction {
			continue
		}
		cells := e.basicCover
		if cells == nil {
			cells = e.coverSet
		}
		for p := range cells {
			cover[p] = true
		}
	}
	return cover
}

// buildAllyCoveragePool 为候选名单中的医疗/辅助/重装干员构建全图四朝向队友覆盖池（不以敌人 dwell 剪枝）。
func buildAllyCoveragePool(
	st *Stage,
	q SolveQuery,
	roster *core.RosterRead,
	roles map[string]opRoleInfo,
	baseCands []CandidateRow,
) *allyCoveragePool {
	if st == nil || roster == nil || len(q.Operators) == 0 {
		return nil
	}
	chars, err := loadCharTable()
	if err != nil {
		return nil
	}
	skillTable, _ := loadSkillTableSnapshot()
	if q.loadouts == nil {
		q.loadouts = searchLoadouts(q, roster)
	}
	byName := make(map[string]core.RosterEntry, len(roster.Entries))
	for _, e := range roster.Entries {
		byName[e.Name] = e
	}
	// 复用 baseCands 中已经解析好的 CharID / Skill / SkillLevel / Mastery
	sampleByOp := make(map[string]CandidateRow, len(baseCands))
	for _, c := range baseCands {
		if _, ok := sampleByOp[c.Operator]; !ok {
			sampleByOp[c.Operator] = c
		}
	}

	meleeSpots := st.Map.MeleeSpots()
	rangedSpots := st.Map.RangedSpots()
	allDeployable := make(map[[2]int]bool, len(meleeSpots)+len(rangedSpots))
	for _, p := range meleeSpots {
		allDeployable[p] = true
	}
	for _, p := range rangedSpots {
		allDeployable[p] = true
	}

	dirs := []string{"Right", "Left", "Up", "Down"}
	pool := &allyCoveragePool{rejectHealing: map[string]bool{}}
	if q.weighted {
		pool.roles = roles
	}

	for _, name := range q.Operators {
		entry, ok := byName[name]
		if !ok {
			continue
		}
		cid := entry.CharID
		if cid == "" {
			if sc, ok := sampleByOp[name]; ok {
				cid = sc.CharID
			}
		}
		if cid == "" {
			continue
		}
		meta, ok := loadSolverCharMeta(chars, cid)
		if !ok {
			continue
		}
		entry.CharID = cid
		stats, err := OperatorStatsFor(rosterCalcConfig(entry), "round")
		if err != nil {
			continue
		}
		if !stats.acceptsFriendlyHealing() {
			pool.rejectHealing[name] = true
		}
		if !stats.Heals && !stats.HealsOnSkill {
			continue
		}
		// 更新 roles（防止此前被 dwell 剪光的医疗干员不在 roles 里）
		if roles != nil {
			cost, block := rosterEconomics(entry)
			roles[name] = opRoleInfo{
				CharID:             cid,
				Burst:              roles[name].Burst,
				WaveClear:          roles[name].WaveClear,
				Block:              block,
				Profession:         meta.Profession,
				IsVanguard:         meta.Profession == "PIONEER",
				IsSupport:          true,
				IsMelee:            meta.Position == "MELEE",
				DeployCost:         cost,
				IsAutoSkillEnabler: findAutoSkillEnablerSlot(skillTable, meta, entry.Elite) > 0,
			}
		}

		melee, err := isMeleeChar(cid)
		if err != nil {
			continue
		}
		spotList := rangedSpots
		if melee {
			spotList = meleeSpots
		}
		for _, loadout := range q.loadouts[name] {
			ranges := resolvedRanges(loadout, roster)
			baseRel, skillRel := ranges.basic, ranges.active
			slot, skillLevel, mastery := loadout.Skill, loadout.SkillLevel, loadout.Mastery
			if !stats.Heals {
				baseRel = nil
			}

			for _, sp := range spotList {
				pos := [2]int{sp[0], sp[1]}
				for _, dir := range dirs {
					fp, ferr := Footprint(baseRel, dir, pos[0], pos[1])
					if ferr != nil {
						continue
					}
					cover := make(map[[2]int]bool, len(fp)+len(skillRel))
					cells := make([][2]int, 0, len(fp))
					for _, c := range fp {
						p := [2]int{c[0], c[1]}
						if !cover[p] {
							cover[p] = true
							cells = append(cells, p)
						}
					}
					basic := make(map[[2]int]bool, len(cover))
					for cell := range cover {
						basic[cell] = true
					}
					if len(skillRel) > 0 {
						if sfp, err := Footprint(skillRel, dir, pos[0], pos[1]); err == nil {
							for _, c := range sfp {
								p := [2]int{c[0], c[1]}
								if !cover[p] {
									cover[p] = true
									cells = append(cells, p)
								}
							}
						}
					}
					allyTiles := 0
					for _, p := range cells {
						if allDeployable[p] && p != pos {
							allyTiles++
						}
					}
					if allyTiles == 0 {
						continue
					}
					pool.entries = append(pool.entries, allyCoverageEntry{
						cand: CandidateRow{
							Operator:   name,
							CharID:     cid,
							Position:   pos,
							Direction:  dir,
							Skill:      slot,
							Mastery:    mastery,
							SkillLevel: skillLevel,
							Value:      float64(allyTiles),
							Cells:      cells,
						},
						coverSet:   cover,
						allyTiles:  allyTiles,
						isMedic:    stats.Heals,
						isTankHeal: stats.HealsOnSkill && meta.Profession == "TANK",
						skillOnly:  !stats.Heals && stats.HealsOnSkill,
						basicCover: basic,
					})
				}
			}
		}

	}
	sort.SliceStable(pool.entries, func(i, j int) bool {
		if pool.entries[i].isMedic != pool.entries[j].isMedic {
			return pool.entries[i].isMedic
		}
		return pool.entries[i].allyTiles > pool.entries[j].allyTiles
	})
	return pool
}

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
