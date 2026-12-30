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

// Runs after typed filters. Apply any local modifiers before checking lethality.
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
// FilterEnemyDamageTyped resolves mitigation and redirects only. Other typed
// hooks may still reduce or cancel this hit before FilterEnemyDamage runs.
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
	RejectReason    string
	DeferAutoDeploy bool // 仅临时受阻（如源石封印）：自动部署队列跳过本帧并留在队列中等待解除，定时部署仍拒收
	ReplaceOp       *operator
	RedeployMul     float64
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

// ActivityDeviceCellsProvider 汇报当前关卡规格中支持手动 SkillUse 的预置装置格坐标（供求解器零硬编码发现）。
type ActivityDeviceCellsProvider interface {
	ActivityBattleHook
	InteractiveDeviceCells(spec *Spec) [][2]int
}

var (
	registeredActivityBattleHooks []ActivityBattleHook

	actBattleStarters         []ActivityBattleStarter
	actEnemyInitializers      []ActivityEnemyInitializer
	actOperatorDeployHooks    []ActivityOperatorDeployHook
	actTrapDeployers          []ActivityTrapDeployer
	actEnemyCustomMovers      []ActivityEnemyCustomMover
	actEnemySpeedScalers      []ActivityEnemySpeedScaler
	actEnemyAspdModifiers     []ActivityEnemyAspdModifier
	actOperatorAspdModifiers  []ActivityOperatorAspdModifier
	actEnemyTickers           []ActivityEnemyTicker
	actEnemyTargetFilters     []ActivityEnemyTargetFilter
	actEnemyAttackOverrides   []ActivityEnemyAttackOverride
	actEnemyDamageScalers     []ActivityEnemyDamageScaler
	actEnemyAttackHitHooks    []ActivityEnemyAttackHitHook
	actEnemyDamageFilters     []ActivityEnemyDamageFilter
	actEnemyDeathHooks        []ActivityEnemyDeathHook
	actEnemyStatModifiers     []ActivityEnemyStatModifier
	actEnemyTypedDamageHooks  []ActivityEnemyTypedDamageHook
	actEnemyElementHooks      []ActivityEnemyElementHook
	actEnemyBlockCosts        []ActivityEnemyBlockCost
	actOperatorBlockModifiers []ActivityOperatorBlockModifier
	actOperatorExitHooks      []ActivityOperatorExitHook
	actDeployValidators       []ActivityDeployValidator
	actEnemyControlExitHooks  []ActivityEnemyControlExitHook
	actDeviceSkillHooks       []ActivityDeviceSkillHook
	actDeviceCellsProviders   []ActivityDeviceCellsProvider
)

