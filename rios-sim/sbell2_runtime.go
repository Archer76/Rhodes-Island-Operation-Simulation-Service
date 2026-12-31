package main

import "math"

// --- Sbell2 Runtime ---

// Sbell2Runtime 封装圣聆初雪在主战斗循环中的运行态
type Sbell2Runtime struct {
	Config *Sbell2RuntimeConfig

	// 部署初始化标记
	DeployedInitDone bool

	// 第一天赋积雪生成计时器
	SnowTimer float64

	// S1 瞬发与充能控制
	S1Charges int

	// S2 永续状态
	S2Active bool

	// S3 聚怪吸引计时器
	S3AttractRemaining float64

	// 统计数据
	TotalMagicDamage  float64
	ColdApplications  int
	FreezeTriggers    int
	BlessingTriggered bool
}

func newSbell2Runtime(cfg *Sbell2RuntimeConfig) *Sbell2Runtime {
	rt := &Sbell2Runtime{
		Config: cfg,
	}
	if cfg != nil {
		rt.SnowTimer = cfg.T1Interval
	}
	return rt
}

// TraitBonusDEF 返回未开启技能时的特性防御力加成
func (r *Sbell2Runtime) TraitBonusDEF(skillActive bool, baseDEF float64) float64 {
	if r == nil || r.Config == nil || skillActive {
		return 0
	}
	return baseDEF * r.Config.TraitDef
}

// TraitBonusRES 返回未开启技能时的特性法术抗性加成
func (r *Sbell2Runtime) TraitBonusRES(skillActive bool) float64 {
	if r == nil || r.Config == nil || skillActive {
		return 0
	}
	return r.Config.TraitMagicResistance
}

// CanNormalAttack 判定阵法术师通常不攻击，仅在技能开启期间可攻击
func (r *Sbell2Runtime) CanNormalAttack(skillActive bool) bool {
	if r == nil {
		return true
	}
	// 阵法术师特性：未开技能时不攻击
	return skillActive
}

// OnDamageDealt 模组 Y 特性：范围内敌人越多造成的伤害越高 (最多 5 层，每层 3%)
func (r *Sbell2Runtime) DamageMultiplier(enemiesInRangeCount int) float64 {
	if r == nil || r.Config == nil || r.Config.TraitDamageScale <= 0 {
		return 1.0
	}
	stacks := enemiesInRangeCount
	if stacks > r.Config.TraitMaxValidStackCnt {
		stacks = r.Config.TraitMaxValidStackCnt
	}
	if stacks <= 0 {
		return 1.0
	}
	return 1.0 + float64(stacks)*r.Config.TraitDamageScale
}

// OnTakeDamage 第二天赋受击反击寒冷
func (r *Sbell2Runtime) OnTakeDamage(attacker *enemy, friendly bool) {
	if r == nil || r.Config == nil || !r.Config.T2Unlocked || attacker == nil || !attacker.alive() {
		return
	}
	if r.Config.T2Cold > 0 {
		attacker.applyCold(r.Config.T2Cold, friendly)
		r.ColdApplications++
	}
}

// TriggerBlessingSave 第二天赋致命伤免死满血复活
func (r *Sbell2Runtime) TriggerBlessingSave(op *operator, enemies []*enemy, t float64, verdict *Verdict) bool {
	if r == nil || r.Config == nil || !r.Config.T2Unlocked || r.BlessingTriggered || op == nil {
		return false
	}
	r.BlessingTriggered = true
	op.blessingUsed = true
	op.hp = op.maxHP() * r.Config.T2HpRatio

	// 自身冻结
	if r.Config.T2Freeze > 0 {
		op.freezeTimer = math.Max(op.freezeTimer, r.Config.T2Freeze)
		op.freezeClock.Reset()
	}

	// 范围内的所有敌人施加冻结
	freezeSecs := r.Config.T2C2eFreeze
	if freezeSecs <= 0 {
		freezeSecs = 8.0
	}

	cells := make(map[[2]int]bool, len(op.spec.Range))
	for _, c := range op.spec.Range {
		cells[[2]int{c[0], c[1]}] = true
	}

	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral {
			continue
		}
		cx, cy := e.cell()
		if cells[[2]int{cx, cy}] && !e.spec.Immunities["frozenImmune"] {
			// 直接冻结
			e.freezeTimer = math.Max(e.freezeTimer, freezeSecs)
			e.freezeFriendly = true
			e.freezeClock.Reset()
			r.FreezeTriggers++
		}
	}

	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T:    t,
			Kind: "sbell2_blessing_save",
			Who:  op.spec.Name,
		})
	}
	return true
}

