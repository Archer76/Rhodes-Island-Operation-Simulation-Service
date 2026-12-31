package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"rios-sim/mechanisms"
)

// --- Wang Spec ---

// WangSourceSpec is evidence, not a battle consumer. Raw ranges and user rulings
// deliberately occupy different fields. Producing this object never claims gaps.

const wangCharID = "char_2027_wang"
const wangTokenID = "token_10064_wang_stone1"
const wangModuleID = "uniequip_002_wang"

type WangSourceLevel struct {
	ID    string          `json:"id"`
	Level int             `json:"level"`
	Raw   json.RawMessage `json:"raw"`
}
type WangTalentSource struct {
	Group     int             `json:"group"`
	Candidate int             `json:"candidate"`
	Raw       json.RawMessage `json:"raw"`
}
type WangSourceSpec struct {
	ConsumerImplemented   bool               `json:"consumer_implemented"`
	Elite                 int                `json:"elite"`
	Level                 int                `json:"level"`
	Potential             int                `json:"potential"`
	Slot                  int                `json:"slot"`
	SkillLevel            int                `json:"skill_level"`
	Talents               []WangTalentSource `json:"talents"`
	OperatorSkill         WangSourceLevel    `json:"operator_skill"`
	TokenSkill            WangSourceLevel    `json:"token_skill"`
	RawSlot               json.RawMessage    `json:"raw_slot"`
	Module                *WangSourceLevel   `json:"module,omitempty"`
	ModuleCandidates      []json.RawMessage  `json:"module_candidates,omitempty"`
	SkillRangeAbsCells    [][2]int           `json:"skill_range_abs_cells,omitempty"`
	MapKnown              bool               `json:"map_known,omitempty"`
	DeployableMeleeCells  [][2]int           `json:"deployable_melee_cells,omitempty"`
	DeployableRangedCells [][2]int           `json:"deployable_ranged_cells,omitempty"`
	NonDeployGroundCells  [][2]int           `json:"non_deploy_ground_cells,omitempty"`
	// Includes all talent candidates, all skill levels, token phases/skills and
	// module phases, so locked evidence remains distinguishable from selected data.
	Evidence    map[string]json.RawMessage `json:"evidence"`
	UserRulings map[string]string          `json:"user_rulings"`
	Unresolved  []string                   `json:"unresolved"`
}

func wangRawRecords(table string, ids ...string) (map[string]json.RawMessage, error) {
	return cachedExcelRawRecords("wang source", table, ids...)
}

func wangSourceLevel(id string, level int, raw json.RawMessage, field string) (WangSourceLevel, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return WangSourceLevel{}, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(fields[field], &rows); err != nil {
		return WangSourceLevel{}, err
	}
	if level < 1 || level > len(rows) {
		return WangSourceLevel{}, fmt.Errorf("wang source: %s %s level %d unavailable", id, field, level)
	}
	return WangSourceLevel{ID: id, Level: level, Raw: append(json.RawMessage(nil), rows[level-1]...)}, nil
}

