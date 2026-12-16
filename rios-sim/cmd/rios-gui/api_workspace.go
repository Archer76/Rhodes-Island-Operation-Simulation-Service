package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rios-sim/app/workspace"
)

// WorkspaceAPI 是本地工作区配置的 Wails 薄绑定层，全部委托给 app/workspace。
type WorkspaceAPI struct {
	ctx   context.Context
	store *workspace.ConfigStore
}

func NewWorkspaceAPI() *WorkspaceAPI {
	return &WorkspaceAPI{store: workspace.DefaultConfigStore()}
}

func (a *WorkspaceAPI) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *WorkspaceAPI) GetConfigPath() string {
	return a.store.Path()
}

func (a *WorkspaceAPI) GetGuidesDir() string {
	return a.store.GuidesDir()
}

func (a *WorkspaceAPI) SetGuidesDir(rawPath string) (string, error) {
	return a.store.SetGuidesDir(rawPath)
}

func (a *WorkspaceAPI) BrowseGuidesDir() (string, error) {
	if a.ctx == nil {
		return "", nil
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择 MAA 作业输出目录",
		DefaultDirectory: a.store.GuidesDir(),
	})
	if err != nil || dir == "" {
		return "", err
	}
	return a.store.SetGuidesDir(dir)
}
