package maa

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"rios-sim/core"
)

// Export compatibility policy, not historical introduction dates. The public
// Copilot schema gives example versions but no per-field release table.
// v6.0.0: legacy formation (including module/difficulty), Deploy, Skill,
// Retreat, SpeedUp, SkillDaemon, kills, costs and millisecond delays.
// v6.7.0: schema example floor for SkillUsage, cost_changes and cooling.
// v6.18.0-beta.3: existing R.I.O.S. BulletTime compatibility floor.
const (
	DefaultMinimumRequired    = "v6.0.0"
	TacticalMinimumRequired   = "v6.7.0"
	BulletTimeMinimumRequired = "v6.18.0-beta.3"
)

func actionMinimum(actions []MaaAction) string {
	version := DefaultMinimumRequired
	for _, a := range actions {
		if a.Type == "BulletTime" {
			return BulletTimeMinimumRequired
		}
		if a.Type == "SkillUsage" || a.CostChanges != 0 || a.Cooling != 0 {
			version = TacticalMinimumRequired
		}
	}
	return version
}

type battleAction struct {
	kind      string
	index     int // source order within kind
	at        float64
	automatic bool
	action    MaaAction
	trace     *core.ActionTrace
}

func deployment(op UsedOperator) MaaAction {
	skill := "—"
	if op.Skill != 0 {
		skill = strconv.Itoa(op.Skill)
	}
	doc := fmt.Sprintf("%s  技能%s（专%d）  精%s %s  潜%s", op.Name, skill, op.Mastery, levelText(op.Elite), levelText(op.Level), levelText(op.Potential))
	if op.Time != nil {
		doc += fmt.Sprintf("  @%.1fs", *op.Time)
	}
	return MaaAction{Type: "Deploy", Name: op.Name, Location: []int{op.Position[0], op.Position[1]}, Direction: op.Direction, Doc: doc}
}

// Same-time ties follow the simulator phases. Nil-time cards have no clock
// until matched to a frame. Without traces they retain queue order.
func plannedActions(plan core.PlayPlan, ops []UsedOperator, opt MaaOptions) []battleAction {
	var items []battleAction
	add := func(kind string, index int, at float64, a MaaAction) {
		items = append(items, battleAction{kind: kind, index: index, at: at, action: a})
	}
	for i, t := range opt.SpeedUpTimes {
		add("speed_up", i, t, MaaAction{Type: "SpeedUp"})
	}
	for i, op := range ops {
		item := battleAction{kind: "deploy", index: i, action: deployment(op), automatic: op.Time == nil}
		if op.Time != nil {
			item.at = *op.Time
		}
		items = append(items, item)
	}
	for i, e := range plan.EntityDeploys {
		name := opt.EntityNames[i]
		if name == "" {
			name = e.Owner
		}
		dir := e.Direction
		if dir == "" {
			dir = "Right"
		}
		add("entity_deploy", i, e.Time, MaaAction{Type: "Deploy", Name: name, Location: []int{e.Position[0], e.Position[1]}, Direction: dir})
	}
	for i, s := range plan.Skills {
		add("skill", i, s.Time, MaaAction{Type: "Skill", Name: s.Operator})
	}
	for i, s := range plan.DeviceSkills {
		add("device_skill", i, s.Time, MaaAction{Type: "Skill", Location: []int{s.Cell[0], s.Cell[1]}})
	}
	for i, r := range plan.Retreats {
		add("retreat", i, r.Time, MaaAction{Type: "Retreat", Name: r.Operator})
	}
	for i, s := range plan.SkillStops {
		add("skill_stop", i, s.Time, MaaAction{Type: "Skill", Name: s.Operator, Doc: "关闭技能 " + s.Operator})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].at < items[j].at
	})
	return items
}

func (b battleAction) matches(t core.ActionTrace) bool {
	if b.trace != nil || b.kind != t.Kind {
		return false
	}
	if b.kind != "entity_deploy" && b.kind != "device_skill" && b.action.Name != t.Operator {
		return false
	}
	if len(b.action.Location) == 0 {
		return true
	}
	if t.Position == nil {
		return b.kind == "deploy"
	}
	return b.action.Location[0] == t.Position[0] && b.action.Location[1] == t.Position[1]
}

func traceAction(t *core.ActionTrace) (battleAction, bool) {
	b := battleAction{kind: t.Kind, at: t.Time, trace: t}
	a := &b.action
	switch t.Kind {
	case "entity_deploy":
		if t.Position == nil || t.Operator == "" {
			return b, false
		}
		a.Type, a.Name, a.Direction = "Deploy", t.Operator, t.Direction
		if a.Direction == "" {
			a.Direction = "Right"
		}
	case "device_skill":
		a.Type = "Skill"
	case "skill", "skill_stop", "retreat":
		a.Type, a.Name = "Skill", t.Operator
		if t.Kind == "retreat" {
			a.Type = "Retreat"
		}
		if a.Name != "" {
			return b, true
		}
	default:
		return b, false
	}
	if t.Position == nil {
		return b, false
	}
	a.Location = []int{t.Position[0], t.Position[1]}
	return b, true
}

