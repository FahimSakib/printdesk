package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"printdesk/internal/jobs"
	"printdesk/internal/network"
	"printdesk/internal/platform"
	"printdesk/internal/printer"
	"printdesk/internal/server"
	"printdesk/internal/store"
)

func main() {
	var (
		dataDir    = flag.String("data-dir", "", "Directory for SQLite database and default uploads folder")
		publicPort = flag.Int("public-port", 0, "Override public upload web port (default from settings: 8080)")
		adminPort  = flag.Int("admin-port", 0, "Override local admin port (default from settings: 8081)")
		background = flag.Bool("background", false, "Start minimized without opening the Admin window (used on boot)")
		noOpen     = flag.Bool("no-open", false, "Do not auto-open a window on startup")
	)
	flag.Parse()

	baseDir := *dataDir
	if baseDir == "" {
		if exe, err := os.Executable(); err == nil {
			baseDir = filepath.Join(filepath.Dir(exe), "printdesk-data")
		} else {
			baseDir = "printdesk-data"
		}
	}

	dbPath := filepath.Join(baseDir, "printdesk.sqlite")
	defaultUploads := filepath.Join(baseDir, "uploads")
	printer.ConfigureToolsDir(filepath.Join(baseDir, "tools"))

	st, err := store.Open(dbPath, defaultUploads)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()

	settings, err := st.GetSettings()
	if err != nil {
		log.Fatalf("load settings: %v", err)
	}
	if *publicPort > 0 {
		settings.PublicPort = *publicPort
	}
	if *adminPort > 0 {
		settings.AdminPort = *adminPort
	}

	worker := jobs.NewWorker(st)
	worker.Start()
	defer worker.Stop()

	tunnel := network.NewTunnelManager()
	defer tunnel.Stop()

	tsnetMgr := network.NewTsnetManager(filepath.Join(baseDir, "tsnet"))
	defer tsnetMgr.Stop()

	shutdownCh := make(chan struct{})
	var shutdownOnce sync.Once
	triggerShutdown := func() {
		shutdownOnce.Do(func() { close(shutdownCh) })
	}

	app := &server.App{
		Store:     st,
		Worker:    worker,
		Tunnel:    tunnel,
		Tsnet:     tsnetMgr,
		OnRestart: triggerShutdown,
	}
	pubHandler := app.NewPublicHandler()
	app.PublicHandler = pubHandler

	if settings.NetworkMode == "tailscale" {
		go func() {
			host := settings.TailscaleHostname
			if host == "" {
				host = "printdesk"
			}
			if err := tsnetMgr.Start(host, "", pubHandler); err != nil {
				log.Printf("tsnet auto-start skipped: %v", err)
			}
		}()
	}

	pubAddr := fmt.Sprintf("0.0.0.0:%d", settings.PublicPort)
	admAddr := fmt.Sprintf("127.0.0.1:%d", settings.AdminPort)

	pubSrv := &http.Server{
		Addr:              pubAddr,
		Handler:           pubHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	admSrv := &http.Server{
		Addr:              admAddr,
		Handler:           app.NewAdminHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Public upload page listening on http://%s (LAN: http://%s:%d)", pubAddr, network.DetectLocalIP(), settings.PublicPort)
		if err := pubSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("public server error: %v", err)
		}
	}()
	go func() {
		log.Printf("Admin desk (localhost only) listening on http://%s", admAddr)
		if err := admSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("admin server error: %v", err)
		}
	}()

	adminURL := fmt.Sprintf("http://127.0.0.1:%d", settings.AdminPort)
	if !*background && !*noOpen {
		go func() {
			time.Sleep(350 * time.Millisecond)
			platform.OpenAdminWindow(adminURL)
		}()
	}

	var trayWG sync.WaitGroup
	trayWG.Add(1)
	go func() {
		defer trayWG.Done()
		platform.RunTray(platform.TrayConfig{
			Tooltip: "PrintDesk",
			OnOpenAdmin: func() {
				platform.OpenAdminWindow(adminURL)
			},
			IsPaused: func() bool {
				s, err := st.GetSettings()
				return err == nil && s.UploadsPaused
			},
			OnTogglePause: func() {
				s, err := st.GetSettings()
				if err != nil {
					return
				}
				next := !s.UploadsPaused
				if err := st.SetPaused(next); err == nil {
					if next {
						platform.Notify("PrintDesk", "Uploads paused")
					} else {
						platform.Notify("PrintDesk", "Uploads resumed")
					}
				}
			},
			GetPublicURL: func() string {
				s, err := st.GetSettings()
				if err != nil {
					return fmt.Sprintf("http://%s:%d", network.DetectLocalIP(), settings.PublicPort)
				}
				return tunnel.Status(s.PublicPort, s.NetworkMode, s.PublicURLOverride, tsnetMgr.Status()).EffectivePublicURL
			},
			OnExit: triggerShutdown,
		}, shutdownCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		triggerShutdown()
	case <-shutdownCh:
	}
	log.Println("Shutting down PrintDesk...")
	_ = pubSrv.Close()
	_ = admSrv.Close()
	trayWG.Wait()
}
