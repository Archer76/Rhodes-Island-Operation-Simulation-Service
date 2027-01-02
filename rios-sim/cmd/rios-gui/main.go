// Command rios-gui 启动 R.I.O.S. 桌面界面，通过 Wails 绑定调用 app 层服务。
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rios-sim/app/runtimeenv"
)

//go:embed all:frontend/dist
var assets embed.FS

func webviewDataPath() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		dir := filepath.Join(base, "RIOS", "WebView2")
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	return ""
}

func setupFileLogger() (*os.File, string) {
	logPath := filepath.Join(os.TempDir(), "rios-gui.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, logPath
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return f, logPath
}

func main() {
	logFile, logPath := setupFileLogger()
	if logFile != nil {
		defer logFile.Close()
	}
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	log.Printf("=== rios-gui start (%s) exe=%q cwd=%q ===", time.Now().Format(time.RFC3339), exe, cwd)
	if err := runtimeenv.ResolveDataDir(); err != nil {
		log.Printf("[rios-gui] ResolveDataDir warning: %v", err)
	}

	workspaceAPI := NewWorkspaceAPI()
	bootstrapAPI := NewBootstrapAPI()
	catalogAPI := NewCatalogAPI()
	accountAPI := NewAccountAPI()
	solverAPI := NewSolverAPI()

	logLevel := logger.INFO
	if os.Getenv("RIOS_GUI_DEBUG") != "" {
		logLevel = logger.DEBUG
	}

	err := wails.Run(&options.App{
		Title:     "R.I.O.S. — 罗德岛战术推演终端",
		Width:     1320,
		Height:    840,
		MinWidth:  1024,
		MinHeight: 680,
		LogLevel:  logLevel,
		Logger:    logger.NewFileLogger(logPath),
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 255},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			WebviewUserDataPath:  webviewDataPath(),
		},
		OnStartup: func(ctx context.Context) {
			log.Println("[rios-gui] OnStartup")
			workspaceAPI.startup(ctx)
			bootstrapAPI.startup(ctx)
			catalogAPI.startup(ctx)
			accountAPI.startup(ctx)
			solverAPI.startup(ctx)
		},
		OnDomReady: func(ctx context.Context) {
			log.Println("[rios-gui] OnDomReady")
			runtime.WindowUnminimise(ctx)
			runtime.WindowShow(ctx)
			runtime.WindowSetAlwaysOnTop(ctx, true)
			runtime.WindowSetAlwaysOnTop(ctx, false)
		},
		OnShutdown: func(ctx context.Context) {
			log.Println("[rios-gui] OnShutdown")
			_ = accountAPI.CancelQRLogin()
			solverAPI.CancelSolve()
		},
		Bind: []any{
			workspaceAPI,
			bootstrapAPI,
			catalogAPI,
			accountAPI,
			solverAPI,
		},
	})
	if err != nil {
		log.Printf("[rios-gui] wails.Run error: %v", err)
		_ = os.WriteFile(filepath.Join(os.TempDir(), "rios-gui-startup.log"), []byte(fmt.Sprintf("rios-gui startup failed: %v\n", err)), 0o644)
		os.Exit(1)
	}
	log.Println("[rios-gui] exited normally")
}
