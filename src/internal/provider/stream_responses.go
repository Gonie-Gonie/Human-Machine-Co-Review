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
func responsesCanStream(providerID, modelID string) bool {
	base := strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest")
	// GPT-5.5 Pro's model card lists streaming as unsupported.
	return providerID != "openai" || base != "gpt-5.5-pro"
}

func configureResponsesStream(payload map[string]any, providerID, modelID, effort string, format outputFormat) {
	base := strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest")
	payload["stream"] = responsesCanStream(providerID, modelID)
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
		// A new text-model alias in the account's discovery list may precede
		// the offline catalog. Request public summaries for GPT-6 variants;
		// explicit unsupported-summary rejections are handled by the caller.
		if openAITextModel(base) && !strings.HasSuffix(base, "-pro") &&
			(strings.HasPrefix(base, "gpt-6-") || strings.HasPrefix(base, "gpt-6.")) {
			publicSummary = true
		}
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
	SummaryIndex *int               `json:"summary_index"`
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

func (event responseStreamEvent) reasoningPartIndex() int {
	if event.SummaryIndex != nil {
		return *event.SummaryIndex
	}
	// Grok's documented reasoning_text alias can carry content_index.
	return event.ContentIndex
}

type responseStreamItem struct {
	kind  string
	phase string
	parts map[int]*strings.Builder
}

func (item *responseStreamItem) content(contentIndex int) *strings.Builder {
	part := item.parts[contentIndex]
	if part == nil {
		part = new(strings.Builder)
		item.parts[contentIndex] = part
	}
	return part
}

// Public summary and commentary text may arrive in deltas and in cumulative
// snapshots. Send only new text from snapshots, so finishing an existing part
// does not discard the remainder or repeat the text already displayed.
type responseProgressText struct {
	text        strings.Builder
	deltaSource string
}

func (p *responseProgressText) update(text string, delta bool, source string) string {
	if text == "" {
		return ""
	}
	if delta {
		// xAI documents two event names for one public summary stream. If both
		// appear for a part, do not concatenate duplicate delta streams.
		if p.deltaSource != "" && p.deltaSource != source {
			return ""
		}
		p.deltaSource = source
		p.text.WriteString(text)
		return text
	}
	previous := p.text.String()
	if strings.HasPrefix(text, previous) {
		suffix := text[len(previous):]
		p.text.WriteString(suffix)
		return suffix
	}
	if strings.HasPrefix(previous, text) {
		return ""
	}
	// A changed snapshot is the authoritative public text. A line break
	// starts a new visible progress message instead of merging the two.
	p.text.Reset()
	p.text.WriteString(text)
	return "\n" + text
}

// consumeResponses accepts both OpenAI and xAI semantic Responses events.
// https://developers.openai.com/api/reference/resources/responses/streaming-events
// https://docs.grok.com/developers/model-capabilities/text/streaming
func consumeResponses(body io.Reader, emit ProgressFunc) (string, error) {
	return consumeResponsesWithUsage(body, emit, nil)
}

func consumeResponsesWithUsage(body io.Reader, emit ProgressFunc, capture *usageCapture) (string, error) {
	return consumeResponsesForModel(body, emit, capture, "", "")
}

func consumeResponsesForModel(body io.Reader, emit ProgressFunc, capture *usageCapture, providerID, modelID string) (string, error) {
	// OpenAI's internal reasoning remains private. Only the Grok 4.7
	// summarized-reasoning guide documents reasoning_text as a public alias.
	// https://docs.grok.com/developers/model-capabilities/text/reasoning#summarized-reasoning-content
	grokSummaryAlias := providerID == "xai" && strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest") == "grok-4.7"
	var currentStatus string
	phase := func(status string) {
		if currentStatus != status {
			currentStatus = status
			emit("status", status)
		}
	}
	var hasStartedThinking bool
	reasoningStarted := func() {
		if !hasStartedThinking {
			phase(statusReasoning)
			hasStartedThinking = true
		}
	}
	messageStarted := func() {
		// Reasoning may resume after an interleaved assistant message.
		currentStatus = ""
		hasStartedThinking = false
	}
	items := make(map[int]*responseStreamItem)
	summarized := make(map[[2]int]*responseProgressText)
	commented := make(map[[2]int]*responseProgressText)
	emitSummary := func(index, summaryIndex int, text string, delta bool, source string) {
		key := [2]int{index, summaryIndex}
		if text == "" {
			return
		}
		part := summarized[key]
		if part == nil {
			if len(summarized) > 0 {
				emit("thought", "\n")
			}
			part = new(responseProgressText)
			summarized[key] = part
		}
		if fragment := part.update(text, delta, source); fragment != "" {
			hasStartedThinking = true
			emit("thought", fragment)
		}
	}
	emitCommentary := func(index, contentIndex int, text string, delta bool) {
		key := [2]int{index, contentIndex}
		if text == "" {
			return
		}
		part := commented[key]
		if part == nil {
			if len(commented) > 0 {
				emit("commentary", "\n")
			}
			part = new(responseProgressText)
			commented[key] = part
		}
		if fragment := part.update(text, delta, ""); fragment != "" {
			messageStarted()
			emit("commentary", fragment)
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
	setContent := func(index, contentIndex int, text string, delta bool) {
		if text == "" {
			return
		}
		item := getItem(index)
		if item.kind != "" && item.kind != "message" {
			return
		}
		part := item.content(contentIndex)
		if item.phase == "commentary" {
			emitCommentary(index, contentIndex, text, delta)
		} else {
			if delta {
				messageStarted()
				emit("answer", text)
			} else if previous := part.String(); strings.HasPrefix(text, previous) && len(text) > len(previous) {
				messageStarted()
				emit("answer", text[len(previous):])
			}
		}
		if !delta {
			part.Reset()
		}
		part.WriteString(text)
	}
	setItem := func(index int, output responseOutputItem) *responseStreamItem {
		item := getItem(index)
		if output.Type != "" {
			item.kind = output.Type
		}
		previousPhase := item.phase
		if output.Phase != "" {
			item.phase = output.Phase
		}
		if item.kind == "reasoning" {
			for summaryIndex, summary := range output.Summary {
				if summary.Type == "summary_text" {
					emitSummary(index, summaryIndex, summary.Text, false, "")
				}
			}
		}
		if item.kind != "message" {
			return item
		}
		// Some snapshots supply the phase later than the first text deltas.
		// Recover their public commentary from the saved content at that point.
		if item.phase == "commentary" && previousPhase != "commentary" {
			for _, i := range slices.Sorted(maps.Keys(item.parts)) {
				emitCommentary(index, i, item.parts[i].String(), false)
			}
		}
		for i, content := range output.Content {
			setContent(index, i, content.visibleText(), false)
		}
		return item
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
		case "response.created":
			if chunk.Response.Status == "queued" {
				phase(statusQueued)
			} else if chunk.Response.Status == "in_progress" {
				phase(statusGenerating)
			}
		case "response.queued":
			phase(statusQueued)
		case "response.in_progress":
			phase(statusGenerating)
		case "response.reasoning_summary_text.delta":
			emitSummary(chunk.OutputIndex, chunk.reasoningPartIndex(), chunk.Delta, true, chunk.Type)
		case "response.reasoning_text.delta":
			if grokSummaryAlias {
				emitSummary(chunk.OutputIndex, chunk.reasoningPartIndex(), chunk.Delta, true, chunk.Type)
			}
		case "response.reasoning_summary_text.done":
			emitSummary(chunk.OutputIndex, chunk.reasoningPartIndex(), chunk.Text, false, "")
		case "response.reasoning_summary_part.added":
			if chunk.Part.Type == "summary_text" {
				reasoningStarted()
				emitSummary(chunk.OutputIndex, chunk.reasoningPartIndex(), chunk.Part.Text, false, "")
			}
		case "response.reasoning_summary_part.done":
			if chunk.Part.Type == "summary_text" {
				emitSummary(chunk.OutputIndex, chunk.reasoningPartIndex(), chunk.Part.Text, false, "")
			}
		case "response.output_item.added":
			if chunk.Item.Type == "reasoning" {
				reasoningStarted()
			}
			setItem(chunk.OutputIndex, chunk.Item)
		case "response.output_item.done":
			setItem(chunk.OutputIndex, chunk.Item)
		case "response.output_text.delta", "response.refusal.delta":
			setContent(chunk.OutputIndex, chunk.ContentIndex, chunk.Delta, true)
		case "response.output_text.done", "response.refusal.done":
			text := chunk.Text
			if chunk.Type == "response.refusal.done" {
				text = chunk.Refusal
			}
			setContent(chunk.OutputIndex, chunk.ContentIndex, text, false)
		case "response.content_part.added", "response.content_part.done":
			setContent(chunk.OutputIndex, chunk.ContentIndex, chunk.Part.visibleText(), false)
		case "response.completed", "response.incomplete", "response.failed", "response.cancelled":
			// Completion may contain full output or only status and usage. Prefer
			// its authoritative message text, avoiding a second copy of deltas.
			for i, output := range chunk.Response.Output {
				item := setItem(i, output)
				if item.kind == "message" && item.phase != "commentary" {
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
