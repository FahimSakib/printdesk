package pricing

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// QuoteInput holds the inputs needed to compute a print job price.
type QuoteInput struct {
	TotalPages     int     // Total pages inside the uploaded file (0 if unknown / Office doc).
	PageRange      string  // Optional user selection like "1-3, 5". Empty means all pages.
	Copies         int     // Number of copies (>= 1).
	Duplex         bool    // True if double-sided requested and allowed.
	SupportsDuplex bool    // Printer/option capability gate.
	PriceSingle    float64 // Price per single-sided physical sheet.
	PriceDuplex    float64 // Price per double-sided physical sheet (2 printed sides).
	IsOfficeReview bool    // True for Office docs that require manual review before pricing.
}

// QuoteResult returns the exact page and sheet breakdown plus computed price.
type QuoteResult struct {
	SelectedPages        []int   `json:"selected_pages"`
	SelectedPageCount    int     `json:"selected_page_count"`
	DuplexApplied        bool    `json:"duplex_applied"`
	FullDuplexSheets     int     `json:"full_duplex_sheets"`
	RemainderSingleSheet int     `json:"remainder_single_sheets"`
	SheetsPerCopy        int     `json:"sheets_per_copy"`
	TotalSheets          int     `json:"total_sheets"`
	TotalPrintedSides    int     `json:"total_printed_sides"`
	UnitCostPerCopy      float64 `json:"unit_cost_per_copy"`
	TotalPrice           float64 `json:"total_price"`
	PricePending         bool    `json:"price_pending"`
	BreakdownEN          string  `json:"breakdown_en"`
	BreakdownBN          string  `json:"breakdown_bn"`
}

// ErrInvalidPageRange is returned when a page range string cannot be parsed or exceeds bounds.
var ErrInvalidPageRange = errors.New("invalid page range")

// ParsePageRange parses expressions like "1-3, 5, 8-10" against maxPages.
// Empty string selects all pages 1..maxPages. Duplicates are deduplicated and sorted.
func ParsePageRange(expr string, maxPages int) ([]int, error) {
	if maxPages <= 0 {
		return nil, fmt.Errorf("%w: document has no countable pages", ErrInvalidPageRange)
	}
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		pages := make([]int, maxPages)
		for i := 0; i < maxPages; i++ {
			pages[i] = i + 1
		}
		return pages, nil
	}

	seen := make(map[int]bool, maxPages)
	parts := strings.Split(trimmed, ",")
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			return nil, fmt.Errorf("%w: empty segment", ErrInvalidPageRange)
		}
		if strings.Contains(part, "-") {
			bounds := strings.Split(part, "-")
			if len(bounds) != 2 {
				return nil, fmt.Errorf("%w: %q", ErrInvalidPageRange, part)
			}
			start, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || start <= 0 || end <= 0 || start > end || end > maxPages {
				return nil, fmt.Errorf("%w: %q (valid 1-%d)", ErrInvalidPageRange, part, maxPages)
			}
			for p := start; p <= end; p++ {
				seen[p] = true
			}
		} else {
			p, err := strconv.Atoi(part)
			if err != nil || p <= 0 || p > maxPages {
				return nil, fmt.Errorf("%w: %q (valid 1-%d)", ErrInvalidPageRange, part, maxPages)
			}
			seen[p] = true
		}
	}

	if len(seen) == 0 {
		return nil, fmt.Errorf("%w: no pages selected", ErrInvalidPageRange)
	}

	pages := make([]int, 0, len(seen))
	for p := range seen {
		pages = append(pages, p)
	}
	sort.Ints(pages)
	return pages, nil
}

// Calculate computes the exact price using the shop's odd-page duplex rule:
// copies × (floor(pages / 2) × priceDuplex + (pages % 2) × priceSingle)
func Calculate(in QuoteInput) (QuoteResult, error) {
	copies := in.Copies
	if copies < 1 {
		copies = 1
	}

	if in.IsOfficeReview || in.TotalPages <= 0 {
		return QuoteResult{
			PricePending: true,
			DuplexApplied: in.Duplex && in.SupportsDuplex,
			BreakdownEN:  "Price confirmed after operator review",
			BreakdownBN:  "অপারেটর যাচাইয়ের পর মূল্য নির্ধারণ হবে",
		}, nil
	}

	pages, err := ParsePageRange(in.PageRange, in.TotalPages)
	if err != nil {
		return QuoteResult{}, err
	}

	n := len(pages)
	duplexApplied := in.Duplex && in.SupportsDuplex && n >= 2

	var fullDuplex, remainderSingle int
	if duplexApplied {
		fullDuplex = n / 2
		remainderSingle = n % 2
	} else {
		remainderSingle = n
	}

	sheetsPerCopy := fullDuplex + remainderSingle
	totalSheets := sheetsPerCopy * copies
	totalPrintedSides := n * copies

	unitCost := float64(fullDuplex)*in.PriceDuplex + float64(remainderSingle)*in.PriceSingle
	totalPrice := unitCost * float64(copies)

	var enParts, bnParts []string
	if fullDuplex > 0 {
		enParts = append(enParts, fmt.Sprintf("%d duplex sheet(s)", fullDuplex))
		bnParts = append(bnParts, fmt.Sprintf("%sটি উভয়-পৃষ্ঠা শিট", toBanglaDigits(fullDuplex)))
	}
	if remainderSingle > 0 {
		enParts = append(enParts, fmt.Sprintf("%d single sheet(s)", remainderSingle))
		bnParts = append(bnParts, fmt.Sprintf("%sটি এক-পৃষ্ঠা শিট", toBanglaDigits(remainderSingle)))
	}

	en := strings.Join(enParts, " + ")
	bn := strings.Join(bnParts, " + ")
	if copies > 1 {
		en = fmt.Sprintf("(%s) x %d copies", en, copies)
		bn = fmt.Sprintf("(%s) × %s কপি", bn, toBanglaDigits(copies))
	}

	return QuoteResult{
		SelectedPages:        pages,
		SelectedPageCount:    n,
		DuplexApplied:        duplexApplied,
		FullDuplexSheets:     fullDuplex,
		RemainderSingleSheet: remainderSingle,
		SheetsPerCopy:        sheetsPerCopy,
		TotalSheets:          totalSheets,
		TotalPrintedSides:    totalPrintedSides,
		UnitCostPerCopy:      unitCost,
		TotalPrice:           totalPrice,
		PricePending:         false,
		BreakdownEN:          en,
		BreakdownBN:          bn,
	}, nil
}

func toBanglaDigits(n int) string {
	digits := []rune("০১২৩৪৫৬৭৮৯")
	s := strconv.Itoa(n)
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(digits[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
