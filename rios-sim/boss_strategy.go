package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"rios-sim/core"
)

// FamilyID identifies a mechanism-family boss strategy.
type FamilyID string

const (
	FamilyPRTSLinkedRebirth FamilyID = "prts_linked_rebirth"
	FamilyBarrageEscort     FamilyID = "barrage_escort"
)

// Encounter is an immutable, mechanism-level summary of a stage encounter.
// Strategies inspect Encounter only — never simCtx, enemy pointers, stage codes,
// or literal production coordinates.
type Encounter struct {
	HasLinkedRebirth  bool
	HasOnHitCounter   bool
	HasVulnWindows    bool
	HasScreenBarrage  bool
	HasCivilianLosses bool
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
	EffectiveDPH float64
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
		if bt.onHitCounter {
			enc.HasOnHitCounter = true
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

func (barrageEscortStrategy) RefineWindow(st *Stage, plan *core.PlayPlan, v *Verdict, roles map[string]opRoleInfo, cd map[string]float64, eval func(core.PlayPlan) *Verdict) (*core.PlayPlan, *Verdict, int) {
	return refineEscortWindow(st, plan, v, roles, cd, eval)
}

// --- Escort Tactics ---

func barrageStartsAt(e Event) bool { return e.Kind == "main_reunion_bsnake_screen_start" }

// Compare actual barrage progress, not elapsed time (which can simply mean
// the boss took longer to reach the same phase). Leave other fights unchanged.
type escortProgress struct {
	waves, safeWaves, negCivLosses, totalSafeWaves, survivors int
}

func barrageProgress(v *Verdict) escortProgress {
	var p escortProgress
	if v == nil {
		return p
	}
	retreats := 0
	var waveTimes []float64
	for _, e := range v.Events {
		if e.Kind == "retreat" {
			retreats++
		}
		if e.Kind == "main_reunion_bsnake_screen_wave" {
			p.waves++
			waveTimes = append(waveTimes, e.T)
			if len(v.CivilianLosses) == 0 || e.T < v.CivilianLosses[0].Time {
				p.safeWaves++
			}
		}
	}
	if p.waves > 0 {
		p.negCivLosses = -len(v.CivilianLosses)
		if len(v.CivilianLosses) == 0 {
			// Surviving all barrage waves with zero civilian losses must outrank
			// any plan that lost civilians during the barrage.
			p.totalSafeWaves = p.waves * 2
		} else {
			for _, loss := range v.CivilianLosses {
				for _, wt := range waveTimes {
					if wt < loss.Time {
						p.totalSafeWaves++
					}
				}
			}
		}
		p.survivors = max(0, v.Deployed-v.OperatorDeaths-retreats)
	}
	return p
}

// The screen attack travels horizontally. Prefer an unoccupied tile in
// front of the lost civilian, with a medic covering the interception point.
func escortReturns(st *Stage, sd scoredState, roles map[string]opRoleInfo, cd map[string]float64, ally *allyCoveragePool) []tacticalCandidate {
	return escortReturnsWithBench(st, sd, nil, roles, cd, ally, nil, 0)
}

func escortReturnsWithBench(
	st *Stage,
	sd scoredState,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	cd map[string]float64,
	ally *allyCoveragePool,
	roster *core.RosterRead,
	maxOps int,
) []tacticalCandidate {
	if st == nil || sd.plan == nil || sd.v == nil || len(sd.v.CivilianLosses) == 0 || barrageProgress(sd.v).waves == 0 {
		return nil
	}
	last := map[string]float64{}

	// Track per-cell occupancy dynamically: a tile whose occupant died or
	// retreated before `lead` (with no later planned deploy there) is reusable.
	history := deploymentHistory(*sd.plan, sd.v)
	topology := newStageTopology(st)
	occ := newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{lastOrderOnly: true})
	landed := map[string]bool{}
	unlanded := map[string][]int{}
	for _, a := range history {
		if a.landed {
			landed[a.name] = true
		} else {
			unlanded[a.name] = append(unlanded[a.name], a.index)
		}
	}
	start := -1.0
	for _, ev := range sd.v.Events {
		if barrageStartsAt(ev) && ev.T <= sd.v.CivilianLosses[0].Time {
			start = ev.T
		}
	}
	if start < 0 {
		return nil
	}
	rowLastDeath := map[int]float64{}
	for _, a := range history {
		if !a.landed {
			continue
		}
		delete(last, a.name)
		if !math.IsInf(a.end, 1) && (sd.v.Elapsed <= 0 || actionFrame(a.end) <= actionFrame(sd.v.Elapsed)) {
			last[a.name] = a.end
			if a.end >= start {
				rowLastDeath[a.cell[1]] = max(rowLastDeath[a.cell[1]], a.end)
			}
		}
	}
	covered := liveHealingCover(sd, ally, "", start)
	// Collect unique operators eligible for redeployment (plus unused bench ops if under maxOps).
	type escortUnit struct {
		order   core.DeployOrder
		isBench bool
	}
	var units []escortUnit
	seenOp := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		if seenOp[d.Operator] {
			continue
		}
		seenOp[d.Operator] = true
		units = append(units, escortUnit{order: d, isBench: false})
	}
	// Also collect unused bench projectile-intercept operators even when at maxOps
	// if an existing deploy never landed (e.g. DeployRejected due to characterLimit),
	// so we can replace the dead-weight slot cleanly.
	var droppedOp string
	if maxOps > 0 && len(seenOp) >= maxOps {
		for i := len(sd.plan.Deploys) - 1; i >= 0; i-- {
			op := sd.plan.Deploys[i].Operator
			if len(unlanded[op]) > 0 && !landed[op] {
				droppedOp = op
				break
			}
		}
	}
	squadSize := len(seenOp)
	if maxOps > 0 && (len(seenOp) < maxOps || droppedOp != "") {
		for _, c := range baseCands {
			if seenOp[c.Operator] {
				continue
			}
			r := roles[c.Operator]
			if squadSize >= maxOps {
				if !r.ProjectileIntercept {
					continue
				}
			} else if r.Profession != "TANK" && r.Profession != "MEDIC" && !r.IsMelee && !r.ProjectileIntercept {
				continue
			}
			seenOp[c.Operator] = true
			units = append(units, escortUnit{
				order:   planFromState(st.LevelID, []CandidateRow{c}, roster).Deploys[0],
				isBench: true,
			})
		}
	}
	opDurabilityRank := func(op string) int {
		r := roles[op]
		if r.Profession == "TANK" {
			return 4
		}
		if r.IsMelee && !r.IsVanguard {
			return 3
		}
		if r.Profession == "MEDIC" {
			return 2
		}
		if r.IsMelee {
			return 1
		}
		return 0
	}
	sort.SliceStable(units, func(i, j int) bool {
		return opDurabilityRank(units[i].order.Operator) > opDurabilityRank(units[j].order.Operator)
	})

	occupancyFor := func(stale []int) *OccupancyIndex {
		if len(stale) == 0 {
			return occ
		}
		return newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{lastOrderOnly: true, excludeIndices: stale})
	}

	readyAt := func(u escortUnit, lead, lossTime float64) ([]int, bool) {
		if lead < 0 {
			return nil, false
		}
		if u.isBench {
			return nil, true
		}
		stale, ok := stalePendingIndices(*sd.plan, unlanded[u.order.Operator], lossTime, sd.v.Elapsed)
		if !ok {
			return nil, false
		}
		// An operator whose only planned deploy(s) never landed before the loss/end
		// has not entered the field yet and is immediately deployable once retargeted.
		if !landed[u.order.Operator] {
			return stale, true
		}
		exit, exited := last[u.order.Operator]
		if !exited || cd[u.order.Operator] <= 0 || actionFrame(exit+cd[u.order.Operator]) > actionFrame(lead) {
			return nil, false
		}
		return stale, true
	}

	pickCell := func(op string, loss CivilianLoss, lead float64, stale []int) ([2]int, bool) {
		index := occupancyFor(stale)
		spots := topology.rangedSpots
		if roles[op].IsMelee {
			spots = topology.meleeSpots
		}
		var cells [][2]int
		for _, pos := range spots {
			if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
				continue
			}
			if !index.IsFreeWindow(pos, lead, math.Inf(1)) {
				continue
			}
			cells = append(cells, pos)
		}
		if len(cells) == 0 {
			return [2]int{}, false
		}
		sort.SliceStable(cells, func(i, j int) bool {
			if covered[cells[i]] != covered[cells[j]] {
				return covered[cells[i]]
			}
			return cells[i][0] > cells[j][0]
		})
		return cells[0], true
	}

	// Find a ranged medic placement that covers targetCell while staying behind it
	// on the same row (shielded from horizontal barrage) or on a safe tile.
	pickBackingMedicCell := func(medicOp string, targetCell [2]int, civCell [2]int, lead float64, stale []int) ([2]int, string, bool) {
		index := occupancyFor(stale)
		if ally != nil {
			type choice struct {
				pos     [2]int
				dir     string
				sameRow bool
				dist    int
			}
			var best *choice
			for _, e := range ally.entries {
				if !e.isMedic || e.cand.Operator != medicOp {
					continue
				}
				if !e.coverSet[targetCell] || e.cand.Position == targetCell || !index.IsFreeWindow(e.cand.Position, lead, math.Inf(1)) {
					continue
				}
				sameRowBehind := e.cand.Position[1] == civCell[1] && e.cand.Position[0] > targetCell[0] && e.cand.Position[0] < civCell[0]
				// Avoid placing the medic in front of the blocker on the same barrage row.
				if e.cand.Position[1] == civCell[1] && e.cand.Position[0] <= targetCell[0] {
					continue
				}
				dx := e.cand.Position[0] - targetCell[0]
				if dx < 0 {
					dx = -dx
				}
				dy := e.cand.Position[1] - targetCell[1]
				if dy < 0 {
					dy = -dy
				}
				dist := dx + dy
				c := choice{pos: e.cand.Position, dir: e.cand.Direction, sameRow: sameRowBehind, dist: dist}
				if best == nil || (c.sameRow && !best.sameRow) || (c.sameRow == best.sameRow && c.dist < best.dist) {
					best = &c
				}
			}
			if best != nil {
				return best.pos, best.dir, true
			}
		}
		return [2]int{}, "", false
	}

	var out []tacticalCandidate
	var interceptCandidates []tacticalCandidate
	var blockerMedicPairs []tacticalCandidate

	// If a projectile-intercepting operator is available (on field, dead & ready, or
	// on bench), generate timed intercept deployments/activations aligned to `start`
	// so enemy barrage projectiles entering their range are slowed and erased.
	paths := map[int][][][2]int{}
	for _, loss := range sd.v.CivilianLosses {
		y := loss.Cell[1]
		for _, ray := range sd.v.barragePaths {
			if ray.launch >= start && ray.launch <= loss.Time && len(ray.cells) > 0 && ray.cells[0][1] == y {
				paths[y] = append(paths[y], ray.cells)
			}
		}
	}
	rows := slices.Sorted(maps.Keys(paths))
	for _, u := range units {
		r := roles[u.order.Operator]
		if !r.ProjectileIntercept || r.ProjectileInterceptSkill <= 0 {
			continue
		}
		rel := solverSkillCells(CandidateRow{Operator: u.order.Operator, CharID: r.CharID, Skill: r.ProjectileInterceptSkill}, roster)
		if len(rel) == 0 || len(rows) == 0 {
			continue
		}
		rowHits := func(pos [2]int, dir string, y int) int {
			hits := 0
			for _, path := range paths[y] {
				hits += pathHits(rel, pos, dir, path)
			}
			return hits
		}
		coverage := func(pos [2]int, dir string) (int, int) {
			count, hits := 0, 0
			for _, y := range rows {
				if n := rowHits(pos, dir, y); n > 0 {
					count++
					hits += n
				}
			}
			return count, hits
		}
		charge := r.ProjectileInterceptChargeSec
		readyForSkill := func(at float64) bool { return actionFrame(at)+actionFrame(charge) <= actionFrame(start) }
		// Case 1: Already deployed and alive at `start` — schedule manual activation at `start`.
		// Note: an operator killed AFTER `start` (e.g. by the barrage itself) was still alive at `start`.
		if !u.isBench && len(unlanded[u.order.Operator]) == 0 {
			if deathT, dead := last[u.order.Operator]; !dead || deathT > start {
				ready := false
				for _, a := range history {
					if a.name == u.order.Operator && a.start <= start && a.end >= start {
						u.order = sd.plan.Deploys[a.index]
						ready = readyForSkill(a.start)
						break
					}
				}
				if !ready {
					continue
				}
				if n, _ := coverage(u.order.Position, u.order.Direction); n == 0 {
					continue
				}
				p := clonePlan(*sd.plan)
				for i := range p.Deploys {
					if p.Deploys[i].Operator == u.order.Operator {
						r.equipInterceptor(&p.Deploys[i])
					}
				}
				p.Skills = append(p.Skills, core.SkillOrder{
					Operator: u.order.Operator,
					Time:     start,
					Slot:     r.ProjectileInterceptSkill,
				})
				interceptCandidates = append(interceptCandidates, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("弹道拦截开技 %s@%.1fs", u.order.Operator, start),
				})
				// When multiple civilian rows are threatened, an in-place interceptor
				// may only shield one side; pair it with a ready blocker on an uncovered row.
				if len(rows) >= 2 {
					lead := start - 1.0
					if lead < 12.0 {
						lead = 12.0
					}
					paired := 0
					for _, loss := range sd.v.CivilianLosses {
						if rowHits(u.order.Position, u.order.Direction, loss.Cell[1]) > 0 {
							continue
						}
						for _, bu := range units {
							if paired >= 4 {
								break
							}
							stale, ok := readyAt(bu, lead, loss.Time)
							if bu.order.Operator == u.order.Operator || !ok {
								continue
							}
							if bu.isBench && droppedOp != "" {
								continue
							}
							cell, ok := pickCell(bu.order.Operator, loss, lead, stale)
							if !ok {
								continue
							}
							at := lead
							ret := bu.order
							ret.Time = &at
							ret.Position = cell
							ret.Direction = "Left"
							p2 := clonePlan(p)
							if !pruneDeployIndices(&p2, stale) {
								continue
							}
							p2.Deploys = append(p2.Deploys, ret)
							interceptCandidates = append(interceptCandidates, tacticalCandidate{
								state: sd.state,
								plan:  p2,
								label: fmt.Sprintf("弹道拦截+另路掩护 %s+%s@%.1fs", u.order.Operator, bu.order.Operator, start),
							})
							paired++
						}
						if paired >= 4 {
							break
						}
					}
				}
				continue
			}
		}
		// Case 2: Bench or dead & ready — deploy ahead of `start` on a ranged tile covering
		// the threatened civilian row(s), with manual activation right at `start`.
		depT := max(0, start-charge-2)
		if !u.isBench {
			exit, ok := last[u.order.Operator]
			if !ok || len(unlanded[u.order.Operator]) != 0 || cd[u.order.Operator] <= 0 {
				continue
			}
			depT = max(depT, exit+cd[u.order.Operator])
		}
		if !readyForSkill(depT) {
			continue
		}
		type spotChoice struct {
			pos        [2]int
			dir        string
			rows, hits int
		}
		var drop []int
		if u.isBench {
			drop = unlanded[droppedOp]
		}
		index := occupancyFor(drop)
		var spots []spotChoice
		for _, pos := range topology.rangedSpots {
			if !index.IsFreeWindow(pos, depT, math.Inf(1)) {
				continue
			}
			for _, dir := range cardinalDirections {
				if count, hits := coverage(pos, dir); count > 0 {
					spots = append(spots, spotChoice{pos, dir, count, hits})
				}
			}
		}
		sort.SliceStable(spots, func(i, j int) bool {
			if spots[i].rows != spots[j].rows {
				return spots[i].rows > spots[j].rows
			}
			return spots[i].hits > spots[j].hits
		})
		for i, sp := range spots {
			if i >= 6 {
				break
			}
			at := depT
			ret := u.order
			ret.Time = &at
			ret.Position = sp.pos
			ret.Direction = sp.dir
			r.equipInterceptor(&ret)
			p := clonePlan(*sd.plan)
			if !pruneDeployIndices(&p, drop) {
				continue
			}
			for j := range p.Deploys {
				if p.Deploys[j].Operator == ret.Operator {
					r.equipInterceptor(&p.Deploys[j])
				}
			}
			p.Deploys = append(p.Deploys, ret)
			p.Skills = append(p.Skills, core.SkillOrder{
				Operator: u.order.Operator,
				Time:     start,
				Slot:     r.ProjectileInterceptSkill,
			})
			interceptCandidates = append(interceptCandidates, tacticalCandidate{
				state: sd.state,
				plan:  p,
				label: fmt.Sprintf("弹道拦截护卫 %s@%v:%s", u.order.Operator, sp.pos, sp.dir),
			})
		}
	}
	type singleChoice struct {
		row   int
		order core.DeployOrder
		lead  float64
		stale []int
	}
	var byRow [][]singleChoice
	seenRow := map[int]int{}
	for _, loss := range sd.v.CivilianLosses {
		rowIdx, exists := seenRow[loss.Cell[1]]
		if !exists {
			rowIdx = len(byRow)
			seenRow[loss.Cell[1]] = rowIdx
			byRow = append(byRow, nil)
		}
		var leads []float64
		if dT, ok := rowLastDeath[loss.Cell[1]]; ok && dT >= start && dT+0.5 < loss.Time-1.0 {
			leads = append(leads, dT+0.5)
		}
		leads = append(leads, loss.Time-1, start-1)

		for _, lead := range leads {
			addedForLead := 0
			var staleOut []tacticalCandidate
			for _, u := range units {
				stale, ok := readyAt(u, lead, loss.Time)
				if !ok {
					continue
				}
				cell, ok := pickCell(u.order.Operator, loss, lead, stale)
				if !ok {
					continue
				}
				at := lead
				ret := u.order
				ret.Time = &at
				ret.Position = cell
				ret.Direction = "Left"
				p := clonePlan(*sd.plan)
				if !pruneDeployIndices(&p, stale) {
					continue
				}
				p.Deploys = append(p.Deploys, ret)
				tc := tacticalCandidate{state: sd.state, plan: p, label: fmt.Sprintf("平民掩护 %s@%.1fs", u.order.Operator, at)}
				if len(stale) > 0 {
					staleOut = append(staleOut, tc)
				} else {
					out = append(out, tc)
				}
				if addedForLead < 3 && len(byRow[rowIdx]) < 6 {
					byRow[rowIdx] = append(byRow[rowIdx], singleChoice{row: loss.Cell[1], order: ret, lead: lead, stale: stale})
					addedForLead++
				}

				// For a melee blocker on a threatened row, also try pairing it with a
				// ready backing medic so the blocker sustains through the full barrage.
				if roles[u.order.Operator].IsMelee && len(blockerMedicPairs) < 8 {
					for _, mu := range units {
						if mu.order.Operator == u.order.Operator || roles[mu.order.Operator].Profession != "MEDIC" {
							continue
						}
						mStale, mokReady := readyAt(mu, lead, loss.Time)
						if !mokReady {
							continue
						}
						mCell, mDir, mok := pickBackingMedicCell(mu.order.Operator, cell, loss.Cell, lead, slices.Concat(stale, mStale))
						if !mok {
							continue
						}
						mAt := lead + 0.3
						mRet := mu.order
						mRet.Time = &mAt
						mRet.Position = mCell
						mRet.Direction = mDir
						mp := clonePlan(*sd.plan)
						if !pruneDeployIndices(&mp, slices.Concat(stale, mStale)) {
							continue
						}
						mp.Deploys = append(mp.Deploys, ret, mRet)
						blockerMedicPairs = append(blockerMedicPairs, tacticalCandidate{
							state: sd.state,
							plan:  mp,
							label: fmt.Sprintf("掩护配奶 %s+%s@%.1fs", u.order.Operator, mu.order.Operator, at),
						})
						break
					}
				}
			}
			out = append(out, staleOut...)
		}
	}

	// When two distinct civilian rows fail during the same barrage, prioritize
	// paired redeployments so both threatened rows receive simultaneous cover
	// before the LNS batch quota truncates the candidate list.
	var front []tacticalCandidate
	if len(byRow) >= 2 {
		for _, a := range byRow[0] {
			for _, b := range byRow[1] {
				if a.order.Operator == b.order.Operator || a.order.Position == b.order.Position {
					continue
				}
				p := clonePlan(*sd.plan)
				if !pruneDeployIndices(&p, slices.Concat(a.stale, b.stale)) {
					continue
				}
				p.Deploys = append(p.Deploys, a.order, b.order)
				front = append(front, tacticalCandidate{
					state: sd.state,
					plan:  p,
					label: fmt.Sprintf("双行平民掩护 %s+%s", a.order.Operator, b.order.Operator),
				})
				if len(front) >= 8 {
					break
				}
			}
			if len(front) >= 8 {
				break
			}
		}
	}
	if len(interceptCandidates) > 0 {
		front = append(interceptCandidates, front...)
	}
	if len(blockerMedicPairs) > 0 {
		front = append(front, blockerMedicPairs...)
	}
	if len(front) > 0 {
		out = append(front, out...)
	}
	valid := out[:0]
	for _, tc := range out {
		tc.state = planState(tc.plan, append(slices.Clone(baseCands), tc.state...))
		if maxOps > 0 && len(tc.state) > maxOps {
			continue
		}
		valid = append(valid, tc)
	}
	return valid
}

