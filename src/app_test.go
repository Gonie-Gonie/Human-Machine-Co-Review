package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/settings"
)

func TestSettingsViewAndKeyLifecycle(t *testing.T) {
	data := settings.Data{Keys: make(map[string]string)}
	view := publicSettings(data)
	first := view.Selection
	secondProvider := view.Providers[1]
	second := Selection{Provider: secondProvider.ID, Model: secondProvider.Models[0].ID, Effort: "default"}
	firstKey, secondKey := "test-first-secret", "test-second-secret"

	for _, change := range []struct {
		selected Selection
		key      string
	}{{first, firstKey}, {second, secondKey}, {first, ""}} {
		if err := updateSelection(&data, change.selected, change.key, false); err != nil {
			t.Fatal(err)
		}
	}
	view = publicSettings(data)
	if view.Selection != first || !view.HasKey[first.Provider] || !view.HasKey[second.Provider] || data.Keys[first.Provider] != firstKey {
		t.Fatal("changing providers or saving with a blank key lost a credential")
	}
	payload, err := json.Marshal(view)
	if err != nil || strings.Contains(string(payload), firstKey) || strings.Contains(string(payload), secondKey) {
		t.Fatal("settings view should contain only public information")
	}
	if err := updateSelection(&data, first, "test-replacement", false); err != nil || data.Keys[first.Provider] != "test-replacement" {
		t.Fatal("replacement key did not take effect")
	}
	if err := updateSelection(&data, first, "", true); err != nil || publicSettings(data).HasKey[first.Provider] || data.Keys[second.Provider] != secondKey {
		t.Fatal("deletion must apply only to the selected provider")
	}
}

func TestGeneralSettingsIndependentLanguageChoices(t *testing.T) {
	var data settings.Data
	if err := json.Unmarshal([]byte(`{"keys":{"openai":"fixture-only"},"personalInstruction":"Use SI units."}`), &data); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(data)
	if view.ReviewLanguage != "auto" || view.DraftLanguage != "en" || len(view.Languages) < 40 {
		t.Fatal("missing compatible language defaults")
	}
	if view.AppLanguage != "en" {
		t.Fatal("legacy settings must default to the English interface")
	}
	if err := updateGeneralSettings(&data, "ko", "de"); err != nil {
		t.Fatal(err)
	}
	if err := updateGeneralSettings(&data, "fr", "invalid"); err == nil || data.ReviewLanguage != "ko" || data.DraftLanguage != "de" {
		t.Fatal("invalid language settings partially changed data")
	}
	view = publicSettings(data)
	if view.ReviewLanguage != "ko" || view.DraftLanguage != "de" || !view.HasKey["openai"] || view.PersonalInstruction != "Use SI units." {
		t.Fatal("general preferences changed unrelated settings")
	}
	wire, err := json.Marshal(view)
	if err != nil || strings.Contains(string(wire), "fixture-only") {
		t.Fatal("public setting view included a key")
	}
}

func TestLanguageSettingsInterfaceLocale(t *testing.T) {
	data := settings.Data{
		ReviewLanguage: "ko",
		DraftLanguage:  "en",
		AppLanguage:    "unknown",
		Keys:           map[string]string{"openai": "fixture-only"},
	}
	view := publicSettings(data)
	if view.AppLanguage != "en" {
		t.Fatal("unavailable saved interface locale must default to English")
	}
	var ids []string
	for _, language := range view.AppLanguages {
		ids = append(ids, language.ID)
		if language.Name == "" || language.Search == "" {
			t.Fatalf("missing name or search aliases for %q", language.ID)
		}
	}
	want := []string{"en", "ko", "ja", "es", "fr", "de", "pt", "it", "ru", "id"}
	if !slices.Equal(ids, want) {
		t.Fatalf("interface language catalog = %v, want %v", ids, want)
	}
	if err := updateLanguageSettings(&data, "ko", "ja", "de"); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][3]string{
		{"ko", "en", ""},
		{"ko", "en", "zh-Hans"},
		{"ko", "en", "auto"},
		{"invalid", "ja", "ko"},
		{"ja", "invalid", "ko"},
	} {
		err := updateLanguageSettings(&data, invalid[0], invalid[1], invalid[2])
		if err == nil || data.ReviewLanguage != "ko" || data.DraftLanguage != "ja" || data.AppLanguage != "de" {
			t.Fatalf("invalid combined language settings modified data: %v", invalid)
		}
	}
	if err := updateGeneralSettings(&data, "zh-Hant", "en"); err != nil {
		t.Fatal(err)
	}
	view = publicSettings(data)
	if view.AppLanguage != "de" || view.ReviewLanguage != "zh-Hant" || view.DraftLanguage != "en" || !view.HasKey["openai"] {
		t.Fatal("legacy output language save affected the app locale or other settings")
	}
}

