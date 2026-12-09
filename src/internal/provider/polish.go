package provider

import (
	"context"
	"net/http"
	"strings"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

func Polish(ctx context.Context, providerID, modelID, effort, key string, input prompts.PolishInput, lists ModelLists, emit ProgressFunc, preferences ...string) (prompts.DraftResult, error) {
	return polish(ctx, http.DefaultTransport, providerID, modelID, effort, key, input, lists, emit, preferences...)
}

func polish(ctx context.Context, transport http.RoundTripper, providerID, modelID, effort, key string, input prompts.PolishInput, lists ModelLists, emit ProgressFunc, preferences ...string) (prompts.DraftResult, error) {
	system, user, err := prompts.PolishRequest(input, preferences...)
	if err != nil {
		return prompts.DraftResult{}, err
	}
	reply, err := generate(ctx, transport, providerID, modelID, effort, key, user, system, outputFormat{}, lists, emit)
	if err != nil {
		if strings.TrimSpace(reply) != "" {
			return prompts.DraftResult{Warning: err.Error(), Text: reply}, nil
		}
		return prompts.DraftResult{}, err
	}
	return prompts.DraftResult{Text: reply}, nil
}
