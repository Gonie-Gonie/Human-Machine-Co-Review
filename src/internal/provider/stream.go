package provider

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
)

// ProgressFunc receives public thought summaries, commentary, answer text and status.
type ProgressFunc func(kind, text string)

const (
	maxResponseBytes = 8 << 20
	// The SSE wire format repeats event metadata, identifiers, padding and
	// sometimes final response text. Keep the 8 MiB limit for a single frame,
	// but allow enough total wire bytes for 16K small token-delta frames.
	maxStreamBytes = 16 << 20
)

const (
	statusQueued       = "응답 대기열…"
	statusGenerating   = "응답 생성 중…"
	statusReasoning    = "추론 중…"
	statusNonStreaming = "완료 응답 대기 중…"
)

// Only report phase changes, not every keepalive or repeated status event.
// The public thought/answer text is still delivered separately as it arrives.
func phaseEmitter(emit ProgressFunc) func(string) {
	var current string
	return func(phase string) {
		if phase == current {
			return
		}
		current = phase
		emit("status", phase)
	}
}

func isResponseTimeout(err error) bool {
	var timeout net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout())
}

func responseTimeout() error {
	return errors.New("응답 시간이 초과됐습니다. 다시 시도하세요.")
}

// readSSE handles multi-line data, CRLF and comments, preserving the data
// payload. The provider-specific reader checks for its terminal event.
func readSSE(body io.Reader, handle func(event string, data []byte) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 16<<10), maxResponseBytes)
	var name string
	var data []string
	size := 0
	eventSize := 0
	dispatch := func() error {
		defer func() {
			name = ""
			data = nil
			eventSize = 0
		}()
		if len(data) == 0 {
			return nil
		}
		return handle(name, []byte(strings.Join(data, "\n")))
	}
	for scanner.Scan() {
		line := scanner.Text()
		size += len(line) + 1
		eventSize += len(line) + 1
		if size > maxStreamBytes || eventSize > maxResponseBytes {
			return errors.New("응답 크기가 허용 범위를 초과했습니다.")
		}
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			name = value
		case "data":
			data = append(data, value)
		}
	}
	if err := scanner.Err(); err != nil {
		if isResponseTimeout(err) {
			return responseTimeout()
		}
		return errors.New("응답 스트림 연결이 중단됐습니다.")
	}
	return dispatch()
}

type outputFormat struct {
	name   string
	schema map[string]any
}

func reviewFormat() outputFormat {
	return outputFormat{name: "manuscript_review", schema: reviewSchema()}
}

// reviewSchema is shared by the providers that support schema-constrained
// generation. The local parser additionally checks selected names and anchors.
func reviewSchema() map[string]any {
	stringField := func() map[string]any { return map[string]any{"type": "string"} }
	array := func(items map[string]any) map[string]any {
		return map[string]any{"type": "array", "items": items}
	}
	object := func(fields []string, overrides map[string]any) map[string]any {
		properties := make(map[string]any, len(fields))
		for _, field := range fields {
			properties[field] = stringField()
		}
		for field, schema := range overrides {
			properties[field] = schema
		}
		return map[string]any{"type": "object", "required": fields, "properties": properties, "additionalProperties": false}
	}
	reference := object([]string{"startId", "endId", "startQuote", "endQuote", "summary", "relevance"}, nil)
	finding := object([]string{"title", "current", "evaluation", "revision", "references"}, map[string]any{"references": array(reference)})
	group := object([]string{"kind", "name", "findings"}, map[string]any{
		"kind":     map[string]any{"type": "string", "enum": []string{"common", "custom", "specific"}},
		"findings": array(finding),
	})
	summary := object([]string{"message", "methodologyData", "results"}, nil)
	return object([]string{"summary", "groups"}, map[string]any{"summary": summary, "groups": array(group)})
}