// A replay can omit actions (e.g. skill stops and some summons). Overlay
// snapshots one-to-one, retaining unmatched orders and never sorting caller data.
func applyTraces(items []battleAction, opt MaaOptions) []battleAction {
	traces := append([]core.ActionTrace(nil), opt.ActionTraces...)
	sort.SliceStable(traces, func(i, j int) bool {
		if traces[i].Frame != traces[j].Frame {
			return traces[i].Frame < traces[j].Frame
		}
		return traces[i].Time < traces[j].Time
	})
	var ordered []battleAction
	hasDeploy := false
	for i := range traces {
		tr := &traces[i]
		var best *battleAction
		for j := range items {
			b := &items[j]
			if !b.matches(*tr) {
				continue
			}
			if b.kind == "deploy" && b.index == tr.OrderIndex {
				best = b
				break
			}
			if best == nil || math.Abs(b.at-tr.Time) < math.Abs(best.at-tr.Time) {
				best = b
			}
		}
		if best == nil {
			// Some simulations record device/token actions only in the
			// replay. Keep these even when the plan has no matching order.
			if extra, ok := traceAction(tr); ok {
				ordered = append(ordered, extra)
			}
			continue
		}
		if best.kind == "deploy" {
			hasDeploy = true
		}
		best.trace = tr
		best.at = tr.Time
		if best.kind == "entity_deploy" {
			if opt.EntityNames[best.index] == "" && tr.Operator != "" {
				best.action.Name = tr.Operator
			}
			if tr.Direction != "" {
				best.action.Direction = tr.Direction
			}
		}
		ordered = append(ordered, *best)
	}
	if len(ordered) == 0 {
		return items
	}
	// Merge the remaining timed orders into execution order. Unexecuted
	// automatic cards go last so a locked card cannot block the replay.
	var pending []battleAction
	for _, b := range items {
		if b.trace != nil {
			continue
		}
		if b.automatic && hasDeploy {
			pending = append(pending, b)
		} else {
			ordered = append(ordered, b)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].at < ordered[j].at })
	return append(ordered, pending...)
}

// Trace costs are pre-payment balances. MAA measures changes from the END
// of the preceding action: never reuse a delta across a purchase or refund.
// A snapshot describes the target instant, so don't wait the entire interval
// again after satisfying its condition.
func (b battleAction) gate(a *MaaAction, prev *battleAction, highKills int, dt float64) {
	if b.automatic {
		return
	}
	if t := b.trace; t != nil {
		if t.Kills > highKills {
			a.Kills = t.Kills
			return
		}
		spends := b.kind == "deploy" || b.kind == "entity_deploy" || b.kind == "device_skill"
		if spends && t.Cost > 0 && t.Cost <= 99 {
			if prev != nil && prev.trace != nil && (prev.kind == "skill" || prev.kind == "skill_stop") &&
				t.CostDelta > 0 && t.CostDelta == t.Cost-prev.trace.Cost && t.Cost <= 95 {
				a.CostChanges = t.CostDelta
			} else {
				a.Costs = t.Cost
			}
			return
		}
		// Retreat itself starts cooldown. Its post-action count cannot gate it.
		if b.kind != "retreat" && t.CoolingCount > 0 && (prev == nil || prev.trace == nil || prev.trace.CoolingCount != t.CoolingCount) {
			a.Cooling = t.CoolingCount
			return
		}
	}
	a.PreDelay = int(math.Min(math.Max(math.Round(dt*1000), 0), math.MaxInt32))
}

func compileActions(plan core.PlayPlan, ops []UsedOperator, usages []int, opt MaaOptions) []MaaAction {
	items := plannedActions(plan, ops, opt)
	if len(opt.ActionTraces) > 0 {
		items = applyTraces(items, opt)
	}
	current := map[string]int{}
	for i, op := range ops {
		if _, ok := current[op.Name]; !ok && op.Name != opt.SupportName {
			current[op.Name] = usages[i]
		}
	}
	var actions []MaaAction
	var prev *battleAction
	highKills := 0
	last := 0.0
	speed := 1.0
	for i := range items {
		b := &items[i]
		a := b.action
		dt := b.at - last
		b.gate(&a, prev, highKills, dt/speed)
		if b.trace != nil {
			highKills = max(highKills, b.trace.Kills)
		}
		if b.kind == "deploy" && current[a.Name] != usages[b.index] {
			u := usages[b.index]
			actions = append(actions, MaaAction{Type: "SkillUsage", Name: a.Name, SkillUsage: &u})
			current[a.Name] = u
		}
		bullet := dt > 0.05 && dt <= 1.2
		if opt.BulletTime != nil {
			bullet = *opt.BulletTime
		}
		if (bullet && (a.Type == "Skill" || a.Type == "Retreat")) || (a.Type == "Deploy" && opt.DeployBulletTarget != "") {
			// Wait before entering 1/5 speed. The immediately following action
			// must have the same target for Skill/Retreat.
			selectCard := a
			selectCard.Type = "BulletTime"
			selectCard.Doc = ""
			if a.Type == "Deploy" {
				selectCard.Name = opt.DeployBulletTarget
				selectCard.Location = nil
				selectCard.Direction = ""
			}
			actions = append(actions, selectCard)
			a = b.action
		}
		actions = append(actions, a)
		if a.Type == "SpeedUp" {
			speed = 2 / speed
		}
		prev = b
		last = b.at
	}
	if opt.SpeedUpTimes == nil {
		actions = append(actions, MaaAction{Type: "SpeedUp"})
	}
	return append(actions, MaaAction{Type: "SkillDaemon"})
}
