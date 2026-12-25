package main

import "encoding/json"

// ActivityMechSpecBuilder 允许每个活动在独立文件的 init() 中注册自己的 MechOut 构建器，
// 避免并行补全多个活动时修改 mechspec.go 同一处。
type ActivityMechSpecBuilder struct {
	ID    string
	Build func(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error
}

var registeredActivityMechBuilders []ActivityMechSpecBuilder

func registerActivityMechSpecBuilder(id string, fn func(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error) {
	if id == "" || fn == nil {
		return
	}
	registeredActivityMechBuilders = append(registeredActivityMechBuilders, ActivityMechSpecBuilder{
		ID:    id,
		Build: fn,
	})
}

func runRegisteredActivityMechBuilders(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	for _, b := range registeredActivityMechBuilders {
		if err := b.Build(st, raw, difficulty, out); err != nil {
			return err
		}
	}
	return nil
}

// ActivityBattleHook 是活动特有敌人/装置/场地联动的统一零冲突扩展接口。
// 各活动可在独立的 enemy_act<N>.go 中实现所需的可选能力并在 init() 注册，无需修改 sim.go。
type ActivityBattleHook interface {
	ActivityID() string
}

type ActivityBattleStarter interface {
	ActivityBattleHook
	OnBattleStart(ctx *simCtx, spec *Spec)
}

type ActivityEnemyInitializer interface {
	ActivityBattleHook
	OnEnemyInit(e *enemy)
}

type ActivityOperatorDeployHook interface {
	ActivityBattleHook
	OnOperatorDeploy(op *operator, ctx *simCtx, t float64)
}

type ActivityTrapDeployer interface {
	ActivityBattleHook
	IsStageTrapKey(charID string) bool
	DeployStageTrap(ctx *simCtx, charID string, cell [2]int) bool
}

type ActivityEnemyCustomMover interface {
	ActivityBattleHook
	CustomEnemyMove(e *enemy, dt float64) bool
}

type ActivityEnemySpeedScaler interface {
	ActivityBattleHook
	EnemyMoveSpeedMul(e *enemy) float64
}

type ActivityEnemyAspdModifier interface {
	ActivityBattleHook
	EnemyAspdDelta(e *enemy) float64
}

type ActivityOperatorAspdModifier interface {
	ActivityBattleHook
	OperatorAspdDelta(o *operator) float64
}

type ActivityEnemyTicker interface {
	ActivityBattleHook
	TickEnemies(ctx *simCtx, dt, t float64)
}

type ActivityEnemyTargetFilter interface {
	ActivityBattleHook
	EnemyCanTargetOperator(e *enemy, op *operator) bool
}

type ActivityEnemyAttackOverride interface {
	ActivityBattleHook
	OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool
}

type ActivityEnemyDamageScaler interface {
	ActivityBattleHook
	EnemyDamageScaleToTarget(e *enemy, op *operator) float64
}

type ActivityEnemyAttackHitHook interface {
	ActivityBattleHook
	OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64)
}

type ActivityEnemyDamageFilter interface {
	ActivityBattleHook
	FilterEnemyDamage(e *enemy, amount float64, src *operator) float64
}

type ActivityEnemyDeathHook interface {
	ActivityBattleHook
	OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64)
}

// ActivityEnemyStatModifier 提供活动级动态敌人面板修正（攻/防/法抗/重量）。
type ActivityEnemyStatModifier interface {
	ActivityBattleHook
	EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64)
}

// ActivityEnemyTypedDamageHook 提供按伤害类型的敌人受击前过滤与扣血后回调。
type ActivityEnemyTypedDamageHook interface {
	ActivityBattleHook
	FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64
	OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64)
}

// ActivityEnemyElementHook 提供敌人元素损伤写入前拦截与元素爆发后回调。
type ActivityEnemyElementHook interface {
	ActivityBattleHook
	FilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64
	OnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64)
}

// ActivityEnemyBlockCost 允许活动覆写单个敌人占用的阻挡数（<=0 表示沿用默认）。
type ActivityEnemyBlockCost interface {
	ActivityBattleHook
	EnemyBlockCost(e *enemy) int
}

// ActivityOperatorBlockModifier 允许活动动态修正干员当前阻挡上限。
type ActivityOperatorBlockModifier interface {
	ActivityBattleHook
	ModifyOperatorBlockCount(o *operator, cur int) int
}

// ActivityOperatorExitHook 在干员撤退（"retreat"）或阵亡（"death"）时触发。
type ActivityOperatorExitHook interface {
	ActivityBattleHook
	OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64)
}

// ActivityDeployDecision 描述活动钩子对单次干员部署的校验与交接裁定。
type ActivityDeployDecision struct {
	RejectReason string
	ReplaceOp    *operator
	RedeployMul  float64
}

// ActivityDeployValidator 在干员部署落地前校验场地限制或触发「交接」替换。
type ActivityDeployValidator interface {
	ActivityBattleHook
	ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision
}

