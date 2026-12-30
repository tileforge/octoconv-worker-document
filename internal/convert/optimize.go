package convert

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// OptimizePDF uses one private workspace for the input and candidate. Return
// the original bytes only after qpdf has validated the entire rewrite.
func OptimizePDF(ctx context.Context, dir string, src []byte, lossy bool, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(src) > MaxFileBytes || !bytes.HasPrefix(src, []byte("%PDF-")) || limit < 1 {
		return nil, errors.New("invalid PDF or size limit")
	}
	in, out := filepath.Join(dir, "source.pdf"), filepath.Join(dir, "candidate.pdf")
	if err := os.WriteFile(in, src, 0600); err != nil {
		return nil, err
	}
	pages, err := checkPDF(ctx, in)
	if err != nil {
		return nil, err
	}
	limit = min(limit, MaxFileBytes)
	if err := rewritePDF(ctx, in, out, lossy, limit); err != nil {
		return nil, err
	}
	return selectPDF(ctx, src, out, pages, limit)
}

func rewritePDF(ctx context.Context, in, out string, lossy bool, limit int64) error {
	args := []string{"--compress-streams=y", "--recompress-flate", "--compression-level=9", "--object-streams=generate"}
	if lossy {
		args = append(args, "--optimize-images")
	}
	// Pipe output through the size budget so even a failed rewrite cannot
	// fill the worker's temporary filesystem.
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	dir := filepath.Dir(out)
	err = runEngine(ctx, &limitedPDFFile{file: f, left: limit}, dir, dir, "qpdf", append(args, in, "-")...)
	return errors.Join(err, f.Close())
}

func selectPDF(ctx context.Context, src []byte, out string, pages int, limit int64) ([]byte, error) {
	f, info, err := OpenJobFile(out)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info.Size() == 0 || info.Size() > limit {
		return nil, errors.New("invalid PDF candidate size")
	}
	count, err := checkPDF(ctx, out)
	if err != nil {
		return nil, err
	}
	if count != pages {
		return nil, errors.New("changed PDF page count")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if info.Size() >= int64(len(src)) {
		return src, nil
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, err
	}
	return data, nil
}
