package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"

	"rios-sim/core"
)

// --- Plan Signatures and Tactical Orders ---

func planCacheSignature(p core.PlayPlan) string {
	b, err := json.Marshal(struct {
		D     []core.DeployOrder       `json:"d"`
		R     []core.RetreatOrder      `json:"r"`
		S     []core.SkillOrder        `json:"s"`
		E     []core.EntityDeployOrder `json:"e,omitempty"`
		Stops []core.SkillStopOrder    `json:"stops,omitempty"`
		DS    []core.DeviceSkillOrder  `json:"ds,omitempty"`
	}{D: p.Deploys, R: p.Retreats, S: p.Skills, DS: p.DeviceSkills, E: p.EntityDeploys, Stops: p.SkillStops})
	if err != nil {
		return ""
	}
	return string(b)
}

// planFromStatePreservingTactics 在重建部署序列时保留上一轮 LNS 已验证有效的手动技能轴与撤退轴，
// 防止多轮 LNS 中后续的换人/删废位/换位/残局补刀丢失前轮找到的手动开技或撤退动作。
func planFromStatePreservingTactics(stageID string, next []CandidateRow, basePlan *core.PlayPlan, roster *core.RosterRead) core.PlayPlan {
	p := planFromState(stageID, next, roster)
	if basePlan == nil {
		return p
	}
	primary := make(map[string]int, len(next))
	for i, d := range p.Deploys {
		primary[d.Operator] = i
	}
	for _, rt := range basePlan.Retreats {
		if _, ok := primary[rt.Operator]; ok {
			p.Retreats = append(p.Retreats, rt)
		}
	}
	// State contains one row per operator. Preserve initial deadlines and
	// additional timed returns (including returns after a death). A skill
	// swap applies to every deployment of the same operator.
	seen := map[string]bool{}
	for _, d := range basePlan.Deploys {
		i, ok := primary[d.Operator]
		if !ok {
			continue
		}
		if !seen[d.Operator] {
			seen[d.Operator] = true
			p.Deploys[i].Time = d.Time
			if d.Skill == p.Deploys[i].Skill {
				p.Deploys[i].AutoSkill = d.AutoSkill
			}
		} else {
			ret := p.Deploys[i]
			if ret.Skill == d.Skill {
				ret.AutoSkill = d.AutoSkill
			}
			ret.Position, ret.Direction, ret.Time = d.Position, d.Direction, d.Time
			p.Deploys = append(p.Deploys, ret)
		}
	}
	for _, sk := range basePlan.Skills {
		addManualSkill(&p, sk)
	}
	if len(basePlan.DeviceSkills) > 0 {
		p.DeviceSkills = append([]core.DeviceSkillOrder(nil), basePlan.DeviceSkills...)
	}
	return p
}

// A zero order slot means "use the equipped skill". Deployment slot zero
// resolves to S1, just as it does when binding a DeployRow.
func addManualSkill(p *core.PlayPlan, sk core.SkillOrder) bool {
	if sk.Time < 0 || math.IsNaN(sk.Time) || math.IsInf(sk.Time, 0) {
		return false
	}
	for _, other := range p.Skills {
		if sk.Operator == other.Operator && sk.Time == other.Time {
			return false
		}
	}
	idx := skillDeploymentIndex(p.Deploys, sk)
	if idx < 0 {
		return false
	}
	d := &p.Deploys[idx]
	if d.Time != nil && *d.Time > sk.Time {
		return false
	}
	slot := d.Skill
	if slot == 0 {
		slot = 1
	}
	if sk.Slot != 0 && sk.Slot != slot {
		return false
	}
	for _, rt := range p.Retreats {
		if rt.Operator == sk.Operator && rt.Time <= sk.Time && (d.Time == nil || rt.Time >= *d.Time) {
			return false
		}
	}
	d.AutoSkill = false
	p.Skills = append(p.Skills, sk)
	return true
}

// --- Batch Quotas and Seed Expansion ---

type lnsDiagnosis struct {
	HasLeaks            bool
	LeakCount           int
	FirstLeakTime       float64
	EarlyLeak           bool
	HasDeployReject     bool
	HasCostDenied       bool
	HasCardSeal         bool
	HasCivilianLoss     bool
	HasBarrage          bool
	HasDevices          bool
	TimedOutRemnant     bool
	ZeroLeakBossTimeout bool
	NearBossTimeout     bool
	NearThreeStar       bool
	HasPrimaryWindow    bool
	HasStalledDependent bool
}

func diagnoseLNSSeed(v *Verdict, enc Encounter) lnsDiagnosis {
	if v == nil {
		return lnsDiagnosis{}
	}
	first, _ := firstLeakInfo(v)
	d := lnsDiagnosis{
		HasLeaks: v.Leaks > 0, LeakCount: v.Leaks, FirstLeakTime: first,
		EarlyLeak:       (first > 0 && first <= 40) || earlyGroundLeak(v) != nil,
		HasDeployReject: len(v.DeployRejected) > 0, HasCostDenied: len(v.CostDenied) > 0,
		HasCardSeal: len(v.CardSealWindows) > 0, HasCivilianLoss: len(v.CivilianLosses) > 0,
		HasBarrage:    enc.HasScreenBarrage || barrageProgress(v).waves > 0,
		HasDevices:    len(v.deviceCells) > 0 && starsOf(v) < 3,
		NearThreeStar: v.Life > 0 && v.Leaks > 0 && v.Leaks <= 2,
	}
	remnants := v.clearableRemnants() > 0
	d.TimedOutRemnant = v.TimedOut && v.Life > 0 && remnants
	d.NearBossTimeout = !v.Won && v.Leaks <= 2 && !d.HasCivilianLoss && v.Elapsed >= 300 && (remnants || len(v.VulnerabilityWindows) > 0)
	d.ZeroLeakBossTimeout = d.NearBossTimeout && v.Leaks == 0
	for _, w := range v.VulnerabilityWindows {
		if !validBossWindow(w, v.Elapsed) {
			continue
		}
		if len(enc.BossTargets) == 0 || !enc.BossTargets[w.EnemyIndex].ConditionalRebirth {
			d.HasPrimaryWindow = true
		} else if stalledBossWindow(w, v.Elapsed) {
			d.HasStalledDependent = true
		}
	}
	return d
}

