package paper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/giraffesyo/pdf"
)

var (
	errPDFLocked = errors.New("잠금을 해제한 PDF를 여세요.")
	errPageLimit = errors.New("PDF를 300쪽 이하로 나누어 여세요.")
)

func readPDF(source *io.SectionReader) (string, error) {
	const pageLimit = 300
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	opts := pdf.Options{
		Pages:       []pdf.PageRange{{First: 1, Last: pageLimit}},
		Concurrency: 1,
		Strict:      true,
		Limits: pdf.Limits{
			MaxStreamBytes:      8 << 20,
			MaxGlyphsPerPage:    32768,
			MaxOperatorsPerPage: 150000,
		},
	}
	var output strings.Builder
	hasText := false
	doc, err := pdf.ExtractPages(ctx, source, source.Size(), opts, func(page pdf.Page) error {
		text := strings.TrimSpace(page.Text())
		if text != "" {
			hasText = true
		} else if page.ImageCount > 0 {
			text = fmt.Sprintf("[%d쪽 이미지]", page.Number)
		} else {
			return nil
		}
		if output.Len() > 0 {
			output.WriteString("\n\n")
		}
		if output.Len()+len(text) > MaxTextBytes {
			return errTextLimit
		}
		output.WriteString(text)
		return nil
	})
	switch {
	case errors.Is(err, errTextLimit):
		return "", errTextLimit
	case errors.Is(err, pdf.ErrPasswordRequired):
		return "", errPDFLocked
	case errors.Is(err, context.DeadlineExceeded):
		return "", errors.New("읽기 시간 초과. PDF를 나누어 여세요.")
	case err != nil:
		return "", errors.New("분석할 텍스트를 추출할 수 없습니다.")
	case doc.PageCount > pageLimit:
		return "", errPageLimit
	case !hasText:
		return "", errors.New("텍스트가 없습니다. OCR을 적용한 PDF를 여세요.")
	}
	return output.String(), nil
}
