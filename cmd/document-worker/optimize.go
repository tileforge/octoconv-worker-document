package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
)

const optimizeOp = "optimize"

// Read at most one key so duplicate modes cannot silently opt into lossy encoding.
func optimizeMode(raw json.RawMessage) (lossy, valid bool) {
	if len(raw) == 0 {
		return false, true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') || !json.Valid(raw) {
		return false, false
	}
	if !dec.More() {
		return false, true
	}
	key, err := dec.Token()
	if err != nil || key != "mode" {
		return false, false
	}
	var mode string
	if dec.Decode(&mode) != nil || dec.More() {
		return false, false
	}
	return mode == "lossy", mode == "lossless" || mode == "lossy"
}

func (c *protocolClient) optimizePDF(ctx context.Context, src []byte, lossy bool, maxOut int64) ([]byte, error) {
	dir, err := os.MkdirTemp("", "octoconv-optimize-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	bounded, cancel := context.WithTimeout(ctx, c.engineLimit)
	defer cancel()
	result, err := convert.OptimizePDF(bounded, dir, src, lossy, outputLimit(maxOut))
	if bounded.Err() != nil {
		return nil, bounded.Err()
	}
	if err != nil {
		// Do not expose qpdf diagnostics, file paths or document data to Core.
		return nil, errors.New("PDF optimization failed: check document validity, protection and size limits")
	}
	return result, nil
}
