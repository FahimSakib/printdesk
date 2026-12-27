package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		cand, curr string
		want       bool
	}{
		{"v0.0.1", "0.0.0-dev", true},
		{"v0.0.2", "v0.0.1", true},
		{"v0.0.1", "v0.0.1", false},
		{"v0.0.1-beta.1", "v0.0.1", false},
		{"v0.0.1", "v0.0.1-beta.1", true},
		{"v0.0.1-beta.2", "v0.0.1-beta.1", true},
		{"v0.1.0", "v0.0.9", true},
		{"v0.0.1", "v0.1.0", false},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.cand, tc.curr); got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.cand, tc.curr, got, tc.want)
		}
	}
}

func TestParseChecksum(t *testing.T) {
	sample := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  printdesk.exe\n" +
		"fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210 *dist/printdesk-linux\n"

	h, ok := ParseChecksum(sample, "printdesk.exe")
	if !ok || h != "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected parse for printdesk.exe: %q, %v", h, ok)
	}
	h2, ok2 := ParseChecksum(sample, "printdesk-linux")
	if !ok2 || h2 != "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210" {
		t.Fatalf("unexpected parse for printdesk-linux: %q, %v", h2, ok2)
	}
	if _, ok := ParseChecksum(sample, "missing.exe"); ok {
		t.Fatal("expected missing.exe to return false")
	}
}

func TestCheckFromAPIFiltersPrerelease(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"tag_name": "v0.0.2",
				"name": "Beta 0.0.2",
				"prerelease": true,
				"draft": false,
				"html_url": "https://github.com/FahimSakib/printdesk/releases/tag/v0.0.2",
				"assets": [
					{"name": "printdesk.exe", "browser_download_url": "https://example.com/printdesk.exe", "size": 123},
					{"name": "checksums.txt", "browser_download_url": "https://example.com/checksums.txt", "size": 64}
				]
			},
			{
				"tag_name": "v0.0.1",
				"name": "Release 0.0.1",
				"prerelease": false,
				"draft": false,
				"html_url": "https://github.com/FahimSakib/printdesk/releases/tag/v0.0.1",
				"assets": [
					{"name": "printdesk.exe", "browser_download_url": "https://example.com/old.exe", "size": 120}
				]
			}
		]`))
	}))
	defer ts.Close()

	beta, err := checkFromAPI(context.Background(), ts.URL, "0.0.1", true, "printdesk.exe")
	if err != nil {
		t.Fatalf("beta check failed: %v", err)
	}
	if !beta.UpdateAvailable || beta.LatestVersion != "v0.0.2" || !beta.HasChecksum {
		t.Fatalf("unexpected beta result: %+v", beta)
	}

	stable, err := checkFromAPI(context.Background(), ts.URL, "0.0.1", false, "printdesk.exe")
	if err != nil {
		t.Fatalf("stable check failed: %v", err)
	}
	if stable.UpdateAvailable || stable.LatestVersion != "v0.0.1" {
		t.Fatalf("unexpected stable result: %+v", stable)
	}
}