type lnsQuotas struct {
	finisher, intercept, order, swap, opt, burst, fastDrop, save, skill, tactical                            int
	remnantRedeploy, hiddenCrossing, rejectedRepair, deviceSkill, bossStrategy, barrageEscort, releaseEscort int
}

func allocateLNSBudgets(d lnsDiagnosis, small bool) lnsQuotas {
	size := func(normal, reduced int) int {
		if small {
			return reduced
		}
		return normal
	}
	q := lnsQuotas{
		finisher: size(8, 3), intercept: size(10, 4), order: size(8, 2), swap: size(8, 4), opt: size(10, 4),
		burst: size(4, 2), fastDrop: size(4, 2), save: size(4, 1), skill: size(4, 2), tactical: size(4, 2),
		hiddenCrossing: 10, releaseEscort: 2, bossStrategy: size(16, 12),
	}
	if d.HasDevices {
		q.deviceSkill = 4
	}
	if d.HasDeployReject {
		q.rejectedRepair = size(10, 5)
	}
	if d.HasBarrage && d.HasCivilianLoss {
		q.barrageEscort = 36
	}
	if d.EarlyLeak || d.HasDeployReject {
		q.fastDrop += size(4, 2)
		q.intercept += size(4, 2)
		q.order += size(2, 1)
		q.save = size(2, 1)
		q.tactical = size(2, 1)
	}
	if d.ZeroLeakBossTimeout || d.NearBossTimeout || d.HasPrimaryWindow || d.HasStalledDependent {
		switch {
		case d.HasPrimaryWindow && d.HasStalledDependent:
			q.bossStrategy = size(24, 12)
		case d.HasPrimaryWindow || d.HasStalledDependent:
			q.bossStrategy = size(18, 10)
		default:
			q.bossStrategy = size(12, 8)
		}
		if !d.HasLeaks {
			q.finisher += size(4, 2)
			q.burst += size(2, 1)
			q.skill += size(2, 1)
		}
	}
	q.remnantRedeploy = q.finisher * 2
	return q
}

type lnsOperatorGroup struct {
	name  string
	quota int
	plans []tacticalCandidate
}

type lnsBatch struct {
	limit, minOps, maxOps int
	seen                  map[string]bool
	items                 []tacticalCandidate
}

// hasAnyCellReuse reports whether any two deployments in p target the same cell.
func hasAnyCellReuse(p core.PlayPlan) bool {
	if len(p.Deploys) <= 1 {
		return false
	}
	seen := make(map[[2]int]bool, len(p.Deploys))
	for _, d := range p.Deploys {
		if seen[d.Position] {
			return true
		}
		seen[d.Position] = true
	}
	return false
}

func (b *lnsBatch) add(quota int, basePlan *core.PlayPlan, baseV *Verdict, candidates []tacticalCandidate) {
	b.fillGroups(basePlan, baseV, []lnsOperatorGroup{{quota: quota, plans: candidates}})
}

// The first pass guarantees a floor. Subsequent passes rotate in priority order.
// Advance the slice even for invalid or previously seen candidates.
func (b *lnsBatch) fillGroups(basePlan *core.PlayPlan, baseV *Verdict, groups []lnsOperatorGroup) {
	for len(b.items) < b.limit {
		before := len(b.items)
		for i := range groups {
			g := &groups[i]
			for g.quota > 0 && len(g.plans) > 0 {
				c := g.plans[0]
				g.plans = g.plans[1:]
				if b.accept(c, baseV) {
					g.quota--
					if len(b.items) >= b.limit {
						return
					}
					break
				}
			}
		}
		if len(b.items) == before {
			return
		}
	}
}

func (b *lnsBatch) accept(c tacticalCandidate, baseV *Verdict) bool {
	// State holds one row per operator. A timed return adds a
	// deployment to the plan without consuming another squad slot.
	c.state = planState(c.plan, c.state)
	if len(c.state) < b.minOps || len(c.state) > b.maxOps || c.plan.Validate() != nil {
		return false
	}
	if hasLikelyCellOverlap(c.plan, baseV) {
		return false
	}
	seenRetreat := map[core.RetreatOrder]bool{}
	duplicate := false
	for _, rt := range c.plan.Retreats {
		if seenRetreat[rt] {
			duplicate = true
			break
		}
		seenRetreat[rt] = true
	}
	if duplicate {
		return false
	}
	sig := planCacheSignature(c.plan)
	if sig == "" || b.seen[sig] {
		return false
	}
	b.seen[sig] = true
	b.items = append(b.items, c)
	return true
}

