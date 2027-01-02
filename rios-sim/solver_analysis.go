package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"rios-sim/core"
	"rios-sim/data"
)

// --- Operator Traits ---

var descriptionMarkup = regexp.MustCompile(`<[@$][^>]*>|</>`)

func fastRedeploy(seconds float64) bool { return seconds > 0 && seconds <= 25 }

func rosterCalcConfig(e core.RosterEntry) OperatorCalcConfig {
	cfg := OperatorCalcConfig{CharID: e.CharID, Elite: e.Elite, Level: e.Level, Potential: max(1, e.Potential), ModuleLevel: e.ModuleLevel}
	if e.Trust != nil {
		cfg.Trust = *e.Trust
	}
	if e.Module != nil {
		cfg.Module = *e.Module
	}
	return cfg
}

// Use the same panel as battle setup. A partial roster may only support
// the phase value, which is used for candidate generation only.
func rosterRedeploy(e core.RosterEntry, m matcherCharMeta) float64 {
	if e.CharID != "" && e.Level > 0 {
		cfg := rosterCalcConfig(e)
		if st, err := OperatorStatsFor(cfg, "round"); err == nil {
			if rt, err := totalOrDef(st.Total, "respawnTime", 0); err == nil && rt > 0 {
				return rt
			}
		}
	}
	if e.Elite >= 0 && e.Elite < len(m.Phases) {
		frames := m.Phases[e.Elite].AttributesKeyFrames
		if len(frames) > 0 {
			return frames[0].Data.Respawn
		}
	}
	return 0
}

var controlTypes = []struct{ keyword, tag string }{
	{"眩晕", "stun"}, {"冻结", "freeze"}, {"浮空", "levitate"}, {"沉睡", "sleep"}, {"寒冷", "cold"},
}

func markControls(tags map[string]bool, desc string) {
	for _, c := range controlTypes {
		if strings.Contains(desc, c.keyword) {
			tags[c.tag] = true
			tags["status_control"] = true
		}
	}
}

// Only penalize when every available control faces high immunity.
// Cold alone still slows and cannot be equated to freeze.
func controlsResisted(p StageProfile, tags map[string]bool) bool {
	if p.TotalEnemies <= 0 || tags["cold"] {
		return false
	}
	found := false
	for _, x := range []struct {
		tag   string
		count int
	}{
		{"stun", p.StunImmuneCount}, {"freeze", p.FrozenImmuneCount}, {"levitate", p.LevitateImmuneCount}, {"sleep", p.SleepImmuneCount},
	} {
		if tags[x.tag] {
			found = true
			if x.count*2 < p.TotalEnemies {
				return false
			}
		}
	}
	return found
}

type airModes struct{ basic, active bool }

func airEligibility(e core.RosterEntry, slot int) airModes {
	if !allowsFlyingTarget(e.CharID) || slot > e.Elite+1 {
		return airModes{}
	}
	chars, _ := loadCharTable()
	var meta matcherCharMeta
	if json.Unmarshal(chars[e.CharID], &meta) != nil {
		return airModes{}
	}
	trait := descriptionMarkup.ReplaceAllString(meta.Description, "")
	remote := strings.Contains(trait, "远程攻击") || strings.Contains(trait, "空中")
	basic := (remote || (meta.Position == "RANGED" && meta.Profession != "MEDIC" && meta.SubProfessionID != "bard" && meta.SubProfessionID != "blessing")) && !strings.Contains(trait, "地面敌人") && !strings.Contains(trait, "通常不攻击")
	modes := airModes{basic, basic}
	if slot > 0 && slot <= len(meta.Skills) {
		level, _, err := resolveSlotTraining(e, slot, nil)
		if err != nil {
			return modes
		}
		sk, err := SkillMetaFor(meta.Skills[slot-1].SkillID, level)
		if err != nil {
			return modes
		}
		desc := descriptionMarkup.ReplaceAllString(sk.Description, "")
		switch {
		case strings.Contains(desc, "无法对空") || strings.Contains(desc, "仅攻击地面") || strings.Contains(desc, "只攻击地面"):
			modes.active = false
		case strings.Contains(desc, "可以对空") || strings.Contains(desc, "可对空") || strings.Contains(desc, "可以攻击空中") || strings.Contains(desc, "攻击空中单位"):
			modes.active = true
		case strings.Contains(desc, "停止攻击") && !strings.Contains(desc, "锁定敌人攻击"):
			modes.active = false
		}
	}
	return modes
}

func setAirTag(tags map[string]bool, e core.RosterEntry, slots []int) {
	delete(tags, "anti_air")
	for _, slot := range slots {
		a := airEligibility(e, slot)
		if a.basic || a.active {
			tags["anti_air"] = true
			return
		}
	}
}

// --- Ranges and Footprints ---

var cardinalDirections = [...]string{"Right", "Left", "Up", "Down"}

// Resolve the selected level, falling back to the basic range only when the
// skill has no independent range. Never infer a shape from a distance.
func rosterForCandidate(c CandidateRow, roster *core.RosterRead) core.RosterEntry {
	if roster != nil {
		for _, e := range roster.Entries {
			if e.Name == c.Operator {
				if e.CharID == "" {
					e.CharID = c.CharID
				}
				return e
			}
		}
	}
	return core.RosterEntry{CharID: c.CharID, Name: c.Operator}
}

type loadoutRanges struct{ basic, active []Cell }

func resolvedRanges(c CandidateRow, roster *core.RosterRead) loadoutRanges {
	e := rosterForCandidate(c, roster)
	if e.CharID == "" {
		return loadoutRanges{}
	}
	table, err := LoadRangeTable()
	if err != nil {
		return loadoutRanges{}
	}
	code, _ := operatorRangeCode(e.CharID, e.Elite)
	self, _ := operatorCoversSelfCell(e.CharID)
	base := withSelfCell(table[code], self)
	r := loadoutRanges{basic: base, active: base}
	if c.Skill > 0 {
		id, _, err := selectedSkillID(e.CharID, c.Skill)
		if err != nil {
			return r
		}
		level := c.SkillLevel
		if level == 0 {
			level, _, _ = core.ResolveSkillTraining(core.DeployOrder{Operator: e.Name}, &e, id)
		}
		if sk, err := SkillMetaFor(id, level); err == nil && sk.RangeID != nil && *sk.RangeID != "" {
			if cells, ok := table[*sk.RangeID]; ok {
				r.active = cells
			}
		}
	}
	return r
}

