package runtimeenv

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// BridgeSession 是常驻的 Python 桥进程会话，供扫码登录（login_start + 多次 login_poll）等长连接流程使用。
type BridgeSession struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *bufio.Reader
	errBuf *bytes.Buffer
	nextID int
	closed bool
}

// NewBridgeSession 启动一个常驻桥进程。
func NewBridgeSession() (*BridgeSession, error) {
	b, err := NewBridgeClient()
	if err != nil {
		return nil, err
	}
	c := exec.Command(b.Python, b.Script)
	HideConsoleWindow(c)
	c.Env = PythonEnv()
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("★ 桥的 stdin 拿不到：%v", err)
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("★ 桥的 stdout 拿不到：%v", err)
	}
	errBuf := &bytes.Buffer{}
	c.Stderr = errBuf
	if err := c.Start(); err != nil {
		return nil, bridgeStartError(b, err)
	}
	return &BridgeSession{
		cmd:    c,
		stdin:  stdin,
		out:    bufio.NewReaderSize(stdout, 1<<20),
		errBuf: errBuf,
	}, nil
}

// Call 在常驻会话上发出一问并等待对应 id 的一行 JSON 应答。
func (s *BridgeSession) Call(cmd string, extra map[string]any, timeout time.Duration) (*BridgeResp, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, fmt.Errorf("★ 桥会话已经关了")
	}
	s.nextID++
	id := s.nextID
	payload := map[string]any{"id": id, "cmd": cmd}
	for k, v := range extra {
		payload[k] = v
	}
	blob, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("★ 请求序列化失败：%v", err)
	}
	if _, err := s.stdin.Write(append(blob, '\n')); err != nil {
		return nil, fmt.Errorf("★ 给桥写请求失败：%v（会话可能已经断了）", err)
	}
	line, err := s.readLine(timeout)
	if err != nil {
		return nil, err
	}
	var resp BridgeResp
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		return nil, fmt.Errorf("★ 桥的应答不是一行 JSON：%v\n    原文：%s", err, CutText(line, 200))
	}
	if resp.ID != id {
		return nil, fmt.Errorf("★ 应答的 id 对不上：请求 %d，应答 %d（协议串了）", id, resp.ID)
	}
	if !resp.OK {
		return nil, fmt.Errorf("★ 桥报错：%s", resp.Error)
	}
	return &resp, nil
}

func (s *BridgeSession) readLine(timeout time.Duration) (string, error) {
	type res struct {
		line string
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		line, err := s.out.ReadString('\n')
		ch <- res{line, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil && strings.TrimSpace(r.line) == "" {
			return "", fmt.Errorf("★ 桥没有给出应答行（%v）\n    stderr：%s",
				r.err, TailLines(s.errBuf.String(), 6))
		}
		return strings.TrimSpace(r.line), nil
	case <-time.After(timeout):
		return "", fmt.Errorf("★ 桥在 %s 内没给应答（已超时）。\n"+
			"    stderr：%s", timeout, TailLines(s.errBuf.String(), 6))
	}
}

// Close 关闭常驻会话并回收子进程；可重复安全调用。
func (s *BridgeSession) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
	}
	return nil
}