// ActivityEnemyControlExitHook 在敌人退出特定控制态（"levitate"|"unbalanced"|"downed"）时触发。
type ActivityEnemyControlExitHook interface {
	ActivityBattleHook
	OnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64)
}

// ActivityDeviceSkillHook 允许活动接管落在预置地图装置格上的手动 SkillUse 请求（如 act52side 基质合成台）。
type ActivityDeviceSkillHook interface {
	ActivityBattleHook
	OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool
}

var registeredActivityBattleHooks []ActivityBattleHook

func registerActivityBattleHook(h ActivityBattleHook) {
	if h == nil || h.ActivityID() == "" {
		return
	}
	registeredActivityBattleHooks = append(registeredActivityBattleHooks, h)
}

// ---- 状态槽位辅助函数（按活动 ID 隔离命名空间） ----

func setEnemyActState(e *enemy, key string, val any) {
	if e == nil {
		return
	}
	if e.customAct == nil {
		e.customAct = map[string]any{}
	}
	e.customAct[key] = val
}

func getEnemyActState[T any](e *enemy, key string) (*T, bool) {
	if e == nil || e.customAct == nil {
		return nil, false
	}
	v, ok := e.customAct[key]
	if !ok || v == nil {
		return nil, false
	}
	st, ok := v.(*T)
	return st, ok
}

func setCtxActState(c *simCtx, key string, val any) {
	if c == nil {
		return
	}
	if c.customAct == nil {
		c.customAct = map[string]any{}
	}
	c.customAct[key] = val
}

func getCtxActState[T any](c *simCtx, key string) (*T, bool) {
	if c == nil || c.customAct == nil {
		return nil, false
	}
	v, ok := c.customAct[key]
	if !ok || v == nil {
		return nil, false
	}
	st, ok := v.(*T)
	return st, ok
}

// ---- 分发函数（无注册钩子时零额外开销、不改变任何浮点运算顺序） ----

func dispatchActivityBattleStart(ctx *simCtx, spec *Spec) {
	for _, h := range registeredActivityBattleHooks {
		if s, ok := h.(ActivityBattleStarter); ok {
			s.OnBattleStart(ctx, spec)
		}
	}
}

func dispatchActivityEnemyInit(e *enemy) {
	for _, h := range registeredActivityBattleHooks {
		if initer, ok := h.(ActivityEnemyInitializer); ok {
			initer.OnEnemyInit(e)
		}
	}
}

func dispatchActivityOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if dh, ok := h.(ActivityOperatorDeployHook); ok {
			dh.OnOperatorDeploy(op, ctx, t)
		}
	}
}

func isRegisteredActivityTrapKey(charID string) (ActivityTrapDeployer, bool) {
	for _, h := range registeredActivityBattleHooks {
		if td, ok := h.(ActivityTrapDeployer); ok && td.IsStageTrapKey(charID) {
			return td, true
		}
	}
	return nil, false
}

func dispatchActivityCustomEnemyMove(e *enemy, dt float64) bool {
	for _, h := range registeredActivityBattleHooks {
		if cm, ok := h.(ActivityEnemyCustomMover); ok && cm.CustomEnemyMove(e, dt) {
			return true
		}
	}
	return false
}

func dispatchActivityEnemyMoveSpeedMul(e *enemy) float64 {
	mul := 1.0
	for _, h := range registeredActivityBattleHooks {
		if sm, ok := h.(ActivityEnemySpeedScaler); ok {
			if m := sm.EnemyMoveSpeedMul(e); m != 1.0 {
				mul *= m
			}
		}
	}
	return mul
}

func dispatchActivityEnemyAspdDelta(e *enemy) float64 {
	d := 0.0
	for _, h := range registeredActivityBattleHooks {
		if am, ok := h.(ActivityEnemyAspdModifier); ok {
			d += am.EnemyAspdDelta(e)
		}
	}
	return d
}

func dispatchActivityOperatorAspdDelta(o *operator) float64 {
	d := 0.0
	for _, h := range registeredActivityBattleHooks {
		if am, ok := h.(ActivityOperatorAspdModifier); ok {
			d += am.OperatorAspdDelta(o)
		}
	}
	return d
}

func dispatchActivityTickEnemies(ctx *simCtx, dt, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if tk, ok := h.(ActivityEnemyTicker); ok {
			tk.TickEnemies(ctx, dt, t)
		}
	}
}

func dispatchActivityEnemyCanTargetOperator(e *enemy, op *operator) bool {
	for _, h := range registeredActivityBattleHooks {
		if tf, ok := h.(ActivityEnemyTargetFilter); ok && !tf.EnemyCanTargetOperator(e, op) {
			return false
		}
	}
	return true
}

func dispatchActivityOnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	for _, h := range registeredActivityBattleHooks {
		if ao, ok := h.(ActivityEnemyAttackOverride); ok && ao.OnEnemyAttack(e, op, ops, enemies, verdict, t) {
			return true
		}
	}
	return false
}

