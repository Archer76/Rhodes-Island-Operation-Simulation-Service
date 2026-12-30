package main

import (
	"encoding/json"
	"fmt"
	"math"

	"rios-sim/timing"
)

// EntityDeployContext 为 EntityDeployer 与通用召唤物部署框架提供运行时上下文。
type EntityDeployContext struct {
	Spec    *Spec
	T       float64
	Frame   int
	Cost    *float64
	Ops     *[]*operator
	Enemies *[]*enemy
	OnField map[string]*operator
	Verdict *Verdict
	Sim     *simCtx
	nextSeq func() int
}

// AvailableCost 返回当前可用部署费用。
func (c *EntityDeployContext) AvailableCost() float64 {
	if c == nil || c.Cost == nil {
		return 0
	}
	return *c.Cost
}

// SpendCost 检查并扣除部署费用；费用不足时返回 false 且不扣费。
func (c *EntityDeployContext) SpendCost(amount int) bool {
	if amount <= 0 {
		return true
	}
	if c == nil || c.Cost == nil || float64(amount) > *c.Cost {
		return false
	}
	*c.Cost = math.Max(0, *c.Cost-float64(amount))
	return true
}

// OnFieldSlots 返回当前场上已占用的部署位总权重。
func (c *EntityDeployContext) OnFieldSlots() int {
	if c == nil {
		return 0
	}
	var ops []*operator
	if c.Ops != nil {
		ops = *c.Ops
	}
	return onFieldCountWithOps(c.OnField, ops)
}

// CanOccupySlots 判断再部署占据 slots 个部署位是否仍在关卡上限内。
func (c *EntityDeployContext) CanOccupySlots(slots int) bool {
	if c == nil || c.Spec == nil || c.Spec.DeployLimit <= 0 || slots <= 0 {
		return true
	}
	return c.OnFieldSlots()+slots <= c.Spec.DeployLimit
}

// RecordEvent 向判决时间线追加一条事件。
func (c *EntityDeployContext) RecordEvent(kind, who string) {
	if c == nil || c.Verdict == nil {
		return
	}
	c.Verdict.Events = append(c.Verdict.Events, Event{T: c.T, Kind: kind, Who: who})
}

// RecordRejection 记录一次部署拒收。
func (c *EntityDeployContext) RecordRejection(who, reason string) {
	if c == nil || c.Verdict == nil {
		return
	}
	c.Verdict.DeployRejected = append(c.Verdict.DeployRejected, [3]any{c.T, who, reason})
}

// RecordCostDenied 记录一次费用不足拒收。
func (c *EntityDeployContext) RecordCostDenied(who string, need int) {
	if c == nil || c.Verdict == nil {
		return
	}
	c.Verdict.CostDenied = append(c.Verdict.CostDenied, [4]any{c.T, who, need, c.AvailableCost()})
}

// SpawnSummon 创建一个归属于 owner 的召唤物/装置单位并接入主循环战斗序列。
func (c *EntityDeployContext) SpawnSummon(owner *operator, spec OperatorSpec, deploySlots, paidCost int) (*operator, error) {
	if c == nil || c.Ops == nil {
		return nil, fmt.Errorf("entity deploy context missing ops slice")
	}
	if owner == nil || !owner.alive() {
		return nil, fmt.Errorf("entity deploy owner is not alive on field")
	}
	if deploySlots < 0 {
		deploySlots = 0
	}
	if spec.MaxHP <= 0 {
		spec.MaxHP = 1000
	}
	if spec.DamageType == "" {
		spec.DamageType = "PHYSICAL"
	}
	seq := 0
	if c.nextSeq != nil {
		seq = c.nextSeq()
	} else if c.Sim != nil {
		seq = c.Sim.nextDeploySeq()
	}
	summon := &operator{
		spec:        spec,
		hp:          spec.MaxHP,
		cell:        [2]float64{float64(spec.Cell[0]), float64(spec.Cell[1])},
		sim:         c.Sim,
		leftAt:      -1,
		deploySeq:   seq,
		paidCost:    paidCost,
		isSummon:    true,
		owner:       owner,
		deploySlots: deploySlots,
		probRNG:     newProbRNG(operatorProbSeed(spec)),
	}
	if d, ok := operatorHandlerFor(summon.spec.CharID).(Deployer); ok {
		if err := d.OnDeploy(summon, c.Spec, c.T, c.Verdict); err != nil {
			return nil, err
		}
	}
	*c.Ops = append(*c.Ops, summon)
	if c.OnField != nil {
		c.OnField[summonOnFieldKey(summon)] = summon
	}
	return summon, nil
}

