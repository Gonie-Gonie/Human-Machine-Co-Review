package paper

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/giraffesyo/pdf/pdftest"
)

func fixture(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadWord(t *testing.T) {
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	for part, xml := range map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml": `<w:document xmlns:w="` + wordNamespace + `" xmlns:m="` + mathNamespace + `"><w:body>
		  <w:p><w:r><w:t>논문 </w:t></w:r><w:r><w:t>제목</w:t></w:r></w:p>
		  <w:p><w:del><w:r><w:t>삭제한 문장</w:t></w:r></w:del><m:r><m:t>x+y</m:t></m:r></w:p>
		</w:body></w:document>`,
		"word/footnotes.xml": `<w:footnotes xmlns:w="` + wordNamespace + `"><w:footnote w:id="1"><w:p><w:r><w:t>인용 근거</w:t></w:r></w:p></w:footnote></w:footnotes>`,
		"word/comments.xml":  `<w:comments xmlns:w="` + wordNamespace + `"><w:t>비공개 메모</w:t></w:comments>`,
	} {
		file, err := w.Create(part)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(xml)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(fixture(t, "article.DOCX", buffer.Bytes()))
	if err != nil || doc.Preview == nil || doc.Text != "논문 제목\nx+y\n\n각주\n인용 근거" {
		t.Fatalf("unexpected Word document: %v", err)
	}
}

func TestReadPDF(t *testing.T) {
	for _, tt := range []struct{ name, content, want, errorPart string }{
		{"text", "BT /F1 14 Tf 20 700 Td (Research paper) Tj ET", "Research paper", ""},
		{"textless", "", "", "OCR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := pdftest.Build(1, pdftest.Catalog(2), pdftest.Pages(3),
				pdftest.Page(2, 4, "<< /Font << /F1 5 0 R >> >>"),
				pdftest.Stream("", tt.content), pdftest.Helvetica())
			doc, err := Open(fixture(t, "article.pdf", data))
			if err != nil || !bytes.Equal(doc.PDF, data) || doc.Text != tt.want {
				t.Fatalf("unexpected PDF snapshot or extracted text: %v", err)
			}
			if tt.errorPart == "" && doc.TextUnavailable != "" || !strings.Contains(doc.TextUnavailable, tt.errorPart) {
				t.Fatalf("unexpected analysis status: %q", doc.TextUnavailable)
			}
		})
	}
}

func TestReadLaTeX(t *testing.T) {
	const manuscript = `\section{초록}` + "\n" + `\input{appendix}`
	doc, err := Open(fixture(t, "article.tex", []byte("\uFEFF"+manuscript)))
	if err != nil || doc.Text != manuscript {
		t.Fatalf("unexpected LaTeX document: %v", err)
	}
	if _, err := Open(fixture(t, "oversized.tex", bytes.Repeat([]byte("x"), MaxTextBytes+1))); !errors.Is(err, errTextLimit) {
		t.Fatalf("expected limit error, got %v", err)
	}
}

func TestPDFPageLimitRejectsWholeManuscript(t *testing.T) {
	const pages = 301
	kids := make([]int, pages)
	objects := []string{pdftest.Catalog(2), "", pdftest.Stream("", ""), pdftest.Helvetica()}
	for index := range kids {
		kids[index] = len(objects) + 1
		objects = append(objects, pdftest.Page(2, 3, "<< /Font << /F1 4 0 R >> >>"))
	}
	objects[1] = pdftest.Pages(kids...)
	doc, err := Open(fixture(t, "long.pdf", pdftest.Build(1, objects...)))
	if err == nil || !strings.Contains(err.Error(), "300") || doc != nil {
		t.Fatalf("expected page limit, got %v", err)
	}
}

func TestDOCXRejectsOversizedRun(t *testing.T) {
	xml := `<w:r xmlns:w="` + wordNamespace + `"><w:t>12345</w:t></w:r>`
	if text, err := wordText(strings.NewReader(xml), 4); !errors.Is(err, errTextLimit) || text != "" {
		t.Fatalf("expected text limit, got %q, %v", text, err)
	}
}

func TestInvalidFileGuidance(t *testing.T) {
	for _, tt := range []struct{ name, contents, errorPart string }{
		{"draft.doc", "binary", ".docx"},
		{"draft.tex", "\xff\xfe", "UTF-8"},
		{"draft.docx", "not a zip", "Word"},
		{"draft.pdf", "not a PDF", "PDF"},
	} {
		path := fixture(t, tt.name, []byte(tt.contents))
		doc, err := Open(path)
		if err == nil || !strings.Contains(err.Error(), tt.errorPart) || strings.Contains(err.Error(), path) || doc != nil {
			t.Fatalf("%s returned %v", tt.name, err)
		}
	}
}
