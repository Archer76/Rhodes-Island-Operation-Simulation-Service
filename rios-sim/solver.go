package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"rios-sim/mechanisms"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"rios-sim/core"
	"rios-sim/progress"
)

// # Beam 搜索：`ak_tactic/search.py:192-425` 的 Go 侧对应物
//
// 第二层（第一层是 `candidates.go` 的几何剪枝）。状态 = 一个有序的部署列表
// （顺序即落地顺序，因此也决定费用曲线）；每层把候选接到状态末尾，跑模拟，
// 按 `rank` 排序，留前 `beam` 个。
//
// ## 为什么按「加一个人」而不是「同时选一套阵容」
//
// 同时选阵容是组合爆炸（460 选 4 ≈ 1.8 亿），而且大部分组合在费用上根本下不去。
// 逐个追加天然尊重费用曲线 —— **先下的便宜、后下的贵**，与实机打法同一个顺序。
//
// ## 六个要点（照抄权威，逐条都有理由）
//
//  1. **排序键是全序**：`rank = (stars, life, kills, -漏怪扣命, damage)`。中间状态大多
//     打不赢，只按星级排会让整层并列。用**扣掉的生命**而不是漏怪只数：`life_cost`
//     可以是 0（漏 4 只只扣 3 命），按只数排会把这两种情况混为一谈。
//  2. **排序稳定**：Python 的 `list.sort(reverse=True)` 稳定 ⇒ 同分保持插入序，
//     而紧跟着就是按序切 `uniq[:beam]` —— 平局顺序变了，留下的状态就换一批。
//  3. **去重按 (干员, 格) 的集合**：同一套人不同顺序算近似重复（费用曲线不同，但差别
//     小于噪声），留排名最高的那个。不去重的话 beam 会被「同一批人的各种排列」占满，
//     多样性归零。
//  4. **跨层保留最好的**：多加一个人未必更好 —— 费用曲线会被推后。只交最后一层会把
//     这种退步当成结果报出去。
//  5. **三星即停**（且 `depth >= min_ops`）。
//  6. **拒跑与打输不是一回事**：取不到规格／模拟报错 ⇒ 这一条状态**丢弃**
//     （Python 的 `except: return None`），但计数器要分开记，免得"没跑"被读成"打输"。

// 闸门那两个口径参数的**权威取值**（`ak_tactic/simgo/verifier.py:85`，含裁定出处：
// PM 裁定④ 2026-09-20 走乙）。搜索这条路与该声明同口径。
const (
	gateAllowDevices = true
	gateAllowSkills  = false
)

// SolveQuery 是 `solve` 命令的 spec。
type SolveQuery struct {
	loadouts      map[string][]CandidateRow
	supported     map[string][]int
	directDefense bool
	weighted      bool
	Roster        string            `json:"roster"` //: 名册 JSON 路径（同 `candidates`）
	Difficulty    string            `json:"difficulty"`
	Operators     []string          `json:"operators"`
	MaxOps        int               `json:"max_ops"`
	Beam          int               `json:"beam"`
	PerOp         int               `json:"per_op"`
	MinOps        int               `json:"min_ops"`
	Skills        map[string][2]int `json:"skills"`
	SpeedScale    float64           `json:"speed_scale"`
	AutoMatch     bool              `json:"auto_match,omitempty"`
	MaxSquad      int               `json:"max_squad,omitempty"`
	OpenerPolicy  string            `json:"opener_policy,omitempty"`
	MaxWallSec    float64           `json:"max_wall_sec,omitempty"`
	//: 闸门的两个口径参数。**nil ⇒ 照权威的常量**（`ak_tactic/simgo/verifier.py:85`：
	//: `GATE_ALLOW_DEVICES=True` / `GATE_ALLOW_SKILLS=False`）。
	//:
	//: ⚠ 用指针是为了**三态**："不送"与"显式送 false"必须分得开 —— 权威那边这两个
	//: 参数是**必填**的，Go 侧兜一个默认值会静默改掉近一半主线关的可跑性
	//: （`buildspec.go` 那里写着：196 关、45.3 个百分点，从可跑变拒跑）。
	AllowDevices *bool `json:"allow_devices,omitempty"`
	AllowSkills  *bool `json:"allow_skills,omitempty"`

	//: 助战干员的名字（界面 `cmd/rios-tui` 在 `solveParams.support` 里送过来）。
	//:
	//: ★ 口径（项目记录 2026-09-26）：**用助战 ⇒ 编队上限 13**（自己的 12 ＋ 助战 1，
	//: 助战占一格）；不用 ⇒ 12。**练度不填、只写名字** —— 官方协议里 `opers[]`
	//: 只有 `name` 必填，`requirements` 是"练度要求，自动编队时校验。可选，
	//: 默认为空"，MAA 也不识别助战干员的练度。
	//:
	//: ⚠ 它**不参与搜索**：搜索只在 `Operators` 给定的池子里挑组合，助战是"编队里
	//: 那一格"，不是候选。所以 `MaxOps` 不会因为它 +1（13 是**编队**上限，不是
	//: 搜索深度）。引擎这边的落点只有两处：原样回声进 `SolveOut.Support`，
	//: 以及留一份在 `SolveOut.Params["support"]` 里（排障时看得见这一轮带了谁）。
	Support string `json:"support,omitempty"`
}

// SolveStep 是一层的 beam 摘要（`SearchResult.steps` 的一项）。
type SolveStep struct {
	Depth  int      `json:"depth"`
	Tried  int      `json:"tried"`
	Kept   int      `json:"kept"`
	Stars  int      `json:"stars"`
	Line   string   `json:"line"`
	Who    []string `json:"who"`
	States int      `json:"states"`
}

// SolveStats 是**行使计数**。
type SolveStats struct {
	Failures     map[string]int   `json:"failures,omitempty"`
	Incomplete   int              `json:"incomplete"`
	Placeholders []mechanisms.Gap `json:"placeholders,omitempty"`
	Depths       int              `json:"depths"`
	StatesBuilt  int              `json:"states_built"`
	Evaluated    int              `json:"evaluated"`    //: 真的跑完模拟的条数
	PlanInvalid  int              `json:"plan_invalid"` //: `Validate` 拦下的
	SpecFailed   int              `json:"spec_failed"`  //: 造不出规格（含拒跑）
	SimFailed    int              `json:"sim_failed"`   //: 模拟本身报错
	Canceled     int              `json:"canceled"`
	Discarded    int              `json:"discarded"`
	Stars3       int              `json:"stars3"`
	DedupeHit    int              `json:"dedupe_hit"`
	//: **首条失败的原因**。整层被丢光时，光看计数只知道"全丢了"，不知道**为什么**
	//: —— 那是本仓点名过的坏读数（"没跑"与"打输"长得一样）。它进 note。
	FirstError string `json:"first_error,omitempty"`
}

// Called by the serial reducer, never by evaluation workers.
func (s *SolveStats) record(label, why string, v *Verdict, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		why = "canceled"
	}
	if err == nil && v != nil && why == "" {
		s.Evaluated++
		if starsOf(v) == 3 {
			s.Stars3++
		}
		return true
	}
	switch why {
	case "canceled":
		s.Canceled++
	case "incomplete":
		s.Incomplete++
		var gap *mechanisms.IncompleteError
		if errors.As(err, &gap) {
			s.Placeholders = mechanisms.Merge(s.Placeholders, gap.Placeholders)
		}
	case "plan_invalid":
		s.PlanInvalid++
	case "spec_failed":
		s.SpecFailed++
	default:
		why = "sim_failed"
		s.SimFailed++
	}
	if s.Failures == nil {
		s.Failures = map[string]int{}
	}
	s.Failures[label+"/"+why]++
	if s.FirstError == "" && why != "canceled" {
		s.FirstError = fmt.Sprintf("%s %s：%v", label, why, err)
	}
	return false
}

func distinctOps(rows []CandidateRow) int {
	names := map[string]bool{}
	for _, c := range rows {
		names[c.Operator] = true
	}
	return len(names)
}