func (pool *lnsBatch) addSeed(st *Stage, sd scoredState, baseCands, fallbackCands []CandidateRow,
	roles map[string]opRoleInfo, altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool, leakIdx *leakRouteIndex, respawnByOp map[string]float64,
	roster *core.RosterRead, small bool) {
	respawnByOp = sd.v.cooldowns(respawnByOp)
	enc := buildEncounterFromVerdict(sd.v)
	diag := diagnoseLNSSeed(sd.v, enc)
	q := allocateLNSBudgets(diag, small)
	var groups []lnsOperatorGroup
	queue := func(name string, quota int, plans []tacticalCandidate) {
		if quota > 0 && len(plans) > 0 {
			groups = append(groups, lnsOperatorGroup{name, quota, plans})
		}
	}
	gap := buildOpeningGapCandidates(st, sd, roles, leakIdx, roster, pool.maxOps)
	queue("openingGap", len(gap), gap)
	queue("hiddenCrossing", q.hiddenCrossing, hiddenCrossings(st, sd, roles, altSkills, leakIdx, roster, pool.maxOps))
	support := ""
	if leakIdx != nil {
		support = leakIdx.support
	}
	if sd.v != nil {
		for _, b := range ResolveBossStrategies(enc) {
			budget := q.bossStrategy
			if b.Family == FamilyBarrageEscort {
				budget = q.barrageEscort
			}
			if budget <= 0 {
				continue
			}
			var strategyMoves []tacticalCandidate
			b.Strategy.Propose(SearchView{
				Stage:       st,
				Seed:        sd,
				BaseCands:   baseCands,
				Roles:       roles,
				RespawnByOp: respawnByOp,
				AllyPool:    allyPool,
				Roster:      roster,
				MaxOps:      pool.maxOps,
				Support:     support,
				Targets:     b.Targets,
				Budget:      budget,
			}, func(m Move) bool {
				strategyMoves = append(strategyMoves, m.Candidate)
				return len(strategyMoves) < budget
			})
			queue(string(b.Family), budget, strategyMoves)
		}
	}
	queue("releaseEscort", q.releaseEscort, releaseEscorts(sd))
	// Generate beyond each allocation so a previously evaluated prefix
	// doesn't spend the quota. Only validated, novel plans consume slots.
	if (diag.TimedOutRemnant || diag.NearBossTimeout) && len(sd.state) < pool.maxOps {
		queue("finisher", q.finisher, buildRemnantFinisherCandidates(st, sd, baseCands, roles, roster, pool.limit))
	}
	if q.rejectedRepair > 0 {
		queue("rejectedRepair", q.rejectedRepair, buildRejectedDeployRepairCandidates(st, sd, baseCands, fallbackCands, allyPool, roles, roster))
	}
	if q.deviceSkill > 0 {
		queue("deviceSkill", q.deviceSkill, buildDeviceSkillCandidates(st, sd, q.deviceSkill*2))
	}
	if diag.NearBossTimeout && diag.LeakCount <= 1 {
		queue("remnantRedeploy", q.remnantRedeploy, buildZeroLeakRemnantRedeployCandidates(st, sd, baseCands, roles, respawnByOp, roster, pool.maxOps, min(pool.limit, q.remnantRedeploy), support))
	}
	queue("medicRescue", q.save, buildMedicRescueCandidates(st, sd, allyPool, roles, roster, pool.maxOps))
	queueFastDrops := func() {
		queue("fastDrop", q.fastDrop, buildLeakRouteFastDropCandidates(st, sd, roles, leakIdx, respawnByOp, roster, pool.maxOps, pool.limit))
	}
	earlyDrop := diag.HasLeaks && diag.EarlyLeak
	if diag.HasLeaks {
		reserves := reserveFire(sd, leakIdx, roster, pool.maxOps)
		quota := q.intercept * 2
		prioritizeReserve(reserves, quota, support, roles)
		queue("reserveFire", quota, reserves)
		queue("frontVanguards", q.order, frontVanguards(st, sd, baseCands, roles, roster, pool.maxOps))
		queue("gapDrops", q.fastDrop*2, gapDrops(sd, leakIdx, respawnByOp, roles, pool.limit))
		if earlyDrop {
			queueFastDrops()
		}
		queue("routeReturns", q.fastDrop*2, routeReturnsWithMedic(st, sd, roles, allyPool, leakIdx, respawnByOp, pool.limit))
		if len(sd.v.LeakPaths) > 0 {
			queue("pairedFire", q.burst, pairedFire(st, sd, roles, leakIdx, roster, pool.maxOps, pool.limit))
		}
		queue("intercept", q.intercept, buildLeakInterceptAndMedicCandidates(st, sd, roles, allyPool, leakIdx, roster, pool.maxOps, pool.limit))
	}
	queue("order", q.order, buildOrderSwapCandidates(st, sd, roles, roster, pool.limit))
	queue("swap", q.swap, buildOpAndSkillSwapCandidates(st, sd, baseCands, roles, altSkills, allyPool, leakIdx, roster, pool.limit))
	queue("opt", q.opt, buildOneOptLNSCandidates(st, sd, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, roster, pool.limit))
	queue("burst", q.burst, buildCoordinatedBurstAndHealSkillCandidates(st, sd, roles, roster, pool.limit))
	if !earlyDrop {
		queueFastDrops()
	}
	queue("save", q.save, buildCrisisRetreatSaveCandidates(st, sd, roles, allyPool, respawnByOp, roster, pool.limit))
	queue("skill", q.skill, buildManualSkillTimingCandidates(st, sd, roles, roster, pool.limit))
	queue("tactical", q.tactical, buildTacticalRefinements(st, sd, baseCands, fallbackCands, roles, respawnByOp, roster, pool.limit))

	pool.fillGroups(sd.plan, sd.v, groups)
}

// --- LNS Loop, Reduction and Elite Seeds ---

// refineWithV5LNS 执行最多 3 轮递增局部邻域搜索（顺序重排 + 1-opt 换位/拦截/换技 + 手动技能轴 + 撤退再部署）。
// 每轮并行求值并复用去重缓存，首个 3★ 立即早停，无严格提升即提前收敛；
// 同时内置慢关卡墙钟预算保护（总墙钟上限 14s，单轮超 4s 自动缩批），避免长时限关卡超时。
func refineWithV5LNS(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	minOps, maxOps int,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
) (*scoredState, int, string) {
	return refineWithV5LNSWithBudget(parent, st, seeds, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, minOps, maxOps, 0, evalPlan)
}

// The batch index breaks exact rank ties independently of worker scheduling.
// The incumbent wins ties against the batch (index -1).
type lnsReduction struct {
	baseline, winner scoredState
	index            int
}

func newLNSReduction(seed scoredState) lnsReduction {
	return lnsReduction{baseline: seed, winner: seed, index: -1}
}

func (r *lnsReduction) admissible(v *Verdict) bool {
	b := r.baseline.v
	return len(v.CostDenied) <= len(b.CostDenied) && len(v.DeployRejected) <= len(b.DeployRejected)
}

