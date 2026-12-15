package respondertest

import (
	"fmt"
	"testing"
	"time"

	"goirc/internal/responder"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func TestMatches(t *testing.T) {
	r := New(t, "nick", "#chan", "!wordle", `^!wordle(?:\s+(\S+))?\s*$`)
	if got := r.Matches(); len(got) != 2 || got[0] != "!wordle" || got[1] != "" {
		t.Errorf("Matches() = %q", got)
	}

	r = New(t, "nick", "#chan", "!bug   spaced  ", `^!bug (.+)$`)
	if got := r.Match(1); got != "spaced" {
		t.Errorf("Match(1) = %q, want trimmed", got)
	}
	if r.Nick() != "nick" || r.Target() != "#chan" || r.Msg() != "!bug   spaced  " {
		t.Errorf("accessors: %q %q %q", r.Nick(), r.Target(), r.Msg())
	}
}

func TestRun(t *testing.T) {
	r := Run(t, func(p responder.Responder) error {
		p.Privmsgf(p.Target(), "%s said %s", p.Nick(), p.Match(1))
		return nil
	}, "nick", "#chan", "say hello", `^say (\w+)$`)
	r.AssertTexts(t, "nick said hello")
}

func TestPrivmsgf(t *testing.T) {
	r := New(t, "nick", "#chan", "hi", `^hi$`)
	r.AssertNothingSent(t)
	r.Privmsgf("#chan", "%s: %d", "a", 1)
	r.Privmsgf("other", "b")
	r.AssertSent(t, Message{"#chan", "a: 1"}, Message{"other", "b"})
	if got := r.Texts(); len(got) != 2 || got[0] != "a: 1" || got[1] != "b" {
		t.Errorf("Texts() = %q", got)
	}
}

func TestWaitForSent(t *testing.T) {
	r := New(t, "nick", "#chan", "hi", `^hi$`)
	go func() {
		time.Sleep(10 * time.Millisecond)
		r.Privmsgf("#chan", "later")
	}()
	got := r.WaitForSent(t, 1, time.Second)
	if len(got) != 1 || got[0].Text != "later" {
		t.Errorf("got %q", got)
	}
}

// fatalTB records Fatalf instead of stopping the test.
type fatalTB struct {
	testing.TB
	fatal string
}

func (f *fatalTB) Helper() {}
func (f *fatalTB) Fatalf(format string, a ...any) {
	f.fatal = fmt.Sprintf(format, a...)
}

func TestResetTables(t *testing.T) {
	db, err := sqlx.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`create table things(x int); insert into things values (1), (2)`); err != nil {
		t.Fatal(err)
	}

	ResetTables(t, db, "things")

	var n int
	if err := db.Get(&n, "select count(*) from things"); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d rows left, want 0", n)
	}

	f := &fatalTB{TB: t}
	ResetTables(f, db, "things; drop table things")
	if f.fatal == "" {
		t.Error("bad table name was accepted")
	}
}
