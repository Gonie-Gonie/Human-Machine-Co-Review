package usagepricing

import (
	"math"
	"testing"
	"time"
)

func equalCost(t *testing.T, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-12 {
		t.Fatalf("cost = %v; want $%.9f", got, want)
	}
}

func TestStandardPricesAndCacheBreakdown(t *testing.T) {
	// Ordinary input, cache hits and writes are mutually exclusive; output
	// counts must include billed thinking tokens exactly once.
	equalCost(t, Estimate("openai", "gpt-6-luna", 10_000, 2_000, 3_000, 0, 0, 1_000), .001395)
	equalCost(t, EstimateWithCacheTTL("openai", "gpt-6.2-sol", 10_000, 2_000, 2_000, 0, 0, 1_000, 1_000, 1_000, "default"), .0297)
	equalCost(t, Estimate("anthropic", "claude-opus-5-5", 50_000, 40_000, 0, 0, 0, 15_000), .348)
	equalCost(t, Estimate("anthropic", "claude-sonnet-5-5", 10_000, 2_000, 3_000, 1_000, 2_000, 1_000), .0307)
	equalCost(t, Estimate("google", "gemini-3.1-flash-lite", 10_000, 4_000, 0, 0, 0, 2_000), .0046)
	equalCost(t, Estimate("xai", "grok-4.7", 10_000, 4_000, 0, 0, 0, 2_000), .026)
	// Official dated default snapshot, not a guessed version suffix.
	equalCost(t, Estimate("openai", "gpt-5.2-2025-12-11", 1_000, 0, 0, 0, 0, 1_000), .01575)
}

func TestLongContextPrices(t *testing.T) {
	equalCost(t, Estimate("openai", "gpt-6.2-sol", 272_000, 0, 0, 0, 0, 1_000), .554)
	equalCost(t, Estimate("openai", "gpt-6.2-sol", 272_001, 0, 0, 0, 0, 1_000), 1.103004)
	equalCost(t, Estimate("openai", "gpt-5.5-pro", 272_001, 0, 0, 0, 0, 1_000), 16.59006)
	equalCost(t, Estimate("google", "gemini-3.1-pro-preview", 200_000, 0, 0, 0, 0, 1_000), .412)
	equalCost(t, Estimate("google", "gemini-3.1-pro-preview", 200_001, 0, 0, 0, 0, 1_000), .818004)
	equalCost(t, Estimate("anthropic", "claude-haiku-5-5", 100_000, 0, 0, 0, 0, 1_000), .0105)
	equalCost(t, Estimate("anthropic", "claude-haiku-5-5", 100_001, 0, 0, 0, 0, 1_000), .0525005)
	// Grok's threshold is inclusive (unlike the other three providers).
	equalCost(t, Estimate("xai", "grok-4.7", 199_999, 0, 0, 0, 0, 10_000), .459998)
	equalCost(t, Estimate("xai", "grok-4.7", 200_000, 0, 0, 0, 0, 10_000), .92)
}

func TestEffectiveRateChange(t *testing.T) {
	for _, model := range []string{"gemini-3.8-flash", "gemini-3.6-flash"} {
		dec := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
		jan := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
		equalCost(t, estimateAt(dec, "google", model, 1_000, 0, 0, 0, 0, 0, 0, 1_000, ""), .0045)
		equalCost(t, estimateAt(jan, "google", model, 1_000, 0, 0, 0, 0, 0, 0, 1_000, ""), .009)
	}
}

func TestUnknownCostIsNotZero(t *testing.T) {
	for _, got := range []*float64{
		Estimate("unknown", "unknown", 1, 0, 0, 0, 0, 1),
		Estimate("openai", "gpt-6-luna-2099-01-01", 1, 0, 0, 0, 0, 1),
		Estimate("openai", "ft:gpt-6-luna:custom", 1, 0, 0, 0, 0, 1),
		Estimate("openai", "gpt-4o-2024-05-13", 1, 0, 0, 0, 0, 1),
		Estimate("google", "gemma-4-31b-it", 1, 0, 0, 0, 0, 1), // no paid tier
		Estimate("openai", "gpt-5.4-pro", 10, 1, 0, 0, 0, 1),   // unpriced cache category
		Estimate("openai", "gpt-4o", 10, 1, 1, 0, 0, 1),        // no cache-write pricing
		Estimate("openai", "gpt-6-luna", 10, 11, 0, 0, 0, 1),
		Estimate("openai", "gpt-6-luna", 10, 7, 4, 0, 0, 1),
		Estimate("openai", "gpt-6-luna", 10, 0, 0, 0, 0, -1),
		Estimate("anthropic", "claude-opus-5-5", 10, 0, 2, 2, 1, 1),
		EstimateWithCacheTTL("openai", "gpt-6-luna", 10, 0, 0, 0, 0, 0, 0, 1, "priority"),
		EstimateWithCacheTTL("anthropic", "claude-opus-5-5", 10, 0, 1, 0, 0, 0, 1, 1, ""),
		Estimate("google", "gemini-4-carbon", 10, 0, 1, 0, 0, 1),
	} {
		if got != nil {
			t.Fatalf("unsupported or invalid cost must be unknown, got $%v", *got)
		}
	}
}

func TestEmbeddedRateTable(t *testing.T) {
	if table.VerifiedOn == "" || table.Currency != "USD" || table.Unit != "million tokens" || len(table.Entries) == 0 {
		t.Fatal("pricing table is missing metadata or entries")
	}
	seen := map[string]bool{}
	for _, e := range table.Entries {
		if e.Provider == "" || len(e.Models) == 0 || e.Rates.Input == nil || e.Rates.Output == nil || (e.LongFrom > 0 && e.LongRates == nil) {
			t.Fatalf("incomplete rate entry: %+v", e)
		}
		if e.EffectiveFrom != "" {
			if _, err := time.Parse(time.DateOnly, e.EffectiveFrom); err != nil {
				t.Fatalf("bad effective date %q: %v", e.EffectiveFrom, err)
			}
		}
		for _, model := range e.Models {
			key := e.Provider + "/" + model + "/" + e.EffectiveFrom
			if seen[key] {
				t.Fatalf("duplicate rate entry: %s", key)
			}
			seen[key] = true
		}
	}
}
