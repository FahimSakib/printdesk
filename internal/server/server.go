package server

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"printdesk/internal/jobs"
	"printdesk/internal/network"
	"printdesk/internal/printer"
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

	printerCacheMu     sync.Mutex
	printerCache       []printer.Info
	printerCacheExpiry time.Time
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
			w.Header().Set("Cache-Control", "public, max-age=3600")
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

	return securityHeaders(gzipMiddleware(mux))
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
			w.Header().Set("Cache-Control", "public, max-age=3600")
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
	mux.HandleFunc("POST /api/admin/pdfium/download", a.handleAdminDownloadPDFium)

	mux.HandleFunc("GET /api/admin/options", a.handleAdminListOptions)
	mux.HandleFunc("POST /api/admin/options", a.handleAdminCreateOption)
	mux.HandleFunc("PUT /api/admin/options/{id}", a.handleAdminUpdateOption)
	mux.HandleFunc("DELETE /api/admin/options/{id}", a.handleAdminDeleteOption)

	mux.HandleFunc("GET /api/admin/settings", a.handleAdminGetSettings)
	mux.HandleFunc("PUT /api/admin/settings", a.handleAdminSaveSettings)
	mux.HandleFunc("POST /api/admin/pick-folder", a.handleAdminPickFolder)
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

	return securityHeaders(gzipMiddleware(mux))
}

var (
	bundleOnce   sync.Once
	inlinedCSS   string
	assetVersion string
)

func loadAssetBundle() {
	bundleOnce.Do(func() {
		var b strings.Builder
		h := sha256.New()
		for _, p := range []string{"css/tokens.css", "css/base.css", "css/app.css"} {
			raw, err := web.Assets.ReadFile(p)
			if err != nil {
				continue
			}
			_, _ = h.Write(raw)
			txt := string(raw)
			if p == "css/app.css" {
				txt = strings.ReplaceAll(txt, `@import url("./tokens.css");`, "")
				txt = strings.ReplaceAll(txt, `@import url("./base.css");`, "")
			}
			b.WriteString(txt)
			b.WriteByte('\n')
		}
		for _, p := range []string{"js/i18n.js", "js/upload.js", "js/admin.js"} {
			if raw, err := web.Assets.ReadFile(p); err == nil {
				_, _ = h.Write(raw)
			}
		}
		inlinedCSS = b.String()
		assetVersion = hex.EncodeToString(h.Sum(nil))[:8]
	})
}

func serveEmbeddedHTML(w http.ResponseWriter, name string) {
	loadAssetBundle()
	b, err := web.Assets.ReadFile(name)
	if err != nil {
		http.Error(w, "missing asset", http.StatusInternalServerError)
		return
	}
	html := string(b)
	// Inline merged CSS to avoid 3 sequential round-trips over mobile/Funnel links.
	html = strings.Replace(html, `<link rel="stylesheet" href="/css/app.css">`, "<style>\n"+inlinedCSS+"\n</style>", 1)
	// Version JS URLs so browsers can safely cache them while always refreshing on app updates.
	html = strings.ReplaceAll(html, `src="/js/i18n.js"`, `src="/js/i18n.js?v=`+assetVersion+`"`)
	html = strings.ReplaceAll(html, `src="/js/upload.js"`, `src="/js/upload.js?v=`+assetVersion+`"`)
	html = strings.ReplaceAll(html, `src="/js/admin.js"`, `src="/js/admin.js?v=`+assetVersion+`"`)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(w, html)
}

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	skip        bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	if code == http.StatusNoContent || code == http.StatusNotModified || code < 200 {
		g.skip = true
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.Header().Del("Content-Length")
	g.Header().Add("Vary", "Accept-Encoding")
	g.Header().Set("Content-Encoding", "gzip")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.skip {
		return g.ResponseWriter.Write(b)
	}
	return g.gz.Write(b)
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never buffer SSE streams or binary/QR/upload endpoints.
		if r.Method != http.MethodGet ||
			r.URL.Path == "/api/admin/events" ||
			r.URL.Path == "/api/admin/qr.png" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w, gz: gz}
		next.ServeHTTP(gw, r)
		if gw.wroteHeader && !gw.skip {
			_ = gz.Close()
		}
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
