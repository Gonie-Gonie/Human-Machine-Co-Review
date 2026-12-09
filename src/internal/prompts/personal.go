package prompts

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const MaxPersonalInstructionBytes = 16 << 10

// NormalizePersonalInstruction bounds the size of the saved preference and
// validates it before the settings record or an API request is created.
func NormalizePersonalInstruction(instruction string) (string, error) {
	if !utf8.ValidString(instruction) || len(instruction) > MaxPersonalInstructionBytes {
		return "", fmt.Errorf("개인 지시사항은 UTF-8 기준 16KB 이내로 입력하세요.")
	}
	return strings.TrimSpace(instruction), nil
}

// Existing callers may supply a personal instruction as their single optional
// argument. The second optional argument selects the output language by ID.
func requestPreferences(values []string, defaultID, automaticLanguage string) (instruction, outputLanguage string, err error) {
	if len(values) > 2 {
		return "", "", fmt.Errorf("개인 지시사항과 출력 언어를 확인하세요.")
	}
	if len(values) >= 1 {
		instruction, err = NormalizePersonalInstruction(values[0])
		if err != nil {
			return "", "", err
		}
	}
	id := defaultID
	if len(values) == 2 {
		id = values[1]
	}
	language, ok := languageByID(id)
	if !ok {
		return "", "", fmt.Errorf("지원되는 출력 언어를 선택하세요.")
	}
	outputLanguage = language.promptName
	if id == "auto" {
		outputLanguage = automaticLanguage
	}
	return instruction, outputLanguage, nil
}
