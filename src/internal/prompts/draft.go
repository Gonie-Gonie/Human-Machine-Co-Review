package prompts

import (
	"encoding/json"
	"fmt"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

// DraftInput contains only the accepted findings, organized by the reviewer.
type DraftInput struct {
	Overall string       `json:"overall"`
	Major   []DraftGroup `json:"major"`
	Minor   []DraftGroup `json:"minor"`
}

// Keep the optional input memo distinct from the mandatory output assessment.
// The Wails input fields above remain unchanged.
type draftRequestData struct {
	OverallMemo         string       `json:"overallMemo"`
	MajorGroups         []DraftGroup `json:"majorGroups"`
	MinorGroups         []DraftGroup `json:"minorGroups"`
	PersonalInstruction string       `json:"personalInstruction,omitempty"`
	OutputLanguage      string       `json:"outputLanguage"`
}

type DraftGroup struct {
	Items   []DraftItem `json:"items"`
	Comment string      `json:"comment"`
}

type DraftItem struct {
	Finding Finding `json:"finding"`
	Memo    string  `json:"memo"`
}

type DraftResult struct {
	Text    string `json:"text"`
	Warning string `json:"warning,omitempty"`
}

// DraftRequest passes the reviewer's arrangement and every memo in their
// original order. The manuscript itself is not sent a second time.
func DraftRequest(input DraftInput, preferences ...string) (system, user string, err error) {
	if loadErr != nil {
		return "", "", loadErr
	}
	if len(input.Major)+len(input.Minor) == 0 {
		return "", "", fmt.Errorf("작성할 수락 의견이 없습니다.")
	}
	personalInstruction, outputLanguage, err := requestPreferences(preferences, DefaultDraftLanguage, "Predominant language of the accepted review findings")
	if err != nil {
		return "", "", err
	}
	for _, groups := range [][]DraftGroup{input.Major, input.Minor} {
		for _, group := range groups {
			if len(group.Items) == 0 {
				return "", "", fmt.Errorf("작성할 의견이 없는 그룹이 있습니다.")
			}
			for _, item := range group.Items {
				finding := item.Finding
				if !nonempty(finding.Title, finding.Current, finding.Evaluation, finding.Revision) {
					return "", "", fmt.Errorf("수락 의견의 정보가 비어 있습니다.")
				}
			}
		}
	}
	if input.Major == nil {
		input.Major = []DraftGroup{}
	}
	if input.Minor == nil {
		input.Minor = []DraftGroup{}
	}
	payload, err := json.Marshal(draftRequestData{
		OverallMemo:         input.Overall,
		MajorGroups:         input.Major,
		MinorGroups:         input.Minor,
		PersonalInstruction: personalInstruction,
		OutputLanguage:      outputLanguage,
	})
	if err != nil {
		return "", "", fmt.Errorf("작성 요청을 구성할 수 없습니다.")
	}
	if len(payload) > paper.MaxTextBytes {
		return "", "", fmt.Errorf("작성할 내용이 너무 깁니다.")
	}
	instruction, _ := embedded.general.lookup("작성 지시")
	if personalInstruction != "" {
		personalGuidance, _ := embedded.general.lookup("개인 작성 지시")
		instruction += "\n" + personalGuidance
	}
	return instruction, string(payload), nil
}
