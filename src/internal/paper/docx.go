package paper

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

const (
	wordNamespace = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	mathNamespace = "http://schemas.openxmlformats.org/officeDocument/2006/math"
)

var errWord = errors.New("Word 문서를 .docx로 다시 저장하세요.")

func readDOCX(source *io.SectionReader) (string, error) {
	archive, err := zip.NewReader(source, source.Size())
	if err != nil {
		return "", errWord
	}
	// Read only the manuscript and its notes. The package's attachments,
	// comments, macros, and external relationships never need to be opened.
	parts := make(map[string]*zip.File)
	for _, entry := range archive.File {
		switch entry.Name {
		case "word/document.xml", "word/footnotes.xml", "word/endnotes.xml":
			if parts[entry.Name] != nil {
				return "", errWord
			}
			parts[entry.Name] = entry
		}
	}
	if parts["word/document.xml"] == nil {
		return "", errWord
	}

	var output strings.Builder
	remainingXML := int64(16 << 20)
	for _, part := range []struct{ name, heading string }{
		{"word/document.xml", ""},
		{"word/footnotes.xml", "각주"},
		{"word/endnotes.xml", "미주"},
	} {
		entry := parts[part.name]
		if entry == nil {
			continue
		}
		if entry.UncompressedSize64 > uint64(remainingXML) {
			return "", errors.New("Word 본문이 16 MiB를 넘습니다. 문서를 나누어 여세요.")
		}
		file, err := entry.Open()
		if err != nil {
			return "", errWord
		}
		text, err := wordText(io.LimitReader(file, remainingXML+1), MaxTextBytes-output.Len())
		file.Close()
		if err != nil {
			return "", err
		}
		remainingXML -= int64(entry.UncompressedSize64)
		if text == "" {
			continue
		}
		if part.heading != "" {
			text = "\n\n" + part.heading + "\n" + text
		}
		if output.Len()+len(text) > MaxTextBytes {
			return "", errTextLimit
		}
		output.WriteString(text)
	}
	return output.String(), nil
}

func wordText(input io.Reader, limit int) (string, error) {
	var output strings.Builder
	decoder := xml.NewDecoder(input)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return strings.TrimSpace(output.String()), nil
		}
		if err != nil {
			return "", errWord
		}
		switch el := token.(type) {
		case xml.StartElement:
			switch el.Name.Space {
			case wordNamespace, "http://purl.oclc.org/ooxml/wordprocessingml/main":
				switch el.Name.Local {
				case "del", "moveFrom":
					if decoder.Skip() != nil {
						return "", errWord
					}
					continue
				case "tab":
					output.WriteByte('\t')
				case "br", "cr":
					output.WriteByte('\n')
				}
			case mathNamespace, "http://purl.oclc.org/ooxml/officeDocument/math":
			default:
				continue
			}
			if el.Name.Local == "t" {
				var run string
				if decoder.DecodeElement(&run, &el) != nil {
					return "", errWord
				}
				if output.Len()+len(run) > limit {
					return "", errTextLimit
				}
				output.WriteString(run)
			}
		case xml.EndElement:
			if el.Name.Local == "p" && (el.Name.Space == wordNamespace || el.Name.Space == "http://purl.oclc.org/ooxml/wordprocessingml/main") {
				output.WriteByte('\n')
			}
		}
		if output.Len() > limit {
			return "", errTextLimit
		}
	}
}
