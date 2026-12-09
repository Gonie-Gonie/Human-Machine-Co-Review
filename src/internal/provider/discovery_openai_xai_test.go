package provider

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func modelListClient(t *testing.T, endpoint, payload string) *http.Client {
	t.Helper()
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.String() != endpoint || req.Header.Get("Authorization") != "Bearer fixture" || req.Body != nil {
			t.Fatalf("unexpected model listing request: %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
}

func TestOpenAIResponsesDiscovery(t *testing.T) {
	const payload = `{"data":[
		{"id":"gpt-6-luna"},{"id":"gpt-6-luna-2026-05-17"},
		{"id":"gpt-8-mini"},{"id":"ft:gpt-4o-mini-2024-07-18:lab:papers:abc"},
		{"id":"gpt-5.3-codex"},{"id":"chat-latest"},{"id":"gpt-5.4-nano"},
		{"id":"gpt-image-2"},{"id":"gpt-4o-realtime-preview"},{"id":"gpt-4o-mini-tts"},
		{"id":"text-embedding-3-small"},{"id":"gpt-4o-mini-search-preview"},
		{"id":"gpt-4-turbo"},{"id":"gpt-4.1-completions"},{"id":"o3-deep-research"},
		{"id":"gpt-5.2-chat-latest"},{"id":"qwen3"},{"id":"ft:davinci-002:lab:foo:123"}
	]}`
	got, err := discoverOpenAI(t.Context(), modelListClient(t, "https://api.openai.com/v1/models", payload), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"gpt-6-luna", "gpt-6-luna-2026-05-17", "gpt-8-mini", "ft:gpt-4o-mini-2024-07-18:lab:papers:abc", "gpt-5.3-codex", "chat-latest", "gpt-5.4-nano"}
	var ids []string
	for _, model := range got {
		ids = append(ids, model.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("models = %v, want %v", ids, want)
	}
	if !slices.Contains(got[0].Efforts, "none") || !slices.Equal(got[0].Efforts, got[1].Efforts) ||
		!slices.Equal(got[2].Efforts, []string{"default"}) || !slices.Contains(got[6].Efforts, "xhigh") {
		t.Fatal("efforts must match the model family or fall back to provider defaults")
	}
}

func TestXAILanguageModelDiscovery(t *testing.T) {
	const payload = `{"models":[
		{"id":"grok-4.3","owned_by":"xai","input_modalities":["image","text"],"output_modalities":["text"],
		 "aliases":["grok-4.3-latest"],"capabilities":{"reasoning_effort":["low","high"]}},
		{"id":"grok-4.7","input_modalities":["text"],"output_modalities":["text"],"capabilities":{"reasoning_effort":[]}},
		{"id":"grok-4.20-0309-non-reasoning","input_modalities":["text"],"output_modalities":["text"]},
		{"id":"grok-imagine","owned_by":"xai","input_modalities":["text"],"output_modalities":["image"]},
		{"id":"grok-transcribe","owned_by":"xai","input_modalities":["audio"],"output_modalities":["text"]},
		{"id":"external-model","owned_by":"external","input_modalities":["text"],"output_modalities":["text"]},
		{"id":"unknown-origin","input_modalities":["text"],"output_modalities":["text"]}
	]}`
	got, err := discoverXAI(t.Context(), modelListClient(t, "https://api.x.ai/v1/language-models", payload), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].ID != "grok-4.3" || got[1].ID != "grok-4.3-latest" || got[2].ID != "grok-4.7" || got[3].ID != "grok-4.20-0309-non-reasoning" {
		t.Fatalf("unexpected text input/output models %v", got)
	}
	want := []string{"default", "low", "high"}
	if !slices.Equal(got[0].Efforts, want) || !slices.Equal(got[1].Efforts, want) ||
		!slices.Equal(got[2].Efforts, []string{"default"}) || !slices.Equal(got[3].Efforts, []string{"default"}) {
		t.Fatal("live capabilities must override static effort choices, including for aliases")
	}
}