// The plan owns squad membership. Additional deployments stay in the plan.
func planState(p core.PlayPlan, hints []CandidateRow) []CandidateRow {
	byName := map[string]CandidateRow{}
	for _, c := range hints {
		byName[c.Operator] = c
	}
	seen := map[string]bool{}
	var rows []CandidateRow
	for _, d := range p.Deploys {
		if seen[d.Operator] {
			continue
		}
		seen[d.Operator] = true
		c := byName[d.Operator]
		if c.Position != d.Position || c.Direction != d.Direction || c.Skill != d.Skill {
			c = CandidateRow{CharID: c.CharID}
		}
		c.Operator, c.Position, c.Direction, c.Skill, c.Mastery = d.Operator, d.Position, d.Direction, d.Skill, d.Mastery
		if d.SkillLevel != nil {
			c.SkillLevel = *d.SkillLevel
		}
		rows = append(rows, c)
	}
	return rows
}

// SolveOut 是 `solve` 的应答。
type SolveOut struct {
	// Keep internal ranking evidence (including pending revivals) across passes.
	resultKey    rankKey
	Status       string           `json:"status"`
	Placeholders []mechanisms.Gap `json:"placeholders,omitempty"`
	OK           bool             `json:"ok"`
	Plan         json.RawMessage  `json:"plan,omitempty"`
	Verdict      json.RawMessage  `json:"verdict,omitempty"`
	Stars        int              `json:"stars"`
	Steps        []SolveStep      `json:"steps"`
	Depth        int              `json:"depth"`
	Evaluated    int              `json:"evaluated"`
	Note         string           `json:"note"`
	Covered      SolveStats       `json:"covered"`
	Params       map[string]any   `json:"params"`
	//: 助战干员的名字（`SolveQuery.Support` 的**原样回声**）。
	//:
	//: ⚠ `omitempty`：不带助战时整个键消失 ⇒ 那一轮的应答与加这个字段之前
	//: **逐字节相同**（下游对拍与缓存不受影响）。
	Support string `json:"support,omitempty"`
}

// rankKey 是 `Verdict.rank()` 的 Go 形态（全序键，越大越好）。
// 在余命超时残局（TimedOut && Life > 0）中，优先比较剩余残兵数（越少越接近清场 3★），
// 避免无限刷新召唤物导致的高击杀数掩盖真实清场进度。
type rankKey struct {
	defense                    float64
	negDeaths                  int
	escort                     escortProgress
	stars                      int
	life                       int
	multipleLeaks              bool
	negClearableRemnants       int
	linkedSafe, linkedProgress int
	kills                      int
	leakProgress               float64
	bossLeakChip               float64 //: 单漏致败（0平民损）时对唯一漏怪的削血比例，排在弹幕进度之后
	negLost                    float64 //: 取负的「漏怪扣命」之和
	bossProgressBucket         int
	damage                     float64
}

// better 是字典序比较：`a` 比 `b` 好吗。
func (a rankKey) better(b rankKey) bool {
	if a.stars != b.stars {
		return a.stars > b.stars
	}
	// A single expensive leak can cost more life than two cheap leaks.
	// Group failures first, then retain the usual life and loss ordering.
	if a.defense != b.defense {
		return a.defense > b.defense
	}
	if a.multipleLeaks != b.multipleLeaks {
		return !a.multipleLeaks
	}
	if a.life != b.life {
		return a.life > b.life
	}
	if a.negClearableRemnants != b.negClearableRemnants {
		return a.negClearableRemnants > b.negClearableRemnants
	}
	if a.linkedSafe != b.linkedSafe {
		return a.linkedSafe > b.linkedSafe
	}
	if a.linkedProgress != b.linkedProgress {
		return a.linkedProgress > b.linkedProgress
	}
	if a.kills != b.kills {
		return a.kills > b.kills
	}
	if order := cmp.Compare(a.negLost, b.negLost); order != 0 {
		return order > 0
	}
	if a.leakProgress != b.leakProgress {
		return a.leakProgress > b.leakProgress
	}
	if a.escort.waves != b.escort.waves {
		return a.escort.waves > b.escort.waves
	}
	if a.escort.safeWaves != b.escort.safeWaves {
		return a.escort.safeWaves > b.escort.safeWaves
	}
	if a.escort.negCivLosses != b.escort.negCivLosses {
		return a.escort.negCivLosses > b.escort.negCivLosses
	}
	if a.escort.totalSafeWaves != b.escort.totalSafeWaves {
		return a.escort.totalSafeWaves > b.escort.totalSafeWaves
	}
	if a.bossLeakChip != b.bossLeakChip {
		return a.bossLeakChip > b.bossLeakChip
	}
	if order := cmp.Compare(a.bossProgressBucket, b.bossProgressBucket); order != 0 {
		return order > 0
	}
	if a.negDeaths != b.negDeaths {
		return a.negDeaths > b.negDeaths
	}
	if a.escort.survivors != b.escort.survivors {
		return a.escort.survivors > b.escort.survivors
	}
	return cmp.Compare(a.damage, b.damage) > 0
}

func (v *Verdict) clearableRemnants() int {
	n := v.pendingRebirths
	for _, rem := range v.Remnants {
		if cannotClear, _ := rem[1].(bool); !cannotClear {
			n++
		}
	}
	return n
}

