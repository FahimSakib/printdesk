package server

import (
	"io/fs"
	"net/http"
	"strings"

	"printdesk/internal/jobs"
	"printdesk/internal/network"
	"printdesk/internal/store"
	"printdesk/web"
)

// App bundles shared server dependencies.
type App struct {
	Store         *store.Store
	Worker        *jobs.Worker
	Tunnel        *network.TunnelManager
	Tsnet         *network.TsnetManager
	PublicHandler http.Handler
	OnRestart     func()
}

// NewPublicHandler serves ONLY customer-facing upload/quote/status endpoints.
// It is intentionally isolated from Admin endpoints so port forwarding or tunnels never expose management controls.
func (a *App) NewPublicHandler() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(web.Assets, ".")
	fileServer := http.FileServer(http.FS(staticFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/upload" {
			serveEmbeddedHTML(w, "upload.html")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/css/") || strings.HasPrefix(r.URL.Path, "/js/") {
			w.Header().Set("Cache-Control", "no-cache")
			fileServer.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("GET /api/public/config", a.handlePublicConfig)
	mux.HandleFunc("POST /api/public/upload", a.handlePublicUpload)
	mux.HandleFunc("POST /api/public/quote", a.handlePublicQuote)
	mux.HandleFunc("GET /api/public/jobs/{token}", a.handlePublicJobStatus)
	mux.HandleFunc("POST /api/public/jobs/batch", a.handlePublicJobsBatch)

	return securityHeaders(mux)
}

// NewAdminHandler serves the full PrintDesk Admin Desk strictly on localhost loopback.
func (a *App) NewAdminHandler() http.Handler {
	mux := http.NewServeMux()
	staticFS, _ := fs.Sub(web.Assets, ".")
	fileServer := http.FileServer(http.FS(staticFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/admin" {
			serveEmbeddedHTML(w, "admin.html")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/css/") || strings.HasPrefix(r.URL.Path, "/js/") {
			w.Header().Set("Cache-Control", "no-cache")
			fileServer.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("GET /api/admin/events", a.handleAdminEvents)
	mux.HandleFunc("GET /api/admin/overview", a.handleAdminOverview)
	mux.HandleFunc("GET /api/admin/jobs", a.handleAdminListJobs)
	mux.HandleFunc("POST /api/admin/jobs/{id}/print", a.handleAdminPrintJob)
	mux.HandleFunc("POST /api/admin/jobs/{id}/mark-printed", a.handleAdminMarkPrinted)
	mux.HandleFunc("POST /api/admin/jobs/{id}/cancel", a.handleAdminCancelJob)
	mux.HandleFunc("POST /api/admin/jobs/{id}/paid", a.handleAdminPaidJob)
	mux.HandleFunc("POST /api/admin/jobs/{id}/review", a.handleAdminReviewJob)
	mux.HandleFunc("POST /api/admin/jobs/{id}/open", a.handleAdminOpenJob)
	mux.HandleFunc("DELETE /api/admin/jobs/{id}", a.handleAdminDeleteJob)

	mux.HandleFunc("GET /api/admin/printers", a.handleAdminListPrinters)
	mux.HandleFunc("PUT /api/admin/printers", a.handleAdminSavePrinter)

	mux.HandleFunc("GET /api/admin/options", a.handleAdminListOptions)
	mux.HandleFunc("POST /api/admin/options", a.handleAdminCreateOption)
	mux.HandleFunc("PUT /api/admin/options/{id}", a.handleAdminUpdateOption)
	mux.HandleFunc("DELETE /api/admin/options/{id}", a.handleAdminDeleteOption)

	mux.HandleFunc("GET /api/admin/settings", a.handleAdminGetSettings)
	mux.HandleFunc("PUT /api/admin/settings", a.handleAdminSaveSettings)
	mux.HandleFunc("POST /api/admin/pause", a.handleAdminPause)
	mux.HandleFunc("POST /api/admin/prune", a.handleAdminPrune)

	mux.HandleFunc("GET /api/admin/network", a.handleAdminNetwork)
	mux.HandleFunc("POST /api/admin/tunnel/start", a.handleAdminTunnelStart)
	mux.HandleFunc("POST /api/admin/tunnel/stop", a.handleAdminTunnelStop)
	mux.HandleFunc("POST /api/admin/tailscale/start", a.handleAdminTailscaleStart)
	mux.HandleFunc("POST /api/admin/tailscale/stop", a.handleAdminTailscaleStop)
	mux.HandleFunc("GET /api/admin/qr.png", a.handleAdminQR)
	mux.HandleFunc("GET /api/admin/stats", a.handleAdminStats)
	mux.HandleFunc("GET /api/admin/update/check", a.handleAdminUpdateCheck)
	mux.HandleFunc("POST /api/admin/update/apply", a.handleAdminUpdateApply)

	return securityHeaders(mux)
}

func serveEmbeddedHTML(w http.ResponseWriter, name string) {
	b, err := web.Assets.ReadFile(name)
	if err != nil {
		http.Error(w, "missing asset", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
