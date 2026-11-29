package db

import (
	"database/sql"
	"math"
	"testing"

	_ "modernc.org/sqlite"
)

func TestLinkSellsToLots(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	_, err = conn.Exec(`
create table stock_transactions(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  verb text not null,
  symbol text not null,
  amount_usd real not null,
  shares real not null,
  price real not null
);
insert into stock_transactions(id, created_at, nick, verb, symbol, amount_usd, shares, price) values
  (1, '2026-01-01 10:00:00', 'rcy', 'BUY',    'X', 30, 3, 10),
  (2, '2026-01-02 10:00:00', 'rcy', 'BUY',    'X', 20, 2, 10),
  (3, '2026-01-02 11:00:00', 'bob', 'BUY',    'X', 10, 1, 10),
  (4, '2026-01-03 10:00:00', 'rcy', 'SELL',   'X', 40, 2, 20),  -- within lot 1
  (5, '2026-01-04 10:00:00', 'rcy', 'SELL',   'X', 60, 2, 30),  -- 1 from lot 1, 1 from lot 2
  (6, '2026-01-05 10:00:00', 'rcy', 'CREDIT', '',  10, 0, 0);
`)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := linkSellsToLots(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	type row struct {
		id, lot           int64
		created           string
		shares, amount, p float64
	}
	rs, err := conn.Query(`select id, coalesce(lot_id, 0), cast(created_at as text), shares, amount_usd, price from stock_transactions where verb = 'SELL' order by id`)
	if err != nil {
		t.Fatal(err)
	}
	var got []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.id, &r.lot, &r.created, &r.shares, &r.amount, &r.p); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rs.Close(); err != nil {
		t.Fatal(err)
	}

	want := []row{
		{4, 1, "2026-01-03 10:00:00", 2, 40, 20},
		{5, 1, "2026-01-04 10:00:00", 1, 30, 30}, // the original row keeps the first part
		{7, 2, "2026-01-04 10:00:00", 1, 30, 30}, // a new row holds the rest
	}
	if len(got) != len(want) {
		t.Fatalf("got %d sell rows %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.id != w.id || g.lot != w.lot || g.created != w.created || math.Abs(g.shares-w.shares) > 1e-9 || math.Abs(g.amount-w.amount) > 1e-9 || g.p != w.p {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}
