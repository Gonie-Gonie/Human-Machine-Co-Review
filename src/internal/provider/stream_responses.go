package provider

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
)

// The two Responses APIs share the format of their structured text output.
// https://developers.openai.com/api/docs/guides/structured-outputs
// https://docs.grok.com/developers/model-capabilities/text/structured-outputs
func configureResponsesStream(payload map[string]any, providerID, modelID, effort string, format outputFormat) {
	base := strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest")
	// GPT-5.5 Pro's model card lists streaming as unsupported.
	if providerID == "openai" && base == "gpt-5.5-pro" {
		payload["stream"] = false
	} else {
		payload["stream"] = true
	}
	if effort != "default" {
		payload["reasoning"] = map[string]string{"effort": effort}
	}

	var structured bool
	if providerID == "openai" {
		known := slices.ContainsFunc(openAIModels(), func(m Model) bool { return m.ID == base })
		structured = known && base != "gpt-5.4-pro" && base != "gpt-5.2-pro"
		// These earlier text models also support structured output.
		switch base {
		case "gpt-4o", "gpt-4o-mini", "gpt-4.1", "gpt-4.1-mini", "gpt-4.1-nano",
			"gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5.1", "gpt-5.4-nano":
			structured = modelID != "gpt-4o-2024-05-13"
		}
		publicSummary := known && !strings.HasSuffix(base, "-pro") &&
			(strings.HasPrefix(base, "gpt-5") || strings.HasPrefix(base, "gpt-6"))
		// The key-specific discovery list may still contain earlier reasoning models.
		switch base {
		case "gpt-5", "gpt-5-mini", "gpt-5-nano", "gpt-5.1", "gpt-5.3-codex", "gpt-5.4-nano", "o3", "o3-mini", "o4-mini":
			publicSummary = true
		}
		if publicSummary && effort != "none" {
			// Public summaries are opt-in and can require organization verification.
			// Omit the effort field when the selected value is the provider default.
			reasoning := map[string]string{"summary": "auto"}
			if effort != "default" {
				reasoning["effort"] = effort
			}
			payload["reasoning"] = reasoning
		}
	} else if providerID == "xai" {
		for _, family := range []string{"grok-4.20", "grok-4.3", "grok-4.5", "grok-4.6", "grok-4.7"} {
			if base == family || strings.HasPrefix(base, family+"-") {
				structured = true
				break
			}
		}
		// Grok publishes supported reasoning summaries as streaming events without
		// needing a separate request option.
	}
	if structured && len(format.schema) != 0 {
		payload["text"] = map[string]any{"format": map[string]any{
			"type": "json_schema", "name": format.name, "strict": true, "schema": format.schema,
		}}
	}
}

type responseContent struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Refusal string `json:"refusal"`
}

func (c responseContent) visibleText() string {
	switch c.Type {
	case "output_text":
		return c.Text
	case "refusal":
		return c.Refusal
	default:
		return ""
	}
}

type responseOutputItem struct {
	Type    string            `json:"type"`
	Phase   string            `json:"phase"`
	Content []responseContent `json:"content"`
	Summary []responseContent `json:"summary"`
}

type responseStreamEvent struct {
	Type         string             `json:"type"`
	OutputIndex  int                `json:"output_index"`
	ContentIndex int                `json:"content_index"`
	SummaryIndex int                `json:"summary_index"`
	Delta        string             `json:"delta"`
	Text         string             `json:"text"`
	Refusal      string             `json:"refusal"`
	Item         responseOutputItem `json:"item"`
	Part         responseContent    `json:"part"`
	Response     struct {
		Status      string               `json:"status"`
		Output      []responseOutputItem `json:"output"`
		Model       string               `json:"model"`
		ServiceTier string               `json:"service_tier"`
		Usage       json.RawMessage      `json:"usage"`
	} `json:"response"`
}

type responseStreamItem struct {
	kind  string
	phase string
	parts map[int]*strings.Builder
}

func (item *responseStreamItem) setContent(contentIndex int, text string) {
	if text == "" {
		return
	}
	part := new(strings.Builder)
	part.WriteString(text)
	item.parts[contentIndex] = part
}

// consumeResponses accepts both OpenAI and xAI semantic Responses events.
// https://developers.openai.com/api/reference/resources/responses/streaming-events
// https://docs.grok.com/developers/model-capabilities/text/streaming
func consumeResponses(body io.Reader, emit ProgressFunc) (string, error) {
	return consumeResponsesWithUsage(body, emit, nil)
}

