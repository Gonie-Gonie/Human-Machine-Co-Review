package prompts

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
)

func TestValidateSegments(t *testing.T) {
	for _, segments := range [][]Segment{
		nil,
		{{"p1", "\n\t "}},
		{{"", "text"}},
		{{"p1 ", "text"}},
		{{"p1", "first"}, {"p1", "second"}},
		{{"p1", strings.Repeat("x", paper.MaxTextBytes)}, {"p2", "x"}},
	} {
		if err := ValidateSegments(segments); err == nil {
			t.Fatal("invalid manuscript segments passed validation")
		}
	}
	if err := ValidateSegments([]Segment{{"p1", ""}, {"p2", strings.Repeat("x", paper.MaxTextBytes)}}); err != nil {
		t.Fatal("blank pages in a nonempty manuscript must be accepted")
	}
}

func TestParseReviewResult(t *testing.T) {
	segments := []Segment{{"p1", "A unique beginning with 공백\u00a0문장. Middle."}, {"p2", "끝의 문장. Repeated Repeated aaa."}}
	name := Groups()[0].Items[0]
	custom := []CustomItem{{Name: name, Instruction: "Check this."}}
	selected := Selection{Common: []string{name}, Custom: []string{name}}
	finding := Finding{
		Title: "Methods", Current: "Existing text", Evaluation: "Needs detail", Revision: "Describe inputs",
	}
	for _, test := range []struct {
		ref Reference
		ok  bool
	}{
		{ref: Reference{StartID: "p1", EndID: "p2", StartQuote: "unique beginning", EndQuote: "끝의 문장."}, ok: true},
		{ref: Reference{StartID: "p1", EndID: "p1", StartQuote: "공백\n문장.", EndQuote: "공백 문장."}, ok: true},
		{ref: Reference{StartID: "p1", EndID: "p1", StartQuote: "A unique", EndQuote: "Middle."}, ok: true},
		{ref: Reference{StartID: "p1", EndID: "p1", StartQuote: "A unique", EndQuote: "unique beginning"}, ok: false},
		{ref: Reference{StartID: "p2", EndID: "p1", StartQuote: "끝의 문장.", EndQuote: "Middle."}, ok: false},
		{ref: Reference{StartID: "p1", EndID: "p3", StartQuote: "Middle.", EndQuote: "missing"}, ok: false},
		{ref: Reference{StartID: "p2", EndID: "p2", StartQuote: "Repeated", EndQuote: "Repeated"}, ok: false},
		{ref: Reference{StartID: "p2", EndID: "p2", StartQuote: "aa", EndQuote: "aa"}, ok: false},
		{ref: Reference{StartID: "p1", EndID: "p2", StartQuote: "", EndQuote: "끝의 문장."}, ok: false},
		{ref: Reference{StartID: "p1", EndID: "p1", StartQuote: "Middle.", EndQuote: "unique beginning"}, ok: false},
		{ref: Reference{StartID: "p1", EndID: "p1", StartQuote: "middle.", EndQuote: "middle."}, ok: false},
	} {
		test.ref.Summary = "Short description"
		test.ref.Relevance = "Relevant passage"
		// The model cannot supply a trust decision.
		test.ref.Resolved = !test.ok
		finding.References = append(finding.References, test.ref)
	}
	result := ReviewResult{Summary: ReviewSummary{
		Message:         "The study examines the effect of ventilation.",
		MethodologyData: "Two ventilation rates were simulated.",
		Results:         "Energy consumption decreased by 12% relative to the reference.",
	}, Groups: []ResultGroup{
		{Kind: "custom", Name: name, Findings: []Finding{}},
		{Kind: "common", Name: name, Findings: []Finding{finding}},
	}}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseReviewResult("```json\n"+string(raw)+"\n```", segments, selected, custom)
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != result.Summary || got.Groups[0].Kind != "common" || got.Groups[1].Kind != "custom" || len(got.Groups[1].Findings) != 0 {
		t.Fatalf("result ordering or structure was lost: %+v", got)
	}
	for i, ref := range finding.References {
		ref.Resolved = !ref.Resolved
		if !reflect.DeepEqual(got.Groups[0].Findings[0].References[i], ref) {
			t.Fatalf("reference %d resolved incorrectly: %+v", i, got.Groups[0].Findings[0].References[i])
		}
	}
}

func TestRejectMalformedReviewResult(t *testing.T) {
	segments := []Segment{{"p1", "Manuscript"}}
	selected := Selection{Custom: []string{"first", "second"}}
	custom := []CustomItem{{Name: "first", Instruction: "read"}, {Name: "second", Instruction: "read"}}
	const summary = `{"summary":{"message":"claim","methodologyData":"methods and data","results":"12%"},`
	for _, reply := range []string{
		"",
		"some plain text",
		`{"groups":[]}`,
		summary + `"groups":null}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]}]}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]},{"kind":"custom","name":"first","findings":[]}]}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]},{"kind":"common","name":"second","findings":[]}]}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]},{"kind":"custom","name":"second"}]}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]},{"kind":"custom","name":"second","findings":[{"title":"Issue"}]}]}`,
		summary + `"groups":[{"kind":"custom","name":"first","findings":[]},{"kind":"custom","name":"second","findings":[{"title":"Issue","current":"Text","evaluation":"Evaluation","revision":"Edit"}]}]}`,
	} {
		if _, err := ParseReviewResult(reply, segments, selected, custom); err == nil {
			t.Errorf("malformed provider output was accepted: %q", reply)
		}
	}
}

func TestReviewSummaryRequiresAllThreeSections(t *testing.T) {
	segments := []Segment{{"p1", "Manuscript"}}
	selected := Selection{Custom: []string{"first"}}
	custom := []CustomItem{{Name: "first", Instruction: "read"}}
	const groups = `,"groups":[{"kind":"custom","name":"first","findings":[]}]}`
	for _, summary := range []string{
		`"legacy one-paragraph summary"`,
		`null`,
		`{}`,
		`{"methodologyData":"methods","results":"numbers"}`,
		`{"message":"claim","results":"numbers"}`,
		`{"message":"claim","methodologyData":"methods"}`,
		`{"message":"claim","methodologyData":"methods","results":" \t\n"}`,
		`{"message":"claim","methodologyData":"methods","results":12}`,
	} {
		if _, err := ParseReviewResult(`{"summary":`+summary+groups, segments, selected, custom); err == nil {
			t.Errorf("accepted malformed summary: %s", summary)
		}
	}
	// Qualitative manuscripts still need all sections: the model may explicitly
	// report that data or numerical findings were not available.
	want := ReviewSummary{"Central claim", "Data not reported.", "Quantitative results not reported."}
	summary, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseReviewResult(`{"summary":`+string(summary)+groups, segments, selected, custom)
	if err != nil || got.Summary != want {
		t.Fatalf("qualitative manuscript summary = %+v, %v", got, err)
	}
}
