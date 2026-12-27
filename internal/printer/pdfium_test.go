package printer

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParsePDFPageRange(t *testing.T) {
	if got := parsePDFPageRange("", 4); !reflect.DeepEqual(got, []int{1, 2, 3, 4}) {
		t.Fatalf("all pages mismatch: %v", got)
	}
	if got := parsePDFPageRange("1-3, 5, 2, 99", 6); !reflect.DeepEqual(got, []int{1, 2, 3, 5}) {
		t.Fatalf("range mismatch: %v", got)
	}
	if got := parsePDFPageRange("bad", 5); len(got) != 0 {
		t.Fatalf("expected empty for invalid range, got %v", got)
	}
}

func TestPDFEngineStatusDetectsToolsDLL(t *testing.T) {
	dir := t.TempDir()
	ConfigureToolsDir(dir)
	defer ConfigureToolsDir("")

	st := GetPDFEngineStatus()
	if st.Available {
		t.Fatalf("expected pdfium unavailable in empty dir")
	}

	dll := filepath.Join(dir, "pdfium.dll")
	buf := make([]byte, 2048)
	buf[0] = 'M'
	buf[1] = 'Z'
	if err := os.WriteFile(dll, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	st = GetPDFEngineStatus()
	if !st.Available || st.Engine != "pdfium" || st.Path != dll {
		t.Fatalf("expected pdfium detected at %s, got %+v", dll, st)
	}
}
