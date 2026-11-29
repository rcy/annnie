package stock

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goirc/db/model"
	"goirc/internal/lots"
	"goirc/internal/responder"
	db "goirc/model"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

const startingCash = 1000.0

func HandleBuy(params responder.Responder) error {
	symbol := strings.ToUpper(params.Match(1))
	amountStr := params.Match(2)
	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		return fmt.Errorf("invalid amount: %s", amountStr)
	}

	resolved, err := resolveSymbol(symbol)
	if err != nil {
		return err
	}
	symbol = resolved

	qr, err := fetchQuote(symbol, "1d", "1d")
	if err != nil {
		return err
	}
	if qr.Chart.Error != nil {
		return fmt.Errorf("%s: %s", symbol, qr.Chart.Error.Description)
	}
	if len(qr.Chart.Result) == 0 {
		return fmt.Errorf("%s: not found", symbol)
	}
	price := qr.Chart.Result[0].Meta.RegularMarketPrice

	q := model.New(db.DB.DB)
	nick := params.Nick()
	ctx := context.Background()

	txns, err := q.NickStockTransactions(ctx, nick)
	if err != nil {
		return err
	}

	cash := cashBalance(txns)
	if cash < amount {
		params.Privmsgf(params.Target(), "%s: not enough cash ($%.2f available)", nick, cash)
		return nil
	}

	shares := amount / price

	_, err = q.InsertStockTransaction(ctx, model.InsertStockTransactionParams{
		Nick:      nick,
		Verb:      "BUY",
		Symbol:    symbol,
		AmountUsd: amount,
		Shares:    shares,
		Price:     price,
	})
	if err != nil {
		return err
	}

	params.Privmsgf(params.Target(), "%s: bought $%.0f of %s @ $%.2f/share", nick, amount, symbol, price)
	return nil
}

func HandleSell(params responder.Responder) error {
	symbol := strings.ToUpper(params.Match(1))
	amountStr := params.Match(2)
	sellAll := amountStr == ""

	var amount float64
	if !sellAll {
		var err error
		amount, err = strconv.ParseFloat(amountStr, 64)
		if err != nil {
			return fmt.Errorf("invalid amount: %s", amountStr)
		}
	}

	resolved, err := resolveSymbol(symbol)
	if err != nil {
		return err
	}
	symbol = resolved

	qr, err := fetchQuote(symbol, "1d", "1d")
	if err != nil {
		return err
	}
	if qr.Chart.Error != nil {
		return fmt.Errorf("%s: %s", symbol, qr.Chart.Error.Description)
	}
	if len(qr.Chart.Result) == 0 {
		return fmt.Errorf("%s: not found", symbol)
	}
	price := qr.Chart.Result[0].Meta.RegularMarketPrice

	nick := params.Nick()
	sold, err := sell(context.Background(), nick, symbol, price, amount, sellAll)
	var r refusal
	if errors.As(err, &r) {
		params.Privmsgf(params.Target(), "%s: %s", nick, r)
		return nil
	}
	if err != nil {
		return err
	}

	params.Privmsgf(params.Target(), "%s: sold $%.2f of %s @ $%.2f/share", nick, sold, symbol, price)
	return nil
}

// refusal is a sale that can't go ahead, explained to the seller.
type refusal string

func (r refusal) Error() string { return string(r) }

