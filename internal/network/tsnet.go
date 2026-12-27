package network

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"
)

// TsnetStatus describes the embedded Tailscale Funnel node state.
type TsnetStatus struct {
	Running   bool   `json:"running"`
	Connected bool   `json:"connected"`
	Hostname  string `json:"hostname"`
	URL       string `json:"url"`
	AuthURL   string `json:"auth_url"`
	Error     string `json:"error"`
}

// TsnetManager runs an optional embedded Tailscale Funnel node serving ONLY the public upload handler.
// State persists in stateDir so the permanent https://<hostname>.<tailnet>.ts.net URL stays identical across restarts.
type TsnetManager struct {
	stateDir string

	mu        sync.Mutex
	srv       *tsnet.Server
	httpSrv   *http.Server
	cancel    context.CancelFunc
	running   bool
	connected bool
	hostname  string
	url       string
	authURL   string
	lastErr   string
}

var reTailscaleAuthURL = regexp.MustCompile(`https://login\.tailscale\.com/\S+`)

// NewTsnetManager returns an idle TsnetManager storing node state under stateDir.
func NewTsnetManager(stateDir string) *TsnetManager {
	return &TsnetManager{stateDir: stateDir}
}

func sanitizeHostname(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "printdesk"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "printdesk"
	}
	if len(out) > 48 {
		out = strings.Trim(out[:48], "-")
	}
	return out
}

// Start launches the embedded tsnet node asynchronously and exposes handler on public Funnel :443.
// If authentication is needed, AuthURL is populated in Status() for one-click sign-in in Admin Desk.
func (m *TsnetManager) Start(hostname, authKey string, handler http.Handler) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	host := sanitizeHostname(hostname)
	if err := os.MkdirAll(m.stateDir, 0o700); err != nil {
		m.lastErr = "create tsnet state dir: " + err.Error()
		m.mu.Unlock()
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &tsnet.Server{
		Dir:      m.stateDir,
		Hostname: host,
		AuthKey:  strings.TrimSpace(authKey),
		UserLogf: func(format string, args ...any) {
			line := fmt.Sprintf(format, args...)
			if u := reTailscaleAuthURL.FindString(line); u != "" {
				m.mu.Lock()
				m.authURL = u
				m.mu.Unlock()
			}
		},
	}

	m.srv = s
	m.cancel = cancel
	m.running = true
	m.connected = false
	m.hostname = host
	m.url = ""
	m.authURL = ""
	m.lastErr = ""
	m.mu.Unlock()

	go func() {
		upStatus, err := s.Up(ctx)
		if err != nil {
			m.mu.Lock()
			if ctx.Err() == nil {
				m.lastErr = "Tailscale connect failed: " + err.Error()
			}
			m.running = false
			m.connected = false
			m.srv = nil
			m.mu.Unlock()
			_ = s.Close()
			return
		}

		dns := ""
		if upStatus != nil && upStatus.Self != nil {
			dns = strings.TrimSuffix(upStatus.Self.DNSName, ".")
		}

		ln, err := s.ListenFunnel("tcp", ":443")
		if err != nil {
			m.mu.Lock()
			if ctx.Err() == nil {
				m.lastErr = "Funnel failed (enable MagicDNS, HTTPS & Funnel in Tailscale admin console): " + err.Error()
			}
			m.running = false
			m.connected = false
			m.srv = nil
			m.mu.Unlock()
			_ = s.Close()
			return
		}

		httpSrv := &http.Server{
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
		}

		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			_ = ln.Close()
			_ = s.Close()
			return
		}
		m.httpSrv = httpSrv
		m.connected = true
		m.authURL = ""
		if dns != "" {
			m.url = "https://" + dns
		}
		m.mu.Unlock()

		serveErr := httpSrv.Serve(ln)
		m.mu.Lock()
		if ctx.Err() == nil && serveErr != nil && serveErr != http.ErrServerClosed {
			m.lastErr = "Funnel server error: " + serveErr.Error()
		}
		m.running = false
		m.connected = false
		m.httpSrv = nil
		m.srv = nil
		m.mu.Unlock()
		_ = s.Close()
	}()

	return nil
}

// Stop shuts down the embedded tsnet Funnel listener cleanly (preserving state on disk).
func (m *TsnetManager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	httpSrv := m.httpSrv
	s := m.srv
	m.cancel = nil
	m.httpSrv = nil
	m.srv = nil
	m.running = false
	m.connected = false
	m.url = ""
	m.authURL = ""
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if httpSrv != nil {
		_ = httpSrv.Close()
	}
	if s != nil {
		_ = s.Close()
	}
}

// Status returns a snapshot of the embedded Tailscale Funnel state.
func (m *TsnetManager) Status() TsnetStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return TsnetStatus{
		Running:   m.running,
		Connected: m.connected,
		Hostname:  m.hostname,
		URL:       m.url,
		AuthURL:   m.authURL,
		Error:     m.lastErr,
	}
}
