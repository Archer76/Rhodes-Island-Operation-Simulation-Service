package main

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

// FamilyID identifies a mechanism-family boss strategy.
type FamilyID string

const (
	FamilyPRTSLinkedRebirth FamilyID = "prts_linked_rebirth"
	FamilyCardSealAvoidance FamilyID = "card_seal_avoidance"
	FamilyBarrageEscort     FamilyID = "barrage_escort"
)

// Encounter is an immutable, mechanism-level summary of a stage encounter.
// Strategies inspect Encounter only — never simCtx, enemy pointers, stage codes,
// or literal production coordinates.
type Encounter struct {
	HasLinkedRebirth  bool
	HasOnHitCounter   bool
	HasVulnWindows    bool
	HasCardSeal       bool
	HasScreenBarrage  bool
	HasCivilianLosses bool
	CardSeals         []CardSealWindow
	BossTargets       map[int]EncounterTarget
}

// EncounterTarget describes a resolved boss target observed in simulation.
type EncounterTarget struct {
	EnemyIndex         int
	ConditionalRebirth bool
	EffectiveMaxHP     float64
	EffectiveHP        float64
}

// TargetSet partitions boss targets into primary, dependent, and optional roles.
type TargetSet struct {
	PrimaryIndices   []int
	DependentIndices []int
	OptionalIndices  []int
}

// Loadout carries capability and training descriptors for one operator option.
type Loadout struct {
	Operator     string
	CharID       string
	Skill        int
	BossCycleDmg float64
	BossPenRatio float64
	Burst        bool
	DeployCost   int
	Respawn      float64
	Tags         map[string]bool
}

// MatchDelta is a bounded matcher contribution with a diagnostic reason.
type MatchDelta struct {
	Bonus  float64
	Reason string
}

// Trace exposes immutable post-simulation observations for progress scoring.
type Trace struct {
	Verdict *Verdict
}

// ProgressKey is a fixed, comparable progress value for a strategy lane.
type ProgressKey struct {
	PrimaryProgress float64
	Bucket          int
}

// SearchView provides read-only search state to a strategy's Propose hook.
type SearchView struct {
	Stage       *Stage
	Seed        scoredState
	BaseCands   []CandidateRow
	Roles       map[string]opRoleInfo
	RespawnByOp map[string]float64
	AllyPool    *allyCoveragePool
	Roster      *core.RosterRead
	MaxOps      int
	Support     string
	Targets     TargetSet
	Budget      int
}

// Move describes a candidate plan produced through generic plan primitives.
type Move struct {
	Candidate tacticalCandidate
}

// BossStrategy defines the minimal 4-hook contract for mechanism-family
// strategies. Inactive strategies emit zero moves, alter zero ranks, consume
// zero evaluation quota, and consume zero RNG draws.
type BossStrategy interface {
	Targets(Encounter) TargetSet
	Bias(Loadout, TargetSet) MatchDelta
	Progress(Trace, TargetSet) ProgressKey
	Propose(SearchView, func(Move) bool)
}

// Registration binds a mechanism matcher predicate to a strategy factory.
type Registration struct {
	Family FamilyID
	Match  func(Encounter) bool
	New    func(Encounter) BossStrategy
}

// Binding is an immutable, resolved strategy binding for a single encounter.
type Binding struct {
	Family   FamilyID
	Targets  TargetSet
	Strategy BossStrategy
}

var bossStrategyRegistry = []Registration{
	{
		Family: FamilyCardSealAvoidance,
		Match:  matchCardSealAvoidance,
		New:    newCardSealAvoidanceStrategy,
	},
	{
		Family: FamilyBarrageEscort,
		Match:  matchBarrageEscort,
		New:    newBarrageEscortStrategy,
	},
	{
		Family: FamilyPRTSLinkedRebirth,
		Match:  matchPRTSLinkedRebirth,
		New:    newPRTSLinkedRebirthStrategy,
	},
}

