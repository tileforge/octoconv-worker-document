package convert

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

func checkPDF(ctx context.Context, path string) (int, error) {
	dir := filepath.Dir(path)
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := inspectPDF(ctx, dir, path); err != nil {
		return 0, err
	}
	if err := runCommand(ctx, dir, dir, "qpdf", "--check", path); err != nil {
		return 0, err
	}
	buf := &tailBuffer{max: 64}
	if err := runEngine(ctx, buf, dir, dir, "qpdf", "--show-npages", path); err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(buf.String()))
	if err != nil || n < 1 || n > MaxPDFPages {
		return 0, errors.New("invalid PDF page count")
	}
	return n, nil
}

// Inspect qpdf's decoded dictionaries while it writes them. Closing the
// reader and canceling the helper stops the producer on an early rejection.
func inspectPDF(ctx context.Context, dir, path string) error {
	ctx, cancel := context.WithCancel(ctx)
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := runEngine(ctx, w, dir, dir, "qpdf", "--json=2", "--json-key=encrypt",
			"--json-key=qpdf", "--json-stream-data=none", path)
		w.CloseWithError(err)
		done <- err
	}()
	err := checkProtection(ctx, r)
	r.Close()
	cancel()
	return errors.Join(err, <-done)
}