// An enemy-priority projectile is useful even when no ally needs healing.
// A reference to damage alone may just describe mitigation or reflection.
func enemyPriorityMedic(c CandidateRow, roster *core.RosterRead) bool {
	if c.Skill <= 0 {
		return false
	}
	e := rosterForCandidate(c, roster)
	id, _, err := selectedSkillID(e.CharID, c.Skill)
	if err != nil {
		return false
	}
	lv := c.SkillLevel
	if lv == 0 {
		lv, _, err = core.ResolveSkillTraining(core.DeployOrder{Operator: c.Operator, Skill: c.Skill}, &e, id)
		if err != nil {
			return false
		}
	}
	sk, err := SkillMetaFor(id, lv)
	if err != nil {
		return false
	}
	scale, _ := toFloat(sk.Blackboard["attack@atk_scale"])
	return scale > 0 && strings.Contains(sk.Description, "优先选择敌人")
}

func solverSkillCells(c CandidateRow, roster *core.RosterRead) []Cell {
	return resolvedRanges(c, roster).active
}

func absoluteCells(rel []Cell, c CandidateRow) [][2]int {
	fp, err := Footprint(rel, c.Direction, c.Position[0], c.Position[1])
	if err != nil {
		return nil
	}
	cells := make([][2]int, len(fp))
	for i, p := range fp {
		cells[i] = p
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i][0] != cells[j][0] {
			return cells[i][0] < cells[j][0]
		}
		return cells[i][1] < cells[j][1]
	})
	return slices.Compact(cells)
}

// Keep each mode independent. Cells and Dwell always describe the same
// mode, never the union of mutually exclusive attack ranges.
func (r loadoutRanges) score(c *CandidateRow, index *ArrivalIndex, heat threatHeat, atk float64) {
	c.baseCells = absoluteCells(r.basic, *c)
	c.activeCells = c.baseCells
	if !slices.Equal(r.basic, r.active) {
		c.activeCells = absoluteCells(r.active, *c)
	}
	c.baseDwell = heat.score(index, c.baseCells)
	c.activeDwell = heat.score(index, c.activeCells)
	c.Cells, c.Dwell = c.baseCells, c.baseDwell
	if c.activeDwell > c.Dwell {
		c.Cells, c.Dwell = c.activeCells, c.activeDwell
	}
	c.Visits = index.Count(c.Cells, negInf(), posInf())
	c.Value = c.Dwell * atk
}

func pathHits(rel []Cell, pos [2]int, dir string, path [][2]int) int {
	fp, err := Footprint(rel, dir, pos[0], pos[1])
	if err != nil {
		return 0
	}
	hits := 0
	for _, pt := range path {
		for _, cell := range fp {
			if pt == [2]int(cell) {
				hits++
				break
			}
		}
	}
	return hits
}

func bestPathFacing(rel []Cell, pos [2]int, path [][2]int) (string, int) {
	dir, best := "", 0
	for _, d := range cardinalDirections {
		if hits := pathHits(rel, pos, d, path); hits > best {
			dir, best = d, hits
		}
	}
	return dir, best
}

func remnantPath(records []RemnantPosRecord) [][2]int {
	var path [][2]int
	for _, rp := range records {
		path = append(path, rp.Cell)
		path = append(path, rp.Recent...)
		path = append(path, rp.Upcoming...)
	}
	return path
}

// Samples are captured at the same instant as the projectile field check.
// A collision automatically terminates the trace.
type barragePath struct {
	launch float64
	cells  [][2]int
}

func (p *barragePath) observe(cell [2]int) {
	if n := len(p.cells); n == 0 || p.cells[n-1] != cell {
		p.cells = append(p.cells, cell)
	}
}

// --- Threat Heat ---

// threatHeat is a solver-only estimate. Keep the public arrival index in
// unweighted enemy-seconds, including its original visit ordering.
type threatHeat map[[2]int]float64

func (h threatHeat) score(idx *ArrivalIndex, cells [][2]int) float64 {
	if h == nil {
		return idx.Dwell(cells, negInf(), posInf())
	}
	var sum float64
	for _, p := range cells {
		sum += h[p]
	}
	return sum
}

func solverHeat(in *buildInputs, st *Stage, lib *EnemyLibrary, arr []EnemyArrival) threatHeat {
	if in == nil || !in.weighted {
		return nil
	}
	plans, _, _ := st.RoutePlans()
	// Bound indefinite holds by the projected end of traffic.
	end := 0.0
	for _, a := range arr {
		if friendlyNeutralSpawn(a.EnemyID) {
			continue
		}
		end = math.Max(end, a.Spawn)
		if !math.IsInf(a.ArrivesAt, 1) {
			end = math.Max(end, a.ArrivesAt)
		}
	}
	h := threatHeat{}
	for _, a := range arr {
		if friendlyNeutralSpawn(a.EnemyID) {
			continue
		}
		es, err := StatsForSpawn(lib, st, a.EnemyID, a.Level)
		if err != nil {
			continue
		}
		h.add(a, plans[a.Route], es, math.Max(1, end-a.Spawn))
	}
	return h
}

