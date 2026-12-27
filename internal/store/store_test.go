package store

import (
	"path/filepath"
	"testing"
)

func TestStoreSeedJobsAndStats(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "test.sqlite"), filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	defer st.Close()

	opts, err := st.ListOptions(true)
	if err != nil || len(opts) != 3 {
		t.Fatalf("expected 3 seeded options, got %d (err=%v)", len(opts), err)
	}

	j, err := st.CreateJob(Job{
		OriginalName:      "thesis.pdf",
		FileKind:          "pdf",
		TotalPages:        5,
		SelectedPageCount: 5,
		Copies:            1,
		DuplexRequested:   true,
		DuplexApplied:     true,
		OptionID:          opts[0].ID,
		OptionNameBN:      opts[0].NameBN,
		OptionNameEN:      opts[0].NameEN,
		PrinterName:       opts[0].PrinterName,
		ColorMode:         "bw",
		PaperSize:         "A4",
		FullDuplexSheets:  2,
		RemainderSingleSheets: 1,
		TotalSheets:       3,
		TotalPrice:        8,
		Status:            "printed",
		Paid:              true,
	})
	if err != nil {
		t.Fatalf("create job failed: %v", err)
	}
	stats, err := st.GetStats()
	if err != nil {
		t.Fatalf("stats failed: %v", err)
	}
	if stats.Today.Jobs != 1 || stats.Today.Pages != 5 || stats.Today.Sheets != 3 || stats.Today.PaidTotal != 8 {
		t.Fatalf("unexpected stats: %+v", stats.Today)
	}

	pub, err := st.GetJobByToken(j.Token)
	if err != nil || pub.Code != j.Code || pub.TotalPrice != 8 {
		t.Fatalf("public lookup mismatch: %+v err=%v", pub, err)
	}
}

func TestSaveSettingsTailscaleMode(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "test.sqlite"), filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	defer st.Close()

	s, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	s.NetworkMode = "tailscale"
	if err := st.SaveSettings(s); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if got.NetworkMode != "tailscale" {
		t.Fatalf("expected network_mode=tailscale, got %q", got.NetworkMode)
	}
}