func TestPaperDialogInterfaceLocale(t *testing.T) {
	title, filter := paperDialogLabels("")
	if title != "Open file" || filter != "Manuscripts (*.docx, *.pdf, *.tex)" {
		t.Fatal("file dialog must default to English")
	}
	for _, option := range settings.AppLanguages() {
		title, filter := paperDialogLabels(option.ID)
		if title == "" || !strings.HasSuffix(filter, " (*.docx, *.pdf, *.tex)") {
			t.Fatalf("file dialog labels missing for %q", option.ID)
		}
	}
}

func TestInvalidSettingsKeepPreviousKey(t *testing.T) {
	data := settings.Data{Keys: make(map[string]string)}
	valid := publicSettings(data).Selection
	for _, change := range []struct {
		selected Selection
		key      string
		remove   bool
	}{
		{Selection{Provider: "other", Model: valid.Model, Effort: valid.Effort}, "test-secret", false},
		{valid, "test-secret\nheader", false},
		{valid, "test-secret", true},
	} {
		err := updateSelection(&data, change.selected, change.key, change.remove)
		if err == nil || strings.Contains(err.Error(), "test-secret") || len(data.Keys) != 0 || data.Provider != "" {
			t.Fatal("invalid update must leave settings unchanged and keep errors free of keys")
		}
	}
}

func TestRemoveAPIKeyIsIndependentOfSettingsSave(t *testing.T) {
	const accountModel = "ft:gpt-6-luna:project:sample:123"
	data := settings.Data{
		Provider: "openai", Model: accountModel, Effort: "default",
		Keys: map[string]string{"openai": "first-key", "google": "second-key"},
		ModelLists: provider.ModelLists{
			"openai": {{ID: accountModel, Name: accountModel, Efforts: []string{"default"}}},
			"google": {{ID: "account-model", Name: "Account model", Efforts: []string{"default"}}},
		},
		PersonalInstruction: "Keep this instruction.",
		CustomItems:         []prompts.CustomItem{{Name: "Item", Instruction: "Keep this item."}},
	}
	before := publicSettings(data).Selection
	if err := removeAPIKey(&data, "google"); err != nil {
		t.Fatal(err)
	}
	if data.Keys["openai"] != "first-key" || data.Keys["google"] != "" || data.ModelLists["google"] != nil || publicSettings(data).Selection != before {
		t.Fatal("removing an inactive provider key changed active settings")
	}
	if err := removeAPIKey(&data, "unknown"); err == nil || data.Keys["openai"] != "first-key" {
		t.Fatal("unknown provider must not remove any credential")
	}
	if err := removeAPIKey(&data, "openai"); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(data)
	if len(data.Keys) != 0 || data.ModelLists["openai"] != nil || view.Selection.Provider != "openai" || view.Selection.Model == accountModel || data.ModelLists.Validate(view.Selection.Provider, view.Selection.Model, view.Selection.Effort) != nil {
		t.Fatal("removing active key must clear its cache and replace an unavailable model")
	}
	if view.PersonalInstruction != "Keep this instruction." || len(view.CustomItems) != 1 || view.CustomItems[0].Name != "Item" {
		t.Fatal("key removal must keep unrelated settings")
	}
}

func TestReviewPanelWithExistingSettings(t *testing.T) {
	base := publicSettings(settings.Data{}).Selection
	old := fmt.Sprintf(`{"provider":%q,"model":%q,"effort":%q,"journal":"old journal","keys":{%q:"test-only"}}`, base.Provider, base.Model, base.Effort, base.Provider)
	var data settings.Data
	if err := json.Unmarshal([]byte(old), &data); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(data)
	if view.Selection != base || !view.HasKey[base.Provider] || len(view.Criteria) == 0 || view.Criteria[0].Name != "common" || len(view.Criteria[0].Items) == 0 {
		t.Fatal("the review panel must receive the saved model, key status and common criteria")
	}
	if view.CustomItems == nil || len(view.CustomItems) != 0 {
		t.Fatal("an old record must expose an empty custom item list")
	}
	if view.PersonalInstruction != "" {
		t.Fatal("an old record must expose an empty personal instruction")
	}
}

