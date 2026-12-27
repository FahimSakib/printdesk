package docinfo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCountSimplePDFPages(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.pdf")
	content := `%PDF-1.4
1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj
2 0 obj << /Type /Pages /Kids [3 0 R 4 0 R 5 0 R 6 0 R 7 0 R] /Count 5 >> endobj
3 0 obj << /Type /Page /Parent 2 0 R >> endobj
4 0 obj << /Type /Page /Parent 2 0 R >> endobj
5 0 obj << /Type /Page /Parent 2 0 R >> endobj
6 0 obj << /Type /Page /Parent 2 0 R >> endobj
7 0 obj << /Type /Page /Parent 2 0 R >> endobj
%%EOF`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	info := Inspect(p, "sample.pdf")
	if info.Kind != KindPDF || info.PageCount != 5 || !info.AutoPrintable || info.NeedsReview {
		t.Fatalf("unexpected PDF inspect result: %+v", info)
	}
}

func TestOfficeDocForcesReview(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "letter.docx")
	if err := os.WriteFile(p, []byte("PK\x03\x04"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := Inspect(p, "letter.docx")
	if info.Kind != KindOffice || !info.NeedsReview || info.AutoPrintable {
		t.Fatalf("expected Office doc to require review: %+v", info)
	}
}

func TestWebPImageForcesReview(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "photo.webp")
	if err := os.WriteFile(p, []byte("RIFF\x00\x00\x00\x00WEBP"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := Inspect(p, "photo.webp")
	if info.Kind != KindImage || info.PageCount != 1 || !info.NeedsReview || info.AutoPrintable {
		t.Fatalf("expected WebP to require review with 1 page: %+v", info)
	}
}
