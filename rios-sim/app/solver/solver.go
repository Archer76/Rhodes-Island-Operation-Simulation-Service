package solver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"rios-sim/app/account"
	"rios-sim/app/runtimeenv"
	"rios-sim/core"
	"rios-sim/mechanisms"
	"rios-sim/progress"
)

const (
	AutoPool     = 24
	DepthStart   = 4
	DepthStep    = 2
	SquadCap     = 12
	SolveTimeout = 30 * time.Minute
)

// SolveStepView 是引擎 solve 应答中的单层搜索摘要。
type SolveStepView struct {
	Depth  int      `json:"depth"`
	Tried  int      `json:"tried"`
	Kept   int      `json:"kept"`
	Stars  int      `json:"stars"`
	Line   string   `json:"line"`
	Who    []string `json:"who"`
	States int      `json:"states"`
}

// SolveOutView 是引擎 solve 段的结构化结果。
type SolveOutView struct {
	Status       string           `json:"status"`
	Placeholders []mechanisms.Gap `json:"placeholders,omitempty"`
	OK           bool             `json:"ok"`
	Plan         json.RawMessage  `json:"plan"`
	Verdict      json.RawMessage  `json:"verdict"`
	Stars        int              `json:"stars"`
	Steps        []SolveStepView  `json:"steps"`
	Depth        int              `json:"depth"`
	Evaluated    int              `json:"evaluated"`
	Note         string           `json:"note"`
	Support      string           `json:"support"`
}

// SolveParams 是单轮或多轮阶梯解算的输入参数。
type SolveParams struct {
	LevelID     string   `json:"level_id"`
	RosterPath  string   `json:"roster_path"`
	Difficulty  string   `json:"difficulty"`
	Pool        []string `json:"pool"`
	PerOp       int      `json:"per_op"`
	Beam        int      `json:"beam"`
	Support     string   `json:"support,omitempty"`
	DeployLimit int      `json:"deploy_limit,omitempty"`
	Ladder      []int    `json:"ladder,omitempty"`
}

// SolveEvent 是多轮阶梯解算过程中向界面推送的结构化事件。
type SolveEvent struct {
	TaskID   uint64             `json:"task_id"`
	Kind     string             `json:"kind"` // "round_start" | "progress" | "round_done" | "finished"
	Round    int                `json:"round"`
	Depth    int                `json:"depth"`
	Snapshot *progress.Snapshot `json:"snapshot,omitempty"`
	Result   *SolveOutView      `json:"result,omitempty"`
	Error    string             `json:"error,omitempty"`
}

// Service 提供解算候选池构造、单轮/多轮流式解算与 MAA 导出。
type Service struct {
	Client *runtimeenv.EngineClient // 可选注入（测试用）；nil 时自动通过 NewEngineClient 解析
}

// NewService 返回默认 solver 服务实例。
func NewService() *Service { return &Service{} }

// DepthLadder 生成从 4 人起、步长 2、封顶于 deployLimit（上限 12）的自动加深阶梯。
func DepthLadder(deployLimit int) []int {
	capVal := deployLimit
	if capVal <= 0 {
		capVal = SquadCap
	}
	if capVal > SquadCap {
		capVal = SquadCap
	}
	if capVal <= DepthStart {
		return []int{capVal}
	}
	out := []int{}
	for d := DepthStart; d <= capVal; d += DepthStep {
		out = append(out, d)
	}
	if out[len(out)-1] != capVal {
		out = append(out, capVal)
	}
	return out
}

// BuildPool 构造解算人选池：已选干员 +（mode=="auto" 时按练度补充至 AutoPool）。
func BuildPool(squad []string, mode string, roster *account.RosterData) ([]string, string) {
	inRoster := map[string]bool{}
	if roster != nil {
		for _, op := range roster.Operators {
			inRoster[op.Name] = true
		}
	}
	kept := []string{}
	missing := []string{}
	for _, n := range squad {
		if inRoster[n] {
			kept = append(kept, n)
		} else {
			missing = append(missing, n)
		}
	}
	if mode == "only" {
		note := fmt.Sprintf("只用勾的 %d 人", len(kept))
		if len(missing) > 0 {
			note += "（名册里没有：" + strings.Join(firstN(missing, 3), "、") + "）"
		}
		if len(kept) == 0 {
			note = "「只用我选的」但一个人都没勾——池子是空的，搜不出东西。" +
				"回去勾人，或按 M 换成「允许程序补充」。"
		}
		return kept, note
	}
	extra := []string{}
	want := AutoPool - len(kept)
	if want < 0 {
		want = 0
	}
	if roster != nil && want > 0 {
		seen := map[string]bool{}
		byName := make(map[string]account.RosterOperator, len(roster.Operators))
		for _, op := range roster.Operators {
			byName[op.Name] = op
		}
		haveProf := map[string]int{}
		for _, n := range kept {
			seen[n] = true
			if op, ok := byName[n]; ok {
				if p := normalizeProfession(op.Profession); p != "" {
					haveProf[p]++
				}
			}
		}
		ops := make([]account.RosterOperator, 0, len(roster.Operators))
		for _, op := range roster.Operators {
			if roster.Source == "selftest" || core.IsOperatorImplemented(op.Name) || core.IsOperatorImplemented(op.CharID) {
				ops = append(ops, op)
			}
		}
		account.SortByLevelDesc(ops)

		// 职业均衡保底配额：避免高难图自动选池被满级纯输出占满而缺少医疗/先锋/重装/辅助
		quotas := []struct {
			prof string
			min  int
		}{
			{"MEDIC", 4},
			{"PIONEER", 3},
			{"TANK", 3},
			{"SUPPORT", 2},
			{"WARRIOR", 3},
			{"SNIPER", 2},
			{"CASTER", 2},
			{"SPECIAL", 2},
		}
		for _, q := range quotas {
			if len(extra) >= want {
				break
			}
			need := q.min - haveProf[q.prof]
			if need <= 0 {
				continue
			}
			for _, op := range ops {
				if len(extra) >= want || need <= 0 {
					break
				}
				if seen[op.Name] || !inRoster[op.Name] {
					continue
				}
				if normalizeProfession(op.Profession) != q.prof {
					continue
				}
				seen[op.Name] = true
				extra = append(extra, op.Name)
				haveProf[q.prof]++
				need--
			}
		}

		// 剩余名额按练度从高到低补齐至 AutoPool
		for _, op := range ops {
			if len(extra) >= want {
				break
			}
			if !seen[op.Name] && inRoster[op.Name] {
				seen[op.Name] = true
				extra = append(extra, op.Name)
			}
		}
	}
	if len(kept) == 0 && len(extra) == 0 {
		return nil, "名册是空的，池子里一个人都没有。"
	}
	note := fmt.Sprintf("勾的 %d 人 + 按职业均衡与练度补 %d 人（共 %d 人）",
		len(kept), len(extra), len(kept)+len(extra))
	if len(missing) > 0 {
		note += "　名册里没有：" + strings.Join(firstN(missing, 3), "、")
	}
	return append(kept, extra...), note
}