func stalePendingIndices(p core.PlayPlan, unlanded []int, lossTime, elapsed float64) ([]int, bool) {
	for _, i := range unlanded {
		d := p.Deploys[i]
		if d.Time == nil {
			return nil, false
		}
		f := actionFrame(*d.Time)
		if f <= actionFrame(lossTime) && (elapsed <= 0 || f <= actionFrame(elapsed)) {
			return nil, false
		}
	}
	return unlanded, true
}

// --- Escort Windows ---

// A second barrage can arrive before an interceptor killed in the first
// cycle recharges. Trade field time for readiness, then replay the actual
// timeline: earlier withdrawal can change the boss phase transition.
func refineEscortWindow(st *Stage, plan *core.PlayPlan, v *Verdict, roles map[string]opRoleInfo, cd map[string]float64, eval func(core.PlayPlan) *Verdict) (*core.PlayPlan, *Verdict, int) {
	if plan == nil || len(v.CivilianLosses) == 0 {
		return plan, v, 0
	}
	var starts []float64
	for _, e := range v.Events {
		if barrageStartsAt(e) {
			starts = append(starts, e.T)
		}
	}
	if len(starts) < 2 {
		return plan, v, 0
	}
	last := starts[len(starts)-1]
	best, bv := plan, v
	seen := map[string]bool{}
	n := 0
	try := func(p core.PlayPlan) *Verdict {
		if n >= 64 || p.Validate() != nil || hasLikelyCellOverlap(p, v) {
			return nil
		}
		key := planCacheSignature(p)
		if seen[key] {
			return nil
		}
		seen[key] = true
		n++
		r := eval(p)
		if r != nil && allDropsExecuted(&p, r) && rankOf(r).better(rankOf(bv)) {
			p.Title = "再部署拦截与协同掩护"
			best, bv = &p, r
		}
		return r
	}
	cd = v.cooldowns(cd)
	facts := extractVerdictFacts(v)
	for _, d := range plan.Deploys {
		name := d.Operator
		role := roles[name]
		death := facts.deathTime[name]
		if !role.ProjectileIntercept || cd[name] <= 0 || death <= starts[len(starts)-2] || death >= last {
			continue
		}
		gap := death + cd[name] + role.ProjectileInterceptChargeSec - last
		if gap <= 0 {
			continue
		}
		// Natural SP is a conservative bound when allies accelerate recovery.
		for _, lead := range []float64{gap + 2, math.Ceil(gap / 2)} {
			at := death - lead
			if at <= facts.lastDeployTime[name] {
				continue
			}
			p := clonePlan(*plan)
			p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: name, Time: at})
			probe := try(p)
			if starsOf(bv) == 3 {
				return best, bv, n
			}
			if probe == nil || probe.Leaks > 0 {
				continue
			}
			for _, tc := range escortReturns(st, scoredState{v: probe, plan: &p}, roles, cd, nil) {
				if n >= 64 || starsOf(bv) == 3 {
					return best, bv, n
				}
				if len(tc.plan.Skills) <= len(p.Skills) {
					continue
				}
				skill := tc.plan.Skills[len(tc.plan.Skills)-1]
				if skill.Operator != name || skill.Time <= at {
					continue
				}
				r := try(tc.plan)
				if r == nil || !r.Won {
					continue
				}
				next := tc.plan
				if trimmed, ok := withoutDeniedReturns(next, r); ok {
					next = trimmed
					r = try(next)
				}
				if r == nil || !r.Won || !allDropsExecuted(&next, r) {
					continue
				}
				for _, loss := range r.CivilianLosses {
					for i, order := range next.Deploys {
						if order.Time == nil || *order.Time < skill.Time || *order.Time >= loss.Time {
							continue
						}
						spots := st.Map.RangedSpots()
						if roles[order.Operator].IsMelee {
							spots = st.Map.MeleeSpots()
						}
						for _, pos := range spots {
							if pos[1] != loss.Cell[1] || pos[0] >= loss.Cell[0] {
								continue
							}
							variant := clonePlan(next)
							variant.Deploys[i].Position = pos
							try(variant)
							if n >= 64 || starsOf(bv) == 3 {
								return best, bv, n
							}
						}
					}
				}
			}
		}
	}
	return best, bv, n
}