func summonOnFieldKey(o *operator) string {
	if o == nil {
		return ""
	}
	return fmt.Sprintf("__summon_%d", o.deploySeq)
}

// operatorDeploySlots 返回在场单位占用的部署位权重：
// 常规干员默认 1；召唤物按 deploySlots 计算（0 表示装置/不占部署位）。
func operatorDeploySlots(o *operator) int {
	if o == nil || !o.alive() {
		return 0
	}
	if !o.isSummon {
		if o.deploySlots > 0 {
			return o.deploySlots
		}
		return 1
	}
	if o.deploySlots < 0 {
		return 0
	}
	return o.deploySlots
}

func onFieldCountWithOps(onField map[string]*operator, ops []*operator) int {
	seen := make(map[*operator]bool, len(onField)+len(ops))
	total := 0
	for _, o := range onField {
		if o == nil || seen[o] {
			continue
		}
		seen[o] = true
		total += operatorDeploySlots(o)
	}
	for _, o := range ops {
		if o == nil || seen[o] {
			continue
		}
		seen[o] = true
		total += operatorDeploySlots(o)
	}
	return total
}

func entityDisplayName(req EntityDeploySpec) string {
	if req.TokenKey != "" {
		return req.TokenKey
	}
	if req.Template != nil && req.Template.Name != "" {
		return req.Template.Name
	}
	if req.Owner != "" {
		return req.Owner + "的召唤物"
	}
	return "召唤物"
}

func findEntityDeployOwner(onField map[string]*operator, ops []*operator, req EntityDeploySpec) *operator {
	if req.OwnerCharID != "" {
		if cur, ok := onField[req.OwnerCharID]; ok && cur != nil && !cur.isSummon && cur.alive() {
			return cur
		}
	}
	for _, cur := range onField {
		if cur != nil && !cur.isSummon && cur.alive() && cur.spec.Name == req.Owner {
			return cur
		}
	}
	for _, cur := range ops {
		if cur != nil && !cur.isSummon && cur.alive() && cur.spec.Name == req.Owner {
			return cur
		}
	}
	return nil
}

func processEntityDeploys(ctx *EntityDeployContext, queue []EntityDeploySpec) ([]EntityDeploySpec, error) {
	if ctx == nil || len(queue) == 0 {
		return queue, nil
	}
	for len(queue) > 0 && timing.Reached(int64(ctx.Frame), queue[0].Time) {
		req := queue[0]
		queue = queue[1:]

		var ops []*operator
		if ctx.Ops != nil {
			ops = *ctx.Ops
		}
		owner := findEntityDeployOwner(ctx.OnField, ops, req)
		if owner == nil {
			ctx.RecordRejection(entityDisplayName(req), fmt.Sprintf("归属干员未在场（%s）", req.Owner))
			continue
		}
		if ed, ok := operatorHandlerFor(owner.spec.CharID).(EntityDeployer); ok {
			handled, err := ed.OnEntityDeploy(ctx, owner, req)
			if err != nil {
				return queue, err
			}
			if handled {
				continue
			}
		}
		if owner.summonPool != nil {
			if _, err := owner.summonPool.TryDeploy(ctx, owner, req, nil); err != nil {
				return queue, err
			}
			continue
		}
		if err := deployGenericEntity(ctx, owner, req); err != nil {
			return queue, err
		}
	}
	return queue, nil
}

