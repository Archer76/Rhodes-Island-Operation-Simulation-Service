package main

import (
	"math"
	"strings"
)

type elemBurstRuntime struct {
	active   bool
	burst    elementBurst
	dotRate  float64
	attacker *operator
}

// initEnemyElement initializes an enemy's EP pool (2000 for BOSS, 1000 otherwise)
// and sets its EP damage resistance from SpawnSpec.
func initEnemyElement(spec SpawnSpec) *elementState {
	maxEP := defaultMaxEP
	if strings.EqualFold(strings.TrimSpace(spec.LevelType), "BOSS") {
		maxEP = leaderMaxEP
	}
	st := newElementState(maxEP)
	st.resist = spec.EpDamageResistance
	return st
}

func (e *enemy) ensureElement() *elementState {
	if e.element == nil {
		e.element = initEnemyElement(e.spec)
	}
	return e.element
}

// applyElementDamage applies elemental damage of kind to this enemy,
// respecting burst cooldown immunity and triggering burst effects when EP hits 0.
func (e *enemy) applyElementDamage(kind elementKind, amount float64, attacker *operator, now float64) bool {
	if e == nil || (attacker != nil && e.civilian) || !e.alive() || e.leaked || e.offMap || e.pendingReborn() {
		return false
	}
	if e.invincible {
		return false
	}
	if e.sim != nil && e.sim.time != nil && *e.sim.time < e.invincibleUntil {
		return false
	}
	if e.invincibleUntil > 0 && now < e.invincibleUntil {
		return false
	}
	if kind < elemSanity || kind > elemAnger || amount <= 0 {
		return false
	}
	if len(registeredActivityBattleHooks) > 0 {
		amount = dispatchActivityFilterEnemyElementInjury(e, kind, amount, attacker, now)
		if amount <= 0 {
			return false
		}
	}
	el := e.ensureElement()
	if el.anyCooling() {
		return false
	}
	if !el.damage(kind, amount) {
		return false
	}
	e.triggerElementBurst(kind, burstOnEnemy[kind], attacker, now)
	return true
}

func (e *enemy) triggerElementBurst(kind elementKind, burst elementBurst, attacker *operator, now float64) {
	if kind < elemSanity || kind > elemAnger {
		return
	}
	el := e.ensureElement()
	el.startBurst(kind, burst.Duration)
	if kind == elemWater && e.sim != nil && e.sim.thumpy != nil {
		thumpyBurst(e.sim.thumpy, e)
	}
	if burst.DefDown != 0 {
		e.elemDefDown += burst.DefDown
	}
	if burst.PalsyStack > 0 {
		e.palsy.add(burst.PalsyStack)
	}
	if burst.PalsyImmune {
		e.palsy.immune = true
		e.palsy.shake = 0
	}
	e.elemBursts[kind] = elemBurstRuntime{
		active:   true,
		burst:    burst,
		dotRate:  burst.Dot,
		attacker: attacker,
	}
	if burst.Direct > 0 {
		dmg := e.resolveBurstDamage(burst.Direct, burst.DirectType)
		e.applyElementBurstHP(dmg, attacker, now)
	}
	if kind == elemWater && e.sim != nil && e.sim.ops != nil {
		for _, op := range *e.sim.ops {
			if op != nil && op.spec.CharID == botanyCharID && op.alive() {
				botanyBurst(op, e)
			}
			if op != nil && op.spec.CharID == clemntID && op.alive() && op.skillActive {
				clemntMark(op, e, now)
			}
		}
	}
	// 塔露拉第二天赋「我即火焰」：在场时，全场任意敌人发生灼燃损伤爆发均开启 5s 足迹窗口
	if kind == elemFire && e.sim != nil && e.sim.ops != nil {
		for _, op := range *e.sim.ops {
			if op != nil && op.alive() && op.spec.CharID == oxiCharID && op.oxiRuntime != nil {
				op.oxiRuntime.RecordEnemyBurningBurst(e.index, now)
			}
		}
	}
	if traceOn {
		trace("ELEMBURST t=%.4f enemy=%s idx=%d kind=%s dur=%.2f direct=%.1f",
			now, e.spec.Name, e.index, elementName(kind), burst.Duration, burst.Direct)
	}
	dispatchActivityOnEnemyElementBurst(e, kind, attacker, now)
}

func (e *enemy) resolveBurstDamage(amount float64, dmgType string) float64 {
	if amount <= 0 {
		return 0
	}
	switch dmgType {
	case "ELEMENT":
		return resolveElementDamage(amount, e.spec.EpResistance)
	case "TRUE":
		return amount
	case "MAGIC", "ARTS", "PHYSICAL":
		return resolveDamage(amount, dmgType, 1.0, e.def(), e.res(), 0)
	default:
		return resolveElementDamage(amount, e.spec.EpResistance)
	}
}

