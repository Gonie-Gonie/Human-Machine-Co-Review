// Package paper reads the text of a locally selected manuscript.
package paper

import (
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

// Read returns the text of a DOCX, text-layer PDF, or UTF-8 LaTeX source.
func Read(path string) (string, error) {
	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".docx", ".pdf", ".tex":
	case ".doc":
		return "", errors.New("Word에서 .docx로 저장한 뒤 여세요.")
	default:
		return "", errors.New(".docx, .pdf, .tex 파일을 여세요.")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("선택한 파일을 열 수 없습니다.")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("일반 파일을 선택하세요.")
	}
	if info.Size() > maxFileBytes {
		return "", errors.New("파일을 32 MiB 이하로 나누어 여세요.")
	}
	source := io.NewSectionReader(file, 0, info.Size())
	var text string
	switch extension {
	case ".docx":
		text, err = readDOCX(source)
	case ".pdf":
		text, err = readPDF(source)
	case ".tex":
		text, err = readTeX(source)
	}
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("파일에 본문이 없습니다.")
	}
	return text, nil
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
