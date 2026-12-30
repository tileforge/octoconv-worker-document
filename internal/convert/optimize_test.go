package convert

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPDFProtectionAcrossWrites(t *testing.T) {
	for _, marker := range []string{`"/ByteRange"`, `"/DocMDP"`, `"/DocTimeStamp"`, `"/Type": "/Sig"`} {
		raw := []byte(`"encrypted": false, ` + marker)
		for i := range raw {
			var p pdfProtection
			p.Write(raw[:i])
			p.Write(raw[i:])
			if !p.unencrypted || !p.signed {
				t.Fatalf("missed %s at %d", marker, i)
			}
		}
	}
}

func TestOptimizeEarlyFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if out, err := OptimizePDF(ctx, t.TempDir(), []byte("%PDF-"), false, MaxFileBytes); !errors.Is(err, context.Canceled) || out != nil {
		t.Fatal("canceled job produced output")
	}
	for _, src := range []string{"", "not a PDF"} {
		if out, err := OptimizePDF(t.Context(), t.TempDir(), []byte(src), true, MaxFileBytes); err == nil || out != nil {
			t.Fatal("invalid header produced output")
		}
	}
}

func TestRejectInvalidCandidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "candidate.pdf")
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{2, 100} {
		if out, err := selectPDF(t.Context(), []byte("x"), path, 1, limit); err == nil || out != nil {
			t.Fatalf("accepted oversized or invalid candidate at limit %d", limit)
		}
	}
}
