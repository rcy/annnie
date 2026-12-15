package web

import (
	"regexp"
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const root = "https://example.test"

func TestHandleAuth(t *testing.T) {
	t.Setenv("ROOT_URL", root)

	r := respondertest.Run(t, HandleAuth, "bob", "#chan", "!auth", `^!auth$`)

	sent := r.Sent()
	if len(sent) != 1 || sent[0].Target != "bob" {
		t.Fatalf("sent %q, want one message to bob", sent)
	}
	m := regexp.MustCompile(`^hi bob, login with this link: ` + regexp.QuoteMeta(root) + `/login/code/(\w+)$`).FindStringSubmatch(sent[0].Text)
	if m == nil {
		t.Fatalf("message %q is not a login link", sent[0].Text)
	}
	c := code(m[1])
	t.Cleanup(func() { delete(codes, c) })
	if otc, ok := codes[c]; !ok || otc.nick != "bob" {
		t.Errorf("codes[%q] = %+v, %v; want a code for bob", c, otc, ok)
	}
}

func TestHandleAuthPrivately(t *testing.T) {
	t.Setenv("ROOT_URL", root)
	before := len(codes)

	r := respondertest.Run(t, HandleAuth, "bob", "bob", "!auth", `^!auth$`)
	r.AssertTexts(t, "cannot !auth privately, do it in channel")
	if len(codes) != before {
		t.Errorf("codes grew from %d to %d, want no new code", before, len(codes))
	}
}

func TestHandleDeauth(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "nick_sessions")
	t.Setenv("ROOT_URL", root)
	for _, s := range []struct{ nick, session string }{
		{"bob", "s1"}, {"bob", "s2"}, {"alice", "s3"},
	} {
		if _, err := db.DB.Exec(`insert into nick_sessions(nick, session) values(?, ?)`, s.nick, s.session); err != nil {
			t.Fatal(err)
		}
	}

	r := respondertest.Run(t, HandleDeauth, "bob", "#chan", "!deauth", `^!deauth$`)
	r.AssertSent(t, respondertest.Message{Target: "bob", Text: "bob: all your sessions have been destroyed on " + root})

	var nicks []string
	if err := db.DB.Select(&nicks, `select nick from nick_sessions order by id`); err != nil {
		t.Fatal(err)
	}
	if len(nicks) != 1 || nicks[0] != "alice" {
		t.Errorf("sessions left for %q, want only alice", nicks)
	}
}