func (r *lnsReduction) consider(sc scoredState, index int) bool {
	if !r.admissible(sc.v) {
		return false
	}
	if sc.key.better(r.winner.key) || (!r.winner.key.better(sc.key) && index < r.index) {
		r.winner, r.index = sc, index
	}
	return true
}

func lnsSeedSignature(sc scoredState) string {
	if sc.plan != nil {
		if s := planCacheSignature(*sc.plan); s != "" {
			return s
		}
	}
	return exactOrderSig(sc.state)
}

// bossEliteSeeds maintains a protected multi-lane exploratory archive across
// LNS rounds (always anchored on best, independent of worker completion order):
//  1. Best overall legal incumbent (best)
//  2. Independent leak-repair lane (strictly fewer leaks or later first leak
//     than best, never evicted by a high-progress leaky plan)
//  3. Combined strategy progress lane (falls back to bossNetProgress)
//  4. Cycle-diversity lane (distinct retreat/redeploy cycle plan so a
//     first-window move that enables a later second window survives)
func bossEliteSeeds(best scoredState, batch []scoredState, used map[string]bool) []scoredState {
	seeds := []scoredState{best}
	if best.v == nil || best.v.Won || len(best.v.CivilianLosses) > 0 || best.v.Elapsed < 300 {
		return seeds
	}
	bestSig := lnsSeedSignature(best)
	picked := map[string]bool{bestSig: true}
	bestFirstLeak := extractVerdictFacts(best.v).firstLeakTime
	strategyProgress := func(v *Verdict) float64 {
		if v == nil {
			return 0
		}
		enc := buildEncounterFromVerdict(v)
		bindings := ResolveBossStrategies(enc)
		if len(bindings) > 0 {
			var total float64
			for _, b := range bindings {
				total += b.Strategy.Progress(Trace{Verdict: v}, b.Targets).PrimaryProgress
			}
			return total
		}
		return v.bossNetProgress()
	}

	var leakAlt, progAlt, cycleAlt scoredState
	var bestProg float64
	var bestLeakFirst float64 = -1
	bestLeakCount := best.v.Leaks + 1

	for _, sc := range batch {
		if sc.v == nil || len(sc.v.CivilianLosses) > 0 {
			continue
		}
		sig := lnsSeedSignature(sc)
		if picked[sig] || used[sig] {
			continue
		}
		// Lane 2: independent leak-repair lane
		if best.v.Leaks > 0 && sc.v.Leaks <= best.v.Leaks {
			fl := extractVerdictFacts(sc.v).firstLeakTime
			if sc.v.Leaks < bestLeakCount ||
				(sc.v.Leaks == bestLeakCount && fl > bestLeakFirst && (sc.v.Leaks < best.v.Leaks || fl > bestFirstLeak+0.5)) {
				leakAlt, bestLeakCount, bestLeakFirst = sc, sc.v.Leaks, fl
			}
		}
		// Lane 3: primary boss net-progress lane (consumes BossStrategy.Progress when matched)
		if !(sc.v.Leaks > best.v.Leaks+1 && sc.key.bossProgressBucket <= best.key.bossProgressBucket) {
			p := strategyProgress(sc.v)
			if p > bestProg {
				progAlt, bestProg = sc, p
			}
		}
		// Lane 4: cycle-diversity lane (plan with timed retreat/redeploy cycle)
		if sc.plan != nil && best.plan != nil && len(sc.plan.Retreats) > len(best.plan.Retreats) && sc.v.Leaks <= best.v.Leaks+1 {
			if cycleAlt.v == nil || strategyProgress(sc.v) > strategyProgress(cycleAlt.v) {
				cycleAlt = sc
			}
		}
	}
	for _, cand := range []scoredState{leakAlt, progAlt, cycleAlt} {
		if cand.v == nil {
			continue
		}
		sig := lnsSeedSignature(cand)
		if picked[sig] {
			continue
		}
		picked[sig] = true
		used[sig] = true
		seeds = append(seeds, cand)
	}
	return seeds
}

func lnsWaveRepairLimits(v *Verdict) (survival, wave int) {
	if v == nil || v.Elapsed < 300 {
		return 32, 120
	}
	// Long simulations must leave time for the rest of the neighborhood.
	if v.Leaks <= 1 {
		return 8, 24
	}
	return 12, 24
}

