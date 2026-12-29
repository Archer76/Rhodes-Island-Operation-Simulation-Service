package main

import (
	"context"
	"encoding/json"
	"time"

	"rios-sim/app/runtimeenv"
)

// 引擎协议客户端与路径解析已解耦至 rios-sim/app/runtimeenv；本文件保留 TUI 内部薄适配。

const (
	envEngine = runtimeenv.EnvEngine
	engineExe = runtimeenv.EngineExe
)

type loadOptions = runtimeenv.LoadOptions

type engineClient struct {
	path string
	args []string
	dir  string
}

func (e *engineClient) toRuntime() *runtimeenv.EngineClient {
	return runtimeenv.NewCustomEngineClient(e.path, e.args, e.dir)
}

func newEngineClient() (*engineClient, error) {
	ec, err := runtimeenv.NewEngineClient()
	if err != nil {
		return nil, err
	}
	return &engineClient{path: ec.Path, args: ec.Args, dir: ec.Dir}, nil
}

func isReleaseTree(dir string) bool                    { return runtimeenv.IsReleaseTree(dir) }
func findEngineExe() (string, []string, error)         { return runtimeenv.FindEngineExe() }
func engineWorkDir() string                            { return runtimeenv.EngineWorkDir() }
func engineDataRoot() string                           { return runtimeenv.EngineDataRoot() }
func mustJSONKeys(m map[string]json.RawMessage) []byte { return runtimeenv.MustJSONKeys(m) }

func decodeEngineResponse(text string, id int) (map[string]json.RawMessage, error) {
	return runtimeenv.DecodeEngineResponse(text, id)
}

func (e *engineClient) call(cmd string, id int, level string, spec any,
	timeout time.Duration) (map[string]json.RawMessage, error) {
	return e.toRuntime().Call(context.Background(), cmd, id, level, spec, timeout)
}

func (e *engineClient) callSolve(p solveParams, depth int,
	timeout time.Duration) (json.RawMessage, error) {
	spec := map[string]any{
		"roster": p.rosterPath, "operators": p.pool,
		"max_ops": depth, "min_ops": 1, "beam": p.beam, "per_op": p.perOp,
		"difficulty": p.difficulty,
	}
	if p.support != "" {
		spec["support"] = p.support
	}
	return e.toRuntime().CallSolveRaw(context.Background(), p.levelID, spec, timeout)
}

func (e *engineClient) callLoad(level string) (loadOptions, error) {
	return e.toRuntime().CallLoad(context.Background(), level)
}
