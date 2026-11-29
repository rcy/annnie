package stock

import (
	"context"
	"errors"
	"math"
	"testing"

	"goirc/db/model"
	db "goirc/model"
)

// resetLedger empties stock_transactions. The test database is :memory:, so it
// must stay on one connection to be the same database throughout.
func resetLedger(t *testing.T) {
	t.Helper()
	db.DB.SetMaxOpenConns(1)
	if _, err := db.DB.Exec("delete from stock_transactions"); err != nil {
		t.Fatal(err)
	}
}

func buy(t *testing.T, nick, symbol string, shares, price float64) int64 {
	t.Helper()
	id, err := model.New(db.DB).InsertStockTransaction(context.Background(), model.InsertStockTransactionParams{
		Nick: nick, Verb: "BUY", Symbol: symbol, AmountUsd: shares * price, Shares: shares, Price: price,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func sells(t *testing.T, nick string) []model.StockTransaction {
	t.Helper()
	txns, err := model.New(db.DB).NickStockTransactions(context.Background(), nick)
	if err != nil {
		t.Fatal(err)
	}
	var out []model.StockTransaction
	for _, tx := range txns {
		if tx.Verb == "SELL" {
			out = append(out, tx)
		}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestSellSpanningLotsWritesOneRowPerLot(t *testing.T) {
	resetLedger(t)
	first := buy(t, "rcy", "X", 3, 10)
	second := buy(t, "rcy", "X", 2, 10)

	// 4 shares at $20: all 3 from the first lot, 1 from the second.
	sold, err := sell(context.Background(), "rcy", "X", 20, 80, false)
	if err != nil {
		t.Fatal(err)
	}
	if sold != 80 {
		t.Errorf("sold $%v, want $80", sold)
	}

	got := sells(t, "rcy")
	if len(got) != 2 {
		t.Fatalf("got %d sell rows, want 2", len(got))
	}
	if got[0].LotID.Int64 != first || !near(got[0].Shares, 3) || !near(got[0].AmountUsd, 60) {
		t.Errorf("row 1 = lot %d, %v shares, $%v; want lot %d, 3 shares, $60", got[0].LotID.Int64, got[0].Shares, got[0].AmountUsd, first)
	}
	if got[1].LotID.Int64 != second || !near(got[1].Shares, 1) || !near(got[1].AmountUsd, 20) {
		t.Errorf("row 2 = lot %d, %v shares, $%v; want lot %d, 1 share, $20", got[1].LotID.Int64, got[1].Shares, got[1].AmountUsd, second)
	}

	// What's left is 1 share of the second lot, with its cost basis halved.
	txns, _ := model.New(db.DB).NickStockTransactions(context.Background(), "rcy")
	open := buildLots(txns)
	if len(open) != 1 || open[0].id != second || !near(open[0].shares, 1) || !near(open[0].costBasis, 10) {
		t.Errorf("open lots = %+v, want lot %d with 1 share and $10 cost basis", open, second)
	}
}

func TestSellAllClosesEveryLot(t *testing.T) {
	resetLedger(t)
	buy(t, "rcy", "X", 3, 10)
	buy(t, "rcy", "X", 2, 10)
	buy(t, "rcy", "Y", 1, 10) // another symbol, untouched

	sold, err := sell(context.Background(), "rcy", "X", 20, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if !near(sold, 100) {
		t.Errorf("sold $%v, want $100", sold)
	}
	if n := len(sells(t, "rcy")); n != 2 {
		t.Errorf("got %d sell rows, want 2", n)
	}
	txns, _ := model.New(db.DB).NickStockTransactions(context.Background(), "rcy")
	open := buildLots(txns)
	if len(open) != 1 || open[0].symbol != "Y" {
		t.Errorf("open lots = %+v, want only Y", open)
	}
}

func TestSellMoreThanHeldIsRefused(t *testing.T) {
	resetLedger(t)
	buy(t, "rcy", "X", 1, 10)

	_, err := sell(context.Background(), "rcy", "X", 10, 50, false)
	var r refusal
	if !errors.As(err, &r) {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if n := len(sells(t, "rcy")); n != 0 {
		t.Errorf("got %d sell rows, want 0", n)
	}

	_, err = sell(context.Background(), "rcy", "Z", 10, 0, true)
	if !errors.As(err, &r) {
		t.Fatalf("selling all of nothing: err = %v, want a refusal", err)
	}
}
