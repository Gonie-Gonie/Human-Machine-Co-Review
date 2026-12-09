// Package paper reads the text of a locally selected manuscript.
package paper

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxFileBytes = 32 << 20
	MaxTextBytes = 1 << 20
)

var errTextLimit = errors.New("본문을 1 MiB 이하로 나누어 여세요.")

type Document struct {
	Text            string
	TextUnavailable string
	Preview         *Preview
	PDF             []byte
}

func Open(path string) (*Document, error) {
	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".docx", ".pdf", ".tex":
	case ".doc":
		return nil, errors.New("Word에서 .docx로 저장한 뒤 여세요.")
	default:
		return nil, errors.New(".docx, .pdf, .tex 파일을 여세요.")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("선택한 파일을 열 수 없습니다.")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("일반 파일을 선택하세요.")
	}
	if info.Size() > maxFileBytes {
		return nil, errors.New("파일을 32 MiB 이하로 나누어 여세요.")
	}
	source := io.NewSectionReader(file, 0, info.Size())
	var doc Document
	switch extension {
	case ".docx":
		doc.Text, doc.Preview, err = readWord(source)
	case ".pdf":
		// The reader and analysis use the same snapshot, even if the original is moved.
		doc.PDF, err = io.ReadAll(source)
		if err != nil || !bytes.Contains(doc.PDF[:min(len(doc.PDF), 1024)], []byte("%PDF-")) {
			return nil, errors.New("PDF 파일을 읽을 수 없습니다.")
		}
		doc.Text, err = readPDF(io.NewSectionReader(bytes.NewReader(doc.PDF), 0, int64(len(doc.PDF))))
		if err != nil && !errors.Is(err, errPDFLocked) && !errors.Is(err, errPageLimit) {
			// A scan, or a PDF the text extractor cannot decode, can still be displayed.
			doc.TextUnavailable = err.Error()
			err = nil
		}
	case ".tex":
		doc.Text, err = readTeX(source)
	}
	if err != nil {
		return nil, err
	}
	doc.Text = strings.TrimSpace(doc.Text)
	if doc.Text == "" && doc.TextUnavailable == "" {
		if doc.Preview == nil {
			return nil, errors.New("파일에 본문이 없습니다.")
		}
		doc.TextUnavailable = "분석할 텍스트가 없습니다."
	}
	return &doc, nil
}

func readTeX(source io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(source, MaxTextBytes+4)) // allow a UTF-8 BOM
	if err != nil {
		return "", errors.New("LaTeX 파일을 읽을 수 없습니다.")
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	if len(text) > MaxTextBytes {
		return "", errTextLimit
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, '\x00') {
		return "", errors.New(".tex 파일을 UTF-8로 저장하세요.")
	}
	return text, nil
}