// buildEncounterFromVerdict constructs a read-only Encounter snapshot from a
// simulation verdict without exposing mutable engine internals.
func buildEncounterFromVerdict(v *Verdict) Encounter {
	enc := Encounter{
		BossTargets: map[int]EncounterTarget{},
	}
	if v == nil {
		return enc
	}
	enc.HasVulnWindows = len(v.VulnerabilityWindows) > 0
	if len(v.CardSealWindows) > 0 {
		enc.HasCardSeal = true
		enc.CardSeals = slices.Clone(v.CardSealWindows)
	}
	if barrageProgress(v).waves > 0 {
		enc.HasScreenBarrage = true
	}
	enc.HasCivilianLosses = len(v.CivilianLosses) > 0
	for idx, bt := range v.bossTargets {
		if bt == nil {
			continue
		}
		if bt.conditionalRebirth {
			enc.HasLinkedRebirth = true
		}
		enc.BossTargets[idx] = EncounterTarget{
			EnemyIndex:         idx,
			ConditionalRebirth: bt.conditionalRebirth,
			EffectiveMaxHP:     bt.maxHP,
			EffectiveHP:        bt.effectiveHP,
		}
	}
	return enc
}

// ResolveBossStrategies resolves all matching strategies in static registry
// order, panicking if duplicate FamilyIDs are ever registered.
func ResolveBossStrategies(enc Encounter) []Binding {
	seen := make(map[FamilyID]bool, len(bossStrategyRegistry))
	var out []Binding
	for _, reg := range bossStrategyRegistry {
		if seen[reg.Family] {
			panic(fmt.Sprintf("duplicate boss strategy family registration: %s", reg.Family))
		}
		seen[reg.Family] = true
		if reg.Match != nil && reg.Match(enc) {
			strat := reg.New(enc)
			if strat == nil {
				continue
			}
			out = append(out, Binding{
				Family:   reg.Family,
				Targets:  strat.Targets(enc),
				Strategy: strat,
			})
		}
	}
	return out
}

// --- Card-Seal Avoidance Strategy Family (CardBoom / 源石封印) ---

func matchCardSealAvoidance(enc Encounter) bool {
	return enc.HasCardSeal && len(enc.CardSeals) > 0
}

func newCardSealAvoidanceStrategy(enc Encounter) BossStrategy {
	return cardSealAvoidanceStrategy{seals: slices.Clone(enc.CardSeals)}
}

type cardSealAvoidanceStrategy struct {
	seals []CardSealWindow
}

func (cardSealAvoidanceStrategy) Targets(Encounter) TargetSet           { return TargetSet{} }
func (cardSealAvoidanceStrategy) Bias(Loadout, TargetSet) MatchDelta    { return MatchDelta{} }
func (cardSealAvoidanceStrategy) Progress(Trace, TargetSet) ProgressKey { return ProgressKey{} }

// nextUnsealedTime returns the earliest time >= at that does not fall inside any
// CardSealWindow for opName (adding a 0.5s post-unseal safety buffer).
func nextUnsealedTime(opName string, at float64, seals []CardSealWindow) float64 {
	t := at
	for changed := true; changed; {
		changed = false
		for _, w := range seals {
			if w.Operator != opName {
				continue
			}
			if t >= w.Start-0.5 && t < w.End+0.5 {
				t = math.Ceil((w.End+0.5)*10) / 10
				changed = true
			}
		}
	}
	return t
}

// deferSealedDeploys moves any operator deploy that collides with a CardSealWindow
// (either an early auto-deploy queued while sealed, or a timed deploy falling
// inside [Start, End]) out of the locked window and schedules it strictly after
// the 20s unseal time so locked operators never enter the deployment queue early.
func deferSealedDeploys(plan core.PlayPlan, v *Verdict, seals []CardSealWindow) (core.PlayPlan, bool) {
	if len(seals) == 0 || len(plan.Deploys) == 0 {
		return plan, false
	}
	sealsByOp := map[string][]CardSealWindow{}
	for _, w := range seals {
		sealsByOp[w.Operator] = append(sealsByOp[w.Operator], w)
	}
	history := deploymentHistory(plan, v)
	landedAt := make(map[int]float64, len(history))
	for _, a := range history {
		if a.landed {
			landedAt[a.index] = a.start
		}
	}

	var keptAuto []core.DeployOrder
	var timed []core.DeployOrder
	changed := false

	for i, d := range plan.Deploys {
		ws := sealsByOp[d.Operator]
		if len(ws) == 0 {
			if d.Time == nil {
				keptAuto = append(keptAuto, d)
			} else {
				timed = append(timed, d)
			}
			continue
		}
		if d.Time == nil {
			// Only defer for the specific seal window this auto-deploy actually
			// collided with (not later post-rebirth CardBoom windows hundreds of seconds later).
			landT, ok := landedAt[i]
			collides := false
			unlockT := 0.0
			for _, w := range ws {
				if (!ok && unlockT == 0) || (ok && landT >= w.Start-0.5 && landT <= w.End+1.5) {
					collides = true
					unlockT = math.Ceil((w.End+0.5)*10) / 10
					break
				}
			}
			if collides && unlockT > 0 {
				dc := d
				ut := unlockT
				dc.Time = &ut
				timed = append(timed, dc)
				changed = true
			} else {
				keptAuto = append(keptAuto, d)
			}
			continue
		}
		// Timed deploy: push out of any active seal window.
		newT := nextUnsealedTime(d.Operator, *d.Time, ws)
		if newT > *d.Time+1e-6 {
			dc := d
			tCopy := newT
			dc.Time = &tCopy
			timed = append(timed, dc)
			changed = true
		} else {
			timed = append(timed, d)
		}
	}
	if !changed {
		return plan, false
	}
	out := clonePlan(plan)
	out.Deploys = keptAuto
	for _, td := range timed {
		out.Deploys = insertTimedDeployOrdered(out.Deploys, td)
	}
	return out, true
}

