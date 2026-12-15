package handlers

import (
	"context"
	"fmt"
	"goirc/internal/ai"
	"goirc/internal/responder"
)

// getCredits fetches the OpenRouter balance; tests replace it.
var getCredits = ai.GetOpenRouterCredits

func Balance(params responder.Responder) error {
	credits, err := getCredits(context.TODO())
	if err != nil {
		return fmt.Errorf("GetOpenRouterCredits: %w", err)
	}

	remaining := credits.TotalCredits - credits.TotalUsage

	params.Privmsgf(params.Target(), "%s: openrouter credit: $%.2f remaining ($%.2f total, $%.2f used)",
		params.Nick(), remaining, credits.TotalCredits, credits.TotalUsage)
	return nil
}