func deployGenericEntity(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) error {
	slots := req.DeploySlots
	if slots < 0 {
		slots = 0
	}
	who := entityDisplayName(req)
	if !ctx.CanOccupySlots(slots) {
		ctx.RecordRejection(who, fmt.Sprintf("部署位已满（同时上限 %d，需要 %d）", ctx.Spec.DeployLimit, slots))
		return nil
	}
	if req.Cost > 0 && !ctx.SpendCost(req.Cost) {
		ctx.RecordCostDenied(who, req.Cost)
		return nil
	}
	var spec OperatorSpec
	if req.Template != nil {
		spec = *req.Template
	}
	spec.Cell = req.Position
	if spec.Name == "" {
		spec.Name = who
	}
	if spec.CharID == "" {
		if req.TokenKey != "" {
			spec.CharID = req.TokenKey
		} else {
			spec.CharID = owner.spec.CharID + "_entity"
		}
	}
	if spec.MaxHP <= 0 {
		spec.MaxHP = 1000
	}
	if req.Template == nil && spec.BlockCnt == 0 && slots > 0 {
		spec.BlockCnt = 1
	}
	if spec.DeployCost == 0 && req.Cost > 0 {
		spec.DeployCost = req.Cost
	}
	summon, err := ctx.SpawnSummon(owner, spec, slots, req.Cost)
	if err != nil {
		return err
	}
	ctx.RecordEvent("entity_deploy", summon.spec.Name)
	trace("ENTITY-DEPLOY t=%.4f owner=%s summon=%s cell=%d,%d slots=%d cost=%d",
		ctx.T, owner.spec.Name, summon.spec.Name, req.Position[0], req.Position[1], slots, req.Cost)
	return nil
}

func findAliveUnitByName(onField map[string]*operator, objs []*operator, ops []*operator, name string) *operator {
	if op := opOnFieldByName(onField, objs, name); op != nil && op.alive() {
		return op
	}
	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		if op != nil && op.alive() && op.spec.Name == name {
			return op
		}
	}
	return nil
}

func findRetreatTarget(onField map[string]*operator, objs []*operator, ops []*operator, name string) *operator {
	if op := opOnFieldByName(onField, objs, name); op != nil {
		return op
	}
	var last *operator
	for _, op := range ops {
		if op != nil && op.spec.Name == name {
			if op.alive() {
				return op
			}
			last = op
		}
	}
	return last
}

func processSkillStops(ops []*operator, objs []*operator, onField map[string]*operator, frameNo int, t float64, verdict *Verdict, queue []SkillStopSpec) []SkillStopSpec {
	for len(queue) > 0 && timing.Reached(int64(frameNo), queue[0].Time) {
		req := queue[0]
		queue = queue[1:]
		op := findAliveUnitByName(onField, objs, ops, req.Operator)
		if op == nil || !op.alive() || !op.skillActive {
			trace("SKILLSTOP-SKIP t=%.4f op=%s", t, req.Operator)
			continue
		}
		deactivate(op)
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "skill_stop", Who: op.spec.Name})
		}
		trace("SKILLSTOP t=%.4f op=%s", t, op.spec.Name)
	}
	return queue
}

func (o *operator) clearBlockingTargets() {
	if o == nil {
		return
	}
	for _, e := range o.blocking {
		if e != nil && e.blockedBy == o {
			e.blockedBy = nil
		}
	}
	o.blocking = nil
}

func (o *operator) removeSummonFromOnField() {
	if o == nil || !o.isSummon || o.sim == nil || o.sim.onField == nil {
		return
	}
	delete(o.sim.onField, summonOnFieldKey(o))
}

