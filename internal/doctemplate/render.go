package doctemplate

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/beevik/etree"
)

const wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

var errPackage = errors.New("invalid or unsupported DOCX package")

type job struct {
	ctx                                context.Context
	files                              map[string][]byte
	images                             map[string][]byte
	media                              map[string]string
	serial, nodes, textLeft, mediaLeft int
}

func Render(ctx context.Context, docx, data []byte, images map[string][]byte) ([]byte, error) {
	values, err := dataScope(data)
	if err != nil {
		return nil, err
	}
	j := job{ctx: ctx, files: map[string][]byte{}, images: images, media: map[string]string{}, nodes: 120000, textLeft: 4 << 20, mediaLeft: 32 << 20}
	if err := j.open(docx); err != nil {
		return nil, err
	}
	for _, name := range j.parts() {
		if !wordPart(name) {
			continue
		}
		doc := etree.NewDocument()
		if err := doc.ReadFromBytes(j.files[name]); err != nil || doc.Root() == nil {
			return nil, errPackage
		}
		if doc.Root().NamespaceURI() != wordNS {
			return nil, errPackage
		}
		if err = j.expand(doc.Root(), values, name); err != nil {
			return nil, err
		}
		buf, err := doc.WriteToBytes()
		if err != nil {
			return nil, err
		}
		j.files[name] = buf
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	left := 64 << 20
	for _, name := range j.parts() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		left -= len(j.files[name])
		if left < 0 {
			return nil, errLimit
		}
		dest, err := w.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err = dest.Write(j.files[name]); err != nil {
			return nil, err
		}
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (j *job) parts() []string {
	names := make([]string, 0, len(j.files))
	for name := range j.files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func wordPart(name string) bool {
	if path.Dir(name) != "word" || !strings.HasSuffix(name, ".xml") {
		return false
	}
	base := path.Base(name)
	return base == "document.xml" || strings.HasPrefix(base, "header") || strings.HasPrefix(base, "footer")
}

func (j *job) open(src []byte) error {
	if len(src) > MaxTotal || len(j.images) > MaxImages {
		return errLimit
	}
	z, err := zip.NewReader(bytes.NewReader(src), int64(len(src)))
	if err != nil || len(z.File) > 2048 {
		return errPackage
	}
	left := 32 << 20
	xmlBudget := 6 << 20
	seen := map[string]bool{}
	for _, f := range z.File {
		if err := j.ctx.Err(); err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ToLower(f.Name)
		validName := !path.IsAbs(name) && path.Clean(name) == name && !strings.HasPrefix(name, "../") && !strings.Contains(name, "\\")
		if name == ".." || name == "." || !validName || seen[name] || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(left) {
			return errPackage
		}
		if strings.Contains(name, "vbaproject") || strings.HasPrefix(name, "word/embeddings/") || strings.HasPrefix(name, "word/activex/") {
			return errPackage
		}
		seen[name] = true
		r, err := f.Open()
		if err != nil {
			return errPackage
		}
		data, err := io.ReadAll(io.LimitReader(r, int64(left)+1))
		r.Close()
		if err != nil || len(data) > left {
			return errPackage
		}
		left -= len(data)
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			xmlBudget -= len(data)
			if xmlBudget < 0 {
				return errLimit
			}
			if err := j.validateXML(data); err != nil {
				return err
			}
		}
		j.files[f.Name] = data
	}
	for _, required := range []string{"word/document.xml", "[Content_Types].xml", "_rels/.rels"} {
		if len(j.files[required]) == 0 {
			return errPackage
		}
	}
	return nil
}

// Keep parsing bounded before building or copying trees. External
// relationships, embedded content and active fields are outside v1.
func (j *job) validateXML(data []byte) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	fieldInstruction := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errPackage
		}
		switch v := tok.(type) {
		case xml.Directive:
			return errPackage
		case xml.CharData:
			if fieldInstruction && !passiveField(string(v)) {
				return errPackage
			}
		case xml.StartElement:
			fieldInstruction = v.Name.Local == "instrText"
			depth++
			j.nodes--
			if depth > 96 || j.nodes < 0 || len(v.Attr) > 128 {
				return errLimit
			}
			switch v.Name.Local {
			case "altChunk", "attachedTemplate", "object", "oleObject", "OLEObject", "control", "subDoc":
				return errPackage
			}
			for _, attr := range v.Attr {
				if attr.Name.Local == "instr" && !passiveField(attr.Value) {
					return errPackage
				}
				a := strings.ToLower(attr.Value)
				if attr.Name.Local == "TargetMode" && strings.TrimSpace(a) != "internal" {
					return errPackage
				}
				if attr.Name.Local == "ContentType" && (strings.Contains(a, "macroenabled") || strings.Contains(a, "vba")) {
					return errPackage
				}
			}
		case xml.EndElement:
			fieldInstruction = false
			depth--
		}
	}
	return nil
}

// Preserve common pagination fields. Template substitution never edits a
// Word instruction and refuses active field codes and embedded objects.
func passiveField(code string) bool {
	words := strings.Fields(code)
	if len(words) == 0 {
		return true
	}
	switch strings.ToUpper(words[0]) {
	case "PAGE", "NUMPAGES", "SECTIONPAGES", "DATE", "TIME":
		return true
	default:
		return false
	}
}
