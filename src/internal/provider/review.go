package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type part struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiContent struct {
	Parts []part `json:"parts"`
}

func Review(ctx context.Context, providerID, modelID, effort, key string, segments []prompts.Segment, selected prompts.Selection, customItems []prompts.CustomItem, lists ModelLists, emit ProgressFunc, personal ...string) (prompts.ReviewResult, error) {
	return review(ctx, http.DefaultTransport, providerID, modelID, effort, key, segments, selected, customItems, lists, emit, personal...)
}

func review(ctx context.Context, transport http.RoundTripper, providerID, modelID, effort, key string, segments []prompts.Segment, selected prompts.Selection, customItems []prompts.CustomItem, lists ModelLists, emit ProgressFunc, personal ...string) (prompts.ReviewResult, error) {
	system, user, err := prompts.ReviewRequest(segments, selected, customItems, personal...)
	if err != nil {
		return prompts.ReviewResult{}, err
	}
	reply, err := generate(ctx, transport, providerID, modelID, effort, key, user, system, reviewFormat(), lists, emit)
	if err != nil {
		if strings.TrimSpace(reply) != "" {
			return prompts.ReviewResult{Warning: err.Error(), Raw: reply}, nil
		}
		return prompts.ReviewResult{}, err
	}
	result, err := prompts.ParseReviewResult(reply, segments, selected, customItems)
	if err != nil {
		return prompts.ReviewResult{Warning: err.Error(), Raw: reply}, nil
	}
	return result, nil
}

func generate(ctx context.Context, transport http.RoundTripper, providerID, modelID, effort, key, user, system string, format outputFormat, lists ModelLists, emit ProgressFunc) (string, error) {
	if err := lists.Validate(providerID, modelID, effort); err != nil {
		return "", err
	}
	if strings.TrimSpace(key) == "" {
		return "", errors.New("이 회사의 API 키를 저장하세요.")
	}
	if emit == nil {
		emit = func(string, string) {}
	}

	req, err := newRequest(ctx, providerID, modelID, effort, key, user, system, format)
	if err != nil {
		return "", errors.New("검토 요청을 준비할 수 없습니다.")
	}
	// A non-streaming model can take a long time before returning any body.
	// Do not promise thought summaries for a model without a streaming API.
	if (providerID == "openai" || providerID == "xai") && !responsesCanStream(providerID, modelID) {
		emit("status", statusNonStreaming)
	}
	client := http.Client{
		Transport: transport,
		Timeout:   10 * time.Minute,
		// A redirect can send custom authentication headers or the draft to a second host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var capture *usageCapture
	if report, _ := ctx.Value(usageKey{}).(func(Usage)); report != nil {
		capture = &usageCapture{base: Usage{Provider: providerID, Model: modelID}}
		defer func() { report(capture.result()) }()
	}
	resp, err := sendReviewRequest(&client, req, providerID, emit)
	if err != nil {
		if isResponseTimeout(err) {
			return "", responseTimeout()
		}
		return "", errors.New("네트워크 연결을 확인하세요.")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Provider error bodies can echo request data and credentials.
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "", errors.New("API 키와 모델 접근 권한을 확인하세요.")
		case http.StatusTooManyRequests:
			return "", errors.New("요청 한도에 도달했습니다.")
		default:
			return "", fmt.Errorf("검토 요청 실패 (HTTP %d)", resp.StatusCode)
		}
	}
	reply, err := readReviewReplyForModel(providerID, modelID, resp, emit, capture)
	if err != nil {
		return reply, err
	}
	if strings.TrimSpace(reply) == "" {
		return "", errors.New("검토 의견이 비어 있습니다.")
	}
	return reply, nil
}

