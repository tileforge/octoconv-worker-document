package main

import (
	"encoding/json"
	"testing"

	"github.com/tileforge/octoconv-worker-document/internal/convert"
)

func TestPDFInputs(t *testing.T) {
	t.Parallel()
	c := protocolClient{operation: convert.OperationPDF}
	a := assignmentJSON{Parameters: json.RawMessage(`{"action":"merge"}`), Inputs: []fileLinkJSON{
		{Ordinal: 0, Role: "source", Format: "pdf", Href: "https://files/0"},
		{Ordinal: 1, Role: "source", Format: "pdf", Href: "https://files/1"},
	}}
	if !c.validInputs(a, "pdf") {
		t.Fatal("valid ordered inputs rejected")
	}
	a.Inputs[1].Ordinal = 0
	if c.validInputs(a, "pdf") {
		t.Fatal("duplicate ordinal accepted")
	}
	a.Inputs[1].Ordinal = 1
	a.Inputs[1].Format = "docx"
	if c.validInputs(a, "pdf") {
		t.Fatal("mixed inputs accepted")
	}
}