func (h threatHeat) add(a EnemyArrival, p RoutePlan, es *EnemyStats, horizon float64) {
	if friendlyNeutralSpawn(a.EnemyID) {
		return
	}
	// Compress extreme life penalties so chokepoints remain competitive.
	weight := math.Sqrt(computeEnemyThreat(es)) * (1 + math.Min(1, derefFloat(es.Defense)/1500) + math.Min(1, derefFloat(es.MagicRes)/100))
	var start [2]int
	if len(p.Points) > 0 {
		start = [2]int{int(math.RoundToEven(p.Points[0][0])), int(math.RoundToEven(p.Points[0][1]))}
	} else if len(a.Visits) > 0 {
		start = a.Visits[0].Cell
	} else {
		return
	}
	if a.Speed <= 0 && !a.Vanished {
		h[start] += horizon * weight
		return
	}
	for _, v := range a.Visits {
		h[v.Cell] += v.Dwell() * weight
	}
	// Arrival visits fold checkpoint waits into the preceding walk. A
	// leading wait has no preceding visit and needs its own contribution.
	if !p.HasLegs() && len(a.Visits) == 0 {
		h[start] += p.Wait * weight
	}
	for _, leg := range p.Legs {
		if leg.Kind != "wait" {
			break
		}
		h[start] += leg.Seconds * weight
	}
}

// Occurrence distinguishes repeated openings in the same phase of a spawn.
// A nil close means the gate remained open at the observation horizon.
type VulnerabilityWindow struct {
	EnemyID    string   `json:"enemy_id"`
	EnemyIndex int      `json:"enemy_index"`
	Phase      int      `json:"phase,omitempty"`
	Occurrence int      `json:"occurrence"`
	Cell       [2]int   `json:"cell"`
	Open       float64  `json:"open"`
	Close      *float64 `json:"close,omitempty"`
}

type bossVisit struct {
	at   float64
	cell [2]int
}

func closeWindow(e *enemy, t float64, v *Verdict) {
	if e.openWindow != 0 {
		v.VulnerabilityWindows[e.openWindow-1].Close = &t
		e.openWindow = 0
	}
}

// Sample the effective selection and damage gates immediately before skills.
func observeWindow(e *enemy, t float64, v *Verdict) {
	protected := !e.alive() || e.leaked || e.offMap || e.invincible || e.clemntCarried || t < e.invincibleUntil || e.isSleeping() || !enemySelectableByOperator(e, selAbility)
	if protected {
		closeWindow(e, t, v)
	} else if e.protected {
		e.windowPhase++
		v.VulnerabilityWindows = append(v.VulnerabilityWindows, VulnerabilityWindow{
			EnemyID: e.spec.EnemyID, EnemyIndex: e.index, Phase: e.bossPhase(), Occurrence: e.windowPhase, Cell: cellOf(e.position), Open: t,
		})
		e.openWindow = len(v.VulnerabilityWindows)
		// Retain the existing wire projection for time-only clients.
		if len(v.VulnerableAt) == 0 || v.VulnerableAt[len(v.VulnerableAt)-1] != t {
			v.VulnerableAt = append(v.VulnerableAt, t)
		}
	}
	if b := v.bossTargets[e.index]; b != nil && b.conditionalRebirth && !protected {
		cell := cellOf(e.position)
		if n := len(b.track); n == 0 || e.protected || b.track[n-1].cell != cell {
			b.track = append(b.track, bossVisit{t, cell})
		}
	}
	e.protected = protected
}

func (v *Verdict) openingTimes() []float64 {
	if len(v.VulnerabilityWindows) == 0 {
		return v.VulnerableAt
	}
	var times []float64
	for _, w := range v.VulnerabilityWindows {
		if len(times) == 0 || times[len(times)-1] != w.Open {
			times = append(times, w.Open)
		}
	}
	return times
}

func hubScore(seed scoredState, cover map[[2]int]bool, roles map[string]opRoleInfo, dying map[[2]int]bool) float64 {
	if roles == nil {
		return 0
	}
	score := 0.
	count := 0
	for _, c := range seed.state {
		if !cover[c.Position] {
			continue
		}
		r := roles[c.Operator]
		score += 1 + math.Min(3, seed.v.pressure[c.Operator])
		if dying[c.Position] {
			score += 3
		}
		if r.Block >= 2 || r.WaveClear || (!r.IsSupport && !r.IsVanguard) {
			score += 2
			count++
		}
	}
	return score + float64(count*(count-1))/2
}

// --- Roles, Skills and Loadouts ---

type opRoleInfo struct {
	interceptTraining            altSkillChoice
	CharID                       string
	Burst                        bool
	WaveClear                    bool
	Block                        int
	Profession                   string
	IsVanguard                   bool
	IsFlagBearer                 bool    // 执旗手/投锋（开技能期间阻挡数为 0，不可作为早漏阻挡拦截位）
	NoGroundBlockOnSkill         bool    // 技能/特性期间失去地面阻挡的子职业（执旗手/巡空者/傀儡师/伏击客）
	IsSupport                    bool    // 医疗 / 辅助 / 重装等保活/功能位
	IsMelee                      bool    // 地面近战位（可用于早漏阻挡前插与浅层多样性保护）
	DeployCost                   int     // 满阶段基础部署费用（来自 character_table.json）
	IsAutoSkillEnabler           bool    // 拥有令队友技能变为自动开启的赋能技能（如冻河 S2）
	ProjectileIntercept          bool    // 拥有减速/清除敌方弹道技能（如逻各斯 S3）
	ProjectileInterceptSkill     int     // 弹道拦截技能槽位（1-based）
	ProjectileInterceptChargeSec float64 // 该技能落地至就绪的基础自然回转秒数（spCost - initSp）
}

// isUnstableGroundBlockerSubProf 判断子职业是否因起飞/替身/0阻挡特性而不适合充当稳定地面阻挡位。
func isUnstableGroundBlockerSubProf(sub string) bool {
	switch strings.ToLower(strings.TrimSpace(sub)) {
	case "librator", "bearer", "skywalker", "dollkeeper", "stalker":
		return true
	default:
		return false
	}
}

type solverCharMeta struct {
	Profession      string `json:"profession"`
	SubProfessionID string `json:"subProfessionId"`
	Position        string `json:"position"`
	Rarity          any    `json:"rarity"`
	Skills          []struct {
		SkillID string `json:"skillId"`
	} `json:"skills"`
}

func rosterEconomics(e core.RosterEntry) (cost, block int) {
	stats, err := OperatorStatsFor(rosterCalcConfig(e), "round")
	if err != nil {
		return 0, 0
	}
	cost, _ = costFromStats(stats)
	b, _ := totalOrDef(stats.Total, "blockCnt", 0)
	return cost, int(b)
}

