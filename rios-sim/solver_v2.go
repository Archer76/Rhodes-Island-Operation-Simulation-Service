package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"rios-sim/core"
	"rios-sim/data"
)

// solver_v2.go：求解器 v2 一期增强（故障驱动扩展 + 先锋前置 + 多技能候选 + 多样性 Beam + 3★ 反向删人精简）。

type opRoleInfo struct {
	Profession string
	IsVanguard bool
	IsSupport  bool // 医疗 / 辅助 / 重装等保活/功能位
}

type solverCharMeta struct {
	Profession string `json:"profession"`
	Rarity     any    `json:"rarity"`
	Skills     []struct {
		SkillID string `json:"skillId"`
	} `json:"skills"`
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

// buildOpRoleIndex 从 character_table 读取候选干员的职业角色，用于先锋前置与多样性 Beam。
func buildOpRoleIndex(cands []CandidateRow) map[string]opRoleInfo {
	out := make(map[string]opRoleInfo, len(cands))
	chars, err := loadCharTable()
	if err != nil {
		return out
	}
	for _, c := range cands {
		if _, exists := out[c.Operator]; exists {
			continue
		}
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok {
			continue
		}
		prof := meta.Profession
		out[c.Operator] = opRoleInfo{
			Profession: prof,
			IsVanguard: prof == "PIONEER",
			IsSupport:  prof == "MEDIC" || prof == "SUPPORT" || prof == "TANK",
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
		Blackboard  []struct {
			Key   string  `json:"key"`
			Value float64 `json:"value"`
		} `json:"blackboard"`
	} `json:"levels"`
}

// isGlobalAutoSkillGrantor 检测某个技能是否能令其他干员的技能变为自动开启（如冻河 S2 `skchr_tocka_2`）。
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

// skillOffenseScore 根据 skill_table 满级黑板与范围估算技能的输出倾向分，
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
	atkMul := 1.0
	aspdMul := 1.0
	targetMul := 1.0
	hitMul := 1.0
	for _, kv := range lv.Blackboard {
		k := strings.ToLower(kv.Key)
		if i := strings.LastIndex(k, "@"); i >= 0 {
			k = k[i+1:]
		}
		v := kv.Value
		switch k {
		case "atk":
			if v > 0 && v < 10 {
				atkMul += v
			}
		case "atk_scale":
			if v > atkMul {
				atkMul = v
			}
		case "attack_speed":
			if v > 0 {
				aspdMul += v / 100.0
			}
		case "base_attack_time":
			if v < 0 && v > -0.9 {
				aspdMul *= 1.0 / (1.0 + v)
			}
		case "max_target":
			if v > 1 {
				targetMul = 1.0 + (v-1.0)*0.35
			}
		case "times":
			if v > 1 {
				hitMul = v
			}
		}
	}
	score := atkMul * aspdMul * targetMul * hitMul
	if strings.TrimSpace(lv.RangeID) != "" {
		score *= 1.25
	}
	if lv.Duration < 0 {
		score *= 1.15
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
		scored := make([]slotScore, 0, maxSlot)
		for s := 1; s <= maxSlot; s++ {
			sc := skillOffenseScore(skillTable, meta.Skills[s-1].SkillID)
			// 同等输出分时，高技能槽（S3 > S2 > S1）与一图流专三率作温和打破平局
			if prior, ok := priors[charID]; ok && prior.Own >= 200 {
				sc *= 1.0 + prior.Rates[s]*0.25
			}
			scored = append(scored, slotScore{slot: s, score: sc})
		}
		sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
		addSlot(scored[0].slot)
		// 仍保留一图流第一主推技作为备选，确保兼顾高泛用挂机/功能技
		if prior, ok := priors[charID]; ok && prior.Own >= 200 {
			bestSlot, bestRate := 0, 0.0
			for s := 1; s <= maxSlot; s++ {
				if prior.Rates[s] > bestRate {
					bestRate, bestSlot = prior.Rates[s], s
				}
			}
			if bestSlot > 0 && bestRate >= 0.15 {
				addSlot(bestSlot)
			}
		}
		if len(scored) > 1 && scored[1].score >= scored[0].score*0.65 {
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
	skillTable, _ := LoadSkillTable()
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	offensePriority := poolHasAutoSkillEnabler(base, chars, skillTable, byName)

	perOpCount := map[string]int{}
	out := make([]CandidateRow, 0, len(base)*2)
	extra := make([]CandidateRow, 0, len(base)/2)
	for _, c := range base {
		if q.Skills != nil {
			if _, locked := q.Skills[c.Operator]; locked {
				out = append(out, c)
				continue
			}
		}
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok || len(meta.Skills) == 0 || !isSixStarRarity(meta.Rarity) {
			out = append(out, c)
			continue
		}
		var entryPtr *core.RosterEntry
		var elite int
		if e, hasEntry := byName[c.Operator]; hasEntry {
			eCopy := e
			entryPtr = &eCopy
			elite = e.Elite
		}
		slots := selectPreferredSkillSlots(priors, skillTable, c.CharID, meta, elite, offensePriority)
		if len(slots) == 0 {
			out = append(out, c)
			continue
		}
		primary := c
		primary.Skill = slots[0]
		primary.SkillLevel, primary.Mastery = skillTrainingForSlot(meta, slots[0], entryPtr)
		out = append(out, primary)

		if perOpCount[c.Operator] < 2 && len(slots) > 1 {
			perOpCount[c.Operator]++
			for _, slot := range slots[1:] {
				cp := c
				cp.Skill = slot
				cp.SkillLevel, cp.Mastery = skillTrainingForSlot(meta, slot, entryPtr)
				extra = append(extra, cp)
			}
		}
	}
	return append(out, extra...)
}

// rescoreCandidatesWithSkillRange 用「平 A 范围 ∪ 技能真实范围」重算候选价值，
// 并为医疗/辅助补充可覆盖队友部署格的加权，解决大范围技能干员（银灰/初雪/维什戴尔/凯尔希）
// 仅按平 A dwell 排序时最优站位落榜的问题。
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
	rangeTbl, rerr := LoadRangeTable()
	chars, cerr := loadCharTable()
	skillTable, serr := LoadSkillTable()
	if rerr != nil || cerr != nil || serr != nil {
		return cands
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
	for i := range out {
		c := &out[i]
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok || c.Skill < 1 || c.Skill > len(meta.Skills) {
			continue
		}
		sid := meta.Skills[c.Skill-1].SkillID
		rawSkill, ok := skillTable[sid]
		if !ok || len(rawSkill) == 0 {
			continue
		}
		var brief skillTableBrief
		if err := json.Unmarshal(rawSkill, &brief); err != nil || len(brief.Levels) == 0 {
			continue
		}
		skillRangeID := strings.TrimSpace(brief.Levels[0].RangeID)
		effDwell := c.Dwell
		unionCells := c.Cells
		if skillRangeID != "" {
			if rawRange, ok := rangeTbl[skillRangeID]; ok {
				if fp, ferr := Footprint(rawRange, c.Direction, c.Position[0], c.Position[1]); ferr == nil && len(fp) > 0 {
					seen := make(map[[2]int]bool, len(c.Cells)+len(fp))
					merged := make([][2]int, 0, len(c.Cells)+len(fp))
					for _, cell := range c.Cells {
						if !seen[cell] {
							seen[cell] = true
							merged = append(merged, cell)
						}
					}
					for _, cell := range fp {
						p := [2]int{cell[0], cell[1]}
						if !seen[p] {
							seen[p] = true
							merged = append(merged, p)
						}
					}
					unionCells = merged
					skillDwell := index.Dwell(merged, negInf(), posInf())
					if skillDwell > effDwell {
						effDwell = c.Dwell*0.4 + skillDwell*0.6
					}
				}
			}
		}

		// 医疗/辅助：计算范围内可照看的队友部署格数量，避免因自身输出低被排到末尾
		allyBonus := 1.0
		if role := roles[c.Operator]; role.IsSupport {
			allyCount := 0
			for _, cell := range unionCells {
				if deployableSet[cell] && cell != c.Position {
					allyCount++
				}
			}
			if allyCount > 0 {
				allyBonus = 1.0 + float64(allyCount)*0.08
			}
		}

		if c.Dwell > 0 {
			atk := c.Value / c.Dwell
			c.Dwell = effDwell
			c.Value = effDwell * atk * allyBonus
		}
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
	chars, err := loadCharTable()
	if err != nil {
		return out
	}
	priors := loadYituliuSkillPriors()
	skillTable, _ := LoadSkillTable()
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	offensePriority := poolHasAutoSkillEnabler(cands, chars, skillTable, byName)
	seenOp := map[string]bool{}
	for _, c := range cands {
		if seenOp[c.Operator] {
			continue
		}
		seenOp[c.Operator] = true
		if q.Skills != nil {
			if _, locked := q.Skills[c.Operator]; locked {
				continue
			}
		}
		meta, ok := loadSolverCharMeta(chars, c.CharID)
		if !ok || !isSixStarRarity(meta.Rarity) {
			continue
		}
		var entryPtr *core.RosterEntry
		var elite int
		if e, hasEntry := byName[c.Operator]; hasEntry {
			eCopy := e
			entryPtr = &eCopy
			elite = e.Elite
		}
		slots := selectPreferredSkillSlots(priors, skillTable, c.CharID, meta, elite, offensePriority)
		if len(slots) <= 1 {
			continue
		}
		list := make([]altSkillChoice, 0, len(slots))
		for _, s := range slots {
			lvl, m := skillTrainingForSlot(meta, s, entryPtr)
			list = append(list, altSkillChoice{Skill: s, Mastery: m, SkillLevel: lvl})
		}
		out[c.Operator] = list
	}
	return out
}

// skillTrainingForSlot 与 core.ResolveSkillTraining 同口径地按目标技能槽计算 (skill_level, mastery)，
// 避免切换技能槽时残留原技能槽的 SkillLevel 导致「请求技能等级与名册实际等级冲突」。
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

// stateOrderAwareDedupeKey 改进的去重键：保留「首位干员（决定开局费用轴）+ 其余干员(格,技能)集合」，
// 避免把「先先锋后核心」与「先核心后先锋」误判为重复状态。
func stateOrderAwareDedupeKey(state []CandidateRow) string {
	if len(state) == 0 {
		return ""
	}
	head := fmt.Sprintf("HEAD:%s@%d,%d:s%d|", state[0].Operator, state[0].Position[0], state[0].Position[1], state[0].Skill)
	rest := make([]string, 0, len(state)-1)
	for _, c := range state[1:] {
		rest = append(rest, fmt.Sprintf("%s@%d,%d:s%d", c.Operator, c.Position[0], c.Position[1], c.Skill))
	}
	sort.Strings(rest)
	return head + strings.Join(rest, ";")
}

// expandDepthStatesV2 构造本层候选状态：
// 1. 常规尾部追加（base 候选）；
// 2. 故障驱动扩展：当 seed 存在漏怪时，补充全量池中排在 per_op 之后的额外格位/朝向，
//    并对已在场的六星干员生成「原地切换备选技能」动作（线性成本 +k，避免 3^N 爆炸）；
// 3. 先锋前置插入：当 seed 非空且尚未包含先锋时，尝试把先锋插入队首以提前整队费用落地轴。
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

		// 1. 常规尾部追加
		for _, cand := range baseCands {
			if usedOp[cand.Operator] || usedPos[cand.Position] {
				continue
			}
			next := make([]CandidateRow, 0, len(seed)+1)
			next = append(next, seed...)
			next = append(next, cand)
			addState(next)

			// 3. 先锋前置插入：让低费回费先锋提前整队费用曲线
			if !hasVanguard && roles[cand.Operator].IsVanguard {
				prep := make([]CandidateRow, 0, len(seed)+1)
				prep = append(prep, cand)
				prep = append(prep, seed...)
				addState(prep)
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

// ablateThreeStarPlan 在找到 3★ 完整解后执行反向删人精简：
// 逐一尝试剔除非必要干员，若仍能 3★ 通关则采纳更少人的高效阵容。
func ablateThreeStarPlan(
	ctx context.Context,
	best scoredState,
	minOps int,
	eval func(context.Context, []CandidateRow) (*core.PlayPlan, *Verdict, string, error),
) (scoredState, int) {
	if starsOf(best.v) != 3 || len(best.state) <= minOps {
		return best, 0
	}
	extraEvals := 0
	current := best
	for len(current.state) > minOps {
		improved := false
		// 从后往前尝试删人（后补的干员更容易是冗余位）
		for i := len(current.state) - 1; i >= 0; i-- {
			if ctx != nil && ctx.Err() != nil {
				return current, extraEvals
			}
			reduced := make([]CandidateRow, 0, len(current.state)-1)
			reduced = append(reduced, current.state[:i]...)
			reduced = append(reduced, current.state[i+1:]...)
			p, v, _, err := eval(ctx, reduced)
			extraEvals++
			if err == nil && v != nil && starsOf(v) == 3 {
				current = scoredState{key: rankOf(v), state: reduced, plan: p, v: v}
				improved = true
				break
			}
		}
		if !improved {
			break
		}
	}
	return current, extraEvals
}