// normalizeProfession 统一英文职业代码与中文职业名称，便于自动选池按职业做保底配额。
func normalizeProfession(p string) string {
	switch strings.ToUpper(strings.TrimSpace(p)) {
	case "MEDIC", "医疗":
		return "MEDIC"
	case "PIONEER", "先锋":
		return "PIONEER"
	case "TANK", "重装":
		return "TANK"
	case "SUPPORT", "辅助":
		return "SUPPORT"
	case "WARRIOR", "近卫":
		return "WARRIOR"
	case "SNIPER", "狙击":
		return "SNIPER"
	case "CASTER", "术师":
		return "CASTER"
	case "SPECIAL", "特种":
		return "SPECIAL"
	default:
		return ""
	}
}

func firstN(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	return xs[:n]
}

// BuildRequest 构造发送给引擎的 solve 单行 JSON 请求对象。
func BuildRequest(p SolveParams, depth int) map[string]any {
	spec := map[string]any{
		"roster":     p.RosterPath,
		"operators":  p.Pool,
		"max_ops":    depth,
		"min_ops":    1,
		"beam":       p.Beam,
		"per_op":     p.PerOp,
		"difficulty": p.Difficulty,
	}
	if p.Support != "" {
		spec["support"] = p.Support
	}
	return map[string]any{"id": 1, "cmd": "solve", "level": p.LevelID, "spec": spec}
}

func (s *Service) engineClient() (*runtimeenv.EngineClient, error) {
	if s != nil && s.Client != nil {
		return s.Client, nil
	}
	return runtimeenv.NewEngineClient()
}

// RunRound 执行单轮流式解算，通过 emit 推送实时进度快照。
func (s *Service) RunRound(ctx context.Context, p SolveParams, depth int, emit func(progress.Snapshot)) (SolveOutView, error) {
	var out SolveOutView
	ec, err := s.engineClient()
	if err != nil {
		return out, err
	}
	raw, err := ec.CallSolveStreaming(ctx, BuildRequest(p, depth), emit)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("★ solve 段解不开：%w", err)
	}
	return out, nil
}

// RunLadder 按阶梯深度逐轮解算，直到获得三星完整方案或耗尽阶梯；
// 保留历史最佳完整方案，避免后续轮次返回 incomplete 时覆盖早期可用结果。
func (s *Service) RunLadder(ctx context.Context, taskID uint64, p SolveParams, emit func(SolveEvent)) (SolveOutView, error) {
	ladder := p.Ladder
	if len(ladder) == 0 {
		ladder = DepthLadder(p.DeployLimit)
	}
	var best SolveOutView
	hasBest := false

	for round, depth := range ladder {
		if ctx != nil && ctx.Err() != nil {
			return best, ctx.Err()
		}
		if emit != nil {
			emit(SolveEvent{TaskID: taskID, Kind: "round_start", Round: round, Depth: depth})
		}
		roundCtx, cancel := context.WithTimeout(ctxOrBg(ctx), SolveTimeout)
		out, err := s.RunRound(roundCtx, p, depth, func(snap progress.Snapshot) {
			if emit != nil {
				cp := snap
				emit(SolveEvent{TaskID: taskID, Kind: "progress", Round: round, Depth: depth, Snapshot: &cp})
			}
		})
		cancel()
		if err != nil {
			if emit != nil {
				emit(SolveEvent{TaskID: taskID, Kind: "round_done", Round: round, Depth: depth, Error: err.Error()})
			}
			if hasBest {
				return best, nil
			}
			return best, err
		}

		isComplete := out.Status != "incomplete" && len(out.Plan) > 0
		if !hasBest || (isComplete && (!bestComplete(best) || out.Stars >= best.Stars)) {
			best = out
			hasBest = true
		}
		if emit != nil {
			cp := out
			emit(SolveEvent{TaskID: taskID, Kind: "round_done", Round: round, Depth: depth, Result: &cp})
		}
		if isComplete && out.OK && out.Stars >= 3 {
			break
		}
	}

	if emit != nil {
		cp := best
		emit(SolveEvent{TaskID: taskID, Kind: "finished", Result: &cp})
	}
	return best, nil
}

func bestComplete(out SolveOutView) bool {
	return out.Status != "incomplete" && len(out.Plan) > 0
}

func ctxOrBg(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