func isSixStarRarity(v any) bool {
	switch r := v.(type) {
	case string:
		return strings.EqualFold(strings.TrimSpace(r), "TIER_6")
	case float64:
		return int(r) == 5 || int(r) == 6
	case int:
		return r == 5 || r == 6
	}
	return false
}

func loadSolverCharMeta(table map[string]json.RawMessage, charID string) (solverCharMeta, bool) {
	raw, ok := table[charID]
	if !ok || len(raw) == 0 {
		return solverCharMeta{}, false
	}
	var m solverCharMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return solverCharMeta{}, false
	}
	return m, true
}

// buildOpRoleIndex 从 character_table 读取候选干员的职业角色、地面/高台、部署费用与赋能特征，
// 用于先锋/早漏前置与多样性 Beam。
func buildOpRoleIndex(cands []CandidateRow) map[string]opRoleInfo {
	return resolvedRoles(cands, nil, SolveQuery{})
}

func resolvedRoles(cands []CandidateRow, roster *core.RosterRead, q SolveQuery) map[string]opRoleInfo {
	entries := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			entries[e.Name] = e
		}
	}

	out := make(map[string]opRoleInfo, len(cands))
	chars, err := loadCharTable()
	if err != nil {
		return out
	}
	skillTable, _ := LoadSkillTable()
	for _, c := range cands {
		if _, exists := out[c.Operator]; exists {
			continue
		}
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok {
			continue
		}
		prof := meta.Profession
		entry, ok := entries[c.Operator]
		if !ok {
			entry = core.RosterEntry{Name: c.Operator, CharID: c.CharID, Level: 1, Elite: max(0, c.Skill-1)}
		}
		entry.CharID = c.CharID
		cost, block := rosterEconomics(entry)
		pi, piCharge := findProjectileInterceptSkill(skillTable, meta, entry, q)
		piSlot := pi.Skill
		out[c.Operator] = opRoleInfo{
			CharID:                       c.CharID,
			Profession:                   prof,
			Block:                        block,
			IsVanguard:                   prof == "PIONEER",
			IsFlagBearer:                 strings.EqualFold(meta.SubProfessionID, "bearer"),
			NoGroundBlockOnSkill:         block <= 0 || isUnstableGroundBlockerSubProf(meta.SubProfessionID),
			IsSupport:                    prof == "MEDIC" || prof == "SUPPORT" || prof == "TANK",
			IsMelee:                      strings.EqualFold(meta.Position, "MELEE"),
			DeployCost:                   cost,
			IsAutoSkillEnabler:           findAutoSkillEnablerSlot(skillTable, meta, entry.Elite) > 0,
			interceptTraining:            pi,
			ProjectileIntercept:          piSlot > 0,
			ProjectileInterceptSkill:     piSlot,
			ProjectileInterceptChargeSec: piCharge,
		}
	}
	return out
}

var s1ValuableDescRe = regexp.MustCompile(`(?:回复|获得|恢复).*费用|部署费用|持续时间无限|恢复.*生命|治疗|护盾|停顿|束缚|眩晕|冻结|寒冷|阻挡|法术抗性|抵抗`)

type skillTableBrief struct {
	Levels []struct {
		SkillType   any     `json:"skillType"`
		RangeID     string  `json:"rangeId"`
		Duration    float64 `json:"duration"`
		Description string  `json:"description"`
		SpData      struct {
			InitSp int `json:"initSp"`
			SpCost int `json:"spCost"`
		} `json:"spData"`
		Blackboard []struct {
			Key   string  `json:"key"`
			Value float64 `json:"value"`
		} `json:"blackboard"`
	} `json:"levels"`
}

// findProjectileInterceptSkill 从 skill_table 识别具备敌方弹道减速/清除能力的技能槽位与自然充能秒数。
func findProjectileInterceptSkill(skillTable map[string]json.RawMessage, meta solverCharMeta, e core.RosterEntry, q SolveQuery) (altSkillChoice, float64) {
	for i, sk := range meta.Skills {
		slot := i + 1
		if !q.slotAllowed(e, slot) {
			continue
		}
		level, mastery, err := resolveSlotTraining(e, slot, q.Skills)
		var brief skillTableBrief
		if err != nil || json.Unmarshal(skillTable[sk.SkillID], &brief) != nil || level < 1 || level > len(brief.Levels) {
			continue
		}
		lv := brief.Levels[level-1]
		desc := descriptionMarkup.ReplaceAllString(lv.Description, "")
		if (strings.Contains(desc, "敌方子弹") || strings.Contains(desc, "投射物")) && (strings.Contains(desc, "飞行速度") || strings.Contains(desc, "清除")) {
			return altSkillChoice{Skill: slot, SkillLevel: level, Mastery: mastery}, float64(max(0, lv.SpData.SpCost-lv.SpData.InitSp))
		}
	}
	return altSkillChoice{}, 0
}

func (r opRoleInfo) equipInterceptor(d *core.DeployOrder) {
	d.Skill = r.ProjectileInterceptSkill
	d.AutoSkill = false
	d.Mastery, d.MasterySet = r.interceptTraining.Mastery, true
	d.SkillLevel = nil
	if lv := r.interceptTraining.SkillLevel; lv > 0 {
		d.SkillLevel = &lv
	}
}

func isGlobalAutoSkillGrantor(skillTable map[string]json.RawMessage, skillID string) bool {
	if skillID == "" || len(skillTable) == 0 {
		return false
	}
	raw, ok := skillTable[skillID]
	if !ok || len(raw) == 0 {
		return false
	}
	var brief skillTableBrief
	if err := json.Unmarshal(raw, &brief); err != nil || len(brief.Levels) == 0 {
		return false
	}
	desc := mechanismText(brief.Levels[len(brief.Levels)-1].Description)
	return strings.Contains(desc, "技能变为自动开启") || strings.Contains(desc, "自动开启技能")
}

