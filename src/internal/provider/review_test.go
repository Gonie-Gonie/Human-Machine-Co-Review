package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func commonSelection() prompts.Selection {
	return prompts.Selection{Common: []string{prompts.Groups()[0].Items[0]}}
}

func TestReviewSchemaRequiresStructuredSummary(t *testing.T) {
	properties := reviewSchema()["properties"].(map[string]any)
	want := map[string]any{
		"type": "object", "required": []string{"message", "methodologyData", "results"},
		"additionalProperties": false,
		"properties": map[string]any{
			"message": map[string]any{"type": "string"}, "methodologyData": map[string]any{"type": "string"}, "results": map[string]any{"type": "string"},
		},
	}
	if got := properties["summary"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("summary schema = %+v", got)
	}
}

func TestResponsesInstructionsRequestOnlySeparateGPT6Commentary(t *testing.T) {
	const system = "Return only the requested final review."
	for _, tc := range []struct {
		provider, model string
		wantProgress    bool
	}{
		{"openai", "gpt-6.2-sol", true},
		{"openai", "gpt-6.1-sol-latest", true},
		{"openai", "gpt-6-luna", true},
		{"openai", "gpt-5.5-pro", false},
		{"openai", "gpt-4o", false},
		{"xai", "grok-4.7", false},
	} {
		want := system
		if tc.wantProgress {
			want += "\n\n" + prompts.PublicProgressInstruction()
		}
		if got := responsesInstructions(tc.provider, tc.model, system); got != want {
			t.Fatalf("unexpected instruction for %s/%s", tc.provider, tc.model)
		}
	}
	if guidance := prompts.PublicProgressInstruction(); !strings.Contains(guidance, "commentary") || !strings.Contains(guidance, "final_answer") {
		t.Fatal("progress guidance must distinguish commentary and final output")
	}
}

func TestGenerateUsesProviderAndModelForPublicSummaryAlias(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.reasoning_text.delta","output_index":0,"content_index":0,"delta":"summary only on Grok 4.7"}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":1,"delta":"Final review"}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	for _, tc := range []struct {
		provider, model string
		wantSummary     bool
	}{
		{"xai", "grok-4.7", true},
		{"xai", "grok-4.6", false},
		{"openai", "gpt-6.2-sol", false},
	} {
		var thoughts strings.Builder
		transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}, nil
		})
		reply, err := generate(t.Context(), transport, tc.provider, tc.model, "medium", "fixture-key", "Input", "Review", outputFormat{}, nil,
			func(kind, text string) {
				if kind == "thought" {
					thoughts.WriteString(text)
				}
			})
		want := ""
		if tc.wantSummary {
			want = "summary only on Grok 4.7"
		}
		if err != nil || reply != "Final review" || thoughts.String() != want {
			t.Fatalf("%s/%s: reply=%q, thoughts=%q, err=%v", tc.provider, tc.model, reply, thoughts.String(), err)
		}
	}
}

