// Package settings stores the desktop app's preferences and API keys for the current user.
package settings

import (
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
)

// Data stays in the Go backend. The UI receives a separate view without Keys.
type Data struct {
	ModelLists          provider.ModelLists  `json:"modelLists,omitempty"`
	Provider            string               `json:"provider"`
	Model               string               `json:"model"`
	Effort              string               `json:"effort"`
	Keys                map[string]string    `json:"keys"`
	CustomItems         []prompts.CustomItem `json:"customItems,omitempty"`
	PersonalInstruction string               `json:"personalInstruction,omitempty"`
	ReviewLanguage      string               `json:"reviewLanguage,omitempty"`
	DraftLanguage       string               `json:"draftLanguage,omitempty"`
	AppLanguage         string               `json:"appLanguage,omitempty"`
}
