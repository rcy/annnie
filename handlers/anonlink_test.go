package handlers

import (
	"errors"
	"testing"

	"goirc/handlers/linkpool"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

// seedAnonNote adds an undelivered anonymous note (nick == target) created at
// the SQL time expression age, such as "datetime('now', '-8 days')".
func seedAnonNote(t *testing.T, kind, text, age string) {
	t.Helper()
	mustExec(t,`insert into notes(created_at, nick, text, kind, target, anon) values(`+age+`, 'bob', ?, ?, 'bob', 1)`, text, kind)
}

const (
	oldAge   = `datetime('now', '-8 days')`
	freshAge = `datetime('now', '-1 hour')`
)

func TestAnonLink(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	t.Setenv("ANONYMIZE_LINKS", "")
	seedAnonNote(t, "link", "https://example.com/a", oldAge)

	r := respondertest.Run(t, AnonLink, "alice", "#chan", "!feedme", `^!feedme`)
	r.AssertTexts(t, "https://example.com/a")

	got := notes(t)
	if len(got) != 1 || got[0].Target != "#chan" {
		t.Errorf("notes = %+v, want the link retargeted to #chan", got)
	}
}

func TestAnonLinkNone(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	t.Setenv("ANONYMIZE_LINKS", "")
	seedAnonNote(t, "link", "https://example.com/fresh", freshAge)

	r := respondertest.New(t, "alice", "#chan", "!feedme", `^!feedme`)
	if err := AnonLink(r); !errors.Is(err, linkpool.ErrNoNoteFound) {
		t.Errorf("err = %v, want ErrNoNoteFound", err)
	}
	r.AssertNothingSent(t)
}

func TestAnonStatus(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	seedAnonNote(t, "link", "https://example.com/old", oldAge)
	seedAnonNote(t, "link", "https://example.com/fresh", freshAge)
	seedAnonNote(t, "quote", `"old quote`, oldAge)

	r := respondertest.Run(t, AnonStatus, "alice", "#chan", "!pipehealth", `^!pipehealth\b`)
	r.AssertTexts(t, "links=1+1 quotes=1+0")
}

func TestAnonNote(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	seedAnonNote(t, "quote", `"old quote`, oldAge)
	seedAnonNote(t, "link", "https://example.com/fresh", freshAge)

	note, err := AnonNote("#chan")
	if err != nil {
		t.Fatal(err)
	}
	if note.Text.String != `"old quote` || note.Target != "#chan" {
		t.Errorf("note = %+v, want the old quote retargeted to #chan", note)
	}

	got := notes(t)
	if len(got) != 2 || got[0].Target != "#chan" || got[1].Target != "bob" {
		t.Errorf("notes = %+v, want only the old quote retargeted", got)
	}
}
