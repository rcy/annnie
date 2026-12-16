package stock

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"goirc/db/model"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const (
	symbolPattern = `^\$([a-zA-Z0-9.]+)$`
	buyPattern    = `^!buy (\S+) (\d+)$`
	sellPattern   = `^!sell (\S+)(?: (\d+))?$`
)

// chart builds a Yahoo chart API payload. A nil close is sent as JSON null.
func chart(price, prevClose float64, name string, closes ...any) string {
	payload := map[string]any{
		"chart": map[string]any{
			"result": []any{map[string]any{
				"meta": map[string]any{
					"symbol":             "AAPL",
					"longName":           name,
					"regularMarketPrice": price,
					"chartPreviousClose": prevClose,
					"currency":           "USD",
				},
				"indicators": map[string]any{
					"quote": []any{map[string]any{"close": closes}},
				},
			}},
			"error": nil,
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const chartNotFound = `{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found"}}}`

// charts maps symbol, then range, to the chart payload served for it.
type charts map[string]map[string]string

// fakeYahoo serves the chart and search APIs from c until the test ends.
// Unknown symbols or ranges get a chart error; a search for APPLE finds AAPL
// and any other search finds nothing. It returns the User-Agent of every
// request.
func fakeYahoo(t *testing.T, c charts) *[]string {
	t.Helper()
	var (
		mu     sync.Mutex
		agents []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agents = append(agents, r.Header.Get("User-Agent"))
		mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/v8/finance/chart/"):
			sym := strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")
			if body, ok := c[sym][r.URL.Query().Get("range")]; ok {
				_, _ = fmt.Fprint(w, body)
				return
			}
			_, _ = fmt.Fprint(w, chartNotFound)
		case r.URL.Path == "/v1/finance/search":
			if r.URL.Query().Get("q") == "APPLE" {
				_, _ = fmt.Fprint(w, `{"quotes":[{"symbol":"AAPL"}]}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"quotes":[]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	oldChart, oldSearch := chartBaseURL, searchBaseURL
	chartBaseURL, searchBaseURL = srv.URL, srv.URL
	t.Cleanup(func() {
		chartBaseURL, searchBaseURL = oldChart, oldSearch
		srv.Close()
	})
	return &agents
}

// aaplCharts serves AAPL at 110 with a full set of ranges.
var aaplCharts = charts{"AAPL": {
	"1d":  chart(110, 100, "Apple Inc."),
	"7d":  chart(110, 0, "Apple Inc.", 100.0),
	"1mo": chart(110, 0, "Apple Inc.", nil, 55.0),
	"1y":  chart(110, 0, "Apple Inc.", 220.0),
}}

// priced serves only the 1d AAPL chart at price, as buy and sell need.
func priced(price float64) charts {
	return charts{"AAPL": {"1d": chart(price, price, "Apple Inc.")}}
}

func allTxns(t *testing.T, nick string) []model.StockTransaction {
	t.Helper()
	txns, err := model.New(db.DB).NickStockTransactions(context.Background(), nick)
	if err != nil {
		t.Fatal(err)
	}
	return txns
}

func TestHandleSymbol(t *testing.T) {
	resetLedger(t)
	agents := fakeYahoo(t, aaplCharts)

	r := respondertest.Run(t, Handle, "rcy", "#test", "$aapl", symbolPattern)

	r.AssertTexts(t, "AAPL: Apple Inc. 110.00 USD (1d: +10.00%, 7d: +10.00%, 30d: +100.00%, 1y: -50.00%)")
	for _, a := range *agents {
		if a != "Mozilla/5.0" {
			t.Errorf("User-Agent = %q, want Mozilla/5.0", a)
		}
	}
}

func TestHandleNameSearchFallback(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, aaplCharts)

	r := respondertest.Run(t, Handle, "rcy", "#test", "$apple", symbolPattern)

	r.AssertTexts(t, "AAPL: Apple Inc. 110.00 USD (1d: +10.00%, 7d: +10.00%, 30d: +100.00%, 1y: -50.00%)")
}

func TestHandleNotFound(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, aaplCharts)

	r := respondertest.New(t, "rcy", "#test", "$NOPE", symbolPattern)
	err := Handle(r)
	if err == nil || err.Error() != "NOPE: not found" {
		t.Errorf("err = %v, want NOPE: not found", err)
	}
	r.AssertNothingSent(t)
}

func TestHandleChartError(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, charts{"AAPL": {
		"1d":  aaplCharts["AAPL"]["1d"],
		"7d":  aaplCharts["AAPL"]["7d"],
		"1mo": aaplCharts["AAPL"]["1mo"],
		// no 1y: the fake sends a chart error
	}})

	r := respondertest.New(t, "rcy", "#test", "$AAPL", symbolPattern)
	err := Handle(r)
	if err == nil || err.Error() != "AAPL: No data found" {
		t.Errorf("err = %v, want AAPL: No data found", err)
	}
	r.AssertNothingSent(t)
}

func TestHandleBuy(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, priced(50))

	r := respondertest.Run(t, HandleBuy, "rcy", "#test", "!buy aapl 100", buyPattern)

	r.AssertTexts(t, "rcy: bought $100 of AAPL @ $50.00/share")
	txns := allTxns(t, "rcy")
	if len(txns) != 1 {
		t.Fatalf("got %d rows, want 1", len(txns))
	}
	tx := txns[0]
	if tx.Verb != "BUY" || tx.Symbol != "AAPL" || !near(tx.AmountUsd, 100) || !near(tx.Shares, 2) || !near(tx.Price, 50) {
		t.Errorf("row = %+v, want BUY AAPL $100, 2 shares @ 50", tx)
	}
}

func TestHandleBuyInsufficientCash(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, priced(50))

	r := respondertest.Run(t, HandleBuy, "rcy", "#test", "!buy AAPL 2000", buyPattern)

	r.AssertTexts(t, "rcy: not enough cash ($1000.00 available)")
	if n := len(allTxns(t, "rcy")); n != 0 {
		t.Errorf("got %d rows, want 0", n)
	}
}

func TestHandleBuyNotFound(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, priced(50))

	r := respondertest.New(t, "rcy", "#test", "!buy NOPE 100", buyPattern)
	err := HandleBuy(r)
	if err == nil || err.Error() != "NOPE: not found" {
		t.Errorf("err = %v, want NOPE: not found", err)
	}
	r.AssertNothingSent(t)
	if n := len(allTxns(t, "rcy")); n != 0 {
		t.Errorf("got %d rows, want 0", n)
	}
}

func TestHandleSell(t *testing.T) {
	resetLedger(t)
	lot := buy(t, "rcy", "AAPL", 2, 50)
	fakeYahoo(t, priced(60))

	r := respondertest.Run(t, HandleSell, "rcy", "#test", "!sell AAPL 60", sellPattern)

	r.AssertTexts(t, "rcy: sold $60.00 of AAPL @ $60.00/share")
	got := sells(t, "rcy")
	if len(got) != 1 {
		t.Fatalf("got %d sell rows, want 1", len(got))
	}
	if got[0].LotID.Int64 != lot || !near(got[0].Shares, 1) || got[0].Symbol != "AAPL" {
		t.Errorf("sell row = lot %d, %v shares of %s; want lot %d, 1 share of AAPL", got[0].LotID.Int64, got[0].Shares, got[0].Symbol, lot)
	}
}

func TestHandleSellAll(t *testing.T) {
	resetLedger(t)
	buy(t, "rcy", "AAPL", 2, 50)
	fakeYahoo(t, priced(60))

	r := respondertest.Run(t, HandleSell, "rcy", "#test", "!sell AAPL", sellPattern)

	r.AssertTexts(t, "rcy: sold $120.00 of AAPL @ $60.00/share")
	if n := len(sells(t, "rcy")); n != 1 {
		t.Errorf("got %d sell rows, want 1", n)
	}
}

func TestHandleSellInsufficientShares(t *testing.T) {
	resetLedger(t)
	buy(t, "rcy", "AAPL", 2, 50)
	fakeYahoo(t, priced(60))

	r := respondertest.Run(t, HandleSell, "rcy", "#test", "!sell AAPL 500", sellPattern)

	r.AssertTexts(t, "rcy: not enough AAPL ($120.00 worth held)")
	if n := len(sells(t, "rcy")); n != 0 {
		t.Errorf("got %d sell rows, want 0", n)
	}
}

func TestHandleSellNotHeld(t *testing.T) {
	resetLedger(t)
	fakeYahoo(t, priced(60))

	r := respondertest.Run(t, HandleSell, "rcy", "#test", "!sell AAPL", sellPattern)

	r.AssertTexts(t, "rcy: you don't hold any AAPL")
	if n := len(sells(t, "rcy")); n != 0 {
		t.Errorf("got %d sell rows, want 0", n)
	}
}