func buildWangSourceSpec(st *OperatorStats, slot, skillLevel int) (*WangSourceSpec, error) {
	if st.CharID != wangCharID {
		return nil, nil
	}
	if slot == 0 {
		slot = 1
	}
	if slot < 1 || slot > 3 || st.Elite < 0 || st.Elite > 2 || st.Level < 1 || st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("wang source: invalid training or slot")
	}
	if slot > st.Elite+1 {
		return nil, fmt.Errorf("wang source: slot %d locked at E%d", slot, st.Elite)
	}
	chars, err := wangRawRecords("character_table", wangCharID, wangTokenID)
	if err != nil {
		return nil, err
	}
	ids := []string{"skchr_wang_1", "skchr_wang_2", "skchr_wang_3", "sktok_wang_1", "sktok_wang_2", "sktok_wang_3"}
	skills, err := wangRawRecords("skill_table", ids...)
	if err != nil {
		return nil, err
	}
	modules, err := wangRawRecords("battle_equip_table", wangModuleID)
	if err != nil {
		return nil, err
	}
	var char struct {
		Talents []json.RawMessage `json:"talents"`
		Skills  []json.RawMessage `json:"skills"`
	}
	if err := json.Unmarshal(chars[wangCharID], &char); err != nil {
		return nil, err
	}
	if len(char.Skills) != 3 {
		return nil, fmt.Errorf("wang source: expected three raw skill slots")
	}
	ranges, err := wangRawRecords("range_table", "0-1", "3-1", "3-3", "4-12", "x-6")
	if err != nil {
		return nil, err
	}
	out := &WangSourceSpec{ConsumerImplemented: true, Elite: st.Elite, Level: st.Level, Potential: st.Potential, Slot: slot, SkillLevel: skillLevel, RawSlot: char.Skills[slot-1], Evidence: map[string]json.RawMessage{},
		UserRulings: map[string]string{
			"activation":         "orthogonal adjacency only; diagonal and empty gaps do not activate",
			"line_talent":        "longest remaining continuous straight line including self, capped at three; crossed lines never union",
			"s1_tick_assumption": "Doctor authorized provisional instant first tick, then once per second; first tick awaits measurement",
			"s2_cross_center":    "one damage application per enemy, center not doubled",
			"s3_end":             "inventory zero or ammo zero or manual stop ends; remaining ammo returns to inventory capped at maximum",
			"s3_ammo":            "manual stones consume inventory only; all successful extra stones during S3 consume ammo (four extras: one talent plus three skill); failed placement consumes none",
			"trigger_count":      "one stone each time",
			"s1_trigger":         "enemy steps on stone cell",
			"s2_trigger":         "enemy steps on stone cell",
			"s2_damage":          "seven-cell straight line or thirteen-cell cross",
			"s3_trigger":         "enemy enters stone trigger range",
			"s3_damage":          "thirteen-cell diamond",
		}, Unresolved: []string{"s1 damage geometry pending verification", "event timing not established by raw source"}}
	for _, records := range []map[string]json.RawMessage{chars, skills, modules, ranges} {
		for id, raw := range records {
			out.Evidence[id] = raw
		}
	}
	for _, t := range resolveTalents(char.Talents, st.Elite, st.Level, st.Potential) {
		out.Talents = append(out.Talents, WangTalentSource{Group: t.GroupIndex, Candidate: t.CandidateIndex, Raw: t.RawSource})
	}
	out.OperatorSkill, err = wangSourceLevel(ids[slot-1], skillLevel, skills[ids[slot-1]], "levels")
	if err != nil {
		return nil, err
	}
	out.TokenSkill, err = wangSourceLevel(ids[slot+2], skillLevel, skills[ids[slot+2]], "levels")
	if err != nil {
		return nil, err
	}
	if st.Module != "" && st.ModuleLevel > 0 {
		if st.Module != wangModuleID || st.ModuleLevel > 3 || st.Elite != 2 || st.Level < 60 {
			return nil, fmt.Errorf("wang source: module %s level %d locked or unsupported", st.Module, st.ModuleLevel)
		}
		selected, err := wangSourceLevel(wangModuleID, st.ModuleLevel, modules[wangModuleID], "phases")
		if err != nil {
			return nil, err
		}
		out.Module = &selected
		var phase struct {
			Parts []json.RawMessage `json:"parts"`
		}
		if err := json.Unmarshal(selected.Raw, &phase); err != nil {
			return nil, err
		}
		for _, raw := range phase.Parts {
			var part struct {
				Talent struct {
					Candidates []json.RawMessage `json:"candidates"`
				} `json:"addOrOverrideTalentDataBundle"`
			}
			if err := json.Unmarshal(raw, &part); err != nil {
				return nil, err
			}
			var best json.RawMessage
			rank := -1
			for _, cand := range part.Talent.Candidates {
				var c moduleSpeedCandidate
				if err := json.Unmarshal(cand, &c); err != nil {
					return nil, err
				}
				if phaseOf(c.UnlockCondition.Phase) <= st.Elite && c.UnlockCondition.Level <= st.Level && c.RequiredPotentialRank <= st.Potential-1 && c.RequiredPotentialRank > rank {
					best = cand
					rank = c.RequiredPotentialRank
				}
			}
			if best != nil {
				out.ModuleCandidates = append(out.ModuleCandidates, best)
			}
		}
	}
	return out, nil
}

