package provider

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestGenerationUsage(t *testing.T) {
	const responseUsage = `"usage":{"input_tokens":1000,"output_tokens":200,"total_tokens":1200,"input_tokens_details":{"cached_tokens":100,"cache_write_tokens":40,"cache_write_tokens_details":{"ttl_30m_tokens":30,"ttl_12h_tokens":10}},"output_tokens_details":{"reasoning_tokens":80}}`
	const grokUsage = `"usage":{"input_tokens":300,"output_tokens":100,"total_tokens":400,"input_tokens_details":{"cached_tokens":200},"output_tokens_details":{"reasoning_tokens":30},"cost_in_usd_ticks":28896000}`
	const googleUsageMetadata = `"usageMetadata":{"promptTokenCount":400,"toolUsePromptTokenCount":20,"cachedContentTokenCount":100,"candidatesTokenCount":80,"thoughtsTokenCount":40,"totalTokenCount":540,"serviceTier":"standard"}`
	const claudeUsage = `"usage":{"input_tokens":100,"cache_read_input_tokens":200,"cache_creation_input_tokens":80,"cache_creation":{"ephemeral_5m_input_tokens":60,"ephemeral_1h_input_tokens":20},"output_tokens":60,"service_tier":"standard"}`
	actualCost := 0.0028896
	for _, tc := range []struct {
		provider, model, normal, stream string
		want                            Usage
	}{
		{"openai", "gpt-6.2-sol",
			`{"model":"gpt-6.2-sol-2026-12-01","service_tier":"default","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],` + responseUsage + `}`,
			responsesSSE(`{"type":"response.created","response":{"model":"gpt-6.2-sol-2026-12-01","service_tier":"default","usage":null}}`,
				`{"type":"response.output_text.delta","delta":"answer"}`,
				`{"type":"response.in_progress","response":{"usage":{"input_tokens":1000,"output_tokens":5,"total_tokens":1005}}}`,
				`{"type":"response.completed","response":{"status":"completed",`+responseUsage+`}}`),
			Usage{Provider: "openai", Model: "gpt-6.2-sol-2026-12-01", ServiceTier: "default", InputTokens: 1000, OutputTokens: 200, TotalTokens: 1200, CachedInputTokens: 100, CacheWriteTokens: 40, CacheWrite30mTokens: 30, CacheWrite12hTokens: 10, ReasoningTokens: 80, TokensKnown: true}},
		{"xai", "grok-4.7",
			`{"model":"grok-4.7","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],` + grokUsage + `}`,
			responsesSSE(`{"type":"response.created","response":{"model":"grok-4.7","usage":{"input_tokens":300,"output_tokens":2,"total_tokens":302,"cost_in_usd_ticks":1200}}}`,
				`{"type":"response.output_text.delta","delta":"answer"}`,
				`{"type":"response.completed","response":{"status":"completed",`+grokUsage+`}}`),
			Usage{Provider: "xai", Model: "grok-4.7", InputTokens: 300, OutputTokens: 100, TotalTokens: 400, CachedInputTokens: 200, ReasoningTokens: 30, TokensKnown: true, CostUSD: &actualCost}},
		{"google", "gemini-3.8-flash",
			`{"modelVersion":"gemini-3.8-flash-2026-12-01","candidates":[{"content":{"parts":[{"text":"answer"}]},"finishReason":"STOP"}],` + googleUsageMetadata + `}`,
			responsesSSE(`{"modelVersion":"gemini-3.8-flash-2026-12-01","candidates":[{"content":{"parts":[{"text":"answer"}]}}],"usageMetadata":{"promptTokenCount":400,"cachedContentTokenCount":100,"candidatesTokenCount":20,"thoughtsTokenCount":10,"totalTokenCount":430}}`,
				`{"candidates":[{"finishReason":"STOP"}]}`, `{`+googleUsageMetadata+`}`),
			Usage{Provider: "google", Model: "gemini-3.8-flash-2026-12-01", ServiceTier: "standard", InputTokens: 420, OutputTokens: 120, TotalTokens: 540, CachedInputTokens: 100, ReasoningTokens: 40, TokensKnown: true}},
		{"anthropic", "claude-sonnet-5-5",
			`{"model":"claude-sonnet-5-5-20261201","content":[{"type":"text","text":"answer"}],"stop_reason":"end_turn",` + claudeUsage + `}`,
			responsesSSE(`{"type":"message_start","message":{"model":"claude-sonnet-5-5-20261201","usage":{"input_tokens":100,"output_tokens":1,"cache_read_input_tokens":200,"cache_creation_input_tokens":80,"cache_creation":{"ephemeral_5m_input_tokens":60,"ephemeral_1h_input_tokens":20},"service_tier":"standard"}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"answer"}}`,
				`{"type":"message_delta","usage":{"output_tokens":20}}`,
				`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":60}}`,
				`{"type":"message_stop"}`),
			Usage{Provider: "anthropic", Model: "claude-sonnet-5-5-20261201", ServiceTier: "standard", InputTokens: 380, OutputTokens: 60, TotalTokens: 440, CachedInputTokens: 200, CacheWriteTokens: 80, CacheWrite5mTokens: 60, CacheWrite1hTokens: 20, TokensKnown: true}},
	} {
		for _, stream := range []bool{false, true} {
			name := tc.provider + "/json"
			body, contentType := tc.normal, "application/json"
			if stream {
				name, body, contentType = tc.provider+"/stream", tc.stream, "text/event-stream"
			}
			t.Run(name, func(t *testing.T) {
				var got []Usage
				ctx := WithUsage(t.Context(), func(usage Usage) { got = append(got, usage) })
				transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				reply, err := generate(ctx, transport, tc.provider, tc.model, "default", "fixture-key", "user", "system", outputFormat{}, nil, nil)
				if err != nil || reply != "answer" || !reflect.DeepEqual(got, []Usage{tc.want}) {
					t.Fatalf("reply=%q err=%v usage=%+v want=%+v", reply, err, got, tc.want)
				}
			})
		}
	}
}

