// Package provider sends text reviews to the supported providers' first-party APIs.
package provider

import (
	"errors"
	"regexp"
	"slices"
	"strings"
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
	return []Provider{
		{ID: "openai", Name: "OpenAI", Models: openAIModels()},
		{ID: "google", Name: "Google", Models: googleModels()},
		{ID: "anthropic", Name: "Anthropic", Models: anthropicModels()},
		{ID: "xai", Name: "xAI", Models: xAIModels()},
	}
}

// ModelLists contains the last model listing obtained with each saved credential.
type ModelLists map[string][]Model

func (lists ModelLists) Providers() []Provider {
	providers := Catalog()
	for i, p := range providers {
		if models := lists[p.ID]; len(models) > 0 {
			providers[i].Models = models
		}
	}
	return providers
}

func (lists ModelLists) Validate(providerID, modelID, effort string) error {
	if !validModelID(modelID) {
		return errors.New("모델 ID를 확인하세요.")
	}
	for _, p := range lists.Providers() {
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

// IDs can contain colons in OpenAI fine-tunes. Google IDs become a single URL path segment.
var modelIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]*$`)
var modelDate = regexp.MustCompile(`-(?:[0-9]{4}-[0-9]{2}-[0-9]{2}|[0-9]{8})$`)

func validModelID(id string) bool { return modelIDPattern.MatchString(id) }

func modelForID(id, label string, choices []Model) Model {
	base := modelDate.ReplaceAllString(id, "")
	for _, choice := range choices {
		if choice.ID == id {
			return choice
		}
	}
	for _, choice := range choices {
		if base != id && choice.ID == base {
			return Model{id, id, choice.Efforts}
		}
	}
	if strings.TrimSpace(label) == "" {
		label = id
	}
	return Model{id, label, []string{"default"}}
}
