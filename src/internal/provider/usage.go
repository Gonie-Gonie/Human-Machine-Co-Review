package provider

import (
	"context"
	"encoding/json"
	"strings"
)

// Usage describes one generation request. InputTokens includes cached reads
// and writes, and OutputTokens includes reasoning tokens billed as output.
// The cache and reasoning fields are subsets of those totals.
// TokensKnown is false for absent or incomplete usage metadata. Any counts
// present in that case are partial and must not be treated as final totals.
type Usage struct {
	Provider            string
	Model               string
	ServiceTier         string
	InputTokens         int64
	OutputTokens        int64
	TotalTokens         int64
	CachedInputTokens   int64
	CacheWriteTokens    int64
	CacheWrite5mTokens  int64 // Anthropic cache creation lifetimes
	CacheWrite1hTokens  int64
	CacheWrite30mTokens int64 // OpenAI cache write retention
	CacheWrite12hTokens int64
	ReasoningTokens     int64
	TokensKnown         bool
	CostUSD             *float64 // Final cost reported directly by the provider, if available.
}

type usageKey struct{}

// WithUsage attaches a callback for a generation attempt. It is called once
// when the request completes or fails, after local request validation. Model
// discovery and pre-generation parameter-rejection retries are not extra calls.
func WithUsage(ctx context.Context, report func(Usage)) context.Context {
	return context.WithValue(ctx, usageKey{}, report)
}

// The wire counters use pointers to distinguish a reported zero from an absent
// field. Usage updates may be cumulative and omit unchanged fields.
type responsesUsage struct {
	Input        *int64 `json:"input_tokens"`
	Output       *int64 `json:"output_tokens"`
	Total        *int64 `json:"total_tokens"`
	InputDetails struct {
		Cached       *int64 `json:"cached_tokens"`
		Write        *int64 `json:"cache_write_tokens"`
		WriteDetails struct {
			Retention30m *int64 `json:"ttl_30m_tokens"`
			Retention12h *int64 `json:"ttl_12h_tokens"`
		} `json:"cache_write_tokens_details"`
	} `json:"input_tokens_details"`
	OutputDetails struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
	CostTicks *int64 `json:"cost_in_usd_ticks"`
}

type googleUsage struct {
	Prompt     *int64 `json:"promptTokenCount"`
	Candidates *int64 `json:"candidatesTokenCount"`
	Thoughts   *int64 `json:"thoughtsTokenCount"`
	Cached     *int64 `json:"cachedContentTokenCount"`
	ToolPrompt *int64 `json:"toolUsePromptTokenCount"`
	Total      *int64 `json:"totalTokenCount"`
	Tier       string `json:"serviceTier"`
}

