package main

import (
	"maps"
	"math"
	"sort"
)

// For enemy_1533_stmkgt, a skill can bind movement and another effect can
// independently prevent damage. In particular the post-rebirth shield can
// outlast the opening air strike.
type steamKnightRuntime struct {
	cfg                                       steamKnightConfig
	boostReady, boostEnd, rebornEnd           float64
	slashTarget                               *operator
	slashStart                                float64
	struck, pendingBomb                       bool
	aimEnd, landAt                            float64
	strikes                                   []steamStrike
	saved                                     map[string]bool
	palsyImmune                               bool
	originalUnblockable, originalUntargetable bool
}
type steamStrike struct {
	center [2]float64
	hits   int
	next   float64
}

func newSteamKnight(e *enemy, c steamKnightConfig) *victoriaEnemyState {
	// Never mutate shared stats or the template of the next simulation.
	e.spec.Immunities = maps.Clone(e.spec.Immunities)
	k := &steamKnightRuntime{cfg: c, boostReady: e.spec.Time + c.BoostInitial, originalUnblockable: e.spec.Unblockable, originalUntargetable: e.targetFree&tfUntargetable != 0, palsyImmune: e.palsy.immune}
	return &victoriaEnemyState{Kind: "stmkgt", Phase: 1, BornWeak: true, HeroBombNextThr: 1 - c.Threshold[0], Knight: k}
}

func steamEvent(ctx *simCtx, t float64, kind, who string) {
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: kind, Who: who})
	}
}

func (k *steamKnightRuntime) syncControl(e *enemy, st *victoriaEnemyState, t float64) {
	airborne := st.HeroBombing
	immune := st.BoostActive || airborne || st.Reborn
	if immune && k.saved == nil {
		k.saved = victoriaCh11GrantTempImmunities(e, []string{"stunImmune", "frozenImmune"})
		e.stunTimer = 0
		e.freezeTimer = 0
		e.freezeClock.Reset()
		e.frozenLatched = false
	} else if !immune && k.saved != nil {
		victoriaCh11RestoreImmunities(e, k.saved)
		k.saved = nil
	}
	e.palsy.immune = k.palsyImmune || airborne
	e.invincible = airborne || st.Reborn
	e.spec.IsFlying = airborne
	e.spec.Unblockable = k.originalUnblockable || airborne || st.Reborn
	e.routePaused = airborne || st.Reborn || k.slashTarget != nil
	if e.invincible || t < e.invincibleUntil {
		e.targetFree |= tfUntargetable
	} else if !k.originalUntargetable {
		e.targetFree &^= tfUntargetable
	}
}

func (k *steamKnightRuntime) rebirth(e *enemy, st *victoriaEnemyState, t float64) {
	st.Phase = 2
	st.Reborn = true
	st.BoostActive = false
	st.ZantetsuSP = 0
	k.slashTarget = nil
	k.pendingBomb = false
	k.rebornEnd = t + k.cfg.RebornDuration
	e.hp = 1
	e.attackTimer = 0
	e.attackClock.Reset()
	releaseEnemyBlock(e)
	k.syncControl(e, st, t)
	steamEvent(e.sim, t, "stmkgt_rebirth", e.spec.Name)
}

func (k *steamKnightRuntime) ascend(e *enemy, st *victoriaEnemyState, t float64) {
	if k.slashTarget != nil {
		k.pendingBomb = true
		return
	}
	k.pendingBomb = false
	st.HeroBombing = true
	k.aimEnd = t + k.cfg.Aim[st.Phase-1]
	k.landAt = k.aimEnd + 5.5
	k.strikes = nil
	st.HeroBombNextThr = 0
	releaseEnemyBlock(e)
	k.syncControl(e, st, t)
	steamEvent(e.sim, t, "stmkgt_herobomb_ascend", e.spec.Name)
}

func (k *steamKnightRuntime) lock(ctx *simCtx, e *enemy, phase int, t float64) {
	if ctx.ops == nil {
		return
	}
	var targets []*operator
	occupied := map[[2]int]bool{}
	for _, op := range *ctx.ops {
		if op == nil || !op.alive() {
			continue
		}
		occupied[mrOpCell(op)] = true
		if CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			targets = append(targets, op)
		}
	}
	sort.SliceStable(targets, func(i, j int) bool {
		a, b := targets[i], targets[j]
		if a.maxHP() != b.maxHP() {
			return a.maxHP() > b.maxHP()
		}
		return higherEnemyPriority(a, b)
	})
	for _, op := range targets[:min(phase, len(targets))] {
		k.strikes = append(k.strikes, steamStrike{center: op.cell, next: k.aimEnd + 0.5})
		steamEvent(ctx, t, "stmkgt_herobomb_lock", op.spec.Name)
		if k.cfg.Hard[phase-1] && ctx.h11 != nil {
			cell := mrOpCell(op)
			for x := cell[0] - 1; x <= cell[0]+1; x++ {
				for y := cell[1] - 1; y <= cell[1]+1; y++ {
					c := [2]int{x, y}
					if !occupied[c] {
						ctx.h11.sealed[c] = true
					}
				}
			}
		}
	}
}

