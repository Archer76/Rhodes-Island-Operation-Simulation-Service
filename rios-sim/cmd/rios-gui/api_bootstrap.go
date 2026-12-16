package main

import (
	"context"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rios-sim/app/bootstrap"
)

const EventBootstrapLog = "bootstrap:log"

// BootstrapAPI 是启动预检、初始化与更新检查的 Wails 薄绑定层。
type BootstrapAPI struct {
	ctx     context.Context
	svc     *bootstrap.Service
	mu      sync.Mutex
	running bool
}

func NewBootstrapAPI() *BootstrapAPI {
	return &BootstrapAPI{svc: bootstrap.NewService()}
}

func (a *BootstrapAPI) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *BootstrapAPI) Preflight() []bootstrap.CheckItem {
	return a.svc.Preflight(a.ctxOrBg())
}

func (a *BootstrapAPI) SetupPlan() []bootstrap.SetupStep {
	return a.svc.SetupPlan(a.ctxOrBg())
}

func (a *BootstrapAPI) CheckUpdates() (*bootstrap.UpdateInfo, error) {
	return a.svc.CheckUpdates(a.ctxOrBg())
}

func (a *BootstrapAPI) BrowseDatapackFile() (string, error) {
	if a.ctx == nil {
		return "", nil
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择离线数据包文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "数据包 (*.zip;*.tar.gz;*.tgz)", Pattern: "*.zip;*.tar.gz;*.tgz"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
}

func (a *BootstrapAPI) RunRebuildData() error {
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return nil
	}
	a.running = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()

	return a.svc.RunRebuildData(a.ctxOrBg(), "", func(ev bootstrap.LogEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, EventBootstrapLog, ev)
		}
	})
}

func (a *BootstrapAPI) InstallDatapack(packPath string) error {
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return nil
	}
	a.running = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()

	return a.svc.InstallDatapack(a.ctxOrBg(), "", packPath, func(ev bootstrap.LogEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, EventBootstrapLog, ev)
		}
	})
}

func (a *BootstrapAPI) FetchLatestDatapack() error {
	a.mu.Lock()
	if a.running {
		a.mu.Unlock()
		return nil
	}
	a.running = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.running = false
		a.mu.Unlock()
	}()

	return a.svc.FetchLatestDatapack(a.ctxOrBg(), "", func(ev bootstrap.LogEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, EventBootstrapLog, ev)
		}
	})
}

func (a *BootstrapAPI) ctxOrBg() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}
