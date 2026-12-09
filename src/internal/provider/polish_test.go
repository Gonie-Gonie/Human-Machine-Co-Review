package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

func TestPolishStreamsPlainReviewText(t *testing.T) {
	input := prompts.PolishInput{
		Text:        "Overall assessment\n\nA useful study.",
		Annotations: []prompts.PolishAnnotation{{Start: 22, End: 28, Quote: "useful", Memo: "Mention relevance."}},
		Overall:     "Be concise.",
	}
	system, user, err := prompts.PolishRequest(input, "Use SI units.", "en")
	if err != nil {
		t.Fatal(err)
	}
	const want = "Overall assessment\n\nA relevant study."
	wire, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	body := responsesSSE(
		`{"type":"response.reasoning_summary_part.done","part":{"type":"summary_text","text":"Checking revisions"}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":1,"delta":`+string(wire)+`}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	calls := 0
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Input  []message
			Stream bool
			Text   json.RawMessage
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if !payload.Stream || len(payload.Text) != 0 || !reflect.DeepEqual(payload.Input, []message{{"system", system + "\n\n" + prompts.PublicProgressInstruction()}, {"user", user}}) {
			t.Fatalf("incorrect plain prose request: %+v", payload)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	var progress []string
	got, err := polish(t.Context(), transport, "openai", "gpt-6.2-sol", "medium", "fixture-key", input, nil,
		func(kind, text string) { progress = append(progress, kind+":"+text) }, "Use SI units.", "en")
	if err != nil || got.Text != want || got.Warning != "" || calls != 1 {
		t.Fatalf("unexpected polish result: %+v, %v (%d calls)", got, err, calls)
	}
	if !reflect.DeepEqual(progress, []string{"thought:Checking revisions", "answer:" + want}) {
		t.Fatalf("polish progress=%q", progress)
	}
	_, err = polish(t.Context(), transport, "openai", "gpt-6.2-sol", "medium", "fixture-key", prompts.PolishInput{Text: "No instructions"}, nil, nil)
	if err == nil || calls != 1 {
		t.Fatal("invalid polishing input made a network request")
	}
}
