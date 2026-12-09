package prompts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

func TestDraftRequestPreservesGroupedComments(t *testing.T) {
	item := func(title, memo string) DraftItem {
		return DraftItem{
			Finding: Finding{Title: title, Current: "Reported methods", Evaluation: "Unclear", Revision: "Clarify", References: []Reference{}},
			Memo:    memo,
		}
	}
	input := DraftInput{
		Overall: "Reviewer overall memo",
		Major:   []DraftGroup{{Items: []DraftItem{item("First", "first memo"), item("Second", "둘째 메모")}, Comment: "Group memo"}},
		Minor:   []DraftGroup{{Items: []DraftItem{item("Third", "minor memo")}}},
	}
	system, user, err := DraftRequest(input)
	if err != nil {
		t.Fatal(err)
	}
	instruction, _ := embedded.general.lookup("작성 지시")
	if system != instruction || strings.Contains(system, "segments 배열") {
		t.Fatal("draft received analysis instructions")
	}
	var payload draftRequestData
	want := draftRequestData{OverallMemo: input.Overall, MajorGroups: input.Major, MinorGroups: input.Minor, OutputLanguage: "English"}
	if err := json.Unmarshal([]byte(user), &payload); err != nil || !reflect.DeepEqual(payload, want) {
		t.Fatalf("payload=%+v, err=%v", payload, err)
	}
	input.Major = nil
	_, user, err = DraftRequest(input)
	if err != nil || !strings.Contains(user, `"majorGroups":[]`) {
		t.Fatalf("empty section should be an array, got %q, %v", user, err)
	}
	for _, invalid := range []DraftInput{
		{},
		{Major: []DraftGroup{{}}},
		{Minor: []DraftGroup{{Items: []DraftItem{{}}}}},
		{Overall: strings.Repeat("x", paper.MaxTextBytes), Minor: input.Minor},
	} {
		if system, user, err := DraftRequest(invalid); err == nil || system != "" || user != "" {
			t.Fatal("invalid draft produced an outbound message")
		}
	}
}

func TestDraftRequestPlainEnglishWithBlankOverallMemo(t *testing.T) {
	input := DraftInput{Major: []DraftGroup{{Items: []DraftItem{{
		Finding: Finding{Title: "방법", Current: "측정 결과", Evaluation: "불충분", Revision: "설명 추가"},
	}}}}}
	system, user, err := DraftRequest(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, instruction := range []string{
		"outputLanguage에 지정된 언어로 작성한다",
		"지정된 출력 언어는 개인 지시사항 및 메모의 언어 요청보다 우선한다",
		"비어 있어도 수락한 의견을 종합하여 구체적인 총평을 반드시 작성한다",
		"일반 텍스트로 반환한다",
		"Overall assessment", "Major comments", "Minor comments",
		"의견이 없는 분류는 생략한다",
		"Minor comments의 각 항목은 일반적인 주요 검토 의견의 약 절반 분량",
		"1~2개의 짧은 문장",
		"JSON, 코드 펜스, Markdown 문법",
	} {
		if !strings.Contains(system, instruction) {
			t.Errorf("draft instructions omit %q", instruction)
		}
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(user), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 4 || string(payload["outputLanguage"]) != `"English"` || string(payload["overallMemo"]) != `""` || string(payload["minorGroups"]) != "[]" || len(payload["majorGroups"]) == 0 {
		t.Fatalf("unexpected drafting payload: %s", user)
	}
}