func TestReviewProtocols(t *testing.T) {
	const responsesReply = `{"status":"completed","output":[{"type":"reasoning","content":[{"type":"output_text","text":"skip"}]},{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"skip"}]},{"type":"message","content":[{"type":"output_text","text":"검토 의견"}]}]}`
	selections := []prompts.Selection{commonSelection()}
	custom := []prompts.CustomItem{{Name: "Local check", Instruction: "Check thermal transmittance."}}
	selections = append(selections, prompts.Selection{Custom: []string{custom[0].Name}})
	if groups := prompts.Groups(); len(groups) > 1 {
		selected := commonSelection()
		selected.Journal = groups[1].Name
		selected.Specific = []string{groups[1].Items[0]}
		selections = append(selections, selected)
	}
	for _, tc := range []struct {
		id, model, endpoint, header, reply string
	}{
		{"openai", "gpt-6.2-sol", "https://api.openai.com/v1/responses", "Authorization", responsesReply},
		{"xai", "grok-4.7", "https://api.x.ai/v1/responses", "Authorization", responsesReply},
		{"anthropic", "claude-sonnet-5-5", "https://api.anthropic.com/v1/messages", "Authorization", `{"content":[{"type":"thinking","thinking":"skip"},{"type":"text","text":"검토 의견"}]}`},
		{"google", "gemini-3.8-flash", "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.8-flash:streamGenerateContent?alt=sse", "x-goog-api-key", `{"candidates":[{"content":{"parts":[{"thought":true,"text":"skip"},{"text":"검토 의견"}]}}]}`},
	} {
		for _, selected := range selections {
			t.Run(strings.TrimSpace(tc.id+" "+selected.Journal), func(t *testing.T) {
				const testKey = "fixture-key-123"
				const personal = "Explain each criticism concisely."
				segments := []prompts.Segment{{ID: "p1", Text: "Title and abstract"}, {ID: "p2", Text: "Methods and results"}, {ID: "p3", Text: "Discussion and conclusion"}}
				instructions, user, err := prompts.ReviewRequest(segments, selected, custom, personal, "ko")
				if err != nil {
					t.Fatal(err)
				}
				result := prompts.ReviewResult{Summary: prompts.ReviewSummary{
					Message: "핵심 메시지", MethodologyData: "실험 방법론과 데이터", Results: "수치 중심 결과",
				}}
				for _, group := range []struct {
					kind  string
					names []string
				}{{"common", selected.Common}, {"custom", selected.Custom}, {"specific", selected.Specific}} {
					for _, name := range group.names {
						result.Groups = append(result.Groups, prompts.ResultGroup{
							Kind: group.kind,
							Name: name,
							Findings: []prompts.Finding{{
								Title: "검토 제목", Current: "작성 내용", Evaluation: "평가", Revision: "수정 방향",
								References: []prompts.Reference{{
									StartID: "p2", EndID: "p3", StartQuote: "Methods", EndQuote: "conclusion",
									Summary: "근거 요약", Relevance: "관련성", Resolved: true,
								}},
							}},
						})
					}
				}
				responseJSON, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				wireReply, err := json.Marshal(string(responseJSON))
				if err != nil {
					t.Fatal(err)
				}
				transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
					wantKey := testKey
					if tc.header == "Authorization" {
						wantKey = "Bearer " + testKey
					}
					if req.URL.String() != tc.endpoint || req.Method != http.MethodPost || req.Header.Get(tc.header) != wantKey {
						t.Fatal("incorrect endpoint, method or authentication header")
					}
					if tc.id == "anthropic" && req.Header.Get("Anthropic-Version") == "" {
						t.Fatal("missing Anthropic API version")
					}
					raw, err := io.ReadAll(req.Body)
					if err != nil || strings.Contains(string(raw), testKey) {
						t.Fatal("invalid request body")
					}
					var got, want map[string]any
					if err := json.Unmarshal(raw, &got); err != nil {
						t.Fatal(err)
					}
					switch tc.id {
					case "openai", "xai":
						reasoning := map[string]any{"effort": "medium"}
						wantInstructions := instructions
						if tc.id == "openai" {
							reasoning["summary"] = "auto"
							wantInstructions += "\n\n" + prompts.PublicProgressInstruction()
						}
						want = map[string]any{
							"model": tc.model, "store": false, "reasoning": reasoning, "stream": true,
							"input":             []any{map[string]any{"role": "system", "content": wantInstructions}, map[string]any{"role": "user", "content": user}},
							"max_output_tokens": float64(16384),
							"text":              map[string]any{"format": map[string]any{"type": "json_schema", "name": "manuscript_review", "strict": true, "schema": reviewSchema()}},
						}
					case "google":
						want = map[string]any{
							"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": instructions}}},
							"contents":          []any{map[string]any{"parts": []any{map[string]any{"text": user}}}},
							"generationConfig": map[string]any{
								"maxOutputTokens": float64(16384), "thinkingConfig": map[string]any{"thinkingLevel": "medium", "includeThoughts": true},
								"responseMimeType": "application/json", "responseJsonSchema": reviewSchema(),
							},
						}
					case "anthropic":
						want = map[string]any{
							"model": tc.model, "system": instructions, "max_tokens": float64(16384),
							"messages": []any{map[string]any{"role": "user", "content": user}},
							"stream":   true, "thinking": map[string]any{"type": "adaptive", "display": "summarized"},
							"output_config": map[string]any{"effort": "medium", "format": map[string]any{"type": "json_schema", "schema": reviewSchema()}},
						}
					}
					wantJSON, err := json.Marshal(want)
					if err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal(wantJSON, &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("unexpected request structure: %s", raw)
					}
					reply := strings.ReplaceAll(tc.reply, `"검토 의견"`, string(wireReply))
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
				})
				reply, err := review(context.Background(), transport, tc.id, tc.model, "medium", testKey, segments, selected, custom, nil, nil, personal, "ko")
				if err != nil || !reflect.DeepEqual(reply, result) {
					t.Fatalf("review = %+v, %v", reply, err)
				}
			})
		}
	}
}

