package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"sort"
)

// H11-4 overrides the database's level-1 Boost and rebirth speed. Use the
// stage's board, independent of the difficulty passed to the CLI.
const steamKnightID = "enemy_1533_stmkgt"
const larvaID = "trap_086_larva"

type steamKnightConfig struct {
	WeakSpeed, WeakASPD                                                                         float64
	BoostInitial, BoostCD, BoostDuration, BoostSpeed, BoostASPD, BoostResistance                float64
	RebornDuration, Invulnerable, RebornSpeed, RebornASPD, RebornResistance, DefDelta, ResDelta float64
	heroBombConfig
	Threshold                 [2]float64
	SlashSP, SlashHits        int
	SlashDuration, SlashScale float64
}

type heroBombConfig struct {
	Aim, BombScale [2]float64
	Hard           [2]bool
}

// The numeric field is zero for BOTH string booleans. Merge each phase
// key by key, retaining database defaults for partial stage overrides.
func (b *heroBombConfig) apply(s h11Skill) error {
	i := 0
	if s.PrefabKey == "HeroBomb[second_state]" {
		i = 1
	}
	for _, v := range s.Blackboard {
		switch v.Key {
		case "mark_duration":
			b.Aim[i] = v.Value
		case "atk_scale":
			b.BombScale[i] = v.Value
		case "is_hard_level":
			switch v.ValueStr {
			case "true":
				b.Hard[i] = true
			case "false":
				b.Hard[i] = false
			default:
				return fmt.Errorf("%s: invalid is_hard_level %q", s.PrefabKey, v.ValueStr)
			}
		default:
			return fmt.Errorf("%s: unknown key %s", s.PrefabKey, v.Key)
		}
	}
	return nil
}

type ch11Pollution struct {
	Low, High float64
}

type ch11Branch struct {
	Cell      [2]int
	Pollution ch11Pollution
	Child     SpawnSpec
}

type h11Config struct {
	Knight                 steamKnightConfig
	Branches               []ch11Branch
	Highlands              [][2]int
	Warrior, Tank, Apostle ch11Pollution
	TankInitial            int
}

type h11Value struct {
	Key      string
	Value    float64
	ValueStr string
}

type h11Skill struct {
	PrefabKey              string
	Cooldown, InitCooldown float64
	SpCost                 int
	Blackboard             []h11Value
}

func (s h11Skill) numbers() map[string]float64 {
	out := make(map[string]float64)
	for _, b := range s.Blackboard {
		out[b.Key] = b.Value
	}
	return out
}

func h11Skills(es *EnemyStats) ([]h11Skill, error) {
	var skills []h11Skill
	if err := json.Unmarshal(mustJSON(es.Skills), &skills); err != nil {
		return nil, err
	}
	return skills, nil
}

type victoriaRef struct {
	ID              string
	Level           int
	OverwrittenData struct {
		TalentBlackboard []h11Value
		Skills           []h11Skill
	}
}

