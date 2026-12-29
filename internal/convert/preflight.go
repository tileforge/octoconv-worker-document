package convert

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
)

// CheckSandbox exercises the same helpers used for jobs before any session
// opens. A missing engine or failed ruleset must never count as a denial.
func CheckSandbox(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "document-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	probe, err := os.CreateTemp("/var/tmp", "document-outside-")
	if err != nil {
		return err
	}
	defer os.Remove(probe.Name())
	if err := probe.Close(); err != nil {
		return err
	}
	for _, engine := range []string{"soffice", "pdftoppm", "qpdf"} {
		if err := runCommand(ctx, dir, dir, engine, "--check-outside", probe.Name()); err != nil {
			return err
		}
	}
	data, err := sampleODT()
	if err != nil {
		return err
	}
	src, out := filepath.Join(dir, "check.odt"), filepath.Join(dir, "preview.png")
	if err := os.WriteFile(src, data, 0600); err != nil {
		return err
	}
	if err := (DocumentRenderConverter{}).Convert(ctx, src, out, map[string]any{"size": 512}); err != nil {
		return err
	}
	f, err := os.Open(out)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return err
	}
	if pageIsBlank(img) {
		return fmt.Errorf("blank document sandbox check")
	}
	return nil
}

func sampleODT() ([]byte, error) {
	const mime = "application/vnd.oasis.opendocument.text"
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, file := range []struct{ name, body string }{
		{"mimetype", mime},
		{"META-INF/manifest.xml", `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">
<manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>
<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`},
		{"content.xml", `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" office:version="1.3">
<office:body><office:text><text:p>OctoConv document sandbox check</text:p></office:text></office:body>
</office:document-content>`},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err = w.Write([]byte(file.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
