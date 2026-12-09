package provider

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func modelListResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
}

func TestGoogleModelDiscovery(t *testing.T) {
	pages := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		pages++
		if r.Method != "GET" || r.Body != nil || r.URL.Host != "generativelanguage.googleapis.com" || r.URL.Path != "/v1beta/models" ||
			r.Header.Get("x-goog-api-key") != "sample-key" || strings.Contains(r.URL.String(), "sample-key") {
			t.Fatal("unexpected Google models request")
		}
		switch r.URL.Query().Get("pageToken") {
		case "":
			return modelListResponse(`{"models":[
				{"name":"models/gemini-3.5-flash-lite","displayName":"Flash Lite","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-4-live","supportedGenerationMethods":["bidiGenerateContent"]},
				{"name":"models/gemini-nano-banana-3","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-3.8-flash-tts","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-4-hydrogen/../../target","supportedGenerationMethods":["generateContent"]},
				{"name":"models/partner-llm","supportedGenerationMethods":["generateContent"]}
			],"nextPageToken":"opaque +/="}`), nil
		case "opaque +/=":
			return modelListResponse(`{"models":[
				{"name":"models/gemma-4-31b-it","supportedGenerationMethods":["generateContent"]},
				{"name":"models/gemini-future-preview","displayName":"Future (Preview)","supportedGenerationMethods":["generateContent"]}
			]}`), nil
		default:
			t.Fatal("cursor changed in transit")
			return nil, nil
		}
	})}
	models, err := discoverGoogle(t.Context(), client, "sample-key")
	if err != nil || pages != 2 || len(models) != 3 || models[0].ID != "gemini-3.5-flash-lite" || models[1].ID != "gemma-4-31b-it" || models[2].ID != "gemini-future-preview" {
		t.Fatalf("unexpected discovered models: %#v, %v", models, err)
	}
	if !slices.Equal(models[1].Efforts, []string{"default", "minimal", "high"}) || !slices.Equal(models[2].Efforts, []string{"default"}) {
		t.Fatal("wrong effort choices for Gemma or unknown Gemini preview")
	}
}

func TestAnthropicModelDiscovery(t *testing.T) {
	pages := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		pages++
		if r.Method != "GET" || r.Body != nil || r.URL.Host != "api.anthropic.com" || r.URL.Path != "/v1/models" ||
			r.Header.Get("Authorization") != "Bearer sample-key" || r.Header.Get("anthropic-version") == "" || strings.Contains(r.URL.String(), "sample-key") {
			t.Fatal("unexpected Anthropic models request")
		}
		switch r.URL.Query().Get("after_id") {
		case "":
			return modelListResponse(`{"data":[
				{"id":"claude-future","display_name":"Future","capabilities":{"effort":{"supported":true,"low":{"supported":true},"high":{"supported":true},"xhigh":{"supported":false}}}},
				{"id":"claude-old","lifecycle":"retired"}
			],"has_more":true,"last_id":"opaque +/="}`), nil
		case "opaque +/=":
			return modelListResponse(`{"data":[{"id":"claude-sonnet-5-5","capabilities":{"effort":{"supported":false}}},{"id":"claude-future-preview"}],"has_more":false}`), nil
		default:
			t.Fatal("cursor changed in transit")
			return nil, nil
		}
	})}
	models, err := discoverAnthropic(t.Context(), client, "sample-key")
	if err != nil || pages != 2 || len(models) != 3 || models[0].ID != "claude-future" ||
		!slices.Equal(models[0].Efforts, []string{"default", "low", "high"}) || !slices.Equal(models[1].Efforts, []string{"default"}) ||
		!slices.Equal(models[2].Efforts, []string{"default"}) {
		t.Fatalf("unexpected discovered models/capabilities: %#v, %v", models, err)
	}
}

func TestGoogleAndAnthropicInvalidPagination(t *testing.T) {
	for _, pair := range []struct{ name, body string }{
		{"Google", `{"nextPageToken":"same"}`},
		{"Anthropic", `{"has_more":true,"last_id":"same"}`},
		{"Anthropic", `{"has_more":true}`},
	} {
		t.Run(pair.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				if calls > 2 {
					t.Fatal("infinite pagination")
				}
				return modelListResponse(pair.body), nil
			})}
			discover := discoverGoogle
			if pair.name == "Anthropic" {
				discover = discoverAnthropic
			}
			if _, err := discover(t.Context(), client, "fixture"); err == nil {
				t.Fatal("expected invalid cursor error")
			}
		})
	}
}
