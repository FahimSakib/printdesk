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
	s.TailscaleHostname = "myshop"
	if err := st.SaveSettings(s); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if got.NetworkMode != "tailscale" || got.TailscaleHostname != "myshop" {
		t.Fatalf("unexpected settings: mode=%q host=%q", got.NetworkMode, got.TailscaleHostname)
	}
}

func TestManualReviewClearsNeedsReviewAndCodesDoNotReuse(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "test.sqlite"), filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	defer st.Close()

	opts, _ := st.ListOptions(true)
	j1, err := st.CreateJob(Job{OriginalName: "a.docx", FileKind: "office", Copies: 1, OptionID: opts[0].ID, Status: "needs_review", PricePending: true})
	if err != nil {
		t.Fatalf("create j1: %v", err)
	}
	if err := st.UpdateJobManualReview(j1.ID, 4, 2, 6, "checked"); err != nil {
		t.Fatalf("manual review: %v", err)
	}
	after, _ := st.GetJob(j1.ID)
	if after.Status != "queued" || after.PricePending {
		t.Fatalf("expected queued & price_pending=false, got status=%s pending=%v", after.Status, after.PricePending)
	}
	if _, err := st.DeleteJob(j1.ID); err != nil {
		t.Fatalf("delete j1: %v", err)
	}
	j2, err := st.CreateJob(Job{OriginalName: "b.pdf", FileKind: "pdf", Copies: 1, OptionID: opts[0].ID, Status: "queued"})
	if err != nil {
		t.Fatalf("create j2: %v", err)
	}
	if j2.Code == j1.Code {
		t.Fatalf("expected unique code after delete, both were %s", j2.Code)
	}
}

func TestSaveSettingsApprovalRules(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "test.sqlite"), filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatalf("open failed: %v", err)
	}
	defer st.Close()

	def, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get defaults: %v", err)
	}
	if def.AutoMaxSheets != 20 || def.AutoMaxPrice != 100 || def.AutoMaxCopies != 5 || !def.AutoHoldImages || !def.AutoMarkPaid {
		t.Fatalf("unexpected defaults: sheets=%d price=%v copies=%d holdImg=%v autoPaid=%v",
			def.AutoMaxSheets, def.AutoMaxPrice, def.AutoMaxCopies, def.AutoHoldImages, def.AutoMarkPaid)
	}

	def.AutoMaxSheets = 0
	def.AutoMaxPrice = 0
	def.AutoMaxCopies = 0
	def.AutoHoldImages = false
	def.AutoMarkPaid = false
	if err := st.SaveSettings(def); err != nil {
		t.Fatalf("save disabled rules: %v", err)
	}
	disabled, _ := st.GetSettings()
	if disabled.AutoMaxSheets != 0 || disabled.AutoMaxPrice != 0 || disabled.AutoMaxCopies != 0 || disabled.AutoHoldImages || disabled.AutoMarkPaid {
		t.Fatalf("expected disabled rules to stay 0/false, got sheets=%d price=%v copies=%d holdImg=%v autoPaid=%v",
			disabled.AutoMaxSheets, disabled.AutoMaxPrice, disabled.AutoMaxCopies, disabled.AutoHoldImages, disabled.AutoMarkPaid)
	}

	disabled.AutoMaxSheets = 35
	disabled.AutoMaxPrice = 150.5
	disabled.AutoMaxCopies = 10
	disabled.AutoHoldImages = true
	if err := st.SaveSettings(disabled); err != nil {
		t.Fatalf("save custom rules: %v", err)
	}
	custom, _ := st.GetSettings()
	if custom.AutoMaxSheets != 35 || custom.AutoMaxPrice != 150.5 || custom.AutoMaxCopies != 10 || !custom.AutoHoldImages {
		t.Fatalf("unexpected custom rules: sheets=%d price=%v copies=%d holdImg=%v",
			custom.AutoMaxSheets, custom.AutoMaxPrice, custom.AutoMaxCopies, custom.AutoHoldImages)
	}
}