// PRTS 保护目标（冻结状态）: zero slots, no vision, cannot receive
// healing or be manually retreated. SpawnSummon handles owner cleanup.
type iceGoalHandler struct{}

func init()                           { registerOperatorHandler(iceGoalHandler{}) }
func (iceGoalHandler) CharID() string { return iceGoalID }
func (iceGoalHandler) ModifyTauntLevel(o *operator, cur float64) float64 {
	if o.owner != nil && o.owner.spec.Sbell2Source != nil && o.owner.spec.Sbell2Source.IceGoal != nil {
		return cur + float64(o.owner.spec.Sbell2Source.IceGoal.TauntLevel)
	}
	return cur
}

func (c *simCtx) SnowGoal(index int, cell [2]int, create bool) bool {
	owner := (*c.objs)[index]
	for _, op := range *c.ops {
		if op.owner == owner && op.spec.CharID == iceGoalID && op.spec.Cell == cell && op.alive() {
			return true
		}
	}
	if !create {
		return false
	}
	tok := owner.spec.Sbell2Source.IceGoal
	spec := OperatorSpec{CharID: tok.TokenKey, Name: tok.Name, Cell: cell, MaxHP: tok.MaxHP, ATK: tok.ATK, DEF: tok.DEF, RES: tok.RES, BlockCnt: tok.BlockCnt, AttackInterval: tok.AttackInterval}
	dc := EntityDeployContext{Spec: c.spec, T: c.Now(), Ops: c.ops, Sim: c, OnField: c.onField, Verdict: c.verdict}
	goal, err := dc.SpawnSummon(owner, spec, 0, 0)
	if err != nil {
		c.countError = err
		return false
	}
	goal.unhealable = true
	dc.RecordEvent("sbell2_ice_goal", goal.spec.Name)
	return true
}

// --- Sbell2 Sim Tick ---

// sbell2SimTick 驱动圣聆初雪在主战斗循环 sim.go 中的全局逻辑（按 ops 扫描）
func sbell2SimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != sbell2CharID || op.sbell2Runtime == nil {
			continue
		}
		rt := op.sbell2Runtime
		cfg := rt.Config

		if !op.alive() {
			rt.S2Active = false
			continue
		}

		// 1. 部署瞬间（Y 模组 Lv3 first_snow：实际积雪层由 SnowTickFrame 在步 3.5 即时落地，这里保留事件记录）
		if !rt.DeployedInitDone {
			rt.DeployedInitDone = true
			if cfg.T1FirstSnow {
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T:    t,
						Kind: "sbell2_first_snow",
						Who:  op.spec.Name,
					})
				}
			}
		}

		// 2. S1 充能数同步（从通用状态机 SP 同步）
		if cfg.Slot == 1 && op.spec.Skill != nil && cfg.SPCost > 0 {
			maxCharges := cfg.MaxCharge
			if op.spec.Skill.MaxCharge > maxCharges {
				maxCharges = op.spec.Skill.MaxCharge
			}
			if maxCharges < 1 {
				maxCharges = 1
			}
			charges := 0
			for charges < maxCharges && op.spClock.ReadyNumeric(op.sp, float64(charges+1)*float64(cfg.SPCost)) {
				charges++
			}
			rt.S1Charges = charges
		}

		// 3. 技能三持续时间与诱导吸引剩余时长推进
		if op.skillActive && cfg.Slot == 3 {
			if rt.S3AttractRemaining > 0 {
				rt.S3AttractRemaining -= dt
				if rt.S3AttractRemaining < 0 {
					rt.S3AttractRemaining = 0
				}
			}
		} else {
			rt.S3AttractRemaining = 0
		}

		// 4. 技能二持续状态判定
		rt.S2Active = op.skillActive && cfg.Slot == 2
	}
}
