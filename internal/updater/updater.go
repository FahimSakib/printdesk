package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// CurrentVersion is injected at build time via -ldflags "-X printdesk/internal/updater.CurrentVersion=v0.0.1".
var CurrentVersion = "0.0.0-dev"

const defaultRepo = "FahimSakib/printdesk"

// ReleaseAsset describes a downloadable file attached to a GitHub Release.
type ReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Release describes a subset of GitHub Release API fields.
type Release struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	HTMLURL     string         `json:"html_url"`
	Prerelease  bool           `json:"prerelease"`
	Draft       bool           `json:"draft"`
	PublishedAt string         `json:"published_at"`
	Assets      []ReleaseAsset `json:"assets"`
}

// CheckResult summarizes an update check against GitHub Releases.
type CheckResult struct {
	CurrentVersion  string `json:"current_version"`
	UpdateAvailable bool   `json:"update_available"`
	LatestVersion   string `json:"latest_version"`
	Name            string `json:"name"`
	ReleaseURL      string `json:"release_url"`
	IsPrerelease    bool   `json:"is_prerelease"`
	PublishedAt     string `json:"published_at"`
	Notes           string `json:"notes"`
	AssetName       string `json:"asset_name"`
	AssetSize       int64  `json:"asset_size"`
	HasChecksum     bool   `json:"has_checksum"`
	assetURL        string
	checksumURL     string
}

// ExpectedAssetName returns the release filename for the running OS/architecture.
func ExpectedAssetName() string {
	if runtime.GOOS == "windows" {
		return "printdesk.exe"
	}
	if runtime.GOOS == "linux" {
		return "printdesk-linux"
	}
	return "printdesk-" + runtime.GOOS + "-" + runtime.GOARCH
}

// parseVersion splits a version like "v0.0.2-beta.1" into numeric core + prerelease label.
func parseVersion(v string) (major, minor, patch int, pre string, ok bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V"))
	if s == "" {
		return 0, 0, 0, "", false
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, "", false
	}
	var err error
	major, err = strconv.Atoi(parts[0])
	if err != nil || major < 0 {
		return 0, 0, 0, "", false
	}
	minor, err = strconv.Atoi(parts[1])
	if err != nil || minor < 0 {
		return 0, 0, 0, "", false
	}
	if len(parts) == 3 {
		patch, err = strconv.Atoi(parts[2])
		if err != nil || patch < 0 {
			return 0, 0, 0, "", false
		}
	}
	return major, minor, patch, pre, true
}

// IsNewer reports whether candidate is strictly newer than current.
func IsNewer(candidate, current string) bool {
	cMaj, cMin, cPat, cPre, cOk := parseVersion(candidate)
	if !cOk {
		return false
	}
	rMaj, rMin, rPat, rPre, rOk := parseVersion(current)
	if !rOk {
		return true
	}
	if cMaj != rMaj {
		return cMaj > rMaj
	}
	if cMin != rMin {
		return cMin > rMin
	}
	if cPat != rPat {
		return cPat > rPat
	}
	if cPre == rPre {
		return false
	}
	if rPre == "" {
		return false
	}
	if cPre == "" {
		return true
	}
	return cPre > rPre
}

