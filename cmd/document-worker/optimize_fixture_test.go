//go:build integration && linux

package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Two pages share a synthetic RGB image, vector path and searchable text.
// The font's resource name resembles a signature key but is legal in an
// unsigned PDF. The optional signature dictionary uses escaped PDF names.
func optimizationFixture(signed bool) []byte {
	pixels := make([]byte, 320*320*3)
	gen := rand.New(rand.NewPCG(1, 2))
	for i := range pixels {
		pixels[i] = byte(gen.Uint32())
	}
	content := "q 180 0 0 180 10 10 cm /I Do Q\n0 1 0 rg 10 195 70 5 re f\nBT /ByteRange 18 Tf 10 230 Td (Searchable) Tj ET\n"
	page := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 210 260] /Resources << /Font << /ByteRange 5 0 R >> /XObject << /I 6 0 R >> >> /Contents 7 0 R >>"
	catalog := "<< /Type /Catalog /Pages 2 0 R "
	if signed {
		catalog += "/AcroForm << /Fields [8 0 R] >>"
	}
	objects := []string{
		catalog + " >>", "<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>", page, page,
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 320 /Height 320 /BitsPerComponent 8 /ColorSpace /DeviceRGB /Length %d >>\nstream\n%s\nendstream", len(pixels), pixels),
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content),
	}
	if signed {
		objects = append(objects, "<< /FT /Sig /T (Signed) /V 9 0 R >>",
			"<< /Type /S#69g /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /Byte#52ange [0 10 30 10] /Contents <00112233> >>")
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.5\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return pdf.Bytes()
}

func fixtureFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.pdf")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func pdfProbe(t *testing.T, tool string, args ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), tool, args...).Output()
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return out
}
