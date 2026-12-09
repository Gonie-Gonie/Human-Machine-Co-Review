// Package usagepricing estimates standard paid API text-token charges from
// provider-reported usage. It is deliberately conservative about missing rates.
package usagepricing

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
)

//go:embed rates.json
var rateJSON []byte

type rates struct {
	Input    *float64 `json:"input"`
	Cached   *float64 `json:"cached"`
	Output   *float64 `json:"output"`
	Write5m  *float64 `json:"write5m"`
	Write1h  *float64 `json:"write1h"`
	Write30m *float64 `json:"write30m"`
	Write12h *float64 `json:"write12h"`
}

type entry struct {
	Provider      string   `json:"provider"`
	Models        []string `json:"models"`
	EffectiveFrom string   `json:"effectiveFrom"`
	Rates         rates    `json:"rates"`
	LongFrom      int64    `json:"longFrom"`
	LongRates     *rates   `json:"longRates"`
}

type rateTable struct {
	VerifiedOn string  `json:"verifiedOn"`
	Currency   string  `json:"currency"`
	Unit       string  `json:"unit"`
	Entries    []entry `json:"entries"`
}

var table = func() rateTable {
	var t rateTable
	if json.Unmarshal(rateJSON, &t) != nil || t.Currency != "USD" || t.Unit != "million tokens" {
		return rateTable{}
	}
	return t
}()

func findRates(day, providerID, modelID string, input int64) *rates {
	// Only exact documented IDs/aliases qualify. Do not infer a model from
	// an arbitrary suffix, a fine-tuned ID, or a similarly named preview.
	var result *entry
	for i := range table.Entries {
		e := &table.Entries[i]
		if e.Provider != providerID || !slices.Contains(e.Models, modelID) || e.EffectiveFrom > day {
			continue
		}
		if result == nil || e.EffectiveFrom > result.EffectiveFrom {
			result = e
		}
	}
	if result == nil {
		return nil
	}
	if result.LongFrom > 0 && input >= result.LongFrom {
		return result.LongRates
	}
	return &result.Rates
}

// Estimate is the convenience entry point for standard text-only calls.
// InputTokens includes cache reads and cache writes; OutputTokens already
// includes billed reasoning/thinking tokens. The return is an estimated USD
// amount, or nil if the rates or given billing categories are unsupported.
// Callers must ensure the usage is complete and prefer an actual reported cost.
func Estimate(providerID, modelID string, inputTokens, cachedInputTokens, cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, outputTokens int64) *float64 {
	return EstimateWithCacheTTL(providerID, modelID, inputTokens, cachedInputTokens, cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, 0, 0, outputTokens, "")
}

// EstimateWithCacheTTL also accounts for OpenAI's provider-reported 30-minute
// and 12-hour cache-write breakdown. Only standard service tiers are covered.
// The app requests neither an alternate processing tier nor explicit long-lived
// caches; when detailed write counts are absent, use the documented default TTL
// (OpenAI 30 minutes, Anthropic 5 minutes).
func EstimateWithCacheTTL(providerID, modelID string, inputTokens, cachedInputTokens, cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, cacheWrite30mTokens, cacheWrite12hTokens, outputTokens int64, serviceTier string) *float64 {
	return estimateAt(time.Now(), providerID, modelID, inputTokens, cachedInputTokens, cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, cacheWrite30mTokens, cacheWrite12hTokens, outputTokens, serviceTier)
}

func estimateAt(now time.Time, providerID, modelID string, input, cached, write, write5m, write1h, write30m, write12h, output int64, serviceTier string) *float64 {
	// There is no account billing/tier lookup. Refuse known alternate tiers
	// instead of quietly applying the standard rate to them.
	switch strings.ToLower(strings.TrimSpace(serviceTier)) {
	case "", "default", "standard", "auto":
	default:
		return nil
	}
	for _, n := range []int64{input, cached, write, write5m, write1h, write30m, write12h, output} {
		if n < 0 {
			return nil
		}
	}
	if cached > input || write > input-cached {
		return nil
	}
	// Avoid overflow and count each distinct billing category only once.
	remaining := write
	for _, n := range []int64{write5m, write1h, write30m, write12h} {
		if n > remaining {
			return nil
		}
		remaining -= n
	}
	r := findRates(now.UTC().Format(time.DateOnly), providerID, modelID, input)
	if r == nil || r.Input == nil || r.Output == nil {
		return nil
	}
	// A missing TTL breakdown can only be assumed to use the documented
	// default for this app's ordinary direct API requests.
	switch providerID {
	case "openai":
		if write5m != 0 || write1h != 0 {
			return nil
		}
		write30m += remaining
	case "anthropic":
		if write30m != 0 || write12h != 0 {
			return nil
		}
		write5m += remaining
	default:
		if write != 0 {
			return nil
		}
	}
	var usd float64
	for _, category := range []struct {
		count int64
		rate  *float64
	}{
		{input - cached - write, r.Input}, {cached, r.Cached}, {output, r.Output},
		{write5m, r.Write5m}, {write1h, r.Write1h}, {write30m, r.Write30m}, {write12h, r.Write12h},
	} {
		if category.count == 0 {
			continue
		}
		if category.rate == nil || *category.rate < 0 || math.IsNaN(*category.rate) || math.IsInf(*category.rate, 0) {
			return nil
		}
		usd += float64(category.count) * *category.rate / 1_000_000
	}
	if math.IsNaN(usd) || math.IsInf(usd, 0) {
		return nil
	}
	return &usd
}
