package main

import "rios-sim/mechanisms"

// OperatorHandler 是单干员专属机制的统一注册接口。
// 通过基础接口 + 可选能力接口（类似 mech.Mechanism）收口规格装配、缺口门禁、
// 技能范围、运行期生命周期与面板/攻防钩子，避免在公共层按 CharID 硬编码分支。
type OperatorHandler interface {
	CharID() string
}

// SpecBuilder 负责在 buildOperatorOutWithInputs 中装配单干员的 *SourceSpec（含可选范围附着）。
type SpecBuilder interface {
	OperatorHandler
	BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error
}

// BuildGapCollector 在 buildOperatorOutWithInputs 阶段接管单干员的规格缺口审计。
// 当干员的专属 SourceSpec 已由主循环完整消费（ConsumerImplemented == true）时，返回 (gaps, true)
// 以替代通用的 operatorMechanismGapsWithInputs 黑板扫描；返回 (nil, false) 时回退至通用扫描。
type BuildGapCollector interface {
	OperatorHandler
	BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) (gaps []mechanisms.Gap, handled bool)
}

// ConsumedGapFilter 在通用 operatorMechanismGapsWithInputs 扫描后，剔除已由该干员专属消费器
// 闭环处理的缺口条目，避免在公共层按 CharID 硬编码过滤分支。
type ConsumedGapFilter interface {
	OperatorHandler
	FilterConsumedGaps(module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap
}

// GapCollector 负责在 specMechanismGaps 中收集单干员的专属剩余缺口。
type GapCollector interface {
	OperatorHandler
	RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap
}

// SpecGapCollector 在完整 Spec 上下文（含 Deploys 与 SkillUses）中收集单干员专属缺口。
type SpecGapCollector interface {
	OperatorHandler
	RemainingGapsForSpec(spec *Spec, op OperatorSpec, instance int) []mechanisms.Gap
}

// SkillRanger 负责在运行期覆盖干员的技能目标选取范围。
type SkillRanger interface {
	OperatorHandler
	TargetRange(o *operator) ([][2]int, bool)
}

// Ticker 负责在主循环阶段 5.6 推进单干员的逐帧运行态。
type Ticker interface {
	OperatorHandler
	Tick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict)
}

// DamageTypeOverride 覆盖干员当前的伤害类型。
type DamageTypeOverride interface {
	OperatorHandler
	DamageType(o *operator) (string, bool)
}

// MaxTargetOverride 覆盖干员当前的最大攻击目标数。
type MaxTargetOverride interface {
	OperatorHandler
	MaxTarget(o *operator) (int, bool)
}

// AtkScaleOverride 覆盖干员当前的攻击倍率。
type AtkScaleOverride interface {
	OperatorHandler
	AtkScale(o *operator) (float64, bool)
}

// HitCountOverride 覆盖干员当前的单次攻击段数。
type HitCountOverride interface {
	OperatorHandler
	HitCount(o *operator) (int, bool)
}

// SkillActivator 在通用 activate() 时执行干员专属开技逻辑。
type SkillActivator interface {
	OperatorHandler
	OnSkillActivate(op *operator, t float64, passive bool, verdict *Verdict)
}

// SkillDeactivator 在通用 deactivate() 时执行干员专属收技清理逻辑。
type SkillDeactivator interface {
	OperatorHandler
	OnSkillDeactivate(op *operator)
}

// MaxHPModifier 修正干员当前的生命上限。
type MaxHPModifier interface {
	OperatorHandler
	ModifyMaxHP(o *operator, cur float64) float64
}

// ATKModifier 修正干员当前的攻击力。
type ATKModifier interface {
	OperatorHandler
	ModifyATK(o *operator, cur float64) float64
}

// DEFModifier 修正干员当前的防御力。
type DEFModifier interface {
	OperatorHandler
	ModifyDEF(o *operator, cur float64) float64
}

// RESModifier 修正干员当前的法术抗性。
type RESModifier interface {
	OperatorHandler
	ModifyRES(o *operator, cur float64) float64
}

// TauntLevelModifier 修正干员当前的嘲讽等级。
type TauntLevelModifier interface {
	OperatorHandler
	ModifyTauntLevel(o *operator, cur float64) float64
}

// Deployer 在干员部署成功时初始化干员专属运行态与环境交互。
type Deployer interface {
	OperatorHandler
	OnDeploy(op *operator, spec *Spec, t float64, verdict *Verdict) error
}

// HitEnemyHook 在干员攻击命中敌人并造成有效伤害（dealt > 0）后触发。
type HitEnemyHook interface {
	OperatorHandler
	OnHitEnemy(op *operator, target *enemy, dealt, t float64, enemies []*enemy, verdict *Verdict)
}

// DodgeOverride 覆盖干员当前的闪避率。
type DodgeOverride interface {
	OperatorHandler
	DodgeVs(o *operator, damageType string) (float64, bool)
}

// IntervalModifier 修正干员当前的攻击间隔。
type IntervalModifier interface {
	OperatorHandler
	ModifyInterval(o *operator, cur float64) float64
}

// BaseAttackTimeModifier 修正干员在攻速折算前的基础攻击间隔。
type BaseAttackTimeModifier interface {
	OperatorHandler
	ModifyBaseAttackTime(o *operator, base float64) float64
}

// EntityDeployer 在处理 EntityDeploys 请求时由归属干员的可选处理器拦截执行。
// 返回 handled=true 表示已由干员专属逻辑接管处理；返回 handled=false 且 err==nil 时回退至通用召唤物部署框架。
type EntityDeployer interface {
	OperatorHandler
	OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (handled bool, err error)
}

// ExitHook 在干员或召唤物离场（撤退或阵亡）时触发一次专属离场清理逻辑。
type ExitHook interface {
	OperatorHandler
	OnExit(op *operator, t float64, verdict *Verdict)
}

var (
	operatorHandlers           = map[string]OperatorHandler{}
	operatorTickers            []Ticker
	operatorCostGenerators     []OperatorCostGenerator
	operatorAllyTauntProviders []AllyTauntLevelProvider
	operatorEnemyDamagedHooks  []EnemyDamagedHook
)

func registerOperatorHandler(h OperatorHandler) {
	if h == nil || h.CharID() == "" {
		return
	}
	operatorHandlers[h.CharID()] = h
	if tk, ok := h.(Ticker); ok {
		operatorTickers = append(operatorTickers, tk)
	}
	if cg, ok := h.(OperatorCostGenerator); ok {
		operatorCostGenerators = append(operatorCostGenerators, cg)
	}
	if tp, ok := h.(AllyTauntLevelProvider); ok {
		operatorAllyTauntProviders = append(operatorAllyTauntProviders, tp)
	}
	if dh, ok := h.(EnemyDamagedHook); ok {
		operatorEnemyDamagedHooks = append(operatorEnemyDamagedHooks, dh)
	}
}

func operatorHandlerFor(charID string) OperatorHandler {
	return operatorHandlers[charID]
}
