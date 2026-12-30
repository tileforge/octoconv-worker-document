package main

import (
	"encoding/json"
	"testing"
)

func TestOptimizeMode(t *testing.T) {
	for raw, lossy := range map[string]bool{
		"": false, "{}": false, `{"mode":"lossless"}`: false, `{"mode":"lossy"}`: true,
	} {
		if got, ok := optimizeMode(json.RawMessage(raw)); !ok || got != lossy {
			t.Fatalf("mode %q: lossy=%v ok=%v", raw, got, ok)
		}
	}
	for _, raw := range []string{
		"null", "[]", "1", "{", "{}{}", `{"mode":null}`, `{"mode":false}`, `{"Mode":"lossy"}`,
		`{"mode":"--optimize-images"}`, `{"mode":"lossless","mode":"lossy"}`,
		`{"mode":"lossy","quality":90}`, `{"quality":90}`, `{"extra":true}`,
	} {
		if _, ok := optimizeMode(json.RawMessage(raw)); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestOptimizeInputs(t *testing.T) {
	c := protocolClient{operation: optimizeOp}
	pdf := fileLinkJSON{Role: "source", Format: "pdf", Href: "https://files/0"}
	a := assignmentJSON{Inputs: []fileLinkJSON{pdf}}
	if !c.validInputs(a, "pdf") || c.validInputs(a, "zip") {
		t.Fatal("expected only pdf to pdf")
	}
	for _, links := range [][]fileLinkJSON{
		nil, {pdf, pdf}, {{Role: "source", Format: "pdf"}},
		{{Role: "source", Format: "docx", Href: pdf.Href}},
		{{Role: "attachment", Format: "pdf", Href: pdf.Href}},
		{{Role: "source", Format: "pdf", Href: pdf.Href, Ordinal: 1}},
	} {
		if c.validInputs(assignmentJSON{Inputs: links}, "pdf") {
			t.Errorf("accepted %+v", links)
		}
	}
}
