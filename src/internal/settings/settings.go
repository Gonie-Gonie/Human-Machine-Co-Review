// Package settings stores the desktop app's preferences and API keys for the current user.
package settings

// Data stays in the Go backend. The UI receives a separate view without Keys.
type Data struct {
	Provider string            `json:"provider"`
	Model    string            `json:"model"`
	Effort   string            `json:"effort"`
	Keys     map[string]string `json:"keys"`
}
