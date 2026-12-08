// Package provider sends text reviews to the supported providers' first-party APIs.
package provider

import (
	"errors"
	"slices"
)

type Provider struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Models []Model `json:"models"`
}

type Model struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Efforts []string `json:"efforts"`
}

// Catalog is also the backend allowlist. The first entry at each level is the UI default.
func Catalog() []Provider {
	full := []string{"default", "low", "medium", "high", "xhigh", "max"}
	return []Provider{
		{ID: "openai", Name: "OpenAI", Models: []Model{
			{"gpt-6.2-sol", "GPT-6.2 Sol", full},
			{"gpt-6.2-astra", "GPT-6.2 Astra", full},
		}},
		{ID: "google", Name: "Google", Models: []Model{
			{"gemini-3.8-flash", "Gemini 3.8 Flash", []string{"default", "low", "medium", "high"}},
			{"gemini-3.5-flash-lite", "Gemini 3.5 Flash-Lite", []string{"default", "minimal", "low", "medium", "high"}},
		}},
		{ID: "anthropic", Name: "Anthropic", Models: []Model{
			{"claude-sonnet-5-5", "Claude Sonnet 5.5", full},
			{"claude-opus-5-5", "Claude Opus 5.5", full},
		}},
		{ID: "xai", Name: "xAI", Models: []Model{
			{"grok-4.7", "Grok 4.7", []string{"default", "low", "medium", "high", "xhigh"}},
			{"grok-4.3", "Grok 4.3", []string{"default", "none", "low", "medium"}},
		}},
	}
}

func Validate(providerID, modelID, effort string) error {
	for _, p := range Catalog() {
		if p.ID != providerID {
			continue
		}
		for _, m := range p.Models {
			if m.ID == modelID && slices.Contains(m.Efforts, effort) {
				return nil
			}
		}
	}
	return errors.New("회사, 모델, 추론 수준을 확인하세요.")
}
