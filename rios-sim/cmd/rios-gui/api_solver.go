package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rios-sim/app/account"
	"rios-sim/app/solver"
	"rios-sim/maa"
	"rios-sim/mechanisms"
)

const EventSolverProgress = "solver:event"

// PoolPreview 返回构造后的人选池及说明。
type PoolPreview struct {
	Pool []string `json:"pool"`
	Note string   `json:"note"`
}

// SolveStartRequest 是前端发起阶梯解算的输入。
type SolveStartRequest struct {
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

// ResultInspection 汇总解算结果的战斗判决、机制缺口与实际出场干员。
type ResultInspection struct {
	Verdict   *solver.VerdictView `json:"verdict,omitempty"`
	Stars     int                 `json:"stars"`
	Blocked   bool                `json:"blocked"`
	Gaps      []mechanisms.Gap    `json:"gaps,omitempty"`
	GapsText  string              `json:"gaps_text,omitempty"`
	Operators []maa.UsedOperator  `json:"operators,omitempty"`
	Brief     string              `json:"brief,omitempty"`
}

// SolverAPI 是流式阶梯解算、取消控制与 MAA 作业导出的 Wails 薄绑定层。
type SolverAPI struct {
	ctx     context.Context
	svc     *solver.Service
	mu      sync.Mutex
	cancel  context.CancelFunc
	taskSeq atomic.Uint64
}

func NewSolverAPI() *SolverAPI {
	return &SolverAPI{svc: solver.NewService()}
}

func (a *SolverAPI) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *SolverAPI) PreviewPool(squad []string, mode string, roster *account.RosterData) PoolPreview {
	pool, note := solver.BuildPool(squad, mode, roster)
	return PoolPreview{Pool: pool, Note: note}
}

func (a *SolverAPI) DepthLadder(deployLimit int) []int {
	return solver.DepthLadder(deployLimit)
}

func (a *SolverAPI) StartSolve(req SolveStartRequest) (uint64, error) {
	if len(req.Pool) == 0 {
		return 0, fmt.Errorf("解算人选池为空，请先选择干员或同步名册")
	}
	if req.LevelID == "" {
		return 0, fmt.Errorf("尚未选择关卡")
	}
	if req.PerOp <= 0 {
		req.PerOp = 4
	}
	if req.Beam <= 0 {
		req.Beam = 4
	}

	a.CancelSolve()

	taskID := a.taskSeq.Add(1)
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	runCtx, cancel := context.WithCancel(parent)
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()

	params := solver.SolveParams{
		LevelID:     req.LevelID,
		RosterPath:  req.RosterPath,
		Difficulty:  req.Difficulty,
		Pool:        req.Pool,
		PerOp:       req.PerOp,
		Beam:        req.Beam,
		Support:     req.Support,
		DeployLimit: req.DeployLimit,
		Ladder:      req.Ladder,
	}

	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.cancel = nil
			a.mu.Unlock()
		}()
		_, err := a.svc.RunLadder(runCtx, taskID, params, func(ev solver.SolveEvent) {
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, EventSolverProgress, ev)
			}
		})
		if err != nil && a.ctx != nil {
			runtime.EventsEmit(a.ctx, EventSolverProgress, solver.SolveEvent{
				TaskID: taskID,
				Kind:   "error",
				Error:  err.Error(),
			})
		}
	}()

	return taskID, nil
}

func (a *SolverAPI) CancelSolve() bool {
	a.mu.Lock()
	cancel := a.cancel
	a.cancel = nil
	a.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (a *SolverAPI) InspectResult(planRaw string, rosterPath string, status string, placeholders []mechanisms.Gap, verdictRaw string) (*ResultInspection, error) {
	pRaw := json.RawMessage(planRaw)
	vRaw := json.RawMessage(verdictRaw)
	blocked, gaps := solver.CheckMechanismGaps(status, placeholders, vRaw, pRaw)

	out := &ResultInspection{
		Blocked:  blocked,
		Gaps:     gaps,
		GapsText: solver.FormatMechanismGaps(gaps),
	}

	if len(vRaw) > 0 {
		var v solver.VerdictView
		if err := json.Unmarshal(vRaw, &v); err == nil {
			out.Verdict = &v
			out.Stars = solver.StarsOfVerdict(v)
		}
	}

	if len(pRaw) > 0 && rosterPath != "" {
		_, ops, err := solver.InspectSolvedPlan(pRaw, rosterPath)
		if err == nil {
			out.Operators = ops
			out.Brief = maa.OperatorsBrief(ops)
		}
	}
	return out, nil
}

func (a *SolverAPI) ExportMAA(req solver.ExportRequest) (*solver.ExportResult, error) {
	return a.svc.ExportMAA(req)
}
