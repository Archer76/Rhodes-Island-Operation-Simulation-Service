package main

import (
	"context"
	"time"

	"rios-sim/app/account"
	"rios-sim/app/bootstrap"
	"rios-sim/app/catalog"
	"rios-sim/app/runtimeenv"
)

// 本文件仅保留 TUI 内部兼容别名与薄转发，全部无界面业务均已解耦至 rios-sim/app/*。

const (
	envPython    = runtimeenv.EnvPython
	envBridge    = runtimeenv.EnvBridge
	bridgeRel    = runtimeenv.BridgeRel
	bridgeRelEng = runtimeenv.BridgeRelEng
)

type RosterOperator = runtimeenv.RosterOperator
type accountRow = runtimeenv.AccountRow
type bridgeResp = runtimeenv.BridgeResp

type rosterData = account.RosterData
type pingData = account.PingInfo
type accountsData = account.AccountsInfo
type loginPollData = account.QRPollInfo
type loginStartData = account.QRStartInfo
type fillResult = account.FillResult
type updateInfo = bootstrap.UpdateInfo

type bridgeClient struct {
	inner *runtimeenv.BridgeClient
}

func pythonEnv() []string                  { return runtimeenv.PythonEnv() }
func findBridgeScript() (string, []string) { return runtimeenv.FindBridgeScript() }
func firstJSONLine(s string) string        { return runtimeenv.FirstJSONLine(s) }
func tailLines(s string, n int) string     { return runtimeenv.TailLines(s, n) }

func newBridgeClient() (*bridgeClient, error) {
	c, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	return &bridgeClient{inner: c}, nil
}

func (b *bridgeClient) call(cmd string, id int, extra map[string]any, timeout time.Duration) (*bridgeResp, error) {
	return b.inner.Call(context.Background(), cmd, id, extra, timeout)
}

func checkUpdates() (*updateInfo, error)        { return bootstrap.NewService().CheckUpdates(context.Background()) }
func updateActions(u *updateInfo) []string      { return bootstrap.UpdateActions(u) }
func ensureLevelFile(level string) (bool, int, error) { return catalog.NewService().EnsureLevelFile(context.Background(), level) }

func fetchRoster() (*rosterData, error)       { return account.NewService().FetchRoster(context.Background()) }
func fetchPing() (*pingData, error)           { return account.NewService().Ping(context.Background()) }
func fetchAccounts() (*accountsData, error)   { return account.NewService().ListAccounts(context.Background()) }
func pollLogin() (*loginPollData, error)      { return account.NewService().LoginPollOnce(context.Background()) }
func activateAccount(uid string) error        { return account.NewService().Activate(context.Background(), uid) }
func logoutAccount() error                    { return account.NewService().Logout(context.Background()) }
func fillAccounts() (*fillResult, error)      { return account.NewService().FillAccounts(context.Background()) }
func fetchLoginStart() (*loginStartData, error) { return account.NewService().LoginStartOnce(context.Background()) }