// Some OpenAI accounts can generate answers but are not permitted to request
// reasoning summaries. Only retry an explicit pre-generation parameter rejection.
func sendReviewRequest(client *http.Client, req *http.Request, providerID string, emit ProgressFunc) (*http.Response, error) {
	resp, err := client.Do(req)
	if err != nil || providerID != "openai" || (resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusForbidden) {
		return resp, err
	}
	var rejection struct {
		Error struct {
			Param   string `json:"param"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&rejection) != nil {
		return resp, nil
	}
	message := strings.ToLower(rejection.Error.Message)
	if rejection.Error.Param != "reasoning.summary" &&
		!(strings.Contains(message, "reasoning summar") && strings.Contains(message, "verif")) &&
		!(strings.Contains(message, "reasoning.summary") && (strings.Contains(message, "not support") || strings.Contains(message, "unsupported"))) {
		return resp, nil
	}
	if req.GetBody == nil {
		return resp, nil
	}
	body, err := req.GetBody()
	if err != nil {
		return resp, nil
	}
	defer body.Close()
	var payload map[string]any
	if json.NewDecoder(body).Decode(&payload) != nil {
		return resp, nil
	}
	reasoning, ok := payload["reasoning"].(map[string]any)
	if !ok || reasoning["summary"] == nil {
		return resp, nil
	}
	delete(reasoning, "summary")
	if len(reasoning) == 0 {
		delete(payload, "reasoning")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return resp, nil
	}
	retry, err := http.NewRequestWithContext(req.Context(), req.Method, req.URL.String(), bytes.NewReader(raw))
	if err != nil {
		return resp, nil
	}
	retry.Header = req.Header.Clone()
	resp.Body.Close()
	emit("status", "추론 요약 없이 응답 대기 중…")
	return client.Do(retry)
}

func readReviewReply(providerID string, resp *http.Response, emit ProgressFunc) (string, error) {
	return readReviewReplyWithUsage(providerID, resp, emit, nil)
}

func readReviewReplyWithUsage(providerID string, resp *http.Response, emit ProgressFunc, capture *usageCapture) (string, error) {
	return readReviewReplyForModel(providerID, "", resp, emit, capture)
}

func readReviewReplyForModel(providerID, modelID string, resp *http.Response, emit ProgressFunc, capture *usageCapture) (string, error) {
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		switch providerID {
		case "openai", "xai":
			return consumeResponsesForModel(resp.Body, emit, capture, providerID, modelID)
		case "google":
			return consumeGoogleWithUsage(resp.Body, emit, capture)
		case "anthropic":
			return consumeAnthropicWithUsage(resp.Body, emit, capture)
		}
	}
	// A few models offer only a normal, completed response.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		if isResponseTimeout(err) {
			return "", responseTimeout()
		}
		return "", errors.New("응답을 읽을 수 없습니다.")
	}
	capture.readNormalUsage(body)
	reply, err := decodeReply(providerID, body)
	if reply != "" {
		emit("answer", reply)
	}
	return reply, err
}

func responsesInstructions(providerID, modelID, instructions string) string {
	// GPT-6 Responses messages can carry an explicit commentary phase. Ask
	// for a short public preamble only when separate commentary is available.
	// https://developers.openai.com/api/docs/guides/reasoning
	base := strings.TrimSuffix(modelDate.ReplaceAllString(modelID, ""), "-latest")
	if providerID == "openai" && (strings.HasPrefix(base, "gpt-6-") || strings.HasPrefix(base, "gpt-6.")) {
		return instructions + "\n\n" + prompts.PublicProgressInstruction()
	}
	return instructions
}

func newRequest(ctx context.Context, providerID, modelID, effort, key, text, instructions string, format outputFormat) (*http.Request, error) {
	// A full review can contain several findings per criterion. Some providers
	// also count their reasoning tokens against this output budget.
	const maxReviewOutputTokens = 16384
	var endpoint string
	var payload map[string]any
	headers := make(http.Header)
	headers.Set("Content-Type", "application/json")
	switch providerID {
	case "openai", "xai":
		endpoint = "https://api.openai.com/v1/responses"
		if providerID == "xai" {
			endpoint = "https://api.x.ai/v1/responses"
		}
		headers.Set("Authorization", "Bearer "+key)
		payload = map[string]any{
			"model":             modelID,
			"input":             []message{{"system", responsesInstructions(providerID, modelID, instructions)}, {"user", text}},
			"store":             false,
			"max_output_tokens": maxReviewOutputTokens,
		}
		configureResponsesStream(payload, providerID, modelID, effort, format)
	case "google":
		// modelID has already passed the local catalog allowlist.
		endpoint = "https://generativelanguage.googleapis.com/v1beta/models/" + modelID + ":streamGenerateContent?alt=sse"
		headers.Set("x-goog-api-key", key)
		config := map[string]any{"maxOutputTokens": maxReviewOutputTokens}
		configureGoogleStream(config, modelID, effort, format)
		payload = map[string]any{
			"systemInstruction": geminiContent{Parts: []part{{Text: instructions}}},
			"contents":          []geminiContent{{Parts: []part{{Text: text}}}},
			"generationConfig":  config,
		}
	case "anthropic":
		endpoint = "https://api.anthropic.com/v1/messages"
		headers.Set("Authorization", "Bearer "+key)
		headers.Set("anthropic-version", "2026-10-21")
		payload = map[string]any{
			"model":      modelID,
			"system":     instructions,
			"messages":   []message{{"user", text}},
			"max_tokens": maxReviewOutputTokens,
		}
		configureAnthropicStream(payload, modelID, effort, format)
	default:
		return nil, errors.New("지원하지 않는 AI 회사입니다.")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header = headers
	return req, nil
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func decodeReply(providerID string, body []byte) (string, error) {
	var result struct {
		Output     []responseOutputItem `json:"output"`
		Status     string               `json:"status"`
		Candidates []struct {
			Content      geminiContent `json:"content"`
			FinishReason string        `json:"finishReason"`
		} `json:"candidates"`
		Content    []textBlock `json:"content"`
		StopReason string      `json:"stop_reason"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", errors.New("응답을 읽을 수 없습니다.")
	}
	var pieces []string
	incomplete := errors.New("응답이 중단됐습니다. 검토 항목이나 추론 수준을 줄여 다시 시도하세요.")
	var completionErr error
	switch providerID {
	case "openai", "xai":
		if result.Status != "completed" {
			completionErr = incomplete
		}
		for _, item := range result.Output {
			if item.Type != "message" || item.Phase == "commentary" {
				continue
			}
			for _, block := range item.Content {
				if text := block.visibleText(); text != "" {
					pieces = append(pieces, text)
				}
			}
		}
	case "google":
		if len(result.Candidates) > 0 {
			candidate := result.Candidates[0]
			if candidate.FinishReason == "MAX_TOKENS" {
				completionErr = incomplete
			}
			for _, p := range candidate.Content.Parts {
				if !p.Thought && p.Text != "" {
					pieces = append(pieces, p.Text)
				}
			}
		}
	case "anthropic":
		if result.StopReason == "max_tokens" {
			completionErr = incomplete
		}
		for _, block := range result.Content {
			if block.Type == "text" {
				pieces = append(pieces, block.Text)
			}
		}
	}
	reply := strings.Join(pieces, "\n\n")
	if completionErr != nil {
		return reply, completionErr
	}
	if strings.TrimSpace(reply) == "" {
		return "", errors.New("검토 의견이 비어 있습니다.")
	}
	return reply, nil
}