func (s cardSealAvoidanceStrategy) Propose(view SearchView, emit func(Move) bool) {
	if view.Budget <= 0 || view.Seed.plan == nil || view.Seed.v == nil {
		return
	}
	seals := s.seals
	if len(view.Seed.v.CardSealWindows) > 0 {
		seals = view.Seed.v.CardSealWindows
	}
	if len(seals) == 0 {
		return
	}
	p, changed := deferSealedDeploys(*view.Seed.plan, view.Seed.v, seals)
	if !changed || p.Validate() != nil {
		return
	}
	cand := tacticalCandidate{
		state:         slices.Clone(view.Seed.state),
		plan:          p,
		label:         "策略避开锁卡期(解锁后入队)",
		allowSameCell: true,
	}
	emit(Move{Candidate: cand})
}

// --- Screen-Barrage Civilian Escort Strategy Family (Black Snake Fireball Barrage) ---

func matchBarrageEscort(enc Encounter) bool {
	return enc.HasScreenBarrage
}

func newBarrageEscortStrategy(_ Encounter) BossStrategy {
	return barrageEscortStrategy{}
}

type barrageEscortStrategy struct{}

func (barrageEscortStrategy) Targets(Encounter) TargetSet { return TargetSet{} }

func (barrageEscortStrategy) Bias(l Loadout, _ TargetSet) MatchDelta {
	bonus := 0.0
	if l.Tags["projectile_intercept"] {
		bonus += 24.0
	}
	if l.Tags["global_heal"] || l.Tags["medic"] {
		bonus += 10.0
	}
	if bonus == 0 {
		return MatchDelta{}
	}
	return MatchDelta{
		Bonus:  bonus,
		Reason: "全屏弹幕护航与弹道拦截适配",
	}
}

func (barrageEscortStrategy) Progress(tr Trace, _ TargetSet) ProgressKey {
	if tr.Verdict == nil {
		return ProgressKey{}
	}
	bp := barrageProgress(tr.Verdict)
	if bp.waves == 0 {
		return ProgressKey{}
	}
	ratio := float64(bp.safeWaves) / float64(bp.waves)
	return ProgressKey{
		PrimaryProgress: ratio,
		Bucket:          bp.totalSafeWaves,
	}
}

func (barrageEscortStrategy) Propose(view SearchView, emit func(Move) bool) {
	if view.Budget <= 0 || view.Stage == nil || view.Seed.plan == nil || view.Seed.v == nil {
		return
	}
	if len(view.Seed.v.CivilianLosses) == 0 {
		return
	}
	cands := escortReturnsWithBench(
		view.Stage,
		view.Seed,
		view.BaseCands,
		view.Roles,
		view.RespawnByOp,
		view.AllyPool,
		view.Roster,
		view.MaxOps,
	)
	emitted := 0
	for _, tc := range cands {
		if emitted >= view.Budget {
			return
		}
		emitted++
		if !emit(Move{Candidate: tc}) {
			return
		}
	}
}

// --- PRTS Linked-Rebirth Strategy Family ---

func matchPRTSLinkedRebirth(enc Encounter) bool {
	if !enc.HasLinkedRebirth || !enc.HasVulnWindows {
		return false
	}
	hasPrimary := false
	for _, bt := range enc.BossTargets {
		if !bt.ConditionalRebirth && bt.EffectiveMaxHP > 0 {
			hasPrimary = true
			break
		}
	}
	return hasPrimary
}

type prtsLinkedRebirthStrategy struct{}

