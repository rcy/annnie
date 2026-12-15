package handlers

import (
	"fmt"
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
	"goirc/util"
)

func noCatchupDelay(t *testing.T) {
	t.Helper()
	old := catchupDelay
	catchupDelay = 0
	t.Cleanup(func() { catchupDelay = old })
}

func TestCatchup(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	noCatchupDelay(t)

	// LastDaysNotes filters on SQL datetime('now'), so seed relative to the
	// real time.
	recent := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	old := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Second)
	mustExec(t,`insert into notes(created_at, nick, text, kind) values(?, 'alice', 'hello', 'note')`, recent.Format(time.DateTime))
	mustExec(t,`insert into notes(created_at, nick, text, kind) values(?, 'alice', 'stale', 'note')`, old.Format(time.DateTime))
	setClock(t, recent.Add(time.Hour))

	r := respondertest.Run(t, Catchup, "bob", "#chan", "!catchup", `^!catchup`)

	// Catchup formats the sql.NullString fields with %s, which prints the
	// whole struct. This pins the current output.
	line := fmt.Sprintf("{hello %%!s(bool=true)} (from {alice %%!s(bool=true)} %s ago)", util.Ago(time.Hour))
	r.AssertSent(t,
		respondertest.Message{Target: "bob", Text: line},
		respondertest.Message{Target: "bob", Text: "--- 1 total from last 24 hours"},
	)
}

func TestCatchupEmpty(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	noCatchupDelay(t)

	r := respondertest.Run(t, Catchup, "bob", "#chan", "!catchup", `^!catchup`)
	r.AssertSent(t, respondertest.Message{Target: "bob", Text: "--- 0 total from last 24 hours"})
}
