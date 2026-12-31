package convert

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestPDFArchiveBudget(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "page.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dst := zip.NewWriter(&limitedPDFFile{file: f, left: 10})
	if err = addPage(dst, path, 11); err == nil {
		err = dst.Close()
	}
	if err == nil {
		t.Fatal("ZIP headers must count against the artifact limit")
	}
}
