package provider

import (
	"reflect"
	"strings"
	"testing"
)

func TestGoogleStreamConfiguration(t *testing.T) {
	for _, tc := range []struct {
		modelID, effort string
		wantJSON        bool
		wantThinking    map[string]any
	}{
		{"gemini-3.8-flash", "medium", true, map[string]any{"thinkingLevel": "medium", "includeThoughts": true}},
		{"gemini-3.1-flash-lite", "default", true, map[string]any{"includeThoughts": true}},
		{"gemini-4-hydrogen", "xhigh", true, map[string]any{"thinkingLevel": "xhigh", "includeThoughts": true}},
		{"gemma-4-31b-it", "high", false, map[string]any{"thinkingLevel": "high"}},
		{"gemma-4-31b-it", "default", false, nil},
		{"gemini-not-yet-documented", "default", false, nil},
	} {
		t.Run(tc.modelID+"/"+tc.effort, func(t *testing.T) {
			config := map[string]any{"maxOutputTokens": 16384}
			configureGoogleStream(config, tc.modelID, tc.effort, reviewFormat())
			thinking, _ := config["thinkingConfig"].(map[string]any)
			if !reflect.DeepEqual(thinking, tc.wantThinking) {
				t.Fatalf("thinking configuration = %#v, want %#v", thinking, tc.wantThinking)
			}
			if tc.wantJSON && (config["responseMimeType"] != "application/json" ||
				!reflect.DeepEqual(config["responseJsonSchema"], reviewSchema())) {
				t.Fatal("missing JSON response schema")
			}
			if !tc.wantJSON && (config["responseMimeType"] != nil || config["responseJsonSchema"] != nil) {
				t.Fatal("unexpected JSON options for a model without documented support")
			}
		})
	}
}

func TestAnthropicStreamConfiguration(t *testing.T) {
	for _, tc := range []struct {
		modelID, effort string
		wantJSON        bool
		wantAdaptive    bool
	}{
		{"claude-sonnet-5-5", "medium", true, true},
		{"claude-opus-5-5", "default", true, true},
		{"claude-haiku-5-5", "low", true, true},
		{"claude-sonnet-4-6", "high", true, true},
		{"claude-haiku-4-5-20251001", "default", true, false},
		{"claude-not-yet-documented", "default", false, false},
	} {
		t.Run(tc.modelID+"/"+tc.effort, func(t *testing.T) {
			var payload = make(map[string]any)
			configureAnthropicStream(payload, tc.modelID, tc.effort, reviewFormat())
			if payload["stream"] != true {
				t.Fatal("streaming not requested")
			}
			thinking, present := payload["thinking"]
			if present != tc.wantAdaptive || (present && !reflect.DeepEqual(thinking,
				map[string]string{"type": "adaptive", "display": "summarized"})) {
				t.Fatalf("thinking configuration = %#v", thinking)
			}
			config, _ := payload["output_config"].(map[string]any)
			if tc.effort == "default" && config["effort"] != nil ||
				tc.effort != "default" && config["effort"] != tc.effort {
				t.Fatal("selected effort not preserved")
			}
			format, present := config["format"]
			if present != tc.wantJSON || (present && !reflect.DeepEqual(format,
				map[string]any{"type": "json_schema", "schema": reviewSchema()})) {
				t.Fatalf("JSON format = %#v", format)
			}
		})
	}
}

func TestConsumeGoogleStream(t *testing.T) {
	const events = `data: {"candidates":[{"index":0,"content":{"parts":[{"thought":true,"text":"Reviewing evidence."},{"thoughtSignature":"signature"}]}}]}

data: {"candidates":[{"index":0,"content":{"parts":[{"text":"{\"summary\":\"A"},{"text":" B\""}]}},{"index":1,"content":{"parts":[{"text":"other candidate"}]}}]}

data: {"candidates":[{"index":0,"content":{"parts":[{"text":"}\n"}]},"finishReason":"STOP"}]}

data: {"usageMetadata":{"totalTokenCount":12}}

`
	var progress []string
	answer, err := consumeGoogle(strings.NewReader(events), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	if err != nil || answer != "{\"summary\":\"A B\"}\n" {
		t.Fatalf("answer = %q, error = %v", answer, err)
	}
	want := []string{"thought:Reviewing evidence.", "answer:{\"summary\":\"A", "answer: B\"", "answer:}\n"}
	if !reflect.DeepEqual(progress, want) {
		t.Fatalf("progress = %v, want %v", progress, want)
	}
}

func TestConsumeGoogleStreamPartial(t *testing.T) {
	const text = "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"partial answer\"}]}}]}\n\n"
	for _, ending := range []string{
		"",
		"data: {\"candidates\":[{\"finishReason\":\"MAX_TOKENS\"}]}\n\n",
		"data: {\"candidates\":[{\"finishReason\":\"SAFETY\"}]}\n\n",
		"data: {\"error\":{\"message\":\"private provider message\"}}\n\n",
		"data: {invalid}\n\n",
	} {
		answer, err := consumeGoogle(strings.NewReader(text+ending), func(string, string) {})
		if answer != "partial answer" || err == nil || strings.Contains(err.Error(), "private provider message") {
			t.Fatalf("answer = %q, error = %v", answer, err)
		}
	}
}

func TestConsumeAnthropicStream(t *testing.T) {
	const events = `event: message_start
data: {"type":"message_start","message":{"content":[],"stop_reason":null}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Reviewing evidence."}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"signature not shown"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: content_block_start
data: {"type":"content_block_start","index":1,"content_block":{"type":"redacted_thinking","data":"encrypted"}}

event: content_block_stop
data: {"type":"content_block_stop","index":1}

event: ping
data: {"type":"ping"}

event: content_block_start
data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":"{\"summary\":\""}}

event: content_block_delta
data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"A B\""}}

event: content_block_delta
data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"}\n"}}

event: content_block_stop
data: {"type":"content_block_stop","index":2}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {"type":"message_stop"}

`
	var progress []string
	answer, err := consumeAnthropic(strings.NewReader(events), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	if err != nil || answer != "{\"summary\":\"A B\"}\n" {
		t.Fatalf("answer = %q, error = %v", answer, err)
	}
	want := []string{"thought:Reviewing evidence.", "answer:{\"summary\":\"", "answer:A B\"", "answer:}\n"}
	if !reflect.DeepEqual(progress, want) {
		t.Fatalf("progress = %v, want %v", progress, want)
	}
}

func TestConsumeAnthropicStreamPartial(t *testing.T) {
	const text = `event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial answer"}}

`
	for _, ending := range []string{
		"",
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n",
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
		"event: error\ndata: {\"type\":\"error\",\"error\":{\"message\":\"private provider message\"}}\n\n",
		"data: {invalid}\n\n",
	} {
		answer, err := consumeAnthropic(strings.NewReader(text+ending), func(string, string) {})
		if answer != "partial answer" || err == nil || strings.Contains(err.Error(), "private provider message") {
			t.Fatalf("answer = %q, error = %v", answer, err)
		}
	}
}