// The baseline scanner only knew module ASPD and selected character families.
// Preserve every Wang non-panel source as a gap, including token attribute rows.
func wangModuleMechanismGaps(st *OperatorStats) ([]mechanisms.Gap, error) {
	if st.CharID != wangCharID || st.Module == "" || st.ModuleLevel <= 0 {
		return nil, nil
	}
	spec, err := buildWangSourceSpec(st, 1, SkillLevelDefault)
	if err != nil {
		return nil, err
	}
	var phase struct {
		Parts  []json.RawMessage            `json:"parts"`
		Tokens map[string][]json.RawMessage `json:"tokenAttributeBlackboard"`
	}
	if err := json.Unmarshal(spec.Module.Raw, &phase); err != nil {
		return nil, err
	}
	var gaps []mechanisms.Gap
	for _, token := range []string{wangTokenID} {
		for i, raw := range phase.Tokens[token] {
			var b struct {
				Key   string `json:"key"`
				Value any    `json:"value"`
			}
			if err := json.Unmarshal(raw, &b); err != nil {
				return nil, err
			}
			gaps = append(gaps, mechanisms.Gap{ID: "module.token_attribute." + b.Key, Status: "unimplemented", Source: "module", CharID: st.CharID, Operator: st.Name, SourceID: st.Module, Key: b.Key, RawValue: b.Value, RawBlackboard: cloneRawBlackboard(phase.Tokens[token]), RawSource: spec.Module.Raw, RawSlot: raw, Level: st.ModuleLevel, Instance: i, Reason: "棋子模组非面板修正尚无实体消费者"})
		}
	}
	for i, raw := range phase.Parts {
		gaps = append(gaps, mechanisms.Gap{ID: "module.wang_non_panel", Status: "unimplemented", Source: "module", CharID: st.CharID, Operator: st.Name, SourceID: st.Module, Key: "parts", RawSource: spec.Module.Raw, RawSlot: raw, Slot: i, Level: st.ModuleLevel, Reason: "望模组特性与棋子天赋升级尚无完整消费者"})
	}
	return gaps, nil
}