// sell sells amount dollars of nick's symbol at price, or everything held if
// all is set, and returns the dollars sold. It writes one SELL row per lot the
// sale draws from, oldest lot first. It returns a refusal if nick doesn't hold
// enough.
func sell(ctx context.Context, nick, symbol string, price, amount float64, all bool) (float64, error) {
	// Read the open lots and write the sale in one transaction, so that two
	// sales at once can't both take the same shares.
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := model.New(db.DB.DB).WithTx(tx)

	txns, err := q.NickStockTransactions(ctx, nick)
	if err != nil {
		return 0, err
	}

	var open []lots.Lot
	var held float64
	for _, l := range buildLots(txns) {
		if l.symbol == symbol {
			open = append(open, lots.Lot{ID: l.id, Shares: l.shares})
			held += l.shares
		}
	}

	var shares float64
	if all {
		if held < lots.Dust {
			return 0, refusal(fmt.Sprintf("you don't hold any %s", symbol))
		}
		shares = held
		amount = shares * price
	} else {
		shares = amount / price
		if currentValue := held * price; currentValue < amount {
			return 0, refusal(fmt.Sprintf("not enough %s ($%.2f worth held)", symbol, currentValue))
		}
	}

	takes, short := lots.Allocate(open, shares)
	if len(takes) == 0 {
		return 0, fmt.Errorf("%s: no lots to sell from", symbol)
	}
	takes[len(takes)-1].Shares += short // a rounding hair over what's held
	amounts := lots.Amounts(takes, amount)
	for i, take := range takes {
		_, err = q.InsertStockTransaction(ctx, model.InsertStockTransactionParams{
			Nick:      nick,
			Verb:      "SELL",
			Symbol:    symbol,
			AmountUsd: amounts[i],
			Shares:    take.Shares,
			Price:     price,
			LotID:     sql.NullInt64{Int64: take.LotID, Valid: true},
		})
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return amount, nil
}

// lot represents a single buy that may have been partially sold.
type lot struct {
	id        int64 // the BUY transaction
	symbol    string
	buyDate   time.Time
	buyPrice  float64
	shares    float64 // remaining shares in this lot
	costBasis float64 // remaining cost basis for this lot
}

// buildLots computes open lots, oldest first: each BUY, less the SELLs linked
// to it.
func buildLots(txns []model.StockTransaction) []lot {
	var all []lot
	index := map[int64]int{}
	for _, t := range txns {
		switch t.Verb {
		case "BUY":
			index[t.ID] = len(all)
			all = append(all, lot{
				id:        t.ID,
				symbol:    t.Symbol,
				buyDate:   t.CreatedAt,
				buyPrice:  t.Price,
				shares:    t.Shares,
				costBasis: t.AmountUsd,
			})
		case "SELL":
			i, ok := index[t.LotID.Int64]
			if !t.LotID.Valid || !ok {
				continue
			}
			l := &all[i]
			if l.shares > 0 {
				l.costBasis -= (t.Shares / l.shares) * l.costBasis
			}
			l.shares -= t.Shares
		}
	}
	var open []lot
	for _, l := range all {
		if l.shares >= lots.Dust {
			open = append(open, l)
		}
	}
	return open
}

func HandlePortfolio(params responder.Responder) error {
	q := model.New(db.DB.DB)
	nick := params.Nick()
	ctx := context.Background()

	txns, err := q.NickStockTransactions(ctx, nick)
	if err != nil {
		return err
	}

	cash := cashBalance(txns)
	lots := buildLots(txns)

	if len(lots) == 0 {
		params.Privmsgf(params.Target(), "%s: cash $%.0f | no holdings | total $%.0f", nick, math.Floor(cash), math.Floor(cash))
		return nil
	}

	// Collect unique symbols to fetch prices
	symbolSet := map[string]bool{}
	for _, l := range lots {
		symbolSet[l.symbol] = true
	}

	// Fetch current prices in parallel
	type priceResult struct {
		symbol string
		price  float64
		err    error
	}
	var wg sync.WaitGroup
	priceCh := make(chan priceResult, len(symbolSet))
	for sym := range symbolSet {
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			qr, err := fetchQuote(s, "1d", "1d")
			if err != nil {
				priceCh <- priceResult{s, 0, err}
				return
			}
			if len(qr.Chart.Result) == 0 {
				priceCh <- priceResult{s, 0, fmt.Errorf("%s: not found", s)}
				return
			}
			priceCh <- priceResult{s, qr.Chart.Result[0].Meta.RegularMarketPrice, nil}
		}(sym)
	}
	wg.Wait()
	close(priceCh)

	prices := map[string]float64{}
	for r := range priceCh {
		if r.err != nil {
			return r.err
		}
		prices[r.symbol] = r.price
	}

	// Build output — single line
	var totalValue float64
	var holdings []string
	for _, l := range lots {
		mktVal := l.shares * prices[l.symbol]
		totalValue += mktVal
		pnl := mktVal - l.costBasis
		arrow := "↑"
		if pnl < 0 {
			arrow = "↓"
			pnl = -pnl
		}
		holdings = append(holdings, fmt.Sprintf("%s %s $%.0f%s%.0f", l.symbol, l.buyDate.Format("Jan2"), mktVal, arrow, pnl))
	}

	portfolio := cash + totalValue
	pnl := marketPnL(portfolio, txns)
	arrow := "↑"
	if pnl < 0 {
		arrow = "↓"
		pnl = -pnl
	}
	parts := []string{fmt.Sprintf("total $%.0f%s%.0f", portfolio, arrow, pnl), fmt.Sprintf("cash $%.0f", math.Floor(cash))}
	parts = append(parts, holdings...)
	params.Privmsgf(params.Target(), "%s: %s", nick, strings.Join(parts, ", "))
	return nil
}

