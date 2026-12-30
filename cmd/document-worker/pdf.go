package main

import (
	"context"

	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
)

func (c *protocolClient) validInputs(a assignmentJSON, target string) bool {
	if c.operation == optimizeOp {
		return target == "pdf" && oneLink(a.Inputs, "source") && a.Inputs[0].Format == "pdf"
	}
	if c.operation == templateOp {
		_, ok := templateInputs(a, target)
		return ok
	}
	if c.operation != convert.OperationPDF {
		return oneLink(a.Inputs, "source")
	}
	if _, err := convert.ParsePDFOptions(a.Parameters, target, len(a.Inputs)); err != nil {
		return false
	}
	for i, link := range a.Inputs {
		if link.Ordinal != i || link.Role != "source" || link.Format != "pdf" || link.Href == "" {
			return false
		}
	}
	return true
}

// Store one download at a time under a generated name, even when users
// upload two different documents with the same original filename.
func (c *protocolClient) pdfTools(ctx context.Context, a assignmentJSON, first []byte) ([]byte, error) {
	target := a.Outputs[0].Format
	opts, err := convert.ParsePDFOptions(a.Parameters, target, len(a.Inputs))
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "octoconv-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	remaining := int64(maxProtocolFileBytes)
	paths := make([]string, len(a.Inputs))
	for i, link := range a.Inputs {
		data := first
		if i > 0 {
			if remaining <= 0 {
				return nil, errors.New("PDF input limit")
			}
			data, err = c.do(
				ctx, c.fileHTTP, http.MethodGet, link.Href, nil, "", "", "", remaining,
			)
			if err != nil {
				return nil, err
			}
		}
		remaining -= int64(len(data))
		if len(data) == 0 || remaining < 0 {
			return nil, errors.New("invalid PDF input size")
		}
		paths[i] = filepath.Join(dir, fmt.Sprintf("source-%02d.pdf", i))
		if err := os.WriteFile(paths[i], data, 0600); err != nil {
			return nil, err
		}
	}
	limit := int64(maxProtocolFileBytes)
	if bound := a.Limits.MaxOutputBytes; bound > 0 && bound < limit {
		limit = bound
	}
	bounded, cancel := context.WithTimeout(ctx, c.engineLimit)
	defer cancel()
	job := convert.PDFJob{Sources: paths, Options: opts, Output: filepath.Join(dir, "result."+target), MaxBytes: limit}
	if err := job.Run(bounded); err != nil {
		if bounded.Err() != nil {
			return nil, bounded.Err()
		}
		// Keep engine diagnostics and any document content out of job history.
		return nil, errors.New("PDF processing failed: check pages, document protection and size limits")
	}
	return readLimitedJobFile(job.Output, limit)
}
