package prompts

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

// Segment identifies a contiguous portion of the manuscript's displayed text.
type Segment struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type ReviewResult struct {
	Summary ReviewSummary `json:"summary"`
	Groups  []ResultGroup `json:"groups"`
	Warning string        `json:"warning,omitempty"`
	Raw     string        `json:"raw,omitempty"`
}

type ReviewSummary struct {
	Message         string `json:"message"`
	MethodologyData string `json:"methodologyData"`
	Results         string `json:"results"`
}

type ResultGroup struct {
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Findings []Finding `json:"findings"`
}

type Finding struct {
	Title      string      `json:"title"`
	Current    string      `json:"current"`
	Evaluation string      `json:"evaluation"`
	Revision   string      `json:"revision"`
	References []Reference `json:"references"`
}

type Reference struct {
	StartID    string `json:"startId"`
	EndID      string `json:"endId"`
	StartQuote string `json:"startQuote"`
	EndQuote   string `json:"endQuote"`
	Summary    string `json:"summary"`
	Relevance  string `json:"relevance"`
	Resolved   bool   `json:"resolved"` // Computed locally against the submitted manuscript.
}

func ValidateSegments(segments []Segment) error {
	seen := make(map[string]bool, len(segments))
	size := 0
	hasText := false
	for _, segment := range segments {
		if segment.ID == "" || segment.ID != strings.TrimSpace(segment.ID) || seen[segment.ID] {
			return fmt.Errorf("원고 위치 식별자를 확인하세요.")
		}
		seen[segment.ID] = true
		size += len(segment.Text)
		if size > paper.MaxTextBytes {
			return fmt.Errorf("본문이 너무 깁니다. 원고의 범위를 줄이세요.")
		}
		if strings.TrimSpace(segment.Text) != "" {
			hasText = true
		}
	}
	if !hasText {
		return fmt.Errorf("전송할 원고가 비어 있습니다.")
	}
	return nil
}

// ReviewRequest sends the checked criteria and the complete, ordered manuscript.
// JSON keeps passage IDs explicit and retains the exact source text for citations.
func ReviewRequest(segments []Segment, selected Selection, customItems []CustomItem, preferences ...string) (system, user string, err error) {
	if err := ValidateSegments(segments); err != nil {
		return "", "", err
	}
	checked, err := selectedCriteria(selected, customItems)
	if err != nil {
		return "", "", err
	}
	instruction, outputLanguage, err := requestPreferences(preferences, DefaultReviewLanguage, "Predominant language of the manuscript")
	if err != nil {
		return "", "", err
	}
	var guidance strings.Builder
	for _, item := range embedded.general {
		if item.name == "작성 지시" || item.name == "개인 검토 지시" || item.name == "개인 작성 지시" || item.name == "다듬기 지시" || item.name == "공개 진행 안내" {
			continue
		}
		fmt.Fprintf(&guidance, "%s: %s\n", item.name, item.value)
	}
	if instruction != "" {
		personalGuidance, _ := embedded.general.lookup("개인 검토 지시")
		guidance.WriteString(personalGuidance)
	}
	payload, err := json.Marshal(struct {
		Journal             string      `json:"journal"`
		Criteria            []criterion `json:"criteria"`
		Segments            []Segment   `json:"segments"`
		PersonalInstruction string      `json:"personalInstruction,omitempty"`
		OutputLanguage      string      `json:"outputLanguage"`
	}{selected.Journal, checked, segments, instruction, outputLanguage})
	if err != nil {
		return "", "", fmt.Errorf("원고 검토 요청을 구성할 수 없습니다.")
	}
	return strings.TrimSpace(guidance.String()), string(payload), nil
}

type criterionKey struct {
	kind string
	name string
}