func registerActivityBattleHook(h ActivityBattleHook) {
	if h == nil || h.ActivityID() == "" {
		return
	}
	registeredActivityBattleHooks = append(registeredActivityBattleHooks, h)
	if v, ok := h.(ActivityBattleStarter); ok {
		actBattleStarters = append(actBattleStarters, v)
	}
	if v, ok := h.(ActivityEnemyInitializer); ok {
		actEnemyInitializers = append(actEnemyInitializers, v)
	}
	if v, ok := h.(ActivityOperatorDeployHook); ok {
		actOperatorDeployHooks = append(actOperatorDeployHooks, v)
	}
	if v, ok := h.(ActivityTrapDeployer); ok {
		actTrapDeployers = append(actTrapDeployers, v)
	}
	if v, ok := h.(ActivityEnemyCustomMover); ok {
		actEnemyCustomMovers = append(actEnemyCustomMovers, v)
	}
	if v, ok := h.(ActivityEnemySpeedScaler); ok {
		actEnemySpeedScalers = append(actEnemySpeedScalers, v)
	}
	if v, ok := h.(ActivityEnemyAspdModifier); ok {
		actEnemyAspdModifiers = append(actEnemyAspdModifiers, v)
	}
	if v, ok := h.(ActivityOperatorAspdModifier); ok {
		actOperatorAspdModifiers = append(actOperatorAspdModifiers, v)
	}
	if v, ok := h.(ActivityEnemyTicker); ok {
		actEnemyTickers = append(actEnemyTickers, v)
	}
	if v, ok := h.(ActivityEnemyTargetFilter); ok {
		actEnemyTargetFilters = append(actEnemyTargetFilters, v)
	}
	if v, ok := h.(ActivityEnemyAttackOverride); ok {
		actEnemyAttackOverrides = append(actEnemyAttackOverrides, v)
	}
	if v, ok := h.(ActivityEnemyDamageScaler); ok {
		actEnemyDamageScalers = append(actEnemyDamageScalers, v)
	}
	if v, ok := h.(ActivityEnemyAttackHitHook); ok {
		actEnemyAttackHitHooks = append(actEnemyAttackHitHooks, v)
	}
	if v, ok := h.(ActivityEnemyDamageFilter); ok {
		actEnemyDamageFilters = append(actEnemyDamageFilters, v)
	}
	if v, ok := h.(ActivityEnemyDeathHook); ok {
		actEnemyDeathHooks = append(actEnemyDeathHooks, v)
	}
	if v, ok := h.(ActivityEnemyStatModifier); ok {
		actEnemyStatModifiers = append(actEnemyStatModifiers, v)
	}
	if v, ok := h.(ActivityEnemyTypedDamageHook); ok {
		actEnemyTypedDamageHooks = append(actEnemyTypedDamageHooks, v)
	}
	if v, ok := h.(ActivityEnemyElementHook); ok {
		actEnemyElementHooks = append(actEnemyElementHooks, v)
	}
	if v, ok := h.(ActivityEnemyBlockCost); ok {
		actEnemyBlockCosts = append(actEnemyBlockCosts, v)
	}
	if v, ok := h.(ActivityOperatorBlockModifier); ok {
		actOperatorBlockModifiers = append(actOperatorBlockModifiers, v)
	}
	if v, ok := h.(ActivityOperatorExitHook); ok {
		actOperatorExitHooks = append(actOperatorExitHooks, v)
	}
	if v, ok := h.(ActivityDeployValidator); ok {
		actDeployValidators = append(actDeployValidators, v)
	}
	if v, ok := h.(ActivityEnemyControlExitHook); ok {
		actEnemyControlExitHooks = append(actEnemyControlExitHooks, v)
	}
	if v, ok := h.(ActivityDeviceSkillHook); ok {
		actDeviceSkillHooks = append(actDeviceSkillHooks, v)
	}
	if v, ok := h.(ActivityDeviceCellsProvider); ok {
		actDeviceCellsProviders = append(actDeviceCellsProviders, v)
	}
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

type activeActivityHooks struct {
	enemyInitializers      []ActivityEnemyInitializer
	operatorDeployHooks    []ActivityOperatorDeployHook
	enemyCustomMovers      []ActivityEnemyCustomMover
	enemySpeedScalers      []ActivityEnemySpeedScaler
	enemyAspdModifiers     []ActivityEnemyAspdModifier
	operatorAspdModifiers  []ActivityOperatorAspdModifier
	enemyTickers           []ActivityEnemyTicker
	enemyTargetFilters     []ActivityEnemyTargetFilter
	enemyAttackOverrides   []ActivityEnemyAttackOverride
	enemyDamageScalers     []ActivityEnemyDamageScaler
	enemyAttackHitHooks    []ActivityEnemyAttackHitHook
	enemyDamageFilters     []ActivityEnemyDamageFilter
	enemyDeathHooks        []ActivityEnemyDeathHook
	enemyStatModifiers     []ActivityEnemyStatModifier
	enemyTypedDamageHooks  []ActivityEnemyTypedDamageHook
	enemyElementHooks      []ActivityEnemyElementHook
	enemyBlockCosts        []ActivityEnemyBlockCost
	operatorBlockModifiers []ActivityOperatorBlockModifier
	operatorExitHooks      []ActivityOperatorExitHook
	deployValidators       []ActivityDeployValidator
	enemyControlExitHooks  []ActivityEnemyControlExitHook
	deviceSkillHooks       []ActivityDeviceSkillHook
}

func (a *activeActivityHooks) add(h ActivityBattleHook) {
	if v, ok := h.(ActivityEnemyInitializer); ok {
		a.enemyInitializers = append(a.enemyInitializers, v)
	}
	if v, ok := h.(ActivityOperatorDeployHook); ok {
		a.operatorDeployHooks = append(a.operatorDeployHooks, v)
	}
	if v, ok := h.(ActivityEnemyCustomMover); ok {
		a.enemyCustomMovers = append(a.enemyCustomMovers, v)
	}
	if v, ok := h.(ActivityEnemySpeedScaler); ok {
		a.enemySpeedScalers = append(a.enemySpeedScalers, v)
	}
	if v, ok := h.(ActivityEnemyAspdModifier); ok {
		a.enemyAspdModifiers = append(a.enemyAspdModifiers, v)
	}
	if v, ok := h.(ActivityOperatorAspdModifier); ok {
		a.operatorAspdModifiers = append(a.operatorAspdModifiers, v)
	}
	if v, ok := h.(ActivityEnemyTicker); ok {
		a.enemyTickers = append(a.enemyTickers, v)
	}
	if v, ok := h.(ActivityEnemyTargetFilter); ok {
		a.enemyTargetFilters = append(a.enemyTargetFilters, v)
	}
	if v, ok := h.(ActivityEnemyAttackOverride); ok {
		a.enemyAttackOverrides = append(a.enemyAttackOverrides, v)
	}
	if v, ok := h.(ActivityEnemyDamageScaler); ok {
		a.enemyDamageScalers = append(a.enemyDamageScalers, v)
	}
	if v, ok := h.(ActivityEnemyAttackHitHook); ok {
		a.enemyAttackHitHooks = append(a.enemyAttackHitHooks, v)
	}
	if v, ok := h.(ActivityEnemyDamageFilter); ok {
		a.enemyDamageFilters = append(a.enemyDamageFilters, v)
	}
	if v, ok := h.(ActivityEnemyDeathHook); ok {
		a.enemyDeathHooks = append(a.enemyDeathHooks, v)
	}
	if v, ok := h.(ActivityEnemyStatModifier); ok {
		a.enemyStatModifiers = append(a.enemyStatModifiers, v)
	}
	if v, ok := h.(ActivityEnemyTypedDamageHook); ok {
		a.enemyTypedDamageHooks = append(a.enemyTypedDamageHooks, v)
	}
	if v, ok := h.(ActivityEnemyElementHook); ok {
		a.enemyElementHooks = append(a.enemyElementHooks, v)
	}
	if v, ok := h.(ActivityEnemyBlockCost); ok {
		a.enemyBlockCosts = append(a.enemyBlockCosts, v)
	}
	if v, ok := h.(ActivityOperatorBlockModifier); ok {
		a.operatorBlockModifiers = append(a.operatorBlockModifiers, v)
	}
	if v, ok := h.(ActivityOperatorExitHook); ok {
		a.operatorExitHooks = append(a.operatorExitHooks, v)
	}
	if v, ok := h.(ActivityDeployValidator); ok {
		a.deployValidators = append(a.deployValidators, v)
	}
	if v, ok := h.(ActivityEnemyControlExitHook); ok {
		a.enemyControlExitHooks = append(a.enemyControlExitHooks, v)
	}
	if v, ok := h.(ActivityDeviceSkillHook); ok {
		a.deviceSkillHooks = append(a.deviceSkillHooks, v)
	}
}

func dispatchActivityBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil {
		for _, s := range actBattleStarters {
			s.OnBattleStart(ctx, spec)
		}
		return
	}
	ah := &activeActivityHooks{}
	for _, h := range registeredActivityBattleHooks {
		if s, ok := h.(ActivityBattleStarter); ok {
			before := len(ctx.customAct)
			s.OnBattleStart(ctx, spec)
			active := len(ctx.customAct) > before
			if !active && ctx.customAct != nil {
				_, active = ctx.customAct[h.ActivityID()]
			}
			if !active && spec != nil && spec.MechConfig != nil {
				_, active = spec.MechConfig[h.ActivityID()]
			}
			if active {
				ah.add(h)
			}
		} else {
			ah.add(h)
		}
	}
	ctx.actHooks = ah
}

