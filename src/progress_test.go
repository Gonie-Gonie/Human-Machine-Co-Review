package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBatchProgressCoalescesBurstAndPreservesOrder(t *testing.T) {
	var batches [][]ReviewProgress
	emit, finish := batchProgress("id", time.Hour, func(batch []ReviewProgress) {
		batches = append(batches, batch)
	})
	emit("status", "waiting")
	for range 20_000 {
		emit("thought", "a")
	}
	emit("commentary", "checking")
	emit("status", "writing")
	emit("answer", "{")
	emit("answer", "}")
	emit("answer", "")
	finish()
	finish() // Safe even if called twice.
	want := [][]ReviewProgress{{
		{ID: "id", Type: "status", Text: "waiting"},
		{ID: "id", Type: "thought", Text: strings.Repeat("a", 20_000)},
		{ID: "id", Type: "commentary", Text: "checking"},
		{ID: "id", Type: "status", Text: "writing"},
		{ID: "id", Type: "answer", Text: "{}"},
	}}
	if !reflect.DeepEqual(batches, want) {
		t.Fatal("stream fragments lost, reordered, or not coalesced")
	}
}

func TestBatchProgressFlushesBeforeProviderCompletes(t *testing.T) {
	updates := make(chan []ReviewProgress, 2)
	emit, finish := batchProgress("live", 10*time.Millisecond, func(batch []ReviewProgress) {
		updates <- batch
	})
	defer finish()
	emit("thought", "public summary")
	// No further deltas arrive while reasoning continues. The last summary
	// still must cross the bridge, rather than waiting for another token.
	select {
	case batch := <-updates:
		want := []ReviewProgress{{ID: "live", Type: "thought", Text: "public summary"}}
		if !reflect.DeepEqual(batch, want) {
			t.Fatalf("unexpected progress: %+v", batch)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("progress was not delivered while stream was idle")
	}
	emit("answer", "partial")
	finish()
	select {
	case batch := <-updates:
		if len(batch) != 1 || batch[0].Text != "partial" {
			t.Fatalf("unexpected final batch: %+v", batch)
		}
	default:
		t.Fatal("final progress was not flushed")
	}
}
