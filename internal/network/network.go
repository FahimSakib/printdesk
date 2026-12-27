package network

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/skip2/go-qrcode"
)

// Status describes current public link endpoints and optional tunnel state.
type Status struct {
	LocalIP            string      `json:"local_ip"`
	LANURL             string      `json:"lan_url"`
	TunnelRunning      bool        `json:"tunnel_running"`
	TunnelURL          string      `json:"tunnel_url"`
	TunnelAvailable    bool        `json:"tunnel_available"`
	TunnelError        string      `json:"tunnel_error"`
	Tailscale          TsnetStatus `json:"tailscale"`
	EffectivePublicURL string      `json:"effective_public_url"`
	NetworkMode        string      `json:"network_mode"`
}

// TunnelManager manages an optional zero-config cloudflared Quick Tunnel process.
type TunnelManager struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	url     string
	running bool
	lastErr string
}

var reTunnelURL = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

// NewTunnelManager returns an idle TunnelManager.
func NewTunnelManager() *TunnelManager {
	return &TunnelManager{}
}

// CloudflaredInstalled reports whether cloudflared is present in PATH.
func CloudflaredInstalled() bool {
	_, err := exec.LookPath("cloudflared")
	return err == nil
}

// DetectLocalIP finds the primary LAN IPv4 address for walk-in Wi-Fi QR codes.
func DetectLocalIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err == nil {
		defer conn.Close()
		if addr, ok := conn.LocalAddr().(*net.UDPAddr); ok && addr.IP != nil {
			return addr.IP.String()
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil {
					return ip4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}

// Start launches a cloudflared Quick Tunnel pointing at the local public upload server port.
func (tm *TunnelManager) Start(publicPort int) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.running {
		return nil
	}
	if !CloudflaredInstalled() {
		tm.lastErr = "cloudflared is not installed on this PC. Install it or use LAN / Port Forwarding mode."
		return errors.New(tm.lastErr)
	}

	target := fmt.Sprintf("http://127.0.0.1:%d", publicPort)
	cmd := exec.Command("cloudflared", "tunnel", "--url", target, "--no-autoupdate")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		tm.lastErr = err.Error()
		return err
	}
	if err := cmd.Start(); err != nil {
		tm.lastErr = err.Error()
		return err
	}

	tm.cmd = cmd
	tm.running = true
	tm.url = ""
	tm.lastErr = ""

	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			if m := reTunnelURL.FindString(line); m != "" {
				tm.mu.Lock()
				tm.url = m
				tm.mu.Unlock()
			}
		}
		err := cmd.Wait()
		tm.mu.Lock()
		tm.running = false
		tm.cmd = nil
		if err != nil && tm.url == "" {
			tm.lastErr = "tunnel exited: " + err.Error()
		}
		tm.mu.Unlock()
	}()

	return nil
}

// Stop terminates an active tunnel subprocess if running.
func (tm *TunnelManager) Stop() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.cmd != nil && tm.cmd.Process != nil {
		_ = tm.cmd.Process.Kill()
	}
	tm.running = false
	tm.url = ""
	tm.cmd = nil
}

// Status computes the active LAN, tunnel, Tailscale Funnel, and effective public URLs.
func (tm *TunnelManager) Status(publicPort int, networkMode string, overrideURL string, ts ...TsnetStatus) Status {
	tm.mu.Lock()
	tRun, tURL, tErr := tm.running, tm.url, tm.lastErr
	tm.mu.Unlock()

	var tsSt TsnetStatus
	if len(ts) > 0 {
		tsSt = ts[0]
	}

	ip := DetectLocalIP()
	lan := fmt.Sprintf("http://%s:%d", ip, publicPort)

	effective := lan
	switch networkMode {
	case "tunnel":
		if tURL != "" {
			effective = tURL
		} else if strings.TrimSpace(overrideURL) != "" {
			effective = strings.TrimRight(strings.TrimSpace(overrideURL), "/")
		}
	case "tailscale":
		if tsSt.URL != "" {
			effective = tsSt.URL
		} else if strings.TrimSpace(overrideURL) != "" {
			effective = strings.TrimRight(strings.TrimSpace(overrideURL), "/")
		}
	case "port_forward":
		if strings.TrimSpace(overrideURL) != "" {
			effective = strings.TrimRight(strings.TrimSpace(overrideURL), "/")
		}
	}

	return Status{
		LocalIP:            ip,
		LANURL:             lan,
		TunnelRunning:      tRun,
		TunnelURL:          tURL,
		TunnelAvailable:    CloudflaredInstalled(),
		TunnelError:        tErr,
		Tailscale:          tsSt,
		EffectivePublicURL: effective,
		NetworkMode:        networkMode,
	}
}

// GenerateQRPNG encodes a URL into a crisp square PNG QR code with zero external CDN dependencies.
func GenerateQRPNG(content string, size int) ([]byte, error) {
	if size < 128 || size > 1024 {
		size = 320
	}
	return qrcode.Encode(content, qrcode.Medium, size)
}
