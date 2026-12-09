package provider

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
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
		{"openai", "gpt-6.2-sol-preview", "default", true, false, true},
		{"openai", "gpt-6.2-sol-preview", "none", true, false, false},
		{"openai", "gpt-6.2-sol-audio", "default", true, false, false},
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
	want := []string{"status:" + statusReasoning, "thought:검토 ", "thought:중", "commentary:진행 중", `answer:{"summary":`, `answer:"한글"}`}
	if err != nil || got != `{"summary":"한글"}` || !reflect.DeepEqual(progress, want) {
		t.Fatalf("reply=%q progress=%#v err=%v", got, progress, err)
	}
}

func TestResponsesProgressBeforeFinal(t *testing.T) {
	// Keep the connection open and send each phase separately: the callback
	// must arrive before the final text, not after EOF.
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		reader.Close()
		writer.Close()
	})
	progress := make(chan string, 16)
	result := make(chan struct {
		reply string
		err   error
	}, 1)
	go func() {
		reply, err := consumeResponses(reader, func(kind, text string) {
			progress <- kind + ":" + text
		})
		result <- struct {
			reply string
			err   error
		}{reply, err}
	}()
	send := func(want string, events ...string) {
		t.Helper()
		written := make(chan error, 1)
		go func() {
			_, err := io.WriteString(writer, responsesSSE(events...))
			written <- err
		}()
		select {
		case err := <-written:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("stream reader stalled")
		}
		select {
		case got := <-progress:
			if got != want {
				t.Fatalf("progress = %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no progress for %q", want)
		}
	}
	send("status:"+statusQueued,
		`{"type":"response.created","response":{"status":"queued"}}`,
		`{"type":"response.queued","response":{"status":"queued"}}`)
	send("status:"+statusGenerating, `{"type":"response.in_progress","response":{"status":"in_progress"}}`)
	send("status:"+statusReasoning, `{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","encrypted_content":"not visible"}}`)
	send("thought:Public summary",
		`{"type":"response.reasoning_text.delta","output_index":0,"delta":"private text"}`,
		`{"type":"response.reasoning_summary_part.added","output_index":0,"summary_index":0,"part":{"type":"summary_text","text":"Public summary"}}`)
	send("thought: fragment", `{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":" fragment"}`)
	send("answer:Final text",
		`{"type":"response.reasoning_summary_part.done","output_index":0,"summary_index":0,"part":{"type":"summary_text","text":"Public summary fragment"}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":1,"delta":"Final text"}`,
		`{"type":"response.completed","response":{"status":"completed"}}`)
	select {
	case got := <-result:
		if got.reply != "Final text" || got.err != nil || len(progress) != 0 {
			t.Fatalf("reply = %+v, remaining progress = %d", got, len(progress))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reader did not stop on terminal event")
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

func TestResponsesPublicSnapshotsCompleteDeltas(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning"}}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"Checking"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"Checking the citations"}`,
		`{"type":"response.reasoning_summary_part.done","output_index":0,"summary_index":0,"part":{"type":"summary_text","text":"Checking the citations"}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"commentary"}}`,
		`{"type":"response.content_part.added","output_index":1,"content_index":0,"part":{"type":"output_text","text":"Comparing"}}`,
		`{"type":"response.output_text.delta","output_index":1,"content_index":0,"delta":" figures"}`,
		`{"type":"response.output_text.done","output_index":1,"content_index":0,"text":"Comparing figures to results"}`,
		`{"type":"response.output_item.done","output_index":1,"item":{"type":"message","content":[{"type":"output_text","text":"Comparing figures to results"}]}}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.content_part.added","output_index":2,"part":{"type":"output_text","text":"Final"}}`,
		`{"type":"response.content_part.done","output_index":2,"part":{"type":"output_text","text":"Final review"}}`,
		`{"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"Checking the citations"}]},{"type":"message","content":[{"type":"output_text","text":"Comparing figures to results"}]},{"type":"message","content":[{"type":"output_text","text":"Final review"}]}]}}`,
	)
	var progress []string
	got, err := consumeResponses(strings.NewReader(stream), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	want := []string{"status:" + statusReasoning, "thought:Checking", "thought: the citations",
		"commentary:Comparing", "commentary: figures", "commentary: to results", "answer:Final", "answer: review"}
	if err != nil || got != "Final review" || !reflect.DeepEqual(progress, want) {
		t.Fatalf("reply=%q progress=%q err=%v", got, progress, err)
	}
}

func TestResponsesLateCommentaryPhaseRecoversPublicText(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"message"}}`,
		`{"type":"response.output_text.delta","output_index":0,"delta":"Working on the evidence"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","phase":"commentary","content":[{"type":"output_text","text":"Working on the evidence"}]}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"reasoning","encrypted_content":"private text"}}`,
		`{"type":"response.reasoning_text.delta","output_index":1,"delta":"more private text"}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.done","output_index":2,"text":"Final review"}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var progress []string
	got, err := consumeResponses(strings.NewReader(stream), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	want := []string{"answer:Working on the evidence", "commentary:Working on the evidence",
		"status:" + statusReasoning, "answer:Final review"}
	if err != nil || got != "Final review" || !reflect.DeepEqual(progress, want) {
		t.Fatalf("reply=%q progress=%q err=%v", got, progress, err)
	}
}

func TestResponsesGrok47PublicSummaryAlias(t *testing.T) {
	for _, tc := range []struct {
		provider, model string
		alias           bool
	}{
		{"xai", "grok-4.7", true},
		{"xai", "grok-4.7-latest", true},
		{"xai", "grok-4.6", false},
		{"xai", "grok-unknown", false},
		{"openai", "gpt-6.2-sol", false},
	} {
		t.Run(tc.provider+"/"+tc.model, func(t *testing.T) {
			stream := responsesSSE(
				`{"type":"response.reasoning_text.delta","output_index":0,"content_index":0,"delta":"Checking"}`,
				`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"Checking"}`,
				`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":" results"}`,
				`{"type":"response.reasoning_text.delta","output_index":0,"content_index":0,"delta":" results"}`,
				`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"Checking results"}`,
				`{"type":"response.reasoning_text.delta","output_index":0,"content_index":1,"delta":"Alias only"}`,
				`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"final_answer"}}`,
				`{"type":"response.output_text.delta","output_index":1,"delta":"Final"}`,
				`{"type":"response.completed","response":{"status":"completed"}}`,
			)
			var progress []string
			got, err := consumeResponsesForModel(strings.NewReader(stream), func(kind, text string) {
				progress = append(progress, kind+":"+text)
			}, nil, tc.provider, tc.model)
			want := []string{"thought:Checking", "thought: results"}
			if tc.alias {
				want = append(want, "thought:\n", "thought:Alias only")
			}
			want = append(want, "answer:Final")
			if err != nil || got != "Final" || !reflect.DeepEqual(progress, want) {
				t.Fatalf("reply=%q progress=%q err=%v", got, progress, err)
			}
		})
	}
}

func TestResponsesReasoningStatusResumesAfterCommentary(t *testing.T) {
	stream := responsesSSE(
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning"}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","phase":"commentary"}}`,
		`{"type":"response.output_text.delta","output_index":1,"delta":"Comparing data"}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"reasoning"}}`,
		`{"type":"response.reasoning_summary_part.added","output_index":2,"part":{"type":"summary_text","text":""}}`,
		`{"type":"response.output_item.added","output_index":3,"item":{"type":"message","phase":"final_answer"}}`,
		`{"type":"response.output_text.delta","output_index":3,"delta":"Final"}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var progress []string
	got, err := consumeResponses(strings.NewReader(stream), func(kind, text string) {
		progress = append(progress, kind+":"+text)
	})
	want := []string{"status:" + statusReasoning, "commentary:Comparing data",
		"status:" + statusReasoning, "answer:Final"}
	if err != nil || got != "Final" || !reflect.DeepEqual(progress, want) {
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