// numOf 把 JSON 解出来的数值统一成 float64。
//
// ⚠ **不许用 `asF`**：它只认 `float64`，而 `leak_events` 里的扣命是 **int**
// （`[][3]any`）—— 用 `asF` 会把每一笔扣命都读成 0，于是 `-lost` 那一档排序
// 静默失效。这类"取成 0 但仍能跑"的假绿在 `candidates.go` 已经踩过一次。
func numOf(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// starsOf 复刻 `verify.py:38` 的 `stars_of`。
//
// 打赢且**一只没漏** → 三星；打赢但漏了怪 → **二星**（漏几只都一样 —— 只要目标
// 生命没扣完就是二星）；目标生命扣完 → 零星。**没有"一星"这一档**（旧实现写过
// 「漏 2 只及以上 1 星」，项目记录 2026-09-18 实机口述确认那是错的）。
//
// 突袭（`challenge`）那一档 +1 是四星，本项目不做六星档，故不参数化。
func starsOf(v *Verdict) int {
	if !v.Won {
		return 0
	}
	if v.Leaks > 0 || len(v.CivilianLosses) > 0 {
		return 2
	}
	return 3
}

func (v *Verdict) bossNetProgress() float64 {
	var total, priority float64
	var n, nt int
	// Stable addition order keeps bucket boundaries deterministic.
	for _, i := range slices.Sorted(maps.Keys(v.bossTargets)) {
		b := v.bossTargets[i]
		if b == nil || b.conditionalRebirth || b.maxHP <= 0 {
			continue
		}
		progress := min(1.0, max(0.0, 1-b.effectiveHP/b.maxHP))
		if b.killedByPlayer {
			progress = 1
		}
		total += progress
		n++
		if b.timeoutPenalty {
			priority += progress
			nt++
		}
	}
	if nt > 0 {
		return priority / float64(nt)
	}
	if n == 0 {
		return 0
	}
	return total / float64(n)
}

// bossSearchProgress rewards breaking a rebirth lock while reserving 1 for
// completed primary progress. Keep bossNetProgress a pure HP measurement.
func (v *Verdict) bossSearchProgress() float64 {
	primary := v.bossNetProgress()
	if primary >= 1 {
		return primary
	}
	return min(math.Nextafter(1, 0), primary+v.linkedDependentSteppingProgress())
}

func (v *Verdict) linkedDependentSteppingProgress() float64 {
	if len(v.VulnerabilityWindows) == 0 {
		return 0
	}
	var primary, dependent bool
	var total float64
	var count int
	for _, i := range slices.Sorted(maps.Keys(v.bossTargets)) {
		b := v.bossTargets[i]
		if b == nil {
			continue
		}
		if !b.conditionalRebirth {
			primary = primary || b.maxHP > 0
			continue
		}
		dependent = true
		if b.maxHP > 0 {
			progress := min(1.0, max(0.0, 1-b.effectiveHP/b.maxHP))
			if b.killedByPlayer {
				progress = 1
			}
			total += progress
			count++
		}
	}
	if !primary || !dependent {
		return 0
	}
	windows := 0
	for _, w := range v.VulnerabilityWindows {
		if b := v.bossTargets[w.EnemyIndex]; b != nil && !b.conditionalRebirth && b.maxHP > 0 {
			windows++
		}
	}
	return 0.02*float64(min(6, max(0, windows-1))) + 0.015*total/float64(max(1, count))
}

// rankOf encodes timeout progress once, independently of the comparison partner.
func rankOf(v *Verdict) rankKey {
	lost := float64(len(v.CivilianLosses))
	for _, e := range v.LeakEvents {
		if len(e) < 3 {
			continue
		}
		if n, ok := numOf(e[2]); ok {
			lost += n
		}
	}
	negRem := 0
	if !v.Won && v.TimedOut && v.Life > 0 {
		negRem = -v.clearableRemnants()
	}
	clampedLife := v.Life
	if clampedLife < 0 {
		clampedLife = 0
	}
	bucket := 0
	if !v.Won && len(v.CivilianLosses) == 0 && (v.Leaks == 0 || (v.Leaks <= 2 && v.Elapsed >= 300)) {
		bucket = int(math.Floor(v.bossSearchProgress() * 200))
	}
	// Timeout executions can clamp both clean and leaky defenses to zero life.
	// Keep a clean defense ahead of add farming, then compare primary HP.
	linkedSafe, linkedProgress := 0, 0
	if !v.Won && len(v.CivilianLosses) == 0 && v.Leaks <= 1 {
		linked, primary, penalty := false, false, false
		for _, b := range v.bossTargets {
			if b == nil {
				continue
			}
			if b.conditionalRebirth {
				linked = true
			} else if b.maxHP > 0 {
				primary = true
				penalty = penalty || b.timeoutPenalty
			}
		}
		if penalty || (linked && primary) {
			if v.Leaks == 0 && (penalty || v.TimedOut || v.Elapsed >= 300) {
				linkedSafe = 1
			}
			linkedProgress = bucket
			if v.Leaks == 1 && v.Elapsed < 300 && (penalty || v.TimedOut) {
				linkedProgress = int(math.Floor(v.bossNetProgress() * 200))
			}
		}
	}
	// Before a linked encounter reaches its final windows, favor holding
	// longer over an early fatal boss leak counted as just one enemy.
	var defense float64
	for _, b := range v.bossTargets {
		if b != nil && b.conditionalRebirth && len(v.CivilianLosses) == 0 {
			defense, _ = firstLeakInfo(v)
			if v.Leaks == 0 || v.Elapsed >= 300 && v.Leaks <= 1 {
				defense = math.MaxFloat64
			}
			break
		}
	}
	return rankKey{defense: defense,
		linkedSafe: linkedSafe, linkedProgress: linkedProgress,
		negDeaths:            -v.OperatorDeaths,
		escort:               barrageProgress(v),
		stars:                starsOf(v),
		life:                 clampedLife,
		multipleLeaks:        !v.Won && v.Leaks >= 2,
		negClearableRemnants: negRem,
		kills:                v.Kills,
		negLost:              -lost,
		leakProgress:         singleLeakProgress(v),
		bossLeakChip:         bossLeakChip(v),
		bossProgressBucket:   bucket,
		damage:               v.DamageDealt,
	}
}

// verdictLine 复刻 `Verdict.line()`（人读一行）。
//
// `maxLife` 取自关卡的 `options.max_life_point` —— Go 的判决里没有这一栏
// （权威的 `Verdict` 有），所以由调用方从关卡带进来。
func verdictLine(v *Verdict, maxLife int) string {
	star := ""
	for i := 0; i < 3; i++ {
		if i < starsOf(v) {
			star += "★"
		} else {
			star += "☆"
		}
	}
	state := "失败"
	if v.Won {
		state = "胜利"
	}
	return fmt.Sprintf("%s  %s  %.1fs  击杀 %d  漏怪 %d  生命 %d/%d",
		star, state, v.Elapsed, v.Kills, v.Leaks, v.Life, maxLife)
}

// planFromState 复刻 `Searcher._plan`：候选序列 → 打法。
//
// 给了 `roster` 就**把用到的练度一并写进去**（精英/等级/潜能/信赖/模组），
// 否则存下来的打法一离开名册就跑不了 —— 搜索结果应当自足。
func planFromState(stageID string, state []CandidateRow,
	roster *core.RosterRead) core.PlayPlan {
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	deploys := make([]core.DeployOrder, 0, len(state))
	for _, c := range state {
		d := core.DeployOrder{
			Operator: c.Operator, Position: c.Position,
			Direction: c.Direction, Skill: c.Skill, Mastery: c.Mastery,
			AutoSkill: true,
		}
		if c.SkillLevel != 0 {
			v := c.SkillLevel
			d.SkillLevel = &v
			d.MasterySet = true
		}
		if e, ok := byName[c.Operator]; ok {
			//: 只写**名册里真的有**的字段（`RosterEntry` 的零值不算「有」：
			//: 权威那边判的是 `e.get(k) is not None`）
			if e.Elite != 0 || e.Level != 0 {
				elite, level := e.Elite, e.Level
				d.Elite, d.Level = &elite, &level
			}
			if e.Potential != 0 {
				v := e.Potential
				d.Potential = &v
			}
			d.Trust = e.Trust
			if e.Module != nil {
				d.Module = e.Module
			}
			if e.ModuleLevel != 0 {
				v := e.ModuleLevel
				d.ModuleLevel = &v
			}
		}
		deploys = append(deploys, d)
	}
	title := fmt.Sprintf("%d 人", len(state))
	return core.PlayPlan{Stage: stageID, Deploys: deploys, Title: title}
}

// evalState 把一个状态跑成判决（`Searcher._eval`）。
//
// 走的是 `sim` 的**查询形式**（`plan`/`roster` 由查询带进去，不写临时文件）—— 那条路
// 已被 27 套判据覆盖，解算器不另造一条。
//
// ⚠ **名册走"路径"形态（一串路径），不是内联对象**：`BuildSpecQuery` 两种形态都收，
// 但内联那份要长得像**权威的 `Roster`**（顶层 `opers`/`chars`，见 `core.rosterRows`），
// 而 `core.RosterRead` 序列化出来是 `{entries, names}` —— 喂进去会**读不到行**，
// 表现为"造规格失败、一条状态都不剩"（第一版就是这么错的，`spec_failed` 全中）。
// 路径形态顺带省掉每场求值重序列化 200 多条名册。
func evalState(level, path string, q SolveQuery, st *Stage, state []CandidateRow,
	roster *core.RosterRead) (*core.PlayPlan, *Verdict, string, error) {
	return evalStateWithInputs(level, path, q, st, state, roster, nil)
}

func evalStateWithInputs(level, path string, q SolveQuery, st *Stage, state []CandidateRow, roster *core.RosterRead, inputs *buildInputs) (*core.PlayPlan, *Verdict, string, error) {
	return evalStateWithInputsContext(context.Background(), level, path, q, st, state, roster, inputs)
}

func evalStateWithInputsContext(ctx context.Context, level, path string, q SolveQuery, st *Stage, state []CandidateRow, roster *core.RosterRead, inputs *buildInputs) (*core.PlayPlan, *Verdict, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, "canceled", err
	}
	plan := planFromState(st.LevelID, state, roster)
	return evalPlanWithInputsContext(ctx, level, path, q, st, plan, inputs)
}

