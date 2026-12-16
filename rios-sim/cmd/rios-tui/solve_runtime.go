package main

import (
	"context"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"rios-sim/app/solver"
	"rios-sim/progress"
)

var solveTaskSequence atomic.Uint64

type solveProgressMsg struct {
	taskID   uint64
	round    int
	snapshot progress.Snapshot
}

type solveTask struct {
	id      uint64
	round   int
	ctx     context.Context
	cancel  context.CancelFunc
	updates chan solveProgressMsg
	result  chan solveRoundMsg
	exited  chan struct{}
}

// The screen owns a task; commands only read its channels. Neither process IO
// nor simulation runs in the Bubble Tea update loop. A one-slot mailbox keeps
// the newest snapshot without blocking the engine behind a slow renderer.
func startSolveTask(id uint64, round int, p solveParams, depth int) *solveTask {
	ctx, cancel := context.WithTimeout(context.Background(), solveTimeout)
	t := &solveTask{id: id, round: round, ctx: ctx, cancel: cancel,
		updates: make(chan solveProgressMsg, 1), result: make(chan solveRoundMsg, 1), exited: make(chan struct{})}
	go func() {
		defer close(t.exited)
		defer cancel()
		out, err := runSolveStreaming(ctx, p, depth, func(s progress.Snapshot) {
			m := solveProgressMsg{taskID: id, round: round, snapshot: s}
			select {
			case t.updates <- m:
			default:
				select {
				case <-t.updates:
				default:
				}
				select {
				case t.updates <- m:
				default:
				}
			}
		})
		t.result <- solveRoundMsg{taskID: id, round: round, depth: depth, out: out, err: err}
	}()
	return t
}

func (t *solveTask) next() tea.Cmd {
	return func() tea.Msg {
		select {
		case m := <-t.updates:
			return m
		default:
		}
		select {
		case m := <-t.updates:
			return m
		case m := <-t.result:
			return t.finalMessage(m)
		case <-t.ctx.Done():
			<-t.exited
			return t.finalMessage(<-t.result)
		}
	}
}

func (t *solveTask) finalMessage(m solveRoundMsg) tea.Msg {
	select {
	case p := <-t.updates:
		t.result <- m
		return p
	default:
		return m
	}
}

func toAppSolveParams(p solveParams) solver.SolveParams {
	return solver.SolveParams{
		LevelID:    p.levelID,
		RosterPath: p.rosterPath,
		Difficulty: p.difficulty,
		Pool:       p.pool,
		PerOp:      p.perOp,
		Beam:       p.beam,
		Support:    p.support,
	}
}

func solveRequest(p solveParams, depth int) map[string]any {
	return solver.BuildRequest(toAppSolveParams(p), depth)
}

func runSolveStreaming(ctx context.Context, p solveParams, depth int, emit func(progress.Snapshot)) (solveOutView, error) {
	return solver.NewService().RunRound(ctx, toAppSolveParams(p), depth, emit)
}

func (e *engineClient) solveStreaming(ctx context.Context, p solveParams, depth int, emit func(progress.Snapshot)) (solveOutView, error) {
	svc := &solver.Service{Client: e.toRuntime()}
	return svc.RunRound(ctx, toAppSolveParams(p), depth, emit)
}