func newPRTSLinkedRebirthStrategy(_ Encounter) BossStrategy {
	return prtsLinkedRebirthStrategy{}
}

func (prtsLinkedRebirthStrategy) Targets(enc Encounter) TargetSet {
	var ts TargetSet
	for _, idx := range slices.Sorted(func(yield func(int) bool) {
		for k := range enc.BossTargets {
			if !yield(k) {
				return
			}
		}
	}) {
		bt := enc.BossTargets[idx]
		if bt.ConditionalRebirth {
			ts.DependentIndices = append(ts.DependentIndices, idx)
		} else {
			ts.PrimaryIndices = append(ts.PrimaryIndices, idx)
		}
	}
	return ts
}

func (prtsLinkedRebirthStrategy) Bias(l Loadout, ts TargetSet) MatchDelta {
	if len(ts.PrimaryIndices) == 0 {
		return MatchDelta{}
	}
	bonus := 0.0
	if l.Tags["true_dmg"] || l.Tags["elemental"] || l.Tags["weakness_dmg"] {
		bonus += 18.0
	}
	if l.BossPenRatio >= 0.45 && l.Burst {
		bonus += 14.0
	}
	if l.BossCycleDmg >= 25000 {
		bonus += 10.0
	}
	if bonus == 0 {
		return MatchDelta{}
	}
	return MatchDelta{
		Bonus:  bonus,
		Reason: "联动重生高抗主目标爆发窗口适配",
	}
}

func (prtsLinkedRebirthStrategy) Progress(tr Trace, _ TargetSet) ProgressKey {
	if tr.Verdict == nil {
		return ProgressKey{}
	}
	p := tr.Verdict.bossNetProgress()
	return ProgressKey{
		PrimaryProgress: p,
		Bucket:          int(math.Floor(p * 200)),
	}
}

