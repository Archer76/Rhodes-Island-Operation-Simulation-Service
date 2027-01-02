package main

import (
	"errors"
	"time"

	"rios-sim/app/runtimeenv"
)

// 常驻桥会话已解耦至 rios-sim/app/runtimeenv；本文件保留 TUI 内部薄适配。

type bridgeSession struct {
	inner *runtimeenv.BridgeSession
}

func newBridgeSession() (*bridgeSession, error) {
	s, err := runtimeenv.NewBridgeSession()
	if err != nil {
		return nil, err
	}
	return &bridgeSession{inner: s}, nil
}

func (s *bridgeSession) call(cmd string, extra map[string]any, timeout time.Duration) (*bridgeResp, error) {
	if s == nil || s.inner == nil {
		return nil, errors.New("登录会话尚未建立，请重新登录")
	}
	return s.inner.Call(cmd, extra, timeout)
}

func (s *bridgeSession) loginStart(timeout time.Duration) (*loginStartData, error) {
	resp, err := s.call("login_start", nil, timeout)
	if err != nil {
		return nil, err
	}
	return &loginStartData{
		Phase:    resp.Phase,
		URL:      resp.URL,
		QRMatrix: resp.QRMatrix,
		QRSize:   resp.QRSize,
		QRNote:   resp.QRNote,
		Text:     resp.Text,
	}, nil
}

func (s *bridgeSession) loginPoll(timeout time.Duration) (*loginPollData, error) {
	resp, err := s.call("login_poll", nil, timeout)
	if err != nil {
		return nil, err
	}
	return &loginPollData{
		Phase:  resp.Phase,
		Status: resp.Status,
		Text:   resp.Text,
		URL:    resp.URL,
	}, nil
}

func (s *bridgeSession) close() {
	if s != nil && s.inner != nil {
		_ = s.inner.Close()
	}
}
