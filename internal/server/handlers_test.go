package server

import (
	"testing"

	"printdesk/internal/docinfo"
	"printdesk/internal/store"
)

func TestAutoApprovalReasons(t *testing.T) {
	st := store.Settings{
		PriceUnit:      "৳",
		AutoMaxSheets:  20,
		AutoMaxPrice:   100,
		AutoMaxCopies:  5,
		AutoHoldImages: true,
	}

	if got := autoApprovalReasons(st, docinfo.KindPDF, 1, 10, 20); len(got) != 0 {
		t.Fatalf("expected no reasons for small PDF, got %v", got)
	}
	if got := autoApprovalReasons(st, docinfo.KindImage, 1, 1, 10); len(got) != 1 {
		t.Fatalf("expected image hold reason, got %v", got)
	}
	if got := autoApprovalReasons(st, docinfo.KindPDF, 6, 25, 120); len(got) != 3 {
		t.Fatalf("expected 3 limit reasons, got %v", got)
	}

	// Disabled limits allow everything.
	off := store.Settings{PriceUnit: "৳"}
	if got := autoApprovalReasons(off, docinfo.KindImage, 50, 200, 999); len(got) != 0 {
		t.Fatalf("expected no reasons when limits disabled, got %v", got)
	}
}
