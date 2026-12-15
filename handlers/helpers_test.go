package handlers

import (
	"testing"
	"time"

	db "goirc/model"
)

// setClock fixes clock at tm for the rest of the test.
func setClock(t *testing.T, tm time.Time) {
	t.Helper()
	old := clock
	clock = func() time.Time { return tm }
	t.Cleanup(func() { clock = old })
}

// mustExec runs a query on the test database and fails the test on error.
func mustExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := db.DB.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// noteRow is the part of a notes row the tests check.
type noteRow struct {
	ID     int64
	Nick   string
	Text   string
	Kind   string
	Target string
	Anon   bool
}

// notes returns every notes row, ordered by id.
func notes(t *testing.T) []noteRow {
	t.Helper()
	var rows []noteRow
	err := db.DB.Select(&rows, `select id, coalesce(nick, '') as nick, coalesce(text, '') as text, kind, target, anon from notes order by id`)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// seedChannelNick adds a channel_nicks row. updatedAt is UTC
// "YYYY-MM-DD HH:MM:SS" text.
func seedChannelNick(t *testing.T, channel, nick string, present bool, updatedAt string) {
	t.Helper()
	mustExec(t,`insert into channel_nicks(channel, nick, present, updated_at) values(?, ?, ?, ?)`, channel, nick, present, updatedAt)
}
