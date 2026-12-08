package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReviewProtocols(t *testing.T) {
	const responsesReply = `{"status":"completed","output":[{"type":"reasoning","content":[{"type":"output_text","text":"skip"}]},{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"skip"}]},{"type":"message","content":[{"type":"output_text","text":"검토 의견"}]}]}`
	for _, tc := range []struct {
		id, model, endpoint, header, reply string
	}{
		{"openai", "gpt-6.2-sol", "https://api.openai.com/v1/responses", "Authorization", responsesReply},
		{"xai", "grok-4.7", "https://api.x.ai/v1/responses", "Authorization", responsesReply},
		{"anthropic", "claude-sonnet-5-5", "https://api.anthropic.com/v1/messages", "Authorization", `{"content":[{"type":"thinking","thinking":"skip"},{"type":"text","text":"검토 의견"}]}`},
		{"google", "gemini-3.8-flash", "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.8-flash:generateContent", "x-goog-api-key", `{"candidates":[{"content":{"parts":[{"thought":true,"text":"skip"},{"text":"검토 의견"}]}}]}`},
	} {
		t.Run(tc.id, func(t *testing.T) {
			const testKey = "fixture-key-123"
			const draft = "검토 원문"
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
					want = map[string]any{
						"model": tc.model, "store": false, "reasoning": map[string]any{"effort": "medium"},
						"input": []any{map[string]any{"role": "system", "content": reviewInstruction}, map[string]any{"role": "user", "content": draft}},
					}
				case "google":
					want = map[string]any{
						"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": reviewInstruction}}},
						"contents":          []any{map[string]any{"parts": []any{map[string]any{"text": draft}}}},
						"generationConfig":  map[string]any{"thinkingConfig": map[string]any{"thinkingLevel": "medium"}},
					}
				case "anthropic":
					want = map[string]any{
						"model": tc.model, "system": reviewInstruction, "max_tokens": float64(16384),
						"messages":      []any{map[string]any{"role": "user", "content": draft}},
						"output_config": map[string]any{"effort": "medium"},
					}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("unexpected request structure: %s", raw)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
			})
			reply, err := review(context.Background(), transport, tc.id, tc.model, "medium", testKey, draft)
			if err != nil || reply != "검토 의견" {
				t.Fatalf("review = %q, %v", reply, err)
			}
		})
	}
}

func TestDefaultOmitsEffort(t *testing.T) {
	for _, p := range Catalog() {
		model := p.Models[0].ID
		if err := Validate(p.ID, model, "default"); err != nil {
			t.Fatal(err)
		}
		req, err := newRequest(context.Background(), p.ID, model, "default", "example", "test")
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"reasoning", "output_config", "generationConfig"} {
			if _, ok := body[k]; ok {
				t.Errorf("%s: default should omit %s", p.ID, k)
			}
		}
	}
}

func TestRejectsDisallowedSelectionBeforeNetwork(t *testing.T) {
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected outgoing request")
		return nil, nil
	})
	for _, tc := range [][3]string{
		{"unknown", "model", "low"}, {"google", "../generateContent", "low"}, {"openai", "grok-4.7", "medium"},
		{"xai", "grok-4.3", "high"}, {"google", "gemini-3.8-flash", "minimal"}, {"openai", "gpt-6.2-sol", "none"},
	} {
		if _, err := review(context.Background(), transport, tc[0], tc[1], tc[2], "example", "draft"); err == nil {
			t.Errorf("accepted %v", tc)
		}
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
		_, err := review(context.Background(), transport, "google", "gemini-3.8-flash", "default", "private-key", "private-content")
		if calls != 1 || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatalf("status %d returned %v", status, err)
		}
	}
}
