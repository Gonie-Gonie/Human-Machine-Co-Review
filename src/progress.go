package main

import (
	"strings"
	"sync"
	"time"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Each Wails EventsEmit schedules a native window callback. Coalesce stream
// fragments before crossing that bridge, not just before rendering in JS.
// The worker flushes even if the provider pauses after a short fragment.
func batchProgress(id string, interval time.Duration, send func([]ReviewProgress)) (provider.ProgressFunc, func()) {
	var mu sync.Mutex
	var pending []ReviewProgress
	stop, done := make(chan struct{}), make(chan struct{})
	flush := func() {
		mu.Lock()
		batch := pending
		pending = nil
		mu.Unlock()
		if len(batch) == 0 {
			return
		}
		// Join contiguous fragments in linear time, preserving their order and
		// boundaries between public summaries, commentary, answers and status.
		merged := make([]ReviewProgress, 0, len(batch))
		for i := 0; i < len(batch); {
			first := batch[i]
			j := i + 1
			if first.Type != "status" {
				var text strings.Builder
				text.WriteString(first.Text)
				for j < len(batch) && batch[j].Type == first.Type {
					text.WriteString(batch[j].Text)
					j++
				}
				first.Text = text.String()
			}
			merged = append(merged, first)
			i = j
		}
		send(merged)
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				flush()
			case <-stop:
				flush()
				return
			}
		}
	}()
	emit := func(kind, text string) {
		if text == "" {
			return
		}
		mu.Lock()
		pending = append(pending, ReviewProgress{ID: id, Type: kind, Text: text})
		mu.Unlock()
	}
	// The caller stops emitting before closing. Drain the final batch before
	// returning the authoritative result (or an error) to the frontend.
	var once sync.Once
	return emit, func() {
		once.Do(func() { close(stop) })
		<-done
	}
}

func (a *App) progress(event, id string) (provider.ProgressFunc, func()) {
	return batchProgress(id, 100*time.Millisecond, func(batch []ReviewProgress) {
		runtime.EventsEmit(a.ctx, event, batch)
	})
}
