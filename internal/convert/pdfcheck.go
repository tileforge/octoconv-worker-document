package convert

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

func checkPDF(ctx context.Context, path string) (int, error) {
	dir := filepath.Dir(path)
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var protection pdfProtection
	if err := runEngine(ctx, &protection, dir, dir, "qpdf", "--json=2", "--json-key=encrypt",
		"--json-key=qpdf", "--json-stream-data=none", path); err != nil {
		return 0, err
	}
	if !protection.unencrypted || protection.signed {
		return 0, errors.New("protected PDF")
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

// qpdf decodes PDF names and compressed object dictionaries. Inspect its
// normalized output without retaining document metadata or image streams.
type pdfProtection struct {
	tail                []byte
	unencrypted, signed bool
}

func (p *pdfProtection) Write(chunk []byte) (int, error) {
	data := append(p.tail, chunk...)
	if bytes.Contains(data, []byte(`"encrypted": false`)) {
		p.unencrypted = true
	}
	for _, marker := range []string{`"/ByteRange"`, `"/DocMDP"`, `"/DocTimeStamp"`, `"/Type": "/Sig"`} {
		if bytes.Contains(data, []byte(marker)) {
			p.signed = true
		}
	}
	// Retain enough overlap for any marker split across pipe writes.
	p.tail = append(data[:0], data[max(0, len(data)-32):]...)
	return len(chunk), nil
}
