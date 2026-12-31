package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"rios-sim/mechanisms"
)

// --- Operator ASPD ---

// operator_aspd.go：**攻速加成**（天赋常驻 ＋ 模组特性改写）。
//
// 对应 Python `ak_tactic/operator/attack_speed.py`（`talent_attack_speed` :67-92、
// `module_attack_speed` :95-135）。它折进 `verify.py:326` 的那一行：
//
//	attack_speed = float(t.get("attackSpeed", 100)) + aspd.flat
//
// ## 两侧的形状不一样，别混
//
//   * **天赋**：无条件常驻，按精英/等级/潜能选档（每组天赋最多命中一条）。
//   * **模组**：改写的是**特性**，**可能带条件**——赤刃明霄陈的 `uniequip_002_chen3`
//     三级一致地把特性改成「未阻挡敌人时攻击速度 +8」，这一项**不能并进常驻值**，
//     必须交给战斗单位逐帧按「当前有没有挡住敌人」来判。
//     当常驻会白送；当不存在则少算 8 点攻速（实测差 6% 的出手频率）。
//
// ⚠ `attack_speed_add` 是**另一个量**：同一块黑板里它表示「满足某个条件时再给多少」。
// 全库只有阿斯卡纶「噬光残影」一处用它，正文写明条件是「自身周围四格有高台时」。
// **日后若有第二个人用这个键，必须先看他的正文再决定**，不能默认也是高台。

// phaseIndex 是 `PHASE_0/1/2` → 精英阶段（`talent.py:53`）。
var phaseIndex = map[string]int{"PHASE_0": 0, "PHASE_1": 1, "PHASE_2": 2}

// conditionMarkers 是「条件性加成」的判据词（`attack_speed.py:34`）。
// 带这些字的特性**不能算进常驻值**。
var conditionMarkers = []string{"未阻挡", "未被阻挡", "不阻挡"}

func phaseOf(raw any) int {
	s, ok := raw.(string)
	if !ok {
		return 0
	}
	if v, ok := phaseIndex[strings.ToUpper(s)]; ok {
		return v
	}
	return 0
}

// resolvedTalent 是「这个练度下真正生效的一条天赋」。
type resolvedTalent struct {
	Name           string
	GroupIndex     int
	CandidateIndex int
	RawDescription string
	RawBlackboard  []json.RawMessage
	RawSource      json.RawMessage
	TokenKey       string
	RangeID        string
	Blackboard     map[string]any
	//: **渲染后**的天赋正文（`talent.py:164-178` 的 `render_description`，
	//: 与 `OperatorStats` 那份 `TextDerived` 同源）。
	//:
	//: 为什么天赋要带正文：`apply_text_rules` 有一支**只能靠正文判**——
	//: 「护盾破裂」（`skill.py:2082-2092`）。黑板里没有「这是护盾」这个意思，
	//: 只有 `interval`／`max_times`／`times`／`hp_ratio`／`sp` 五个裸键，
	//: 所以 `_shield_of` 读的是 `tal.effects.shield_*` 而不是黑板。
	//: 不带正文就只能靠「键凑得像」去猜——那正是本仓定过的静默。
	Description string
}

