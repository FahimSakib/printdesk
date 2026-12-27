package printer

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pdfiumFallbackReleaseURL = "https://github.com/bblanchon/pdfium-binaries/releases/download/chromium/8230/pdfium-win-x64.tgz"
	pdfiumLatestAPI          = "https://api.github.com/repos/bblanchon/pdfium-binaries/releases/latest"
)

var (
	toolsDirMu sync.RWMutex
	toolsDir   string
)

// PDFEngineStatus reports which PDF print engine is currently active on this machine.
type PDFEngineStatus struct {
	Engine       string   `json:"engine"`        // "pdfium" | "powershell" | "preview"
	Label        string   `json:"label"`         // short human label
	Available    bool     `json:"available"`     // true when pdfium.dll is found
	Path         string   `json:"path"`          // active pdfium.dll path (when found)
	SearchPaths  []string `json:"search_paths"`  // checked locations
	TargetPath   string   `json:"target_path"`   // where 1-click download saves pdfium.dll
	Downloadable bool     `json:"downloadable"`  // true on Windows amd64
}

// ConfigureToolsDir sets the folder where optional runtime helpers (like pdfium.dll) are stored.
func ConfigureToolsDir(dir string) {
	toolsDirMu.Lock()
	toolsDir = dir
	toolsDirMu.Unlock()
}

func getToolsDir() string {
	toolsDirMu.RLock()
	d := toolsDir
	toolsDirMu.RUnlock()
	if d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "printdesk-data", "tools")
	}
	return filepath.Join("printdesk-data", "tools")
}

// PDFiumSearchPaths lists the paths checked for pdfium.dll in priority order.
func PDFiumSearchPaths() []string {
	var paths []string
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "pdfium.dll"))
	}
	paths = append(paths, filepath.Join(getToolsDir(), "pdfium.dll"))
	return paths
}

// FindPDFiumDLL returns the path to pdfium.dll if present on disk.
func FindPDFiumDLL() (string, bool) {
	for _, p := range PDFiumSearchPaths() {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Size() > 1024 {
			return p, true
		}
	}
	return "", false
}

// GetPDFEngineStatus reports the currently active PDF print engine.
func GetPDFEngineStatus() PDFEngineStatus {
	paths := PDFiumSearchPaths()
	target := filepath.Join(getToolsDir(), "pdfium.dll")
	if p, ok := FindPDFiumDLL(); ok {
		return PDFEngineStatus{
			Engine:       "pdfium",
			Label:        "PDFium (fast vector)",
			Available:    true,
			Path:         p,
			SearchPaths:  paths,
			TargetPath:   target,
			Downloadable: runtime.GOOS == "windows" && runtime.GOARCH == "amd64",
		}
	}
	if runtime.GOOS != "windows" {
		return PDFEngineStatus{
			Engine:       "preview",
			Label:        "Preview mode (Linux)",
			Available:    false,
			SearchPaths:  paths,
			TargetPath:   target,
			Downloadable: false,
		}
	}
	return PDFEngineStatus{
		Engine:       "powershell",
		Label:        "PowerShell fallback",
		Available:    false,
		SearchPaths:  paths,
		TargetPath:   target,
		Downloadable: runtime.GOARCH == "amd64",
	}
}

func resolvePDFiumDownloadURL(ctx context.Context) string {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pdfiumLatestAPI, nil)
	if err != nil {
		return pdfiumFallbackReleaseURL
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "PrintDesk")
	resp, err := client.Do(req)
	if err != nil {
		return pdfiumFallbackReleaseURL
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return pdfiumFallbackReleaseURL
	}
	var payload struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return pdfiumFallbackReleaseURL
	}
	for _, a := range payload.Assets {
		if a.Name == "pdfium-win-x64.tgz" && a.URL != "" {
			return a.URL
		}
	}
	return pdfiumFallbackReleaseURL
}

// DownloadPDFium fetches the official prebuilt win-x64 pdfium.dll into the tools directory.
func DownloadPDFium(ctx context.Context) (string, error) {
	url := resolvePDFiumDownloadURL(ctx)
	dir := getToolsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create tools dir: %w", err)
	}
	dest := filepath.Join(dir, "pdfium.dll")
	tmp := dest + ".tmp"

	client := &http.Client{Timeout: 3 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PrintDesk")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download pdfium archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read gzip archive: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	found := false
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read tar archive: %w", err)
		}
		name := strings.ReplaceAll(hdr.Name, "\\", "/")
		if name != "bin/pdfium.dll" && !strings.HasSuffix(name, "/bin/pdfium.dll") {
			continue
		}
		f, err := os.Create(tmp)
		if err != nil {
			return "", fmt.Errorf("create temp dll: %w", err)
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			_ = os.Remove(tmp)
			return "", fmt.Errorf("extract pdfium.dll: %w", err)
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(tmp)
			return "", err
		}
		found = true
		break
	}
	if !found {
		return "", errors.New("bin/pdfium.dll not found inside archive")
	}

	// Verify Windows PE header ("MZ") before moving into place.
	magic := make([]byte, 2)
	f, err := os.Open(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	_, rErr := io.ReadFull(f, magic)
	_ = f.Close()
	if rErr != nil || magic[0] != 'M' || magic[1] != 'Z' {
		_ = os.Remove(tmp)
		return "", errors.New("downloaded pdfium.dll is invalid (missing PE header)")
	}

	_ = os.Remove(dest)
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("save pdfium.dll: %w", err)
	}
	return dest, nil
}

// parsePDFPageRange resolves "" or "1-3, 5" into sorted 1-based page indices bounded by pageCount.
func parsePDFPageRange(expr string, pageCount int) []int {
	if pageCount <= 0 {
		return nil
	}
	clean := strings.TrimSpace(expr)
	if clean == "" {
		out := make([]int, pageCount)
		for i := 0; i < pageCount; i++ {
			out[i] = i + 1
		}
		return out
	}
	seen := make(map[int]struct{})
	for _, raw := range strings.Split(clean, ",") {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			a, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			b, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || a > b {
				continue
			}
			for p := a; p <= b; p++ {
				if p >= 1 && p <= pageCount {
					seen[p] = struct{}{}
				}
			}
		} else {
			p, err := strconv.Atoi(part)
			if err == nil && p >= 1 && p <= pageCount {
				seen[p] = struct{}{}
			}
		}
	}
	out := make([]int, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}
