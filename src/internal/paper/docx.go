package paper

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strings"
)

const (
	wordNamespace = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	mathNamespace = "http://schemas.openxmlformats.org/officeDocument/2006/math"
)

var errWord = errors.New("Word 문서를 .docx로 다시 저장하세요.")

// Preview contains local OOXML parts for the read-only manuscript renderer.
// Only allowlisted raster images are transferred, never package URLs.
type Preview struct {
	Document  string             `json:"document"`
	Footnotes string             `json:"footnotes,omitempty"`
	Endnotes  string             `json:"endnotes,omitempty"`
	Images    map[string]Picture `json:"images,omitempty"`
}

type Picture struct {
	Type string `json:"type"`
	Data []byte `json:"data"`
}

func readWord(source *io.SectionReader) (string, *Preview, error) {
	archive, err := zip.NewReader(source, source.Size())
	if err != nil {
		return "", nil, errWord
	}
	parts := make(map[string]*zip.File)
	for _, entry := range archive.File {
		switch {
		case entry.Name == "word/document.xml", entry.Name == "word/footnotes.xml", entry.Name == "word/endnotes.xml",
			entry.Name == "word/_rels/document.xml.rels", strings.HasPrefix(entry.Name, "word/media/"):
			if parts[entry.Name] != nil {
				return "", nil, errWord
			}
			parts[entry.Name] = entry
		}
	}
	if parts["word/document.xml"] == nil {
		return "", nil, errWord
	}

	var output strings.Builder
	remainingXML := int64(16 << 20)
	remainingTags := 240000
	preview := &Preview{}
	for _, part := range []struct {
		name, heading string
		xml           *string
	}{
		{"word/document.xml", "", &preview.Document},
		{"word/footnotes.xml", "각주", &preview.Footnotes},
		{"word/endnotes.xml", "미주", &preview.Endnotes},
	} {
		entry := parts[part.name]
		if entry == nil {
			continue
		}
		if entry.UncompressedSize64 > uint64(remainingXML) {
			return "", nil, errors.New("Word 본문이 16 MiB를 넘습니다. 문서를 나누어 여세요.")
		}
		raw, err := readPart(entry, remainingXML)
		if err != nil {
			return "", nil, errWord
		}
		text, err := wordText(bytes.NewReader(raw), MaxTextBytes-output.Len())
		if err != nil {
			return "", nil, err
		}
		// A long sequence of tiny tags can cost much more in DOM nodes than in
		// compressed bytes. Keep the text view available for such documents.
		remainingTags -= bytes.Count(raw, []byte("<"))
		if remainingTags >= 0 {
			*part.xml = string(raw)
		}
		remainingXML -= int64(len(raw))
		if text == "" {
			continue
		}
		if part.heading != "" {
			text = "\n\n" + part.heading + "\n" + text
		}
		if output.Len()+len(text) > MaxTextBytes {
			return "", nil, errTextLimit
		}
		output.WriteString(text)
	}
	if remainingTags < 0 {
		return output.String(), nil, nil
	}
	preview.Images = wordPictures(parts)
	return output.String(), preview, nil
}

func readPart(entry *zip.File, limit int64) ([]byte, error) {
	if entry == nil || entry.UncompressedSize64 > uint64(limit) {
		return nil, errWord
	}
	f, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errWord
	}
	return b, nil
}

func wordPictures(parts map[string]*zip.File) map[string]Picture {
	var links struct {
		Links []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	raw, err := readPart(parts["word/_rels/document.xml.rels"], 1<<20)
	if err != nil || xml.Unmarshal(raw, &links) != nil {
		return nil
	}
	result := make(map[string]Picture)
	remaining := int64(12 << 20)
	for _, rel := range links.Links {
		if len(result) >= 256 || remaining == 0 {
			break
		}
		if rel.Mode == "External" || !strings.HasSuffix(rel.Type, "/image") || rel.ID == "" {
			continue
		}
		name := path.Join("word", rel.Target)
		if !strings.HasPrefix(name, "word/media/") {
			continue
		}
		raw, err := readPart(parts[name], min(remaining, 6<<20))
		if err != nil {
			continue
		}
		remaining -= int64(len(raw))
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
			continue
		}
		switch format {
		case "png", "jpeg", "gif":
			result[rel.ID] = Picture{Type: "image/" + format, Data: raw}
		}
	}
	return result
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
		case xml.Directive:
			return "", errWord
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