func (mainVictoriaBattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	if ctx != nil && ctx.h11 != nil {
		if ctx.h11.sealed[cell] {
			return ActivityDeployDecision{RejectReason: "誓死封印的地面"}
		}
		for _, l := range ctx.h11.larvas {
			if l.unit.alive() && l.branch.Cell == cell {
				return ActivityDeployDecision{RejectReason: "汲营枯枝占用地块"}
			}
		}
	}
	return ActivityDeployDecision{}
}

func (k *steamKnightRuntime) tickBomb(ctx *simCtx, e *enemy, st *victoriaEnemyState, t float64) {
	if t+1e-9 < k.aimEnd {
		return
	}
	if k.strikes == nil {
		k.strikes = []steamStrike{}
		k.lock(ctx, e, st.Phase, t)
	}
	for i := range k.strikes {
		s := &k.strikes[i]
		for s.hits < 8 && s.next <= math.Min(t, k.landAt)+1e-9 {
			s.next += 0.5
			op := victoriaCh11PickHighestHPRatioIn3x3(ctx, e, s.center, t)
			if op == nil {
				continue
			}
			victoriaCh11ApplyOpDamage(ctx, op, e.atk()*k.cfg.BombScale[st.Phase-1], "MAGIC", t)
			s.hits++
			steamEvent(ctx, t, "stmkgt_herobomb_hit", op.spec.Name)
		}
	}
	if t+1e-9 >= k.landAt {
		st.HeroBombing = false
		if st.Phase == 2 {
			st.HeroBombNextThr = e.hp/e.spec.HP - k.cfg.Threshold[1]
		}
		k.syncControl(e, st, t)
		steamEvent(ctx, t, "stmkgt_herobomb_land", e.spec.Name)
	}
}

func (k *steamKnightRuntime) attack(e *enemy, st *victoriaEnemyState, op *operator, t float64) bool {
	if e.routePaused {
		return true
	}
	if st.ZantetsuSP < k.cfg.SlashSP {
		st.ZantetsuSP++
		return false
	}
	st.ZantetsuSP = 0
	k.slashTarget = op
	k.slashStart = t
	k.struck = false
	k.syncControl(e, st, t)
	steamEvent(e.sim, t, "stmkgt_zantetsuken_start", op.spec.Name)
	return true
}

func (k *steamKnightRuntime) tick(ctx *simCtx, e *enemy, st *victoriaEnemyState, t float64) {
	if e.leaked {
		return
	}
	if st.Reborn {
		if t+1e-9 >= k.rebornEnd {
			st.Reborn = false
			e.hp = e.spec.HP
			e.invincibleUntil = t + k.cfg.Invulnerable
			st.BornWeak = false
			st.BoostActive = true
			st.BoostPermanent = true
			steamEvent(ctx, t, "stmkgt_p2_enter", e.spec.Name)
			k.ascend(e, st, t)
		}
		return
	}
	if st.Phase == 1 && st.BoostActive && t+1e-9 >= k.boostEnd {
		st.BoostActive = false
		k.syncControl(e, st, t)
		steamEvent(ctx, t, "stmkgt_boost_end", e.spec.Name)
	}
	if st.HeroBombing {
		k.tickBomb(ctx, e, st, t)
		return
	}
	if !k.originalUntargetable && t >= e.invincibleUntil && e.invincibleUntil > 0 {
		e.targetFree &^= tfUntargetable
	}
	if op := k.slashTarget; op != nil {
		if !k.struck && t-k.slashStart >= 4.5-1e-9 {
			k.struck = true
			for i := 0; i < k.cfg.SlashHits && op.alive(); i++ {
				victoriaCh11ApplyOpDamage(ctx, op, e.atk()*k.cfg.SlashScale, "PHYSICAL", t)
				steamEvent(ctx, t, "stmkgt_zantetsuken_hit", op.spec.Name)
			}
		}
		if t-k.slashStart >= k.cfg.SlashDuration-1e-9 {
			k.slashTarget = nil
			if k.pendingBomb {
				k.ascend(e, st, t)
			} else {
				k.syncControl(e, st, t)
			}
		}
		return
	}
	if st.Phase == 1 && !st.BoostActive && !e.offMap && t+1e-9 >= k.boostReady && !victoriaCh11EnemyHardControlled(e) {
		st.BornWeak = false
		st.BoostActive = true
		k.boostReady = t + k.cfg.BoostCD
		k.boostEnd = t + k.cfg.BoostDuration
		k.syncControl(e, st, t)
		steamEvent(ctx, t, "stmkgt_boost", e.spec.Name)
	}
}