// ParseReviewResult checks the model's JSON shape and reorders result groups to
// match the checked criteria. An uncertain citation remains visible with
// Resolved=false, so an invented or ambiguous passage cannot highlight text.
func ParseReviewResult(reply string, segments []Segment, selected Selection, customItems []CustomItem) (ReviewResult, error) {
	var result ReviewResult
	checked, err := selectedCriteria(selected, customItems)
	if err != nil {
		return result, err
	}
	if err := ValidateSegments(segments); err != nil {
		return result, err
	}
	malformed := func(reason string) error {
		return fmt.Errorf("검토 결과 형식 불일치 (%s)", reason)
	}
	if err := json.Unmarshal([]byte(jsonReply(reply)), &result); err != nil {
		return ReviewResult{}, malformed("JSON")
	}
	if !nonempty(result.Summary.Message, result.Summary.MethodologyData, result.Summary.Results) || result.Groups == nil {
		return ReviewResult{}, malformed("요약 또는 검토 항목 누락")
	}
	expected := make(map[criterionKey]int, len(checked))
	for index, item := range checked {
		expected[criterionKey{item.Kind, item.Name}] = index
	}
	if len(result.Groups) != len(expected) {
		return ReviewResult{}, malformed("선택한 검토 항목 수 불일치")
	}
	positions := make(map[string]int, len(segments))
	normalized := make([]string, len(segments))
	for index, segment := range segments {
		positions[segment.ID] = index
		normalized[index] = normalizeText(segment.Text)
	}
	ordered := make([]ResultGroup, len(checked))
	for _, group := range result.Groups {
		key := criterionKey{group.Kind, group.Name}
		index, ok := expected[key]
		if !ok || group.Findings == nil {
			return ReviewResult{}, malformed("검토 항목 이름 또는 결과 목록 불일치")
		}
		delete(expected, key)
		for findingIndex := range group.Findings {
			finding := &group.Findings[findingIndex]
			if !nonempty(finding.Title, finding.Current, finding.Evaluation, finding.Revision) || finding.References == nil {
				return ReviewResult{}, malformed("결과 카드 필수 정보 누락")
			}
			for referenceIndex := range finding.References {
				ref := &finding.References[referenceIndex]
				if !nonempty(ref.Summary, ref.Relevance) {
					return ReviewResult{}, malformed("참고 본문 정보 누락")
				}
				ref.Resolved = resolveReference(*ref, positions, normalized)
			}
		}
		ordered[index] = group
	}
	result.Groups = ordered
	// These fields belong to the app, never to the model's output.
	result.Warning, result.Raw = "", ""
	return result, nil
}

func jsonReply(reply string) string {
	reply = strings.TrimSpace(reply)
	if header, content, found := strings.Cut(reply, "\n"); found && (strings.TrimSpace(header) == "```" || strings.EqualFold(strings.TrimSpace(header), "```json")) {
		if strings.HasSuffix(content, "```") {
			reply = strings.TrimSpace(strings.TrimSuffix(content, "```"))
		}
	}
	return reply
}

func nonempty(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

// Match the renderer's JavaScript whitespace normalization without folding case.
func normalizeText(value string) string {
	return strings.Join(strings.FieldsFunc(value, func(r rune) bool {
		return r != '\u0085' && (unicode.IsSpace(r) || r == '\ufeff')
	}), " ")
}

func uniqueQuote(text, quote string) int {
	if quote == "" {
		return -1
	}
	first := strings.Index(text, quote)
	if first < 0 || strings.Contains(text[first+1:], quote) {
		return -1
	}
	return first
}

func resolveReference(ref Reference, positions map[string]int, texts []string) bool {
	start, startOK := positions[ref.StartID]
	end, endOK := positions[ref.EndID]
	if !startOK || !endOK || start > end {
		return false
	}
	startQuote, endQuote := normalizeText(ref.StartQuote), normalizeText(ref.EndQuote)
	startIndex := uniqueQuote(texts[start], startQuote)
	endIndex := uniqueQuote(texts[end], endQuote)
	if startIndex < 0 || endIndex < 0 {
		return false
	}
	if start != end {
		return true
	}
	return startIndex+len(startQuote) <= endIndex || (startIndex == endIndex && startQuote == endQuote)
}
