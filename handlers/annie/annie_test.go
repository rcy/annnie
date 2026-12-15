package annie

import (
	"errors"
	"strings"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

// The patterns handlers.go registers, with the bot nick "annnie".
const (
	pattern       = `^annnie:?(.+)$`
	suffixPattern = `^(.+),? annnie.?$`
)

type noteRow struct {
	Nick   string
	Text   string
	Kind   string
	Target string
}

func setup(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "notes", "configs")
}

func mustExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := db.DB.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func notes(t *testing.T) []noteRow {
	t.Helper()
	var rows []noteRow
	if err := db.DB.Select(&rows, `select coalesce(nick, '') as nick, coalesce(text, '') as text, kind, target from notes order by id`); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestStatement(t *testing.T) {
	setup(t)
	f := aitest.Install(t, aitest.Reply("statement"), aitest.Reply("ok cool"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "annnie: the sky is blue", pattern)
	r.AssertTexts(t, "alice: ok cool")

	f.AssertCalls(t, 2)
	calls := f.Calls()
	if c := calls[0]; c.SystemPrompt != RoutingPrompt || c.UserPrompt != "annnie: the sky is blue" || c.UseTools {
		t.Errorf("routing call = %+v", c)
	}
	if c := calls[1]; !c.UseTools || c.UserPrompt != "<alice> annnie: the sky is blue" || !strings.Contains(c.SystemPrompt, "reflect on its meaning") {
		t.Errorf("response call = %+v", c)
	}

	want := noteRow{Nick: "alice", Text: "annnie: the sky is blue", Kind: "note", Target: "#chan"}
	if got := notes(t); len(got) != 1 || got[0] != want {
		t.Errorf("notes = %+v, want [%+v]", got, want)
	}
}

func TestQuestion(t *testing.T) {
	setup(t)
	mustExec(t, `insert into configs(key, value, nick) values('system', 'be a pirate', 'bob')`)
	mustExec(t, `insert into notes(nick, text, kind, target) values('bob', 'cats are great', 'note', '#chan'), ('carol', 'dogs are better', 'note', '#chan')`)
	f := aitest.Install(t, aitest.Reply("question"), aitest.Reply("arr cats"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "annnie: which is best?", pattern)
	r.AssertTexts(t, "alice: arr cats")

	f.AssertCalls(t, 2)
	sp := f.Calls()[1].SystemPrompt
	for _, want := range []string{"be a pirate", "<bob> cats are great", "<carol> dogs are better", "asked a question"} {
		if !strings.Contains(sp, want) {
			t.Errorf("system prompt missing %q:\n%s", want, sp)
		}
	}
	if got := notes(t); len(got) != 2 {
		t.Errorf("notes = %+v, want only the 2 seeded", got)
	}
}

func TestPleasantry(t *testing.T) {
	setup(t)
	mustExec(t, `insert into configs(key, value, nick) values('system', 'be a pirate', 'bob')`)
	f := aitest.Install(t, aitest.Reply("pleasantry"), aitest.Reply("meh"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "thanks, annnie!", suffixPattern)
	r.AssertTexts(t, "alice: meh")

	f.AssertCalls(t, 2)
	calls := f.Calls()
	if calls[0].UserPrompt != "thanks, annnie!" {
		t.Errorf("routing prompt = %q", calls[0].UserPrompt)
	}
	if sp := calls[1].SystemPrompt; !strings.Contains(sp, "be a pirate") || !strings.Contains(sp, "pleasantry") {
		t.Errorf("system prompt = %q", sp)
	}
	if got := notes(t); len(got) != 0 {
		t.Errorf("notes = %+v, want none", got)
	}
}

func TestUnknownKind(t *testing.T) {
	setup(t)
	f := aitest.Install(t, aitest.Reply("banana"))

	r := respondertest.New(t, "alice", "#chan", "annnie: hi", pattern)
	err := Handle(r)
	if err == nil || !strings.Contains(err.Error(), "unknown type: banana") {
		t.Errorf("err = %v, want unknown type", err)
	}
	f.AssertCalls(t, 1)
	r.AssertNothingSent(t)
	if got := notes(t); len(got) != 0 {
		t.Errorf("notes = %+v, want none", got)
	}
}

func TestBilling(t *testing.T) {
	for _, tt := range []struct {
		name      string
		responses []aitest.Response
	}{
		{"routing", []aitest.Response{aitest.Fail(ai.ErrBilling)}},
		{"response", []aitest.Response{aitest.Reply("question"), aitest.Fail(ai.ErrBilling)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			f := aitest.Install(t, tt.responses...)

			r := respondertest.New(t, "alice", "#chan", "annnie: hi", pattern)
			err := Handle(r)
			if !errors.Is(err, ai.ErrBilling) {
				t.Fatalf("err = %v, want ErrBilling", err)
			}
			// the bot posts the returned error to the channel
			if err.Error() != ai.ErrBilling.Error() {
				t.Errorf("err message = %q", err.Error())
			}
			f.AssertCalls(t, len(tt.responses))
			r.AssertNothingSent(t)
		})
	}
}