func refineWithV5LNSWithBudget(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	altSkills map[string][]altSkillChoice,
	allyPool *allyCoveragePool,
	leakIdx *leakRouteIndex,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	minOps, maxOps int,
	budgetOverride time.Duration,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
	accounting ...*SolveStats,
) (*scoredState, int, string) {
	if len(seeds) == 0 {
		return nil, 0, ""
	}
	best := seeds[0]
	localBest := best
	bestLabel := ""
	localLabel := ""
	totalEvals := 0
	seenPlans := make(map[string]bool, 128)
	for _, s := range seeds {
		if s.plan != nil {
			seenPlans[planCacheSignature(*s.plan)] = true
		}
	}

	maxRounds := 3
	if best.v != nil && best.v.TimedOut && best.v.Life > 0 {
		maxRounds = 5
	}
	const defaultPerRound = 56
	const slowPerRound = 22
	maxLNSWallTime := 14 * time.Second
	if len(best.state) >= 6 || best.v != nil && best.v.TimedOut {
		maxLNSWallTime = 22 * time.Second
	}
	if budgetOverride > 0 {
		maxLNSWallTime = budgetOverride
		if maxLNSWallTime >= 35*time.Second && maxRounds < 9 {
			maxRounds = 9
		}
	}
	slowRoundThreshold := 4 * time.Second
	if scaled := maxLNSWallTime / 6; scaled > slowRoundThreshold {
		slowRoundThreshold = scaled
	}

	rootCtx := parent
	baseWallTime := maxLNSWallTime
	const maxExtensions = 2
	extensionsUsed := 0
	extGrant, hardCap := baseWallTime, 2*baseWallTime
	if baseWallTime >= 30*time.Second {
		extGrant, hardCap = 45*time.Second, baseWallTime+60*time.Second
	}
	lnsStart := time.Now()
	stats := &SolveStats{}
	if len(accounting) > 0 {
		stats = accounting[0]
	}

	maxPerRound := defaultPerRound
	curSeeds := seeds
	if len(curSeeds) > 2 {
		curSeeds = curSeeds[:2]
	}

	maxBreakthroughHops := 2
	if maxLNSWallTime >= 45*time.Second {
		maxBreakthroughHops = 4
	}
	breakthroughUsed := 0
	nextUnusedSeedIdx := len(curSeeds)
	usedBossSeeds := map[string]bool{}
	usedBreakthroughSigs := make(map[string]bool, len(seeds)+4)
	for _, s := range seeds {
		usedBreakthroughSigs[lnsSeedSignature(s)] = true
	}

	finisherPending := false
	for round := 0; round < maxRounds || finisherPending; round++ {
		if rootCtx.Err() != nil {
			break
		}
		finishOnly := finisherPending
		finisherPending = false
		if !finishOnly && round > 0 && time.Since(lnsStart) >= maxLNSWallTime {
			break
		}
		roundStart := time.Now()
		roundCtx, stopRound := context.WithDeadline(rootCtx, lnsStart.Add(maxLNSWallTime))
		pool := lnsBatch{limit: maxPerRound, minOps: minOps, maxOps: maxOps, seen: seenPlans}
		skipWaveRepairs := round > 0 && curSeeds[0].v != nil && curSeeds[0].v.Leaks <= 1 && (barrageProgress(curSeeds[0].v).waves > 0 || (round > 1 && curSeeds[0].v.Elapsed >= 300))
		if !finishOnly && !skipWaveRepairs && maxLNSWallTime >= 30*time.Second && time.Since(lnsStart) < maxLNSWallTime*3/4 {
			// Run survival bench swaps ahead of wave repositioning and cap wave
			// batch size so multi-round LNS can iterate instead of burning the
			// entire wall budget in round 0.
			survLimit, waveLimit := lnsWaveRepairLimits(curSeeds[0].v)
			if surv := waveBenchSurvivalRepairs(st, curSeeds[0], baseCands, roles, allyPool, roster); len(surv) > 0 {
				pool.limit += survLimit
				pool.add(survLimit, curSeeds[0].plan, curSeeds[0].v, surv)
			}
			if wave := waveRepairs(st, curSeeds[0], roles, leakIdx, roster); len(wave) > 0 {
				pool.limit += waveLimit
				pool.add(waveLimit, curSeeds[0].plan, curSeeds[0].v, wave)
			}
		}
		roundLimit := maxPerRound + len(pool.items)
		pool.limit = roundLimit
		if finishOnly {
			// The final repair may have consumed the entire round. Give the
			// newly discovered endgame one bounded pass, independent of depth.
			pool.add(4, best.plan, best.v, buildRemnantFinisherCandidates(st, best, baseCands, roles, roster, pool.limit))
		} else {
			reserved := false
			for idx, sd := range curSeeds {
				if len(pool.items) >= roundLimit {
					break
				}
				// Reserve a few slots for the alternate seed. Return unused slots
				// to the primary seed without marking unevaluated plans as seen.
				if idx == 0 && len(curSeeds) > 1 {
					pool.limit = roundLimit - maxPerRound/8
				}
				pool.addSeed(st, sd, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, maxPerRound == slowPerRound || idx > 0)
				if idx == 0 && len(pool.items) == pool.limit {
					reserved = true
				}
				pool.limit = roundLimit
			}
			if reserved && len(pool.items) < roundLimit {
				pool.addSeed(st, curSeeds[0], baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, maxPerRound == slowPerRound)
			}
		}
		batch := pool.items
		if len(batch) == 0 || roundCtx.Err() != nil {
			stopRound()
			break
		}

		type resItem struct {
			why   string
			index int
			cand  tacticalCandidate
			plan  *core.PlayPlan
			v     *Verdict
			err   error
		}
		outc := make(chan resItem, len(batch))
		jobs := make(chan int, len(batch))
		workers := runtime.NumCPU()
		// Full-horizon simulations compete for memory bandwidth. Run the
		// targeted prefix with limited concurrency so it finishes before
		// the shared deadline instead of cancelling every long evaluation.
		if best.v != nil && best.v.TimedOut {
			workers = min(workers, 4)
		}
		if workers < 1 {
			workers = 1
		}
		if workers > len(batch) {
			workers = len(batch)
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					if roundCtx.Err() != nil {
						return
					}
					c := batch[i]
					p, v, why, err := evalPlan(roundCtx, c.plan)
					outc <- resItem{why: why, index: i, cand: c, plan: p, v: v, err: err}
				}
			}()
		}
		go func() {
			defer close(jobs)
			for i := range batch {
				select {
				case <-roundCtx.Done():
					return
				case jobs <- i:
				}
			}
		}()
		go func() {
			wg.Wait()
			close(outc)
		}()

		prevBest := best
		wasLeaking := localBest.v != nil && localBest.v.Leaks > 0
		bestFirstLeak, _ := firstLeakInfo(localBest.v)
		reduction := newLNSReduction(localBest)
		eliteBatch := make([]scoredState, len(batch))
		btIndex := len(batch)
		hasBreakthrough := false
		var bestBreakthrough scoredState
		bestBTFirstLeak := 0.0
		// Drain late completions at the internal deadline, but never wait for
		// them past caller cancellation. outc can hold the entire batch.
	reduce:
		for {
			var r resItem
			var ok bool
			select {
			case <-rootCtx.Done():
				break reduce
			case r, ok = <-outc:
				if !ok {
					break reduce
				}
			}
			if !stats.record("lns/"+r.cand.label, r.why, r.v, r.err) {
				continue
			}
			totalEvals++
			// A failed timed order can incidentally improve the verdict.
			// Do not select a plan that introduces new cost/deploy rejections
			// beyond what the seed already had.
			sc := scoredState{
				key:   rankOf(r.v),
				state: r.cand.state,
				plan:  r.plan,
				v:     r.v,
			}
			if !reduction.consider(sc, r.index) {
				continue
			}
			eliteBatch[r.index] = sc
			if !finishOnly && localBest.v != nil && localBest.v.Leaks > 0 {
				candFirstLeak, _ := firstLeakInfo(sc.v)
				delayThresh := 8.0
				if localBest.v.Life > 0 {
					// 临门一脚（2★/1★ 仅差 1~2 漏）：推迟首漏 >=4s 或降漏（哪怕暂未获胜）也作为跳板种子
					delayThresh = 4.0
				}
				isBreakthrough := sc.v.Leaks < localBest.v.Leaks ||
					(bestFirstLeak > 0 && candFirstLeak >= bestFirstLeak+delayThresh &&
						(localBest.v.Life > 0 || sc.v.Leaks <= localBest.v.Leaks)) ||
					(localBest.v.Life == 0 && sc.v.Leaks <= localBest.v.Leaks && sc.v.Elapsed >= localBest.v.Elapsed+8.0)
				if isBreakthrough && !usedBreakthroughSigs[lnsSeedSignature(sc)] {
					if !hasBreakthrough ||
						sc.v.Leaks < bestBreakthrough.v.Leaks ||
						(sc.v.Leaks == bestBreakthrough.v.Leaks && candFirstLeak > bestBTFirstLeak) ||
						(sc.v.Leaks == bestBreakthrough.v.Leaks && candFirstLeak == bestBTFirstLeak && (sc.key.better(bestBreakthrough.key) || (!bestBreakthrough.key.better(sc.key) && r.index < btIndex))) {
						btIndex = r.index
						bestBreakthrough = sc
						bestBTFirstLeak = candFirstLeak
						hasBreakthrough = true
					}
				}
			}
		}
		stopRound()
		roundElapsed := time.Since(roundStart)
		improved := reduction.index >= 0
		bestUpdated := false
		if improved {
			localBest = reduction.winner
			localLabel = batch[reduction.index].label
			if localBest.key.better(best.key) {
				best = localBest
				bestUpdated = true
				bestLabel = localLabel
			}
		}
		if starsOf(best.v) == 3 {
			return &best, totalEvals, bestLabel
		}
		if finishOnly || rootCtx.Err() != nil {
			break
		}
		// A completed evaluation may arrive just after the round deadline.
		// Only global progress earns time, never an alternate seed's local gain.
		if improved && bestUpdated && prevBest.v != nil && extensionsUsed < maxExtensions && maxLNSWallTime < hardCap {
			prev, next := prevBest.v, best.v
			majorBreakthrough := (next.Elapsed >= 300 && next.Elapsed-prev.Elapsed >= 100) ||
				(len(next.VulnerabilityWindows) > 0 && len(prev.VulnerabilityWindows) == 0) ||
				(prev.Leaks > 0 && next.Leaks < prev.Leaks)
			remaining := time.Until(lnsStart.Add(maxLNSWallTime))
			minNeeded := max(2*roundElapsed, min(20*time.Second, baseWallTime/2))
			if majorBreakthrough && remaining < minNeeded {
				targetWall := min(hardCap, time.Since(lnsStart)+extGrant)
				if targetWall > maxLNSWallTime {
					maxLNSWallTime = targetWall
					extensionsUsed++
					if maxRounds < round+4 {
						maxRounds = min(18, round+4)
					}
				}
			}
		}
		curSeeds = bossEliteSeeds(localBest, eliteBatch, usedBossSeeds)
		diag := diagnoseLNSSeed(localBest.v, buildEncounterFromVerdict(localBest.v))
		if !improved && len(curSeeds) == 1 {
			if hasBreakthrough && breakthroughUsed < maxBreakthroughHops && localBest.v != nil && localBest.v.Leaks > 0 {
				breakthroughUsed++
				usedBreakthroughSigs[lnsSeedSignature(bestBreakthrough)] = true
				if !diag.NearThreeStar && time.Since(roundStart) >= slowRoundThreshold {
					maxPerRound = slowPerRound
				}
				curSeeds = []scoredState{bestBreakthrough, localBest}
				continue
			}
			// Independent multi-start restart on an untried Beam seed when stuck
			// in a losing local optimum with sufficient wall-clock budget left.
			if best.v != nil && !best.v.Won && best.v.Leaks >= 2 && nextUnusedSeedIdx < len(seeds) && time.Since(lnsStart)+15*time.Second < maxLNSWallTime {
				altSeed := seeds[nextUnusedSeedIdx]
				nextUnusedSeedIdx++
				localBest = altSeed
				localLabel = ""
				breakthroughUsed = 0
				curSeeds = []scoredState{altSeed}
				maxPerRound = defaultPerRound
				if round+4 > maxRounds && maxRounds < 18 {
					maxRounds = min(18, round+4)
				}
				continue
			}
			break
		}
		finisherPending = wasLeaking && needsFinisherPass(localBest, st.Options.MaxLifePoint, maxOps, maxRounds-round-1, maxLNSWallTime-time.Since(lnsStart))
		if (diag.NearThreeStar || diag.HasBarrage || diag.NearBossTimeout) && time.Since(lnsStart)+8*time.Second < maxLNSWallTime {
			// 临门一脚（已过关仅差 1~2 漏）、全屏弹幕护卫或 300s+ Boss 超时斩首推进：保持完整批大小并预留后续接力轮次（受墙钟上限约束）
			maxPerRound = defaultPerRound
			roundCap := round + 3
			if (diag.HasBarrage || diag.NearBossTimeout) && roundCap > 14 {
				roundCap = 14
			}
			if maxRounds < roundCap {
				maxRounds = roundCap
			}
		} else if improved && time.Since(lnsStart)+8*time.Second < maxLNSWallTime {
			// 仍在持续爬坡且墙钟预算充裕时，不在硬轮次上限处腰斩改进链
			roundCap := min(18, round+2)
			if maxRounds < roundCap {
				maxRounds = roundCap
			}
			if time.Since(roundStart) >= slowRoundThreshold {
				maxPerRound = slowPerRound
			}
		} else if time.Since(roundStart) >= slowRoundThreshold {
			maxPerRound = slowPerRound
		}
	}

	if bestLabel == "" {
		return nil, totalEvals, ""
	}
	return &best, totalEvals, bestLabel
}