func cashBalance(txns []model.StockTransaction) float64 {
	cash := startingCash
	for _, t := range txns {
		switch t.Verb {
		case "BUY":
			cash -= t.AmountUsd
		case "SELL", "CREDIT":
			cash += t.AmountUsd
		case "DEBIT":
			cash -= t.AmountUsd
		}
	}
	return cash
}

// marketPnL returns the amount gained or lost on the market. Credits and debits
// change the portfolio value, but are not market gains or losses.
func marketPnL(portfolio float64, txns []model.StockTransaction) float64 {
	pnl := portfolio - startingCash
	for _, t := range txns {
		switch t.Verb {
		case "CREDIT":
			pnl -= t.AmountUsd
		case "DEBIT":
			pnl += t.AmountUsd
		}
	}
	return pnl
}

// Credit adds amount to nick's cash and returns the new transaction's id. It
// uses q so that it can run inside a caller's transaction.
func Credit(ctx context.Context, q *model.Queries, nick string, amount float64) (int64, error) {
	return q.InsertStockTransaction(ctx, model.InsertStockTransactionParams{
		Nick:      nick,
		Verb:      "CREDIT",
		Symbol:    "",
		AmountUsd: amount,
		Shares:    0,
		Price:     0,
	})
}

// Debit takes amount (positive) from nick's cash and returns the new
// transaction's id. It uses q so that it can run inside a caller's
// transaction. Cash may go negative.
func Debit(ctx context.Context, q *model.Queries, nick string, amount float64) (int64, error) {
	return q.InsertStockTransaction(ctx, model.InsertStockTransactionParams{
		Nick:      nick,
		Verb:      "DEBIT",
		Symbol:    "",
		AmountUsd: amount,
		Shares:    0,
		Price:     0,
	})
}

// RealizedGains returns the gain (negative for a loss) on each SELL in txns,
// keyed by its id: the sale amount less what its shares cost in the lot it
// came from, rounded to the cent. A SELL whose lot isn't in txns is left out.
func RealizedGains(txns []model.StockTransaction) map[int64]float64 {
	costPerShare := map[int64]float64{} // by BUY id
	for _, t := range txns {
		if t.Verb == "BUY" && t.Shares > 0 {
			costPerShare[t.ID] = t.AmountUsd / t.Shares
		}
	}
	gains := map[int64]float64{}
	for _, t := range txns {
		if t.Verb != "SELL" || !t.LotID.Valid {
			continue
		}
		cost, ok := costPerShare[t.LotID.Int64]
		if !ok {
			continue
		}
		// Round away float noise: a sale at the buy price can come out a hair
		// either side of zero, and on arm64 Go may fuse the multiply and
		// subtract, which changes the hair.
		gain := math.Round((t.AmountUsd-t.Shares*cost)*100) / 100
		if gain == 0 {
			gain = 0 // not -0
		}
		gains[t.ID] = gain
	}
	return gains
}

// LotOf returns the lot a transaction belongs to: a BUY is its own lot, and a
// SELL belongs to the BUY it came from. It returns 0 for anything else.
func LotOf(t model.StockTransaction) int64 {
	switch {
	case t.Verb == "BUY":
		return t.ID
	case t.Verb == "SELL" && t.LotID.Valid:
		return t.LotID.Int64
	}
	return 0
}
