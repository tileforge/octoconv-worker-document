package doctemplate

import (
	"regexp"
	"strings"
	"testing"
)

func TestXMLPackageBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		extra      map[string]string
		ok         bool
	}{
		{name: "split instruction", body: `<w:p><w:r><w:instrText>PA<![CDATA[GE]]> \* MERGEFORMAT</w:instrText></w:r></w:p>`, ok: true},
		{name: "split field runs", body: `<w:p><w:r><w:fldChar w:fldCharType="begin"/><w:instrText>PA</w:instrText><w:instrText>GE</w:instrText><w:fldChar w:fldCharType="end"/></w:r></w:p>`, ok: true},
		{name: "unsupported field", body: `<w:p><w:r><w:instrText>INCLUDETEXT</w:instrText></w:r></w:p>`},
		{name: "multiple roots", extra: map[string]string{"word/comments.xml": "<a/><b/>"}},
		{name: "leading text", extra: map[string]string{"word/comments.xml": "not xml<a/>"}},
		{name: "missing root", extra: map[string]string{"word/comments.xml": "<!-- empty -->"}},
		{name: "wrong root", extra: map[string]string{"word/document.xml": `<w:p xmlns:w="` + wordNS + `"/>`}},
		{name: "alternate main document", extra: map[string]string{
			"_rels/.rels":    `<Relationships xmlns="` + packageRel + `"><Relationship Type="` + officeRel + `/officeDocument" Target="word/extra.bin"/></Relationships>`,
			"word/extra.bin": `<doc/>`,
		}},
		{name: "renamed XML", extra: map[string]string{
			"[Content_Types].xml": `<Types xmlns="` + contentNS + `"><Override PartName="/word/document.xml" ContentType="` + mainType + `"/><Default Extension="bin" ContentType="application/xml"/></Types>`,
			"word/extra.bin":      "<doc/>",
		}},
		{name: "text box marker", body: `<w:p><w:r><w:drawing><w:txbxContent>` + p("{{#if x}}") + `</w:txbxContent></w:drawing></w:r></w:p>` + p("{{/if}}")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := buildDoc(t, tc.body, tc.extra)
			_, err := Render(t.Context(), doc, []byte(`{"x":true}`), nil)
			if (err == nil) != tc.ok {
				t.Fatalf("valid %t: %v", tc.ok, err)
			}
		})
	}
}

func TestExistingAndRepeatedDrawingIDs(t *testing.T) {
	t.Parallel()
	image := func(id string) string {
		return `<w:p><w:r><w:drawing><wp:inline xmlns:wp="` + wordDrawing + `"><wp:docPr id="` + id + `"/></wp:inline></w:drawing></w:r></w:p>`
	}
	body := image("100001") + image("1") + p("{{ qr number }}") +
		"<w:tbl><w:tr><w:tc>" + p("{{#each items}}") + image("42") + p("{{/each}}") + "</w:tc></w:tr></w:tbl>"
	out, err := Render(t.Context(), buildDoc(t, body, nil), []byte(`{"number":"Q","items":[{},{}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	doc := files(t, out)["word/document.xml"]
	matches := regexp.MustCompile(`wp:docPr id="([0-9]+)"`).FindAllStringSubmatch(doc, -1)
	if len(matches) != 5 {
		t.Fatalf("drawing count %d", len(matches))
	}
	ids := map[string]bool{}
	for _, m := range matches {
		if ids[m[1]] {
			t.Fatalf("duplicate drawing %s", m[1])
		}
		ids[m[1]] = true
	}
}

func TestKeepInlineLogoAndEmptyConditionalCell(t *testing.T) {
	t.Parallel()
	body := `<w:p><w:r><w:drawing/></w:r><w:r><w:t>{{name}}</w:t></w:r></w:p>` +
		"<w:tbl><w:tr><w:tc>" + p("{{#if express}}") + p("Express") + p("{{/if}}") + "</w:tc></w:tr></w:tbl>"
	doc, err := Render(t.Context(), buildDoc(t, body, nil), []byte(`{"name":"Example","express":false}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	output := files(t, doc)["word/document.xml"]
	for _, want := range []string{"<w:drawing/>", "<w:t>Example</w:t>", "<w:tc><w:p/></w:tc>"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %s: %s", want, output)
		}
	}
}