func TestAccountModelCanBeSavedAndIsClearedOnKeyChange(t *testing.T) {
	const id = "ft:gpt-6-luna:project:sample:123"
	model := provider.Model{ID: id, Name: id, Efforts: []string{"default"}}
	data := settings.Data{
		Keys:       map[string]string{"openai": "old-key"},
		ModelLists: provider.ModelLists{"openai": {model}},
	}
	selected := Selection{Provider: "openai", Model: id, Effort: "default"}
	if err := updateSelection(&data, selected, "", false); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var reopened settings.Data
	if err := json.Unmarshal(wire, &reopened); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(reopened)
	if view.Selection != selected || len(view.Providers[0].Models) != 1 || view.Providers[0].Models[0].ID != id {
		t.Fatal("saved selection must be available after restarting")
	}
	if err := updateSelection(&reopened, selected, "new-key", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.ModelLists["openai"]; ok {
		t.Fatal("account models leaked across keys")
	}
}

func TestCustomItemsSavedIndependently(t *testing.T) {
	data := settings.Data{Keys: map[string]string{}}
	company := publicSettings(data).Selection
	if err := updateSelection(&data, company, "fixture-only", false); err != nil {
		t.Fatal(err)
	}
	initial := []prompts.CustomItem{{Name: "Units", Instruction: "Compare the units in both tables."}}
	revised := []prompts.CustomItem{{Name: "Units and totals", Instruction: "Check units and totals."}}
	if err := replaceCustomItems(&data, initial, nil); err != nil {
		t.Fatal(err)
	}
	if err := replaceCustomItems(&data, revised, initial); err != nil {
		t.Fatal(err)
	}
	if err := replaceCustomItems(&data, nil, initial); err == nil {
		t.Fatal("a stale settings page deleted a newer item")
	}
	invalid := []prompts.CustomItem{{Name: "Empty", Instruction: " "}}
	if err := replaceCustomItems(&data, invalid, revised); err == nil {
		t.Fatal("an invalid instruction was saved")
	}
	if err := updateSelection(&data, company, "", false); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(data)
	if !slices.Equal(view.CustomItems, revised) || view.Selection != company || data.Keys[company.Provider] != "fixture-only" {
		t.Fatal("API and item settings must survive changes to either page")
	}
	if err := replaceCustomItems(&data, nil, revised); err != nil || len(publicSettings(data).CustomItems) != 0 || data.Keys[company.Provider] != "fixture-only" {
		t.Fatal("removing the last item must preserve API settings")
	}
}

func TestAISettingsPersonalInstructionLifecycle(t *testing.T) {
	data := settings.Data{Keys: map[string]string{}, CustomItems: []prompts.CustomItem{{Name: "Units", Instruction: "Check energy units."}}}
	selected := publicSettings(data).Selection
	const key = "test-only-credential"
	const personal = "Be concise.\nUse SI units."
	if err := updateAISettings(&data, selected, key, false, "  "+personal+"\r\n"); err != nil {
		t.Fatal(err)
	}
	view := publicSettings(data)
	if view.PersonalInstruction != personal || !view.HasKey[selected.Provider] || data.Keys[selected.Provider] != key || len(view.CustomItems) != 1 {
		t.Fatal("personal instruction, API settings and review items must remain independently available")
	}
	wire, err := json.Marshal(view)
	if err != nil || strings.Contains(string(wire), key) || !strings.Contains(string(wire), `"personalInstruction":"Be concise.\nUse SI units."`) {
		t.Fatal("public view must contain the instruction but not stored API credentials")
	}
	if err := updateAISettings(&data, selected, "replacement", false, strings.Repeat("x", prompts.MaxPersonalInstructionBytes+1)); err == nil ||
		data.PersonalInstruction != personal || data.Keys[selected.Provider] != key {
		t.Fatal("invalid personal instruction must not apply an API key change")
	}
	if err := updateAISettings(&data, selected, "not valid\nkey", false, "new personal"); err == nil || data.PersonalInstruction != personal || data.Keys[selected.Provider] != key {
		t.Fatal("invalid API settings must not apply a personal instruction change")
	}
	if err := updateSelection(&data, selected, "", false); err != nil || data.PersonalInstruction != personal {
		t.Fatal("legacy API settings update must preserve personal instruction")
	}
	if err := replaceCustomItems(&data, nil, data.CustomItems); err != nil || data.PersonalInstruction != personal {
		t.Fatal("review item updates must preserve personal instruction")
	}
	if err := updateAISettings(&data, selected, "", false, "  "); err != nil || data.PersonalInstruction != "" || data.Keys[selected.Provider] != key {
		t.Fatal("clearing personal instruction must preserve API credentials")
	}
}

type reviewTransport func(req *http.Request) (*http.Response, error)

func (f reviewTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestReviewPaperRoundTrip(t *testing.T) {
	group := prompts.Groups()[0]
	selected := prompts.Selection{Common: []string{group.Items[0]}, Custom: []string{"Energy units"}}
	settingsView := publicSettings(settings.Data{})
	openai := settingsView.Providers[0]
	company := Selection{Provider: openai.ID, Model: openai.Models[0].ID, Effort: "default"}
	data := settings.Data{Provider: company.Provider, Model: company.Model, Effort: company.Effort, Keys: map[string]string{company.Provider: "fixture-only"}}
	data.CustomItems = []prompts.CustomItem{
		{Name: "Energy units", Instruction: "Review kWh against the reported period."},
		{Name: "Unused item", Instruction: "Unselected custom instruction."},
	}
	data.PersonalInstruction = "Give constructive, concise feedback."
	data.ReviewLanguage = "ko"
	segments := []prompts.Segment{
		{ID: "b1", Text: "Research title"},
		{ID: "b2", Text: "Abstract and summary of the experiment."},
		{ID: "b3", Text: "Measurements were taken hourly for ten days."},
	}
	requestedSummary := prompts.ReviewSummary{
		Message: "The study reports an experiment.", MethodologyData: "Hourly measurements over ten days.", Results: "Quantitative findings not reported.",
	}

	calls := 0
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = reviewTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		var wire struct {
			Input []struct{ Role, Content string }
		}
		if err := json.NewDecoder(req.Body).Decode(&wire); err != nil {
			t.Fatal(err)
		}
		if len(wire.Input) != 2 || wire.Input[0].Role != "system" || wire.Input[1].Role != "user" {
			t.Fatalf("unexpected message layout: %#v", wire.Input)
		}
		sent := wire.Input[1].Content
		var input struct {
			Segments            []prompts.Segment
			PersonalInstruction string
			OutputLanguage      string
		}
		if err := json.Unmarshal([]byte(sent), &input); err != nil || !slices.Equal(input.Segments, segments) {
			t.Fatalf("all segments including the body must be sent: %q, %v", sent, err)
		}
		if input.PersonalInstruction != data.PersonalInstruction || !strings.Contains(wire.Input[0].Content, "personalInstruction") || input.OutputLanguage != "Korean" {
			t.Fatal("saved personal instruction was not sent as a separate, bounded review preference")
		}
		if !strings.Contains(sent, data.CustomItems[0].Instruction) || strings.Contains(sent, data.CustomItems[1].Instruction) {
			t.Fatal("send exactly the chosen custom instructions from the saved settings")
		}
		result := prompts.ReviewResult{
			Summary: requestedSummary,
			Groups: []prompts.ResultGroup{
				{Kind: "common", Name: selected.Common[0], Findings: []prompts.Finding{}},
				{Kind: "custom", Name: selected.Custom[0], Findings: []prompts.Finding{{
					Title: "Period", Current: "Hourly measurements", Evaluation: "Duration stated", Revision: "State the dates.",
					References: []prompts.Reference{{StartID: "b3", EndID: "b3", StartQuote: "Measurements were", EndQuote: "ten days.", Summary: "Measurement period", Relevance: "Defines the comparison period."}},
				}}},
			},
		}
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":%s}]}]}`, encoded)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	result, err := reviewPaper(t.Context(), segments, company, selected, data, nil)
	if err != nil || result.Summary != requestedSummary || len(result.Groups) != 2 || len(result.Groups[1].Findings) != 1 || !result.Groups[1].Findings[0].References[0].Resolved || calls != 1 {
		t.Fatalf("review round trip returned %+v, %v (%d requests)", result, err, calls)
	}
	for _, input := range []struct {
		segments []prompts.Segment
		criteria prompts.Selection
	}{
		{nil, selected},
		{segments, prompts.Selection{}},
	} {
		if _, err := reviewPaper(t.Context(), input.segments, company, input.criteria, data, nil); err == nil || calls != 1 {
			t.Fatal("review without text or checked items must stop before the network")
		}
	}
}
