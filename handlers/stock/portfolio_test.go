package stock

import (
	"context"
	"testing"

	"goirc/db/model"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

// These cover only portfolios with no open lots, which need no live prices.

func TestHandlePortfolioEmpty(t *testing.T) {
	resetLedger(t)

	r := respondertest.Run(t, HandlePortfolio, "bob", "#chan", "!portfolio", `^!portfolio$`)
	r.AssertTexts(t, "bob: cash $1000 | no holdings | total $1000")
}

func TestHandlePortfolioClosedLots(t *testing.T) {
	resetLedger(t)
	ctx := context.Background()
	if _, err := Credit(ctx, model.New(db.DB), "bob", 50); err != nil {
		t.Fatal(err)
	}
	buy(t, "bob", "X", 10, 10)
	if _, err := sell(ctx, "bob", "X", 12, 0, true); err != nil {
		t.Fatal(err)
	}
	buy(t, "alice", "Y", 1, 10) // someone else's holding is ignored

	r := respondertest.Run(t, HandlePortfolio, "bob", "#chan", "!portfolio", `^!portfolio$`)
	r.AssertTexts(t, "bob: cash $1070 | no holdings | total $1070")
}
