//go:build integration && linux

package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestOptimizeAssignment(t *testing.T) {
	// qpdf should be able to compress this padding without altering any page.
	src := append(optimizationFixture(false), bytes.Repeat([]byte(" "), 512)...)
	input := fixtureFile(t, src)
	text := pdfProbe(t, "pdftotext", input, "-")
	if bytes.Count(text, []byte("Searchable")) != 2 {
		t.Fatal("missing fixture text")
	}
	render := func(path string) []byte { return pdfProbe(t, "pdftoppm", "-r", "72", path) }
	original := render(input)
	if len(original) < 2*210*260*3 {
		t.Fatal("incomplete fixture render")
	}
	var lossless []byte
	for _, mode := range []string{"", "lossless", "lossy"} {
		fails, puts := runDocumentAssignment(t, src, "pdf", "pdf", optimizeOp, func(_ *protocolClient, a *assignmentJSON) {
			if mode != "" {
				a.Parameters = json.RawMessage(`{"mode":"` + mode + `"}`)
			}
		})
		result := puts["/objects/optimize"]
		if fails != 0 || len(puts) != 1 || result.contentType != "application/pdf" || len(result.body) >= len(src) {
			t.Fatalf("mode=%q fails=%d puts=%d size=%d", mode, fails, len(puts), len(result.body))
		}
		out := fixtureFile(t, result.body)
		pdfProbe(t, "qpdf", "--check", out)
		pages := pdfProbe(t, "qpdf", "--show-npages", out)
		if string(bytes.TrimSpace(pages)) != "2" || !bytes.Equal(text, pdfProbe(t, "pdftotext", out, "-")) {
			t.Fatal("changed page count or text")
		}
		if mode != "lossy" {
			if !bytes.Equal(render(out), original) {
				t.Fatal("changed lossless render")
			}
			lossless = result.body
		} else if len(result.body) >= len(lossless) || !bytes.Contains(result.body, []byte("/DCTDecode")) {
			t.Fatal("lossy mode did not compress the image")
		}
		t.Logf("mode=%q: %d -> %d bytes", mode, len(src), len(result.body))
	}
}

func TestOptimizeRejectedAssignments(t *testing.T) {
	src := optimizationFixture(false)
	in := fixtureFile(t, src)
	signed := pdfProbe(t, "qpdf", "--object-streams=generate", fixtureFile(t, optimizationFixture(true)), "-")
	encrypted := pdfProbe(t, "qpdf", "--encrypt", "", "test-owner", "256", "--", in, "-")
	locked := pdfProbe(t, "qpdf", "--encrypt", "test-user", "test-owner", "256", "--", in, "-")
	for name, data := range map[string][]byte{
		"signed": signed, "escaped": optimizationFixture(true), "encrypted": encrypted, "locked": locked,
		"broken": []byte("%PDF-1.5\ninvalid"),
		"limit":  src, "timeout": src, "quality": src, "duplicate": src,
	} {
		t.Run(name, func(t *testing.T) {
			fails, puts := runDocumentAssignment(t, data, "pdf", "pdf", optimizeOp, func(c *protocolClient, a *assignmentJSON) {
				switch name {
				case "limit":
					a.Limits.MaxOutputBytes = 32
				case "timeout":
					c.engineLimit = time.Nanosecond
				case "quality":
					a.Parameters = json.RawMessage(`{"quality":80}`)
				case "duplicate":
					a.Inputs = append(a.Inputs, a.Inputs[0])
				}
			})
			if fails != 1 || len(puts) != 0 {
				t.Fatalf("fails=%d puts=%d", fails, len(puts))
			}
		})
	}
}