func evalPlanWithInputsContext(ctx context.Context, level, path string, q SolveQuery, st *Stage, plan core.PlayPlan, inputs *buildInputs) (*core.PlayPlan, *Verdict, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, "canceled", err
	}
	if err := plan.Validate(); err != nil {
		return nil, nil, "plan_invalid", err
	}
	var rosterField json.RawMessage
	if q.Roster != "" {
		rosterField = mustJSON(q.Roster)
	}
	//: 两个口径参数**显式送**（不能靠 `BuildSpecQuery` 的 `omitempty` —— 那会把
	//: `false` 变成"没送"，而权威的闸门拒收没送的查询）。nil ⇒ 照权威常量。
	allowDev, allowSkill := gateAllowDevices, gateAllowSkills
	if q.AllowDevices != nil {
		allowDev = *q.AllowDevices
	}
	if q.AllowSkills != nil {
		allowSkill = *q.AllowSkills
	}
	planJSON, err := json.Marshal(plan)
	if err != nil {
		return nil, nil, "plan_invalid", err
	}
	qj, err := json.Marshal(struct {
		Plan         json.RawMessage `json:"plan"`
		Roster       json.RawMessage `json:"roster,omitempty"`
		Difficulty   string          `json:"difficulty,omitempty"`
		AllowDevices bool            `json:"allow_devices"`
		AllowSkills  bool            `json:"allow_skills"`
	}{
		Plan:         planJSON,
		Roster:       rosterField,
		Difficulty:   q.Difficulty,
		AllowDevices: allowDev,
		AllowSkills:  allowSkill,
	})
	if err != nil {
		return nil, nil, "spec_failed", err
	}
	_, sm, err := ClassifySimSpec(qj)
	if err != nil {
		return nil, nil, "spec_failed", err
	}
	spec, _, unsup, err := buildSimSpecFromQueryWithInputs(level, path, qj, sm, inputs)
	if err != nil {
		return nil, nil, "spec_failed", err
	}
	if gaps := specMechanismGaps(spec); len(gaps) > 0 {
		return nil, nil, "incomplete", &mechanisms.IncompleteError{Placeholders: gaps}
	}
	if len(unsup) > 0 {
		//: 拒跑：这一条状态**丢弃**，但要与"打输"分开计数
		return nil, nil, "spec_failed", fmt.Errorf("闸门拒跑：%v", unsup)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, "canceled", err
	}
	v, err := runSimContext(ctx, spec)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, nil, "canceled", err
	}
	if err != nil {
		return nil, nil, "sim_failed", err
	}
	return &plan, v, "", nil
}

// mustJSON 把值序列化成 RawMessage（失败给 nil —— 调用方的 JSON 里就是"没送"）。
func mustJSON(v any) json.RawMessage {
	blob, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return blob
}

// dedupeKey 是「同一套人」的键：`(干员, 格)` 的集合 —— **与顺序无关**。
//
// 先排序再拼，等价于 Python 的 `frozenset`（Go 的 map 迭代序随机，不能直接拼）。
func dedupeKey(state []CandidateRow) string {
	parts := make([]string, 0, len(state))
	for _, c := range state {
		parts = append(parts, fmt.Sprintf("%s@%d,%d", c.Operator,
			c.Position[0], c.Position[1]))
	}
	sort.Strings(parts)
	out := ""
	for _, p := range parts {
		out += p + "|"
	}
	return out
}

// scoredState 是「一个状态的评估结果」。
//
// ★ **包级**而不是 `Solve` 里的局部类型：并行评估那一段独立成了函数
// （`evalDepthParallel`），两边得看得见同一个类型。
type scoredState struct {
	key   rankKey
	state []CandidateRow
	plan  *core.PlayPlan
	v     *Verdict
}

// evalDepthParallel keeps the original entry point for internal callers.
func evalDepthParallel(level, path string, q SolveQuery, st *Stage,
	states [][]CandidateRow, roster *core.RosterRead) ([]scoredState, SolveStats) {
	return evalDepthStreamingContext(context.Background(), states, true, func(ctx context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
		return evalStateWithInputsContext(ctx, level, path, q, st, s, roster, nil)
	}, nil)
}

// evalDepthStreaming warms caches with the first state, then consumes outcomes
// while workers are still running. Only the consumer updates stats/calls notify.
// The first consumer-observed eligible three-star locks the winner and cancels
// in-flight work. Later buffered/completed outcomes are discarded, not reranked.
// The consumer drains all workers before returning; non-early layers retain index order.
func evalDepthStreaming(states [][]CandidateRow, earlyStop bool,
	eval func([]CandidateRow) (*core.PlayPlan, *Verdict, string, error),
	notify func(SolveStats, int, *scoredState)) ([]scoredState, SolveStats) {
	return evalDepthStreamingContext(context.Background(), states, earlyStop, func(_ context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) { return eval(s) }, notify)
}

func evalDepthStreamingContext(parent context.Context, states [][]CandidateRow, earlyStop bool,
	eval func(context.Context, []CandidateRow) (*core.PlayPlan, *Verdict, string, error),
	notify func(SolveStats, int, *scoredState), minSize ...int) ([]scoredState, SolveStats) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var winner *scoredState
	var sub SolveStats
	pool := make([]scoredState, 0, len(states))
	if len(states) == 0 || ctx.Err() != nil {
		return pool, sub
	}
	type outcome struct {
		index int
		plan  *core.PlayPlan
		v     *Verdict
		why   string
		err   error
	}
	indexed := make([]*scoredState, len(states))
	completed := 0
	record := func(o outcome) {
		if errors.Is(o.err, context.Canceled) || errors.Is(o.err, context.DeadlineExceeded) {
			sub.Canceled++
			return
		}
		if winner != nil {
			sub.Discarded++
			return
		}
		completed++
		var got *scoredState
		if sub.record("beam", o.why, o.v, o.err) {
			if starsOf(o.v) == 3 {
				if earlyStop && (len(minSize) == 0 || distinctOps(states[o.index]) >= minSize[0]) {
					winner = &scoredState{key: rankOf(o.v), state: states[o.index], plan: o.plan, v: o.v}
					cancel()
				}
			}
			got = &scoredState{key: rankOf(o.v), state: states[o.index], plan: o.plan, v: o.v}
			indexed[o.index] = got
		}
		if notify != nil {
			notify(sub, completed, got)
		}
	}
	p, v, why, err := eval(ctx, states[0])
	record(outcome{index: 0, plan: p, v: v, why: why, err: err})
	if len(states) == 1 {
		if indexed[0] != nil {
			pool = append(pool, *indexed[0])
		}
		return pool, sub
	}
	select {
	case <-ctx.Done():
		if indexed[0] != nil {
			pool = append(pool, *indexed[0])
		}
		return pool, sub
	default:
	}
	workers := runtime.GOMAXPROCS(0) - 1
	if workers < 1 {
		workers = 1
	}
	if workers > len(states)-1 {
		workers = len(states) - 1
	}
	jobs := make(chan int)
	outc := make(chan outcome, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}
				p, v, why, err := eval(ctx, states[index])
				outc <- outcome{index: index, plan: p, v: v, why: why, err: err}
			}
		}()
	}
	feederDone := make(chan struct{})
	go func() {
		defer close(feederDone)
		defer close(jobs)
		for index := 1; index < len(states); index++ {
			select {
			case <-ctx.Done():
				return
			case jobs <- index:
			}
		}
	}()
	go func() { wg.Wait(); close(outc) }()
	for o := range outc {
		record(o)
	}
	<-feederDone
	for _, got := range indexed {
		if got != nil {
			pool = append(pool, *got)
		}
	}
	return pool, sub
}

// Solve 是兼容旧调用方的 beam 搜索入口，不订阅实时进度。
// 每层先串行预热，再并行求值。首个消费者观察到的合格三星锁定并取消在途；
// 仍排空/等待回收，但后到结果不参与选优。depth < min_ops 不早停，
// 该分支及无三星层按索引归序后稳定rank排序。并行首三星可能随完成顺序改变。
func Solve(level, path string, q SolveQuery) (SolveOut, error) {
	return SolveWithProgress(level, path, q, nil)
}

