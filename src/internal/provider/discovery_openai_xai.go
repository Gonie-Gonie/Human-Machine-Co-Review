package provider

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// These are the generally available text models offered before the first key lookup.
// https://developers.openai.com/api/docs/models/all
func openAIModels() []Model {
	full := []string{"default", "low", "medium", "high", "xhigh", "max"}
	flexible := []string{"default", "none", "low", "medium", "high", "xhigh", "max"}
	earlier := []string{"default", "none", "low", "medium", "high", "xhigh"}
	pro := []string{"default", "medium", "high", "xhigh"}
	return []Model{
		{"gpt-6-luna", "GPT-6 Luna", flexible},
		{"gpt-6.1-terra", "GPT-6.1 Terra", flexible},
		{"gpt-6.2-sol", "GPT-6.2 Sol", full},
		{"gpt-6.2-astra", "GPT-6.2 Astra", full},
		{"gpt-6.1-sol", "GPT-6.1 Sol", full},
		{"gpt-6-sol", "GPT-6 Sol", flexible},
		{"gpt-6-astra", "GPT-6 Astra", full},
		{"gpt-5.6-luna", "GPT-5.6 Luna", flexible},
		{"gpt-5.6-terra", "GPT-5.6 Terra", flexible},
		{"gpt-5.6-sol", "GPT-5.6 Sol", flexible},
		{"gpt-5.5", "GPT-5.5", earlier},
		{"gpt-5.5-pro", "GPT-5.5 Pro", pro},
		{"gpt-5.4-mini", "GPT-5.4 mini", earlier},
		{"gpt-5.4", "GPT-5.4", earlier},
		{"gpt-5.4-pro", "GPT-5.4 Pro", pro},
		{"gpt-5.2", "GPT-5.2", earlier},
		{"gpt-5.2-pro", "GPT-5.2 Pro", pro},
		{"chat-latest", "Chat Latest", []string{"default"}},
	}
}

// https://docs.grok.com/developers/pricing
// https://docs.grok.com/developers/model-capabilities/text/reasoning
func xAIModels() []Model {
	reasoning := []string{"default", "low", "medium", "high", "xhigh"}
	fixed := []string{"default"}
	return []Model{
		{"grok-4.20-0309-non-reasoning", "Grok 4.20 (Non-Reasoning)", fixed},
		{"grok-4.3", "Grok 4.3", []string{"default", "none", "low", "medium"}},
		{"grok-4.7", "Grok 4.7", reasoning},
		{"grok-4.6", "Grok 4.6", reasoning},
		{"grok-4.5", "Grok 4.5", []string{"default", "low", "medium", "high"}},
		{"grok-4.20-0309-reasoning", "Grok 4.20 (Reasoning)", fixed},
		{"grok-4.20-multi-agent-0309", "Grok 4.20 Multi-Agent Beta", reasoning},
	}
}

var openAITextFamily = regexp.MustCompile(`^(?:gpt-(?:4o|4\.1|[5-9]|[1-9][0-9]+)(?:\.[0-9]+)*|o[1-9][0-9]*)(?:-|$)`)

// /v1/models returns IDs, not endpoint capabilities. Recognize text families
// while keeping specialized API/model routes out of the manuscript selector.
func openAITextModel(id string) bool {
	base := id
	if rest, ok := strings.CutPrefix(id, "ft:"); ok {
		var valid bool
		base, _, valid = strings.Cut(rest, ":")
		if !valid {
			return false
		}
	}
	if base == "chat-latest" {
		return true
	}
	if !openAITextFamily.MatchString(base) {
		return false
	}
	for part := range strings.SplitSeq(base, "-") {
		switch part {
		case "audio", "realtime", "live", "transcribe", "tts", "translate", "search", "research", "image", "video", "embedding", "moderation", "completions", "chat", "cyber":
			return false
		}
	}
	return true
}

func discoverOpenAI(ctx context.Context, client *http.Client, key string) ([]Model, error) {
	var page struct {
		Data []struct{ ID string } `json:"data"`
	}
	headers := http.Header{"Authorization": {"Bearer " + key}}
	if err := fetchModelPage(ctx, client, "https://api.openai.com/v1/models", headers, &page); err != nil {
		return nil, err
	}
	// These retiring models still work for accounts that list them. Keep their
	// reasoning controls without advertising them to new, offline configurations.
	gpt5 := []string{"default", "minimal", "low", "medium", "high"}
	catalog := append(openAIModels(),
		Model{"gpt-5.4-nano", "GPT-5.4 nano", []string{"default", "none", "low", "medium", "high", "xhigh"}},
		Model{"gpt-5.3-codex", "GPT-5.3 Codex", []string{"default", "low", "medium", "high", "xhigh"}},
		Model{"gpt-5.1", "GPT-5.1", []string{"default", "none", "low", "medium", "high"}},
		Model{"gpt-5", "GPT-5", gpt5},
		Model{"gpt-5-mini", "GPT-5 mini", gpt5},
		Model{"gpt-5-nano", "GPT-5 nano", gpt5},
		Model{"gpt-5-pro", "GPT-5 Pro", []string{"default", "high"}},
	)
	var models []Model
	for _, m := range page.Data {
		if openAITextModel(m.ID) {
			models = append(models, modelForID(m.ID, m.ID, catalog))
		}
	}
	return models, nil
}

func discoverXAI(ctx context.Context, client *http.Client, key string) ([]Model, error) {
	var page struct {
		Models []struct {
			ID           string   `json:"id"`
			OwnedBy      string   `json:"owned_by"`
			Aliases      []string `json:"aliases"`
			Input        []string `json:"input_modalities"`
			Output       []string `json:"output_modalities"`
			Capabilities struct {
				Efforts []string `json:"reasoning_effort"`
			} `json:"capabilities"`
		} `json:"models"`
	}
	headers := http.Header{"Authorization": {"Bearer " + key}}
	if err := fetchModelPage(ctx, client, "https://api.x.ai/v1/language-models", headers, &page); err != nil {
		return nil, err
	}
	catalog := xAIModels()
	var models []Model
	for _, m := range page.Models {
		if !slices.Contains(m.Input, "text") || !slices.Contains(m.Output, "text") || m.ID == "" {
			continue
		}
		// The endpoint lists language models, but a third-party model is not an xAI model.
		switch strings.ToLower(m.OwnedBy) {
		case "xai", "x.ai", "spacexai", "spacexsi":
		case "":
			if !strings.HasPrefix(m.ID, "grok-") && m.ID != "latest" {
				continue
			}
		default:
			continue
		}
		model := modelForID(m.ID, m.ID, catalog)
		if m.Capabilities.Efforts != nil {
			model.Efforts = []string{"default"}
			for _, effort := range m.Capabilities.Efforts {
				if effort != "" && !slices.Contains(model.Efforts, effort) {
					model.Efforts = append(model.Efforts, effort)
				}
			}
		}
		models = append(models, model)
		for _, alias := range m.Aliases {
			if alias != "" && alias != m.ID {
				models = append(models, Model{alias, alias, model.Efforts})
			}
		}
	}
	return models, nil
}
