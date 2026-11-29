package onthisday

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"goirc/db/model"
	db "goirc/model"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// reset clears the tables the job touches. The test database is :memory:, so
// it must stay on one connection to be the same database throughout.
func reset(t *testing.T) {
	t.Helper()
	db.DB.SetMaxOpenConns(1)
	for _, table := range []string{"on_this_day", "stock_transactions", "notes"} {
		if _, err := db.DB.Exec("delete from " + table); err != nil {
			t.Fatal(err)
		}
	}
}

func addNote(t *testing.T, createdAt, nick, kind, text string) {
	t.Helper()
	_, err := db.DB.Exec(`insert into notes(created_at, nick, kind, text, target) values(?, ?, ?, ?, '#test')`, createdAt, nick, kind, text)
	if err != nil {
		t.Fatal(err)
	}
}

type recorder struct{ msgs []string }

func (r *recorder) privmsgf(target, format string, args ...any) {
	r.msgs = append(r.msgs, format)
}

func job(date string, attempt, maxAttempts int) *river.Job[JobArgs] {
	return &river.Job[JobArgs]{
		JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: maxAttempts},
		Args:   JobArgs{Date: date},
	}
}

// ledger returns nick's transactions as "VERB amount", e.g. "DEBIT 20".
func ledger(t *testing.T, nick string) []string {
	t.Helper()
	txns, err := model.New(db.DB).NickStockTransactions(context.Background(), nick)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, tx := range txns {
		rows = append(rows, fmt.Sprintf("%s %g", tx.Verb, tx.AmountUsd))
	}
	return rows
}

func TestRerunPaysAndPostsOnce(t *testing.T) {
	reset(t)
	addNote(t, "2020-11-28 12:00:00", "alice", "note", "hello")

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	for i := 1; i <= 3; i++ {
		if err := w.Work(context.Background(), job("2026-11-28", i, 5)); err != nil {
			t.Fatal(err)
		}
	}

	if got := ledger(t, "alice"); len(got) != 1 || got[0] != "CREDIT 60" {
		t.Errorf("ledger = %v, want [CREDIT 60]", got)
	}
	if len(r.msgs) != 1 {
		t.Errorf("posted %d times, want 1", len(r.msgs))
	}
}

func TestDeadLinkDeducts(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	addNote(t, "2024-11-28 12:00:00", "bob", "link", srv.URL)

	w := &JobWorker{Privmsgf: (&recorder{}).privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "bob"); len(got) != 1 || got[0] != "DEBIT 20" {
		t.Errorf("ledger = %v, want [DEBIT 20]", got)
	}
}

func TestLiveLinkCredits(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	addNote(t, "2024-11-28 12:00:00", "bob", "link", srv.URL)

	w := &JobWorker{Privmsgf: (&recorder{}).privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "bob"); len(got) != 1 || got[0] != "CREDIT 20" {
		t.Errorf("ledger = %v, want [CREDIT 20]", got)
	}
}

// An unreachable link fails the job so it retries, recording nothing paid or
// posted, and counts as dead on the last attempt.
func TestUnreachableLinkRetriesThenDeducts(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connections now fail
	addNote(t, "2024-11-28 12:00:00", "bob", "link", url)

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 2)); err == nil {
		t.Fatal("first attempt: want error")
	}
	if got := ledger(t, "bob"); len(got) != 0 || len(r.msgs) != 0 {
		t.Fatalf("after failed attempt: ledger = %v, posts = %d; want none", got, len(r.msgs))
	}
	if err := w.Work(context.Background(), job("2026-11-28", 2, 2)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "bob"); len(got) != 1 || got[0] != "DEBIT 20" {
		t.Errorf("ledger = %v, want [DEBIT 20]", got)
	}
}

func TestNoNotes(t *testing.T) {
	reset(t)
	addNote(t, "2026-11-28 12:00:00", "carol", "note", "this year, not eligible")

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}
	if len(r.msgs) != 0 {
		t.Errorf("posted %d times, want 0", len(r.msgs))
	}
}

// A retry after paying but before posting posts without paying again.
func TestRetryAfterCreditOnlyPosts(t *testing.T) {
	reset(t)
	addNote(t, "2020-11-28 12:00:00", "alice", "note", "hello")
	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}
	// Undo the post as if the job died right after paying.
	if _, err := db.DB.Exec(`update on_this_day set posted_at = null`); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(context.Background(), job("2026-11-28", 2, 5)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "alice"); len(got) != 1 {
		t.Errorf("ledger = %v, want one row", got)
	}
	if len(r.msgs) != 2 {
		t.Errorf("posted %d times, want 2 (the original and the retry)", len(r.msgs))
	}
}

// If the credit insert fails, nothing is linked to the run, so
// the retry pays.
func TestFailedCreditRollsBackMark(t *testing.T) {
	reset(t)
	addNote(t, "2020-11-28 12:00:00", "alice", "note", "hello")
	_, err := db.DB.Exec(`create temp trigger fail_credit before insert on stock_transactions begin select raise(abort, 'boom'); end`)
	if err != nil {
		t.Fatal(err)
	}

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err == nil {
		t.Fatal("want error from failed credit")
	}
	run, err := model.New(db.DB).OnThisDayRun(context.Background(), "2026-11-28")
	if err != nil {
		t.Fatal(err)
	}
	if run.StockTransactionID.Valid {
		t.Error("run linked to a transaction although the credit failed")
	}
	if len(r.msgs) != 0 {
		t.Errorf("posted %d times, want 0", len(r.msgs))
	}

	if _, err := db.DB.Exec(`drop trigger fail_credit`); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(context.Background(), job("2026-11-28", 2, 5)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "alice"); len(got) != 1 || got[0] != "CREDIT 60" {
		t.Errorf("ledger = %v, want [CREDIT 60]", got)
	}
}

// The run links to the ledger row that paid it.
func TestRunLinksToTransaction(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	addNote(t, "2024-11-28 12:00:00", "bob", "link", srv.URL)

	w := &JobWorker{Privmsgf: (&recorder{}).privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}

	var verb string
	var amount float64
	err := db.DB.QueryRow(`
select t.verb, t.amount_usd from on_this_day d
join stock_transactions t on t.id = d.stock_transaction_id
where d.date = '2026-11-28'`).Scan(&verb, &amount)
	if err != nil {
		t.Fatal(err)
	}
	if verb != "DEBIT" || amount != 20 {
		t.Errorf("linked transaction = %s %g, want DEBIT 20", verb, amount)
	}
}
