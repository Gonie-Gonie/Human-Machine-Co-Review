package prompts

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLanguageOptionsAndRequests(t *testing.T) {
	seen := map[string]bool{}
	for _, option := range Languages() {
		if seen[option.ID] || option.Name == "" || option.Search == "" || ValidateLanguage(option.ID) != nil {
			t.Fatalf("invalid language option: %+v", option)
		}
		seen[option.ID] = true
	}
	if len(seen) < 40 || !seen["auto"] || !seen["en"] || !seen["ko"] || !seen["zh-Hans"] || !seen["zh-Hant"] {
		t.Fatal("missing common language choices")
	}
	segments := []Segment{{ID: "p1", Text: "The reported temperature was 10 °C."}}
	selected := Selection{Common: []string{Groups()[0].Items[0]}}
	for _, tc := range []struct {
		id, expectedReview, expectedDraft string
	}{
		{"auto", "Predominant language of the manuscript", "Predominant language of the accepted review findings"},
		{"ko", "Korean", "Korean"},
		{"zh-Hant", "Traditional Chinese", "Traditional Chinese"},
		{"ja", "Japanese", "Japanese"},
	} {
		system, user, err := ReviewRequest(segments, selected, nil, "Please write in English.", tc.id)
		if err != nil || !strings.Contains(system, "JSON 키, 그룹 kind와 name") || !strings.Contains(system, "startQuote와 endQuote는 번역하거나 변경하지 않는다") {
			t.Fatalf("review language rules missing: %v", err)
		}
		var reviewPayload struct {
			OutputLanguage string
			Criteria       []criterion
			Segments       []Segment
		}
		if err := json.Unmarshal([]byte(user), &reviewPayload); err != nil ||
			reviewPayload.OutputLanguage != tc.expectedReview ||
			reviewPayload.Criteria[0].Name != selected.Common[0] ||
			reviewPayload.Segments[0] != segments[0] {
			t.Fatalf("review language request changed the source or criterion: %v", err)
		}
		input := DraftInput{Major: []DraftGroup{{Items: []DraftItem{{
			Finding: Finding{Title: "Method", Current: "Measured", Evaluation: "Unclear", Revision: "Clarify"},
		}}}}}
		system, user, err = DraftRequest(input, "Respond in English.", tc.id)
		if err != nil || !strings.Contains(system, "지정된 출력 언어는 개인 지시사항 및 메모의 언어 요청보다 우선한다") {
			t.Fatalf("draft language rules missing: %v", err)
		}
		var draftPayload draftRequestData
		if err := json.Unmarshal([]byte(user), &draftPayload); err != nil || draftPayload.OutputLanguage != tc.expectedDraft {
			t.Fatalf("draft output language not selected: %v", err)
		}
	}
	if system, user, err := ReviewRequest(segments, selected, nil, "", "invalid"); err == nil || system != "" || user != "" {
		t.Fatal("invalid language selection generated a request")
	}
}