// Check queries GitHub Releases for the newest applicable release.
func Check(ctx context.Context, includePrerelease bool) (CheckResult, error) {
	return checkFromAPI(ctx, fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=15", defaultRepo), CurrentVersion, includePrerelease, ExpectedAssetName())
}

func checkFromAPI(ctx context.Context, apiURL, current string, includePrerelease bool, targetAsset string) (CheckResult, error) {
	res := CheckResult{CurrentVersion: current}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return res, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "PrintDesk-Updater/"+current)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return res, fmt.Errorf("could not reach GitHub Releases: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return res, nil
	}
	if resp.StatusCode >= 300 {
		return res, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var releases []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&releases); err != nil {
		return res, fmt.Errorf("invalid GitHub release response: %w", err)
	}

	var best *Release
	for i := range releases {
		r := &releases[i]
		if r.Draft {
			continue
		}
		if r.Prerelease && !includePrerelease {
			continue
		}
		if best == nil || IsNewer(r.TagName, best.TagName) {
			best = r
		}
	}
	if best == nil {
		return res, nil
	}

	var binAsset *ReleaseAsset
	var checksumURL string
	for i := range best.Assets {
		a := &best.Assets[i]
		if a.Name == targetAsset {
			binAsset = a
		}
		if strings.EqualFold(a.Name, "checksums.txt") {
			checksumURL = a.BrowserDownloadURL
		}
	}

	res.LatestVersion = best.TagName
	res.Name = best.Name
	res.ReleaseURL = best.HTMLURL
	res.IsPrerelease = best.Prerelease
	res.PublishedAt = best.PublishedAt
	res.Notes = strings.TrimSpace(best.Body)
	if len(res.Notes) > 800 {
		res.Notes = res.Notes[:800] + "…"
	}
	if binAsset != nil {
		res.AssetName = binAsset.Name
		res.AssetSize = binAsset.Size
		res.assetURL = binAsset.BrowserDownloadURL
	}
	res.checksumURL = checksumURL
	res.HasChecksum = checksumURL != ""
	res.UpdateAvailable = binAsset != nil && IsNewer(best.TagName, current)
	return res, nil
}

// ParseChecksum looks up the lowercase SHA256 hex digest for filename in a sha256sum-style checksums.txt.
func ParseChecksum(content, filename string) (string, bool) {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		name = filepath.Base(name)
		if name == filename && len(hash) == 64 {
			return hash, true
		}
	}
	return "", false
}

// DownloadAndApply fetches the latest matching release asset, verifies its SHA256 checksum,
// atomically swaps the running binary (keeping <exe>.old as backup), and starts the new binary.
func DownloadAndApply(ctx context.Context, includePrerelease bool) (CheckResult, error) {
	info, err := Check(ctx, includePrerelease)
	if err != nil {
		return info, err
	}
	if !info.UpdateAvailable {
		return info, errors.New("no newer update is available")
	}
	if info.assetURL == "" {
		return info, fmt.Errorf("release %s does not include %s", info.LatestVersion, ExpectedAssetName())
	}
	if !info.HasChecksum {
		return info, fmt.Errorf("release %s is missing checksums.txt; refusing unverified update", info.LatestVersion)
	}

	client := &http.Client{Timeout: 2 * time.Minute}

	expectedHash, err := fetchChecksum(ctx, client, info.checksumURL, info.AssetName)
	if err != nil {
		return info, err
	}

	exePath, err := os.Executable()
	if err != nil {
		return info, fmt.Errorf("resolve executable path: %w", err)
	}
	exePath, _ = filepath.EvalSymlinks(exePath)

	newPath := exePath + ".new"
	oldPath := exePath + ".old"
	_ = os.Remove(newPath)

	actualHash, err := downloadFileSHA256(ctx, client, info.assetURL, newPath)
	if err != nil {
		_ = os.Remove(newPath)
		return info, fmt.Errorf("download update: %w", err)
	}
	if actualHash != expectedHash {
		_ = os.Remove(newPath)
		return info, fmt.Errorf("checksum mismatch (expected %s, got %s)", expectedHash[:12], actualHash[:12])
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(newPath, 0o755); err != nil {
			_ = os.Remove(newPath)
			return info, err
		}
	}

	// Windows allows renaming a running executable, so swap safely keeping .old as rollback backup.
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return info, fmt.Errorf("backup current binary: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		return info, fmt.Errorf("install new binary: %w", err)
	}

	cmd := exec.Command(exePath, os.Args[1:]...)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		_ = os.Rename(exePath, newPath)
		_ = os.Rename(oldPath, exePath)
		return info, fmt.Errorf("failed to start updated binary (rolled back): %w", err)
	}
	return info, nil
}

func fetchChecksum(ctx context.Context, client *http.Client, url, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PrintDesk-Updater/"+CurrentVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download checksums.txt: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("checksums.txt returned HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	hash, ok := ParseChecksum(string(b), assetName)
	if !ok {
		return "", fmt.Errorf("checksum for %s not found in checksums.txt", assetName)
	}
	return hash, nil
}

func downloadFileSHA256(ctx context.Context, client *http.Client, url, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PrintDesk-Updater/"+CurrentVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("asset returned HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
