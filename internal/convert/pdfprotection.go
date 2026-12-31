package convert

import (
	"context"
	"encoding/json"
	"errors"
	"io"
)

var errProtectedPDF = errors.New("protected PDF")
var errInvalidInspection = errors.New("invalid qpdf inspection")

type pdfInspection struct {
	input                *io.LimitedReader
	dec                  *json.Decoder
	unencrypted, objects bool
}

func checkProtection(ctx context.Context, stream io.Reader) error {
	input := &io.LimitedReader{R: stream}
	p := pdfInspection{input: input, dec: json.NewDecoder(input)}
	p.dec.UseNumber()
	if _, err := p.value(ctx, "", 0); err != nil {
		return err
	}
	if _, err := p.token(ctx); err != io.EOF || !p.unencrypted || !p.objects {
		return errInvalidInspection
	}
	return nil
}

// Bound each token, including strings, independently of the document's
// object count. json.Decoder may already hold a prefix from the last read.
func (p *pdfInspection) token(ctx context.Context) (json.Token, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.input.N = 4 << 20
	tok, err := p.dec.Token()
	if p.input.N == 0 {
		return nil, errInvalidInspection
	}
	if s, ok := tok.(string); ok && len(s) > 128 {
		tok = "" // Large metadata strings cannot be inspection keys or names.
	}
	return tok, err
}

func (p *pdfInspection) value(ctx context.Context, parent string, depth int) (json.Token, error) {
	if depth > 128 {
		return nil, errInvalidInspection
	}
	open, err := p.token(ctx)
	if err != nil || (open != json.Delim('{') && open != json.Delim('[')) {
		return open, err
	}
	var byteRange, contents, field, filled bool
	for p.dec.More() {
		var key string
		if open == json.Delim('{') {
			k, err := p.token(ctx)
			if err != nil {
				return nil, err
			}
			key, _ = k.(string)
		}
		v, err := p.value(ctx, key, depth+1)
		if err != nil {
			return nil, err
		}
		switch {
		case depth == 0 && key == "qpdf":
			p.objects = v == json.Delim('[')
		case depth == 1 && parent == "encrypt" && key == "encrypted":
			if v != false {
				return nil, errProtectedPDF
			}
			p.unencrypted = true
		case key == "/Type" && (v == "/Sig" || v == "/DocTimeStamp"),
			key == "/TransformMethod" && v == "/DocMDP",
			parent == "/Perms" && key == "/DocMDP",
			key == "/ByteRange" && v == json.Delim('['):
			return nil, errProtectedPDF
		case key == "/ByteRange":
			byteRange = true
		case key == "/Contents":
			contents = true
		case key == "/FT":
			field = v == "/Sig"
		case key == "/V":
			filled = v != nil
		}
	}
	if (byteRange && contents) || (field && filled) {
		return nil, errProtectedPDF
	}
	_, err = p.token(ctx)
	return open, err
}