func TestDefaultOmitsEffort(t *testing.T) {
	for _, p := range Catalog() {
		model := p.Models[0].ID
		if err := ModelLists(nil).Validate(p.ID, model, "default"); err != nil {
			t.Fatal(err)
		}
		req, err := newRequest(context.Background(), p.ID, model, "default", "example", "test", "test instructions", reviewFormat())
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if config, ok := body["generationConfig"].(map[string]any); ok {
			if thinking, ok := config["thinkingConfig"].(map[string]any); ok && thinking["thinkingLevel"] != nil {
				t.Errorf("%s: default should omit thinkingLevel", p.ID)
			}
		}
		for _, k := range []string{"reasoning", "output_config"} {
			if config, ok := body[k].(map[string]any); ok && config["effort"] != nil {
				t.Errorf("%s: default should omit %s.effort", p.ID, k)
			}
		}
	}
}

func TestRejectsDisallowedSelectionBeforeNetwork(t *testing.T) {
	segments := []prompts.Segment{{ID: "p1", Text: "The complete manuscript."}}
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected outgoing request")
		return nil, nil
	})
	for _, tc := range [][3]string{
		{"unknown", "model", "low"}, {"google", "../generateContent", "low"}, {"openai", "grok-4.7", "medium"},
		{"xai", "grok-4.3", "high"}, {"google", "gemini-3.8-flash", "minimal"}, {"openai", "gpt-6.2-sol", "none"},
	} {
		if _, err := review(context.Background(), transport, tc[0], tc[1], tc[2], "example", segments, commonSelection(), nil, nil, nil); err == nil {
			t.Errorf("accepted %v", tc)
		}
	}
	for _, invalid := range []prompts.Selection{{Journal: " ", Common: commonSelection().Common}, {Custom: []string{"missing"}}} {
		if _, err := review(context.Background(), transport, "openai", "gpt-6.2-sol", "medium", "example", segments, invalid, nil, nil, nil); err == nil {
			t.Error("accepted invalid review criteria")
		}
	}
	if _, err := review(context.Background(), transport, "openai", "gpt-6.2-sol", "medium", "example", nil, commonSelection(), nil, nil, nil); err == nil {
		t.Error("accepted empty manuscript")
	}
}

func TestRedirectAndRemoteErrorsDoNotExposeSecrets(t *testing.T) {
	for _, status := range []int{307, 401, 429, 500} {
		calls := 0
		transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("redirect followed")
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.invalid/redirect"}}, Body: io.NopCloser(strings.NewReader("private-content"))}, nil
		})
		_, err := review(context.Background(), transport, "google", "gemini-3.8-flash", "default", "private-key", []prompts.Segment{{ID: "p1", Text: "private-content"}}, commonSelection(), nil, nil, nil)
		if calls != 1 || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("status %d returned %v", status, err)
		}
	}
}

