package handlers

import (
	"context"
	"fmt"
	"goirc/internal/ai"
	"goirc/internal/responder"
)

func Balance(params responder.Responder) error {
	credits, err := ai.GetOpenRouterCredits(context.TODO())
	if err != nil {
		return fmt.Errorf("GetOpenRouterCredits: %w", err)
	}

	remaining := credits.TotalCredits - credits.TotalUsage

	params.Privmsgf(params.Target(), "%s: openrouter credit: $%.2f remaining ($%.2f total, $%.2f used)",
		params.Nick(), remaining, credits.TotalCredits, credits.TotalUsage)
	return nil
}
