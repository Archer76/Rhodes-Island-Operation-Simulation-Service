package main

import (
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/mechanisms"
)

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
