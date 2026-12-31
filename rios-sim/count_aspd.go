package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"

	"rios-sim/mechanisms"
)

// --- Count Context ---

// Only count-enabled JSON specs impose presence here. Legitimate zero/negative
// ASPD must not be confused with omission, and legacy protocol stays unchanged.
func (o *OperatorSpec) UnmarshalJSON(raw []byte) error {
	type plain OperatorSpec
	decoded := plain(*o)
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if decoded.EnemyCountAttackSpeed != nil {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
		var cells *[][2]int
		if err := json.Unmarshal(fields["range"], &cells); err != nil || cells == nil {
			return fmt.Errorf("敌数攻速必须显式提供基准range数组（允许空数组，不允许省略或null）")
		}
		if err := requireCountTimingJSON(fields["attack_timing"]); err != nil {
			return err
		}
		if decoded.Active != nil {
			var active map[string]json.RawMessage
			if err := json.Unmarshal(fields["active"], &active); err != nil {
				return err
			}
			if err := requireCountTimingJSON(active["attack_timing"]); err != nil {
				return err
			}
		}
	}
	*o = OperatorSpec(decoded)
	return nil
}
func requireCountTimingJSON(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("敌数攻速原始timing缺失: %w", err)
	}
	for _, key := range []string{"base_attack_time", "aspd"} {
		var value *float64
		if err := json.Unmarshal(fields[key], &value); err != nil || value == nil {
			return fmt.Errorf("敌数攻速原始timing必须显式提供数值%s", key)
		}
	}
	return nil
}

// --- Count Intrinsic ---

// IntrinsicCountVisibility describes ONLY an exact built-in enemy source.
// It cannot prove absence of external buffs and never replaces CountVisibility.
// Recovery 3s is documented by the normal ba.invisible tooltip, not a raw BB:
// https://prts.wiki/w/隐形弩手组长 (blocking suppresses, unblocking restores in 3s).
type IntrinsicCountVisibility struct {
	UnblockedHidden bool    `json:"unblocked_hidden"`
	RecoveryDelay   float64 `json:"recovery_delay"`
}