type anthropicUsage struct {
	Input         *int64 `json:"input_tokens"`
	Output        *int64 `json:"output_tokens"`
	CacheRead     *int64 `json:"cache_read_input_tokens"`
	CacheWrite    *int64 `json:"cache_creation_input_tokens"`
	CacheCreation struct {
		Lifetime5m *int64 `json:"ephemeral_5m_input_tokens"`
		Lifetime1h *int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
	ServiceTier string `json:"service_tier"`
}

type usageCapture struct {
	base                  Usage
	responses             responsesUsage
	google                googleUsage
	anthropic             anthropicUsage
	final                 bool
	googleTerminal        bool
	anthropicOutputUpdate bool
}

func (capture *usageCapture) identity(model, tier string) {
	if capture == nil {
		return
	}
	model = strings.TrimPrefix(model, "models/")
	if validModelID(model) {
		capture.base.Model = model
	}
	if validModelID(tier) {
		capture.base.ServiceTier = tier
	}
}

func keepCounter(destination **int64, update *int64) {
	if update != nil {
		*destination = update
	}
}

func (capture *usageCapture) responseUsage(model, tier string, raw json.RawMessage, terminal bool) {
	if capture == nil {
		return
	}
	capture.identity(model, tier)
	var update *responsesUsage
	if json.Unmarshal(raw, &update) != nil || update == nil {
		return
	}
	current := &capture.responses
	keepCounter(&current.Input, update.Input)
	keepCounter(&current.Output, update.Output)
	keepCounter(&current.Total, update.Total)
	if update.Output != nil && update.Total == nil {
		current.Total = nil
	}
	keepCounter(&current.InputDetails.Cached, update.InputDetails.Cached)
	keepCounter(&current.InputDetails.Write, update.InputDetails.Write)
	keepCounter(&current.InputDetails.WriteDetails.Retention30m, update.InputDetails.WriteDetails.Retention30m)
	keepCounter(&current.InputDetails.WriteDetails.Retention12h, update.InputDetails.WriteDetails.Retention12h)
	keepCounter(&current.OutputDetails.Reasoning, update.OutputDetails.Reasoning)
	if terminal {
		current.CostTicks = update.CostTicks
	}
	// The Responses terminal event carries the final accounting record, even
	// when its output is incomplete. Earlier updates alone are partial.
	capture.final = terminal && (update.Output != nil || update.Total != nil)
}

func (capture *usageCapture) googleUsage(model string, raw json.RawMessage) bool {
	if capture == nil {
		return false
	}
	capture.identity(model, "")
	var update *googleUsage
	if json.Unmarshal(raw, &update) != nil || update == nil {
		return false
	}
	capture.identity("", update.Tier)
	current := &capture.google
	keepCounter(&current.Prompt, update.Prompt)
	keepCounter(&current.Candidates, update.Candidates)
	keepCounter(&current.Thoughts, update.Thoughts)
	keepCounter(&current.Cached, update.Cached)
	keepCounter(&current.ToolPrompt, update.ToolPrompt)
	keepCounter(&current.Total, update.Total)
	if (update.Candidates != nil || update.Thoughts != nil) && update.Total == nil {
		current.Total = nil
	}
	accounting := update.Total != nil || update.Candidates != nil || update.Thoughts != nil
	if capture.googleTerminal && accounting {
		capture.final = true
	}
	return accounting
}

func (capture *usageCapture) anthropicUsage(model string, raw json.RawMessage, delta bool) {
	if capture == nil {
		return
	}
	capture.identity(model, "")
	if delta {
		capture.anthropicOutputUpdate = false
	}
	var update *anthropicUsage
	if json.Unmarshal(raw, &update) != nil || update == nil {
		return
	}
	capture.identity("", update.ServiceTier)
	current := &capture.anthropic
	keepCounter(&current.Input, update.Input)
	keepCounter(&current.Output, update.Output)
	keepCounter(&current.CacheRead, update.CacheRead)
	keepCounter(&current.CacheWrite, update.CacheWrite)
	keepCounter(&current.CacheCreation.Lifetime5m, update.CacheCreation.Lifetime5m)
	keepCounter(&current.CacheCreation.Lifetime1h, update.CacheCreation.Lifetime1h)
	if delta && update.Output != nil {
		capture.anthropicOutputUpdate = true
	}
}

func (capture *usageCapture) finishGoogle(accounting bool) {
	if capture != nil {
		capture.googleTerminal = true
		if accounting {
			capture.final = true
		}
	}
}

func (capture *usageCapture) finishAnthropic() {
	if capture != nil && capture.anthropicOutputUpdate {
		capture.final = true
	}
}

// Reading usage separately keeps malformed accounting metadata from affecting
// otherwise valid model output.
func (capture *usageCapture) readNormalUsage(body []byte) {
	if capture == nil {
		return
	}
	var envelope struct {
		Model         string          `json:"model"`
		ModelVersion  string          `json:"modelVersion"`
		ServiceTier   string          `json:"service_tier"`
		Usage         json.RawMessage `json:"usage"`
		UsageMetadata json.RawMessage `json:"usageMetadata"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return
	}
	switch capture.base.Provider {
	case "openai", "xai":
		capture.responseUsage(envelope.Model, envelope.ServiceTier, envelope.Usage, true)
	case "google":
		capture.finishGoogle(capture.googleUsage(envelope.ModelVersion, envelope.UsageMetadata))
	case "anthropic":
		capture.anthropicUsage(envelope.Model, envelope.Usage, true)
		capture.finishAnthropic()
	}
}

// Limits also keep malformed remote counters within safe arithmetic and
// integer representation in JavaScript.
const maxUsageTokens = (1 << 53) - 1

func validCounter(counter *int64) bool {
	return counter == nil || (*counter >= 0 && *counter <= maxUsageTokens)
}

func count(counter *int64) int64 {
	if counter == nil || !validCounter(counter) {
		return 0
	}
	return *counter
}

func allValid(counters ...*int64) bool {
	for _, counter := range counters {
		if !validCounter(counter) {
			return false
		}
	}
	return true
}

func (capture *usageCapture) result() Usage {
	usage := capture.base
	switch usage.Provider {
	case "openai", "xai":
		wire := capture.responses
		usage.InputTokens = count(wire.Input)
		usage.OutputTokens = count(wire.Output)
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
		if wire.Total != nil {
			usage.TotalTokens = count(wire.Total)
		}
		usage.CachedInputTokens = count(wire.InputDetails.Cached)
		usage.CacheWrite30mTokens = count(wire.InputDetails.WriteDetails.Retention30m)
		usage.CacheWrite12hTokens = count(wire.InputDetails.WriteDetails.Retention12h)
		usage.CacheWriteTokens = count(wire.InputDetails.Write)
		if wire.InputDetails.Write == nil {
			usage.CacheWriteTokens = usage.CacheWrite30mTokens + usage.CacheWrite12hTokens
		}
		usage.ReasoningTokens = count(wire.OutputDetails.Reasoning)
		usage.TokensKnown = capture.final && wire.Input != nil && wire.Output != nil &&
			allValid(wire.Input, wire.Output, wire.Total, wire.InputDetails.Cached, wire.InputDetails.Write,
				wire.InputDetails.WriteDetails.Retention30m, wire.InputDetails.WriteDetails.Retention12h, wire.OutputDetails.Reasoning)
		// https://docs.grok.com/developers/cost-tracking
		if usage.Provider == "xai" && wire.CostTicks != nil && *wire.CostTicks >= 0 {
			usd := float64(*wire.CostTicks) / 1e10
			usage.CostUSD = &usd
		}
	case "google":
		wire := capture.google
		usage.InputTokens = count(wire.Prompt) + count(wire.ToolPrompt)
		usage.OutputTokens = count(wire.Candidates) + count(wire.Thoughts)
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
		if wire.Total != nil {
			usage.TotalTokens = count(wire.Total)
			// Google can omit zero token categories. The reported total includes
			// thoughts and therefore also accounts for output when no candidates
			// were produced due to a generation limit.
			if wire.Prompt != nil && usage.TotalTokens >= usage.InputTokens {
				usage.OutputTokens = usage.TotalTokens - usage.InputTokens
			}
		}
		usage.CachedInputTokens = count(wire.Cached)
		usage.ReasoningTokens = count(wire.Thoughts)
		usage.TokensKnown = capture.final && wire.Prompt != nil && (wire.Total != nil || wire.Candidates != nil || wire.Thoughts != nil) &&
			allValid(wire.Prompt, wire.ToolPrompt, wire.Candidates, wire.Thoughts, wire.Total, wire.Cached)
	case "anthropic":
		wire := capture.anthropic
		usage.CachedInputTokens = count(wire.CacheRead)
		usage.CacheWrite5mTokens = count(wire.CacheCreation.Lifetime5m)
		usage.CacheWrite1hTokens = count(wire.CacheCreation.Lifetime1h)
		usage.CacheWriteTokens = count(wire.CacheWrite)
		if wire.CacheWrite == nil {
			usage.CacheWriteTokens = usage.CacheWrite5mTokens + usage.CacheWrite1hTokens
		}
		// Claude exposes uncached, read and write counts separately.
		usage.InputTokens = count(wire.Input) + usage.CachedInputTokens + usage.CacheWriteTokens
		usage.OutputTokens = count(wire.Output)
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
		usage.TokensKnown = capture.final && wire.Input != nil && wire.Output != nil &&
			allValid(wire.Input, wire.Output, wire.CacheRead, wire.CacheWrite, wire.CacheCreation.Lifetime5m, wire.CacheCreation.Lifetime1h)
	}
	if usage.TotalTokens > maxUsageTokens || usage.TotalTokens != usage.InputTokens+usage.OutputTokens ||
		usage.CachedInputTokens+usage.CacheWriteTokens > usage.InputTokens || usage.ReasoningTokens > usage.OutputTokens ||
		usage.CacheWrite5mTokens+usage.CacheWrite1hTokens+usage.CacheWrite30mTokens+usage.CacheWrite12hTokens > usage.CacheWriteTokens {
		usage.TokensKnown = false
	}
	return usage
}