// SolveWithProgress invokes notify synchronously at search milestones and after
// each completed attempt (including failures), never at simulation-frame rate.
func SolveWithProgress(level, path string, q SolveQuery, notify func(progress.Snapshot)) (out SolveOut, retErr error) {
	started := time.Now()
	var snap progress.Snapshot
	publish := func(p progress.Snapshot) {
		p.ElapsedSeconds = time.Since(started).Seconds()
		if notify != nil {
			notify(p)
		}
	}
	defer func() {
		snap.Phase, snap.Message = "completed", out.Note
		if retErr != nil {
			snap.Phase, snap.Message = "failed", retErr.Error()
		}
		publish(snap)
	}()

	first, err := solveSinglePass(level, path, q, started, func(p progress.Snapshot) {
		snap = p
		publish(p)
	})
	out = first.SolveOut
	if err != nil {
		return out, err
	}

	// Matching may have filled in MaxOps and the fallback lineup.
	q = first.query
	beamWallBudget, lnsWallBudget := solveWallBudgets(q)
	totalBudget := beamWallBudget + lnsWallBudget
	runAlternative := func(next SolveQuery, remaining time.Duration, prefix string) (SolveOut, error) {
		next.AutoMatch = true
		next.MaxWallSec = remaining.Seconds()
		offset := out.Evaluated
		// Anchor the pass to the budget sample so progress callbacks cannot extend the deadline.
		passStarted := started.Add(totalBudget - remaining)
		alt, err := solveSinglePass(level, path, next, passStarted, func(p progress.Snapshot) {
			p.Evaluated += offset
			p.Message = prefix + p.Message
			publish(p)
		})
		return alt.SolveOut, err
	}

	if remaining, ok := remainingAutoMatchBudget(totalBudget, time.Since(started)); ok && shouldTryDirectDefensePass(q, out, first.verdict) {
		snap.Phase, snap.Message = "refining", "尝试另一套编队，降低对召唤阻挡和热门技能的依赖"
		publish(snap)
		next := q
		next.directDefense = true
		alt, err := runAlternative(next, remaining, "备选编队 · ")
		if err != nil {
			out.Params["alternative_error"] = err.Error()
		} else {
			out = chooseSquadResult(out, alt)
			snap.Evaluated, snap.BestStars = out.Evaluated, out.Stars
			if out.Params["alternative_selected"] == true {
				snap.BestLine = out.Note
			}
		}
	}
	if remaining, ok := remainingAutoMatchBudget(totalBudget, time.Since(started)); ok && shouldTryWeightedPass(q, out) {
		next := q
		next.weighted = true
		alt, err := runAlternative(next, remaining, "")
		if err != nil {
			out.Params["weighted_error"] = err.Error()
		} else {
			alt.Params["weighted"] = true
			if previous, ok := out.Params["alternative_error"]; ok {
				alt.Params["alternative_error"] = previous
			}
			out = chooseSquadResult(out, alt)
			snap.Evaluated, snap.BestStars, snap.BestLine = out.Evaluated, out.Stars, out.Note
		}
	}
	return out, nil
}

func remainingAutoMatchBudget(total, elapsed time.Duration) (time.Duration, bool) {
	remaining := total - elapsed
	return remaining, remaining >= 30*time.Second
}

func canRetryAutoMatch(q SolveQuery, out SolveOut) bool {
	_, matched := out.Params["matched_squad"]
	return matched && q.MaxWallSec == 0 && q.MaxOps >= 8 && !q.weighted && out.Stars < 3
}

func shouldTryDirectDefensePass(q SolveQuery, out SolveOut, v *Verdict) bool {
	return canRetryAutoMatch(q, out) && !q.directDefense && v != nil && (!v.Won || v.Leaks > 1)
}

func shouldTryWeightedPass(q SolveQuery, out SolveOut) bool {
	return canRetryAutoMatch(q, out) && out.Stars >= 0
}

func solveWallBudgets(q SolveQuery) (time.Duration, time.Duration) {
	maxOps := q.MaxOps
	beamWallBudget := 90 * time.Second
	lnsWallBudget := 30 * time.Second
	if maxOps >= 8 {
		beamWallBudget = 135 * time.Second
		lnsWallBudget = 45 * time.Second
	}
	if q.MaxWallSec > 0 {
		total := time.Duration(q.MaxWallSec * float64(time.Second))
		beamWallBudget = total * 3 / 4
		lnsWallBudget = total - beamWallBudget
	}
	return beamWallBudget, lnsWallBudget
}

type solvePassResult struct {
	SolveOut
	query   SolveQuery
	verdict *Verdict
}

