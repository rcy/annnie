package handlers

import (
	"context"
	"errors"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/responder/respondertest"
)

const balancePattern = `^!balance$`

func fakeCredits(t *testing.T, c *ai.OpenRouterCredits, err error) {
	t.Helper()
	old := getCredits
	getCredits = func(context.Context) (*ai.OpenRouterCredits, error) { return c, err }
	t.Cleanup(func() { getCredits = old })
}

func TestBalance(t *testing.T) {
	fakeCredits(t, &ai.OpenRouterCredits{TotalCredits: 10, TotalUsage: 3.456}, nil)

	r := respondertest.Run(t, Balance, "alice", "#chan", "!balance", balancePattern)
	r.AssertTexts(t, "alice: openrouter credit: $6.54 remaining ($10.00 total, $3.46 used)")
}

func TestBalanceError(t *testing.T) {
	boom := errors.New("boom")
	fakeCredits(t, nil, boom)

	r := respondertest.New(t, "alice", "#chan", "!balance", balancePattern)
	err := Balance(r)
	if !errors.Is(err, boom) || err.Error() != "GetOpenRouterCredits: boom" {
		t.Errorf("err = %v", err)
	}
	r.AssertNothingSent(t)
}
