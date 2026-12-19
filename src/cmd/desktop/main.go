//go:build !server

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	assets "kikoeru_download_tool"
	"kikoeru_download_tool/internal/config"
	"kikoeru_download_tool/internal/kikoeru"
	"kikoeru_download_tool/internal/logger"
	"kikoeru_download_tool/internal/service"
	"kikoeru_download_tool/internal/version"
)

// DesktopBridge exposes AppService methods cleanly to the Wails JS runtime.
type DesktopBridge struct {
	ctx      context.Context
	svc      *service.AppService
	subID    int
	stopDone chan struct{}
}

func NewDesktopBridge(svc *service.AppService) *DesktopBridge {
	return &DesktopBridge{svc: svc}
}

func (b *DesktopBridge) startup(ctx context.Context) {
	b.ctx = ctx
	b.svc.NativeDirPicker = func() (string, error) {
		selected, err := runtime.OpenDirectoryDialog(b.ctx, runtime.OpenDialogOptions{
			Title: "Select Download Directory",
		})
		if err != nil {
			return "", err
		}
		return selected, nil
	}

	subID, ch := b.svc.Subscribe()
	b.subID = subID
	b.stopDone = make(chan struct{})
	go func() {
		defer close(b.stopDone)
		for payload := range ch {
			runtime.EventsEmit(b.ctx, "app:event", payload)
		}
	}()
}

func (b *DesktopBridge) shutdown(_ context.Context) {
	b.svc.Unsubscribe(b.subID)
	if b.stopDone != nil {
		<-b.stopDone
	}
	b.svc.Close()
}

// Bound RPC methods (invoked via window.go.main.DesktopBridge.<Method>)

func (b *DesktopBridge) GetSystemInfo() service.SystemInfo {
	return b.svc.GetSystemInfo()
}

func (b *DesktopBridge) GetConfig() config.AppConfig {
	return b.svc.GetConfig()
}

func (b *DesktopBridge) UpdateConfig(next config.AppConfig) (config.AppConfig, error) {
	return b.svc.UpdateConfig(next)
}

func (b *DesktopBridge) TestConnection(asmr config.AsmrConfig) service.ActionResult {
	return b.svc.TestConnection(asmr)
}

func (b *DesktopBridge) TestProxy(proxy config.ProxyConfig) service.ProxyTestResult {
	return b.svc.TestProxy(proxy)
}

func (b *DesktopBridge) GetStatus() service.StatusResponse {
	return b.svc.GetStatus()
}

func (b *DesktopBridge) ClearLogs() service.ActionResult {
	return b.svc.ClearLogs()
}

func (b *DesktopBridge) GetTaskHistory() service.TaskHistoryResponse {
	return b.svc.GetTaskHistory()
}

func (b *DesktopBridge) DeleteTaskHistory(id string) service.ActionResult {
	return b.svc.DeleteTaskHistory(id)
}

func (b *DesktopBridge) ClearTaskHistory() service.ActionResult {
	return b.svc.ClearTaskHistory()
}

func (b *DesktopBridge) StartBatch(names []string) service.ActionResult {
	return b.svc.StartBatch(names)
}

func (b *DesktopBridge) StartCustom(req service.CustomDownloadRequest) service.ActionResult {
	return b.svc.StartCustom(req)
}

func (b *DesktopBridge) StopDownload() service.ActionResult {
	return b.svc.StopDownload()
}

func (b *DesktopBridge) ScanLocalNow() (service.LocalScanSummary, error) {
	return b.svc.ScanLocalNow()
}

func (b *DesktopBridge) CleanIncompleteNow() (kikoeru.CleanIncompleteResult, error) {
	return b.svc.CleanIncompleteNow()
}

func (b *DesktopBridge) GetSchedulerStatus() kikoeru.SchedulerStatus {
	return b.svc.GetSchedulerStatus()
}

func (b *DesktopBridge) ValidateCron(cfg config.SchedulerConfig) service.CronValidationResult {
	return b.svc.ValidateCron(cfg)
}

func (b *DesktopBridge) TriggerScheduledNow() service.ActionResult {
	return b.svc.TriggerScheduledNow()
}

func (b *DesktopBridge) ChooseDirectory() (string, error) {
	return b.svc.ChooseDirectory()
}

func (b *DesktopBridge) ListDirectory(path string) (service.DirectoryListResponse, error) {
	return b.svc.ListDirectory(path)
}

func main() {
	dataDir, err := config.GetPortableDataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve portable data dir: %v\n", err)
		os.Exit(1)
	}

	cfgMgr, err := config.NewManager(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	cfg := cfgMgr.GetConfig()
	appLogger, err := logger.New(config.GetLogsDir(dataDir), cfg.LogLevel, cfg.LogRetentionDays)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer appLogger.Close()

	appLogger.Slog().Info("starting desktop app",
		"app", version.AppName,
		"version", version.Version,
		"data_dir", dataDir,
	)

	svc := service.NewAppService("desktop", dataDir, cfgMgr, appLogger)
	bridge := NewDesktopBridge(svc)

	webviewDataDir := config.GetWebView2Dir(dataDir)
	_ = os.MkdirAll(webviewDataDir, 0o755)

	err = wails.Run(&options.App{
		Title:            fmt.Sprintf("%s v%s", version.DisplayName, version.Version),
		Width:            1400,
		Height:           880,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 17, G: 25, B: 54, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets.FrontendDist,
		},
		OnStartup:  bridge.startup,
		OnShutdown: bridge.shutdown,
		Bind: []any{
			bridge,
		},
		Windows: &windows.Options{
			WebviewUserDataPath: webviewDataDir,
			Theme:               windows.SystemDefault,
		},
	})
	if err != nil {
		appLogger.Slog().Error("wails runtime exited with error", "err", err)
		os.Exit(1)
	}
}
