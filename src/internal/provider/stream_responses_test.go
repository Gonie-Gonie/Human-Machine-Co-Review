package provider

import (
	"reflect"
	"strings"
	"testing"
)

func TestConfigureResponsesStream(t *testing.T) {
	tests := []struct {
		provider, model, effort     string
		stream, structured, summary bool
	}{
		{"openai", "gpt-6.2-sol", "medium", true, true, true},
		{"openai", "gpt-6-luna", "default", true, true, true},
		{"openai", "gpt-6-luna", "none", true, true, false},
		{"openai", "gpt-5.4-mini-2026-03-17", "low", true, true, true},
		{"openai", "gpt-5-mini-2025-08-07", "default", true, true, true},
		{"openai", "gpt-6.2-sol-latest", "default", true, true, true},
		{"openai", "gpt-5.5-pro-2026-04-23", "high", false, true, false},
		{"openai", "gpt-5.2-pro", "high", true, false, false},
		{"openai", "gpt-4.1-mini", "default", true, true, false},
		{"openai", "ft:gpt-4o-mini-2024-07-18:lab:papers:abc", "default", true, false, false},
		{"openai", "gpt-future", "default", true, false, false},
		{"xai", "grok-4.7", "medium", true, true, false},
		{"xai", "grok-4.20-beta-latest", "default", true, true, false},
		{"xai", "grok-unknown", "default", true, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.model+"/"+tc.effort, func(t *testing.T) {
			payload := map[string]any{}
			configureResponsesStream(payload, tc.provider, tc.model, tc.effort, reviewFormat())
			if payload["stream"] != tc.stream {
				t.Fatalf("wrong stream setting: %+v", payload)
			}
			if (payload["text"] != nil) != tc.structured {
				t.Fatalf("wrong structured-output setting: %+v", payload)
			}
			reasoning, _ := payload["reasoning"].(map[string]string)
			if (reasoning["summary"] == "auto") != tc.summary {
				t.Fatalf("wrong public reasoning summary setting: %+v", payload)
			}
			if tc.effort != "default" && reasoning["effort"] != tc.effort || tc.effort == "default" && reasoning["effort"] != "" {
				t.Fatalf("reasoning effort changed: %+v", payload)
			}
		})
	}
}

func responsesSSE(events ...string) string {
	return "data: " + strings.Join(events, "\n\ndata: ") + "\n\n"
}

func TestResponsesStreamPreservesPublicAnswer(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","encrypted_content":"private-signature"}}`,
		`{"type":"response.reasoning_text.delta","output_index":0,"delta":"hidden reasoning"}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"검토 "}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"중"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"검토 중"}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"commentary"}}`,
		`{"type":"response.output_text.delta","output_index":1,"content_index":0,"delta":"진행 중"}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":2,"content_index":0,"delta":"{\"summary\":"}`,
		`{"type":"response.output_text.delta","output_index":2,"content_index":0,"delta":"\"한글\"}"}`,
		`{"type":"response.output_text.done","output_index":2,"content_index":0,"text":"{\"summary\":\"한글\"}"}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning"},{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"진행 중"}]},{"type":"message","phase":"final_answer","content":[{"type":"output_text","text":"{\"summary\":\"한글\"}"}]}]}}`,
	)
	var progress []string
	got, err := consumeResponses(strings.NewReader(stream), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	want := []string{"thought:검토 ", "thought:중", "commentary:진행 중", `answer:{"summary":`, `answer:"한글"}`}
	if err != nil || got != `{"summary":"한글"}` || !reflect.DeepEqual(progress, want) {
		t.Fatalf("reply=%q progress=%#v err=%v", got, progress, err)
	}
}

func TestResponsesPublicSummaryAndCommentaryFallbacks(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.reasoning_text.delta","output_index":0,"delta":"private"}`,
		`{"type":"response.reasoning_summary_part.done","output_index":0,"summary_index":0,"part":{"type":"summary_text","text":"Checking citation"}}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"Checking citation"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","summary":[{"type":"summary_text","text":"Checking citation"},{"type":"summary_text","text":"Preparing response"}]}}`,
		`{"type":"response.output_item.done","output_index":1,"item":{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"Almost done"}]}}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":2,"delta":"Final review"}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var progress []string
	got, err := consumeResponses(strings.NewReader(stream), func(kind, text string) { progress = append(progress, kind+":"+text) })
	want := []string{"thought:Checking citation", "thought:\n", "thought:Preparing response", "commentary:Almost done", "answer:Final review"}
	if err != nil || got != "Final review" || !reflect.DeepEqual(progress, want) {
		t.Fatalf("reply=%q progress=%q err=%v", got, progress, err)
	}
}

func TestResponsesStreamUsesFinalOrderAndCompletionVariants(t *testing.T) {
	noop := func(string, string) {}
	stream := responsesSSE(
		`{"type":"response.output_text.delta","output_index":2,"content_index":1,"delta":"tail"}`,
		`{"type":"response.output_text.delta","output_index":2,"content_index":0,"delta":"head"}`,
		`{"type":"response.completed","response":{"status":"completed","usage":{"output_tokens":2}}}`,
	)
	reply, err := consumeResponses(strings.NewReader(stream), noop)
	if reply != "headtail" || err != nil {
		t.Fatalf("status-only completion reply=%q, err=%v", reply, err)
	}

	stream = responsesSSE(
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"partial"}`,
		`{"type":"response.output_text.delta","output_index":0,"content_index":1,"delta":"stale extra part"}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"actual final"}]}]}}`,
	)
	reply, err = consumeResponses(strings.NewReader(stream), noop)
	if reply != "actual final" || err != nil {
		t.Fatalf("full completion reply=%q, err=%v", reply, err)
	}
}

func TestResponsesStreamPreservesIncompleteAndRefusal(t *testing.T) {
	noop := func(string, string) {}
	for _, tail := range []string{
		"",
		responsesSSE(`{"type":"response.incomplete","response":{"status":"incomplete"}}`),
		responsesSSE(`{"type":"error","message":"sensitive internal data"}`),
		responsesSSE("[DONE]"),
		responsesSSE("broken json"),
	} {
		stream := responsesSSE(`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"partial answer"}`) + tail
		got, err := consumeResponses(strings.NewReader(stream), noop)
		if got != "partial answer" || err == nil || strings.Contains(err.Error(), "sensitive") {
			t.Fatalf("interrupted reply=%q, err=%v", got, err)
		}
	}
	stream := responsesSSE(
		`{"type":"response.refusal.delta","output_index":0,"content_index":0,"delta":"I cannot "}`,
		`{"type":"response.refusal.delta","output_index":0,"content_index":0,"delta":"answer."}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"refusal","refusal":"I cannot answer."}]}]}}`,
	)
	if got, err := consumeResponses(strings.NewReader(stream), noop); got != "I cannot answer." || err != nil {
		t.Fatalf("refusal reply=%q, err=%v", got, err)
	}
}
