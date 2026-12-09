package provider

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Streaming and JSON mode use the same GenerateContentRequest configuration.
// Model-specific features are enabled only where documented. Gemma's public
// API documents thinking levels, but does not document summary or JSON mode.
func configureGoogleStream(config map[string]any, modelID, effort string, format outputFormat) {
	knownGemini := strings.HasPrefix(modelID, "gemini-") &&
		len(modelForID(modelID, "", googleModels()).Efforts) > 1
	thinking := make(map[string]any)
	if effort != "default" {
		thinking["thinkingLevel"] = effort
	}
	knownSummary := knownGemini
	// Key-specific model discovery may expose documented thinking models
	// outside the offline catalog. Their default-only local effort setting
	// does not imply they lack thinking; the deprecated 3.5/3.7 Flash IDs
	// route to thinking-enabled successors.
	switch modelDate.ReplaceAllString(modelID, "") {
	case "gemini-4-argon", "gemini-3.5-flash", "gemini-3.7-flash",
		"gemini-flash-latest", "gemini-2.5-pro", "gemini-2.5-flash", "gemini-2.5-flash-lite":
		knownSummary = true
	}
	if knownSummary {
		thinking["includeThoughts"] = true
	}
	if knownGemini && len(format.schema) != 0 {
		config["responseMimeType"] = "application/json"
		config["responseJsonSchema"] = format.schema
	}
	if len(thinking) > 0 {
		config["thinkingConfig"] = thinking
	}
}

func configureAnthropicStream(payload map[string]any, modelID, effort string, format outputFormat) {
	payload["stream"] = true
	output := make(map[string]any)
	if effort != "default" {
		output["effort"] = effort
	}

	base := strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest")
	known := false
	adaptive := false
	for _, model := range anthropicModels() {
		if model.ID == modelID || model.ID == base || modelDate.ReplaceAllString(model.ID, "") == base {
			known = true
			adaptive = len(model.Efforts) > 1
			break
		}
	}
	switch base {
	case "claude-mythos-5-2", "claude-mythos-5-1", "claude-mythos-5", "claude-mythos-preview":
		adaptive = true
	}
	if known && len(format.schema) != 0 {
		output["format"] = map[string]any{"type": "json_schema", "schema": format.schema}
	}
	if adaptive {
		payload["thinking"] = map[string]string{"type": "adaptive", "display": "summarized"}
	}
	if len(output) > 0 {
		payload["output_config"] = output
	}
}

func consumeGoogle(body io.Reader, emit ProgressFunc) (string, error) {
	return consumeGoogleWithUsage(body, emit, nil)
}

func consumeGoogleWithUsage(body io.Reader, emit ProgressFunc, capture *usageCapture) (string, error) {
	var answer strings.Builder
	var finishReason string
	var hasThought bool
	phase := phaseEmitter(emit)
	err := readSSE(body, func(event string, data []byte) error {
		if event == "error" {
			return errors.New("Google 응답 스트림에서 오류가 발생했습니다.")
		}
		var chunk struct {
			Candidates []struct {
				Index        int           `json:"index"`
				Content      geminiContent `json:"content"`
				FinishReason string        `json:"finishReason"`
			} `json:"candidates"`
			PromptFeedback struct {
				BlockReason string `json:"blockReason"`
			} `json:"promptFeedback"`
			Error         json.RawMessage `json:"error"`
			ModelVersion  string          `json:"modelVersion"`
			UsageMetadata json.RawMessage `json:"usageMetadata"`
		}
		if err := json.Unmarshal(data, &chunk); err != nil {
			return errors.New("Google 응답 스트림의 형식이 올바르지 않습니다.")
		}
		accounting := capture.googleUsage(chunk.ModelVersion, chunk.UsageMetadata)
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return errors.New("Google 응답 스트림에서 오류가 발생했습니다.")
		}
		if chunk.PromptFeedback.BlockReason != "" && chunk.PromptFeedback.BlockReason != "BLOCK_REASON_UNSPECIFIED" {
			capture.finishGoogle(accounting)
			return errors.New("Google에서 요청 처리를 중단했습니다.")
		}
		for _, candidate := range chunk.Candidates {
			if candidate.Index != 0 {
				continue
			}
			for _, part := range candidate.Content.Parts {
				// The first thinking part may have no public summary text yet.
				if part.Thought && !hasThought {
					hasThought = true
					if part.Text == "" {
						phase(statusReasoning)
					}
				}
				if part.Text == "" {
					continue
				}
				if part.Thought {
					emit("thought", part.Text)
				} else {
					answer.WriteString(part.Text)
					emit("answer", part.Text)
				}
			}
			if candidate.FinishReason != "" && candidate.FinishReason != "FINISH_REASON_UNSPECIFIED" {
				finishReason = candidate.FinishReason
				capture.finishGoogle(accounting)
			}
		}
		return nil
	})
	if err != nil {
		return answer.String(), err
	}
	if finishReason == "MAX_TOKENS" {
		return answer.String(), errors.New("출력 한도에 도달해 Google 응답이 중단됐습니다.")
	}
	if finishReason != "STOP" {
		return answer.String(), errors.New("Google 응답이 완료되지 않았습니다.")
	}
	return answer.String(), nil
}

