package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"rios-sim/app/account"
)

// AccountAPI 是森空岛账号管理、扫码登录与名册拉取的 Wails 薄绑定层。
type AccountAPI struct {
	ctx  context.Context
	svc  *account.Service
	mu   sync.Mutex
	qr   *account.QRLoginSession
}

func NewAccountAPI() *AccountAPI {
	return &AccountAPI{svc: account.NewService()}
}

func (a *AccountAPI) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *AccountAPI) ctxOrBg() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *AccountAPI) Ping() (*account.PingInfo, error) {
	return a.svc.Ping(a.ctxOrBg())
}

func (a *AccountAPI) ListAccounts() (*account.AccountsInfo, error) {
	return a.svc.ListAccounts(a.ctxOrBg())
}

func (a *AccountAPI) Activate(uid string) error {
	return a.svc.Activate(a.ctxOrBg(), uid)
}

func (a *AccountAPI) Logout() error {
	return a.svc.Logout(a.ctxOrBg())
}

func (a *AccountAPI) FillAccounts() (*account.FillResult, error) {
	return a.svc.FillAccounts(a.ctxOrBg())
}

func (a *AccountAPI) FetchRoster() (*account.RosterData, error) {
	return a.svc.FetchRoster(a.ctxOrBg())
}

func (a *AccountAPI) StartQRLogin() (*account.QRStartInfo, error) {
	a.mu.Lock()
	if a.qr != nil {
		_ = a.qr.Close()
		a.qr = nil
	}
	sess, err := a.svc.NewQRLoginSession()
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	a.qr = sess
	a.mu.Unlock()

	info, err := sess.Start(30 * time.Second)
	if err != nil {
		_ = a.CancelQRLogin()
		return nil, err
	}
	return info, nil
}

func (a *AccountAPI) PollQRLogin() (*account.QRPollInfo, error) {
	a.mu.Lock()
	sess := a.qr
	a.mu.Unlock()
	if sess == nil {
		return nil, fmt.Errorf("扫码会话未启动")
	}
	info, err := sess.Poll(30 * time.Second)
	if err != nil {
		return nil, err
	}
	if info.Phase == "done" || info.Phase == "expired" || info.Phase == "error" {
		_ = a.CancelQRLogin()
	}
	return info, nil
}

func (a *AccountAPI) CancelQRLogin() error {
	a.mu.Lock()
	sess := a.qr
	a.qr = nil
	a.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.Close()
}
