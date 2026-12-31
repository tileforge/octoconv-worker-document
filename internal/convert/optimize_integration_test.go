//go:build integration && linux

package convert

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOptimizeFallback(t *testing.T) {
	src := onePagePDF()
	dir := t.TempDir()
	result, err := OptimizePDF(t.Context(), dir, src, false, MaxFileBytes)
	if err != nil || !bytes.Equal(result, src) {
		t.Fatalf("larger candidate fallback: %v", err)
	}
	path := filepath.Join(dir, "candidate.pdf")
	candidate, err := os.ReadFile(path)
	if err != nil || len(candidate) <= len(src) {
		t.Fatalf("expected larger candidate: %d -> %d, %v", len(src), len(candidate), err)
	}
	t.Logf("larger candidate %d vs %d bytes returned original", len(candidate), len(src))

	// Compare distinct valid PDFs of exactly the same length.
	equal := append(src, bytes.Repeat([]byte(" "), len(candidate)-len(src))...)
	result, err = selectPDF(t.Context(), equal, path, 1, MaxFileBytes)
	if err != nil || !bytes.Equal(result, equal) {
		t.Fatalf("equal-size candidate fallback: %v", err)
	}
	if result, err := selectPDF(t.Context(), equal, path, 2, MaxFileBytes); err == nil || result != nil {
		t.Fatal("changed page count returned original")
	}
}

func TestOptimizeEngineFailure(t *testing.T) {
	dir := t.TempDir()
	broken := []byte("%PDF-1.4\ninvalid\n")
	if result, err := OptimizePDF(t.Context(), dir, broken, false, MaxFileBytes); err == nil || result != nil {
		t.Fatal("invalid input produced output")
	}
	if _, err := os.Stat(filepath.Join(dir, "candidate.pdf")); !os.IsNotExist(err) {
		t.Fatal("invalid input reached rewrite")
	}
	// A writer failure is an engine error even if the partial file is larger
	// than the original. A failed write must never trigger fallback.
	if result, err := OptimizePDF(t.Context(), t.TempDir(), onePagePDF(), false, 32); err == nil || result != nil {
		t.Fatal("failed rewrite produced output")
	}
}
