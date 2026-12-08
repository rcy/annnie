package onthisday

import (
	"context"
	"fmt"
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

func TestRerunPostsOnceWithoutPaying(t *testing.T) {
	reset(t)
	addNote(t, "2020-11-28 12:00:00", "alice", "note", "hello")

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	for i := 1; i <= 3; i++ {
		if err := w.Work(context.Background(), job("2026-11-28", i, 5)); err != nil {
			t.Fatal(err)
		}
	}

	if got := ledger(t, "alice"); len(got) != 0 {
		t.Errorf("ledger = %v, want none", got)
	}
	if len(r.msgs) != 1 {
		t.Errorf("posted %d times, want 1", len(r.msgs))
	}
}

// Links are posted without being checked, paid or charged.
func TestLinkPostsWithoutPaying(t *testing.T) {
	reset(t)
	addNote(t, "2024-11-28 12:00:00", "bob", "link", "http://127.0.0.1:1/dead")

	r := &recorder{}
	w := &JobWorker{Privmsgf: r.privmsgf, Channel: "#test"}
	if err := w.Work(context.Background(), job("2026-11-28", 1, 5)); err != nil {
		t.Fatal(err)
	}
	if got := ledger(t, "bob"); len(got) != 0 {
		t.Errorf("ledger = %v, want none", got)
	}
	if len(r.msgs) != 1 {
		t.Errorf("posted %d times, want 1", len(r.msgs))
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