func (e *enemy) applyElementBurstHP(dmg float64, attacker *operator, now float64) float64 {
	if dmg <= 0 || !e.alive() {
		return 0
	}
	dealt := e.takeTyped(dmg, "ELEMENT", attacker, false)
	if dealt > 0 {
		if e.sim != nil && e.sim.verdict != nil {
			e.sim.verdict.DamageDealt += dealt
		}
		if !e.alive() && !e.pendingReborn() {
			e.deathTime = now
			if e.sim != nil && e.sim.verdict != nil {
				e.sim.verdict.Events = append(e.sim.verdict.Events,
					Event{T: now, Kind: "kill", Who: e.spec.Name})
			}
		}
	}
	return dealt
}

// tickElementBurst advances active burst DoTs and burst cooldowns,
// clearing burst-scoped modifiers and restoring all EP when cooldown ends.
func (e *enemy) tickElementBurst(dt, now float64) {
	if e == nil || e.element == nil || dt <= 0 {
		return
	}
	if e.alive() && !e.leaked && !e.offMap && !e.pendingReborn() {
		for k := 1; k <= numElements; k++ {
			b := e.elemBursts[k]
			if !b.active || b.dotRate <= 0 {
				continue
			}
			rem := e.element.cool[k]
			activeDt := math.Min(dt, rem)
			if activeDt <= 0 {
				continue
			}
			rawDot := b.dotRate * activeDt
			dotType := b.burst.DotType
			if b.burst.DotIsTrue {
				dotType = "TRUE"
			}
			dmg := e.resolveBurstDamage(rawDot, dotType)
			e.applyElementBurstHP(dmg, b.attacker, now)
			if !e.alive() || e.pendingReborn() {
				break
			}
		}
	}
	if e.element.cool[elemWater] > 0 && e.sim != nil && e.sim.ops != nil {
		dt *= 1 + botanyRecovery(e)
	}
	done := e.element.tick(dt)
	if len(done) > 0 {
		for _, k := range done {
			e.elemBursts[k] = elemBurstRuntime{}
		}
		immune := false
		for k := 1; k <= numElements; k++ {
			if e.elemBursts[k].active && e.elemBursts[k].burst.PalsyImmune {
				immune = true
				break
			}
		}
		e.palsy.immune = immune
		if !e.element.anyCooling() {
			e.element.reset(e.element.max)
		}
	}
}

// onEnemyElementAbility advances DotGrowth (capped by DotCap) on active bursts
// when the enemy executes an attack or ability.
func (e *enemy) onEnemyElementAbility() {
	if e == nil {
		return
	}
	for k := 1; k <= numElements; k++ {
		b := &e.elemBursts[k]
		if !b.active || b.burst.DotGrowth <= 0 {
			continue
		}
		b.dotRate += b.burst.DotGrowth
		if b.burst.DotCap > 0 && b.dotRate > b.burst.DotCap {
			b.dotRate = b.burst.DotCap
		}
	}
}

func (e *enemy) def() float64 {
	if e == nil {
		return 0
	}
	d := e.spec.DEF + e.act56DefDelta() - e.elemDefDown
	if ad := dispatchActivityEnemyDefDelta(e); ad != 0 {
		d += ad
	}
	if e.sim != nil && e.sim.ops != nil {
		mulDelta, flatDelta := 0.0, 0.0
		for _, op := range *e.sim.ops {
			if op == nil || !op.alive() {
				continue
			}
			if h, ok := operatorHandlerFor(op.spec.CharID).(EnemyDefDebuffHook); ok {
				m, f := h.EnemyDefModifierFor(op, e.index)
				mulDelta += m
				flatDelta += f
			}
		}
		if flatDelta != 0 {
			d += flatDelta
		}
		if mulDelta != 0 {
			d *= math.Max(0.0, 1.0+mulDelta)
		}
	}
	return math.Max(0.0, d)
}

func (e *enemy) atk() float64 {
	if e == nil {
		return 0
	}
	base := e.spec.ATK + e.act56AtkDelta()
	if ad := dispatchActivityEnemyAtkDelta(e); ad != 0 {
		base += ad
	}
	return math.Max(0.0, base*e.act56AtkMul()*e.act55AtkMul()*e.elemAtkMultiplier())
}

func (e *enemy) elemAtkMultiplier() float64 {
	mult := 1.0
	for k := 1; k <= numElements; k++ {
		b := e.elemBursts[k]
		if !b.active || b.burst.WeakPct <= 0 {
			continue
		}
		ratio := 1.0
		if b.burst.Duration > 0 && e.element != nil {
			ratio = math.Max(0.0, math.Min(1.0, e.element.cool[k]/b.burst.Duration))
		}
		weak := (b.burst.WeakPct * 0.01) * ratio
		mult *= math.Max(0.0, 1.0-weak)
	}
	return mult
}

func (e *enemy) elemResDown() float64 {
	down := 0.0
	for k := 1; k <= numElements; k++ {
		if e.elemBursts[k].active {
			down += e.elemBursts[k].burst.ResDown
		}
	}
	return down
}