const finisherBudget = 14 * time.Second

func needsFinisherPass(best scoredState, maxLife, maxOps, roundsLeft int, remaining time.Duration) bool {
	v := best.v
	if (roundsLeft != 0 && remaining >= finisherBudget) || len(best.state) >= maxOps || v == nil || v.clearableRemnants() <= 0 {
		return false
	}
	if v.TimedOut && v.Leaks == 0 && v.Life == maxLife {
		return true
	}
	return !v.Won && v.Leaks == 0 && len(v.CivilianLosses) == 0 && v.Elapsed >= 300
}

// --- Tactical Refinement ---

// refineWithTacticalActions 对未达 3★ 的头部残局并行尝试条件撤退/再部署，首个 3★ 立即早停。
func refineWithTacticalActions(
	parent context.Context,
	st *Stage,
	seeds []scoredState,
	baseCands []CandidateRow,
	fallbackCands []CandidateRow,
	roles map[string]opRoleInfo,
	respawnByOp map[string]float64,
	roster *core.RosterRead,
	evalPlan func(context.Context, core.PlayPlan) (*core.PlayPlan, *Verdict, string, error),
) (*scoredState, int, string) {
	if len(seeds) == 0 {
		return nil, 0, ""
	}
	limit := len(seeds)
	if limit > 3 {
		limit = 3
	}
	var cands []tacticalCandidate
	for i := 0; i < limit; i++ {
		cands = append(cands, buildTacticalRefinements(st, seeds[i], baseCands, fallbackCands, roles, respawnByOp, roster, 12)...)
	}
	if len(cands) == 0 {
		return nil, 0, ""
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	type resItem struct {
		idx   int
		label string
		plan  *core.PlayPlan
		v     *Verdict
		err   error
	}
	workers := runtime.GOMAXPROCS(0) - 1
	if workers < 1 {
		workers = 1
	}
	if workers > len(cands) {
		workers = len(cands)
	}
	jobs := make(chan int)
	outc := make(chan resItem, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}
				p, v, _, err := evalPlan(ctx, cands[idx].plan)
				outc <- resItem{idx: idx, label: cands[idx].label, plan: p, v: v, err: err}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range cands {
			select {
			case <-ctx.Done():
				return
			case jobs <- i:
			}
		}
	}()
	go func() { wg.Wait(); close(outc) }()

	var best *scoredState
	bestLabel := ""
	evals := 0
	for item := range outc {
		if item.err != nil || item.v == nil {
			continue
		}
		evals++
		got := scoredState{
			key:   rankOf(item.v),
			state: cands[item.idx].state,
			plan:  item.plan,
			v:     item.v,
		}
		if best == nil || got.key.better(best.key) {
			b := got
			best = &b
			bestLabel = item.label
		}
		if starsOf(item.v) == 3 {
			cancel()
		}
	}
	return best, evals, bestLabel
}

