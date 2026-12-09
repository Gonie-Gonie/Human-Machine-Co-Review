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

func draftFixture() prompts.DraftInput {
	return prompts.DraftInput{
		Overall: "Reviewer summary",
		Major: []prompts.DraftGroup{{
			Items: []prompts.DraftItem{{
				Finding: prompts.Finding{Title: "Method", Current: "Measurements", Evaluation: "Incomplete", Revision: "Report the interval", References: []prompts.Reference{}},
				Memo:    "Clarify temporal resolution",
			}},
			Comment: "Combined recommendation",
		}},
		Minor: []prompts.DraftGroup{},
	}
}

func TestDraftStreamsPlainTextWithEachProvider(t *testing.T) {
	input := draftFixture()
	want := prompts.DraftResult{Text: "Overall assessment\n\nThe measurements support a useful study.\n\nMajor comments\n\n1. Please report the interval (10–20 s) & justify it.\n"}
	wire, err := json.Marshal(want.Text)
	if err != nil {
		t.Fatal(err)
	}
	responses := responsesSSE(
		`{"type":"response.reasoning_summary_text.delta","delta":"Preparing"}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":1,"delta":`+string(wire)+`}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	for _, tc := range []struct{ provider, model, host, body string }{
		{"openai", "gpt-6.2-sol", "api.openai.com", responses},
		{"xai", "grok-4.7", "api.x.ai", responses},
		{"google", "gemini-3.8-flash", "generativelanguage.googleapis.com", responsesSSE(
			`{"candidates":[{"content":{"parts":[{"thought":true,"text":"Preparing"}]}}]}`,
			`{"candidates":[{"content":{"parts":[{"text":`+string(wire)+`}]}, "finishReason":"STOP"}]}`,
		)},
		{"anthropic", "claude-sonnet-5-5", "api.anthropic.com", responsesSSE(
			`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"Preparing"}}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":`+string(wire)+`}}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`,
			`{"type":"message_stop"}`,
		)},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			const personal = "Address technical issues before minor wording suggestions."
			system, user, err := prompts.DraftRequest(input, personal, "fr")
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.Host != tc.host {
					t.Fatal("wrong provider endpoint")
				}
				var payload map[string]any
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				var systemSent, userSent string
				switch tc.provider {
				case "openai", "xai":
					if _, ok := payload["text"]; ok || payload["stream"] != true {
						t.Fatal("expected plain streaming text")
					}
					reasoning := payload["reasoning"].(map[string]any)
					if reasoning["effort"] != "medium" || (tc.provider == "openai" && reasoning["summary"] != "auto") {
						t.Fatal("reasoning settings were lost")
					}
					messages := payload["input"].([]any)
					systemSent = messages[0].(map[string]any)["content"].(string)
					userSent = messages[1].(map[string]any)["content"].(string)
				case "google":
					config := payload["generationConfig"].(map[string]any)
					if _, ok := config["responseJsonSchema"]; ok {
						t.Fatal("JSON schema was sent with plain text request")
					}
					if _, ok := config["responseMimeType"]; ok {
						t.Fatal("JSON mode was sent with plain text request")
					}
					thinking := config["thinkingConfig"].(map[string]any)
					if thinking["includeThoughts"] != true || thinking["thinkingLevel"] != "medium" || !strings.HasSuffix(req.URL.Path, ":streamGenerateContent") {
						t.Fatal("thought summaries or streaming were lost")
					}
					systemSent = payload["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
					userSent = payload["contents"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"].(string)
				case "anthropic":
					config := payload["output_config"].(map[string]any)
					if _, ok := config["format"]; ok {
						t.Fatal("JSON schema was sent with plain text request")
					}
					thinking := payload["thinking"].(map[string]any)
					if config["effort"] != "medium" || thinking["type"] != "adaptive" || thinking["display"] != "summarized" || payload["stream"] != true {
						t.Fatal("thought summaries or streaming were lost")
					}
					systemSent = payload["system"].(string)
					userSent = payload["messages"].([]any)[0].(map[string]any)["content"].(string)
				}
				wantSystem := system
				if tc.provider == "openai" {
					wantSystem += "\n\n" + prompts.PublicProgressInstruction()
				}
				if systemSent != wantSystem || userSent != user {
					t.Fatal("incorrect drafting request")
				}
				return &http.Response{
					StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
					Body: io.NopCloser(strings.NewReader(tc.body)),
				}, nil
			})
			var progress []string
			got, err := draft(t.Context(), transport, tc.provider, tc.model, "medium", "fixture-key", input, nil, func(kind, text string) {
				progress = append(progress, kind+":"+text)
			}, personal, "fr")
			wantProgress := []string{"thought:Preparing", "answer:" + want.Text}
			if tc.provider == "anthropic" {
				wantProgress = append([]string{"status:" + statusReasoning}, wantProgress...)
			}
			if err != nil || calls != 1 || !reflect.DeepEqual(got, want) ||
				!reflect.DeepEqual(progress, wantProgress) {
				t.Fatalf("result=%+v, err=%v, calls=%d, progress=%q", got, err, calls, progress)
			}
		})
	}
}

func TestDraftRetainsReplyOnInterruptedOutput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		warning bool
	}{
		{"interrupted", responsesSSE(`{"type":"response.output_text.delta","delta":"unfinished"}`), true},
		{"plain completed", responsesSSE(`{"type":"response.output_text.delta","delta":"unfinished"}`, `{"type":"response.completed","response":{"status":"completed"}}`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			got, err := draft(t.Context(), transport, "openai", "gpt-6.2-sol", "medium", "fixture-key", draftFixture(), nil, nil)
			if err != nil || got.Text != "unfinished" || (got.Warning != "") != tc.warning {
				t.Fatalf("result=%+v, err=%v", got, err)
			}
		})
	}
}