func consumeResponsesWithUsage(body io.Reader, emit ProgressFunc, capture *usageCapture) (string, error) {
	items := make(map[int]*responseStreamItem)
	summarized := make(map[[2]int]bool)
	commented := make(map[[2]int]bool)
	emitSummary := func(index, summaryIndex int, text string, delta bool) {
		key := [2]int{index, summaryIndex}
		if text == "" || (!delta && summarized[key]) {
			return
		}
		if !summarized[key] && len(summarized) > 0 {
			emit("thought", "\n")
		}
		summarized[key] = true
		emit("thought", text)
	}
	emitCommentary := func(index, contentIndex int, text string, delta bool) {
		key := [2]int{index, contentIndex}
		if text != "" && (delta || !commented[key]) {
			commented[key] = true
			emit("commentary", text)
		}
	}
	getItem := func(index int) *responseStreamItem {
		item := items[index]
		if item == nil {
			item = &responseStreamItem{parts: make(map[int]*strings.Builder)}
			items[index] = item
		}
		return item
	}
	setItem := func(index int, output responseOutputItem) {
		item := getItem(index)
		item.kind, item.phase = output.Type, output.Phase
		if output.Type == "reasoning" {
			for summaryIndex, summary := range output.Summary {
				if summary.Type == "summary_text" {
					emitSummary(index, summaryIndex, summary.Text, false)
				}
			}
		}
		if output.Type != "message" {
			return
		}
		for i, content := range output.Content {
			item.setContent(i, content.visibleText())
			if output.Phase == "commentary" {
				emitCommentary(index, i, content.visibleText(), false)
			}
		}
	}
	complete := errors.New("response completed")
	incomplete := errors.New("응답이 중단됐습니다. 검토 항목이나 추론 수준을 줄여 다시 시도하세요.")
	failed := errors.New("스트리밍 응답을 완료하지 못했습니다.")
	var terminalText strings.Builder
	streamErr := readSSE(body, func(event string, data []byte) error {
		if string(data) == "[DONE]" {
			return incomplete
		}
		var chunk responseStreamEvent
		if err := json.Unmarshal(data, &chunk); err != nil {
			return errors.New("스트리밍 응답을 읽을 수 없습니다.")
		}
		if chunk.Type == "" {
			chunk.Type = event
		}
		terminal := chunk.Type == "response.completed" || chunk.Type == "response.incomplete" || chunk.Type == "response.failed" || chunk.Type == "response.cancelled"
		capture.responseUsage(chunk.Response.Model, chunk.Response.ServiceTier, chunk.Response.Usage, terminal)
		switch chunk.Type {
		case "response.reasoning_summary_text.delta":
			emitSummary(chunk.OutputIndex, chunk.SummaryIndex, chunk.Delta, true)
		case "response.reasoning_summary_text.done":
			emitSummary(chunk.OutputIndex, chunk.SummaryIndex, chunk.Text, false)
		case "response.reasoning_summary_part.done":
			if chunk.Part.Type == "summary_text" {
				emitSummary(chunk.OutputIndex, chunk.SummaryIndex, chunk.Part.Text, false)
			}
		case "response.output_item.added", "response.output_item.done":
			setItem(chunk.OutputIndex, chunk.Item)
		case "response.output_text.delta", "response.refusal.delta":
			item := getItem(chunk.OutputIndex)
			if item.kind != "" && item.kind != "message" {
				return nil
			}
			part := item.parts[chunk.ContentIndex]
			if part == nil {
				part = new(strings.Builder)
				item.parts[chunk.ContentIndex] = part
			}
			part.WriteString(chunk.Delta)
			if item.phase == "commentary" {
				emitCommentary(chunk.OutputIndex, chunk.ContentIndex, chunk.Delta, true)
			} else if chunk.Delta != "" {
				emit("answer", chunk.Delta)
			}
		case "response.output_text.done", "response.refusal.done":
			text := chunk.Text
			if chunk.Type == "response.refusal.done" {
				text = chunk.Refusal
			}
			item := getItem(chunk.OutputIndex)
			item.setContent(chunk.ContentIndex, text)
			if item.phase == "commentary" {
				emitCommentary(chunk.OutputIndex, chunk.ContentIndex, text, false)
			}
		case "response.content_part.done":
			item := getItem(chunk.OutputIndex)
			item.setContent(chunk.ContentIndex, chunk.Part.visibleText())
			if item.phase == "commentary" {
				emitCommentary(chunk.OutputIndex, chunk.ContentIndex, chunk.Part.visibleText(), false)
			}
		case "response.completed", "response.incomplete", "response.failed", "response.cancelled":
			// Completion may contain full output or only status and usage. Prefer
			// its authoritative message text, avoiding a second copy of deltas.
			for i, output := range chunk.Response.Output {
				setItem(i, output)
				if output.Type == "message" && output.Phase != "commentary" {
					for _, content := range output.Content {
						terminalText.WriteString(content.visibleText())
					}
				}
			}
			if chunk.Type == "response.completed" && (chunk.Response.Status == "" || chunk.Response.Status == "completed") {
				return complete
			}
			if chunk.Type == "response.incomplete" {
				return incomplete
			}
			return failed
		case "error":
			// Error bodies can repeat request credentials and manuscript text.
			return failed
		}
		return nil
	})
	var reply strings.Builder
	if terminalText.Len() > 0 {
		reply.WriteString(terminalText.String())
	} else {
		for _, index := range slices.Sorted(maps.Keys(items)) {
			item := items[index]
			if item.phase == "commentary" || (item.kind != "" && item.kind != "message") {
				continue
			}
			for _, contentIndex := range slices.Sorted(maps.Keys(item.parts)) {
				reply.WriteString(item.parts[contentIndex].String())
			}
		}
	}
	if errors.Is(streamErr, complete) {
		if strings.TrimSpace(reply.String()) == "" {
			return reply.String(), errors.New("검토 의견이 비어 있습니다.")
		}
		return reply.String(), nil
	}
	if streamErr == nil {
		streamErr = incomplete
	}
	return reply.String(), streamErr
}