func TestIncompleteAndUnavailableUsage(t *testing.T) {
	for _, tc := range []struct {
		name, provider, model, body string
		wantTokens                  int64
		known, failed               bool
	}{
		{"token limit", "openai", "gpt-6.2-sol", responsesSSE(`{"type":"response.incomplete","response":{"usage":{"input_tokens":100,"output_tokens":50,"total_tokens":150}}}`), 150, true, true},
		{"interrupted", "xai", "grok-4.7", responsesSSE(`{"type":"response.in_progress","response":{"usage":{"input_tokens":100,"output_tokens":10,"total_tokens":110,"cost_in_usd_ticks":999}}}`), 110, false, true},
		{"missing", "openai", "gpt-6.2-sol", responsesSSE(`{"type":"response.output_text.delta","delta":"result"}`, `{"type":"response.completed","response":{"status":"completed"}}`), 0, false, false},
		{"malformed accounting", "openai", "gpt-6.2-sol", responsesSSE(`{"type":"response.output_text.delta","delta":"result"}`, `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":"invalid"}}}`), 0, false, false},
		{"inconsistent totals", "openai", "gpt-6.2-sol", responsesSSE(`{"type":"response.output_text.delta","delta":"result"}`, `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":20,"output_tokens":10,"total_tokens":25}}}`), 25, false, false},
		{"Google without final metadata", "google", "gemini-3.8-flash", responsesSSE(`{"candidates":[{"content":{"parts":[{"text":"result"}]}}],"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10,"totalTokenCount":110}}`, `{"candidates":[{"finishReason":"STOP"}]}`), 110, false, false},
		{"Google thought-only token limit", "google", "gemini-3.8-flash", responsesSSE(`{"candidates":[{"finishReason":"MAX_TOKENS"}],"usageMetadata":{"promptTokenCount":100,"thoughtsTokenCount":1000,"totalTokenCount":1100}}`), 1100, true, true},
		{"Claude missing output delta", "anthropic", "claude-sonnet-5-5", responsesSSE(`{"type":"message_start","message":{"usage":{"input_tokens":100,"output_tokens":1}}}`, `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"result"}}`, `{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, `{"type":"message_stop"}`), 101, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []Usage
			ctx := WithUsage(t.Context(), func(usage Usage) { got = append(got, usage) })
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			_, err := generate(ctx, transport, tc.provider, tc.model, "default", "fixture-key", "user", "system", outputFormat{}, nil, nil)
			if (err != nil) != tc.failed || len(got) != 1 || got[0].TokensKnown != tc.known || got[0].TotalTokens != tc.wantTokens || got[0].CostUSD != nil {
				t.Fatalf("err=%v usage=%+v", err, got)
			}
		})
	}
}

func TestUsageAttemptCounting(t *testing.T) {
	var got []Usage
	ctx := WithUsage(t.Context(), func(usage Usage) { got = append(got, usage) })
	calls := 0
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("network failure")
	})
	_, err := generate(ctx, transport, "openai", "unknown-model", "default", "test-key", "user", "system", outputFormat{}, nil, nil)
	if err == nil || calls != 0 || len(got) != 0 {
		t.Fatal("invalid selection registered a request")
	}
	_, err = generate(ctx, transport, "openai", "gpt-6.2-sol", "default", "", "user", "system", outputFormat{}, nil, nil)
	if err == nil || calls != 0 || len(got) != 0 {
		t.Fatal("empty key registered a request")
	}
	_, err = generate(ctx, transport, "openai", "gpt-6.2-sol", "default", "test-key", "user", "system", outputFormat{}, nil, nil)
	if err == nil || calls != 1 || len(got) != 1 || got[0].TokensKnown {
		t.Fatal("network failure was not recorded once with unknown usage")
	}
	transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 2 {
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"param":"reasoning.summary","message":"organization verification required"}}`))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}`))}, nil
	})
	_, err = generate(ctx, transport, "openai", "gpt-6.2-sol", "default", "test-key", "user", "system", outputFormat{}, nil, nil)
	if err != nil || calls != 3 || len(got) != 2 || !got[1].TokensKnown || got[1].TotalTokens != 15 {
		t.Fatalf("reasoning summary fallback counted twice or lost usage: calls=%d usage=%+v err=%v", calls, got, err)
	}
}
