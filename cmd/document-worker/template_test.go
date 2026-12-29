package main

import (
	"encoding/json"
	"testing"
)

func TestTemplateInputs(t *testing.T) {
	t.Parallel()
	a := assignmentJSON{Inputs: []fileLinkJSON{
		{Role: "source", Ordinal: 0, Format: "docx", Href: "https://files/0"},
		{Role: "source", Ordinal: 1, Format: "json", Href: "https://files/1"},
		{Role: "source", Ordinal: 2, Format: "png", Href: "https://files/2"},
	}, Extensions: map[string]json.RawMessage{"template": json.RawMessage(`{"images":["cover.png"]}`)}}
	if names, ok := templateInputs(a, "pdf"); !ok || names[0] != "cover.png" {
		t.Fatal("valid template rejected")
	}
	if _, ok := templateInputs(a, "html"); ok {
		t.Fatal("unsupported output")
	}
	a.Inputs[1].Ordinal = 2
	if _, ok := templateInputs(a, "docx"); ok {
		t.Fatal("accepted unordered input")
	}
	a.Inputs[1].Ordinal = 1
	a.Extensions = nil
	if _, ok := templateInputs(a, "docx"); ok {
		t.Fatal("accepted unnamed image")
	}
	a.Inputs = a.Inputs[:2]
	if _, ok := templateInputs(a, "docx"); !ok {
		t.Fatal("image must be optional")
	}
}

func TestTemplateOutputLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		limit, want int64
	}{
		{name: "absent", want: maxProtocolFileBytes},
		{name: "negative", limit: -1, want: maxProtocolFileBytes},
		{name: "configured", limit: 128, want: 128},
		{name: "ceiling", limit: 1 << 30, want: maxProtocolFileBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := outputLimit(tc.limit); got != tc.want {
				t.Fatalf("limit %d", got)
			}
		})
	}
}
