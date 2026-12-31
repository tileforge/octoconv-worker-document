//go:build integration && linux

package convert

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func onePagePDF() []byte {
	var pdf strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, obj := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 210 297] /Resources << >> >>",
	} {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	offset := pdf.Len()
	pdf.WriteString("xref\n0 4\n0000000000 65535 f \n")
	for _, n := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Root 1 0 R /Size 4 >>\nstartxref\n%d\n%%%%EOF\n", offset)
	return []byte(pdf.String())
}

func TestPDFSandbox(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.pdf")
	if err := os.WriteFile(src, onePagePDF(), 0600); err != nil {
		t.Fatal(err)
	}
	job := PDFJob{Sources: []string{src, src}, Output: filepath.Join(dir, "merged.pdf"), Options: PDFOptions{Action: "merge"}, MaxBytes: 1 << 20}
	if err := job.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	job.Sources = []string{job.Output}
	job.Options = PDFOptions{Action: "rotate", Angle: 90, Pages: "2"}
	job.Output = filepath.Join(dir, "rotated.pdf")
	if err := job.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	job.Sources = []string{job.Output}
	job.Options = PDFOptions{Action: "split"}
	job.Output = filepath.Join(dir, "pages.zip")
	if err := job.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(job.Output)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 || z.File[1].Name != "page-0002.pdf" {
		t.Fatal("split output")
	}
	job.Options = PDFOptions{Action: "extract", Pages: "3"}
	job.Output = filepath.Join(dir, "selection.pdf")
	if job.Run(t.Context()) == nil {
		t.Fatal("page three is out of range")
	}
	job.Options.Pages = "1"
	if err := job.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
}