// --- Drop Redirection and Single-Leak Refinement ---

func allDropsExecuted(plan *core.PlayPlan, v *Verdict) bool {
	return v.Deployed == len(plan.Deploys) && len(v.DeployRejected) == 0 && len(v.CostDenied) == 0
}

// Redirect on-field blockers, keeping the original deployment schedule.
func redirectDrops(plan *core.PlayPlan, v *Verdict, legal [][2]int, roles map[string]opRoleInfo) []core.PlayPlan {
	if plan == nil || v == nil || v.Leaks != 1 || len(v.LeakPaths) != 1 || len(v.CivilianLosses) > 0 {
		return nil
	}
	leak := v.LeakPaths[0]
	// Target missed crossings while the rest of the defense holds. A fatal
	// leak has no surviving defense to preserve and needs the ordinary LNS.
	if leak.IsFlying || leak.Time >= v.Elapsed || !allDropsExecuted(plan, v) {
		return nil
	}
	busy := map[[2]int]bool{}
	for _, d := range plan.Deploys {
		busy[d.Position] = true
	}
	var out []core.PlayPlan
	// Match repeated deployments to their own event, not the first use.
	times := map[string][]float64{}
	for _, e := range v.Events {
		if e.Kind == "deploy" {
			name := eventOperatorName(e.Who)
			times[name] = append(times[name], e.T)
		}
	}
	tiles := map[[2]int]bool{}
	for _, cell := range legal {
		tiles[cell] = true
	}
	// Try later drops first to disturb as little of the opening as possible.
	for i := len(plan.Deploys) - 1; i >= 0; i-- {
		d := plan.Deploys[i]
		ts := times[d.Operator]
		if len(ts) == 0 {
			continue
		}
		at := ts[len(ts)-1]
		times[d.Operator] = ts[:len(ts)-1]
		if at >= leak.Time || !roles[d.Operator].IsMelee {
			continue
		}
		visited := map[[2]int]bool{}
		for j := len(leak.Visits) - 1; j >= 0; j-- {
			visit := leak.Visits[j]
			if j+1 < len(leak.Visits) && leak.Visits[j+1].At <= at {
				break
			}
			if !tiles[visit.Cell] || busy[visit.Cell] || visited[visit.Cell] {
				continue
			}
			visited[visit.Cell] = true
			for _, dir := range SearchDirections {
				p := clonePlan(*plan)
				p.Deploys[i].Position = visit.Cell
				p.Deploys[i].Direction = dir
				p.Title = fmt.Sprintf("转线拦截 %s@%v %s", d.Operator, visit.Cell, dir)
				out = append(out, p)
			}
		}
	}
	return out
}

