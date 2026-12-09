package prompts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

func TestPolishRequest(t *testing.T) {
	input := PolishInput{
		Text: "열⚡🌡️A열",
		Annotations: []PolishAnnotation{
			{Start: 2, End: 4, Quote: "🌡", Memo: "Revise symbol."},
			{Start: 6, End: 7, Quote: "열", Memo: "Clarify the repeated term."},
		},
		Overall: "Use a concise tone.",
	}
	system, user, err := PolishRequest(input, "Use SI units.", "ko")
	if err != nil {
		t.Fatal(err)
	}
	guidance, _ := embedded.general.lookup("다듬기 지시")
	if system != guidance || !strings.Contains(system, "outputLanguage") || !strings.Contains(system, "Minor comments") {
		t.Fatal("expected separate language-aware polishing guidance")
	}
	var payload struct {
		PolishInput
		OutputLanguage, PersonalInstruction string
	}
	if err := json.Unmarshal([]byte(user), &payload); err != nil || !reflect.DeepEqual(payload.PolishInput, input) ||
		payload.OutputLanguage != "Korean" || payload.PersonalInstruction != "Use SI units." {
		t.Fatalf("invalid polish payload: %v", err)
	}
	_, user, err = PolishRequest(PolishInput{Text: "Overall assessment", Overall: "Make it concise."})
	if err != nil || !strings.Contains(user, `"annotations":[]`) {
		t.Fatalf("overall-only request failed: %q, %v", user, err)
	}
	for _, invalid := range []PolishInput{
		{},
		{Text: "abc", Overall: " "},
		{Text: "🌡", Annotations: []PolishAnnotation{{0, 1, "🌡", "Split surrogate"}}},
		{Text: "abc", Annotations: []PolishAnnotation{{1, 2, "x", "Wrong quote"}}},
		{Text: "abc", Annotations: []PolishAnnotation{{-1, 2, "ab", "Negative"}}},
		{Text: "abc", Annotations: []PolishAnnotation{{1, 6, "bc", "Overflow"}}},
		{Text: "abc", Annotations: []PolishAnnotation{{0, 1, "a", " "}}},
		{Text: strings.Repeat("x", paper.MaxTextBytes), Overall: "Too large"},
	} {
		if system, user, err := PolishRequest(invalid); err == nil || system != "" || user != "" {
			t.Fatal("invalid polish input generated a request")
		}
	}
}