// resolveTalents 复刻 `resolve_talents`（`talent.py:182-204`）。
//
// 每个天赋组**最多一条**：按 `(阶段, 潜能门槛)` 取最大的那条。
func resolveTalents(talents []json.RawMessage, elite, level, potential int) []resolvedTalent {
	have := potential - 1
	if have < 0 {
		have = 0
	}
	type pick struct {
		Phase, NeedPot int
		Talent         resolvedTalent
	}
	best := map[int]pick{}
	for gi, gRaw := range talents {
		var group struct {
			Candidates []struct {
				Name            string `json:"name"`
				UnlockCondition struct {
					Phase any  `json:"phase"`
					Level *int `json:"level"`
				} `json:"unlockCondition"`
				RequiredPotentialRank *int              `json:"requiredPotentialRank"`
				Blackboard            []json.RawMessage `json:"blackboard"`
				//: 天赋正文的**原文**（`{key}` 占位符还没填）；渲染见下。
				Description *string `json:"description"`
				TokenKey    string  `json:"tokenKey"`
				RangeID     string  `json:"rangeId"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(gRaw, &group); err != nil {
			continue
		}
		var source struct {
			Candidates []json.RawMessage `json:"candidates"`
		}
		_ = json.Unmarshal(gRaw, &source)
		for ci, cand := range group.Candidates {
			phase := phaseOf(cand.UnlockCondition.Phase)
			needLv := 1
			if cand.UnlockCondition.Level != nil {
				needLv = *cand.UnlockCondition.Level
			}
			needPot := 0
			if cand.RequiredPotentialRank != nil {
				needPot = *cand.RequiredPotentialRank
			}
			if phase > elite || needLv > level || needPot > have {
				continue
			}
			key := [2]int{phase, needPot}
			cur, ok := best[gi]
			if ok && (cur.Phase > key[0] || (cur.Phase == key[0] && cur.NeedPot >= key[1])) {
				continue
			}
			bb := blackboardOf(cand.Blackboard)
			desc := ""
			if cand.Description != nil {
				desc = *cand.Description
			}
			best[gi] = pick{Phase: phase, NeedPot: needPot, Talent: resolvedTalent{
				Name:       cand.Name,
				GroupIndex: gi, CandidateIndex: ci,
				RawDescription: desc,
				RawBlackboard:  cloneRawBlackboard(cand.Blackboard),
				RawSource:      append(json.RawMessage(nil), source.Candidates[ci]...),
				TokenKey:       cand.TokenKey, RangeID: cand.RangeID,
				Blackboard: bb,
				//: 与 `_build`（`talent.py:163-164`）同一句：
				//: `render_description(cand.get("description") or "", bb)`。
				//: 缺正文就是空串（`or ""`）——渲染一个空串仍是空串。
				Description: RenderDescription(desc, bb),
			}}
		}
	}
	out := make([]resolvedTalent, 0, len(best))
	for gi := 0; gi < len(talents); gi++ {
		if p, ok := best[gi]; ok {
			out = append(out, p.Talent)
		}
	}
	return out
}

// blackboardOf 把 `[{key, value, valueStr}]` 摊成一张表。
//
// ⚠ 与 `talent.py:133` 同口径：**`valueStr` 非空时存的是 `$键名`**，
// 这里只需要数值键（`attack_speed` / `attack_speed_add`），但仍按同一条走——
// 字符串键不并进数值表，免得下游把字符串当数用。
func blackboardOf(raws []json.RawMessage) map[string]any {
	out := map[string]any{}
	for _, r := range raws {
		var b struct {
			Key      string   `json:"key"`
			Value    *float64 `json:"value"`
			ValueStr *string  `json:"valueStr"`
		}
		if err := json.Unmarshal(r, &b); err != nil || b.Key == "" {
			continue
		}
		if b.ValueStr != nil && strings.TrimSpace(*b.ValueStr) != "" {
			out["$"+b.Key] = strings.TrimSpace(*b.ValueStr)
			continue
		}
		if b.Value != nil {
			out[b.Key] = *b.Value
		}
	}
	return out
}

// AttackSpeedBonus 是一名干员在某档配置下的攻速加成。
type AttackSpeedBonus struct {
	Flat           float64  `json:"aspd_flat"`
	WhenFree       float64  `json:"aspd_when_free"`
	WhenHighGround float64  `json:"aspd_high_ground"`
	Sources        []string `json:"aspd_sources"`
}

// attackSpeedBonus 复刻 `attack_speed_bonus`（`attack_speed.py:138-158`）。
func attackSpeedBonus(talents []json.RawMessage, elite, level, potential int,
	moduleParts []json.RawMessage) AttackSpeedBonus {
	out := AttackSpeedBonus{Sources: []string{}}
	for _, t := range resolveTalents(talents, elite, level, potential) {
		if v, ok := toFloat(t.Blackboard["attack_speed"]); ok && v != 0 {
			// 负值且正文指向「敌人」（如国度「实质坍缩」、酒神「堕梦」）属于敌方攻速减益，不是自身常驻攻速。
			if v < 0 && strings.Contains(t.Description, "敌人") {
				continue
			}
			out.Flat += v
			out.Sources = append(out.Sources, fmt.Sprintf("天赋「%s」+%g", t.Name, v))
		}
		if add, ok := toFloat(t.Blackboard["attack_speed_add"]); ok && add != 0 {
			out.WhenHighGround += add
			out.Sources = append(out.Sources,
				fmt.Sprintf("天赋「%s」（周围四格有高台时）+%g", t.Name, add))
		}
	}
	flat, free := moduleAttackSpeed(moduleParts, elite, level, potential)
	out.Flat += flat
	out.WhenFree += free
	return out
}

// moduleAttackSpeed 复刻 `module_attack_speed`（`attack_speed.py:95-135`）。
//
// 每个 candidate 自带 `unlockCondition`（阶段/等级）与 `requiredPotentialRank`，
// **未解锁的不计**——模组的特性改写同样不是一装上就有。
func moduleAttackSpeed(parts []json.RawMessage, elite, level, potential int) (float64, float64) {
	flat, free := 0.0, 0.0
	havePot := potential - 1
	if havePot < 0 {
		havePot = 0
	}
	for _, pRaw := range parts {
		var part struct {
			Bundle struct {
				Candidates []struct {
					UnlockCondition struct {
						Phase any  `json:"phase"`
						Level *int `json:"level"`
					} `json:"unlockCondition"`
					RequiredPotentialRank *int              `json:"requiredPotentialRank"`
					Blackboard            []json.RawMessage `json:"blackboard"`
					AdditionalDescription *string           `json:"additionalDescription"`
					OverrideDescription   *string           `json:"overrideDescripton"`
					Description           *string           `json:"description"`
				} `json:"candidates"`
			} `json:"overrideTraitDataBundle"`
		}
		if err := json.Unmarshal(pRaw, &part); err != nil {
			continue
		}
		for _, cand := range part.Bundle.Candidates {
			if phaseOf(cand.UnlockCondition.Phase) > elite {
				continue
			}
			if cand.UnlockCondition.Level != nil && *cand.UnlockCondition.Level > level {
				continue
			}
			if cand.RequiredPotentialRank != nil && *cand.RequiredPotentialRank > havePot {
				continue
			}
			value := 0.0
			for _, bRaw := range cand.Blackboard {
				var b struct {
					Key   string   `json:"key"`
					Value *float64 `json:"value"`
				}
				if err := json.Unmarshal(bRaw, &b); err != nil {
					continue
				}
				if b.Key == "attack_speed" && b.Value != nil && *b.Value != 0 {
					value += *b.Value
				}
			}
			if value == 0 {
				continue
			}
			//: 正文在三个字段里都可能（`attack_speed.py:123-128`）。
			text := ""
			for _, s := range []*string{cand.AdditionalDescription,
				cand.OverrideDescription, cand.Description} {
				if s != nil {
					text += *s + " "
				}
			}
			if hasAnyMarker(text) {
				free += value
			} else {
				flat += value
			}
		}
	}
	return flat, free
}

func hasAnyMarker(text string) bool {
	for _, m := range conditionMarkers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// moduleParts 复刻 `module_parts`（`stats.py:519-533`）：
// 该模组**这一等级**的 `parts`——特性/天赋改写那一半，**与属性黑板分开**。
func moduleParts(moduleID string, level int) ([]json.RawMessage, error) {
	if moduleID == "" || level == 0 {
		return nil, nil
	}
	if battleEquipCache == nil {
		if _, err := moduleLevels(moduleID); err != nil {
			return nil, err
		}
	}
	raw, ok := battleEquipCache[moduleID]
	if !ok {
		return nil, nil
	}
	var entry struct {
		Phases []struct {
			EquipLevel *int              `json:"equipLevel"`
			Parts      []json.RawMessage `json:"parts"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, err
	}
	for _, ph := range entry.Phases {
		lv := 0
		if ph.EquipLevel != nil {
			lv = *ph.EquipLevel
		}
		if lv == level {
			return ph.Parts, nil
		}
	}
	return nil, nil
}

// --- Conditional ASPD ---

// AttackTimingSpec preserves the unrounded, unclamped calculation inputs.
// Do not reconstruct these from an already folded interval snapshot.
type AttackTimingSpec struct {
	BaseAttackTime float64 `json:"base_attack_time"`
	ASPD           float64 `json:"aspd"`
}

func validAttackTiming(t *AttackTimingSpec) bool {
	return t != nil && t.BaseAttackTime > 0 && !math.IsNaN(t.BaseAttackTime) && !math.IsInf(t.BaseAttackTime, 0) && !math.IsNaN(t.ASPD) && !math.IsInf(t.ASPD, 0)
}
func timingInterval(t *AttackTimingSpec, bonus float64) float64 {
	return math.Max(opsMinInterval, t.BaseAttackTime*100/clampASPD(t.ASPD+bonus))
}
func (o *operator) freeAttackSpeed() float64 {
	for _, e := range o.blocking {
		if e != nil && e.hp > 0 && !e.leaked && !e.offMap && e.blockedBy == o {
			return 0
		}
	}
	return o.spec.AttackSpeedWhenFree
}

type moduleSpeedCandidate struct {
	AdditionalDescription *string `json:"additionalDescription"`
	OverrideDescription   *string `json:"overrideDescripton"`
	Description           *string `json:"description"`
	PrefabKey             *string `json:"prefabKey"`
	RangeID               *string `json:"rangeId"`
	UnlockCondition       struct {
		Phase any `json:"phase"`
		Level int `json:"level"`
	} `json:"unlockCondition"`
	RequiredPotentialRank int               `json:"requiredPotentialRank"`
	Blackboard            []json.RawMessage `json:"blackboard"`
}

func (c moduleSpeedCandidate) text() string {
	text := ""
	for _, s := range []*string{c.AdditionalDescription, c.OverrideDescription, c.Description} {
		if s != nil {
			text += *s
		}
	}
	return text
}
func exactFreeModuleCandidate(charID, moduleID string, moduleLevel, partIndex, candidateIndex int, rawPart json.RawMessage, c moduleSpeedCandidate) bool {
	owners := map[string]struct {
		CharID string
		Level  int
	}{
		"uniequip_002_surtr": {"char_350_surtr", 60}, "uniequip_002_siege2": {"char_1019_siege2", 60}, "uniequip_002_amiya2": {"char_1001_amiya2", 50}, "uniequip_002_frncat": {"char_185_frncat", 40}, "uniequip_002_chen3": {"char_1050_chen3", 60},
	}
	owner, ok := owners[moduleID]
	if !ok || owner.CharID != charID || moduleLevel < 1 || moduleLevel > 3 || partIndex != 0 || candidateIndex != 0 {
		return false
	}
	if c.UnlockCondition.Phase != "PHASE_2" || c.UnlockCondition.Level != owner.Level || c.RequiredPotentialRank != 0 || c.AdditionalDescription == nil || mechanismText(*c.AdditionalDescription) != "未阻挡敌人时攻击速度+{attack_speed}" || c.OverrideDescription != nil || c.Description != nil || c.PrefabKey != nil || c.RangeID != nil || len(c.Blackboard) != 1 {
		return false
	}
	var part struct {
		Target    string `json:"target"`
		IsToken   bool   `json:"isToken"`
		ResKey    string `json:"resKey"`
		ValidGame any    `json:"validInGameTag"`
		ValidMap  any    `json:"validInMapTag"`
	}
	if json.Unmarshal(rawPart, &part) != nil || part.Target != "TRAIT" || part.IsToken || part.ValidGame != nil || part.ValidMap != nil || part.ResKey != fmt.Sprintf("%s_equip_1_%d_p1", strings.TrimPrefix(moduleID, "uniequip_002_"), moduleLevel) {
		return false
	}
	var b struct {
		Key      string   `json:"key"`
		Value    *float64 `json:"value"`
		ValueStr *string  `json:"valueStr"`
	}
	return json.Unmarshal(c.Blackboard[0], &b) == nil && b.Key == "attack_speed" && b.Value != nil && *b.Value == 8 && b.ValueStr == nil
}

// Scan selected module parts with source identity intact. Exact traits return a
// runtime bonus. Unclaimed conditional/hidden attack-speed sources stay gaps.
func conditionalModuleSpeed(st *OperatorStats) (float64, []mechanisms.Gap, error) {
	parts, err := moduleParts(st.Module, st.ModuleLevel)
	if err != nil {
		return 0, nil, err
	}
	var bonus float64
	var gaps []mechanisms.Gap
	for pi, raw := range parts {
		var part struct {
			Trait struct {
				Candidates []json.RawMessage `json:"candidates"`
			} `json:"overrideTraitDataBundle"`
			Talent struct {
				Candidates []json.RawMessage `json:"candidates"`
			} `json:"addOrOverrideTalentDataBundle"`
		}
		if err := json.Unmarshal(raw, &part); err != nil {
			return 0, nil, err
		}
		for _, bundle := range []struct {
			Name       string
			Candidates []json.RawMessage
		}{{"trait", part.Trait.Candidates}, {"talent", part.Talent.Candidates}} {
			for ci, craw := range bundle.Candidates {
				var c moduleSpeedCandidate
				if err := json.Unmarshal(craw, &c); err != nil {
					return 0, nil, err
				}
				if phaseOf(c.UnlockCondition.Phase) > st.Elite || c.UnlockCondition.Level > st.Level || c.RequiredPotentialRank > st.Potential-1 {
					continue
				}
				speed := false
				for _, braw := range c.Blackboard {
					var b struct {
						Key string `json:"key"`
					}
					if err := json.Unmarshal(braw, &b); err != nil {
						return 0, nil, err
					}
					if strings.Contains(b.Key, "attack_speed") {
						speed = true
					}
				}
				if !speed {
					continue
				}
				if bundle.Name == "trait" && exactFreeModuleCandidate(st.CharID, st.Module, st.ModuleLevel, pi, ci, raw, c) {
					bonus += 8
					continue
				}
				if bundle.Name == "trait" && exactHPModuleCandidate(st.CharID, st.Module, st.ModuleLevel, pi, ci, raw, c) {
					continue
				}
				// Missing a condition regex is not proof of an unconditional source.
				gaps = append(gaps, mechanisms.Gap{ID: "module.conditional_attack_speed", Status: "unimplemented", Source: "module", CharID: st.CharID, Operator: st.Name, SourceID: st.Module, Key: "attack_speed", Description: c.text(), RawBlackboard: cloneRawBlackboard(c.Blackboard), RawSource: append(json.RawMessage(nil), raw...), RawSlot: append(json.RawMessage(nil), craw...), Slot: pi, Level: st.ModuleLevel, Instance: ci, Reason: "模组攻速来源或条件尚无精确战斗消费者"})
			}
		}
	}
	return bonus, gaps, nil
}

// --- HP-Scaled ASPD ---

// HPAttackSpeedSpec is owner-local and uses the current maxHP, not the deploy
// snapshot. The comparison is explicitly strict (above, not at least).
type HPAttackSpeedSpec struct {
	AboveRatio float64 `json:"above_ratio"`
	Bonus      float64 `json:"bonus"`
}

func validHPAttackSpeed(h *HPAttackSpeedSpec) bool {
	return h != nil && h.AboveRatio > 0 && h.AboveRatio < 1 && !math.IsNaN(h.AboveRatio) && h.Bonus > 0 && !math.IsNaN(h.Bonus) && !math.IsInf(h.Bonus, 0)
}
func (o *operator) hpAttackSpeed() float64 {
	h := o.spec.HPAttackSpeed
	if h != nil && o.alive() && o.hp > o.maxHP()*h.AboveRatio {
		return h.Bonus
	}
	return 0
}
func exactHPModuleCandidate(charID, moduleID string, ml, pi, ci int, raw json.RawMessage, c moduleSpeedCandidate) bool {
	owners := map[string]string{"uniequip_002_demetr": "char_4037_demetr", "uniequip_003_chyue": "char_2024_chyue"}
	if owners[moduleID] != charID || owners[moduleID] == "" || ml < 1 || ml > 3 || pi != 0 || ci != 0 {
		return false
	}
	if c.UnlockCondition.Phase != "PHASE_2" || c.UnlockCondition.Level != 60 || c.RequiredPotentialRank != 0 || c.AdditionalDescription != nil || c.OverrideDescription == nil || mechanismText(*c.OverrideDescription) != "能够阻挡一个敌人，生命值高于50%时攻击速度+{attack_speed}" || c.Description != nil || c.PrefabKey != nil || c.RangeID != nil || len(c.Blackboard) != 2 {
		return false
	}
	var p struct {
		Target  string `json:"target"`
		IsToken bool   `json:"isToken"`
		ResKey  string `json:"resKey"`
		Game    any    `json:"validInGameTag"`
		Map     any    `json:"validInMapTag"`
	}
	suffix := "demetr_equip_1"
	if moduleID == "uniequip_003_chyue" {
		suffix = "chyue_equip_2"
	}
	if json.Unmarshal(raw, &p) != nil || p.Target != "TRAIT" || p.IsToken || p.Game != nil || p.Map != nil || p.ResKey != fmt.Sprintf("%s_%d_p1", suffix, ml) {
		return false
	}
	expected := map[string]float64{"attack_speed": 10, "hp_ratio": .5}
	for _, braw := range c.Blackboard {
		var b struct {
			Key   string   `json:"key"`
			Value *float64 `json:"value"`
			Text  *string  `json:"valueStr"`
		}
		if json.Unmarshal(braw, &b) != nil || b.Value == nil || b.Text != nil {
			return false
		}
		want, ok := expected[b.Key]
		if !ok || *b.Value != want {
			return false
		}
		delete(expected, b.Key)
	}
	return len(expected) == 0
}

// Find just the exact fixed HP module rule. The general module scan owns all
// unclaimed gaps and shares this predicate, including candidate unlock gates.
func hpModuleSpeed(st *OperatorStats) (*HPAttackSpeedSpec, error) {
	parts, err := moduleParts(st.Module, st.ModuleLevel)
	if err != nil {
		return nil, err
	}
	var result *HPAttackSpeedSpec
	for pi, raw := range parts {
		var p struct {
			Bundle struct {
				Candidates []moduleSpeedCandidate `json:"candidates"`
			} `json:"overrideTraitDataBundle"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		for ci, c := range p.Bundle.Candidates {
			if phaseOf(c.UnlockCondition.Phase) > st.Elite || c.UnlockCondition.Level > st.Level || c.RequiredPotentialRank > st.Potential-1 {
				continue
			}
			if exactHPModuleCandidate(st.CharID, st.Module, st.ModuleLevel, pi, ci, raw, c) {
				if result != nil {
					return nil, fmt.Errorf("重复生命阈值攻速来源")
				}
				result = &HPAttackSpeedSpec{AboveRatio: .5, Bonus: 10}
			}
		}
	}
	return result, nil
}
func hpTimingGaps(op OperatorSpec) []mechanisms.Gap {
	if op.HPAttackSpeed == nil {
		return nil
	}
	reason := ""
	if !validHPAttackSpeed(op.HPAttackSpeed) {
		reason = "生命阈值攻速规则无效"
	} else if !validAttackTiming(op.AttackTiming) || (op.Active != nil && !validAttackTiming(op.Active.AttackTiming)) {
		reason = "生命阈值攻速缺少有效原始计算上下文"
	}
	finiteCap := func(v float64) bool { return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) }
	if !finiteCap(op.MaxHP) || (op.Active != nil && op.Active.MaxHP != nil && !finiteCap(*op.Active.MaxHP)) {
		reason = "生命阈值攻速缺少有效生命上限"
	}
	if reason == "" {
		return nil
	}
	return []mechanisms.Gap{{ID: "runtime.hp_attack_speed", Status: "unimplemented", Source: "operator_spec", Operator: op.Name, CharID: op.CharID, Key: "hp_attack_speed", Reason: reason}}
}