func TestReviewKeepsUnstructuredOrIncompleteAnswer(t *testing.T) {
	const original = "Review notes\n\n<literal> with spaces  and punctuation."
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		provider, model, contentType, body string
	}{
		{"openai", "gpt-6.2-sol", "application/json",
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":` + string(encoded) + `}]}]}`},
		{"xai", "grok-4.7", "application/json",
			`{"status":"incomplete","output":[{"type":"message","content":[{"type":"output_text","text":` + string(encoded) + `}]}]}`},
		{"google", "gemini-3.8-flash", "application/json",
			`{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"thought":true,"text":"hidden"},{"text":` + string(encoded) + `}]}}]}`},
		{"anthropic", "claude-sonnet-5-5", "application/json",
			`{"stop_reason":"max_tokens","content":[{"type":"text","text":` + string(encoded) + `}]}`},
		{"openai", "gpt-6.2-sol", "text/event-stream",
			"data: {\"type\":\"response.output_text.delta\",\"delta\":" + string(encoded) + "}\n\n"},
	} {
		t.Run(tc.provider+tc.contentType, func(t *testing.T) {
			calls := 0
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {tc.contentType}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			var visible strings.Builder
			result, err := review(t.Context(), transport, tc.provider, tc.model, "default", "fixture",
				[]prompts.Segment{{ID: "p1", Text: "Manuscript text"}}, commonSelection(), nil, nil,
				func(kind, text string) {
					if kind == "answer" {
						visible.WriteString(text)
					}
				})
			if err != nil || result.Warning == "" || result.Raw != original || len(result.Groups) != 0 || calls != 1 || visible.String() != original {
				t.Fatalf("lost or changed available answer: %+v %v (calls: %d, visible: %q)", result, err, calls, visible.String())
			}
		})
	}
}

func TestReviewKeepsLegacySummaryAsRawAnswer(t *testing.T) {
	selected := commonSelection()
	name, err := json.Marshal(selected.Common[0])
	if err != nil {
		t.Fatal(err)
	}
	original := `{"summary":"Legacy one-paragraph summary","groups":[{"kind":"common","name":` + string(name) + `,"findings":[]}]}`
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":` + string(encoded) + `}]}]}`))}, nil
	})
	result, err := review(t.Context(), transport, "openai", "gpt-6.2-sol", "default", "fixture",
		[]prompts.Segment{{ID: "p1", Text: "Manuscript"}}, selected, nil, nil, nil)
	if err != nil || result.Warning == "" || result.Raw != original || len(result.Groups) != 0 {
		t.Fatalf("legacy summary was not retained as a raw answer: %+v, %v", result, err)
	}
}

func TestSummaryParameterRejectionFallsBackToStreamingAnswer(t *testing.T) {
	calls := 0
	var status string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var body struct {
			Stream    bool              `json:"stream"`
			Reasoning map[string]string `json:"reasoning"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || !body.Stream || body.Reasoning["effort"] != "medium" {
			t.Fatalf("stream or selected effort changed: %+v (%v)", body, err)
		}
		switch calls {
		case 1:
			if body.Reasoning["summary"] != "auto" {
				t.Fatal("expected summary request")
			}
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"param":"reasoning.summary","message":"organization verification required"}}`))}, nil
		case 2:
			if _, ok := body.Reasoning["summary"]; ok {
				t.Fatal("unsupported option was retained")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"plain answer\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"))}, nil
		default:
			t.Fatal("unexpected retry")
			return nil, nil
		}
	})
	result, err := review(t.Context(), transport, "openai", "gpt-6.2-sol", "medium", "test-key",
		[]prompts.Segment{{ID: "p1", Text: "Manuscript"}}, commonSelection(), nil, nil,
		func(kind, text string) {
			if kind == "status" {
				status = text
			}
		})
	if err != nil || calls != 2 || status == "" || result.Raw != "plain answer" || result.Warning == "" {
		t.Fatalf("summary compatibility fallback: %+v, %v, %d, %q", result, err, calls, status)
	}
}

func TestNonStreamingModelReportsWaitingBeforeNetwork(t *testing.T) {
	var progress []string
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if !reflect.DeepEqual(progress, []string{"status:" + statusNonStreaming}) {
			t.Fatalf("progress before non-streaming response = %q", progress)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(
			`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"review"}]}]}`))}, nil
	})
	reply, err := generate(t.Context(), transport, "openai", "gpt-5.5-pro", "high", "fixture-key",
		"Manuscript", "Review", outputFormat{}, nil, func(kind, text string) {
			progress = append(progress, kind+":"+text)
		})
	if err != nil || reply != "review" || !reflect.DeepEqual(progress, []string{"status:" + statusNonStreaming, "answer:review"}) {
		t.Fatalf("reply=%q, err=%v, progress=%q", reply, err, progress)
	}
}
