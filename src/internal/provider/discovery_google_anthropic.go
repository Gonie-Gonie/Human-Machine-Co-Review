package provider

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// These public choices are available before a key is entered. Discovery can
// add snapshots and previews available to the specific Google project.
func googleModels() []Model {
	lite := []string{"default", "minimal", "low", "medium", "high"}
	standard := []string{"default", "low", "medium", "high"}
	extended := []string{"default", "low", "medium", "high", "xhigh"}
	gemma := []string{"default", "minimal", "high"}
	return []Model{
		{"gemini-3.1-flash-lite", "Gemini 3.1 Flash-Lite", lite},
		{"gemini-3.5-flash-lite", "Gemini 3.5 Flash-Lite", lite},
		{"gemini-3.8-flash", "Gemini 3.8 Flash", standard},
		{"gemini-3.6-flash", "Gemini 3.6 Flash", lite},
		{"gemini-4-hydrogen", "Gemini 4 Hydrogen", extended},
		{"gemini-4-neon", "Gemini 4 Neon", extended},
		{"gemini-4-carbon", "Gemini 4 Carbon", standard},
		{"gemini-3.1-pro-preview", "Gemini 3.1 Pro (Preview)", standard},
		{"gemini-3-flash-preview", "Gemini 3 Flash (Preview)", lite},
		{"gemma-4-26b-a4b-it", "Gemma 4 26B A4B", gemma},
		{"gemma-4-31b-it", "Gemma 4 31B", gemma},
	}
}

func anthropicModels() []Model {
	full := []string{"default", "low", "medium", "high", "xhigh", "max"}
	older := []string{"default", "low", "medium", "high", "max"}
	return []Model{
		{"claude-haiku-5-5", "Claude Haiku 5.5", full},
		{"claude-sonnet-5-5", "Claude Sonnet 5.5", full},
		{"claude-opus-5-5", "Claude Opus 5.5", full},
		{"claude-fable-5-2", "Claude Fable 5.2", full},
		{"claude-haiku-4-5-20251001", "Claude Haiku 4.5", []string{"default"}},
		{"claude-sonnet-5", "Claude Sonnet 5", full},
		{"claude-sonnet-4-6", "Claude Sonnet 4.6", older},
		{"claude-opus-5", "Claude Opus 5", full},
		{"claude-opus-4-8", "Claude Opus 4.8", full},
		{"claude-opus-4-7", "Claude Opus 4.7", full},
		{"claude-opus-4-6", "Claude Opus 4.6", older},
		{"claude-fable-5-1", "Claude Fable 5.1", full},
		{"claude-fable-5", "Claude Fable 5", full},
	}
}

// Google lists models from multiple publishers. Its Model resource advertises
// methods but not output modalities. Exclude specialist Gemini families that
// also advertise generateContent (image generation, audio, robotics, etc.).
var googleFamily = regexp.MustCompile(`^(gemini|gemma)-[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func googleTextModel(id string) bool {
	if !googleFamily.MatchString(id) || strings.HasPrefix(id, "gemma-3-") {
		return false
	}
	for token := range strings.SplitSeq(id, "-") {
		switch token {
		case "audio", "tts", "live", "image", "imagen", "banana", "embedding", "embed", "robotics",
			"transcribe", "translate", "music", "computer", "vision", "decision",
			"research", "permissive", "video":
			return false
		}
	}
	return true
}

func discoverGoogle(ctx context.Context, client *http.Client, key string) ([]Model, error) {
	const endpoint = "https://generativelanguage.googleapis.com/v1beta/models"
	headers := http.Header{}
	headers.Set("x-goog-api-key", key)
	choices := googleModels()
	models := []Model{}
	seen := make(map[string]bool)
	query := url.Values{"pageSize": {"1000"}}
	for {
		var page struct {
			Models []struct {
				Name        string   `json:"name"`
				DisplayName string   `json:"displayName"`
				Methods     []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			Next string `json:"nextPageToken"`
		}
		if err := fetchModelPage(ctx, client, endpoint+"?"+query.Encode(), headers, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Models {
			id, ok := strings.CutPrefix(m.Name, "models/")
			if ok && googleTextModel(id) && slices.Contains(m.Methods, "generateContent") {
				models = append(models, modelForID(id, m.DisplayName, choices))
			}
		}
		if page.Next == "" {
			return models, nil
		}
		if seen[page.Next] {
			return nil, errors.New("Google 모델 목록의 다음 페이지를 확인할 수 없습니다.")
		}
		seen[page.Next] = true
		query.Set("pageToken", page.Next)
	}
}

type anthropicSupport struct {
	Supported bool `json:"supported"`
}

type anthropicModel struct {
	ID           string `json:"id"`
	DisplayName  string `json:"display_name"`
	Lifecycle    string `json:"lifecycle"`
	Capabilities struct {
		Effort *struct {
			Supported bool             `json:"supported"`
			Low       anthropicSupport `json:"low"`
			Medium    anthropicSupport `json:"medium"`
			High      anthropicSupport `json:"high"`
			XHigh     anthropicSupport `json:"xhigh"`
			Max       anthropicSupport `json:"max"`
		} `json:"effort"`
	} `json:"capabilities"`
}

func (m anthropicModel) model(choices []Model) Model {
	model := modelForID(m.ID, m.DisplayName, choices)
	if effort := m.Capabilities.Effort; effort != nil {
		model.Efforts = []string{"default"}
		if effort.Supported {
			for _, level := range []struct {
				name    string
				support anthropicSupport
			}{
				{"low", effort.Low}, {"medium", effort.Medium}, {"high", effort.High},
				{"xhigh", effort.XHigh}, {"max", effort.Max},
			} {
				if level.support.Supported {
					model.Efforts = append(model.Efforts, level.name)
				}
			}
		}
	}
	return model
}

func discoverAnthropic(ctx context.Context, client *http.Client, key string) ([]Model, error) {
	const endpoint = "https://api.anthropic.com/v1/models"
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+key)
	headers.Set("anthropic-version", "2026-10-21")
	choices := anthropicModels()
	models := []Model{}
	seen := make(map[string]bool)
	query := url.Values{"limit": {"1000"}}
	for {
		var page struct {
			Data []anthropicModel `json:"data"`
			More bool             `json:"has_more"`
			Last string           `json:"last_id"`
		}
		if err := fetchModelPage(ctx, client, endpoint+"?"+query.Encode(), headers, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Data {
			if m.Lifecycle != "retired" && strings.HasPrefix(m.ID, "claude-") {
				models = append(models, m.model(choices))
			}
		}
		if !page.More {
			return models, nil
		}
		if page.Last == "" || seen[page.Last] {
			return nil, errors.New("Anthropic 모델 목록의 다음 페이지를 확인할 수 없습니다.")
		}
		seen[page.Last] = true
		query.Set("after_id", page.Last)
	}
}