func solveSinglePass(level, path string, q SolveQuery, started time.Time, notify func(progress.Snapshot)) (solvePassResult, error) {
	searchCtx := context.Background()
	if q.MaxWallSec > 0 {
		var cancel context.CancelFunc
		searchCtx, cancel = context.WithDeadline(searchCtx, started.Add(time.Duration(q.MaxWallSec*float64(time.Second))))
		defer cancel()
	}

	maxDepth := q.MaxOps
	if maxDepth <= 0 {
		maxDepth = 4
	}
	snap := progress.Snapshot{MaxDepth: maxDepth}
	emit := func(phase, message string) {
		snap.Phase, snap.Message = phase, message
		if notify != nil {
			notify(snap)
		}
	}
	emit("preparing", "准备关卡与候选")
	out := SolveOut{Status: "complete", Steps: []SolveStep{},
		Params: map[string]any{"level": level, "path": path,
			"operators": len(q.Operators), "max_ops": q.MaxOps,
			"beam": q.Beam, "per_op": q.PerOp, "min_ops": q.MinOps}}
	// Explicit squads bypass matching, so include the support before building loadouts.
	q.Support = strings.TrimSpace(q.Support)
	if q.Support != "" {
		out.Support = q.Support
		out.Params["support"] = out.Support
		if !q.AutoMatch && len(q.Operators) > 0 && !slices.Contains(q.Operators, q.Support) {
			q.Operators = append(slices.Clone(q.Operators), q.Support)
			out.Params["operators"] = len(q.Operators)
		}
	}
	var st *Stage
	var err error
	if path != "" {
		st, err = loadStageFromFile(path, q.Difficulty)
	} else {
		if level == "" {
			return solvePassResult{SolveOut: out}, fmt.Errorf("solve 少了 level（关卡号或 levelId）或 path（合成关卡 JSON）")
		}
		st, err = LoadStage(level)
	}
	if err != nil {
		return solvePassResult{SolveOut: out}, err
	}
	var roster *core.RosterRead
	if q.Roster != "" {
		rr, rerr := core.ReadRoster(q.Roster)
		if rerr != nil {
			return solvePassResult{SolveOut: out}, fmt.Errorf("读名册 %s 失败：%w", q.Roster, rerr)
		}
		roster = &rr
	}
	inputs := newBuildInputs(level, path, q.Difficulty)
	inputs.weighted = q.weighted
	inputs.gateOnce.Do(func() { inputs.gateStage = st })
	if q.Support != "" {
		roster = ensureSupportInRoster(roster, st, inputs, q.Support, q.Skills[q.Support][0])
	}
	inputs.roster = roster

	// 关卡感知干员匹配与开局形态裁定（空名单或显式 auto_match=true 时自动选人；同时裁定 OpenerPolicy）
	linkedBoss := false
	openerPolicy := OpenerPolicy(strings.TrimSpace(q.OpenerPolicy))
	if roster != nil && (q.AutoMatch || len(q.Operators) == 0) {
		matchQuery := SquadMatchQuery{
			skills:        q.Skills,
			directDefense: q.directDefense,
			baseline:      !q.weighted,
			Difficulty:    q.Difficulty,
			MaxSquad:      q.MaxSquad,
			SpeedScale:    q.SpeedScale,
			Support:       q.Support,
		}
		matched, merr := MatchSquadForStage(st, inputs, roster, matchQuery)
		if merr == nil && !q.weighted && q.MaxWallSec == 0 && q.MaxOps >= 8 && preferFlightMatch(matched) && stageHasSplitFlights(st, inputs, q.SpeedScale) {
			matchQuery.baseline = false
			if weighted, err := MatchSquadForStage(st, inputs, roster, matchQuery); err == nil && len(weighted.Operators) > 0 {
				matched = weighted
				q.weighted = true
				inputs.weighted = true
				out.Params["weighted"] = true
			}
		}
		if merr == nil && len(matched.Operators) > 0 {
			for _, boss := range matched.Profile.BossProfiles {
				linkedBoss = linkedBoss || boss.HasLinkedRebirth
			}
			q.Operators = matched.Operators
			q.supported = matched.supported
			if openerPolicy == OpenerAuto {
				openerPolicy = matched.OpenerPolicy
			}
			out.Params["operators"] = len(q.Operators)
			out.Params["matched_squad"] = matched
			if q.MaxOps <= 0 {
				q.MaxOps = len(q.Operators)
			}
		}
	}
	if path == "" && len(q.Operators) > 0 && q.Support == "" {
		if chars, cerr := loadCharTable(); cerr == nil {
			if gerr := checkPureLowRarityGuard(q.Operators, q.Support, chars); gerr != nil {
				return solvePassResult{SolveOut: out}, gerr
			}
		}
	}
	if openerPolicy == OpenerAuto {
		prof := analyzeStageProfile(st, inputs, q.Difficulty)
		openerPolicy = prof.OpenerPolicy
	}
	out.Params["opener_policy"] = openerPolicy

	//: 第一层照旧走几何剪枝（同一份实现，不另写），同时拉取全量候选供故障驱动扩展
	q.loadouts = searchLoadouts(q, roster)
	cands, err := CandidatesFor(level, path, q.Difficulty, CandidatesQuery{
		inputs: inputs, loadouts: q.loadouts,
		Roster: q.Roster, Operators: q.Operators, PerOp: q.PerOp,
		Skills: q.Skills, SpeedScale: q.SpeedScale})
	if err != nil {
		return solvePassResult{SolveOut: out}, err
	}
	baseCands := cands.Rows
	baseCands = injectSafeCornerCandidatesForGlobalCarries(st, baseCands, roster, q.Operators, q)
	roles := resolvedRoles(baseCands, roster, q)
	if match, ok := out.Params["matched_squad"].(SquadMatchResult); ok {
		for _, pick := range match.Picks {
			r := roles[pick.Operator]
			r.WaveClear = pick.waveClear()
			r.Burst = slices.Contains(pick.Tags, "true_dmg") || slices.Contains(pick.Tags, "elemental") || slices.Contains(pick.Tags, "core_carry")
			roles[pick.Operator] = r
		}
	}
	allyPool := buildAllyCoveragePool(st, q, roster, roles, baseCands)
	leakIdx := buildLeakRouteIndex(st, inputs, q, roster, roles, baseCands)
	baseCands = injectEarlyThreatInterceptCandidates(st, inputs, baseCands, roles, leakIdx)
	respawnByOp := loadOpRespawnTimes(baseCands, roster)
	baseCands = rescoreCandidatesWithSkillRange(st, inputs, q.SpeedScale, baseCands, roles)
	altSkills := buildAltSkillsByOp(baseCands, q, roster)
	if _, rawStage, rerr := inputs.stageData(); rerr == nil && len(rawStage) > 0 {
		devInv := inspectStageDevices(rawStage, st.Map.Height)
		if len(devInv.TokenCards) > 0 || len(devInv.TokenInsts) > 0 {
			out.Params["stage_devices"] = devInv
		}
	}
	var fallbackCands []CandidateRow
	if fullCands, ferr := CandidatesFor(level, path, q.Difficulty, CandidatesQuery{
		inputs: inputs, loadouts: q.loadouts,
		Roster: q.Roster, Operators: q.Operators, PerOp: 24,
		Skills: q.Skills, SpeedScale: q.SpeedScale}); ferr == nil {
		rescoredFull := rescoreCandidatesWithSkillRange(st, inputs, q.SpeedScale, fullCands.Rows, roles)
		fallbackCands = buildExtraFallbackPool(rescoredFull, baseCands, 2)
	}
	if multiDir := buildMultiDirFallbackPool(st, inputs, q.SpeedScale, baseCands, 2); len(multiDir) > 0 {
		fallbackCands = append(fallbackCands, multiDir...)
	}
	snap.Candidates = len(baseCands)
	emit("candidates", fmt.Sprintf("几何候选 %d（补充位 %d）", len(baseCands), len(fallbackCands)))
	if len(baseCands) == 0 {
		//: ★ **空名单与"剪枝剪没了"是两回事**，别把原因指错方向
		if len(q.Operators) == 0 {
			out.Note = "候选名单是空的：搜索只在给定的名单里挑人，空名单搜不出任何东西。"
		} else {
			out.Note = "几何剪枝后一个候选都不剩 —— 所有干员的攻击范围都罩不到" +
				"敌人的行进路线。先核对落位坐标口径（MAA，原点左上）。"
		}
		out.recordSolveFacts(nil, searchCtx.Err() != nil)
		return solvePassResult{SolveOut: out, query: q}, nil
	}
	maxOps, beam, minOps := q.MaxOps, q.Beam, q.MinOps
	if maxOps <= 0 {
		maxOps = 4
	}
	if beam <= 0 {
		beam = 5
	}
	if minOps <= 0 {
		minOps = 1
	}
	maxLife := st.Options.MaxLifePoint

	var stats SolveStats
	var beamStates []scoredState
	var flights [][]CandidateRow
	var overall *scoredState
	slowStage := false
	beamWallBudget, lnsWallBudget := solveWallBudgets(q)
	beamCtx, cancelBeam := context.WithDeadline(searchCtx, started.Add(beamWallBudget))
	defer cancelBeam()
	for depth := 1; depth <= maxOps; depth++ {
		if beamCtx.Err() != nil {
			emit("filtering", fmt.Sprintf("第 %d 层触发慢关墙钟预算（%.1fs），提前转入精修", depth, time.Since(started).Seconds()))
			break
		}
		layerStarted := time.Now()
		stats.Depths++
		expand := func(seeds []scoredState) ([][]CandidateRow, int) {
			return expandDepthStatesV5(seeds, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx)
		}
		var states [][]CandidateRow
		var tried int
		if linkedBoss && len(beamStates) > 1 {
			states, tried = expandBalancedBeam(beamStates, expand, 128)
		} else {
			states, tried = expand(beamStates)
		}
		if depth == 3 && len(flights) > 0 {
			states = append(slices.Clone(flights), states...)
			tried += len(flights)
		}
		if slowStage && len(states) > 48 {
			states = states[:48]
		} else if depth >= 2 && len(states) > 128 {
			states = states[:128]
		}
		stats.StatesBuilt += len(states)
		//: ★★ 2026-09-28 项目决策：「多线程要做，出三星直接给结果」——见 `evalDepthParallel`
		//: 的注释（并行 ＋ 出三星即收工 ＋ 先串行热一次表缓存）。
		snap.Depth, snap.Completed, snap.Total = depth, 0, len(states)
		emit("evaluating", fmt.Sprintf("第 %d 层：%d 个状态", depth, len(states)))
		var liveBest *scoredState
		if overall != nil {
			liveBest = overall
		}
		pool, sub := evalDepthStreamingContext(beamCtx, states, true,
			func(ctx context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
				return evalStateWithInputsContext(ctx, level, path, q, st, s, roster, inputs)
			}, func(sub SolveStats, completed int, got *scoredState) {
				snap.Evaluated, snap.Completed = stats.Evaluated+sub.Evaluated, completed
				if got != nil && distinctOps(got.state) >= minOps && (liveBest == nil || got.key.better(liveBest.key)) {
					liveBest = got
					snap.BestStars, snap.BestLine = starsOf(got.v), verdictLine(got.v, maxLife)
				}
				message := fmt.Sprintf("完成 %d/%d；求值 %d；机制未完成 %d；拒收 %d", completed, len(states), snap.Evaluated, sub.Incomplete,
					sub.PlanInvalid+sub.SpecFailed+sub.SimFailed)
				if sub.FirstError != "" {
					message += "；首个原因：" + sub.FirstError
				}
				emit("evaluating", message)
			}, minOps)
		if stats.Failures == nil {
			stats.Failures = map[string]int{}
		}
		for k, n := range sub.Failures {
			stats.Failures[k] += n
		}
		stats.Canceled += sub.Canceled
		stats.Discarded += sub.Discarded
		stats.Incomplete += sub.Incomplete
		stats.Placeholders = mechanisms.Merge(stats.Placeholders, sub.Placeholders)
		out.Placeholders = stats.Placeholders
		stats.Evaluated += sub.Evaluated
		stats.Stars3 += sub.Stars3
		stats.PlanInvalid += sub.PlanInvalid
		stats.SpecFailed += sub.SpecFailed
		stats.SimFailed += sub.SimFailed
		if stats.FirstError == "" {
			stats.FirstError = sub.FirstError
		}
		if len(pool) == 0 {
			snap.Kept = 0
			emit("filtering", "没有可保留状态")
			out.Note = fmt.Sprintf("第 %d 人时已经没有可加的位置了（%d 个状态全部丢弃："+
				"造规格 %d、模拟 %d、校验 %d）。首个原因：%s",
				depth, len(states), stats.SpecFailed, stats.SimFailed,
				stats.PlanInvalid, stats.FirstError)
			break
		}
		//: 按 rank 稳定降序（Python 的 `sort(reverse=True)` 稳定 ⇒ 同分保持插入序）
		sort.SliceStable(pool, func(i, j int) bool {
			a, b := distinctOps(pool[i].state) >= minOps, distinctOps(pool[j].state) >= minOps
			if a != b {
				return a
			}
			return pool[i].key.better(pool[j].key)
		})
		seen := map[string]bool{}
		uniq := make([]scoredState, 0, len(pool))
		for _, it := range pool {
			k := stateOrderAwareDedupeKey(it.state)
			if seen[k] {
				stats.DedupeHit++
				continue
			}
			seen[k] = true
			uniq = append(uniq, it)
		}
		if sub.Evaluated > 0 && (time.Since(layerStarted)/time.Duration(sub.Evaluated) >= 150*time.Millisecond || time.Since(layerStarted) >= 18*time.Second) {
			slowStage = true
		}
		// Retain the highest-ranked legal result before diversity pruning.
		var legal *scoredState
		for i := range uniq {
			if n := distinctOps(uniq[i].state); n >= minOps && n <= maxOps {
				legal = &uniq[i]
				break
			}
		}
		if depth == 1 && linkedBoss && q.weighted && openerPolicy == OpenerDoubleVanguard {
			flights = flightOpeners(uniq, leakIdx, roles)
		}
		if len(flights) > 0 && depth >= 3 {
			uniq = flightBeam(uniq, beam)
		} else {
			uniq = selectDiverseBeamV5WithOpener(uniq, beam, roles, leakIdx, openerPolicy)
		}
		beamStates = uniq
		snap.Kept = len(uniq)
		best := uniq[0]
		if legal != nil {
			best = *legal
		}
		if legal != nil && (overall == nil || best.key.better(overall.key)) {
			b := best
			overall = &b
		}
		// Reconcile arrival-order live ties with the stable indexed layer result.
		if overall != nil {
			snap.BestStars, snap.BestLine = starsOf(overall.v), verdictLine(overall.v, maxLife)
		}
		emit("filtering", fmt.Sprintf("第 %d 层保留 %d 个状态", depth, len(uniq)))
		who := make([]string, 0, len(best.state))
		for _, c := range best.state {
			who = append(who, fmt.Sprintf("%s@%v%s技能%d dwell=%.1f",
				c.Operator, c.Position, string([]rune(c.Direction)[0]), c.Skill, c.Dwell))
		}
		step := SolveStep{Depth: depth, Tried: tried, Kept: len(uniq),
			Stars: starsOf(best.v), Line: verdictLine(best.v, maxLife),
			Who: who, States: len(states)}
		out.Steps = append(out.Steps, step)
		out.Depth = depth
		// Spend the next layer on targeted intercepts only when genuinely close to clearing.
		if legal != nil && shouldBreakBeamForRemnantFinisher(distinctOps(best.state), minOps, maxOps, maxLife, best.v) {
			break
		}
		if legal != nil && starsOf(best.v) == 3 {
			// 3★ 后执行反向删人精简（Ablation），尽可能压缩为少人高效解
			if len(best.state) > minOps {
				emit("ablating", fmt.Sprintf("已获 3★（%d 人），尝试反向精简阵容...", len(best.state)))
				reduced, _ := ablateThreeStarPlan(searchCtx, best, minOps,
					func(ctx context.Context, s []CandidateRow) (*core.PlayPlan, *Verdict, string, error) {
						p, v, why, err := evalStateWithInputsContext(ctx, level, path, q, st, s, roster, inputs)
						stats.record("ablation", why, v, err)
						return p, v, why, err
					})
				out.Placeholders = stats.Placeholders
				if len(reduced.state) < len(best.state) {
					out.Note = fmt.Sprintf("已自动精简阵容：%d 人 → %d 人三星通关", len(best.state), len(reduced.state))
					best = reduced
				}
			}
			out.OK = true
			out.Plan = mustJSON(best.plan)
			out.resultKey = rankOf(best.v)
			out.Verdict = mustJSON(best.v)
			out.Stars = 3
			out.Depth = len(best.state)
			out.Evaluated = stats.Evaluated
			out.Covered = stats
			out.recordSolveFacts(&best, searchCtx.Err() != nil)
			return solvePassResult{SolveOut: out, query: q}, nil
		}
	}
	if overall != nil && starsOf(overall.v) < 3 && searchCtx.Err() == nil {
		seeds := make([]scoredState, 0, len(beamStates)+1)
		overallKey := stateOrderAwareDedupeKey(overall.state)
		seeds = append(seeds, *overall)
		for _, bs := range beamStates {
			if distinctOps(bs.state) < minOps || stateOrderAwareDedupeKey(bs.state) == overallKey {
				continue
			}
			seeds = append(seeds, bs)
		}
		// Beam 提前完成时将省下的总墙钟预算结转给 LNS（上限 90s），避免 2★ 临门一脚因预算过早截止
		effectiveLNSBudget := lnsWallBudget
		totalWallBudget := beamWallBudget + lnsWallBudget
		if remainingTotal := totalWallBudget - time.Since(started); remainingTotal > effectiveLNSBudget {
			effectiveLNSBudget = remainingTotal
			if effectiveLNSBudget > 90*time.Second {
				effectiveLNSBudget = 90 * time.Second
			}
		}
		emit("refining", "初始方案未达三星，正在通过大邻域搜索调整部署顺序、位置、技能时机和再部署。")
		if refined, extraEvals, label := refineWithV5LNSWithBudget(
			searchCtx, st, seeds, baseCands, fallbackCands, roles, altSkills, allyPool, leakIdx, respawnByOp, roster, minOps, maxOps, effectiveLNSBudget,
			func(ctx context.Context, p core.PlayPlan) (*core.PlayPlan, *Verdict, string, error) {
				return evalPlanWithInputsContext(ctx, level, path, q, st, p, inputs)
			}, &stats,
		); extraEvals > 0 {
			if refined != nil && refined.key.better(overall.key) {
				overall = refined
				snap.Evaluated = stats.Evaluated
				snap.BestStars, snap.BestLine = starsOf(overall.v), verdictLine(overall.v, maxLife)
				emit("refining", fmt.Sprintf("战术精修命中：%s -> %s", label, snap.BestLine))
				if starsOf(overall.v) == 3 {
					out.OK = true
					out.Note = fmt.Sprintf("通过条件战术动作达成三星（%s）", label)
				} else {
					out.Note = fmt.Sprintf("战术精修后最优（%s）：%s", label, verdictLine(overall.v, maxLife))
				}
			}
		}
	}
	// A retreat can help even if the scheduled return never executes.
	// Replay the shorter plan before replacing the exported result.
	if overall != nil && overall.plan != nil {
		if p, ok := withoutLateReturns(*overall.plan, overall.v); ok {
			plan, v, why, err := evalPlanWithInputsContext(searchCtx, level, path, q, st, p, inputs)
			if stats.record("cleanup", why, v, err) && len(planState(p, nil)) >= minOps {
				if rankOf(v) == overall.key && v.Elapsed == overall.v.Elapsed && v.Leaks == overall.v.Leaks && v.Deployed == len(p.Deploys) && len(v.CostDenied) == 0 && len(v.DeployRejected) == 0 && len(v.CivilianLosses) == 0 {
					overall.plan, overall.v = plan, v
					out.Note = fmt.Sprintf("已回放核实，省去战斗结束后的再部署。%s", verdictLine(v, maxLife))
				}
			}
		}
	}
	// Preserve explicit wall budgets and manual searches. Run this only on
	// the final plan, so tactic reconstruction cannot undo a moved return.
	if _, matched := out.Params["matched_squad"]; matched && q.MaxWallSec == 0 && overall != nil && (len(flights) > 0 && overall.v.Leaks > 0 || overall.v.Leaks == 1 || len(overall.v.CivilianLosses) > 0 || (overall.key.linkedSafe > 0 && !overall.v.Won)) {
		eval := func(p core.PlayPlan) postEvaluation {
			if n := len(planState(p, nil)); n < minOps || n > maxOps {
				return postEvaluation{skipped: true}
			}
			_, v, why, err := evalPlanWithInputsContext(searchCtx, level, path, q, st, p, inputs)
			return postEvaluation{v: v, why: why, err: err}
		}
		p, v := overall.plan, overall.v
		view := SearchView{
			Stage: st, BaseCands: baseCands, Roles: roles, RespawnByOp: respawnByOp, AllyPool: allyPool, Roster: roster, MaxOps: maxOps, Support: q.Support,
		}
		if len(flights) > 0 && v.Leaks > 0 {
			p, v = repairFlightReturns(p, v, leakIdx, view, &stats, eval)
		}
		if v.Leaks == 1 {
			p, v, _ = refineSingleLeak(p, v, leakIdx, st.Map.MeleeSpots(), roles, st.Options.CharacterLimit, minOps, &stats, eval)
			if plans := sealInterceptions(p, v, view, q); len(plans) > 0 {
				seen := map[string]bool{}
				p, v = bestPostPlan(p, v, plans, seen, &stats, eval)
				if rankOf(v).linkedSafe > 0 {
					p, v = bestPostPlan(p, v, primaryOpeningMoves(p, v, leakIdx), seen, &stats, eval)
				}
			}
		}
		if v.Leaks == 0 && rankOf(v).linkedSafe > 0 && !v.Won {
			p, v = repairLinkedReturns(p, v, leakIdx, view, &stats, eval)
		} else if v.Leaks == 0 && len(v.CivilianLosses) > 0 {
			p, v, _ = barrageEscortStrategy{}.RefineWindow(st, p, v, roles, respawnByOp, func(p core.PlayPlan) *Verdict { return eval(p).record(&stats) })
		}
		if p != overall.plan {
			overall.plan, overall.v, overall.key = p, v, rankOf(v)
			out.OK = starsOf(v) == 3

			names := map[string]bool{}
			for _, d := range p.Deploys {
				names[d.Operator] = true
			}
			out.Depth = len(names)
			out.Note = fmt.Sprintf("%s：%s", p.Title, verdictLine(v, maxLife))
			snap.Evaluated, snap.BestStars, snap.BestLine = stats.Evaluated, starsOf(v), out.Note
			emit("refining", out.Note)
		}
	}
	// Recheck final timed withdrawals against the windows of the selected
	// replay. Earlier tactics may have shifted the dependent's death times.
	if overall != nil && overall.plan != nil && overall.key.linkedSafe > 0 && searchCtx.Err() == nil {
		for _, p := range finalWindowExtensions(*overall.plan, overall.v) {
			if searchCtx.Err() != nil {
				break
			}
			plan, v, why, err := evalPlanWithInputsContext(searchCtx, level, path, q, st, p, inputs)
			if stats.record("refining", why, v, err) && rankOf(v).better(overall.key) {
				overall.plan, overall.v, overall.key = plan, v, rankOf(v)
				out.OK = starsOf(v) == 3
				out.Note = fmt.Sprintf("延后主目标窗口撤退：%s", verdictLine(v, maxLife))
				if out.OK {
					break
				}
			}
		}
	}
	out.Evaluated = stats.Evaluated
	out.Placeholders = stats.Placeholders
	out.Covered = stats
	if overall == nil && stats.Incomplete > 0 {
		out.Status = "incomplete"
		out.Stars = -1
		out.Note = "机制未完成，未产生战斗判决；参见具名占位"
	}
	if overall != nil {
		overall.state = planState(*overall.plan, overall.state)
		out.Depth = len(overall.state)
		out.Plan = mustJSON(overall.plan)
		out.resultKey = overall.key
		out.Verdict = mustJSON(overall.v)
		out.Stars = starsOf(overall.v)
		if out.Note == "" {
			out.Note = fmt.Sprintf("在 %d 人以内没找到三星；最好的是 %d 人方案 —— %s",
				maxOps, len(overall.state), verdictLine(overall.v, maxLife))
		}
	}
	out.recordSolveFacts(overall, searchCtx.Err() != nil)
	var verdict *Verdict
	if overall != nil {
		verdict = overall.v
	}
	return solvePassResult{SolveOut: out, query: q, verdict: verdict}, nil
}

