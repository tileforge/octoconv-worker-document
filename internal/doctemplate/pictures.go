package doctemplate

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"path"
	"strconv"

	"github.com/beevik/etree"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	packageRel = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeRel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

func (j *job) picture(nodes []*etree.Element, s scope, part string, cmd []string) error {
	if len(cmd) < 2 || len(cmd) > 3 || len(nodes) == 0 {
		return errTag
	}
	data, err := s.lookup(cmd[1])
	if err != nil {
		return err
	}
	value, ok := data.(string)
	if !ok || value == "" || len(value) > 1024 {
		return errValue
	}
	width := 180
	if cmd[0] == "qr" {
		width = 96
	}
	if len(cmd) == 3 {
		width, err = strconv.Atoi(cmd[2])
		if err != nil || width < 32 || width > 600 {
			return errTag
		}
	}
	j.serial++
	if j.serial > 128 {
		return errLimit
	}
	media, err := j.mediaPath(cmd[0], value)
	if err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(j.files["word/"+media]))
	if err != nil {
		return errValue
	}
	cx := int64(width) * 9525
	cy := max(1, cx*int64(cfg.Height)/int64(cfg.Width))
	if cy > 600*9525 {
		return errLimit
	}
	id, err := j.relate(part, media)
	if err != nil {
		return err
	}
	xml := etree.NewDocument()
	if err := xml.ReadFromString(fmt.Sprintf(drawing, cx, cy, j.serial+100000, id)); err != nil {
		return err
	}
	run := nodes[0].Parent()
	if !word(run, "r") {
		return errTag
	}
	run.InsertChild(nodes[0], xml.Root())
	for _, node := range nodes {
		node.SetText("")
	}
	return nil
}

func (j *job) mediaPath(kind, value string) (string, error) {
	key := kind + ":" + value
	if media := j.media[key]; media != "" {
		return media, nil
	}
	var data []byte
	if kind == "qr" {
		code, err := qrcode.Encode(value, qrcode.Medium, 384)
		if err != nil {
			return "", errValue
		}
		data = code
	} else {
		src, ok := j.images[value]
		if !ok || len(src) > MaxImage {
			return "", errValue
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(src))
		if err != nil || (format != "png" && format != "jpeg") {
			return "", errValue
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000000/cfg.Height {
			return "", errLimit
		}
		decoded, _, err := image.Decode(bytes.NewReader(src))
		if err != nil {
			return "", errValue
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, decoded); err != nil {
			return "", err
		}
		data = buf.Bytes()
	}
	j.mediaLeft -= len(data)
	if j.mediaLeft < 0 {
		return "", errLimit
	}
	name := "media/octoconv-" + strconv.Itoa(j.serial) + ".png"
	if _, exists := j.files["word/"+name]; exists {
		return "", errPackage
	}
	j.files["word/"+name] = data
	j.media[key] = name
	types := etree.NewDocument()
	if err := types.ReadFromBytes(j.files["[Content_Types].xml"]); err != nil || types.Root() == nil {
		return "", errPackage
	}
	if types.Root().NamespaceURI() != "http://schemas.openxmlformats.org/package/2006/content-types" {
		return "", errPackage
	}
	override := types.Root().CreateElement("Override")
	override.Space = types.Root().Space
	override.CreateAttr("PartName", "/word/"+name)
	override.CreateAttr("ContentType", "image/png")
	var err error
	j.files["[Content_Types].xml"], err = types.WriteToBytes()
	return name, err
}

func (j *job) relate(part, media string) (string, error) {
	relPath := path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
	doc := etree.NewDocument()
	if raw, ok := j.files[relPath]; ok {
		if err := doc.ReadFromBytes(raw); err != nil || doc.Root() == nil {
			return "", errPackage
		}
	} else {
		doc.CreateElement("Relationships").CreateAttr("xmlns", packageRel)
	}
	id := "ocImage" + strconv.Itoa(j.serial)
	for _, rel := range doc.Root().ChildElements() {
		if rel.SelectAttrValue("Id", "") == id {
			return "", errPackage
		}
	}
	if doc.Root().NamespaceURI() != packageRel {
		return "", errPackage
	}
	rel := doc.Root().CreateElement("Relationship")
	rel.Space = doc.Root().Space
	rel.CreateAttr("Id", id)
	rel.CreateAttr("Type", officeRel+"/image")
	rel.CreateAttr("Target", media)
	var err error
	j.files[relPath], err = doc.WriteToBytes()
	return id, err
}

// Only generated integer dimensions and IDs are interpolated here. The
// entire drawing is inline and does not load external resources.
const drawing = `<w:drawing xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
 <wp:inline><wp:extent cx="%[1]d" cy="%[2]d"/>
 <wp:docPr id="%[3]d" name="Image %[3]d"/>
 <a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">
 <pic:pic><pic:nvPicPr><pic:cNvPr id="0" name="Image %[3]d"/><pic:cNvPicPr/></pic:nvPicPr>
 <pic:blipFill><a:blip r:embed="%[4]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>
 <pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm>
 <a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>
 </a:graphicData></a:graphic></wp:inline></w:drawing>`
