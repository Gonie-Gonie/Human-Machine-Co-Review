package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/settings"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/usage"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/usagepricing"
)

type usageTracker struct {
	mu        sync.Mutex
	sessionID string
	document  string
	selection Selection
	warning   string
}

type UsageHistory struct {
	Sessions []UsageSession `json:"sessions"`
	Warning  string         `json:"warning,omitempty"`
}

// Use a plain RFC3339 timestamp rather than exposing time.Time through Wails.
type UsageSession struct {
	ID       string           `json:"id"`
	OpenedAt string           `json:"openedAt"`
	Document string           `json:"document"`
	Models   []usage.ModelUse `json:"models"`
	Analysis usage.Metrics    `json:"analysis"`
	Draft    usage.Metrics    `json:"draft"`
	Polish   usage.Metrics    `json:"polish"`
}

type usageStartFunc func(string, time.Time, ...usage.ModelUse) (string, error)

func usageModel(selected Selection) []usage.ModelUse {
	model := usage.ModelUse{Provider: selected.Provider, Model: selected.Model, Effort: selected.Effort}
	if model.Valid() {
		return []usage.ModelUse{model}
	}
	return nil
}

func (tracker *usageTracker) start(document string, selected Selection, opened time.Time, start usageStartFunc) {
	tracker.document = document
	tracker.selection = selected
	id, err := start(document, opened, usageModel(selected)...)
	tracker.sessionID = id
	if err != nil {
		// Usage tracking is optional to the manuscript workflow; do not block
		// opening a paper because local history could not be written.
		tracker.warning = "일부 사용량을 저장하지 못했습니다."
	}
}

func (tracker *usageTracker) useSelection(selected Selection, now time.Time, start usageStartFunc) {
	if tracker.document == "" || tracker.selection == selected && tracker.sessionID != "" {
		return
	}
	if tracker.sessionID != "" && len(usageModel(tracker.selection)) == 0 {
		// If settings could not be read on file open, the first known selection
		// can identify that existing row when its first call is recorded.
		tracker.selection = selected
		return
	}
	tracker.start(tracker.document, selected, now, start)
}

func (a *App) startUsageSession(document string) {
	a.usage.mu.Lock()
	defer a.usage.mu.Unlock()
	selected := Selection{}
	if data, err := settings.Load(); err == nil {
		selected = publicSettings(data).Selection
	}
	a.usage.start(document, selected, time.Now(), usage.Start)
}

func (a *App) changeUsageSettings(change func(*settings.Data) error) (SettingsView, error) {
	a.usage.mu.Lock()
	defer a.usage.mu.Unlock()
	view, err := changeSettings(change)
	if err == nil {
		a.usage.useSelection(view.Selection, time.Now(), usage.Start)
	}
	return view, err
}

// Read the settings and capture the usage row under the same lock as a model
// change. A later save may open a new row while the current generation runs.
func (a *App) generationSettings(stage string, selected Selection) (settings.Data, context.Context, error) {
	a.usage.mu.Lock()
	defer a.usage.mu.Unlock()
	data, err := settings.Load()
	if err != nil {
		return settings.Data{}, nil, err
	}
	if selected != publicSettings(data).Selection {
		return settings.Data{}, nil, errors.New("분석 설정이 바뀌었습니다. 설정을 확인하세요.")
	}
	return data, a.usageContext(stage, selected), nil
}

// The caller holds the tracker lock until the context captures its session ID.
func (a *App) usageContext(stage string, selected Selection) context.Context {
	a.usage.useSelection(selected, time.Now(), usage.Start)
	id := a.usage.sessionID
	models := usageModel(selected)
	if id == "" {
		return a.ctx
	}
	// Capture the session at call start so even a later document open cannot
	// move this call's usage into the wrong row.
	return provider.WithUsage(a.ctx, func(value provider.Usage) {
		cost := usageCost(value)
		tokens := value.TotalTokens
		if !value.TokensKnown {
			tokens = 0
		}
		if err := usage.Record(id, stage, tokens, value.TokensKnown, cost, models...); err != nil {
			a.usage.mu.Lock()
			a.usage.warning = "일부 사용량을 저장하지 못했습니다."
			a.usage.mu.Unlock()
		}
	})
}

func usageCost(value provider.Usage) *float64 {
	if value.CostUSD != nil {
		return value.CostUSD
	}
	if !value.TokensKnown {
		return nil
	}
	return usagepricing.EstimateWithCacheTTL(value.Provider, value.Model, value.InputTokens, value.CachedInputTokens,
		value.CacheWriteTokens, value.CacheWrite5mTokens, value.CacheWrite1hTokens, value.CacheWrite30mTokens,
		value.CacheWrite12hTokens, value.OutputTokens, value.ServiceTier)
}

func (a *App) GetUsageHistory() (UsageHistory, error) {
	sessions, err := usage.Load()
	if err != nil {
		return UsageHistory{}, err
	}
	views := make([]UsageSession, len(sessions))
	for i, session := range sessions {
		views[i] = UsageSession{
			ID: session.ID, OpenedAt: session.OpenedAt.UTC().Format(time.RFC3339Nano), Document: session.Document,
			Models:   append([]usage.ModelUse{}, session.Models...),
			Analysis: session.Analysis, Draft: session.Draft, Polish: session.Polish,
		}
	}
	a.usage.mu.Lock()
	warning := a.usage.warning
	a.usage.mu.Unlock()
	return UsageHistory{Sessions: views, Warning: warning}, nil
}