// If revealing one hidden enemy exposes a later crossing, restore coverage
// of the vacated tile with a later melee operator. Try a static lineup up to
// the field limit: reordering invalidates the old slot-release timing.
func coverVacancy(original, moved *core.PlayPlan, roles map[string]opRoleInfo, limit, minOps int) []core.PlayPlan {
	if limit < max(1, minOps) || len(original.Deploys) <= limit || len(original.Retreats) == 0 || len(original.Skills) > 0 {
		return nil
	}
	changed := -1
	for i, d := range original.Deploys {
		if d.Time != nil {
			return nil
		}
		if d.Position != moved.Deploys[i].Position {
			changed = i
		}
	}
	if changed < 0 || changed >= limit {
		return nil
	}
	old := original.Deploys[changed]
	var out []core.PlayPlan
	for j := len(moved.Deploys) - 1; j > changed; j-- {
		d := moved.Deploys[j]
		if !roles[d.Operator].IsMelee {
			continue
		}
		d.Position, d.Direction = old.Position, old.Direction
		for k := min(j, limit-1); k > changed; k-- {
			p := clonePlan(*moved)
			copy(p.Deploys[k+1:j+1], moved.Deploys[k:j])
			p.Deploys[k] = d
			p.Deploys = p.Deploys[:limit]
			p.Retreats = nil
			p.Title = fmt.Sprintf("%s，%s 补位", moved.Title, d.Operator)
			out = append(out, p)
		}
	}
	return out
}

// A repair can expose a later leak on a different path. Rebuild from that
// replay once. Reduce in generation order so equal scores never race.
type postEvaluation struct {
	v       *Verdict
	why     string
	err     error
	skipped bool
}

func (r postEvaluation) record(stats *SolveStats) *Verdict {
	if !r.skipped && stats.record("post", r.why, r.v, r.err) {
		return r.v
	}
	return nil
}

// Keep the selected skills and timed returns. Try moving an opening
// deployment onto the flight path and bringing it forward in the DP queue.
func airRedirects(plan *core.PlayPlan, v *Verdict, idx *leakRouteIndex, roles map[string]opRoleInfo) []core.PlayPlan {
	if idx == nil || plan == nil || v == nil || v.Leaks != 1 || len(v.LeakPaths) != 1 || len(v.CivilianLosses) != 0 || !allDropsExecuted(plan, v) {
		return nil
	}
	leak := v.LeakPaths[0]
	if !leak.IsFlying || leak.Time >= v.Elapsed || len(leak.Cells) == 0 {
		return nil
	}
	busy := map[[2]int]bool{}
	for _, d := range plan.Deploys {
		busy[d.Position] = true
	}
	seen := map[string]bool{}
	var out []core.PlayPlan
	for i, d := range plan.Deploys {
		first := !seen[d.Operator]
		seen[d.Operator] = true
		if !first || d.Time != nil {
			continue
		}
		candidates := idx.findInterceptCandidates(scoredState{v: v, plan: plan}, roles, nil, busy, d.Operator, 6, 6)
		for _, c := range candidates {
			if c.Skill != d.Skill {
				continue
			}
			positions := []int{i}
			if i > 1 {
				positions = append(positions, 1)
			}
			if i > 0 {
				positions = append(positions, 0)
			}
			for _, at := range positions {
				p := clonePlan(*plan)
				copy(p.Deploys[at+1:i+1], p.Deploys[at:i])
				moved := d
				moved.Position, moved.Direction = c.Position, c.Direction
				p.Deploys[at] = moved
				p.Title = fmt.Sprintf("对空拦截 %s@%v %s", d.Operator, c.Position, c.Direction)
				out = append(out, p)
			}
		}
	}
	return out
}

func refineSingleLeak(plan *core.PlayPlan, v *Verdict, idx *leakRouteIndex, legal [][2]int, roles map[string]opRoleInfo, limit, minOps int, stats *SolveStats, eval func(core.PlayPlan) postEvaluation) (*core.PlayPlan, *Verdict, int) {
	const batchSize = 64
	const workers = 8
	best := rankOf(v)
	n := 0
	seen := map[string]bool{}
	backfill := airRedirects(plan, v, idx, roles)
	for round := 0; round < 2; round++ {
		plans := make([]core.PlayPlan, 0, batchSize)
		for _, p := range append(backfill, redirectDrops(plan, v, legal, roles)...) {
			sig := planCacheSignature(p)
			if seen[sig] || p.Validate() != nil {
				continue
			}
			seen[sig] = true
			plans = append(plans, p)
			if len(plans) == batchSize {
				break
			}
		}
		if len(plans) == 0 {
			break
		}
		results := make([]postEvaluation, len(plans))
		var wg sync.WaitGroup
		for worker := 0; worker < min(workers, len(plans)); worker++ {
			wg.Go(func() {
				for i := worker; i < len(plans); i += workers {
					results[i] = eval(plans[i])
				}
			})
		}
		wg.Wait()
		prev, prior := plan, v
		// Only the caller touches stats, in candidate order regardless of worker scheduling.
		for i, result := range results {
			r := result.record(stats)
			if r == nil {
				continue
			}
			n++
			if len(r.CivilianLosses) > 0 || !allDropsExecuted(&plans[i], r) {
				continue
			}
			if round == 0 && prior.Won && prior.LeakPaths[0].Hidden && r.Won && r.Leaks == 1 && len(r.LeakPaths) == 1 && r.LeakPaths[0].Time > prior.LeakPaths[0].Time && len(backfill) < batchSize {
				backfill = append(backfill, coverVacancy(prev, &plans[i], roles, limit, minOps)...)
			}
			if key := rankOf(r); key.better(best) {
				plan, v, best = &plans[i], r, key
			}
		}
		if starsOf(v) == 3 || (prev == plan && len(backfill) == 0) {
			break
		}
	}
	return plan, v, n
}
