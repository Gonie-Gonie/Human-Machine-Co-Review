package provider

import (
	"context"
	"net/http"
	"strings"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

func Draft(ctx context.Context, providerID, modelID, effort, key string, input prompts.DraftInput, lists ModelLists, emit ProgressFunc, personal ...string) (prompts.DraftResult, error) {
	return draft(ctx, http.DefaultTransport, providerID, modelID, effort, key, input, lists, emit, personal...)
}

func draft(ctx context.Context, transport http.RoundTripper, providerID, modelID, effort, key string, input prompts.DraftInput, lists ModelLists, emit ProgressFunc, personal ...string) (prompts.DraftResult, error) {
	system, user, err := prompts.DraftRequest(input, personal...)
	if err != nil {
		return prompts.DraftResult{}, err
	}
	// The final author-facing review is prose, not a machine-readable result.
	// Leave structured output disabled while retaining progress streaming.
	reply, err := generate(ctx, transport, providerID, modelID, effort, key, user, system, outputFormat{}, lists, emit)
	if err != nil {
		if strings.TrimSpace(reply) != "" {
			return prompts.DraftResult{Warning: err.Error(), Text: reply}, nil
		}
		return prompts.DraftResult{}, err
	}
	return prompts.DraftResult{Text: reply}, nil
}