func shouldBreakBeamForRemnantFinisher(depth, minOps, maxOps, maxLife int, v *Verdict) bool {
	if v == nil || depth < minOps || !v.TimedOut || v.Leaks != 0 || v.Life != maxLife || len(v.RemnantPositions) == 0 || starsOf(v) >= 3 {
		return false
	}
	if maxOps > 0 && depth >= maxOps-2 {
		return true
	}
	return v.OperatorDeaths == 0 && v.clearableRemnants() <= 2
}

func (out *SolveOut) recordSolveFacts(overall *scoredState, exhausted bool) {
	if out.Support != "" {
		deployed := false
		if overall != nil && overall.plan != nil {
			deployed = slices.ContainsFunc(overall.plan.Deploys, func(d core.DeployOrder) bool { return d.Operator == out.Support })
		}
		out.Params["support_deployed"] = deployed
	}
	if out.OK {
		return
	}
	stats := out.Covered
	var reason string
	switch {
	case overall == nil && stats.Incomplete > 0:
		reason = "incomplete_mechanisms"
	case overall != nil && overall.v.Won:
		reason = "sub_3star"
	case exhausted:
		reason = "budget_exhausted"
	case overall != nil:
		reason = "combat_failed"
	}
	facts := map[string]any{"incomplete_count": stats.Incomplete, "has_placeholders": len(stats.Placeholders) > 0, "budget_exhausted": exhausted}
	// Empty candidate sets have no combat verdict or applicable failure reason.
	if reason != "" {
		facts["reason"] = reason
	}
	out.Params["failure_attribution"] = facts
}

