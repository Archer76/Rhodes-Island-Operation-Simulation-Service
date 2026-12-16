package runtimeenv

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"rios-sim/progress"
)

// LoadOptions 是引擎 load 应答中 stage.options 的常用字段。
type LoadOptions struct {
	CharacterLimit int `json:"character_limit"`
	MaxLifePoint   int `json:"max_life_point"`
	InitialCost    int `json:"initial_cost"`
	MaxCost        int `json:"max_cost"`
}

// EngineClient 封装对 rios-sim.exe 的单行 JSON 协议与流式进度调用。
type EngineClient struct {
	Path string
	Args []string
	Dir  string
}

// NewEngineClient 定位引擎 exe 与工作目录；找不到时具名失败。
func NewEngineClient() (*EngineClient, error) {
	path, tried, err := FindEngineExe()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, fmt.Errorf("未找到推演引擎 %s。请确认它与主程序位于同一目录，或通过环境变量 %s 指定路径。已检查路径：%s",
			EngineExe, EnvEngine, strings.Join(DisplayRelPaths(tried), "、"))
	}
	return &EngineClient{Path: path, Dir: EngineWorkDir()}, nil
}

// NewCustomEngineClient 用于测试注入隔离的协议对端进程。
func NewCustomEngineClient(path string, args []string, dir string) *EngineClient {
	return &EngineClient{Path: path, Args: args, Dir: dir}
}

// Call 执行一次非流式引擎请求，返回完整顶层字段表。
func (e *EngineClient) Call(ctx context.Context, cmd string, id int, level string, spec any, timeout time.Duration) (map[string]json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req := map[string]any{"id": id, "cmd": cmd}
	if level != "" {
		req["level"] = level
	}
	if spec != nil {
		req["spec"] = spec
	}
	line, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("★ 请求序列化失败：%v", err)
	}

	c := exec.CommandContext(callCtx, e.Path, e.Args...)
	HideConsoleWindow(c)
	if e.Dir != "" {
		c.Dir = e.Dir
	}
	if d := EngineDataRoot(); d != "" {
		c.Env = append(os.Environ(), "RIOS_DATA="+d)
	}
	var out, errBuf bytes.Buffer
	c.Stdout, c.Stderr = &out, &errBuf
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("★ 引擎的 stdin 拿不到：%v", err)
	}
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("★ 起引擎失败：%v（exe %s，cwd %s）", err, e.Path, e.Dir)
	}
	if _, err := stdin.Write(append(line, '\n')); err != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
		return nil, fmt.Errorf("★ 给引擎写请求失败：%v", err)
	}
	_ = stdin.Close()
	_ = c.Wait()

	text := FirstJSONLine(out.String())
	if text == "" {
		if callCtx.Err() != nil {
			return nil, fmt.Errorf("推演引擎执行超时（%s），建议适当减小搜索深度或宽度参数后重试。", timeout)
		}
		return nil, fmt.Errorf("推演引擎未返回有效结果：%s", TailLines(errBuf.String(), 6))
	}
	return DecodeEngineResponse(text, id)
}

// DecodeEngineResponse 校验引擎单行 JSON 应答的 id 与 ok 字段。
func DecodeEngineResponse(text string, id int) (map[string]json.RawMessage, error) {
	var head struct {
		ID    int    `json:"id"`
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &head); err != nil {
		return nil, fmt.Errorf("★ 引擎的应答不是一行 JSON：%v\n    原文：%s", err, CutText(text, 200))
	}
	if head.ID != id {
		return nil, fmt.Errorf("★ 应答的 id 对不上：请求 %d，应答 %d（协议串了）", id, head.ID)
	}
	if !head.OK {
		return nil, fmt.Errorf("★ 引擎报错：%s", head.Error)
	}
	var full map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &full); err != nil {
		return nil, fmt.Errorf("★ 引擎应答解不开：%v", err)
	}
	return full, nil
}

// CallLoad 向引擎查询关卡 stage.options。
func (e *EngineClient) CallLoad(ctx context.Context, level string) (LoadOptions, error) {
	var out LoadOptions
	fields, err := e.Call(ctx, "load", 1, level, nil, 20*time.Second)
	if err != nil {
		return out, err
	}
	raw, ok := fields["stage"]
	if !ok || len(raw) == 0 {
		return out, fmt.Errorf("★ 引擎的应答里没有 stage 段（协议变了？）：%s",
			CutText(string(MustJSONKeys(fields)), 200))
	}
	var st struct {
		Options LoadOptions `json:"options"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return out, fmt.Errorf("★ stage 段解不开：%v", err)
	}
	return st.Options, nil
}

// CallSolveRaw 执行非流式 solve 请求并返回原始 solve JSON 段。
func (e *EngineClient) CallSolveRaw(ctx context.Context, level string, spec map[string]any, timeout time.Duration) (json.RawMessage, error) {
	fields, err := e.Call(ctx, "solve", 1, level, spec, timeout)
	if err != nil {
		return nil, err
	}
	raw, ok := fields["solve"]
	if !ok || len(raw) == 0 {
		return nil, fmt.Errorf("★ 引擎的应答里没有 solve 段（协议变了？）：%s",
			CutText(string(MustJSONKeys(fields)), 200))
	}
	return raw, nil
}

// CallSolveStreaming 执行带 stderr 实时进度流的 solve 请求，返回最终 solve JSON 段。
func (e *EngineClient) CallSolveStreaming(ctx context.Context, req map[string]any, emit func(progress.Snapshot)) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	line, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, e.Path, e.Args...)
	HideConsoleWindow(c)
	if e.Dir != "" {
		c.Dir = e.Dir
	}
	if d := EngineDataRoot(); d != "" {
		c.Env = append(os.Environ(), "RIOS_DATA="+d)
	}
	c.Stdin = bytes.NewReader(append(line, '\n'))
	var stdout bytes.Buffer
	stderr := NewProgressWriter(1, emit)
	c.Stdout = &stdout
	c.Stderr = stderr
	err = c.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("推演引擎异常退出：%w；详情：%s", err, TailLines(stderr.Diagnostic(), 6))
	}
	scanner := bufio.NewScanner(&stdout)
	scanner.Buffer(make([]byte, 4096), 1<<26)
	var responseLine []byte
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		if responseLine != nil {
			return nil, fmt.Errorf("★ 解算收到多条最终应答")
		}
		responseLine = append([]byte(nil), scanner.Bytes()...)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if responseLine == nil {
		return nil, fmt.Errorf("★ 引擎没有给出应答：%s", TailLines(stderr.Diagnostic(), 6))
	}
	var resp struct {
		ID    int             `json:"id"`
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Solve json.RawMessage `json:"solve"`
	}
	if err := json.Unmarshal(responseLine, &resp); err != nil {
		return nil, fmt.Errorf("★ 解算应答解析失败：%w", err)
	}
	if resp.ID != 1 {
		return nil, fmt.Errorf("★ 解算应答 id 对不上：%d", resp.ID)
	}
	if !resp.OK {
		return nil, fmt.Errorf("推演引擎返回错误：%s", resp.Error)
	}
	if len(resp.Solve) == 0 {
		return nil, fmt.Errorf("★ 引擎应答缺 solve 段")
	}
	return resp.Solve, nil
}

// MustJSONKeys 仅用于报错摘要：列出应答顶层键名。
func MustJSONKeys(m map[string]json.RawMessage) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	blob, _ := json.Marshal(keys)
	return blob
}
