package usage

import (
	"math"
	"testing"
	"time"
)

func TestMetricsKnownAndUnknown(t *testing.T) {
	var m Metrics
	zero, cost := 0.0, 0.015
	for _, call := range []struct {
		tokens int64
		known  bool
		cost   *float64
	}{
		{100, true, &cost},
		{0, true, &zero},
		{50, false, nil},
		{30, true, nil},
		{0, false, &cost},
	} {
		if err := m.apply(call.tokens, call.known, call.cost); err != nil {
			t.Fatal(err)
		}
	}
	if m != (Metrics{Calls: 5, Tokens: 130, UnknownTokens: 2, CostUSD: 0.03, UnknownCosts: 2}) {
		t.Fatalf("unexpected metrics: %+v", m)
	}
	overflow := Metrics{Calls: 1, Tokens: maxCount}
	before := overflow
	if err := overflow.apply(1, true, nil); err == nil || overflow != before {
		t.Fatal("overflow must leave aggregates intact")
	}
	bad := math.Inf(1)
	before = m
	if err := m.apply(0, true, &bad); err == nil || m != before {
		t.Fatal("invalid cost must leave aggregates intact")
	}
}

func TestSessionValidation(t *testing.T) {
	s, err := newSession(`C:\folder\manuscript.pdf`, time.Now())
	if err != nil || s.Document != "manuscript.pdf" || !validID(s.ID) {
		t.Fatalf("invalid session: %v", err)
	}
	for _, bad := range []string{"", "..", ".", " ", "invalid\x00.pdf", "invalid\n.pdf", "/"} {
		if _, err := newSession(bad, time.Now()); err == nil {
			t.Fatal("expected invalid document to be rejected")
		}
	}
	if _, err := newSession("paper.pdf", time.Time{}); err == nil {
		t.Fatal("expected invalid time to be rejected")
	}
	if validate([]Session{s, s}) == nil {
		t.Fatal("expected duplicate session to be rejected")
	}
	s.Document = "folder/manuscript.pdf"
	if validate([]Session{s}) == nil {
		t.Fatal("expected paths in stored document names to be rejected")
	}
}

func TestRecordAttachesFirstKnownModel(t *testing.T) {
	session, err := newSession("manuscript.pdf", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rows := []Session{session}
	model := ModelUse{Provider: "google", Model: "gemini-2.5-pro", Effort: "default"}
	if err := record(rows, session.ID, Analysis, 1, true, nil, model); err != nil {
		t.Fatal(err)
	}
	if err := record(rows, session.ID, Polish, 2, true, nil, model); err != nil {
		t.Fatal(err)
	}
	if len(rows[0].Models) != 1 || rows[0].Models[0] != model || rows[0].Analysis.Calls != 1 || rows[0].Polish.Calls != 1 {
		t.Fatalf("expected only one model entry after two calls: %+v", rows[0])
	}
	bad := ModelUse{Provider: "google", Model: "invalid model\n", Effort: "default"}
	if err := record(rows, session.ID, Draft, 1, true, nil, bad); err == nil || rows[0].Draft.Calls != 0 {
		t.Fatal("invalid model metadata must not alter the aggregate")
	}
}