func attachWangSkillRange(spec *WangSourceSpec, direction string, pos [2]int) error {
	if spec == nil || direction == "" {
		return nil
	}
	cfg, err := decodeWangRuntimeConfig(spec)
	if err != nil {
		return err
	}
	if cfg.SkillRangeID == "" {
		return nil
	}
	tbl, err := LoadRangeTable()
	if err != nil {
		return err
	}
	rel, ok := tbl[cfg.SkillRangeID]
	if !ok {
		return fmt.Errorf("wang spec: unknown skill range %s", cfg.SkillRangeID)
	}
	fp, err := Footprint(rel, direction, pos[0], pos[1])
	if err != nil {
		return fmt.Errorf("wang spec: skill range %s: %w", cfg.SkillRangeID, err)
	}
	out := make([][2]int, 0, len(fp))
	seen := map[[2]int]bool{}
	for _, c := range fp {
		v := [2]int{c[0], c[1]}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sortRangeCells(out)
	spec.SkillRangeAbsCells = out
	return nil
}

func wangRemainingGapsFromSpec(source *WangSourceSpec, opName string, instance int) []mechanisms.Gap {
	if source == nil {
		return nil
	}
	cfg, err := decodeWangRuntimeConfig(source)
	if err != nil {
		return []mechanisms.Gap{{
			ID:       "wang.config.decode",
			Status:   "unimplemented",
			Source:   "wang",
			Operator: opName,
			CharID:   wangCharID,
			Key:      "error",
			Reason:   fmt.Sprintf("望运行时配置解析失败：%v", err),
			Instance: instance,
		}}
	}
	var gaps []mechanisms.Gap
	for _, key := range cfg.UnusedKeys {
		gaps = append(gaps, mechanisms.Gap{
			ID:       "wang.unknown_key." + key,
			Status:   "unidentified",
			Source:   "skill",
			Operator: opName,
			CharID:   wangCharID,
			SourceID: source.OperatorSkill.ID,
			Key:      key,
			Slot:     cfg.Slot,
			Level:    source.SkillLevel,
			Instance: instance,
			Reason:   "望的该黑板键没有运行期消费者；未消费即具名登记，不作静默忽略",
		})
	}
	return gaps
}

// --- Wang Config ---

// Exact source-to-runtime parameters. This does not claim a battle consumer.
type wangRuntimeConfig struct {
	Slot                                                            int
	InitialInventory, InventoryMaximum, DeployMaximum, ExtraMaximum int
	DeployCost, DeployCooldown                                      float64
	PerDamage, PerResistPenetration                                 float64
	DamageScale, EffectDuration, SlowFactor                         float64
	SPCost, InitialSP, SPIncrement                                  float64
	Replenish, Ammo                                                 int
	SkillRangeID                                                    string
	UnusedKeys                                                      []string
}

func wangStrictBB(raw json.RawMessage) (map[string]float64, error) {
	var x struct {
		Blackboard []struct {
			Key      string  `json:"key"`
			Value    float64 `json:"value"`
			ValueStr *string `json:"valueStr"`
		} `json:"blackboard"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, r := range x.Blackboard {
		if r.Key == "" || r.ValueStr != nil || math.IsNaN(r.Value) || math.IsInf(r.Value, 0) {
			return nil, fmt.Errorf("invalid wang blackboard")
		}
		if _, ok := out[r.Key]; ok {
			return nil, fmt.Errorf("duplicate wang key %s", r.Key)
		}
		out[r.Key] = r.Value
	}
	return out, nil
}
func wangRequired(bb map[string]float64, key string) (float64, error) {
	v, ok := bb[key]
	if !ok {
		return 0, fmt.Errorf("missing wang parameter %s", key)
	}
	return v, nil
}
func decodeWangRuntimeConfig(s *WangSourceSpec) (wangRuntimeConfig, error) {
	var out wangRuntimeConfig
	if s == nil || s.Elite < 0 || s.Elite > 2 || s.Potential < 1 || s.Potential > 6 || s.Slot < 1 || s.Slot > 3 {
		return out, fmt.Errorf("invalid wang selected source")
	}
	out.Slot = s.Slot
	var token struct {
		Phases []struct {
			Frames []struct {
				Data map[string]json.RawMessage `json:"data"`
			} `json:"attributesKeyFrames"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(s.Evidence[wangTokenID], &token); err != nil {
		return out, err
	}
	if s.Elite >= len(token.Phases) || len(token.Phases[s.Elite].Frames) == 0 {
		return out, fmt.Errorf("missing wang token phase")
	}
	rawAttrs := token.Phases[s.Elite].Frames[0].Data
	attrs := map[string]float64{}
	for _, k := range []string{"cost", "respawnTime", "maxDeployCount", "maxDeckStackCnt"} {
		raw, ok := rawAttrs[k]
		if !ok || string(raw) == "null" {
			return out, fmt.Errorf("missing token attribute %s", k)
		}
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return out, fmt.Errorf("invalid token attribute %s: %w", k, err)
		}
		attrs[k] = value
	}
	out.DeployCost = attrs["cost"]
	out.DeployCooldown = attrs["respawnTime"]
	out.DeployMaximum = int(attrs["maxDeployCount"])
	out.InventoryMaximum = int(attrs["maxDeckStackCnt"])
	if s.Potential >= 3 {
		out.DeployMaximum++
		out.InventoryMaximum++
	}
	unusedSeen := map[string]bool{}
	auditBB := func(bb map[string]float64, known ...string) {
		used := make(map[string]bool, len(known))
		for _, k := range known {
			used[k] = true
		}
		for k := range bb {
			if !used[k] && !unusedSeen[k] {
				unusedSeen[k] = true
				out.UnusedKeys = append(out.UnusedKeys, k)
			}
		}
	}
	for _, t := range s.Talents {
		bb, err := wangStrictBB(t.Raw)
		if err != nil {
			return out, err
		}
		switch t.Group {
		case 0:
			cnt, err := wangRequired(bb, "cnt")
			if err != nil {
				return out, err
			}
			extra, err := wangRequired(bb, "attack@max_spawn_cnt")
			if err != nil {
				return out, err
			}
			out.InitialInventory = int(cnt)
			out.ExtraMaximum = int(extra)
			known := []string{"cnt", "attack@max_spawn_cnt"}
			if v, ok := bb["max_cnt"]; ok && v == 0 {
				known = append(known, "max_cnt")
			}
			if v, ok := bb["interval"]; ok && v == 0 {
				known = append(known, "interval")
			}
			auditBB(bb, known...)
		case 1:
			out.PerDamage, err = wangRequired(bb, "attack@per_atk_scale")
			if err != nil {
				return out, err
			}
			out.PerResistPenetration, err = wangRequired(bb, "attack@per_magic_resist_penetrate_fixed")
			if err != nil {
				return out, err
			}
			max, e := wangRequired(bb, "attack@max_trigger_cnt")
			if e != nil {
				return out, e
			}
			if max != 3 {
				return out, fmt.Errorf("unsupported wang talent stack cap %g", max)
			}
			auditBB(bb, "attack@per_atk_scale", "attack@per_magic_resist_penetrate_fixed", "attack@max_trigger_cnt")
		default:
			auditBB(bb)
		}
	}
	if s.Module != nil {
		var phase struct {
			Tokens map[string][]struct {
				Key   string  `json:"key"`
				Value float64 `json:"value"`
			} `json:"tokenAttributeBlackboard"`
		}
		if err := json.Unmarshal(s.Module.Raw, &phase); err != nil {
			return out, err
		}
		for _, r := range phase.Tokens[wangTokenID] {
			switch r.Key {
			case "cost":
				out.DeployCost += r.Value
			case "max_deploy_count":
				out.DeployMaximum += int(r.Value)
			default:
				return out, fmt.Errorf("unconsumed wang module token %s", r.Key)
			}
		}
		for _, raw := range s.ModuleCandidates {
			bb, err := wangStrictBB(raw)
			if err != nil {
				return out, err
			}
			if v, ok := bb["attack@per_atk_scale"]; ok {
				out.PerDamage = v
			}
			if v, ok := bb["attack@per_magic_resist_penetrate_fixed"]; ok {
				out.PerResistPenetration = v
			}
			if v, ok := bb["attack@max_trigger_cnt"]; ok && v != 3 {
				return out, fmt.Errorf("unsupported wang module talent stack cap %g", v)
			}
			auditBB(bb, "attack@per_atk_scale", "attack@per_magic_resist_penetrate_fixed", "attack@max_trigger_cnt")
		}
	}
	bb, err := wangStrictBB(s.TokenSkill.Raw)
	if err != nil {
		return out, err
	}
	out.DamageScale, err = wangRequired(bb, "atk_scale")
	if err != nil {
		return out, err
	}
	switch s.Slot {
	case 1:
		out.EffectDuration, err = wangRequired(bb, "sluggish")
		if err == nil {
			auditBB(bb, "atk_scale", "sluggish")
		}
	case 2:
		out.EffectDuration, err = wangRequired(bb, "duration")
		v, e := wangRequired(bb, "move_speed")
		if e != nil {
			return out, e
		}
		out.SlowFactor = 1 + v
		if err == nil {
			auditBB(bb, "atk_scale", "duration", "move_speed", "tile_count", "display_move_speed")
		}
	case 3:
		auditBB(bb, "atk_scale")
	}
	if err != nil {
		return out, err
	}
	owner, err := wangStrictBB(s.OperatorSkill.Raw)
	if err != nil {
		return out, err
	}
	n, err := wangRequired(owner, "cnt")
	if err != nil {
		return out, err
	}
	out.Replenish = int(n)
	switch s.Slot {
	case 1:
		auditBB(owner, "cnt", "attack@atk_scale", "attack@sluggish")
	case 2:
		auditBB(owner, "cnt", "attack@atk_scale", "attack@move_speed", "attack@duration", "display_move_speed")
	case 3:
		ammo, e := wangRequired(owner, "trigger_time")
		if e != nil {
			return out, e
		}
		out.Ammo = int(ammo)
		auditBB(owner, "cnt", "trigger_time", "atk_scale", "ammo_discard_limit_count")
	}
	var skill struct {
		RangeID string `json:"rangeId"`
		SP      struct {
			Cost      float64 `json:"spCost"`
			Init      float64 `json:"initSp"`
			Increment float64 `json:"increment"`
		} `json:"spData"`
	}
	if err = json.Unmarshal(s.OperatorSkill.Raw, &skill); err != nil {
		return out, err
	}
	out.SkillRangeID = skill.RangeID
	out.SPCost = skill.SP.Cost
	out.InitialSP = skill.SP.Init
	out.SPIncrement = skill.SP.Increment
	if out.InitialInventory <= 0 || out.InventoryMaximum < out.InitialInventory || out.DeployCost < 0 || out.DeployCooldown < 0 || out.DamageScale <= 0 || out.SPCost <= 0 {
		return out, fmt.Errorf("invalid wang runtime parameters")
	}
	sort.Strings(out.UnusedKeys)
	return out, nil
}

// --- Wang Talent ---

// Doctor ruling 2026-10-08: include the triggering stone itself, use the
// longest contiguous straight line (not a union of crossed lines), cap at 3.
// This is sampled at each trigger: a removed predecessor no longer contributes.
func wangTalentStacks(origin Cell, peers []Cell) int {
	h, v := wangStraightLineCounts(origin, peers)
	if v > h {
		h = v
	}
	if h > 3 {
		h = 3
	}
	return h
}

func wangTalentModifiers(stacks int, perDamage, perResistPenetration float64) (damageScale, resistPenetration float64) {
	return 1 + float64(stacks)*perDamage, float64(stacks) * perResistPenetration
}
