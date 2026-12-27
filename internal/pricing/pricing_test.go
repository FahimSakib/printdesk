package pricing

import "testing"

func TestOddPageDuplexBilling(t *testing.T) {
	// 5 pages duplex: 2 double-sided sheets (3 tk each = 6) + 1 single-sided sheet (2 tk) = 8 tk per copy.
	res, err := Calculate(QuoteInput{
		TotalPages:     5,
		Copies:         1,
		Duplex:         true,
		SupportsDuplex: true,
		PriceSingle:    2,
		PriceDuplex:    3,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FullDuplexSheets != 2 || res.RemainderSingleSheet != 1 {
		t.Fatalf("expected 2 duplex + 1 single, got %d + %d", res.FullDuplexSheets, res.RemainderSingleSheet)
	}
	if res.TotalSheets != 3 {
		t.Fatalf("expected 3 physical sheets, got %d", res.TotalSheets)
	}
	if res.TotalPrice != 8 {
		t.Fatalf("expected 8 taka, got %.2f", res.TotalPrice)
	}

	// 2 copies of the same 5-page duplex job = 16 taka.
	res2, err := Calculate(QuoteInput{
		TotalPages:     5,
		Copies:         2,
		Duplex:         true,
		SupportsDuplex: true,
		PriceSingle:    2,
		PriceDuplex:    3,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res2.TotalPrice != 16 || res2.TotalSheets != 6 {
		t.Fatalf("expected 16 taka / 6 sheets, got %.2f / %d", res2.TotalPrice, res2.TotalSheets)
	}
}

func TestDuplexDisabledByPrinterCapability(t *testing.T) {
	// Epson L3110 does not support auto duplex; duplex request must fall back to single-sided pricing.
	res, err := Calculate(QuoteInput{
		TotalPages:     4,
		Copies:         1,
		Duplex:         true,
		SupportsDuplex: false,
		PriceSingle:    10,
		PriceDuplex:    16,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.DuplexApplied {
		t.Fatalf("expected DuplexApplied to be false when unsupported")
	}
	if res.TotalPrice != 40 || res.TotalSheets != 4 {
		t.Fatalf("expected 40 / 4 sheets, got %.2f / %d", res.TotalPrice, res.TotalSheets)
	}
}

func TestPageRangeParsing(t *testing.T) {
	pages, err := ParsePageRange("1-3, 5, 2-4", 6)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int{1, 2, 3, 4, 5}
	if len(pages) != len(want) {
		t.Fatalf("expected %v, got %v", want, pages)
	}
	for i := range want {
		if pages[i] != want[i] {
			t.Fatalf("expected %v, got %v", want, pages)
		}
	}

	if _, err := ParsePageRange("1-9", 6); err == nil {
		t.Fatalf("expected error for out-of-range page")
	}
	if _, err := ParsePageRange("5-2", 6); err == nil {
		t.Fatalf("expected error for reversed range")
	}
	if _, err := ParsePageRange("abc", 6); err == nil {
		t.Fatalf("expected error for non-numeric range")
	}
}

func TestOfficeReviewReturnsPending(t *testing.T) {
	res, err := Calculate(QuoteInput{
		TotalPages:     0,
		IsOfficeReview: true,
		Copies:         2,
		Duplex:         true,
		SupportsDuplex: true,
		PriceSingle:    2,
		PriceDuplex:    3,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.PricePending {
		t.Fatalf("expected PricePending=true for office doc")
	}
}