func buildHeroBombConfig(ref victoriaRef, lib *EnemyLibrary) (*heroBombConfig, error) {
	var cfg heroBombConfig
	for _, level := range []int{0, ref.Level} {
		es, err := lib.At(ref.ID, level)
		if err != nil {
			return nil, err
		}
		skills, err := h11Skills(es)
		if err != nil {
			return nil, err
		}
		for _, s := range skills {
			if s.PrefabKey == "HeroBomb[first_state]" || s.PrefabKey == "HeroBomb[second_state]" {
				if err := cfg.apply(s); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, s := range ref.OverwrittenData.Skills {
		if s.PrefabKey == "HeroBomb[first_state]" || s.PrefabKey == "HeroBomb[second_state]" {
			if err := cfg.apply(s); err != nil {
				return nil, err
			}
		}
	}
	return &cfg, nil
}

func (cfg *h11Config) missing() string {
	if cfg == nil {
		return "level config"
	}
	if len(cfg.Branches) != 4 || len(cfg.Highlands) == 0 {
		return "larva branches or highland tiles"
	}
	for _, br := range cfg.Branches {
		if br.Child.EnemyID != victoriaCh11Nhapos || br.Child.HP <= 0 || len(br.Child.Legs) == 0 || br.Pollution.Low <= 0 || br.Pollution.High <= 0 {
			return "larva branch"
		}
	}
	for _, p := range []ch11Pollution{cfg.Apostle, cfg.Warrior, cfg.Tank} {
		if p.Low <= 0 || p.High <= 0 {
			return "pollution"
		}
	}
	k := cfg.Knight
	if k.SlashSP <= 0 || k.SlashHits <= 0 || cfg.TankInitial <= 0 {
		return "skill charges"
	}
	for _, v := range []float64{-k.WeakSpeed, -k.WeakASPD, k.BoostInitial, k.BoostCD, k.BoostDuration, k.BoostSpeed, k.BoostASPD, k.BoostResistance, k.RebornDuration, k.Invulnerable, k.RebornSpeed, k.RebornASPD, k.RebornResistance, -k.DefDelta, -k.ResDelta, k.Threshold[0], k.Threshold[1], k.Aim[0], k.Aim[1], k.BombScale[0], k.BombScale[1], k.SlashDuration, k.SlashScale} {
		if v <= 0 || math.IsNaN(v) {
			return "knight blackboard"
		}
	}
	return ""
}

// These are targetable, stationary enemy devices. Their own destruction is
// not a scheduled kill. The branch child, once spawned, must be defeated.
type h11Larva struct {
	branch   ch11Branch
	unit     *enemy
	released bool
	pulse    float64
}

type h11Battle struct {
	cfg          *h11Config
	high, sealed map[[2]int]bool
	larvas       []*h11Larva
}

func (ctx *simCtx) initH11(cfg *h11Config) {
	h := &h11Battle{cfg: cfg, sealed: make(map[[2]int]bool), high: make(map[[2]int]bool)}
	ctx.h11 = h
	for _, c := range cfg.Highlands {
		h.high[c] = true
	}
	for _, br := range cfg.Branches {
		pos := [2]float64{float64(br.Cell[0]), float64(br.Cell[1])}
		// Lv.1 汲营枯枝 (PRTS). stage enemy attribute runes do not modify traps.
		sp := SpawnSpec{EnemyID: larvaID, Name: "汲营枯枝", HP: 40000, ATK: 250, RES: 10, TauntLevel: -1, Unblockable: true, SkillAtkNoNormal: true,
			Legs: []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}}
		e := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
		ctx.nextEnemyIndex++
		l := &h11Larva{branch: br, unit: e}
		h.larvas = append(h.larvas, l)
		*ctx.enemies = append(*ctx.enemies, e)
	}
}

func (h *h11Battle) tickLarvas(ctx *simCtx, dt, t float64) {
	if ctx.ops == nil {
		return
	}
	for _, l := range h.larvas {
		e := l.unit
		if l.released || !e.alive() || e.hp > e.spec.HP*0.5 {
			continue
		}
		l.pulse += dt
		for l.pulse >= 4-1e-9 {
			l.pulse -= 4
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDist(op.cell, e.position) <= 1.1+1e-9 {
					op.applyElementDamage(elemDark, e.spec.ATK, t)
				}
			}
		}
	}
}

func (h *h11Battle) releaseLarvas(ctx *simCtx, scheduledDone bool, t float64) {
	if scheduledDone {
		for _, e := range *ctx.enemies {
			if e.index < len(ctx.spec.Spawns) && !e.leaked && (e.alive() || e.pendingReborn()) {
				scheduledDone = false
				break
			}
		}
	}
	for _, l := range h.larvas {
		if l.released || (!scheduledDone && l.unit.alive()) {
			continue
		}
		l.released = true
		l.unit.hp = 0
		l.unit.costAwarded = true
		sp := l.branch.Child
		sp.Time = t
		child := newEnemy(sp, ctx.nextEnemyIndex, l.unit.position, ctx)
		ctx.nextEnemyIndex++
		*ctx.enemies = append(*ctx.enemies, child)
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "ch11_larva_release", Who: child.spec.Name})
		}
		ctx.Trace("LARVA t=%.4f idx=%d pos=%v hp=%.1f end=%t", t, child.index, child.position, child.hp, scheduledDone)
	}
}

func ch11Highland(ctx *simCtx, op *operator) bool {
	if ctx != nil && ctx.h11 != nil {
		return ctx.h11.high[mrOpCell(op)]
	}
	return op.spec.BlockCnt <= 0
}

func (h *h11Battle) larvaExposure(cell [2]float64, dt float64) (low, high float64) {
	for _, l := range h.larvas {
		if l.released || !l.unit.alive() || victoriaDist(cell, l.unit.position) > 1.1+1e-9 {
			continue
		}
		low = math.Max(low, l.branch.Pollution.Low*dt)
		high = math.Max(high, l.branch.Pollution.High*dt)
	}
	return
}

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

