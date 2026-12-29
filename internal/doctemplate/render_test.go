package doctemplate

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/beevik/etree"
)

func buildDoc(t *testing.T, body string, extras map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	parts := map[string]string{
		"word/document.xml":   `<w:document xmlns:w="` + wordNS + `"><w:body>` + body + `</w:body></w:document>`,
		"[Content_Types].xml": `<Types xmlns="` + contentNS + `"><Override PartName="/word/document.xml" ContentType="` + mainType + `"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="` + packageRel + `"><Relationship Id="rId1" Type="` + officeRel + `/officeDocument" Target="word/document.xml"/></Relationships>`,
	}
	for k, v := range extras {
		parts[k] = v
	}
	for k, v := range parts {
		file, err := z.Create(k)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(file, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func p(text string) string { return "<w:p><w:r><w:t>" + text + "</w:t></w:r></w:p>" }

func files(t *testing.T, out []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		result[f.Name] = string(data)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			if err = etree.NewDocument().ReadFromBytes(data); err != nil {
				t.Fatalf("%s invalid: %v", f.Name, err)
			}
		}
	}
	return result
}

func TestRender(t *testing.T) {
	t.Parallel()
	body := `<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>A {{ cus</w:t></w:r><w:r><w:t>tomer }} • {{id}}!</w:t></w:r></w:p>` +
		p("{{#if ship}}") + p("{{missing}}") + p("{{else}}") + p("Pickup") + p("{{/if}}") +
		"<w:tbl><w:tr><w:tc>" + p("{{#each parts}}{{name}}") + "</w:tc><w:tc>" + p("{{amount|currency:EUR}} {{root.id}}{{/each}}") + "</w:tc></w:tr></w:tbl>"
	doc := buildDoc(t, body, map[string]string{"word/header1.xml": `<w:hdr xmlns:w="` + wordNS + `">` + p("{{id}}") + "</w:hdr>"})
	raw := []byte(`{"customer":"A & <B>{{id}}","id":123456789012345678,"ship":false,"parts":[{"name":"first","amount":1234.555},{"name":"last","amount":0}]}`)
	out, err := Render(t.Context(), doc, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := files(t, out)
	xml := data["word/document.xml"]
	for _, want := range []string{"<w:b", "A A &amp; &lt;B&gt;{{id}}", "123456789012345678!", "Pickup", "1\u00a0234,56\u00a0EUR", "0,00\u00a0EUR"} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %q in %s", want, xml)
		}
	}
	if strings.Contains(xml, "missing") || strings.Count(xml, "<w:tr>") != 2 || strings.Index(xml, "first") >= strings.Index(xml, "last") {
		t.Fatal(xml)
	}
	if !strings.Contains(data["word/header1.xml"], "123456789012345678") {
		t.Fatal("header")
	}
}

func TestPictureAndQR(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		t.Fatal(err)
	}
	doc := buildDoc(t, p("{{image part 100}}")+p("{{qr id}}"), nil)
	out, err := Render(t.Context(), doc, []byte(`{"part":"sample.png","id":"hello"}`), map[string][]byte{"sample.png": b.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	data := files(t, out)
	for _, part := range []string{"word/document.xml", "word/_rels/document.xml.rels"} {
		for _, id := range []string{"ocImage1", "ocImage2"} {
			if !strings.Contains(data[part], id) {
				t.Fatalf("%s missing %s", part, id)
			}
		}
	}
	if !strings.Contains(data["word/document.xml"], `cy="476250"`) {
		t.Fatal("lost aspect ratio")
	}
	for i := 1; i <= 2; i++ {
		img := data[fmt.Sprintf("word/media/octoconv-%d.png", i)]
		if _, err := png.Decode(strings.NewReader(img)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectedInputs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body, data string
		extra            map[string]string
	}{
		{name: "missing key", body: p("{{unknown}}"), data: "{}"},
		{name: "duplicate", body: p("{{x}}"), data: `{"x":1,"x":2}`},
		{name: "array root", body: p("{{id}}"), data: "[]"},
		{name: "code", body: p("{{ call() }}"), data: "{}"},
		{name: "unclosed", body: p("{{#if yes}}"), data: `{"yes":true}`},
		{name: "invalid decimal", body: p("{{x|number:9}}"), data: `{"x":12}`},
		{name: "external image", body: p("{{image link}}"), data: `{"link":"https://example.org/pic"}`},
		{name: "remote relationship", body: p("safe"), data: "{}", extra: map[string]string{"word/_rels/document.xml.rels": `<Relationships><Relationship TargetMode="External"/></Relationships>`}},
		{name: "macro", body: p("safe"), data: "{}", extra: map[string]string{"word/vbaProject.bin": "test"}},
		{name: "traversal", body: p("safe"), data: "{}", extra: map[string]string{"../test": "x"}},
		{name: "too many rows", body: "<w:tbl><w:tr><w:tc>" + p("{{#each parts}}x{{/each}}") + "</w:tc></w:tr></w:tbl>", data: `{"parts":[` + strings.Repeat("{},", 1000) + "{}]}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Render(t.Context(), buildDoc(t, tc.body, tc.extra), []byte(tc.data), nil); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Render(ctx, buildDoc(t, p("x"), nil), []byte("{}"), nil); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestPicturePartNamespaces(t *testing.T) {
	t.Parallel()
	const contentTypes = "http://schemas.openxmlformats.org/package/2006/content-types"
	doc := buildDoc(t, p("{{qr id}}"), map[string]string{
		"[Content_Types].xml":          `<ct:Types xmlns:ct="` + contentTypes + `"><ct:Override PartName="/word/document.xml" ContentType="` + mainType + `"/></ct:Types>`,
		"word/_rels/document.xml.rels": `<rel:Relationships xmlns:rel="` + packageRel + `"/>`,
	})
	out, err := Render(t.Context(), doc, []byte(`{"id":"test"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	parts := files(t, out)
	for file, ns := range map[string]string{
		"[Content_Types].xml":          contentTypes,
		"word/_rels/document.xml.rels": packageRel,
	} {
		xml := etree.NewDocument()
		if err = xml.ReadFromString(parts[file]); err != nil {
			t.Fatal(err)
		}
		if got := xml.Root().ChildElements()[len(xml.Root().ChildElements())-1].NamespaceURI(); got != ns {
			t.Fatalf("%s namespace %q", file, got)
		}
	}
}
