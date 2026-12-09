package prompts

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

type PolishInput struct {
	Text        string             `json:"text"`
	Annotations []PolishAnnotation `json:"annotations"`
	Overall     string             `json:"overall"`
}

// Offsets are the half-open UTF-16 ranges used by the frontend text selection.
type PolishAnnotation struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Quote string `json:"quote"`
	Memo  string `json:"memo"`
}

// utf16ByteOffsets maps each UTF-16 boundary to a UTF-8 byte index. A boundary
// inside a supplementary character's surrogate pair is marked invalid.
func utf16ByteOffsets(text string) []int {
	offsets := make([]int, 0, len(text)+1)
	for index, r := range text {
		offsets = append(offsets, index)
		if r > 0xffff {
			offsets = append(offsets, -1)
		}
	}
	return append(offsets, len(text))
}

func PolishRequest(input PolishInput, preferences ...string) (system, user string, err error) {
	if loadErr != nil {
		return "", "", loadErr
	}
	if !utf8.ValidString(input.Text) || strings.TrimSpace(input.Text) == "" ||
		!utf8.ValidString(input.Overall) || len(input.Text)+len(input.Overall) > paper.MaxTextBytes {
		return "", "", fmt.Errorf("다듬을 리뷰와 종합 메모를 확인하세요.")
	}
	if len(input.Annotations) == 0 && strings.TrimSpace(input.Overall) == "" {
		return "", "", fmt.Errorf("다듬기 지시사항을 입력하세요.")
	}

	instruction, outputLanguage, err := requestPreferences(preferences, DefaultDraftLanguage, "Predominant language of the current review")
	if err != nil {
		return "", "", err
	}
	offsets := utf16ByteOffsets(input.Text)
	size := len(input.Text) + len(input.Overall) + len(instruction)
	for _, note := range input.Annotations {
		size += len(note.Quote) + len(note.Memo)
		if size > paper.MaxTextBytes {
			return "", "", fmt.Errorf("다듬을 내용이 너무 깁니다.")
		}
		if note.Start < 0 || note.End <= note.Start || note.End >= len(offsets) ||
			offsets[note.Start] < 0 || offsets[note.End] < 0 ||
			input.Text[offsets[note.Start]:offsets[note.End]] != note.Quote ||
			!utf8.ValidString(note.Memo) || strings.TrimSpace(note.Memo) == "" {
			return "", "", fmt.Errorf("리뷰에서 선택한 범위와 다듬기 메모를 확인하세요.")
		}
	}
	if input.Annotations == nil {
		input.Annotations = []PolishAnnotation{}
	}
	payload, err := json.Marshal(struct {
		PolishInput
		PersonalInstruction string `json:"personalInstruction,omitempty"`
		OutputLanguage      string `json:"outputLanguage"`
	}{input, instruction, outputLanguage})
	if err != nil {
		return "", "", fmt.Errorf("다듬기 요청을 구성할 수 없습니다.")
	}
	if len(payload) > paper.MaxTextBytes {
		return "", "", fmt.Errorf("다듬을 내용이 너무 깁니다.")
	}
	guidance, _ := embedded.general.lookup("다듬기 지시")
	return guidance, string(payload), nil
}