func dispatchActivityEnemyInit(e *enemy) {
	hooks := actEnemyInitializers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyInitializers
	}
	for _, initer := range hooks {
		initer.OnEnemyInit(e)
	}
}

func dispatchActivityOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	hooks := actOperatorDeployHooks
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.operatorDeployHooks
	}
	for _, dh := range hooks {
		dh.OnOperatorDeploy(op, ctx, t)
	}
}

func isRegisteredActivityTrapKey(charID string) (ActivityTrapDeployer, bool) {
	for _, td := range actTrapDeployers {
		if td.IsStageTrapKey(charID) {
			return td, true
		}
	}
	return nil, false
}

func dispatchActivityCustomEnemyMove(e *enemy, dt float64) bool {
	hooks := actEnemyCustomMovers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyCustomMovers
	}
	for _, cm := range hooks {
		if cm.CustomEnemyMove(e, dt) {
			return true
		}
	}
	return false
}

func dispatchActivityEnemyMoveSpeedMul(e *enemy) float64 {
	hooks := actEnemySpeedScalers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemySpeedScalers
	}
	mul := 1.0
	for _, sm := range hooks {
		if m := sm.EnemyMoveSpeedMul(e); m != 1.0 {
			mul *= m
		}
	}
	return mul
}

func dispatchActivityEnemyAspdDelta(e *enemy) float64 {
	hooks := actEnemyAspdModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyAspdModifiers
	}
	d := 0.0
	for _, am := range hooks {
		d += am.EnemyAspdDelta(e)
	}
	return d
}

