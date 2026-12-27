package docinfo

import (
	"bytes"
	"compress/zlib"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Kind classifies an uploaded file for pricing and routing decisions.
type Kind string

const (
	KindPDF    Kind = "pdf"
	KindImage  Kind = "image"
	KindOffice Kind = "office"
	KindOther  Kind = "other"
)

// Info describes the inspected file.
type Info struct {
	Kind           Kind   `json:"kind"`
	Extension      string `json:"extension"`
	PageCount      int    `json:"page_count"`
	NeedsReview    bool   `json:"needs_review"`
	AutoPrintable  bool   `json:"auto_printable"`
	ReasonEN       string `json:"reason_en,omitempty"`
	ReasonBN       string `json:"reason_bn,omitempty"`
}

var (
	rePageType      = regexp.MustCompile(`/Type\s*/Page\b`)
	rePagesType     = regexp.MustCompile(`/Type\s*/Pages\b`)
	reCount         = regexp.MustCompile(`/Count\s+(\d+)`)
	reKids          = regexp.MustCompile(`/Kids\s*\[`)
	rePDFObjStream  = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	rePDFStreamDict = regexp.MustCompile(`/Type\s*/ObjStm\b`)
)

// AllowedExtension reports whether the filename extension is accepted by the shop uploader.
func AllowedExtension(filename string) bool {
	k := Classify(filename)
	return k == KindPDF || k == KindImage || k == KindOffice
}

// Classify returns the file kind solely from its extension.
func Classify(filename string) Kind {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pdf":
		return KindPDF
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".tif", ".tiff":
		return KindImage
	case ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".rtf", ".odt", ".ods", ".odp", ".txt", ".csv":
		return KindOffice
	default:
		return KindOther
	}
}

// Inspect reads the saved file on disk and determines its page count and auto-print eligibility.
func Inspect(path string, originalName string) Info {
	ext := strings.ToLower(filepath.Ext(originalName))
	kind := Classify(originalName)

	switch kind {
	case KindImage:
		if ext == ".webp" {
			return Info{
				Kind:          KindImage,
				Extension:     ext,
				PageCount:     1,
				NeedsReview:   true,
				AutoPrintable: false,
				ReasonEN:      "WebP image requires manual open & print on Windows",
				ReasonBN:      "WebP ছবি — ম্যানুয়ালি খুলে প্রিন্ট করতে হবে",
			}
		}
		return Info{
			Kind:          KindImage,
			Extension:     ext,
			PageCount:     1,
			NeedsReview:   false,
			AutoPrintable: true,
		}
	case KindPDF:
		pages := CountPDFPages(path)
		if pages > 0 {
			return Info{
				Kind:          KindPDF,
				Extension:     ext,
				PageCount:     pages,
				NeedsReview:   false,
				AutoPrintable: true,
			}
		}
		return Info{
			Kind:          KindPDF,
			Extension:     ext,
			PageCount:     0,
			NeedsReview:   true,
			AutoPrintable: false,
			ReasonEN:      "Could not count PDF pages automatically — queued for review",
			ReasonBN:      "পিডিএফ-এর পৃষ্ঠা সংখ্যা স্বয়ংক্রিয়ভাবে গণনা করা যায়নি — যাচাইয়ের জন্য অপেক্ষমাণ",
		}
	case KindOffice:
		return Info{
			Kind:          KindOffice,
			Extension:     ext,
			PageCount:     0,
			NeedsReview:   true,
			AutoPrintable: false,
			ReasonEN:      "Office document — queued for manual review and pricing",
			ReasonBN:      "অফিস ডকুমেন্ট — পৃষ্ঠা ও মূল্য যাচাইয়ের জন্য অপেক্ষমাণ",
		}
	default:
		return Info{
			Kind:          KindOther,
			Extension:     ext,
			PageCount:     0,
			NeedsReview:   true,
			AutoPrintable: false,
			ReasonEN:      "Unsupported format — queued for review",
			ReasonBN:      "অসমর্থিত ফরম্যাট — যাচাইয়ের জন্য অপেক্ষমাণ",
		}
	}
}

// CountPDFPages counts pages in a PDF using pure Go with zero external binaries.
// It checks uncompressed objects first, then falls back to FlateDecode object streams (/ObjStm).
func CountPDFPages(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()

	// Cap memory read at 64 MB for huge PDFs; fall back to chunk scan if larger.
	const maxFullRead = 64 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(f, maxFullRead))
	if err != nil || len(data) == 0 {
		return 0
	}
	if !bytes.Contains(data[:min(1024, len(data))], []byte("%PDF-")) {
		return 0
	}

	if n := countPagesInBuffer(data); n > 0 {
		return n
	}

	// Fallback: decompress /ObjStm FlateDecode streams (modern PDF 1.5+ files).
	var combined bytes.Buffer
	objStmMatches := rePDFObjStream.FindAllSubmatchIndex(data, -1)
	for _, m := range objStmMatches {
		dictStart := max(0, m[0]-512)
		header := data[dictStart:m[0]]
		if !rePDFStreamDict.Match(header) {
			continue
		}
		rawStream := data[m[2]:m[3]]
		zr, err := zlib.NewReader(bytes.NewReader(rawStream))
		if err != nil {
			continue
		}
		decompressed, err := io.ReadAll(io.LimitReader(zr, 16*1024*1024))
		zr.Close()
		if err == nil && len(decompressed) > 0 {
			combined.Write(decompressed)
			combined.WriteByte('\n')
		}
	}
	if combined.Len() > 0 {
		if n := countPagesInBuffer(combined.Bytes()); n > 0 {
			return n
		}
	}
	return 0
}

func countPagesInBuffer(data []byte) int {
	// Strategy 1: count /Type /Page leaf objects (excluding /Type /Pages).
	pageMatches := rePageType.FindAllIndex(data, -1)
	leafCount := 0
	for _, m := range pageMatches {
		// Ensure it is not "/Type /Pages"
		end := m[1]
		if end < len(data) && (data[end] == 's' || data[end] == 'S') {
			continue
		}
		leafCount++
	}

	// Strategy 2: find the largest /Count N inside a /Type /Pages dictionary with /Kids.
	maxCount := 0
	pagesIndices := rePagesType.FindAllIndex(data, -1)
	for _, idx := range pagesIndices {
		winStart := max(0, idx[0]-256)
		winEnd := min(len(data), idx[1]+512)
		window := data[winStart:winEnd]
		if !reKids.Match(window) && !bytes.Contains(window, []byte("/Count")) {
			continue
		}
		if cm := reCount.FindSubmatch(window); len(cm) == 2 {
			if n, err := strconv.Atoi(string(cm[1])); err == nil && n > maxCount {
				maxCount = n
			}
		}
	}

	// Prefer the root /Pages /Count when reasonable, otherwise leaf count.
	if maxCount > 0 {
		return maxCount
	}
	return leafCount
}