// findAutoSkillEnablerSlot 检查某干员是否拥有令队友技能自动开启的技能槽（例如冻河 S2 返回 2）。
func findAutoSkillEnablerSlot(skillTable map[string]json.RawMessage, meta solverCharMeta, elite int) int {
	maxSlot := len(meta.Skills)
	if elite < 2 && maxSlot > 2 {
		maxSlot = 2
	}
	if elite < 1 && maxSlot > 1 {
		maxSlot = 1
	}
	for s := 1; s <= maxSlot; s++ {
		if isGlobalAutoSkillGrantor(skillTable, meta.Skills[s-1].SkillID) {
			return s
		}
	}
	return 0
}

// skillOffenseScore 根据 skill_table 满级黑板、持续模式与范围估算技能的输出倾向分，
// 用于在「冻河 S2 令全员技能自动开启」等协同场景下，优先挑选最高输出技能槽。
func skillOffenseScore(skillTable map[string]json.RawMessage, skillID string) float64 {
	if skillID == "" || len(skillTable) == 0 {
		return 0
	}
	raw, ok := skillTable[skillID]
	if !ok || len(raw) == 0 {
		return 0
	}
	var brief skillTableBrief
	if err := json.Unmarshal(raw, &brief); err != nil || len(brief.Levels) == 0 {
		return 0
	}
	lv := brief.Levels[len(brief.Levels)-1]
	desc := mechanismText(lv.Description)
	atkAdd := 1.0
	atkScale := 1.0
	aspdMul := 1.0
	targetMul := 1.0
	hitMul := 1.0
	hasRangeBoost := strings.TrimSpace(lv.RangeID) != ""
	hasMultiTrigger := false
	for _, kv := range lv.Blackboard {
		k := strings.ToLower(kv.Key)
		if i := strings.LastIndex(k, "@"); i >= 0 {
			k = k[i+1:]
		}
		v := kv.Value
		switch {
		case k == "atk":
			if v > 0 && v < 10 {
				atkAdd += v
			}
		case k == "atk_scale" || strings.Contains(k, "atk_scale"):
			if v > atkScale && v < 12 {
				atkScale = v
			}
		case k == "attack_speed":
			if v > 0 {
				aspdMul += v / 100.0
			}
		case k == "base_attack_time":
			if v < 0 {
				aspdMul *= 1.0 + math.Min(-v, 1.5)*0.4
			}
		case k == "max_target" || strings.Contains(k, "max_target"):
			if v > 1 {
				cand := 1.0 + math.Min(v-1.0, 6.0)*0.35
				if cand > targetMul {
					targetMul = cand
				}
			}
		case k == "times" || strings.Contains(k, "max_hit_num") || strings.Contains(k, "trigger_time"):
			if v > 1 {
				hasMultiTrigger = true
				cand := 1.0 + math.Min(v-1.0, 5.0)*0.25
				if cand > hitMul {
					hitMul = cand
				}
			}
		case k == "range_radius" && v > 0:
			hasRangeBoost = true
		}
	}
	atkMul := math.Max(atkAdd, atkScale)
	// 若同时具备攻击力提升与倍率（如圣聆初雪 S3），给予协同加权
	if atkAdd > 1.05 && atkScale > 1.05 {
		atkMul = atkAdd * (1.0 + (atkScale-1.0)*0.35)
	}
	score := atkMul * aspdMul * targetMul * hitMul
	if hasRangeBoost {
		score *= 1.25
	}
	isInfinite := strings.Contains(desc, "持续时间无限")
	switch {
	case isInfinite:
		score *= 1.20
	case lv.Duration > 0:
		score *= 1.15
	case lv.Duration <= 0 && !hasMultiTrigger:
		// 方舟中单次瞬发/强力击技能（如初雪 S1、阿斯卡纶 S1）duration 也为 -1，不应误判为永续技
		score *= 0.55
	}
	if strings.HasPrefix(skillID, "skcom_") {
		// 通用低星技能（如迅捷打击/强力击）在六星干员上不应盖过专属 S2/S3
		score *= 0.35
	}
	return score
}

// hasDistinctSkillProfile 判断六星干员的某个技能槽是否具有独立的功能画像（永续/自动/扩范围/强功能词），
// 用于防止一图流单边高专三率（如圣聆初雪 S2 95%）把另一真双核技能（S3）误删。
func hasDistinctSkillProfile(skillTable map[string]json.RawMessage, skillID string) bool {
	if skillID == "" || len(skillTable) == 0 {
		return false
	}
	raw, ok := skillTable[skillID]
	if !ok || len(raw) == 0 {
		return false
	}
	var brief skillTableBrief
	if err := json.Unmarshal(raw, &brief); err != nil || len(brief.Levels) == 0 {
		return false
	}
	lv := brief.Levels[0]
	if lv.Duration < 0 || strings.TrimSpace(lv.RangeID) != "" {
		return true
	}
	switch v := lv.SkillType.(type) {
	case float64:
		if int(v) == 2 {
			return true
		}
	case string:
		if strings.EqualFold(v, "AUTO") {
			return true
		}
	}
	return s1ValuableDescRe.MatchString(mechanismText(lv.Description))
}

// shouldIncludeS1ByDescription 仅依据 skill_table.json 的触发类型与文字描述判断 S1 是否值得纳入候选，
// 零硬编码干员名单，天然覆盖所有已实现与未来新增干员。
func shouldIncludeS1ByDescription(skillTable map[string]json.RawMessage, skillID string) bool {
	if skillID == "" || len(skillTable) == 0 {
		return false
	}
	raw, ok := skillTable[skillID]
	if !ok || len(raw) == 0 {
		return false
	}
	var brief skillTableBrief
	if err := json.Unmarshal(raw, &brief); err != nil || len(brief.Levels) == 0 {
		return false
	}
	lv := brief.Levels[0]
	// 自动触发（skillType == 2 或 "AUTO"）天然适合摆完挂机（如塞雷娅 S1、纯烬艾雅法拉 S1、歌蕾蒂娅 S1 等）
	switch v := lv.SkillType.(type) {
	case float64:
		if int(v) == 2 {
			return true
		}
	case string:
		if strings.EqualFold(v, "AUTO") {
			return true
		}
	}
	desc := mechanismText(lv.Description)
	return s1ValuableDescRe.MatchString(desc)
}

