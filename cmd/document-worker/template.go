package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
	"github.com/tileforge/octoconv-worker-document/internal/doctemplate"
)

const templateOp = "template"

// Inputs are always template, data, then named pictures. Names are keys
// in a map only and are never interpreted as filenames or remote URLs.
func templateInputs(a assignmentJSON, target string) ([]string, bool) {
	if target != "pdf" && target != "docx" {
		return nil, false
	}
	if len(a.Inputs) < 2 || len(a.Inputs) > 2+doctemplate.MaxImages {
		return nil, false
	}
	if a.Inputs[0].Format != "docx" || a.Inputs[1].Format != "json" {
		return nil, false
	}
	var ext struct {
		Images []string `json:"images"`
	}
	if len(a.Inputs) > 2 {
		if json.Unmarshal(a.Extensions["template"], &ext) != nil || len(ext.Images) != len(a.Inputs)-2 {
			return nil, false
		}
	}
	seen := map[string]bool{}
	for i, link := range a.Inputs {
		if link.Ordinal != i || link.Role != "source" || link.Href == "" {
			return nil, false
		}
		if i < 2 {
			continue
		}
		name := ext.Images[i-2]
		if name == "" || len(name) > 255 || seen[name] || strings.ContainsAny(name, "/\\") {
			return nil, false
		}
		if link.Format != "png" && link.Format != "jpg" {
			return nil, false
		}
		seen[name] = true
	}
	return ext.Images, true
}

func (c *protocolClient) fillTemplate(ctx context.Context, a assignmentJSON, docx []byte) ([]byte, error) {
	target := a.Outputs[0].Format
	names, ok := templateInputs(a, target)
	if !ok || len(docx) > doctemplate.MaxTotal {
		return nil, errors.New("invalid template input")
	}
	remaining := int64(doctemplate.MaxTotal - len(docx))
	images := map[string][]byte{}
	var data []byte
	for i, link := range a.Inputs[1:] {
		limit := int64(doctemplate.MaxImage)
		if i == 0 {
			limit = doctemplate.MaxJSON
		}
		if remaining <= 0 {
			return nil, errors.New("template input too large")
		}
		payload, err := c.do(
			ctx, c.fileHTTP, http.MethodGet, link.Href, nil, "", "", "", min(limit, remaining),
		)
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(payload))
		if i == 0 {
			data = payload
		} else {
			images[names[i-1]] = payload
		}
	}
	bounded, cancel := context.WithTimeout(ctx, c.engineLimit)
	defer cancel()
	result, err := doctemplate.Render(bounded, docx, data, images)
	if err != nil {
		return nil, err
	}
	if target == "docx" {
		if int64(len(result)) > outputLimit(a.Limits.MaxOutputBytes) {
			return nil, errOutputTooLarge
		}
		return result, nil
	}
	dir, err := os.MkdirTemp("", "octoconv-template-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, "filled.docx"), filepath.Join(dir, "result.pdf")
	if err := os.WriteFile(src, result, 0600); err != nil {
		return nil, err
	}
	if err := (convert.LibreOfficeConverter{}).Convert(bounded, src, dst, nil); err != nil {
		if bounded.Err() != nil {
			return nil, bounded.Err()
		}
		return nil, errors.New("template PDF export failed")
	}
	return readLimitedJobFile(dst, a.Limits.MaxOutputBytes)
}
