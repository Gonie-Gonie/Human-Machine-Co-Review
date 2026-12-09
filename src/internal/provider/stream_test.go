package provider

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestReadSSEPreservesData(t *testing.T) {
	input := ":keepalive\r\nevent: first\r\ndata:  leading space\r\ndata: second line\r\n\r\ndata: [DONE]\n\n"
	var got [][2]string
	err := readSSE(strings.NewReader(input), func(name string, data []byte) error {
		got = append(got, [2]string{name, string(data)})
		return nil
	})
	want := [][2]string{{"first", " leading space\nsecond line"}, {"", "[DONE]"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("events: %q, %v", got, err)
	}
}

func TestResponseBodyTimeoutPreservesPartialAnswer(t *testing.T) {
	reader, writer := io.Pipe()
	go func() {
		_, _ = io.WriteString(writer, responsesSSE(`{"type":"response.output_text.delta","delta":"partial response"}`))
		_ = writer.CloseWithError(context.DeadlineExceeded)
	}()
	defer reader.Close()
	reply, err := consumeResponses(reader, func(string, string) {})
	if reply != "partial response" || err == nil || err.Error() != responseTimeout().Error() {
		t.Fatalf("partial reply=%q, err=%v", reply, err)
	}
}

func TestLongSSEStreamToleratesWireOverhead(t *testing.T) {
	// A large number of small text events can exceed the previous 8 MiB wire
	// cap even though the actual model output is small.
	const tokens = 16384
	event := `{"type":"response.output_text.delta","delta":"x","obfuscation":"` + strings.Repeat("p", 480) + `"}`
	stream := strings.Repeat(responsesSSE(event), tokens) +
		responsesSSE(`{"type":"response.completed","response":{"status":"completed"}}`)
	if len(stream) <= maxResponseBytes || len(stream) >= maxStreamBytes {
		t.Fatal("test must exceed old wire limit without exceeding new one")
	}
	reply, err := consumeResponses(strings.NewReader(stream), func(string, string) {})
	if err != nil || reply != strings.Repeat("x", tokens) {
		t.Fatalf("long stream reply length=%d, err=%v", len(reply), err)
	}
}

func TestSSEWireBounds(t *testing.T) {
	for _, stream := range []string{
		strings.Repeat("data: "+strings.Repeat("x", 1024)+"\n", maxResponseBytes/1024+1) + "\n",
		strings.Repeat("data: "+strings.Repeat("x", 1024)+"\n\n", maxStreamBytes/1024+1),
	} {
		err := readSSE(strings.NewReader(stream), func(string, []byte) error { return nil })
		if err == nil {
			t.Fatal("oversized SSE stream or frame was accepted")
		}
	}
}