// Propose generates bounded interior-window and two-window compound moves for
// linked-rebirth vulnerability encounters using observed windows, map legality,
// and operator capability descriptors (zero stage/operator/coordinate hardcoding).
func (prtsLinkedRebirthStrategy) Propose(view SearchView, emit func(Move) bool) {
	if view.Budget <= 0 || view.Stage == nil || view.Seed.plan == nil || view.Seed.v == nil {
		return
	}
	sd := view.Seed
	if sd.v.Won || sd.v.Leaks > 1 || len(sd.v.CivilianLosses) > 0 {
		return
	}
	primarySet := make(map[int]bool, len(view.Targets.PrimaryIndices))
	for _, id := range view.Targets.PrimaryIndices {
		primarySet[id] = true
	}

	type vulnWin struct {
		open      float64
		close     float64
		cell      [2]int
		dependent bool
	}
	var primaryWins, stalledDepWins []vulnWin
	for _, w := range sd.v.VulnerabilityWindows {
		if w.Close == nil || *w.Close <= w.Open+12 {
			continue
		}
		if w.Open <= 20 || w.Open >= sd.v.Elapsed-15 {
			continue
		}
		isPrimary := len(primarySet) == 0 || primarySet[w.EnemyIndex]
		if isPrimary {
			primaryWins = append(primaryWins, vulnWin{open: w.Open, close: *w.Close, cell: w.Cell})
		} else if *w.Close >= sd.v.Elapsed-5 && *w.Close-w.Open >= 40 {
			// A dependent conditional-rebirth target that stays vulnerable until
			// timeout blocks the primary boss from re-opening; clearing it unlocks
			// subsequent primary windows.
			stalledDepWins = append(stalledDepWins, vulnWin{open: w.Open, close: *w.Close, cell: w.Cell, dependent: true})
		}
	}
	if len(primaryWins) == 0 && len(stalledDepWins) == 0 {
		return
	}
	sort.SliceStable(primaryWins, func(i, j int) bool { return primaryWins[i].open < primaryWins[j].open })
	sort.SliceStable(stalledDepWins, func(i, j int) bool { return stalledDepWins[i].open < stalledDepWins[j].open })

	history := deploymentHistory(*sd.plan, sd.v)
	var lastAuto float64
	for _, a := range history {
		if a.landed && sd.plan.Deploys[a.index].Time == nil {
			lastAuto = max(lastAuto, a.start)
		}
	}
	cellFreeWindow := func(pos [2]int, start, end float64) bool {
		if sd.v.replaceCells[pos] {
			return true
		}
		sf := actionFrame(start)
		infEnd := math.IsInf(end, 1)
		var ef int64
		if !infEnd {
			ef = actionFrame(end)
		}
		for _, a := range history {
			if a.cell != pos || math.IsInf(a.start, 1) {
				continue
			}
			if (infEnd || actionFrame(a.start) <= ef) && (math.IsInf(a.end, 1) || actionFrame(a.end) >= sf) {
				return false
			}
		}
		return true
	}

	usedOps := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		usedOps[d.Operator] = true
	}
	// Compute earliest redeploy availability for already-deployed operators
	// that died or retreated before battle end.
	opReadyAt := map[string]float64{}
	opStillAlive := map[string]bool{}
	for _, a := range history {
		opName := sd.plan.Deploys[a.index].Operator
		if math.IsInf(a.end, 1) {
			opStillAlive[opName] = true
		} else if a.end > 0 {
			cd := view.RespawnByOp[opName]
			if cd <= 0 {
				cd = 70
			}
			ready := math.Ceil((a.end+cd+0.5)*10) / 10
			if ready > opReadyAt[opName] {
				opReadyAt[opName] = ready
			}
		}
	}

	candSeen := map[string]bool{}
	var availOps []CandidateRow
	for _, c := range view.BaseCands {
		if candSeen[c.Operator] {
			continue
		}
		r := view.Roles[c.Operator]
		if r.IsVanguard || r.Profession == "MEDIC" {
			continue
		}
		if usedOps[c.Operator] {
			// Already-deployed operator can be cycled only if it left the field
			// (died or retreated) and is not still alive at battle end.
			if opStillAlive[c.Operator] || opReadyAt[c.Operator] <= 0 || opReadyAt[c.Operator] >= sd.v.Elapsed-15 {
				continue
			}
		} else if len(usedOps) >= view.MaxOps {
			continue
		}
		candSeen[c.Operator] = true
		availOps = append(availOps, c)
	}
	sort.SliceStable(availOps, func(i, j int) bool {
		a, b := availOps[i], availOps[j]
		if view.Support != "" && (a.Operator == view.Support) != (b.Operator == view.Support) {
			return a.Operator == view.Support
		}
		if a.Value != b.Value {
			return a.Value > b.Value
		}
		return view.Roles[a.Operator].DeployCost > view.Roles[b.Operator].DeployCost
	})

	rangedSpots := view.Stage.Map.RangedSpots()
	meleeSpots := view.Stage.Map.MeleeSpots()
	emitted := 0

	pickBestSpot := func(spots [][2]int, rr loadoutRanges, cell [2]int, at, retreat float64) ([2]int, string, bool) {
		bestPos, bestDir, bestScore := [2]int{}, "", -1e9
		for _, pos := range spots {
			if !cellFreeWindow(pos, at, retreat) {
				continue
			}
			dir, hits := bestPathFacing(rr.active, pos, [][2]int{cell})
			if hits <= 0 {
				continue
			}
			baseHits := 0
			if len(rr.basic) > 0 {
				if fp, err := Footprint(rr.basic, dir, pos[0], pos[1]); err == nil {
					for _, c := range fp {
						if c == cell {
							baseHits = 1
							break
						}
					}
				}
			}
			sc := float64(hits)*10 + float64(baseHits)*15 - math.Hypot(float64(pos[0]-cell[0]), float64(pos[1]-cell[1]))*1.5
			if sc > bestScore {
				bestPos, bestDir, bestScore = pos, dir, sc
			}
		}
		return bestPos, bestDir, bestScore > -1e8
	}

	// First, if a dependent target is stalled open until timeout, propose
	// clearing it so the primary boss can re-open.
	for _, bc := range availOps {
		if emitted >= view.Budget {
			return
		}
		spots := rangedSpots
		if view.Roles[bc.Operator].IsMelee {
			spots = meleeSpots
		}
		rr := resolvedRanges(bc, view.Roster)
		minReady := lastAuto + 1.0
		if usedOps[bc.Operator] && opReadyAt[bc.Operator] > minReady {
			minReady = opReadyAt[bc.Operator]
		}
		for _, w := range stalledDepWins {
			if emitted >= view.Budget {
				return
			}
			at := nextUnsealedTime(bc.Operator, math.Ceil(max(minReady, w.open+0.5)*10)/10, sd.v.CardSealWindows)
			if at >= sd.v.Elapsed-15 {
				continue
			}
			bestPos, bestDir, ok := pickBestSpot(spots, rr, w.cell, at, math.Inf(1))
			if !ok {
				continue
			}
			bcCopy := bc
			bcCopy.Position, bcCopy.Direction = bestPos, bestDir
			ord := planFromState(sd.plan.Stage, []CandidateRow{bcCopy}, view.Roster).Deploys[0]
			t1 := at
			ord.Time = &t1
			p := clonePlan(*sd.plan)
			p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)
			if p.Validate() != nil {
				continue
			}
			nextState := slices.Clone(sd.state)
			if !usedOps[bc.Operator] {
				nextState = append(nextState, bcCopy)
			}
			cand := tacticalCandidate{
				state:         nextState,
				plan:          p,
				label:         fmt.Sprintf("策略清理联动目标 %s@%v@%.1fs", bcCopy.Operator, bestPos, at),
				allowSameCell: true,
			}
			emitted++
			if !emit(Move{Candidate: cand}) {
				return
			}
		}
	}

	// Probe pre-window SP-charge entry (w.open - 10s while boss is invulnerable)
	// and interior entry (35% of window), keeping the operator for the full
	// window before retreating and scheduling second-window re-entry.
	for _, bc := range availOps {
		if emitted >= view.Budget {
			return
		}
		spots := rangedSpots
		if view.Roles[bc.Operator].IsMelee {
			spots = meleeSpots
		}
		rr := resolvedRanges(bc, view.Roster)
		cd := view.RespawnByOp[bc.Operator]
		if cd <= 0 {
			cd = 70
		}
		minReady := lastAuto + 1.0
		if usedOps[bc.Operator] && opReadyAt[bc.Operator] > minReady {
			minReady = opReadyAt[bc.Operator]
		}
		for _, w := range primaryWins {
			if emitted >= view.Budget {
				return
			}
			span := w.close - w.open
			timings := []float64{}
			if pre := math.Ceil(max(minReady, w.open-10.0)*10) / 10; pre < w.open-1.0 && pre > 20 {
				timings = append(timings, pre)
			}
			interior := math.Ceil(max(minReady, w.open+span*0.35)*10) / 10
			timings = append(timings, interior)
			for _, at := range timings {
				if emitted >= view.Budget {
					return
				}
				at = nextUnsealedTime(bc.Operator, at, sd.v.CardSealWindows)
				if at < minReady || at >= w.close-6.0 || at >= sd.v.Elapsed-15 {
					continue
				}
				retreat := w.close + 0.5
				if retreat > at+55.0 {
					retreat = at + 55.0
				}
				if retreat >= sd.v.Elapsed-10 {
					continue
				}
				bestPos, bestDir, ok := pickBestSpot(spots, rr, w.cell, at, retreat)
				if !ok {
					continue
				}
				bcCopy := bc
				bcCopy.Position, bcCopy.Direction = bestPos, bestDir
				ord := planFromState(sd.plan.Stage, []CandidateRow{bcCopy}, view.Roster).Deploys[0]
				at1 := at
				ord.Time = &at1
				p := clonePlan(*sd.plan)
				p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)
				p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: ord.Operator, Time: retreat})

				// Schedule second-window continuation (supports mid-window re-entry).
				readyAt := math.Ceil((retreat+cd+0.5)*10) / 10
				for _, w2 := range primaryWins {
					at2 := math.Ceil(w2.open*10) / 10
					if at2 < readyAt {
						if readyAt < w2.close-6.0 {
							at2 = readyAt
						} else {
							continue
						}
					}
					ret2 := w2.close + 0.5
					if ret2 > at2+55.0 {
						ret2 = at2 + 55.0
					}
					if !cellFreeWindow(bestPos, at2, ret2) {
						continue
					}
					ord2 := ord
					t2 := at2
					ord2.Time = &t2
					p.Deploys = insertTimedDeployOrdered(p.Deploys, ord2)
					if ret2 < sd.v.Elapsed-10 {
						p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: ord2.Operator, Time: ret2})
					}
					break
				}
				if p.Validate() != nil {
					continue
				}
				nextState := slices.Clone(sd.state)
				if !usedOps[bc.Operator] {
					nextState = append(nextState, bcCopy)
				}
				cand := tacticalCandidate{
					state:         nextState,
					plan:          p,
					label:         fmt.Sprintf("策略双窗复合 %s@%v@%.1fs->%.1fs", bcCopy.Operator, bestPos, at, retreat),
					allowSameCell: true,
				}
				emitted++
				if !emit(Move{Candidate: cand}) {
					return
				}
			}
		}
	}
}
