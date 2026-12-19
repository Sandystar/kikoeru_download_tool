//go:build server

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	assets "kikoeru_download_tool"
	"kikoeru_download_tool/internal/config"
	"kikoeru_download_tool/internal/logger"
	"kikoeru_download_tool/internal/service"
	"kikoeru_download_tool/internal/version"
)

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

	svc := service.NewAppService("server", dataDir, cfgMgr, appLogger)
	defer svc.Close()

	mux := http.NewServeMux()
	registerAPI(mux, svc)
	registerFrontend(mux)

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
	}

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		appLogger.Slog().Info("starting web server",
			"app", version.AppName,
			"version", version.Version,
			"addr", addr,
			"data_dir", dataDir,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			appLogger.Slog().Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	<-stopCh
	appLogger.Slog().Info("shutting down web server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func registerAPI(mux *http.ServeMux, svc *service.AppService) {
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": version.Version})
	})

	// Server-Sent Events stream for real-time download progress and logs
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")

		subID, ch := svc.Subscribe()
		defer svc.Unsubscribe(subID)

		// Send initial heartbeat comment so proxies open the stream immediately
		_, _ = fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-heartbeat.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			case payload, open := <-ch:
				if !open {
					return
				}
				data, err := json.Marshal(payload)
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	})

	// Unified JSON RPC endpoints matching Wails DesktopBridge method names
	mux.HandleFunc("/api/GetSystemInfo", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetSystemInfo())
	})
	mux.HandleFunc("/api/GetConfig", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetConfig())
	})
	mux.HandleFunc("/api/UpdateConfig", func(w http.ResponseWriter, r *http.Request) {
		var next config.AppConfig
		if err := decodeJSON(r, &next); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		saved, err := svc.UpdateConfig(next)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, saved)
	})
	mux.HandleFunc("/api/TestConnection", func(w http.ResponseWriter, r *http.Request) {
		var asmr config.AsmrConfig
		if err := decodeJSON(r, &asmr); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.TestConnection(asmr))
	})
	mux.HandleFunc("/api/TestProxy", func(w http.ResponseWriter, r *http.Request) {
		var proxy config.ProxyConfig
		if err := decodeJSON(r, &proxy); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.TestProxy(proxy))
	})
	mux.HandleFunc("/api/GetStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetStatus())
	})
	mux.HandleFunc("/api/ClearLogs", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.ClearLogs())
	})
	mux.HandleFunc("/api/GetTaskHistory", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetTaskHistory())
	})
	mux.HandleFunc("/api/DeleteTaskHistory", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.DeleteTaskHistory(body.ID))
	})
	mux.HandleFunc("/api/ClearTaskHistory", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.ClearTaskHistory())
	})
	mux.HandleFunc("/api/StartBatch", func(w http.ResponseWriter, r *http.Request) {
		var names []string
		if err := decodeJSON(r, &names); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.StartBatch(names))
	})
	mux.HandleFunc("/api/StartCustom", func(w http.ResponseWriter, r *http.Request) {
		var req service.CustomDownloadRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.StartCustom(req))
	})
	mux.HandleFunc("/api/StopDownload", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.StopDownload())
	})
	mux.HandleFunc("/api/ScanLocalNow", func(w http.ResponseWriter, _ *http.Request) {
		summary, err := svc.ScanLocalNow()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	})
	mux.HandleFunc("/api/CleanIncompleteNow", func(w http.ResponseWriter, _ *http.Request) {
		res, err := svc.CleanIncompleteNow()
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("/api/GetSchedulerStatus", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.GetSchedulerStatus())
	})
	mux.HandleFunc("/api/ValidateCron", func(w http.ResponseWriter, r *http.Request) {
		var sched config.SchedulerConfig
		if err := decodeJSON(r, &sched); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.ValidateCron(sched))
	})
	mux.HandleFunc("/api/TriggerScheduledNow", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, svc.TriggerScheduledNow())
	})
	mux.HandleFunc("/api/ListDirectory", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		_ = decodeJSON(r, &body)
		res, err := svc.ListDirectory(body.Path)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
}

func registerFrontend(mux *http.ServeMux) {
	distFS, err := fs.Sub(assets.FrontendDist, "frontend/dist")
	if err != nil {
		panic(fmt.Errorf("embed frontend/dist failed: %w", err))
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		cleanPath := strings.TrimPrefix(r.URL.Path, "/")
		if cleanPath != "" {
			if f, err := distFS.Open(cleanPath); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback to index.html
		indexBytes, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			http.Error(w, "frontend assets not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexBytes)
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