func consumeAnthropic(body io.Reader, emit ProgressFunc) (string, error) {
	return consumeAnthropicWithUsage(body, emit, nil)
}

func consumeAnthropicWithUsage(body io.Reader, emit ProgressFunc, capture *usageCapture) (string, error) {
	blocks := make(map[int]string)
	var answer strings.Builder
	var stopReason string
	completed := false
	phase := phaseEmitter(emit)
	streamComplete := errors.New("message completed")
	err := readSSE(body, func(event string, data []byte) error {
		var frame struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Message struct {
				Model string          `json:"model"`
				Usage json.RawMessage `json:"usage"`
			} `json:"message"`
			Usage        json.RawMessage `json:"usage"`
			ContentBlock struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"content_block"`
			Delta struct {
				Type       string `json:"type"`
				Text       string `json:"text"`
				Thinking   string `json:"thinking"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
		}
		if err := json.Unmarshal(data, &frame); err != nil {
			return errors.New("Claude 응답 스트림의 형식이 올바르지 않습니다.")
		}
		if frame.Type == "" {
			frame.Type = event
		}
		if event == "error" || frame.Type == "error" {
			return errors.New("Claude 응답 스트림에서 오류가 발생했습니다.")
		}
		switch frame.Type {
		case "message_start":
			phase(statusGenerating)
			capture.anthropicUsage(frame.Message.Model, frame.Message.Usage, false)
		case "content_block_start":
			blocks[frame.Index] = frame.ContentBlock.Type
			switch frame.ContentBlock.Type {
			case "text":
				if text := frame.ContentBlock.Text; text != "" {
					answer.WriteString(text)
					emit("answer", text)
				}
			case "thinking":
				phase(statusReasoning)
				if text := frame.ContentBlock.Thinking; text != "" {
					emit("thought", text)
				}
			case "redacted_thinking":
				// A redacted block indicates reasoning but never exposes its data.
				phase(statusReasoning)
			}
		case "content_block_delta":
			switch frame.Delta.Type {
			case "text_delta":
				if blocks[frame.Index] == "text" && frame.Delta.Text != "" {
					answer.WriteString(frame.Delta.Text)
					emit("answer", frame.Delta.Text)
				}
			case "thinking_delta":
				if blocks[frame.Index] == "thinking" && frame.Delta.Thinking != "" {
					emit("thought", frame.Delta.Thinking)
				}
			}
		case "content_block_stop":
			delete(blocks, frame.Index)
		case "message_delta":
			capture.anthropicUsage("", frame.Usage, true)
			if frame.Delta.StopReason != "" {
				stopReason = frame.Delta.StopReason
				capture.finishAnthropic()
			}
		case "message_stop":
			completed = true
			capture.finishAnthropic()
			// This is the final event. Do not wait for the HTTP stream to close.
			return streamComplete
		}
		return nil
	})
	if err != nil && !errors.Is(err, streamComplete) {
		return answer.String(), err
	}
	if stopReason == "max_tokens" {
		return answer.String(), errors.New("출력 한도에 도달해 Claude 응답이 중단됐습니다.")
	}
	if !completed || (stopReason != "end_turn" && stopReason != "stop_sequence") {
		return answer.String(), errors.New("Claude 응답이 완료되지 않았습니다.")
	}
	return answer.String(), nil
}