// Only remove repeated orders explicitly denied at their scheduled time.
// The caller replays the shortened plan and checks every deployment.
func withoutDeniedReturns(p core.PlayPlan, v *Verdict) (core.PlayPlan, bool) {
	out := clonePlan(p)
	out.Deploys = out.Deploys[:0]
	seen := map[string]bool{}
	for _, d := range p.Deploys {
		denied := false
		if seen[d.Operator] && d.Time != nil {
			for _, ev := range v.CostDenied {
				if t, ok := numOf(ev[0]); ok && ev[1] == d.Operator && math.Abs(t-*d.Time) < 0.1 {
					denied = true
					break
				}
			}
		}
		seen[d.Operator] = true
		if !denied {
			out.Deploys = append(out.Deploys, d)
		}
	}
	return out, len(out.Deploys) < len(p.Deploys)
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

type prtsLinkedRebirthStrategy struct {
	hasOnHitCounter bool
}

func newPRTSLinkedRebirthStrategy(enc Encounter) BossStrategy {
	return prtsLinkedRebirthStrategy{hasOnHitCounter: enc.HasOnHitCounter}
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

func (s prtsLinkedRebirthStrategy) Bias(l Loadout, ts TargetSet) MatchDelta {
	if len(ts.PrimaryIndices) == 0 {
		return MatchDelta{}
	}
	// Cycle damage and penetration already contribute to the general DPS score.
	// A hit-limited window needs actual single-hit damage, even for bypass skills.
	if s.hasOnHitCounter && (l.EffectiveDPH < 2200 || l.BossCycleDmg < 18000) {
		if l.EffectiveDPH > 0 && l.EffectiveDPH < 1500 && l.BossPenRatio < 0.25 && !l.Tags["true_dmg"] && !l.Tags["elemental"] && !l.Tags["weakness_dmg"] {
			return MatchDelta{Bonus: -10, Reason: "低穿透低单发"}
		}
		return MatchDelta{}
	}
	bonus := 0.0
	hasBypass := l.Tags["true_dmg"] || l.Tags["elemental"] || l.Tags["weakness_dmg"]
	// Only reward bypass damage tags on real boss-capable carries (not low-DPS utility ops).
	if hasBypass && (l.BossCycleDmg >= 18000 || (l.BossCycleDmg == 0 && l.Burst)) {
		bonus += 10.0
	}
	if l.BossPenRatio >= 0.45 && l.Burst && l.BossCycleDmg >= 18000 {
		bonus += 8.0
	}
	if l.BossCycleDmg >= 25000 {
		bonus += 6.0
	}
	if s.hasOnHitCounter {
		bonus += 6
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
	p := tr.Verdict.bossSearchProgress()
	return ProgressKey{
		PrimaryProgress: p,
		Bucket:          int(math.Floor(p * 200)),
	}
}

func stripOpDeploys(plan core.PlayPlan, opName string) core.PlayPlan {
	out := clonePlan(plan)
	kept := out.Deploys[:0]
	for _, d := range out.Deploys {
		if d.Operator == opName {
			continue
		}
		kept = append(kept, d)
	}
	out.Deploys = kept
	return out
}

func removeOpFromPlanAndState(plan core.PlayPlan, state []CandidateRow, opName string) (core.PlayPlan, []CandidateRow) {
	out := stripOpDeploys(plan, opName)
	keptRet := out.Retreats[:0]
	for _, r := range out.Retreats {
		if r.Operator == opName {
			continue
		}
		keptRet = append(keptRet, r)
	}
	out.Retreats = keptRet
	nextState := make([]CandidateRow, 0, len(state))
	for _, c := range state {
		if c.Operator == opName {
			continue
		}
		nextState = append(nextState, c)
	}
	return out, nextState
}

type windowSkill struct {
	wait, duration float64
	damage         bossDamageEstimate
}

func (sk windowSkill) fits(at, close float64) bool {
	return close-at >= max(12, sk.wait+6)
}

func (sk windowSkill) burstEnd(open, close, at float64) float64 {
	if sk.duration <= 0 {
		return close + 0.5
	}
	return min(close, max(open, at+sk.wait)+sk.duration) + 0.5
}

// Estimate the selected slot only. The general matcher otherwise takes the
// maximum across all trained skills, which may have different startup times.
func windowSkills(st *Stage, roster *core.RosterRead, rows []CandidateRow) map[string]map[int]windowSkill {
	out := map[string]map[int]windowSkill{}
	if roster == nil {
		return out
	}
	var subset core.RosterRead
	for _, c := range rows {
		if out[c.Operator] == nil {
			out[c.Operator] = map[int]windowSkill{}
			subset.Entries = append(subset.Entries, rosterForCandidate(c, roster))
		}
	}
	table, _ := loadSkillTableSnapshot()
	profile := analyzeStageProfile(st, nil, st.Difficulty)
	for _, op := range buildRosterCandidatesForMatcher(&subset) {
		for _, c := range rows {
			if c.Operator != op.entry.Name || c.Skill <= 0 || c.Skill > len(op.meta.Skills) {
				continue
			}
			slots := out[c.Operator]
			if _, ok := slots[c.Skill]; ok {
				continue
			}
			id := op.meta.Skills[c.Skill-1].SkillID
			level := c.SkillLevel
			if level == 0 {
				level, _, _ = core.ResolveSkillTraining(core.DeployOrder{Operator: c.Operator, Skill: c.Skill}, &op.entry, id)
			}
			meta, err := SkillMetaFor(id, level)
			if err != nil {
				continue
			}
			sk := windowSkill{wait: max(0, meta.SPCost-meta.InitSP)}
			if meta.Duration != nil {
				sk.duration = *meta.Duration
			}
			sk.damage = estimateOpBossDamage(op, profile, map[string]json.RawMessage{id: table[id]})
			slots[c.Skill] = sk
		}
	}
	return out
}

// staggerWindowReturn drops only a repeated timed visit to a boss tile.
// Keep the first visit and any operator with lane or manual skill duties.
func staggerWindowReturn(p *core.PlayPlan, a deploymentStint) {
	if math.IsInf(a.end, 1) {
		return
	}
	for _, sk := range p.Skills {
		if sk.Operator == a.name {
			return
		}
	}
	earlier := false
	visit := -1
	for i, d := range p.Deploys {
		if d.Operator != a.name {
			continue
		}
		if d.Time == nil || d.Position != a.cell {
			return
		}
		if actionFrame(*d.Time) == actionFrame(a.start) {
			visit = i
		}
		if *d.Time < a.start-1.0/gameLogicFPS {
			earlier = true
		}
	}
	if !earlier || visit < 0 {
		return
	}
	for i, r := range p.Retreats {
		if r.Operator == a.name && actionFrame(r.Time) == actionFrame(a.end) {
			p.Deploys = slices.Delete(p.Deploys, visit, visit+1)
			p.Retreats = slices.Delete(p.Retreats, i, i+1)
			return
		}
	}
}

func validBossWindow(w VulnerabilityWindow, elapsed float64) bool {
	return w.Close != nil && *w.Close >= w.Open+12 && w.Open > 20 && w.Open < elapsed-15
}

func stalledBossWindow(w VulnerabilityWindow, elapsed float64) bool {
	return w.Close != nil && *w.Close >= elapsed-5 && *w.Close-w.Open >= 40
}

// Propose generates 3-tier bounded moves for linked-rebirth vulnerability
// encounters using observed windows, map legality, landed-operator accounting,
// and high-DPH operator descriptors (zero stage/operator/coordinate hardcoding).
func (s prtsLinkedRebirthStrategy) Propose(view SearchView, emit func(Move) bool) {
	if view.Budget <= 0 || view.Stage == nil || view.Seed.plan == nil || view.Seed.v == nil {
		return
	}
	sd := view.Seed
	if sd.v.Won || len(sd.v.CivilianLosses) > 0 || sd.v.Leaks > 2 || (sd.v.Leaks == 2 && sd.v.Elapsed < 300) {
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
		box   bossHitbox
	}
	var primaryWins, stalledDepWins []vulnWin
	for _, w := range sd.v.VulnerabilityWindows {
		if !validBossWindow(w, sd.v.Elapsed) {
			continue
		}
		isPrimary := len(primarySet) == 0 || primarySet[w.EnemyIndex]
		if isPrimary {
			win := vulnWin{open: w.Open, close: *w.Close, cell: w.Cell}
			if b := sd.v.bossTargets[w.EnemyIndex]; b != nil {
				win.box = b.windowBoxes[w.Occurrence]
			}
			primaryWins = append(primaryWins, win)
		} else if stalledBossWindow(w, sd.v.Elapsed) {
			stalledDepWins = append(stalledDepWins, vulnWin{open: w.Open, close: *w.Close, cell: w.Cell})
		}
	}
	if len(primaryWins) == 0 && len(stalledDepWins) == 0 {
		return
	}
	sort.SliceStable(primaryWins, func(i, j int) bool { return primaryWins[i].open < primaryWins[j].open })
	sort.SliceStable(stalledDepWins, func(i, j int) bool { return stalledDepWins[i].open < stalledDepWins[j].open })

	history := deploymentHistory(*sd.plan, sd.v)
	var lastAuto float64
	landedOps := map[string]bool{}
	opLandedAt := map[string]float64{}
	opReadyAt := map[string]float64{}
	opStillAlive := map[string]bool{}
	for _, a := range history {
		if !a.landed || a.index < 0 || a.index >= len(sd.plan.Deploys) {
			continue
		}
		opName := sd.plan.Deploys[a.index].Operator
		landedOps[opName] = true
		if sd.plan.Deploys[a.index].Time == nil {
			lastAuto = max(lastAuto, a.start)
		}
		if prev, ok := opLandedAt[opName]; !ok || a.start < prev {
			opLandedAt[opName] = a.start
		}
		if math.IsInf(a.end, 1) {
			opStillAlive[opName] = true
		} else if a.end > 0 {
			cd := a.cooldown
			if cd <= 0 {
				cd = view.RespawnByOp[opName]
			}
			if cd <= 0 {
				cd = 70
			}
			ready := math.Ceil((a.end+cd+0.5)*10) / 10
			if ready > opReadyAt[opName] {
				opReadyAt[opName] = ready
			}
		}
	}

	inPlanOps := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		inPlanOps[d.Operator] = true
	}

	skills := windowSkills(view.Stage, view.Roster, view.BaseCands)
	canAttackBossWindow := func(c CandidateRow) bool {
		r := view.Roles[c.Operator]
		if r.IsVanguard {
			return false
		}
		if r.Profession != "MEDIC" {
			return true
		}
		d := skills[c.Operator][c.Skill].damage
		return d.CycleDmg >= 18000 || (s.hasOnHitCounter && d.EffectiveDPH >= 2200)
	}
	opBossScore := func(c CandidateRow) float64 {
		sk := skills[c.Operator][c.Skill]
		d := sk.damage
		sc := c.Value + d.CycleDmg/(100+5*sk.wait) + 100*d.PenRatio
		if view.Roles[c.Operator].Burst {
			sc += 150
		}
		if s.hasOnHitCounter {
			sc += d.EffectiveDPH * 0.45
		}
		return sc
	}

	sortByBossPriority := func(list []CandidateRow) {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if view.Support != "" && (a.Operator == view.Support) != (b.Operator == view.Support) {
				return a.Operator == view.Support
			}
			sa, sb := opBossScore(a), opBossScore(b)
			if sa != sb {
				return sa > sb
			}
			return a.Operator < b.Operator
		})
	}

	// Deduplicate BaseCands by operator keeping the highest-value entry per op.
	bestCandByOp := map[string]CandidateRow{}
	for _, c := range view.BaseCands {
		if prev, ok := bestCandByOp[c.Operator]; !ok || opBossScore(c) > opBossScore(prev) {
			bestCandByOp[c.Operator] = c
		}
	}

	topology := newStageTopology(view.Stage)
	rangedSpots, meleeSpots := topology.rangedSpots, topology.meleeSpots
	baseOcc := newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{landedOnly: true})
	type spotChoice struct {
		pos   [2]int
		dir   string
		score float64
	}
	pickBestSpots := func(spots [][2]int, rr loadoutRanges, w vulnWin, at, retreat float64, extraRetreatOp string, extraRetreatAt float64, maxSpots int) []spotChoice {
		if maxSpots <= 0 {
			return nil
		}
		occ := baseOcc
		if extraRetreatOp != "" {
			occ = newOccupancyIndexWithOptions(history, sd.v.replaceCells, occupancyOptions{
				landedOnly: true, plan: *sd.plan, extraRetreatOp: extraRetreatOp, extraRetreatAt: extraRetreatAt,
			})
		}
		var choices []spotChoice
		seen := make(map[[2]int]bool)
		for _, pos := range spots {
			if seen[pos] || !occ.IsFreeWindow(pos, at, retreat) {
				continue
			}
			hits := func(rel []Cell, dir string) bool {
				fp, err := Footprint(rel, dir, pos[0], pos[1])
				if err != nil {
					return false
				}
				for _, c := range fp {
					if w.box != (bossHitbox{}) {
						if w.box.covers(c) {
							return true
						}
					} else if c == w.cell {
						return true
					}
				}
				return false
			}
			seen[pos] = true
			best := spotChoice{pos: pos, score: math.Inf(-1)}
			for _, dir := range cardinalDirections {
				if !hits(rr.active, dir) {
					continue
				}
				sc := -math.Hypot(float64(pos[0]-w.cell[0]), float64(pos[1]-w.cell[1]))
				if hits(rr.basic, dir) {
					sc += 15
				}
				if sc > best.score {
					best.dir, best.score = dir, sc
				}
			}
			if best.dir != "" {
				choices = append(choices, best)
			}
		}
		sort.Slice(choices, func(i, j int) bool {
			a, b := choices[i], choices[j]
			if a.score != b.score {
				return a.score > b.score
			}
			if a.pos[0] != b.pos[0] {
				return a.pos[0] < b.pos[0]
			}
			if a.pos[1] != b.pos[1] {
				return a.pos[1] < b.pos[1]
			}
			return a.dir < b.dir
		})
		return choices[:min(maxSpots, len(choices))]
	}
	pickBestSpot := func(spots [][2]int, rr loadoutRanges, w vulnWin, at, retreat float64, extraRetreatOp string, extraRetreatAt float64) ([2]int, string, bool) {
		choices := pickBestSpots(spots, rr, w, at, retreat, extraRetreatOp, extraRetreatAt, 1)
		if len(choices) == 0 {
			return [2]int{}, "", false
		}
		return choices[0].pos, choices[0].dir, true
	}

	emitted := 0
	limit := view.Budget
	// Leave room for later tiers. Unused shares roll forward.
	reserve := func(later ...bool) {
		tiers := 1
		for _, active := range later {
			if active {
				tiers++
			}
		}
		limit = emitted + (view.Budget-emitted+tiers-1)/tiers
	}
	stopped := false
	emitPlan := func(p core.PlayPlan, nextState []CandidateRow, label string) bool {
		if emitted >= limit || stopped {
			return false
		}
		// A failed automatic order can still occupy a distinct plan row.
		// Free stale entries only when adding a new member would exceed MaxOps.
		if len(nextState) > view.MaxOps {
			for _, d := range sd.plan.Deploys {
				if len(nextState) <= view.MaxOps {
					break
				}
				if !landedOps[d.Operator] && d.Time == nil && slices.Contains(p.Deploys, d) {
					p, nextState = removeOpFromPlanAndState(p, nextState, d.Operator)
				}
			}
		}
		if len(nextState) > view.MaxOps || p.Validate() != nil {
			return true
		}
		emitted++
		if !emit(Move{Candidate: tacticalCandidate{
			state: nextState,
			plan:  p,
			label: label,
		}}) {
			stopped = true
			return false
		}
		return emitted < limit
	}

	resolveRange := func(bc CandidateRow) loadoutRanges {
		rr := resolvedRanges(bc, view.Roster)
		if len(rr.active) == 0 && len(bc.activeCells) > 0 {
			active := make([]Cell, len(bc.activeCells))
			for i, c := range bc.activeCells {
				active[i] = Cell(c)
			}
			basic := make([]Cell, len(bc.baseCells))
			for i, c := range bc.baseCells {
				basic[i] = Cell(c)
			}
			rr = loadoutRanges{basic: basic, active: active}
		}
		return rr
	}

	// Only schedule into a free field slot. Squad size and field capacity
	// are independent, and an operator who dies late may still fill an early slot.
	fieldLimit := view.Stage.Options.CharacterLimit
	nextEntry := func(op string, at float64, vacated string, vacatedAt float64) float64 {
		for {
			next := at
			for _, seal := range sd.v.CardSealWindows {
				if seal.Operator == op && at >= seal.Start && at < seal.End {
					next = max(next, math.Ceil((seal.End+0.1)*10)/10)
				}
			}
			count, exit := 0, math.Inf(1)
			for _, a := range history {
				if !a.landed || a.start > at || a.end <= at || (a.name == vacated && at >= vacatedAt) {
					continue
				}
				count++
				exit = min(exit, a.end)
			}
			if fieldLimit > 0 && count >= fieldLimit {
				next = max(next, math.Ceil((exit+0.1)*10)/10)
			}
			if next == at || next >= sd.v.Elapsed {
				return next
			}
			at = next
		}
	}

	type stalledDepMove struct {
		plan  core.PlayPlan
		state []CandidateRow
		label string
	}
	collectStalledDependent := func(basePlan core.PlayPlan, baseState []CandidateRow, bc CandidateRow, minReady float64, extraRetreatOp string, extraRetreatAt float64, labelPrefix string) []stalledDepMove {
		var moves []stalledDepMove
		spots := rangedSpots
		if view.Roles[bc.Operator].IsMelee {
			spots = meleeSpots
		}
		rr := resolveRange(bc)

		sk := skills[bc.Operator][bc.Skill]
		for _, w := range stalledDepWins {
			proposed := math.Ceil(max(minReady, w.open+0.5)*10) / 10
			at := nextEntry(bc.Operator, proposed, extraRetreatOp, extraRetreatAt)
			if at < minReady || !sk.fits(at, w.close) {
				continue
			}
			end := sk.burstEnd(w.open, w.close, at)
			for _, retreat := range []float64{end, math.Inf(1)} {
				if !math.IsInf(retreat, 1) && (sk.duration <= 0 || end <= at || end >= w.close-5) {
					continue
				}
				// Keep one burst candidate and diversify holds in case terrain blocks deployment.
				maxSpots := 1
				if math.IsInf(retreat, 1) {
					maxSpots = 4
				}
				for _, choice := range pickBestSpots(spots, rr, w, at, retreat, extraRetreatOp, extraRetreatAt, maxSpots) {
					bestPos, bestDir := choice.pos, choice.dir
					bcCopy := bc
					bcCopy.Position, bcCopy.Direction = bestPos, bestDir
					ord := planFromState(basePlan.Stage, []CandidateRow{bcCopy}, view.Roster).Deploys[0]
					ord.Time = &at
					p := clonePlan(basePlan)
					p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)

					if !math.IsInf(retreat, 1) {
						p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: bc.Operator, Time: retreat})
					}
					nextState := slices.Clone(baseState)
					if !slices.ContainsFunc(nextState, func(c CandidateRow) bool { return c.Operator == bc.Operator }) {
						nextState = append(nextState, bcCopy)
					}
					moves = append(moves, stalledDepMove{p, nextState, fmt.Sprintf("%s %s@%v@%.1fs", labelPrefix, bc.Operator, bestPos, at)})
				}
			}
		}
		return moves
	}

	emitStalledRoundRobin := func(queues [][]stalledDepMove) {
		// Give each operator its next choice before spending quota on fallback tiles.
		for !stopped && emitted < limit {
			remaining := false
			for i, queue := range queues {
				if len(queue) == 0 {
					continue
				}
				remaining = true
				move := queue[0]
				queues[i] = queue[1:]
				if !emitPlan(move.plan, move.state, move.label) || emitted >= limit {
					break
				}
			}
			if !remaining {
				break
			}
		}
	}

	scheduleWindows := func(
		basePlan core.PlayPlan,
		baseState []CandidateRow,
		bc CandidateRow,
		minReady float64,
		extraRetreatOp string,
		extraRetreatAt float64,
		labelPrefix string,
	) {
		spots := rangedSpots
		if view.Roles[bc.Operator].IsMelee {
			spots = meleeSpots
		}
		rr := resolveRange(bc)
		cd := view.RespawnByOp[bc.Operator]
		if cd <= 0 {
			cd = 70
		}
		sk := skills[bc.Operator][bc.Skill]
		// Identify landed specialist stints by their actual skill footprints.
		// A lane operator's automatic deployment is never a candidate for removal.
		busy := make([][]deploymentStint, len(primaryWins))
		if s.hasOnHitCounter {
			for _, a := range history {
				if !a.landed || a.name == bc.Operator || a.name == extraRetreatOp {
					continue
				}
				d := sd.plan.Deploys[a.index]
				other, ok := bestCandByOp[a.name]
				if !ok || d.Time == nil {
					continue
				}
				other.Skill, other.Mastery = d.Skill, d.Mastery
				if d.SkillLevel != nil {
					other.SkillLevel = *d.SkillLevel
				}
				fp, _ := Footprint(resolveRange(other).active, d.Direction, a.cell[0], a.cell[1])
				for k, w := range primaryWins {
					if a.start >= w.close || a.end <= w.open {
						continue
					}
					for _, cell := range fp {
						if (w.box != (bossHitbox{}) && w.box.covers(cell)) || (w.box == (bossHitbox{}) && cell == w.cell) {
							busy[k] = append(busy[k], a)
							break
						}
					}
				}
			}
		}
		for wi, w := range primaryWins {
			if emitted >= limit || stopped {
				return
			}
			pre := math.Ceil(max(minReady, w.open-min(sk.wait, 12))*10) / 10
			// Include a wider lead for seals that start just before skill readiness.
			timings := []float64{pre, math.Ceil(max(minReady, w.open-10)), math.Ceil(max(minReady, w.open+.5)*10) / 10}
			if w.open <= lastAuto {
				timings = append(timings, math.Ceil((w.open+w.close)*5)/10)
			}
			seen := map[float64]bool{}
			for _, proposed := range timings {
				at := nextEntry(bc.Operator, proposed, extraRetreatOp, extraRetreatAt)
				if seen[at] || at < minReady || !sk.fits(at, w.close) {
					continue
				}
				seen[at] = true
				p := clonePlan(basePlan)
				bcCopy := bc
				var bestPos [2]int
				var conflicts []deploymentStint
				// Fast redeploys can hold the window without losing the next one.
				early := sk.duration > 0 && cd > w.close-w.open
				ready := at
				for k := wi; k < len(primaryWins); k++ {
					win := primaryWins[k]
					if k > wi && len(busy[k]) > 0 && len(busy[wi]) == 0 && k+1 < len(primaryWins) {
						continue
					}
					land := ready
					if k > wi {
						lead := min(sk.wait, 12)
						if !early {
							lead = -.5
						}
						land = nextEntry(bc.Operator, math.Ceil(max(ready, win.open-lead)*10)/10, extraRetreatOp, extraRetreatAt)
					}
					if !sk.fits(land, win.close) {
						continue
					}
					end := win.close + .5
					if early {
						end = sk.burstEnd(win.open, win.close, land)
					} else if k+1 < len(primaryWins) {
						end = min(end, land+55)
					}
					pos, dir, ok := pickBestSpot(spots, rr, win, land, end, extraRetreatOp, extraRetreatAt)
					if !ok {
						if k == wi {
							break
						}
						continue
					}
					if k == wi {
						bestPos = pos
					}
					conflicts = append(conflicts, busy[k]...)
					bcCopy.Position, bcCopy.Direction = pos, dir
					ord := planFromState(basePlan.Stage, []CandidateRow{bcCopy}, view.Roster).Deploys[0]
					ord.Time = &land
					p.Deploys = insertTimedDeployOrdered(p.Deploys, ord)
					p.Retreats = append(p.Retreats, core.RetreatOrder{Operator: bc.Operator, Time: end})
					ready = math.Ceil((end+cd+.1)*10) / 10
				}
				if len(p.Deploys) == len(basePlan.Deploys) {
					continue
				}
				// With no reachable return there is no cooldown benefit to retreating.
				// Hold across the remaining windows when the tile stays free.
				last := len(p.Retreats) - 1
				if early || p.Retreats[last].Time >= sd.v.Elapsed-10 {
					p.Retreats = p.Retreats[:last]
				}
				for _, a := range conflicts {
					staggerWindowReturn(&p, a)
				}
				nextState := slices.Clone(baseState)
				hasInState := false
				for _, sRow := range nextState {
					if sRow.Operator == bcCopy.Operator {
						hasInState = true
						break
					}
				}
				if !hasInState {
					nextState = append(nextState, bcCopy)
				}
				if !emitPlan(p, nextState, fmt.Sprintf("%s %s@%v@%.1fs", labelPrefix, bcCopy.Operator, bestPos, at)) {
					return
				}

			}
		}
	}

	// --- Tier 1: Vacant / Unlanded / Off-Field Window Entry ---
	var tier1Ops []CandidateRow
	for _, c := range bestCandByOp {
		if !canAttackBossWindow(c) {
			continue
		}
		if !landedOps[c.Operator] {
			if len(landedOps) < view.MaxOps {
				tier1Ops = append(tier1Ops, c)
			}
		} else if !opStillAlive[c.Operator] && opReadyAt[c.Operator] > 0 && opReadyAt[c.Operator] < sd.v.Elapsed-15 {
			tier1Ops = append(tier1Ops, c)
		}
	}
	sortByBossPriority(tier1Ops)

	// Safety guards for Tier 2 & Tier 3: never vacate sole live medic or sole live stable blocker.
	liveMedics := 0
	liveMainBlockers := 0
	liveVanguards := 0
	isStableMainBlocker := func(r opRoleInfo) bool {
		return r.IsMelee && r.Block >= 2 && !r.IsVanguard && !r.NoGroundBlockOnSkill
	}
	for op := range opStillAlive {
		r := view.Roles[op]
		if r.Profession == "MEDIC" {
			liveMedics++
		}
		if isStableMainBlocker(r) {
			liveMainBlockers++
		}
		if r.IsVanguard {
			liveVanguards++
		}
	}
	isProtected := func(op string) bool {
		r := view.Roles[op]
		if r.Profession == "MEDIC" && liveMedics <= 1 {
			return true
		}
		if isStableMainBlocker(r) && liveMainBlockers <= 1 {
			return true
		}
		return false
	}

	// Pick replaceable plan victims: unlanded orders first, then redundant unprotected slots.
	var victims []string
	seenVictim := map[string]bool{}
	for _, d := range sd.plan.Deploys {
		if !landedOps[d.Operator] && !seenVictim[d.Operator] {
			seenVictim[d.Operator] = true
			victims = append(victims, d.Operator)
		}
	}
	if len(victims) == 0 {
		var redundant []CandidateRow
		for op := range landedOps {
			if isProtected(op) {
				continue
			}
			r := view.Roles[op]
			if r.IsVanguard && liveVanguards < 2 {
				continue
			}
			if bc, ok := bestCandByOp[op]; ok {
				redundant = append(redundant, bc)
			} else {
				redundant = append(redundant, CandidateRow{Operator: op})
			}
		}
		sort.SliceStable(redundant, func(i, j int) bool {
			if opBossScore(redundant[i]) == opBossScore(redundant[j]) {
				return redundant[i].Operator < redundant[j].Operator
			}
			return opBossScore(redundant[i]) < opBossScore(redundant[j])
		})
		for _, r := range redundant {
			if !seenVictim[r.Operator] {
				seenVictim[r.Operator] = true
				victims = append(victims, r.Operator)
			}
		}
	}

	// --- Tier 2: Full-Field Vacate & Pivot ---
	var benchOrUnlanded, pivotOps []CandidateRow
	var liveVgs []string

	if len(landedOps) >= view.MaxOps || (view.Stage.Options.CharacterLimit > 0 && len(landedOps) >= view.Stage.Options.CharacterLimit) {
		// Priority A: Vacate a live DP vanguard deployed >= 45s to bring in an unlanded/bench high-DPH op.
		for _, c := range bestCandByOp {
			if !canAttackBossWindow(c) || landedOps[c.Operator] {
				continue
			}
			benchOrUnlanded = append(benchOrUnlanded, c)
		}
		sortByBossPriority(benchOrUnlanded)

		for op := range landedOps {
			if view.Roles[op].IsVanguard && !isProtected(op) {
				liveVgs = append(liveVgs, op)
			}
		}
		sort.SliceStable(liveVgs, func(i, j int) bool {
			if opLandedAt[liveVgs[i]] == opLandedAt[liveVgs[j]] {
				return liveVgs[i] < liveVgs[j]
			}
			return opLandedAt[liveVgs[i]] < opLandedAt[liveVgs[j]]
		})

		// Priority B: Proactively retreat an unprotected live on-field high-DPH op
		// cd+1.5s ahead of a primary window so it can pivot onto the primary target.
		for op := range opStillAlive {
			if bc, ok := bestCandByOp[op]; ok && !isProtected(op) && canAttackBossWindow(bc) {
				pivotOps = append(pivotOps, bc)
			}
		}
		sortByBossPriority(pivotOps)
	}
	// --- Tier 3: 1-for-1 Bench Swap-In ---
	var benchOps []CandidateRow
	for _, c := range bestCandByOp {
		if !canAttackBossWindow(c) || inPlanOps[c.Operator] {
			continue
		}
		benchOps = append(benchOps, c)
	}

	sortByBossPriority(benchOps)

	vacateActive := len(liveVgs) > 0 && len(benchOrUnlanded) > 0
	pivotActive := len(pivotOps) > 0
	// A bench entry with room in both squad and field already has Tier 1.
	fieldFull := view.Stage.Options.CharacterLimit > 0 && len(opStillAlive) >= view.Stage.Options.CharacterLimit
	swapActive := len(benchOps) > 0 && len(victims) > 0 && (len(sd.state) >= view.MaxOps || fieldFull)

	// Tier 1
	reserve(vacateActive, pivotActive, swapActive)
	// Clear stalled dependent targets first if they are blocking primary windows.
	var queues [][]stalledDepMove
	for _, bc := range tier1Ops {
		if len(stalledDepWins) == 0 || emitted >= limit || stopped {
			break
		}
		minReady := lastAuto + 1.0
		if landedOps[bc.Operator] && opReadyAt[bc.Operator] > minReady {
			minReady = opReadyAt[bc.Operator]
		}
		basePlan := *sd.plan
		if inPlanOps[bc.Operator] && !landedOps[bc.Operator] {
			basePlan = stripOpDeploys(basePlan, bc.Operator)
		}

		if moves := collectStalledDependent(basePlan, sd.state, bc, minReady, "", 0, "策略清理联动目标"); len(moves) > 0 {
			queues = append(queues, moves)
		}
	}

	// In mixed windows keep the opening stalled sweep bounded so primary
	// attacks can use the rest of this tier's share.
	tierLimit := limit
	if len(primaryWins) > 0 {
		limit = min(limit, max(len(queues), (view.Budget+3)/4))
	}
	emitStalledRoundRobin(queues)
	limit = tierLimit
	beforePrimary := emitted

	for _, bc := range tier1Ops {
		if emitted >= limit || stopped {
			break
		}
		minReady := opReadyAt[bc.Operator]
		basePlan := *sd.plan
		if inPlanOps[bc.Operator] && !landedOps[bc.Operator] {
			basePlan = stripOpDeploys(basePlan, bc.Operator)
		}
		scheduleWindows(basePlan, sd.state, bc, minReady, "", 0, "策略空位切窗")
	}

	// Reuse the reserved primary slots if no primary attack was feasible.
	if emitted == beforePrimary && emitted < limit {
		emitStalledRoundRobin(queues)
	}

	if emitted >= view.Budget || stopped {
		return
	}

	// Tier 2A
	reserve(pivotActive, swapActive)
	for _, vg := range liveVgs {
		if emitted >= limit || stopped {
			break
		}
		var queues [][]stalledDepMove
		for _, bc := range benchOrUnlanded {
			var moves []stalledDepMove
			if emitted >= limit || stopped {
				break
			}

			var previousRetreat float64
			for _, w := range stalledDepWins {
				retVg := math.Ceil(max(opLandedAt[vg]+45, w.open-11)*10) / 10
				if emitted >= limit || stopped {
					break
				}
				if retVg == previousRetreat {
					continue
				}

				if retVg >= w.close-15 || retVg >= sd.v.Elapsed-15 {
					continue
				}
				active := slices.ContainsFunc(history, func(a deploymentStint) bool {
					return a.landed && a.name == vg && retVg < a.end && (retVg >= a.start+1 || (math.IsInf(a.end, 1) && retVg >= a.start))
				})
				if !active {
					continue
				}
				basePlan := stripOpDeploys(*sd.plan, bc.Operator)
				baseState := sd.state
				// Retreat frees only a field slot. A full squad must also
				// replace an unprotected teammate while keeping the vanguard.
				if !inPlanOps[bc.Operator] && len(baseState) >= view.MaxOps {
					idx := slices.IndexFunc(victims, func(op string) bool { return op != vg })
					if idx < 0 {
						break
					}
					basePlan, baseState = removeOpFromPlanAndState(basePlan, baseState, victims[idx])
				}
				basePlan.Retreats = append(basePlan.Retreats, core.RetreatOrder{Operator: vg, Time: retVg})
				moves = append(moves, collectStalledDependent(basePlan, baseState, bc, max(lastAuto+1, retVg+0.5), vg, retVg, fmt.Sprintf("策略撤先锋%s腾位清理联动目标", vg))...)
				previousRetreat = retVg
			}
			queues = append(queues, moves)
		}
		emitStalledRoundRobin(queues)
		for _, bc := range benchOrUnlanded {
			if stopped || emitted >= limit {
				break
			}
			for _, w := range primaryWins {
				if emitted >= limit || stopped {
					break
				}
				if w.open-opLandedAt[vg] < 45.0 {
					continue
				}
				retVg := math.Ceil(max(opLandedAt[vg]+45.0, w.open-11.0)*10) / 10
				if !opStillAlive[vg] {
					active := false
					for _, a := range history {
						if a.landed && a.name == vg && retVg >= a.start+45 && retVg < a.end {
							active = true
							break
						}
					}
					if !active {
						continue
					}
				}
				if retVg >= w.close-8.0 || retVg >= sd.v.Elapsed-15 {
					continue
				}
				basePlan := clonePlan(*sd.plan)
				if inPlanOps[bc.Operator] && !landedOps[bc.Operator] {
					basePlan = stripOpDeploys(basePlan, bc.Operator)
				}
				basePlan.Retreats = append(basePlan.Retreats, core.RetreatOrder{Operator: vg, Time: retVg})
				scheduleWindows(basePlan, sd.state, bc, max(lastAuto+1.0, retVg+0.5), vg, retVg, fmt.Sprintf("策略撤先锋%s腾位切窗", vg))
				break
			}
		}
	}

	// Tier 2B
	reserve(swapActive)
	queues = nil
	for _, bc := range pivotOps {
		if emitted >= limit || stopped {
			break
		}
		cd := view.RespawnByOp[bc.Operator]
		if cd <= 0 {
			cd = 70
		}

		var moves []stalledDepMove
		var previousRetreat float64
		for _, w := range stalledDepWins {
			retEarly := math.Ceil(max(opLandedAt[bc.Operator]+20, 20, w.open-cd-1.5)*10) / 10
			if emitted >= limit || stopped {
				break
			}
			if retEarly == previousRetreat {
				continue
			}

			readyAt := math.Ceil((retEarly+cd+0.5)*10) / 10
			if retEarly >= w.close-cd-15 || readyAt >= w.close-15 || readyAt >= sd.v.Elapsed-15 ||
				!skills[bc.Operator][bc.Skill].fits(readyAt, w.close) {
				continue
			}
			basePlan := clonePlan(*sd.plan)
			basePlan.Retreats = append(basePlan.Retreats, core.RetreatOrder{Operator: bc.Operator, Time: retEarly})
			moves = append(moves, collectStalledDependent(basePlan, sd.state, bc, max(lastAuto+1, readyAt), bc.Operator, retEarly, "策略主动撤退转场清理联动目标")...)
			previousRetreat = retEarly
		}
		queues = append(queues, moves)
	}
	emitStalledRoundRobin(queues)
	for _, bc := range pivotOps {
		if stopped || emitted >= limit {
			break
		}
		cd := view.RespawnByOp[bc.Operator]
		if cd <= 0 {
			cd = 70
		}
		for _, w := range primaryWins {
			if emitted >= limit || stopped {
				break
			}
			retEarly := math.Floor((w.open-cd-1.5)*10) / 10
			if retEarly <= opLandedAt[bc.Operator]+20.0 || retEarly <= 20.0 {
				continue
			}
			basePlan := clonePlan(*sd.plan)
			basePlan.Retreats = append(basePlan.Retreats, core.RetreatOrder{Operator: bc.Operator, Time: retEarly})
			readyAt := math.Ceil((retEarly+cd+0.5)*10) / 10
			scheduleWindows(basePlan, sd.state, bc, max(lastAuto+1.0, readyAt), bc.Operator, retEarly, "策略主动撤退转场")
		}
	}

	if emitted >= view.Budget || stopped {
		return
	}

	// Tier 3
	reserve()
	for _, victim := range victims {
		if emitted >= view.Budget || stopped {
			return
		}
		swappedPlan, swappedState := removeOpFromPlanAndState(*sd.plan, sd.state, victim)
		var queues [][]stalledDepMove
		if len(stalledDepWins) > 0 {
			for _, bc := range benchOps {
				queues = append(queues, collectStalledDependent(swappedPlan, swappedState, bc, 0, victim, 0, fmt.Sprintf("策略板凳替换%s清理联动目标", victim)))
			}
			emitStalledRoundRobin(queues)
		}
		for _, bc := range benchOps {
			if emitted >= view.Budget || stopped {
				return
			}

			scheduleWindows(swappedPlan, swappedState, bc, 0, victim, 0, fmt.Sprintf("策略板凳替换%s切窗", victim))
		}
	}
}