func buildH11Config(st *Stage, raw map[string]json.RawMessage) (*h11Config, error) {
	lib, err := LoadEnemyLibrary()
	if err != nil {
		return nil, err
	}
	cfg := &h11Config{}
	var refs []victoriaRef
	if err = json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		return nil, err
	}
	muls := ParseRuneMuls(st.Runes, st.Difficulty)
	var child *EnemyStats
	for _, ref := range refs {
		if ref.ID != steamKnightID && ref.ID != victoriaCh11Nhapos && ref.ID != victoriaCh11Nhtank2 && ref.ID != victoriaCh11Nhpbr2 {
			continue
		}
		es, err := lib.At(ref.ID, ref.Level)
		if err != nil {
			return nil, err
		}
		es, _ = ApplyBBMuls(ApplyAttrMuls(es, muls), muls)
		b := es.TalentBlackboard
		switch ref.ID {
		case victoriaCh11Nhapos:
			child = es
			cfg.Apostle = ch11Pollution{bbFloat(b, "PollutedArea.Polluted_damage_low"), bbFloat(b, "PollutedArea.Polluted_damage_high")}
		case victoriaCh11Nhpbr2:
			cfg.Warrior = ch11Pollution{bbFloat(b, "PollutedDie.polluted_damage_low"), bbFloat(b, "PollutedDie.polluted_damage_high")}
		case victoriaCh11Nhtank2:
			cfg.TankInitial = int(bbFloat(b, "Empty.sp"))
			skills, err := h11Skills(es)
			if err != nil {
				return nil, err
			}
			for _, s := range skills {
				if s.PrefabKey == "PollutedRangedAtk" {
					n := s.numbers()
					cfg.Tank = ch11Pollution{n["polluted_damage_low"], n["polluted_damage_high"]}
				}
			}
		case steamKnightID:
			// Level 1 only lists Boost. Retain the other skills from level 0.
			base, err := lib.At(ref.ID, 0)
			if err != nil {
				return nil, err
			}
			skills, err := h11Skills(base)
			if err != nil {
				return nil, err
			}
			lvl, err := h11Skills(es)
			if err != nil {
				return nil, err
			}
			k := &cfg.Knight
			k.WeakSpeed = bbFloat(b, "BornWeak.move_speed")
			k.WeakASPD = bbFloat(b, "BornWeak.attack_speed")
			k.RebornDuration = bbFloat(b, "reborn.duration")
			k.Invulnerable = bbFloat(b, "reborn.stmkgt_t_state_2[reborn_invincible].duration")
			k.RebornSpeed = bbFloat(b, "reborn.move_speed")
			k.RebornASPD = bbFloat(b, "reborn.attack_speed")
			k.RebornResistance = bbFloat(b, "reborn.damage_resistance")
			k.DefDelta = bbFloat(b, "reborn.def")
			k.ResDelta = bbFloat(b, "reborn.magic_resistance")
			k.Threshold = [2]float64{bbFloat(b, "TriggerHeroBomb.hp_ratio"), bbFloat(b, "TriggerHeroBomb_2.hp_ratio")}
			for _, v := range ref.OverwrittenData.TalentBlackboard {
				if v.Key != "reborn.move_speed" {
					return nil, fmt.Errorf("H11-4: unknown steam knight override %s", v.Key)
				}
				k.RebornSpeed = v.Value
			}
			for _, s := range append(append(skills, lvl...), ref.OverwrittenData.Skills...) {
				n := s.numbers()
				switch s.PrefabKey {
				case "Boost":
					k.BoostInitial = s.InitCooldown
					k.BoostCD = s.Cooldown
					k.BoostDuration = n["boost_duration"]
					k.BoostSpeed = n["move_speed"]
					k.BoostASPD = n["attack_speed"]
					k.BoostResistance = n["damage_resistance"]
				case "HeroBomb[first_state]", "HeroBomb[second_state]":
					if err := k.apply(s); err != nil {
						return nil, err
					}
				case "Zantetsuken":
					k.SlashSP = s.SpCost
					k.SlashHits = int(n["times"])
					k.SlashDuration = n["duration"]
					k.SlashScale = n["atk_scale"]
				default:
					return nil, fmt.Errorf("H11-4: unknown steam knight skill %s", s.PrefabKey)
				}
			}
		}
	}
	if child == nil {
		return nil, fmt.Errorf("H11-4: missing %s", victoriaCh11Nhapos)
	}
	for y, row := range st.Map.Tiles {
		for x, tile := range row {
			if tile.Height == "HIGHLAND" {
				cfg.Highlands = append(cfg.Highlands, [2]int{x, y})
			}
		}
	}
	pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
	if err != nil {
		return nil, err
	}
	for _, tk := range pre.Tokens {
		if tk.Key != larvaID {
			continue
		}
		br := ch11Branch{Cell: tk.Cell}
		var branch string
		var ai int
		for _, bb := range tk.OverrideSkillBlackboard {
			switch bb.Key {
			case "branch_id":
				branch = bb.ValueStr
			case "action_index":
				ai = int(bb.Value)
			case "polluted_damage_low":
				br.Pollution.Low = bb.Value
			case "polluted_damage_high":
				br.Pollution.High = bb.Value
			default:
				return nil, fmt.Errorf("H11-4: unknown larva override %s", bb.Key)
			}
		}
		acts := st.Branches[branch]
		if ai < 0 || ai >= len(acts) {
			return nil, fmt.Errorf("H11-4: missing action %s[%d]", branch, ai)
		}
		act := acts[ai]
		if act.EnemyKey != child.EnemyID || act.Count != 1 || act.PreDelay != 0 || act.RouteIndex < 0 || act.RouteIndex >= len(st.ExtraRoutes) {
			return nil, fmt.Errorf("H11-4: unsupported branch %v", act)
		}
		r := st.ExtraRoutes[act.RouteIndex]
		if r.Start != br.Cell {
			return nil, fmt.Errorf("H11-4: %s starts at %v, expected %v", branch, r.Start, br.Cell)
		}
		v := viewOf(child, child.EnemyID, child.Level, st.LegsOf(r), nil, lib, false)
		if err = json.Unmarshal(mustJSON(unitSpecOf(v, 0, nil)), &br.Child); err != nil {
			return nil, err
		}
		cfg.Branches = append(cfg.Branches, br)
	}
	return cfg, nil
}
