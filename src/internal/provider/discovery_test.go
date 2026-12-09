package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDiscoveredModelsCanBeUsedForReview(t *testing.T) {
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	const first = "gpt-6.2-sol"
	const second = "ft:gpt-6-luna:project:paper:123"
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.String() != "https://api.openai.com/v1/models" || req.Body != nil {
			t.Fatal("expected only a model listing")
		}
		body := `{"data":[{"id":"` + first + `"},{"id":"` + second + `"},{"id":"` + first + `"},{"id":"gpt-8-../unsafe"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	models, err := Discover(t.Context(), "openai", "fixture")
	if err != nil || len(models) != 2 || models[0].ID != second || models[1].ID != first {
		t.Fatalf("models = %v, err = %v", models, err)
	}
	lists := ModelLists{"openai": models}
	if err := lists.Validate("openai", second, "default"); err != nil {
		t.Fatal(err)
	}
	if lists.Validate("openai", "gpt-6-luna", "default") == nil || lists.Validate("google", second, "default") == nil {
		t.Fatal("the account list must apply only to the credential that returned it")
	}
}

func TestDiscoveryRejectsRedirectAndHidesCredentials(t *testing.T) {
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	calls := 0
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://example.invalid"}},
			Body: io.NopCloser(strings.NewReader("test-key"))}, nil
	})
	_, err := Discover(t.Context(), "google", "test-key")
	if calls != 1 || err == nil || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("redirect handling: %d calls, %v", calls, err)
	}
}