func chooseSquadResult(out, alt SolveOut) SolveOut {
	selected := len(alt.Verdict) > 0 && alt.resultKey.better(out.resultKey)
	if selected {
		out, alt = alt, out
		out.Note = "备选编队。" + out.Note
	}
	out.Params["alternative_selected"] = selected
	out.Params["other_evaluated"] = alt.Evaluated
	out.Evaluated += alt.Evaluated
	out.Covered.Evaluated += alt.Covered.Evaluated
	out.Covered.StatesBuilt += alt.Covered.StatesBuilt
	out.Covered.Canceled += alt.Covered.Canceled
	out.Covered.Discarded += alt.Covered.Discarded
	out.Covered.Stars3 += alt.Covered.Stars3
	out.Covered.PlanInvalid += alt.Covered.PlanInvalid
	out.Covered.SpecFailed += alt.Covered.SpecFailed
	out.Covered.SimFailed += alt.Covered.SimFailed
	out.Covered.DedupeHit += alt.Covered.DedupeHit
	out.Covered.Incomplete += alt.Covered.Incomplete
	out.Covered.Placeholders = mechanisms.Merge(out.Covered.Placeholders, alt.Covered.Placeholders)
	out.Placeholders = out.Covered.Placeholders
	if facts, ok := out.Params["failure_attribution"].(map[string]any); ok {
		facts["incomplete_count"] = out.Covered.Incomplete
		facts["has_placeholders"] = len(out.Placeholders) > 0
	}
	if out.Covered.FirstError == "" {
		out.Covered.FirstError = alt.Covered.FirstError
	}
	return out
}

// --- Three-Star Plan Ablation ---

// ablateThreeStarPlan 在找到 3★ 完整解后执行反向删人精简：
// 逐一尝试剔除非必要干员，若仍能 3★ 通关则采纳更少人的高效阵容。
func ablateThreeStarPlan(
	ctx context.Context,
	best scoredState,
	minOps int,
	eval func(context.Context, []CandidateRow) (*core.PlayPlan, *Verdict, string, error),
) (scoredState, int) {
	if starsOf(best.v) != 3 || len(best.state) <= minOps {
		return best, 0
	}
	extraEvals := 0
	current := best
	for len(current.state) > minOps {
		improved := false
		// 从后往前尝试删人（后补的干员更容易是冗余位）
		for i := len(current.state) - 1; i >= 0; i-- {
			if ctx != nil && ctx.Err() != nil {
				return current, extraEvals
			}
			reduced := make([]CandidateRow, 0, len(current.state)-1)
			reduced = append(reduced, current.state[:i]...)
			reduced = append(reduced, current.state[i+1:]...)
			p, v, _, err := eval(ctx, reduced)
			extraEvals++
			if err == nil && v != nil && starsOf(v) == 3 {
				current = scoredState{key: rankOf(v), state: reduced, plan: p, v: v}
				improved = true
				break
			}
		}
		if !improved {
			break
		}
	}
	return current, extraEvals
}
