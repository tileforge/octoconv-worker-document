package doctemplate

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/beevik/etree"
)

const (
	wordDrawing = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	contentNS   = "http://schemas.openxmlformats.org/package/2006/content-types"
	mainType    = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

// Accept a single, canonical Word main part. A renamed XML payload must
// never be copied to the output without going through the XML checks.
func (j *job) validatePackage() error {
	types := etree.NewDocument()
	if err := types.ReadFromBytes(j.files["[Content_Types].xml"]); err != nil {
		return errPackage
	}
	root := types.Root()
	if root == nil || root.Tag != "Types" || root.NamespaceURI() != contentNS {
		return errPackage
	}
	main := false
	for _, e := range root.ChildElements() {
		if e.NamespaceURI() != contentNS {
			return errPackage
		}
		mime := strings.ToLower(strings.TrimSpace(e.SelectAttrValue("ContentType", "")))
		suffix := strings.ToLower(e.SelectAttrValue("Extension", ""))
		name := e.SelectAttrValue("PartName", "")
		switch e.Tag {
		case "Override":
			if !strings.HasPrefix(name, "/") || strings.Contains(name, "%") {
				return errPackage
			}
			if strings.EqualFold(name, "/word/document.xml") || mime == mainType {
				if main || name != "/word/document.xml" || mime != mainType {
					return errPackage
				}
				main = true
			}
			if isXMLType(mime) && !xmlPart(strings.ToLower(name)) {
				return errPackage
			}
		case "Default":
			if suffix == "" || mime == mainType || isXMLType(mime) && !xmlPart("."+suffix) {
				return errPackage
			}
		default:
			return errPackage
		}
	}
	return validateMainRelationship(j.files["_rels/.rels"], main)
}

func xmlPart(name string) bool {
	return strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") || strings.HasSuffix(name, ".vml")
}

func isXMLType(mime string) bool {
	return strings.HasSuffix(mime, "+xml") || strings.HasSuffix(mime, "/xml") || strings.HasSuffix(mime, ".vmldrawing")
}

func validateMainRelationship(raw []byte, main bool) error {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil || !main {
		return errPackage
	}
	root := doc.Root()
	if root == nil || root.Tag != "Relationships" || root.NamespaceURI() != packageRel {
		return errPackage
	}
	count := 0
	for _, e := range root.ChildElements() {
		if e.Tag != "Relationship" || e.NamespaceURI() != packageRel {
			return errPackage
		}
		if !strings.HasSuffix(e.SelectAttrValue("Type", ""), "/officeDocument") {
			continue
		}
		count++
		if strings.TrimPrefix(e.SelectAttrValue("Target", ""), "/") != "word/document.xml" {
			return errPackage
		}
	}
	if count != 1 {
		return errPackage
	}
	return nil
}

func (j *job) reserveDrawing(start xml.StartElement) error {
	if start.Name.Space != wordDrawing || start.Name.Local != "docPr" {
		return nil
	}
	for _, a := range start.Attr {
		if a.Name.Local == "id" && a.Name.Space == "" {
			id, err := strconv.ParseUint(a.Value, 10, 32)
			if err != nil {
				return errPackage
			}
			j.reserved[uint32(id)] = true
			return nil
		}
	}
	return errPackage
}

func (j *job) drawingID() uint32 {
	for {
		j.lastID++
		if !j.reserved[j.lastID] {
			j.reserved[j.lastID] = true
			return j.lastID
		}
	}
}

// Word's document-wide drawing identity differs from a relationship ID.
// Repeated rows share the underlying media, never the drawing identity.
func (j *job) reidentify(e *etree.Element) {
	if e.Tag == "docPr" && e.NamespaceURI() == wordDrawing {
		e.CreateAttr("id", strconv.FormatUint(uint64(j.drawingID()), 10))
	}
	for _, child := range e.ChildElements() {
		j.reidentify(child)
	}
}