// finalWindowExtensions only moves the last retreat of a timed attacker.
// Leave cooldown-dependent returns intact. Try individual changes before
// combining them because more hits can also shorten a vulnerability window.
func finalWindowExtensions(p core.PlayPlan, v *Verdict) []core.PlayPlan {
	enc := buildEncounterFromVerdict(v)
	if !matchPRTSLinkedRebirth(enc) {
		return nil
	}
	// History is sorted by observed start, not by the plan's order index.
	last := map[string]deploymentStint{}
	for _, a := range deploymentHistory(p, v) {
		last[a.name] = a
	}
	var plans []core.PlayPlan
	combined := clonePlan(p)
	for i := len(p.Retreats) - 1; i >= 0 && len(plans) < 4; i-- {
		r := p.Retreats[i]
		a, ok := last[r.Operator]
		if !ok || p.Deploys[a.index].Time == nil {
			continue
		}
		if !a.landed || math.IsInf(a.end, 1) || actionFrame(a.end) != actionFrame(r.Time) {
			continue
		}
		for _, w := range v.VulnerabilityWindows {
			target, ok := enc.BossTargets[w.EnemyIndex]
			if !ok || target.ConditionalRebirth || w.Close == nil || w.Open > r.Time || *w.Close <= r.Time+1 {
				continue
			}
			candidate := clonePlan(p)
			candidate.Retreats[i].Time = *w.Close + 0.5
			combined.Retreats[i] = candidate.Retreats[i]
			plans = append(plans, candidate)
			break
		}
	}
	if len(plans) > 1 {
		plans = append(plans, combined)
	}
	return plans
}