// yituliuSkillPrior 保存单个干员在一图流全服统计中的各技能专三率（0..1）。
type yituliuSkillPrior struct {
	Own   int
	Rates [4]float64 // 索引 1..3 对应 S1..S3 专三率
}

var (
	yituliuOnce  sync.Once
	yituliuCache map[string]yituliuSkillPrior
)

// loadYituliuSkillPriors 从 data/yituliu_operator_stats.json（离线缓存）加载一图流全服专三率。
// 文件不存在时静默返回 nil，由调用方自动回退至 skill_table 文字描述规则。
func loadYituliuSkillPriors() map[string]yituliuSkillPrior {
	yituliuOnce.Do(func() {
		p := filepath.Join(data.DataDBDir(), "yituliu_operator_stats.json")
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) == 0 {
			return
		}
		var env struct {
			Data []struct {
				CharID string         `json:"charId"`
				Own    int            `json:"own"`
				Skill1 map[string]int `json:"skill1"`
				Skill2 map[string]int `json:"skill2"`
				Skill3 map[string]int `json:"skill3"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &env); err != nil || len(env.Data) == 0 {
			return
		}
		m := make(map[string]yituliuSkillPrior, len(env.Data))
		for _, row := range env.Data {
			if row.CharID == "" || row.Own < 200 {
				continue
			}
			den := float64(row.Own)
			m[row.CharID] = yituliuSkillPrior{
				Own: row.Own,
				Rates: [4]float64{
					0,
					float64(row.Skill1["3"]) / den,
					float64(row.Skill2["3"]) / den,
					float64(row.Skill3["3"]) / den,
				},
			}
		}
		yituliuCache = m
	})
	return yituliuCache
}

// selectPreferredSkillSlots 仅面向六星干员，融合一图流全服专三率与技能功能画像返回候选技能槽（按优先级降序）：
// - 四星/五星及以下不走此函数，直接保持默认技能；
// - 一图流专三率决定主推序并纳入高专三率技能；
// - 同时对六星 S2/S3 检查独立功能画像（永续/自动/扩范围/关键功能词），避免单边高专三率误杀双核（如圣聆初雪 S2+S3）。
func selectPreferredSkillSlots(
	priors map[string]yituliuSkillPrior,
	skillTable map[string]json.RawMessage,
	charID string,
	meta solverCharMeta,
	elite int,
	offensePriority bool,
) []int {
	if !isSixStarRarity(meta.Rarity) {
		return nil
	}
	maxSlot := len(meta.Skills)
	if maxSlot == 0 {
		return nil
	}
	if elite < 2 && maxSlot > 2 {
		maxSlot = 2
	}
	if elite < 1 && maxSlot > 1 {
		maxSlot = 1
	}

	// 若该干员本身是「全员自动开技能」赋能者（如冻河 S2），优先把赋能技能放首位
	if enablerSlot := findAutoSkillEnablerSlot(skillTable, meta, elite); enablerSlot > 0 {
		out := []int{enablerSlot}
		for s := 1; s <= maxSlot; s++ {
			if s != enablerSlot && hasDistinctSkillProfile(skillTable, meta.Skills[s-1].SkillID) {
				out = append(out, s)
			}
		}
		return out
	}

	out := []int{}
	seen := map[int]bool{}
	addSlot := func(s int) {
		if s < 1 || s > maxSlot || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}

	if offensePriority {
		// 例外：队伍候选池包含冻河 S2（令全员技能变为自动开启）时，以输出能力为第一优先序
		type slotScore struct {
			slot  int
			score float64
		}
		prior, hasPrior := priors[charID]
		hasPrior = hasPrior && prior.Own >= 200
		bestPriorSlot, bestPriorRate := 0, 0.0
		if hasPrior {
			for s := 1; s <= maxSlot; s++ {
				if prior.Rates[s] > bestPriorRate {
					bestPriorRate, bestPriorSlot = prior.Rates[s], s
				}
			}
		}
		scored := make([]slotScore, 0, maxSlot)
		for s := 1; s <= maxSlot; s++ {
			sid := meta.Skills[s-1].SkillID
			// 六星干员在输出优先模式下，跳过通用低星 S1（skcom_*）及低专三率非主推 S1，避免强力击类 S1 挤占 S2/S3
			if s == 1 && maxSlot >= 2 {
				if strings.HasPrefix(sid, "skcom_") {
					continue
				}
				if hasPrior && prior.Rates[1] < 0.25 && bestPriorSlot != 1 {
					continue
				}
			}
			sc := skillOffenseScore(skillTable, sid)
			if s == 3 {
				sc *= 1.08
			} else if s == 2 {
				sc *= 1.04
			}
			if hasPrior {
				sc *= 1.0 + prior.Rates[s]*0.60
			}
			scored = append(scored, slotScore{slot: s, score: sc})
		}
		if len(scored) == 0 {
			for s := 1; s <= maxSlot; s++ {
				scored = append(scored, slotScore{slot: s, score: skillOffenseScore(skillTable, meta.Skills[s-1].SkillID)})
			}
		}
		sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
		addSlot(scored[0].slot)
		// 仍保留一图流第一主推技作为备选，确保兼顾高泛用挂机/功能技
		if hasPrior && bestPriorSlot > 0 && bestPriorRate >= 0.15 {
			addSlot(bestPriorSlot)
		}
		if len(scored) > 1 && scored[1].score >= scored[0].score*0.60 {
			addSlot(scored[1].slot)
		}
		return out
	}

	if prior, ok := priors[charID]; ok && prior.Own >= 200 {
		type slotRate struct {
			slot int
			rate float64
		}
		ranked := make([]slotRate, 0, maxSlot)
		for s := 1; s <= maxSlot; s++ {
			ranked = append(ranked, slotRate{slot: s, rate: prior.Rates[s]})
		}
		sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].rate > ranked[j].rate })
		topRate := ranked[0].rate
		if topRate >= 0.05 {
			addSlot(ranked[0].slot)
			for _, sr := range ranked[1:] {
				if sr.rate >= 0.15 || (sr.rate >= 0.08 && sr.rate >= topRate*0.30) {
					addSlot(sr.slot)
				}
			}
		}
	}

	// 结合技能本身的功能画像补全（不完全依赖一图流，防止双核/三核中较低专三率技能被漏掉）
	if maxSlot >= 1 && shouldIncludeS1ByDescription(skillTable, meta.Skills[0].SkillID) {
		addSlot(1)
	}
	for _, s := range []int{2, 3} {
		if s <= maxSlot && !seen[s] {
			if len(out) == 0 || hasDistinctSkillProfile(skillTable, meta.Skills[s-1].SkillID) {
				addSlot(s)
			}
		}
	}
	return out
}

// poolHasAutoSkillEnabler 判断当前候选池中是否包含能让队友技能自动开启的干员（如冻河 S2）。
func poolHasAutoSkillEnabler(
	base []CandidateRow,
	chars map[string]json.RawMessage,
	skillTable map[string]json.RawMessage,
	byName map[string]core.RosterEntry,
) bool {
	seen := map[string]bool{}
	for _, c := range base {
		if seen[c.CharID] {
			continue
		}
		seen[c.CharID] = true
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok {
			continue
		}
		entry := byName[c.Operator]
		if findAutoSkillEnablerSlot(skillTable, meta, entry.Elite) > 0 {
			return true
		}
	}
	return false
}

// expandMultiSkillCandidates 仅对六星干员（未在 q.Skills 显式锁定技能）调整主技能并补充备选技能；
// 四星/五星及以下直接保留默认技能；当候选池含冻河 S2（全员自动开技能）时，其余六星以输出优先排序。
func expandMultiSkillCandidates(base []CandidateRow, q SolveQuery, roster *core.RosterRead) []CandidateRow {
	if len(base) == 0 {
		return base
	}
	chars, err := loadCharTable()
	if err != nil {
		return base
	}
	priors := loadYituliuSkillPriors()
	if q.directDefense {
		priors = nil
	}
	skillTable, _ := LoadSkillTable()
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	offensePriority := poolHasAutoSkillEnabler(base, chars, skillTable, byName)

	var out []CandidateRow
	for _, c := range base {
		e := byName[c.Operator]
		e.Name, e.CharID = c.Operator, c.CharID
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok || len(meta.Skills) == 0 {
			out = append(out, c)
			continue
		}
		preferred := selectPreferredSkillSlots(priors, skillTable, c.CharID, meta, e.Elite, offensePriority)
		if c.Skill > 0 && !slices.Contains(preferred, c.Skill) {
			preferred = append(preferred, c.Skill)
		}
		for slot := 1; slot <= min(len(meta.Skills), e.Elite+1); slot++ {
			if !slices.Contains(preferred, slot) {
				preferred = append(preferred, slot)
			}
		}
		for _, slot := range preferred {
			if !q.slotAllowed(e, slot) {
				continue
			}
			level, m, err := resolveSlotTraining(e, slot, q.Skills)
			if err != nil {
				continue
			}
			cp := c
			cp.Skill, cp.SkillLevel, cp.Mastery = slot, level, m
			out = append(out, cp)
		}
	}
	return out
}

// Generate one trained template per eligible loadout before considering positions.
func searchLoadouts(q SolveQuery, roster *core.RosterRead) map[string][]CandidateRow {
	out := map[string][]CandidateRow{}
	if roster == nil {
		return out
	}
	var base []CandidateRow
	for _, name := range q.Operators {
		e := rosterForCandidate(CandidateRow{Operator: name}, roster)
		if e.CharID == "" {
			e.CharID, _ = byNameCharID(name)
		}
		if e.CharID == "" {
			continue
		}
		slot, _, _, _ := resolveDeploymentSkill(core.DeployOrder{Operator: name}, *roster, e.CharID, nil)
		base = append(base, CandidateRow{Operator: name, CharID: e.CharID, Skill: slot})
	}
	for _, c := range expandMultiSkillCandidates(base, q, roster) {
		out[c.Operator] = append(out[c.Operator], c)
	}
	return out
}

func rescoreCandidatesWithSkillRange(
	st *Stage,
	inputs *buildInputs,
	speedScale float64,
	cands []CandidateRow,
	roles map[string]opRoleInfo,
) []CandidateRow {
	if st == nil || len(cands) == 0 {
		return cands
	}
	var (
		lib *EnemyLibrary
		err error
	)
	if inputs != nil {
		lib, err = inputs.enemies()
	} else {
		lib, err = LoadEnemyLibrary()
	}
	if err != nil {
		return cands
	}
	arrivals, _, aerr := EnemyArrivals(st, lib, speedScale, nil)
	if aerr != nil {
		return cands
	}
	index := NewArrivalIndex(arrivals)
	heat := solverHeat(inputs, st, lib, arrivals)
	var roster *core.RosterRead
	if inputs != nil {
		roster = inputs.roster
	}
	// 收集全部可部署格，供医疗/辅助计算队友覆盖加权
	deployableSet := map[[2]int]bool{}
	for _, p := range st.Map.MeleeSpots() {
		deployableSet[p] = true
	}
	for _, p := range st.Map.RangedSpots() {
		deployableSet[p] = true
	}

	out := make([]CandidateRow, len(cands))
	copy(out, cands)
	type key struct {
		name        string
		slot, level int
	}
	ranges := map[key]loadoutRanges{}
	for i := range out {
		c := &out[i]
		if c.GlobalSkill > 0 && c.Skill == c.GlobalSkill {
			continue
		}
		k := key{c.Operator, c.Skill, c.SkillLevel}
		r, ok := ranges[k]
		if !ok {
			r = resolvedRanges(*c, roster)
			ranges[k] = r
		}
		if len(r.basic)+len(r.active) == 0 {
			continue
		}
		atk := 1.0
		if c.Dwell > 0 && c.Value > 0 {
			atk = c.Value / c.Dwell
		} else if e := rosterForCandidate(*c, roster); e.Level > 0 {
			if panel, err := OperatorStatsFor(rosterCalcConfig(e), "round"); err == nil {
				atk, _ = atkOf(panel)
			}
		}
		r.score(c, index, heat, atk)
		// 医疗/辅助：计算范围内可照看的队友部署格数量，避免因自身输出低被排到末尾
		allyBonus := 1.0
		if role := roles[c.Operator]; role.IsSupport {
			allyCount := 0
			for _, cell := range c.Cells {
				if deployableSet[cell] && cell != c.Position {
					allyCount++
				}
			}
			if allyCount > 0 {
				allyBonus = 1.0 + float64(allyCount)*0.08
			}
		}

		c.Value *= allyBonus
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Value > out[j].Value })
	return out
}

type altSkillChoice struct {
	Skill      int
	Mastery    int
	SkillLevel int
}

// buildAltSkillsByOp 为故障驱动换技能收集每个干员（仅六星）除当前槽之外的高价值备选技能列表。
func buildAltSkillsByOp(cands []CandidateRow, q SolveQuery, roster *core.RosterRead) map[string][]altSkillChoice {
	out := map[string][]altSkillChoice{}
	if q.loadouts == nil {
		q.loadouts = searchLoadouts(q, roster)
	}
	for name, rows := range q.loadouts {
		if len(rows) < 2 {
			continue
		}
		for _, c := range rows {
			out[name] = append(out[name], altSkillChoice{Skill: c.Skill, Mastery: c.Mastery, SkillLevel: c.SkillLevel})
		}
	}
	return out
}

func (q SolveQuery) slotAllowed(entry core.RosterEntry, slot int) bool {
	if slot < 1 || slot > entry.Elite+1 {
		return false
	}
	if lock, ok := q.Skills[entry.Name]; ok && lock[0] != slot {
		return false
	}
	if slots, ok := q.supported[entry.Name]; ok && !slices.Contains(slots, slot) {
		return false
	}
	return true
}

func resolveSlotTraining(e core.RosterEntry, slot int, locks map[string][2]int) (int, int, error) {
	id, _, err := selectedSkillID(e.CharID, slot)
	if err != nil {
		return 0, 0, err
	}
	d := core.DeployOrder{Operator: e.Name, Skill: slot}
	if lock, ok := locks[e.Name]; ok {
		d.Mastery, d.MasterySet = lock[1], true
	}
	return core.ResolveSkillTraining(d, &e, id)
}

func skillTrainingForSlot(meta solverCharMeta, slot int, entry *core.RosterEntry) (int, int) {
	level, mastery := 7, 0
	if entry != nil {
		if entry.SkillLevel != nil && *entry.SkillLevel >= 1 && *entry.SkillLevel <= 7 {
			level = *entry.SkillLevel
		}
		if slot >= 1 && slot <= len(meta.Skills) {
			sid := meta.Skills[slot-1].SkillID
			if sid != "" && len(entry.Mastery) > 0 {
				if m, ok := entry.Mastery[sid]; ok && m > 0 {
					mastery = m
					level = 7 + m
				}
			}
		}
	}
	return level, mastery
}

// buildExtraFallbackPool 从全量候选表中抽取 per_op 之外的高价值补充候选（含不同朝向），
// 供故障驱动扩展在漏怪时定向引入。
func buildExtraFallbackPool(all []CandidateRow, base []CandidateRow, extraPerOp int) []CandidateRow {
	if len(all) <= len(base) || extraPerOp <= 0 {
		return nil
	}
	inBase := make(map[string]bool, len(base))
	for _, c := range base {
		inBase[candKey(c)] = true
	}
	added := map[string]int{}
	out := make([]CandidateRow, 0, extraPerOp*8)
	for _, c := range all {
		if inBase[candKey(c)] {
			continue
		}
		if added[c.Operator] >= extraPerOp {
			continue
		}
		added[c.Operator]++
		out = append(out, c)
	}
	return out
}

func candKey(c CandidateRow) string {
	return fmt.Sprintf("%s@%d,%d:%s:s%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
}

// Identity includes every ordered deployment and facing.
func stateOrderAwareDedupeKey(state []CandidateRow) string { return exactOrderSig(state) }

// --- Stage Devices and Respawn Times ---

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

func loadOpRespawnTimes(cands []CandidateRow, roster *core.RosterRead) map[string]float64 {
	out := make(map[string]float64)
	entries := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			entries[e.CharID] = e
		}
	}
	chars, _ := loadCharTable()
	for _, c := range cands {
		if _, ok := out[c.Operator]; ok {
			continue
		}
		var meta matcherCharMeta
		if json.Unmarshal(chars[c.CharID], &meta) != nil {
			continue
		}
		out[c.Operator] = rosterRedeploy(entries[c.CharID], meta)
	}
	return out
}

// --- Healing Coverage ---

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

// --- Leak Routes and Enemy Threat ---

// leakEnemyRoute 记录单次出怪的真实路径格、到达时间与客观威胁度，供漏怪反查与高威胁拦截使用。
type leakEnemyRoute struct {
	goal, approach [2]int
	enemyName      string
	enemyID        string
	route          int
	isFlying       bool
	spawnTime      float64
	arriveTime     float64
	threat         float64
	cellDwell      map[[2]int]float64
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
		if n := len(arr.Visits); n >= 2 {
			rec.goal, rec.approach = arr.Visits[n-1].Cell, arr.Visits[n-2].Cell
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

	topology := newStageTopology(st)
	meleeSpots := topology.meleeSpots
	rangedSpots := topology.rangedSpots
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
			medic := meta.Profession == "MEDIC"
			if medic && !enemyPriorityMedic(loadout, roster) {
				continue
			}
			ranges := resolvedRanges(loadout, roster)
			air := airEligibility(entry, loadout.Skill)
			if medic {
				// Normal attacks heal allies. Only count the offensive skill's range.
				ranges.basic = nil
			}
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
					idx.entries = append(idx.entries, opLeakCoverEntry{cand: c, coverSet: cover, isMelee: melee, isMedic: medic, isVanguard: isVan, deployCost: deployCost, air: air})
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
