package convert

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func inspectionJSON(value string) string {
	return `{"encrypt":{"encrypted":false},"qpdf":[{"jsonversion":2},{"obj:1 0 R":{"value":` + value + `}}]}`
}

func TestPDFProtectionAcrossWrites(t *testing.T) {
	for _, value := range []string{
		`{"/Type":"/Sig"}`, `{"/Type":"/S\u0069g"}`, `{"/Type":"/DocTimeStamp"}`,
		`{"/ByteRange":[0,10,30,10],"/Contents":"b:00"}`, `{"/Contents":"b:00","/ByteRange":"3 0 R"}`,
		`{"/FT":"/Sig","/V":"9 0 R"}`, `{"/Perms":{"/DocMDP":"9 0 R"}}`,
		`{"/Reference":[{"/TransformMethod":"/DocMDP"}]}`,
	} {
		raw := inspectionJSON(value)
		for i := range raw {
			r := io.MultiReader(strings.NewReader(raw[:i]), strings.NewReader(raw[i:]))
			if err := checkProtection(t.Context(), r); !errors.Is(err, errProtectedPDF) {
				t.Fatalf("missed %s split at %d: %v", value, i, err)
			}
		}
	}
}

func TestUnsignedPDFResources(t *testing.T) {
	for _, value := range []string{
		`{"/Resources":{"/Font":{"/ByteRange":"5 0 R","/DocMDP":"6 0 R","/DocTimeStamp":"7 0 R"}},"/Contents":"8 0 R"}`,
		`{"/FT":"/Sig","/V":null}`, `{"/Name":"/DocTimeStamp","/Subject":"u:/ByteRange"}`,
	} {
		r := iotest.OneByteReader(strings.NewReader(inspectionJSON(value)))
		if err := checkProtection(t.Context(), r); err != nil {
			t.Fatalf("unsigned %s: %v", value, err)
		}
	}
}

func TestPDFInspectionFailsClosed(t *testing.T) {
	ok := inspectionJSON("{}")
	for _, raw := range []string{
		"", "null", "{}", "{", ok[:len(ok)-1], ok + "{}", ok + "garbage",
		`{"encrypted":false,"qpdf":[]}`, `{"encrypt":{"encrypted":false}}`,
		strings.Replace(ok, "false", "true", 1), strings.Replace(ok, "false", "null", 1),
		inspectionJSON(`{"a":]}`), inspectionJSON(strings.Repeat("[", 130) + strings.Repeat("]", 130)),
		inspectionJSON(`"` + strings.Repeat("a", 5<<20) + `"`),
	} {
		if err := checkProtection(t.Context(), strings.NewReader(raw)); err == nil {
			t.Fatalf("accepted malformed or protected inspection of %d bytes", len(raw))
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checkProtection(ctx, strings.NewReader(ok)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