func (o *operator) runExitCleanup(t float64, verdict *Verdict) {
	if o == nil || o.exitHookFired {
		return
	}
	o.exitHookFired = true
	if eh, ok := operatorHandlerFor(o.spec.CharID).(ExitHook); ok {
		eh.OnExit(o, t, verdict)
	}
	if o.onExit != nil {
		o.onExit(o, t, verdict)
	}
	if o.blockCamo != nil {
		o.blockCamo.OnExit()
	}
	if o.summonPool != nil {
		o.summonPool.OnOwnerExit(t, verdict)
	}
	if !o.isSummon && o.sim != nil && o.sim.ops != nil {
		for _, s := range *o.sim.ops {
			if s != nil && s.isSummon && s.owner == o && s.alive() {
				s.dismissSummonOnOwnerExit(t, verdict)
			}
		}
	}
}

func (s *operator) dismissSummonOnOwnerExit(t float64, verdict *Verdict) {
	if s == nil {
		return
	}
	s.clearBlockingTargets()
	s.retreated = true
	s.hp = 0
	if s.leftAt < 0 {
		s.leftAt = t
	}
	s.removeSummonFromOnField()
	s.runExitCleanup(t, verdict)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "entity_exit", Who: s.spec.Name})
	}
	trace("ENTITY-EXIT t=%.4f summon=%s owner=%s", t, s.spec.Name, func() string {
		if s.owner != nil {
			return s.owner.spec.Name
		}
		return ""
	}())
}

func (o *operator) entityDeployContext() *EntityDeployContext {
	if o == nil || o.sim == nil {
		return nil
	}
	var t float64
	if o.sim.time != nil {
		t = *o.sim.time
	}
	var frame int
	if o.sim.frame != nil {
		frame = *o.sim.frame
	}
	return &EntityDeployContext{
		Spec:    o.sim.spec,
		T:       t,
		Frame:   frame,
		Cost:    o.sim.cost,
		Ops:     o.sim.ops,
		Enemies: o.sim.enemies,
		OnField: o.sim.onField,
		Verdict: o.sim.verdict,
		Sim:     o.sim,
		nextSeq: o.sim.nextDeploySeq,
	}
}

type tokenCharStats struct {
	Name           string
	MaxHP          float64
	ATK            float64
	DEF            float64
	RES            float64
	AttackInterval float64
	BlockCnt       int
	Cost           int
}

func interpolateTokenCharStats(raw json.RawMessage, elite, level int) (tokenCharStats, bool) {
	if len(raw) == 0 {
		return tokenCharStats{}, false
	}
	var char struct {
		Name   string `json:"name"`
		Phases []struct {
			MaxLevel  int               `json:"maxLevel"`
			KeyFrames []json.RawMessage `json:"attributesKeyFrames"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &char); err != nil || len(char.Phases) == 0 {
		return tokenCharStats{}, false
	}
	if elite < 0 {
		elite = 0
	}
	if elite >= len(char.Phases) {
		elite = len(char.Phases) - 1
	}
	ph := char.Phases[elite]
	if level < 1 {
		level = 1
	}
	if ph.MaxLevel > 0 && level > ph.MaxLevel {
		level = ph.MaxLevel
	}
	attrs := interpolateKeyframes(parseFrames(ph.KeyFrames), float64(level), "round")
	if len(attrs) == 0 {
		return tokenCharStats{}, false
	}
	hp, _ := toFloat(attrs["maxHp"])
	atk, _ := toFloat(attrs["atk"])
	def, _ := toFloat(attrs["def"])
	res, _ := toFloat(attrs["magicResistance"])
	bat, _ := toFloat(attrs["baseAttackTime"])
	aspd, _ := toFloat(attrs["attackSpeed"])
	interval := bat
	if bat > 0 && aspd > 0 {
		interval = bat * (100.0 / clampASPD(aspd))
	}
	blk, _ := toFloat(attrs["blockCnt"])
	cost, _ := toFloat(attrs["cost"])
	return tokenCharStats{
		Name:           char.Name,
		MaxHP:          hp,
		ATK:            atk,
		DEF:            def,
		RES:            res,
		AttackInterval: interval,
		BlockCnt:       int(blk),
		Cost:           int(cost),
	}, true
}
