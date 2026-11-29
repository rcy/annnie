package stock

import (
	"database/sql"
	"goirc/db/model"
	"math"
	"reflect"
	"testing"
)

func TestGrantsAreNotMarketGains(t *testing.T) {
	txns := []model.StockTransaction{
		{Verb: "CREDIT", AmountUsd: 40},
		{Verb: "BUY", Symbol: "X", AmountUsd: 40, Shares: 4, Price: 10},
	}

	cash := cashBalance(txns)
	if cash != 1000 {
		t.Errorf("cash: got %v, want 1000", cash)
	}

	// the 4 shares are now worth $50
	if got := marketPnL(cash+50, txns); got != 10 {
		t.Errorf("pnl: got %v, want 10", got)
	}
}

func TestDebitsAreNotMarketLosses(t *testing.T) {
	txns := []model.StockTransaction{
		{Verb: "BUY", Symbol: "X", AmountUsd: 1000, Shares: 100, Price: 10},
		{Verb: "DEBIT", AmountUsd: 10},
	}

	cash := cashBalance(txns)
	if cash != -10 {
		t.Errorf("cash: got %v, want -10", cash)
	}

	// the 100 shares are still worth $1000
	if got := marketPnL(cash+1000, txns); got != 0 {
		t.Errorf("pnl: got %v, want 0", got)
	}
}

func TestRealizedGains(t *testing.T) {
	lot := func(id int64) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: true} }
	txns := []model.StockTransaction{
		{ID: 1, Verb: "BUY", Symbol: "X", AmountUsd: 30, Shares: 3, Price: 10},
		{ID: 2, Verb: "BUY", Symbol: "X", AmountUsd: 40, Shares: 2, Price: 20},
		// one sale of 4 shares at $15, split across both lots
		{ID: 3, Verb: "SELL", Symbol: "X", AmountUsd: 45, Shares: 3, Price: 15, LotID: lot(1)},
		{ID: 4, Verb: "SELL", Symbol: "X", AmountUsd: 15, Shares: 1, Price: 15, LotID: lot(2)},
		{ID: 5, Verb: "CREDIT", AmountUsd: 10},
		{ID: 6, Verb: "SELL", Symbol: "Y", AmountUsd: 5, Shares: 1, Price: 5, LotID: lot(99)}, // lot not in txns
	}
	got := RealizedGains(txns)
	want := map[int64]float64{3: 15, 4: -5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// A sale at the buy price is exactly zero, not a hair either side. These
	// numbers came out at -4.5e-17 before rounding on arm64.
	shares := 0.0020290149132596125
	txns = []model.StockTransaction{
		{ID: 1, Verb: "BUY", Symbol: "X", AmountUsd: 1, Shares: shares, Price: 492.85},
		{ID: 2, Verb: "SELL", Symbol: "X", AmountUsd: 1, Shares: shares, Price: 492.85, LotID: lot(1)},
	}
	got = RealizedGains(txns)
	if g := got[2]; g != 0 || math.Signbit(g) {
		t.Errorf("break-even gain = %v, want 0", g)
	}
	txns[1].AmountUsd = 1.004 // rounds to the cent
	got = RealizedGains(txns)
	want = map[int64]float64{2: 0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLotOf(t *testing.T) {
	for _, tc := range []struct {
		txn  model.StockTransaction
		want int64
	}{
		{model.StockTransaction{ID: 7, Verb: "BUY"}, 7},
		{model.StockTransaction{ID: 8, Verb: "SELL", LotID: sql.NullInt64{Int64: 7, Valid: true}}, 7},
		{model.StockTransaction{ID: 9, Verb: "SELL"}, 0},
		{model.StockTransaction{ID: 10, Verb: "CREDIT"}, 0},
	} {
		if got := LotOf(tc.txn); got != tc.want {
			t.Errorf("LotOf(%s %d) = %d, want %d", tc.txn.Verb, tc.txn.ID, got, tc.want)
		}
	}
}