func dispatchActivityEnemyDamageScale(e *enemy, op *operator) float64 {
	scale := 1.0
	for _, h := range registeredActivityBattleHooks {
		if ds, ok := h.(ActivityEnemyDamageScaler); ok {
			if s := ds.EnemyDamageScaleToTarget(e, op); s != 1.0 {
				scale *= s
			}
		}
	}
	return scale
}

func dispatchActivityOnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if ah, ok := h.(ActivityEnemyAttackHitHook); ok {
			ah.OnEnemyAttackHit(e, op, ops, verdict, t)
		}
	}
}

func dispatchActivityFilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	for _, h := range registeredActivityBattleHooks {
		if df, ok := h.(ActivityEnemyDamageFilter); ok {
			amount = df.FilterEnemyDamage(e, amount, src)
		}
	}
	return amount
}

func dispatchActivityOnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if dh, ok := h.(ActivityEnemyDeathHook); ok {
			dh.OnEnemyDeath(e, ctx, life, t)
		}
	}
}

func dispatchActivityEnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	for _, h := range registeredActivityBattleHooks {
		if sm, ok := h.(ActivityEnemyStatModifier); ok {
			a, d, r, w := sm.EnemyStatDeltas(e)
			atkD += a
			defD += d
			resD += r
			weightD += w
		}
	}
	return
}

func dispatchActivityEnemyAtkDelta(e *enemy) float64 {
	if len(registeredActivityBattleHooks) == 0 {
		return 0
	}
	a, _, _, _ := dispatchActivityEnemyStatDeltas(e)
	return a
}

func dispatchActivityEnemyDefDelta(e *enemy) float64 {
	if len(registeredActivityBattleHooks) == 0 {
		return 0
	}
	_, d, _, _ := dispatchActivityEnemyStatDeltas(e)
	return d
}

func dispatchActivityEnemyResDelta(e *enemy) float64 {
	if len(registeredActivityBattleHooks) == 0 {
		return 0
	}
	_, _, r, _ := dispatchActivityEnemyStatDeltas(e)
	return r
}

func dispatchActivityEnemyWeightDelta(e *enemy) float64 {
	if len(registeredActivityBattleHooks) == 0 {
		return 0
	}
	_, _, _, w := dispatchActivityEnemyStatDeltas(e)
	return w
}

func dispatchActivityFilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	for _, h := range registeredActivityBattleHooks {
		if th, ok := h.(ActivityEnemyTypedDamageHook); ok {
			amount = th.FilterEnemyDamageTyped(e, amount, dmgType, src)
		}
	}
	return amount
}

func dispatchActivityOnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if th, ok := h.(ActivityEnemyTypedDamageHook); ok {
			th.OnEnemyDamagedTyped(e, dealt, dmgType, src, t)
		}
	}
}

func dispatchActivityFilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64 {
	for _, h := range registeredActivityBattleHooks {
		if eh, ok := h.(ActivityEnemyElementHook); ok {
			amount = eh.FilterEnemyElementInjury(e, kind, amount, attacker, now)
		}
	}
	return amount
}

func dispatchActivityOnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64) {
	for _, h := range registeredActivityBattleHooks {
		if eh, ok := h.(ActivityEnemyElementHook); ok {
			eh.OnEnemyElementBurst(e, kind, attacker, now)
		}
	}
}

func dispatchActivityEnemyBlockCost(e *enemy) int {
	for _, h := range registeredActivityBattleHooks {
		if bc, ok := h.(ActivityEnemyBlockCost); ok {
			if c := bc.EnemyBlockCost(e); c > 0 {
				return c
			}
		}
	}
	return 0
}

func dispatchActivityOperatorBlockCount(o *operator, cur int) int {
	for _, h := range registeredActivityBattleHooks {
		if bm, ok := h.(ActivityOperatorBlockModifier); ok {
			cur = bm.ModifyOperatorBlockCount(o, cur)
		}
	}
	return cur
}

func dispatchActivityOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if eh, ok := h.(ActivityOperatorExitHook); ok {
			eh.OnOperatorExit(op, reason, ctx, t)
		}
	}
}

func dispatchActivityValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	for _, h := range registeredActivityBattleHooks {
		if dv, ok := h.(ActivityDeployValidator); ok {
			dec := dv.ValidateOperatorDeploy(ctx, op, cell, t)
			if dec.RejectReason != "" || dec.ReplaceOp != nil {
				return dec
			}
		}
	}
	return ActivityDeployDecision{}
}

func dispatchActivityOnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64) {
	for _, h := range registeredActivityBattleHooks {
		if ch, ok := h.(ActivityEnemyControlExitHook); ok {
			ch.OnEnemyControlExit(e, kind, ctx, t)
		}
	}
}

func dispatchActivityDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	for _, h := range registeredActivityBattleHooks {
		if dh, ok := h.(ActivityDeviceSkillHook); ok && dh.OnDeviceSkillUse(ctx, cell, t) {
			return true
		}
	}
	return false
}
