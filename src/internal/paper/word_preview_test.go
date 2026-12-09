package paper

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"
)

func TestWordPreviewIncludesOnlyLocalRasterPictures(t *testing.T) {
	var pix bytes.Buffer
	if err := png.Encode(&pix, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var doc bytes.Buffer
	w := zip.NewWriter(&doc)
	parts := map[string]string{
		"word/document.xml": `<w:document xmlns:w="` + wordNamespace + `"><w:body><w:p><w:r><w:t>Paper</w:t></w:r></w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships>
		   <Relationship Id="pic" Type="sample/image" Target="media/figure.png"/>
		   <Relationship Id="external" Type="sample/image" Target="media/figure.png" TargetMode="External"/>
		   <Relationship Id="vector" Type="sample/image" Target="media/figure.svg"/>
		   <Relationship Id="other-part" Type="sample/image" Target="../outside.png"/>
		</Relationships>`,
		"word/media/figure.png": pix.String(),
		"word/media/figure.svg": "<svg/>",
		"outside.png":           pix.String(),
	}
	for name, data := range parts {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	body, preview, err := readWord(io.NewSectionReader(bytes.NewReader(doc.Bytes()), 0, int64(doc.Len())))
	if err != nil || body != "Paper" || preview == nil || !strings.Contains(preview.Document, "<w:p>") {
		t.Fatalf("missing Word text/preview, %v", err)
	}
	if len(preview.Images) != 1 || preview.Images["pic"].Type != "image/png" || !bytes.Equal(preview.Images["pic"].Data, pix.Bytes()) {
		t.Error("expected only the embedded PNG")
	}
}
