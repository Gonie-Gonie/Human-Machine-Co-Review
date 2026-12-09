package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/usage"
)

func TestUsageCostPrefersReportedCostAndPreservesUnknown(t *testing.T) {
	reported := 0.027
	if got := usageCost(provider.Usage{Provider: "xai", Model: "unlisted", CostUSD: &reported}); got == nil || *got != reported {
		t.Fatal("provider-reported cost must be used independently of token/price availability")
	}
	for _, value := range []provider.Usage{
		{Provider: "openai", Model: "gpt-6-luna", InputTokens: 300, OutputTokens: 100},
		{Provider: "openai", Model: "unknown-model", InputTokens: 300, OutputTokens: 100, TokensKnown: true},
	} {
		if got := usageCost(value); got != nil {
			t.Fatal("unknown usage or rate must not be represented as zero cost")
		}
	}
}

func TestUsageTrackerSplitsOnlyOnModelOrEffortChange(t *testing.T) {
	var tracker usageTracker
	type started struct {
		name   string
		at     time.Time
		models []usage.ModelUse
	}
	var starts []started
	start := func(name string, at time.Time, models ...usage.ModelUse) (string, error) {
		starts = append(starts, started{name, at, models})
		return timeToID(at), nil
	}
	first := Selection{Provider: "openai", Model: "gpt-model", Effort: "low"}
	second := Selection{Provider: "openai", Model: "gpt-model", Effort: "high"}
	third := Selection{Provider: "google", Model: "gemini-model", Effort: "high"}
	opened := time.Now()
	tracker.useSelection(first, opened, start)
	if len(starts) != 0 {
		t.Fatal("settings changes before opening a paper must not create sessions")
	}
	tracker.start("paper.pdf", first, opened, start)
	tracker.useSelection(first, opened.Add(time.Second), start)
	if len(starts) != 1 {
		t.Fatal("saving unchanged model selection must keep the same session")
	}
	tracker.useSelection(second, opened.Add(2*time.Second), start)
	tracker.useSelection(third, opened.Add(3*time.Second), start)
	tracker.useSelection(first, opened.Add(4*time.Second), start)
	if len(starts) != 4 {
		t.Fatalf("expected a new session for each model or effort change: %v", starts)
	}
	for i, selection := range []Selection{first, second, third, first} {
		if starts[i].name != "paper.pdf" || !reflect.DeepEqual(starts[i].models, usageModel(selection)) {
			t.Errorf("incorrect metadata in session %d: %+v", i, starts[i])
		}
	}
	if !starts[1].at.Equal(opened.Add(2 * time.Second)) {
		t.Fatal("session timestamp must correspond to the selection change")
	}
}

func timeToID(at time.Time) string { return at.Format(time.RFC3339Nano) }

func TestUsageTrackerRetainsSessionWhenSettingsInitiallyUnknown(t *testing.T) {
	var tracker usageTracker
	starts := 0
	start := func(name string, at time.Time, models ...usage.ModelUse) (string, error) {
		starts++
		return timeToID(at), nil
	}
	opened := time.Now()
	tracker.start("paper.pdf", Selection{}, opened, start)
	first := Selection{Provider: "openai", Model: "gpt-model", Effort: "default"}
	tracker.useSelection(first, opened.Add(time.Second), start)
	if tracker.selection != first || starts != 1 || tracker.sessionID != timeToID(opened) {
		t.Fatal("initially unknown model should keep the original row until first known call")
	}
}