func (e *enemy) elemAspdBonus() float64 {
	bonus := 0.0
	for k := 1; k <= numElements; k++ {
		if e.elemBursts[k].active {
			bonus += e.elemBursts[k].burst.AspdUp
		}
	}
	return bonus
}

// ---- H8: 干员侧元素损伤与爆发（复用 element.go::burstOnOperator 权威爆发参数表） ----

func (o *operator) ensureElement() *elementState {
	if o.element == nil {
		o.element = newElementState(defaultMaxEP)
	}
	return o.element
}

func (o *operator) applyElementDamage(kind elementKind, amount float64, now float64) bool {
	if o == nil || !o.alive() || kind < elemSanity || kind > elemAnger || amount <= 0 {
		return false
	}
	if o.spec.CharID == thumpyID {
		if r, ok := getOperatorState[thumpyRuntime](o); ok && r.t1 != nil {
			amount *= r.t1["ep_damage_scale"]
		}
	}
	if em, ok := operatorHandlerFor(o.spec.CharID).(OperatorElementDamageModifier); ok {
		amount = em.ModifyIncomingElementDamage(o, kind, amount)
		if amount <= 0 {
			return false
		}
	}
	el := o.ensureElement()
	if el.anyCooling() {
		return false
	}
	if !el.damage(kind, amount) {
		return false
	}
	burst := burstOnOperator[kind]
	if burst.Duration <= 0 {
		burst = burstOnEnemy[kind]
	}
	el.startBurst(kind, burst.Duration)
	if burst.ResDown != 0 {
		o.elemResDown += burst.ResDown
	}
	if burst.DefDown != 0 {
		o.elemDefDown += burst.DefDown
	}
	o.elemBursts[kind] = elemBurstRuntime{
		active:  true,
		burst:   burst,
		dotRate: burst.Dot,
	}
	if burst.Direct > 0 {
		dmgType := burst.DirectType
		if dmgType == "" {
			dmgType = "MAGIC"
		}
		var dmg float64
		switch dmgType {
		case "TRUE", "ELEMENT":
			dmg = burst.Direct
		default:
			dmg = resolveDamage(burst.Direct, dmgType, 1.0, o.defense(), o.res(), 0)
		}
		o.takeWithMeta(dmg, dmgType, nil, 0)
	}
	return true
}

func (o *operator) hasElementBurst() bool {
	if o == nil {
		return false
	}
	for k := 1; k <= numElements; k++ {
		if o.elemBursts[k].active {
			return true
		}
	}
	return false
}

func (o *operator) hasElementBurstKind(kind elementKind) bool {
	if o == nil || kind < elemSanity || kind > elemAnger {
		return false
	}
	return o.elemBursts[kind].active
}

func (o *operator) elemAspdBonus() float64 {
	if o == nil || o.element == nil {
		return 0
	}
	bonus := 0.0
	for k := 1; k <= numElements; k++ {
		if o.elemBursts[k].active {
			bonus += o.elemBursts[k].burst.AspdUp
		}
	}
	return bonus
}

func (o *operator) onOperatorElementAttack() {
	if o == nil || o.element == nil {
		return
	}
	for k := 1; k <= numElements; k++ {
		b := &o.elemBursts[k]
		if !b.active || b.burst.DotGrowth <= 0 {
			continue
		}
		b.dotRate += b.burst.DotGrowth
		if b.burst.DotCap > 0 && b.dotRate > b.burst.DotCap {
			b.dotRate = b.burst.DotCap
		}
	}
}

func (o *operator) tickElementBurst(dt, now float64) {
	if o == nil || o.element == nil || dt <= 0 {
		return
	}
	if o.alive() {
		for k := 1; k <= numElements; k++ {
			b := o.elemBursts[k]
			if !b.active || b.dotRate <= 0 {
				continue
			}
			rem := o.element.cool[k]
			activeDt := math.Min(dt, rem)
			if activeDt <= 0 {
				continue
			}
			rawDot := b.dotRate * activeDt
			dotType := b.burst.DotType
			if b.burst.DotIsTrue {
				dotType = "TRUE"
			}
			if dotType == "" {
				dotType = "TRUE"
			}
			dmg := rawDot
			if dotType == "PHYSICAL" || dotType == "MAGIC" {
				dmg = resolveDamage(rawDot, dotType, 1.0, o.defense(), o.res(), 0)
			}
			o.takeWithMeta(dmg, dotType, nil, 0)
			if !o.alive() {
				break
			}
		}
	}
	done := o.element.tick(dt)
	if len(done) > 0 {
		for _, k := range done {
			b := o.elemBursts[k]
			if b.active {
				if b.burst.ResDown != 0 {
					o.elemResDown = math.Max(0, o.elemResDown-b.burst.ResDown)
				}
				if b.burst.DefDown != 0 {
					o.elemDefDown = math.Max(0, o.elemDefDown-b.burst.DefDown)
				}
			}
			o.elemBursts[k] = elemBurstRuntime{}
		}
		if !o.element.anyCooling() {
			o.element.reset(o.element.max)
		}
	}
}
