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
)

// Encounter is an immutable, mechanism-level summary of a stage encounter.
// Strategies inspect Encounter only — never simCtx, enemy pointers, stage codes,
// or literal production coordinates.
type Encounter struct {
	HasLinkedRebirth bool
	HasOnHitCounter  bool
	HasVulnWindows   bool
	BossTargets      map[int]EncounterTarget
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
		open  float64
		close float64
		cell  [2]int
	}
	var wins []vulnWin
	for _, w := range sd.v.VulnerabilityWindows {
		if len(primarySet) > 0 && !primarySet[w.EnemyIndex] {
			continue
		}
		if w.Close == nil || *w.Close <= w.Open+12 {
			continue
		}
		if w.Open <= 20 || w.Open >= sd.v.Elapsed-15 {
			continue
		}
		wins = append(wins, vulnWin{open: w.Open, close: *w.Close, cell: w.Cell})
	}
	if len(wins) == 0 {
		return
	}
	sort.SliceStable(wins, func(i, j int) bool { return wins[i].open < wins[j].open })

	history := deploymentHistory(*sd.plan, sd.v)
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
	if len(usedOps) >= view.MaxOps {
		return
	}
	benchSeen := map[string]bool{}
	var benchOps []CandidateRow
	for _, c := range view.BaseCands {
		if usedOps[c.Operator] || benchSeen[c.Operator] {
			continue
		}
		r := view.Roles[c.Operator]
		if r.IsVanguard || r.Profession == "MEDIC" {
			continue
		}
		benchSeen[c.Operator] = true
		benchOps = append(benchOps, c)
	}
	sort.SliceStable(benchOps, func(i, j int) bool {
		a, b := benchOps[i], benchOps[j]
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

	// Probe interior timings (35% and 65% of long windows) paired with retreat
	// and second-window re-entry (including mid-window re-entry when cooldown
	// finishes inside a later window).
	interiorFracs := []float64{0.35, 0.65}
	for _, bc := range benchOps {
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
		for _, w := range wins {
			if emitted >= view.Budget {
				return
			}
			span := w.close - w.open
			for _, frac := range interiorFracs {
				if emitted >= view.Budget {
					return
				}
				at := math.Ceil((w.open+span*frac)*10) / 10
				if at >= w.close-6.0 || at >= sd.v.Elapsed-15 {
					continue
				}
				retreat := min(w.close+0.5, at+24.0)
				if retreat >= sd.v.Elapsed-10 {
					continue
				}
				// Find best tile covering w.cell (prefer direct base reach + proximity).
				bestPos, bestDir, bestScore := [2]int{}, "", -1e9
				for _, pos := range spots {
					if !cellFreeWindow(pos, at, retreat) {
						continue
					}
					dir, hits := bestPathFacing(rr.active, pos, [][2]int{w.cell})
					if hits <= 0 {
						continue
					}
					baseHits := 0
					if len(rr.basic) > 0 {
						if fp, err := Footprint(rr.basic, dir, pos[0], pos[1]); err == nil {
							for _, c := range fp {
								if c == w.cell {
									baseHits = 1
									break
								}
							}
						}
					}
					sc := float64(hits)*10 + float64(baseHits)*15 - math.Hypot(float64(pos[0]-w.cell[0]), float64(pos[1]-w.cell[1]))*1.5
					if sc > bestScore {
						bestPos, bestDir, bestScore = pos, dir, sc
					}
				}
				if bestScore < -1e8 {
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
				for _, w2 := range wins {
					at2 := math.Ceil(w2.open*10) / 10
					if at2 < readyAt {
						if readyAt < w2.close-6.0 {
							at2 = readyAt
						} else {
							continue
						}
					}
					ret2 := min(w2.close+0.5, at2+24.0)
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
				cand := tacticalCandidate{
					state:         append(slices.Clone(sd.state), bcCopy),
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