func (r *IntrinsicCountVisibility) UnmarshalJSON(raw []byte) error {
	var f map[string]json.RawMessage
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	var hidden *bool
	var delay *float64
	if json.Unmarshal(f["unblocked_hidden"], &hidden) != nil || json.Unmarshal(f["recovery_delay"], &delay) != nil || hidden == nil || delay == nil || !*hidden || *delay != 3 {
		return fmt.Errorf("固有隐匿规则必须显式unblocked_hidden=true/recovery_delay=3")
	}
	r.UnblockedHidden = *hidden
	r.RecoveryDelay = *delay
	return nil
}
func validIntrinsicRule(r *IntrinsicCountVisibility) bool {
	return r != nil && r.UnblockedHidden && r.RecoveryDelay == 3
}
func intrinsicForSpawn(s SpawnSpec) *IntrinsicCountVisibility {
	return intrinsicCountSource(&EnemyStats{EnemyID: s.EnemyID, Level: s.Level, RawSources: s.RawSources})
}
func intrinsicCountSource(s *EnemyStats) *IntrinsicCountVisibility {
	// The third digest for each enemy adds only attributes.isolateImmune
	// (m_defined=false, m_value=false) to the second database record.
	hashes := map[string][]string{
		"enemy_1019_jshoot": {
			"4eef8a801346d5c8eec0765dcb648c14de2531f5adfe8395b5760c90b0e23a77",
			"12312b44341ae4947b6a12f52bad1baf9ca39973b15f1247cefce08c34b01a37",
			"135e9dea644fe5dd1f2c51c32c7e3944409ea2a70a134eee588e7bb52f151c7f",
		},
		"enemy_1019_jshoot_2": {
			"97d0c36585be6ad04f53ed1378150ffe7dd3986f8e7f99d56a0f3dad9804376f",
			"49cc80903a5550635c0990f8646331229a339d945ddee8233ee22931b1a89286",
			"bc21e22ebfed9163b6367fd2a06e461d18b6620f03b096fe1073c60bc302b541",
		},
	}
	wants := hashes[s.EnemyID]
	if len(wants) == 0 || s.Level != 0 || len(s.RawSources) != 1 {
		return nil
	}
	r := s.RawSources[0]
	if r.Kind != "database_level" || r.EnemyID != s.EnemyID || r.Level != 0 {
		return nil
	}
	var value any
	if json.Unmarshal(r.Raw, &value) != nil {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	got := fmt.Sprintf("%x", sha256.Sum256(b))
	matched := false
	for _, w := range wants {
		if got == w {
			matched = true
			break
		}
	}
	if !matched {
		return nil
	}
	return &IntrinsicCountVisibility{UnblockedHidden: true, RecoveryDelay: 3}
}
func cloneIntrinsic(v *IntrinsicCountVisibility) *IntrinsicCountVisibility {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

// Called after blocking, not lazily by one attacker. All observers see the
// same transition, and skipped/frozen attackers do not delay state progression.
func intrinsicCountTick(enemies []*enemy, t float64) {
	for _, e := range enemies {
		r := e.spec.IntrinsicCountVisibility
		if r == nil {
			continue
		}
		e.countClock = t
		blocked := e.blockedBy != nil && e.blockedBy.alive()
		if e.countWasBlocked && !blocked {
			e.countHiddenRestoreAt = t + r.RecoveryDelay
		}
		e.countWasBlocked = blocked
	}
}
func (e *enemy) effectiveCountVisibility() *CountVisibility {
	if e.spec.CountVisibility == nil {
		return nil
	}
	v := *e.spec.CountVisibility
	if r := e.spec.IntrinsicCountVisibility; r != nil && r.UnblockedHidden {
		blocked := e.blockedBy != nil && e.blockedBy.alive()
		// A blocker can die/retreat after the frame blocking pass. Observe the
		// loss at this same-frame query rather than instantly restoring stealth.
		if e.countWasBlocked && !blocked {
			e.countHiddenRestoreAt = e.countClock + r.RecoveryDelay
			e.countWasBlocked = false
		}
		if blocked {
			e.countWasBlocked = true
		}
		v.Hidden = v.Hidden || !blocked && e.countClock >= e.countHiddenRestoreAt
	}
	return &v
}

// --- Count Module ---

// Recognize ONLY the attack-speed part. This predicate deliberately does not
// remove the candidate gap: atk_scale/value semantics remain unclaimed.
func exactCountModuleCandidate(st *OperatorStats, pi, ci int, raw json.RawMessage, c moduleSpeedCandidate) bool {
	suffix := "etlchi_equip_2"
	desc := "攻击范围内存在2名及以上敌人时攻击速度+{attack_speed}"
	expected := map[string]float64{"attack_speed": 12, "cnt": 2, "value": 50}
	switch st.Module {
	case "uniequip_002_oblvns":
		if st.CharID != "char_4182_oblvns" {
			return false
		}
		suffix = "oblvns_equip_1"
		desc = "攻击范围内存在2名及以上敌人时攻击速度+12"
		expected = map[string]float64{"attack_speed": 12, "atk_scale": .8}
	case "uniequip_003_etlchi":
		if st.CharID != "char_4010_etlchi" {
			return false
		}
	default:
		return false
	}
	if st.ModuleLevel < 1 || st.ModuleLevel > 3 || pi != 0 || ci != 0 || c.UnlockCondition.Phase != "PHASE_2" || c.UnlockCondition.Level != 60 || st.Elite < 2 || st.Level < 60 || st.Potential < 1 || c.RequiredPotentialRank != 0 || c.AdditionalDescription == nil || mechanismText(*c.AdditionalDescription) != desc || c.OverrideDescription != nil || c.Description != nil || c.PrefabKey != nil || c.RangeID != nil || len(c.Blackboard) != len(expected) {
		return false
	}
	var p struct {
		Target string `json:"target"`
		Token  bool   `json:"isToken"`
		ResKey string `json:"resKey"`
		Game   any    `json:"validInGameTag"`
		Map    any    `json:"validInMapTag"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Target != "TRAIT" || p.Token || p.Game != nil || p.Map != nil || p.ResKey != fmt.Sprintf("%s_%d_p1", suffix, st.ModuleLevel) {
		return false
	}
	for _, r := range c.Blackboard {
		var b struct {
			Key   string   `json:"key"`
			Value *float64 `json:"value"`
			Text  *string  `json:"valueStr"`
		}
		if json.Unmarshal(r, &b) != nil || b.Value == nil || b.Text != nil {
			return false
		}
		v, ok := expected[b.Key]
		if !ok || *b.Value != v {
			return false
		}
		delete(expected, b.Key)
	}
	return len(expected) == 0
}

// SkillRangedExemption preserves the full module part identity. It claims only
// the explicit active-skill ranged penalty exemption, not the note subsystem.
type SkillRangedExemption struct {
	ModuleID    string          `json:"module_id"`
	ModuleLevel int             `json:"module_level"`
	Part        json.RawMessage `json:"part"`
}

func validSkillRangedExemption(charID string, r *SkillRangedExemption) bool {
	if r == nil || charID != "char_4182_oblvns" || r.ModuleID != "uniequip_002_oblvns" {
		return false
	}
	want := map[int]string{2: "13dbd63de1baf7b6e5c944aeda777a96bfa7da94b32e8f17ab81d4fa373f90c1", 3: "150880c247b986ed398106372cec1dbc868bb82cd9b3f8026c11f7247915b44e"}[r.ModuleLevel]
	if want == "" {
		return false
	}
	var part any
	if json.Unmarshal(r.Part, &part) != nil {
		return false
	}
	canonical, err := json.Marshal(part)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(canonical)) == want
}

func sakikoSkillRangedExemption(st *OperatorStats) (*SkillRangedExemption, error) {
	if st.CharID != "char_4182_oblvns" || st.Module != "uniequip_002_oblvns" || st.ModuleLevel < 2 || st.ModuleLevel > 3 || st.Elite < 2 || st.Level < 60 || st.Potential < 1 {
		return nil, nil
	}
	parts, err := moduleParts(st.Module, st.ModuleLevel)
	if err != nil {
		return nil, err
	}
	if len(parts) < 2 {
		return nil, nil
	}
	r := &SkillRangedExemption{ModuleID: st.Module, ModuleLevel: st.ModuleLevel, Part: append(json.RawMessage(nil), parts[1]...)}
	if !validSkillRangedExemption(st.CharID, r) {
		return nil, nil
	}
	return r, nil
}

func (o *operator) rangedScaleFor(target *enemy) float64 {
	if target.blockedBy == o {
		return 1
	}
	if o.skillActive && validSkillRangedExemption(o.spec.CharID, o.spec.SkillRangedExemption) {
		return 1
	}
	if o.spec.RangedAtkScale > 0 {
		return o.spec.RangedAtkScale
	}
	return 1
}

// countCharacterModuleGaps guards the non-ASPD bundles of these two exact
// module owners. The existing producer resolves base character talents only;
// equal numeric keys in a base talent do not consume a module upgrade. This is
// an eligible-source inventory, not an effective-talent override resolver.
func countCharacterModuleGaps(st *OperatorStats) ([]mechanisms.Gap, error) {
	if !(st.CharID == "char_4182_oblvns" && st.Module == "uniequip_002_oblvns" || st.CharID == "char_4010_etlchi" && st.Module == "uniequip_003_etlchi") {
		return nil, nil
	}
	parts, err := moduleParts(st.Module, st.ModuleLevel)
	if err != nil {
		return nil, err
	}
	var gaps []mechanisms.Gap
	for pi, raw := range parts {
		var part struct {
			Talent struct {
				Candidates []json.RawMessage `json:"candidates"`
			} `json:"addOrOverrideTalentDataBundle"`
		}
		if err := json.Unmarshal(raw, &part); err != nil {
			return nil, err
		}
		for ci, craw := range part.Talent.Candidates {
			var c struct {
				Name               string  `json:"name"`
				Description        *string `json:"description"`
				UpgradeDescription *string `json:"upgradeDescription"`
				UnlockCondition    struct {
					Phase any `json:"phase"`
					Level int `json:"level"`
				} `json:"unlockCondition"`
				RequiredPotentialRank int               `json:"requiredPotentialRank"`
				Blackboard            []json.RawMessage `json:"blackboard"`
			}
			if err := json.Unmarshal(craw, &c); err != nil {
				return nil, err
			}
			if phaseOf(c.UnlockCondition.Phase) > st.Elite || c.UnlockCondition.Level > st.Level || c.RequiredPotentialRank > st.Potential-1 {
				continue
			}
			var desc []string
			for _, s := range []*string{c.Description, c.UpgradeDescription} {
				if s != nil {
					desc = append(desc, *s)
				}
			}
			// Even an empty hidden prefab can alter battle behaviour. Preserve it
			// rather than treating an empty BB as a proven no-op.
			gaps = append(gaps, mechanisms.Gap{ID: "module.talent_override", Status: "unimplemented", Source: "module", CharID: st.CharID, Operator: st.Name, SourceID: st.Module, SourceName: c.Name, Key: fmt.Sprintf("parts[%d].addOrOverrideTalentDataBundle.candidates[%d]", pi, ci), Description: strings.Join(desc, "\n"), RawBlackboard: cloneRawBlackboard(c.Blackboard), RawSource: append(json.RawMessage(nil), raw...), RawSlot: append(json.RawMessage(nil), craw...), Slot: pi, Level: st.ModuleLevel, Instance: ci, Reason: "该人物模组天赋及隐藏行为来源尚无完整覆盖与战斗消费者；基础天赋同名键不能代为认领"})
		}
	}
	return gaps, nil
}

func countModuleSpeed(st *OperatorStats) (*EnemyCountASPD, error) {
	parts, err := moduleParts(st.Module, st.ModuleLevel)
	if err != nil {
		return nil, err
	}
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
			if exactCountModuleCandidate(st, pi, ci, raw, c) {
				scope := "current"
				if st.Module == "uniequip_002_oblvns" {
					scope = "base"
				}
				return &EnemyCountASPD{Scope: scope, Minimum: 2, Bonus: 12}, nil
			}
		}
	}
	return nil, nil
}

// --- Count Module Resolver ---

// ExactModuleTalent carries selected source provenance, NOT an authorized combat effect.
// Eligible inventory gaps remain intact even when a single override is selected.
func exactModuleTalentGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	r := op.ExactModuleTalent
	if r == nil {
		return nil
	}
	st := &OperatorStats{CharID: op.CharID, Name: op.Name, Module: r.ModuleID, ModuleLevel: r.ModuleLevel, Elite: r.Elite, Level: r.Level, Potential: r.Potential}
	picked, e := resolveExactCountModuleTalentPart(st, r.RawPart)
	if e != nil || picked == nil || !reflect.DeepEqual(picked, r) {
		return []mechanisms.Gap{{ID: "runtime.exact_module_talent", Status: "unimplemented", Source: "operator_spec", CharID: op.CharID, Operator: op.Name, Key: "exact_module_talent", RawSource: append(json.RawMessage(nil), r.RawPart...), Instance: instance, Reason: "升级候选规格与精确原始来源或练度选择不一致"}}
	}
	// Inventory is independent from the single effective selection. Rebuild all
	// eligible candidates in the authenticated part without fetching other parts.
	var part struct {
		Bundle struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"addOrOverrideTalentDataBundle"`
	}
	_ = json.Unmarshal(r.RawPart, &part)
	var gaps []mechanisms.Gap
	for ci, raw := range part.Bundle.Candidates {
		var c struct {
			Name        string            `json:"name"`
			Rank        int               `json:"requiredPotentialRank"`
			Description string            `json:"upgradeDescription"`
			BB          []json.RawMessage `json:"blackboard"`
		}
		_ = json.Unmarshal(raw, &c)
		if c.Rank > r.Potential-1 {
			continue
		}
		key := fmt.Sprintf("parts[1].addOrOverrideTalentDataBundle.candidates[%d]", ci)
		present := false
		for _, g := range op.Placeholders {
			if g.ID == "module.talent_override" && g.CharID == op.CharID && g.SourceID == r.ModuleID && g.Key == key && g.Level == r.ModuleLevel {
				present = true
				break
			}
		}
		if present {
			continue
		}
		if op.CharID == "char_4010_etlchi" && op.EntelechiaSource != nil && op.EntelechiaSource.ConsumerImplemented {
			continue
		}
		if op.CharID == "char_4182_oblvns" && op.SakikoSource != nil && op.SakikoSource.ConsumerImplemented {
			continue
		}
		gaps = append(gaps, mechanisms.Gap{ID: "module.talent_override", Status: "unimplemented", Source: "module", CharID: op.CharID, Operator: op.Name, SourceID: r.ModuleID, SourceName: c.Name, Key: key, Description: c.Description, RawBlackboard: cloneRawBlackboard(c.BB), RawSource: append(json.RawMessage(nil), r.RawPart...), RawSlot: append(json.RawMessage(nil), raw...), Slot: 1, Level: r.ModuleLevel, Instance: instance, Reason: "升级part内符合资格的来源仍有未完成事件消费者；单一选中项不能删除其它来源"})
	}
	return gaps
}

type ExactModuleTalent struct {
	Elite, Level, Potential                             int
	ModuleID                                            string
	ModuleLevel, PartIndex, CandidateIndex, TalentIndex int
	UpgradeDescription                                  string
	Blackboard                                          map[string]any
	RawPart, RawCandidate                               json.RawMessage
}

func resolveExactCountModuleTalent(st *OperatorStats) (*ExactModuleTalent, error) {
	if !(st.CharID == "char_4182_oblvns" && st.Module == "uniequip_002_oblvns" || st.CharID == "char_4010_etlchi" && st.Module == "uniequip_003_etlchi") {
		return nil, nil
	}
	if st.ModuleLevel < 2 || st.ModuleLevel > 3 || st.Elite < 2 || st.Level < 60 || st.Potential < 1 || st.Potential > 6 {
		return nil, nil
	}
	parts, e := moduleParts(st.Module, st.ModuleLevel)
	if e != nil {
		return nil, e
	}
	if len(parts) < 2 {
		return nil, nil
	}
	return resolveExactCountModuleTalentPart(st, parts[1])
}
func resolveExactCountModuleTalentPart(st *OperatorStats, raw json.RawMessage) (*ExactModuleTalent, error) {
	if st.ModuleLevel < 2 || st.ModuleLevel > 3 || st.Elite < 2 || st.Level < 60 || st.Potential < 1 || st.Potential > 6 {
		return nil, nil
	}
	want := ""
	if st.CharID == "char_4182_oblvns" && st.Module == "uniequip_002_oblvns" {
		want = map[int]string{2: "13dbd63de1baf7b6e5c944aeda777a96bfa7da94b32e8f17ab81d4fa373f90c1", 3: "150880c247b986ed398106372cec1dbc868bb82cd9b3f8026c11f7247915b44e"}[st.ModuleLevel]
	}
	if st.CharID == "char_4010_etlchi" && st.Module == "uniequip_003_etlchi" {
		want = map[int]string{2: "c10bcaf1193a15f34e3963a41f338f70e3c941190d706473724c34a7d56173c5", 3: "0eaccb41dad1f5c003fc5b7f4edbe308ade6aa36349be66b0dbfa5536715ceb0"}[st.ModuleLevel]
	}
	if want == "" {
		return nil, nil
	}
	var value any
	if e := json.Unmarshal(raw, &value); e != nil {
		return nil, e
	}
	b, e := json.Marshal(value)
	if e != nil {
		return nil, e
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != want {
		return nil, nil
	}
	var part struct {
		Bundle struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"addOrOverrideTalentDataBundle"`
	}
	if e = json.Unmarshal(raw, &part); e != nil {
		return nil, e
	}
	best := -1
	need := -1
	for ci, craw := range part.Bundle.Candidates {
		var c struct {
			Rank int `json:"requiredPotentialRank"`
		}
		if e = json.Unmarshal(craw, &c); e != nil {
			return nil, e
		}
		// Exact source hashes lock all candidates to E2L60 and talentIndex0.
		if c.Rank <= st.Potential-1 && c.Rank > need {
			best = ci
			need = c.Rank
		}
	}
	if best < 0 {
		return nil, nil
	}
	craw := part.Bundle.Candidates[best]
	var c struct {
		Index       int               `json:"talentIndex"`
		Description string            `json:"upgradeDescription"`
		Blackboard  []json.RawMessage `json:"blackboard"`
	}
	if e = json.Unmarshal(craw, &c); e != nil {
		return nil, e
	}
	return &ExactModuleTalent{Elite: st.Elite, Level: st.Level, Potential: st.Potential, ModuleID: st.Module, ModuleLevel: st.ModuleLevel, PartIndex: 1, CandidateIndex: best, TalentIndex: c.Index, UpgradeDescription: c.Description, Blackboard: blackboardOf(c.Blackboard), RawPart: append(json.RawMessage(nil), raw...), RawCandidate: append(json.RawMessage(nil), craw...)}, nil
}

// --- Count ASPD ---

// EnemyCountASPD explicitly specifies the source's geometry. Base is the
// Sakiko exception; current follows the active profile's attack range.
type EnemyCountASPD struct {
	Scope   string  `json:"scope"`
	Minimum int     `json:"minimum"`
	Bonus   float64 `json:"bonus"`
}

// CountVisibility is presence-bearing: missing is UNKNOWN, not visible.
// This describes counting only, not ordinary targeting or damage immunity.
type CountVisibility struct {
	Hidden     bool `json:"hidden"`
	Camouflage bool `json:"camouflage"`
	// Explicit snapshots may omit immunity to retain the original no-immunity
	// contract. Producers without a proven whole state still omit this object.
	InvisibleImmune  bool `json:"invisible_immune,omitempty"`
	CamouflageImmune bool `json:"camouflage_immune,omitempty"`
}

func (v *CountVisibility) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var hidden, camo *bool
	if err := json.Unmarshal(fields["hidden"], &hidden); err != nil {
		return fmt.Errorf("计数hidden状态必须显式提供: %w", err)
	}
	if err := json.Unmarshal(fields["camouflage"], &camo); err != nil {
		return fmt.Errorf("计数camouflage状态必须显式提供: %w", err)
	}
	if hidden == nil || camo == nil {
		return fmt.Errorf("计数状态不能为null")
	}
	var invisImmune, camoImmune bool
	for key, dst := range map[string]*bool{"invisible_immune": &invisImmune, "camouflage_immune": &camoImmune} {
		if raw, ok := fields[key]; ok {
			var value *bool
			if err := json.Unmarshal(raw, &value); err != nil || value == nil {
				return fmt.Errorf("计数%s免疫必须为显式布尔值", key)
			}
			*dst = *value
		}
	}
	v.Hidden = *hidden
	v.Camouflage = *camo
	v.InvisibleImmune = invisImmune
	v.CamouflageImmune = camoImmune
	return nil
}

// Count effective restrictions, not the persistent held camouflage flag.
// Human ruling: invisible immunity makes camouflage count until immunity ends.
func (v *CountVisibility) blocksCount() bool {
	return v.Hidden && !v.InvisibleImmune || v.Camouflage && !v.CamouflageImmune && !v.InvisibleImmune
}
func validCountRule(r *EnemyCountASPD) bool {
	return r != nil && (r.Scope == "current" || r.Scope == "base") && r.Minimum > 0 && r.Bonus > 0 && !math.IsNaN(r.Bonus) && !math.IsInf(r.Bonus, 0)
}
func countRuleGap(o OperatorSpec, reason string) mechanisms.Gap {
	return mechanisms.Gap{ID: "runtime.enemy_count_attack_speed", Status: "unimplemented", Source: "operator_spec", CharID: o.CharID, Operator: o.Name, Key: "enemy_count_attack_speed", Reason: reason}
}
func sceneUsesCount(spec *Spec) bool {
	for _, o := range spec.Operators {
		if o.EnemyCountAttackSpeed != nil {
			return true
		}
	}
	return false
}
func countVisibilityGap(e SpawnSpec, index int) mechanisms.Gap {
	raw, err := json.Marshal(cloneEnemySources(e.RawSources))
	reason := "敌数攻速缺少完整隐匿/迷彩状态消费者，不能从原始来源默认可计数"
	if err != nil {
		reason += "；原始来源JSON损坏无法编码: " + err.Error()
	}
	return mechanisms.Gap{ID: "runtime.enemy_count_visibility", Status: "unimplemented", Source: "enemy_spec", SourceID: e.EnemyID, Operator: e.Name, Level: e.Level, Instance: index, RawSource: raw, Reason: reason}
}
func countTimingGaps(spec *Spec) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	enabled := false
	for _, o := range spec.Operators {
		if o.EnemyCountAttackSpeed == nil {
			continue
		}
		enabled = true
		if !validCountRule(o.EnemyCountAttackSpeed) || !validAttackTiming(o.AttackTiming) || (o.Active != nil && !validAttackTiming(o.Active.AttackTiming)) {
			gaps = append(gaps, countRuleGap(o, "敌数攻速缺少有效规则或原始计算上下文"))
		}
	}
	if enabled {
		seen := map[*SpawnSpec]bool{}
		var visit func(*SpawnSpec, int, string)
		visit = func(e *SpawnSpec, index int, path string) {
			if e == nil || seen[e] {
				return
			}
			seen[e] = true
			if r := e.IntrinsicCountVisibility; r != nil && (!validIntrinsicRule(r) || intrinsicForSpawn(*e) == nil) {
				g := countVisibilityGap(*e, index)
				g.Key = path + ".intrinsic_count_visibility"
				g.Reason = "无效固有计数隐匿规则"
				gaps = append(gaps, g)
			}
			if e.CountVisibility == nil {
				g := countVisibilityGap(*e, index)
				g.Key = path
				gaps = append(gaps, g)
			}
			for j, s := range e.RebornSummons {
				visit(s.Template, index, fmt.Sprintf("%s.reborn_summons[%d].template", path, j))
			}
			visit(e.Summon, index, path+".summon")
			visit(e.Mark, index, path+".mark")
		}
		for i := range spec.Spawns {
			visit(&spec.Spawns[i], i, fmt.Sprintf("spawns[%d]", i))
		}
		if raw := spec.MechConfig["huai_shu_li.farmland"]; len(raw) > 0 {
			var cfg struct {
				Devices []struct {
					Child *SpawnSpec `json:"child"`
				} `json:"devices"`
			}
			if err := json.Unmarshal(raw, &cfg); err != nil {
				gaps = append(gaps, mechanisms.Gap{ID: "runtime.enemy_count_template", Status: "unimplemented", Source: "mech_config", SourceID: "huai_shu_li.farmland", RawSource: raw, Reason: "敌数攻速无法检查田地召唤模板: " + err.Error()})
			} else {
				for i, d := range cfg.Devices {
					visit(d.Child, i, fmt.Sprintf("mech_config.huai_shu_li.farmland.devices[%d].child", i))
				}
			}
		}
	}
	return gaps
}

// intervalForEnemies receives an explicit scene. A nil slice is a valid empty
// scene; unlike interval(), it is not an omitted context. Read per operator so
// same-frame preceding kills are immediately reflected.
func (o *operator) intervalForEnemies(enemies []*enemy) (float64, error) {
	r := o.spec.EnemyCountAttackSpeed
	if r == nil {
		return o.interval(), nil
	}
	if !validCountRule(r) {
		return 0, fmt.Errorf("无效敌数攻速规则")
	}
	cells := o.targetRange()
	if r.Scope == "base" {
		cells = o.spec.Range
	}
	n := 0
	for _, e := range enemies {
		if e == nil || e.hp <= 0 || e.leaked || e.offMap {
			continue
		}
		if r := e.spec.IntrinsicCountVisibility; r != nil && (!validIntrinsicRule(r) || intrinsicForSpawn(e.spec) == nil) {
			return 0, &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{countVisibilityGap(e.spec, e.index)}}
		}
		visibility := e.effectiveCountVisibility()
		if visibility == nil {
			return 0, &mechanisms.IncompleteError{Placeholders: []mechanisms.Gap{countVisibilityGap(e.spec, e.index)}}
		}
		if visibility.blocksCount() {
			continue
		}
		cell := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if inCells(cells, cell) {
			n++
		}
	}
	timing := o.spec.AttackTiming
	if p := o.profile(); p != nil {
		timing = p.AttackTiming
	}
	if !validAttackTiming(timing) {
		return 0, fmt.Errorf("敌数攻速缺少原始计算上下文")
	}
	bonus := o.freeAttackSpeed() + o.hpAttackSpeed()
	if n >= r.Minimum {
		bonus += r.Bonus
	}
	if o.spec.CharID == sakikoCharID && o.sakikoState != nil {
		bonus += o.sakikoState.extraASPD()
	}
	return timingInterval(timing, bonus), nil
}