func dispatchActivityOperatorAspdDelta(o *operator) float64 {
	hooks := actOperatorAspdModifiers
	if o != nil && o.sim != nil && o.sim.actHooks != nil {
		hooks = o.sim.actHooks.operatorAspdModifiers
	}
	d := 0.0
	for _, am := range hooks {
		d += am.OperatorAspdDelta(o)
	}
	return d
}

func dispatchActivityTickEnemies(ctx *simCtx, dt, t float64) {
	hooks := actEnemyTickers
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.enemyTickers
	}
	for _, tk := range hooks {
		tk.TickEnemies(ctx, dt, t)
	}
}

func dispatchActivityEnemyCanTargetOperator(e *enemy, op *operator) bool {
	hooks := actEnemyTargetFilters
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyTargetFilters
	}
	for _, tf := range hooks {
		if !tf.EnemyCanTargetOperator(e, op) {
			return false
		}
	}
	return true
}

func dispatchActivityOnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	hooks := actEnemyAttackOverrides
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyAttackOverrides
	}
	for _, ao := range hooks {
		if ao.OnEnemyAttack(e, op, ops, enemies, verdict, t) {
			return true
		}
	}
	return false
}

func dispatchActivityEnemyDamageScale(e *enemy, op *operator) float64 {
	hooks := actEnemyDamageScalers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyDamageScalers
	}
	scale := 1.0
	for _, ds := range hooks {
		if s := ds.EnemyDamageScaleToTarget(e, op); s != 1.0 {
			scale *= s
		}
	}
	return scale
}

func dispatchActivityOnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	hooks := actEnemyAttackHitHooks
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyAttackHitHooks
	}
	for _, ah := range hooks {
		ah.OnEnemyAttackHit(e, op, ops, verdict, t)
	}
}

func dispatchActivityFilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	hooks := actEnemyDamageFilters
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyDamageFilters
	}
	for _, df := range hooks {
		amount = df.FilterEnemyDamage(e, amount, src)
	}
	return amount
}

func dispatchActivityOnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	hooks := actEnemyDeathHooks
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.enemyDeathHooks
	} else if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyDeathHooks
	}
	for _, dh := range hooks {
		dh.OnEnemyDeath(e, ctx, life, t)
	}
}

func dispatchActivityEnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	hooks := actEnemyStatModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyStatModifiers
	}
	for _, sm := range hooks {
		a, d, r, w := sm.EnemyStatDeltas(e)
		atkD += a
		defD += d
		resD += r
		weightD += w
	}
	return
}

func dispatchActivityEnemyAtkDelta(e *enemy) float64 {
	hooks := actEnemyStatModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyStatModifiers
	}
	if len(hooks) == 0 {
		return 0
	}
	a, _, _, _ := dispatchActivityEnemyStatDeltas(e)
	return a
}

func dispatchActivityEnemyDefDelta(e *enemy) float64 {
	hooks := actEnemyStatModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyStatModifiers
	}
	if len(hooks) == 0 {
		return 0
	}
	_, d, _, _ := dispatchActivityEnemyStatDeltas(e)
	return d
}

func dispatchActivityEnemyResDelta(e *enemy) float64 {
	hooks := actEnemyStatModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyStatModifiers
	}
	if len(hooks) == 0 {
		return 0
	}
	_, _, r, _ := dispatchActivityEnemyStatDeltas(e)
	return r
}

func dispatchActivityEnemyWeightDelta(e *enemy) float64 {
	hooks := actEnemyStatModifiers
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyStatModifiers
	}
	if len(hooks) == 0 {
		return 0
	}
	_, _, _, w := dispatchActivityEnemyStatDeltas(e)
	return w
}

func dispatchActivityFilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	hooks := actEnemyTypedDamageHooks
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyTypedDamageHooks
	}
	for _, th := range hooks {
		amount = th.FilterEnemyDamageTyped(e, amount, dmgType, src)
	}
	return amount
}

func dispatchActivityOnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	hooks := actEnemyTypedDamageHooks
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyTypedDamageHooks
	}
	for _, th := range hooks {
		th.OnEnemyDamagedTyped(e, dealt, dmgType, src, t)
	}
}

func dispatchActivityFilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64 {
	hooks := actEnemyElementHooks
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyElementHooks
	}
	for _, eh := range hooks {
		amount = eh.FilterEnemyElementInjury(e, kind, amount, attacker, now)
	}
	return amount
}

func dispatchActivityOnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64) {
	hooks := actEnemyElementHooks
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyElementHooks
	}
	for _, eh := range hooks {
		eh.OnEnemyElementBurst(e, kind, attacker, now)
	}
}

func dispatchActivityEnemyBlockCost(e *enemy) int {
	hooks := actEnemyBlockCosts
	if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyBlockCosts
	}
	for _, bc := range hooks {
		if c := bc.EnemyBlockCost(e); c > 0 {
			return c
		}
	}
	return 0
}

func dispatchActivityOperatorBlockCount(o *operator, cur int) int {
	hooks := actOperatorBlockModifiers
	if o != nil && o.sim != nil && o.sim.actHooks != nil {
		hooks = o.sim.actHooks.operatorBlockModifiers
	}
	for _, bm := range hooks {
		cur = bm.ModifyOperatorBlockCount(o, cur)
	}
	return cur
}

func dispatchActivityOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	hooks := actOperatorExitHooks
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.operatorExitHooks
	}
	for _, eh := range hooks {
		eh.OnOperatorExit(op, reason, ctx, t)
	}
}

func dispatchActivityValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	hooks := actDeployValidators
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.deployValidators
	}
	for _, dv := range hooks {
		dec := dv.ValidateOperatorDeploy(ctx, op, cell, t)
		if dec.RejectReason != "" || dec.ReplaceOp != nil {
			return dec
		}
	}
	return ActivityDeployDecision{}
}

func dispatchActivityOnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64) {
	hooks := actEnemyControlExitHooks
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.enemyControlExitHooks
	} else if e != nil && e.sim != nil && e.sim.actHooks != nil {
		hooks = e.sim.actHooks.enemyControlExitHooks
	}
	for _, ch := range hooks {
		ch.OnEnemyControlExit(e, kind, ctx, t)
	}
}

func dispatchActivityDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	hooks := actDeviceSkillHooks
	if ctx != nil && ctx.actHooks != nil {
		hooks = ctx.actHooks.deviceSkillHooks
	}
	for _, dh := range hooks {
		if dh.OnDeviceSkillUse(ctx, cell, t) {
			return true
		}
	}
	return false
}

func discoverActivityDeviceCells(spec *Spec) [][2]int {
	if spec == nil {
		return nil
	}
	seen := map[[2]int]bool{}
	var out [][2]int
	for _, p := range actDeviceCellsProviders {
		for _, c := range p.InteractiveDeviceCells(spec) {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// Device readiness uses the same live DP and SP seen by OnDeviceSkillUse.
// Record the first usable frame, including openings before any leak or death.
type deviceRule struct{ charge, cost, first float64 }

func (ctx *simCtx) observeDevices(t float64) {
	v := ctx.verdict
	for _, cell := range v.deviceCells {
		if _, ok := v.deviceRules[cell]; ok {
			continue
		}
		var rule deviceRule
		rule.first = t
		if cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID); ok {
			for _, d := range cs.Outsets {
				if d.Cell == cell {
					rule.charge, rule.cost = 40, 10
					if d.SP < rule.charge {
						rule.first = -1
					}
				}
			}
		}
		if cs, ok := getCtxActState[act52CtxState](ctx, act52ID); ok {
			for _, d := range cs.Synths {
				if d.Cell == cell {
					rule.charge, rule.cost = 5, 12
					if d.SP < rule.charge {
						rule.first = -1
					}
				}
			}
		}
		if cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID); ok {
			for _, d := range cs.Traps {
				if d.Cell == cell && d.Key == "trap_002_emp" {
					rule.cost = 10
				}
			}
		}
		if cs, ok := getCtxActState[act2MainCtxState](ctx, act2MainID); ok {
			for _, d := range cs.WeakNodes {
				if d.Cell == cell {
					rule.cost = 10
				}
			}
		}
		if rule.first >= 0 && *ctx.cost >= rule.cost {
			if v.deviceRules == nil {
				v.deviceRules = map[[2]int]deviceRule{}
			}
			v.deviceRules[cell] = rule
		}
	}
}
